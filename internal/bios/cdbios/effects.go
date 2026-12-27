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

// 64-entry integer sine table in range [-64, +64] for zero-float 60 FPS VDP effects.
var biosSin64 = [64]int8{
	0, 6, 12, 19, 24, 30, 36, 41,
	45, 49, 53, 56, 59, 61, 63, 64,
	64, 64, 63, 61, 59, 56, 53, 49,
	45, 41, 36, 30, 24, 19, 12, 6,
	0, -6, -12, -19, -24, -30, -36, -41,
	-45, -49, -53, -56, -59, -61, -63, -64,
	-64, -64, -63, -61, -59, -56, -53, -49,
	-45, -41, -36, -30, -24, -19, -12, -6,
}

const biosIntroFrames = 24

func sinLookup(idx uint32) int16 {
	return int16(biosSin64[idx&63])
}

func cosLookup(idx uint32) int16 {
	return int16(biosSin64[(idx+16)&63])
}

var parallaxBounds = [5]uint8{0, 5, 15, 21, 28}

// applyBackdropParallax drives multi-speed cell-row starfield parallax on Plane B.
// Rows 0..15 keep HScroll=0 so the Mega Drive YM7101 left-column 2-cell VScroll
// hardware quirk never leaks the rainbow band into column 0 while Plane A glides.
func applyBackdropParallax(screen *chibiten.Screen, frame uint32, scrollX int16) {
	speeds := [4]int16{0, 0, scrollX >> 1, scrollX >> 2}
	for i := 0; i < 4; i++ {
		screen.SetHScrollStripRange(chibiten.PlaneB, parallaxBounds[i], parallaxBounds[i+1], speeds[i])
	}
}

// emitSHRowBar places Palette 3 Shadow/Highlight operator sprites across a horizontal
// UI row (widthTiles tiles wide, 8px tall) using x/palette.OperatorSpriteAttr.
//
//go:noinline
func emitSHRowBar(screen *chibiten.Screen, x, y int16, widthTiles uint8, highlight bool) {
	baseTile := tileSHShadow
	if highlight {
		baseTile = tileSHHighlight
	}
	attr := palette.OperatorSpriteAttr(baseTile, false, false, true)
	curX := x
	rem := widthTiles
	for rem > 0 {
		w := rem
		if w > 4 {
			w = 4
		}
		sizeBits := (w - 1) << 2 // w x 1 tiles
		screen.AddSpriteRaw(curX, y, sizeBits, attr)
		curX += int16(w) << 3
		rem -= w
	}
}

// applyRainbowWave drives hardware per-2-tile-column VScroll on Plane B so the
// 6-color Nyan-Cat rainbow ribbon undulates smoothly across the starry sky at 60 FPS.
//
//go:noinline
func applyRainbowWave(screen *chibiten.Screen, frame uint32) {
	for c := uint8(0); c < chibiten.MaxScrollColumns; c++ {
		wave := sinLookup(frame+uint32(c)*6) >> 3 // +/- 8 px smooth Nyan wave
		screen.SetVScrollColumn(chibiten.PlaneB, c, wave)
	}
}

//go:noinline
func resetFlatScreenEffects(screen *chibiten.Screen, frame uint32, scrollX int16) {
	applyBackdropParallax(screen, frame, scrollX)
	screen.SetHScrollStripRange(chibiten.PlaneA, 0, 28, 0)
	for c := uint8(0); c < chibiten.MaxScrollColumns; c++ {
		screen.SetVScrollColumn(chibiten.PlaneA, c, 0)
		screen.SetVScrollColumn(chibiten.PlaneB, c, 0)
	}
	screen.ClearSprites()
	applyCRAMShimmer(screen, frame)
}

// addStarSprite emits one 1x1 Palette-3 star sprite via AddSpriteRaw so the BIOS
// binary only links AddSpriteRaw (saving ~600 B of ROM).
func addStarSprite(screen *chibiten.Screen, x, y int16, tile uint16, prio bool) {
	attr := palette.OperatorSpriteAttr(tile, false, false, prio)
	screen.AddSpriteRaw(x, y, 0, attr)
}

// emitLogoSparkles emits the orbiting halo sparkles, wordmark star sparkles,
// and diagonal shooting stars offset vertically by yOff pixels.
//
//go:noinline
func emitLogoSparkles(screen *chibiten.Screen, frame uint32, yOff, mascotBob int16) {
	for i := uint8(0); i < 4; i++ {
		ang := (frame >> 1) + uint32(i)*16
		sx := int16(96) + ((cosLookup(ang) * 26) >> 6)
		sy := int16(20) + yOff - mascotBob + ((sinLookup(ang) * 7) >> 6)
		tile := tileStarBright
		if ((frame>>3)+uint32(i))&1 == 0 {
			tile = tileStarDim
		}
		addStarSprite(screen, sx, sy, tile, sinLookup(ang) >= 0)
	}
	for i := uint8(0); i < 2; i++ {
		ang := frame + uint32(i)*32
		sx := int16(264) + ((cosLookup(ang) * 16) >> 6)
		sy := int16(46) + yOff + ((sinLookup(ang) * 10) >> 6)
		tile := tileStarBright
		if (i & 1) != 0 {
			tile = tileStarDim
		}
		addStarSprite(screen, sx, sy, tile, true)
	}
	if s1 := int16((frame * 3) & 511); s1 < 340 {
		addStarSprite(screen, 336-s1, 8+yOff+(s1>>2), tileStarBright, false)
	}
	if s2 := int16(((frame + 180) * 2) & 511); s2 < 340 {
		addStarSprite(screen, 336-s2, 32+yOff+(s2>>3), tileStarDim, false)
	}
}

// applyHomeHardwareShowcase drives Sega CD Model 2-inspired real-time 60 FPS VDP effects
// on the Chibiten logo (Plane A above the docked Window menu):
//   - Warp-ribbon strip reveal during the first 64 frames on screenHome.
//   - Independent 2-tile VScroll: Chibiten floats gently on her cloud while the
//     chrome "CHIBITEN" wordmark ripples across its columns.
//   - Orbiting angel-sparkle hardware sprites around her halo and the logo star,
//     plus diagonal shooting stars streaking across the sky.
//   - x/palette Shadow/Highlight operator sprites framing the active menu selection.
//   - Real-time CRAM palette glint on the gold chrome wordmark and twinkling stars.
//
//go:noinline
func applyHomeHardwareShowcase(screen *chibiten.Screen, homeFrame, frame uint32, scrollX int16, homeCursor uint8) {
	applyBackdropParallax(screen, frame, scrollX)

	// 1. Cell-row HScroll on Plane A (Chibiten logo rows 1..16).
	if homeFrame < biosIntroFrames {
		for r := uint8(0); r < 28; r++ {
			var off int16
			if r >= 1 && r < 17 {
				off = (sinLookup((homeFrame<<1)+uint32(r)*3) * int16(biosIntroFrames-homeFrame)) >> 5
				if (r & 1) != 0 {
					off = -off
				}
			}
			screen.SetHScrollStripRange(chibiten.PlaneA, r, r+1, off)
		}
	} else {
		if homeFrame == biosIntroFrames {
			screen.SetHScrollStripRange(chibiten.PlaneA, 0, 28, 0)
		}
		for r := uint8(13); r < 17; r++ {
			off := sinLookup((frame>>1)+uint32(r)*6) >> 5
			screen.SetHScrollStripRange(chibiten.PlaneA, r, r+1, off)
		}
	}

	// 2. Per-2-tile-column VScroll on Plane A (cols 0..8 = mascot, cols 9..19 = wordmark)
	// and wavy Nyan-Cat rainbow ribbon on Plane B.
	applyRainbowWave(screen, frame)
	mascotBob := sinLookup(frame>>1) >> 4 // gentle +/- 4 px cloud float
	for c := uint8(0); c < chibiten.MaxScrollColumns; c++ {
		v := mascotBob
		if c >= 9 {
			v = sinLookup((frame>>1)+uint32(c)*4) >> 5
		}
		screen.SetVScrollColumn(chibiten.PlaneA, c, v)
	}

	// 3. Hardware sprites: orbiting sparkles around Chibiten's halo & the gold star,
	// plus two diagonal shooting stars behind the logo.
	screen.ClearSprites()
	emitLogoSparkles(screen, frame, 0, mascotBob)

	// 4. Shadow/Highlight menu depth: frosted highlight pill on the active menu row
	// and translucent shadow-glass backing on the unselected menu rows (cols 13..25).
	for opt := uint8(0); opt < homeOptCount; opt++ {
		rowY := int16(20+opt) << 3
		emitSHRowBar(screen, 104, rowY, 13, opt == homeCursor)
	}

	// 5. Real-time CRAM palette shimmer: metallic gold glint + twinkling starfield.
	applyCRAMShimmer(screen, frame)
}

// CD Player transport button coordinates (tileX, tileY, widthTiles) in ROM (.rodata).
var cdBtnRects = [cdBtnCount][3]uint8{
	{3, 21, 6},
	{11, 21, 7},
	{20, 21, 6},
	{3, 23, 6},
	{11, 23, 6},
	{20, 23, 6},
}

// applyCDPlayerHardwareEffects keeps the parallax starfield alive on screenCDPlayer
// and applies Shadow/Highlight operator bars to the active CD transport button.
func applyCDPlayerHardwareEffects(screen *chibiten.Screen, frame uint32, scrollX int16, btnCursor uint8) {
	resetFlatScreenEffects(screen, frame, scrollX)
	for i := uint8(0); i < cdBtnCount; i++ {
		r := cdBtnRects[i]
		emitSHRowBar(screen, int16(r[0])<<3, int16(r[1])<<3, r[2], btnCursor == i)
	}
}

// applyMemoryHardwareEffects keeps the parallax starfield alive on screenMemory
// and applies Shadow/Highlight depth to the selected Backup RAM save entry row.
func applyMemoryHardwareEffects(screen *chibiten.Screen, frame uint32, scrollX int16, entryCount, memCursor uint8) {
	resetFlatScreenEffects(screen, frame, scrollX)
	for i := uint8(0); i < entryCount && i < maxSaveEntries; i++ {
		emitSHRowBar(screen, 2<<3, int16(11+i)<<3, 31, i == memCursor)
	}
}

var goldShimmerFrames = [4][3][3]uint8{
	{{7, 7, 6}, {7, 6, 3}, {5, 4, 1}},
	{{7, 6, 3}, {7, 7, 5}, {6, 5, 2}},
	{{7, 6, 3}, {6, 5, 2}, {7, 6, 3}},
	{{7, 6, 3}, {6, 5, 2}, {5, 4, 1}},
}

var goldShimmerIndices = [3]uint8{8, 3, 10}

var starShimmerFrames = [2][2][3]uint8{
	{{7, 7, 7}, {2, 3, 5}},
	{{5, 6, 7}, {4, 5, 7}},
}

func applyCRAMShimmer(screen *chibiten.Screen, frame uint32) {
	if frame&3 != 0 {
		return
	}
	phase := (frame >> 2) & 31
	st := starShimmerFrames[phase>>4]
	screen.SetPaletteColor(3, uiColStarHi, st[0][0], st[0][1], st[0][2])
	screen.SetPaletteColor(3, uiColStarDim, st[1][0], st[1][1], st[1][2])
	slot := uint8(phase >> 1)
	if slot > 3 {
		slot = 3
	}
	g := goldShimmerFrames[slot]
	for i := 0; i < 3; i++ {
		screen.SetPaletteColor(2, goldShimmerIndices[i], g[i][0], g[i][1], g[i][2])
	}
}
