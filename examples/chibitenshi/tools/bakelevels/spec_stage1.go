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
		SpawnY:         328,
		CheckpointX:    960,
		CheckpointY:    296,
		ShoyuX:         776,
		ShoyuY:         304,
		SophieX:        -1,
		SophieY:        -1,
		ShrineX:        864,
		ShrineY:        160,
		ShrineUpgrade:  "upgStarClaws",
		ArenaStartCol:  200,
		ArenaLockCol:   203,
		BossGateCol:    198,
		BossConst:      "bossKingGrumble",
		ClimaxBellsReq: 0,
		ChimeX:         1760,
		ChimeY:         312,
		DispenserX:     1632,
		DispenserY:     322,
		ExpectedStars:  20,
		ExpectedFood:   2,
		ExpectedBalls:  6,

		// 6 contiguous Plane B parallax bands covering rows 0..28,
		// with animated sunlit river water bands on rows 21..28.
		ParallaxBands: []ParallaxBandSpec{
			{StartRow: 0, EndRow: 6, UseCam: true, CamShift: 3, AutoLeft: true, AutoShift: 3},
			{StartRow: 6, EndRow: 11, UseCam: true, CamShift: 2, AutoLeft: true, AutoShift: 4},
			{StartRow: 11, EndRow: 16, UseCam: true, CamShift: 2},
			{StartRow: 16, EndRow: 21, UseCam: true, CamShift: 1},
			{StartRow: 21, EndRow: 24, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 3},
			{StartRow: 24, EndRow: 28, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 4},
		},

		GroundSpans: []GroundSpan{
			// Act 1 (c0..79): Opening Sunlit Meadow with gentle elevation rise
			{C0: 0, C1: 23, TopRow: 42},
			{C0: 24, C1: 33, TopRow: 40},
			{C0: 34, C1: 43, TopRow: 38},

			// Act 1 (c44..79): River Central Island & East Bank
			{C0: 55, C1: 63, TopRow: 36},
			{C0: 74, C1: 79, TopRow: 38},

			// Act 2 (c80..155): Low Tunnel entry/pockets + East Mid Terrace & Ridge
			{C0: 80, C1: 87, TopRow: 42},
			{C0: 106, C1: 113, TopRow: 42},
			{C0: 128, C1: 133, TopRow: 42},
			{C0: 134, C1: 141, TopRow: 38},
			{C0: 150, C1: 155, TopRow: 34},

			// Act 3 (c156..199): Canyon Mesa, Bell-Switch Plateau & Boss Approach Hallway
			{C0: 164, C1: 171, TopRow: 36},
			{C0: 176, C1: 185, TopRow: 38},
			{C0: 186, C1: 199, TopRow: 42},

			// Boss Arena (c200..239): King Grumblepuff Meadow Arena (continuous solid floor at r42)
			{C0: 200, C1: 239, TopRow: 42},
		},

		CatTunnels: []CatTunnel{
			// Act 2 Low Route: Cat-Tunnel 1A (3-tile Pure Cat corridor r39..41,
			// solid r38 ceiling forming Shoyu's Terrace)
			{C0: 88, C1: 105, FloorRow: 42, CeilingThickness: 1, FillFloor: true},

			// Act 2 Low Route: Cat-Tunnel 1B (3-tile Pure Cat corridor r39..41,
			// solid r38 ceiling forming Checkpoint Lantern Shrine Terrace; holds Food Bowl #1)
			{C0: 114, C1: 127, FloorRow: 42, CeilingThickness: 1, FillFloor: true},
		},

		LedgeSpans: []LedgeSpan{
			// Act 1: Intro cloud ledges climbing up to r30 + island cloud perch
			{C0: 14, C1: 20, Row: 37},
			{C0: 23, C1: 29, Row: 33},
			{C0: 31, C1: 38, Row: 30},
			{C0: 56, C1: 62, Row: 31},

			// Act 2: Mid Route stepping ledges connecting Shoyu's Terrace & Checkpoint
			{C0: 82, C1: 86, Row: 38},
			{C0: 108, C1: 112, Row: 38},

			// Act 2: High Sky Route (r18..28) leading to hidden Star Shrine (upgStarClaws) at c103..112, r20
			{C0: 84, C1: 90, Row: 28},
			{C0: 93, C1: 100, Row: 24},
			{C0: 103, C1: 112, Row: 20},
			{C0: 116, C1: 123, Row: 18},
			{C0: 127, C1: 134, Row: 22},
			{C0: 138, C1: 145, Row: 26},

			// Act 3: Canyon clouds & Bell-Switch Gazebo perch
			{C0: 158, C1: 162, Row: 31},
			{C0: 165, C1: 170, Row: 31},
			{C0: 177, C1: 181, Row: 33},

			// Boss Arena: Symmetrical perches at row 37
			{C0: 206, C1: 212, Row: 37},
			{C0: 227, C1: 233, Row: 37},
		},

		BridgeSpans: []BridgeSpan{
			// Act 1: Wooden Flower Bridges spanning open Plane B river
			{C0: 46, C1: 52, Row: 38},
			{C0: 66, C1: 71, Row: 38},
		},

		Props: []PropPlacement{
			// Act 1: Opening Sunlit Meadow & Flower Bridges
			{Kind: "fence", Col: 1, GroundRow: 42, Span: 4},
			{Kind: "flowers", Col: 8, GroundRow: 42, Span: 4, Prio: true},
			{Kind: "bush", Col: 13, GroundRow: 42},
			{Kind: "fg_arch", Col: 18, GroundRow: 42, Span: 4, Height: 5, Prio: true},
			{Kind: "flowers", Col: 25, GroundRow: 40, Span: 4},
			{Kind: "fence", Col: 30, GroundRow: 40, Span: 3},
			{Kind: "bush", Col: 36, GroundRow: 38, Prio: true},
			{Kind: "flowers", Col: 39, GroundRow: 38, Span: 4},
			{Kind: "fence", Col: 57, GroundRow: 36, Span: 4, Prio: true},
			{Kind: "bush", Col: 61, GroundRow: 36},
			{Kind: "flowers", Col: 75, GroundRow: 38, Span: 4},

			// Act 2: Shoyu's Terrace, Checkpoint Shrine & Hidden Star Shrine Alcove
			{Kind: "flowers", Col: 81, GroundRow: 42, Span: 4},
			{Kind: "fg_arch", Col: 92, GroundRow: 38, Span: 4, Height: 5, Prio: true},
			{Kind: "flowers", Col: 101, GroundRow: 38, Span: 4, Prio: true},
			{Kind: "shrine", Col: 106, GroundRow: 20},
			{Kind: "flowers", Col: 114, GroundRow: 38, Span: 3},
			{Kind: "shrine", Col: 118, GroundRow: 38},
			{Kind: "flowers", Col: 123, GroundRow: 38, Span: 3},
			{Kind: "bush", Col: 136, GroundRow: 38, Prio: true},
			{Kind: "flowers", Col: 151, GroundRow: 34, Span: 4},

			// Act 3: Canyon Mesa, Bell-Switch Plateau & Telegraphed Boss Approach Hallway
			{Kind: "fg_pillar", Col: 166, GroundRow: 36, Height: 6, Prio: true},
			{Kind: "flowers", Col: 168, GroundRow: 36, Span: 3},
			{Kind: "fence", Col: 177, GroundRow: 38, Span: 4},
			{Kind: "flowers", Col: 188, GroundRow: 42, Span: 4, Prio: true},
			{Kind: "fg_arch", Col: 198, GroundRow: 42, Span: 4, Height: 6, Prio: true},

			// Boss Arena: Festive Meadow Chime Shrine & Symmetrical Framing
			{Kind: "flowers", Col: 202, GroundRow: 42, Span: 3},
			{Kind: "flowers", Col: 208, GroundRow: 37, Span: 3},
			{Kind: "flowers", Col: 214, GroundRow: 42, Span: 3},
			{Kind: "shrine", Col: 218, GroundRow: 42},
			{Kind: "flowers", Col: 223, GroundRow: 42, Span: 3},
			{Kind: "flowers", Col: 229, GroundRow: 37, Span: 3},
			{Kind: "bush", Col: 235, GroundRow: 42},
			{Kind: "flowers", Col: 237, GroundRow: 42, Span: 2},
		},

		// 20 Star Treats (IsFood=false) + 2 Food Bowls (IsFood=true) = 22 Treats.
		Treats: []TreatSpec{
			// Act 1 (6 Stars)
			{X: 72, Y: 320, IsFood: false},
			{X: 136, Y: 280, IsFood: false},
			{X: 208, Y: 248, IsFood: false},
			{X: 272, Y: 224, IsFood: false},
			{X: 392, Y: 288, IsFood: false},
			{X: 472, Y: 232, IsFood: false},

			// Act 2 High Sky Route (5 Stars)
			{X: 696, Y: 208, IsFood: false},
			{X: 768, Y: 176, IsFood: false},
			{X: 952, Y: 128, IsFood: false},
			{X: 1040, Y: 160, IsFood: false},
			{X: 1128, Y: 192, IsFood: false},

			// Act 2 Low Cat-Tunnel Route & Mid Route (4 Stars + Food Bowl #1)
			{X: 728, Y: 320, IsFood: false},
			{X: 800, Y: 320, IsFood: false},
			{X: 936, Y: 320, IsFood: false},
			{X: 984, Y: 320, IsFood: true},
			{X: 1096, Y: 288, IsFood: false},

			// Act 3 Canyon, Bell-Switch & Boss Approach (5 Stars + Food Bowl #2)
			{X: 1216, Y: 256, IsFood: false},
			{X: 1280, Y: 232, IsFood: false},
			{X: 1336, Y: 232, IsFood: false},
			{X: 1416, Y: 248, IsFood: false},
			{X: 1496, Y: 304, IsFood: false},
			{X: 1528, Y: 320, IsFood: true},
		},

		// 6 Paper Balls across Acts 1..3 (+ Boss Arena dispenser at 1632, 322).
		Balls: []BallSpec{
			{X: 160, Y: 322},  // Ball #1: Act 1 Opening Meadow (r42)
			{X: 456, Y: 274},  // Ball #2: Act 1 Central River Island (r36)
			{X: 728, Y: 290},  // Ball #3: Act 2 Shoyu's Terrace west (r38)
			{X: 1000, Y: 290}, // Ball #4: Act 2 Checkpoint Terrace east (r38)
			{X: 1328, Y: 274}, // Ball #5: Act 3 Canyon Mesa (r36)
			{X: 1560, Y: 322}, // Ball #6: Act 3 Boss Approach Hallway (r42)
		},

		// 11 Enemies (<= 12 cap; enemyGrumblepuff & enemyZippyBee only).
		Enemies: []EnemySpec{
			// Act 1 (3)
			{Kind: "enemyGrumblepuff", X: 224, Y: 320, PatrolHalf: 24},
			{Kind: "enemyZippyBee", X: 464, Y: 256, PatrolHalf: 40},
			{Kind: "enemyGrumblepuff", X: 616, Y: 304, PatrolHalf: 16},

			// Act 2 (5)
			{Kind: "enemyGrumblepuff", X: 672, Y: 336, PatrolHalf: 20},
			{Kind: "enemyZippyBee", X: 824, Y: 216, PatrolHalf: 32},
			{Kind: "enemyZippyBee", X: 960, Y: 112, PatrolHalf: 32},
			{Kind: "enemyGrumblepuff", X: 1104, Y: 304, PatrolHalf: 20},
			{Kind: "enemyZippyBee", X: 1168, Y: 240, PatrolHalf: 32},

			// Act 3 (3)
			{Kind: "enemyGrumblepuff", X: 1344, Y: 288, PatrolHalf: 20},
			{Kind: "enemyGrumblepuff", X: 1440, Y: 304, PatrolHalf: 24},
			{Kind: "enemyZippyBee", X: 1456, Y: 232, PatrolHalf: 24},
		},

		// 6 Interactive Gizmos (<= 16 cap).
		Gizmos: []GizmoSpec{
			// Act 2: High Sky Route Bounce Cloud, Checkpoint Lantern Shrine & Canyon Bounce Cloud
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 640, Y: 288, RangePx: 0},
			{Kind: "gizmoCheckpoint", ID: 0, Mode: 0, X: 944, Y: 272, RangePx: 0},
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 1152, Y: 280, RangePx: 0},

			// Act 3: Canyon Safety Bounce Cloud + Bell-Switch / Slumber Gate Puzzle
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 1272, Y: 304, RangePx: 0},
			{Kind: "gizmoBellSwitch", ID: 1, Mode: 0, X: 1440, Y: 248, RangePx: 0},
			{Kind: "gizmoSlumberGate", ID: 1, Mode: 0, X: 1472, Y: 256, RangePx: 48},
		},
	}
}
