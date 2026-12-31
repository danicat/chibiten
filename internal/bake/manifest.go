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

// Package bake compiles Chibiten game art, room maps, palettes, and PSG
// audio streams into deterministic, Strict Hardware Go v1 compliant source
// files (.rodata tables) and optional Sega CD ISO sector index manifests.
package bake

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/danicat/chibiten/internal/hal/md"
)

// DefaultMaxTilesPerScene is the Mega Drive 48 KB VDP tile budget (0x0000..0xBFFF),
// including reserved blank Tile 0 (leaving slots 1..1535 for unique patterns).
const DefaultMaxTilesPerScene = int(md.MaxTiles)

// MaxOpaqueColorsPerPalette is the Mega Drive CRAM per-palette opaque color cap
// (16 entries total, index 0 always reserved for transparency).
const MaxOpaqueColorsPerPalette = int(md.ColorsPerPalette) - 1

// DefaultMCDStartLBA is the default starting ISO-9660 logical block address for
// baked Sega CD asset payloads (past the 16-sector system area and descriptors).
const DefaultMCDStartLBA uint32 = 32

// Options overrides manifest output destinations and package metadata.
type Options struct {
	PackageName string
	OutputGo    string
	MCDIndexOut string
}

// Manifest is the top-level JSON schema consumed by chibiten bake.
type Manifest struct {
	Package     string        `json:"package"`
	OutputGo    string        `json:"output_go,omitempty"`
	MCDIndexOut string        `json:"mcd_index_out,omitempty"`
	MCDStartLBA uint32        `json:"mcd_start_lba,omitempty"`
	Palettes    []PaletteSpec `json:"palettes,omitempty"`
	Scenes      []SceneSpec   `json:"scenes,omitempty"`
	Tilesets    []ImageSpec   `json:"tilesets,omitempty"`
	Sprites     []ImageSpec   `json:"sprites,omitempty"`
	Cutscenes   []ImageSpec   `json:"cutscenes,omitempty"`
	Tilemaps          []TilemapSpec          `json:"tilemaps,omitempty"`
	Audio             []AudioSpec            `json:"audio,omitempty"`
	S32XPalettes      []S32XPaletteSpec      `json:"palettes_32x,omitempty"`
	S32XPackedSheets  []S32XPackedSheetSpec  `json:"packed_sheets_32x,omitempty"`
	S32XDirectBitmaps []S32XDirectBitmapSpec `json:"direct_bitmaps_32x,omitempty"`
	S32XRLEFrames     []S32XRLEFrameSpec     `json:"rle_frames_32x,omitempty"`
	S32XPWMBanks      []S32XPWMBankSpec      `json:"pwm_banks_32x,omitempty"`
}

// PaletteSpec declares a 16-color BGR333 palette (slot 0..3, up to 15 opaque colors).
type PaletteSpec struct {
	Name     string   `json:"name"`
	Slot     *int     `json:"slot,omitempty"`
	ID       *int     `json:"id,omitempty"`
	Backdrop string   `json:"backdrop,omitempty"`
	Colors   []string `json:"colors,omitempty"`
}

// SceneSpec groups art and room maps sharing one 48 KB (1,536-tile) VRAM budget.
type SceneSpec struct {
	Name      string        `json:"name"`
	MaxTiles  int           `json:"max_tiles,omitempty"`
	Palettes  []PaletteSpec `json:"palettes,omitempty"`
	Tilesets  []ImageSpec   `json:"tilesets,omitempty"`
	Sprites   []ImageSpec   `json:"sprites,omitempty"`
	Cutscenes []ImageSpec   `json:"cutscenes,omitempty"`
	Tilemaps  []TilemapSpec `json:"tilemaps,omitempty"`
	Audio     []AudioSpec   `json:"audio,omitempty"`
}

// ImageSpec declares a PNG tileset, sprite sheet, or anime cutscene panel.
type ImageSpec struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	Kind         string `json:"kind,omitempty"`
	Scene        string `json:"scene,omitempty"`
	Palette      string `json:"palette,omitempty"`
	PaletteID    *int   `json:"palette_id,omitempty"`
	FrameW       int    `json:"frame_w,omitempty"`
	FrameH       int    `json:"frame_h,omitempty"`
	TileW        int    `json:"tile_w,omitempty"`
	TileH        int    `json:"tile_h,omitempty"`
	TargetWidth  int    `json:"target_width,omitempty"`
	TargetHeight int    `json:"target_height,omitempty"`
	ScaleMode    string `json:"scale_mode,omitempty"`
	Quantize     string `json:"quantize,omitempty"`
	AutoPalette  bool   `json:"auto_palette,omitempty"`
	ChromaKey    string `json:"chroma_key,omitempty"`
	ChromaKeyTol int    `json:"chroma_key_tolerance,omitempty"`
	Deduplicate  *bool  `json:"deduplicate,omitempty"`
	Priority     bool   `json:"priority,omitempty"`
}

// TilemapSpec declares a JSON or Tiled (.tmj) room map.
type TilemapSpec struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	Scene         string `json:"scene,omitempty"`
	Tileset       string `json:"tileset,omitempty"`
	Palette       string `json:"palette,omitempty"`
	PaletteID     *int   `json:"palette_id,omitempty"`
	PlaneAPalette string `json:"plane_a_palette,omitempty"`
	PlaneBPalette string `json:"plane_b_palette,omitempty"`
	WindowPalette string `json:"window_palette,omitempty"`
	Priority      bool   `json:"priority,omitempty"`
}

// AudioSpec declares a JSON PSG note/envelope sequence or raw VGM/VGZ SN76489 stream.
type AudioSpec struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Scene string `json:"scene,omitempty"`
	Loop  *bool  `json:"loop,omitempty"`
}

// BakeResult holds the compiled assets, generated Go source, and optional MCD index.
type BakeResult struct {
	Project         *BakedProject
	GoSource        []byte
	MCDIndexJSON    []byte
	OutputGoPath    string
	MCDIndexOutPath string
	Summary         BakeSummary
}

// BakeSummary reports deterministic tile, palette, and output counts for CLI reporting.
type BakeSummary struct {
	SceneCount       int
	ActiveTiles      int
	UniqueTiles      int
	PaletteCount     int
	TilemapCount     int
	AudioCount       int
	PaletteSummaries []string
}

// AssetKind classifies baked assets for generated metadata lookup.
type AssetKind uint8

const (
	KindInvalid AssetKind = iota
	KindPalette
	KindTileset
	KindSprite
	KindCutscene
	KindTilemap
	KindAudio
	KindS32XPalette
	KindS32XPackedSheet
	KindS32XDirectBitmap
	KindS32XRLEFrame
	KindS32XPWMBank
)

// BakedProject holds all validated, deduplicated, and compiled assets ready for emission.
type BakedProject struct {
	PackageName       string
	MCDStartLBA       uint32
	Scenes            []*BakedScene
	Palettes          []*BakedPalette
	Images            []*BakedImage
	Tilemaps          []*BakedTilemap
	Audio             []*BakedAudio
	S32XPalettes      []*BakedS32XPalette
	S32XPackedSheets  []*BakedS32XPackedSheet
	S32XDirectBitmaps []*BakedS32XDirectBitmap
	S32XRLEFrames     []*BakedS32XRLEFrame
	S32XPWMBanks      []*BakedS32XPWMBank
	Assets            []*BakedAssetRef
	MCDEntries        []MCDSectorEntry
}

// BakedAssetRef associates a deterministic AssetID (1..N) with its kind and backing entry.
type BakedAssetRef struct {
	ID        uint16
	ConstName string
	RawName   string
	Kind      AssetKind
	SceneID   uint16
	ByteSize  uint32
	TileCount uint16
}

// MCDSectorEntry matches the ProfileMCD ISO-9660 sector index JSON record layout.
type MCDSectorEntry struct {
	AssetID   uint16 `json:"AssetID"`
	Name      string `json:"Name"`
	LBA       uint32 `json:"LBA"`
	ByteSize  uint32 `json:"ByteSize"`
	TileCount uint16 `json:"TileCount"`
}

// BakedScene holds one VRAM tile pool (<= 1,536 active tiles including blank Tile 0)
// and up to 4 CRAM palettes (slots 0..3).
type BakedScene struct {
	ID         uint16
	ConstName  string
	Name       string
	MaxTiles   int
	Pool       *TilePool
	Palettes   [md.CRAMPalettes]*BakedPalette
	PalByName  map[string]*BakedPalette
	Images     []*BakedImage
	ImagesByID map[string]*BakedImage
}

// BakedPalette holds 16 quantized 9-bit BGR333 colors for one Mega Drive CRAM palette.
type BakedPalette struct {
	AssetID    uint16
	ConstName  string
	Name       string
	SceneID    uint16
	Slot       uint8
	Colors     [md.ColorsPerPalette]uint16
	ColorCount int // Number of opaque colors assigned to indices 1..15.
	Explicit   bool
	colorToIdx map[uint16]uint8
}

// TilePlacement maps one source 8x8 tile onto a deduplicated VRAM tile and orientation.
type TilePlacement struct {
	TileID uint16
	HFlip  bool
	VFlip  bool
}

// BakedImage holds sliced, quantized 4bpp tiles and optional cutscene nametable cells.
type BakedImage struct {
	AssetID      uint16
	ConstName    string
	Name         string
	Path         string
	Kind         AssetKind
	SceneID      uint16
	Palette      *BakedPalette
	WidthTiles   uint16
	HeightTiles  uint16
	FrameW       uint8
	FrameH       uint8
	FrameCount   uint16
	StartTile    uint16
	TileCount    uint16
	Priority     bool
	TileBytes    []byte          // Contiguous 32-byte 4bpp patterns for this asset's tiles.
	Placements   []TilePlacement // Row-major 8x8 tile placements into the scene VRAM pool.
	CutsceneData []byte          // Packed big-endian uint16 VDP cells for cutscene panels.
}

// BakedSpawn represents one compiled map entity/door/altar/switch spawn.
type BakedSpawn struct {
	Kind       uint8
	Flags      uint8
	X          int16
	Y          int16
	Width      uint16
	Height     uint16
	Param      uint16
	TargetName string
	TargetID   uint16
	Name       string
}

// BakedTilemap holds compiled big-endian VDP cell planes, collision grid, and spawns.
type BakedTilemap struct {
	AssetID   uint16
	ConstName string
	Name      string
	SceneID   uint16
	Width     uint16
	Height    uint16
	PlaneA    []byte
	PlaneB    []byte
	Window    []byte
	Collision []byte
	Spawns    []BakedSpawn
}

// BakedAudio holds a compiled SN76489 PSG stream table.
type BakedAudio struct {
	AssetID    uint16
	ConstName  string
	Name       string
	SceneID    uint16
	Data       []byte
	FrameCount uint32
	LoopOffset uint32
	HasLoop    bool
}

// LoadManifest reads and parses a JSON asset manifest from disk.
func LoadManifest(path string) (*Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("bake: read manifest %q: %w", path, err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("bake: parse manifest %q: %w", path, err)
	}
	return &m, nil
}

// BakeFile loads manifestPath, validates and compiles all declared assets, writes
// assets_gen.go (and optional MCD sector index JSON), and returns the BakeResult.
func BakeFile(manifestPath string, opts Options) (*BakeResult, error) {
	m, err := LoadManifest(manifestPath)
	if err != nil {
		return nil, err
	}
	baseDir := filepath.Dir(manifestPath)

	outGo, err := resolveOutputPath(baseDir, opts.OutputGo, m.OutputGo, "assets_gen.go")
	if err != nil {
		return nil, fmt.Errorf("bake: output_go: %w", err)
	}
	mcdOut, err := resolveOutputPath(baseDir, opts.MCDIndexOut, m.MCDIndexOut, "")
	if err != nil {
		return nil, fmt.Errorf("bake: mcd_index_out: %w", err)
	}

	res, err := Bake(m, baseDir, opts)
	if err != nil {
		return nil, err
	}

	if err := outGo.write(baseDir, res.GoSource); err != nil {
		return nil, fmt.Errorf("bake: write %q: %w", outGo.fullPath, err)
	}
	res.OutputGoPath = outGo.fullPath

	if mcdOut.fullPath != "" {
		if err := mcdOut.write(baseDir, res.MCDIndexJSON); err != nil {
			return nil, fmt.Errorf("bake: write MCD index %q: %w", mcdOut.fullPath, err)
		}
		res.MCDIndexOutPath = mcdOut.fullPath
	}

	return res, nil
}

type outputTarget struct {
	fullPath string
	relPath  string
	confined bool
}

func (t outputTarget) write(baseDir string, data []byte) error {
	if t.confined {
		return writeFileAtomicInRoot(baseDir, t.relPath, data)
	}
	return writeFileAtomic(t.fullPath, data)
}

func resolveOutputPath(baseDir, cliOverride, manifestVal, defaultRel string) (outputTarget, error) {
	if strings.IndexByte(cliOverride, 0) >= 0 {
		return outputTarget{}, fmt.Errorf("output path %q contains NUL byte", cliOverride)
	}
	if override := strings.TrimSpace(cliOverride); override != "" {
		if !filepath.IsAbs(override) {
			override = filepath.Join(baseDir, override)
		}
		return outputTarget{fullPath: override}, nil
	}

	if strings.IndexByte(manifestVal, 0) >= 0 {
		return outputTarget{}, fmt.Errorf("output path %q contains NUL byte", manifestVal)
	}
	rel := strings.TrimSpace(manifestVal)
	if rel == "" {
		rel = defaultRel
	}
	if rel == "" {
		return outputTarget{}, nil
	}
	if !filepath.IsLocal(rel) {
		return outputTarget{}, fmt.Errorf("output path %q escapes manifest directory %q", rel, baseDir)
	}
	cleanRel := filepath.Clean(rel)
	if cleanRel == "." {
		return outputTarget{}, fmt.Errorf("output path %q escapes manifest directory %q", rel, baseDir)
	}
	if err := checkPathInRoot(baseDir, cleanRel); err != nil {
		return outputTarget{}, fmt.Errorf("output path %q: %w", rel, err)
	}
	return outputTarget{
		fullPath: filepath.Join(baseDir, cleanRel),
		relPath:  cleanRel,
		confined: true,
	}, nil
}

// Bake compiles an in-memory Manifest relative to baseDir without writing files to disk.
func Bake(m *Manifest, baseDir string, opts Options) (*BakeResult, error) {
	if m == nil {
		return nil, fmt.Errorf("bake: manifest is nil")
	}

	pkgName := strings.TrimSpace(opts.PackageName)
	if pkgName == "" {
		pkgName = strings.TrimSpace(m.Package)
	}
	if pkgName == "" {
		pkgName = "assets"
	}
	if !isValidGoIdent(pkgName) {
		return nil, fmt.Errorf("bake: invalid Go package name %q", pkgName)
	}

	startLBA := m.MCDStartLBA
	if startLBA == 0 {
		startLBA = DefaultMCDStartLBA
	}

	proj := &BakedProject{
		PackageName: pkgName,
		MCDStartLBA: startLBA,
	}

	sceneSpecs, err := collectScenes(m)
	if err != nil {
		return nil, err
	}

	usedConsts := make(map[string]string)
	nextAssetID := uint16(1)
	allocAsset := func(prefix, rawName string, kind AssetKind, sceneID uint16) (uint16, string, error) {
		if strings.TrimSpace(rawName) == "" {
			return 0, "", fmt.Errorf("bake: asset of kind %d has empty name", kind)
		}
		constName := makeUniqueAssetIdent(prefix, rawName)
		if prev, dup := usedConsts[constName]; dup {
			return 0, "", fmt.Errorf("bake: duplicate generated constant %q (from %q and %q)", constName, prev, rawName)
		}
		usedConsts[constName] = rawName
		id := nextAssetID
		nextAssetID++
		ref := &BakedAssetRef{
			ID:        id,
			ConstName: constName,
			RawName:   rawName,
			Kind:      kind,
			SceneID:   sceneID,
		}
		proj.Assets = append(proj.Assets, ref)
		return id, constName, nil
	}

	// Build scenes, bake palettes and images, then room maps, then audio.
	usedScenes := make(map[string]string, len(sceneSpecs))
	sceneMap := make(map[string]*BakedScene, len(sceneSpecs))
	for i, ss := range sceneSpecs {
		maxTiles := ss.MaxTiles
		if maxTiles == 0 {
			maxTiles = DefaultMaxTilesPerScene
		}
		if maxTiles < 1 || maxTiles > DefaultMaxTilesPerScene {
			return nil, fmt.Errorf("bake: scene %q max_tiles=%d must be in 1..%d", ss.Name, maxTiles, DefaultMaxTilesPerScene)
		}
		sceneConst := makeUniqueAssetIdent("Scene", ss.Name)
		if prev, dup := usedScenes[sceneConst]; dup {
			return nil, fmt.Errorf("bake: duplicate scene constant %q (from %q and %q)", sceneConst, prev, ss.Name)
		}
		usedScenes[sceneConst] = ss.Name
		sc := &BakedScene{
			ID:         uint16(i + 1),
			ConstName:  sceneConst,
			Name:       ss.Name,
			MaxTiles:   maxTiles,
			Pool:       NewTilePool(ss.Name, maxTiles),
			PalByName:  make(map[string]*BakedPalette),
			ImagesByID: make(map[string]*BakedImage),
		}
		if _, dup := sceneMap[ss.Name]; dup {
			return nil, fmt.Errorf("bake: duplicate scene name %q", ss.Name)
		}
		sceneMap[ss.Name] = sc
		proj.Scenes = append(proj.Scenes, sc)

		// Register global palettes first, then scene-specific palettes.
		if err := registerScenePalettes(proj, sc, m.Palettes, allocAsset); err != nil {
			return nil, err
		}
		if err := registerScenePalettes(proj, sc, ss.Palettes, allocAsset); err != nil {
			return nil, err
		}

		// Bake tilesets, sprites, and cutscene panels for this scene.
		var imgs []ImageSpec
		for _, ts := range ss.Tilesets {
			ts.Kind = "tileset"
			imgs = append(imgs, ts)
		}
		for _, sp := range ss.Sprites {
			sp.Kind = "sprite"
			imgs = append(imgs, sp)
		}
		for _, cs := range ss.Cutscenes {
			cs.Kind = "cutscene"
			imgs = append(imgs, cs)
		}
		for _, spec := range imgs {
			img, err := bakeSceneImage(proj, sc, spec, baseDir, allocAsset)
			if err != nil {
				return nil, err
			}
			sc.Images = append(sc.Images, img)
			sc.ImagesByID[img.Name] = img
			proj.Images = append(proj.Images, img)
		}
	}

	// Bake room tilemaps per scene so tilesets are already in the scene pool.
	for i, ss := range sceneSpecs {
		sc := proj.Scenes[i]
		for _, tmSpec := range ss.Tilemaps {
			tm, err := bakeSceneTilemap(proj, sc, tmSpec, baseDir, allocAsset)
			if err != nil {
				return nil, err
			}
			proj.Tilemaps = append(proj.Tilemaps, tm)
		}
	}

	// Resolve cross-room TargetID references in entity spawns.
	roomIDs := make(map[string]uint16, len(proj.Tilemaps))
	for _, tm := range proj.Tilemaps {
		roomIDs[tm.Name] = tm.AssetID
	}
	for _, tm := range proj.Tilemaps {
		for idx := range tm.Spawns {
			t := tm.Spawns[idx].TargetName
			if t != "" {
				if tid, ok := roomIDs[t]; ok {
					tm.Spawns[idx].TargetID = tid
				}
			}
		}
	}

	// Bake audio streams (global + scene-scoped).
	var allAudio []struct {
		sceneID uint16
		spec    AudioSpec
	}
	for _, a := range m.Audio {
		sid := uint16(0)
		if a.Scene != "" {
			sc, ok := sceneMap[a.Scene]
			if !ok {
				return nil, fmt.Errorf("bake: audio %q references unknown scene %q", a.Name, a.Scene)
			}
			sid = sc.ID
		}
		allAudio = append(allAudio, struct {
			sceneID uint16
			spec    AudioSpec
		}{sceneID: sid, spec: a})
	}
	for i, ss := range sceneSpecs {
		sid := proj.Scenes[i].ID
		for _, a := range ss.Audio {
			allAudio = append(allAudio, struct {
				sceneID uint16
				spec    AudioSpec
			}{sceneID: sid, spec: a})
		}
	}
	for _, item := range allAudio {
		aud, err := bakeAudioAsset(item.spec, item.sceneID, baseDir, allocAsset)
		if err != nil {
			return nil, err
		}
		proj.Audio = append(proj.Audio, aud)
	}

	if err := bakeS32XAssets(proj, m, baseDir, allocAsset); err != nil {
		return nil, err
	}

	populateAssetSizesAndMCD(proj)

	goSrc, err := EmitGo(proj)
	if err != nil {
		return nil, err
	}
	mcdJSON, err := EmitMCDIndex(proj)
	if err != nil {
		return nil, err
	}

	summary := buildBakeSummary(proj)
	return &BakeResult{
		Project:      proj,
		GoSource:     goSrc,
		MCDIndexJSON: mcdJSON,
		Summary:      summary,
	}, nil
}

func collectScenes(m *Manifest) ([]SceneSpec, error) {
	if len(m.Scenes) == 0 {
		sc := SceneSpec{
			Name:      "default",
			Tilesets:  append([]ImageSpec(nil), m.Tilesets...),
			Sprites:   append([]ImageSpec(nil), m.Sprites...),
			Cutscenes: append([]ImageSpec(nil), m.Cutscenes...),
			Tilemaps:  append([]TilemapSpec(nil), m.Tilemaps...),
		}
		return []SceneSpec{sc}, nil
	}

	scenes := make([]SceneSpec, len(m.Scenes))
	byName := make(map[string]int, len(m.Scenes))
	for i, s := range m.Scenes {
		if strings.TrimSpace(s.Name) == "" {
			return nil, fmt.Errorf("bake: scene at index %d must have a non-empty name", i)
		}
		if _, dup := byName[s.Name]; dup {
			return nil, fmt.Errorf("bake: duplicate scene name %q", s.Name)
		}
		byName[s.Name] = i
		scenes[i] = s
	}

	routeScene := func(assetName, sceneName string) (int, error) {
		if sceneName == "" {
			if len(scenes) == 1 {
				return 0, nil
			}
			return -1, fmt.Errorf("bake: top-level asset %q must specify \"scene\" when multiple scenes exist", assetName)
		}
		idx, ok := byName[sceneName]
		if !ok {
			return -1, fmt.Errorf("bake: asset %q references unknown scene %q", assetName, sceneName)
		}
		return idx, nil
	}

	for _, img := range m.Tilesets {
		idx, err := routeScene(img.Name, img.Scene)
		if err != nil {
			return nil, err
		}
		scenes[idx].Tilesets = append(scenes[idx].Tilesets, img)
	}
	for _, img := range m.Sprites {
		idx, err := routeScene(img.Name, img.Scene)
		if err != nil {
			return nil, err
		}
		scenes[idx].Sprites = append(scenes[idx].Sprites, img)
	}
	for _, img := range m.Cutscenes {
		idx, err := routeScene(img.Name, img.Scene)
		if err != nil {
			return nil, err
		}
		scenes[idx].Cutscenes = append(scenes[idx].Cutscenes, img)
	}
	for _, tm := range m.Tilemaps {
		idx, err := routeScene(tm.Name, tm.Scene)
		if err != nil {
			return nil, err
		}
		scenes[idx].Tilemaps = append(scenes[idx].Tilemaps, tm)
	}
	return scenes, nil
}

type allocAssetFn func(prefix, rawName string, kind AssetKind, sceneID uint16) (uint16, string, error)

func registerScenePalettes(proj *BakedProject, sc *BakedScene, specs []PaletteSpec, alloc allocAssetFn) error {
	for i, ps := range specs {
		if strings.TrimSpace(ps.Name) == "" {
			return fmt.Errorf("bake: scene %q palette[%d] has empty name", sc.Name, i)
		}
		slot, err := resolvePaletteSlot(ps, i)
		if err != nil {
			return fmt.Errorf("bake: scene %q palette %q: %w", sc.Name, ps.Name, err)
		}
		pal, err := buildBakedPalette(ps, sc, slot, alloc)
		if err != nil {
			return err
		}
		sc.Palettes[slot] = pal
		sc.PalByName[ps.Name] = pal
		proj.Palettes = append(proj.Palettes, pal)
	}
	return nil
}

func resolvePaletteSlot(ps PaletteSpec, defaultIdx int) (uint8, error) {
	if ps.Slot != nil && ps.ID != nil && *ps.Slot != *ps.ID {
		return 0, fmt.Errorf("conflicting slot (%d) and id (%d)", *ps.Slot, *ps.ID)
	}
	slotVal := defaultIdx
	if ps.Slot != nil {
		slotVal = *ps.Slot
	} else if ps.ID != nil {
		slotVal = *ps.ID
	}
	if slotVal < 0 || slotVal >= md.CRAMPalettes {
		return 0, fmt.Errorf("palette slot %d out of range 0..3", slotVal)
	}
	return uint8(slotVal), nil
}

func buildBakedPalette(ps PaletteSpec, sc *BakedScene, slot uint8, alloc allocAssetFn) (*BakedPalette, error) {
	if len(ps.Colors) > MaxOpaqueColorsPerPalette {
		return nil, fmt.Errorf("bake: palette %q declares %d opaque colors (max %d; index 0 is transparent)",
			ps.Name, len(ps.Colors), MaxOpaqueColorsPerPalette)
	}

	constBase := ps.Name
	if sc.Name != "default" && !strings.HasPrefix(strings.ToLower(ps.Name), strings.ToLower(sc.Name)) {
		constBase = sc.Name + "_" + ps.Name
	}
	prefix := "AssetPal"
	if strings.HasPrefix(strings.ToLower(constBase), "pal") {
		prefix = "Asset"
	}
	id, constName, err := alloc(prefix, constBase, KindPalette, sc.ID)
	if err != nil {
		return nil, err
	}

	pal := &BakedPalette{
		AssetID:    id,
		ConstName:  constName,
		Name:       ps.Name,
		SceneID:    sc.ID,
		Slot:       slot,
		Explicit:   len(ps.Colors) > 0,
		colorToIdx: make(map[uint16]uint8, MaxOpaqueColorsPerPalette),
	}

	if strings.TrimSpace(ps.Backdrop) != "" {
		c, err := parseManifestColor(ps.Backdrop)
		if err != nil {
			return nil, fmt.Errorf("bake: palette %q backdrop: %w", ps.Name, err)
		}
		pal.Colors[0] = c
	}

	for _, cs := range ps.Colors {
		c, err := parseManifestColor(cs)
		if err != nil {
			return nil, fmt.Errorf("bake: palette %q color %q: %w", ps.Name, cs, err)
		}
		if _, exists := pal.colorToIdx[c]; exists {
			continue
		}
		if pal.ColorCount >= MaxOpaqueColorsPerPalette {
			return nil, fmt.Errorf("bake: palette %q exceeds %d unique opaque BGR333 colors", ps.Name, MaxOpaqueColorsPerPalette)
		}
		pal.ColorCount++
		idx := uint8(pal.ColorCount)
		pal.Colors[idx] = c
		pal.colorToIdx[c] = idx
	}
	return pal, nil
}

func resolveOrCreateScenePalette(proj *BakedProject, sc *BakedScene, palName string, palID *int, alloc allocAssetFn) (*BakedPalette, error) {
	if palID != nil {
		if *palID < 0 || *palID >= md.CRAMPalettes {
			return nil, fmt.Errorf("bake: scene %q palette_id %d out of range 0..3", sc.Name, *palID)
		}
		slot := uint8(*palID)
		if palName != "" {
			if p, ok := sc.PalByName[palName]; ok {
				if p.Slot != slot {
					return nil, fmt.Errorf("bake: scene %q palette %q has slot %d, not %d", sc.Name, palName, p.Slot, slot)
				}
				return p, nil
			}
			return nil, fmt.Errorf("bake: scene %q references undeclared palette %q", sc.Name, palName)
		}
		if sc.Palettes[slot] != nil {
			return sc.Palettes[slot], nil
		}
		return createAutoPalette(proj, sc, slot, alloc)
	}

	trimmed := strings.TrimSpace(palName)
	if trimmed == "" {
		if sc.Palettes[0] != nil {
			return sc.Palettes[0], nil
		}
		return createAutoPalette(proj, sc, 0, alloc)
	}
	if p, ok := sc.PalByName[trimmed]; ok {
		return p, nil
	}
	if len(trimmed) == 1 && trimmed[0] >= '0' && trimmed[0] <= '3' {
		slot := trimmed[0] - '0'
		if sc.Palettes[slot] != nil {
			return sc.Palettes[slot], nil
		}
		return createAutoPalette(proj, sc, slot, alloc)
	}
	return nil, fmt.Errorf("bake: scene %q references undeclared palette %q", sc.Name, palName)
}

func createAutoPalette(proj *BakedProject, sc *BakedScene, slot uint8, alloc allocAssetFn) (*BakedPalette, error) {
	rawName := fmt.Sprintf("%s_pal_%d", sc.Name, slot)
	if sc.Name == "default" {
		rawName = fmt.Sprintf("pal_%d", slot)
	}
	id, constName, err := alloc("Asset", rawName, KindPalette, sc.ID)
	if err != nil {
		return nil, err
	}
	pal := &BakedPalette{
		AssetID:    id,
		ConstName:  constName,
		Name:       rawName,
		SceneID:    sc.ID,
		Slot:       slot,
		colorToIdx: make(map[uint16]uint8, MaxOpaqueColorsPerPalette),
	}
	sc.Palettes[slot] = pal
	sc.PalByName[rawName] = pal
	proj.Palettes = append(proj.Palettes, pal)
	return pal, nil
}

func populateAssetSizesAndMCD(proj *BakedProject) {
	byID := make(map[uint16]*BakedAssetRef, len(proj.Assets))
	for _, ref := range proj.Assets {
		byID[ref.ID] = ref
	}
	for _, p := range proj.Palettes {
		if ref := byID[p.AssetID]; ref != nil {
			ref.ByteSize = uint32(md.ColorsPerPalette * 2)
		}
	}
	for _, img := range proj.Images {
		if ref := byID[img.AssetID]; ref != nil {
			ref.ByteSize = uint32(len(img.TileBytes) + len(img.CutsceneData))
			ref.TileCount = img.TileCount
		}
	}
	for _, tm := range proj.Tilemaps {
		if ref := byID[tm.AssetID]; ref != nil {
			ref.ByteSize = uint32(len(tm.PlaneA) + len(tm.PlaneB) + len(tm.Window) + len(tm.Collision))
		}
	}
	for _, aud := range proj.Audio {
		if ref := byID[aud.AssetID]; ref != nil {
			ref.ByteSize = uint32(len(aud.Data))
		}
	}
	for _, p := range proj.S32XPalettes {
		if ref := byID[p.AssetID]; ref != nil {
			ref.ByteSize = 512
		}
	}
	for _, sh := range proj.S32XPackedSheets {
		if ref := byID[sh.AssetID]; ref != nil {
			ref.ByteSize = uint32(len(sh.Data))
		}
	}
	for _, bmp := range proj.S32XDirectBitmaps {
		if ref := byID[bmp.AssetID]; ref != nil {
			ref.ByteSize = uint32(len(bmp.Data))
		}
	}
	for _, fr := range proj.S32XRLEFrames {
		if ref := byID[fr.AssetID]; ref != nil {
			ref.ByteSize = uint32(len(fr.Data) + len(fr.LineOffsets)*2)
		}
	}
	for _, bank := range proj.S32XPWMBanks {
		if ref := byID[bank.AssetID]; ref != nil {
			ref.ByteSize = uint32(len(bank.Data))
		}
	}

	const cdSectorBytes = uint32(2048)
	curLBA := proj.MCDStartLBA
	for _, ref := range proj.Assets {
		proj.MCDEntries = append(proj.MCDEntries, MCDSectorEntry{
			AssetID:   ref.ID,
			Name:      ref.RawName,
			LBA:       curLBA,
			ByteSize:  ref.ByteSize,
			TileCount: ref.TileCount,
		})
		if ref.ByteSize > 0 {
			sectors := (ref.ByteSize + cdSectorBytes - 1) / cdSectorBytes
			curLBA += sectors
		}
	}
}

func buildBakeSummary(proj *BakedProject) BakeSummary {
	s := BakeSummary{
		SceneCount:   len(proj.Scenes),
		PaletteCount: len(proj.Palettes),
		TilemapCount: len(proj.Tilemaps),
		AudioCount:   len(proj.Audio),
	}
	for _, sc := range proj.Scenes {
		s.UniqueTiles += sc.Pool.PatternCount()
		s.ActiveTiles += sc.Pool.ActiveCount()
	}
	for _, p := range proj.Palettes {
		s.PaletteSummaries = append(s.PaletteSummaries,
			fmt.Sprintf("%s(slot=%d colors=%d)", p.Name, p.Slot, p.ColorCount))
	}
	return s
}

func makeUniqueAssetIdent(prefix, raw string) string {
	camel := toExportCamel(raw)
	if camel == "" {
		camel = "Unnamed"
	}
	if strings.HasPrefix(strings.ToLower(camel), strings.ToLower(prefix)) {
		return prefix + camel[len(prefix):]
	}
	return prefix + camel
}

func toExportCamel(raw string) string {
	var parts []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			parts = append(parts, cur.String())
			cur.Reset()
		}
	}
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	var out strings.Builder
	for _, p := range parts {
		runes := []rune(p)
		if len(runes) == 0 {
			continue
		}
		runes[0] = unicode.ToUpper(runes[0])
		out.WriteString(string(runes))
	}
	res := out.String()
	if res != "" && unicode.IsDigit(rune(res[0])) {
		res = "N" + res
	}
	return res
}

func isValidGoIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' {
				return false
			}
		} else if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}

func checkPathInRoot(baseDir, relPath string) error {
	root, err := os.OpenRoot(baseDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	if _, err := root.Stat(relPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func writeFileAtomicInRoot(baseDir, relPath string, data []byte) error {
	root, err := os.OpenRoot(baseDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	if _, err := root.Stat(relPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(relPath)
	if dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	tmp, tmpRel, err := createTempInRoot(root, dir)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = root.Remove(tmpRel)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := root.Rename(tmpRel, relPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func createTempInRoot(root *os.Root, dir string) (*os.File, string, error) {
	var buf [8]byte
	for range 16 {
		if _, err := rand.Read(buf[:]); err != nil {
			return nil, "", err
		}
		name := ".chibiten-bake-" + hex.EncodeToString(buf[:]) + ".tmp"
		tmpRel := name
		if dir != "" && dir != "." {
			tmpRel = filepath.Join(dir, name)
		}
		f, err := root.OpenFile(tmpRel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			return f, tmpRel, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, "", err
		}
	}
	return nil, "", fmt.Errorf("failed to create unique temp file in %q", dir)
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".chibiten-bake-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
