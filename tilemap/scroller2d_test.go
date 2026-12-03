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

package tilemap

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
)

func TestMetatileMapBlockBaseAndQuads(t *testing.T) {
	var blockBase [256]uint16
	blockBase[0] = 0x0010
	blockBase[1] = 0x2020 // palette 1, base tile 0x20
	blockBase[2] = 0x8040 // high priority, base tile 0x40

	// 4x3 blocks with 4-byte header prefix (PXM style).
	raw := []byte{
		'P', 'X', 'M', 0x10,
		1, 2, 0, 1,
		0, 1, 2, 0,
		2, 0, 1, 2,
	}
	m := MetatileMap{
		WidthBlocks:  4,
		HeightBlocks: 3,
		Data:         raw,
		DataOffset:   4,
		BlockBase:    blockBase[:],
	}
	if m.WorldWidthTiles() != 8 || m.WorldHeightTiles() != 6 {
		t.Fatalf("world dims = %dx%d, want 8x6", m.WorldWidthTiles(), m.WorldHeightTiles())
	}
	if got := m.TileAt(0, 0); got != 0x2020 {
		t.Fatalf("TileAt(0,0) = 0x%04X, want 0x2020", got)
	}
	if got := m.TileAt(1, 1); got != 0x2023 {
		t.Fatalf("TileAt(1,1) = 0x%04X, want 0x2023", got)
	}
	if got := m.TileAt(2, 0); got != 0x8040 {
		t.Fatalf("TileAt(2,0) = 0x%04X, want 0x8040", got)
	}
	// Out-of-bounds falls back to block 0 with sub-tile parity.
	if got := m.TileAt(-1, -1); got != 0x0013 {
		t.Fatalf("TileAt(-1,-1) = 0x%04X, want 0x0013", got)
	}

	var col [32]uint16
	m.FillColumn(&col, 2, -2)
	// ty=0 -> block(1,0)=2 -> TL = 0x8040 at slot 0; ty=1 -> BL = 0x8042 at slot 1.
	if col[0] != 0x8040 || col[1] != 0x8042 {
		t.Fatalf("FillColumn slots 0..1 = (0x%04X, 0x%04X), want (0x8040, 0x8042)", col[0], col[1])
	}
	// ty=-2 -> slot 30 = block 0 TL (0x0010); ty=-1 -> slot 31 = block 0 BL (0x0012).
	if col[30] != 0x0010 || col[31] != 0x0012 {
		t.Fatalf("FillColumn slots 30..31 = (0x%04X, 0x%04X), want (0x0010, 0x0012)", col[30], col[31])
	}

	var row [64]uint16
	m.FillRow(&row, -1, 0)
	// tx=-1 -> slot 63 = block 0 TR (0x0011); tx=0 -> slot 0 = block(0,0)=1 TL (0x2020); tx=1 -> slot 1 = 0x2021.
	if row[63] != 0x0011 || row[0] != 0x2020 || row[1] != 0x2021 {
		t.Fatalf("FillRow slots 63,0,1 = (0x%04X, 0x%04X, 0x%04X), want (0x0011, 0x2020, 0x2021)", row[63], row[0], row[1])
	}

	// Verify Quads mode with ROM string backing.
	var quads [256][4]uint16
	quads[1] = [4]uint16{10, 11, 12, 13}
	qm := MetatileMap{
		WidthBlocks:  2,
		HeightBlocks: 2,
		DataStr:      "\x01\x00\x00\x01",
		Quads:        quads[:],
	}
	if qm.TileAt(0, 0) != 10 || qm.TileAt(1, 0) != 11 || qm.TileAt(0, 1) != 12 || qm.TileAt(1, 1) != 13 {
		t.Fatalf("Quads TileAt mismatch: %d %d %d %d", qm.TileAt(0, 0), qm.TileAt(1, 0), qm.TileAt(0, 1), qm.TileAt(1, 1))
	}
}

func TestScroller2DAndCamera2D(t *testing.T) {
	var cam Camera2D
	cam.SubShift = 9
	cam.HalfW = 160
	cam.HalfH = 112
	cam.MinX = 168 << 9
	cam.MaxX = 640 << 9
	cam.MinY = 120 << 9
	cam.MaxY = 480 << 9
	cam.MaxSpeed = 0xFFF

	cam.SetPosition(0, 0)
	if cam.X != cam.MinX || cam.Y != cam.MinY {
		t.Fatalf("SetPosition clamp failed: got (%d, %d), want (%d, %d)", cam.X, cam.Y, cam.MinX, cam.MinY)
	}
	cam.Approach(500<<9, 400<<9, 4)
	if cam.X <= cam.MinX || cam.Y <= cam.MinY {
		t.Fatalf("Approach did not advance camera: (%d, %d)", cam.X, cam.Y)
	}
	cam.StartShake(4)
	cam.StepShake(7, 0)
	if cam.ShakeTimer != 3 {
		t.Fatalf("ShakeTimer = %d, want 3", cam.ShakeTimer)
	}

	var sc Scroller2D
	sc.Reset(chibiten.PlaneA, 30, 15)
	tx, ty := cam.CenterTile()
	dC, dR := sc.SyncCenter(nil, nil, tx, ty)
	if dC != 0 || dR != 0 || !sc.Inited {
		t.Fatalf("initial SyncCenter got (%d,%d,inited=%v)", dC, dR, sc.Inited)
	}
	dC, dR = sc.SyncCenter(nil, nil, tx+2, ty-1)
	if dC != 2 || dR != -1 {
		t.Fatalf("SyncCenter delta got (%d,%d), want (2,-1)", dC, dR)
	}
}

func TestStrictHardwareGoCheckAndBuildScroller2D(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(wd)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./tilemap"); err != nil {
		t.Fatalf("chibiten check ./tilemap failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module scroller2dcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/tilemap"
)

type game struct {
	sc  tilemap.Scroller2D
	cam tilemap.Camera2D
	m   tilemap.MetatileMap
	bb  [256]uint16
}

var g game
var mapData = [64]byte{1, 1, 1, 1}

func (g *game) Step(scr *chibiten.Screen) error {
	if !g.sc.Inited {
		g.m = tilemap.MetatileMap{
			WidthBlocks:  8,
			HeightBlocks: 8,
			Data:         mapData[:],
			BlockBase:    g.bb[:],
		}
		g.sc.Reset(chibiten.PlaneA, 30, 15)
		g.sc.FillFull(scr, &g.m, 4, 4)
	}
	g.cam.SubShift = 9
	g.cam.Approach(64<<9, 64<<9, 4)
	tx, ty := g.cam.CenterTile()
	_, _ = g.sc.SyncCenter(scr, &g.m, tx, ty)
	sx, sy := g.cam.TopLeftPx()
	scr.SetScroll(chibiten.PlaneA, -sx, sy)
	scr.Commit()
	return nil
}

func (g *game) Layout(w, h int) (int, int) { return 320, 224 }

func main() {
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
		Title:  "SCROLLER2D TEST",
	}, "."); err != nil {
		t.Fatalf("compiler.Build failed:\n%v", err)
	}
}
