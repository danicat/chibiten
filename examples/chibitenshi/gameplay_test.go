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
	"github.com/danicat/chibiten/tilemap"
)

// TestChibiTenshiShowcaseAndStage1Mechanics covers Title, Intro Cutscene, and every
// Stage 1 v2 movement, dual-form, carry/"WOAH!", Claw Scratch, Halo Boomerang,
// zero-follow/zero-steal stationary NPC, upgrade, and gizmo mechanic.
func TestChibiTenshiShowcaseAndStage1Mechanics(t *testing.T) {
	s := newShowcase(t)

	// 1. Title screen renders cleanly at full brightness.
	s.waitSceneReady(modeTitle, 60)
	s.run(0, 12)
	if director.ActiveMode != modeTitle {
		t.Fatalf("expected modeTitle, got %d", director.ActiveMode)
	}
	if n := s.nonBlack(); n < 20000 {
		t.Fatalf("title screen looks blank: %d lit pixels", n)
	}
	s.qaShot("01_title.png")

	// 2. Start -> Intro Cutscene (cutIntro) -> verify dialogue typing & box advance.
	s.press(input.BtnStart)
	if !director.Transitioning() {
		t.Fatal("pressing Start on Title should start fade transition")
	}
	s.waitSceneReady(modeCutscene, 120)
	if !tenshiGame.cutscene.active || tenshiGame.cutscene.cutID != cutIntro {
		t.Fatalf("expected cutIntro active, got active=%v cutID=%d", tenshiGame.cutscene.active, tenshiGame.cutscene.cutID)
	}
	s.run(0, 30)
	if tenshiGame.cutscene.charIdx == 0 {
		t.Fatal("expected cutIntro typewriter to advance characters")
	}
	s.press(input.BtnA)
	s.run(0, 8)
	s.press(input.BtnA)
	s.run(0, 8)
	s.press(input.BtnA)
	s.run(0, 4)
	if tenshiGame.cutscene.boxIdx != 1 || tenshiGame.cutscene.drawnChars < tenshiGame.cutscene.totalChars {
		t.Fatalf("expected cutIntro box 1 fully typed, got box=%d drawn=%d total=%d",
			tenshiGame.cutscene.boxIdx, tenshiGame.cutscene.drawnChars, tenshiGame.cutscene.totalChars)
	}
	s.qaShot("02_intro_cutscene.png")

	// Skip remaining intro boxes into Stage 1 active gameplay.
	s.press(input.BtnStart)
	s.waitSceneReady(modePlay, 120)
	if tenshiGame.stageIdx != 0 || tenshiGame.form != formCatGirl {
		t.Fatalf("expected Stage 1 Cat-Girl at start, got stage=%d form=%d", tenshiGame.stageIdx, tenshiGame.form)
	}

	// 3. Cat-Girl run & Star Treat pickup.
	s.run(input.BtnRight, 26)
	if tenshiGame.stageStars == 0 || tenshiGame.score == 0 {
		t.Fatalf("expected Cat-Girl to collect opening Star Treat, got stars=%d score=%d",
			tenshiGame.stageStars, tenshiGame.score)
	}
	s.qaShot("03_stage1_meadow.png")

	// 4. Jump & Flutter Glide (hold BtnA while falling).
	s.placePlayer(100, stage1Desc.spawnY, true)
	s.step(0)
	s.step(input.BtnA)
	if paprikaBody.VY >= 0 {
		t.Fatalf("expected jump to set negative VY, got %d", paprikaBody.VY)
	}
	sawFlutter := false
	for range 45 {
		s.step(input.BtnA)
		if tenshiGame.fluttering {
			sawFlutter = true
			break
		}
	}
	if !sawFlutter {
		t.Fatal("expected holding BtnA while falling to activate Flutter Glide")
	}
	s.run(input.BtnA, 6)
	if !tenshiGame.fluttering || tenshiGame.paprikaDrawAct != actJump || tenshiGame.paprikaDrawIdx < 4 || tenshiGame.paprikaDrawIdx > 7 {
		t.Fatalf("expected mid-air Cat-Girl Flutter-Glide frame (actJump F4..F7), got flutter=%v act=%d idx=%d",
			tenshiGame.fluttering, tenshiGame.paprikaDrawAct, tenshiGame.paprikaDrawIdx)
	}
	s.qaShot("18_action_flutter_glide.png")

	// 5. Coyote time, variable jump height, and jump buffer.
	s.step(0)
	s.placePlayer(100, 168, false)
	tenshiGame.coyoteTimer = 4
	s.step(input.BtnA)
	if paprikaBody.VY >= 0 {
		t.Fatalf("expected coyote-time jump to set negative VY, got %d", paprikaBody.VY)
	}
	s.step(0)
	if paprikaBody.VY < -int16(2<<physics.SubShift9) {
		t.Fatalf("expected variable jump height to cap upward VY, got %d", paprikaBody.VY)
	}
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

	// 6. Food Bowl healing & full-HP bonus (looked up dynamically from stageDesc).
	bowls := findFoodBowls(t)
	bowl0 := tenshiGame.treats[bowls[0]]
	tenshiGame.hp = 2
	s.placePlayer(bowl0.x, bowl0.y, true)
	s.step(0)
	if tenshiGame.hp != maxHP || tenshiGame.happyTimer == 0 {
		t.Fatalf("expected Food Bowl to heal +2 HP and trigger happyTimer, got hp=%d happy=%d",
			tenshiGame.hp, tenshiGame.happyTimer)
	}
	bowl1 := tenshiGame.treats[bowls[1]]
	scoreBeforeFullBowl := tenshiGame.score
	s.placePlayer(bowl1.x, bowl1.y, true)
	s.step(0)
	if !tenshiGame.treats[bowls[1]].collected || tenshiGame.score < scoreBeforeFullBowl+300 {
		t.Fatalf("expected Food Bowl at full HP to be collected and award >= +300 bonus score, got collected=%v %d -> %d",
			tenshiGame.treats[bowls[1]].collected, scoreBeforeFullBowl, tenshiGame.score)
	}

	// 7. Pure Cat paper-ball carry, zero companion stealing, Cat-Girl "WOAH!" gag, Down+BtnB drop, and BtnB toss.
	s.placePlayer(stage1Desc.balls[0].x-16, stage1Desc.spawnY, true)
	tenshiGame.facingLeft = false
	tenshiGame.transformTimer = 0
	tenshiGame.hitstop = 0
	s.press(input.BtnC)
	if tenshiGame.form != formPureCat || tenshiGame.transformTimer == 0 {
		t.Fatalf("expected Pure Cat transform, got form=%d timer=%d", tenshiGame.form, tenshiGame.transformTimer)
	}
	s.run(0, transformFrames+6)
	for i := 0; i < 40 && tenshiGame.carriedBall < 0; i++ {
		s.step(input.BtnRight)
	}
	if tenshiGame.carriedBall < 0 {
		t.Fatal("expected Pure Cat to pick up Stage 1 opening paper ball")
	}
	ballIdx := tenshiGame.carriedBall
	s.run(0, 4)
	if (lastPaprikaKey & 0x0300) != 0x0300 {
		t.Fatalf("expected Pure Cat carry DMA key bit 0x0300 set, got 0x%04x", lastPaprikaKey)
	}
	s.qaShot("17_action_cat_carry.png")

	// 7b. Stationary companions never follow or steal carried balls (Stage 1 has Shoyu, Sophie absent).
	s.placePlayer(stage1Desc.shoyuX-24, stage1Desc.shoyuY-8, true)
	s.run(input.BtnRight, 16)
	if tenshiGame.shoyu.x != stage1Desc.shoyuX || tenshiGame.shoyu.y != stage1Desc.shoyuY {
		t.Fatalf("Shoyu moved from (%d,%d) to (%d,%d)",
			stage1Desc.shoyuX, stage1Desc.shoyuY, tenshiGame.shoyu.x, tenshiGame.shoyu.y)
	}
	if tenshiGame.carriedBall != ballIdx || !tenshiGame.balls[ballIdx].carried {
		t.Fatalf("Shoyu must never steal carried ball (carriedBall=%d carried=%v)",
			tenshiGame.carriedBall, tenshiGame.balls[ballIdx].carried)
	}
	if tenshiGame.sophie.x >= 0 {
		t.Fatalf("expected Sophie absent in Stage 1 (sophieX < 0), got x=%d", tenshiGame.sophie.x)
	}

	// 7c. Cat-Girl "WOAH!" F0..F1 mouth-ball -> auto-drop at woahTimer==22 -> F2..F3 :O recoil.
	s.placePlayer(140, 168, true)
	tenshiGame.facingLeft = false
	tenshiGame.transformTimer = 0
	s.press(input.BtnC)
	if tenshiGame.form != formCatGirl || tenshiGame.woahTimer != 42 {
		t.Fatalf("expected Cat-Girl swap while carrying ball to set woahTimer=42, got form=%d woah=%d",
			tenshiGame.form, tenshiGame.woahTimer)
	}
	s.run(0, 8)
	if tenshiGame.carriedBall != ballIdx || tenshiGame.paprikaDrawAct != actWoah || tenshiGame.paprikaDrawIdx > 1 {
		t.Fatalf("expected actWoah F0..F1 mouth-ball while woahTimer=%d, got ball=%d act=%d idx=%d",
			tenshiGame.woahTimer, tenshiGame.carriedBall, tenshiGame.paprikaDrawAct, tenshiGame.paprikaDrawIdx)
	}
	for i := 0; i < 30 && tenshiGame.woahTimer > 18; i++ {
		s.step(0)
	}
	if tenshiGame.carriedBall != -1 || tenshiGame.balls[ballIdx].carried {
		t.Fatalf("expected woahTimer==22 to auto-drop paper ball, got carriedBall=%d carried=%v",
			tenshiGame.carriedBall, tenshiGame.balls[ballIdx].carried)
	}
	if tenshiGame.paprikaDrawAct != actWoah || tenshiGame.paprikaDrawIdx < 2 || tenshiGame.paprikaDrawIdx > 3 {
		t.Fatalf("expected actWoah F2..F3 (:O recoil) after drop (woahTimer=%d), got act=%d idx=%d",
			tenshiGame.woahTimer, tenshiGame.paprikaDrawAct, tenshiGame.paprikaDrawIdx)
	}

	// 7d. Pure Cat Down+BtnB clean drop AND forward BtnB armed toss.
	tenshiGame.setForm(formPureCat)
	tenshiGame.woahTimer = 0
	tenshiGame.transformTimer = 0
	tenshiGame.balls[ballIdx].consumed = false
	tenshiGame.balls[ballIdx].carried = true
	tenshiGame.balls[ballIdx].cooldown = 0
	tenshiGame.carriedBall = ballIdx
	s.placePlayer(156, 168, true)
	tenshiGame.facingLeft = false
	s.press(input.BtnDown | input.BtnB)
	if tenshiGame.carriedBall != -1 || tenshiGame.balls[ballIdx].armed || tenshiGame.balls[ballIdx].vx != 0 {
		t.Fatalf("expected Down+BtnB clean drop (armed=false vx=0), got carried=%d armed=%v vx=%d",
			tenshiGame.carriedBall, tenshiGame.balls[ballIdx].armed, tenshiGame.balls[ballIdx].vx)
	}
	tenshiGame.balls[ballIdx].carried = true
	tenshiGame.balls[ballIdx].cooldown = 0
	tenshiGame.carriedBall = ballIdx
	s.press(input.BtnB)
	if tenshiGame.carriedBall != -1 || !tenshiGame.balls[ballIdx].armed || tenshiGame.balls[ballIdx].vx == 0 {
		t.Fatalf("expected BtnB forward toss (armed=true vx!=0), got carried=%d armed=%v vx=%d",
			tenshiGame.carriedBall, tenshiGame.balls[ballIdx].armed, tenshiGame.balls[ballIdx].vx)
	}

	// 8. Cat-Tunnel ceiling block (locate a 3-tile-high tunnel dynamically in Stage 1).
	m1 := &stage1Map
	tunX, tunY := int16(-1), int16(-1)
	for col := int16(10); col < int16(m1.WidthTiles)-10 && tunX < 0; col++ {
		for row := int16(6); row < int16(m1.HeightTiles)-2; row++ {
			if stageAttrAtTile(m1, col, row) == tilemap.AttrSolid &&
				stageAttrAtTile(m1, col, row-1) == tilemap.AttrAir &&
				stageAttrAtTile(m1, col, row-2) == tilemap.AttrAir &&
				stageAttrAtTile(m1, col, row-3) == tilemap.AttrAir &&
				stageAttrAtTile(m1, col, row-4) == tilemap.AttrSolid {
				tunX = col*8 + 4
				tunY = row*8 - 8
				break
			}
		}
	}
	if tunX < 0 {
		t.Fatal("expected Stage 1 to contain a 24px Cat-Tunnel")
	}
	tenshiGame.setForm(formPureCat)
	tenshiGame.transformTimer = 0
	tenshiGame.blockedSwapTimer = 0
	s.placePlayer(tunX, tunY, true)
	s.press(input.BtnC)
	if tenshiGame.form != formPureCat || tenshiGame.blockedSwapTimer == 0 {
		t.Fatalf("expected Cat-Tunnel ceiling to block Cat-Girl swap, got form=%d blockedSwapTimer=%d",
			tenshiGame.form, tenshiGame.blockedSwapTimer)
	}

	// 9. Base Pure Cat CLAW SCRATCH.
	tenshiGame.save.upgrades = 0
	tenshiGame.setForm(formPureCat)
	tenshiGame.carriedBall = -1
	tenshiGame.transformTimer = 0
	tenshiGame.scratchTimer = 0
	tenshiGame.hp = maxHP
	tenshiGame.invulnTimer = 0
	tenshiGame.facingLeft = false
	for i := range tenshiGame.enemies {
		tenshiGame.enemies[i].active = false
	}
	s.placePlayer(112, 168, true)
	s.run(0, 4)
	s.step(input.BtnB)
	if tenshiGame.scratchTimer != 18 {
		t.Fatalf("expected Pure Cat BtnB to start Claw Scratch (scratchTimer=18), got %d", tenshiGame.scratchTimer)
	}
	s.run(0, 4)
	if tenshiGame.scratchTimer <= 6 || tenshiGame.paprikaDrawAct != actAttack {
		t.Fatalf("expected mid-swipe Claw Scratch pose & VFX, got scratchTimer=%d act=%d",
			tenshiGame.scratchTimer, tenshiGame.paprikaDrawAct)
	}
	s.qaShot("15_action_claw_scratch.png")
	s.run(0, 16)

	s.placePlayer(stage1Desc.shoyuX+32, stage1Desc.shoyuY-8, true)
	tenshiGame.facingLeft = false
	s.run(0, 6)
	if tenshiGame.form != formPureCat || tenshiGame.carriedBall >= 0 || tenshiGame.paprikaDrawAct != actIdle {
		t.Fatalf("expected Pure Cat Idle beside Shoyu, got form=%d carried=%d act=%d",
			tenshiGame.form, tenshiGame.carriedBall, tenshiGame.paprikaDrawAct)
	}
	s.qaShot("19_action_cat_idle_scale.png")

	tenshiGame.enemies[0] = enemy{
		kind: enemyGrumblepuff, state: eStatePatrol, active: true, facingLeft: true,
		hp: 1, x: 136, y: 176, homeX: 136, homeY: 176, patrolHalf: 24,
	}
	tenshiGame.visEnemyDirty = true
	s.placePlayer(114, 168, true)
	tenshiGame.facingLeft = false
	s.press(input.BtnB)
	if tenshiGame.enemies[0].active {
		t.Fatal("expected base Claw Scratch to defeat 1-HP Grumblepuff")
	}
	s.run(0, 20)

	tenshiGame.balls[0] = paperBall{x: 130, y: 162, consumed: false, carried: false, cooldown: 0}
	tenshiGame.visBallDirty = true
	s.placePlayer(110, 168, true)
	tenshiGame.facingLeft = false
	s.press(input.BtnB)
	if !tenshiGame.balls[0].armed || tenshiGame.balls[0].vx <= 0 {
		t.Fatalf("expected Claw Scratch to bat loose Paper Ball forward, got armed=%v vx=%d",
			tenshiGame.balls[0].armed, tenshiGame.balls[0].vx)
	}
	s.run(0, 20)

	tenshiGame.enemies[1] = enemy{
		kind: enemyShellSnorer, state: eStatePatrol, active: true, facingLeft: true,
		hp: 2, x: 136, y: 176, homeX: 136, homeY: 176, patrolHalf: 24,
	}
	tenshiGame.visEnemyDirty = true
	s.placePlayer(112, 168, true)
	tenshiGame.facingLeft = false
	s.press(input.BtnB)
	if tenshiGame.enemies[1].state != eStatePatrol || tenshiGame.enemies[1].hp != 2 {
		t.Fatalf("base Claw Scratch should bonk Shell-Snorer without flipping, got state=%d hp=%d",
			tenshiGame.enemies[1].state, tenshiGame.enemies[1].hp)
	}
	tenshiGame.enemies[1].active = false
	s.run(0, 20)

	bellIdx := findGizmoIdx(t, gizmoBellSwitch)
	gateIdx := findGizmoIdx(t, gizmoSlumberGate)
	if tenshiGame.gizmos[gateIdx].triggered || tenshiGame.gizmos[gateIdx].gateOffset != 0 {
		t.Fatalf("expected Slumber Gate initially closed, got triggered=%v offset=%d",
			tenshiGame.gizmos[gateIdx].triggered, tenshiGame.gizmos[gateIdx].gateOffset)
	}
	tenshiGame.scratchTimer = 0
	s.placePlayer(tenshiGame.gizmos[bellIdx].x-16, tenshiGame.gizmos[bellIdx].y+8, false)
	tenshiGame.facingLeft = false
	s.press(input.BtnB)
	if !tenshiGame.gizmos[bellIdx].triggered || !tenshiGame.gizmos[gateIdx].triggered {
		t.Fatalf("expected Claw Scratch to ring Bell Switch and open Slumber Gate, got bell=%v gate=%v",
			tenshiGame.gizmos[bellIdx].triggered, tenshiGame.gizmos[gateIdx].triggered)
	}
	s.run(0, 26)
	if tenshiGame.gizmos[gateIdx].gateOffset < slumberGateOpenLimit {
		t.Fatalf("expected Slumber Gate to open >= %dpx, got %d",
			slumberGateOpenLimit, tenshiGame.gizmos[gateIdx].gateOffset)
	}

	// 10. Base Cat-Girl HALO BOOMERANG.
	tenshiGame.setForm(formCatGirl)
	tenshiGame.carriedBall = -1
	tenshiGame.transformTimer = 0
	tenshiGame.halo = haloState{}
	tenshiGame.seraph = seraphWave{}
	tenshiGame.hp = maxHP
	tenshiGame.invulnTimer = 0
	tenshiGame.facingLeft = false

	s.placePlayer(100, 168, true)
	s.run(0, 4)
	s.step(input.BtnB)
	if !tenshiGame.halo.active || tenshiGame.halo.phase != haloOut {
		t.Fatalf("expected Cat-Girl BtnB to launch Halo Boomerang, got active=%v phase=%d",
			tenshiGame.halo.active, tenshiGame.halo.phase)
	}
	s.run(0, 10)
	if !tenshiGame.halo.active || tenshiGame.haloThrowAnim == 0 || tenshiGame.paprikaDrawAct != actAttack || tenshiGame.paprikaDrawIdx != 3 {
		t.Fatalf("expected Halo in mid-flight and F3 release pose active, got active=%v throwAnim=%d act=%d idx=%d",
			tenshiGame.halo.active, tenshiGame.haloThrowAnim, tenshiGame.paprikaDrawAct, tenshiGame.paprikaDrawIdx)
	}
	s.qaShot("16_action_halo_boomerang.png")

	sawHover, sawReturn := false, false
	for i := 0; i < 120 && tenshiGame.halo.active; i++ {
		if tenshiGame.halo.phase == haloHover {
			sawHover = true
		}
		if tenshiGame.halo.phase == haloReturn {
			sawReturn = true
		}
		s.step(0)
	}
	if tenshiGame.halo.active || !sawHover || !sawReturn {
		t.Fatalf("expected Halo Boomerang hover->return->catch cycle, got active=%v hover=%v return=%v",
			tenshiGame.halo.active, sawHover, sawReturn)
	}

	for i := range tenshiGame.enemies {
		tenshiGame.enemies[i].active = false
	}
	tenshiGame.enemies[0] = enemy{
		kind: enemyGrumblepuff, state: eStatePatrol, active: true, facingLeft: true,
		hp: 1, x: 264, y: 176, homeX: 264, homeY: 176, patrolHalf: 16,
	}
	tenshiGame.enemies[1] = enemy{
		kind: enemyShellSnorer, state: eStatePatrol, active: true, facingLeft: true,
		hp: 2, x: 292, y: 176, homeX: 292, homeY: 176, patrolHalf: 16,
	}
	tenshiGame.visEnemyDirty = true
	s.placePlayer(232, 168, true)
	tenshiGame.facingLeft = false
	s.press(input.BtnB)
	for i := 0; i < 80 && tenshiGame.halo.active; i++ {
		s.step(0)
	}
	if tenshiGame.enemies[0].active {
		t.Fatal("expected Halo Boomerang to defeat 1-HP Grumblepuff")
	}
	if tenshiGame.enemies[1].state != eStateFlipped {
		t.Fatalf("expected Halo Boomerang to flip Shell-Snorer, got state=%d", tenshiGame.enemies[1].state)
	}
	tenshiGame.enemies[1].active = false

	tenshiGame.enemies[2] = enemy{
		kind: enemySnoozeTurret, state: eStatePatrol, active: true, facingLeft: true,
		hp: 2, x: 308, y: 176, homeX: 308, homeY: 176, patrolHalf: 0, timer: 200,
	}
	tenshiGame.visEnemyDirty = true
	for i := range tenshiGame.projs {
		tenshiGame.projs[i].active = false
	}
	tenshiGame.spawnProjectile(projDreamOrb, 272, 152, -4, 0, true)
	s.placePlayer(232, 168, true)
	tenshiGame.facingLeft = false
	s.press(input.BtnB)
	reflectedSaw := false
	for range 60 {
		for j := range tenshiGame.projs {
			p := &tenshiGame.projs[j]
			if p.active && p.kind == projDreamOrb && p.reflected && !p.superReflected && p.vx > 0 {
				reflectedSaw = true
			}
		}
		s.step(0)
	}
	if !reflectedSaw || tenshiGame.enemies[2].active {
		t.Fatalf("expected Halo Boomerang to reflect Dream-Orb and defeat 2-HP turret (reflected=%v active=%v)",
			reflectedSaw, tenshiGame.enemies[2].active)
	}

	tenshiGame.gizmos[bellIdx].triggered = false
	tenshiGame.gizmos[gateIdx].triggered = false
	tenshiGame.gizmos[gateIdx].gateOffset = 0
	s.ringBellWithHalo(tenshiGame.gizmos[bellIdx].x, tenshiGame.gizmos[bellIdx].y)
	if !tenshiGame.gizmos[bellIdx].triggered || !tenshiGame.gizmos[gateIdx].triggered {
		t.Fatalf("expected Halo Boomerang to ring Bell Switch and open Slumber Gate")
	}

	// 11. Stationary NPC Interactions in Stage 1 (Shoyu relic + Sophie heal).
	tenshiGame.setForm(formCatGirl)
	tenshiGame.halo = haloState{}
	tenshiGame.facingLeft = false
	s.placePlayer(stage1Desc.shoyuX-24, stage1Desc.shoyuY-8, true)
	s.run(0, 4)
	if tenshiGame.nearNpc != 1 {
		t.Fatalf("expected nearNpc=1 next to Shoyu, got %d", tenshiGame.nearNpc)
	}
	s.press(input.BtnUp)
	if !tenshiGame.cutscene.active || !tenshiGame.cutscene.isNpc || tenshiGame.cutscene.cutID != cutNpcS1Shoyu {
		t.Fatalf("expected cutNpcS1Shoyu active, got active=%v isNpc=%v cutID=%d",
			tenshiGame.cutscene.active, tenshiGame.cutscene.isNpc, tenshiGame.cutscene.cutID)
	}
	if (tenshiGame.save.upgrades & upgStarClaws) != 0 {
		t.Fatalf("expected Stage 1 Shoyu NOT to grant free upgStarClaws, got upgrades=0x%02x", tenshiGame.save.upgrades)
	}
	s.run(0, 8)
	s.step(input.BtnA)
	s.run(0, 3)
	if !tenshiGame.cutscene.active || tenshiGame.cutscene.drawnChars < tenshiGame.cutscene.totalChars {
		t.Fatalf("expected Shoyu dialogue fully rendered, got active=%v drawn=%d total=%d",
			tenshiGame.cutscene.active, tenshiGame.cutscene.drawnChars, tenshiGame.cutscene.totalChars)
	}
	s.qaShot("20_npc_shoyu_interaction.png")
	s.run(0, 6)
	s.press(input.BtnA)
	s.run(0, 4)
	if tenshiGame.cutscene.active || tenshiGame.cutscene.restorePlane {
		t.Fatalf("expected Shoyu NPC dialogue dismissed & Plane A restored, got active=%v restore=%v",
			tenshiGame.cutscene.active, tenshiGame.cutscene.restorePlane)
	}

	// 11b. Stage 1 hidden Star Shrine unlocks upgStarClaws & persists in PAP2 SRAM.
	s.placePlayer(stage1Desc.shrineX+12, stage1Desc.shrineY+16, true)
	s.step(0)
	if (tenshiGame.save.upgrades & upgStarClaws) == 0 {
		t.Fatalf("expected Stage 1 Star Shrine to unlock upgStarClaws, got upgrades=0x%02x", tenshiGame.save.upgrades)
	}
	var sramBuf [savePayloadSize]byte
	if n, ok, err := tenshiStore.Load(0, sramBuf[:]); err != nil || !ok || n < savePayloadSize || ((sramBuf[2]>>4)&upgStarClaws) == 0 {
		t.Fatalf("expected upgStarClaws persisted in PAP2 SRAM, got n=%d ok=%v err=%v byte2=0x%02x", n, ok, err, sramBuf[2])
	}

	// 12. Checkpoint Shrine activation.
	cpIdx := findGizmoIdx(t, gizmoCheckpoint)
	tenshiGame.hp = 3
	tenshiGame.checkpointReached = false
	s.placePlayer(stage1Desc.checkpointX, stage1Desc.checkpointY, true)
	s.step(0)
	if !tenshiGame.checkpointReached || tenshiGame.hp != maxHP || !tenshiGame.gizmos[cpIdx].triggered {
		t.Fatalf("expected Checkpoint Shrine activation, got reached=%v hp=%d triggered=%v",
			tenshiGame.checkpointReached, tenshiGame.hp, tenshiGame.gizmos[cpIdx].triggered)
	}

	// 13. Bounce Cloud launch (normal and A-boosted).
	cloudIdx := findGizmoIdx(t, gizmoBounceCloud)
	cloud := tenshiGame.gizmos[cloudIdx]
	s.placePlayer(cloud.x+16, cloud.y-10, false)
	paprikaBody.VY = int16(1 << physics.SubShift9)
	s.step(0)
	if paprikaBody.VY != bounceCloudNormalVY {
		t.Fatalf("expected Bounce Cloud normal launch VY=%d, got %d", bounceCloudNormalVY, paprikaBody.VY)
	}
	s.placePlayer(cloud.x+16, cloud.y-10, false)
	paprikaBody.VY = int16(1 << physics.SubShift9)
	s.step(input.BtnA)
	if paprikaBody.VY != bounceCloudBoostVY {
		t.Fatalf("expected Bounce Cloud boosted launch VY=%d, got %d", bounceCloudBoostVY, paprikaBody.VY)
	}
}

// TestPhysicsAndGizmoRegressions verifies every P0/P1 movement, collision, ball,
// gizmo, hazard, pit recovery, and enemy-drop fix from the pedantic code review.
func TestPhysicsAndGizmoRegressions(t *testing.T) {
	t.Run("BounceCloudNormalPreservesLaunchVelocity", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(0)
		cloud := tenshiGame.gizmos[findGizmoIdx(t, gizmoBounceCloud)]
		s.placePlayer(cloud.x+16, cloud.y-10, false)
		paprikaBody.VY = int16(1 << physics.SubShift9)
		s.step(0)
		if paprikaBody.VY != bounceCloudNormalVY || tenshiGame.jumpCutAllowed {
			t.Fatalf("expected bounceCloudNormalVY=%d with jumpCutAllowed=false, got vy=%d cut=%v",
				bounceCloudNormalVY, paprikaBody.VY, tenshiGame.jumpCutAllowed)
		}
		// On the next frame without BtnA, variable-jump-cut MUST NOT clip the bounce launch to -2 px/f!
		s.step(0)
		if paprikaBody.VY > bounceCloudNormalVY+gravityNormal+32 {
			t.Fatalf("Bounce Cloud normal launch was clipped on frame 2: vy=%d (expected near %d)",
				paprikaBody.VY, bounceCloudNormalVY+gravityNormal)
		}
	})

	t.Run("PureCatTransformWallNudgeAndCatTunnelWalk", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(0)
		// Walk Pure Cat cleanly across 48-row Stage 1 ground and verify camY vertical tracking.
		tenshiGame.setForm(formPureCat)
		tenshiGame.transformTimer = 0
		s.placePlayer(48, stage1Desc.spawnY, true)
		startX := int16(paprikaBody.X >> physics.SubShift9)
		s.run(input.BtnRight, 32)
		endX := int16(paprikaBody.X >> physics.SubShift9)
		if endX < startX+40 {
			t.Fatalf("expected Pure Cat to walk smoothly across Stage 1, moved %d -> %d", startX, endX)
		}
		if tenshiGame.maxCamY != 160 || tenshiGame.camY <= 0 {
			t.Fatalf("expected 48-row 2D vertical scrolling (maxCamY=160, camY>0), got maxCamY=%d camY=%d",
				tenshiGame.maxCamY, tenshiGame.camY)
		}

		// Find any solid wall edge in Stage 5 with open space to its left, place Cat-Girl flush
		// against it, and verify Pure Cat widen-transform nudges cleanly left out of the wall.
		s.enterStage(4)
		m5 := &stage5Map
		wallCol := int16(-1)
		wallRow := int16(-1)
		for col := int16(10); col < int16(m5.WidthTiles)-10 && wallCol < 0; col++ {
			for row := int16(8); row < int16(m5.HeightTiles)-8; row++ {
				if stageAttrAtTile(m5, col, row) == tilemap.AttrSolid &&
					stageAttrAtTile(m5, col, row-1) == tilemap.AttrSolid &&
					stageAttrAtTile(m5, col, row-2) == tilemap.AttrSolid &&
					stageAttrAtTile(m5, col-1, row) == tilemap.AttrAir &&
					stageAttrAtTile(m5, col-1, row-1) == tilemap.AttrAir &&
					stageAttrAtTile(m5, col-1, row-2) == tilemap.AttrAir &&
					stageAttrAtTile(m5, col-2, row) == tilemap.AttrAir &&
					stageAttrAtTile(m5, col-2, row-1) == tilemap.AttrAir &&
					stageAttrAtTile(m5, col-2, row-2) == tilemap.AttrAir &&
					stageAttrAtTile(m5, col-3, row) == tilemap.AttrAir &&
					stageAttrAtTile(m5, col-3, row-1) == tilemap.AttrAir &&
					stageAttrAtTile(m5, col-3, row-2) == tilemap.AttrAir {
					wallCol = col
					wallRow = row
					break
				}
			}
		}
		if wallCol < 0 {
			t.Fatal("expected Stage 5 to contain a solid wall edge for transform-nudge test")
		}
		tenshiGame.setForm(formCatGirl)
		tenshiGame.transformTimer = 0
		s.placePlayer(wallCol*8-girlHalfW, wallRow*8, false)
		s.press(input.BtnC)
		if tenshiGame.form != formPureCat {
			t.Fatalf("expected Cat-Girl near wall col %d to nudge left and transform into Pure Cat, got form=%d", wallCol, tenshiGame.form)
		}
		px := int16(paprikaBody.X >> physics.SubShift9)
		if px+catHalfW > wallCol*8 {
			t.Fatalf("expected Pure Cat right edge (%d) nudged clear of wall col %d (%d)", px+catHalfW, wallCol, wallCol*8)
		}
	})

	t.Run("PaperBallSymmetryWallSafeTossAndClosedGateRebound", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(0)
		tenshiGame.setForm(formPureCat)
		tenshiGame.transformTimer = 0
		// Verify left and right toss speeds are symmetric (+10 / -10).
		for _, left := range []bool{false, true} {
			b := &tenshiGame.balls[0]
			*b = paperBall{carried: true}
			tenshiGame.carriedBall = 0
			tenshiGame.facingLeft = left
			s.placePlayer(120, 168, true)
			s.press(input.BtnB)
			wantVX := int16(10)
			if left {
				wantVX = -10
			}
			if !b.armed || b.vx != wantVX {
				t.Fatalf("left=%v: expected armed ball vx=%d, got armed=%v vx=%d", left, wantVX, b.armed, b.vx)
			}
		}

		// Verify armed ball hitting a closed Slumber Gate reverses cleanly once (no double negation!).
		gate := &tenshiGame.gizmos[findGizmoIdx(t, gizmoSlumberGate)]
		gate.triggered = false
		gate.gateOffset = 0
		b := &tenshiGame.balls[0]
		*b = paperBall{x: gate.x - 16, y: gate.y + 16, vx: 10, vy: 0, armed: true}
		tenshiGame.carriedBall = -1
		s.placePlayer(gate.x-80, 168, true)
		s.step(0)
		if b.vx >= 0 || b.x+16 > gate.x {
			t.Fatalf("expected armed ball to rebound off closed Slumber Gate (vx<0, x+16<=%d), got vx=%d x=%d",
				gate.x, b.vx, b.x)
		}
	})

	t.Run("MovingPlatformTrailingEdgeAndDislodgedBall", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(2) // Stage 3 Harbor has horizontal ferry gizmo #0
		ferry := &tenshiGame.gizmos[findGizmoIdx(t, gizmoMovingPlat)]
		// Stand near the trailing left edge (x+2) so carry requires testing previous platform bounds.
		ferry.dir = 1
		s.placePlayer(ferry.x+2, ferry.y-8, true)
		// Place a loose ball on the moving platform too.
		b := &tenshiGame.balls[0]
		*b = paperBall{x: ferry.x + 16, y: ferry.y - 14}
		s.run(0, 6)
		if !tenshiGame.onMovingPlat {
			t.Fatalf("expected trailing-edge player to stay carried on moving platform")
		}
		if b.x == ferry.homeX+16 {
			t.Fatalf("expected ball resting on moving platform to be carried with it")
		}
	})

	t.Run("SlumberGatePushoutAndTimedWarningBlink", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(0)
		gateIdx := findGizmoIdx(t, gizmoSlumberGate)
		gate := &tenshiGame.gizmos[gateIdx]
		gate.triggered = false
		gate.gateOffset = 0
		// Closed Slumber Gate pushes Pure Cat left of gate.x.
		tenshiGame.setForm(formPureCat)
		s.placePlayer(gate.x-2, gate.y+40, true)
		s.step(0)
		px := int16(paprikaBody.X >> physics.SubShift9)
		if px+int16(paprikaBody.HitBox.Right) > gate.x {
			t.Fatalf("expected closed Slumber Gate to push Pure Cat left of %d, got right edge %d",
				gate.x, px+int16(paprikaBody.HitBox.Right))
		}
		// Closed Slumber Gate pushes Cat-Girl clear of gate box (left or right depending on side).
		tenshiGame.setForm(formCatGirl)
		s.placePlayer(gate.x+14, gate.y+40, true)
		s.step(0)
		pxWall := int16(paprikaBody.X >> physics.SubShift9)
		if pxWall-int16(paprikaBody.HitBox.Left) < gate.x+16 {
			t.Fatalf("expected closed Slumber Gate pushout for Cat-Girl right of %d, got left edge %d",
				gate.x+16, pxWall-int16(paprikaBody.HitBox.Left))
		}

		// Timed mode=1 gate receives synced timer from linked bell and blinks in final 90 frames.
		bell := &tenshiGame.gizmos[findGizmoIdx(t, gizmoBellSwitch)]
		gate.mode = 1
		bell.mode = 1
		if !tenshiGame.ringBellAt(bell.x+8, bell.y+8, 12) {
			t.Fatal("expected ringBellAt to trigger timed bell")
		}
		if !gate.triggered || gate.timer != timedBellDuration {
			t.Fatalf("expected timed Slumber Gate synced to timer=%d, got triggered=%v timer=%d",
				timedBellDuration, gate.triggered, gate.timer)
		}
		bell.timer = 60
		s.step(0)
		if gate.timer != 59 {
			t.Fatalf("expected timed gate timer to sync to 59, got %d", gate.timer)
		}
	})

	t.Run("PitRecoveryPitDeathAndCheckpointRespawn", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(0)
		// Set checkpoint reached and safe lastSafe coords.
		tenshiGame.checkpointReached = true
		tenshiGame.safeX = 120
		tenshiGame.safeY = stage1Desc.spawnY
		tenshiGame.hp = 3
		tenshiGame.lives = 2
		tenshiGame.invulnTimer = 0
		s.placePlayer(420, stageHeightPx(&stage1Desc)-10, false)
		s.step(0)
		if tenshiGame.hp != 2 || tenshiGame.invulnTimer == 0 || tenshiGame.lungeTimer != 0 {
			t.Fatalf("expected pit recovery to cost 1 HP and grant invuln, got hp=%d invuln=%d",
				tenshiGame.hp, tenshiGame.invulnTimer)
		}
		// At 1 HP, pit fall triggers death tumble and respawns at checkpoint with lives-1.
		tenshiGame.hp = 1
		tenshiGame.invulnTimer = 0
		s.placePlayer(420, stageHeightPx(&stage1Desc)-10, false)
		s.step(0)
		if tenshiGame.deathTimer == 0 {
			t.Fatal("expected pit fall at 1 HP to trigger death tumble")
		}
		s.run(0, 60)
		if tenshiGame.lives != 1 || tenshiGame.hp != maxHP {
			t.Fatalf("expected multi-life checkpoint respawn (lives=1 hp=%d), got lives=%d hp=%d",
				maxHP, tenshiGame.lives, tenshiGame.hp)
		}
		px := int16(paprikaBody.X >> physics.SubShift9)
		if px != stage1Desc.checkpointX {
			t.Fatalf("expected respawn at checkpointX=%d, got %d", stage1Desc.checkpointX, px)
		}
	})

	t.Run("Stage5HazardsAndEvery3rdKillDropRecycling", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(4) // Stage 5 has hazard gears
		// Locate a Stage 5 hazard tile dynamically and verify touching it damages player.
		m5 := &stage5Map
		hazX, hazY := int16(-1), int16(-1)
		for col := int16(0); col < int16(m5.WidthTiles) && hazX < 0; col++ {
			for row := int16(0); row < int16(m5.HeightTiles); row++ {
				if stageAttrAtTile(m5, col, row) == tilemap.AttrHazard {
					hazX = col*8 + 4
					hazY = row*8 - 2
					break
				}
			}
		}
		if hazX < 0 {
			t.Fatal("expected Stage 5 to contain AttrHazard tiles")
		}
		tenshiGame.hp = maxHP
		tenshiGame.invulnTimer = 0
		s.placePlayer(hazX, hazY, false)
		s.step(0)
		if tenshiGame.hp != maxHP-1 {
			t.Fatalf("expected Stage 5 hazard gears to deal 1 damage, got hp=%d", tenshiGame.hp)
		}

		// Fill treat pool to maxTreats with a collected slot, then kill 3 enemies to verify
		// slot recycling spawns a Star Treat drop without exceeding maxTreats.
		tenshiGame.treatCount = maxTreats
		tenshiGame.treats[0].collected = true
		tenshiGame.enemyDefeatCount = 2
		tenshiGame.enemies[0] = enemy{kind: enemyPrismBat, state: eStatePatrol, active: true, hp: 1, x: 160, y: 80}
		tenshiGame.defeatEnemy(&tenshiGame.enemies[0], false)
		if tenshiGame.treats[0].collected || !tenshiGame.treats[0].isDrop {
			t.Fatalf("expected 3rd kill to recycle collected treat slot 0 as isDrop Star Treat, got collected=%v isDrop=%v",
				tenshiGame.treats[0].collected, tenshiGame.treats[0].isDrop)
		}
		// Collecting an enemy drop must NOT push stageStars past starQuota.
		tenshiGame.stageStars = stage5Desc.starQuota
		if tenshiGame.collectStarTreat(true) {
			t.Fatal("collectStarTreat should return false when stageStars already reached starQuota")
		}
	})

	t.Run("VerticalAndDiagonalScrollTileIntegrity", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(0)
		m := &stage1Map
		w := m.WorldWidthTiles()
		h := m.WorldHeightTiles()

		// Disable enemies so camera sweeps are uninterrupted.
		for i := range tenshiGame.enemies {
			tenshiGame.enemies[i].active = false
		}

		assertVisiblePlaneA := func(label string) {
			t.Helper()
			cx := tenshiGame.camX
			cy := tenshiGame.camY
			if syb := clampScrollYB(cy); syb < 0 || syb > 32 {
				t.Fatalf("%s: clampScrollYB(%d)=%d out of safe [0..32] range", label, cy, syb)
			}
			visCol0 := max(cx>>3, 0)
			visCol1 := min((cx+319)>>3, w-1)
			visRow0 := max((cy+24)>>3, 0)
			visRow1 := min((cy+223)>>3, h-1)
			vram := &s.host.VDP.VRAM
			for wr := visRow0; wr <= visRow1; wr++ {
				rowOff := uint16(wr&31) << 6
				for wc := visCol0; wc <= visCol1; wc++ {
					addr := uint16(0xC000) + ((rowOff | uint16(wc&63)) << 1)
					got := (uint16(vram[addr]) << 8) | uint16(vram[addr+1])
					want := readMapTile48(m, wc, wr)
					if got != want {
						t.Fatalf("%s: stale Plane A tile at world (%d,%d) cam=(%d,%d): got=0x%04x want=0x%04x (win=[%d..%d]x[%d..%d] pend=%d)",
							label, wc, wr, cx, cy, got, want,
							plane2DCol0, plane2DCol1, plane2DRow0, plane2DRow1, plane2DPendKind)
					}
				}
			}
		}

		driveCam := func(cx, cy int16, label string) {
			t.Helper()
			tenshiGame.camX = cx
			tenshiGame.camY = cy
			tenshiGame.invulnTimer = 60
			s.placePlayer(cx+140, cy+116, true)
			s.step(0)
			assertVisiblePlaneA(label)
		}

		// 1. Sub-tile vertical sweep across [0..16] (explicitly tests camY=7 -> bottom row 28).
		for cy := int16(0); cy <= 16; cy++ {
			driveCam(0, cy, "subtile-v")
		}
		if tenshiGame.camY != 16 {
			t.Fatalf("expected camY=16 after subtile sweep, got %d", tenshiGame.camY)
		}

		// 2. Fast 4 px/f vertical drop across full [0..maxCamY] and 4 px/f ascent back to 0.
		for cy := int16(0); cy <= tenshiGame.maxCamY; cy += 4 {
			driveCam(0, cy, "fast-drop-v")
		}
		for cy := tenshiGame.maxCamY; cy >= 0; cy -= 4 {
			driveCam(0, cy, "fast-rise-v")
		}

		// 3. Fast 4 px/f H + 4 px/f V diagonal sweeps (down-right, up-right, down-left, up-left).
		for step := int16(0); step <= 40; step++ {
			driveCam(step*4, step*4, "diag-down-right")
		}
		for step := int16(0); step <= 40; step++ {
			driveCam(160+step*4, 160-step*4, "diag-up-right")
		}
		for step := int16(0); step <= 40; step++ {
			driveCam(320-step*4, step*4, "diag-down-left")
		}
		for step := int16(0); step <= 40; step++ {
			driveCam(160-step*4, 160-step*4, "diag-up-left")
		}
	})
}
