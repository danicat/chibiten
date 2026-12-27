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
	"github.com/danicat/chibiten/compress"
	"github.com/danicat/chibiten/x/palette"
)

const (
	// VRAM tiles loaded once on first intro draw (zero Option 2 ROM overhead).
	tilePaprikaFly0 uint16 = 400 // 12 tiles (400..411): 4x3 Pure Cat Paprika flying (wings up)
	tilePaprikaFly1 uint16 = 412 // 12 tiles (412..423): 4x3 Pure Cat Paprika flying (wings down)

	// 4-Beat Storyboard synced to 132 BPM bios_theme.cmml (1 bar = 109 frames; 3 bars = 327 frames):
	//   Beat 1 (0..108):   Cosmic Launch — Pure Cat Paprika flies & paints wavy Nyan rainbow
	//   Beat 2 (109..217): Rainbow Flight & Transformation — starburst -> Cat-Girl Paprika descends
	//   Beat 3 (218..272): Chrome Logo Reveal — "CHIBITEN" glides in + circular Highlight star glint
	//   Beat 4 (273..326): Home Menu Settle — aurora calms + Window menu glides up -> Bar 4 handoff
	introAct2Start    uint16 = 164 // Bar 2 beat 3: starburst + Cat-Girl Paprika descends on cloud
	introMascotLand   uint16 = 204 // Cat-Girl Paprika settles into Home cloud-float
	introWordStart    uint16 = 218 // Bar 3 beat 1: "CHIBITEN" wordmark glides into position
	introWordLand     uint16 = 245 // Bar 3 beat 2: wordmark settles + chrome star glint begins
	introSweepStart   uint16 = 245 // Chrome sparkle-glint wave across "CHIBITEN"
	introAct3Start    uint16 = 273 // Bar 3 beat 3: aurora calms & Home menu pre-populates
	introWindowGlide0 uint16 = 286 // DockWindowBottom(2) -> 4 -> 6 -> 8 -> 10 by frame 318

	introSpriteSize2x2 uint8 = (1 << 2) | 1 // 2x2 tiles (16x16 px)
	introSpriteSize4x3 uint8 = (3 << 2) | 2 // 4x3 tiles (32x24 px)
)

type introState struct {
	rainbowCols      uint8
	homeWinPopulated bool
	rasterReady      bool
	raster           palette.RasterTable
}

func (g *cdBIOSGame) introInit() {
	g.intro.rainbowCols = 0
	g.intro.homeWinPopulated = false
	g.intro.rasterReady = false
}

func (g *cdBIOSGame) introEnter(screen *chibiten.Screen) {
	g.menuEffectsOn = false
	g.intro.homeWinPopulated = false
	g.buildIntroRaster()
	_ = palette.ApplyRasterTable(screen, &g.intro.raster)
	palette.SetShadowHighlight(screen, true)
	g.intro.rasterReady = true
}

func (g *cdBIOSGame) introLeave() {
	g.intro.rasterReady = false
	g.seamlessHome = g.intro.homeWinPopulated
}

var paprikaFlyBuf [paprikaFlyRawBytes]byte

func (g *cdBIOSGame) loadIntroTilesBulk(screen *chibiten.Screen) {
	// Unpack the 2-frame 4x3 (32x24 px) Pure Cat Paprika flying sprite sheet (300 B ZX0)
	// into its own 768 B WRAM buffer so it never aliases logoTileBuf during BeginBulkLoad().
	compress.ZX0UnpackString(paprikaFlyTilesZX0, paprikaFlyBuf[:])
	screen.LoadRawTiles(tilePaprikaFly0, paprikaFlyBuf[:], paprikaFlyTiles)
}

func (g *cdBIOSGame) introClearOverlay() {}

func (g *cdBIOSGame) paintRainbowCol(screen *chibiten.Screen, col uint8) {
	for i := uint8(0); i < 6; i++ {
		setUITile(screen, chibiten.PlaneB, col, 7+i, tileRainbowBase+uint16(i))
	}
}

// drawIntroStatic loads the Chibiten angel + chrome wordmark onto Plane A at its
// exact screenHome tile coordinates (rows 1..16, cols 1..38) and hides Plane A behind
// an empty full-screen Window during Act 1 so the transition to screenHome never
// needs BeginBulkLoad() or tears down the screen.
func (g *cdBIOSGame) drawIntroStatic(screen *chibiten.Screen) {
	g.intro.rainbowCols = 0
	drawChibitenLogo(screen, 1)
	screen.SetHScrollStripRange(chibiten.PlaneA, 0, 28, 0)
	for c := uint8(0); c < chibiten.MaxScrollColumns; c++ {
		screen.SetVScrollColumn(chibiten.PlaneA, c, 0)
	}
	screen.SetWindow(false, 0, false, 28)
}

// buildIntroRaster builds the steady 11-band CRAM[0] HBlank RasterTable once at
// intro start (10 HBlank ISRs/frame, step=20, 24 scanlines of VBlank margin).
// Keeping the raster table steady eliminates mid-intro 68k CPU spikes and guarantees
// locked 60 FPS with zero missed VBlanks and zero sky flicker.
func (g *cdBIOSGame) buildIntroRaster() {
	fillAuroraRaster11(&g.intro.raster, &menuAuroraStops)
}

// populateHomeWindowStep writes the Home menu onto PlaneWindow incrementally
// (<= 14 tiles per frame while Window is hidden during frames 273..282) so
// VBlank never overruns and transitioning to screenHome requires zero BeginBulkLoad.
func (g *cdBIOSGame) populateHomeWindowStep(screen *chibiten.Screen, f uint16) {
	switch f {
	case introAct3Start:
		l := homeStaticLabels[0]
		drawTextOn(screen, chibiten.PlaneWindow, l.x, l.y, l.text[:14], l.font)
	case introAct3Start + 1:
		l := homeStaticLabels[0]
		drawTextOn(screen, chibiten.PlaneWindow, l.x+14, l.y, l.text[14:], l.font)
	case introAct3Start + 2:
		drawRuleOn(screen, chibiten.PlaneWindow, 4, 19, 16)
	case introAct3Start + 3:
		drawRuleOn(screen, chibiten.PlaneWindow, 20, 19, 16)
	case introAct3Start + 4:
		l := homeStaticLabels[1]
		drawTextOn(screen, chibiten.PlaneWindow, l.x, l.y, l.text[:14], l.font)
	case introAct3Start + 5:
		l := homeStaticLabels[1]
		drawTextOn(screen, chibiten.PlaneWindow, l.x+14, l.y, l.text[14:], l.font)
	case introAct3Start + 6:
		drawTextOn(screen, chibiten.PlaneWindow, 16, 20, homeOptLabels[0], tileFontWhite)
	case introAct3Start + 7:
		drawTextOn(screen, chibiten.PlaneWindow, 16, 21, homeOptLabels[1], tileFontWhite)
	case introAct3Start + 8:
		drawTextOn(screen, chibiten.PlaneWindow, 16, 22, homeOptLabels[2], tileFontWhite)
		drawTextOn(screen, chibiten.PlaneWindow, 14, 20+g.homeCursor, ">", tileFontGold)
	case introAct3Start + 9:
		ready := biosDiscReady()
		msg := "NO DISC - INSERT CD       "
		if ready {
			msg = "MEGA CD READY - PRESS START"
		}
		drawTextOn(screen, chibiten.PlaneWindow, 6, 24, msg[:14], tileFontCyan)
	case introAct3Start + 10:
		ready := biosDiscReady()
		msg := "NO DISC - INSERT CD       "
		if ready {
			msg = "MEGA CD READY - PRESS START"
		}
		drawTextOn(screen, chibiten.PlaneWindow, 20, 24, msg[14:], tileFontCyan)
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

// emitFlyingPaprika animates Pure Cat Form Paprika flapping left-to-right across the
// starry sky (frames 0..185), trailing sparkling stars as she paints the wavy rainbow.
func emitFlyingPaprika(screen *chibiten.Screen, f uint16, frame uint32) {
	cx := int16(f)*2 - 24
	if cx < chibiten.ScreenWidth+8 {
		cy := int16(66) + (sinLookup(frame+uint32(f>>2)*6) >> 3)
		flyTile := tilePaprikaFly0
		if (f & 8) != 0 {
			flyTile = tilePaprikaFly1
		}
		// Palette 2 (high priority) gives black fur, white wings, and CRAM-shimmering gold halo.
		attr := uint16(0xC000) | (flyTile & 0x07FF)
		screen.AddSpriteRaw(cx, cy, introSpriteSize4x3, attr)
		for k := int16(1); k <= 5; k++ {
			tx := cx - k*12
			ty := cy + 8 + (sinLookup(frame+uint32(k)*11) >> 4)
			if tx >= 0 && tx < chibiten.ScreenWidth {
				tile := tileStarDim
				if (k & 1) == 1 {
					tile = tileStarBright
				}
				addStarSprite(screen, tx, ty, tile, true)
			}
		}
	}
}

// drawIntroFrame drives Option A ("Awakening in Orbit", 240 frames = 4.0 s):
//   - Act 1 (0..71):   Deep space starfield -> golden comet streaks diagonally & ignites aurora
//   - Act 2 (72..167): Chibiten descends from orbit -> "CHIBITEN" glides in -> twin-blade Highlight sweep
//   - Act 3 (168..239): Aurora calms to Home twilight -> pre-populated Window menu glides up -> zero-blink Home handoff
func (g *cdBIOSGame) drawIntroFrame(screen *chibiten.Screen) {
	f := g.introFrame
	applyBackdropParallax(screen, g.frame, g.scrollX)

	// Pure Cat Paprika progressively paints 1 rainbow tile column (6 SetTile calls)
	// directly behind her tail as she flies across x = 0..319 (zero bottom wrap leak!).
	targetCols := uint8(40)
	if f < 172 {
		tc := int16(f)*2 - 20
		if tc < 0 {
			targetCols = 0
		} else {
			u := uint8(tc >> 3)
			if u < 40 {
				targetCols = u
			}
		}
	}
	for g.intro.rainbowCols < targetCols {
		g.paintRainbowCol(screen, g.intro.rainbowCols)
		g.intro.rainbowCols++
	}
	applyRainbowWave(screen, g.frame)

	// Apply the steady 11-band HBlank twilight aurora table once (zero mid-intro CPU spikes).
	if !g.intro.rasterReady {
		g.buildIntroRaster()
		_ = palette.ApplyRasterTable(screen, &g.intro.raster)
		g.intro.rasterReady = true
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
			if f < introMascotLand {
				rem := int16(introMascotLand - f)
				mascotVOff = (rem * rem * 7) >> 7
			}
		} else if f <= introWordLand {
			if f == introWordStart {
				screen.SetWindow(false, 0, true, 17)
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

	// Beat 4: Pre-populate PlaneWindow incrementally while hidden (frames 273..283),
	// then glide the Home menu smoothly up from the bottom (2 -> 4 -> 6 -> 8 -> 10 rows).
	if f >= introAct3Start && f <= introAct3Start+10 {
		g.populateHomeWindowStep(screen, f)
	}
	if f >= introWindowGlide0 && f <= introWindowGlide0+32 {
		d := f - introWindowGlide0
		if d&7 == 0 {
			screen.DockWindowBottom(uint8((d >> 2) + 2))
		}
	}

	// Hardware sprites per beat.
	screen.ClearSprites()

	if f < 185 {
		emitFlyingPaprika(screen, f, g.frame)
	}
	if f >= introAct2Start && f < introAct2Start+24 {
		rad := int16(f-introAct2Start) * 2
		emitRadialBurst(screen, 96, 76, rad, rad, g.frame)
	}
	if f >= introAct2Start {
		emitLogoSparkles(screen, g.frame, 0, mascotVOff)
		if f >= introSweepStart && f < introAct3Start {
			// Chrome sparkle-glint wave tightly hugging the "CHIBITEN" wordmark (x=144..264, y=62..78),
			// backed by a soft circular Highlight lens flare and culminating in the emblem starburst.
			df := int16(f - introSweepStart) // 0..27
			gx := int16(144) + df*5          // sweeps across C..H..I..B..I..T..E..N..★
			if gx <= 268 {
				gy := int16(66) + ((sinLookup(uint32(df)*4) * 5) >> 6)
				// Compact 8x8 Highlight sparkle core directly behind the leading bright star (no square box!).
				hiAttr := palette.OperatorSpriteAttr(tileSHHighlight, false, false, true)
				screen.AddSpriteRaw(gx, gy, 0, hiAttr)
				addStarSprite(screen, gx, gy, tileStarBright, true)
				if gx >= 156 {
					addStarSprite(screen, gx-12, gy+4, tileStarDim, true)
				}
				if gx >= 168 {
					addStarSprite(screen, gx-24, gy-2, tileStarDim, true)
				}
			}
			if f >= introSweepStart+12 {
				rad := int16(f-(introSweepStart+12)) * 2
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
