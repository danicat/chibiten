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

// Canonical 4-bit collision tile attributes (0..15) shared with tilemap.ChunkMap.
// Values 0..4 match tilemap.AttrAir..tilemap.AttrHazard; 5..7 add conveyors and solid hazards;
// 8..13 encode 45 deg and 22.5 deg floor slope height profiles; 14..15 encode 45 deg ceiling slopes.
const (
	TileAttrAir         uint8 = tilemap.AttrAir    // 0: passable air
	TileAttrSolid       uint8 = tilemap.AttrSolid  // 1: full solid 8x8 block
	TileAttrOneWay      uint8 = tilemap.AttrOneWay // 2: one-way floor (solid from above)
	TileAttrClimb       uint8 = tilemap.AttrLadder // 3: climbable ladder/vine volume
	TileAttrHazard      uint8 = tilemap.AttrHazard // 4: non-solid damage hazard volume
	TileAttrConveyorL   uint8 = 5                  // 5: solid floor pushing left
	TileAttrConveyorR   uint8 = 6                  // 6: solid floor pushing right
	TileAttrSolidHazard uint8 = 7                  // 7: solid block that also deals hazard contact
	TileAttrSlope45L    uint8 = 8                  // 8: 45 deg ascending floor slope L->R
	TileAttrSlope45R    uint8 = 9                  // 9: 45 deg descending floor slope L->R
	TileAttrSlope22LLo  uint8 = 10                 // 10: 22.5 deg ascending floor slope lower half
	TileAttrSlope22LHi  uint8 = 11                 // 11: 22.5 deg ascending floor slope upper half
	TileAttrSlope22RHi  uint8 = 12                 // 12: 22.5 deg descending upper half
	TileAttrSlope22RLo  uint8 = 13                 // 13: 22.5 deg descending lower half
	TileAttrCeil45L     uint8 = 14                 // 14: 45 deg ceiling ascending L->R
	TileAttrCeil45R     uint8 = 15                 // 15: 45 deg ceiling descending L->R
)

// ContactFlags is a bitmask returned by ResolveChunkBody / ResolveChunkMapBody
// describing every wall, floor, ceiling, slope, ladder, conveyor, and hazard interaction.
type ContactFlags uint16

const (
	ContactNone       ContactFlags = 0
	ContactWallLeft   ContactFlags = 1 << 0
	ContactWallRight  ContactFlags = 1 << 1
	ContactFloor      ContactFlags = 1 << 2
	ContactCeiling    ContactFlags = 1 << 3
	ContactOneWay     ContactFlags = 1 << 4
	ContactSlope      ContactFlags = 1 << 5
	ContactClimb      ContactFlags = 1 << 6
	ContactHazard     ContactFlags = 1 << 7
	ContactConveyorL  ContactFlags = 1 << 8
	ContactConveyorR  ContactFlags = 1 << 9
	ContactIce        ContactFlags = 1 << 10
	ContactPatrolWall ContactFlags = 1 << 11
)

// AttrLookup returns the 4-bit collision attribute (0..15) for world tile coordinates (tx, ty).
type AttrLookup func(tx, ty int) uint8

// AttrSlopeKind maps a 4-bit tile attribute onto its SlopeKind, or SlopeNone for non-slopes.
func AttrSlopeKind(attr uint8) SlopeKind {
	switch attr & 0x0F {
	case TileAttrSlope45L:
		return SlopeFloor45L
	case TileAttrSlope45R:
		return SlopeFloor45R
	case TileAttrSlope22LLo:
		return SlopeFloor22LLo
	case TileAttrSlope22LHi:
		return SlopeFloor22LHi
	case TileAttrSlope22RHi:
		return SlopeFloor22RHi
	case TileAttrSlope22RLo:
		return SlopeFloor22RLo
	case TileAttrCeil45L:
		return SlopeCeil45L
	case TileAttrCeil45R:
		return SlopeCeil45R
	default:
		return SlopeNone
	}
}

// SlopeHeightAt returns the vertical pixel offset (0..7) from the top of an 8x8 tile
// at localX in [0..7] for a sloped 4-bit attribute, or -1 if attr is not a slope.
func SlopeHeightAt(attr, localX uint8) int16 {
	return SlopeSurfaceOffset(AttrSlopeKind(attr), localX&7, 8)
}

// IsSolidAttr reports whether attr acts as a full 8x8 solid wall/floor/ceiling block.
func IsSolidAttr(attr uint8) bool {
	switch attr & 0x0F {
	case TileAttrSolid, TileAttrConveyorL, TileAttrConveyorR, TileAttrSolidHazard:
		return true
	default:
		return false
	}
}

// IsFloorSlopeAttr reports whether attr encodes one of the floor slope height profiles.
func IsFloorSlopeAttr(attr uint8) bool {
	a := attr & 0x0F
	return a >= TileAttrSlope45L && a <= TileAttrSlope22RLo
}

// IsCeilSlopeAttr reports whether attr encodes a ceiling slope profile.
func IsCeilSlopeAttr(attr uint8) bool {
	a := attr & 0x0F
	return a == TileAttrCeil45L || a == TileAttrCeil45R
}

// IsClimbAttr reports whether attr marks a climbable ladder/vine tile.
func IsClimbAttr(attr uint8) bool {
	return (attr & 0x0F) == TileAttrClimb
}

// IsHazardAttr reports whether attr deals hazard contact damage.
func IsHazardAttr(attr uint8) bool {
	a := attr & 0x0F
	return a == TileAttrHazard || a == TileAttrSolidHazard
}

// ConveyorDir returns -1 for TileAttrConveyorL, +1 for TileAttrConveyorR, or 0 otherwise.
func ConveyorDir(attr uint8) int8 {
	switch attr & 0x0F {
	case TileAttrConveyorL:
		return -1
	case TileAttrConveyorR:
		return 1
	default:
		return 0
	}
}

func lookupTileAttr(cm *tilemap.ChunkMap, m *tilemap.Map, attrAt AttrLookup, tx, ty int) uint8 {
	if cm != nil {
		return cm.AttrAt(tx, ty)
	}
	if m != nil {
		return m.AttrAtTile(int16(tx), int16(ty))
	}
	if attrAt != nil {
		return attrAt(tx, ty)
	}
	return TileAttrAir
}

// ResolveChunkBody advances b and resolves 4-bit tile attributes (solid walls, ceilings,
// flat floors, one-way platforms, floor/ceiling slopes, climb volumes, conveyors, and hazards)
// queried through attrAt with zero heap allocations.
func ResolveChunkBody(b *Body, attrAt AttrLookup, subShift uint8, checkOneWay bool) ContactFlags {
	return resolveTileBody(b, nil, nil, attrAt, subShift, checkOneWay)
}

// ResolveChunkMapBody advances b and resolves 4-bit tile attributes directly against a
// tilemap.ChunkMap without closures or heap allocations.
func ResolveChunkMapBody(b *Body, cm *tilemap.ChunkMap, subShift uint8, checkOneWay bool) ContactFlags {
	return resolveTileBody(b, cm, nil, nil, subShift, checkOneWay)
}

// ResolveChunk resolves b against cm using 4-bit collision attributes and returns ContactFlags.
func (b *Body) ResolveChunk(cm *tilemap.ChunkMap, subShift uint8, checkOneWay bool) ContactFlags {
	return resolveTileBody(b, cm, nil, nil, subShift, checkOneWay)
}

// ResolveMapBody advances b and resolves 4-bit tile attributes directly against a
// tilemap.Map without closures or heap allocations, matching ResolveChunkMapBody parity.
func ResolveMapBody(b *Body, m *tilemap.Map, subShift uint8, checkOneWay bool) ContactFlags {
	return resolveTileBody(b, nil, m, nil, subShift, checkOneWay)
}

// ResolveMap resolves b against m using 4-bit collision attributes and returns ContactFlags.
func (b *Body) ResolveMap(m *tilemap.Map, subShift uint8, checkOneWay bool) ContactFlags {
	return resolveTileBody(b, nil, m, nil, subShift, checkOneWay)
}

func resolveTileBody(b *Body, cm *tilemap.ChunkMap, m *tilemap.Map, attrAt AttrLookup, subShift uint8, checkOneWay bool) ContactFlags {
	if b == nil {
		return ContactNone
	}
	if cm == nil && m == nil && attrAt == nil {
		b.Integrate()
		return ContactNone
	}

	var flags ContactFlags

	// 1. Horizontal wall pass.
	nextX := b.X + int32(b.VX)
	curCenterX := int16(b.X >> subShift)
	topPx := int16((b.Y >> subShift) - int32(b.HitBox.Top) + 1)
	botPx := int16((b.Y >> subShift) + int32(b.HitBox.Bottom))
	if botPx > topPx && b.VX != 0 {
		onSlope := IsFloorSlopeAttr(lookupTileAttr(cm, m, attrAt, int(curCenterX>>3), int((botPx-1)>>3)))
		ty0 := int(topPx >> 3)
		ty1 := int((botPx - 1) >> 3)
		if b.VX > 0 {
			rightPx := int16((nextX >> subShift) + int32(b.HitBox.Right))
			tx := int(rightPx >> 3)
			hit := false
			for ty := ty0; ty <= ty1; ty++ {
				a := lookupTileAttr(cm, m, attrAt, tx, ty)
				if !IsSolidAttr(a) {
					continue
				}
				// Allow smooth step-up from a floor slope onto a level ledge whose tile above is clear.
				if onSlope && ty == ty1 && !IsSolidAttr(lookupTileAttr(cm, m, attrAt, tx, ty-1)) {
					continue
				}
				hit = true
				if IsHazardAttr(a) {
					flags |= ContactHazard
				}
			}
			if hit {
				tileLeft := (rightPx >> 3) << 3
				nextX = int32(tileLeft-int16(b.HitBox.Right)) << subShift
				b.VX = 0
				flags |= ContactWallRight
			}
		} else if b.VX < 0 {
			leftPx := int16((nextX >> subShift) - int32(b.HitBox.Left))
			tx := int(leftPx >> 3)
			hit := false
			for ty := ty0; ty <= ty1; ty++ {
				a := lookupTileAttr(cm, m, attrAt, tx, ty)
				if !IsSolidAttr(a) {
					continue
				}
				if onSlope && ty == ty1 && !IsSolidAttr(lookupTileAttr(cm, m, attrAt, tx, ty-1)) {
					continue
				}
				hit = true
				if IsHazardAttr(a) {
					flags |= ContactHazard
				}
			}
			if hit {
				tileRight := ((leftPx >> 3) + 1) << 3
				nextX = int32(tileRight+int16(b.HitBox.Left)) << subShift
				b.VX = 0
				flags |= ContactWallLeft
			}
		}
	}
	b.X = nextX

	// 2. Vertical floor, slope, one-way, and ceiling pass.
	nextY := b.Y + int32(b.VY)
	centerX := int16(b.X >> subShift)
	leftEdge := int16((b.X >> subShift) - int32(b.HitBox.Left) + 1)
	rightEdge := int16((b.X >> subShift) + int32(b.HitBox.Right) - 1)
	if leftEdge > rightEdge {
		leftEdge = centerX
		rightEdge = centerX
	}

	wasGrounded := b.Grounded
	b.Grounded = false

	type cachedTile struct {
		tx   int
		ty   int
		attr uint8
	}
	var feetCache [3]cachedTile
	feetCacheLen := 0

	if b.VY >= 0 {
		curFeet := int16((b.Y >> subShift) + int32(b.HitBox.Bottom))
		newFeet := int16((nextY >> subShift) + int32(b.HitBox.Bottom))

		// 2a. Probe floor slopes at body horizontal center.
		slopeFound := false
		var slopeY int16
		var slopeTileTop int16
		txCenter := int(centerX >> 3)
		lxCenter := uint8(centerX & 7)
		sMinY := curFeet
		sMaxY := newFeet
		if wasGrounded {
			sMinY = curFeet - 8
			sMaxY = newFeet + 8
		} else if curFeet == newFeet {
			sMinY = curFeet - 1
		}
		for ty := int(sMinY >> 3); ty <= int(sMaxY>>3); ty++ {
			a := lookupTileAttr(cm, m, attrAt, txCenter, ty)
			if !IsFloorSlopeAttr(a) {
				continue
			}
			off := SlopeHeightAt(a, lxCenter)
			if off < 0 {
				continue
			}
			tileTop := int16(ty << 3)
			surfY := tileTop + off
			valid := false
			if wasGrounded {
				valid = surfY >= curFeet-8 && surfY <= newFeet+8
			} else {
				valid = newFeet >= surfY && curFeet <= tileTop+8
			}
			if valid && (!slopeFound || surfY < slopeY) {
				slopeFound = true
				slopeY = surfY
				slopeTileTop = tileTop
			}
		}

		// 2b. Probe flat solid and one-way floors at leftEdge, centerX, rightEdge
		// (deduplicating repeated tile columns when edges map to the same tx).
		flatFound := false
		var flatY int16
		var flatAttr uint8
		centerSolidAboveSlope := false
		dist := newFeet - curFeet
		if dist < 1 {
			dist = 1
		}
		tyStart := int(curFeet >> 3)
		tyEnd := int((curFeet + dist) >> 3)
		probeXs := [3]int16{leftEdge, centerX, rightEdge}
		prevTX := -1
		prevColHit := false
		var prevColTop int16
		for p := 0; p < 3; p++ {
			tx := int(probeXs[p] >> 3)
			if p > 0 && tx == prevTX {
				if p == 1 && prevColHit && slopeFound && prevColTop < slopeTileTop {
					centerSolidAboveSlope = true
				}
				continue
			}
			prevTX = tx
			prevColHit = false
			for ty := tyStart; ty <= tyEnd; ty++ {
				a := lookupTileAttr(cm, m, attrAt, tx, ty)
				top := int16(ty << 3)
				isFloor := IsSolidAttr(a)
				if !isFloor && checkOneWay && (a&0x0F) == TileAttrOneWay && top >= curFeet {
					isFloor = true
				}
				if !isFloor {
					continue
				}
				if feetCacheLen < len(feetCache) {
					feetCache[feetCacheLen] = cachedTile{tx: tx, ty: ty, attr: a}
					feetCacheLen++
				}
				if top <= newFeet {
					prevColHit = true
					prevColTop = top
					if p == 1 && slopeFound && top < slopeTileTop {
						centerSolidAboveSlope = true
					}
					if !flatFound || top < flatY {
						flatFound = true
						flatY = top
						flatAttr = a
					}
				}
				break
			}
		}

		if slopeFound && !centerSolidAboveSlope {
			nextY = int32(slopeY-int16(b.HitBox.Bottom)) << subShift
			b.VY = 0
			b.Grounded = true
			flags |= ContactFloor | ContactSlope
		} else if flatFound {
			nextY = int32(flatY-int16(b.HitBox.Bottom)) << subShift
			b.VY = 0
			b.Grounded = true
			flags |= ContactFloor
			if (flatAttr & 0x0F) == TileAttrOneWay {
				flags |= ContactOneWay
			}
			if dir := ConveyorDir(flatAttr); dir < 0 {
				flags |= ContactConveyorL
			} else if dir > 0 {
				flags |= ContactConveyorR
			}
			if IsHazardAttr(flatAttr) {
				flags |= ContactHazard
			}
		}
	} else {
		headPx := int16((nextY >> subShift) - int32(b.HitBox.Top))
		tyHead := int(headPx >> 3)
		hitCeil := false
		hitSlope := false
		bestCeilY := int16((tyHead + 1) << 3)

		tx0 := int(leftEdge >> 3)
		tx1 := int(rightEdge >> 3)
		txCenter := int(centerX >> 3)
		var centerHeadAttr uint8
		centerHeadFetched := false
		for tx := tx0; tx <= tx1; tx++ {
			a := lookupTileAttr(cm, m, attrAt, tx, tyHead)
			if tx == txCenter {
				centerHeadAttr = a
				centerHeadFetched = true
			}
			if IsSolidAttr(a) {
				hitCeil = true
				if IsHazardAttr(a) {
					flags |= ContactHazard
				}
			}
		}

		// Check ceiling slopes at horizontal center (reusing fetched tile when in [tx0..tx1]).
		if !hitCeil {
			a := centerHeadAttr
			if !centerHeadFetched {
				a = lookupTileAttr(cm, m, attrAt, txCenter, tyHead)
			}
			if IsCeilSlopeAttr(a) {
				off := SlopeHeightAt(a, uint8(centerX&7))
				if off >= 0 {
					ceilY := int16(tyHead<<3) + off + 1
					if headPx < ceilY {
						hitCeil = true
						hitSlope = true
						bestCeilY = ceilY
					}
				}
			}
		}

		if hitCeil {
			nextY = int32(bestCeilY+int16(b.HitBox.Top)) << subShift
			b.VY = 0
			flags |= ContactCeiling
			if hitSlope {
				flags |= ContactSlope
			}
		}
	}
	b.Y = nextY

	// 3. Post-resolution volume scan for climb/ladder and hazard tiles, plus grounded floor surfaces.
	pxX := int16(b.X >> subShift)
	pxY := int16(b.Y >> subShift)
	vLeft := pxX - int16(b.HitBox.Left)
	vRight := pxX + int16(b.HitBox.Right) - 1
	if vRight < vLeft {
		vRight = vLeft
	}
	vTop := pxY - int16(b.HitBox.Top)
	vBot := pxY + int16(b.HitBox.Bottom) - 1
	if vBot < vTop {
		vBot = vTop
	}
	tyFeet := int((pxY + int16(b.HitBox.Bottom)) >> 3)
	feetTx0 := int(leftEdge >> 3)
	feetTx1 := int(rightEdge >> 3)
	feetScannedInVol := false
	volBrokeEarly := false
volScan:
	for ty := int(vTop >> 3); ty <= int(vBot>>3); ty++ {
		isFeetRow := b.Grounded && ty == tyFeet
		for tx := int(vLeft >> 3); tx <= int(vRight>>3); tx++ {
			a := lookupTileAttr(cm, m, attrAt, tx, ty)
			if IsClimbAttr(a) {
				flags |= ContactClimb
			}
			if IsHazardAttr(a) {
				flags |= ContactHazard
			}
			if isFeetRow && tx >= feetTx0 && tx <= feetTx1 {
				if dir := ConveyorDir(a); dir < 0 {
					flags |= ContactConveyorL
				} else if dir > 0 {
					flags |= ContactConveyorR
				}
			}
			if !isFeetRow && (flags&(ContactClimb|ContactHazard)) == (ContactClimb|ContactHazard) {
				volBrokeEarly = true
				break volScan
			}
		}
		if isFeetRow {
			feetScannedInVol = true
		}
	}

	if b.Grounded && (!feetScannedInVol || volBrokeEarly) {
		for tx := feetTx0; tx <= feetTx1; tx++ {
			var a uint8
			cached := false
			for ci := 0; ci < feetCacheLen; ci++ {
				if feetCache[ci].tx == tx && feetCache[ci].ty == tyFeet {
					a = feetCache[ci].attr
					cached = true
					break
				}
			}
			if !cached {
				a = lookupTileAttr(cm, m, attrAt, tx, tyFeet)
			}
			if dir := ConveyorDir(a); dir < 0 {
				flags |= ContactConveyorL
			} else if dir > 0 {
				flags |= ContactConveyorR
			}
			if IsHazardAttr(a) {
				flags |= ContactHazard
			}
		}
	}

	return flags
}

