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
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/physics"
	"github.com/danicat/chibiten/scene"
	"github.com/danicat/chibiten/tilemap"
)

const (
	// SubShift9 movement & physics tuning constants (1 px/f = 512).
	walkSpeedGirl    int16 = 1357                         // 2.65 px/f
	walkSpeedCat     int16 = 1664                         // 3.25 px/f
	jumpVelGirl      int16 = -2816                        // -5.5 px/f
	jumpVelCat       int16 = -3072                        // -6.0 px/f
	jumpCutVel       int16 = -2 << physics.SubShift9      // -2.0 px/f
	angelGlideSpeed  int16 = 3 << physics.SubShift9       // 3.0 px/f
	angelGlideFallVY int16 = 1 << (physics.SubShift9 - 2) // 0.25 px/f
	knockbackVX      int16 = 2 << physics.SubShift9       // 2.0 px/f
	knockbackVY      int16 = -3 << physics.SubShift9      // -3.0 px/f
	lungeSpeed       int16 = 2304                         // 4.5 px/f
	windGustDeltaVX  int16 = 896                          // 1.75 px/f
	seraphGlideBonus int16 = 256                          // 0.5 px/f
	updraftCapCat    int16 = -384                         // -0.75 px/f
	updraftCapGirl   int16 = -1792                        // -3.5 px/f
	updraftStepCat   int16 = 64                           // 0.125 px/f^2
	updraftStepGirl  int16 = 192                          // 0.375 px/f^2
	gravityNormal    int16 = 1 << (physics.SubShift9 - 2)
	gravityUpdraft   int16 = 1 << (physics.SubShift9 - 3)
	maxFallSpeed     int16 = 5 << physics.SubShift9
)

func clampCameraX(px, worldPx int16) int16 {
	cam := max(px-140, 0)
	maxCam := max(worldPx-chibiten.ScreenWidth, 0)
	if cam > maxCam {
		cam = maxCam
	}
	return cam
}

func clampCameraY(py, worldHPx int16) int16 {
	maxCam := max(worldHPx-chibiten.ScreenHeight, 0)
	cam := max(py-120, 0)
	if cam > maxCam {
		cam = maxCam
	}
	return cam
}

func (g *chibiTenshiGame) updateCameraY(py, worldHPx int16) {
	g.maxCamY = max(worldHPx-chibiten.ScreenHeight, 0)
	if g.maxCamY == 0 {
		g.camY = 0
		return
	}
	sy := py - g.camY
	if sy < 84 {
		ty := max(py-84, 0)
		step := int16(3)
		if paprikaBody.Grounded {
			step = 4
		}
		if g.camY-ty > step {
			g.camY -= step
		} else {
			g.camY = ty
		}
	} else if sy > 152 {
		ty := min(py-152, g.maxCamY)
		if ty-g.camY > 4 {
			g.camY += 4
		} else {
			g.camY = ty
		}
	}
	if g.camY < 0 {
		g.camY = 0
	} else if g.camY > g.maxCamY {
		g.camY = g.maxCamY
	}
}

// resetStage initializes or restores stage state from immutable ROM stage descriptors.
// Note: g.pauseShown mirrors VDP hardware Window dock state and is intentionally NOT cleared here.
func (g *chibiTenshiGame) resetStage(stageIdx uint8, useCheckpoint bool) {
	if stageIdx >= numStages {
		stageIdx = 0
	}
	desc := getStageDesc(stageIdx)
	g.stageIdx = stageIdx

	sx := desc.spawnX
	sy := desc.spawnY
	if useCheckpoint && g.checkpointReached {
		sx = g.checkpointX
		sy = g.checkpointY
	}

	paprikaBody = physics.Body{
		X:        int32(sx) << physics.SubShift9,
		Y:        int32(sy) << physics.SubShift9,
		Grounded: true,
	}
	g.setForm(formCatGirl)

	g.facingLeft = false
	g.moving = false
	g.fluttering = false
	g.jumpCutAllowed = false
	g.trotTick = 0
	g.transformTimer = 0
	g.blockedSwapTimer = 0
	g.hitstop = 0
	g.scratchTimer = 0
	g.scratchHitMask = 0
	g.scratchBossHit = false
	g.lungeTimer = 0
	g.haloThrowAnim = 0
	g.halo = haloState{}
	g.seraph = seraphWave{}
	g.nearNpc = 0
	g.happyTimer = 0
	g.woahTimer = 0
	g.coyoteTimer = 0
	g.jumpBufTimer = 0
	g.hurtLockTimer = 0
	g.invulnTimer = 0
	g.deathTimer = 0
	g.onMovingPlat = false

	g.hp = maxHP
	g.carriedBall = -1
	g.safeX = sx
	g.safeY = sy
	g.paused = false
	g.pauseCursor = 0
	g.enemyDefeatCount = 0
	g.abilityBannerTimer = 0
	g.abilityBannerID = 0
	g.bossIntroTimer = 0
	g.bossGateClosed = false
	if g.cutscene.inStage {
		g.cutscene.active = false
		g.cutscene.inStage = false
		g.cutscene.isNpc = false
		g.cutscene.restorePlane = false
	}

	if !useCheckpoint {
		g.checkpointReached = false
		g.checkpointX = desc.checkpointX
		g.checkpointY = desc.checkpointY
		g.shrineCollected = false
		g.stageStars = 0
		g.npcSpoken[0] = false
		g.npcSpoken[1] = false
		g.treatCount = desc.treatCount
		g.treats = desc.treats
		for i := int(g.treatCount); i < maxTreats; i++ {
			g.treats[i].collected = true
		}
	}

	g.ballCount = desc.ballCount
	g.balls = desc.balls
	for i := int(g.ballCount); i < maxBalls; i++ {
		g.balls[i].consumed = true
	}

	g.clearParticles()
	g.hasActiveBalls = false
	g.nearTreatDirty = true
	g.visTreatDirty = true
	g.visEnemyDirty = true
	g.visBallDirty = true

	g.shoyu = companion{x: desc.shoyuX, y: desc.shoyuY}
	g.sophie = companion{x: desc.sophieX, y: desc.sophieY, left: true}

	g.initStageEnemies(desc)
	g.initStageGizmos(desc)
	g.initStageBoss(desc)

	worldHPx := stageHeightPx(desc)
	g.camX = clampCameraX(sx, int16(desc.widthTiles<<3))
	g.maxCamY = max(worldHPx-chibiten.ScreenHeight, 0)
	g.camY = clampCameraY(sy, worldHPx)
}

// updateParticles ticks active particles at half-rate sub-motion using swap-remove
// so Update and Draw iterate only over live particles instead of all maxParticles slots.
func (g *chibiTenshiGame) updateParticles() {
	if !g.hasParticles {
		return
	}
	step := (g.frame & 1) == 0
	i := uint8(0)
	for i < g.partCount {
		p := &g.particles[i]
		if p.life <= 1 {
			g.partCount--
			if i < g.partCount {
				g.particles[i] = g.particles[g.partCount]
			}
			g.particles[g.partCount].life = 0
			continue
		}
		p.life--
		if step {
			p.x += int16(p.vx)
			p.y += int16(p.vy)
		}
		i++
	}
	g.hasParticles = g.partCount > 0
}

// triggerPlayerDeath starts the 48-frame life-loss tumble and clears active combat state.
func (g *chibiTenshiGame) triggerPlayerDeath(px, py int16) {
	g.deathTimer = 48
	g.invulnTimer = 90
	g.scratchTimer = 0
	g.lungeTimer = 0
	g.haloThrowAnim = 0
	g.halo.active = false
	g.seraph.active = false
	g.fluttering = false
	g.jumpCutAllowed = false
	paprikaBody.VX = 0
	paprikaBody.VY = knockbackVY
	paprikaBody.Grounded = false
	if g.carriedBall >= 0 {
		g.dropBall(px, py-8, 0, -6, 30, false)
	}
}

// damagePlayer applies 1 Heart of damage, knockback, and invulnerability frames.
func (g *chibiTenshiGame) damagePlayer(fromX int16) {
	if g.invulnTimer > 0 || g.lungeTimer > 0 || g.deathTimer > 0 || g.chimeCollected {
		return
	}
	if g.hp > 0 {
		g.hp--
	}
	g.hurtLockTimer = 16
	g.invulnTimer = 90
	playSFX(sfxPlayerHurt)

	px := int16(paprikaBody.X >> physics.SubShift9)
	py := int16(paprikaBody.Y >> physics.SubShift9)
	if px < fromX {
		paprikaBody.VX = -knockbackVX
	} else {
		paprikaBody.VX = knockbackVX
	}
	paprikaBody.VY = knockbackVY
	paprikaBody.Grounded = false
	g.coyoteTimer = 0
	g.fluttering = false
	g.jumpCutAllowed = false

	g.spawnParticle(px-6, py-10, -1, -1, 18, partSparkle)
	g.spawnParticle(px+6, py-10, 1, -1, 18, partSparkle)

	if g.hp == 0 {
		g.triggerPlayerDeath(px, py)
	}
}

// collectStarTreat records a Star Treat pickup, awards +100 score, and checks the 50-star 1-UP loop.
// Returns true when an extra life 1-UP fanfare was triggered.
func (g *chibiTenshiGame) collectStarTreat(isDrop bool) bool {
	if !isDrop {
		g.stageStars++
	}
	g.lifeStarCounter++
	g.addScore(100)
	if g.lifeStarCounter >= 50 {
		g.lifeStarCounter -= 50
		if g.lives < maxLives {
			g.lives++
		}
		playSFX(sfxReunion)
		px := int16(paprikaBody.X >> physics.SubShift9)
		py := int16(paprikaBody.Y >> physics.SubShift9)
		g.spawnParticle(px, py-24, 0, -1, 32, partHeart)
		g.spawnParticle(px-10, py-18, -1, -1, 24, partSparkle)
		g.spawnParticle(px+10, py-18, 1, -1, 24, partSparkle)
		return true
	}
	return false
}

// moveAndCollideStage resolves Paprika's physics body directly against a multi-height
// (32-row or 48-row) ROM stage map without invoking 68000 32-bit multiplies or redundant subpixel shifts.
func moveAndCollideStage(b *physics.Body, m *tilemap.Map, curX, curY int16) (int16, int16) {
	if m == nil {
		b.Integrate()
		return int16(b.X >> physics.SubShift9), int16(b.Y >> physics.SubShift9)
	}

	nextX := b.X + int32(b.VX)
	nextXpx := int16(nextX >> physics.SubShift9)
	if b.VX > 0 {
		right := int16(b.HitBox.Right)
		rightPx := nextXpx + right
		if nextXpx != curX {
			topPx := curY - int16(b.HitBox.Top) + 1
			botPx := curY + int16(b.HitBox.Bottom)
			if stageProbeWall(m, rightPx, topPx, botPx) {
				tileLeft := (rightPx >> 3) << 3
				nextXpx = tileLeft - right
				nextX = int32(nextXpx) << physics.SubShift9
				b.VX = 0
			}
		}
	} else if b.VX < 0 {
		left := int16(b.HitBox.Left)
		leftPx := nextXpx - left
		if nextXpx != curX {
			topPx := curY - int16(b.HitBox.Top) + 1
			botPx := curY + int16(b.HitBox.Bottom)
			if stageProbeWall(m, leftPx, topPx, botPx) {
				tileRight := ((leftPx >> 3) + 1) << 3
				nextXpx = tileRight + left
				nextX = int32(nextXpx) << physics.SubShift9
				b.VX = 0
			}
		}
	}
	b.X = nextX

	nextY := b.Y + int32(b.VY)
	nextYpx := int16(nextY >> physics.SubShift9)
	leftEdge := nextXpx - int16(b.HitBox.Left) + 1
	rightEdge := nextXpx + int16(b.HitBox.Right) - 1
	b.Grounded = false
	if b.VY >= 0 {
		bot := int16(b.HitBox.Bottom)
		curFeet := curY + bot
		newFeet := nextYpx + bot
		if curFeet == newFeet && (curFeet&7) == 0 {
			ty := curFeet >> 3
			maxRows := int16(m.HeightTiles)
			if maxRows == 0 {
				maxRows = 32
			}
			if ty >= 0 && ty < maxRows {
				txL := max(leftEdge>>3, 0)
				txR := min(rightEdge>>3, int16(m.WidthTiles)-1)
				for tx := txL; tx <= txR; tx++ {
					a := stageAttrAtTile(m, tx, ty)
					if a == tilemap.AttrSolid || a == tilemap.AttrOneWay {
						b.Y = int32(curY) << physics.SubShift9
						b.VY = 0
						b.Grounded = true
						return nextXpx, curY
					}
				}
			}
		} else if (curFeet&7) == 0 || (curFeet>>3) != (newFeet>>3) {
			dist := max(newFeet-curFeet, 1)
			txL := max(leftEdge>>3, 0)
			txR := min(rightEdge>>3, int16(m.WidthTiles)-1)
			bestFY := newFeet + 1
			found := false
			for tx := txL; tx <= txR; tx++ {
				if fy, ok := stageProbeFloor(m, tx<<3, curFeet, dist, true); ok && fy <= newFeet && fy < bestFY {
					bestFY = fy
					found = true
				}
			}
			if found {
				nextYpx = bestFY - bot
				b.Y = int32(nextYpx) << physics.SubShift9
				b.VY = 0
				b.Grounded = true
				return nextXpx, nextYpx
			}
		}
	} else {
		top := int16(b.HitBox.Top)
		curHead := curY - top
		headPx := nextYpx - top
		if headPx < 0 {
			nextYpx = top
			b.Y = int32(nextYpx) << physics.SubShift9
			b.VY = 0
			return nextXpx, nextYpx
		}
		if (curHead >> 3) != (headPx >> 3) {
			startRow := (curHead >> 3) - 1
			endRow := headPx >> 3
			for row := startRow; row >= endRow; row-- {
				if stageProbeCeiling(m, leftEdge, rightEdge, row<<3) {
					tileBot := (row + 1) << 3
					nextYpx = tileBot + top
					b.Y = int32(nextYpx) << physics.SubShift9
					b.VY = 0
					return nextXpx, nextYpx
				}
			}
		}
	}
	b.Y = nextY
	return nextXpx, nextYpx
}

func (g *chibiTenshiGame) emitFlutterFX(px, py int16) {
	if (g.frame & 15) == 0 {
		playSFX(sfxFlutter)
	}
	if (g.frame & 7) == 0 {
		vx := int8(-1)
		if (g.frame & 8) != 0 {
			vx = 1
		}
		g.spawnParticle(px, py-6, vx, 1, 24, partFeather)
	}
}

func (g *chibiTenshiGame) updateDeathTumble(desc *stageDesc) {
	g.deathTimer--
	paprikaBody.ApplyGravity(gravityNormal, maxFallSpeed)
	paprikaBody.Y += int32(paprikaBody.VY)
	maxY := int32(stageHeightPx(desc)+36) << physics.SubShift9
	if paprikaBody.Y > maxY {
		paprikaBody.Y = maxY
	}
	g.updateParticles()
	if g.deathTimer == 0 {
		if g.lives > 1 {
			wasBoss := g.bossActive || g.arenaLocked
			g.lives--
			g.resetStage(g.stageIdx, g.checkpointReached)
			if wasBoss {
				playSong(desc.songID)
			}
		} else {
			g.lives = 0
			g.recordProgressSave()
			director.Go(modeGameOver, scene.FadeOut(2))
		}
	}
}

func (g *chibiTenshiGame) updateChimeFanfare(desc *stageDesc) {
	if g.chimeTimer > 0 {
		g.chimeTimer--
	}
	g.updateParticles()
	px := int16(paprikaBody.X >> physics.SubShift9)
	footY := int16(paprikaBody.Y>>physics.SubShift9) + 8
	if g.shoyu.heartTick > 0 {
		g.shoyu.heartTick--
	}
	if g.sophie.heartTick > 0 {
		g.sophie.heartTick--
	}
	if g.shoyu.cheerTick > 0 {
		g.shoyu.cheerTick--
	}
	if g.sophie.cheerTick > 0 {
		g.sophie.cheerTick--
	}
	if (g.frame & 15) == 0 {
		kind := partSparkle
		if (g.frame & 16) != 0 {
			kind = partHeart
		}
		g.spawnParticle(px-12+int16((g.frame>>2)&31), footY-28, 0, -1, 24, kind)
	}
	if g.chimeTimer == 0 && !director.Transitioning() {
		g.clearHeartBonus = uint16(g.hp) * 250
		g.stageClearedAllStars = g.stageStars >= desc.starQuota
		if g.stageClearedAllStars {
			g.clearStarBonus = 500
		} else {
			g.clearStarBonus = 0
		}
		g.addScore(uint32(g.clearHeartBonus) + uint32(g.clearStarBonus))
		g.recordStageClearSave()
		director.Go(modeStageClear, scene.FadeOut(2))
	}
}

func (g *chibiTenshiGame) solidBoxOverlap(m *tilemap.Map, x0, y0, x1, y1 int16) bool {
	colL := x0 >> 3
	colR := x1 >> 3
	rowT := y0 >> 3
	rowB := y1 >> 3
	for row := rowT; row <= rowB; row++ {
		for col := colL; col <= colR; col++ {
			if stageAttrAtTile(m, col, row) == tilemap.AttrSolid {
				return true
			}
		}
	}
	return false
}

// tryTransformForm handles BtnC form swaps with full ceiling, wall, gate, and world-bound checks.
// Returns true if a transformation succeeded (consuming the rest of the frame with hitstop).
func (g *chibiTenshiGame) tryTransformForm(m *tilemap.Map, cat bool, px, py, minXpx, maxXpx int16) bool {
	if cat {
		if g.solidBoxOverlap(m, px-girlHalfW, py-girlTop, px+girlHalfW-1, py-catTop-1) {
			playSFX(sfxTunnelDeny)
			g.blockedSwapTimer = 12
			g.spawnParticle(px, py-18, 0, -1, 14, partSparkle)
			return false
		}
		g.setForm(formCatGirl)
		g.scratchTimer = 0
		g.lungeTimer = 0
		if g.carriedBall >= 0 {
			// Keep the paper ball in her human mouth briefly, then drop it with a "WOAH!" face!
			g.woahTimer = 42
		}
		g.transformTimer = transformFrames
		g.hitstop = 4
		playSFX(sfxTransform)
		g.spawnParticle(px-6, py-14, -1, -1, 20, partSparkle)
		g.spawnParticle(px+6, py-14, 1, -1, 20, partSparkle)
		return true
	}

	leftCol := (px - catHalfW) >> 3
	rightCol := (px + catHalfW - 1) >> 3
	rowTop := (py - catTop) >> 3
	rowBot := (py + catBottom - 1) >> 3
	leftSolid := false
	rightSolid := false
	for r := rowTop; r <= rowBot; r++ {
		if stageAttrAtTile(m, leftCol, r) == tilemap.AttrSolid {
			leftSolid = true
		}
		if stageAttrAtTile(m, rightCol, r) == tilemap.AttrSolid {
			rightSolid = true
		}
	}

	newPX := px
	if leftSolid && rightSolid {
		playSFX(sfxTunnelDeny)
		g.blockedSwapTimer = 12
		g.spawnParticle(px, py-18, 0, -1, 14, partSparkle)
		return false
	}
	if leftSolid {
		newPX = ((leftCol + 1) << 3) + catHalfW
	} else if rightSolid {
		newPX = (rightCol << 3) - catHalfW
	}
	if newPX < minXpx {
		newPX = minXpx
	} else if newPX > maxXpx {
		newPX = maxXpx
	}

	// Re-validate the entire candidate Pure Cat box against solid tiles and closed Slumber Gates.
	if g.solidBoxOverlap(m, newPX-catHalfW, py-catTop, newPX+catHalfW-1, py+catBottom-1) || g.boxHitsClosedGate(newPX-catHalfW, py-catTop, newPX+catHalfW, py+catBottom) {
		playSFX(sfxTunnelDeny)
		g.blockedSwapTimer = 12
		g.spawnParticle(px, py-18, 0, -1, 14, partSparkle)
		return false
	}

	if newPX != px {
		paprikaBody.X = int32(newPX) << physics.SubShift9
	}
	g.setForm(formPureCat)
	g.woahTimer = 0
	g.haloThrowAnim = 0
	g.transformTimer = transformFrames
	g.hitstop = 4
	playSFX(sfxTransform)
	g.spawnParticle(newPX-6, py-14, -1, -1, 20, partSparkle)
	g.spawnParticle(newPX+6, py-14, 1, -1, 20, partSparkle)
	return true
}

func (g *chibiTenshiGame) updatePlayerHorizontal(cat bool, held input.Button) {
	moveSpeed := walkSpeedGirl
	if cat {
		moveSpeed = walkSpeedCat
	}
	if g.hurtLockTimer > 0 {
		g.hurtLockTimer--
		g.moving = false
	} else {
		g.moving = false
		if (held & input.BtnLeft) != 0 {
			paprikaBody.VX = -moveSpeed
			g.facingLeft = true
			g.moving = true
		} else if (held & input.BtnRight) != 0 {
			paprikaBody.VX = moveSpeed
			g.facingLeft = false
			g.moving = true
		} else {
			paprikaBody.VX = 0
		}
		if g.boss.active && g.boss.windDir != 0 {
			if g.boss.windDir > 0 {
				paprikaBody.VX += windGustDeltaVX
			} else {
				paprikaBody.VX -= windGustDeltaVX
			}
		}
	}
	if g.moving && paprikaBody.Grounded {
		g.trotTick++
		if g.trotTick >= 32 {
			g.trotTick = 0
		}
	}
}

func (g *chibiTenshiGame) updateJumpAndGlide(cat bool, px, py int16, held input.Button) (inUpdraft, skipGravity bool) {
	if paprikaBody.Grounded {
		g.coyoteTimer = 6
		g.jumpCutAllowed = false
	} else if g.coyoteTimer > 0 {
		g.coyoteTimer--
	}
	btnAHeld := (held & input.BtnA) != 0
	if btnAHeld && input.JustPressed(0, input.BtnA) {
		g.jumpBufTimer = 6
	} else if g.jumpBufTimer > 0 {
		g.jumpBufTimer--
	}

	g.fluttering = false
	if g.hasUpdrafts {
		inUpdraft = g.isPlayerInUpdraft()
	}

	if g.jumpBufTimer > 0 && g.coyoteTimer > 0 {
		if cat {
			paprikaBody.VY = jumpVelCat
		} else {
			paprikaBody.VY = jumpVelGirl
		}
		paprikaBody.Grounded = false
		g.jumpCutAllowed = true
		g.coyoteTimer = 0
		g.jumpBufTimer = 0
		playSFX(sfxJump)
		g.spawnParticle(px-8, py-4, -1, 1, 22, partFeather)
		g.spawnParticle(px+6, py-4, 1, 1, 22, partFeather)
	} else if inUpdraft && btnAHeld {
		g.jumpCutAllowed = false
		paprikaBody.Grounded = false
		skipGravity = true
		if cat {
			if paprikaBody.VY > updraftCapCat {
				paprikaBody.VY = max(paprikaBody.VY-updraftStepCat, updraftCapCat)
			} else {
				paprikaBody.VY += updraftStepCat
			}
		} else {
			g.fluttering = true
			if paprikaBody.VY > updraftCapGirl {
				paprikaBody.VY = max(paprikaBody.VY-updraftStepGirl, updraftCapGirl)
			} else {
				paprikaBody.VY += updraftStepCat
			}
			g.emitFlutterFX(px, py)
		}
	} else if g.jumpCutAllowed && !paprikaBody.Grounded && !btnAHeld && paprikaBody.VY < jumpCutVel {
		paprikaBody.VY = jumpCutVel
		g.jumpCutAllowed = false
	} else if !cat && !paprikaBody.Grounded && btnAHeld && paprikaBody.VY > 0 {
		g.fluttering = true
		g.jumpCutAllowed = false
		skipGravity = true
		paprikaBody.VY = angelGlideFallVY
		g.emitFlutterFX(px, py)
	}

	// Angel Form horizontal air cruise while hover-gliding or riding updrafts.
	if !cat && g.fluttering && g.hurtLockTimer == 0 {
		glideSpeed := angelGlideSpeed
		if (g.save.upgrades & upgSeraphWave) != 0 {
			glideSpeed += seraphGlideBonus
		}
		if (held & input.BtnRight) != 0 {
			paprikaBody.VX = glideSpeed
			if g.boss.active && g.boss.windDir != 0 {
				if g.boss.windDir > 0 {
					paprikaBody.VX += windGustDeltaVX
				} else {
					paprikaBody.VX -= windGustDeltaVX
				}
			}
		} else if (held & input.BtnLeft) != 0 {
			paprikaBody.VX = -glideSpeed
			if g.boss.active && g.boss.windDir != 0 {
				if g.boss.windDir > 0 {
					paprikaBody.VX += windGustDeltaVX
				} else {
					paprikaBody.VX -= windGustDeltaVX
				}
			}
		}
	}
	return inUpdraft, skipGravity
}

func (g *chibiTenshiGame) handlePitRecovery(m *tilemap.Map, px, py, minXpx int16) (int16, int16) {
	if g.invulnTimer == 0 && !g.chimeCollected && g.deathTimer == 0 {
		if g.hp > 0 {
			g.hp--
		}
		if g.hp == 0 {
			playSFX(sfxPlayerHurt)
			g.spawnParticle(px-6, py-10, -1, -1, 18, partSparkle)
			g.spawnParticle(px+6, py-10, 1, -1, 18, partSparkle)
			g.triggerPlayerDeath(px, py)
		}
	}
	if g.deathTimer == 0 {
		respawnX := max(g.safeX, minXpx)
		respawnY := g.safeY
		// Raise slightly above safe ground only when ceiling clearance above the lifted box is clear.
		liftY := max(g.safeY-12, int16(paprikaBody.HitBox.Top))
		if !g.solidBoxOverlap(m, respawnX-int16(paprikaBody.HitBox.Left)+1, liftY-int16(paprikaBody.HitBox.Top), respawnX+int16(paprikaBody.HitBox.Right)-1, g.safeY-int16(paprikaBody.HitBox.Top)) {
			respawnY = liftY
		}
		paprikaBody.X = int32(respawnX) << physics.SubShift9
		paprikaBody.Y = int32(respawnY) << physics.SubShift9
		paprikaBody.VX = 0
		paprikaBody.VY = knockbackVY
		paprikaBody.Grounded = false
		g.coyoteTimer = 0
		g.hurtLockTimer = 0
		g.lungeTimer = 0
		g.scratchTimer = 0
		g.fluttering = false
		g.jumpCutAllowed = false
		if g.invulnTimer < 60 {
			g.invulnTimer = 60
		}
		px = respawnX
		py = respawnY
		playSFX(sfxFlutter)
		g.spawnParticle(px-8, py-6, -1, -1, 22, partSparkle)
		g.spawnParticle(px+8, py-6, 1, -1, 22, partSparkle)
		g.spawnParticle(px-4, py, -1, 1, 20, partFeather)
		g.spawnParticle(px+4, py, 1, 1, 20, partFeather)
	}
	return px, py
}

// updatePlay drives one 60 Hz frame of active stage gameplay.
func (g *chibiTenshiGame) updatePlay() {
	desc := g.activeStageDesc()
	m := g.activeStageMap()
	held := input.PadState(0)

	// Pause toggle (blocked during death tumble, Star Chime clear fanfare, cutscenes, or transitions).
	if !g.paused && g.deathTimer == 0 && !g.chimeCollected && !g.cutscene.active && !director.Transitioning() &&
		(held&input.BtnStart) != 0 && input.JustPressed(0, input.BtnStart) {
		g.paused = true
		pauseAudio(true)
		g.pauseCursor = 0
		g.recordProgressSave()
		return
	}
	if g.paused {
		g.updatePauseMenu()
		return
	}

	// In-stage dialogue overlay (boss banter or NPC talk) freezes gameplay except sparkles/hearts.
	if g.cutscene.active && g.cutscene.inStage {
		g.updateBossBanter()
		g.updateParticles()
		return
	}

	if g.deathTimer > 0 {
		g.updateDeathTumble(desc)
		return
	}

	if g.chimeCollected {
		g.updateChimeFanfare(desc)
		return
	}

	if g.hitstop > 0 {
		g.hitstop--
		return
	}

	g.modeTimer++

	// Tick player timers.
	if g.transformTimer > 0 {
		g.transformTimer--
	}
	if g.blockedSwapTimer > 0 {
		g.blockedSwapTimer--
	}
	if g.invulnTimer > 0 {
		g.invulnTimer--
	}
	if g.scratchTimer > 0 {
		g.scratchTimer--
	}
	if g.lungeTimer > 0 {
		g.lungeTimer--
	}
	if g.haloThrowAnim > 0 {
		g.haloThrowAnim--
	}
	if g.happyTimer > 0 {
		g.happyTimer--
	}
	if g.abilityBannerTimer > 0 {
		g.abilityBannerTimer--
	}

	cat := g.form == formPureCat
	px := int16(paprikaBody.X >> physics.SubShift9)
	py := int16(paprikaBody.Y >> physics.SubShift9)
	worldPx := int16(desc.widthTiles << 3)
	worldHPx := stageHeightPx(desc)
	pitY := worldHPx - 16
	minXpx := int16(12)
	if g.arenaLocked && g.arenaSealX+12 > minXpx {
		minXpx = g.arenaSealX + 12
	}
	maxXpx := worldPx - 12

	// Smooth boss intro pan: lock player input while letting gravity settle Paprika onto the arena floor.
	if g.bossIntroTimer > 0 {
		paprikaBody.VX = 0
		g.moving = false
		g.fluttering = false
		paprikaBody.ApplyGravity(gravityNormal, maxFallSpeed)
		px, py = moveAndCollideStage(&paprikaBody, m, px, py)
		if px < minXpx {
			paprikaBody.X = int32(minXpx) << physics.SubShift9
			paprikaBody.VX = 0
			px = minXpx
		} else if px >= maxXpx {
			maxXFixed := int32(maxXpx) << physics.SubShift9
			if paprikaBody.X > maxXFixed {
				paprikaBody.X = maxXFixed
				paprikaBody.VX = 0
				px = maxXpx
			}
		}
		g.updateBossAndClimax(desc, px, py)
		if g.hasParticles {
			g.updateParticles()
		}
		return
	}

	// BtnC: dual-form transformation.
	if (held&input.BtnC) != 0 && g.transformTimer == 0 && input.JustPressed(0, input.BtnC) {
		if g.tryTransformForm(m, cat, px, py, minXpx, maxXpx) {
			return
		}
	}

	// "WOAH!" drop gag when transforming from Pure Cat to Cat-Girl while holding a paper ball.
	if g.woahTimer > 0 {
		g.woahTimer--
		if g.woahTimer == 22 && g.carriedBall >= 0 {
			vx := int16(6)
			dropX := px + 6
			if g.facingLeft {
				vx = -6
				dropX = px - 22
			}
			g.safeDropBall(m, px, dropX, py-14, vx, -6, 30, false, minXpx-4, worldPx-24)
			playSFX(sfxPaper)
			g.spawnParticle(px+vx, py-18, 0, -1, 18, partSparkle)
		}
	}

	g.updatePlayerHorizontal(cat, held)
	inUpdraft, skipGravity := g.updateJumpAndGlide(cat, px, py, held)

	justScratched := false
	if (held&input.BtnB) != 0 && input.JustPressed(0, input.BtnB) {
		justScratched = g.handleCombatAction(m, cat, px, py, held, minXpx-4, worldPx-24)
	}

	// Pounce Lunge horizontal dash override.
	if g.lungeTimer > 0 {
		if g.hurtLockTimer > 0 {
			g.lungeTimer = 0
		} else {
			if g.facingLeft {
				paprikaBody.VX = -lungeSpeed
			} else {
				paprikaBody.VX = lungeSpeed
			}
			if paprikaBody.VY > 0 {
				paprikaBody.VY = 0
			}
			skipGravity = true
			g.moving = true
			if (g.lungeTimer & 1) == 0 {
				sparkX := px - 10
				if g.facingLeft {
					sparkX = px + 10
				}
				g.spawnParticle(sparkX, py-6, 0, 0, 14, partSparkle)
			}
		}
	}

	if !justScratched && (g.scratchTimer > 10 || g.lungeTimer > 0) {
		g.applyClawScratch(px, py)
	}

	// Gravity and tilemap collision.
	if !skipGravity {
		grav := gravityNormal
		if inUpdraft {
			grav = gravityUpdraft
		}
		paprikaBody.ApplyGravity(grav, maxFallSpeed)
	}
	px, py = moveAndCollideStage(&paprikaBody, m, px, py)

	// Clamp X inside world bounds and active boss arena seal.
	if px < minXpx {
		paprikaBody.X = int32(minXpx) << physics.SubShift9
		paprikaBody.VX = 0
		px = minXpx
	} else if px >= maxXpx {
		maxXFixed := int32(maxXpx) << physics.SubShift9
		if paprikaBody.X > maxXFixed {
			paprikaBody.X = maxXFixed
			paprikaBody.VX = 0
			px = maxXpx
		}
	}

	// Update interactive gizmos BEFORE Slumber Gate pushout so moving platforms cannot shove Paprika into a closed gate.
	g.onMovingPlat = false
	if g.gizmoCount > 0 && !(g.arenaLocked && g.bossActive && !g.hasArenaGizmos) {
		if g.timedBellActive || (g.camX+344 >= g.gizmoMinX && g.camX-48 <= g.gizmoMaxX+48) || (px+48 >= g.gizmoMinX && px-48 <= g.gizmoMaxX+48) {
			g.updateGizmos(m, px, py)
		}
	}
	if g.onMovingPlat {
		px = int16(paprikaBody.X >> physics.SubShift9)
		py = int16(paprikaBody.Y >> physics.SubShift9)
		if px < minXpx {
			paprikaBody.X = int32(minXpx) << physics.SubShift9
			px = minXpx
		} else if px > maxXpx {
			paprikaBody.X = int32(maxXpx) << physics.SubShift9
			px = maxXpx
		}
	}

	if g.hasSlumberGates && !(g.arenaLocked && g.bossActive) && px+16 > g.gateMinX && px-16 < g.gateMaxX+16 {
		g.resolveSlumberGatesForPlayer(m, px, py, minXpx, maxXpx)
		px = int16(paprikaBody.X >> physics.SubShift9)
		py = int16(paprikaBody.Y >> physics.SubShift9)
	}

	// Hazard tile collision check (crystal thorns in Stage 4, brass gear teeth in Stage 5).
	if g.stageIdx >= 3 && g.invulnTimer == 0 && g.lungeTimer == 0 && g.deathTimer == 0 {
		hw := int16(6)
		topOff := int16(20)
		if cat {
			hw = 9
			topOff = 13
		}
		if stageAttrAtPx(m, px-hw, py+7) == tilemap.AttrHazard ||
			stageAttrAtPx(m, px+hw, py+7) == tilemap.AttrHazard ||
			stageAttrAtPx(m, px-hw, py-2) == tilemap.AttrHazard ||
			stageAttrAtPx(m, px+hw, py-2) == tilemap.AttrHazard ||
			stageAttrAtPx(m, px, py-topOff) == tilemap.AttrHazard {
			fromX := px + 1
			if g.facingLeft && paprikaBody.VX <= 0 {
				fromX = px - 1
			}
			g.damagePlayer(fromX)
		}
	}

	// Safe ground spot tracking (every 8 frames on odd frame 5 when solidly grounded off moving platforms with Cat-Girl headroom).
	if paprikaBody.Grounded && !g.onMovingPlat && (g.frame&7) == 5 {
		aL := stageAttrAtPx(m, px-6, py+9)
		aR := stageAttrAtPx(m, px+6, py+9)
		if (aL == tilemap.AttrSolid || aL == tilemap.AttrOneWay) &&
			(aR == tilemap.AttrSolid || aR == tilemap.AttrOneWay) &&
			!g.solidBoxOverlap(m, px-8, py-24, px+7, py-17) {
			g.safeX = px
			g.safeY = py
		}
	}

	// Pit recovery (py > pitY).
	if py > pitY {
		px, py = g.handlePitRecovery(m, px, py, minXpx)
	}
	footY := py + 8

	// Update Seraph Crescent BEFORE Halo Boomerang so Upgrade 4's 3-DMG super-reflect takes priority.
	if g.seraph.active {
		g.updateSeraphWave(m)
	}
	if g.halo.active {
		g.updateHalo(m, px, py)
	}

	// Update enemies, projectiles, and boss / climax encounter.
	if !(g.arenaLocked && g.bossActive) {
		g.updateEnemies(m, px, py)
	}
	if g.hasProjs {
		g.updateProjectiles(m, px, py)
	}
	if g.arenaLocked {
		g.updateBossAndClimax(desc, px, py)
	}

	// Update paper balls, treats, Star Chime, stationary NPCs, and particles.
	if g.hasActiveBalls || (cat && g.carriedBall < 0) {
		g.updatePlayerBalls(m, desc, cat, px, py, footY, worldPx)
	}
	if !(g.arenaLocked && g.bossActive) {
		g.updatePlayerTreats(px, py)
	}
	if g.chimeSpawned && !g.chimeCollected {
		g.checkStarChimePickup(px, py, footY)
	}
	if (g.shoyu.x >= 0 && (abs16(px-g.shoyu.x) <= 96 || g.shoyu.heartTick > 0 || g.shoyu.cheerTick > 0)) ||
		(g.sophie.x >= 0 && (abs16(px-g.sophie.x) <= 96 || g.sophie.heartTick > 0 || g.sophie.cheerTick > 0)) ||
		g.nearNpc != 0 {
		g.updateCompanions(desc, px, footY, held)
	}
	if g.hasParticles {
		g.updateParticles()
	}

	// Arena lock trigger check before camera update so the camera locks cleanly on the same frame.
	if !g.arenaLocked && px >= 0 && uint16(px>>3) >= desc.arenaLockCol {
		g.triggerArenaLock(desc)
	}

	// Camera update: locked horizontally during boss/climax arenas (after intro pan finishes), smooth 2D vertical follow.
	if g.bossIntroTimer == 0 {
		if g.arenaLocked {
			g.camX = int16(desc.arenaStartCol << 3)
		} else {
			g.camX = clampCameraX(px, worldPx)
		}
		g.updateCameraY(py, worldHPx)
	}
}
