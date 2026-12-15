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

// updateQueenHoneybell drives Stage 2 Boss Queen Honeybell (7 HP, 2 phases).
// Cycles through 3 aerial windmill patterns:
//   - 0: Honeycomb Shield Hover (shielded orbit + aimed reflectable nectar orbs)
//   - 1: Windmill Gale & Updrafts (arena wind + sweeping low pollen & mid nectar waves)
//   - 2: Royal Dive-Sting & Dizzy Recovery (reticle-locked diagonal dive + floor stun)
func (g *chibiTenshiGame) updateQueenHoneybell(desc *stageDesc, px, py int16) {
	b := &g.boss
	floorY := bossFloorY(desc)
	minX := g.arenaSealX + 40
	maxX := g.arenaSealX + 280
	fPhase := uint8(g.frame & 3)

	if b.timer > 0 {
		b.timer--
	}

	switch b.state {
	case bStateIdle:
		b.frameIdx = honeybellFrameHover0 + uint8((g.frame>>3)&3)
		return

	case bStateStunned:
		b.shieldUp = false
		b.windDir = 0
		b.reticleTimer = 0
		b.vx = 0
		b.vy = 0
		b.y = moveToward16(b.y, floorY, 4)
		b.frameIdx = honeybellFrameDizzy0 + uint8((g.frame>>3)&1)
		if (b.timer & 15) == 0 {
			g.spawnParticle(b.x, b.y-46, 0, -1, 16, partStunStar)
		}
		if b.timer == 0 {
			b.attackIdx++
			if b.attackIdx > 2 {
				b.attackIdx = 0
			}
			b.subStep = 0
			b.state = bStateTelegraph
			switch b.attackIdx {
			case 0:
				b.shieldUp = true
				b.timer = 28
			case 1:
				b.shieldUp = false
				b.timer = 30
			default:
				b.shieldUp = false
				b.timer = 52
			}
		}
		return

	case bStateTransition:
		b.shieldUp = false
		b.windDir = 0
		b.reticleTimer = 0
		b.vx = 0
		b.vy = 0
		b.x = moveToward16(b.x, g.arenaSealX+160, 4)
		b.y = moveToward16(b.y, floorY-88, 3)
		b.frameIdx = honeybellFrameGuard0 + uint8((b.timer>>2)&1)
		if (b.timer & 7) == 0 {
			g.spawnParticle(b.x-16, b.y-28, -1, -1, 18, partSparkle)
			g.spawnParticle(b.x+16, b.y-28, 1, -1, 18, partSparkle)
		}
		if b.timer == 0 {
			b.attackIdx = 0
			b.subStep = 0
			b.shieldUp = true
			b.state = bStateTelegraph
			b.timer = 28
		}
		return

	case bStateDefeat:
		b.shieldUp = false
		b.windDir = 0
		b.reticleTimer = 0
		b.vx = 0
		b.vy = 0
		b.frameIdx = honeybellFrameDefeat
		if b.timer > 56 {
			b.y = moveToward16(b.y, floorY-64, 2)
			if (b.timer & 7) == 0 {
				g.spawnParticle(b.x, b.y-36, 0, -1, 18, partHeart)
			}
		} else {
			b.x += 2
			b.y -= 2
			if (b.timer & 7) == 0 {
				g.spawnParticle(b.x, b.y-20, -1, 0, 16, partSparkle)
			}
		}
		if b.timer == 0 {
			b.active = false
			b.defeated = true
			g.bossActive = false
			g.spawnStarChime(desc.chimeX, desc.chimeY)
		}
		return
	}

	switch b.attackIdx {
	case 0:
		g.updateHoneybellShieldHover(floorY, minX, maxX, px, py, fPhase)
	case 1:
		g.updateHoneybellWindmillGale(floorY, px)
	default:
		g.updateHoneybellRoyalDive(floorY, minX, maxX, px, fPhase)
	}
}

// updateHoneybellShieldHover runs Pattern 0: Honeycomb Shield Hover.
// Orbits overhead at floorY-88 with b.shieldUp = true and smooth sine16 sway
// (Phase 2: faster figure-8 swoop), firing aimed reflectable golden nectar orbs.
func (g *chibiTenshiGame) updateHoneybellShieldHover(floorY, minX, maxX, px, py int16, fPhase uint8) {
	b := &g.boss
	hoverY := floorY - 88

	switch b.state {
	case bStateTelegraph:
		b.windDir = 0
		b.reticleTimer = 0
		b.shieldUp = true
		b.facingLeft = px < b.x
		b.x = clampBossX(b.x, minX, maxX)
		b.y = moveToward16(b.y, hoverY, 3)
		b.frameIdx = honeybellFrameGuard0 + uint8((b.timer>>2)&1)
		if (b.timer & 7) == 0 {
			g.spawnParticle(b.x, b.y-24, 0, -1, 14, partSparkle)
		}
		if b.timer == 0 {
			b.subStep = 0
			b.state = bStateActive
			if b.phase == 1 {
				b.timer = 72
				b.vx = 6
			} else {
				b.timer = 84
				b.vx = 10
			}
			if b.facingLeft {
				b.vx = -b.vx
			}
			playSFX(sfxFlutter)
		}

	case bStateActive:
		b.x += stepQuarterPx(b.vx, fPhase)
		if b.phase == 1 {
			b.bounceArenaWalls(minX, maxX, 6)
			b.y = hoverY + (sine16[(g.frame>>2)&15] >> 1)
		} else {
			b.bounceArenaWalls(minX, maxX, 10)
			b.y = hoverY + sine16[(g.frame>>1)&15]
		}
		b.facingLeft = px < b.x
		if b.shieldUp {
			b.frameIdx = honeybellFrameGuard0 + uint8((g.frame>>3)&1)
		} else {
			b.frameIdx = honeybellFrameHover0 + uint8((g.frame>>3)&3)
		}

		if b.phase == 1 {
			if b.timer == 36 {
				g.fireHoneybellNectarOrb(px, py-10)
			}
		} else {
			if b.timer == 56 || b.timer == 26 {
				g.fireHoneybellNectarOrb(px, py-10)
			}
		}

		if b.timer == 0 {
			b.vx = 0
			b.vy = 0
			b.state = bStateRecover
			if b.phase == 1 {
				b.timer = 26
			} else {
				b.timer = 20
			}
		}

	case bStateRecover:
		b.y = hoverY + bobTable[(g.frame>>3)&7]
		b.frameIdx = honeybellFrameHover0 + uint8((g.frame>>3)&3)
		if b.timer == 0 {
			b.shieldUp = false
			b.attackIdx = 1
			b.subStep = 0
			b.state = bStateTelegraph
			b.timer = 30
		}
	}
}

// updateHoneybellWindmillGale runs Pattern 1: Windmill Gale & Updrafts.
// Moves to the opposite arena side at floorY-68, telegraphs for 30 frames, then
// activates b.windDir and any arena gizmoWindUpdraft while releasing sweeping
// low pollen bubbles and mid reflectable nectar orbs.
func (g *chibiTenshiGame) updateHoneybellWindmillGale(floorY, px int16) {
	b := &g.boss
	galeY := floorY - 68

	switch b.state {
	case bStateTelegraph:
		b.shieldUp = false
		b.windDir = 0
		b.reticleTimer = 0
		if b.subStep == 0 {
			if px < g.arenaSealX+160 {
				b.targetX = g.arenaSealX + 264
				b.facingLeft = true
			} else {
				b.targetX = g.arenaSealX + 56
				b.facingLeft = false
			}
			b.subStep = 1
		}
		b.x = moveToward16(b.x, b.targetX, 6)
		b.y = moveToward16(b.y, galeY, 4)
		b.frameIdx = honeybellFrameGust0 + uint8((b.timer>>2)&1)
		if (b.timer & 7) == 0 {
			g.spawnParticle(b.x, b.y-24, 0, -1, 14, partFeather)
		}
		if b.timer == 0 {
			b.x = b.targetX
			b.y = galeY
			if b.facingLeft {
				b.windDir = -1
			} else {
				b.windDir = 1
			}
			g.activateHoneybellArenaUpdrafts()
			playSFX(sfxFlutter)
			b.state = bStateActive
			if b.phase == 1 {
				b.timer = 96
			} else {
				b.timer = 108
			}
		}

	case bStateActive:
		b.y = galeY + (sine16[(g.frame>>2)&15] >> 2)
		b.frameIdx = honeybellFrameGust0 + uint8((g.frame>>2)&1)

		offX := int16(24)
		lowVX := int16(7)
		midVX := int16(8)
		partVX := int8(2)
		if b.windDir < 0 {
			offX = -24
			lowVX = -7
			midVX = -8
			partVX = -2
		}

		if (b.timer & 15) == 0 {
			g.spawnParticle(b.x+offX, b.y-20, partVX, 0, 18, partFeather)
		}

		if b.phase == 1 {
			switch b.timer {
			case 76, 24:
				g.spawnProjectile(projSleepBubble, b.x+offX, floorY-20, lowVX, 0, false)
				playSFX(sfxPaper)
			case 50:
				g.spawnProjectile(projDreamOrb, b.x+offX, floorY-52, midVX, 0, true)
				playSFX(sfxHaloThrow)
			}
		} else {
			switch b.timer {
			case 90, 42:
				g.spawnProjectile(projSleepBubble, b.x+offX, floorY-20, lowVX, 0, false)
				playSFX(sfxPaper)
			case 66, 18:
				g.spawnProjectile(projDreamOrb, b.x+offX, floorY-52, midVX, 0, true)
				playSFX(sfxHaloThrow)
			}
		}

		if b.timer == 0 {
			b.windDir = 0
			b.state = bStateRecover
			if b.phase == 1 {
				b.timer = 24
			} else {
				b.timer = 18
			}
		}

	case bStateRecover:
		b.windDir = 0
		b.frameIdx = honeybellFrameHover0 + uint8((g.frame>>3)&3)
		if b.timer == 0 {
			b.attackIdx = 2
			b.subStep = 0
			b.state = bStateTelegraph
			b.timer = 52
		}
	}
}

// updateHoneybellRoyalDive runs Pattern 2: Royal Dive-Sting & Dizzy Recovery.
// Ascends to floorY-120, locks a 32-frame dive reticle on Paprika's X, then dives
// diagonally to floorY (Phase 2 inserts a quick aerial feint swoop before the
// committed dive). Impacting the floor triggers bStateStunned for a Pure Cat punish.
func (g *chibiTenshiGame) updateHoneybellRoyalDive(floorY, minX, maxX, px int16, fPhase uint8) {
	b := &g.boss
	apexY := floorY - 120

	switch b.state {
	case bStateTelegraph:
		b.shieldUp = false
		b.windDir = 0
		if b.subStep == 2 {
			// Phase 2 post-feint committed dive lock-on.
			b.y = moveToward16(b.y, apexY, 4)
			b.reticleTimer = uint8(b.timer)
			b.frameIdx = honeybellFrameDive0 + uint8((b.timer>>2)&1)
			if (b.timer & 7) == 0 {
				g.spawnParticle(b.x, b.y-24, 0, -1, 12, partSparkle)
			}
			if b.timer == 0 {
				g.launchHoneybellDive(floorY)
			}
			return
		}

		if b.timer > 32 {
			b.y = moveToward16(b.y, apexY, 5)
			b.facingLeft = px < b.x
			b.reticleTimer = 0
			b.frameIdx = honeybellFrameHover0 + uint8((g.frame>>2)&3)
		} else if b.timer == 32 {
			b.targetX = clampBossX(px, minX, maxX)
			b.reticleX = b.targetX
			b.reticleTimer = 32
			b.facingLeft = b.targetX < b.x
			playSFX(sfxBellSwitch)
		} else if b.timer > 0 {
			b.y = moveToward16(b.y, apexY, 4)
			b.reticleTimer = uint8(b.timer)
			b.frameIdx = honeybellFrameDive0 + uint8((b.timer>>2)&1)
			if (b.timer & 7) == 0 {
				g.spawnParticle(b.x, b.y-24, 0, -1, 12, partSparkle)
			}
		} else {
			b.reticleTimer = 0
			if b.phase >= 2 && b.subStep == 0 {
				// Phase 2: quick aerial feint swoop before committing to the dive.
				b.subStep = 1
				b.state = bStateActive
				b.timer = 22
				playSFX(sfxFlutter)
				return
			}
			g.launchHoneybellDive(floorY)
		}

	case bStateActive:
		if b.subStep == 1 {
			// Phase 2 feint swoop: dips partway toward targetX, then rises and re-locks.
			b.x = moveToward16(b.x, b.targetX, 4)
			if b.timer > 11 {
				b.y = moveToward16(b.y, floorY-76, 4)
			} else {
				b.y = moveToward16(b.y, apexY, 4)
			}
			b.frameIdx = honeybellFrameDive0 + uint8((g.frame>>2)&1)
			if b.timer == 0 {
				b.targetX = clampBossX(px, minX, maxX)
				b.reticleX = b.targetX
				b.reticleTimer = 20
				b.facingLeft = b.targetX < b.x
				b.subStep = 2
				b.state = bStateTelegraph
				b.timer = 20
				playSFX(sfxBellSwitch)
			}
			return
		}

		// Committed diagonal dive-sting toward (b.targetX, floorY).
		b.x = clampBossX(b.x+stepQuarterPx(b.vx, fPhase), minX, maxX)
		b.y += stepQuarterPx(b.vy, fPhase)
		b.frameIdx = honeybellFrameDive0 + uint8((g.frame>>2)&1)
		if (b.timer & 3) == 0 {
			g.spawnParticle(b.x, b.y-24, 0, -1, 12, partSparkle)
		}
		if b.y >= floorY || b.timer == 0 {
			b.y = floorY
			b.vx = 0
			b.vy = 0
			b.shakeTimer = 4
			playSFX(sfxEnemyBonk)
			g.spawnParticle(b.x-14, floorY-4, -1, -1, 16, partSparkle)
			g.spawnParticle(b.x+14, floorY-4, 1, -1, 16, partSparkle)
			b.subStep = 0
			b.state = bStateStunned
			if b.phase == 1 {
				b.timer = 66
			} else {
				b.timer = 54
			}
		}
	}
}

// launchHoneybellDive computes the diagonal dive velocity toward (b.targetX, floorY)
// without division or floating-point math.
func (g *chibiTenshiGame) launchHoneybellDive(floorY int16) {
	b := &g.boss
	b.reticleTimer = 0
	vx, vy := aimQuarterVel11(b.targetX-b.x, floorY-b.y)
	b.vx = vx + (vx >> 1)
	b.vy = vy + (vy >> 1)
	if b.vy < 14 {
		b.vy = 14
	}
	b.subStep = 3
	b.state = bStateActive
	b.timer = 48
	playSFX(sfxFlutter)
}

// fireHoneybellNectarOrb launches a reflectable golden nectar orb toward (tx, ty).
func (g *chibiTenshiGame) fireHoneybellNectarOrb(tx, ty int16) {
	ox := g.boss.x + 16
	if g.boss.facingLeft {
		ox = g.boss.x - 16
	}
	oy := g.boss.y - 22
	ovx, ovy := aimQuarterVel11(tx-ox, ty-oy)
	g.spawnProjectile(projDreamOrb, ox, oy, ovx, ovy, true)
	playSFX(sfxHaloThrow)
}

// activateHoneybellArenaUpdrafts ensures any gizmoWindUpdraft inside the sealed
// boss arena (x >= g.arenaSealX) is active and emitting upward sparkles.
func (g *chibiTenshiGame) activateHoneybellArenaUpdrafts() {
	limit := min(g.gizmoCount, maxGizmos)
	touched := false
	for i := range limit {
		z := &g.gizmos[i]
		if z.kind != gizmoWindUpdraft || z.x < g.arenaSealX {
			continue
		}
		z.active = true
		if z.rangePx < defaultUpdraftHeight {
			z.rangePx = defaultUpdraftHeight
		}
		g.spawnParticle(z.x+12, z.y-16, 0, -2, 20, partSparkle)
		touched = true
	}
	if touched {
		g.refreshGizmoCaches(g.arenaSealX)
	}
}
