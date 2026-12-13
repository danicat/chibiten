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

import "math"

// bakeStage1FGTiles builds 28 dedicated Plane A Foreground Depth tiles for Stage 1
// (stored in BOOT.PAK entry 8 "FG_TILES", loaded at vramStage1FGBase = 145, Palette 0,
// transparent index 0 everywhere open so high-priority Plane A silhouettes whip past IN FRONT of the ship!):
//
//	0..15  (16): Stage 1A Exploding Station Foreground (artStationPal):
//	             0..1  : Overhead catwalk dark steel beams (seamless horizontal pair)
//	             2..3  : Floor catwalk dark steel rail & caution-striped deck lip
//	             4..5  : Full-height 16px vertical structural support pillar (L/R halves, seamless vertical!)
//	             6..7  : Diagonal truss corner gusset (HFlip/VFlip all 4 corners) & open X-truss girder
//	             8..10 : Hanging power cables (ceiling mount, mid sway, sparking severed tip!)
//	             11..12: Overhead red emergency strobe fixture & floor hazard beacon post
//	             13..15: Foreground industrial conduit pipes (H-pipe, V-pipe, riveted elbow junction)
//	16..27 (12): Stage 1C Asteroid Belt Foreground Silhouettes (artSpacePal):
//	             16..19: 16x16 (2x2 row-major) Dark foreground silhouette boulder #1 (rim-lit)
//	             20..23: 16x16 (2x2 row-major) Dark foreground jagged monolith #2 (rim-lit)
//	             24..27: 4x 8x8 Fast foreground asteroid shards & debris chips
func bakeStage1FGTiles() []byte {
	out := make([]byte, 0, 28*32)

	// 0: Overhead catwalk dark steel beam A (transparent bottom row y=7 for crisp silhouette cutout)
	{
		c := newCanvas(8, 8)
		c.rect(0, 0, 8, 6, 1)
		c.rect(0, 1, 8, 4, 2)
		c.line(0, 1, 7, 1, 3)
		c.line(0, 5, 7, 5, 4) // underside rim light catching explosions below
		c.line(0, 6, 7, 6, 1) // crisp dark lower silhouette edge
		c.set(2, 3, 4)        // recessed girder bolt
		c.set(6, 3, 4)
		out = append(out, c.packRowMajor()...)
	}

	// 1: Overhead catwalk dark steel beam B (recessed structural rib + cyan lamp, tiles seamlessly with 0)
	{
		c := newCanvas(8, 8)
		c.rect(0, 0, 8, 6, 1)
		c.rect(0, 1, 8, 4, 2)
		c.line(0, 1, 7, 1, 3)
		c.rect(2, 2, 4, 2, 1)
		c.set(3, 2, 15) // tiny overhead telemetry lamp
		c.set(4, 2, 14)
		c.line(0, 5, 7, 5, 5) // metallic specular underside flange
		c.line(0, 6, 7, 6, 1)
		out = append(out, c.packRowMajor()...)
	}

	// 2: Floor catwalk dark steel rail A (transparent top row y=0)
	{
		c := newCanvas(8, 8)
		c.line(0, 1, 7, 1, 1) // crisp upper silhouette border
		c.line(0, 2, 7, 2, 5) // top sunlit steel rail
		c.rect(0, 3, 8, 5, 2)
		c.rect(0, 4, 8, 3, 1)
		for x := 1; x < 8; x += 2 {
			c.line(x, 4, x, 6, 3) // catwalk grating ribs
		}
		out = append(out, c.packRowMajor()...)
	}

	// 3: Floor catwalk dark steel rail B with diagonal hazard caution edge (tiles seamlessly with 2)
	{
		c := newCanvas(8, 8)
		c.line(0, 1, 7, 1, 1)
		c.line(0, 2, 7, 2, 5)
		c.rect(0, 3, 8, 5, 1)
		for y := 3; y <= 5; y++ {
			for x := 0; x < 8; x++ {
				if ((x + y) & 3) < 2 {
					c.set(x, y, 8) // shaded foreground caution amber
					if y == 3 {
						c.set(x, y, 13)
					}
				}
			}
		}
		c.line(0, 6, 7, 6, 2)
		c.line(0, 7, 7, 7, 1)
		out = append(out, c.packRowMajor()...)
	}

	// 4: Vertical structural foreground support pillar — Left half (seamless vertically!)
	{
		c := newCanvas(8, 8)
		// x=0 stays transparent 0 for clean cutout against corridor!
		c.line(1, 0, 1, 7, 1) // dark outer silhouette edge
		c.line(2, 0, 2, 7, 5) // bright steel chamfer bevel
		c.line(3, 0, 3, 7, 3) // shaded steel flange
		c.rect(4, 0, 4, 8, 2) // deep dark pillar core
		c.rect(5, 1, 3, 6, 1) // recessed interior shadow channel
		// Riveted horizontal girder cross-tie every 8px
		c.line(2, 3, 7, 3, 4)
		c.line(2, 4, 7, 4, 1)
		c.set(3, 1, 6)
		out = append(out, c.packRowMajor()...)
	}

	// 5: Vertical structural foreground support pillar — Right half (pairs with 4, seamless vertically!)
	{
		c := newCanvas(8, 8)
		// x=7 stays transparent 0!
		c.rect(0, 0, 4, 8, 2)
		c.rect(0, 1, 3, 6, 1)
		c.line(4, 0, 4, 7, 3)
		c.line(5, 0, 5, 7, 4) // right-side steel rim glint
		c.line(6, 0, 6, 7, 1) // dark outer silhouette edge
		c.line(0, 3, 5, 3, 4)
		c.line(0, 4, 5, 4, 1)
		c.set(4, 6, 11) // recessed red alarm glint on passing pillar!
		out = append(out, c.packRowMajor()...)
	}

	// 6: Upper-left diagonal foreground truss corner gusset (HFlip/VFlip for all 4 corners!)
	{
		c := newCanvas(8, 8)
		c.tri(0, 0, 7, 0, 0, 7, 1)
		c.tri(0, 0, 5, 0, 0, 5, 2)
		c.line(6, 0, 0, 6, 4) // angled steel gusset edge
		c.line(5, 0, 0, 5, 3)
		c.set(2, 1, 5) // gusset rivet
		c.set(1, 2, 5)
		out = append(out, c.packRowMajor()...)
	}

	// 7: Open foreground X-truss girder (mostly transparent so action stays clear behind!)
	{
		c := newCanvas(8, 8)
		c.line(0, 0, 7, 7, 1)
		c.line(1, 0, 7, 6, 3)
		c.line(0, 1, 6, 7, 2)
		c.line(7, 0, 0, 7, 1)
		c.line(6, 0, 0, 6, 4)
		c.line(7, 1, 1, 7, 2)
		c.rect(3, 3, 2, 2, 5) // center steel bolt hub
		out = append(out, c.packRowMajor()...)
	}

	// 8: Hanging power cable — ceiling anchor clamp & top vertical drop
	{
		c := newCanvas(8, 8)
		c.rect(1, 0, 6, 2, 2)
		c.line(2, 0, 5, 0, 4)
		c.line(2, 1, 5, 1, 1)
		c.line(3, 2, 3, 7, 1)
		c.line(4, 2, 4, 7, 3)
		c.line(5, 2, 5, 7, 1)
		c.set(4, 4, 14) // metallic cable sheen
		out = append(out, c.packRowMajor()...)
	}

	// 9: Hanging power cable — mid swaying vertical cable segment (seamless with 8 & 10)
	{
		c := newCanvas(8, 8)
		c.line(3, 0, 2, 4, 1)
		c.line(4, 0, 3, 4, 3)
		c.line(5, 0, 4, 4, 1)
		c.line(2, 4, 3, 7, 1)
		c.line(3, 4, 4, 7, 2)
		c.line(4, 4, 5, 7, 1)
		c.set(3, 3, 14)
		c.set(4, 6, 4)
		out = append(out, c.packRowMajor()...)
	}

	// 10: Severed sparking hanging cable tip!
	{
		c := newCanvas(8, 8)
		c.line(3, 0, 3, 4, 1)
		c.line(4, 0, 4, 4, 3)
		c.line(5, 0, 5, 3, 1)
		// Exposed sparking live wire arc!
		c.set(4, 4, 12)
		c.set(4, 5, 9) // blinding white spark core
		c.set(3, 5, 13)
		c.set(5, 5, 13)
		c.set(2, 6, 11)
		c.set(6, 6, 12)
		c.set(4, 7, 15) // cyan electric arc pop
		out = append(out, c.packRowMajor()...)
	}

	// 11: Overhead red emergency strobe beacon housing (pulses with Stage 1A alarmPulse!)
	{
		c := newCanvas(8, 8)
		c.rect(1, 0, 6, 2, 2)
		c.line(1, 0, 6, 0, 4)
		c.rect(2, 2, 4, 4, 10)
		c.rect(3, 2, 2, 3, 11)
		c.set(3, 3, 12)
		c.set(4, 3, 9) // strobe lens specular
		// Subtle red outer glow dots
		c.set(1, 4, 10)
		c.set(6, 4, 10)
		c.set(3, 6, 11)
		c.set(4, 6, 11)
		out = append(out, c.packRowMajor()...)
	}

	// 12: Floor/wall hazard beacon stanchion post
	{
		c := newCanvas(8, 8)
		c.rect(2, 4, 4, 4, 1)
		c.rect(3, 4, 2, 4, 3)
		c.line(1, 7, 6, 7, 2)
		c.rect(2, 1, 4, 3, 10)
		c.rect(3, 1, 2, 2, 12)
		c.set(3, 1, 13)
		c.set(4, 2, 9)
		c.set(3, 5, 15) // cyan base telemetry LED
		out = append(out, c.packRowMajor()...)
	}

	// 13: Foreground horizontal industrial conduit pipe (transparent top/bottom!)
	{
		c := newCanvas(8, 8)
		c.line(0, 1, 7, 1, 1)
		c.line(0, 2, 7, 2, 5)
		c.line(0, 3, 7, 3, 3)
		c.line(0, 4, 7, 4, 2)
		c.line(0, 5, 7, 5, 1)
		c.rect(3, 1, 2, 5, 4) // pipe clamp ring
		c.line(3, 1, 3, 5, 6)
		out = append(out, c.packRowMajor()...)
	}

	// 14: Foreground vertical industrial conduit pipe (transparent flanks!)
	{
		c := newCanvas(8, 8)
		c.line(1, 0, 1, 7, 1)
		c.line(2, 0, 2, 7, 5)
		c.line(3, 0, 3, 7, 3)
		c.line(4, 0, 4, 7, 2)
		c.line(5, 0, 5, 7, 1)
		c.rect(1, 3, 5, 2, 4)
		c.line(1, 3, 5, 3, 6)
		out = append(out, c.packRowMajor()...)
	}

	// 15: Foreground riveted conduit junction box
	{
		c := newCanvas(8, 8)
		c.rect(0, 0, 8, 8, 1)
		c.rect(1, 1, 6, 6, 2)
		c.line(1, 1, 6, 1, 5)
		c.line(1, 1, 1, 6, 4)
		c.rect(2, 2, 4, 4, 3)
		c.set(3, 3, 15) // cyan junction lamp
		c.set(4, 4, 1)
		out = append(out, c.packRowMajor()...)
	}

	// 16..19: Stage 1C Foreground Dark Silhouette Asteroid Boulder #1 (16x16 = 2x2 row-major, Pal 0)
	// Uses dark tones (1, 2, 13, 14) so it reads unmistakably as foreground depth, never a shootable Pal 2 enemy!
	{
		c := newCanvas(16, 16)
		for y := 1; y < 15; y++ {
			for x := 1; x < 15; x++ {
				dx := (float64(x) + 0.5 - 8.0) / 6.6
				dy := (float64(y) + 0.5 - 8.0) / 5.8
				ang := math.Atan2(dy, dx)
				r := math.Hypot(dx, dy)
				contour := 0.90 + 0.12*math.Cos(3.0*ang+0.5) + 0.08*math.Sin(5.0*ang-0.4)
				if r > contour {
					continue
				}
				light := (-dx*0.72 - dy*0.65)
				switch {
				case r > contour-0.16 && light > 0.15:
					c.set(x, y, 14) // subtle cool rim highlight along upper-left edge
				case light > 0.35:
					c.set(x, y, 13) // dark foreground rock face
				case light > -0.15:
					c.set(x, y, 2) // deep shadowed silhouette body
				default:
					c.set(x, y, 1) // near-black foreground silhouette core
				}
			}
		}
		// Recessed foreground crater silhouette
		c.circle(6.2, 6.5, 1.8, 1)
		c.set(7, 7, 13)
		c.circle(10.0, 9.8, 1.5, 1)
		out = append(out, c.packRowMajor()...)
	}

	// 20..23: Stage 1C Foreground Dark Silhouette Jagged Monolith #2 (16x16 = 2x2 row-major, Pal 0)
	{
		c := newCanvas(16, 16)
		c.quad(1, 9, 6, 2, 14, 5, 10, 14, 1)
		c.quad(2, 9, 6, 3, 12, 6, 9, 13, 2)
		c.tri(2, 8, 6, 3, 10, 6, 13)
		c.line(2, 8, 6, 2, 14)  // crisp cool rim-lit upper-left ridge
		c.line(6, 2, 12, 4, 14) // upper crest rim highlight
		c.line(5, 6, 9, 11, 1)  // deep fracture crack
		c.set(10, 8, 13)
		out = append(out, c.packRowMajor()...)
	}

	// 24..27: Stage 1C 4x 8x8 Fast Foreground Debris Rocks & Shards
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		switch i {
		case 0: // Chunky angular foreground pebble
			c.quad(1, 4, 3, 1, 6, 2, 5, 6, 1)
			c.rect(2, 2, 3, 3, 2)
			c.line(1, 3, 3, 1, 14)
			c.set(4, 2, 13)
		case 1: // Sharp diagonal foreground hull/rock shard
			c.tri(0, 5, 6, 1, 7, 4, 1)
			c.line(1, 4, 6, 1, 14)
			c.line(2, 4, 6, 2, 13)
			c.set(4, 4, 2)
		case 2: // Compact twin tumbling pebbles
			c.circle(2.5, 2.5, 1.8, 2)
			c.set(1, 1, 14)
			c.set(3, 3, 1)
			c.circle(5.8, 5.8, 1.6, 1)
			c.set(5, 5, 13)
		case 3: // Long dark silhouette asteroid splinter
			c.quad(0, 3, 7, 2, 6, 6, 1, 5, 1)
			c.line(1, 3, 6, 2, 14)
			c.line(1, 4, 5, 3, 13)
			c.line(2, 5, 5, 5, 2)
		}
		out = append(out, c.packRowMajor()...)
	}

	return out
}

// bakeStage2FGTiles builds 24 dedicated Plane A Foreground Depth tiles for Stage 2
// (stored in ACT2.PAK entry 3 "ACT2_FG", loaded at vramAct2FGBase = 897, Palette 0).
//
// Designed specifically for Gaiares Stage 2 diagonal (TL -> BR) atmospheric entry using
// hardware HScroll + VScroll! Every tile uses Palette 0 so the EXACT same tiles glide as
// crisp white/cyan high-altitude cloud wisps in Stage 2A (artEarthOrbitPal) and ignite into
// blazing orange/gold/white plasma re-entry trails & burning debris in Stage 2B (artReentryPal)!
//
//	0..3   (4): 16x16 (2x2 row-major) Seamless H+V 45-deg Diagonal (TL->BR) Blazing Plasma Re-Entry Trails
//	4..7   (4): 16x16 (2x2 row-major) Seamless H+V 45-deg Diagonal (TL->BR) Wispy High-Altitude Cloud Streaks
//	8..15  (8): 32x16 (4x2 row-major) Swept 45-deg Diagonal Billowing Foreground Cloud / Plasma Plume
//	16..19 (4): 16x16 (2x2 row-major) Burning Orbital Satellite Hull Fragment #1 (45-deg plasma bow & wake)
//	20..23 (4): 16x16 (2x2 row-major) Burning Orbital Solar Truss Shard #2 (45-deg plasma flames)
func bakeStage2FGTiles() []byte {
	out := make([]byte, 0, 24*32)

	// 0..3: 16x16 Seamless H+V 45-degree Diagonal (TL -> BR) Blazing Plasma Re-Entry Trails!
	// Pattern depends ONLY on d = (x - y + 16) % 16 and s = (x + y) % 16, guaranteeing 100%
	// mathematical wrap continuity across both horizontal AND vertical tile seams!
	{
		c := newCanvas(16, 16)
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				d := (x - y + 16) & 15 // perpendicular coord to 45-deg TL->BR ray
				s := (x + y) & 15      // along-ray coordinate (wrapping mod 16)
				switch d {
				case 2:
					// Primary blazing plasma needle (long bright streak with incandescent core)
					if s < 12 {
						switch {
						case s >= 7 && s <= 10:
							c.set(x, y, 7) // blinding white-gold hot core
						case s >= 4:
							c.set(x, y, 15) // incandescent yellow-white flare
						default:
							c.set(x, y, 14) // blazing orange plasma tail
						}
					}
				case 3:
					// Soft fiery plasma glow halo alongside primary streak
					if s >= 5 && s <= 11 && ((x+y)&1) == 0 {
						c.set(x, y, 5)
					}
				case 10:
					// Secondary staggered diagonal speed streak
					if s >= 6 && s <= 14 {
						if s >= 11 {
							c.set(x, y, 15)
						} else {
							c.set(x, y, 14)
						}
					}
				case 11:
					if s >= 9 && s <= 13 && ((x+y)&1) == 1 {
						c.set(x, y, 4)
					}
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 4..7: 16x16 Seamless H+V 45-degree Diagonal (TL -> BR) Wispy High-Altitude Cloud / Vapor Streaks!
	// Soft feathered ribbons (~65% transparent 0) that scroll effortlessly in 2 axes via HScroll + VScroll!
	{
		c := newCanvas(16, 16)
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				// Periodic along both x and y with period 16, oriented strictly along 45-deg (x - y)!
				diagAngle := float64(x-y) * 2.0 * math.Pi / 16.0
				alongAngle := float64(x+y) * 2.0 * math.Pi / 16.0
				ribbon := math.Sin(diagAngle + 0.35*math.Sin(alongAngle))
				gust := 0.5 + 0.5*math.Cos(alongAngle-0.6)
				v := ribbon*0.72 + gust*0.38 - 0.52 + (bayer2x2(x, y)-0.5)*0.22
				switch {
				case v > 0.32:
					c.set(x, y, 7) // crisp white high-altitude cloud / blazing plasma crest
				case v > 0.14:
					c.set(x, y, 6) // silver-white cloud / warm amber shimmer
				case v > 0.00:
					c.set(x, y, 5) // wispy cyan vapor / fiery orange plasma mist
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 8..15: 32x16 (4x2 row-major) Swept 45-deg Diagonal High-Altitude Foreground Cloud / Plasma Plume
	// Feathered cleanly to transparent 0 on all borders so it stamps cleanly anywhere on Plane A!
	{
		c := newCanvas(32, 16)
		for y := 0; y < 16; y++ {
			for x := 0; x < 32; x++ {
				// Rotated ellipse oriented diagonally (TL -> BR) with billowy cloud lobes
				dx := float64(x) + 0.5 - 16.0
				dy := float64(y) + 0.5 - 8.0
				// Rotate coordinates by -32 deg so plume stretches across the 32x16 box diagonally TL -> BR
				rx := (dx*0.84 + dy*0.54) / 14.5
				ry := (-dx*0.54 + dy*0.84) / 5.4
				r := math.Hypot(rx, ry)
				lobe := 0.16*math.Sin(dx*0.42+dy*0.25) + 0.10*math.Cos(dx*0.7-dy*0.5)
				d := 1.0 - r + lobe + (bayer2x2(x, y)-0.5)*0.20
				switch {
				case d > 0.54:
					c.set(x, y, 7) // bright sunlit cloud / incandescent plasma core
				case d > 0.32:
					c.set(x, y, 6) // soft cloud body / warm amber mist
				case d > 0.16:
					c.set(x, y, 5) // atmospheric cyan edge / orange heat sheath
				case d > 0.04:
					c.set(x, y, 4) // feathered outer wisp
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 16..19: 16x16 (2x2 row-major) Burning Orbital Satellite Hull Fragment #1
	// Tumbling charred hull chunk with superheated lower-right leading plasma bow & 45-deg TL fire wake!
	{
		c := newCanvas(16, 16)
		// 45-deg diagonal trailing plasma wake streaming toward top-left (0,0)
		c.line(1, 0, 8, 7, 4)
		c.line(0, 2, 7, 9, 4)
		c.line(2, 1, 9, 8, 14)
		c.line(3, 3, 9, 9, 14)
		c.line(5, 4, 10, 9, 15)
		c.line(4, 6, 10, 12, 5)
		// Charred tumbling hull armor plate (center-right)
		c.quad(6, 9, 10, 5, 14, 10, 9, 14, 13)
		c.line(8, 8, 11, 7, 6) // metallic glint on tumbling steel
		// Superheated glowing bow shock on bottom-right leading edge!
		c.line(9, 14, 14, 9, 14)
		c.line(10, 13, 14, 10, 15)
		c.line(11, 13, 13, 11, 7)
		c.set(14, 11, 7)
		c.set(12, 14, 15)
		out = append(out, c.packRowMajor()...)
	}

	// 20..23: 16x16 (2x2 row-major) Burning Orbital Solar Truss Shard #2
	// Broken diagonal solar array frame blazing along the 45-deg entry trajectory!
	{
		c := newCanvas(16, 16)
		// Twin 45-deg trailing plasma flame ribbons streaming back toward top-left
		c.line(0, 1, 8, 9, 14)
		c.line(2, 0, 10, 8, 4)
		c.line(3, 2, 10, 9, 15)
		c.line(1, 4, 7, 10, 5)
		// Broken tilted solar truss panel frame
		c.quad(7, 8, 13, 6, 14, 12, 8, 13, 13)
		c.line(8, 9, 12, 8, 6) // broken solar cell grid highlight
		c.line(10, 7, 11, 12, 13)
		// Blazing incandescent leading rim
		c.line(9, 13, 14, 11, 15)
		c.line(11, 13, 14, 12, 7)
		c.set(13, 10, 7)
		c.set(14, 13, 14)
		out = append(out, c.packRowMajor()...)
	}

	return out
}

// bakeStage3FGTiles builds 16 dedicated Plane A Foreground Depth tiles for Stage 3 Singularity Horizon
// (stored in ACT3.PAK entry 4 "ACT3_FG", loaded at vramAct3FGBase = 985, Palette 0 = artSingularityPal).
//
//	0..3   (4): 16x16 (2x2 row-major) Seamless H+V Gravity-Well Energy Filament Swirls (violet & cyan)
//	4..7   (4): 16x16 (2x2 row-major) Pitch-Black Void Debris Monolith #1 (electric cyan/gold tidal rim!)
//	8..11  (4): 16x16 (2x2 row-major) Spaghettified Gravity-Stretched Debris Shard #2 (lavender plasma wake!)
//	12..15 (4): 4x 8x8 Fast Foreground Gravity Distortion Wisps, Void Pebbles & Electric Sparks
func bakeStage3FGTiles() []byte {
	out := make([]byte, 0, 16*32)

	// 0..3: 16x16 Seamless H+V Distorted Gravity-Well Energy Filaments (mostly transparent 0!)
	{
		c := newCanvas(16, 16)
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				u := float64(x) * 2.0 * math.Pi / 16.0
				v := float64(y) * 2.0 * math.Pi / 16.0
				// Two undulating thin relativistic space-time warp filaments
				f1 := math.Abs(math.Sin(v + 0.65*math.Sin(u)))
				f2 := math.Abs(math.Cos(v - 0.55*math.Sin(u+1.2)))
				switch {
				case f1 < 0.14:
					c.set(x, y, 7) // electric cyan filament core
				case f1 < 0.26 && ((x+y)&1) == 0:
					c.set(x, y, 6) // cyan outer glow
				case f2 < 0.13:
					c.set(x, y, 5) // bright lavender distortion ribbon
				case f2 < 0.24 && ((x+y)&1) == 1:
					c.set(x, y, 4) // violet energy wisp
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 4..7: 16x16 Pitch-Black Void Debris Monolith #1 rim-lit by Singularity cyan/gold glow!
	{
		c := newCanvas(16, 16)
		c.quad(2, 6, 8, 1, 14, 7, 9, 14, 10) // pure black silhouette core (index 10)
		c.quad(3, 7, 8, 3, 12, 7, 8, 12, 10)
		c.line(2, 6, 7, 2, 1)   // dark violet left edge
		c.line(2, 7, 8, 13, 1)  // dark violet bottom-left edge
		c.line(8, 1, 14, 7, 6)  // electric cyan rim facing Black Hole on right!
		c.line(14, 7, 9, 14, 4) // plasma violet lower-right rim
		c.line(9, 2, 13, 6, 7)  // bright cyan highlight
		c.set(13, 7, 15)        // blinding photon rim glint
		c.set(11, 4, 15)
		out = append(out, c.packRowMajor()...)
	}

	// 8..11: 16x16 Spaghettified Tidal-Stretched Debris Shard #2 pulled toward Singularity!
	{
		c := newCanvas(16, 16)
		// Trailing lavender/violet tidal dust stream pulling right toward singularity
		c.line(1, 7, 14, 7, 4)
		c.line(4, 6, 15, 7, 5)
		c.line(3, 9, 14, 8, 14)
		// Stretched jagged pitch-black silhouette splinter
		c.quad(1, 8, 6, 5, 13, 7, 7, 11, 10)
		c.line(5, 5, 13, 7, 6)
		c.line(7, 6, 14, 7, 7)
		c.set(14, 7, 15) // intense gravitational tear spark at leading tip
		c.set(15, 7, 9)
		out = append(out, c.packRowMajor()...)
	}

	// 12..15: 4x 8x8 Foreground Gravity Distortion Wisps & Void Motes
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		switch i {
		case 0: // Horizontal warped cyan gravity streak
			c.line(0, 3, 7, 3, 6)
			c.line(2, 3, 6, 3, 7)
			c.set(5, 3, 9)
			c.line(1, 4, 5, 4, 4)
		case 1: // Pitch-black pebble with violet/cyan lensing rim
			c.circle(4, 4, 2.3, 10)
			c.line(4, 2, 6, 4, 6)
			c.set(6, 3, 7)
			c.set(2, 5, 1)
		case 2: // Curved lavender energy filament arc
			c.line(0, 5, 3, 2, 4)
			c.line(3, 2, 7, 2, 5)
			c.line(2, 4, 6, 3, 14)
			c.set(5, 2, 7)
		case 3: // Crackling twin singularity spark motes
			c.line(1, 2, 4, 2, 14)
			c.set(3, 2, 7)
			c.set(4, 2, 9)
			c.line(3, 6, 7, 5, 4)
			c.set(6, 5, 15)
		}
		out = append(out, c.packRowMajor()...)
	}

	return out
}
