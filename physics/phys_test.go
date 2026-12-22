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

package physics

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/tilemap"
)

func TestBodyKinematicsAABBAndTilemapCollision(t *testing.T) {
	a := Body{X: 16 << 9, Y: 16 << 9, HitBox: Box{Left: 8, Right: 8, Top: 8, Bottom: 8}}
	b := Body{X: 24 << 9, Y: 16 << 9, HitBox: Box{Left: 4, Right: 4, Top: 4, Bottom: 4}}
	if !a.Overlaps(&b, 9) {
		t.Fatal("expected AABB overlap between adjacent boxes")
	}
	if !a.OverlapsPoint(20<<9, 16<<9, 9) || !a.DistWithin(20<<9, 16<<9, 10<<9, 10<<9) {
		t.Fatal("OverlapsPoint / DistWithin failed")
	}

	// Build a 4x4 tilemap with solid walls at col 0 & 3 and floor at row 3.
	tiles := make([]byte, 4*4*2)
	attr := make([]byte, 4*2)
	for c := 0; c < 4; c++ {
		var rowBits [4]uint8
		for r := 0; r < 4; r++ {
			off := (c*4 + r) * 2
			binary.BigEndian.PutUint16(tiles[off:off+2], uint16(r+1))
			if c == 0 || c == 3 || r == 3 {
				rowBits[r] = tilemap.AttrSolid
			}
		}
		attr[c*2] = rowBits[0] | (rowBits[1] << 4)
		attr[c*2+1] = rowBits[2] | (rowBits[3] << 4)
	}
	m := tilemap.Map{
		WidthTiles:    4,
		HeightTiles:   4,
		Tiles:         string(tiles),
		Attr:          string(attr),
		AttrHighFirst: false,
	}

	player := Body{
		X:      16 << 9,
		Y:      12 << 9,
		VX:     4 << 9,
		VY:     8 << 9,
		HitBox: Box{Left: 4, Right: 4, Top: 4, Bottom: 4},
	}
	// Falls onto floor row 3 (y=24, center y=20) and walks right into col 3 (x=24, center x=20).
	hitX, hitY := player.MoveAndCollide(&m, 9, true)
	if !hitX || !hitY || !player.Grounded || player.X != 20<<9 || player.Y != 20<<9 {
		t.Fatalf("MoveAndCollide got (hitX=%v hitY=%v ground=%v pos=(%d,%d))",
			hitX, hitY, player.Grounded, player.X>>9, player.Y>>9)
	}
}

func TestStrictHardwareGoCheckAndBuildPhys(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(wd)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./physics"); err != nil {
		t.Fatalf("chibiten check ./physics failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module physcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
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
	m     tilemap.Map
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
	g.b.ClampSpeed(0x300, 0x5FF)
	_, _ = g.b.MoveAndCollide(&g.m, 9, true)
	g.flags = physics.ResolveChunkBody(&g.b, lookupAttr, physics.SubShift9, true)
	g.flags |= physics.ResolveChunkMapBody(&g.b, &g.cm, physics.SubShift9, true)
	g.flags |= physics.ResolveMapBody(&g.b, &g.m, physics.SubShift9, true)
	return nil
}

func (g *game) Layout(w, h int) (int, int) { return 320, 224 }

func main() {
	rawMap[0] = 1
	g.cm.Init(rawMap[:])
	g.b.HitBox = physics.Box{Left: 6, Right: 6, Top: 8, Bottom: 8}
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
		Title:  "PHYS CHECK",
	}, "."); err != nil {
		t.Fatalf("compiler.Build Mega Drive failed:\n%v", err)
	}
}
