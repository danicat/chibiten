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

const (
	// Named animation frame indices per boss bank.
	grumbleFrameHopFall uint8 = 6
	grumbleFrameHopRise uint8 = 7
	grumbleFrameHurt    uint8 = 10
	grumbleFrameDefeat  uint8 = 11

	ticktockFrameSlam   uint8 = 8
	ticktockFrameLand   uint8 = 10
	ticktockFrameHurt   uint8 = 11
	ticktockFrameDizzy0 uint8 = 12

	nemuFrameAttack uint8 = 5
	nemuFrameYawn0  uint8 = 8
	nemuFrameHurt   uint8 = 14
	nemuFrameAwake  uint8 = 15

	honeybellFrameHover0 uint8 = 0
	honeybellFrameGust0  uint8 = 2
	honeybellFrameGuard0 uint8 = 4
	honeybellFrameDive0  uint8 = 6
	honeybellFrameHurt   uint8 = 8
	honeybellFrameDizzy0 uint8 = 8
	honeybellFrameDefeat uint8 = 10
)

//chibiten:rodata
var bossHurtFrame = [5]uint8{
	bossNone:        0,
	bossKingGrumble: grumbleFrameHurt,
	bossTicktock:    ticktockFrameHurt,
	bossCountNemu:   nemuFrameHurt,
	bossHoneybell:   honeybellFrameHurt,
}

// Smooth 64-entry half-sine dip table (0..48 px) for 60 FPS boss aerial swoops
// (eliminates 8-frame stair-stepping on Captain Ticktock Gear-Dash and Count Nemu Crescent Dive).
//
//chibiten:rodata
var bossSwoopArc64 = [64]uint8{
	0, 2, 5, 7, 9, 12, 14, 16,
	18, 21, 23, 25, 27, 29, 30, 32,
	34, 36, 37, 39, 40, 41, 42, 43,
	44, 45, 46, 47, 47, 48, 48, 48,
	48, 48, 48, 47, 47, 46, 45, 44,
	43, 42, 41, 40, 39, 37, 36, 34,
	32, 30, 29, 27, 25, 23, 21, 18,
	16, 14, 12, 9, 7, 5, 2, 0,
}

// moveToward16 steps cur toward target by at most maxStep pixels.
func moveToward16(cur, target, maxStep int16) int16 {
	if cur < target {
		cur += maxStep
		if cur > target {
			return target
		}
		return cur
	}
	if cur > target {
		cur -= maxStep
		if cur < target {
			return target
		}
		return cur
	}
	return cur
}

// clampBossX clamps x within [lo..hi].
func clampBossX(x, lo, hi int16) int16 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

// aimQuarterVel11 computes a 16-direction quarter-pixel velocity vector of
// magnitude ~11 (2.75 px/f) toward (dx, dy) without division or floating point.
func aimQuarterVel11(dx, dy int16) (int16, int16) {
	ax := abs16(dx)
	ay := abs16(dy)
	var vx, vy int16
	if ax == 0 && ay == 0 {
		return 0, 11
	}
	if ax >= (ay << 2) {
		vx, vy = 11, 0
	} else if ay >= (ax << 2) {
		vx, vy = 0, 11
	} else if ax >= (ay << 1) {
		vx, vy = 10, 4
	} else if ay >= (ax << 1) {
		vx, vy = 4, 10
	} else {
		vx, vy = 8, 8
	}
	if dx < 0 {
		vx = -vx
	}
	if dy < 0 {
		vy = -vy
	}
	return vx, vy
}

// bounceArenaWalls clamps a horizontally moving boss inside [minX..maxX] and reverses velocity.
func (b *bossState) bounceArenaWalls(minX, maxX, speed int16) {
	if b.x <= minX {
		b.x = minX
		b.vx = speed
		b.facingLeft = false
	} else if b.x >= maxX {
		b.x = maxX
		b.vx = -speed
		b.facingLeft = true
	}
}

// spawnBossDreamOrb launches a reflectable horizontal Dream-Orb from the boss's facing side.
func (g *chibiTenshiGame) spawnBossDreamOrb(y, speed int16) {
	orbVX := speed
	orbX := g.boss.x + 22
	if g.boss.facingLeft {
		orbVX = -speed
		orbX = g.boss.x - 22
	}
	g.spawnProjectile(projDreamOrb, orbX, y, orbVX, 0, true)
	playSFX(sfxHaloThrow)
}

// bossBeamBounds returns the active world-space horizontal span [beamL, beamR] of
// Captain Ticktock's Lantern-Beam, shared identically by collision and rendering.
func (g *chibiTenshiGame) bossBeamBounds() (int16, int16) {
	if g.boss.facingLeft {
		beamL := g.arenaSealX + 16
		beamR := max(g.boss.x-16, beamL)
		return beamL, beamR
	}
	beamL := g.boss.x + 16
	beamR := max(g.arenaSealX+304, beamL)
	return beamL, beamR
}

// bossFloorY derives the world-space arena floor Y from stageDesc.
func bossFloorY(desc *stageDesc) int16 {
	if desc == nil {
		return arenaFloorY
	}
	if desc.chimeY > 0 {
		return desc.chimeY + 24
	}
	if desc.spawnY > 0 {
		return desc.spawnY + 8
	}
	return arenaFloorY
}

// bossArenaCamY computes the target vertical camera offset that frames floorY at screen Y=176.
func (g *chibiTenshiGame) bossArenaCamY(floorY int16) int16 {
	target := floorY - 176
	if target < 0 {
		return 0
	}
	if target > g.maxCamY {
		return g.maxCamY
	}
	return target
}

// placePresentCompanionsForArena moves only stage-present companions onto the boss-arena sidelines.
func (g *chibiTenshiGame) placePresentCompanionsForArena(arenaLeft, floorY int16) {
	if g.shoyu.x >= 0 {
		g.shoyu.x = arenaLeft + 24
		g.shoyu.y = floorY
		g.shoyu.left = false
	}
	if g.sophie.x >= 0 {
		g.sophie.x = arenaLeft + 296
		g.sophie.y = floorY
		g.sophie.left = true
	}
	g.nearNpc = 0
}

// cheerPresentCompanions triggers a synchronized sideline cheer hop and hearts from present companions.
func (g *chibiTenshiGame) cheerPresentCompanions() {
	if g.shoyu.x >= 0 {
		g.shoyu.cheerTick = 24
		g.shoyu.heartTick = 32
		g.spawnParticle(g.shoyu.x, g.shoyu.y-28, 0, -1, 20, partHeart)
	}
	if g.sophie.x >= 0 {
		g.sophie.cheerTick = 24
		g.sophie.heartTick = 32
		g.spawnParticle(g.sophie.x, g.sophie.y-28, 0, -1, 20, partHeart)
	}
}

// initStageBoss resets boss, climax, and dispenser state for the loaded stage.
func (g *chibiTenshiGame) initStageBoss(desc *stageDesc) {
	g.boss = bossState{}
	g.arenaLocked = false
	g.arenaSealX = 0
	g.bossActive = false
	g.bossGateClosed = false
	g.bossIntroTimer = 0
	g.climaxBellsRung = 0
	g.chimeSpawned = false
	g.chimeCollected = false
	g.chimeX = 0
	g.chimeY = 0
	g.chimeTimer = 0
	g.dispenserTimer = 0
	g.dispenserTelegraph = 0
	if desc == nil {
		return
	}
	g.boss.kind = desc.bossKind
	arenaLeft := int16(desc.arenaStartCol) << 3
	floorY := bossFloorY(desc)
	switch desc.bossKind {
	case bossKingGrumble:
		g.boss.maxHP = 6
		g.boss.hp = 6
		g.boss.phase = 1
		g.boss.x = arenaLeft + 224
		g.boss.y = floorY
		g.boss.facingLeft = true
	case bossHoneybell:
		g.boss.maxHP = 7
		g.boss.hp = 7
		g.boss.phase = 1
		g.boss.x = arenaLeft + 224
		g.boss.y = floorY - 84
		g.boss.facingLeft = true
		g.boss.shieldUp = true
	case bossTicktock:
		g.boss.maxHP = 7
		g.boss.hp = 7
		g.boss.phase = 1
		g.boss.x = arenaLeft + 224
		g.boss.y = floorY
		g.boss.facingLeft = true
		g.boss.shieldUp = true
	case bossCountNemu:
		g.boss.maxHP = 10
		g.boss.hp = 10
		g.boss.phase = 1
		g.boss.x = arenaLeft + 224
		g.boss.y = floorY - 64
		g.boss.facingLeft = true
	}
	g.boss.state = bStateIdle
}

// triggerArenaLock seals the arena and starts either the dramatic boss intro pan
// or the Stage 4 Bell Climax gauntlet.
func (g *chibiTenshiGame) triggerArenaLock(desc *stageDesc) {
	if desc == nil || g.arenaLocked {
		return
	}
	g.arenaLocked = true
	g.arenaSealX = int16(desc.arenaStartCol) << 3
	floorY := bossFloorY(desc)
	g.dispenserTimer = 0
	g.dispenserTelegraph = 0
	g.placePresentCompanionsForArena(g.arenaSealX, floorY)

	if desc.bossKind != bossNone {
		g.clearAllProjectiles()
		paprikaBody.VX = 0
		g.lungeTimer = 0
		playSong(songNone)
		playSFX(sfxBossWarning)
		g.bossGateClosed = true
		g.bossIntroTimer = 90
		g.bossActive = true
		g.boss.active = true
		g.boss.state = bStateIntroPan
		g.boss.timer = 90
		g.boss.invuln = 0
		g.boss.shakeTimer = 12
		g.boss.facingLeft = true
		g.boss.vx = 0
		g.boss.vy = 0
		switch desc.bossKind {
		case bossKingGrumble:
			g.boss.x = g.arenaSealX + 224
			g.boss.y = floorY - 180
		case bossHoneybell:
			g.boss.x = g.arenaSealX + 356
			g.boss.y = floorY - 120
			g.boss.shieldUp = true
		case bossTicktock:
			g.boss.x = g.arenaSealX + 224
			g.boss.y = floorY - 180
			g.boss.shieldUp = false
		case bossCountNemu:
			g.boss.x = g.arenaSealX + 224
			g.boss.y = floorY - 140
		}
	} else {
		g.camX = g.arenaSealX
		g.camY = g.bossArenaCamY(floorY)
		g.bossActive = false
		// Sync count from already-rung arena bells so ringing Bell #1 pre-lock can never softlock.
		g.climaxBellsRung = g.countTriggeredClimaxBells(g.arenaSealX)
		playSFX(sfxStart)
		if desc.climaxBellsReq > 0 && g.climaxBellsRung >= desc.climaxBellsReq && !g.chimeSpawned {
			playSFX(sfxBossDefeat)
			g.spawnStarChime(desc.chimeX, desc.chimeY)
		}
	}
}

// updateBossIntroPan smoothly pans the camera onto the sealed boss arena while
// animating the stage boss's dramatic entrance before triggering pre-boss banter.
func (g *chibiTenshiGame) updateBossIntroPan(desc *stageDesc) {
	b := &g.boss
	floorY := bossFloorY(desc)
	targetCamY := g.bossArenaCamY(floorY)

	g.camX = moveToward16(g.camX, g.arenaSealX, 2)
	g.camY = moveToward16(g.camY, targetCamY, 2)

	switch b.kind {
	case bossKingGrumble:
		if b.y < floorY {
			b.y = moveToward16(b.y, floorY, 4)
			b.frameIdx = grumbleFrameHopFall
			if b.y == floorY {
				b.shakeTimer = 6
				playSFX(sfxEnemyBonk)
				g.spawnParticle(b.x-12, floorY-4, -1, -1, 18, partSparkle)
				g.spawnParticle(b.x+12, floorY-4, 1, -1, 18, partSparkle)
			}
		} else {
			b.frameIdx = uint8((g.frame >> 3) & 3)
		}
	case bossHoneybell:
		b.x = moveToward16(b.x, g.arenaSealX+224, 3)
		targetY := floorY - 84 + (sine16[(g.frame>>2)&15] >> 2)
		b.y = moveToward16(b.y, targetY, 2)
		b.frameIdx = honeybellFrameHover0 + uint8((g.frame>>2)&3)
		if (g.frame & 7) == 0 {
			g.spawnParticle(b.x+14, b.y-16, 1, -1, 16, partSparkle)
		}
	case bossTicktock:
		if b.y < floorY {
			b.y = moveToward16(b.y, floorY, 4)
			b.frameIdx = ticktockFrameSlam
			if b.y == floorY {
				b.shakeTimer = 8
				playSFX(sfxBellSwitch)
				b.shieldUp = true
				b.frameIdx = ticktockFrameLand
				g.spawnParticle(b.x-10, floorY-4, -1, -1, 16, partSparkle)
				g.spawnParticle(b.x+10, floorY-4, 1, -1, 16, partSparkle)
			}
		} else {
			b.frameIdx = uint8((g.frame >> 3) & 3)
		}
	case bossCountNemu:
		b.y = moveToward16(b.y, floorY-64, 2)
		b.frameIdx = uint8((g.frame >> 3) & 3)
		if (g.frame & 7) == 0 {
			ang := uint8((g.frame >> 2) & 15)
			ox := sine16[(ang+4)&15]
			oy := sine16[ang] >> 1
			kind := partSparkle
			if (g.frame & 8) != 0 {
				kind = partFeather
			}
			g.spawnParticle(b.x+ox, b.y-24+oy, 0, -1, 18, kind)
		}
	}

	if g.bossIntroTimer > 0 {
		g.bossIntroTimer--
	}
	if b.timer > 0 {
		b.timer--
	}

	if g.bossIntroTimer == 0 && g.camX == g.arenaSealX && g.camY == targetCamY {
		if b.kind == bossHoneybell {
			b.y = floorY - 84
		}
		b.state = bStateIdle
		b.active = false
		cutID := cutS1PreBoss
		switch desc.bossKind {
		case bossHoneybell:
			cutID = cutS2PreBoss
		case bossTicktock:
			cutID = cutS3PreBoss
		case bossCountNemu:
			cutID = cutS5PreBoss
		}
		g.startBossBanter(cutID)
	}
}

// startBossFightAfterBanter activates or resumes the boss encounter once an
// in-stage banter dialogue finishes.
func (g *chibiTenshiGame) startBossFightAfterBanter() {
	desc := g.activeStageDesc()
	floorY := bossFloorY(desc)
	switch g.cutscene.cutID {
	case cutS5Phase3:
		g.boss.active = true
		g.boss.phase = 3
		g.boss.x = g.arenaSealX + 160
		g.boss.y = floorY - 80
		g.boss.invuln = 60
		g.boss.hurtTimer = 0
		g.boss.state = bStateTelegraph
		g.boss.attackIdx = 0
		g.boss.subStep = 0
		g.boss.timer = 36
		g.boss.vx = 0
		g.boss.vy = 0
		g.boss.windDir = 0
		g.boss.reticleTimer = 0
		if g.invulnTimer < 30 {
			g.invulnTimer = 30
		}
		return
	case cutS5Defeat:
		g.boss.defeated = true
		if desc != nil && !g.chimeSpawned {
			g.spawnStarChime(desc.chimeX, desc.chimeY)
		}
		return
	}

	if desc != nil && desc.bossSongID != songNone {
		playSong(desc.bossSongID)
	}
	g.boss.active = true
	g.boss.state = bStateTelegraph
	g.boss.timer = 30
	g.boss.attackIdx = 0
	g.boss.subStep = 0
	g.boss.vx = 0
	g.boss.vy = 0
}

// bossHitBox returns the canonical active boss body AABB (left, top, right, bottom).
func (g *chibiTenshiGame) bossHitBox() (int16, int16, int16, int16) {
	switch g.boss.kind {
	case bossKingGrumble:
		return g.boss.x - 18, g.boss.y - 34, g.boss.x + 18, g.boss.y - 2
	case bossHoneybell:
		return g.boss.x - 18, g.boss.y - 44, g.boss.x + 18, g.boss.y - 4
	case bossTicktock:
		return g.boss.x - 16, g.boss.y - 42, g.boss.x + 16, g.boss.y - 2
	case bossCountNemu:
		return g.boss.x - 20, g.boss.y - 48, g.boss.x + 20, g.boss.y - 4
	default:
		return g.boss.x - 16, g.boss.y - 32, g.boss.x + 16, g.boss.y
	}
}

// bossCenter returns the world-space center of the active boss body.
func (g *chibiTenshiGame) bossCenter() (int16, int16) {
	switch g.boss.kind {
	case bossKingGrumble:
		return g.boss.x, g.boss.y - 18
	case bossHoneybell:
		return g.boss.x, g.boss.y - 24
	case bossTicktock:
		return g.boss.x, g.boss.y - 22
	case bossCountNemu:
		return g.boss.x, g.boss.y - 26
	default:
		return g.boss.x, g.boss.y - 16
	}
}

// bossCanBeHit reports whether the active boss is in a vulnerable, visible combat state.
func (g *chibiTenshiGame) bossCanBeHit() bool {
	floorY := bossFloorY(g.activeStageDesc())
	return g.boss.active && !g.boss.defeated &&
		g.boss.state != bStateIdle &&
		g.boss.state != bStateIntroPan &&
		g.boss.state != bStateTransition &&
		g.boss.state != bStateDefeat &&
		g.boss.y > floorY-220
}

// ticktockShieldBlocks reports whether Captain Ticktock's raised front shield blocks an attack from attackerX.
func (g *chibiTenshiGame) ticktockShieldBlocks(attackerX int16) bool {
	if g.boss.kind != bossTicktock || !g.boss.shieldUp {
		return false
	}
	return (g.boss.facingLeft && attackerX <= g.boss.x) || (!g.boss.facingLeft && attackerX >= g.boss.x)
}

// honeybellShieldBlocks reports whether Queen Honeybell's Honeycomb Shield is raised.
func (g *chibiTenshiGame) honeybellShieldBlocks() bool {
	return g.boss.kind == bossHoneybell && g.boss.shieldUp
}

// clearHostileProjectiles disables all unreflected projectiles in the pool.
func (g *chibiTenshiGame) clearHostileProjectiles() {
	for i := range g.projs {
		if g.projs[i].active && !g.projs[i].reflected {
			g.projs[i].active = false
		}
	}
}

// clearAllProjectiles disables every active projectile in the pool.
func (g *chibiTenshiGame) clearAllProjectiles() {
	for i := range g.projs {
		g.projs[i].active = false
	}
	g.hasProjs = false
}

// countArenaPaperBalls returns how many active Paper Balls are inside the arena (including carried balls).
func (g *chibiTenshiGame) countArenaPaperBalls() uint8 {
	count := uint8(0)
	arenaRight := g.arenaSealX + 320
	limit := min(g.ballCount, maxBalls)
	for i := range limit {
		b := &g.balls[i]
		if !b.consumed && (b.carried || (b.x >= g.arenaSealX && b.x <= arenaRight)) {
			count++
		}
	}
	return count
}

// spawnArenaBallAt revives or allocates a Paper Ball inside the locked arena.
func (g *chibiTenshiGame) spawnArenaBallAt(x, y int16) {
	slot := int8(-1)
	limit := min(g.ballCount, maxBalls)
	for i := range limit {
		if g.balls[i].consumed {
			slot = int8(i)
			break
		}
	}
	if slot < 0 && g.ballCount < maxBalls {
		slot = int8(g.ballCount)
		g.ballCount++
	}
	if slot < 0 {
		// Recycle an off-screen pre-arena ball when all maxBalls slots are full.
		for i := range g.balls {
			b := &g.balls[i]
			if !b.carried && b.x < g.arenaSealX {
				slot = int8(i)
				break
			}
		}
	}
	if slot < 0 {
		return
	}
	b := &g.balls[slot]
	b.x = x
	b.y = y
	b.vx = 0
	b.vy = -6
	b.carried = false
	b.cooldown = 16
	b.armed = false
	b.bounces = 0
	b.consumed = false
	g.hasActiveBalls = true
	g.visBallDirty = true
	playSFX(sfxPaper)
	g.spawnParticle(x+8, y, 0, -1, 18, partSparkle)
}

// updateArenaDispenser keeps up to 2 Paper Balls supplied inside boss/climax arenas.
func (g *chibiTenshiGame) updateArenaDispenser(desc *stageDesc) {
	if desc == nil || desc.dispenserX <= 0 || g.chimeSpawned {
		g.dispenserTimer = 0
		g.dispenserTelegraph = 0
		return
	}
	if g.dispenserTimer == 0 {
		if (g.frame & 7) != 0 {
			return
		}
		if g.countArenaPaperBalls() >= 2 {
			return
		}
		g.dispenserTimer = 1
		return
	}
	if (g.dispenserTimer&15) == 0 && g.countArenaPaperBalls() >= 2 {
		g.dispenserTimer = 0
		g.dispenserTelegraph = 0
		return
	}
	g.dispenserTimer++
	if g.dispenserTimer >= 126 && g.dispenserTimer < 150 {
		g.dispenserTelegraph = 150 - g.dispenserTimer
		if (g.dispenserTimer & 7) == 0 {
			g.spawnParticle(desc.dispenserX+8, desc.dispenserY, 0, -1, 14, partSparkle)
		}
		return
	}
	if g.dispenserTimer >= 150 {
		g.dispenserTimer = 0
		g.dispenserTelegraph = 0
		if g.countArenaPaperBalls() < 2 {
			g.spawnArenaBallAt(desc.dispenserX, desc.dispenserY)
		}
	}
}

// updateBossAndClimax drives the arena dispenser, boss AI, flying nightcap,
// and boss contact/beam hazards each gameplay frame.
func (g *chibiTenshiGame) updateBossAndClimax(desc *stageDesc, px, py int16) {
	if !g.arenaLocked || desc == nil {
		return
	}

	if g.boss.active && g.boss.state == bStateIntroPan {
		if g.boss.shakeTimer > 0 {
			g.boss.shakeTimer--
		}
		g.updateBossIntroPan(desc)
		return
	}

	floorY := bossFloorY(desc)
	g.updateArenaDispenser(desc)

	if !g.boss.active {
		if g.boss.shakeTimer > 0 {
			g.boss.shakeTimer--
		}
		g.updateFlyingNightcap(floorY)
		return
	}

	if g.boss.invuln > 0 {
		g.boss.invuln--
	}
	if g.boss.hurtTimer > 0 {
		g.boss.hurtTimer--
	}
	if g.boss.shakeTimer > 0 {
		g.boss.shakeTimer--
	}
	g.updateFlyingNightcap(floorY)

	switch g.boss.kind {
	case bossKingGrumble:
		g.updateKingGrumblepuff(desc, px)
	case bossHoneybell:
		g.updateQueenHoneybell(desc, px, py)
	case bossTicktock:
		g.updateCaptainTicktock(desc, px)
	case bossCountNemu:
		g.updateCountNemu(desc, px, py)
	}

	// Brief hurt-recoil frame override driven by dedicated hurtTimer (independent of i-frames).
	if g.boss.hurtTimer > 0 && g.boss.state != bStateTransition && g.boss.state != bStateDefeat && g.boss.state != bStateStunned && g.boss.y > floorY-220 {
		if int(g.boss.kind) < len(bossHurtFrame) {
			g.boss.frameIdx = bossHurtFrame[g.boss.kind]
		}
	}

	// Boss body contact damage and Captain Ticktock Lantern-Beam hazard check.
	if g.invulnTimer == 0 && g.deathTimer == 0 && g.lungeTimer == 0 && g.bossCanBeHit() && g.boss.state != bStateStunned {
		pL := px - int16(paprikaBody.HitBox.Left)
		pR := px + int16(paprikaBody.HitBox.Right)
		pT := py - int16(paprikaBody.HitBox.Top)
		pB := py + int16(paprikaBody.HitBox.Bottom)

		bL, bT, bR, bB := g.bossHitBox()
		if overlap16(pL, pT, pR, pB, bL, bT, bR, bB) {
			g.damagePlayer(g.boss.x)
		}

		if g.boss.kind == bossTicktock && g.boss.beamActive {
			beamL, beamR := g.bossBeamBounds()
			if overlap16(pL, pT, pR, pB, beamL, floorY-20, beamR, floorY-4) {
				g.damagePlayer(g.boss.x)
			}
		}
	}
}

// updateFlyingNightcap advances Count Nemu's bonked Golden Nightcap arc.
func (g *chibiTenshiGame) updateFlyingNightcap(floorY int16) {
	if !g.boss.nightcapFly {
		return
	}
	fPhase := uint8(g.frame & 3)
	g.boss.nightcapX += stepQuarterPx(g.boss.nightcapVX, fPhase)
	g.boss.nightcapY += stepQuarterPx(g.boss.nightcapVY, fPhase)
	g.boss.nightcapVY++
	if (g.frame & 7) == 0 {
		g.spawnParticle(g.boss.nightcapX+8, g.boss.nightcapY+8, 0, -1, 14, partSparkle)
	}
	if g.boss.nightcapY > floorY+64 || g.boss.nightcapX > g.arenaSealX+340 {
		g.boss.nightcapFly = false
	}
}

// hitBossWithBall resolves a Paper Ball collision against the active boss.
func (g *chibiTenshiGame) hitBossWithBall(b *paperBall) bool {
	if b == nil || !g.bossCanBeHit() {
		return false
	}
	bL, bT, bR, bB := g.bossHitBox()
	if !overlap16(b.x, b.y, b.x+16, b.y+16, bL, bT, bR, bB) {
		return false
	}

	ballCX := b.x + 8
	if g.ticktockShieldBlocks(ballCX) || g.honeybellShieldBlocks() {
		// Always deflect away from the shield with speed >= 8.
		spd := max(abs16(b.vx), 8)
		if g.boss.kind == bossTicktock {
			if g.boss.facingLeft {
				b.vx = -spd
			} else {
				b.vx = spd
			}
		} else if ballCX <= g.boss.x {
			b.vx = -spd
		} else {
			b.vx = spd
		}
		b.vy = -6
		b.armed = false
		g.hasActiveBalls = true
		g.visBallDirty = true
		playSFX(sfxEnemyBonk)
		g.spawnParticle(ballCX, b.y+4, 0, -1, 16, partSparkle)
		return true
	}

	if g.damageBoss(1, false) {
		b.consumed = true
		b.armed = false
		b.carried = false
		g.visBallDirty = true
		return true
	}
	return false
}

// hitBossWithClaw resolves Pure Cat's Claw Scratch / Pounce Lunge hitbox against the active boss.
func (g *chibiTenshiGame) hitBossWithClaw(attackerX, x1, y1, x2, y2 int16, dmg uint8) bool {
	if g.scratchBossHit || !g.bossCanBeHit() {
		return false
	}
	bL, bT, bR, bB := g.bossHitBox()
	if !overlap16(x1, y1, x2, y2, bL, bT, bR, bB) {
		return false
	}
	if g.ticktockShieldBlocks(attackerX) || g.honeybellShieldBlocks() {
		g.scratchBossHit = true
		playSFX(sfxEnemyBonk)
		g.spawnParticle((x1+x2)>>1, (y1+y2)>>1, 0, -1, 16, partSparkle)
		return true
	}
	if g.damageBoss(dmg, false) {
		g.scratchBossHit = true
		return true
	}
	return false
}

// hitBossWithHalo resolves Cat-Girl's Halo Boomerang (and Twin-Spin buzzsaw) against the active boss.
func (g *chibiTenshiGame) hitBossWithHalo() {
	if !g.halo.active || !g.bossCanBeHit() {
		return
	}
	h := &g.halo
	bL, bT, bR, bB := g.bossHitBox()
	if !overlap16(h.x-10, h.y-10, h.x+10, h.y+10, bL, bT, bR, bB) {
		return
	}
	if !h.bossHitOut && g.ticktockShieldBlocks(h.x) {
		if !h.shieldBounced {
			h.shieldBounced = true
			playSFX(sfxEnemyBonk)
			g.spawnParticle(h.x, h.y, 0, -1, 16, partSparkle)
			if h.phase == haloOut || h.phase == haloHover {
				h.phase = haloReturn
				h.timer = 72
			}
		}
		return
	}
	if h.shieldBounced {
		return
	}
	if !h.bossHitOut {
		if g.honeybellShieldBlocks() {
			g.boss.shieldUp = false
			playSFX(sfxOrbReflect)
			g.spawnParticle(g.boss.x-10, g.boss.y-24, -1, -1, 18, partSparkle)
			g.spawnParticle(g.boss.x+10, g.boss.y-24, 1, -1, 18, partSparkle)
		}
		if g.damageBoss(1, false) {
			h.bossHitOut = true
		}
	} else if h.twinSpin && (h.phase == haloHover || h.phase == haloReturn) && !h.bossHitRet && g.boss.invuln <= 28 {
		g.boss.invuln = 0
		if g.damageBoss(1, false) {
			h.bossHitRet = true
		}
	}
}

// hitBossWithSeraph resolves Cat-Girl's Upgrade 4 Seraph Crescent Wave against the active boss.
func (g *chibiTenshiGame) hitBossWithSeraph() {
	if !g.seraph.active || g.seraph.bossHit || !g.bossCanBeHit() {
		return
	}
	s := &g.seraph
	bL, bT, bR, bB := g.bossHitBox()
	if !overlap16(s.x-10, s.y-10, s.x+10, s.y+10, bL, bT, bR, bB) {
		return
	}
	if g.ticktockShieldBlocks(s.x) {
		s.bossHit = true
		playSFX(sfxEnemyBonk)
		g.spawnParticle(s.x, s.y, 0, -1, 16, partSparkle)
		return
	}
	if g.honeybellShieldBlocks() {
		g.boss.shieldUp = false
		playSFX(sfxOrbReflect)
		g.spawnParticle(g.boss.x-10, g.boss.y-24, -1, -1, 18, partSparkle)
		g.spawnParticle(g.boss.x+10, g.boss.y-24, 1, -1, 18, partSparkle)
	}
	if g.damageBoss(2, false) {
		s.bossHit = true
	}
}

// damageBoss applies damage, invulnerability, companion cheers, phase transitions,
// and defeat sequences to the active boss.
func (g *chibiTenshiGame) damageBoss(dmg uint8, fromReflectedOrb bool) bool {
	if !g.bossCanBeHit() || g.boss.invuln > 0 {
		return false
	}

	if dmg >= g.boss.hp {
		g.boss.hp = 0
	} else {
		g.boss.hp -= dmg
	}

	g.boss.invuln = 45
	g.boss.hurtTimer = 10
	g.hitstop = 5
	playSFX(sfxBossHit)

	g.spawnParticle(g.boss.x-10, g.boss.y-24, -1, -1, 20, partSparkle)
	g.spawnParticle(g.boss.x+10, g.boss.y-24, 1, -1, 20, partSparkle)
	g.spawnParticle(g.boss.x, g.boss.y-32, 0, -2, 20, partSparkle)
	g.cheerPresentCompanions()

	if int(g.boss.kind) < len(bossHurtFrame) {
		g.boss.frameIdx = bossHurtFrame[g.boss.kind]
	}

	if g.boss.hp == 0 {
		switch g.boss.kind {
		case bossKingGrumble:
			g.addScore(2000)
			g.boss.timer = 90
		case bossHoneybell:
			g.addScore(2500)
			g.boss.timer = 90
		case bossTicktock:
			g.addScore(3000)
			g.boss.timer = 96
		case bossCountNemu:
			g.addScore(5000)
			g.boss.timer = 120
			g.hitstop = 8
			g.boss.nightcapFly = true
			g.boss.nightcapX = g.boss.x
			g.boss.nightcapY = g.boss.y - 44
			g.boss.nightcapVX = 6
			g.boss.nightcapVY = -18
		}
		playSFX(sfxBossDefeat)
		g.boss.state = bStateDefeat
		g.boss.windDir = 0
		g.boss.beamActive = false
		g.boss.beamWarn = false
		g.boss.shieldUp = false
		g.boss.reticleTimer = 0
		g.boss.vx = 0
		g.boss.vy = 0
		g.clearAllProjectiles()
		return true
	}

	// Phase transitions and reflected-orb stuns.
	switch g.boss.kind {
	case bossKingGrumble:
		if g.boss.phase == 1 && g.boss.hp <= 3 {
			g.boss.phase = 2
			g.boss.state = bStateTransition
			g.boss.timer = 48
			g.boss.invuln = 60
			g.boss.shakeTimer = 8
			g.boss.vx = 0
			g.boss.vy = 0
			g.clearHostileProjectiles()
		} else if fromReflectedOrb {
			g.boss.state = bStateStunned
			g.boss.timer = 54
			g.boss.vx = 0
			g.boss.vy = 0
		}
	case bossHoneybell:
		if g.boss.phase == 1 && g.boss.hp <= 3 {
			g.boss.phase = 2
			g.boss.state = bStateTransition
			g.boss.timer = 48
			g.boss.invuln = 60
			g.boss.shakeTimer = 6
			g.boss.shieldUp = false
			g.boss.windDir = 0
			g.boss.reticleTimer = 0
			g.boss.vx = 0
			g.boss.vy = 0
			g.clearHostileProjectiles()
		} else if fromReflectedOrb {
			g.boss.shieldUp = false
			g.boss.windDir = 0
			g.boss.reticleTimer = 0
			g.boss.state = bStateStunned
			g.boss.timer = 60
			g.boss.vx = 0
			g.boss.vy = 0
		}
	case bossTicktock:
		if g.boss.phase == 1 && g.boss.hp <= 3 {
			g.boss.phase = 2
			g.boss.shieldUp = false
			g.boss.beamWarn = false
			g.boss.beamActive = false
			g.boss.state = bStateTransition
			g.boss.timer = 48
			g.boss.invuln = 60
			g.boss.shakeTimer = 6
			g.boss.vx = 0
			g.boss.vy = 0
			g.clearHostileProjectiles()
		} else if fromReflectedOrb {
			g.boss.state = bStateStunned
			g.boss.timer = 75
			g.boss.shieldUp = false
			g.boss.beamWarn = false
			g.boss.beamActive = false
			g.boss.vx = 0
			g.boss.vy = 0
		}
	case bossCountNemu:
		if g.boss.phase == 1 && g.boss.hp <= 6 {
			g.boss.phase = 2
			g.boss.state = bStateTransition
			g.boss.timer = 54
			g.boss.invuln = 60
			g.boss.shakeTimer = 6
			g.boss.vx = 0
			g.boss.vy = 0
			g.clearHostileProjectiles()
		} else if g.boss.phase == 2 && g.boss.hp <= 3 {
			g.boss.phase = 3
			g.boss.invuln = 60
			g.boss.hurtTimer = 0
			g.hitstop = 0
			g.boss.state = bStateIdle
			g.boss.vx = 0
			g.boss.vy = 0
			g.boss.windDir = 0
			g.boss.reticleTimer = 0
			g.clearHostileProjectiles()
			g.activateNemuPhase3Updrafts(g.arenaSealX)
			g.startBossBanter(cutS5Phase3)
		}
	}

	return true
}

// onClimaxBellRung tracks Stage 4 Climax Bell Switch completions and
// spawns the stage's Star Chime once all required bells have been rung.
func (g *chibiTenshiGame) onClimaxBellRung(desc *stageDesc) {
	if desc == nil {
		return
	}
	g.climaxBellsRung = g.countTriggeredClimaxBells(int16(desc.arenaStartCol << 3))
	g.cheerPresentCompanions()

	if desc.climaxBellsReq > 0 && g.climaxBellsRung >= desc.climaxBellsReq && !g.chimeSpawned {
		playSFX(sfxBossDefeat)
		g.spawnStarChime(desc.chimeX, desc.chimeY)
	}
}

// spawnStarChime materializes the goal Star Chime reward at (x, y).
func (g *chibiTenshiGame) spawnStarChime(x, y int16) {
	g.chimeSpawned = true
	g.chimeCollected = false
	g.chimeX = x
	g.chimeY = y
	g.chimeTimer = 0
	g.dispenserTimer = 0
	g.dispenserTelegraph = 0
	playSFX(sfxStar)
	g.spawnParticle(x-8, y-8, -1, -1, 28, partSparkle)
	g.spawnParticle(x+8, y-8, 1, -1, 28, partSparkle)
	g.spawnParticle(x, y-12, 0, -2, 28, partHeart)
}
