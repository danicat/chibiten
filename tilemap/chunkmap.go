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

package tilemap

import "github.com/danicat/chibiten"

// Chunked map geometry constants:
// 16x8 room grid (128 bytes) indexing 1-based 32x24 tile+attribute chunks (0x780 bytes each).
const (
	ChunkGridW          = 16
	ChunkGridH          = 8
	ChunkGridBytes      = ChunkGridW * ChunkGridH              // 128 bytes
	ChunkTileW          = 32
	ChunkTileH          = 24
	ChunkTileCount      = ChunkTileW * ChunkTileH              // 768 tiles per chunk
	ChunkNametableBytes = ChunkTileCount * 2                   // 1536 bytes (0x600) BE16 nametable
	ChunkAttrBytes      = ChunkTileCount / 2                   // 384 bytes (0x180) nibble-packed attrs
	ChunkStride         = ChunkNametableBytes + ChunkAttrBytes // 1920 bytes (0x780) per chunk
	ChunkMaxWidthTiles  = ChunkGridW * ChunkTileW              // 512 tiles
	ChunkMaxHeightTiles = ChunkGridH * ChunkTileH              // 192 tiles
)

//chibiten:rodata
var chunkRowDiv24 = [ChunkMaxHeightTiles]uint8{
	0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4,
	5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5,
	6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6,
	7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7, 7,
}

//chibiten:rodata
var chunkRowMod24 = [ChunkMaxHeightTiles]uint8{
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23,
}

// ChunkMap provides zero-heap random access and 4-way nametable streaming over a
// 16x8 room grid of 32x24 tile + 4-bit collision attribute chunks.
//
// Binary layout:
//   - Bytes [0..127]: 16x8 row-major room grid. Each byte is a 1-based chunk ID (0 = empty room).
//   - Bytes [128 + (cid-1)*0x780 ..]: chunk cid (1..N):
//     - [0x000..0x5FF]: 32x24 row-major big-endian uint16 VDP nametable words.
//     - [0x600..0x77F]: 384 bytes of nibble-packed 4-bit collision attributes (2 tiles per byte).
type ChunkMap struct {
	raw           []byte
	rawStr        string
	numChunks     uint16
	wTiles        int16
	hTiles        int16
	AttrHighFirst bool
	ZeroBased     bool
}

// Init binds c to a mutable/decompressed raw chunk-map buffer with 1-based room IDs (0 = empty)
// and zero heap allocations. Panics if raw is shorter than the 128-byte room grid or its chunk
// tail is not a multiple of 0x780 bytes.
func (c *ChunkMap) Init(raw []byte) {
	c.initBytes(raw, false)
}

// InitZeroBased binds c to a chunk-map buffer whose 128-byte room grid stores
// 0-based chunk indices (0..N-1).
func (c *ChunkMap) InitZeroBased(raw []byte) {
	c.initBytes(raw, true)
}

func (c *ChunkMap) initBytes(raw []byte, zeroBased bool) {
	if len(raw) < ChunkGridBytes {
		panic("tilemap: ChunkMap raw data shorter than 128-byte room grid")
	}
	tail := len(raw) - ChunkGridBytes
	if (tail % ChunkStride) != 0 {
		panic("tilemap: ChunkMap chunk data length must be a multiple of 0x780 bytes")
	}
	c.raw = raw
	c.rawStr = ""
	c.numChunks = uint16(tail / ChunkStride)
	c.AttrHighFirst = true
	c.ZeroBased = zeroBased
	c.recomputeBounds()
}

// InitString binds c to a ROM-resident raw chunk-map string with 1-based room IDs (0 = empty)
// and zero heap allocations.
func (c *ChunkMap) InitString(raw string) {
	c.initStr(raw, false)
}

// InitZeroBasedString binds c to a ROM-resident chunk-map string with 0-based room IDs.
func (c *ChunkMap) InitZeroBasedString(raw string) {
	c.initStr(raw, true)
}

func (c *ChunkMap) initStr(raw string, zeroBased bool) {
	if len(raw) < ChunkGridBytes {
		panic("tilemap: ChunkMap raw string shorter than 128-byte room grid")
	}
	tail := len(raw) - ChunkGridBytes
	if (tail % ChunkStride) != 0 {
		panic("tilemap: ChunkMap chunk string length must be a multiple of 0x780 bytes")
	}
	c.raw = nil
	c.rawStr = raw
	c.numChunks = uint16(tail / ChunkStride)
	c.AttrHighFirst = true
	c.ZeroBased = zeroBased
	c.recomputeBounds()
}

func (c *ChunkMap) byteAt(off int) byte {
	if len(c.raw) > 0 {
		return c.raw[off]
	}
	return c.rawStr[off]
}

func (c *ChunkMap) chunkBaseOffset(cid uint8) int {
	var idx int
	if c.ZeroBased {
		if uint16(cid) >= c.numChunks {
			return -1
		}
		idx = int(cid)
	} else {
		if cid == 0 || uint16(cid) > c.numChunks {
			return -1
		}
		idx = int(cid) - 1
	}
	// ChunkStride = 0x780 = 2048 - 128 = (idx<<11) - (idx<<7).
	return ChunkGridBytes + (idx << 11) - (idx << 7)
}

func (c *ChunkMap) recomputeBounds() {
	maxRX := -1
	maxRY := -1
	for ry := 0; ry < ChunkGridH; ry++ {
		rowBase := ry * ChunkGridW
		for rx := 0; rx < ChunkGridW; rx++ {
			cid := c.byteAt(rowBase + rx)
			if c.chunkBaseOffset(cid) >= 0 {
				if rx > maxRX {
					maxRX = rx
				}
				if ry > maxRY {
					maxRY = ry
				}
			}
		}
	}
	if maxRX < 0 || maxRY < 0 {
		c.wTiles = 0
		c.hTiles = 0
		return
	}
	c.wTiles = int16((maxRX + 1) * ChunkTileW)
	c.hTiles = int16((maxRY + 1) * ChunkTileH)
}

// Bounds returns the populated world dimensions (wTiles, hTiles) in 8x8 tiles,
// derived from the rightmost and bottommost non-empty rooms in the 16x8 grid.
func (c *ChunkMap) Bounds() (wTiles, hTiles int) {
	return int(c.wTiles), int(c.hTiles)
}

// ChunkCount returns the number of 0x780-byte chunks present in the backing buffer.
func (c *ChunkMap) ChunkCount() uint16 {
	return c.numChunks
}

// RoomAt returns the chunk ID at grid cell (rx, ry), or 0 if out of range or uninitialized.
func (c *ChunkMap) RoomAt(rx, ry int) uint8 {
	if c.numChunks == 0 || rx < 0 || ry < 0 || rx >= ChunkGridW || ry >= ChunkGridH {
		return 0
	}
	cid := c.byteAt(ry*ChunkGridW + rx)
	if c.chunkBaseOffset(cid) < 0 {
		return 0
	}
	return cid
}

// CellAt returns the big-endian 16-bit nametable cell at world tile (tx, ty),
// or 0 if out of bounds or inside an empty room.
func (c *ChunkMap) CellAt(tx, ty int) uint16 {
	if c.numChunks == 0 || tx < 0 || ty < 0 || tx >= ChunkMaxWidthTiles || ty >= ChunkMaxHeightTiles {
		return 0
	}
	gridIdx := (int(chunkRowDiv24[ty]) << 4) | (tx >> 5)
	raw := c.raw
	hasRaw := len(raw) > 0
	var cid uint8
	if hasRaw {
		cid = raw[gridIdx]
	} else {
		cid = c.rawStr[gridIdx]
	}
	var chunkIdx int
	if c.ZeroBased {
		if uint16(cid) >= c.numChunks {
			return 0
		}
		chunkIdx = int(cid)
	} else {
		if cid == 0 || uint16(cid) > c.numChunks {
			return 0
		}
		chunkIdx = int(cid) - 1
	}
	// ChunkStride = 0x780 = (chunkIdx<<11) - (chunkIdx<<7).
	off := ChunkGridBytes + (chunkIdx << 11) - (chunkIdx << 7) + (int(chunkRowMod24[ty]) << 6) + ((tx & 31) << 1)
	if hasRaw {
		return (uint16(raw[off]) << 8) | uint16(raw[off+1])
	}
	return (uint16(c.rawStr[off]) << 8) | uint16(c.rawStr[off+1])
}

// AttrAt returns the 4-bit collision attribute (0..15) at world tile (tx, ty),
// or AttrAir (0) if out of bounds or inside an empty room.
func (c *ChunkMap) AttrAt(tx, ty int) uint8 {
	if c.numChunks == 0 || tx < 0 || ty < 0 || tx >= ChunkMaxWidthTiles || ty >= ChunkMaxHeightTiles {
		return AttrAir
	}
	gridIdx := (int(chunkRowDiv24[ty]) << 4) | (tx >> 5)
	raw := c.raw
	hasRaw := len(raw) > 0
	var cid uint8
	if hasRaw {
		cid = raw[gridIdx]
	} else {
		cid = c.rawStr[gridIdx]
	}
	var chunkIdx int
	if c.ZeroBased {
		if uint16(cid) >= c.numChunks {
			return AttrAir
		}
		chunkIdx = int(cid)
	} else {
		if cid == 0 || uint16(cid) > c.numChunks {
			return AttrAir
		}
		chunkIdx = int(cid) - 1
	}
	// Attr offset inside chunk = ChunkNametableBytes (0x600) + (ly<<4) + (lx>>1).
	off := ChunkGridBytes + ChunkNametableBytes + (chunkIdx << 11) - (chunkIdx << 7) + (int(chunkRowMod24[ty]) << 4) + ((tx & 31) >> 1)
	var b byte
	if hasRaw {
		b = raw[off]
	} else {
		b = c.rawStr[off]
	}
	if ((tx & 1) == 0) == c.AttrHighFirst {
		return b >> 4
	}
	return b & 0x0F
}

// HasAttrInRect reports whether any tile in the inclusive world tile rectangle
// [tx0..tx1] x [ty0..ty1] has 4-bit collision attribute equal to target (0..15).
// Empty/out-of-bounds tiles are treated as AttrAir (0).
func (c *ChunkMap) HasAttrInRect(tx0, ty0, tx1, ty1 int, target uint8) bool {
	if tx0 > tx1 || ty0 > ty1 {
		return false
	}
	target &= 0x0F
	if c.numChunks == 0 {
		return target == AttrAir
	}
	// Out-of-bounds portions have attribute AttrAir.
	if tx0 < 0 || ty0 < 0 || tx1 >= ChunkMaxWidthTiles || ty1 >= ChunkMaxHeightTiles {
		if target == AttrAir {
			return true
		}
		if tx0 < 0 {
			tx0 = 0
		}
		if ty0 < 0 {
			ty0 = 0
		}
		if tx1 >= ChunkMaxWidthTiles {
			tx1 = ChunkMaxWidthTiles - 1
		}
		if ty1 >= ChunkMaxHeightTiles {
			ty1 = ChunkMaxHeightTiles - 1
		}
		if tx0 > tx1 || ty0 > ty1 {
			return false
		}
	}

	raw := c.raw
	hasRaw := len(raw) > 0
	highFirst := c.AttrHighFirst
	rx0 := tx0 >> 5
	rx1 := tx1 >> 5
	ry0 := int(chunkRowDiv24[ty0])
	ry1 := int(chunkRowDiv24[ty1])

	for ry := ry0; ry <= ry1; ry++ {
		lyStart := 0
		if ry == ry0 {
			lyStart = int(chunkRowMod24[ty0])
		}
		lyEnd := ChunkTileH - 1
		if ry == ry1 {
			lyEnd = int(chunkRowMod24[ty1])
		}
		gridRow := ry << 4
		for rx := rx0; rx <= rx1; rx++ {
			var cid uint8
			if hasRaw {
				cid = raw[gridRow|rx]
			} else {
				cid = c.rawStr[gridRow|rx]
			}
			var chunkIdx int
			if c.ZeroBased {
				if uint16(cid) >= c.numChunks {
					if target == AttrAir {
						return true
					}
					continue
				}
				chunkIdx = int(cid)
			} else {
				if cid == 0 || uint16(cid) > c.numChunks {
					if target == AttrAir {
						return true
					}
					continue
				}
				chunkIdx = int(cid) - 1
			}
			lxStart := 0
			if rx == rx0 {
				lxStart = tx0 & 31
			}
			lxEnd := ChunkTileW - 1
			if rx == rx1 {
				lxEnd = tx1 & 31
			}
			attrBase := ChunkGridBytes + ChunkNametableBytes + (chunkIdx << 11) - (chunkIdx << 7)
			rowOff := attrBase + (lyStart << 4)
			for ly := lyStart; ly <= lyEnd; ly++ {
				for lx := lxStart; lx <= lxEnd; lx++ {
					off := rowOff + (lx >> 1)
					var b byte
					if hasRaw {
						b = raw[off]
					} else {
						b = c.rawStr[off]
					}
					var a uint8
					if ((lx & 1) == 0) == highFirst {
						a = b >> 4
					} else {
						a = b & 0x0F
					}
					if a == target {
						return true
					}
				}
				rowOff += 16
			}
		}
	}
	return false
}

// FillColumn fills col[0..31] with a 32-tile wrapped nametable column at 8x8 tile X = tx,
// starting at 8x8 tile Y = startTY (placed at slot = uint16(ty) & 31).
func (c *ChunkMap) FillColumn(col *[32]uint16, tx, startTY int16) {
	slot := uint16(startTY) & 31
	if c.numChunks == 0 || tx < 0 || int(tx) >= ChunkMaxWidthTiles {
		for i := 0; i < 32; i++ {
			col[slot] = 0
			slot = (slot + 1) & 31
		}
		return
	}
	rx := int(tx) >> 5
	lxOff := (int(tx) & 31) << 1
	y := int(startTY)
	rem := 32

	for rem > 0 && y < 0 {
		col[slot] = 0
		slot = (slot + 1) & 31
		y++
		rem--
	}
	if rem == 0 {
		return
	}
	if y >= ChunkMaxHeightTiles {
		for rem > 0 {
			col[slot] = 0
			slot = (slot + 1) & 31
			rem--
		}
		return
	}

	raw := c.raw
	hasRaw := len(raw) > 0
	ry := int(chunkRowDiv24[y])
	ly := int(chunkRowMod24[y])
	chunkBase := -1
	if ry < ChunkGridH {
		var cid uint8
		if hasRaw {
			cid = raw[(ry<<4)|rx]
		} else {
			cid = c.rawStr[(ry<<4)|rx]
		}
		if base := c.chunkBaseOffset(cid); base >= 0 {
			chunkBase = base + lxOff
		}
	}

	for rem > 0 && ry < ChunkGridH {
		if chunkBase >= 0 {
			off := chunkBase + (ly << 6)
			if hasRaw {
				col[slot] = (uint16(raw[off]) << 8) | uint16(raw[off+1])
			} else {
				col[slot] = (uint16(c.rawStr[off]) << 8) | uint16(c.rawStr[off+1])
			}
		} else {
			col[slot] = 0
		}
		slot = (slot + 1) & 31
		rem--
		ly++
		if ly == ChunkTileH {
			ly = 0
			ry++
			chunkBase = -1
			if ry < ChunkGridH {
				var cid uint8
				if hasRaw {
					cid = raw[(ry<<4)|rx]
				} else {
					cid = c.rawStr[(ry<<4)|rx]
				}
				if base := c.chunkBaseOffset(cid); base >= 0 {
					chunkBase = base + lxOff
				}
			}
		}
	}

	for rem > 0 {
		col[slot] = 0
		slot = (slot + 1) & 31
		rem--
	}
}

func zeroRowSlots(row *[64]uint16, slot uint16, count int) uint16 {
	for count >= 4 {
		row[slot&63] = 0
		row[(slot+1)&63] = 0
		row[(slot+2)&63] = 0
		row[(slot+3)&63] = 0
		slot = (slot + 4) & 63
		count -= 4
	}
	for count > 0 {
		row[slot&63] = 0
		slot = (slot + 1) & 63
		count--
	}
	return slot
}

// FillRow fills row[0..63] with a 64-tile wrapped nametable row at 8x8 tile Y = ty,
// starting at 8x8 tile X = startTX (placed at slot = uint16(tx) & 63).
func (c *ChunkMap) FillRow(row *[64]uint16, startTX, ty int16) {
	slot := uint16(startTX) & 63
	if c.numChunks == 0 || ty < 0 || int(ty) >= ChunkMaxHeightTiles {
		zeroRowSlots(row, 0, 64)
		return
	}
	raw := c.raw
	hasRaw := len(raw) > 0
	ry := int(chunkRowDiv24[ty])
	lyOff := int(chunkRowMod24[ty]) << 6
	gridRow := ry << 4
	x := int(startTX)
	rem := 64

	if x < 0 {
		zeros := -x
		if zeros > rem {
			zeros = rem
		}
		slot = zeroRowSlots(row, slot, zeros)
		x += zeros
		rem -= zeros
		if rem == 0 {
			return
		}
	}

	var tmp [ChunkTileW * 2]byte
	rx := x >> 5
	lx := x & 31
	for rem > 0 && rx < ChunkGridW {
		run := ChunkTileW - lx
		if run > rem {
			run = rem
		}
		var cid uint8
		if hasRaw {
			cid = raw[gridRow|rx]
		} else {
			cid = c.rawStr[gridRow|rx]
		}
		var chunkIdx int
		valid := false
		if c.ZeroBased {
			if uint16(cid) < c.numChunks {
				chunkIdx = int(cid)
				valid = true
			}
		} else if cid != 0 && uint16(cid) <= c.numChunks {
			chunkIdx = int(cid) - 1
			valid = true
		}
		if !valid {
			slot = zeroRowSlots(row, slot, run)
		} else {
			srcOff := ChunkGridBytes + (chunkIdx << 11) - (chunkIdx << 7) + lyOff + (lx << 1)
			runBytes := run << 1
			if hasRaw {
				copy(tmp[:runBytes], raw[srcOff:srcOff+runBytes])
			} else {
				copy(tmp[:runBytes], c.rawStr[srcOff:srcOff+runBytes])
			}
			bi := 0
			for bi+8 <= runBytes {
				row[slot&63] = (uint16(tmp[bi&63]) << 8) | uint16(tmp[(bi+1)&63])
				row[(slot+1)&63] = (uint16(tmp[(bi+2)&63]) << 8) | uint16(tmp[(bi+3)&63])
				row[(slot+2)&63] = (uint16(tmp[(bi+4)&63]) << 8) | uint16(tmp[(bi+5)&63])
				row[(slot+3)&63] = (uint16(tmp[(bi+6)&63]) << 8) | uint16(tmp[(bi+7)&63])
				slot = (slot + 4) & 63
				bi += 8
			}
			for bi < runBytes {
				row[slot&63] = (uint16(tmp[bi&63]) << 8) | uint16(tmp[(bi+1)&63])
				slot = (slot + 1) & 63
				bi += 2
			}
		}
		rem -= run
		lx = 0
		rx++
	}

	if rem > 0 {
		zeroRowSlots(row, slot, rem)
	}
}

// StreamChunkColumn fills and uploads one 32-tile wrapped VDP column at 8x8 tile X = tx
// directly from ChunkMap cm without flattening the world into RAM.
func (s *Scroller2D) StreamChunkColumn(scr *chibiten.Screen, cm *ChunkMap, tx, startTY int16) {
	if scr == nil || cm == nil {
		return
	}
	w, _ := cm.Bounds()
	if tx < 0 || int(tx) >= w {
		return
	}
	cm.FillColumn(&s.colBuf, tx, startTY)
	scr.MapVLine(s.Plane, s.colBuf[:], uint16(tx)&63, 0, 32)
}

// StreamChunkRow fills and uploads one 64-tile wrapped row at 8x8 tile Y = ty
// directly from ChunkMap cm without flattening the world into RAM.
func (s *Scroller2D) StreamChunkRow(scr *chibiten.Screen, cm *ChunkMap, startTX, ty int16) {
	if scr == nil || cm == nil {
		return
	}
	_, h := cm.Bounds()
	if ty < 0 || int(ty) >= h {
		return
	}
	cm.FillRow(&s.rowBuf, startTX, ty)
	scr.MapHLine(s.Plane, s.rowBuf[:], 0, uint16(ty)&31, 64)
}

// FillFullChunk populates all 32 wrapped nametable rows centered around (centerTX, centerTY)
// directly from ChunkMap cm and records (centerTX, centerTY) as the scroll reference.
func (s *Scroller2D) FillFullChunk(scr *chibiten.Screen, cm *ChunkMap, centerTX, centerTY int16) {
	s.LastTX = centerTX
	s.LastTY = centerTY
	s.Inited = true
	if scr == nil || cm == nil {
		return
	}
	startX := centerTX - 32
	startY := centerTY - 16
	startWrap := uint16(startY) & 31
	baseY := startY - int16(startWrap)
	zeroActive := false
	zeroStartY := uint16(0)
	zeroH := uint16(0)
	for y := uint16(0); y < 32; y++ {
		ty := baseY + int16(y)
		if y < startWrap {
			ty += 32
		}
		if cm.numChunks == 0 || ty < 0 || int(ty) >= ChunkMaxHeightTiles {
			if !zeroActive {
				zeroActive = true
				zeroStartY = y
				zeroH = 1
			} else {
				zeroH++
			}
			continue
		}
		if zeroActive {
			scr.MapFillRect(s.Plane, 0, 0, zeroStartY, 64, zeroH, 0)
			zeroActive = false
		}
		cm.FillRow(&s.rowBuf, startX, ty)
		scr.MapHLine(s.Plane, s.rowBuf[:], 0, y, 64)
	}
	if zeroActive {
		scr.MapFillRect(s.Plane, 0, 0, zeroStartY, 64, zeroH, 0)
	}
}

// SyncCenterChunk streams newly exposed 4-way columns and rows directly from ChunkMap cm
// between the previous tile center and (centerTX, centerTY), returning (dCol, dRow).
func (s *Scroller2D) SyncCenterChunk(scr *chibiten.Screen, cm *ChunkMap, centerTX, centerTY int16) (dCol, dRow int8) {
	if !s.Inited {
		s.LastTX = centerTX
		s.LastTY = centerTY
		s.Inited = true
		return 0, 0
	}
	oldTX := s.LastTX
	oldTY := s.LastTY
	s.LastTX = centerTX
	s.LastTY = centerTY

	dx := int32(centerTX) - int32(oldTX)
	dy := int32(centerTY) - int32(oldTY)
	dCol = clampInt8(dx)
	dRow = clampInt8(dy)
	if scr == nil || cm == nil {
		return dCol, dRow
	}
	colLead := s.ColLead
	if colLead <= 0 {
		colLead = 30
	}
	rowLead := s.RowLead
	if rowLead <= 0 {
		rowLead = 15
	}

	if dx > 0 {
		y := centerTY - 16
		for tx := oldTX + 1; tx <= centerTX; tx++ {
			s.StreamChunkColumn(scr, cm, tx+colLead, y)
		}
	} else if dx < 0 {
		y := centerTY - 16
		for tx := oldTX - 1; tx >= centerTX; tx-- {
			s.StreamChunkColumn(scr, cm, tx-colLead, y)
		}
	}
	if dy > 0 {
		x := centerTX - 32
		for ty := oldTY + 1; ty <= centerTY; ty++ {
			s.StreamChunkRow(scr, cm, x, ty+rowLead)
		}
	} else if dy < 0 {
		x := centerTX - 32
		for ty := oldTY - 1; ty >= centerTY; ty-- {
			s.StreamChunkRow(scr, cm, x, ty-rowLead)
		}
	}
	return dCol, dRow
}
