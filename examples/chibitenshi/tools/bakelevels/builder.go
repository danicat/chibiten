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

import "fmt"

const (
	mapHeightTiles = 48
	worldH         = 48
	visibleRows    = 25 // 28 - 3 (top 3 screen rows reserved for VDP Window HUD)

	// Collision nibble codes matching tilemap.Attr*.
	AttrAir    uint8 = 0
	AttrSolid  uint8 = 1
	AttrOneWay uint8 = 2
	AttrHazard uint8 = 4

	// Plane A FG tile indices matching art.go & ARCHITECTURE.md Section 2.
	tileEmpty       uint16 = 0
	tileMeadowBase  uint16 = 321 // 16x6 ground: dy=0..5, for dy>=6 cycle 2+((dy-6)&1)
	tileBridgeBase  uint16 = 417 // 2x2 bridge: even col 417/419, odd col 418/420
	tileLedgeBase   uint16 = 421 // 3x2 one-way ledge: left 421/424, mid 422/425, right 423/426
	tileFlowersBase uint16 = 427 // 2x1 flowers: 427, 428
	tileBushBase    uint16 = 429 // 2x2 bush: top 429/430, bot 431/432
	tileFenceBase   uint16 = 433 // 2x1 fence: alternating 433/434
	tileShrineBase  uint16 = 435 // 4x4 shrine: 435 + dy*4 + dx
	tileTunnelBase  uint16 = 801 // 4x3 Cat-Tunnel ceiling & paw arch: 801 + dy*4 + (dx&3)
	tilePillarBase  uint16 = 813 // 4x4 solid wall/pillar masonry: 813 + (dy&3)*4 + (dx&3)
	tileHazardBase  uint16 = 829 // 2x2 hazard thorns/gear teeth: 829 + (dy&1)*2 + (dx&1)

	// Fixed pool limits matching ARCHITECTURE.md Section 3.1.
	maxTreats        = 36
	maxBalls         = 10
	maxEnemies       = 12
	maxGizmos        = 16
	maxParallaxBands = 8
)

var stageBuilders [5]func() StageSpec

// registerStage binds a stage builder function (index 0..4) for spec_stage1..5.go init() hooks.
func registerStage(index int, fn func() StageSpec) {
	if index < 0 || index >= len(stageBuilders) {
		panic(fmt.Sprintf("bakelevels: invalid stage index %d (want 0..4)", index))
	}
	if fn == nil {
		panic(fmt.Sprintf("bakelevels: nil stage builder for index %d", index))
	}
	if stageBuilders[index] != nil {
		panic(fmt.Sprintf("bakelevels: duplicate registration for stage index %d", index))
	}
	stageBuilders[index] = fn
}

// vdpWord encodes a Plane A foreground tile ID using Palette 3 (0x6000).
func vdpWord(tileID uint16) uint16 {
	if tileID == tileEmpty {
		return 0
	}
	return 0x6000 | (tileID & 0x07FF)
}

// vdpWordPrio encodes a frontal-priority Plane A foreground tile ID using Palette 3 (0x8000 | 0x6000).
func vdpWordPrio(tileID uint16) uint16 {
	if tileID == tileEmpty {
		return 0
	}
	return 0x8000 | 0x6000 | (tileID & 0x07FF)
}

// GroundSpan fills columns [C0..C1] inclusive from TopRow down to row worldH-1 (47) with
// tileMeadowBase ground strata and AttrSolid collision.
type GroundSpan struct {
	C0, C1 int
	TopRow int
}

// LedgeSpan places a one-way grassy/biome ledge (tileLedgeBase) at Row (AttrOneWay)
// with decorative underside at Row+1 (AttrAir).
type LedgeSpan struct {
	C0, C1 int
	Row    int
}

// BridgeSpan places a one-way wooden/biome bridge (tileBridgeBase) at Row (AttrOneWay)
// with support trim at Row+1 (AttrAir).
type BridgeSpan struct {
	C0, C1 int
	Row    int
}

// PillarBox fills a solid masonry wall or pillar [C0..C1] x [R0..R1] inclusive
// with tilePillarBase and AttrSolid collision.
type PillarBox struct {
	C0, C1 int
	R0, R1 int
}

// CatTunnel carves an exact 3-tile-high (24 px) Pure Cat passage at [FloorRow-3 .. FloorRow-1],
// places an AttrSolid tileTunnelBase ceiling at [FloorRow-4-(CeilingThickness-1) .. FloorRow-4],
// and optionally fills solid ground from FloorRow..27 when FillFloor is true.
type CatTunnel struct {
	C0, C1           int
	FloorRow         int
	CeilingThickness int
	FillFloor        bool
}

// CarveRect clears a rectangular region [C0..C1] x [R0..R1] inclusive to tileEmpty + AttrAir.
type CarveRect struct {
	C0, C1 int
	R0, R1 int
}

// HazardStrip fills [C0..C1] x [R0..R1] inclusive with tileHazardBase and AttrHazard collision.
type HazardStrip struct {
	C0, C1 int
	R0, R1 int
}

// PropPlacement places non-colliding decor or frontal architectural props resting on GroundRow.
// Props are strictly AttrAir and never overwrite solid/one-way/hazard tiles.
type PropPlacement struct {
	Kind      string // "flowers", "bush", "fence", "shrine", "fg_pillar", "fg_arch", "fg_beam"
	Col       int
	GroundRow int
	Span      int // width in tiles for "fence", "fg_arch", "fg_beam" (and optional repeat span for "flowers")
	Height    int // height in tiles for "fg_pillar", "fg_arch", "fg_beam"
	Prio      bool
}

// ParallaxBandSpec describes one Plane B cell-row parallax strip.
type ParallaxBandSpec struct {
	StartRow  uint8
	EndRow    uint8
	UseCam    bool
	CamShift  uint8
	AutoRight bool
	AutoLeft  bool
	AutoShift uint8
	AutoMask  uint16
}

// TreatSpec defines a Star Treat (IsFood=false) or Food Bowl (IsFood=true) spawn.
type TreatSpec struct {
	X, Y   int16
	IsFood bool
}

// BallSpec defines a Paper Ball spawn.
type BallSpec struct {
	X, Y int16
}

// EnemySpec defines an enemy spawn using Go constant names from ARCHITECTURE.md Section 3.1.
type EnemySpec struct {
	Kind       string // "enemyGrumblepuff", "enemyZippyBee", "enemySnoozeTurret", "enemyShellSnorer", "enemyPrismBat", "enemyGearHopper"
	X, Y       int16
	PatrolHalf int16
}

// GizmoSpec defines an interactive stage gizmo using Go constant names from ARCHITECTURE.md Section 3.1.
type GizmoSpec struct {
	Kind    string // "gizmoBounceCloud", "gizmoWindUpdraft", "gizmoBellSwitch", "gizmoSlumberGate", "gizmoMovingPlat", "gizmoCheckpoint"
	ID      uint8
	Mode    uint8
	X, Y    int16
	RangePx int16
}

// StageSpec is the complete declarative specification for one of Chibi Tenshi's 5 stages.
type StageSpec struct {
	Index            int // 0..4
	Name             string
	ChimeName        string
	SongConst        string // songStage1..songStage5
	BossSongConst    string // songBoss, songFinalBoss, or songNone ("" emits songNone)
	WidthTiles       int    // 240, 260, 280, 280, 300
	ParallaxBands    []ParallaxBandSpec
	SpawnX, SpawnY   int16
	CheckpointX      int16
	CheckpointY      int16
	ShoyuX, ShoyuY   int16
	SophieX, SophieY int16
	ArenaLockCol     int    // WidthTiles - 37
	ArenaStartCol    int    // WidthTiles - 40
	BossGateCol      int    // WidthTiles - 42
	ShrineX, ShrineY int16  // < 0 if none
	ShrineUpgrade    string // "", "upgStarClaws", "upgTwinHalo", "upgPounceLunge", "upgSeraphWave"
	BossConst        string
	ClimaxBellsReq   uint8
	ChimeX, ChimeY   int16
	DispenserX       int16
	DispenserY       int16
	ExpectedStars    int
	ExpectedFood     int
	ExpectedBalls    int

	GroundSpans  []GroundSpan
	PillarBoxes  []PillarBox
	CatTunnels   []CatTunnel
	CarveRects   []CarveRect
	LedgeSpans   []LedgeSpan
	BridgeSpans  []BridgeSpan
	HazardStrips []HazardStrip
	Props        []PropPlacement

	Treats  []TreatSpec
	Balls   []BallSpec
	Enemies []EnemySpec
	Gizmos  []GizmoSpec
}

// BuiltStage holds the compiled VDP nametable grid, collision grid, and ROM byte streams.
type BuiltStage struct {
	Width    int
	Tiles    [][mapHeightTiles]uint16
	Attrs    [][mapHeightTiles]uint8
	TilesROM []byte // Width * 48 * 2 bytes (column-major big-endian uint16)
	AttrROM  []byte // Width * 24 bytes (column-major packed 4-bit highFirst)
}

// Build compiles a declarative StageSpec into a column-major VDP nametable and packed collision map.
func Build(spec StageSpec) (*BuiltStage, error) {
	if spec.WidthTiles <= 0 {
		return nil, fmt.Errorf("stage %d: invalid WidthTiles %d", spec.Index+1, spec.WidthTiles)
	}

	b := &BuiltStage{
		Width: spec.WidthTiles,
		Tiles: make([][mapHeightTiles]uint16, spec.WidthTiles),
		Attrs: make([][mapHeightTiles]uint8, spec.WidthTiles),
	}

	inBounds := func(c, r int) bool {
		return c >= 0 && c < b.Width && r >= 0 && r < mapHeightTiles
	}
	setCell := func(c, r int, word uint16, attr uint8) {
		if inBounds(c, r) {
			b.Tiles[c][r] = word
			b.Attrs[c][r] = attr
		}
	}
	fillMeadow := func(c0, c1, topRow, botRow int) {
		if c0 < 0 {
			c0 = 0
		}
		if c1 >= b.Width {
			c1 = b.Width - 1
		}
		if topRow < 0 {
			topRow = 0
		}
		if botRow >= worldH {
			botRow = worldH - 1
		}
		for c := c0; c <= c1; c++ {
			for r := topRow; r <= botRow; r++ {
				dy := r - topRow
				tileRow := dy
				if dy >= 6 {
					tileRow = 2 + ((dy - 6) & 1)
				}
				tileID := tileMeadowBase + uint16(tileRow*16+(c&15))
				setCell(c, r, vdpWord(tileID), AttrSolid)
			}
		}
	}

	// 1. GroundSpans
	for i, g := range spec.GroundSpans {
		if g.C0 < 0 || g.C1 >= b.Width || g.C0 > g.C1 || g.TopRow < 0 || g.TopRow >= worldH {
			return nil, fmt.Errorf("stage %d: GroundSpan[%d] out of range (%+v)", spec.Index+1, i, g)
		}
		fillMeadow(g.C0, g.C1, g.TopRow, worldH-1)
	}

	// 2. PillarBoxes
	for i, p := range spec.PillarBoxes {
		if p.C0 < 0 || p.C1 >= b.Width || p.C0 > p.C1 || p.R0 > p.R1 || p.R0 < 0 || p.R1 >= worldH {
			return nil, fmt.Errorf("stage %d: PillarBox[%d] out of range (%+v)", spec.Index+1, i, p)
		}
		for c := p.C0; c <= p.C1; c++ {
			dx := uint16((c - p.C0) & 3)
			for r := p.R0; r <= p.R1; r++ {
				dy := uint16((r - p.R0) & 3)
				setCell(c, r, vdpWord(tilePillarBase+dy*4+dx), AttrSolid)
			}
		}
	}

	// 3. CatTunnels
	for i, t := range spec.CatTunnels {
		thick := t.CeilingThickness
		if thick <= 0 {
			thick = 1
		}
		ceilBot := t.FloorRow - 4
		ceilTop := ceilBot - (thick - 1)
		if t.C0 < 0 || t.C1 >= b.Width || t.C0 > t.C1 || ceilTop < 0 || t.FloorRow >= worldH {
			return nil, fmt.Errorf("stage %d: CatTunnel[%d] out of range (%+v)", spec.Index+1, i, t)
		}
		for c := t.C0; c <= t.C1; c++ {
			dx := uint16((c - t.C0) & 3)
			for r := ceilTop; r <= ceilBot; r++ {
				var dy uint16
				switch {
				case thick == 1:
					dy = 2
				case r == ceilTop:
					dy = 0
				case r == ceilBot:
					dy = 2
				default:
					dy = 1
				}
				setCell(c, r, vdpWord(tileTunnelBase+dy*4+dx), AttrSolid)
			}
			// Carve exact 3-tile Pure Cat air corridor [FloorRow-3 .. FloorRow-1].
			for r := t.FloorRow - 3; r <= t.FloorRow-1; r++ {
				setCell(c, r, 0, AttrAir)
			}
		}
		if t.FillFloor {
			fillMeadow(t.C0, t.C1, t.FloorRow, worldH-1)
		}
	}

	// 4. CarveRects
	for i, cr := range spec.CarveRects {
		if cr.C0 < 0 || cr.C1 >= b.Width || cr.C0 > cr.C1 || cr.R0 > cr.R1 || cr.R0 < 0 || cr.R1 >= worldH {
			return nil, fmt.Errorf("stage %d: CarveRect[%d] out of range (%+v)", spec.Index+1, i, cr)
		}
		for c := cr.C0; c <= cr.C1; c++ {
			for r := cr.R0; r <= cr.R1; r++ {
				setCell(c, r, 0, AttrAir)
			}
		}
	}

	// 5. LedgeSpans
	for i, l := range spec.LedgeSpans {
		if l.C0 < 0 || l.C1 >= b.Width || l.C0 > l.C1 || l.Row < 0 || l.Row >= worldH {
			return nil, fmt.Errorf("stage %d: LedgeSpan[%d] out of range (%+v)", spec.Index+1, i, l)
		}
		for c := l.C0; c <= l.C1; c++ {
			var topID, botID uint16
			switch {
			case l.C0 == l.C1:
				topID, botID = tileLedgeBase+1, tileLedgeBase+4
			case c == l.C0:
				topID, botID = tileLedgeBase, tileLedgeBase+3
			case c == l.C1:
				topID, botID = tileLedgeBase+2, tileLedgeBase+5
			default:
				topID, botID = tileLedgeBase+1, tileLedgeBase+4
			}
			setCell(c, l.Row, vdpWord(topID), AttrOneWay)
			if l.Row+1 < worldH && inBounds(c, l.Row+1) && b.Attrs[c][l.Row+1] == AttrAir {
				setCell(c, l.Row+1, vdpWord(botID), AttrAir)
			}
		}
	}

	// 6. BridgeSpans
	for i, br := range spec.BridgeSpans {
		if br.C0 < 0 || br.C1 >= b.Width || br.C0 > br.C1 || br.Row < 0 || br.Row >= worldH {
			return nil, fmt.Errorf("stage %d: BridgeSpan[%d] out of range (%+v)", spec.Index+1, i, br)
		}
		for c := br.C0; c <= br.C1; c++ {
			parity := uint16(c & 1)
			setCell(c, br.Row, vdpWord(tileBridgeBase+parity), AttrOneWay)
			if br.Row+1 < worldH && inBounds(c, br.Row+1) && b.Attrs[c][br.Row+1] == AttrAir {
				setCell(c, br.Row+1, vdpWord(tileBridgeBase+2+parity), AttrAir)
			}
		}
	}

	// 7. HazardStrips
	for i, hz := range spec.HazardStrips {
		if hz.C0 < 0 || hz.C1 >= b.Width || hz.C0 > hz.C1 || hz.R0 > hz.R1 || hz.R0 < 0 || hz.R1 >= worldH {
			return nil, fmt.Errorf("stage %d: HazardStrip[%d] out of range (%+v)", spec.Index+1, i, hz)
		}
		for c := hz.C0; c <= hz.C1; c++ {
			dx := uint16((c - hz.C0) & 1)
			for r := hz.R0; r <= hz.R1; r++ {
				dy := uint16((r - hz.R0) & 1)
				setCell(c, r, vdpWord(tileHazardBase+dy*2+dx), AttrHazard)
			}
		}
	}

	// 8. Props (strictly AttrAir, never overwrite solid/one-way/hazard cells)
	setAirProp := func(c, r int, tileID uint16, prio bool) {
		if inBounds(c, r) && r < worldH && b.Attrs[c][r] == AttrAir {
			if prio {
				b.Tiles[c][r] = vdpWordPrio(tileID)
			} else {
				b.Tiles[c][r] = vdpWord(tileID)
			}
		}
	}
	for i, pr := range spec.Props {
		switch pr.Kind {
		case "flowers":
			span := pr.Span
			if span <= 0 {
				span = 2
			}
			for dx := 0; dx < span; dx++ {
				setAirProp(pr.Col+dx, pr.GroundRow-1, tileFlowersBase+uint16(dx&1), pr.Prio)
			}
		case "bush":
			setAirProp(pr.Col, pr.GroundRow-2, tileBushBase, pr.Prio)
			setAirProp(pr.Col+1, pr.GroundRow-2, tileBushBase+1, pr.Prio)
			setAirProp(pr.Col, pr.GroundRow-1, tileBushBase+2, pr.Prio)
			setAirProp(pr.Col+1, pr.GroundRow-1, tileBushBase+3, pr.Prio)
		case "fence":
			span := pr.Span
			if span <= 0 {
				span = 2
			}
			for dx := 0; dx < span; dx++ {
				setAirProp(pr.Col+dx, pr.GroundRow-1, tileFenceBase+uint16(dx&1), pr.Prio)
			}
		case "shrine":
			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 4; dx++ {
					setAirProp(pr.Col+dx, pr.GroundRow-4+dy, tileShrineBase+uint16(dy*4+dx), pr.Prio)
				}
			}
		case "fg_pillar":
			h := pr.Height
			if h <= 0 {
				h = 6
			}
			for dy := 0; dy < h; dy++ {
				for dx := 0; dx < 2; dx++ {
					setAirProp(pr.Col+dx, pr.GroundRow-h+dy, tilePillarBase+uint16(dy&3)*4+uint16(dx&3), true)
				}
			}
		case "fg_arch":
			span := pr.Span
			if span < 3 {
				span = 4
			}
			h := pr.Height
			if h < 3 {
				h = 5
			}
			// Top lintel at dy = 0 across dx = 0..span-1.
			for dx := 0; dx < span; dx++ {
				setAirProp(pr.Col+dx, pr.GroundRow-h, tileTunnelBase+uint16(dx&3), true)
			}
			// Left pillar (dx = 0) and right pillar (dx = span-1) for dy = 1..h-1.
			for dy := 1; dy < h; dy++ {
				setAirProp(pr.Col, pr.GroundRow-h+dy, tilePillarBase+uint16(dy&3)*4, true)
				setAirProp(pr.Col+span-1, pr.GroundRow-h+dy, tilePillarBase+uint16(dy&3)*4+uint16((span-1)&3), true)
			}
		case "fg_beam":
			span := pr.Span
			if span <= 0 {
				span = 4
			}
			h := pr.Height
			if h <= 0 {
				h = 5
			}
			for dx := 0; dx < span; dx++ {
				setAirProp(pr.Col+dx, pr.GroundRow-h, tileTunnelBase+8+uint16(dx&3), true)
			}
		default:
			return nil, fmt.Errorf("stage %d: Props[%d] unknown prop kind %q", spec.Index+1, i, pr.Kind)
		}
	}

	// Encode column-major ROM streams.
	b.TilesROM = make([]byte, b.Width*mapHeightTiles*2)
	b.AttrROM = make([]byte, b.Width*(mapHeightTiles/2))
	for c := 0; c < b.Width; c++ {
		for r := 0; r < mapHeightTiles; r++ {
			off := (c*mapHeightTiles + r) * 2
			w := b.Tiles[c][r]
			b.TilesROM[off] = byte(w >> 8)
			b.TilesROM[off+1] = byte(w & 0xFF)
		}
		for pair := 0; pair < mapHeightTiles/2; pair++ {
			hi := b.Attrs[c][pair*2] & 0x0F
			lo := b.Attrs[c][pair*2+1] & 0x0F
			b.AttrROM[c*(mapHeightTiles/2)+pair] = (hi << 4) | lo
		}
	}

	return b, nil
}
