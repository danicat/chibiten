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

// buildStage2 defines Stage 2: HONEYCOMB WINDMILLS (260x48 tiles, 384 px tall).
// Solo Paprika 3-Act vertical + horizontal windmill ascent showcasing Wind Updrafts,
// Angel Flight rafters, a hidden High Sky Star Shrine (upgTwinHalo), twin Pure-Cat
// timber tunnels, and the Queen Honeybell Windmill Sky Arena.
func buildStage2() StageSpec {
	return StageSpec{
		Index:          1,
		Name:           "HONEYCOMB WINDMILLS",
		ChimeName:      "AMBER STAR CHIME",
		SongConst:      "songStage2",
		BossSongConst:  "songBoss",
		WidthTiles:     260,
		SpawnX:         36,
		SpawnY:         328,
		CheckpointX:    1136,
		CheckpointY:    312,
		ShoyuX:         -1,
		ShoyuY:         -1,
		SophieX:        -1,
		SophieY:        -1,
		ShrineX:        976,
		ShrineY:        112,
		ShrineUpgrade:  "upgTwinHalo",
		ArenaStartCol:  220,
		ArenaLockCol:   223,
		BossGateCol:    218,
		BossConst:      "bossHoneybell",
		ClimaxBellsReq: 0,
		ChimeX:         1920,
		ChimeY:         312,
		DispenserX:     1792,
		DispenserY:     322,
		ExpectedStars:  25,
		ExpectedFood:   3,
		ExpectedBalls:  8,

		// 6 contiguous golden-hour windmill parallax bands covering screen rows 0..28.
		ParallaxBands: []ParallaxBandSpec{
			{StartRow: 0, EndRow: 5, UseCam: true, CamShift: 4, AutoLeft: true, AutoShift: 3},
			{StartRow: 5, EndRow: 9, UseCam: true, CamShift: 3},
			{StartRow: 9, EndRow: 14, UseCam: true, CamShift: 2},
			{StartRow: 14, EndRow: 18, UseCam: true, CamShift: 2},
			{StartRow: 18, EndRow: 22, UseCam: true, CamShift: 1},
			{StartRow: 22, EndRow: 28, UseCam: true, CamShift: 1, AutoLeft: true, AutoShift: 2},
		},

		GroundSpans: []GroundSpan{
			// Act 1 (c0..79): Sunlit Mill Yard & Updraft Chasm
			{C0: 0, C1: 45, TopRow: 42},  // Mill Yard floor (Spawn at c4, r42)
			{C0: 18, C1: 31, TopRow: 39}, // Mill Porch (3-tile step)
			{C0: 46, C1: 51, TopRow: 38}, // West Launch Ledge
			{C0: 60, C1: 67, TopRow: 41}, // Lower Safety Deck (Food Bowl #1)
			{C0: 74, C1: 79, TopRow: 34}, // East Entry Terrace into Windmill Tower

			// Act 2 (c80..169): Vertical Windmill Tower, Checkpoint Shrine & Mill House
			{C0: 80, C1: 135, TopRow: 42},  // Mill Tower lower floor (Cat-Tunnel 2A base)
			{C0: 136, C1: 147, TopRow: 40}, // Checkpoint Lantern Shrine terrace
			{C0: 154, C1: 165, TopRow: 42}, // East Mill House base (Cat-Tunnel 2B base)
			{C0: 166, C1: 169, TopRow: 38}, // East Balcony leading to Breezy Bridge

			// Act 3 (c170..219): Pylon Updraft Gauntlet & Boss Approach Hallway
			{C0: 178, C1: 184, TopRow: 38}, // Pylon 1
			{C0: 192, C1: 198, TopRow: 38}, // Pylon 2
			{C0: 206, C1: 219, TopRow: 42}, // Telegraphed Boss Approach Hallway (level r42)

			// Queen Honeybell Windmill Sky Arena (c220..259, continuous row 42 floor)
			{C0: 220, C1: 259, TopRow: 42},
		},

		CatTunnels: []CatTunnel{
			// Cat-Tunnel 2A (Act 2 Low Route): open r39..41, solid roof r38 (Mid Main Route), floor r42.
			{C0: 96, C1: 118, FloorRow: 42, CeilingThickness: 1, FillFloor: true},
			// Cat-Tunnel 2B (Act 2 East Mill House): open r39..41, solid roof r38 (Mill Roof), floor r42.
			{C0: 155, C1: 164, FloorRow: 42, CeilingThickness: 1, FillFloor: true},
		},

		LedgeSpans: []LedgeSpan{
			// Act 1: Barn Loft & Upper Mill Decks (r26..35)
			{C0: 22, C1: 32, Row: 35}, // Barn Loft
			{C0: 38, C1: 44, Row: 30}, // Upper Mill Deck 1 (Intro Updraft target)
			{C0: 52, C1: 58, Row: 27}, // Upper Mill Deck 2 (Balcony A)
			{C0: 66, C1: 73, Row: 26}, // Upper Mill Deck 3 (Balcony B)

			// Act 2 High Sky Route (r14..22): Windmill Sky Rafters & Hidden Star Shrine Loft
			{C0: 88, C1: 96, Row: 20},   // West Sky Rafter
			{C0: 102, C1: 112, Row: 16}, // High Windmill Loft
			{C0: 118, C1: 126, Row: 14}, // Hidden Star Shrine Sky Loft (upgTwinHalo)
			{C0: 134, C1: 144, Row: 18}, // East Sky Rafter
			{C0: 150, C1: 158, Row: 22}, // Windmill Sail Perch

			// Act 2 Mid Main Route (r34..38): Mill House Rafters & Chasm Step
			{C0: 80, C1: 86, Row: 34},   // Tower Entry Rafter
			{C0: 88, C1: 95, Row: 38},   // West Mill Rafter (feeds Tunnel 2A roof)
			{C0: 119, C1: 127, Row: 36}, // Post-Gate Rafter
			{C0: 128, C1: 134, Row: 38}, // Checkpoint Approach Rafter
			{C0: 150, C1: 153, Row: 38}, // Chasm Step to East Mill Roof

			// Act 3: Pylon 2 High Bonus Perch
			{C0: 192, C1: 198, Row: 31},

			// Queen Honeybell Windmill Sky Arena: Symmetrical Perches & Crown Beam
			{C0: 225, C1: 231, Row: 36}, // West Arena Perch
			{C0: 236, C1: 243, Row: 31}, // Center Crown Beam
			{C0: 248, C1: 254, Row: 36}, // East Arena Perch
		},

		BridgeSpans: []BridgeSpan{
			// Act 3: Breezy Suspension Bridge from East Balcony to Pylon 1
			{C0: 170, C1: 177, Row: 38},
		},

		Props: []PropPlacement{
			// Act 1: Sunlit Mill Yard decor & frontal depth props
			{Kind: "fence", Col: 2, GroundRow: 42, Span: 4},
			{Kind: "fence", Col: 10, GroundRow: 42, Span: 4, Prio: true},
			{Kind: "flowers", Col: 14, GroundRow: 42, Span: 3},
			{Kind: "fence", Col: 19, GroundRow: 39, Span: 3},
			{Kind: "flowers", Col: 27, GroundRow: 39, Span: 3},
			{Kind: "bush", Col: 33, GroundRow: 42, Prio: true},
			{Kind: "flowers", Col: 41, GroundRow: 42, Span: 3},
			{Kind: "fg_pillar", Col: 48, GroundRow: 38, Height: 6, Prio: true},
			{Kind: "flowers", Col: 62, GroundRow: 41, Span: 3},
			{Kind: "fence", Col: 75, GroundRow: 34, Span: 3},

			// Act 2: Windmill Tower rafters, Hidden Star Shrine & Checkpoint yard
			{Kind: "fg_beam", Col: 88, GroundRow: 38, Span: 8, Height: 5, Prio: true},
			{Kind: "fg_pillar", Col: 102, GroundRow: 38, Height: 6, Prio: true},
			{Kind: "shrine", Col: 120, GroundRow: 14}, // Star Shrine Sky Loft monument
			{Kind: "flowers", Col: 138, GroundRow: 40, Span: 3, Prio: true},
			{Kind: "fence", Col: 144, GroundRow: 40, Span: 2},
			{Kind: "fg_beam", Col: 156, GroundRow: 38, Span: 8, Height: 5, Prio: true},
			{Kind: "bush", Col: 167, GroundRow: 38},

			// Act 3: Pylons, Boss Approach Hallway & Frontal Priority Boss Gate
			{Kind: "fg_pillar", Col: 180, GroundRow: 38, Height: 6, Prio: true},
			{Kind: "flowers", Col: 193, GroundRow: 38, Span: 2},
			{Kind: "fence", Col: 207, GroundRow: 42, Span: 4, Prio: true},
			{Kind: "flowers", Col: 212, GroundRow: 42, Span: 2},
			{Kind: "fg_arch", Col: 218, GroundRow: 42, Span: 4, Height: 6, Prio: true}, // Boss Gate

			// Queen Honeybell Windmill Sky Arena perimeter trim
			{Kind: "fence", Col: 222, GroundRow: 42, Span: 2},
			{Kind: "flowers", Col: 234, GroundRow: 42, Span: 2},
			{Kind: "shrine", Col: 238, GroundRow: 42},
			{Kind: "flowers", Col: 244, GroundRow: 42, Span: 2},
			{Kind: "fence", Col: 256, GroundRow: 42, Span: 3},
		},

		// Exact collectibles: 25 Star Treats (IsFood=false) + 3 Food Bowls (IsFood=true) = 28.
		Treats: []TreatSpec{
			// Act 1 (8 Stars + Food #1)
			{X: 96, Y: 316, IsFood: false},  // Star 1: Mill Yard approach
			{X: 208, Y: 256, IsFood: false}, // Star 2: Barn Loft reward
			{X: 296, Y: 280, IsFood: false}, // Star 3: Intro Updraft mid
			{X: 296, Y: 240, IsFood: false}, // Star 4: Intro Updraft apex
			{X: 336, Y: 216, IsFood: false}, // Star 5: Upper Mill Deck 1
			{X: 432, Y: 232, IsFood: false}, // Star 6: Chasm Updraft #1 soar
			{X: 448, Y: 192, IsFood: false}, // Star 7: Upper Mill Deck 2 (Balcony A)
			{X: 504, Y: 304, IsFood: true},  // Food #1: Lower Safety Deck
			{X: 552, Y: 184, IsFood: false}, // Star 8: Upper Mill Deck 3 (Balcony B)

			// Act 2 High Sky Route (6 Stars)
			{X: 664, Y: 176, IsFood: false},  // Star 9: Tower Updraft #1 soar
			{X: 736, Y: 136, IsFood: false},  // Star 10: West Sky Rafter
			{X: 848, Y: 104, IsFood: false},  // Star 11: High Windmill Loft west
			{X: 880, Y: 104, IsFood: false},  // Star 12: High Windmill Loft east
			{X: 1112, Y: 120, IsFood: false}, // Star 13: East Sky Rafter
			{X: 1232, Y: 152, IsFood: false}, // Star 14: Windmill Sail Perch

			// Act 2 Mid Main Route & Low Cat-Tunnels (6 Stars + Food #2)
			{X: 720, Y: 280, IsFood: false},  // Star 15: West Mill Rafter
			{X: 792, Y: 316, IsFood: false},  // Star 16: Cat-Tunnel 2A west
			{X: 848, Y: 316, IsFood: false},  // Star 17: Cat-Tunnel 2A center
			{X: 904, Y: 316, IsFood: true},   // Food #2: Cat-Tunnel 2A secret bowl
			{X: 984, Y: 264, IsFood: false},  // Star 18: Post-Gate Rafter
			{X: 1216, Y: 280, IsFood: false}, // Star 19: Chasm Step to East Mill Roof
			{X: 1272, Y: 316, IsFood: false}, // Star 20: Cat-Tunnel 2B secret star

			// Act 3 Breezy Bridge, Pylons & Boss Approach Hallway (4 Stars + Food #3)
			{X: 1384, Y: 280, IsFood: false}, // Star 21: Suspension Bridge crest
			{X: 1504, Y: 248, IsFood: false}, // Star 22: Pylon Updraft #1 soar
			{X: 1560, Y: 224, IsFood: false}, // Star 23: Pylon 2 High Bonus Perch
			{X: 1616, Y: 256, IsFood: false}, // Star 24: Pylon Updraft #2 soar
			{X: 1680, Y: 316, IsFood: true},  // Food #3: Boss Approach Hallway

			// Queen Honeybell Windmill Sky Arena (1 Star)
			{X: 1912, Y: 216, IsFood: false}, // Star 25: Arena Crown Beam
		},

		// Exact 8 Paper Balls resting cleanly on walkable surfaces (Y = floorRow*8 - 14).
		Balls: []BallSpec{
			{X: 128, Y: 322},  // Ball #1: Act 1 Mill Yard (r42)
			{X: 376, Y: 290},  // Ball #2: Act 1 West Launch Ledge (r38)
			{X: 608, Y: 258},  // Ball #3: Act 1 East Entry Terrace (r34)
			{X: 784, Y: 290},  // Ball #4: Act 2 Mid Main Route (r38)
			{X: 1160, Y: 306}, // Ball #5: Act 2 Checkpoint Terrace (r40)
			{X: 1440, Y: 290}, // Ball #6: Act 3 Pylon 1 (r38)
			{X: 1552, Y: 290}, // Ball #7: Act 3 Pylon 2 (r38)
			{X: 1712, Y: 322}, // Ball #8: Act 3 Boss Approach Hallway (r42)
		},

		// Curated 11 enemies (<= maxEnemies 12) using Stage 2's 3-type roster.
		Enemies: []EnemySpec{
			// Act 1 (3)
			{Kind: "enemyGrumblepuff", X: 200, Y: 312, PatrolHalf: 32}, // Mill Porch (r39)
			{Kind: "enemyZippyBee", X: 440, Y: 184, PatrolHalf: 32},    // Over Balcony A
			{Kind: "enemySnoozeTurret", X: 568, Y: 208, PatrolHalf: 0}, // Balcony B (r26)

			// Act 2 (5)
			{Kind: "enemyGrumblepuff", X: 696, Y: 336, PatrolHalf: 24},  // Tower lower floor (r42)
			{Kind: "enemySnoozeTurret", X: 888, Y: 304, PatrolHalf: 0},  // Mid Main Route gate guard (r38)
			{Kind: "enemyZippyBee", X: 864, Y: 96, PatrolHalf: 40},      // High Windmill Loft patrol
			{Kind: "enemyZippyBee", X: 1120, Y: 112, PatrolHalf: 36},    // East Sky Rafter patrol
			{Kind: "enemyGrumblepuff", X: 1280, Y: 304, PatrolHalf: 24}, // East Mill House Roof (r38)

			// Act 3 (3)
			{Kind: "enemySnoozeTurret", X: 1464, Y: 304, PatrolHalf: 0}, // Pylon 1 turret (r38)
			{Kind: "enemyZippyBee", X: 1504, Y: 224, PatrolHalf: 32},    // Pylon Updraft #1 guard
			{Kind: "enemySnoozeTurret", X: 1576, Y: 304, PatrolHalf: 0}, // Pylon 2 turret (r38)
		},

		// Curated 14 gizmos (<= maxGizmos 16) driving vertical updrafts, tower gate & aerial arena.
		Gizmos: []GizmoSpec{
			// Act 1 (3): Intro Wind Updraft & Twin Chasm Updrafts
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 15, X: 288, Y: 336, RangePx: 120},
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 21, X: 424, Y: 368, RangePx: 168},
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 22, X: 544, Y: 368, RangePx: 176},

			// Act 2 (6): Tower Updraft Shafts, Bounce Cloud, Bell-Switch Slumber Gate & Checkpoint
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 648, Y: 320, RangePx: 0},
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 19, X: 656, Y: 272, RangePx: 152},
			{Kind: "gizmoBellSwitch", ID: 1, Mode: 0, X: 848, Y: 264, RangePx: 0},
			{Kind: "gizmoSlumberGate", ID: 1, Mode: 0, X: 928, Y: 256, RangePx: 48},
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 21, X: 1032, Y: 304, RangePx: 168},
			{Kind: "gizmoCheckpoint", ID: 0, Mode: 0, X: 1120, Y: 288, RangePx: 0},

			// Act 3 (2): Twin Pylon Wind Updrafts
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 20, X: 1496, Y: 368, RangePx: 160},
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 18, X: 1608, Y: 368, RangePx: 144},

			// Queen Honeybell Windmill Sky Arena (3): Symmetrical Bounce Clouds & Center Updraft
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 1824, Y: 320, RangePx: 0},
			{Kind: "gizmoWindUpdraft", ID: 0, Mode: 14, X: 1908, Y: 336, RangePx: 112},
			{Kind: "gizmoBounceCloud", ID: 0, Mode: 0, X: 1984, Y: 320, RangePx: 0},
		},
	}
}
