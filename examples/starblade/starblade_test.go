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
)

func TestStarbladeHeadlessGameplayAndSRAM(t *testing.T) {
	var g starbladeGame
	host := chibiten.NewHeadlessHost(&g)

	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 0: %v", err)
	}
	startX := g.shipX

	// Hold Right + Fire A and verify ship moves, spawns a bullet, and renders non-blank pixels.
	for f := 0; f < 10; f++ {
		if err := host.Step(input.BtnRight|input.BtnA, 0); err != nil {
			t.Fatalf("Step frame %d: %v", f, err)
		}
	}
	if g.shipX <= startX {
		t.Fatalf("expected ship to move right: start=%d now=%d", startX.Int(), g.shipX.Int())
	}
	activeBullets := 0
	for i := range g.bullets {
		if g.bullets[i].active {
			activeBullets++
		}
	}
	if activeBullets == 0 {
		t.Fatal("expected active bullet after firing BtnA")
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

	// Verify SRAM high score round-trip via HeadlessHost SRAM bytes.
	g.score = 1500
	g.saveHighScore()
	saved := host.SRAMBytes()

	var g2 starbladeGame
	host2 := chibiten.NewHeadlessHost(&g2)
	host2.LoadSRAMBytes(saved)
	if err := host2.Step(0, 0); err != nil {
		t.Fatalf("Step reload: %v", err)
	}
	if g2.highScore != 1500 {
		t.Fatalf("SRAM high score round-trip got %d, want 1500", g2.highScore)
	}
}

func TestStarbladeCheckAndBuildMegaDriveROM(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	if _, err := mdtest.Check(repoRoot, "./examples/starblade"); err != nil {
		t.Fatalf("chibiten check ./examples/starblade failed:\n%v", err)
	}
	res, err := mdtest.BuildMegaDrive(repoRoot, "./examples/starblade")
	if err != nil {
		t.Fatalf("BuildMegaDrive(./examples/starblade) failed:\n%v", err)
	}
	if len(res.ROM) < 0x400 {
		t.Fatalf("ROM unexpectedly small: %d bytes", len(res.ROM))
	}
	t.Logf("Starblade ROM: %d B (code=%d rodata=%d bss=%d)", len(res.ROM), res.CodeBytes, res.RodataBytes, res.BSSBytes)

	// Verify 60.0 FPS execution in BlastEm when available on PATH.
	romPath := filepath.Join(t.TempDir(), "starblade.md")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatal(err)
	}
	codeBase, err := res.CodeBase()
	if err != nil {
		t.Fatalf("CodeBase: %v", err)
	}
	updateSym, ok := res.CodeSymbol("github.com/danicat/chibiten/examples/starblade.(*main.starbladeGame).Update")
	if !ok {
		t.Fatal("missing starbladeGame.Update symbol")
	}
	perf, err := mdtest.VerifyBlastEm60FPS(romPath, codeBase+updateSym, 15, 65)
	if err != nil {
		t.Fatalf("BlastEm 60 FPS check failed: %v", err)
	}
	t.Logf("BlastEm Starblade 60 FPS: steadyFPS=%.2f (frames=%d, vblanks=%d, slow=%d)",
		perf.SteadyFPS, perf.Frames, perf.VBlanks, perf.SlowFrames)
	if perf.SlowFrames > 0 || perf.SteadyFPS < 59.0 {
		t.Fatalf("Starblade BlastEm dropped frames: %+v", perf)
	}

	// Optional screenshot & animated GIF capture when CHIBITEN_CAPTURE_DIR is set.
	if capDir := os.Getenv("CHIBITEN_CAPTURE_DIR"); capDir != "" {
		var g starbladeGame
		host := chibiten.NewHeadlessHost(&g)
		var gifFrames [][]byte
		var shot []byte
		for f := 0; f < 260; f++ {
			var pad input.Button
			if f >= 198 && f < 222 {
				// Charge plasma beam on BtnB while approaching the mini-boss.
				pad |= input.BtnB
			} else {
				pad |= input.BtnA
			}
			if f%60 < 22 {
				pad |= input.BtnUp
			} else if f%60 < 44 {
				pad |= input.BtnDown
			}
			if f > 30 && f < 65 {
				pad |= input.BtnRight
			} else if f > 95 && f < 125 {
				pad |= input.BtnLeft
			}
			if err := host.Step(pad, 0); err != nil {
				t.Fatalf("capture frame %d: %v", f, err)
			}
			if f == 230 {
				shot = append([]byte(nil), host.VDP.FrameRGBA[:]...)
			}
			if f >= 16 && f%3 == 0 {
				gifFrames = append(gifFrames, append([]byte(nil), host.VDP.FrameRGBA[:]...))
			}
		}
		if err := mdtest.WriteScaledPNG(filepath.Join(capDir, "starblade_screenshot.png"), shot, 320, 224, 2); err != nil {
			t.Fatalf("WriteScaledPNG: %v", err)
		}
		if err := mdtest.WriteScaledGIF(filepath.Join(capDir, "starblade_gameplay.gif"), gifFrames, 320, 224, 2, 3); err != nil {
			t.Fatalf("WriteScaledGIF: %v", err)
		}
	}
}
