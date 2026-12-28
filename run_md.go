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

//go:build chibiten_md

package chibiten

import (
	"github.com/danicat/chibiten/internal/engine"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
	"unsafe"
)

var mdScreen Screen

func initHardwareMD() {
	md.InitVDP()
	md.InitPads()
	md.SilencePSG()
	md.YM2612SilenceAll()
	engine.ResetPadsState()
	engine.ResetAudioState()
	engine.ResetRawAudioState()
	mdScreen.resetAll()
}

func (s *Screen) markHBlankRestoreMask(mask uint8) {
	if mask == 0 {
		return
	}
	for pal := uint8(0); pal < md.CRAMPalettes; pal++ {
		if (mask & (uint8(1) << pal)) != 0 {
			s.cramDirtyMask[pal] = 0xFFFF
			s.cramAnyDirty = true
		}
	}
	if (mask & (1 << 4)) != 0 {
		s.backdropDirty = true
	}
	if (mask & (1 << 5)) != 0 {
		s.scrollDirty = true
		s.hScrollFullDirty = true
		s.hScrollADirty = true
		s.hScrollBDirty = true
		s.vScrollDirty = true
	}
}

func (s *Screen) prepareScrollTablesMD() {
	hMode, vMode := s.effectiveScrollModes()
	if hMode == HScrollLine && hLinesUsed {
		if !s.hLineActiveA {
			if s.hStripActiveA {
				for y := 0; y < md.ScreenHeight; y++ {
					hLines[y][0] = s.hStripsA[y>>3]
				}
			} else {
				hA := s.hScrollA
				for y := 0; y < md.ScreenHeight; y++ {
					hLines[y][0] = hA
				}
			}
		}
		if !s.hLineActiveB {
			if s.hStripActiveB {
				for y := 0; y < md.ScreenHeight; y++ {
					hLines[y][1] = s.hStripsB[y>>3]
				}
			} else {
				hB := s.hScrollB
				for y := 0; y < md.ScreenHeight; y++ {
					hLines[y][1] = hB
				}
			}
		}
	}
	if vMode == VScroll2Tile && vColsUsed {
		if !s.vColActiveA {
			vA := s.vScrollA
			for col := 0; col < md.VScrollColumns; col++ {
				vCols[col][0] = vA
			}
		}
		if !s.vColActiveB {
			vB := s.vScrollB
			for col := 0; col < md.VScrollColumns; col++ {
				vCols[col][1] = vB
			}
		}
	}
}

func commitHardwareFrameMD(prevHBlankMask uint8) uint8 {
	// Precompute SAT links and HScroll/VScroll DMA tables in WRAM BEFORE WaitVBlank
	// so VBlank scanlines are dedicated strictly to fast hardware VDP transfers.
	var satCount uint8
	if mdScreen.satDirty {
		satCount = mdScreen.buildSATLinks()
	}
	if mdScreen.scrollDirty || (prevHBlankMask&(1<<5)) != 0 {
		mdScreen.prepareScrollTablesMD()
	}
	reg.WaitVBlank()
	var prevHintSeq uint16
	extArm := false
	if extVBlankUsed {
		prevHintSeq = md.HintFrameSeq
		if mdScreen.extVBlankDirty {
			md.SetExtendedVBlank(mdScreen.extVBlankLines)
			mdScreen.extVBlankDirty = false
			extArm = true
		} else if mdScreen.extVBlankLines > 0 {
			extArm = true
		}
	}
	// Arm hardware H-Interrupt at the start of VBlank (scanline 224) BEFORE plane/cell
	// flushes so the YM7101 VDP always latches Register 10 before scanline 261/0
	// (preventing 1-frame HBlank dropouts when VBlank transfers finish near scanline 0).
	nextMask := engine.FinishHBlankFrameMD(prevHBlankMask)
	if extVBlankUsed && extArm && md.HintFrameSeq == prevHintSeq {
		md.ArmHBlankFrame()
	}
	if engine.HBlankUsed() {
		mdScreen.markHBlankRestoreMask(prevHBlankMask)
	}
	if !mdScreen.committed || mdScreen.hasDirty() {
		flushScreenWithSAT(&mdScreen, satCount)
		mdScreen.committed = true
	}
	engine.ApplyLine0HBlankSplitsMD()
	endLine := md.ReadVCounter()
	mdScreen.lastVBlankEndScanline = endLine
	if !mdScreen.displayBlanked && !md.VDPInVBlank() {
		mdScreen.vblankSpillCount++
	}
	if extVBlankUsed && extArm && !mdScreen.displayBlanked && (md.DisplayBlankMask&2) == 0 {
		md.SetDisplayEnabled(true)
	}
	engine.FlushAudioMD()
	return nextMask
}

// Run initializes Mega Drive VDP, joypads, PSG, and YM2612 FM and executes the 60 FPS hardware loop.
func Run(g Game) error {
	initHardwareMD()
	_, _ = g.Layout(md.ScreenWidth, md.ScreenHeight)

	var prevHBlankMask uint8
	for {
		engine.PollPadsMD()
		if err := g.Update(); err != nil {
			return err
		}
		mdScreen.beginFrame()
		g.Draw(&mdScreen)
		prevHBlankMask = commitHardwareFrameMD(prevHBlankMask)
	}
}

// RunFrame initializes Mega Drive hardware and executes the single-pass FrameGame 60 FPS loop.
func RunFrame(g FrameGame) error {
	initHardwareMD()
	_, _ = g.Layout(md.ScreenWidth, md.ScreenHeight)

	var prevHBlankMask uint8
	for {
		engine.PollPadsMD()
		mdScreen.beginFrame()
		if err := g.Step(&mdScreen); err != nil {
			return err
		}
		prevHBlankMask = commitHardwareFrameMD(prevHBlankMask)
	}
}

func inVBlankPlatform() bool {
	return md.VDPInVBlank()
}

func scanlinePlatform() uint16 {
	return uint16(md.ReadVCounter())
}

func spriteCollisionPlatform() bool {
	return md.VDPSpriteCollision()
}

func spriteOverflowPlatform() bool {
	return md.VDPSpriteOverflow()
}

func ioVersionPlatform() uint8 {
	return md.ReadIOVersion()
}

func waitVBlankForOverflow(s *Screen) {
	if !s.displayBlanked && !md.VDPInVBlank() {
		reg.WaitVBlank()
	}
}

func flushVRAMFillOverflow(s *Screen) {
	waitVBlankForOverflow(s)
	flushLayoutAndBlankMD(s)
	flushVRAMFillsMD()
}

func flushVRAMFillsMD() {
	if !vramFillUsed {
		return
	}
	n := vramFillQueueLen
	for i := uint8(0); i < n; i++ {
		op := &vramFillQueue[i]
		md.DMAFillVRAM(op.dstVRAM, op.fillByte, op.byteCount)
	}
	vramFillQueueLen = 0
}

func flushPriorQueuesForCellMD(s *Screen) {
	if vramFillUsed && vramFillQueueLen > 0 {
		flushVRAMFillsMD()
	}
	if vramCopyUsed && vramCopyQueueLen > 0 {
		flushVRAMCopiesMD()
	}
	if s.planeBulkQueueLen > 0 {
		flushPlanesBulkMD(s)
	}
}

func flushVRAMCopyOverflow(s *Screen) {
	waitVBlankForOverflow(s)
	flushLayoutAndBlankMD(s)
	if vramFillUsed && vramFillQueueLen > 0 {
		flushVRAMFillsMD()
	}
	flushVRAMCopiesMD()
}

func flushVRAMCopiesMD() {
	if !vramCopyUsed {
		return
	}
	n := vramCopyQueueLen
	for i := uint8(0); i < n; i++ {
		op := &vramCopyQueue[i]
		md.DMACopyVRAMToVRAM(op.srcVRAM, op.dstVRAM, op.byteCount)
	}
	vramCopyQueueLen = 0
}

func flushTileOverflow(s *Screen) {
	waitVBlankForOverflow(s)
	flushLayoutAndBlankMD(s)
	if vramFillUsed && vramFillQueueLen > 0 {
		flushVRAMFillsMD()
	}
	flushTilesMD(s)
}

func flushCellOverflow(s *Screen) {
	waitVBlankForOverflow(s)
	flushLayoutAndBlankMD(s)
	flushPriorQueuesForCellMD(s)
	flushMapAndCellsMD(s)
}

func flushTileBulkOverflow(s *Screen) {
	waitVBlankForOverflow(s)
	flushLayoutAndBlankMD(s)
	if vramFillUsed && vramFillQueueLen > 0 {
		flushVRAMFillsMD()
	}
	flushTilesBulkMD(s)
}

func flushPlaneBulkOverflow(s *Screen) {
	waitVBlankForOverflow(s)
	flushLayoutAndBlankMD(s)
	if vramFillUsed && vramFillQueueLen > 0 {
		flushVRAMFillsMD()
	}
	if vramCopyUsed && vramCopyQueueLen > 0 {
		flushVRAMCopiesMD()
	}
	flushPlanesBulkMD(s)
}

func flushDMAOverflow(s *Screen) {
	waitVBlankForOverflow(s)
	flushLayoutAndBlankMD(s)
	if vramFillUsed && vramFillQueueLen > 0 {
		flushVRAMFillsMD()
	}
	_ = flushDMAMD(s, false, 0, 0)
}

func flushDMABytesOverflow(s *Screen) {
	waitVBlankForOverflow(s)
	flushLayoutAndBlankMD(s)
	if vramFillUsed && vramFillQueueLen > 0 {
		flushVRAMFillsMD()
	}
	_ = flushDMABytesMD(s, false, 0, 0)
}

func pendingOverflowDMABytesPlatform() uint32 {
	return 0
}

func estimateVBlankOverheadPlatform(s *Screen) uint32 {
	var total uint32
	if s.cramDirtyMask[0] == 0xFFFF && s.cramDirtyMask[1] == 0xFFFF && s.cramDirtyMask[2] == 0xFFFF && s.cramDirtyMask[3] == 0xFFFF {
		total += uint32(md.CRAMBytes)
	} else {
		for pal := uint8(0); pal < md.CRAMPalettes; pal++ {
			mask := s.cramDirtyMask[pal]
			if mask == 0 {
				continue
			}
			if mask == 0xFFFF {
				total += uint32(md.ColorsPerPalette) * 2
			} else {
				for idx := uint8(0); idx < md.ColorsPerPalette; idx++ {
					if (mask & (uint16(1) << idx)) != 0 {
						total += 2
					}
				}
			}
		}
	}
	if s.satDirty {
		if s.satMaxPlusOne == 0 {
			total += 8
		} else {
			total += uint32(s.satMaxPlusOne) * 8
		}
	}
	if s.scrollDirty {
		hMode, vMode := s.effectiveScrollModes()
		switch hMode {
		case HScrollLine:
			total += uint32(md.ScreenHeight) * 4
		case HScrollCell:
			total += uint32(md.ScreenCellRows) * 4
		default:
			total += 4
		}
		if vMode == VScroll2Tile {
			total += uint32(md.VScrollColumns) * 4
		} else {
			total += 4
		}
	}
	total += estimateQueuedFixedBytesMD(s)
	return total
}

func flushDMAImmediate(s *Screen) {
	flushLayoutAndBlankMD(s)
	_ = flushDMAMD(s, false, 0, 0)
	if dmaBytesUsed && dmaBytesQueueLen > 0 {
		_ = flushDMABytesMD(s, false, 0, 0)
	}
}

func flushMapOpOverflow(s *Screen) {
	waitVBlankForOverflow(s)
	flushLayoutAndBlankMD(s)
	flushPriorQueuesForCellMD(s)
	flushMapAndCellsMD(s)
}

func flushTilesBulkMD(s *Screen) {
	n := s.tileBulkQueueLen
	for i := uint8(0); i < n; i++ {
		b := &s.tileBulkQueue[i]
		srcAddr := reg.StringDataAddr(b.tileBytes)
		dstVRAM := b.startTile * md.TileBytes
		wordCount := uint16(len(b.tileBytes) >> 1)
		md.DMACopyVRAM(srcAddr, dstVRAM, wordCount)
		s.lastFrameDMABytes += uint32(len(b.tileBytes))
		b.tileBytes = ""
	}
	s.tileBulkQueueLen = 0
}

func flushDMAMD(s *Screen, respectBudget bool, remBudget, frameConsumed uint32) uint32 {
	n := s.dmaQueueLen
	var flushed uint32
	consumed := uint8(0)
	for i := uint8(0); i < n; i++ {
		e := &s.dmaQueue[i]
		bytes := uint32(e.tileCount) * uint32(md.TileBytes)
		if respectBudget && flushed+bytes > remBudget {
			// Allow the head entry to make forward progress whenever nothing has flushed
			// yet this frame and bytes > remBudget, preventing infinite starvation livelock.
			if !(frameConsumed == 0 && consumed == 0 && bytes > remBudget) {
				break
			}
		}
		srcAddr := reg.StringDataAddr(e.srcStr) + e.byteOff
		dstVRAM := e.dstTile * md.TileBytes
		if (srcAddr & 1) == 0 {
			md.DMACopyVRAM(srcAddr, dstVRAM, e.tileCount*16)
		} else {
			md.VDPRegWrite(15, md.VDPReg15AutoInc2)
			reg.Write32(md.VDPControl, md.VRAMWriteCmd(dstVRAM))
			end := e.byteOff + bytes
			for off := e.byteOff; off < end; off += 2 {
				w := (uint16(e.srcStr[off]) << 8) | uint16(e.srcStr[off+1])
				reg.Write16(md.VDPData, w)
			}
		}
		e.srcStr = ""
		flushed += bytes
		consumed++
	}
	s.lastFrameDMABytes += flushed
	if consumed < n {
		if consumed > 0 {
			rem := n - consumed
			for i := uint8(0); i < rem; i++ {
				s.dmaQueue[i] = s.dmaQueue[consumed+i]
			}
			for i := rem; i < n; i++ {
				s.dmaQueue[i].srcStr = ""
			}
			s.dmaQueueLen = rem
		}
	} else {
		s.dmaQueueLen = 0
	}
	return flushed
}

func flushDMABytesMD(s *Screen, respectBudget bool, remBudget, frameConsumed uint32) uint32 {
	if !dmaBytesUsed {
		return 0
	}
	n := dmaBytesQueueLen
	var flushed uint32
	consumed := uint8(0)
	for i := uint8(0); i < n; i++ {
		e := &dmaBytesQueue[i]
		bytes := uint32(e.tileCount) * uint32(md.TileBytes)
		if respectBudget && flushed+bytes > remBudget {
			if !(frameConsumed == 0 && consumed == 0 && bytes > remBudget) {
				break
			}
		}
		md.DMACopyTilesFromBytes(e.dstTile, e.srcBytes, e.tileCount)
		flushed += bytes
		e.srcBytes = nil
		consumed++
	}
	s.lastFrameDMABytes += flushed
	if consumed < n {
		if consumed > 0 {
			rem := n - consumed
			for i := uint8(0); i < rem; i++ {
				dmaBytesQueue[i] = dmaBytesQueue[consumed+i]
			}
			for i := rem; i < n; i++ {
				dmaBytesQueue[i].srcBytes = nil
			}
			dmaBytesQueueLen = rem
		}
	} else {
		dmaBytesQueueLen = 0
	}
	return flushed
}

func flushPlanesBulkMD(s *Screen) {
	n := s.planeBulkQueueLen
	for i := uint8(0); i < n; i++ {
		b := &s.planeBulkQueue[i]
		srcAddr := reg.StringDataAddr(b.planeBytes)
		wordCount := uint16(len(b.planeBytes) >> 1)
		md.DMACopyVRAM(srcAddr, b.planeBase, wordCount)
		b.planeBytes = ""
	}
	s.planeBulkQueueLen = 0
}

func loadPlaneBytesDMAPlatform(s *Screen, planeBase uint16, planeBytes []byte) {
	waitVBlankForOverflow(s)
	flushLayoutAndBlankMD(s)
	if vramFillUsed && vramFillQueueLen > 0 {
		flushVRAMFillsMD()
	}
	if vramCopyUsed && vramCopyQueueLen > 0 {
		flushVRAMCopiesMD()
	}
	if s.planeBulkQueueLen > 0 {
		flushPlanesBulkMD(s)
	}
	if s.mapOpQueueLen > 0 || s.cellQueueLen > 0 {
		flushMapAndCellsMD(s)
	}
	srcAddr := uint32(uintptr(unsafe.Pointer(&planeBytes[0])))
	wordCount := uint16(len(planeBytes) >> 1)
	if (srcAddr & 1) == 0 {
		md.DMACopyVRAM(srcAddr, planeBase, wordCount)
		return
	}
	md.VDPRegWrite(15, md.VDPReg15AutoInc2)
	reg.Write32(md.VDPControl, md.VRAMWriteCmd(planeBase))
	n := uint32(len(planeBytes))
	for i := uint32(0); i < n; i += 2 {
		w := (uint16(planeBytes[i]) << 8) | uint16(planeBytes[i+1])
		reg.Write16(md.VDPData, w)
	}
}

func flushCellRangeMD(s *Screen, from, to uint16) {
	if to > uint16(len(s.cellQueue)) {
		to = uint16(len(s.cellQueue))
	}
	if from >= to {
		return
	}
	md.VDPRegWrite(15, md.VDPReg15AutoInc2)
	ptr := uint32(uintptr(unsafe.Pointer(&s.cellQueue[from])))
	nextAddr := uint16(0xFFFF)
	for rem := int16(to-from) - 1; rem >= 0; rem-- {
		entry := reg.Read32(ptr)
		ptr += 4
		addr := uint16(entry >> 16)
		if addr == nextAddr {
			reg.Write16(md.VDPData, uint16(entry))
			nextAddr += 2
			continue
		}
		var cmd uint32
		if addr >= 0xC000 {
			cmd = (entry & 0x3FFF0000) | 0x40000003
		} else if addr >= 0x8000 {
			cmd = (entry & 0x3FFF0000) | 0x40000002
		} else if addr >= 0x4000 {
			cmd = (entry & 0x3FFF0000) | 0x40000001
		} else {
			cmd = (entry & 0x3FFF0000) | 0x40000000
		}
		reg.Write32(md.VDPControl, cmd)
		reg.Write16(md.VDPData, uint16(entry))
		nextAddr = addr + 2
	}
}

func (s *Screen) planeWidthForBase(planeBase uint16) uint16 {
	if planeBase == s.activePlaneW() {
		if s.h32Mode {
			return 32
		}
		return 64
	}
	return s.activePlaneWidth()
}

func flushMapAndCellsMD(s *Screen) {
	n := s.mapOpQueueLen
	cellCursor := uint16(0)
	cellTotal := s.cellQueueLen
	for i := uint8(0); i < n; i++ {
		op := &s.mapOpQueue[i]
		barrier := op.cellBarrier
		if barrier > cellTotal {
			barrier = cellTotal
		}
		if barrier > cellCursor {
			flushCellRangeMD(s, cellCursor, barrier)
			cellCursor = barrier
		}
		switch op.kind {
		case mapOpFillRect:
			wCells := s.planeWidthForBase(op.planeBase)
			cells := uint16(op.w) * uint16(op.h)
			if op.inc == 0 && (op.attr&0xFF) == (op.attr>>8) &&
				((op.x == 0 && uint16(op.w) == wCells) || op.h == 1) &&
				cells >= 16 {
				dstVRAM := op.planeBase + (uint16(op.y)*wCells+uint16(op.x))*2
				md.DMAFillVRAM(dstVRAM, uint8(op.attr&0xFF), cells*2)
			} else {
				md.VDPMapFillRect(op.planeBase, op.attr, uint16(op.x), uint16(op.y), uint16(op.w), uint16(op.h), op.inc)
			}
		case mapOpHLine:
			wCells := s.planeWidthForBase(op.planeBase)
			totalWords := op.count
			if op.x == 0 && op.count == wCells {
				curY := op.y
				curEnd := op.dataOff + op.count
				for i+1 < n {
					next := &s.mapOpQueue[i+1]
					if next.kind != mapOpHLine ||
						next.cellBarrier != op.cellBarrier ||
						next.planeBase != op.planeBase ||
						next.x != 0 ||
						next.count != wCells ||
						next.y != curY+1 ||
						next.dataOff != curEnd {
						break
					}
					totalWords += next.count
					curY = next.y
					curEnd += next.count
					i++
				}
			}
			if totalWords >= 8 {
				dstVRAM := op.planeBase + (uint16(op.y)*wCells+uint16(op.x))*2
				srcAddr := uint32(uintptr(unsafe.Pointer(&s.mapTileData[op.dataOff])))
				md.DMACopyVRAM(srcAddr, dstVRAM, totalWords)
			} else {
				md.VDPMapHLine(op.planeBase, s.mapTileData[op.dataOff:op.dataOff+totalWords], uint16(op.x), uint16(op.y), totalWords)
			}
		case mapOpVLine:
			wCells := s.planeWidthForBase(op.planeBase)
			if wCells != 128 && op.count >= 4 {
				dstVRAM := op.planeBase + (uint16(op.y)*wCells+uint16(op.x))*2
				srcAddr := uint32(uintptr(unsafe.Pointer(&s.mapTileData[op.dataOff])))
				md.DMACopyVRAMStride(srcAddr, dstVRAM, op.count, uint8(wCells*2))
			} else {
				md.VDPMapVLine(op.planeBase, s.mapTileData[op.dataOff:op.dataOff+op.count], uint16(op.x), uint16(op.y), op.count)
			}
		}
	}
	if cellCursor < cellTotal {
		flushCellRangeMD(s, cellCursor, cellTotal)
	}
	s.mapOpQueueLen = 0
	s.mapTileLen = 0
	s.cellQueueLen = 0
}

func flushTilesMD(s *Screen) {
	if !tileQueueUsed {
		return
	}
	n := tileQueueLen
	for i := uint16(0); i < n; i++ {
		md.UploadTile(tileQueue[i].idx, &tileQueue[i].data)
	}
	tileQueueLen = 0
}

func flushHScrollLinesMD(s *Screen) {
	if !hLinesUsed {
		hsBase := md.VRAMHScrollBase ^ s.hscrollXor
		md.VDPRegWrite(15, md.VDPReg15AutoInc2)
		reg.Write32(md.VDPControl, md.VRAMWriteCmd(hsBase))
		for y := 0; y < md.ScreenHeight; y++ {
			hA := s.hScrollA
			if s.hStripActiveA {
				hA = s.hStripsA[y>>3]
			}
			hB := s.hScrollB
			if s.hStripActiveB {
				hB = s.hStripsB[y>>3]
			}
			reg.Write16(md.VDPData, uint16(hA))
			reg.Write16(md.VDPData, uint16(hB))
		}
		return
	}
	md.DMACopyHScrollTable(&hLines)
}

func flushVScrollColsMD(s *Screen) {
	if !vColsUsed {
		md.VDPRegWrite(15, md.VDPReg15AutoInc2)
		reg.Write32(md.VDPControl, md.VSRAMWriteCmd(0))
		vA := uint16(s.vScrollA)
		vB := uint16(s.vScrollB)
		for col := 0; col < md.VScrollColumns; col++ {
			reg.Write16(md.VDPData, vA)
			reg.Write16(md.VDPData, vB)
		}
		return
	}
	md.DMACopyVScrollColumns(&vCols)
}

func flushCRAMMD(s *Screen) uint32 {
	if s.cramDirtyMask[0] == 0xFFFF && s.cramDirtyMask[1] == 0xFFFF && s.cramDirtyMask[2] == 0xFFFF && s.cramDirtyMask[3] == 0xFFFF {
		md.DMACopyCRAMTable(0, &s.cram[0][0], md.CRAMColors)
		s.cramDirtyMask[0] = 0
		s.cramDirtyMask[1] = 0
		s.cramDirtyMask[2] = 0
		s.cramDirtyMask[3] = 0
		s.cramAnyDirty = false
		return uint32(md.CRAMBytes)
	}
	var bytes uint32
	for pal := uint8(0); pal < md.CRAMPalettes; pal++ {
		mask := s.cramDirtyMask[pal]
		if mask == 0 {
			continue
		}
		if mask == 0xFFFF {
			md.DMACopyCRAMPalette(pal, &s.cram[pal])
			bytes += uint32(md.ColorsPerPalette) * 2
		} else {
			baseAddr := uint16(pal) * 32
			needAddr := true
			p := &s.cram[pal]
			for idx := uint8(0); idx < md.ColorsPerPalette; idx++ {
				if (mask & 1) != 0 {
					if needAddr {
						reg.Write32(md.VDPControl, md.CRAMWriteCmd(baseAddr+uint16(idx)*2))
						needAddr = false
					}
					reg.Write16(md.VDPData, p[idx])
					bytes += 2
				} else {
					needAddr = true
				}
				mask >>= 1
			}
		}
		s.cramDirtyMask[pal] = 0
	}
	s.cramAnyDirty = false
	return bytes
}

func flushLayoutAndBlankMD(s *Screen) {
	if s.vramLayoutDirty && (s.displayModeDirty || s.planeSizeDirty) {
		md.SetVRAMConfig(s.activePlaneA(), s.activePlaneB(), s.activePlaneW(), s.activeSAT(), s.activeHScroll(), s.activePlaneSizeReg(), s.h32Mode, s.interlace2)
		s.vramLayoutDirty = false
		s.displayModeDirty = false
		s.planeSizeDirty = false
	} else {
		if s.displayModeDirty && s.h32Mode {
			md.SetDisplayMode(s.h32Mode, s.interlace2)
			s.displayModeDirty = false
		}
		if s.planeSizeDirty && s.activePlaneBytes() <= md.ActivePlaneBytes() {
			md.SetPlaneSize(s.activePlaneSizeReg())
			s.planeSizeDirty = false
		}
		if s.vramLayoutDirty {
			md.SetVRAMLayout(s.activePlaneA(), s.activePlaneB(), s.activePlaneW(), s.activeSAT(), s.activeHScroll())
			s.vramLayoutDirty = false
		}
		if s.displayModeDirty {
			md.SetDisplayMode(s.h32Mode, s.interlace2)
			s.displayModeDirty = false
		}
		if s.planeSizeDirty {
			md.SetPlaneSize(s.activePlaneSizeReg())
			s.planeSizeDirty = false
		}
	}
	if s.displayEnableDirty && s.displayBlanked {
		md.SetDisplayEnabled(false)
		s.displayEnableDirty = false
	}
}

func estimateQueuedFixedBytesMD(s *Screen) uint32 {
	var total uint32
	if vramFillUsed {
		for i := uint8(0); i < vramFillQueueLen; i++ {
			total += uint32(vramFillQueue[i].byteCount)
		}
	}
	for i := uint8(0); i < s.tileBulkQueueLen; i++ {
		total += uint32(len(s.tileBulkQueue[i].tileBytes))
	}
	if tileQueueUsed {
		total += uint32(tileQueueLen) * uint32(md.TileBytes)
	}
	if vramCopyUsed {
		for i := uint8(0); i < vramCopyQueueLen; i++ {
			total += uint32(vramCopyQueue[i].byteCount)
		}
	}
	for i := uint8(0); i < s.planeBulkQueueLen; i++ {
		total += uint32(len(s.planeBulkQueue[i].planeBytes))
	}
	for i := uint8(0); i < s.mapOpQueueLen; i++ {
		op := &s.mapOpQueue[i]
		switch op.kind {
		case mapOpFillRect:
			total += uint32(op.w) * uint32(op.h) * 2
		case mapOpHLine, mapOpVLine:
			total += uint32(op.count) * 2
		}
	}
	total += uint32(s.cellQueueLen) * 2
	return total
}

func flushScreen(s *Screen) {
	var satCount uint8
	if s.satDirty {
		satCount = s.buildSATLinks()
	}
	if s.scrollDirty {
		s.prepareScrollTablesMD()
	}
	flushScreenWithSAT(s, satCount)
}

func flushScreenWithSAT(s *Screen, satCount uint8) {
	flushLayoutAndBlankMD(s)

	if s.highlightShadowDirty {
		md.VDPSetHighlightShadow(s.highlightShadow)
		s.highlightShadowDirty = false
	}

	var vblankUsed uint32
	if s.cramAnyDirty {
		vblankUsed += flushCRAMMD(s)
	}

	if s.backdropDirty {
		md.SetBackdrop(s.backdropPal, s.backdropIdx)
		s.backdropDirty = false
	}

	// During active-display VBlank, commit HScroll, Window, and pre-built SAT
	// FIRST at scanline 224 so horizontal scrolling and sprites are always locked
	// in well before scanline 0 (zero HScroll tearing or SAT spill).
	if !s.displayBlanked {
		vblankUsed += flushScrollWinSATMD(s, satCount)
	}

	// Compute unified remaining VBlank DMA budget after SAT, CRAM, HScroll, and fixed queues.
	// Enforce the 7.2 KB NTSC VBlank cap (plus extended VBlank scanlines) by default
	// whenever display is active, matching desktop parity in run_desktop.go.
	budgetActive := !s.displayBlanked
	var remBudget uint32
	if budgetActive {
		capBytes := uint32(DefaultNTSCVBlankDMABytes)
		if extVBlankUsed && s.extVBlankLines > 0 {
			capBytes += uint32(uint16(s.extVBlankLines) * ExtVBlankBytesPerLine)
		}
		if s.dmaBudgetBytes > 0 && uint32(s.dmaBudgetBytes) < capBytes {
			capBytes = uint32(s.dmaBudgetBytes)
		}
		reserved := vblankUsed + estimateQueuedFixedBytesMD(s)
		if reserved < capBytes {
			remBudget = capBytes - reserved
		}
	}

	// Execute VDP DMA and plane updates immediately afterward while still in VBlank.
	s.lastFrameDMABytes = 0
	if vramFillUsed && vramFillQueueLen > 0 {
		flushVRAMFillsMD()
	}
	if s.tileBulkQueueLen > 0 {
		flushTilesBulkMD(s)
	}
	var frameDMAConsumed uint32
	if s.dmaQueueLen > 0 {
		flushed := flushDMAMD(s, budgetActive, remBudget, frameDMAConsumed)
		frameDMAConsumed += flushed
		if budgetActive {
			if flushed >= remBudget {
				remBudget = 0
			} else {
				remBudget -= flushed
			}
		}
	}
	if dmaBytesUsed && dmaBytesQueueLen > 0 && (!budgetActive || s.dmaQueueLen == 0) {
		_ = flushDMABytesMD(s, budgetActive, remBudget, frameDMAConsumed)
	}
	if tileQueueUsed && tileQueueLen > 0 {
		flushTilesMD(s)
	}
	if vramCopyUsed && vramCopyQueueLen > 0 {
		flushVRAMCopiesMD()
	}
	if s.planeBulkQueueLen > 0 {
		flushPlanesBulkMD(s)
	}
	if s.mapOpQueueLen > 0 || s.cellQueueLen > 0 {
		flushMapAndCellsMD(s)
	}

	if s.displayBlanked {
		_ = flushScrollWinSATMD(s, satCount)
	}

	if s.displayEnableDirty && !s.displayBlanked {
		md.SetDisplayEnabled(true)
		s.displayEnableDirty = false
	}
}

func flushHScrollCellsMD(s *Screen, writeA, writeBFull, writeBPartial bool) uint32 {
	hsBase := md.VRAMHScrollBase ^ s.hscrollXor
	var bytes uint32
	if writeA {
		if s.hStripActiveA {
			srcA := uint32(uintptr(unsafe.Pointer(&s.hStripsA[0])))
			md.DMACopyVRAMStride(srcA, hsBase, md.ScreenCellRows, 32)
		} else {
			md.VDPRegWrite(15, 32)
			reg.Write32(md.VDPControl, md.VRAMWriteCmd(hsBase))
			hA := uint16(s.hScrollA)
			for row := uint8(0); row < md.ScreenCellRows; row += 4 {
				reg.Write16(md.VDPData, hA)
				reg.Write16(md.VDPData, hA)
				reg.Write16(md.VDPData, hA)
				reg.Write16(md.VDPData, hA)
			}
			md.VDPRegWrite(15, md.VDPReg15AutoInc2)
		}
		bytes += uint32(md.ScreenCellRows) * 2
	}
	if writeBFull {
		if s.hStripActiveB {
			srcB := uint32(uintptr(unsafe.Pointer(&s.hStripsB[0])))
			md.DMACopyVRAMStride(srcB, hsBase+2, md.ScreenCellRows, 32)
		} else {
			md.VDPRegWrite(15, 32)
			reg.Write32(md.VDPControl, md.VRAMWriteCmd(hsBase+2))
			hB := uint16(s.hScrollB)
			for row := uint8(0); row < md.ScreenCellRows; row += 4 {
				reg.Write16(md.VDPData, hB)
				reg.Write16(md.VDPData, hB)
				reg.Write16(md.VDPData, hB)
				reg.Write16(md.VDPData, hB)
			}
			md.VDPRegWrite(15, md.VDPReg15AutoInc2)
		}
		bytes += uint32(md.ScreenCellRows) * 2
	} else if writeBPartial {
		count := s.hStripBMaxDirty - s.hStripBMinDirty
		dst := hsBase + uint16(s.hStripBMinDirty)*32 + 2
		if count >= 8 {
			srcB := uint32(uintptr(unsafe.Pointer(&s.hStripsB[s.hStripBMinDirty])))
			md.DMACopyVRAMStride(srcB, dst, uint16(count), 32)
		} else {
			md.VDPRegWrite(15, 32)
			reg.Write32(md.VDPControl, md.VRAMWriteCmd(dst))
			for row := s.hStripBMinDirty; row < s.hStripBMaxDirty; row++ {
				reg.Write16(md.VDPData, uint16(s.hStripsB[row]))
			}
			md.VDPRegWrite(15, md.VDPReg15AutoInc2)
		}
		bytes += uint32(count) * 2
	}
	return bytes
}

func flushScrollWinSATMD(s *Screen, satCount uint8) uint32 {
	var bytes uint32
	if s.scrollDirty {
		var hMode, vMode uint8
		if !s.scrollModeExplicit {
			if s.hLineActiveA || s.hLineActiveB {
				hMode = HScrollLine
			} else if s.hStripActiveA || s.hStripActiveB {
				hMode = HScrollCell
			}
			if s.vColActiveA || s.vColActiveB {
				vMode = VScroll2Tile
			}
		} else {
			hMode = s.hScrollMode
			vMode = s.vScrollMode
		}
		modeChanged := !s.scrollApplied || hMode != s.appliedHScrollMode || vMode != s.appliedVScrollMode
		if modeChanged {
			md.VDPSetScrollMode(hMode, vMode)
			s.appliedHScrollMode = hMode
			s.appliedVScrollMode = vMode
			s.hScrollFullDirty = true
			s.hScrollADirty = true
			s.hScrollBDirty = true
			s.vScrollDirty = true
		}

		switch hMode {
		case HScrollLine:
			if s.hScrollFullDirty || s.hScrollADirty || s.hScrollBDirty {
				flushHScrollLinesMD(s)
				bytes += uint32(md.ScreenHeight) * 4
			}
		case HScrollCell:
			writeA := s.hScrollFullDirty || s.hScrollADirty
			writeBFull := s.hScrollFullDirty || (s.hScrollBDirty && s.hStripBMaxDirty <= s.hStripBMinDirty)
			writeBPartial := !writeBFull && s.hScrollBDirty && s.hStripBMaxDirty > s.hStripBMinDirty
			if writeA || writeBFull || writeBPartial {
				bytes += flushHScrollCellsMD(s, writeA, writeBFull, writeBPartial)
			}
		default:
			if s.hScrollFullDirty || s.hScrollADirty || s.hScrollBDirty {
				md.SetHScrollFull(s.hScrollA, s.hScrollB)
				bytes += 4
			}
		}

		if vMode == VScroll2Tile {
			if s.vScrollDirty || modeChanged {
				flushVScrollColsMD(s)
				bytes += uint32(md.VScrollColumns) * 4
			}
		} else if !s.scrollApplied || s.vScrollDirty || s.vScrollA != s.appliedVScrollA || s.vScrollB != s.appliedVScrollB {
			md.SetVScrollFull(s.vScrollA, s.vScrollB)
			s.appliedVScrollA = s.vScrollA
			s.appliedVScrollB = s.vScrollB
			bytes += 4
		}

		s.scrollApplied = true
		s.hScrollFullDirty = false
		s.hScrollADirty = false
		s.hScrollBDirty = false
		s.vScrollDirty = false
		s.hStripBMinDirty = 0
		s.hStripBMaxDirty = 0
		s.scrollDirty = false
	}

	if s.winDirty {
		md.SetWindow(s.winRight, s.winXCells, s.winDown, s.winYCells)
		s.winDirty = false
		s.winApplied = true
	}

	if s.satDirty {
		if satCount > 0 {
			satTbl := &s.sat
			if spriteOrderUsed && satUploadUseBuf {
				satTbl = &satUploadBuf
			}
			md.DMACopySAT(satTbl, satCount)
			bytes += uint32(satCount) * 8
		} else {
			md.UploadSAT(&s.sat, 0)
			bytes += 8
		}
		s.satDirty = false
	}
	return bytes
}
