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

package physics

import "github.com/danicat/chibiten/tilemap"

// MoveAndCollide advances b against tilemap.Map using subShift (e.g. 9 for 512 subpx/px)
// and resolves solid horizontal walls, ceilings, and floors.
func (b *Body) MoveAndCollide(m *tilemap.Map, subShift uint8, checkOneWay bool) (hitX, hitY bool) {
	if m == nil {
		b.Integrate()
		return false, false
	}

	nextX := b.X + int32(b.VX)
	topPx := int16((b.Y >> subShift) - int32(b.HitBox.Top) + 1)
	botPx := int16((b.Y >> subShift) + int32(b.HitBox.Bottom) - 1)
	if botPx < topPx {
		botPx = topPx
	}
	if b.VX > 0 {
		rightPx := int16((nextX >> subShift) + int32(b.HitBox.Right))
		if m.ProbeWall(rightPx, topPx, botPx) {
			tileLeft := (rightPx >> 3) << 3
			nextX = int32(tileLeft-int16(b.HitBox.Right)) << subShift
			b.VX = 0
			hitX = true
		}
	} else if b.VX < 0 {
		leftPx := int16((nextX >> subShift) - int32(b.HitBox.Left))
		if m.ProbeWall(leftPx, topPx, botPx) {
			tileRight := ((leftPx >> 3) + 1) << 3
			nextX = int32(tileRight+int16(b.HitBox.Left)) << subShift
			b.VX = 0
			hitX = true
		}
	}
	b.X = nextX

	nextY := b.Y + int32(b.VY)
	leftEdge := int16((b.X >> subShift) - int32(b.HitBox.Left) + 1)
	rightEdge := int16((b.X >> subShift) + int32(b.HitBox.Right) - 1)
	b.Grounded = false
	if b.VY >= 0 {
		curFeet := int16((b.Y >> subShift) + int32(b.HitBox.Bottom))
		newFeet := int16((nextY >> subShift) + int32(b.HitBox.Bottom))
		dist := newFeet - curFeet
		if dist < 1 {
			dist = 1
		}
		if fy, _, ok := m.ProbeFloor(leftEdge, curFeet, dist, checkOneWay); ok && fy <= newFeet {
			nextY = int32(fy-int16(b.HitBox.Bottom)) << subShift
			b.VY = 0
			b.Grounded = true
			hitY = true
		} else if fy, _, ok := m.ProbeFloor(rightEdge, curFeet, dist, checkOneWay); ok && fy <= newFeet {
			nextY = int32(fy-int16(b.HitBox.Bottom)) << subShift
			b.VY = 0
			b.Grounded = true
			hitY = true
		} else if rightEdge-leftEdge >= 16 {
			if fy, _, ok := m.ProbeFloor((leftEdge+rightEdge)>>1, curFeet, dist, checkOneWay); ok && fy <= newFeet {
				nextY = int32(fy-int16(b.HitBox.Bottom)) << subShift
				b.VY = 0
				b.Grounded = true
				hitY = true
			}
		}
	} else {
		headPx := int16((nextY >> subShift) - int32(b.HitBox.Top))
		if m.ProbeCeiling(leftEdge, rightEdge, headPx) {
			tileBot := ((headPx >> 3) + 1) << 3
			nextY = int32(tileBot+int16(b.HitBox.Top)) << subShift
			b.VY = 0
			hitY = true
		}
	}
	b.Y = nextY
	return hitX, hitY
}
