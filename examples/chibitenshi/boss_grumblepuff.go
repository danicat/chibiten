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

// updateKingGrumblepuff drives Stage 1 Boss King Grumblepuff (5 HP, 2 phases).
func (g *chibiTenshiGame) updateKingGrumblepuff(desc *stageDesc, px int16) {
	b := &g.boss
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

	case bStateTransition:
		if b.y < arenaFloorY {
			b.y = min(b.y+4, arenaFloorY)
		}
		b.frameIdx = 4 + uint8((b.timer>>2)&1)
		if (b.timer & 7) == 0 {
			g.spawnParticle(b.x-12, b.y-28, -1, -1, 16, partSparkle)
			g.spawnParticle(b.x+12, b.y-28, 1, -1, 16, partSparkle)
		}
		if b.timer == 0 {
			b.attackIdx = 0
			b.subStep = 0
			b.state = bStateTelegraph
			b.timer = 24
		}
		return

	case bStateDefeat:
		b.frameIdx = grumbleFrameDefeat
		if b.timer > 60 {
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

	if b.phase == 1 {
		g.updateGrumblePhase1(minX, maxX, px, fPhase)
		return
	}
	g.updateGrumblePhase2(minX, maxX, px, fPhase)
}

func (g *chibiTenshiGame) updateGrumblePhase1(minX, maxX, px int16, fPhase uint8) {
	b := &g.boss
	// Phase 1 loop: Storm Hop (0) -> Storm Hop (1) -> Dream-Orb Puff (2).
	if b.attackIdx <= 1 {
		switch b.state {
		case bStateTelegraph:
			b.facingLeft = px < b.x
			b.y = arenaFloorY
			b.frameIdx = 4 + uint8((b.timer>>3)&1)
			if b.timer == 0 {
				b.state = bStateActive
				b.timer = 64
				if b.facingLeft {
					b.vx = -7
				} else {
					b.vx = 7
				}
				b.vy = -22
				playSFX(sfxJump)
			}
		case bStateActive:
			b.x += stepQuarterPx(b.vx, fPhase)
			b.y += stepQuarterPx(b.vy, fPhase)
			b.bounceArenaWalls(minX, maxX, 7)
			b.vy++
			if b.vy < 0 {
				b.frameIdx = grumbleFrameHopRise
			} else {
				b.frameIdx = grumbleFrameHopFall
			}
			if (b.y >= arenaFloorY && b.vy > 0) || b.timer == 0 {
				b.y = arenaFloorY
				b.vx = 0
				b.vy = 0
				b.shakeTimer = 2
				playSFX(sfxEnemyBonk)
				g.spawnParticle(b.x-14, arenaFloorY-4, -1, -1, 14, partSparkle)
				g.spawnParticle(b.x+14, arenaFloorY-4, 1, -1, 14, partSparkle)
				b.state = bStateRecover
				b.timer = 20
			}
		case bStateRecover:
			b.y = arenaFloorY
			if b.timer > 12 {
				b.frameIdx = grumbleFrameHopFall
			} else {
				b.frameIdx = uint8((g.frame >> 3) & 3)
			}
			if b.timer == 0 {
				b.attackIdx++
				b.state = bStateTelegraph
				if b.attackIdx == 1 {
					b.timer = 24
				} else {
					b.timer = 30
				}
			}
		}
		return
	}

	// Phase 1 Dream-Orb Puff (attackIdx == 2).
	switch b.state {
	case bStateTelegraph:
		b.facingLeft = px < b.x
		b.y = arenaFloorY
		b.frameIdx = 4 + uint8((b.timer>>2)&1)
		if b.timer == 0 {
			g.spawnBossDreamOrb(arenaFloorY-20, 9)
			b.state = bStateActive
			b.timer = 12
		}
	case bStateActive:
		b.frameIdx = 8 + uint8((b.timer>>2)&1)
		if b.timer == 0 {
			b.state = bStateRecover
			b.timer = 36
		}
	case bStateRecover:
		b.frameIdx = uint8((g.frame >> 3) & 3)
		if b.timer == 0 {
			b.attackIdx = 0
			b.state = bStateTelegraph
			b.timer = 24
		}
	}
}

func (g *chibiTenshiGame) updateGrumblePhase2(minX, maxX, px int16, fPhase uint8) {
	b := &g.boss
	// Phase 2 loop: Triple Bounce Slam (0) -> Twin Dream-Orb Puff (1).
	if b.attackIdx == 0 {
		switch b.state {
		case bStateTelegraph:
			b.facingLeft = px < b.x
			b.y = arenaFloorY
			b.frameIdx = 4 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				b.subStep = 0
				b.state = bStateActive
				b.timer = 200
				if b.facingLeft {
					b.vx = -10
				} else {
					b.vx = 10
				}
				b.vy = -24
				playSFX(sfxJump)
			}
		case bStateActive:
			b.x += stepQuarterPx(b.vx, fPhase)
			b.y += stepQuarterPx(b.vy, fPhase)
			b.bounceArenaWalls(minX, maxX, 10)
			b.vy++
			if b.vy < 0 {
				b.frameIdx = grumbleFrameHopRise
			} else {
				b.frameIdx = grumbleFrameHopFall
			}
			if (b.y >= arenaFloorY && b.vy > 0) || b.timer == 0 {
				b.y = arenaFloorY
				b.subStep++
				if b.subStep < 3 && b.timer > 0 {
					b.facingLeft = px < b.x
					if b.facingLeft {
						b.vx = -10
					} else {
						b.vx = 10
					}
					b.vy = -24
					b.shakeTimer = 2
					playSFX(sfxJump)
				} else {
					b.vx = 0
					b.vy = 0
					b.shakeTimer = 4
					playSFX(sfxEnemyBonk)
					g.spawnParticle(b.x-16, arenaFloorY-4, -1, -1, 16, partSparkle)
					g.spawnParticle(b.x+16, arenaFloorY-4, 1, -1, 16, partSparkle)
					if g.countArenaPaperBalls() < 2 {
						dropX := g.arenaSealX + 160
						if abs16(dropX-b.x) < 48 {
							dropX = g.arenaSealX + 80
							if b.x < g.arenaSealX+160 {
								dropX = g.arenaSealX + 240
							}
						}
						g.spawnArenaBallAt(dropX, 48)
					}
					b.state = bStateRecover
					b.timer = 42
				}
			}
		case bStateRecover:
			b.y = arenaFloorY
			b.frameIdx = grumbleFrameDefeat
			if (b.timer & 15) == 0 {
				g.spawnParticle(b.x, b.y-42, 0, -1, 16, partStunStar)
			}
			if b.timer == 0 {
				b.attackIdx = 1
				b.subStep = 0
				b.state = bStateTelegraph
				b.timer = 32
			}
		}
		return
	}

	// Phase 2 Twin Dream-Orb Puff (attackIdx == 1).
	switch b.state {
	case bStateTelegraph:
		b.facingLeft = px < b.x
		b.y = arenaFloorY
		b.frameIdx = 4 + uint8((b.timer>>2)&1)
		if b.timer == 0 {
			g.spawnBossDreamOrb(arenaFloorY-20, 9)
			b.state = bStateActive
			b.timer = 30
		}
	case bStateActive:
		b.frameIdx = 8 + uint8((b.timer>>2)&1)
		if b.timer == 12 {
			g.spawnBossDreamOrb(arenaFloorY-44, 9)
		}
		if b.timer == 0 {
			b.state = bStateRecover
			b.timer = 36
		}
	case bStateRecover:
		b.frameIdx = uint8((g.frame >> 3) & 3)
		if b.timer == 0 {
			b.attackIdx = 0
			b.subStep = 0
			b.state = bStateTelegraph
			b.timer = 24
		}
	}
}
