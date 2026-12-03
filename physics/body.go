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

// Box stores pixel extents relative to an entity's center/origin.
type Box struct {
	Left   uint8
	Right  uint8
	Top    uint8
	Bottom uint8
}

// Body is an embeddable 2D fixed-point kinematics value struct.
type Body struct {
	X        int32
	Y        int32
	VX       int16
	VY       int16
	HitBox   Box
	Grounded bool
}

// ClampVX bounds VX into [-maxAbs, maxAbs].
func (b *Body) ClampVX(maxAbs int16) {
	if b.VX > maxAbs {
		b.VX = maxAbs
	} else if b.VX < -maxAbs {
		b.VX = -maxAbs
	}
}

// ClampVY bounds VY into [-maxAbs, maxAbs].
func (b *Body) ClampVY(maxAbs int16) {
	if b.VY > maxAbs {
		b.VY = maxAbs
	} else if b.VY < -maxAbs {
		b.VY = -maxAbs
	}
}

// ClampSpeed bounds both VX and VY into [-maxX, maxX] and [-maxY, maxY].
func (b *Body) ClampSpeed(maxX, maxY int16) {
	b.ClampVX(maxX)
	b.ClampVY(maxY)
}

// ApplyGravity adds grav to VY and clamps to maxFall.
func (b *Body) ApplyGravity(grav, maxFall int16) {
	b.VY += grav
	if b.VY > maxFall {
		b.VY = maxFall
	}
}

// Integrate advances X and Y by VX and VY.
func (b *Body) Integrate() {
	b.X += int32(b.VX)
	b.Y += int32(b.VY)
}

// MoveX sets VX toward facingRight (+speed or -speed).
func (b *Body) MoveX(facingRight bool, speed int16) {
	if facingRight {
		b.VX = speed
	} else {
		b.VX = -speed
	}
}

// AccelX adds speed along facingRight.
func (b *Body) AccelX(facingRight bool, accel int16) {
	if facingRight {
		b.VX += accel
	} else {
		b.VX -= accel
	}
}

// OverlapAABB reports whether half-open/closed AABBs [ax1,ax2)x[ay1,ay2) and [bx1,bx2)x[by1,by2) overlap.
func OverlapAABB(ax1, ay1, ax2, ay2, bx1, by1, bx2, by2 int32) bool {
	return ax1 < bx2 && ax2 > bx1 && ay1 < by2 && ay2 > by1
}

// Overlaps reports whether b and other's HitBoxes overlap in subpixel coordinates shifted by subShift.
func (b *Body) Overlaps(other *Body, subShift uint8) bool {
	ax1 := b.X - (int32(b.HitBox.Left) << subShift)
	ax2 := b.X + (int32(b.HitBox.Right) << subShift)
	ay1 := b.Y - (int32(b.HitBox.Top) << subShift)
	ay2 := b.Y + (int32(b.HitBox.Bottom) << subShift)

	bx1 := other.X - (int32(other.HitBox.Left) << subShift)
	bx2 := other.X + (int32(other.HitBox.Right) << subShift)
	by1 := other.Y - (int32(other.HitBox.Top) << subShift)
	by2 := other.Y + (int32(other.HitBox.Bottom) << subShift)

	return OverlapAABB(ax1, ay1, ax2, ay2, bx1, by1, bx2, by2)
}

// OverlapsPoint reports whether subpixel point (px, py) lies inside b's HitBox.
func (b *Body) OverlapsPoint(px, py int32, subShift uint8) bool {
	ax1 := b.X - (int32(b.HitBox.Left) << subShift)
	ax2 := b.X + (int32(b.HitBox.Right) << subShift)
	ay1 := b.Y - (int32(b.HitBox.Top) << subShift)
	ay2 := b.Y + (int32(b.HitBox.Bottom) << subShift)
	return px >= ax1 && px <= ax2 && py >= ay1 && py <= ay2
}

// DistWithin reports whether |b.X-ox| < dx && |b.Y-oy| < dy.
func (b *Body) DistWithin(ox, oy, dx, dy int32) bool {
	return b.X > ox-dx && b.X < ox+dx && b.Y > oy-dy && b.Y < oy+dy
}
