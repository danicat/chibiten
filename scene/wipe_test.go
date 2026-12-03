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

package scene

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
)

func TestWipeLifecycleAndDirections(t *testing.T) {
	var w Wipe
	cfg := WipeConfig{
		Tile0:    10,
		Tile1:    26,
		Tile2:    42,
		HighPrio: true,
	}

	w.StartIn(WipeLeft, cfg)
	if !w.Active || !w.FadeIn || w.MaxStep != 26 {
		t.Fatalf("StartIn state mismatch: %+v", w)
	}
	var scr chibiten.Screen
	steps := 0
	for w.Active {
		scr.ClearSprites()
		w.Draw(&scr)
		if scr.SpriteCount() != 21 {
			t.Fatalf("horizontal wipe step %d emitted %d sprites, want 21", steps, scr.SpriteCount())
		}
		if w.Step() {
			break
		}
		steps++
	}
	if w.Active || steps != 26 {
		t.Fatalf("wipe finished after %d steps (active=%v), want 26 (false)", steps, w.Active)
	}

	// Vertical wipe with 5 columns (15 sprites).
	vCfg := WipeConfig{
		Tile0:      10,
		Tile1:      26,
		Tile2:      42,
		VertStartX: 160,
		VertCols:   5,
	}
	w.StartOut(WipeUp, vCfg)
	if w.MaxStep != 20 {
		t.Fatalf("vertical MaxStep = %d, want 20", w.MaxStep)
	}
	scr.ClearSprites()
	w.Draw(&scr)
	if scr.SpriteCount() != 15 {
		t.Fatalf("vertical wipe emitted %d sprites, want 15", scr.SpriteCount())
	}

	// Window-only mode emits zero sprites.
	w.StartOut(WipeRight, WipeConfig{})
	scr.ClearSprites()
	w.Draw(&scr)
	if scr.SpriteCount() != 0 {
		t.Fatalf("window-only wipe emitted %d sprites, want 0", scr.SpriteCount())
	}
}

func TestStrictHardwareGoCheckAndBuildWipe(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(wd)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./scene"); err != nil {
		t.Fatalf("chibiten check ./scene failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module wipecheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/scene"
)

type game struct {
	wipe scene.Wipe
	init bool
}

var g game

func (g *game) Step(scr *chibiten.Screen) error {
	if !g.init {
		g.init = true
		g.wipe.StartIn(scene.WipeRight, scene.WipeConfig{Tile0: 1, Tile1: 17, Tile2: 33, HighPrio: true})
	}
	scr.ClearSprites()
	g.wipe.Draw(scr)
	g.wipe.Step()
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
		Title:  "WIPE TEST",
	}, "."); err != nil {
		t.Fatalf("compiler.Build failed:\n%v", err)
	}
}
