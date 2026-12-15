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
	"github.com/danicat/chibiten/tilemap"
)

// dropBall releases Paprika's carried paper ball at (x, y) with quarter-pixel velocity (vx, vy).
func (g *chibiTenshiGame) dropBall(x, y, vx, vy int16, cooldown uint8, armed bool) {
	if g.carriedBall < 0 || int(g.carriedBall) >= maxBalls {
		g.carriedBall = -1
		return
	}
	b := &g.balls[g.carriedBall]
	b.carried = false
	b.consumed = false
	b.cooldown = cooldown
	b.armed = armed
	b.bounces = 0
	b.x = x
	b.y = y
	b.vx = vx
	b.vy = vy
	g.carriedBall = -1
	g.hasActiveBalls = true
	g.visBallDirty = true
}

// safeDropBall releases Paprika's carried ball without clipping it inside or past a 1-tile solid wall
// or closed Slumber Gate.
func (g *chibiTenshiGame) safeDropBall(m *tilemap.Map, px, x, y, vx, vy int16, cooldown uint8, armed bool, minBX, maxBX int16) {
	bx := x
	if bx < minBX {
		bx = minBX
	} else if bx > maxBX {
		bx = maxBX
	}
	if g.solidBoxOverlap(m, bx+1, y+1, bx+14, y+14) || g.boxHitsClosedGate(bx, y, bx+16, y+16) {
		bx = px - 8
		if bx < minBX {
			bx = minBX
		} else if bx > maxBX {
			bx = maxBX
		}
		// Rebound horizontal velocity away from an immediately blocking wall/gate.
		if vx != 0 {
			vx = -(vx >> 1)
		}
	}
	g.dropBall(bx, y, vx, vy, cooldown, armed)
}

// handleCombatAction executes BtnB: paper-ball drop/toss, Pure Cat Claw Scratch / Pounce Lunge,
// or Cat-Girl Halo Boomerang / Seraph Crescent. Returns true if applyClawScratch fired this frame.
func (g *chibiTenshiGame) handleCombatAction(m *tilemap.Map, cat bool, px, py int16, held input.Button, minBX, maxBX int16) bool {
	if g.carriedBall >= 0 {
		g.woahTimer = 0
		if !cat || (held&input.BtnDown) != 0 {
			// Gentle unarmed drop when holding Down or during Cat-Girl "WOAH!" window.
			dx := int16(6)
			if g.facingLeft {
				dx = -22
			}
			g.safeDropBall(m, px, px+dx, py-4, 0, -2, 24, false, minBX, maxBX)
		} else if g.facingLeft {
			g.safeDropBall(m, px, px-22, py-8, -10, -12, 18, true, minBX, maxBX)
		} else {
			g.safeDropBall(m, px, px+6, py-8, 10, -12, 18, true, minBX, maxBX)
		}
		playSFX(sfxPaper)
		return false
	}

	if g.hurtLockTimer > 0 {
		return false
	}

	if cat && g.scratchTimer == 0 {
		g.scratchTimer = 18
		g.scratchHitMask = 0
		g.scratchBossHit = false
		playSFX(sfxClawScratch)
		if (g.save.upgrades&upgPounceLunge) != 0 && (held&(input.BtnLeft|input.BtnRight)) != 0 {
			g.facingLeft = (held & input.BtnLeft) != 0
			g.lungeTimer = 10
			sparkX := px - 8
			if g.facingLeft {
				sparkX = px + 8
			}
			g.spawnParticle(sparkX, py-10, 0, -1, 16, partSparkle)
			g.spawnParticle(sparkX, py-2, 0, 0, 14, partSparkle)
		}
		g.applyClawScratch(px, py)
		return true
	}

	if !cat && !g.halo.active {
		twin := (g.save.upgrades & upgTwinHalo) != 0
		g.haloThrowAnim = 18
		startX := px + 10
		vx := int16(18)
		if g.facingLeft {
			startX = px - 10
			vx = -18
		}
		hover := uint8(6)
		if twin {
			hover = 18
		}
		phase := haloOut
		if stageAttrAtPx(m, startX, py-18) == tilemap.AttrSolid {
			startX = px
			phase = haloReturn
			vx = 0
		}
		g.halo = haloState{
			active:     true,
			phase:      phase,
			facingLeft: g.facingLeft,
			twinSpin:   twin,
			x:          startX,
			y:          py - 18,
			vx:         vx,
			vy:         0,
			startX:     startX,
			timer:      72,
			hoverTimer: hover,
		}
		playSFX(sfxHaloThrow)
		if (g.save.upgrades&upgSeraphWave) != 0 && !g.seraph.active {
			svx := int16(14)
			if g.facingLeft {
				svx = -14
			}
			g.seraph = seraphWave{
				active:     true,
				facingLeft: g.facingLeft,
				x:          startX,
				y:          py - 14,
				vx:         svx,
				life:       54,
			}
		}
	}
	return false
}

// updatePlayerBalls steps quarter-pixel paper ball physics, combat hits, bell rings, and Pure Cat auto-pickup.
func (g *chibiTenshiGame) updatePlayerBalls(m *tilemap.Map, desc *stageDesc, cat bool, px, py, footY, worldPx int16) {
	if !g.hasActiveBalls {
		if !cat || g.carriedBall >= 0 {
			return
		}
		useCache := !g.visBallDirty && !g.visBallOverflow && px >= g.visBallCamX-96 && px <= g.visBallCamX+416
		limit := min(g.ballCount, maxBalls)
		if useCache {
			limit = g.visBallCount
		}
		pxL := px - 16
		pxR := px + 16
		for k := range limit {
			idx := k
			if useCache {
				idx = g.visBalls[k]
			}
			b := &g.balls[idx]
			if b.consumed || b.carried || b.cooldown > 0 {
				continue
			}
			if overlap16(pxL, py-14, pxR, footY, b.x, b.y, b.x+16, b.y+16) {
				b.carried = true
				b.vx = 0
				b.vy = 0
				b.armed = false
				b.bounces = 0
				g.carriedBall = int8(idx)
				playSFX(sfxPaper)
				g.spawnParticle(b.x+4, b.y, 0, -1, 16, partSparkle)
				return
			}
		}
		return
	}

	minBX := int16(8)
	if g.arenaLocked && g.arenaSealX+8 > minBX {
		minBX = g.arenaSealX + 8
	}
	maxBX := worldPx - 24
	arenaMinX := int16(desc.arenaStartCol << 3)
	pitY := stageHeightPx(desc) - 16

	cullX := g.camX
	if !g.arenaLocked && (px < cullX || px > cullX+320) {
		cullX = px - 140
	}
	cullMinX := cullX - 48
	cullMaxX := cullX + 368
	if g.arenaLocked && g.arenaSealX > cullMinX {
		cullMinX = g.arenaSealX
	}

	phase := uint8(g.frame & 3)
	anyActive := false
	limit := min(g.ballCount, maxBalls)
	for i := range limit {
		b := &g.balls[i]
		if b.consumed {
			continue
		}
		if b.cooldown > 0 {
			b.cooldown--
			if b.cooldown > 0 {
				anyActive = true
			}
		}
		if b.carried {
			continue
		}

		if b.vx != 0 || b.vy != 0 {
			nextX := b.x + stepQuarterPx(b.vx, phase)
			if nextX < minBX {
				b.x = minBX
				b.vx = -(b.vx >> 1)
			} else if nextX > maxBX {
				b.x = maxBX
				b.vx = -(b.vx >> 1)
			} else if b.vx > 0 && stageAttrAtTile(m, (nextX+14)>>3, (b.y+8)>>3) == tilemap.AttrSolid {
				b.vx = -(b.vx >> 1)
			} else if b.vx < 0 && stageAttrAtTile(m, (nextX+2)>>3, (b.y+8)>>3) == tilemap.AttrSolid {
				b.vx = -(b.vx >> 1)
			} else {
				b.x = nextX
				if g.hasSlumberGates && b.x+16 > g.gateMinX && b.x < g.gateMaxX+16 {
					_ = g.ballHitsClosedGate(b)
				}
			}

			b.y += stepQuarterPx(b.vy, phase)
			if b.vy < 0 && stageAttrAtTile(m, (b.x+8)>>3, (b.y+2)>>3) == tilemap.AttrSolid {
				ceilRow := (b.y + 2) >> 3
				b.y = ((ceilRow + 1) << 3) - 2
				b.vy = 0
			}
			b.vy++
			if b.vy > 14 {
				b.vy = 14
			}

			footTileX := (b.x + 8) >> 3
			footTileY := (b.y + 13) >> 3
			footAttr := stageAttrAtTile(m, footTileX, footTileY)
			if b.vy > 0 && (footAttr == tilemap.AttrSolid || footAttr == tilemap.AttrOneWay) {
				b.y = (footTileY << 3) - 13
				b.vy = -(b.vy >> 1)
				if b.vy > -3 {
					b.vy = 0
				}
				if b.vx > 0 {
					b.vx = max(b.vx-2, 0)
				} else if b.vx < 0 {
					b.vx = min(b.vx+2, 0)
				}
				if b.armed {
					b.bounces++
					if b.bounces >= 3 {
						b.armed = false
					}
				}
			}

			if b.armed && g.gizmoCount > 0 && b.x+28 >= g.gizmoMinX && b.x-12 <= g.gizmoMaxX {
				if g.ringBellAt(b.x+8, b.y+8, 12) {
					b.vx = -(b.vx >> 1)
					b.vy = -6
					b.armed = false
				}
			}
			if b.armed && !b.consumed {
				_ = g.hitEnemyWithBall(b)
			}
			if b.armed && !b.consumed && g.bossActive {
				_ = g.hitBossWithBall(b)
			}

			if b.y > pitY {
				if g.arenaLocked || i >= desc.ballCount || desc.balls[i].x >= arenaMinX {
					b.consumed = true
					b.armed = false
					b.vx = 0
					b.vy = 0
					g.visBallDirty = true
				} else {
					b.x = desc.balls[i].x
					b.y = desc.balls[i].y
					b.vx = 0
					b.vy = 0
					b.armed = false
					b.bounces = 0
					b.cooldown = 18
					anyActive = true
					g.visBallDirty = true
					g.spawnParticle(b.x+4, b.y, 0, -1, 18, partSparkle)
				}
			}
			if !b.consumed && (b.vx != 0 || b.vy != 0) {
				anyActive = true
			}
		} else {
			b.armed = false
			if b.x < cullMinX || b.x > cullMaxX {
				continue
			}
		}

		// Pure Cat auto-pickup on resting/unlocked balls.
		if !b.consumed && cat && g.carriedBall < 0 && b.cooldown == 0 &&
			overlap16(px-16, py-14, px+16, footY, b.x, b.y, b.x+16, b.y+16) {
			b.carried = true
			b.vx = 0
			b.vy = 0
			b.armed = false
			b.bounces = 0
			g.carriedBall = int8(i)
			playSFX(sfxPaper)
			g.spawnParticle(b.x+4, b.y, 0, -1, 16, partSparkle)
		}
	}
	g.hasActiveBalls = anyActive
}

// rebuildNearTreats caches uncollected treats within +-160px of px to avoid
// scanning all 22..34 stage treats every 60 Hz frame on 68000.
func (g *chibiTenshiGame) rebuildNearTreats(px int16) {
	lo := px - 160
	hi := px + 160
	cnt := uint8(0)
	overflow := false
	limit := min(g.treatCount, maxTreats)
	for i := range limit {
		t := &g.treats[i]
		if t.collected || t.x < lo || t.x > hi {
			continue
		}
		if int(cnt) < len(g.nearTreats) {
			g.nearTreats[cnt] = i
			cnt++
		} else {
			overflow = true
			break
		}
	}
	g.nearTreatCount = cnt
	g.nearTreatOverflow = overflow
	g.nearTreatX = px
	g.nearTreatDirty = false
}

// collectTreatItem applies a treat pickup or Food Bowl heal at t.
func (g *chibiTenshiGame) collectTreatItem(t *starTreat) {
	t.collected = true
	if t.isFood {
		g.happyTimer = 36
		playSFX(sfxFood)
		g.spawnParticle(t.x+4, t.y, 0, -1, 22, partHeart)
		if g.hp < maxHP {
			g.hp = min(g.hp+2, maxHP)
		} else {
			g.collectStarTreat(true)
			g.collectStarTreat(true)
			g.collectStarTreat(true)
		}
		if g.shoyu.x >= 0 && abs16(t.x-g.shoyu.x) <= 160 {
			g.shoyu.heartTick = 36
		}
		if g.sophie.x >= 0 && abs16(t.x-g.sophie.x) <= 160 {
			g.sophie.heartTick = 36
		}
	} else {
		got1UP := g.collectStarTreat(t.isDrop)
		if !got1UP {
			playSFX(sfxStar)
		}
		g.spawnParticle(t.x+4, t.y+2, 0, -1, 18, partSparkle)
	}
}

// updatePlayerTreats handles Star Treat pickups and Food Bowl healing.
func (g *chibiTenshiGame) updatePlayerTreats(px, py int16) {
	if g.arenaLocked && g.bossActive {
		return
	}
	if g.nearTreatDirty || px < g.nearTreatX-128 || px > g.nearTreatX+128 {
		g.rebuildNearTreats(px)
	}
	if !g.nearTreatOverflow && g.nearTreatCount == 0 {
		return
	}

	const reach int16 = 12
	xCullLo := px - 28
	xCullHi := px + 28
	rx0 := px - reach
	rx1 := px + reach
	ry0 := py - reach
	ry1 := py + reach

	useCache := !g.nearTreatOverflow
	limit := min(g.treatCount, maxTreats)
	if useCache {
		limit = g.nearTreatCount
	}
	for k := range limit {
		idx := k
		if useCache {
			idx = g.nearTreats[k]
		}
		t := &g.treats[idx]
		if t.collected || t.x < xCullLo || t.x > xCullHi {
			continue
		}
		if overlap16(rx0, ry0, rx1, ry1, t.x, t.y, t.x+16, t.y+16) {
			g.collectTreatItem(t)
		}
	}
}

// checkStarChimePickup checks if Paprika touches a spawned Star Chime reward.
func (g *chibiTenshiGame) checkStarChimePickup(px, py, footY int16) {
	if !g.chimeSpawned || g.chimeCollected {
		return
	}
	if overlap16(px-14, py-24, px+14, footY, g.chimeX-8, g.chimeY-8, g.chimeX+16, g.chimeY+16) {
		g.chimeCollected = true
		g.chimeTimer = 75
		g.happyTimer = 75
		if g.shoyu.x >= 0 {
			g.shoyu.heartTick = 75
		}
		if g.sophie.x >= 0 {
			g.sophie.heartTick = 75
		}
		paprikaBody.VX = 0
		playSFX(sfxReunion)
		g.spawnParticle(g.chimeX, g.chimeY-8, -1, -1, 32, partSparkle)
		g.spawnParticle(g.chimeX+8, g.chimeY-8, 1, -1, 32, partSparkle)
		g.spawnParticle(g.chimeX+4, g.chimeY-14, 0, -1, 36, partHeart)
	}
}

// applyClawScratch executes Pure Cat's melee Claw Scratch / Pounce Lunge hitbox against
// loose Paper Balls, Bell Switches, enemies, and active bosses.
func (g *chibiTenshiGame) applyClawScratch(px, py int16) {
	starClaws := (g.save.upgrades & upgStarClaws) != 0
	reach := int16(32)
	dmg := uint8(1)
	canFlip := false
	if starClaws || g.lungeTimer > 0 {
		reach = 40
		dmg = 2
		canFlip = true
	}
	x1 := px
	x2 := px + reach
	bellX := px + (reach >> 1)
	if g.facingLeft {
		x1 = px - reach
		x2 = px
		bellX = px - (reach >> 1)
	}
	y1 := py - 18
	y2 := py + 10

	limit := min(g.ballCount, maxBalls)
	for i := range limit {
		b := &g.balls[i]
		if b.carried || b.consumed || b.cooldown > 0 {
			continue
		}
		if overlap16(x1, y1, x2, y2, b.x, b.y, b.x+16, b.y+16) {
			if g.facingLeft {
				b.vx = -12
			} else {
				b.vx = 12
			}
			b.vy = -8
			b.armed = true
			b.bounces = 0
			b.cooldown = 14
			g.hasActiveBalls = true
			g.visBallDirty = true
			playSFX(sfxPaper)
			g.spawnParticle(b.x+8, b.y+4, 0, -1, 14, partSparkle)
		}
	}

	if g.gizmoCount > 0 && px+64 >= g.gizmoMinX && px-64 <= g.gizmoMaxX+48 {
		g.ringBellAt(bellX, py-4, reach>>1)
	}
	g.hitEnemiesWithClaw(x1, y1, x2, y2, dmg, canFlip)
	if g.bossActive && !g.scratchBossHit {
		g.hitBossWithClaw(px, x1, y1, x2, y2, dmg)
	}
}

// updateHalo steps Cat-Girl's Halo Boomerang flight, Twin-Spin buzzsaw hover, homing return,
// enemy/boss/orb/bell interactions, paper-ball nudges, Star Treat collection, and Twin-Spin magnet.
func (g *chibiTenshiGame) updateHalo(m *tilemap.Map, px, py int16) {
	h := &g.halo
	phase := uint8(g.frame & 3)
	if h.timer > 0 {
		h.timer--
	} else {
		h.active = false
		return
	}

	maxRange := int16(104)
	if h.twinSpin {
		maxRange = 144
	}
	maxX := int16(chibiten.ScreenWidth) - 8
	if m != nil {
		maxX = int16(m.WidthTiles<<3) - 8
	}

	switch h.phase {
	case haloOut:
		h.x += stepQuarterPx(h.vx, phase)
		if abs16(h.x-h.startX) >= maxRange || h.x < 8 || h.x >= maxX || stageAttrAtPx(m, h.x, h.y) == tilemap.AttrSolid {
			h.phase = haloHover
			h.vx = 0
			h.vy = 0
			if h.twinSpin {
				h.hitMask = 0
			}
		}
	case haloHover:
		if h.twinSpin && (g.frame&3) == 0 {
			g.spawnParticle(h.x, h.y-6, 0, -1, 12, partSparkle)
		}
		if h.hoverTimer > 0 {
			h.hoverTimer--
		}
		if h.hoverTimer == 0 {
			h.phase = haloReturn
			h.hitMask = 0
			h.timer = 72
		}
	case haloReturn:
		targetY := py - 22
		if g.form == formPureCat {
			targetY = py - 12
		}
		dx := px - h.x
		dy := targetY - h.y
		ax := abs16(dx)
		ay := abs16(dy)
		if ax <= 10 && ay <= 12 {
			h.active = false
			g.spawnParticle(px, targetY-6, 0, -1, 14, partSparkle)
			return
		}
		var vx, vy int16
		if ax >= (ay << 2) {
			vx, vy = 18, 0
		} else if ay >= (ax << 2) {
			vx, vy = 0, 18
		} else if ax >= (ay << 1) {
			vx, vy = 16, 8
		} else if ay >= (ax << 1) {
			vx, vy = 8, 16
		} else {
			vx, vy = 13, 13
		}
		if dx < 0 {
			vx = -vx
		}
		if dy < 0 {
			vy = -vy
		}
		h.vx = vx
		h.vy = vy
		h.x += stepQuarterPx(vx, phase)
		h.y += stepQuarterPx(vy, phase)
	}

	g.hitEnemiesWithHalo()
	if g.bossActive {
		g.hitBossWithHalo()
	}
	if g.hasProjs {
		g.reflectProjsWithBox(h.x-12, h.y-12, h.x+12, h.y+12, false)
	}
	if (g.frame&1) == 0 && g.gizmoCount > 0 && h.x+30 >= g.gizmoMinX && h.x-30 <= g.gizmoMaxX+48 {
		g.ringBellAt(h.x, h.y, 14)
	}

	if (g.frame & 1) == 1 {
		useBallCache := !g.visBallDirty && !g.visBallOverflow && h.x >= g.visBallCamX-96 && h.x <= g.visBallCamX+416
		bLimit := min(g.ballCount, maxBalls)
		if useBallCache {
			bLimit = g.visBallCount
		}
		for k := range bLimit {
			idx := k
			if useBallCache {
				idx = g.visBalls[k]
			}
			b := &g.balls[idx]
			if b.carried || b.consumed {
				continue
			}
			if overlap16(h.x-10, h.y-10, h.x+10, h.y+10, b.x, b.y, b.x+16, b.y+16) && b.vy >= 0 {
				b.vy = -6
				g.hasActiveBalls = true
				g.visBallDirty = true
			}
		}

		if !(g.arenaLocked && g.bossActive) {
			useTreatCache := !g.visTreatDirty && !g.visTreatOverflow && h.x >= g.visTreatCamX-96 && h.x <= g.visTreatCamX+416
			tLimit := min(g.treatCount, maxTreats)
			if useTreatCache {
				tLimit = g.visTreatCount
			}
			hxLo := h.x - 36
			hxHi := h.x + 28
			for k := range tLimit {
				idx := k
				if useTreatCache {
					idx = g.visTreats[k]
				}
				t := &g.treats[idx]
				if t.collected || t.isFood || t.x < hxLo || t.x > hxHi {
					continue
				}
				dx := abs16(h.x - (t.x + 8))
				dy := abs16(h.y - (t.y + 8))
				if h.twinSpin {
					if dx <= 28 && dy <= 28 {
						nx := moveToward16(t.x, h.x-8, 4)
						ny := moveToward16(t.y, h.y-8, 4)
						if stageAttrAtPx(m, nx+8, ny+8) != tilemap.AttrSolid {
							t.x = nx
							t.y = ny
							g.visTreatDirty = true
							g.nearTreatDirty = true
						}
						if abs16(h.x-(t.x+8)) <= 14 && abs16(h.y-(t.y+8)) <= 14 {
							g.collectTreatItem(t)
						}
					}
				} else if dx <= 14 && dy <= 14 {
					g.collectTreatItem(t)
				}
			}
		}
	}
}

// updateSeraphWave steps Upgrade 4's piercing Seraph Crescent wave projectile.
func (g *chibiTenshiGame) updateSeraphWave(m *tilemap.Map) {
	s := &g.seraph
	phase := uint8(g.frame & 3)
	if s.life == 0 {
		s.active = false
		return
	}
	s.life--
	s.x += stepQuarterPx(s.vx, phase)
	maxX := int16(chibiten.ScreenWidth) - 8
	if m != nil {
		maxX = int16(m.WidthTiles<<3) - 8
	}
	if s.x < 8 || s.x >= maxX || stageAttrAtPx(m, s.x, s.y) == tilemap.AttrSolid {
		s.active = false
		g.spawnParticle(s.x, s.y, 0, -1, 14, partSparkle)
		return
	}
	g.hitEnemiesWithSeraph()
	if g.bossActive {
		g.hitBossWithSeraph()
	}
	if g.hasProjs {
		g.reflectProjsWithBox(s.x-12, s.y-12, s.x+12, s.y+12, true)
	}
	if g.gizmoCount > 0 && s.x+30 >= g.gizmoMinX && s.x-30 <= g.gizmoMaxX+48 {
		g.ringBellAt(s.x, s.y, 14)
	}
}
