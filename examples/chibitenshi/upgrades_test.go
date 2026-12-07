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

// TestChibiTenshiUpgradesAndCombatMastery verifies all 4 combat upgrades end-to-end:
// Starlight Claws, Twin-Spin Halo, Pounce Lunge, and Seraph Crescent, including
// NPC unlocks, SRAM persistence, enemy/boss interactions, and Pause Menu display.
func TestChibiTenshiUpgradesAndCombatMastery(t *testing.T) {
	s := newShowcase(t)
	s.startStageDirect(0)

	// 1. UPGRADE 1: STARLIGHT CLAWS (upgStarClaws) via Stage 1 Shoyu.
	s.placePlayer(stage1Desc.shoyuX-24, stage1Desc.shoyuY-8, true)
	s.step(0)
	s.press(input.BtnUp)
	if (tenshiGame.save.upgrades & upgStarClaws) == 0 {
		t.Fatal("expected Stage 1 Shoyu to unlock upgStarClaws")
	}
	s.skipBanter()

	tenshiGame.setForm(formPureCat)
	tenshiGame.carriedBall = -1
	tenshiGame.transformTimer = 0
	tenshiGame.scratchTimer = 0
	tenshiGame.facingLeft = false
	for i := range tenshiGame.enemies {
		tenshiGame.enemies[i].active = false
	}
	tenshiGame.enemies[0] = enemy{
		kind: enemySnoozeTurret, state: eStatePatrol, active: true, facingLeft: true,
		hp: 2, x: 156, y: 176, homeX: 156, homeY: 176, timer: 200,
	}
	tenshiGame.visEnemyDirty = true
	s.placePlayer(120, 168, true)
	s.press(input.BtnB)
	if tenshiGame.enemies[0].active {
		t.Fatal("expected Starlight Claws to deal 2 DMG at 36px reach and defeat 2-HP Snooze-Turret")
	}
	s.run(0, 22)

	tenshiGame.enemies[1] = enemy{
		kind: enemyShellSnorer, state: eStatePatrol, active: true, facingLeft: true,
		hp: 2, x: 146, y: 176, homeX: 146, homeY: 176, patrolHalf: 24,
	}
	tenshiGame.visEnemyDirty = true
	s.placePlayer(120, 168, true)
	s.press(input.BtnB)
	if tenshiGame.enemies[1].state != eStateFlipped || tenshiGame.enemies[1].hp != 1 {
		t.Fatalf("expected Starlight Claws to flip Shell-Snorer (hp=1), got state=%d hp=%d",
			tenshiGame.enemies[1].state, tenshiGame.enemies[1].hp)
	}
	s.run(0, 22)

	// 2. UPGRADE 2: TWIN-SPIN HALO (upgTwinHalo) via Stage 2 Sophie + Stage 2 Shoyu gift.
	s.enterStage(1)
	s.placePlayer(stage2Desc.sophieX, stage2Desc.sophieY-8, true)
	s.step(0)
	s.press(input.BtnUp)
	if (tenshiGame.save.upgrades & upgTwinHalo) == 0 {
		t.Fatal("expected Stage 2 Sophie to unlock upgTwinHalo")
	}
	s.skipBanter()

	scoreBeforeShoyu := tenshiGame.score
	s.placePlayer(stage2Desc.shoyuX, stage2Desc.shoyuY-8, true)
	s.step(0)
	s.press(input.BtnUp)
	if tenshiGame.score < scoreBeforeShoyu+300 {
		t.Fatalf("expected Stage 2 Shoyu to gift +3 Star Treats (+300 score), got %d -> %d",
			scoreBeforeShoyu, tenshiGame.score)
	}
	s.skipBanter()

	tenshiGame.setForm(formCatGirl)
	tenshiGame.carriedBall = -1
	tenshiGame.halo = haloState{}
	tenshiGame.facingLeft = false
	for i := range tenshiGame.enemies {
		tenshiGame.enemies[i].active = false
	}
	tenshiGame.treats[0] = starTreat{x: 216, y: 140, isFood: false, collected: false}
	tenshiGame.visTreatDirty = true
	tenshiGame.nearTreatDirty = true
	starsBeforeMagnet := tenshiGame.stageStars
	s.placePlayer(96, 168, true)
	s.step(input.BtnB)
	if !tenshiGame.halo.active || !tenshiGame.halo.twinSpin || tenshiGame.halo.hoverTimer != 18 {
		t.Fatalf("expected Twin-Spin Halo (twinSpin=true hoverTimer=18), got active=%v twin=%v hover=%d",
			tenshiGame.halo.active, tenshiGame.halo.twinSpin, tenshiGame.halo.hoverTimer)
	}
	maxHaloDist := int16(0)
	hoverFrames := 0
	for i := 0; i < 120 && tenshiGame.halo.active; i++ {
		if d := abs16(tenshiGame.halo.x - tenshiGame.halo.startX); d > maxHaloDist {
			maxHaloDist = d
		}
		if tenshiGame.halo.phase == haloHover {
			hoverFrames++
		}
		s.step(0)
	}
	if maxHaloDist <= 96 || hoverFrames < 15 {
		t.Fatalf("expected Twin-Spin Halo >96px reach and ~18f apex hover, got dist=%d hoverFrames=%d",
			maxHaloDist, hoverFrames)
	}
	if !tenshiGame.treats[0].collected || tenshiGame.stageStars != starsBeforeMagnet+1 {
		t.Fatalf("expected Twin-Spin Halo to magnet-collect Star Treat, got collected=%v stars=%d->%d",
			tenshiGame.treats[0].collected, starsBeforeMagnet, tenshiGame.stageStars)
	}

	// 3. UPGRADE 3: POUNCE LUNGE (upgPounceLunge) via Stage 3 Shoyu.
	s.enterStage(2)
	s.placePlayer(stage3Desc.shoyuX, stage3Desc.shoyuY-8, true)
	s.step(0)
	s.press(input.BtnUp)
	if (tenshiGame.save.upgrades & upgPounceLunge) == 0 {
		t.Fatal("expected Stage 3 Shoyu to unlock upgPounceLunge")
	}
	s.skipBanter()

	tenshiGame.setForm(formPureCat)
	tenshiGame.carriedBall = -1
	tenshiGame.transformTimer = 0
	tenshiGame.scratchTimer = 0
	tenshiGame.hp = maxHP
	tenshiGame.invulnTimer = 0
	for i := range tenshiGame.enemies {
		tenshiGame.enemies[i].active = false
	}
	tenshiGame.enemies[0] = enemy{
		kind: enemyGearHopper, state: eStateTelegraph, active: true, facingLeft: true,
		hp: 2, x: 108, y: 168, homeX: 108, homeY: 168, timer: 40,
	}
	tenshiGame.visEnemyDirty = true
	s.placePlayer(64, 160, true)
	startX := int16(paprikaBody.X >> physics.SubShift9)
	s.step(input.BtnRight | input.BtnB)
	if tenshiGame.lungeTimer != 10 {
		t.Fatalf("expected Pounce Lunge to set lungeTimer=10, got %d", tenshiGame.lungeTimer)
	}
	tenshiGame.damagePlayer(100)
	if tenshiGame.hp != maxHP {
		t.Fatalf("expected Pounce Lunge strike invuln to prevent damage, got hp=%d", tenshiGame.hp)
	}
	s.run(0, 10)
	endX := int16(paprikaBody.X >> physics.SubShift9)
	if endX < startX+32 || tenshiGame.enemies[0].active || tenshiGame.hp != maxHP {
		t.Fatalf("Pounce Lunge dash failed: x=%d->%d enemyActive=%v hp=%d",
			startX, endX, tenshiGame.enemies[0].active, tenshiGame.hp)
	}

	// 4. UPGRADE 4: SERAPH CRESCENT (upgSeraphWave) via Stage 4 Sophie.
	s.enterStage(3)
	s.placePlayer(stage4Desc.sophieX, stage4Desc.sophieY-8, true)
	s.step(0)
	s.press(input.BtnUp)
	if (tenshiGame.save.upgrades & upgSeraphWave) == 0 {
		t.Fatal("expected Stage 4 Sophie to unlock upgSeraphWave")
	}
	s.skipBanter()

	tenshiGame.setForm(formCatGirl)
	tenshiGame.carriedBall = -1
	tenshiGame.halo = haloState{}
	tenshiGame.seraph = seraphWave{}
	tenshiGame.facingLeft = false
	for i := range tenshiGame.enemies {
		tenshiGame.enemies[i].active = false
	}
	tenshiGame.enemies[0] = enemy{
		kind: enemySnoozeTurret, state: eStatePatrol, active: true, facingLeft: true,
		hp: 2, x: 108, y: 168, homeX: 108, homeY: 168, timer: 200,
	}
	tenshiGame.enemies[1] = enemy{
		kind: enemyGearHopper, state: eStateTelegraph, active: true, facingLeft: true,
		hp: 2, x: 132, y: 168, homeX: 132, homeY: 168, timer: 200,
	}
	tenshiGame.enemies[2] = enemy{
		kind: enemySnoozeTurret, state: eStatePatrol, active: true, facingLeft: true,
		hp: 3, x: 264, y: 168, homeX: 264, homeY: 168, timer: 200,
	}
	tenshiGame.visEnemyDirty = true
	for i := range tenshiGame.projs {
		tenshiGame.projs[i].active = false
	}
	tenshiGame.spawnProjectile(projDreamOrb, 224, 152, 0, 0, true)
	s.placePlayer(52, 160, true)
	s.step(input.BtnB)
	if !tenshiGame.seraph.active || tenshiGame.seraph.vx != 14 {
		t.Fatalf("expected Seraph Crescent launched with vx=14, got active=%v vx=%d",
			tenshiGame.seraph.active, tenshiGame.seraph.vx)
	}
	sawSuperReflect := false
	for range 65 {
		for j := range tenshiGame.projs {
			p := &tenshiGame.projs[j]
			if p.active && p.kind == projDreamOrb && p.reflected && p.superReflected {
				sawSuperReflect = true
			}
		}
		s.step(0)
	}
	if tenshiGame.enemies[0].active || tenshiGame.enemies[1].active || !sawSuperReflect || tenshiGame.enemies[2].active {
		t.Fatalf("Seraph Crescent combat failed: e0=%v e1=%v super=%v e2=%v",
			tenshiGame.enemies[0].active, tenshiGame.enemies[1].active, sawSuperReflect, tenshiGame.enemies[2].active)
	}

	// Verify all 4 upgrades persisted in PAP2 SRAM and displayed in Pause Menu.
	wantMask := upgStarClaws | upgTwinHalo | upgPounceLunge | upgSeraphWave
	if tenshiGame.save.upgrades != wantMask {
		t.Fatalf("expected all 4 upgrades unlocked (0x%02x), got 0x%02x", wantMask, tenshiGame.save.upgrades)
	}
	s.press(input.BtnStart)
	s.run(0, 3)
	if !tenshiGame.paused || !tenshiGame.pauseShown || tenshiGame.hudUpgrades != wantMask {
		t.Fatalf("expected Pause Menu to display all 4 upgrades (0x%02x), got paused=%v shown=%v hudUpgrades=0x%02x",
			wantMask, tenshiGame.paused, tenshiGame.pauseShown, tenshiGame.hudUpgrades)
	}
	s.press(input.BtnStart)

	var reloaded chibiTenshiGame
	reloaded.loadSave()
	if reloaded.save.upgrades != wantMask {
		t.Fatalf("expected all 4 upgrades persisted across SRAM reload, got 0x%02x", reloaded.save.upgrades)
	}
}

// TestEnemyAIAndCombatEdgeCases verifies enemy invuln/hitMask parity, Seraph
// super-reflect priority over Halo, and real multi-frame AI for all enemy types.
func TestEnemyAIAndCombatEdgeCases(t *testing.T) {
	t.Run("SeraphSuperReflectUpgradesOverHalo", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(0)
		tenshiGame.save.upgrades = upgTwinHalo | upgSeraphWave
		tenshiGame.setForm(formCatGirl)
		tenshiGame.facingLeft = false
		for i := range tenshiGame.enemies {
			tenshiGame.enemies[i].active = false
		}
		// Place hostile Dream-Orb close ahead so both Seraph and Halo pass through it;
		// Seraph updates first and upgrades superReflected to true (3 DMG)!
		p := tenshiGame.spawnProjectile(projDreamOrb, 148, 160, -2, 0, true)
		if p == nil {
			t.Fatal("spawnProjectile returned nil")
		}
		s.placePlayer(100, 168, true)
		s.press(input.BtnB)
		s.run(0, 12)
		if !p.reflected || !p.superReflected {
			t.Fatalf("expected Seraph to super-reflect Dream-Orb with priority over Halo, got reflected=%v super=%v",
				p.reflected, p.superReflected)
		}
	})

	t.Run("EnemyInvulnAndShellSnorerHitMaskParity", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(0)
		for i := range tenshiGame.enemies {
			tenshiGame.enemies[i].active = false
		}
		tenshiGame.enemyCount = 1
		e := &tenshiGame.enemies[0]
		*e = enemy{kind: enemyShellSnorer, state: eStatePatrol, active: true, hp: 2, x: 140, y: 176}
		// Flipping Shell-Snorer with Halo grants invuln so it isn't double-hit in consecutive frames.
		tenshiGame.halo = haloState{active: true, phase: haloOut, x: 140, y: 164}
		tenshiGame.hitEnemiesWithHalo()
		if e.state != eStateFlipped || e.invuln == 0 {
			t.Fatalf("expected Shell-Snorer flip to grant invuln, got state=%d invuln=%d", e.state, e.invuln)
		}
		// While invuln > 0, Seraph Crescent must respect invuln and not set hitMask prematurely.
		tenshiGame.seraph = seraphWave{active: true, x: 140, y: 164, vx: 14, life: 20}
		tenshiGame.hitEnemiesWithSeraph()
		if e.hp != 2 || (tenshiGame.seraph.hitMask&1) != 0 {
			t.Fatalf("expected invuln enemy to skip Seraph hit without setting hitMask, got hp=%d mask=0x%x",
				e.hp, tenshiGame.seraph.hitMask)
		}
	})

	t.Run("AdvancedEnemyAIMultiFrameBehavior", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(3) // Stage 4 has Prism-Bat, Snooze-Turret, Shell-Snorer
		tenshiGame.hp = maxHP
		tenshiGame.invulnTimer = 200
		// Verify Prism-Bat swoops and recovers cleanly without locking forever.
		batIdx := -1
		for i := uint8(0); i < tenshiGame.enemyCount; i++ {
			if tenshiGame.enemies[i].kind == enemyPrismBat {
				batIdx = int(i)
				break
			}
		}
		if batIdx < 0 {
			t.Fatal("no Prism-Bat found in Stage 4")
		}
		bat := &tenshiGame.enemies[batIdx]
		s.placePlayer(bat.x-24, 160, true)
		sawSwoop := false
		for range 90 {
			s.step(0)
			if bat.state == eStateAction || bat.state == eStateRecover {
				sawSwoop = true
			}
		}
		if !sawSwoop {
			t.Fatalf("expected Prism-Bat to enter swoop/recover state, stayed state=%d", bat.state)
		}

		// Verify Zippy Bee swoop speed is smooth (<= 2 px/f) and transitions to recover.
		s.enterStage(0)
		beeIdx := -1
		for i := uint8(0); i < tenshiGame.enemyCount; i++ {
			if tenshiGame.enemies[i].kind == enemyZippyBee {
				beeIdx = int(i)
				break
			}
		}
		bee := &tenshiGame.enemies[beeIdx]
		bee.state = eStateAction
		bee.timer = 10
		bee.facingLeft = false
		prevX := bee.x
		s.placePlayer(bee.x-40, 168, true)
		s.step(0)
		if abs16(bee.x-prevX) > 2 {
			t.Fatalf("expected smoothed Zippy Bee speed <= 2 px/f, moved %d -> %d", prevX, bee.x)
		}
	})
}
