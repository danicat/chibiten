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
	registerStage(1, buildStage2)
}

// buildStage2 defines Stage 2: HONEYCOMB WINDMILLS (280 tiles, 7 screens).
// Showcases Cat-Girl Flutter soaring on Wind Updrafts, Snooze-Turret Dream-Orb
// deflection, twin Pure-Cat timber Cat-Tunnels, and The Great Windmill Bell
// 3-switch climax arena.
func buildStage2() StageSpec {
	return StageSpec{
		Index:          1,
		Name:           "HONEYCOMB WINDMILLS",
		ChimeName:      "AMBER STAR CHIME",
		SongConst:      "songStage2",
		BossSongConst:  "songNone",
		WidthTiles:     280,
		SpawnX:         36,
		SpawnY:         168,
		CheckpointX:    1152,
		CheckpointY:    152,
		ShoyuX:         704,
		ShoyuY:         128,
		SophieX:        256,
		SophieY:        120,
		ArenaStartCol:  240,
		ArenaLockCol:   243,
		BossConst:      "bossNone",
		ClimaxBellsReq: 3,
		ChimeX:         2080,
		ChimeY:         152,
		DispenserX:     0,
		DispenserY:     0,
		ExpectedStars:  25,
		ExpectedFood:   3,
		ExpectedBalls:  8,

		// 6-band breezy golden-hour windmill parallax aligned strictly to Strip 0..5 boundaries.
		ParallaxBands: []ParallaxBandSpec{
			{StartRow: 0, EndRow: 6, UseCam: true, CamShift: 4, AutoLeft: true, AutoShift: 3},
			{StartRow: 6, EndRow: 10, UseCam: true, CamShift: 3},
			{StartRow: 10, EndRow: 14, UseCam: true, CamShift: 2},
			{StartRow: 14, EndRow: 18, UseCam: true, CamShift: 2},
			{StartRow: 18, EndRow: 22, UseCam: true, CamShift: 1},
			{StartRow: 22, EndRow: 28, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 2},
		},

		GroundSpans: []GroundSpan{
			// Zone 2.1: Sunlit Mill Yard (c0..45)
			{C0: 0, C1: 45, TopRow: 22},
			{C0: 18, C1: 31, TopRow: 19}, // Mill porch (3-tile step)

			// Zone 2.2: First Updraft Shaft (c46..91)
			{C0: 46, C1: 51, TopRow: 19}, // West launch ledge
			{C0: 65, C1: 69, TopRow: 21}, // Lower safety deck (Food Bowl #1)
			{C0: 86, C1: 91, TopRow: 16}, // East entry terrace

			// Zone 2.3: High Rafters & Pure-Cat Attic Secret (c92..139)
			{C0: 92, C1: 139, TopRow: 22}, // Two-tier mill main floor

			// Zone 2.4: Checkpoint Mill Shrine (c140..185)
			{C0: 140, C1: 151, TopRow: 20}, // Shrine terrace
			{C0: 164, C1: 173, TopRow: 20}, // Mill house base (Cat-Tunnel 2B floor)
			{C0: 180, C1: 185, TopRow: 18}, // East balcony

			// Zone 2.5: Breezy Bridge Gauntlet (c186..239)
			{C0: 196, C1: 203, TopRow: 19}, // Pylon 1
			{C0: 214, C1: 221, TopRow: 19}, // Pylon 2
			{C0: 232, C1: 239, TopRow: 19}, // Pylon 3 (pre-climax deck)

			// Zone 2.6: The Great Windmill Bell Climax (c240..279, canonical row 22 floor)
			{C0: 240, C1: 279, TopRow: 22},
		},

		PillarBoxes: []PillarBox{
			// Zone 2.3: 1-tile solid attic floor at r14 so main floor r22 below stays wide open for Cat-Girl.
			{C0: 104, C1: 132, R0: 14, R1: 14},
		},

		CatTunnels: []CatTunnel{
			// Cat-Tunnel 2A (Zone 2.3 Attic): open r11..13, solid roof r10, floor r14, exits behind Mill Gate.
			{C0: 104, C1: 132, FloorRow: 14, CeilingThickness: 1, FillFloor: false},
			// Cat-Tunnel 2B (Zone 2.4 Mill House): open r17..19, solid roof r16 (walkable Mill Roof), floor r20.
			{C0: 165, C1: 172, FloorRow: 20, CeilingThickness: 1, FillFloor: true},
		},

		LedgeSpans: []LedgeSpan{
			// Zone 2.1: Barn loft (4-tile step above porch r19)
			{C0: 24, C1: 34, Row: 15},

			// Zone 2.2: Updraft Shaft balconies
			{C0: 60, C1: 66, Row: 14}, // Balcony A
			{C0: 76, C1: 82, Row: 12}, // Balcony B

			// Zone 2.3: Attic launch ledge & mid rafters (4 full tiles clear below r14 attic floor)
			{C0: 96, C1: 103, Row: 14},
			{C0: 106, C1: 114, Row: 19},

			// Zone 2.4: Mid-stepping ledge across chasm & Mill Roof eaves at r16
			{C0: 155, C1: 158, Row: 20},
			{C0: 164, C1: 164, Row: 16},
			{C0: 173, C1: 173, Row: 16},

			// Zone 2.5: Bonus Pure-Cat perch (7-tile pounce above Pylon 2 r19)
			{C0: 214, C1: 221, Row: 12},

			// Zone 2.6: The Great Windmill Bell Climax rafters & Crown Beam
			{C0: 244, C1: 250, Row: 16}, // West Rafter
			{C0: 256, C1: 264, Row: 10}, // Crown Beam
			{C0: 269, C1: 276, Row: 16}, // East Rafter
		},

		BridgeSpans: []BridgeSpan{
			// Zone 2.5: Breezy suspension bridge from East Balcony to Pylon 1
			{C0: 186, C1: 195, Row: 19},
		},

		Props: []PropPlacement{
			// Zone 2.1: Mill yard fences, bushes, and golden meadow flowers
			{Kind: "fence", Col: 2, GroundRow: 22, Span: 4},
			{Kind: "bush", Col: 8, GroundRow: 22},
			{Kind: "flowers", Col: 12, GroundRow: 22, Span: 4},
			{Kind: "fence", Col: 19, GroundRow: 19, Span: 4},
			{Kind: "flowers", Col: 27, GroundRow: 19, Span: 3},
			{Kind: "bush", Col: 34, GroundRow: 22},
			{Kind: "flowers", Col: 42, GroundRow: 22, Span: 3},

			// Zone 2.2: Balcony trim & safety deck flowers
			{Kind: "fence", Col: 47, GroundRow: 19, Span: 3},
			{Kind: "flowers", Col: 66, GroundRow: 21, Span: 2},
			{Kind: "fence", Col: 87, GroundRow: 16, Span: 3},

			// Zone 2.3: Mill interior decor
			{Kind: "fence", Col: 93, GroundRow: 22, Span: 2},
			{Kind: "flowers", Col: 99, GroundRow: 22, Span: 2},
			{Kind: "bush", Col: 135, GroundRow: 22},
			{Kind: "flowers", Col: 137, GroundRow: 22, Span: 2},

			// Zone 2.4: Checkpoint shrine yard & East Balcony decor
			{Kind: "flowers", Col: 141, GroundRow: 20, Span: 2},
			{Kind: "flowers", Col: 148, GroundRow: 20, Span: 2},
			{Kind: "fence", Col: 149, GroundRow: 20, Span: 2},
			{Kind: "bush", Col: 181, GroundRow: 18},

			// Zone 2.5: Pylon railings & pre-climax flora
			{Kind: "fence", Col: 197, GroundRow: 19, Span: 2},
			{Kind: "flowers", Col: 219, GroundRow: 19, Span: 2},
			{Kind: "bush", Col: 233, GroundRow: 19},
			{Kind: "fence", Col: 237, GroundRow: 19, Span: 2},

			// Zone 2.6: Great Windmill Bell court shrine & perimeter trim
			{Kind: "fence", Col: 241, GroundRow: 22, Span: 2},
			{Kind: "flowers", Col: 248, GroundRow: 22, Span: 2},
			{Kind: "shrine", Col: 258, GroundRow: 22},
			{Kind: "flowers", Col: 268, GroundRow: 22, Span: 2},
			{Kind: "fence", Col: 277, GroundRow: 22, Span: 2},
		},

		// Exact collectibles: 25 Star Treats (IsFood=false) + 3 Food Bowls (IsFood=true) = 28.
		Treats: []TreatSpec{
			// Zone 2.1 (4 Stars)
			{X: 96, Y: 156, IsFood: false},  // Star 1: Mill yard approach
			{X: 208, Y: 96, IsFood: false},  // Star 2: Barn loft reward
			{X: 312, Y: 120, IsFood: false}, // Star 3: Intro updraft low
			{X: 312, Y: 96, IsFood: false},  // Star 4: Intro updraft apex

			// Zone 2.2 (5 Stars + Food #1)
			{X: 440, Y: 120, IsFood: false}, // Star 5: Updraft #1 soar
			{X: 512, Y: 92, IsFood: false},  // Star 6: Balcony A east
			{X: 536, Y: 152, IsFood: true},  // Food #1: Lower safety deck
			{X: 584, Y: 88, IsFood: false},  // Star 7: Updraft #2 soar
			{X: 624, Y: 72, IsFood: false},  // Star 8: Balcony B perch
			{X: 672, Y: 104, IsFood: false}, // Star 9: Flutter arc to East entry

			// Zone 2.3 (5 Stars + Food #2)
			{X: 792, Y: 148, IsFood: false},  // Star 10: Mill floor entry
			{X: 864, Y: 96, IsFood: false},   // Star 11: Attic Cat-Tunnel 2A west
			{X: 920, Y: 96, IsFood: false},   // Star 12: Attic Cat-Tunnel 2A center
			{X: 976, Y: 96, IsFood: false},   // Star 13: Attic Cat-Tunnel 2A east
			{X: 1024, Y: 96, IsFood: true},   // Food #2: Attic Cat-Tunnel 2A secret bowl
			{X: 1048, Y: 156, IsFood: false}, // Star 14: Post-gate mill floor

			// Zone 2.4 (4 Stars)
			{X: 1248, Y: 120, IsFood: false}, // Star 15: Mid-stepping ledge arc
			{X: 1344, Y: 104, IsFood: false}, // Star 16: Mill Roof crest
			{X: 1352, Y: 144, IsFood: false}, // Star 17: Cat-Tunnel 2B secret
			{X: 1408, Y: 116, IsFood: false}, // Star 18: Chasm jump to East Balcony

			// Zone 2.5 (4 Stars + Food #3)
			{X: 1528, Y: 128, IsFood: false}, // Star 19: Suspension bridge crest
			{X: 1664, Y: 104, IsFood: false}, // Star 20: Updraft #3 soar
			{X: 1736, Y: 72, IsFood: false},  // Star 21: Bonus Pure-Cat perch (7-tile step)
			{X: 1808, Y: 104, IsFood: false}, // Star 22: Updraft #4 soar
			{X: 1880, Y: 136, IsFood: true},  // Food #3: Pre-climax Pylon 3 bowl

			// Zone 2.6 (3 Stars)
			{X: 1976, Y: 80, IsFood: false}, // Star 23: Above West Rafter Bell
			{X: 2080, Y: 32, IsFood: false}, // Star 24: Crown Peak above Bell #2
			{X: 2184, Y: 80, IsFood: false}, // Star 25: Above East Rafter Bell
		},

		// Exact 8 Paper Balls resting cleanly on walkable surfaces (y = floorRow*8 - 14).
		Balls: []BallSpec{
			{X: 120, Y: 162},  // Ball #1: Z2.1 Mill yard (r22)
			{X: 488, Y: 98},   // Ball #2: Z2.2 Balcony A (r14)
			{X: 816, Y: 162},  // Ball #3: Z2.3 Mill main floor (r22)
			{X: 880, Y: 138},  // Ball #4: Z2.3 Mid rafter (r19)
			{X: 1184, Y: 146}, // Ball #5: Z2.4 Checkpoint shrine terrace (r20)
			{X: 1584, Y: 138}, // Ball #6: Z2.5 Pylon 1 (r19)
			{X: 1728, Y: 138}, // Ball #7: Z2.5 Pylon 2 (r19)
			{X: 2024, Y: 162}, // Ball #8: Z2.6 Great Windmill Bell court (r22)
		},

		// Curated 12 enemies (<= maxEnemies 12) using ONLY Stage 2's 3-type roster.
		Enemies: []EnemySpec{
			// Zone 2.1 (1)
			{Kind: "enemyGrumblepuff", X: 192, Y: 152, PatrolHalf: 40}, // Mill porch (r19)

			// Zone 2.2 (2)
			{Kind: "enemyZippyBee", X: 480, Y: 88, PatrolHalf: 36},    // Over Balcony A
			{Kind: "enemySnoozeTurret", X: 640, Y: 96, PatrolHalf: 0}, // Balcony B first encounter (r12)

			// Zone 2.3 (2)
			{Kind: "enemyGrumblepuff", X: 864, Y: 176, PatrolHalf: 40}, // Main floor patrol (r22)
			{Kind: "enemySnoozeTurret", X: 960, Y: 176, PatrolHalf: 0}, // Gate guard (r22)

			// Zone 2.4 (2)
			{Kind: "enemyGrumblepuff", X: 1344, Y: 128, PatrolHalf: 24}, // Mill Roof patrol (r16)
			{Kind: "enemySnoozeTurret", X: 1464, Y: 144, PatrolHalf: 0}, // East Balcony guard (r18)

			// Zone 2.5 (3)
			{Kind: "enemySnoozeTurret", X: 1608, Y: 152, PatrolHalf: 0}, // Pylon 1 turret (r19)
			{Kind: "enemyZippyBee", X: 1680, Y: 120, PatrolHalf: 32},    // Updraft #3 patrol
			{Kind: "enemySnoozeTurret", X: 1752, Y: 152, PatrolHalf: 0}, // Pylon 2 turret (r19)

			// Zone 2.6 (2)
			{Kind: "enemySnoozeTurret", X: 2168, Y: 128, PatrolHalf: 0}, // East Rafter guard (r16)
			{Kind: "enemyZippyBee", X: 2080, Y: 64, PatrolHalf: 56},     // Crown Beam patrol
		},

		// Curated 16 gizmos (<= maxGizmos 16) preserving every signature Stage 2 mechanic.
		Gizmos: []GizmoSpec{
			// Zone 2.1 (1): Intro Wind Updraft teaching Cat-Girl Flutter lift
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 11, X: 304, Y: 176, RangePx: 88},

			// Zone 2.2 (2): Twin chasm Wind Updrafts linking West Ledge, Balcony A, Safety Deck & Balcony B
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 17, X: 432, Y: 216, RangePx: 136},
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 19, X: 576, Y: 216, RangePx: 152},

			// Zone 2.3 (3): Bounce Cloud to attic, Bell Switch (id=1), Mill Slumber Gate (id=1)
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 752, Y: 160, RangePx: 0},
			{Kind: "gizmoBellSwitch", ID: 1, Mode: 0, X: 928, Y: 128, RangePx: 0},
			{Kind: "gizmoSlumberGate", ID: 1, Mode: 0, X: 992, Y: 128, RangePx: 48},

			// Zone 2.4 (2): Checkpoint Lantern Shrine & chasm Bounce Cloud
			{Kind: "gizmoCheckpoint", ID: 0, Mode: 0, X: 1136, Y: 128, RangePx: 0},
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 1280, Y: 160, RangePx: 0},

			// Zone 2.5 (2): Twin Wind Updrafts between the 3 pylons
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 17, X: 1656, Y: 216, RangePx: 136},
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 17, X: 1800, Y: 216, RangePx: 136},

			// Zone 2.6 (6): 3 Climax Bell Switches (id=0, spatial arena climax) + 2 Bounce Clouds (r20) + Center Updraft (r6..22)
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 1952, Y: 160, RangePx: 0},
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 2192, Y: 160, RangePx: 0},
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 16, X: 2064, Y: 176, RangePx: 128},
			{Kind: "gizmoBellSwitch", ID: 0, Mode: 0, X: 1968, Y: 104, RangePx: 0},
			{Kind: "gizmoBellSwitch", ID: 0, Mode: 0, X: 2080, Y: 56, RangePx: 0},
			{Kind: "gizmoBellSwitch", ID: 0, Mode: 0, X: 2192, Y: 104, RangePx: 0},
		},
	}
}
