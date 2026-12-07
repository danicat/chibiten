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

import "github.com/danicat/chibiten"

const (
	tileFontBase      uint16 = 1   // 39 glyphs (1..39)
	tilePlayerBase    uint16 = 40  // 24 tiles: 48x32 starfighter (32x32 + 16x32)
	tileDroneBase     uint16 = 64  // 16 tiles: 4-frame animated 16x16 Siphon Drone (64..79)
	tileEnemyBase     uint16 = 80  // 24 tiles: 48x32 enemy fighter (80..103)
	tileBulletPulse   uint16 = 104 // 2 tiles: 16x8 cyan plasma lance
	tileBulletSpread  uint16 = 106 // 1 tile: 8x8 gold diamond spread
	tileBulletHoming  uint16 = 107 // 2 tiles: 16x8 homing torpedo
	tileBulletOrbital uint16 = 109 // 1 tile: 8x8 spinning orbital orb
	tileBulletMega    uint16 = 110 // 8 tiles: 32x16 stolen Boss MEGA BEAM (110..117)
	tileBulletE       uint16 = 118 // 1 tile: 8x8 enemy plasma orb
	tileFlameBase     uint16 = 119 // 4 tiles: 2-frame animated 16x8 thruster flame (119..122)
	tileWallBase      uint16 = 123 // 2 tiles: armored trench side-wall (123..124)
	tileHorizonBase   uint16 = 125 // 2 tiles: glowing horizon transition (125..126)

	tileSkyBase    uint16 = 128 // up to 260 unique tiles from SKY.DAT (128..387)
	tileTrenchBase uint16 = 400 // 120 tiles: 20x6 right-half mirrored -> full 320x48 single-VP 3D trench (400..519)
	tileExpBase    uint16 = 528 // 64 tiles: 4-frame animated 32x32 fireball explosions (528..591)
	tileLogoBase   uint16 = 600 // up to 160 unique tiles from LOGO.DAT (600..759)
	tileBossBase   uint16 = 768 // 192 tiles: 128x96 Dreadnought Boss (4x3 32x32 sprites, 768..959)

	tileGunshipBase  uint16 = 960  // 16 tiles: 32x32 Heavy Spread Gunship (960..975)
	tileSeekerBase   uint16 = 976  // 8 tiles: 2-frame 16x16 Spinning Hunter-Seeker (976..983)
	tileCarrierBase  uint16 = 984  // 16 tiles: 32x32 Armored Shield Carrier (984..999)
	tileStrikerBase  uint16 = 1000 // 8 tiles: 32x16 Sleek Railgun Striker (1000..1007)
	tileAsteroidBase uint16 = 1008 // 16 tiles: 32x32 Tumbling Space Asteroid (1008..1023)
	tilePickupBase   uint16 = 1024 // 8 tiles: 2-frame 16x16 Power-Up / Shield Orb (1024..1031)

	fontGlyphCount   = 39
	trenchCols       = 20 // 160 px right half, HFlip-mirrored left -> FULL 320 px single vanishing point!
	trenchRows       = 6  // 48 px perspective floor (rows 20..25)
	trenchTileCount  = trenchCols * trenchRows
	trenchFrameBytes = trenchTileCount * 32 // 3,840 B per frame (fits in single NTSC VBlank DMA!)
	trenchFrameCount = 8
)

// Track last streamed trench/vortex half-frame and palette state so VBlank DMA
// stays under 2 KB/frame and CRAM only flushes when colors actually change.
var (
	lastTrenchKey     uint16 = 0xFFFF
	lastBackdropAlert bool
)

// Bold 6x6 arcade bitmap font rows (bits 5..0) for 0..9, A..Z, ':', '-', '!'.
// Rendered at (1..6, 1..6) inside each 8x8 tile with a full 8-neighbor dark outline
// and two-tone arcade bevel shading so text pops cleanly over busy backgrounds.
var fontGlyphs = [fontGlyphCount][6]uint8{
	// 0..9
	{0x1E, 0x33, 0x33, 0x33, 0x33, 0x1E}, // 0
	{0x0C, 0x1C, 0x0C, 0x0C, 0x0C, 0x3F}, // 1
	{0x1E, 0x33, 0x06, 0x1C, 0x30, 0x3F}, // 2
	{0x3E, 0x03, 0x1E, 0x03, 0x33, 0x1E}, // 3
	{0x06, 0x0E, 0x1E, 0x36, 0x3F, 0x06}, // 4
	{0x3F, 0x30, 0x3E, 0x03, 0x33, 0x1E}, // 5
	{0x1E, 0x30, 0x3E, 0x33, 0x33, 0x1E}, // 6
	{0x3F, 0x03, 0x06, 0x0C, 0x0C, 0x0C}, // 7
	{0x1E, 0x33, 0x1E, 0x33, 0x33, 0x1E}, // 8
	{0x1E, 0x33, 0x33, 0x1F, 0x03, 0x1E}, // 9
	// A..Z
	{0x1E, 0x33, 0x33, 0x3F, 0x33, 0x33}, // A
	{0x3E, 0x33, 0x3E, 0x33, 0x33, 0x3E}, // B
	{0x1E, 0x33, 0x30, 0x30, 0x33, 0x1E}, // C
	{0x3C, 0x36, 0x33, 0x33, 0x36, 0x3C}, // D
	{0x3F, 0x30, 0x3E, 0x30, 0x30, 0x3F}, // E
	{0x3F, 0x30, 0x3E, 0x30, 0x30, 0x30}, // F
	{0x1E, 0x30, 0x37, 0x33, 0x33, 0x1E}, // G
	{0x33, 0x33, 0x3F, 0x33, 0x33, 0x33}, // H
	{0x3F, 0x0C, 0x0C, 0x0C, 0x0C, 0x3F}, // I
	{0x0F, 0x06, 0x06, 0x36, 0x36, 0x1C}, // J
	{0x33, 0x36, 0x3C, 0x36, 0x33, 0x33}, // K
	{0x30, 0x30, 0x30, 0x30, 0x30, 0x3F}, // L
	{0x33, 0x3F, 0x3F, 0x33, 0x33, 0x33}, // M
	{0x33, 0x3B, 0x3F, 0x37, 0x33, 0x33}, // N
	{0x1E, 0x33, 0x33, 0x33, 0x33, 0x1E}, // O
	{0x3E, 0x33, 0x3E, 0x30, 0x30, 0x30}, // P
	{0x1E, 0x33, 0x33, 0x37, 0x36, 0x1D}, // Q
	{0x3E, 0x33, 0x3E, 0x36, 0x33, 0x33}, // R
	{0x1F, 0x30, 0x1E, 0x03, 0x03, 0x3E}, // S
	{0x3F, 0x0C, 0x0C, 0x0C, 0x0C, 0x0C}, // T
	{0x33, 0x33, 0x33, 0x33, 0x33, 0x1E}, // U
	{0x33, 0x33, 0x33, 0x33, 0x1E, 0x0C}, // V
	{0x33, 0x33, 0x33, 0x3F, 0x3F, 0x33}, // W
	{0x33, 0x1E, 0x0C, 0x0C, 0x1E, 0x33}, // X
	{0x33, 0x33, 0x1E, 0x0C, 0x0C, 0x0C}, // Y
	{0x3F, 0x06, 0x0C, 0x18, 0x30, 0x3F}, // Z
	// ':', '-', '!'
	{0x00, 0x0C, 0x0C, 0x00, 0x0C, 0x0C}, // :
	{0x00, 0x00, 0x3E, 0x00, 0x00, 0x00}, // -
	{0x0C, 0x0C, 0x0C, 0x0C, 0x00, 0x0C}, // !
}

var (
	strPressStart = [11]byte{'P', 'R', 'E', 'S', 'S', ' ', 'S', 'T', 'A', 'R', 'T'}
	strHighScores = [11]byte{'H', 'I', 'G', 'H', ' ', 'S', 'C', 'O', 'R', 'E', 'S'}
	strWarning    = [20]byte{'W', 'A', 'R', 'N', 'I', 'N', 'G', '!', ' ', 'D', 'R', 'E', 'A', 'D', 'N', 'O', 'U', 'G', 'H', 'T'}
	strVictory    = [15]byte{'M', 'I', 'S', 'S', 'I', 'O', 'N', ' ', 'C', 'L', 'E', 'A', 'R', '!', '!'}
	strGameOver   = [9]byte{'G', 'A', 'M', 'E', ' ', 'O', 'V', 'E', 'R'}
	strScoreSaved = [14]byte{'B', 'U', 'R', 'A', 'M', ' ', 'S', 'A', 'V', 'E', 'D', '!', ' ', ' '}
	strScore      = [4]byte{'S', 'C', 'R', ':'}
	strWpn        = [4]byte{'W', 'P', 'N', ':'}
	strShd        = [3]byte{'S', 'H', ':'}
	strLiv        = [3]byte{'L', 'V', ':'}
	strBoss       = [5]byte{'B', 'O', 'S', 'S', ':'}
	strWpnPulse   = [6]byte{'P', 'U', 'L', 'S', 'E', ' '}
	strWpnSpread  = [6]byte{'S', 'P', 'R', 'E', 'A', 'D'}
	strWpnHoming  = [6]byte{'H', 'O', 'M', 'I', 'N', 'G'}
	strWpnOrbital = [6]byte{'O', 'R', 'B', 'I', 'T', ' '}
	strWpnMega    = [6]byte{'M', 'E', 'G', 'A', ' ', ' '}
)

func (g *aetherGame) initVDP(screen *chibiten.Screen) {
	if g.vdpInit {
		return
	}
	g.vdpInit = true

	// Load full 4x16 RGB333 palettes quantized from 16-bit source art.
	for p := uint8(0); p < 4; p++ {
		for c := uint8(0); c < 16; c++ {
			rgb := artPalettes[p][c]
			screen.SetPaletteColor(p, c, rgb[0], rgb[1], rgb[2])
		}
	}
	screen.SetBackdrop(0, 0)

	screen.BeginBulkLoad()
	loadOutlinedFont(screen)
	loadDiscArtTiles(screen, g)
	loadFXTiles(screen)
	screen.EndBulkLoad()
}

func loadDiscArtTiles(screen *chibiten.Screen, g *aetherGame) {
	if len(g.heroData) >= 24*32 {
		screen.LoadTilesBulk(tilePlayerBase, g.heroData[:24*32])
	}
	if len(g.enemyData) >= 24*32 {
		screen.LoadTilesBulk(tileEnemyBase, g.enemyData[:24*32])
	}
	if len(g.bossData) >= 192*32 {
		screen.LoadTilesBulk(tileBossBase, g.bossData[:192*32])
	}
	if len(g.skyData) >= 8 {
		cols := readBE16(g.skyData, 0)
		rows := readBE16(g.skyData, 2)
		nTiles := readBE16(g.skyData, 4)
		tileOff := 8 + int(cols)*int(rows)*2
		tileBytes := int(nTiles) * 32
		if tileOff+tileBytes <= len(g.skyData) && tileBytes > 0 {
			screen.LoadTilesBulk(tileSkyBase, g.skyData[tileOff:tileOff+tileBytes])
		}
	}
	if len(g.logoData) >= 8 {
		cols := readBE16(g.logoData, 0)
		rows := readBE16(g.logoData, 2)
		nTiles := readBE16(g.logoData, 4)
		tileOff := 8 + int(cols)*int(rows)*2
		tileBytes := int(nTiles) * 32
		if tileOff+tileBytes <= len(g.logoData) && tileBytes > 0 {
			screen.LoadTilesBulk(tileLogoBase, g.logoData[tileOff:tileOff+tileBytes])
		}
	}
}

func readBE16(s string, off int) uint16 {
	return uint16(s[off])<<8 | uint16(s[off+1])
}

func (g *aetherGame) Draw(screen *chibiten.Screen) {
	g.initIfNeeded()
	g.initVDP(screen)

	if g.planeDirty {
		g.planeDirty = false
		g.rebuildPlanes(screen)
	}
	if g.state == stateTitle && (g.frame&31) == 0 {
		g.hudDirty = true
	}
	if g.hudDirty {
		g.hudDirty = false
		g.drawHUD(screen)
	}

	// Live CRAM palette cycling for Sega CD visual polish:
	// - Boss reactor core pulses bright gold/white during Boss fight.
	// - Red-alert horizon glow flashes during Boss Warning.
	g.updatePaletteEffects(screen)

	// Stream pre-baked 8-frame 3D perspective trench or 360-degree ASIC Boss vortex
	// directly from zero-WRAM disc.Arena (Word RAM) -> VRAM via QueueTileDMA32 (0% Main-68K CPU!).
	g.streamTrenchFrame(screen)

	// Screen shake on explosions/impacts.
	var shakeX, shakeY int16
	if g.shakeTimer > 0 {
		if (g.frame & 1) == 0 {
			shakeX = 2
			shakeY = -1
		} else {
			shakeX = -2
			shakeY = 1
		}
	}

	// Cohesive multi-layer parallax (ZERO sliced planets!):
	// - Plane A: HUD / Title Logo (subtle raster shimmer on Title entrance!)
	// - Plane B rows 0..15: Entire ringed-planet nebula scrolls as ONE unbroken cohesive layer.
	// - Plane B rows 16..19: Atmospheric horizon with subtle parallax drift.
	// - Plane B rows 20..24: Anchored single-vanishing-point 3D Silpheed trench floor.
	// - Plane B rows 25..27: Fast-scrolling near armored deck rim.
	screen.SetScroll(chibiten.PlaneA, shakeX, shakeY)
	screen.SetScroll(chibiten.PlaneB, 0, shakeY)
	skyScroll := (g.scrollA >> 2) + shakeX
	screen.SetHScrollStripRange(chibiten.PlaneB, 0, 15, skyScroll)
	screen.SetHScrollStripRange(chibiten.PlaneB, 16, 17, (g.scrollA>>1)+shakeX)
	screen.SetHScrollStripRange(chibiten.PlaneB, 18, 19, g.scrollA+shakeX)
	screen.SetHScrollStripRange(chibiten.PlaneB, 20, 25, shakeX)
	screen.SetHScrollStripRange(chibiten.PlaneB, 26, 27, (g.scrollB*2)+shakeX)

	g.renderSprites(screen)
}

func (g *aetherGame) updatePaletteEffects(screen *chibiten.Screen) {
	// Pulse Palette 2's golden reactor highlights only during the Boss fight.
	if g.state == stateBoss && (g.frame&3) == 0 {
		phase := (g.frame >> 2) & 7
		if phase >= 4 {
			phase = 7 - phase
		}
		gr := uint8(4 + phase)
		if gr > 7 {
			gr = 7
		}
		screen.SetPaletteColor(2, 14, 7, gr, uint8(phase))
		screen.SetPaletteColor(2, 15, 7, 7, uint8(3+phase))
	}

	// Boss Warning red-alert backdrop pulse (only write CRAM when state flips).
	alert := g.state == stateBossWarning && (g.frame&8) == 0
	if alert != lastBackdropAlert {
		lastBackdropAlert = alert
		if alert {
			screen.SetPaletteColor(0, 0, 3, 0, 0)
		} else {
			screen.SetPaletteColor(0, 0, 0, 0, 1)
		}
	}
}

// streamTrenchFrame streams the active pre-baked 3D trench or 360-degree ASIC Boss
// vortex frame directly from Word RAM (disc.Arena) to VRAM via QueueTileDMA32.
// Splits each 120-tile (3,840 B) frame into two 60-tile (1,920 B) halves across
// alternating VBlanks so VBlank DMA stays well below 30% of the NTSC budget -> locked 60 FPS!
func (g *aetherGame) streamTrenchFrame(screen *chibiten.Screen) {
	isVortex := g.state == stateBossWarning || g.state == stateBoss
	var src string
	var frameIdx uint32
	if isVortex && len(g.vortexData) >= trenchFrameCount*trenchFrameBytes {
		src = g.vortexData
		if g.state == stateBossWarning {
			frameIdx = (g.frame >> 1) & 7
		} else {
			frameIdx = (g.frame >> 2) & 7
		}
	} else if len(g.trenchData) >= trenchFrameCount*trenchFrameBytes {
		src = g.trenchData
		frameIdx = (g.frame >> 1) & 7
	} else {
		return
	}

	const halfTiles = trenchTileCount / 2 // 60 tiles = 1,920 B per VBlank!
	const halfBytes = halfTiles * 32
	half := uint32(g.frame & 1) // 0 = top 3 rows, 1 = bottom 3 rows

	key := uint16(frameIdx<<1) | uint16(half)
	if isVortex {
		key |= 0x0100
	}
	if key == lastTrenchKey {
		return
	}
	lastTrenchKey = key

	dstTile := tileTrenchBase + uint16(half*halfTiles)
	byteOff := frameIdx*trenchFrameBytes + half*halfBytes
	screen.QueueTileDMA32(dstTile, src, byteOff, halfTiles)
}

func (g *aetherGame) rebuildPlanes(screen *chibiten.Screen) {
	screen.BeginBulkLoad()
	for y := uint8(0); y < 28; y++ {
		for x := uint8(0); x < 40; x++ {
			screen.SetTile(chibiten.PlaneA, x, y, 0, 0, false, false, false)
		}
	}

	// Plane B rows 0..15: SEAMLESS 512px Deep-Space Nebula & Ringed Planet (SKY.DAT).
	// Cols 0..31 draw normal; cols 32..63 mirror with HFlip=true so the diagonal nebula
	// wraps seamlessly with ZERO vertical cliff seams!
	if len(g.skyData) >= 8 {
		cols := int(readBE16(g.skyData, 0))
		rows := int(readBE16(g.skyData, 2))
		if cols > 0 && rows > 0 && 8+cols*rows*2 <= len(g.skyData) {
			for y := 0; y < 16 && y < rows; y++ {
				for x := 0; x < 64; x++ {
					hFlip := x >= cols
					srcX := x % cols
					if hFlip {
						srcX = cols - 1 - srcX
					}
					id := readBE16(g.skyData, 8+(y*cols+srcX)*2)
					tile := uint16(0)
					if id > 0 {
						tile = tileSkyBase + id - 1
					}
					screen.SetTile(chibiten.PlaneB, uint8(x), uint8(y), tile, 0, hFlip, false, false)
				}
			}
		}
	}

	// Plane B rows 16..19: Glowing horizon seam + distant trench rim.
	for x := uint8(0); x < 64; x++ {
		screen.SetTile(chibiten.PlaneB, x, 16, tileHorizonBase, 0, false, false, false)
		screen.SetTile(chibiten.PlaneB, x, 17, tileHorizonBase+1, 0, false, false, false)
		screen.SetTile(chibiten.PlaneB, x, 18, tileWallBase, 0, false, false, false)
		screen.SetTile(chibiten.PlaneB, x, 19, tileHorizonBase+1, 0, false, false, false)
	}

	// Plane B rows 20..25: FULL 320px Edge-to-Edge Single-Vanishing-Point 3D Silpheed Trench!
	// - cols 0..19  : Left half of 3D floor (HFlip=true mirror of right half -> ONE vanishing point!)
	// - cols 20..39 : Right half of 3D floor (normal)
	for y := uint8(0); y < trenchRows; y++ {
		rowY := 20 + y
		for x := uint8(0); x < 64; x++ {
			switch {
			case x < 20:
				srcCol := uint16(19 - x) // 19 down to 0
				tile := tileTrenchBase + uint16(y)*trenchCols + srcCol
				screen.SetTile(chibiten.PlaneB, x, rowY, tile, 0, true, false, false)
			case x < 40:
				srcCol := uint16(x - 20) // 0 up to 19
				tile := tileTrenchBase + uint16(y)*trenchCols + srcCol
				screen.SetTile(chibiten.PlaneB, x, rowY, tile, 0, false, false, false)
			default:
				screen.SetTile(chibiten.PlaneB, x, rowY, tileWallBase+uint16(x&1), 0, true, false, false)
			}
		}
	}

	// Plane B rows 26..27: Fast-scrolling near armored deck rim.
	for x := uint8(0); x < 64; x++ {
		screen.SetTile(chibiten.PlaneB, x, 26, tileHorizonBase+1, 0, false, false, false)
		screen.SetTile(chibiten.PlaneB, x, 27, tileWallBase+uint16(x&1), 0, false, false, false)
	}

	// Draw static Plane A elements once during blanked bulk load so live drawHUD
	// updates only touch ~15 changing cells (zero VBlank spill!).
	switch g.state {
	case stateTitle:
		if len(g.logoData) >= 8 {
			cols := int(readBE16(g.logoData, 0))
			rows := int(readBE16(g.logoData, 2))
			if cols > 0 && rows > 0 && 8+cols*rows*2 <= len(g.logoData) {
				startX := uint8((40 - cols) / 2)
				for y := 0; y < rows; y++ {
					for x := 0; x < cols; x++ {
						id := readBE16(g.logoData, 8+(y*cols+x)*2)
						if id > 0 {
							screen.SetTile(chibiten.PlaneA, startX+uint8(x), 1+uint8(y), tileLogoBase+id-1, 3, false, false, true)
						}
					}
				}
			}
		}
		drawText(screen, 14, 13, strHighScores[:], 1)
		for i := 0; i < maxHighScores; i++ {
			row := uint8(15 + i)
			drawDigit(screen, 11, row, uint8(i+1), 3)
			drawChar(screen, 12, row, ':', 3)
			drawText(screen, 14, row, g.highScores[i].name[:], 1)
			drawNumber6(screen, 19, row, g.highScores[i].score, 3)
		}

	case stateStage1, stateBossWarning, stateBoss:
		drawText(screen, 1, 0, strScore[:], 1)
		drawText(screen, 12, 0, strWpn[:], 1)
		drawText(screen, 26, 0, strShd[:], 1)
		drawText(screen, 32, 0, strLiv[:], 1)
		if g.state == stateBossWarning {
			drawText(screen, 10, 11, strWarning[:], 3)
		} else if g.state == stateBoss {
			drawText(screen, 1, 1, strBoss[:], 2)
		}
	}

	g.drawHUD(screen)
	screen.EndBulkLoad()
}

func (g *aetherGame) drawHUD(screen *chibiten.Screen) {
	switch g.state {
	case stateTitle:
		if (g.frame&32) == 0 {
			drawText(screen, 14, 11, strPressStart[:], 3)
		} else {
			clearText(screen, 14, 11, len(strPressStart))
		}

	case stateStage1, stateBossWarning, stateBoss:
		drawNumber6(screen, 5, 0, g.score, 3)
		switch g.weapon {
		case weaponPulse:
			drawText(screen, 16, 0, strWpnPulse[:], 3)
		case weaponSpread:
			drawText(screen, 16, 0, strWpnSpread[:], 3)
		case weaponHoming:
			drawText(screen, 16, 0, strWpnHoming[:], 3)
		case weaponOrbital:
			drawText(screen, 16, 0, strWpnOrbital[:], 3)
		case weaponMegaBeam:
			drawText(screen, 16, 0, strWpnMega[:], 3)
		}
		drawDigit(screen, 23, 0, g.weaponLevel, 1)
		drawDigit(screen, 29, 0, g.shield, 3)
		drawDigit(screen, 35, 0, g.lives, 3)
		if g.state == stateStage1 {
			drawChar(screen, 37, 0, 'W', 1)
			drawDigit(screen, 38, 0, g.wave, 3)
			if g.combo > 1 {
				drawChar(screen, 1, 1, 'X', 3)
				drawDigit(screen, 2, 1, uint8(g.combo), 3)
			} else {
				clearText(screen, 1, 1, 2)
			}
		}

		if g.state == stateBoss && g.boss.active {
			drawNumber6(screen, 6, 1, uint32(g.boss.coreHP), 3)
		}

	case stateVictory:
		drawText(screen, 12, 10, strVictory[:], 3)
		drawText(screen, 13, 12, strScore[:], 1)
		drawNumber6(screen, 18, 12, g.score, 3)
		if g.sramSaved {
			drawText(screen, 13, 14, strScoreSaved[:], 1)
		}

	case stateGameOver:
		drawText(screen, 15, 10, strGameOver[:], 2)
		drawText(screen, 13, 12, strScore[:], 1)
		drawNumber6(screen, 18, 12, g.score, 3)
		if g.sramSaved {
			drawText(screen, 13, 14, strScoreSaved[:], 1)
		}
	}
}

func (g *aetherGame) renderSprites(screen *chibiten.Screen) {
	screen.ClearSprites()

	droneFrame := uint16((g.frame >> 2) & 3)
	flameFrame := uint16((g.frame >> 1) & 1)

	if g.state == stateTitle {
		bob := int16((g.frame >> 2) & 15)
		if bob >= 8 {
			bob = 15 - bob
		}
		bobY := int16(96) + bob
		// Animated afterburner flame + 48x32 Hero Starfighter + 4-frame spinning Siphon Drone.
		screen.AddSprite(10, bobY+12, tileFlameBase+flameFrame*2, 2, 1, 3, false, false, true)
		drawMulti48x32(screen, 24, bobY, tilePlayerBase, 1, false)
		screen.AddSprite(12, bobY+6, tileDroneBase+droneFrame*4, 2, 2, 1, false, false, true)
		return
	}

	if g.state == stateVictory || g.state == stateGameOver {
		return
	}

	// Player starfighter (48x32) with animated thruster flame & banking tilt!
	if g.invulnTimer == 0 || (g.invulnTimer&4) == 0 {
		bankY := int16(g.playerBank) * 2
		screen.AddSprite(g.playerX-30, g.playerY+4+bankY, tileFlameBase+flameFrame*2, 2, 1, 3, false, false, true)
		drawMulti48x32(screen, g.playerX-16, g.playerY-8+bankY, tilePlayerBase, 1, g.playerBank > 0)
	}

	// 4-frame rotating Siphon Drone (16x16) + glowing energy tether when launched/latched!
	dronePal := uint8(1)
	if g.drone.state == droneLatched || g.drone.state == droneLatchedBoss {
		dronePal = 3
	}
	screen.AddSprite(g.drone.x-4, g.drone.y-4, tileDroneBase+droneFrame*4, 2, 2, dronePal, false, false, true)
	if g.drone.state != droneDocked {
		// Draw 2 energy tether orbs linking player ship to active Siphon Drone.
		midX := (g.playerX + g.drone.x) >> 1
		midY := (g.playerY + g.drone.y) >> 1
		screen.AddSprite(midX, midY, tileBulletOrbital, 1, 1, 3, false, false, true)
	}

	// Enemies — distinct silhouettes per enemy class + hit-flash + charge glow!
	for i := 0; i < maxEnemies; i++ {
		if !g.enemies[i].active {
			continue
		}
		e := &g.enemies[i]
		ePal := uint8(2)
		switch e.kind {
		case enemySpreadTurret:
			ePal = 3 // Gold/Crimson -> steals SPREAD
		case enemyHomingDrone:
			ePal = 1 // Cobalt/Cyan -> steals HOMING
		case enemyShieldCarrier:
			if (g.frame & 4) == 0 {
				ePal = 1
			} else {
				ePal = 3
			}
		case enemyRailStriker:
			ePal = 2
			if e.chargeTimer > 0 && (g.frame&2) == 0 {
				ePal = 3
			}
		case enemyAsteroid:
			ePal = 0
		}
		if e.hitFlash > 0 {
			ePal = 3
		}

		switch e.kind {
		case enemySpreadTurret:
			screen.AddSprite(e.x+24, e.y+4, tileFlameBase+flameFrame*2, 2, 1, 3, true, false, true)
			screen.AddSprite(e.x-8, e.y-8, tileGunshipBase, 4, 4, ePal, false, false, true)
		case enemyHomingDrone:
			seekerFrame := uint16((g.frame >> 2) & 1)
			screen.AddSprite(e.x, e.y, tileSeekerBase+seekerFrame*4, 2, 2, ePal, false, false, true)
		case enemyShieldCarrier:
			screen.AddSprite(e.x+24, e.y+4, tileFlameBase+flameFrame*2, 2, 1, 1, true, false, true)
			screen.AddSprite(e.x-8, e.y-8, tileCarrierBase, 4, 4, ePal, false, false, true)
		case enemyRailStriker:
			screen.AddSprite(e.x+24, e.y+4, tileFlameBase+flameFrame*2, 2, 1, 3, true, false, true)
			screen.AddSprite(e.x-8, e.y, tileStrikerBase, 4, 2, ePal, false, false, true)
			if e.chargeTimer > 0 && (g.frame&2) == 0 {
				screen.AddSprite(e.x-12, e.y+4, tileBulletOrbital, 1, 1, 3, false, false, true)
			}
		case enemyAsteroid:
			hFlip := (e.phase & 16) != 0
			vFlip := (e.phase & 32) != 0
			screen.AddSprite(e.x-8, e.y-8, tileAsteroidBase, 4, 4, ePal, hFlip, vFlip, true)
		default:
			// enemyInterceptor: 48x32 fighter from ENEMY.DAT
			screen.AddSprite(e.x+30, e.y+4, tileFlameBase+flameFrame*2, 2, 1, 3, true, false, true)
			drawMulti48x32(screen, e.x-16, e.y-8, tileEnemyBase, ePal, false)
		}
	}

	// Collectible Power-Up & Shield Orbs!
	pickupFrame := uint16((g.frame >> 3) & 1)
	for i := 0; i < maxPickups; i++ {
		p := &g.pickups[i]
		if !p.active {
			continue
		}
		pPal := uint8(3)
		if p.kind == pickupShield {
			pPal = 1
		}
		bob := int16(sin16[(g.frame>>2)&15] >> 2)
		screen.AddSprite(p.x, p.y+bob, tilePickupBase+pickupFrame*4, 2, 2, pPal, false, false, true)
	}

	// Massive 128x96 Dreadnought Boss (4x3 grid of 32x32 hardware sprites = 12 sprites!).
	if g.boss.active {
		bossPal := uint8(2)
		if g.boss.hitFlash > 0 && (g.boss.hitFlash&2) != 0 {
			bossPal = 3
		}
		originX := g.boss.x - 40
		originY := g.boss.y - 40
		idx := uint16(0)
		for sy := int16(0); sy < 3; sy++ {
			for sx := int16(0); sx < 4; sx++ {
				screen.AddSprite(originX+sx*32, originY+sy*32, tileBossBase+idx*16, 4, 4, bossPal, false, false, true)
				idx++
			}
		}
	}

	// Player bullets — distinct 16-bit sprites for all 5 weapons!
	for i := 0; i < maxPlayerBullets; i++ {
		b := &g.pBullets[i]
		if !b.active {
			continue
		}
		switch WeaponKind(b.kind) {
		case weaponSpread:
			screen.AddSprite(b.x, b.y, tileBulletSpread, 1, 1, 3, false, false, true)
		case weaponHoming:
			screen.AddSprite(b.x, b.y, tileBulletHoming, 2, 1, 1, false, false, true)
		case weaponOrbital:
			screen.AddSprite(b.x, b.y, tileBulletOrbital, 1, 1, 3, false, false, true)
		case weaponMegaBeam:
			screen.AddSprite(b.x, b.y-4, tileBulletMega, 4, 2, 3, false, false, true)
		default:
			screen.AddSprite(b.x, b.y, tileBulletPulse, 2, 1, 1, false, false, true)
		}
	}

	// Enemy bullets (8x8 glowing plasma orbs).
	for i := 0; i < maxEnemyBullets; i++ {
		if !g.eBullets[i].active {
			continue
		}
		screen.AddSprite(g.eBullets[i].x, g.eBullets[i].y, tileBulletE, 1, 1, 3, false, false, true)
	}

	// 4-frame animated 32x32 fiery explosions!
	for i := 0; i < maxExplosions; i++ {
		if !g.explosions[i].active {
			continue
		}
		expFrame := uint16(0)
		t := g.explosions[i].timer
		switch {
		case t > 14:
			expFrame = 0
		case t > 9:
			expFrame = 1
		case t > 4:
			expFrame = 2
		default:
			expFrame = 3
		}
		screen.AddSprite(g.explosions[i].x-8, g.explosions[i].y-8, tileExpBase+expFrame*16, 4, 4, 3, false, false, true)
	}
}

func drawMulti48x32(screen *chibiten.Screen, x, y int16, baseTile uint16, pal uint8, vFlip bool) {
	screen.AddSprite(x, y, baseTile, 4, 4, pal, false, vFlip, true)
	screen.AddSprite(x+32, y, baseTile+16, 2, 4, pal, false, vFlip, true)
}

func glyphIndex(ch byte) int {
	if ch >= '0' && ch <= '9' {
		return int(ch - '0')
	}
	if ch >= 'A' && ch <= 'Z' {
		return 10 + int(ch-'A')
	}
	switch ch {
	case ':':
		return 36
	case '-':
		return 37
	case '!':
		return 38
	default:
		return -1
	}
}

func drawChar(screen *chibiten.Screen, x, y uint8, ch byte, pal uint8) {
	idx := glyphIndex(ch)
	if idx < 0 {
		screen.SetTile(chibiten.PlaneA, x, y, 0, 0, false, false, false)
		return
	}
	screen.SetTile(chibiten.PlaneA, x, y, tileFontBase+uint16(idx), pal, false, false, true)
}

func drawText(screen *chibiten.Screen, x, y uint8, s []byte, pal uint8) {
	for i := 0; i < len(s); i++ {
		drawChar(screen, x+uint8(i), y, s[i], pal)
	}
}

func clearText(screen *chibiten.Screen, x, y uint8, n int) {
	for i := 0; i < n; i++ {
		screen.SetTile(chibiten.PlaneA, x+uint8(i), y, 0, 0, false, false, false)
	}
}

func drawDigit(screen *chibiten.Screen, x, y uint8, d uint8, pal uint8) {
	if d > 9 {
		d = 9
	}
	drawChar(screen, x, y, '0'+d, pal)
}

func drawNumber6(screen *chibiten.Screen, x, y uint8, v uint32, pal uint8) {
	if v > 999999 {
		v = 999999
	}
	var buf [6]byte
	pows := [6]uint32{100000, 10000, 1000, 100, 10, 1}
	for i := 0; i < 6; i++ {
		p := pows[i]
		d := byte('0')
		for v >= p {
			v -= p
			d++
		}
		buf[i] = d
	}
	drawText(screen, x, y, buf[:], pal)
}

func loadOutlinedFont(screen *chibiten.Screen) {
	var tile [32]byte
	for g := 0; g < fontGlyphCount; g++ {
		for i := 0; i < 32; i++ {
			tile[i] = 0
		}
		// Pass 1: 8-neighbor dark outline (color 1) around every glyph pixel.
		for row := 0; row < 6; row++ {
			bits := fontGlyphs[g][row]
			for col := 0; col < 6; col++ {
				if (bits & uint8(1<<uint(5-col))) == 0 {
					continue
				}
				cx := col + 1
				cy := row + 1
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						setTilePixel(&tile, cx+dx, cy+dy, 1)
					}
				}
			}
		}
		// Pass 2: Two-tone arcade bevel fill (color 15 top half, color 14 bottom half).
		for row := 0; row < 6; row++ {
			bits := fontGlyphs[g][row]
			fillCol := uint8(15)
			if row >= 3 {
				fillCol = 14
			}
			for col := 0; col < 6; col++ {
				if (bits & uint8(1<<uint(5-col))) != 0 {
					setTilePixel(&tile, col+1, row+1, fillCol)
				}
			}
		}
		screen.LoadTile(tileFontBase+uint16(g), tile)
	}
}

// loadFXTiles builds 4-frame spinning Siphon Drone, 5 distinct weapon projectiles,
// 2-frame thruster flames, 4-frame expanding 32x32 fireball explosions, trench walls, and horizon.
func loadFXTiles(screen *chibiten.Screen) {
	// 1. 4-frame rotating Siphon Drone (16x16 = 4 tiles per frame).
	for f := 0; f < 4; f++ {
		var drone [4][32]byte
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				dx := x - 8
				dy := y - 8
				d2 := dx*dx + dy*dy
				var c uint8
				switch {
				case d2 <= 8:
					c = 15
				case d2 <= 20:
					c = 13
				case d2 <= 38:
					// Rotating orbital notches on the metallic ring.
					rot := ((x + y + f*2) & 3)
					if rot == 0 {
						c = 14
					} else {
						c = 7
					}
				case d2 <= 52:
					c = 2
				}
				if c != 0 {
					tIdx := (x/8)*2 + (y / 8)
					setTilePixel(&drone[tIdx], x&7, y&7, c)
				}
			}
		}
		for i := 0; i < 4; i++ {
			screen.LoadTile(tileDroneBase+uint16(f*4+i), drone[i])
		}
	}

	// 2. Weapon 0: PULSE plasma lance (16x8 = 2 tiles, sleek tapered cyan beam).
	var pBolt [2][32]byte
	for x := 0; x < 16; x++ {
		tIdx := x / 8
		lx := x & 7
		if x >= 2 && x <= 14 {
			setTilePixel(&pBolt[tIdx], lx, 2, 10)
			setTilePixel(&pBolt[tIdx], lx, 5, 10)
		}
		setTilePixel(&pBolt[tIdx], lx, 3, 15)
		setTilePixel(&pBolt[tIdx], lx, 4, 15)
	}
	screen.LoadTile(tileBulletPulse, pBolt[0])
	screen.LoadTile(tileBulletPulse+1, pBolt[1])

	// 3. Weapon 1: SPREAD diamond star (8x8 = 1 tile).
	var sBolt [32]byte
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			d := abs16(int16(x-3)) + abs16(int16(y-3))
			if d <= 1 {
				setTilePixel(&sBolt, x, y, 15)
			} else if d == 2 {
				setTilePixel(&sBolt, x, y, 12)
			} else if d == 3 {
				setTilePixel(&sBolt, x, y, 7)
			}
		}
	}
	screen.LoadTile(tileBulletSpread, sBolt)

	// 4. Weapon 2: HOMING plasma torpedo (16x8 = 2 tiles, pointed nose + tail).
	var hBolt [2][32]byte
	for x := 0; x < 16; x++ {
		tIdx := x / 8
		lx := x & 7
		if x < 5 {
			setTilePixel(&hBolt[tIdx], lx, 3, 11)
			setTilePixel(&hBolt[tIdx], lx, 4, 11)
		} else if x < 13 {
			setTilePixel(&hBolt[tIdx], lx, 1, 7)
			setTilePixel(&hBolt[tIdx], lx, 2, 13)
			setTilePixel(&hBolt[tIdx], lx, 3, 15)
			setTilePixel(&hBolt[tIdx], lx, 4, 15)
			setTilePixel(&hBolt[tIdx], lx, 5, 13)
			setTilePixel(&hBolt[tIdx], lx, 6, 7)
		} else {
			setTilePixel(&hBolt[tIdx], lx, 3, 15)
			setTilePixel(&hBolt[tIdx], lx, 4, 15)
		}
	}
	screen.LoadTile(tileBulletHoming, hBolt[0])
	screen.LoadTile(tileBulletHoming+1, hBolt[1])

	// 5. Weapon 3: ORBITAL energy sphere (8x8 = 1 tile).
	var oBolt [32]byte
	for y := 1; y <= 6; y++ {
		for x := 1; x <= 6; x++ {
			dx := x - 3
			dy := y - 3
			d2 := dx*dx + dy*dy
			if d2 <= 2 {
				setTilePixel(&oBolt, x, y, 15)
			} else if d2 <= 6 {
				setTilePixel(&oBolt, x, y, 13)
			} else if d2 <= 10 {
				setTilePixel(&oBolt, x, y, 8)
			}
		}
	}
	screen.LoadTile(tileBulletOrbital, oBolt)

	// 6. Weapon 4: MEGA BEAM (stolen Boss weapon! 32x16 tapered crackling hyper-lance).
	var mega [8][32]byte
	for y := 0; y < 16; y++ {
		for x := 0; x < 32; x++ {
			dy := abs16(int16(y - 7))
			// Taper nose (right) and tail (left) into a sleek crackling lance.
			maxH := int16(6)
			if x < 6 {
				maxH = int16(x)
			} else if x > 25 {
				maxH = int16(31 - x)
			}
			if dy > maxH {
				continue
			}
			var c uint8
			switch {
			case dy <= 1:
				c = 15 // white-hot beam core
			case dy <= 3:
				c = 13 // electric gold-cyan sheath
			case ((x + y) & 1) == 0:
				c = 9 // crackling plasma aura
			}
			if c != 0 {
				tIdx := (x/8)*2 + (y / 8)
				setTilePixel(&mega[tIdx], x&7, y&7, c)
			}
		}
	}
	for i := 0; i < 8; i++ {
		screen.LoadTile(tileBulletMega+uint16(i), mega[i])
	}

	// 7. Enemy plasma orb (8x8).
	screen.LoadTile(tileBulletE, oBolt)

	// 8. 2-frame animated thruster flames (16x8 each).
	for f := 0; f < 2; f++ {
		var fl [2][32]byte
		startX := f * 3
		for x := startX; x < 16; x++ {
			tIdx := x / 8
			lx := x & 7
			if x > startX+4 {
				setTilePixel(&fl[tIdx], lx, 2, 11)
				setTilePixel(&fl[tIdx], lx, 5, 11)
			}
			setTilePixel(&fl[tIdx], lx, 3, 15)
			setTilePixel(&fl[tIdx], lx, 4, 15)
		}
		screen.LoadTile(tileFlameBase+uint16(f*2), fl[0])
		screen.LoadTile(tileFlameBase+uint16(f*2+1), fl[1])
	}

	// 9. 4-frame expanding 32x32 fiery explosions (64 tiles).
	for f := 0; f < 4; f++ {
		var exp [16][32]byte
		outerR2 := (f + 2) * (f + 2) * 14
		innerR2 := f * f * 12
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				dx := x - 16
				dy := y - 16
				d2 := dx*dx + dy*dy
				if d2 > outerR2 || (f >= 2 && d2 < innerR2) {
					continue
				}
				var c uint8
				switch {
				case f == 0 && d2 <= 36:
					c = 15
				case d2 <= outerR2/3:
					c = 15
				case d2 <= (outerR2*2)/3:
					c = 12
				default:
					if ((x + y + f) & 1) == 0 {
						c = 7
					}
				}
				if c != 0 {
					tIdx := (x/8)*4 + (y / 8)
					setTilePixel(&exp[tIdx], x&7, y&7, c)
				}
			}
		}
		for i := 0; i < 16; i++ {
			screen.LoadTile(tileExpBase+uint16(f*16+i), exp[i])
		}
	}

	// 10. Armored trench side-wall tiles (2 tiles).
	var w0, w1 [32]byte
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			c0 := uint8(2)
			if y == 0 || y == 7 {
				c0 = 6
			} else if x == 7 {
				c0 = 11
			}
			setTilePixel(&w0, x, y, c0)

			c1 := uint8(3)
			if y == 3 || y == 4 {
				c1 = 9
			} else if x == 0 {
				c1 = 1
			}
			setTilePixel(&w1, x, y, c1)
		}
	}
	screen.LoadTile(tileWallBase, w0)
	screen.LoadTile(tileWallBase+1, w1)

	// 11. Glowing horizon transition tiles (2 tiles).
	var hTop, hBot [32]byte
	for x := 0; x < 8; x++ {
		for y := 0; y < 8; y++ {
			cTop := uint8(1)
			if y >= 5 {
				cTop = 4
			}
			if y == 7 {
				cTop = 10
			}
			setTilePixel(&hTop, x, y, cTop)

			cBot := uint8(2)
			if y == 0 {
				cBot = 14
			} else if y == 1 {
				cBot = 9
			} else if y <= 3 {
				cBot = 5
			}
			setTilePixel(&hBot, x, y, cBot)
		}
	}
	screen.LoadTile(tileHorizonBase, hTop)
	screen.LoadTile(tileHorizonBase+1, hBot)

	// 12. 32x32 Heavy Spread Gunship (16 tiles).
	var gunship [16][32]byte
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			dy := y - 16
			if dy < 0 {
				dy = -dy
			}
			var c uint8
			// Twin wing pods at top/bottom + armored central fuselage.
			if (y >= 2 && y <= 7 || y >= 24 && y <= 29) && x >= 6 && x <= 26 {
				c = 6
				if x < 10 {
					c = 15 // cannon muzzle
				} else if y == 4 || y == 27 {
					c = 12
				}
			} else if x >= 4 && x <= 28 && dy <= 10-(x>>3) {
				c = 8
				if dy <= 3 && x >= 8 && x <= 18 {
					c = 14 // gold cockpit visor
				} else if dy >= 7 {
					c = 3
				}
			}
			if c != 0 {
				setTilePixel(&gunship[(x/8)*4+(y/8)], x&7, y&7, c)
			}
		}
	}
	for i := 0; i < 16; i++ {
		screen.LoadTile(tileGunshipBase+uint16(i), gunship[i])
	}

	// 13. 2-frame 16x16 Spinning Hunter-Seeker Orb (8 tiles).
	for f := 0; f < 2; f++ {
		var seeker [4][32]byte
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				dx := x - 8
				dy := y - 8
				d2 := dx*dx + dy*dy
				var c uint8
				if d2 <= 10 {
					c = 15
				} else if d2 <= 28 {
					c = 13
				} else if d2 <= 52 {
					if f == 0 && (dx == 0 || dy == 0) || f == 1 && (dx == dy || dx == -dy) {
						c = 14
					} else if d2 >= 38 {
						c = 4
					}
				}
				if c != 0 {
					setTilePixel(&seeker[(x/8)*2+(y/8)], x&7, y&7, c)
				}
			}
		}
		for i := 0; i < 4; i++ {
			screen.LoadTile(tileSeekerBase+uint16(f*4+i), seeker[i])
		}
	}

	// 14. 32x32 Armored Shield Carrier (16 tiles).
	var carrier [16][32]byte
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			dx := x - 16
			dy := y - 16
			d2 := dx*dx + dy*dy
			var c uint8
			if d2 >= 165 && d2 <= 220 {
				c = 13 // outer energy shield ring
			} else if x >= 6 && x <= 26 && dy >= -8 && dy <= 8 {
				c = 6
				if d2 <= 24 {
					c = 15 // glowing core
				} else if dy == -8 || dy == 8 {
					c = 11
				}
			}
			if c != 0 {
				setTilePixel(&carrier[(x/8)*4+(y/8)], x&7, y&7, c)
			}
		}
	}
	for i := 0; i < 16; i++ {
		screen.LoadTile(tileCarrierBase+uint16(i), carrier[i])
	}

	// 15. 32x16 Sleek Railgun Striker (8 tiles).
	var striker [8][32]byte
	for y := 0; y < 16; y++ {
		for x := 0; x < 32; x++ {
			dy := y - 8
			if dy < 0 {
				dy = -dy
			}
			var c uint8
			// Needle-nosed dart silhouette pointing left.
			maxH := (x >> 2) + 1
			if maxH > 7 {
				maxH = 7
			}
			if x >= 2 && x <= 30 && dy <= maxH {
				c = 7
				if dy <= 1 {
					c = 15
				} else if x >= 12 && x <= 20 && dy <= 3 {
					c = 14
				} else if dy == maxH {
					c = 4
				}
			}
			if c != 0 {
				setTilePixel(&striker[(x/8)*2+(y/8)], x&7, y&7, c)
			}
		}
	}
	for i := 0; i < 8; i++ {
		screen.LoadTile(tileStrikerBase+uint16(i), striker[i])
	}

	// 16. 32x32 Tumbling Space Asteroid (16 tiles).
	var asteroid [16][32]byte
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			dx := x - 16
			dy := y - 16
			d2 := dx*dx + dy*dy
			n := ((x * 7) ^ (y * 13)) & 15
			if d2 <= 170+n*3 {
				c := uint8(6)
				if (dx+6)*(dx+6)+(dy+5)*(dy+5) <= 18 {
					c = 3 // crater shadow
				} else if (dx-5)*(dx-5)+(dy-6)*(dy-6) <= 14 {
					c = 4 // second crater
				} else if dx < -2 && dy < -2 {
					c = 12 // lit top-left rim
				} else if d2 > 140 {
					c = 2 // dark edge
				}
				setTilePixel(&asteroid[(x/8)*4+(y/8)], x&7, y&7, c)
			}
		}
	}
	for i := 0; i < 16; i++ {
		screen.LoadTile(tileAsteroidBase+uint16(i), asteroid[i])
	}

	// 17. 2-frame 16x16 Collectible Power-Up / Shield Orb (8 tiles).
	for f := 0; f < 2; f++ {
		var orb [4][32]byte
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				dx := x - 8
				dy := y - 8
				d2 := dx*dx + dy*dy
				var c uint8
				if d2 <= 12 {
					if f == 0 {
						c = 15
					} else {
						c = 14
					}
				} else if d2 <= 36 {
					c = 13
				} else if d2 <= 49 {
					c = 11
				}
				if c != 0 {
					setTilePixel(&orb[(x/8)*2+(y/8)], x&7, y&7, c)
				}
			}
		}
		for i := 0; i < 4; i++ {
			screen.LoadTile(tilePickupBase+uint16(f*4+i), orb[i])
		}
	}
}

func setTilePixel(tile *[32]byte, x, y int, colorIdx uint8) {
	off := y*4 + x/2
	if (x & 1) == 0 {
		tile[off] = (tile[off] & 0x0F) | ((colorIdx & 0x0F) << 4)
	} else {
		tile[off] = (tile[off] & 0xF0) | (colorIdx & 0x0F)
	}
}
