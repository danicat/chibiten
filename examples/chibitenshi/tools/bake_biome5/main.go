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

// Command bake_biome5 procedurally paints and bakes Stage 5 (STARLIT CLOCKTOWER)
// Mega Drive 4bpp tilesets, seamless 6-strip Plane B parallax panorama, 4-frame
// animated cosmic nebula sea, Plane A marble/brass foreground & extra tiles,
// generates examples/chibitenshi/art_biome5.go, and renders docs/chibitenshi/qa/biome5_qa.png.
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

// Ordered 4x4 Bayer matrix (values 0..15) for authentic 1992 Mega Drive dithering.
var bayer4 = [4][4]int{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

// selOutMapBiome5Pal3 maps Biome5Pal3 surface indices to their hue-shifted 1992 Mega Drive
// lit-edge selective outline shades (4=dark marble, 7=aged bronze, 9=deep velvet, 12=deep sapphire).
var selOutMapBiome5Pal3 = [16]uint8{
	0:  0,
	1:  1,
	2:  4,  // bright marble -> dark marble
	3:  4,  // mid marble -> dark marble
	4:  9,  // dark marble -> deep velvet
	5:  7,  // gilded brass -> aged bronze
	6:  7,  // polished brass -> aged bronze
	7:  9,  // aged bronze -> deep velvet
	8:  9,  // royal velvet -> deep velvet
	9:  9,  // deep velvet -> deep velvet
	10: 4,  // pure white marble highlight -> dark marble
	11: 12, // light sapphire -> deep sapphire
	12: 9,  // deep sapphire -> deep velvet
	13: 9,  // royal crimson -> deep velvet
	14: 7,  // starlight brass glint -> aged bronze
	15: 12, // celestial sapphire -> deep sapphire
}

func pruneSelOut(c *bakeart.Canvas) {
	bakeart.PruneExtBlackDoubles(c, 1, func(x, y int) uint8 {
		dirs := [4][2]int{{0, -1}, {-1, 0}, {1, 0}, {0, 1}}
		for _, d := range dirs {
			v := c.Get(x+d[0], y+d[1])
			if v != 0 && v != 1 {
				if s := selOutMapBiome5Pal3[v&0x0F]; s != 0 && s != 1 {
					return s
				}
			}
		}
		return 9
	})
}

func wrapX(x, w int) int {
	r := x % w
	if r < 0 {
		r += w
	}
	return r
}

func setWrap(c *bakeart.Canvas, x, y int, col uint8) {
	if y < 0 || y >= c.H {
		return
	}
	c.Set(wrapX(x, c.W), y, col)
}

func setWrapBand(c *bakeart.Canvas, x, y, yMin, yMax int, col uint8) {
	if y < yMin || y > yMax {
		return
	}
	c.Set(wrapX(x, c.W), y, col)
}

// drawBrassGear draws a detailed Mega Drive clockwork gear clipped to [yMin..yMax] with horizontal wrapping.
func drawBrassGear(c *bakeart.Canvas, cx, cy, rOuter, rRim, rHub, teeth, spokes, yMin, yMax int, phase float64, bright, mid, dark, glint, outline uint8) {
	rMax := rOuter + 2
	for dy := -rMax; dy <= rMax; dy++ {
		y := cy + dy
		if y < yMin || y > yMax {
			continue
		}
		for dx := -rMax; dx <= rMax; dx++ {
			dist := math.Hypot(float64(dx), float64(dy))
			if dist > float64(rOuter+1) {
				continue
			}
			ang := math.Atan2(float64(dy), float64(dx)) + phase
			// Square-ish beveled gear tooth profile.
			toothWave := math.Cos(ang * float64(teeth))
			inTooth := toothWave > 0.15 && dist <= float64(rOuter) && dist >= float64(rRim-1)
			inRim := dist <= float64(rRim) && dist >= float64(rRim-4)
			inHub := dist <= float64(rHub)
			inAxleHole := dist <= float64(rHub-3) && rHub >= 5

			// Radial spokes connecting hub to rim.
			spokeWave := math.Abs(math.Sin(ang * float64(spokes) / 2.0))
			inSpoke := dist < float64(rRim-3) && dist > float64(rHub-1) && spokeWave < 0.22

			// Subtle inner ring inside large gears.
			inInnerRing := rRim >= 18 && dist <= float64(rRim-9) && dist >= float64(rRim-11)

			solid := (inTooth || inRim || inHub || inSpoke || inInnerRing) && !inAxleHole
			if !solid {
				continue
			}

			// Directional lighting from upper-left moon.
			light := (-float64(dx)*0.65 - float64(dy)*0.75) / math.Max(dist, 1.0)
			var col uint8
			switch {
			case inTooth && light > 0.55 && dist > float64(rOuter-2):
				col = glint
			case light > 0.25:
				col = bright
			case light > -0.35:
				col = mid
			default:
				col = dark
			}

			// Rim inner bevel highlight & dark outer edge crispness.
			if inRim && math.Abs(dist-float64(rRim)) < 0.85 && light < -0.15 {
				col = outline
			}
			if inHub && math.Abs(dist-float64(rHub)) < 0.9 && light > 0.1 {
				col = glint
			}
			if inRim && math.Abs(dist-float64(rRim-2)) < 0.8 && int(math.Floor((ang+math.Pi)*float64(spokes)/math.Pi))%2 == 0 {
				if light > 0.4 {
					col = glint
				}
			}

			setWrapBand(c, cx+dx, y, yMin, yMax, col)
		}
	}
}

// buildPanorama paints the 256x160 (32x20 tile) seamless Stage 5 Plane B parallax panorama.
// Strip layout (aligned cleanly with VDP HScroll strip boundaries for tear-free parallax):
//   - Strip 0 (Rows 0..5,  y=0..47):   Royal velvet night sky, twinkling stars, lilac nebula wisps, giant golden crescent moon.
//   - Strip 1 (Rows 6..9,  y=48..79):  Massive distant brass clockwork gears drifting behind starlit night clouds (128px period).
//   - Strip 2 (Rows 10..13, y=80..111): Silhouetted gothic celestial clocktower spires with glowing moonlit clock faces.
//   - Strip 3 (Rows 14..17, y=112..143): Mid-distance interlocking brass cogs & arched royal viaducts (128px period).
//   - Strip 4 (Rows 18..19, y=144..159): Marble parapet & spire rim tapering into uniform row 19 horizon fill.
func buildPanorama() *bakeart.Canvas {
	const W, H = 256, 160
	c := bakeart.NewCanvas(W, H)

	// --- Base sky gradient with clean horizontal Bayer dithering (repeats cleanly every 8px) ---
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			var col uint8
			b := bayer4[y&3][x&3]
			switch {
			case y < 22:
				col = 1 // Deep royal velvet night
			case y < 34:
				if (y-22)*16/12 > b {
					col = 2
				} else {
					col = 1
				}
			case y < 56:
				col = 2 // Deep plum upper sky
			case y < 74:
				if (y-56)*16/18 > b {
					col = 3
				} else {
					col = 2
				}
			case y < 112:
				col = 3 // Royal purple horizon
			case y < 144:
				if (y-112)*16/32 > b {
					col = 10
				} else {
					col = 3
				}
			default:
				col = 11 // Deep silhouette base
			}
			c.Set(x, y, col)
		}
	}

	// =========================================================================
	// STRIP 0 (Rows 0..5, y = 0..47): Night Sky, Nebula Wisps, Stars, Giant Moon
	// =========================================================================

	// Organic layered storybook nebula clouds made of clustered lobes with soft Bayer undersides.
	drawNebulaCluster := func(lobes [][4]int) {
		// Each lobe is {cx, cy, rx, ry}. Compute smooth union field so lobes merge seamlessly.
		minY, maxY := 47, 0
		for _, lb := range lobes {
			if lb[1]-lb[3]-2 < minY {
				minY = lb[1] - lb[3] - 2
			}
			if lb[1]+lb[3]+2 > maxY {
				maxY = lb[1] + lb[3] + 2
			}
		}
		if minY < 1 {
			minY = 1
		}
		if maxY > 46 {
			maxY = 46
		}
		for y := minY; y <= maxY; y++ {
			for x := 0; x < W; x++ {
				bestD2 := 99.0
				bestNY := 0.0
				for _, lb := range lobes {
					dx := float64(x - lb[0])
					if dx > 128 {
						dx -= 256
					} else if dx < -128 {
						dx += 256
					}
					dy := float64(y - lb[1])
					nx := dx / float64(lb[2])
					ny := dy / float64(lb[3])
					d2 := nx*nx + ny*ny
					if d2 < bestD2 {
						bestD2 = d2
						bestNY = ny
					}
				}
				if bestD2 > 1.0 {
					continue
				}
				b := float64(bayer4[y&3][x&3]) / 16.0
				// Top rim catches lilac moonlight (12), body is nebula violet (9), underside dithers into (10/2).
				if bestNY < -0.18 && bestD2 < 0.78 {
					if bestD2 < 0.55 || 0.72 > b {
						c.Set(x, y, 12)
					} else {
						c.Set(x, y, 9)
					}
				} else if bestNY < 0.35 && bestD2 < 0.85 {
					if (0.85-bestD2)/0.85+0.25 > b {
						c.Set(x, y, 9)
					} else {
						c.Set(x, y, 10)
					}
				} else if (1.0-bestD2)*1.5 > b {
					c.Set(x, y, 10)
				}
			}
		}
	}
	// Sweeping upper-right nebula bank
	drawNebulaCluster([][4]int{
		{136, 20, 18, 5},
		{154, 15, 16, 7},
		{172, 18, 20, 6},
		{190, 21, 14, 4},
	})
	// Lower drifting starlit wisp crossing the wrap seam smoothly
	drawNebulaCluster([][4]int{
		{232, 33, 18, 5},
		{250, 30, 16, 6},
		{12, 33, 18, 5},
	})
	// Delicate wispy filament below the upper bank
	drawNebulaCluster([][4]int{
		{198, 35, 16, 4},
		{212, 33, 12, 5},
	})

	// Twinkling stars in Strip 0 (tile-conscious placement for rich sky without blowing tile budget).
	drawStar4 := func(sx, sy int, big bool) {
		setWrapBand(c, sx, sy, 0, 47, 4)
		if big {
			setWrapBand(c, sx-1, sy, 0, 47, 5)
			setWrapBand(c, sx+1, sy, 0, 47, 5)
			setWrapBand(c, sx, sy-1, 0, 47, 5)
			setWrapBand(c, sx, sy+1, 0, 47, 5)
			setWrapBand(c, sx-2, sy, 0, 47, 12)
			setWrapBand(c, sx+2, sy, 0, 47, 12)
			setWrapBand(c, sx, sy-2, 0, 47, 12)
			setWrapBand(c, sx, sy+2, 0, 47, 12)
		} else {
			setWrapBand(c, sx-1, sy, 0, 47, 12)
			setWrapBand(c, sx+1, sy, 0, 47, 12)
			setWrapBand(c, sx, sy-1, 0, 47, 12)
			setWrapBand(c, sx, sy+1, 0, 47, 12)
		}
	}

	// Prominent cross-stars
	drawStar4(116, 11, true)
	drawStar4(196, 13, true)
	drawStar4(244, 19, true)
	drawStar4(140, 35, false)
	drawStar4(180, 27, false)
	drawStar4(228, 9, false)
	drawStar4(20, 12, false)
	drawStar4(100, 29, false)

	// Crisp 1px distant pinprick stars on selective tiles
	pinStars := [][3]int{
		{4, 5, 4}, {28, 22, 12}, {108, 6, 4}, {124, 21, 12},
		{148, 10, 4}, {164, 38, 5}, {188, 6, 4}, {204, 22, 12},
		{220, 42, 4}, {236, 31, 5}, {252, 8, 12}, {92, 16, 4},
	}
	for _, st := range pinStars {
		setWrapBand(c, st[0], st[1], 0, 47, uint8(st[2]))
	}

	// Giant Luminous Golden Crescent Moon centered at (60, 23), staying cleanly inside y=1..45.
	moonCX, moonCY := 60, 23
	moonR := 18.0
	cutCX, cutCY := 68.5, 19.0
	cutR := 15.2
	for y := 0; y < 48; y++ {
		for x := moonCX - 28; x <= moonCX+28; x++ {
			dx := float64(x - moonCX)
			dy := float64(y - moonCY)
			dist := math.Hypot(dx, dy)

			cdx := float64(x) - cutCX
			cdy := float64(y) - cutCY
			cDist := math.Hypot(cdx, cdy)

			b := float64(bayer4[y&3][wrapX(x, W)&3]) / 16.0

			if dist <= moonR && cDist >= cutR {
				// Inside the luminous golden crescent!
				edgeDist := math.Min(moonR-dist, cDist-cutR)
				if edgeDist < 1.3 {
					setWrapBand(c, x, y, 0, 47, 5) // Warm golden rim
				} else if edgeDist < 2.6 && b > 0.55 {
					setWrapBand(c, x, y, 0, 47, 5) // Soft interior shading
				} else {
					// Subtle moon crater dimples
					cr1 := math.Hypot(dx+9, dy-4)
					cr2 := math.Hypot(dx+5, dy+10)
					cr3 := math.Hypot(dx+12, dy-10)
					if (cr1 < 2.8 && cr1 > 1.4) || (cr2 < 2.2 && cr2 > 1.0) || cr3 < 1.8 {
						setWrapBand(c, x, y, 0, 47, 5)
					} else {
						setWrapBand(c, x, y, 0, 47, 4) // Radiant pale-gold moon core
					}
				}
			} else if dist <= moonR+9.0 {
				// Warm atmospheric halo fading into deep night sky via ordered dithering.
				// Stronger along the bright crescent side, softer near the dark cutout.
				haloFrac := 1.0 - (dist-moonR)/9.0
				if dist <= moonR {
					// Soft inner earthshine glow inside the dark disc of the moon.
					haloFrac = 0.28
				}
				if cDist < cutR-1.0 {
					haloFrac *= 0.45
				}
				if haloFrac > 0.72 && haloFrac > b {
					setWrapBand(c, x, y, 0, 47, 5)
				} else if haloFrac > 0.35 && haloFrac*1.2 > b {
					setWrapBand(c, x, y, 0, 47, 9) // Subtle lavender-gold bloom
				} else if haloFrac > 0.14 && haloFrac*1.8 > b {
					setWrapBand(c, x, y, 0, 47, 2)
				}
			}
		}
	}
	// Tiny star tucked right inside the crescent's embrace!
	drawStar4(71, 18, false)

	// =========================================================================
	// STRIP 1 (Rows 6..9, y = 48..79): Giant Distant Brass Gears + Night Clouds
	// Uses 128px (16-tile) horizontal period -> 100% seamless & zero top-edge clip!
	// =========================================================================
	for rep := 0; rep < 2; rep++ {
		ox := rep * 128
		// Grand background brass wheel cresting cleanly inside y=49..79 (cy=70, rOuter=20 -> top at y=50!)
		// Lower-contrast atmospheric brass (6/7/8 + soft 10 rim) so foreground sprites & Plane A pop cleanly.
		drawBrassGear(c, ox+30, 70, 20, 16, 6, 14, 6, 48, 79, 0.14, 6, 7, 8, 6, 10)
		// Interlocking smaller pinion wheel nestled cleanly beside it (cy=61, rOuter=11 -> top at y=50!)
		drawBrassGear(c, ox+60, 61, 11, 8, 4, 10, 4, 48, 79, 0.42, 6, 7, 8, 6, 10)
		// Second grand brass gear with tall proud rim (cy=68, rOuter=18 -> top at y=50!)
		drawBrassGear(c, ox+98, 68, 18, 14, 5, 12, 5, 48, 79, 0.25, 6, 7, 8, 6, 10)
	}

	// Drifting starlit night clouds floating in front of the gears' lower halves (128px period).
	for x := 0; x < W; x++ {
		ang := 2.0 * math.Pi * float64(x) / 128.0
		// Billowing cloud deck top contour
		cloudTop := 68.0 -
			4.5*math.Sin(ang+0.4) -
			3.0*math.Cos(2.0*ang-0.8) -
			2.2*math.Sin(3.0*ang+1.2) -
			1.2*math.Cos(5.0*ang)
		topY := int(math.Round(cloudTop))
		if topY < 56 {
			topY = 56
		}
		for y := topY; y < 80; y++ {
			depth := y - topY
			b := bayer4[y&3][x&3]
			switch {
			case depth == 0:
				c.Set(x, y, 12) // Bright moonlit lilac cloud crest
			case depth <= 2:
				c.Set(x, y, 9) // Starlit nebula cloud rim
			case depth <= 5:
				if (depth-2)*16/4 > b {
					c.Set(x, y, 10)
				} else {
					c.Set(x, y, 9)
				}
			default:
				c.Set(x, y, 10) // Deep night cloud body
			}
		}
	}

	// =========================================================================
	// STRIP 2 (Rows 10..13, y = 80..111): Gothic Celestial Clocktower Skyline
	// Uses 128px period with 3 distinct gothic towers & glowing moonlit clock faces!
	// =========================================================================
	// First paint soft lower mist band across y=80..111 so spire silhouettes pop sharply.
	for y := 80; y < 112; y++ {
		for x := 0; x < W; x++ {
			b := bayer4[y&3][x&3]
			if y < 86 {
				if (y-80)*16/6 > b {
					c.Set(x, y, 3)
				} else {
					c.Set(x, y, 10)
				}
			} else if y < 104 {
				c.Set(x, y, 3)
			} else {
				if (y-104)*16/8 > b {
					c.Set(x, y, 9)
				} else {
					c.Set(x, y, 3)
				}
			}
		}
	}

	drawClockFace := func(cx, cy, r int) {
		for dy := -r - 1; dy <= r+1; dy++ {
			for dx := -r - 1; dx <= r+1; dx++ {
				d := math.Hypot(float64(dx), float64(dy))
				if d <= float64(r)-1.0 {
					// Luminous moonlit dial
					if d > float64(r)-2.2 {
						setWrapBand(c, cx+dx, cy+dy, 80, 111, 5)
					} else {
						setWrapBand(c, cx+dx, cy+dy, 80, 111, 4)
					}
				} else if d <= float64(r)+0.4 {
					setWrapBand(c, cx+dx, cy+dy, 80, 111, 6) // Brass bezel
				} else if d <= float64(r)+1.2 {
					setWrapBand(c, cx+dx, cy+dy, 80, 111, 15) // Ink ring
				}
			}
		}
		// Clock hands pointing to 11:55 (midnight finale tension!)
		setWrapBand(c, cx, cy, 80, 111, 15)
		for i := 1; i <= r-2; i++ {
			setWrapBand(c, cx, cy-i, 80, 111, 15)
		}
		for i := 1; i <= r-3; i++ {
			setWrapBand(c, cx-i, cy-i/2, 80, 111, 15)
		}
	}

	drawGothicTower := func(cx, topY, halfW, belfryY int, hasClock bool, clockR int, twinPinnacles bool) {
		// Sleek concave-tapered gothic needle spire from topY down to belfryY
		spireH := belfryY - topY
		if spireH < 5 {
			spireH = 5
		}
		// Gleaming starlight finial needle at very tip
		for y := topY; y < topY+4; y++ {
			setWrapBand(c, cx, y, 80, 111, 12)
		}
		setWrapBand(c, cx, topY, 80, 111, 4) // Starlit gold tip glint
		for y := topY + 3; y < belfryY; y++ {
			frac := float64(y-(topY+3)) / float64(spireH-3)
			// Concave gothic spire curve (frac^1.35) looks sleeker & more cathedral-like!
			w := int(math.Round(math.Pow(frac, 1.35) * float64(halfW+2)))
			for dx := -w; dx <= w; dx++ {
				col := uint8(11)
				if dx == -w {
					col = 9 // Moonlit left bevel
				} else if dx == w {
					col = 15 // Deep shadow right edge
				}
				setWrapBand(c, cx+dx, y, 80, 111, col)
			}
		}
		// Optional flanking miniature gothic corner pinnacles on the grand clocktower!
		if twinPinnacles {
			for _, side := range []int{-halfW - 1, halfW + 1} {
				setWrapBand(c, cx+side, belfryY-5, 80, 111, 12)
				setWrapBand(c, cx+side, belfryY-4, 80, 111, 9)
				for py := belfryY - 3; py < belfryY; py++ {
					setWrapBand(c, cx+side-1, py, 80, 111, 9)
					setWrapBand(c, cx+side, py, 80, 111, 11)
					setWrapBand(c, cx+side+1, py, 80, 111, 15)
				}
			}
		}
		// Belfry eaves overhang
		for dx := -(halfW + 2); dx <= halfW+2; dx++ {
			setWrapBand(c, cx+dx, belfryY, 80, 111, 15)
			setWrapBand(c, cx+dx, belfryY+1, 80, 111, 10)
		}
		// Tower body down to bottom of Strip 2 (y=111)
		for y := belfryY + 2; y <= 111; y++ {
			for dx := -halfW; dx <= halfW; dx++ {
				col := uint8(11)
				if dx == -halfW {
					col = 10 // Left highlight
				} else if dx == halfW {
					col = 15 // Right outline
				} else if dx == -halfW+1 && y%4 == 0 {
					col = 9
				}
				setWrapBand(c, cx+dx, y, 80, 111, col)
			}
		}
		// Glowing clock face or arched lancet windows
		if hasClock {
			drawClockFace(cx, belfryY+clockR+3, clockR)
		} else {
			// Pair of glowing warm lancet windows
			for wy := belfryY + 5; wy <= belfryY+11; wy++ {
				setWrapBand(c, cx-2, wy, 80, 111, 5)
				setWrapBand(c, cx+2, wy, 80, 111, 5)
			}
			setWrapBand(c, cx-2, belfryY+4, 80, 111, 4)
			setWrapBand(c, cx+2, belfryY+4, 80, 111, 4)
		}
	}

	// Distant skyline battlements & gothic gables connecting the spires (128px period)
	for x := 0; x < W; x++ {
		px := x % 128
		roofY := 104
		if (px/4)%2 == 0 {
			roofY = 102 // Crisp crenellations
		}
		for y := roofY; y <= 111; y++ {
			col := uint8(11)
			if y == roofY {
				col = 10
			}
			c.Set(x, y, col)
		}
	}

	for rep := 0; rep < 2; rep++ {
		ox := rep * 128
		// Tall Grand Cathedral Clocktower with soaring needle spire + twin pinnacles
		drawGothicTower(ox+36, 80, 10, 94, true, 6, true)
		// Slender Moon-Spire Turret (tucked close to form a dramatic castle cluster)
		drawGothicTower(ox+16, 87, 4, 98, false, 0, false)
		// Secondary Mid-Height Clocktower across the bridge
		drawGothicTower(ox+88, 84, 8, 96, true, 5, false)
		// Tall Needle Bell-Spire beside secondary clocktower
		drawGothicTower(ox+110, 82, 5, 97, false, 0, false)
		// Small distant golden-lit rose windows along the connecting curtain wall
		for _, wx := range []int{60, 68} {
			setWrapBand(c, ox+wx, 105, 80, 111, 5)
			setWrapBand(c, ox+wx, 106, 80, 111, 4)
			setWrapBand(c, ox+wx, 107, 80, 111, 6)
		}
	}

	// =========================================================================
	// STRIP 3 (Rows 14..17, y = 112..143): Interlocking Brass Cogs & Royal Viaducts
	// Uses 128px period -> seamless arches + dramatic mid-ground clockwork!
	// =========================================================================
	// Deep moody twilight backdrop behind arches
	for y := 112; y < 144; y++ {
		for x := 0; x < W; x++ {
			b := bayer4[y&3][x&3]
			if y < 122 {
				c.Set(x, y, 10)
			} else if y < 134 {
				if (y-122)*16/12 > b {
					c.Set(x, y, 11)
				} else {
					c.Set(x, y, 10)
				}
			} else {
				c.Set(x, y, 11)
			}
		}
	}

	// Mid-ground brass interlocking clockwork gears framed directly behind the 32px viaduct arches
	// (Arch centers are at x = 16, 48, 80, 112 inside each 128px cycle!)
	for rep := 0; rep < 2; rep++ {
		ox := rep * 128
		drawBrassGear(c, ox+16, 132, 14, 11, 4, 12, 5, 117, 143, 0.2, 6, 7, 8, 6, 11)
		drawBrassGear(c, ox+48, 128, 10, 8, 3, 10, 4, 117, 143, 0.55, 6, 7, 8, 6, 11)
		drawBrassGear(c, ox+80, 133, 15, 12, 4, 12, 6, 117, 143, 0.05, 6, 7, 8, 6, 11)
		drawBrassGear(c, ox+112, 129, 11, 8, 3, 10, 4, 117, 143, 0.35, 6, 7, 8, 6, 11)
	}

	// Arched royal viaduct spanning cleanly across y=112..143 (32px arch rhythm = 8 arches across 256px)
	for x := 0; x < W; x++ {
		ax := x % 32
		// Top viaduct balustrade deck (y=112..116)
		c.Set(x, 112, 12) // Moonlit top edge
		c.Set(x, 113, 9)  // Lilac stone cornice
		if ax%4 == 0 {
			c.Set(x, 114, 6) // Brass stud accent
		} else {
			c.Set(x, 114, 10)
		}
		c.Set(x, 115, 11)
		c.Set(x, 116, 15)

		// Viaduct piers (x=0..4 and x=27..31 of each 32px bay) and semicircular arch soffit
		dx := float64(ax) - 15.5
		archR := 11.5
		for y := 117; y < 144; y++ {
			inPier := ax <= 3 || ax >= 28
			inArchSpandrel := false
			if y < 129 {
				dy := float64(129 - y)
				if dx*dx+dy*dy >= archR*archR {
					inArchSpandrel = true
				}
			}
			if inPier || inArchSpandrel {
				col := uint8(11)
				if ax == 0 || ax == 28 {
					col = 9 // Moonlit left stone edge
				} else if ax == 3 || ax == 31 {
					col = 15 // Shadow right edge
				} else if y == 117 || (y == 129 && inPier) {
					col = 10 // Pier capital molding
				}
				// Highlight the inner arch rim cleanly
				if !inPier && inArchSpandrel && y < 129 {
					dy := float64(129 - y)
					d := math.Hypot(dx, dy)
					if d < archR+1.3 {
						if dx < 0 {
							col = 9
						} else {
							col = 15
						}
					}
				}
				c.Set(x, y, col)
			}
		}
	}

	// =========================================================================
	// STRIP 4 (Rows 18..19, y = 144..159): Marble Parapet -> Uniform Row 19 Fill
	// CRITICAL: Row 19 (y=152..159) MUST be 100% identical across all 32 columns
	// so biome5BgMap[19][0] tiles seamlessly across Rows 19, 20, and 21!
	// =========================================================================
	// Row 18 (y=144..151): Ornate moonlit parapet crenellations & brass finial trim (16px period -> 2 tiles!).
	for x := 0; x < W; x++ {
		px := x % 16
		// Parapet battlement profile
		merlon := px >= 2 && px <= 13
		for y := 144; y < 152; y++ {
			if y == 144 {
				if merlon {
					if px == 2 {
						c.Set(x, y, 12)
					} else if px == 13 {
						c.Set(x, y, 15)
					} else {
						c.Set(x, y, 12) // Crisp lilac-marble cap
					}
				} else {
					c.Set(x, y, 11) // Deep velvet sky notch
				}
			} else if y == 145 {
				if merlon {
					c.Set(x, y, 9)
				} else {
					c.Set(x, y, 15)
				}
			} else if y == 146 {
				if px == 7 || px == 8 {
					c.Set(x, y, 6) // Golden brass finial medallion
				} else if merlon {
					c.Set(x, y, 10)
				} else {
					c.Set(x, y, 9)
				}
			} else if y == 147 {
				if px == 7 || px == 8 {
					c.Set(x, y, 13) // Brass glint
				} else {
					c.Set(x, y, 10)
				}
			} else if y == 148 {
				c.Set(x, y, 11)
			} else if y == 149 {
				if px%4 == 0 {
					c.Set(x, y, 9) // Carved stone corbel
				} else {
					c.Set(x, y, 15)
				}
			} else if y == 150 {
				c.Set(x, y, 11)
			} else {
				// y == 151 transitions cleanly into Row 19 (y=152)
				if (x+y)%2 == 0 {
					c.Set(x, y, 14)
				} else {
					c.Set(x, y, 1)
				}
			}
		}
	}

	// Row 19 (y=152..159): 100% uniform 8x8 tile across all 32 columns!
	// Smooth, calm horizontal royal-velvet nebula mist repeating seamlessly across Rows 19, 20, and 21
	// so it transitions naturally into Row 22's animated cosmic nebula sea.
	for ty := 0; ty < 8; ty++ {
		y := 152 + ty
		for tx := 0; tx < 8; tx++ {
			var col uint8
			switch {
			case ty == 2 && tx == 5:
				col = 9 // Subtle distant starlight mist fleck
			case ty == 6 && tx == 1:
				col = 9
			case ty == 1 && (tx >= 1 && tx <= 4):
				col = 11 // Calm horizontal midnight-indigo mist ripple
			case ty == 5 && (tx >= 4 && tx <= 7):
				col = 11
			case ty == 3 && (tx == 2 || tx == 3):
				col = 14 // Soft horizontal violet nebula streak
			case ty == 7 && (tx == 5 || tx == 6):
				col = 14
			default:
				col = 1 // Deep royal velvet night
			}
			for colIdx := 0; colIdx < 32; colIdx++ {
				c.Set(colIdx*8+tx, y, col)
			}
		}
	}

	return c
}

// buildWaterAnim renders 4 frames of the 32x24 (4x3 tiles) animated cosmic starlit nebula sea
// with brass gear-tooth glints. Every frame tiles 100% seamlessly horizontally (mod 32) and vertically (mod 24).
func buildWaterAnim() []byte {
	const W, H = 32, 24
	out := make([]byte, 0, 4*12*32)

	for f := 0; f < 4; f++ {
		c := bakeart.NewCanvas(W, H)
		shiftX := float64(f * 8) // 4 frames * 8px = exact 32px horizontal cycle!

		for y := 0; y < H; y++ {
			fy := float64(y)
			for x := 0; x < W; x++ {
				fx := float64(x) + shiftX
				// Gently undulating horizontal cosmic nebula currents (100% periodic mod 32 in X, mod 24 in Y).
				u1 := 2.0 * math.Pi * fx / 32.0
				v1 := 2.0 * math.Pi * fy / 24.0

				// Dominant horizontal layered cloud-sea bands with dreamy slow swirl
				band := math.Sin(v1*2.0 + 0.85*math.Sin(u1))
				ripple := math.Cos(u1 + 0.55*math.Sin(v1*2.0))
				fine := math.Sin(u1*2.0 + v1)
				swirl := 0.55*band + 0.30*ripple + 0.15*fine

				b := (float64(bayer4[y&3][x&3]) - 7.5) / 16.0 * 0.24
				val := swirl + b

				var col uint8
				switch {
				case val > 0.72:
					col = 12 // Bright lilac nebula wisp crest
				case val > 0.40:
					col = 9 // Starlit nebula cloud rim
				case val > 0.02:
					col = 14 // Animated lower nebula sea violet
				case val > -0.40:
					col = 10 // Deep night cloud trough
				default:
					col = 1 // Deep royal velvet night
				}
				c.Set(x, y, col)
			}
		}

		// Swirling brass gear-tooth glints (13) & starlight sparkles (4) drifting cleanly across the 4 frames.
		glints := [][3]int{
			{5, 3, 13},
			{15, 9, 4},
			{23, 5, 13},
			{29, 15, 4},
			{10, 18, 13},
			{20, 21, 4},
		}
		for idx, g := range glints {
			gx := wrapX(g[0]-f*8, W)
			gy := g[1]
			phase := (f + idx) % 4
			if phase == 0 || phase == 1 {
				c.Set(gx, gy, uint8(g[2]))
				if g[2] == 13 && phase == 0 {
					c.Set(wrapX(gx+1, W), gy, 6) // Warm brass tail glint
				} else if g[2] == 4 && phase == 0 {
					c.Set(wrapX(gx-1, W), gy, 12)
					c.Set(wrapX(gx+1, W), gy, 12)
				}
			} else if phase == 2 {
				c.Set(gx, gy, 12)
			}
		}

		out = append(out, bakeart.EncodePlaneRowMajor(c)...)
	}
	return out
}

// buildGround16x6 paints the 128x48 (16x6 tiles) Plane A Stage 5 ground tileset (Pal 3).
// 100% seamless across col 15|0 via 64px (2-bay) repeating grand architectural motif:
//   - Row 0 (y=0..7): Royal crimson carpet runner with gilded brass trim atop celestial marble cornice.
//   - Rows 1..5 (y=8..47): Fluted celestial marble columns, recessed sapphire star-inlay plaques,
//     and decorative bronze clockwork gear reliefs set in royal velvet masonry.
func buildGround16x6() *bakeart.Canvas {
	const W, H = 128, 48
	c := bakeart.NewCanvas(W, H)

	// Base fill: deep clocktower velvet shadow (9)
	c.Fill(9)

	// --- Row 0 (y=0..7): Royal Crimson Carpet Runner + Gilded Brass Edging + Celestial Marble Cornice ---
	for x := 0; x < W; x++ {
		// y=0: crisp 1px hue-shifted aged-bronze sel-out top edge (9 at column seams)
		if x%32 == 0 || x%32 == 31 {
			c.Set(x, 0, 9)
		} else {
			c.Set(x, 0, 7)
		}
		// y=1: gilded gold carpet border piping (5, 14)
		if x%8 == 2 || x%8 == 3 {
			c.Set(x, 1, 14)
		} else {
			c.Set(x, 1, 5)
		}
		// y=2..3: plush royal crimson carpet runner (13) with subtle woven gold thread
		c.Set(x, 2, 13)
		if (x+2)%8 == 0 {
			c.Set(x, 3, 5) // Embroidered gold diamond stitch
		} else {
			c.Set(x, 3, 13)
		}
		// y=4: gilded brass lower carpet fringe & specular bevel
		if x%4 == 0 {
			c.Set(x, 4, 14)
		} else if x%4 == 3 {
			c.Set(x, 4, 6)
		} else {
			c.Set(x, 4, 5)
		}
		// y=5..7: celestial white-lilac marble cornice slab
		if x%16 == 0 || x%16 == 15 {
			c.Set(x, 5, 3)
			c.Set(x, 6, 4)
			c.Set(x, 7, 1)
		} else {
			if x%16 == 1 || x%16 == 2 {
				c.Set(x, 5, 10) // Pure white marble bevel highlight
			} else {
				c.Set(x, 5, 2) // Celestial marble bright
			}
			c.Set(x, 6, 3) // Celestial marble midtone
			if x%4 == 2 {
				c.Set(x, 7, 6) // Brass cornice dentil tooth
			} else {
				c.Set(x, 7, 4) // Carved marble shadow
			}
		}
	}

	// --- Rows 1..5 (y=8..47): Alternating 32px Architectural Bays (x=0..31, 32..63, 64..95, 96..127) ---
	// Bay 0 & 2: Sapphire Star-Inlay Plaque
	// Bay 1 & 3: Bronze Clockwork Gear Relief
	// Every 32px boundary is centered on a fluted celestial marble column (6px wide: 3px left of seam, 3px right).
	for bay := 0; bay < 4; bay++ {
		bx := bay * 32

		// Interior velvet masonry course lines (y=8..41)
		for y := 8; y < 42; y++ {
			for lx := 4; lx < 28; lx++ {
				x := bx + lx
				col := uint8(9)
				if y == 8 {
					col = 1 // Deep shadow directly under cornice
				} else if y == 9 {
					col = 8 // Subtle upper velvet bounce
				} else if (y-10)%8 == 0 {
					col = 1 // Horizontal ashlar mortar seam
				} else if (y-10)%8 == 1 {
					col = 8 // Lit top edge of royal velvet block
				} else if (lx+((y-10)/8)*6)%12 == 0 {
					col = 1 // Vertical ashlar mortar seam
				} else if (lx+((y-10)/8)*6)%12 == 1 {
					col = 8
				}
				c.Set(x, y, col)
			}
		}

		// Lower stepped celestial marble dado plinth (y=42..47)
		for lx := 0; lx < 32; lx++ {
			x := bx + lx
			c.Set(x, 42, 1)
			c.Set(x, 43, 5) // Gilded brass dado molding
			c.Set(x, 44, 2) // Bright marble plinth
			c.Set(x, 45, 3) // Mid marble plinth
			c.Set(x, 46, 4) // Shadow marble
			if lx%8 == 0 {
				c.Set(x, 44, 10)
				c.Set(x, 45, 4)
			}
			c.Set(x, 47, 1)
		}

		if bay%2 == 0 {
			// BAY TYPE A: Recessed Sapphire Star-Inlay Plaque (centered at bx+16, y=25)
			px, py, pw, ph := bx+6, 12, 20, 26
			// Outer ink & gilded brass frame
			c.FillRect(px, py, pw, ph, 1)
			c.FillRect(px+1, py+1, pw-2, ph-2, 6)
			c.StrokeRect(px+1, py+1, pw-2, ph-2, 5)
			c.Set(px+1, py+1, 14)
			c.Set(px+pw-2, py+1, 14)
			c.FillRect(px+2, py+2, pw-4, ph-4, 7)
			// Recessed celestial sapphire field (15) with deep indigo bevel (9/1)
			c.FillRect(px+3, py+3, pw-6, ph-6, 15)
			c.StrokeRect(px+3, py+3, pw-6, ph-6, 1)
			// Top-left lighter sapphire sheen (11) & bottom-right deeper border (12)
			for sy := py + 4; sy < py+ph-4; sy++ {
				c.Set(px+4, sy, 11)
				c.Set(px+pw-5, sy, 12)
			}
			for sx := px + 4; sx < px+pw-4; sx++ {
				c.Set(sx, py+4, 11)
				c.Set(sx, py+ph-5, 12)
			}
			// Radiant 8-point celestial star inlaid in gold (5, 14, 10)
			scx, scy := bx+16, 25
			for i := -6; i <= 6; i++ {
				c.Set(scx+i, scy, 5)
				c.Set(scx, scy+i, 5)
			}
			for i := -4; i <= 4; i++ {
				c.Set(scx+i, scy+i, 6)
				c.Set(scx+i, scy-i, 6)
			}
			for i := -3; i <= 3; i++ {
				c.Set(scx+i, scy, 14)
				c.Set(scx, scy+i, 14)
			}
			c.FillRect(scx-1, scy-1, 3, 3, 14)
			c.Set(scx, scy, 10)
			// Corner brass studs on plaque frame
			c.Set(px+2, py+2, 14)
			c.Set(px+pw-3, py+2, 14)
			c.Set(px+2, py+ph-3, 5)
			c.Set(px+pw-3, py+ph-3, 5)
		} else {
			// BAY TYPE B: Recessed Decorative Bronze Clockwork Gear Relief (centered at bx+16, y=25)
			// Carved marble arch surround framing the recessed dark clockwork chamber
			cx, cy := bx+16, 25
			for y := 10; y <= 41; y++ {
				for lx := 5; lx <= 26; lx++ {
					dx := float64(lx) - 15.5
					dy := float64(y) - 21.0
					if y < 21 && dx*dx+dy*dy > 11.0*11.0 {
						// Marble spandrel corners
						c.Set(bx+lx, y, 3)
						if y == 10 || lx == 5 {
							c.Set(bx+lx, y, 2)
						}
					} else if y < 21 && dx*dx+dy*dy > 9.5*9.5 {
						c.Set(bx+lx, y, 1) // Arch outline
					} else if y >= 11 && y <= 40 && lx >= 6 && lx <= 25 {
						c.Set(bx+lx, y, 1) // Deep dark recess behind gear
						if (lx+y)%3 == 0 {
							c.Set(bx+lx, y, 9) // Subtle velvet chamber depth
						}
					}
				}
			}
			// Main ornate bronze clockwork gear inside the arch
			drawBrassGear(c, cx, cy, 10, 8, 3, 10, 4, 11, 40, 0.2, 5, 6, 7, 14, 1)
			// Tiny interlocking corner pinion gear
			drawBrassGear(c, cx+6, cy+9, 5, 4, 2, 8, 4, 11, 40, 0.5, 5, 6, 7, 14, 1)
			// Gleaming sapphire jewel axle center
			c.Set(cx, cy, 15)
			c.Set(cx, cy-1, 14)
		}
	}

	// Fluted celestial marble pilasters at every 32px column seam (x=0, 32, 64, 96; wrapping seamlessly at 0|127!)
	for colIdx := 0; colIdx < 4; colIdx++ {
		cx := colIdx * 32
		// Capital (y=8..11)
		for dx := -4; dx <= 4; dx++ {
			setWrap(c, cx+dx, 8, 1)
			setWrap(c, cx+dx, 9, 5) // Gilded brass capital band
			if dx == -2 || dx == 0 {
				setWrap(c, cx+dx, 9, 14)
			}
			setWrap(c, cx+dx, 10, 2)
			setWrap(c, cx+dx, 11, 4)
		}
		// Fluted column shaft (y=12..39)
		for y := 12; y <= 39; y++ {
			setWrap(c, cx-3, y, 1)
			setWrap(c, cx-2, y, 10) // Pure white specular flute
			setWrap(c, cx-1, y, 2)  // Bright marble
			setWrap(c, cx, y, 3)    // Mid marble flute groove
			setWrap(c, cx+1, y, 2)  // Second marble ridge
			setWrap(c, cx+2, y, 4)  // Shadow edge
			setWrap(c, cx+3, y, 1)
			// Decorative gilded brass collar ring halfway down (y=25..26)
			if y == 25 {
				setWrap(c, cx-2, y, 14)
				setWrap(c, cx-1, y, 5)
				setWrap(c, cx, y, 5)
				setWrap(c, cx+1, y, 6)
				setWrap(c, cx+2, y, 7)
			} else if y == 26 {
				setWrap(c, cx-2, y, 6)
				setWrap(c, cx-1, y, 6)
				setWrap(c, cx, y, 7)
				setWrap(c, cx+1, y, 7)
				setWrap(c, cx+2, y, 1)
			}
		}
		// Base molding (y=40..42)
		for dx := -4; dx <= 4; dx++ {
			setWrap(c, cx+dx, 40, 2)
			setWrap(c, cx+dx, 41, 3)
			setWrap(c, cx+dx, 42, 1)
		}
		setWrap(c, cx-4, 40, 1)
		setWrap(c, cx+4, 40, 1)
		setWrap(c, cx-4, 41, 1)
		setWrap(c, cx+4, 41, 1)
	}

	return c
}

// buildBridge2x2 paints the 16x16 ornate gilded brass & sapphire clockwork bridge (Pal 3).
// Tiles seamlessly horizontally across 16px.
func buildBridge2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)

	// Walkable gilded brass & celestial marble deck (y=0..5)
	for x := 0; x < 16; x++ {
		c.Set(x, 0, 7) // Hue-shifted aged bronze top sel-out
		if x%4 == 1 {
			c.Set(x, 1, 14) // Starlight brass specular
		} else {
			c.Set(x, 1, 5) // Gilded brass bright
		}
		// Crimson-trimmed marble walkway strip
		if x%8 == 0 || x%8 == 7 {
			c.Set(x, 2, 6)
		} else {
			c.Set(x, 2, 13) // Royal crimson carpet strip
		}
		c.Set(x, 3, 5)
		if x%4 == 0 {
			c.Set(x, 4, 15) // Sapphire jewel rivet
		} else {
			c.Set(x, 4, 6)
		}
		c.Set(x, 5, 7)
		c.Set(x, 6, 1)
	}

	// Ornate arched brass underside truss with interlocking mini clock-ring (y=7..15)
	for x := 0; x < 16; x++ {
		dx := float64(x) - 7.5
		// Inverted graceful arch curve dipping lowest at the pillars (x=0..2, 13..15)
		archH := int(math.Round(14.5 - 0.12*dx*dx))
		if archH < 9 {
			archH = 9
		}
		// Draw truss ribs & arch rim
		for y := 7; y <= 14; y++ {
			if x <= 1 || x >= 14 {
				// Side support brackets
				if y <= 13 {
					if x == 0 || x == 15 {
						c.Set(x, y, 6)
					} else {
						c.Set(x, y, 5)
					}
				}
				if y == 14 {
					c.Set(x, y, 1)
				}
			} else if y <= 14-archH+7 {
				// Spandrel brass lattice
				if (x+y)%2 == 0 {
					c.Set(x, y, 6)
				} else {
					c.Set(x, y, 7)
				}
			}
		}
	}

	// Central decorative sapphire & gold clock-medallion hanging cleanly beneath the deck
	// Crisp 1px aged-bronze sel-out (7) on lit sides, pure-ink (1) on deep underside.
	c.FillRect(5, 7, 6, 5, 7)
	c.FillRect(6, 7, 4, 5, 5)
	c.FillRect(7, 8, 2, 3, 15)
	c.Set(7, 8, 14)

	// Clean underside rim along the open arch: aged-bronze sel-out (7) on arch spandrels,
	// pure ink (1) on deepest bottom tips (legs & medallion bottom).
	for x := 2; x <= 13; x++ {
		for y := 14; y >= 7; y-- {
			if c.Get(x, y) != 0 {
				if y+1 < 16 && c.Get(x, y+1) == 0 {
					if x >= 6 && x <= 9 {
						c.Set(x, y+1, 1) // Deep medallion underside
					} else {
						c.Set(x, y+1, 7) // Aged-bronze arch soffit sel-out
					}
				}
				break
			}
		}
	}

	// Clean aged-bronze sel-out inner vertical edges along the lower gilded brass legs (x=2,13 at y=12..13)
	c.Set(2, 12, 7)
	c.Set(2, 13, 7)
	c.Set(13, 12, 7)
	c.Set(13, 13, 7)

	pruneSelOut(c)
	return c
}

// buildLedge3x2 paints the 24x16 floating celestial marble & brass shelf (Pal 3).
// Middle column (x=8..15) is 100% horizontally seamless so ledges of any width tile cleanly!
func buildLedge3x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(24, 16)

	// Full top marble & crimson-runner deck (x=1..22, y=1..6)
	for x := 1; x <= 22; x++ {
		c.Set(x, 0, 7) // Hue-shifted aged bronze top sel-out
		// Gilded brass top lip
		if x%4 == 1 {
			c.Set(x, 1, 14)
		} else {
			c.Set(x, 1, 5)
		}
		// Royal crimson carpet runner on top
		if x >= 2 && x <= 21 {
			c.Set(x, 2, 13)
		} else {
			c.Set(x, 2, 5)
		}
		// Celestial marble cornice block
		c.Set(x, 3, 10)
		if x%8 == 0 || x%8 == 7 {
			c.Set(x, 3, 2)
		}
		c.Set(x, 4, 2)
		c.Set(x, 5, 3)
		c.Set(x, 6, 4)
		c.Set(x, 7, 1)
	}
	// Rounded gilded end caps (x=0 and x=23) with hue-shifted sel-out on lit upper edges
	for y := 1; y <= 6; y++ {
		if y <= 4 {
			c.Set(0, y, 7)
			c.Set(23, y, 7)
		} else {
			c.Set(0, y, 9)
			c.Set(23, y, 9)
		}
	}
	c.Set(1, 3, 5)
	c.Set(1, 4, 6)
	c.Set(1, 5, 7)
	c.Set(22, 3, 5)
	c.Set(22, 4, 6)
	c.Set(22, 5, 7)

	// Underside sculpted marble & brass corbel molding (y=8..13)
	// Middle tile (x=8..15) is strictly periodic every 8px!
	for x := 2; x <= 21; x++ {
		mx := x % 8
		c.Set(x, 8, 5)
		if mx == 3 || mx == 4 {
			c.Set(x, 8, 14)
			c.Set(x, 9, 15) // Sapphire star-inlay gem in middle of each tile
			c.Set(x, 10, 5)
		} else {
			c.Set(x, 9, 8) // Royal velvet underside recess
			c.Set(x, 10, 4)
		}
		c.Set(x, 11, 9)
		c.Set(x, 12, 1)
	}
	// Decorative curved brass scroll brackets on left (x=1..6) & right (x=17..22) ends
	for y := 8; y <= 13; y++ {
		if y <= 11 {
			c.Set(1, y, 7)
			c.Set(22, y, 7)
		} else {
			c.Set(1, y, 9)
			c.Set(22, y, 9)
		}
	}
	c.Set(1, 7, 9)
	c.Set(22, 7, 9)
	c.Set(2, 8, 14)
	c.Set(2, 9, 5)
	c.Set(2, 10, 6)
	c.Set(2, 11, 7)
	c.Set(2, 12, 1)
	c.Set(3, 12, 6)
	c.Set(4, 12, 7)
	c.Set(3, 13, 1)
	c.Set(4, 13, 1)

	c.Set(21, 8, 14)
	c.Set(21, 9, 5)
	c.Set(21, 10, 6)
	c.Set(21, 11, 7)
	c.Set(21, 12, 1)
	c.Set(20, 12, 6)
	c.Set(19, 12, 7)
	c.Set(20, 13, 1)
	c.Set(19, 13, 1)

	return c
}

// buildDecorA2x1 paints the 16x8 gilded starlight brazier / small brass clock-ornament (Pal 3).
func buildDecorA2x1() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 8)

	// Glowing celestial sapphire & starlight crystal flame/orb in center (x=6..9, y=1..4)
	c.FillRect(6, 1, 4, 4, 15)
	c.FillRect(7, 1, 2, 2, 14)
	c.Set(7, 1, 10) // Bright starlight spark
	// Gilded brass cradle bowl & curved side finials (x=3..12, y=3..6)
	c.FillRect(4, 4, 8, 2, 5)
	c.FillRect(5, 5, 6, 2, 6)
	c.Set(4, 4, 14)
	c.Set(11, 4, 14)
	// Tiny decorative scrolled brass arms
	c.Set(3, 3, 5)
	c.Set(12, 3, 5)
	// Stepped marble & bronze plinth sitting flush on y=7
	c.FillRect(4, 6, 8, 2, 3)
	c.FillRect(5, 6, 6, 1, 2)
	c.FillRect(3, 7, 10, 1, 7)

	bakeart.AutoSelOut(c, selOutMapBiome5Pal3, 1)
	pruneSelOut(c)
	return c
}

// buildDecorB2x2 paints the 16x16 tall royal crimson banner & brass gear pedestal (Pal 3).
func buildDecorB2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)

	// Top gilded brass clock-gear finial (x=6..9, y=1..4)
	c.FillRect(6, 1, 4, 3, 5)
	c.Set(7, 1, 14)
	c.Set(8, 2, 15) // Sapphire center dot
	c.Set(5, 2, 6)
	c.Set(10, 2, 6)

	// Horizontal gilded crossbar (x=3..12, y=4)
	c.FillRect(3, 4, 10, 1, 5)
	c.Set(3, 4, 14)
	c.Set(12, 4, 14)

	// Hanging royal crimson velvet banner with swallowtail notch (x=4..11, y=5..12)
	c.FillRect(4, 5, 8, 7, 13)
	// 2-step cel-shaded velvet fold shadow along right side + gold trim
	for y := 5; y <= 11; y++ {
		c.Set(4, y, 5)
		c.Set(10, y, 8)
		c.Set(11, y, 6)
	}
	// Swallowtail banner tips at y=12
	c.Set(4, 12, 5)
	c.Set(5, 12, 13)
	c.Set(10, 12, 8)
	c.Set(11, 12, 6)
	// Golden star crest embroidered on the crimson banner
	c.Set(7, 7, 14)
	c.Set(8, 7, 14)
	c.Set(7, 8, 5)
	c.Set(8, 8, 5)
	c.Set(6, 8, 5)
	c.Set(9, 8, 5)
	c.Set(7, 9, 5)
	c.Set(8, 9, 5)

	// Carved brass & marble pedestal standard beneath banner (y=12..15)
	c.FillRect(7, 12, 2, 2, 6)
	c.FillRect(5, 13, 6, 2, 2)
	c.FillRect(4, 14, 8, 1, 3)
	c.FillRect(3, 15, 10, 1, 7)

	bakeart.AutoSelOut(c, selOutMapBiome5Pal3, 1)
	pruneSelOut(c)
	return c
}

// buildDecorC2x1 paints the 16x8 repeatable gilded brass clockwork balustrade (Pal 3).
// Tiles 100% seamlessly horizontally across 16px (exact 8px repeating bay period)!
func buildDecorC2x1() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 8)

	// Top continuous polished brass handrail (y=0..2) with hue-shifted bronze top sel-out
	for x := 0; x < 16; x++ {
		bx := x % 8
		c.Set(x, 0, 7)
		if bx == 1 || bx == 2 {
			c.Set(x, 1, 14) // Starlight brass specular
		} else {
			c.Set(x, 1, 5) // Gilded brass bright
		}
		if bx == 2 || bx == 6 {
			c.Set(x, 2, 1) // Dark ink underside above transparent filigree peepholes
		} else {
			c.Set(x, 2, 6) // Brass lower rail molding
		}
	}

	// Two identical 8px bays (x=0..7 and x=8..15):
	// - Vertical gilded brass baluster posts at bx=0 flanked by 1px dark ink at bx=1 and bx=7
	// - Central sapphire-and-brass jewel medallion at bx=4 anchored to top/bottom rails via vertical brass spokes
	//   and framed by continuous 1px dark ink so zero pixels float disconnected in transparent space.
	for bay := 0; bay < 2; bay++ {
		ox := bay * 8
		// Vertical brass post (bx=0) with 1px aged-bronze sel-out flanks (bx=1, bx=7)
		c.Set(ox+0, 3, 5)
		c.Set(ox+0, 4, 5)
		c.Set(ox+0, 5, 6)
		c.Set(ox+0, 6, 6)
		for y := 3; y <= 6; y++ {
			c.Set(ox+1, y, 7)
			c.Set(ox+7, y, 7)
		}

		// Anchored sapphire jewel medallion (bx=3..5, y=3..5) + vertical brass spoke into sill (bx=4, y=6)
		// framed by 1px aged-bronze sel-out (7) with deep velvet (9) sill base.
		c.Set(ox+3, 3, 7)
		c.Set(ox+4, 3, 14) // Upper starlight brass spoke joining top rail (y=2)
		c.Set(ox+5, 3, 7)

		c.Set(ox+2, 4, 7)
		c.Set(ox+3, 4, 5)  // Gilded brass left flange
		c.Set(ox+4, 4, 15) // Celestial sapphire jewel core
		c.Set(ox+5, 4, 6)  // Polished brass right flange
		c.Set(ox+6, 4, 7)

		c.Set(ox+3, 5, 7)
		c.Set(ox+4, 5, 6) // Lower brass spoke joining sill (y=6)
		c.Set(ox+5, 5, 7)

		// Lower sill sel-out rim (y=6) with brass spoke base at bx=4
		c.Set(ox+2, 6, 9)
		c.Set(ox+3, 6, 9)
		c.Set(ox+4, 6, 6)
		c.Set(ox+5, 6, 9)
		c.Set(ox+6, 6, 9)
	}

	// Solid bottom celestial marble sill along y=7
	for x := 0; x < 16; x++ {
		if x%4 == 0 {
			c.Set(x, 7, 2)
		} else {
			c.Set(x, 7, 3)
		}
	}
	return c
}

// buildShrine4x4 paints the 32x32 Grand Starlit Clocktower Sanctuary Belfry Goal Shrine (Pal 3).
func buildShrine4x4() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 32)

	// --- Stepped Celestial Marble Dais Base (y=27..31) ---
	c.FillRect(1, 29, 30, 2, 3)
	c.FillRect(2, 28, 28, 1, 2)
	c.FillRect(3, 27, 26, 1, 5) // Gilded brass dais trim
	c.FillRect(4, 28, 24, 1, 10)
	c.FillRect(1, 30, 30, 1, 4)

	// --- Interior Sanctuary Archway & Glowing Sapphire Star Backdrop (x=8..23, y=12..26) ---
	c.FillRect(8, 13, 16, 14, 9) // Deep royal velvet sanctuary interior
	c.FillRect(10, 15, 12, 12, 15)
	// Lighter sapphire glow in upper arch
	c.FillRect(11, 16, 10, 9, 11)
	c.FillRect(12, 17, 8, 7, 15)
	// Radiant golden celestial star suspended inside the shrine!
	scx, scy := 16, 21
	for i := -4; i <= 4; i++ {
		c.Set(scx+i, scy, 5)
		c.Set(scx, scy+i, 5)
	}
	for i := -2; i <= 2; i++ {
		c.Set(scx+i, scy+i, 14)
		c.Set(scx+i, scy-i, 14)
	}
	c.FillRect(scx-1, scy-1, 3, 3, 14)
	c.Set(scx, scy, 10)

	// --- Royal Crimson Velvet Curtain Swags framing the archway ---
	for y := 13; y <= 26; y++ {
		sway := 0
		if y > 17 && y < 23 {
			sway = 1
		}
		c.FillRect(8, y, 3-sway, 1, 13)
		c.Set(8+3-sway, y, 5) // Gold fringe edge
		c.FillRect(21+sway, y, 3-sway, 1, 13)
		c.Set(20+sway, y, 5)
	}
	// Top crimson valance swag
	c.FillRect(8, 13, 16, 2, 13)
	c.FillRect(9, 15, 14, 1, 5)

	// --- Fluted Celestial Marble Columns (left x=4..7, right x=24..27, y=11..27) ---
	for _, px := range []int{4, 24} {
		// Gilded capital & base
		c.FillRect(px-1, 11, 6, 2, 5)
		c.Set(px, 11, 14)
		c.FillRect(px-1, 26, 6, 1, 6)
		// Fluted marble shaft
		for y := 13; y <= 25; y++ {
			c.Set(px, y, 10)
			c.Set(px+1, y, 2)
			c.Set(px+2, y, 3)
			c.Set(px+3, y, 4)
		}
	}

	// --- Belfry Cornice & Gilded Pediment Roof (y=8..12) ---
	c.FillRect(3, 10, 26, 2, 2)
	c.FillRect(2, 11, 28, 1, 4)
	c.FillRect(4, 9, 24, 1, 5)
	c.FillRect(6, 8, 20, 1, 6)
	// Decorative side spires on corners
	c.FillRect(4, 6, 2, 3, 5)
	c.Set(4, 5, 14)
	c.FillRect(26, 6, 2, 3, 5)
	c.Set(27, 5, 14)

	// --- Grand Golden Clock-Dial Crest crowning the belfry (centered at 16, 6, r=5) ---
	c.FillCircle(16, 6, 5, 6)
	c.FillCircle(16, 6, 4, 5)
	c.FillCircle(16, 6, 3, 10) // Crisp white-marble luminous clock face
	c.Set(14, 4, 2)
	c.Set(18, 4, 2)
	c.Set(14, 8, 2)
	c.Set(18, 8, 2)
	// Midnight clock hands (12:00!)
	c.Set(16, 6, 1)
	c.Set(16, 5, 1)
	c.Set(16, 4, 1)
	c.Set(17, 6, 1)
	// Starlight crown finial at very peak (y=1)
	c.Set(15, 1, 5)
	c.Set(16, 1, 14)
	c.Set(17, 1, 5)

	bakeart.AutoSelOut(c, selOutMapBiome5Pal3, 1)
	pruneSelOut(c)
	return c
}

// buildTunnel4x3 paints the 32x24 Cat-Tunnel ceiling & ornate brass clock-duct archway (Pal 3)
// with an UNMISTAKABLE gilded carved paw-print keystone centered in the arch crown!
func buildTunnel4x3() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 24)

	// Heavy solid celestial marble & royal velvet ceiling slab across top (y=0..18)
	// so every row of the 4x3 tunnel piece (including single-row dy=2 ceilings, VRAM 809..812)
	// renders a continuous, solid gilded marble arch ceiling with zero blank tiles or holes.
	for y := 0; y < 19; y++ {
		for x := 0; x < 32; x++ {
			switch {
			case y == 0:
				c.Set(x, y, 4) // Hue-shifted dark marble top sel-out
			case y == 1:
				c.Set(x, y, 2)
				if x%8 == 1 || x%8 == 2 {
					c.Set(x, y, 10)
				}
			case y == 2:
				c.Set(x, y, 3)
			case y == 3 || y == 17:
				c.Set(x, y, 5) // Gilded brass duct trim band
				if x%4 == 0 {
					c.Set(x, y, 14)
				}
			case y == 4 || y == 18:
				c.Set(x, y, 6)
			case y == 16:
				c.Set(x, y, 2) // Crisp celestial marble top edge for dy=2 single-row ceilings
				if x%4 == 1 {
					c.Set(x, y, 10)
				}
			default:
				c.Set(x, y, 8) // Royal velvet stonework
				if (x+y)%4 == 0 {
					c.Set(x, y, 9)
				}
			}
		}
	}

	// Side marble & brass clock-duct jamb piers (x=0..4 and x=27..31, y=5..23)
	// plus chamfered arch spandrels curving gracefully into the crawlspace opening (y>=19).
	for y := 5; y < 24; y++ {
		for x := 0; x < 32; x++ {
			dx := float64(x) - 15.5
			dy := float64(y) - 24.0
			inOpenArch := y >= 19 && ((dx*dx)/(10.5*10.5)+(dy*dy)/(5.5*5.5) < 1.0)
			if inOpenArch {
				continue
			}

			// Inside solid archway framing (lit left edge uses dark marble sel-out 4; bottom jambs use deep velvet 9)
			if x == 0 && y < 23 {
				c.Set(x, y, 4)
			} else if y == 23 {
				c.Set(x, y, 9)
			} else if x == 0 || x == 31 {
				c.Set(x, y, 1)
			} else if x == 1 || x == 27 {
				c.Set(x, y, 10) // Marble inner/outer bright highlight
			} else if x == 2 || x == 28 {
				c.Set(x, y, 2)
			} else if x == 3 || x == 29 {
				c.Set(x, y, 3)
			} else if x == 4 || x == 30 {
				c.Set(x, y, 4)
			} else if y >= 19 {
				// Arch spandrel aged-bronze sel-out inner arch edge & brass corbel trim
				d := math.Sqrt((dx*dx)/(10.5*10.5) + (dy*dy)/(5.5*5.5))
				if d < 1.15 {
					c.Set(x, y, 7)
				} else if d < 1.35 {
					c.Set(x, y, 5)
				} else {
					c.Set(x, y, 6)
				}
			}
		}
	}
	// Crisp dark ink underside along the center arch crown (y=19, x=8..23)
	for x := 8; x <= 23; x++ {
		c.Set(x, 19, 1)
	}
	// Clean dark marble sel-out along vertical crawl opening sides (x=4 and x=27, y=19..22)
	for y := 19; y <= 22; y++ {
		c.Set(4, y, 4)
		c.Set(27, y, 4)
	}
	// Brass rivets along the side piers
	for _, ry := range []int{13, 19} {
		c.Set(2, ry, 5)
		c.Set(29, ry, 5)
	}

	// --- UNMISTAKABLE Gilded Carved Paw-Print Keystone centered in arch crown (x=9..22, y=1..12) ---
	// Ornate brass keystone plaque framing a crisp 10x9 dark-indigo/sapphire recess
	// so every single toe bean and the main paw pad have clean 1px dark separation!
	c.FillRect(9, 1, 14, 12, 1)
	c.FillRect(10, 2, 12, 10, 5) // Bright gilded brass keystone frame
	c.Set(10, 2, 14)
	c.Set(21, 2, 14)
	c.Set(10, 11, 6)
	c.Set(21, 11, 6)
	c.Set(10, 12, 1)
	c.Set(21, 12, 1)
	// Inner deep sapphire-rimmed obsidian plaque (x=11..20, y=3..10)
	c.FillRect(11, 3, 10, 8, 1)
	// Subtle sapphire corner inlays so it feels celestial & royal
	c.Set(11, 3, 15)
	c.Set(20, 3, 15)
	c.Set(11, 10, 15)
	c.Set(20, 10, 15)

	// 4 clearly separated golden cat toe beans (1px dark gap between every toe & above pad!):
	// Far-left toe (x=12, y=6..7)
	c.Set(12, 6, 14)
	c.Set(12, 7, 5)
	// Mid-left toe (x=14, y=4..5)
	c.Set(14, 4, 14)
	c.Set(14, 5, 5)
	// Mid-right toe (x=17, y=4..5)
	c.Set(17, 4, 14)
	c.Set(17, 5, 5)
	// Far-right toe (x=19, y=6..7)
	c.Set(19, 6, 14)
	c.Set(19, 7, 5)

	// Distinct main sculpted cat paw pad below toes (x=14..17, y=7..9, with clean 1px gap at y=6!)
	c.Set(15, 7, 14)
	c.Set(16, 7, 14)
	c.Set(14, 8, 14)
	c.Set(15, 8, 10) // Starlight specular gleam on paw pad
	c.Set(16, 8, 14)
	c.Set(17, 8, 5)
	c.Set(14, 9, 5)
	c.Set(15, 9, 5)
	c.Set(16, 9, 5)
	c.Set(17, 9, 6)

	return c
}

// buildPillar4x4 paints the 32x32 solid carved celestial marble & royal velvet tower pillar (Pal 3).
// Fully opaque 4x4 masonry block with gilded brass bands & sapphire rivets.
func buildPillar4x4() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 32)
	c.Fill(9)

	// --- Top Row (y=0..7): Sculpted Celestial Marble Capital + Gilded Brass Crown ---
	for x := 0; x < 32; x++ {
		c.Set(x, 0, 4) // Hue-shifted dark marble top sel-out
		if x >= 1 && x <= 30 {
			c.Set(x, 1, 10)
			if x > 22 {
				c.Set(x, 1, 2)
			}
			c.Set(x, 2, 2)
			c.Set(x, 3, 3)
			c.Set(x, 4, 5) // Gilded brass band
			if x%4 == 1 {
				c.Set(x, 4, 14)
			}
			c.Set(x, 5, 6)
			c.Set(x, 6, 4)
			c.Set(x, 7, 1)
		} else {
			edgeCol := uint8(1)
			if x == 0 {
				edgeCol = 4 // Lit left edge dark marble sel-out
			}
			for y := 1; y <= 7; y++ {
				c.Set(x, y, edgeCol)
			}
		}
	}

	// --- Middle Two Rows (y=8..23): Fluted Marble Shafts + Royal Velvet Panel + Brass Straps ---
	for y := 8; y <= 23; y++ {
		// Left outer outline & fluted marble column (x=0..6)
		c.Set(0, y, 4) // Lit left edge dark marble sel-out
		c.Set(1, y, 10)
		c.Set(2, y, 2)
		c.Set(3, y, 3)
		c.Set(4, y, 2)
		c.Set(5, y, 4)
		c.Set(6, y, 1)

		// Recessed royal velvet central core (x=7..24) with ashlar seams & sapphire medallion
		for x := 7; x <= 24; x++ {
			col := uint8(9)
			if x == 7 || y == 8 {
				col = 8
			} else if (y-8)%8 == 0 {
				col = 1
			} else if (x+y)%6 == 0 {
				col = 8
			}
			c.Set(x, y, col)
		}

		// Right fluted marble column & outline (x=25..31)
		c.Set(25, y, 1)
		c.Set(26, y, 2)
		c.Set(27, y, 10)
		c.Set(28, y, 2)
		c.Set(29, y, 3)
		c.Set(30, y, 4)
		c.Set(31, y, 1)
	}

	// Horizontal gilded brass strap belt across center of pillar (y=15..16) with sapphire diamond clasp
	for x := 1; x <= 30; x++ {
		c.Set(x, 15, 5)
		c.Set(x, 16, 6)
		if x%6 == 2 {
			c.Set(x, 15, 14)
		}
	}
	// Sapphire diamond emblem centered at (15..16, 15..16)
	c.FillRect(13, 13, 6, 6, 1)
	c.FillRect(14, 14, 4, 4, 5)
	c.FillRect(15, 15, 2, 2, 15)
	c.Set(15, 15, 11)

	// --- Bottom Row (y=24..31): Heavy Stepped Marble Plinth + Aged Bronze Footing ---
	for x := 0; x < 32; x++ {
		c.Set(x, 24, 1)
		if x >= 1 && x <= 30 {
			c.Set(x, 25, 5)
			if x%4 == 2 {
				c.Set(x, 25, 14)
			}
			c.Set(x, 26, 6)
			c.Set(x, 27, 2)
			if x < 12 {
				c.Set(x, 27, 10)
			}
			c.Set(x, 28, 3)
			c.Set(x, 29, 4)
			c.Set(x, 30, 7) // Bronze base edge
			c.Set(x, 31, 1)
		} else {
			edgeCol := uint8(1)
			if x == 0 {
				edgeCol = 4 // Lit left edge dark marble sel-out
			}
			for y := 25; y <= 31; y++ {
				if y == 31 {
					c.Set(x, y, 1)
				} else {
					c.Set(x, y, edgeCol)
				}
			}
		}
	}

	return c
}

// buildHazard2x2 paints the 16x16 spinning golden-brass clockwork gear teeth hazard trim (Pal 3).
// Sharp unmistakable saw-gear silhouette with dark ink outlines and crimson danger hubs!
func buildHazard2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)

	// Draw a prominent sharp-toothed golden-brass hazard saw-gear centered at (7.5, 9.5)
	// plus two flanking half-gears at left/right edges so it tiles aggressively when repeated!
	drawHazardGear := func(cx, cy, rOuter, rInner float64, teeth int) {
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				dx := float64(x) - cx
				dy := float64(y) - cy
				dist := math.Hypot(dx, dy)
				if dist > rOuter+1.1 {
					continue
				}
				ang := math.Atan2(dy, dx)
				// Sharp triangular saw-tooth profile for instant hazard readability!
				tPhase := math.Mod(ang*float64(teeth)/(2.0*math.Pi)+float64(teeth), 1.0)
				toothH := 1.0 - math.Abs(tPhase*2.0-1.0) // 0..1 sharp peak
				radAtAng := rInner + (rOuter-rInner)*toothH

				if dist <= radAtAng {
					light := (-dx*0.6 - dy*0.8) / math.Max(dist, 1.0)
					var col uint8
					switch {
					case dist <= 2.2:
						col = 13 // Warning royal crimson ruby hub!
					case dist <= 3.3:
						col = 1 // Dark hub collar
					case dist > radAtAng-1.3 && light > 0.0:
						col = 14 // Razor-bright starlight tooth tip!
					case light > 0.15:
						col = 5 // Gleaming gilded brass
					case light > -0.35:
						col = 6 // Polished brass mid
					default:
						col = 7 // Aged bronze shadow
					}
					c.Set(x, y, col)
				}
			}
		}
	}

	// Flanking interlocking edge half-gears so adjacent 16x16 hazard tiles mesh menacingly
	drawHazardGear(-0.5, 11.5, 6.2, 3.6, 8)
	drawHazardGear(15.5, 11.5, 6.2, 3.6, 8)
	// Hero central spinning brass saw-gear protruding upward with sharp teeth
	drawHazardGear(7.5, 8.5, 7.6, 4.6, 10)

	// Solid base housing along bottom (y=13..15) so gears feel mounted to floor/ceiling tracks
	for x := 0; x < 16; x++ {
		c.Set(x, 14, 7)
		c.Set(x, 15, 1)
	}
	c.Set(7, 8, 14) // Tiny center specular on ruby hub

	bakeart.AutoSelOut(c, selOutMapBiome5Pal3, 1)
	pruneSelOut(c)
	return c
}

func checkNoBlankTiles(name string, c *bakeart.Canvas) error {
	for ty := 0; ty < c.H/8; ty++ {
		for tx := 0; tx < c.W/8; tx++ {
			nonZero := 0
			for py := 0; py < 8; py++ {
				for px := 0; px < 8; px++ {
					if c.Get(tx*8+px, ty*8+py) != 0 {
						nonZero++
					}
				}
			}
			if nonZero == 0 {
				return fmt.Errorf("%s tile (%d,%d) is completely blank", name, tx, ty)
			}
		}
	}
	return nil
}

func auditProp(name string, c *bakeart.Canvas, checkHoles bool, seamMask uint8) {
	v2 := bakeart.AuditSpriteV2(c, bakeart.SelOutOpts{
		InkIdx:         1,
		MaxBlackExtPct: 35,
		AllowSeamMask:  seamMask,
	})
	a := v2.Hygiene
	s := v2.SelOut
	fmt.Printf("  audit %-12s %dx%d  nonZero=%4d  holes=%d  strays=%d  blackExt=%2d%%  dbl=%d  Y=[%d..%d]\n",
		name, c.W, c.H, a.NonZeroPixels, a.InteriorHoleCount, a.StrayPixelCount, s.BlackExteriorPct, s.ExtBlackDoubleCount, a.MinY, a.MaxY)
	if err := checkNoBlankTiles(name, c); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL: %v\n", err)
		os.Exit(1)
	}
	if a.StrayPixelCount > 0 {
		fmt.Fprintf(os.Stderr, "FAIL: %s has %d stray pixels: %v\n", name, a.StrayPixelCount, a.StrayPixelCoords)
		os.Exit(1)
	}
	if checkHoles && a.InteriorHoleCount > 0 {
		fmt.Fprintf(os.Stderr, "FAIL: %s has %d interior transparency holes: %v\n", name, a.InteriorHoleCount, a.InteriorHoleCoords)
		os.Exit(1)
	}
	if !s.Pass {
		fmt.Fprintf(os.Stderr, "FAIL: %s failed Sel-Out V2 audit: %v\n", name, s.Reasons)
		os.Exit(1)
	}
}

func main() {
	// 1. Validate locked Pal 3 HUD contrast invariants.
	if err := bakeart.VerifyPal3HUDLock(bakeart.Biome5Pal3); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}

	// 2. Build & deduplicate Plane B parallax panorama (<= 308 unique tiles).
	pano := buildPanorama()
	bgMap, bgTiles, uniqueTiles, err := bakeart.DeduplicatePanorama(pano, 308)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: panorama deduplication failed: %v\n", err)
		os.Exit(1)
	}
	// Verify Row 19 uniformity so biome5BgMap[19][0] repeats seamlessly across Rows 19..21.
	horizonID := bgMap[19][0]
	for col := 1; col < 32; col++ {
		if bgMap[19][col] != horizonID {
			fmt.Fprintf(os.Stderr, "FATAL: biome5BgMap[19][%d]=%d != biome5BgMap[19][0]=%d\n", col, bgMap[19][col], horizonID)
			os.Exit(1)
		}
	}
	fmt.Printf("Plane B Panorama: %d unique tiles (%d bytes, budget <= 308 tiles / 9856 bytes), horizon tile ID=%d\n",
		uniqueTiles, len(bgTiles), horizonID)

	// 3. Build 4-frame 4x3 animated cosmic nebula sea (1536 bytes).
	waterAnim := buildWaterAnim()
	if len(waterAnim) != 1536 {
		fmt.Fprintf(os.Stderr, "FATAL: biome5WaterAnim len=%d, want 1536\n", len(waterAnim))
		os.Exit(1)
	}
	fmt.Printf("Animated Nebula Sea: %d bytes (4 frames x 4x3 tiles)\n", len(waterAnim))

	// 4. Build Plane A Foreground tileset (130 tiles = 4160 bytes).
	ground := buildGround16x6()
	bridge := buildBridge2x2()
	ledge := buildLedge3x2()
	decorA := buildDecorA2x1()
	decorB := buildDecorB2x2()
	decorC := buildDecorC2x1()
	shrine := buildShrine4x4()

	fmt.Println("Auditing Plane A foreground pieces:")
	auditProp("ground16x6", ground, true, bakeart.SeamLeft|bakeart.SeamRight|bakeart.SeamBottom)
	auditProp("bridge2x2", bridge, true, bakeart.SeamLeft|bakeart.SeamRight)
	auditProp("ledge3x2", ledge, true, 0)
	auditProp("decorA2x1", decorA, true, bakeart.SeamBottom)
	auditProp("decorB2x2", decorB, true, bakeart.SeamBottom)
	auditProp("decorC2x1", decorC, false, bakeart.SeamLeft|bakeart.SeamRight|bakeart.SeamBottom) // Balustrade has intentional open filigree windows
	auditProp("shrine4x4", shrine, true, bakeart.SeamBottom)

	fgTiles := make([]byte, 0, 130*32)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(ground)...) // 96 tiles (321..416)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(bridge)...) //  4 tiles (417..420)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(ledge)...)  //  6 tiles (421..426)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(decorA)...) //  2 tiles (427..428)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(decorB)...) //  4 tiles (429..432)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(decorC)...) //  2 tiles (433..434)
	fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(shrine)...) // 16 tiles (435..450)
	if len(fgTiles) != 4160 {
		fmt.Fprintf(os.Stderr, "FATAL: biome5FgTiles len=%d, want 4160\n", len(fgTiles))
		os.Exit(1)
	}
	fmt.Printf("Plane A Foreground Tiles: %d tiles (%d bytes)\n", len(fgTiles)/32, len(fgTiles))

	// 5. Build Biome 5 Extra FG tileset (32 tiles = 1024 bytes, VRAM 801..832).
	tunnel := buildTunnel4x3()
	pillar := buildPillar4x4()
	hazard := buildHazard2x2()

	fmt.Println("Auditing Biome 5 extra pieces:")
	auditProp("tunnel4x3", tunnel, true, bakeart.SeamLeft|bakeart.SeamRight)
	auditProp("pillar4x4", pillar, true, bakeart.SeamBottom)
	auditProp("hazard2x2", hazard, true, bakeart.SeamLeft|bakeart.SeamRight|bakeart.SeamBottom)

	extraTiles := make([]byte, 0, 32*32)
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(tunnel)...) // 12 tiles (801..812)
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(pillar)...) // 16 tiles (813..828)
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(hazard)...) //  4 tiles (829..832)
	if len(extraTiles) != 1024 {
		fmt.Fprintf(os.Stderr, "FATAL: biome5ExtraTiles len=%d, want 1024\n", len(extraTiles))
		os.Exit(1)
	}
	fmt.Printf("Plane A Extra Tiles: %d tiles (%d bytes)\n", len(extraTiles)/32, len(extraTiles))

	// 6. Emit examples/chibitenshi/art_biome5.go (Strict Hardware Go).
	var sb strings.Builder
	sb.WriteString(bakeart.ApacheHeader)
	sb.WriteString("\npackage main\n\n")
	sb.WriteString("// Stage 5 (STARLIT CLOCKTOWER) 16-bit Mega Drive biome art assets.\n")
	sb.WriteString("// Code generated by examples/chibitenshi/tools/bake_biome5; DO NOT EDIT.\n\n")
	sb.WriteString(bakeart.FormatGoPalette("biome5Pal0", bakeart.Biome5Pal0))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoPalette("biome5Pal3", bakeart.Biome5Pal3))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoBgMap("biome5BgMap", bgMap))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome5BgTiles", bgTiles))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome5WaterAnim", waterAnim))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome5FgTiles", fgTiles))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome5ExtraTiles", extraTiles))

	goOutPath := filepath.Join("examples", "chibitenshi", "art_biome5.go")
	if err := os.WriteFile(goOutPath, []byte(sb.String()), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: write %s: %v\n", goOutPath, err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s\n", goOutPath)

	// 7. Render mandatory 4-section QA contact sheet.
	qaImg := bakeart.RenderBiomeQASheet(
		fmt.Sprintf("STAGE 5: STARLIT CLOCKTOWER (%d/308 BG TILES)", uniqueTiles),
		bakeart.Biome5Pal0,
		bakeart.Biome5Pal3,
		bgMap,
		bgTiles,
		waterAnim,
		fgTiles,
		extraTiles,
	)
	qaOutPath := filepath.Join("build", "qa", "biome5_qa.png")
	if err := bakeart.SavePNG(qaOutPath, qaImg); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: save %s: %v\n", qaOutPath, err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s\n", qaOutPath)
}
