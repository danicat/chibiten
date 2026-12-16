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

// Charged weapon projectile kinds (Bullet.kind 5..9 map 1:1 to WeaponKind + 5).
const (
	bulletChargedPulse   uint8 = 5 // Plasma Rail Lance (32x16, FX +152)
	bulletChargedSpread  uint8 = 6 // Starburst Fireball Nova (32x32, FX +160)
	bulletChargedHoming  uint8 = 7 // Macross Seeker Swarm (32x16, FX +176)
	bulletChargedOrbital uint8 = 8 // Giant Orbital Saw Ring (32x32, FX +184)
	bulletChargedMega    uint8 = 9 // Colossal Giga Cannon (32x32, FX +200; single entity chained by tier)

	// Multi-tier B-button charge thresholds (60 FPS).
	chargeTier1Frames uint8 = 24
	chargeTier2Frames uint8 = 54
	chargeTier3Frames uint8 = 90
)

type siphonDrone struct {
	x           int16
	y           int16
	vx          int16
	vy          int16
	state       uint8
	targetIdx   int8
	latchTimer  uint8
	stolenKind  uint8
	hasStolen   bool
	orbAngleIdx uint8
}

// Bullet is laid out as EXACTLY 16 bytes on both host Go and 68000 (LSL #4 stride, zero MULU).
type Bullet struct {
	x      int16
	y      int16
	active bool
	vx     int8
	vy     int8
	kind   uint8
	dmg    uint8
	ttl    uint8
	pierce bool
	tier   uint8
	age    uint8
	phase  uint8
	_      [2]byte
}

// enemyAABB caches precomputed enemy hitboxes once per frame (EXACTLY 16 bytes, LSL #4 stride),
// eliminating the 296-cycle multi-return enemyCenterAndRadius call inside O(N*M) combat loops.
type enemyAABB struct {
	cx         int16
	cy         int16
	rx         int16
	ry         int16
	active     bool
	siphonable bool
	_          [6]byte
}

const (
	maxPlayerBullets = 20
	maxEnemyBullets  = 24
)

var sin16 = [16]int8{
	0, 3, 6, 7, 8, 7, 6, 3,
	0, -3, -6, -7, -8, -7, -6, -3,
}

func (s *Sim) setEnemyAABB(idx int) {
	e := &s.enemies[idx]
	if !e.active {
		s.enemyBoxes[idx].active = false
		return
	}
	cx, cy, rx, ry := enemyCenterAndRadius(e)
	s.enemyBoxes[idx] = enemyAABB{
		cx:         cx,
		cy:         cy,
		rx:         rx,
		ry:         ry,
		active:     true,
		siphonable: isSiphonable(e.kind),
	}
}

// refreshEnemyAABBs precomputes all active enemy AABBs once per frame into s.enemyBoxes.
func (s *Sim) refreshEnemyAABBs() {
	for i := 0; i < maxEnemies; i++ {
		s.setEnemyAABB(i)
	}
}

func (s *Sim) spawnPlayerBullet(x, y int16, vx, vy int8, kind, dmg uint8, pierce bool) {
	s.spawnPlayerBulletEx(x, y, vx, vy, kind, dmg, 85, 0, 0, pierce, false)
}

func (s *Sim) spawnPlayerBulletEx(x, y int16, vx, vy int8, kind, dmg, ttl, tier, phase uint8, pierce, priority bool) {
	slot := -1
	evict := -1
	for i := 0; i < maxPlayerBullets; i++ {
		if !s.pBullets[i].active {
			slot = i
			break
		}
		if priority && evict < 0 && s.pBullets[i].kind < bulletChargedPulse {
			evict = i
		}
	}
	if slot < 0 {
		slot = evict
	}
	if slot < 0 {
		return
	}
	s.pBullets[slot] = Bullet{
		x:      x,
		y:      y,
		active: true,
		vx:     vx,
		vy:     vy,
		kind:   kind,
		dmg:    dmg,
		ttl:    ttl,
		pierce: pierce,
		tier:   tier,
		age:    0,
		phase:  phase,
	}
}

func (s *Sim) spawnEnemyBullet(x, y int16, vx, vy int8) {
	s.spawnEnemyBulletKind(x, y, vx, vy, 0)
}

func (s *Sim) spawnEnemyBulletKind(x, y int16, vx, vy int8, kind uint8) {
	for i := 0; i < maxEnemyBullets; i++ {
		if !s.eBullets[i].active {
			s.eBullets[i] = Bullet{
				x:      x,
				y:      y,
				active: true,
				vx:     vx,
				vy:     vy,
				kind:   kind,
				dmg:    1,
				ttl:    120,
			}
			return
		}
	}
}

type shotSpec struct {
	minLv  uint8
	dx, dy int8
	vx, vy int8
}

var (
	pulseShots = [3]shotSpec{
		{1, 0, -2, 9, 0},
		{2, 0, 6, 9, 0},
		{3, 4, 2, 10, 0},
	}
	spreadShots = [5]shotSpec{
		{1, 0, 0, 8, 0},
		{1, 0, -2, 7, -2},
		{1, 0, 2, 7, 2},
		{2, 0, -4, 6, -3},
		{3, 0, 4, 6, 3},
	}
	homingShots = [3]shotSpec{
		{1, 0, 0, 5, 0},
		{2, -4, -8, 4, -2},
		{3, -4, 8, 4, 2},
	}
	megaShots = [3]shotSpec{
		{1, 2, 0, 10, 0},
		{2, 0, -6, 10, 0},
		{3, 0, 6, 10, 0},
	}
)

func (s *Sim) fireShotTable(px, py int16, lv, kind, dmg uint8, pierce bool, table []shotSpec) {
	for i := 0; i < len(table); i++ {
		sp := table[i]
		if lv >= sp.minLv {
			s.spawnPlayerBullet(px+int16(sp.dx), py+int16(sp.dy), sp.vx, sp.vy, kind, dmg, pierce)
		}
	}
}

func (s *Sim) fireActiveWeapon() {
	if s.fireCooldown > 0 {
		return
	}
	// Collect-first invariant: never fire an unowned weapon.
	if (s.weaponMask&(1<<s.weapon)) == 0 || s.weaponLevels[s.weapon] == 0 {
		s.weapon = shared.WeaponPulse
		s.weaponMask |= 1 << shared.WeaponPulse
		if s.weaponLevels[shared.WeaponPulse] == 0 {
			s.weaponLevels[shared.WeaponPulse] = 1
		}
	}

	px := s.playerX + 24
	py := s.playerY + 5
	lv := s.weaponLevels[s.weapon]

	switch s.weapon {
	case shared.WeaponPulse:
		s.fireShotTable(px, py, lv, shared.WeaponPulse, 2, false, pulseShots[:])
		s.fireCooldown = 7
		s.playWeaponShotSFX(shared.PCMSFXPulseShot)
	case shared.WeaponSpread:
		s.fireShotTable(px, py, lv, shared.WeaponSpread, 2, false, spreadShots[:])
		s.fireCooldown = 9
		s.playWeaponShotSFX(shared.PCMSFXSpreadShot)
	case shared.WeaponHoming:
		s.fireShotTable(px, py, lv, shared.WeaponHoming, 3, false, homingShots[:])
		s.fireCooldown = 11
		s.playWeaponShotSFX(shared.PCMSFXHomingShot)
	case shared.WeaponOrbital:
		pcx, pcy := s.playerCenterX(), s.playerCenterY()
		s.spawnPlayerBullet(px, py, 8, 0, shared.WeaponOrbital, 2, false)
		idx := (s.frame >> 2) & 15
		ox := int16(sin16[(idx+4)&15])
		oy := int16(sin16[idx])
		s.spawnPlayerBullet(pcx+ox, pcy-4+oy, 6, 0, shared.WeaponOrbital, 2, false)
		s.spawnPlayerBullet(pcx-ox, pcy-4-oy, 6, 0, shared.WeaponOrbital, 2, false)
		if lv >= 2 {
			s.spawnPlayerBullet(pcx+oy, pcy-4-ox, 6, 0, shared.WeaponOrbital, 3, false)
		}
		if lv >= 3 {
			s.spawnPlayerBullet(pcx-oy, pcy-4+ox, 6, 0, shared.WeaponOrbital, 3, false)
		}
		s.fireCooldown = 9
		s.playWeaponShotSFX(shared.PCMSFXOrbitalShot)
	case shared.WeaponMegaBeam:
		s.fireShotTable(px, py, lv, shared.WeaponMegaBeam, 4+lv, true, megaShots[:])
		s.fireCooldown = 9
		s.playWeaponShotSFX(shared.PCMSFXMegaShot)
	}
}

// Macross Seeker Swarm initial launch fan-out vectors (8-missile full Tier 3 salvo).
var (
	macrossVX = [8]int8{4, 5, 4, 3, 3, 2, 2, 5}
	macrossVY = [8]int8{-3, 0, 3, -5, 5, -4, 4, -1}
	macrossDY = [8]int8{-6, 0, 6, -12, 12, -9, 9, -3}
)

// fireChargeBlast releases a distinct weapon-specific charged shot scaled by s.chargeTier (1..3).
func (s *Sim) fireChargeBlast() {
	tier := s.chargeTier
	if tier < 1 {
		return
	}
	if tier > 3 {
		tier = 3
	}

	px := s.playerX + 24
	py := s.playerY + 4

	switch s.weapon {
	case shared.WeaponPulse:
		switch tier {
		case 1:
			s.spawnPlayerBulletEx(px, py-4, 11, 0, bulletChargedPulse, 9, 44, 1, 0, true, true)
		case 2:
			s.spawnPlayerBulletEx(px, py-10, 11, 0, bulletChargedPulse, 10, 46, 2, 0, true, true)
			s.spawnPlayerBulletEx(px, py+6, 11, 0, bulletChargedPulse, 10, 46, 2, 0, true, true)
		default:
			s.spawnPlayerBulletEx(px+4, py-2, 12, 0, bulletChargedPulse, 12, 48, 3, 0, true, true)
			s.spawnPlayerBulletEx(px, py-14, 12, 0, bulletChargedPulse, 10, 48, 3, 0, true, true)
			s.spawnPlayerBulletEx(px, py+10, 12, 0, bulletChargedPulse, 10, 48, 3, 0, true, true)
			s.flashTimer = 4
		}

	case shared.WeaponSpread:
		switch tier {
		case 1:
			s.spawnPlayerBulletEx(px, py-8, 6, 0, bulletChargedSpread, 7, 52, 1, 0, false, true)
		case 2:
			s.spawnPlayerBulletEx(px, py-14, 6, -1, bulletChargedSpread, 8, 52, 2, 0, false, true)
			s.spawnPlayerBulletEx(px, py+2, 6, 1, bulletChargedSpread, 8, 52, 2, 0, false, true)
		default:
			s.spawnPlayerBulletEx(px+4, py-8, 7, 0, bulletChargedSpread, 9, 56, 3, 0, false, true)
			s.spawnPlayerBulletEx(px, py-18, 6, -2, bulletChargedSpread, 9, 56, 3, 0, false, true)
			s.spawnPlayerBulletEx(px, py+4, 6, 2, bulletChargedSpread, 9, 56, 3, 0, false, true)
			s.flashTimer = 4
		}

	case shared.WeaponHoming:
		count := 3
		dmg := uint8(6)
		if tier == 2 {
			count = 5
			dmg = 7
		} else if tier >= 3 {
			count = 8
			dmg = 7
			s.flashTimer = 4
		}
		for i := 0; i < count; i++ {
			s.spawnPlayerBulletEx(px-4, py+int16(macrossDY[i]), macrossVX[i], macrossVY[i],
				bulletChargedHoming, dmg, 96, tier, uint8(i), false, true)
		}

	case shared.WeaponOrbital:
		oy := py
		if oy < 44 {
			oy = 44
		} else if oy > 184 {
			oy = 184
		}
		switch tier {
		case 1:
			s.spawnPlayerBulletEx(px, oy-8, 4, 0, bulletChargedOrbital, 7, 76, 1, 0, true, true)
		case 2:
			s.spawnPlayerBulletEx(px, oy-14, 4, 0, bulletChargedOrbital, 8, 84, 2, 0, true, true)
			s.spawnPlayerBulletEx(px, oy+2, 4, 0, bulletChargedOrbital, 8, 84, 2, 16, true, true)
		default:
			s.spawnPlayerBulletEx(px+4, oy-12, 3, 0, bulletChargedOrbital, 9, 96, 3, 0, true, true)
			s.spawnPlayerBulletEx(px-4, oy-20, 3, 0, bulletChargedOrbital, 9, 96, 3, 8, true, true)
			s.spawnPlayerBulletEx(px+4, oy+4, 3, 0, bulletChargedOrbital, 9, 96, 3, 16, true, true)
			s.spawnPlayerBulletEx(px-4, oy-4, 3, 0, bulletChargedOrbital, 9, 96, 3, 24, true, true)
			s.flashTimer = 4
		}

	case shared.WeaponMegaBeam:
		dmg := uint8(8)
		vx := int8(10)
		ttl := uint8(40)
		if tier == 2 {
			dmg = 9
			ttl = 48
		} else if tier >= 3 {
			dmg = 11
			vx = 11
			ttl = 58
			s.flashTimer = 6
		}
		s.spawnPlayerBulletEx(px, py-10, vx, 0, bulletChargedMega, dmg, ttl, tier, 0, true, true)
	}

	if tier >= 3 {
		s.shakeTimer = 8
		s.sfx.Play(1, shared.PCMSFXChargeUlt, 0xFF, pcmPanCenter)
	} else {
		s.shakeTimer = 4
		s.sfx.Play(1, shared.PCMSFXChargeLv1, 0xEC, pcmPanCenter)
	}
}

func (s *Sim) burstNovaBullet(b *Bullet) {
	if b.phase != 0 {
		return
	}
	b.phase = 1
	cx := b.x + 12
	cy := b.y + 12
	s.spawnExplosion(cx, cy)

	s.spawnPlayerBullet(cx, cy, 8, 0, shared.WeaponSpread, 4, false)
	s.spawnPlayerBullet(cx, cy-4, 7, -3, shared.WeaponSpread, 4, false)
	s.spawnPlayerBullet(cx, cy+4, 7, 3, shared.WeaponSpread, 4, false)
	if b.tier >= 2 {
		s.spawnPlayerBullet(cx, cy-6, 5, -5, shared.WeaponSpread, 4, false)
		s.spawnPlayerBullet(cx, cy+6, 5, 5, shared.WeaponSpread, 4, false)
	}
	if b.tier >= 3 {
		s.spawnPlayerBullet(cx-4, cy, -5, -4, shared.WeaponSpread, 5, false)
		s.spawnPlayerBullet(cx-4, cy, -5, 4, shared.WeaponSpread, 5, false)
	}
}

func (s *Sim) triggerSiphonDrone() {
	d := &s.drone
	switch d.state {
	case shared.DroneDocked:
		d.state = shared.DroneLaunching
		d.x = s.playerX + 34
		d.y = s.playerY + 8
		d.vx = 6
		d.vy = 0
		d.targetIdx = -1
		d.latchTimer = 0
		d.hasStolen = false
		s.sfx.PlayPanned(1, shared.PCMSFXSiphonLaunch, 0xE0, d.x)
	case shared.DroneLaunching, shared.DroneLatched, shared.DroneLatchedBoss:
		d.state = shared.DroneReturning
		d.targetIdx = -1
	}
}

func (s *Sim) updateSiphonDrone() {
	if s.droneBlockFlash > 0 {
		s.droneBlockFlash--
	}
	if s.droneBlockSFXCD > 0 {
		s.droneBlockSFXCD--
	}

	d := &s.drone
	if d.state == shared.DroneOffline {
		return
	}
	d.orbAngleIdx = uint8((s.frame >> 2) & 15)

	switch d.state {
	case shared.DroneDocked:
		d.x = s.playerX + 34
		d.y = s.playerY + 8 + int16(sin16[d.orbAngleIdx]>>2)

	case shared.DroneLaunching:
		if tx, ty, ok := s.nearestSiphonableHostile(d.x, d.y); ok {
			if ty > d.y+3 {
				d.vy = 3
			} else if ty < d.y-3 {
				d.vy = -3
			} else {
				d.vy = 0
			}
			if tx < d.x-4 {
				d.vx = -3
			} else {
				d.vx = 6
			}
		} else {
			d.vx = 6
			d.vy = 0
		}
		d.x += d.vx
		d.y += d.vy

		// Latch onto Boss exposed core -> steal MEGA BEAM!
		if s.state == shared.StateBoss && s.boss.active && s.bossDyingTimer == 0 &&
			hitBox(d.x-(s.boss.x-16), d.y-s.boss.y, 34, 32) {
			d.state = shared.DroneLatchedBoss
			d.targetIdx = -2
			d.latchTimer = 18
			d.stolenKind = shared.WeaponMegaBeam
			s.queueCSBSFX(shared.CSBSFXSiphon)
			return
		}

		for i := 0; i < maxEnemies; i++ {
			box := &s.enemyBoxes[i]
			if !box.active {
				continue
			}
			if box.siphonable {
				if hitBox(d.x-box.cx, d.y-box.cy, box.rx+10, box.ry+10) {
					d.state = shared.DroneLatched
					d.targetIdx = int8(i)
					d.latchTimer = 14
					d.stolenKind = weaponForEnemyKind(s.enemies[i].kind)
					s.queueCSBSFX(shared.CSBSFXSiphon)
					return
				}
			} else if hitBox(d.x-box.cx, d.y-box.cy, box.rx+6, box.ry+6) && s.enemies[i].hitFlash == 0 {
				s.damageEnemy(i, 2)
				s.droneBlockFlash = 6
			}
		}

		if d.x > 308 || d.x < 4 || d.y < 16 || d.y > 208 {
			d.state = shared.DroneReturning
		}

	case shared.DroneLatched:
		idx := d.targetIdx
		if idx < 0 || int(idx) >= maxEnemies || !s.enemies[idx].active {
			d.state = shared.DroneReturning
			d.targetIdx = -1
			return
		}
		e := &s.enemies[idx]
		box := &s.enemyBoxes[idx]
		d.x = box.cx - 6
		d.y = box.cy
		e.hitFlash = 2
		e.chargeTimer = 0
		if e.fireTimer < 16 {
			e.fireTimer = 16
		}
		if d.latchTimer > 0 {
			d.latchTimer--
		}
		if d.latchTimer == 0 {
			d.hasStolen = true
			d.state = shared.DroneReturning
			d.targetIdx = -1
			s.damageEnemy(int(idx), 100)
			s.queueCSBSFX(shared.CSBSFXSiphon)
		}

	case shared.DroneLatchedBoss:
		if s.state != shared.StateBoss || !s.boss.active || s.bossDyingTimer > 0 {
			d.state = shared.DroneReturning
			d.targetIdx = -1
			return
		}
		d.x = s.boss.x - 20
		d.y = s.boss.y
		if d.latchTimer > 0 {
			d.latchTimer--
		}
		if d.latchTimer == 0 {
			d.hasStolen = true
			d.state = shared.DroneReturning
			d.targetIdx = -1
			s.boss.hitFlash = 10
			s.boss.coreHP -= 14
			s.queueCSBSFX(shared.CSBSFXSiphon)
			if s.boss.coreHP <= 0 {
				s.defeatBoss()
			}
		}

	case shared.DroneReturning:
		tx := s.playerX + 34
		ty := s.playerY + 8
		d.x = stepToward(d.x, tx, 6)
		d.y = stepToward(d.y, ty, 6)
		if hitBox(d.x-tx, d.y-ty, 10, 10) {
			d.state = shared.DroneDocked
			if d.hasStolen {
				d.hasStolen = false
				k := d.stolenKind
				alreadyOwned := (s.weaponMask&(1<<k)) != 0 && s.weaponLevels[k] > 0
				s.weaponMask |= 1 << k
				if !alreadyOwned {
					s.weaponLevels[k] = 1
				} else if s.weaponLevels[k] < 3 {
					s.weaponLevels[k]++
				}
				s.weapon = k
				s.chargeTimer = 0
				s.chargeTier = 0
				s.siphonSteals++
				s.addScore(300)
				s.queueCSBSFX(shared.CSBSFXSiphon)
				s.queueCSBSFX(shared.CSBSFXPickup)
			}
		}
	}
}

func (s *Sim) updateBullets() {
	// Precompute nearest hostile once per frame using cached enemyBoxes (zero enemyCenterAndRadius calls!).
	hx, hy, hasHostile := s.nearestHostile(s.playerX+68, s.playerY+8)
	hasActiveSaw := false

	for i := 0; i < maxPlayerBullets; i++ {
		b := &s.pBullets[i]
		if !b.active {
			continue
		}
		b.age++

		switch b.kind {
		case shared.WeaponHoming:
			if (s.frame&1) == 0 && hasHostile {
				if hy > b.y+4 && b.vy < 4 {
					b.vy++
				} else if hy < b.y-4 && b.vy > -4 {
					b.vy--
				}
				if hx > b.x && b.vx < 7 {
					b.vx++
				}
			}

		case bulletChargedHoming:
			if b.age >= 6 && hasHostile {
				if hy > b.y+3 && b.vy < 5 {
					b.vy++
				} else if hy < b.y-3 && b.vy > -5 {
					b.vy--
				}
				if hx > b.x+4 && b.vx < 7 {
					b.vx++
				} else if hx < b.x-8 && b.vx > -3 {
					b.vx--
				}
			}

		case bulletChargedSpread:
			if b.age == 18 && b.phase == 0 {
				s.burstNovaBullet(b)
				b.active = false
				continue
			}

		case bulletChargedOrbital:
			hasActiveSaw = true
			b.phase += 2
			idx := (b.phase >> 1) & 15
			b.vy = sin16[idx] >> 1
			if b.tier >= 3 {
				b.x += int16(sin16[(idx+4)&15] >> 2)
			}
		}

		b.x += int16(b.vx)
		b.y += int16(b.vy)
		if b.ttl > 0 {
			b.ttl--
		}
		maxX := int16(324)
		if b.kind == bulletChargedMega && b.tier >= 2 {
			maxX = 384
		}
		if b.ttl == 0 || b.x > maxX || b.x < -32 || b.y < 8 || b.y > 224 {
			b.active = false
		}
	}

	droneCanBlock := s.drone.state != shared.DroneOffline
	gravityCurve := (s.state == shared.StateAct3 || s.state == shared.StateBoss) && s.gravityPulse >= 160 && (s.frame&7) == 0
	pcx, pcy := s.playerCenterX(), s.playerCenterY()

	for i := 0; i < maxEnemyBullets; i++ {
		b := &s.eBullets[i]
		if !b.active {
			continue
		}
		if gravityCurve {
			if b.y < 100 && b.vy < 2 {
				b.vy++
			} else if b.y > 108 && b.vy > -2 {
				b.vy--
			}
		}
		b.x += int16(b.vx)
		b.y += int16(b.vy)
		if b.ttl > 0 {
			b.ttl--
		}
		if b.ttl == 0 || b.x < -8 || b.x > 328 || b.y < 14 || b.y > 224 {
			b.active = false
			continue
		}

		bx := b.x + 4
		by := b.y + 4

		if hasActiveSaw && s.sawDestroysBullet(bx, by) {
			b.active = false
			s.addScore(10)
			continue
		}

		if droneCanBlock && hitBox(bx-s.drone.x, by-s.drone.y, 14, 14) {
			b.active = false
			s.droneBlockFlash = 10
			s.droneBlocks++
			s.addScore(25)
			if s.droneBlockSFXCD == 0 {
				s.droneBlockSFXCD = 4
				s.playDroneBlockSFX()
			}
			continue
		}

		if s.invulnTimer == 0 && hitBox(bx-pcx, by-pcy, 16, 10) {
			b.active = false
			s.hitPlayer()
		}
	}
}

func (s *Sim) sawDestroysBullet(bx, by int16) bool {
	for i := 0; i < maxPlayerBullets; i++ {
		pb := &s.pBullets[i]
		if !pb.active || pb.kind != bulletChargedOrbital {
			continue
		}
		rad := int16(18)
		if pb.tier >= 3 {
			rad = 22
		}
		if hitBox(bx-(pb.x+16), by-(pb.y+16), rad, rad) {
			return true
		}
	}
	return false
}

func (s *Sim) nearestHostile(x, y int16) (int16, int16, bool) {
	bestDist := int16(32000)
	var bx, by int16
	found := false

	for i := 0; i < maxEnemies; i++ {
		box := &s.enemyBoxes[i]
		if !box.active {
			continue
		}
		d := abs16(box.cx-x) + abs16(box.cy-y)
		if d < bestDist {
			bestDist = d
			bx = box.cx
			by = box.cy
			found = true
		}
	}
	if s.state == shared.StateBoss && s.boss.active && s.bossDyingTimer == 0 {
		d := abs16(s.boss.x-x) + abs16(s.boss.y-y)
		if d < bestDist {
			bx = s.boss.x - 10
			by = s.boss.y
			found = true
		}
	}
	return bx, by, found
}

func (s *Sim) nearestSiphonableHostile(x, y int16) (int16, int16, bool) {
	bestDist := int16(32000)
	var bx, by int16
	found := false

	for i := 0; i < maxEnemies; i++ {
		box := &s.enemyBoxes[i]
		if !box.active || !box.siphonable {
			continue
		}
		d := abs16(box.cx-x) + abs16(box.cy-y)
		if d < bestDist {
			bestDist = d
			bx = box.cx
			by = box.cy
			found = true
		}
	}
	if s.state == shared.StateBoss && s.boss.active && s.bossDyingTimer == 0 {
		d := abs16(s.boss.x-x) + abs16(s.boss.y-y)
		if d < bestDist {
			bx = s.boss.x - 16
			by = s.boss.y
			found = true
		}
	}
	return bx, by, found
}

func isSiphonable(k EnemyKind) bool {
	switch k {
	case enemyWreckage, enemyAsteroidLarge, enemyAsteroidMed:
		return false
	default:
		return true
	}
}

func weaponForEnemyKind(k EnemyKind) uint8 {
	switch k {
	case enemySpreadTurret, enemyStationTurret:
		return shared.WeaponSpread
	case enemyHomingDrone:
		return shared.WeaponHoming
	case enemyShieldCarrier, enemyPodSat:
		return shared.WeaponOrbital
	case enemyRailStriker, enemyLaserSat:
		return shared.WeaponMegaBeam
	default:
		return shared.WeaponPulse
	}
}

func stepToward(cur, dst, step int16) int16 {
	if cur < dst-step {
		return cur + step
	}
	if cur > dst+step {
		return cur - step
	}
	return dst
}

func abs16(v int16) int16 {
	if v < 0 {
		return -v
	}
	return v
}

func hitBox(dx, dy, rx, ry int16) bool {
	return abs16(dx) < rx && abs16(dy) < ry
}
