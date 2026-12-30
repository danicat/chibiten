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
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/danicat/chibiten/internal/hal/md"
)

// AssetCookieMagic is the 4-byte prefix stored in compiled ROM .rodata
// placeholders for baked //go:embed assets.
const AssetCookieMagic = "CHBA"

// SFXSampleRate is the target sample rate in Hz for baked 8-bit unsigned PCM SFX.
const SFXSampleRate = 11025

// Cookie role codes encoded into byte 6 of an 8-byte CHBA asset cookie.
const (
	CookieRoleSprite  uint8 = 1
	CookieRolePlaneA  uint8 = 2
	CookieRolePlaneB  uint8 = 3
	CookieRoleWindow  uint8 = 4
	CookieRoleTileset uint8 = 5
	CookieRoleMusic   uint8 = 6
	CookieRoleSFX     uint8 = 7
)

// Cookie flag bits encoded into byte 7 of an 8-byte CHBA asset cookie.
const (
	CookieFlagPalMask   uint8 = 0x03
	CookieFlagPriority  uint8 = 1 << 2
	CookieFlagShadow    uint8 = 1 << 3
	CookieFlagHighlight uint8 = 1 << 4
	CookieFlagHScrollM  uint8 = 0x03 << 3
	CookieFlagVScroll2T uint8 = 1 << 5
)

// Plane role names normalized from //chibiten:plane directives.
const (
	PlaneRoleA      = "A"
	PlaneRoleB      = "B"
	PlaneRoleWindow = "window"
)

// DirectiveKind identifies which asset directive was parsed above a //go:embed variable.
type DirectiveKind uint8

const (
	DirectiveNone DirectiveKind = iota
	DirectiveSprite
	DirectivePlane
	DirectiveTileset
	DirectiveMusic
	DirectiveSFX
)

// DirectiveSpec holds validated options parsed from a //chibiten:* asset directive.
type DirectiveSpec struct {
	Kind      DirectiveKind
	Plane     string // "A", "B", or "window" for DirectivePlane
	Palette   uint8  // 0..3
	FrameW    int    // Sprite frame width in pixels (0 = image width)
	FrameH    int    // Sprite frame height in pixels (0 = image height)
	HScroll   uint8  // md.HScrollPlane, md.HScrollCell, or md.HScrollLine
	VScroll   uint8  // md.VScrollPlane or md.VScroll2Tile
	Priority  bool
	Shadow    bool
	Highlight bool
	ChromaKey string // Normalized "#RRGGBB" when specified
}

// DirectiveAssetInput pairs a Go variable name and source asset path with its DirectiveSpec.
type DirectiveAssetInput struct {
	VarName  string
	FilePath string
	Spec     DirectiveSpec
}

// SpriteSubChunk describes one hardware sprite piece (at most 4x4 tiles, 32x32 px)
// within a sprite animation frame.
type SpriteSubChunk struct {
	OffsetX     int
	OffsetY     int
	WidthTiles  int
	HeightTiles int
	TileOffset  int
	TileCount   int
}

// BakedDirectiveSprite describes a baked sprite sheet stored in contiguous column-major order.
type BakedDirectiveSprite struct {
	AssetID       uint16
	VarName       string
	Palette       uint8
	Priority      bool
	Shadow        bool
	Highlight     bool
	StartTile     uint16
	TileCount     uint16
	FrameCount    uint16
	FrameW        uint16
	FrameH        uint16
	SubChunkCols  uint16
	SubChunkRows  uint16
	TilesPerFrame uint16
	SubChunks     []SpriteSubChunk
}

// BakedDirectivePlane describes a baked Plane A, Plane B, or Window nametable.
type BakedDirectivePlane struct {
	AssetID          uint16
	VarName          string
	Plane            string
	Palette          uint8
	HScroll          uint8
	VScroll          uint8
	Priority         bool
	TilesW           int
	TilesH           int
	NametableWords   []uint16
	UniqueTilesAdded int
}

// BakedDirectiveTileset describes a deduplicated tileset baked into the shared TilePool.
type BakedDirectiveTileset struct {
	AssetID    uint16
	VarName    string
	Palette    uint8
	TilesW     int
	TilesH     int
	StartTile  uint16
	TileCount  int
	Placements []TilePlacement
}

// DirectiveAudioFormat identifies the runtime payload format for baked audio.
type DirectiveAudioFormat uint8

const (
	DirectiveAudioPCM8U11025  DirectiveAudioFormat = 1
	DirectiveAudioXGC         DirectiveAudioFormat = 2
	DirectiveAudioPSGBytecode DirectiveAudioFormat = 3
)

// BakedDirectiveAudio holds validated or transcoded audio data for runtime playback.
type BakedDirectiveAudio struct {
	AssetID    uint16
	VarName    string
	Kind       DirectiveKind
	Format     DirectiveAudioFormat
	SampleRate int
	Data       []byte
}

// BakedDirectiveAsset links one input variable to its 8-byte cookie and baked payload.
type BakedDirectiveAsset struct {
	AssetID     uint16
	VarName     string
	FilePath    string
	Spec        DirectiveSpec
	Role        uint8
	CookieFlags uint8
	Cookie      [8]byte
	RawBytes    int
	Sprite      *BakedDirectiveSprite
	Plane       *BakedDirectivePlane
	Tileset     *BakedDirectiveTileset
	Audio       *BakedDirectiveAudio
}

// DirectiveBudget reports VRAM, CRAM, plane, and ROM consumption for a baked asset set.
type DirectiveBudget struct {
	VRAMTilesUsed    int
	VRAMTileBudget   int
	VRAMBytesUsed    int
	CRAMPalettesUsed int
	CRAMColorsPerPal [md.CRAMPalettes]int
	PlaneAUsed       bool
	PlaneBUsed       bool
	WindowUsed       bool
	AssetROMBytes    int
	RawInputBytes    int
}

// DirectiveBakeSet holds all compiled tiles, palettes, nametables, audio streams, and budgets.
type DirectiveBakeSet struct {
	MaxTiles    int
	TilePool    *TilePool
	TileBytes   []byte
	Palettes    [md.CRAMPalettes][md.ColorsPerPalette]uint16
	PaletteUsed [md.CRAMPalettes]bool

	Assets   []*BakedDirectiveAsset
	ByVar    map[string]*BakedDirectiveAsset
	ByID     map[uint16]*BakedDirectiveAsset
	PlaneA   *BakedDirectivePlane
	PlaneB   *BakedDirectivePlane
	Window   *BakedDirectivePlane
	Sprites  []*BakedDirectiveSprite
	Tilesets []*BakedDirectiveTileset
	Music    []*BakedDirectiveAudio
	SFX      []*BakedDirectiveAudio

	Budget DirectiveBudget
}

// MakeAssetCookie encodes an 8-byte CHBA magic cookie for compiled ROM .rodata tables.
func MakeAssetCookie(assetID uint16, role uint8, flags uint8) [8]byte {
	return [8]byte{
		AssetCookieMagic[0],
		AssetCookieMagic[1],
		AssetCookieMagic[2],
		AssetCookieMagic[3],
		byte(assetID >> 8),
		byte(assetID),
		role,
		flags,
	}
}

// ParseAssetCookie decodes an 8-byte CHBA magic cookie from ROM .rodata.
func ParseAssetCookie(data []byte) (assetID uint16, role uint8, flags uint8, ok bool) {
	if len(data) != 8 {
		return 0, 0, 0, false
	}
	if data[0] != AssetCookieMagic[0] || data[1] != AssetCookieMagic[1] ||
		data[2] != AssetCookieMagic[2] || data[3] != AssetCookieMagic[3] {
		return 0, 0, 0, false
	}
	assetID = (uint16(data[4]) << 8) | uint16(data[5])
	return assetID, data[6], data[7], true
}

// ParseAssetDirective parses a //chibiten:* asset directive above a //go:embed variable.
// Unrelated directives (such as rodata, align, overlay, asm, title, sram) return found=false, err=nil.
func ParseAssetDirective(commentText string) (DirectiveSpec, bool, error) {
	trimmed := strings.TrimSpace(commentText)
	if !strings.HasPrefix(trimmed, "//") {
		return DirectiveSpec{}, false, nil
	}
	afterSlash := strings.TrimSpace(strings.TrimPrefix(trimmed, "//"))
	if !strings.HasPrefix(afterSlash, "chibiten:") {
		return DirectiveSpec{}, false, nil
	}
	rest := strings.TrimPrefix(afterSlash, "chibiten:")
	if rest == "" {
		return DirectiveSpec{}, false, nil
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return DirectiveSpec{}, false, nil
	}

	name := fields[0]
	args := fields[1:]

	switch name {
	case "sprite":
		spec, err := parseSpriteDirectiveArgs(args)
		return spec, true, err
	case "plane":
		spec, err := parsePlaneDirectiveArgs(args)
		return spec, true, err
	case "tileset":
		spec, err := parseTilesetDirectiveArgs(args)
		return spec, true, err
	case "music":
		if len(args) > 0 {
			return DirectiveSpec{}, true, fmt.Errorf("bake: //chibiten:music takes no arguments (got %q)", strings.Join(args, " "))
		}
		return DirectiveSpec{Kind: DirectiveMusic}, true, nil
	case "sfx":
		if len(args) > 0 {
			return DirectiveSpec{}, true, fmt.Errorf("bake: //chibiten:sfx takes no arguments (got %q)", strings.Join(args, " "))
		}
		return DirectiveSpec{Kind: DirectiveSFX}, true, nil
	case "rodata", "align", "overlay", "overlay_exempt", "asm",
		"title", "overseas_title", "copyright", "serial", "region", "sram":
		return DirectiveSpec{}, false, nil
	default:
		return DirectiveSpec{}, false, nil
	}
}

func parseSpriteDirectiveArgs(args []string) (DirectiveSpec, error) {
	spec := DirectiveSpec{Kind: DirectiveSprite}
	seen := make(map[string]bool, len(args))
	for _, tok := range args {
		key, val, hasEq := strings.Cut(tok, "=")
		if seen[key] {
			return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:sprite duplicate option %q", key)
		}
		seen[key] = true
		if hasEq {
			switch key {
			case "pal":
				pal, err := parseDirectivePalette(val)
				if err != nil {
					return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:sprite: %w", err)
				}
				spec.Palette = pal
			case "frame":
				fw, fh, err := parseDirectiveFrameSize(val)
				if err != nil {
					return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:sprite: %w", err)
				}
				spec.FrameW = fw
				spec.FrameH = fh
			case "chroma":
				ck, err := parseDirectiveChroma(val)
				if err != nil {
					return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:sprite: %w", err)
				}
				spec.ChromaKey = ck
			default:
				return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:sprite unknown option %q", tok)
			}
			continue
		}
		switch tok {
		case "prio":
			spec.Priority = true
		case "shadow":
			spec.Shadow = true
		case "highlight":
			spec.Highlight = true
		default:
			return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:sprite unknown flag %q", tok)
		}
	}
	return spec, nil
}

func parsePlaneDirectiveArgs(args []string) (DirectiveSpec, error) {
	if len(args) == 0 {
		return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:plane requires plane name (A, B, or window)")
	}
	planeName, err := normalizeDirectivePlane(args[0])
	if err != nil {
		return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:plane: %w", err)
	}
	spec := DirectiveSpec{
		Kind:    DirectivePlane,
		Plane:   planeName,
		HScroll: md.HScrollPlane,
		VScroll: md.VScrollPlane,
	}
	seen := make(map[string]bool, len(args))
	for _, tok := range args[1:] {
		key, val, hasEq := strings.Cut(tok, "=")
		if seen[key] {
			return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:plane duplicate option %q", key)
		}
		seen[key] = true
		if hasEq {
			switch key {
			case "pal":
				pal, err := parseDirectivePalette(val)
				if err != nil {
					return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:plane: %w", err)
				}
				spec.Palette = pal
			case "hscroll":
				hs, err := parseDirectiveHScroll(val)
				if err != nil {
					return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:plane: %w", err)
				}
				spec.HScroll = hs
			case "vscroll":
				vs, err := parseDirectiveVScroll(val)
				if err != nil {
					return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:plane: %w", err)
				}
				spec.VScroll = vs
			case "chroma":
				ck, err := parseDirectiveChroma(val)
				if err != nil {
					return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:plane: %w", err)
				}
				spec.ChromaKey = ck
			default:
				return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:plane unknown option %q", tok)
			}
			continue
		}
		switch tok {
		case "prio":
			spec.Priority = true
		default:
			return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:plane unknown flag %q", tok)
		}
	}
	return spec, nil
}

func parseTilesetDirectiveArgs(args []string) (DirectiveSpec, error) {
	spec := DirectiveSpec{Kind: DirectiveTileset}
	seen := make(map[string]bool, len(args))
	for _, tok := range args {
		key, val, hasEq := strings.Cut(tok, "=")
		if seen[key] {
			return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:tileset duplicate option %q", key)
		}
		seen[key] = true
		if !hasEq {
			return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:tileset unknown flag %q", tok)
		}
		switch key {
		case "pal":
			pal, err := parseDirectivePalette(val)
			if err != nil {
				return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:tileset: %w", err)
			}
			spec.Palette = pal
		case "chroma":
			ck, err := parseDirectiveChroma(val)
			if err != nil {
				return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:tileset: %w", err)
			}
			spec.ChromaKey = ck
		default:
			return DirectiveSpec{}, fmt.Errorf("bake: //chibiten:tileset unknown option %q", tok)
		}
	}
	return spec, nil
}

func normalizeDirectivePlane(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "a":
		return PlaneRoleA, nil
	case "b":
		return PlaneRoleB, nil
	case "window":
		return PlaneRoleWindow, nil
	default:
		return "", fmt.Errorf("invalid plane %q (expected A, B, or window)", s)
	}
}

func parseDirectivePalette(s string) (uint8, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 || n >= md.CRAMPalettes {
		return 0, fmt.Errorf("invalid palette %q (expected 0..3)", s)
	}
	return uint8(n), nil
}

func parseDirectiveFrameSize(s string) (int, int, error) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(s)), "x")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return 0, 0, fmt.Errorf("invalid frame %q (expected WxH with positive multiples of 8)", s)
	}
	w, errW := strconv.Atoi(parts[0])
	h, errH := strconv.Atoi(parts[1])
	if errW != nil || errH != nil || w <= 0 || h <= 0 || w%8 != 0 || h%8 != 0 {
		return 0, 0, fmt.Errorf("invalid frame %q (width and height must be positive multiples of 8)", s)
	}
	return w, h, nil
}

func parseDirectiveChroma(s string) (string, error) {
	t := strings.TrimSpace(s)
	if len(t) != 7 || t[0] != '#' {
		return "", fmt.Errorf("invalid chroma %q (expected #RRGGBB)", s)
	}
	if _, err := strconv.ParseUint(t[1:], 16, 32); err != nil {
		return "", fmt.Errorf("invalid chroma %q (expected #RRGGBB hex)", s)
	}
	return "#" + strings.ToUpper(t[1:]), nil
}

func parseDirectiveHScroll(s string) (uint8, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "plane":
		return md.HScrollPlane, nil
	case "cell":
		return md.HScrollCell, nil
	case "line":
		return md.HScrollLine, nil
	default:
		return 0, fmt.Errorf("invalid hscroll %q (expected plane, cell, or line)", s)
	}
}

func parseDirectiveVScroll(s string) (uint8, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "plane":
		return md.VScrollPlane, nil
	case "2tile":
		return md.VScroll2Tile, nil
	default:
		return 0, fmt.Errorf("invalid vscroll %q (expected plane or 2tile)", s)
	}
}

// BakeDirectiveAssets validates and compiles //chibiten:* annotated embed assets
// into shared VRAM tiles, CRAM palettes, packed nametables, sprite descriptors,
// and baked audio streams.
func BakeDirectiveAssets(inputs []DirectiveAssetInput, maxTiles int) (*DirectiveBakeSet, error) {
	if maxTiles == 0 {
		maxTiles = DefaultMaxTilesPerScene
	}
	if maxTiles < 1 || maxTiles > int(md.MaxVRAMTiles) {
		return nil, fmt.Errorf("bake: maxTiles %d must be in 1..%d", maxTiles, md.MaxVRAMTiles)
	}
	if len(inputs) > 0xFFFF {
		return nil, fmt.Errorf("bake: %d directive assets exceed uint16 AssetID limit", len(inputs))
	}

	set := &DirectiveBakeSet{
		MaxTiles: maxTiles,
		TilePool: NewTilePool("directive", maxTiles),
		ByVar:    make(map[string]*BakedDirectiveAsset, len(inputs)),
		ByID:     make(map[uint16]*BakedDirectiveAsset, len(inputs)),
		Budget: DirectiveBudget{
			VRAMTileBudget: maxTiles,
		},
	}

	var pals [md.CRAMPalettes]*BakedPalette
	for i := 0; i < md.CRAMPalettes; i++ {
		pals[i] = &BakedPalette{
			Name:       fmt.Sprintf("pal_%d", i),
			Slot:       uint8(i),
			colorToIdx: make(map[uint16]uint8, MaxOpaqueColorsPerPalette),
		}
	}

	var audioROMBytes int
	var nametableROMBytes int

	for idx, in := range inputs {
		if strings.TrimSpace(in.VarName) == "" {
			return nil, fmt.Errorf("bake: directive input[%d] has empty variable name", idx)
		}
		if _, dup := set.ByVar[in.VarName]; dup {
			return nil, fmt.Errorf("bake: duplicate directive variable %q", in.VarName)
		}
		if strings.TrimSpace(in.FilePath) == "" {
			return nil, fmt.Errorf("bake: directive variable %s has empty file path", in.VarName)
		}

		rawBytes, err := os.ReadFile(in.FilePath)
		if err != nil {
			return nil, fmt.Errorf("bake: read asset %s (%q): %w", in.VarName, in.FilePath, err)
		}
		set.Budget.RawInputBytes += len(rawBytes)

		assetID := uint16(idx + 1)
		role, cookieFlags, err := directiveCookieMeta(in.Spec)
		if err != nil {
			return nil, fmt.Errorf("bake: %s: %w", in.VarName, err)
		}
		cookie := MakeAssetCookie(assetID, role, cookieFlags)

		baked := &BakedDirectiveAsset{
			AssetID:     assetID,
			VarName:     in.VarName,
			FilePath:    in.FilePath,
			Spec:        in.Spec,
			Role:        role,
			CookieFlags: cookieFlags,
			Cookie:      cookie,
			RawBytes:    len(rawBytes),
		}

		switch in.Spec.Kind {
		case DirectivePlane:
			if int(in.Spec.Palette) >= md.CRAMPalettes {
				return nil, fmt.Errorf("bake: %s palette %d out of range 0..3", in.VarName, in.Spec.Palette)
			}
			plane, err := bakeDirectivePlane(in, rawBytes, assetID, pals[in.Spec.Palette], maxTiles, set)
			if err != nil {
				return nil, err
			}
			set.PaletteUsed[in.Spec.Palette] = true
			baked.Plane = plane
			nametableROMBytes += len(plane.NametableWords) * 2
			switch plane.Plane {
			case PlaneRoleA:
				if set.PlaneA != nil {
					return nil, fmt.Errorf("bake: multiple Plane A directives (%s and %s); at most 1 allowed", set.PlaneA.VarName, in.VarName)
				}
				set.PlaneA = plane
				set.Budget.PlaneAUsed = true
			case PlaneRoleB:
				if set.PlaneB != nil {
					return nil, fmt.Errorf("bake: multiple Plane B directives (%s and %s); at most 1 allowed", set.PlaneB.VarName, in.VarName)
				}
				set.PlaneB = plane
				set.Budget.PlaneBUsed = true
			case PlaneRoleWindow:
				if set.Window != nil {
					return nil, fmt.Errorf("bake: multiple Window directives (%s and %s); at most 1 allowed", set.Window.VarName, in.VarName)
				}
				set.Window = plane
				set.Budget.WindowUsed = true
			}

		case DirectiveTileset:
			if int(in.Spec.Palette) >= md.CRAMPalettes {
				return nil, fmt.Errorf("bake: %s palette %d out of range 0..3", in.VarName, in.Spec.Palette)
			}
			ts, err := bakeDirectiveTileset(in, rawBytes, assetID, pals[in.Spec.Palette], set.TilePool)
			if err != nil {
				return nil, err
			}
			set.PaletteUsed[in.Spec.Palette] = true
			baked.Tileset = ts
			set.Tilesets = append(set.Tilesets, ts)

		case DirectiveSprite:
			if int(in.Spec.Palette) >= md.CRAMPalettes {
				return nil, fmt.Errorf("bake: %s palette %d out of range 0..3", in.VarName, in.Spec.Palette)
			}
			sp, err := bakeDirectiveSprite(in, rawBytes, assetID, pals[in.Spec.Palette], set.TilePool)
			if err != nil {
				return nil, err
			}
			set.PaletteUsed[in.Spec.Palette] = true
			baked.Sprite = sp
			set.Sprites = append(set.Sprites, sp)

		case DirectiveMusic:
			aud, err := bakeDirectiveMusic(in, rawBytes, assetID)
			if err != nil {
				return nil, err
			}
			baked.Audio = aud
			set.Music = append(set.Music, aud)
			audioROMBytes += len(aud.Data)

		case DirectiveSFX:
			aud, err := bakeDirectiveSFX(in, rawBytes, assetID)
			if err != nil {
				return nil, err
			}
			baked.Audio = aud
			set.SFX = append(set.SFX, aud)
			audioROMBytes += len(aud.Data)

		default:
			return nil, fmt.Errorf("bake: %s has unsupported directive kind %d", in.VarName, in.Spec.Kind)
		}

		set.Assets = append(set.Assets, baked)
		set.ByVar[in.VarName] = baked
		set.ByID[assetID] = baked
	}

	set.TileBytes = set.TilePool.PackedBytes()
	for i := 0; i < md.CRAMPalettes; i++ {
		set.Palettes[i] = pals[i].Colors
		set.Budget.CRAMColorsPerPal[i] = pals[i].ColorCount
		if set.PaletteUsed[i] {
			set.Budget.CRAMPalettesUsed++
		}
	}

	set.Budget.VRAMTilesUsed = set.TilePool.ActiveCount()
	set.Budget.VRAMBytesUsed = set.Budget.VRAMTilesUsed * int(md.TileBytes)
	set.Budget.AssetROMBytes = len(set.TileBytes) +
		nametableROMBytes +
		set.Budget.CRAMPalettesUsed*(md.ColorsPerPalette*2) +
		audioROMBytes +
		len(set.Assets)*8

	return set, nil
}

func directiveCookieMeta(spec DirectiveSpec) (role uint8, flags uint8, err error) {
	flags = spec.Palette & CookieFlagPalMask
	switch spec.Kind {
	case DirectiveSprite:
		if spec.Priority {
			flags |= CookieFlagPriority
		}
		if spec.Shadow {
			flags |= CookieFlagShadow
		}
		if spec.Highlight {
			flags |= CookieFlagHighlight
		}
		return CookieRoleSprite, flags, nil
	case DirectivePlane:
		if spec.Priority {
			flags |= CookieFlagPriority
		}
		flags |= (spec.HScroll & 0x03) << 3
		if spec.VScroll == md.VScroll2Tile {
			flags |= CookieFlagVScroll2T
		}
		switch spec.Plane {
		case PlaneRoleA:
			return CookieRolePlaneA, flags, nil
		case PlaneRoleB:
			return CookieRolePlaneB, flags, nil
		case PlaneRoleWindow:
			return CookieRoleWindow, flags, nil
		default:
			return 0, 0, fmt.Errorf("invalid plane %q", spec.Plane)
		}
	case DirectiveTileset:
		return CookieRoleTileset, flags, nil
	case DirectiveMusic:
		return CookieRoleMusic, 0, nil
	case DirectiveSFX:
		return CookieRoleSFX, 0, nil
	default:
		return 0, 0, fmt.Errorf("unknown directive kind %d", spec.Kind)
	}
}

func decodeDirectivePNGTiles(in DirectiveAssetInput, rawBytes []byte, pal *BakedPalette) (w, h int, rawTiles [][md.TileBytes]byte, err error) {
	if int(in.Spec.Palette) >= md.CRAMPalettes {
		return 0, 0, nil, fmt.Errorf("bake: %s palette %d out of range 0..3", in.VarName, in.Spec.Palette)
	}
	ck, err := parseChromaKeySpec(in.Spec.ChromaKey, 0)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("bake: %s: %w", in.VarName, err)
	}
	img, err := decodePNGBytes(rawBytes, in.FilePath)
	if err != nil {
		return 0, 0, nil, err
	}
	bounds := img.Bounds()
	w, h = bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 || w%8 != 0 || h%8 != 0 {
		return 0, 0, nil, fmt.Errorf("bake: %s (%s) dimensions %dx%d must be positive multiples of 8", in.VarName, in.FilePath, w, h)
	}

	grid := extractNRGBAGrid(img, ck)
	normalizeGridAlpha(&grid)
	rawTiles, err = encodeGridStrict(grid, pal, false, in.FilePath)
	if err != nil {
		return 0, 0, nil, err
	}
	return w, h, rawTiles, nil
}

func decodePNGBytes(raw []byte, label string) (image.Image, error) {
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("bake: decode PNG %q: %w", label, err)
	}
	return img, nil
}
func packDirectiveVDPcell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool, maxTiles int) (uint16, error) {
	if int(tileIdx) >= maxTiles {
		return 0, fmt.Errorf("bake: tile index %d exceeds maxTiles %d", tileIdx, maxTiles)
	}
	w := tileIdx | (uint16(pal&0x03) << 13)
	if hFlip {
		w |= 1 << 11
	}
	if vFlip {
		w |= 1 << 12
	}
	if prio {
		w |= 1 << 15
	}
	return w, nil
}

func bakeDirectivePlane(
	in DirectiveAssetInput,
	rawBytes []byte,
	assetID uint16,
	pal *BakedPalette,
	maxTiles int,
	set *DirectiveBakeSet,
) (*BakedDirectivePlane, error) {
	planeName, err := normalizeDirectivePlane(in.Spec.Plane)
	if err != nil {
		return nil, fmt.Errorf("bake: %s: %w", in.VarName, err)
	}
	w, h, rawTiles, err := decodeDirectivePNGTiles(in, rawBytes, pal)
	if err != nil {
		return nil, err
	}
	tilesW := w / 8
	tilesH := h / 8
	words := make([]uint16, tilesW*tilesH)
	uniqueAdded := 0
	for ty := 0; ty < tilesH; ty++ {
		for tx := 0; tx < tilesW; tx++ {
			idx := ty*tilesW + tx
			pl, isNew, err := set.TilePool.AddDeduplicated(rawTiles[idx], in.FilePath, tx, ty)
			if err != nil {
				return nil, err
			}
			if isNew {
				uniqueAdded++
			}
			cell, err := packDirectiveVDPcell(pl.TileID, in.Spec.Palette, pl.HFlip, pl.VFlip, in.Spec.Priority, maxTiles)
			if err != nil {
				return nil, err
			}
			words[idx] = cell
		}
	}
	return &BakedDirectivePlane{
		AssetID:          assetID,
		VarName:          in.VarName,
		Plane:            planeName,
		Palette:          in.Spec.Palette,
		HScroll:          in.Spec.HScroll,
		VScroll:          in.Spec.VScroll,
		Priority:         in.Spec.Priority,
		TilesW:           tilesW,
		TilesH:           tilesH,
		NametableWords:   words,
		UniqueTilesAdded: uniqueAdded,
	}, nil
}

func bakeDirectiveTileset(
	in DirectiveAssetInput,
	rawBytes []byte,
	assetID uint16,
	pal *BakedPalette,
	pool *TilePool,
) (*BakedDirectiveTileset, error) {
	w, h, rawTiles, err := decodeDirectivePNGTiles(in, rawBytes, pal)
	if err != nil {
		return nil, err
	}
	tilesW := w / 8
	tilesH := h / 8
	placements := make([]TilePlacement, tilesW*tilesH)
	var startTile uint16
	tileCount := 0
	for ty := 0; ty < tilesH; ty++ {
		for tx := 0; tx < tilesW; tx++ {
			idx := ty*tilesW + tx
			pl, isNew, err := pool.AddDeduplicated(rawTiles[idx], in.FilePath, tx, ty)
			if err != nil {
				return nil, err
			}
			placements[idx] = pl
			if isNew {
				if startTile == 0 {
					startTile = pl.TileID
				}
				tileCount++
			}
		}
	}
	return &BakedDirectiveTileset{
		AssetID:    assetID,
		VarName:    in.VarName,
		Palette:    in.Spec.Palette,
		TilesW:     tilesW,
		TilesH:     tilesH,
		StartTile:  startTile,
		TileCount:  tileCount,
		Placements: placements,
	}, nil
}

func bakeDirectiveSprite(
	in DirectiveAssetInput,
	rawBytes []byte,
	assetID uint16,
	pal *BakedPalette,
	pool *TilePool,
) (*BakedDirectiveSprite, error) {
	w, h, rawTiles, err := decodeDirectivePNGTiles(in, rawBytes, pal)
	if err != nil {
		return nil, err
	}
	fw := in.Spec.FrameW
	fh := in.Spec.FrameH
	if fw == 0 {
		fw = w
	}
	if fh == 0 {
		fh = h
	}
	if fw <= 0 || fh <= 0 || fw%8 != 0 || fh%8 != 0 {
		return nil, fmt.Errorf("bake: %s (%s) frame dimensions %dx%d must be positive multiples of 8", in.VarName, in.FilePath, fw, fh)
	}
	if w%fw != 0 || h%fh != 0 {
		return nil, fmt.Errorf("bake: %s (%s) image %dx%d is not divisible by frame size %dx%d", in.VarName, in.FilePath, w, h, fw, fh)
	}

	tilesX := w / 8
	fwTiles := fw / 8
	fhTiles := fh / 8
	framesX := w / fw
	framesY := h / fh
	frameCount := framesX * framesY
	tilesPerFrame := fwTiles * fhTiles

	subCols := (fwTiles + 3) / 4
	subRows := (fhTiles + 3) / 4
	subChunks := make([]SpriteSubChunk, 0, subCols*subRows)
	tileOff := 0
	for sy := 0; sy < subRows; sy++ {
		ch := fhTiles - sy*4
		if ch > 4 {
			ch = 4
		}
		for sx := 0; sx < subCols; sx++ {
			cw := fwTiles - sx*4
			if cw > 4 {
				cw = 4
			}
			cnt := cw * ch
			subChunks = append(subChunks, SpriteSubChunk{
				OffsetX:     sx * 32,
				OffsetY:     sy * 32,
				WidthTiles:  cw,
				HeightTiles: ch,
				TileOffset:  tileOff,
				TileCount:   cnt,
			})
			tileOff += cnt
		}
	}

	var startTile uint16
	tileCount := 0
	for fy := 0; fy < framesY; fy++ {
		for fx := 0; fx < framesX; fx++ {
			frameTileX0 := fx * fwTiles
			frameTileY0 := fy * fhTiles
			for _, sc := range subChunks {
				scTileX0 := frameTileX0 + (sc.OffsetX / 8)
				scTileY0 := frameTileY0 + (sc.OffsetY / 8)
				for col := 0; col < sc.WidthTiles; col++ {
					for row := 0; row < sc.HeightTiles; row++ {
						tx := scTileX0 + col
						ty := scTileY0 + row
						idx := ty*tilesX + tx
						slot, err := pool.AddContiguous(rawTiles[idx], in.FilePath, tx, ty)
						if err != nil {
							return nil, err
						}
						if startTile == 0 {
							startTile = slot
						}
						tileCount++
					}
				}
			}
		}
	}

	return &BakedDirectiveSprite{
		AssetID:       assetID,
		VarName:       in.VarName,
		Palette:       in.Spec.Palette,
		Priority:      in.Spec.Priority,
		Shadow:        in.Spec.Shadow,
		Highlight:     in.Spec.Highlight,
		StartTile:     startTile,
		TileCount:     uint16(tileCount),
		FrameCount:    uint16(frameCount),
		FrameW:        uint16(fw),
		FrameH:        uint16(fh),
		SubChunkCols:  uint16(subCols),
		SubChunkRows:  uint16(subRows),
		TilesPerFrame: uint16(tilesPerFrame),
		SubChunks:     subChunks,
	}, nil
}

func bakeDirectiveMusic(in DirectiveAssetInput, rawBytes []byte, assetID uint16) (*BakedDirectiveAudio, error) {
	ext := strings.ToLower(filepath.Ext(in.FilePath))

	if ext == ".vgz" || (len(rawBytes) >= 2 && rawBytes[0] == 0x1F && rawBytes[1] == 0x8B) {
		decompressed, err := gunzipBytes(rawBytes, in.FilePath)
		if err != nil {
			return nil, err
		}
		rawBytes = decompressed
	}

	if ext == ".xgc" {
		if err := validateXGCBytes(rawBytes, in.FilePath); err != nil {
			return nil, err
		}
		return &BakedDirectiveAudio{
			AssetID: assetID,
			VarName: in.VarName,
			Kind:    DirectiveMusic,
			Format:  DirectiveAudioXGC,
			Data:    append([]byte(nil), rawBytes...),
		}, nil
	}

	if ext == ".vgm" || ext == ".vgz" || (len(rawBytes) >= 4 && string(rawBytes[:4]) == "Vgm ") {
		xgc, err := VGMToXGC(rawBytes)
		if err != nil {
			return nil, fmt.Errorf("bake: music %s (%s): %w", in.VarName, in.FilePath, err)
		}
		if err := validateXGCBytes(xgc, in.FilePath); err != nil {
			return nil, fmt.Errorf("bake: music %s (%s): %w", in.VarName, in.FilePath, err)
		}
		return &BakedDirectiveAudio{
			AssetID: assetID,
			VarName: in.VarName,
			Kind:    DirectiveMusic,
			Format:  DirectiveAudioXGC,
			Data:    xgc,
		}, nil
	}

	if ext == ".json" {
		stream, _, _, _, err := compileJSONAudio(rawBytes, in.FilePath, nil)
		if err != nil {
			return nil, err
		}
		return &BakedDirectiveAudio{
			AssetID: assetID,
			VarName: in.VarName,
			Kind:    DirectiveMusic,
			Format:  DirectiveAudioPSGBytecode,
			Data:    stream,
		}, nil
	}

	return nil, fmt.Errorf("bake: music %s (%s) has unsupported format (expected .xgc, .vgm, .vgz, or .json)", in.VarName, in.FilePath)
}

func bakeDirectiveSFX(in DirectiveAssetInput, rawBytes []byte, assetID uint16) (*BakedDirectiveAudio, error) {
	ext := strings.ToLower(filepath.Ext(in.FilePath))

	if ext == ".wav" || (len(rawBytes) >= 12 && string(rawBytes[0:4]) == "RIFF" && string(rawBytes[8:12]) == "WAVE") {
		pcm, err := decodeAndResampleWAVTo8U11025(rawBytes, in.FilePath)
		if err != nil {
			return nil, err
		}
		return &BakedDirectiveAudio{
			AssetID:    assetID,
			VarName:    in.VarName,
			Kind:       DirectiveSFX,
			Format:     DirectiveAudioPCM8U11025,
			SampleRate: SFXSampleRate,
			Data:       pcm,
		}, nil
	}

	if ext == ".vgz" || (len(rawBytes) >= 2 && rawBytes[0] == 0x1F && rawBytes[1] == 0x8B) {
		decompressed, err := gunzipBytes(rawBytes, in.FilePath)
		if err != nil {
			return nil, err
		}
		rawBytes = decompressed
	}

	if ext == ".vgm" || ext == ".vgz" || (len(rawBytes) >= 4 && string(rawBytes[:4]) == "Vgm ") {
		stream, _, _, _, err := compileVGMAudio(rawBytes, in.FilePath, nil)
		if err != nil {
			return nil, err
		}
		return &BakedDirectiveAudio{
			AssetID: assetID,
			VarName: in.VarName,
			Kind:    DirectiveSFX,
			Format:  DirectiveAudioPSGBytecode,
			Data:    stream,
		}, nil
	}

	if ext == ".json" {
		stream, _, _, _, err := compileJSONAudio(rawBytes, in.FilePath, nil)
		if err != nil {
			return nil, err
		}
		return &BakedDirectiveAudio{
			AssetID: assetID,
			VarName: in.VarName,
			Kind:    DirectiveSFX,
			Format:  DirectiveAudioPSGBytecode,
			Data:    stream,
		}, nil
	}

	return nil, fmt.Errorf("bake: sfx %s (%s) has unsupported format (expected .wav, .vgm, .vgz, or .json)", in.VarName, in.FilePath)
}

const maxGunzipBytes = 64 * 1024 * 1024 // 64 MiB safety cap against gzip decompression bombs

func gunzipBytes(raw []byte, filename string) ([]byte, error) {
	gr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("bake: open gzip %q: %w", filename, err)
	}
	defer func() { _ = gr.Close() }()
	out, err := io.ReadAll(io.LimitReader(gr, maxGunzipBytes+1))
	if err != nil {
		return nil, fmt.Errorf("bake: decompress %q: %w", filename, err)
	}
	if len(out) > maxGunzipBytes {
		return nil, fmt.Errorf("bake: decompressed %q exceeds maximum size of %d bytes", filename, maxGunzipBytes)
	}
	return out, nil
}

func validateXGCBytes(xgc []byte, filename string) error {
	if len(xgc) < 0x104 {
		return fmt.Errorf("bake: invalid XGC %q (length %d < 260 bytes)", filename, len(xgc))
	}
	smpBlk := int(binary.LittleEndian.Uint16(xgc[0xFC:0xFE])) << 8
	if 0x104+smpBlk > len(xgc) {
		return fmt.Errorf("bake: invalid XGC %q sample block size %d exceeds total %d", filename, smpBlk, len(xgc))
	}
	for i := 0; i < 0x3F; i++ {
		off := binary.LittleEndian.Uint16(xgc[i*4 : i*4+2])
		slen := binary.LittleEndian.Uint16(xgc[i*4+2 : i*4+4])
		if off == 0xFFFF {
			continue
		}
		end := (int(off) << 8) + (int(slen) << 8)
		if end > smpBlk {
			return fmt.Errorf("bake: invalid XGC %q sample[%d] bounds %d exceed sample block %d", filename, i, end, smpBlk)
		}
	}
	musicLen := int(binary.LittleEndian.Uint32(xgc[0x100+smpBlk : 0x104+smpBlk]))
	if musicLen == 0 || 0x104+smpBlk+musicLen > len(xgc) {
		return fmt.Errorf("bake: invalid XGC %q music length %d (total=%d)", filename, musicLen, len(xgc))
	}
	return nil
}

func decodeWAVToMonoFloat(raw []byte, filename string) ([]float64, uint32, error) {
	if len(raw) < 12 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return nil, 0, fmt.Errorf("bake: WAV %q missing RIFF/WAVE header", filename)
	}

	var (
		hasFmt        bool
		hasData       bool
		audioFormat   uint16
		numChannels   uint16
		sampleRate    uint32
		bitsPerSample uint16
		dataBytes     []byte
	)

	pos := 12
	for pos+8 <= len(raw) {
		chunkID := string(raw[pos : pos+4])
		chunkSize := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
		pos += 8
		if chunkSize < 0 || pos+chunkSize > len(raw) {
			return nil, 0, fmt.Errorf("bake: WAV %q truncated %q chunk at offset %d", filename, chunkID, pos-8)
		}
		chunk := raw[pos : pos+chunkSize]
		switch chunkID {
		case "fmt ":
			if len(chunk) < 16 {
				return nil, 0, fmt.Errorf("bake: WAV %q fmt chunk too short (%d bytes)", filename, len(chunk))
			}
			audioFormat = binary.LittleEndian.Uint16(chunk[0:2])
			numChannels = binary.LittleEndian.Uint16(chunk[2:4])
			sampleRate = binary.LittleEndian.Uint32(chunk[4:8])
			bitsPerSample = binary.LittleEndian.Uint16(chunk[14:16])
			hasFmt = true
		case "data":
			dataBytes = chunk
			hasData = true
		}
		pos += chunkSize
		if (chunkSize&1) != 0 && pos < len(raw) {
			pos++
		}
	}

	if !hasFmt {
		return nil, 0, fmt.Errorf("bake: WAV %q missing fmt chunk", filename)
	}
	if !hasData {
		return nil, 0, fmt.Errorf("bake: WAV %q missing data chunk", filename)
	}
	if numChannels < 1 || numChannels > 2 {
		return nil, 0, fmt.Errorf("bake: WAV %q unsupported channel count %d (expected 1 or 2)", filename, numChannels)
	}
	if sampleRate == 0 {
		return nil, 0, fmt.Errorf("bake: WAV %q sample rate must be > 0", filename)
	}
	switch audioFormat {
	case 1:
		if bitsPerSample != 8 && bitsPerSample != 16 && bitsPerSample != 24 && bitsPerSample != 32 {
			return nil, 0, fmt.Errorf("bake: WAV %q unsupported PCM bit depth %d (expected 8, 16, 24, or 32)", filename, bitsPerSample)
		}
	case 3:
		if bitsPerSample != 32 {
			return nil, 0, fmt.Errorf("bake: WAV %q unsupported IEEE float bit depth %d (expected 32)", filename, bitsPerSample)
		}
	default:
		return nil, 0, fmt.Errorf("bake: WAV %q unsupported audio format %d (expected PCM=1 or float=3)", filename, audioFormat)
	}

	bytesPerSample := int(bitsPerSample) / 8
	frameSize := bytesPerSample * int(numChannels)
	if len(dataBytes) < frameSize || len(dataBytes)%frameSize != 0 {
		return nil, 0, fmt.Errorf("bake: WAV %q data length %d is invalid for %d-byte sample frames", filename, len(dataBytes), frameSize)
	}

	inFrames := len(dataBytes) / frameSize
	mono := make([]float64, inFrames)
	for i := 0; i < inFrames; i++ {
		var sum float64
		frameOff := i * frameSize
		for ch := 0; ch < int(numChannels); ch++ {
			off := frameOff + ch*bytesPerSample
			sum += decodeWAVSample(dataBytes[off:off+bytesPerSample], audioFormat, bitsPerSample)
		}
		mono[i] = sum / float64(numChannels)
	}
	return mono, sampleRate, nil
}

func decodeAndResampleWAVTo8U11025(raw []byte, filename string) ([]byte, error) {
	mono, sampleRate, err := decodeWAVToMonoFloat(raw, filename)
	if err != nil {
		return nil, err
	}
	inFrames := len(mono)

	if sampleRate == SFXSampleRate {
		out := make([]byte, inFrames)
		for i, s := range mono {
			out[i] = floatToPCM8U(s)
		}
		return out, nil
	}

	outFrames := int(math.Round(float64(inFrames) * float64(SFXSampleRate) / float64(sampleRate)))
	if outFrames < 1 {
		outFrames = 1
	}
	out := make([]byte, outFrames)
	ratio := float64(sampleRate) / float64(SFXSampleRate)
	for i := 0; i < outFrames; i++ {
		srcPos := float64(i) * ratio
		idx0 := int(srcPos)
		if idx0 >= inFrames-1 {
			out[i] = floatToPCM8U(mono[inFrames-1])
			continue
		}
		frac := srcPos - float64(idx0)
		interp := mono[idx0]*(1.0-frac) + mono[idx0+1]*frac
		out[i] = floatToPCM8U(interp)
	}
	return out, nil
}

func decodeWAVSample(b []byte, format uint16, bits uint16) float64 {
	if format == 3 {
		v := math.Float32frombits(binary.LittleEndian.Uint32(b))
		if math.IsNaN(float64(v)) {
			return 0
		}
		return float64(v)
	}
	switch bits {
	case 8:
		return (float64(b[0]) - 128.0) / 128.0
	case 16:
		return float64(int16(binary.LittleEndian.Uint16(b))) / 32768.0
	case 24:
		v := int32(b[0]) | (int32(b[1]) << 8) | (int32(b[2]) << 16)
		if (v & 0x800000) != 0 {
			v |= -0x1000000
		}
		return float64(v) / 8388608.0
	case 32:
		return float64(int32(binary.LittleEndian.Uint32(b))) / 2147483648.0
	default:
		return 0
	}
}

func floatToPCM8U(s float64) uint8 {
	v := math.Round(s*128.0 + 128.0)
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}
