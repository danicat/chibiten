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
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

const (
	outGoPath       = "examples/chibitenshi/art_biome2.go"
	outQAPath       = "build/qa/biome2_qa.png"
	stage1GrassPath = "examples/chibitenshi/tools/bake_cast/grids/stage1_grass_top.txt"
)

// 4x4 Bayer ordered dithering matrix normalized to 0..15.
var bayer4 = [4][4]int{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

// selOutMapBiome2Pal3 maps Biome2Pal3 surface indices to hue-shifted dark sel-out shades:
//   4: roasted oak {4,2,0} for honey timber, gold, cream plaster, and clover
//   7: deep brick {4,1,1} for terracotta shingles and masonry
//  12: slate shadow {2,4,6} for cool stone bevels
//   1: deepest ink {0,0,1} for undersides and deep shadows
var selOutMapBiome2Pal3 = [16]uint8{
	0:  0,
	1:  1,
	2:  4,
	3:  4,
	4:  4,
	5:  7,
	6:  7,
	7:  7,
	8:  4,
	9:  4,
	10: 4,
	11: 12,
	12: 12,
	13: 4,
	14: 4,
	15: 12,
}

func isDarkSelOutIdx(idx uint8) bool {
	return idx == 1 || idx == 4 || idx == 7 || idx == 12
}

// polishPropSelOut converts lit top/side exterior pure-black (1) pixels to hue-shifted dark sel-out
// shades (4/7/12) while keeping deep ink (1) on bottom undersides, then prunes any exterior 2x2 black doubles.
func polishPropSelOut(c *bakeart.Canvas) {
	bakeart.SoftenBlackOutline(c, selOutMapBiome2Pal3, 1)
	bakeart.PruneExtBlackDoubles(c, 1, func(x, y int) uint8 {
		dirs := [4][2]int{{0, -1}, {-1, 0}, {1, 0}, {0, 1}}
		for _, d := range dirs {
			v := c.Get(x+d[0], y+d[1])
			if v != 0 && v != 1 {
				if mapped := selOutMapBiome2Pal3[v&0x0F]; mapped != 0 && mapped != 1 {
					return mapped
				}
			}
		}
		return 4
	})
}

func wrapX(x, w int) int {
	x %= w
	if x < 0 {
		x += w
	}
	return x
}

// setWrap draws at (wrapX(x, c.W), y) so any drawing automatically wraps seamlessly horizontally.
func setWrap(c *bakeart.Canvas, x, y int, col uint8) {
	if y < 0 || y >= c.H || c.W <= 0 {
		return
	}
	c.Set(wrapX(x, c.W), y, col)
}

func drawClippedLineWrap(c *bakeart.Canvas, x0, y0, x1, y1, minY, maxY int, col uint8) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx := -1
	if x0 < x1 {
		sx = 1
	}
	sy := -1
	if y0 < y1 {
		sy = 1
	}
	err := dx - dy
	for {
		if y0 >= minY && y0 <= maxY {
			setWrap(c, x0, y0, col)
		}
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

// buildPanorama paints the 256x160 (32x20 tile) Stage 2 Honeycomb Windmills Plane B panorama.
// Every strip wraps 100% seamlessly horizontally across x=255|0 and meets cleanly along
// Mega Drive parallax strip boundaries (y=48, 80, 112, 144). Row 19 (y=152..159) uses a
// uniform repeatable 8x8 tile so rows 20..21 extend seamlessly via biome2BgMap[19][0].
//
// Pal 0 (Biome2Pal0):
//
//	1: warm apricot sky        2: golden-peach mid sky    3: cream sunset horizon
//	4: sunlit cloud cream      5: peach-rose cloud belly  6: mauve-rose far ridges
//	7: plum-ochre ridge shade  8: distant windmill sails  9: honey-ochre far slopes
//	10: distant tower silh.   11: sunset disc & glints   12: far terracotta roofs
//	13: dusk lavender shade   14: amber wind-mist glint  15: warm sepia BG outline
func buildPanorama() *bakeart.Canvas {
	const W, H = 256, 160
	c := bakeart.NewCanvas(W, H)

	// -------------------------------------------------------------------------
	// STRIP 0 (Rows 0..5, y = 0..47): Warm sunset sky, glowing sun disc, airy cumulus clouds
	// -------------------------------------------------------------------------
	for y := 0; y < 48; y++ {
		for x := 0; x < W; x++ {
			var col uint8 = 1
			switch {
			case y < 14:
				col = 1
			case y < 22:
				lvl := (y - 14) * 2
				if bayer4[y&3][x&3] < lvl {
					col = 2
				}
			case y < 38:
				col = 2
			case y < 46:
				lvl := (y - 38) * 2
				if bayer4[y&3][x&3] < lvl {
					col = 3
				} else {
					col = 2
				}
			default:
				// y = 46..47: pure cream-peach horizon band (3) matching Strip 1 top (y=48)
				col = 3
			}
			c.Set(x, y, col)
		}
	}

	// Glowing sunset disc in Strip 0 (centered at x=188, y=24, smooth concentric glow).
	sunX, sunY := 188, 24
	for dy := -17; dy <= 17; dy++ {
		for dx := -17; dx <= 17; dx++ {
			d2 := dx*dx + dy*dy
			px, py := wrapX(sunX+dx, W), sunY+dy
			if py < 3 || py >= 45 {
				continue
			}
			switch {
			case d2 <= 8*8:
				c.Set(px, py, 4) // bright cream-white solar core
			case d2 <= 11*11:
				if d2 <= 9*9+4 || ((px+py)&1 == 0) {
					c.Set(px, py, 11)
				} else {
					c.Set(px, py, 4)
				}
			case d2 <= 14*14:
				c.Set(px, py, 11) // warm golden sunset disc
			case d2 <= 17*17:
				if bayer4[py&3][px&3] < 8 {
					c.Set(px, py, 3) // soft dithered halo
				}
			}
		}
	}

	// Painterly 16-bit sunlit cumulus clouds in Strip 0 (cream 4, peach-rose 5, dusk lavender 13).
	type puff struct{ dx, dy, rx, ry int }
	drawCloud := func(cx, cy int, puffs []puff, minY, maxY int) {
		type pt struct{ x, y int }
		inCloud := make(map[pt]bool, 512)
		for _, p := range puffs {
			rx2 := p.rx * p.rx
			ry2 := p.ry * p.ry
			lim := rx2 * ry2
			for dy := -p.ry; dy <= p.ry; dy++ {
				py := cy + p.dy + dy
				if py < minY || py > maxY {
					continue
				}
				for dx := -p.rx; dx <= p.rx; dx++ {
					if dx*dx*ry2+dy*dy*rx2 <= lim {
						inCloud[pt{wrapX(cx+p.dx+dx, W), py}] = true
					}
				}
			}
		}
		for p := range inCloud {
			above := 0
			for k := 1; k <= 5; k++ {
				if inCloud[pt{p.x, p.y - k}] {
					above++
				} else {
					break
				}
			}
			below := 0
			for k := 1; k <= 5; k++ {
				if inCloud[pt{p.x, p.y + k}] {
					below++
				} else {
					break
				}
			}
			var col uint8
			switch {
			case below == 0 && above >= 2:
				if (p.x+p.y)&1 == 0 {
					col = 13
				} else {
					col = 5
				}
			case below == 1 && above >= 2:
				if bayer4[p.y&3][p.x&3] < 10 {
					col = 5
				} else {
					col = 13
				}
			case below <= 2 && above >= 3:
				col = 5
			case below == 3 && above >= 3:
				if (p.x+p.y)&1 == 0 {
					col = 5
				} else {
					col = 4
				}
			default:
				col = 4
			}
			c.Set(p.x, p.y, col)
		}
	}

	// Cloud A (centered cleanly across seam x=255|0 with twin peaks so col 255|0 is flat!)
	drawCloud(248, 22, []puff{
		{-18, 3, 10, 5},
		{-6, -2, 13, 8},
		{6, -4, 13, 8},
		{10, -4, 13, 8},
		{22, 0, 12, 6},
		{32, 3, 9, 4},
	}, 4, 42)

	// Cloud B (center-left cumulus)
	drawCloud(110, 17, []puff{
		{-16, 4, 10, 4},
		{-4, 0, 12, 7},
		{9, -2, 11, 7},
		{20, 3, 9, 4},
	}, 4, 39)

	// Delicate sunset wisp drifting below the sun disc
	drawCloud(202, 34, []puff{
		{-14, 1, 11, 2},
		{0, 0, 14, 3},
		{15, 1, 10, 2},
	}, 28, 42)

	// -------------------------------------------------------------------------
	// STRIP 1 (Rows 6..9, y = 48..79): Distant silhouette windmills firmly grounded
	// on continuous rolling sunlit mauve-rose hills that fill 100% solidly down
	// into uniform mauve-rose (6) on y=77..79 to meet Strip 2 with ZERO sky gap!
	// -------------------------------------------------------------------------
	for y := 48; y < 80; y++ {
		for x := 0; x < W; x++ {
			c.Set(x, y, 3) // warm cream horizon sky matching y=47 seamlessly
		}
	}

	// Continuous 256px-periodic rolling distant hill range crowning under all 3 windmills
	// (x=48, x=138, x=220) with exact cosine symmetry at x=255|0 (maxL1=0)!
	ridge1Val := func(x int) (float64, float64) {
		a := 2.0 * math.Pi * float64(wrapX(x, W)) / float64(W)
		// Peaks (lowest y) near x=46 (y~66), x=132 (y~67), x=216 (y~66); smooth saddle at x=255|0 (y=71).
		val := 68.2 + 2.0*math.Cos(3*a) + 0.7*math.Cos(2*a) + 0.4*math.Cos(a)
		deriv := -6.0*math.Sin(3*a) - 1.4*math.Sin(2*a) - 0.4*math.Sin(a)
		return val, deriv
	}

	// Paint soft atmospheric far ridge behind the windmill hills for extra horizon depth (y=63..79).
	// Cosine-peaked across x=255|0 away from .5 rounding boundary so col 255|0 is flat (L1=0)!
	for x := 0; x < W; x++ {
		a := 2.0 * math.Pi * float64(wrapX(x, 128)) / 128.0
		backY := int(math.Round(65.2 - 1.8*math.Cos(a) + 0.8*math.Cos(2*a)))
		for y := backY; y < 80; y++ {
			d := y - backY
			var col uint8
			switch {
			case d == 0:
				col = 5 // sunlit peach-rose far haze crest
			case d == 1:
				col = 13 // soft dusk-lavender atmospheric haze
			default:
				col = 13
			}
			c.Set(x, y, col)
		}
	}

	// Paint the main solid rolling windmill hill range filling 100% solidly down to y=79!
	for x := 0; x < W; x++ {
		vf, deriv := ridge1Val(x)
		ry := int(math.Round(vf))
		// Smooth continuous sun factor [0..1] (no abrupt cliff anywhere!)
		sun := (-deriv + 6.5) / 13.0
		if sun < 0 {
			sun = 0
		} else if sun > 1 {
			sun = 1
		}
		for y := ry; y < 80; y++ {
			d := y - ry
			var col uint8
			switch {
			case y >= 77:
				// Bottom 3px settle 100% solidly into uniform mauve-rose (6) meeting Strip 2 (y=80)!
				col = 6
			case d == 0:
				if sun > 0.35 {
					col = 5 // sunlit peach-rose hill crest
				} else {
					col = 13 // soft dusk-lavender shaded crest
				}
			case d == 1:
				if sun > 0.62 {
					col = 5
				} else if sun > 0.42 {
					col = 13 // soft lavender atmospheric mid-crest (smooth L1=3 to both 5 & 6)
				} else {
					col = 6
				}
			case d == 2 && sun > 0.78:
				col = 13 // subtle sunlit upper shoulder glow
			default:
				col = 6 // serene warm mauve-rose distant hillside (leaves deep plum 7 for closer Strip 2!)
			}
			c.Set(x, y, col)
		}
	}

	// Draw 3 distant silhouette windmills firmly planted ON the rolling hill crests (y=49..76).
	drawDistantWindmill := func(cx, towerH, sailLen int, angleDeg float64) {
		hillF, _ := ridge1Val(cx)
		hillY := int(math.Round(hillF))
		// Embed tower foundation 4px solidly INTO the rolling hill (clamped <= 74 so y=77..79 stays pure 6).
		baseY := hillY + 4
		if baseY > 74 {
			baseY = 74
		}
		topY := baseY - towerH
		// Tapered silhouette tower (10 dark ochre, 8 warm sunset rim, 7 atmospheric plum-ochre contour)
		for y := topY + 4; y <= baseY; y++ {
			t := float64(y-topY) / float64(towerH)
			halfW := int(math.Round(3.0 + t*3.5))
			for dx := -halfW; dx <= halfW; dx++ {
				var col uint8 = 10
				if dx == halfW {
					col = 8
				} else if dx == -halfW {
					col = 7
				}
				if y >= 49 && y <= 75 {
					setWrap(c, cx+dx, y, col)
				}
			}
		}
		// Snug, curved hillside grounding shadow tucked directly under the tower foundation (zero long dash!)
		for dx := -7; dx <= 6; dx++ {
			if baseY+1 <= 75 {
				setWrap(c, cx+dx, baseY+1, 7)
			}
		}
		for dx := -5; dx <= 3; dx++ {
			if baseY+2 <= 76 {
				setWrap(c, cx+dx, baseY+2, 7)
			}
		}
		// Conical terracotta windmill cap (12, 10)
		for dy := 0; dy <= 4; dy++ {
			hw := dy + 1
			y := topY + dy
			if y < 49 || y > 75 {
				continue
			}
			for dx := -hw; dx <= hw; dx++ {
				col := uint8(12)
				if dx < 0 {
					col = 10
				}
				setWrap(c, cx+dx, y, col)
			}
		}
		// Soft warm sunset attic window (3 cream, lower contrast so foreground sprites pop)
		if topY+8 <= 74 {
			setWrap(c, cx, topY+8, 3)
			setWrap(c, cx+1, topY+8, 3)
		}
		// 4 gracefully angled lattice wooden sails radiating from hub (calm atmospheric 10 & 8)
		hubX, hubY := cx, topY+4
		for i := 0; i < 4; i++ {
			ang := (angleDeg + float64(i)*90.0) * math.Pi / 180.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			pa, qa := -sa, ca
			tipX := hubX + int(math.Round(ca*float64(sailLen)))
			tipY := hubY + int(math.Round(sa*float64(sailLen)))
			drawClippedLineWrap(c, hubX, hubY, tipX, tipY, 49, 75, 10)
			sx0 := hubX + int(math.Round(ca*3.0+pa*2.5))
			sy0 := hubY + int(math.Round(sa*3.0+qa*2.5))
			sx1 := hubX + int(math.Round(ca*float64(sailLen)+pa*2.5))
			sy1 := hubY + int(math.Round(sa*float64(sailLen)+qa*2.5))
			drawClippedLineWrap(c, sx0, sy0, sx1, sy1, 49, 75, 8)
			for r := 4; r <= sailLen; r += 3 {
				rx0 := hubX + int(math.Round(ca*float64(r)))
				ry0 := hubY + int(math.Round(sa*float64(r)))
				rx1 := hubX + int(math.Round(ca*float64(r)+pa*2.5))
				ry1 := hubY + int(math.Round(sa*float64(r)+qa*2.5))
				drawClippedLineWrap(c, rx0, ry0, rx1, ry1, 49, 75, 8)
			}
		}
		if hubY >= 49 && hubY <= 75 {
			setWrap(c, hubX, hubY, 11)
		}
	}

	drawDistantWindmill(48, 17, 13, 24)
	drawDistantWindmill(138, 15, 11, 52)
	drawDistantWindmill(220, 18, 13, 14)

	// -------------------------------------------------------------------------
	// STRIP 2 (Rows 10..13, y = 80..111): Continuous mauve-rose mountain valley
	// starting at y=80 with EXACT matching mauve-rose (6) — ZERO sky gap below
	// Strip 1's grounded windmill hills! Mid-distance sunlit peach/plum ridges
	// & tiny cottages rise smoothly below y=85 and meet Strip 3 cleanly at y=112.
	// -------------------------------------------------------------------------
	for y := 80; y < 112; y++ {
		for x := 0; x < W; x++ {
			c.Set(x, y, 6) // EXACT match to Strip 1 bottom (y=77..79 = 6) — zero seam at any parallax offset!
		}
	}

	// Soft dusk-lavender valley mist pools nestled in the hollows (strictly below y=83,
	// tapering cleanly to zero near x=0 and x=128 so col 255|0 stays uniform mauve 6!).
	for x := 0; x < W; x++ {
		a := 2.0 * math.Pi * float64(wrapX(x, 128)) / 128.0
		mistStrength := math.Sin(a) // >0 in valleys x=1..63 and x=129..191, 0 at x=0/64/128/192
		if mistStrength <= 0.15 {
			continue
		}
		mistTop := int(math.Round(88.5 - 2.2*mistStrength))
		for y := mistTop; y < 93; y++ {
			d := y - mistTop
			if d <= 1 && bayer4[y&3][x&3] < int(mistStrength*10.0) {
				c.Set(x, y, 13)
			}
		}
	}

	// Mid-distance mauve-plum ridge with smooth continuous slope shading (zero seam steps!).
	// At x=0 (a=0): val = 99.0 (ry=99), deriv = 4.6 -> sun ~ 0.88 -> shadeStart = 10 -> y>=109,
	// so col 255|0 is completely solid & seamless with maxL1 = 0!
	mainRidgeVal := func(x int) (float64, float64) {
		a := 2.0 * math.Pi * float64(wrapX(x, 128)) / 128.0
		val := 94.5 + 3.6*math.Cos(a-0.6) + 2.0*math.Sin(2*a+0.9)
		deriv := -3.6*math.Sin(a-0.6) + 4.0*math.Cos(2*a+0.9)
		return val, deriv
	}
	for x := 0; x < W; x++ {
		vf, deriv := mainRidgeVal(x)
		ry := int(math.Round(vf))
		// Smooth normalized sun-facing factor [0..1] (no binary cliff anywhere!)
		sun := (deriv + 6.0) / 12.0
		if sun < 0 {
			sun = 0
		} else if sun > 1 {
			sun = 1
		}
		shadeStart := 3 + int(math.Round(sun*6.5))
		for y := ry; y < 112; y++ {
			d := y - ry
			var col uint8
			switch {
			case d == 0 && sun > 0.45:
				col = 5 // sunlit peach-rose ridge crest catchlight
			case d == 0:
				col = 13 // soft lavender shaded crest
			case d == 1 && sun > 0.65:
				col = 5 // solid sunlit upper crest (zero Bayer crossing at col 255|0)
			case d >= shadeStart+1:
				col = 7 // deep plum-ochre mid-distance slope
			case d == shadeStart:
				if bayer4[y&3][x&3] < 8 {
					col = 7
				} else {
					col = 6
				}
			default:
				col = 6
			}
			// Smooth Bayer mist fade into uniform mauve-rose (6) on y=109..111 to meet Strip 3 seamlessly!
			if y >= 109 {
				col = 6
			} else if y == 108 && col == 7 {
				if bayer4[y&3][x&3] < 10 {
					col = 6
				}
			} else if y == 107 && col == 7 {
				if bayer4[y&3][x&3] < 5 {
					col = 6
				}
			}
			c.Set(x, y, col)
		}
	}

	// Tiny far terracotta-roofed cottages nestled on the ridge saddles (Strip 2)
	drawTinyCottage := func(cx int) {
		vf, _ := mainRidgeVal(cx)
		by := int(math.Round(vf)) + 2
		if by < 91 {
			by = 91
		}
		if by > 105 {
			by = 105
		}
		for dy := -3; dy <= 0; dy++ {
			for dx := -3; dx <= 3; dx++ {
				col := uint8(3)
				if dx < 0 {
					col = 10
				}
				setWrap(c, cx+dx, by+dy, col)
			}
		}
		for dx := -4; dx <= 4; dx++ {
			setWrap(c, cx+dx, by-4, 12)
		}
		for dx := -3; dx <= 3; dx++ {
			setWrap(c, cx+dx, by-5, 12)
		}
		for dx := -1; dx <= 1; dx++ {
			setWrap(c, cx+dx, by-6, 12)
		}
		setWrap(c, cx+1, by-2, 11)
	}
	drawTinyCottage(36)
	drawTinyCottage(46)
	drawTinyCottage(118)
	drawTinyCottage(196)
	drawTinyCottage(206)

	// -------------------------------------------------------------------------
	// STRIP 3 (Rows 14..17, y = 112..143): Warm honey-ochre rolling slopes
	// with strictly 128/256-periodic smooth continuous shading (ZERO vertical cliffs
	// or seam steps at x=255|0!) & windmill villages.
	// -------------------------------------------------------------------------
	for y := 112; y < 144; y++ {
		for x := 0; x < W; x++ {
			c.Set(x, y, 6) // matches Strip 2 bottom seamlessly
		}
	}

	// Strictly 128px-periodic hillside (exact harmonic of 256px) phased so x=255|0
	// sits smoothly across a sunlit gentle slope with zero inflection cliff.
	hill3Val := func(x int) (float64, float64) {
		a := 2.0 * math.Pi * float64(wrapX(x, 128)) / 128.0
		val := 125.5 + 3.6*math.Sin(a-0.4) + 2.0*math.Cos(2*a-0.3)
		deriv := 3.6*math.Cos(a-0.4) - 4.0*math.Sin(2*a-0.3)
		return val, deriv
	}

	for x := 0; x < W; x++ {
		vf, deriv := hill3Val(x)
		hy := int(math.Round(vf))
		// Smooth continuous sun exposure [0..1] — eliminates hard binary lit/unlit cliffs!
		sun := (deriv + 6.5) / 13.0
		if sun < 0 {
			sun = 0
		} else if sun > 1 {
			sun = 1
		}
		// Continuous crest & shadow depths smoothly taper with slope angle.
		crestDepth := sun * 2.2      // 0..2.2 px of golden-amber crest (14)
		honeyDepth := 1.0 + sun*4.5  // 1..5.5 px of warm honey slope (8)
		shadeStart := 4.5 + sun*10.5 // shaded valley begins smoothly around d=5..7 on dark side
		for y := hy; y < 144; y++ {
			d := float64(y - hy)
			b := float64(bayer4[y&3][x&3]) / 16.0
			var col uint8
			switch {
			case d < crestDepth-0.5:
				col = 14 // sunlit golden wheat ridge crest
			case d < crestDepth+0.5:
				if (d - (crestDepth - 0.5)) < b {
					col = 14
				} else {
					col = 8
				}
			case d < honeyDepth-0.5:
				col = 8 // warm honey slope highlight
			case d < honeyDepth+0.5:
				if (d - (honeyDepth - 0.5)) < b {
					col = 8
				} else {
					col = 9
				}
			case d >= shadeStart+1.0:
				col = 10 // smooth shaded valley floor
			case d >= shadeStart-0.5:
				t := (d - (shadeStart - 0.5)) / 1.5
				if b < t {
					col = 10
				} else {
					col = 9
				}
			default:
				col = 9
			}
			c.Set(x, y, col)
		}
	}

	drawMidWindmill := func(cx int, angleDeg float64) {
		vf, _ := hill3Val(cx)
		by := int(math.Round(vf)) + 2
		for dy := -10; dy <= 1; dy++ {
			y := by + dy
			if y < 113 || y > 142 {
				continue
			}
			hw := 3 + (dy+10)/5
			for dx := -hw; dx <= hw; dx++ {
				col := uint8(10)
				if dx == hw {
					col = 8
				} else if dx == -hw {
					col = 7
				}
				setWrap(c, cx+dx, y, col)
			}
		}
		for dy := 0; dy <= 2; dy++ {
			y := by - 13 + dy
			if y < 113 {
				continue
			}
			for dx := -(dy + 1); dx <= dy+1; dx++ {
				setWrap(c, cx+dx, y, 12)
			}
		}
		setWrap(c, cx, by-5, 11)
		setWrap(c, cx+1, by-5, 11)
		setWrap(c, cx, by-2, 11)
		hubX, hubY := cx, by-10
		for i := 0; i < 4; i++ {
			ang := (angleDeg + float64(i)*90.0) * math.Pi / 180.0
			ca, sa := math.Cos(ang), math.Sin(ang)
			pa, qa := -sa, ca
			tx := hubX + int(math.Round(ca*9.0))
			ty := hubY + int(math.Round(sa*9.0))
			drawClippedLineWrap(c, hubX, hubY, tx, ty, 113, 141, 10)
			sx0 := hubX + int(math.Round(ca*2.0+pa*2.0))
			sy0 := hubY + int(math.Round(sa*2.0+qa*2.0))
			sx1 := hubX + int(math.Round(ca*9.0+pa*2.0))
			sy1 := hubY + int(math.Round(sa*9.0+qa*2.0))
			drawClippedLineWrap(c, sx0, sy0, sx1, sy1, 113, 141, 8)
		}
		if hubY >= 113 && hubY <= 141 {
			setWrap(c, hubX, hubY, 11)
		}
	}

	drawMidCottage := func(cx, w, h int) {
		vf, _ := hill3Val(cx)
		by := int(math.Round(vf)) + 2
		for dy := -h; dy <= 0; dy++ {
			y := by + dy
			if y < 114 || y > 142 {
				continue
			}
			for dx := -w / 2; dx <= w/2; dx++ {
				col := uint8(10)
				if dx == w/2 {
					col = 8
				}
				setWrap(c, cx+dx, y, col)
			}
		}
		for dy := 0; dy <= 2; dy++ {
			y := by - h - 3 + dy
			if y < 113 {
				continue
			}
			hw := w/2 - (2 - dy)
			if hw < 1 {
				hw = 1
			}
			for dx := -hw; dx <= hw; dx++ {
				setWrap(c, cx+dx, y, 12)
			}
		}
		setWrap(c, cx, by-h/2, 11)
		if w >= 8 {
			setWrap(c, cx+2, by-h/2, 11)
		}
	}

	// Village silhouettes nestled along Strip 3 hills (full 256px asymmetric placement)
	drawMidWindmill(24, 38)
	drawMidCottage(38, 8, 5)
	drawMidCottage(49, 6, 4)
	drawMidWindmill(106, 15)
	drawMidCottage(120, 8, 5)
	drawMidCottage(168, 7, 5)
	drawMidWindmill(182, 58)
	drawMidCottage(240, 8, 5)

	// Nearer smooth honey-ochre foreground fold at bottom of Strip 3 (y = 136..143)
	for x := 0; x < W; x++ {
		a := 2.0 * math.Pi * float64(wrapX(x, 64)) / 64.0
		fy := 138 + int(math.Round(1.8*math.Sin(a+0.7)+0.9*math.Cos(2*a)))
		for y := fy; y < 144; y++ {
			if y >= 142 {
				c.Set(x, y, 9)
			} else if y == fy {
				c.Set(x, y, 14)
			} else if y == fy+1 {
				if (x & 1) == 0 {
					c.Set(x, y, 8)
				} else {
					c.Set(x, y, 9)
				}
			} else {
				c.Set(x, y, 9)
			}
		}
	}

	// -------------------------------------------------------------------------
	// STRIP 4 (Rows 18..19, y = 144..159): Lush honey-ochre/sepia meadow cliffline
	// tapering cleanly into a calm, velvety uniform 8x8 tile on Row 19 (y = 152..159)!
	// -------------------------------------------------------------------------
	for y := 144; y < 152; y++ {
		for x := 0; x < W; x++ {
			c.Set(x, y, 9) // matches y=143 seamlessly
		}
	}

	// Rolling golden-ochre/sepia meadow hedgerow crest across Row 18 (period = 64px)
	for x := 0; x < W; x++ {
		a := 2.0 * math.Pi * float64(x%64) / 64.0
		crest := 146 + int(math.Round(1.8*math.Sin(a)+1.0*math.Cos(2*a+0.9)))
		if crest < 145 {
			crest = 145
		}
		for y := crest; y < 152; y++ {
			d := y - crest
			var col uint8
			switch {
			case d == 0:
				if (x % 4) < 2 {
					col = 14
				} else {
					col = 8
				}
			case d == 1:
				col = 8
			case d == 2:
				if (x+y)&1 == 0 {
					col = 9
				} else {
					col = 10
				}
			default:
				col = 10
			}
			c.Set(x, y, col)
		}
	}

	// Row 19 (y = 152..159): Velvety warm ochre-sepia repeatable horizon strata tile!
	// Zero noisy dark dots — smooth subtle horizontal honey terraces that tile invisibly
	// across rows 19, 20, and 21 via biome2BgMap[19][0].
	horizonTile := [8][8]uint8{
		{10, 10, 10, 10, 10, 10, 10, 10},
		{10, 9, 9, 10, 10, 10, 9, 10},
		{10, 10, 10, 10, 10, 10, 10, 10},
		{10, 10, 10, 10, 10, 10, 10, 10},
		{10, 10, 10, 10, 10, 9, 9, 10},
		{10, 10, 10, 10, 10, 10, 10, 10},
		{10, 10, 9, 10, 10, 10, 10, 10},
		{10, 10, 10, 10, 10, 10, 10, 10},
	}
	for tx := 0; tx < 32; tx++ {
		for ty := 0; ty < 8; ty++ {
			for lx := 0; lx < 8; lx++ {
				c.Set(tx*8+lx, 152+ty, horizonTile[ty][lx])
			}
		}
	}

	return c
}

// buildWaterAnim generates 4 frames of 4x3 (32x24 px) swirling golden-amber wind-mist
// and sunlit cloud-stream (Pal 0). Synthesized strictly from periodic harmonics on the
// 32x24 torus (2*pi*k*x/32, 2*pi*m*y/24) with exact 2*pi*f/4 phase shifts so x=31|0 and
// y=23|0 wrap 100% seamlessly with zero visible grid lines across all 4 frames.
func buildWaterAnim() ([]byte, []*bakeart.Canvas) {
	const W, H = 32, 24
	out := make([]byte, 0, 4*12*32)
	frames := make([]*bakeart.Canvas, 4)

	// Smooth golden-amber wind-mist palette ramp (every step L1 <= 2 except top highlight 3->4).
	//   9:{5,3,1} -> 8:{6,4,1} -> 14:{6,5,2} -> 11:{7,6,2} -> 3:{7,6,4} -> 4:{7,7,6}
	ramp := [6]uint8{9, 8, 14, 11, 3, 4}

	for f := 0; f < 4; f++ {
		c := bakeart.NewCanvas(W, H)
		phase := 2.0 * math.Pi * float64(f) / 4.0

		for y := 0; y < H; y++ {
			ay := 2.0 * math.Pi * float64(y) / float64(H)
			for x := 0; x < W; x++ {
				ax := 2.0 * math.Pi * float64(x) / float64(W)
				u := ax - phase // glides smoothly rightward 8px per frame

				// Strictly torus-periodic undulating golden-amber wind-mist field.
				// Cosine alignment puts zero vertical derivative across y=23|0 so every
				// horizontal and vertical tile seam has max RGB333 L1 <= 2!
				yWarp := ay + 0.22*math.Sin(u+0.3) + 0.10*math.Cos(2.0*u)
				ribbon := math.Cos(2.0*yWarp + 0.25*math.Sin(u))
				swirl := 0.22*math.Cos(u+ay+0.4) + 0.12*math.Cos(2.0*u-ay-0.3)
				val := 0.50 + 0.31*ribbon + 0.15*swirl
				if val < 0 {
					val = 0
				} else if val > 1 {
					val = 1
				}

				// Map smoothly through ramp[0..4] with 4x4 Bayer dithering (32%4==0 and 24%4==0,
				// so Bayer phase itself wraps seamlessly across both x=31|0 and y=23|0!), and reserve
				// ramp[5] (sunlit cream 4) for soft crest glints tucked inside the cream ribbon cores.
				var col uint8
				if val >= 0.90 {
					col = ramp[5] // bright sunlit cream glint at peak wind crest
				} else {
					scaled := (val / 0.90) * 4.0
					idx := int(math.Floor(scaled))
					if idx < 0 {
						idx = 0
					}
					if idx >= 4 {
						col = ramp[4]
					} else {
						frac := scaled - float64(idx)
						// Narrow 4x4 Bayer blend band (0.25..0.75) guarantees adjacent pixels never skip 2 ramp stops (L1 <= 2).
						thresh := 0.25 + 0.50*(float64(bayer4[y&3][x&3])+0.5)/16.0
						if frac > thresh {
							col = ramp[idx+1]
						} else {
							col = ramp[idx]
						}
					}
				}
				c.Set(x, y, col)
			}
		}

		frames[f] = c
		out = append(out, bakeart.EncodePlaneRowMajor(c)...)
	}
	return out, frames
}

// buildGround16x6 builds the 128x48 px (16x6 tiles) Stage 2 Plane A ground block.
// 100% seamless across col 15|0, richly varied across all 4 architectural bays!
//
// Pal 3 (Biome2Pal3):
//
//	1: ink outline {0,0,1}     2: honey timber hi       3: honey timber mid
//	4: roasted oak shadow      5: terracotta bright     6: terracotta mid
//	7: deep brick shadow       8: cream plaster wall    9: plaster/sailcloth shade
//	10: HUD white/specular    11: HUD pastel/stone hi  12: HUD border/stone shade
//	13: sunlit clover & ivy   14: sunflower/brass      15: cool stone bevel
func buildGround16x6() *bakeart.Canvas {
	const W, H = 128, 48
	c := bakeart.NewCanvas(W, H)

	// -------------------------------------------------------------------------
	// 1. Middle Wall Strata (y = 8..31): Cream plaster base with subtle shading
	// -------------------------------------------------------------------------
	for y := 8; y < 32; y++ {
		for x := 0; x < W; x++ {
			col := uint8(8)
			if y <= 11 || y >= 29 {
				col = 9
			} else if ((x*7 + y*13) % 31) == 0 {
				col = 9
			}
			c.Set(x, y, col)
		}
	}

	// Helper for thick outlined diagonal timber beams
	drawBeam := func(x0, y0, x1, y1 int) {
		steps := 28
		for i := 0; i <= steps; i++ {
			px := x0 + (x1-x0)*i/steps
			py := y0 + (y1-y0)*i/steps
			if py < 9 || py > 30 {
				continue
			}
			c.Set(px, py-2, 1)
			c.Set(px, py-1, 2)
			c.Set(px, py, 3)
			c.Set(px, py+1, 4)
			c.Set(px, py+2, 1)
		}
	}

	// Four distinct, harmonious 32px half-timber bays across 128px (seamless at x=127|0!)
	for bay := 0; bay < 4; bay++ {
		bx := bay * 32

		// Sturdy vertical honey-oak timber posts at bay dividers
		for y := 8; y < 32; y++ {
			setWrap(c, bx-1, y, 1)
			setWrap(c, bx, y, 2)
			setWrap(c, bx+1, y, 3)
			setWrap(c, bx+2, y, 4)
			setWrap(c, bx+3, y, 1)
		}

		switch bay {
		case 0:
			// Bay 0: Cream plaster + V-chevron timber brace + warm recessed honeycomb loft vent!
			drawBeam(bx+4, 29, bx+16, 12)
			drawBeam(bx+28, 29, bx+16, 12)
			// Arched honeycomb lattice vent centered at bx+16, y=20..28
			c.FillRect(bx+12, 20, 9, 9, 1)
			c.FillRect(bx+13, 21, 7, 7, 4)
			for vy := 22; vy <= 26; vy += 2 {
				for vx := bx + 14; vx <= bx+18; vx += 2 {
					c.Set(vx, vy, 14) // golden honeycomb glint inside vent
				}
			}
			c.Set(bx+12, 20, 9)
			c.Set(bx+20, 20, 9)
			c.Set(bx+13, 20, 1)
			c.Set(bx+19, 20, 1)

		case 1, 3:
			// Bays 1 & 3: Lush scalloped terracotta roof-shingle apron + oak ledger beam
			for sy := 10; sy <= 22; sy += 4 {
				stagger := ((sy - 10) / 4) * 3
				for sx := bx + 4; sx < bx+29; sx++ {
					local := (sx - bx + stagger) % 6
					c.Set(sx, sy, 5)
					c.Set(sx, sy+1, 6)
					c.Set(sx, sy+2, 6)
					c.Set(sx, sy+3, 7)
					if local == 0 {
						c.Set(sx, sy+1, 7)
						c.Set(sx, sy+2, 1)
					}
					if local == 3 {
						c.Set(sx, sy+3, 1)
					}
				}
			}
			// Horizontal honey-oak ledger beam below shingles (y = 25..29)
			for x := bx + 4; x < bx+29; x++ {
				c.Set(x, 25, 1)
				c.Set(x, 26, 2)
				c.Set(x, 27, 3)
				c.Set(x, 28, 4)
				c.Set(x, 29, 1)
			}
			// Decorative brass rivet medallion on Bay 3, ivy sprig on Bay 1
			if bay == 3 {
				c.FillRect(bx+14, 25, 4, 5, 1)
				c.FillRect(bx+15, 26, 2, 3, 14)
			} else {
				c.Set(bx+15, 25, 13)
				c.Set(bx+16, 25, 13)
				c.Set(bx+16, 26, 13)
				c.Set(bx+17, 25, 2)
			}

		case 2:
			// Bay 2: Cream plaster + classic X-brace timber + exposed terracotta brickwork!
			brickX, brickY := bx+6, 22
			for row := 0; row < 2; row++ {
				for col := 0; col < 3; col++ {
					rx := brickX + col*5 + row*2
					ry := brickY + row*4
					c.FillRect(rx, ry, 4, 3, 6)
					c.Set(rx, ry, 5)
					c.Set(rx+1, ry, 5)
					c.Set(rx+3, ry+2, 7)
					c.Set(rx+2, ry+2, 7)
				}
			}
			drawBeam(bx+4, 11, bx+28, 29)
			drawBeam(bx+28, 11, bx+4, 29)
			c.FillRect(bx+15, 19, 3, 3, 1)
			c.Set(bx+16, 20, 14) // warm brass center bolt
		}
	}

	// -------------------------------------------------------------------------
	// 2. Heavy horizontal oak sill beam (y = 31..35)
	// -------------------------------------------------------------------------
	for x := 0; x < W; x++ {
		c.Set(x, 31, 1)
		c.Set(x, 32, 2)
		c.Set(x, 33, 3)
		c.Set(x, 34, 4)
		c.Set(x, 35, 1)
		if x%16 == 0 {
			c.Set(x, 32, 4)
			c.Set(x, 33, 1)
			c.Set(x, 34, 1)
		}
		if x%16 == 8 {
			c.Set(x, 33, 15)
		}
	}

	// -------------------------------------------------------------------------
	// 3. Lower Foundation Strata (y = 36..47): Warm terracotta masonry blocks
	//    interleaved with understated cool-slate accent bevel stones (15, 12) & clover!
	// -------------------------------------------------------------------------
	c.FillRect(0, 36, W, 12, 1) // crisp mortar joints
	drawBlock := func(x, y, bw, bh int, hi, mid, sh uint8) {
		for dy := 0; dy < bh; dy++ {
			for dx := 0; dx < bw; dx++ {
				if (dx == 0 || dx == bw-1) && (dy == 0 || dy == bh-1) {
					continue
				}
				col := mid
				if dy == 0 || (dx == 0 && dy < bh-1) {
					col = hi
				} else if dy == bh-1 || dx == bw-1 {
					col = sh
				}
				setWrap(c, x+dx, y+dy, col)
			}
		}
	}

	// Warm terracotta masonry with subtle cool-stone accent blocks (15 hi, 12 mid, 7/1 shade — never icy cyan!)
	course1 := []struct {
		x, w  int
		stone bool
	}{
		{1, 13, false}, {15, 10, true}, {26, 12, false}, {39, 11, false}, {51, 12, true},
	}
	course2 := []struct {
		x, w  int
		stone bool
	}{
		{0, 9, true}, {10, 12, false}, {23, 10, true}, {34, 14, false}, {49, 14, false},
	}
	for rep := 0; rep < 2; rep++ {
		ox := rep * 64
		for _, b := range course1 {
			if b.stone {
				drawBlock(ox+b.x, 36, b.w, 5, 15, 12, 7)
			} else {
				drawBlock(ox+b.x, 36, b.w, 5, 5, 6, 7)
			}
		}
		for _, b := range course2 {
			if b.stone {
				drawBlock(ox+b.x, 42, b.w, 6, 15, 12, 7)
			} else {
				drawBlock(ox+b.x, 42, b.w, 6, 5, 6, 7)
			}
		}
		// Tiny sunlit clover tufts in mortar seams
		setWrap(c, ox+14, 36, 13)
		setWrap(c, ox+14, 37, 13)
		setWrap(c, ox+13, 37, 2)
		setWrap(c, ox+48, 42, 13)
		setWrap(c, ox+49, 41, 13)
	}

	// -------------------------------------------------------------------------
	// 4. Row 0 Top Decking & Overhang (y = 0..10):
	//    Rich honey-gold timber planks, nail heads, scalloped terracotta eave trim,
	//    lush clover/ivy vine clusters (13), and crisp 1px warm roasted-oak sel-out (4)
	//    on the sunlit top edge with deep {0,0,1} (1) underside shadows!
	// -------------------------------------------------------------------------
	for x := 0; x < W; x++ {
		c.Set(x, 0, 4) // warm roasted-oak sel-out along sunlit top deck edge
		c.Set(x, 1, 14) // sunlit golden timber bevel
		c.Set(x, 2, 2)
		c.Set(x, 3, 2)
		c.Set(x, 4, 3)
		c.Set(x, 5, 4)

		// Organic wood grain highlights
		px := x % 16
		if px >= 3 && px <= 12 && ((x+1)%3 == 0) {
			c.Set(x, 3, 3)
		}
		if px >= 5 && px <= 9 {
			c.Set(x, 1, 2)
		}
		// Plank seams every 16px with nail heads
		if px == 0 {
			c.Set(x, 0, 1)
			c.Set(x, 1, 4)
			c.Set(x, 2, 4)
			c.Set(x, 3, 1)
			c.Set(x, 4, 1)
			c.Set(x, 5, 1)
		} else if px == 2 || px == 14 {
			c.Set(x, 2, 1)
			c.Set(x, 3, 4)
		}

		// Scalloped terracotta eave trim (y=6..8) + crisp 1px drop outline
		scallop := x % 8
		overY := 8
		if scallop == 0 || scallop == 7 {
			overY = 7
		}
		c.Set(x, 6, 5)
		c.Set(x, 7, 6)
		if overY == 8 {
			c.Set(x, 8, 7)
			c.Set(x, 9, 1)
		} else {
			c.Set(x, 8, 1)
		}
	}

	// Lush trailing sunlit clover/ivy tufts overhanging the timber deck (periodic across 128px)
	ivyClusters := []struct {
		x, drop int
		bloom   bool
	}{
		{7, 11, true}, {23, 9, false}, {41, 12, true}, {57, 10, false},
		{71, 11, true}, {87, 9, false}, {105, 12, true}, {121, 10, false},
	}
	for _, iv := range ivyClusters {
		for dy := 5; dy <= iv.drop; dy++ {
			hw := 2 - (dy-5)/3
			if hw < 0 {
				hw = 0
			}
			for dx := -hw; dx <= hw; dx++ {
				col := uint8(13)
				if dy == 5 && dx == 0 {
					col = 2
				}
				setWrap(c, iv.x+dx, dy, col)
			}
			setWrap(c, iv.x-hw-1, dy, 1)
			setWrap(c, iv.x+hw+1, dy, 1)
		}
		setWrap(c, iv.x, iv.drop+1, 1)
		if iv.bloom {
			setWrap(c, iv.x, 6, 14) // tiny golden clover blossom
		}
	}

	return c
}

// buildBridge2x2 builds the 16x16 px honey-oak timber plank catwalk bridge (tiles 417..420).
func buildBridge2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)

	for x := 0; x < 16; x++ {
		c.Set(x, 0, 1)
		c.Set(x, 1, 14)
		c.Set(x, 2, 2)
		c.Set(x, 3, 2)
		c.Set(x, 4, 3)
		c.Set(x, 5, 4)
		c.Set(x, 6, 1)
	}
	for _, sx := range []int{0, 5, 11} {
		c.Set(sx, 1, 4)
		c.Set(sx, 2, 4)
		c.Set(sx, 3, 1)
		c.Set(sx, 4, 1)
		c.Set(sx, 5, 1)
	}
	for _, rx := range []int{2, 8, 13} {
		c.Set(rx, 3, 15)
		c.Set(rx, 4, 1)
	}

	// Lower arched truss & rope lashings (y = 7..13)
	for x := 0; x < 16; x++ {
		dist := x
		if 15-x < dist {
			dist = 15 - x
		}
		archBot := 13 - dist/2
		if archBot < 9 {
			archBot = 9
		}
		for y := 7; y <= archBot; y++ {
			col := uint8(3)
			if y == archBot {
				col = 1
			} else if y == archBot-1 || y == 7 {
				col = 4
			}
			c.Set(x, y, col)
		}
	}
	for _, rx := range []int{1, 13} {
		c.Set(rx, 7, 8)
		c.Set(rx+1, 7, 9)
		c.Set(rx, 8, 9)
		c.Set(rx+1, 8, 8)
		c.Set(rx, 9, 8)
		c.Set(rx+1, 9, 9)
		c.Set(rx, 10, 1)
		c.Set(rx+1, 10, 1)
	}
	polishPropSelOut(c)
	return c
}

// buildLedge3x2 builds the 24x16 px elevated terracotta-shingled timber shelf (tiles 421..426).
// Center column (x=8..15, topMid/botMid) tiles 100% seamlessly with itself and left/right caps!
func buildLedge3x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(24, 16)

	for x := 1; x <= 22; x++ {
		c.Set(x, 0, 1)
		c.Set(x, 1, 14)
		c.Set(x, 2, 2)
		c.Set(x, 3, 3)
		c.Set(x, 4, 5)
		c.Set(x, 5, 6)
		c.Set(x, 6, 7)
		c.Set(x, 7, 1)
	}
	for y := 1; y <= 6; y++ {
		c.Set(0, y, 1)
		c.Set(23, y, 1)
	}
	c.Set(1, 1, 2)
	c.Set(22, 1, 2)
	for x := 4; x <= 20; x += 4 {
		c.Set(x, 5, 7)
		c.Set(x, 6, 1)
		if x >= 8 && x <= 16 {
			c.Set(x, 2, 4)
		}
	}

	// Recessed timber soffit + curved wooden corbel brackets (full 1px {0,0,1} outer ink edge)
	for x := 2; x <= 21; x++ {
		if x == 2 || x == 21 {
			c.Set(x, 8, 1)
			c.Set(x, 9, 1)
			c.Set(x, 10, 1)
			c.Set(x, 11, 1)
			continue
		}
		c.Set(x, 8, 4)
		c.Set(x, 9, 3)
		c.Set(x, 10, 4)
		c.Set(x, 11, 1)
	}
	for dy := 0; dy < 4; dy++ {
		w := 5 - dy
		for dx := 0; dx < w; dx++ {
			var col uint8
			if dx == 0 || dy == 3 || dx == w-1 {
				col = 1
			} else if dx == 1 {
				col = 2
			} else {
				col = 4
			}
			c.Set(2+dx, 11+dy, col)
		}
	}
	for dy := 0; dy < 4; dy++ {
		w := 5 - dy
		for dx := 0; dx < w; dx++ {
			var col uint8
			if dx == 0 || dy == 3 || dx == w-1 {
				col = 1
			} else if dx == w-2 {
				col = 2
			} else {
				col = 4
			}
			c.Set(21-dx, 11+dy, col)
		}
	}

	// Hanging sunlit clover-ivy cluster centered cleanly inside botMid (x=10..14)
	ivyPts := []struct {
		x, y int
		col  uint8
	}{
		{10, 8, 13}, {11, 8, 2}, {12, 8, 13}, {13, 8, 13},
		{10, 9, 13}, {11, 9, 13}, {12, 9, 2}, {13, 9, 13},
		{11, 10, 13}, {12, 10, 13}, {13, 10, 13},
		{11, 11, 13}, {12, 11, 13},
		{12, 12, 13},
	}
	for _, p := range ivyPts {
		c.Set(p.x, p.y, p.col)
	}
	for _, p := range [][2]int{{10, 11}, {10, 12}, {11, 12}, {11, 13}, {12, 13}, {13, 12}, {13, 11}, {14, 10}} {
		if c.Get(p[0], p[1]) == 0 {
			c.Set(p[0], p[1], 1)
		}
	}

	polishPropSelOut(c)
	return c
}

// buildDecorA2x1 builds the 16x8 px blooming golden sunflowers in a terracotta planter (tiles 427..428).
// Uses warm roasted-oak sel-out (4) around sunlit golden petals and deep brick (7) on terracotta sides,
// reserving pure ink (1) for bottom contact shadow and deep crevices.
func buildDecorA2x1() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 8)
	art := [8]string{
		"..4E4....4E4....",
		".4E2E4..4E2E4...",
		"4E242E44E242E4..",
		".4E2E4D44E2E4...",
		"..4D4D2D44D4....",
		".755555555557...",
		"..7665665667....",
		"..1777777771....",
	}
	drawHexArt(c, art[:])
	return c
}

// buildDecorB2x2 builds the 16x16 px honey-barrel & timber windmill crate draped in clover vines (tiles 429..432).
func buildDecorB2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)
	art := [16]string{
		"................",
		"...444444.......",
		"..42EE2224......",
		".4D244E42D4.....",
		".4DD23E3DD4.4...",
		"4FCCC4E4CC44E4..",
		"423332233444DD4.",
		"423332333412224.",
		"423332333412334.",
		"4FCCC41CCC13234.",
		"423332334413324.",
		"423332334412334.",
		".43332334123344.",
		".13332344123441.",
		".14444444144441.",
		"..111111111111..",
	}
	drawHexArt(c, art[:])
	return c
}

// buildDecorC2x1 builds the 16x8 px repeatable rustic honey-timber carved balcony balustrade (tiles 433..434).
// Recessed warm plaster-and-oak panels between balusters keep interior hole count at 0.
func buildDecorC2x1() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 8)
	art := [8]string{
		"4444444444444444",
		"E2222222E2222222",
		"3333333333333333",
		"4441444444414444",
		"9423498994234989",
		"442F4444442F4444",
		"3323333333233333",
		"4144141441441414",
	}
	drawHexArt(c, art[:])
	return c
}

// buildShrine4x4 builds the 32x32 px Honeycomb Windmill Bell-Shrine archway (tiles 435..450).
func buildShrine4x4() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 32)

	// 1. Crisp X-angled wooden mini-vanes radiating behind the cupola (centered at 15.5, 12.5)
	// Paint inner wood spar (3) and cream sailcloth rungs (8/2) cleanly first; 1px sel-out is added cleanly below.
	vaneDirs := [4][2]float64{{1, -1}, {1, 1}, {-1, 1}, {-1, -1}}
	for _, d := range vaneDirs {
		nx, ny := d[0]*0.7071, d[1]*0.7071
		px, py := -ny, nx
		for r := 6.5; r <= 13.5; r += 0.5 {
			bx := 15.5 + nx*r
			by := 12.5 + ny*r
			c.Set(int(math.Round(bx)), int(math.Round(by)), 3)
			sx := int(math.Round(bx + px*1.4))
			sy := int(math.Round(by + py*1.4))
			if int(r)%3 == 0 {
				c.Set(sx, sy, 2)
			} else {
				c.Set(sx, sy, 8)
			}
		}
	}
	bakeart.AutoSelOut(c, selOutMapBiome2Pal3, 1)

	// 2. Cream plaster shrine tower body (x=7..24, y=14..30)
	c.FillRect(7, 14, 18, 17, 1)
	c.FillRect(8, 15, 16, 15, 8)
	for y := 15; y < 30; y++ {
		c.Set(8, y, 9)
		c.Set(23, y, 9)
	}
	for y := 14; y < 30; y++ {
		c.Set(7, y, 1)
		c.Set(8, y, 2)
		c.Set(9, y, 3)
		c.Set(10, y, 1)
		c.Set(21, y, 1)
		c.Set(22, y, 3)
		c.Set(23, y, 2)
		c.Set(24, y, 1)
	}

	// 3. Harmonious warm stone-and-terracotta plinth base (y=28..31)
	c.FillRect(5, 28, 22, 4, 1)
	for x := 6; x <= 25; x++ {
		c.Set(x, 29, 15) // understated cool stone top bevel
		c.Set(x, 30, 12)
		if x%5 == 0 {
			c.Set(x, 30, 1)
		}
	}

	// Recessed warm arched portal (x=11..20, y=18..28)
	for y := 18; y <= 28; y++ {
		for x := 11; x <= 20; x++ {
			if y == 18 && (x == 11 || x == 20) {
				c.Set(x, y, 4)
				continue
			}
			col := uint8(7)
			if x == 11 || x == 20 || y == 18 {
				col = 1
			} else if y <= 20 {
				col = 4
			}
			c.Set(x, y, col)
		}
	}

	// 4. Hanging golden sunflower sanctuary bell inside archway (centered x=15..16, y=19..26)
	c.Set(15, 19, 4)
	c.Set(16, 19, 4)
	c.FillRect(14, 20, 4, 2, 2)
	c.FillRect(13, 22, 6, 3, 14)
	c.Set(14, 21, 10)
	c.Set(14, 22, 10)
	c.Set(18, 22, 3)
	c.Set(18, 23, 3)
	c.Set(18, 24, 3)
	c.FillRect(12, 25, 8, 1, 2)
	c.Set(13, 25, 14)
	c.Set(14, 25, 14)
	c.Set(15, 26, 3)
	c.Set(16, 26, 14)
	c.Set(12, 24, 1)
	c.Set(19, 24, 1)
	c.Set(13, 21, 1)
	c.Set(18, 21, 1)

	// 5. Terracotta cupola roof (y=5..15) with scalloped eaves
	for dy := 0; dy <= 9; dy++ {
		y := 5 + dy
		hw := 2 + dy
		if hw > 11 {
			hw = 11
		}
		for dx := -hw; dx <= hw; dx++ {
			px := 16 + dx
			if dx == -hw || dx == hw || dy == 9 {
				c.Set(px, y, 1)
			} else if dy == 8 {
				if (px & 1) == 0 {
					c.Set(px, y, 7)
				} else {
					c.Set(px, y, 6)
				}
			} else if dx < -hw/2 {
				c.Set(px, y, 5)
			} else if dx > hw/2 {
				c.Set(px, y, 7)
			} else {
				if (dy % 3) == 0 {
					c.Set(px, y, 5)
				} else {
					c.Set(px, y, 6)
				}
			}
		}
	}
	for x := 6; x <= 25; x++ {
		c.Set(x, 14, 2)
		if x == 6 || x == 25 {
			c.Set(x, 14, 1)
		}
	}
	c.Set(15, 14, 14)
	c.Set(16, 14, 14)

	// 6. Radiant sunflower/bell spire finial on top (y=1..5)
	c.FillRect(14, 1, 4, 4, 1)
	c.Set(15, 2, 10)
	c.Set(16, 2, 14)
	c.Set(15, 3, 14)
	c.Set(16, 3, 2)
	c.Set(15, 0, 1)
	c.Set(16, 0, 1)

	// 7. Clover garlands at plinth corners (symmetrical & enclosed in 1px warm oak sel-out 4)
	c.Set(5, 27, 4)
	c.Set(6, 26, 4)
	c.Set(7, 26, 4)
	c.Set(6, 27, 13)
	c.Set(7, 27, 13)
	c.Set(6, 28, 13)
	c.Set(26, 27, 4)
	c.Set(24, 26, 4)
	c.Set(25, 26, 4)
	c.Set(24, 27, 13)
	c.Set(25, 27, 13)
	c.Set(25, 28, 13)

	polishPropSelOut(c)
	return c
}

// buildTunnel4x3 builds the 32x24 px Stage 2 Cat-Tunnel ceiling & low archway (tiles 801..812).
// Features terracotta eaves, timber loft lintel, chamfered archway on bottom row, and an
// UNMISTAKABLE high-contrast carved paw-print keystone (bright gold 14 paw with 3 distinct
// separated toe beans + 1 large rounded pad set against deep roasted-oak 4 & dark ink 1
// inside a cream-stone 8 keystone frame!).
func buildTunnel4x3() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 24)

	// 1. Top row (y = 0..7): Scalloped terracotta roof eaves
	for x := 0; x < 32; x++ {
		c.Set(x, 0, 1)
		c.Set(x, 1, 5)
		c.Set(x, 2, 5)
		c.Set(x, 3, 6)
		c.Set(x, 4, 6)
		c.Set(x, 5, 7)
		c.Set(x, 6, 7)
		c.Set(x, 7, 1)
		if x%4 == 0 {
			c.Set(x, 2, 6)
			c.Set(x, 4, 7)
			c.Set(x, 5, 1)
			c.Set(x, 6, 1)
		}
	}

	// 2. Middle row (y = 8..16): Cream plaster & honey-oak timber loft fascia
	for y := 8; y <= 16; y++ {
		for x := 0; x < 32; x++ {
			col := uint8(8)
			if y == 8 || y == 16 {
				col = 1
			} else if y == 9 {
				col = 9
			} else if y == 15 {
				col = 3
			} else if y == 14 {
				col = 2
			}
			c.Set(x, y, col)
		}
	}
	// Flanking honey-oak vertical loft posts
	for y := 8; y <= 23; y++ {
		c.Set(0, y, 1)
		c.Set(1, y, 2)
		c.Set(2, y, 3)
		c.Set(3, y, 4)
		c.Set(4, y, 1)

		c.Set(27, y, 1)
		c.Set(28, y, 4)
		c.Set(29, y, 3)
		c.Set(30, y, 2)
		c.Set(31, y, 1)
	}

	// 3. Bottom row (y = 16..23): Chamfered honey-oak timber archway opening
	for dy := 0; dy < 8; dy++ {
		y := 16 + dy
		if dy <= 2 {
			for x := 4; x <= 27; x++ {
				if dy == 0 {
					c.Set(x, y, 2)
				} else if dy == 1 {
					c.Set(x, y, 3)
				} else {
					c.Set(x, y, 1)
				}
			}
		}
		braceW := 6 - dy
		if braceW > 0 {
			for dx := 0; dx < braceW; dx++ {
				col := uint8(3)
				if dx == braceW-1 {
					col = 1
				} else if dx == braceW-2 {
					col = 4
				} else if dx == 0 {
					col = 2
				}
				c.Set(4+dx, y, col)
				c.Set(27-dx, y, col)
			}
		}
	}
	for x := 0; x <= 4; x++ {
		c.Set(x, 23, 1)
	}
	for x := 27; x <= 31; x++ {
		c.Set(x, 23, 1)
	}

	// 4. HIGH-CONTRAST CARVED PAW-PRINT KEYSTONE PLAQUE (x=9..22, y=7..19)!
	// Cream beveled outer keystone stone (8) framing a deep roasted-oak/ink recess (1/4)
	// so the luminous golden paw (14) — 3 distinct toe beans + 1 big pad — is unmistakable!
	keystone := [13]string{
		"11111111111111", // y=7: top border
		"18888888888881", // y=8: cream keystone rim
		"18111111111181", // y=9: recessed dark plaque top
		"181441EE144181", // y=10: middle toe bean top
		"181EE1EE1EE181", // y=11: 3 unmistakable bright golden toe beans!
		"181EE4114EE181", // y=12: side toe beans + clear dark gap below middle bean
		"18141EEEE14181", // y=13: top of large rounded main paw pad
		"1811EEEEEE1181", // y=14: wide rounded main paw pad
		"1811EE22EE1181", // y=15: lower sculpted pad curve
		"18141111114181", // y=16: bottom of dark recess
		".188888888881.", // y=17: tapered lower keystone rim
		"..1999999991..", // y=18: keystone bottom bevel
		"...11111111...", // y=19: keystone bottom outline
	}
	for dy, row := range keystone {
		for dx, ch := range row {
			if ch == '.' {
				continue
			}
			c.Set(9+dx, 7+dy, hexToIdx(ch))
		}
	}

	polishPropSelOut(c)
	return c
}

// buildPillar4x4 builds the 32x32 px cream plaster & terracotta brick windmill buttress pillar (tiles 813..828).
func buildPillar4x4() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 32)

	// 1. Top cornice cap (y = 0..7)
	for y := 0; y < 8; y++ {
		for x := 0; x < 32; x++ {
			var col uint8
			switch y {
			case 0:
				col = 1
			case 1:
				col = 14
			case 2:
				col = 2
			case 3:
				col = 3
			case 4:
				col = 4
			case 5:
				col = 1
			case 6:
				if (x % 4) == 0 {
					col = 1
				} else if (x % 4) == 1 {
					col = 5
				} else {
					col = 6
				}
			case 7:
				col = 7
			}
			if x == 0 || x == 31 {
				col = 1
			}
			c.Set(x, y, col)
		}
	}

	// 2. Main pillar shaft (y = 8..24): Cream plaster + terracotta brick quoins + timber frame
	for y := 8; y <= 24; y++ {
		for x := 0; x < 32; x++ {
			col := uint8(8)
			if x == 0 || x == 31 {
				col = 1
			} else if x <= 4 || x >= 27 {
				brickRow := (y - 8) / 4
				if (y-8)%4 == 0 {
					col = 1
				} else if (y-8)%4 == 1 {
					col = 5
				} else if (y-8)%4 == 2 {
					col = 6
				} else {
					col = 7
				}
				quoinEdge := 5
				if brickRow%2 == 1 {
					quoinEdge = 4
				}
				if (x == quoinEdge || x == 31-quoinEdge) && col != 1 {
					col = 1
				}
			} else if x == 5 || x == 26 {
				col = 1
			} else if x == 6 || x == 25 {
				col = 2
			} else if x == 7 || x == 24 {
				col = 3
			} else if x == 8 || x == 23 {
				col = 1
			} else {
				if y == 8 || y == 9 || y == 24 {
					col = 9
				}
			}
			c.Set(x, y, col)
		}
	}

	// Horizontal timber crossbeam + brass medallion + subtle diamond brace inside shaft
	for x := 9; x <= 22; x++ {
		c.Set(x, 15, 1)
		c.Set(x, 16, 2)
		c.Set(x, 17, 3)
		c.Set(x, 18, 4)
		c.Set(x, 19, 1)
	}
	c.FillRect(14, 15, 4, 5, 1)
	c.FillRect(15, 16, 2, 3, 14)
	c.Set(15, 16, 10)
	for i := 0; i < 5; i++ {
		c.Set(10+i, 14-i, 4)
		c.Set(21-i, 14-i, 4)
		c.Set(10+i, 20+i, 4)
		c.Set(21-i, 20+i, 4)
	}

	// 3. Base masonry plinth (y = 25..31): Harmonious slate-stone bevel (15, 12) + terracotta footing
	for y := 25; y < 32; y++ {
		for x := 0; x < 32; x++ {
			var col uint8
			switch y {
			case 25:
				col = 1
			case 26:
				col = 15 // cool stone bevel top highlight
			case 27, 28, 29:
				col = 12
				if x == 10 || x == 21 {
					col = 1
				} else if x == 11 || x == 22 {
					col = 15
				} else if x >= 12 && x <= 19 {
					// Warm terracotta center cornerstone
					if y == 27 {
						col = 5
					} else if y == 28 {
						col = 6
					} else {
						col = 7
					}
				}
			case 30:
				col = 7
			case 31:
				col = 1
			}
			if x == 0 || x == 31 {
				col = 1
			}
			c.Set(x, y, col)
		}
	}

	polishPropSelOut(c)
	return c
}

// buildHazard2x2 builds the 16x16 px sharp spinning timber-and-iron bramble/gear spikes (tiles 829..832).
// Two balanced, symmetrical 8px-period brass-tipped spikes (10, 14, 2, 15) with crisp 1px warm
// roasted-oak sel-out (4) on lit edges and deep ink (1) on shaded right/base edges over an 8px-periodic
// terracotta & oak gear housing (5, 6, 7, 4). Zero truncated spikes; tiles 100% seamlessly horizontally!
func buildHazard2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)
	art := [16]string{
		"...4.......4....",
		"..4A4.....4A4...",
		"..4E4.....4E4...",
		".4AE24...4AE24..",
		".4E2F4...4E2F4..",
		"4E234F4.4E234F4.",
		"42344F4442344F44",
		"4344444143444441",
		"1111111111111111",
		"5555555155555551",
		"666F6661666F6661",
		"7777777177777771",
		"1111111111111111",
		"2223332222233322",
		"4444444444444444",
		"4141414141414141",
	}
	drawHexArt(c, art[:])
	return c
}

func hexToIdx(ch rune) uint8 {
	switch {
	case ch >= '0' && ch <= '9':
		return uint8(ch - '0')
	case ch >= 'A' && ch <= 'F':
		return uint8(ch-'A') + 10
	case ch >= 'a' && ch <= 'f':
		return uint8(ch-'a') + 10
	default:
		panic(fmt.Sprintf("bake_biome2: invalid hex palette rune %q", ch))
	}
}

func drawHexArt(c *bakeart.Canvas, rows []string) {
	for y, row := range rows {
		for x, ch := range row {
			if ch == '.' || ch == ' ' {
				continue
			}
			c.Set(x, y, hexToIdx(ch))
		}
	}
}

func rgb333L1(pal [16][3]uint8, a, b uint8) int {
	pa, pb := pal[a], pal[b]
	dr := int(pa[0]) - int(pb[0])
	if dr < 0 {
		dr = -dr
	}
	dg := int(pa[1]) - int(pb[1])
	if dg < 0 {
		dg = -dg
	}
	db := int(pa[2]) - int(pb[2])
	if db < 0 {
		db = -db
	}
	return dr + dg + db
}

// verifyPanoramaWrap asserts strict horizontal wrap continuity (x=255 vs x=0) across Strips 0..4.
// Exact 2px-periodic dithers (where x=254==0 and x=255==1) are allowed up to L1=3; any non-dither
// step with L1 >= 3 (or any Strip 3 step with L1 >= 3) fails fast.
func verifyPanoramaWrap(pano *bakeart.Canvas, pal [16][3]uint8) error {
	strips := []struct {
		name        string
		y0, y1      int
		strictMaxL1 int
	}{
		{"Strip 0 (sky/clouds)", 0, 47, 3},
		{"Strip 1 (windmills)", 48, 79, 3},
		{"Strip 2 (mauve ridges)", 80, 111, 2},
		{"Strip 3 (honey hills)", 112, 143, 2},
		{"Strip 4 (meadow/horizon)", 144, 159, 3},
	}
	var bad []string
	for _, st := range strips {
		maxL1 := 0
		badRows := 0
		for y := st.y0; y <= st.y1; y++ {
			p252 := pano.Get(pano.W-4, y)
			p253 := pano.Get(pano.W-3, y)
			p254 := pano.Get(pano.W-2, y)
			p255 := pano.Get(pano.W-1, y)
			p0 := pano.Get(0, y)
			p1 := pano.Get(1, y)
			p2 := pano.Get(2, y)
			p3 := pano.Get(3, y)
			d := rgb333L1(pal, p255, p0)
			if d > maxL1 {
				maxL1 = d
			}
			isPeriodicDither := (p254 == p0 && p255 == p1) ||
				(p252 == p0 && p253 == p1 && p254 == p2 && p255 == p3)
			if d > st.strictMaxL1 || (d >= 3 && !isPeriodicDither) {
				badRows++
				bad = append(bad, fmt.Sprintf("%s y=%d (idx %d|%d -> %d|%d, L1=%d)", st.name, y, p254, p255, p0, p1, d))
			}
		}
		fmt.Printf("seam %-24s: col 255|0 maxL1=%d badRows=%d\n", st.name, maxL1, badRows)
	}
	if len(bad) > 0 {
		return fmt.Errorf("plane B seam discontinuity detected:\n  %s", strings.Join(bad, "\n  "))
	}
	return nil
}

// verifyWaterAnimWrap asserts strict 2D torus periodicity across x=31|0 and y=23|0 for all 4 frames.
func verifyWaterAnimWrap(frames []*bakeart.Canvas, pal [16][3]uint8) error {
	var bad []string
	for f, c := range frames {
		maxH, badH := 0, 0
		for y := 0; y < c.H; y++ {
			a, b := c.Get(c.W-1, y), c.Get(0, y)
			d := rgb333L1(pal, a, b)
			if d > maxH {
				maxH = d
			}
			if d >= 3 {
				badH++
				bad = append(bad, fmt.Sprintf("f%d horiz y=%d (%d|%d L1=%d)", f, y, a, b, d))
			}
		}
		maxV, badV := 0, 0
		for x := 0; x < c.W; x++ {
			a, b := c.Get(x, c.H-1), c.Get(x, 0)
			d := rgb333L1(pal, a, b)
			if d > maxV {
				maxV = d
			}
			if d >= 3 {
				badV++
				bad = append(bad, fmt.Sprintf("f%d vert x=%d (%d|%d L1=%d)", f, x, a, b, d))
			}
		}
		fmt.Printf("seam waterAnim f%d            : horiz(31|0) maxL1=%d bad=%d | vert(23|0) maxL1=%d bad=%d\n",
			f, maxH, badH, maxV, badV)
	}
	if len(bad) > 0 {
		return fmt.Errorf("waterAnim 2D seam discontinuity detected (%d edges):\n  %s", len(bad), strings.Join(bad, "\n  "))
	}
	return nil
}

// verifySelOutHygiene asserts that every bright foreground pixel (not in dark sel-out set {1,4,7,12})
// is orthogonally shielded from transparent index 0 by a dark sel-out pixel.
func verifySelOutHygiene(name string, c *bakeart.Canvas, tileWrapX bool) error {
	var leaks []string
	dirs := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			v := c.Get(x, y)
			if v == 0 || isDarkSelOutIdx(v) {
				continue
			}
			for _, d := range dirs {
				nx, ny := x+d[0], y+d[1]
				if ny < 0 || ny >= c.H {
					continue
				}
				if nx < 0 || nx >= c.W {
					if !tileWrapX {
						continue
					}
					nx = wrapX(nx, c.W)
				}
				if c.Get(nx, ny) == 0 {
					leaks = append(leaks, fmt.Sprintf("(%d,%d)=%X touches 0 at (%d,%d)", x, y, v, nx, ny))
					break
				}
			}
		}
	}
	if len(leaks) > 0 {
		return fmt.Errorf("%s missing 1px dark sel-out on %d px: %s", name, len(leaks), strings.Join(leaks, ", "))
	}
	return nil
}

// verifyTileCompleteness asserts that every 8x8 tile in c has non-zero pixels, and if fullOpaqueRows > 0,
// that all tiles in rows 0..fullOpaqueRows-1 are 100% opaque (zero transparent pixels).
func verifyTileCompleteness(name string, c *bakeart.Canvas, fullOpaqueRows int) error {
	tw, th := c.W/8, c.H/8
	for ty := 0; ty < th; ty++ {
		for tx := 0; tx < tw; tx++ {
			nz := 0
			for dy := 0; dy < 8; dy++ {
				for dx := 0; dx < 8; dx++ {
					if c.Get(tx*8+dx, ty*8+dy) != 0 {
						nz++
					}
				}
			}
			if nz == 0 {
				return fmt.Errorf("%s tile (%d,%d) is completely blank", name, tx, ty)
			}
			if ty < fullOpaqueRows && nz != 64 {
				return fmt.Errorf("%s solid tile (%d,%d) has %d transparent pixels (want 0)", name, tx, ty, 64-nz)
			}
		}
	}
	return nil
}

// verifyPlaneRoundTrip checks exact 4bpp EncodePlaneRowMajor -> DecodePlaneRowMajor round-trip integrity.
func verifyPlaneRoundTrip(name string, c *bakeart.Canvas, encoded []byte) error {
	dec := bakeart.DecodePlaneRowMajor(encoded, c.W/8, c.H/8)
	if dec.W != c.W || dec.H != c.H {
		return fmt.Errorf("%s round-trip dim mismatch: got %dx%d, want %dx%d", name, dec.W, dec.H, c.W, c.H)
	}
	for i := range c.Pix {
		if dec.Pix[i] != c.Pix[i] {
			return fmt.Errorf("%s round-trip pixel mismatch at %d: got %d, want %d", name, i, dec.Pix[i], c.Pix[i])
		}
	}
	return nil
}

// verifyStripTransitions asserts that all 4 parallax strip boundaries (y=47|48, 79|80, 111|112, 143|144)
// have uniform matching colors on both sides (zero sky gap, zero parallax seam at any scroll offset!).
func verifyStripTransitions(pano *bakeart.Canvas, pal [16][3]uint8) error {
	splits := []struct {
		name string
		yA   int
		yB   int
		want uint8
	}{
		{"S0|S1 (y=47|48)", 47, 48, 3},
		{"S1|S2 (y=79|80)", 79, 80, 6},
		{"S2|S3 (y=111|112)", 111, 112, 6},
		{"S3|S4 (y=143|144)", 143, 144, 9},
	}
	var bad []string
	for _, sp := range splits {
		maxL1 := 0
		mismatches := 0
		for x := 0; x < pano.W; x++ {
			a, b := pano.Get(x, sp.yA), pano.Get(x, sp.yB)
			d := rgb333L1(pal, a, b)
			if d > maxL1 {
				maxL1 = d
			}
			if a != sp.want || b != sp.want {
				mismatches++
			}
		}
		fmt.Printf("split %-23s: want=%d maxL1=%d mismatches=%d\n", sp.name, sp.want, maxL1, mismatches)
		if mismatches > 0 {
			bad = append(bad, fmt.Sprintf("%s has %d mismatched px (want idx %d)", sp.name, mismatches, sp.want))
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("vertical strip seam discontinuity:\n  %s", strings.Join(bad, "\n  "))
	}
	return nil
}

// appendStage1GrassPreview appends a zoomed 4x Stage 1 grass top comparison panel
// (loaded directly from stage1_grass_top.txt, 2x horizontally wrapped over meadow hill
// and bright sky) to the bottom of the Biome 2 v4 QA sheet.
func appendStage1GrassPreview(base *image.NRGBA) (*image.NRGBA, error) {
	raw, err := os.ReadFile(stage1GrassPath)
	if err != nil {
		return nil, fmt.Errorf("read Stage 1 grass preview %s: %w", stage1GrassPath, err)
	}
	var rows []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		rows = append(rows, s)
	}
	if len(rows) != 8 || len(rows[0]) != 128 {
		return nil, fmt.Errorf("stage1 grass preview %s has %d rows (want 8x128)", stage1GrassPath, len(rows))
	}
	pal3 := bakeart.PalToNRGBA(bakeart.Stage1Pal3)
	meadowBG := bakeart.RGB333ToNRGBA(bakeart.Stage1Pal0[8])
	skyBG := bakeart.RGB333ToNRGBA(bakeart.Stage1Pal0[3])
	bgSheet := color.NRGBA{R: 0x12, G: 0x12, B: 0x1A, A: 0xFF}

	const (
		marginX = 20
		scale   = 4
		extraH  = 180
	)
	bw, bh := base.Bounds().Dx(), base.Bounds().Dy()
	outW := bw
	if marginX*2+256*scale > outW {
		outW = marginX*2 + 256*scale
	}
	out := image.NewNRGBA(image.Rect(0, 0, outW, bh+extraH))
	for y := 0; y < bh+extraH; y++ {
		for x := 0; x < outW; x++ {
			if x < bw && y < bh {
				out.SetNRGBA(x, y, base.NRGBAAt(x, y))
			} else {
				out.SetNRGBA(x, y, bgSheet)
			}
		}
	}

	drawStrip := func(yStart int, bgCol color.NRGBA) {
		for y := 0; y < 14; y++ {
			for x := 0; x < 256; x++ {
				col := bgCol
				if y >= 6 {
					ch := rows[y-6][x&127]
					if ch != '.' && ch != '0' {
						col = pal3[hexToIdx(rune(ch))]
					}
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						out.SetNRGBA(marginX+x*scale+dx, yStart+y*scale+dy, col)
					}
				}
			}
		}
		// Mark horizontal wrap seam x=127|0 with cyan tick at top
		for dy := 0; dy < 12; dy++ {
			out.SetNRGBA(marginX+128*scale, yStart+dy, color.NRGBA{R: 80, G: 240, B: 255, A: 255})
		}
	}

	drawStrip(bh+16, meadowBG)
	drawStrip(bh+88, skyBG)
	return out, nil
}

func main() {
	// 1. Validate Palette 3 HUD lock before doing anything.
	if err := bakeart.VerifyPal3HUDLock(bakeart.Biome2Pal3); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}

	// 2. Build, wrap-check & deduplicate Plane B Panorama (256x160 -> <= 308 unique tiles).
	pano := buildPanorama()
	if err := verifyPanoramaWrap(pano, bakeart.Biome2Pal0); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}
	if err := verifyStripTransitions(pano, bakeart.Biome2Pal0); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}
	bgMap, bgTiles, uniqueCount, err := bakeart.DeduplicatePanorama(pano, 308)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: panorama deduplication failed: %v\n", err)
		os.Exit(1)
	}
	// Verify row 19 uses a single uniform repeatable horizon tile across all 32 columns.
	horizonTile := bgMap[19][0]
	for tx := 1; tx < 32; tx++ {
		if bgMap[19][tx] != horizonTile {
			fmt.Fprintf(os.Stderr, "FATAL: row 19 col %d tile %d != horizon tile %d\n", tx, bgMap[19][tx], horizonTile)
			os.Exit(1)
		}
	}

	// 3. Build & torus-wrap-check 4-frame 4x3 Animated Wind-Mist Backdrop (1536 bytes).
	waterAnim, waterFrames := buildWaterAnim()
	if len(waterAnim) != 4*12*32 {
		fmt.Fprintf(os.Stderr, "FATAL: biome2WaterAnim len=%d, want 1536\n", len(waterAnim))
		os.Exit(1)
	}
	if err := verifyWaterAnimWrap(waterFrames, bakeart.Biome2Pal0); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}

	// 4. Build Plane A Foreground Tileset (130 tiles = 4160 bytes).
	ground := buildGround16x6()
	bridge := buildBridge2x2()
	ledge := buildLedge3x2()
	decorA := buildDecorA2x1()
	decorB := buildDecorB2x2()
	decorC := buildDecorC2x1()
	shrine := buildShrine4x4()

	var fgTiles []byte
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(ground)...)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(bridge)...)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(ledge)...)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(decorA)...)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(decorB)...)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(decorC)...)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(shrine)...)
	if len(fgTiles) != 130*32 {
		fmt.Fprintf(os.Stderr, "FATAL: biome2FgTiles len=%d, want 4160\n", len(fgTiles))
		os.Exit(1)
	}

	// 5. Build Biome 2 Extra FG Tiles (32 tiles = 1024 bytes).
	tunnel := buildTunnel4x3()
	pillar := buildPillar4x4()
	hazard := buildHazard2x2()

	var extraTiles []byte
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(tunnel)...)
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(pillar)...)
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(hazard)...)
	if len(extraTiles) != 32*32 {
		fmt.Fprintf(os.Stderr, "FATAL: biome2ExtraTiles len=%d, want 1024\n", len(extraTiles))
		os.Exit(1)
	}

	// 6. Automated AuditSpriteV2, 1px dark sel-out, solid-tile completeness & 4bpp round-trip audits.
	auditItems := []struct {
		name           string
		c              *bakeart.Canvas
		tileWrapX      bool
		fullOpaqueRows int
		seamMask       uint8
	}{
		{"ground", ground, true, 6, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom},
		{"bridge", bridge, true, 1, bakeart.SeamLeft | bakeart.SeamRight},
		{"ledge", ledge, false, 0, 0},
		{"decorA", decorA, false, 0, 0},
		{"decorB", decorB, false, 0, 0},
		{"decorC", decorC, true, 1, bakeart.SeamLeft | bakeart.SeamRight},
		{"shrine", shrine, false, 0, 0},
		{"tunnel", tunnel, false, 2, 0},
		{"pillar", pillar, false, 4, 0},
		{"hazard", hazard, true, 0, bakeart.SeamLeft | bakeart.SeamRight},
	}
	for _, it := range auditItems {
		if err := verifyTileCompleteness(it.name, it.c, it.fullOpaqueRows); err != nil {
			fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
			os.Exit(1)
		}
		if err := verifyPlaneRoundTrip(it.name, it.c, bakeart.EncodePlaneRowMajor(it.c)); err != nil {
			fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
			os.Exit(1)
		}
		a := bakeart.AuditSpriteV2(it.c, bakeart.SelOutOpts{
			InkIdx:         1,
			MaxBlackExtPct: 35,
			AllowSeamMask:  it.seamMask,
		})
		fmt.Printf("audit %-8s: nonzero=%4d holes=%d strays=%d blackExt=%2d%% doubles=%d pass=%v\n",
			it.name, a.Hygiene.NonZeroPixels, a.Hygiene.InteriorHoleCount, a.Hygiene.StrayPixelCount,
			a.SelOut.BlackExteriorPct, a.SelOut.ExtBlackDoubleCount, a.Pass)
		if !a.Pass {
			fmt.Fprintf(os.Stderr, "FATAL: %s failed AuditSpriteV2: %s\n", it.name, strings.Join(a.Reasons, "; "))
			os.Exit(1)
		}
		if err := verifySelOutHygiene(it.name, it.c, it.tileWrapX); err != nil {
			fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
			os.Exit(1)
		}
	}

	// 7. Emit examples/chibitenshi/art_biome2.go with exact Apache-2.0 header and generated marker.
	var sb strings.Builder
	sb.WriteString(bakeart.ApacheHeader)
	sb.WriteString("\n// Code generated by examples/chibitenshi/tools/bake_biome2; DO NOT EDIT.\n\n")
	sb.WriteString("package main\n\n")
	sb.WriteString("// Stage 2: HONEYCOMB WINDMILLS — Golden-amber sunset parallax panorama,\n")
	sb.WriteString("// animated wind-mist backdrop, and Plane A timber/terracotta biome tiles.\n\n")

	sb.WriteString(bakeart.FormatGoPalette("biome2Pal0", bakeart.Biome2Pal0))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoPalette("biome2Pal3", bakeart.Biome2Pal3))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoBgMap("biome2BgMap", bgMap))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome2BgTiles", bgTiles))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome2WaterAnim", waterAnim))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome2FgTiles", fgTiles))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome2ExtraTiles", extraTiles))

	if err := os.MkdirAll(filepath.Dir(outGoPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: mkdir %s: %v\n", filepath.Dir(outGoPath), err)
		os.Exit(1)
	}
	if err := os.WriteFile(outGoPath, []byte(sb.String()), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: write %s: %v\n", outGoPath, err)
		os.Exit(1)
	}

	// 8. Render mandatory 4-section QA contact sheet PNG + Stage 1 grass top comparison.
	qaImg := bakeart.RenderBiomeQASheet(
		"STAGE 2: HONEYCOMB WINDMILLS V4 - GROUNDED HILLS + S1 GRASS QA",
		bakeart.Biome2Pal0,
		bakeart.Biome2Pal3,
		bgMap,
		bgTiles,
		waterAnim,
		fgTiles,
		extraTiles,
	)
	qaImg, err = appendStage1GrassPreview(qaImg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}
	if err := bakeart.SavePNG(outQAPath, qaImg); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: save QA PNG: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("OK: wrote %s and %s\n", outGoPath, outQAPath)
	fmt.Printf("  biome2BgTiles:    %d unique tiles (%d bytes, max 308 tiles)\n", uniqueCount, len(bgTiles))
	fmt.Printf("  biome2WaterAnim:  %d tiles (%d bytes)\n", len(waterAnim)/32, len(waterAnim))
	fmt.Printf("  biome2FgTiles:    %d tiles (%d bytes)\n", len(fgTiles)/32, len(fgTiles))
	fmt.Printf("  biome2ExtraTiles: %d tiles (%d bytes)\n", len(extraTiles)/32, len(extraTiles))
}
