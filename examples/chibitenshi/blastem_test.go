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
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/mdtest"
	"github.com/danicat/chibiten/physics"
)

func buildChibiTenshiROM(t *testing.T) (*mdtest.BuildResult, string) {
	t.Helper()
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
	t.Logf("Chibi Tenshi ROM: %d B (code=%d rodata=%d data=%d bss=%d)",
		len(res.ROM), res.CodeBytes, res.RodataBytes, res.DataBytes, res.BSSBytes)
	romPath := filepath.Join(t.TempDir(), "chibitenshi_test.md")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatal(err)
	}
	return res, romPath
}

// TestChibiTenshiCheckAndBuild always verifies Strict Hardware Go compliance and
// bare-metal Mega Drive ROM generation regardless of BlastEm availability.
func TestChibiTenshiCheckAndBuild(t *testing.T) {
	res, _ := buildChibiTenshiROM(t)
	if res.DataBytes > 64 {
		t.Errorf("unexpectedly large .data section (%d B > 64 B); read-only tables should be //chibiten:rodata", res.DataBytes)
	}
}

// TestChibiTenshiBlastEm60FPS verifies 60.00 FPS with zero slow frames across
// Title/Menu, Stage 1 Active Gameplay (Halo Boomerang, Transform, Claw Scratch,
// Jump/Flutter + Z80 music), and Active Boss Arena DMA Stress in BlastEm.
func TestChibiTenshiBlastEm60FPS(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping slow Chibi Tenshi test in -short mode")
	}
	res, romPath := buildChibiTenshiROM(t)

	codeBase, err := res.CodeBase()
	if err != nil {
		t.Fatalf("CodeBase: %v", err)
	}
	updateSym, ok := res.CodeSymbol("github.com/danicat/chibiten/examples/chibitenshi.(*main.chibiTenshiGame).Update")
	if !ok {
		t.Fatal("missing chibiTenshiGame.Update symbol")
	}
	drawSym, ok := res.CodeSymbol("github.com/danicat/chibiten/examples/chibitenshi.(*main.chibiTenshiGame).Draw")
	if !ok {
		t.Fatal("missing chibiTenshiGame.Draw symbol")
	}

	requireBlastEm := os.Getenv("CHIBITEN_REQUIRE_BLASTEM") == "1"

	// 1. Title/Menu 60.00 FPS verification.
	perf, err := mdtest.VerifyBlastEm60FPS(romPath, codeBase+updateSym, 15, 65)
	if err != nil {
		if errors.Is(err, mdtest.ErrBlastEmNotFound) && !requireBlastEm {
			t.Skipf("blastem not installed (set CHIBITEN_REQUIRE_BLASTEM=1 to require): %v", err)
		}
		t.Fatalf("BlastEm Title 60 FPS check failed: %v", err)
	}
	t.Logf("BlastEm Title 60 FPS: steadyFPS=%.2f (frames=%d, vblanks=%d, slow=%d)",
		perf.SteadyFPS, perf.Frames, perf.VBlanks, perf.SlowFrames)
	if perf.SlowFrames > 0 || perf.SteadyFPS < 59.0 {
		t.Fatalf("Chibi Tenshi BlastEm Title dropped frames: %+v", perf)
	}

	// 2. Active Stage 1 Gameplay + Active Boss Arena DMA Stress in BlastEm GDB-RSP.
	mustWRAM := func(sym string) uint32 {
		addr, ok := res.WRAMSymbol(sym)
		if !ok {
			t.Fatalf("missing WRAM symbol %s", sym)
		}
		return addr
	}
	mustField := func(global, field string) uint32 {
		off, ok := res.GlobalFieldOffset(global, field)
		if !ok {
			t.Fatalf("missing field offset %s.%s", global, field)
		}
		return off
	}

	const (
		gameSym = "github.com/danicat/chibiten/examples/chibitenshi.tenshiGame"
		dirSym  = "github.com/danicat/chibiten/examples/chibitenshi.director"
		bodySym = "github.com/danicat/chibiten/examples/chibitenshi.paprikaBody"
	)

	padCurrAddr := mustWRAM("github.com/danicat/chibiten/internal/engine.padCurr")
	padPrevAddr := mustWRAM("github.com/danicat/chibiten/internal/engine.padPrev")
	gameAddr := mustWRAM(gameSym)
	dirAddr := mustWRAM(dirSym)
	bodyAddr := mustWRAM(bodySym)

	activeModeOff := mustField(dirSym, "ActiveMode")
	drawModeOff := mustField(gameSym, "drawMode")
	camOff := mustField(gameSym, "camX")
	starsOff := mustField(gameSym, "stageStars")
	hpOff := mustField(gameSym, "hp")
	formOff := mustField(gameSym, "form")
	haloActiveOff := mustField(gameSym, "halo.active")
	scratchOff := mustField(gameSym, "scratchTimer")
	bossActiveOff := mustField(gameSym, "bossActive")
	bossStructActiveOff := mustField(gameSym, "boss.active")
	cutActiveOff := mustField(gameSym, "cutscene.active")
	bodyXOff := mustField(bodySym, "X")
	bodyYOff := mustField(bodySym, "Y")

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	sess, err := mdtest.StartBlastEm(ctx, romPath, 3000)
	if err != nil {
		if errors.Is(err, mdtest.ErrBlastEmNotFound) && !requireBlastEm {
			t.Skipf("blastem not installed: %v", err)
		}
		t.Fatalf("StartBlastEm: %v", err)
	}
	defer func() { _ = sess.Close() }()

	for _, bp := range []struct {
		name string
		pc   uint32
	}{
		{"update", codeBase + updateSym},
		{"draw", codeBase + drawSym},
	} {
		if err := sess.SetBreakpoint(bp.pc); err != nil {
			t.Fatalf("breakpoint %s: %v", bp.name, err)
		}
	}

	mustU32 := func(addr uint32) uint32 {
		v, err := sess.ReadU32(addr)
		if err != nil {
			t.Fatalf("ReadU32(0x%x): %v", addr, err)
		}
		return v
	}
	mustU16 := func(addr uint32) uint16 {
		v, err := sess.ReadU16(addr)
		if err != nil {
			t.Fatalf("ReadU16(0x%x): %v", addr, err)
		}
		return v
	}
	mustU8 := func(addr uint32) uint8 {
		v, err := sess.ReadU8(addr)
		if err != nil {
			t.Fatalf("ReadU8(0x%x): %v", addr, err)
		}
		return v
	}
	mustContinue := func() {
		if _, err := sess.Continue(); err != nil {
			t.Fatalf("Continue: %v", err)
		}
	}

	const (
		phaseTitle = iota
		phaseIntro
		phasePlay
		phaseBossWarp
		phaseBossBanter
		phaseBossFight
	)

	phase := phaseTitle
	phaseTicks := 0
	var prevVbl, playVbl, bossVbl uint32
	var prevPad, prevCamX uint16
	var prevVLineUpd, prevVLineDrw uint8
	playFrames, playSlow := 0, 0
	bossFrames, bossSlow := 0, 0
	var maxCamX uint16
	var maxStars uint8
	sawHalo, sawScratch, sawPureCat := false, false, false
	bossActiveConfirmed := false

	for f := range 1050 {
		// Break at Update() entry.
		mustContinue()
		vblUpd := mustU32(0xFF0000)
		vLineUpd := mustU8(0xC00008)
		activeMode := mustU8(dirAddr + activeModeOff)
		drawMode := mustU8(gameAddr + drawModeOff)
		cutActive := mustU8(gameAddr + cutActiveOff)
		bossActiveFlag := mustU8(gameAddr + bossActiveOff)
		bossStructActive := mustU8(gameAddr + bossStructActiveOff)

		var pad uint16
		switch phase {
		case phaseTitle:
			if activeMode == modeTitle && drawMode == modeTitle && phaseTicks >= 24 && phaseTicks%24 == 0 {
				pad = uint16(input.BtnStart)
			} else if activeMode == modeCutscene && drawMode == modeCutscene {
				phase = phaseIntro
				phaseTicks = 0
			} else if activeMode == modePlay && drawMode == modePlay {
				phase = phasePlay
				phaseTicks = 0
			}
			phaseTicks++

		case phaseIntro:
			if activeMode == modeCutscene && drawMode == modeCutscene && phaseTicks >= 18 && phaseTicks%18 == 0 {
				pad = uint16(input.BtnStart)
			} else if activeMode == modePlay && drawMode == modePlay {
				phase = phasePlay
				phaseTicks = 0
			}
			phaseTicks++

		case phasePlay:
			if phaseTicks >= 20 {
				pad = uint16(input.BtnRight)
				if phaseTicks%48 >= 8 && phaseTicks%48 <= 30 {
					pad |= uint16(input.BtnA)
				}
				if phaseTicks == 35 || phaseTicks == 125 || phaseTicks == 135 || phaseTicks == 240 {
					pad |= uint16(input.BtnB)
				}
				if phaseTicks == 95 || phaseTicks == 215 || phaseTicks == 310 {
					pad |= uint16(input.BtnC)
				}
			}
			if phaseTicks >= 400 {
				phase = phaseBossWarp
				phaseTicks = 0
			} else {
				phaseTicks++
			}

		case phaseBossWarp:
			if phaseTicks == 0 {
				if err := sess.WriteU8(gameAddr+hpOff, maxHP); err != nil {
					t.Fatal(err)
				}
				if err := sess.WriteU32(bodyAddr+bodyXOff, uint32(1640)<<physics.SubShift9); err != nil {
					t.Fatal(err)
				}
				if err := sess.WriteU32(bodyAddr+bodyYOff, uint32(328)<<physics.SubShift9); err != nil {
					t.Fatal(err)
				}
			} else if bossActiveFlag == 1 && cutActive == 1 {
				phase = phaseBossBanter
				phaseTicks = 0
			}
			phaseTicks++

		case phaseBossBanter:
			if cutActive == 1 && phaseTicks >= 14 && phaseTicks%14 == 0 {
				pad = uint16(input.BtnStart)
			} else if cutActive == 0 && bossActiveFlag == 1 && bossStructActive == 1 {
				phase = phaseBossFight
				phaseTicks = 0
			}
			phaseTicks++

		case phaseBossFight:
			if phaseTicks%60 < 25 {
				pad = uint16(input.BtnRight)
			} else if phaseTicks%60 < 50 {
				pad = uint16(input.BtnLeft)
			}
			if phaseTicks%40 >= 10 && phaseTicks%40 <= 22 {
				pad |= uint16(input.BtnA)
			}
			if phaseTicks == 30 || phaseTicks == 90 || phaseTicks == 150 {
				pad |= uint16(input.BtnB)
			}
			if phaseTicks == 60 || phaseTicks == 120 {
				pad |= uint16(input.BtnC)
			}
			if phaseTicks%45 == 0 {
				if err := sess.WriteU8(gameAddr+hpOff, maxHP); err != nil {
					t.Fatal(err)
				}
			}
			phaseTicks++
		}

		if err := sess.WriteU16(padPrevAddr, prevPad); err != nil {
			t.Fatal(err)
		}
		if err := sess.WriteU16(padCurrAddr, pad); err != nil {
			t.Fatal(err)
		}
		prevPad = pad

		// Break at Draw() to profile Update scanlines cleanly (commitHardwareFrameMD may be inlined).
		mustContinue()
		vLineDrw := mustU8(0xC00008)

		if f > 1 {
			dt := vblUpd - prevVbl
			if dt == 0 {
				t.Fatalf("VBlank counter stalled at f=%d phase=%d (vbl=%d)", f, phase, vblUpd)
			}
			if phase == phasePlay && phaseTicks > 25 {
				playVbl += dt
				playFrames++
				if dt > 1 {
					playSlow++
					if playSlow <= 20 {
						t.Logf("PLAY slow frame f=%d tick=%d: deltaVbl=%d prev=(vUpd=%d vDrw=%d camX=%d) curr=(vUpd=%d vDrw=%d camX=%d) stars=%d form=%d",
							f, phaseTicks, dt, prevVLineUpd, prevVLineDrw, prevCamX, vLineUpd, vLineDrw, mustU16(gameAddr+camOff), mustU8(gameAddr+starsOff), mustU8(gameAddr+formOff))
					}
				}
				if cx := mustU16(gameAddr + camOff); cx > maxCamX {
					maxCamX = cx
				}
				if st := mustU8(gameAddr + starsOff); st > maxStars {
					maxStars = st
				}
				if mustU8(gameAddr+formOff) == formPureCat {
					sawPureCat = true
				}
				if mustU8(gameAddr+haloActiveOff) != 0 {
					sawHalo = true
				}
				if mustU8(gameAddr+scratchOff) != 0 {
					sawScratch = true
				}
			} else if phase == phaseBossFight && phaseTicks > 8 {
				if bossActiveFlag == 1 && bossStructActive == 1 {
					bossActiveConfirmed = true
				}
				bossVbl += dt
				bossFrames++
				if dt > 1 {
					bossSlow++
					if bossSlow <= 20 {
						t.Logf("BOSS slow frame f=%d tick=%d: deltaVbl=%d (vLineUpd=%d vLineDrw=%d) bossActive=%d/%d",
							f, phaseTicks, dt, vLineUpd, vLineDrw, bossActiveFlag, bossStructActive)
					}
				}
				if bossFrames >= 200 {
					break
				}
			}
		}
		prevVbl = vblUpd
		prevVLineUpd = vLineUpd
		prevVLineDrw = vLineDrw
		prevCamX = mustU16(gameAddr + camOff)
	}

	if playFrames < 250 || playVbl == 0 {
		t.Fatalf("did not reach sufficient Stage 1 gameplay frames in BlastEm: frames=%d vbl=%d (phase=%d)", playFrames, playVbl, phase)
	}
	playFPS := 60.0 * float64(playFrames) / float64(playVbl)
	t.Logf("BlastEm Stage 1 Gameplay 60 FPS: steadyFPS=%.2f (frames=%d, vblanks=%d, slow=%d) | progress: camX=%d stars=%d halo=%v pureCat=%v scratch=%v",
		playFPS, playFrames, playVbl, playSlow, maxCamX, maxStars, sawHalo, sawPureCat, sawScratch)
	if maxCamX < 350 || maxStars == 0 || !sawHalo || !sawPureCat || !sawScratch {
		t.Fatalf("Stage 1 gameplay did not progress/exercise combat as expected: camX=%d stars=%d halo=%v pureCat=%v scratch=%v",
			maxCamX, maxStars, sawHalo, sawPureCat, sawScratch)
	}
	if playSlow > 0 || playFPS < 59.0 {
		t.Fatalf("Chibi Tenshi BlastEm gameplay dropped frames: fps=%.2f slow=%d", playFPS, playSlow)
	}

	if !bossActiveConfirmed || bossFrames < 180 || bossVbl == 0 {
		t.Fatalf("did not complete Boss Arena DMA stress in BlastEm: confirmed=%v frames=%d vbl=%d phase=%d",
			bossActiveConfirmed, bossFrames, bossVbl, phase)
	}
	bossFPS := 60.0 * float64(bossFrames) / float64(bossVbl)
	t.Logf("BlastEm Boss Arena DMA Stress 60 FPS: steadyFPS=%.2f (frames=%d, vblanks=%d, slow=%d)",
		bossFPS, bossFrames, bossVbl, bossSlow)
	if bossSlow > 0 || bossFPS < 59.0 {
		t.Fatalf("Chibi Tenshi BlastEm boss arena dropped frames: fps=%.2f slow=%d", bossFPS, bossSlow)
	}
}
