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

//chibiten:rodata
var ticktockDashFrames = [4]uint8{6, 7, 8, 7}

// updateCaptainTicktock drives Stage 3 Mid-Boss Captain Ticktock (7 HP, 2 phases).
func (g *chibiTenshiGame) updateCaptainTicktock(desc *stageDesc, px int16) {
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

	case bStateStunned:
		b.shieldUp = false
		b.beamWarn = false
		b.beamActive = false
		b.y = arenaFloorY
		b.frameIdx = ticktockFrameDizzy0 + uint8((g.frame>>3)&1)
		if (b.timer & 15) == 0 {
			g.spawnParticle(b.x, b.y-46, 0, -1, 16, partStunStar)
		}
		if b.timer == 0 {
			b.attackIdx = (b.attackIdx + 1) & 3
			b.state = bStateTelegraph
			if b.attackIdx == 0 || b.attackIdx == 2 {
				b.shieldUp = true
				b.timer = 18
			} else {
				b.shieldUp = false
				b.timer = 36
			}
		}
		return

	case bStateTransition:
		b.shieldUp = false
		b.beamWarn = false
		b.beamActive = false
		if b.y > 144 {
			b.y--
		}
		b.frameIdx = 6 + uint8((b.timer>>2)&1)
		if (b.timer & 7) == 0 {
			g.spawnParticle(b.x-14, b.y-24, -1, -1, 16, partSparkle)
			g.spawnParticle(b.x+14, b.y-24, 1, -1, 16, partSparkle)
		}
		if b.timer == 0 {
			b.attackIdx = 0
			b.subStep = 0
			b.state = bStateTelegraph
			b.timer = 28
		}
		return

	case bStateDefeat:
		b.shieldUp = false
		b.beamWarn = false
		b.beamActive = false
		b.frameIdx = ticktockFrameDizzy0 + uint8((g.frame>>3)&1)
		if b.timer > 64 {
			b.y = moveToward16(b.y, arenaFloorY, 2)
			if (b.timer & 7) == 0 {
				g.spawnParticle(b.x, b.y-36, 0, -1, 18, partHeart)
			}
		} else {
			b.y -= 3
			if (b.timer & 7) == 0 {
				g.spawnParticle(b.x, b.y-16, 0, 1, 16, partSparkle)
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
		g.updateTicktockPhase1(minX, maxX, px, fPhase)
		return
	}
	g.updateTicktockPhase2(minX, maxX, px, fPhase)
}

func (g *chibiTenshiGame) updateTicktockPhase1(minX, maxX, px int16, fPhase uint8) {
	b := &g.boss
	// Phase 1 loop: Shielded March (0) -> Dream-Orb Volley (1) -> Shielded March (2) -> Lantern-Beam Sweep (3).
	switch b.attackIdx {
	case 0, 2:
		switch b.state {
		case bStateTelegraph:
			b.shieldUp = true
			b.beamWarn = false
			b.beamActive = false
			b.y = arenaFloorY
			b.facingLeft = px < b.x
			b.frameIdx = 4 + uint8((b.timer>>3)&1)
			if b.timer == 0 {
				b.state = bStateActive
				b.timer = 72
				if b.facingLeft {
					b.vx = -5
				} else {
					b.vx = 5
				}
			}
		case bStateActive:
			b.shieldUp = true
			b.y = arenaFloorY
			b.x += stepQuarterPx(b.vx, fPhase)
			b.bounceArenaWalls(minX, maxX, 5)
			b.frameIdx = uint8((g.frame >> 3) & 3)
			if b.timer == 0 {
				b.vx = 0
				b.state = bStateRecover
				b.timer = 18
			}
		case bStateRecover:
			b.shieldUp = true
			b.frameIdx = 0
			if b.timer == 0 {
				b.attackIdx++
				b.shieldUp = false
				b.state = bStateTelegraph
				b.timer = 36
			}
		}

	case 1:
		// Dream-Orb Volley.
		switch b.state {
		case bStateTelegraph:
			b.shieldUp = false
			b.y = arenaFloorY
			b.facingLeft = px < b.x
			b.frameIdx = 4 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				g.spawnBossDreamOrb(arenaFloorY-24, 10)
				b.state = bStateActive
				b.timer = 32
			}
		case bStateActive:
			b.shieldUp = false
			b.frameIdx = 9 + uint8((b.timer>>2)&1)
			if b.timer == 12 {
				g.spawnBossDreamOrb(arenaFloorY-24, 10)
			}
			if b.timer == 0 {
				b.state = bStateRecover
				b.timer = 40
			}
		case bStateRecover:
			b.shieldUp = false
			b.frameIdx = uint8((g.frame >> 3) & 3)
			if b.timer == 0 {
				b.attackIdx = 2
				b.shieldUp = true
				b.state = bStateTelegraph
				b.timer = 18
			}
		}

	default:
		// Lantern-Beam Sweep (attackIdx == 3).
		switch b.state {
		case bStateTelegraph:
			b.shieldUp = false
			b.beamWarn = true
			b.beamActive = false
			b.y = arenaFloorY
			if b.timer >= 34 {
				b.facingLeft = px < b.x
			}
			b.frameIdx = 4 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				b.beamWarn = false
				b.beamActive = true
				playSFX(sfxBellSwitch)
				b.state = bStateActive
				b.timer = 40
			}
		case bStateActive:
			b.shieldUp = false
			b.beamWarn = false
			b.beamActive = true
			b.frameIdx = 9 + uint8((g.frame>>2)&1)
			if (b.timer & 7) == 0 {
				sx := b.x + 40
				if b.facingLeft {
					sx = b.x - 40
				}
				g.spawnParticle(sx, arenaFloorY-12, 0, -1, 12, partSparkle)
			}
			if b.timer == 0 {
				b.beamActive = false
				b.state = bStateRecover
				b.timer = 36
			}
		case bStateRecover:
			b.shieldUp = false
			b.beamWarn = false
			b.beamActive = false
			b.frameIdx = uint8((g.frame >> 3) & 3)
			if b.timer == 0 {
				b.attackIdx = 0
				b.shieldUp = true
				b.state = bStateTelegraph
				b.timer = 18
			}
		}
	}
}

func (g *chibiTenshiGame) updateTicktockPhase2(minX, maxX, px int16, fPhase uint8) {
	b := &g.boss
	// Phase 2 loop: Hovering Gear-Dash (0) -> Bell-Chime Shockwave Hop (1).
	b.shieldUp = false
	if b.attackIdx == 0 {
		switch b.state {
		case bStateTelegraph:
			b.y = moveToward16(b.y, 96, 3)
			b.facingLeft = px < b.x
			b.frameIdx = 4 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				b.y = 96
				if b.facingLeft {
					b.vx = -16
				} else {
					b.vx = 16
				}
				playSFX(sfxFlutter)
				b.state = bStateActive
				b.timer = 56
			}
		case bStateActive:
			b.x += stepQuarterPx(b.vx, fPhase)
			b.bounceArenaWalls(minX, maxX, 16)
			elapsed := 56 - b.timer
			// Smooth 64-entry LUT mapped across 56 frames (no 18px single-frame jumps).
			arcIdx := min(elapsed+(elapsed>>3), 63)
			b.y = 96 + int16(bossSwoopArc64[arcIdx])
			b.frameIdx = ticktockDashFrames[(g.frame>>2)&3]
			if b.timer == 0 {
				b.vx = 0
				b.state = bStateRecover
				b.timer = 30
			}
		case bStateRecover:
			b.y = moveToward16(b.y, 112+bobTable[(g.frame>>3)&7], 2)
			b.frameIdx = 6 + uint8((g.frame>>3)&1)
			if b.timer == 0 {
				b.attackIdx = 1
				b.subStep = 0
				b.state = bStateTelegraph
				b.timer = 24
			}
		}
		return
	}

	// Phase 2 Bell-Chime Shockwave Hop (attackIdx == 1).
	switch b.state {
	case bStateTelegraph:
		centerX := g.arenaSealX + 160
		b.x = moveToward16(b.x, centerX, 6)
		b.y = moveToward16(b.y, 72, 4)
		b.frameIdx = 4 + uint8((b.timer>>2)&1)
		if b.timer == 0 {
			b.x = centerX
			b.y = 72
			b.vx = 0
			b.vy = 16
			b.subStep = 0
			b.state = bStateActive
			b.timer = 36
		}
	case bStateActive:
		if b.subStep == 0 {
			b.y += stepQuarterPx(b.vy, fPhase)
			b.vy += 2
			b.frameIdx = ticktockFrameSlam
			if b.y >= arenaFloorY {
				b.y = arenaFloorY
				b.vy = 0
				b.subStep = 1
				b.shakeTimer = 4
				playSFX(sfxBellSwitch)
				g.spawnProjectile(projShockwave, b.x-16, arenaFloorY-8, -10, 0, false)
				g.spawnProjectile(projShockwave, b.x+16, arenaFloorY-8, 10, 0, false)
				orbVX := int16(9)
				if px < b.x {
					orbVX = -9
				}
				g.spawnProjectile(projDreamOrb, b.x, arenaFloorY-24, orbVX, 0, true)
				g.spawnParticle(b.x-16, arenaFloorY-6, -1, -1, 16, partSparkle)
				g.spawnParticle(b.x+16, arenaFloorY-6, 1, -1, 16, partSparkle)
			}
		} else {
			b.frameIdx = ticktockFrameLand
		}
		if b.timer == 0 {
			b.y = arenaFloorY
			b.state = bStateRecover
			b.timer = 48
		}
	case bStateRecover:
		b.y = arenaFloorY
		b.frameIdx = ticktockFrameDizzy0 + uint8((g.frame>>3)&1)
		if b.timer == 0 {
			b.attackIdx = 0
			b.subStep = 0
			b.state = bStateTelegraph
			b.timer = 28
		}
	}
}
