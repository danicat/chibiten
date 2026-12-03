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

// Standard subpixel shifts used by Chibiten games.
const (
	SubShift9   uint8 = 9  // 512 subpixels/px
	SubShiftQ16 uint8 = 16 // 65536 subpixels/px (fixed.Q16_16)
)

// SlopeKind identifies standard 16-bit platformer sloped tile geometry.
type SlopeKind uint8

const (
	SlopeNone         SlopeKind = iota
	SlopeFloor45L               // ascends left-to-right (bottom-left to top-right)
	SlopeFloor45R               // descends left-to-right (top-left to bottom-right)
	SlopeFloor22LLo             // gentle 22.5 deg ascending left-to-right, lower half
	SlopeFloor22LHi             // gentle 22.5 deg ascending left-to-right, upper half
	SlopeFloor22RHi             // gentle 22.5 deg descending left-to-right, upper half
	SlopeFloor22RLo             // gentle 22.5 deg descending left-to-right, lower half
	SlopeCeil45L                // ceiling sloping up left-to-right
	SlopeCeil45R                // ceiling sloping down left-to-right
)

// SlopeSurfaceOffset returns the vertical surface offset in pixels from the top of a tile
// of height tileSize (typically 8 or 16) at horizontal pixel position localX in [0, tileSize-1].
// Returns -1 when kind is SlopeNone.
func SlopeSurfaceOffset(kind SlopeKind, localX, tileSize uint8) int16 {
	if kind == SlopeNone || tileSize == 0 {
		return -1
	}
	if localX >= tileSize {
		localX = tileSize - 1
	}
	ts := int16(tileSize)
	lx := int16(localX)
	half := ts >> 1
	switch kind {
	case SlopeFloor45L:
		return ts - 1 - lx
	case SlopeFloor45R:
		return lx
	case SlopeFloor22LLo:
		return ts - 1 - (lx >> 1)
	case SlopeFloor22LHi:
		return half - 1 - (lx >> 1)
	case SlopeFloor22RHi:
		return lx >> 1
	case SlopeFloor22RLo:
		return half + (lx >> 1)
	case SlopeCeil45L:
		return ts - 1 - lx
	case SlopeCeil45R:
		return lx
	default:
		return -1
	}
}

// ResolveSlopeFloor snaps b's feet onto a sloped floor tile at world top Y = tileTopY
// when the body's bottom crosses the slope surface while falling or walking (VY >= 0).
func (b *Body) ResolveSlopeFloor(subShift uint8, tileTopY int16, localX, tileSize uint8, kind SlopeKind) bool {
	if b.VY < 0 {
		return false
	}
	off := SlopeSurfaceOffset(kind, localX, tileSize)
	if off < 0 {
		return false
	}
	surfaceY := tileTopY + off
	feetY := int16(b.Y>>subShift) + int16(b.HitBox.Bottom)
	if feetY >= surfaceY && feetY <= tileTopY+int16(tileSize) {
		b.Y = int32(surfaceY-int16(b.HitBox.Bottom)) << subShift
		b.VY = 0
		b.Grounded = true
		return true
	}
	return false
}
