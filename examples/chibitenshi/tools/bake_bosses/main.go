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
	"bytes"
	"fmt"
	"log"
	"strings"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

// Pal2Universal index constants (locked verbatim from GDD-04).
const (
	cTrans   uint8 = 0  // Transparent
	cInk     uint8 = 1  // {0,0,1} Deep navy-black anime outline
	cNavy    uint8 = 2  // {1,1,2} Void-black / cloak deep shadow
	cSlate   uint8 = 3  // {2,2,3} Slate-indigo / cloud shadow / iron
	cWhite   uint8 = 4  // {7,7,7} Snow-white highlight / sclera / feathers / pillow
	cIce     uint8 = 5  // {5,6,7} Soft periwinkle / pillow midtone / steel sheen
	cGold    uint8 = 6  // {7,7,1} Bright lemon-gold / crown / stars / eyes
	cAmber   uint8 = 7  // {7,4,1} Rich warm amber / brass / beak / monocle
	cBronze  uint8 = 8  // {4,2,0} Deep bronze / gold shadow / oak
	cCrimson uint8 = 9  // {7,2,4} Rose-crimson / cape / velvet lining / ruby
	cDarkRed uint8 = 10 // {6,1,2} Deep crimson shadow / furious blush / mouth
	cBlush   uint8 = 11 // {7,5,6} Soft blush-pink / cape specular / tassels
	cEmerald uint8 = 12 // {1,7,3} Bright seafoam-emerald coat highlight
	cTeal    uint8 = 13 // {0,4,3} Rich sea-teal greatcoat body
	cCyan    uint8 = 14 // {2,6,7} Luminous sky-cyan / aura / wind / glow
	cCobalt  uint8 = 15 // {1,3,6} Royal cobalt-indigo / cloud / star-cloak
)

// ---------------------------------------------------------------------------
// 16-Bit Selective Outlining (Sel-Out) & Anti-Jaggy Tables
// ---------------------------------------------------------------------------

// selOutMapBossLit maps Pal2Universal surface indices to hue-shifted lit top/side outline shades.
// Bright surfaces NEVER receive harsh pure-black cInk (1) outlines.
var selOutMapBossLit = [16]uint8{
	cTrans:   cTrans,
	cInk:     cNavy,    // soften adjacent ink to prevent chunky clumps
	cNavy:    cNavy,    // deep shadow stays deep navy
	cSlate:   cNavy,    // slate-indigo -> deep navy
	cWhite:   cIce,     // snow-white clouds/feathers/pillows/pom-poms -> soft periwinkle
	cIce:     cSlate,   // periwinkle -> slate-indigo
	cGold:    cBronze,  // bright gold crowns/bells/keys/trim -> warm bronze
	cAmber:   cBronze,  // warm amber/brass/beak -> warm bronze
	cBronze:  cBronze,  // bronze -> warm bronze
	cCrimson: cDarkRed, // rose-crimson velvet/cape/alarm -> deep crimson
	cDarkRed: cDarkRed, // deep crimson -> deep crimson
	cBlush:   cDarkRed, // blush-pink tassels -> deep crimson
	cEmerald: cTeal,    // bright emerald coat -> sea-teal
	cTeal:    cNavy,    // sea-teal greatcoat -> deep navy
	cCyan:    cCobalt,  // luminous cyan aura/wind/drop -> royal cobalt
	cCobalt:  cSlate,   // royal cobalt cloud/cloak -> slate-indigo
}

// selOutMapBossUnder maps Pal2Universal surface indices to hue-shifted underside outline shades
// for non-ground-contact bottom arcs (crowns, floating pillows, wings, FX, pom-poms).
var selOutMapBossUnder = [16]uint8{
	cTrans:   cTrans,
	cInk:     cInk,
	cNavy:    cInk,     // dark shadow underside -> crisp deep ink
	cSlate:   cNavy,    // slate underside -> deep navy
	cWhite:   cIce,     // white underside -> soft periwinkle
	cIce:     cSlate,   // ice underside -> slate-indigo
	cGold:    cBronze,  // gold underside -> warm bronze
	cAmber:   cBronze,  // amber underside -> warm bronze
	cBronze:  cBronze,  // bronze underside -> warm bronze
	cCrimson: cDarkRed, // crimson underside -> deep crimson
	cDarkRed: cNavy,    // dark crimson underside -> deep navy
	cBlush:   cDarkRed, // blush underside -> deep crimson
	cEmerald: cTeal,    // emerald underside -> sea-teal
	cTeal:    cNavy,    // teal underside -> deep navy
	cCyan:    cCobalt,  // cyan underside -> royal cobalt
	cCobalt:  cNavy,    // cobalt underside -> deep navy
}

// selOutMapWarmFX is used for warm golden/crimson FX (crowns, bells, keys, embers, nightcaps)
// so white specular highlights on gold/red receive warm amber/bronze instead of cool periwinkle.
var selOutMapWarmFX = [16]uint8{
	cTrans:   cTrans,
	cInk:     cBronze,
	cNavy:    cNavy,
	cSlate:   cNavy,
	cWhite:   cIce, // white pom-poms/trim -> soft periwinkle (warm-neighbor check handles gold glints)
	cIce:     cSlate,
	cGold:    cBronze,
	cAmber:   cBronze,
	cBronze:  cBronze,
	cCrimson: cDarkRed,
	cDarkRed: cDarkRed,
	cBlush:   cDarkRed,
	cEmerald: cTeal,
	cTeal:    cNavy,
	cCyan:    cCobalt,
	cCobalt:  cCobalt,
}

func isWarmGold(col uint8) bool {
	return col == cGold || col == cAmber || col == cBronze
}

// applyBossSelOut applies 16-bit hue-shifted selective outlining using bakeart.AutoSelOut,
// softens upper/bright undersides to hue-shifted shades, keeps warm gold speculars warm-outlined,
// and eliminates all 2x2 exterior black doubles via bakeart.PruneExtBlackDoubles.
func applyBossSelOut(c *bakeart.Canvas, litMap, underMap [16]uint8, deepInkY int, allowBrightGroundInk bool) {
	orig := make([]uint8, len(c.Pix))
	copy(orig, c.Pix)
	atOrig := func(x, y int) uint8 {
		if x < 0 || y < 0 || x >= c.W || y >= c.H {
			return 0
		}
		return orig[y*c.W+x]
	}

	bakeart.AutoSelOut(c, litMap, cInk)

	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			if orig[y*c.W+x] != 0 {
				continue
			}
			cur := c.Get(x, y)
			if cur == cTrans {
				continue
			}
			up := atOrig(x, y-1)
			down := atOrig(x, y+1)
			left := atOrig(x-1, y)
			right := atOrig(x+1, y)

			if cur == cIce {
				checkWarm := func(bx, by int) bool {
					if atOrig(bx, by) != cWhite {
						return false
					}
					return isWarmGold(atOrig(bx-1, by)) ||
						isWarmGold(atOrig(bx+1, by)) ||
						isWarmGold(atOrig(bx, by-1)) ||
						isWarmGold(atOrig(bx, by+1))
				}
				if checkWarm(x, y+1) || checkWarm(x-1, y) || checkWarm(x+1, y) || checkWarm(x, y-1) {
					c.Set(x, y, cBronze)
					cur = cBronze
				}
			}

			if cur == cInk && up != 0 && down == 0 && left == 0 && right == 0 {
				isBright := up == cWhite || up == cGold || up == cAmber || up == cBlush || up == cCyan || up == cIce
				if y < deepInkY || (isBright && !allowBrightGroundInk) {
					rep := underMap[up&0x0F]
					if rep != 0 {
						c.Set(x, y, rep)
					}
				}
			}
		}
	}

	bakeart.PruneExtBlackDoubles(c, cInk, func(x, y int) uint8 {
		return cNavy
	})
}

// ---------------------------------------------------------------------------
// Boss FX Drawing Helpers (kept intact for Stage 0/2/4 boss FX banks)
// ---------------------------------------------------------------------------

func drawSpark4(c *bakeart.Canvas, cx, cy, arm int, colCore, colTip uint8) {
	c.FillCircle(cx, cy, 1, colCore)
	for i := -arm; i <= arm; i++ {
		col := colTip
		if i >= -1 && i <= 1 {
			col = colCore
		}
		c.Set(cx+i, cy, col)
		c.Set(cx, cy+i, col)
	}
	c.Set(cx, cy, colCore)
}

func drawCrown(c *bakeart.Canvas, cx, topY, w, h int, tilt int, glint bool) {
	half := w / 2
	bandY := topY + h - 4

	for y := bandY; y <= bandY+3; y++ {
		for x := cx - half; x <= cx+half; x++ {
			dx := x - cx
			ty := y + (dx*tilt)/max(half, 1)
			col := cAmber
			if y == bandY {
				col = cGold
			} else if y == bandY+3 {
				col = cBronze
			}
			c.Set(x, ty, col)
		}
	}
	lx := cx - half + 1
	rx := cx + half - 1
	c.FillTriangle(lx, bandY+1+((-half)*tilt)/max(half, 1), lx+4, bandY+1, lx+1, topY+2-tilt, cGold)
	c.FillTriangle(lx+2, bandY+1, lx+5, bandY+1, lx+1, topY+3-tilt, cAmber)
	c.FillTriangle(cx-4, bandY+1, cx+4, bandY+1, cx+tilt, topY, cGold)
	c.FillTriangle(cx-4, bandY+1, cx-1, bandY+1, cx+tilt, topY+2, cAmber)
	c.FillTriangle(rx-4, bandY+1, rx, bandY+1+(half*tilt)/max(half, 1), rx-1+tilt, topY+2+tilt, cGold)
	c.FillTriangle(rx-2, bandY+1, rx, bandY+1+(half*tilt)/max(half, 1), rx-1+tilt, topY+3+tilt, cBronze)

	c.FillCircle(lx+1, topY+1-tilt, 1, cGold)
	c.FillCircle(cx+tilt, topY, 1, cWhite)
	c.FillCircle(rx-1+tilt, topY+1+tilt, 1, cGold)

	c.FillRect(cx-1, bandY+1, 3, 2, cCrimson)
	c.Set(cx, bandY+1, cWhite)
	c.Set(cx-half+3, bandY+1, cWhite)
	c.Set(cx+half-3, bandY+1, cWhite)

	for x := cx - half; x <= cx+half; x++ {
		dx := x - cx
		ty := bandY + 4 + (dx*tilt)/max(half, 1)
		c.Set(x, ty, cBronze)
	}

	if glint {
		c.FillTriangle(cx-3, bandY+1, cx+3, bandY+1, cx+tilt, topY, cWhite)
		c.FillRect(cx-1, bandY, 3, 2, cWhite)
		c.Set(cx, bandY+1, cCrimson)
		c.Set(cx+tilt, topY-1, cWhite)
		c.Set(cx+tilt, topY-2, cGold)
		c.Set(lx+1, topY-tilt, cWhite)
		c.Set(rx-1+tilt, topY+tilt, cWhite)
	}
}

// ---------------------------------------------------------------------------
// Palette Mask Helpers
// ---------------------------------------------------------------------------

func makeAllowedMask(exclude ...uint8) [16]bool {
	var m [16]bool
	for i := 1; i < 16; i++ {
		m[i] = true
	}
	for _, e := range exclude {
		if e < 16 {
			m[e] = false
		}
	}
	return m
}

// ===========================================================================
// BOSS 1: KING GRUMBLEPUFF (48x40, 12 frames, facing RIGHT, Pal 2 Universal)
// ===========================================================================

func buildKingGrumblepuffFrames() []*bakeart.Canvas {
	sal := [16]float64{
		cInk:     1.05, // crisp grumpy brows, eye rims, mustache lines, F11 spiral eyes!
		cNavy:    1.05,
		cSlate:   1.00,
		cWhite:   1.35, // balanced sclera & fluffy white mustache (doesn't wash out dark brows)
		cIce:     1.00,
		cGold:    1.95, // bright golden irises, crown, cape clasp, sparkle
		cAmber:   1.75, // warm amber eyes & crown shade
		cBronze:  1.10,
		cCrimson: 1.40, // crimson velvet cape, crown ruby
		cDarkRed: 1.30,
		cBlush:   1.15, // subtle cute rosy cheek blush
		cCyan:    1.45,
		cCobalt:  1.15, // rich storm cloud cobalt
	}
	cfg := bossBakeConfig{
		Name: "King Grumblepuff",
		Sheets: []sheetSpec{
			{Path: "examples/chibitenshi/assets/sprites/bosses/grumblepuff.png", Rows: 3, Cols: 4},
		},
		Chroma:      chromaGreen,
		DstW:        48,
		DstH:        40,
		AllowedMask: makeAllowedMask(cEmerald, cTeal), // zero green-fringe bleed into teal/emerald!
		Salience:    sal,
		// Uniform scale anchored on core floating/action poses so Grumblepuff is ~34..36px tall
		// (only wide splayed cape poses F6/F11 gently clamp to fit 48px wide!).
		ScaleFrames:  []int{0, 1, 2, 3, 4, 5, 7, 8, 9, 10},
		GroundFrames: map[int]bool{6: true, 10: true, 11: true},
		GroundY:      39,
		KeepFloatRel: false,
		HoverFrames: map[int]int{
			0: -2,
			1: -3,
			2: -2,
			3: -1,
			4: -2,
			5: -2,
			7: 0,
			8: -2,
			9: -2,
		},
		MaxExtBlack: 30,
	}
	frames := bakeBossFromSheets(cfg)
	// Tiny surgical polish on F11 (deflated defeat) so the downsampled dizzy spiral eyes
	// read unmistakably at 48x40 on Mega Drive hardware.
	if len(frames) > 11 {
		f11 := frames[11]
		// Left dizzy spiral eye (x=23..25, y=31..33)
		f11.Set(23, 31, cNavy)
		f11.Set(24, 31, cWhite)
		f11.Set(25, 31, cInk)
		f11.Set(23, 32, cInk)
		f11.Set(24, 32, cWhite)
		f11.Set(25, 32, cNavy)
		f11.Set(24, 33, cInk)
		// Right dizzy spiral eye (x=30..32, y=31..33)
		f11.Set(30, 31, cInk)
		f11.Set(31, 31, cWhite)
		f11.Set(32, 31, cNavy)
		f11.Set(30, 32, cNavy)
		f11.Set(31, 32, cWhite)
		f11.Set(32, 32, cInk)
		f11.Set(31, 33, cInk)
	}
	return frames
}

// ===========================================================================
// BOSS 2: QUEEN HONEYBELL (48x48, 12 frames, facing RIGHT, Pal 2 Universal)
// ===========================================================================

func buildQueenHoneybellFrames() []*bakeart.Canvas {
	sal := [16]float64{
		cInk:     1.05, // crisp anime eye rims, lashes, bee stripes, F8/F9 dizzy spirals
		cNavy:    1.05,
		cSlate:   1.00,
		cWhite:   1.45, // fluffy neck ruff, translucent wing highlights, eye catchlights
		cIce:     1.10, // translucent ice-white wing midtone
		cGold:    2.00, // golden honeycomb crown, bright amber-gold tunic stripes, scepter, shield
		cAmber:   1.90, // warm amber eyes, honey-dipper orb, honeycomb shading
		cBronze:  1.15,
		cCrimson: 1.65, // crimson ruby crown jewel
		cDarkRed: 1.35,
		cBlush:   1.80, // rosy pink blush cheeks on F10/F11 royal bow
		cCyan:    1.65, // luminous sky-cyan wing shimmer & F3 wind-gust swirls
		cCobalt:  1.10,
	}
	cfg := bossBakeConfig{
		Name: "Queen Honeybell",
		Sheets: []sheetSpec{
			{Path: "examples/chibitenshi/assets/sprites/bosses/honeybell.png", Rows: 3, Cols: 4},
		},
		Chroma:       chromaGreen,
		DstW:         48,
		DstH:         48,
		AllowedMask:  makeAllowedMask(cEmerald, cTeal), // zero green-fringe bleed into teal/emerald!
		Salience:     sal,
		ScaleFrames:  []int{0, 1, 2, 4, 5, 6, 8, 9, 10, 11},
		GroundFrames: map[int]bool{10: true, 11: true},
		GroundY:      47,
		KeepFloatRel: false,
		HoverFrames: map[int]int{
			0: -2,
			1: -1,
			2: -3,
			3: -1,
			4: -2,
			5: -2,
			6: -2,
			7: -1,
			8: -2,
			9: -2,
		},
		MaxExtBlack: 30,
	}
	return bakeBossFromSheets(cfg)
}

// ===========================================================================
// BOSS 3: CAPTAIN TICKTOCK (48x48, 14 frames, facing RIGHT, Pal 2 Universal)
// ===========================================================================

func buildCaptainTicktockFrames() []*bakeart.Canvas {
	sal := [16]float64{
		cInk:     1.05, // crisp eyes, pupils, monocle outline, F12/F13 spiral dizzy eyes!
		cNavy:    1.05,
		cSlate:   1.00,
		cWhite:   1.50, // crisp plume, cravat, sclera, pocket watch face, monocle gleam
		cIce:     1.05,
		cGold:    2.05, // golden monocle, epaulets, wind-up key, hat trim, anchor-watch
		cAmber:   2.05, // fierce amber/orange owl eyes, beak, brass details
		cBronze:  1.15,
		cEmerald: 1.65, // seafoam coat highlight
		cTeal:    1.45, // sea-teal greatcoat
		cCyan:    1.35,
		cCobalt:  1.05,
	}
	cfg := bossBakeConfig{
		Name: "Captain Ticktock",
		Sheets: []sheetSpec{
			{Path: "examples/chibitenshi/assets/sprites/bosses/ticktock.png", Rows: 2, Cols: 7},
		},
		Chroma:      chromaMagenta,
		DstW:        48,
		DstH:        48,
		AllowedMask: makeAllowedMask(cCrimson, cDarkRed, cBlush), // zero magenta-fringe bleed into pink/red!
		Salience:    sal,
		// Shared uniform scale 0.134 keeps upright strut poses ~42..43px tall AND lets F6/F7/F9
		// stay at 100% uniform scale while keeping F8 (89%) and F10 lunge (82%) cohesive!
		ScaleOverride: 0.134,
		GroundFrames: map[int]bool{
			0: true, 1: true, 2: true, 3: true, 4: true, 5: true,
			9: true, 10: true, 11: true, 12: true, 13: true,
		},
		GroundY:     47,
		CenterY:     true, // F6, F7, F8 airborne swoop frames centered cleanly
		MaxExtBlack: 30,
	}
	return bakeBossFromSheets(cfg)
}

// ===========================================================================
// BOSS 3: COUNT NEMU (64x56, 16 frames, facing RIGHT, Pal 2 Universal)
// ===========================================================================

func buildCountNemuFrames() []*bakeart.Canvas {
	sal := [16]float64{
		cInk:     1.05, // crisp sleepy eyelids, pupils, monocle rim, F8/F9 closed eye arcs!
		cNavy:    1.05,
		cSlate:   1.00,
		cWhite:   1.35, // balanced snow-white owl face, sclera, pillow, pom-pom
		cIce:     1.00,
		cGold:    2.00, // golden nightcap, monocle, owl eyes, cloak stars, tassels, bell
		cAmber:   1.85, // warm amber beak, monocle shade, bell shading, owl feet
		cBronze:  1.15,
		cCrimson: 1.55, // crimson inner cloak collar, open mouth
		cDarkRed: 1.35,
		cBlush:   1.85, // adorable rosy blush cheeks on F15!
		cCyan:    1.95, // luminous cyan sparkles & lullaby aura ribbons
		cCobalt:  1.25, // starry royal-indigo cloak
	}
	cfg := bossBakeConfig{
		Name: "Count Nemu",
		Sheets: []sheetSpec{
			{Path: "examples/chibitenshi/assets/sprites/bosses/nemu_a.png", Rows: 2, Cols: 4},
			{Path: "examples/chibitenshi/assets/sprites/bosses/nemu_b.png", Rows: 2, Cols: 4},
		},
		Chroma:       chromaGreen,
		DstW:         64,
		DstH:         56,
		AllowedMask:  makeAllowedMask(cEmerald, cTeal), // zero green-fringe bleed into teal/emerald!
		Salience:     sal,
		ScaleFrames:  []int{0, 1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 14, 15},
		GroundFrames: map[int]bool{},
		GroundY:      53, // consistent pillow-cloud baseline across all 16 frames (zero row-1 jump!)
		KeepFloatRel: false,
		HoverFrames: map[int]int{
			0:  0,
			1:  -1,
			2:  2, // tall hovering owl+pillow fills 0..55 cleanly
			3:  0,
			11: 2, // tall tornado swirl fills 0..55 cleanly
		},
		MaxExtBlack: 30,
	}
	frames := bakeBossFromSheets(cfg)
	// Tiny surgical eye & beak polish on F15 (bare-headed wide-awake owl in ending parade)
	// so both golden anime eyes have crisp pupils + white catchlights and a warm amber beak.
	if len(frames) > 15 {
		f15 := frames[15]
		// Left golden anime eye (x=29..32, y=22..25)
		f15.Set(30, 22, cAmber)
		f15.Set(31, 22, cInk)
		f15.Set(30, 23, cWhite)
		f15.Set(31, 23, cInk)
		f15.Set(32, 23, cAmber)
		f15.Set(30, 24, cGold)
		f15.Set(31, 24, cInk)
		f15.Set(32, 24, cGold)
		// Right golden anime eye (x=38..41, y=22..25)
		f15.Set(39, 22, cInk)
		f15.Set(40, 22, cAmber)
		f15.Set(38, 23, cWhite)
		f15.Set(39, 23, cInk)
		f15.Set(40, 23, cAmber)
		f15.Set(39, 24, cInk)
		f15.Set(40, 24, cGold)
		// Crisp little owl beak
		f15.Set(35, 25, cAmber)
		f15.Set(36, 25, cGold)
		f15.Set(35, 26, cBronze)
		f15.Set(36, 26, cAmber)
	}
	return frames
}

// ===========================================================================
// BOSS FX SPRITES (Stage 0 King GP, Stage 2 Ticktock, Stage 4 Count Nemu)
// ===========================================================================

func buildKingGrumbleFX() ([]*bakeart.Canvas, []string, []byte) {
	// 16 tiles total:
	// 0..7: Ground shockwave cloud puff (16x16 x 2f)
	// 8..9: Falling mini-raindrop/spark (8x8 x 2f)
	// 10..13: Bouncing golden crown prop (16x16 x 1f)
	// 14..15: Zero padding (2 tiles)

	var canvases []*bakeart.Canvas
	var labels []string
	var raw []byte

	swMap := selOutMapBossLit
	swMap[cIce] = cCobalt
	swMap[cCyan] = cCobalt
	swUnder := selOutMapBossUnder
	swUnder[cIce] = cCobalt
	swUnder[cCyan] = cCobalt
	swUnder[cWhite] = cIce

	sw0 := bakeart.NewCanvas(16, 16)
	sw0.FillEllipse(7, 11, 5, 3, cIce)
	sw0.FillEllipse(10, 9, 4, 4, cWhite)
	sw0.FillEllipse(5, 11, 3, 2, cCyan)
	sw0.FillEllipse(11, 7, 2, 2, cWhite)
	sw0.DrawLine(6, 12, 12, 12, cCyan)
	sw0.DrawLine(9, 8, 12, 10, cIce)
	applyBossSelOut(sw0, swMap, swUnder, 999, false)
	canvases = append(canvases, sw0)
	labels = append(labels, "KGP FX SW0")
	raw = append(raw, bakeart.EncodeSpriteColMajor(sw0)...)

	sw1 := bakeart.NewCanvas(16, 16)
	sw1.FillEllipse(8, 11, 6, 3, cIce)
	sw1.FillEllipse(11, 7, 3, 5, cWhite)
	sw1.FillEllipse(4, 11, 3, 2, cCyan)
	sw1.FillEllipse(9, 6, 3, 2, cWhite)
	sw1.FillEllipse(8, 10, 4, 2, cCyan)
	sw1.Set(11, 5, cWhite)
	sw1.Set(12, 6, cCyan)
	applyBossSelOut(sw1, swMap, swUnder, 999, false)
	canvases = append(canvases, sw1)
	labels = append(labels, "KGP FX SW1")
	raw = append(raw, bakeart.EncodeSpriteColMajor(sw1)...)

	dropMap := [16]uint8{
		cTrans: cTrans,
		cWhite: cCobalt,
		cIce:   cCobalt,
		cCyan:  cCobalt,
		cGold:  cCobalt,
		cAmber: cBronze,
	}
	sp0 := bakeart.NewCanvas(8, 8)
	sp0.FillCircle(4, 4, 2, cCyan)
	sp0.Set(4, 1, cCyan)
	sp0.Set(4, 2, cWhite)
	sp0.Set(4, 4, cGold)
	sp0.Set(3, 3, cWhite)
	applyBossSelOut(sp0, dropMap, dropMap, 999, false)
	canvases = append(canvases, sp0)
	labels = append(labels, "KGP SPK0")
	raw = append(raw, bakeart.EncodeSpriteColMajor(sp0)...)

	sp1 := bakeart.NewCanvas(8, 8)
	sp1.FillCircle(4, 4, 2, cGold)
	sp1.Set(4, 1, cWhite)
	sp1.Set(4, 2, cGold)
	sp1.Set(4, 4, cWhite)
	sp1.Set(3, 5, cCyan)
	sp1.Set(5, 5, cCyan)
	applyBossSelOut(sp1, dropMap, dropMap, 999, false)
	canvases = append(canvases, sp1)
	labels = append(labels, "KGP SPK1")
	raw = append(raw, bakeart.EncodeSpriteColMajor(sp1)...)

	cr := bakeart.NewCanvas(16, 16)
	drawCrown(cr, 8, 4, 10, 8, 0, false)
	applyBossSelOut(cr, selOutMapWarmFX, selOutMapWarmFX, 999, false)
	canvases = append(canvases, cr)
	labels = append(labels, "KGP CROWN")
	raw = append(raw, bakeart.EncodeSpriteColMajor(cr)...)

	raw = append(raw, make([]byte, 2*32)...)
	return canvases, labels, raw
}

func buildHoneybellFX() ([]*bakeart.Canvas, []string, []byte) {
	// 16 tiles total:
	// 0..7:   Golden Honeycomb Hex Shield / Nectar Wave Bolt (16x16 x 2f)
	// 8..9:   Golden Nectar Droplet / Pollen Spark (8x8 x 2f)
	// 10..13: Royal Honeybell Crown / Wind Gust Swirl (16x16 x 1f)
	// 14..15: Zero padding (2 tiles)

	var canvases []*bakeart.Canvas
	var labels []string
	var raw []byte

	// Frame 0: Golden Honeycomb Hex Shield / Nectar Wave Bolt
	hx0 := bakeart.NewCanvas(16, 16)
	// Outer hexagonal silhouette
	hx0.FillTriangle(8, 1, 2, 5, 14, 5, cAmber)
	hx0.FillRect(2, 5, 13, 7, cAmber)
	hx0.FillTriangle(8, 14, 2, 11, 14, 11, cAmber)
	// Inner glowing honeycomb core
	hx0.FillTriangle(8, 3, 4, 6, 12, 6, cGold)
	hx0.FillRect(4, 6, 9, 5, cGold)
	hx0.FillTriangle(8, 13, 4, 10, 12, 10, cGold)
	// Inner hex cell facet lines
	hx0.DrawLine(6, 5, 10, 5, cBronze)
	hx0.DrawLine(5, 8, 7, 10, cBronze)
	hx0.DrawLine(11, 8, 9, 10, cBronze)
	hx0.DrawLine(7, 10, 9, 10, cBronze)
	// Specular honey glint
	hx0.FillRect(6, 6, 3, 2, cWhite)
	hx0.Set(9, 7, cGold)
	hx0.Set(8, 3, cWhite)
	applyBossSelOut(hx0, selOutMapWarmFX, selOutMapWarmFX, 999, false)
	canvases = append(canvases, hx0)
	labels = append(labels, "HNY HEX0")
	raw = append(raw, bakeart.EncodeSpriteColMajor(hx0)...)

	// Frame 1: Pulsing Golden Honeycomb Hex with bright specular rim
	hx1 := bakeart.NewCanvas(16, 16)
	hx1.FillTriangle(8, 1, 2, 5, 14, 5, cGold)
	hx1.FillRect(2, 5, 13, 7, cGold)
	hx1.FillTriangle(8, 14, 2, 11, 14, 11, cGold)
	hx1.FillTriangle(8, 3, 4, 6, 12, 6, cAmber)
	hx1.FillRect(4, 6, 9, 5, cAmber)
	hx1.FillTriangle(8, 13, 4, 10, 12, 10, cAmber)
	// Bright center hex cell
	hx1.FillCircle(8, 8, 2, cGold)
	hx1.Set(8, 7, cWhite)
	hx1.Set(7, 8, cWhite)
	hx1.Set(8, 2, cWhite)
	hx1.Set(4, 5, cWhite)
	hx1.Set(12, 5, cWhite)
	applyBossSelOut(hx1, selOutMapWarmFX, selOutMapWarmFX, 999, false)
	canvases = append(canvases, hx1)
	labels = append(labels, "HNY HEX1")
	raw = append(raw, bakeart.EncodeSpriteColMajor(hx1)...)

	// 8x8 x 2f: Golden Nectar Droplet / Pollen Spark
	nectarMap := [16]uint8{
		cTrans:  cTrans,
		cWhite:  cAmber,
		cGold:   cBronze,
		cAmber:  cBronze,
		cBronze: cBronze,
	}
	dr0 := bakeart.NewCanvas(8, 8)
	dr0.FillCircle(4, 4, 2, cAmber)
	dr0.Set(4, 1, cGold)
	dr0.Set(4, 2, cGold)
	dr0.Set(3, 3, cWhite)
	dr0.Set(4, 4, cGold)
	applyBossSelOut(dr0, nectarMap, nectarMap, 999, false)
	canvases = append(canvases, dr0)
	labels = append(labels, "HNY DRP0")
	raw = append(raw, bakeart.EncodeSpriteColMajor(dr0)...)

	dr1 := bakeart.NewCanvas(8, 8)
	dr1.FillCircle(4, 4, 2, cGold)
	dr1.Set(4, 1, cWhite)
	dr1.Set(4, 6, cAmber)
	dr1.Set(1, 4, cAmber)
	dr1.Set(6, 4, cAmber)
	dr1.Set(4, 4, cWhite)
	applyBossSelOut(dr1, nectarMap, nectarMap, 999, false)
	canvases = append(canvases, dr1)
	labels = append(labels, "HNY DRP1")
	raw = append(raw, bakeart.EncodeSpriteColMajor(dr1)...)

	// 16x16 x 1f: Royal Honeybell Crown + Wind Gust Swirl
	cr := bakeart.NewCanvas(16, 16)
	drawCrown(cr, 8, 2, 10, 8, 0, true)
	// Subtle luminous cyan wind-gust swirl beneath the crown
	cr.DrawLine(3, 12, 12, 12, cCyan)
	cr.DrawLine(5, 13, 10, 13, cWhite)
	cr.Set(2, 11, cCyan)
	cr.Set(13, 11, cCyan)
	applyBossSelOut(cr, selOutMapWarmFX, selOutMapWarmFX, 999, false)
	canvases = append(canvases, cr)
	labels = append(labels, "HNY CRWN")
	raw = append(raw, bakeart.EncodeSpriteColMajor(cr)...)

	raw = append(raw, make([]byte, 2*32)...)
	return canvases, labels, raw
}

func buildTicktockFX() ([]*bakeart.Canvas, []string, []byte) {
	// 16 tiles total:
	// 0..7: Swinging brass anchor-bell (16x16 x 2f)
	// 8..9: Lantern ember burst (8x8 x 2f)
	// 10..13: Spinning golden wind-up key (16x16 x 1f)
	// 14..15: Zero padding (2 tiles)

	var canvases []*bakeart.Canvas
	var labels []string
	var raw []byte

	ab0 := bakeart.NewCanvas(16, 16)
	ab0.FillCircle(7, 3, 2, cGold)
	ab0.Set(7, 3, cBronze)
	ab0.FillTriangle(7, 4, 2, 11, 12, 12, cAmber)
	ab0.FillTriangle(7, 4, 5, 11, 11, 11, cGold)
	ab0.DrawLine(7, 5, 9, 10, cWhite)
	ab0.DrawLine(2, 11, 12, 12, cBronze)
	ab0.Set(2, 10, cGold)
	ab0.Set(12, 11, cGold)
	ab0.FillCircle(8, 13, 1, cBronze)
	ab0.Set(8, 13, cGold)
	applyBossSelOut(ab0, selOutMapWarmFX, selOutMapWarmFX, 999, false)
	canvases = append(canvases, ab0)
	labels = append(labels, "TCK BELL0")
	raw = append(raw, bakeart.EncodeSpriteColMajor(ab0)...)

	ab1 := bakeart.NewCanvas(16, 16)
	ab1.FillCircle(8, 3, 2, cGold)
	ab1.Set(8, 3, cBronze)
	ab1.FillTriangle(8, 4, 3, 12, 13, 11, cAmber)
	ab1.FillTriangle(8, 4, 5, 11, 12, 10, cGold)
	ab1.DrawLine(8, 5, 11, 10, cWhite)
	ab1.DrawLine(3, 12, 13, 11, cBronze)
	ab1.Set(3, 11, cGold)
	ab1.Set(13, 10, cGold)
	ab1.FillCircle(7, 13, 1, cBronze)
	ab1.Set(7, 13, cGold)
	applyBossSelOut(ab1, selOutMapWarmFX, selOutMapWarmFX, 999, false)
	canvases = append(canvases, ab1)
	labels = append(labels, "TCK BELL1")
	raw = append(raw, bakeart.EncodeSpriteColMajor(ab1)...)

	emberMap := [16]uint8{
		cTrans:   cTrans,
		cWhite:   cAmber,
		cGold:    cAmber,
		cAmber:   cDarkRed,
		cCrimson: cDarkRed,
		cDarkRed: cDarkRed,
	}
	em0 := bakeart.NewCanvas(8, 8)
	em0.FillCircle(4, 4, 2, cCrimson)
	em0.Set(4, 1, cAmber)
	em0.Set(4, 6, cAmber)
	em0.Set(1, 4, cAmber)
	em0.Set(6, 4, cAmber)
	em0.FillCircle(4, 4, 1, cGold)
	em0.Set(4, 4, cWhite)
	applyBossSelOut(em0, emberMap, emberMap, 999, false)
	canvases = append(canvases, em0)
	labels = append(labels, "TCK EMB0")
	raw = append(raw, bakeart.EncodeSpriteColMajor(em0)...)

	em1 := bakeart.NewCanvas(8, 8)
	em1.FillCircle(4, 4, 2, cAmber)
	em1.Set(2, 2, cCrimson)
	em1.Set(6, 2, cCrimson)
	em1.Set(2, 6, cCrimson)
	em1.Set(6, 6, cCrimson)
	em1.FillCircle(4, 4, 1, cWhite)
	em1.Set(4, 3, cGold)
	applyBossSelOut(em1, emberMap, emberMap, 999, false)
	canvases = append(canvases, em1)
	labels = append(labels, "TCK EMB1")
	raw = append(raw, bakeart.EncodeSpriteColMajor(em1)...)

	wk := bakeart.NewCanvas(16, 16)
	wk.FillCircle(5, 5, 3, cGold)
	wk.FillCircle(5, 5, 1, cBronze)
	wk.Set(4, 3, cWhite)
	wk.FillCircle(10, 5, 3, cGold)
	wk.FillCircle(10, 5, 1, cBronze)
	wk.Set(11, 3, cWhite)
	wk.FillRect(7, 6, 2, 8, cAmber)
	wk.DrawLine(7, 6, 7, 13, cGold)
	wk.FillRect(8, 11, 3, 2, cGold)
	wk.Set(10, 12, cBronze)
	applyBossSelOut(wk, selOutMapWarmFX, selOutMapWarmFX, 999, false)
	canvases = append(canvases, wk)
	labels = append(labels, "TCK KEY")
	raw = append(raw, bakeart.EncodeSpriteColMajor(wk)...)

	raw = append(raw, make([]byte, 2*32)...)
	return canvases, labels, raw
}

func buildCountNemuFX() ([]*bakeart.Canvas, []string, []byte) {
	// 32 tiles total:
	// 0..7:   Bouncy Pillow-Bolt (16x16 x 2f)
	// 8..15:  Alarm-Bell Orb (16x16 x 2f)
	// 16..23: Teleport Reticle (16x16 x 2f)
	// 24..31: Flying Golden Nightcap (16x16 x 2f)

	var canvases []*bakeart.Canvas
	var labels []string
	var raw []byte

	pillowMap := selOutMapBossLit
	pillowMap[cWhite] = cIce
	pillowMap[cIce] = cIce
	pillowMap[cCyan] = cIce
	pillowUnder := selOutMapBossUnder
	pillowUnder[cWhite] = cIce
	pillowUnder[cIce] = cSlate
	pillowUnder[cCyan] = cCobalt

	pb0 := bakeart.NewCanvas(16, 16)
	pb0.FillEllipse(8, 8, 5, 4, cIce)
	pb0.FillEllipse(8, 7, 4, 3, cWhite)
	pb0.DrawLine(5, 11, 11, 11, cCyan)
	pb0.Set(8, 8, cGold)
	pb0.Set(7, 8, cAmber)
	pb0.Set(9, 8, cAmber)
	pb0.FillRect(2, 4, 2, 2, cBlush)
	pb0.FillRect(12, 4, 2, 2, cBlush)
	pb0.FillRect(2, 10, 2, 2, cCrimson)
	pb0.FillRect(12, 10, 2, 2, cCrimson)
	applyBossSelOut(pb0, pillowMap, pillowUnder, 999, false)
	canvases = append(canvases, pb0)
	labels = append(labels, "NEMU PLW0")
	raw = append(raw, bakeart.EncodeSpriteColMajor(pb0)...)

	pb1 := bakeart.NewCanvas(16, 16)
	pb1.FillEllipse(8, 8, 4, 5, cIce)
	pb1.FillEllipse(9, 7, 3, 4, cWhite)
	pb1.DrawLine(5, 11, 10, 12, cCyan)
	pb1.Set(8, 8, cGold)
	pb1.Set(8, 7, cWhite)
	pb1.FillRect(4, 2, 2, 2, cBlush)
	pb1.FillRect(10, 2, 2, 2, cBlush)
	pb1.FillRect(4, 12, 2, 2, cCrimson)
	pb1.FillRect(10, 12, 2, 2, cCrimson)
	applyBossSelOut(pb1, pillowMap, pillowUnder, 999, false)
	canvases = append(canvases, pb1)
	labels = append(labels, "NEMU PLW1")
	raw = append(raw, bakeart.EncodeSpriteColMajor(pb1)...)

	al0 := bakeart.NewCanvas(16, 16)
	al0.FillCircle(4, 4, 2, cGold)
	al0.FillCircle(11, 3, 2, cGold)
	al0.DrawLine(6, 3, 9, 3, cAmber)
	al0.FillCircle(8, 9, 5, cCrimson)
	al0.FillCircle(8, 9, 4, cAmber)
	al0.FillCircle(8, 9, 3, cWhite)
	al0.DrawLine(8, 9, 8, 7, cInk)
	al0.DrawLine(8, 9, 10, 9, cInk)
	al0.FillRect(4, 13, 2, 2, cGold)
	al0.FillRect(10, 13, 2, 2, cGold)
	applyBossSelOut(al0, selOutMapWarmFX, selOutMapWarmFX, 999, false)
	canvases = append(canvases, al0)
	labels = append(labels, "NEMU ALM0")
	raw = append(raw, bakeart.EncodeSpriteColMajor(al0)...)

	al1 := bakeart.NewCanvas(16, 16)
	al1.FillCircle(4, 3, 2, cWhite)
	al1.Set(4, 4, cGold)
	al1.FillCircle(11, 4, 2, cWhite)
	al1.Set(11, 5, cGold)
	al1.DrawLine(6, 3, 9, 3, cGold)
	al1.FillCircle(8, 9, 5, cGold)
	al1.FillCircle(8, 9, 4, cCrimson)
	al1.FillCircle(8, 9, 3, cWhite)
	al1.DrawLine(8, 9, 6, 8, cInk)
	al1.DrawLine(8, 9, 9, 7, cInk)
	al1.FillRect(4, 13, 2, 2, cAmber)
	al1.FillRect(10, 13, 2, 2, cAmber)
	applyBossSelOut(al1, selOutMapWarmFX, selOutMapWarmFX, 999, false)
	canvases = append(canvases, al1)
	labels = append(labels, "NEMU ALM1")
	raw = append(raw, bakeart.EncodeSpriteColMajor(al1)...)

	reticleMap := [16]uint8{
		cTrans:  cTrans,
		cNavy:   cCobalt,
		cSlate:  cCobalt,
		cWhite:  cCobalt,
		cIce:    cCobalt,
		cGold:   cCobalt,
		cAmber:  cCobalt,
		cCyan:   cCobalt,
		cCobalt: cCobalt,
	}
	tr0 := bakeart.NewCanvas(16, 16)
	tr0.FillCircle(8, 8, 6, cCobalt)
	tr0.FillCircle(8, 8, 5, cNavy)
	tr0.DrawLine(6, 2, 10, 2, cCyan)
	tr0.DrawLine(6, 14, 10, 14, cCyan)
	tr0.DrawLine(2, 6, 2, 10, cCyan)
	tr0.DrawLine(14, 6, 14, 10, cCyan)
	drawSpark4(tr0, 8, 8, 5, cWhite, cGold)
	tr0.Set(7, 7, cGold)
	tr0.Set(9, 7, cGold)
	tr0.Set(7, 9, cGold)
	tr0.Set(9, 9, cGold)
	applyBossSelOut(tr0, reticleMap, reticleMap, 999, false)
	canvases = append(canvases, tr0)
	labels = append(labels, "NEMU TEL0")
	raw = append(raw, bakeart.EncodeSpriteColMajor(tr0)...)

	tr1 := bakeart.NewCanvas(16, 16)
	tr1.FillCircle(8, 8, 6, cCyan)
	tr1.FillCircle(8, 8, 5, cCobalt)
	tr1.FillCircle(8, 8, 3, cNavy)
	tr1.DrawLine(3, 3, 13, 13, cGold)
	tr1.DrawLine(13, 3, 3, 13, cGold)
	tr1.DrawLine(5, 5, 11, 11, cWhite)
	tr1.DrawLine(11, 5, 5, 11, cWhite)
	tr1.FillCircle(8, 8, 1, cWhite)
	applyBossSelOut(tr1, reticleMap, reticleMap, 999, false)
	canvases = append(canvases, tr1)
	labels = append(labels, "NEMU TEL1")
	raw = append(raw, bakeart.EncodeSpriteColMajor(tr1)...)

	capFXMap := selOutMapWarmFX
	capFXMap[cGold] = cDarkRed
	capFXMap[cAmber] = cDarkRed
	capFXMap[cBronze] = cDarkRed
	nc0 := bakeart.NewCanvas(16, 16)
	nc0.FillTriangle(3, 12, 13, 12, 7, 3, cCrimson)
	nc0.FillTriangle(5, 11, 11, 11, 7, 4, cGold)
	nc0.FillTriangle(3, 12, 7, 12, 7, 4, cAmber)
	nc0.FillRect(3, 11, 11, 2, cWhite)
	nc0.DrawLine(3, 13, 13, 13, cIce)
	nc0.Set(9, 8, cWhite)
	nc0.FillCircle(3, 5, 2, cWhite)
	nc0.DrawLine(4, 5, 7, 3, cCrimson)
	nc0.Set(2, 6, cIce)
	applyBossSelOut(nc0, capFXMap, capFXMap, 999, false)
	canvases = append(canvases, nc0)
	labels = append(labels, "NEMU CAP0")
	raw = append(raw, bakeart.EncodeSpriteColMajor(nc0)...)

	nc1 := bakeart.NewCanvas(16, 16)
	nc1.FillTriangle(1, 10, 10, 13, 9, 3, cCrimson)
	nc1.FillTriangle(3, 10, 9, 12, 9, 4, cGold)
	nc1.FillTriangle(1, 10, 5, 11, 9, 4, cAmber)
	nc1.DrawLine(1, 10, 10, 13, cWhite)
	nc1.DrawLine(1, 11, 10, 14, cIce)
	nc1.Set(6, 8, cWhite)
	nc1.FillCircle(12, 5, 2, cWhite)
	nc1.DrawLine(9, 3, 11, 5, cCrimson)
	nc1.Set(12, 6, cIce)
	applyBossSelOut(nc1, capFXMap, capFXMap, 999, false)
	canvases = append(canvases, nc1)
	labels = append(labels, "NEMU CAP1")
	raw = append(raw, bakeart.EncodeSpriteColMajor(nc1)...)

	return canvases, labels, raw
}

// ===========================================================================
// Audit, Encode, Round-Trip Verify, Codegen, and QA Sheet
// ===========================================================================

var (
	totalHygieneErrors int
	bossSelOutOpts     = bakeart.SelOutOpts{MaxBlackExtPct: 35}
)

func auditAndEncodeBoss(name string, frames []*bakeart.Canvas, pieces []bakeart.SpritePiece, expectBytes int) ([]byte, []*bakeart.Canvas) {
	var encoded []byte
	decoded := make([]*bakeart.Canvas, len(frames))
	stride := 0
	for _, p := range pieces {
		stride += p.WTiles * p.HTiles * 32
	}
	minB, maxB, maxD := 100, 0, 0
	maxH, maxS := 0, 0
	for i, c := range frames {
		v2 := bakeart.AuditSpriteV2(c, bossSelOutOpts)
		if v2.Hygiene.InteriorHoleCount > maxH {
			maxH = v2.Hygiene.InteriorHoleCount
		}
		if v2.Hygiene.StrayPixelCount > maxS {
			maxS = v2.Hygiene.StrayPixelCount
		}
		if v2.SelOut.BlackExteriorPct < minB {
			minB = v2.SelOut.BlackExteriorPct
		}
		if v2.SelOut.BlackExteriorPct > maxB {
			maxB = v2.SelOut.BlackExteriorPct
		}
		if v2.SelOut.ExtBlackDoubleCount > maxD {
			maxD = v2.SelOut.ExtBlackDoubleCount
		}
		if !v2.Pass {
			fmt.Printf("AUDIT V2 FAIL %s frame %d: %s\n", name, i, strings.Join(v2.Reasons, "; "))
			totalHygieneErrors++
		}
		fb := bakeart.EncodeMultiSprite(c, pieces)
		if len(fb) != stride {
			log.Fatalf("%s frame %d: encoded %d bytes, want %d", name, i, len(fb), stride)
		}
		dec := bakeart.DecodeMultiSprite(fb, c.W, c.H, pieces)
		if !bytes.Equal(dec.Pix, c.Pix) {
			log.Fatalf("%s frame %d: round-trip decode mismatch!", name, i)
		}
		encoded = append(encoded, fb...)
		decoded[i] = dec
	}
	if len(encoded) != expectBytes {
		log.Fatalf("%s total bytes = %d, want %d", name, len(encoded), expectBytes)
	}
	fmt.Printf("OK %-20s %2d frames | %5d bytes | H:%d S:%d B:%2d%%..%2d%% D:%d\n",
		name, len(frames), len(encoded), maxH, maxS, minB, maxB, maxD)
	return encoded, decoded
}

func auditFX(name string, canvases []*bakeart.Canvas, raw []byte, expectBytes int) {
	if len(raw) != expectBytes {
		log.Fatalf("%s FX bytes = %d, want %d", name, len(raw), expectBytes)
	}
	minB, maxB, maxD := 100, 0, 0
	for i, c := range canvases {
		v2 := bakeart.AuditSpriteV2(c, bossSelOutOpts)
		if v2.SelOut.BlackExteriorPct < minB {
			minB = v2.SelOut.BlackExteriorPct
		}
		if v2.SelOut.BlackExteriorPct > maxB {
			maxB = v2.SelOut.BlackExteriorPct
		}
		if v2.SelOut.ExtBlackDoubleCount > maxD {
			maxD = v2.SelOut.ExtBlackDoubleCount
		}
		if !v2.Pass {
			fmt.Printf("AUDIT V2 FAIL %s FX #%d: %s\n", name, i, strings.Join(v2.Reasons, "; "))
			totalHygieneErrors++
		}
	}
	fmt.Printf("OK %-20s %2d items  | %5d bytes | B:%2d%%..%2d%% D:%d\n", name+" FX", len(canvases), len(raw), minB, maxB, maxD)
}

func generateArtBossesGo(outPath string, kgRaw, hbRaw, ttRaw, cnRaw, kgFX, hbFX, ttFX, cnFX []byte) error {
	var sb strings.Builder
	sb.WriteString(bakeart.ApacheHeader)
	sb.WriteString("\n// Code generated by examples/chibitenshi/tools/bake_bosses; DO NOT EDIT.\n\n")
	sb.WriteString("package main\n\n")
	sb.WriteString("const (\n")
	sb.WriteString("\ttileSlotBoss   uint16 = 1247 // 1247..1302: dynamic 56-tile Boss DMA slot\n")
	sb.WriteString("\ttileBossFXBase uint16 = 1303 // 1303..1334: 32-tile swappable active Boss FX\n")
	sb.WriteString(")\n\n")

	sb.WriteString("// King Grumblepuff: 48x40, 12 frames x 30 tiles x 32 B = 11,520 bytes.\n")
	sb.WriteString(bakeart.FormatGoStringConst("kingGrumbleFrames", kgRaw))
	sb.WriteString("\n")
	sb.WriteString("// Queen Honeybell: 48x48, 12 frames x 36 tiles x 32 B = 13,824 bytes.\n")
	sb.WriteString(bakeart.FormatGoStringConst("queenHoneybellFrames", hbRaw))
	sb.WriteString("\n")
	sb.WriteString("// Captain Ticktock: 48x48, 14 frames x 36 tiles x 32 B = 16,128 bytes.\n")
	sb.WriteString(bakeart.FormatGoStringConst("captainTicktockFrames", ttRaw))
	sb.WriteString("\n")
	sb.WriteString("// Count Nemu: 64x56, 16 frames x 56 tiles x 32 B = 28,672 bytes.\n")
	sb.WriteString(bakeart.FormatGoStringConst("countNemuFrames", cnRaw))
	sb.WriteString("\n")
	sb.WriteString("// Stage 0 Boss FX (King Grumblepuff): 16 tiles x 32 B = 512 bytes.\n")
	sb.WriteString(bakeart.FormatGoStringConst("bossFXKingGrumble", kgFX))
	sb.WriteString("\n")
	sb.WriteString("// Stage 1 Boss FX (Queen Honeybell): 16 tiles x 32 B = 512 bytes.\n")
	sb.WriteString(bakeart.FormatGoStringConst("bossFXHoneybell", hbFX))
	sb.WriteString("\n")
	sb.WriteString("// Stage 2 Boss FX (Captain Ticktock): 16 tiles x 32 B = 512 bytes.\n")
	sb.WriteString(bakeart.FormatGoStringConst("bossFXTicktock", ttFX))
	sb.WriteString("\n")
	sb.WriteString("// Stage 4 Boss FX (Count Nemu): 32 tiles x 32 B = 1,024 bytes.\n")
	sb.WriteString(bakeart.FormatGoStringConst("bossFXCountNemu", cnFX))

	return bakeart.WriteFormattedGo(outPath, []byte(sb.String()))
}

func makeRow(prefix string, canvases []*bakeart.Canvas, startIdx int, showBase bool) []bakeart.QACell {
	row := make([]bakeart.QACell, len(canvases))
	for i, c := range canvases {
		row[i] = bakeart.QACell{
			Label:        fmt.Sprintf("%s F%d", prefix, startIdx+i),
			Canvas:       c,
			Pal:          bakeart.Pal2Universal,
			ShowBaseline: showBase,
			ShowSelOut:   true,
			SelOutOpts:   bossSelOutOpts,
		}
	}
	return row
}

func makeFXRow(canvases []*bakeart.Canvas, labels []string) []bakeart.QACell {
	row := make([]bakeart.QACell, len(canvases))
	for i, c := range canvases {
		row[i] = bakeart.QACell{
			Label:        labels[i],
			Canvas:       c,
			Pal:          bakeart.Pal2Universal,
			ShowBaseline: false,
			ShowSelOut:   true,
			SelOutOpts:   bossSelOutOpts,
		}
	}
	return row
}

func main() {
	kgFrames := buildKingGrumblepuffFrames()
	hbFrames := buildQueenHoneybellFrames()
	ttFrames := buildCaptainTicktockFrames()
	cnFrames := buildCountNemuFrames()

	kgRaw, kgDec := auditAndEncodeBoss("King Grumblepuff", kgFrames, bakeart.PiecesBossKing48x40, 11520)
	hbRaw, hbDec := auditAndEncodeBoss("Queen Honeybell", hbFrames, bakeart.PiecesBossTick48x48, 13824)
	ttRaw, ttDec := auditAndEncodeBoss("Captain Ticktock", ttFrames, bakeart.PiecesBossTick48x48, 16128)
	cnRaw, cnDec := auditAndEncodeBoss("Count Nemu", cnFrames, bakeart.PiecesBossNemu64x56, 28672)

	kgFXCanvases, kgFXLabels, kgFXRaw := buildKingGrumbleFX()
	hbFXCanvases, hbFXLabels, hbFXRaw := buildHoneybellFX()
	ttFXCanvases, ttFXLabels, ttFXRaw := buildTicktockFX()
	cnFXCanvases, cnFXLabels, cnFXRaw := buildCountNemuFX()

	auditFX("King Grumblepuff", kgFXCanvases, kgFXRaw, 512)
	auditFX("Queen Honeybell", hbFXCanvases, hbFXRaw, 512)
	auditFX("Captain Ticktock", ttFXCanvases, ttFXRaw, 512)
	auditFX("Count Nemu", cnFXCanvases, cnFXRaw, 1024)

	for _, f := range []int{6, 10, 11} {
		if a := kgDec[f].AuditSprite(); a.MaxY != 39 {
			fmt.Printf("BASELINE FAIL King Grumblepuff F%d: MaxY=%d, want 39\n", f, a.MaxY)
			totalHygieneErrors++
		}
	}
	for _, f := range []int{10, 11} {
		if a := hbDec[f].AuditSprite(); a.MaxY != 47 {
			fmt.Printf("BASELINE FAIL Queen Honeybell F%d: MaxY=%d, want 47\n", f, a.MaxY)
			totalHygieneErrors++
		}
	}
	for _, f := range []int{0, 1, 2, 3, 4, 5, 9, 10, 11, 12, 13} {
		if a := ttDec[f].AuditSprite(); a.MaxY != 47 {
			fmt.Printf("BASELINE FAIL Captain Ticktock F%d: MaxY=%d, want 47\n", f, a.MaxY)
			totalHygieneErrors++
		}
	}
	if totalHygieneErrors > 0 {
		log.Fatalf("aborting: %d hygiene/outline/baseline check(s) failed", totalHygieneErrors)
	}

	outGo := "examples/chibitenshi/art_bosses.go"
	if err := generateArtBossesGo(outGo, kgRaw, hbRaw, ttRaw, cnRaw, kgFXRaw, hbFXRaw, ttFXRaw, cnFXRaw); err != nil {
		log.Fatalf("write %s: %v", outGo, err)
	}
	fmt.Printf("Wrote %s\n", outGo)

	// Build 6x Checkerboard QA Contact Sheet from round-trip decoded ROM frames + FX.
	var rows [][]bakeart.QACell
	rows = append(rows, makeRow("KING GP", kgDec[0:6], 0, true))
	rows = append(rows, makeRow("KING GP", kgDec[6:12], 6, true))
	rows = append(rows, makeRow("HONEYBELL", hbDec[0:6], 0, true))
	rows = append(rows, makeRow("HONEYBELL", hbDec[6:12], 6, true))
	rows = append(rows, makeRow("TICKTOCK", ttDec[0:7], 0, true))
	rows = append(rows, makeRow("TICKTOCK", ttDec[7:14], 7, true))
	rows = append(rows, makeRow("NEMU", cnDec[0:8], 0, true))
	rows = append(rows, makeRow("NEMU", cnDec[8:16], 8, true))
	fxRow1 := append(makeFXRow(kgFXCanvases, kgFXLabels), makeFXRow(hbFXCanvases, hbFXLabels)...)
	rows = append(rows, fxRow1)
	fxRow2 := append(makeFXRow(ttFXCanvases, ttFXLabels), makeFXRow(cnFXCanvases, cnFXLabels)...)
	rows = append(rows, fxRow2)

	qaImg := bakeart.RenderSpriteContactSheet("CHIBI TENSHI ANIME BOSSES + BOSS FX QA (6X CHECKERBOARD, PAL2 UNIVERSAL)", rows, 6)
	outQA := "build/qa/bosses_qa.png"
	if err := bakeart.SavePNG(outQA, qaImg); err != nil {
		log.Fatalf("save %s: %v", outQA, err)
	}
	fmt.Printf("Wrote %s (%dx%d)\n", outQA, qaImg.Bounds().Dx(), qaImg.Bounds().Dy())
}
