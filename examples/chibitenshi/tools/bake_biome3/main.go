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

// Command bake_biome3 generates Stage 3 (Lantern Cloud Harbor) Mega Drive
// 4bpp art banks (examples/chibitenshi/art_biome3.go) and its mandatory
// visual QA sheet (build/qa/biome3_qa.png).
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

// 4x4 Bayer threshold matrix (0..15) for authentic 1992 Mega Drive dithering.
var bayer4 = [4][4]int{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

// selOutMapBiome3Pal3 maps Biome3Pal3 surface indices to hue-shifted 1px dark
// selective-outline (sel-out) shades for authentic 1992 Mega Drive anime craft:
//   - Warm dock timber (2,3), crimson lacquer (13), and gold/amber lanterns (8,9,14) -> 4 ({2,1,1} deep umber/crimson)
//   - Sea-jade eaves & harbor masonry (5,6,15) -> 7 ({0,2,3} deep sea-jade)
//   - Deep undersides keep 1 ({0,0,1} midnight ink).
var selOutMapBiome3Pal3 = [16]uint8{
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
	10: 7,
	11: 7,
	12: 7,
	13: 4,
	14: 4,
	15: 7,
}

func wrapMod(v, m int) int {
	r := v % m
	if r < 0 {
		r += m
	}
	return r
}

func setWrapX(c *bakeart.Canvas, x, y int, col uint8) {
	if y < 0 || y >= c.H {
		return
	}
	c.Set(wrapMod(x, c.W), y, col)
}

func fillRectWrapX(c *bakeart.Canvas, x, y, w, h int, col uint8) {
	for yy := y; yy < y+h; yy++ {
		if yy < 0 || yy >= c.H {
			continue
		}
		for xx := x; xx < x+w; xx++ {
			c.Set(wrapMod(xx, c.W), yy, col)
		}
	}
}

// fillDitheredBand fills [y0, y1) with a smooth Bayer-dithered gradient from colA to colB.
func fillDitheredBand(c *bakeart.Canvas, y0, y1 int, colA, colB uint8) {
	span := y1 - y0
	if span <= 0 {
		return
	}
	for y := y0; y < y1; y++ {
		t := float64(y-y0) / float64(span)
		// Quantize to 5 clean dither steps to preserve tile deduplication.
		step := int(math.Round(t * 4.0))
		for x := 0; x < c.W; x++ {
			b := bayer4[y&3][x&3]
			col := colA
			switch step {
			case 0:
				col = colA
			case 1:
				if b < 4 {
					col = colB
				}
			case 2:
				if b < 8 {
					col = colB
				}
			case 3:
				if b < 12 {
					col = colB
				}
			default:
				col = colB
			}
			c.Set(x, y, col)
		}
	}
}

type cloudLobe struct{ cx, cy, rx, ry int }

// drawCloudCluster renders a unified multi-lobe 16-bit cumulus cloud (matching bg_calm_sky.png):
// builds a combined silhouette mask first so lobes merge smoothly without interior seams,
// then shades top-lit warm twilight rim (4), lavender body (5), and Bayer-dithered belly (6).
func drawCloudCluster(c *bakeart.Canvas, lobes []cloudLobe, yMin, yMax int) {
	w := c.W
	mask := make([]bool, w*c.H)
	for _, lb := range lobes {
		if lb.rx <= 0 || lb.ry <= 0 {
			continue
		}
		rx2 := float64(lb.rx * lb.rx)
		ry2 := float64(lb.ry * lb.ry)
		for dy := -lb.ry; dy <= lb.ry; dy++ {
			y := lb.cy + dy
			if y < yMin || y >= yMax || y < 0 || y >= c.H {
				continue
			}
			for dx := -lb.rx; dx <= lb.rx; dx++ {
				if float64(dx*dx)/rx2+float64(dy*dy)/ry2 <= 1.0 {
					wx := wrapMod(lb.cx+dx, w)
					mask[y*w+wx] = true
				}
			}
		}
	}

	// Shade unified silhouette based on vertical distance from top/bottom cloud boundary.
	for y := yMin; y < yMax; y++ {
		if y < 0 || y >= c.H {
			continue
		}
		for x := 0; x < w; x++ {
			if !mask[y*w+x] {
				continue
			}
			// Distance to upper sky edge (0..6)
			topDist := 0
			for d := 1; d <= 5; d++ {
				if y-d < yMin || !mask[(y-d)*w+x] {
					break
				}
				topDist = d
			}
			// Distance to lower cloud edge (0..6)
			botDist := 0
			for d := 1; d <= 5; d++ {
				if y+d >= yMax || !mask[(y+d)*w+x] {
					break
				}
				botDist = d
			}

			b := bayer4[y&3][x&3]
			var col uint8 = 5
			if topDist <= 1 {
				col = 4
			} else if topDist == 2 {
				if b < 8 {
					col = 4
				} else {
					col = 5
				}
			} else if botDist == 0 {
				col = 6
			} else if botDist == 1 {
				if b < 10 {
					col = 6
				} else {
					col = 5
				}
			} else if botDist == 2 {
				if b < 5 {
					col = 6
				} else {
					col = 5
				}
			}
			c.Set(x, y, col)
		}
	}
}

// drawLineWrapX draws a 1px Bresenham line wrapped horizontally, clamped vertically to [yMin, yMax).
func drawLineWrapX(c *bakeart.Canvas, x0, y0, x1, y1, yMin, yMax int, col uint8) {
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
		if y0 >= yMin && y0 < yMax {
			c.Set(wrapMod(x0, c.W), y0, col)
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

// drawBGLantern stamps a glowing twilight harbor lantern dot on Plane B with soft amber halo.
func drawBGLantern(c *bakeart.Canvas, x, y, yMin, yMax int, crimson bool) {
	core := uint8(11)
	halo := uint8(12)
	if crimson {
		core = 12
		halo = 13
	}
	for _, off := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		yy := y + off[1]
		if yy >= yMin && yy < yMax {
			c.Set(wrapMod(x+off[0], c.W), yy, halo)
		}
	}
	if y >= yMin && y < yMax {
		c.Set(wrapMod(x, c.W), y, core)
	}
}

// buildPanorama constructs the 256x160 (32x20 tile) 100% horizontally seamless
// Stage 3 Lantern Cloud Harbor Plane B parallax panorama.
func buildPanorama() *bakeart.Canvas {
	c := bakeart.NewCanvas(256, 160)

	// =========================================================================
	// STRIP 0 (Rows 0..5, y=0..47): Deep twilight indigo-to-violet dusk sky,
	// twinkling evening stars, and soft sculpted dusk cloud wisps.
	// =========================================================================
	c.FillRect(0, 0, 256, 16, 1)
	fillDitheredBand(c, 16, 26, 1, 2)
	c.FillRect(0, 26, 256, 12, 2)
	fillDitheredBand(c, 38, 48, 2, 3)

	// Sparse twinkling evening stars (clean open sky preserves tile deduplication).
	stars := [][3]int{
		{18, 6, 1}, {52, 11, 0}, {84, 5, 0}, {116, 13, 1},
		{148, 7, 0}, {182, 4, 1}, {214, 12, 0}, {244, 8, 0},
		{34, 19, 0}, {100, 21, 0}, {166, 18, 0}, {230, 20, 0},
	}
	for _, st := range stars {
		sx, sy, big := st[0], st[1], st[2]
		if big == 1 {
			setWrapX(c, sx, sy, 11)
			setWrapX(c, sx-1, sy, 4)
			setWrapX(c, sx+1, sy, 4)
			setWrapX(c, sx, sy-1, 4)
			setWrapX(c, sx, sy+1, 4)
		} else {
			setWrapX(c, sx, sy, 11)
		}
	}

	// Organic multi-lobe dusk cumulus wisps in Strip 0 (strictly inside y=18..46, wrapping at x=0/256).
	drawCloudCluster(c, []cloudLobe{
		// Cloud A (straddles seam x=256/0 seamlessly!)
		{242, 37, 10, 3}, {251, 34, 11, 5}, {3, 31, 10, 6}, {13, 35, 11, 4}, {22, 37, 8, 2},
		// Cloud B (center-left)
		{66, 30, 9, 3}, {76, 27, 10, 5}, {86, 24, 9, 6}, {96, 28, 10, 4}, {105, 30, 7, 2},
		// Cloud C (right)
		{158, 38, 9, 3}, {169, 35, 11, 5}, {180, 32, 10, 6}, {191, 36, 11, 4}, {201, 38, 8, 2},
	}, 16, 46)

	// =========================================================================
	// STRIP 1 (Rows 6..9, y=48..79): Organic billowing dusk cloud bank with
	// distant skyship mast silhouettes and warm distant lantern dots.
	// =========================================================================
	c.FillRect(0, 48, 256, 14, 3)
	fillDitheredBand(c, 62, 72, 3, 5)
	c.FillRect(0, 72, 256, 8, 5)

	// Distant skyship silhouettes rising behind the cloud bank (2 skyships across 256px).
	drawSkyship := func(cx, hullY int) {
		for dy := 0; dy < 5; dy++ {
			hw := 15 - dy*2
			if hw < 4 {
				hw = 4
			}
			fillRectWrapX(c, cx-hw, hullY+dy, hw*2, 1, 7)
		}
		// Raised stern & bowsprit
		fillRectWrapX(c, cx-12, hullY-2, 7, 3, 7)
		fillRectWrapX(c, cx+8, hullY-1, 6, 2, 7)
		drawLineWrapX(c, cx+13, hullY-1, cx+19, hullY-4, 48, 76, 15)
		// Main mast & foremast
		mastTop := hullY - 15
		if mastTop < 49 {
			mastTop = 49
		}
		fillRectWrapX(c, cx-1, mastTop, 2, hullY-mastTop, 15)
		fillRectWrapX(c, cx+7, mastTop+4, 1, hullY-(mastTop+4), 15)
		// Yardarms
		fillRectWrapX(c, cx-8, mastTop+4, 16, 1, 15)
		fillRectWrapX(c, cx-6, mastTop+9, 12, 1, 15)
		fillRectWrapX(c, cx+3, mastTop+8, 9, 1, 15)
		// Furled cloud-sails
		fillRectWrapX(c, cx-7, mastTop+5, 14, 2, 6)
		fillRectWrapX(c, cx-5, mastTop+10, 10, 2, 6)
		// Rigging stays
		drawLineWrapX(c, cx, mastTop, cx-11, hullY-1, 48, 76, 6)
		drawLineWrapX(c, cx, mastTop, cx+13, hullY-1, 48, 76, 6)
		// Warm stern, bow, & masthead lanterns
		drawBGLantern(c, cx-11, hullY-1, 48, 76, false)
		drawBGLantern(c, cx, mastTop-1, 48, 76, false)
		drawBGLantern(c, cx+11, hullY, 48, 76, true)
	}
	drawSkyship(58, 65)
	drawSkyship(186, 66)

	// Lush, varied, unified billowing cloud bank across Strip 1 (y=54..79) like bg_calm_sky.png.
	drawCloudCluster(c, []cloudLobe{
		// Sweeping lower bank base (solid undulating cumulus horizon)
		{8, 74, 18, 8}, {28, 71, 16, 9}, {46, 75, 16, 7},
		{66, 74, 15, 7}, {84, 72, 18, 9}, {104, 68, 17, 11},
		{120, 64, 14, 10}, {134, 69, 16, 10}, {152, 74, 17, 8},
		{172, 75, 16, 7}, {194, 74, 16, 7}, {214, 70, 17, 10},
		{232, 66, 15, 10}, {246, 72, 18, 9},
		// Soft cumulus crown bumps
		{26, 65, 9, 5}, {108, 60, 10, 6}, {122, 58, 8, 5}, {230, 61, 9, 5},
	}, 52, 80)
	// Smooth bottom mist on y=77..79 so Strip 1 blends cleanly into Strip 2 at any scroll offset.
	fillDitheredBand(c, 76, 80, 5, 6)

	// =========================================================================
	// STRIP 2 (Rows 10..13, y=80..111): Floating harbor island silhouettes &
	// pagoda-roofed lighthouse spires studded with amber & crimson lanterns.
	// =========================================================================
	c.FillRect(0, 80, 256, 12, 6)
	fillDitheredBand(c, 92, 102, 6, 5)
	fillDitheredBand(c, 102, 112, 5, 7)

	drawPagoda := func(cx, baseY, tiers, baseW int, lighthouse bool) {
		y := baseY
		for t := 0; t < tiers; t++ {
			w := baseW - t*3
			if w < 6 {
				w = 6
			}
			storyH := 4
			fillRectWrapX(c, cx-w/2+1, y-storyH, w-2, storyH, 7)
			setWrapX(c, cx-w/2+1, y-storyH+1, 15)
			setWrapX(c, cx+w/2-2, y-storyH+1, 15)
			if lighthouse && t == tiers-1 {
				// Glowing lighthouse lantern room + soft warm dusk beam glint
				fillRectWrapX(c, cx-2, y-storyH+1, 4, 2, 11)
				setWrapX(c, cx-3, y-storyH+1, 12)
				setWrapX(c, cx+2, y-storyH+1, 12)
				setWrapX(c, cx-4, y-storyH+1, 4)
				setWrapX(c, cx+3, y-storyH+1, 4)
			} else if t%2 == 0 {
				setWrapX(c, cx, y-2, 11)
				setWrapX(c, cx-1, y-2, 12)
			}
			roofY := y - storyH
			roofW := w + 4
			fillRectWrapX(c, cx-roofW/2, roofY-1, roofW, 2, 15)
			fillRectWrapX(c, cx-roofW/2+2, roofY-2, roofW-4, 1, 7)
			setWrapX(c, cx-roofW/2-1, roofY-2, 15)
			setWrapX(c, cx+roofW/2, roofY-2, 15)
			fillRectWrapX(c, cx-roofW/2+3, roofY-2, roofW-6, 1, 6)
			if t == 0 {
				drawBGLantern(c, cx-roofW/2, roofY+1, 80, 111, true)
				drawBGLantern(c, cx+roofW/2-1, roofY+1, 80, 111, true)
			}
			y -= storyH + 2
		}
		fillRectWrapX(c, cx, y-4, 1, 4, 15)
		if lighthouse {
			drawBGLantern(c, cx, y-4, 80, 111, false)
		}
	}

	drawFloatingIsland := func(cx, topY, halfW, depth int) {
		for dy := 0; dy < depth; dy++ {
			t := float64(dy) / float64(depth)
			hw := int(float64(halfW) * (1.0 - t*t*0.72))
			for dx := -hw; dx <= hw; dx++ {
				yy := topY + dy
				if yy < 80 || yy >= 111 {
					continue
				}
				col := uint8(7)
				if dy == 0 {
					col = 6
				} else if dy > depth*2/3 || dx < -hw+2 || dx > hw-2 {
					col = 15
				}
				setWrapX(c, cx+dx, yy, col)
			}
		}
		drawCloudCluster(c, []cloudLobe{
			{cx - halfW/2, topY + depth - 1, halfW / 2, 3},
			{cx + halfW/2, topY + depth - 1, halfW / 2, 3},
		}, 84, 111)
	}

	// Island 1 (x=42): Grand Pagoda Lighthouse Island
	drawFloatingIsland(42, 102, 28, 7)
	drawPagoda(42, 102, 3, 16, true)
	drawPagoda(24, 103, 1, 10, false)
	drawPagoda(60, 103, 1, 10, false)

	// Island 2 (x=136): Cozy Harbor Village Islet
	drawFloatingIsland(136, 101, 34, 8)
	drawPagoda(120, 101, 2, 14, false)
	drawPagoda(140, 101, 2, 16, false)
	drawPagoda(158, 102, 1, 12, false)
	drawBGLantern(c, 130, 99, 80, 111, false)
	drawBGLantern(c, 149, 99, 80, 111, true)

	// Island 3 (straddles seam x=232..14): Twin-Spire Cloud Anchorage
	drawFloatingIsland(242, 102, 26, 7)
	drawPagoda(234, 102, 2, 14, true)
	drawPagoda(252, 103, 2, 12, false)
	drawBGLantern(c, 243, 100, 80, 111, false)

	// Soft misty horizon rim at bottom of Strip 2 (y=110..111).
	for x := 0; x < 256; x++ {
		if (x & 1) == 0 {
			c.Set(x, 110, 7)
		}
		c.Set(x, 111, 7)
	}

	// =========================================================================
	// STRIP 3 (Rows 14..17, y=112..143): Suspended sky-docks, arched wooden
	// jetties, festoon lanterns, and reflections over the teal cloud-sea rim.
	// =========================================================================
	c.FillRect(0, 112, 256, 14, 7)
	fillDitheredBand(c, 126, 132, 7, 10)
	c.FillRect(0, 132, 256, 4, 10)
	fillDitheredBand(c, 136, 140, 10, 9)
	c.FillRect(0, 140, 256, 4, 9)

	// Soft seafoam cloud-sea horizon line at y=132.
	for x := 0; x < 256; x++ {
		if (x % 16) < 10 {
			c.Set(x, 132, 8)
		}
		if (x % 32) < 5 {
			c.Set(x, 132, 14)
		}
	}

	// Repeating suspended sky-dock & arched wooden jetty (period 128px -> 2x across 256px).
	for rep := 0; rep < 2; rep++ {
		ox := rep * 128
		fillRectWrapX(c, ox, 124, 128, 3, 15)
		fillRectWrapX(c, ox, 124, 128, 1, 6)

		for a := 0; a < 4; a++ {
			ax := ox + a*32
			fillRectWrapX(c, ax, 126, 4, 8, 15)
			fillRectWrapX(c, ax+1, 126, 1, 7, 7)
			for dx := 4; dx < 32; dx++ {
				t := float64(dx-18) / 14.0
				archDrop := int(math.Round(t * t * 5.0))
				for dy := 0; dy <= archDrop; dy++ {
					setWrapX(c, ax+dx, 127+dy, 15)
				}
			}
			if a%2 == 0 {
				fillRectWrapX(c, ax+1, 115, 2, 9, 15)
				fillRectWrapX(c, ax-1, 116, 6, 1, 15)
				drawBGLantern(c, ax-1, 118, 112, 132, false)
				drawBGLantern(c, ax+4, 118, 112, 132, false)
			} else {
				fillRectWrapX(c, ax-6, 117, 16, 7, 15)
				fillRectWrapX(c, ax-4, 119, 12, 5, 7)
				fillRectWrapX(c, ax-9, 115, 22, 2, 15)
				fillRectWrapX(c, ax-7, 114, 18, 1, 6)
				setWrapX(c, ax-10, 114, 15)
				setWrapX(c, ax+13, 114, 15)
				drawBGLantern(c, ax+1, 121, 112, 132, true)
			}
		}

		// Catenary lantern garland draped between piers
		for gx := 0; gx < 128; gx++ {
			local := gx % 32
			sag := int(math.Round(3.0 * math.Sin(float64(local)*math.Pi/32.0)))
			gy := 118 + sag
			if local > 4 && local < 28 && local%2 == 0 {
				setWrapX(c, ox+gx, gy, 15)
			}
			if local == 16 {
				drawBGLantern(c, ox+gx, gy+1, 112, 132, false)
			}
		}

		// Warm tapered shimmering lantern reflections over the teal cloud-sea (y=133..140).
		reflXs := []struct {
			x       int
			crimson bool
		}{
			{ox + 1, false}, {ox + 16, false}, {ox + 33, true},
			{ox + 65, false}, {ox + 80, false}, {ox + 97, true},
		}
		for _, rf := range reflXs {
			for dy := 0; dy < 7; dy += 2 {
				ry := 133 + dy
				w := 3 - dy/2
				if w < 1 {
					w = 1
				}
				cOuter := uint8(12)
				cInner := uint8(11)
				if rf.crimson {
					cOuter = 13
					cInner = 12
				}
				fillRectWrapX(c, rf.x-w, ry, w*2+1, 1, cOuter)
				if dy <= 2 {
					setWrapX(c, rf.x, ry, cInner)
				}
			}
		}
	}

	// =========================================================================
	// STRIP 4 (Rows 18..19, y=144..159): Near wooden harbor piling silhouettes
	// & teal sea-of-clouds swell tapering into a 100% uniform repeatable
	// horizon fill on Row 19 (biome3BgMap[19][0])!
	// =========================================================================
	c.FillRect(0, 144, 256, 4, 9)
	c.FillRect(0, 148, 256, 4, 10)
	for x := 0; x < 256; x++ {
		wave := int(math.Round(1.5 * math.Sin(float64(x)*2.0*math.Pi/32.0)))
		wy := 146 + wave
		if wy >= 144 && wy <= 150 {
			c.Set(x, wy, 8)
			if (x % 16) < 6 {
				c.Set(x, wy-1, 14)
			}
		}
	}
	for p := 0; p < 4; p++ {
		px := p*64 + 12
		fillRectWrapX(c, px, 144, 6, 8, 15)
		fillRectWrapX(c, px+1, 144, 2, 7, 7)
		setWrapX(c, px+1, 144, 6)
		fillRectWrapX(c, px+28, 146, 4, 6, 15)
		fillRectWrapX(c, px+29, 146, 1, 5, 7)
		for dx := 6; dx < 28; dx++ {
			sag := int(math.Round(2.2 * math.Sin(float64(dx-6)*math.Pi/22.0)))
			setWrapX(c, px+dx, 146+sag, 15)
		}
		fillRectWrapX(c, px-1, 151, 8, 1, 10)
		fillRectWrapX(c, px+27, 151, 6, 1, 10)
	}

	// Row 19 (y=152..159): 100% UNIFORM repeatable 8x8 misty teal cloud-sea horizon tile!
	// Staggered organic cloud-wave ripples prevent harsh horizontal scanline banding across rows 19..21.
	horizonTile := [8]string{
		"AA99AAAA",
		"A9889AAA",
		"A99999AA",
		"AAAA99AA",
		"AAAA9889",
		"AAA99999",
		"A999AAAA",
		"AAAAAAAA",
	}
	for tx := 0; tx < 32; tx++ {
		for ry := 0; ry < 8; ry++ {
			for rx := 0; rx < 8; rx++ {
				var col uint8 = 10
				switch horizonTile[ry][rx] {
				case '8':
					col = 8
				case '9':
					col = 9
				case 'A':
					col = 10
				}
				c.Set(tx*8+rx, 152+ry, col)
			}
		}
	}

	return c
}

// buildWaterAnim constructs the 4-frame 4x3 (32x24) animated teal sea-of-clouds strip.
// Tiles 100% seamlessly horizontally (mod 32) and vertically (mod 24), and animates smoothly.
func buildWaterAnim() []byte {
	out := make([]byte, 0, 4*12*32)
	for frame := 0; frame < 4; frame++ {
		c := bakeart.NewCanvas(32, 24)
		shift := frame * 8

		c.Fill(10)

		for y := 0; y < 24; y++ {
			for x := 0; x < 32; x++ {
				sx := float64(wrapMod(x+shift, 32))
				band := y / 8
				localY := y % 8
				bandShift := float64(band * 11)
				waveX := sx + bandShift
				crestY := 2.7 + 1.4*math.Sin(waveX*2.0*math.Pi/32.0) + 0.55*math.Cos(waveX*4.0*math.Pi/32.0)
				dist := float64(localY) - crestY

				if dist >= -0.7 && dist < 0.55 {
					if math.Sin(waveX*2.0*math.Pi/32.0) > -0.15 {
						c.Set(x, y, 14)
					} else {
						c.Set(x, y, 8)
					}
				} else if dist >= 0.55 && dist < 2.25 {
					c.Set(x, y, 8)
				} else if dist >= 2.25 && dist < 4.5 {
					if bayer4[y&3][x&3] < 10 {
						c.Set(x, y, 9)
					} else {
						c.Set(x, y, 10)
					}
				} else if dist < -0.7 && dist >= -1.8 {
					c.Set(x, y, 9)
				}
			}
		}

		// Faint reflected golden lantern shimmers drifting & twinkling gently across the cloud-sea.
		shimmers := [][4]int{
			{6, 5, 0, 3},
			{22, 13, 2, 3},
			{14, 21, 1, 2},
			{28, 4, 3, 2},
		}
		for _, sh := range shimmers {
			sx := wrapMod(sh[0]-shift/2, 32)
			sy := sh[1]
			phase := (frame + sh[2]) % 4
			if phase == 0 || phase == 1 {
				c.Set(wrapMod(sx-1, 32), sy, 12)
				c.Set(sx, sy, 11)
				if sh[3] >= 3 {
					c.Set(wrapMod(sx+1, 32), sy, 12)
				}
			} else if phase == 2 {
				c.Set(sx, sy, 12)
			}
		}

		out = append(out, bakeart.EncodePlaneRowMajor(c)...)
	}
	return out
}

// buildGround16x6 crafts the 128x48 (16x6 tiles) 100% horizontally seamless
// Stage 3 Lantern Cloud Harbor dock pier & stone masonry foreground ground.
func buildGround16x6() *bakeart.Canvas {
	c := bakeart.NewCanvas(128, 48)

	// =========================================================================
	// ROWS 1..5 (y=8..47): Heavy varied harbor stone pier masonry, wet cross-braced
	// dock pilings, hanging harbor ropes with brass cleats, and recessed lanterns.
	// =========================================================================
	c.FillRect(0, 8, 128, 40, 7)

	// Varied hand-hewn ashlar harbor stone courses (period 64px -> 2x across 128px, 100% seamless!).
	type courseDef struct {
		y0, h  int
		widths []int // sum MUST equal 64
		offset int
	}
	courses := []courseDef{
		{8, 8, []int{18, 14, 20, 12}, 0},
		{16, 8, []int{14, 20, 12, 18}, 6},
		{24, 8, []int{20, 12, 16, 16}, 10},
		{32, 8, []int{12, 18, 14, 20}, 4},
		{40, 8, []int{16, 16, 20, 12}, 14},
	}
	for ci, cs := range courses {
		for rep := 0; rep < 2; rep++ {
			bx := rep * 64
			for bi, bw := range cs.widths {
				x0 := wrapMod(bx+cs.offset, 128)
				for dy := 0; dy < cs.h; dy++ {
					yy := cs.y0 + dy
					for dx := 0; dx < bw; dx++ {
						xx := wrapMod(x0+dx, 128)
						var col uint8 = 6
						if dy == cs.h-1 || dx == bw-1 {
							col = 1
						} else if dy == 0 {
							if dx > 0 && dx < bw-2 {
								col = 15
							} else {
								col = 6
							}
						} else if dx == 0 {
							if dy < cs.h-2 {
								col = 15
							} else {
								col = 7
							}
						} else if dy == cs.h-2 || dx == bw-2 {
							col = 7
						} else {
							// Organic stone texture, subtle chisel cracks, & sea-jade lichen
							h := (xx*37 + yy*73 + ci*19 + bi*11) & 15
							if h == 0 || h == 7 {
								col = 7
							} else if h == 3 && dy <= 3 {
								col = 15
							} else if h == 11 && dy >= cs.h-3 {
								col = 5
							}
						}
						c.Set(xx, yy, col)
					}
				}
				// Subtle bevelled corner notch on larger stones for Mega Drive 16-bit depth
				if bw >= 18 {
					setWrapX(c, x0+bw-2, cs.y0+1, 7)
					setWrapX(c, x0+1, cs.y0+cs.h-2, 7)
				}
				bx += bw
			}
		}
	}

	// Cross-braced wet dock timber pilings (every 64px: x=5..14 and x=69..78).
	for rep := 0; rep < 2; rep++ {
		px := rep * 64
		drawBrace := func(x0, y0, x1, y1 int) {
			steps := 32
			for i := 0; i <= steps; i++ {
				t := float64(i) / float64(steps)
				bx := int(math.Round(float64(x0) + t*float64(x1-x0)))
				by := int(math.Round(float64(y0) + t*float64(y1-y0)))
				setWrapX(c, bx, by-2, 1)
				setWrapX(c, bx, by-1, 2)
				setWrapX(c, bx, by, 3)
				setWrapX(c, bx, by+1, 4)
				setWrapX(c, bx, by+2, 1)
			}
		}
		drawBrace(px+13, 12, px+30, 44)
		drawBrace(px+30, 12, px+13, 44)

		// Sturdy wet vertical dock piling (10px wide, x=px+5..px+14)
		for y := 8; y < 48; y++ {
			setWrapX(c, px+5, y, 1)
			setWrapX(c, px+6, y, 2)
			setWrapX(c, px+7, y, 2)
			setWrapX(c, px+8, y, 3)
			setWrapX(c, px+9, y, 3)
			setWrapX(c, px+10, y, 3)
			setWrapX(c, px+11, y, 4)
			setWrapX(c, px+12, y, 4)
			setWrapX(c, px+13, y, 4)
			setWrapX(c, px+14, y, 1)
			if (y+rep*3)%5 == 0 {
				setWrapX(c, px+7, y, 3)
				setWrapX(c, px+10, y, 4)
			}
			if y >= 40 && (y&1) == 0 {
				setWrapX(c, px+6, y, 3)
				setWrapX(c, px+8, y, 4)
			}
		}
		// Crimson lacquer collar bands + brass bolts on piling
		for _, by := range []int{15, 34} {
			for dx := 5; dx <= 14; dx++ {
				setWrapX(c, px+dx, by-1, 1)
				setWrapX(c, px+dx, by, 13)
				setWrapX(c, px+dx, by+1, 4)
				setWrapX(c, px+dx, by+2, 1)
			}
			setWrapX(c, px+7, by, 8)
			setWrapX(c, px+11, by, 8)
		}

		// Glowing recessed port-lantern alcove in the stone wall (centered at px+46, y=22..36).
		ax := px + 46
		for dy := -9; dy <= 10; dy++ {
			for dx := -10; dx <= 10; dx++ {
				d2 := dx*dx + dy*dy
				if d2 <= 95 && d2 >= 26 {
					yy := 28 + dy
					xx := wrapMod(ax+dx, 128)
					if yy >= 10 && yy < 46 {
						cur := c.Get(xx, yy)
						if cur == 6 || cur == 15 {
							if d2 < 52 && ((xx+yy)&1) == 0 {
								c.Set(xx, yy, 9)
							} else if d2 < 80 && bayer4[yy&3][xx&3] < 4 {
								c.Set(xx, yy, 9)
							}
						}
					}
				}
			}
		}
		for dy := -7; dy <= 7; dy++ {
			for dx := -6; dx <= 6; dx++ {
				yy := 28 + dy
				inArch := (dy >= -2 && dx >= -5 && dx <= 5) || (dy < -2 && dx*dx+(dy+2)*(dy+2) <= 25)
				inBorder := (dy >= -2 && dx >= -6 && dx <= 6) || (dy < -2 && dx*dx+(dy+2)*(dy+2) <= 36)
				if inArch {
					setWrapX(c, ax+dx, yy, 1)
				} else if inBorder {
					if dy <= 0 {
						setWrapX(c, ax+dx, yy, 15)
					} else {
						setWrapX(c, ax+dx, yy, 6)
					}
				}
			}
		}
		setWrapX(c, ax, 22, 4)
		fillRectWrapX(c, ax-2, 23, 5, 1, 13)
		fillRectWrapX(c, ax-3, 24, 7, 7, 9)
		fillRectWrapX(c, ax-2, 24, 5, 7, 8)
		fillRectWrapX(c, ax-1, 25, 3, 5, 14)
		setWrapX(c, ax-3, 26, 9)
		setWrapX(c, ax+3, 26, 9)
		setWrapX(c, ax-3, 29, 9)
		setWrapX(c, ax+3, 29, 9)
		fillRectWrapX(c, ax-2, 31, 5, 1, 13)
		setWrapX(c, ax, 32, 13)
		fillRectWrapX(c, ax-6, 35, 13, 2, 15)
		// Warm golden-amber bounce light on the stone sill directly beneath the port lantern.
		fillRectWrapX(c, ax-4, 35, 9, 1, 8)
		setWrapX(c, ax-5, 35, 9)
		setWrapX(c, ax+5, 35, 9)
		fillRectWrapX(c, ax-6, 37, 13, 1, 1)

		// Draped hanging harbor rope anchored to brass mooring rings at both ends!
		for dx := 14; dx <= 36; dx++ {
			t := float64(dx-14) / 22.0
			ry := 13 + int(math.Round(6.5*math.Sin(t*math.Pi)))
			setWrapX(c, px+dx, ry-1, 1)
			if (dx & 1) == 0 {
				setWrapX(c, px+dx, ry, 2)
			} else {
				setWrapX(c, px+dx, ry, 3)
			}
			setWrapX(c, px+dx, ry+1, 4)
			setWrapX(c, px+dx, ry+2, 1)
		}
		// Brass mooring rings / iron cleats anchoring the rope ends
		for _, rx := range []int{px + 14, px + 36} {
			fillRectWrapX(c, rx-1, 12, 3, 3, 1)
			setWrapX(c, rx, 13, 8)
			setWrapX(c, rx, 12, 14)
		}
	}

	// =========================================================================
	// ROW 0 (y=0..7) + overhang shadow (y=8..9): Weathered dock timber planks
	// with brass bolt accents and carved sea-jade stone curbing blocks!
	// =========================================================================
	for x := 0; x < 128; x++ {
		c.Set(x, 8, 1)
		if (x % 4) != 0 {
			c.Set(x, 9, 7)
		}
	}

	for x := 0; x < 128; x++ {
		local64 := x % 64
		if local64 >= 24 && local64 < 40 {
			dx := local64 - 24
			if dx == 0 || dx == 15 {
				c.Set(x, 0, 1)
			} else {
				c.Set(x, 0, 7)
			}
			c.Set(x, 1, 5)
			c.Set(x, 2, 5)
			c.Set(x, 3, 6)
			c.Set(x, 4, 6)
			c.Set(x, 5, 7)
			c.Set(x, 6, 7)
			c.Set(x, 7, 1)
			if dx == 0 || dx == 15 {
				for yy := 1; yy <= 6; yy++ {
					c.Set(x, yy, 1)
				}
			} else if dx == 1 {
				c.Set(x, 1, 15)
				c.Set(x, 2, 5)
			} else if dx == 7 || dx == 8 {
				c.Set(x, 2, 6)
				c.Set(x, 3, 7)
				c.Set(x, 4, 5)
			}
			if dx == 4 || dx == 11 {
				c.Set(x, 3, 8)
				c.Set(x, 4, 9)
			}
		} else {
			px := x % 8
			if px == 0 {
				c.Set(x, 0, 1)
			} else {
				c.Set(x, 0, 4)
			}
			c.Set(x, 1, 2)
			c.Set(x, 2, 2)
			c.Set(x, 3, 3)
			c.Set(x, 4, 3)
			c.Set(x, 5, 4)
			c.Set(x, 6, 4)
			c.Set(x, 7, 1)
			if px == 0 {
				c.Set(x, 1, 3)
				c.Set(x, 2, 4)
				c.Set(x, 3, 4)
				c.Set(x, 4, 1)
				c.Set(x, 5, 1)
				c.Set(x, 6, 1)
			} else if px == 1 {
				c.Set(x, 1, 15)
			}
			if (x % 11) == 3 {
				c.Set(x, 2, 3)
				c.Set(x, 4, 4)
			}
			if px == 4 && ((x/8)%2 == 0) {
				c.Set(x, 2, 14)
				c.Set(x, 3, 8)
				c.Set(x, 4, 9)
			}
		}
	}

	return c
}

// buildBridge2x2 crafts the 16x16 suspended crimson-trimmed wooden harbor gangplank.
func buildBridge2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)
	// Top crimson handrail (y=1..4, seamless across x=0..15) with deep crimson sel-out.
	c.FillRect(0, 1, 16, 1, 4)
	c.FillRect(0, 2, 16, 1, 13)
	c.FillRect(0, 3, 16, 1, 13)
	c.FillRect(0, 4, 16, 1, 4)

	// Two vertical crimson rail balusters (x=2..4 and x=10..12) with brass studs
	// and crisp 1px dark sel-out caps at y=0 above each finial.
	for _, bx := range []int{2, 10} {
		c.Set(bx+1, 0, 4)
		c.FillRect(bx, 1, 3, 6, 4)
		c.FillRect(bx+1, 2, 1, 6, 13)
		c.Set(bx+1, 1, 8)
		c.Set(bx+2, 5, 1)
		c.Set(bx+2, 6, 1)
	}

	// Wooden gangplank deck (y=7..13, seamless horizontally) with warm umber sel-out on top edge.
	c.FillRect(0, 7, 16, 1, 4)
	c.FillRect(0, 8, 16, 2, 2)
	c.FillRect(0, 10, 16, 1, 3)
	c.FillRect(0, 11, 16, 1, 13)
	c.FillRect(0, 12, 16, 1, 4)
	c.FillRect(0, 13, 16, 1, 1)

	for _, jx := range []int{0, 8} {
		c.Set(jx, 8, 3)
		c.Set(jx, 9, 4)
		c.Set(jx, 10, 1)
		c.Set(jx+4, 9, 8)
	}

	// Graceful arched underside wooden support rib (tiles seamlessly across 16px!)
	for x := 0; x < 16; x++ {
		dx := math.Abs(float64(x) - 7.5)
		if dx >= 4.5 {
			c.Set(x, 14, 4)
			c.Set(x, 15, 1)
		} else if dx >= 3.0 {
			c.Set(x, 14, 1)
		}
	}
	bakeart.PruneExtBlackDoubles(c, 1, nil)
	return c
}

// buildLedge3x2 crafts the 24x16 curved sea-jade pagoda eave platform.
// Middle column (x=8..15) tiles 100% seamlessly horizontally!
func buildLedge3x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(24, 16)

	for x := 3; x <= 20; x++ {
		c.Set(x, 1, 7)
		phase := x % 4
		if phase == 0 {
			c.Set(x, 2, 6)
			c.Set(x, 3, 7)
			c.Set(x, 4, 7)
			c.Set(x, 5, 7)
			c.Set(x, 6, 1)
		} else if phase == 1 {
			c.Set(x, 2, 5)
			c.Set(x, 3, 5)
			c.Set(x, 4, 5)
			c.Set(x, 5, 6)
			c.Set(x, 6, 7)
		} else if phase == 2 {
			c.Set(x, 2, 5)
			c.Set(x, 3, 5)
			c.Set(x, 4, 6)
			c.Set(x, 5, 6)
			c.Set(x, 6, 7)
		} else {
			c.Set(x, 2, 5)
			c.Set(x, 3, 6)
			c.Set(x, 4, 6)
			c.Set(x, 5, 7)
			c.Set(x, 6, 7)
		}
		c.Set(x, 7, 1)
	}

	// Upturned left pagoda eave (hue-shifted 1px sel-out on lit top/side, ink on underside)
	c.Set(1, 0, 4)
	c.Set(2, 0, 4)
	c.Set(0, 1, 4)
	c.Set(1, 1, 8)
	c.Set(2, 1, 14)
	c.Set(0, 2, 4)
	c.Set(1, 2, 8)
	c.Set(2, 2, 5)
	c.Set(0, 3, 7)
	c.Set(1, 3, 5)
	c.Set(2, 3, 6)
	c.Set(1, 4, 7)
	c.Set(2, 4, 6)
	c.Set(2, 5, 1)
	c.Set(3, 5, 7)
	c.Set(2, 6, 1)

	// Upturned right pagoda eave (hue-shifted 1px sel-out on lit top/side, ink on underside)
	c.Set(22, 0, 4)
	c.Set(21, 0, 4)
	c.Set(23, 1, 4)
	c.Set(22, 1, 8)
	c.Set(21, 1, 14)
	c.Set(23, 2, 4)
	c.Set(22, 2, 8)
	c.Set(21, 2, 5)
	c.Set(23, 3, 7)
	c.Set(22, 3, 5)
	c.Set(21, 3, 6)
	c.Set(22, 4, 7)
	c.Set(21, 4, 6)
	c.Set(21, 5, 1)
	c.Set(20, 5, 7)
	c.Set(21, 6, 1)

	// Underside crimson lacquered frieze & golden trim (repeatable across x=8..15)
	for x := 4; x <= 19; x++ {
		c.Set(x, 8, 13)
		c.Set(x, 9, 13)
		c.Set(x, 10, 4)
		c.Set(x, 11, 1)
		if (x % 4) == 1 {
			c.Set(x, 9, 8)
		}
		if (x%4) == 1 || (x%4) == 2 {
			c.Set(x, 12, 3)
			c.Set(x, 13, 4)
			c.Set(x, 14, 1)
		} else {
			c.Set(x, 12, 4)
			c.Set(x, 13, 4)
		}
	}
	c.Set(3, 8, 4)
	c.Set(3, 9, 4)
	c.Set(3, 10, 1)
	c.Set(20, 8, 4)
	c.Set(20, 9, 4)
	c.Set(20, 10, 1)

	bakeart.PruneExtBlackDoubles(c, 1, nil)
	return c
}

// buildDecorA2x1 crafts the 16x8 dockside timber mooring bollard with coiled rope & warm mini-lantern.
func buildDecorA2x1() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 8)
	c.FillRect(2, 1, 6, 7, 3)
	c.FillRect(3, 1, 2, 6, 2)
	c.FillRect(6, 1, 2, 6, 4)
	c.FillRect(3, 1, 4, 1, 8)
	c.Set(4, 1, 14)
	c.FillRect(1, 5, 8, 2, 2)
	c.FillRect(2, 6, 6, 1, 3)
	c.Set(4, 5, 4)
	c.Set(6, 6, 4)

	c.FillRect(11, 2, 3, 1, 13)
	c.FillRect(10, 3, 5, 3, 9)
	c.FillRect(11, 3, 3, 3, 8)
	c.Set(12, 4, 14)
	c.FillRect(11, 6, 3, 1, 13)

	bakeart.AutoSelOut(c, selOutMapBiome3Pal3, 1)
	bakeart.PruneExtBlackDoubles(c, 1, nil)
	return c
}

// buildDecorB2x2 crafts the 16x16 tall crimson lacquered harbor lantern post
// with a glowing golden paper lantern.
func buildDecorB2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)
	c.FillRect(2, 13, 7, 2, 6)
	c.FillRect(3, 13, 5, 1, 15)
	c.FillRect(2, 14, 7, 1, 7)

	c.FillRect(4, 2, 3, 11, 13)
	c.FillRect(6, 2, 1, 11, 4)
	c.FillRect(3, 2, 10, 2, 13)
	c.FillRect(3, 1, 9, 1, 5)
	c.Set(12, 1, 8)

	c.Set(10, 4, 4)

	c.FillRect(9, 5, 4, 1, 13)
	c.FillRect(8, 6, 6, 5, 9)
	c.FillRect(9, 6, 4, 5, 8)
	c.FillRect(10, 7, 2, 3, 14)
	c.Set(8, 8, 4)
	c.Set(13, 8, 4)
	c.FillRect(9, 11, 4, 1, 13)
	c.FillRect(10, 12, 2, 2, 13)

	bakeart.AutoSelOut(c, selOutMapBiome3Pal3, 1)
	bakeart.PruneExtBlackDoubles(c, 1, nil)
	return c
}

// buildDecorC2x1 crafts the 16x8 repeatable crimson lacquered dock railing.
func buildDecorC2x1() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 8)
	c.FillRect(0, 1, 16, 1, 4)
	c.FillRect(0, 2, 16, 1, 13)
	c.FillRect(0, 3, 16, 1, 4)
	c.FillRect(0, 4, 16, 1, 1)
	c.FillRect(0, 5, 16, 1, 3)
	c.FillRect(0, 6, 16, 1, 4)
	c.FillRect(0, 7, 16, 1, 1)

	for _, px := range []int{2, 10} {
		c.FillRect(px, 0, 3, 4, 4)
		c.FillRect(px, 4, 3, 4, 4)
		c.Set(px+2, 5, 1)
		c.Set(px+2, 6, 1)
		c.Set(px+1, 0, 8)
		c.FillRect(px+1, 1, 1, 7, 13)
		c.Set(px+1, 7, 4)
	}
	bakeart.PruneExtBlackDoubles(c, 1, nil)
	return c
}

// buildShrine4x4 crafts the 32x32 ornate Lantern Harbor Torii / Pagoda Bell-Shrine
// with curved sea-jade roof, crimson pillars, sanctuary bell, and two glowing paper lanterns.
func buildShrine4x4() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 32)

	// Ridge peak & golden crest ornament
	c.FillRect(14, 1, 4, 2, 8)
	c.FillRect(15, 1, 2, 1, 14)

	roofRows := []struct {
		y, x0, x1 int
	}{
		{3, 9, 22},
		{4, 7, 24},
		{5, 5, 26},
		{6, 3, 28},
		{7, 2, 29},
		{8, 1, 30},
		{9, 1, 30},
	}
	for _, rr := range roofRows {
		for x := rr.x0; x <= rr.x1; x++ {
			col := uint8(6)
			if rr.y <= 5 {
				col = 5
			} else if rr.y >= 8 {
				col = 7
			}
			if (x%3) == 1 && rr.y < 9 {
				col = 5
			} else if (x%3) == 0 && rr.y >= 6 {
				col = 7
			}
			c.Set(x, rr.y, col)
		}
	}
	c.Set(1, 6, 8)
	c.Set(2, 6, 14)
	c.Set(30, 6, 8)
	c.Set(29, 6, 14)
	c.FillRect(8, 3, 16, 1, 8)

	// Upper Crimson Torii Crossbeam & Sanctuary Nameplate
	c.FillRect(4, 10, 24, 3, 13)
	c.FillRect(4, 12, 24, 1, 4)
	c.FillRect(13, 10, 6, 3, 8)
	c.FillRect(14, 11, 4, 1, 14)

	// Two Sturdy Lacquered Crimson Pillars + stone plinths
	for _, px := range []int{6, 22} {
		c.FillRect(px, 13, 4, 16, 13)
		c.FillRect(px+3, 13, 1, 16, 4)
		c.FillRect(px, 14, 4, 1, 8)
		c.FillRect(px, 26, 4, 1, 8)
		c.FillRect(px-1, 28, 6, 3, 6)
		c.FillRect(px-1, 28, 6, 1, 15)
		c.FillRect(px-1, 30, 6, 1, 7)
	}

	c.FillRect(10, 14, 12, 2, 3)
	c.FillRect(10, 15, 12, 1, 4)

	// Hanging Golden Sanctuary Bell
	c.FillRect(15, 15, 2, 2, 8)
	c.FillRect(14, 17, 4, 4, 8)
	c.FillRect(13, 20, 6, 2, 9)
	c.FillRect(15, 18, 2, 2, 14)
	c.FillRect(15, 22, 2, 1, 14)

	// Two Glowing Golden Sanctuary Paper Lanterns
	drawShrineLantern := func(lx int) {
		c.Set(lx+2, 10, 4)
		c.FillRect(lx+1, 11, 3, 1, 13)
		c.FillRect(lx, 12, 5, 6, 9)
		c.FillRect(lx+1, 12, 3, 6, 8)
		c.FillRect(lx+2, 13, 1, 4, 14)
		c.FillRect(lx+1, 18, 3, 1, 13)
		c.FillRect(lx+2, 19, 1, 2, 13)
	}
	drawShrineLantern(1)
	drawShrineLantern(26)

	// Stepped stone threshold
	c.FillRect(4, 30, 24, 1, 7)
	c.FillRect(10, 29, 12, 1, 15)

	bakeart.AutoSelOut(c, selOutMapBiome3Pal3, 1)
	bakeart.PruneExtBlackDoubles(c, 1, nil)
	return c
}

// buildCatTunnel4x3 crafts the 32x24 Cat-Tunnel low timber boat-dock underpass
// hung with warm mini-lanterns and a clear carved paw-print keystone above the arch.
func buildCatTunnel4x3() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 24)

	// Row 0 top timber overhang planks (warm umber sel-out on top edge matching dock planks)
	c.FillRect(0, 0, 32, 1, 4)
	c.FillRect(0, 1, 32, 2, 2)
	c.FillRect(0, 3, 32, 2, 3)
	c.FillRect(0, 5, 32, 1, 4)
	c.FillRect(0, 6, 32, 1, 1)
	for x := 0; x < 32; x += 8 {
		c.Set(x, 0, 1)
		c.Set(x, 1, 3)
		c.Set(x, 2, 4)
		c.Set(x, 3, 4)
		c.Set(x, 4, 1)
		c.Set(x+4, 2, 8)
	}

	// Stone & timber lintel fascia (y=7..15)
	c.FillRect(0, 7, 32, 8, 6)
	c.FillRect(0, 7, 32, 1, 7)
	c.FillRect(0, 8, 32, 1, 15)
	c.FillRect(0, 14, 32, 1, 7)
	c.FillRect(0, 15, 32, 1, 1)
	for _, sx := range []int{0, 7, 24, 31} {
		c.FillRect(sx, 7, 1, 8, 1)
	}

	// Chamfered timber arch shoulders (y=15..23)
	drawArchShoulder := func(left bool) {
		for y := 15; y < 24; y++ {
			depth := 7 - (y-15)/2
			if depth < 3 {
				depth = 3
			}
			for d := 0; d < depth; d++ {
				x := d
				if !left {
					x = 31 - d
				}
				var col uint8 = 3
				if d == 0 {
					col = 1
				} else if d == depth-1 {
					col = 4
				} else if d == 1 {
					col = 2
				} else if d == depth-2 {
					col = 4
				}
				c.Set(x, y, col)
			}
		}
	}
	drawArchShoulder(true)
	drawArchShoulder(false)

	c.FillRect(1, 14, 9, 1, 13)
	c.FillRect(22, 14, 9, 1, 13)

	// --- Crisp Carved Paw-Print Keystone Centered Above Arch (x=10..21, y=3..16) ---
	c.FillRect(10, 3, 12, 13, 1) // outer carved frame
	c.FillRect(11, 4, 10, 11, 7) // deep harbor stone recess
	c.FillRect(11, 4, 10, 1, 15) // bevel top edge
	c.FillRect(12, 16, 8, 1, 1)  // tapered keystone bottom lip
	c.FillRect(12, 15, 8, 1, 6)

	// Recessed dark shadow border around the paw motif so golden paw pops at a glance!
	c.FillRect(12, 5, 8, 9, 1)
	// 3 crisp rounded toe beans (left, center-high, right):
	c.FillRect(12, 7, 2, 2, 8)
	c.Set(12, 7, 14)
	c.FillRect(15, 6, 2, 2, 8)
	c.Set(15, 6, 14)
	c.FillRect(18, 7, 2, 2, 8)
	c.Set(18, 7, 14)
	// Plump sculpted cat main paw pad (x=13..18, y=10..13) with bright top highlight & amber underside
	c.FillRect(14, 10, 4, 1, 14)
	c.FillRect(13, 11, 6, 2, 8)
	c.FillRect(14, 11, 4, 1, 14)
	c.FillRect(14, 13, 4, 1, 9)

	// Two warm hanging mini-lanterns flanking the archway (warm bronze sel-out frame, ink underside)
	drawMiniLantern := func(lx int) {
		c.Set(lx+1, 15, 4)
		c.FillRect(lx, 16, 3, 1, 13)
		c.FillRect(lx-1, 17, 5, 4, 4)
		c.FillRect(lx, 17, 3, 4, 8)
		c.Set(lx+1, 18, 14)
		c.Set(lx+1, 19, 14)
		c.Set(lx, 20, 9)
		c.Set(lx+2, 20, 9)
		c.FillRect(lx, 21, 3, 1, 13)
		c.Set(lx+1, 22, 1)
	}
	drawMiniLantern(6)
	drawMiniLantern(23)

	bakeart.PruneExtBlackDoubles(c, 1, nil)
	return c
}

// buildPillar4x4 crafts the 32x32 solid harbor stone pier & lacquered timber sea-wall pillar.
func buildPillar4x4() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 32)
	c.FillRect(0, 0, 32, 32, 6)

	// Row 0: Carved sea-jade cap cornice & crimson lacquer fascia (sea-jade sel-out on lit top edge)
	c.FillRect(1, 0, 30, 1, 7)
	c.Set(0, 0, 1)
	c.Set(31, 0, 1)
	c.FillRect(1, 1, 30, 2, 5)
	c.FillRect(1, 3, 30, 1, 6)
	c.FillRect(1, 4, 30, 1, 7)
	c.FillRect(0, 5, 32, 1, 1)
	c.FillRect(1, 6, 30, 2, 13)
	c.FillRect(1, 7, 30, 1, 4)
	for _, gx := range []int{4, 12, 20, 27} {
		c.Set(gx, 6, 8)
	}

	// Rows 1..2: Heavy rusticated harbor stone blocks + side timber stays
	c.FillRect(0, 8, 32, 1, 1)
	for by := 9; by < 24; by += 5 {
		bh := 5
		if by+bh > 24 {
			bh = 24 - by
		}
		for bx := 4; bx < 28; bx += 8 {
			ox := bx
			if ((by - 9) / 5 % 2) == 1 {
				ox += 4
				if ox >= 28 {
					continue
				}
			}
			bw := 8
			if ox+bw > 28 {
				bw = 28 - ox
			}
			for dy := 0; dy < bh; dy++ {
				for dx := 0; dx < bw; dx++ {
					col := uint8(6)
					if dy == bh-1 || dx == bw-1 {
						col = 1
					} else if dy == 0 || dx == 0 {
						col = 15
					} else if dy == bh-2 || dx == bw-2 {
						col = 7
					}
					c.Set(ox+dx, by+dy, col)
				}
			}
		}
	}
	// Horizontal crimson iron tie-band at y=16..17
	c.FillRect(1, 15, 30, 1, 1)
	c.FillRect(1, 16, 30, 2, 13)
	c.FillRect(1, 17, 30, 1, 4)
	c.FillRect(1, 18, 30, 1, 1)
	for _, gx := range []int{3, 11, 20, 28} {
		c.Set(gx, 16, 8)
	}

	// Vertical lacquered timber edge-stays
	for y := 1; y < 25; y++ {
		c.Set(0, y, 1)
		c.Set(1, y, 2)
		c.Set(2, y, 3)
		c.Set(3, y, 4)
		c.Set(4, y, 1)

		c.Set(27, y, 1)
		c.Set(28, y, 2)
		c.Set(29, y, 3)
		c.Set(30, y, 4)
		c.Set(31, y, 1)
	}
	for y := 1; y <= 4; y++ {
		c.Set(1, y, 5)
		c.Set(2, y, 5)
		c.Set(3, y, 6)
		c.Set(28, y, 5)
		c.Set(29, y, 6)
		c.Set(30, y, 7)
	}

	// Row 3: Heavy stepped stone sea-wall plinth
	c.FillRect(0, 24, 32, 1, 1)
	c.FillRect(1, 25, 30, 2, 15)
	c.FillRect(1, 27, 30, 2, 6)
	c.FillRect(1, 29, 30, 2, 7)
	c.FillRect(0, 31, 32, 1, 1)
	for _, jx := range []int{0, 8, 16, 24, 31} {
		c.FillRect(jx, 24, 1, 8, 1)
	}
	c.Set(5, 29, 5)
	c.Set(6, 30, 5)
	c.Set(19, 29, 5)
	c.Set(26, 30, 5)

	return c
}

// buildHazard2x2 crafts the 16x16 high-contrast harbor anchor/harpoon spikes
// in lacquered crimson, gleaming brass/gold, and sea-jade bevels, wrapped in a
// continuous 1px {0,0,1} dark ink outline (seamless horizontally across 16px).
func buildHazard2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)
	// Palette 3 key:
	//   '.' = 0 transparent
	//   '1' = 1 {0,0,1} crisp ink outline
	//   '4' = 4 {2,1,1} deep crimson shadow
	//   '5' = 5 {2,6,5} bright sea-jade metallic glint
	//   '6' = 6 {1,4,4} mid sea-jade iron
	//   '7' = 7 {0,2,3} dark iron bevel shadow
	//   '8' = 8 {7,6,2} gleaming brass/gold
	//   '9' = 9 {7,4,1} warm bronze shade
	//   'D' = 13 {7,2,2} vivid lacquered crimson
	//   'E' = 14 {7,7,4} warm cream specular blade edge
	//   'F' = 15 {4,3,5} lavender-steel highlight
	rows := [16]string{
		"...7............",
		"..7E7......7....",
		"..757.....7E7...",
		".7E567....757...",
		".75F67...7E567..",
		".75FD67..75F67..",
		"7E5DD61..75FD67.",
		"75FD8D617E5DD61.",
		"756DED4175FD8D61",
		"766D8D41756DED41",
		"7658D441765D8D41",
		"4444444444444444",
		"DD8EDD41DD8EDD41",
		"55FF667155FF6671",
		"6667774166677741",
		"1111111111111111",
	}
	for y, row := range rows {
		for x := 0; x < 16; x++ {
			var col uint8
			switch row[x] {
			case '.':
				col = 0
			case '1':
				col = 1
			case '4':
				col = 4
			case '5':
				col = 5
			case '6':
				col = 6
			case '7':
				col = 7
			case '8':
				col = 8
			case '9':
				col = 9
			case 'D':
				col = 13
			case 'E':
				col = 14
			case 'F':
				col = 15
			}
			c.Set(x, y, col)
		}
	}
	return c
}

func main() {
	if err := bakeart.VerifyPal3HUDLock(bakeart.Biome3Pal3); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: %v\n", err)
		os.Exit(1)
	}

	// 1. Build & deduplicate Plane B Panorama (256x160 -> <= 308 unique tiles).
	pano := buildPanorama()
	bgMap, bgTiles, uniqueCount, err := bakeart.DeduplicatePanorama(pano, 308)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: panorama deduplication: %v\n", err)
		os.Exit(1)
	}

	// Verify row 19 uses uniform repeatable horizon fill matching bgMap[19][0].
	horizonTile := bgMap[19][0]
	for tx := 1; tx < 32; tx++ {
		if bgMap[19][tx] != horizonTile {
			fmt.Fprintf(os.Stderr, "FAIL: row 19 col %d tile %d != horizon tile %d\n", tx, bgMap[19][tx], horizonTile)
			os.Exit(1)
		}
	}

	// 2. Build 4x3 Animated Teal Sea-of-Clouds (4 frames x 12 tiles = 1536 bytes).
	waterAnim := buildWaterAnim()
	if len(waterAnim) != 1536 {
		fmt.Fprintf(os.Stderr, "FAIL: biome3WaterAnim length = %d, want 1536\n", len(waterAnim))
		os.Exit(1)
	}

	// 3. Build Plane A Foreground Tileset (130 tiles = 4160 bytes).
	ground := buildGround16x6()
	bridge := buildBridge2x2()
	ledge := buildLedge3x2()
	decorA := buildDecorA2x1()
	decorB := buildDecorB2x2()
	decorC := buildDecorC2x1()
	shrine := buildShrine4x4()

	var fgTiles []byte
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(ground)...) // 96 tiles (0..95)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(bridge)...) //  4 tiles (96..99)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(ledge)...)  //  6 tiles (100..105)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(decorA)...) //  2 tiles (106..107)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(decorB)...) //  4 tiles (108..111)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(decorC)...) //  2 tiles (112..113)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(shrine)...) // 16 tiles (114..129)
	if len(fgTiles) != 4160 {
		fmt.Fprintf(os.Stderr, "FAIL: biome3FgTiles length = %d, want 4160\n", len(fgTiles))
		os.Exit(1)
	}

	// 4. Build Stage 3 Extra FG Tiles (32 tiles = 1024 bytes, VRAM 801..832).
	tunnel := buildCatTunnel4x3()
	pillar := buildPillar4x4()
	hazard := buildHazard2x2()

	var extraTiles []byte
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(tunnel)...) // 12 tiles (0..11)
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(pillar)...) // 16 tiles (12..27)
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(hazard)...) //  4 tiles (28..31)
	if len(extraTiles) != 1024 {
		fmt.Fprintf(os.Stderr, "FAIL: biome3ExtraTiles length = %d, want 1024\n", len(extraTiles))
		os.Exit(1)
	}

	// Automated hygiene & Sel-Out V2 audit on solid terrain, props, and landmarks.
	checkNonZeroTiles := func(label string, bank []byte) {
		n := len(bank) / 32
		for i := 0; i < n; i++ {
			nonZero := false
			for _, b := range bank[i*32 : (i+1)*32] {
				if b != 0 {
					nonZero = true
					break
				}
			}
			if !nonZero {
				fmt.Fprintf(os.Stderr, "FAIL: %s tile %d is completely blank\n", label, i)
				os.Exit(1)
			}
		}
	}
	checkNonZeroTiles("biome3FgTiles", fgTiles)
	checkNonZeroTiles("biome3ExtraTiles", extraTiles)

	// Solid collision regions must have zero transparent pixels.
	checkSolidRegion := func(label string, c *bakeart.Canvas, x0, y0, w, h int) {
		for y := y0; y < y0+h; y++ {
			for x := x0; x < x0+w; x++ {
				if c.Get(x, y) == 0 {
					fmt.Fprintf(os.Stderr, "FAIL: solid region %s has transparent hole at (%d,%d)\n", label, x, y)
					os.Exit(1)
				}
			}
		}
	}
	checkSolidRegion("ground", ground, 0, 0, ground.W, ground.H)
	checkSolidRegion("pillar", pillar, 0, 0, pillar.W, pillar.H)
	checkSolidRegion("tunnel-lintel", tunnel, 0, 0, tunnel.W, 16)

	auditPieces := []struct {
		name           string
		c              *bakeart.Canvas
		seamMask       uint8
		allowOpenHoles bool // true only for intentional architectural openings (bridge rail window, Torii gate)
	}{
		{"bridge", bridge, bakeart.SeamLeft | bakeart.SeamRight, true},
		{"ledge", ledge, 0, false},
		{"decorA", decorA, bakeart.SeamBottom, false},
		{"decorB", decorB, bakeart.SeamBottom, false},
		{"decorC", decorC, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom, false},
		{"shrine", shrine, bakeart.SeamBottom, true},
		{"tunnel", tunnel, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom, false},
		{"pillar", pillar, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom, false},
		{"hazard", hazard, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom, false},
	}
	auditFailed := false
	for _, ap := range auditPieces {
		v2 := bakeart.AuditSpriteV2(ap.c, bakeart.SelOutOpts{
			InkIdx:         1,
			MaxBlackExtPct: 35,
			AllowSeamMask:  ap.seamMask,
		})
		fmt.Printf("  audit %-8s: nonZero=%4d extBlack=%2d%% doubles=%d holes=%d strays=%d bounds=[%d..%d, %d..%d]\n",
			ap.name, v2.Hygiene.NonZeroPixels, v2.SelOut.BlackExteriorPct, v2.SelOut.ExtBlackDoubleCount,
			v2.Hygiene.InteriorHoleCount, v2.Hygiene.StrayPixelCount,
			v2.Hygiene.MinX, v2.Hygiene.MaxX, v2.Hygiene.MinY, v2.Hygiene.MaxY)
		if v2.Hygiene.StrayPixelCount > 0 || !v2.SelOut.Pass || (!ap.allowOpenHoles && v2.Hygiene.InteriorHoleCount > 0) {
			fmt.Fprintf(os.Stderr, "FAIL: audit %s failed: %v\n", ap.name, v2.Reasons)
			auditFailed = true
		}
	}
	if auditFailed {
		os.Exit(1)
	}

	// 5. Emit examples/chibitenshi/art_biome3.go
	var sb strings.Builder
	sb.WriteString(bakeart.ApacheHeader)
	sb.WriteString("\n// Code generated by examples/chibitenshi/tools/bake_biome3; DO NOT EDIT.\n")
	sb.WriteString("\npackage main\n\n")
	sb.WriteString("// Stage 3: Lantern Cloud Harbor (twilight dusk panorama, animated teal\n")
	sb.WriteString("// sea-of-clouds, weathered dock piers, pagoda eaves, and harbor lanterns).\n\n")
	sb.WriteString(bakeart.FormatGoPalette("biome3Pal0", bakeart.Biome3Pal0))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoPalette("biome3Pal3", bakeart.Biome3Pal3))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoBgMap("biome3BgMap", bgMap))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome3BgTiles", bgTiles))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome3WaterAnim", waterAnim))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome3FgTiles", fgTiles))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome3ExtraTiles", extraTiles))

	artOutPath := filepath.Join("examples", "chibitenshi", "art_biome3.go")
	if err := os.WriteFile(artOutPath, []byte(sb.String()), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: write %s: %v\n", artOutPath, err)
		os.Exit(1)
	}

	// 6. Render QA contact sheet to build/qa/biome3_qa.png
	qaImg := bakeart.RenderBiomeQASheet(
		"STAGE 3: LANTERN CLOUD HARBOR (BIOME 3 QA)",
		bakeart.Biome3Pal0,
		bakeart.Biome3Pal3,
		bgMap,
		bgTiles,
		waterAnim,
		fgTiles,
		extraTiles,
	)
	qaPath := filepath.Join("build", "qa", "biome3_qa.png")
	if err := bakeart.SavePNG(qaPath, qaImg); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: write QA sheet: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("OK: Stage 3 Lantern Cloud Harbor baked!\n")
	fmt.Printf("  biome3BgTiles   : %d unique tiles (%d bytes, budget <= 308)\n", uniqueCount, len(bgTiles))
	fmt.Printf("  biome3WaterAnim : %d tiles (%d bytes)\n", len(waterAnim)/32, len(waterAnim))
	fmt.Printf("  biome3FgTiles   : %d tiles (%d bytes)\n", len(fgTiles)/32, len(fgTiles))
	fmt.Printf("  biome3ExtraTiles: %d tiles (%d bytes)\n", len(extraTiles)/32, len(extraTiles))
	fmt.Printf("  output Go       : %s\n", artOutPath)
	fmt.Printf("  output QA PNG   : %s\n", qaPath)
}
