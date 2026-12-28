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

// Standard 4-bit tile collision attribute codes packed into chunk or flat collision tables.
const (
	AttrAir    uint8 = 0
	AttrSolid  uint8 = 1
	AttrOneWay uint8 = 2
	AttrLadder uint8 = 3
	AttrHazard uint8 = 4
)

// Map describes a scrolling tile plane backed either by a flat column-major VDP nametable
// or by a 2-level room grid indexing fixed-size chunks with optional packed 4-bit collision nibbles.
type Map struct {
	IsChunked bool

	// Flat column-major layout (IsChunked == false):
	// Column wc, row r -> big-endian uint16 at off = (wc*int(HeightTiles) + r) * 2.
	WidthTiles  uint16
	HeightTiles uint16
	VisibleRows uint8 // rows streamed per column (0 => HeightTiles, e.g. 24 when vScroll == -32)
	Tiles       string
	Attr        string // optional packed 4-bit nibbles (2 tiles per byte)

	// 2-level chunked layout (IsChunked == true):
	// Grid[ry*int(GridW) + rx] holds a 1-based chunk ID (0 = empty room).
	// Chunk N starts at (N-1)*int(ChunkStride) inside Chunks:
	//   - tile word (big-endian uint16) at ((ly*ChunkW + lx) * 2)
	//   - optional packed 4-bit collision nibble at AttrOffset + ((ly*ChunkW + lx) >> 1)
	GridW         uint8
	GridH         uint8
	ChunkW        uint8
	ChunkH        uint8
	ChunkStride   uint16
	AttrOffset    uint16
	AttrHighFirst bool
	Grid          string
	Chunks        string
}

// WorldWidthTiles returns the total map width in 8x8 tiles.
func (m *Map) WorldWidthTiles() int16 {
	if !m.IsChunked {
		return int16(m.WidthTiles)
	}
	return int16(m.GridW) * int16(m.ChunkW)
}

// WorldHeightTiles returns the total map height in 8x8 tiles.
func (m *Map) WorldHeightTiles() int16 {
	if !m.IsChunked {
		return int16(m.HeightTiles)
	}
	return int16(m.GridH) * int16(m.ChunkH)
}

// WorldWidthPx returns the total map width in pixels.
func (m *Map) WorldWidthPx() int16 {
	return m.WorldWidthTiles() << 3
}

// WorldHeightPx returns the total map height in pixels.
func (m *Map) WorldHeightPx() int16 {
	return m.WorldHeightTiles() << 3
}

func (m *Map) streamRows() uint16 {
	if m.VisibleRows > 0 {
		return uint16(m.VisibleRows)
	}
	h := uint16(m.WorldHeightTiles())
	if h > 32 {
		return 32
	}
	return h
}

func unpackNibble(b byte, idx int, highFirst bool) uint8 {
	wantHigh := (idx & 1) == 0
	if !highFirst {
		wantHigh = !wantHigh
	}
	if wantHigh {
		return b >> 4
	}
	return b & 0x0F
}

// chunkDivMod computes (v / int(size), v % int(size)) for non-negative v without
// invoking 32-bit software integer division on 68000.
func chunkDivMod(v int, size uint8) (int, int) {
	switch size {
	case 1:
		return v, 0
	case 2:
		return v >> 1, v & 1
	case 4:
		return v >> 2, v & 3
	case 8:
		return v >> 3, v & 7
	case 16:
		return v >> 4, v & 15
	case 32:
		return v >> 5, v & 31
	case 64:
		return v >> 6, v & 63
	case 128:
		return v >> 7, v & 127
	default:
		s := int(size)
		q := 0
		s4 := s << 2
		for v >= s4 {
			v -= s4
			q += 4
		}
		for v >= s {
			v -= s
			q++
		}
		return q, v
	}
}

// TileAt returns the packed VDP nametable word at tile coordinates (tx, ty),
// or 0 if out of bounds or inside an empty room cell.
func (m *Map) TileAt(tx, ty int16) uint16 {
	w := m.WorldWidthTiles()
	h := m.WorldHeightTiles()
	if tx < 0 || ty < 0 || tx >= w || ty >= h {
		return 0
	}
	if !m.IsChunked {
		off := (int(tx)*int(m.HeightTiles) + int(ty)) << 1
		if off < 0 || off+1 >= len(m.Tiles) {
			return 0
		}
		return (uint16(m.Tiles[off]) << 8) | uint16(m.Tiles[off+1])
	}
	cw := int(m.ChunkW)
	ch := int(m.ChunkH)
	if cw == 0 || ch == 0 {
		return 0
	}
	rx, lx := chunkDivMod(int(tx), m.ChunkW)
	ry, ly := chunkDivMod(int(ty), m.ChunkH)
	gIdx := ry*int(m.GridW) + rx
	if gIdx < 0 || gIdx >= len(m.Grid) {
		return 0
	}
	cid := int(uint8(m.Grid[gIdx]))
	if cid == 0 {
		return 0
	}
	base := (cid - 1) * int(m.ChunkStride)
	off := base + ((ly*cw + lx) << 1)
	if off < 0 || off+1 >= len(m.Chunks) {
		return 0
	}
	return (uint16(m.Chunks[off]) << 8) | uint16(m.Chunks[off+1])
}

// AttrAtTile returns the 4-bit collision attribute (0..15) at tile coordinates (tx, ty).
// Returns AttrAir if out of bounds or no collision data is configured.
func (m *Map) AttrAtTile(tx, ty int16) uint8 {
	w := m.WorldWidthTiles()
	h := m.WorldHeightTiles()
	if tx < 0 || ty < 0 || tx >= w || ty >= h {
		return AttrAir
	}
	if !m.IsChunked {
		if len(m.Attr) == 0 {
			return AttrAir
		}
		idx := int(tx)*int(m.HeightTiles) + int(ty)
		off := idx >> 1
		if off < 0 || off >= len(m.Attr) {
			return AttrAir
		}
		return unpackNibble(m.Attr[off], idx, m.AttrHighFirst)
	}
	cw := int(m.ChunkW)
	ch := int(m.ChunkH)
	if cw == 0 || ch == 0 || m.AttrOffset == 0 {
		return AttrAir
	}
	rx, lx := chunkDivMod(int(tx), m.ChunkW)
	ry, ly := chunkDivMod(int(ty), m.ChunkH)
	gIdx := ry*int(m.GridW) + rx
	if gIdx < 0 || gIdx >= len(m.Grid) {
		return AttrAir
	}
	cid := int(uint8(m.Grid[gIdx]))
	if cid == 0 {
		return AttrAir
	}
	idx := ly*cw + lx
	off := (cid-1)*int(m.ChunkStride) + int(m.AttrOffset) + (idx >> 1)
	if off < 0 || off >= len(m.Chunks) {
		return AttrAir
	}
	return unpackNibble(m.Chunks[off], idx, m.AttrHighFirst)
}

// AttrAtPx returns the 4-bit collision attribute at world pixel coordinates (wx, wy).
func (m *Map) AttrAtPx(wx, wy int16) uint8 {
	if wx < 0 || wy < 0 {
		return AttrAir
	}
	return m.AttrAtTile(wx>>3, wy>>3)
}

// ProbeFloor scans downward from startY up to startY+maxDist at world X coordinate wx.
// It stops on AttrSolid, or on AttrOneWay when includeOneWay is true and the tile's top edge is at or below startY.
func (m *Map) ProbeFloor(wx, startY, maxDist int16, includeOneWay bool) (floorY int16, attr uint8, ok bool) {
	if wx < 0 || maxDist < 0 {
		return 0, AttrAir, false
	}
	tx := wx >> 3
	ty0 := startY >> 3
	if ty0 < 0 {
		ty0 = 0
	}
	tyMax := (startY + maxDist) >> 3
	hTiles := m.WorldHeightTiles()
	if tyMax >= hTiles {
		tyMax = hTiles - 1
	}
	for ty := ty0; ty <= tyMax; ty++ {
		a := m.AttrAtTile(tx, ty)
		if a == AttrSolid {
			return ty << 3, a, true
		}
		if includeOneWay && a == AttrOneWay {
			top := ty << 3
			if top >= startY {
				return top, a, true
			}
		}
	}
	return 0, AttrAir, false
}

// ProbeWall reports whether any tile in the half-open vertical span [topY, botY) at wx is AttrSolid.
func (m *Map) ProbeWall(wx, topY, botY int16) bool {
	if wx < 0 || topY >= botY {
		return false
	}
	tx := wx >> 3
	ty0 := topY >> 3
	if ty0 < 0 {
		ty0 = 0
	}
	ty1 := (botY - 1) >> 3
	for ty := ty0; ty <= ty1; ty++ {
		if m.AttrAtTile(tx, ty) == AttrSolid {
			return true
		}
	}
	return false
}

// ProbeCeiling reports whether any tile in the inclusive horizontal span [leftX, rightX] at wy is AttrSolid.
func (m *Map) ProbeCeiling(leftX, rightX, wy int16) bool {
	if wy < 0 || leftX > rightX {
		return false
	}
	ty := wy >> 3
	tx0 := leftX >> 3
	if tx0 < 0 {
		tx0 = 0
	}
	tx1 := rightX >> 3
	for tx := tx0; tx <= tx1; tx++ {
		if m.AttrAtTile(tx, ty) == AttrSolid {
			return true
		}
	}
	return false
}

// PackCell packs a Mega Drive VDP nametable word from tile index, palette line (0..3),
// flip flags, and high-priority bit.
func PackCell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) uint16 {
	w := (tileIdx & 0x07FF) | (uint16(pal&0x03) << 13)
	if hFlip {
		w |= 1 << 11
	}
	if vFlip {
		w |= 1 << 12
	}
	if prio {
		w |= 1 << 15
	}
	return w
}
