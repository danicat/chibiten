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

const biosIntroFrames = 64

func sinLookup(idx uint32) int16 {
	return int16(biosSin64[idx&63])
}

func cosLookup(idx uint32) int16 {
	return int16(biosSin64[(idx+16)&63])
}

// applyBackdropParallax drives multi-speed cell-row starfield parallax and a
// Sega CD Model 2-style perspective shimmer across the twilight horizon on Plane B.
// Uses HScrollCell (8px strips = 8 calls/frame) to stay locked at 60 FPS on 7.67 MHz 68000.
func applyBackdropParallax(screen *chibiten.Screen, frame uint32, scrollX int16) {
	fast := -int16(frame) // 1 px/frame = silky 60 FPS foreground stars
	med := scrollX        // 0.5 px/frame
	slow := scrollX >> 1  // 0.25 px/frame
	deep := scrollX >> 2  // 0.125 px/frame

	screen.SetHScrollStripRange(chibiten.PlaneB, 0, 5, fast)
	screen.SetHScrollStripRange(chibiten.PlaneB, 5, 12, med)
	screen.SetHScrollStripRange(chibiten.PlaneB, 12, 18, slow)
	screen.SetHScrollStripRange(chibiten.PlaneB, 18, 24, deep)

	// Twilight horizon shimmer: expanding perspective wave on rows 24..27.
	for r := uint8(24); r < 28; r++ {
		depth := int16(r-23) * 3
		wave := (sinLookup(frame+uint32(r)*5) * depth) >> 6
		screen.SetHScrollStripRange(chibiten.PlaneB, r, r+1, med+wave)
	}
}

// applyHomeHardwareShowcase drives Sega CD Model 2-inspired real-time 60 FPS VDP effects
// on the Chibiten logo (Plane A above the docked Window menu):
//   - Warp-ribbon strip reveal during the first 64 frames.
//   - Independent 2-tile VScroll: Chibiten floats gently on her cloud while the
//     chrome "CHIBITEN" wordmark ripples across its columns.
//   - Orbiting angel-sparkle hardware sprites around her halo and the logo star,
//     plus diagonal shooting stars streaking across the sky.
//   - Real-time CRAM palette glint on the gold chrome wordmark and twinkling stars.
func applyHomeHardwareShowcase(screen *chibiten.Screen, frame uint32, scrollX int16) {
	applyBackdropParallax(screen, frame, scrollX)

	// 1. Cell-row HScroll on Plane A (Chibiten logo rows 1..16).
	if frame < biosIntroFrames {
		rem := int16(biosIntroFrames - frame) // 64 -> 1
		screen.SetHScrollStripRange(chibiten.PlaneA, 0, 1, 0)
		for r := uint8(1); r < 17; r++ {
			s := sinLookup((frame << 1) + uint32(r)*4)
			off := (s * rem) >> 4
			if (r & 1) != 0 {
				off = -off
			}
			screen.SetHScrollStripRange(chibiten.PlaneA, r, r+1, off)
		}
		screen.SetHScrollStripRange(chibiten.PlaneA, 17, 28, 0)
	} else {
		// Flat upper rows + subtle dreamy shimmer on the cloud rows (13..16).
		screen.SetHScrollStripRange(chibiten.PlaneA, 0, 13, 0)
		for r := uint8(13); r < 17; r++ {
			off := sinLookup((frame>>1)+uint32(r)*6) >> 5
			screen.SetHScrollStripRange(chibiten.PlaneA, r, r+1, off)
		}
		screen.SetHScrollStripRange(chibiten.PlaneA, 17, 28, 0)
	}

	// 2. Per-2-tile-column VScroll on Plane A (cols 0..8 = mascot, cols 9..19 = wordmark).
	mascotBob := sinLookup(frame>>1) >> 4 // gentle +/- 4 px cloud float
	for c := uint8(0); c < 9; c++ {
		screen.SetVScrollColumn(chibiten.PlaneA, c, mascotBob)
	}
	for c := uint8(9); c < chibiten.MaxScrollColumns; c++ {
		// Smooth traveling sine ripple across the "CHIBITEN" chrome letters.
		screen.SetVScrollColumn(chibiten.PlaneA, c, sinLookup((frame>>1)+uint32(c)*4)>>5)
	}

	// 3. Hardware sprites: orbiting sparkles around Chibiten's halo & the gold star,
	// plus two diagonal shooting stars behind the logo.
	screen.ClearSprites()
	for i := uint8(0); i < 4; i++ {
		ang := (frame >> 1) + uint32(i)*16
		sx := int16(96) + ((cosLookup(ang) * 26) >> 6)
		sy := int16(20) - mascotBob + ((sinLookup(ang) * 7) >> 6)
		tile := tileStarBright
		if ((frame>>3)+uint32(i))&1 == 0 {
			tile = tileStarDim
		}
		prio := sinLookup(ang) >= 0
		screen.AddSprite(sx, sy, tile, 1, 1, 3, false, false, prio)
	}

	for i := uint8(0); i < 2; i++ {
		ang := frame + uint32(i)*32
		sx := int16(264) + ((cosLookup(ang) * 16) >> 6)
		sy := int16(46) + ((sinLookup(ang) * 10) >> 6)
		tile := tileStarBright
		if (i & 1) != 0 {
			tile = tileStarDim
		}
		screen.AddSprite(sx, sy, tile, 1, 1, 3, false, false, true)
	}

	shoot1 := int16((frame * 3) & 511)
	if shoot1 < 340 {
		screen.AddSprite(336-shoot1, 8+(shoot1>>2), tileStarBright, 1, 1, 3, false, false, false)
	}
	shoot2 := int16(((frame + 180) * 2) & 511)
	if shoot2 < 340 {
		screen.AddSprite(336-shoot2, 32+(shoot2>>3), tileStarDim, 1, 1, 3, false, false, false)
	}

	// 4. Real-time CRAM palette shimmer: metallic gold glint + twinkling starfield.
	applyCRAMShimmer(screen, frame)
}

// applySubScreenHardwareEffects keeps the parallax starfield and star twinkle alive
// on the CD Player and Memory Manager screens with flat Plane A and hidden sprites.
func applySubScreenHardwareEffects(screen *chibiten.Screen, frame uint32, scrollX int16) {
	applyBackdropParallax(screen, frame, scrollX)
	screen.SetHScrollStripRange(chibiten.PlaneA, 0, 28, 0)
	for c := uint8(0); c < chibiten.MaxScrollColumns; c++ {
		screen.SetVScrollColumn(chibiten.PlaneA, c, 0)
	}
	screen.ClearSprites()
	applyCRAMShimmer(screen, frame)
}

func applyCRAMShimmer(screen *chibiten.Screen, frame uint32) {
	if frame&3 != 0 {
		return
	}
	phase := (frame >> 2) & 31
	if phase < 16 {
		screen.SetPaletteColor(3, uiColStarHi, 7, 7, 7)
		screen.SetPaletteColor(3, uiColStarDim, 2, 3, 5)
	} else {
		screen.SetPaletteColor(3, uiColStarHi, 5, 6, 7)
		screen.SetPaletteColor(3, uiColStarDim, 4, 5, 7)
	}

	switch phase {
	case 0, 1:
		screen.SetPaletteColor(2, 8, 7, 7, 6)
		screen.SetPaletteColor(2, 3, 7, 6, 3)
		screen.SetPaletteColor(2, 10, 5, 4, 1)
	case 2, 3:
		screen.SetPaletteColor(2, 8, 7, 6, 3)
		screen.SetPaletteColor(2, 3, 7, 7, 5)
		screen.SetPaletteColor(2, 10, 6, 5, 2)
	case 4, 5:
		screen.SetPaletteColor(2, 8, 7, 6, 3)
		screen.SetPaletteColor(2, 3, 6, 5, 2)
		screen.SetPaletteColor(2, 10, 7, 6, 3)
	default:
		screen.SetPaletteColor(2, 8, 7, 6, 3)
		screen.SetPaletteColor(2, 3, 6, 5, 2)
		screen.SetPaletteColor(2, 10, 5, 4, 1)
	}
}
