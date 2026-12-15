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
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

// parseHexIdx converts a pixel-art grid character ('.' or '0'..'9', 'A'..'F') to 0..15.
func parseHexIdx(ch byte) uint8 {
	switch {
	case ch == '.' || ch == '0':
		return 0
	case ch >= '1' && ch <= '9':
		return ch - '0'
	case ch >= 'A' && ch <= 'F':
		return 10 + (ch - 'A')
	case ch >= 'a' && ch <= 'f':
		return 10 + (ch - 'a')
	default:
		panic(fmt.Sprintf("invalid pixel char %q", ch))
	}
}

// fromGrid builds a Canvas from exact ASCII hex rows ('.' = 0, '1'..'F' = 1..15).
func fromGrid(rows []string) *bakeart.Canvas {
	h := len(rows)
	if h == 0 {
		return bakeart.NewCanvas(0, 0)
	}
	w := len(rows[0])
	c := bakeart.NewCanvas(w, h)
	for y, row := range rows {
		if len(row) != w {
			panic(fmt.Sprintf("grid row %d width mismatch: got %d, want %d", y, len(row), w))
		}
		for x := 0; x < w; x++ {
			c.Set(x, y, parseHexIdx(row[x]))
		}
	}
	return c
}

// stampGrid overlays a non-zero ASCII hex grid onto c at (ox, oy).
func stampGrid(c *bakeart.Canvas, ox, oy int, rows []string) {
	for y, row := range rows {
		for x := 0; x < len(row); x++ {
			if idx := parseHexIdx(row[x]); idx != 0 {
				c.Set(ox+x, oy+y, idx)
			}
		}
	}
}

// =============================================================================
// PART A: Stage 1 Extra Plane A Tiles (32 tiles = 1024 bytes, Pal 3 Stage1Pal3)
// Pal 3: 1=ink, 2=grassHi, 3=grassMid, 4=grassDark, 5=sandHi, 6=terraMid,
//        7=earthDark, 8=oakHi, 9=oakDark, A=white, B=pastel, C=border,
//        D=rose, E=daisyYellow, F=bluebell
// =============================================================================

// buildStage1Tunnel builds the 4x3 (32x24) mossy garden hedge & sandstone Cat-Tunnel archway
// with a carved paw-print keystone centered above the low chamfered opening.
func buildStage1Tunnel() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 24)

	// 1. Solid sandstone masonry arch body (y=6..23)
	c.FillRect(0, 6, 32, 18, 6)
	for y := 7; y < 23; y++ {
		for x := 0; x < 32; x++ {
			row := (y - 6) / 6
			off := (row & 1) * 4
			bx := (x + off) % 8
			by := (y - 6) % 6
			switch {
			case by == 0 || bx == 0:
				c.Set(x, y, 7) // mortar groove
			case by == 1 && bx == 1:
				c.Set(x, y, 10) // sunlit sandstone corner specular glint
			case by == 1:
				c.Set(x, y, 5) // top sunlit sandstone bevel
			case by == 5:
				c.Set(x, y, 7) // lower shadow
			case bx == 1:
				c.Set(x, y, 5) // left highlight
			default:
				c.Set(x, y, 6)
			}
		}
	}
	// Outer left/right masonry vertical edge shading (sel-out earthDark 7)
	for y := 6; y < 24; y++ {
		c.Set(0, y, 7)
		c.Set(1, y, 5)
		c.Set(30, y, 7)
		c.Set(31, y, 7)
	}

	// 2. Chamfered low archway cutout at bottom center (x=6..25, y=19..23)
	archCut := func(x, y int) bool {
		if y == 23 && x >= 6 && x <= 25 {
			return true
		}
		if y == 22 && x >= 7 && x <= 24 {
			return true
		}
		if y == 21 && x >= 8 && x <= 23 {
			return true
		}
		if y == 20 && x >= 10 && x <= 21 {
			return true
		}
		return false
	}
	for y := 19; y < 24; y++ {
		for x := 0; x < 32; x++ {
			if archCut(x, y) {
				c.Set(x, y, 0)
			}
		}
	}
	// Recessed arch rim (earthDark 7 on jambs/chamfers, deep ink 1 strictly on center arch crown) & voussoirs
	for y := 18; y < 24; y++ {
		for x := 4; x <= 27; x++ {
			if c.Get(x, y) == 0 {
				continue
			}
			if archCut(x, y+1) && x >= 11 && x <= 20 {
				c.Set(x, y, 1) // deep shadow lip strictly under center arch crown
			} else if archCut(x, y+1) || archCut(x-1, y) || archCut(x+1, y) || archCut(x, y-1) {
				c.Set(x, y, 7) // warm earth sel-out on arch jambs & chamfers
			} else if archCut(x-2, y) || archCut(x+2, y) || archCut(x, y+2) || archCut(x-1, y+1) || archCut(x+1, y+1) {
				c.Set(x, y, 5) // sunlit sandstone voussoir bevel
			}
		}
	}
	// Bottom footing shadow lines on left & right shoulders
	for x := 0; x <= 5; x++ {
		c.Set(x, 23, 7)
	}
	for x := 26; x <= 31; x++ {
		c.Set(x, 23, 7)
	}

	// 3. Lush mossy garden hedge canopy across top (y=0..8) with dark-emerald (4) sel-out top!
	for x := 0; x < 32; x++ {
		topY := 1
		if x%8 == 0 || x%8 == 7 {
			topY = 2
		} else if x%8 == 3 || x%8 == 4 {
			topY = 0
		}
		botY := 7
		if x >= 9 && x <= 22 {
			botY = 5
		} else if x%6 == 2 || x%6 == 3 {
			botY = 9
		} else if x%6 == 1 || x%6 == 4 {
			botY = 8
		}
		for y := topY; y <= botY; y++ {
			switch {
			case y == topY:
				c.Set(x, y, 4) // hue-shifted dark emerald sel-out on sunlit top
			case y == topY+1:
				c.Set(x, y, 2) // sunlit emerald top
			case y == botY:
				c.Set(x, y, 1) // recessed deep shadow under overhanging foliage
			case y == botY-1:
				c.Set(x, y, 4) // deep leaf shadow
			default:
				if (x+y)%3 == 0 {
					c.Set(x, y, 2)
				} else {
					c.Set(x, y, 3)
				}
			}
		}
	}
	// Tiny meadow flowers dotted on hedge shoulders
	c.Set(4, 3, 13)
	c.Set(5, 3, 14)
	c.Set(4, 4, 13)
	c.Set(26, 3, 14)
	c.Set(27, 3, 13)
	c.Set(27, 4, 13)
	c.Set(2, 10, 3)
	c.Set(3, 10, 4)
	c.Set(28, 10, 4)
	c.Set(29, 10, 3)

	// 4. Carved Cat Paw-Print Keystone centered at (x=9..22, y=5..17) with warm earth (7) sel-out
	keystone := []string{
		"..7777777777..",
		".7AAAAAAAAAA7.",
		".7A5557755567.",
		".7A557EE75567.",
		".7A777EE77767.",
		".77EE7777EE77.",
		".77EE7777EE77.",
		".7A77EEEE7767.",
		".7A57EAAE7567.",
		".7A57EEEE7567.",
		".755577775567.",
		"..7566666677..",
		"...11111111...",
	}
	stampGrid(c, 9, 5, keystone)

	c.Set(0, 0, 0)
	c.Set(31, 0, 0)
	c.Set(0, 1, 4)
	c.Set(31, 1, 4)
	return c
}

// buildStage1Pillar builds the 4x4 (32x32) Stage 1 sandstone garden pillar & mossy wall.
func buildStage1Pillar() *bakeart.Canvas {
	c := bakeart.NewCanvas(32, 32)
	c.Fill(6)

	// Top cornice cap (y=0..5) with carved 16-bit dentil molding
	for x := 0; x < 32; x++ {
		c.Set(x, 0, 7)
		c.Set(x, 1, 10) // sunlit bright rim
		c.Set(x, 2, 5)
		if x%4 == 1 || x%4 == 2 {
			c.Set(x, 3, 5) // raised dentil highlight
		} else {
			c.Set(x, 3, 7) // recessed dentil groove
		}
		c.Set(x, 4, 7)
		c.Set(x, 5, 1)
	}
	for y := 1; y <= 4; y++ {
		c.Set(0, y, 7)
		c.Set(31, y, 7)
	}
	// Carved vertical fluting & ashlar blocks (y=6..26)
	for y := 6; y <= 26; y++ {
		row := (y - 6) / 7
		off := (row & 1) * 8
		by := (y - 6) % 7
		for x := 0; x < 32; x++ {
			bx := (x + off) % 16
			switch {
			case by == 0 || bx == 0:
				c.Set(x, y, 7) // mortar shadow
			case by == 1 && bx == 1:
				c.Set(x, y, 10) // sunlit corner specular glint
			case by == 1:
				c.Set(x, y, 5) // top bevel
			case by == 6:
				c.Set(x, y, 7)
			case bx == 1:
				c.Set(x, y, 5)
			case bx == 15:
				c.Set(x, y, 7)
			default:
				c.Set(x, y, 6)
			}
		}
		// Sculpted left & right vertical pilaster fluting
		c.Set(0, y, 7)
		if y%7 == 1 {
			c.Set(1, y, 10)
		} else {
			c.Set(1, y, 5)
		}
		c.Set(2, y, 5)
		c.Set(3, y, 7)
		c.Set(28, y, 5)
		c.Set(29, y, 6)
		c.Set(30, y, 7)
		c.Set(31, y, 7)
	}
	// Bottom stone plinth base (y=27..31)
	for x := 0; x < 32; x++ {
		c.Set(x, 27, 7)
		if x%8 == 1 {
			c.Set(x, 28, 10)
		} else {
			c.Set(x, 28, 5)
		}
		c.Set(x, 29, 6)
		c.Set(x, 30, 7)
		c.Set(x, 31, 1)
	}
	c.Set(0, 28, 7)
	c.Set(0, 29, 7)
	c.Set(0, 30, 7)
	c.Set(31, 28, 7)
	c.Set(31, 29, 7)
	c.Set(31, 30, 7)

	// Cascading emerald garden ivy vine with rose & daisy blossoms (sel-out dark emerald 4)
	ivy := []string{
		".444444..",
		"42233444.",
		"42D2344..",
		".43344...",
		"..4234...",
		".42344...",
		".43E34...",
		"..4444...",
		"...11....",
	}
	stampGrid(c, 1, 1, ivy)
	ivyR := []string{
		"...4444.",
		"..422344",
		"...43D44",
		"....4344",
		"....4234",
		".....11.",
	}
	stampGrid(c, 23, 18, ivyR)
	return c
}

// buildStage1Hazard builds the 2x2 (16x16) Stage 1 prickly meadow bramble thorns with dark-green sel-out
// and crisp sunlit rose/gold thorn tips for instant 60 FPS hazard readability.
func buildStage1Hazard() *bakeart.Canvas {
	return fromGrid([]string{
		"................",
		"..4.........4...",
		".4A4.......4A4..",
		".4ED4..4...4DE4.",
		"4D3D4.4A4..43D4.",
		"43234.4ED4.4234.",
		"43234443D4442344",
		"4234343234343234",
		"4341334343314344",
		"4413234143231434",
		"4334433433443344",
		"4432344344323434",
		"4443341414334444",
		"4144434443444144",
		"4443444344434444",
		"1111111111111111",
	})
}

// auditStage1ExtraTiles enforces solid & frontal-priority tile hygiene on stage1ExtraTiles (801..832):
// - Every 8x8 tile in s1Tunnel (12t), s1Pillar (16t), and s1Hazard (4t) must be non-blank.
// - All 4 interior solid masonry tiles of s1Tunnel (row 1: y=8..15) and all 16 tiles of s1Pillar
//   must be 100% opaque (64/64 non-zero pixels, zero unintended transparency holes when stamped
//   as solid terrain or prio=true foreground arches/pillars).
func auditStage1ExtraTiles(s1Tunnel, s1Pillar, s1Hazard *bakeart.Canvas) error {
	checkTileNonBlank := func(name string, c *bakeart.Canvas) error {
		cols, rows := c.W/8, c.H/8
		for ty := 0; ty < rows; ty++ {
			for tx := 0; tx < cols; tx++ {
				nz := 0
				for py := 0; py < 8; py++ {
					for px := 0; px < 8; px++ {
						if c.Get(tx*8+px, ty*8+py) != 0 {
							nz++
						}
					}
				}
				if nz == 0 {
					return fmt.Errorf("%s tile (%d,%d) is completely blank", name, tx, ty)
				}
			}
		}
		return nil
	}
	if err := checkTileNonBlank("S1_TUNNEL", s1Tunnel); err != nil {
		return err
	}
	if err := checkTileNonBlank("S1_PILLAR", s1Pillar); err != nil {
		return err
	}
	if err := checkTileNonBlank("S1_HAZARD", s1Hazard); err != nil {
		return err
	}
	// Verify S1_TUNNEL middle masonry band (y=8..15, tiles 4..7) has 0 transparent pixels.
	for y := 8; y < 16; y++ {
		for x := 0; x < 32; x++ {
			if s1Tunnel.Get(x, y) == 0 {
				return fmt.Errorf("S1_TUNNEL solid masonry band has transparent pixel at (%d,%d)", x, y)
			}
		}
	}
	// Verify all 16 tiles of S1_PILLAR (32x32) are 100% opaque (0 transparent pixels).
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			if s1Pillar.Get(x, y) == 0 {
				return fmt.Errorf("S1_PILLAR solid tile has transparent pixel at (%d,%d)", x, y)
			}
		}
	}
	return nil
}

// =============================================================================
// PART B: Shared Extended Art (192 tiles = 6144 bytes, VRAM 833..1024)
// Pal 2 Universal:
//   0=transparent, 1=ink{0,0,1}, 2=voidIndigo{1,1,2}, 3=slate{2,2,3},
//   4=white{7,7,7}, 5=periwinkle/HUDpastel{5,6,7}, 6=gold{7,7,1}, 7=amber{7,4,1},
//   8=bronze{4,2,0}, 9=crimson{7,2,4}, A=deepCrimson{6,1,2}, B=pink{7,5,6},
//   C=emerald{1,7,3}, D=deepTeal{0,4,3}, E=skyCyan{2,6,7}, F=royalCobalt{1,3,6}
// =============================================================================

// buildDlgBoxTiles builds the 8 tiles (TL, T, TR, L, R, BL, B, BR) for the 9-slice JRPG Dialogue Box.
// Authentic 16-bit double-beveled ornamental frame using Pal 3 HUD-locked indices:
// 1=ink outline, A=white specular bevel, B=pastel fill (index 11), C=royal cobalt molding,
// plus E=luminous biome gem accent (gold in Stages 1/2/3/5, aurora emerald in Stage 4) for corner rivets.
func buildDlgBoxTiles() [8]*bakeart.Canvas {
	tl := fromGrid([]string{
		".1111111",
		"11AAAAAA",
		"1AAEACCC",
		"1AEEC111",
		"1AAC1AAA",
		"1AC1ABBB",
		"1AC1ABBB",
		"1AC1ABBB",
	})
	top := fromGrid([]string{
		"11111111",
		"AAAAAAAA",
		"CCCCCCCC",
		"11111111",
		"AAAAAAAA",
		"BBBBBBBB",
		"BBBBBBBB",
		"BBBBBBBB",
	})
	tr := fromGrid([]string{
		"1111111.",
		"AAAAAA11",
		"CCCAAEC1",
		"111CEEC1",
		"AAAC1AC1",
		"BBBC1AC1",
		"BBBC1AC1",
		"BBBC1AC1",
	})
	left := fromGrid([]string{
		"1AC1ABBB",
		"1AC1ABBB",
		"1AC1ABBB",
		"1AC1ABBB",
		"1AC1ABBB",
		"1AC1ABBB",
		"1AC1ABBB",
		"1AC1ABBB",
	})
	right := fromGrid([]string{
		"BBBC1AC1",
		"BBBC1AC1",
		"BBBC1AC1",
		"BBBC1AC1",
		"BBBC1AC1",
		"BBBC1AC1",
		"BBBC1AC1",
		"BBBC1AC1",
	})
	bl := fromGrid([]string{
		"1AC1ABBB",
		"1AC1ABBB",
		"1AC1ABBB",
		"1AC1CCCC",
		"1AAE1111",
		"1AEECAAA",
		"11CCCCCC",
		".1111111",
	})
	bot := fromGrid([]string{
		"BBBBBBBB",
		"BBBBBBBB",
		"BBBBBBBB",
		"CCCCCCCC",
		"11111111",
		"AAAAAAAA",
		"CCCCCCCC",
		"11111111",
	})
	br := fromGrid([]string{
		"BBBC1AC1",
		"BBBC1AC1",
		"BBBC1AC1",
		"CCCC1AC1",
		"111CAEC1",
		"AAACEEC1",
		"CCCCCC11",
		"1111111.",
	})
	return [8]*bakeart.Canvas{tl, top, tr, left, right, bl, bot, br}
}

// buildDlgBoxExtTiles builds the 5 companion JRPG dialogue chrome tiles (VRAM 1013..1017, Pal 3):
// divV (vertical portrait-well separator), divTop (top T-junction), divBot (bottom T-junction),
// nameGem (speaker header diamond emblem), and nameRule (engraved horizontal filigree rule).
func buildDlgBoxExtTiles() [5]*bakeart.Canvas {
	divV := fromGrid([]string{
		"BC1AC1AB",
		"BC1AC1AB",
		"BC1AC1AB",
		"BC1AC1AB",
		"BC1AC1AB",
		"BC1AC1AB",
		"BC1AC1AB",
		"BC1AC1AB",
	})
	divTop := fromGrid([]string{
		"11111111",
		"AAAAAAAA",
		"CCCACCCC",
		"111AC111",
		"AA1AC1AA",
		"BC1AC1AB",
		"BC1AC1AB",
		"BC1AC1AB",
	})
	divBot := fromGrid([]string{
		"BC1AC1AB",
		"BC1AC1AB",
		"BC1AC1AB",
		"CC1AC1CC",
		"111AC111",
		"AAAACAAA",
		"CCCCCCCC",
		"11111111",
	})
	nameGem := fromGrid([]string{
		"BBBBBBBB",
		"BBB11BBB",
		"BB1AE1BB",
		"B1AEEC1B",
		"B1AEEC1B",
		"BB1CC1BB",
		"BBB11BBB",
		"BBBBBBBB",
	})
	nameRule := fromGrid([]string{
		"BBBBBBBB",
		"BBBBBBBB",
		"BBBBBBBB",
		"CCCCCCCC",
		"AAAAAAAA",
		"BBBBBBBB",
		"BBBBBBBB",
		"BBBBBBBB",
	})
	return [5]*bakeart.Canvas{divV, divTop, divBot, nameGem, nameRule}
}

// buildBossBarTiles builds the 6 opaque Pal 2 Boss HP Bar tiles (capL, empty, half, full, capR, nameplateCap).
// UI chrome: crisp & high-contrast on Pal 2 [5] HUD backing.
func buildBossBarTiles() [6]*bakeart.Canvas {
	capL := fromGrid([]string{
		"55111111",
		"51646666",
		"16466712",
		"16699713",
		"176AA713",
		"17777712",
		"51777777",
		"55111111",
	})
	empty := fromGrid([]string{
		"11111111",
		"66666666",
		"22222222",
		"33333332",
		"33333332",
		"22222222",
		"77777777",
		"11111111",
	})
	half := fromGrid([]string{
		"11111111",
		"66666666",
		"4BB91222",
		"99991332",
		"999A1332",
		"AAAA1222",
		"77777777",
		"11111111",
	})
	full := fromGrid([]string{
		"11111111",
		"66666666",
		"4BB9999A",
		"9999999A",
		"999999AA",
		"AAAAAAAA",
		"77777777",
		"11111111",
	})
	capR := fromGrid([]string{
		"11111155",
		"66664615",
		"21766461",
		"31799661",
		"317AA671",
		"21777771",
		"77777715",
		"11111155",
	})
	nameplateCap := fromGrid([]string{
		"55511555",
		"15146151",
		"11646611",
		"16696671",
		"16799771",
		"17777781",
		"51888815",
		"55111155",
	})
	return [6]*bakeart.Canvas{capL, empty, half, full, capR, nameplateCap}
}

// buildHudChimeTiles builds tileHudChimeEmpty (847) and tileHudChimeLit (848) on opaque Pal 2 [5] backing.
func buildHudChimeTiles() (*bakeart.Canvas, *bakeart.Canvas) {
	empty := fromGrid([]string{
		"55511555",
		"55133155",
		"51353215",
		"51333215",
		"51332215",
		"13322221",
		"11122111",
		"55511555",
	})
	lit := fromGrid([]string{
		"55199155",
		"51646615",
		"51466715",
		"51666715",
		"51667715",
		"16667781",
		"11167111",
		"55511555",
	})
	return empty, lit
}

// buildDlgArrow builds tileDlgArrow (849) — crisp golden/white downward advance chevron
// on opaque Pal 2 [5] dialogue backing.
func buildDlgArrow() *bakeart.Canvas {
	return fromGrid([]string{
		"55555555",
		"51155115",
		"14611671",
		"14646671",
		"51666715",
		"55167155",
		"55511555",
		"55555555",
	})
}

// buildUiBadgeCheck builds tileUiBadgeCheck (850) — emerald & white checkmark with deep teal (D) sel-out.
func buildUiBadgeCheck() *bakeart.Canvas {
	return fromGrid([]string{
		".....DD.",
		"....D4CD",
		".DDD4CCD",
		"D4CCDCC1",
		"DCCCD11.",
		".DCCD1..",
		"..DD1...",
		"...1....",
	})
}

// buildPurrWave builds 2 frames of 16x16 Purr Wave (facing right, Pal 2).
// Sel-out overhaul: royal cobalt (F) & deep crimson (A) & soft periwinkle (5) sel-out — ZERO harsh black box!
func buildPurrWave() [2]*bakeart.Canvas {
	f0 := fromGrid([]string{
		"................",
		"....FFFF........",
		"...FEBB455......",
		"...FFEBB445.....",
		".....FEBB445....",
		"....AA9EBB445...",
		"...A999EBB445...",
		"...A9BBEBB445...",
		"...A9BBEBB445...",
		"...A999EBB445...",
		"....AA9EBB44F...",
		".....FEBB44F....",
		"...FFEBB44F.....",
		"...FEBB4FF......",
		"....FFFF........",
		"................",
	})
	f1 := fromGrid([]string{
		"....FFFFF.......",
		"...FEEB4455.....",
		"...FFEEBB445....",
		".....FEEBB445...",
		"....AA9EEBB445..",
		"...A999EEBB445..",
		"..A9BBBEEBB4445.",
		"..A94BBEEBB4445.",
		"..A94BBEEBB4445.",
		"..A9BBBEEBB4445.",
		"...A999EEBB44F..",
		"....AA9EEBB44F..",
		".....FEEBB44F...",
		"...FFEEBB44F....",
		"...FEEB44FF.....",
		"....FFFFF.......",
	})
	return [2]*bakeart.Canvas{f0, f1}
}

// buildOrbHostile builds the 16x16 Hostile Dream-Orb (Pal 2: deep crimson A sel-out, glossy 9/B/4 rose sphere).
func buildOrbHostile() *bakeart.Canvas {
	return fromGrid([]string{
		".....AAAAAA.....",
		"...AA999999AA...",
		"..A999BBBB999A..",
		".A99BB444BB999A.",
		".A9B4449B4BB99A.",
		"A99B449999BB99AA",
		"A99B4992299B99AA",
		"A99B4921429B99AA",
		"A99B9992299B99AA",
		"A999BB9999BB99AA",
		"A9999BB99BB999AA",
		".A99999BB9999AA.",
		".AA999999999AAA.",
		"..AAA999999AAA..",
		"...22AAAAAA22...",
		".....111111.....",
	})
}

// buildOrbReflected builds the 16x16 Reflected Gold Dream-Orb (Pal 2: warm amber 7 / bronze 8 sel-out, blazing 4/6/E core).
func buildOrbReflected() *bakeart.Canvas {
	return fromGrid([]string{
		"......7777......",
		".....7E44E7.....",
		"...7766446677...",
		"..7E66444466E7..",
		"..766444444667..",
		".76644444444667.",
		"7E644444444446E7",
		"7444444444444447",
		"8444444444444448",
		"8E644444444446E8",
		".86644444444668.",
		"..866744447668..",
		"..8E77444477E8..",
		"...8877667788...",
		".....8E77E8.....",
		"......8888......",
	})
}

// buildSleepBubbles builds 2 frames of 8x8 Sleep Bubble (Pal 2: royal cobalt F & periwinkle 5 sel-out, ZERO black box).
func buildSleepBubbles() [2]*bakeart.Canvas {
	f0 := fromGrid([]string{
		"..55FF..",
		".5E44EF.",
		"5E45EEEF",
		"FEEEEEEF",
		"FEEEEEFF",
		"FEEFFFFF",
		".FFFFFF.",
		"..FFFF..",
	})
	f1 := fromGrid([]string{
		"........",
		"..55FF..",
		".5E44EF.",
		"FE4EEEEF",
		"FEEEEEEF",
		".FEFFFF.",
		"..FFFF..",
		"........",
	})
	return [2]*bakeart.Canvas{f0, f1}
}

// buildMiniProjs builds 2 frames of 8x8 Mini Projectile (stinger / brass mini-gear, Pal 2: warm amber 7 / bronze 8 sel-out).
func buildMiniProjs() [2]*bakeart.Canvas {
	f0 := fromGrid([]string{
		"...77...",
		"..7678..",
		".764678.",
		"76466788",
		"87667888",
		".877888.",
		"..8788..",
		"...81...",
	})
	f1 := fromGrid([]string{
		".77..77.",
		"76678778",
		"76466788",
		".764678.",
		".866788.",
		"87677888",
		"87888888",
		".88..88.",
	})
	return [2]*bakeart.Canvas{f0, f1}
}

// buildStarChime builds the 16x16 Star Chime pickup with warm amber/bronze (7/8), crimson (A), & periwinkle (5) sel-out.
func buildStarChime() *bakeart.Canvas {
	return fromGrid([]string{
		"......5555......",
		".....5E44E5.....",
		"....55444455....",
		"...AA954459AA...",
		"..A9B9A66A9A9A..",
		"...AAA7466AAA...",
		"....76466678....",
		"...7646666778...",
		"...7646666778...",
		"..764666667788..",
		"..766666677788..",
		".86666667778888.",
		".88888888888888.",
		"....88766788....",
		".....886788.....",
		".......11.......",
	})
}

// buildBounceClouds builds 3 frames of 32x16 Bounce Cloud (idle, squished, rebound) with identical MaxY=15.
// Sel-out overhaul: soft periwinkle (5) along snow-white (4) cloud tops & sides, slate (3) along shadowed base,
// warm amber/bronze (7/8) sel-out on the golden star emblem — ZERO harsh black box!
func buildBounceClouds() [3]*bakeart.Canvas {
	makeCloud := func(padX, topY int, squash int) *bakeart.Canvas {
		c := bakeart.NewCanvas(32, 16)
		cx := 15
		botY := 14
		h := botY - topY
		if h < 6 {
			h = 6
		}
		if squash == 2 {
			// Sculpted plump springy rebound cloud: tall central dome + round side puffs
			c.FillEllipse(cx, 11, 10, 3, 5)
			c.FillEllipse(cx+1, 11, 10, 3, 5)
			c.FillEllipse(9, 10, 5, 4, 4)
			c.FillEllipse(22, 10, 5, 4, 4)
			c.FillEllipse(cx, 6, 7, 5, 4)
			c.FillEllipse(cx+1, 6, 7, 5, 4)
			c.FillEllipse(10, 7, 4, 3, 4)
			c.FillEllipse(21, 7, 4, 3, 4)
		} else {
			// Base flat cushion
			c.FillEllipse(cx, botY-3, 13-padX, 3, 5)
			c.FillEllipse(cx+1, botY-3, 13-padX, 3, 5)
			// Three fluffy top domes
			leftX := 8 + padX
			rightX := 23 - padX
			c.FillEllipse(leftX, topY+h/2, 6-padX/2, h/2, 4)
			c.FillEllipse(rightX, topY+h/2, 6-padX/2, h/2, 4)
			c.FillEllipse(cx, topY+h/2-1, 8-padX/2, h/2+1, 4)
			c.FillEllipse(cx+1, topY+h/2-1, 8-padX/2, h/2+1, 4)
		}

		// Trim flat bottom baseline at y=14 so bottom sel-out lands cleanly at y=15 (MaxY == 15)
		for x := 0; x < 32; x++ {
			c.Set(x, 15, 0)
			if c.Get(x, 14) != 0 {
				c.Set(x, 14, 14) // soft sky-cyan cushion underside
			}
		}
		// Add soft periwinkle (5) cushion shading along lower cloud belly
		for x := padX + 1; x < 31-padX; x++ {
			if c.Get(x, 14) != 0 {
				if c.Get(x, 13) != 0 {
					c.Set(x, 13, 5)
				}
				if c.Get(x, 12) != 0 && (x < 9 || x > 22) {
					c.Set(x, 12, 5)
				}
			}
		}
		// Soft curved puff-lobe shading on stretched rebound frame (no straight vertical lines!)
		if squash == 2 {
			c.Set(9, 12, 5)
			c.Set(10, 13, 5)
			c.Set(22, 12, 5)
			c.Set(21, 13, 5)
			c.Set(11, 14, 14)
			c.Set(20, 14, 14)
		}

		// Ensure outer canvas perimeter has room for clean 1px sel-out inside 0..31 x 0..15
		for y := 0; y < 16; y++ {
			c.Set(0, y, 0)
			c.Set(31, y, 0)
		}
		for x := 0; x < 32; x++ {
			c.Set(x, 0, 0)
		}

		// Soft 1px selective outline: periwinkle (5) on fluffy white tops/sides, slate (3) on shadowed underside!
		cloudSelMap := [16]uint8{
			4:  5, // snow white -> soft periwinkle sel-out
			5:  3, // periwinkle belly -> cool slate sel-out
			14: 3, // cyan cushion underside -> cool slate sel-out
		}
		bakeart.AutoSelOut(c, cloudSelMap, 3) // slate (3) along bottom underside y=15, ZERO black 1!
		c.FillInteriorHoles(4)

		// Stamp crisp golden Star Emblem with warm amber (7) / bronze (8) sel-out (ZERO black!)
		star := []string{
			"...77...",
			"..7667..",
			"77646677",
			"76666768",
			".866778.",
			".867878.",
			"..88.88.",
		}
		starY := topY + (h-6)/2 + 1
		if squash == 1 {
			star = []string{
				"...77...",
				"77764777",
				"76666768",
				".866778.",
				"..8888..",
			}
			starY = 8
		} else if squash == 2 {
			starY = 4
		}
		stampGrid(c, 12, starY, star)
		return c
	}

	f0 := makeCloud(2, 2, 0) // Plump idle (MaxY=15)
	f1 := makeCloud(0, 6, 1) // Squished wide & flat (MaxY=15)
	f2 := makeCloud(4, 0, 2) // Stretched tall rebound (MaxY=15)
	return [3]*bakeart.Canvas{f0, f1, f2}
}

// buildWindUpdrafts builds 3 frames of 24x16 seamlessly vertically tiling sky-cyan/white wind ribbons.
func buildWindUpdrafts() [3]*bakeart.Canvas {
	var frames [3]*bakeart.Canvas
	waveL := [16]int{0, 0, 1, 1, 1, 1, 0, 0, 0, -1, -1, -1, -1, 0, 0, 0}
	waveC := [16]int{0, 1, 1, 1, 0, 0, -1, -1, -1, 0, 0, 1, 1, 0, 0, 0}

	shifts := [3]int{0, 5, 11}
	for f := 0; f < 3; f++ {
		c := bakeart.NewCanvas(24, 16)
		sh := shifts[f]

		for y := 0; y < 16; y++ {
			wy := (y + sh) & 15

			lx := 3 + waveL[wy]
			c.Set(lx, y, 14)
			if wy%3 != 0 {
				c.Set(lx+1, y, 4)
			}

			cx := 12 + waveC[wy]
			c.Set(cx-1, y, 14)
			c.Set(cx, y, 4)
			c.Set(cx+1, y, 14)

			rx := 20 - waveL[(wy+8)&15]
			c.Set(rx, y, 14)
			if wy%3 != 1 {
				c.Set(rx-1, y, 4)
			}
		}

		drawSparkle := func(sx, sy int) {
			sy = ((sy-sh)%16 + 16) % 16
			if sy == 0 {
				sy = 1
			}
			if sy == 15 {
				sy = 14
			}
			c.Set(sx, sy, 4)
			c.Set(sx-1, sy, 12)
			c.Set(sx+1, sy, 12)
			c.Set(sx, sy-1, 12)
			c.Set(sx, sy+1, 12)
		}
		drawSparkle(8, 3)
		drawSparkle(16, 11)

		frames[f] = c
	}
	return frames
}

// buildBellSwitches builds 3 frames of 16x16 Bell Switch (idle bronze, swinging, glowing gold).
// Sel-out overhaul: warm bronze (8) / amber (7) on bell body, deep crimson (A) on ribbon, cyan/white chime waves!
func buildBellSwitches() [3]*bakeart.Canvas {
	// Frame 0: matte amber/bronze hanging straight with crimson bow
	f0 := fromGrid([]string{
		"......AAAA......",
		"...AAA9999AAA...",
		"..A9A9A77A9A9A..",
		"...AAA7778AAA...",
		"....87577888....",
		"...8757778888...",
		"...8777778888...",
		"..877777788888..",
		"..877777888888..",
		"..877778888888..",
		".87777888888888.",
		".88888888888888.",
		".22222222222222.",
		".....887888.....",
		"......8888......",
		".......11.......",
	})
	// Frame 1: swinging tilted with gleaming gold & crisp luminous cyan/white chime swoosh
	f1 := fromGrid([]string{
		".......AAAA.....",
		"....AAA9999AAA..",
		"...A9B9A66A9A9A.",
		"....AAA6467AAA..",
		".4E..76466778...",
		"4E..7646667778..",
		"4..76466667778..",
		"4..766666677788.",
		"4E.766666777888.",
		".4.766667778888.",
		"..8666677788888.",
		"..877778888888..",
		"..22222222222...",
		"....886788......",
		"....86788.......",
		".....111........",
	})
	// Frame 2: radiant glowing lemon-gold & white chime with attached cyan/white sparkle rays!
	f2 := fromGrid([]string{
		".....AAAAAA.....",
		"..AAA994499AAA..",
		".A9B9A6446A9B9A.",
		"..AAA644466AAA..",
		"..E7644466678E..",
		".E476446666784E.",
		".4E7644666678E4.",
		".E764466666778E.",
		"..764666666778..",
		".76466666677778.",
		".76666666777778.",
		"8666666777778888",
		"8888888888888888",
		"....27646772....",
		".....886688.....",
		".......11.......",
	})
	return [3]*bakeart.Canvas{f0, f1, f2}
}

// buildSlumberGate builds the 4 Slumber Gate pieces:
// top (16x16), bar0 (16x8 sealed cobalt), bar1 (16x8 unlocked emerald), bot (16x16 pedestal).
// Sel-out overhaul: periwinkle (5) / slate (3) sunlit stone rim, indigo (2) shadow side, minimal deep ink (1)!
func buildSlumberGate() (top, bar0, bar1, bot *bakeart.Canvas) {
	top = fromGrid([]string{
		"..333333333333..",
		".35533333333322.",
		"3532222222222322",
		"332FFFE44FFFF222",
		"332FFE4FFFFFF222",
		"332FE4EFFFFFF222",
		"332FE4EFFFFFF222",
		"332FFE4EFFFFF222",
		"332FFFE44EEFF222",
		"332FFFFFEEFFF222",
		"3322222222222222",
		"3533333333333322",
		"3222222222222222",
		".11111111111111.",
		".3532.FFE4.2322.",
		".3532.FEFF.2322.",
	})
	bar0 = fromGrid([]string{
		".3532.FFE4.2322.",
		".3532.FE4E.2322.",
		".3532.FEFF.2322.",
		".3532.FFFF.2322.",
		".3532.FFE4.2322.",
		".3532.FE4E.2322.",
		".3532.FEFF.2322.",
		".3532.FFFF.2322.",
	})
	bar1 = fromGrid([]string{
		".3532.DCEA.2322.",
		".3532.D4CD.2322.",
		".3532.DECD.2322.",
		".3532.DCCD.2322.",
		".3532.DCED.2322.",
		".3532.D4CD.2322.",
		".3532.DECD.2322.",
		".3532.DCCD.2322.",
	})
	// Keep bar1 strictly valid emerald/cyan shimmer (replace stray 'A' with 'D')
	bar1.Set(9, 0, 13)
	bot = fromGrid([]string{
		".3532.FFE4.2322.",
		".3532.FEFF.2322.",
		".33333333333322.",
		"3553333333333322",
		"333888DDDD888222",
		"33888DC44CD88222",
		"3388DCC4ECCD8222",
		"3388DCECCDCD8222",
		"3388DCDDDDCD8222",
		"33888DDDDDD88222",
		"3338882222888222",
		"3533333333333222",
		"3333333333332222",
		"3222222222222222",
		"2222222222222222",
		"1111111111111111",
	})
	return top, bar0, bar1, bot
}

// buildMovingPlatform builds the 4 Moving Platform pieces (left 16x16, mid 16x16, right 16x16, wing 16x16).
// Sel-out overhaul: warm bronze (8) / amber (7) on gilded top deck, soft periwinkle (5) & slate (3) on
// fluffy snow-white cloud underside & angel wings — ZERO harsh black box!
func buildMovingPlatform() (left, mid, right, wing *bakeart.Canvas) {
	left = fromGrid([]string{
		"..77777777777777",
		".744666666666666",
		"7466666666666666",
		"8667777777777777",
		"8788777788777777",
		"8888888888888888",
		".888888888888888",
		".544444444444444",
		"5444444444444444",
		"5444444444444444",
		"5455444444445544",
		".555555555555555",
		"..5EE5555555EE55",
		"...3333EE5533335",
		".......3333....3",
		"................",
	})
	mid = fromGrid([]string{
		"7777777777777777",
		"6666644444466666",
		"6666666466666666",
		"7777766666777777",
		"7788776767778877",
		"8888887778888888",
		"8888888888888888",
		"4444448668444444",
		"4444486446844444",
		"4444486667844444",
		"4455448778445544",
		"5555555885555555",
		"55EE55555555EE55",
		"5333355EE5533335",
		"3....333333....3",
		"................",
	})
	right = left.FlipH()

	// Graceful snow-white angel wing-tip facing left with soft periwinkle (5) & slate (3) sel-out!
	wing = fromGrid([]string{
		"................",
		".......555555...",
		"....5554444445..",
		"..5544444444455.",
		".544444445544455",
		"5444445554444455",
		"544555444444553.",
		".55544444455EE3.",
		"...54444555E33..",
		"...555445EE3....",
		"....33555E3.....",
		"......3333......",
		"................",
		"................",
		"................",
		"................",
	})
	return left, mid, right, wing
}

// buildCheckpointShrines builds 2 frames of 32x32 cat-eared stone Checkpoint Lantern Shrine (unlit, lit).
// Sel-out overhaul: soft periwinkle (5) & slate (3) sel-out on sunlit stone roof & cat ears,
// warm amber (7) / gold (6) glow inside lit lantern, exact MaxY=31, ZERO 2x2 black doubles!
func buildCheckpointShrines() [2]*bakeart.Canvas {
	makeShrine := func(lit bool) *bakeart.Canvas {
		c := bakeart.NewCanvas(32, 32)

		// 1. Stone pedestal base (y=26..30, x=6..25)
		c.FillRect(6, 28, 20, 3, 3)
		c.FillRect(8, 26, 16, 3, 5)
		c.FillRect(7, 29, 18, 2, 8)
		c.FillRect(7, 30, 18, 1, 2)
		c.FillRect(9, 26, 14, 1, 5)
		c.FillRect(9, 27, 14, 1, 3)

		// 2. Fluted stone column post (y=19..25, x=12..19)
		c.FillRect(12, 19, 8, 7, 3)
		c.FillRect(13, 19, 2, 7, 5)
		c.FillRect(18, 19, 2, 7, 2)

		// 3. Stone lantern tray (y=17..19, x=7..24)
		c.FillRect(7, 17, 18, 3, 3)
		c.FillRect(8, 17, 16, 1, 5)
		c.FillRect(8, 19, 16, 1, 2)

		// 4. Lantern chamber housing (y=9..16, x=9..22)
		c.FillRect(9, 9, 14, 8, 3)
		if !lit {
			c.FillRect(11, 10, 10, 7, 15) // cool unlit cobalt glass
			c.FillRect(11, 10, 10, 2, 3)  // shadow under eaves
			c.DrawLine(12, 14, 15, 11, 5)
			c.DrawLine(13, 15, 16, 12, 5)
			c.FillRect(15, 14, 2, 3, 4)
			c.Set(15, 13, 2)
			c.Set(16, 13, 2)
		} else {
			c.FillRect(11, 10, 10, 7, 8) // warm deep bronze-amber outer frame glow
			c.FillRect(12, 10, 8, 7, 7)  // rich warm amber lantern glow
			c.FillEllipse(15, 14, 3, 2, 6)
			c.FillEllipse(16, 14, 3, 2, 6)
			c.FillRect(14, 12, 4, 3, 6)
			c.Set(15, 11, 6)
			c.Set(16, 11, 6)
			c.FillRect(15, 12, 2, 3, 4) // blazing white flame core
			c.Set(15, 15, 4)
			c.Set(16, 15, 4)
			c.FillRect(14, 16, 4, 1, 8)
			// Warm golden glow cast onto inner pillars & tray
			c.FillRect(10, 10, 1, 7, 7)
			c.FillRect(21, 10, 1, 7, 7)
			c.FillRect(10, 17, 12, 1, 6)
			c.FillRect(11, 9, 10, 1, 7)
		}
		// Vertical lantern lattice bars
		c.FillRect(9, 9, 2, 8, 5)
		c.FillRect(21, 9, 2, 8, 2)
		if lit {
			c.FillRect(10, 10, 1, 6, 7)
			c.FillRect(21, 10, 1, 6, 7)
		}

		// 5. Curved sanctuary pagoda roof (y=4..9, x=5..26)
		c.FillRect(5, 8, 22, 2, 3)
		c.FillRect(6, 7, 20, 2, 5)
		c.FillRect(8, 5, 16, 3, 5)
		c.FillRect(10, 4, 12, 2, 3)
		c.Set(5, 7, 5)
		c.Set(26, 7, 5)
		c.FillRect(6, 9, 20, 1, 2)

		// 6. Adorable pointed Cat Ears crowning the roof (y=1..5)
		c.FillTriangle(8, 5, 10, 1, 13, 5, 5)
		c.FillTriangle(9, 5, 10, 2, 12, 5, 3)
		if lit {
			c.Set(10, 4, 11)
			c.Set(11, 4, 11)
		} else {
			c.Set(10, 4, 2)
			c.Set(11, 4, 2)
		}
		c.FillTriangle(18, 5, 21, 1, 23, 5, 5)
		c.FillTriangle(19, 5, 21, 2, 22, 5, 3)
		if lit {
			c.Set(20, 4, 11)
			c.Set(21, 4, 11)
		} else {
			c.Set(20, 4, 2)
			c.Set(21, 4, 2)
		}

		// Central roof finial gem
		if lit {
			c.FillRect(15, 3, 2, 2, 6)
			c.Set(15, 3, 4)
		} else {
			c.FillRect(15, 3, 2, 2, 15)
			c.Set(15, 3, 5)
		}

		// Keep y=31 clear before AutoSelOut so crisp 1px base shadow lands at exact MaxY=31!
		for x := 0; x < 32; x++ {
			c.Set(x, 31, 0)
		}
		// Selective outline: slate (3) on sunlit stone & cat ears, deep indigo (2) on shadowed stone,
		// warm amber/bronze (7/8) on glowing finial, crisp 1px ink (1) ONLY on bottom undersides!
		shrineSelMap := [16]uint8{
			2:  2,
			3:  2,
			4:  5,
			5:  3, // sunlit stone/cat ears -> crisp slate sel-out
			6:  7,
			7:  8,
			8:  2,
			11: 10,
			15: 3,
		}
		bakeart.AutoSelOut(c, shrineSelMap, 1)

		// Interior crisp architectural lines (slate/indigo sel-out instead of heavy pure-black)
		for x := 7; x <= 24; x++ {
			c.Set(x, 9, 2)
			c.Set(x, 17, 2)
		}
		for x := 9; x <= 22; x++ {
			c.Set(x, 20, 2)
			c.Set(x, 26, 2)
		}
		// Ensure zero 2x2 exterior black doubles along the underside joints
		bakeart.PruneExtBlackDoubles(c, 1, func(x, y int) uint8 { return 2 })

		// Glowing 5px sparkles flanking the lit lantern (size 5 => S:0, zero black!)
		if lit {
			drawStar := func(sx, sy int, col uint8) {
				c.Set(sx, sy, 4)
				c.Set(sx-1, sy, col)
				c.Set(sx+1, sy, col)
				c.Set(sx, sy-1, col)
				c.Set(sx, sy+1, col)
			}
			drawStar(4, 13, 6)
			drawStar(27, 11, 6)
			drawStar(27, 4, 14)
		}

		c.FillInteriorHoles(3)
		return c
	}
	return [2]*bakeart.Canvas{makeShrine(false), makeShrine(true)}
}

// buildStageBadges builds the 5 Stage Select 16x16 badges (Pal 2, H:0, S:0).
// Sel-out overhaul: warm amber (7) / bronze (8) golden medallion frames & hue-shifted interior art!
func buildStageBadges() [5]*bakeart.Canvas {
	// Badge 0: Stage 1 Sunlit Sky Meadow (sunny green hill, blue sky, sun, daisy)
	b0 := fromGrid([]string{
		"...7777777777...",
		"..766666666668..",
		".764EEEEEEEE678.",
		"764EE666EE44E678",
		"76EE6446E444EE78",
		"76EE6666EEEEEE78",
		"76EEEEEEEEEEEE78",
		"76EEEEDDDDEEEE78",
		"76EEDDCCCCDDEE78",
		"76DDCCD4DCCCCD78",
		"76CCCD464DCCCD78",
		"76CCCDD4DCCDDD78",
		"87CCDDDDCDDDDD78",
		".87DDDDDDDDDD78.",
		"..877777777778..",
		"...8881111888...",
	})

	// Badge 1: Stage 2 Honeycomb Windmills (golden windmill sails & tower against warm sunset)
	b1 := fromGrid([]string{
		"...7777777777...",
		"..766666666668..",
		".76477887788678.",
		"7647784688468678",
		"7677778464687778",
		"7677777866877778",
		"7677778464687778",
		"7677784688468778",
		"7667788888888678",
		"7666668844886678",
		"7666668877886678",
		"7666688722788678",
		"8766688822888778",
		".87888888888878.",
		"..877777777778..",
		"...8881111888...",
	})

	// Badge 2: Stage 3 Lantern Cloud Harbor (glowing crimson/gold paper lantern on twilight sea)
	b2 := fromGrid([]string{
		"...7777777777...",
		"..766666666668..",
		".764FF8888FF678.",
		"764FFF8888FFF678",
		"76FFAA9999AAFF78",
		"76FA9A9669A9AF78",
		"76FA99644699AF78",
		"76FA9A6446A9AF78",
		"76FA99677699AF78",
		"76FFAA9AA9AAFF78",
		"76FFFF8888FFFF78",
		"76EEEEE868EEEE78",
		"87FEEEE878EEEF78",
		".87FFFF88FFFF78.",
		"..877777777778..",
		"...8881111888...",
	})

	// Badge 3: Stage 4 Crystal Aurora Caverns (sparkling cyan & pink crystal prism cluster)
	b3 := fromGrid([]string{
		"...7777777777...",
		"..766666666668..",
		".764222FF222678.",
		"764222F4EF222678",
		"76222F44EEF22278",
		"762AAF4EEEFEE278",
		"76AB9F4EEFFE4F78",
		"76AB9F4EEFFEEF78",
		"76A99F4EEFFEFF78",
		"76A9AFEEFFFEFF78",
		"76A9AFEEFFFFFF78",
		"762AAFEFFFFFF278",
		"8722333333332278",
		".87222222222278.",
		"..877777777778..",
		"...8881111888...",
	})

	// Badge 4: Stage 5 Starlit Clocktower (golden crescent moon & gilded clock gear on velvet night)
	b4 := fromGrid([]string{
		"...7777777777...",
		"..766666666668..",
		".76422888222678.",
		"76422846682F2678",
		"7622846882222278",
		"7622846828682278",
		"7622846886768278",
		"7622866667476878",
		"7622286674877878",
		"762F228867768278",
		"7622222287882278",
		"7622FF2228822278",
		"872FFFFFFFFFF278",
		".87222222222278.",
		"..877777777778..",
		"...8881111888...",
	})

	return [5]*bakeart.Canvas{b0, b1, b2, b3, b4}
}

// buildCrown100 builds the 16x16 100% Completion jeweled golden angel crown (Pal 2).
// Sel-out overhaul: warm amber (7) / bronze (8) on golden crown spikes, soft periwinkle (5) on mini angel wings!
func buildCrown100() *bakeart.Canvas {
	return fromGrid([]string{
		"................",
		"......7777......",
		".....744447.....",
		".55...7667...55.",
		"5445.764667.5445",
		"5465764667675645",
		".56666466766665.",
		"5456666996667545",
		"54556C69B9C67555",
		".3586D69A9D6783.",
		"..886666666778..",
		"..864666666778..",
		"..866777777888..",
		"..877888888888..",
		"...8881111888...",
		"................",
	})
}

// =============================================================================
// PART C: NEW v2 Combat VFX, NPC Prompt & HUD Relic Icons (44 tiles = 1408 B, VRAM 712..755)
// =============================================================================

// buildClawSlash builds 3 frames of 24x16 dynamic feline 3-claw crescent swipe (facing RIGHT, Pal 2).
// Blazing snow-white (4) cutting tips, lemon-gold (6) arcs, sky-cyan (E) & cobalt (F) grooves separating
// 3 unmistakable parallel feline claw blades in a sweeping C-crescent!
func buildClawSlash() [3]*bakeart.Canvas {
	// F0: Energetic starting triple claw crescent sweeping in from upper-left (3 distinct curved claws, H:0)
	f0 := fromGrid([]string{
		".....5555...............",
		"....5444667.............",
		"......EE44467...........",
		".........EE4465.........",
		"..5555......E445........",
		".5444667......45........",
		"...FEE4467..............",
		".......EE4465...........",
		"..........E445..........",
		"..5555......45..........",
		".5444667................",
		"...FEE4467..............",
		".......EE465............",
		".........E45............",
		"........................",
		"........................",
	})
	// F1: Bold full-sweep triple-claw crescent slash spanning 24x16 — 3 distinct white/gold claw arcs
	// carved cleanly by luminous cobalt (F) & cyan (E) speed grooves (H:0, S:0, B:0%)!
	f1 := fromGrid([]string{
		".....55555..............",
		"....544444667...........",
		".....EE64444667.........",
		".......FFE6444465.......",
		"..5555...FFE644445......",
		".54444667FFFE644445.....",
		"...EE644467FF4444445....",
		".....FEE444676444445....",
		"..5555FFE64446444445....",
		".5444667FE6446444467....",
		"...EE44467FE6444467.....",
		".....FEE4467644467......",
		".......FE44644467.......",
		"........F6444467........",
		".........766677.........",
		"..........777...........",
	})
	// F2: Snapping follow-through tapering 3-claw crescent ribbons + blazing star glint at apex
	f2 := fromGrid([]string{
		".............555........",
		"............54467.......",
		".............EE4467.....",
		"...............E4445....",
		"...........55....E445...",
		"..........54467...E445..",
		"...........EE467.764445.",
		".............E4676444467",
		"..............E464444467",
		"..........55...E4444467.",
		".........5467...E44467..",
		"..........EE67...E467...",
		"............E67...77....",
		".............77.........",
		"........................",
		"........................",
	})
	return [3]*bakeart.Canvas{f0, f1, f2}
}

// buildHaloSpin builds 3 frames of 16x16 radiant spinning Golden Halo Boomerang (Pal 2).
// Includes luminous cyan/white (E/5/4) spinning motion-blur starlight core so it gleams like a
// high-speed Ristar/Sonic ring AND keeps interior transparency holes H:0!
func buildHaloSpin() [3]*bakeart.Canvas {
	// F0: Wide horizontal flat glowing golden ellipse spin with crisp side speed-gleams
	f0 := fromGrid([]string{
		"................",
		"................",
		"................",
		"...7777777777...",
		".77664444446677.",
		"54646EEEEEE64645",
		"E466E445544E664E",
		"E466E454454E664E",
		"58676EEEEEE67685",
		".88766444466788.",
		"...8877777788...",
		".....888888.....",
		"................",
		"................",
		"................",
		"................",
	})
	// F1: 35-degree tilted spinning golden halo ring with sparkling motion arcs
	f1 := fromGrid([]string{
		".........55.....",
		".......77467....",
		".....77644467...",
		"....7644664467..",
		"...7646EEEE6467.",
		"..7646E445EE667.",
		".7646EE4544E678.",
		".766EE5445EE678.",
		".866E4454EE678..",
		".876EE544E678...",
		"..876EEEE678....",
		"...87644678.....",
		"....876678......",
		"....54678.......",
		".....55.........",
		"................",
	})
	// F2: Counter-tilted radiant flash phase so 0->1->2 cycles with dazzling 60 FPS spin!
	f2 := fromGrid([]string{
		".....55.........",
		"....76477.......",
		"...76444677.....",
		"..7644664467....",
		".7646EEEE6467...",
		".766EE544E6467..",
		".876E4454EE6467.",
		".876EE5445EE667.",
		"..876EE4544E668.",
		"...876E445EE678.",
		"....876EEEE678..",
		".....87644678...",
		"......876678....",
		".......87645....",
		".........55.....",
		"................",
	})
	return [3]*bakeart.Canvas{f0, f1, f2}
}

// buildSeraphWave builds 2 frames of 16x16 piercing Seraph Crescent angel energy wave (facing RIGHT, Pal 2).
// Sleek razor-curved C-crescent blade: snow-white (4) cutting edge, sky-cyan (E) & bright gold (6) angelic body,
// feathered trailing horn wisps, and royal cobalt (F) + warm amber (7) sel-out!
func buildSeraphWave() [2]*bakeart.Canvas {
	f0 := fromGrid([]string{
		"................",
		"..FFF77.........",
		".FE644455.......",
		"..FFE644455.....",
		"....FE664445....",
		".....FE664445...",
		"......FE644445..",
		"......FE6444445.",
		"......FE6444445.",
		"......FE644445..",
		".....FE664445...",
		"....FE66444F....",
		"..FFE6444FF.....",
		".FE6444FF.......",
		"..FFF77.........",
		"................",
	})
	f1 := fromGrid([]string{
		"..FFF777........",
		".FEE644455......",
		".FFEE6644455....",
		"...FFE6644445...",
		"....FEE6644445..",
		".....FE66444445.",
		".....FE644464445",
		".....FE644644445",
		".....FE644644445",
		".....FE644464445",
		".....FE66444445.",
		"....FEE664444F..",
		"...FFE664444F...",
		".FFEE66444FF....",
		".FEE6444FF......",
		"..FFF777........",
	})
	return [2]*bakeart.Canvas{f0, f1}
}

// buildNpcPrompts builds 2 frames of 8x8 floating mini speech/heart bubble cue (transparent 0 bg, Pal 2).
func buildNpcPrompts() [2]*bakeart.Canvas {
	// F0: Calm rounded snow-white speech bubble with soft periwinkle (5) sel-out & rosy heart (9/B)
	f0 := fromGrid([]string{
		".555555.",
		"54444445",
		"54944945",
		"549B9945",
		"54499445",
		"54444445",
		".334433.",
		"...33...",
	})
	// F1: Bobbed 1px higher & brightened heart with golden sparkle pip on top-right!
	f1 := fromGrid([]string{
		".555564.",
		"54944965",
		"54BB9945",
		"54999945",
		"54499445",
		".334433.",
		"...33...",
		"........",
	})
	return [2]*bakeart.Canvas{f0, f1}
}

// buildHudRelicIcons builds 4 opaque 8x8 HUD upgrade relic icons on Pal 2 [5] HUD pastel backing.
// 0: Starlight Claws, 1: Twin-Spin Halo, 2: Pounce Lunge, 3: Seraph Crescent.
func buildHudRelicIcons() [4]*bakeart.Canvas {
	// Icon 0 (752): Starlight Claws — 3 gleaming gold/white slash marks on dark bronze/indigo crest
	ico0 := fromGrid([]string{
		"58888885",
		"82242228",
		"82462428",
		"84624628",
		"86246248",
		"82462468",
		"82224628",
		"58888885",
	})
	// Icon 1 (753): Twin-Spin Halo — gleaming golden halo ring with sky-cyan center gleam
	ico1 := fromGrid([]string{
		"55877855",
		"58644685",
		"864EE468",
		"86E44E68",
		"86E44E68",
		"874EE478",
		"58766785",
		"55888855",
	})
	// Icon 2 (754): Pounce Lunge — crimson/gold winged cat-paw sprint emblem (crisp slate wing edge on pastel HUD)
	ico2 := fromGrid([]string{
		"55A66A55",
		"43A99A34",
		"449B9944",
		"34A99A43",
		"5A9449A5",
		"5A9999A5",
		"55A99A55",
		"555AA555",
	})
	// Icon 3 (755): Seraph Crescent — radiant white/cyan/gold sleek crescent energy blade
	ico3 := fromGrid([]string{
		"55FFF555",
		"5FE64455",
		"555E6445",
		"555FE645",
		"555FE645",
		"555E6445",
		"5FE64455",
		"55FFF555",
	})
	return [4]*bakeart.Canvas{ico0, ico1, ico2, ico3}
}

// =============================================================================
// PART D: NEW v2 World Upgrade Relic Sprites (16 tiles = 512 B, VRAM 1400..1415)
// =============================================================================

// buildWorldUpgradeRelics builds 4 x 16x16 collectible world upgrade relic emblems (Pal 2 sel-out!).
func buildWorldUpgradeRelics() [4]*bakeart.Canvas {
	// Relic 0 (1400..1403): Starlight Claws — ornate golden medallion slashed by 3 blazing white/gold/cyan claws
	r0 := fromGrid([]string{
		"....77777777....",
		"..776644446677..",
		".76477222277667.",
		".767222E4222767.",
		"76722E462E422768",
		"7672446244622768",
		"76724624462E4768",
		"7672624462446768",
		"7672244624462768",
		"7672246244622768",
		"7672222446222768",
		"8672222E62222778",
		".87722222222778.",
		".87777222277778.",
		"..887766667788..",
		"....88888888....",
	})

	// Relic 1 (1404..1407): Twin-Spin Halo — gleaming intertwined DOUBLE golden halo rings + blazing cyan star gem!
	r1 := fromGrid([]string{
		".......7777.....",
		".....7764467....",
		"....764677647...",
		"..77667E4E6677..",
		".76446674764467.",
		"764677EE4EE76467",
		"7667EE44444EE668",
		"7676E4444444E678",
		"8676E4444444E678",
		"8667EE44444EE668",
		"876467EE4EE76478",
		".87644674764478.",
		"..88766E4E7688..",
		"...8746776468...",
		"....87644688....",
		".....8888.......",
	})

	// Relic 2 (1408..1411): Pounce Lunge — crimson & gold winged cat-paw speed crest with mini angel wings!
	r2 := fromGrid([]string{
		".....777777.....",
		"....76466467....",
		".55.76A99A67.55.",
		"5445769BB9675445",
		"54445A9BB9A54445",
		"54544A9999A44545",
		".5544A4994A4455.",
		"..55A9B44B9A55..",
		"...3A944449A3...",
		"...8A99BB99A8...",
		"...87A9999A78...",
		"....87AAAA78....",
		".....876678.....",
		"......8778......",
		".......88.......",
		"................",
	})

	// Relic 3 (1412..1415): Seraph Crescent — sleek radiant cyan-white & gold angelic crescent cradling a starlight gem!
	r3 := fromGrid([]string{
		".....FFF777.....",
		"...FFE6644677...",
		"..FEE644444667..",
		".FFE6444677667..",
		".FE644678.......",
		"FFE6447F....5...",
		"FE64467E...545..",
		"FE64467F..54445.",
		"FE64467E...545..",
		"FFE6447F....5...",
		".FE644678.......",
		".FFE6444677678..",
		"..FEE644444678..",
		"...FFE6644678...",
		".....FFF7788....",
		".......888......",
	})

	return [4]*bakeart.Canvas{r0, r1, r2, r3}
}

// =============================================================================
// QA Assembly Preview Helpers (for visual inspection only)
// =============================================================================

func assembleDlgBoxPreview(t [8]*bakeart.Canvas, ext [5]*bakeart.Canvas) *bakeart.Canvas {
	c := bakeart.NewCanvas(56, 24)
	c.Fill(11)
	c.BlitOpaque(t[0], 0, 0)
	c.BlitOpaque(t[1], 8, 0)
	c.BlitOpaque(ext[1], 16, 0) // divTop T-junction
	c.BlitOpaque(t[1], 24, 0)
	c.BlitOpaque(t[1], 32, 0)
	c.BlitOpaque(t[1], 40, 0)
	c.BlitOpaque(t[2], 48, 0)

	c.BlitOpaque(t[3], 0, 8)
	c.BlitOpaque(ext[0], 16, 8) // divV divider
	c.BlitOpaque(ext[3], 24, 8) // nameGem
	c.BlitOpaque(ext[4], 32, 8) // nameRule
	c.BlitOpaque(ext[4], 40, 8) // nameRule
	c.BlitOpaque(t[4], 48, 8)

	c.BlitOpaque(t[5], 0, 16)
	c.BlitOpaque(t[6], 8, 16)
	c.BlitOpaque(ext[2], 16, 16) // divBot T-junction
	c.BlitOpaque(t[6], 24, 16)
	c.BlitOpaque(t[6], 32, 16)
	c.BlitOpaque(t[6], 40, 16)
	c.BlitOpaque(t[7], 48, 16)
	return c
}

func assembleBossBarPreview(t [6]*bakeart.Canvas) *bakeart.Canvas {
	c := bakeart.NewCanvas(48, 8)
	c.BlitOpaque(t[5], 0, 0)
	c.BlitOpaque(t[0], 8, 0)
	c.BlitOpaque(t[3], 16, 0)
	c.BlitOpaque(t[2], 24, 0)
	c.BlitOpaque(t[1], 32, 0)
	c.BlitOpaque(t[4], 40, 0)
	return c
}

func assembleMovingPlatPreview(left, mid, right, wing *bakeart.Canvas) *bakeart.Canvas {
	c := bakeart.NewCanvas(72, 16)
	c.Blit(wing, 0, 0)
	c.Blit(left, 12, 0)
	c.Blit(mid, 28, 0)
	c.Blit(right, 44, 0)
	c.Blit(wing.FlipH(), 56, 0)
	return c
}

func assembleSlumberGatePreview(top, bar, bot *bakeart.Canvas) *bakeart.Canvas {
	c := bakeart.NewCanvas(16, 48)
	c.BlitOpaque(top, 0, 0)
	c.BlitOpaque(bar, 0, 16)
	c.BlitOpaque(bar, 0, 24)
	c.BlitOpaque(bot, 0, 32)
	return c
}

// =============================================================================
// Code Generation
// =============================================================================

func generateArtSharedExtGo(stage1Extra, sharedExt, combatV2 []byte) string {
	var sb strings.Builder
	sb.WriteString(bakeart.ApacheHeader)
	sb.WriteString("\n// Code generated by examples/chibitenshi/tools/bake_shared_ext; DO NOT EDIT.\n\n")
	sb.WriteString("package main\n\n")
	sb.WriteString("// Stage 1 extra Plane A tiles (VRAM 801..832), resident shared extended UI/VFX/gizmos\n")
	sb.WriteString("// (VRAM 833..1024), and v2 combat VFX, NPC prompts, & HUD relic icons (VRAM 712..755).\n\n")

	sb.WriteString(`const (
	tileTunnelBase uint16 = 801 // 12 tiles (4x3): Cat-tunnel ceiling & paw keystone arch (swapped per stage)
	tilePillarBase uint16 = 813 // 16 tiles (4x4): Solid wall/pillar masonry (swapped per stage)
	tileHazardBase uint16 = 829 // 4 tiles (2x2): Hazard thorns / brass gear teeth (swapped per stage)

	tileDlgBoxTL      uint16 = 833 // 833..840: 9-slice border TL, T, TR, L, R, BL, B, BR (Pal 3)
	tileBossBarLeft   uint16 = 841 // 841..846: Boss HP capL, empty, half, full, capR, nameplate cap (Pal 2)
	tileHudChimeEmpty uint16 = 847 // Pal 2 pastel-backed HUD unlit chime
	tileHudChimeLit   uint16 = 848 // Pal 2 pastel-backed HUD lit chime
	tileDlgArrow      uint16 = 849 // Pal 2 blinking dialogue advance caret

	tileShockwave0   uint16 = 851 // 851..854: Pal 2 16x16 shockwave frame 0
	tileShockwave1   uint16 = 855 // 855..858: Pal 2 16x16 shockwave frame 1
	tileOrbHostile   uint16 = 859 // 859..862: Pal 2 16x16 hostile Dream-Orb
	tileOrbReflected uint16 = 863 // 863..866: Pal 2 16x16 reflected gold Dream-Orb
	tileSleepBubble0 uint16 = 867 // 867..868: Pal 2 8x8 sleep bubble (2f)
	tileStarChime    uint16 = 871 // 871..874: Pal 2 16x16 Star Chime reward pickup

	tileBounceCloud0   uint16 = 875  // 875..898: Pal 2 32x16 Bounce Cloud x 3f (8 tiles/f)
	tileUpdraft0       uint16 = 899  // 899..916: Pal 2 24x16 Wind Updraft x 3f (6 tiles/f)
	tileBellSwitch0    uint16 = 917  // 917..928: Pal 2 16x16 Bell Switch x 3f (4 tiles/f)
	tileSlumberGate0   uint16 = 929  // 929..940: Pal 2 Slumber Gate (top 2x2, bar0 2x1, bar1 2x1, bot 2x2)
	tileMovePlat0      uint16 = 941  // 941..956: Pal 2 48x16 Moving Platform (left 2x2, mid 2x2, right 2x2, wing 2x2)
	tileCheckpoint0    uint16 = 957  // 957..988: Pal 2 32x32 Checkpoint Lantern Shrine x 2f (16 tiles/f)
	tileStageBadgeBase uint16 = 989  // 989..1008: 5 stage select 16x16 badges (4 tiles each)
	tileCrown100       uint16 = 1009 // 1009..1012: Pal 2 16x16 100% completion crown
	tileDlgDivV        uint16 = 1013 // Pal 3 JRPG portrait well vertical divider
	tileDlgDivTop      uint16 = 1014 // Pal 3 JRPG portrait divider top T-junction
	tileDlgDivBot      uint16 = 1015 // Pal 3 JRPG portrait divider bottom T-junction
	tileDlgNameGem     uint16 = 1016 // Pal 3 JRPG speaker header diamond emblem
	tileDlgNameRule    uint16 = 1017 // Pal 3 JRPG speaker header horizontal filigree rule

	tileClawSlash0  uint16 = 712 // 712..729: 24x16 (3x2 = 6 tiles) x 3f (Pal 2)
	tileHaloSpin0   uint16 = 730 // 730..741: 16x16 (2x2 = 4 tiles) x 3f (Pal 2)
	tileSeraphWave0 uint16 = 742 // 742..749: 16x16 (2x2 = 4 tiles) x 2f (Pal 2)
	tileNpcPrompt0  uint16 = 750 // 750..751: 8x8 x 2f bobbing heart/talk cue (Pal 2)
	tileRelicIcon0  uint16 = 752 // 752..755: 8x8 x 4 HUD upgrade icons (Pal 2)
)

`)

	sb.WriteString(bakeart.FormatGoStringConst("stage1ExtraTiles", stage1Extra))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("artSharedExtTiles", sharedExt))
	sb.WriteString("\n")
	sb.WriteString(bakeart.FormatGoStringConst("artCombatV2Tiles", combatV2))

	return sb.String()
}

func main() {
	// Resolve workspace root cleanly whether invoked from repo root or subdir.
	root := "."
	if _, err := os.Stat(filepath.Join(root, "examples", "chibitenshi")); err != nil {
		root = filepath.Join("..", "..", "..", "..")
	}

	// Verify Pal 3 HUD Lock on Stage 1 Pal 3.
	if err := bakeart.VerifyPal3HUDLock(bakeart.Stage1Pal3); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
		os.Exit(1)
	}

	// --- Build Part A: Stage 1 Extra Plane A Tiles (32 tiles, row-major) ---
	s1Tunnel := buildStage1Tunnel()
	s1Pillar := buildStage1Pillar()
	s1Hazard := buildStage1Hazard()

	var stage1Extra []byte
	stage1Extra = append(stage1Extra, bakeart.EncodePlaneRowMajor(s1Tunnel)...) // 12 tiles (801..812)
	stage1Extra = append(stage1Extra, bakeart.EncodePlaneRowMajor(s1Pillar)...) // 16 tiles (813..828)
	stage1Extra = append(stage1Extra, bakeart.EncodePlaneRowMajor(s1Hazard)...) // 4 tiles  (829..832)

	if len(stage1Extra) != 32*32 {
		fmt.Fprintf(os.Stderr, "FATAL: stage1ExtraTiles length = %d, want 1024\n", len(stage1Extra))
		os.Exit(1)
	}
	if err := auditStage1ExtraTiles(s1Tunnel, s1Pillar, s1Hazard); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: stage1ExtraTiles solid/frontal audit failed: %v\n", err)
		os.Exit(1)
	}

	// --- Build Part B: Shared Extended Art (192 tiles = 6144 bytes) ---
	dlgTiles := buildDlgBoxTiles()
	dlgExt := buildDlgBoxExtTiles()
	// Verify pixel-exact seam continuity for JRPG portrait divider T-junctions.
	for y := 0; y < 8; y++ {
		if dlgExt[1].Get(0, y) != dlgTiles[1].Get(7, y) || dlgExt[1].Get(7, y) != dlgTiles[1].Get(0, y) {
			fmt.Fprintf(os.Stderr, "FATAL: DLG_DIV_TOP horizontal seam mismatch at y=%d\n", y)
			os.Exit(1)
		}
		if dlgExt[2].Get(0, y) != dlgTiles[6].Get(7, y) || dlgExt[2].Get(7, y) != dlgTiles[6].Get(0, y) {
			fmt.Fprintf(os.Stderr, "FATAL: DLG_DIV_BOT horizontal seam mismatch at y=%d\n", y)
			os.Exit(1)
		}
	}
	for x := 0; x < 8; x++ {
		if dlgExt[1].Get(x, 7) != dlgExt[0].Get(x, 0) || dlgExt[0].Get(x, 7) != dlgExt[2].Get(x, 0) {
			fmt.Fprintf(os.Stderr, "FATAL: DLG_DIV vertical seam mismatch at x=%d\n", x)
			os.Exit(1)
		}
	}
	bossBar := buildBossBarTiles()
	chimeEmpty, chimeLit := buildHudChimeTiles()
	dlgArrow := buildDlgArrow()
	badgeCheck := buildUiBadgeCheck()
	purrWave := buildPurrWave()
	orbHostile := buildOrbHostile()
	orbReflected := buildOrbReflected()
	bubbles := buildSleepBubbles()
	miniProjs := buildMiniProjs()
	starChime := buildStarChime()
	bounceClouds := buildBounceClouds()
	updrafts := buildWindUpdrafts()
	bells := buildBellSwitches()
	gateTop, gateBar0, gateBar1, gateBot := buildSlumberGate()
	platL, platM, platR, platWing := buildMovingPlatform()
	shrines := buildCheckpointShrines()
	badges := buildStageBadges()
	crown100 := buildCrown100()

	var sharedExt []byte
	// 0..7 (833..840): Dialogue 9-slice border (8 x 8x8)
	for i := 0; i < 8; i++ {
		sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(dlgTiles[i])...)
	}
	// 8..13 (841..846): Boss HP Bar (6 x 8x8)
	for i := 0; i < 6; i++ {
		sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(bossBar[i])...)
	}
	// 14..15 (847..848): HUD Chime empty/lit
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(chimeEmpty)...)
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(chimeLit)...)
	// 16 (849): Dialogue Arrow
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(dlgArrow)...)
	// 17 (850): UI Badge Check
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(badgeCheck)...)
	// 18..25 (851..858): Purr Wave 16x16 x 2f
	for i := 0; i < 2; i++ {
		sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(purrWave[i])...)
	}
	// 26..29 (859..862): Hostile Dream-Orb 16x16
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(orbHostile)...)
	// 30..33 (863..866): Reflected Gold Dream-Orb 16x16
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(orbReflected)...)
	// 34..35 (867..868): Sleep Bubble 8x8 x 2f
	for i := 0; i < 2; i++ {
		sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(bubbles[i])...)
	}
	// 36..37 (869..870): Mini Projectile 8x8 x 2f
	for i := 0; i < 2; i++ {
		sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(miniProjs[i])...)
	}
	// 38..41 (871..874): Star Chime 16x16
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(starChime)...)
	// 42..65 (875..898): Bounce Cloud 32x16 x 3f
	for i := 0; i < 3; i++ {
		sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(bounceClouds[i])...)
	}
	// 66..83 (899..916): Wind Updraft 24x16 x 3f
	for i := 0; i < 3; i++ {
		sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(updrafts[i])...)
	}
	// 84..95 (917..928): Bell Switch 16x16 x 3f
	for i := 0; i < 3; i++ {
		sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(bells[i])...)
	}
	// 96..107 (929..940): Slumber Gate (top 2x2, bar0 2x1, bar1 2x1, bot 2x2)
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(gateTop)...)
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(gateBar0)...)
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(gateBar1)...)
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(gateBot)...)
	// 108..123 (941..956): Moving Platform (left, mid, right, wing 2x2 each)
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(platL)...)
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(platM)...)
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(platR)...)
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(platWing)...)
	// 124..155 (957..988): Checkpoint Lantern Shrine 32x32 x 2f
	for i := 0; i < 2; i++ {
		sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(shrines[i])...)
	}
	// 156..175 (989..1008): 5 Stage Select Badges 16x16
	for i := 0; i < 5; i++ {
		sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(badges[i])...)
	}
	// 176..179 (1009..1012): 100% Completion Crown 16x16
	sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(crown100)...)
	// 180..184 (1013..1017): JRPG Dialogue Box Divider T-Junctions & Nameplate Chrome (5 x 8x8, Pal 3)
	for i := 0; i < 5; i++ {
		sharedExt = append(sharedExt, bakeart.EncodeSpriteColMajor(dlgExt[i])...)
	}
	// 185..191 (1018..1024): 7 empty reserve tiles
	sharedExt = append(sharedExt, make([]byte, 7*32)...)

	if len(sharedExt) != 192*32 {
		fmt.Fprintf(os.Stderr, "FATAL: artSharedExtTiles length = %d, want 6144\n", len(sharedExt))
		os.Exit(1)
	}

	// --- Build Part C: NEW v2 Combat VFX, NPC Prompt & HUD Relic Icons (44 tiles = 1408 bytes, VRAM 712..755) ---
	clawSlash := buildClawSlash()
	haloSpin := buildHaloSpin()
	seraphWave := buildSeraphWave()
	npcPrompts := buildNpcPrompts()
	hudRelics := buildHudRelicIcons()

	var combatV2 []byte
	// 712..729: Claw Slash 24x16 (3x2 = 6 tiles) x 3f = 18 tiles
	for i := 0; i < 3; i++ {
		combatV2 = append(combatV2, bakeart.EncodeSpriteColMajor(clawSlash[i])...)
	}
	// 730..741: Halo Spin 16x16 (2x2 = 4 tiles) x 3f = 12 tiles
	for i := 0; i < 3; i++ {
		combatV2 = append(combatV2, bakeart.EncodeSpriteColMajor(haloSpin[i])...)
	}
	// 742..749: Seraph Wave 16x16 (2x2 = 4 tiles) x 2f = 8 tiles
	for i := 0; i < 2; i++ {
		combatV2 = append(combatV2, bakeart.EncodeSpriteColMajor(seraphWave[i])...)
	}
	// 750..751: NPC Prompt 8x8 x 2f = 2 tiles
	for i := 0; i < 2; i++ {
		combatV2 = append(combatV2, bakeart.EncodeSpriteColMajor(npcPrompts[i])...)
	}
	// 752..755: HUD Relic Icons 8x8 x 4 = 4 tiles
	for i := 0; i < 4; i++ {
		combatV2 = append(combatV2, bakeart.EncodeSpriteColMajor(hudRelics[i])...)
	}

	if len(combatV2) != 44*32 {
		fmt.Fprintf(os.Stderr, "FATAL: artCombatV2Tiles length = %d, want 1408\n", len(combatV2))
		os.Exit(1)
	}

	// --- Build Part D: NEW v2 World Upgrade Relics (16 tiles = 512 bytes, VRAM 1400..1415) ---
	worldRelics := buildWorldUpgradeRelics()
	var relicV2 []byte
	for i := 0; i < 4; i++ {
		relicV2 = append(relicV2, bakeart.EncodeSpriteColMajor(worldRelics[i])...)
	}

	if len(relicV2) != 16*32 {
		fmt.Fprintf(os.Stderr, "FATAL: artRelicV2Tiles length = %d, want 512\n", len(relicV2))
		os.Exit(1)
	}

	// --- Automated v2 Sprite Hygiene & Sel-Out / Anti-Jaggy Audit ---
	type auditEntry struct {
		name        string
		c           *bakeart.Canvas
		checkSelOut bool
		seamMask    uint8
	}
	allEntries := []auditEntry{
		{"S1_TUNNEL", s1Tunnel, true, bakeart.SeamLeft | bakeart.SeamRight},
		{"S1_PILLAR", s1Pillar, false, 0},
		{"S1_HAZARD", s1Hazard, true, bakeart.SeamBottom},
		{"DLG_TL", dlgTiles[0], false, 0}, {"DLG_T", dlgTiles[1], false, 0}, {"DLG_TR", dlgTiles[2], false, 0},
		{"DLG_L", dlgTiles[3], false, 0}, {"DLG_R", dlgTiles[4], false, 0},
		{"DLG_BL", dlgTiles[5], false, 0}, {"DLG_B", dlgTiles[6], false, 0}, {"DLG_BR", dlgTiles[7], false, 0},
		{"DLG_DIVV", dlgExt[0], false, 0}, {"DLG_DIVT", dlgExt[1], false, 0}, {"DLG_DIVB", dlgExt[2], false, 0},
		{"DLG_GEM", dlgExt[3], false, 0}, {"DLG_RULE", dlgExt[4], false, 0},
		{"BOSS_CAPL", bossBar[0], false, 0}, {"BOSS_EMPTY", bossBar[1], false, 0}, {"BOSS_HALF", bossBar[2], false, 0},
		{"BOSS_FULL", bossBar[3], false, 0}, {"BOSS_CAPR", bossBar[4], false, 0}, {"BOSS_ICON", bossBar[5], false, 0},
		{"HUD_CHIME0", chimeEmpty, false, 0}, {"HUD_CHIME1", chimeLit, false, 0},
		{"DLG_ARROW", dlgArrow, false, 0}, {"UI_CHECK", badgeCheck, true, 0},
		{"PURR_F0", purrWave[0], true, 0}, {"PURR_F1", purrWave[1], true, 0},
		{"ORB_HOSTILE", orbHostile, true, 0}, {"ORB_GOLD", orbReflected, true, 0},
		{"BUBBLE_F0", bubbles[0], true, 0}, {"BUBBLE_F1", bubbles[1], true, 0},
		{"MINIPROJ_F0", miniProjs[0], true, 0}, {"MINIPROJ_F1", miniProjs[1], true, 0},
		{"STAR_CHIME", starChime, true, 0},
		{"CLOUD_F0", bounceClouds[0], true, 0}, {"CLOUD_F1", bounceClouds[1], true, 0}, {"CLOUD_F2", bounceClouds[2], true, 0},
		{"UPDRAFT_F0", updrafts[0], true, bakeart.SeamTop | bakeart.SeamBottom},
		{"UPDRAFT_F1", updrafts[1], true, bakeart.SeamTop | bakeart.SeamBottom},
		{"UPDRAFT_F2", updrafts[2], true, bakeart.SeamTop | bakeart.SeamBottom},
		{"BELL_F0", bells[0], true, 0}, {"BELL_F1", bells[1], true, 0}, {"BELL_F2", bells[2], true, 0},
		{"GATE_TOP", gateTop, true, bakeart.SeamBottom},
		{"GATE_BAR0", gateBar0, true, bakeart.SeamTop | bakeart.SeamBottom},
		{"GATE_BAR1", gateBar1, true, bakeart.SeamTop | bakeart.SeamBottom},
		{"GATE_BOT", gateBot, true, bakeart.SeamTop},
		{"PLAT_L", platL, true, bakeart.SeamRight},
		{"PLAT_M", platM, true, bakeart.SeamLeft | bakeart.SeamRight},
		{"PLAT_R", platR, true, bakeart.SeamLeft},
		{"PLAT_WING", platWing, true, 0},
		{"SHRINE_F0", shrines[0], true, 0}, {"SHRINE_F1", shrines[1], true, 0},
		{"BADGE_S1", badges[0], true, 0}, {"BADGE_S2", badges[1], true, 0}, {"BADGE_S3", badges[2], true, 0},
		{"BADGE_S4", badges[3], true, 0}, {"BADGE_S5", badges[4], true, 0},
		{"CROWN_100", crown100, true, 0},
		// NEW v2 combat VFX, NPC prompts, HUD icons & world upgrade relics:
		{"CLAW_F0", clawSlash[0], true, 0}, {"CLAW_F1", clawSlash[1], true, 0}, {"CLAW_F2", clawSlash[2], true, 0},
		{"HALO_F0", haloSpin[0], true, 0}, {"HALO_F1", haloSpin[1], true, 0}, {"HALO_F2", haloSpin[2], true, 0},
		{"SERAPH_F0", seraphWave[0], true, 0}, {"SERAPH_F1", seraphWave[1], true, 0},
		{"NPC_PRM_F0", npcPrompts[0], true, 0}, {"NPC_PRM_F1", npcPrompts[1], true, 0},
		{"RELIC_ICO0", hudRelics[0], false, 0}, {"RELIC_ICO1", hudRelics[1], false, 0},
		{"RELIC_ICO2", hudRelics[2], false, 0}, {"RELIC_ICO3", hudRelics[3], false, 0},
		{"RELIC_W0", worldRelics[0], true, 0}, {"RELIC_W1", worldRelics[1], true, 0},
		{"RELIC_W2", worldRelics[2], true, 0}, {"RELIC_W3", worldRelics[3], true, 0},
	}

	totalHoles, totalStrays, totalSelFails, totalDoubles := 0, 0, 0, 0
	for _, e := range allEntries {
		if e.checkSelOut {
			v2 := bakeart.AuditSpriteV2(e.c, bakeart.SelOutOpts{
				MaxBlackExtPct: 35,
				AllowSeamMask:  e.seamMask,
			})
			totalHoles += v2.Hygiene.InteriorHoleCount
			totalStrays += v2.Hygiene.StrayPixelCount
			totalDoubles += v2.SelOut.ExtBlackDoubleCount
			if !v2.Pass {
				totalSelFails++
				fmt.Fprintf(os.Stderr, "AUDIT FAIL %s: %v\n", e.name, v2.Reasons)
			}
			fmt.Printf("%-12s %2dx%2d  H:%d  S:%d  B:%2d%%  D:%d  Y:%2d  NZ:%3d\n",
				e.name, e.c.W, e.c.H,
				v2.Hygiene.InteriorHoleCount, v2.Hygiene.StrayPixelCount,
				v2.SelOut.BlackExteriorPct, v2.SelOut.ExtBlackDoubleCount,
				v2.Hygiene.MaxY, v2.Hygiene.NonZeroPixels)
		} else {
			hyg := e.c.AuditSprite()
			totalHoles += hyg.InteriorHoleCount
			totalStrays += hyg.StrayPixelCount
			fmt.Printf("%-12s %2dx%2d  H:%d  S:%d  [UI/BG]    Y:%2d  NZ:%3d\n",
				e.name, e.c.W, e.c.H, hyg.InteriorHoleCount, hyg.StrayPixelCount, hyg.MaxY, hyg.NonZeroPixels)
		}
	}
	fmt.Printf("TOTAL AUDIT: %d pieces | Holes=%d | Strays=%d | Doubles=%d | SelOutFails=%d | stage1Extra=%dB(32t) | sharedExt=%dB(192t) | combatV2=%dB(44t) | relicV2=%dB(16t)\n",
		len(allEntries), totalHoles, totalStrays, totalDoubles, totalSelFails,
		len(stage1Extra), len(sharedExt), len(combatV2), len(relicV2))

	if totalHoles != 0 || totalStrays != 0 || totalDoubles != 0 || totalSelFails != 0 {
		fmt.Fprintf(os.Stderr, "FATAL: v2 sprite hygiene/sel-out check failed (H=%d S=%d D=%d F=%d)\n",
			totalHoles, totalStrays, totalDoubles, totalSelFails)
		os.Exit(1)
	}
	for i, c := range bounceClouds {
		if got := c.AuditSprite().MaxY; got != 15 {
			fmt.Fprintf(os.Stderr, "FATAL: CLOUD_F%d MaxY=%d, want 15\n", i, got)
			os.Exit(1)
		}
	}
	for i, c := range shrines {
		if got := c.AuditSprite().MaxY; got != 31 {
			fmt.Fprintf(os.Stderr, "FATAL: SHRINE_F%d MaxY=%d, want 31\n", i, got)
			os.Exit(1)
		}
	}

	// --- Write examples/chibitenshi/art_shared_ext.go ---
	outGoPath := filepath.Join(root, "examples", "chibitenshi", "art_shared_ext.go")
	code := generateArtSharedExtGo(stage1Extra, sharedExt, combatV2)
	if err := bakeart.WriteFormattedGo(outGoPath, []byte(code)); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: write %s: %v\n", outGoPath, err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s\n", outGoPath)

	// --- Render 4x Checkerboard v2 QA Contact Sheet ---
	p3 := bakeart.Stage1Pal3
	p2 := bakeart.Pal2Universal
	sel45 := bakeart.SelOutOpts{MaxBlackExtPct: 35}
	rows := [][]bakeart.QACell{
		// Row 1: Stage 1 Extra Plane A Tiles (Pal 3)
		{
			{Label: "S1 TUNNEL 4X3", Canvas: s1Tunnel, Pal: p3, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 35, AllowSeamMask: bakeart.SeamLeft | bakeart.SeamRight}},
			{Label: "S1 PILLAR 4X4", Canvas: s1Pillar, Pal: p3, Opaque: true},
			{Label: "S1 HAZARD 2X2", Canvas: s1Hazard, Pal: p3, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 35, AllowSeamMask: bakeart.SeamBottom}},
		},
		// Row 2: Dialogue 9-slice (Pal 3) + Assembled Preview
		{
			{Label: "DLG TL", Canvas: dlgTiles[0], Pal: p3},
			{Label: "DLG T", Canvas: dlgTiles[1], Pal: p3, Opaque: true},
			{Label: "DLG TR", Canvas: dlgTiles[2], Pal: p3},
			{Label: "DLG L", Canvas: dlgTiles[3], Pal: p3, Opaque: true},
			{Label: "DLG R", Canvas: dlgTiles[4], Pal: p3, Opaque: true},
			{Label: "DLG BL", Canvas: dlgTiles[5], Pal: p3},
			{Label: "DLG B", Canvas: dlgTiles[6], Pal: p3, Opaque: true},
			{Label: "DLG BR", Canvas: dlgTiles[7], Pal: p3},
			{Label: "DLG DIVT", Canvas: dlgExt[1], Pal: p3, Opaque: true},
			{Label: "DLG DIVV", Canvas: dlgExt[0], Pal: p3, Opaque: true},
			{Label: "DLG DIVB", Canvas: dlgExt[2], Pal: p3, Opaque: true},
			{Label: "DLG GEM", Canvas: dlgExt[3], Pal: p3, Opaque: true},
			{Label: "DLG RULE", Canvas: dlgExt[4], Pal: p3, Opaque: true},
			{Label: "DLG BOX PREVIEW", Canvas: assembleDlgBoxPreview(dlgTiles, dlgExt), Pal: p3},
		},
		// Row 3: Boss HP Bar + HUD UI Icons (Pal 2)
		{
			{Label: "HP CAPL", Canvas: bossBar[0], Pal: p2, Opaque: true},
			{Label: "HP EMPTY", Canvas: bossBar[1], Pal: p2, Opaque: true},
			{Label: "HP HALF", Canvas: bossBar[2], Pal: p2, Opaque: true},
			{Label: "HP FULL", Canvas: bossBar[3], Pal: p2, Opaque: true},
			{Label: "HP CAPR", Canvas: bossBar[4], Pal: p2, Opaque: true},
			{Label: "HP ICON", Canvas: bossBar[5], Pal: p2, Opaque: true},
			{Label: "BOSS BAR PREVIEW", Canvas: assembleBossBarPreview(bossBar), Pal: p2, Opaque: true},
			{Label: "CHIME 0", Canvas: chimeEmpty, Pal: p2, Opaque: true},
			{Label: "CHIME 1", Canvas: chimeLit, Pal: p2, Opaque: true},
			{Label: "DLG ARR", Canvas: dlgArrow, Pal: p2, Opaque: true},
			{Label: "CHECK", Canvas: badgeCheck, Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
		},
		// Row 4: Purr Wave, Projectiles, Star Chime (Pal 2, Sel-Out)
		{
			{Label: "PURR F0", Canvas: purrWave[0], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "PURR F1", Canvas: purrWave[1], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "ORB HOSTILE", Canvas: orbHostile, Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "ORB GOLD", Canvas: orbReflected, Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "BUB F0", Canvas: bubbles[0], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "BUB F1", Canvas: bubbles[1], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "PROJ F0", Canvas: miniProjs[0], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "PROJ F1", Canvas: miniProjs[1], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "STAR CHIME", Canvas: starChime, Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
		},
		// Row 5: Bounce Cloud (3f, baseline checked, Sel-Out) + Wind Updraft (3f)
		{
			{Label: "CLOUD F0 IDLE", Canvas: bounceClouds[0], Pal: p2, ShowBaseline: true, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "CLOUD F1 SQUISH", Canvas: bounceClouds[1], Pal: p2, ShowBaseline: true, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "CLOUD F2 BOUNCE", Canvas: bounceClouds[2], Pal: p2, ShowBaseline: true, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "UPDRAFT F0", Canvas: updrafts[0], Pal: p2, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 45, AllowSeamMask: bakeart.SeamTop | bakeart.SeamBottom}},
			{Label: "UPDRAFT F1", Canvas: updrafts[1], Pal: p2, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 45, AllowSeamMask: bakeart.SeamTop | bakeart.SeamBottom}},
			{Label: "UPDRAFT F2", Canvas: updrafts[2], Pal: p2, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 45, AllowSeamMask: bakeart.SeamTop | bakeart.SeamBottom}},
		},
		// Row 6: Bell Switch (3f) + Slumber Gate Pieces + Assembled Gate
		{
			{Label: "BELL F0", Canvas: bells[0], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "BELL F1", Canvas: bells[1], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "BELL F2", Canvas: bells[2], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "GATE TOP", Canvas: gateTop, Pal: p2, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 45, AllowSeamMask: bakeart.SeamBottom}},
			{Label: "GATE B0", Canvas: gateBar0, Pal: p2, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 45, AllowSeamMask: bakeart.SeamTop | bakeart.SeamBottom}},
			{Label: "GATE B1", Canvas: gateBar1, Pal: p2, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 45, AllowSeamMask: bakeart.SeamTop | bakeart.SeamBottom}},
			{Label: "GATE BOT", Canvas: gateBot, Pal: p2, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 45, AllowSeamMask: bakeart.SeamTop}},
			{Label: "GATE LOCKED", Canvas: assembleSlumberGatePreview(gateTop, gateBar0, gateBot), Pal: p2},
			{Label: "GATE OPEN", Canvas: assembleSlumberGatePreview(gateTop, gateBar1, gateBot), Pal: p2},
		},
		// Row 7: Moving Platform Pieces + Assembled + Checkpoint Shrine (2f, baseline checked, Sel-Out)
		{
			{Label: "PLAT L", Canvas: platL, Pal: p2, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 45, AllowSeamMask: bakeart.SeamRight}},
			{Label: "PLAT M", Canvas: platM, Pal: p2, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 45, AllowSeamMask: bakeart.SeamLeft | bakeart.SeamRight}},
			{Label: "PLAT R", Canvas: platR, Pal: p2, ShowSelOut: true, SelOutOpts: bakeart.SelOutOpts{MaxBlackExtPct: 45, AllowSeamMask: bakeart.SeamLeft}},
			{Label: "PLAT WING", Canvas: platWing, Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "MOVING PLAT PREVIEW", Canvas: assembleMovingPlatPreview(platL, platM, platR, platWing), Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "SHRINE F0 UNLIT", Canvas: shrines[0], Pal: p2, ShowBaseline: true, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "SHRINE F1 LIT", Canvas: shrines[1], Pal: p2, ShowBaseline: true, ShowSelOut: true, SelOutOpts: sel45},
		},
		// Row 8: 5 Stage Select Badges + 100% Crown
		{
			{Label: "BADGE S1", Canvas: badges[0], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "BADGE S2", Canvas: badges[1], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "BADGE S3", Canvas: badges[2], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "BADGE S4", Canvas: badges[3], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "BADGE S5", Canvas: badges[4], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "CROWN 100%", Canvas: crown100, Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
		},
		// Row 9: NEW v2 Combat VFX — CLAW SLASH 3f (24x16) + HALO SPIN 3f (16x16)
		{
			{Label: "CLAW SLASH F0", Canvas: clawSlash[0], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "CLAW SLASH F1", Canvas: clawSlash[1], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "CLAW SLASH F2", Canvas: clawSlash[2], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "HALO SPIN F0", Canvas: haloSpin[0], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "HALO SPIN F1", Canvas: haloSpin[1], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "HALO SPIN F2", Canvas: haloSpin[2], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
		},
		// Row 10: NEW v2 Combat VFX & NPC — SERAPH WAVE 2f + NPC PROMPT 2f + HUD RELIC ICONS 4x
		{
			{Label: "SERAPH WAVE F0", Canvas: seraphWave[0], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "SERAPH WAVE F1", Canvas: seraphWave[1], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "NPC PROMPT F0", Canvas: npcPrompts[0], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "NPC PROMPT F1", Canvas: npcPrompts[1], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "HUD RELIC 0 CLAW", Canvas: hudRelics[0], Pal: p2, Opaque: true},
			{Label: "HUD RELIC 1 HALO", Canvas: hudRelics[1], Pal: p2, Opaque: true},
			{Label: "HUD RELIC 2 LUNGE", Canvas: hudRelics[2], Pal: p2, Opaque: true},
			{Label: "HUD RELIC 3 SERAPH", Canvas: hudRelics[3], Pal: p2, Opaque: true},
		},
		// Row 11: NEW v2 World Upgrade Relics 4x (16x16, VRAM 1400..1415)
		{
			{Label: "RELIC 0 STAR CLAWS", Canvas: worldRelics[0], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "RELIC 1 TWIN HALO", Canvas: worldRelics[1], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "RELIC 2 POUNCE", Canvas: worldRelics[2], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
			{Label: "RELIC 3 SERAPH", Canvas: worldRelics[3], Pal: p2, ShowSelOut: true, SelOutOpts: sel45},
		},
	}

	qaImg := bakeart.RenderSpriteContactSheet("CHIBI TENSHI SHARED EXT + COMBAT VFX QA (712..755, 801..1024, 1400..1415)", rows, 4)
	qaPath := filepath.Join(root, "build", "qa", "shared_ext_qa.png")
	if err := bakeart.SavePNG(qaPath, qaImg); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: save QA sheet: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s\n", qaPath)
}
