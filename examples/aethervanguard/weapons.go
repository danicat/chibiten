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

// WeaponKind identifies the player's active weapon stolen via the Siphon Drone.
type WeaponKind uint8

const (
	weaponPulse    WeaponKind = 0 // Rapid plasma lances (LV1..3: twin/triple/quad)
	weaponSpread   WeaponKind = 1 // Wide fan shot (LV1..3: 3-way/5-way/7-way)
	weaponHoming   WeaponKind = 2 // Target-seeking plasma torpedoes (LV1..3)
	weaponOrbital  WeaponKind = 3 // Orbiting energy pods + beam (LV1..3)
	weaponMegaBeam WeaponKind = 4 // Stolen Dreadnought Boss piercing hyper-beam!
)

// DroneState tracks the Gaiares-style Siphon Drone lifecycle.
type DroneState uint8

const (
	droneDocked      DroneState = 0
	droneLaunching   DroneState = 1
	droneLatched     DroneState = 2
	droneReturning   DroneState = 3
	droneLatchedBoss DroneState = 4
)

// SiphonDrone latches onto enemies to steal their weapon signature.
type SiphonDrone struct {
	state       DroneState
	x           int16
	y           int16
	vx          int16
	vy          int16
	targetIdx   int8
	latchTimer  uint8
	stolenKind  WeaponKind
	hasStolen   bool
	orbAngleIdx uint8
}

// Bullet represents a player or enemy projectile (fixed-point 8.4 px/frame not needed;
// integer pixel coords with 1-px step + fractional accumulator keep WRAM tiny).
type Bullet struct {
	active bool
	kind   uint8 // 0=pulse, 1=spread, 2=homing, 3=orbital, 4=enemy
	x      int16
	y      int16
	vx     int8
	vy     int8
	dmg    uint8
	ttl    uint8
}

const (
	maxPlayerBullets = 24
	maxEnemyBullets  = 20
)

// 16-entry sin table scaled to -12..+12 for orbital drone & wave motion.
var sin16 = [16]int8{
	0, 5, 8, 11, 12, 11, 8, 5,
	0, -5, -8, -11, -12, -11, -8, -5,
}

func (g *aetherGame) spawnPlayerBullet(x, y int16, vx, vy int8, kind, dmg uint8) {
	for i := 0; i < maxPlayerBullets; i++ {
		if !g.pBullets[i].active {
			g.pBullets[i] = Bullet{
				active: true,
				kind:   kind,
				x:      x,
				y:      y,
				vx:     vx,
				vy:     vy,
				dmg:    dmg,
				ttl:    90,
			}
			return
		}
	}
}

func (g *aetherGame) spawnEnemyBullet(x, y int16, vx, vy int8) {
	for i := 0; i < maxEnemyBullets; i++ {
		if !g.eBullets[i].active {
			g.eBullets[i] = Bullet{
				active: true,
				kind:   4,
				x:      x,
				y:      y,
				vx:     vx,
				vy:     vy,
				dmg:    1,
				ttl:    120,
			}
			return
		}
	}
}

func (g *aetherGame) fireActiveWeapon() {
	if g.fireCooldown > 0 {
		return
	}
	px := g.playerX + 16
	py := g.playerY + 4
	lv := g.weaponLevel
	if lv < 1 {
		lv = 1
	}

	switch g.weapon {
	case weaponPulse:
		g.spawnPlayerBullet(px, py-4, 7, 0, uint8(weaponPulse), 2)
		g.spawnPlayerBullet(px, py+6, 7, 0, uint8(weaponPulse), 2)
		if lv >= 2 {
			g.spawnPlayerBullet(px+4, py+1, 8, 0, uint8(weaponPulse), 2)
		}
		if lv >= 3 {
			g.spawnPlayerBullet(px-2, py-10, 7, -1, uint8(weaponPulse), 2)
			g.spawnPlayerBullet(px-2, py+12, 7, 1, uint8(weaponPulse), 2)
		}
		g.fireCooldown = 7
	case weaponSpread:
		g.spawnPlayerBullet(px, py, 6, 0, uint8(weaponSpread), 2)
		g.spawnPlayerBullet(px, py-3, 5, -2, uint8(weaponSpread), 2)
		g.spawnPlayerBullet(px, py+3, 5, 2, uint8(weaponSpread), 2)
		if lv >= 2 {
			g.spawnPlayerBullet(px-2, py-6, 5, -3, uint8(weaponSpread), 2)
			g.spawnPlayerBullet(px-2, py+6, 5, 3, uint8(weaponSpread), 2)
		}
		if lv >= 3 {
			g.spawnPlayerBullet(px-4, py-8, 4, -4, uint8(weaponSpread), 2)
			g.spawnPlayerBullet(px-4, py+8, 4, 4, uint8(weaponSpread), 2)
		}
		g.fireCooldown = 9
	case weaponHoming:
		g.spawnPlayerBullet(px, py-6, 4, -2, uint8(weaponHoming), 3)
		g.spawnPlayerBullet(px, py+6, 4, 2, uint8(weaponHoming), 3)
		if lv >= 2 {
			g.spawnPlayerBullet(px+2, py, 5, 0, uint8(weaponHoming), 3)
		}
		if lv >= 3 {
			g.spawnPlayerBullet(px-4, py-10, 3, -3, uint8(weaponHoming), 3)
			g.spawnPlayerBullet(px-4, py+10, 3, 3, uint8(weaponHoming), 3)
		}
		g.fireCooldown = 10
	case weaponOrbital:
		g.spawnPlayerBullet(px, py, 7, 0, uint8(weaponOrbital), 2)
		idx := (g.frame >> 2) & 15
		ox := int16(sin16[(idx+4)&15])
		oy := int16(sin16[idx])
		g.spawnPlayerBullet(g.playerX+6+ox, g.playerY+4+oy, 6, 0, uint8(weaponOrbital), 2)
		g.spawnPlayerBullet(g.playerX+6-ox, g.playerY+4-oy, 6, 0, uint8(weaponOrbital), 2)
		if lv >= 2 {
			g.spawnPlayerBullet(g.playerX+6+oy, g.playerY+4-ox, 6, 0, uint8(weaponOrbital), 3)
		}
		if lv >= 3 {
			g.spawnPlayerBullet(g.playerX+6-oy, g.playerY+4+ox, 6, 0, uint8(weaponOrbital), 3)
		}
		g.fireCooldown = 8
	case weaponMegaBeam:
		// Stolen Dreadnought Boss weapon: massive piercing hyper-beam volley!
		dmg := uint8(4 + lv)
		g.spawnPlayerBullet(px+4, py-2, 8, 0, uint8(weaponMegaBeam), dmg)
		if lv >= 2 {
			g.spawnPlayerBullet(px, py-12, 8, 0, uint8(weaponMegaBeam), dmg)
			g.spawnPlayerBullet(px, py+10, 8, 0, uint8(weaponMegaBeam), dmg)
		}
		if lv >= 3 {
			g.spawnPlayerBullet(px-2, py-18, 7, -1, uint8(weaponMegaBeam), dmg)
			g.spawnPlayerBullet(px-2, py+16, 7, 1, uint8(weaponMegaBeam), dmg)
		}
		g.fireCooldown = 9
	}
	g.playSFXLaser()
}

func (g *aetherGame) triggerSiphonDrone() {
	d := &g.drone
	switch d.state {
	case droneDocked:
		d.state = droneLaunching
		d.x = g.playerX + 12
		d.y = g.playerY + 4
		d.vx = 5
		d.vy = 0
		d.targetIdx = -1
		d.latchTimer = 0
		d.hasStolen = false
		g.playSFXSiphon()
	case droneLaunching, droneLatched, droneLatchedBoss:
		// Manual recall brings the drone straight back.
		d.state = droneReturning
		d.targetIdx = -1
	}
}

func (g *aetherGame) updateSiphonDrone() {
	d := &g.drone
	d.orbAngleIdx = uint8((g.frame >> 2) & 15)

	switch d.state {
	case droneDocked:
		d.x = g.playerX - 10
		d.y = g.playerY + 4 + int16(sin16[d.orbAngleIdx]>>2)

	case droneLaunching:
		// Steer toward the nearest live enemy or the Dreadnought Boss core!
		best := int8(-1)
		bestDist := int16(32000)
		var targetX, targetY int16
		hasTarget := false
		for i := 0; i < maxEnemies; i++ {
			if !g.enemies[i].active {
				continue
			}
			dx := g.enemies[i].x - d.x
			dy := g.enemies[i].y - d.y
			dist := abs16(dx) + abs16(dy)
			if dist < bestDist {
				bestDist = dist
				best = int8(i)
				targetX = g.enemies[i].x
				targetY = g.enemies[i].y
				hasTarget = true
			}
		}
		if g.state == stateBoss && g.boss.active {
			dx := g.boss.x - d.x
			dy := g.boss.y - d.y
			dist := abs16(dx) + abs16(dy)
			if !hasTarget || dist < bestDist {
				best = -2 // Boss core target
				targetX = g.boss.x
				targetY = g.boss.y
				hasTarget = true
			}
		}
		if hasTarget {
			if targetY > d.y+2 {
				d.vy = 2
			} else if targetY < d.y-2 {
				d.vy = -2
			} else {
				d.vy = 0
			}
			if targetX < d.x-4 {
				d.vx = -3
			} else {
				d.vx = 5
			}
		}
		d.x += d.vx
		d.y += d.vy

		// Check latch onto Dreadnought Boss reactor core -> steal MEGA BEAM!
		if g.state == stateBoss && g.boss.active && best == -2 {
			if abs16(d.x-g.boss.x) < 36 && abs16(d.y-g.boss.y) < 32 {
				d.state = droneLatchedBoss
				d.targetIdx = -2
				d.latchTimer = 20
				d.stolenKind = weaponMegaBeam
				g.playSFXSiphon()
				return
			}
		}

		// Check latch onto any regular enemy.
		for i := 0; i < maxEnemies; i++ {
			e := &g.enemies[i]
			if !e.active {
				continue
			}
			if abs16(d.x-e.x) < 20 && abs16(d.y-e.y) < 18 {
				d.state = droneLatched
				d.targetIdx = int8(i)
				d.latchTimer = 16
				d.stolenKind = weaponForEnemyKind(e.kind)
				g.playSFXSiphon()
				return
			}
		}

		// Out of bounds -> return to ship.
		if d.x > 304 || d.x < 4 || d.y < 16 || d.y > 208 {
			d.state = droneReturning
		}

	case droneLatched:
		idx := d.targetIdx
		if idx < 0 || int(idx) >= maxEnemies || !g.enemies[idx].active {
			d.state = droneReturning
			d.targetIdx = -1
			return
		}
		e := &g.enemies[idx]
		d.x = e.x - 4
		d.y = e.y + 4
		if d.latchTimer > 0 {
			d.latchTimer--
		}
		if d.latchTimer == 0 {
			d.hasStolen = true
			d.state = droneReturning
			d.targetIdx = -1
			g.damageEnemy(int(idx), 4)
			g.playSFXSiphon()
		}

	case droneLatchedBoss:
		if g.state != stateBoss || !g.boss.active {
			d.state = droneReturning
			d.targetIdx = -1
			return
		}
		d.x = g.boss.x - 12
		d.y = g.boss.y
		if d.latchTimer > 0 {
			d.latchTimer--
		}
		if d.latchTimer == 0 {
			d.hasStolen = true
			d.state = droneReturning
			d.targetIdx = -1
			// Siphoning the Boss core shocks it for 5 damage and steals MEGA BEAM!
			g.boss.hitFlash = 10
			if g.boss.coreHP > 5 {
				g.boss.coreHP -= 5
			}
			g.hudDirty = true
			g.playSFXSiphon()
		}

	case droneReturning:
		tx := g.playerX - 8
		ty := g.playerY + 4
		if d.x < tx-5 {
			d.x += 5
		} else if d.x > tx+5 {
			d.x -= 5
		} else {
			d.x = tx
		}
		if d.y < ty-5 {
			d.y += 5
		} else if d.y > ty+5 {
			d.y -= 5
		} else {
			d.y = ty
		}
		if abs16(d.x-tx) <= 6 && abs16(d.y-ty) <= 6 {
			d.state = droneDocked
			if d.hasStolen {
				d.hasStolen = false
				if g.weapon == d.stolenKind {
					if g.weaponLevel < 3 {
						g.weaponLevel++
					}
				} else {
					g.weapon = d.stolenKind
					g.weaponLevel = 1
				}
				g.siphonSteals++
				g.addScore(300)
				g.hudDirty = true
				g.playSFXSiphon()
			}
		}
	}
}

func (g *aetherGame) updateBullets() {
	for i := 0; i < maxPlayerBullets; i++ {
		b := &g.pBullets[i]
		if !b.active {
			continue
		}
		// Homing missiles steer toward nearest enemy or boss.
		if b.kind == uint8(weaponHoming) && (g.frame&1) == 0 {
			tx, ty, ok := g.nearestHostile(b.x, b.y)
			if ok {
				if ty > b.y+3 && b.vy < 4 {
					b.vy++
				} else if ty < b.y-3 && b.vy > -4 {
					b.vy--
				}
				if tx > b.x && b.vx < 6 {
					b.vx++
				}
			}
		}
		b.x += int16(b.vx)
		b.y += int16(b.vy)
		if b.ttl > 0 {
			b.ttl--
		}
		if b.ttl == 0 || b.x > 320 || b.x < -8 || b.y < 12 || b.y > 220 {
			b.active = false
		}
	}

	for i := 0; i < maxEnemyBullets; i++ {
		b := &g.eBullets[i]
		if !b.active {
			continue
		}
		b.x += int16(b.vx)
		b.y += int16(b.vy)
		if b.ttl > 0 {
			b.ttl--
		}
		if b.ttl == 0 || b.x < -8 || b.x > 328 || b.y < 12 || b.y > 224 {
			b.active = false
			continue
		}
		// Player hitbox check.
		if g.invulnTimer == 0 && abs16(b.x-(g.playerX+8)) < 8 && abs16(b.y-(g.playerY+8)) < 8 {
			b.active = false
			g.hitPlayer()
		}
	}
}

func (g *aetherGame) nearestHostile(x, y int16) (int16, int16, bool) {
	bestDist := int16(32000)
	var bx, by int16
	found := false

	for i := 0; i < maxEnemies; i++ {
		if !g.enemies[i].active {
			continue
		}
		d := abs16(g.enemies[i].x-x) + abs16(g.enemies[i].y-y)
		if d < bestDist {
			bestDist = d
			bx = g.enemies[i].x + 8
			by = g.enemies[i].y + 8
			found = true
		}
	}
	if g.state == stateBoss && g.boss.active {
		d := abs16(g.boss.x-x) + abs16(g.boss.y-y)
		if d < bestDist {
			bx = g.boss.x + 16
			by = g.boss.y + 16
			found = true
		}
	}
	return bx, by, found
}

func weaponForEnemyKind(k EnemyKind) WeaponKind {
	switch k {
	case enemySpreadTurret, enemyRailStriker:
		return weaponSpread
	case enemyHomingDrone:
		return weaponHoming
	case enemyShieldCarrier:
		return weaponOrbital
	default:
		return weaponPulse
	}
}

func abs16(v int16) int16 {
	if v < 0 {
		return -v
	}
	return v
}
