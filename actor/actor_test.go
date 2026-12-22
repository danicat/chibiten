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

package actor

import (
	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
	"os"
	"path/filepath"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cur := wd
	for {
		if _, err := os.Stat(filepath.Join(cur, "go.mod")); err == nil {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			t.Fatalf("could not find go.mod from %s", wd)
		}
		cur = parent
	}
}

func testStepMover(p *Pool, idx uint8) {
	a := &p.Actors[idx]
	a.User[0]++
	if a.Timer == 0 {
		a.State = 99
	}
}

func testStepDespawner(p *Pool, idx uint8) {
	if p.Actors[idx].Timer == 0 {
		p.Despawn(idx)
	}
}

var testHandlers = [2]HandlerFunc{testStepMover, testStepDespawner}

func TestPoolSpawnIntegrateDispatchAndCull(t *testing.T) {
	var p Pool
	p.Init(32)

	i0 := p.Spawn(0, 100, 80, 0)
	i1 := p.Spawn(0, 120, 80, FlagPersistent|FlagNoIntegrate)
	i2 := p.Spawn(1, 140, 80, FlagPersistent)
	if i0 != 0 || i1 != 1 || i2 != 2 {
		t.Fatalf("unexpected slot indices: %d, %d, %d", i0, i1, i2)
	}
	if p.ActiveCount != 3 || p.HighWater != 3 {
		t.Fatalf("got ActiveCount=%d HighWater=%d, want (3,3)", p.ActiveCount, p.HighWater)
	}

	p.Actors[i0].SetVel(fixed.FromInt(20), 0)
	p.Actors[i0].Timer = 2
	p.Actors[i1].SetVel(fixed.FromInt(20), 0)
	p.Actors[i2].Timer = 2

	// Tick 1: i0 moves to 120, timer 2->1; i1 does not integrate (FlagNoIntegrate).
	p.Update(testHandlers[:], 0, 0, 256, 224)
	if p.Actors[i0].WorldX() != 120 || p.Actors[i0].User[0] != 1 {
		t.Fatalf("tick1 i0 x=%d user0=%d, want (120,1)", p.Actors[i0].WorldX(), p.Actors[i0].User[0])
	}
	if p.Actors[i1].WorldX() != 120 {
		t.Fatalf("tick1 FlagNoIntegrate moved i1 to %d, want 120", p.Actors[i1].WorldX())
	}

	// Tick 2: i2 timer hits 0 and handler despawns it -> HighWater shrinks to 2.
	p.Update(testHandlers[:], 0, 0, 256, 224)
	if p.Actors[i2].Active {
		t.Fatal("expected i2 to despawn on timer 0")
	}
	if p.ActiveCount != 2 || p.HighWater != 2 {
		t.Fatalf("got ActiveCount=%d HighWater=%d, want (2,2)", p.ActiveCount, p.HighWater)
	}
	if p.Actors[i0].State != 99 {
		t.Fatalf("expected i0 handler state 99 when timer reached 0, got %d", p.Actors[i0].State)
	}

	// Move i0 far past camX + viewW + margin (256+32 = 288) -> auto-culled while persistent i1 survives.
	p.Actors[i0].SetPos(290, 80)
	p.Update(testHandlers[:], 0, 0, 256, 224)
	if p.Actors[i0].Active {
		t.Fatal("expected non-persistent offscreen i0 to be culled")
	}
	if !p.Actors[i1].Active || p.HighWater != 2 || p.ActiveCount != 1 {
		t.Fatalf("unexpected state after cull: i1.Active=%v ActiveCount=%d HighWater=%d", p.Actors[i1].Active, p.ActiveCount, p.HighWater)
	}
}

func TestPoolSyncSpawnsNoDuplicate(t *testing.T) {
	spawns := []SpawnPoint{
		{WorldX: 100, WorldY: 50, TypeID: 0, Param: 7, User: [4]int16{10, 200}},
		{WorldX: 500, WorldY: 60, TypeID: 1, Param: 3, Flags: FlagPersistent},
	}
	var p Pool
	p.Init(64)

	p.SyncSpawns(spawns, 0, 256, 32)
	if p.ActiveCount != 1 {
		t.Fatalf("expected 1 spawn in initial window, got %d", p.ActiveCount)
	}
	if p.Actors[0].State != 7 || p.Actors[0].User[0] != 10 || p.Actors[0].User[1] != 200 {
		t.Fatalf("spawn attributes mismatch: %+v", p.Actors[0])
	}

	// Re-syncing at same camera must NOT duplicate spawn[0].
	p.SyncSpawns(spawns, 0, 256, 32)
	if p.ActiveCount != 1 {
		t.Fatalf("SyncSpawns duplicated spawn[0]: ActiveCount=%d", p.ActiveCount)
	}

	// Pan camera near x=500 -> spawn[1] activates once.
	p.SyncSpawns(spawns, 240, 256, 32)
	if p.ActiveCount != 2 {
		t.Fatalf("expected spawn[1] to activate at camX=240, ActiveCount=%d", p.ActiveCount)
	}
}

func TestPoolAABBOverlap(t *testing.T) {
	var p Pool
	p.Init(64)

	a := p.Spawn(0, 100, 100, FlagPersistent)
	b := p.Spawn(0, 120, 110, FlagPersistent)
	p.Actors[a].Box = Box{OffX: 4, OffY: 4, W: 24, H: 24} // [104,104..128,128]
	p.Actors[b].Box = Box{OffX: 0, OffY: 0, W: 16, H: 16} // [120,110..136,126]

	if !p.Overlaps(uint8(a), uint8(b)) {
		t.Fatal("expected actors a and b to overlap")
	}
	if !p.OverlapsRect(uint8(a), 127, 127, 140, 140) {
		t.Fatal("expected OverlapsRect hit")
	}
	if p.OverlapsRect(uint8(a), 128, 128, 140, 140) {
		t.Fatal("expected touching edges not to overlap")
	}
}

func TestStrictHardwareGoCheckAndBuildActor(t *testing.T) {
	root := repoRoot(t)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./actor"); err != nil {
		t.Fatalf("chibiten check ./actor failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module actorcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/actor"
	"github.com/danicat/chibiten/fixed"
)

func stepPatrol(p *actor.Pool, idx uint8) {
	a := &p.Actors[idx]
	if a.WorldX() >= a.User[1] {
		a.VX = fixed.FromInt(-1)
		a.SetFlipH(true)
	} else if a.WorldX() <= a.User[0] {
		a.VX = fixed.One16
		a.SetFlipH(false)
	}
}

func stepShot(p *actor.Pool, idx uint8) {
	if p.Actors[idx].Timer == 0 {
		p.Despawn(idx)
	}
}

var handlers = [2]actor.HandlerFunc{stepPatrol, stepShot}

var spawns = [2]actor.SpawnPoint{
	{WorldX: 64, WorldY: 120, TypeID: 0, Flags: actor.FlagPersistent, User: [4]int16{32, 160}},
	{WorldX: 80, WorldY: 320, TypeID: 0, Flags: actor.FlagPersistent},
}

type game struct {
	pool      actor.Pool
	collected actor.CollectedMask
	inited    bool
}

var g game

func (g *game) Update() error {
	if !g.inited {
		g.inited = true
		g.pool.Init(64)
		g.collected.ResetCollected()
		g.collected.MarkCollected(0)
	}
	g.pool.SyncSpawns(spawns[:], 0, 256, 32)
	if g.collected.IsCollected(0) {
		g.pool.SyncSpawns2D(spawns[:], 0, 200, 320, 224, 32)
	}
	g.pool.SyncSpawns2DWithMask(spawns[:], &g.collected, 0, 0, 320, 224, 32)
	g.pool.Update(handlers[:], 0, 0, 256, 224)
	return nil
}

func (g *game) Draw(scr *chibiten.Screen) {}

func (g *game) Layout(w, h int) (int, int) { return 256, 224 }

func main() {
	_ = chibiten.Run(&g)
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
		Title:  "ACTOR CHECK",
	}, "."); err != nil {
		t.Fatalf("compiler.Build Mega Drive failed:\n%v", err)
	}
}
