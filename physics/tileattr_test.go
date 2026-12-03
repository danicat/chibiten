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

//go:build !chibiten_md

package physics

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/tilemap"
)

func setChunkAttr(raw []byte, cid, lx, ly int, attr uint8) {
	base := tilemap.ChunkGridBytes + (cid-1)*tilemap.ChunkStride
	idx := ly*tilemap.ChunkTileW + lx
	off := base + tilemap.ChunkNametableBytes + (idx >> 1)
	if (idx & 1) == 0 {
		raw[off] = (raw[off] & 0x0F) | ((attr & 0x0F) << 4)
	} else {
		raw[off] = (raw[off] & 0xF0) | (attr & 0x0F)
	}
}

func TestTileAttrSlopeProfilesAndClassifiers(t *testing.T) {
	// Verify the 4 floor slope height profiles across an 8x8 tile.
	want45L := [8]int16{7, 6, 5, 4, 3, 2, 1, 0}
	want45R := [8]int16{0, 1, 2, 3, 4, 5, 6, 7}
	want22Lo := [8]int16{7, 7, 6, 6, 5, 5, 4, 4}
	want22Hi := [8]int16{3, 3, 2, 2, 1, 1, 0, 0}
	for lx := uint8(0); lx < 8; lx++ {
		if got := SlopeHeightAt(TileAttrSlope45L, lx); got != want45L[lx] {
			t.Fatalf("Slope45L(%d) = %d, want %d", lx, got, want45L[lx])
		}
		if got := SlopeHeightAt(TileAttrSlope45R, lx); got != want45R[lx] {
			t.Fatalf("Slope45R(%d) = %d, want %d", lx, got, want45R[lx])
		}
		if got := SlopeHeightAt(TileAttrSlope22LLo, lx); got != want22Lo[lx] {
			t.Fatalf("Slope22LLo(%d) = %d, want %d", lx, got, want22Lo[lx])
		}
		if got := SlopeHeightAt(TileAttrSlope22LHi, lx); got != want22Hi[lx] {
			t.Fatalf("Slope22LHi(%d) = %d, want %d", lx, got, want22Hi[lx])
		}
	}
	if SlopeHeightAt(TileAttrSolid, 3) != -1 {
		t.Fatal("expected -1 slope height for non-slope tile")
	}
	if !IsSolidAttr(TileAttrSolid) || !IsSolidAttr(TileAttrConveyorL) || !IsSolidAttr(TileAttrSolidHazard) {
		t.Fatal("expected solid/conveyor/solid-hazard to be solid")
	}
	if IsSolidAttr(TileAttrOneWay) || IsSolidAttr(TileAttrSlope45L) || IsSolidAttr(TileAttrClimb) || IsSolidAttr(TileAttrHazard) {
		t.Fatal("non-solid attrs reported as solid")
	}
	if ConveyorDir(TileAttrConveyorL) != -1 || ConveyorDir(TileAttrConveyorR) != 1 || ConveyorDir(TileAttrSolid) != 0 {
		t.Fatal("ConveyorDir mismatch")
	}
}

func TestResolveChunkBodySolidOneWayClimbHazardConveyor(t *testing.T) {
	// 16x8 tile test grid backed by a closure-free map lookup inside this test.
	var grid [8][16]uint8
	for tx := 0; tx < 16; tx++ {
		grid[6][tx] = TileAttrSolid // solid floor at y=48
	}
	grid[4][3] = TileAttrOneWay    // one-way platform at x=[24..31], y=32
	grid[4][4] = TileAttrOneWay    // one-way platform at x=[32..39], y=32
	grid[5][6] = TileAttrClimb     // ladder at x=[48..55], y=[40..47]
	grid[5][8] = TileAttrHazard    // spike volume at x=[64..71], y=[40..47]
	grid[6][10] = TileAttrConveyorL
	grid[6][11] = TileAttrConveyorR
	grid[5][13] = TileAttrSolid // right wall at x=104
	grid[4][13] = TileAttrSolid

	lookup := func(tx, ty int) uint8 {
		if tx < 0 || ty < 0 || tx >= 16 || ty >= 8 {
			return TileAttrAir
		}
		return grid[ty][tx]
	}

	// 1. Land on one-way platform when falling with checkOneWay=true.
	b := Body{
		X:      30 << SubShift9,
		Y:      24 << SubShift9, // feet at 24+6 = 30
		VY:     4 << SubShift9,  // newFeet = 34 crosses y=32
		HitBox: Box{Left: 4, Right: 4, Top: 6, Bottom: 6},
	}
	fl := ResolveChunkBody(&b, lookup, SubShift9, true)
	if !b.Grounded || (fl&ContactFloor) == 0 || (fl&ContactOneWay) == 0 || (b.Y>>SubShift9)+6 != 32 {
		t.Fatalf("one-way land failed: body=%+v flags=0x%X", b, fl)
	}

	// 2. Drop through one-way platform when checkOneWay=false.
	b.VY = 4 << SubShift9
	fl = ResolveChunkBody(&b, lookup, SubShift9, false)
	if b.Grounded || (fl&ContactOneWay) != 0 {
		t.Fatalf("expected drop-through with checkOneWay=false: body=%+v flags=0x%X", b, fl)
	}

	// 3. Jump upward through one-way platform.
	b = Body{
		X:      30 << SubShift9,
		Y:      40 << SubShift9,
		VY:     -6 << SubShift9,
		HitBox: Box{Left: 4, Right: 4, Top: 6, Bottom: 6},
	}
	fl = ResolveChunkBody(&b, lookup, SubShift9, true)
	if (fl&ContactCeiling) != 0 || b.VY != -6<<SubShift9 {
		t.Fatalf("jumping through one-way should not hit ceiling: body=%+v flags=0x%X", b, fl)
	}

	// 4. Overlap ladder volume => ContactClimb.
	b = Body{
		X:      52 << SubShift9,
		Y:      42 << SubShift9,
		VY:     1 << SubShift9,
		HitBox: Box{Left: 4, Right: 4, Top: 6, Bottom: 6},
	}
	fl = ResolveChunkBody(&b, lookup, SubShift9, true)
	if (fl & ContactClimb) == 0 {
		t.Fatalf("expected ContactClimb on ladder, got flags=0x%X", fl)
	}

	// 5. Overlap hazard volume => ContactHazard.
	b = Body{
		X:      68 << SubShift9,
		Y:      42 << SubShift9,
		VY:     1 << SubShift9,
		HitBox: Box{Left: 4, Right: 4, Top: 6, Bottom: 6},
	}
	fl = ResolveChunkBody(&b, lookup, SubShift9, true)
	if (fl & ContactHazard) == 0 {
		t.Fatalf("expected ContactHazard on hazard tile, got flags=0x%X", fl)
	}

	// 6. Stand on left and right conveyor tiles.
	b = Body{
		X:      84 << SubShift9, // tx=10 (conveyor left)
		Y:      42 << SubShift9,
		VY:     1 << SubShift9,
		HitBox: Box{Left: 2, Right: 2, Top: 6, Bottom: 6},
	}
	fl = ResolveChunkBody(&b, lookup, SubShift9, true)
	if !b.Grounded || (fl&ContactConveyorL) == 0 {
		t.Fatalf("expected ContactConveyorL, body=%+v flags=0x%X", b, fl)
	}

	b = Body{
		X:      92 << SubShift9, // tx=11 (conveyor right)
		Y:      42 << SubShift9,
		VY:     1 << SubShift9,
		HitBox: Box{Left: 2, Right: 2, Top: 6, Bottom: 6},
	}
	fl = ResolveChunkBody(&b, lookup, SubShift9, true)
	if !b.Grounded || (fl&ContactConveyorR) == 0 {
		t.Fatalf("expected ContactConveyorR, body=%+v flags=0x%X", b, fl)
	}

	// 7. Hit right wall at tx=13 (x=104).
	b = Body{
		X:      98 << SubShift9,
		Y:      42 << SubShift9,
		VX:     4 << SubShift9,
		VY:     0,
		HitBox: Box{Left: 4, Right: 4, Top: 6, Bottom: 6},
	}
	fl = ResolveChunkBody(&b, lookup, SubShift9, true)
	if (fl&ContactWallRight) == 0 || b.VX != 0 || (b.X>>SubShift9)+4 != 104 {
		t.Fatalf("right wall collision failed: body=%+v flags=0x%X", b, fl)
	}
}

func TestResolveChunkMapBodySlopesWalkUpAndDown(t *testing.T) {
	raw := make([]byte, tilemap.ChunkGridBytes+tilemap.ChunkStride)
	raw[0] = 1 // chunk 1 at room (0,0)

	// Flat floor at ty=5 (y=40) for tx=0..3, then 45L ascending slope at (4,4) (y=32..39),
	// then flat ledge at (5,4) (y=32), then 45R descending slope at (6,4) (y=32..39),
	// then flat floor at ty=5 for tx=7..10.
	for tx := 0; tx <= 10; tx++ {
		setChunkAttr(raw, 1, tx, 5, TileAttrSolid)
	}
	setChunkAttr(raw, 1, 4, 4, TileAttrSlope45L)
	setChunkAttr(raw, 1, 5, 4, TileAttrSolid)
	setChunkAttr(raw, 1, 6, 4, TileAttrSlope45R)

	var cm tilemap.ChunkMap
	cm.Init(raw)

	b := Body{
		X:      30 << SubShift9, // approaching slope at tx=4 (x=32..39)
		Y:      34 << SubShift9, // feet at 40
		VX:     1 << SubShift9,
		VY:     0,
		HitBox: Box{Left: 4, Right: 4, Top: 6, Bottom: 6},
		Grounded: true,
	}

	sawSlopeUp := false
	sawLedgeTop := false
	sawSlopeDown := false
	for step := 0; step < 30; step++ {
		b.VX = 1 << SubShift9
		b.VY = 1 << SubShift9 // gentle gravity
		fl := b.ResolveChunk(&cm, SubShift9, true)
		cx := b.X >> SubShift9
		feet := (b.Y >> SubShift9) + 6
		if cx >= 32 && cx <= 39 {
			wantFeet := int32(32 + (7 - (cx & 7)))
			if feet != wantFeet || (fl&ContactSlope) == 0 || !b.Grounded {
				t.Fatalf("ascending slope at x=%d: feet=%d want=%d flags=0x%X grounded=%v", cx, feet, wantFeet, fl, b.Grounded)
			}
			sawSlopeUp = true
		}
		if cx >= 40 && cx <= 47 {
			if feet != 32 || !b.Grounded {
				t.Fatalf("top ledge at x=%d: feet=%d want=32 grounded=%v", cx, feet, b.Grounded)
			}
			sawLedgeTop = true
		}
		if cx >= 48 && cx <= 55 {
			wantFeet := int32(32 + (cx & 7))
			if feet != wantFeet || (fl&ContactSlope) == 0 || !b.Grounded {
				t.Fatalf("descending slope at x=%d: feet=%d want=%d flags=0x%X grounded=%v", cx, feet, wantFeet, fl, b.Grounded)
			}
			sawSlopeDown = true
		}
	}
	if !sawSlopeUp || !sawLedgeTop || !sawSlopeDown {
		t.Fatalf("did not traverse full slope profile: up=%v top=%v down=%v", sawSlopeUp, sawLedgeTop, sawSlopeDown)
	}
}

func TestResolveChunkMapBodyGentleSlopesCeilingAndSolidHazard(t *testing.T) {
	raw := make([]byte, tilemap.ChunkGridBytes+tilemap.ChunkStride)
	raw[0] = 1

	// Gentle 22.5 deg ascending slope across tx=2 (lower) and tx=3 (upper) at ty=4 (y=32..39).
	setChunkAttr(raw, 1, 2, 4, TileAttrSlope22LLo)
	setChunkAttr(raw, 1, 3, 4, TileAttrSlope22LHi)
	// Ceiling slope at (5,1) (y=8..15), flat ceiling at (7,1), left wall at (1,3), solid hazard floor at (8,4).
	setChunkAttr(raw, 1, 5, 1, TileAttrCeil45R)
	setChunkAttr(raw, 1, 7, 1, TileAttrSolid)
	setChunkAttr(raw, 1, 1, 3, TileAttrSolid)
	setChunkAttr(raw, 1, 8, 4, TileAttrSolidHazard)

	var cm tilemap.ChunkMap
	cm.Init(raw)

	// Gentle 22.5 lower half at x=20 (tx=2, lx=4 => off = 7 - 2 = 5 => surfaceY = 37).
	b := Body{
		X:      20 << SubShift9,
		Y:      30 << SubShift9,
		VY:     3 << SubShift9,
		HitBox: Box{Left: 3, Right: 3, Top: 4, Bottom: 6},
	}
	fl := ResolveChunkMapBody(&b, &cm, SubShift9, true)
	if !b.Grounded || (fl&ContactSlope) == 0 || (b.Y>>SubShift9)+6 != 37 {
		t.Fatalf("22.5 lower slope failed: body=%+v flags=0x%X", b, fl)
	}

	// Gentle 22.5 upper half at x=28 (tx=3, lx=4 => off = 3 - 2 = 1 => surfaceY = 33).
	b = Body{
		X:      28 << SubShift9,
		Y:      26 << SubShift9,
		VY:     3 << SubShift9,
		HitBox: Box{Left: 3, Right: 3, Top: 4, Bottom: 6},
	}
	fl = ResolveChunkMapBody(&b, &cm, SubShift9, true)
	if !b.Grounded || (fl&ContactSlope) == 0 || (b.Y>>SubShift9)+6 != 33 {
		t.Fatalf("22.5 upper slope failed: body=%+v flags=0x%X", b, fl)
	}

	// Flat ceiling hit at (7,1) (bottom y=16).
	b = Body{
		X:      60 << SubShift9,
		Y:      22 << SubShift9,
		VY:     -4 << SubShift9,
		HitBox: Box{Left: 3, Right: 3, Top: 4, Bottom: 4},
	}
	fl = ResolveChunkMapBody(&b, &cm, SubShift9, true)
	if (fl&ContactCeiling) == 0 || b.VY != 0 || (b.Y>>SubShift9)-4 != 16 {
		t.Fatalf("flat ceiling failed: body=%+v flags=0x%X", b, fl)
	}

	// Ceiling slope hit at (5,1) x=44 (lx=4 => off=4 => ceilY = 8+4+1 = 13).
	b = Body{
		X:      44 << SubShift9,
		Y:      18 << SubShift9,
		VY:     -4 << SubShift9,
		HitBox: Box{Left: 3, Right: 3, Top: 4, Bottom: 4},
	}
	fl = ResolveChunkMapBody(&b, &cm, SubShift9, true)
	if (fl&ContactCeiling) == 0 || (fl&ContactSlope) == 0 || b.VY != 0 || (b.Y>>SubShift9)-4 != 13 {
		t.Fatalf("ceiling slope failed: body=%+v flags=0x%X", b, fl)
	}

	// Left wall hit at (1,3) (right edge x=16).
	b = Body{
		X:      20 << SubShift9,
		Y:      28 << SubShift9,
		VX:     -4 << SubShift9,
		HitBox: Box{Left: 3, Right: 3, Top: 4, Bottom: 4},
	}
	fl = ResolveChunkMapBody(&b, &cm, SubShift9, true)
	if (fl&ContactWallLeft) == 0 || b.VX != 0 || (b.X>>SubShift9)-3 != 16 {
		t.Fatalf("left wall failed: body=%+v flags=0x%X", b, fl)
	}

	// Solid hazard floor at (8,4) (top y=32).
	b = Body{
		X:      68 << SubShift9,
		Y:      26 << SubShift9,
		VY:     4 << SubShift9,
		HitBox: Box{Left: 3, Right: 3, Top: 4, Bottom: 4},
	}
	fl = ResolveChunkMapBody(&b, &cm, SubShift9, true)
	if !b.Grounded || (fl&ContactFloor) == 0 || (fl&ContactHazard) == 0 {
		t.Fatalf("solid hazard floor failed: body=%+v flags=0x%X", b, fl)
	}
}

func TestStrictHardwareGoCheckAndBuildTileAttr(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(wd)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./physics"); err != nil {
		t.Fatalf("chibiten check ./physics failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module tileattrcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/physics"
	"github.com/danicat/chibiten/tilemap"
)

type game struct {
	b     physics.Body
	cm    tilemap.ChunkMap
	flags physics.ContactFlags
}

var g game
var rawMap [tilemap.ChunkGridBytes + tilemap.ChunkStride]byte

func lookupAttr(tx, ty int) uint8 {
	return g.cm.AttrAt(tx, ty)
}

func (g *game) Step(scr *chibiten.Screen) error {
	g.b.ApplyGravity(0x20, 0x5FF)
	g.flags = physics.ResolveChunkBody(&g.b, lookupAttr, physics.SubShift9, true)
	g.flags |= physics.ResolveChunkMapBody(&g.b, &g.cm, physics.SubShift9, true)
	return nil
}

func (g *game) Layout(w, h int) (int, int) { return 320, 224 }

func main() {
	rawMap[0] = 1
	g.cm.Init(rawMap[:])
	g.b.HitBox = physics.Box{Left: 4, Right: 4, Top: 6, Bottom: 6}
	_ = chibiten.RunFrame(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := checker.LoadAndCheck(checker.Config{Dir: modDir}, "."); err != nil {
		t.Fatalf("Strict Hardware Go checker failed:\n%v", err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "TILEATTR TEST",
	}, "."); err != nil {
		t.Fatalf("compiler.Build Mega Drive failed:\n%v", err)
	}
}

func TestResolveMapBodyParityAndLookupDedup(t *testing.T) {
	// Build a flat 16x8 tilemap.Map with solid floor, slope, conveyor, ladder, and hazard.
	const w, h = 16, 8
	attrBytes := make([]byte, (w*h+1)/2)
	setAttr := func(tx, ty int, a uint8) {
		idx := tx*h + ty
		off := idx >> 1
		if (idx & 1) == 0 {
			attrBytes[off] = (attrBytes[off] & 0x0F) | ((a & 0x0F) << 4)
		} else {
			attrBytes[off] = (attrBytes[off] & 0xF0) | (a & 0x0F)
		}
	}
	for tx := 0; tx < w; tx++ {
		setAttr(tx, 5, TileAttrSolid)
	}
	setAttr(3, 5, TileAttrConveyorR)
	setAttr(4, 4, TileAttrClimb)
	setAttr(6, 4, TileAttrSlope45L)
	setAttr(8, 5, TileAttrSolidHazard)

	m := &tilemap.Map{
		WidthTiles:    w,
		HeightTiles:   h,
		Attr:          string(attrBytes),
		AttrHighFirst: true,
	}

	// 1. Conveyor right + grounded floor via ResolveMapBody.
	b := Body{
		X:      28 << SubShift9, // tx=3
		Y:      35 << SubShift9,
		VY:     4 << SubShift9,
		HitBox: Box{Left: 2, Right: 2, Top: 4, Bottom: 5},
	}
	fl := ResolveMapBody(&b, m, SubShift9, true)
	if !b.Grounded || (fl&ContactFloor) == 0 || (fl&ContactConveyorR) == 0 {
		t.Fatalf("ResolveMapBody conveyor failed: body=%+v flags=0x%X", b, fl)
	}

	// 2. Ladder volume + Body.ResolveMap.
	b = Body{
		X:      36 << SubShift9, // tx=4
		Y:      34 << SubShift9,
		HitBox: Box{Left: 2, Right: 2, Top: 4, Bottom: 4},
	}
	fl = b.ResolveMap(m, SubShift9, true)
	if (fl & ContactClimb) == 0 {
		t.Fatalf("ResolveMap climb failed: flags=0x%X", fl)
	}

	// 3. 45-degree slope via ResolveMapBody.
	b = Body{
		X:      52 << SubShift9, // tx=6, lx=4 => off=3 => surfY = 32+3 = 35
		Y:      29 << SubShift9,
		VY:     4 << SubShift9,
		HitBox: Box{Left: 2, Right: 2, Top: 4, Bottom: 5},
	}
	fl = ResolveMapBody(&b, m, SubShift9, true)
	if !b.Grounded || (fl&ContactSlope) == 0 || (b.Y>>SubShift9)+5 != 35 {
		t.Fatalf("ResolveMapBody slope failed: body=%+v flags=0x%X", b, fl)
	}

	// 4. Solid hazard floor via ResolveMapBody.
	b = Body{
		X:      68 << SubShift9, // tx=8
		Y:      35 << SubShift9,
		VY:     4 << SubShift9,
		HitBox: Box{Left: 2, Right: 2, Top: 4, Bottom: 5},
	}
	fl = ResolveMapBody(&b, m, SubShift9, true)
	if !b.Grounded || (fl&ContactHazard) == 0 {
		t.Fatalf("ResolveMapBody solid hazard failed: body=%+v flags=0x%X", b, fl)
	}

	// 5. Verify narrow-body tile lookup deduplication (left/center/right in same tx).
	calls := 0
	b = Body{
		X:      28 << SubShift9,
		Y:      35 << SubShift9,
		VY:     2 << SubShift9,
		HitBox: Box{Left: 1, Right: 1, Top: 2, Bottom: 5},
	}
	_ = ResolveChunkBody(&b, func(tx, ty int) uint8 {
		calls++
		return m.AttrAtTile(int16(tx), int16(ty))
	}, SubShift9, true)
	if calls > 6 {
		t.Fatalf("expected deduplicated AttrAt calls <= 6 for narrow grounded body, got %d", calls)
	}
}
