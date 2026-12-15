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
	"github.com/danicat/chibiten/tilemap"
	"github.com/danicat/chibiten/x/palette"
)

var (
	skyRowBuf           [64]uint16
	lastBiomeWaterFrame uint8 = 0xFF
	skyRasterActive     bool
	skyRasterStage      uint8 = 0xFF
	skyRasterTable      palette.RasterTable

	plane2DColBuf [32]uint16
	plane2DRowBuf [64]uint16
	plane2DCol0   int16
	plane2DCol1   int16
	plane2DRow0   int16
	plane2DRow1   int16
	plane2DValid  bool
	// Pending half-strip continuation (splits each 28-row col or 45-col row across 2 frames).
	plane2DPendKind uint8 // 0=none, 1=col, 2=row
	plane2DPendIdx  int16
	plane2DPendA    int16
	plane2DPendB    int16
)

//chibiten:rodata
var biomeSkyLines = [5]uint8{0, 12, 24, 36, 48}

//chibiten:rodata
var biomeSkyGradients = [numStages][5][3]uint8{
	// Stage 1: Sunlit Sky Meadow (hue-locked azure -> pastel sky seamlessly meeting Pal 0[3] {5,6,7} at line 56)
	{{0, 2, 5}, {1, 3, 6}, {2, 4, 7}, {3, 5, 7}, {4, 6, 7}},
	// Stage 2: Honeycomb Windmills (warm amber afternoon -> honey peach horizon)
	{{6, 3, 1}, {7, 4, 1}, {7, 5, 2}, {7, 6, 3}, {7, 7, 5}},
	// Stage 3: Lantern Cloud Harbor (deep twilight indigo -> warm lantern dusk)
	{{0, 0, 3}, {1, 0, 4}, {2, 1, 4}, {3, 2, 5}, {4, 3, 5}},
	// Stage 4: Crystal Aurora Caverns (midnight cavern -> luminous aurora teal)
	{{0, 0, 2}, {0, 1, 3}, {0, 2, 4}, {1, 3, 5}, {2, 4, 5}},
	// Stage 5: Starlit Clocktower (deep starlit navy -> silver-violet mist)
	{{0, 0, 2}, {1, 0, 3}, {2, 1, 4}, {2, 1, 5}, {3, 2, 5}},
}

func clearBiomeSkyRaster(scr *chibiten.Screen) {
	if skyRasterActive {
		palette.ClearRasterTable(scr)
		skyRasterActive = false
		skyRasterStage = 0xFF
	}
}

// syncBiomeSkyRaster enables a CRAM-dot-free 5-band HBlank sky gradient (GCD=12,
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
	for i := uint8(0); i < 5; i++ {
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

// clampScrollYB computes the Plane B vertical parallax scroll (1/4 camera Y),
// clamped to [0, 32] px (0..4 tiles) so screen row 27 shows at most Plane B row 31
// and never wraps back into row 0.
func clampScrollYB(camY int16) int16 {
	if camY <= 0 {
		return 0
	}
	sy := camY >> 2
	if sy > 32 {
		sy = 32
	}
	return sy
}

// buildBiomeSky fills all 32 rows of Plane B: the active biome's 32x20 panorama
// across rows 0..19, a seamless horizon extension across rows 20..22, and
// staggered 4x3 animated water tiles across rows 23..31.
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

	for x := uint16(0); x < 64; x++ {
		skyRowBuf[x] = pano[19][x&31]
	}
	scr.MapHLine(chibiten.PlaneB, skyRowBuf[:], 0, 20, 64)
	scr.MapHLine(chibiten.PlaneB, skyRowBuf[:], 0, 21, 64)
	scr.MapHLine(chibiten.PlaneB, skyRowBuf[:], 0, 22, 64)

	for y := uint16(23); y < 32; y++ {
		r := y - 23
		for r >= 3 {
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
	if topY < 2 || topY >= 27 {
		return
	}
	for x := uint8(0); x < 40; x++ {
		tx := uint16(x & 15)
		scr.SetTile(chibiten.PlaneA, x, topY, tileMeadowBase+tx, 3, false, false, false)
		scr.SetTile(chibiten.PlaneA, x, topY+1, tileHudBarBot, 3, false, false, true)
		for y := topY + 2; y < 28; y++ {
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

// readMapTile48 reads a packed VDP nametable word from a flat 48-row stage map
// using shift-and-add indexing (zero 68000 MULU.W), falling back to m.TileAt
// for non-48-row or chunked maps.
func readMapTile48(m *tilemap.Map, wc, wr int16) uint16 {
	if wc < 0 || wr < 0 || wc >= int16(m.WidthTiles) || wr >= int16(m.HeightTiles) {
		return 0
	}
	if !m.IsChunked && m.HeightTiles == 48 {
		off := ((int(wc) << 5) + (int(wc) << 4) + int(wr)) << 1
		if off+1 < len(m.Tiles) {
			return (uint16(m.Tiles[off]) << 8) | uint16(m.Tiles[off+1])
		}
		return 0
	}
	return m.TileAt(wc, wr)
}

func plane2DWindowBounds(m *tilemap.Map, camX, camY int16) (col0, col1, row0, row1 int16) {
	w := m.WorldWidthTiles()
	h := m.WorldHeightTiles()
	camCol := camX >> 3
	col0 = camCol - 2
	if col0 < 0 {
		col0 = 0
	}
	col1 = camCol + 42
	if col1 >= w {
		col1 = w - 1
	}
	camRow := camY >> 3
	row0 = camRow + 2
	if row0 < 0 {
		row0 = 0
	}
	row1 = camRow + 29
	if row1 >= h {
		row1 = h - 1
	}
	return col0, col1, row0, row1
}

// streamPlane2DCol writes world column wc across rows [r0..r1] onto Plane A
// (64x32), splitting cleanly across the 32-row VRAM wrap boundary.
func streamPlane2DCol(scr *chibiten.Screen, m *tilemap.Map, wc, r0, r1 int16) {
	if r0 > r1 {
		return
	}
	rows := r1 - r0 + 1
	if rows > 32 {
		rows = 32
	}
	if !m.IsChunked && m.HeightTiles == 48 && wc >= 0 && wc < int16(m.WidthTiles) && r0 >= 0 && r1 < 48 {
		tiles := m.Tiles
		off := ((int(wc) << 5) + (int(wc) << 4) + int(r0)) << 1
		for i := int16(0); i < rows; i++ {
			plane2DColBuf[i] = (uint16(tiles[off]) << 8) | uint16(tiles[off+1])
			off += 2
		}
	} else {
		for i := int16(0); i < rows; i++ {
			plane2DColBuf[i] = readMapTile48(m, wc, r0+i)
		}
	}
	colX := uint16(wc & 63)
	dstY := uint16(r0 & 31)
	cnt := uint16(rows)
	if dstY+cnt <= 32 {
		scr.MapVLine(chibiten.PlaneA, plane2DColBuf[:cnt], colX, dstY, cnt)
		return
	}
	first := 32 - dstY
	scr.MapVLine(chibiten.PlaneA, plane2DColBuf[:first], colX, dstY, first)
	scr.MapVLine(chibiten.PlaneA, plane2DColBuf[first:cnt], colX, 0, cnt-first)
}

// streamPlane2DRow writes world row wr across columns [c0..c1] onto Plane A
// (64x32), splitting cleanly across the 64-column VRAM wrap boundary.
func streamPlane2DRow(scr *chibiten.Screen, m *tilemap.Map, wr, c0, c1 int16) {
	if c0 > c1 {
		return
	}
	cols := c1 - c0 + 1
	if cols > 64 {
		cols = 64
	}
	if !m.IsChunked && m.HeightTiles == 48 && wr >= 0 && wr < 48 && c0 >= 0 && c1 < int16(m.WidthTiles) {
		tiles := m.Tiles
		off := ((int(c0) << 5) + (int(c0) << 4) + int(wr)) << 1
		for i := int16(0); i < cols; i++ {
			plane2DRowBuf[i] = (uint16(tiles[off]) << 8) | uint16(tiles[off+1])
			off += 96
		}
	} else {
		for i := int16(0); i < cols; i++ {
			plane2DRowBuf[i] = readMapTile48(m, c0+i, wr)
		}
	}
	rowY := uint16(wr & 31)
	dstX := uint16(c0 & 63)
	cnt := uint16(cols)
	if dstX+cnt <= 64 {
		scr.MapHLine(chibiten.PlaneA, plane2DRowBuf[:cnt], dstX, rowY, cnt)
		return
	}
	first := 64 - dstX
	scr.MapHLine(chibiten.PlaneA, plane2DRowBuf[:first], dstX, rowY, first)
	scr.MapHLine(chibiten.PlaneA, plane2DRowBuf[first:cnt], 0, rowY, cnt-first)
}

// resetPlayScroller2D initializes vertical camera bounds, resets the Plane B
// parallax scroller, synchronously streams the initial visible 2D Plane A
// window onto the 64x32 nametable, and syncs scroll registers immediately.
func (g *chibiTenshiGame) resetPlayScroller2D(scr *chibiten.Screen, m *tilemap.Map, desc *stageDesc) {
	if scr == nil || m == nil || desc == nil {
		plane2DValid = false
		return
	}
	maxCamX := m.WorldWidthPx() - chibiten.ScreenWidth
	if maxCamX < 0 {
		maxCamX = 0
	}
	maxCamY := m.WorldHeightPx() - chibiten.ScreenHeight
	if maxCamY < 0 {
		maxCamY = 0
	}
	g.maxCamY = maxCamY
	if g.camY < 0 {
		g.camY = 0
	} else if g.camY > maxCamY {
		g.camY = maxCamY
	}

	g.scroller.Reset(scr, maxCamX, g.camY, clampScrollYB(g.camY), desc.parallax)
	g.scroller.SetCamX(g.camX)

	col0, col1, row0, row1 := plane2DWindowBounds(m, g.camX, g.camY)
	for wc := col0; wc <= col1; wc++ {
		streamPlane2DCol(scr, m, wc, row0, row1)
	}
	plane2DCol0 = col0
	plane2DCol1 = col1
	plane2DRow0 = row0
	plane2DRow1 = row1
	plane2DPendKind = 0
	plane2DValid = true

	g.scroller.Sync(scr, nil, g.frame)
}

// catchUpPlane2DVisible streams any currently visible playfield rows or columns
// that have fallen outside [plane2DCol0..plane2DCol1] x [plane2DRow0..plane2DRow1]
// during sustained fast diagonal H+V scrolling. Kept out-of-line so syncPlayScroller2D
// stays small and register-resident on 68000.
func catchUpPlane2DVisible(scr *chibiten.Screen, m *tilemap.Map, camX, camY int16) bool {
	w := m.WorldWidthTiles()
	h := m.WorldHeightTiles()
	visCol0 := camX >> 3
	if visCol0 < 0 {
		visCol0 = 0
	}
	visCol1 := (camX + chibiten.ScreenWidth - 1) >> 3
	if visCol1 >= w {
		visCol1 = w - 1
	}
	visRow0 := (camY + 24) >> 3
	if visRow0 < 0 {
		visRow0 = 0
	}
	visRow1 := (camY + chibiten.ScreenHeight - 1) >> 3
	if visRow1 >= h {
		visRow1 = h - 1
	}
	streamed := false
	for visRow1 > plane2DRow1 {
		plane2DRow1++
		streamPlane2DRow(scr, m, plane2DRow1, plane2DCol0, plane2DCol1)
		if plane2DRow1-plane2DRow0+1 > 28 {
			plane2DRow0 = plane2DRow1 - 27
		}
		streamed = true
	}
	for visRow0 < plane2DRow0 {
		plane2DRow0--
		streamPlane2DRow(scr, m, plane2DRow0, plane2DCol0, plane2DCol1)
		if plane2DRow1-plane2DRow0+1 > 28 {
			plane2DRow1 = plane2DRow0 + 27
		}
		streamed = true
	}
	for visCol1 > plane2DCol1 {
		plane2DCol1++
		streamPlane2DCol(scr, m, plane2DCol1, plane2DRow0, plane2DRow1)
		if plane2DCol1-plane2DCol0+1 > 45 {
			plane2DCol0 = plane2DCol1 - 44
		}
		streamed = true
	}
	for visCol0 < plane2DCol0 {
		plane2DCol0--
		streamPlane2DCol(scr, m, plane2DCol0, plane2DRow0, plane2DRow1)
		if plane2DCol1-plane2DCol0+1 > 45 {
			plane2DCol1 = plane2DCol0 + 44
		}
		streamed = true
	}
	return streamed
}

// syncPlayScroller2D updates Plane A/B scroll registers and parallax bands,
// and incrementally streams incoming off-screen columns and rows on Plane A
// (or performs a bulk reload on large camera jumps).
func (g *chibiTenshiGame) syncPlayScroller2D(scr *chibiten.Screen, m *tilemap.Map) bool {
	g.scroller.SetCamX(g.camX)
	g.scroller.ScrollYA = g.camY
	g.scroller.ScrollYB = clampScrollYB(g.camY)
	g.scroller.Sync(scr, nil, g.frame)

	if m == nil {
		return false
	}

	wantCol0, wantCol1, wantRow0, wantRow1 := plane2DWindowBounds(m, g.camX, g.camY)
	if !plane2DValid || abs16(wantCol0-plane2DCol0) > 16 || abs16(wantRow0-plane2DRow0) > 16 {
		scr.BeginBulkLoad()
		for wc := wantCol0; wc <= wantCol1; wc++ {
			streamPlane2DCol(scr, m, wc, wantRow0, wantRow1)
		}
		scr.EndBulkLoad()
		plane2DCol0 = wantCol0
		plane2DCol1 = wantCol1
		plane2DRow0 = wantRow0
		plane2DRow1 = wantRow1
		plane2DPendKind = 0
		plane2DValid = true
		return true
	}

	// Finish any pending continuation of a split column or row first.
	streamed := false
	if plane2DPendKind == 1 {
		end := plane2DPendA + 14
		if end >= plane2DPendB {
			plane2DPendKind = 0
			streamPlane2DCol(scr, m, plane2DPendIdx, plane2DPendA, plane2DPendB)
		} else {
			streamPlane2DCol(scr, m, plane2DPendIdx, plane2DPendA, end)
			plane2DPendA = end + 1
		}
		streamed = true
	} else if plane2DPendKind == 2 {
		end := plane2DPendA + 14
		if end >= plane2DPendB || wantRow1 > plane2DRow1 || wantRow0 < plane2DRow0 ||
			wantCol1 > plane2DCol1+1 || wantCol0+1 < plane2DCol0 {
			plane2DPendKind = 0
			streamPlane2DRow(scr, m, plane2DPendIdx, plane2DPendA, plane2DPendB)
		} else {
			streamPlane2DRow(scr, m, plane2DPendIdx, plane2DPendA, end)
			plane2DPendA = end + 1
		}
		streamed = true
	}

	// Only run visible-edge catch-up when an axis has fallen >= 2 tiles behind the
	// buffered target window (e.g. sustained 4 px/f diagonal H+V scrolling).
	if plane2DPendKind == 0 &&
		(wantRow1 > plane2DRow1+1 || wantRow0+1 < plane2DRow0 || wantCol1 > plane2DCol1+1 || wantCol0+1 < plane2DCol0) {
		if catchUpPlane2DVisible(scr, m, g.camX, g.camY) {
			streamed = true
		}
	}
	if streamed {
		return true
	}

	// Stream off-screen lookahead at 15 cols/frame per row (3 frames) or 14 rows/frame
	// per col (2 frames), prioritizing vertical rows first so 1-row V lookahead never starves.
	if wantRow1 > plane2DRow1 {
		plane2DRow1++
		mid := plane2DCol0 + 14
		if mid < plane2DCol1 {
			streamPlane2DRow(scr, m, plane2DRow1, plane2DCol0, mid)
			plane2DPendKind = 2
			plane2DPendIdx = plane2DRow1
			plane2DPendA = mid + 1
			plane2DPendB = plane2DCol1
		} else {
			streamPlane2DRow(scr, m, plane2DRow1, plane2DCol0, plane2DCol1)
		}
		if plane2DRow1-plane2DRow0+1 > 28 {
			plane2DRow0 = plane2DRow1 - 27
		}
		return true
	}
	if wantRow0 < plane2DRow0 {
		plane2DRow0--
		mid := plane2DCol0 + 14
		if mid < plane2DCol1 {
			streamPlane2DRow(scr, m, plane2DRow0, plane2DCol0, mid)
			plane2DPendKind = 2
			plane2DPendIdx = plane2DRow0
			plane2DPendA = mid + 1
			plane2DPendB = plane2DCol1
		} else {
			streamPlane2DRow(scr, m, plane2DRow0, plane2DCol0, plane2DCol1)
		}
		if plane2DRow1-plane2DRow0+1 > 28 {
			plane2DRow1 = plane2DRow0 + 27
		}
		return true
	}
	if wantCol1 > plane2DCol1 {
		plane2DCol1++
		mid := plane2DRow0 + 12
		if mid < plane2DRow1 {
			streamPlane2DCol(scr, m, plane2DCol1, plane2DRow0, mid)
			plane2DPendKind = 1
			plane2DPendIdx = plane2DCol1
			plane2DPendA = mid + 1
			plane2DPendB = plane2DRow1
		} else {
			streamPlane2DCol(scr, m, plane2DCol1, plane2DRow0, plane2DRow1)
		}
		if plane2DCol1-plane2DCol0+1 > 45 {
			plane2DCol0 = plane2DCol1 - 44
		}
		return true
	}
	if wantCol0 < plane2DCol0 {
		plane2DCol0--
		mid := plane2DRow0 + 12
		if mid < plane2DRow1 {
			streamPlane2DCol(scr, m, plane2DCol0, plane2DRow0, mid)
			plane2DPendKind = 1
			plane2DPendIdx = plane2DCol0
			plane2DPendA = mid + 1
			plane2DPendB = plane2DRow1
		} else {
			streamPlane2DCol(scr, m, plane2DCol0, plane2DRow0, plane2DRow1)
		}
		if plane2DCol1-plane2DCol0+1 > 45 {
			plane2DCol1 = plane2DCol0 + 44
		}
		return true
	}
	return false
}
