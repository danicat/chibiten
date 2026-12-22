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
	"github.com/danicat/chibiten/physics"
	"github.com/danicat/chibiten/scene"
)

func TestRelicRunHeadlessMovementSlopeAndCollectible(t *testing.T) {
	stageDirector = scene.Director{}
	heroBody = physics.Body{}
	var g relicRunGame
	host := chibiten.NewHeadlessHost(&g)

	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 0: %v", err)
	}
	startX := heroBody.X >> physics.SubShift9

	// Run right across the first gem (x=108) and up the 45-degree slope (x=144..159).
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

func TestRelicRunPolishRegressions(t *testing.T) {
	// 1. ROM-backed stage1Map preserves slopes and one-way platforms.
	if got := stage1AttrAt(18, 22); got != physics.TileAttrSlope45L {
		t.Fatalf("expected TileAttrSlope45L at (18,22), got %d", got)
	}
	if got := stage1AttrAt(32, 21); got != physics.TileAttrSlope45R {
		t.Fatalf("expected TileAttrSlope45R at (32,21), got %d", got)
	}
	if got := stage1AttrAt(44, 18); got != physics.TileAttrOneWay {
		t.Fatalf("expected TileAttrOneWay at (44,18), got %d", got)
	}

	stageDirector = scene.Director{}
	heroBody = physics.Body{}
	var g relicRunGame
	host := chibiten.NewHeadlessHost(&g)
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 0: %v", err)
	}

	// 2. Coyote time: stepping off ground keeps coyoteTimer > 0 so BtnA still jumps.
	heroBody.Grounded = false
	g.coyoteTimer = 4
	heroBody.VY = 0
	if err := host.Step(input.BtnA, 0); err != nil {
		t.Fatalf("coyote step: %v", err)
	}
	if heroBody.VY >= 0 {
		t.Fatalf("expected coyote-time jump to set negative VY, got %d", heroBody.VY)
	}

	// 3. Variable jump height: early BtnA release caps upward VY.
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("var-jump step: %v", err)
	}
	if heroBody.VY < -int16(2<<physics.SubShift9) {
		t.Fatalf("expected variable jump height to cap upward VY, got %d", heroBody.VY)
	}

	// 4. Jump buffer: pressing BtnA while airborne buffers jump for landing.
	heroBody.Grounded = false
	g.coyoteTimer = 0
	heroBody.VY = int16(1 << physics.SubShift9)
	if err := host.Step(input.BtnA, 0); err != nil {
		t.Fatalf("buffer air step: %v", err)
	}
	if g.jumpBufTimer == 0 {
		t.Fatal("expected airborne BtnA to set jumpBufTimer")
	}
	heroBody.Grounded = true
	heroBody.VY = 0
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("buffer land step: %v", err)
	}
	if heroBody.VY >= 0 {
		t.Fatalf("expected buffered jump to fire on landing, got VY=%d", heroBody.VY)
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

	// Verify 60.0 FPS execution in BlastEm.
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
	if testing.Short() {
		t.Skip("skipping BlastEm emulator verification in -short mode")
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

	// Active-gameplay BlastEm 60 FPS stress test: drive real controller inputs over 320+
	// frames (running right, climbing slopes, jumping platforms, scrolling, collecting relics,
	// with Z80 CSB multi-channel FM/PSG music and atomic SFX active).
	padCurrAddr, ok := res.WRAMSymbol("github.com/danicat/chibiten/internal/engine.padCurr")
	if !ok {
		t.Fatal("missing engine.padCurr symbol")
	}
	padPrevAddr, ok := res.WRAMSymbol("github.com/danicat/chibiten/internal/engine.padPrev")
	if !ok {
		t.Fatal("missing engine.padPrev symbol")
	}
	gameAddr, ok := res.WRAMSymbol("github.com/danicat/chibiten/examples/relicrun.relicGame")
	if !ok {
		t.Fatal("missing relicGame symbol")
	}
	camOff, ok := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/relicrun.relicGame", "camX")
	if !ok {
		t.Fatal("missing relicGame.camX offset")
	}
	relicsOff, ok := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/relicrun.relicGame", "relics")
	if !ok {
		t.Fatal("missing relicGame.relics offset")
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
	var maxCamX uint16
	var maxRelics uint8
	for f := 0; f < 340; f++ {
		if _, err := sess.Continue(); err != nil {
			t.Fatalf("continue frame %d: %v", f, err)
		}
		var pad uint16
		if f >= 10 {
			pad = uint16(input.BtnRight)
			// Hold BtnA across jump arcs to leap onto the slope plateau, clear patrols,
			// and ascend the elevated one-way temple platforms.
			if (f >= 90 && f <= 108) || (f >= 145 && f <= 165) || (f >= 205 && f <= 225) || (f >= 265 && f <= 285) {
				pad |= uint16(input.BtnA)
			}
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
		if f > 15 {
			dt := vbl - prevVbl
			playVbl += dt
			playFrames++
			cx, err := sess.ReadU16(gameAddr + camOff)
			if err != nil {
				t.Fatalf("ReadU16 camX frame %d: %v", f, err)
			}
			rc, err := sess.ReadU8(gameAddr + relicsOff)
			if err != nil {
				t.Fatalf("ReadU8 relics frame %d: %v", f, err)
			}
			if dt > 1 {
				playSlow++
				t.Logf("slow frame %d: deltaVbl=%d (camX=%d relics=%d)", f, dt, cx, rc)
			}
			if cx > maxCamX {
				maxCamX = cx
			}
			if rc > maxRelics {
				maxRelics = rc
			}
		}
		prevVbl = vbl
	}
	playFPS := 60.0 * float64(playFrames) / float64(playVbl)
	t.Logf("BlastEm Gameplay 60 FPS: steadyFPS=%.2f (frames=%d, vblanks=%d, slow=%d) | progress: camX=%d relics=%d",
		playFPS, playFrames, playVbl, playSlow, maxCamX, maxRelics)
	if maxCamX < 300 || maxRelics == 0 {
		t.Fatalf("gameplay stress test did not progress: camX=%d relics=%d", maxCamX, maxRelics)
	}
	if playSlow > 0 || playFPS < 59.5 {
		t.Fatalf("Relic Run BlastEm gameplay dropped frames: fps=%.2f slow=%d", playFPS, playSlow)
	}
}
