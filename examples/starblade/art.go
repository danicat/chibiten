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

// VRAM tile layout for Starblade (well within the 1536-tile VDP budget).
const (
	tileEmpty uint16 = 0

	// Background & parallax tiles (Palette 0).
	tileStarA    uint16 = 1
	tileStarB    uint16 = 2
	tileStarC    uint16 = 3
	tileNebula0  uint16 = 4 // 4..7: 4 nebula cloud tiles
	tileTruss0   uint16 = 8
	tileTruss1   uint16 = 9
	tileTruss2   uint16 = 10
	tileTruss3   uint16 = 11
	tileDeckTop0 uint16 = 12
	tileDeckTop1 uint16 = 13
	tileDeckMid0 uint16 = 14
	tileDeckMid1 uint16 = 15
	tileDeckVent uint16 = 16
	tileDeckPipe uint16 = 17
	tileDeckBay  uint16 = 18
	tileDeckBot0 uint16 = 19
	tileDeckBot1 uint16 = 20
	tilePlanet   uint16 = 24 // 24..39: 4x4 row-major gas giant planet

	// Window HUD & font tiles.
	tileFont      uint16 = 48 // 48..57 = '0'..'9'
	tileBarFill   uint16 = 58
	tileBarEmpty  uint16 = 59
	tileLifeIcon  uint16 = 60
	tileHudBorder uint16 = 61

	// Player Starfighter sprites (Palette 1, column-major).
	tileShipLevel uint16 = 64  // 4x2 = 8 tiles (64..71)
	tileShipUp    uint16 = 72  // 4x2 = 8 tiles (72..79)
	tileShipDown  uint16 = 80  // 4x2 = 8 tiles (80..87)
	tileThrust0   uint16 = 88  // 2x1 = 2 tiles (88..89)
	tileThrust1   uint16 = 90  // 2x1 = 2 tiles (90..91)
	tileOrb0      uint16 = 92  // 2x2 = 4 tiles (92..95)
	tileOrb1      uint16 = 96  // 2x2 = 4 tiles (96..99)

	// Projectiles & FX sprites.
	tileLaser  uint16 = 100 // 2x1 = 2 tiles (100..101), Pal 1
	tileBeam0  uint16 = 102 // 3x2 = 6 tiles (102..107), Pal 1
	tileBeam1  uint16 = 108 // 3x2 = 6 tiles (108..113), Pal 1
	tileBoom0  uint16 = 114 // 2x2 = 4 tiles (114..117), Pal 2
	tileBoom1  uint16 = 118 // 2x2 = 4 tiles (118..121), Pal 2
	tileBoom2  uint16 = 122 // 2x2 = 4 tiles (122..125), Pal 2

	// Enemy sprites (Palette 2, column-major).
	tileDroneHull  uint16 = 128 // 2x2 = 4 tiles (128..131)
	tileDroneCore0 uint16 = 132 // 1x1 = 1 tile
	tileDroneCore1 uint16 = 133 // 1x1 = 1 tile
	tileDiverHull  uint16 = 136 // 3x2 = 6 tiles (136..141)
	tileDiverEx0   uint16 = 142 // 1x1 = 1 tile
	tileDiverEx1   uint16 = 143 // 1x1 = 1 tile
	tileTurretBase uint16 = 144 // 2x2 = 4 tiles (144..147)
	tileTurretGun  uint16 = 148 // 2x1 = 2 tiles (148..149)

	// Mini-Boss 48x32 multi-sprite Dreadnought (Palette 2, hit-flash Palette 3).
	tileBossFront uint16 = 152 // 4x4 = 16 tiles (152..167)
	tileBossRear  uint16 = 168 // 2x4 = 8 tiles (168..175)
	tileBossPod   uint16 = 176 // 2x1 = 2 tiles (176..177)
	tileBossCore0 uint16 = 178 // 2x2 = 4 tiles (178..181)
	tileBossCore1 uint16 = 182 // 2x2 = 4 tiles (182..185)
)

func hexNibble(c byte) byte {
	switch {
	case c >= '1' && c <= '9':
		return c - '0'
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	default:
		return 0
	}
}

// loadSpriteArt packs a (wTiles*8) x (hTiles*8) ASCII pixel-art string into VRAM
// using Mega Drive column-major sprite tile order.
func loadSpriteArt(scr *chibiten.Screen, baseTile uint16, wTiles, hTiles uint8, art string) {
	width := int(wTiles) * 8
	for tx := uint8(0); tx < wTiles; tx++ {
		for ty := uint8(0); ty < hTiles; ty++ {
			var tile [32]byte
			for py := 0; py < 8; py++ {
				rowOff := (int(ty)*8+py)*width + int(tx)*8
				for px := 0; px < 8; px += 2 {
					hi := hexNibble(art[rowOff+px])
					lo := hexNibble(art[rowOff+px+1])
					tile[py*4+(px>>1)] = (hi << 4) | lo
				}
			}
			scr.LoadTile(baseTile+uint16(tx*hTiles+ty), tile)
		}
	}
}

// loadGridArt packs a (wTiles*8) x (hTiles*8) ASCII pixel-art string into VRAM
// using row-major tile order for Plane A/B backgrounds.
func loadGridArt(scr *chibiten.Screen, baseTile uint16, wTiles, hTiles uint8, art string) {
	width := int(wTiles) * 8
	for ty := uint8(0); ty < hTiles; ty++ {
		for tx := uint8(0); tx < wTiles; tx++ {
			var tile [32]byte
			for py := 0; py < 8; py++ {
				rowOff := (int(ty)*8+py)*width + int(tx)*8
				for px := 0; px < 8; px += 2 {
					hi := hexNibble(art[rowOff+px])
					lo := hexNibble(art[rowOff+px+1])
					tile[py*4+(px>>1)] = (hi << 4) | lo
				}
			}
			scr.LoadTile(baseTile+uint16(ty*wTiles+tx), tile)
		}
	}
}

func loadPalettes(scr *chibiten.Screen) {
	// Palette 0: Deep space, nebula, ringed planet, orbital station deck, HUD.
	scr.SetPaletteColor(0, 0, 0, 0, 1)  // deep midnight backdrop
	scr.SetPaletteColor(0, 1, 1, 0, 2)  // dark nebula purple
	scr.SetPaletteColor(0, 2, 2, 1, 4)  // mid nebula violet
	scr.SetPaletteColor(0, 3, 3, 2, 6)  // bright nebula / star blue
	scr.SetPaletteColor(0, 4, 1, 2, 3)  // dark steel shadow
	scr.SetPaletteColor(0, 5, 2, 3, 4)  // mid steel blue-grey
	scr.SetPaletteColor(0, 6, 4, 5, 6)  // light steel highlight
	scr.SetPaletteColor(0, 7, 6, 7, 7)  // metallic specular
	scr.SetPaletteColor(0, 8, 4, 1, 1)  // planet shadow rust
	scr.SetPaletteColor(0, 9, 6, 3, 1)  // planet amber / caution orange
	scr.SetPaletteColor(0, 10, 7, 6, 3) // warm gold / star
	scr.SetPaletteColor(0, 11, 1, 4, 5) // teal deck vent
	scr.SetPaletteColor(0, 12, 2, 6, 7) // bright cyan reactor light
	scr.SetPaletteColor(0, 13, 0, 1, 2) // deep girder trench
	scr.SetPaletteColor(0, 14, 6, 1, 2) // red beacon light
	scr.SetPaletteColor(0, 15, 7, 7, 7) // pure white HUD / stars

	// Palette 1: Player Starfighter, thruster flame, charge orb, laser & plasma beam.
	scr.SetPaletteColor(1, 1, 0, 1, 3)  // deep navy outline
	scr.SetPaletteColor(1, 2, 1, 2, 5)  // cobalt wing dark
	scr.SetPaletteColor(1, 3, 2, 4, 7)  // azure wing highlight
	scr.SetPaletteColor(1, 4, 3, 4, 5)  // dark silver shadow
	scr.SetPaletteColor(1, 5, 5, 6, 7)  // light silver hull
	scr.SetPaletteColor(1, 6, 7, 7, 7)  // pure white specular / core
	scr.SetPaletteColor(1, 7, 0, 5, 6)  // deep cyan energy
	scr.SetPaletteColor(1, 8, 2, 7, 7)  // bright electric cyan
	scr.SetPaletteColor(1, 9, 5, 7, 7)  // pale ice-cyan glow
	scr.SetPaletteColor(1, 10, 6, 3, 0) // dark amber
	scr.SetPaletteColor(1, 11, 7, 5, 1) // bright gold
	scr.SetPaletteColor(1, 12, 7, 7, 3) // pale yellow-white
	scr.SetPaletteColor(1, 13, 6, 1, 2) // crimson wing stripe
	scr.SetPaletteColor(1, 14, 2, 2, 3) // gunmetal engine
	scr.SetPaletteColor(1, 15, 4, 4, 5) // mid metallic grey

	// Palette 2: Enemies, Mini-Boss Dreadnought, explosions.
	scr.SetPaletteColor(2, 1, 2, 0, 1)  // deep maroon outline
	scr.SetPaletteColor(2, 2, 4, 1, 1)  // dark crimson armor
	scr.SetPaletteColor(2, 3, 6, 1, 2)  // bright crimson armor
	scr.SetPaletteColor(2, 4, 7, 3, 2)  // coral highlight
	scr.SetPaletteColor(2, 5, 2, 2, 3)  // dark gunmetal
	scr.SetPaletteColor(2, 6, 3, 4, 5)  // mid gunmetal steel
	scr.SetPaletteColor(2, 7, 5, 6, 6)  // light steel highlight
	scr.SetPaletteColor(2, 8, 6, 3, 0)  // fiery dark orange
	scr.SetPaletteColor(2, 9, 7, 5, 1)  // bright orange-gold
	scr.SetPaletteColor(2, 10, 7, 7, 2) // bright yellow
	scr.SetPaletteColor(2, 11, 7, 7, 7) // white hot core
	scr.SetPaletteColor(2, 12, 1, 4, 2) // dark emerald
	scr.SetPaletteColor(2, 13, 2, 7, 4) // glowing alien green
	scr.SetPaletteColor(2, 14, 5, 1, 5) // deep magenta core
	scr.SetPaletteColor(2, 15, 7, 4, 7) // bright magenta glow

	// Palette 3: Arcade white-hot hit-flash palette for Mini-Boss.
	scr.SetPaletteColor(3, 1, 4, 4, 6)
	scr.SetPaletteColor(3, 2, 5, 5, 7)
	scr.SetPaletteColor(3, 3, 6, 6, 7)
	for i := uint8(4); i < 16; i++ {
		scr.SetPaletteColor(3, i, 7, 7, 7)
	}
}

// --- Background & Parallax Art (Palette 0) ---

const (
	artStarA = "" +
		"........" +
		"..3....." +
		"........" +
		"........" +
		"......2." +
		"........" +
		"........" +
		"........"

	artStarB = "" +
		"........" +
		"...3...." +
		"..3F3..." +
		"...3...." +
		"........" +
		"........" +
		".1......" +
		"........"

	artStarC = "" +
		"........" +
		"........" +
		"....9..." +
		"...9A9.." +
		"....9..." +
		"........" +
		"........" +
		"........"

	// 4 nebula tiles (8x8 each) for soft far-background clouds.
	artNebula0 = "" +
		"....1.1." +
		"..1.121." +
		".1212221" +
		".1223221" +
		"..12221." +
		"...121.." +
		"....1..." +
		"........"

	artNebula1 = "" +
		"..1.1.1." +
		".1212121" +
		"12223221" +
		"1232221." +
		".122121." +
		"..1.1.1." +
		"........" +
		"........"

	artNebula2 = "" +
		"........" +
		"...1.1.." +
		".1.121.." +
		"121221.." +
		".1221..." +
		"..11...." +
		"........" +
		"........"

	artNebula3 = "" +
		".....1.." +
		"...121.." +
		"..12321." +
		".122221." +
		"..1211.." +
		"...1...." +
		"........" +
		"........"

	// 32x32 (4x4 tiles) Crescent Gas-Giant Planet with atmosphere & bands.
	artPlanet = "" +
		"...........3333333333..........." +
		"........333677777766333........." +
		"......33677AA999999AA7633......." +
		".....367AA99988888999AA763......" +
		"....36AA998888888888899AA63....." +
		"...37AA99888999999888889AA73...." +
		"..37AA999999AAAAAA99988889A73..." +
		"..37A999AAA777777AAA998888893..." +
		".37A99888889999999888881111113.." +
		".37A98888888888888811111111111.." +
		".36A99999999998888111111111111.." +
		"367AA999AAAA9998811111111111111." +
		"37AA99AA777AA998811111111111111." +
		"37A9988899998888111111111111111." +
		"37A9888888888811111111111111111." +
		"37A9888888881111111111111111111." +
		"37AA999999881111111111111111111." +
		"37AAA99998811111111111111111111." +
		"367AA99888111111111111111111111." +
		"36AA988881111111111111111111111." +
		".36A98881111111111111111111111.." +
		".36A98811111111111111111111111.." +
		".33698811111111111111111111111.." +
		"..369811111111111111111111111..." +
		"..33881111111111111111111111...." +
		"...331111111111111111111111....." +
		"....3111111111111111111111......" +
		".....31111111111111111111......." +
		"......111111111111111111........" +
		"........11111111111111.........." +
		"...........11111111............." +
		"................................"

	// Mid-layer distant orbital superstructure (0.5x parallax).
	artTruss0 = "" +
		"........" +
		"........" +
		"...E...." +
		"...4...." +
		"..454..." +
		"..4D4..." +
		".45D54.." +
		"44DDD444"

	artTruss1 = "" +
		"........" +
		"........" +
		"........" +
		"........" +
		"........" +
		"44444444" +
		"5D4DD4D5" +
		"44DDDD44"

	artTruss2 = "" +
		"44DDD444" +
		"45D4D5D4" +
		"4DD4DD44" +
		"4D444D44" +
		"45D4D5D4" +
		"44DDD444" +
		"4D454D44" +
		"44DDD444"

	artTruss3 = "" +
		"44444444" +
		"D4DDDD4D" +
		"D4D44D4D" +
		"D4DDDD4D" +
		"44444444" +
		"DD4554DD" +
		"DD4DD4DD" +
		"44444444"

	// Foreground metallic orbital station deck (Plane A, 1.0x parallax).
	artDeckTop0 = "" +
		"........" +
		"........" +
		"66666666" +
		"77777777" +
		"55666655" +
		"45555554" +
		"44444444" +
		"DDDDDDDD"

	artDeckTop1 = "" +
		"........" +
		"..5..5.." +
		"66666666" +
		"77997799" +
		"59955995" +
		"45555554" +
		"44444444" +
		"DDDDDDDD"

	artDeckMid0 = "" +
		"56666664" +
		"56555554" +
		"56575554" +
		"56555554" +
		"56555554" +
		"56555754" +
		"54444444" +
		"DDDDDDDD"

	artDeckMid1 = "" +
		"56666664" +
		"55555554" +
		"54DDDD44" +
		"54D55D44" +
		"54D55D44" +
		"54DDDD44" +
		"54444444" +
		"DDDDDDDD"

	artDeckVent = "" +
		"56666664" +
		"54DDDD44" +
		"54BCCB44" +
		"54BCCB44" +
		"54BCCB44" +
		"54DDDD44" +
		"54444444" +
		"DDDDDDDD"

	artDeckPipe = "" +
		"44444444" +
		"55555555" +
		"66776666" +
		"55665555" +
		"44444444" +
		"DDDDDDDD" +
		"45444544" +
		"44444444"

	artDeckBay = "" +
		"44444444" +
		"4DDDDDD4" +
		"4D4554D4" +
		"4D5995D4" +
		"4D4554D4" +
		"4DDDDDD4" +
		"44444444" +
		"DDDDDDDD"

	artDeckBot0 = "" +
		"45555554" +
		"45444454" +
		"454DD454" +
		"454DD454" +
		"45444454" +
		"45555554" +
		"44444444" +
		"DDDDDDDD"

	artDeckBot1 = "" +
		"44DDDD44" +
		"454DD454" +
		"45544554" +
		"44555544" +
		"44555544" +
		"45544554" +
		"454DD454" +
		"44DDDD44"

	// HUD tiles (Palette 0 / 1 / 2).
	artBarFill = "" +
		"........" +
		".BBBBBB." +
		".BAAAAB." +
		".B9999B." +
		".B9999B." +
		".BBBBBB." +
		"........" +
		"........"

	artBarEmpty = "" +
		"........" +
		".444444." +
		".4DDDD4." +
		".4DDDD4." +
		".4DDDD4." +
		".444444." +
		"........" +
		"........"

	artLifeIcon = "" +
		"........" +
		".23....." +
		".1355..." +
		"E158966." +
		"E158966." +
		".1355..." +
		".23....." +
		"........"

	artHudBorder = "" +
		"........" +
		"........" +
		"........" +
		"........" +
		"........" +
		"44444444" +
		"66666666" +
		"DDDDDDDD"
)

// --- Player Starfighter "STARBLADE MK-IV" (32x16 = 4x2 tiles, Palette 1) ---

const (
	artShipLevel = "" +
		"....111........................." +
		"...123311......................." +
		"..123355211....................." +
		"..12355655211..................." +
		".1E455666554111................." +
		"1EF4566789865551111............." +
		"1E1156789987655555511111........" +
		"1F1D566788766666655556661111...." +
		"1F1D55666666655555555566666611.." +
		"1E114555555554444555555555111..." +
		".1EF4455554441111111111111......" +
		"..12344554211..................." +
		"..123344211....................." +
		"...1233211......................" +
		"....1221........................" +
		".....11........................."

	artShipUp = "" +
		"......1111......................" +
		".....1233211...................." +
		"....1235553211.................." +
		"...1235665542111................" +
		"..1E456678986551111............." +
		".1EF45678998765555511111........" +
		"1E1D56678887666655556666111....." +
		"1F1D5566666655555555566666611..." +
		"1E1145555554444455555555111....." +
		".1EF44444441111111111111........" +
		"..112233221....................." +
		"....112211......................" +
		"......11........................" +
		"................................" +
		"................................" +
		"................................"

	artShipDown = "" +
		"................................" +
		"................................" +
		"......11........................" +
		"....112211......................" +
		"..112233221....................." +
		".1EF44555541111111111111........" +
		"1E1155666655555555555555111....." +
		"1F1D5666666666665555666666611..." +
		"1E1D56678887666555556666111....." +
		".1EF45678998765555511111........" +
		"..1E455678986551111............." +
		"...1235565542111................" +
		"....1235543211.................." +
		".....1233211...................." +
		"......1111......................" +
		"................................"

	// Separate flickering engine thruster flame (16x8 = 2x1 tiles, Palette 1).
	artThrust0 = "" +
		"..........77...." +
		"......778899BB.." +
		"...77889966CCBB." +
		".7889966666CCBB." +
		".7889966666CCBB." +
		"...77889966CCBB." +
		"......778899BB.." +
		"..........77...."

	artThrust1 = "" +
		"............7..." +
		".........7889B.." +
		".....788996CCB.." +
		"...7899666CCCB.." +
		"...7899666CCCB.." +
		".....788996CCB.." +
		".........7889B.." +
		"............7..."

	// Separate glowing nose charge orb (16x16 = 2x2 tiles, Palette 1).
	artOrb0 = "" +
		"................" +
		".......7........" +
		"......787......." +
		"....7.898.7....." +
		"...788969887...." +
		"....8966698....." +
		"..78966C66987..." +
		".78966CCC66987.." +
		"..78966C66987..." +
		"....8966698....." +
		"...788969887...." +
		"....7.898.7....." +
		"......787......." +
		".......7........" +
		"................" +
		"................"

	artOrb1 = "" +
		".......8........" +
		".......9....7..." +
		"..7...898..8...." +
		"...8.896987....." +
		"....896C698....." +
		"..7896CCC6987..." +
		".8996CC6CC6998.." +
		"8966CC666CC6698." +
		".8996CC6CC6998.." +
		"..7896CCC6987..." +
		"....896C698....." +
		"...8.896987....." +
		"..7...898..8...." +
		".......9....7..." +
		".......8........" +
		"................"
)

// --- Projectiles & Explosions ---

const (
	// 16x8 laser bolt (2x1 tiles, Palette 1).
	artLaser = "" +
		"................" +
		"..........7887.." +
		"....77889966687." +
		".AA889966666698." +
		".AA889966666698." +
		"....77889966687." +
		"..........7887.." +
		"................"

	// 24x16 plasma charge beam (3x2 tiles, 2 frames, Palette 1).
	artBeam0 = "" +
		"............77887......." +
		".........778899987......" +
		"......7788996669987....." +
		"....78899666CC669987...." +
		"..7889666CCCC66669987..." +
		".789666CC6666666669987.." +
		"78966CC6666666666669987." +
		"8966CC66666666666666998." +
		"8966CC66666666666666998." +
		"78966CC6666666666669987." +
		".789666CC6666666669987.." +
		"..7889666CCCC66669987..." +
		"....78899666CC669987...." +
		"......7788996669987....." +
		".........778899987......" +
		"............77887......."

	artBeam1 = "" +
		"..........778887........" +
		".......7788996987......." +
		".....7889966CC6987......" +
		"...7889666CC6669987....." +
		".7889666CC6666669987...." +
		"789666CC6666666669987..." +
		"8966CC6666666666669987.." +
		"966CC66666666666666998.." +
		"966CC66666666666666998.." +
		"8966CC6666666666669987.." +
		"789666CC6666666669987..." +
		".7889666CC6666669987...." +
		"...7889666CC6669987....." +
		".....7889966CC6987......" +
		".......7788996987......." +
		"..........778887........"

	// 3-frame expanding 16x16 explosions (2x2 tiles each, Palette 2).
	artBoom0 = "" +
		"................" +
		"................" +
		".......9........" +
		"......9A9......." +
		"....8.ABA.8....." +
		"...89ABBBA98...." +
		"..9AABBBBBAA9..." +
		"..AABBBBBBBAA..." +
		"..AABBBBBBBAA..." +
		"..9AABBBBBAA9..." +
		"...89ABBBA98...." +
		"....8.ABA.8....." +
		"......9A9......." +
		".......9........" +
		"................" +
		"................"

	artBoom1 = "" +
		".....23832......" +
		"...238999832...." +
		"..2389AAA9832..." +
		".2389AABAA9832.." +
		".389AABBBAA983.." +
		"289AABBBBBAA982." +
		"39AABBBBBBBAA93." +
		"89ABBBBBBBBBA98." +
		"89ABBBBBBBBBA98." +
		"39AABBBBBBBAA93." +
		"289AABBBBBAA982." +
		".389AABBBAA983.." +
		".2389AABAA9832.." +
		"..2389AAA9832..." +
		"...238999832...." +
		".....23832......"

	artBoom2 = "" +
		"...123...321...." +
		"..2389...9832..." +
		".1389.....9831.." +
		".289..383..982.." +
		"138..28982..831." +
		"289.28...82.982." +
		"38..3.....3..83." +
		"....8.....8....." +
		"....8.....8....." +
		"38..3.....3..83." +
		"289.28...82.982." +
		"138..28982..831." +
		".289..383..982.." +
		".1389.....9831.." +
		"..2389...9832..." +
		"...123...321...."
)

// --- Enemy Sprites (Palette 2) ---

const (
	// Sine Drone armored gyro-ring hull (16x16 = 2x2 tiles, hollow center for spinning core).
	artDroneHull = "" +
		"......1551......" +
		"....12377321...." +
		"...1234664321..." +
		"..12345..54321.." +
		".12345....54321." +
		".5345......5435." +
		"1765........5671" +
		"576..........675" +
		"576..........675" +
		"1765........5671" +
		".5345......5435." +
		".12345....54321." +
		"..12345..54321.." +
		"...1234664321..." +
		"....12377321...." +
		"......1551......"

	// Sine Drone 8x8 spinning core (2 frames, emitted as a separate sprite).
	artDroneCore0 = "" +
		"...CD..." +
		"...DD..." +
		"..DABD.." +
		"CDABBACD" +
		"CDABBACD" +
		"..DABD.." +
		"...DD..." +
		"...CD..."

	artDroneCore1 = "" +
		".C....C." +
		".CD..DC." +
		"..DABD.." +
		"..ABBA.." +
		"..ABBA.." +
		"..DABD.." +
		".CD..DC." +
		".C....C."

	// Dive Striker (24x16 = 3x2 tiles, facing LEFT).
	artDiverHull = "" +
		"..........1122211......." +
		".......1123443321......." +
		".....12344332211........" +
		"...123432256651........." +
		"..123225677655211......." +
		".122567765533322551....." +
		"1435CD76553443325671...." +
		"143DD655534443225675...." +
		"143DD655534443225675...." +
		"1435CD76553443325671...." +
		".122567765533322551....." +
		"..123225677655211......." +
		"...123432256651........." +
		".....12344332211........" +
		".......1123443321......." +
		"..........1122211......."

	// Dive Striker separate 8x8 animated exhaust (2 frames).
	artDiverEx0 = "" +
		"........" +
		"88......" +
		"9A88...." +
		"BBA988.." +
		"BBA988.." +
		"9A88...." +
		"88......" +
		"........"

	artDiverEx1 = "" +
		"........" +
		"........" +
		"98......" +
		"BA98...." +
		"BA98...." +
		"98......" +
		"........" +
		"........"

	// Armored Deck Turret base (16x16 = 2x2 tiles).
	artTurretBase = "" +
		"................" +
		"....15677651...." +
		"...1567776551..." +
		"..156334433651.." +
		"..563432234365.." +
		".15666555566651." +
		".567765CD567765." +
		".566655DD556665." +
		"1555555555555551" +
		"5676533223356765" +
		"5666534334356665" +
		"5555555555555555" +
		"5677655665567765" +
		"5666655665566665" +
		"1555555555555551" +
		"1111111111111111"

	// Armored Deck Turret separate 16x8 dual cannon barrel.
	artTurretGun = "" +
		"................" +
		".15677766655...." +
		"1A5665555565...." +
		".15555555555...." +
		".15677766655...." +
		"1A5665555565...." +
		".15555555555...." +
		"................"
)

// --- 48x32 Multi-Sprite Mini-Boss "IRON VALKYRIE" (Palette 2 / Flash Palette 3) ---

const (
	// Front Armored Hull & Core Bay (32x32 = 4x4 tiles, facing LEFT).
	artBossFront = "" +
		"..............11556677665511...." +
		"..........1155667777777766551..." +
		".......11567766334444443366751.." +
		".....15677663344433333344336651." +
		"...15676633443322556655223343651" +
		"..156633443225567777777665223651" +
		".1563343225677665555555667752651" +
		".5634325677655551111111155675651" +
		"1563256765551111........11567651" +
		"567567655111..............156765" +
		"567676551..................15676" +
		"15666551....................1566" +
		".156551......................156" +
		"..15CD5......................156" +
		"..15DD5......................156" +
		"...1551......................156" +
		"...1551......................156" +
		"..15DD5......................156" +
		"..15CD5......................156" +
		".156551......................156" +
		"15666551....................1566" +
		"567676551..................15676" +
		"567567655111..............156765" +
		"1563256765551111........11567651" +
		".5634325677655551111111155675651" +
		".1563343225677665555555667752651" +
		"..156633443225567777777665223651" +
		"...15676633443322556655223343651" +
		".....15677663344433333344336651." +
		".......11567766334444443366751.." +
		"..........1155667777777766551..." +
		"..............11556677665511...."

	// Rear Command Bridge & Thruster Section (16x32 = 2x4 tiles).
	artBossRear = "" +
		"111............." +
		"55651..........." +
		"6677651........." +
		"336677651......." +
		"4336676551......" +
		"32256655551....." +
		"555566553351...." +
		"6655665344351..." +
		"76556653443588.." +
		"665555533359A88." +
		"66556655555BBA98" +
		"55556765555BBA98" +
		"555567765559A88." +
		"55556666555588.." +
		"5555555555551..." +
		"6666666666551..." +
		"6666666666551..." +
		"5555555555551..." +
		"55556666555588.." +
		"555567765559A88." +
		"55556765555BBA98" +
		"66556655555BBA98" +
		"665555533359A88." +
		"76556653443588.." +
		"6655665344351..." +
		"555566553351...." +
		"32256655551....." +
		"4336676551......" +
		"336677651......." +
		"6677651........." +
		"55651..........." +
		"111............."

	// Mini-Boss Twin Weapon Pod (16x8 = 2x1 tiles, mirrored vertically for bottom pod).
	artBossPod = "" +
		"....1155667751.." +
		"..1567776633651." +
		".156334433226651" +
		"1A56655555667751" +
		"1A56655555666651" +
		".155555555555551" +
		"..115566665511.." +
		"................"

	// Mini-Boss Pulsing Reactor Core (16x16 = 2x2 tiles, 2 frames).
	artBossCore0 = "" +
		"....1EEEE1......" +
		"..1EEFFFFEE1...." +
		".1EFFFAAFFFE1..." +
		".EFFAA99AAFFE..." +
		"1EFFA9BB9AFFE1.." +
		"EFFA9BBBB9AFFE.." +
		"EFF9BBBBBB9FFE.." +
		"EFF9BBBBBB9FFE.." +
		"EFFA9BBBB9AFFE.." +
		"1EFFA9BB9AFFE1.." +
		".EFFAA99AAFFE..." +
		".1EFFFAAFFFE1..." +
		"..1EEFFFFEE1...." +
		"....1EEEE1......" +
		"................" +
		"................"

	artBossCore1 = "" +
		"....1EFFE1......" +
		"..1EFFAAFFE1...." +
		".1EFFABBAFFE1..." +
		".EFFABBBBBAFE..." +
		"1EFABBBBBBBFE1.." +
		"EFABBBBBBBBBFE.." +
		"EFABBBBBBBBBFE.." +
		"EFABBBBBBBBBFE.." +
		"EFABBBBBBBBBFE.." +
		"1EFABBBBBBBFE1.." +
		".EFFABBBBBAFE..." +
		".1EFFABBAFFE1..." +
		"..1EFFAAFFE1...." +
		"....1EFFE1......" +
		"................" +
		"................"
)

func loadAllArt(scr *chibiten.Screen) {
	loadPalettes(scr)

	// Background & parallax tiles.
	loadGridArt(scr, tileStarA, 1, 1, artStarA)
	loadGridArt(scr, tileStarB, 1, 1, artStarB)
	loadGridArt(scr, tileStarC, 1, 1, artStarC)
	loadGridArt(scr, tileNebula0, 1, 1, artNebula0)
	loadGridArt(scr, tileNebula0+1, 1, 1, artNebula1)
	loadGridArt(scr, tileNebula0+2, 1, 1, artNebula2)
	loadGridArt(scr, tileNebula0+3, 1, 1, artNebula3)
	loadGridArt(scr, tileTruss0, 1, 1, artTruss0)
	loadGridArt(scr, tileTruss0+1, 1, 1, artTruss1)
	loadGridArt(scr, tileTruss0+2, 1, 1, artTruss2)
	loadGridArt(scr, tileTruss0+3, 1, 1, artTruss3)
	loadGridArt(scr, tileDeckTop0, 1, 1, artDeckTop0)
	loadGridArt(scr, tileDeckTop1, 1, 1, artDeckTop1)
	loadGridArt(scr, tileDeckMid0, 1, 1, artDeckMid0)
	loadGridArt(scr, tileDeckMid1, 1, 1, artDeckMid1)
	loadGridArt(scr, tileDeckVent, 1, 1, artDeckVent)
	loadGridArt(scr, tileDeckPipe, 1, 1, artDeckPipe)
	loadGridArt(scr, tileDeckBay, 1, 1, artDeckBay)
	loadGridArt(scr, tileDeckBot0, 1, 1, artDeckBot0)
	loadGridArt(scr, tileDeckBot1, 1, 1, artDeckBot1)
	loadGridArt(scr, tilePlanet, 4, 4, artPlanet)

	// HUD & font tiles.
	for d := uint16(0); d < 10; d++ {
		scr.LoadTile(tileFont+d, makeDigitTile(digitGlyphs[d]))
	}
	loadGridArt(scr, tileBarFill, 1, 1, artBarFill)
	loadGridArt(scr, tileBarEmpty, 1, 1, artBarEmpty)
	loadGridArt(scr, tileLifeIcon, 1, 1, artLifeIcon)
	loadGridArt(scr, tileHudBorder, 1, 1, artHudBorder)

	// Player Starfighter sprites (column-major).
	loadSpriteArt(scr, tileShipLevel, 4, 2, artShipLevel)
	loadSpriteArt(scr, tileShipUp, 4, 2, artShipUp)
	loadSpriteArt(scr, tileShipDown, 4, 2, artShipDown)
	loadSpriteArt(scr, tileThrust0, 2, 1, artThrust0)
	loadSpriteArt(scr, tileThrust1, 2, 1, artThrust1)
	loadSpriteArt(scr, tileOrb0, 2, 2, artOrb0)
	loadSpriteArt(scr, tileOrb1, 2, 2, artOrb1)

	// Projectiles & FX sprites.
	loadSpriteArt(scr, tileLaser, 2, 1, artLaser)
	loadSpriteArt(scr, tileBeam0, 3, 2, artBeam0)
	loadSpriteArt(scr, tileBeam1, 3, 2, artBeam1)
	loadSpriteArt(scr, tileBoom0, 2, 2, artBoom0)
	loadSpriteArt(scr, tileBoom1, 2, 2, artBoom1)
	loadSpriteArt(scr, tileBoom2, 2, 2, artBoom2)

	// Enemy & Mini-Boss sprites.
	loadSpriteArt(scr, tileDroneHull, 2, 2, artDroneHull)
	loadSpriteArt(scr, tileDroneCore0, 1, 1, artDroneCore0)
	loadSpriteArt(scr, tileDroneCore1, 1, 1, artDroneCore1)
	loadSpriteArt(scr, tileDiverHull, 3, 2, artDiverHull)
	loadSpriteArt(scr, tileDiverEx0, 1, 1, artDiverEx0)
	loadSpriteArt(scr, tileDiverEx1, 1, 1, artDiverEx1)
	loadSpriteArt(scr, tileTurretBase, 2, 2, artTurretBase)
	loadSpriteArt(scr, tileTurretGun, 2, 1, artTurretGun)
	loadSpriteArt(scr, tileBossFront, 4, 4, artBossFront)
	loadSpriteArt(scr, tileBossRear, 2, 4, artBossRear)
	loadSpriteArt(scr, tileBossPod, 2, 1, artBossPod)
	loadSpriteArt(scr, tileBossCore0, 2, 2, artBossCore0)
	loadSpriteArt(scr, tileBossCore1, 2, 2, artBossCore1)
}
