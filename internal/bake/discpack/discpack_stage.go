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

package discpack

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/tilemap"
)

// Extended spawn kinds for Mega CD action-platformer stages (0..6 match SpawnKind*).
const (
	SpawnKindBoss       uint8 = 7
	SpawnKindCameraLock uint8 = 8
)

// StageAuthoringSpec is the JSON authoring schema for a Mega CD stage (schema: "chibiten.stage.v1").
type StageAuthoringSpec struct {
	Schema        string             `json:"schema"`
	ID            string             `json:"id,omitempty"`
	PackName      string             `json:"pack_name"`
	Map           string             `json:"map"`
	Palettes      string             `json:"palettes,omitempty"`
	PaletteSpecs  []discPaletteSpec  `json:"palette_specs,omitempty"`
	Tileset       string             `json:"tileset,omitempty"`
	FGPaletteSlot *int               `json:"fg_palette_slot,omitempty"`
	BGPaletteSlot *int               `json:"bg_palette_slot,omitempty"`
	FGPriority    bool               `json:"fg_priority,omitempty"`
	Quantize      string             `json:"quantize,omitempty"`
	AutoPalette   bool               `json:"auto_palette,omitempty"`
	ChromaKey     string             `json:"chroma_key,omitempty"`
	ChromaKeyTol  int                `json:"chroma_key_tolerance,omitempty"`
	MaxTiles      int                `json:"max_tiles,omitempty"`
	Backdrop      *StageBackdropSpec `json:"backdrop,omitempty"`
	Audio         *StageAudioSpec    `json:"audio,omitempty"`
}

// StageBackdropSpec configures an optional parallax backdrop PNG and cell-row scroll bands.
type StageBackdropSpec struct {
	Image       string                  `json:"image,omitempty"`
	PaletteSlot *int                    `json:"palette_slot,omitempty"`
	Priority    bool                    `json:"priority,omitempty"`
	Bands       []StageParallaxBandSpec `json:"bands,omitempty"`
}

// StageParallaxBandSpec defines one cell-row horizontal scroll band (rows 0..27).
type StageParallaxBandSpec struct {
	RowStart  int `json:"row_start"`
	RowEnd    int `json:"row_end"`
	RatioNum  int `json:"ratio_num"`
	RatioDen  int `json:"ratio_den"`
	AutoSpeed int `json:"auto_speed,omitempty"`
}

// StageAudioSpec configures Red Book CD-DA tracks for a stage.
type StageAudioSpec struct {
	StageTrack int    `json:"stage_track,omitempty"`
	BossTrack  int    `json:"boss_track,omitempty"`
	StageWAV   string `json:"stage_wav,omitempty"`
	BossWAV    string `json:"boss_wav,omitempty"`
}

func bakeStageDiscPack(
	specPath string,
	claimOutput func(filename, source string) (string, error),
	cdda *cddaRegistry,
	vblankBudget int,
) (BakedStagePack, error) {
	raw, err := os.ReadFile(specPath)
	if err != nil {
		return BakedStagePack{}, fmt.Errorf("bake discpack: read stage %q: %w", specPath, err)
	}
	var spec StageAuthoringSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return BakedStagePack{}, fmt.Errorf("bake discpack: parse stage %q: %w", specPath, err)
	}
	if spec.Schema != SchemaStageV1 {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q has schema %q, want %q", specPath, spec.Schema, SchemaStageV1)
	}
	if strings.TrimSpace(spec.PackName) == "" {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q missing required pack_name (ISO-9660 8.3 uppercase, e.g. STG01.CPK)", specPath)
	}
	outPath, err := claimOutput(spec.PackName, specPath)
	if err != nil {
		return BakedStagePack{}, err
	}

	dir := filepath.Dir(specPath)
	mapRel := spec.Map
	if strings.TrimSpace(mapRel) == "" {
		mapRel = "map.tmj"
	}
	mapPath := resolveRelPath(dir, mapRel)

	// 1. Load and validate 4x16 RGB333 CRAM palettes.
	palSlots, err := loadOrBuildPaletteSlots(dir, spec.Palettes, spec.PaletteSpecs, specPath)
	if err != nil {
		return BakedStagePack{}, err
	}

	fgPalSlot := uint8(1)
	if spec.FGPaletteSlot != nil {
		if *spec.FGPaletteSlot < 0 || *spec.FGPaletteSlot >= md.CRAMPalettes {
			return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q fg_palette_slot %d out of range 0..3", specPath, *spec.FGPaletteSlot)
		}
		fgPalSlot = uint8(*spec.FGPaletteSlot)
	}
	bgPalSlot := uint8(0)
	if spec.BGPaletteSlot != nil {
		if *spec.BGPaletteSlot < 0 || *spec.BGPaletteSlot >= md.CRAMPalettes {
			return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q bg_palette_slot %d out of range 0..3", specPath, *spec.BGPaletteSlot)
		}
		bgPalSlot = uint8(*spec.BGPaletteSlot)
	}

	maxTiles := spec.MaxTiles
	if maxTiles <= 0 {
		maxTiles = bake.DefaultMaxTilesPerScene
	}
	if maxTiles > bake.DefaultMaxTilesPerScene {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q max_tiles %d exceeds Mega Drive VRAM cap %d", specPath, maxTiles, bake.DefaultMaxTilesPerScene)
	}

	// 2. Parse Tiled 1.10 map.tmj.
	tmjRaw, err := os.ReadFile(mapPath)
	if err != nil {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q read map %q: %w", specPath, mapPath, err)
	}
	var tmj bake.TMJMap
	if err := json.Unmarshal(tmjRaw, &tmj); err != nil {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q parse Tiled map %q: %w", specPath, mapPath, err)
	}
	if tmj.Infinite {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q map %q uses infinite mode, which is not supported", specPath, mapPath)
	}
	if tmj.Orientation != "" && tmj.Orientation != "orthogonal" {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q map %q orientation %q must be orthogonal", specPath, mapPath, tmj.Orientation)
	}
	if tmj.Width <= 0 || tmj.Height <= 0 {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q map %q has invalid dimensions %dx%d", specPath, mapPath, tmj.Width, tmj.Height)
	}
	tw, th := tmj.TileWidth, tmj.TileHeight
	if tw == 0 {
		tw = 16
	}
	if th == 0 {
		th = 16
	}
	if tw != 16 || th != 16 {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q map %q tile size %dx%d must be 16x16 metatiles", specPath, mapPath, tw, th)
	}
	if len(tmj.Tilesets) == 0 {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q map %q declares no tilesets", specPath, mapPath)
	}

	// Resolve primary tileset (including external .tsj source) and per-tile collision properties.
	ts := tmj.Tilesets[0]
	mapDir := filepath.Dir(mapPath)
	tsDir := mapDir
	if ts.Source != "" {
		extPath := resolveRelPath(mapDir, ts.Source)
		tsRaw, err := os.ReadFile(extPath)
		if err != nil {
			return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q read tileset %q: %w", specPath, ts.Source, err)
		}
		var loaded bake.TMJTileset
		if err := json.Unmarshal(tsRaw, &loaded); err != nil {
			return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q parse tileset %q: %w", specPath, ts.Source, err)
		}
		loaded.FirstGID = ts.FirstGID
		tsDir = filepath.Dir(extPath)
		ts = loaded
	}
	if ts.FirstGID == 0 {
		ts.FirstGID = 1
	}

	tilesetPNG := spec.Tileset
	if strings.TrimSpace(tilesetPNG) != "" {
		tilesetPNG = resolveRelPath(dir, tilesetPNG)
	} else if strings.TrimSpace(ts.Image) != "" {
		tilesetPNG = resolveRelPath(tsDir, ts.Image)
	} else {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q has no tileset PNG (set tileset in stage.json or tilesets[0].image in map.tmj)", specPath)
	}

	// 3. Encode tileset PNG; deduplicate 8x8 tiles lazily when referenced by map metatiles.
	pool := bake.NewTilePool(spec.PackName, maxTiles)
	fgRawTiles, fgTilesX, fgTilesY, err := bake.EncodePNGToTiles(
		tilesetPNG, palSlots[fgPalSlot], spec.Quantize, spec.AutoPalette, spec.ChromaKey, spec.ChromaKeyTol,
	)
	if err != nil {
		return BakedStagePack{}, err
	}
	if fgTilesX%2 != 0 || fgTilesY%2 != 0 {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q tileset PNG %q dimensions %dx%d px must be multiples of 16x16 metatiles",
			specPath, tilesetPNG, fgTilesX*8, fgTilesY*8)
	}
	metaCols := fgTilesX / 2
	metaRows := fgTilesY / 2
	baseMetaCount := metaCols * metaRows
	if baseMetaCount == 0 {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q tileset PNG %q contains 0 metatiles", specPath, tilesetPNG)
	}

	// Parse per-tile 4-bit collision attributes from Tiled 1.10 tileset tile properties.
	tileCollision := make(map[int]uint8, len(ts.Tiles))
	for _, tileDef := range ts.Tiles {
		col, hasCol, cerr := parseTMJTileCollision(tileDef)
		if cerr != nil {
			return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q tileset tile %d: %w", specPath, tileDef.ID, cerr)
		}
		if hasCol {
			tileCollision[tileDef.ID] = col
		}
	}

	// Build base 16x16 metatile quads. Index 0 is reserved for empty air metatile [0,0,0,0].
	type metaDef struct {
		quad [4]uint16
		coll uint8
	}
	metaDefs := make([]metaDef, 1, baseMetaCount+1) // metaDefs[0] = air
	metaCache := make(map[metaDef]uint16)
	metaCache[metaDef{}] = 0

	// Lazily deduplicate tileset 8x8 tiles on first metatile reference so unused atlas tiles cost 0 VRAM/CPAK bytes.
	fgPlacements := make([]bake.TilePlacement, len(fgRawTiles))
	fgPlaced := make([]bool, len(fgRawTiles))
	placeFGTile := func(subIdx int) (bake.TilePlacement, error) {
		if fgPlaced[subIdx] {
			return fgPlacements[subIdx], nil
		}
		tx := subIdx % fgTilesX
		ty := subIdx / fgTilesX
		pl, _, derr := pool.AddDeduplicated(fgRawTiles[subIdx], tilesetPNG, tx, ty)
		if derr != nil {
			return bake.TilePlacement{}, derr
		}
		fgPlacements[subIdx] = pl
		fgPlaced[subIdx] = true
		return pl, nil
	}

	buildMetatileDef := func(localID int, hFlip, vFlip bool) (metaDef, error) {
		if localID < 0 || localID >= baseMetaCount {
			return metaDef{}, fmt.Errorf("metatile local ID %d out of range 0..%d", localID, baseMetaCount-1)
		}
		mx := localID % metaCols
		my := localID / metaCols
		var quad [4]uint16
		for sy := 0; sy < 2; sy++ {
			srcSY := sy
			if vFlip {
				srcSY = 1 - sy
			}
			for sx := 0; sx < 2; sx++ {
				srcSX := sx
				if hFlip {
					srcSX = 1 - sx
				}
				subIdx := (my*2+srcSY)*fgTilesX + (mx*2 + srcSX)
				pl, perr := placeFGTile(subIdx)
				if perr != nil {
					return metaDef{}, perr
				}
				cell := md.PackCell(pl.TileID, fgPalSlot, hFlip != pl.HFlip, vFlip != pl.VFlip, spec.FGPriority)
				quad[sy*2+sx] = cell
			}
		}
		return metaDef{
			quad: quad,
			coll: tileCollision[localID] & 0x0F,
		}, nil
	}

	// 4. Walk Tiled layers: extract metatiles layer, optional backdrop tilelayer, and spawns objectgroup.
	var (
		metaLayer   *bake.TMJLayer
		bgLayer     *bake.TMJLayer
		stageSpawns []disc.StageSpawn
	)
	var walkLayers func([]bake.TMJLayer) error
	walkLayers = func(layers []bake.TMJLayer) error {
		for i := range layers {
			layer := layers[i]
			switch layer.Type {
			case "group":
				if err := walkLayers(layer.Layers); err != nil {
					return err
				}
			case "objectgroup":
				for _, obj := range layer.Objects {
					sp, serr := tmjObjectToStageSpawn(obj)
					if serr != nil {
						return fmt.Errorf("bake discpack: stage %q object %q: %w", specPath, obj.Name, serr)
					}
					stageSpawns = append(stageSpawns, sp)
				}
			case "tilelayer":
				if layer.Encoding == "base64" || layer.Compression != "" {
					return fmt.Errorf("bake discpack: stage %q layer %q uses encoding=%q compression=%q (uncompressed JSON array data is required)",
						specPath, layer.Name, layer.Encoding, layer.Compression)
				}
				norm := strings.ToLower(strings.TrimSpace(layer.Name))
				switch norm {
				case "metatiles", "plane_a", "planea", "fg", "foreground":
					lcopy := layer
					metaLayer = &lcopy
				case "backdrop", "parallax", "plane_b", "planeb", "bg", "background":
					lcopy := layer
					bgLayer = &lcopy
				default:
					if metaLayer == nil {
						lcopy := layer
						metaLayer = &lcopy
					}
				}
			}
		}
		return nil
	}
	if err := walkLayers(tmj.Layers); err != nil {
		return BakedStagePack{}, err
	}
	if metaLayer == nil {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q map %q has no metatiles tilelayer", specPath, mapPath)
	}

	lw, lh := metaLayer.Width, metaLayer.Height
	if lw == 0 {
		lw = tmj.Width
	}
	if lh == 0 {
		lh = tmj.Height
	}
	if len(metaLayer.Data) != lw*lh {
		return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q layer %q has %d cells, want %d (%dx%d)",
			specPath, metaLayer.Name, len(metaLayer.Data), lw*lh, lw, lh)
	}

	mapIDs := make([]uint16, lw*lh)
	for y := 0; y < lh; y++ {
		for x := 0; x < lw; x++ {
			gid := metaLayer.Data[y*lw+x]
			rawGID := gid & bake.TiledGIDMask
			if rawGID == 0 {
				mapIDs[y*lw+x] = 0
				continue
			}
			if (gid & bake.TiledFlipD) != 0 {
				return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q layer %q at (%d,%d) uses unsupported diagonal flip",
					specPath, metaLayer.Name, x, y)
			}
			if rawGID < ts.FirstGID {
				return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q layer %q at (%d,%d) references GID %d < firstgid %d",
					specPath, metaLayer.Name, x, y, rawGID, ts.FirstGID)
			}
			localID := int(rawGID - ts.FirstGID)
			mdDef, berr := buildMetatileDef(localID, (gid&bake.TiledFlipH) != 0, (gid&bake.TiledFlipV) != 0)
			if berr != nil {
				return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q layer %q at (%d,%d): %w",
					specPath, metaLayer.Name, x, y, berr)
			}
			id, exists := metaCache[mdDef]
			if !exists {
				if len(metaDefs) >= 0xFFFF {
					return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q exceeds 65535 unique metatiles", specPath)
				}
				id = uint16(len(metaDefs))
				metaDefs = append(metaDefs, mdDef)
				metaCache[mdDef] = id
			}
			mapIDs[y*lw+x] = id
		}
	}

	// 5. Optional parallax backdrop (from stage.json backdrop.image PNG OR map.tmj backdrop layer).
	var (
		backdropW       int
		backdropH       int
		backdropMapBuf  []byte
		backdropPalSlot = bgPalSlot
		backdropPrio    bool
		parallaxBands   []disc.StageParallaxBand
	)
	if spec.Backdrop != nil {
		if spec.Backdrop.PaletteSlot != nil {
			if *spec.Backdrop.PaletteSlot < 0 || *spec.Backdrop.PaletteSlot >= md.CRAMPalettes {
				return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q backdrop.palette_slot %d out of range 0..3", specPath, *spec.Backdrop.PaletteSlot)
			}
			backdropPalSlot = uint8(*spec.Backdrop.PaletteSlot)
		}
		backdropPrio = spec.Backdrop.Priority
		if strings.TrimSpace(spec.Backdrop.Image) != "" {
			bdPath := resolveRelPath(dir, spec.Backdrop.Image)
			bdRawTiles, bdTX, bdTY, berr := bake.EncodePNGToTiles(
				bdPath, palSlots[backdropPalSlot], spec.Quantize, spec.AutoPalette, spec.ChromaKey, spec.ChromaKeyTol,
			)
			if berr != nil {
				return BakedStagePack{}, berr
			}
			backdropW = bdTX
			backdropH = bdTY
			backdropMapBuf = make([]byte, bdTX*bdTY*2)
			for ty := 0; ty < bdTY; ty++ {
				for tx := 0; tx < bdTX; tx++ {
					idx := ty*bdTX + tx
					pl, _, derr := pool.AddDeduplicated(bdRawTiles[idx], bdPath, tx, ty)
					if derr != nil {
						return BakedStagePack{}, derr
					}
					cell := md.PackCell(pl.TileID, backdropPalSlot, pl.HFlip, pl.VFlip, backdropPrio)
					binary.BigEndian.PutUint16(backdropMapBuf[idx*2:idx*2+2], cell)
				}
			}
		}
		for i, b := range spec.Backdrop.Bands {
			if b.RowStart < 0 || b.RowEnd < b.RowStart || b.RowEnd >= md.ScreenCellRows {
				return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q parallax band[%d] rows [%d..%d] out of range 0..%d",
					specPath, i, b.RowStart, b.RowEnd, md.ScreenCellRows-1)
			}
			den := b.RatioDen
			if den <= 0 || den > math.MaxInt16 {
				return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q parallax band[%d] ratio_den %d must be in 1..%d",
					specPath, i, den, math.MaxInt16)
			}
			ratioNum, err := checkInt16(fmt.Sprintf("stage %q parallax band[%d] ratio_num", specPath, i), b.RatioNum)
			if err != nil {
				return BakedStagePack{}, err
			}
			autoSpeed, err := checkInt16(fmt.Sprintf("stage %q parallax band[%d] auto_speed", specPath, i), b.AutoSpeed)
			if err != nil {
				return BakedStagePack{}, err
			}
			parallaxBands = append(parallaxBands, disc.StageParallaxBand{
				RowStart:  uint8(b.RowStart),
				RowEnd:    uint8(b.RowEnd),
				RatioNum:  ratioNum,
				RatioDen:  int16(den),
				AutoSpeed: autoSpeed,
			})
		}
	}
	if len(backdropMapBuf) == 0 && bgLayer != nil {
		blw, blh := bgLayer.Width, bgLayer.Height
		if blw == 0 {
			blw = tmj.Width
		}
		if blh == 0 {
			blh = tmj.Height
		}
		if len(bgLayer.Data) != blw*blh {
			return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q backdrop layer %q has %d cells, want %d",
				specPath, bgLayer.Name, len(bgLayer.Data), blw*blh)
		}
		backdropW = blw * 2
		backdropH = blh * 2
		backdropMapBuf = make([]byte, backdropW*backdropH*2)
		for y := 0; y < blh; y++ {
			for x := 0; x < blw; x++ {
				gid := bgLayer.Data[y*blw+x]
				rawGID := gid & bake.TiledGIDMask
				if rawGID == 0 {
					continue
				}
				if (gid & bake.TiledFlipD) != 0 {
					return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q backdrop layer %q at (%d,%d) uses unsupported diagonal flip",
						specPath, bgLayer.Name, x, y)
				}
				if rawGID < ts.FirstGID {
					return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q backdrop layer %q at (%d,%d) references GID %d < firstgid %d",
						specPath, bgLayer.Name, x, y, rawGID, ts.FirstGID)
				}
				localID := int(rawGID - ts.FirstGID)
				mdDef, berr := buildMetatileDef(localID, (gid&bake.TiledFlipH) != 0, (gid&bake.TiledFlipV) != 0)
				if berr != nil {
					return BakedStagePack{}, fmt.Errorf("bake discpack: stage %q backdrop layer %q at (%d,%d): %w",
						specPath, bgLayer.Name, x, y, berr)
				}
				for sy := 0; sy < 2; sy++ {
					for sx := 0; sx < 2; sx++ {
						cell := (mdDef.quad[sy*2+sx] &^ ((3 << 13) | (1 << 15))) | (uint16(backdropPalSlot&3) << 13)
						if backdropPrio {
							cell |= 1 << 15
						}
						off := ((y*2+sy)*backdropW + (x*2 + sx)) * 2
						binary.BigEndian.PutUint16(backdropMapBuf[off:off+2], cell)
					}
				}
			}
		}
	}

	stageID := strings.TrimSpace(spec.ID)
	if stageID == "" {
		stageID = strings.TrimSuffix(spec.PackName, filepath.Ext(spec.PackName))
	}

	// 6. Validate optional Red Book WAV audio tracks referenced by the stage.
	var stageTrack, bossTrack uint8
	if spec.Audio != nil {
		if err := validateAudioTrackField(fmt.Sprintf("stage %q audio.stage_track", specPath), spec.Audio.StageTrack); err != nil {
			return BakedStagePack{}, err
		}
		if err := validateAudioTrackField(fmt.Sprintf("stage %q audio.boss_track", specPath), spec.Audio.BossTrack); err != nil {
			return BakedStagePack{}, err
		}
		stageTrack = uint8(spec.Audio.StageTrack)
		bossTrack = uint8(spec.Audio.BossTrack)
		if strings.TrimSpace(spec.Audio.StageWAV) != "" {
			assigned, rerr := cdda.register(spec.Audio.StageTrack, stageID+"_bgm", resolveRelPath(dir, spec.Audio.StageWAV), true)
			if rerr != nil {
				return BakedStagePack{}, rerr
			}
			stageTrack = uint8(assigned)
		}
		if strings.TrimSpace(spec.Audio.BossWAV) != "" {
			assigned, rerr := cdda.register(spec.Audio.BossTrack, stageID+"_boss", resolveRelPath(dir, spec.Audio.BossWAV), true)
			if rerr != nil {
				return BakedStagePack{}, rerr
			}
			bossTrack = uint8(assigned)
		}
	}

	// Sanity check active scroll-strip VBlank DMA budget: worst-case 2 vertical columns
	// (2 * 32 * 2 = 128 B) + 2 horizontal rows (2 * 64 * 2 = 256 B) = 384 B nametable strips.
	const worstScrollStripBytes = 2*32*2 + 2*64*2
	if err := CheckVBlankDMABudget(fmt.Sprintf("stage %q scroll strip", spec.PackName), worstScrollStripBytes, vblankBudget); err != nil {
		return BakedStagePack{}, err
	}

	// 7. Encode CPAK entries (all big-endian).
	var flags uint8
	if len(backdropMapBuf) > 0 {
		flags |= disc.StageFlagHasBackdrop
	}
	if backdropPrio {
		flags |= disc.StageFlagBackdropPriority
	}
	map16 := len(metaDefs) > 256
	if map16 {
		flags |= disc.StageFlagMap16Bit
	}

	lw16, err := checkUint16("stage width_blocks", lw)
	if err != nil {
		return BakedStagePack{}, err
	}
	lh16, err := checkUint16("stage height_blocks", lh)
	if err != nil {
		return BakedStagePack{}, err
	}
	metaCnt16, err := checkUint16("stage metatile_count", len(metaDefs))
	if err != nil {
		return BakedStagePack{}, err
	}
	tileCnt16, err := checkUint16("stage tile_count", pool.PatternCount())
	if err != nil {
		return BakedStagePack{}, err
	}
	spawnCnt16, err := checkUint16("stage spawn_count", len(stageSpawns))
	if err != nil {
		return BakedStagePack{}, err
	}
	bdW16, err := checkUint16("stage backdrop_w", backdropW)
	if err != nil {
		return BakedStagePack{}, err
	}
	bdH16, err := checkUint16("stage backdrop_h", backdropH)
	if err != nil {
		return BakedStagePack{}, err
	}
	prlxCnt16, err := checkUint16("stage parallax_band_count", len(parallaxBands))
	if err != nil {
		return BakedStagePack{}, err
	}

	hdrBuf := make([]byte, disc.StageHeaderSize)
	copy(hdrBuf[0:4], disc.StagePackMagic)
	binary.BigEndian.PutUint16(hdrBuf[4:6], disc.StagePackVersion)
	binary.BigEndian.PutUint16(hdrBuf[6:8], lw16)
	binary.BigEndian.PutUint16(hdrBuf[8:10], lh16)
	binary.BigEndian.PutUint16(hdrBuf[10:12], metaCnt16)
	binary.BigEndian.PutUint16(hdrBuf[12:14], tileCnt16)
	binary.BigEndian.PutUint16(hdrBuf[14:16], spawnCnt16)
	binary.BigEndian.PutUint16(hdrBuf[16:18], bdW16)
	binary.BigEndian.PutUint16(hdrBuf[18:20], bdH16)
	binary.BigEndian.PutUint16(hdrBuf[20:22], prlxCnt16)
	hdrBuf[22] = stageTrack
	hdrBuf[23] = bossTrack
	hdrBuf[24] = fgPalSlot
	hdrBuf[25] = bgPalSlot
	hdrBuf[26] = backdropPalSlot
	hdrBuf[27] = flags

	metaBuf := make([]byte, len(metaDefs)*disc.StageMetatileBytes)
	collBuf := make([]byte, (len(metaDefs)+1)/2)
	for i, m := range metaDefs {
		off := i * disc.StageMetatileBytes
		binary.BigEndian.PutUint16(metaBuf[off:off+2], m.quad[0])
		binary.BigEndian.PutUint16(metaBuf[off+2:off+4], m.quad[1])
		binary.BigEndian.PutUint16(metaBuf[off+4:off+6], m.quad[2])
		binary.BigEndian.PutUint16(metaBuf[off+6:off+8], m.quad[3])
		if (i & 1) == 0 {
			collBuf[i>>1] |= (m.coll & 0x0F) << 4
		} else {
			collBuf[i>>1] |= m.coll & 0x0F
		}
	}

	var mapBuf []byte
	if map16 {
		mapBuf = make([]byte, len(mapIDs)*2)
		for i, id := range mapIDs {
			binary.BigEndian.PutUint16(mapBuf[i*2:i*2+2], id)
		}
	} else {
		mapBuf = make([]byte, len(mapIDs))
		for i, id := range mapIDs {
			mapBuf[i] = byte(id)
		}
	}

	spawnsBuf := make([]byte, len(stageSpawns)*disc.StageSpawnRecordSize)
	for i, sp := range stageSpawns {
		off := i * disc.StageSpawnRecordSize
		spawnsBuf[off] = sp.Kind
		spawnsBuf[off+1] = sp.Flags
		binary.BigEndian.PutUint16(spawnsBuf[off+2:off+4], uint16(sp.X))
		binary.BigEndian.PutUint16(spawnsBuf[off+4:off+6], uint16(sp.Y))
		binary.BigEndian.PutUint16(spawnsBuf[off+6:off+8], sp.Width)
		binary.BigEndian.PutUint16(spawnsBuf[off+8:off+10], sp.Height)
		binary.BigEndian.PutUint16(spawnsBuf[off+10:off+12], sp.Param)
		binary.BigEndian.PutUint16(spawnsBuf[off+12:off+14], uint16(sp.PatrolMinX))
		binary.BigEndian.PutUint16(spawnsBuf[off+14:off+16], uint16(sp.PatrolMaxX))
	}

	entries := []disc.PackInput{
		{Name: disc.StageEntryHeader, Data: hdrBuf},
		{Name: disc.StageEntryPalettes, Data: encodeFourPalettesBE(palSlots)},
		{Name: disc.StageEntryTiles, Data: pool.PackedBytes()},
		{Name: disc.StageEntryMetatiles, Data: metaBuf},
		{Name: disc.StageEntryCollision, Data: collBuf},
		{Name: disc.StageEntryMap, Data: mapBuf},
		{Name: disc.StageEntrySpawns, Data: spawnsBuf},
	}
	if len(backdropMapBuf) > 0 {
		entries = append(entries, disc.PackInput{Name: disc.StageEntryBackdropMap, Data: backdropMapBuf})
	}
	if len(parallaxBands) > 0 {
		prlxBuf := make([]byte, len(parallaxBands)*disc.StageParallaxBandSize)
		for i, b := range parallaxBands {
			off := i * disc.StageParallaxBandSize
			prlxBuf[off] = b.RowStart
			prlxBuf[off+1] = b.RowEnd
			binary.BigEndian.PutUint16(prlxBuf[off+2:off+4], uint16(b.RatioNum))
			binary.BigEndian.PutUint16(prlxBuf[off+4:off+6], uint16(b.RatioDen))
			binary.BigEndian.PutUint16(prlxBuf[off+6:off+8], uint16(b.AutoSpeed))
		}
		entries = append(entries, disc.PackInput{Name: disc.StageEntryParallax, Data: prlxBuf})
	}

	packBytes, err := disc.BuildPack(entries)
	if err != nil {
		return BakedStagePack{}, fmt.Errorf("bake discpack: build stage CPAK %q: %w", spec.PackName, err)
	}
	if err := os.WriteFile(outPath, packBytes, 0o644); err != nil {
		return BakedStagePack{}, fmt.Errorf("bake discpack: write %q: %w", outPath, err)
	}

	return BakedStagePack{
		ID:            stageID,
		PackName:      spec.PackName,
		OutputPath:    outPath,
		Bytes:         len(packBytes),
		TileCount:     pool.PatternCount(),
		MetatileCount: len(metaDefs),
		SpawnCount:    len(stageSpawns),
		BackdropW:     backdropW,
		BackdropH:     backdropH,
	}, nil
}

func parseTMJTileCollision(tile bake.TMJTile) (uint8, bool, error) {
	for _, prop := range tile.Properties {
		if !strings.EqualFold(prop.Name, "collision") && !strings.EqualFold(prop.Name, "attr") {
			continue
		}
		var n int
		if err := json.Unmarshal(prop.Value, &n); err == nil {
			if n < 0 || n > 15 {
				return 0, false, fmt.Errorf("collision code %d out of 4-bit range 0..15", n)
			}
			return uint8(n), true, nil
		}
		var s string
		if err := json.Unmarshal(prop.Value, &s); err == nil {
			code, err := parseCollisionName(s)
			if err != nil {
				return 0, false, err
			}
			return code, true, nil
		}
		var b bool
		if err := json.Unmarshal(prop.Value, &b); err == nil {
			if b {
				return tilemap.AttrSolid, true, nil
			}
			return tilemap.AttrAir, true, nil
		}
		return 0, false, fmt.Errorf("unsupported collision property value %s", string(prop.Value))
	}
	return 0, false, nil
}

func parseCollisionName(s string) (uint8, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "air", "empty", "none":
		return tilemap.AttrAir, nil
	case "solid", "wall", "ground", "block":
		return tilemap.AttrSolid, nil
	case "oneway", "one_way", "one-way", "platform":
		return tilemap.AttrOneWay, nil
	case "ladder", "climb":
		return tilemap.AttrLadder, nil
	case "hazard", "spike", "spikes", "damage", "pit":
		return tilemap.AttrHazard, nil
	case "slope", "slope_up", "slope-up":
		return 5, nil
	case "slope_down", "slope-down":
		return 6, nil
	case "trigger":
		return 7, nil
	default:
		return 0, fmt.Errorf("unknown collision attribute %q (want air, solid, oneway, ladder, hazard, slope_up, slope_down, trigger, or 0..15)", s)
	}
}

func tmjObjectToStageSpawn(obj bake.TMJObject) (disc.StageSpawn, error) {
	base := bake.TMJObjectToSpawn(obj)
	x16, err := checkInt16Float("spawn x", obj.X)
	if err != nil {
		return disc.StageSpawn{}, err
	}
	y16, err := checkInt16Float("spawn y", obj.Y)
	if err != nil {
		return disc.StageSpawn{}, err
	}
	w16, err := checkUint16Float("spawn width", obj.Width)
	if err != nil {
		return disc.StageSpawn{}, err
	}
	h16, err := checkUint16Float("spawn height", obj.Height)
	if err != nil {
		return disc.StageSpawn{}, err
	}
	kindStr := obj.Type
	if kindStr == "" {
		kindStr = obj.Class
	}
	if kindStr == "" {
		kindStr = obj.Name
	}
	norm := strings.ToLower(strings.TrimSpace(kindStr))
	kind := base.Kind
	switch {
	case strings.HasPrefix(norm, "boss"):
		kind = SpawnKindBoss
	case norm == "camera_lock" || norm == "cameralock" || norm == "arena_lock" || norm == "lock":
		kind = SpawnKindCameraLock
	}
	sp := disc.StageSpawn{
		Kind:   kind,
		Flags:  base.Flags,
		X:      x16,
		Y:      y16,
		Width:  w16,
		Height: h16,
		Param:  base.Param,
	}
	for _, prop := range obj.Properties {
		switch strings.ToLower(prop.Name) {
		case "param", "id", "index":
			var n int
			if err := json.Unmarshal(prop.Value, &n); err != nil {
				return disc.StageSpawn{}, fmt.Errorf("property %q must be an integer: %w", prop.Name, err)
			}
			p16, err := checkUint16("spawn "+prop.Name, n)
			if err != nil {
				return disc.StageSpawn{}, err
			}
			sp.Param = p16
		case "flags":
			var n int
			if err := json.Unmarshal(prop.Value, &n); err != nil {
				return disc.StageSpawn{}, fmt.Errorf("property %q must be an integer: %w", prop.Name, err)
			}
			if n < 0 || n > 0xFF {
				return disc.StageSpawn{}, fmt.Errorf("spawn flags (%d) out of uint8 range 0..255", n)
			}
			sp.Flags = uint8(n)
		case "patrol_min_x", "min_x":
			var v float64
			if err := json.Unmarshal(prop.Value, &v); err != nil {
				return disc.StageSpawn{}, fmt.Errorf("property %q must be a number: %w", prop.Name, err)
			}
			pm, err := checkInt16Float("spawn "+prop.Name, v)
			if err != nil {
				return disc.StageSpawn{}, err
			}
			sp.PatrolMinX = pm
		case "patrol_max_x", "max_x":
			var v float64
			if err := json.Unmarshal(prop.Value, &v); err != nil {
				return disc.StageSpawn{}, fmt.Errorf("property %q must be a number: %w", prop.Name, err)
			}
			pm, err := checkInt16Float("spawn "+prop.Name, v)
			if err != nil {
				return disc.StageSpawn{}, err
			}
			sp.PatrolMaxX = pm
		case "kind":
			var s string
			if err := json.Unmarshal(prop.Value, &s); err == nil {
				ln := strings.ToLower(strings.TrimSpace(s))
				if strings.HasPrefix(ln, "boss") {
					sp.Kind = SpawnKindBoss
				} else if ln == "camera_lock" || ln == "cameralock" || ln == "arena_lock" {
					sp.Kind = SpawnKindCameraLock
				}
			}
		}
	}
	return sp, nil
}
