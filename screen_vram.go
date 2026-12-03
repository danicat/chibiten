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

func (s *Screen) activePlaneA() uint16 {
	return md.VRAMPlaneABase ^ s.planeXor[PlaneA]
}

func (s *Screen) activePlaneB() uint16 {
	return md.VRAMPlaneBBase ^ s.planeXor[PlaneB]
}

func (s *Screen) activePlaneW() uint16 {
	return md.VRAMWindowBase ^ s.planeXor[PlaneWindow]
}

func (s *Screen) activeSAT() uint16 {
	return md.VRAMSATBase ^ s.satXor
}

func (s *Screen) activeHScroll() uint16 {
	return md.VRAMHScrollBase ^ s.hscrollXor
}

func (s *Screen) activeMaxTiles() uint16 {
	return md.MaxTiles + s.extraTiles
}

func (s *Screen) activePlaneSizeReg() uint8 {
	return md.VDPReg16Plane64x32 ^ s.planeSizeXor
}

func planeSizeDims(reg16 uint8) (uint16, uint16) {
	switch reg16 {
	case PlaneSize32x32:
		return 32, 32
	case PlaneSize64x32:
		return 64, 32
	case PlaneSize128x32:
		return 128, 32
	case PlaneSize32x64:
		return 32, 64
	case PlaneSize64x64:
		return 64, 64
	default:
		panic("chibiten: invalid VDP plane size")
	}
}

func (s *Screen) activePlaneWidth() uint16 {
	w, _ := planeSizeDims(s.activePlaneSizeReg())
	return w
}

func (s *Screen) activePlaneHeight() uint16 {
	_, h := planeSizeDims(s.activePlaneSizeReg())
	return h
}

func (s *Screen) activePlaneBytes() uint32 {
	w, h := planeSizeDims(s.activePlaneSizeReg())
	return uint32(w) * uint32(h) * 2
}

func (s *Screen) planeDims(plane Plane) (uint16, uint16) {
	if plane == PlaneWindow {
		if s.h32Mode {
			return 32, 32
		}
		return 64, 32
	}
	return s.activePlaneWidth(), s.activePlaneHeight()
}

func (s *Screen) activeMaxSprites() uint8 {
	if s.h32Mode {
		return 64
	}
	return md.MaxSprites
}

func (s *Screen) planeVRAMBase(plane Plane) uint16 {
	switch plane {
	case PlaneA:
		return md.VRAMPlaneABase ^ s.planeXor[PlaneA]
	case PlaneB:
		return md.VRAMPlaneBBase ^ s.planeXor[PlaneB]
	case PlaneWindow:
		return md.VRAMWindowBase ^ s.planeXor[PlaneWindow]
	default:
		panic("chibiten: invalid plane")
	}
}

func (s *Screen) SetVRAMLayout(planeA, planeB, planeW, sat, hscroll uint16) {
	md.ValidateVRAMLayoutForSize(planeA, planeB, planeW, sat, hscroll, s.activePlaneSizeReg(), s.h32Mode)
	s.planeXor[PlaneA] = md.VRAMPlaneABase ^ planeA
	s.planeXor[PlaneB] = md.VRAMPlaneBBase ^ planeB
	s.planeXor[PlaneWindow] = md.VRAMWindowBase ^ planeW
	s.satXor = md.VRAMSATBase ^ sat
	s.hscrollXor = md.VRAMHScrollBase ^ hscroll
	s.extraTiles = md.MaxVRAMTiles - md.MaxTiles
	s.vramLayoutDirty = true
}

// SetPlaneSize configures the scroll plane nametable dimensions (PlaneSize32x32, PlaneSize64x32,
// PlaneSize128x32, PlaneSize32x64, or PlaneSize64x64) after verifying active VRAM tables do not overlap.
func (s *Screen) SetPlaneSize(reg16 uint8) {
	_, _ = planeSizeDims(reg16)
	md.ValidateVRAMLayoutForSize(
		s.activePlaneA(),
		s.activePlaneB(),
		s.activePlaneW(),
		s.activeSAT(),
		s.activeHScroll(),
		reg16,
		s.h32Mode,
	)
	s.planeSizeXor = md.VDPReg16Plane64x32 ^ reg16
	s.planeSizeDirty = true
}

// SetDisplayMode configures H32 (256px) vs H40 (320px) width and Interlace Mode 2 (448 lines).
func (s *Screen) SetDisplayMode(h32, interlace2 bool) {
	md.ValidateVRAMLayoutForSize(
		s.activePlaneA(),
		s.activePlaneB(),
		s.activePlaneW(),
		s.activeSAT(),
		s.activeHScroll(),
		s.activePlaneSizeReg(),
		h32,
	)
	s.h32Mode = h32
	s.interlace2 = interlace2
	if h32 && s.winXCells > 16 {
		s.winXCells = 16
		s.winDirty = true
	}
	s.displayModeDirty = true
}

// ConfigureLayout atomically validates and stages a complete VRAMConfig (display mode,
// scroll plane size, and all 5 VRAM table bases) in a single safe transition.
func (s *Screen) ConfigureLayout(cfg VRAMConfig) {
	if cfg.Mode > Mode256x448 {
		panic("chibiten: invalid DisplayMode")
	}
	_, _ = planeSizeDims(cfg.PlaneSize)
	h32 := cfg.Mode.IsH32()
	interlace2 := cfg.Mode.IsInterlace2()
	md.ValidateVRAMLayoutForSize(cfg.PlaneA, cfg.PlaneB, cfg.PlaneW, cfg.SAT, cfg.HScroll, cfg.PlaneSize, h32)

	maxExtra := md.MaxVRAMTiles - md.MaxTiles
	if s.h32Mode == h32 && s.interlace2 == interlace2 &&
		s.activePlaneSizeReg() == cfg.PlaneSize &&
		s.activePlaneA() == cfg.PlaneA &&
		s.activePlaneB() == cfg.PlaneB &&
		s.activePlaneW() == cfg.PlaneW &&
		s.activeSAT() == cfg.SAT &&
		s.activeHScroll() == cfg.HScroll &&
		s.extraTiles == maxExtra {
		return
	}

	s.planeXor[PlaneA] = md.VRAMPlaneABase ^ cfg.PlaneA
	s.planeXor[PlaneB] = md.VRAMPlaneBBase ^ cfg.PlaneB
	s.planeXor[PlaneWindow] = md.VRAMWindowBase ^ cfg.PlaneW
	s.satXor = md.VRAMSATBase ^ cfg.SAT
	s.hscrollXor = md.VRAMHScrollBase ^ cfg.HScroll
	s.extraTiles = maxExtra
	s.vramLayoutDirty = true

	s.planeSizeXor = md.VDPReg16Plane64x32 ^ cfg.PlaneSize
	s.planeSizeDirty = true

	s.h32Mode = h32
	s.interlace2 = interlace2
	if h32 && s.winXCells > 16 {
		s.winXCells = 16
		s.winDirty = true
	}
	s.displayModeDirty = true
}

// ConfigureMode switches Mega Drive display resolution and scroll plane size using
// DefaultVRAMConfig(mode, planeSize), eliminating manual hex VRAM address layout.
func (s *Screen) ConfigureMode(mode DisplayMode, planeSize uint8) {
	s.ConfigureLayout(DefaultVRAMConfig(mode, planeSize))
}

// SetExtendedVBlank configures early display-off letterboxing (0..64 scanlines) before VBlank.
func (s *Screen) SetExtendedVBlank(lines uint8) {
	if lines > 64 {
		panic("chibiten: extended VBlank lines must be <= 64")
	}
	extVBlankUsed = true
	s.extVBlankLines = lines
	s.extVBlankDirty = true
}

// CopyVRAMToVRAM queues a hardware VRAM-to-VRAM copy of byteCount bytes from srcVRAM to dstVRAM.
func (s *Screen) CopyVRAMToVRAM(srcVRAM, dstVRAM, byteCount uint16) {
	if byteCount == 0 {
		return
	}
	if uint32(srcVRAM)+uint32(byteCount) > md.VRAMSize {
		panic("chibiten: CopyVRAMToVRAM source exceeds 64 KB VRAM bounds")
	}
	if uint32(dstVRAM)+uint32(byteCount) > md.VRAMSize {
		panic("chibiten: CopyVRAMToVRAM destination exceeds 64 KB VRAM bounds")
	}
	vramCopyUsed = true
	if vramCopyQueueLen >= uint8(len(vramCopyQueue)) {
		flushVRAMCopyOverflow(s)
	}
	vramCopyQueue[vramCopyQueueLen] = pendingVRAMCopy{
		srcVRAM:   srcVRAM,
		dstVRAM:   dstVRAM,
		byteCount: byteCount,
	}
	vramCopyQueueLen++
}

// CopyTilesVRAM queues a hardware VRAM-to-VRAM copy of tileCount 8x8 tiles from srcTile to dstTile.
func (s *Screen) CopyTilesVRAM(srcTile, dstTile, tileCount uint16) {
	if tileCount == 0 {
		return
	}
	maxTiles := s.activeMaxTiles()
	if uint32(srcTile)+uint32(tileCount) > uint32(maxTiles) {
		panic("chibiten: CopyTilesVRAM source tiles exceed active VRAM budget")
	}
	if dstTile == 0 || uint32(dstTile)+uint32(tileCount) > uint32(maxTiles) {
		panic("chibiten: CopyTilesVRAM destination tiles exceed active VRAM budget")
	}
	byteCount := uint32(tileCount) * uint32(md.TileBytes)
	s.CopyVRAMToVRAM(srcTile*md.TileBytes, dstTile*md.TileBytes, uint16(byteCount))
}

// FillVRAM queues a hardware 1-byte-stride VRAM DMA fill of byteCount bytes starting at dstVRAM.
// Staged fills execute before tile, plane, and cell uploads in the same commit batch.
func (s *Screen) FillVRAM(dstVRAM uint16, fillByte uint8, byteCount uint16) {
	if byteCount == 0 {
		return
	}
	if uint32(dstVRAM)+uint32(byteCount) > md.VRAMSize {
		panic("chibiten: FillVRAM exceeds 64 KB VRAM bounds")
	}
	vramFillUsed = true
	if vramFillQueueLen >= uint8(len(vramFillQueue)) {
		flushVRAMFillOverflow(s)
	}
	vramFillQueue[vramFillQueueLen] = pendingVRAMFill{
		dstVRAM:   dstVRAM,
		fillByte:  fillByte,
		byteCount: byteCount,
	}
	vramFillQueueLen++
}

// ClearPlane zeroes the entire active nametable of plane using hardware VRAM DMA fill.
func (s *Screen) ClearPlane(plane Plane) {
	w, h := s.planeDims(plane)
	s.FillVRAM(s.planeVRAMBase(plane), 0, w*h*2)
}

// ClearTiles zeroes tileCount 8x8 pattern tiles starting at startTile using hardware VRAM DMA fill.
func (s *Screen) ClearTiles(startTile, tileCount uint16) {
	if tileCount == 0 {
		return
	}
	maxTiles := s.activeMaxTiles()
	if startTile == 0 || uint32(startTile)+uint32(tileCount) > uint32(maxTiles) {
		panic("chibiten: ClearTiles exceeds active VRAM budget")
	}
	s.FillVRAM(startTile*md.TileBytes, 0, tileCount*md.TileBytes)
}
