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

package sim

import "github.com/danicat/chibiten/examples/aethervanguard/shared"

// Pre-packed Mega Drive sprite SizeBits constants (0..15).
const (
	sprSize1x1 uint8 = 0x00 // (0<<2)|0
	sprSize2x1 uint8 = 0x04 // (1<<2)|0
	sprSize2x2 uint8 = 0x05 // (1<<2)|1
	sprSize2x4 uint8 = 0x07 // (1<<2)|3
	sprSize4x2 uint8 = 0x0D // (3<<2)|1
	sprSize4x4 uint8 = 0x0F // (3<<2)|3
)

type bulletSpriteSpec struct {
	tile     uint16
	sizeBits uint8
	pal      uint8
	yOff     int8
}

var bulletSpecs = [5]bulletSpriteSpec{
	{tile: shared.TileBulletPulse, sizeBits: sprSize2x1, pal: 3},
	{tile: shared.TileBulletSpread, sizeBits: sprSize1x1, pal: 3},
	{tile: shared.TileBulletHoming, sizeBits: sprSize2x1, pal: 3},
	{tile: shared.TileBulletOrbit, sizeBits: sprSize1x1, pal: 3},
	{tile: shared.TileBulletMega, sizeBits: sprSize4x2, pal: 3, yOff: -4},
}

// Radio & pause callout strings live strictly on Sub-68K PRG-RAM .rodata;
// sim emits them as hardware font sprites so Main-68K holds zero radio strings.
var radioMessages = [15]string{
	"",
	"STAGE 1: ESCAPE COLONY STATION!",
	"CLEAR OF STATION! ARMADA INBOUND!",
	"ENTERING ASTEROID BELT! WATCH DEBRIS!",
	"EARTH ORBIT REACHED! SATELLITE RING!",
	"STAGE 2: EARTH ORBITAL DEFENSE RING!",
	"ATMOSPHERIC RE-ENTRY! HEAT SHIELD MAX!",
	"GRAVITY ANOMALY! SINGULARITY AHEAD!",
	"STAGE 3: SINGULARITY HORIZON!",
	"EVENT HORIZON! DREADNOUGHT APPROACHING!",
	"WARNING! DREADNOUGHT CORE!",
	"BOSS OVERDRIVE! SHIELD BREACHED!",
	"SINGULARITY MELTDOWN! FINISH IT!",
	"DREADNOUGHT CORE DESTROYED!",
	"PAUSED - PRESS START",
}

func pushSprite(out *shared.FramePacket, x, y int16, tile uint16, sizeBits, pal uint8, hf, vf, prio bool) {
	n := out.SpriteCount
	if n >= shared.MaxSprites {
		return
	}
	out.Sprites[n] = shared.SpriteDesc{
		X:        x,
		Y:        y,
		Attr:     shared.PackSpriteAttr(tile, pal, hf, vf, prio),
		SizeBits: sizeBits,
		Flags:    0,
	}
	out.SpriteCount = n + 1
}

func pushSprLow(out *shared.FramePacket, x, y int16, tile uint16, sizeBits, pal uint8) {
	pushSprite(out, x, y, tile, sizeBits, pal, false, false, false)
}

func pushHero48x32(out *shared.FramePacket, x, y int16, baseTile uint16, pal uint8, prio bool) {
	pushSprite(out, x, y, baseTile, sprSize4x4, pal, false, false, prio)
	pushSprite(out, x+32, y, baseTile+16, sprSize2x4, pal, false, false, prio)
}

// buildSprites emits all <= 80 pre-packed Mega Drive hardware sprites in strict
// visibility priority order into out.Sprites so Main-68K does zero entity logic.
func (s *Sim) buildSprites(out *shared.FramePacket) {
	out.SpriteCount = 0

	droneTile := shared.TileDroneBase + uint16((s.frame>>2)&3)*4
	flameTile := shared.TileFlameBase + uint16((s.frame>>1)&1)*2

	switch s.state {
	case shared.StateIntro:
		if s.cutBeat == 1 {
			var dt uint16
			if s.stateTimer > 210 {
				dt = s.stateTimer - 210
			}
			// Accelerate smoothly along the catapult dock and launch off the right edge.
			shipX := int16(40) + int16(dt>>3) + int16((uint32(dt)*uint32(dt))>>7)
			if shipX < 340 {
				if dt >= 90 {
					pushSprite(out, shipX-26, 88, flameTile, sprSize2x1, 3, false, false, true)
				}
				pushSprite(out, shipX-14, 88, flameTile, sprSize2x1, 3, false, false, true)
				pushHero48x32(out, shipX, 76, shared.TileHeroMid, 1, true)
			}
		} else if s.cutBeat == 2 {
			bob := int16(sin16[(s.frame>>2)&15] >> 2)
			pushSprite(out, 96, 88+bob, flameTile, sprSize2x1, 3, false, false, true)
			pushSprite(out, 84, 88+bob, flameTile, sprSize2x1, 3, false, false, true)
			pushHero48x32(out, 110, 76+bob, shared.TileHeroMid, 1, true)
		}
		return

	case shared.StateTitle, shared.StateEnding:
		bob := int16(sin16[(s.frame>>3)&15] >> 1)
		baseY := int16(82) + bob
		pushSprite(out, 118, baseY+12, flameTile, sprSize2x1, 3, false, false, true)
		pushHero48x32(out, 132, baseY, shared.TileHeroMid, 1, true)
		pushSprite(out, 182, baseY+8, droneTile, sprSize2x2, 1, false, false, true)
		return

	case shared.StateGameOver:
		s.buildExplosionSprites(out, true)
		return
	}

	// Pause banner stays high-priority center screen whenever paused.
	if s.paused {
		pushSpriteTextLine(out, 104, radioMessages[shared.RadioPaused], 3, 20)
	}

	// 1. Enemy Projectiles (High Priority above Plane A foreground so incoming threats stay 100% visible!).
	orbTile := shared.TileBulletEnemy + uint16((s.frame>>2)&1)
	for i := 0; i < maxEnemyBullets; i++ {
		b := &s.eBullets[i]
		if !b.active {
			continue
		}
		prio := b.y >= 16
		if b.kind == 1 {
			pushSprite(out, b.x-4, b.y, shared.TileLaserBeam+2, sprSize2x1, 3, false, false, prio)
		} else {
			pushSprite(out, b.x, b.y, orbTile, sprSize1x1, 3, false, false, prio)
		}
	}

	// 2. Hero Starfighter + Re-Entry Bow-Shock Nose Shield + Charging Nose Vortex Aura + Thrusters.
	showHero := s.invulnTimer == 0 || s.playerHitFlash > 0 || (s.invulnTimer&2) == 0
	if showHero {
		heroTile := shared.TileHeroMid
		if s.playerBank < 0 {
			heroTile = shared.TileHeroUp
		} else if s.playerBank > 0 {
			heroTile = shared.TileHeroDown
		}
		if s.state == shared.StateAct2 && s.actPhase == 1 && s.reentryHeat >= 80 {
			if s.reentryHeat >= 128 || (s.frame&2) == 0 {
				noseTile := shared.TileReentryNose + uint16((s.frame>>1)&1)*8
				pushSprLow(out, s.playerX+22, s.playerY-8, noseTile, sprSize2x4, 3)
			}
		}

		// Charging Nose Vortex Aura (FX +216, 16x16) pulsing & spinning faster per chargeTier (1..3)!
		if s.chargeTimer >= 8 {
			var vPal uint8 = 1
			var vHF, vVF bool
			vx := s.playerX + 24
			vy := s.playerY
			switch {
			case s.chargeTier >= 3:
				vPal = 3
				vHF = (s.frame & 1) != 0
				vVF = (s.frame & 2) != 0
				if (s.frame & 4) == 0 {
					pushSprite(out, vx, vy, shared.TileDroneShield, sprSize2x2, 3, vHF, vVF, false)
				}
			case s.chargeTier == 2:
				vPal = 3
				vHF = (s.frame & 2) != 0
				vVF = (s.frame & 4) != 0
			case s.chargeTier == 1:
				if (s.frame & 4) == 0 {
					vPal = 3
				}
				vHF = (s.frame & 2) != 0
				vVF = (s.frame & 4) != 0
			default:
				vHF = (s.frame & 4) != 0
				vVF = (s.frame & 8) != 0
			}
			if s.chargeTier >= 1 || (s.frame&1) == 0 {
				pushSprite(out, vx, vy, shared.TileChgVortex, sprSize2x2, vPal, vHF, vVF, false)
			}
		}

		heroPal := uint8(1)
		if s.playerHitFlash > 0 && (s.playerHitFlash&2) != 0 {
			heroPal = 3
		} else if s.chargeTier >= 1 && (s.frame&2) == 0 {
			heroPal = 3
		}
		pushSprLow(out, s.playerX-16, s.playerY-8, heroTile, sprSize4x4, heroPal)
		pushSprLow(out, s.playerX+16, s.playerY-8, heroTile+16, sprSize2x4, heroPal)

		pushSprLow(out, s.playerX-30, s.playerY+4, flameTile, sprSize2x1, 3)
		if s.speedLevel >= 3 {
			pushSprLow(out, s.playerX-42, s.playerY+4, flameTile, sprSize2x1, 3)
		}
	}

	// 3. Gaiares-Style TOZ Siphon Drone + Defensive Block Flash + Siphon Energy Tether.
	if s.drone.state != shared.DroneOffline {
		dx, dy := s.drone.x, s.drone.y
		if s.droneBlockFlash > 0 {
			shieldTile := shared.TileDroneShield
			if s.droneBlockFlash >= 6 {
				shieldTile = shared.TileDroneShield + 4
			}
			pushSprite(out, dx-8, dy-8, shieldTile, sprSize2x2, 3, false, false, dy >= 24)
		} else if s.drone.state == shared.DroneLatched || s.drone.state == shared.DroneLatchedBoss {
			ringTile := shared.TileDroneShield + uint16((s.frame>>1)&1)*4
			pushSprLow(out, dx-8, dy-8, ringTile, sprSize2x2, 3)
			hx, hy := s.playerX+26, s.playerY+8
			mx1, my1 := (hx*3+dx)>>2, (hy*3+dy)>>2
			mx2, my2 := (hx+dx*3)>>2, (hy+dy*3)>>2
			tetherTile := shared.TileLaserBeam + 2
			if (s.frame & 2) == 0 {
				tetherTile = shared.TileLaserBeam
			}
			pushSprLow(out, mx1-8, my1-4, tetherTile, sprSize2x1, 3)
			pushSprLow(out, mx2-8, my2-4, tetherTile, sprSize2x1, 3)
		} else if s.drone.hasStolen && (s.frame&4) == 0 {
			pushSprLow(out, dx-8, dy-8, shared.TileDroneShield, sprSize2x2, 3)
		}

		dPal := uint8(1)
		if s.drone.state == shared.DroneLatched || s.drone.state == shared.DroneLatchedBoss || s.droneBlockFlash >= 5 {
			dPal = 3
		}
		pushSprLow(out, dx-8, dy-8, droneTile, sprSize2x2, dPal)
	}

	// 4. Sacrifice Bomb Shockwave Ring & Stage 3 Forked Lightning Bolts + Telegraph Markers.
	if s.bombWaveTimer > 0 {
		r := int16(24-s.bombWaveTimer) * 4
		pushSprite(out, s.bombX-16-r, s.bombY-16, shared.TileBombRing, sprSize4x4, 3, false, false, false)
		pushSprite(out, s.bombX-16+r, s.bombY-16, shared.TileBombRing, sprSize4x4, 3, true, false, false)
		pushSprite(out, s.bombX-16, s.bombY-16-r, shared.TileBombRing, sprSize4x4, 3, false, false, false)
		pushSprite(out, s.bombX-16, s.bombY-16+r, shared.TileBombRing, sprSize4x4, 3, false, true, false)
	}

	if s.lightningTimer > 0 && (s.state == shared.StateAct3 || s.state == shared.StateBoss) {
		if s.lightningTimer <= 12 {
			boltBase := shared.TileLightning + uint16((s.frame>>1)&1)*8
			flip := (s.frame & 1) != 0
			for ly := int16(16); ly < 208; ly += 32 {
				pushSprite(out, s.lightningX-8, ly, boltBase, sprSize2x4, 3, flip, false, true)
				flip = !flip
			}
		} else {
			blinkMask := uint8(4)
			if s.lightningTimer <= 24 {
				blinkMask = 2
			}
			if (s.lightningTimer & blinkMask) == 0 {
				pushSprite(out, s.lightningX-8, 18, shared.TileDroneShield+4, sprSize2x2, 3, false, false, true)
				pushSprite(out, s.lightningX-8, 196, shared.TileDroneShield+4, sprSize2x2, 3, false, false, true)
				pushSprite(out, s.lightningX-4, 108, shared.TileBulletOrbit, sprSize1x1, 3, false, false, true)
			}
		}
	}

	// 5. Pickups (Power & Shield Crystals).
	pTile := shared.TilePickupBase + uint16((s.frame>>3)&1)*4
	for i := 0; i < maxPickups; i++ {
		p := &s.pickups[i]
		if !p.active {
			continue
		}
		pal := uint8(3)
		if p.kind == pickupShield {
			pal = 1
		}
		pushSprLow(out, p.x-8, p.y-8, pTile, sprSize2x2, pal)
	}

	// 6. Fiery 3-Frame Explosions (combat blasts + Stage 1A station chain explosions).
	s.buildExplosionSprites(out, false)

	// 7. Massive 128x96 Dreadnought Boss with Destructible Wing Damage Feedback.
	if s.boss.active && (s.bossDyingTimer == 0 || (s.bossDyingTimer&2) == 0) {
		bPal := uint8(2)
		if s.boss.hitFlash > 0 && (s.boss.hitFlash&2) != 0 {
			bPal = 3
		}
		jx := int16(0)
		if s.bossDyingTimer > 0 {
			if (s.frame & 1) == 0 {
				jx = 2
			} else {
				jx = -2
			}
		}
		ox := s.boss.x - 64 + jx
		oy := s.boss.y - 48

		if s.boss.leftWingHP <= 0 && (s.frame&4) == 0 {
			et := shared.TileExpBase + 32
			if (s.frame & 8) == 0 {
				et = shared.TileExpBase + 16
			}
			pushSprite(out, s.boss.x-48, s.boss.y-42, et, sprSize4x4, 3, (s.frame&2) != 0, false, false)
		}
		if s.boss.rightWingHP <= 0 && (s.frame&4) != 0 {
			et := shared.TileExpBase + 32
			if (s.frame & 8) == 0 {
				et = shared.TileExpBase + 16
			}
			pushSprite(out, s.boss.x-48, s.boss.y+12, et, sprSize4x4, 3, false, (s.frame&2) != 0, false)
		}

		tile := shared.TileBossBase
		for sy := int16(0); sy < 96; sy += 32 {
			for sx := int16(0); sx < 128; sx += 32 {
				if sy == 0 && sx == 0 && s.boss.leftWingHP <= 0 {
					tile += 16
					continue
				}
				if sy == 64 && sx == 0 && s.boss.rightWingHP <= 0 {
					tile += 16
					continue
				}
				spPal := bPal
				if sy == 0 && sx <= 32 && s.boss.leftWingHP > 0 && s.boss.leftWingHP <= 12 && (s.frame&8) == 0 {
					spPal = 3
				} else if sy == 64 && sx <= 32 && s.boss.rightWingHP > 0 && s.boss.rightWingHP <= 12 && (s.frame&8) == 0 {
					spPal = 3
				}
				pushSprLow(out, ox+sx, oy+sy, tile, sprSize4x4, spPal)
				tile += 16
			}
		}
	}

	// 8. All 11 Distinct Enemy, Asteroid, Orbital Satellite & Station Turret Silhouettes.
	for i := 0; i < maxEnemies; i++ {
		e := &s.enemies[i]
		if !e.active {
			continue
		}
		pal := uint8(2)
		charging := (e.kind == enemyRailStriker || e.kind == enemyLaserSat) && e.chargeTimer > 0
		if e.hitFlash > 0 || (charging && (s.frame&2) == 0) {
			pal = 3
		}
		switch e.kind {
		case enemyInterceptor:
			pushSprLow(out, e.x-16, e.y-8, shared.TileEnemyBase, sprSize4x4, pal)
			pushSprLow(out, e.x+16, e.y-8, shared.TileEnemyBase+16, sprSize2x4, pal)

		case enemySpreadTurret:
			pushSprLow(out, e.x-8, e.y-8, shared.TileGunshipBase, sprSize4x4, pal)

		case enemyHomingDrone:
			st := shared.TileSeekerBase + uint16((s.frame>>2)&1)*4
			pushSprLow(out, e.x-4, e.y-4, st, sprSize2x2, pal)

		case enemyShieldCarrier:
			pushSprLow(out, e.x-8, e.y-8, shared.TileCarrierBase, sprSize4x4, pal)

		case enemyRailStriker:
			pushSprLow(out, e.x-8, e.y-4, shared.TileStrikerBase, sprSize4x2, pal)
			if e.chargeTimer > 0 && (s.frame&2) == 0 {
				pushSprLow(out, e.x-24, e.y, shared.TileLaserBeam, sprSize2x1, 3)
			}

		case enemyWreckage:
			hf := (e.phase & 16) != 0
			vf := (e.phase & 32) != 0
			pushSprite(out, e.x-8, e.y-8, shared.TileWreckBase, sprSize4x4, pal, hf, vf, false)

		case enemyAsteroidLarge:
			rot := (e.phase >> 4) & 7
			at := shared.TileAstLargeBase + uint16(rot&1)*16
			pushSprite(out, e.x-8, e.y-8, at, sprSize4x4, pal, (rot&2) != 0, (rot&4) != 0, false)

		case enemyAsteroidMed:
			rot := (e.phase >> 3) & 7
			at := shared.TileAstMedBase + uint16(rot&1)*4
			pushSprite(out, e.x-4, e.y-4, at, sprSize2x2, pal, (rot&2) != 0, (rot&4) != 0, false)

		case enemyLaserSat:
			lt := shared.TileLaserSatBase
			if e.chargeTimer > 0 {
				lt = shared.TileLaserSatBase + 16
				if e.chargeTimer < 16 || (s.frame&2) == 0 {
					pushSprLow(out, e.x-24, e.y+6, shared.TileLaserBeam, sprSize2x1, 3)
					pushSprLow(out, e.x-40, e.y+6, shared.TileLaserBeam, sprSize2x1, 3)
				}
			}
			pushSprLow(out, e.x-8, e.y-8, lt, sprSize4x4, pal)

		case enemyPodSat:
			pt := shared.TilePodSatBase + uint16((e.phase>>3)&1)*4
			pushSprite(out, e.x-4, e.y-4, pt, sprSize2x2, pal, (e.phase&16) != 0, false, false)

		case enemyStationTurret:
			vf := (e.flags & efTopMount) != 0
			pushSprite(out, e.x-8, e.y-8, shared.TileStationTurBase, sprSize4x4, pal, false, vf, false)
		}
	}

	// 9. Player Projectiles: Standard (kind 0..4) + 5 Distinct Multi-Tier Charged Shots (kind 5..9)!
	for i := 0; i < maxPlayerBullets; i++ {
		b := &s.pBullets[i]
		if !b.active {
			continue
		}
		switch b.kind {
		case 0, 1, 2, 3, 4:
			sp := bulletSpecs[b.kind]
			pushSprLow(out, b.x, b.y+int16(sp.yOff), sp.tile, sp.sizeBits, sp.pal)

		case bulletChargedPulse:
			pushSprLow(out, b.x, b.y-4, shared.TileChgPulse, sprSize4x2, 3)
			if b.tier >= 2 && b.x > s.playerX+24 {
				pushSprite(out, b.x-20, b.y-4, shared.TileChgPulse, sprSize4x2, 3, false, (s.frame&2) != 0, false)
			}

		case bulletChargedSpread:
			hf := (s.frame & 4) != 0
			vf := (s.frame & 8) != 0
			pushSprite(out, b.x-8, b.y-12, shared.TileChgSpread, sprSize4x4, 3, hf, vf, false)

		case bulletChargedHoming:
			pushSprLow(out, b.x-4, b.y-4, shared.TileChgHoming, sprSize4x2, 3)

		case bulletChargedOrbital:
			hf := s.sawPhase == 1 || s.sawPhase == 2
			vf := s.sawPhase == 2 || s.sawPhase == 3
			pushSprite(out, b.x-12, b.y-12, shared.TileChgOrbital, sprSize4x4, 3, hf, vf, false)

		case bulletChargedMega:
			vf := (s.frame & 2) != 0
			pushSprite(out, b.x, b.y-12, shared.TileChgMega, sprSize4x4, 3, false, vf, false)
			segs := uint8(1)
			if b.tier >= 3 {
				segs = 3
			} else if b.tier == 2 {
				segs = 2
			}
			minX := s.playerX + 16
			for seg := uint8(1); seg < segs; seg++ {
				sx := b.x - int16(seg)*18
				if sx < minX {
					break
				}
				pushSprite(out, sx, b.y-12, shared.TileChgMega, sprSize4x4, 3, false, !vf, false)
			}

		default:
			sp := bulletSpecs[0]
			pushSprLow(out, b.x, b.y+int16(sp.yOff), sp.tile, sp.sizeBits, sp.pal)
		}
	}

	// 10. Radio Callout Banner on hardware sprites (high priority, <= 18 glyphs/line).
	if !s.paused && s.radioTimer > 0 && s.radioID != shared.RadioNone && int(s.radioID) < len(radioMessages) && out.SpriteCount < 64 {
		buildRadioBannerSprites(out, radioMessages[s.radioID])
	}
}

func (s *Sim) buildExplosionSprites(out *shared.FramePacket, prio bool) {
	for i := 0; i < maxStationExp; i++ {
		se := &s.stationExplosions[i]
		if !se.active {
			continue
		}
		et := explosionFrameTile(se.timer)
		pushSprite(out, se.x-16, se.y-16, et, sprSize4x4, 3, (i&1) != 0, false, prio)
	}
	for i := 0; i < maxExplosions; i++ {
		ex := &s.explosions[i]
		if !ex.active {
			continue
		}
		et := explosionFrameTile(ex.timer)
		pushSprite(out, ex.x-16, ex.y-16, et, sprSize4x4, 3, false, false, prio)
	}
}

func explosionFrameTile(timer uint8) uint16 {
	if timer > 10 {
		return shared.TileExpBase
	}
	if timer > 5 {
		return shared.TileExpBase + 16
	}
	return shared.TileExpBase + 32
}

func buildRadioBannerSprites(out *shared.FramePacket, msg string) {
	if len(msg) == 0 {
		return
	}
	nonSpace := 0
	for i := 0; i < len(msg); i++ {
		if msg[i] != ' ' {
			nonSpace++
		}
	}
	if nonSpace <= 18 && len(msg) <= 24 {
		pushSpriteTextLine(out, 206, msg, 3, 18)
		return
	}
	mid := len(msg) >> 1
	split := -1
	bestDist := len(msg)
	for i := 1; i < len(msg)-1; i++ {
		if msg[i] == ' ' {
			d := i - mid
			if d < 0 {
				d = -d
			}
			if d < bestDist {
				bestDist = d
				split = i
			}
		}
	}
	if split < 0 {
		pushSpriteTextLine(out, 206, msg, 3, 18)
		return
	}
	pushSpriteTextLine(out, 198, msg[:split], 3, 18)
	pushSpriteTextLine(out, 208, msg[split+1:], 3, 18)
}

func pushSpriteTextLine(out *shared.FramePacket, y int16, s string, pal uint8, maxGlyphs int) {
	if len(s) == 0 || out.SpriteCount >= shared.MaxSprites {
		return
	}
	visLen := 0
	glyphs := 0
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' {
			if glyphs >= maxGlyphs {
				break
			}
			glyphs++
		}
		visLen = i + 1
	}
	widthPx := int16(visLen) << 3
	startX := (int16(shared.ScreenWidth) - widthPx) >> 1
	if startX < 8 {
		startX = 8
	}
	for i := 0; i < visLen && out.SpriteCount < shared.MaxSprites; i++ {
		idx, ok := fontGlyphIndex(s[i])
		if !ok {
			continue
		}
		pushSprite(out, startX+int16(i<<3), y, shared.TileFontBase+idx, sprSize1x1, pal, false, false, true)
	}
}

func fontGlyphIndex(ch byte) (uint16, bool) {
	switch {
	case ch >= '0' && ch <= '9':
		return uint16(ch - '0'), true
	case ch >= 'A' && ch <= 'Z':
		return uint16(10 + ch - 'A'), true
	case ch == ':':
		return 36, true
	case ch == '-':
		return 37, true
	case ch == '!':
		return 38, true
	case ch == '.':
		return 39, true
	case ch == '/':
		return 40, true
	case ch == '[':
		return 41, true
	case ch == ']':
		return 42, true
	case ch == '=':
		return 43, true
	default:
		return 0, false
	}
}
