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

//go:build !chibiten_scd_sub

package tilemap

import "github.com/danicat/chibiten"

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

func clampInt8(v int32) int8 {
	if v > 127 {
		return 127
	}
	if v < -128 {
		return -128
	}
	return int8(v)
}
