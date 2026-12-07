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

// MetatileMap represents a 2D map of 16x16 metatiles (block IDs 0..255),
// where each block expands into a 2x2 quad of 8x8 VDP nametable cells.
//
// Two tile-expansion layouts are supported:
//   - Contiguous 4-tile mode (BlockBase != nil): block b expands to base|0 (TL),
//     base|1 (TR), base|2 (BL), base|3 (BR), where base = BlockBase[b].
//   - Explicit 4-corner mode (Quads != nil): block b expands to Quads[b][0..3]
//     in [TL, TR, BL, BR] order.
type MetatileMap struct {
	WidthBlocks  uint16
	HeightBlocks uint16
	Data         []byte      // mutable row-major block IDs (takes precedence when non-empty)
	DataStr      string      // ROM-resident row-major block IDs (used when len(Data) == 0)
	DataOffset   uint16      // optional byte header offset before block (0,0)
	RowOffsets   []uint16    // optional precomputed by*WidthBlocks table (avoids 68K multiply)
	BlockBase    []uint16    // optional contiguous 2x2 base VDP attr table
	Quads        [][4]uint16 // optional explicit [TL, TR, BL, BR] VDP attr table
}

// WorldWidthTiles returns the map width in 8x8 tiles (WidthBlocks * 2).
func (m *MetatileMap) WorldWidthTiles() int16 {
	return int16(m.WidthBlocks << 1)
}

// WorldHeightTiles returns the map height in 8x8 tiles (HeightBlocks * 2).
func (m *MetatileMap) WorldHeightTiles() int16 {
	return int16(m.HeightBlocks << 1)
}

func (m *MetatileMap) rowOffset(by uint16) uint32 {
	if int(by) < len(m.RowOffsets) {
		return uint32(m.DataOffset) + uint32(m.RowOffsets[by])
	}
	return uint32(m.DataOffset) + uint32(by)*uint32(m.WidthBlocks)
}

// BlockAt returns the 16x16 metatile ID at block coordinates (bx, by), or 0 if out of bounds.
func (m *MetatileMap) BlockAt(bx, by uint16) uint8 {
	if bx >= m.WidthBlocks || by >= m.HeightBlocks {
		return 0
	}
	idx := m.rowOffset(by) + uint32(bx)
	if len(m.Data) > 0 {
		if int(idx) >= len(m.Data) {
			return 0
		}
		return m.Data[idx]
	}
	if int(idx) >= len(m.DataStr) {
		return 0
	}
	return m.DataStr[idx]
}

func (m *MetatileMap) cellForBlock(b uint8, subX, subY uint16) uint16 {
	if int(b) < len(m.BlockBase) {
		return m.BlockBase[b] | subX | (subY << 1)
	}
	if int(b) < len(m.Quads) {
		return m.Quads[b][(subY<<1)|subX]
	}
	return 0
}

// TileAt returns the packed VDP nametable word for 8x8 tile coordinates (tx, ty).
func (m *MetatileMap) TileAt(tx, ty int16) uint16 {
	subX := uint16(tx & 1)
	subY := uint16(ty & 1)
	if tx < 0 || ty < 0 {
		return m.cellForBlock(0, subX, subY)
	}
	bx := uint16(tx >> 1)
	by := uint16(ty >> 1)
	return m.cellForBlock(m.BlockAt(bx, by), subX, subY)
}

// FillColumn fills col[0..31] with a 32-tile wrapped VDP nametable column at 8x8 tile X = tx,
// starting at 8x8 tile Y = startTY (placed at slot = uint16(ty) & 31).
func (m *MetatileMap) FillColumn(col *[32]uint16, tx, startTY int16) {
	bx := uint16(tx >> 1)
	txBit := uint16(tx & 1)
	defTop := m.cellForBlock(0, txBit, 0)
	defBot := m.cellForBlock(0, txBit, 1)
	h := m.HeightBlocks
	y := startTY
	slot := uint16(y) & 31
	rem := 32

	for rem > 0 && y < 0 {
		if (y & 1) != 0 {
			col[slot] = defBot
		} else {
			col[slot] = defTop
		}
		slot = (slot + 1) & 31
		y++
		rem--
	}
	if rem > 0 && (y&1) != 0 {
		by := uint16(y >> 1)
		cell := defBot
		if by < h {
			cell = m.cellForBlock(m.BlockAt(bx, by), txBit, 1)
		}
		col[slot] = cell
		slot = (slot + 1) & 31
		y++
		rem--
	}
	by := uint16(y >> 1)
	if len(m.BlockBase) > 0 && len(m.Data) > 0 && bx < m.WidthBlocks {
		bb := m.BlockBase
		for rem >= 2 && by < h {
			idx := m.rowOffset(by) + uint32(bx)
			top := defTop
			if int(idx) < len(m.Data) {
				b := m.Data[idx]
				if int(b) < len(bb) {
					top = bb[b] | txBit
				}
			}
			col[slot] = top
			col[(slot+1)&31] = top | 2
			slot = (slot + 2) & 31
			by++
			rem -= 2
		}
	} else {
		for rem >= 2 && by < h {
			b := m.BlockAt(bx, by)
			col[slot] = m.cellForBlock(b, txBit, 0)
			col[(slot+1)&31] = m.cellForBlock(b, txBit, 1)
			slot = (slot + 2) & 31
			by++
			rem -= 2
		}
	}
	if rem > 0 && by < h {
		col[slot] = m.cellForBlock(m.BlockAt(bx, by), txBit, 0)
		slot = (slot + 1) & 31
		rem--
	}
	for rem >= 2 {
		col[slot] = defTop
		col[(slot+1)&31] = defBot
		slot = (slot + 2) & 31
		rem -= 2
	}
	if rem > 0 {
		col[slot] = defTop
	}
}

// FillRow fills row[0..63] with a 64-tile wrapped VDP nametable row at 8x8 tile Y = ty,
// starting at 8x8 tile X = startTX (placed at slot = uint16(tx) & 63).
func (m *MetatileMap) FillRow(row *[64]uint16, startTX, ty int16) {
	by := uint16(ty >> 1)
	tyBit := uint16(ty & 1)
	defL := m.cellForBlock(0, 0, tyBit)
	defR := m.cellForBlock(0, 1, tyBit)
	w := m.WidthBlocks
	x := startTX
	slot := uint16(x) & 63
	rem := 64

	for rem > 0 && x < 0 {
		if (x & 1) != 0 {
			row[slot] = defR
		} else {
			row[slot] = defL
		}
		slot = (slot + 1) & 63
		x++
		rem--
	}
	if rem > 0 && (x&1) != 0 {
		bx := uint16(x >> 1)
		cell := defR
		if bx < w && by < m.HeightBlocks {
			cell = m.cellForBlock(m.BlockAt(bx, by), 1, tyBit)
		}
		row[slot] = cell
		slot = (slot + 1) & 63
		x++
		rem--
	}
	bx := uint16(x >> 1)
	if len(m.BlockBase) > 0 && len(m.Data) > 0 && by < m.HeightBlocks {
		bb := m.BlockBase
		rowBase := m.rowOffset(by)
		tyShift := tyBit << 1
		for rem >= 2 && bx < w {
			idx := rowBase + uint32(bx)
			left := defL
			if int(idx) < len(m.Data) {
				b := m.Data[idx]
				if int(b) < len(bb) {
					left = bb[b] | tyShift
				}
			}
			row[slot] = left
			row[(slot+1)&63] = left | 1
			slot = (slot + 2) & 63
			bx++
			rem -= 2
		}
	} else if by < m.HeightBlocks {
		for rem >= 2 && bx < w {
			b := m.BlockAt(bx, by)
			row[slot] = m.cellForBlock(b, 0, tyBit)
			row[(slot+1)&63] = m.cellForBlock(b, 1, tyBit)
			slot = (slot + 2) & 63
			bx++
			rem -= 2
		}
	}
	if rem > 0 && bx < w && by < m.HeightBlocks {
		row[slot] = m.cellForBlock(m.BlockAt(bx, by), 0, tyBit)
		slot = (slot + 1) & 63
		rem--
	}
	for rem >= 2 {
		row[slot] = defL
		row[(slot+1)&63] = defR
		slot = (slot + 2) & 63
		rem -= 2
	}
	if rem > 0 {
		row[slot] = defL
	}
}

// Scroller2D streams 2D 64x32 nametable columns and rows incrementally as a camera moves
// across 8px tile boundaries on both axes, with zero heap allocations.
type Scroller2D struct {
	Plane   chibiten.Plane
	LastTX  int16
	LastTY  int16
	ColLead int16 // columns ahead of centerTX to stream (default 30 for H40 64-tile wrap)
	RowLead int16 // rows ahead of centerTY to stream (default 15 for 32-tile wrap)
	Inited  bool
	colBuf  [32]uint16
	rowBuf  [64]uint16
}

// Reset configures the target plane and lead distances (passing 0 uses 30 columns and 15 rows).
func (s *Scroller2D) Reset(plane chibiten.Plane, colLead, rowLead int16) {
	if colLead <= 0 {
		colLead = 30
	}
	if rowLead <= 0 {
		rowLead = 15
	}
	s.Plane = plane
	s.ColLead = colLead
	s.RowLead = rowLead
	s.LastTX = 0
	s.LastTY = 0
	s.Inited = false
}

// StreamColumn fills and uploads one 32-tile wrapped VDP column at 8x8 tile X = tx.
func (s *Scroller2D) StreamColumn(scr *chibiten.Screen, m *MetatileMap, tx, startTY int16) {
	if scr == nil || m == nil || tx < 0 || tx >= m.WorldWidthTiles() {
		return
	}
	m.FillColumn(&s.colBuf, tx, startTY)
	scr.MapVLine(s.Plane, s.colBuf[:], uint16(tx)&63, 0, 32)
}

// StreamRow fills and uploads one 64-tile wrapped row at 8x8 tile Y = ty.
func (s *Scroller2D) StreamRow(scr *chibiten.Screen, m *MetatileMap, startTX, ty int16) {
	if scr == nil || m == nil || ty < 0 || ty >= m.WorldHeightTiles() {
		return
	}
	m.FillRow(&s.rowBuf, startTX, ty)
	scr.MapHLine(s.Plane, s.rowBuf[:], 0, uint16(ty)&31, 64)
}

// FillFull populates all 32 wrapped nametable rows centered around (centerTX, centerTY)
// and records (centerTX, centerTY) as the initial scroll reference. Ideal during BeginBulkLoad.
func (s *Scroller2D) FillFull(scr *chibiten.Screen, m *MetatileMap, centerTX, centerTY int16) {
	s.LastTX = centerTX
	s.LastTY = centerTY
	s.Inited = true
	if scr == nil || m == nil {
		return
	}
	startX := centerTX - 32
	startY := centerTY - 16
	for r := int16(0); r < 32; r++ {
		ty := startY + r
		m.FillRow(&s.rowBuf, startX, ty)
		scr.MapHLine(s.Plane, s.rowBuf[:], 0, uint16(ty)&31, 64)
	}
}

// SyncCenter streams newly exposed columns and rows between the previous tile center
// and (centerTX, centerTY), returning the signed tile deltas (dCol, dRow).
func (s *Scroller2D) SyncCenter(scr *chibiten.Screen, m *MetatileMap, centerTX, centerTY int16) (dCol, dRow int8) {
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
	if scr == nil || m == nil {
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
			s.StreamColumn(scr, m, tx+colLead, y)
		}
	} else if dx < 0 {
		y := centerTY - 16
		for tx := oldTX - 1; tx >= centerTX; tx-- {
			s.StreamColumn(scr, m, tx-colLead, y)
		}
	}
	if dy > 0 {
		x := centerTX - 32
		for ty := oldTY + 1; ty <= centerTY; ty++ {
			s.StreamRow(scr, m, x, ty+rowLead)
		}
	} else if dy < 0 {
		x := centerTX - 32
		for ty := oldTY - 1; ty >= centerTY; ty-- {
			s.StreamRow(scr, m, x, ty-rowLead)
		}
	}
	return dCol, dRow
}

func clampInt8(v int32) int8 {
	if v > 127 {
		return 127
	}
	if v < -128 {
		return -128
	}
	return int8(v)
}

// Camera2D tracks a 2D viewport center in fixed-point subpixels with smooth follow,
// lookahead offsets, world clamping, and damped screen shake.
type Camera2D struct {
	X, Y           int32
	XOffset        int32
	YOffset        int32
	SubShift       uint8
	HalfW, HalfH   int16
	MinX, MaxX     int32
	MinY, MaxY     int32
	MaxSpeed       int32
	ShakeTimer     uint16
	ShakeX, ShakeY int8
}

// Clamp clamps (x, y) into [MinX, MaxX] x [MinY, MaxY] when bounds are configured (Max > Min).
func (c *Camera2D) Clamp(x, y int32) (int32, int32) {
	if c.MaxX >= c.MinX && (c.MaxX != 0 || c.MinX != 0) {
		if x < c.MinX {
			x = c.MinX
		} else if x > c.MaxX {
			x = c.MaxX
		}
	}
	if c.MaxY >= c.MinY && (c.MaxY != 0 || c.MinY != 0) {
		if y < c.MinY {
			y = c.MinY
		} else if y > c.MaxY {
			y = c.MaxY
		}
	}
	return x, y
}

// SetPosition sets the camera center clamped to configured world bounds.
func (c *Camera2D) SetPosition(x, y int32) {
	c.X, c.Y = c.Clamp(x, y)
}

// SetPositionRaw sets the camera center without bounds clamping.
func (c *Camera2D) SetPositionRaw(x, y int32) {
	c.X = x
	c.Y = y
}

// StartShake activates damped screen shake for frames ticks.
func (c *Camera2D) StartShake(frames uint16) {
	c.ShakeTimer = frames
}

// StepShake updates damped camera shake using two caller-provided PRNG bytes (rX, rY).
func (c *Camera2D) StepShake(rX, rY uint8) {
	if c.ShakeTimer > 0 {
		c.ShakeTimer--
		if (c.ShakeTimer & 1) != 0 {
			c.ShakeX += int8(rX&7) - 4
			c.ShakeY += int8(rY&7) - 4
		}
	}
	if c.ShakeX > 0 {
		c.ShakeX--
	} else if c.ShakeX < 0 {
		c.ShakeX++
	}
	if c.ShakeY > 0 {
		c.ShakeY--
	} else if c.ShakeY < 0 {
		c.ShakeY++
	}
}

// Approach moves (X, Y) exponentially toward (targetX + XOffset, targetY + YOffset)
// shifted by lagShift, clamped by MaxSpeed and world bounds.
func (c *Camera2D) Approach(targetX, targetY int32, lagShift uint8) {
	xNext := c.X + (((targetX + c.XOffset) - c.X) >> lagShift)
	yNext := c.Y + (((targetY + c.YOffset) - c.Y) >> lagShift)
	if c.MaxSpeed > 0 {
		if xNext-c.X < -c.MaxSpeed {
			xNext = c.X - c.MaxSpeed
		} else if xNext-c.X > c.MaxSpeed {
			xNext = c.X + c.MaxSpeed
		}
		if yNext-c.Y < -c.MaxSpeed {
			yNext = c.Y - c.MaxSpeed
		} else if yNext-c.Y > c.MaxSpeed {
			yNext = c.Y + c.MaxSpeed
		}
	}
	c.X, c.Y = c.Clamp(xNext, yNext)
}

// TopLeftPx returns the top-left viewport pixel coordinates including damped shake offsets.
func (c *Camera2D) TopLeftPx() (int16, int16) {
	sx := int16((c.X>>c.SubShift)-int32(c.HalfW)) - int16(c.ShakeX>>2)
	sy := int16((c.Y>>c.SubShift)-int32(c.HalfH)) + int16(c.ShakeY>>2)
	return sx, sy
}

// CenterTile returns the camera center in 8x8 tile coordinates.
func (c *Camera2D) CenterTile() (int16, int16) {
	shift := c.SubShift + 3
	return int16(c.X >> shift), int16(c.Y >> shift)
}
