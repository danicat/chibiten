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
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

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
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		t.Fatalf("blastem not found: %v", err)
	}
	cmd := exec.Command(blastemPath, "-b", "1200", "-D", romPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = io.WriteString(stdin, "$k#6b")
		_ = stdin.Close()
		_ = cmd.Wait()
	}()
	rd := bufio.NewReader(stdout)
	send := func(payload string) string {
		var sum byte
		for i := 0; i < len(payload); i++ {
			sum += payload[i]
		}
		_, _ = io.WriteString(stdin, fmt.Sprintf("$%s#%02x", payload, sum))
		for {
			b, err := rd.ReadByte()
			if err != nil {
				t.Fatalf("RSP read: %v", err)
			}
			if b != '$' {
				continue
			}
			var buf bytes.Buffer
			for {
				c, err := rd.ReadByte()
				if err != nil {
					t.Fatalf("RSP read body: %v", err)
				}
				if c == '#' {
					_, _ = rd.ReadByte()
					_, _ = rd.ReadByte()
					return buf.String()
				}
				buf.WriteByte(c)
			}
		}
	}
	readVbl := func() uint32 {
		rep := send("mff0000,4")
		b, _ := hex.DecodeString(rep)
		return binary.BigEndian.Uint32(b)
	}
	readU16 := func(addr uint32) uint16 {
		rep := send(fmt.Sprintf("m%x,2", addr))
		b, _ := hex.DecodeString(rep)
		return binary.BigEndian.Uint16(b)
	}
	readU8 := func(addr uint32) uint8 {
		rep := send(fmt.Sprintf("m%x,1", addr))
		b, _ := hex.DecodeString(rep)
		return b[0]
	}
	if rep := send(fmt.Sprintf("Z0,%x,2", codeBase+updateSym)); rep != "OK" {
		t.Fatalf("breakpoint update failed: %s", rep)
	}
	var prevVbl, playVbl uint32
	var prevPad uint16
	playFrames, playSlow := 0, 0
	var maxCamX uint16
	var maxRelics uint8
	for f := 0; f < 340; f++ {
		send("c")
		var pad uint16
		if f >= 10 {
			pad = uint16(input.BtnRight)
			// Hold BtnA across jump arcs to leap onto the slope plateau, clear patrols,
			// and ascend the elevated one-way temple platforms.
			if (f >= 90 && f <= 108) || (f >= 145 && f <= 165) || (f >= 205 && f <= 225) || (f >= 265 && f <= 285) {
				pad |= uint16(input.BtnA)
			}
		}
		send(fmt.Sprintf("M%x,2:%04x", padPrevAddr, prevPad))
		send(fmt.Sprintf("M%x,2:%04x", padCurrAddr, pad))
		prevPad = pad
		vbl := readVbl()
		if f > 15 {
			dt := vbl - prevVbl
			playVbl += dt
			playFrames++
			if dt > 1 {
				playSlow++
				t.Logf("slow frame %d: deltaVbl=%d (camX=%d relics=%d)",
					f, dt, readU16(gameAddr+camOff), readU8(gameAddr+relicsOff))
			}
			if cx := readU16(gameAddr + camOff); cx > maxCamX {
				maxCamX = cx
			}
			if rc := readU8(gameAddr + relicsOff); rc > maxRelics {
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

	// Optional screenshot & animated GIF capture when CHIBITEN_CAPTURE_DIR is set.
	if capDir := os.Getenv("CHIBITEN_CAPTURE_DIR"); capDir != "" {
		stageDirector = scene.Director{}
		heroBody = physics.Body{}
		var g relicRunGame
		host := chibiten.NewHeadlessHost(&g)
		var gifFrames [][]byte
		var shot []byte
		for f := 0; f < 180; f++ {
			pad := input.BtnRight
			if (f >= 22 && f <= 34) || (f >= 78 && f <= 92) || (f >= 125 && f <= 140) || (f >= 155 && f <= 168) {
				pad |= input.BtnA // full-arc jumps onto slopes, over patrol, and onto one-way platform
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
