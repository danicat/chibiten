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

import "github.com/danicat/chibiten/physics"

//chibiten:rodata
var ticktockDashFrames = [4]uint8{6, 7, 8, 7}

// spawnTicktockAimedOrb fires a reflectable Dream-Orb aimed toward Paprika using aimQuarterVel11.
func (g *chibiTenshiGame) spawnTicktockAimedOrb(px, py int16) {
	b := &g.boss
	orbX := b.x + 22
	if b.facingLeft {
		orbX = b.x - 22
	}
	orbY := b.y - 24
	vx, vy := aimQuarterVel11(px-orbX, (py-8)-orbY)
	g.spawnProjectile(projDreamOrb, orbX, orbY, vx, vy, true)
	playSFX(sfxHaloThrow)
}

// updateCaptainTicktock drives Stage 3 Boss Captain Ticktock (7 HP, 2 phases).
func (g *chibiTenshiGame) updateCaptainTicktock(desc *stageDesc, px int16) {
	b := &g.boss
	floorY := bossFloorY(desc)
	py := int16(paprikaBody.Y >> physics.SubShift9)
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
		b.y = moveToward16(b.y, floorY, 4)
		b.frameIdx = ticktockFrameDizzy0 + uint8((g.frame>>3)&1)
		if (b.timer & 15) == 0 {
			g.spawnParticle(b.x, b.y-46, 0, -1, 16, partStunStar)
		}
		if b.timer == 0 {
			b.attackIdx++
			if b.attackIdx >= 3 {
				b.attackIdx = 0
			}
			b.subStep = 0
			b.state = bStateTelegraph
			if b.phase == 1 {
				switch b.attackIdx {
				case 0:
					b.shieldUp = true
					b.timer = 18
				case 1:
					b.shieldUp = false
					b.timer = 28
				default:
					b.shieldUp = false
					b.timer = 36
				}
			} else {
				b.shieldUp = false
				if b.attackIdx == 2 {
					b.timer = 24
				} else {
					b.timer = 28
				}
			}
		}
		return

	case bStateTransition:
		b.shieldUp = false
		b.beamWarn = false
		b.beamActive = false
		b.y = moveToward16(b.y, floorY-32, 1)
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
			b.y = moveToward16(b.y, floorY, 2)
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
		g.updateTicktockPhase1(minX, maxX, floorY, px, fPhase)
		return
	}
	g.updateTicktockPhase2(minX, maxX, floorY, px, py, fPhase)
}

func (g *chibiTenshiGame) updateTicktockPhase1(minX, maxX, floorY, px int16, fPhase uint8) {
	b := &g.boss
	// Phase 1 loop: Shielded March (0) -> Twin Pendulum Volley (1) -> Lantern-Beam Sweep (2).
	switch b.attackIdx {
	case 0:
		// Pattern 0: Shielded March along floorY (vulnerable from behind).
		switch b.state {
		case bStateTelegraph:
			b.shieldUp = true
			b.beamWarn = false
			b.beamActive = false
			b.y = floorY
			b.facingLeft = px < b.x
			b.frameIdx = 4 + uint8((b.timer>>3)&1)
			if b.timer == 0 {
				b.state = bStateActive
				b.timer = 64
				if b.facingLeft {
					b.vx = -6
				} else {
					b.vx = 6
				}
			}
		case bStateActive:
			b.shieldUp = true
			b.y = floorY
			b.x += stepQuarterPx(b.vx, fPhase)
			b.bounceArenaWalls(minX, maxX, 6)
			b.frameIdx = uint8((g.frame >> 3) & 3)
			if b.timer == 0 {
				b.vx = 0
				b.state = bStateRecover
				b.timer = 18
			}
		case bStateRecover:
			b.shieldUp = true
			b.y = floorY
			b.frameIdx = 0
			if b.timer == 0 {
				b.attackIdx = 1
				b.subStep = 0
				b.shieldUp = false
				b.state = bStateTelegraph
				b.timer = 28
			}
		}

	case 1:
		// Pattern 1: Twin Pendulum Volley (staggered reflectable Dream-Orbs at floorY-24 and floorY-44).
		switch b.state {
		case bStateTelegraph:
			b.shieldUp = false
			b.beamWarn = false
			b.beamActive = false
			b.y = floorY
			b.facingLeft = px < b.x
			b.frameIdx = 4 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				g.spawnBossDreamOrb(floorY-24, 10)
				b.state = bStateActive
				b.timer = 32
			}
		case bStateActive:
			b.shieldUp = false
			b.y = floorY
			b.frameIdx = 9 + uint8((b.timer>>2)&1)
			if b.timer == 14 {
				g.spawnBossDreamOrb(floorY-44, 10)
			}
			if b.timer == 0 {
				b.state = bStateRecover
				b.timer = 36
			}
		case bStateRecover:
			b.shieldUp = false
			b.y = floorY
			b.frameIdx = uint8((g.frame >> 3) & 3)
			if b.timer == 0 {
				b.attackIdx = 2
				b.subStep = 0
				b.shieldUp = false
				b.state = bStateTelegraph
				b.timer = 36
			}
		}

	default:
		// Pattern 2: Lantern-Beam Sweep (floor-hugging beam at floorY-20..floorY-4).
		switch b.state {
		case bStateTelegraph:
			b.shieldUp = false
			b.beamWarn = true
			b.beamActive = false
			b.y = floorY
			if b.timer >= 30 {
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
			b.y = floorY
			b.frameIdx = 9 + uint8((g.frame>>2)&1)
			if (b.timer & 7) == 0 {
				sx := b.x + 40
				if b.facingLeft {
					sx = b.x - 40
				}
				g.spawnParticle(sx, floorY-12, 0, -1, 12, partSparkle)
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
			b.y = floorY
			b.frameIdx = uint8((g.frame >> 3) & 3)
			if b.timer == 0 {
				b.attackIdx = 0
				b.subStep = 0
				b.shieldUp = true
				b.state = bStateTelegraph
				b.timer = 18
			}
		}
	}
}

func (g *chibiTenshiGame) updateTicktockPhase2(minX, maxX, floorY, px, py int16, fPhase uint8) {
	b := &g.boss
	// Phase 2 loop: Hovering Gear-Dash (0) -> Twin Pendulum Volley (1) -> Bell-Chime Shockwave Slam (2).
	b.shieldUp = false
	b.beamWarn = false
	b.beamActive = false

	switch b.attackIdx {
	case 0:
		// Pattern 0: Hovering Gear-Dash using 64-entry LUT bossSwoopArc64.
		switch b.state {
		case bStateTelegraph:
			b.y = moveToward16(b.y, floorY-80, 3)
			b.facingLeft = px < b.x
			b.frameIdx = 4 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				b.y = floorY - 80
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
			// Smooth 64-entry LUT mapped across 56 frames (no single-frame jumps).
			arcIdx := min(elapsed+(elapsed>>3), 63)
			b.y = floorY - 80 + int16(bossSwoopArc64[arcIdx])
			b.frameIdx = ticktockDashFrames[(g.frame>>2)&3]
			if b.timer == 0 {
				b.vx = 0
				b.state = bStateRecover
				b.timer = 26
			}
		case bStateRecover:
			b.y = moveToward16(b.y, floorY-64+bobTable[(g.frame>>3)&7], 2)
			b.frameIdx = 6 + uint8((g.frame>>3)&1)
			if b.timer == 0 {
				b.attackIdx = 1
				b.subStep = 0
				b.state = bStateTelegraph
				b.timer = 28
			}
		}

	case 1:
		// Pattern 1: Twin Pendulum Volley (aimed reflectable Dream-Orbs from hover altitude floorY-72).
		switch b.state {
		case bStateTelegraph:
			b.y = moveToward16(b.y, floorY-72, 3)
			b.facingLeft = px < b.x
			b.frameIdx = 4 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				b.y = floorY - 72
				g.spawnTicktockAimedOrb(px, py)
				b.state = bStateActive
				b.timer = 32
			}
		case bStateActive:
			b.y = floorY - 72 + bobTable[(g.frame>>3)&7]
			b.facingLeft = px < b.x
			b.frameIdx = 9 + uint8((b.timer>>2)&1)
			if b.timer == 14 {
				g.spawnTicktockAimedOrb(px, py)
			}
			if b.timer == 0 {
				b.state = bStateRecover
				b.timer = 28
			}
		case bStateRecover:
			b.y = moveToward16(b.y, floorY-72+bobTable[(g.frame>>3)&7], 2)
			b.frameIdx = 6 + uint8((g.frame>>3)&1)
			if b.timer == 0 {
				b.attackIdx = 2
				b.subStep = 0
				b.state = bStateTelegraph
				b.timer = 24
			}
		}

	default:
		// Pattern 2: Bell-Chime Shockwave Slam from (arenaSealX+160, floorY-104).
		switch b.state {
		case bStateTelegraph:
			centerX := g.arenaSealX + 160
			b.x = moveToward16(b.x, centerX, 6)
			b.y = moveToward16(b.y, floorY-104, 4)
			b.frameIdx = 4 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				b.x = centerX
				b.y = floorY - 104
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
				if b.y >= floorY {
					b.y = floorY
					b.vy = 0
					b.subStep = 1
					b.shakeTimer = 4
					playSFX(sfxBellSwitch)
					g.spawnProjectile(projShockwave, b.x-16, floorY-8, -10, 0, false)
					g.spawnProjectile(projShockwave, b.x+16, floorY-8, 10, 0, false)
					orbVX := int16(9)
					if px < b.x {
						orbVX = -9
					}
					g.spawnProjectile(projDreamOrb, b.x, floorY-24, orbVX, 0, true)
					g.spawnParticle(b.x-16, floorY-6, -1, -1, 16, partSparkle)
					g.spawnParticle(b.x+16, floorY-6, 1, -1, 16, partSparkle)
				}
			} else {
				b.frameIdx = ticktockFrameLand
			}
			if b.timer == 0 {
				b.y = floorY
				b.state = bStateRecover
				b.timer = 48
			}
		case bStateRecover:
			b.y = floorY
			b.frameIdx = ticktockFrameDizzy0 + uint8((g.frame>>3)&1)
			if b.timer == 0 {
				b.attackIdx = 0
				b.subStep = 0
				b.state = bStateTelegraph
				b.timer = 28
			}
		}
	}
}
