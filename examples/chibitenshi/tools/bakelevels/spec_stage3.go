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
		BossGateCol:    238,
		BossConst:      "bossTicktock",
		ClimaxBellsReq: 0,

		// 6-band dusk harbor parallax covering Plane B rows 0..28 contiguously:
		// twilight sky & lantern clouds above, distant masts & rolling cloud-sea below.
		ParallaxBands: []ParallaxBandSpec{
			{StartRow: 0, EndRow: 6, UseCam: true, CamShift: 3, AutoLeft: true, AutoShift: 4},
			{StartRow: 6, EndRow: 11, UseCam: true, CamShift: 3, AutoLeft: true, AutoShift: 3},
			{StartRow: 11, EndRow: 16, UseCam: true, CamShift: 2, AutoLeft: true, AutoShift: 4},
			{StartRow: 16, EndRow: 21, UseCam: true, CamShift: 2},
			{StartRow: 21, EndRow: 24, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 3},
			{StartRow: 24, EndRow: 28, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 4},
		},

		SpawnX:        36,
		SpawnY:        320, // Standing on r41 dusk timber pier (41*8 - 8 = 320)
		CheckpointX:   1152,
		CheckpointY:   296, // Standing on r38 lighthouse quay (38*8 - 8 = 296, matching gizmoCheckpoint 142*8+16, 34*8+24)
		ShoyuX:        -1,
		ShoyuY:        -1, // Stage 3 is Sophie-only
		SophieX:       149 * 8,
		SophieY:       38 * 8, // Act 2 Lighthouse Quay beside Checkpoint (r38)
		ShrineX:       116 * 8,
		ShrineY:       44 * 8, // Hidden inside Under-Dock Pure-Cat Cat-Tunnel (r44)
		ShrineUpgrade: "upgPounceLunge",
		ChimeX:        2080,
		ChimeY:        312, // c260, r39
		DispenserX:    1944,
		DispenserY:    322, // c243, resting on r42 (42*8 - 14 = 322)
		ExpectedStars: 25,
		ExpectedFood:  3,
		ExpectedBalls: 8,

		GroundSpans: []GroundSpan{
			// Act 1 (c0..87): Dusk Pier & Lantern Ferry Crossing
			{C0: 0, C1: 45, TopRow: 41},  // Dusk timber pier
			{C0: 46, C1: 49, TopRow: 41}, // West wharf
			{C0: 66, C1: 71, TopRow: 40}, // Mid Buoy Dock
			{C0: 84, C1: 87, TopRow: 40}, // East wharf

			// Act 2 (c88..185): Harbor Crane & Under-Dock Exploration
			{C0: 88, C1: 93, TopRow: 38},   // Upper deck west approach
			{C0: 94, C1: 99, TopRow: 44},   // Lower boat-slip entry
			{C0: 128, C1: 135, TopRow: 44}, // Lower boat-slip exit (Bounce Cloud lift)
			{C0: 136, C1: 139, TopRow: 38}, // Upper deck east bulkhead
			{C0: 140, C1: 155, TopRow: 38}, // Lighthouse Quay (Checkpoint & Sophie)
			{C0: 162, C1: 177, TopRow: 42}, // Lower safety pier
			{C0: 178, C1: 185, TopRow: 36}, // Warehouse roof

			// Act 3 (c186..239): Twin-Lantern Barges & Telegraphed Boss Approach Hallway
			{C0: 186, C1: 209, TopRow: 40}, // Barge 1
			{C0: 215, C1: 225, TopRow: 40}, // Barge 2 (5-tile gap c210..214)
			{C0: 226, C1: 239, TopRow: 42}, // Telegraphed Boss Approach Hallway (level r42)

			// Arena (c240..279): Captain Ticktock Flagship Deck — continuous solid row 42
			{C0: 240, C1: 279, TopRow: 42},
		},

		PillarBoxes: []PillarBox{
			// Act 2: Harbor Gatehouse lintel above Slumber Gate (c124..125, r34..39),
			// leaving High Sky Route open overhead (r14..24).
			{C0: 124, C1: 125, R0: 27, R1: 33},
		},

		CatTunnels: []CatTunnel{
			// Act 2: Under-Dock Secret Pure-Cat Cat-Tunnel — solid ceiling at r40 doubles as
			// Upper Deck main route, exact 3-tile Pure Cat passage on r41..43, solid floor r44..47.
			// Houses secret Star Treats, Food Bowl #1, Bell Switch #2, and Star Shrine (upgPounceLunge).
			{
				C0:               100,
				C1:               127,
				FloorRow:         44,
				CeilingThickness: 1,
				FillFloor:        true,
			},
		},

		LedgeSpans: []LedgeSpan{
			// Act 1: High rigging ledges (r28..35)
			{C0: 16, C1: 26, Row: 35}, // Dusk Pier overhead rigging
			{C0: 29, C1: 38, Row: 29}, // High lantern mast perch
			{C0: 66, C1: 71, Row: 33}, // Mid Buoy crow's nest
			{C0: 74, C1: 81, Row: 28}, // Upper rigging spar above Ferry #2

			// Act 2: High Sky Route — Harbor Crane Gantries (r16..24, rewards Angel Flight)
			{C0: 96, C1: 105, Row: 23},  // West Crane Gantry
			{C0: 111, C1: 120, Row: 19}, // Central Harbor Crane Boom
			{C0: 126, C1: 136, Row: 16}, // High Lantern Loft above Gatehouse
			{C0: 142, C1: 151, Row: 20}, // Lighthouse Sky-Spar
			{C0: 164, C1: 174, Row: 18}, // East Crane Apex Gantry (Vertical Ferry #3 top)
			{C0: 177, C1: 184, Row: 24}, // Warehouse High Rigging

			// Act 2: Mid Crane Beam
			{C0: 164, C1: 173, Row: 34}, // Crane beam linking Vertical Ferry #3 to Warehouse roof

			// Act 3: Twin-Lantern Barges & Turret Tower
			{C0: 194, C1: 200, Row: 34}, // Barge 1 mid-mast perch
			{C0: 203, C1: 208, Row: 30}, // Barge 1 Turret Tower top
			{C0: 217, C1: 223, Row: 34}, // Barge 2 lantern spar

			// Captain Ticktock Arena ship rigging perches
			{C0: 245, C1: 251, Row: 37}, // West Yard
			{C0: 257, C1: 263, Row: 34}, // Center Crow's Nest
			{C0: 269, C1: 275, Row: 37}, // East Yard
		},

		BridgeSpans: []BridgeSpan{
			// Act 2: Upper deck timber catwalk spanning inner half of boat-slip
			// (leaves 3-tile hatch c94..96 to drop cleanly into Under-Dock Cat-Tunnel).
			{C0: 97, C1: 99, Row: 38},
		},

		Props: []PropPlacement{
			// Act 1: Dusk Pier & Wharves (with frontal priority beams, railings, and gantry pillars)
			{Kind: "fence", Col: 1, GroundRow: 41, Span: 4},
			{Kind: "fg_beam", Col: 6, GroundRow: 41, Span: 8, Height: 7, Prio: true},
			{Kind: "flowers", Col: 8, GroundRow: 41, Span: 2},
			{Kind: "bush", Col: 15, GroundRow: 41},
			{Kind: "fence", Col: 18, GroundRow: 41, Span: 6, Prio: true},
			{Kind: "fence", Col: 33, GroundRow: 41, Span: 4},
			{Kind: "flowers", Col: 42, GroundRow: 41, Span: 2},
			{Kind: "fg_pillar", Col: 47, GroundRow: 41, Height: 6, Prio: true},
			{Kind: "flowers", Col: 69, GroundRow: 40, Span: 2},
			{Kind: "fg_pillar", Col: 85, GroundRow: 40, Height: 6, Prio: true},

			// Act 2: Upper Deck, Under-Dock Shrine, Lighthouse Quay & Crane Basin
			{Kind: "fence", Col: 88, GroundRow: 38, Span: 2},
			{Kind: "fg_beam", Col: 102, GroundRow: 40, Span: 8, Height: 6, Prio: true},
			{Kind: "flowers", Col: 103, GroundRow: 40, Span: 2},
			{Kind: "shrine", Col: 114, GroundRow: 44},
			{Kind: "fence", Col: 126, GroundRow: 40, Span: 2},
			{Kind: "fence", Col: 140, GroundRow: 38, Span: 2},
			{Kind: "fence", Col: 146, GroundRow: 38, Span: 6, Prio: true},
			{Kind: "flowers", Col: 153, GroundRow: 38, Span: 2},
			{Kind: "fg_pillar", Col: 162, GroundRow: 42, Height: 7, Prio: true},
			{Kind: "fence", Col: 183, GroundRow: 36, Span: 2},

			// Act 3: Twin-Lantern Barges & Telegraphed Boss Approach Hallway
			{Kind: "fence", Col: 187, GroundRow: 40, Span: 4},
			{Kind: "fg_beam", Col: 190, GroundRow: 40, Span: 8, Height: 6, Prio: true},
			{Kind: "flowers", Col: 201, GroundRow: 40, Span: 2},
			{Kind: "bush", Col: 216, GroundRow: 40},
			{Kind: "fg_beam", Col: 227, GroundRow: 42, Span: 8, Height: 7, Prio: true},
			{Kind: "fg_arch", Col: 238, GroundRow: 42, Span: 4, Height: 6, Prio: true},

			// Captain Ticktock Arena flagship deck rails
			{Kind: "fence", Col: 241, GroundRow: 42, Span: 2},
			{Kind: "fence", Col: 277, GroundRow: 42, Span: 2},
		},

		// 25 Star Treats + 3 Food Bowls = 28 TreatSpecs (<= 36 cap)
		Treats: []TreatSpec{
			// Act 1: 7 Stars (pier, rigging ledges, ferry crossing)
			{X: 10 * 8, Y: 39 * 8, IsFood: false},
			{X: 20 * 8, Y: 33 * 8, IsFood: false},
			{X: 33 * 8, Y: 27 * 8, IsFood: false},
			{X: 57 * 8, Y: 37 * 8, IsFood: false},
			{X: 68 * 8, Y: 31 * 8, IsFood: false},
			{X: 77 * 8, Y: 26 * 8, IsFood: false},
			{X: 86 * 8, Y: 38 * 8, IsFood: false},

			// Act 2 High Sky Route: 6 Stars (Harbor Crane Gantries r14..24)
			{X: 100 * 8, Y: 21 * 8, IsFood: false},
			{X: 115 * 8, Y: 17 * 8, IsFood: false},
			{X: 129 * 8, Y: 14 * 8, IsFood: false},
			{X: 133 * 8, Y: 14 * 8, IsFood: false},
			{X: 146 * 8, Y: 18 * 8, IsFood: false},
			{X: 169 * 8, Y: 16 * 8, IsFood: false},

			// Act 2 Mid Main & Low Tunnel Routes: 6 Stars + 2 Food Bowls
			{X: 104 * 8, Y: 42 * 8, IsFood: false}, // Under-Dock Cat-Tunnel west
			{X: 110 * 8, Y: 42 * 8, IsFood: false}, // Under-Dock Cat-Tunnel mid
			{X: 106 * 8, Y: 37 * 8, IsFood: false}, // Upper deck west
			{X: 113 * 8, Y: 37 * 8, IsFood: false}, // Upper deck mid
			{X: 133 * 8, Y: 36 * 8, IsFood: false}, // Above Bounce Cloud exit
			{X: 168 * 8, Y: 32 * 8, IsFood: false}, // Mid Crane beam
			{X: 125 * 8, Y: 42 * 8, IsFood: true},  // Food Bowl #1 in Under-Dock Cat-Tunnel (resting on r44)
			{X: 166 * 8, Y: 40 * 8, IsFood: true},  // Food Bowl #2 on lower safety pier (resting on r42)

			// Act 3: 6 Stars + 1 Food Bowl (Twin-Lantern Barges & Boss Approach Hallway)
			{X: 181 * 8, Y: 22 * 8, IsFood: false},   // Warehouse High Rigging
			{X: 197 * 8, Y: 32 * 8, IsFood: false},   // Barge 1 mid-mast perch
			{X: 205 * 8, Y: 28 * 8, IsFood: false},   // Barge 1 Turret Tower top
			{X: 212 * 8, Y: 37 * 8, IsFood: false},   // Barge 1->2 5-tile gap arc
			{X: 220 * 8, Y: 32 * 8, IsFood: false},   // Barge 2 lantern spar
			{X: 236 * 8, Y: 39 * 8, IsFood: false},   // Boss Approach Hallway
			{X: 233 * 8, Y: 42*8 - 16, IsFood: true}, // Food Bowl #3 in Boss Approach Hallway (resting on r42)
		},

		// 8 Paper Balls (<= 10 cap), resting flush on walkable surfaces (floorRow*8 - 14)
		Balls: []BallSpec{
			{X: 14 * 8, Y: 41*8 - 14},  // #1 Act 1 Dusk Pier
			{X: 68 * 8, Y: 40*8 - 14},  // #2 Act 1 Mid Buoy Dock
			{X: 96 * 8, Y: 44*8 - 14},  // #3 Act 2 Boat-slip entry
			{X: 109 * 8, Y: 40*8 - 14}, // #4 Act 2 Upper deck
			{X: 153 * 8, Y: 38*8 - 14}, // #5 Act 2 Lighthouse Quay
			{X: 163 * 8, Y: 42*8 - 14}, // #6 Act 2 Lower safety pier
			{X: 191 * 8, Y: 40*8 - 14}, // #7 Act 3 Barge 1
			{X: 229 * 8, Y: 42*8 - 14}, // #8 Act 3 Boss Approach Hallway
		},

		// 12 Enemies (exact maxEnemies = 12) across all 4 Stage 3 harbor types:
		// Act 1: 3, Act 2: 6, Act 3: 3
		Enemies: []EnemySpec{
			// Act 1 (3): Dusk Pier Shell-Snorer + two Ferry Zippy Bees
			{Kind: "enemyShellSnorer", X: 28 * 8, Y: 41 * 8, PatrolHalf: 44},
			{Kind: "enemyZippyBee", X: 40 * 8, Y: 35 * 8, PatrolHalf: 32},
			{Kind: "enemyZippyBee", X: 60 * 8, Y: 34 * 8, PatrolHalf: 36},

			// Act 2 (6): West Gear-Hopper, Upper Deck Shell-Snorer & Gear-Hopper,
			// High Sky Zippy Bee, Lower Pier Gear-Hopper, Warehouse Roof Snooze-Turret
			{Kind: "enemyGearHopper", X: 90 * 8, Y: 38 * 8, PatrolHalf: 12},
			{Kind: "enemyShellSnorer", X: 109 * 8, Y: 40 * 8, PatrolHalf: 40},
			{Kind: "enemyGearHopper", X: 120 * 8, Y: 40 * 8, PatrolHalf: 16},
			{Kind: "enemyZippyBee", X: 138 * 8, Y: 18 * 8, PatrolHalf: 32},
			{Kind: "enemyGearHopper", X: 169 * 8, Y: 42 * 8, PatrolHalf: 24},
			{Kind: "enemySnoozeTurret", X: 182 * 8, Y: 36 * 8, PatrolHalf: 0},

			// Act 3 (3): Barge 1 Shell-Snorer, Turret Tower Snooze-Turret, Barge 2 Gear-Hopper
			{Kind: "enemyShellSnorer", X: 198 * 8, Y: 40 * 8, PatrolHalf: 40},
			{Kind: "enemySnoozeTurret", X: 206 * 8, Y: 30 * 8, PatrolHalf: 0},
			{Kind: "enemyGearHopper", X: 220 * 8, Y: 40 * 8, PatrolHalf: 28},
		},

		// 10 Gizmos (<= 16 cap)
		Gizmos: []GizmoSpec{
			// Act 1 (2): Horizontal Lantern Ferries #1 (c51..65, r40) & #2 (c73..83, r38)
			{Kind: "gizmoMovingPlat", ID: 0, Mode: 0, X: 51 * 8, Y: 40 * 8, RangePx: 72},
			{Kind: "gizmoMovingPlat", ID: 0, Mode: 0, X: 73 * 8, Y: 38 * 8, RangePx: 40},

			// Act 2 (8): Sky Route Updraft, Dual Bell Switches & Harbor Gate (id=1),
			// Exit Bounce Cloud, Lighthouse Quay Checkpoint, Vertical Ferry #3 (r40<->r22), Lower Pier Bounce Cloud
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 0, X: 90 * 8, Y: 37 * 8, RangePx: 120},
			{Kind: "gizmoBellSwitch", ID: 1, Mode: 0, X: 116 * 8, Y: 36 * 8, RangePx: 0},
			{Kind: "gizmoBellSwitch", ID: 1, Mode: 0, X: 121 * 8, Y: 42 * 8, RangePx: 0},
			{Kind: "gizmoSlumberGate", ID: 1, Mode: 0, X: 124 * 8, Y: 34 * 8, RangePx: 48},
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 130 * 8, Y: 42 * 8, RangePx: 0},
			{Kind: "gizmoCheckpoint", ID: 0, Mode: 0, X: 142 * 8, Y: 34 * 8, RangePx: 0},
			{Kind: "gizmoMovingPlat", ID: 0, Mode: 1, X: 156 * 8, Y: 40 * 8, RangePx: 144},
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 173 * 8, Y: 40 * 8, RangePx: 0},
		},
	}
}
