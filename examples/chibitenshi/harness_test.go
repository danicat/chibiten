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
	"github.com/danicat/chibiten/internal/engine"
	"github.com/danicat/chibiten/internal/mdtest"
	"github.com/danicat/chibiten/physics"
	"github.com/danicat/chibiten/scene"
)

// showcase drives one deterministic headless run of Chibi Tenshi.
type showcase struct {
	t    *testing.T
	host *chibiten.HeadlessHost
	n    int
}

func resetGameGlobals() {
	tenshiGame = chibiTenshiGame{}
	director = scene.Director{}
	paprikaBody = physics.Body{}
	gamePal = [chibiten.PaletteColors]chibiten.Color{}
	clear(skyRowBuf[:])
	musStarted = false
	curSong = songNone
	lastPaprikaKey = 0xFFFF
	lastShoyuKey = 0xFF
	lastSophieKey = 0xFF
	lastBossDMAKey = 0xFFFF
	lastBiomeWaterFrame = 0xFF
	mdtest.ResetAudioState()
}

func newShowcase(t *testing.T) *showcase {
	t.Helper()
	engine.ResetDefaultDesktopSRAM()
	t.Cleanup(func() { engine.ResetDefaultDesktopSRAM() })
	resetGameGlobals()
	return &showcase{t: t, host: chibiten.NewHeadlessHost(&tenshiGame)}
}

func newShowcaseWithSRAMFile(t *testing.T, sramPath string) *showcase {
	t.Helper()
	t.Cleanup(func() { engine.ResetDefaultDesktopSRAM() })
	resetGameGlobals()
	host, err := chibiten.NewHeadlessHostWithSRAMFile(&tenshiGame, sramPath)
	if err != nil {
		t.Fatalf("NewHeadlessHostWithSRAMFile: %v", err)
	}
	return &showcase{t: t, host: host}
}

func (s *showcase) step(pad input.Button) {
	s.t.Helper()
	if err := s.host.Step(pad, 0); err != nil {
		s.t.Fatalf("Step %d: %v", s.n, err)
	}
	s.n++
}

func (s *showcase) run(pad input.Button, frames int) {
	s.t.Helper()
	for range frames {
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

func (s *showcase) waitSceneReady(mode uint8, limit int) {
	s.t.Helper()
	for range limit {
		if director.ActiveMode == mode && tenshiGame.drawMode == mode &&
			!director.Transitioning() && !director.Fader.Busy() {
			s.step(0)
			return
		}
		s.step(0)
	}
	s.t.Fatalf("scene did not settle into mode %d (active=%d draw=%d trans=%v fade=%v)",
		mode, director.ActiveMode, tenshiGame.drawMode, director.Transitioning(), director.Fader.Busy())
}

// qaShot writes a 2x nearest-neighbor PNG to CHIBITEN_QA_SCREEN_DIR when set.
// It fails fast if called while a scene transition or palette fade is still active.
func (s *showcase) qaShot(name string) {
	s.t.Helper()
	if director.Transitioning() || director.Fader.Busy() {
		s.t.Fatalf("qaShot(%s) called while transition/fade active (trans=%v fade=%v)",
			name, director.Transitioning(), director.Fader.Busy())
	}
	dir := os.Getenv("CHIBITEN_QA_SCREEN_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		s.t.Fatalf("MkdirAll %s: %v", dir, err)
	}
	if err := mdtest.WriteScaledPNG(filepath.Join(dir, name), s.host.VDP.FrameRGBA[:], 320, 224, 2); err != nil {
		s.t.Fatalf("WriteScaledPNG %s: %v", name, err)
	}
}

func (s *showcase) placePlayer(x, y int16, grounded bool) {
	paprikaBody.X = int32(x) << physics.SubShift9
	paprikaBody.Y = int32(y) << physics.SubShift9
	paprikaBody.VX = 0
	paprikaBody.VY = 0
	paprikaBody.Grounded = grounded
	tenshiGame.hurtLockTimer = 0
}

func (s *showcase) skipBanter() {
	s.t.Helper()
	for i := 0; i < 60 && tenshiGame.cutscene.active && tenshiGame.cutscene.lockIn > 0; i++ {
		s.step(0)
	}
	s.press(input.BtnStart)
	for i := 0; i < 10 && (tenshiGame.cutscene.active || tenshiGame.cutscene.restorePlane); i++ {
		s.step(0)
	}
	if tenshiGame.cutscene.active {
		s.t.Fatalf("in-stage banter cutID=%d did not close", tenshiGame.cutscene.cutID)
	}
}

func (s *showcase) enterStage(stageIdx uint8) {
	s.t.Helper()
	tenshiGame.stageIdx = stageIdx
	tenshiGame.checkpointReached = false
	tenshiGame.drawMode = 0
	director.Go(modePlay, scene.FadeOut(2))
	s.waitSceneReady(modePlay, 120)
	if tenshiGame.stageIdx != stageIdx {
		s.t.Fatalf("expected stageIdx=%d, got %d", stageIdx, tenshiGame.stageIdx)
	}
}

func (s *showcase) startStageDirect(stageIdx uint8) {
	s.t.Helper()
	s.waitSceneReady(modeTitle, 60)
	s.enterStage(stageIdx)
}

func (s *showcase) ringBellWithHalo(bellX, bellY int16) {
	s.t.Helper()
	tenshiGame.setForm(formCatGirl)
	tenshiGame.carriedBall = -1
	tenshiGame.halo = haloState{}
	tenshiGame.seraph = seraphWave{}
	tenshiGame.facingLeft = false
	s.placePlayer(bellX-32, bellY+22, false)
	s.press(input.BtnB)
	for i := 0; i < 24 && tenshiGame.halo.active; i++ {
		s.step(0)
	}
}

func (s *showcase) collectChimeAndAdvance(wantClearCut uint8, wantNextStage uint8) {
	s.t.Helper()
	if !tenshiGame.chimeSpawned {
		s.t.Fatalf("expected Star Chime to be spawned on stage %d", tenshiGame.stageIdx)
	}
	tenshiGame.hp = maxHP
	s.placePlayer(tenshiGame.chimeX, tenshiGame.chimeY, true)
	s.step(0)
	if !tenshiGame.chimeCollected {
		s.t.Fatalf("expected Star Chime pickup at (%d,%d)", tenshiGame.chimeX, tenshiGame.chimeY)
	}
	s.waitSceneReady(modeStageClear, 180)
	if n := s.nonBlack(); n < 15000 {
		s.t.Fatalf("stage %d clear screen looks blank: %d lit pixels", tenshiGame.stageIdx, n)
	}
	for i := 0; i < 100 && tenshiGame.modeTimer <= 90; i++ {
		s.step(0)
	}
	s.press(input.BtnA)
	s.waitSceneReady(modeCutscene, 120)
	if tenshiGame.cutscene.cutID != wantClearCut {
		s.t.Fatalf("expected clear cutscene %d, got %d", wantClearCut, tenshiGame.cutscene.cutID)
	}
	s.press(input.BtnStart)
	s.waitSceneReady(modePlay, 120)
	if tenshiGame.stageIdx != wantNextStage {
		s.t.Fatalf("expected next stage %d, got %d", wantNextStage, tenshiGame.stageIdx)
	}
}

func stageQuotasArray() [numStages]uint8 {
	var q [numStages]uint8
	for i := uint8(0); i < numStages; i++ {
		q[i] = stageStarQuota(i)
	}
	return q
}

func findGizmoIdx(t *testing.T, kind uint8) int {
	t.Helper()
	for i := uint8(0); i < tenshiGame.gizmoCount; i++ {
		if tenshiGame.gizmos[i].kind == kind {
			return int(i)
		}
	}
	t.Fatalf("gizmo kind %d not found on stage %d", kind, tenshiGame.stageIdx)
	return -1
}

func findFoodBowls(t *testing.T) []int {
	t.Helper()
	var out []int
	for i := uint8(0); i < tenshiGame.treatCount; i++ {
		if tenshiGame.treats[i].isFood {
			out = append(out, int(i))
		}
	}
	if len(out) == 0 {
		t.Fatalf("no Food Bowls found on stage %d", tenshiGame.stageIdx)
	}
	return out
}

func findClimaxBells(t *testing.T, desc *stageDesc) []int {
	t.Helper()
	arenaStartX := int16(desc.arenaStartCol << 3)
	var out []int
	for i := uint8(0); i < tenshiGame.gizmoCount; i++ {
		z := &tenshiGame.gizmos[i]
		if z.kind == gizmoBellSwitch && z.x >= arenaStartX {
			out = append(out, int(i))
		}
	}
	if len(out) != int(desc.climaxBellsReq) {
		t.Fatalf("stage %d climax bells count=%d, want %d", tenshiGame.stageIdx, len(out), desc.climaxBellsReq)
	}
	return out
}
