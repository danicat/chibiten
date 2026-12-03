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
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/danicat/chibiten/internal/hal/md"
)

// TilePool manages a scene's 48 KB VDP tile VRAM budget (up to 1,536 active tiles,
// with Tile 0 permanently reserved blank).
type TilePool struct {
	sceneName  string
	maxTiles   int
	patterns   [][md.TileBytes]byte
	canonIndex map[[md.TileBytes]byte]uint16
}

// NewTilePool initializes a scene VRAM tile pool with Tile 0 reserved blank.
func NewTilePool(sceneName string, maxTiles int) *TilePool {
	return &TilePool{
		sceneName:  sceneName,
		maxTiles:   maxTiles,
		canonIndex: make(map[[md.TileBytes]byte]uint16),
	}
}

// ActiveCount returns the total active tiles in VRAM, including blank Tile 0.
func (p *TilePool) ActiveCount() int {
	return 1 + len(p.patterns)
}

// PatternCount returns the number of non-blank tiles allocated at slots 1..N.
func (p *TilePool) PatternCount() int {
	return len(p.patterns)
}

// Patterns returns a slice of all allocated non-blank 32-byte 4bpp tile patterns (slots 1..N).
func (p *TilePool) Patterns() [][md.TileBytes]byte {
	return p.patterns
}

// PackedBytes returns all allocated non-blank tiles concatenated in slot order 1..N.
func (p *TilePool) PackedBytes() []byte {
	out := make([]byte, 0, len(p.patterns)*int(md.TileBytes))
	for i := range p.patterns {
		out = append(out, p.patterns[i][:]...)
	}
	return out
}

// AddDeduplicated inserts an 8x8 4bpp tile using 4-orientation canonical deduplication
// (identity, HFlip, VFlip, HFlip|VFlip) and returns its TilePlacement. Blank tiles map to Tile 0.
func (p *TilePool) AddDeduplicated(tile [md.TileBytes]byte, filename string, tx, ty int) (TilePlacement, bool, error) {
	if isBlankTile(tile) {
		return TilePlacement{TileID: 0}, false, nil
	}
	canon := canonicalTileKey(tile)
	if id, exists := p.canonIndex[canon]; exists {
		stored := p.patterns[id-1]
		hFlip, vFlip, ok := matchOrientation(stored, tile)
		if !ok {
			return TilePlacement{}, false, fmt.Errorf("bake: internal orientation mismatch for tile (%d, %d) in %s", tx, ty, filename)
		}
		return TilePlacement{TileID: id, HFlip: hFlip, VFlip: vFlip}, false, nil
	}

	if p.ActiveCount() >= p.maxTiles {
		return TilePlacement{}, false, fmt.Errorf(
			"bake: scene %q exceeds VRAM tile budget (%d active tiles including Tile 0, max %d / 48 KB) at %s tile (%d, %d)",
			p.sceneName, p.ActiveCount()+1, p.maxTiles, filename, tx, ty,
		)
	}
	p.patterns = append(p.patterns, tile)
	id := uint16(len(p.patterns))
	p.canonIndex[canon] = id
	return TilePlacement{TileID: id}, true, nil
}

// AddContiguous allocates a non-deduplicated tile slot in sequential VRAM order
// (used for multi-tile hardware sprites requiring contiguous column-major VRAM layout).
func (p *TilePool) AddContiguous(tile [md.TileBytes]byte, filename string, tx, ty int) (uint16, error) {
	if p.ActiveCount() >= p.maxTiles {
		return 0, fmt.Errorf(
			"bake: scene %q exceeds VRAM tile budget (%d active tiles including Tile 0, max %d / 48 KB) at %s tile (%d, %d)",
			p.sceneName, p.ActiveCount()+1, p.maxTiles, filename, tx, ty,
		)
	}
	p.patterns = append(p.patterns, tile)
	return uint16(len(p.patterns)), nil
}

func bakeSceneImage(proj *BakedProject, sc *BakedScene, spec ImageSpec, baseDir string, alloc allocAssetFn) (*BakedImage, error) {
	if strings.TrimSpace(spec.Path) == "" {
		return nil, fmt.Errorf("bake: image %q in scene %q has empty path", spec.Name, sc.Name)
	}
	kind, prefix, err := parseImageKind(spec.Kind)
	if err != nil {
		return nil, fmt.Errorf("bake: image %q: %w", spec.Name, err)
	}
	qMode, err := parseQuantizeMode(spec.Quantize)
	if err != nil {
		return nil, fmt.Errorf("bake: image %q: %w", spec.Name, err)
	}
	sMode, err := parseScaleMode(spec.ScaleMode)
	if err != nil {
		return nil, fmt.Errorf("bake: image %q: %w", spec.Name, err)
	}
	chroma, err := parseChromaKeySpec(spec.ChromaKey, spec.ChromaKeyTol)
	if err != nil {
		return nil, fmt.Errorf("bake: image %q: %w", spec.Name, err)
	}
	if spec.TargetWidth != 0 || spec.TargetHeight != 0 {
		if spec.TargetWidth <= 0 || spec.TargetHeight <= 0 || spec.TargetWidth%8 != 0 || spec.TargetHeight%8 != 0 {
			return nil, fmt.Errorf("bake: image %q target dimensions %dx%d must both be positive multiples of 8",
				spec.Name, spec.TargetWidth, spec.TargetHeight)
		}
	}

	fullPath := spec.Path
	if !filepath.IsAbs(fullPath) {
		fullPath = filepath.Join(baseDir, fullPath)
	}
	img, err := decodePNGFile(fullPath)
	if err != nil {
		return nil, err
	}

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("bake: PNG %q has invalid dimensions %dx%d", spec.Path, w, h)
	}
	if spec.TargetWidth == 0 && spec.TargetHeight == 0 && (w%8 != 0 || h%8 != 0) {
		return nil, fmt.Errorf("bake: PNG %q has dimensions %dx%d (must be positive multiples of 8)", spec.Path, w, h)
	}

	pal, err := resolveOrCreateScenePalette(proj, sc, spec.Palette, spec.PaletteID, alloc)
	if err != nil {
		return nil, fmt.Errorf("bake: image %q (%s): %w", spec.Name, spec.Path, err)
	}

	var rawTiles [][md.TileBytes]byte
	if spec.TargetWidth == 0 && spec.TargetHeight == 0 && qMode == quantNone && !spec.AutoPalette && !chroma.enabled {
		// Exact legacy encoding path for 100% backwards compatibility.
		tilesX := w / 8
		tilesY := h / 8
		rawTiles = make([][md.TileBytes]byte, tilesX*tilesY)
		for ty := 0; ty < tilesY; ty++ {
			for tx := 0; tx < tilesX; tx++ {
				tile, err := encodeTileFromImage(img, bounds.Min.X+tx*8, bounds.Min.Y+ty*8, pal, spec.Path, tx, ty)
				if err != nil {
					return nil, err
				}
				rawTiles[ty*tilesX+tx] = tile
			}
		}
	} else {
		grid := extractNRGBAGrid(img, chroma)
		if spec.TargetWidth > 0 && spec.TargetHeight > 0 && (spec.TargetWidth != grid.w || spec.TargetHeight != grid.h) {
			grid = resizePixelGrid(grid, spec.TargetWidth, spec.TargetHeight, sMode)
			w, h = grid.w, grid.h
		}
		normalizeGridAlpha(&grid)

		rawTiles, err = quantizeAndEncodeGrid(grid, pal, qMode, spec.AutoPalette, spec.Path)
		if err != nil {
			return nil, err
		}
	}

	tilesX := w / 8
	tilesY := h / 8

	fw, fh, err := resolveFrameDims(kind, spec, w, h)
	if err != nil {
		return nil, fmt.Errorf("bake: image %q (%s): %w", spec.Name, spec.Path, err)
	}

	assetID, constName, err := alloc(prefix, qualifySceneAssetName(sc, spec.Name), kind, sc.ID)
	if err != nil {
		return nil, err
	}

	out := &BakedImage{
		AssetID:     assetID,
		ConstName:   constName,
		Name:        spec.Name,
		Path:        spec.Path,
		Kind:        kind,
		SceneID:     sc.ID,
		Palette:     pal,
		WidthTiles:  uint16(tilesX),
		HeightTiles: uint16(tilesY),
		FrameW:      uint8(fw),
		FrameH:      uint8(fh),
		FrameCount:  uint16((w / fw) * (h / fh)),
		Priority:    spec.Priority,
		Placements:  make([]TilePlacement, tilesX*tilesY),
	}

	dedup := shouldDeduplicateImage(kind, spec, fw, fh)
	if dedup {
		for ty := 0; ty < tilesY; ty++ {
			for tx := 0; tx < tilesX; tx++ {
				idx := ty*tilesX + tx
				pl, isNew, err := sc.Pool.AddDeduplicated(rawTiles[idx], spec.Path, tx, ty)
				if err != nil {
					return nil, err
				}
				out.Placements[idx] = pl
				if isNew {
					if out.StartTile == 0 {
						out.StartTile = pl.TileID
					}
					out.TileBytes = append(out.TileBytes, rawTiles[idx][:]...)
					out.TileCount++
				}
			}
		}
		if kind == KindCutscene {
			out.CutsceneData = make([]byte, 0, tilesX*tilesY*2)
			for _, pl := range out.Placements {
				cell := md.PackCell(pl.TileID, pal.Slot, pl.HFlip, pl.VFlip, spec.Priority)
				out.CutsceneData = append(out.CutsceneData, byte(cell>>8), byte(cell))
			}
		}
		return out, nil
	}

	// Contiguous sprite slicing: frame-major row order, column-major tiles inside each frame.
	fwTiles := fw / 8
	fhTiles := fh / 8
	framesX := tilesX / fwTiles
	framesY := tilesY / fhTiles
	for fy := 0; fy < framesY; fy++ {
		for fx := 0; fx < framesX; fx++ {
			for col := 0; col < fwTiles; col++ {
				for row := 0; row < fhTiles; row++ {
					tx := fx*fwTiles + col
					ty := fy*fhTiles + row
					idx := ty*tilesX + tx
					slot, err := sc.Pool.AddContiguous(rawTiles[idx], spec.Path, tx, ty)
					if err != nil {
						return nil, err
					}
					if out.StartTile == 0 {
						out.StartTile = slot
					}
					out.Placements[idx] = TilePlacement{TileID: slot}
					out.TileBytes = append(out.TileBytes, rawTiles[idx][:]...)
					out.TileCount++
				}
			}
		}
	}
	return out, nil
}

func qualifySceneAssetName(sc *BakedScene, raw string) string {
	if sc.Name == "default" {
		return raw
	}
	if strings.HasPrefix(strings.ToLower(raw), strings.ToLower(sc.Name)) {
		return raw
	}
	return sc.Name + "_" + raw
}

func parseImageKind(k string) (AssetKind, string, error) {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "", "tileset":
		return KindTileset, "Asset", nil
	case "sprite":
		return KindSprite, "Asset", nil
	case "cutscene":
		return KindCutscene, "Asset", nil
	default:
		return KindInvalid, "", fmt.Errorf("unsupported image kind %q (expected tileset, sprite, or cutscene)", k)
	}
}

func resolveFrameDims(kind AssetKind, spec ImageSpec, imgW, imgH int) (int, int, error) {
	fw := spec.FrameW
	fh := spec.FrameH
	if fw == 0 && spec.TileW > 0 {
		fw = spec.TileW * 8
	}
	if fh == 0 && spec.TileH > 0 {
		fh = spec.TileH * 8
	}
	if kind != KindSprite {
		if fw == 0 {
			fw = 8
		}
		if fh == 0 {
			fh = 8
		}
		return fw, fh, nil
	}
	if fw == 0 {
		if imgW <= 32 {
			fw = imgW
		} else {
			fw = 8
		}
	}
	if fh == 0 {
		if imgH <= 32 {
			fh = imgH
		} else {
			fh = 8
		}
	}
	if fw < 8 || fw > 32 || fw%8 != 0 || fh < 8 || fh > 32 || fh%8 != 0 {
		return 0, 0, fmt.Errorf("sprite frame %dx%d must be 8..32 px multiples of 8 (1..4 VDP tiles)", fw, fh)
	}
	if imgW%fw != 0 || imgH%fh != 0 {
		return 0, 0, fmt.Errorf("sprite image %dx%d is not divisible by frame size %dx%d", imgW, imgH, fw, fh)
	}
	return fw, fh, nil
}

func shouldDeduplicateImage(kind AssetKind, spec ImageSpec, fw, fh int) bool {
	if spec.Deduplicate != nil {
		return *spec.Deduplicate
	}
	if kind == KindSprite && (fw > 8 || fh > 8) {
		return false
	}
	return true
}

func decodePNGFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("bake: open PNG %q: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("bake: decode PNG %q: %w", path, err)
	}
	return img, nil
}

func encodeTileFromImage(img image.Image, px0, py0 int, pal *BakedPalette, filename string, tx, ty int) ([md.TileBytes]byte, error) {
	return encodeTileStrict(pal, filename, tx, ty, func(x, y int) (uint16, bool) {
		bgr, _, _, _, opaque := quantizeColorRGBA(img.At(px0+x, py0+y))
		return bgr, opaque
	})
}

func encodeTileStrict(pal *BakedPalette, filename string, tx, ty int, pixelBGR func(x, y int) (uint16, bool)) ([md.TileBytes]byte, error) {
	var tile [md.TileBytes]byte
	tileSeen := make(map[uint16]struct{})
	var offending []uint16

	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			bgr, opaque := pixelBGR(x, y)
			var nib uint8
			if opaque {
				tileSeen[bgr] = struct{}{}
				idx, ok := pal.colorToIdx[bgr]
				if !ok {
					if pal.Explicit || pal.ColorCount >= MaxOpaqueColorsPerPalette {
						offending = appendUniqueColor(offending, bgr)
						continue
					}
					pal.ColorCount++
					idx = uint8(pal.ColorCount)
					pal.Colors[idx] = bgr
					pal.colorToIdx[bgr] = idx
				}
				nib = idx
			}
			setTileNibble(&tile, x, y, nib)
		}
	}

	if len(offending) > 0 {
		reason := fmt.Sprintf("uses color(s) missing from explicit palette %q (slot %d)", pal.Name, pal.Slot)
		if !pal.Explicit || len(tileSeen) > MaxOpaqueColorsPerPalette || pal.ColorCount >= MaxOpaqueColorsPerPalette {
			reason = fmt.Sprintf("exceeds %d opaque colors for palette %q (slot %d; index 0 is transparent)",
				MaxOpaqueColorsPerPalette, pal.Name, pal.Slot)
		}
		return tile, fmt.Errorf("bake: %s at tile (%d, %d) %s; offending BGR333 colors: %s",
			filename, tx, ty, reason, formatColorList(offending))
	}
	return tile, nil
}

func setTileNibble(tile *[md.TileBytes]byte, x, y int, nib uint8) {
	byteOff := y*4 + (x >> 1)
	if (x & 1) == 0 {
		tile[byteOff] |= nib << 4
	} else {
		tile[byteOff] |= nib & 0x0F
	}
}

func appendUniqueColor(list []uint16, c uint16) []uint16 {
	for _, existing := range list {
		if existing == c {
			return list
		}
	}
	return append(list, c)
}

func formatColorList(colors []uint16) string {
	sorted := append([]uint16(nil), colors...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	parts := make([]string, len(sorted))
	for i, c := range sorted {
		r3 := (c >> 1) & 0x07
		g3 := (c >> 5) & 0x07
		b3 := (c >> 9) & 0x07
		parts[i] = fmt.Sprintf("0x%03X(rgb333=%d,%d,%d)", c, r3, g3, b3)
	}
	return strings.Join(parts, ", ")
}

// QuantizeColorRGBA quantizes any standard color.Color to Mega Drive 9-bit BGR333
// (0..7 per channel). Alpha below 50% maps to transparent (opaque=false, index 0).
func QuantizeColorRGBA(c color.Color) (bgr333 uint16, r3, g3, b3 uint8, opaque bool) {
	return quantizeColorRGBA(c)
}

func quantizeColorRGBA(c color.Color) (bgr333 uint16, r3, g3, b3 uint8, opaque bool) {
	r, g, b, a := c.RGBA()
	if a < 0x8000 {
		return 0, 0, 0, 0, false
	}
	var r8, g8, b8 uint8
	if a == 0xFFFF {
		r8 = uint8(r >> 8)
		g8 = uint8(g >> 8)
		b8 = uint8(b >> 8)
	} else {
		r8 = uint8(min((r*255)/a, 255))
		g8 = uint8(min((g*255)/a, 255))
		b8 = uint8(min((b*255)/a, 255))
	}
	r3 = r8 >> 5
	g3 = g8 >> 5
	b3 = b8 >> 5
	return md.PackBGR333(r3, g3, b3), r3, g3, b3, true
}

func parseManifestColor(s string) (uint16, error) {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(strings.ToLower(t), "rgb333:") {
		parts := strings.Split(strings.TrimSpace(t[len("rgb333:"):]), ",")
		if len(parts) != 3 {
			return 0, fmt.Errorf("expected rgb333:r,g,b")
		}
		var ch [3]uint8
		for i, p := range parts {
			v, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil || v < 0 || v > 7 {
				return 0, fmt.Errorf("rgb333 channel %q must be 0..7", p)
			}
			ch[i] = uint8(v)
		}
		return md.PackBGR333(ch[0], ch[1], ch[2]), nil
	}
	if strings.HasPrefix(strings.ToLower(t), "0x") {
		v, err := strconv.ParseUint(t[2:], 16, 16)
		if err != nil {
			return 0, fmt.Errorf("invalid hex BGR333 word %q: %w", s, err)
		}
		return uint16(v) & 0x0EEE, nil
	}
	if strings.HasPrefix(t, "#") {
		hexStr := t[1:]
		switch len(hexStr) {
		case 3:
			r, err1 := strconv.ParseUint(hexStr[0:1], 16, 8)
			g, err2 := strconv.ParseUint(hexStr[1:2], 16, 8)
			b, err3 := strconv.ParseUint(hexStr[2:3], 16, 8)
			if err1 != nil || err2 != nil || err3 != nil {
				return 0, fmt.Errorf("invalid #RGB color %q", s)
			}
			return md.PackBGR333(uint8((r*17)>>5), uint8((g*17)>>5), uint8((b*17)>>5)), nil
		case 6, 8:
			v, err := strconv.ParseUint(hexStr[:6], 16, 32)
			if err != nil {
				return 0, fmt.Errorf("invalid #RRGGBB color %q: %w", s, err)
			}
			r8 := uint8((v >> 16) & 0xFF)
			g8 := uint8((v >> 8) & 0xFF)
			b8 := uint8(v & 0xFF)
			return md.PackBGR333(r8>>5, g8>>5, b8>>5), nil
		}
	}
	return 0, fmt.Errorf("unsupported color format %q (use #RRGGBB, #RGB, rgb333:r,g,b, or 0xBGR)", s)
}

func isBlankTile(tile [md.TileBytes]byte) bool {
	for _, b := range tile {
		if b != 0 {
			return false
		}
	}
	return true
}

func tilePixel(tile [md.TileBytes]byte, x, y int) uint8 {
	b := tile[y*4+(x>>1)]
	if (x & 1) == 0 {
		return (b >> 4) & 0x0F
	}
	return b & 0x0F
}

func flipTile(tile [md.TileBytes]byte, hFlip, vFlip bool) [md.TileBytes]byte {
	if !hFlip && !vFlip {
		return tile
	}
	var out [md.TileBytes]byte
	for y := 0; y < 8; y++ {
		sy := y
		if vFlip {
			sy = 7 - y
		}
		for x := 0; x < 8; x++ {
			sx := x
			if hFlip {
				sx = 7 - x
			}
			pix := tilePixel(tile, sx, sy)
			byteOff := y*4 + (x >> 1)
			if (x & 1) == 0 {
				out[byteOff] |= pix << 4
			} else {
				out[byteOff] |= pix
			}
		}
	}
	return out
}

func canonicalTileKey(tile [md.TileBytes]byte) [md.TileBytes]byte {
	best := tile
	for _, orient := range [3][2]bool{{true, false}, {false, true}, {true, true}} {
		cand := flipTile(tile, orient[0], orient[1])
		if compareTiles(cand, best) < 0 {
			best = cand
		}
	}
	return best
}

func compareTiles(a, b [md.TileBytes]byte) int {
	for i := 0; i < len(a); i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

func matchOrientation(stored, target [md.TileBytes]byte) (hFlip, vFlip, ok bool) {
	for _, orient := range [4][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
		if flipTile(stored, orient[0], orient[1]) == target {
			return orient[0], orient[1], true
		}
	}
	return false, false, false
}

// mdBGR333Levels lists the 8 exact 8-bit DAC output levels per channel for Mega Drive 9-bit BGR333.
var mdBGR333Levels = [8]uint8{0x00, 0x24, 0x49, 0x6D, 0x92, 0xB6, 0xDB, 0xFF}

var bayer4x4 = [4][4]int{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

type quantizeMode uint8

const (
	quantNone quantizeMode = iota
	quantBGR333
	quantBayer4
)

type scaleMode uint8

const (
	scaleBox scaleMode = iota
	scaleNearest
)

type chromaKeySpec struct {
	enabled bool
	r, g, b uint8
	tol     int
}

type pixelGrid struct {
	w, h   int
	pixels []color.NRGBA
}

func parseQuantizeMode(s string) (quantizeMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "none":
		return quantNone, nil
	case "bgr333":
		return quantBGR333, nil
	case "bayer4":
		return quantBayer4, nil
	default:
		return quantNone, fmt.Errorf("unsupported quantize mode %q (expected none, bgr333, or bayer4)", s)
	}
}

func parseScaleMode(s string) (scaleMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "box":
		return scaleBox, nil
	case "nearest":
		return scaleNearest, nil
	default:
		return scaleBox, fmt.Errorf("unsupported scale_mode %q (expected box or nearest)", s)
	}
}

func parseChromaKeySpec(raw string, tol int) (chromaKeySpec, error) {
	if tol < 0 {
		return chromaKeySpec{}, fmt.Errorf("chroma_key_tolerance %d must be >= 0", tol)
	}
	t := strings.TrimSpace(raw)
	if t == "" {
		return chromaKeySpec{}, nil
	}
	if strings.HasPrefix(t, "#") {
		hexStr := t[1:]
		switch len(hexStr) {
		case 3:
			r, err1 := strconv.ParseUint(hexStr[0:1], 16, 8)
			g, err2 := strconv.ParseUint(hexStr[1:2], 16, 8)
			b, err3 := strconv.ParseUint(hexStr[2:3], 16, 8)
			if err1 != nil || err2 != nil || err3 != nil {
				return chromaKeySpec{}, fmt.Errorf("invalid #RGB chroma_key %q", raw)
			}
			return chromaKeySpec{enabled: true, r: uint8(r * 17), g: uint8(g * 17), b: uint8(b * 17), tol: tol}, nil
		case 6, 8:
			v, err := strconv.ParseUint(hexStr[:6], 16, 32)
			if err != nil {
				return chromaKeySpec{}, fmt.Errorf("invalid #RRGGBB chroma_key %q: %w", raw, err)
			}
			return chromaKeySpec{
				enabled: true,
				r:       uint8((v >> 16) & 0xFF),
				g:       uint8((v >> 8) & 0xFF),
				b:       uint8(v & 0xFF),
				tol:     tol,
			}, nil
		}
	}
	bgr, err := parseManifestColor(t)
	if err != nil {
		return chromaKeySpec{}, fmt.Errorf("invalid chroma_key %q: %w", raw, err)
	}
	r8, g8, b8 := bgr333ToRGB8(bgr)
	return chromaKeySpec{enabled: true, r: r8, g: g8, b: b8, tol: tol}, nil
}

func matchesChromaKey(r, g, b uint8, ck chromaKeySpec) bool {
	if !ck.enabled {
		return false
	}
	dr := int(r) - int(ck.r)
	if dr < 0 {
		dr = -dr
	}
	dg := int(g) - int(ck.g)
	if dg < 0 {
		dg = -dg
	}
	db := int(b) - int(ck.b)
	if db < 0 {
		db = -db
	}
	return dr <= ck.tol && dg <= ck.tol && db <= ck.tol
}

func extractNRGBAGrid(img image.Image, ck chromaKeySpec) pixelGrid {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	pixels := make([]color.NRGBA, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b, a := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			if a == 0 {
				continue
			}
			var r8, g8, b8, a8 uint8
			if a == 0xFFFF {
				r8 = uint8(r >> 8)
				g8 = uint8(g >> 8)
				b8 = uint8(b >> 8)
				a8 = 255
			} else {
				r8 = uint8(min((r*255)/a, 255))
				g8 = uint8(min((g*255)/a, 255))
				b8 = uint8(min((b*255)/a, 255))
				a8 = uint8(min((a*255+0x7FFF)/0xFFFF, 255))
				if a >= 0x8000 && a8 < 128 {
					a8 = 128
				}
				if a < 0x8000 && a8 >= 128 {
					a8 = 127
				}
			}
			if matchesChromaKey(r8, g8, b8, ck) {
				continue
			}
			pixels[y*w+x] = color.NRGBA{R: r8, G: g8, B: b8, A: a8}
		}
	}
	return pixelGrid{w: w, h: h, pixels: pixels}
}

func resizePixelGrid(src pixelGrid, dstW, dstH int, mode scaleMode) pixelGrid {
	dst := pixelGrid{
		w:      dstW,
		h:      dstH,
		pixels: make([]color.NRGBA, dstW*dstH),
	}
	if mode == scaleNearest {
		for dy := 0; dy < dstH; dy++ {
			sy := ((2*dy + 1) * src.h) / (2 * dstH)
			if sy >= src.h {
				sy = src.h - 1
			}
			for dx := 0; dx < dstW; dx++ {
				sx := ((2*dx + 1) * src.w) / (2 * dstW)
				if sx >= src.w {
					sx = src.w - 1
				}
				dst.pixels[dy*dstW+dx] = src.pixels[sy*src.w+sx]
			}
		}
		return dst
	}

	// Box filter weighting opaque coverage cleanly to avoid transparent/chroma-key fringe bleed.
	scaleX := float64(src.w) / float64(dstW)
	scaleY := float64(src.h) / float64(dstH)
	for dy := 0; dy < dstH; dy++ {
		fy0 := float64(dy) * scaleY
		fy1 := float64(dy+1) * scaleY
		iy0 := int(math.Floor(fy0))
		iy1 := int(math.Ceil(fy1))
		if iy0 < 0 {
			iy0 = 0
		}
		if iy1 > src.h {
			iy1 = src.h
		}
		for dx := 0; dx < dstW; dx++ {
			fx0 := float64(dx) * scaleX
			fx1 := float64(dx+1) * scaleX
			ix0 := int(math.Floor(fx0))
			ix1 := int(math.Ceil(fx1))
			if ix0 < 0 {
				ix0 = 0
			}
			if ix1 > src.w {
				ix1 = src.w
			}

			var totalW, alphaW, sumR, sumG, sumB float64
			for sy := iy0; sy < iy1; sy++ {
				wy := math.Min(fy1, float64(sy+1)) - math.Max(fy0, float64(sy))
				if wy <= 0 {
					continue
				}
				rowOff := sy * src.w
				for sx := ix0; sx < ix1; sx++ {
					wx := math.Min(fx1, float64(sx+1)) - math.Max(fx0, float64(sx))
					if wx <= 0 {
						continue
					}
					w := wx * wy
					totalW += w
					p := src.pixels[rowOff+sx]
					if p.A == 0 {
						continue
					}
					aw := w * (float64(p.A) / 255.0)
					alphaW += aw
					sumR += aw * float64(p.R)
					sumG += aw * float64(p.G)
					sumB += aw * float64(p.B)
				}
			}
			if totalW > 0 && alphaW/totalW >= 0.5 && alphaW > 0 {
				dst.pixels[dy*dstW+dx] = color.NRGBA{
					R: clampRoundUint8(sumR / alphaW),
					G: clampRoundUint8(sumG / alphaW),
					B: clampRoundUint8(sumB / alphaW),
					A: 255,
				}
			}
		}
	}
	return dst
}

func normalizeGridAlpha(g *pixelGrid) {
	for i := range g.pixels {
		if g.pixels[i].A < 128 {
			g.pixels[i] = color.NRGBA{}
		} else {
			g.pixels[i].A = 255
		}
	}
}

func clampRoundUint8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func snapChannelBGR333(v uint8) uint8 {
	bestIdx := uint8(0)
	bestDist := 256
	for i := 0; i < 8; i++ {
		d := int(v) - int(mdBGR333Levels[i])
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			bestDist = d
			bestIdx = uint8(i)
		}
	}
	return bestIdx
}

func snapRGBToBGR333(r, g, b uint8) uint16 {
	return md.PackBGR333(snapChannelBGR333(r), snapChannelBGR333(g), snapChannelBGR333(b))
}

func bgr333ToRGB8(bgr uint16) (uint8, uint8, uint8) {
	r3 := (bgr >> 1) & 0x07
	g3 := (bgr >> 5) & 0x07
	b3 := (bgr >> 9) & 0x07
	return mdBGR333Levels[r3], mdBGR333Levels[g3], mdBGR333Levels[b3]
}

func perceptualDist2(r1, g1, b1, r2, g2, b2 uint8) int64 {
	dr := int64(r1) - int64(r2)
	dg := int64(g1) - int64(g2)
	db := int64(b1) - int64(b2)
	return 3*dr*dr + 4*dg*dg + 2*db*db
}

func quantizeAndEncodeGrid(grid pixelGrid, pal *BakedPalette, qMode quantizeMode, autoPalette bool, filename string) ([][md.TileBytes]byte, error) {
	if autoPalette {
		if !pal.Explicit && pal.ColorCount < MaxOpaqueColorsPerPalette {
			populateAutoPalette(grid, pal)
		}
		return encodeTilesMapped(grid, pal, qMode == quantBayer4, filename)
	}

	if qMode == quantBayer4 {
		if !pal.Explicit {
			if _, err := encodeGridStrict(grid, pal, true, filename); err != nil {
				return nil, err
			}
		}
		return encodeTilesMapped(grid, pal, true, filename)
	}

	return encodeGridStrict(grid, pal, qMode == quantBGR333, filename)
}

func encodeGridStrict(grid pixelGrid, pal *BakedPalette, snapTrue bool, filename string) ([][md.TileBytes]byte, error) {
	tilesX := grid.w / 8
	tilesY := grid.h / 8
	rawTiles := make([][md.TileBytes]byte, tilesX*tilesY)
	for ty := 0; ty < tilesY; ty++ {
		for tx := 0; tx < tilesX; tx++ {
			tile, err := encodeTileStrict(pal, filename, tx, ty, func(x, y int) (uint16, bool) {
				p := grid.pixels[(ty*8+y)*grid.w+(tx*8+x)]
				if p.A < 128 {
					return 0, false
				}
				if snapTrue {
					return snapRGBToBGR333(p.R, p.G, p.B), true
				}
				return md.PackBGR333(p.R>>5, p.G>>5, p.B>>5), true
			})
			if err != nil {
				return nil, err
			}
			rawTiles[ty*tilesX+tx] = tile
		}
	}
	return rawTiles, nil
}

type histBucket struct {
	count int64
	sumR  int64
	sumG  int64
	sumB  int64
}

type colorClusterEntry struct {
	key   uint16
	count int64
	sumR  int64
	sumG  int64
	sumB  int64
	avgR  uint8
	avgG  uint8
	avgB  uint8
}

func populateAutoPalette(grid pixelGrid, pal *BakedPalette) {
	remaining := MaxOpaqueColorsPerPalette - pal.ColorCount
	if remaining <= 0 {
		return
	}

	var seenBGR [512]bool
	var uniqueNew []uint16
	var hist [32768]histBucket

	for _, p := range grid.pixels {
		if p.A < 128 {
			continue
		}
		bgr := snapRGBToBGR333(p.R, p.G, p.B)
		if _, exists := pal.colorToIdx[bgr]; exists {
			continue
		}
		bIdx := (int((bgr>>9)&7) << 6) | (int((bgr>>5)&7) << 3) | int((bgr>>1)&7)
		if !seenBGR[bIdx] {
			seenBGR[bIdx] = true
			uniqueNew = append(uniqueNew, bgr)
		}
		k5 := (int(p.R>>3) << 10) | (int(p.G>>3) << 5) | int(p.B>>3)
		hist[k5].count++
		hist[k5].sumR += int64(p.R)
		hist[k5].sumG += int64(p.G)
		hist[k5].sumB += int64(p.B)
	}

	if len(uniqueNew) == 0 {
		return
	}
	if len(uniqueNew) <= remaining {
		sortBGR333Deterministic(uniqueNew)
		addColorsToPalette(pal, uniqueNew)
		return
	}

	entries := make([]colorClusterEntry, 0, 1024)
	for k := 0; k < len(hist); k++ {
		if hist[k].count == 0 {
			continue
		}
		c := hist[k].count
		entries = append(entries, colorClusterEntry{
			key:   uint16(k),
			count: c,
			sumR:  hist[k].sumR,
			sumG:  hist[k].sumG,
			sumB:  hist[k].sumB,
			avgR:  uint8(hist[k].sumR / c),
			avgG:  uint8(hist[k].sumG / c),
			avgB:  uint8(hist[k].sumB / c),
		})
	}

	centroids := medianCutBGR333(entries, remaining)
	centroids = refineCentroidsKMeans(entries, centroids, pal.colorToIdx, remaining)
	sortBGR333Deterministic(centroids)
	addColorsToPalette(pal, centroids)
}

func addColorsToPalette(pal *BakedPalette, colors []uint16) {
	for _, bgr := range colors {
		if pal.ColorCount >= MaxOpaqueColorsPerPalette {
			return
		}
		if _, exists := pal.colorToIdx[bgr]; exists {
			continue
		}
		pal.ColorCount++
		idx := uint8(pal.ColorCount)
		pal.Colors[idx] = bgr
		pal.colorToIdx[bgr] = idx
	}
}

func sortBGR333Deterministic(colors []uint16) {
	sort.Slice(colors, func(i, j int) bool {
		r1, g1, b1 := bgr333ToRGB8(colors[i])
		r2, g2, b2 := bgr333ToRGB8(colors[j])
		l1 := 3*int(r1) + 4*int(g1) + 2*int(b1)
		l2 := 3*int(r2) + 4*int(g2) + 2*int(b2)
		if l1 != l2 {
			return l1 < l2
		}
		return colors[i] < colors[j]
	})
}

func medianCutBGR333(entries []colorClusterEntry, target int) []uint16 {
	type bucket struct {
		items []colorClusterEntry
		sse   float64
		axis  int
	}
	analyze := func(items []colorClusterEntry) bucket {
		var totalC, sR, sG, sB int64
		for _, it := range items {
			totalC += it.count
			sR += it.sumR
			sG += it.sumG
			sB += it.sumB
		}
		mR := float64(sR) / float64(totalC)
		mG := float64(sG) / float64(totalC)
		mB := float64(sB) / float64(totalC)
		var vR, vG, vB float64
		for _, it := range items {
			fc := float64(it.count)
			dr := float64(it.avgR) - mR
			dg := float64(it.avgG) - mG
			db := float64(it.avgB) - mB
			vR += fc * 3.0 * dr * dr
			vG += fc * 4.0 * dg * dg
			vB += fc * 2.0 * db * db
		}
		axis := 0
		maxV := vR
		if vG > maxV {
			maxV = vG
			axis = 1
		}
		if vB > maxV {
			axis = 2
		}
		return bucket{items: items, sse: vR + vG + vB, axis: axis}
	}

	buckets := []bucket{analyze(entries)}
	for len(buckets) < target {
		bestIdx := -1
		bestSSE := -1.0
		for i, b := range buckets {
			if len(b.items) > 1 && b.sse > bestSSE {
				bestSSE = b.sse
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		b := buckets[bestIdx]
		items := append([]colorClusterEntry(nil), b.items...)
		sort.Slice(items, func(i, j int) bool {
			ai, aj := channelOfEntry(items[i], b.axis), channelOfEntry(items[j], b.axis)
			if ai != aj {
				return ai < aj
			}
			return items[i].key < items[j].key
		})
		split := optimalVarianceSplit(items)
		left := analyze(items[:split])
		right := analyze(items[split:])
		buckets[bestIdx] = left
		buckets = append(buckets, right)
	}

	out := make([]uint16, 0, len(buckets))
	seen := make(map[uint16]bool, len(buckets))
	for _, b := range buckets {
		var totalC, sR, sG, sB int64
		for _, it := range b.items {
			totalC += it.count
			sR += it.sumR
			sG += it.sumG
			sB += it.sumB
		}
		bgr := snapRGBToBGR333(
			uint8((sR+totalC/2)/totalC),
			uint8((sG+totalC/2)/totalC),
			uint8((sB+totalC/2)/totalC),
		)
		if !seen[bgr] {
			seen[bgr] = true
			out = append(out, bgr)
		}
	}
	return out
}

func channelOfEntry(e colorClusterEntry, axis int) uint8 {
	switch axis {
	case 0:
		return e.avgR
	case 1:
		return e.avgG
	default:
		return e.avgB
	}
}

func optimalVarianceSplit(items []colorClusterEntry) int {
	n := len(items)
	if n <= 2 {
		return 1
	}
	var totC int64
	var totR, totG, totB, totSq float64
	for _, it := range items {
		fc := float64(it.count)
		totC += it.count
		totR += float64(it.sumR)
		totG += float64(it.sumG)
		totB += float64(it.sumB)
		totSq += fc * (3.0*float64(it.avgR)*float64(it.avgR) +
			4.0*float64(it.avgG)*float64(it.avgG) +
			2.0*float64(it.avgB)*float64(it.avgB))
	}

	bestSplit := n / 2
	bestErr := math.MaxFloat64
	var lC int64
	var lR, lG, lB, lSq float64
	for i := 0; i < n-1; i++ {
		it := items[i]
		fc := float64(it.count)
		lC += it.count
		lR += float64(it.sumR)
		lG += float64(it.sumG)
		lB += float64(it.sumB)
		lSq += fc * (3.0*float64(it.avgR)*float64(it.avgR) +
			4.0*float64(it.avgG)*float64(it.avgG) +
			2.0*float64(it.avgB)*float64(it.avgB))

		rC := totC - lC
		if lC == 0 || rC == 0 {
			continue
		}
		rR := totR - lR
		rG := totG - lG
		rB := totB - lB
		rSq := totSq - lSq

		lErr := lSq - (3.0*lR*lR+4.0*lG*lG+2.0*lB*lB)/float64(lC)
		rErr := rSq - (3.0*rR*rR+4.0*rG*rG+2.0*rB*rB)/float64(rC)
		if lErr+rErr < bestErr {
			bestErr = lErr + rErr
			bestSplit = i + 1
		}
	}
	return bestSplit
}

func refineCentroidsKMeans(entries []colorClusterEntry, centroids []uint16, locked map[uint16]uint8, target int) []uint16 {
	fillMissing := func(cur []uint16) []uint16 {
		used := make(map[uint16]bool, len(cur))
		dedup := make([]uint16, 0, target)
		for _, c := range cur {
			if _, isLocked := locked[c]; isLocked || used[c] {
				continue
			}
			used[c] = true
			dedup = append(dedup, c)
		}
		for len(dedup) < target {
			bestBGR := uint16(0)
			bestScore := int64(-1)
			for _, e := range entries {
				cand := snapRGBToBGR333(e.avgR, e.avgG, e.avgB)
				if _, isLocked := locked[cand]; isLocked || used[cand] {
					continue
				}
				minD := int64(math.MaxInt64)
				for _, c := range dedup {
					cr, cg, cb := bgr333ToRGB8(c)
					if d := perceptualDist2(e.avgR, e.avgG, e.avgB, cr, cg, cb); d < minD {
						minD = d
					}
				}
				if minD == math.MaxInt64 {
					minD = 1
				}
				score := e.count * minD
				if score > bestScore || (score == bestScore && cand < bestBGR) {
					bestScore = score
					bestBGR = cand
				}
			}
			if bestScore < 0 {
				break
			}
			used[bestBGR] = true
			dedup = append(dedup, bestBGR)
		}
		return dedup
	}

	centroids = fillMissing(centroids)
	if len(centroids) == 0 {
		return centroids
	}

	for iter := 0; iter < 6; iter++ {
		k := len(centroids)
		cRGB := make([][3]uint8, k)
		for i, c := range centroids {
			r, g, b := bgr333ToRGB8(c)
			cRGB[i] = [3]uint8{r, g, b}
		}
		sumC := make([]int64, k)
		sumR := make([]int64, k)
		sumG := make([]int64, k)
		sumB := make([]int64, k)

		for _, e := range entries {
			bestI := 0
			bestD := int64(math.MaxInt64)
			for i := 0; i < k; i++ {
				d := perceptualDist2(e.avgR, e.avgG, e.avgB, cRGB[i][0], cRGB[i][1], cRGB[i][2])
				if d < bestD || (d == bestD && centroids[i] < centroids[bestI]) {
					bestD = d
					bestI = i
				}
			}
			sumC[bestI] += e.count
			sumR[bestI] += e.sumR
			sumG[bestI] += e.sumG
			sumB[bestI] += e.sumB
		}

		next := make([]uint16, 0, k)
		for i := 0; i < k; i++ {
			if sumC[i] == 0 {
				continue
			}
			bgr := snapRGBToBGR333(
				uint8((sumR[i]+sumC[i]/2)/sumC[i]),
				uint8((sumG[i]+sumC[i]/2)/sumC[i]),
				uint8((sumB[i]+sumC[i]/2)/sumC[i]),
			)
			next = append(next, bgr)
		}
		next = fillMissing(next)
		if len(next) == len(centroids) {
			same := true
			for i := range next {
				if next[i] != centroids[i] {
					same = false
					break
				}
			}
			centroids = next
			if same {
				break
			}
		} else {
			centroids = next
		}
	}
	return centroids
}

type ditherPlan struct {
	idx1 uint8
	idx2 uint8
	k    uint8
}

func encodeTilesMapped(grid pixelGrid, pal *BakedPalette, bayer4 bool, filename string) ([][md.TileBytes]byte, error) {
	tilesX := grid.w / 8
	tilesY := grid.h / 8
	rawTiles := make([][md.TileBytes]byte, tilesX*tilesY)

	if pal.ColorCount == 0 {
		for _, p := range grid.pixels {
			if p.A >= 128 {
				return nil, fmt.Errorf("bake: %s uses palette %q with 0 opaque colors", filename, pal.Name)
			}
		}
		return rawTiles, nil
	}

	nColors := pal.ColorCount
	palRGB := make([][3]uint8, nColors)
	for i := 0; i < nColors; i++ {
		r, g, b := bgr333ToRGB8(pal.Colors[i+1])
		palRGB[i] = [3]uint8{r, g, b}
	}

	cache := make(map[uint32]ditherPlan, 256)
	lookup := func(r, g, b uint8) ditherPlan {
		key := (uint32(r) << 16) | (uint32(g) << 8) | uint32(b)
		if plan, ok := cache[key]; ok {
			return plan
		}

		// Nearest single palette color.
		bestIdx := 0
		bestD := int64(math.MaxInt64)
		for i := 0; i < nColors; i++ {
			d := perceptualDist2(r, g, b, palRGB[i][0], palRGB[i][1], palRGB[i][2])
			if d < bestD {
				bestD = d
				bestIdx = i
			}
		}
		plan := ditherPlan{idx1: uint8(bestIdx + 1), idx2: uint8(bestIdx + 1), k: 0}
		if !bayer4 || bestD == 0 || nColors == 1 {
			cache[key] = plan
			return plan
		}

		// Yliluoma ordered 2-color pair selection in perceptual RGB space (wR=3, wG=4, wB=2).
		bestErr := bestD
		for i := 0; i < nColors; i++ {
			ar, ag, ab := int64(palRGB[i][0]), int64(palRGB[i][1]), int64(palRGB[i][2])
			for j := i + 1; j < nColors; j++ {
				br, bg, bb := int64(palRGB[j][0]), int64(palRGB[j][1]), int64(palRGB[j][2])
				dr, dg, db := br-ar, bg-ag, bb-ab
				denom := 3*dr*dr + 4*dg*dg + 2*db*db
				if denom == 0 {
					continue
				}
				numer := 3*(int64(r)-ar)*dr + 4*(int64(g)-ag)*dg + 2*(int64(b)-ab)*db
				var kv int64
				if numer <= 0 {
					kv = 0
				} else if numer >= denom {
					kv = 16
				} else {
					kv = (numer*32 + denom) / (2 * denom)
					if kv > 16 {
						kv = 16
					}
				}
				mixR := uint8((ar*(16-kv) + br*kv + 8) >> 4)
				mixG := uint8((ag*(16-kv) + bg*kv + 8) >> 4)
				mixB := uint8((ab*(16-kv) + bb*kv + 8) >> 4)
				errScore := perceptualDist2(r, g, b, mixR, mixG, mixB) + denom/64
				if errScore < bestErr {
					bestErr = errScore
					plan = ditherPlan{
						idx1: uint8(i + 1),
						idx2: uint8(j + 1),
						k:    uint8(kv),
					}
				}
			}
		}
		cache[key] = plan
		return plan
	}

	for ty := 0; ty < tilesY; ty++ {
		for tx := 0; tx < tilesX; tx++ {
			var tile [md.TileBytes]byte
			for ly := 0; ly < 8; ly++ {
				py := ty*8 + ly
				rowOff := py * grid.w
				for lx := 0; lx < 8; lx++ {
					px := tx*8 + lx
					p := grid.pixels[rowOff+px]
					if p.A < 128 {
						continue
					}
					plan := lookup(p.R, p.G, p.B)
					nib := plan.idx1
					if bayer4 && bayer4x4[py&3][px&3] < int(plan.k) {
						nib = plan.idx2
					}
					setTileNibble(&tile, lx, ly, nib)
				}
			}
			rawTiles[ty*tilesX+tx] = tile
		}
	}
	return rawTiles, nil
}
