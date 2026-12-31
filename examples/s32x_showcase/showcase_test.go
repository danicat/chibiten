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

//go:build !chibiten_console

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/examples/s32x_showcase/render"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/mdtest/libretro"
)

func TestS32XShowcaseDesktopAllActs(t *testing.T) {
	var app showcaseApp
	host := chibiten.NewHeadlessHostFrame(&app)
	defer func() {
		if app.surf != nil {
			app.surf.Detach()
		}
	}()

	// Step through key frames in Act 0 (Packed8), Act 1 (Direct15), and Act 2 (RLE).
	for _, targetTick := range []uint32{5, render.Act0Frames + 5, render.Act0Frames + render.Act1Frames + 5} {
		for app.tick <= targetTick {
			if err := host.Step(0, 0); err != nil {
				t.Fatalf("Step(tick=%d): %v", app.tick, err)
			}
		}
	}
}

func TestS32XShowcaseBuildAndVerify(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	repoRoot := filepath.Clean(filepath.Join(wd, "..", ".."))

	if _, err := compiler.Check32XMulti(compiler.S32XMultiCheckConfig{
		Dir:           repoRoot,
		MainPackage:   "./examples/s32x_showcase/main68k",
		MasterPackage: "./examples/s32x_showcase/master",
		SlavePackage:  "./examples/s32x_showcase/slave",
	}); err != nil {
		t.Fatalf("Check32XMulti: %v", err)
	}

	res, err := compiler.Build(compiler.BuildConfig{
		Target:            compiler.Target32X,
		S32XMode:          compiler.S32XModeMultiCPU,
		S32XMainPackage:   "./examples/s32x_showcase/main68k",
		S32XMasterPackage: "./examples/s32x_showcase/master",
		S32XSlavePackage:  "./examples/s32x_showcase/slave",
		Dir:               repoRoot,
		Title:             "CHIBITEN 32X SHOWCASE",
	})
	if err != nil {
		t.Fatalf("compiler.Build(32x showcase): %v", err)
	}

	if !libretro.Supported() || libretro.Default32XCorePath() == "" {
		t.Skip("picodrive_libretro not available")
	}
	romPath := filepath.Join(t.TempDir(), "s32x_showcase.32x")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatalf("write ROM: %v", err)
	}

	const verifyFrames = 600
	rep, err := libretro.Run(libretro.Config{
		ContentPath: romPath,
		Frames:      verifyFrames,
	})
	if err != nil {
		t.Fatalf("libretro.Run: %v", err)
	}
	if rep.NonBlackFrames < verifyFrames-30 {
		t.Fatalf("expected animated non-black frames, got %d/%d", rep.NonBlackFrames, rep.FramesRun)
	}
	// Direct Color act produces far more than Genesis's 61-color limit.
	if rep.UniqueColorsPeak <= 500 {
		t.Fatalf("expected >500 peak colors from 32X Direct15 VDP, got %d", rep.UniqueColorsPeak)
	}
	if rep.UniqueFrames < 100 {
		t.Fatalf("expected smooth animation (>=100 unique frames), got %d", rep.UniqueFrames)
	}
}
