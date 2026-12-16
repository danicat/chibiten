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

// bayer2x2 returns a 0..3 ordered dithering threshold for clean 16-bit gradients.
func bayer2x2(x, y int) float64 {
	m := [4]float64{0.125, 0.625, 0.875, 0.375}
	return m[((y&1)<<1)|(x&1)]
}

// bakeFontTiles builds 80 crisp outlined 16-bit arcade font + HUD icon tiles (indices 0..79):
//
//	0..9   : '0'..'9'
//	10..35 : 'A'..'Z'
//	36..43 : ':', '-', '!', '.', '/', '[', ']', '='
//	44..47 : solid HUD bar, empty HUD bar, shield diamond pip, arrow '>'
//	48..63 : ship life icon, weapon pip full, weapon pip empty, bar cap L, bar cap R,
//	         bar half, TOZ drone icon, TOZ shield-block flash glyph,
//	         boss bar L, boss bar fill, boss bar empty, boss bar R,
//	         speed chevron, hazard warn icon, horizontal HUD frame bar, solid dark HUD panel
//	64..68 : 5 Weapon Select HUD Icons: Pulse (twin bolt), Spread (3-way fan),
//	         Homing (missile reticle), Orbital (ring orb), Mega Beam (wide wave beam)
//	69..72 : locked/unowned weapon box, active highlight frame L, active highlight frame R,
//	         active weapon selection cursor/underline
//	73..75 : 3-tier Charge bar glyphs: Lv1 (cyan), Lv2 (emerald/gold), Lv3 (orange/red/white MAX)
//	76..79 : Bomb-ready starburst, Drone-regen arc, Bomb-disabled slash, vertical HUD divider
func bakeFontTiles() []byte {
	glyphs := [48][6]string{
		// 0-9 (crisp arcade numerals)
		{"011100", "100110", "101010", "110010", "100010", "011100"},
		{"001000", "011000", "001000", "001000", "001000", "011100"},
		{"011100", "100010", "000100", "001000", "010000", "111110"},
		{"111100", "000010", "011100", "000010", "000010", "111100"},
		{"001100", "010100", "100100", "111110", "000100", "000100"},
		{"111110", "100000", "111100", "000010", "000010", "111100"},
		{"011100", "100000", "111100", "100010", "100010", "011100"},
		{"111110", "000010", "000100", "001000", "010000", "010000"},
		{"011100", "100010", "011100", "100010", "100010", "011100"},
		{"011100", "100010", "011110", "000010", "000010", "011100"},
		// A-Z
		{"011100", "100010", "100010", "111110", "100010", "100010"},
		{"111100", "100010", "111100", "100010", "100010", "111100"},
		{"011110", "100000", "100000", "100000", "100000", "011110"},
		{"111100", "100010", "100010", "100010", "100010", "111100"},
		{"111110", "100000", "111100", "100000", "100000", "111110"},
		{"111110", "100000", "111100", "100000", "100000", "100000"},
		{"011110", "100000", "101110", "100010", "100010", "011110"},
		{"100010", "100010", "111110", "100010", "100010", "100010"},
		{"011100", "001000", "001000", "001000", "001000", "011100"},
		{"001110", "000100", "000100", "000100", "100100", "011000"},
		{"100010", "100100", "111000", "100100", "100010", "100010"},
		{"100000", "100000", "100000", "100000", "100000", "111110"},
		{"100010", "110110", "101010", "100010", "100010", "100010"},
		{"100010", "110010", "101010", "100110", "100010", "100010"},
		{"011100", "100010", "100010", "100010", "100010", "011100"},
		{"111100", "100010", "111100", "100000", "100000", "100000"},
		{"011100", "100010", "100010", "101010", "100100", "011010"},
		{"111100", "100010", "111100", "101000", "100100", "100010"},
		{"011110", "100000", "011100", "000010", "000010", "111100"},
		{"111110", "001000", "001000", "001000", "001000", "001000"},
		{"100010", "100010", "100010", "100010", "100010", "011100"},
		{"100010", "100010", "100010", "010100", "010100", "001000"},
		{"100010", "100010", "100010", "101010", "110110", "100010"},
		{"100010", "010100", "001000", "010100", "100010", "100010"},
		{"100010", "010100", "001000", "001000", "001000", "001000"},
		{"111110", "000100", "001000", "010000", "100000", "111110"},
		// 36..47: ':', '-', '!', '.', '/', '[', ']', '=', solid bar, empty bar, shield pip, arrow
		{"000000", "001000", "000000", "000000", "001000", "000000"},
		{"000000", "000000", "011100", "000000", "000000", "000000"},
		{"001000", "001000", "001000", "001000", "000000", "001000"},
		{"000000", "000000", "000000", "000000", "001000", "000000"},
		{"000010", "000100", "001000", "010000", "100000", "000000"},
		{"011100", "010000", "010000", "010000", "010000", "011100"},
		{"011100", "000100", "000100", "000100", "000100", "011100"},
		{"000000", "111110", "000000", "111110", "000000", "000000"},
		{"111111", "111111", "111111", "111111", "111111", "111111"},
		{"111111", "100001", "100001", "100001", "100001", "111111"},
		{"011100", "111110", "111110", "011100", "001000", "000000"},
		{"010000", "011000", "011100", "011000", "010000", "000000"},
	}

	out := make([]byte, 0, 80*32)
	// 0..43: Beveled arcade letters, digits, punctuation (Pal 1: 6 white -> 5 silver -> 4 steel, 1 outline)
	for i := 0; i < 44; i++ {
		c := newCanvas(8, 8)
		for y := 0; y < 6; y++ {
			for x := 0; x < 6; x++ {
				if glyphs[i][y][x] == '1' {
					col := uint8(6)
					if y == 3 || y == 4 {
						col = 5
					} else if y == 5 {
						col = 4
					}
					c.set(x+1, y+1, col)
				}
			}
		}
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 44: glyphBarFull (glossy segmented emerald energy cell)
	{
		c := newCanvas(8, 8)
		c.rect(0, 1, 8, 6, 1)
		c.rect(1, 2, 6, 4, 13)
		c.rect(1, 2, 6, 2, 14)
		c.line(1, 2, 5, 2, 9) // crisp top highlight
		out = append(out, c.packRowMajor()...)
	}

	// 45: glyphBarEmpty (recessed dark gauge cell)
	{
		c := newCanvas(8, 8)
		c.rect(0, 1, 8, 6, 1)
		c.line(0, 1, 7, 1, 3)
		c.line(0, 6, 7, 6, 2)
		c.rect(1, 2, 6, 4, 2)
		c.rect(2, 3, 4, 2, 1)
		out = append(out, c.packRowMajor()...)
	}

	// 46: glyphShield (crisp glowing cyan shield crest)
	{
		c := newCanvas(8, 8)
		c.rect(2, 1, 4, 4, 7)
		c.rect(1, 2, 6, 2, 8)
		c.rect(3, 5, 2, 2, 7)
		c.set(2, 2, 9)
		c.set(3, 2, 6)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 47: glyphArrow (sleek selection chevron)
	{
		c := newCanvas(8, 8)
		c.tri(1, 1, 6, 4, 1, 6, 12)
		c.line(2, 2, 5, 4, 6)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 48: glyphLifeIcon (mini Hero Starfighter silhouette for Lives HUD!)
	{
		c := newCanvas(8, 8)
		c.line(1, 1, 4, 3, 4) // upper wing
		c.line(1, 6, 4, 4, 3) // lower wing
		c.rect(2, 3, 4, 2, 5) // fuselage
		c.set(6, 3, 6)        // nose tip
		c.set(6, 4, 6)
		c.set(4, 3, 8)  // cyan canopy glint
		c.set(1, 3, 8) // blue thruster spark
		c.set(1, 4, 7)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 49: glyphWeaponPipFull (lit golden-cyan weapon level diamond)
	{
		c := newCanvas(8, 8)
		c.rect(2, 2, 4, 4, 8)
		c.rect(3, 1, 2, 6, 8)
		c.rect(1, 3, 6, 2, 8)
		c.rect(3, 3, 2, 2, 12)
		c.set(3, 2, 6)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 50: glyphWeaponPipEmpty (dim unlit weapon level diamond)
	{
		c := newCanvas(8, 8)
		c.rect(2, 2, 4, 4, 2)
		c.rect(3, 1, 2, 6, 2)
		c.rect(1, 3, 6, 2, 2)
		c.rect(3, 3, 2, 2, 1)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 51: glyphBarLeft (beveled metallic HUD gauge left bracket)
	{
		c := newCanvas(8, 8)
		c.rect(3, 1, 5, 6, 1)
		c.line(4, 1, 7, 1, 5)
		c.line(4, 6, 7, 6, 3)
		c.line(3, 2, 3, 5, 4)
		c.line(4, 2, 4, 5, 8)
		c.rect(5, 2, 3, 4, 2)
		out = append(out, c.packRowMajor()...)
	}

	// 52: glyphBarRight (beveled metallic HUD gauge right bracket)
	{
		c := newCanvas(8, 8)
		c.rect(0, 1, 5, 6, 1)
		c.line(0, 1, 3, 1, 5)
		c.line(0, 6, 3, 6, 3)
		c.line(4, 2, 4, 5, 4)
		c.line(3, 2, 3, 5, 8)
		c.rect(0, 2, 3, 4, 2)
		out = append(out, c.packRowMajor()...)
	}

	// 53: glyphBarHalf (half-filled smooth gauge cell)
	{
		c := newCanvas(8, 8)
		c.rect(0, 1, 8, 6, 1)
		c.rect(1, 2, 3, 4, 14)
		c.line(1, 2, 3, 2, 9)
		c.rect(4, 2, 3, 4, 2)
		out = append(out, c.packRowMajor()...)
	}

	// 54: glyphDroneIcon (crisp 8x8 TOZ Siphon Drone HUD badge)
	{
		c := newCanvas(8, 8)
		c.line(4, 1, 4, 6, 8)
		c.line(1, 4, 6, 4, 8)
		c.rect(2, 2, 4, 4, 4)
		c.rect(3, 3, 2, 2, 11)
		c.set(3, 3, 12)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 55: glyphDroneAlert (radiant TOZ Shield-Block flash HUD icon!)
	{
		c := newCanvas(8, 8)
		c.line(1, 1, 6, 6, 9)
		c.line(6, 1, 1, 6, 9)
		c.line(3, 1, 3, 6, 8)
		c.line(1, 3, 6, 3, 8)
		c.rect(2, 2, 4, 4, 12)
		c.rect(3, 3, 2, 2, 6)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 56: glyphBossBorderL (armored boss HP bar left cap)
	{
		c := newCanvas(8, 8)
		c.rect(1, 0, 7, 8, 1)
		c.line(2, 1, 7, 1, 15) // crimson warning top rail
		c.line(2, 6, 7, 6, 15) // crimson bottom rail
		c.rect(2, 2, 3, 4, 5)  // steel cap
		c.set(3, 3, 12)        // amber rivet
		c.rect(5, 2, 3, 4, 2)
		out = append(out, c.packRowMajor()...)
	}

	// 57: glyphBossBorderFill (armored boss HP bar filled crimson/gold segment)
	{
		c := newCanvas(8, 8)
		c.rect(0, 0, 8, 8, 1)
		c.line(0, 1, 7, 1, 5)
		c.line(0, 6, 7, 6, 3)
		c.rect(0, 2, 7, 4, 15) // bright red HP fill (or Pal 3: emerald/orange/gold)
		c.line(0, 2, 6, 2, 12) // specular gold top glint
		out = append(out, c.packRowMajor()...)
	}

	// 58: glyphBossBorderEmpty (armored boss HP bar empty segment)
	{
		c := newCanvas(8, 8)
		c.rect(0, 0, 8, 8, 1)
		c.line(0, 1, 7, 1, 4)
		c.line(0, 6, 7, 6, 2)
		c.rect(0, 2, 7, 4, 2)
		c.rect(1, 3, 5, 2, 1)
		out = append(out, c.packRowMajor()...)
	}

	// 59: glyphBossBorderR (armored boss HP bar right cap)
	{
		c := newCanvas(8, 8)
		c.rect(0, 0, 7, 8, 1)
		c.line(0, 1, 5, 1, 15)
		c.line(0, 6, 5, 6, 15)
		c.rect(3, 2, 3, 4, 5)
		c.set(4, 3, 12)
		c.rect(0, 2, 3, 4, 2)
		out = append(out, c.packRowMajor()...)
	}

	// 60: glyphSpeedPip (twin afterburner chevrons '>>')
	{
		c := newCanvas(8, 8)
		c.line(1, 1, 3, 3, 11)
		c.line(3, 4, 1, 6, 10)
		c.line(4, 1, 6, 3, 12)
		c.line(6, 4, 4, 6, 11)
		c.set(5, 3, 6)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 61: glyphWarnIcon (compact hazard warning triangle '!')
	{
		c := newCanvas(8, 8)
		c.tri(3, 1, 1, 6, 6, 6, 12)
		c.line(3, 2, 3, 4, 15)
		c.set(3, 5, 1)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 62: glyphFrameH (sleek horizontal HUD / radio banner divider)
	{
		c := newCanvas(8, 8)
		c.rect(0, 2, 8, 4, 1)
		c.line(0, 3, 7, 3, 8)
		c.line(0, 4, 7, 4, 7)
		out = append(out, c.packRowMajor()...)
	}

	// 63: glyphSolidPanel (clean dark HUD backing tile so text pops over bright backdrops)
	{
		c := newCanvas(8, 8)
		c.rect(0, 0, 8, 8, 1)
		c.line(0, 7, 7, 7, 2)
		out = append(out, c.packRowMajor()...)
	}

	// 64: glyphWpnPulse ([P] Pulse Weapon HUD Icon: twin horizontal parallel plasma bolts)
	{
		c := newCanvas(8, 8)
		c.set(1, 2, 7)
		c.line(2, 2, 4, 2, 8)
		c.set(5, 2, 9)
		c.set(6, 2, 6)
		c.set(1, 5, 7)
		c.line(2, 5, 4, 5, 8)
		c.set(5, 5, 9)
		c.set(6, 5, 6)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 65: glyphWpnSpread ([S] Spread Weapon HUD Icon: 3-way diverging fan burst)
	{
		c := newCanvas(8, 8)
		c.set(1, 3, 11)
		c.set(1, 4, 11)
		c.set(2, 3, 12)
		c.set(2, 4, 12)
		// Upper ray
		c.line(3, 3, 6, 1, 12)
		c.set(6, 1, 6)
		// Center ray
		c.line(3, 4, 6, 4, 11)
		c.set(6, 4, 6)
		// Lower ray
		c.line(3, 5, 6, 6, 12)
		c.set(6, 6, 6)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 66: glyphWpnHoming ([H] Homing Weapon HUD Icon: micro-missile inside corner target reticle)
	{
		c := newCanvas(8, 8)
		// Corner reticle ticks
		c.set(1, 1, 8)
		c.set(2, 1, 7)
		c.set(1, 2, 7)
		c.set(6, 1, 8)
		c.set(5, 1, 7)
		c.set(6, 2, 7)
		c.set(1, 6, 8)
		c.set(2, 6, 7)
		c.set(1, 5, 7)
		c.set(6, 6, 8)
		c.set(5, 6, 7)
		c.set(6, 5, 7)
		// Center micro-missile + red warhead + exhaust
		c.set(2, 4, 11)
		c.line(3, 3, 4, 3, 5)
		c.line(3, 4, 4, 4, 6)
		c.set(5, 3, 15)
		c.set(5, 4, 15)
		c.set(6, 4, 12)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 67: glyphWpnOrbital ([O] Orbital Weapon HUD Icon: luminous orbital ring + twin orbs)
	{
		c := newCanvas(8, 8)
		// Crisp circular orbital ring
		c.line(2, 1, 5, 1, 7)
		c.line(2, 6, 5, 6, 7)
		c.line(1, 2, 1, 5, 7)
		c.line(6, 2, 6, 5, 7)
		// Twin orbiting gold-white satellites on opposite corners
		c.set(5, 1, 12)
		c.set(6, 2, 6)
		c.set(1, 5, 6)
		c.set(2, 6, 12)
		// Central glowing emitter orb
		c.rect(3, 3, 2, 2, 8)
		c.set(3, 3, 6)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 68: glyphWpnMega ([M] Mega Beam Weapon HUD Icon: wide flaring wave beam)
	{
		c := newCanvas(8, 8)
		c.rect(1, 2, 2, 4, 5) // cannon emitter base
		c.line(2, 2, 5, 1, 8) // upper flared wave crest
		c.line(2, 5, 5, 6, 8) // lower flared wave crest
		c.rect(3, 2, 3, 4, 7) // cyan beam fill
		c.line(3, 3, 6, 3, 6) // incandescent white core
		c.line(3, 4, 6, 4, 9) // bright cyan core
		c.line(6, 2, 6, 5, 6) // crescent front shockwave tip
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 69: glyphWpnLocked (dim/unowned recessed weapon bay box)
	{
		c := newCanvas(8, 8)
		c.rect(0, 0, 8, 8, 1)
		c.line(1, 1, 6, 1, 2)
		c.line(1, 6, 6, 6, 2)
		c.line(1, 1, 1, 6, 2)
		c.line(6, 1, 6, 6, 2)
		c.rect(3, 3, 2, 2, 2)
		c.set(3, 3, 3)
		out = append(out, c.packRowMajor()...)
	}

	// 70: glyphWpnFrameL (active weapon highlight left bracket '[')
	{
		c := newCanvas(8, 8)
		c.rect(4, 0, 4, 8, 1)
		c.line(5, 0, 7, 0, 12)
		c.line(5, 7, 7, 7, 12)
		c.line(5, 1, 5, 6, 8)
		c.set(5, 0, 6)
		c.set(5, 7, 6)
		c.line(6, 1, 6, 6, 12)
		out = append(out, c.packRowMajor()...)
	}

	// 71: glyphWpnFrameR (active weapon highlight right bracket ']')
	{
		c := newCanvas(8, 8)
		c.rect(0, 0, 4, 8, 1)
		c.line(0, 0, 2, 0, 12)
		c.line(0, 7, 2, 7, 12)
		c.line(2, 1, 2, 6, 8)
		c.set(2, 0, 6)
		c.set(2, 7, 6)
		c.line(1, 1, 1, 6, 12)
		out = append(out, c.packRowMajor()...)
	}

	// 72: glyphWpnCursor (active weapon selection upward caret + highlight bar for compact HUD)
	{
		c := newCanvas(8, 8)
		c.line(1, 4, 6, 4, 8)
		c.line(1, 5, 6, 5, 7)
		c.tri(3, 1, 1, 4, 6, 4, 12)
		c.set(3, 2, 6)
		c.set(4, 2, 6)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 73: glyphChargeLv1 (Charge Bar Tier 1 cell — energized cyan-blue!)
	{
		c := newCanvas(8, 8)
		c.rect(0, 1, 8, 6, 1)
		c.rect(1, 2, 6, 4, 7)
		c.rect(1, 2, 6, 2, 8)
		c.line(1, 2, 6, 2, 9)
		out = append(out, c.packRowMajor()...)
	}

	// 74: glyphChargeLv2 (Charge Bar Tier 2 cell — supercharged emerald + gold crest!)
	{
		c := newCanvas(8, 8)
		c.rect(0, 1, 8, 6, 1)
		c.rect(1, 2, 6, 4, 13)
		c.rect(1, 2, 6, 2, 14)
		c.line(1, 2, 6, 2, 12)
		c.set(3, 3, 6)
		c.set(4, 3, 6)
		out = append(out, c.packRowMajor()...)
	}

	// 75: glyphChargeLv3 (Charge Bar Tier 3 MAX cell — incandescent crimson/orange/gold/white!)
	{
		c := newCanvas(8, 8)
		c.rect(0, 1, 8, 6, 1)
		c.rect(1, 4, 6, 2, 15)
		c.rect(1, 3, 6, 2, 11)
		c.line(1, 2, 6, 2, 12)
		c.line(2, 2, 5, 2, 6)
		c.set(3, 4, 12)
		c.set(4, 3, 6)
		out = append(out, c.packRowMajor()...)
	}

	// 76: glyphBombReady (EMP / Drone Bomb READY starburst icon — gold & cyan!)
	{
		c := newCanvas(8, 8)
		c.line(3, 1, 3, 6, 12)
		c.line(4, 1, 4, 6, 12)
		c.line(1, 3, 6, 3, 12)
		c.line(1, 4, 6, 4, 12)
		c.set(1, 1, 8)
		c.set(6, 1, 8)
		c.set(1, 6, 8)
		c.set(6, 6, 8)
		c.rect(2, 2, 4, 4, 11)
		c.rect(3, 3, 2, 2, 6)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 77: glyphDroneRegen (TOZ Drone regenerating circular emerald/cyan progress arc)
	{
		c := newCanvas(8, 8)
		c.line(2, 1, 5, 1, 14)
		c.line(6, 2, 6, 5, 14)
		c.line(2, 6, 5, 6, 8)
		c.set(1, 4, 7)
		c.set(1, 5, 7)
		c.set(6, 1, 6) // rotating recharge head glint
		c.rect(3, 3, 2, 2, 3)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 78: glyphBombDisabled (Bomb unavailable / offline crossed-out red slash icon)
	{
		c := newCanvas(8, 8)
		c.rect(2, 2, 4, 4, 2)
		c.rect(3, 3, 2, 2, 3)
		c.line(1, 1, 6, 6, 15)
		c.line(2, 1, 6, 5, 15)
		c.set(1, 6, 2)
		c.set(6, 1, 2)
		c.addOutline(1)
		out = append(out, c.packRowMajor()...)
	}

	// 79: glyphHudDivider (sleek vertical HUD panel divider)
	{
		c := newCanvas(8, 8)
		c.rect(2, 0, 4, 8, 1)
		c.line(3, 0, 3, 7, 3)
		c.line(4, 0, 4, 7, 7)
		c.set(4, 0, 8)
		c.set(4, 7, 8)
		out = append(out, c.packRowMajor()...)
	}

	return out
}

// bakeSpaceBGTiles creates 32 rich, calm Stage 1B deep-space & asteroid-field BG tiles (Palette 0):
//
//	0..3   : crisp multi-density starfield tiles (calm, never noisy)
//	4..11  : seamless 32x16 (4x2 row-major) billowing cobalt/indigo/cyan nebula bank
//	12..15 : hyperspace warp-jump streak tiles (4 speed needles)
//	16..19 : distant asteroid field silhouette & cosmic dust haze tiles (Stage 1B parallax!)
//	20..23 : distant orbital colony ridge silhouettes with cyan docking beacons
//	24..31 : 32x16 (4x2 row-major) distant ringed gas giant planet
func bakeSpaceBGTiles() []byte {
	out := make([]byte, 0, 32*32)

	// 0..3: Crisp multi-magnitude stars (uses 6, 7, 9 so stars stay cool white/silver in both Space & Station palettes!)
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		switch i {
		case 0:
			c.set(2, 3, 7)
			c.set(6, 6, 6)
		case 1:
			// Subtle 4-point twinkle bright star
			c.set(5, 2, 9)
			c.set(4, 2, 6)
			c.set(6, 2, 6)
			c.set(5, 1, 6)
			c.set(5, 3, 6)
			c.set(1, 6, 7)
		case 2:
			c.set(4, 5, 7)
			c.set(1, 1, 5)
		case 3:
			c.set(2, 1, 7)
			c.set(6, 5, 9)
			c.set(5, 5, 6)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 4..11: Seamless 32x16 (4x2) billowing Cobalt/Indigo Nebula Cloud Bank with Bayer dithering
	{
		c := newCanvas(32, 16)
		for y := 0; y < 16; y++ {
			for x := 0; x < 32; x++ {
				u := float64(x) * 2.0 * math.Pi / 32.0
				v := float64(y) * 2.0 * math.Pi / 16.0
				// Layered organic cloud density peaking gently in the vertical middle
				env := math.Sin(float64(y) * math.Pi / 15.0)
				wave := 0.55*math.Sin(u+0.7*math.Cos(v)) + 0.35*math.Cos(2.0*u-v) + 0.25*math.Sin(3.0*u+2.0*v)
				d := (env*1.15 + wave*0.65) + (bayer2x2(x, y)-0.5)*0.22
				switch {
				case d > 1.30:
					c.set(x, y, 6) // soft cyan nebula core
				case d > 1.02:
					c.set(x, y, 5) // luminous blue
				case d > 0.72:
					c.set(x, y, 4) // nebula indigo
				case d > 0.44:
					c.set(x, y, 3) // mid cobalt
				case d > 0.18:
					c.set(x, y, 2) // dark cobalt
				case d > -0.05:
					c.set(x, y, 1) // deep shadow mist
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 12..15: Hyperspace warp-in streaks (clean thin speed needles)
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		row := (i*2 + 1) & 7
		c.line(0, row, 7, row, uint8(6+(i&1)*3))
		c.set(6, row, 9)
		if i%2 == 0 {
			c.line(2, (row+4)&7, 7, (row+4)&7, 7)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 16..19: Distant Asteroid Field Silhouettes & space dust (low-contrast depth layer for Stage 1B!)
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		switch i {
		case 0:
			c.ellipse(3.5, 4.0, 2.5, 2.0, 13)
			c.set(2, 3, 14)
			c.set(3, 2, 14)
			c.set(4, 5, 2)
		case 1:
			c.ellipse(4.5, 3.0, 2.0, 1.8, 2)
			c.set(4, 2, 13)
			c.set(1, 6, 3)
			c.set(2, 6, 13)
		case 2:
			c.ellipse(4.0, 4.5, 3.0, 2.2, 2)
			c.ellipse(3.5, 4.0, 2.0, 1.5, 13)
			c.set(2, 3, 14)
			c.set(5, 5, 1)
		case 3:
			c.set(1, 2, 3)
			c.set(2, 2, 13)
			c.set(6, 5, 13)
			c.set(5, 5, 2)
			c.set(6, 4, 14)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 20..23: Distant orbital colony superstructure silhouettes
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		heights := [4]int{3, 6, 4, 7}
		top := 8 - heights[i]
		c.rect(0, top, 8, 8-top, 2)
		c.rect(1, top+1, 6, 8-top-1, 13)
		c.line(1, top+1, 6, top+1, 14)
		c.set(3, top+2, 15) // distant cyan docking beacon
		if heights[i] >= 6 {
			c.line(4, top-1, 4, top, 14) // antenna spire
		}
		out = append(out, c.packRowMajor()...)
	}

	// 24..31: Distant Ringed Gas Giant (32x16 = 4x2 tiles, finely shaded with crescent & tilted ring!)
	{
		c := newCanvas(32, 16)
		// Rear half of planetary ring (behind sphere)
		c.line(2, 11, 14, 7, 5)
		c.line(3, 12, 14, 8, 7)
		// Shaded gas giant sphere (top-left lit, bottom-right deep shadow)
		for y := 1; y < 15; y++ {
			for x := 9; x < 23; x++ {
				dx := float64(x) + 0.5 - 16.0
				dy := float64(y) + 0.5 - 8.0
				r := math.Hypot(dx, dy)
				if r > 6.5 {
					continue
				}
				// Spherical Lambert lighting from top-left
				light := (-dx*0.65 - dy*0.55) / 6.5
				band := math.Sin(dy*0.85) * 0.14
				v := light + band + (bayer2x2(x, y)-0.5)*0.15
				switch {
				case v > 0.42:
					c.set(x, y, 12) // bright ochre highlight
				case v > 0.08:
					c.set(x, y, 11) // warm mid ochre
				case v > -0.25:
					c.set(x, y, 10) // dark rim
				default:
					c.set(x, y, 1) // night shadow crescent
				}
			}
		}
		// Front sweeping tilted ring across planet equator
		c.line(1, 12, 30, 3, 6)
		c.line(2, 13, 30, 4, 8)
		c.line(6, 12, 26, 6, 9)
		out = append(out, c.packRowMajor()...)
	}

	return out
}

// bakeStationBGTiles creates 32 Stage 1A Exploding Space Station Escape tiles (Palette 0 = artStationPal):
//
//	0..3   : riveted metallic hull bulkheads (beveled, bolted, hatch, cracked/scorched breach seam)
//	4..7   : heavy structural girders (horizontal I-beam, vertical column, X-truss brace, junction)
//	8..11  : bold black-and-amber/yellow hazard warning stripes (top, bottom, diagonal, vertical pillar)
//	12..15 : reactor exhaust vents & plasma conduits (glowing grate, H-pipe, V-conduit, recessed vent)
//	16..19 : exploding hull breaches & red emergency alarm sconces (torn fiery wall, beacon, broken glass, slag)
//	20..27 : 32x16 (4x2 row-major) Station Reactor / Blast-Door Architectural Centerpiece
//	28..31 : ceiling & floor station deck trim (ceiling rib, upper cables, floor grating, floor strut)
func bakeStationBGTiles() []byte {
	out := make([]byte, 0, 32*32)

	// 0..3: Riveted Armored Bulkhead Plating
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		c.rect(0, 0, 8, 8, 3) // dark steel base
		c.rect(1, 1, 6, 6, 4) // mid bulkhead face
		c.line(0, 0, 7, 0, 6) // bright top bevel
		c.line(0, 0, 0, 7, 5) // left bevel
		c.line(0, 7, 7, 7, 2) // dark bottom seam
		c.line(7, 0, 7, 7, 2) // right seam
		// Corner rivets
		c.set(1, 1, 7)
		c.set(6, 1, 2)
		c.set(1, 6, 2)
		c.set(6, 6, 1)
		switch i {
		case 1: // Horizontal bolted seam plate
			c.line(1, 4, 6, 4, 2)
			c.line(1, 5, 6, 5, 5)
			c.set(2, 2, 6)
			c.set(5, 2, 6)
		case 2: // Recessed armored access hatch with cyan status dot
			c.rect(2, 2, 4, 4, 2)
			c.rect(3, 3, 2, 2, 3)
			c.set(5, 2, 15) // cyan telemetry LED
		case 3: // Scorched & cracked bulkhead with fiery inner seam!
			c.line(2, 1, 4, 4, 1)
			c.line(4, 4, 6, 6, 1)
			c.set(3, 2, 10)
			c.set(4, 4, 12)
			c.set(5, 5, 11)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 4..7: Heavy Structural Girders (transparent cutouts '0' so starfield & blasts show behind!)
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		switch i {
		case 0: // Horizontal flanged I-beam girder
			c.rect(0, 0, 8, 2, 5)
			c.line(0, 0, 7, 0, 6)
			c.rect(0, 6, 8, 2, 3)
			c.line(0, 7, 7, 7, 2)
			c.line(0, 2, 7, 2, 2)
			c.line(0, 5, 7, 5, 4)
			// Open web struts
			c.line(0, 2, 3, 5, 4)
			c.line(4, 5, 7, 2, 3)
		case 1: // Vertical support column girder
			c.rect(0, 0, 2, 8, 5)
			c.line(0, 0, 0, 7, 6)
			c.rect(6, 0, 2, 8, 3)
			c.line(7, 0, 7, 7, 2)
			c.line(2, 1, 5, 4, 4)
			c.line(5, 4, 2, 7, 3)
		case 2: // Open X-truss diagonal cross-brace
			c.line(0, 0, 7, 7, 5)
			c.line(1, 0, 7, 6, 3)
			c.line(7, 0, 0, 7, 4)
			c.line(6, 0, 0, 6, 2)
			c.rect(3, 3, 2, 2, 6) // center bolt gusset
		case 3: // Heavy steel truss junction hub
			c.rect(0, 0, 8, 8, 2)
			c.rect(1, 1, 6, 6, 4)
			c.line(1, 1, 6, 1, 6)
			c.rect(2, 2, 4, 4, 3)
			c.set(2, 2, 7)
			c.set(5, 2, 7)
			c.set(2, 5, 7)
			c.set(5, 5, 7)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 8..11: Bold Diagonal Caution Warning Stripes (black & amber/yellow hazard trim!)
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		switch i {
		case 0: // Upper hazard trim strip (diagonal yellow/black)
			c.rect(0, 0, 8, 8, 2)
			for y := 1; y < 7; y++ {
				for x := 0; x < 8; x++ {
					s := (x + y) & 7
					if s < 4 {
						col := uint8(13) // bright caution yellow
						if s == 3 || y == 6 {
							col = 8 // shaded amber edge
						}
						c.set(x, y, col)
					} else {
						c.set(x, y, 1) // dark stripe
					}
				}
			}
			c.line(0, 0, 7, 0, 6)
			c.line(0, 7, 7, 7, 2)
		case 1: // Alternating offset hazard strip (seamless companion)
			c.rect(0, 0, 8, 8, 2)
			for y := 1; y < 7; y++ {
				for x := 0; x < 8; x++ {
					s := (x + y + 4) & 7
					if s < 4 {
						col := uint8(13)
						if s == 3 || y == 6 {
							col = 8
						}
						c.set(x, y, col)
					} else {
						c.set(x, y, 1)
					}
				}
			}
			c.line(0, 0, 7, 0, 6)
			c.line(0, 7, 7, 7, 2)
		case 2: // Narrow bulkhead hazard stripe + steel lower half
			c.rect(0, 0, 8, 8, 4)
			for y := 1; y < 4; y++ {
				for x := 0; x < 8; x++ {
					if ((x + y) & 3) < 2 {
						c.set(x, y, 13)
					} else {
						c.set(x, y, 1)
					}
				}
			}
			c.line(0, 0, 7, 0, 6)
			c.line(0, 4, 7, 4, 2)
			c.line(0, 5, 7, 5, 5)
		case 3: // Vertical caution warning pillar
			c.rect(0, 0, 8, 8, 3)
			for y := 0; y < 8; y++ {
				for x := 2; x < 6; x++ {
					if ((x + y) & 3) < 2 {
						c.set(x, y, 13)
					} else {
						c.set(x, y, 1)
					}
				}
			}
			c.line(0, 0, 0, 7, 6)
			c.line(7, 0, 7, 7, 2)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 12..15: Reactor Exhaust Vents & Plasma Coolant Conduits
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		switch i {
		case 0: // Slotted exhaust vent with hot reactor glow inside!
			c.rect(0, 0, 8, 8, 3)
			c.rect(1, 1, 6, 6, 1)
			for _, y := range []int{1, 3, 5} {
				c.line(1, y, 6, y, 5)
				c.line(2, y+1, 5, y+1, 11) // red-orange exhaust glow
			}
			c.line(2, 4, 5, 4, 12)
		case 1: // Horizontal glowing coolant pipe
			c.rect(0, 0, 8, 8, 2)
			c.rect(0, 2, 8, 4, 14) // steel blue pipe
			c.line(0, 2, 7, 2, 15) // cyan specular pipe highlight
			c.line(0, 5, 7, 5, 1)
			c.rect(3, 1, 2, 6, 5) // pipe collar clamp
			c.line(3, 1, 3, 6, 6)
		case 2: // Vertical power conduit with red warning LED
			c.rect(0, 0, 8, 8, 2)
			c.rect(2, 0, 4, 8, 4)
			c.line(2, 0, 2, 7, 6)
			c.line(5, 0, 5, 7, 1)
			c.rect(1, 3, 6, 2, 5)
			c.set(3, 3, 11) // red conduit warning LED
		case 3: // Heavy steel cooling grate
			c.rect(0, 0, 8, 8, 4)
			for y := 1; y < 7; y += 2 {
				for x := 1; x < 7; x += 2 {
					c.set(x, y, 1)
					c.set(x+1, y, 10)
				}
			}
			c.line(0, 0, 7, 0, 6)
			c.line(0, 7, 7, 7, 2)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 16..19: Exploding Breach & Emergency Alarm Wall
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		switch i {
		case 0: // Jagged exploding hull breach glowing orange-red!
			c.rect(0, 0, 8, 8, 3)
			c.tri(1, 1, 7, 2, 4, 7, 10)
			c.tri(2, 2, 6, 3, 4, 6, 11)
			c.rect(3, 3, 2, 2, 12)
			c.set(4, 3, 13)
			c.line(0, 0, 7, 0, 5)
		case 1: // Pulsing crimson emergency alarm sconce!
			c.rect(0, 0, 8, 8, 3)
			c.rect(1, 1, 6, 6, 2)
			c.circle(4, 4, 2.6, 10)
			c.circle(4, 4, 1.8, 11)
			c.set(3, 3, 12)
			c.set(4, 3, 9) // bright white strobe glare
		case 2: // Shattered station viewport (dark space + cracked cyan glass rim)
			c.rect(0, 0, 8, 8, 4)
			c.rect(1, 1, 6, 6, 0)
			c.line(1, 1, 3, 3, 15)
			c.line(6, 5, 5, 6, 14)
			c.set(5, 2, 9) // star outside window
		case 3: // Molten torn hull edge (left-facing torn blast debris)
			c.rect(0, 0, 5, 8, 2)
			c.rect(0, 1, 4, 6, 3)
			c.line(4, 0, 6, 3, 11)
			c.line(5, 3, 4, 7, 12)
			c.set(5, 2, 13)
			c.set(5, 5, 10)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 20..27: 32x16 (4x2) Station Reactor / Blast-Bay Module Architectural Centerpiece
	{
		c := newCanvas(32, 16)
		// Outer armored frame
		c.rect(0, 0, 32, 16, 3)
		c.rect(1, 1, 30, 14, 4)
		c.line(0, 0, 31, 0, 6)
		c.line(0, 15, 31, 15, 2)
		// Left & right cooling fins
		for _, rx := range []int{2, 24} {
			c.rect(rx, 2, 6, 12, 2)
			for y := 3; y <= 11; y += 2 {
				c.line(rx+1, y, rx+4, y, 5)
				c.line(rx+1, y+1, rx+4, y+1, 10)
			}
		}
		// Central glowing reactor chamber
		c.rect(10, 2, 12, 12, 1)
		c.ellipse(16, 8, 4.8, 4.8, 10)
		c.ellipse(16, 8, 3.6, 3.6, 11)
		c.ellipse(16, 8, 2.2, 2.2, 12)
		c.circle(15.5, 7.5, 1.2, 13)
		// Armored ribs across reactor window
		c.line(10, 2, 21, 2, 6)
		c.line(10, 13, 21, 13, 2)
		c.line(16, 2, 16, 4, 5)
		c.line(16, 11, 16, 13, 5)
		// Telemetry cyan status lamps
		c.set(9, 4, 15)
		c.set(9, 11, 15)
		c.set(22, 4, 15)
		c.set(22, 11, 15)
		out = append(out, c.packRowMajor()...)
	}

	// 28..31: Ceiling & Floor Station Deck Trim
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		switch i {
		case 0: // Ceiling heavy armored rib
			c.rect(0, 0, 8, 6, 3)
			c.rect(1, 1, 6, 4, 4)
			c.line(0, 6, 7, 6, 6)
			c.line(0, 7, 7, 7, 2)
			c.set(3, 3, 15)
		case 1: // Ceiling recessed cable conduit
			c.rect(0, 0, 8, 5, 2)
			c.line(0, 2, 7, 2, 14)
			c.line(0, 3, 7, 3, 5)
			c.line(0, 5, 7, 5, 4)
			c.line(0, 6, 7, 6, 1)
		case 2: // Floor armored deck grating
			c.rect(0, 0, 8, 2, 6)
			c.line(0, 0, 7, 0, 7)
			c.rect(0, 2, 8, 6, 3)
			for x := 1; x < 7; x += 2 {
				c.line(x, 3, x, 6, 1)
			}
			c.line(0, 7, 7, 7, 2)
		case 3: // Floor heavy deck support strut
			c.rect(0, 0, 8, 2, 5)
			c.line(0, 0, 7, 0, 6)
			c.rect(0, 2, 8, 6, 2)
			c.tri(0, 2, 7, 2, 4, 7, 4)
			c.line(1, 2, 4, 6, 5)
		}
		out = append(out, c.packRowMajor()...)
	}

	return out
}

// bakeEarthReentryBGTiles creates 128 Stage 2 Earth Orbital & Atmospheric Re-Entry tiles (Palette 0):
// Works seamlessly with BOTH artEarthOrbitPal (Stage 2A blue-and-green Earth) and artReentryPal (Stage 2B
// blazing incandescent orange/amber re-entry firestorm over sunlit blue Earth oceans & green/tan continents!).
//
//	0..3    ( 4): Upper orbital stars (become dark crimson sky sparks during re-entry)
//	4..7    ( 4): Smooth horizontal atmospheric glow / thermal heat-wave haze bands (stepped density)
//	8..15   ( 8): Sleek supersonic re-entry plasma friction streaks (horizontal & angled speed needles)
//	16..23  ( 8): Seamless 32x16 (4x2) continuous billowing atmospheric cloud / re-entry plasma deck
//	24..63  (40): 160x16 (20x2 row-major) FULL-WIDTH Curved Earth Atmospheric Horizon Left Half-Arc
//	              (cols 0..19 normal + cols 20..39 HFlip reversed = seamless 320px edge-to-edge Earth!)
//	64..67  ( 4): Silky-smooth Earth Ocean tiles (cobalt base + subtle sunlit wave glints; stay blue in re-entry!)
//	68..99  (32): 64x32 (8x4 row-major) Lush Green & Warm Tan Earth Continent Patch (seamless cobalt ocean edges!)
//	100..115(16): 64x16 (8x2 row-major) Swirling White Earth Cloud Band (seamless cobalt ocean edges!)
//	116..127(12): 3 x 16x16 (2x2 each) Burning Satellite Debris & Entry Wreckage BG tiles
func bakeEarthReentryBGTiles() []byte {
	out := make([]byte, 0, 128*32)

	// 0..3: Upper orbital starfield (indices 5, 7 -> stars in orbit, glowing sparks in re-entry!)
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		switch i {
		case 0:
			c.set(2, 2, 7)
			c.set(6, 5, 5)
		case 1:
			c.set(5, 3, 7)
			c.set(1, 6, 6)
		case 2:
			c.set(3, 5, 6)
			c.set(6, 1, 7)
		case 3:
			c.set(1, 2, 5)
			c.set(4, 6, 7)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 4..7: Silky-smooth atmospheric airglow & thermal mist ribbons (zero blocky stair-step seams!)
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		for y := 0; y < 8; y++ {
			// Gentle wispy horizontal atmospheric airglow that peaks softly near bottom of strip
			baseDensity := (float64(i)*0.18 + float64(y)/48.0) - 0.12
			for x := 0; x < 8; x++ {
				wisp := 0.10*math.Sin(float64(x)*math.Pi/4.0+float64(i)*1.3) + 0.06*math.Cos(float64(y)*0.8)
				v := baseDensity + wisp
				if v > 0.56+bayer2x2(x, y)*0.30 {
					c.set(x, y, 5)
				} else if v > 0.28+bayer2x2(x, y)*0.34 {
					c.set(x, y, 4)
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 8..15: 45-degree Diagonal (TL -> BR) Supersonic Re-Entry Plasma Streaks (Gaiares Stage 2 feel!)
	// 8..11 form a seamless 16x16 (2x2 row-major) 45-deg diagonal streak sheet (wraps H+V!).
	// 12..15 provide 4 varied sparse 8x8 diagonal friction needles & glowing ember sparks.
	{
		c := newCanvas(16, 16)
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				d := (x - y + 16) & 15
				s := (x + y) & 15
				switch d {
				case 3:
					if s >= 2 && s <= 11 {
						if s >= 7 && s <= 9 {
							c.set(x, y, 7) // hot white-gold needle core
						} else if s >= 5 {
							c.set(x, y, 15) // yellow-white plasma streak
						} else {
							c.set(x, y, 14) // fiery orange trail
						}
					}
				case 11:
					if s >= 8 && s <= 14 {
						if s >= 12 {
							c.set(x, y, 15)
						} else {
							c.set(x, y, 14)
						}
					}
				case 12:
					if s >= 10 && s <= 13 && ((x+y)&1) == 0 {
						c.set(x, y, 4)
					}
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		off := (i * 2) & 7
		for k := 0; k < 5; k++ {
			x := (off + k) & 7
			y := k + 1
			if y < 8 {
				col := uint8(14)
				if k == 3 {
					col = 15
				} else if k == 4 && (i&1) == 0 {
					col = 7
				}
				c.set(x, y, col)
			}
		}
		if i%2 == 1 {
			c.set((off+5)&7, 6, 4)
			c.set((off+1)&7, 0, 13)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 16..23: Seamless 32x16 (4x2) Soft Feathered High-Altitude Cloud / Re-Entry Plasma Veil!
	// Gently feathered top & bottom edges with multi-scale organic lobes (zero stiff sawtooth wall!).
	{
		c := newCanvas(32, 16)
		for y := 0; y < 16; y++ {
			for x := 0; x < 32; x++ {
				u := float64(x) * 2.0 * math.Pi / 32.0
				// Soft vertical bell envelope peaking softly near y=7.5 with organic cloud puffs
				centerY := 7.8 + 1.6*math.Sin(u+0.4) + 0.9*math.Cos(2.0*u-0.3)
				halfThick := 4.4 + 1.2*math.Cos(u-0.7) + 0.6*math.Sin(3.0*u)
				dist := math.Abs(float64(y)+0.5-centerY) / math.Max(1.8, halfThick)
				swirl := 0.14 * math.Sin(u+float64(y)*0.45)
				d := (1.0 - dist) + swirl + (bayer2x2(x, y)-0.5)*0.24
				switch {
				case d > 0.68 && float64(y) <= centerY+0.5:
					c.set(x, y, 7) // luminous sunlit cloud crest / incandescent plasma core
				case d > 0.44:
					c.set(x, y, 6) // silver-white cloud / amber plasma veil
				case d > 0.22:
					c.set(x, y, 5) // atmospheric cyan / fiery orange glow
				case d > 0.04:
					c.set(x, y, 4) // feathered outer airglow / crimson mist
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 24..63: 160x16 (20x2 row-major) FULL-SCREEN Curved Earth Atmospheric Horizon Left Half-Arc!
	// Sweeps cleanly across all 20 left columns (mirror via HFlip for full 40-col = 320px curved Earth!).
	// Zero slope at x=159 (crest), smoothly kisses y=14.6 at x=0, and blends SEAMLESSLY into cobalt ocean (2)!
	{
		c := newCanvas(160, 16)
		for x := 0; x < 160; x++ {
			t := float64(159-x) / 159.0
			hy := 2.6 + 11.8*t*t
			for y := 0; y < 16; y++ {
				dy := float64(y) + 0.5 - hy
				dith := (bayer2x2(x, y) - 0.5) * 0.50
				switch {
				case dy < -3.0+dith:
					// Space / upper sky above Earth limb (index 0)
				case dy < -1.3+dith:
					c.set(x, y, 4) // outer atmospheric blue limb halo -> fiery orange glow in re-entry
				case dy < -0.1:
					c.set(x, y, 5) // bright cyan atmospheric limb -> incandescent plasma rim
				case dy < 0.8:
					c.set(x, y, 7) // razor-bright sunlit Earth horizon line!
				case dy < 2.6+dith:
					c.set(x, y, 3) // sunlit azure upper Earth ocean!
				case dy < 6.4+dith:
					c.set(x, y, 2) // rich cobalt Earth ocean!
				default:
					// Seamless cobalt base (2) with zero horizontal dither seam against ocean tiles 64..67!
					c.set(x, y, 2)
					if y == 13 && ((x+4)%19 == 0 || (x+4)%19 == 1) {
						c.set(x, y, 3)
					} else if y == 14 && (x%17 == 6 || x%17 == 7) {
						c.set(x, y, 1)
					}
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 64..67: 4 Calm Silky-Smooth Earth Ocean Tiles (rich cobalt '2' base + ultra-delicate orbital wave glints!)
	// Matches the ocean borders of horizon (24..63), continents (68..99), and cloud bands (100..115) seamlessly!
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		c.rect(0, 0, 8, 8, 2) // calm rich cobalt ocean
		switch i {
		case 0:
			c.line(2, 2, 3, 2, 3) // delicate sunlit azure glint
			c.line(5, 6, 6, 6, 1) // subtle deep-water trough
		case 1:
			c.line(1, 5, 3, 5, 1)
		case 2:
			c.line(4, 3, 5, 3, 3)
			c.set(1, 6, 1)
		case 3:
			c.line(2, 4, 4, 4, 1)
			c.set(6, 1, 3)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 68..99: 64x32 (8x4 row-major) Lush Green & Warm Tan Earth Continent Patch over seamless cobalt Ocean!
	{
		c := newCanvas(64, 32)
		c.rect(0, 0, 64, 32, 2) // exact seamless cobalt ocean base matching 64..67!
		// Subtle matching horizontal wave glints in open water
		for wy := 2; wy < 31; wy += 5 {
			wx := (wy * 7) % 58
			c.line(wx, wy, wx+2, wy, 3)
			c.line((wx+29)%60, wy+2, (wx+29)%60+2, wy+2, 1)
		}
		for y := 0; y < 32; y++ {
			for x := 0; x < 64; x++ {
				// Main organic Earth continent + eastern archipelago island
				dx1 := (float64(x) - 25.0) / 19.0
				dy1 := (float64(y) - 16.0) / 11.0
				ang1 := math.Atan2(dy1, dx1)
				rad1 := math.Hypot(dx1, dy1) + 0.18*math.Sin(3.0*ang1+0.6) + 0.12*math.Cos(5.0*ang1-0.4)

				dx2 := (float64(x) - 51.0) / 8.5
				dy2 := (float64(y) - 18.0) / 6.5
				ang2 := math.Atan2(dy2, dx2)
				rad2 := math.Hypot(dx2, dy2) + 0.16*math.Sin(4.0*ang2+1.1)

				dist := rad1
				if rad2 < dist {
					dist = rad2
				}

				dith := (bayer2x2(x, y) - 0.5) * 0.08
				if dist < 1.12+dith {
					if dist >= 0.96+dith {
						c.set(x, y, 3) // shallow turquoise-azure coastal shelf
					} else {
						arid := (float64(y)-14.0)*0.04 + 0.25*math.Sin(float64(x)*0.18+float64(y)*0.12)
						inland := 1.0 - dist
						switch {
						case inland > 0.40 && arid > 0.04:
							if inland > 0.56 && bayer2x2(x, y) > 0.35 {
								c.set(x, y, 12) // bright sunlit desert tan
							} else {
								c.set(x, y, 11) // warm savanna / ochre highlands
							}
						case inland > 0.26 && arid > -0.10:
							c.set(x, y, 10) // sunlit highland green
						case inland > 0.12:
							c.set(x, y, 9) // lush emerald Earth landmass
						default:
							c.set(x, y, 8) // deep coastal forest green
						}
					}
				}

				// Delicate diagonal swirling white cloud wisp drifting across top-right corner
				cdx := (float64(x) - 38.0) / 14.0
				cdy := (float64(y) - 9.0 - 2.2*math.Sin(float64(x)*0.16)) / 2.8
				cd := math.Hypot(cdx, cdy) + (bayer2x2(x, y)-0.5)*0.22
				if cd < 0.62 {
					c.set(x, y, 7)
				} else if cd < 0.88 {
					c.set(x, y, 6)
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 100..115: 64x16 (8x2 row-major) Swirling White Earth Cloud Band over seamless cobalt Ocean!
	{
		c := newCanvas(64, 16)
		c.rect(0, 0, 64, 16, 2) // exact seamless cobalt ocean base matching 64..67!
		for y := 0; y < 16; y++ {
			for x := 0; x < 64; x++ {
				// Soft edge fade at x=0..4 and x=59..63 so cloud band feathers out naturally!
				edgeFade := 1.0
				if x < 6 {
					edgeFade = float64(x) / 6.0
				} else if x > 57 {
					edgeFade = float64(63-x) / 6.0
				}
				spineY := 8.0 + 3.2*math.Sin(float64(x)*0.11+0.4)
				distBand := math.Abs(float64(y)+0.5-spineY) / (2.8 + 1.2*math.Sin(float64(x)*0.22))
				sdx := (float64(x) - 34.0) / 9.5
				sdy := (float64(y) - 8.0) / 5.0
				sr := math.Hypot(sdx, sdy)
				sang := math.Atan2(sdy, sdx)
				swirl := math.Sin(2.0*sang+sr*3.2)*0.32 + (1.0 - sr)

				d := math.Max(1.0-distBand, swirl*0.92)*edgeFade + (bayer2x2(x, y)-0.5)*0.24
				if d > 0.56 {
					c.set(x, y, 7) // bright crisp white cloud top
				} else if d > 0.24 {
					c.set(x, y, 6) // soft cloud shadow
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 116..127: 3 x 16x16 (2x2 each) Burning Satellite Debris & Entry Wreckage BG Tiles
	for i := 0; i < 3; i++ {
		c := newCanvas(16, 16)
		switch i {
		case 0: // Broken solar wing fragment trailing fiery re-entry plasma!
			c.line(8, 3, 15, 0, 14)
			c.line(9, 5, 15, 2, 15)
			c.line(7, 7, 14, 4, 4)
			c.tri(2, 11, 8, 4, 11, 9, 13)
			c.line(4, 10, 8, 6, 15)
			c.line(3, 12, 10, 10, 14)
			c.set(3, 11, 7)
		case 1: // Tumbling satellite hull chunk with glowing leading plasma bow
			c.line(7, 5, 15, 2, 5)
			c.line(8, 7, 15, 5, 14)
			c.circle(6, 9, 4.0, 13)
			c.circle(5, 10, 2.5, 14)
			c.set(3, 11, 15)
			c.set(4, 10, 7)
		case 2: // Superheated burning satellite truss shard
			c.line(6, 6, 15, 2, 4)
			c.line(6, 7, 14, 4, 14)
			c.line(5, 8, 12, 6, 15)
			c.line(2, 5, 10, 12, 13)
			c.circle(4.5, 8.5, 2.2, 15)
			c.set(4, 8, 7)
		}
		out = append(out, c.packRowMajor()...)
	}

	return out
}

// bakeVoidBGTiles creates 64 Stage 3 Singularity Horizon + Earth Dawn Ending tiles (Palette 0):
//
//	0..7   ( 8): Gravity-warped star streaks pulled toward the singularity
//	8..15  ( 8): Seamless 32x16 (4x2) soft violet cosmic nebula swirls
//	16..23 ( 8): Electric cyan & lavender singularity plasma static / void dust
//	24..43 (20): Seamless Top-Left Quadrant of 96x96 (12x12) Gravity-Lensing Halo around 64x64 Black Hole!
//	             - 24..35 (12): top 2 rows x 6 cols (row-major: r=0 -> 24..29, r=1 -> 30..35)
//	             - 36..43 ( 8): left 2 cols x 4 inner rows (row-major: r=2..5, c=0..1 -> 36+2*(r-2)+c)
//	             Mirror across X (HFlip) and Y (VFlip) for an UNBROKEN circular 96x96 lensing halo!
//	44..47 ( 4): Horizontal Singularity Equatorial Accretion Jets (extending left/right of halo)
//	48..63 (16): Earth Dawn Ending tiles (48..51 sunrise gradient, 52..59 4x2 clouds, 60..63 orbital ring)
func bakeVoidBGTiles() []byte {
	out := make([]byte, 0, 64*32)

	// 0..7: Gravity-warped star streaks
	for i := 0; i < 8; i++ {
		c := newCanvas(8, 8)
		y := (i * 3) & 7
		c.line(1, y, 5, y, uint8(5+(i&1)*2))
		c.set(5, y, 9)
		if i%2 == 0 {
			c.line(3, (y+4)&7, 6, (y+4)&7, 14)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 8..15: Seamless 32x16 (4x2) Ethereal Cosmic Indigo-Violet Mist Veil (feathered softly, zero blobs!)
	{
		c := newCanvas(32, 16)
		for y := 0; y < 16; y++ {
			for x := 0; x < 32; x++ {
				u := float64(x) * 2.0 * math.Pi / 32.0
				// Gentle low-amplitude horizontal cosmic ribbon with soft feathered borders
				midY := 7.8 + 1.5*math.Sin(u) + 0.7*math.Cos(2.0*u+0.9)
				dist := math.Abs(float64(y)+0.5-midY) / 5.4
				wisp := 0.22*math.Sin(u+float64(y)*0.35) + 0.12*math.Cos(2.0*u-float64(y)*0.25)
				val := (1.0 - dist) + wisp + (bayer2x2(x, y)-0.5)*0.32
				switch {
				case val > 0.78:
					c.set(x, y, 3) // luminous cosmic purple core
				case val > 0.48:
					c.set(x, y, 2) // deep indigo nebula
				case val > 0.22:
					c.set(x, y, 1) // subtle outer violet mist
				}
			}
		}
		// Subtle distant stardust pinpoints embedded in the veil
		c.set(5, 6, 5)
		c.set(17, 9, 14)
		c.set(26, 7, 6)
		out = append(out, c.packRowMajor()...)
	}

	// 16..23: Electric static horizon mist & void dust
	for i := 0; i < 8; i++ {
		c := newCanvas(8, 8)
		c.set((i*3)&7, (i*5)&7, 7)
		c.set((i*5+2)&7, (i*3+1)&7, 9)
		c.set((i*7+1)&7, (i*2+4)&7, 14)
		if i%2 == 1 {
			c.line(1, (i*2)&7, 4, (i*2+1)&7, 6)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 24..43: 20-tile Top-Left Quarter Border of a 96x96 (12x12) Continuous Gravity-Lensing Halo!
	// Drawn on a 48x48 canvas whose bottom-right corner (48,48) is the exact Black Hole center.
	// Inner edge (r=31..35) smoothly continues the Black Hole's feathered indigo corona -> ZERO square seam!
	{
		c := newCanvas(48, 48)
		for y := 0; y < 48; y++ {
			for x := 0; x < 48; x++ {
				dx := float64(x) + 0.5 - 48.0
				dy := float64(y) + 0.5 - 48.0
				r := math.Hypot(dx, dy)
				ang := math.Atan2(dy, dx)
				wobble := math.Sin(ang*6.0) * 0.60
				rw := r + wobble
				dith := bayer2x2(x, y)
				switch {
				case r < 31.8:
					// Soft indigo corona bridging seamlessly right up to the 64x64 Black Hole edge!
					if dith > 0.35 {
						c.set(x, y, 2)
					} else {
						c.set(x, y, 1)
					}
				case math.Abs(rw-34.0) < 1.0:
					c.set(x, y, 6) // bright electric cyan inner Einstein ring
				case math.Abs(rw-34.0) < 2.6 && dith > 0.28:
					c.set(x, y, 3) // soft violet glow surrounding inner ring
				case r < 39.2 && dith > 0.55:
					c.set(x, y, 1) // subtle warped void halo continuity
				case math.Abs(rw-40.4) < 0.85:
					c.set(x, y, 14) // mid gravity distortion ring
				case math.Abs(rw-40.4) < 2.0 && dith > 0.42:
					c.set(x, y, 2)
				case math.Abs(rw-45.6) < 0.75:
					c.set(x, y, 5) // outer lavender gravity ripple
				case math.Abs(rw-45.6) < 1.7 && dith > 0.52:
					c.set(x, y, 13)
				}
			}
		}
		// Pack top 2 rows x 6 cols (12 tiles: 24..35)
		for ty := 0; ty < 2; ty++ {
			for tx := 0; tx < 6; tx++ {
				out = append(out, c.packTile(tx*8, ty*8)...)
			}
		}
		// Pack left 2 cols x inner 4 rows (8 tiles: 36..43)
		for ty := 2; ty < 6; ty++ {
			for tx := 0; tx < 2; tx++ {
				out = append(out, c.packTile(tx*8, ty*8)...)
			}
		}
	}

	// 44..47: 4 Horizontal Singularity Accretion Horizon Beams (equatorial lensing jets)
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		for x := 0; x < 8; x++ {
			if ((x + i) & 1) == 0 {
				c.set(x, 2, 4)
				c.set(x, 5, 4)
			}
			c.set(x, 3, 6)
			if (x+i)%3 == 0 {
				c.set(x, 4, 8)
			} else {
				c.set(x, 4, 14)
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 48..51: Earth Dawn Ending Sky Gradient Bands (4 smooth sunrise steps with artDawnPal!)
	{
		bandCols := [4][2]uint8{
			{1, 2}, // upper deep azure -> morning sky
			{2, 3}, // morning sky -> sunlit sky
			{3, 4}, // sunlit sky -> bright cyan horizon
			{7, 8}, // sunrise peach -> golden dawn glow!
		}
		for i := 0; i < 4; i++ {
			c := newCanvas(8, 8)
			for y := 0; y < 8; y++ {
				t := float64(y) / 7.0
				for x := 0; x < 8; x++ {
					if t > bayer2x2(x, y) {
						c.set(x, y, bandCols[i][1])
					} else {
						c.set(x, y, bandCols[i][0])
					}
				}
			}
			out = append(out, c.packRowMajor()...)
		}
	}

	// 52..59: 32x16 (4x2) Sunlit Earth Dawn Ending Clouds (artDawnPal: 5, 6, 7, 9, 14)
	{
		c := newCanvas(32, 16)
		for y := 0; y < 16; y++ {
			for x := 0; x < 32; x++ {
				u := float64(x) * 2.0 * math.Pi / 32.0
				topCurve := 6.5 + 2.8*math.Sin(u) + 1.4*math.Cos(2.0*u+0.7)
				dy := float64(y) - topCurve
				dith := (bayer2x2(x, y) - 0.5) * 0.65
				if dy >= 0 {
					switch {
					case dy < 1.5+dith:
						c.set(x, y, 9) // sunlit golden-white top rim
					case dy < 3.6+dith:
						c.set(x, y, 6) // bright crisp white cloud body
					case dy < 6.0+dith:
						c.set(x, y, 5) // soft blue-silver cloud
					case dy < 8.0+dith:
						c.set(x, y, 7) // warm sunrise peach underside
					default:
						c.set(x, y, 14) // cloud base shadow
					}
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}

	// 60..63: Peaceful Saved Orbital Colony Ring & Green Earth Horizon Arc (artDawnPal)
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		// Sunlit orbital ring girder floating peacefully above dawn sky
		c.line(0, 2, 7, 2, 12)
		c.line(0, 3, 7, 3, 11)
		c.line(0, 4, 7, 4, 13)
		if i == 1 || i == 3 {
			c.rect(2, 1, 4, 4, 11)
			c.line(2, 1, 5, 1, 12)
			c.set(3, 2, 15) // golden dawn glint
		}
		// Tranquil green-and-gold Earth horizon glint along bottom
		c.line(0, 6, 7, 6, 15)
		c.line(0, 7, 7, 7, 10)
		out = append(out, c.packRowMajor()...)
	}

	return out
}

// bakeBlackHoleFrames renders framesCount frames of a 64x64 (8x8 tiles = 64 tiles/frame)
// swirling relativistic Singularity Black Hole accretion disc (Palette 0 = artSingularityPal).
func bakeBlackHoleFrames(framesCount int) []byte {
	out := make([]byte, 0, framesCount*64*32)
	for f := 0; f < framesCount; f++ {
		c := newCanvas(64, 64)
		phase := float64(f) * (2.0 * math.Pi / float64(framesCount))
		for y := 0; y < 64; y++ {
			for x := 0; x < 64; x++ {
				dx := float64(x) + 0.5 - 32.0
				dy := float64(y) + 0.5 - 32.0
				r := math.Hypot(dx, dy)
				ang := math.Atan2(dy, dx)

				// Pure pitch-black event horizon core!
				if r < 10.6 {
					c.set(x, y, 10)
					continue
				}
				// Blinding Einstein photon ring right outside the event horizon!
				if r < 12.6 {
					if dx < 2.0 {
						c.set(x, y, 9) // Doppler-brightened blinding white approaching rim
					} else {
						c.set(x, y, 15) // golden-white receding photon rim
					}
					continue
				}
				if r > 31.6 {
					// Continue the exact circular 96x96 Einstein lensing rings (r=34.0, r=40.4)
					// cleanly across the 64x64 corners so there is ZERO square cut-off seam!
					rw := r + math.Sin(ang*6.0)*0.60
					dith := bayer2x2(x, y)
					switch {
					case math.Abs(rw-34.0) < 1.0:
						c.set(x, y, 6)
					case math.Abs(rw-34.0) < 2.6 && dith > 0.28:
						c.set(x, y, 3)
					case r < 39.2 && dith > 0.55:
						c.set(x, y, 1)
					case math.Abs(rw-40.4) < 0.85:
						c.set(x, y, 14)
					case math.Abs(rw-40.4) < 2.0 && dith > 0.42:
						c.set(x, y, 2)
					}
					continue
				}

				// 3-arm logarithmic rotating spiral accretion vortex!
				spiral := math.Sin(3.0*ang + r*0.38 - phase)
				// Tilted relativistic equatorial plasma disc (brighter on approaching left side!)
				tiltY := dy + dx*0.18
				band := math.Exp(-math.Pow(tiltY/4.6, 2.0)) * math.Exp(-math.Pow((r-17.2)/10.5, 2.0))
				// Warped gravitational lensing upper & lower halo arch over the black sphere
				halo := math.Exp(-math.Pow((r-15.2)/3.2, 2.0)) * (0.55 + 0.45*math.Abs(math.Sin(ang)))
				doppler := 1.0 - 0.16*(dx/32.0)
				// Smooth circular radial taper near r = 24..31.5 so spiral arms NEVER clip at the 64x64 box!
				edgeFade := 1.0
				if r > 23.0 {
					edgeFade = math.Max(0.0, 1.0-(r-23.0)/8.6)
				}

				intensity := (spiral*0.48+band*1.30+halo*0.65)*doppler*edgeFade - (r-12.6)*0.036 + (bayer2x2(x, y)-0.5)*0.12
				switch {
				case intensity > 0.90:
					c.set(x, y, 9) // blinding white accretion core
				case intensity > 0.60:
					c.set(x, y, 8) // incandescent accretion gold
				case intensity > 0.34:
					c.set(x, y, 12) // hot accretion orange
				case intensity > 0.12:
					if spiral > 0.25 {
						c.set(x, y, 7) // electric cyan plasma filament
					} else {
						c.set(x, y, 11) // deep accretion amber
					}
				case intensity > -0.10:
					c.set(x, y, 6) // electric cyan outer rim
				case intensity > -0.32:
					c.set(x, y, 4) // violet plasma swirl
				case intensity > -0.52:
					c.set(x, y, 2) // deep indigo outer corona
				case r < 31.6 && bayer2x2(x, y) > 0.35:
					c.set(x, y, 1) // smooth outer corona bridging into 96x96 lensing halo!
				}
			}
		}
		out = append(out, c.packRowMajor()...)
	}
	return out
}

// bakeCutsceneTiles creates 48 crisp widescreen cutscene tiles (Palette 1):
//
//	0..3   : letterbox border & cyan-beveled panel frame edges
//	4..19  : 32x32 Anime Pilot Helmet Visor Portrait (4x4 tiles, row-major)
//	20..35 : 32x32 Tactical Orbital Singularity Radar Diagram (4x4 tiles, row-major)
//	36..47 : 48x16 Hangar Catapult Launch Rail (6x2 tiles, row-major)
func bakeCutsceneTiles() []byte {
	out := make([]byte, 0, 48*32)

	// 0..3: Letterbox & dialogue panel border tiles
	for i := 0; i < 4; i++ {
		c := newCanvas(8, 8)
		switch i {
		case 0: // Solid dark bar fill
			c.rect(0, 0, 8, 8, 1)
		case 1: // Top cyan bevel line
			c.rect(0, 0, 8, 8, 1)
			c.line(0, 1, 7, 1, 8)
			c.line(0, 2, 7, 2, 7)
			c.line(0, 0, 7, 0, 2)
		case 2: // Bottom cyan bevel line
			c.rect(0, 0, 8, 8, 1)
			c.line(0, 5, 7, 5, 7)
			c.line(0, 6, 7, 6, 8)
			c.line(0, 7, 7, 7, 2)
		case 3: // Vertical side frame bar
			c.rect(0, 0, 8, 8, 1)
			c.line(2, 0, 2, 7, 7)
			c.line(3, 0, 3, 7, 8)
		}
		out = append(out, c.packRowMajor()...)
	}

	// 4..19: 32x32 Macross Plus / Gaiares Anime Pilot Visor Portrait
	{
		c := newCanvas(32, 32)
		c.rect(0, 0, 32, 32, 2)
		c.rect(1, 1, 30, 30, 1)
		// Subtle cockpit backdrop scanlines
		for y := 2; y < 30; y += 3 {
			c.line(2, y, 29, y, 2)
		}
		// Armored flight suit shoulders & harness straps
		c.tri(2, 31, 16, 19, 30, 31, 3)
		c.tri(5, 31, 16, 22, 27, 31, 4)
		c.line(7, 30, 13, 22, 11) // orange flight harness
		c.line(8, 30, 14, 22, 12)
		c.line(25, 30, 19, 22, 11)
		c.line(24, 30, 18, 22, 12)
		// Sculpted aero flight helmet dome
		c.circle(16, 13, 9.6, 3)
		c.circle(16, 12.5, 8.6, 4)
		c.circle(15, 10.5, 6.8, 5)
		c.line(15, 4, 17, 4, 6) // helmet crown specular
		// Red squadron stripe on helmet crest
		c.rect(15, 4, 2, 5, 15)
		// Reflective curved cyan-gold fighter visor
		c.ellipse(16, 14.2, 7.8, 4.2, 1)
		c.ellipse(16, 14.0, 7.2, 3.6, 7)
		c.ellipse(16, 13.4, 5.8, 2.5, 8)
		c.line(11, 12, 18, 12, 9) // sharp anime visor glare
		c.line(13, 13, 16, 13, 6)
		c.line(20, 13, 22, 13, 9)
		// Breath mask & chin guard + comms boom mic
		c.rect(11, 18, 10, 5, 2)
		c.rect(12, 19, 8, 3, 3)
		c.rect(14, 19, 4, 2, 5)
		c.line(21, 17, 18, 20, 12) // comms mic boom
		// Crisp HUD frame border with corner ticks
		c.line(0, 0, 31, 0, 8)
		c.line(0, 31, 31, 31, 8)
		c.line(0, 0, 0, 31, 8)
		c.line(31, 0, 31, 31, 8)
		c.set(2, 2, 14) // comms active green LED
		c.set(3, 2, 14)
		out = append(out, c.packRowMajor()...)
	}

	// 20..35: 32x32 Tactical Orbital Singularity Radar
	{
		c := newCanvas(32, 32)
		c.rect(0, 0, 32, 32, 1)
		// Tactical grid crosshairs
		c.line(16, 2, 16, 29, 2)
		c.line(2, 16, 29, 16, 2)
		c.line(6, 6, 25, 25, 2)
		c.line(25, 6, 6, 25, 2)
		// Radar rings
		for a := 0; a < 48; a++ {
			ang := float64(a) * 2.0 * math.Pi / 48.0
			c.set(16+int(math.Round(math.Cos(ang)*12)), 16+int(math.Round(math.Sin(ang)*12)), 7)
			c.set(16+int(math.Round(math.Cos(ang)*7)), 16+int(math.Round(math.Sin(ang)*7)), 13)
		}
		// Radar sweep ray
		c.line(16, 16, 25, 8, 14)
		// Pulsing crimson singularity anomaly + target lock brackets
		c.circle(16, 16, 4.0, 15)
		c.circle(16, 16, 2.2, 11)
		c.circle(16, 16, 1.0, 12)
		c.line(10, 10, 12, 10, 6)
		c.line(10, 10, 10, 12, 6)
		c.line(22, 22, 20, 22, 6)
		c.line(22, 22, 22, 20, 6)
		// Frame border
		c.line(0, 0, 31, 0, 14)
		c.line(0, 31, 31, 31, 14)
		c.line(0, 0, 0, 31, 14)
		c.line(31, 0, 31, 31, 14)
		out = append(out, c.packRowMajor()...)
	}

	// 36..47: 48x16 Hangar Catapult Launch Rail (6x2 tiles)
	{
		c := newCanvas(48, 16)
		// Structural deck & rail track
		c.rect(0, 5, 48, 10, 2)
		c.rect(0, 7, 48, 5, 3)
		c.line(0, 5, 47, 5, 6)
		c.line(0, 6, 47, 6, 4)
		c.line(0, 12, 47, 12, 1)
		for x := 0; x < 48; x += 8 {
			c.rect(x+1, 6, 4, 2, 12) // bright amber launch guide lamps
			c.set(x+2, 6, 6)
			c.line(x, 12, x+5, 15, 4)   // diagonal deck support rib
			c.line(x+1, 12, x+6, 15, 5) // highlight rib
			c.set(x+6, 9, 8)            // cyan electromagnetic rail coil
		}
		out = append(out, c.packRowMajor()...)
	}

	return out
}

// bakeTitleEmblem builds a dramatic sculpted 192x24 (24x3 = 72 tiles) winged metallic
// arcade title banner ("AETHER VANGUARD", Palette 3).
func bakeTitleEmblem() []byte {
	c := newCanvas(192, 24)
	// Swept multi-tiered metallic golden-orange wings behind the nameplate
	c.tri(1, 2, 34, 9, 14, 19, 10)
	c.tri(5, 4, 33, 10, 16, 17, 11)
	c.tri(10, 6, 32, 11, 19, 15, 12)
	c.line(2, 3, 32, 9, 13)

	c.tri(190, 2, 157, 9, 177, 19, 10)
	c.tri(186, 4, 158, 10, 175, 17, 11)
	c.tri(181, 6, 159, 11, 172, 15, 12)
	c.line(189, 3, 159, 9, 13)

	// Sculpted beveled chrome-and-cyan central nameplate housing
	c.rect(26, 2, 140, 20, 5)
	c.rect(28, 4, 136, 16, 1)
	c.line(26, 2, 165, 2, 8)
	c.line(27, 3, 164, 3, 7)
	c.line(26, 21, 165, 21, 6)
	c.line(28, 19, 163, 19, 5)
	// Side accent chevrons
	c.rect(29, 9, 3, 6, 12)
	c.rect(160, 9, 3, 6, 12)

	// Render bold metallic "AETHER VANGUARD" (15 chars * 8px = 120px, centered at x=36)
	title := "AETHER VANGUARD"
	font := bakeFontTiles()
	for idx := 0; idx < len(title); idx++ {
		ch := title[idx]
		var g int
		if ch >= 'A' && ch <= 'Z' {
			g = 10 + int(ch-'A')
		} else {
			continue
		}
		baseX := 36 + idx*8
		for py := 0; py < 8; py++ {
			for px := 0; px < 8; px++ {
				b := font[g*32+py*4+px/2]
				var nib uint8
				if px&1 == 0 {
					nib = b >> 4
				} else {
					nib = b & 0x0F
				}
				if nib > 1 {
					var col uint8
					if idx < 6 { // "AETHER" -> chrome white -> bright gold -> orange
						switch {
						case py <= 2:
							col = 8
						case py <= 4:
							col = 13
						default:
							col = 11
						}
					} else { // "VANGUARD" -> chrome white -> electric cyan -> deep plasma blue
						switch {
						case py <= 2:
							col = 8
						case py <= 4:
							col = 7
						default:
							col = 6
						}
					}
					c.set(baseX+px, 8+py, col)
				}
			}
		}
	}
	// Specular glint diamond on top-left corner of nameplate
	c.set(34, 4, 8)
	c.set(33, 4, 7)
	c.set(35, 4, 7)
	c.set(34, 3, 7)
	c.set(34, 5, 7)

	c.addOutline(1)
	return c.packRowMajor()
}
