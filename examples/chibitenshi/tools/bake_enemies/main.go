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
	"strings"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

type enemyDef struct {
	name   string
	code   string
	w, h   int
	frames []*bakeart.Canvas
}

func parseSprite(name string, w, h int, rows []string) *bakeart.Canvas {
	if len(rows) != h {
		panic(fmt.Sprintf("%s: expected %d rows, got %d", name, h, len(rows)))
	}
	c := bakeart.NewCanvas(w, h)
	for y, row := range rows {
		if len(row) != w {
			panic(fmt.Sprintf("%s row %d: expected width %d, got %d (%q)", name, y, w, len(row), row))
		}
		for x := 0; x < w; x++ {
			ch := row[x]
			var idx uint8
			switch {
			case ch == '.' || ch == '0':
				idx = 0
			case ch >= '1' && ch <= '9':
				idx = ch - '0'
			case ch >= 'A' && ch <= 'F':
				idx = ch - 'A' + 10
			case ch >= 'a' && ch <= 'f':
				idx = ch - 'a' + 10
			default:
				panic(fmt.Sprintf("%s (%d,%d): invalid pixel char %q", name, x, y, ch))
			}
			c.Set(x, y, idx)
		}
	}
	return c
}

// ---------------------------------------------------------------------------
// 1. Grumblepuff (24x24, 4 frames)
// Facing RIGHT. Scalloped royal-cobalt (F) storm-cloud puffball with cyan (E)
// and periwinkle (5) sunlit rim highlights, hue-shifted cobalt/slate (F/3)
// sel-out on cloud top & sides, warm amber/bronze (7/8) sel-out on the golden
// lightning tuft (4/6/7), rosy cheeks (B/9/A), and deep ink (1) reserved ONLY
// for storm underside shadow, furrowed brow, and crisp eye pupils.
// Baseline: MaxY=20 across all 4 frames.
// ---------------------------------------------------------------------------

func buildGrumblepuff() []*bakeart.Canvas {
	f0 := parseSprite("GRUMBLE_F0", 24, 24, []string{
		"........................",
		"...........777..........",
		"..........74668.........",
		".........76678..........",
		".........876668.........",
		".......FFFF768FFF.......",
		".....FFEEE5768EE5FF.....",
		"....FE5FFFFF8FFFFF53....",
		"...F5FFFFFFFFFFFFFF53...",
		"..3EFFFFFFFFFFFFFFFFF3..",
		".3EFFFFFF111FF111FFFFF3.",
		".3FFFFFF141131141FFFF53.",
		".35FFFFF141FFF141FFFFF3.",
		".3FFFFFF1441FF144FFFFF3.",
		".33FFFF9B33FFFF33B9FF32.",
		"..33FFF99FFF11FFF99F332.",
		"..233FFFFFFFFFFFFFF332..",
		"..223333FF3333FF333322..",
		"...222333322223333222...",
		"....2222221111222222....",
		".....1111......1111.....",
		"........................",
		"........................",
		"........................",
	})

	f1 := parseSprite("GRUMBLE_F1", 24, 24, []string{
		"........................",
		"........................",
		"..........777...........",
		".........74668..........",
		"..........76678.........",
		".........86678FFF.......",
		".....FFFFE7768EE5FF.....",
		"...FFEEE5FF78FFF5EE33...",
		"..FE5FFFFFFFFFFFFFF53...",
		".3EFFFFFFFFFFFFFFFFFF3..",
		".35FFFFFF111FF111FFFF53.",
		".3FFFFFF141131141FFFFF3.",
		".3FFFFFF141FFF141FFFFF3.",
		".33FFFFF1441FF144FFFF32.",
		".33FFFF9B33FFFF33B9FF32.",
		"..233FF99FFF11FFF99F332.",
		"..22333FFFFFFFFFFFF3322.",
		"..222333333FF333333222..",
		"...222233322223332222...",
		"....2222221111222222....",
		".....1111......1111.....",
		"........................",
		"........................",
		"........................",
	})

	f2 := parseSprite("GRUMBLE_F2", 24, 24, []string{
		"........................",
		"..........7777..........",
		".........746468.........",
		"........746648..........",
		"........8646648.........",
		"......FFFF7468FFFF......",
		"....FFE45FF768FF54EFF...",
		"...FE5FFFFFF8FFFFF5E3...",
		"..FEFFFFFFFFFFFFFFFFE3..",
		".35FFFFFF11FFFF11FFFF53.",
		".3FFFFFFF11133111FFFFF3.",
		".35FFFFF1413FF3141FFFF53",
		".3FFFFFF1416FF6141FFFFF3",
		".33FFFF9B33FFFF33B9FFF32",
		".33FFF9BB9FF11FF9BB9FF32",
		"..233F9AA9FFFFFF9AA9F332",
		"..2233399FFFFFFFF9933322",
		"..22233333FF33FF3333222.",
		"...222233322223332222...",
		"....2222221111222222....",
		".....1111......1111.....",
		"........................",
		"........................",
		"........................",
	})

	f3 := parseSprite("GRUMBLE_F3", 24, 24, []string{
		"........................",
		"...........77...........",
		".........774677.........",
		"........76466478........",
		"........87646678........",
		"........86788768........",
		".....FFFFF7887FFFFF.....",
		"...FFEEE5FFFFFFFF5EE3...",
		"..FE5FFFFFFFFFFFFFFFF53.",
		".3EFFFFFF333FF333FFFFF3.",
		".35FFFFF3461FF1643FFFF53",
		".3FFFFFF3614FF4163FFFFF3",
		".3FFFFFF3461FF1643FFFFF3",
		".33FFFFFF333FF333FFFF32.",
		".33FFFF9BFFFFFFFFB9FF32.",
		"..233FFFFF33333FFFF332..",
		"..22333FF3BB9BB3FF33322.",
		"..2223333F31113F333322..",
		"...222233322223332222...",
		"....2222221111222222....",
		".....1111......1111.....",
		"........................",
		"........................",
		"........................",
	})

	return []*bakeart.Canvas{f0, f1, f2, f3}
}

// ---------------------------------------------------------------------------
// 2. Zippy Bee (24x24, 3 frames)
// Facing RIGHT. Plump golden bumblebee with snow-white translucent wings (4/E)
// outlined in soft periwinkle (5), bright lemon-gold/amber body & stinger
// (6/7/4) outlined in warm amber/bronze (7/8), glossy void-indigo stripes
// (3/2), sleek golden-tipped antennae, and ink (1) ONLY on deep belly underside
// and crisp expressive eyes.
// Baseline: MaxY=20 across all 3 frames.
// ---------------------------------------------------------------------------

func buildZippyBee() []*bakeart.Canvas {
	f0 := parseSprite("BEE_F0", 24, 24, []string{
		"........................",
		".....555..555...........",
		"....5444554445..........",
		"...5444E5444E55.........",
		"...544E5544E55....67..67",
		"....545554555.....8...8.",
		".....5555555.....8...8..",
		"......55555......8...8..",
		".....777777777777877787.",
		"....7666326632666666668.",
		"...76663226632666666668.",
		"...76663226632661116118.",
		"..877663226632614411418.",
		".8467763226632614111418.",
		"86677763226632614411448.",
		".8887773226632663366338.",
		"...87773227732666666668.",
		"....877722772276631168..",
		".....8772277227766668...",
		"......88772277227788....",
		"........1111111111......",
		"........................",
		"........................",
		"........................",
	})

	f1 := parseSprite("BEE_F1", 24, 24, []string{
		"........................",
		"........................",
		"........................",
		"........................",
		"..................67..67",
		"..................8...8.",
		".................8...8..",
		".......777777777.8...8..",
		".....776632663267877787.",
		"....7666326632666666668.",
		"...76663226632666666668.",
		"...55555526632661116118.",
		".554444E526632614411418.",
		"54444E55526632614111418.",
		"544E5555726632614411448.",
		".5555773226632663366338.",
		"84677773227732666666668.",
		".888777222772276631168..",
		".....8772277227766668...",
		"......88772277227788....",
		"........1111111111......",
		"........................",
		"........................",
		"........................",
	})

	f2 := parseSprite("BEE_F2", 24, 24, []string{
		"........................",
		"........................",
		"........................",
		"...55555................",
		"..544444E55.............",
		".5444E5555555....67.67..",
		"..554E55555555...8..8...",
		"....5555555555...8..8...",
		"......7777777777787787..",
		"....776663266326666668..",
		"..776666322663266666668.",
		".8467666322663266111618.",
		"86677766322663261131118.",
		".88877663226632614111418",
		"...877663226632614411418",
		"....8776322773266336638.",
		".....877322773266666668.",
		"......8772277227663118..",
		".......87722772776668...",
		"........887722777888....",
		"..........1111111.......",
		"........................",
		"........................",
		"........................",
	})

	return []*bakeart.Canvas{f0, f1, f2}
}

// ---------------------------------------------------------------------------
// 3. Snooze-Turret (24x24, 3 frames)
// Facing RIGHT. Fluffy plush marshmallow pillow (4) outlined in soft periwinkle
// (5) on top & sides and slate (3) on lower curve, sleepy cobalt/cyan nightcap
// (F/E) outlined in royal cobalt (F) & slate (3), golden pom-pom & corner
// tassels (6/7/4) outlined in warm amber/bronze (7/8), translucent cyan sleep
// bubble (4/E/5) outlined in royal cobalt (F) on F2, and ink (1) ONLY for cute
// eyes/lashes & deep bottom contact shadow.
// Baseline: MaxY=20 across all 3 frames.
// ---------------------------------------------------------------------------

func buildSnoozeTurret() []*bakeart.Canvas {
	f0 := parseSprite("TURRET_F0", 24, 24, []string{
		"........................",
		"........................",
		"........FFFFFFF.........",
		"......FFEEFFFFF33.......",
		".....FEEEFFFFFFFF3......",
		"....FEFFFFFFFFFFFF3.....",
		"...FEFFF33FFFFFFFFF3....",
		"..3EFF33333333333333....",
		".77FF354444444444455....",
		"746683444444444444455...",
		"7667854444444444444455..",
		".888544444444444444445..",
		"...5444441144441144455..",
		"...5444414414414414453..",
		"...5444444444444444453..",
		"...54444BB441144BB4453..",
		"...354449B444444B94553..",
		"...3554444444444445553..",
		"..86855555555555555868..",
		"..87633555555555533678..",
		"...888.1111111111.888...",
		"........................",
		"........................",
		"........................",
	})

	f1 := parseSprite("TURRET_F1", 24, 24, []string{
		"........................",
		".777.......FFFFFF.......",
		"74668....FFEEFFFF33.....",
		"76678...FEEEFFFFFFF3....",
		".888FFFFEFFFFFFFFFFF3...",
		"...3FEEEFFFFFFFFFFFE3...",
		"....3FFFF33FFFFFFFFF3...",
		"....33333333333333333...",
		"...544444444444444455...",
		"..54444444444444444555..",
		"..54444441144441144455..",
		"..54444414114414114455..",
		"..54444414114414114453..",
		"..54444441144441144453..",
		"..354449BB444444BB9453..",
		"..354449AB941149BA9453..",
		"..355449AA944449AA9553..",
		"..35554499444444995553..",
		".868555555555555555868..",
		".876335555555555533678..",
		"..888.11111111111.888...",
		"........................",
		"........................",
		"........................",
	})

	f2 := parseSprite("TURRET_F2", 24, 24, []string{
		"........................",
		"........................",
		"......FFFFFFF...........",
		"....FFEEFFFFF33.........",
		"...FEEEFFFFFFFF3........",
		"..FEFFFFFFFFFFFF3.......",
		".3EFFF33FFFFFFFF3.......",
		"777F3333333333333.......",
		"74668344444444455.......",
		"766785444444444555......",
		".88854444444444455......",
		"..544441144441145FFF....",
		"..54444411441144FE4EF...",
		"..54444114444114F44EEF..",
		"..54444BB444444FE4EEEEF.",
		"..354449B44444FAEEEEEEF.",
		"..3554444444444FEE55EEF.",
		"..35555555555555FF5EEF..",
		".86855555555555868FFF...",
		".87633555555533678......",
		"..888.1111111.888.......",
		"........................",
		"........................",
		"........................",
	})

	return []*bakeart.Canvas{f0, f1, f2}
}

// ---------------------------------------------------------------------------
// 4. Shell-Snorer (32x24, 4 frames)
// Facing RIGHT. Wide sleepy tortoise-snail with golden-amber spiral shell
// (4/6/7/8) outlined in deep bronze (8), lush emerald leafy sprout (C/D)
// outlined in deep sea-teal (D), white snail head/neck (4/5) outlined in soft
// periwinkle (5) on top/front and slate (3) on lower chin, stubby amber feet
// outlined in bronze (8), and ink (1) ONLY on bottom ground line & eyes!
// Baseline: MaxY=23 across ALL 4 frames.
// ---------------------------------------------------------------------------

func buildShellSnorer() []*bakeart.Canvas {
	f0 := parseSprite("SHELL_F0", 32, 24, []string{
		"................................",
		"..........DDD..DDD..............",
		".........DCCCDDCCCD.............",
		".......DDCCCDDDCCCDD............",
		"......DCCCDDDDDDDCCCD...........",
		"......888DDDDDDDD8888...........",
		"....884666888888667788..........",
		"...86667777777777777878.........",
		"..8667777888888777778878........",
		"..8677788666667887778888........",
		".86777866777788678778888.55555..",
		".877786778887787787788885444455.",
		".8777867876787877877888844445555",
		".8777867878787877877888443333355",
		".8778867888878877888884441555153",
		".8777877788887778887784441461453",
		"..877777777777777777844455334573",
		"..8877777777777777784445BB55573.",
		"...888888888888888855555555333..",
		"....355555555555555555577778....",
		".....8775533333333333355778.....",
		".....87758............85778.....",
		".....87778............87778.....",
		".....11111............11111.....",
	})

	f1 := parseSprite("SHELL_F1", 32, 24, []string{
		"................................",
		"................................",
		"..........DDD..DDD..............",
		".........DCCCDDCCCD.............",
		".......DDCCCDDDCCCDD............",
		"......DCCCDDDDDDDCCCD...........",
		"......888DDDDDDDD8888...........",
		"....884666888888667788..........",
		"...86667777777777777878.........",
		"..8667777888888777778878........",
		"..8677788666667887778888........",
		".86777866777788678778888.55555..",
		".877786778887787787788885444455.",
		".8777867876787877877888844445555",
		".8777867878787877877888443333355",
		".8778867888878877888884441555153",
		".8777877788887778887784441461453",
		"..877777777777777777844455334573",
		"..8877777777777777784445BB55573.",
		"...888888888888888855555557333..",
		".....3555555555555555577788.....",
		"......8887753333333357788.......",
		"........87778......87778........",
		"........11111......11111........",
	})

	f2 := parseSprite("SHELL_F2", 32, 24, []string{
		"................................",
		"................................",
		"............DDD..DDD............",
		"...........DCCCDDCCCD...........",
		".........DDCCCDDDCCCDD..........",
		"........DCCCDDDDDDDCCCD.........",
		"........888DDDDDDDD8888.........",
		".....88846688888886677888.......",
		"....8466677777777777778878......",
		"...866777778888888877778878.....",
		"..86677788866666678887778878....",
		"..86777866677777886678778888....",
		".8677786777888877877787788888...",
		".8777867788766787877787788888...",
		".8777867787887878777787788888...",
		".8777867787888878777887788888...",
		".8778867778888877778887788888...",
		".8777877777777777888877888778...",
		".8877777777777788888888777778...",
		"..86666677777777777777777788....",
		"..87777777777777777777777788....",
		"..87777777777777777777777888....",
		"...888888888888888888888888.....",
		"....1111111111111111111111......",
	})

	f3 := parseSprite("SHELL_F3", 32, 24, []string{
		"................................",
		".........DDD..DDD...............",
		"........DCCCDDCCCD..............",
		"......DDCCCDDDCCCDD.............",
		".....DCCCDDDDDDDCCCD............",
		".....888DDDDDDDD8888............",
		"...884666888888667788...........",
		"..86667777777777777878..........",
		".8667777888888777778878..55555..",
		".8677788666667887778888.5444455.",
		".8677786677778867877888544444555",
		".8777867788877877877888411441155",
		".8777867876787877877888344114435",
		".8777867878787877877888341114153",
		".8778867888878877888884433443353",
		".877787778888777888778449B55B953",
		"..877777777777777777844555115573",
		"..887777777777777778445551A1573.",
		"...888888888888888855555553333..",
		"...355555555555555555577778.....",
		"..87753333333333333333337778....",
		".87758..................85778...",
		".87778..................87778...",
		".11111..................11111...",
	})

	return []*bakeart.Canvas{f0, f1, f2, f3}
}

// ---------------------------------------------------------------------------
// 5. Prism-Bat (24x24, 4 frames)
// Facing RIGHT. Cute faceted crystal bat with royal cobalt body (F/3), pointy
// ears with blush-pink centers (B), glowing rose-pink prism heart gem on chest
// (4/B/9/A), faceted sky-cyan crystal wings (4/E/5) outlined cleanly in royal
// cobalt (F) & slate (3), and ink (1) ONLY on deep shadowed lower tips & crisp
// gleaming eyes.
// Baseline: MaxY=20 across all 4 frames.
// ---------------------------------------------------------------------------

func buildPrismBat() []*bakeart.Canvas {
	f0 := parseSprite("BAT_F0", 24, 24, []string{
		"........................",
		".........33..33.........",
		"........3FB33BF3........",
		"........FF4EE4FF........",
		".......F4EEFFEEE3.......",
		"......F4E5FFFF5EE3......",
		".....F4EE5FFFF5EEE3.....",
		"....F4E5EE3FF33EE5E3....",
		"....FE55E144334415E3....",
		"....FE55E161336115E3....",
		"....F4EEE33FF333EEE3....",
		"....F4E5EEF33FEE5EE3....",
		".....3E55EA949AE553.....",
		".....34EEA9BB99AEE3.....",
		"......3E5EA999AE53......",
		"......34E5EA9AE5E3......",
		".......3E4EEAEE43.......",
		".......33E5EEE533.......",
		"........3F3EE3F3........",
		"........2F2222F2........",
		".........11..11.........",
		"........................",
		"........................",
		"........................",
	})

	f1 := parseSprite("BAT_F1", 24, 24, []string{
		"........................",
		".FF..................FF.",
		"F4EF................FE4F",
		"F4EEF..............FEE4F",
		"FE4EEF....33..33..FEE4EF",
		"FEE4EEF..3F3..3F3FEE4EEF",
		".FE54EEF.3FB33BF3FE45E3.",
		".FE554EEF3FFFFFFFEE4553.",
		"..3E55EEEEFFFFFFEEE553..",
		"..33555EEFFFFFFFFE5533..",
		"...33333FF33FF33FF333...",
		".......3FF14433441F3....",
		".......3FF16133611F3....",
		".......3FFF33FF33FF3....",
		".......33FFA949AFF32....",
		"........33F9BB99F32.....",
		"........33FF999FF32.....",
		".........33FF9FF32......",
		"..........233F332.......",
		"..........2322232.......",
		"..........11...11.......",
		"........................",
		"........................",
		"........................",
	})

	f2 := parseSprite("BAT_F2", 24, 24, []string{
		"........................",
		"........................",
		"........................",
		"........................",
		"..........33..33........",
		".........3F3..3F3.......",
		".........3FB33BF3.......",
		"........3FFFFFFFF3......",
		".......3FFFFFFFFFF3.....",
		"......FEFF33FF33FFE3....",
		"....FFEEFF14433441EEFF..",
		"...F4EEEFF16133611EEE4F.",
		"..F44EE5FFF33FF33FF5EE4F",
		".FEE4E553FFA949AFF355E43",
		".3EE555333F9BB99F3335553",
		"34E5553..33FF999F32.3553",
		"3E5553....33FF9F32...353",
		"3E553.....233FF332....32",
		".2E3......2322232.......",
		"..2.......232.232.......",
		"..........11...11.......",
		"........................",
		"........................",
		"........................",
	})

	f3 := parseSprite("BAT_F3", 24, 24, []string{
		"........................",
		"........................",
		"..FF................FF..",
		".F44F.....33..33...F44F.",
		".F44EF...3F3..3F3.FE44F.",
		"F44EE4F..3FB33BF3F4EE44F",
		"F4EE4EEFF3FFFFFFFEE4EE4F",
		"FEE44EEEEFFFFFFFFEEE44E3",
		".3E44EEEFF33FF33FFEE443.",
		".33E4EEFF14433441FFE433.",
		"..334EEEF16133611FEE433.",
		"...3333FFF33FF33FFF333..",
		"......33FFA4B44AFF32....",
		"......33FA4BBBB4AF32....",
		".......33F4B99B4F32.....",
		".......33FF4994FF32.....",
		"........33FF44FF32......",
		".........233FF332.......",
		".........2322232........",
		".........232.232........",
		".........11...11........",
		"........................",
		"........................",
		"........................",
	})

	return []*bakeart.Canvas{f0, f1, f2, f3}
}

// ---------------------------------------------------------------------------
// 6. Gear-Hopper (24x32, 4 frames)
// Facing RIGHT. Tall wind-up clockwork mouse-bot made of polished slate steel
// (2/3/5/4) outlined in slate/navy (3/2) on top & lit edges, spinning golden
// cogwheel mouse ears, wind-up key & bouncy brass coil spring (4/6/7) outlined
// cleanly in warm bronze (8), glowing cyan/gold visor eyes (E/6/4), and ink (1)
// ONLY on grounded foot base & recessed visor housing!
// Baseline: grounded F0/F1/F3 MaxY=31, airborne F2 MaxY=23.
// ---------------------------------------------------------------------------

func buildGearHopper() []*bakeart.Canvas {
	f0 := parseSprite("GEAR_F0", 24, 32, []string{
		"........................",
		"........................",
		"........................",
		".....77........77.......",
		"....7648......7648......",
		"...786688....786688.....",
		"..76677668..76677668....",
		"...86787683338678768....",
		"..766776355453677668....",
		"...8866855445586688.....",
		".....885533335588.......",
		"......35333333532.......",
		".....3533311111122......",
		"..77.33331E46EE4612.....",
		".764833331EE6EEE619A....",
		".767833331111111132.....",
		".866823333333333332.....",
		"..88822335545553322.....",
		".....22335555553222.....",
		".....2223333333222......",
		"......22222222222.......",
		".......888888888........",
		".......86677768.........",
		"........8766788.........",
		".......8667778..........",
		"........8766788.........",
		".......8667778..........",
		"........887788..........",
		"......3355333322........",
		".....355433333222.......",
		".....233222222222.......",
		".....111111111111.......",
	})

	f1 := parseSprite("GEAR_F1", 24, 32, []string{
		".....77........77.......",
		"....7648......7648......",
		"...786688....786688.....",
		"..76677668..76677668....",
		"...86787683338678768....",
		"..766776355453677668....",
		"...8866855445586688.....",
		".....885533335588.......",
		"......35333333532.......",
		"..77.3533311111122......",
		".764833331E46EE4612.....",
		".767833331EE6EEE619A....",
		".866833331111111132.....",
		"..88822333333333322.....",
		".....22335545553222.....",
		".....2223333333222......",
		"......22222222222.......",
		".......888888888........",
		"........8667788.........",
		".........866788.........",
		"........866788..........",
		".......866788...........",
		"........866788..........",
		".........866788.........",
		"........866788..........",
		".......866788...........",
		"........866788..........",
		".........87788..........",
		".......33553322.........",
		"......3554333222........",
		"......2332222222........",
		"......1111111111........",
	})

	f2 := parseSprite("GEAR_F2", 24, 32, []string{
		"........................",
		"........................",
		"........................",
		"........................",
		"........................",
		"........................",
		"..........7777..........",
		".........746468.........",
		"......77.867768.77......",
		".....74688677688668.....",
		".....86766788766768.....",
		"......878355553878......",
		"....7787354335537877....",
		"...766635311113336468...",
		"...7677331E46E1337768...",
		"...8677331EE6E1337768...",
		"...864633311113326668...",
		"....8887332222237888....",
		"......878322223878......",
		".....86766788766768.....",
		".....86688677688648.....",
		"......88.867768.88......",
		".........864648.........",
		"..........8118..........",
		"........................",
		"........................",
		"........................",
		"........................",
		"........................",
		"........................",
		"........................",
		"........................",
	})

	f3 := parseSprite("GEAR_F3", 24, 32, []string{
		"........................",
		"........................",
		"........................",
		"....77..................",
		"...7648........77.......",
		"..786688......7648......",
		".76677668....786688.....",
		"..8678768...76677668....",
		".766776833338678768.....",
		"..88668554453677668.....",
		"....88553333586688......",
		".....35333333532........",
		"....3533311111122.......",
		".77.33331461164112......",
		"764833331614141619A.....",
		"767833331461164132......",
		"866823333111111332......",
		".88822333554553322......",
		"....22335555553222......",
		"....2223333333222.......",
		".....22222222222........",
		"......888888888.........",
		".......8667788..........",
		"........866788..........",
		".........866788.........",
		"........866788..........",
		".......866788...........",
		"........87788...........",
		"......3355333222........",
		".....355433333222.......",
		".....233222222222.......",
		".....111111111111.......",
	})

	return []*bakeart.Canvas{f0, f1, f2, f3}
}

func emitArtEnemiesGo(path string, tileData []byte) error {
	var sb strings.Builder
	sb.WriteString(bakeart.ApacheHeader)
	sb.WriteString("\n// Code generated by examples/chibitenshi/tools/bake_enemies; DO NOT EDIT.\n\n")
	sb.WriteString("package main\n\n")
	sb.WriteString("// Enemy VRAM tile base constants (VRAM 1025..1246, 222 static tiles, Universal Pal 2).\n")
	sb.WriteString("const (\n")
	sb.WriteString("\ttileEnemyGrumble uint16 = 1025 // 24x24 (9 tiles) x 4f = 36 tiles (1025..1060)\n")
	sb.WriteString("\ttileEnemyBee     uint16 = 1061 // 24x24 (9 tiles) x 3f = 27 tiles (1061..1087)\n")
	sb.WriteString("\ttileEnemyTurret  uint16 = 1088 // 24x24 (9 tiles) x 3f = 27 tiles (1088..1114)\n")
	sb.WriteString("\ttileEnemyShell   uint16 = 1115 // 32x24 (12 tiles) x 4f = 48 tiles (1115..1162)\n")
	sb.WriteString("\ttileEnemyBat     uint16 = 1163 // 24x24 (9 tiles) x 4f = 36 tiles (1163..1198)\n")
	sb.WriteString("\ttileEnemyGear    uint16 = 1199 // 24x32 (12 tiles) x 4f = 48 tiles (1199..1246)\n")
	sb.WriteString(")\n\n")
	sb.WriteString("// artEnemiesTiles holds all 6 enemies (22 frames = 222 column-major 4bpp tiles = 7,104 bytes).\n")
	sb.WriteString(bakeart.FormatGoStringConst("artEnemiesTiles", tileData))

	return bakeart.WriteFormattedGo(path, []byte(sb.String()))
}

func main() {
	enemies := []enemyDef{
		{name: "GRUMBLEPUFF", code: "GRUMBLE", w: 24, h: 24, frames: buildGrumblepuff()},
		{name: "ZIPPY BEE", code: "BEE", w: 24, h: 24, frames: buildZippyBee()},
		{name: "SNOOZE-TURRET", code: "TURRET", w: 24, h: 24, frames: buildSnoozeTurret()},
		{name: "SHELL-SNORER", code: "SHELL", w: 32, h: 24, frames: buildShellSnorer()},
		{name: "PRISM-BAT", code: "BAT", w: 24, h: 24, frames: buildPrismBat()},
		{name: "GEAR-HOPPER", code: "GEAR", w: 24, h: 32, frames: buildGearHopper()},
	}

	selOpts := bakeart.SelOutOpts{MaxBlackExtPct: 40}

	var allTiles []byte
	qaRows := make([][]bakeart.QACell, 0, len(enemies))
	hygieneFailures := 0

	for _, e := range enemies {
		row := make([]bakeart.QACell, 0, len(e.frames))
		for fi, c := range e.frames {
			if c.W != e.w || c.H != e.h {
				fmt.Fprintf(os.Stderr, "FATAL: %s F%d size %dx%d != expected %dx%d\n", e.name, fi, c.W, c.H, e.w, e.h)
				os.Exit(1)
			}
			v2 := bakeart.AuditSpriteV2(c, selOpts)
			audit := v2.Hygiene
			sel := v2.SelOut
			fmt.Printf("%-14s F%d (%dx%d): H=%d S=%d Y=%d B=%d%% D=%d (X:%d..%d Y:%d..%d px=%d)\n",
				e.name, fi, c.W, c.H, audit.InteriorHoleCount, audit.StrayPixelCount, audit.MaxY,
				sel.BlackExteriorPct, sel.ExtBlackDoubleCount,
				audit.MinX, audit.MaxX, audit.MinY, audit.MaxY, audit.NonZeroPixels)
			if !v2.Pass {
				fmt.Fprintf(os.Stderr, "  DEFECT %s F%d: %v\n", e.name, fi, v2.Reasons)
				if audit.InteriorHoleCount > 0 {
					fmt.Fprintf(os.Stderr, "    holes: %v\n", audit.InteriorHoleCoords)
				}
				if audit.StrayPixelCount > 0 {
					fmt.Fprintf(os.Stderr, "    strays: %v\n", audit.StrayPixelCoords)
				}
				if sel.ExtBlackDoubleCount > 0 {
					fmt.Fprintf(os.Stderr, "    doubles: %v\n", sel.ExtBlackDoubles)
				}
				hygieneFailures++
			}

			// Enforce exact baselines across all 6 archetypes:
			// Flyers (GRUMBLE, BEE, TURRET, BAT) = 20, Shell-Snorer (all 4f) = 23,
			// Gear-Hopper grounded (f0, f1, f3) = 31, airborne tuck (f2) = 23.
			switch e.code {
			case "GRUMBLE", "BEE", "TURRET", "BAT":
				if audit.MaxY != 20 {
					fmt.Fprintf(os.Stderr, "  DEFECT %s F%d: flyer baseline MaxY=%d != 20\n", e.name, fi, audit.MaxY)
					hygieneFailures++
				}
			case "SHELL":
				if audit.MaxY != 23 {
					fmt.Fprintf(os.Stderr, "  DEFECT %s F%d: baseline MaxY=%d != 23\n", e.name, fi, audit.MaxY)
					hygieneFailures++
				}
			case "GEAR":
				if (fi == 0 || fi == 1 || fi == 3) && audit.MaxY != 31 {
					fmt.Fprintf(os.Stderr, "  DEFECT %s F%d: grounded baseline MaxY=%d != 31\n", e.name, fi, audit.MaxY)
					hygieneFailures++
				}
				if fi == 2 && audit.MaxY != 23 {
					fmt.Fprintf(os.Stderr, "  DEFECT %s F%d: airborne baseline MaxY=%d != 23\n", e.name, fi, audit.MaxY)
					hygieneFailures++
				}
			}

			enc := bakeart.EncodeSpriteColMajor(c)
			allTiles = append(allTiles, enc...)

			row = append(row, bakeart.QACell{
				Label:        fmt.Sprintf("%s F%d", e.code, fi),
				Canvas:       c,
				Pal:          bakeart.Pal2Universal,
				ShowBaseline: true,
				ShowSelOut:   true,
				SelOutOpts:   selOpts,
			})
		}
		qaRows = append(qaRows, row)
	}

	const wantTiles = 222
	const wantBytes = wantTiles * 32
	if len(allTiles) != wantBytes {
		fmt.Fprintf(os.Stderr, "FATAL: encoded %d bytes (%d tiles), want %d bytes (%d tiles)\n",
			len(allTiles), len(allTiles)/32, wantBytes, wantTiles)
		os.Exit(1)
	}

	// Always save QA contact sheet first so defects (if any) can be inspected visually.
	qaImg := bakeart.RenderSpriteContactSheet("CHIBI TENSHI ENEMIES SEL-OUT QA (6 ARCHETYPES, 22 FRAMES, PAL 2, 4X)", qaRows, 4)
	qaPath := "build/qa/enemies_qa.png"
	if err := bakeart.SavePNG(qaPath, qaImg); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: save QA PNG: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s\n", qaPath)

	if hygieneFailures > 0 {
		fmt.Fprintf(os.Stderr, "FATAL: %d hygiene/sel-out/baseline failures detected; refusing to emit art_enemies.go\n", hygieneFailures)
		os.Exit(1)
	}

	outGo := "examples/chibitenshi/art_enemies.go"
	if err := emitArtEnemiesGo(outGo, allTiles); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL: write %s: %v\n", outGo, err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s (%d tiles, %d bytes)\n", outGo, len(allTiles)/32, len(allTiles))
}
