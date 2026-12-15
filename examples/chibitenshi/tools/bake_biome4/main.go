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

// Command bake_biome4 generates Stage 4 (Crystal Aurora Caverns) 4bpp Sega Mega Drive
// art assets (examples/chibitenshi/art_biome4.go) and its 4x QA contact sheet
// (build/qa/biome4_qa.png).
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

// Ordered 4x4 Bayer matrix (0..15) for authentic 16-bit Mega Drive gradients.
var bayer4x4 = [4][4]int{
	{0, 8, 2, 10},
	{12, 4, 14, 6},
	{3, 11, 1, 9},
	{15, 7, 13, 5},
}

func bayerVal(x, y int) int {
	return bayer4x4[((y%4)+4)%4][((x%4)+4)%4]
}

func wrapX(x, w int) int {
	r := x % w
	if r < 0 {
		r += w
	}
	return r
}

func setWrapped(c *bakeart.Canvas, x, y int, col uint8) {
	if y < 0 || y >= c.H {
		return
	}
	c.Set(wrapX(x, c.W), y, col)
}

// buildPanorama crafts the 256x160 (32x20 tile) Stage 4 Plane B parallax panorama.
// All strips wrap 100% seamlessly horizontally across col 31|0 and match cleanly
// across parallax strip boundaries (rows 0..5, 6..9, 10..13, 14..17, 18..19).
func buildPanorama() *bakeart.Canvas {
	c := bakeart.NewCanvas(256, 160)
	const W = 256

	// =========================================================================
	// STRIP 0 (Rows 0..5, y = 0..47):
	// Midnight navy cavern sky, organic scalloped stalactite vault (128px period),
	// and crisp distant starlight glints. Bottom y=44..47 settles cleanly to index 1.
	// =========================================================================
	for y := 0; y < 48; y++ {
		for x := 0; x < W; x++ {
			c.Set(x, y, 1)
		}
	}

	// Organic scalloped cavern vault ceiling with varied stalactite clusters (128px period).
	for x := 0; x < W; x++ {
		xp := x % 128
		ang := 2.0 * math.Pi * float64(xp) / 128.0
		// Broad sweeping cathedral vault arch + secondary rocky undulation.
		arch := 5.5 + 4.5*math.Cos(ang) + 2.2*math.Cos(2*ang+0.6)
		teeth := [][3]float64{
			{5, 4.2, 13.5},
			{14, 2.8, 7.5},
			{25, 3.4, 9.5},
			{42, 2.2, 5.0},
			{58, 3.0, 7.0},
			{74, 2.4, 5.5},
			{92, 3.8, 11.0},
			{103, 2.6, 6.8},
			{116, 4.0, 12.0},
		}
		tooth := 0.0
		for _, t := range teeth {
			d := math.Abs(float64(xp) - t[0])
			if d > 64 {
				d = 128 - d
			}
			if d < t[1] {
				h := t[2] * (1.0 - d/t[1])
				if h > tooth {
					tooth = h
				}
			}
		}
		ceilY := int(math.Round(arch + tooth))
		for y := 0; y <= ceilY && y < 32; y++ {
			dist := ceilY - y
			var col uint8
			switch {
			case dist == 0:
				col = 10 // Far stalactite atmospheric indigo rim
			case dist == 1:
				if bayerVal(x, y) < 8 {
					col = 10
				} else {
					col = 15 // Obsidian vault core
				}
			case dist <= 4 && ((xp+12)&31 < 3):
				col = 10 // Subtle faceted ceiling rib (32px period divides 128 & 256 cleanly)
			default:
				col = 15
			}
			c.Set(x, y, col)
		}
		// Faint glacial rim glint on the longest stalactite tips.
		if (xp == 5 || xp == 92 || xp == 116) && ceilY > 12 && ceilY < 32 {
			c.Set(x, ceilY, 9)
			c.Set(x, ceilY-1, 8)
		}
	}

	// Sparse starlight glints in calm midnight cavern sky (rows 3..5).
	stars := [][3]int{
		{20, 29, 1}, {52, 34, 0}, {82, 27, 0}, {110, 39, 1},
		{146, 31, 0}, {178, 37, 1}, {210, 28, 0}, {240, 36, 0},
	}
	for _, st := range stars {
		sx, sy := st[0], st[1]
		c.Set(sx, sy, 11)
		if st[2] == 1 {
			setWrapped(c, sx-1, sy, 9)
			setWrapped(c, sx+1, sy, 9)
			c.Set(sx, sy-1, 9)
			c.Set(sx, sy+1, 9)
		}
	}

	// =========================================================================
	// STRIP 1 (Rows 6..9, y = 48..79):
	// Flowing translucent cyan-mint & magenta-violet aurora curtains (full 256px
	// sweep with soft vertical shimmer rays). Calm low-contrast blend so foreground
	// sprites pop! Top y=48 matches index 1; bottom y=79 settles to index 2.
	// =========================================================================
	for y := 48; y < 80; y++ {
		for x := 0; x < W; x++ {
			// Smooth midnight navy (1) -> deep arctic indigo (2) backdrop.
			var sky uint8 = 1
			if y >= 77 {
				sky = 2
			} else if y >= 70 {
				t := (y - 70) * 2
				if bayerVal(x, y) < t {
					sky = 2
				}
			}

			// Full 256px sweeping aurora curves (exact modulo-256 periodicity).
			p1 := 2.0 * math.Pi * float64(x) / 256.0
			p2 := 4.0 * math.Pi * float64(x) / 256.0
			p3 := 6.0 * math.Pi * float64(x) / 256.0

			// Ribbon A: Graceful sweeping cyan-mint curtain with gentle fold amplitude.
			ribbonAY := 69.0 + 4.5*math.Sin(p1+0.3) + 2.4*math.Sin(p2-0.8) + 1.0*math.Cos(p3+0.5)
			// Curtain intensity modulates softly along x so the ribbon breathes and fades naturally!
			envA := 0.72 + 0.28*math.Sin(p1-0.4)

			// Ribbon B: Translucent magenta-violet upper veil curling in counter-phase.
			ribbonBY := 60.5 + 3.8*math.Sin(p1+2.5) + 2.2*math.Cos(p2+0.4)
			envB := 0.65 + 0.35*math.Cos(p1+1.1)

			// Soft vertical aurora ray shimmer (gentle vertical column modulation).
			ray := 0.5 + 0.5*math.Sin(2.0*math.Pi*float64(x)/16.0+0.8*math.Sin(p2))
			rayHeight := 3.5 * ray

			col := sky

			// Upper magenta-violet veil rising gently upward from ribbonBY.
			dyB := ribbonBY - float64(y)
			maxHB := (7.5 + rayHeight) * envB
			if dyB >= -1.2 && dyB <= maxHB {
				norm := dyB / maxHB
				switch {
				case dyB >= -0.4 && dyB <= 1.4 && envB > 0.55:
					if bayerVal(x, y) < 12 {
						col = 6 // Luminous magenta-violet fold
					} else {
						col = 7
					}
				case norm < 0.48:
					if bayerVal(x, y) < 12 {
						col = 7 // Deep amethyst aurora veil
					}
				default:
					fade := int(math.Round((1.0 - norm) * 14.0))
					if bayerVal(x, y) < fade {
						col = 7
					}
				}
			}

			// Primary cyan-mint aurora curtain rising upward from ribbonAY.
			dyA := ribbonAY - float64(y)
			maxHA := (11.0 + rayHeight*1.1) * envA
			if dyA >= -1.5 && dyA <= maxHA {
				norm := dyA / maxHA
				switch {
				case dyA >= -0.3 && dyA <= 1.2:
					if envA > 0.68 || bayerVal(x, y) < 8 {
						col = 4 // Delicate cyan-mint lower aurora crest
					} else {
						col = 5
					}
				case dyA > 1.2 && dyA <= 3.6:
					if bayerVal(x, y) < 6 {
						col = 4
					} else {
						col = 5
					}
				case norm < 0.62:
					if bayerVal(x, y) < 12 {
						col = 5 // Serene translucent teal aurora mid veil
					}
				default:
					fade := int(math.Round((1.0 - norm) * 14.0))
					if bayerVal(x, y) < fade {
						if col == sky && dyA > 7.5 && bayerVal(x+1, y) < 6 {
							col = 6 // Delicate violet-tip shimmer
						} else {
							col = 5
						}
					}
				}
				// Soft bottom diffusion below the bright edge.
				if dyA < -0.3 {
					if bayerVal(x, y) < 6 {
						col = 5
					}
				}
			}

			if y == 48 {
				col = 1
			} else if y == 79 {
				col = 2
			}
			c.Set(x, y, col)
		}
	}

	// =========================================================================
	// STRIP 2 (Rows 10..13, y = 80..111):
	// Distant faceted ice & lavender crystal mountain spire clusters (varied
	// heights with calm open misty valleys between clusters — NOT picket-fence!).
	// Periodic mod 128; top y=80 matches index 2, bottom y=110..111 settles to index 3.
	// =========================================================================
	for y := 80; y < 112; y++ {
		for x := 0; x < W; x++ {
			col := uint8(2)
			if y >= 99 {
				col = 3
			} else if y >= 89 {
				t := int(math.Round(float64(y-89) * 1.6))
				if bayerVal(x, y) < t {
					col = 3
				}
			}
			c.Set(x, y, col)
		}
	}

	// Asymmetric mountain-like crystal spire clusters (2 grand clusters per 128px separated by misty gaps).
	type farSpire struct {
		cx, tipY, halfW int
		lean            float64
		lavender        bool
	}
	clusters := []farSpire{
		// Cluster 1 (tall majestic ice & lavender cluster around x=26)
		{14, 95, 7, -0.18, false},
		{24, 83, 10, 0.0, false},
		{35, 89, 8, 0.14, true},
		{44, 97, 6, 0.22, false},
		// Wide calm misty valley x=52..74 (lets horizon breathe!)
		{62, 102, 8, 0.0, false},
		// Cluster 2 (twin lavender cathedral peaks around x=96)
		{82, 94, 7, -0.15, true},
		{93, 85, 11, -0.04, true},
		{105, 88, 9, 0.12, false},
		{115, 96, 6, 0.20, false},
	}
	for rep := 0; rep < 2; rep++ {
		ox := rep * 128
		for _, sp := range clusters {
			baseY := 110
			h := baseY - sp.tipY
			if h <= 0 {
				continue
			}
			for y := sp.tipY; y <= baseY; y++ {
				t := float64(y-sp.tipY) / float64(h)
				cx := float64(ox+sp.cx) + sp.lean*float64(baseY-y)
				// Pointed hexagonal prism taper (crisp peak, gently widening body).
				var hw float64
				if t < 0.30 {
					hw = float64(sp.halfW) * (t / 0.30) * 0.78
				} else {
					hw = float64(sp.halfW) * (0.78 + 0.22*((t-0.30)/0.70))
				}
				ihw := int(math.Round(hw))
				icx := int(math.Round(cx))
				ridge := -int(math.Round(hw * 0.15)) // lit facet on left, shaded on right
				for dx := -ihw; dx <= ihw; dx++ {
					var col uint8
					if sp.lavender {
						switch {
						case dx == -ihw && t < 0.55:
							col = 12 // Crisp 1px lavender rim catchlight
						case dx < ridge:
							col = 7 // Calm atmospheric amethyst lit facet
							if t < 0.35 && bayerVal(icx+dx, y) < 5 {
								col = 12
							}
						case dx == ridge:
							col = 9 // Soft glacial center ridge
						case dx <= ihw/2:
							col = 9
						default:
							col = 10
						}
					} else {
						switch {
						case dx == -ihw && t < 0.60:
							col = 8 // Crisp 1px glacial rim catchlight
						case dx < ridge:
							col = 9 // Calm atmospheric ice lit facet
							if t < 0.35 && bayerVal(icx+dx, y) < 5 {
								col = 8
							}
						case dx == ridge:
							col = 8
						case dx <= ihw/2:
							col = 9
						default:
							col = 10
						}
					}
					// Atmospheric mist dissolve into index 3 near base y=104..110.
					if y >= 104 {
						fade := (y - 103) * 3
						if bayerVal(icx+dx, y) < fade {
							col = 3
						}
					}
					setWrapped(c, icx+dx, y, col)
				}
			}
			// Delicate starlight apex gleam on tallest peaks.
			if sp.tipY <= 89 {
				tipX := int(math.Round(float64(ox+sp.cx) + sp.lean*float64(baseY-sp.tipY)))
				setWrapped(c, tipX, sp.tipY, 11)
			}
		}
	}
	for y := 110; y < 112; y++ {
		for x := 0; x < W; x++ {
			c.Set(x, y, 3)
		}
	}

	// =========================================================================
	// STRIP 3 (Rows 14..17, y = 112..143):
	// Mid-distant glowing amethyst crystal cathedral arches & natural cavern ridges.
	// Wide organic 128px-period composition (one sweeping grand cathedral arch +
	// natural stepped crystal cavern buttresses) in calm deep hues (10, 7, 9, 12)
	// so Paprika and cyan/pink enemies read effortlessly!
	// =========================================================================
	for y := 112; y < 144; y++ {
		for x := 0; x < W; x++ {
			col := uint8(3)
			if y >= 123 {
				col = 2
			} else if y >= 116 {
				if bayerVal(x, y) < (y-116)*2 {
					col = 2
				}
			}
			c.Set(x, y, col)
		}
	}

	// Soft distant cavern silhouette seen through the open cathedral archways.
	for x := 0; x < W; x++ {
		phase := 2.0 * math.Pi * float64(x%128) / 128.0
		ridgeY := int(math.Round(129.0 + 4.0*math.Sin(phase+1.1) + 2.2*math.Cos(2*phase-0.4)))
		for y := ridgeY; y < 144; y++ {
			col := uint8(10)
			if y == ridgeY {
				col = 9
			} else if y <= ridgeY+2 {
				col = 7
			}
			c.Set(x, y, col)
		}
	}

	// Grand Crystal Cathedral Arches (128px period: one grand wide gothic arch spanning
	// x=16..76, faceted crystal buttress x=0..16, smaller sanctuary grotto arch x=92..116).
	for x := 0; x < W; x++ {
		xp := x % 128
		// Natural crystalline cavern roof/arch profile across 128px.
		ang := 2.0 * math.Pi * float64(xp) / 128.0
		ridgeTop := int(math.Round(117.5 - 3.2*math.Cos(ang) - 1.8*math.Cos(2*ang+0.7)))

		// Two asymmetric gothic arch openings carved cleanly into the amethyst ridge.
		openTop := 144
		// Grand Cathedral Arch centered at xp = 46 (half-width 24).
		if xp >= 22 && xp <= 70 {
			d := math.Abs(float64(xp-46)) / 24.0
			openTop = 121 + int(math.Round(16.0*math.Pow(d, 1.8)))
		}
		// Secondary Crystal Grotto Arch centered at xp = 104 (half-width 13).
		if xp >= 91 && xp <= 117 {
			d := math.Abs(float64(xp-104)) / 13.0
			openTop = 125 + int(math.Round(12.0*math.Pow(d, 1.7)))
		}

		for y := ridgeTop; y < 144; y++ {
			if y >= openTop && y < 141 {
				continue // open glowing cavern archway!
			}
			var col uint8
			switch {
			case y >= 141:
				col = 10 // Calm uniform indigo base feeding Strip 4
			case y == ridgeTop:
				col = 9 // Subtle frosted top silhouette rim
			case y == ridgeTop+1:
				if (xp+4)&15 < 6 {
					col = 12 // Delicate aurora bounce-light along select crystal facets (16px period divides 128 & 256)
				} else {
					col = 7
				}
			case y == openTop-1:
				col = 8 // Crisp icy arch intrados gleam
			case y == openTop-2:
				col = 12 // Soft lavender inner arch rib
			default:
				// Calm 2-step cel-shaded amethyst & indigo crystal masonry (low contrast so sprites pop!).
				col = 10
				// Vertical crystal column flutes on the solid buttresses (xp around 8 and 80).
				if (xp >= 4 && xp <= 14) || (xp >= 76 && xp <= 86) {
					local := xp % 12
					switch {
					case local == 5:
						col = 12 // Delicate 1px lit crystal rib catchlight
					case local == 6:
						col = 6 // Soft amethyst mid flute
					case local == 4 || local == 7:
						col = 7 // Deep amethyst bevel
					default:
						col = 10
					}
				} else if (xp >= 15 && xp <= 45) || (xp >= 87 && xp <= 103) {
					// Clean broad 2-step cel-shaded left-facing arch spandrel (no noisy diagonal stripes).
					if y < ridgeTop+5 || (xp+y)%16 < 3 {
						col = 7
					}
				}
			}
			c.Set(x, y, col)
		}
	}
	// Clean uniform row at y=143 (index 10) for invisible Strip 3 -> Strip 4 glide.
	for x := 0; x < W; x++ {
		c.Set(x, 143, 10)
	}

	// =========================================================================
	// STRIP 4 (Rows 18..19, y = 144..159):
	// Near organic crystal stalagmite ridge tapering smoothly into a CALM,
	// uniform dark obsidian/navy horizon shoreline on row 19 (biome4BgMap[19][0])
	// that tiles seamlessly across rows 19..21 down to the glacial pool!
	// =========================================================================
	for y := 144; y < 152; y++ {
		for x := 0; x < W; x++ {
			c.Set(x, y, 10)
		}
	}

	// Varied near crystal stalagmite clusters (128px period, natural irregular spacing).
	type nearSpike struct {
		cx, tipY, halfW int
		icy             bool
	}
	nearClusters := []nearSpike{
		{8, 145, 7, false},
		{18, 148, 5, true},
		{34, 149, 8, false},
		{52, 144, 6, true},
		{62, 147, 5, false},
		{74, 149, 9, false},
		{96, 145, 7, false},
		{108, 147, 6, true},
		{120, 149, 6, false},
	}
	for rep := 0; rep < 2; rep++ {
		ox := rep * 128
		for _, st := range nearClusters {
			baseY := 151
			h := baseY - st.tipY
			if h < 1 {
				h = 1
			}
			for y := st.tipY; y <= baseY; y++ {
				t := float64(y-st.tipY) / float64(h)
				hw := int(math.Round(float64(st.halfW) * (0.2 + 0.8*t)))
				for dx := -hw; dx <= hw; dx++ {
					var col uint8
					if st.icy {
						if dx == -hw {
							col = 8
						} else if dx < 0 {
							col = 9
						} else {
							col = 15
						}
					} else {
						if dx == -hw {
							col = 12
						} else if dx < 0 {
							col = 7
						} else {
							col = 15
						}
					}
					if y == st.tipY && dx == 0 {
						col = 8
					}
					setWrapped(c, ox+st.cx+dx, y, col)
				}
			}
		}
	}
	// Smooth dark crystalline bank along bottom of row 18 (y=150..151) joining row 19 cleanly.
	for x := 0; x < W; x++ {
		if c.Get(x, 150) == 10 {
			c.Set(x, 150, 15)
		}
		if c.Get(x, 151) == 10 || c.Get(x, 151) == 7 {
			c.Set(x, 151, 15)
		}
	}

	// Row 19 (y = 152..159): 100% uniform 8x8 repeatable calm dark glacial cavern shore tile!
	// Soft deep midnight navy (1) & obsidian (15) with subtle calm horizontal water-edge sheen (2)
	// so rows 19, 20, and 21 feel serene and flow effortlessly into the glacial pool on rows 22..27.
	horizonTile := [8]string{
		"111F111F",
		"11111111",
		"12111121",
		"11111111",
		"F111F111",
		"11111111",
		"11211111",
		"11111111",
	}
	for tx := 0; tx < 32; tx++ {
		for ry := 0; ry < 8; ry++ {
			for rx := 0; rx < 8; rx++ {
				var col uint8 = 1
				switch horizonTile[ry][rx] {
				case 'F':
					col = 15
				case '2':
					col = 2
				case '1':
					col = 1
				}
				c.Set(tx*8+rx, 152+ry, col)
			}
		}
	}

	return c
}

// buildWaterAnim crafts the 4-frame 4x3 (32x24) animated glacial crystal pool.
// Pure horizontal 16-bit Mega Drive water ripples (no diagonal stripes!), tiling
// 100% seamlessly horizontally (mod 32) AND vertically (mod 24) across all 4 frames.
func buildWaterAnim() []byte {
	out := make([]byte, 0, 4*12*32)
	const W, H = 32, 24

	// Calm horizontal row-band rhythm (wraps seamlessly from y=23 -> y=0):
	// alternating deep midnight navy (1), deep arctic indigo (2), and glacial blue (13).
	rowBase := [24]uint8{
		1, 1, 2, 2, 13, 2, 2, 1,
		1, 2, 13, 13, 2, 2, 1, 1,
		2, 2, 13, 2, 1, 1, 2, 2,
	}

	// Horizontal staggered wave ribbons drifting smoothly +8px per frame (4 * 8 = 32px exact loop).
	type hBar struct {
		x, y, length int
		col          uint8
		speed        int // +1 or -1 multiplier on 8px frame shift
		sparkle      bool
	}
	bars := []hBar{
		// Row band 0 (y = 0..7)
		{2, 1, 9, 2, 1, false},
		{18, 2, 10, 13, 1, false},
		{5, 3, 11, 13, 1, false},
		{7, 4, 7, 5, 1, false}, // Teal aurora water shimmer
		{9, 4, 2, 14, 1, true}, // Refined icy cyan specular crest
		{22, 5, 8, 5, 1, false},
		{14, 6, 6, 13, -1, false},

		// Row band 1 (y = 8..15)
		{16, 9, 10, 13, 1, false},
		{1, 10, 12, 13, 1, false},
		{18, 10, 7, 5, 1, false},
		{20, 10, 2, 14, 1, true},
		{4, 11, 8, 5, 1, false},
		{6, 11, 3, 14, 1, false},
		{24, 12, 6, 7, -1, false}, // Soft amethyst aurora reflection
		{11, 13, 9, 13, 1, false},

		// Row band 2 (y = 16..23)
		{8, 17, 11, 13, 1, false},
		{24, 18, 8, 5, 1, false},
		{26, 18, 2, 14, 1, true},
		{10, 19, 7, 5, 1, false},
		{12, 19, 2, 14, 1, false},
		{1, 20, 6, 2, -1, false},
		{19, 21, 7, 2, 1, false},
		{5, 22, 9, 13, 1, false},
		{22, 23, 6, 7, -1, false},
	}

	for f := 0; f < 4; f++ {
		c := bakeart.NewCanvas(W, H)

		// Fill horizontal base gradient with gentle horizontal wave edge modulation.
		for y := 0; y < H; y++ {
			base := rowBase[y]
			next := rowBase[(y+1)%H]
			for x := 0; x < W; x++ {
				sx := wrapX(x-f*8, W)
				col := base
				if base != next && ((sx+y*5)%8 < 3) && (y%2 == 0) {
					col = next
				}
				c.Set(x, y, col)
			}
		}

		// Stamp horizontal staggered aurora-lit ripples.
		for idx, b := range bars {
			shift := f * 8 * b.speed
			rx := wrapX(b.x+shift, W)
			for i := 0; i < b.length; i++ {
				setWrapped(c, rx+i, b.y, b.col)
			}
			// Gentle twinkling starlight dot on alternating frames.
			if b.sparkle && (idx+f)%2 == 0 {
				setWrapped(c, rx+b.length/2, b.y, 11)
			}
		}

		out = append(out, bakeart.EncodePlaneRowMajor(c)...)
	}
	return out
}

// buildGround16x6 crafts the 128x48 (16x6 tiles, VRAM 321..416) Stage 4 Plane A ground.
// 100% seamless across col 15|0: overhanging frosted glacial ice top with icicles &
// bioluminescent aurora moss tufts above diagonal faceted basalt & amethyst crystal strata.
func buildGround16x6() *bakeart.Canvas {
	const W, H = 128, 48
	c := bakeart.NewCanvas(W, H)

	// 1. Diagonal frosted basalt & deep amethyst cavern strata (100% periodic mod 128).
	for y := 6; y < H; y++ {
		for x := 0; x < W; x++ {
			// Organic diagonal geological striations inspired by classic Mega Drive rockwork.
			wave := int(math.Round(2.0 * math.Sin(2*math.Pi*float64(x)/64.0)))
			strata := wrapX(x*2+y*3+wave, 32)
			var col uint8
			switch {
			case strata == 0 || strata == 16:
				col = 1 // Crisp diagonal rock fracture
			case strata >= 1 && strata <= 4:
				col = 8 // Frosted basalt lit facet
			case strata >= 17 && strata <= 19:
				col = 8
			case strata >= 12 && strata <= 15:
				col = 7 // Deep amethyst cavern shadow
			default:
				if (x+y)%5 == 0 {
					col = 7
				} else {
					col = 9
				}
			}

			// Interlocking angular basalt boulders along mid/lower rows (mod 64 period, varied widths).
			if y >= 19 {
				by := y - 19
				row := by / 14
				ly := by % 14
				// Offset alternate boulder courses by 21px with gentle organic bevels.
				bx := wrapX(x+row*21+int(math.Round(1.5*math.Sin(2*math.Pi*float64(x)/32.0))), 32)
				if ly == 0 || bx == 0 {
					col = 1
				} else if ly == 1 && bx > 1 && bx < 29 {
					col = 8
				} else if ly == 2 && bx <= 3 {
					col = 8
				} else if ly == 13 || bx == 31 {
					col = 7
				}
			} else if y < 12 {
				// Deep overhanging shadow beneath the frosted glacial ice lip.
				if (x+y)%3 == 0 {
					col = 7
				} else {
					col = 9
				}
			}

			// Sweeping diagonal luminous amethyst crystal veins (exact mod 128).
			vx := float64(x)
			vy := float64(y)
			vein := math.Sin(2*math.Pi*(vx+vy*1.4)/64.0) + 0.30*math.Cos(4*math.Pi*vx/128.0)
			if y >= 13 && vein > 0.76 {
				if vein > 1.05 {
					col = 5 // Luminous amethyst highlight
				} else if vein > 0.89 {
					col = 6 // Amethyst crystal mid
				} else {
					col = 7 // Deep amethyst bevel
				}
			}
			c.Set(x, y, col)
		}
	}

	// 2. Faceted hexagonal amethyst & magenta crystal clusters embedded in the strata.
	type rockGem struct {
		cx, cy, rx, ry int
		magenta        bool
	}
	gems := []rockGem{
		{15, 25, 6, 5, false},
		{46, 35, 7, 5, true},
		{79, 23, 6, 6, false},
		{110, 33, 7, 5, false},
		{31, 42, 5, 4, false},
		{95, 43, 6, 4, true},
	}
	for _, g := range gems {
		for dy := -g.ry - 1; dy <= g.ry+1; dy++ {
			for dx := -g.rx - 1; dx <= g.rx+1; dx++ {
				d := math.Abs(float64(dx))/float64(g.rx) + math.Abs(float64(dy))/float64(g.ry)
				yy := g.cy + dy
				if yy < 11 || yy >= H {
					continue
				}
				if d <= 1.25 && d > 1.0 {
					if dx+dy < 0 {
						setWrapped(c, g.cx+dx, yy, 7) // Dark amethyst top-left sel-out
					} else {
						setWrapped(c, g.cx+dx, yy, 1) // Deep ink bottom-right bevel
					}
				} else if d <= 1.0 {
					var col uint8
					if g.magenta {
						if dx <= -1 && dy <= 0 {
							col = 13
						} else if dx+dy <= 1 {
							col = 5
						} else {
							col = 6
						}
					} else {
						if dx < 0 && dy <= 0 {
							col = 5
						} else if dx == 0 && dy < 0 {
							col = 15
						} else if dx <= 1 {
							col = 6
						} else {
							col = 7
						}
					}
					setWrapped(c, g.cx+dx, yy, col)
				}
			}
		}
		setWrapped(c, g.cx-1, g.cy-1, 15)
		setWrapped(c, g.cx-2, g.cy-1, 10)
	}

	// 3. Crisp overhanging frosted glacial ice top (y = 0..8) with icicle drips down to y = 14.
	for x := 0; x < W; x++ {
		phase := 2 * math.Pi * float64(x) / 128.0
		crustBot := 6.8 + 1.4*math.Sin(4*phase) + 0.9*math.Cos(8*phase+0.6)
		icicles := [][3]float64{
			{8, 2.5, 5.2},
			{24, 2.0, 3.8},
			{42, 2.8, 6.0},
			{60, 2.0, 4.0},
			{76, 2.6, 5.5},
			{96, 2.2, 4.2},
			{114, 2.7, 5.5},
		}
		drip := 0.0
		for _, ic := range icicles {
			d := math.Abs(float64(x) - ic[0])
			if d > 64 {
				d = 128 - d
			}
			if d < ic[1] {
				h := ic[2] * (1.0 - d/ic[1])
				if h > drip {
					drip = h
				}
			}
		}
		botY := int(math.Round(crustBot + drip))

		if x%8 >= 2 && x%8 <= 4 {
			c.Set(x, 0, 4) // Dark glacial sel-out above snow-ice specular gleam
		} else {
			c.Set(x, 0, 1) // Crisp walkable top ink outline
		}
		for y := 1; y <= botY && y < 16; y++ {
			distBot := botY - y
			var col uint8
			switch {
			case distBot == 0:
				col = 1
			case y == 1:
				if x%8 >= 2 && x%8 <= 4 {
					col = 10 // Bright snow-ice specular gleam
				} else {
					col = 2
				}
			case y == 2:
				if x%16 == 3 {
					col = 10
				} else {
					col = 2
				}
			case y <= 4 && distBot >= 2:
				if (x+y)%5 == 0 {
					col = 3
				} else {
					col = 2
				}
			case distBot == 1:
				col = 4
			default:
				if drip > 1.5 && distBot == 2 {
					col = 2
				} else {
					col = 3
				}
			}
			c.Set(x, y, col)
		}
		if botY+1 < H {
			c.Set(x, botY+1, 1)
		}
	}

	// 4. Bioluminescent aurora moss tufts (14) tucked along the ice crest & overhangs.
	mossSpots := []int{16, 36, 54, 86, 104, 122}
	for _, mx := range mossSpots {
		setWrapped(c, mx-2, 2, 14)
		setWrapped(c, mx-1, 1, 14)
		setWrapped(c, mx, 1, 14)
		setWrapped(c, mx+1, 1, 14)
		setWrapped(c, mx+1, 2, 14)
		setWrapped(c, mx, 2, 15) // glowing moss spore
	}

	return c
}

// buildBridge2x2 crafts the 16x16 (2x2 tiles, VRAM 417..420) luminous magenta prism light-bridge.
func buildBridge2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)
	rows := [16]string{
		"4444777777774444",
		"4A27AAADDDAAA721",
		"4237DDDFADDDD731",
		"4357D55FF55DD751",
		"1567556556555761",
		"1671667667666171",
		"1111111111111111",
		"7561........7651",
		"7671........7761",
		".7D61......76D1.",
		"..751......751..",
		"..761......761..",
		"...1........1...",
		"................",
		"................",
		"................",
	}
	stampASCII(c, 0, 0, rows[:])
	return c
}

// buildLedge3x2 crafts the 24x16 (3x2 tiles, VRAM 421..426) frosted glacial ice & amethyst floating shelf.
// Middle column (x=8..15) tiles 100% seamlessly with itself AND flows smoothly into left/right caps.
func buildLedge3x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(24, 16)
	rows := [16]string{
		"..44444444444444444444..",
		".4AA22E2AA2222A22E22AA4.",
		"4A22222222222222222222A1",
		"422322223222322222232221",
		"433343333333433333433331",
		"144444444444444444444441",
		".1111111111111111111111.",
		"..75566755667756766551..",
		"..75667175667756176651..",
		"...7671.76717671.7761...",
		"...771...771.771..771...",
		"....1.....1...1....1....",
		"........................",
		"........................",
		"........................",
		"........................",
	}
	stampASCII(c, 0, 0, rows[:])
	return c
}

// buildDecorA2x1 crafts the 16x8 (2x1 tiles, VRAM 427..428) sparkling mini crystal cluster with aurora moss.
func buildDecorA2x1() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 8)
	rows := [8]string{
		"......77........",
		".....7F51...44..",
		"..77.75D1..4A21.",
		".7E517561.4231..",
		".75617D6144341..",
		"7E5617671E234E1.",
		"9EE677671EE3EE1.",
		"1111111111111111",
	}
	stampASCII(c, 0, 0, rows[:])
	return c
}

// buildDecorB2x2 crafts the 16x16 (2x2 tiles, VRAM 429..432) tall faceted amethyst & ice prism spire outcrop.
func buildDecorB2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)
	rows := [16]string{
		".......77.......",
		"......7F51......",
		".....7A5561.....",
		".....755671.....",
		"..44.756671.....",
		".4A21756771.77..",
		".42237567717F51.",
		".423475667175D1.",
		".43447567717561.",
		"943447667717671.",
		"9E4447677717671.",
		"9EE847677917791.",
		"988997779917991.",
		"98999899998999E1",
		"1999999999999EE1",
		"1111111111111111",
	}
	stampASCII(c, 0, 0, rows[:])
	return c
}

// buildDecorC2x1 crafts the 16x8 (2x1 tiles, VRAM 433..434) repeatable frosted crystal balustrade.
// Wraps 100% seamlessly horizontally from x=15 to x=0 with airy transparent openings and crisp
// 1px dark sel-out outlines on every exposed edge.
func buildDecorC2x1() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 8)
	cleanRows := [8]string{
		"4444444444444444",
		"2A2233222A223322",
		"4211111142111111",
		"421.77..421.77..",
		"4317FD1.4317FD1.",
		"941.11..941.11..",
		"9414231.9414231.",
		"1111111111111111",
	}
	stampASCII(c, 0, 0, cleanRows[:])
	return c
}

// buildShrine4x4 crafts the 32x32 (4x4 tiles, VRAM 435..450) Celestial Crystal Choir Archway.
func buildShrine4x4() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 32)
	rows := [32]string{
		"...............44...............",
		"..............4FA1..............",
		".............4AFDA1.............",
		"............4A2FD2A1............",
		".....77....4423223241....77.....",
		"....7F51..4A22333322A1..75F1....",
		"...7A561.4A2341111432A1.765A1...",
		"...755614A2341....1432A176551...",
		"..75567142341..77..14321776551..",
		"..7566714341..7FF1..1431776651..",
		"..756771441..7FAFD1..141777651..",
		"..76677141..7FADDDF1..14777661..",
		"..767771....7ADDDDA1....777761..",
		"..756771.....7FADF1.....777651..",
		"..755671......7FF1......776551..",
		"..756671.......11.......776651..",
		"..766771......7551......777661..",
		"..767771......7DD1......777761..",
		"..756771.......11.......777651..",
		"..756671................776651..",
		"..766771................777661..",
		"..767771................777761..",
		"..986771................777681..",
		".4A28791................99782A1.",
		".4238991................9998321.",
		".434999444444444444444449999431.",
		"944488888822222AA222228888884441",
		"9E8888888833333223333388888888E1",
		"9EE88999994444433444449999988EE1",
		"98899999998888888888889999999881",
		"19999999999999999999999999999991",
		"11111111111111111111111111111111",
	}
	stampASCII(c, 0, 0, rows[:])
	return c
}

// buildTunnel4x3 crafts the 32x24 (4x3 tiles, VRAM 801..812) Stage 4 Cat-Tunnel:
// natural amethyst crystal crawl-fissure ceiling with faceted low archway and an
// unmistakable glowing carved 4-toe cat paw-print keystone centered in the arch!
func buildTunnel4x3() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 24)
	rows := [24]string{
		"44444444444444444444444444444441",
		"4AA222322A22222AA22222A223222AA1",
		"42233343323333322333332334333221",
		"43444444434411111111443444444431",
		"11111111111188888888111111111111",
		"75566778891899999999819887766551",
		"75667788991899999999819988776651",
		"76677889991899999999819998877661",
		"76778899881899999999818899887761",
		"75678998871899999999817889987651",
		"75678988761899999999816788987651",
		"76789987661899999999816678998761",
		"76789876671899999999817667898761",
		"97898766771899999999817766789871",
		"97898767781899999999818776789871",
		"98987677881899999999818877678981",
		"98987678899988888888999887678981",
		"99876788977771111117777988767891",
		"998767891..............798767891",
		"98766781................78766781",
		"9876781..................7876781",
		"976671....................776671",
		"97671......................77671",
		"1111........................1111",
	}
	stampASCII(c, 0, 0, rows[:])

	// Carved keystone plaque (16x13 centered at x=8..23, y=4..16) with an unmistakable
	// glowing 4-toe cat paw-print recessed into dark amethyst & basalt stone!
	pawPlaque := [13]string{
		".99888888888899.",
		"9887777777777881",
		"98771FF11FF17781",
		"98771FA11AF17781",
		"981FF177771FF181",
		"981FA11FF11AF181",
		"987111FAAF111781",
		"98771FAAAAF17781",
		"9871FF2AA2FF1781",
		"9871FF2222FF1781",
		"98771FF11FF17781",
		"9887777777777881",
		".99888888888899.",
	}
	stampASCII(c, 8, 4, pawPlaque[:])
	return c
}

// buildPillar4x4 crafts the 32x32 (4x4 tiles, VRAM 813..828) faceted amethyst & frosted basalt crystal column.
func buildPillar4x4() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 32)
	rows := [32]string{
		"44444444444444444444444444444441",
		"4AA222222222222AA222222222222AA1",
		"42233333333333322333333333333221",
		"43344444444444433444444444444331",
		"11111111111111111111111111111111",
		"98889755667188899888755667198881",
		"98899756677188999988756677199881",
		"98999766777189999998766777199981",
		"98889755667188899888755667198881",
		"9889975F67718899998875F677199881",
		"98999756677189999998756677199981",
		"98999766777189988998766777199981",
		"98889755667188899888755667198881",
		"98899756677188999988756677199881",
		"98999766777189999998766777199981",
		"11111756677111111111756677111111",
		"98889755667188899888755667198881",
		"98899756677188999988756677199881",
		"98999766777189999998766777199981",
		"98889755667188899888755667198881",
		"9889975F67718899998875F677199881",
		"98999756677189999998756677199981",
		"98999766777189988998766777199981",
		"98889755667188899888755667198881",
		"11111111111111111111111111111111",
		"98888888888888888888888888888881",
		"98899999999966655666999999999881",
		"98999999999977666677999999999981",
		"9E8999999999777667779999999998E1",
		"9EE89999999999999999999999998EE1",
		"18899999999999999999999999999881",
		"11111111111111111111111111111111",
	}
	stampASCII(c, 0, 0, rows[:])
	return c
}

// buildHazard2x2 crafts the 16x16 (2x2 tiles, VRAM 829..832) razor-sharp glacial ice &
// glowing magenta crystal spikes.
func buildHazard2x2() *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 16)
	rows := [16]string{
		".......77.......",
		"......7FA1......",
		"..4...7AD1...4..",
		".4F1..7AD1..4F1.",
		".4A21.7DD1.42A1.",
		".42D1.7D51.4D21.",
		".42D17AD5141D21.",
		"442D17AD5141D211",
		"4A2D17DD6141D2A1",
		"423D17D56141D321",
		"423417D671414321",
		"4344175671414431",
		"4344176771414431",
		"9444767776774441",
		"1477777777777741",
		"1111111111111111",
	}
	stampASCII(c, 0, 0, rows[:])
	return c
}

// stampASCII decodes hex-char pixel art rows ('0'-'9', 'A'-'F', '.' = transparent) onto c at (ox, oy).
func stampASCII(c *bakeart.Canvas, ox, oy int, rows []string) {
	for ry, row := range rows {
		for rx := 0; rx < len(row); rx++ {
			ch := row[rx]
			if ch == '.' || ch == ' ' {
				continue
			}
			var col uint8
			switch {
			case ch >= '0' && ch <= '9':
				col = uint8(ch - '0')
			case ch >= 'A' && ch <= 'F':
				col = uint8(ch - 'A' + 10)
			case ch >= 'a' && ch <= 'f':
				col = uint8(ch - 'a' + 10)
			default:
				panic(fmt.Sprintf("bake_biome4: invalid ASCII palette rune %q at (%d,%d)", ch, rx, ry))
			}
			c.Set(ox+rx, oy+ry, col)
		}
	}
}

// verifyPanoramaWrap audits every scanline (all 20 tile rows, y=0..159) across the horizontal
// wrap seam col 31|0 (x=255 vs x=0) and fails fast if any scanline exhibits a seam-only
// discontinuity or breaks 128px periodicity on the ceiling/mid/near strips.
func verifyPanoramaWrap(pano *bakeart.Canvas, pal [16][3]uint8) error {
	l1 := func(a, b uint8) int {
		abs := func(v int) int {
			if v < 0 {
				return -v
			}
			return v
		}
		cA, cB := pal[a], pal[b]
		return abs(int(cA[0])-int(cB[0])) + abs(int(cA[1])-int(cB[1])) + abs(int(cA[2])-int(cB[2]))
	}

	// 1. Verify exact 128px periodicity on ceiling stalactites (y=0..23) and Strips 2..4 (y=80..159).
	for y := 0; y < pano.H; y++ {
		if y >= 24 && y < 80 {
			continue // Strip 0 stars & Strip 1 sweeping aurora are full 256px periodic
		}
		for x := 0; x < 128; x++ {
			if pano.Get(x, y) != pano.Get(x+128, y) {
				return fmt.Errorf("panorama 128px periodicity break at (%d,%d): idx %X vs %X",
					x, y, pano.Get(x, y), pano.Get(x+128, y))
			}
		}
	}

	// 2. Verify across all 160 scanlines that the seam transition x=255->0 never exceeds
	// the local horizontal step variance within the neighboring 8px window (x=248..254, 0..7).
	var anomalies []string
	identicalRows := 0
	for y := 0; y < pano.H; y++ {
		seamL1 := l1(pano.Get(pano.W-1, y), pano.Get(0, y))
		if seamL1 == 0 {
			identicalRows++
			continue
		}
		localMax := 0
		for x := pano.W - 8; x < pano.W-1; x++ {
			if d := l1(pano.Get(x, y), pano.Get(x+1, y)); d > localMax {
				localMax = d
			}
		}
		for x := 0; x < 7; x++ {
			if d := l1(pano.Get(x, y), pano.Get(x+1, y)); d > localMax {
				localMax = d
			}
		}
		if seamL1 > localMax {
			anomalies = append(anomalies, fmt.Sprintf("y=%d(R%d): idx %X|%X seamL1=%d > localMax=%d",
				y, y/8, pano.Get(pano.W-1, y), pano.Get(0, y), seamL1, localMax))
		}
	}
	if len(anomalies) > 0 {
		return fmt.Errorf("panorama col 31|0 seam anomalies (%d rows): %s",
			len(anomalies), strings.Join(anomalies, ", "))
	}
	fmt.Printf("wrap  panorama: OK (all %d scanlines / 20 tile rows verified, %d/%d exact match, 0 seam anomalies)\n",
		pano.H, identicalRows, pano.H)
	return nil
}

// isDarkSelOutPal3 reports whether v is a valid 1px dark selective-outline index in Biome4Pal3:
// 1={0,0,1} deepest ink, 4={1,3,5} deep glacial blue, 7={2,1,4} deep amethyst, 9={2,2,4} dark basalt.
func isDarkSelOutPal3(v uint8) bool {
	return v == 1 || v == 4 || v == 7 || v == 9
}

// verifyPropOutlines checks that every non-transparent pixel 4-adjacent to transparent index 0
// uses a dark sel-out index (1, 4, 7, or 9). For horizontally repeatable props (wrapHoriz=true), x wraps mod W.
func verifyPropOutlines(name string, c *bakeart.Canvas, wrapHoriz bool) error {
	var leaks []string
	dirs := [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			v := c.Get(x, y)
			if v == 0 || isDarkSelOutPal3(v) {
				continue
			}
			for _, d := range dirs {
				nx, ny := x+d[0], y+d[1]
				if ny < 0 || ny >= c.H {
					continue
				}
				if nx < 0 || nx >= c.W {
					if !wrapHoriz {
						continue
					}
					nx = wrapX(nx, c.W)
				}
				if c.Get(nx, ny) == 0 {
					leaks = append(leaks, fmt.Sprintf("(%d,%d)=%X->0@(%d,%d)", x, y, v, nx, ny))
					break
				}
			}
		}
	}
	if len(leaks) > 0 {
		return fmt.Errorf("prop %s has %d un-outlined pixels adjacent to transparent 0: %s",
			name, len(leaks), strings.Join(leaks, ", "))
	}
	return nil
}

// verifyNonBlankTiles fails fast if any 8x8 tile in c is completely transparent.
func verifyNonBlankTiles(name string, c *bakeart.Canvas) error {
	for ty := 0; ty < c.H/8; ty++ {
		for tx := 0; tx < c.W/8; tx++ {
			nonZero := false
			for py := 0; py < 8 && !nonZero; py++ {
				for px := 0; px < 8; px++ {
					if c.Get(tx*8+px, ty*8+py) != 0 {
						nonZero = true
						break
					}
				}
			}
			if !nonZero {
				return fmt.Errorf("%s has blank 8x8 tile at (%d,%d)", name, tx, ty)
			}
		}
	}
	return nil
}

// verifyOpaqueRegion fails fast if any pixel in [0..c.W) x [y0..y1) is transparent (index 0).
func verifyOpaqueRegion(name string, c *bakeart.Canvas, y0, y1 int) error {
	for y := y0; y < y1; y++ {
		for x := 0; x < c.W; x++ {
			if c.Get(x, y) == 0 {
				return fmt.Errorf("%s has unintended transparent hole at (%d,%d)", name, x, y)
			}
		}
	}
	return nil
}

func main() {
	// 1. Validate locked Palette 3 HUD indices before generating anything.
	if err := bakeart.VerifyPal3HUDLock(bakeart.Biome4Pal3); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}

	// 2. Build & deduplicate Plane B Panorama (256x160, <= 308 unique tiles).
	pano := buildPanorama()
	if err := verifyPanoramaWrap(pano, bakeart.Biome4Pal0); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}
	bgMap, bgTiles, uniqueTiles, err := bakeart.DeduplicatePanorama(pano, 308)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: panorama deduplication failed: %v\n", err)
		os.Exit(1)
	}

	// Verify row 19 uses a single uniform repeatable horizon tile.
	horizonIdx := bgMap[19][0]
	for col := 1; col < 32; col++ {
		if bgMap[19][col] != horizonIdx {
			fmt.Fprintf(os.Stderr, "ERROR: row 19 col %d has tile %d, expected uniform horizon tile %d\n",
				col, bgMap[19][col], horizonIdx)
			os.Exit(1)
		}
	}

	// 3. Build 4x3 animated glacial crystal pool (4 frames = 1536 bytes).
	waterAnim := buildWaterAnim()
	if len(waterAnim) != 1536 {
		fmt.Fprintf(os.Stderr, "ERROR: biome4WaterAnim length = %d, want 1536\n", len(waterAnim))
		os.Exit(1)
	}

	// 4. Build Plane A foreground tileset (130 tiles = 4160 bytes, VRAM 321..450).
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
	if len(fgTiles) != 4160 {
		fmt.Fprintf(os.Stderr, "ERROR: biome4FgTiles length = %d, want 4160\n", len(fgTiles))
		os.Exit(1)
	}

	// 5. Build Biome 4 extra FG tiles (32 tiles = 1024 bytes, VRAM 801..832).
	tunnel := buildTunnel4x3()
	pillar := buildPillar4x4()
	hazard := buildHazard2x2()

	var extraTiles []byte
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(tunnel)...)
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(pillar)...)
	extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(hazard)...)
	if len(extraTiles) != 1024 {
		fmt.Fprintf(os.Stderr, "ERROR: biome4ExtraTiles length = %d, want 1024\n", len(extraTiles))
		os.Exit(1)
	}

	// Solid-region opacity & non-blank tile assertions (zero unintended holes or blank tiles).
	if err := verifyOpaqueRegion("ground", ground, 0, ground.H); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}
	if err := verifyOpaqueRegion("pillar", pillar, 0, pillar.H); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}
	if err := verifyOpaqueRegion("tunnel-ceiling", tunnel, 0, 16); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}

	// Automated hygiene & sel-out report on individual foreground props & extra structures.
	auditItems := []struct {
		name       string
		c          *bakeart.Canvas
		wrapHoriz  bool
		allowHoles bool // true only for intentionally open archways / balustrades (shrine, decorC)
		seamMask   uint8
	}{
		{"bridge", bridge, true, false, bakeart.SeamLeft | bakeart.SeamRight},
		{"ledge", ledge, false, false, 0},
		{"decorA", decorA, false, false, bakeart.SeamBottom},
		{"decorB", decorB, false, false, bakeart.SeamBottom},
		{"decorC", decorC, true, true, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom},
		{"shrine", shrine, false, true, bakeart.SeamBottom},
		{"tunnel", tunnel, false, false, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamTop | bakeart.SeamBottom},
		{"pillar", pillar, false, false, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamTop | bakeart.SeamBottom},
		{"hazard", hazard, false, false, bakeart.SeamBottom},
	}
	for _, it := range auditItems {
		if err := verifyNonBlankTiles(it.name, it.c); err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
			os.Exit(1)
		}
		if err := verifyPropOutlines(it.name, it.c, it.wrapHoriz); err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
			os.Exit(1)
		}
		a := it.c.AuditSprite()
		if !it.allowHoles && a.InteriorHoleCount > 0 {
			fmt.Fprintf(os.Stderr, "ERROR: prop %s has %d unintended interior transparency holes\n",
				it.name, a.InteriorHoleCount)
			os.Exit(1)
		}
		if a.StrayPixelCount > 0 {
			fmt.Fprintf(os.Stderr, "ERROR: prop %s has %d stray pixels\n", it.name, a.StrayPixelCount)
			os.Exit(1)
		}
		sel := bakeart.AuditSelOut(it.c, bakeart.SelOutOpts{
			InkIdx:         1,
			MaxBlackExtPct: 60,
			AllowSeamMask:  it.seamMask,
		})
		if !sel.Pass {
			fmt.Fprintf(os.Stderr, "ERROR: prop %s failed sel-out audit: %s\n",
				it.name, strings.Join(sel.Reasons, "; "))
			os.Exit(1)
		}
		fmt.Printf("audit %-8s: holes=%d strays=%d blackExt=%d%% doubles=%d selout=OK bounds=(%d,%d)-(%d,%d)\n",
			it.name, a.InteriorHoleCount, a.StrayPixelCount, sel.BlackExteriorPct, sel.ExtBlackDoubleCount,
			a.MinX, a.MinY, a.MaxX, a.MaxY)
	}

	// 6. Emit examples/chibitenshi/art_biome4.go.
	var sb strings.Builder
	sb.WriteString(bakeart.ApacheHeader)
	sb.WriteString("\npackage main\n\n")
	sb.WriteString("// Code generated by examples/chibitenshi/tools/bake_biome4; DO NOT EDIT.\n")
	sb.WriteString("// Stage 4: Crystal Aurora Caverns (Plane B panorama, animated glacial pool, Plane A tileset & extras).\n\n")
	sb.WriteString(bakeart.FormatGoPalette("biome4Pal0", bakeart.Biome4Pal0))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoPalette("biome4Pal3", bakeart.Biome4Pal3))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoBgMap("biome4BgMap", bgMap))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome4BgTiles", bgTiles))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome4WaterAnim", waterAnim))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome4FgTiles", fgTiles))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("biome4ExtraTiles", extraTiles))

	artOutPath := filepath.Join("examples", "chibitenshi", "art_biome4.go")
	if err := os.WriteFile(artOutPath, []byte(sb.String()), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: write %s: %v\n", artOutPath, err)
		os.Exit(1)
	}

	// 7. Render build/qa/biome4_qa.png.
	qaImg := bakeart.RenderBiomeQASheet(
		"STAGE 4: CRYSTAL AURORA CAVERNS",
		bakeart.Biome4Pal0,
		bakeart.Biome4Pal3,
		bgMap,
		bgTiles,
		waterAnim,
		fgTiles,
		extraTiles,
	)
	qaOutPath := filepath.Join("build", "qa", "biome4_qa.png")
	if err := bakeart.SavePNG(qaOutPath, qaImg); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: save QA sheet %s: %v\n", qaOutPath, err)
		os.Exit(1)
	}

	fmt.Printf("OK: generated %s & %s\n", artOutPath, qaOutPath)
	fmt.Printf("  biome4BgTiles:    %d unique tiles (%d bytes, budget <= 308 tiles)\n", uniqueTiles, len(bgTiles))
	fmt.Printf("  biome4WaterAnim:  %d bytes (4 frames x 4x3)\n", len(waterAnim))
	fmt.Printf("  biome4FgTiles:    %d bytes (130 tiles, VRAM 321..450)\n", len(fgTiles))
	fmt.Printf("  biome4ExtraTiles: %d bytes (32 tiles, VRAM 801..832)\n", len(extraTiles))
}
