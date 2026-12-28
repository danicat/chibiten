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
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/hal/md"
)

// CutsceneAuthoringSpec is the declarative 60 Hz cutscene schema (schema: "chibiten.cutscene.v1").
type CutsceneAuthoringSpec struct {
	Schema          string             `json:"schema"`
	ID              string             `json:"id,omitempty"`
	PackName        string             `json:"pack_name"`
	Palettes        string             `json:"palettes,omitempty"`
	PaletteSpecs    []discPaletteSpec  `json:"palette_specs,omitempty"`
	MaxPanelTiles   int                `json:"max_panel_tiles,omitempty"`
	MaxOverlayTiles int                `json:"max_overlay_tiles,omitempty"`
	Quantize        string             `json:"quantize,omitempty"`
	AutoPalette     bool               `json:"auto_palette,omitempty"`
	ChromaKey       string             `json:"chroma_key,omitempty"`
	ChromaKeyTol    int                `json:"chroma_key_tolerance,omitempty"`
	Parts           []CutscenePartSpec `json:"parts"`
}

// CutscenePartSpec describes one audio-synced cutscene part.
// Supply either OverlaySheet (single PNG) or OverlaySheets (multiple PNGs), not both.
type CutscenePartSpec struct {
	ID                 string             `json:"id,omitempty"`
	AudioWAV           string             `json:"audio_wav,omitempty"`
	Track              int                `json:"track,omitempty"`
	OverlaySheet       string             `json:"overlay_sheet,omitempty"`
	OverlaySheets      []string           `json:"overlay_sheets,omitempty"`
	OverlayPaletteSlot *int               `json:"overlay_palette_slot,omitempty"`
	Shots              []CutsceneShotSpec `json:"shots"`
}

// CutsceneShotSpec describes one 60 Hz timed panel shot with optional overlays, subtitles, and HBlank splits.
type CutsceneShotSpec struct {
	Panel        string                    `json:"panel"`
	X            int                       `json:"x,omitempty"`
	Y            int                       `json:"y,omitempty"`
	PanX         int                       `json:"pan_x,omitempty"`
	PanY         int                       `json:"pan_y,omitempty"`
	Frames       int                       `json:"frames"`
	FX           string                    `json:"fx,omitempty"`
	ActiveDMA    bool                      `json:"active_dma,omitempty"`
	PaletteSlot  *int                      `json:"palette_slot,omitempty"`
	Palettes     string                    `json:"palettes,omitempty"`
	PaletteSpecs []discPaletteSpec         `json:"palette_specs,omitempty"`
	Priority     bool                      `json:"priority,omitempty"`
	Overlays     []CutsceneOverlayCueSpec  `json:"overlays,omitempty"`
	Subtitles    []CutsceneSubtitleCueSpec `json:"subtitles,omitempty"`
	HBlankSplits []CutsceneHBlankSplitSpec `json:"hblank_splits,omitempty"`
}

// CutsceneOverlayCueSpec places an animated portrait/mouth/eye cel during a shot.
type CutsceneOverlayCueSpec struct {
	StartFrame int `json:"start_frame"`
	Frames     int `json:"frames"`
	Sheet      int `json:"sheet,omitempty"`
	Cel        int `json:"cel"`
	X          int `json:"x"`
	Y          int `json:"y"`
	W          int `json:"w"`
	H          int `json:"h"`
}

// CutsceneSubtitleCueSpec displays timed dialogue text inside the bottom letterbox window.
type CutsceneSubtitleCueSpec struct {
	StartFrame int    `json:"start_frame"`
	Frames     int    `json:"frames"`
	Text       string `json:"text"`
}

// CutsceneHBlankSplitSpec schedules 1..4 contiguous BGR333 color swaps at an aligned scanline.
type CutsceneHBlankSplitSpec struct {
	Line        int      `json:"line"`
	PaletteSlot int      `json:"palette_slot"`
	ColorStart  int      `json:"color_start"`
	Colors      []string `json:"colors"`
}

type bakedOverlaySheetInfo struct {
	wTiles     int
	hTiles     int
	mapByteOff uint32
}

func bakeCutsceneDiscPack(
	specPath string,
	claimOutput func(filename, source string) (string, error),
	cdda *cddaRegistry,
	vblankBudget int,
) (BakedCutscenePack, error) {
	raw, err := os.ReadFile(specPath)
	if err != nil {
		return BakedCutscenePack{}, fmt.Errorf("bake discpack: read cutscene %q: %w", specPath, err)
	}
	var spec CutsceneAuthoringSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return BakedCutscenePack{}, fmt.Errorf("bake discpack: parse cutscene %q: %w", specPath, err)
	}
	if spec.Schema != SchemaCutsceneV1 {
		return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q has schema %q, want %q", specPath, spec.Schema, SchemaCutsceneV1)
	}
	if strings.TrimSpace(spec.PackName) == "" {
		return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q missing required pack_name (ISO-9660 8.3 uppercase, e.g. CUT01.CPK)", specPath)
	}
	if len(spec.Parts) == 0 {
		return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q defines zero parts", specPath)
	}
	outPath, err := claimOutput(spec.PackName, specPath)
	if err != nil {
		return BakedCutscenePack{}, err
	}

	maxPanelTiles := spec.MaxPanelTiles
	if maxPanelTiles <= 0 {
		maxPanelTiles = disc.CutsceneMaxPanelTiles
	}
	if maxPanelTiles > disc.CutsceneMaxPanelTiles {
		return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q max_panel_tiles %d exceeds %d-tile cutscene panel pool limit",
			specPath, maxPanelTiles, disc.CutsceneMaxPanelTiles)
	}
	maxOverlayTiles := spec.MaxOverlayTiles
	if maxOverlayTiles <= 0 {
		maxOverlayTiles = 159 // Default VRAM tiles 97..255 reserved for portrait overlays
	}
	if maxOverlayTiles > bake.DefaultMaxTilesPerScene {
		return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q max_overlay_tiles %d exceeds Mega Drive VRAM cap %d",
			specPath, maxOverlayTiles, bake.DefaultMaxTilesPerScene)
	}

	dir := filepath.Dir(specPath)

	// Load base 4x16 RGB333 CRAM palette set (index 0 in PALS).
	basePalSlots, err := loadOrBuildPaletteSlots(dir, spec.Palettes, spec.PaletteSpecs, specPath)
	if err != nil {
		return BakedCutscenePack{}, err
	}

	palSets := [][md.CRAMPalettes]*bake.BakedPalette{basePalSlots}
	palSetKeyIndex := map[string]uint16{"": 0}

	type panelKey struct {
		path    string
		palIdx  uint16
		palSlot uint8
		prio    bool
	}
	panelIndex := make(map[panelKey]uint16)

	var (
		partsBuf       []byte
		panelsBuf      []byte
		panelTilesBuf  []byte
		panelMapsBuf   []byte
		ovlTilesBuf    []byte
		ovlMapsBuf     []byte
		ovlSheetsBuf   []byte
		shotsBuf       []byte
		ovlCuesBuf     []byte
		subsBuf        []byte
		subTextBuf     []byte
		splitsBuf      []byte
		totalOvlTiles  int
		totalOvlSheets int
		panelCount     int
		shotCount      int
		ovlCueCount    int
		subCount       int
		splitCount     int
		peakPanelTiles int
		cutsceneID     = spec.ID
	)
	if cutsceneID == "" {
		cutsceneID = strings.TrimSuffix(spec.PackName, filepath.Ext(spec.PackName))
	}

	for pIdx, part := range spec.Parts {
		if len(part.Shots) == 0 {
			return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] defines zero shots", specPath, pIdx)
		}
		if strings.TrimSpace(part.OverlaySheet) != "" && len(part.OverlaySheets) > 0 {
			return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] specifies both overlay_sheet and overlay_sheets", specPath, pIdx)
		}

		// Validate and register optional Red Book WAV track for this part.
		if err := validateAudioTrackField(fmt.Sprintf("cutscene %q part[%d]", specPath, pIdx), part.Track); err != nil {
			return BakedCutscenePack{}, err
		}
		audioTrack := uint8(part.Track)
		if strings.TrimSpace(part.AudioWAV) != "" {
			partID := part.ID
			if partID == "" {
				partID = fmt.Sprintf("%s_p%d", cutsceneID, pIdx+1)
			}
			assigned, rerr := cdda.register(part.Track, partID, resolveRelPath(dir, part.AudioWAV), false)
			if rerr != nil {
				return BakedCutscenePack{}, rerr
			}
			audioTrack = uint8(assigned)
		}

		// Bake optional overlay sheet(s) into a self-contained per-part tile pool.
		ovlPalSlot := uint8(2)
		if part.OverlayPaletteSlot != nil {
			if *part.OverlayPaletteSlot < 0 || *part.OverlayPaletteSlot >= md.CRAMPalettes {
				return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] overlay_palette_slot %d out of range 0..3",
					specPath, pIdx, *part.OverlayPaletteSlot)
			}
			ovlPalSlot = uint8(*part.OverlayPaletteSlot)
		}

		var sheetPaths []string
		if strings.TrimSpace(part.OverlaySheet) != "" {
			sheetPaths = []string{part.OverlaySheet}
		} else if len(part.OverlaySheets) > 0 {
			sheetPaths = part.OverlaySheets
		}
		if len(sheetPaths) > 256 {
			return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] has %d overlay_sheets (max 256)", specPath, pIdx, len(sheetPaths))
		}

		partOvlTileOff := totalOvlTiles
		partOvlSheetOff := totalOvlSheets
		partOvlMapByteOff := uint32(len(ovlMapsBuf))
		partOvlPool := bake.NewTilePool(fmt.Sprintf("%s_p%d_overlays", spec.PackName, pIdx), maxOverlayTiles+1)
		partSheets := make([]bakedOverlaySheetInfo, 0, len(sheetPaths))

		for shIdx, relPath := range sheetPaths {
			if strings.TrimSpace(relPath) == "" {
				return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] overlay_sheets[%d] is empty", specPath, pIdx, shIdx)
			}
			ovlPath := resolveRelPath(dir, relPath)
			ovlRawTiles, otx, oty, oerr := bake.EncodePNGToTiles(
				ovlPath, palSets[0][ovlPalSlot], spec.Quantize, spec.AutoPalette, spec.ChromaKey, spec.ChromaKeyTol,
			)
			if oerr != nil {
				return BakedCutscenePack{}, oerr
			}
			shMapOff := uint32(len(ovlMapsBuf))
			for ty := 0; ty < oty; ty++ {
				for tx := 0; tx < otx; tx++ {
					pl, _, derr := partOvlPool.AddDeduplicated(ovlRawTiles[ty*otx+tx], ovlPath, tx, ty)
					if derr != nil {
						return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] overlay sheet %q exceeds %d-tile overlay pool: %w",
							specPath, pIdx, relPath, maxOverlayTiles, derr)
					}
					cell := md.PackCell(pl.TileID, ovlPalSlot, pl.HFlip, pl.VFlip, false)
					ovlMapsBuf = append(ovlMapsBuf, byte(cell>>8), byte(cell))
				}
			}
			partSheets = append(partSheets, bakedOverlaySheetInfo{
				wTiles:     otx,
				hTiles:     oty,
				mapByteOff: shMapOff,
			})
		}

		partOvlTileCnt := partOvlPool.PatternCount()
		ovlTilesBuf = append(ovlTilesBuf, partOvlPool.PackedBytes()...)
		totalOvlTiles += partOvlTileCnt

		partOvlTileOff16, err := checkUint16("cutscene part overlay_tile_off", partOvlTileOff)
		if err != nil {
			return BakedCutscenePack{}, err
		}
		partOvlTileCnt16, err := checkUint16("cutscene part overlay_tile_count", partOvlTileCnt)
		if err != nil {
			return BakedCutscenePack{}, err
		}
		for _, sh := range partSheets {
			w16, werr := checkUint16("overlay sheet width_tiles", sh.wTiles)
			if werr != nil {
				return BakedCutscenePack{}, werr
			}
			h16, herr := checkUint16("overlay sheet height_tiles", sh.hTiles)
			if herr != nil {
				return BakedCutscenePack{}, herr
			}
			var shRec [disc.CutsceneOverlaySheetRecordSize]byte
			binary.BigEndian.PutUint16(shRec[0:2], w16)
			binary.BigEndian.PutUint16(shRec[2:4], h16)
			binary.BigEndian.PutUint32(shRec[4:8], sh.mapByteOff)
			binary.BigEndian.PutUint16(shRec[8:10], partOvlTileOff16)
			binary.BigEndian.PutUint16(shRec[10:12], partOvlTileCnt16)
			ovlSheetsBuf = append(ovlSheetsBuf, shRec[:]...)
			totalOvlSheets++
		}

		ovlSheet0W, ovlSheet0H := 0, 0
		if len(partSheets) > 0 {
			ovlSheet0W = partSheets[0].wTiles
			ovlSheet0H = partSheets[0].hTiles
		}

		partShotOff := shotCount
		partTotalFrames := 0

		for sIdx, shot := range part.Shots {
			if strings.TrimSpace(shot.Panel) == "" {
				return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] missing panel PNG path", specPath, pIdx, sIdx)
			}
			if shot.Frames <= 0 || shot.Frames > 0xFFFF {
				return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] frames %d must be 1..65535", specPath, pIdx, sIdx, shot.Frames)
			}
			fxCode, ferr := parseCutsceneFX(shot.FX)
			if ferr != nil {
				return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d]: %w", specPath, pIdx, sIdx, ferr)
			}

			palSlot := uint8(0)
			if shot.PaletteSlot != nil {
				if *shot.PaletteSlot < 0 || *shot.PaletteSlot >= md.CRAMPalettes {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] palette_slot %d out of range 0..3",
						specPath, pIdx, sIdx, *shot.PaletteSlot)
				}
				palSlot = uint8(*shot.PaletteSlot)
			}

			// Resolve shot palette set (either shared base or shot-specific override).
			var palIdx uint16
			switch {
			case strings.TrimSpace(shot.Palettes) != "" || len(shot.PaletteSpecs) > 0:
				pPath := ""
				if strings.TrimSpace(shot.Palettes) != "" {
					pPath = resolveRelPath(dir, shot.Palettes)
				}
				if pPath != "" && len(shot.PaletteSpecs) == 0 {
					if existing, ok := palSetKeyIndex[pPath]; ok {
						palIdx = existing
						break
					}
				}
				loaded, perr := loadOrBuildPaletteSlots(dir, shot.Palettes, shot.PaletteSpecs, fmt.Sprintf("%s part[%d] shot[%d]", specPath, pIdx, sIdx))
				if perr != nil {
					return BakedCutscenePack{}, perr
				}
				idx16, ierr := checkUint16("cutscene palette_set index", len(palSets))
				if ierr != nil {
					return BakedCutscenePack{}, ierr
				}
				palIdx = idx16
				palSets = append(palSets, loaded)
				if pPath != "" {
					palSetKeyIndex[pPath] = palIdx
				}
			default:
				palIdx = 0
			}

			panelPath := resolveRelPath(dir, shot.Panel)
			pk := panelKey{path: panelPath, palIdx: palIdx, palSlot: palSlot, prio: shot.Priority}
			panelID, exists := panelIndex[pk]
			var panelW, panelH, panelTileCount int
			if !exists {
				rawTiles, ptx, pty, perr := bake.EncodePNGToTiles(
					panelPath, palSets[palIdx][palSlot], spec.Quantize, spec.AutoPalette, spec.ChromaKey, spec.ChromaKeyTol,
				)
				if perr != nil {
					return BakedCutscenePack{}, perr
				}
				panelW, panelH = ptx, pty
				panelPool := bake.NewTilePool(panelPath, maxPanelTiles+1)
				mapBytes := make([]byte, ptx*pty*2)
				for ty := 0; ty < pty; ty++ {
					for tx := 0; tx < ptx; tx++ {
						idx := ty*ptx + tx
						pl, _, derr := panelPool.AddDeduplicated(rawTiles[idx], panelPath, tx, ty)
						if derr != nil {
							return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q panel %q exceeds %d-tile panel pool budget: %w",
								spec.PackName, shot.Panel, maxPanelTiles, derr)
						}
						cell := md.PackCell(pl.TileID, palSlot, pl.HFlip, pl.VFlip, shot.Priority)
						binary.BigEndian.PutUint16(mapBytes[idx*2:idx*2+2], cell)
					}
				}
				panelTileCount = panelPool.PatternCount()
				if panelTileCount > maxPanelTiles {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q panel %q uses %d unique tiles, exceeding %d-tile panel pool budget",
						spec.PackName, shot.Panel, panelTileCount, maxPanelTiles)
				}
				if panelTileCount > peakPanelTiles {
					peakPanelTiles = panelTileCount
				}

				ptx16, werr := checkUint16("cutscene panel width_tiles", ptx)
				if werr != nil {
					return BakedCutscenePack{}, werr
				}
				pty16, herr := checkUint16("cutscene panel height_tiles", pty)
				if herr != nil {
					return BakedCutscenePack{}, herr
				}
				ptc16, terr := checkUint16("cutscene panel tile_count", panelTileCount)
				if terr != nil {
					return BakedCutscenePack{}, terr
				}
				pid16, perr := checkUint16("cutscene panel_id", panelCount)
				if perr != nil {
					return BakedCutscenePack{}, perr
				}

				tileByteOff := uint32(len(panelTilesBuf))
				mapByteOff := uint32(len(panelMapsBuf))
				panelTilesBuf = append(panelTilesBuf, panelPool.PackedBytes()...)
				panelMapsBuf = append(panelMapsBuf, mapBytes...)

				var pRec [disc.CutscenePanelRecordSize]byte
				binary.BigEndian.PutUint16(pRec[0:2], ptx16)
				binary.BigEndian.PutUint16(pRec[2:4], pty16)
				binary.BigEndian.PutUint16(pRec[4:6], ptc16)
				binary.BigEndian.PutUint16(pRec[6:8], palIdx)
				binary.BigEndian.PutUint32(pRec[8:12], tileByteOff)
				binary.BigEndian.PutUint32(pRec[12:16], mapByteOff)
				panelsBuf = append(panelsBuf, pRec[:]...)

				panelID = pid16
				panelIndex[pk] = panelID
				panelCount++
			} else {
				off := int(panelID) * disc.CutscenePanelRecordSize
				panelW = int(binary.BigEndian.Uint16(panelsBuf[off : off+2]))
				panelH = int(binary.BigEndian.Uint16(panelsBuf[off+2 : off+4]))
				panelTileCount = int(binary.BigEndian.Uint16(panelsBuf[off+4 : off+6]))
			}

			// Track per-frame active VBlank DMA. If shot uses active_dma, frame 0 includes
			// both the panel tile DMA and the panel nametable map DMA (panelW * panelH * 2 B).
			frameDMAAccum := make(map[int]int)
			if shot.ActiveDMA {
				panelMapBytes := panelW * panelH * 2
				panelDMABytes := panelTileCount*int(md.TileBytes) + panelMapBytes
				label := fmt.Sprintf("cutscene %q part[%d] shot[%d] active_dma panel %q (%d tiles + %dx%d nametable)",
					spec.PackName, pIdx, sIdx, shot.Panel, panelTileCount, panelW, panelH)
				if err := CheckVBlankDMABudget(label, panelDMABytes, vblankBudget); err != nil {
					return BakedCutscenePack{}, err
				}
				frameDMAAccum[0] = panelDMABytes
			}

			// Encode timed portrait/overlay cues and verify overlay sheet ownership, cel bounds, timing, and VBlank DMA.
			shotOvlOff := ovlCueCount
			if len(shot.Overlays) > 0 && len(partSheets) == 0 {
				return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] declares %d overlays but part has no overlay_sheet or overlay_sheets",
					specPath, pIdx, sIdx, len(shot.Overlays))
			}
			for oIdx, oc := range shot.Overlays {
				if oc.StartFrame < 0 || oc.StartFrame >= shot.Frames || oc.Frames <= 0 || oc.Frames > 0xFFFF {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] overlay[%d] has invalid timing start=%d frames=%d (shot frames=%d)",
						specPath, pIdx, sIdx, oIdx, oc.StartFrame, oc.Frames, shot.Frames)
				}
				if oc.Sheet < 0 || oc.Sheet >= len(partSheets) {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] overlay[%d] sheet index %d out of range 0..%d",
						specPath, pIdx, sIdx, oIdx, oc.Sheet, len(partSheets)-1)
				}
				if oc.W <= 0 || oc.H <= 0 || oc.W%8 != 0 || oc.H%8 != 0 {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] overlay[%d] size %dx%d must be positive multiples of 8",
						specPath, pIdx, sIdx, oIdx, oc.W, oc.H)
				}
				wTiles := oc.W / 8
				hTiles := oc.H / 8
				if wTiles > 255 || hTiles > 255 {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] overlay[%d] tile dimensions %dx%d out of range",
						specPath, pIdx, sIdx, oIdx, wTiles, hTiles)
				}
				shInfo := partSheets[oc.Sheet]
				if wTiles > shInfo.wTiles || hTiles > shInfo.hTiles {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] overlay[%d] size %dx%d tiles exceeds overlay sheet %d (%dx%d tiles)",
						specPath, pIdx, sIdx, oIdx, wTiles, hTiles, oc.Sheet, shInfo.wTiles, shInfo.hTiles)
				}
				maxCels := (shInfo.wTiles / wTiles) * (shInfo.hTiles / hTiles)
				if oc.Cel < 0 || oc.Cel >= maxCels {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] overlay[%d] cel %d out of range 0..%d for overlay sheet %d",
						specPath, pIdx, sIdx, oIdx, oc.Cel, maxCels-1, oc.Sheet)
				}

				cueDMABytes := wTiles * hTiles * int(md.TileBytes)
				cueLabel := fmt.Sprintf("cutscene %q part[%d] shot[%d] overlay[%d] (%dx%d px)",
					spec.PackName, pIdx, sIdx, oIdx, oc.W, oc.H)
				if err := CheckVBlankDMABudget(cueLabel, cueDMABytes, vblankBudget); err != nil {
					return BakedCutscenePack{}, err
				}
				frameDMAAccum[oc.StartFrame] += cueDMABytes
				if err := CheckVBlankDMABudget(
					fmt.Sprintf("cutscene %q part[%d] shot[%d] frame %d combined active DMA", spec.PackName, pIdx, sIdx, oc.StartFrame),
					frameDMAAccum[oc.StartFrame], vblankBudget,
				); err != nil {
					return BakedCutscenePack{}, err
				}

				cueDMA16, derr := checkUint16("cutscene overlay dma_bytes", cueDMABytes)
				if derr != nil {
					return BakedCutscenePack{}, derr
				}
				ocCel16, cerr := checkUint16("cutscene overlay cel", oc.Cel)
				if cerr != nil {
					return BakedCutscenePack{}, cerr
				}
				ocX16, xerr := checkInt16("cutscene overlay x", oc.X)
				if xerr != nil {
					return BakedCutscenePack{}, xerr
				}
				ocY16, yerr := checkInt16("cutscene overlay y", oc.Y)
				if yerr != nil {
					return BakedCutscenePack{}, yerr
				}
				var oRec [disc.CutsceneOverlayCueSize]byte
				binary.BigEndian.PutUint16(oRec[0:2], uint16(oc.StartFrame))
				binary.BigEndian.PutUint16(oRec[2:4], uint16(oc.Frames))
				binary.BigEndian.PutUint16(oRec[4:6], ocCel16)
				binary.BigEndian.PutUint16(oRec[6:8], uint16(ocX16))
				binary.BigEndian.PutUint16(oRec[8:10], uint16(ocY16))
				oRec[10] = uint8(wTiles)
				oRec[11] = uint8(hTiles)
				binary.BigEndian.PutUint16(oRec[12:14], cueDMA16)
				oRec[14] = uint8(oc.Sheet)
				ovlCuesBuf = append(ovlCuesBuf, oRec[:]...)
				ovlCueCount++
			}

			// Encode timed subtitle cues.
			shotSubOff := subCount
			for subIdx, sub := range shot.Subtitles {
				if sub.StartFrame < 0 || sub.StartFrame >= shot.Frames || sub.Frames <= 0 || sub.Frames > 0xFFFF {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] subtitle[%d] has invalid timing start=%d frames=%d (shot frames=%d)",
						specPath, pIdx, sIdx, subIdx, sub.StartFrame, sub.Frames, shot.Frames)
				}
				textLen16, lerr := checkUint16("cutscene subtitle text_len", len(sub.Text))
				if lerr != nil {
					return BakedCutscenePack{}, lerr
				}
				textOff := uint32(len(subTextBuf))
				subTextBuf = append(subTextBuf, sub.Text...)
				var sRec [disc.CutsceneSubtitleSize]byte
				binary.BigEndian.PutUint16(sRec[0:2], uint16(sub.StartFrame))
				binary.BigEndian.PutUint16(sRec[2:4], uint16(sub.Frames))
				binary.BigEndian.PutUint32(sRec[4:8], textOff)
				binary.BigEndian.PutUint16(sRec[8:10], textLen16)
				subsBuf = append(subsBuf, sRec[:]...)
				subCount++
			}

			// Encode HBlank color split cues (1..4 contiguous RGB333 colors per aligned scanline).
			shotSplitOff := splitCount
			for spIdx, sp := range shot.HBlankSplits {
				if sp.Line < 0 || sp.Line >= md.ScreenHeight {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] hblank_splits[%d] scanline %d out of range 0..%d",
						specPath, pIdx, sIdx, spIdx, sp.Line, md.ScreenHeight-1)
				}
				if sp.PaletteSlot < 0 || sp.PaletteSlot >= md.CRAMPalettes {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] hblank_splits[%d] palette_slot %d out of range 0..3",
						specPath, pIdx, sIdx, spIdx, sp.PaletteSlot)
				}
				if len(sp.Colors) < 1 || len(sp.Colors) > 4 {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] hblank_splits[%d] color count %d must be 1..4",
						specPath, pIdx, sIdx, spIdx, len(sp.Colors))
				}
				if sp.ColorStart < 0 || sp.ColorStart+len(sp.Colors) > md.ColorsPerPalette {
					return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] hblank_splits[%d] color range [%d..%d] exceeds 16-color CRAM slot",
						specPath, pIdx, sIdx, spIdx, sp.ColorStart, sp.ColorStart+len(sp.Colors)-1)
				}
				var spRec [disc.CutsceneSplitRecordSize]byte
				binary.BigEndian.PutUint16(spRec[0:2], uint16(sp.Line))
				spRec[2] = uint8(sp.PaletteSlot)
				spRec[3] = uint8(sp.ColorStart)
				spRec[4] = uint8(len(sp.Colors))
				for ci, cs := range sp.Colors {
					bgr, cerr := bake.ParseManifestColor(cs)
					if cerr != nil {
						return BakedCutscenePack{}, fmt.Errorf("bake discpack: cutscene %q part[%d] shot[%d] hblank_splits[%d] color[%d]: %w",
							specPath, pIdx, sIdx, spIdx, ci, cerr)
					}
					binary.BigEndian.PutUint16(spRec[8+ci*2:10+ci*2], bgr)
				}
				splitsBuf = append(splitsBuf, spRec[:]...)
				splitCount++
			}

			shotOvlOff16, err := checkUint16("cutscene shot overlay_cue_off", shotOvlOff)
			if err != nil {
				return BakedCutscenePack{}, err
			}
			shotOvlCnt16, err := checkUint16("cutscene shot overlay_cue_count", len(shot.Overlays))
			if err != nil {
				return BakedCutscenePack{}, err
			}
			shotSubOff16, err := checkUint16("cutscene shot subtitle_off", shotSubOff)
			if err != nil {
				return BakedCutscenePack{}, err
			}
			shotSubCnt16, err := checkUint16("cutscene shot subtitle_count", len(shot.Subtitles))
			if err != nil {
				return BakedCutscenePack{}, err
			}
			shotSplitOff16, err := checkUint16("cutscene shot split_off", shotSplitOff)
			if err != nil {
				return BakedCutscenePack{}, err
			}
			shotSplitCnt16, err := checkUint16("cutscene shot split_count", len(shot.HBlankSplits))
			if err != nil {
				return BakedCutscenePack{}, err
			}

			shotX16, err := checkInt16("cutscene shot x", shot.X)
			if err != nil {
				return BakedCutscenePack{}, err
			}
			shotY16, err := checkInt16("cutscene shot y", shot.Y)
			if err != nil {
				return BakedCutscenePack{}, err
			}
			shotPanX16, err := checkInt16("cutscene shot pan_x", shot.PanX)
			if err != nil {
				return BakedCutscenePack{}, err
			}
			shotPanY16, err := checkInt16("cutscene shot pan_y", shot.PanY)
			if err != nil {
				return BakedCutscenePack{}, err
			}
			var shotFlags uint8
			if shot.ActiveDMA {
				shotFlags |= disc.CutsceneShotFlagActiveDMA
			}
			var shRec [disc.CutsceneShotRecordSize]byte
			binary.BigEndian.PutUint16(shRec[0:2], panelID)
			binary.BigEndian.PutUint16(shRec[2:4], uint16(shotX16))
			binary.BigEndian.PutUint16(shRec[4:6], uint16(shotY16))
			binary.BigEndian.PutUint16(shRec[6:8], uint16(shotPanX16))
			binary.BigEndian.PutUint16(shRec[8:10], uint16(shotPanY16))
			binary.BigEndian.PutUint16(shRec[10:12], uint16(shot.Frames))
			shRec[12] = fxCode
			shRec[13] = shotFlags
			binary.BigEndian.PutUint16(shRec[14:16], shotOvlOff16)
			binary.BigEndian.PutUint16(shRec[16:18], shotOvlCnt16)
			binary.BigEndian.PutUint16(shRec[18:20], shotSubOff16)
			binary.BigEndian.PutUint16(shRec[20:22], shotSubCnt16)
			binary.BigEndian.PutUint16(shRec[22:24], shotSplitOff16)
			binary.BigEndian.PutUint16(shRec[24:26], shotSplitCnt16)
			binary.BigEndian.PutUint16(shRec[26:28], palIdx)
			shotsBuf = append(shotsBuf, shRec[:]...)

			shotCount++
			partTotalFrames += shot.Frames
		}

		partShotOff16, err := checkUint16("cutscene part shot_off", partShotOff)
		if err != nil {
			return BakedCutscenePack{}, err
		}
		partShotCnt16, err := checkUint16("cutscene part shot_count", len(part.Shots))
		if err != nil {
			return BakedCutscenePack{}, err
		}
		ovlSheet0W16, err := checkUint16("cutscene part overlay_sheet_w", ovlSheet0W)
		if err != nil {
			return BakedCutscenePack{}, err
		}
		ovlSheet0H16, err := checkUint16("cutscene part overlay_sheet_h", ovlSheet0H)
		if err != nil {
			return BakedCutscenePack{}, err
		}
		partTotalFrames16, err := checkUint16("cutscene part total_frames", partTotalFrames)
		if err != nil {
			return BakedCutscenePack{}, err
		}
		partOvlSheetOff16, err := checkUint16("cutscene part overlay_sheet_off", partOvlSheetOff)
		if err != nil {
			return BakedCutscenePack{}, err
		}
		partOvlSheetCnt16, err := checkUint16("cutscene part overlay_sheet_count", len(partSheets))
		if err != nil {
			return BakedCutscenePack{}, err
		}

		var ptRec [disc.CutscenePartRecordSize]byte
		binary.BigEndian.PutUint16(ptRec[0:2], partShotOff16)
		binary.BigEndian.PutUint16(ptRec[2:4], partShotCnt16)
		ptRec[4] = audioTrack
		ptRec[5] = ovlPalSlot
		binary.BigEndian.PutUint16(ptRec[6:8], partOvlTileOff16)
		binary.BigEndian.PutUint16(ptRec[8:10], partOvlTileCnt16)
		binary.BigEndian.PutUint16(ptRec[10:12], ovlSheet0W16)
		binary.BigEndian.PutUint16(ptRec[12:14], ovlSheet0H16)
		binary.BigEndian.PutUint16(ptRec[14:16], partTotalFrames16)
		binary.BigEndian.PutUint32(ptRec[16:20], partOvlMapByteOff)
		binary.BigEndian.PutUint16(ptRec[20:22], partOvlSheetOff16)
		binary.BigEndian.PutUint16(ptRec[22:24], partOvlSheetCnt16)
		partsBuf = append(partsBuf, ptRec[:]...)
	}

	palsBuf := make([]byte, 0, len(palSets)*disc.CutscenePaletteSetBytes)
	for _, ps := range palSets {
		palsBuf = append(palsBuf, encodeFourPalettesBE(ps)...)
	}

	partCnt16, err := checkUint16("cutscene part_count", len(spec.Parts))
	if err != nil {
		return BakedCutscenePack{}, err
	}
	panelCnt16, err := checkUint16("cutscene panel_count", panelCount)
	if err != nil {
		return BakedCutscenePack{}, err
	}
	shotCnt16, err := checkUint16("cutscene shot_count", shotCount)
	if err != nil {
		return BakedCutscenePack{}, err
	}
	ovlCueCnt16, err := checkUint16("cutscene overlay_cue_count", ovlCueCount)
	if err != nil {
		return BakedCutscenePack{}, err
	}
	subCnt16, err := checkUint16("cutscene subtitle_count", subCount)
	if err != nil {
		return BakedCutscenePack{}, err
	}
	splitCnt16, err := checkUint16("cutscene hblank_split_count", splitCount)
	if err != nil {
		return BakedCutscenePack{}, err
	}
	peakPanel16, err := checkUint16("cutscene max_panel_tiles", peakPanelTiles)
	if err != nil {
		return BakedCutscenePack{}, err
	}
	totalOvlTiles16, err := checkUint16("cutscene overlay_tile_count", totalOvlTiles)
	if err != nil {
		return BakedCutscenePack{}, err
	}

	hdrBuf := make([]byte, disc.CutsceneHeaderSize)
	copy(hdrBuf[0:4], disc.CutscenePackMagic)
	binary.BigEndian.PutUint16(hdrBuf[4:6], disc.CutscenePackVersion)
	binary.BigEndian.PutUint16(hdrBuf[6:8], partCnt16)
	binary.BigEndian.PutUint16(hdrBuf[8:10], panelCnt16)
	binary.BigEndian.PutUint16(hdrBuf[10:12], shotCnt16)
	binary.BigEndian.PutUint16(hdrBuf[12:14], ovlCueCnt16)
	binary.BigEndian.PutUint16(hdrBuf[14:16], subCnt16)
	binary.BigEndian.PutUint16(hdrBuf[16:18], splitCnt16)
	binary.BigEndian.PutUint16(hdrBuf[18:20], peakPanel16)
	binary.BigEndian.PutUint16(hdrBuf[20:22], totalOvlTiles16)

	entries := []disc.PackInput{
		{Name: disc.CutsceneEntryHeader, Data: hdrBuf},
		{Name: disc.CutsceneEntryParts, Data: partsBuf},
		{Name: disc.CutsceneEntryPanels, Data: panelsBuf},
		{Name: disc.CutsceneEntryPalettes, Data: palsBuf},
		{Name: disc.CutsceneEntryPanelTiles, Data: panelTilesBuf},
		{Name: disc.CutsceneEntryPanelMaps, Data: panelMapsBuf},
		{Name: disc.CutsceneEntryShots, Data: shotsBuf},
	}
	if totalOvlTiles > 0 {
		entries = append(entries, disc.PackInput{Name: disc.CutsceneEntryOverlayTiles, Data: ovlTilesBuf})
	}
	if len(ovlMapsBuf) > 0 {
		entries = append(entries, disc.PackInput{Name: disc.CutsceneEntryOverlayMaps, Data: ovlMapsBuf})
	}
	if len(ovlSheetsBuf) > 0 {
		entries = append(entries, disc.PackInput{Name: disc.CutsceneEntryOverlaySheets, Data: ovlSheetsBuf})
	}
	if len(ovlCuesBuf) > 0 {
		entries = append(entries, disc.PackInput{Name: disc.CutsceneEntryOverlayCues, Data: ovlCuesBuf})
	}
	if len(subsBuf) > 0 {
		entries = append(entries, disc.PackInput{Name: disc.CutsceneEntrySubtitles, Data: subsBuf})
		entries = append(entries, disc.PackInput{Name: disc.CutsceneEntrySubtitleText, Data: subTextBuf})
	}
	if len(splitsBuf) > 0 {
		entries = append(entries, disc.PackInput{Name: disc.CutsceneEntrySplits, Data: splitsBuf})
	}

	packBytes, err := disc.BuildPack(entries)
	if err != nil {
		return BakedCutscenePack{}, fmt.Errorf("bake discpack: build cutscene CPAK %q: %w", spec.PackName, err)
	}
	if err := os.WriteFile(outPath, packBytes, 0o644); err != nil {
		return BakedCutscenePack{}, fmt.Errorf("bake discpack: write %q: %w", outPath, err)
	}

	return BakedCutscenePack{
		ID:               cutsceneID,
		PackName:         spec.PackName,
		OutputPath:       outPath,
		Bytes:            len(packBytes),
		PartCount:        len(spec.Parts),
		PanelCount:       panelCount,
		ShotCount:        shotCount,
		MaxPanelTiles:    peakPanelTiles,
		OverlayTileCount: totalOvlTiles,
	}, nil
}

func parseCutsceneFX(s string) (uint8, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "none", "cut":
		return disc.CutsceneFXNone, nil
	case "fade_in", "fadein":
		return disc.CutsceneFXFadeIn, nil
	case "fade_out", "fadeout":
		return disc.CutsceneFXFadeOut, nil
	case "flash":
		return disc.CutsceneFXFlash, nil
	case "wipe":
		return disc.CutsceneFXWipe, nil
	case "shake":
		return disc.CutsceneFXShake, nil
	case "asic_rot", "rotate", "rotation":
		return disc.CutsceneFXASICRot, nil
	default:
		return 0, fmt.Errorf("unsupported cutscene fx %q (want none, fade_in, fade_out, flash, wipe, shake, or asic_rot)", s)
	}
}
