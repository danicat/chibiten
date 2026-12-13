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

//go:build !chibiten_md && !chibiten_scd_sub

package sim

import (
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/examples/aethervanguard/shared"
	"github.com/danicat/chibiten/examples/aethervanguard/view"
	"github.com/danicat/chibiten/segacd"
	"github.com/danicat/chibiten/sram"
	"github.com/danicat/chibiten/target"
)

func setupDualTestRunner(t *testing.T) (*Sim, *view.View, *segacd.HeadlessRunner[shared.FramePacket]) {
	t.Helper()
	if err := target.SetDesktopTarget("scd"); err != nil {
		t.Fatalf("SetDesktopTarget(scd): %v", err)
	}
	disc.SetRootDir(filepath.Join("..", "data"))
	_ = sram.Clear()

	s := New()
	v := view.New()
	r, err := segacd.NewHeadlessRunner[shared.FramePacket](s, v, shared.DualConfig())
	if err != nil {
		t.Fatalf("NewHeadlessRunner: %v", err)
	}
	return s, v, r
}

func TestPowerOf2HotStructSizes(t *testing.T) {
	if got := unsafe.Sizeof(Enemy{}); got != 16 {
		t.Errorf("unsafe.Sizeof(Enemy{}) = %d, want 16", got)
	}
	if got := unsafe.Sizeof(enemyAABB{}); got != 16 {
		t.Errorf("unsafe.Sizeof(enemyAABB{}) = %d, want 16", got)
	}
	if got := unsafe.Sizeof(Bullet{}); got != 16 {
		t.Errorf("unsafe.Sizeof(Bullet{}) = %d, want 16", got)
	}
	if got := unsafe.Sizeof(Pickup{}); got != 8 {
		t.Errorf("unsafe.Sizeof(Pickup{}) = %d, want 8", got)
	}
	if got := unsafe.Sizeof(Explosion{}); got != 8 {
		t.Errorf("unsafe.Sizeof(Explosion{}) = %d, want 8", got)
	}
	if got := unsafe.Sizeof(shared.SpriteDesc{}); got != 8 {
		t.Errorf("unsafe.Sizeof(shared.SpriteDesc{}) = %d, want 8", got)
	}
	if got := unsafe.Sizeof(shared.HighScoreEntry{}); got != 8 {
		t.Errorf("unsafe.Sizeof(shared.HighScoreEntry{}) = %d, want 8", got)
	}
}

func TestDualCPUCollectFirstWeaponsSiphonAndBombRules(t *testing.T) {
	s, _, r := setupDualTestRunner(t)

	// Boot frames: Frame 0 priming, Frame 1 BOOT.PAK, Frame 2 Intro PlaneRebuild.
	for i := 0; i < 4; i++ {
		if err := r.Step(0, 0); err != nil {
			t.Fatalf("boot Step %d: %v", i, err)
		}
	}
	if !s.bootStaged || !s.sfx.Loaded() {
		t.Fatalf("boot assets not ready: bootStaged=%v sfxLoaded=%v", s.bootStaged, s.sfx.Loaded())
	}
	if used := s.cache.Used(); used == 0 || used > 160*1024 {
		t.Fatalf("unexpected PRG-RAM cache usage = %d B (want 1..163840 B)", used)
	}

	// Skip Intro -> Title -> Start Game.
	if err := r.Step(segacd.BtnStart, 0); err != nil {
		t.Fatalf("skip intro: %v", err)
	}
	for i := 0; i < 20; i++ {
		if err := r.Step(0, 0); err != nil {
			t.Fatalf("title idle %d: %v", i, err)
		}
	}
	if err := r.Step(segacd.BtnStart, 0); err != nil {
		t.Fatalf("start game: %v", err)
	}
	if err := r.Step(0, 0); err != nil {
		t.Fatalf("post-start step: %v", err)
	}

	if s.state != shared.StateAct1 {
		t.Fatalf("state = %d, want StateAct1", s.state)
	}
	if s.weapon != shared.WeaponPulse || s.weaponMask != (1<<shared.WeaponPulse) || s.weaponLevels != [5]uint8{1, 0, 0, 0, 0} {
		t.Fatalf("collect-first start violated: w=%d mask=0x%X levels=%v", s.weapon, s.weaponMask, s.weaponLevels)
	}

	// Siphon Spread Turret -> unlocks Spread Lv1, then Lv2, then Lv3, capped at Lv3.
	siphon := func(kind EnemyKind) {
		t.Helper()
		s.clearEntities()
		s.invulnTimer = 120
		s.spawnTimer = 255
		s.spawnEnemy(kind, s.playerX+48, s.playerY)
		prev := s.siphonSteals
		if err := r.Step(segacd.BtnC, 0); err != nil {
			t.Fatalf("launch drone: %v", err)
		}
		for f := 0; f < 100 && s.siphonSteals == prev; f++ {
			s.spawnTimer = 255
			s.invulnTimer = 120
			if err := r.Step(0, 0); err != nil {
				t.Fatalf("siphon step %d: %v", f, err)
			}
		}
		if s.siphonSteals == prev {
			t.Fatalf("TOZ drone did not steal weapon from enemy kind %d", kind)
		}
	}

	siphon(enemySpreadTurret)
	if s.weapon != shared.WeaponSpread || s.weaponLevels[shared.WeaponSpread] != 1 {
		t.Fatalf("after 1st spread siphon: w=%d lv=%d", s.weapon, s.weaponLevels[shared.WeaponSpread])
	}
	siphon(enemySpreadTurret)
	if s.weaponLevels[shared.WeaponSpread] != 2 {
		t.Fatalf("after 2nd spread siphon: lv=%d, want 2", s.weaponLevels[shared.WeaponSpread])
	}

	// Rule 1 Sacrifice Bomb: sacrifices Spread, keeps TOZ Drone online.
	s.spawnTimer = 255
	if err := r.Step(segacd.BtnZ, 0); err != nil {
		t.Fatalf("bomb 1: %v", err)
	}
	if (s.weaponMask&(1<<shared.WeaponSpread)) != 0 || s.weapon != shared.WeaponPulse || s.drone.state == shared.DroneOffline {
		t.Fatalf("Rule 1 bomb failed: w=%d mask=0x%X drone=%d", s.weapon, s.weaponMask, s.drone.state)
	}
	if err := r.Step(0, 0); err != nil {
		t.Fatalf("bomb 1 release: %v", err)
	}

	// Rule 2 Sacrifice Bomb: sacrifices TOZ Drone -> 900-frame recharge.
	s.spawnTimer = 255
	if err := r.Step(segacd.BtnZ, 0); err != nil {
		t.Fatalf("bomb 2: %v", err)
	}
	if s.drone.state != shared.DroneOffline || s.droneRecharge != droneBombRegenFrames {
		t.Fatalf("Rule 2 bomb failed: drone=%d recharge=%d", s.drone.state, s.droneRecharge)
	}
	if err := r.Step(0, 0); err != nil {
		t.Fatalf("bomb 2 release: %v", err)
	}

	// Rule 3 Sacrifice Bomb: disabled flash when only Pulse + offline Drone.
	if err := r.Step(segacd.BtnZ, 0); err != nil {
		t.Fatalf("bomb 3: %v", err)
	}
	if s.bombDisabledFlash == 0 {
		t.Fatalf("Rule 3 bomb failed: expected bombDisabledFlash > 0")
	}

	// Verify 0 VBlank spills so far.
	if spills := r.MainContext().Screen.VBlankSpillCount(); spills != 0 {
		t.Fatalf("VBlankSpillCount = %d, want 0", spills)
	}
}

func TestDualCPUASICMode2MAndCampaignZeroSpills(t *testing.T) {
	s, _, r := setupDualTestRunner(t)

	for i := 0; i < 4; i++ {
		if err := r.Step(0, 0); err != nil {
			t.Fatalf("boot step %d: %v", i, err)
		}
	}
	s.startNewGame()
	s.invulnTimer = 255

	// Jump into late Stage 1C Asteroid Belt -> verify 1M -> 2M dynamic ASIC switch & non-zero Earth image!
	s.actPhase = 2
	s.waveSpawned = 14
	s.spawnTimer = 255
	s.clearEntities()

	saw2M := false
	sawNonZeroEarth := false
	for f := 0; f < 16; f++ {
		s.invulnTimer = 255
		s.spawnTimer = 255
		if err := r.Step(0, 0); err != nil {
			t.Fatalf("late 1C step %d: %v", f, err)
		}
		if r.MainContext().Mode() == segacd.Mode2M {
			saw2M = true
			img := r.MainContext().ASICImage()
			for i := 0; i < len(img); i++ {
				if img[i] != 0 {
					sawNonZeroEarth = true
					break
				}
			}
		}
	}
	if !saw2M {
		t.Fatalf("expected dynamic 1M -> 2M mode transition for ASIC Earth in late Stage 1C")
	}
	if !sawNonZeroEarth {
		t.Fatalf("expected non-zero rendered Earth pixels in MainContext.ASICImage() on desktop bridge")
	}

	// Step through Trans 1->2 into Stage 2A -> verify clean return to pipelined Mode1M!
	s.enterTrans1To2()
	for f := 0; f < 210; f++ {
		s.invulnTimer = 255
		s.spawnTimer = 255
		if err := r.Step(0, 0); err != nil {
			t.Fatalf("trans 1->2 step %d: %v", f, err)
		}
	}
	if s.state != shared.StateAct2 {
		t.Fatalf("state after Trans 1->2 = %d, want StateAct2", s.state)
	}
	if r.MainContext().Mode() != segacd.Mode1M {
		t.Fatalf("expected clean 2M -> 1M return in Stage 2A, got mode=%d", r.MainContext().Mode())
	}

	// Stage 2B Re-Entry -> Trans 2->3 -> Stage 3 -> Boss -> Boss Bomb Rule 4 -> Ending + _BURAM save!
	s.actPhase = 1
	s.phaseTimer = 0
	for f := 0; f < 40; f++ {
		s.invulnTimer = 255
		s.spawnTimer = 255
		if err := r.Step(0, 0); err != nil {
			t.Fatalf("stage 2B step %d: %v", f, err)
		}
	}
	s.enterTrans2To3()
	for f := 0; f < 200; f++ {
		s.invulnTimer = 255
		s.spawnTimer = 255
		if err := r.Step(0, 0); err != nil {
			t.Fatalf("trans 2->3 step %d: %v", f, err)
		}
	}
	if s.state != shared.StateAct3 {
		t.Fatalf("state after Trans 2->3 = %d, want StateAct3", s.state)
	}
	s.enterBossFight()
	for f := 0; f < 85; f++ {
		s.invulnTimer = 255
		if err := r.Step(0, 0); err != nil {
			t.Fatalf("boss step %d: %v", f, err)
		}
	}
	// Rule 4: bomb at full Boss HP must NOT instant-kill Boss.
	s.triggerSacrificeBomb()
	if s.boss.coreHP <= 0 || s.bossDyingTimer > 0 {
		t.Fatalf("Rule 4 Boss protection failed: coreHP=%d dying=%d", s.boss.coreHP, s.bossDyingTimer)
	}

	// Defeat Boss -> watch death climax -> Ending + _BURAM high score save!
	s.score = 25000
	s.defeatBoss()
	for f := 0; f < 100; f++ {
		if err := r.Step(0, 0); err != nil {
			t.Fatalf("boss death step %d: %v", f, err)
		}
	}
	if s.state != shared.StateEnding || !s.sramSaved {
		t.Fatalf("expected StateEnding with sramSaved=true, got state=%d sramSaved=%v", s.state, s.sramSaved)
	}

	// Verify fresh Sim reads back the persisted _BURAM score (25,000 + 5,000 boss bonus = 30,000)!
	s2 := New()
	s2.initDefaultHighScores()
	s2.loadHighScores()
	if s2.highScores[0].Score != 30000 {
		t.Fatalf("BURAM persisted top score = %d, want 30000", s2.highScores[0].Score)
	}

	// Verify ZERO VBlank spills across the entire 3-stage campaign + ASIC + Boss!
	if spills := r.MainContext().Screen.VBlankSpillCount(); spills != 0 {
		t.Fatalf("VBlankSpillCount = %d across full campaign, want 0", spills)
	}
}
