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
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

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
	if testing.Short() {
		t.Skip("skipping BlastEm emulator verification in -short mode")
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

	// Verify BlastEm active-gameplay 60 FPS stress test with real controller inputs
	// (8-way movement, rapid BtnA laser fire, charged BtnB plasma beams, waves,
	// Dreadnought mini-boss, and Z80 CSB music + SFX) over 340 measured frames.
	padCurrAddr, ok := res.WRAMSymbol("github.com/danicat/chibiten/internal/engine.padCurr")
	if !ok {
		t.Fatal("missing engine.padCurr symbol")
	}
	padPrevAddr, ok := res.WRAMSymbol("github.com/danicat/chibiten/internal/engine.padPrev")
	if !ok {
		t.Fatal("missing engine.padPrev symbol")
	}
	gameAddr, ok := res.WRAMSymbol("github.com/danicat/chibiten/examples/starblade.starGame")
	if !ok {
		t.Fatal("missing starGame symbol")
	}
	scrollXOff, ok := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/starblade.starGame", "scrollX")
	if !ok {
		t.Fatal("missing starGame.scrollX field offset")
	}
	shipXOff, ok := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/starblade.starGame", "shipX")
	if !ok {
		t.Fatal("missing starGame.shipX field offset")
	}
	scoreOff, ok := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/starblade.starGame", "score")
	if !ok {
		t.Fatal("missing starGame.score field offset")
	}
	waveTimerOff, ok := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/starblade.starGame", "waveTimer")
	if !ok {
		t.Fatal("missing starGame.waveTimer field offset")
	}
	bossActiveOff, ok := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/starblade.starGame", "bossActive")
	if !ok {
		t.Fatal("missing starGame.bossActive field offset")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	sess, err := mdtest.StartBlastEm(ctx, romPath, 1200)
	if err != nil {
		t.Fatalf("StartBlastEm: %v", err)
	}
	defer func() { _ = sess.Close() }()

	if err := sess.SetBreakpoint(codeBase + updateSym); err != nil {
		t.Fatalf("SetBreakpoint(update): %v", err)
	}

	var prevVbl, playVbl uint32
	var prevPad uint16
	playFrames, playSlow := 0, 0
	minShipX := int32(1 << 30)
	maxShipX := int32(-1)
	var maxScore uint32
	var maxWave, maxScroll uint16
	sawBoss := false

	for f := 0; f < 360; f++ {
		if _, err := sess.Continue(); err != nil {
			t.Fatalf("continue frame %d: %v", f, err)
		}
		var pad uint16
		// Alternate BtnB charge beams and rapid BtnA laser fire.
		if (f >= 180 && f < 204) || (f >= 260 && f < 284) {
			pad |= uint16(input.BtnB)
		} else {
			pad |= uint16(input.BtnA)
		}
		// Sweep up/down and forward/back to dodge and engage waves + mini-boss.
		if f%64 < 24 {
			pad |= uint16(input.BtnUp)
		} else if f%64 < 48 {
			pad |= uint16(input.BtnDown)
		}
		if f >= 25 && f < 65 {
			pad |= uint16(input.BtnRight)
		} else if f >= 100 && f < 130 {
			pad |= uint16(input.BtnLeft)
		}
		if err := sess.WriteU16(padPrevAddr, prevPad); err != nil {
			t.Fatalf("WriteU16 padPrev frame %d: %v", f, err)
		}
		if err := sess.WriteU16(padCurrAddr, pad); err != nil {
			t.Fatalf("WriteU16 padCurr frame %d: %v", f, err)
		}
		prevPad = pad

		vbl, err := sess.ReadU32(0xFF0000)
		if err != nil {
			t.Fatalf("ReadU32 VBlank frame %d: %v", f, err)
		}
		if f >= 20 {
			dt := vbl - prevVbl
			playVbl += dt
			playFrames++
			if dt > 1 {
				playSlow++
				t.Logf("slow frame %d: deltaVbl=%d", f, dt)
			}
			rawShipX, err := sess.ReadU32(gameAddr + shipXOff)
			if err != nil {
				t.Fatalf("ReadU32 shipX frame %d: %v", f, err)
			}
			sx := int32(rawShipX) >> 16
			if sx < minShipX {
				minShipX = sx
			}
			if sx > maxShipX {
				maxShipX = sx
			}
			sc, err := sess.ReadU32(gameAddr + scoreOff)
			if err != nil {
				t.Fatalf("ReadU32 score frame %d: %v", f, err)
			}
			if sc > maxScore {
				maxScore = sc
			}
			wt, err := sess.ReadU16(gameAddr + waveTimerOff)
			if err != nil {
				t.Fatalf("ReadU16 waveTimer frame %d: %v", f, err)
			}
			if wt > maxWave {
				maxWave = wt
			}
			scrX, err := sess.ReadU16(gameAddr + scrollXOff)
			if err != nil {
				t.Fatalf("ReadU16 scrollX frame %d: %v", f, err)
			}
			if scrX > maxScroll {
				maxScroll = scrX
			}
			ba, err := sess.ReadU8(gameAddr + bossActiveOff)
			if err != nil {
				t.Fatalf("ReadU8 bossActive frame %d: %v", f, err)
			}
			if ba != 0 {
				sawBoss = true
			}
		}
		prevVbl = vbl
	}
	playFPS := 60.0 * float64(playFrames) / float64(playVbl)
	t.Logf("BlastEm Starblade Active Gameplay 60 FPS: steadyFPS=%.2f (frames=%d, vblanks=%d, slow=%d) | progress: shipX=[%d..%d] score=%d wave=%d scrollX=%d boss=%v",
		playFPS, playFrames, playVbl, playSlow, minShipX, maxShipX, maxScore, maxWave, maxScroll, sawBoss)
	if playFrames < 300 {
		t.Fatalf("expected >= 300 measured frames, got %d", playFrames)
	}
	if playSlow > 0 || playFPS < 59.5 {
		t.Fatalf("Starblade BlastEm active gameplay dropped frames: fps=%.2f slow=%d", playFPS, playSlow)
	}
	if maxShipX <= minShipX {
		t.Fatalf("expected ship movement during gameplay: shipX=[%d..%d]", minShipX, maxShipX)
	}
	if maxScore == 0 || !sawBoss || maxScroll < 400 {
		t.Fatalf("expected active gameplay progression: score=%d wave=%d scrollX=%d boss=%v", maxScore, maxWave, maxScroll, sawBoss)
	}
}
