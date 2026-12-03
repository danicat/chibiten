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

package actor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
)

func TestPoolSyncSpawns2DVerticalAndHorizontalCulling(t *testing.T) {
	spawns := []SpawnPoint{
		{WorldX: 100, WorldY: 100, TypeID: 1, Param: 10, User: [4]int16{1, 2, 3, 4}},
		{WorldX: 100, WorldY: 400, TypeID: 2, Param: 20}, // same X, far below camera
		{WorldX: 500, WorldY: 100, TypeID: 3, Param: 30}, // same Y, far right of camera
		{WorldX: 352, WorldY: 256, TypeID: 4, Param: 40}, // exact bottom-right margin edge (320+32, 224+32)
	}

	var p Pool
	p.Init(64)

	// Camera at (0, 0), view 320x224, margin 32 => active box [-32..352] x [-32..256].
	p.SyncSpawns2D(spawns, 0, 0, 320, 224, 32)
	if p.ActiveCount != 2 {
		t.Fatalf("expected 2 spawns in 2D window (0 and 3), got %d", p.ActiveCount)
	}
	if p.Actors[0].TypeID != 1 || p.Actors[0].State != 10 || p.Actors[0].SpawnIdx != 0 {
		t.Fatalf("unexpected actor[0]: %+v", p.Actors[0])
	}
	if p.Actors[1].TypeID != 4 || p.Actors[1].State != 40 || p.Actors[1].SpawnIdx != 3 {
		t.Fatalf("unexpected actor[1]: %+v", p.Actors[1])
	}

	// Re-syncing at same camera must not duplicate.
	p.SyncSpawns2D(spawns, 0, 0, 320, 224, 32)
	if p.ActiveCount != 2 {
		t.Fatalf("SyncSpawns2D duplicated spawns: ActiveCount=%d", p.ActiveCount)
	}

	// Scroll vertically down to camY=224 => spawn[1] at Y=400 enters [192..480].
	p.SyncSpawns2D(spawns, 0, 224, 320, 224, 32)
	if p.ActiveCount != 3 {
		t.Fatalf("expected vertical scroll to activate spawn[1], ActiveCount=%d", p.ActiveCount)
	}
	if p.Actors[2].TypeID != 2 || p.Actors[2].SpawnIdx != 1 {
		t.Fatalf("unexpected vertical spawn: %+v", p.Actors[2])
	}

	// Scroll right to camX=220, camY=0 => spawn[2] at (500, 100) enters [188..572] x [-32..256].
	p.SyncSpawns2D(spawns, 220, 0, 320, 224, 32)
	if p.ActiveCount != 4 {
		t.Fatalf("expected horizontal scroll to activate spawn[2], ActiveCount=%d", p.ActiveCount)
	}
}

func TestCollectedMaskAll256FlagsAndSyncWithMask(t *testing.T) {
	var mask CollectedMask

	// Verify all 256 bits initially clear.
	for i := 0; i < MaxCollectedFlags; i++ {
		if mask.IsCollected(uint8(i)) {
			t.Fatalf("bit %d unexpectedly set on zero CollectedMask", i)
		}
	}

	// Set word boundary and arbitrary bits across all 8 uint32 words.
	testIDs := []uint8{0, 1, 31, 32, 63, 64, 95, 96, 127, 128, 191, 224, 254, 255}
	for _, id := range testIDs {
		mask.MarkCollected(id)
	}
	for i := 0; i < MaxCollectedFlags; i++ {
		want := false
		for _, id := range testIDs {
			if uint8(i) == id {
				want = true
				break
			}
		}
		if got := mask.IsCollected(uint8(i)); got != want {
			t.Fatalf("IsCollected(%d) = %v, want %v", i, got, want)
		}
	}

	mask.ClearCollected(128)
	if mask.IsCollected(128) || !mask.IsCollected(127) {
		t.Fatal("ClearCollected(128) failed or clobbered neighbor bit")
	}

	// Verify SyncSpawns2DWithMask skips collected items even after Pool.Clear().
	spawns := []SpawnPoint{
		{WorldX: 64, WorldY: 64, TypeID: 10},
		{WorldX: 96, WorldY: 64, TypeID: 11},
	}
	var p Pool
	p.Init(64)
	mask.ResetCollected()
	mask.MarkCollected(0)

	p.SyncSpawns2DWithMask(spawns, &mask, 0, 0, 320, 224, 16)
	if p.ActiveCount != 1 || p.Actors[0].TypeID != 11 || p.Actors[0].SpawnIdx != 1 {
		t.Fatalf("expected only uncollected spawn[1], got count=%d actor0=%+v", p.ActiveCount, p.Actors[0])
	}

	// ResetCollected allows spawn[0] again after ResetSpawns.
	mask.ResetCollected()
	for i := 0; i < MaxCollectedFlags; i++ {
		if mask.IsCollected(uint8(i)) {
			t.Fatalf("bit %d still set after ResetCollected", i)
		}
	}
	p.Clear()
	p.SyncSpawns2DWithMask(spawns, &mask, 0, 0, 320, 224, 16)
	if p.ActiveCount != 2 {
		t.Fatalf("expected both spawns after ResetCollected, got %d", p.ActiveCount)
	}
}

func TestStrictHardwareGoCheckAndBuildSpawns2D(t *testing.T) {
	root := repoRoot(t)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./actor"); err != nil {
		t.Fatalf("chibiten check ./actor failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module spawns2dcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/actor"
)

var towerSpawns = [2]actor.SpawnPoint{
	{WorldX: 80, WorldY: 64, TypeID: 0, Flags: actor.FlagPersistent},
	{WorldX: 80, WorldY: 320, TypeID: 0, Flags: actor.FlagPersistent},
}

type game struct {
	pool      actor.Pool
	collected actor.CollectedMask
	inited    bool
}

var g game

func (g *game) Step(scr *chibiten.Screen) error {
	if !g.inited {
		g.inited = true
		g.pool.Init(64)
		g.collected.ResetCollected()
		g.collected.MarkCollected(0)
	}
	if g.collected.IsCollected(0) {
		g.pool.SyncSpawns2D(towerSpawns[:], 0, 200, 320, 224, 32)
	}
	g.pool.SyncSpawns2DWithMask(towerSpawns[:], &g.collected, 0, 0, 320, 224, 32)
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
		Title:  "SPAWNS2D TEST",
	}, "."); err != nil {
		t.Fatalf("compiler.Build Mega Drive failed:\n%v", err)
	}
}
