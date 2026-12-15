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

// updateKingGrumblepuff drives Stage 1 Boss King Grumblepuff (6 HP, 2 phases).
// Both phases cycle cleanly through 3 distinct patterns (0 -> 1 -> 2 -> 0):
//
//	0: Storm-Cloud Bounce (single hop P1, 2 chained hops P2)
//	1: Thunder-Puff Shockwave Roll (low wall-bouncing roll; emits floor shockwave on bounce in P2)
//	2: Nectar-Storm Orb Volley (low reflectable orb P1; staggered low + high orbs P2)
func (g *chibiTenshiGame) updateKingGrumblepuff(desc *stageDesc, px int16) {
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
		b.frameIdx = uint8((g.frame >> 3) & 3)
		return

	case bStateStunned:
		b.vx = 0
		b.vy = 0
		if b.y < floorY {
			b.y = min(b.y+4, floorY)
		} else {
			b.y = floorY
		}
		b.frameIdx = grumbleFrameDefeat
		if (b.timer & 15) == 0 {
			g.spawnParticle(b.x, b.y-42, 0, -1, 16, partStunStar)
		}
		if b.timer == 0 {
			grumbleNextPattern(b)
		}
		return

	case bStateTransition:
		b.vx = 0
		b.vy = 0
		if b.y < floorY {
			b.y = min(b.y+4, floorY)
		} else {
			b.y = floorY
		}
		b.frameIdx = 4 + uint8((b.timer>>2)&1)
		if (b.timer & 7) == 0 {
			g.spawnParticle(b.x-12, b.y-28, -1, -1, 16, partSparkle)
			g.spawnParticle(b.x+12, b.y-28, 1, -1, 16, partSparkle)
		}
		if b.timer == 0 {
			if g.countArenaPaperBalls() < 2 {
				dropX := g.arenaSealX + 160
				if abs16(dropX-b.x) < 48 {
					dropX = g.arenaSealX + 80
					if b.x < g.arenaSealX+160 {
						dropX = g.arenaSealX + 240
					}
				}
				g.spawnArenaBallAt(dropX, floorY-128)
			}
			b.attackIdx = 0
			b.subStep = 0
			b.state = bStateTelegraph
			b.timer = 24
		}
		return

	case bStateDefeat:
		b.frameIdx = grumbleFrameDefeat
		if b.timer > 60 {
			if b.y < floorY {
				b.y = min(b.y+4, floorY)
			}
			if (b.timer & 7) == 0 {
				g.spawnParticle(b.x, b.y-24, 0, -1, 18, partFeather)
			}
		} else {
			b.x += 2
			b.y -= 2
			if (b.timer & 7) == 0 {
				g.spawnParticle(b.x, b.y-16, -1, 0, 16, partSparkle)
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

	isP2 := b.phase >= 2
	switch b.attackIdx {
	case 0:
		g.updateGrumbleBounce(minX, maxX, floorY, px, fPhase, isP2)
	case 1:
		g.updateGrumbleRoll(minX, maxX, floorY, px, fPhase, isP2)
	default:
		g.updateGrumbleOrbVolley(floorY, px, isP2)
	}
}

// grumbleNextPattern advances King Grumblepuff's 0 -> 1 -> 2 -> 0 attack cycle
// and arms the telegraph timer for the incoming pattern.
func grumbleNextPattern(b *bossState) {
	b.attackIdx++
	if b.attackIdx >= 3 {
		b.attackIdx = 0
	}
	b.subStep = 0
	b.vx = 0
	b.vy = 0
	b.state = bStateTelegraph
	switch b.attackIdx {
	case 0:
		b.timer = 24
	case 1:
		b.timer = 28
	default:
		b.timer = 30
	}
}

// updateGrumbleBounce runs Pattern 0 — Storm-Cloud Bounce.
// Counterplay: Pure Cat sprints under the leaping arc and scratches on landing.
func (g *chibiTenshiGame) updateGrumbleBounce(minX, maxX, floorY, px int16, fPhase uint8, isP2 bool) {
	b := &g.boss
	hopSpeed := int16(7)
	hopVY := int16(-22)
	maxHops := uint8(1)
	if isP2 {
		hopSpeed = 10
		hopVY = -24
		maxHops = 2
	}

	switch b.state {
	case bStateTelegraph:
		b.facingLeft = px < b.x
		b.y = floorY
		b.frameIdx = 4 + uint8((b.timer>>3)&1)
		if b.timer == 0 {
			b.subStep = 0
			b.state = bStateActive
			if isP2 {
				b.timer = 140
			} else {
				b.timer = 64
			}
			if b.facingLeft {
				b.vx = -hopSpeed
			} else {
				b.vx = hopSpeed
			}
			b.vy = hopVY
			playSFX(sfxJump)
		}

	case bStateActive:
		b.x += stepQuarterPx(b.vx, fPhase)
		b.y += stepQuarterPx(b.vy, fPhase)
		b.bounceArenaWalls(minX, maxX, hopSpeed)
		b.vy++
		if b.vy < 0 {
			b.frameIdx = grumbleFrameHopRise
		} else {
			b.frameIdx = grumbleFrameHopFall
		}
		if (b.y >= floorY && b.vy > 0) || b.timer == 0 {
			b.y = floorY
			b.subStep++
			if b.subStep < maxHops && b.timer > 0 {
				b.facingLeft = px < b.x
				if b.facingLeft {
					b.vx = -hopSpeed
				} else {
					b.vx = hopSpeed
				}
				b.vy = hopVY
				b.shakeTimer = 2
				playSFX(sfxJump)
				g.spawnParticle(b.x-14, floorY-4, -1, -1, 12, partSparkle)
				g.spawnParticle(b.x+14, floorY-4, 1, -1, 12, partSparkle)
			} else {
				b.vx = 0
				b.vy = 0
				if isP2 {
					b.shakeTimer = 4
				} else {
					b.shakeTimer = 2
				}
				playSFX(sfxEnemyBonk)
				g.spawnParticle(b.x-14, floorY-4, -1, -1, 14, partSparkle)
				g.spawnParticle(b.x+14, floorY-4, 1, -1, 14, partSparkle)
				b.state = bStateRecover
				if isP2 {
					b.timer = 26
				} else {
					b.timer = 22
				}
			}
		}

	case bStateRecover:
		b.y = floorY
		if b.timer > 12 {
			b.frameIdx = grumbleFrameHopFall
		} else {
			b.frameIdx = uint8((g.frame >> 3) & 3)
		}
		if b.timer == 0 {
			grumbleNextPattern(b)
		}
	}
}

// updateGrumbleRoll runs Pattern 1 — Thunder-Puff Shockwave Roll.
// Counterplay: Angel Form flutters overhead and tosses Halo Boomerang down.
func (g *chibiTenshiGame) updateGrumbleRoll(minX, maxX, floorY, px int16, fPhase uint8, isP2 bool) {
	b := &g.boss
	rollSpeed := int16(10)
	if isP2 {
		rollSpeed = 13
	}

	switch b.state {
	case bStateTelegraph:
		b.facingLeft = px < b.x
		b.y = floorY
		b.frameIdx = 4 + uint8((b.timer>>2)&1)
		if (b.timer & 7) == 0 {
			g.spawnParticle(b.x-14, b.y-24, -1, -1, 12, partSparkle)
			g.spawnParticle(b.x+14, b.y-24, 1, -1, 12, partSparkle)
		}
		if b.timer == 0 {
			if b.facingLeft {
				b.vx = -rollSpeed
			} else {
				b.vx = rollSpeed
			}
			b.vy = 0
			b.subStep = 0
			b.state = bStateActive
			b.timer = 56
			playSFX(sfxFlutter)
		}

	case bStateActive:
		b.y = floorY
		b.x += stepQuarterPx(b.vx, fPhase)
		b.frameIdx = 6 + uint8((g.frame>>2)&1)
		if (b.timer & 7) == 0 {
			g.spawnParticle(b.x, floorY-6, 0, -1, 12, partSparkle)
		}
		bounced := false
		if b.x <= minX {
			b.x = minX
			b.vx = rollSpeed
			b.facingLeft = false
			bounced = true
		} else if b.x >= maxX {
			b.x = maxX
			b.vx = -rollSpeed
			b.facingLeft = true
			bounced = true
		}
		if bounced {
			b.subStep++
			b.shakeTimer = 3
			playSFX(sfxEnemyBonk)
			g.spawnParticle(b.x, floorY-14, 0, -1, 14, partSparkle)
			if isP2 {
				waveVX := int16(10)
				waveX := b.x + 16
				if b.facingLeft {
					waveVX = -10
					waveX = b.x - 16
				}
				g.spawnProjectile(projShockwave, waveX, floorY-8, waveVX, 0, false)
			}
		}
		if b.timer == 0 {
			b.vx = 0
			b.state = bStateRecover
			b.timer = 24
		}

	case bStateRecover:
		b.y = floorY
		b.frameIdx = uint8((g.frame >> 3) & 3)
		if b.timer == 0 {
			grumbleNextPattern(b)
		}
	}
}

// updateGrumbleOrbVolley runs Pattern 2 — Nectar-Storm Orb Volley.
// Counterplay: Angel Form Halo reflects a Dream-Orb to trigger bStateStunned, then Pure Cat Claw punishes.
func (g *chibiTenshiGame) updateGrumbleOrbVolley(floorY, px int16, isP2 bool) {
	b := &g.boss
	switch b.state {
	case bStateTelegraph:
		b.facingLeft = px < b.x
		b.y = floorY
		b.frameIdx = 4 + uint8((b.timer>>2)&1)
		if b.timer == 0 {
			g.spawnBossDreamOrb(floorY-20, 9)
			b.state = bStateActive
			if isP2 {
				b.timer = 30
			} else {
				b.timer = 14
			}
		}

	case bStateActive:
		b.y = floorY
		b.frameIdx = 8 + uint8((b.timer>>2)&1)
		if isP2 && b.timer == 14 {
			g.spawnBossDreamOrb(floorY-48, 9)
		}
		if b.timer == 0 {
			b.state = bStateRecover
			b.timer = 36
		}

	case bStateRecover:
		b.y = floorY
		b.frameIdx = uint8((g.frame >> 3) & 3)
		if b.timer == 0 {
			grumbleNextPattern(b)
		}
	}
}
