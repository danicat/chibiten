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
		WidthTiles:     280,
		SpawnX:         36,
		SpawnY:         320,  // stands on r41 (y=328)
		CheckpointX:    1160, // c143*8 + 16 (synced with gizmoCheckpoint at c143, r32)
		CheckpointY:    280,  // r32*8 + 24 (body center standing on r36)
		ShoyuX:         -1,   // Solo Paprika stage
		ShoyuY:         -1,
		SophieX:        -1,
		SophieY:        -1,
		ShrineX:        123 * 8, // Deep Secret Vault 4B East wing (c123, floor r45)
		ShrineY:        45 * 8,
		ShrineUpgrade:  "upgSeraphWave",
		ArenaStartCol:  240,
		ArenaLockCol:   243,
		BossGateCol:    238,
		BossConst:      "bossNone",
		ClimaxBellsReq: 2,
		ChimeX:         2080, // c260 * 8
		ChimeY:         312,  // r39 * 8
		DispenserX:     0,
		DispenserY:     0,
		ExpectedStars:  30,
		ExpectedFood:   3,
		ExpectedBalls:  8,

		// 7 contiguous Plane B bands (0..28) for shimmering counter-drifting aurora ribbons
		// overhead, deep subterranean crystal spires mid-screen, and glowing prism water below.
		ParallaxBands: []ParallaxBandSpec{
			{StartRow: 0, EndRow: 4, UseCam: true, CamShift: 4, AutoRight: true, AutoShift: 3, AutoMask: 255},
			{StartRow: 4, EndRow: 8, UseCam: true, CamShift: 4, AutoLeft: true, AutoShift: 4, AutoMask: 255},
			{StartRow: 8, EndRow: 12, UseCam: true, CamShift: 3, AutoRight: true, AutoShift: 4, AutoMask: 255},
			{StartRow: 12, EndRow: 16, UseCam: true, CamShift: 3},
			{StartRow: 16, EndRow: 20, UseCam: true, CamShift: 2},
			{StartRow: 20, EndRow: 24, UseCam: true, CamShift: 1},
			{StartRow: 24, EndRow: 28, UseCam: true, CamShift: 1, AutoRight: true, AutoShift: 2, AutoMask: 255},
		},

		GroundSpans: []GroundSpan{
			// Act 1: Aurora Rim & Prism Moving Platform Bridge (c0..85)
			{C0: 0, C1: 37, TopRow: 41},  // Aurora Rim (SpawnX=36, SpawnY=320)
			{C0: 38, C1: 43, TopRow: 38}, // Crystal Step Rim
			{C0: 54, C1: 59, TopRow: 35}, // Spire A
			{C0: 67, C1: 72, TopRow: 29}, // Spire B (high crystal spire)
			{C0: 81, C1: 85, TopRow: 32}, // East Rim transitioning into Act 2

			// Act 2: Dual-Tier Crystal Vault & Vertical Cavern (c86..179)
			{C0: 86, C1: 103, TopRow: 41},  // Vault Entry Deck & West Wall of Deep Secret Vault 4B
			{C0: 104, C1: 127, TopRow: 45}, // Deep Secret Vault 4B solid floor (y=360)
			{C0: 128, C1: 139, TopRow: 41}, // East Wall of Deep Secret Vault 4B & Tunnel Exit Deck
			{C0: 140, C1: 151, TopRow: 36}, // Checkpoint Prism Shrine Terrace
			{C0: 152, C1: 157, TopRow: 37}, // West Moving-Plat Ledge
			{C0: 165, C1: 171, TopRow: 36}, // Center Prism Island
			{C0: 178, C1: 183, TopRow: 36}, // East Rim into Act 3

			// Act 3: Vertical Updraft Spire & Telegraphed Climax Approach (c180..239)
			{C0: 184, C1: 199, TopRow: 43}, // West Updraft Chimney Floor
			{C0: 204, C1: 215, TopRow: 43}, // Mid Safety Deck below Chimney #2
			{C0: 221, C1: 225, TopRow: 38}, // Descent Terrace stepping smoothly to r42
			{C0: 226, C1: 239, TopRow: 42}, // Telegraphed Climax Approach Hallway (level floor r42)

			// Climax Arena: Crystal Choir Gate Climax (c240..279)
			// Continuous solid floor at world row 42 (no pits, clear entry rows 39..41).
			{C0: 240, C1: 279, TopRow: 42},
		},

		PillarBoxes: []PillarBox{
			// Act 1: High overhead cavern crystal roof arch
			{C0: 22, C1: 37, R0: 18, R1: 20},
		},

		CatTunnels: []CatTunnel{
			// Act 2: Cat-Tunnel 4A (3-tile Pure Cat corridor r38..40, solid ceiling r37, floor r41)
			{C0: 94, C1: 133, FloorRow: 41, CeilingThickness: 1, FillFloor: false},
			// Act 2: Deep Secret Vault 4B West & East wings (3-tile corridor r42..44, ceiling r41, floor r45)
			// Connected to 4A via 7-tile vertical drop/climb CarveRect shaft c112..118, r41..44.
			// East wing houses the hidden Star Shrine (upgSeraphWave) at c123, r45.
			{C0: 104, C1: 111, FloorRow: 45, CeilingThickness: 1, FillFloor: true},
			{C0: 119, C1: 127, FloorRow: 45, CeilingThickness: 1, FillFloor: true},
		},

		CarveRects: []CarveRect{
			// Act 2: 7-tile vertical drop/climb shaft connecting Cat-Tunnel 4A (r41) and Deep Secret Vault 4B (r45).
			{C0: 112, C1: 118, R0: 41, R1: 44},
		},

		LedgeSpans: []LedgeSpan{
			// Act 1: Aurora Rim crystal steps & high spire crowns (r22..36)
			{C0: 14, C1: 21, Row: 36},
			{C0: 24, C1: 31, Row: 32},
			{C0: 54, C1: 59, Row: 26}, // High Spire Crown above Spire A
			{C0: 67, C1: 72, Row: 22}, // Pure-Cat Secret Aurora Crown above Spire B (Food #1)

			// Act 2: High Sky Route (r14..22) rewarding Angel Flight & Halo Boomerang
			{C0: 94, C1: 103, Row: 22},  // High Aurora Perch West
			{C0: 108, C1: 118, Row: 17}, // High Sky Walkway Center
			{C0: 123, C1: 133, Row: 14}, // Apex Aurora Spire
			{C0: 138, C1: 146, Row: 20}, // High Descent Walkway

			// Act 2: Mid Main Route over Cat-Tunnel 4A & Center Island secret shelf
			{C0: 87, C1: 93, Row: 33},   // Mid Entry Ledge (holds Bounce Cloud launcher to High Route)
			{C0: 100, C1: 110, Row: 31}, // Mid Crystal Span West
			{C0: 116, C1: 127, Row: 31}, // Mid Crystal Span East
			{C0: 133, C1: 139, Row: 34}, // Mid Exit Step
			{C0: 165, C1: 171, Row: 29}, // Pure-Cat 7-tile secret shelf above Center Island

			// Act 3: Vertical Updraft Spire balconies & descent step
			{C0: 192, C1: 199, Row: 25}, // Balcony 1 (reached by Updraft Chimney #1)
			{C0: 203, C1: 210, Row: 29}, // Balcony 2 (Flutter drop from Balcony 1)
			{C0: 221, C1: 225, Row: 30}, // Mid Descent Ledge below High Aurora Bridge

			// Climax Arena: Crystal Choir Gate perches & Center Aurora Chime Dais
			{C0: 242, C1: 248, Row: 33}, // West Bell Perch
			{C0: 256, C1: 263, Row: 39}, // Center Aurora Chime Dais
			{C0: 271, C1: 277, Row: 33}, // East Bell Perch
		},

		BridgeSpans: []BridgeSpan{
			// Act 3: High Aurora Bridge (r19, reached by Updraft Chimney #2)
			{C0: 215, C1: 224, Row: 19},
		},

		HazardStrips: []HazardStrip{
			// Act 3: Crystal thorn clusters on Updraft Spire floor edges
			{C0: 195, C1: 197, R0: 42, R1: 42},
			{C0: 214, C1: 215, R0: 42, R1: 42},
		},

		Props: []PropPlacement{
			// Act 1: Aurora Rim & Spires (4 frontal priority props + background flora)
			{Kind: "flowers", Col: 6, GroundRow: 41, Span: 4},
			{Kind: "fg_pillar", Col: 10, GroundRow: 41, Height: 7, Prio: true},
			{Kind: "bush", Col: 16, GroundRow: 41},
			{Kind: "fg_arch", Col: 32, GroundRow: 41, Span: 4, Height: 6, Prio: true},
			{Kind: "fence", Col: 39, GroundRow: 38, Span: 4},
			{Kind: "flowers", Col: 55, GroundRow: 35, Span: 3, Prio: true},
			{Kind: "fg_pillar", Col: 83, GroundRow: 32, Height: 6, Prio: true},

			// Act 2: Crystal Vault & Checkpoint Prism Shrine (3 frontal priority props + background decor)
			{Kind: "fg_arch", Col: 90, GroundRow: 41, Span: 4, Height: 5, Prio: true},
			{Kind: "fg_pillar", Col: 141, GroundRow: 36, Height: 6, Prio: true},
			{Kind: "flowers", Col: 148, GroundRow: 36, Span: 3},
			{Kind: "bush", Col: 167, GroundRow: 36, Prio: true},

			// Act 3: Updraft Spire & Telegraphed Climax Gate at col 238 (2 frontal priority props + decor)
			{Kind: "fg_pillar", Col: 185, GroundRow: 43, Height: 7, Prio: true},
			{Kind: "flowers", Col: 205, GroundRow: 43, Span: 3},
			{Kind: "fence", Col: 222, GroundRow: 38, Span: 3},
			{Kind: "fg_arch", Col: 238, GroundRow: 42, Span: 4, Height: 6, Prio: true},

			// Climax Arena: Crystal Choir Gate Shrine centerpiece & flanking flora (1 frontal priority pillar)
			{Kind: "flowers", Col: 248, GroundRow: 42, Span: 2},
			{Kind: "fg_pillar", Col: 252, GroundRow: 42, Height: 6, Prio: true},
			{Kind: "shrine", Col: 258, GroundRow: 39},
			{Kind: "flowers", Col: 268, GroundRow: 42, Span: 2},
		},

		// 30 Star Treats (IsFood: false) + 3 Food Bowls (IsFood: true) = 33 Treats (<= 36 cap).
		Treats: []TreatSpec{
			// Act 1 (8 Stars, 1 Food)
			{X: 11 * 8, Y: 39 * 8},
			{X: 18 * 8, Y: 34 * 8},
			{X: 27 * 8, Y: 30 * 8},
			{X: 41 * 8, Y: 36 * 8},
			{X: 49 * 8, Y: 34 * 8},
			{X: 57 * 8, Y: 24 * 8},
			{X: 76 * 8, Y: 26 * 8},
			{X: 83 * 8, Y: 29 * 8},
			{X: 69 * 8, Y: 20 * 8, IsFood: true}, // Food #1 on Secret Aurora Crown above Spire B

			// Act 2 High Sky Route (4 Stars)
			{X: 98 * 8, Y: 20 * 8},
			{X: 113 * 8, Y: 15 * 8},
			{X: 126 * 8, Y: 12 * 8},
			{X: 130 * 8, Y: 12 * 8},

			// Act 2 Mid Main Route & Cat-Tunnel 4A (4 Stars)
			{X: 105 * 8, Y: 29 * 8},
			{X: 121 * 8, Y: 29 * 8},
			{X: 98 * 8, Y: 39 * 8},  // Cat-Tunnel 4A West
			{X: 129 * 8, Y: 39 * 8}, // Cat-Tunnel 4A East

			// Act 2 Deep Secret Vault 4B (1 Star, 1 Food; East wing reserved for Star Shrine)
			{X: 105 * 8, Y: 43 * 8},
			{X: 109 * 8, Y: 43 * 8, IsFood: true}, // Food #2 inside Deep Secret Vault 4B West

			// Act 2 Checkpoint & Moving Crystal Platforms (4 Stars)
			{X: 161 * 8, Y: 31 * 8},
			{X: 166 * 8, Y: 27 * 8}, // Pure-Cat secret shelf West
			{X: 170 * 8, Y: 27 * 8}, // Pure-Cat secret shelf East
			{X: 175 * 8, Y: 31 * 8},

			// Act 3 Vertical Updraft Spire & Climax Approach Hallway (6 Stars, 1 Food)
			{X: 188 * 8, Y: 31 * 8},
			{X: 196 * 8, Y: 23 * 8},
			{X: 207 * 8, Y: 27 * 8},
			{X: 212 * 8, Y: 25 * 8},
			{X: 218 * 8, Y: 17 * 8},
			{X: 222 * 8, Y: 17 * 8},
			{X: 229 * 8, Y: 40 * 8, IsFood: true}, // Food #3 in Telegraphed Climax Approach Hallway

			// Climax Arena (3 Stars)
			{X: 245 * 8, Y: 26 * 8},
			{X: 260 * 8, Y: 32 * 8},
			{X: 274 * 8, Y: 26 * 8},
		},

		// 8 Paper Balls (exact canonical Stage 4 quota; Y = floorRow*8 - 14).
		Balls: []BallSpec{
			{X: 20 * 8, Y: 41*8 - 14},  // #1 Act 1 Aurora Rim (r41)
			{X: 56 * 8, Y: 35*8 - 14},  // #2 Act 1 Spire A (r35)
			{X: 91 * 8, Y: 41*8 - 14},  // #3 Act 2 Cat-Tunnel 4A approach (r41)
			{X: 115 * 8, Y: 45*8 - 14}, // #4 Act 2 Deep Secret Vault 4B shaft floor (r45)
			{X: 148 * 8, Y: 36*8 - 14}, // #5 Act 2 Checkpoint Terrace (r36)
			{X: 168 * 8, Y: 36*8 - 14}, // #6 Act 2 Center Island (r36)
			{X: 233 * 8, Y: 42*8 - 14}, // #7 Act 3 Telegraphed Climax Approach Hallway (r42)
			{X: 252 * 8, Y: 42*8 - 14}, // #8 Climax Arena floor (r42)
		},

		// 12 Enemies (strictly <= 12 cap; Snooze-Turret, Shell-Snorer, Prism-Bat).
		Enemies: []EnemySpec{
			// Act 1 (3)
			{Kind: "enemyShellSnorer", X: 29 * 8, Y: 41 * 8, PatrolHalf: 40},
			{Kind: "enemyPrismBat", X: 50 * 8, Y: 28 * 8, PatrolHalf: 0},
			{Kind: "enemySnoozeTurret", X: 69 * 8, Y: 29 * 8, PatrolHalf: 0},

			// Act 2 (5)
			{Kind: "enemyPrismBat", X: 106 * 8, Y: 12 * 8, PatrolHalf: 0},
			{Kind: "enemyShellSnorer", X: 113 * 8, Y: 17 * 8, PatrolHalf: 24},
			{Kind: "enemySnoozeTurret", X: 122 * 8, Y: 31 * 8, PatrolHalf: 0},
			{Kind: "enemyPrismBat", X: 161 * 8, Y: 25 * 8, PatrolHalf: 0},
			{Kind: "enemySnoozeTurret", X: 169 * 8, Y: 36 * 8, PatrolHalf: 0},

			// Act 3 (2)
			{Kind: "enemyPrismBat", X: 196 * 8, Y: 18 * 8, PatrolHalf: 0},
			{Kind: "enemyShellSnorer", X: 219 * 8, Y: 19 * 8, PatrolHalf: 24},

			// Climax Arena (2)
			{Kind: "enemyShellSnorer", X: 266 * 8, Y: 42 * 8, PatrolHalf: 32},
			{Kind: "enemyPrismBat", X: 260 * 8, Y: 24 * 8, PatrolHalf: 0},
		},

		// 15 Gizmos (strictly <= 16 cap), aligned to gizmos.go top-left/origin contracts.
		Gizmos: []GizmoSpec{
			// Act 1 (3): Prism Moving Platform Bridge ascending to high crystal spires
			{Kind: "gizmoMovingPlat", ID: 1, Mode: 0, X: 45 * 8, Y: 37 * 8, RangePx: 24},
			{Kind: "gizmoMovingPlat", ID: 2, Mode: 1, X: 60 * 8, Y: 35 * 8, RangePx: 48},
			{Kind: "gizmoMovingPlat", ID: 3, Mode: 0, X: 73 * 8, Y: 29 * 8, RangePx: 16},

			// Act 2 (6): Bounce Clouds (tunnel entry, High Sky launcher, tunnel exit), Checkpoint, & Moving Plats
			{Kind: "gizmoBounceCloud", ID: 4, Mode: 0, X: 88 * 8, Y: 39 * 8, RangePx: 0},
			{Kind: "gizmoBounceCloud", ID: 5, Mode: 0, X: 90 * 8, Y: 31 * 8, RangePx: 0},
			{Kind: "gizmoBounceCloud", ID: 12, Mode: 0, X: 135 * 8, Y: 39 * 8, RangePx: 0},
			{Kind: "gizmoCheckpoint", ID: 0, Mode: 0, X: 143 * 8, Y: 32 * 8, RangePx: 0},
			{Kind: "gizmoMovingPlat", ID: 6, Mode: 0, X: 158 * 8, Y: 34 * 8, RangePx: 16},
			{Kind: "gizmoMovingPlat", ID: 7, Mode: 0, X: 172 * 8, Y: 34 * 8, RangePx: 16},

			// Act 3 (2): Vertical Updraft Chimneys lifting to Balcony 1 (r25) and High Aurora Bridge (r19)
			{Kind: "gizmoWindUpdraft", ID: 8, Mode: 15, X: 187 * 8, Y: 43 * 8, RangePx: 144},
			{Kind: "gizmoWindUpdraft", ID: 9, Mode: 15, X: 211 * 8, Y: 43 * 8, RangePx: 192},

			// Climax Arena (4): 2 Vert Prism Platforms (r40<->r33) + 2 Choir Bell Switches
			{Kind: "gizmoMovingPlat", ID: 10, Mode: 1, X: 243 * 8, Y: 40 * 8, RangePx: 56},
			{Kind: "gizmoMovingPlat", ID: 11, Mode: 1, X: 271 * 8, Y: 40 * 8, RangePx: 56},
			{Kind: "gizmoBellSwitch", ID: 0, Mode: 0, X: 245 * 8, Y: 30 * 8, RangePx: 0},
			{Kind: "gizmoBellSwitch", ID: 0, Mode: 0, X: 274 * 8, Y: 30 * 8, RangePx: 0},
		},
	}
}
