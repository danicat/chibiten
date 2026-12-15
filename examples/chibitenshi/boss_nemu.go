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

func alarmOrbOffset(ang uint8) (int16, int16) {
	idx := ang & 15
	sx := sine16[(idx+4)&15]
	sy := sine16[idx]
	dx := ((sx << 2) + sx) >> 1
	dy := ((sy << 2) + sy) >> 1
	return dx, dy
}

// updateCountNemu drives Stage 5 Final Boss Count Nemu (10 HP, 3 phases).
func (g *chibiTenshiGame) updateCountNemu(desc *stageDesc, px, py int16) {
	b := &g.boss
	floorY := bossFloorY(desc)
	fPhase := uint8(g.frame & 3)

	if b.timer > 0 {
		b.timer--
	}

	switch b.state {
	case bStateIdle:
		b.frameIdx = uint8((g.frame >> 3) & 3)
		return

	case bStateTransition:
		b.x = moveToward16(b.x, g.arenaSealX+160, 3)
		b.y = moveToward16(b.y, floorY-80, 3)
		b.frameIdx = 6 + uint8((b.timer>>2)&1)
		if (b.timer & 7) == 0 {
			g.spawnParticle(b.x-18, b.y-32, -1, -1, 18, partSparkle)
			g.spawnParticle(b.x+18, b.y-32, 1, -1, 18, partSparkle)
		}
		if b.timer == 0 {
			b.attackIdx = 0
			b.subStep = 0
			b.state = bStateTelegraph
			b.timer = 30
		}
		return

	case bStateDefeat:
		b.windDir = 0
		b.reticleTimer = 0
		b.frameIdx = nemuFrameAwake
		b.y = moveToward16(b.y, floorY, 2)
		if (b.timer & 15) == 0 {
			g.spawnParticle(b.x-12, b.y-36, -1, -1, 18, partFeather)
			g.spawnParticle(b.x+12, b.y-36, 1, -1, 18, partSparkle)
		}
		if b.timer == 0 {
			// Keep b.defeated=false during cutS5Defeat so Count Nemu stays visible on screen;
			// startBossFightAfterBanter sets b.defeated=true when the dialogue closes.
			b.active = false
			g.bossActive = false
			g.startBossBanter(cutS5Defeat)
		}
		return
	}

	switch b.phase {
	case 1:
		g.updateNemuPhase1(floorY, px)
	case 2:
		g.updateNemuPhase2(floorY, px, py)
	default:
		g.updateNemuPhase3(floorY, px, py, fPhase)
	}
}

func (g *chibiTenshiGame) updateNemuPhase1(floorY, px int16) {
	b := &g.boss
	// Phase 1 (10..7 HP): Pillow-Bolt Arc Toss (0) -> Crescent Swoop (1) -> Dream-Orb Triad (2).
	switch b.attackIdx {
	case 0:
		switch b.state {
		case bStateTelegraph:
			b.facingLeft = px < b.x
			b.y = moveToward16(b.y, floorY-64+bobTable[(g.frame>>3)&7], 2)
			b.frameIdx = 4 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				g.spawnProjectile(projPillowBolt, b.x-16, b.y-24, -8, -10, false)
				g.spawnProjectile(projPillowBolt, b.x+16, b.y-24, 8, -10, false)
				playSFX(sfxPaper)
				b.state = bStateActive
				b.timer = 16
			}
		case bStateActive:
			b.frameIdx = nemuFrameAttack
			if b.timer == 0 {
				b.state = bStateRecover
				b.timer = 36
				if b.x >= g.arenaSealX+160 {
					b.targetX = g.arenaSealX + 96
				} else {
					b.targetX = g.arenaSealX + 224
				}
			}
		case bStateRecover:
			b.x = moveToward16(b.x, b.targetX, 2)
			b.y = floorY - 64 + (sine16[(g.frame>>2)&15] >> 1)
			b.frameIdx = uint8((g.frame >> 3) & 3)
			if b.timer == 0 {
				b.attackIdx = 1
				b.state = bStateTelegraph
				b.timer = 36
			}
		}

	case 1:
		// Phase 1 Crescent Swoop: smooth 64-entry LUT dip from floorY-124 down 96 px to floorY-28.
		switch b.state {
		case bStateTelegraph:
			if b.timer >= 35 {
				if b.x < g.arenaSealX+160 {
					b.targetX = g.arenaSealX + 48
					b.facingLeft = false
				} else {
					b.targetX = g.arenaSealX + 272
					b.facingLeft = true
				}
			}
			b.x = moveToward16(b.x, b.targetX, 5)
			b.y = moveToward16(b.y, floorY-124, 3)
			b.frameIdx = 6 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				b.x = b.targetX
				b.y = floorY - 124
				playSFX(sfxFlutter)
				b.state = bStateActive
				b.timer = 64
			}
		case bStateActive:
			elapsed := int16(64 - b.timer)
			sweep := ((elapsed << 3) - elapsed) >> 1
			if b.targetX < g.arenaSealX+160 {
				b.x = (g.arenaSealX + 48) + sweep
				b.facingLeft = false
			} else {
				b.x = (g.arenaSealX + 272) - sweep
				b.facingLeft = true
			}
			arcIdx := min(uint16(elapsed), 63)
			b.y = (floorY - 124) + (int16(bossSwoopArc64[arcIdx]) << 1)
			b.frameIdx = 6 + uint8((g.frame>>2)&1)
			if b.timer == 0 {
				b.state = bStateRecover
				b.timer = 54
			}
		case bStateRecover:
			// Sleepy Yawn recovery at center floorY - 40.
			b.x = moveToward16(b.x, g.arenaSealX+160, 5)
			b.y = moveToward16(b.y, floorY-40, 4)
			b.frameIdx = nemuFrameYawn0 + uint8((g.frame>>3)&1)
			if (b.timer & 15) == 0 {
				g.spawnParticle(b.x, b.y-46, 0, -1, 20, partZzz)
			}
			if b.timer == 0 {
				b.attackIdx = 2
				b.state = bStateTelegraph
				b.timer = 32
			}
		}

	default:
		// Phase 1 Dream-Orb Triad (attackIdx == 2).
		switch b.state {
		case bStateTelegraph:
			b.x = moveToward16(b.x, g.arenaSealX+160, 3)
			b.y = moveToward16(b.y, floorY-72, 2)
			b.facingLeft = px < b.x
			b.frameIdx = 4 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				g.spawnProjectile(projDreamOrb, b.x-14, b.y-16, -7, 6, true)
				g.spawnProjectile(projDreamOrb, b.x, b.y-12, 0, 9, true)
				g.spawnProjectile(projDreamOrb, b.x+14, b.y-16, 7, 6, true)
				playSFX(sfxHaloThrow)
				b.state = bStateActive
				b.timer = 16
			}
		case bStateActive:
			b.frameIdx = nemuFrameAttack
			if b.timer == 0 {
				b.state = bStateRecover
				b.timer = 40
			}
		case bStateRecover:
			b.y = floorY - 68 + bobTable[(g.frame>>3)&7]
			b.frameIdx = uint8((g.frame >> 3) & 3)
			if b.timer == 0 {
				b.attackIdx = 0
				b.state = bStateTelegraph
				b.timer = 28
			}
		}
	}
}

func (g *chibiTenshiGame) updateNemuPhase2(floorY, px, py int16) {
	b := &g.boss
	// Phase 2 (6..4 HP): Alarm-Bell Orbit Ring (0) -> Crescent Dive (1) -> Pillow-Storm Spread (2).
	switch b.attackIdx {
	case 0:
		switch b.state {
		case bStateTelegraph:
			b.x = moveToward16(b.x, g.arenaSealX+160, 3)
			b.y = moveToward16(b.y, floorY-76, 3)
			b.frameIdx = 6 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				g.spawnAlarmBellRing()
				playSFX(sfxBellSwitch)
				b.state = bStateActive
				b.timer = 114
			}
		case bStateActive:
			b.y = floorY - 76 + bobTable[(g.frame>>3)&7]
			b.frameIdx = 6 + uint8((g.frame>>3)&1)
			g.updateOrbitingAlarmOrbs()
			if b.timer == 54 {
				g.launchOneAlarmOrb(px, py-8, false)
			} else if b.timer == 36 {
				g.launchOneAlarmOrb(px, py-8, false)
			} else if b.timer == 18 {
				g.launchOneAlarmOrb(px, py-8, true)
			}
			if b.timer == 0 {
				b.state = bStateRecover
				b.timer = 30
			}
		case bStateRecover:
			b.y = floorY - 72 + bobTable[(g.frame>>3)&7]
			b.frameIdx = uint8((g.frame >> 3) & 3)
			if b.timer == 0 {
				b.attackIdx = 1
				b.state = bStateTelegraph
				b.timer = 30
			}
		}

	case 1:
		// Phase 2 Crescent Dive (high-speed 48-frame corner-to-corner dip).
		switch b.state {
		case bStateTelegraph:
			if b.timer >= 29 {
				if b.x < g.arenaSealX+160 {
					b.targetX = g.arenaSealX + 48
					b.facingLeft = false
				} else {
					b.targetX = g.arenaSealX + 272
					b.facingLeft = true
				}
			}
			b.x = moveToward16(b.x, b.targetX, 6)
			b.y = moveToward16(b.y, floorY-124, 4)
			b.frameIdx = 6 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				b.x = b.targetX
				b.y = floorY - 124
				playSFX(sfxFlutter)
				b.state = bStateActive
				b.timer = 48
			}
		case bStateActive:
			elapsed := int16(48 - b.timer)
			sweep := (elapsed << 2) + (elapsed >> 1) + (elapsed >> 3)
			if b.targetX < g.arenaSealX+160 {
				b.x = (g.arenaSealX + 48) + sweep
				b.facingLeft = false
			} else {
				b.x = (g.arenaSealX + 272) - sweep
				b.facingLeft = true
			}
			// Smooth 64-entry LUT scaled x2 (0..96 px dip, division-free 48-frame stride).
			arcIdx := min(uint16(elapsed+(elapsed>>2)+(elapsed>>4)), 63)
			b.y = (floorY - 124) + (int16(bossSwoopArc64[arcIdx]) << 1)
			b.frameIdx = 6 + uint8((g.frame>>2)&1)
			if b.timer == 0 {
				b.state = bStateRecover
				b.timer = 48
			}
		case bStateRecover:
			// Sleepy Yawn recovery at center floorY - 40.
			b.x = moveToward16(b.x, g.arenaSealX+160, 5)
			b.y = moveToward16(b.y, floorY-40, 4)
			b.frameIdx = nemuFrameYawn0 + uint8((g.frame>>3)&1)
			if (b.timer & 15) == 0 {
				g.spawnParticle(b.x, b.y-46, 0, -1, 20, partZzz)
			}
			if b.timer == 0 {
				b.attackIdx = 2
				b.state = bStateTelegraph
				b.timer = 30
			}
		}

	default:
		// Phase 2 Pillow-Storm Spread (attackIdx == 2): 3 arcing Pillow-Bolts + 1 aimed reflectable Dream-Orb.
		switch b.state {
		case bStateTelegraph:
			b.x = moveToward16(b.x, g.arenaSealX+160, 3)
			b.y = moveToward16(b.y, floorY-68, 3)
			b.facingLeft = px < b.x
			b.frameIdx = 4 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				g.spawnProjectile(projPillowBolt, b.x-18, b.y-24, -10, -11, false)
				g.spawnProjectile(projPillowBolt, b.x, b.y-28, 0, -12, false)
				g.spawnProjectile(projPillowBolt, b.x+18, b.y-24, 10, -11, false)
				playSFX(sfxPaper)
				b.state = bStateActive
				b.timer = 24
			}
		case bStateActive:
			b.frameIdx = nemuFrameAttack
			if b.timer == 14 {
				vx, vy := aimQuarterVel11(px-b.x, (py-8)-(b.y-16))
				g.spawnProjectile(projDreamOrb, b.x, b.y-16, vx, vy, true)
				playSFX(sfxHaloThrow)
			}
			if b.timer == 0 {
				b.state = bStateRecover
				b.timer = 34
			}
		case bStateRecover:
			b.y = floorY - 68 + bobTable[(g.frame>>3)&7]
			b.frameIdx = uint8((g.frame >> 3) & 3)
			if b.timer == 0 {
				b.attackIdx = 0
				b.state = bStateTelegraph
				b.timer = 30
			}
		}
	}
}

func (g *chibiTenshiGame) updateNemuPhase3(floorY, px, py int16, fPhase uint8) {
	b := &g.boss
	// Phase 3 (3..1 HP): Mega-Yawn Wind Gust (0) -> Star-Teleport Drops x2 (1) -> Astral Alarm Volley (2).
	switch b.attackIdx {
	case 0:
		switch b.state {
		case bStateTelegraph:
			b.windDir = 0
			if b.timer >= 35 {
				if px < g.arenaSealX+160 {
					b.targetX = g.arenaSealX + 264
					b.facingLeft = true
				} else {
					b.targetX = g.arenaSealX + 56
					b.facingLeft = false
				}
			}
			b.x = moveToward16(b.x, b.targetX, 6)
			b.y = moveToward16(b.y, floorY-48, 4)
			b.frameIdx = nemuFrameYawn0
			if b.timer == 0 {
				b.x = b.targetX
				b.y = floorY - 48
				if b.facingLeft {
					b.windDir = -1
				} else {
					b.windDir = 1
				}
				playSFX(sfxFlutter)
				b.state = bStateActive
				b.timer = 120
			}
		case bStateActive:
			b.frameIdx = nemuFrameYawn0 + uint8((g.frame>>2)&1)
			offPart := int16(28)
			offOrb := int16(24)
			orbVX := int16(7)
			partVX := int8(2)
			if b.windDir < 0 {
				offPart = -28
				offOrb = -24
				orbVX = -7
				partVX = -2
			}
			if (b.timer & 15) == 0 {
				g.spawnParticle(b.x+offPart, b.y-24, partVX, 0, 18, partFeather)
			}
			if b.timer == 90 {
				g.spawnProjectile(projDreamOrb, b.x+offOrb, floorY-56, orbVX, 0, true)
				playSFX(sfxHaloThrow)
			} else if b.timer == 50 {
				g.spawnProjectile(projDreamOrb, b.x+offOrb, floorY-28, orbVX, 0, true)
				playSFX(sfxHaloThrow)
			}
			if b.timer == 0 {
				b.windDir = 0
				b.state = bStateRecover
				b.timer = 36
			}
		case bStateRecover:
			b.windDir = 0
			b.frameIdx = 12 + uint8((g.frame>>3)&1)
			if b.timer == 0 {
				b.attackIdx = 1
				b.subStep = 0
				b.state = bStateTelegraph
				b.timer = 48
			}
		}

	case 1:
		// Phase 3 Star-Teleport Reticle Drops x2 (attackIdx == 1).
		switch b.state {
		case bStateTelegraph:
			if b.timer > 24 {
				b.frameIdx = 10 + uint8((b.timer>>2)&1)
				if (b.timer & 7) == 0 {
					g.spawnParticle(b.x, b.y-24, 0, -1, 14, partSparkle)
				}
			} else if b.timer == 24 {
				b.reticleX = clampBossX(px, g.arenaSealX+48, g.arenaSealX+272)
				b.reticleTimer = 24
				b.x = b.reticleX
				b.y = floorY - 240
				playSFX(sfxTransform)
			} else if b.timer > 0 {
				b.reticleTimer = uint8(b.timer)
				b.y = floorY - 240
			} else {
				b.reticleTimer = 0
				b.x = b.reticleX
				b.y = floorY - 152
				b.vy = 24
				b.state = bStateActive
				b.timer = 30
			}
		case bStateActive:
			b.frameIdx = 12 + uint8((g.frame>>2)&1)
			if b.y < floorY {
				b.y += stepQuarterPx(b.vy, fPhase)
				if b.y >= floorY {
					b.y = floorY
					b.vy = 0
					b.shakeTimer = 4
					playSFX(sfxEnemyBonk)
					g.spawnProjectile(projDreamOrb, b.x-20, floorY-20, -8, 0, true)
					g.spawnProjectile(projDreamOrb, b.x+20, floorY-20, 8, 0, true)
					g.spawnParticle(b.x-16, floorY-4, -1, -1, 16, partSparkle)
					g.spawnParticle(b.x+16, floorY-4, 1, -1, 16, partSparkle)
				}
			}
			if b.timer == 0 {
				b.y = floorY
				b.state = bStateRecover
				b.timer = 42
			}
		case bStateRecover:
			b.y = floorY
			b.frameIdx = nemuFrameYawn0 + uint8((g.frame>>3)&1)
			if (b.timer & 15) == 0 {
				g.spawnParticle(b.x, b.y-46, 0, -1, 18, partZzz)
			}
			if b.timer == 0 {
				b.subStep++
				if b.subStep < 2 {
					b.state = bStateTelegraph
					b.timer = 48
				} else {
					b.attackIdx = 2
					b.subStep = 0
					b.state = bStateTelegraph
					b.timer = 30
				}
			}
		}

	default:
		// Phase 3 Astral Alarm Volley (attackIdx == 2): brisk 3-orb ring volley rewarding Angel hover-reflection.
		switch b.state {
		case bStateTelegraph:
			b.windDir = 0
			b.x = moveToward16(b.x, g.arenaSealX+160, 4)
			b.y = moveToward16(b.y, floorY-76, 4)
			b.facingLeft = px < b.x
			b.frameIdx = 6 + uint8((b.timer>>2)&1)
			if b.timer == 0 {
				g.spawnAlarmBellRing()
				playSFX(sfxBellSwitch)
				b.state = bStateActive
				b.timer = 78
			}
		case bStateActive:
			b.y = floorY - 76 + bobTable[(g.frame>>3)&7]
			b.facingLeft = px < b.x
			b.frameIdx = 6 + uint8((g.frame>>2)&1)
			g.updateOrbitingAlarmOrbs()
			if b.timer == 42 {
				g.launchOneAlarmOrb(px, py-8, false)
			} else if b.timer == 28 {
				g.launchOneAlarmOrb(px, py-8, false)
			} else if b.timer == 14 {
				g.launchOneAlarmOrb(px, py-8, true)
			}
			if b.timer == 0 {
				b.state = bStateRecover
				b.timer = 32
			}
		case bStateRecover:
			b.y = floorY - 72 + bobTable[(g.frame>>3)&7]
			b.frameIdx = uint8((g.frame >> 3) & 3)
			if b.timer == 0 {
				b.attackIdx = 0
				b.state = bStateTelegraph
				b.timer = 36
			}
		}
	}
}

// spawnAlarmBellRing summons 3 orbiting Alarm-Orbs around Count Nemu; the 3rd
// golden orb is reflectable by Cat-Girl's Halo Boomerang.
func (g *chibiTenshiGame) spawnAlarmBellRing() {
	angles := [3]uint8{1, 6, 11}
	for k := range 3 {
		ang := angles[k] & 15
		dx, dy := alarmOrbOffset(ang)
		reflectable := k == 2
		p := g.spawnProjectile(projAlarmOrb, g.boss.x+dx, g.boss.y-28+dy, 0, 0, reflectable)
		if p != nil {
			p.orbitAngle = ang
			p.life = 220
		}
	}
}

// updateOrbitingAlarmOrbs rotates unlaunched Alarm-Orbs around Count Nemu.
func (g *chibiTenshiGame) updateOrbitingAlarmOrbs() {
	stepAngle := (g.frame & 3) == 0
	for i := range g.projs {
		p := &g.projs[i]
		if !p.active || p.kind != projAlarmOrb || p.reflected || p.vx != 0 || p.vy != 0 {
			continue
		}
		if stepAngle {
			p.orbitAngle = (p.orbitAngle + 1) & 15
		}
		dx, dy := alarmOrbOffset(p.orbitAngle)
		p.x = g.boss.x + dx
		p.y = g.boss.y - 28 + dy
		p.life = 180
	}
}

// launchOneAlarmOrb fires one orbiting Alarm-Orb toward (tx, ty) at 2.75 px/f.
func (g *chibiTenshiGame) launchOneAlarmOrb(tx, ty int16, wantReflectable bool) {
	for i := range g.projs {
		p := &g.projs[i]
		if !p.active || p.kind != projAlarmOrb || p.reflected || p.vx != 0 || p.vy != 0 {
			continue
		}
		if p.reflectable != wantReflectable {
			continue
		}
		p.vx, p.vy = aimQuarterVel11(tx-p.x, ty-p.y)
		p.life = 180
		playSFX(sfxBellSwitch)
		return
	}
}
