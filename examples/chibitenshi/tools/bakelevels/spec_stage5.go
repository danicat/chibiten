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

func init() {
	registerStage(4, buildStage5)
}

func buildStage5() StageSpec {
	return StageSpec{
		Index:          4,
		Name:           "STARLIT CLOCKTOWER",
		ChimeName:      "CROWN STAR CHIME",
		SongConst:      "songStage5",
		BossSongConst:  "songFinalBoss",
		WidthTiles:     320,
		SpawnX:         36,
		SpawnY:         168,
		CheckpointX:    1344,
		CheckpointY:    152,
		ShoyuX:         1324, // Zone 5.4 Moonlit Checkpoint Balcony r20
		ShoyuY:         160,
		SophieX:        2136, // Zone 5.5 Observatory Antechamber r20 before Count Nemu
		SophieY:        160,
		ArenaLockCol:   283,
		ArenaStartCol:  280,
		BossConst:      "bossCountNemu",
		ClimaxBellsReq: 0,
		ChimeX:         2400,
		ChimeY:         152,
		DispenserX:     2320,
		DispenserY:     162,
		ExpectedStars:  30,
		ExpectedFood:   4,
		ExpectedBalls:  10,

		// 6-band midnight starlit clocktower parallax aligned strictly to Strip 0..5 boundaries:
		// velvet starry sky & crescent moon, giant distant brass gears, gothic clocktower spires,
		// interlocking viaduct cogs, marble parapet, and cosmic nebula abyss below.
		ParallaxBands: []ParallaxBandSpec{
			{StartRow: 0, EndRow: 6, UseCam: true, CamShift: 4, AutoRight: true, AutoShift: 3, AutoMask: 255},
			{StartRow: 6, EndRow: 10, UseCam: true, CamShift: 3},
			{StartRow: 10, EndRow: 14, UseCam: true, CamShift: 2},
			{StartRow: 14, EndRow: 18, UseCam: true, CamShift: 2},
			{StartRow: 18, EndRow: 22, UseCam: true, CamShift: 1},
			{StartRow: 22, EndRow: 28, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 2, AutoMask: 255},
		},

		GroundSpans: []GroundSpan{
			// Zone 5.1: Clocktower Courtyard (0..51)
			{C0: 0, C1: 51, TopRow: 22},

			// Zone 5.2: Pendulum Ferry & Gear Bridges (52..107)
			{C0: 52, C1: 55, TopRow: 20},   // West clock-shaft terrace
			{C0: 100, C1: 107, TopRow: 19}, // Vault Entry landing

			// Zone 5.3: Dual-Form Chiming Bell-Switch Vault (108..163)
			{C0: 108, C1: 163, TopRow: 22},

			// Zone 5.4: Checkpoint Star Shrine (164..219)
			{C0: 164, C1: 175, TopRow: 20}, // Moonlit Checkpoint balcony
			{C0: 200, C1: 201, TopRow: 22}, // Cat-Tunnel 5B west entry apron
			{C0: 210, C1: 210, TopRow: 22}, // Cat-Tunnel 5B east exit apron
			{C0: 215, C1: 219, TopRow: 18}, // Royal landing

			// Zone 5.5: Royal Ascent (220..279)
			{C0: 220, C1: 231, TopRow: 19}, // Ascent terrace
			{C0: 264, C1: 277, TopRow: 20}, // Observatory Antechamber
			{C0: 278, C1: 279, TopRow: 21}, // Royal step-down to Arena r22

			// Zone 5.6: Count Nemu Observatory Arena (280..319, continuous solid r22)
			{C0: 280, C1: 319, TopRow: 22},
		},

		PillarBoxes: []PillarBox{
			// Zone 5.2: Solid clockwork masonry base supporting brass gear-teeth hazard rim (r24..25)
			{C0: 56, C1: 99, R0: 26, R1: 27},

			// Zone 5.3: Vault portcullis arch wall above Gate B (c156..157, r3..15),
			// leaving r16..21 cleanly open for the 48 px Slumber Gate + full Cat-Girl exit.
			{C0: 156, C1: 157, R0: 3, R1: 15},
		},

		CatTunnels: []CatTunnel{
			// Zone 5.3: Cat-Tunnel 5A (Clock Duct) housing Bell B
			{C0: 139, C1: 154, FloorRow: 22, CeilingThickness: 1, FillFloor: true},

			// Zone 5.4: Cat-Tunnel 5B under Gear Tower housing Star + Food Bowl #3
			{C0: 202, C1: 209, FloorRow: 22, CeilingThickness: 1, FillFloor: true},
		},

		LedgeSpans: []LedgeSpan{
			// Zone 5.1: Clock arches & Pure-Cat secret parapet (7-tile step from r15)
			{C0: 16, C1: 23, Row: 18},
			{C0: 28, C1: 37, Row: 15},
			{C0: 28, C1: 37, Row: 8},

			// Zone 5.3: Vault step ledge, Upper Gallery, and Bounce Cloud secret niche
			{C0: 108, C1: 112, Row: 19},
			{C0: 114, C1: 135, Row: 16},
			{C0: 142, C1: 152, Row: 11},

			// Zone 5.4: Belfry Arch, Gear Tower deck, and stepping ledge to Royal landing
			{C0: 183, C1: 192, Row: 14},
			{C0: 201, C1: 210, Row: 16},
			{C0: 211, C1: 214, Row: 19},

			// Zone 5.5: Upper Clock Balcony
			{C0: 240, C1: 249, Row: 12},

			// Zone 5.6: Count Nemu Observatory tiered balconies & Crescent Dais
			{C0: 286, C1: 292, Row: 17},
			{C0: 307, C1: 313, Row: 17},
			{C0: 296, C1: 303, Row: 13},
		},

		BridgeSpans: []BridgeSpan{
			// Zone 5.2: Brass Gear Bridges spanning the pendulum shaft
			{C0: 69, C1: 77, Row: 18},
			{C0: 88, C1: 95, Row: 17},
		},

		HazardStrips: []HazardStrip{
			// Zone 5.2: Exposed brass gear teeth along the clock shaft floor (r24..25)
			{C0: 56, C1: 99, R0: 24, R1: 25},
		},

		Props: []PropPlacement{
			// Zone 5.1: Courtyard clockface balustrade & starlit decor
			{Kind: "fence", Col: 6, GroundRow: 22, Span: 6},
			{Kind: "bush", Col: 2, GroundRow: 22},
			{Kind: "flowers", Col: 24, GroundRow: 22, Span: 4},
			{Kind: "bush", Col: 48, GroundRow: 22},

			// Zone 5.2: Vault entry railing
			{Kind: "fence", Col: 103, GroundRow: 19, Span: 4},

			// Zone 5.3: Bell vault decor
			{Kind: "flowers", Col: 110, GroundRow: 22, Span: 4},
			{Kind: "fence", Col: 159, GroundRow: 22, Span: 4},

			// Zone 5.4: Moonlit Checkpoint terrace & Royal landing decor
			{Kind: "bush", Col: 164, GroundRow: 20},
			{Kind: "flowers", Col: 171, GroundRow: 20, Span: 4},
			{Kind: "fence", Col: 216, GroundRow: 18, Span: 3},

			// Zone 5.5: Ascent & Observatory Antechamber royal trim
			{Kind: "flowers", Col: 221, GroundRow: 19, Span: 4},
			{Kind: "fence", Col: 265, GroundRow: 20, Span: 6},
			{Kind: "bush", Col: 272, GroundRow: 20},

			// Zone 5.6: Observatory arena framing trim (strictly AttrAir, flanking bounce clouds)
			{Kind: "flowers", Col: 291, GroundRow: 22, Span: 2},
			{Kind: "flowers", Col: 307, GroundRow: 22, Span: 2},
		},

		// 30 Star Treats (IsFood: false) + 4 Food Bowls (IsFood: true) = 34 Treats (<= 36).
		Treats: []TreatSpec{
			// Zone 5.1 (5 Stars + Food #1)
			{X: 10 * 8, Y: 19 * 8},               // Star 1: courtyard intro
			{X: 20 * 8, Y: 15 * 8},               // Star 2: clock arch 1
			{X: 30 * 8, Y: 6 * 8},                // Star 3: Pure-Cat parapet left
			{X: 34 * 8, Y: 6 * 8},                // Star 4: Pure-Cat parapet right
			{X: 44 * 8, Y: 19 * 8},               // Star 5: east courtyard
			{X: 33 * 8, Y: 13 * 8, IsFood: true}, // Food #1: resting on clock arch r15

			// Zone 5.2 (6 Stars)
			{X: 62 * 8, Y: 16 * 8},  // Star 6: above Pendulum Ferry #1
			{X: 73 * 8, Y: 15 * 8},  // Star 7: above Gear Bridge A
			{X: 82 * 8, Y: 13 * 8},  // Star 8: above Pendulum Ferry #2
			{X: 90 * 8, Y: 14 * 8},  // Star 9: above Gear Bridge B
			{X: 97 * 8, Y: 15 * 8},  // Star 10: jump arc over gear shaft
			{X: 104 * 8, Y: 16 * 8}, // Star 11: Vault Entry

			// Zone 5.3 (6 Stars + Food #2)
			{X: 120 * 8, Y: 19 * 8},              // Star 12: vault main floor
			{X: 124 * 8, Y: 14 * 8},              // Star 13: upper gallery
			{X: 144 * 8, Y: 20 * 8},              // Star 14: Cat-Tunnel 5A (Clock Duct)
			{X: 151 * 8, Y: 20 * 8},              // Star 15: Cat-Tunnel 5A (Clock Duct)
			{X: 144 * 8, Y: 9 * 8},               // Star 16: secret niche left
			{X: 150 * 8, Y: 9 * 8},               // Star 17: secret niche right
			{X: 147 * 8, Y: 9 * 8, IsFood: true}, // Food #2: secret niche resting on r11

			// Zone 5.4 (6 Stars + Food #3)
			{X: 180 * 8, Y: 15 * 8},               // Star 18: Bounce Cloud arc
			{X: 187 * 8, Y: 12 * 8},               // Star 19: Belfry Arch
			{X: 196 * 8, Y: 10 * 8},               // Star 20: Vert Pendulum Ferry #3 apex
			{X: 206 * 8, Y: 13 * 8},               // Star 21: Gear Tower deck
			{X: 204 * 8, Y: 20 * 8},               // Star 22: Cat-Tunnel 5B
			{X: 213 * 8, Y: 16 * 8},               // Star 23: stepping ledge
			{X: 207 * 8, Y: 20 * 8, IsFood: true}, // Food #3: Cat-Tunnel 5B resting on r22

			// Zone 5.5 (7 Stars + Food #4)
			{X: 227 * 8, Y: 16 * 8},               // Star 24: ascent terrace
			{X: 235 * 8, Y: 11 * 8},               // Star 25: Updraft #1 column
			{X: 242 * 8, Y: 10 * 8},               // Star 26: Upper Clock Balcony left
			{X: 247 * 8, Y: 10 * 8},               // Star 27: Upper Clock Balcony right
			{X: 255 * 8, Y: 14 * 8},               // Star 28: Bounce Cloud arc
			{X: 259 * 8, Y: 11 * 8},               // Star 29: Updraft #2 column
			{X: 270 * 8, Y: 18 * 8},               // Star 30: Observatory Antechamber
			{X: 274 * 8, Y: 18 * 8, IsFood: true}, // Food #4: pre-boss recovery resting on r20
		},

		// Exact 10 Paper Balls (2 per zone across Z5.1..Z5.5, resting flush at floorRow*8 - 14).
		Balls: []BallSpec{
			// Zone 5.1 (floor r22)
			{X: 12 * 8, Y: 22*8 - 14},
			{X: 36 * 8, Y: 22*8 - 14},

			// Zone 5.2 (Gear Bridge A r18, Vault Entry r19)
			{X: 70 * 8, Y: 18*8 - 14},
			{X: 102 * 8, Y: 19*8 - 14},

			// Zone 5.3 (main floor r22)
			{X: 116 * 8, Y: 22*8 - 14},
			{X: 140 * 8, Y: 22*8 - 14}, // At Cat-Tunnel 5A entry to ring Bell B

			// Zone 5.4 (moonlit balcony r20, Gear Tower r16)
			{X: 172 * 8, Y: 20*8 - 14},
			{X: 202 * 8, Y: 16*8 - 14},

			// Zone 5.5 (Ascent terrace r19, Observatory Antechamber r20)
			{X: 223 * 8, Y: 19*8 - 14},
			{X: 276 * 8, Y: 20*8 - 14},
		},

		// Exact 12 Enemies (<= 12) strictly from Stage 5's 4-type VRAM roster:
		// enemySnoozeTurret, enemyShellSnorer, enemyPrismBat, enemyGearHopper.
		// Curated split: Z5.1 (2), Z5.2 (2), Z5.3 (3), Z5.4 (2), Z5.5 (3).
		Enemies: []EnemySpec{
			// Zone 5.1 (2)
			{Kind: "enemyGearHopper", X: 20 * 8, Y: 18 * 8, PatrolHalf: 24},
			{Kind: "enemyShellSnorer", X: 43 * 8, Y: 22 * 8, PatrolHalf: 32},

			// Zone 5.2 (2)
			{Kind: "enemyGearHopper", X: 73 * 8, Y: 18 * 8, PatrolHalf: 24},
			{Kind: "enemySnoozeTurret", X: 93 * 8, Y: 17 * 8, PatrolHalf: 0},

			// Zone 5.3 (3)
			{Kind: "enemyShellSnorer", X: 121 * 8, Y: 22 * 8, PatrolHalf: 48},
			{Kind: "enemySnoozeTurret", X: 133 * 8, Y: 16 * 8, PatrolHalf: 0},
			{Kind: "enemyPrismBat", X: 150 * 8, Y: 7 * 8, PatrolHalf: 24},

			// Zone 5.4 (2)
			{Kind: "enemyPrismBat", X: 188 * 8, Y: 6 * 8, PatrolHalf: 24},
			{Kind: "enemyGearHopper", X: 206 * 8, Y: 16 * 8, PatrolHalf: 24},

			// Zone 5.5 (3)
			{Kind: "enemyShellSnorer", X: 226 * 8, Y: 19 * 8, PatrolHalf: 32},
			{Kind: "enemyGearHopper", X: 245 * 8, Y: 12 * 8, PatrolHalf: 24},
			{Kind: "enemyPrismBat", X: 260 * 8, Y: 6 * 8, PatrolHalf: 24},
		},

		// Exact 16 Gizmos (<= 16): Z5.2 (2) + Z5.3 (5) + Z5.4 (3) + Z5.5 (3) + Z5.6 (3).
		Gizmos: []GizmoSpec{
			// Zone 5.2: Pendulum Ferries #1 and #2 [2]
			{Kind: "gizmoMovingPlat", Mode: 0, X: 58 * 8, Y: 19 * 8, RangePx: 32},
			{Kind: "gizmoMovingPlat", Mode: 0, X: 79 * 8, Y: 16 * 8, RangePx: 16},

			// Zone 5.3: Dual-Form Bell-Switch Vault & Niche Bounce Cloud [5]
			{Kind: "gizmoBellSwitch", ID: 1, Mode: 0, X: 128 * 8, Y: 13 * 8},
			{Kind: "gizmoSlumberGate", ID: 1, Mode: 0, X: 136 * 8, Y: 16 * 8, RangePx: 48},
			{Kind: "gizmoBellSwitch", ID: 2, Mode: 0, X: 148 * 8, Y: 20 * 8},
			{Kind: "gizmoSlumberGate", ID: 2, Mode: 0, X: 156 * 8, Y: 16 * 8, RangePx: 48},
			{Kind: "gizmoBounceCloud", X: 138 * 8, Y: 16 * 8},

			// Zone 5.4: Checkpoint Shrine, Bounce Cloud, Vert Pendulum Ferry #3 [3]
			{Kind: "gizmoCheckpoint", X: 166 * 8, Y: 16 * 8},
			{Kind: "gizmoBounceCloud", X: 179 * 8, Y: 20 * 8},
			{Kind: "gizmoMovingPlat", Mode: 1, X: 194 * 8, Y: 18 * 8, RangePx: 48},

			// Zone 5.5: Updraft #1, Bounce Cloud, Updraft #2 [3]
			{Kind: "gizmoWindUpdraft", Mode: 19, X: 234 * 8, Y: 27 * 8, RangePx: 152},
			{Kind: "gizmoBounceCloud", X: 255 * 8, Y: 20 * 8},
			{Kind: "gizmoWindUpdraft", Mode: 18, X: 258 * 8, Y: 27 * 8, RangePx: 144},

			// Zone 5.6: Count Nemu Observatory Arena [3] (inward of cheering Shoyu & Sophie)
			{Kind: "gizmoBounceCloud", X: 293 * 8, Y: 20 * 8},
			{Kind: "gizmoBounceCloud", X: 303 * 8, Y: 20 * 8},
			{Kind: "gizmoWindUpdraft", Mode: 13, X: 298 * 8, Y: 22 * 8, RangePx: 104},
		},
	}
}
