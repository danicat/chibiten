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

package chibiten

import "github.com/danicat/chibiten/internal/hal/md"

const (
	// Internal SAT SizeLink flags in bits 15..13 (ignored by Mega Drive VDP hardware,
	// which only decodes size bits 11..8 and link bits 6..0).
	satFlagActive         uint16 = 0x8000 // Slot holds an active sprite
	satFlagUncleanTail    uint16 = 0x4000 // Stored on sat[0]: slots >= satMaxPlusOne may hold stale active bits after O(1) ClearSprites
	satFlagSparse         uint16 = 0x2000 // Stored on sat[0]: slots 0..satMaxPlusOne-1 may have gaps or already-terminated links
	satFlagPreserveMask   uint16 = satFlagUncleanTail | satFlagSparse
	satFlagKeepNoLinkMask uint16 = satFlagActive | satFlagUncleanTail | 0x0F00
)

var (
	satUploadBuf    [md.MaxSprites]md.SATEntry
	satUploadUseBuf bool
)

func (s *Screen) satUploadTable() *[md.MaxSprites]md.SATEntry {
	if spriteOrderUsed && satUploadUseBuf {
		return &satUploadBuf
	}
	return &s.sat
}

func (s *Screen) spriteYWord(y int16) uint16 {
	if s.interlace2 {
		return uint16(y+256) & 0x03FF
	}
	return uint16(y+128) & 0x01FF
}

// markSpriteSparse scrubs any lazily skipped tail slots from a prior O(1) ClearSprites
// before a gap write and marks slot 0 so buildSATLinks uses the full sparse relinker.
func (s *Screen) markSpriteSparse() {
	if (s.sat[0].SizeLink & satFlagUncleanTail) != 0 {
		for i := s.satMaxPlusOne; i < md.MaxSprites; i++ {
			s.sat[i].SizeLink = 0
		}
		s.sat[0].SizeLink &^= satFlagUncleanTail
	}
	s.sat[0].SizeLink |= satFlagSparse
}

// SetSprite configures one hardware sprite slot (0..79 in H40, 0..63 in H32) with screen coordinates and 1..4 tile dimensions.
func (s *Screen) SetSprite(slot uint8, x, y int16, tileIdx uint16, wTiles, hTiles, pal uint8, hFlip, vFlip, prio bool) {
	wt := wTiles - 1
	ht := hTiles - 1
	maxSpr := uint8(md.MaxSprites)
	if s.h32Mode {
		maxSpr = 64
	}
	if slot >= maxSpr {
		panic("chibiten: sprite slot out of active mode range")
	}
	if (wt | ht | pal) >= 4 {
		panic("chibiten: sprite dimensions or palette out of range")
	}
	sizeBits := (wt << 2) | ht
	if tileIdx >= md.MaxTiles+s.extraTiles {
		panic("chibiten: tile index out of active VRAM budget")
	}
	attr := tileIdx | (uint16(pal) << 13)
	if hFlip {
		attr |= 1 << 11
	}
	if vFlip {
		attr |= 1 << 12
	}
	if prio {
		attr |= 1 << 15
	}
	next := slot + 1
	maxPlusOne := s.satMaxPlusOne
	if slot == maxPlusOne {
		s.satMaxPlusOne = next
	} else if slot > maxPlusOne {
		s.markSpriteSparse()
		s.satMaxPlusOne = next
	}
	sizeLink := satFlagActive | (uint16(sizeBits) << 8) | uint16(next)
	if slot == 0 {
		sizeLink |= s.sat[0].SizeLink & satFlagPreserveMask
	}
	e := &s.sat[slot]
	if !s.interlace2 {
		e.Y = uint16(y+128) & 0x01FF
	} else {
		e.Y = uint16(y+256) & 0x03FF
	}
	e.SizeLink = sizeLink
	e.Attr = attr
	e.X = uint16(x+128) & 0x01FF
	s.satDirty = true
}

// SetSpriteCell configures one hardware sprite slot (0..79 in H40, 0..63 in H32)
// with 1..4 tile dimensions and a pre-packed TileCell.
func (s *Screen) SetSpriteCell(slot uint8, x, y int16, wTiles, hTiles uint8, cell TileCell) {
	wt := wTiles - 1
	ht := hTiles - 1
	if (wt | ht) >= 4 {
		panic("chibiten: sprite dimensions out of range")
	}
	s.SetSpriteRaw(slot, x, y, (wt<<2)|ht, cell.Raw())
}

// SetSpriteRaw writes one pre-packed hardware SAT entry directly (sizeBits = ((w-1)<<2)|(h-1), attr = packed cell word).
func (s *Screen) SetSpriteRaw(slot uint8, x, y int16, sizeBits uint8, attr uint16) {
	maxSpr := uint8(md.MaxSprites)
	if s.h32Mode {
		maxSpr = 64
	}
	if slot >= maxSpr {
		panic("chibiten: sprite slot out of active mode range")
	}
	if sizeBits >= 16 {
		panic("chibiten: sprite dimensions out of range")
	}
	if (attr & 0x07FF) >= md.MaxTiles+s.extraTiles {
		panic("chibiten: tile index out of active VRAM budget")
	}
	next := slot + 1
	maxPlusOne := s.satMaxPlusOne
	if slot == maxPlusOne {
		s.satMaxPlusOne = next
	} else if slot > maxPlusOne {
		s.markSpriteSparse()
		s.satMaxPlusOne = next
	}
	sizeLink := satFlagActive | (uint16(sizeBits) << 8) | uint16(next)
	if slot == 0 {
		sizeLink |= s.sat[0].SizeLink & satFlagPreserveMask
	}
	e := &s.sat[slot]
	if !s.interlace2 {
		e.Y = uint16(y+128) & 0x01FF
	} else {
		e.Y = uint16(y+256) & 0x03FF
	}
	e.SizeLink = sizeLink
	e.Attr = attr
	e.X = uint16(x+128) & 0x01FF
	s.satDirty = true
}

// SetSpriteMask configures slot as an X=0 hardware sprite mask covering scanlines y..y+hTiles*8-1 (hTiles 1..4).
func (s *Screen) SetSpriteMask(slot uint8, y int16, hTiles uint8) {
	ht := hTiles - 1
	maxSpr := uint8(md.MaxSprites)
	if s.h32Mode {
		maxSpr = 64
	}
	if slot >= maxSpr {
		panic("chibiten: sprite slot out of active mode range")
	}
	if ht >= 4 {
		panic("chibiten: sprite mask height must be 1..4 tiles")
	}
	next := slot + 1
	maxPlusOne := s.satMaxPlusOne
	if slot == maxPlusOne {
		s.satMaxPlusOne = next
	} else if slot > maxPlusOne {
		s.markSpriteSparse()
		s.satMaxPlusOne = next
	}
	sizeLink := satFlagActive | (uint16(ht) << 8) | uint16(next)
	if slot == 0 {
		sizeLink |= s.sat[0].SizeLink & satFlagPreserveMask
	}
	e := &s.sat[slot]
	e.Y = s.spriteYWord(y)
	e.SizeLink = sizeLink
	e.Attr = 0
	e.X = 0
	s.satDirty = true
}

// SetSpriteZ assigns a signed Z priority to sprite slot (higher Z draws in front when priority sorting is enabled).
func (s *Screen) SetSpriteZ(slot uint8, z int16) {
	if slot >= md.MaxSprites {
		panic("chibiten: sprite slot must be 0..79")
	}
	spriteOrderUsed = true
	spriteZ[slot] = z
	s.satDirty = true
}

// SetSpritePrioritySort enables or disables descending-Z SAT link sorting on flush.
func (s *Screen) SetSpritePrioritySort(enabled bool) {
	spriteOrderUsed = true
	spriteSortEnabled = enabled
	s.satDirty = true
}

// SetSpriteFlickerRotation enables or disables 60 Hz round-robin head rotation on SAT links.
func (s *Screen) SetSpriteFlickerRotation(enabled bool) {
	spriteOrderUsed = true
	spriteFlickerOn = enabled
	if !enabled {
		spriteFlickerPhase = 0
	}
	s.satDirty = true
}

// ClearSprites clears all active hardware sprite slots and resets the auto-advancing SAT cursor.
func (s *Screen) ClearSprites() {
	hasTail := s.satMaxPlusOne > 1 || (s.sat[0].SizeLink&satFlagUncleanTail) != 0
	s.satMaxPlusOne = 0
	s.satCursor = 0
	s.sat[0] = md.SATEntry{}
	if hasTail {
		s.sat[0].SizeLink = satFlagUncleanTail
	}
	s.satDirty = true
}

// SpriteCount returns the current auto-advancing SAT cursor position (number of sprites emitted via AddSprite*).
func (s *Screen) SpriteCount() uint8 {
	return s.satCursor
}

// SetSpriteCursor moves the auto-advancing SAT cursor to slot (clamped to activeMaxSprites).
func (s *Screen) SetSpriteCursor(slot uint8) {
	maxSpr := s.activeMaxSprites()
	if slot > maxSpr {
		slot = maxSpr
	}
	s.satCursor = slot
}

// AddSprite emits one hardware sprite at the current SAT cursor and advances it.
// Returns false without panicking when the active hardware sprite limit (80 in H40, 64 in H32) is reached.
func (s *Screen) AddSprite(x, y int16, tileIdx uint16, wTiles, hTiles, pal uint8, hFlip, vFlip, prio bool) bool {
	slot := s.satCursor
	maxSpr := uint8(md.MaxSprites)
	if s.h32Mode {
		maxSpr = 64
	}
	if slot >= maxSpr {
		return false
	}
	wt := wTiles - 1
	ht := hTiles - 1
	if (wt | ht | pal) >= 4 {
		panic("chibiten: sprite dimensions or palette out of range")
	}
	sizeBits := (wt << 2) | ht
	if tileIdx >= md.MaxTiles+s.extraTiles {
		panic("chibiten: tile index out of active VRAM budget")
	}
	attr := tileIdx | (uint16(pal) << 13)
	if hFlip {
		attr |= 1 << 11
	}
	if vFlip {
		attr |= 1 << 12
	}
	if prio {
		attr |= 1 << 15
	}
	next := slot + 1
	maxPlusOne := s.satMaxPlusOne
	if slot == maxPlusOne {
		s.satMaxPlusOne = next
	} else if slot > maxPlusOne {
		s.markSpriteSparse()
		s.satMaxPlusOne = next
	}
	sizeLink := satFlagActive | (uint16(sizeBits) << 8) | uint16(next)
	if slot == 0 {
		sizeLink |= s.sat[0].SizeLink & satFlagPreserveMask
	}
	e := &s.sat[slot]
	if !s.interlace2 {
		e.Y = uint16(y+128) & 0x01FF
	} else {
		e.Y = uint16(y+256) & 0x03FF
	}
	e.SizeLink = sizeLink
	e.Attr = attr
	e.X = uint16(x+128) & 0x01FF
	s.satCursor = next
	s.satDirty = true
	return true
}

// AddSpriteCell emits one hardware sprite with 1..4 tile dimensions and a pre-packed TileCell
// at the current SAT cursor and advances it. Returns false when the active sprite limit is reached.
func (s *Screen) AddSpriteCell(x, y int16, wTiles, hTiles uint8, cell TileCell) bool {
	maxSpr := uint8(md.MaxSprites)
	if s.h32Mode {
		maxSpr = 64
	}
	if s.satCursor >= maxSpr {
		return false
	}
	wt := wTiles - 1
	ht := hTiles - 1
	if (wt | ht) >= 4 {
		panic("chibiten: sprite dimensions out of range")
	}
	return s.AddSpriteRaw(x, y, (wt<<2)|ht, cell.Raw())
}

// AddSpriteRaw emits one pre-packed hardware sprite at the current SAT cursor and advances it.
// Returns false when the active hardware sprite limit is reached.
func (s *Screen) AddSpriteRaw(x, y int16, sizeBits uint8, attr uint16) bool {
	slot := s.satCursor
	maxSpr := uint8(md.MaxSprites)
	if s.h32Mode {
		maxSpr = 64
	}
	if slot >= maxSpr {
		return false
	}
	if sizeBits >= 16 {
		panic("chibiten: sprite dimensions out of range")
	}
	if (attr & 0x07FF) >= md.MaxTiles+s.extraTiles {
		panic("chibiten: tile index out of active VRAM budget")
	}
	next := slot + 1
	maxPlusOne := s.satMaxPlusOne
	if slot == maxPlusOne {
		s.satMaxPlusOne = next
	} else if slot > maxPlusOne {
		s.markSpriteSparse()
		s.satMaxPlusOne = next
	}
	sizeLink := satFlagActive | (uint16(sizeBits) << 8) | uint16(next)
	if slot == 0 {
		sizeLink |= s.sat[0].SizeLink & satFlagPreserveMask
	}
	e := &s.sat[slot]
	if !s.interlace2 {
		e.Y = uint16(y+128) & 0x01FF
	} else {
		e.Y = uint16(y+256) & 0x03FF
	}
	e.SizeLink = sizeLink
	e.Attr = attr
	e.X = uint16(x+128) & 0x01FF
	s.satCursor = next
	s.satDirty = true
	return true
}

// AddSpriteMask emits an X=0 hardware sprite mask at the current SAT cursor and advances it.
// Returns false when the active hardware sprite limit is reached.
func (s *Screen) AddSpriteMask(y int16, hTiles uint8) bool {
	if s.satCursor >= s.activeMaxSprites() {
		return false
	}
	s.SetSpriteMask(s.satCursor, y, hTiles)
	s.satCursor++
	return true
}

func reverseSpriteOrder(start, end uint8) {
	i := start
	j := end - 1
	for i < j {
		spriteOrderBuf[i], spriteOrderBuf[j] = spriteOrderBuf[j], spriteOrderBuf[i]
		i++
		j--
	}
}

func rotateSpriteOrderLeft(start, end, rot uint8) {
	span := end - start
	if span <= 1 || rot == 0 || rot >= span {
		return
	}
	mid := start + rot
	reverseSpriteOrder(start, mid)
	reverseSpriteOrder(mid, end)
	reverseSpriteOrder(start, end)
}

// buildSATLinks chains active sprites in link order and returns the upload entry count.
func (s *Screen) buildSATLinks() uint8 {
	n := s.satMaxPlusOne
	maxSprites := uint8(md.MaxSprites)
	if s.h32Mode {
		maxSprites = 64
	}
	if n > maxSprites {
		n = maxSprites
	}
	if n == 0 {
		if spriteOrderUsed {
			satUploadUseBuf = false
		}
		tail := s.sat[0].SizeLink & satFlagUncleanTail
		s.sat[0] = md.SATEntry{SizeLink: tail}
		return 0
	}

	if !spriteOrderUsed || (!spriteSortEnabled && !spriteFlickerOn) {
		if spriteOrderUsed {
			satUploadUseBuf = false
		}
		// O(1) dense sequential fast path: slots 0..n-1 were written sequentially
		// with pre-chained next links (slot+1) and no gaps.
		if (s.sat[0].SizeLink & satFlagSparse) == 0 {
			s.sat[n-1].SizeLink &= satFlagKeepNoLinkMask
			s.sat[0].SizeLink |= satFlagSparse
			return n
		}
		if (s.sat[0].SizeLink & satFlagActive) == 0 {
			tail := s.sat[0].SizeLink & satFlagUncleanTail
			s.sat[0] = md.SATEntry{SizeLink: tail}
		}
		prev := uint8(0)
		for i := uint8(1); i < n; i++ {
			if (s.sat[i].SizeLink & satFlagActive) != 0 {
				s.sat[prev].SizeLink = (s.sat[prev].SizeLink & satFlagKeepNoLinkMask) | uint16(i)
				prev = i
			}
		}
		s.sat[prev].SizeLink &= satFlagKeepNoLinkMask
		s.sat[0].SizeLink |= satFlagSparse
		return prev + 1
	}

	if (s.sat[0].SizeLink & satFlagUncleanTail) != 0 {
		for i := n; i < md.MaxSprites; i++ {
			s.sat[i].SizeLink = 0
		}
		s.sat[0].SizeLink &^= satFlagUncleanTail
	}

	activeCount := uint8(0)
	for i := uint8(0); i < n; i++ {
		if (s.sat[i].SizeLink & satFlagActive) != 0 {
			spriteOrderBuf[activeCount] = i
			activeCount++
		}
	}
	if activeCount == 0 {
		satUploadUseBuf = false
		s.sat[0] = md.SATEntry{}
		return 0
	}

	if spriteSortEnabled {
		for i := uint8(1); i < activeCount; i++ {
			keySlot := spriteOrderBuf[i]
			keyZ := spriteZ[keySlot]
			j := i
			for j > 0 && spriteZ[spriteOrderBuf[j-1]] < keyZ {
				spriteOrderBuf[j] = spriteOrderBuf[j-1]
				j--
			}
			spriteOrderBuf[j] = keySlot
		}
		if spriteFlickerOn && activeCount > 1 {
			start := uint8(0)
			for start < activeCount {
				z := spriteZ[spriteOrderBuf[start]]
				end := start + 1
				for end < activeCount && spriteZ[spriteOrderBuf[end]] == z {
					end++
				}
				span := end - start
				if span > 1 {
					rot := spriteFlickerPhase % span
					rotateSpriteOrderLeft(start, end, rot)
				}
				start = end
			}
			spriteFlickerPhase++
		}
	} else if spriteFlickerOn && activeCount > 1 {
		rot := spriteFlickerPhase % activeCount
		rotateSpriteOrderLeft(0, activeCount, rot)
		spriteFlickerPhase++
	}

	// Pack the ordered sprite chain into satUploadBuf starting at hardware entry 0
	// so caller-addressed s.sat[slot] and spriteZ[slot] are never mutated in place.
	const sizeMask uint16 = 0x0F00
	for k := uint8(0); k < activeCount; k++ {
		e := s.sat[spriteOrderBuf[k]]
		next := uint16(0)
		if k+1 < activeCount {
			next = uint16(k + 1)
		}
		e.SizeLink = (e.SizeLink & sizeMask) | next
		satUploadBuf[k] = e
	}
	satUploadUseBuf = true
	return activeCount
}
