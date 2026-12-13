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

//go:build !cdbios_directcolor

package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/x/palette"
)

const (
	// VRAM tiles loaded once on first intro draw (zero Option 2 ROM overhead).
	// Places the 4x2 (32x16 px) diagonal Highlight light-sweep sprite at 390..397.
	tileSHDiag uint16 = 390 // 8 tiles (390..397): 4x2 diagonal twin-blade Highlight beam

	// Option A ("Awakening in Orbit") act boundaries across 240 frames (4.0 s at 60 FPS).
	introAct2Start    uint16 = 72  // Chibiten descends from orbit
	introWordStart    uint16 = 112 // "CHIBITEN" wordmark glides into position
	introMascotLand   uint16 = 120 // Chibiten settles into Home cloud-float
	introSweepStart   uint16 = 132 // Twin-blade 45-deg Highlight light-sweep begins
	introWordLand     uint16 = 144 // Wordmark settles into Home ripple
	introAct3Start    uint16 = 168 // Aurora calms & Home menu glides up from bottom
	introWindowGlide0 uint16 = 184 // DockWindowBottom(2) -> 4 -> 6 -> 8 -> 10 by frame 224

	introSpriteSize4x2 uint8 = (3 << 2) | 1 // 4 tiles wide x 2 tiles tall (32x16 px)
)

type introState struct {
	tilesLoaded      bool
	homeWinPopulated bool
	lastPhase        uint16
	rasterReady      bool
	rasterPending    bool
	raster           palette.RasterTable
}

// 7 Cyber-Pastel Aurora sky RGB333 stops across scanlines 0..200:
// deep midnight indigo -> royal violet -> rose-magenta -> pastel lavender
// -> mint-cyan horizon -> twilight indigo -> deep ocean indigo.
var introAuroraBase = [7][3]uint8{
	{0, 0, 1}, // y = 0:   deep midnight indigo
	{2, 0, 4}, // y = 40:  royal violet
	{5, 1, 5}, // y = 80:  rose-magenta
	{4, 3, 6}, // y = 120: pastel lavender
	{1, 5, 6}, // y = 140: mint-cyan horizon
	{1, 2, 5}, // y = 180: twilight indigo
	{0, 0, 2}, // y = 200: deep ocean indigo
}

// Per-stop shimmer channel masks (1 = oscillates with aurora wave, 0 = steady).
var introAuroraMask = [7][3]uint8{
	{0, 0, 0},
	{0, 0, 1},
	{1, 0, 1},
	{1, 1, 1},
	{0, 1, 1},
	{0, 0, 1},
	{0, 0, 0},
}

// Distance of each stop from the mint-cyan horizon (stop 4) so the aurora
// ignites smoothly upward and outward from the horizon in Act 1.
var introHorizonDist = [7]uint16{4, 3, 2, 1, 0, 1, 2}

func (g *cdBIOSGame) introInit() {
	g.intro.tilesLoaded = false
	g.intro.homeWinPopulated = false
	g.intro.rasterReady = false
	g.intro.rasterPending = false
	g.intro.lastPhase = 0xFFFF
}

func (g *cdBIOSGame) introEnter(screen *chibiten.Screen) {
	g.menuEffectsOn = false
	g.intro.homeWinPopulated = false
	g.intro.rasterReady = false
	g.intro.rasterPending = false
	g.intro.lastPhase = 0xFFFF
	g.buildIntroRaster(0)
	_ = palette.ApplyRasterTable(screen, &g.intro.raster)
	palette.SetShadowHighlight(screen, true)
	g.intro.rasterReady = true
	g.intro.lastPhase = 0
}

func (g *cdBIOSGame) introLeave() {
	g.intro.rasterReady = false
	g.intro.rasterPending = false
	g.seamlessHome = g.intro.homeWinPopulated
}

func (g *cdBIOSGame) introClearOverlay() {}

func (g *cdBIOSGame) loadIntroOperatorTiles(screen *chibiten.Screen) {
	if g.intro.tilesLoaded {
		return
	}
	g.intro.tilesLoaded = true

	// Procedurally generate the 4x2 (32x16 px) column-major 45-degree diagonal
	// twin-blade Highlight operator sprite (10px primary beam + 3px gap + 4px glint).
	// Stacks seamlessly vertically at (x-16, y+16) with exact -1px/line continuity.
	var tile [32]byte
	for tx := 0; tx < 4; tx++ {
		for ty := 0; ty < 2; ty++ {
			clearTile(&tile)
			for py := 0; py < 8; py++ {
				sy := ty*8 + py
				for px := 0; px < 8; px++ {
					sx := tx*8 + px
					d := sx + sy
					if (d >= 15 && d <= 24) || (d >= 28 && d <= 31) {
						setTilePixel(&tile, px, py, palette.SpriteHighlightIndex)
					}
				}
			}
			putTile(screen, tileSHDiag+uint16(tx*2+ty), &tile)
		}
	}
}

// drawIntroStatic loads the Chibiten angel + chrome wordmark onto Plane A at its
// exact screenHome tile coordinates (rows 1..16, cols 1..38) and hides Plane A behind
// an empty full-screen Window during Act 1 so the transition to screenHome never
// needs BeginBulkLoad() or tears down the screen.
func (g *cdBIOSGame) drawIntroStatic(screen *chibiten.Screen) {
	g.loadIntroOperatorTiles(screen)
	drawChibitenLogo(screen, 1)
	screen.SetHScrollStripRange(chibiten.PlaneA, 0, 28, 0)
	for c := uint8(0); c < chibiten.MaxScrollColumns; c++ {
		screen.SetVScrollColumn(chibiten.PlaneA, c, 0)
	}
	screen.SetWindow(false, 0, false, 28)
}

func clampChannel3(v int16) uint8 {
	if v < 0 {
		return 0
	}
	if v > 7 {
		return 7
	}
	return uint8(v)
}

func blendChannel3(a, b uint8, step4 uint8) uint8 {
	d := int16(b) - int16(a)
	return clampChannel3(int16(a) + ((d*int16(step4) + 2) >> 2))
}

// buildIntroRaster builds the 11-band CRAM[0] HBlank RasterTable (10 HBlank ISRs/frame,
// step=20, 24 scanlines of VBlank margin) for introFrame:
//   - Act 1 (0..71): pitch-dark deep space igniting upward from the mint-cyan horizon
//   - Act 2 (72..167): full breathing Cyber-Pastel Aurora sky
//   - Act 3 (168..239): smooth calm-down into screenHome's menuAuroraStops
func (g *cdBIOSGame) buildIntroRaster(introFrame uint16) {
	var stopRGB [7][3]uint8
	phase := introFrame >> 3
	for i := 0; i < 7; i++ {
		var delta int16
		if introFrame >= introAct2Start && introFrame < introAct3Start {
			w := sinLookup(uint32(phase)*3 + uint32(i)*11)
			if w >= 24 {
				delta = 1
			} else if w <= -24 {
				delta = -1
			}
		}
		for ch := 0; ch < 3; ch++ {
			base := introAuroraBase[i][ch]
			if introFrame < introAct2Start {
				src := uint8(0)
				if ch == 2 {
					src = 1
				}
				startF := uint16(14) + introHorizonDist[i]*8
				if introFrame < startF {
					stopRGB[i][ch] = src
				} else {
					s4 := uint8(((introFrame - startF) >> 2) + 1)
					if s4 > 4 {
						s4 = 4
					}
					stopRGB[i][ch] = blendChannel3(src, base, s4)
				}
			} else if introFrame >= introAct3Start {
				s4 := uint8(((introFrame - introAct3Start) >> 4) + 1)
				if s4 > 4 {
					s4 = 4
				}
				stopRGB[i][ch] = blendChannel3(base, menuAuroraStops[i][ch], s4)
			} else if introAuroraMask[i][ch] != 0 {
				stopRGB[i][ch] = clampChannel3(int16(base) + delta)
			} else {
				stopRGB[i][ch] = base
			}
		}
	}
	fillAuroraRaster11(&g.intro.raster, &stopRGB)
}

// populateHomeWindowStep writes the Home menu onto PlaneWindow incrementally
// (<= 27 tiles per frame while Window is hidden during frames 168..174) so
// VBlank never overruns and transitioning to screenHome requires zero BeginBulkLoad.
func (g *cdBIOSGame) populateHomeWindowStep(screen *chibiten.Screen, f uint16) {
	switch f {
	case introAct3Start:
		l := homeStaticLabels[0]
		drawTextOn(screen, chibiten.PlaneWindow, l.x, l.y, l.text, l.font)
	case introAct3Start + 1:
		drawRuleOn(screen, chibiten.PlaneWindow, 4, 19, 16)
	case introAct3Start + 2:
		drawRuleOn(screen, chibiten.PlaneWindow, 20, 19, 16)
	case introAct3Start + 3:
		l := homeStaticLabels[1]
		drawTextOn(screen, chibiten.PlaneWindow, l.x, l.y, l.text, l.font)
	case introAct3Start + 4:
		drawTextOn(screen, chibiten.PlaneWindow, 16, 20, homeOptLabels[0], tileFontWhite)
		drawTextOn(screen, chibiten.PlaneWindow, 16, 21, homeOptLabels[1], tileFontWhite)
	case introAct3Start + 5:
		drawTextOn(screen, chibiten.PlaneWindow, 16, 22, homeOptLabels[2], tileFontWhite)
		drawTextOn(screen, chibiten.PlaneWindow, 14, 20+g.homeCursor, ">", tileFontGold)
	case introAct3Start + 6:
		ready := biosDiscReady()
		g.drawHomeNotice(screen, ready)
		g.prevHomeCursor = g.homeCursor
		g.prevHomeDiscReady = ready
		g.prevHomeBootNotice = g.bootNotice
		g.homeDrawn = true
		g.intro.homeWinPopulated = true
	}
}

//go:noinline
func emitRadialBurst(screen *chibiten.Screen, cx, cy, rx, ry int16, angBase uint32) {
	for i := uint8(0); i < 6; i++ {
		ang := uint32(i)*10 + angBase
		sx := cx + ((cosLookup(ang) * rx) >> 6)
		sy := cy + ((sinLookup(ang) * ry) >> 6)
		if sx >= 0 && sx < chibiten.ScreenWidth && sy >= 0 && sy < chibiten.ScreenHeight {
			tile := tileStarBright
			if (i & 1) != 0 {
				tile = tileStarDim
			}
			addStarSprite(screen, sx, sy, tile, true)
		}
	}
}

// emitCometAndIgnition emits the Act 1 golden shooting star comet with trailing
// sparkle tail (frames 8..48) and horizon ignition starburst (frames 24..56).
func emitCometAndIgnition(screen *chibiten.Screen, f uint16, frame uint32) {
	if f >= 8 && f <= 48 {
		t := int16(f - 8)
		cx := int16(328) - t*8
		cy := int16(10) + t*4
		if cx > -16 && cx < chibiten.ScreenWidth+8 {
			addStarSprite(screen, cx, cy, tileStarBright, true)
			addStarSprite(screen, cx+3, cy-2, tileStarBright, true)
		}
		for k := int16(1); k <= 5; k++ {
			tx := cx + k*12
			ty := cy - k*6 + (sinLookup(frame+uint32(k)*11) >> 5)
			if tx > -8 && tx < chibiten.ScreenWidth+8 && ty >= 0 && ty < chibiten.ScreenHeight {
				tile := tileStarDim
				if k <= 2 || ((frame+uint32(k))&2 == 0) {
					tile = tileStarBright
				}
				addStarSprite(screen, tx, ty, tile, true)
			}
		}
	}
	if f >= 24 && f <= 56 {
		rad := int16(f-24) * 3
		emitRadialBurst(screen, 168, 96, rad, rad>>1, frame>>2)
	}
}

// drawIntroFrame drives Option A ("Awakening in Orbit", 240 frames = 4.0 s):
//   - Act 1 (0..71):   Deep space starfield -> golden comet streaks diagonally & ignites aurora
//   - Act 2 (72..167): Chibiten descends from orbit -> "CHIBITEN" glides in -> twin-blade Highlight sweep
//   - Act 3 (168..239): Aurora calms to Home twilight -> pre-populated Window menu glides up -> zero-blink Home handoff
func (g *cdBIOSGame) drawIntroFrame(screen *chibiten.Screen) {
	f := g.introFrame
	applyBackdropParallax(screen, g.frame, g.scrollX)

	// Split raster build and apply across consecutive frames so HBlank table
	// updates stay locked at 60 FPS with <= 10 HBlank ISRs/frame.
	rasterTick := f >> 3
	if f < introAct2Start {
		rasterTick = f >> 2
	} else if f >= introAct3Start {
		rasterTick = (f - introAct3Start) >> 4
	}
	if g.intro.rasterPending {
		_ = palette.ApplyRasterTable(screen, &g.intro.raster)
		g.intro.rasterPending = false
		g.intro.rasterReady = true
	} else if !g.intro.rasterReady || rasterTick != g.intro.lastPhase {
		g.buildIntroRaster(f)
		g.intro.lastPhase = rasterTick
		if !g.intro.rasterReady {
			_ = palette.ApplyRasterTable(screen, &g.intro.raster)
			g.intro.rasterReady = true
		} else {
			g.intro.rasterPending = true
		}
	}

	mascotBob := sinLookup(g.frame>>1) >> 4
	mascotVOff := mascotBob

	// Window mask & Plane A choreography across Acts 1 -> 2 -> 3.
	if f < introAct2Start {
		// Act 1: Plane A completely hidden behind empty Window.
		if f == 0 {
			screen.SetWindow(false, 0, false, 28)
		}
	} else {
		var wordVOff int16
		wordRipple := false
		if f < introWordStart {
			if f == introAct2Start {
				screen.SetWindow(true, 9, true, 17)
			}
			rem := int16(introMascotLand - f)
			mascotVOff = (rem * rem * 7) >> 7
		} else if f <= introWordLand {
			if f == introWordStart {
				screen.SetWindow(false, 0, true, 17)
			}
			if f < introMascotLand {
				rem := int16(introMascotLand - f)
				mascotVOff = ((rem * rem * 7) >> 7) + ((mascotBob * int16(f-introWordStart)) >> 3)
			}
			wRem := int16(introWordLand - f)
			wordVOff = (wRem * wRem) >> 3
		} else {
			if f == introWordLand+1 {
				screen.HideWindow()
			}
			wordRipple = true
			for r := uint8(13); r < 17; r++ {
				off := sinLookup((g.frame>>1)+uint32(r)*6) >> 5
				screen.SetHScrollStripRange(chibiten.PlaneA, r, r+1, off)
			}
		}
		for c := uint8(0); c < chibiten.MaxScrollColumns; c++ {
			v := mascotVOff
			if c >= 9 {
				if wordRipple {
					v = sinLookup((g.frame>>1)+uint32(c)*4) >> 5
				} else {
					v = wordVOff
				}
			}
			screen.SetVScrollColumn(chibiten.PlaneA, c, v)
		}
	}

	// Act 3: Pre-populate PlaneWindow incrementally while hidden (frames 168..174),
	// then glide the Home menu smoothly up from the bottom (2 -> 4 -> 6 -> 8 -> 10 rows).
	if f >= introAct3Start && f <= introAct3Start+6 {
		g.populateHomeWindowStep(screen, f)
	}
	if f >= introWindowGlide0 && f <= introWindowGlide0+32 {
		d := f - introWindowGlide0
		if d&7 == 0 {
			screen.DockWindowBottom(uint8((d >> 2) + 2))
		}
	}

	// Hardware sprites per act.
	screen.ClearSprites()

	if f < introAct2Start {
		emitCometAndIgnition(screen, f, g.frame)
	} else {
		emitLogoSparkles(screen, g.frame, 0, mascotVOff)
		if f >= introSweepStart && f < introAct3Start {
			// Twin-blade 45-degree Shadow/Highlight Highlight light-sweep across chrome letters (frames 132..167).
			sweepX := int16(f-introSweepStart)*10 - 32
			hiAttr := palette.OperatorSpriteAttr(tileSHDiag, false, false, true)
			for k := uint8(0); k < 8; k++ {
				sx := sweepX - int16(k<<4)
				if sx > -32 && sx < chibiten.ScreenWidth {
					sy := int16(8) + int16(k<<4)
					screen.AddSpriteRaw(sx, sy, introSpriteSize4x2, hiAttr)
				}
			}
			if f >= introWordLand {
				rad := int16(f-introWordLand) * 2
				emitRadialBurst(screen, 264, 46, rad, rad, g.frame)
			}
		} else if f >= introWindowGlide0+32 {
			for opt := uint8(0); opt < homeOptCount; opt++ {
				rowY := int16(20+opt) << 3
				emitSHRowBar(screen, 104, rowY, 13, opt == g.homeCursor)
			}
		}
	}

	applyCRAMShimmer(screen, g.frame)
	screen.Commit()
}
