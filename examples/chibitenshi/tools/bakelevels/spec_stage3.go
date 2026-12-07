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
	registerStage(2, buildStage3)
}

func buildStage3() StageSpec {
	return StageSpec{
		Index:          2,
		Name:           "LANTERN CLOUD HARBOR",
		ChimeName:      "LANTERN STAR CHIME",
		SongConst:      "songStage3",
		BossSongConst:  "songBoss",
		WidthTiles:     280,
		ArenaStartCol:  240,
		ArenaLockCol:   243,
		BossConst:      "bossTicktock",
		ClimaxBellsReq: 0,

		// 6-band dusk harbor parallax: slow twilight sky & lantern ships above,
		// gentle rolling teal cloud-sea on lower rows (rows 22..27).
		ParallaxBands: []ParallaxBandSpec{
			{StartRow: 0, EndRow: 10, UseCam: true, CamShift: 3, AutoLeft: true, AutoShift: 4},
			{StartRow: 10, EndRow: 16, UseCam: true, CamShift: 2, AutoLeft: true, AutoShift: 4},
			{StartRow: 16, EndRow: 22, UseCam: true, CamShift: 2},
			{StartRow: 22, EndRow: 24, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 3},
			{StartRow: 24, EndRow: 26, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 4},
			{StartRow: 26, EndRow: 28, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 3},
		},

		SpawnX:        36,
		SpawnY:        160, // Standing on r21 dusk timber pier (21*8 - 8 = 160)
		CheckpointX:   1152,
		CheckpointY:   144, // Standing on r19 lighthouse quay (19*8 - 8 = 144, matching gizmoCheckpoint 120+24)
		ShoyuX:        156,
		ShoyuY:        128, // Zone 3.1 Overhead Rigging Ledge r16
		SophieX:       1176,
		SophieY:       152, // Zone 3.4 Lighthouse Quay beside Checkpoint r19
		ChimeX:        2080,
		ChimeY:        152, // c260, r19
		DispenserX:    1944,
		DispenserY:    162, // c243, resting on r22 (22*8 - 14 = 162)
		ExpectedStars: 25,
		ExpectedFood:  3,
		ExpectedBalls: 8,

		GroundSpans: []GroundSpan{
			// Zone 3.1: Dusk Pier (0..45)
			{C0: 0, C1: 45, TopRow: 21},

			// Zone 3.2: Lantern Ferry Crossing (46..91)
			{C0: 46, C1: 49, TopRow: 21}, // West wharf
			{C0: 66, C1: 71, TopRow: 20}, // Mid Buoy Dock
			{C0: 86, C1: 91, TopRow: 20}, // East wharf

			// Zone 3.3: Under-Dock Cat-Tunnel & Bell Gate (92..139)
			{C0: 92, C1: 95, TopRow: 18},   // Upper deck west approach
			{C0: 96, C1: 101, TopRow: 22},  // Lower boat-slip entry
			{C0: 130, C1: 135, TopRow: 22}, // Lower boat-slip exit (Bounce Cloud lift)
			{C0: 136, C1: 139, TopRow: 18}, // Upper deck east bulkhead

			// Zone 3.4: Checkpoint Harbor Shrine (140..185)
			{C0: 140, C1: 153, TopRow: 19}, // Lighthouse quay
			{C0: 162, C1: 177, TopRow: 22}, // Lower safety pier
			{C0: 178, C1: 185, TopRow: 16}, // Warehouse roof

			// Zone 3.5: Twin-Lantern Docks (186..239)
			{C0: 186, C1: 209, TopRow: 20}, // Barge 1 (4-tile step down from c185, r16)
			{C0: 215, C1: 232, TopRow: 20}, // Barge 2 (5-tile gap c210..214)
			{C0: 233, C1: 239, TopRow: 21}, // Pre-boss gangplank

			// Zone 3.6: Captain Ticktock Mid-Boss Arena (240..279) — continuous solid row 22
			{C0: 240, C1: 279, TopRow: 22},
		},

		PillarBoxes: []PillarBox{
			// Zone 3.3: Harbor Gatehouse lintel above Harbor Gate (c126..127, r12..17)
			{C0: 126, C1: 127, R0: 3, R1: 11},
		},

		CatTunnels: []CatTunnel{
			// Zone 3.3: Cat-Tunnel 3A (Under-Dock) — solid ceiling at r18 doubles as Upper Deck,
			// exact 3-tile Pure Cat air passage on r19..21, solid floor on r22..27.
			{
				C0:               102,
				C1:               129,
				FloorRow:         22,
				CeilingThickness: 1,
				FillFloor:        true,
			},
		},

		LedgeSpans: []LedgeSpan{
			// Zone 3.1: Overhead rigging ledge (5-tile step above r21)
			{C0: 18, C1: 28, Row: 16},

			// Zone 3.2: Pure-Cat buoy perch (7-tile pounce above Mid Buoy Dock r20)
			{C0: 66, C1: 71, Row: 13},

			// Zone 3.4: Crane beam (5-tile gap to Warehouse roof c178..185, r16)
			{C0: 163, C1: 172, Row: 14},

			// Zone 3.5: Barge 1 turret tower (4-tile step above Barge 1 r20)
			{C0: 204, C1: 208, Row: 16},

			// Zone 3.6: Captain Ticktock Arena ship rigging
			{C0: 245, C1: 251, Row: 17}, // West Yard
			{C0: 257, C1: 263, Row: 14}, // Center Crow's Nest
			{C0: 269, C1: 275, Row: 17}, // East Yard
		},

		BridgeSpans: []BridgeSpan{
			// Zone 3.3: Upper deck timber catwalk spanning inner half of boat-slip
			// (leaves 3-tile hatch c96..98 to drop cleanly into Under-Dock Cat-Tunnel 3A).
			{C0: 99, C1: 101, Row: 18},
		},

		Props: []PropPlacement{
			// Zone 3.1: Dusk Pier lantern railings & dockside accents
			{Kind: "fence", Col: 1, GroundRow: 21, Span: 4},
			{Kind: "flowers", Col: 8, GroundRow: 21, Span: 2},
			{Kind: "bush", Col: 16, GroundRow: 21},
			{Kind: "fence", Col: 31, GroundRow: 21, Span: 4},
			{Kind: "flowers", Col: 42, GroundRow: 21, Span: 2},

			// Zone 3.2: Wharves
			{Kind: "fence", Col: 46, GroundRow: 21, Span: 2},
			{Kind: "flowers", Col: 69, GroundRow: 20, Span: 2},
			{Kind: "bush", Col: 89, GroundRow: 20},

			// Zone 3.3: Upper deck bollards & trim
			{Kind: "fence", Col: 92, GroundRow: 18, Span: 2},
			{Kind: "flowers", Col: 103, GroundRow: 18, Span: 2},
			{Kind: "fence", Col: 128, GroundRow: 18, Span: 2},

			// Zone 3.4: Lighthouse quay & Warehouse roof
			{Kind: "fence", Col: 140, GroundRow: 19, Span: 2},
			{Kind: "bush", Col: 146, GroundRow: 19},
			{Kind: "flowers", Col: 151, GroundRow: 19, Span: 2},
			{Kind: "fence", Col: 183, GroundRow: 16, Span: 2},

			// Zone 3.5: Twin-Lantern Docks
			{Kind: "fence", Col: 187, GroundRow: 20, Span: 4},
			{Kind: "flowers", Col: 201, GroundRow: 20, Span: 2},
			{Kind: "bush", Col: 216, GroundRow: 20},
			{Kind: "fence", Col: 229, GroundRow: 20, Span: 3},

			// Zone 3.6: Flagship deck rails flanking the arena
			{Kind: "fence", Col: 241, GroundRow: 22, Span: 2},
			{Kind: "fence", Col: 277, GroundRow: 22, Span: 2},
		},

		// 25 Star Treats + 3 Food Bowls = 28 TreatSpecs (<= 36 cap)
		Treats: []TreatSpec{
			// Zone 3.1: 4 Stars
			{X: 10 * 8, Y: 19 * 8, IsFood: false},
			{X: 22 * 8, Y: 14 * 8, IsFood: false},
			{X: 25 * 8, Y: 14 * 8, IsFood: false},
			{X: 38 * 8, Y: 19 * 8, IsFood: false},

			// Zone 3.2: 5 Stars (including 2 Pure-Cat buoy perch secrets)
			{X: 58 * 8, Y: 17 * 8, IsFood: false},
			{X: 67 * 8, Y: 11 * 8, IsFood: false},
			{X: 70 * 8, Y: 11 * 8, IsFood: false},
			{X: 78 * 8, Y: 15 * 8, IsFood: false},
			{X: 88 * 8, Y: 18 * 8, IsFood: false},

			// Zone 3.3: 5 Stars + 1 Food Bowl (tunnel)
			{X: 108 * 8, Y: 20 * 8, IsFood: false}, // Cat-Tunnel 3A
			{X: 115 * 8, Y: 20 * 8, IsFood: false}, // Cat-Tunnel 3A
			{X: 106 * 8, Y: 15 * 8, IsFood: false}, // Upper deck
			{X: 114 * 8, Y: 15 * 8, IsFood: false}, // Upper deck
			{X: 133 * 8, Y: 16 * 8, IsFood: false}, // Above Bounce Cloud exit
			{X: 126 * 8, Y: 20 * 8, IsFood: true},  // Food Bowl #1 in Cat-Tunnel 3A (resting on r22)

			// Zone 3.4: 5 Stars + 1 Food Bowl (lower pier)
			{X: 158 * 8, Y: 12 * 8, IsFood: false}, // Vertical Ferry #3 apex
			{X: 166 * 8, Y: 12 * 8, IsFood: false}, // Crane beam
			{X: 169 * 8, Y: 12 * 8, IsFood: false}, // Crane beam
			{X: 170 * 8, Y: 20 * 8, IsFood: false}, // Lower safety pier
			{X: 180 * 8, Y: 14 * 8, IsFood: false}, // Warehouse roof
			{X: 167 * 8, Y: 20 * 8, IsFood: true},  // Food Bowl #2 on lower safety pier (resting on r22)

			// Zone 3.5: 6 Stars + 1 Food Bowl (pre-boss gangplank)
			{X: 195 * 8, Y: 18 * 8, IsFood: false},   // Barge 1
			{X: 206 * 8, Y: 14 * 8, IsFood: false},   // Above turret tower
			{X: 212 * 8, Y: 17 * 8, IsFood: false},   // 5-tile gap jump arc
			{X: 220 * 8, Y: 18 * 8, IsFood: false},   // Barge 2 west
			{X: 227 * 8, Y: 18 * 8, IsFood: false},   // Barge 2 east
			{X: 236 * 8, Y: 18 * 8, IsFood: false},   // Pre-boss gangplank
			{X: 238 * 8, Y: 21*8 - 16, IsFood: true}, // Food Bowl #3 pre-boss (resting on r21)
		},

		// 8 Paper Balls (<= 10 cap), resting flush on walkable surfaces (floorRow*8 - 14)
		Balls: []BallSpec{
			{X: 14 * 8, Y: 21*8 - 14},  // #1 Zone 3.1 Dusk Pier
			{X: 68 * 8, Y: 20*8 - 14},  // #2 Zone 3.2 Mid Buoy Dock
			{X: 100 * 8, Y: 22*8 - 14}, // #3 Zone 3.3 Boat-slip entry
			{X: 110 * 8, Y: 18*8 - 14}, // #4 Zone 3.3 Upper deck
			{X: 149 * 8, Y: 19*8 - 14}, // #5 Zone 3.4 Lighthouse quay
			{X: 164 * 8, Y: 22*8 - 14}, // #6 Zone 3.4 Lower safety pier
			{X: 192 * 8, Y: 20*8 - 14}, // #7 Zone 3.5 Barge 1
			{X: 233 * 8, Y: 21*8 - 14}, // #8 Zone 3.5 Pre-boss gangplank
		},

		// 12 Enemies (exact maxEnemies = 12) across all 4 Stage 3 harbor types:
		// Z3.1: 2, Z3.2: 2, Z3.3: 3, Z3.4: 2, Z3.5: 3
		Enemies: []EnemySpec{
			// Zone 3.1 (2): Purr Wave flip tutorial Shell-Snorer + Zippy Bee
			{Kind: "enemyShellSnorer", X: 28 * 8, Y: 21 * 8, PatrolHalf: 44},
			{Kind: "enemyZippyBee", X: 39 * 8, Y: 15 * 8, PatrolHalf: 32},

			// Zone 3.2 (2): Ferry Zippy Bee + first Gear-Hopper encounter
			{Kind: "enemyZippyBee", X: 59 * 8, Y: 15 * 8, PatrolHalf: 40},
			{Kind: "enemyGearHopper", X: 89 * 8, Y: 20 * 8, PatrolHalf: 16},

			// Zone 3.3 (3): Upper deck Shell-Snorer, Gear-Hopper, east Snooze-Turret
			{Kind: "enemyShellSnorer", X: 110 * 8, Y: 18 * 8, PatrolHalf: 44},
			{Kind: "enemyGearHopper", X: 121 * 8, Y: 18 * 8, PatrolHalf: 24},
			{Kind: "enemySnoozeTurret", X: 138 * 8, Y: 18 * 8, PatrolHalf: 0},

			// Zone 3.4 (2): Lower pier Gear-Hopper + Warehouse roof Snooze-Turret
			{Kind: "enemyGearHopper", X: 168 * 8, Y: 22 * 8, PatrolHalf: 24},
			{Kind: "enemySnoozeTurret", X: 182 * 8, Y: 16 * 8, PatrolHalf: 0},

			// Zone 3.5 (3): Barge 1 Shell-Snorer, Turret Tower Snooze-Turret, Barge 2 Gear-Hopper
			{Kind: "enemyShellSnorer", X: 198 * 8, Y: 20 * 8, PatrolHalf: 40},
			{Kind: "enemySnoozeTurret", X: 206 * 8, Y: 16 * 8, PatrolHalf: 0},
			{Kind: "enemyGearHopper", X: 223 * 8, Y: 20 * 8, PatrolHalf: 44},
		},

		// 9 Gizmos (<= 16 cap)
		Gizmos: []GizmoSpec{
			// Zone 3.2 (2): Horizontal Cloud Ferries #1 (c52..64, r20) & #2 (c73..84, r18)
			{Kind: "gizmoMovingPlat", ID: 0, Mode: 0, X: 52 * 8, Y: 20 * 8, RangePx: 56},
			{Kind: "gizmoMovingPlat", ID: 0, Mode: 0, X: 73 * 8, Y: 18 * 8, RangePx: 48},

			// Zone 3.3 (4): Dual Bell Switches (Upper & Tunnel), Harbor Gate (id=1), Exit Bounce Cloud
			{Kind: "gizmoBellSwitch", ID: 1, Mode: 0, X: 118 * 8, Y: 14 * 8, RangePx: 0},
			{Kind: "gizmoBellSwitch", ID: 1, Mode: 0, X: 122 * 8, Y: 20 * 8, RangePx: 0},
			{Kind: "gizmoSlumberGate", ID: 1, Mode: 0, X: 126 * 8, Y: 12 * 8, RangePx: 48},
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 131 * 8, Y: 20 * 8, RangePx: 0},

			// Zone 3.4 (3): Checkpoint Shrine (centered c144 on r19), Vertical Ferry #3 (r21<->r14), Bounce Cloud
			{Kind: "gizmoCheckpoint", ID: 0, Mode: 0, X: 142 * 8, Y: 15 * 8, RangePx: 0},
			{Kind: "gizmoMovingPlat", ID: 0, Mode: 1, X: 155 * 8, Y: 21 * 8, RangePx: 56},
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 173 * 8, Y: 20 * 8, RangePx: 0},
		},
	}
}
