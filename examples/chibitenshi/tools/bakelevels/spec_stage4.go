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
	registerStage(3, buildStage4)
}

func buildStage4() StageSpec {
	return StageSpec{
		Index:          3,
		Name:           "CRYSTAL AURORA CAVERNS",
		ChimeName:      "AURORA STAR CHIME",
		SongConst:      "songStage4",
		BossSongConst:  "songNone",
		WidthTiles:     300,
		SpawnX:         36,
		SpawnY:         160,
		CheckpointX:    1232, // c154 * 8
		CheckpointY:    136,  // r18 * 8 - 8 (body center Y standing on r18, matching gizmoCheckpoint 112+24)
		ShoyuX:         848,  // Zone 4.3 Upper Crystal Walkway r14 above Dual-Tier Crystal Vault
		ShoyuY:         112,
		SophieX:        140, // Zone 4.1 Crystal Step 1 r17
		SophieY:        136,
		ArenaStartCol:  260,
		ArenaLockCol:   263,
		BossConst:      "bossNone",
		ClimaxBellsReq: 2,
		ChimeX:         2240, // c280 * 8
		ChimeY:         152,  // r19 * 8
		DispenserX:     0,
		DispenserY:     0,
		ExpectedStars:  30,
		ExpectedFood:   3,
		ExpectedBalls:  8,

		// 6-band shimmering aurora crystal cavern parallax:
		// gentle counter-drifting aurora ribbons overhead, deep crystal spires mid-screen,
		// and glowing subterranean prism water ripples along the bottom.
		ParallaxBands: []ParallaxBandSpec{
			{StartRow: 0, EndRow: 6, UseCam: true, CamShift: 4, AutoRight: true, AutoShift: 3, AutoMask: 255},
			{StartRow: 6, EndRow: 10, UseCam: true, CamShift: 3, AutoLeft: true, AutoShift: 4, AutoMask: 255},
			{StartRow: 10, EndRow: 15, UseCam: true, CamShift: 3},
			{StartRow: 15, EndRow: 20, UseCam: true, CamShift: 2},
			{StartRow: 20, EndRow: 24, UseCam: true, CamShift: 1},
			{StartRow: 24, EndRow: 28, UseCam: true, CamShift: 1, AutoRight: true, AutoShift: 2, AutoMask: 255},
		},

		GroundSpans: []GroundSpan{
			// Zone 4.1: Aurora Rim (0..47)
			{C0: 0, C1: 47, TopRow: 21},

			// Zone 4.2: Prism Bridge & Perches (48..99)
			{C0: 48, C1: 51, TopRow: 21}, // West Ledge
			{C0: 64, C1: 69, TopRow: 19}, // Spire A
			{C0: 78, C1: 83, TopRow: 15}, // Spire B
			{C0: 94, C1: 99, TopRow: 18}, // East Rim

			// Zone 4.3: Dual-Tier Crystal Cat-Tunnel Maze (100..149)
			{C0: 100, C1: 113, TopRow: 21}, // Entry + West wall of Secret Vault 4B
			{C0: 114, C1: 134, TopRow: 25}, // Deep Secret Vault 4B solid floor (py=192, safe!)
			{C0: 135, C1: 149, TopRow: 21}, // East wall of Secret Vault 4B + Tunnel exit deck

			// Zone 4.4: Checkpoint Prism Shrine (150..199)
			{C0: 150, C1: 162, TopRow: 18}, // Checkpoint Terrace
			{C0: 163, C1: 170, TopRow: 19}, // West Ledge
			{C0: 177, C1: 185, TopRow: 18}, // Center Island
			{C0: 192, C1: 199, TopRow: 17}, // East Rim

			// Zone 4.5: Vertical Updraft Spire (200..259)
			{C0: 200, C1: 219, TopRow: 23}, // West Chimney Floor (safe margin above py > 208)
			{C0: 224, C1: 238, TopRow: 23}, // Mid Safety Deck below Balcony 2 & Chimney #2
			{C0: 251, C1: 259, TopRow: 18}, // Descent Terrace stepping smoothly to c260 r22

			// Zone 4.6: The Crystal Choir Gate Climax (260..299)
			// Canonical ARCHITECTURE.md Section 1.7 continuous solid floor at row 22 (no pits).
			{C0: 260, C1: 299, TopRow: 22},
		},

		PillarBoxes: []PillarBox{
			// Zone 4.1: Overhead cavern roof arch (leaves generous clearance above r14 steps & r21 floor)
			{C0: 28, C1: 47, R0: 3, R1: 5},
		},

		CatTunnels: []CatTunnel{
			// Zone 4.3: Cat-Tunnel 4A (3-tile Pure Cat corridor r18..20, ceiling r17, floor r21)
			{C0: 106, C1: 143, FloorRow: 21, CeilingThickness: 1, FillFloor: false},
			// Zone 4.3: Secret Vault 4B West & East wings (3-tile corridor r22..24, ceiling r21, floor r25)
			// Connected to 4A via vertical drop/return shaft CarveRect c120..126, r21..24.
			{C0: 114, C1: 119, FloorRow: 25, CeilingThickness: 1, FillFloor: true},
			{C0: 127, C1: 134, FloorRow: 25, CeilingThickness: 1, FillFloor: true},
		},

		CarveRects: []CarveRect{
			// Zone 4.3: 7-tile vertical drop/return shaft connecting Cat-Tunnel 4A (r21) and Secret Vault 4B (r25).
			// 4-tile climb (r25 -> r21) is effortless for Pure Cat (zero softlock).
			{C0: 120, C1: 126, R0: 21, R1: 24},
		},

		LedgeSpans: []LedgeSpan{
			// Zone 4.1: Crystal steps
			{C0: 16, C1: 24, Row: 17},
			{C0: 26, C1: 33, Row: 14},

			// Zone 4.2: Pure-Cat 7-tile secret crown above Spire A
			{C0: 64, C1: 69, Row: 12},

			// Zone 4.3: Upper crystal walkway over Cat-Tunnel 4A
			{C0: 100, C1: 112, Row: 14},
			{C0: 117, C1: 129, Row: 13},
			{C0: 134, C1: 149, Row: 15},

			// Zone 4.4: Pure-Cat 7-tile secret shelf above Center Island
			{C0: 177, C1: 185, Row: 11},

			// Zone 4.5: Vertical Updraft Spire balconies
			{C0: 210, C1: 219, Row: 11}, // Balcony 1 (reached by Updraft Chimney #1)
			{C0: 224, C1: 231, Row: 15}, // Balcony 2 (Flutter drop from Balcony 1)

			// Zone 4.6: Crystal Choir Gate Climax perches & center dais
			{C0: 262, C1: 268, Row: 13}, // West Bell Perch
			{C0: 276, C1: 283, Row: 19}, // Center Aurora Chime Dais
			{C0: 291, C1: 297, Row: 13}, // East Bell Perch
		},

		BridgeSpans: []BridgeSpan{
			// Zone 4.5: High Aurora Bridge (reached by Updraft Chimney #2)
			{C0: 239, C1: 249, Row: 10},
		},

		HazardStrips: []HazardStrip{
			// Zone 4.5: Crystal thorn clusters below Updraft Spire balconies
			{C0: 215, C1: 217, R0: 22, R1: 22},
			{C0: 236, C1: 238, R0: 22, R1: 22},
		},

		Props: []PropPlacement{
			// Zone 4.1: Aurora Rim crystal flora
			{Kind: "flowers", Col: 7, GroundRow: 21, Span: 4},
			{Kind: "bush", Col: 12, GroundRow: 21},
			{Kind: "fence", Col: 43, GroundRow: 21, Span: 4},

			// Zone 4.2: Spire accents
			{Kind: "flowers", Col: 49, GroundRow: 21, Span: 2},
			{Kind: "flowers", Col: 95, GroundRow: 18, Span: 4},

			// Zone 4.4: Checkpoint Prism Shrine decor
			{Kind: "fence", Col: 150, GroundRow: 18, Span: 2},
			{Kind: "flowers", Col: 164, GroundRow: 19, Span: 4},
			{Kind: "bush", Col: 194, GroundRow: 17},

			// Zone 4.5: Updraft Spire decor
			{Kind: "flowers", Col: 201, GroundRow: 23, Span: 2},
			{Kind: "bush", Col: 226, GroundRow: 23},
			{Kind: "fence", Col: 252, GroundRow: 18, Span: 4},

			// Zone 4.6: Crystal Choir Gate Shrine centerpiece & flanking flora
			{Kind: "shrine", Col: 278, GroundRow: 19},
			{Kind: "flowers", Col: 268, GroundRow: 22, Span: 2},
			{Kind: "flowers", Col: 290, GroundRow: 22, Span: 2},
		},

		// 30 Star Treats (IsFood: false) + 3 Food Bowls (IsFood: true) = 33 Treats (<= 36 cap).
		Treats: []TreatSpec{
			// Zone 4.1 (4 Stars, 0 Food)
			{X: 12 * 8, Y: 19 * 8},
			{X: 20 * 8, Y: 15 * 8},
			{X: 29 * 8, Y: 12 * 8},
			{X: 42 * 8, Y: 19 * 8},

			// Zone 4.2 (6 Stars, 1 Food)
			{X: 57 * 8, Y: 17 * 8},
			{X: 68 * 8, Y: 17 * 8},
			{X: 73 * 8, Y: 11 * 8},
			{X: 79 * 8, Y: 12 * 8},
			{X: 88 * 8, Y: 13 * 8},
			{X: 96 * 8, Y: 15 * 8},
			{X: 66 * 8, Y: 10 * 8, IsFood: true}, // Food #1 on Pure-Cat crown above Spire A

			// Zone 4.3 (7 Stars: 2 in 4A, 4 in 4B vault, 1 upper; 0 Food)
			{X: 110 * 8, Y: 19 * 8}, // 4A west
			{X: 136 * 8, Y: 19 * 8}, // 4A east
			{X: 116 * 8, Y: 23 * 8}, // 4B vault west 1
			{X: 119 * 8, Y: 23 * 8}, // 4B vault west 2
			{X: 128 * 8, Y: 23 * 8}, // 4B vault east 1
			{X: 131 * 8, Y: 23 * 8}, // 4B vault east 2
			{X: 123 * 8, Y: 10 * 8}, // Upper route

			// Zone 4.4 (5 Stars, 1 Food)
			{X: 166 * 8, Y: 16 * 8},
			{X: 178 * 8, Y: 9 * 8},               // Pure-Cat shelf west
			{X: 184 * 8, Y: 9 * 8},               // Pure-Cat shelf east
			{X: 181 * 8, Y: 9 * 8, IsFood: true}, // Food #2 on Pure-Cat shelf above Center Island
			{X: 188 * 8, Y: 13 * 8},
			{X: 196 * 8, Y: 14 * 8},

			// Zone 4.5 (5 Stars, 1 Food)
			{X: 205 * 8, Y: 13 * 8},
			{X: 215 * 8, Y: 8 * 8},
			{X: 228 * 8, Y: 12 * 8},
			{X: 234 * 8, Y: 11 * 8},
			{X: 244 * 8, Y: 7 * 8},
			{X: 256 * 8, Y: 16 * 8, IsFood: true}, // Food #3 pre-climax recovery

			// Zone 4.6 (3 Stars, 0 Food)
			{X: 265 * 8, Y: 7 * 8},
			{X: 280 * 8, Y: 12 * 8},
			{X: 294 * 8, Y: 7 * 8},
		},

		// 8 Paper Balls (exact canonical Stage 4 quota; Y = floorRow*8 - 14).
		Balls: []BallSpec{
			{X: 18 * 8, Y: 21*8 - 14},  // #1 Zone 4.1 Aurora Rim (r21)
			{X: 65 * 8, Y: 19*8 - 14},  // #2 Zone 4.2 Spire A (r19)
			{X: 104 * 8, Y: 21*8 - 14}, // #3 Zone 4.3 Tunnel 4A entry (r21)
			{X: 123 * 8, Y: 25*8 - 14}, // #4 Zone 4.3 Secret Vault 4B shaft (r25)
			{X: 158 * 8, Y: 18*8 - 14}, // #5 Zone 4.4 Checkpoint Terrace (r18)
			{X: 179 * 8, Y: 18*8 - 14}, // #6 Zone 4.4 Center Island (r18)
			{X: 225 * 8, Y: 15*8 - 14}, // #7 Zone 4.5 Balcony 2 (r15)
			{X: 272 * 8, Y: 22*8 - 14}, // #8 Zone 4.6 Crystal Choir Gate floor (r22, y=162)
		},

		// 12 Enemies (strictly <= 12 cap; 2 per zone using Snooze-Turret, Shell-Snorer, Prism-Bat).
		Enemies: []EnemySpec{
			// Zone 4.1 (2)
			{Kind: "enemyPrismBat", X: 36 * 8, Y: 8 * 8, PatrolHalf: 0},
			{Kind: "enemyShellSnorer", X: 35 * 8, Y: 21 * 8, PatrolHalf: 48},

			// Zone 4.2 (2)
			{Kind: "enemyPrismBat", X: 58 * 8, Y: 7 * 8, PatrolHalf: 0},
			{Kind: "enemySnoozeTurret", X: 81 * 8, Y: 15 * 8, PatrolHalf: 0},

			// Zone 4.3 (2)
			{Kind: "enemyShellSnorer", X: 123 * 8, Y: 13 * 8, PatrolHalf: 32},
			{Kind: "enemySnoozeTurret", X: 142 * 8, Y: 15 * 8, PatrolHalf: 0},

			// Zone 4.4 (2)
			{Kind: "enemySnoozeTurret", X: 183 * 8, Y: 18 * 8, PatrolHalf: 0},
			{Kind: "enemyPrismBat", X: 173 * 8, Y: 7 * 8, PatrolHalf: 0},

			// Zone 4.5 (2)
			{Kind: "enemyPrismBat", X: 214 * 8, Y: 6 * 8, PatrolHalf: 0},
			{Kind: "enemyShellSnorer", X: 244 * 8, Y: 10 * 8, PatrolHalf: 24},

			// Zone 4.6 (2)
			{Kind: "enemyShellSnorer", X: 286 * 8, Y: 22 * 8, PatrolHalf: 32},
			{Kind: "enemyPrismBat", X: 280 * 8, Y: 6 * 8, PatrolHalf: 0},
		},

		// 14 Gizmos (strictly <= 16 cap), aligned to gizmos.go top-left/origin contracts.
		Gizmos: []GizmoSpec{
			// Zone 4.2 (3): Prism Platforms #1 (horiz c52..63), #2 (vert r20<->r14), #3 (horiz c84..93)
			{Kind: "gizmoMovingPlat", ID: 1, Mode: 0, X: 52 * 8, Y: 20 * 8, RangePx: 48},
			{Kind: "gizmoMovingPlat", ID: 2, Mode: 1, X: 71 * 8, Y: 20 * 8, RangePx: 48},
			{Kind: "gizmoMovingPlat", ID: 3, Mode: 0, X: 84 * 8, Y: 16 * 8, RangePx: 32},

			// Zone 4.3 (2): Bounce Clouds for upper route entry & tunnel exit (32x16 flush on r21)
			{Kind: "gizmoBounceCloud", ID: 4, Mode: 0, X: 100 * 8, Y: 19 * 8, RangePx: 0},
			{Kind: "gizmoBounceCloud", ID: 5, Mode: 0, X: 145 * 8, Y: 19 * 8, RangePx: 0},

			// Zone 4.4 (3): Checkpoint Shrine (32x32 top-left flush on r18 -> respawn 1232,136) + Prism Platforms #4 & #5
			{Kind: "gizmoCheckpoint", ID: 0, Mode: 0, X: 152 * 8, Y: 14 * 8, RangePx: 0},
			{Kind: "gizmoMovingPlat", ID: 6, Mode: 0, X: 169 * 8, Y: 16 * 8, RangePx: 24},
			{Kind: "gizmoMovingPlat", ID: 7, Mode: 0, X: 185 * 8, Y: 15 * 8, RangePx: 24},

			// Zone 4.5 (2): Updraft Chimneys #1 (c204..206, r8..23) & #2 (c233..235, r7..22)
			{Kind: "gizmoWindUpdraft", ID: 8, Mode: 15, X: 204 * 8, Y: 23 * 8, RangePx: 120},
			{Kind: "gizmoWindUpdraft", ID: 9, Mode: 15, X: 233 * 8, Y: 22 * 8, RangePx: 120},

			// Zone 4.6 (4): 2 Vert Prism Platforms (r20<->r13) + 2 Choir Bell Switches (id=0, spatial climax)
			{Kind: "gizmoMovingPlat", ID: 10, Mode: 1, X: 263 * 8, Y: 20 * 8, RangePx: 56},
			{Kind: "gizmoMovingPlat", ID: 11, Mode: 1, X: 291 * 8, Y: 20 * 8, RangePx: 56},
			{Kind: "gizmoBellSwitch", ID: 0, Mode: 0, X: 265 * 8, Y: 10 * 8, RangePx: 0},
			{Kind: "gizmoBellSwitch", ID: 0, Mode: 0, X: 294 * 8, Y: 10 * 8, RangePx: 0},
		},
	}
}
