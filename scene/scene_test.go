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

package scene

import (
	"github.com/danicat/chibiten"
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

type fadeTestGame struct {
	fader      Fader
	inited     bool
	frame      uint16
	triggerOut bool
	holdFade   bool
	outDone    bool
}

func (g *fadeTestGame) Update() error {
	g.frame++
	return nil
}

func (g *fadeTestGame) Draw(scr *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		scr.SetDisplayMode(true, false)
		scr.SetVRAMLayout(0xC000, 0xE000, 0xD800, 0xD000, 0xD400)
		scr.SetPlaneSize(chibiten.PlaneSize64x32)
		scr.Commit()
		var pal [chibiten.PaletteColors]chibiten.Color
		pal[1] = 0x0EEE
		g.fader.StartIn(scr, &pal, 1)
		scr.SetDisplayEnabled(true)
	}
	if g.triggerOut {
		g.triggerOut = false
		g.fader.StartOut(scr, 1)
	}
	if g.fader.Step(scr, g.holdFade) {
		g.outDone = true
	}
}

func (g *fadeTestGame) Layout(w, h int) (int, int) { return 256, 224 }

type transFadeGame struct {
	fader  Fader
	step   int
	inited bool
}

func (g *transFadeGame) Update() error { return nil }

func (g *transFadeGame) Draw(scr *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		scr.SetDisplayMode(true, false)
		scr.SetVRAMLayout(0xC000, 0xE000, 0xD800, 0xD000, 0xD400)
		scr.SetPlaneSize(chibiten.PlaneSize64x32)
		scr.Commit()
		var want [chibiten.PaletteColors]chibiten.Color
		want[2] = 0x0642
		g.fader.SetPalette(&want)
		g.fader.Apply(scr)
		scr.SetDisplayEnabled(true)
	}
	if g.step == 1 {
		g.step = 2
		var srcPal, dstPal [chibiten.PaletteColors]chibiten.Color
		srcPal[1] = 0x0EEE
		dstPal[1] = 0x0246
		g.fader.StartTransition(scr, &srcPal, &dstPal, 1)
	}
	_ = g.fader.Step(scr, false)
}

func (g *transFadeGame) Layout(w, h int) (int, int) { return 256, 224 }

func TestFaderStartTransitionAndApply(t *testing.T) {
	tg := &transFadeGame{}
	h := chibiten.NewHeadlessHost(tg)
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if tg.fader.ActivePal[2] != 0x0642 {
		t.Fatalf("ActivePal[2] = 0x%04X, want 0x0642", tg.fader.ActivePal[2])
	}
	tg.step = 1
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if !tg.fader.Active() || tg.fader.FadingOut() || tg.fader.ActivePal[1] != 0x0246 {
		t.Fatalf("unexpected StartTransition state: active=%v fadingOut=%v pal1=0x%04X",
			tg.fader.Active(), tg.fader.FadingOut(), tg.fader.ActivePal[1])
	}
	for i := 0; i < 20 && tg.fader.Active(); i++ {
		if err := h.Step(0, 0); err != nil {
			t.Fatal(err)
		}
	}
	if tg.fader.Busy() {
		t.Fatalf("expected transition fade idle after stepping")
	}
}

func TestFaderInAndOut(t *testing.T) {
	tg := &fadeTestGame{}
	h := chibiten.NewHeadlessHost(tg)
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20 && tg.fader.Active(); i++ {
		if err := h.Step(0, 0); err != nil {
			t.Fatal(err)
		}
		if tg.outDone {
			t.Fatal("fade-in completion must not report fade-out done")
		}
	}
	if tg.fader.Busy() {
		t.Fatalf("expected fader idle after fade-in, active=%v fadingOut=%v", tg.fader.Active(), tg.fader.FadingOut())
	}

	// StartOut with holdFade must pause, then complete once hold released.
	tg.triggerOut = true
	tg.holdFade = true
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if !tg.fader.FadingOut() || !tg.fader.Busy() || tg.outDone {
		t.Fatalf("expected StartOut held: active=%v fadingOut=%v outDone=%v", tg.fader.Active(), tg.fader.FadingOut(), tg.outDone)
	}
	tg.holdFade = false
	for i := 0; i < 20 && !tg.outDone; i++ {
		if err := h.Step(0, 0); err != nil {
			t.Fatal(err)
		}
	}
	if !tg.outDone || tg.fader.Busy() {
		t.Fatalf("expected fade-out completion, outDone=%v busy=%v", tg.outDone, tg.fader.Busy())
	}
}

func TestDirectorAndStateLifecycle(t *testing.T) {
	var st State
	st.Reset(1)
	if st.After(2, 5) || st.ID != 1 || st.Timer != 1 {
		t.Fatalf("tick 1 got (%d,%d), want (1,1)", st.ID, st.Timer)
	}
	if !st.After(2, 5) || st.ID != 5 || st.Timer != 0 {
		t.Fatalf("tick 2 got (%d,%d), want (5,0)", st.ID, st.Timer)
	}

	var dir Director
	dir.Start(0)
	step := dir.Advance(nil, false)
	if !step.DoEnter || step.EnterMode != 0 || !step.DoStep {
		t.Fatalf("initial Advance = %+v", step)
	}
	dir.GoImmediate(1)
	imm := dir.FlushImmediate()
	if !imm.DoExit || imm.ExitMode != 0 || !imm.DoEnter || imm.EnterMode != 1 {
		t.Fatalf("FlushImmediate = %+v", imm)
	}
	step = dir.Advance(nil, false)
	if step.DoEnter || !step.DoStep || step.Mode != 1 {
		t.Fatalf("post-immediate Advance = %+v", step)
	}

	dir.Go(2, FadeOut(2))
	step = dir.Advance(nil, false)
	if step.DoStep || !dir.Transitioning() {
		t.Fatalf("fade start Advance = %+v", step)
	}
}

func TestStrictHardwareGoCheckAndBuildScene(t *testing.T) {
	root := repoRoot(t)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./scene"); err != nil {
		t.Fatalf("chibiten check ./scene failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module scenecheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/scene"
)

type game struct {
	fader  scene.Fader
	dir    scene.Director
	st     scene.State
	wipe   scene.Wipe
	frame  uint16
	inited bool
}

var g game

func (g *game) Update() error {
	g.frame++
	_ = g.st.After(10, 2)
	return nil
}

func (g *game) Draw(scr *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		g.dir.Start(0)
		var pal, alt [chibiten.PaletteColors]chibiten.Color
		pal[1] = 0x0EEE
		alt[1] = 0x0444
		g.fader.SetPalette(&pal)
		g.fader.Apply(scr)
		g.fader.StartTransition(scr, &pal, &alt, 2)
		g.fader.StartIn(scr, &pal, 2)
		g.wipe.StartIn(scene.WipeRight, scene.WipeConfig{Tile0: 1, Tile1: 17, Tile2: 33, HighPrio: true})
	}
	scr.ClearSprites()
	g.wipe.Draw(scr)
	g.wipe.Step()
	_ = g.dir.Advance(scr, false)
	_ = g.dir.FlushImmediate()
	_ = g.fader.Step(scr, false)
	scr.Commit()
}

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
		Title:  "SCENE CHECK",
	}, "."); err != nil {
		t.Fatalf("compiler.Build Mega Drive failed:\n%v", err)
	}
}
