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
	registerStage(0, buildStage1)
}

func buildStage1() StageSpec {
	return StageSpec{
		Index:          0,
		Name:           "SUNLIT SKY MEADOW",
		ChimeName:      "MEADOW STAR CHIME",
		SongConst:      "songStage1",
		BossSongConst:  "songBoss",
		WidthTiles:     240,
		SpawnX:         36,
		SpawnY:         168,
		CheckpointX:    992,
		CheckpointY:    152,
		ShoyuX:         824,
		ShoyuY:         144,
		SophieX:        1336,
		SophieY:        160,
		ArenaStartCol:  200,
		ArenaLockCol:   203,
		BossConst:      "bossKingGrumble",
		ClimaxBellsReq: 0,
		ChimeX:         1760,
		ChimeY:         152,
		DispenserX:     1632,
		DispenserY:     162,
		ExpectedStars:  20,
		ExpectedFood:   2,
		ExpectedBalls:  6,

		// Preserve the beloved 6-band Stage 1 Plane B parallax (sky clouds,
		// cloud sea, distant hills, and flowing sunlit river bands).
		ParallaxBands: []ParallaxBandSpec{
			{StartRow: 0, EndRow: 12, UseCam: true, CamShift: 2, AutoLeft: true, AutoShift: 3},
			{StartRow: 12, EndRow: 16, UseCam: true, CamShift: 2},
			{StartRow: 16, EndRow: 22, UseCam: true, CamShift: 1},
			{StartRow: 22, EndRow: 24, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 3},
			{StartRow: 24, EndRow: 26, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 4},
			{StartRow: 26, EndRow: 28, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 3},
		},

		GroundSpans: []GroundSpan{
			// Zone 1.1: Opening Meadow (c0..39, r22)
			{C0: 0, C1: 39, TopRow: 22},

			// Zone 1.2: Flower Bridge & River (West bank, central island, East bank)
			{C0: 40, C1: 46, TopRow: 22},
			{C0: 56, C1: 63, TopRow: 20},
			{C0: 74, C1: 79, TopRow: 22},

			// Zone 1.3: Shoyu's Terrace & First Cat-Tunnel
			// Continuous r22 entry under c88..93 one-way step so Pure Cat enters
			// Cat-Tunnel 1A (c94..111) smoothly, plus a 4-tile open exit pocket
			// (c112..115, r22) stepping 2 tiles up onto c116..119, r20.
			{C0: 80, C1: 93, TopRow: 22},
			{C0: 112, C1: 115, TopRow: 22},
			{C0: 116, C1: 119, TopRow: 20},

			// Zone 1.4: Checkpoint Lantern Shrine & Bounce Cloud Terrace
			{C0: 120, C1: 129, TopRow: 20},
			{C0: 138, C1: 143, TopRow: 20}, // River canyon safety island
			{C0: 151, C1: 159, TopRow: 17}, // East cliff

			// Zone 1.5: Sophie's Garden & Bell-Switch Gate
			{C0: 160, C1: 176, TopRow: 20},
			{C0: 177, C1: 199, TopRow: 22},

			// Zone 1.6: King Grumblepuff Boss Arena (continuous solid floor, no pits)
			{C0: 200, C1: 239, TopRow: 22},
		},

		CatTunnels: []CatTunnel{
			// Zone 1.3: Cat-Tunnel 1A (exact 3-tile Pure Cat corridor r19..21,
			// walkable solid ceiling at r18 forming Shoyu's Terrace)
			{C0: 94, C1: 111, FloorRow: 22, CeilingThickness: 1, FillFloor: true},

			// Zone 1.5: Pure-Cat alcove beneath Bell-Switch approach (r19..21 open, r18 ceiling)
			{C0: 186, C1: 190, FloorRow: 22, CeilingThickness: 1, FillFloor: true},
		},

		LedgeSpans: []LedgeSpan{
			// Zone 1.1: Flower cloud ledge (4-tile step from r22)
			{C0: 18, C1: 25, Row: 18},

			// Zone 1.2: Cloud perch above river island (5-tile step from r20)
			{C0: 58, C1: 61, Row: 15},

			// Zone 1.3: Step-up ledge to Shoyu's Terrace + Pure Cat 7-tile secret cloud
			{C0: 88, C1: 93, Row: 19},
			{C0: 100, C1: 107, Row: 11},

			// Zone 1.4: High bounce-cloud terrace above canyon island
			{C0: 137, C1: 144, Row: 14},

			// Zone 1.5: Gazebo perch for Bell Switch reach
			{C0: 179, C1: 183, Row: 17},

			// Zone 1.6: Symmetrical boss arena cloud perches (5-tile step from r22)
			{C0: 206, C1: 212, Row: 17},
			{C0: 227, C1: 233, Row: 17},
		},

		BridgeSpans: []BridgeSpan{
			// Zone 1.2: Wooden flower-bridge piers spanning open Plane B river
			{C0: 47, C1: 51, Row: 20},
			{C0: 69, C1: 73, Row: 20},
		},

		Props: []PropPlacement{
			// Zone 1.1: Cozy opening meadow flowers, bushes & wooden fences
			{Kind: "fence", Col: 1, GroundRow: 22, Span: 4},
			{Kind: "flowers", Col: 6, GroundRow: 22, Span: 4},
			{Kind: "bush", Col: 12, GroundRow: 22},
			{Kind: "flowers", Col: 15, GroundRow: 22, Span: 4},
			{Kind: "flowers", Col: 20, GroundRow: 18, Span: 4},
			{Kind: "bush", Col: 26, GroundRow: 22},
			{Kind: "fence", Col: 30, GroundRow: 22, Span: 6},
			{Kind: "flowers", Col: 37, GroundRow: 22, Span: 2},

			// Zone 1.2: Riverbanks & island greenery
			{Kind: "fence", Col: 41, GroundRow: 22, Span: 4},
			{Kind: "flowers", Col: 45, GroundRow: 22, Span: 2},
			{Kind: "flowers", Col: 56, GroundRow: 20, Span: 4},
			{Kind: "bush", Col: 61, GroundRow: 20},
			{Kind: "flowers", Col: 75, GroundRow: 22, Span: 4},

			// Zone 1.3: Shoyu's Terrace & tunnel exit accents
			{Kind: "flowers", Col: 81, GroundRow: 22, Span: 4},
			{Kind: "bush", Col: 85, GroundRow: 22},
			{Kind: "flowers", Col: 95, GroundRow: 18, Span: 4},
			{Kind: "flowers", Col: 106, GroundRow: 18, Span: 4},
			{Kind: "bush", Col: 117, GroundRow: 20},

			// Zone 1.4: Checkpoint Lantern Shrine & canyon accents
			{Kind: "flowers", Col: 120, GroundRow: 20, Span: 2},
			{Kind: "shrine", Col: 122, GroundRow: 20},
			{Kind: "flowers", Col: 126, GroundRow: 20, Span: 3},
			{Kind: "flowers", Col: 139, GroundRow: 20, Span: 4},
			{Kind: "bush", Col: 152, GroundRow: 17},
			{Kind: "flowers", Col: 155, GroundRow: 17, Span: 4},

			// Zone 1.5: Sophie's Garden & pre-boss deck
			{Kind: "fence", Col: 161, GroundRow: 20, Span: 4},
			{Kind: "flowers", Col: 166, GroundRow: 20, Span: 4},
			{Kind: "bush", Col: 173, GroundRow: 20},
			{Kind: "flowers", Col: 180, GroundRow: 17, Span: 2},
			{Kind: "flowers", Col: 194, GroundRow: 22, Span: 4},

			// Zone 1.6: Festive Boss Arena framing & center Meadow Chime shrine
			{Kind: "flowers", Col: 201, GroundRow: 22, Span: 4},
			{Kind: "flowers", Col: 208, GroundRow: 17, Span: 3},
			{Kind: "flowers", Col: 214, GroundRow: 22, Span: 3},
			{Kind: "shrine", Col: 218, GroundRow: 22},
			{Kind: "flowers", Col: 223, GroundRow: 22, Span: 3},
			{Kind: "flowers", Col: 229, GroundRow: 17, Span: 3},
			{Kind: "bush", Col: 235, GroundRow: 22},
			{Kind: "flowers", Col: 237, GroundRow: 22, Span: 2},
		},

		// 20 Star Treats (IsFood=false) + 2 Food Bowls (IsFood=true) = 22 Treats.
		Treats: []TreatSpec{
			// Zone 1.1: 3 Stars (Star #1 at c9, r20 for immediate showcase collection)
			{X: 72, Y: 160, IsFood: false},
			{X: 160, Y: 128, IsFood: false},
			{X: 184, Y: 128, IsFood: false},

			// Zone 1.2: 4 Stars
			{X: 392, Y: 144, IsFood: false},
			{X: 464, Y: 104, IsFood: false},
			{X: 484, Y: 104, IsFood: false},
			{X: 568, Y: 144, IsFood: false},

			// Zone 1.3: 4 Stars (2 in tunnel, 1 on Pure-Cat secret cloud, 1 on exit) + 1 Food Bowl (in tunnel)
			{X: 792, Y: 160, IsFood: false},
			{X: 832, Y: 160, IsFood: false},
			{X: 864, Y: 160, IsFood: true},
			{X: 824, Y: 72, IsFood: false},
			{X: 920, Y: 144, IsFood: false},

			// Zone 1.4: 4 Stars
			{X: 1064, Y: 128, IsFood: false},
			{X: 1116, Y: 96, IsFood: false},
			{X: 1136, Y: 96, IsFood: false},
			{X: 1176, Y: 120, IsFood: false},

			// Zone 1.5: 5 Stars + 1 Food Bowl (pre-boss)
			{X: 1312, Y: 144, IsFood: false},
			{X: 1384, Y: 144, IsFood: false},
			{X: 1448, Y: 120, IsFood: false},
			{X: 1504, Y: 160, IsFood: false},
			{X: 1548, Y: 160, IsFood: true},
			{X: 1568, Y: 140, IsFood: false},
		},

		// 6 Paper Balls across Zones 1.1..1.5 (+ Boss Arena dispenser at 1632, 162).
		Balls: []BallSpec{
			{X: 184, Y: 162},  // Ball #1: Zone 1.1 (c23, r21 resting on r22, ahead of first Grumblepuff)
			{X: 456, Y: 146},  // Ball #2: Zone 1.2 (c57, resting on island r20)
			{X: 776, Y: 130},  // Ball #3: Zone 1.3 (c97, resting on Shoyu Terrace r18)
			{X: 1016, Y: 146}, // Ball #4: Zone 1.4 (c127, resting on Shrine terrace r20)
			{X: 1360, Y: 146}, // Ball #5: Zone 1.5 (c170, resting on Sophie's Garden r20)
			{X: 1572, Y: 162}, // Ball #6: Zone 1.5 (c196.5, resting on pre-boss deck r22)
		},

		// 11 Enemies (<= 12 cap; Grumblepuff & Zippy Bee only).
		Enemies: []EnemySpec{
			// Zone 1.1 (1)
			{Kind: "enemyGrumblepuff", X: 272, Y: 176, PatrolHalf: 28},

			// Zone 1.2 (2)
			{Kind: "enemyZippyBee", X: 464, Y: 136, PatrolHalf: 48},
			{Kind: "enemyGrumblepuff", X: 612, Y: 176, PatrolHalf: 16},

			// Zone 1.3 (2)
			{Kind: "enemyGrumblepuff", X: 676, Y: 176, PatrolHalf: 20},
			{Kind: "enemyZippyBee", X: 928, Y: 128, PatrolHalf: 28},

			// Zone 1.4 (3)
			{Kind: "enemyZippyBee", X: 1112, Y: 96, PatrolHalf: 32},
			{Kind: "enemyZippyBee", X: 1200, Y: 128, PatrolHalf: 32},
			{Kind: "enemyGrumblepuff", X: 1240, Y: 136, PatrolHalf: 24},

			// Zone 1.5 (3)
			{Kind: "enemyGrumblepuff", X: 1448, Y: 176, PatrolHalf: 28},
			{Kind: "enemyGrumblepuff", X: 1508, Y: 176, PatrolHalf: 18},
			{Kind: "enemyZippyBee", X: 1488, Y: 96, PatrolHalf: 32},
		},

		// 5 Interactive Gizmos (<= 16 cap).
		Gizmos: []GizmoSpec{
			// Zone 1.4: Checkpoint Lantern Shrine + 2 Bounce Clouds across river canyon
			{Kind: "gizmoCheckpoint", ID: 0, Mode: 0, X: 976, Y: 128, RangePx: 0},
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 1064, Y: 176, RangePx: 0},
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 1176, Y: 168, RangePx: 0},

			// Zone 1.5: Bell Switch (id=1) unlocks Slumber Gate (id=1, 48px height spanning r16..21)
			{Kind: "gizmoBellSwitch", ID: 1, Mode: 0, X: 1472, Y: 112, RangePx: 0},
			{Kind: "gizmoSlumberGate", ID: 1, Mode: 0, X: 1536, Y: 128, RangePx: 48},
		},
	}
}
