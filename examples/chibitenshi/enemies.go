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
	"github.com/danicat/chibiten/tilemap"
)

// stepQuarterPx converts a signed 1/4 px/frame velocity into an exact whole-pixel
// displacement for sub-frame phase (0..3) with symmetric positive/negative rounding
// and zero 68000 division instructions.
func stepQuarterPx(v int16, phase uint8) int16 {
	if v == 0 {
		return 0
	}
	neg := v < 0
	av := v
	if neg {
		av = -av
	}
	whole := av >> 2
	var extra int16
	switch av & 3 {
	case 1:
		if phase == 0 {
			extra = 1
		}
	case 2:
		if (phase & 1) == 0 {
			extra = 1
		}
	case 3:
		if phase != 3 {
			extra = 1
		}
	}
	d := whole + extra
	if neg {
		return -d
	}
	return d
}

func isWalkableAttr(attr uint8) bool {
	return attr == tilemap.AttrSolid || attr == tilemap.AttrOneWay
}

func overlap16(ax1, ay1, ax2, ay2, bx1, by1, bx2, by2 int16) bool {
	return ax1 < bx2 && ax2 > bx1 && ay1 < by2 && ay2 > by1
}

// enemyHitBox returns the world-space AABB [x1,y1,x2,y2] for an active enemy.
// Ground enemies use (x=center, y=footY); flyers (Zippy Bee, Prism-Bat) use (x=center, y=centerY).
func enemyHitBox(e *enemy) (x1, y1, x2, y2 int16) {
	switch e.kind {
	case enemyGrumblepuff:
		return e.x - 9, e.y - 18, e.x + 9, e.y
	case enemyZippyBee:
		return e.x - 8, e.y - 8, e.x + 8, e.y + 8
	case enemySnoozeTurret:
		return e.x - 9, e.y - 20, e.x + 9, e.y
	case enemyShellSnorer:
		return e.x - 13, e.y - 18, e.x + 13, e.y
	case enemyPrismBat:
		return e.x - 8, e.y - 8, e.x + 8, e.y + 8
	case enemyGearHopper:
		return e.x - 8, e.y - 26, e.x + 8, e.y
	default:
		return e.x - 8, e.y - 16, e.x + 8, e.y
	}
}

func enemyCenter(e *enemy) (cx, cy int16) {
	switch e.kind {
	case enemyZippyBee, enemyPrismBat:
		return e.x, e.y
	case enemySnoozeTurret:
		return e.x, e.y - 10
	case enemyGearHopper:
		return e.x, e.y - 13
	default:
		return e.x, e.y - 9
	}
}

// aimQuarterPx computes a division-free quarter-pixel velocity (~14 quarter-px/f = 3.5 px/f)
// pointing from (sx, sy) toward (tx, ty).
func aimQuarterPx(sx, sy, tx, ty int16) (vx, vy int16) {
	dx := tx - sx
	dy := ty - sy
	ax := abs16(dx)
	ay := abs16(dy)
	if ax == 0 && ay == 0 {
		return 14, 0
	}
	if ax >= (ay << 2) {
		vx, vy = 14, 0
	} else if ay >= (ax << 2) {
		vx, vy = 0, 14
	} else if ax >= (ay << 1) {
		vx, vy = 13, 6
	} else if ay >= (ax << 1) {
		vx, vy = 6, 13
	} else {
		vx, vy = 10, 10
	}
	if dx < 0 {
		vx = -vx
	}
	if dy < 0 {
		vy = -vy
	}
	return vx, vy
}

func (g *chibiTenshiGame) initStageEnemies(desc *stageDesc) {
	g.enemyCount = 0
	g.hasProjs = false
	g.visEnemyDirty = true
	for i := range g.enemies {
		g.enemies[i] = enemy{}
	}
	for i := range g.projs {
		g.projs[i] = projectile{}
	}
	if desc == nil {
		return
	}
	count := min(desc.enemyCount, maxEnemies)
	g.enemyCount = count
	for i := range count {
		sp := &desc.enemies[i]
		if sp.kind == enemyNone {
			continue
		}
		e := &g.enemies[i]
		e.kind = sp.kind
		e.state = eStatePatrol
		e.active = true
		e.facingLeft = true
		e.x = sp.x
		e.y = sp.y
		e.homeX = sp.x
		e.homeY = sp.y
		e.patrolHalf = sp.patrolHalf

		switch sp.kind {
		case enemyGrumblepuff:
			e.hp = 1
			if e.patrolHalf == 0 {
				e.patrolHalf = 48
			}
		case enemyZippyBee:
			e.hp = 1
			if e.patrolHalf == 0 {
				e.patrolHalf = 64
			}
		case enemySnoozeTurret:
			e.hp = 2
			e.timer = 72
		case enemyShellSnorer:
			e.hp = 2
			if e.patrolHalf == 0 {
				e.patrolHalf = 56
			}
		case enemyPrismBat:
			e.hp = 1
		case enemyGearHopper:
			e.hp = 2
			if e.patrolHalf == 0 {
				e.patrolHalf = 64
			}
			e.state = eStateTelegraph
			e.timer = 24
		default:
			e.hp = 1
		}
	}
}

func settleGroundEnemy(e *enemy, m *tilemap.Map, phase uint8) {
	if e.vy == 0 && (e.y&7) == 0 && isWalkableAttr(stageAttrAtPx(m, e.x, e.y+1)) {
		return
	}
	if e.vy < 16 {
		e.vy++
	}
	dy := stepQuarterPx(e.vy, phase)
	if dy < 0 {
		halfW := int16(8)
		height := int16(18)
		if e.kind == enemyShellSnorer {
			halfW = 13
		} else if e.kind == enemyGearHopper {
			height = 26
		}
		if stageProbeCeiling(m, e.x-halfW, e.x+halfW, e.y-height+dy) {
			e.vy = 0
		} else {
			e.y += dy
		}
		return
	}
	if dy > 0 {
		fy, ok := stageProbeFloor(m, e.x, e.y, dy+2, true)
		if ok && fy <= e.y+dy {
			e.y = fy
			e.vy = 0
		} else {
			e.y += dy
			if e.y > int16(m.HeightTiles<<3) {
				e.active = false
			}
		}
	}
}

func (g *chibiTenshiGame) updateGrumblepuff(e *enemy, m *tilemap.Map, worldW, px, footY int16) {
	phase := e.phaseTick & 3
	switch e.state {
	case eStatePatrol:
		if phase != 3 {
			if e.facingLeft {
				nx := e.x - 1
				if nx < e.homeX-e.patrolHalf || nx < 12 ||
					stageProbeWall(m, nx-10, e.y-16, e.y-2) ||
					!isWalkableAttr(stageAttrAtPx(m, nx-8, e.y+2)) {
					e.facingLeft = false
				} else {
					e.x = nx
				}
			} else {
				nx := e.x + 1
				if nx > e.homeX+e.patrolHalf || nx > worldW-12 ||
					stageProbeWall(m, nx+10, e.y-16, e.y-2) ||
					!isWalkableAttr(stageAttrAtPx(m, nx+8, e.y+2)) {
					e.facingLeft = true
				} else {
					e.x = nx
				}
			}
		}
		ddx := px - e.x
		ddy := footY - e.y
		if ddx >= -80 && ddx <= 80 && ddy >= -64 && ddy <= 64 {
			e.facingLeft = ddx < 0
			e.state = eStateTelegraph
			e.timer = 18
			e.vx = 0
			e.vy = 0
		}
	case eStateTelegraph:
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 {
			e.facingLeft = px < e.x
			e.state = eStateAction
			e.vx = 5
			if e.facingLeft {
				e.vx = -5
			}
			e.vy = -14
		}
	case eStateAction:
		dx := stepQuarterPx(e.vx, phase)
		if dx != 0 {
			nx := e.x + dx
			wallOff := int16(10)
			if dx < 0 {
				wallOff = -10
			}
			if nx < 12 || nx > worldW-12 ||
				nx < e.homeX-e.patrolHalf-16 || nx > e.homeX+e.patrolHalf+16 ||
				stageProbeWall(m, nx+wallOff, e.y-16, e.y-2) {
				e.vx = 0
			} else {
				e.x = nx
			}
		}
		e.vy = min(e.vy+1, 16)
		dy := stepQuarterPx(e.vy, phase)
		if dy < 0 {
			if stageProbeCeiling(m, e.x-8, e.x+8, e.y-18+dy) {
				e.vy = 0
			} else {
				e.y += dy
			}
		} else {
			fy, ok := stageProbeFloor(m, e.x, e.y, dy+2, true)
			if ok && fy <= e.y+dy {
				e.y = fy
				e.vx = 0
				e.vy = 0
				e.state = eStateRecover
				e.timer = 24
			} else {
				e.y += dy
				if e.y > int16(m.HeightTiles<<3) {
					e.active = false
				}
			}
		}
	case eStateRecover:
		settleGroundEnemy(e, m, phase)
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 {
			e.state = eStatePatrol
		}
	}
}

func stepZippyBeeHorizontal(e *enemy, m *tilemap.Map, worldW int16, phase uint8) {
	dx := int16(1)
	if (phase & 1) == 0 {
		dx = 2
	}
	wallOff := int16(9)
	if e.facingLeft {
		dx = -dx
		wallOff = -9
	}
	nx := e.x + dx
	if nx < e.homeX-e.patrolHalf || nx > e.homeX+e.patrolHalf || nx < 12 || nx > worldW-12 ||
		stageProbeWall(m, nx+wallOff, e.y-6, e.y+6) {
		e.facingLeft = !e.facingLeft
	} else {
		e.x = nx
	}
}

func stepZippyBeeVertical(e *enemy, m *tilemap.Map, targetY int16) {
	ny := moveToward16(e.y, targetY, 2)
	maxY := int16(m.HeightTiles<<3) - 24
	if ny < 28 {
		ny = 28
	} else if ny > maxY {
		ny = maxY
	}
	if ny == e.y {
		return
	}
	probeY := ny + 8
	if ny < e.y {
		probeY = ny - 8
	}
	if stageAttrAtPx(m, e.x, probeY) != tilemap.AttrSolid {
		e.y = ny
	}
}

func (g *chibiTenshiGame) updateZippyBee(e *enemy, m *tilemap.Map, worldW, px, py int16) {
	phase := e.phaseTick & 3
	switch e.state {
	case eStatePatrol:
		stepZippyBeeHorizontal(e, m, worldW, phase)
		if (e.phaseTick & 1) == 0 {
			stepZippyBeeVertical(e, m, e.homeY+sine16[(e.phaseTick>>2)&15])
		}
		bdx := px - e.x
		if bdx >= -56 && bdx <= 56 && py > e.y {
			e.state = eStateTelegraph
			e.timer = 16
		}
	case eStateTelegraph:
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 {
			e.state = eStateAction
			e.timer = 32
		}
	case eStateAction:
		stepZippyBeeHorizontal(e, m, worldW, phase)
		if (e.phaseTick & 1) == 0 {
			stepZippyBeeVertical(e, m, e.homeY+sine16[(e.phaseTick>>2)&15]+12)
		}
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 {
			e.state = eStateRecover
			e.timer = 20
		}
	case eStateRecover:
		stepZippyBeeHorizontal(e, m, worldW, phase)
		if (e.phaseTick & 1) == 0 {
			stepZippyBeeVertical(e, m, e.homeY+sine16[(e.phaseTick>>2)&15])
		}
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 {
			e.state = eStatePatrol
		}
	}
}

func (g *chibiTenshiGame) updateSnoozeTurret(e *enemy, px int16) {
	switch e.state {
	case eStatePatrol:
		inRange := abs16(px-e.x) <= 176
		if inRange {
			e.facingLeft = px < e.x
		}
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 && inRange {
			e.facingLeft = px < e.x
			e.state = eStateTelegraph
			e.timer = 30
		}
	case eStateTelegraph:
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 {
			e.state = eStateAction
			e.timer = 12
			ovx := int16(8)
			ox := e.x + 12
			if e.facingLeft {
				ovx = -8
				ox = e.x - 12
			}
			g.spawnProjectile(projDreamOrb, ox, e.y-12, ovx, 0, true)
		}
	case eStateAction:
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 {
			e.state = eStatePatrol
			e.timer = 72
		}
	}
}

func (g *chibiTenshiGame) updateShellSnorer(e *enemy, m *tilemap.Map, worldW int16) {
	phase := e.phaseTick & 3
	switch e.state {
	case eStatePatrol:
		if (phase & 1) == 0 {
			dx := int16(1)
			wallOff := int16(13)
			edgeOff := int16(12)
			if e.facingLeft {
				dx = -1
				wallOff = -13
				edgeOff = -12
			}
			nx := e.x + dx
			outBound := nx < e.homeX-e.patrolHalf || nx > e.homeX+e.patrolHalf || nx < 14 || nx > worldW-14
			if outBound ||
				stageProbeWall(m, nx+wallOff, e.y-16, e.y-2) ||
				!isWalkableAttr(stageAttrAtPx(m, nx+edgeOff, e.y+2)) {
				e.facingLeft = !e.facingLeft
			} else {
				e.x = nx
			}
		}
	case eStateFlipped:
		settleGroundEnemy(e, m, phase)
		if e.timer > 0 {
			e.timer--
		}
		// Wiggle faster during the final 30 frames to telegraph righting.
		if e.timer <= 30 {
			e.phaseTick += 2
		}
		if e.timer == 0 {
			e.state = eStatePatrol
			e.vx = 0
			e.vy = 0
		}
	}
}

func (g *chibiTenshiGame) updatePrismBat(e *enemy, m *tilemap.Map, worldW, px, py int16) {
	phase := e.phaseTick & 3
	switch e.state {
	case eStatePatrol:
		e.x = e.homeX
		e.y = e.homeY
		if abs16(px-e.homeX) <= 72 && py > e.homeY {
			e.facingLeft = px < e.x
			e.state = eStateTelegraph
			e.timer = 20
		}
	case eStateTelegraph:
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 {
			e.facingLeft = px < e.x
			e.state = eStateAction
			e.timer = 60 // 28f diagonal dive + 32f upward rise
			e.vx = 8
			if e.facingLeft {
				e.vx = -8
			}
			e.vy = 8
		}
	case eStateAction:
		if e.timer == 32 {
			e.vy = -6
		}
		dx := stepQuarterPx(e.vx, phase)
		nx := e.x + dx
		wallOff := int16(8)
		if dx < 0 {
			wallOff = -8
		}
		if nx < 12 || nx > worldW-12 || stageProbeWall(m, nx+wallOff, e.y-6, e.y+6) {
			e.vx = -e.vx
			e.facingLeft = e.vx < 0
		} else {
			e.x = nx
		}
		dy := stepQuarterPx(e.vy, phase)
		ny := e.y + dy
		if dy > 0 {
			if ny < int16(m.HeightTiles<<3)-20 && stageAttrAtPx(m, e.x, ny+8) != tilemap.AttrSolid {
				e.y = ny
			} else {
				e.vy = -6
			}
		} else if dy < 0 {
			if ny >= e.homeY && ny >= 24 && stageAttrAtPx(m, e.x, ny-8) != tilemap.AttrSolid {
				e.y = ny
			}
		}
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 {
			e.state = eStateRecover
			e.timer = 70
			e.vx = 0
			e.vy = 0
		}
	case eStateRecover:
		nx := moveToward16(e.x, e.homeX, 2)
		if nx != e.x {
			e.facingLeft = nx < e.x
			wallOff := int16(8)
			if nx < e.x {
				wallOff = -8
			}
			if !stageProbeWall(m, nx+wallOff, e.y-6, e.y+6) {
				e.x = nx
			}
		}
		ny := moveToward16(e.y, e.homeY, 2)
		if ny != e.y {
			probeY := ny + 8
			if ny < e.y {
				probeY = ny - 8
			}
			if stageAttrAtPx(m, e.x, probeY) != tilemap.AttrSolid {
				e.y = ny
			}
		}
		if e.timer > 0 {
			e.timer--
		}
		if (e.x == e.homeX && e.y == e.homeY) || e.timer == 0 {
			e.x = e.homeX
			e.y = e.homeY
			e.state = eStatePatrol
		}
	}
}

func (g *chibiTenshiGame) updateGearHopper(e *enemy, m *tilemap.Map, worldW, px int16) {
	phase := e.phaseTick & 3
	switch e.state {
	case eStatePatrol:
		e.state = eStateTelegraph
		e.timer = 24
	case eStateTelegraph:
		if e.x <= e.homeX-e.patrolHalf {
			e.facingLeft = false
		} else if e.x >= e.homeX+e.patrolHalf {
			e.facingLeft = true
		} else if abs16(px-e.x) <= 140 {
			e.facingLeft = px < e.x
		}
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 {
			e.state = eStateAction
			e.vx = 6
			if e.facingLeft {
				e.vx = -6
			}
			e.vy = -19
		}
	case eStateAction:
		dx := stepQuarterPx(e.vx, phase)
		nx := e.x + dx
		wallOff := int16(9)
		if dx < 0 {
			wallOff = -9
		}
		if nx < 12 || nx > worldW-12 ||
			nx < e.homeX-e.patrolHalf-16 || nx > e.homeX+e.patrolHalf+16 ||
			stageProbeWall(m, nx+wallOff, e.y-24, e.y-2) {
			e.vx = 0
		} else {
			e.x = nx
		}
		e.vy = min(e.vy+1, 18)
		dy := stepQuarterPx(e.vy, phase)
		if dy < 0 {
			if stageProbeCeiling(m, e.x-7, e.x+7, e.y-26+dy) {
				e.vy = 0
			} else {
				e.y += dy
			}
		} else {
			fy, ok := stageProbeFloor(m, e.x, e.y, dy+2, true)
			if ok && fy <= e.y+dy {
				e.y = fy
				e.vx = 0
				e.vy = 0
				e.state = eStateRecover
				e.timer = 16
			} else {
				e.y += dy
				if e.y > int16(m.HeightTiles<<3) {
					e.active = false
				}
			}
		}
	case eStateRecover:
		settleGroundEnemy(e, m, phase)
		if e.timer > 0 {
			e.timer--
		}
		if e.timer == 0 {
			e.state = eStateTelegraph
			e.timer = 24
		}
	}
}

// rebuildVisEnemies caches active enemies whose patrol span overlaps [refX-128, refX+448]
// so Update and Draw iterate only over nearby enemies instead of all maxEnemies slots.
func (g *chibiTenshiGame) rebuildVisEnemies(refX int16) {
	lo := refX - 128
	hi := refX + 448
	cnt := uint8(0)
	overflow := false
	limit := min(g.enemyCount, maxEnemies)
	for i := range limit {
		e := &g.enemies[i]
		if !e.active {
			continue
		}
		span := e.patrolHalf + 32
		if e.homeX+span < lo && e.x+32 < lo {
			continue
		}
		if e.homeX-span > hi && e.x-32 > hi {
			continue
		}
		if int(cnt) < len(g.visEnemies) {
			g.visEnemies[cnt] = i
			cnt++
		} else {
			overflow = true
			break
		}
	}
	g.visEnemyCount = cnt
	g.visEnemyOverflow = overflow
	g.visEnemyCamX = refX
	g.visEnemyDirty = false
}

func (g *chibiTenshiGame) updateOneEnemy(e *enemy, m *tilemap.Map, worldW, px, py int16) {
	if e.invuln > 0 {
		e.invuln--
	}
	e.phaseTick++

	switch e.kind {
	case enemyGrumblepuff:
		g.updateGrumblepuff(e, m, worldW, px, py+8)
	case enemyZippyBee:
		g.updateZippyBee(e, m, worldW, px, py)
	case enemySnoozeTurret:
		g.updateSnoozeTurret(e, px)
	case enemyShellSnorer:
		g.updateShellSnorer(e, m, worldW)
	case enemyPrismBat:
		g.updatePrismBat(e, m, worldW, px, py)
	case enemyGearHopper:
		g.updateGearHopper(e, m, worldW, px)
	}

	if g.invulnTimer == 0 && g.lungeTimer == 0 && e.active && e.state != eStateFlipped && e.invuln == 0 && g.deathTimer == 0 && abs16(e.x-px) <= 28 {
		ex1, ey1, ex2, ey2 := enemyHitBox(e)
		pL := px - int16(paprikaBody.HitBox.Left)
		pR := px + int16(paprikaBody.HitBox.Right)
		pT := py - int16(paprikaBody.HitBox.Top)
		pB := py + int16(paprikaBody.HitBox.Bottom)
		if overlap16(pL, pT, pR, pB, ex1, ey1, ex2, ey2) {
			g.damagePlayer(e.x)
		}
	}
}

func (g *chibiTenshiGame) updateEnemies(m *tilemap.Map, px, py int16) {
	if m == nil || (g.arenaLocked && g.bossActive) {
		return
	}
	cullX := g.camX
	if !g.arenaLocked && (px < cullX || px > cullX+320) {
		cullX = px - 140
	}
	if g.visEnemyDirty || cullX < g.visEnemyCamX-120 || cullX > g.visEnemyCamX+120 {
		g.rebuildVisEnemies(cullX)
	}
	if !g.visEnemyOverflow && g.visEnemyCount == 0 {
		return
	}

	worldW := int16(m.WidthTiles) << 3
	minX := cullX - 16
	maxX := cullX + 336
	wideMinX := cullX - 96
	wideMaxX := cullX + 416

	useCache := !g.visEnemyOverflow
	limit := min(g.enemyCount, maxEnemies)
	if useCache {
		limit = g.visEnemyCount
	}
	for k := range limit {
		idx := k
		if useCache {
			idx = g.visEnemies[k]
		}
		e := &g.enemies[idx]
		if !e.active {
			continue
		}
		if e.x < minX || e.x > maxX {
			// Keep airborne/mid-action enemies stepping within the wider window so they don't freeze in mid-air.
			if (e.state != eStateAction && e.state != eStateFlipped && e.state != eStateRecover) ||
				e.x < wideMinX || e.x > wideMaxX {
				continue
			}
		}
		g.updateOneEnemy(e, m, worldW, px, py)
	}
}

func (g *chibiTenshiGame) defeatEnemy(e *enemy, viaReflect bool) {
	ecx, ecy := enemyCenter(e)
	e.active = false
	e.hp = 0
	e.vx = 0
	e.vy = 0
	if g.visEnemyOverflow {
		g.visEnemyDirty = true
	}
	playSFX(sfxEnemyDefeat)
	g.spawnParticle(ecx-4, ecy-2, -1, -1, 20, partSparkle)
	g.spawnParticle(ecx+4, ecy-2, 1, -1, 20, partSparkle)
	if viaReflect {
		g.addScore(400)
	} else {
		g.addScore(200)
	}
	g.enemyDefeatCount++
	if g.enemyDefeatCount >= 3 {
		g.enemyDefeatCount = 0
		slot := -1
		if g.treatCount < maxTreats {
			slot = int(g.treatCount)
			g.treatCount++
		} else {
			// Recycle an already-collected treat slot so Stages 4 & 5 never drop 3rd-kill rewards.
			for i := range g.treats {
				if g.treats[i].collected {
					slot = i
					break
				}
			}
		}
		if slot >= 0 {
			m := g.activeStageMap()
			dropY := max(ecy-8, 24)
			if stageAttrAtPx(m, ecx, dropY+8) == tilemap.AttrSolid && dropY+16 < mapHeightPx(m)-32 {
				dropY += 16
			}
			g.treats[slot] = starTreat{
				x:         ecx - 8,
				y:         dropY,
				isFood:    false,
				collected: false,
				isDrop:    true,
			}
			g.nearTreatDirty = true
			g.visTreatDirty = true
		}
	}
}

func (g *chibiTenshiGame) hitEnemyWithBall(b *paperBall) bool {
	if b == nil || (g.arenaLocked && g.bossActive) {
		return false
	}
	bx1 := b.x
	by1 := b.y
	bx2 := b.x + 16
	by2 := b.y + 16

	useCache := !g.visEnemyDirty && !g.visEnemyOverflow && bx1 >= g.visEnemyCamX-96 && bx2 <= g.visEnemyCamX+416
	limit := min(g.enemyCount, maxEnemies)
	if useCache {
		limit = g.visEnemyCount
	}
	for k := range limit {
		idx := k
		if useCache {
			idx = g.visEnemies[k]
		}
		e := &g.enemies[idx]
		if !e.active || e.x < bx1-16 || e.x > bx2+16 {
			continue
		}
		ex1, ey1, ex2, ey2 := enemyHitBox(e)
		if !overlap16(bx1, by1, bx2, by2, ex1, ey1, ex2, ey2) {
			continue
		}
		ecx, ecy := enemyCenter(e)
		if e.kind == enemyShellSnorer && e.state != eStateFlipped {
			b.vx = -b.vx
			if b.vx == 0 {
				if b.x < e.x {
					b.vx = -6
				} else {
					b.vx = 6
				}
			}
			b.vy = -6
			b.armed = false
			playSFX(sfxEnemyBonk)
			g.spawnParticle(ecx, ecy, 0, -1, 16, partSparkle)
			return true
		}
		if e.invuln == 0 {
			if e.hp > 0 {
				e.hp--
			}
			b.armed = false
			b.vx = -(b.vx >> 1)
			b.vy = -8
			if e.hp == 0 {
				g.defeatEnemy(e, false)
			} else {
				e.invuln = 20
				playSFX(sfxEnemyBonk)
				g.spawnParticle(ecx, ecy, 0, -1, 18, partSparkle)
			}
			return true
		}
	}
	return false
}

func (g *chibiTenshiGame) hitEnemiesWithClaw(x1, y1, x2, y2 int16, dmg uint8, canFlip bool) bool {
	if g.arenaLocked && g.bossActive {
		return false
	}
	cx := (x1 + x2) >> 1
	refX := g.camX
	if !g.arenaLocked && (cx < refX || cx > refX+320) {
		refX = cx - 140
	}
	if g.visEnemyDirty || refX < g.visEnemyCamX-120 || refX > g.visEnemyCamX+120 {
		g.rebuildVisEnemies(refX)
	}
	limit := g.visEnemyCount
	useCache := !g.visEnemyOverflow
	if !useCache {
		limit = min(g.enemyCount, maxEnemies)
	}
	hitAny := false
	for k := range limit {
		idx := k
		if useCache {
			idx = g.visEnemies[k]
		}
		bit := uint16(1) << idx
		if (g.scratchHitMask & bit) != 0 {
			continue
		}
		e := &g.enemies[idx]
		if !e.active || e.x < x1-16 || e.x > x2+16 {
			continue
		}
		ex1, ey1, ex2, ey2 := enemyHitBox(e)
		if !overlap16(x1, y1, x2, y2, ex1, ey1, ex2, ey2) {
			continue
		}
		ecx, ecy := enemyCenter(e)
		if e.kind == enemyShellSnorer && e.state != eStateFlipped {
			g.scratchHitMask |= bit
			if !canFlip {
				playSFX(sfxEnemyBonk)
				g.spawnParticle(ecx, ecy, 0, -1, 16, partSparkle)
				continue
			}
			e.state = eStateFlipped
			e.timer = 180
			e.vx = 0
			e.vy = -10
			if e.hp > 1 {
				e.hp--
				e.invuln = 16
				playSFX(sfxEnemyBonk)
			} else {
				g.defeatEnemy(e, false)
			}
			g.hitstop = 3
			g.spawnParticle(ecx, ecy-8, 0, -1, 24, partStunStar)
			g.spawnParticle(ecx, ecy, 0, -1, 18, partSparkle)
			hitAny = true
			continue
		}
		if e.invuln == 0 {
			g.scratchHitMask |= bit
			if e.hp <= dmg {
				g.defeatEnemy(e, false)
			} else {
				e.hp -= dmg
				e.invuln = 16
				playSFX(sfxEnemyBonk)
			}
			g.hitstop = 3
			g.spawnParticle(ecx, ecy, 0, -1, 18, partSparkle)
			hitAny = true
		}
	}
	return hitAny
}

func (g *chibiTenshiGame) hitEnemiesWithHalo() {
	if !g.halo.active || (g.arenaLocked && g.bossActive) {
		return
	}
	h := &g.halo
	hx1, hy1, hx2, hy2 := h.x-10, h.y-10, h.x+10, h.y+10
	refX := g.camX
	if !g.arenaLocked && (h.x < refX || h.x > refX+320) {
		refX = h.x - 140
	}
	if g.visEnemyDirty || refX < g.visEnemyCamX-120 || refX > g.visEnemyCamX+120 {
		g.rebuildVisEnemies(refX)
	}
	limit := g.visEnemyCount
	useCache := !g.visEnemyOverflow
	if !useCache {
		limit = min(g.enemyCount, maxEnemies)
	}
	for k := range limit {
		idx := k
		if useCache {
			idx = g.visEnemies[k]
		}
		e := &g.enemies[idx]
		if !e.active || e.x < hx1-16 || e.x > hx2+16 {
			continue
		}
		bit := uint16(1) << idx
		if (h.hitMask&bit) != 0 && !(h.twinSpin && h.phase == haloHover && e.invuln == 0) {
			continue
		}
		ex1, ey1, ex2, ey2 := enemyHitBox(e)
		if !overlap16(hx1, hy1, hx2, hy2, ex1, ey1, ex2, ey2) {
			continue
		}
		ecx, ecy := enemyCenter(e)
		if e.kind == enemyShellSnorer && e.state != eStateFlipped {
			h.hitMask |= bit
			e.state = eStateFlipped
			e.timer = 180
			e.invuln = 12
			e.vx = 0
			e.vy = -10
			playSFX(sfxEnemyBonk)
			g.spawnParticle(ecx, ecy-8, 0, -1, 24, partStunStar)
			continue
		}
		if e.invuln == 0 {
			h.hitMask |= bit
			if e.hp <= 1 {
				g.defeatEnemy(e, false)
			} else {
				e.hp--
				if h.twinSpin {
					e.invuln = 12
				} else {
					e.invuln = 18
				}
				playSFX(sfxEnemyBonk)
				g.spawnParticle(ecx, ecy, 0, -1, 18, partSparkle)
			}
			if h.twinSpin && h.phase == haloHover {
				h.hitMask &^= bit
			}
		}
	}
}

func (g *chibiTenshiGame) hitEnemiesWithSeraph() {
	if !g.seraph.active || (g.arenaLocked && g.bossActive) {
		return
	}
	s := &g.seraph
	sx1, sy1, sx2, sy2 := s.x-10, s.y-10, s.x+10, s.y+10
	refX := g.camX
	if !g.arenaLocked && (s.x < refX || s.x > refX+320) {
		refX = s.x - 140
	}
	if g.visEnemyDirty || refX < g.visEnemyCamX-120 || refX > g.visEnemyCamX+120 {
		g.rebuildVisEnemies(refX)
	}
	limit := g.visEnemyCount
	useCache := !g.visEnemyOverflow
	if !useCache {
		limit = min(g.enemyCount, maxEnemies)
	}
	for k := range limit {
		idx := k
		if useCache {
			idx = g.visEnemies[k]
		}
		bit := uint16(1) << idx
		if (s.hitMask & bit) != 0 {
			continue
		}
		e := &g.enemies[idx]
		if !e.active || e.x < sx1-16 || e.x > sx2+16 {
			continue
		}
		if e.invuln > 0 {
			if (e.kind == enemyShellSnorer && e.state == eStateFlipped) || !(g.halo.active && (g.halo.hitMask&bit) != 0) {
				continue
			}
		}
		ex1, ey1, ex2, ey2 := enemyHitBox(e)
		if !overlap16(sx1, sy1, sx2, sy2, ex1, ey1, ex2, ey2) {
			continue
		}
		s.hitMask |= bit
		ecx, ecy := enemyCenter(e)
		if e.hp <= 2 {
			g.defeatEnemy(e, false)
		} else {
			if e.kind == enemyShellSnorer && e.state != eStateFlipped {
				e.state = eStateFlipped
				e.timer = 180
				e.vx = 0
				e.vy = -10
			}
			e.hp -= 2
			e.invuln = 18
			playSFX(sfxEnemyBonk)
		}
		g.spawnParticle(ecx, ecy, 0, -1, 18, partSparkle)
	}
}

func (g *chibiTenshiGame) reflectProjsWithBox(x1, y1, x2, y2 int16, superReflect bool) {
	if !g.hasProjs {
		return
	}
	for i := range g.projs {
		p := &g.projs[i]
		if !p.active || !p.reflectable {
			continue
		}
		if p.reflected && (!superReflect || p.superReflected) {
			continue
		}
		if !overlap16(x1, y1, x2, y2, p.x-8, p.y-8, p.x+8, p.y+8) {
			continue
		}
		alreadyReflected := p.reflected
		p.reflected = true
		if superReflect {
			p.superReflected = true
		}
		if alreadyReflected {
			continue
		}
		p.life = 140
		if g.boss.active && !g.boss.defeated {
			bcx, bcy := g.bossCenter()
			p.vx, p.vy = aimQuarterPx(p.x, p.y, bcx, bcy)
		} else {
			if p.vx > 0 {
				p.vx = -14
			} else if p.vx < 0 {
				p.vx = 14
			} else if g.facingLeft {
				p.vx = -14
			} else {
				p.vx = 14
			}
			p.vy = 0
		}
		g.hitstop = 3
		playSFX(sfxOrbReflect)
		g.spawnParticle(p.x-4, p.y-4, -1, -1, 16, partSparkle)
		g.spawnParticle(p.x+4, p.y-4, 1, -1, 16, partSparkle)
	}
}

func (g *chibiTenshiGame) spawnProjectile(kind uint8, x, y, vx, vy int16, reflectable bool) *projectile {
	if kind == projNone {
		return nil
	}
	for i := range g.projs {
		p := &g.projs[i]
		if p.active {
			continue
		}
		p.kind = kind
		p.active = true
		g.hasProjs = true
		p.reflectable = reflectable
		p.reflected = false
		p.superReflected = false
		p.x = x
		p.y = y
		p.vx = vx
		p.vy = vy
		p.bounces = 0
		p.orbitAngle = 0
		switch kind {
		case projPillowBolt:
			p.life = 180
		case projAlarmOrb:
			p.life = 240
		case projShockwave:
			p.life = 140
			p.y = arenaFloorY - 8
		default:
			p.life = 150
		}
		return p
	}
	return nil
}

func (g *chibiTenshiGame) updateProjectiles(m *tilemap.Map, px, py int16) {
	if !g.hasProjs || m == nil {
		return
	}
	worldW := int16(m.WidthTiles) << 3
	worldHPx := mapHeightPx(m)
	phase := uint8(g.frame & 3)
	pL := px - int16(paprikaBody.HitBox.Left)
	pR := px + int16(paprikaBody.HitBox.Right)
	pT := py - int16(paprikaBody.HitBox.Top)
	pB := py + int16(paprikaBody.HitBox.Bottom)

	anyActive := false
	for i := range g.projs {
		p := &g.projs[i]
		if !p.active {
			continue
		}
		if p.life == 0 {
			p.active = false
			continue
		}
		p.life--

		switch p.kind {
		case projDreamOrb, projSleepBubble:
			p.x += stepQuarterPx(p.vx, phase)
			p.y += stepQuarterPx(p.vy, phase)
			if p.x < 4 || p.x >= worldW-4 || p.y < 24 || p.y > worldHPx || stageAttrAtPx(m, p.x, p.y) == tilemap.AttrSolid {
				p.active = false
				g.spawnParticle(p.x, p.y, 0, -1, 12, partSparkle)
				continue
			}

		case projPillowBolt:
			nx := p.x + stepQuarterPx(p.vx, phase)
			wallEdge := nx + 6
			if p.vx < 0 {
				wallEdge = nx - 6
			}
			if nx < 8 || nx >= worldW-8 || stageAttrAtPx(m, wallEdge, p.y) == tilemap.AttrSolid {
				p.active = false
				g.spawnParticle(p.x, p.y, 0, -1, 14, partSparkle)
				continue
			}
			p.x = nx
			p.vy = min(p.vy+1, 16)
			dy := stepQuarterPx(p.vy, phase)
			if dy < 0 {
				if stageAttrAtPx(m, p.x, p.y+dy-6) == tilemap.AttrSolid {
					p.vy = 0
				} else {
					p.y += dy
				}
			} else if dy > 0 {
				fy, ok := stageProbeFloor(m, p.x, p.y+6, dy+2, true)
				if ok && fy <= p.y+6+dy {
					p.y = fy - 6
					if p.bounces < 2 {
						p.bounces++
						p.vy = -10
					} else {
						p.active = false
						g.spawnParticle(p.x, p.y, 0, -1, 14, partSparkle)
						continue
					}
				} else {
					p.y += dy
					if p.y > worldHPx {
						p.active = false
						continue
					}
				}
			}

		case projAlarmOrb:
			if p.vx == 0 && p.vy == 0 && !p.reflected {
				if !g.boss.active || g.boss.defeated {
					p.active = false
					continue
				}
				// Orbiting Alarm-Orb position and angle are owned by boss_nemu.go:updateOrbitingAlarmOrbs.
			} else {
				p.x += stepQuarterPx(p.vx, phase)
				p.y += stepQuarterPx(p.vy, phase)
				if p.x < 4 || p.x >= worldW-4 || p.y < 24 || p.y > worldHPx || stageAttrAtPx(m, p.x, p.y) == tilemap.AttrSolid {
					p.active = false
					g.spawnParticle(p.x, p.y, 0, -1, 12, partSparkle)
					continue
				}
			}

		case projShockwave:
			p.y = arenaFloorY - 8
			p.x += stepQuarterPx(p.vx, phase)
			if p.x < 8 || p.x >= worldW-8 || stageAttrAtPx(m, p.x, p.y) == tilemap.AttrSolid {
				p.active = false
				g.spawnParticle(p.x, p.y, 0, -1, 12, partSparkle)
				continue
			}
		}

		if p.reflected {
			dmg := uint8(2)
			if p.superReflected {
				dmg = 3
			}
			hit := false
			if !(g.arenaLocked && g.bossActive) {
				limit := min(g.enemyCount, maxEnemies)
				for j := range limit {
					e := &g.enemies[j]
					if !e.active || e.invuln > 0 || e.x < p.x-24 || e.x > p.x+24 {
						continue
					}
					ex1, ey1, ex2, ey2 := enemyHitBox(e)
					if overlap16(p.x-8, p.y-8, p.x+8, p.y+8, ex1, ey1, ex2, ey2) {
						if e.kind == enemyShellSnorer {
							e.state = eStateFlipped
							e.timer = 180
						}
						if e.hp <= dmg {
							g.defeatEnemy(e, true)
						} else {
							e.hp -= dmg
							e.invuln = 20
							playSFX(sfxEnemyBonk)
						}
						p.active = false
						hit = true
						break
					}
				}
			}
			if hit {
				continue
			}
			if g.bossCanBeHit() {
				bx1, by1, bx2, by2 := g.bossHitBox()
				if overlap16(p.x-8, p.y-8, p.x+8, p.y+8, bx1, by1, bx2, by2) {
					// Allow multi-orb reflected volleys to combo after a brief 8-frame i-frame window.
					if g.boss.invuln > 0 && g.boss.invuln <= 37 {
						g.boss.invuln = 0
					}
					if g.damageBoss(dmg, true) {
						p.active = false
						g.spawnParticle(p.x, p.y, 0, -1, 18, partSparkle)
						continue
					}
				}
			}
		} else if g.deathTimer == 0 && g.invulnTimer == 0 && g.lungeTimer == 0 {
			half := int16(6)
			if p.kind == projSleepBubble {
				half = 4
			}
			if overlap16(p.x-half, p.y-half, p.x+half, p.y+half, pL, pT, pR, pB) {
				g.damagePlayer(p.x)
				p.active = false
				continue
			}
		}
		if p.active {
			anyActive = true
		}
	}
	g.hasProjs = anyActive
}
