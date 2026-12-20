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
	"testing"

	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/physics"
)

// TestChibiTenshiAllStagesBossesAndEnding plays through all 5 stages, all 3 bosses,
// both Bell Climax arenas, Grand Ending, Credits Roll, and the 100% Secret Card.
func TestChibiTenshiAllStagesBossesAndEnding(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping slow Chibi Tenshi test in -short mode")
	}
	s := newShowcase(t)
	s.waitSceneReady(modeTitle, 60)

	// Start campaign -> skip cutIntro -> enter Stage 1.
	s.press(input.BtnStart)
	s.waitSceneReady(modeCutscene, 120)
	s.press(input.BtnStart)
	s.waitSceneReady(modePlay, 120)

	// STAGE 1: Sunlit Sky Meadow & Boss King Grumblepuff (6 HP, 2 phases) with smooth bStateIntroPan.
	s.placePlayer(int16(stage1Desc.arenaLockCol<<3)+16, bossFloorY(&stage1Desc)-8, true)
	s.step(0)
	if !tenshiGame.arenaLocked || !tenshiGame.bossActive || !tenshiGame.bossGateClosed || tenshiGame.boss.state != bStateIntroPan {
		t.Fatalf("expected Stage 1 smooth boss intro pan (bStateIntroPan), got locked=%v bossActive=%v gate=%v state=%d",
			tenshiGame.arenaLocked, tenshiGame.bossActive, tenshiGame.bossGateClosed, tenshiGame.boss.state)
	}
	for i := 0; i < 160 && !tenshiGame.cutscene.active; i++ {
		s.step(0)
	}
	if !tenshiGame.cutscene.active || tenshiGame.cutscene.cutID != cutS1PreBoss {
		t.Fatalf("expected Stage 1 cutS1PreBoss after intro pan, got active=%v cutID=%d timer=%d",
			tenshiGame.cutscene.active, tenshiGame.cutscene.cutID, tenshiGame.bossIntroTimer)
	}
	s.skipBanter()
	if !tenshiGame.boss.active || tenshiGame.boss.kind != bossKingGrumble || tenshiGame.boss.hp != 6 {
		t.Fatalf("expected King Grumblepuff active with 6 HP, got active=%v kind=%d hp=%d",
			tenshiGame.boss.active, tenshiGame.boss.kind, tenshiGame.boss.hp)
	}
	s.placePlayer(tenshiGame.arenaSealX+64, bossFloorY(&stage1Desc)-8, true)
	s.run(0, 14)
	if !tenshiGame.hudBossMode {
		t.Fatal("expected Boss HP bar HUD mode active for King Grumblepuff")
	}
	s.qaShot("04_stage1_boss_grumblepuff.png")

	// Hit 1: Pure Cat Claw Scratch (1 dmg -> 5 HP).
	tenshiGame.boss.invuln = 0
	tenshiGame.scratchBossHit = false
	if !tenshiGame.hitBossWithClaw(tenshiGame.boss.x-24, tenshiGame.boss.x-20, tenshiGame.boss.y-30, tenshiGame.boss.x+20, tenshiGame.boss.y, 1) || tenshiGame.boss.hp != 5 {
		t.Fatalf("expected Claw Scratch hit on Grumblepuff -> 5 HP, got hp=%d", tenshiGame.boss.hp)
	}
	// Hit 2: Cat-Girl Halo Boomerang (1 dmg -> 4 HP).
	s.run(0, 52)
	tenshiGame.boss.invuln = 0
	tenshiGame.halo = haloState{active: true, phase: haloOut, x: tenshiGame.boss.x, y: tenshiGame.boss.y - 16, timer: 20}
	tenshiGame.hitBossWithHalo()
	tenshiGame.halo.active = false
	if tenshiGame.boss.hp != 4 {
		t.Fatalf("expected Halo Boomerang hit on Grumblepuff -> 4 HP, got hp=%d", tenshiGame.boss.hp)
	}
	// Hit 3: armed Paper Ball (1 dmg -> 3 HP, triggers Phase 2 transition).
	s.run(0, 52)
	tenshiGame.boss.invuln = 0
	b := &tenshiGame.balls[0]
	*b = paperBall{x: tenshiGame.boss.x - 8, y: tenshiGame.boss.y - 20, armed: true}
	if !tenshiGame.hitBossWithBall(b) || tenshiGame.boss.hp != 3 || tenshiGame.boss.phase != 2 {
		t.Fatalf("expected paper ball hit on Grumblepuff -> Phase 2 at 3 HP, got hp=%d phase=%d",
			tenshiGame.boss.hp, tenshiGame.boss.phase)
	}
	// Hit 4 & 5: reflected Dream-Orbs (2 dmg -> 1 HP, then 2 dmg -> 0 HP Defeat).
	s.run(0, 70)
	tenshiGame.boss.invuln = 0
	if !tenshiGame.damageBoss(2, false) || tenshiGame.boss.hp != 1 {
		t.Fatalf("expected Grumblepuff at 1 HP, got hp=%d", tenshiGame.boss.hp)
	}
	s.run(0, 60)
	tenshiGame.boss.invuln = 0
	if !tenshiGame.damageBoss(2, false) || tenshiGame.boss.hp != 0 || tenshiGame.boss.state != bStateDefeat {
		t.Fatalf("expected Grumblepuff defeat at 0 HP, got hp=%d state=%d", tenshiGame.boss.hp, tenshiGame.boss.state)
	}
	for i := 0; i < 120 && !tenshiGame.chimeSpawned; i++ {
		s.step(0)
	}
	if !tenshiGame.boss.defeated || !tenshiGame.chimeSpawned {
		t.Fatalf("expected Grumblepuff defeated and Star Chime spawned, got defeated=%v chime=%v",
			tenshiGame.boss.defeated, tenshiGame.chimeSpawned)
	}
	s.collectChimeAndAdvance(cutS1Clear, 1)

	// STAGE 2: Honeycomb Windmills (Solo Paprika, Updraft Lift + Stage 2 Boss Queen Honeybell).
	if tenshiGame.shoyu.x >= 0 || tenshiGame.sophie.x >= 0 {
		t.Fatalf("expected Stage 2 solo Paprika (no companions), got shoyu=%d sophie=%d", tenshiGame.shoyu.x, tenshiGame.sophie.x)
	}
	s.placePlayer(268, stage2Desc.spawnY, true)
	s.run(0, 12)
	s.qaShot("05_stage2_windmills.png")

	updraft := tenshiGame.gizmos[findGizmoIdx(t, gizmoWindUpdraft)]
	tenshiGame.setForm(formCatGirl)
	s.placePlayer(updraft.x+8, updraft.y-28, false)
	startY := int16(paprikaBody.Y >> physics.SubShift9)
	sawUpdraftFlutter := false
	for range 22 {
		s.step(input.BtnA)
		if tenshiGame.fluttering {
			sawUpdraftFlutter = true
		}
	}
	s.step(0)
	afterY := int16(paprikaBody.Y >> physics.SubShift9)
	if afterY >= startY-16 || !sawUpdraftFlutter {
		t.Fatalf("expected Stage 2 Wind Updraft to lift Paprika, startY=%d afterY=%d flutter=%v",
			startY, afterY, sawUpdraftFlutter)
	}

	s.placePlayer(int16(stage2Desc.arenaLockCol<<3)+16, bossFloorY(&stage2Desc)-8, true)
	s.step(0)
	if !tenshiGame.arenaLocked || !tenshiGame.bossActive || tenshiGame.boss.kind != bossHoneybell || tenshiGame.boss.state != bStateIntroPan {
		t.Fatalf("expected Stage 2 Queen Honeybell intro pan, got locked=%v active=%v kind=%d state=%d",
			tenshiGame.arenaLocked, tenshiGame.bossActive, tenshiGame.boss.kind, tenshiGame.boss.state)
	}
	for i := 0; i < 160 && !tenshiGame.cutscene.active; i++ {
		s.step(0)
	}
	if !tenshiGame.cutscene.active || tenshiGame.cutscene.cutID != cutS2PreBoss {
		t.Fatalf("expected cutS2PreBoss banter for Queen Honeybell, got active=%v cutID=%d",
			tenshiGame.cutscene.active, tenshiGame.cutscene.cutID)
	}
	s.skipBanter()
	if !tenshiGame.boss.active || tenshiGame.boss.kind != bossHoneybell || tenshiGame.boss.hp != 7 {
		t.Fatalf("expected Queen Honeybell active with 7 HP, got active=%v kind=%d hp=%d",
			tenshiGame.boss.active, tenshiGame.boss.kind, tenshiGame.boss.hp)
	}
	for _, wantHP := range []uint8{5, 3, 1, 0} {
		s.run(0, 68)
		tenshiGame.boss.invuln = 0
		tenshiGame.boss.shieldUp = false
		if tenshiGame.boss.state == bStateTransition {
			s.run(0, 56)
			tenshiGame.boss.invuln = 0
			tenshiGame.boss.shieldUp = false
		}
		if !tenshiGame.damageBoss(2, false) || tenshiGame.boss.hp != wantHP {
			t.Fatalf("expected Queen Honeybell HP=%d, got hp=%d state=%d",
				wantHP, tenshiGame.boss.hp, tenshiGame.boss.state)
		}
	}
	for i := 0; i < 120 && !tenshiGame.chimeSpawned; i++ {
		s.step(0)
	}
	if !tenshiGame.boss.defeated || !tenshiGame.chimeSpawned {
		t.Fatalf("expected Queen Honeybell defeated and Amber Star Chime spawned, got defeated=%v chime=%v",
			tenshiGame.boss.defeated, tenshiGame.chimeSpawned)
	}
	s.collectChimeAndAdvance(cutS2Clear, 2)

	// STAGE 3: Lantern Cloud Harbor (Sophie beat, Ferries, Shell-Snorer Flip, Captain Ticktock).
	tenshiGame.setForm(formCatGirl)
	tenshiGame.halo = haloState{}
	tenshiGame.facingLeft = false
	shellIdx := -1
	for i := uint8(0); i < tenshiGame.enemyCount; i++ {
		if tenshiGame.enemies[i].kind == enemyShellSnorer {
			shellIdx = int(i)
			break
		}
	}
	if shellIdx < 0 {
		t.Fatal("expected Stage 3 to contain a Shell-Snorer")
	}
	s.placePlayer(tenshiGame.enemies[shellIdx].x-48, tenshiGame.enemies[shellIdx].y-8, true)
	s.press(input.BtnB)
	for i := 0; i < 24 && tenshiGame.enemies[shellIdx].state != eStateFlipped; i++ {
		s.step(0)
	}
	if tenshiGame.enemies[shellIdx].state != eStateFlipped {
		t.Fatalf("expected Halo Boomerang to flip Stage 3 Shell-Snorer, got state=%d", tenshiGame.enemies[shellIdx].state)
	}

	ferry := &tenshiGame.gizmos[findGizmoIdx(t, gizmoMovingPlat)]
	s.placePlayer(ferry.x+24, ferry.y-8, true)
	startFerryPX := int16(paprikaBody.X >> physics.SubShift9)
	s.run(0, 14)
	endFerryPX := int16(paprikaBody.X >> physics.SubShift9)
	if !tenshiGame.onMovingPlat || endFerryPX == startFerryPX {
		t.Fatalf("expected Stage 3 Moving Ferry to carry Paprika, onPlat=%v x=%d->%d",
			tenshiGame.onMovingPlat, startFerryPX, endFerryPX)
	}
	s.qaShot("06_stage3_harbor.png")

	s.placePlayer(int16(stage3Desc.arenaLockCol<<3)+16, bossFloorY(&stage3Desc)-8, true)
	s.step(0)
	for i := 0; i < 160 && !tenshiGame.cutscene.active; i++ {
		s.step(0)
	}
	if !tenshiGame.arenaLocked || !tenshiGame.cutscene.active || tenshiGame.cutscene.cutID != cutS3PreBoss {
		t.Fatalf("expected cutS3PreBoss banter, got locked=%v active=%v cutID=%d",
			tenshiGame.arenaLocked, tenshiGame.cutscene.active, tenshiGame.cutscene.cutID)
	}
	s.skipBanter()
	if !tenshiGame.boss.active || tenshiGame.boss.kind != bossTicktock || tenshiGame.boss.hp != 7 {
		t.Fatalf("expected Captain Ticktock active with 7 HP, got active=%v kind=%d hp=%d",
			tenshiGame.boss.active, tenshiGame.boss.kind, tenshiGame.boss.hp)
	}
	s.placePlayer(tenshiGame.arenaSealX+64, bossFloorY(&stage3Desc)-8, true)
	s.run(0, 14)
	if !tenshiGame.hudBossMode {
		t.Fatal("expected Boss HP bar HUD mode active for Captain Ticktock")
	}
	s.qaShot("07_stage3_boss_ticktock.png")

	// Frontal shield blocks paper ball and frontal claw scratch.
	tenshiGame.boss.shieldUp = true
	tenshiGame.boss.facingLeft = true
	tenshiGame.boss.invuln = 0
	b3 := &tenshiGame.balls[0]
	*b3 = paperBall{x: tenshiGame.boss.x - 14, y: tenshiGame.boss.y - 24, vx: 10, armed: true}
	if !tenshiGame.hitBossWithBall(b3) || tenshiGame.boss.hp != 7 {
		t.Fatalf("expected Ticktock frontal shield to deflect ball with 0 dmg, got hp=%d", tenshiGame.boss.hp)
	}
	tenshiGame.scratchBossHit = false
	if !tenshiGame.hitBossWithClaw(tenshiGame.boss.x-24, tenshiGame.boss.x-24, tenshiGame.boss.y-30, tenshiGame.boss.x-4, tenshiGame.boss.y, 2) || tenshiGame.boss.hp != 7 {
		t.Fatalf("expected Ticktock frontal shield to deflect frontal Claw Scratch with 0 dmg, got hp=%d", tenshiGame.boss.hp)
	}
	for _, wantHP := range []uint8{5, 3, 1, 0} {
		s.run(0, 68)
		tenshiGame.boss.invuln = 0
		if tenshiGame.boss.state == bStateTransition {
			s.run(0, 56)
			tenshiGame.boss.invuln = 0
		}
		if !tenshiGame.damageBoss(2, false) || tenshiGame.boss.hp != wantHP {
			t.Fatalf("expected Captain Ticktock HP=%d, got hp=%d state=%d",
				wantHP, tenshiGame.boss.hp, tenshiGame.boss.state)
		}
	}
	for i := 0; i < 120 && !tenshiGame.chimeSpawned; i++ {
		s.step(0)
	}
	if !tenshiGame.boss.defeated || !tenshiGame.chimeSpawned {
		t.Fatalf("expected Ticktock defeated and Lantern Star Chime spawned, got defeated=%v chime=%v",
			tenshiGame.boss.defeated, tenshiGame.chimeSpawned)
	}
	s.collectChimeAndAdvance(cutS3Clear, 3)

	// STAGE 4: Crystal Aurora Caverns (Prism Platforms + 2-Bell Choir Climax).
	prismPlat := &tenshiGame.gizmos[findGizmoIdx(t, gizmoMovingPlat)]
	s.placePlayer(prismPlat.x+24, prismPlat.y-8, true)
	startPrismX := int16(paprikaBody.X >> physics.SubShift9)
	s.run(0, 12)
	if !tenshiGame.onMovingPlat || int16(paprikaBody.X>>physics.SubShift9) == startPrismX {
		t.Fatalf("expected Stage 4 Prism Moving Platform to carry Paprika, onPlat=%v", tenshiGame.onMovingPlat)
	}
	s.qaShot("08_stage4_caverns.png")

	s.placePlayer(int16(stage4Desc.arenaLockCol<<3)+16, bossFloorY(&stage4Desc)-8, true)
	s.step(0)
	if !tenshiGame.arenaLocked || stage4Desc.climaxBellsReq != 2 {
		t.Fatalf("expected Stage 4 2-Bell Climax locked, got locked=%v req=%d",
			tenshiGame.arenaLocked, stage4Desc.climaxBellsReq)
	}
	for idx, gi := range findClimaxBells(t, &stage4Desc) {
		z := tenshiGame.gizmos[gi]
		s.ringBellWithHalo(z.x, z.y)
		if tenshiGame.climaxBellsRung != uint8(idx+1) {
			t.Fatalf("expected Stage 4 climaxBellsRung=%d, got %d", idx+1, tenshiGame.climaxBellsRung)
		}
	}
	if !tenshiGame.chimeSpawned {
		t.Fatal("expected Stage 4 Aurora Star Chime to spawn after ringing 2 bells")
	}
	s.collectChimeAndAdvance(cutS4Clear, 4)

	// STAGE 5: Starlit Clocktower (Trio reunion) & Count Nemu 3-Phase Boss -> Ending -> Credits -> Secret 100% -> Awareness.
	if tenshiGame.shoyu.x < 0 || tenshiGame.sophie.x < 0 {
		t.Fatalf("expected Stage 5 full trio reunion, got shoyu=%d sophie=%d", tenshiGame.shoyu.x, tenshiGame.sophie.x)
	}
	s.run(input.BtnRight, 22)
	s.qaShot("09_stage5_clocktower.png")

	s.placePlayer(int16(stage5Desc.arenaLockCol<<3)+16, bossFloorY(&stage5Desc)-8, true)
	s.step(0)
	for i := 0; i < 160 && !tenshiGame.cutscene.active; i++ {
		s.step(0)
	}
	if !tenshiGame.arenaLocked || !tenshiGame.cutscene.active || tenshiGame.cutscene.cutID != cutS5PreBoss {
		t.Fatalf("expected cutS5PreBoss banter, got locked=%v active=%v cutID=%d",
			tenshiGame.arenaLocked, tenshiGame.cutscene.active, tenshiGame.cutscene.cutID)
	}
	s.skipBanter()
	if !tenshiGame.boss.active || tenshiGame.boss.kind != bossCountNemu || tenshiGame.boss.hp != 10 || tenshiGame.boss.phase != 1 {
		t.Fatalf("expected Count Nemu Phase 1 with 10 HP, got active=%v kind=%d hp=%d phase=%d",
			tenshiGame.boss.active, tenshiGame.boss.kind, tenshiGame.boss.hp, tenshiGame.boss.phase)
	}
	s.placePlayer(tenshiGame.arenaSealX+64, bossFloorY(&stage5Desc)-8, true)
	s.run(0, 14)
	if !tenshiGame.hudBossMode {
		t.Fatal("expected Boss HP bar HUD mode active for Count Nemu")
	}
	s.qaShot("10_stage5_boss_nemu.png")

	// Phase 1 -> Phase 2.
	tenshiGame.boss.invuln = 0
	if !tenshiGame.damageBoss(2, false) || tenshiGame.boss.hp != 8 {
		t.Fatalf("expected Count Nemu HP=8, got %d", tenshiGame.boss.hp)
	}
	s.run(0, 52)
	tenshiGame.boss.invuln = 0
	if !tenshiGame.damageBoss(2, false) || tenshiGame.boss.hp != 6 || tenshiGame.boss.phase != 2 {
		t.Fatalf("expected Count Nemu Phase 2 at 6 HP, got hp=%d phase=%d", tenshiGame.boss.hp, tenshiGame.boss.phase)
	}
	s.run(0, 70)

	// Phase 2 -> Phase 3 banter + Observatory updrafts.
	tenshiGame.boss.invuln = 0
	if !tenshiGame.damageBoss(2, false) || tenshiGame.boss.hp != 4 {
		t.Fatalf("expected Count Nemu HP=4, got %d", tenshiGame.boss.hp)
	}
	s.run(0, 52)
	tenshiGame.boss.invuln = 0
	if !tenshiGame.damageBoss(2, false) || tenshiGame.boss.hp != 2 || tenshiGame.boss.phase != 3 {
		t.Fatalf("expected Count Nemu Phase 3 at 2 HP, got hp=%d phase=%d", tenshiGame.boss.hp, tenshiGame.boss.phase)
	}
	if !tenshiGame.cutscene.active || tenshiGame.cutscene.cutID != cutS5Phase3 {
		t.Fatalf("expected cutS5Phase3 mid-fight banter, got active=%v cutID=%d",
			tenshiGame.cutscene.active, tenshiGame.cutscene.cutID)
	}
	s.skipBanter()
	if tenshiGame.invulnTimer < 25 {
		t.Fatalf("expected Phase 3 banter resume to grant player safety invuln, got %d", tenshiGame.invulnTimer)
	}

	s.placePlayer(tenshiGame.arenaSealX+156, bossFloorY(&stage5Desc)-36, false)
	if !tenshiGame.isPlayerInUpdraft() {
		t.Fatal("expected Count Nemu Phase 3 Observatory center updraft to be active")
	}

	// Phase 3 defeat -> Golden Nightcap flight -> cutS5Defeat banter (Nemu stays visible!).
	s.run(0, 65)
	tenshiGame.boss.invuln = 0
	tenshiGame.boss.y = 128
	if !tenshiGame.damageBoss(2, false) || tenshiGame.boss.hp != 0 || !tenshiGame.boss.nightcapFly {
		t.Fatalf("expected Count Nemu defeat with flying Golden Nightcap, got hp=%d nightcapFly=%v",
			tenshiGame.boss.hp, tenshiGame.boss.nightcapFly)
	}
	for i := 0; i < 140 && !tenshiGame.cutscene.active; i++ {
		s.step(0)
	}
	if !tenshiGame.cutscene.active || tenshiGame.cutscene.cutID != cutS5Defeat {
		t.Fatalf("expected cutS5Defeat banter after defeat timer, got active=%v cutID=%d",
			tenshiGame.cutscene.active, tenshiGame.cutscene.cutID)
	}
	if tenshiGame.boss.defeated {
		t.Fatal("Count Nemu boss.defeated must stay false while cutS5Defeat banter is visible")
	}
	s.skipBanter()
	if !tenshiGame.boss.defeated || !tenshiGame.chimeSpawned {
		t.Fatalf("expected Count Nemu defeated & Crown Star Chime spawned after cutS5Defeat, got defeated=%v chime=%v",
			tenshiGame.boss.defeated, tenshiGame.chimeSpawned)
	}

	// Pick up Crown Star Chime -> Stage 5 Clear -> modeEnding (cutEnding).
	tenshiGame.hp = maxHP
	s.placePlayer(tenshiGame.chimeX, tenshiGame.chimeY, true)
	s.step(0)
	s.waitSceneReady(modeStageClear, 180)
	for i := 0; i < 100 && tenshiGame.modeTimer <= 90; i++ {
		s.step(0)
	}
	s.press(input.BtnA)
	s.waitSceneReady(modeEnding, 120)
	if tenshiGame.cutscene.cutID != cutEnding {
		t.Fatalf("expected modeEnding to run cutEnding, got cutID=%d", tenshiGame.cutscene.cutID)
	}
	for range 3 {
		s.run(0, 8)
		s.press(input.BtnA)
		s.run(0, 8)
		s.press(input.BtnA)
	}
	s.run(0, 8)
	s.press(input.BtnA)
	s.run(0, 4)
	if n := s.nonBlack(); n < 20000 {
		t.Fatalf("ending picnic screen looks blank: %d lit pixels", n)
	}
	s.qaShot("14_ending_picnic.png")

	// Skip ending -> modeCredits -> verify scrolling + 100% Secret Card.
	s.press(input.BtnStart)
	s.waitSceneReady(modeCredits, 120)
	s.run(0, 24)
	if tenshiGame.creditsScroll == 0 {
		t.Fatal("expected credits roll to scroll")
	}

	tenshiGame.save.bestTreats = stageQuotasArray()
	tenshiGame.updateStageBestRecords()
	if (tenshiGame.save.flags & saveFlagCrown100) == 0 {
		t.Fatalf("expected saveFlagCrown100 at 130 stars, got flags=0x%02x total=%d",
			tenshiGame.save.flags, tenshiGame.totalBestStars())
	}
	s.press(input.BtnStart)
	s.waitSceneReady(modeCutscene, 120)
	if tenshiGame.cutscene.cutID != cutSecret100 {
		t.Fatalf("expected cutSecret100 after 100%% credits, got cutID=%d", tenshiGame.cutscene.cutID)
	}
	s.run(0, 6) // renders drawCrown100 & secret card cleanly
	// Advance from cutSecret100 -> modeAwareness (Paprika Dedication & Feline Low-Grade Lymphoma Awareness).
	s.press(input.BtnStart)
	s.waitSceneReady(modeAwareness, 120)
	s.run(0, 34)
	s.press(input.BtnA) // page 0 -> page 1
	s.run(0, 34)
	if n := s.nonBlack(); n < 15000 {
		t.Fatalf("awareness tribute page looks blank: %d lit pixels", n)
	}
	s.press(input.BtnA) // page 1 -> Title
	s.waitSceneReady(modeTitle, 120)
}

// TestBossCombatRegressions verifies every P0/P1 boss and climax arena fix.
func TestBossCombatRegressions(t *testing.T) {
	t.Run("Stage4PreLockBellSoftlockRegression", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(3) // Stage 4: 2-Bell Climax
		bells := findClimaxBells(t, &stage4Desc)
		// Ring Bell #1 BEFORE crossing arenaLockCol!
		b0 := tenshiGame.gizmos[bells[0]]
		s.ringBellWithHalo(b0.x, b0.y)
		if !tenshiGame.gizmos[bells[0]].triggered {
			t.Fatal("expected Bell #1 to trigger before arena lock")
		}
		// Now cross arenaLockCol -> triggerArenaLock must sync climaxBellsRung=1!
		s.placePlayer(int16(stage4Desc.arenaLockCol<<3)+16, bossFloorY(&stage4Desc)-8, true)
		s.step(0)
		if !tenshiGame.arenaLocked || tenshiGame.climaxBellsRung != 1 {
			t.Fatalf("expected arena lock to sync pre-rung climax bell (climaxBellsRung=1), got locked=%v rung=%d",
				tenshiGame.arenaLocked, tenshiGame.climaxBellsRung)
		}
		// Ring the remaining bell -> Star Chime MUST spawn (zero softlock!).
		for _, gi := range bells[1:] {
			z := tenshiGame.gizmos[gi]
			s.ringBellWithHalo(z.x, z.y)
		}
		if !tenshiGame.chimeSpawned {
			t.Fatal("expected Stage 4 Star Chime to spawn after ringing remaining climax bell")
		}
	})

	t.Run("TicktockShieldDirectionHaloBounceAndBeamScanlineLimit", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(2) // Stage 3 Captain Ticktock
		s.placePlayer(int16(stage3Desc.arenaLockCol<<3)+16, bossFloorY(&stage3Desc)-8, true)
		s.step(0)
		for i := 0; i < 160 && !tenshiGame.cutscene.active; i++ {
			s.step(0)
		}
		s.skipBanter()

		// 1. Rear Claw Scratch bypasses frontal shield; frontal Claw Scratch is blocked.
		tenshiGame.boss.shieldUp = true
		tenshiGame.boss.facingLeft = true
		tenshiGame.boss.invuln = 0
		tenshiGame.scratchBossHit = false
		if !tenshiGame.hitBossWithClaw(tenshiGame.boss.x+24, tenshiGame.boss.x-10, tenshiGame.boss.y-30, tenshiGame.boss.x+30, tenshiGame.boss.y, 1) || tenshiGame.boss.hp != 6 {
			t.Fatalf("expected rear Claw Scratch to damage Ticktock (7->6 HP), got hp=%d", tenshiGame.boss.hp)
		}

		// 2. Halo hitting frontal shield clangs ONCE (shieldBounced=true, phase=haloReturn) without rapid re-clang.
		tenshiGame.boss.invuln = 0
		tenshiGame.halo = haloState{active: true, phase: haloOut, x: tenshiGame.boss.x - 12, y: tenshiGame.boss.y - 20, vx: 6}
		tenshiGame.hitBossWithHalo()
		if !tenshiGame.halo.shieldBounced || tenshiGame.halo.phase != haloReturn || tenshiGame.boss.hp != 6 {
			t.Fatalf("expected Halo frontal shield clang once (shieldBounced=true, haloReturn, 0 dmg), got bounced=%v phase=%d hp=%d",
				tenshiGame.halo.shieldBounced, tenshiGame.halo.phase, tenshiGame.boss.hp)
		}

		// 3. Active Lantern Beam respects bossBeamBounds (one-sided) and causes ZERO VDP scanline overflows!
		tenshiGame.boss.beamActive = true
		tenshiGame.boss.beamWarn = false
		tenshiGame.boss.facingLeft = true
		beamL, beamR := tenshiGame.bossBeamBounds()
		if beamR > tenshiGame.boss.x {
			t.Fatalf("expected left-facing Lantern Beam right bound (%d) <= boss.x (%d)", beamR, tenshiGame.boss.x)
		}
		if beamL >= beamR {
			t.Fatalf("invalid Lantern Beam bounds [%d..%d]", beamL, beamR)
		}
		s.host.VDP.ScanlineOverflowCount = 0
		s.placePlayer(tenshiGame.boss.x+48, 168, true) // standing safely behind boss!
		tenshiGame.hp = maxHP
		tenshiGame.invulnTimer = 0
		s.run(0, 8)
		if tenshiGame.hp != maxHP {
			t.Fatalf("standing behind Ticktock should not take Lantern Beam damage, got hp=%d", tenshiGame.hp)
		}
		if s.host.VDP.ScanlineOverflowCount != 0 {
			t.Fatalf("Captain Ticktock Lantern Beam caused %d VDP scanline overflow(s)", s.host.VDP.ScanlineOverflowCount)
		}
	})

	t.Run("ReflectedOrbBossComboSeraphHitAndDispenserClear", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(0) // Stage 1 King Grumblepuff (6 HP)
		s.placePlayer(int16(stage1Desc.arenaLockCol<<3)+16, bossFloorY(&stage1Desc)-8, true)
		s.step(0)
		for i := 0; i < 160 && !tenshiGame.cutscene.active; i++ {
			s.step(0)
		}
		s.skipBanter()

		// Spawn a reflected Dream-Orb heading directly into King Grumblepuff (6 -> 4 HP).
		tenshiGame.boss.invuln = 0
		p := tenshiGame.spawnProjectile(projDreamOrb, tenshiGame.boss.x-24, tenshiGame.boss.y-18, 10, 0, true)
		p.reflected = true
		s.run(0, 6)
		if tenshiGame.boss.hp != 4 {
			t.Fatalf("expected reflected Dream-Orb to hit boss via bossHitBox (6->4 HP), got hp=%d", tenshiGame.boss.hp)
		}

		// Seraph Crescent hits boss cleanly for 2 DMG (4 -> 2 HP).
		s.run(0, 52)
		tenshiGame.boss.invuln = 0
		tenshiGame.seraph = seraphWave{active: true, x: tenshiGame.boss.x, y: tenshiGame.boss.y - 18, vx: 14, life: 20}
		tenshiGame.hitBossWithSeraph()
		if tenshiGame.boss.hp != 2 || !tenshiGame.seraph.bossHit {
			t.Fatalf("expected Seraph Crescent to deal 2 DMG to boss (4->2 HP), got hp=%d bossHit=%v",
				tenshiGame.boss.hp, tenshiGame.seraph.bossHit)
		}

		// spawnStarChime clears lingering dispenserTimer & dispenserTelegraph.
		tenshiGame.dispenserTimer = 45
		tenshiGame.dispenserTelegraph = 15
		tenshiGame.spawnStarChime(stage1Desc.chimeX, stage1Desc.chimeY)
		if tenshiGame.dispenserTimer != 0 || tenshiGame.dispenserTelegraph != 0 {
			t.Fatalf("expected spawnStarChime to clear dispenser timers, got timer=%d telegraph=%d",
				tenshiGame.dispenserTimer, tenshiGame.dispenserTelegraph)
		}
	})
}
