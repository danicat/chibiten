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

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/mdtest"
	"github.com/danicat/chibiten/physics"
)

func TestRelicRunHeadlessMovementSlopeAndCollectible(t *testing.T) {
	var g relicRunGame
	host := chibiten.NewHeadlessHost(&g)

	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 0: %v", err)
	}
	startX := heroBody.X >> physics.SubShift9

	// Run right across the first gem (x=112) and up the 45-degree slope (x=144..159).
	for f := 0; f < 65; f++ {
		if err := host.Step(input.BtnRight, 0); err != nil {
			t.Fatalf("Step frame %d: %v", f, err)
		}
	}

	nowX := heroBody.X >> physics.SubShift9
	nowY := heroBody.Y >> physics.SubShift9
	if nowX <= startX+80 {
		t.Fatalf("expected player to run right: startX=%d nowX=%d", startX, nowX)
	}
	if g.relics == 0 {
		t.Fatal("expected player to collect at least one relic gem")
	}
	if nowY >= 176 {
		t.Fatalf("expected player to climb 45-deg slope plateau (Y < 176), got Y=%d at X=%d", nowY, nowX)
	}

	nonZero := 0
	for i := 0; i < len(host.VDP.FrameRGBA); i += 4 {
		if host.VDP.FrameRGBA[i] != 0 || host.VDP.FrameRGBA[i+1] != 0 || host.VDP.FrameRGBA[i+2] != 0 {
			nonZero++
		}
	}
	if nonZero < 500 {
		t.Fatalf("expected non-blank rendered frame, got only %d non-black pixels", nonZero)
	}
}

func TestRelicRunCheckAndBuildMegaDriveROM(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	if _, err := mdtest.Check(repoRoot, "./examples/relicrun"); err != nil {
		t.Fatalf("chibiten check ./examples/relicrun failed:\n%v", err)
	}
	res, err := mdtest.BuildMegaDrive(repoRoot, "./examples/relicrun")
	if err != nil {
		t.Fatalf("BuildMegaDrive(./examples/relicrun) failed:\n%v", err)
	}
	if len(res.ROM) < 0x400 {
		t.Fatalf("ROM unexpectedly small: %d bytes", len(res.ROM))
	}
	t.Logf("Relic Run ROM: %d B (code=%d rodata=%d bss=%d)", len(res.ROM), res.CodeBytes, res.RodataBytes, res.BSSBytes)

	// Verify 60.0 FPS execution in BlastEm when available on PATH.
	romPath := filepath.Join(t.TempDir(), "relicrun.md")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatal(err)
	}
	codeBase, err := res.CodeBase()
	if err != nil {
		t.Fatalf("CodeBase: %v", err)
	}
	updateSym, ok := res.CodeSymbol("github.com/danicat/chibiten/examples/relicrun.(*main.relicRunGame).Update")
	if !ok {
		t.Fatal("missing relicRunGame.Update symbol")
	}
	perf, err := mdtest.VerifyBlastEm60FPS(romPath, codeBase+updateSym, 15, 65)
	if err != nil {
		t.Fatalf("BlastEm 60 FPS check failed: %v", err)
	}
	t.Logf("BlastEm Relic Run 60 FPS: steadyFPS=%.2f (frames=%d, vblanks=%d, slow=%d)",
		perf.SteadyFPS, perf.Frames, perf.VBlanks, perf.SlowFrames)
	if perf.SlowFrames > 0 || perf.SteadyFPS < 59.0 {
		t.Fatalf("Relic Run BlastEm dropped frames: %+v", perf)
	}

	// Optional screenshot & animated GIF capture when CHIBITEN_CAPTURE_DIR is set.
	if capDir := os.Getenv("CHIBITEN_CAPTURE_DIR"); capDir != "" {
		var g relicRunGame
		host := chibiten.NewHeadlessHost(&g)
		var gifFrames [][]byte
		var shot []byte
		for f := 0; f < 180; f++ {
			pad := input.BtnRight
			if f == 22 || f == 78 || f == 125 || f == 155 {
				pad |= input.BtnA // jump onto slopes, over patrol, and onto one-way platform
			}
			if err := host.Step(pad, 0); err != nil {
				t.Fatalf("capture frame %d: %v", f, err)
			}
			if f == 85 {
				shot = append([]byte(nil), host.VDP.FrameRGBA[:]...)
			}
			if f%2 == 0 {
				gifFrames = append(gifFrames, append([]byte(nil), host.VDP.FrameRGBA[:]...))
			}
		}
		if err := mdtest.WriteScaledPNG(filepath.Join(capDir, "relicrun_screenshot.png"), shot, 320, 224, 2); err != nil {
			t.Fatalf("WriteScaledPNG: %v", err)
		}
		if err := mdtest.WriteScaledGIF(filepath.Join(capDir, "relicrun_gameplay.gif"), gifFrames, 320, 224, 2, 3); err != nil {
			t.Fatalf("WriteScaledGIF: %v", err)
		}
	}
}
