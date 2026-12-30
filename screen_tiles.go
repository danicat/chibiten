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

// TileCell is a packed 16-bit tile nametable or sprite attribute word
// combining tile index, palette line (0..3), horizontal/vertical flip, and priority.
type TileCell uint16

// MakeTileCell packs tileIdx, palette line pal (0..3), flip flags, and priority into a TileCell.
func MakeTileCell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) TileCell {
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
	return TileCell(w)
}

// TileCellFromRaw wraps a raw packed 16-bit tile attribute word as a TileCell.
func TileCellFromRaw(raw uint16) TileCell {
	return TileCell(raw)
}

// Raw returns the underlying packed 16-bit tile attribute word.
func (c TileCell) Raw() uint16 {
	return uint16(c)
}

// Tile returns the 11-bit pattern tile index (0..2047).
func (c TileCell) Tile() uint16 {
	return uint16(c) & 0x07FF
}

// Palette returns the 2-bit palette line (0..3).
func (c TileCell) Palette() uint8 {
	return uint8((c >> 13) & 0x03)
}

// HFlip reports whether horizontal flip is enabled.
func (c TileCell) HFlip() bool {
	return (c & (1 << 11)) != 0
}

// VFlip reports whether vertical flip is enabled.
func (c TileCell) VFlip() bool {
	return (c & (1 << 12)) != 0
}

// Priority reports whether high-priority rendering is enabled.
func (c TileCell) Priority() bool {
	return (c & (1 << 15)) != 0
}

// LoadTile stages an 8x8 4bpp tile upload into active VRAM tiles. Tile 0 is locked blank.
func (s *Screen) LoadTile(tileIdx uint16, data [32]byte) {
	if tileIdx == 0 || tileIdx >= s.activeMaxTiles() {
		panic("chibiten: tile index out of active VRAM budget")
	}
	tileQueueUsed = true
	if tileQueueLen >= uint16(len(tileQueue)) {
		flushTileOverflow(s)
	}
	tileQueue[tileQueueLen] = pendingTile{
		idx:  tileIdx,
		data: data,
	}
	tileQueueLen++
}

// LoadTilesBulk stages a zero-copy DMA upload of packed 8x8 4bpp tileBytes
// starting at startTile. Tile 0 is locked blank.
func (s *Screen) LoadTilesBulk(startTile uint16, tileBytes string) {
	n := len(tileBytes)
	if n == 0 {
		return
	}
	if (n % int(md.TileBytes)) != 0 {
		panic("chibiten: LoadTilesBulk tileBytes length must be a multiple of 32")
	}
	maxTiles := s.activeMaxTiles()
	if startTile == 0 || startTile >= maxTiles {
		panic("chibiten: startTile out of active VRAM budget")
	}
	tileCount := uint32(n) / uint32(md.TileBytes)
	if uint32(startTile)+tileCount > uint32(maxTiles) {
		panic("chibiten: LoadTilesBulk exceeds active VRAM tile budget")
	}
	if s.tileBulkQueueLen >= uint8(len(s.tileBulkQueue)) {
		flushTileBulkOverflow(s)
	}
	s.tileBulkQueue[s.tileBulkQueueLen] = pendingTileBulk{
		startTile: startTile,
		tileBytes: tileBytes,
	}
	s.tileBulkQueueLen++
}

// QueueTileDMA queues a dynamic VBlank 68k-to-VRAM DMA transfer of tileCount tiles
// from ROM/RAM string src starting at byteOff into VRAM tile dstTile.
func (s *Screen) QueueTileDMA(dstTile uint16, src string, byteOff uint16, tileCount uint16) {
	s.QueueTileDMA32(dstTile, src, uint32(byteOff), tileCount)
}

// QueueTileDMA32 queues a dynamic VBlank 68k-to-VRAM DMA transfer of tileCount tiles
// from ROM/RAM string src starting at 32-bit byteOff into VRAM tile dstTile,
// supporting sprite-sheet banks larger than 64 KB.
func (s *Screen) QueueTileDMA32(dstTile uint16, src string, byteOff uint32, tileCount uint16) {
	if tileCount == 0 {
		return
	}
	maxTiles := s.activeMaxTiles()
	if dstTile == 0 || uint32(dstTile)+uint32(tileCount) > uint32(maxTiles) {
		panic("chibiten: QueueTileDMA destination tiles exceed active VRAM budget")
	}
	needBytes := byteOff + uint32(tileCount)*uint32(md.TileBytes)
	if needBytes < byteOff || uint(needBytes) > uint(len(src)) {
		panic("chibiten: QueueTileDMA source string truncated")
	}
	if s.dmaQueueLen >= uint8(len(s.dmaQueue)) {
		flushDMAOverflow(s)
	}
	s.dmaQueue[s.dmaQueueLen] = pendingTileDMA{
		dstTile:   dstTile,
		srcStr:    src,
		byteOff:   byteOff,
		tileCount: tileCount,
	}
	s.dmaQueueLen++
}

// QueueTileBytesDMA queues a dynamic VBlank transfer of packed 8x8 4bpp tiles from data into dstTile.
func (s *Screen) QueueTileBytesDMA(dstTile uint16, data []byte) {
	if len(data) == 0 {
		return
	}
	if (len(data) % int(md.TileBytes)) != 0 {
		panic("chibiten: QueueTileBytesDMA data length must be a multiple of 32")
	}
	tileCount := uint32(len(data)) / uint32(md.TileBytes)
	maxTiles := s.activeMaxTiles()
	if dstTile == 0 || uint32(dstTile)+tileCount > uint32(maxTiles) {
		panic("chibiten: QueueTileBytesDMA destination tiles exceed active VRAM budget")
	}
	dmaBytesUsed = true
	if dmaBytesQueueLen >= uint8(len(dmaBytesQueue)) {
		flushDMABytesOverflow(s)
	}
	dmaBytesQueue[dmaBytesQueueLen] = pendingTileDMABytes{
		dstTile:   dstTile,
		srcBytes:  data,
		tileCount: uint16(tileCount),
	}
	dmaBytesQueueLen++
}

// SetDMABudget configures an optional active-display per-frame VBlank byte cap for dynamic
// QueueTileDMA transfers (for example DefaultNTSCVBlankDMABytes = 7200). Passing 0 disables
// throttling. Blanked bulk loads (BeginBulkLoad) and FlushDMA always bypass throttling.
func (s *Screen) SetDMABudget(bytesPerFrame uint16) {
	s.dmaBudgetBytes = bytesPerFrame
}

// PendingDMABytes returns the total queued dynamic tile DMA bytes waiting to flush.
func (s *Screen) PendingDMABytes() uint32 {
	total := pendingOverflowDMABytesPlatform()
	for i := uint8(0); i < s.dmaQueueLen; i++ {
		total += uint32(s.dmaQueue[i].tileCount) * uint32(md.TileBytes)
	}
	if dmaBytesUsed {
		for i := uint8(0); i < dmaBytesQueueLen; i++ {
			total += uint32(dmaBytesQueue[i].tileCount) * uint32(md.TileBytes)
		}
	}
	return total
}

// LastFrameDMABytes returns the total tile DMA bytes flushed during the most recent frame commit.
func (s *Screen) LastFrameDMABytes() uint32 {
	return s.lastFrameDMABytes
}

// LoadRawTiles stages tileCount 8x8 4bpp tiles from data into VRAM starting at dstTile.
func (s *Screen) LoadRawTiles(dstTile uint16, data []byte, tileCount uint16) {
	if tileCount == 0 {
		return
	}
	needBytes := uint32(tileCount) * uint32(md.TileBytes)
	if uint32(len(data)) < needBytes {
		panic("chibiten: LoadRawTiles data slice shorter than tileCount*32")
	}
	s.QueueTileBytesDMA(dstTile, data[:needBytes])
}

// FlushDMA immediately flushes all queued dynamic tile DMA transfers to hardware or desktop VDP.
func (s *Screen) FlushDMA() {
	if s.dmaQueueLen == 0 && (!dmaBytesUsed || dmaBytesQueueLen == 0) && pendingOverflowDMABytesPlatform() == 0 {
		return
	}
	flushDMAImmediate(s)
}

// PlaneDims returns the active nametable dimensions (width, height) in 8x8 tiles for plane.
func (s *Screen) PlaneDims(plane Plane) (width, height uint16) {
	return s.planeDims(plane)
}

// LoadPlaneDMA stages a zero-copy 68k-to-VRAM DMA upload of big-endian uint16 nametable words
// into PlaneA, PlaneB, or PlaneWindow.
func (s *Screen) LoadPlaneDMA(plane Plane, planeBytes string) {
	base := s.planeVRAMBase(plane)
	n := len(planeBytes)
	if n == 0 {
		return
	}
	if (n & 1) != 0 {
		panic("chibiten: LoadPlaneDMA planeBytes length must be even")
	}
	pw, ph := s.planeDims(plane)
	maxBytes := uint32(pw) * uint32(ph) * 2
	if uint32(n) > maxBytes {
		panic("chibiten: LoadPlaneDMA exceeds active plane VRAM size")
	}
	if s.planeBulkQueueLen >= uint8(len(s.planeBulkQueue)) {
		flushPlaneBulkOverflow(s)
	}
	s.planeBulkQueue[s.planeBulkQueueLen] = pendingPlaneBulk{
		planeBase:  base,
		planeBytes: planeBytes,
	}
	s.planeBulkQueueLen++
}

// LoadPlaneBytesDMA immediately transfers big-endian uint16 nametable words from a RAM byte
// slice into PlaneA, PlaneB, or PlaneWindow using hardware DMA on Mega Drive. The caller's
// backing slice is immediately safe to reuse once LoadPlaneBytesDMA returns.
func (s *Screen) LoadPlaneBytesDMA(plane Plane, planeBytes []byte) {
	base := s.planeVRAMBase(plane)
	n := len(planeBytes)
	if n == 0 {
		return
	}
	if (n & 1) != 0 {
		panic("chibiten: LoadPlaneBytesDMA planeBytes length must be even")
	}
	pw, ph := s.planeDims(plane)
	maxBytes := uint32(pw) * uint32(ph) * 2
	if uint32(n) > maxBytes {
		panic("chibiten: LoadPlaneBytesDMA exceeds active plane VRAM size")
	}
	loadPlaneBytesDMAPlatform(s, base, planeBytes)
}

// MakeCell encodes a TileCell validated against Screen's active tile budget.
func (s *Screen) MakeCell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) TileCell {
	return TileCell(s.packCell(tileIdx, pal, hFlip, vFlip, prio))
}

// PackCell encodes a 16-bit nametable or sprite attribute word validated against Screen's active tile budget.
func (s *Screen) PackCell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) uint16 {
	return s.packCell(tileIdx, pal, hFlip, vFlip, prio)
}

func (s *Screen) packCell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) uint16 {
	if tileIdx >= md.MaxTiles+s.extraTiles {
		panic("chibiten: tile index out of active VRAM budget")
	}
	w := tileIdx | (uint16(pal&0x03) << 13)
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

// SetTile writes one nametable cell on PlaneA, PlaneB, or PlaneWindow.
func (s *Screen) SetTile(plane Plane, x, y uint8, tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) {
	var base uint16
	var pw, ph uint8
	var rowShift uint
	if plane == PlaneWindow {
		base = md.VRAMWindowBase ^ s.planeXor[PlaneWindow]
		ph = 32
		if s.h32Mode {
			pw = 32
			rowShift = 5
		} else {
			pw = 64
			rowShift = 6
		}
	} else {
		switch plane {
		case PlaneA:
			base = md.VRAMPlaneABase ^ s.planeXor[PlaneA]
		case PlaneB:
			base = md.VRAMPlaneBBase ^ s.planeXor[PlaneB]
		default:
			panic("chibiten: invalid plane")
		}
		if s.planeSizeXor == 0 {
			pw = 64
			ph = 32
			rowShift = 6
		} else {
			reg16 := md.VDPReg16Plane64x32 ^ s.planeSizeXor
			ph = 32
			if (reg16 & 0x10) != 0 {
				ph = 64
			}
			switch reg16 & 0x03 {
			case 0x00:
				pw = 32
				rowShift = 5
			case 0x01:
				pw = 64
				rowShift = 6
			default:
				pw = 128
				rowShift = 7
			}
		}
	}
	if x >= pw {
		panic("chibiten: tile coordinates or palette out of bounds")
	}
	if y >= ph {
		panic("chibiten: tile coordinates or palette out of bounds")
	}
	if pal >= md.CRAMPalettes {
		panic("chibiten: tile coordinates or palette out of bounds")
	}
	if tileIdx >= md.MaxTiles+s.extraTiles {
		panic("chibiten: tile index out of active VRAM budget")
	}
	addr := base + (((uint16(y) << rowShift) | uint16(x)) << 1)
	cell := tileIdx | (uint16(pal) << 13)
	if hFlip {
		cell |= 1 << 11
	}
	if vFlip {
		cell |= 1 << 12
	}
	if prio {
		cell |= 1 << 15
	}
	n := s.cellQueueLen
	if n >= uint16(len(s.cellQueue)) {
		flushCellOverflow(s)
		n = s.cellQueueLen
	}
	q := &s.cellQueue[n]
	q.vramAddr = addr
	q.cell = cell
	s.cellQueueLen = n + 1
}

// SetTileCell writes one pre-packed TileCell on PlaneA, PlaneB, or PlaneWindow.
func (s *Screen) SetTileCell(plane Plane, x, y uint8, cell TileCell) {
	var base uint16
	var pw, ph uint8
	var rowShift uint
	if plane == PlaneWindow {
		base = md.VRAMWindowBase ^ s.planeXor[PlaneWindow]
		ph = 32
		if s.h32Mode {
			pw = 32
			rowShift = 5
		} else {
			pw = 64
			rowShift = 6
		}
	} else {
		switch plane {
		case PlaneA:
			base = md.VRAMPlaneABase ^ s.planeXor[PlaneA]
		case PlaneB:
			base = md.VRAMPlaneBBase ^ s.planeXor[PlaneB]
		default:
			panic("chibiten: invalid plane")
		}
		if s.planeSizeXor == 0 {
			pw = 64
			ph = 32
			rowShift = 6
		} else {
			reg16 := md.VDPReg16Plane64x32 ^ s.planeSizeXor
			ph = 32
			if (reg16 & 0x10) != 0 {
				ph = 64
			}
			switch reg16 & 0x03 {
			case 0x00:
				pw = 32
				rowShift = 5
			case 0x01:
				pw = 64
				rowShift = 6
			default:
				pw = 128
				rowShift = 7
			}
		}
	}
	if x >= pw {
		panic("chibiten: tile coordinates out of bounds")
	}
	if y >= ph {
		panic("chibiten: tile coordinates out of bounds")
	}
	if cell.Tile() >= md.MaxTiles+s.extraTiles {
		panic("chibiten: tile index out of active VRAM budget")
	}
	addr := base + (((uint16(y) << rowShift) | uint16(x)) << 1)
	n := s.cellQueueLen
	if n >= uint16(len(s.cellQueue)) {
		flushCellOverflow(s)
		n = s.cellQueueLen
	}
	q := &s.cellQueue[n]
	q.vramAddr = addr
	q.cell = cell.Raw()
	s.cellQueueLen = n + 1
}

// MapHLine stages count horizontal nametable words from tiles starting at (x, y) on plane.
func (s *Screen) MapHLine(plane Plane, tiles []uint16, x, y, count uint16) {
	base := s.planeVRAMBase(plane)
	if count == 0 {
		return
	}
	pw, ph := s.planeDims(plane)
	if y >= ph || uint32(x)+uint32(count) > uint32(pw) {
		panic("chibiten: MapHLine coordinates out of bounds")
	}
	if uint32(count) > uint32(len(tiles)) {
		panic("chibiten: MapHLine count exceeds tiles slice")
	}
	if s.mapOpQueueLen >= uint8(len(s.mapOpQueue)) || uint32(s.mapTileLen)+uint32(count) > uint32(len(s.mapTileData)) {
		flushMapOpOverflow(s)
	}
	off := s.mapTileLen
	copy(s.mapTileData[off:off+count], tiles[:count])
	s.mapTileLen = off + count
	s.mapOpQueue[s.mapOpQueueLen] = pendingMapOp{
		kind:        mapOpHLine,
		x:           uint8(x),
		y:           uint8(y),
		planeBase:   base,
		dataOff:     off,
		count:       count,
		cellBarrier: s.cellQueueLen,
	}
	s.mapOpQueueLen++
}

// MapVLine stages count vertical nametable words from tiles starting at (x, y) on plane.
func (s *Screen) MapVLine(plane Plane, tiles []uint16, x, y, count uint16) {
	base := s.planeVRAMBase(plane)
	if count == 0 {
		return
	}
	pw, ph := s.planeDims(plane)
	if x >= pw || uint32(y)+uint32(count) > uint32(ph) {
		panic("chibiten: MapVLine coordinates out of bounds")
	}
	if uint32(count) > uint32(len(tiles)) {
		panic("chibiten: MapVLine count exceeds tiles slice")
	}
	if s.mapOpQueueLen >= uint8(len(s.mapOpQueue)) || uint32(s.mapTileLen)+uint32(count) > uint32(len(s.mapTileData)) {
		flushMapOpOverflow(s)
	}
	off := s.mapTileLen
	copy(s.mapTileData[off:off+count], tiles[:count])
	s.mapTileLen = off + count
	s.mapOpQueue[s.mapOpQueueLen] = pendingMapOp{
		kind:        mapOpVLine,
		x:           uint8(x),
		y:           uint8(y),
		planeBase:   base,
		dataOff:     off,
		count:       count,
		cellBarrier: s.cellQueueLen,
	}
	s.mapOpQueueLen++
}

// MapFillRect stages a w x h tile rectangle fill at (x, y) on plane starting from cell
// and incrementing by inc after each cell left-to-right, top-to-bottom.
func (s *Screen) MapFillRect(plane Plane, cell uint16, x, y, w, h, inc uint16) {
	base := s.planeVRAMBase(plane)
	if w == 0 || h == 0 {
		return
	}
	pw, ph := s.planeDims(plane)
	if uint32(x)+uint32(w) > uint32(pw) || uint32(y)+uint32(h) > uint32(ph) {
		panic("chibiten: MapFillRect bounds out of range")
	}
	if s.mapOpQueueLen >= uint8(len(s.mapOpQueue)) {
		flushMapOpOverflow(s)
	}
	s.mapOpQueue[s.mapOpQueueLen] = pendingMapOp{
		kind:        mapOpFillRect,
		x:           uint8(x),
		y:           uint8(y),
		w:           uint8(w),
		h:           uint8(h),
		planeBase:   base,
		attr:        cell,
		inc:         inc,
		cellBarrier: s.cellQueueLen,
	}
	s.mapOpQueueLen++
}
