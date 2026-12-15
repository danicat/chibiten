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
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/physics"
	"github.com/danicat/chibiten/tilemap"
)

const (
	bounceCloudNormalVY  int16  = -int16(8 << physics.SubShift9)
	bounceCloudBoostVY   int16  = -int16(10 << physics.SubShift9)
	timedBellDuration    uint16 = 300
	timedBellWarnFrames  uint16 = 90
	movingPlatPauseTicks uint16 = 24
	slumberGateMaxOffset uint8  = 48
	slumberGateOpenLimit uint8  = 24
	defaultUpdraftHeight int16  = 96
	defaultPlatRangePx   int16  = 64
)

// refreshGizmoCaches recomputes gizmo/gate spatial bounds and fast-path flags from active gizmos.
func (g *chibiTenshiGame) refreshGizmoCaches(arenaStartPx int16) {
	g.hasUpdrafts = false
	g.hasSlumberGates = false
	g.hasArenaGizmos = false
	g.gizmoMinX = 32767
	g.gizmoMaxX = -32768
	g.gateMinX = 32767
	g.gateMaxX = -32768
	limit := min(g.gizmoCount, maxGizmos)
	for i := range limit {
		z := &g.gizmos[i]
		if !z.active {
			continue
		}
		spanMaxX := z.homeX
		switch z.kind {
		case gizmoWindUpdraft:
			g.hasUpdrafts = true
		case gizmoSlumberGate:
			g.hasSlumberGates = true
			if z.x < g.gateMinX {
				g.gateMinX = z.x
			}
			if z.x > g.gateMaxX {
				g.gateMaxX = z.x
			}
		case gizmoMovingPlat:
			if z.mode == 0 {
				spanMaxX = z.homeX + z.rangePx
			}
		}
		if z.homeX < g.gizmoMinX {
			g.gizmoMinX = z.homeX
		}
		if spanMaxX > g.gizmoMaxX {
			g.gizmoMaxX = spanMaxX
		}
		if arenaStartPx > 0 && spanMaxX+48 >= arenaStartPx {
			g.hasArenaGizmos = true
		}
	}
}

// initStageGizmos resets the stage gizmo pool and populates active gizmos from desc.
func (g *chibiTenshiGame) initStageGizmos(desc *stageDesc) {
	g.gizmoCount = 0
	g.timedBellActive = false
	for i := range g.gizmos {
		g.gizmos[i] = gizmo{}
	}
	if desc == nil {
		g.refreshGizmoCaches(0)
		return
	}
	count := min(desc.gizmoCount, maxGizmos)
	g.gizmoCount = count
	hasShrine := false
	for i := range count {
		sp := &desc.gizmos[i]
		if sp.kind == gizmoNone {
			continue
		}
		z := &g.gizmos[i]
		z.kind = sp.kind
		z.id = sp.id
		z.mode = sp.mode
		z.active = true
		z.x = sp.x
		z.y = sp.y
		z.homeX = sp.x
		z.homeY = sp.y
		z.rangePx = sp.rangePx
		z.dir = 1

		switch z.kind {
		case gizmoWindUpdraft:
			if z.rangePx <= 0 {
				z.rangePx = defaultUpdraftHeight
			}
		case gizmoMovingPlat:
			if z.rangePx <= 0 {
				z.rangePx = defaultPlatRangePx
			}
		case gizmoCheckpoint:
			if g.checkpointReached {
				z.triggered = true
			}
		case gizmoStarShrine:
			hasShrine = true
			if z.mode == 0 {
				z.mode = desc.shrineUpgrade
			}
			if z.mode != 0 && (g.save.upgrades&z.mode) != 0 {
				z.triggered = true
			}
		}
	}
	if !hasShrine && desc.shrineUpgrade != 0 && desc.shrineX > 0 && g.gizmoCount < maxGizmos {
		g.gizmos[g.gizmoCount] = gizmo{
			kind:      gizmoStarShrine,
			mode:      desc.shrineUpgrade,
			active:    true,
			triggered: (g.save.upgrades & desc.shrineUpgrade) != 0,
			dir:       1,
			x:         desc.shrineX,
			y:         desc.shrineY,
			homeX:     desc.shrineX,
			homeY:     desc.shrineY,
		}
		g.gizmoCount++
	}
	g.refreshGizmoCaches(int16(desc.arenaStartCol << 3))
}

// updateGizmos advances all active stage gizmos near the camera and applies their
// interactions with Paprika and uncarried Paper Balls.
func (g *chibiTenshiGame) updateGizmos(m *tilemap.Map, px, py int16) {
	g.onMovingPlat = false
	if g.gizmoCount == 0 || (g.arenaLocked && g.bossActive && !g.hasArenaGizmos) {
		return
	}

	cullX := g.camX
	if !g.arenaLocked && (px < cullX || px > cullX+320) {
		cullX = px - 140
	}
	minX := cullX - 32
	maxX := cullX + 336
	if !g.timedBellActive && (maxX < g.gizmoMinX || minX > g.gizmoMaxX+48) {
		return
	}

	footY := py + 8
	alive := g.deathTimer == 0
	pLeft := int16(paprikaBody.HitBox.Left)
	pRight := int16(paprikaBody.HitBox.Right)
	bCount := min(g.ballCount, maxBalls)
	gLimit := min(g.gizmoCount, maxGizmos)
	worldPx := int16(chibiten.ScreenWidth)
	if m != nil {
		worldPx = int16(m.WidthTiles << 3)
	}

	anyTimedBell := false
	for i := range gLimit {
		z := &g.gizmos[i]
		if !z.active {
			continue
		}
		if z.x+48 < minX || z.x > maxX {
			if z.kind == gizmoMovingPlat {
				z.dx = 0
				z.dy = 0
			} else if z.kind == gizmoBellSwitch && z.mode == 1 && z.triggered && z.timer > 0 {
				z.timer--
				if z.timer == 0 {
					z.triggered = false
					if !g.anyTriggeredBellForGate(z.id) {
						g.setLinkedGatesTriggered(z.id, false, 0)
					}
				} else {
					g.syncLinkedGateTimers(z.id, z.timer)
					anyTimedBell = true
				}
			}
			continue
		}

		switch z.kind {
		case gizmoBounceCloud:
			if z.animTick > 0 {
				z.animTick--
			}
			if alive && paprikaBody.VY >= 0 &&
				px+pRight > z.x+2 && px-pLeft < z.x+30 &&
				footY >= z.y-4 && footY <= z.y+10 {
				launchVY := bounceCloudNormalVY
				if input.IsHeld(0, input.BtnA) || g.jumpBufTimer > 0 {
					launchVY = bounceCloudBoostVY
				}
				paprikaBody.VY = launchVY
				paprikaBody.Grounded = false
				g.jumpCutAllowed = false
				g.coyoteTimer = 0
				g.jumpBufTimer = 0
				z.animTick = 18
				playSFX(sfxBounceCloud)
				g.spawnParticle(z.x+10, z.y, -1, -1, 16, partSparkle)
				g.spawnParticle(z.x+22, z.y, 1, -1, 16, partSparkle)
			}
			if g.hasActiveBalls {
				for j := range bCount {
					b := &g.balls[j]
					if b.carried || b.consumed || b.vy < 0 || (b.vx == 0 && b.vy == 0) || b.x+16 <= z.x || b.x >= z.x+32 {
						continue
					}
					if b.y+13 >= z.y-4 && b.y <= z.y+12 {
						b.vy = -16
						g.hasActiveBalls = true
						g.visBallDirty = true
						z.animTick = 12
						playSFX(sfxBounceCloud)
					}
				}
			}

		case gizmoWindUpdraft:
			topY := z.y - z.rangePx
			for j := range bCount {
				b := &g.balls[j]
				if b.carried || b.consumed || b.x+16 <= z.x || b.x >= z.x+24 {
					continue
				}
				if b.y+13 > topY && b.y < z.y {
					if b.vy > -6 {
						b.vy = -6
						g.hasActiveBalls = true
						g.visBallDirty = true
					}
				}
			}

		case gizmoBellSwitch:
			if z.animTick > 0 {
				z.animTick--
			}
			if z.mode == 1 && z.triggered && z.timer > 0 {
				z.timer--
				if z.timer > 0 && z.timer <= timedBellWarnFrames && (z.timer&15) == 0 {
					playSFX(sfxTextBlip)
				}
				if z.timer == 0 {
					z.triggered = false
					if !g.anyTriggeredBellForGate(z.id) {
						g.setLinkedGatesTriggered(z.id, false, 0)
					}
				} else {
					g.syncLinkedGateTimers(z.id, z.timer)
					anyTimedBell = true
				}
			}

		case gizmoSlumberGate:
			if z.triggered {
				if z.gateOffset < slumberGateMaxOffset {
					z.gateOffset = min(z.gateOffset+2, slumberGateMaxOffset)
				}
			} else if z.gateOffset > 0 {
				if z.gateOffset >= 2 {
					z.gateOffset -= 2
				} else {
					z.gateOffset = 0
				}
			}

		case gizmoMovingPlat:
			prevX := z.x
			prevY := z.y
			z.dx = 0
			z.dy = 0
			if z.timer > 0 {
				z.timer--
			} else {
				if z.dir == 0 {
					z.dir = 1
				}
				if z.mode == 0 {
					z.x += int16(z.dir)
					platMaxX := z.homeX + z.rangePx
					if z.x >= platMaxX {
						z.x = platMaxX
						z.dir = -1
						z.timer = movingPlatPauseTicks
					} else if z.x <= z.homeX {
						z.x = z.homeX
						z.dir = 1
						z.timer = movingPlatPauseTicks
					}
				} else {
					z.y -= int16(z.dir)
					minY := z.homeY - z.rangePx
					if z.y <= minY {
						z.y = minY
						z.dir = -1
						z.timer = movingPlatPauseTicks
					} else if z.y >= z.homeY {
						z.y = z.homeY
						z.dir = 1
						z.timer = movingPlatPauseTicks
					}
				}
				z.dx = z.x - prevX
				z.dy = z.y - prevY
			}

			// Test rider support against (prevX, prevY) so trailing edges never slip off before carry.
			if alive && paprikaBody.VY >= 0 &&
				px+pRight > prevX && px-pLeft < prevX+48 &&
				footY >= prevY-4 && footY <= prevY+8 {
				targetY := z.y - 8
				// Guard upward carry against crushing Paprika's head into solid ceilings.
				if z.dy < 0 && stageProbeCeiling(m, px-pLeft+1, px+pRight-1, targetY-int16(paprikaBody.HitBox.Top)) {
					targetY = py
				}
				paprikaBody.Y = int32(targetY) << physics.SubShift9
				if z.dx != 0 && !g.playerBlockedBySolidX(m, px+z.dx, targetY, z.dx) {
					paprikaBody.X += int32(z.dx) << physics.SubShift9
				}
				paprikaBody.VY = 0
				paprikaBody.Grounded = true
				g.onMovingPlat = true
				px = int16(paprikaBody.X >> physics.SubShift9)
				py = int16(paprikaBody.Y >> physics.SubShift9)
				footY = py + 8
			}

			for j := range bCount {
				b := &g.balls[j]
				if b.carried || b.consumed || b.vy < 0 {
					continue
				}
				wasOverPrev := b.x+16 > prevX && b.x < prevX+48 && b.y >= prevY-17 && b.y <= prevY-5
				if !wasOverPrev {
					continue
				}
				nextBX := b.x + z.dx
				nextBY := z.y - 13
				if nextBX >= 8 && nextBX <= worldPx-24 &&
					!g.solidBoxOverlap(m, nextBX+1, nextBY+1, nextBX+14, nextBY+14) &&
					!g.boxHitsClosedGate(nextBX, nextBY, nextBX+16, nextBY+16) {
					b.x = nextBX
					b.y = nextBY
					b.vy = 0
					if z.dx != 0 || z.dy != 0 {
						g.visBallDirty = true
					}
				} else {
					// Ball blocked by wall/ceiling while platform moves away: wake gravity so it never floats.
					b.vy = 1
					g.hasActiveBalls = true
					g.visBallDirty = true
				}
			}

		case gizmoCheckpoint:
			if z.triggered {
				continue
			}
			if alive && px+10 > z.x+4 && px-10 < z.x+28 && footY > z.y && py-16 < z.y+32 {
				z.triggered = true
				g.checkpointReached = true
				g.checkpointX = z.x + 16
				g.checkpointY = z.y + 24
				g.hp = min(g.hp+1, maxHP)
				playSFX(sfxCheckpoint)
				g.spawnParticle(z.x+8, z.y+8, -1, -1, 22, partSparkle)
				g.spawnParticle(z.x+16, z.y+4, 0, -1, 24, partSparkle)
				g.spawnParticle(z.x+24, z.y+8, 1, -1, 22, partSparkle)
				g.spawnParticle(z.x+16, z.y+2, 0, -1, 28, partHeart)
				g.recordProgressSave()
			}

		case gizmoStarShrine:
			if z.triggered {
				continue
			}
			if alive && px+pRight > z.x && px-pLeft < z.x+24 && footY > z.y && py-16 < z.y+32 {
				z.triggered = true
				g.shrineCollected = true
				g.unlockAbility(z.mode, z.x+12, z.y+8)
			}
		}
	}
	g.timedBellActive = anyTimedBell
}

// playerBlockedBySolidX reports whether shifting Paprika horizontally to nextPX at center Y
// would push her leading hitbox edge into a solid map tile.
func (g *chibiTenshiGame) playerBlockedBySolidX(m *tilemap.Map, nextPX, nextPY, dx int16) bool {
	if m == nil {
		return false
	}
	edgeX := nextPX + int16(paprikaBody.HitBox.Right)
	if dx < 0 {
		edgeX = nextPX - int16(paprikaBody.HitBox.Left)
	}
	col := edgeX >> 3
	rowTop := (nextPY - int16(paprikaBody.HitBox.Top) + 2) >> 3
	rowBot := (nextPY + int16(paprikaBody.HitBox.Bottom) - 2) >> 3
	for r := rowTop; r <= rowBot; r++ {
		if stageAttrAtTile(m, col, r) == tilemap.AttrSolid {
			return true
		}
	}
	return false
}

// anyTriggeredBellForGate reports whether any active Bell Switch linked to gateID is triggered.
func (g *chibiTenshiGame) anyTriggeredBellForGate(gateID uint8) bool {
	limit := min(g.gizmoCount, maxGizmos)
	for i := range limit {
		z := &g.gizmos[i]
		if z.active && z.kind == gizmoBellSwitch && z.id == gateID && z.triggered {
			return true
		}
	}
	return false
}

// setLinkedGatesTriggered opens or closes every active Slumber Gate matching gateID.
// Returns true if any gate transitioned into the requested state.
func (g *chibiTenshiGame) setLinkedGatesTriggered(gateID uint8, open bool, timer uint16) bool {
	if gateID == 0 {
		return false
	}
	changed := false
	limit := min(g.gizmoCount, maxGizmos)
	for i := range limit {
		gate := &g.gizmos[i]
		if !gate.active || gate.kind != gizmoSlumberGate || gate.id != gateID {
			continue
		}
		if gate.triggered != open {
			gate.triggered = open
			changed = true
		}
		if open {
			gate.timer = timer
		} else {
			gate.timer = 0
		}
	}
	return changed
}

// syncLinkedGateTimers propagates remaining timed-bell ticks to linked Slumber Gates
// so their 90-frame pre-close warning blink fires reliably.
func (g *chibiTenshiGame) syncLinkedGateTimers(gateID uint8, timer uint16) {
	if gateID == 0 {
		return
	}
	limit := min(g.gizmoCount, maxGizmos)
	for i := range limit {
		gate := &g.gizmos[i]
		if gate.active && gate.kind == gizmoSlumberGate && gate.id == gateID && gate.triggered {
			gate.timer = timer
		}
	}
}

// countTriggeredClimaxBells counts active arena Bell Switches that have already been rung.
func (g *chibiTenshiGame) countTriggeredClimaxBells(arenaStartPx int16) uint8 {
	var count uint8
	limit := min(g.gizmoCount, maxGizmos)
	for i := range limit {
		z := &g.gizmos[i]
		if z.active && z.kind == gizmoBellSwitch && z.x >= arenaStartPx && z.triggered {
			count++
		}
	}
	return count
}

// ringBellAt triggers any active Bell Switch within AABB radius of (cx, cy),
// opens linked Slumber Gates, awards first-ring score, and notifies climax handlers.
func (g *chibiTenshiGame) ringBellAt(cx, cy, radius int16) bool {
	desc := g.activeStageDesc()
	arenaStartPx := int16(desc.arenaStartCol << 3)
	rung := false

	limit := min(g.gizmoCount, maxGizmos)
	for i := range limit {
		z := &g.gizmos[i]
		if !z.active || z.kind != gizmoBellSwitch {
			continue
		}
		if abs16(cx-(z.x+8)) > radius+8 || abs16(cy-(z.y+8)) > radius+8 {
			continue
		}
		if z.triggered && (z.mode != 1 || z.animTick > 0) {
			continue
		}

		firstTime := !z.triggered
		z.triggered = true
		z.animTick = 24
		var bellTimer uint16
		if z.mode == 1 {
			z.timer = timedBellDuration
			bellTimer = timedBellDuration
			g.timedBellActive = true
		}
		playSFX(sfxBellSwitch)
		g.spawnParticle(z.x+4, z.y+4, -1, -1, 20, partSparkle)
		g.spawnParticle(z.x+12, z.y+4, 1, -1, 20, partSparkle)

		if firstTime {
			g.addScore(150)
			if desc.climaxBellsReq > 0 && z.x >= arenaStartPx {
				g.onClimaxBellRung(desc)
			}
		}

		if g.setLinkedGatesTriggered(z.id, true, bellTimer) {
			playSFX(sfxGateOpen)
		}
		rung = true
	}

	return rung
}

// boxHitsClosedGate reports whether an axis-aligned box overlaps any closed/closing Slumber Gate.
func (g *chibiTenshiGame) boxHitsClosedGate(x0, y0, x1, y1 int16) bool {
	if !g.hasSlumberGates || (g.arenaLocked && g.bossActive) || x1 <= g.gateMinX || x0 >= g.gateMaxX+16 {
		return false
	}
	limit := min(g.gizmoCount, maxGizmos)
	for i := range limit {
		z := &g.gizmos[i]
		if !z.active || z.kind != gizmoSlumberGate || z.gateOffset >= slumberGateMaxOffset || x1 <= z.x || x0 >= z.x+16 {
			continue
		}
		gateTop := z.y - int16(z.gateOffset)
		gateBot := gateTop + 48
		if y1 > gateTop && y0 < gateBot {
			return true
		}
	}
	return false
}

// resolveSlumberGatesForPlayer pushes Paprika horizontally out of any solid Slumber Gate
// while respecting adjacent solid map tiles and world/arena bounds.
func (g *chibiTenshiGame) resolveSlumberGatesForPlayer(m *tilemap.Map, px, py, minXpx, maxXpx int16) {
	if !g.hasSlumberGates || (g.arenaLocked && g.bossActive) || px+16 <= g.gateMinX || px-16 >= g.gateMaxX+16 {
		return
	}
	left := int16(paprikaBody.HitBox.Left)
	right := int16(paprikaBody.HitBox.Right)
	top := int16(paprikaBody.HitBox.Top)
	bot := int16(paprikaBody.HitBox.Bottom)
	pL := px - left
	pR := px + right
	pT := py - top
	pB := py + bot

	limit := min(g.gizmoCount, maxGizmos)
	for i := range limit {
		z := &g.gizmos[i]
		if !z.active || z.kind != gizmoSlumberGate || z.gateOffset >= slumberGateMaxOffset || pR <= z.x || pL >= z.x+16 {
			continue
		}
		gateTop := z.y - int16(z.gateOffset)
		gateBot := gateTop + 48
		if pB > gateTop && pT < gateBot {
			leftX := z.x - right
			rightX := z.x + 16 + left
			wantLeft := px < z.x+8
			newPX := rightX
			if wantLeft {
				newPX = leftX
				if newPX < minXpx || g.playerBlockedBySolidX(m, newPX, py, -1) {
					if rightX <= maxXpx && !g.playerBlockedBySolidX(m, rightX, py, 1) {
						newPX = rightX
					}
				}
			} else if newPX > maxXpx || g.playerBlockedBySolidX(m, newPX, py, 1) {
				if leftX >= minXpx && !g.playerBlockedBySolidX(m, leftX, py, -1) {
					newPX = leftX
				}
			}
			if newPX < minXpx {
				newPX = minXpx
			} else if newPX > maxXpx {
				newPX = maxXpx
			}
			px = newPX
			paprikaBody.X = int32(px) << physics.SubShift9
			paprikaBody.VX = 0
			pL = px - left
			pR = px + right
		}
	}
}

// ballHitsClosedGate bounces an uncarried Paper Ball off any closed Slumber Gate.
func (g *chibiTenshiGame) ballHitsClosedGate(b *paperBall) bool {
	if !g.hasSlumberGates || (g.arenaLocked && g.bossActive) || b == nil || b.carried || b.consumed || b.x+16 <= g.gateMinX || b.x >= g.gateMaxX+16 {
		return false
	}
	limit := min(g.gizmoCount, maxGizmos)
	for i := range limit {
		z := &g.gizmos[i]
		if !z.active || z.kind != gizmoSlumberGate || z.gateOffset >= slumberGateMaxOffset || b.x+16 <= z.x || b.x >= z.x+16 {
			continue
		}
		gateTop := z.y - int16(z.gateOffset)
		gateBot := gateTop + 48
		if b.y+16 > gateTop && b.y < gateBot {
			b.vx = -(b.vx >> 1)
			if b.x+8 < z.x+8 {
				b.x = z.x - 16
			} else {
				b.x = z.x + 16
			}
			return true
		}
	}
	return false
}

// isPlayerInUpdraft reports whether Paprika currently overlaps any active Wind Updraft column.
func (g *chibiTenshiGame) isPlayerInUpdraft() bool {
	if !g.hasUpdrafts {
		return false
	}
	px := int16(paprikaBody.X >> physics.SubShift9)
	py := int16(paprikaBody.Y >> physics.SubShift9)
	footY := py + 8
	pL := px - int16(paprikaBody.HitBox.Left)
	pR := px + int16(paprikaBody.HitBox.Right)

	limit := min(g.gizmoCount, maxGizmos)
	for i := range limit {
		z := &g.gizmos[i]
		if !z.active || z.kind != gizmoWindUpdraft || pR <= z.x || pL >= z.x+24 {
			continue
		}
		if footY > z.y-z.rangePx && py-16 < z.y {
			return true
		}
	}
	return false
}

// spawnArenaUpdraft creates or refreshes a Wind Updraft in an unused or off-screen gizmo slot.
func (g *chibiTenshiGame) spawnArenaUpdraft(arenaLeft, x, y, rangePx int16) {
	slot := -1
	for i := range g.gizmos {
		z := &g.gizmos[i]
		if z.active && z.kind == gizmoWindUpdraft && abs16(z.x-x) <= 16 && z.y == y {
			z.rangePx = rangePx
			if uint8(i) >= g.gizmoCount {
				g.gizmoCount = uint8(i) + 1
			}
			g.refreshGizmoCaches(arenaLeft)
			return
		}
		if !z.active && slot < 0 {
			slot = i
		}
	}
	if slot < 0 {
		for i := range g.gizmos {
			if g.gizmos[i].x+64 < arenaLeft {
				slot = i
				break
			}
		}
	}
	if slot < 0 {
		return
	}
	g.gizmos[slot] = gizmo{
		kind:    gizmoWindUpdraft,
		active:  true,
		x:       x,
		y:       y,
		homeX:   x,
		homeY:   y,
		rangePx: rangePx,
		dir:     1,
	}
	if uint8(slot) >= g.gizmoCount {
		g.gizmoCount = uint8(slot) + 1
	}
	g.refreshGizmoCaches(arenaLeft)
	g.spawnParticle(x+12, y-16, 0, -2, 24, partSparkle)
	g.spawnParticle(x+12, y-48, 0, -2, 24, partSparkle)
}

// activateNemuPhase3Updrafts ignites the Observatory Wind Updrafts for Count Nemu's Phase 3
// so Cat-Girl can soar above Mega-Yawn wind gusts and reflect drifting Dream-Orbs.
func (g *chibiTenshiGame) activateNemuPhase3Updrafts(arenaLeft int16) {
	// Align center updraft to arenaLeft+144 so it upgrades Stage 5's existing center updraft cleanly.
	g.spawnArenaUpdraft(arenaLeft, arenaLeft+144, arenaFloorY, 128)
	g.spawnArenaUpdraft(arenaLeft, arenaLeft+56, arenaFloorY, 104)
	g.spawnArenaUpdraft(arenaLeft, arenaLeft+240, arenaFloorY, 104)
}
