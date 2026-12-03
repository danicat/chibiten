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

package ir

import (
	"encoding/binary"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"image/png"
	"math"
	"os"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/hal/md"
)

const ebitenrtPkgSuffix = "/internal/ebitenrt"

const (
	ebitenAssetFlagPrio      uint8 = 1 << 0
	ebitenAssetFlagShadow    uint8 = 1 << 1
	ebitenAssetFlagHighlight uint8 = 1 << 2
	ebitenAssetFlagHCell     uint8 = 1 << 3
	ebitenAssetFlagHLine     uint8 = 1 << 4
	ebitenAssetFlagV2Tile    uint8 = 1 << 5
)

const (
	ebitenAssetsGlobalName   = "__chibiten_ebiten_assets"
	ebitenTilesGlobalName    = "__chibiten_ebiten_tiles"
	ebitenPalettesGlobalName = "__chibiten_ebiten_palettes"
	ebitenGameGlobalName     = "__chibiten_ebiten_game"
)

type ebitenBakedGlobals struct {
	ready    bool
	assets   *Global
	tiles    *Global
	palettes *Global
}

func isExcludedExternalPkg(p *packages.Package) bool {
	if p == nil {
		return true
	}
	pkgPath := p.PkgPath
	if pkgPath == "unsafe" || (p.Module == nil && !strings.Contains(pkgPath, ".")) {
		return true
	}
	if strings.HasPrefix(pkgPath, "github.com/hajimehoshi/ebiten/v2") ||
		strings.HasPrefix(pkgPath, "github.com/ebitengine/") ||
		strings.HasPrefix(pkgPath, "golang.org/x/") {
		return true
	}
	return false
}

func namedPkgAndName(t types.Type) (pkgPath, name string, ok bool) {
	if t == nil {
		return "", "", false
	}
	t = types.Unalias(t)
	n, isNamed := t.(*types.Named)
	if !isNamed || n.Obj() == nil || n.Obj().Pkg() == nil {
		return "", "", false
	}
	return n.Obj().Pkg().Path(), n.Obj().Name(), true
}

func isEbitenMappedInterface(t types.Type) bool {
	pkgPath, name, ok := namedPkgAndName(t)
	if !ok {
		return false
	}
	switch pkgPath {
	case "image":
		return name == "Image"
	case "image/color":
		return name == "Color"
	case "io":
		return name == "Reader"
	}
	return false
}

func isEbitenImageType(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		pkgPath, name, okN := namedPkgAndName(ptr.Elem())
		return okN && pkgPath == "github.com/hajimehoshi/ebiten/v2" && name == "Image"
	}
	pkgPath, name, okN := namedPkgAndName(t)
	if !okN {
		return false
	}
	return (pkgPath == "github.com/hajimehoshi/ebiten/v2" || pkgPath == "image") && name == "Image"
}

func isEbitenKeyType(t types.Type) bool {
	pkgPath, name, ok := namedPkgAndName(t)
	return ok && pkgPath == "github.com/hajimehoshi/ebiten/v2" && name == "Key"
}

func isFloat32Type(t types.Type) bool {
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	return ok && (b.Kind() == types.Float32 || b.Kind() == types.UntypedFloat)
}

func (l *lowerer) ebitenrtNamedType(name string, buildFallback func() *Type) *Type {
	if l.ebitenrtPkg != nil && l.ebitenrtPkg.Types != nil {
		if obj := l.ebitenrtPkg.Types.Scope().Lookup(name); obj != nil {
			return l.goTypeToIR(obj.Type())
		}
	}
	return buildFallback()
}

func (l *lowerer) ebitenrtImageHandleType() *Type {
	return l.ebitenrtNamedType("ImageHandle", func() *Type {
		return StructType("ImageHandle", []Field{
			{Name: "AssetID", Type: U16Type},
			{Name: "SubX", Type: I16Type},
			{Name: "SubY", Type: I16Type},
			{Name: "SubW", Type: I16Type},
			{Name: "SubH", Type: I16Type},
			{Name: "Flags", Type: U16Type},
		})
	})
}

func (l *lowerer) ebitenrtGeoMType() *Type {
	return l.ebitenrtNamedType("GeoM", func() *Type {
		return StructType("GeoM", []Field{
			{Name: "TX", Type: I16Type},
			{Name: "TY", Type: I16Type},
			{Name: "FlipX", Type: BoolType},
			{Name: "FlipY", Type: BoolType},
		})
	})
}

func (l *lowerer) ebitenrtColorScaleType() *Type {
	return l.ebitenrtNamedType("ColorScale", func() *Type {
		return StructType("ColorScale", []Field{
			{Name: "Active", Type: BoolType},
			{Name: "R", Type: U8Type},
			{Name: "G", Type: U8Type},
			{Name: "B", Type: U8Type},
		})
	})
}

func (l *lowerer) ebitenrtDrawImageOptionsType() *Type {
	return l.ebitenrtNamedType("DrawImageOptions", func() *Type {
		return StructType("DrawImageOptions", []Field{
			{Name: "GeoM", Type: l.ebitenrtGeoMType()},
			{Name: "ColorScale", Type: l.ebitenrtColorScaleType()},
		})
	})
}

func (l *lowerer) ebitenrtAssetDescType() *Type {
	return l.ebitenrtNamedType("AssetDesc", func() *Type {
		return StructType("AssetDesc", []Field{
			{Name: "Role", Type: U8Type},
			{Name: "Pal", Type: U8Type},
			{Name: "Flags", Type: U8Type},
			{Name: "AudioFmt", Type: U8Type},
			{Name: "WidthPx", Type: U16Type},
			{Name: "HeightPx", Type: U16Type},
			{Name: "FrameW", Type: U16Type},
			{Name: "FrameH", Type: U16Type},
			{Name: "FirstTile", Type: U16Type},
			{Name: "TileCount", Type: U16Type},
			{Name: "MapW", Type: U16Type},
			{Name: "MapH", Type: U16Type},
			{Name: "AudioRate", Type: U16Type},
			{Name: "DataWords", Type: SliceType(U16Type)},
			{Name: "AudioBytes", Type: SliceType(U8Type)},
		})
	})
}

func (l *lowerer) imagePointType() *Type {
	return StructType("image.Point", []Field{
		{Name: "X", Type: I32Type},
		{Name: "Y", Type: I32Type},
	})
}

func (l *lowerer) imageRectangleType() *Type {
	pt := l.imagePointType()
	return StructType("image.Rectangle", []Field{
		{Name: "Min", Type: pt},
		{Name: "Max", Type: pt},
	})
}

func (l *lowerer) colorRGBAType() *Type {
	return StructType("color.RGBA", []Field{
		{Name: "R", Type: U8Type},
		{Name: "G", Type: U8Type},
		{Name: "B", Type: U8Type},
		{Name: "A", Type: U8Type},
	})
}

func (l *lowerer) mapEbitenTypeToIR(t types.Type) (*Type, bool) {
	if t == nil {
		return nil, false
	}
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		pkgPath, name, okN := namedPkgAndName(ptr.Elem())
		if !okN {
			return nil, false
		}
		switch {
		case pkgPath == "github.com/hajimehoshi/ebiten/v2" && name == "Image":
			return l.ebitenrtImageHandleType(), true
		case pkgPath == "github.com/hajimehoshi/ebiten/v2/audio" && name == "Context":
			return U8Type, true
		case pkgPath == "github.com/hajimehoshi/ebiten/v2/audio" && name == "Player":
			return U16Type, true
		case pkgPath == "github.com/hajimehoshi/ebiten/v2/audio/wav" && name == "Stream":
			return SliceType(U8Type), true
		case pkgPath == "bytes" && name == "Reader":
			return SliceType(U8Type), true
		}
		return nil, false
	}

	pkgPath, name, okN := namedPkgAndName(t)
	if !okN {
		return nil, false
	}
	switch pkgPath {
	case "github.com/hajimehoshi/ebiten/v2":
		switch name {
		case "Image":
			return l.ebitenrtImageHandleType(), true
		case "GeoM":
			return l.ebitenrtGeoMType(), true
		case "ColorScale":
			return l.ebitenrtColorScaleType(), true
		case "DrawImageOptions":
			return l.ebitenrtDrawImageOptionsType(), true
		case "Key":
			return U16Type, true
		}
	case "github.com/hajimehoshi/ebiten/v2/audio":
		switch name {
		case "Context":
			return U8Type, true
		case "Player":
			return U16Type, true
		}
	case "github.com/hajimehoshi/ebiten/v2/audio/wav":
		if name == "Stream" {
			return SliceType(U8Type), true
		}
	case "bytes":
		if name == "Reader" {
			return SliceType(U8Type), true
		}
	case "io":
		if name == "Reader" {
			return SliceType(U8Type), true
		}
	case "image":
		switch name {
		case "Image":
			return l.ebitenrtImageHandleType(), true
		case "Rectangle":
			return l.imageRectangleType(), true
		case "Point":
			return l.imagePointType(), true
		}
	case "image/color":
		switch name {
		case "RGBA", "NRGBA", "Color", "Gray", "Gray16", "Alpha", "Alpha16", "RGBA64", "NRGBA64":
			return l.colorRGBAType(), true
		}
	}
	return nil, false
}

// mapEbitenKeyToPadMask maps github.com/hajimehoshi/ebiten/v2.Key enum values
// to Mega Drive controller bitmasks.
func mapEbitenKeyToPadMask(keyVal int64) uint16 {
	switch keyVal {
	case 31, 22: // KeyArrowUp / KeyUp, KeyW
		return md.PadUp
	case 28, 18: // KeyArrowDown / KeyDown, KeyS
		return md.PadDown
	case 29, 0: // KeyArrowLeft / KeyLeft, KeyA
		return md.PadLeft
	case 30, 3: // KeyArrowRight / KeyRight, KeyD
		return md.PadRight
	case 25, 9: // KeyZ, KeyJ
		return md.PadA
	case 23, 10, 116: // KeyX, KeyK, KeySpace
		return md.PadB
	case 2, 11: // KeyC, KeyL
		return md.PadC
	case 54, 101: // KeyEnter, KeyNumpadEnter
		return md.PadStart
	case 16: // KeyQ
		return md.PadX
	case 4: // KeyE
		return md.PadY
	case 17: // KeyR
		return md.PadZ
	case 117: // KeyTab
		return md.PadMode
	default:
		return 0
	}
}

func (l *lowerer) lookupDirectiveAsset(v *types.Var) *bake.BakedDirectiveAsset {
	if l.directiveBake == nil || v == nil {
		return nil
	}
	if v.Pkg() != nil {
		if a, ok := l.directiveBake.ByVar[v.Pkg().Path()+"."+v.Name()]; ok {
			return a
		}
		if a, ok := l.directiveBake.ByVar[v.Pkg().Name()+"."+v.Name()]; ok {
			return a
		}
	}
	if a, ok := l.directiveBake.ByVar[v.Name()]; ok {
		return a
	}
	return nil
}

func (l *lowerer) populateDirectiveEmbedGlobal(v *types.Var, g *Global, dir varDirective, baked *bake.BakedDirectiveAsset) error {
	cookie := append([]byte(nil), baked.Cookie[:]...)
	switch ty := v.Type().Underlying().(type) {
	case *types.Basic:
		if ty.Kind() != types.String {
			return fmt.Errorf("ir: directive //go:embed unsupported type %s for %s", v.Type().String(), g.Name)
		}
		l.roCounter++
		sg := &Global{
			Name:     fmt.Sprintf("__rodata.embed.%d", l.roCounter),
			Type:     ArrayType(U8Type, uint32(len(cookie))),
			Align:    dir.align,
			ReadOnly: true,
			InitData: cookie,
		}
		l.unit.Rodata = append(l.unit.Rodata, sg)
		buf := make([]byte, 8)
		binary.BigEndian.PutUint32(buf[4:8], uint32(len(cookie)))
		g.InitData = buf
		g.Relocs = []GlobalReloc{{Offset: 0, Target: sg.Name, Addend: 0}}
		g.ReadOnly = !l.writtenVars[v]
		l.embedPayloads[v] = embedPayload{backing: sg, dataLen: uint32(len(cookie))}
		return nil

	case *types.Slice:
		elemB, ok := ty.Elem().Underlying().(*types.Basic)
		if !ok || elemB.Kind() != types.Byte {
			return fmt.Errorf("ir: directive //go:embed unsupported slice type %s for %s", v.Type().String(), g.Name)
		}
		l.roCounter++
		bg := &Global{
			Name:     fmt.Sprintf("__rodata.embed.%d", l.roCounter),
			Type:     ArrayType(U8Type, uint32(len(cookie))),
			Align:    dir.align,
			ReadOnly: true,
			InitData: cookie,
		}
		l.unit.Rodata = append(l.unit.Rodata, bg)
		buf := make([]byte, 12)
		binary.BigEndian.PutUint32(buf[4:8], uint32(len(cookie)))
		binary.BigEndian.PutUint32(buf[8:12], uint32(len(cookie)))
		g.InitData = buf
		g.Relocs = []GlobalReloc{{Offset: 0, Target: bg.Name, Addend: 0}}
		g.ReadOnly = !l.writtenVars[v]
		l.embedPayloads[v] = embedPayload{backing: bg, dataLen: uint32(len(cookie))}
		return nil

	default:
		return fmt.Errorf("ir: directive //go:embed unsupported type %s for %s", v.Type().String(), g.Name)
	}
}

func structFieldOffset(st *Type, name string) (uint32, bool) {
	if st == nil {
		return 0, false
	}
	for _, f := range st.Fields {
		if f.Name == name {
			return f.Offset, true
		}
	}
	return 0, false
}

func writeStructFieldU8(buf []byte, base uint32, st *Type, name string, v uint8) {
	if off, ok := structFieldOffset(st, name); ok {
		buf[base+off] = v
	}
}

func writeStructFieldU16(buf []byte, base uint32, st *Type, name string, v uint16) {
	if off, ok := structFieldOffset(st, name); ok {
		binary.BigEndian.PutUint16(buf[base+off:base+off+2], v)
	}
}

func spriteSheetDimensions(a *bake.BakedDirectiveAsset) (uint16, uint16, error) {
	sp := a.Sprite
	if a.FilePath == "" {
		return sp.FrameW * sp.FrameCount, sp.FrameH, nil
	}
	f, err := os.Open(a.FilePath)
	if err != nil {
		return 0, 0, fmt.Errorf("ir: open sprite asset %q: %w", a.FilePath, err)
	}
	defer func() { _ = f.Close() }()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		return 0, 0, fmt.Errorf("ir: decode sprite asset %q header: %w", a.FilePath, err)
	}
	return uint16(cfg.Width), uint16(cfg.Height), nil
}

func (l *lowerer) ensureEbitenBakedGlobals() (*Global, *Global, *Global, error) {
	if l.ebitenBaked.ready {
		return l.ebitenBaked.assets, l.ebitenBaked.tiles, l.ebitenBaked.palettes, nil
	}

	descT := l.ebitenrtAssetDescType()
	LayoutType(l.arch, descT)
	stride := AlignUp(descT.Size, descT.Align)

	var assets []*bake.BakedDirectiveAsset
	var tileBytes []byte
	var palettes [md.CRAMPalettes][md.ColorsPerPalette]uint16
	if l.directiveBake != nil {
		assets = l.directiveBake.Assets
		tileBytes = l.directiveBake.TileBytes
		palettes = l.directiveBake.Palettes
	}

	// Slot 0 is a dummy RoleNone descriptor so AssetIDs 1..N index directly.
	totalSlots := uint32(1)
	maxID := uint16(0)
	for _, a := range assets {
		if a != nil && a.AssetID > maxID {
			maxID = a.AssetID
		}
	}
	if int(maxID)+1 > int(totalSlots) {
		totalSlots = uint32(maxID) + 1
	}

	assetsArrType := ArrayType(descT, totalSlots)
	assetsDataBuf := make([]byte, assetsArrType.Size)
	var assetsDataRelocs []GlobalReloc

	for _, a := range assets {
		if a == nil || a.AssetID == 0 {
			continue
		}
		base := uint32(a.AssetID) * stride
		var flags uint8
		if a.Spec.Priority {
			flags |= ebitenAssetFlagPrio
		}
		if a.Spec.Shadow {
			flags |= ebitenAssetFlagShadow
		}
		if a.Spec.Highlight {
			flags |= ebitenAssetFlagHighlight
		}
		if a.Spec.Kind == bake.DirectivePlane {
			switch a.Spec.HScroll {
			case md.HScrollCell:
				flags |= ebitenAssetFlagHCell
			case md.HScrollLine:
				flags |= ebitenAssetFlagHLine
			}
			if a.Spec.VScroll == md.VScroll2Tile {
				flags |= ebitenAssetFlagV2Tile
			}
		}

		writeStructFieldU8(assetsDataBuf, base, descT, "Role", a.Role)
		writeStructFieldU8(assetsDataBuf, base, descT, "Pal", a.Spec.Palette)
		writeStructFieldU8(assetsDataBuf, base, descT, "Flags", flags)

		if a.Plane != nil {
			writeStructFieldU16(assetsDataBuf, base, descT, "WidthPx", uint16(a.Plane.TilesW*8))
			writeStructFieldU16(assetsDataBuf, base, descT, "HeightPx", uint16(a.Plane.TilesH*8))
			writeStructFieldU16(assetsDataBuf, base, descT, "MapW", uint16(a.Plane.TilesW))
			writeStructFieldU16(assetsDataBuf, base, descT, "MapH", uint16(a.Plane.TilesH))
			if n := len(a.Plane.NametableWords); n > 0 {
				wordsArrT := ArrayType(U16Type, uint32(n))
				wordsBuf := make([]byte, wordsArrT.Size)
				for i, w := range a.Plane.NametableWords {
					binary.BigEndian.PutUint16(wordsBuf[i*2:i*2+2], w)
				}
				wordsG := &Global{
					Name:     fmt.Sprintf("__chibiten_ebiten_words_%d", a.AssetID),
					Type:     wordsArrT,
					ReadOnly: true,
					InitData: wordsBuf,
				}
				l.unit.Rodata = append(l.unit.Rodata, wordsG)
				if off, ok := structFieldOffset(descT, "DataWords"); ok {
					assetsDataRelocs = append(assetsDataRelocs, GlobalReloc{
						Offset: base + off,
						Target: wordsG.Name,
					})
					binary.BigEndian.PutUint32(assetsDataBuf[base+off+4:base+off+8], uint32(n))
					binary.BigEndian.PutUint32(assetsDataBuf[base+off+8:base+off+12], uint32(n))
				}
			}
		}

		if a.Sprite != nil {
			wPx, hPx, err := spriteSheetDimensions(a)
			if err != nil {
				return nil, nil, nil, err
			}
			writeStructFieldU16(assetsDataBuf, base, descT, "WidthPx", wPx)
			writeStructFieldU16(assetsDataBuf, base, descT, "HeightPx", hPx)
			writeStructFieldU16(assetsDataBuf, base, descT, "FrameW", a.Sprite.FrameW)
			writeStructFieldU16(assetsDataBuf, base, descT, "FrameH", a.Sprite.FrameH)
			writeStructFieldU16(assetsDataBuf, base, descT, "FirstTile", a.Sprite.StartTile)
			writeStructFieldU16(assetsDataBuf, base, descT, "TileCount", a.Sprite.TileCount)
		}

		if a.Tileset != nil {
			writeStructFieldU16(assetsDataBuf, base, descT, "WidthPx", uint16(a.Tileset.TilesW*8))
			writeStructFieldU16(assetsDataBuf, base, descT, "HeightPx", uint16(a.Tileset.TilesH*8))
			writeStructFieldU16(assetsDataBuf, base, descT, "FirstTile", a.Tileset.StartTile)
			writeStructFieldU16(assetsDataBuf, base, descT, "TileCount", uint16(a.Tileset.TileCount))
			writeStructFieldU16(assetsDataBuf, base, descT, "MapW", uint16(a.Tileset.TilesW))
			writeStructFieldU16(assetsDataBuf, base, descT, "MapH", uint16(a.Tileset.TilesH))
		}

		if a.Audio != nil {
			writeStructFieldU8(assetsDataBuf, base, descT, "AudioFmt", uint8(a.Audio.Format))
			writeStructFieldU16(assetsDataBuf, base, descT, "AudioRate", uint16(a.Audio.SampleRate))
			if n := len(a.Audio.Data); n > 0 {
				audArrT := ArrayType(U8Type, uint32(n))
				audG := &Global{
					Name:     fmt.Sprintf("__chibiten_ebiten_audio_%d", a.AssetID),
					Type:     audArrT,
					ReadOnly: true,
					InitData: append([]byte(nil), a.Audio.Data...),
				}
				l.unit.Rodata = append(l.unit.Rodata, audG)
				if off, ok := structFieldOffset(descT, "AudioBytes"); ok {
					assetsDataRelocs = append(assetsDataRelocs, GlobalReloc{
						Offset: base + off,
						Target: audG.Name,
					})
					binary.BigEndian.PutUint32(assetsDataBuf[base+off+4:base+off+8], uint32(n))
					binary.BigEndian.PutUint32(assetsDataBuf[base+off+8:base+off+12], uint32(n))
				}
			}
		}
	}

	assetsDataG := &Global{
		Name:     ebitenAssetsGlobalName + "_data",
		Type:     assetsArrType,
		ReadOnly: true,
		InitData: assetsDataBuf,
		Relocs:   assetsDataRelocs,
	}
	l.unit.Rodata = append(l.unit.Rodata, assetsDataG)

	assetsSliceBuf := make([]byte, 12)
	binary.BigEndian.PutUint32(assetsSliceBuf[4:8], totalSlots)
	binary.BigEndian.PutUint32(assetsSliceBuf[8:12], totalSlots)
	assetsG := &Global{
		Name:     ebitenAssetsGlobalName,
		Type:     SliceType(descT),
		ReadOnly: true,
		InitData: assetsSliceBuf,
		Relocs:   []GlobalReloc{{Offset: 0, Target: assetsDataG.Name}},
	}
	l.unit.Rodata = append(l.unit.Rodata, assetsG)

	tilesSliceBuf := make([]byte, 12)
	var tilesSliceRelocs []GlobalReloc
	if len(tileBytes) > 0 {
		tilesDataG := &Global{
			Name:     ebitenTilesGlobalName + "_data",
			Type:     ArrayType(U8Type, uint32(len(tileBytes))),
			ReadOnly: true,
			InitData: append([]byte(nil), tileBytes...),
		}
		l.unit.Rodata = append(l.unit.Rodata, tilesDataG)
		binary.BigEndian.PutUint32(tilesSliceBuf[4:8], uint32(len(tileBytes)))
		binary.BigEndian.PutUint32(tilesSliceBuf[8:12], uint32(len(tileBytes)))
		tilesSliceRelocs = []GlobalReloc{{Offset: 0, Target: tilesDataG.Name}}
	}
	tilesG := &Global{
		Name:     ebitenTilesGlobalName,
		Type:     SliceType(U8Type),
		ReadOnly: true,
		InitData: tilesSliceBuf,
		Relocs:   tilesSliceRelocs,
	}
	l.unit.Rodata = append(l.unit.Rodata, tilesG)

	palRowT := ArrayType(U16Type, md.ColorsPerPalette)
	palArrT := ArrayType(palRowT, md.CRAMPalettes)
	palBuf := make([]byte, palArrT.Size)
	for p := 0; p < md.CRAMPalettes; p++ {
		for c := 0; c < md.ColorsPerPalette; c++ {
			off := (p*md.ColorsPerPalette + c) * 2
			binary.BigEndian.PutUint16(palBuf[off:off+2], palettes[p][c])
		}
	}
	palettesG := &Global{
		Name:     ebitenPalettesGlobalName,
		Type:     palArrT,
		ReadOnly: true,
		InitData: palBuf,
	}
	l.unit.Rodata = append(l.unit.Rodata, palettesG)

	l.ebitenBaked = ebitenBakedGlobals{
		ready:    true,
		assets:   assetsG,
		tiles:    tilesG,
		palettes: palettesG,
	}
	return assetsG, tilesG, palettesG, nil
}

func (l *lowerer) lookupEbitenrtFunc(name string, fallbackParams, fallbackResults []*Type) (*Func, error) {
	if l.ebitenrtPkg != nil && l.ebitenrtPkg.Types != nil {
		obj := l.ebitenrtPkg.Types.Scope().Lookup(name)
		fn, ok := obj.(*types.Func)
		if !ok {
			return nil, fmt.Errorf("ir: missing function %s in %s", name, l.ebitenrtPkg.PkgPath)
		}
		return l.ensureFuncLowered(fn)
	}
	return l.ensureEbitenrtStubFunc("github.com/danicat/chibiten/internal/ebitenrt."+name, fallbackParams, fallbackResults), nil
}

func (l *lowerer) lookupEbitenrtMethod(typeName, methodName string, fallbackParams, fallbackResults []*Type) (*Func, error) {
	if l.ebitenrtPkg != nil && l.ebitenrtPkg.Types != nil {
		obj := l.ebitenrtPkg.Types.Scope().Lookup(typeName)
		if obj == nil {
			return nil, fmt.Errorf("ir: missing type %s in %s", typeName, l.ebitenrtPkg.PkgPath)
		}
		mObj, _, _ := types.LookupFieldOrMethod(obj.Type(), true, l.ebitenrtPkg.Types, methodName)
		fn, ok := mObj.(*types.Func)
		if !ok {
			return nil, fmt.Errorf("ir: missing method %s.%s in %s", typeName, methodName, l.ebitenrtPkg.PkgPath)
		}
		return l.ensureFuncLowered(fn)
	}
	sym := fmt.Sprintf("github.com/danicat/chibiten/internal/ebitenrt.(*ebitenrt.%s).%s", typeName, methodName)
	return l.ensureEbitenrtStubFunc(sym, fallbackParams, fallbackResults), nil
}

func (l *lowerer) ensureEbitenrtStubFunc(name string, params, results []*Type) *Func {
	for _, fn := range l.unit.Funcs {
		if fn != nil && fn.Name == name {
			return fn
		}
	}
	fn := &Func{Name: name}
	for i, p := range params {
		fn.Params = append(fn.Params, Param{Name: fmt.Sprintf("a%d", i), Type: p})
	}
	fn.Results = append(fn.Results, results...)
	l.unit.Funcs = append(l.unit.Funcs, fn)
	return fn
}

func (fb *funcBuilder) emitEbitenrtCall(name string, args []*Value, fallbackParams, fallbackResults []*Type) (*Value, error) {
	callee, err := fb.l.lookupEbitenrtFunc(name, fallbackParams, fallbackResults)
	if err != nil {
		return nil, err
	}
	return fb.emitCallToIRFunc(callee, args), nil
}

func (fb *funcBuilder) emitEbitenrtMethodCall(typeName, methodName string, args []*Value, fallbackParams, fallbackResults []*Type) (*Value, error) {
	callee, err := fb.l.lookupEbitenrtMethod(typeName, methodName, fallbackParams, fallbackResults)
	if err != nil {
		return nil, err
	}
	return fb.emitCallToIRFunc(callee, args), nil
}

func (fb *funcBuilder) emitCallToIRFunc(callee *Func, args []*Value) *Value {
	retType := VoidType
	if len(callee.Results) == 1 {
		retType = callee.Results[0]
	} else if len(callee.Results) > 1 {
		retType = TupleType(callee.Results)
	}
	call := fb.cur.NewValue(OpCall, retType, args...)
	call.AuxSymbol = callee.Name
	return call
}

func evalStandardColorRGBA(pkg *packages.Package, expr ast.Expr) ([4]uint8, bool) {
	expr = unwrapASTParen(expr)
	switch ex := expr.(type) {
	case *ast.SelectorExpr:
		if pkg.TypesInfo.Selections[ex] != nil {
			return [4]uint8{}, false
		}
		v, ok := pkg.TypesInfo.Uses[ex.Sel].(*types.Var)
		if !ok || v.Pkg() == nil || v.Pkg().Path() != "image/color" {
			return [4]uint8{}, false
		}
		switch v.Name() {
		case "Black":
			return [4]uint8{0, 0, 0, 255}, true
		case "White":
			return [4]uint8{255, 255, 255, 255}, true
		case "Transparent":
			return [4]uint8{0, 0, 0, 0}, true
		case "Opaque":
			return [4]uint8{0, 0, 0, 255}, true
		}
	}
	return [4]uint8{}, false
}

func (fb *funcBuilder) tryLowerColorExpr(expr ast.Expr) (*Value, *Type, bool, error) {
	expr = unwrapASTParen(expr)
	rgbaT := fb.l.colorRGBAType()

	if c, ok := evalStandardColorRGBA(fb.pkg, expr); ok {
		_, addr := fb.allocTemp("__color", rgbaT)
		fb.storeStructField(addr, rgbaT, 0, fb.cur.ConstInt(U8Type, int64(c[0])))
		fb.storeStructField(addr, rgbaT, 1, fb.cur.ConstInt(U8Type, int64(c[1])))
		fb.storeStructField(addr, rgbaT, 2, fb.cur.ConstInt(U8Type, int64(c[2])))
		fb.storeStructField(addr, rgbaT, 3, fb.cur.ConstInt(U8Type, int64(c[3])))
		return addr, rgbaT, true, nil
	}

	cl, ok := expr.(*ast.CompositeLit)
	if !ok {
		return nil, nil, false, nil
	}
	goT := fb.pkg.TypesInfo.TypeOf(cl)
	pkgPath, name, okN := namedPkgAndName(goT)
	if !okN || pkgPath != "image/color" {
		return nil, nil, false, nil
	}
	switch name {
	case "Gray", "Gray16", "Alpha", "Alpha16", "RGBA64", "NRGBA64":
		slot, addr := fb.allocTemp("__color", rgbaT)
		fb.zeroLocal(slot, rgbaT)
		if name == "Gray" || name == "Gray16" {
			fb.storeStructField(addr, rgbaT, 3, fb.cur.ConstInt(U8Type, 255))
		}
		st := goT.Underlying().(*types.Struct)
		for i, elt := range cl.Elts {
			var valExpr ast.Expr
			fieldName := ""
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				fieldName = kv.Key.(*ast.Ident).Name
				valExpr = kv.Value
			} else if i < st.NumFields() {
				fieldName = st.Field(i).Name()
				valExpr = elt
			}
			if valExpr == nil {
				continue
			}
			v, err := fb.lowerExpr(valExpr)
			if err != nil {
				return nil, nil, true, err
			}
			if name == "Gray16" || name == "Alpha16" || name == "RGBA64" || name == "NRGBA64" {
				v = fb.cur.NewValue(OpShr, U16Type, fb.convertIfNeeded(v, U16Type), fb.cur.ConstInt(U32Type, 8))
			}
			u8v := fb.convertIfNeeded(v, U8Type)
			switch fieldName {
			case "Y":
				fb.storeStructField(addr, rgbaT, 0, u8v)
				fb.storeStructField(addr, rgbaT, 1, u8v)
				fb.storeStructField(addr, rgbaT, 2, u8v)
			case "R":
				fb.storeStructField(addr, rgbaT, 0, u8v)
			case "G":
				fb.storeStructField(addr, rgbaT, 1, u8v)
			case "B":
				fb.storeStructField(addr, rgbaT, 2, u8v)
			case "A":
				fb.storeStructField(addr, rgbaT, 3, u8v)
			}
		}
		return addr, rgbaT, true, nil
	}
	return nil, nil, false, nil
}

func (fb *funcBuilder) lowerFloatAsInt(expr ast.Expr, target *Type) (*Value, error) {
	expr = unwrapASTParen(expr)
	if fval, ok := fb.l.evalConstFloat64(fb.pkg, expr, nil); ok {
		return fb.cur.ConstInt(target, truncateToType(int64(math.Round(fval)), target)), nil
	}
	switch ex := expr.(type) {
	case *ast.CallExpr:
		if tv, ok := fb.pkg.TypesInfo.Types[ex.Fun]; ok && tv.IsType() && len(ex.Args) == 1 {
			argT := fb.pkg.TypesInfo.TypeOf(ex.Args[0])
			if isFloat32Type(argT) || isIRFloatType(argT) {
				return fb.lowerFloatAsInt(ex.Args[0], target)
			}
			v, err := fb.lowerExpr(ex.Args[0])
			if err != nil {
				return nil, err
			}
			return fb.convertIfNeeded(v, target), nil
		}
	case *ast.UnaryExpr:
		if ex.Op == token.ADD {
			return fb.lowerFloatAsInt(ex.X, target)
		}
		if ex.Op == token.SUB {
			v, err := fb.lowerFloatAsInt(ex.X, target)
			if err != nil {
				return nil, err
			}
			return fb.cur.NewValue(OpNeg, target, v), nil
		}
	case *ast.BinaryExpr:
		lVal, err := fb.lowerFloatAsInt(ex.X, I32Type)
		if err != nil {
			return nil, err
		}
		rVal, err := fb.lowerFloatAsInt(ex.Y, I32Type)
		if err != nil {
			return nil, err
		}
		var op OpKind
		switch ex.Op {
		case token.ADD:
			op = OpAdd
		case token.SUB:
			op = OpSub
		case token.MUL:
			op = OpMul
		case token.QUO:
			op = OpDiv
		default:
			return nil, fmt.Errorf("ir: unsupported float operator %s in GeoM argument", ex.Op)
		}
		return fb.convertIfNeeded(fb.cur.NewValue(op, I32Type, lVal, rVal), target), nil
	}
	return nil, fmt.Errorf("ir: unsupported GeoM float expression %T", expr)
}

func (fb *funcBuilder) lowerFloat32AsColorScaledI32(expr ast.Expr) (*Value, error) {
	expr = unwrapASTParen(expr)
	if fval, ok := fb.l.evalConstFloat64(fb.pkg, expr, nil); ok {
		scaled := int64(math.Round(fval * 255.0))
		return fb.cur.ConstInt(I32Type, scaled), nil
	}
	switch ex := expr.(type) {
	case *ast.Ident:
		if v, ok := fb.pkg.TypesInfo.Uses[ex].(*types.Var); ok && isFloat32Type(v.Type()) {
			if slot, okS := fb.locals[v]; okS {
				return fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(slot, I32Type)), nil
			}
			if g, okG := fb.l.globals[v]; okG {
				return fb.cur.NewValue(OpLoad, I32Type, fb.addrOfGlobal(g)), nil
			}
		}
	case *ast.SelectorExpr:
		if fb.pkg.TypesInfo.Selections[ex] != nil && isFloat32Type(fb.pkg.TypesInfo.TypeOf(ex)) {
			addr, _, err := fb.lowerAddr(ex)
			if err != nil {
				return nil, err
			}
			return fb.cur.NewValue(OpLoad, I32Type, addr), nil
		}
	case *ast.CallExpr:
		if tv, ok := fb.pkg.TypesInfo.Types[ex.Fun]; ok && tv.IsType() && len(ex.Args) == 1 {
			argT := fb.pkg.TypesInfo.TypeOf(ex.Args[0])
			if isFloat32Type(argT) || isIRFloatType(argT) {
				return fb.lowerFloat32AsColorScaledI32(ex.Args[0])
			}
			v, err := fb.lowerExpr(ex.Args[0])
			if err != nil {
				return nil, err
			}
			v32 := fb.convertIfNeeded(v, I32Type)
			return fb.cur.NewValue(OpMul, I32Type, v32, fb.cur.ConstInt(I32Type, 255)), nil
		}
	case *ast.UnaryExpr:
		if ex.Op == token.ADD {
			return fb.lowerFloat32AsColorScaledI32(ex.X)
		}
		if ex.Op == token.SUB {
			v, err := fb.lowerFloat32AsColorScaledI32(ex.X)
			if err != nil {
				return nil, err
			}
			return fb.cur.NewValue(OpNeg, I32Type, v), nil
		}
	case *ast.BinaryExpr:
		switch ex.Op {
		case token.ADD, token.SUB:
			lVal, err := fb.lowerFloat32AsColorScaledI32(ex.X)
			if err != nil {
				return nil, err
			}
			rVal, err := fb.lowerFloat32AsColorScaledI32(ex.Y)
			if err != nil {
				return nil, err
			}
			op := OpAdd
			if ex.Op == token.SUB {
				op = OpSub
			}
			return fb.cur.NewValue(op, I32Type, lVal, rVal), nil
		case token.MUL:
			lVal, err := fb.lowerFloat32AsColorScaledI32(ex.X)
			if err != nil {
				return nil, err
			}
			rVal, err := fb.lowerFloat32AsColorScaledI32(ex.Y)
			if err != nil {
				return nil, err
			}
			prod := fb.cur.NewValue(OpMul, I32Type, lVal, rVal)
			return fb.cur.NewValue(OpDiv, I32Type, prod, fb.cur.ConstInt(I32Type, 255)), nil
		case token.QUO:
			// Common case: float32(intExpr) / constDenom or float32(intExpr) / float32(denomExpr)
			if denF, okD := fb.l.evalConstFloat64(fb.pkg, ex.Y, nil); okD && denF != 0 {
				numScaled, err := fb.lowerFloat32AsColorScaledI32(ex.X)
				if err != nil {
					return nil, err
				}
				if denInt := int64(math.Round(denF)); math.Abs(denF-float64(denInt)) < 1e-6 && denInt != 0 {
					// If X was float32(intExpr), avoid redundant *255 / 255 when den == 255.
					if call, isCall := unwrapASTParen(ex.X).(*ast.CallExpr); isCall && len(call.Args) == 1 {
						if tv, okT := fb.pkg.TypesInfo.Types[call.Fun]; okT && tv.IsType() && !isIRFloatType(fb.pkg.TypesInfo.TypeOf(call.Args[0])) {
							rawNum, err := fb.lowerExpr(call.Args[0])
							if err != nil {
								return nil, err
							}
							rawNum32 := fb.convertIfNeeded(rawNum, I32Type)
							if denInt == 255 {
								return rawNum32, nil
							}
							scaled := fb.cur.NewValue(OpMul, I32Type, rawNum32, fb.cur.ConstInt(I32Type, 255))
							return fb.cur.NewValue(OpDiv, I32Type, scaled, fb.cur.ConstInt(I32Type, denInt)), nil
						}
					}
					return fb.cur.NewValue(OpDiv, I32Type, numScaled, fb.cur.ConstInt(I32Type, denInt)), nil
				}
				// Scale denominator by 255 to preserve fractional constants.
				denScaled := int64(math.Round(denF * 255.0))
				if denScaled != 0 {
					numer := fb.cur.NewValue(OpMul, I32Type, numScaled, fb.cur.ConstInt(I32Type, 255))
					return fb.cur.NewValue(OpDiv, I32Type, numer, fb.cur.ConstInt(I32Type, denScaled)), nil
				}
			}
			lVal, err := fb.lowerFloat32AsColorScaledI32(ex.X)
			if err != nil {
				return nil, err
			}
			rVal, err := fb.lowerFloat32AsColorScaledI32(ex.Y)
			if err != nil {
				return nil, err
			}
			numer := fb.cur.NewValue(OpMul, I32Type, lVal, fb.cur.ConstInt(I32Type, 255))
			return fb.cur.NewValue(OpDiv, I32Type, numer, rVal), nil
		}
	}
	return nil, fmt.Errorf("ir: unsupported ColorScale float32 expression %T", expr)
}

func (fb *funcBuilder) lowerFloat32AsColorU8(expr ast.Expr) (*Value, error) {
	v, err := fb.lowerFloat32AsColorScaledI32(expr)
	if err != nil {
		return nil, err
	}
	if v.Op == OpConstInt {
		c := v.AuxInt
		if c < 0 {
			c = 0
		} else if c > 255 {
			c = 255
		}
		return fb.cur.ConstInt(U8Type, c), nil
	}
	// Clamp runtime scaled color value to [0, 255].
	zero := fb.cur.ConstInt(I32Type, 0)
	maxC := fb.cur.ConstInt(I32Type, 255)
	ltZero := fb.cur.NewValue(OpCmp, BoolType, v, zero)
	ltZero.AuxCond = CondLT
	lowBlk := fb.fn.NewBlock("cscale_lo")
	checkHiBlk := fb.fn.NewBlock("cscale_chk_hi")
	hiBlk := fb.fn.NewBlock("cscale_hi")
	mergeBlk := fb.fn.NewBlock("cscale_merge")
	res := mergeBlk.NewParam(I32Type)

	fb.cur.Term = Terminator{Kind: TermIf, Cond: ltZero, Then: lowBlk, Else: checkHiBlk}
	fb.cur = lowBlk
	fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{zero}}

	fb.cur = checkHiBlk
	gtMax := fb.cur.NewValue(OpCmp, BoolType, v, maxC)
	gtMax.AuxCond = CondGT
	okBlk := fb.fn.NewBlock("cscale_ok")
	fb.cur.Term = Terminator{Kind: TermIf, Cond: gtMax, Then: hiBlk, Else: okBlk}

	fb.cur = hiBlk
	fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{maxC}}

	fb.cur = okBlk
	fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{v}}

	fb.cur = mergeBlk
	return fb.convertIfNeeded(res, U8Type), nil
}

func (fb *funcBuilder) tryLowerEbitenCall(call *ast.CallExpr) ([]*Value, []types.Type, bool, error) {
	fn := resolveCalledFunc(fb.pkg, call)
	if fn == nil || fn.Pkg() == nil {
		return nil, nil, false, nil
	}
	pkgPath := fn.Pkg().Path()
	sig, _ := fn.Type().(*types.Signature)
	var goResTypes []types.Type
	if sig != nil && sig.Results() != nil {
		for i := 0; i < sig.Results().Len(); i++ {
			goResTypes = append(goResTypes, sig.Results().At(i).Type())
		}
	}

	// Method calls on Ebitengine / stdlib image / audio types.
	if sig != nil && sig.Recv() != nil {
		sel, isSel := unwrapASTParen(call.Fun).(*ast.SelectorExpr)
		if !isSel {
			return nil, nil, false, nil
		}
		selInfo := fb.pkg.TypesInfo.Selections[sel]
		var idxPath []int
		if selInfo != nil {
			idxPath = selInfo.Index()
		}

		switch pkgPath {
		case "github.com/hajimehoshi/ebiten/v2":
			recvPkg, recvName, okR := namedPkgAndName(derefPtrType(sig.Recv().Type()))
			if !okR || recvPkg != pkgPath {
				return nil, nil, false, nil
			}
			switch recvName {
			case "Image":
				return fb.lowerEbitenImageMethod(sel.X, idxPath, fn.Name(), call, goResTypes)
			case "GeoM":
				return fb.lowerEbitenGeoMMethod(sel.X, idxPath, fn.Name(), call, goResTypes)
			case "ColorScale":
				return fb.lowerEbitenColorScaleMethod(sel.X, idxPath, fn.Name(), call, goResTypes)
			}

		case "image":
			recvPkg, recvName, okR := namedPkgAndName(derefPtrType(sig.Recv().Type()))
			if !okR || recvPkg != pkgPath {
				return nil, nil, false, nil
			}
			switch recvName {
			case "Image":
				return fb.lowerEbitenImageMethod(sel.X, idxPath, fn.Name(), call, goResTypes)
			case "Rectangle":
				return fb.lowerImageRectangleMethod(sel.X, idxPath, fn.Name(), call, goResTypes)
			case "Point":
				return fb.lowerImagePointMethod(sel.X, idxPath, fn.Name(), call, goResTypes)
			}

		case "github.com/hajimehoshi/ebiten/v2/audio":
			recvPkg, recvName, okR := namedPkgAndName(derefPtrType(sig.Recv().Type()))
			if !okR || recvPkg != pkgPath {
				return nil, nil, false, nil
			}
			switch recvName {
			case "Context":
				return fb.lowerEbitenAudioContextMethod(fn.Name(), call, goResTypes)
			case "Player":
				return fb.lowerEbitenAudioPlayerMethod(sel.X, fn.Name(), call, goResTypes)
			}

		case "bytes":
			recvPkg, recvName, okR := namedPkgAndName(derefPtrType(sig.Recv().Type()))
			if okR && recvPkg == "bytes" && recvName == "Reader" && fn.Name() == "Len" {
				rPtr, rT, err := fb.lowerAggregatePtr(sel.X)
				if err != nil {
					return nil, nil, true, err
				}
				return []*Value{fb.loadStructField(rPtr, rT, 1)}, goResTypes, true, nil
			}
		}
		return nil, nil, false, nil
	}

	// Package-level functions.
	switch pkgPath {
	case "github.com/hajimehoshi/ebiten/v2":
		switch fn.Name() {
		case "RunGame":
			res, err := fb.lowerEbitenRunGame(call)
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{res}, goResTypes, true, nil

		case "NewImageFromImage":
			ptr, _, err := fb.lowerAggregatePtr(call.Args[0])
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{ptr}, goResTypes, true, nil

		case "IsKeyPressed":
			mask, err := fb.lowerExpr(call.Args[0])
			if err != nil {
				return nil, nil, true, err
			}
			mask = fb.convertIfNeeded(mask, U16Type)
			res, err := fb.emitEbitenrtCall("KeyPressed", []*Value{mask}, []*Type{U16Type}, []*Type{BoolType})
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{res}, goResTypes, true, nil

		case "SetWindowSize", "SetWindowTitle", "SetTPS", "SetWindowResizingMode",
			"SetScreenClearedEveryFrame", "SetWindowFloating", "SetCursorMode", "SetVsyncEnabled":
			return nil, goResTypes, true, nil
		}

	case "github.com/hajimehoshi/ebiten/v2/inpututil":
		switch fn.Name() {
		case "IsKeyJustPressed":
			mask, err := fb.lowerExpr(call.Args[0])
			if err != nil {
				return nil, nil, true, err
			}
			mask = fb.convertIfNeeded(mask, U16Type)
			res, err := fb.emitEbitenrtCall("KeyJustPressed", []*Value{mask}, []*Type{U16Type}, []*Type{BoolType})
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{res}, goResTypes, true, nil

		case "IsKeyJustReleased":
			mask, err := fb.lowerExpr(call.Args[0])
			if err != nil {
				return nil, nil, true, err
			}
			mask = fb.convertIfNeeded(mask, U16Type)
			res, err := fb.emitEbitenrtCall("KeyJustReleased", []*Value{mask}, []*Type{U16Type}, []*Type{BoolType})
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{res}, goResTypes, true, nil
		}

	case "bytes":
		if fn.Name() == "NewReader" {
			ptr, _, err := fb.lowerAggregatePtr(call.Args[0])
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{ptr}, goResTypes, true, nil
		}

	case "image":
		switch fn.Name() {
		case "Decode":
			imgPtr, err := fb.lowerDecodeAssetCall(call.Args[0])
			if err != nil {
				return nil, nil, true, err
			}
			strT := StringType()
			slot, fmtStrPtr := fb.allocTemp("__img_fmt", strT)
			fb.zeroLocal(slot, strT)
			return []*Value{imgPtr, fmtStrPtr, fb.cur.ConstInt(I32Type, 0)}, goResTypes, true, nil

		case "Rect":
			rectPtr, err := fb.lowerImageRectCall(call.Args[0], call.Args[1], call.Args[2], call.Args[3])
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{rectPtr}, goResTypes, true, nil

		case "Pt":
			ptT := fb.l.imagePointType()
			_, ptPtr := fb.allocTemp("__pt", ptT)
			x, err := fb.lowerExpr(call.Args[0])
			if err != nil {
				return nil, nil, true, err
			}
			y, err := fb.lowerExpr(call.Args[1])
			if err != nil {
				return nil, nil, true, err
			}
			fb.storeStructField(ptPtr, ptT, 0, fb.convertIfNeeded(x, I32Type))
			fb.storeStructField(ptPtr, ptT, 1, fb.convertIfNeeded(y, I32Type))
			return []*Value{ptPtr}, goResTypes, true, nil
		}

	case "image/png":
		if fn.Name() == "Decode" {
			imgPtr, err := fb.lowerDecodeAssetCall(call.Args[0])
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{imgPtr, fb.cur.ConstInt(I32Type, 0)}, goResTypes, true, nil
		}

	case "github.com/hajimehoshi/ebiten/v2/audio":
		switch fn.Name() {
		case "NewContext":
			return []*Value{fb.cur.ConstInt(U8Type, 1)}, goResTypes, true, nil
		case "NewPlayer":
			idVal, err := fb.lowerDecodeAudioCall(call.Args[1])
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{idVal, fb.cur.ConstInt(I32Type, 0)}, goResTypes, true, nil
		case "NewPlayerFromBytes":
			idVal, err := fb.lowerDecodeAudioCall(call.Args[1])
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{idVal}, goResTypes, true, nil
		}

	case "github.com/hajimehoshi/ebiten/v2/audio/wav":
		switch fn.Name() {
		case "DecodeWithSampleRate", "Decode":
			ptr, _, err := fb.lowerAggregatePtr(call.Args[1])
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{ptr, fb.cur.ConstInt(I32Type, 0)}, goResTypes, true, nil
		case "DecodeWithoutResampling", "DecodeF32":
			ptr, _, err := fb.lowerAggregatePtr(call.Args[0])
			if err != nil {
				return nil, nil, true, err
			}
			return []*Value{ptr, fb.cur.ConstInt(I32Type, 0)}, goResTypes, true, nil
		}
	}

	return nil, nil, false, nil
}

func derefPtrType(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		return ptr.Elem()
	}
	return t
}

func (fb *funcBuilder) lowerDecodeAssetCall(readerExpr ast.Expr) (*Value, error) {
	fb.l.ebitenBootNeeded = true
	rPtr, _, err := fb.lowerAggregatePtr(readerExpr)
	if err != nil {
		return nil, err
	}
	imgT := fb.l.ebitenrtImageHandleType()
	_, outPtr := fb.allocTemp("__img", imgT)
	_, err = fb.emitEbitenrtCall("DecodeAsset", []*Value{rPtr, outPtr}, []*Type{SliceType(U8Type), PtrType(imgT)}, nil)
	if err != nil {
		return nil, err
	}
	return outPtr, nil
}

func (fb *funcBuilder) lowerDecodeAudioCall(readerExpr ast.Expr) (*Value, error) {
	fb.l.ebitenBootNeeded = true
	rPtr, _, err := fb.lowerAggregatePtr(readerExpr)
	if err != nil {
		return nil, err
	}
	return fb.emitEbitenrtCall("DecodeAudio", []*Value{rPtr}, []*Type{SliceType(U8Type)}, []*Type{U16Type})
}

func (fb *funcBuilder) lowerImageRectCall(x0E, y0E, x1E, y1E ast.Expr) (*Value, error) {
	x0, err := fb.lowerExpr(x0E)
	if err != nil {
		return nil, err
	}
	y0, err := fb.lowerExpr(y0E)
	if err != nil {
		return nil, err
	}
	x1, err := fb.lowerExpr(x1E)
	if err != nil {
		return nil, err
	}
	y1, err := fb.lowerExpr(y1E)
	if err != nil {
		return nil, err
	}
	x0 = fb.convertIfNeeded(x0, I32Type)
	y0 = fb.convertIfNeeded(y0, I32Type)
	x1 = fb.convertIfNeeded(x1, I32Type)
	y1 = fb.convertIfNeeded(y1, I32Type)

	minX, maxX := fb.orderPairI32(x0, x1)
	minY, maxY := fb.orderPairI32(y0, y1)

	rectT := fb.l.imageRectangleType()
	_, rectPtr := fb.allocTemp("__rect", rectT)
	minPtr := fb.cur.NewValue(OpFieldPtr, PtrType(rectT.Fields[0].Type), rectPtr)
	minPtr.AuxInt = int64(rectT.Fields[0].Offset)
	fb.storeStructField(minPtr, rectT.Fields[0].Type, 0, minX)
	fb.storeStructField(minPtr, rectT.Fields[0].Type, 1, minY)

	maxPtr := fb.cur.NewValue(OpFieldPtr, PtrType(rectT.Fields[1].Type), rectPtr)
	maxPtr.AuxInt = int64(rectT.Fields[1].Offset)
	fb.storeStructField(maxPtr, rectT.Fields[1].Type, 0, maxX)
	fb.storeStructField(maxPtr, rectT.Fields[1].Type, 1, maxY)
	return rectPtr, nil
}

func (fb *funcBuilder) orderPairI32(a, b *Value) (*Value, *Value) {
	if a.Op == OpConstInt && b.Op == OpConstInt {
		if int32(a.AuxInt) > int32(b.AuxInt) {
			return b, a
		}
		return a, b
	}
	cmp := fb.cur.NewValue(OpCmp, BoolType, a, b)
	cmp.AuxCond = CondGT
	swapBlk := fb.fn.NewBlock("rect_swap")
	keepBlk := fb.fn.NewBlock("rect_keep")
	mergeBlk := fb.fn.NewBlock("rect_merge")
	outLo := mergeBlk.NewParam(I32Type)
	outHi := mergeBlk.NewParam(I32Type)
	fb.cur.Term = Terminator{Kind: TermIf, Cond: cmp, Then: swapBlk, Else: keepBlk}
	fb.cur = swapBlk
	fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{b, a}}
	fb.cur = keepBlk
	fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{a, b}}
	fb.cur = mergeBlk
	return outLo, outHi
}

func (fb *funcBuilder) lowerEbitenImageMethod(recvExpr ast.Expr, idxPath []int, methodName string, call *ast.CallExpr, goResTypes []types.Type) ([]*Value, []types.Type, bool, error) {
	imgT := fb.l.ebitenrtImageHandleType()
	imgPtr, err := fb.lowerReceiver(recvExpr, idxPath, imgT)
	if err != nil {
		return nil, nil, true, err
	}

	switch methodName {
	case "SubImage":
		rectPtr, rectT, err := fb.lowerAggregatePtr(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		minPtr := fb.cur.NewValue(OpFieldPtr, PtrType(rectT.Fields[0].Type), rectPtr)
		minPtr.AuxInt = int64(rectT.Fields[0].Offset)
		maxPtr := fb.cur.NewValue(OpFieldPtr, PtrType(rectT.Fields[1].Type), rectPtr)
		maxPtr.AuxInt = int64(rectT.Fields[1].Offset)
		x0 := fb.loadStructField(minPtr, rectT.Fields[0].Type, 0)
		y0 := fb.loadStructField(minPtr, rectT.Fields[0].Type, 1)
		x1 := fb.loadStructField(maxPtr, rectT.Fields[1].Type, 0)
		y1 := fb.loadStructField(maxPtr, rectT.Fields[1].Type, 1)

		_, outPtr := fb.allocTemp("__subimg", imgT)
		_, err = fb.emitEbitenrtCall("SubImage",
			[]*Value{imgPtr, x0, y0, x1, y1, outPtr},
			[]*Type{imgT, I32Type, I32Type, I32Type, I32Type, PtrType(imgT)},
			nil)
		if err != nil {
			return nil, nil, true, err
		}
		return []*Value{outPtr}, goResTypes, true, nil

	case "Bounds":
		tupVal, err := fb.emitEbitenrtCall("Bounds",
			[]*Value{imgPtr},
			[]*Type{imgT},
			[]*Type{I32Type, I32Type, I32Type, I32Type})
		if err != nil {
			return nil, nil, true, err
		}
		x0 := fb.cur.NewValue(OpSelect, I32Type, tupVal)
		x0.AuxInt = 0
		y0 := fb.cur.NewValue(OpSelect, I32Type, tupVal)
		y0.AuxInt = 1
		x1 := fb.cur.NewValue(OpSelect, I32Type, tupVal)
		x1.AuxInt = 2
		y1 := fb.cur.NewValue(OpSelect, I32Type, tupVal)
		y1.AuxInt = 3

		rectT := fb.l.imageRectangleType()
		_, rectPtr := fb.allocTemp("__bounds", rectT)
		minPtr := fb.cur.NewValue(OpFieldPtr, PtrType(rectT.Fields[0].Type), rectPtr)
		minPtr.AuxInt = int64(rectT.Fields[0].Offset)
		fb.storeStructField(minPtr, rectT.Fields[0].Type, 0, x0)
		fb.storeStructField(minPtr, rectT.Fields[0].Type, 1, y0)
		maxPtr := fb.cur.NewValue(OpFieldPtr, PtrType(rectT.Fields[1].Type), rectPtr)
		maxPtr.AuxInt = int64(rectT.Fields[1].Offset)
		fb.storeStructField(maxPtr, rectT.Fields[1].Type, 0, x1)
		fb.storeStructField(maxPtr, rectT.Fields[1].Type, 1, y1)
		return []*Value{rectPtr}, goResTypes, true, nil

	case "Fill":
		clrPtr, clrT, err := fb.lowerAggregatePtr(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		r := fb.loadStructField(clrPtr, clrT, 0)
		g := fb.loadStructField(clrPtr, clrT, 1)
		b := fb.loadStructField(clrPtr, clrT, 2)
		_, err = fb.emitEbitenrtCall("Fill", []*Value{r, g, b}, []*Type{U8Type, U8Type, U8Type}, nil)
		if err != nil {
			return nil, nil, true, err
		}
		return nil, goResTypes, true, nil

	case "Clear":
		zero := fb.cur.ConstInt(U8Type, 0)
		_, err = fb.emitEbitenrtCall("Fill", []*Value{zero, zero, zero}, []*Type{U8Type, U8Type, U8Type}, nil)
		if err != nil {
			return nil, nil, true, err
		}
		return nil, goResTypes, true, nil

	case "DrawImage":
		srcPtr, _, err := fb.lowerAggregatePtr(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		opPtr, err := fb.lowerExpr(call.Args[1])
		if err != nil {
			return nil, nil, true, err
		}
		drawOpT := fb.l.ebitenrtDrawImageOptionsType()
		opPtr = fb.convertIfNeeded(opPtr, PtrType(drawOpT))
		_, err = fb.emitEbitenrtCall("DrawImage", []*Value{srcPtr, opPtr}, []*Type{imgT, PtrType(drawOpT)}, nil)
		if err != nil {
			return nil, nil, true, err
		}
		return nil, goResTypes, true, nil
	}

	return nil, nil, false, nil
}

func (fb *funcBuilder) lowerEbitenGeoMMethod(recvExpr ast.Expr, idxPath []int, methodName string, call *ast.CallExpr, goResTypes []types.Type) ([]*Value, []types.Type, bool, error) {
	geoT := fb.l.ebitenrtGeoMType()
	geoPtr, err := fb.lowerReceiver(recvExpr, idxPath, PtrType(geoT))
	if err != nil {
		return nil, nil, true, err
	}

	switch methodName {
	case "Reset":
		_, err = fb.emitEbitenrtMethodCall("GeoM", "Reset", []*Value{geoPtr}, []*Type{PtrType(geoT)}, nil)
		if err != nil {
			return nil, nil, true, err
		}
		return nil, goResTypes, true, nil

	case "Translate":
		tx, err := fb.lowerFloatAsInt(call.Args[0], I16Type)
		if err != nil {
			return nil, nil, true, err
		}
		ty, err := fb.lowerFloatAsInt(call.Args[1], I16Type)
		if err != nil {
			return nil, nil, true, err
		}
		_, err = fb.emitEbitenrtMethodCall("GeoM", "Translate", []*Value{geoPtr, tx, ty}, []*Type{PtrType(geoT), I16Type, I16Type}, nil)
		if err != nil {
			return nil, nil, true, err
		}
		return nil, goResTypes, true, nil

	case "Scale":
		sx, err := fb.lowerFloatAsInt(call.Args[0], I16Type)
		if err != nil {
			return nil, nil, true, err
		}
		sy, err := fb.lowerFloatAsInt(call.Args[1], I16Type)
		if err != nil {
			return nil, nil, true, err
		}
		_, err = fb.emitEbitenrtMethodCall("GeoM", "Scale", []*Value{geoPtr, sx, sy}, []*Type{PtrType(geoT), I16Type, I16Type}, nil)
		if err != nil {
			return nil, nil, true, err
		}
		return nil, goResTypes, true, nil
	}

	return nil, nil, false, nil
}

func (fb *funcBuilder) lowerEbitenColorScaleMethod(recvExpr ast.Expr, idxPath []int, methodName string, call *ast.CallExpr, goResTypes []types.Type) ([]*Value, []types.Type, bool, error) {
	csT := fb.l.ebitenrtColorScaleType()
	csPtr, err := fb.lowerReceiver(recvExpr, idxPath, PtrType(csT))
	if err != nil {
		return nil, nil, true, err
	}

	switch methodName {
	case "Reset":
		_, err = fb.emitEbitenrtMethodCall("ColorScale", "Reset", []*Value{csPtr}, []*Type{PtrType(csT)}, nil)
		if err != nil {
			return nil, nil, true, err
		}
		return nil, goResTypes, true, nil

	case "Scale":
		r, err := fb.lowerFloat32AsColorU8(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		g, err := fb.lowerFloat32AsColorU8(call.Args[1])
		if err != nil {
			return nil, nil, true, err
		}
		b, err := fb.lowerFloat32AsColorU8(call.Args[2])
		if err != nil {
			return nil, nil, true, err
		}
		a, err := fb.lowerFloat32AsColorU8(call.Args[3])
		if err != nil {
			return nil, nil, true, err
		}
		_, err = fb.emitEbitenrtMethodCall("ColorScale", "Scale", []*Value{csPtr, r, g, b, a}, []*Type{PtrType(csT), U8Type, U8Type, U8Type, U8Type}, nil)
		if err != nil {
			return nil, nil, true, err
		}
		return nil, goResTypes, true, nil

	case "ScaleWithColor":
		clrPtr, clrT, err := fb.lowerAggregatePtr(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		r := fb.loadStructField(clrPtr, clrT, 0)
		g := fb.loadStructField(clrPtr, clrT, 1)
		b := fb.loadStructField(clrPtr, clrT, 2)
		a := fb.loadStructField(clrPtr, clrT, 3)
		_, err = fb.emitEbitenrtMethodCall("ColorScale", "Scale", []*Value{csPtr, r, g, b, a}, []*Type{PtrType(csT), U8Type, U8Type, U8Type, U8Type}, nil)
		if err != nil {
			return nil, nil, true, err
		}
		return nil, goResTypes, true, nil
	}

	return nil, nil, false, nil
}

func (fb *funcBuilder) lowerEbitenAudioContextMethod(methodName string, call *ast.CallExpr, goResTypes []types.Type) ([]*Value, []types.Type, bool, error) {
	switch methodName {
	case "NewPlayer":
		idVal, err := fb.lowerDecodeAudioCall(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		return []*Value{idVal, fb.cur.ConstInt(I32Type, 0)}, goResTypes, true, nil
	case "NewPlayerFromBytes":
		idVal, err := fb.lowerDecodeAudioCall(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		return []*Value{idVal}, goResTypes, true, nil
	}
	return nil, nil, false, nil
}

func (fb *funcBuilder) lowerEbitenAudioPlayerMethod(recvExpr ast.Expr, methodName string, call *ast.CallExpr, goResTypes []types.Type) ([]*Value, []types.Type, bool, error) {
	playerID, err := fb.lowerExpr(recvExpr)
	if err != nil {
		return nil, nil, true, err
	}
	playerID = fb.convertIfNeeded(playerID, U16Type)

	switch methodName {
	case "Rewind", "Close":
		return []*Value{fb.cur.ConstInt(I32Type, 0)}, goResTypes, true, nil
	case "Play":
		_, err = fb.emitEbitenrtCall("PlayAudio", []*Value{playerID}, []*Type{U16Type}, nil)
		if err != nil {
			return nil, nil, true, err
		}
		return nil, goResTypes, true, nil
	case "Pause", "PauseAndStopReading":
		_, err = fb.emitEbitenrtCall("PauseAudio", []*Value{playerID}, []*Type{U16Type}, nil)
		if err != nil {
			return nil, nil, true, err
		}
		return nil, goResTypes, true, nil
	case "IsPlaying":
		res, err := fb.emitEbitenrtCall("IsAudioPlaying", []*Value{playerID}, []*Type{U16Type}, []*Type{BoolType})
		if err != nil {
			return nil, nil, true, err
		}
		return []*Value{res}, goResTypes, true, nil
	case "SetVolume":
		return nil, goResTypes, true, nil
	}
	return nil, nil, false, nil
}

func (fb *funcBuilder) loadRectCorners(rectPtr *Value, rectT *Type) (minX, minY, maxX, maxY *Value) {
	minPtr := fb.cur.NewValue(OpFieldPtr, PtrType(rectT.Fields[0].Type), rectPtr)
	minPtr.AuxInt = int64(rectT.Fields[0].Offset)
	maxPtr := fb.cur.NewValue(OpFieldPtr, PtrType(rectT.Fields[1].Type), rectPtr)
	maxPtr.AuxInt = int64(rectT.Fields[1].Offset)
	return fb.loadStructField(minPtr, rectT.Fields[0].Type, 0),
		fb.loadStructField(minPtr, rectT.Fields[0].Type, 1),
		fb.loadStructField(maxPtr, rectT.Fields[1].Type, 0),
		fb.loadStructField(maxPtr, rectT.Fields[1].Type, 1)
}

func (fb *funcBuilder) storeRectCorners(rectPtr *Value, rectT *Type, minX, minY, maxX, maxY *Value) {
	minPtr := fb.cur.NewValue(OpFieldPtr, PtrType(rectT.Fields[0].Type), rectPtr)
	minPtr.AuxInt = int64(rectT.Fields[0].Offset)
	fb.storeStructField(minPtr, rectT.Fields[0].Type, 0, minX)
	fb.storeStructField(minPtr, rectT.Fields[0].Type, 1, minY)
	maxPtr := fb.cur.NewValue(OpFieldPtr, PtrType(rectT.Fields[1].Type), rectPtr)
	maxPtr.AuxInt = int64(rectT.Fields[1].Offset)
	fb.storeStructField(maxPtr, rectT.Fields[1].Type, 0, maxX)
	fb.storeStructField(maxPtr, rectT.Fields[1].Type, 1, maxY)
}

func (fb *funcBuilder) lowerImageRectangleMethod(recvExpr ast.Expr, idxPath []int, methodName string, call *ast.CallExpr, goResTypes []types.Type) ([]*Value, []types.Type, bool, error) {
	rectT := fb.l.imageRectangleType()
	rectPtr, err := fb.lowerReceiver(recvExpr, idxPath, rectT)
	if err != nil {
		return nil, nil, true, err
	}
	minX, minY, maxX, maxY := fb.loadRectCorners(rectPtr, rectT)

	switch methodName {
	case "Dx":
		return []*Value{fb.cur.NewValue(OpSub, I32Type, maxX, minX)}, goResTypes, true, nil
	case "Dy":
		return []*Value{fb.cur.NewValue(OpSub, I32Type, maxY, minY)}, goResTypes, true, nil
	case "Empty":
		cx := fb.cur.NewValue(OpCmp, BoolType, minX, maxX)
		cx.AuxCond = CondGE
		cy := fb.cur.NewValue(OpCmp, BoolType, minY, maxY)
		cy.AuxCond = CondGE
		return []*Value{fb.cur.NewValue(OpOr, BoolType, cx, cy)}, goResTypes, true, nil
	case "Size":
		ptT := fb.l.imagePointType()
		_, ptPtr := fb.allocTemp("__rect_size", ptT)
		fb.storeStructField(ptPtr, ptT, 0, fb.cur.NewValue(OpSub, I32Type, maxX, minX))
		fb.storeStructField(ptPtr, ptT, 1, fb.cur.NewValue(OpSub, I32Type, maxY, minY))
		return []*Value{ptPtr}, goResTypes, true, nil
	case "Add", "Sub":
		ptPtr, ptT, err := fb.lowerAggregatePtr(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		px := fb.loadStructField(ptPtr, ptT, 0)
		py := fb.loadStructField(ptPtr, ptT, 1)
		op := OpAdd
		if methodName == "Sub" {
			op = OpSub
		}
		_, outPtr := fb.allocTemp("__rect_shift", rectT)
		fb.storeRectCorners(outPtr, rectT,
			fb.cur.NewValue(op, I32Type, minX, px),
			fb.cur.NewValue(op, I32Type, minY, py),
			fb.cur.NewValue(op, I32Type, maxX, px),
			fb.cur.NewValue(op, I32Type, maxY, py),
		)
		return []*Value{outPtr}, goResTypes, true, nil
	case "Overlaps":
		sPtr, _, err := fb.lowerAggregatePtr(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		sMinX, sMinY, sMaxX, sMaxY := fb.loadRectCorners(sPtr, rectT)
		c1 := fb.cur.NewValue(OpCmp, BoolType, minX, maxX)
		c1.AuxCond = CondLT
		c2 := fb.cur.NewValue(OpCmp, BoolType, sMinX, sMaxX)
		c2.AuxCond = CondLT
		c3 := fb.cur.NewValue(OpCmp, BoolType, minX, sMaxX)
		c3.AuxCond = CondLT
		c4 := fb.cur.NewValue(OpCmp, BoolType, sMinX, maxX)
		c4.AuxCond = CondLT
		c5 := fb.cur.NewValue(OpCmp, BoolType, minY, sMaxY)
		c5.AuxCond = CondLT
		c6 := fb.cur.NewValue(OpCmp, BoolType, sMinY, maxY)
		c6.AuxCond = CondLT
		c7 := fb.cur.NewValue(OpCmp, BoolType, minY, maxY)
		c7.AuxCond = CondLT
		c8 := fb.cur.NewValue(OpCmp, BoolType, sMinY, sMaxY)
		c8.AuxCond = CondLT
		res := fb.cur.NewValue(OpAnd, BoolType, c1, c2)
		for _, c := range []*Value{c3, c4, c5, c6, c7, c8} {
			res = fb.cur.NewValue(OpAnd, BoolType, res, c)
		}
		return []*Value{res}, goResTypes, true, nil
	}
	return nil, nil, false, nil
}

func (fb *funcBuilder) lowerImagePointMethod(recvExpr ast.Expr, idxPath []int, methodName string, call *ast.CallExpr, goResTypes []types.Type) ([]*Value, []types.Type, bool, error) {
	ptT := fb.l.imagePointType()
	ptPtr, err := fb.lowerReceiver(recvExpr, idxPath, ptT)
	if err != nil {
		return nil, nil, true, err
	}
	px := fb.loadStructField(ptPtr, ptT, 0)
	py := fb.loadStructField(ptPtr, ptT, 1)

	switch methodName {
	case "Add", "Sub":
		qPtr, _, err := fb.lowerAggregatePtr(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		qx := fb.loadStructField(qPtr, ptT, 0)
		qy := fb.loadStructField(qPtr, ptT, 1)
		op := OpAdd
		if methodName == "Sub" {
			op = OpSub
		}
		_, outPtr := fb.allocTemp("__pt_op", ptT)
		fb.storeStructField(outPtr, ptT, 0, fb.cur.NewValue(op, I32Type, px, qx))
		fb.storeStructField(outPtr, ptT, 1, fb.cur.NewValue(op, I32Type, py, qy))
		return []*Value{outPtr}, goResTypes, true, nil
	case "In":
		rectPtr, rectT, err := fb.lowerAggregatePtr(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		minX, minY, maxX, maxY := fb.loadRectCorners(rectPtr, rectT)
		c1 := fb.cur.NewValue(OpCmp, BoolType, minX, px)
		c1.AuxCond = CondLE
		c2 := fb.cur.NewValue(OpCmp, BoolType, px, maxX)
		c2.AuxCond = CondLT
		c3 := fb.cur.NewValue(OpCmp, BoolType, minY, py)
		c3.AuxCond = CondLE
		c4 := fb.cur.NewValue(OpCmp, BoolType, py, maxY)
		c4.AuxCond = CondLT
		res := fb.cur.NewValue(OpAnd, BoolType, c1, c2)
		res = fb.cur.NewValue(OpAnd, BoolType, res, c3)
		res = fb.cur.NewValue(OpAnd, BoolType, res, c4)
		return []*Value{res}, goResTypes, true, nil
	case "Eq":
		qPtr, _, err := fb.lowerAggregatePtr(call.Args[0])
		if err != nil {
			return nil, nil, true, err
		}
		qx := fb.loadStructField(qPtr, ptT, 0)
		qy := fb.loadStructField(qPtr, ptT, 1)
		cx := fb.cur.NewValue(OpCmp, BoolType, px, qx)
		cx.AuxCond = CondEQ
		cy := fb.cur.NewValue(OpCmp, BoolType, py, qy)
		cy.AuxCond = CondEQ
		return []*Value{fb.cur.NewValue(OpAnd, BoolType, cx, cy)}, goResTypes, true, nil
	}
	return nil, nil, false, nil
}

func (fb *funcBuilder) lowerEbitenRunGame(call *ast.CallExpr) (*Value, error) {
	if len(call.Args) != 1 {
		return nil, fmt.Errorf("ir: ebiten.RunGame expects 1 argument, got %d", len(call.Args))
	}
	arg := call.Args[0]
	argGoT := fb.pkg.TypesInfo.TypeOf(arg)
	if argGoT == nil {
		return nil, fmt.Errorf("ir: ebiten.RunGame argument has nil type")
	}
	concreteGoT := argGoT
	if iface, isIface := argGoT.Underlying().(*types.Interface); isIface {
		foundT, ok := fb.l.implMap[iface]
		if !ok {
			return nil, fmt.Errorf("ir: ebiten.RunGame cannot devirtualize %s: no concrete implementation found", iface.String())
		}
		concreteGoT = foundT
	}

	lookupMethod := func(name string) (*types.Func, *Func, error) {
		obj, _, _ := types.LookupFieldOrMethod(concreteGoT, true, nil, name)
		mFn, ok := obj.(*types.Func)
		if !ok {
			return nil, nil, fmt.Errorf("ir: type %s missing method %s required by ebiten.Game", concreteGoT.String(), name)
		}
		irFn, err := fb.l.ensureFuncLowered(mFn)
		if err != nil {
			return nil, nil, err
		}
		return mFn, irFn, nil
	}

	updateGo, updateIR, err := lookupMethod("Update")
	if err != nil {
		return nil, err
	}
	drawGo, drawIR, err := lookupMethod("Draw")
	if err != nil {
		return nil, err
	}
	layoutGo, layoutIR, err := lookupMethod("Layout")
	if err != nil {
		return nil, err
	}

	concreteIR := fb.l.goTypeToIR(concreteGoT)
	gameGlobal := &Global{
		Name:     ebitenGameGlobalName,
		Type:     concreteIR,
		InitData: make([]byte, concreteIR.Size),
	}
	fb.l.unit.Globals = append(fb.l.unit.Globals, gameGlobal)

	gameGlobalAddr := fb.addrOfGlobal(gameGlobal)
	if concreteIR.IsAggregate() {
		srcPtr, _, err := fb.lowerAggregatePtr(arg)
		if err != nil {
			return nil, err
		}
		cp := fb.cur.NewValue(OpMemCopy, VoidType, gameGlobalAddr, srcPtr)
		cp.AuxInt = int64(concreteIR.Size)
	} else {
		val, err := fb.lowerExpr(arg)
		if err != nil {
			return nil, err
		}
		fb.cur.NewValue(OpStore, VoidType, gameGlobalAddr, fb.convertIfNeeded(val, concreteIR))
	}

	fb.l.ebitenBootNeeded = true
	assetsG, tilesG, palettesG, err := fb.l.ensureEbitenBakedGlobals()
	if err != nil {
		return nil, err
	}
	_, err = fb.emitEbitenrtCall("Boot",
		[]*Value{fb.addrOfGlobal(assetsG), fb.addrOfGlobal(tilesG), fb.addrOfGlobal(palettesG)},
		[]*Type{assetsG.Type, tilesG.Type, PtrType(palettesG.Type)},
		nil,
	)
	if err != nil {
		return nil, err
	}

	// Build devirtualized static wrappers passed directly to ebitenrt.RunGameLoop.
	recvArgFor := func(b *BasicBlock, mFn *types.Func) *Value {
		sig := mFn.Type().(*types.Signature)
		recvIR := fb.l.goTypeToIR(sig.Recv().Type())
		gAddr := b.NewValue(OpAddrGlobal, PtrType(gameGlobal.Type))
		gAddr.AuxSymbol = gameGlobal.Name
		if concreteIR.Kind == TypePtr {
			ptrVal := b.NewValue(OpLoad, concreteIR, gAddr)
			return ptrVal
		}
		if recvIR.Kind == TypePtr || recvIR.IsAggregate() {
			return gAddr
		}
		return b.NewValue(OpLoad, recvIR, gAddr)
	}

	updateWrap := &Func{
		Name:    "__chibiten_ebiten_update",
		Results: []*Type{I32Type},
	}
	{
		b := updateWrap.NewBlock("entry")
		recv := recvArgFor(b, updateGo)
		callV := b.NewValue(OpCall, I32Type, recv)
		callV.AuxSymbol = updateIR.Name
		b.Term = Terminator{Kind: TermRet, Results: []*Value{callV}}
		fb.l.unit.Funcs = append(fb.l.unit.Funcs, updateWrap)
	}

	imgT := fb.l.ebitenrtImageHandleType()
	drawWrap := &Func{
		Name:   "__chibiten_ebiten_draw",
		Params: []Param{{Name: "screen", Type: imgT}},
	}
	{
		b := drawWrap.NewBlock("entry")
		recv := recvArgFor(b, drawGo)
		screenPtr := b.NewValue(OpParamAddr, PtrType(imgT))
		screenPtr.AuxInt = 0
		callV := b.NewValue(OpCall, VoidType, recv, screenPtr)
		callV.AuxSymbol = drawIR.Name
		b.Term = Terminator{Kind: TermRet}
		fb.l.unit.Funcs = append(fb.l.unit.Funcs, drawWrap)
	}

	layoutWrap := &Func{
		Name:    "__chibiten_ebiten_layout",
		Params:  []Param{{Name: "w", Type: I32Type}, {Name: "h", Type: I32Type}},
		Results: []*Type{I32Type, I32Type},
	}
	{
		b := layoutWrap.NewBlock("entry")
		recv := recvArgFor(b, layoutGo)
		wVal := b.NewValue(OpParam, I32Type)
		wVal.AuxInt = 0
		hVal := b.NewValue(OpParam, I32Type)
		hVal.AuxInt = 1
		tupT := TupleType([]*Type{I32Type, I32Type})
		callV := b.NewValue(OpCall, tupT, recv, wVal, hVal)
		callV.AuxSymbol = layoutIR.Name
		r0 := b.NewValue(OpSelect, I32Type, callV)
		r0.AuxInt = 0
		r1 := b.NewValue(OpSelect, I32Type, callV)
		r1.AuxInt = 1
		b.Term = Terminator{Kind: TermRet, Results: []*Value{r0, r1}}
		fb.l.unit.Funcs = append(fb.l.unit.Funcs, layoutWrap)
	}

	updateFnT := FuncType(nil, []*Type{I32Type})
	drawFnT := FuncType([]*Type{imgT}, nil)
	layoutFnT := FuncType([]*Type{I32Type, I32Type}, []*Type{I32Type, I32Type})

	uRef := fb.cur.NewValue(OpAddrFunc, updateFnT)
	uRef.AuxSymbol = updateWrap.Name
	dRef := fb.cur.NewValue(OpAddrFunc, drawFnT)
	dRef.AuxSymbol = drawWrap.Name
	lRef := fb.cur.NewValue(OpAddrFunc, layoutFnT)
	lRef.AuxSymbol = layoutWrap.Name

	return fb.emitEbitenrtCall("RunGameLoop",
		[]*Value{uRef, dRef, lRef},
		[]*Type{updateFnT, drawFnT, layoutFnT},
		[]*Type{I32Type},
	)
}

func (l *lowerer) ensureEbitenBootInit() error {
	if !l.ebitenBootNeeded {
		return nil
	}
	assetsG, tilesG, palettesG, err := l.ensureEbitenBakedGlobals()
	if err != nil {
		return err
	}
	callee, err := l.lookupEbitenrtFunc("Boot",
		[]*Type{assetsG.Type, tilesG.Type, PtrType(palettesG.Type)},
		nil,
	)
	if err != nil {
		return err
	}
	bootInit := &Func{Name: "__chibiten_ebiten_boot"}
	b := bootInit.NewBlock("entry")
	aRef := b.NewValue(OpAddrGlobal, PtrType(assetsG.Type))
	aRef.AuxSymbol = assetsG.Name
	tRef := b.NewValue(OpAddrGlobal, PtrType(tilesG.Type))
	tRef.AuxSymbol = tilesG.Name
	pRef := b.NewValue(OpAddrGlobal, PtrType(palettesG.Type))
	pRef.AuxSymbol = palettesG.Name
	call := b.NewValue(OpCall, VoidType, aRef, tRef, pRef)
	call.AuxSymbol = callee.Name
	b.Term = Terminator{Kind: TermRet}

	l.unit.Funcs = append(l.unit.Funcs, bootInit)
	l.unit.InitFuncs = append([]*Func{bootInit}, l.unit.InitFuncs...)
	return nil
}
