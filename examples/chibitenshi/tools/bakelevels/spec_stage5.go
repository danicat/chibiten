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
		WidthTiles:     300,
		SpawnX:         36,
		SpawnY:         328, // Stands on Courtyard floor r42 (y=336)
		CheckpointX:    1216,
		CheckpointY:    312, // Synced to gizmoCheckpoint at (150*8, 36*8)
		ShoyuX:         1248, // Act 2 Moonlit Checkpoint Balcony r40 (Grand Trio Reunion)
		ShoyuY:         320,
		SophieX:        1968, // Act 3 Observatory Antechamber r42 before Count Nemu
		SophieY:        336,
		ShrineX:        -1,
		ShrineY:        -1,
		ShrineUpgrade:  "",
		ArenaLockCol:   263,
		ArenaStartCol:  260,
		BossGateCol:    258,
		BossConst:      "bossCountNemu",
		ClimaxBellsReq: 0,
		ChimeX:         2240,
		ChimeY:         312,
		DispenserX:     2144,
		DispenserY:     322, // 42*8 - 14
		ExpectedStars:  30,
		ExpectedFood:   4,
		ExpectedBalls:  10,

		// 7 contiguous midnight starlit clocktower parallax bands covering Plane B rows 0..28:
		// velvet starfield, crescent moon dome, distant brass gears, gothic spires,
		// interlocking viaduct cogs, marble parapet, and cosmic nebula abyss below.
		ParallaxBands: []ParallaxBandSpec{
			{StartRow: 0, EndRow: 4, UseCam: true, CamShift: 4, AutoRight: true, AutoShift: 3, AutoMask: 255},
			{StartRow: 4, EndRow: 8, UseCam: true, CamShift: 4},
			{StartRow: 8, EndRow: 12, UseCam: true, CamShift: 3},
			{StartRow: 12, EndRow: 16, UseCam: true, CamShift: 3},
			{StartRow: 16, EndRow: 20, UseCam: true, CamShift: 2},
			{StartRow: 20, EndRow: 24, UseCam: true, CamShift: 1},
			{StartRow: 24, EndRow: 28, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 2, AutoMask: 255},
		},

		GroundSpans: []GroundSpan{
			// Act 1A: Clocktower Courtyard (c0..49)
			{C0: 0, C1: 49, TopRow: 42},

			// Act 1B: Pendulum Ferry & Brass Gear Bridges (c50..95)
			{C0: 50, C1: 53, TopRow: 40}, // West clock-shaft terrace
			{C0: 90, C1: 95, TopRow: 39}, // Vault Entry landing

			// Act 2A: Dual-Form Chiming Bell-Switch Vault (c96..147)
			{C0: 96, C1: 147, TopRow: 42},

			// Act 2B: Moonlit Checkpoint Balcony & Belfry / Gear Tower Duct 5B (c148..195)
			{C0: 148, C1: 161, TopRow: 40}, // Moonlit Checkpoint balcony (Shoyu reunion)
			{C0: 177, C1: 182, TopRow: 42}, // Cat-Tunnel 5B west entry apron
			{C0: 192, C1: 195, TopRow: 42}, // Cat-Tunnel 5B east exit apron

			// Act 3: Royal Updraft Ascent & Telegraphed Observatory Antechamber (c196..259)
			{C0: 196, C1: 207, TopRow: 38}, // Royal Ascent terrace
			{C0: 242, C1: 259, TopRow: 42}, // Observatory Antechamber boss approach hallway (Sophie reunion)

			// Observatory Arena: Count Nemu's Arena (c260..299, continuous solid r42)
			{C0: 260, C1: 299, TopRow: 42},
		},

		PillarBoxes: []PillarBox{
			// Act 1B: Solid clockwork masonry base supporting brass gear-teeth hazard rim (r44..45)
			{C0: 54, C1: 89, R0: 46, R1: 47},

			// Act 2A: Vault portcullis arch wall above Gate B (c141..142, r3..35),
			// leaving r36..41 cleanly open for the 48 px Slumber Gate + full Cat-Girl exit.
			{C0: 141, C1: 142, R0: 3, R1: 35},
		},

		CatTunnels: []CatTunnel{
			// Act 2A: Cat-Tunnel 5A (Clock Duct) housing Bell B
			{C0: 125, C1: 139, FloorRow: 42, CeilingThickness: 1, FillFloor: true},

			// Act 2B: Cat-Tunnel 5B (Gear Tower Duct) housing Star + Food Bowl #3
			{C0: 183, C1: 191, FloorRow: 42, CeilingThickness: 1, FillFloor: true},
		},

		LedgeSpans: []LedgeSpan{
			// Act 1A: Courtyard clock arches & Pure-Cat secret parapet (r27..38)
			{C0: 14, C1: 21, Row: 38},
			{C0: 25, C1: 35, Row: 34},
			{C0: 25, C1: 35, Row: 27},

			// Act 2A: Vault step ledge, Upper Gallery (r36), and High Sky Secret Clockwork Niche (r24)
			{C0: 96, C1: 100, Row: 39},
			{C0: 102, C1: 121, Row: 36},
			{C0: 127, C1: 137, Row: 24},

			// Act 2B: Belfry Ascent — High Sky Belfry Spire (r16) & Arch (r18), Mid Landing (r32), Gear Tower Deck (r34), Exit Step (r38)
			{C0: 168, C1: 175, Row: 32},
			{C0: 167, C1: 174, Row: 16},
			{C0: 183, C1: 192, Row: 18},
			{C0: 183, C1: 192, Row: 34},
			{C0: 193, C1: 196, Row: 38},

			// Act 3: Upper Clock Balcony (r22) & High Descent Ledge (r32)
			{C0: 215, C1: 225, Row: 22},
			{C0: 238, C1: 241, Row: 32},

			// Observatory Arena: Count Nemu tiered balconies (r37) & Crescent Dais (r33)
			{C0: 266, C1: 272, Row: 37},
			{C0: 287, C1: 293, Row: 37},
			{C0: 276, C1: 283, Row: 33},
		},

		BridgeSpans: []BridgeSpan{
			// Act 1B: Brass Gear Bridges spanning the pendulum shaft
			{C0: 66, C1: 73, Row: 38},
			{C0: 83, C1: 88, Row: 37},
		},

		HazardStrips: []HazardStrip{
			// Act 1B: Exposed brass gear teeth along the clock shaft floor (r44..45)
			{C0: 54, C1: 89, R0: 44, R1: 45},
		},

		// 10 frontal priority architectural props (Prio: true) + scenic non-priority clocktower decor.
		Props: []PropPlacement{
			// Act 1: Courtyard entrance arch, frontal balustrade, floral trim, gothic truss & overhead bridge beam
			{Kind: "fg_arch", Col: 4, GroundRow: 42, Span: 5, Height: 6, Prio: true},
			{Kind: "bush", Col: 1, GroundRow: 42},
			{Kind: "fence", Col: 10, GroundRow: 42, Span: 6, Prio: true},
			{Kind: "flowers", Col: 22, GroundRow: 42, Span: 4},
			{Kind: "fg_pillar", Col: 46, GroundRow: 42, Height: 7, Prio: true},
			{Kind: "fg_beam", Col: 66, GroundRow: 38, Span: 8, Height: 6, Prio: true},
			{Kind: "fg_arch", Col: 91, GroundRow: 39, Span: 4, Height: 5, Prio: true},

			// Act 2: Vault foreground truss, Moonlit Checkpoint balcony balustrade, and High Belfry overhead truss
			{Kind: "flowers", Col: 98, GroundRow: 42, Span: 4},
			{Kind: "fg_pillar", Col: 118, GroundRow: 42, Height: 6, Prio: true},
			{Kind: "bush", Col: 148, GroundRow: 40},
			{Kind: "fence", Col: 151, GroundRow: 40, Span: 5, Prio: true},
			{Kind: "fg_beam", Col: 183, GroundRow: 18, Span: 10, Height: 5, Prio: true},

			// Act 3: Royal Ascent gothic pillar, Observatory Antechamber royal trim, and Boss Gate at col 258
			{Kind: "flowers", Col: 197, GroundRow: 38, Span: 4},
			{Kind: "fg_pillar", Col: 204, GroundRow: 38, Height: 6, Prio: true},
			{Kind: "fence", Col: 243, GroundRow: 42, Span: 5},
			{Kind: "bush", Col: 249, GroundRow: 42},
			{Kind: "fg_arch", Col: 258, GroundRow: 42, Span: 4, Height: 6, Prio: true},

			// Observatory Arena: Framing floral trim flanking bounce clouds (strictly AttrAir)
			{Kind: "flowers", Col: 271, GroundRow: 42, Span: 2},
			{Kind: "flowers", Col: 287, GroundRow: 42, Span: 2},
		},

		// 30 Star Treats (IsFood: false) + 4 Food Bowls (IsFood: true) = 34 Treats (<= 36).
		Treats: []TreatSpec{
			// Act 1A (5 Stars + Food #1)
			{X: 9 * 8, Y: 39 * 8},               // Star 1: courtyard intro
			{X: 18 * 8, Y: 35 * 8},              // Star 2: clock arch r38
			{X: 27 * 8, Y: 25 * 8},              // Star 3: Pure-Cat secret parapet left
			{X: 32 * 8, Y: 25 * 8},              // Star 4: Pure-Cat secret parapet right
			{X: 43 * 8, Y: 39 * 8},              // Star 5: east courtyard
			{X: 30 * 8, Y: 32 * 8, IsFood: true}, // Food #1: resting on clock arch r34

			// Act 1B (6 Stars)
			{X: 60 * 8, Y: 36 * 8}, // Star 6: above Pendulum Ferry #1
			{X: 70 * 8, Y: 35 * 8}, // Star 7: above Gear Bridge A
			{X: 78 * 8, Y: 33 * 8}, // Star 8: above Pendulum Ferry #2
			{X: 85 * 8, Y: 34 * 8}, // Star 9: above Gear Bridge B
			{X: 89 * 8, Y: 35 * 8}, // Star 10: jump arc over gear shaft
			{X: 95 * 8, Y: 36 * 8}, // Star 11: Vault Entry

			// Act 2A (6 Stars + Food #2)
			{X: 109 * 8, Y: 39 * 8},              // Star 12: vault main floor
			{X: 111 * 8, Y: 33 * 8},              // Star 13: upper gallery
			{X: 130 * 8, Y: 40 * 8},              // Star 14: Cat-Tunnel 5A (Clock Duct)
			{X: 137 * 8, Y: 40 * 8},              // Star 15: Cat-Tunnel 5A east of Bell B
			{X: 129 * 8, Y: 22 * 8},              // Star 16: High Sky Secret Clockwork Niche left
			{X: 135 * 8, Y: 22 * 8},              // Star 17: High Sky Secret Clockwork Niche right
			{X: 132 * 8, Y: 22 * 8, IsFood: true}, // Food #2: Secret Clockwork Niche resting on r24

			// Act 2B (6 Stars + Food #3)
			{X: 166 * 8, Y: 34 * 8},              // Star 18: Bounce Cloud ascent arc
			{X: 171 * 8, Y: 29 * 8},              // Star 19: Mid-Belfry Landing r32
			{X: 170 * 8, Y: 14 * 8},              // Star 20: High Sky Belfry Spire perch r16
			{X: 185 * 8, Y: 16 * 8},              // Star 21: High Sky Belfry Arch left r18
			{X: 190 * 8, Y: 16 * 8},              // Star 22: High Sky Belfry Arch right r18
			{X: 185 * 8, Y: 40 * 8},              // Star 23: Cat-Tunnel 5B west
			{X: 188 * 8, Y: 40 * 8, IsFood: true}, // Food #3: Cat-Tunnel 5B resting on r42

			// Act 3 (7 Stars + Food #4)
			{X: 203 * 8, Y: 35 * 8},              // Star 24: Royal Ascent terrace
			{X: 211 * 8, Y: 27 * 8},              // Star 25: Royal Updraft #1 column
			{X: 217 * 8, Y: 20 * 8},              // Star 26: Upper Clock Balcony left r22
			{X: 223 * 8, Y: 20 * 8},              // Star 27: Upper Clock Balcony right r22
			{X: 230 * 8, Y: 28 * 8},              // Star 28: Descent Bounce Cloud arc
			{X: 236 * 8, Y: 26 * 8},              // Star 29: Royal Updraft #2 column
			{X: 250 * 8, Y: 40 * 8},              // Star 30: Observatory Antechamber
			{X: 253 * 8, Y: 40 * 8, IsFood: true}, // Food #4: pre-boss recovery resting on r42
		},

		// Exact 10 Paper Balls resting flush at floorRow*8 - 14.
		Balls: []BallSpec{
			// Act 1A (floor r42)
			{X: 12 * 8, Y: 42*8 - 14},
			{X: 34 * 8, Y: 42*8 - 14},

			// Act 1B (Gear Bridge A r38, Vault Entry r39)
			{X: 67 * 8, Y: 38*8 - 14},
			{X: 92 * 8, Y: 39*8 - 14},

			// Act 2A (vault floor r42 & Cat-Tunnel 5A entry)
			{X: 103 * 8, Y: 42*8 - 14},
			{X: 126 * 8, Y: 42*8 - 14},

			// Act 2B (Moonlit Balcony r40 & Gear Tower Deck r34)
			{X: 159 * 8, Y: 40*8 - 14},
			{X: 184 * 8, Y: 34*8 - 14},

			// Act 3 (Royal Ascent terrace r38 & Observatory Antechamber r42)
			{X: 198 * 8, Y: 38*8 - 14},
			{X: 256 * 8, Y: 42*8 - 14},
		},

		// Exact 12 Enemies (<= 12) strictly from Stage 5's 4-type VRAM roster:
		// enemySnoozeTurret, enemyShellSnorer, enemyPrismBat, enemyGearHopper.
		Enemies: []EnemySpec{
			// Act 1A (2)
			{Kind: "enemyGearHopper", X: 18 * 8, Y: 38 * 8, PatrolHalf: 20},
			{Kind: "enemyShellSnorer", X: 42 * 8, Y: 42 * 8, PatrolHalf: 32},

			// Act 1B (2)
			{Kind: "enemyGearHopper", X: 70 * 8, Y: 38 * 8, PatrolHalf: 20},
			{Kind: "enemySnoozeTurret", X: 86 * 8, Y: 37 * 8, PatrolHalf: 0},

			// Act 2A (3)
			{Kind: "enemyShellSnorer", X: 109 * 8, Y: 42 * 8, PatrolHalf: 40},
			{Kind: "enemySnoozeTurret", X: 119 * 8, Y: 36 * 8, PatrolHalf: 0},
			{Kind: "enemyPrismBat", X: 135 * 8, Y: 19 * 8, PatrolHalf: 24},

			// Act 2B (2)
			{Kind: "enemyPrismBat", X: 187 * 8, Y: 13 * 8, PatrolHalf: 24},
			{Kind: "enemyGearHopper", X: 187 * 8, Y: 34 * 8, PatrolHalf: 24},

			// Act 3 (3)
			{Kind: "enemyShellSnorer", X: 201 * 8, Y: 38 * 8, PatrolHalf: 28},
			{Kind: "enemyGearHopper", X: 220 * 8, Y: 22 * 8, PatrolHalf: 24},
			{Kind: "enemyPrismBat", X: 235 * 8, Y: 18 * 8, PatrolHalf: 24},
		},

		// Exact 16 Gizmos (<= 16): Act 1B (2) + Act 2A (5) + Act 2B (3) + Act 3 (3) + Arena (3).
		Gizmos: []GizmoSpec{
			// Act 1B: Pendulum Ferries #1 and #2 [2]
			{Kind: "gizmoMovingPlat", Mode: 0, X: 56 * 8, Y: 39 * 8, RangePx: 32},
			{Kind: "gizmoMovingPlat", Mode: 0, X: 75 * 8, Y: 36 * 8, RangePx: 16},

			// Act 2A: Dual-Form Bell-Switch Vault & Secret Clockwork Niche Bounce Cloud [5]
			{Kind: "gizmoBellSwitch", ID: 1, Mode: 0, X: 115 * 8, Y: 33 * 8},
			{Kind: "gizmoSlumberGate", ID: 1, Mode: 0, X: 122 * 8, Y: 36 * 8, RangePx: 48},
			{Kind: "gizmoBellSwitch", ID: 2, Mode: 0, X: 133 * 8, Y: 40 * 8},
			{Kind: "gizmoSlumberGate", ID: 2, Mode: 0, X: 141 * 8, Y: 36 * 8, RangePx: 48},
			{Kind: "gizmoBounceCloud", X: 123 * 8, Y: 33 * 8},

			// Act 2B: Moonlit Checkpoint, Belfry Ascent Bounce Cloud, Vert Pendulum Ferry #3 [3]
			{Kind: "gizmoCheckpoint", X: 150 * 8, Y: 36 * 8},
			{Kind: "gizmoBounceCloud", X: 164 * 8, Y: 39 * 8},
			{Kind: "gizmoMovingPlat", Mode: 1, X: 176 * 8, Y: 32 * 8, RangePx: 112},

			// Act 3: Royal Updraft #1, Descent Bounce Cloud, Royal Updraft #2 [3]
			{Kind: "gizmoWindUpdraft", Mode: 22, X: 210 * 8, Y: 43 * 8, RangePx: 176},
			{Kind: "gizmoBounceCloud", X: 228 * 8, Y: 34 * 8},
			{Kind: "gizmoWindUpdraft", Mode: 18, X: 235 * 8, Y: 43 * 8, RangePx: 144},

			// Observatory Arena: Count Nemu Arena mobility gizmos [3]
			{Kind: "gizmoBounceCloud", X: 273 * 8, Y: 40 * 8},
			{Kind: "gizmoBounceCloud", X: 283 * 8, Y: 40 * 8},
			{Kind: "gizmoWindUpdraft", Mode: 13, X: 278 * 8, Y: 42 * 8, RangePx: 104},
		},
	}
}
