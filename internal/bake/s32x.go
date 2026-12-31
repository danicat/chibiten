// Copyright 2026 Daniela Petruzalek
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package bake

import (
	"bytes"
	"fmt"
	"image/color"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/danicat/chibiten/internal/hal/m32x"
)

// S32XPaletteSpec declares a 256-color Sega 32X BGR555 palette.
type S32XPaletteSpec struct {
	Name           string   `json:"name"`
	Colors         []string `json:"colors,omitempty"`
	ThroughIndices []int    `json:"through_indices,omitempty"`
	ThroughZero    bool     `json:"through_zero,omitempty"`
}

// S32XPackedSheetSpec declares an 8-bit packed pixel sheet for 32X ModePacked8.
type S32XPackedSheetSpec struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	Palette      string `json:"palette,omitempty"`
	ThroughZero  bool   `json:"through_zero,omitempty"`
	FrameW       int    `json:"frame_w,omitempty"`
	FrameH       int    `json:"frame_h,omitempty"`
	ChromaKey    string `json:"chroma_key,omitempty"`
	ChromaKeyTol int    `json:"chroma_key_tolerance,omitempty"`
}

// S32XDirectBitmapSpec declares a 15-bit direct-color BGR555 bitmap for 32X ModeDirect15.
type S32XDirectBitmapSpec struct {
	Name                 string `json:"name"`
	Path                 string `json:"path"`
	ThroughOnTransparent *bool  `json:"through_on_transparent,omitempty"`
	ThroughColor         string `json:"through_color,omitempty"`
	Unrestricted         bool   `json:"unrestricted,omitempty"`
}

// S32XRLEFrameSpec declares a per-scanline RLE frame for 32X ModeRLE.
type S32XRLEFrameSpec struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	Palette      string `json:"palette,omitempty"`
	ThroughZero  bool   `json:"through_zero,omitempty"`
	ChromaKey    string `json:"chroma_key,omitempty"`
	ChromaKeyTol int    `json:"chroma_key_tolerance,omitempty"`
}

// BakedS32XPalette holds a 256-entry Sega 32X BGR555 palette.
type BakedS32XPalette struct {
	AssetID    uint16
	ConstName  string
	Name       string
	Colors     [m32x.SH2CRAMColors]uint16
	ColorCount int
	Explicit   bool
	colorToIdx map[uint16]uint8
}

// BakedS32XPackedSheet holds an 8-bit packed pixel sheet for 32X ModePacked8.
type BakedS32XPackedSheet struct {
	AssetID    uint16
	ConstName  string
	Name       string
	Palette    *BakedS32XPalette
	Width      uint16
	Height     uint16
	FrameW     uint16
	FrameH     uint16
	FrameCount uint16
	Data       []byte
}

// BakedS32XDirectBitmap holds big-endian 16-bit BGR555 pixels for 32X ModeDirect15.
type BakedS32XDirectBitmap struct {
	AssetID   uint16
	ConstName string
	Name      string
	Width     uint16
	Height    uint16
	Data      []byte // Big-endian uint16 BGR555 pixels (Width * Height * 2 bytes)
}

// BakedS32XRLEFrame holds a per-scanline RLE payload and word-offset Line Table.
type BakedS32XRLEFrame struct {
	AssetID     uint16
	ConstName   string
	Name        string
	Palette     *BakedS32XPalette
	Width       uint16
	Height      uint16
	LineOffsets []uint16 // 16-bit word offsets relative to start of Data
	Data        []byte   // Packed (count-1: u8, colorIdx: u8) pairs
}

// HasS32XAssets reports whether proj contains any baked Sega 32X assets.
func (p *BakedProject) HasS32XAssets() bool {
	return len(p.S32XPalettes) > 0 ||
		len(p.S32XPackedSheets) > 0 ||
		len(p.S32XDirectBitmaps) > 0 ||
		len(p.S32XRLEFrames) > 0 ||
		len(p.S32XPWMBanks) > 0
}

func bakeS32XAssets(proj *BakedProject, m *Manifest, baseDir string, alloc allocAssetFn) error {
	palByName := make(map[string]*BakedS32XPalette, len(m.S32XPalettes))

	for _, ps := range m.S32XPalettes {
		pal, err := bakeS32XPalette(ps, alloc)
		if err != nil {
			return err
		}
		if _, dup := palByName[pal.Name]; dup {
			return fmt.Errorf("bake: duplicate 32X palette %q", pal.Name)
		}
		palByName[pal.Name] = pal
		proj.S32XPalettes = append(proj.S32XPalettes, pal)
	}

	resolveS32XPalette := func(assetName, palName string, throughZero bool) (*BakedS32XPalette, error) {
		name := strings.TrimSpace(palName)
		if name != "" {
			if existing, ok := palByName[name]; ok {
				return existing, nil
			}
			// Create an auto-populated 256-color palette under this name.
			id, constName, err := alloc("Pal32X", name, KindS32XPalette, 0)
			if err != nil {
				return nil, err
			}
			p := &BakedS32XPalette{
				AssetID:    id,
				ConstName:  constName,
				Name:       name,
				colorToIdx: make(map[uint16]uint8, 256),
			}
			if throughZero {
				p.Colors[0] = m32x.BGR555ThroughBit
			}
			palByName[name] = p
			proj.S32XPalettes = append(proj.S32XPalettes, p)
			return p, nil
		}
		autoName := assetName + "_pal"
		id, constName, err := alloc("Pal32X", autoName, KindS32XPalette, 0)
		if err != nil {
			return nil, err
		}
		p := &BakedS32XPalette{
			AssetID:    id,
			ConstName:  constName,
			Name:       autoName,
			colorToIdx: make(map[uint16]uint8, 256),
		}
		if throughZero {
			p.Colors[0] = m32x.BGR555ThroughBit
		}
		palByName[autoName] = p
		proj.S32XPalettes = append(proj.S32XPalettes, p)
		return p, nil
	}

	for _, spec := range m.S32XPackedSheets {
		pal, err := resolveS32XPalette(spec.Name, spec.Palette, spec.ThroughZero)
		if err != nil {
			return err
		}
		sheet, err := bakeS32XPackedSheet(spec, pal, baseDir, alloc)
		if err != nil {
			return err
		}
		proj.S32XPackedSheets = append(proj.S32XPackedSheets, sheet)
	}

	for _, spec := range m.S32XDirectBitmaps {
		bmp, err := bakeS32XDirectBitmap(spec, baseDir, alloc)
		if err != nil {
			return err
		}
		proj.S32XDirectBitmaps = append(proj.S32XDirectBitmaps, bmp)
	}

	for _, spec := range m.S32XRLEFrames {
		pal, err := resolveS32XPalette(spec.Name, spec.Palette, spec.ThroughZero)
		if err != nil {
			return err
		}
		frame, err := bakeS32XRLEFrame(spec, pal, baseDir, alloc)
		if err != nil {
			return err
		}
		proj.S32XRLEFrames = append(proj.S32XRLEFrames, frame)
	}

	for _, spec := range m.S32XPWMBanks {
		bank, err := bakeS32XPWMBank(spec, baseDir, alloc)
		if err != nil {
			return err
		}
		proj.S32XPWMBanks = append(proj.S32XPWMBanks, bank)
	}

	return nil
}

func bakeS32XPalette(spec S32XPaletteSpec, alloc allocAssetFn) (*BakedS32XPalette, error) {
	if strings.TrimSpace(spec.Name) == "" {
		return nil, fmt.Errorf("bake: 32X palette has empty name")
	}
	if len(spec.Colors) > m32x.SH2CRAMColors {
		return nil, fmt.Errorf("bake: 32X palette %q has %d colors (max %d)", spec.Name, len(spec.Colors), m32x.SH2CRAMColors)
	}
	id, constName, err := alloc("Pal32X", spec.Name, KindS32XPalette, 0)
	if err != nil {
		return nil, err
	}
	pal := &BakedS32XPalette{
		AssetID:    id,
		ConstName:  constName,
		Name:       spec.Name,
		Explicit:   len(spec.Colors) > 0,
		colorToIdx: make(map[uint16]uint8, len(spec.Colors)),
	}
	for i, hexStr := range spec.Colors {
		bgr555, err := parseHexBGR555(hexStr)
		if err != nil {
			return nil, fmt.Errorf("bake: 32X palette %q color[%d]: %w", spec.Name, i, err)
		}
		pal.Colors[i] = bgr555
		if i > 0 {
			if _, exists := pal.colorToIdx[bgr555&0x7FFF]; !exists {
				pal.colorToIdx[bgr555&0x7FFF] = uint8(i)
			}
		}
		pal.ColorCount = i + 1
	}
	if spec.ThroughZero {
		pal.Colors[0] |= m32x.BGR555ThroughBit
	}
	for _, idx := range spec.ThroughIndices {
		if idx < 0 || idx >= m32x.SH2CRAMColors {
			return nil, fmt.Errorf("bake: 32X palette %q through_indices value %d out of range 0..255", spec.Name, idx)
		}
		pal.Colors[idx] |= m32x.BGR555ThroughBit
	}
	return pal, nil
}

func parseHexRGB8(raw string) (color.NRGBA, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") {
		return color.NRGBA{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	hexPart := s[1:]
	if len(hexPart) == 3 {
		v, err := strconv.ParseUint(hexPart, 16, 16)
		if err != nil {
			return color.NRGBA{}, fmt.Errorf("invalid #RGB color %q: %w", raw, err)
		}
		return color.NRGBA{
			R: uint8(((v >> 8) & 0xF) * 17),
			G: uint8(((v >> 4) & 0xF) * 17),
			B: uint8((v & 0xF) * 17),
			A: 255,
		}, nil
	}
	if len(hexPart) != 6 {
		return color.NRGBA{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(hexPart, 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("invalid #RRGGBB color %q: %w", raw, err)
	}
	return color.NRGBA{
		R: uint8((v >> 16) & 0xFF),
		G: uint8((v >> 8) & 0xFF),
		B: uint8(v & 0xFF),
		A: 255,
	}, nil
}

func parseHexBGR555(hexStr string) (uint16, error) {
	s := strings.TrimSpace(hexStr)
	through := false
	if strings.HasSuffix(s, ":T") || strings.HasSuffix(s, ":t") {
		through = true
		s = s[:len(s)-2]
	}
	c, err := parseHexRGB8(s)
	if err != nil {
		return 0, err
	}
	return m32x.PackRGB888ToBGR555(c.R, c.G, c.B, through), nil
}

func (p *BakedS32XPalette) mapOrAssignColor(r, g, b uint8, filename string, x, y int) (uint8, error) {
	bgr := m32x.PackRGB888ToBGR555(r, g, b, false)
	if idx, ok := p.colorToIdx[bgr]; ok {
		return idx, nil
	}
	if !p.Explicit {
		// Auto-assign indices 1..255 (index 0 stays transparent).
		if p.ColorCount == 0 {
			p.ColorCount = 1
		}
		if p.ColorCount >= m32x.SH2CRAMColors {
			// Fall back to nearest existing color in 1..255.
			return p.nearestColorIndex(r, g, b), nil
		}
		idx := uint8(p.ColorCount)
		p.Colors[idx] = bgr
		p.colorToIdx[bgr] = idx
		p.ColorCount++
		return idx, nil
	}
	// Explicit palette: match nearest color in 1..ColorCount-1.
	if p.ColorCount <= 1 {
		return 0, fmt.Errorf("bake: explicit 32X palette %q has no opaque colors for %s at (%d,%d)", p.Name, filename, x, y)
	}
	return p.nearestColorIndex(r, g, b), nil
}

func (p *BakedS32XPalette) nearestColorIndex(r, g, b uint8) uint8 {
	r5, g5, b5 := int(r>>3), int(g>>3), int(b>>3)
	bestIdx := uint8(1)
	bestDist := 1 << 30
	limit := p.ColorCount
	if limit > m32x.SH2CRAMColors {
		limit = m32x.SH2CRAMColors
	}
	for i := 1; i < limit; i++ {
		cr, cg, cb, _ := m32x.UnpackBGR555(p.Colors[i])
		dr := r5 - int(cr)
		dg := g5 - int(cg)
		db := b5 - int(cb)
		d := dr*dr + dg*dg + db*db
		if d < bestDist {
			bestDist = d
			bestIdx = uint8(i)
			if d == 0 {
				break
			}
		}
	}
	return bestIdx
}

func bakeS32XPackedSheet(spec S32XPackedSheetSpec, pal *BakedS32XPalette, baseDir string, alloc allocAssetFn) (*BakedS32XPackedSheet, error) {
	if strings.TrimSpace(spec.Path) == "" {
		return nil, fmt.Errorf("bake: 32X packed sheet %q has empty path", spec.Name)
	}
	chroma, err := parseChromaKeySpec(spec.ChromaKey, spec.ChromaKeyTol)
	if err != nil {
		return nil, fmt.Errorf("bake: 32X packed sheet %q: %w", spec.Name, err)
	}
	fullPath := spec.Path
	if !filepath.IsAbs(fullPath) {
		fullPath = filepath.Join(baseDir, fullPath)
	}
	img, err := decodePNGFile(fullPath)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("bake: 32X packed sheet %q (%s) has invalid dimensions %dx%d", spec.Name, spec.Path, w, h)
	}

	fw := spec.FrameW
	fh := spec.FrameH
	if fw == 0 {
		fw = w
	}
	if fh == 0 {
		fh = h
	}
	if fw <= 0 || fh <= 0 || w%fw != 0 || h%fh != 0 {
		return nil, fmt.Errorf("bake: 32X packed sheet %q frame size %dx%d does not evenly divide %dx%d", spec.Name, fw, fh, w, h)
	}
	frameCount := (w / fw) * (h / fh)

	data := make([]byte, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if c.A < 128 || matchesChromaKey(c.R, c.G, c.B, chroma) {
				data[y*w+x] = 0
				continue
			}
			idx, err := pal.mapOrAssignColor(c.R, c.G, c.B, spec.Path, x, y)
			if err != nil {
				return nil, err
			}
			data[y*w+x] = idx
		}
	}

	id, constName, err := alloc("Sheet32X", spec.Name, KindS32XPackedSheet, 0)
	if err != nil {
		return nil, err
	}
	return &BakedS32XPackedSheet{
		AssetID:    id,
		ConstName:  constName,
		Name:       spec.Name,
		Palette:    pal,
		Width:      uint16(w),
		Height:     uint16(h),
		FrameW:     uint16(fw),
		FrameH:     uint16(fh),
		FrameCount: uint16(frameCount),
		Data:       data,
	}, nil
}

func bakeS32XDirectBitmap(spec S32XDirectBitmapSpec, baseDir string, alloc allocAssetFn) (*BakedS32XDirectBitmap, error) {
	if strings.TrimSpace(spec.Path) == "" {
		return nil, fmt.Errorf("bake: 32X direct bitmap %q has empty path", spec.Name)
	}
	fullPath := spec.Path
	if !filepath.IsAbs(fullPath) {
		fullPath = filepath.Join(baseDir, fullPath)
	}
	img, err := decodePNGFile(fullPath)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("bake: 32X direct bitmap %q (%s) has invalid dimensions %dx%d", spec.Name, spec.Path, w, h)
	}
	if !spec.Unrestricted && uint32(m32x.SH2LineTableBytes)+uint32(w*h*2) > m32x.SH2FBSize {
		return nil, fmt.Errorf("bake: 32X direct bitmap %q (%dx%d = %d B) exceeds 128 KB 32X framebuffer DRAM limit (max 320x200 or 256x224; set unrestricted: true to override)",
			spec.Name, w, h, w*h*2)
	}

	throughOnTransparent := true
	if spec.ThroughOnTransparent != nil {
		throughOnTransparent = *spec.ThroughOnTransparent
	}
	var hasThroughCol bool
	var throughCol color.NRGBA
	if strings.TrimSpace(spec.ThroughColor) != "" {
		c, err := parseHexRGB8(spec.ThroughColor)
		if err != nil {
			return nil, fmt.Errorf("bake: 32X direct bitmap %q through_color: %w", spec.Name, err)
		}
		hasThroughCol = true
		throughCol = c
	}

	data := make([]byte, w*h*2)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			through := false
			var word uint16
			if c.A < 128 {
				if throughOnTransparent {
					word = m32x.BGR555ThroughBit
				}
			} else {
				if hasThroughCol && c.R == throughCol.R && c.G == throughCol.G && c.B == throughCol.B {
					through = true
				}
				word = m32x.PackRGB888ToBGR555(c.R, c.G, c.B, through)
			}
			off := (y*w + x) * 2
			data[off] = byte(word >> 8)
			data[off+1] = byte(word)
		}
	}

	id, constName, err := alloc("Direct32X", spec.Name, KindS32XDirectBitmap, 0)
	if err != nil {
		return nil, err
	}
	return &BakedS32XDirectBitmap{
		AssetID:   id,
		ConstName: constName,
		Name:      spec.Name,
		Width:     uint16(w),
		Height:    uint16(h),
		Data:      data,
	}, nil
}

// EncodeScanlineRLE encodes an indexed w x h pixel buffer into Sega 32X VDP
// Mode 3 RLE format: per-scanline (count-1: u8, colorIdx: u8) pairs plus
// 16-bit word offsets relative to the start of the RLE payload.
func EncodeScanlineRLE(pixels []byte, w, h int) (data []byte, lineOffsets []uint16) {
	lineOffsets = make([]uint16, h)
	var out bytes.Buffer
	for y := 0; y < h; y++ {
		lineOffsets[y] = uint16(out.Len() / 2)
		row := pixels[y*w : (y+1)*w]
		x := 0
		for x < w {
			val := row[x]
			run := 1
			for x+run < w && row[x+run] == val && run < 256 {
				run++
			}
			out.WriteByte(byte(run - 1))
			out.WriteByte(val)
			x += run
		}
	}
	return out.Bytes(), lineOffsets
}

func bakeS32XRLEFrame(spec S32XRLEFrameSpec, pal *BakedS32XPalette, baseDir string, alloc allocAssetFn) (*BakedS32XRLEFrame, error) {
	if strings.TrimSpace(spec.Path) == "" {
		return nil, fmt.Errorf("bake: 32X RLE frame %q has empty path", spec.Name)
	}
	chroma, err := parseChromaKeySpec(spec.ChromaKey, spec.ChromaKeyTol)
	if err != nil {
		return nil, fmt.Errorf("bake: 32X RLE frame %q: %w", spec.Name, err)
	}
	fullPath := spec.Path
	if !filepath.IsAbs(fullPath) {
		fullPath = filepath.Join(baseDir, fullPath)
	}
	img, err := decodePNGFile(fullPath)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w != 320 {
		return nil, fmt.Errorf("bake: 32X RLE frame %q (%s) width %d must be 320 pixels for 32X VDP Mode 3 scanout", spec.Name, spec.Path, w)
	}
	if h <= 0 || h > m32x.SH2LineTableEntries {
		return nil, fmt.Errorf("bake: 32X RLE frame %q (%s) has invalid height %d (max %d)", spec.Name, spec.Path, h, m32x.SH2LineTableEntries)
	}

	indexed := make([]byte, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			if c.A < 128 || matchesChromaKey(c.R, c.G, c.B, chroma) {
				indexed[y*w+x] = 0
				continue
			}
			idx, err := pal.mapOrAssignColor(c.R, c.G, c.B, spec.Path, x, y)
			if err != nil {
				return nil, err
			}
			indexed[y*w+x] = idx
		}
	}

	rleData, lineOffsets := EncodeScanlineRLE(indexed, w, h)
	if uint32(m32x.SH2LineTableBytes)+uint32(len(rleData)) > m32x.SH2FBSize {
		return nil, fmt.Errorf("bake: 32X RLE frame %q encoded size %d B exceeds 128 KB 32X framebuffer DRAM limit",
			spec.Name, len(rleData))
	}

	id, constName, err := alloc("RLE32X", spec.Name, KindS32XRLEFrame, 0)
	if err != nil {
		return nil, err
	}
	return &BakedS32XRLEFrame{
		AssetID:     id,
		ConstName:   constName,
		Name:        spec.Name,
		Palette:     pal,
		Width:       uint16(w),
		Height:      uint16(h),
		LineOffsets: lineOffsets,
		Data:        rleData,
	}, nil
}

func emitGoS32XTypes(b *bytes.Buffer, proj *BakedProject) {
	if !proj.HasS32XAssets() {
		return
	}
	b.WriteString(`const (
	AssetKindS32XPalette      AssetKind = 7
	AssetKindS32XPackedSheet  AssetKind = 8
	AssetKindS32XDirectBitmap AssetKind = 9
	AssetKindS32XRLEFrame     AssetKind = 10
	AssetKindS32XPWMBank      AssetKind = 11
)

// S32XPackedSheetInfo describes a baked 8-bit packed pixel sheet for 32X ModePacked8.
type S32XPackedSheetInfo struct {
	ID         AssetID
	Palette    AssetID
	Width      uint16
	Height     uint16
	FrameW     uint16
	FrameH     uint16
	FrameCount uint16
	ByteSize   uint32
}

// S32XDirectBitmapInfo describes a baked 15-bit direct-color BGR555 bitmap for 32X ModeDirect15.
type S32XDirectBitmapInfo struct {
	ID       AssetID
	Width    uint16
	Height   uint16
	ByteSize uint32
}

// S32XRLEFrameInfo describes a baked per-scanline RLE frame for 32X ModeRLE.
type S32XRLEFrameInfo struct {
	ID       AssetID
	Palette  AssetID
	Width    uint16
	Height   uint16
	ByteSize uint32
}

// S32XPWMBankInfo describes a baked 11/22 kHz Sega 32X "CPWM" PWM audio bank.
type S32XPWMBankInfo struct {
	ID         AssetID
	SampleRate uint16
	Cycle      uint16
	Channels   uint8
	ClipCount  uint16
	ByteSize   uint32
}

`)
}

func emitGoS32XPayloadConstants(b *bytes.Buffer, proj *BakedProject) {
	for _, pal := range proj.S32XPalettes {
		var raw [m32x.SH2CRAMColors * 2]byte
		for i := 0; i < m32x.SH2CRAMColors; i++ {
			raw[i*2] = byte(pal.Colors[i] >> 8)
			raw[i*2+1] = byte(pal.Colors[i])
		}
		fmt.Fprintf(b, "\trawS32XPal%d = %s\n", pal.AssetID, formatByteStringConst(raw[:]))
	}
	for _, sh := range proj.S32XPackedSheets {
		fmt.Fprintf(b, "\trawS32XSheet%d = %s\n", sh.AssetID, formatByteStringConst(sh.Data))
	}
	for _, bmp := range proj.S32XDirectBitmaps {
		fmt.Fprintf(b, "\trawS32XDirect%d = %s\n", bmp.AssetID, formatByteStringConst(bmp.Data))
	}
	for _, fr := range proj.S32XRLEFrames {
		fmt.Fprintf(b, "\trawS32XRLE%d = %s\n", fr.AssetID, formatByteStringConst(fr.Data))
		ltRaw := make([]byte, len(fr.LineOffsets)*2)
		for i, off := range fr.LineOffsets {
			ltRaw[i*2] = byte(off >> 8)
			ltRaw[i*2+1] = byte(off)
		}
		fmt.Fprintf(b, "\trawS32XRLELines%d = %s\n", fr.AssetID, formatByteStringConst(ltRaw))
	}
	for _, bank := range proj.S32XPWMBanks {
		fmt.Fprintf(b, "\trawS32XPWM%d = %s\n", bank.AssetID, formatByteStringConst(bank.Data))
	}
}

func emitGoS32XAccessors(b *bytes.Buffer, proj *BakedProject) {
	if !proj.HasS32XAssets() {
		return
	}

	b.WriteString(`// S32XPalette returns a baked 256-color Sega 32X BGR555 palette.
func S32XPalette(id AssetID) [256]uint16 {
	var out [256]uint16
	raw := S32XPaletteBytes(id)
	if len(raw) < 512 {
		return out
	}
	for i := 0; i < 256; i++ {
		out[i] = (uint16(raw[i*2]) << 8) | uint16(raw[i*2+1])
	}
	return out
}

// S32XPaletteBytes returns the raw big-endian 512-byte BGR555 palette payload in .rodata.
func S32XPaletteBytes(id AssetID) string {
	switch id {
`)
	for _, pal := range proj.S32XPalettes {
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn rawS32XPal%d\n", pal.ConstName, pal.AssetID)
	}
	b.WriteString("\tdefault:\n\t\treturn \"\"\n\t}\n}\n\n")

	b.WriteString(`// S32XPackedSheetBytes returns the 8-bit packed pixel sheet for id as a .rodata string.
func S32XPackedSheetBytes(id AssetID) string {
	switch id {
`)
	for _, sh := range proj.S32XPackedSheets {
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn rawS32XSheet%d\n", sh.ConstName, sh.AssetID)
	}
	b.WriteString("\tdefault:\n\t\treturn \"\"\n\t}\n}\n\n")

	b.WriteString(`// S32XPackedSheetData returns the 8-bit packed pixel sheet for id as a byte slice.
func S32XPackedSheetData(id AssetID) []byte {
	s := S32XPackedSheetBytes(id)
	if len(s) == 0 {
		return nil
	}
	return []byte(s)
}

// S32XPackedSheetMetadata returns dimensions, frame slicing, and palette info for id.
func S32XPackedSheetMetadata(id AssetID) S32XPackedSheetInfo {
	switch id {
`)
	for _, sh := range proj.S32XPackedSheets {
		palConst := "AssetInvalid"
		if sh.Palette != nil {
			palConst = sh.Palette.ConstName
		}
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn S32XPackedSheetInfo{ID: %s, Palette: %s, Width: %d, Height: %d, FrameW: %d, FrameH: %d, FrameCount: %d, ByteSize: %d}\n",
			sh.ConstName, sh.ConstName, palConst, sh.Width, sh.Height, sh.FrameW, sh.FrameH, sh.FrameCount, len(sh.Data))
	}
	b.WriteString("\tdefault:\n\t\treturn S32XPackedSheetInfo{}\n\t}\n}\n\n")

	b.WriteString(`// S32XDirectBitmapBytes returns the big-endian 15-bit BGR555 pixel data for id as a .rodata string.
func S32XDirectBitmapBytes(id AssetID) string {
	switch id {
`)
	for _, bmp := range proj.S32XDirectBitmaps {
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn rawS32XDirect%d\n", bmp.ConstName, bmp.AssetID)
	}
	b.WriteString("\tdefault:\n\t\treturn \"\"\n\t}\n}\n\n")

	b.WriteString(`// S32XDirectBitmapData returns the big-endian 15-bit BGR555 pixel data for id as a byte slice.
func S32XDirectBitmapData(id AssetID) []byte {
	s := S32XDirectBitmapBytes(id)
	if len(s) == 0 {
		return nil
	}
	return []byte(s)
}

// S32XDirectBitmapMetadata returns width, height, and byte size for id.
func S32XDirectBitmapMetadata(id AssetID) S32XDirectBitmapInfo {
	switch id {
`)
	for _, bmp := range proj.S32XDirectBitmaps {
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn S32XDirectBitmapInfo{ID: %s, Width: %d, Height: %d, ByteSize: %d}\n",
			bmp.ConstName, bmp.ConstName, bmp.Width, bmp.Height, len(bmp.Data))
	}
	b.WriteString("\tdefault:\n\t\treturn S32XDirectBitmapInfo{}\n\t}\n}\n\n")

	b.WriteString(`// S32XRLEFrameBytes returns the per-scanline RLE (count-1, colorIdx) payload for id.
func S32XRLEFrameBytes(id AssetID) string {
	switch id {
`)
	for _, fr := range proj.S32XRLEFrames {
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn rawS32XRLE%d\n", fr.ConstName, fr.AssetID)
	}
	b.WriteString("\tdefault:\n\t\treturn \"\"\n\t}\n}\n\n")

	b.WriteString(`// S32XRLEFrameData returns the per-scanline RLE payload for id as a byte slice.
func S32XRLEFrameData(id AssetID) []byte {
	s := S32XRLEFrameBytes(id)
	if len(s) == 0 {
		return nil
	}
	return []byte(s)
}

// S32XRLELineOffsetBytes returns the big-endian 16-bit relative word offsets for
// each scanline of RLE frame id as a zero-alloc .rodata string.
func S32XRLELineOffsetBytes(id AssetID) string {
	switch id {
`)
	for _, fr := range proj.S32XRLEFrames {
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn rawS32XRLELines%d\n", fr.ConstName, fr.AssetID)
	}
	b.WriteString(`	default:
		return ""
	}
}

// S32XRLELineCount returns the number of scanlines encoded in RLE frame id.
func S32XRLELineCount(id AssetID) uint16 {
	return uint16(len(S32XRLELineOffsetBytes(id)) / 2)
}

// S32XRLELineOffset returns the relative 16-bit word offset for scanline y of RLE frame id.
func S32XRLELineOffset(id AssetID, y uint16) uint16 {
	raw := S32XRLELineOffsetBytes(id)
	off := int(y) * 2
	if off < 0 || off+1 >= len(raw) {
		return 0
	}
	return (uint16(raw[off]) << 8) | uint16(raw[off+1])
}

// S32XRLEFrameMetadata returns dimensions, palette, and encoded byte size for RLE frame id.
func S32XRLEFrameMetadata(id AssetID) S32XRLEFrameInfo {
	switch id {
`)
	for _, fr := range proj.S32XRLEFrames {
		palConst := "AssetInvalid"
		if fr.Palette != nil {
			palConst = fr.Palette.ConstName
		}
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn S32XRLEFrameInfo{ID: %s, Palette: %s, Width: %d, Height: %d, ByteSize: %d}\n",
			fr.ConstName, fr.ConstName, palConst, fr.Width, fr.Height, len(fr.Data))
	}
	b.WriteString("\tdefault:\n\t\treturn S32XRLEFrameInfo{}\n\t}\n}\n\n")
	emitGoS32XPWMBankAccessors(b, proj)
}
