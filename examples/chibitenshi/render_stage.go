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

package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/x/palette"
)

var (
	skyRowBuf           [64]uint16
	lastBiomeWaterFrame uint8 = 0xFF
	skyRasterActive     bool
	skyRasterStage      uint8 = 0xFF
	skyRasterTable      palette.RasterTable
)

//chibiten:rodata
var biomeSkyLines = [6]uint8{0, 24, 48, 72, 96, 120}

//chibiten:rodata
var biomeSkyGradients = [numStages][6][3]uint8{
	// Stage 1: Sunlit Sky Meadow (crisp azure zenith -> pastel sunlit horizon)
	{{1, 3, 7}, {2, 4, 7}, {2, 5, 7}, {3, 5, 7}, {4, 6, 7}, {5, 6, 7}},
	// Stage 2: Honeycomb Windmills (warm amber afternoon -> honey peach horizon)
	{{6, 3, 1}, {7, 4, 2}, {7, 4, 3}, {7, 5, 3}, {7, 6, 4}, {7, 7, 5}},
	// Stage 3: Lantern Cloud Harbor (deep twilight indigo -> warm lantern dusk)
	{{0, 0, 3}, {1, 1, 4}, {2, 1, 5}, {3, 2, 5}, {4, 3, 5}, {5, 3, 4}},
	// Stage 4: Crystal Aurora Caverns (midnight cavern -> luminous aurora teal)
	{{0, 0, 2}, {0, 0, 3}, {0, 1, 4}, {0, 2, 4}, {1, 3, 5}, {2, 5, 5}},
	// Stage 5: Starlit Clocktower (deep starlit navy -> silver-violet mist)
	{{0, 0, 2}, {1, 0, 3}, {1, 0, 4}, {2, 0, 4}, {2, 1, 5}, {3, 2, 5}},
}

func clearBiomeSkyRaster(scr *chibiten.Screen) {
	if skyRasterActive {
		palette.ClearRasterTable(scr)
		skyRasterActive = false
		skyRasterStage = 0xFF
	}
}

// syncBiomeSkyRaster enables a CRAM-dot-free 6-band HBlank sky gradient (GCD=24,
// 1 color/line on Pal 0 index 1) on showcase/menu skies (Title, Stage Select,
// Stage Clear, Ending) while keeping active gameplay HBlank-free for locked 60.00 FPS.
func (g *chibiTenshiGame) syncBiomeSkyRaster(scr *chibiten.Screen) {
	want := !director.Transitioning() && !director.Fader.Busy() &&
		(g.drawMode == modeTitle || g.drawMode == modeStageSelect ||
			g.drawMode == modeStageClear || g.drawMode == modeEnding)
	if !want {
		clearBiomeSkyRaster(scr)
		return
	}

	stage := uint8(0)
	if g.drawMode == modeStageClear {
		stage = g.stageIdx
		if stage >= numStages {
			stage = 0
		}
	}
	if skyRasterActive && skyRasterStage == stage {
		return
	}

	skyRasterTable.Reset()
	for i := uint8(0); i < 6; i++ {
		c := biomeSkyGradients[stage][i]
		_ = skyRasterTable.AddColor(biomeSkyLines[i], 1, palette.PackRGB333(c[0], c[1], c[2]))
	}
	if err := palette.ApplyRasterTable(scr, &skyRasterTable); err == nil {
		skyRasterActive = true
		skyRasterStage = stage
	}
}

// loadStageAssets swaps Pal 0 and Pal 3, bulk-loads the biome's Plane B panorama,
// animated backdrop frame 0, Plane A foreground, extra biome tiles, and active
// boss FX tiles, and refreshes gamePal for palette fades.
// MUST be called inside scr.BeginBulkLoad() / scr.EndBulkLoad().
func (g *chibiTenshiGame) loadStageAssets(scr *chibiten.Screen, stageIdx uint8) {
	var (
		pal0, pal3 *[16][3]uint8
		waterBank  string
		extraTiles string
	)

	if stageIdx >= numStages {
		stageIdx = 0
	}

	switch stageIdx {
	case 1:
		pal0 = &biome2Pal0
		pal3 = &biome2Pal3
		waterBank = biome2WaterAnim
		extraTiles = biome2ExtraTiles
	case 2:
		pal0 = &biome3Pal0
		pal3 = &biome3Pal3
		waterBank = biome3WaterAnim
		extraTiles = biome3ExtraTiles
	case 3:
		pal0 = &biome4Pal0
		pal3 = &biome4Pal3
		waterBank = biome4WaterAnim
		extraTiles = biome4ExtraTiles
	case 4:
		pal0 = &biome5Pal0
		pal3 = &biome5Pal3
		waterBank = biome5WaterAnim
		extraTiles = biome5ExtraTiles
	default:
		pal0 = &artPal0
		pal3 = &artPal3
		waterBank = waterAnimData
		extraTiles = stage1ExtraTiles
	}

	// Reload all 4 palettes (Pal 0 sky/backdrop, Pal 1 Paprika, Pal 2 companions/enemies/props,
	// Pal 3 foreground/HUD/dialogue) so post-fadeout CRAM is restored before snapshotting gamePal.
	for i := uint8(0); i < 16; i++ {
		scr.SetPaletteColor(0, i, pal0[i][0], pal0[i][1], pal0[i][2])
		scr.SetPaletteColor(1, i, artPal1[i][0], artPal1[i][1], artPal1[i][2])
		scr.SetPaletteColor(2, i, artPal2[i][0], artPal2[i][1], artPal2[i][2])
		scr.SetPaletteColor(3, i, pal3[i][0], pal3[i][1], pal3[i][2])
	}

	if g.loadedStage != stageIdx {
		switch stageIdx {
		case 1:
			scr.LoadTilesBulk(1, biome2BgTiles)
			scr.LoadTilesBulk(tileMeadowBase, biome2FgTiles)
		case 2:
			scr.LoadTilesBulk(1, biome3BgTiles)
			scr.LoadTilesBulk(tileMeadowBase, biome3FgTiles)
		case 3:
			scr.LoadTilesBulk(1, biome4BgTiles)
			scr.LoadTilesBulk(tileMeadowBase, biome4FgTiles)
		case 4:
			scr.LoadTilesBulk(1, biome5BgTiles)
			scr.LoadTilesBulk(tileMeadowBase, biome5FgTiles)
		default:
			scr.QueueTileDMA(1, artStaticTiles, 0, tileWaterBase-1)
			scr.QueueTileDMA(tileMeadowBase, artStaticTiles, (tileMeadowBase-1)*32, tileHudBarTop-tileMeadowBase)
		}
		scr.QueueTileDMA(tileWaterBase, waterBank, 0, 12)
		scr.LoadTilesBulk(tileTunnelBase, extraTiles)
		loadBossFXForStage(scr, stageIdx)
		lastBiomeWaterFrame = 0
		g.loadedStage = stageIdx
	} else {
		// Ensure boss VRAM frame 0 is valid if a cutscene or credits streamed another boss.
		seedBossVRAMForStage(scr, stageIdx)
	}

	for i := uint8(0); i < chibiten.PaletteColors; i++ {
		gamePal[i] = scr.PaletteColor(i>>4, i&15)
	}

	scr.SetBackdrop(0, 1)
}

// buildBiomeSky stamps the active biome's 32x20 panorama onto Plane B (rows 0..19),
// extends its bottom horizon tile across rows 20..21 so lower backdrop animation
// never bleeds behind row-22 floor banks, and fills rows 22..27 with staggered
// 4x3 animated backdrop tiles.
func (g *chibiTenshiGame) buildBiomeSky(scr *chibiten.Screen, stageIdx uint8) {
	var pano *[20][32]uint16
	switch stageIdx {
	case 1:
		pano = &biome2BgMap
	case 2:
		pano = &biome3BgMap
	case 3:
		pano = &biome4BgMap
	case 4:
		pano = &biome5BgMap
	default:
		pano = &bgPanoramaMap
	}

	for y := uint16(0); y < 20; y++ {
		for x := uint16(0); x < 64; x++ {
			skyRowBuf[x] = pano[y][x&31]
		}
		scr.MapHLine(chibiten.PlaneB, skyRowBuf[:], 0, y, 64)
	}

	horizonTile := pano[19][0]
	for x := uint16(0); x < 64; x++ {
		skyRowBuf[x] = horizonTile
	}
	scr.MapHLine(chibiten.PlaneB, skyRowBuf[:], 0, 20, 64)
	scr.MapHLine(chibiten.PlaneB, skyRowBuf[:], 0, 21, 64)

	for y := uint16(22); y < worldH; y++ {
		r := y - 22
		if r >= 3 {
			r -= 3
		}
		wy := r << 2
		y3 := (y << 1) + y
		for x := uint16(0); x < 64; x++ {
			wx := (x + y3) & 3
			skyRowBuf[x] = tileWaterBase + wy + wx
		}
		scr.MapHLine(chibiten.PlaneB, skyRowBuf[:], 0, y, 64)
	}
}

// tickBiomeWaterAnim streams the active biome's 4-frame staggered 4x3 animated
// backdrop via QueueTileDMA when no other DMA transfer is pending this frame.
func (g *chibiTenshiGame) tickBiomeWaterAnim(scr *chibiten.Screen, stageIdx uint8) {
	if scr.PendingDMABytes() > 0 {
		return
	}
	wf := uint8(((g.frame + 3) >> 3) & 3)
	if wf == lastBiomeWaterFrame {
		return
	}
	lastBiomeWaterFrame = wf

	var bank string
	switch stageIdx {
	case 1:
		bank = biome2WaterAnim
	case 2:
		bank = biome3WaterAnim
	case 3:
		bank = biome4WaterAnim
	case 4:
		bank = biome5WaterAnim
	default:
		bank = waterAnimData
	}
	off := (uint16(wf) << 8) + (uint16(wf) << 7) // wf * 384 (12 tiles * 32 B)
	scr.QueueTileDMA(tileWaterBase, bank, off, 12)
}

// buildMeadowStage draws a full-width sunlit grass meadow with bushes,
// wildflowers and picket fences above a clean pastel Taruruto-style footer panel.
func buildMeadowStage(scr *chibiten.Screen, topY uint8) {
	if topY < 2 || topY >= worldH-1 {
		return
	}
	for x := uint8(0); x < 40; x++ {
		tx := uint16(x & 15)
		scr.SetTile(chibiten.PlaneA, x, topY, tileMeadowBase+tx, 3, false, false, false)
		scr.SetTile(chibiten.PlaneA, x, topY+1, tileHudBarBot, 3, false, false, true)
		for y := topY + 2; y < worldH; y++ {
			scr.SetTile(chibiten.PlaneA, x, y, tileHudBarTop, 3, false, false, true)
		}
	}
	// Decorative bushes, wildflowers and picket fences flanking the stage.
	bushX := [2]uint8{2, 36}
	for _, bx := range bushX {
		scr.SetTile(chibiten.PlaneA, bx, topY-2, tileBushBase, 3, false, false, false)
		scr.SetTile(chibiten.PlaneA, bx+1, topY-2, tileBushBase+1, 3, false, false, false)
		scr.SetTile(chibiten.PlaneA, bx, topY-1, tileBushBase+2, 3, false, false, false)
		scr.SetTile(chibiten.PlaneA, bx+1, topY-1, tileBushBase+3, 3, false, false, false)
	}
	flowerX := [4]uint8{5, 11, 27, 33}
	for _, fx := range flowerX {
		scr.SetTile(chibiten.PlaneA, fx, topY-1, tileFlowersBase, 3, false, false, false)
		scr.SetTile(chibiten.PlaneA, fx+1, topY-1, tileFlowersBase+1, 3, false, false, false)
	}
	for x := uint8(7); x <= 10; x++ {
		scr.SetTile(chibiten.PlaneA, x, topY-1, tileFenceBase+uint16(x&1), 3, false, false, false)
	}
	for x := uint8(29); x <= 32; x++ {
		scr.SetTile(chibiten.PlaneA, x, topY-1, tileFenceBase+uint16(x&1), 3, false, false, false)
	}
}
