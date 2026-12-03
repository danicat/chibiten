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
	"time"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/mdtest"
	"github.com/danicat/chibiten/physics"
	"github.com/danicat/chibiten/scene"
)

// showcase drives one headless run and records GIF frames and screenshots.
type showcase struct {
	t      *testing.T
	host   *chibiten.HeadlessHost
	frames [][]byte
	n      int
}

func newShowcase(t *testing.T) *showcase {
	t.Helper()
	tenshiGame = chibiTenshiGame{}
	director = scene.Director{}
	paprikaBody = physics.Body{}
	return &showcase{t: t, host: chibiten.NewHeadlessHost(&tenshiGame)}
}

func (s *showcase) step(pad input.Button) {
	s.t.Helper()
	if err := s.host.Step(pad, 0); err != nil {
		s.t.Fatalf("Step %d: %v", s.n, err)
	}
	if s.n%3 == 0 {
		s.frames = append(s.frames, append([]byte(nil), s.host.VDP.FrameRGBA[:]...))
	}
	s.n++
}

func (s *showcase) run(pad input.Button, frames int) {
	s.t.Helper()
	for i := 0; i < frames; i++ {
		s.step(pad)
	}
}

// press taps a button for one frame, then releases it for one frame.
func (s *showcase) press(btn input.Button) {
	s.t.Helper()
	s.step(btn)
	s.step(0)
}

func (s *showcase) nonBlack() int {
	n := 0
	f := s.host.VDP.FrameRGBA
	for i := 0; i < len(f); i += 4 {
		if f[i] != 0 || f[i+1] != 0 || f[i+2] != 0 {
			n++
		}
	}
	return n
}

func (s *showcase) shot(name string) {
	s.t.Helper()
	capDir := os.Getenv("CHIBITEN_CAPTURE_DIR")
	if capDir == "" {
		return
	}
	rgba := append([]byte(nil), s.host.VDP.FrameRGBA[:]...)
	if err := mdtest.WriteScaledPNG(filepath.Join(capDir, name), rgba, 320, 224, 2); err != nil {
		s.t.Fatalf("WriteScaledPNG %s: %v", name, err)
	}
}

func (s *showcase) waitMode(mode uint8, limit int) {
	s.t.Helper()
	for i := 0; i < limit && director.ActiveMode != mode; i++ {
		s.step(0)
	}
	if director.ActiveMode != mode {
		s.t.Fatalf("director never reached mode %d (active %d)", mode, director.ActiveMode)
	}
}

func TestChibiTenshiShowcase(t *testing.T) {
	s := newShowcase(t)

	// Title screen renders cleanly.
	s.run(0, 100)
	if director.ActiveMode != modeTitle {
		t.Fatalf("expected title mode, got %d", director.ActiveMode)
	}
	if n := s.nonBlack(); n < 20000 {
		t.Fatalf("title looks blank: %d lit pixels", n)
	}
	s.shot("chibitenshi_title.png")
	s.run(0, 60)

	// Start fades into gameplay through the scene director.
	s.press(input.BtnStart)
	if !director.Transitioning() {
		t.Fatal("pressing Start should begin a director fade")
	}
	s.waitMode(modePlay, 120)
	s.run(0, 24)
	if tenshiGame.form != formCatGirl {
		t.Fatalf("expected cat-girl form at start, got %d", tenshiGame.form)
	}

	// Cat-girl run, jump and flutter.
	s.run(input.BtnRight, 20)
	s.press(input.BtnRight | input.BtnA)
	s.run(input.BtnRight|input.BtnA, 14)
	s.run(input.BtnRight, 20)
	if tenshiGame.stars == 0 {
		t.Fatal("expected the cat girl to eat a food bowl")
	}
	s.shot("chibitenshi_screenshot.png")

	// BtnC transforms to the pure cat with a sparkle burst.
	s.press(input.BtnC)
	if tenshiGame.form != formPureCat || tenshiGame.transformTimer == 0 {
		t.Fatalf("expected pure cat form with sparkle, got form=%d timer=%d", tenshiGame.form, tenshiGame.transformTimer)
	}
	s.run(0, 10)
	s.shot("chibitenshi_transform.png")

	// Pure cat dashes, pounces on a paper ball and carries it in her mouth.
	for i := 0; i < 90 && tenshiGame.carriedBall < 0; i++ {
		s.step(input.BtnRight)
	}
	if tenshiGame.carriedBall < 0 {
		t.Fatal("expected the pure cat to carry a paper ball")
	}
	s.run(input.BtnRight, 4)
	s.shot("chibitenshi_cat_form.png")
	s.press(input.BtnRight | input.BtnA)
	s.run(input.BtnRight|input.BtnA, 20)
	s.run(0, 20)

	capDir := os.Getenv("CHIBITEN_CAPTURE_DIR")
	if capDir != "" {
		if err := mdtest.WriteScaledGIF(filepath.Join(capDir, "chibitenshi_gameplay.gif"), s.frames, 320, 224, 2, 5); err != nil {
			t.Fatalf("WriteScaledGIF: %v", err)
		}
	}
}

func TestChibiTenshiPauseAndVictory(t *testing.T) {
	s := newShowcase(t)
	s.run(0, 30)
	s.press(input.BtnA)
	s.waitMode(modePlay, 120)
	s.run(0, 24)

	s.press(input.BtnStart)
	if !tenshiGame.paused {
		t.Fatal("Start should pause gameplay")
	}
	s.run(0, 3)
	s.shot("chibitenshi_paused.png")
	s.press(input.BtnStart)
	if tenshiGame.paused {
		t.Fatal("Start should resume gameplay")
	}

	// Collect everything and reunite Shoyu and Sophie.
	for i := range tenshiGame.treats {
		tenshiGame.treats[i].collected = true
	}
	tenshiGame.stars = numStars
	tenshiGame.shoyu.reunited = true
	tenshiGame.sophie.reunited = true
	s.waitMode(modeVictory, 120)
	s.run(0, 130)
	if n := s.nonBlack(); n < 20000 {
		t.Fatalf("victory looks blank: %d lit pixels", n)
	}
	s.shot("chibitenshi_victory.png")

	// Start plays again.
	s.press(input.BtnStart)
	s.waitMode(modePlay, 120)
	if tenshiGame.stars != 0 {
		t.Fatalf("play again should reset treats, got %d", tenshiGame.stars)
	}
}

func TestChibiTenshiPolishRegressions(t *testing.T) {
	// 1. Stage 1 layout invariants: 20 treats, no treat/ball overlap, Zone 5 open brook hops.
	if len(stage1TreatSpawns) != numStars {
		t.Fatalf("expected %d treats, got %d", numStars, len(stage1TreatSpawns))
	}
	for i, tr := range stage1TreatSpawns {
		for j, b := range stage1BallSpawns {
			dx := tr.x - b.x
			dy := tr.y - b.y
			if dx > -16 && dx < 16 && dy > -16 && dy < 16 {
				t.Fatalf("treat %d (%d,%d) overlaps ball %d (%d,%d)", i, tr.x, tr.y, j, b.x, b.y)
			}
		}
	}
	openBrookCols := 0
	for tx := int16(187); tx <= 208; tx++ {
		if stage1Map.AttrAtTile(tx, 19) == 0 && stage1Map.AttrAtTile(tx, 20) == 0 && stage1Map.AttrAtTile(tx, 21) == 0 && stage1Map.AttrAtTile(tx, 22) == 0 {
			openBrookCols++
		}
	}
	if openBrookCols < 5 {
		t.Fatalf("expected Zone 5 open brook hops, got only %d open water columns", openBrookCols)
	}

	s := newShowcase(t)
	s.run(0, 30)
	s.press(input.BtnStart)
	s.waitMode(modePlay, 120)
	s.run(0, 12)

	// 2. Coyote time: stepping off ground keeps coyoteTimer > 0 so BtnA still jumps.
	paprikaBody.Grounded = false
	tenshiGame.coyoteTimer = 4
	paprikaBody.VY = 0
	s.step(input.BtnA)
	if paprikaBody.VY >= 0 {
		t.Fatalf("expected coyote-time jump to set negative VY, got %d", paprikaBody.VY)
	}

	// 3. Variable jump height: early BtnA release caps upward VY.
	s.step(0)
	if paprikaBody.VY < -int16(2<<physics.SubShift9) {
		t.Fatalf("expected variable jump height to cap upward VY, got %d", paprikaBody.VY)
	}

	// 4. Jump buffer: pressing BtnA while airborne buffers jump for landing.
	paprikaBody.Grounded = false
	tenshiGame.coyoteTimer = 0
	paprikaBody.VY = int16(1 << physics.SubShift9)
	s.step(input.BtnA)
	if tenshiGame.jumpBufTimer == 0 {
		t.Fatal("expected airborne BtnA to set jumpBufTimer")
	}
	paprikaBody.Grounded = true
	paprikaBody.VY = 0
	s.step(0)
	if paprikaBody.VY >= 0 {
		t.Fatalf("expected buffered jump to fire on landing, got VY=%d", paprikaBody.VY)
	}

	// 5. Zone 3 pit recovery: falling below y=208 respawns at safeX above the chasm.
	tenshiGame.safeX = 740
	tenshiGame.safeY = 160
	paprikaBody.X = int32(820) << physics.SubShift9
	paprikaBody.Y = int32(212) << physics.SubShift9
	paprikaBody.Grounded = false
	s.step(0)
	gotX := int16(paprikaBody.X >> physics.SubShift9)
	gotY := int16(paprikaBody.Y >> physics.SubShift9)
	if gotX != 740 || gotY >= 160 {
		t.Fatalf("expected pit recovery to respawn near (740,<160), got (%d,%d)", gotX, gotY)
	}

	// 6. Distance-based companion trail & smooth reunion lerp.
	paprikaBody.X = int32(120) << physics.SubShift9
	paprikaBody.Y = int32(168) << physics.SubShift9
	paprikaBody.Grounded = true
	s.run(input.BtnRight, 20)
	hdBeforeIdle := tenshiGame.trailHd
	s.run(0, 30)
	if tenshiGame.trailHd != hdBeforeIdle {
		t.Fatalf("trailHd should not advance while Paprika is idle: before=%d after=%d", hdBeforeIdle, tenshiGame.trailHd)
	}
	tenshiGame.shoyu.reunited = true
	tenshiGame.shoyu.x = int16(paprikaBody.X>>physics.SubShift9) + 60
	tenshiGame.shoyu.y = 176
	startShoyuX := tenshiGame.shoyu.x
	s.step(0)
	if tenshiGame.shoyu.x == startShoyuX {
		t.Fatal("expected reunited Shoyu to lerp toward trail")
	}
	if tenshiGame.shoyu.x == tenshiGame.trailX[(tenshiGame.trailHd-10)&(trailLen-1)] {
		t.Fatal("expected reunited Shoyu to lerp smoothly rather than snapping in 1 frame")
	}

	// 7. Paper-ball water-gap reset, dy check on BtnB bat, and woahTimer clear on toss.
	tenshiGame.balls[0].carried = false
	tenshiGame.balls[0].x = 820
	tenshiGame.balls[0].y = 212
	tenshiGame.balls[0].vy = 4
	s.step(0)
	if tenshiGame.balls[0].x != stage1BallSpawns[0].x || tenshiGame.balls[0].y != stage1BallSpawns[0].y {
		t.Fatalf("expected water-gap ball to reset to spawn (%d,%d), got (%d,%d)",
			stage1BallSpawns[0].x, stage1BallSpawns[0].y, tenshiGame.balls[0].x, tenshiGame.balls[0].y)
	}

	// Bat dy check: ball 90px below Paprika must not be batted.
	px := int16(paprikaBody.X >> physics.SubShift9)
	py := int16(paprikaBody.Y >> physics.SubShift9)
	tenshiGame.carriedBall = -1
	tenshiGame.purrTimer = 0
	tenshiGame.balls[1].carried = false
	tenshiGame.balls[1].x = px
	tenshiGame.balls[1].y = py + 90
	tenshiGame.balls[1].vx = 0
	tenshiGame.balls[1].vy = 0
	s.press(input.BtnB)
	if tenshiGame.balls[1].vx != 0 || tenshiGame.balls[1].vy != 0 {
		t.Fatalf("expected BtnB bat to ignore ball 90px below, got v=(%d,%d)", tenshiGame.balls[1].vx, tenshiGame.balls[1].vy)
	}

	// Toss clears woahTimer so actWoah never plays with an empty mouth.
	tenshiGame.setForm(formCatGirl)
	tenshiGame.carriedBall = 0
	tenshiGame.balls[0].carried = true
	tenshiGame.woahTimer = 35
	tenshiGame.purrTimer = 0
	s.step(input.BtnB)
	if tenshiGame.woahTimer != 0 || tenshiGame.carriedBall != -1 {
		t.Fatalf("expected BtnB toss to clear woahTimer and carriedBall, got woah=%d ball=%d", tenshiGame.woahTimer, tenshiGame.carriedBall)
	}

	// 8. Shrine glow triggers at Eastern Sky Gazebo.
	paprikaBody.X = int32(stage1ShrineX+8) << physics.SubShift9
	paprikaBody.Y = int32(152) << physics.SubShift9
	s.step(0)
	if tenshiGame.shrineGlow == 0 {
		t.Fatal("expected shrineGlow > 0 when visiting Eastern Sky Gazebo")
	}
}

func TestChibiTenshiCheckBuildAndBlastEm60FPS(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	if _, err := mdtest.Check(repoRoot, "./examples/chibitenshi"); err != nil {
		t.Fatalf("chibiten check ./examples/chibitenshi failed:\n%v", err)
	}
	res, err := mdtest.BuildMegaDrive(repoRoot, "./examples/chibitenshi")
	if err != nil {
		t.Fatalf("BuildMegaDrive(./examples/chibitenshi) failed:\n%v", err)
	}
	if len(res.ROM) < 0x400 {
		t.Fatalf("ROM unexpectedly small: %d bytes", len(res.ROM))
	}
	t.Logf("Chibi Tenshi ROM: %d B (code=%d rodata=%d bss=%d)", len(res.ROM), res.CodeBytes, res.RodataBytes, res.BSSBytes)

	// Verify 60.0 FPS execution in BlastEm.
	romPath := filepath.Join(t.TempDir(), "chibitenshi.md")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatal(err)
	}
	codeBase, err := res.CodeBase()
	if err != nil {
		t.Fatalf("CodeBase: %v", err)
	}
	updateSym, ok := res.CodeSymbol("github.com/danicat/chibiten/examples/chibitenshi.(*main.chibiTenshiGame).Update")
	if !ok {
		t.Fatal("missing chibiTenshiGame.Update symbol")
	}
	perf, err := mdtest.VerifyBlastEm60FPS(romPath, codeBase+updateSym, 15, 65)
	if err != nil {
		t.Fatalf("BlastEm 60 FPS check failed: %v", err)
	}
	t.Logf("BlastEm Chibi Tenshi 60 FPS: steadyFPS=%.2f (frames=%d, vblanks=%d, slow=%d)",
		perf.SteadyFPS, perf.Frames, perf.VBlanks, perf.SlowFrames)
	if perf.SlowFrames > 0 || perf.SteadyFPS < 59.0 {
		t.Fatalf("Chibi Tenshi BlastEm dropped frames: %+v", perf)
	}

	// Also verify active gameplay (modePlay: running, jumping, scrolling, DMA, Z80 music) in BlastEm!
	padCurrAddr, ok := res.WRAMSymbol("github.com/danicat/chibiten/internal/engine.padCurr")
	if !ok {
		t.Fatal("missing engine.padCurr symbol")
	}
	padPrevAddr, ok := res.WRAMSymbol("github.com/danicat/chibiten/internal/engine.padPrev")
	if !ok {
		t.Fatal("missing engine.padPrev symbol")
	}
	gameAddr, ok := res.WRAMSymbol("github.com/danicat/chibiten/examples/chibitenshi.tenshiGame")
	if !ok {
		t.Fatal("missing tenshiGame symbol")
	}
	camOff, _ := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/chibitenshi.tenshiGame", "camX")
	starsOff, _ := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/chibitenshi.tenshiGame", "stars")
	reunitedOff, _ := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/chibitenshi.tenshiGame", "reunitedCnt")
	shoyuOff, _ := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/chibitenshi.tenshiGame", "shoyu")
	sophieOff, _ := res.GlobalFieldOffset("github.com/danicat/chibiten/examples/chibitenshi.tenshiGame", "sophie")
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
	_ = time.Second
	if rep := send(fmt.Sprintf("Z0,%x,2", codeBase+updateSym)); rep != "OK" {
		t.Fatalf("breakpoint update failed: %s", rep)
	}
	var prevVbl, playVbl uint32
	var prevPad uint16
	playFrames, playSlow := 0, 0
	var maxCamX, maxStars uint16
	var maxReunited uint8
	for f := 0; f < 500; f++ {
		send("c")
		var pad uint16
		if f == 20 {
			pad = uint16(input.BtnStart)
		} else if f >= 60 {
			pad = uint16(input.BtnRight)
			if (f >= 85 && f <= 115) || (f >= 190 && f <= 220) || (f >= 310 && f <= 345) || (f >= 410 && f <= 440) {
				pad |= uint16(input.BtnA)
			}
			if f == 135 || f == 270 || f == 380 {
				pad |= uint16(input.BtnC)
			}
			if f == 165 || f == 240 || f == 360 {
				pad |= uint16(input.BtnB)
			}
		}
		send(fmt.Sprintf("M%x,2:%04x", padPrevAddr, prevPad))
		send(fmt.Sprintf("M%x,2:%04x", padCurrAddr, pad))
		// At frame 70, reunite both Shoyu and Sophie so all 3 animated DMA actors
		// (Paprika 49 tiles + Shoyu 20 + Sophie 20 + Water 12) run simultaneously!
		if f == 70 {
			// companion struct: x(0), y(2), homeX(4), reunited(6)
			send(fmt.Sprintf("M%x,1:01", gameAddr+shoyuOff+6))
			send(fmt.Sprintf("M%x,1:01", gameAddr+sophieOff+6))
			send(fmt.Sprintf("M%x,1:02", gameAddr+reunitedOff))
		}
		prevPad = pad
		vbl := readVbl()
		vUpd := readU8(0xC00008)
		if f > 1 {
			dt := vbl - prevVbl
			if dt > 1 || (f >= 275 && f <= 282) {
				t.Logf("frame %d: deltaVbl=%d vUpd=%d (camX=%d stars=%d reunited=%d)",
					f, dt, vUpd, readU16(gameAddr+camOff), readU16(gameAddr+starsOff), readU8(gameAddr+reunitedOff))
			}
		}
		if f > 65 {
			dt := vbl - prevVbl
			playVbl += dt
			playFrames++
			if dt > 1 {
				playSlow++
			}
			if cx := readU16(gameAddr + camOff); cx > maxCamX {
				maxCamX = cx
			}
			if st := readU16(gameAddr + starsOff); st > maxStars {
				maxStars = st
			}
			if re := readU8(gameAddr + reunitedOff); re > maxReunited {
				maxReunited = re
			}
		}
		prevVbl = vbl
	}
	playFPS := 60.0 * float64(playFrames) / float64(playVbl)
	t.Logf("BlastEm Gameplay 60 FPS: steadyFPS=%.2f (frames=%d, vblanks=%d, slow=%d) | progress: camX=%d stars=%d reunited=%d",
		playFPS, playFrames, playVbl, playSlow, maxCamX, maxStars, maxReunited)
	if maxCamX < 400 || maxStars == 0 {
		t.Fatalf("gameplay test did not actually progress: camX=%d stars=%d reunited=%d", maxCamX, maxStars, maxReunited)
	}
	if playSlow > 0 || playFPS < 59.0 {
		t.Fatalf("Chibi Tenshi BlastEm gameplay dropped frames: fps=%.2f slow=%d", playFPS, playSlow)
	}
}
