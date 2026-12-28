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

package md

import (
	"unsafe"

	"github.com/danicat/chibiten/internal/hal/reg"
)

// Scroll granularity and palette fade constants matching Mega Drive VDP Reg 11 and CRAM fade states.
const (
	HScrollPlane uint8 = VDPReg11FullScroll // 0x00: full-screen HScroll
	HScrollCell  uint8 = VDPReg11CellH      // 0x02: 8-pixel cell-row HScroll
	HScrollLine  uint8 = VDPReg11LineH      // 0x03: 224-line per-scanline HScroll

	VScrollPlane uint8 = 0x00 // Full-screen VScroll
	VScroll2Tile uint8 = 0x01 // Per-2-tile-column (16px) VScroll

	VScrollColumns = 20

	FadeNone       uint8 = 0
	FadeInProgress uint8 = 1
	FadeLastFrame  uint8 = 2
)

// SATEntry is one hardware Sprite Attribute Table entry (8 bytes in SAT VRAM).
type SATEntry struct {
	Y        uint16
	SizeLink uint16
	Attr     uint16
	X        uint16
}

// PackBGR333 packs 3-bit RGB channels (0..7) into Mega Drive CRAM BGR333 format (0000 BBB0 GGG0 RRR0).
func PackBGR333(r, g, b uint8) uint16 {
	if r > 7 {
		r = 7
	}
	if g > 7 {
		g = 7
	}
	if b > 7 {
		b = 7
	}
	return (uint16(b) << 9) | (uint16(g) << 5) | (uint16(r) << 1)
}

// PackCell encodes a 16-bit VDP nametable or sprite attribute cell word.
func PackCell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) uint16 {
	if tileIdx >= ActiveMaxTiles() {
		panic("internal/hal/md: tile index out of active VRAM budget")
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

// VDPRegWrite writes a single VDP register command word (0x8000 | reg<<8 | val) to VDPControl.
func VDPRegWrite(regNum uint8, val uint8) {
	cmd := uint16(0x8000) | (uint16(regNum&0x1F) << 8) | uint16(val)
	reg.Write16(VDPControl, cmd)
}

// VDPCommand encodes a 32-bit VDP control port address/mode command word.
func VDPCommand(cd uint8, addr uint16) uint32 {
	hi := (uint32(cd&0x03) << 14) | uint32(addr&0x3FFF)
	lo := (uint32(cd&0x3C) << 2) | uint32((addr>>14)&0x03)
	return (hi << 16) | lo
}

// VRAMWriteCmd builds a 32-bit VDP VRAM write command for addr.
func VRAMWriteCmd(addr uint16) uint32 {
	return VDPCommand(CDVRAMWrite, addr)
}

// CRAMWriteCmd builds a 32-bit VDP CRAM write command for byte offset addr.
func CRAMWriteCmd(addr uint16) uint32 {
	return VDPCommand(CDCRAMWrite, addr)
}

// VSRAMWriteCmd builds a 32-bit VDP VSRAM write command for byte offset addr.
func VSRAMWriteCmd(addr uint16) uint32 {
	return VDPCommand(CDVSRAMWrite, addr)
}

// InitVDP configures the Mega Drive VDP for H40 (320x224) with non-overlapping VRAM layout
// and clears VRAM (including Tile 0), CRAM, and VSRAM before enabling display output.
func InitVDP() {
	ResetVRAMLayout()

	// Reading status clears any pending control-port write latch.
	_ = reg.Read16(VDPControl)

	VDPRegWrite(0, VDPReg0Default)
	VDPRegWrite(1, VDPReg1Blank)
	VDPRegWrite(2, VDPReg2PlaneA)
	VDPRegWrite(3, VDPReg3Window)
	VDPRegWrite(4, VDPReg4PlaneB)
	VDPRegWrite(5, VDPReg5SAT)
	VDPRegWrite(7, VDPReg7Backdrop)
	VDPRegWrite(10, VDPReg10HIntCount)
	VDPRegWrite(11, VDPReg11FullScroll)
	VDPRegWrite(12, VDPReg12H40)
	VDPRegWrite(13, VDPReg13HScroll)
	VDPRegWrite(15, VDPReg15AutoInc2)
	VDPRegWrite(16, VDPReg16Plane64x32)
	VDPRegWrite(17, VDPReg17WindowH)
	VDPRegWrite(18, VDPReg18WindowV)

	// Clear full 64 KB VRAM (16,384 longwords), keeping Tile 0 blank.
	reg.Write32(VDPControl, VRAMWriteCmd(0x0000))
	for i := uint32(0); i < VRAMSize/4; i++ {
		reg.Write32(VDPData, 0)
	}

	// Clear CRAM (128 bytes = 32 longwords).
	reg.Write32(VDPControl, CRAMWriteCmd(0x0000))
	for i := uint32(0); i < CRAMBytes/4; i++ {
		reg.Write32(VDPData, 0)
	}

	// Clear VSRAM (80 bytes = 20 longwords).
	reg.Write32(VDPControl, VSRAMWriteCmd(0x0000))
	for i := uint32(0); i < VSRAMBytes/4; i++ {
		reg.Write32(VDPData, 0)
	}

	VDPRegWrite(1, VDPReg1Default)
	DisplayBlankMask = 0
}

// DisplayBlankMask tracks active display-blank sources as a bitmask:
// bit 0 = SetDisplayEnabled(false), bit 1 = HBlankSplitDisplayOff, bit 2 = extended VBlank.
var DisplayBlankMask uint8

// SetDisplayEnabled toggles VDP display output (Reg 1 bit 6) while keeping VInt and DMA enabled.
func SetDisplayEnabled(on bool) {
	if on {
		DisplayBlankMask &^= 1
		VDPRegWrite(1, VDPReg1Default)
	} else {
		DisplayBlankMask |= 1
		VDPRegWrite(1, VDPReg1Blank)
	}
}

// SetHScrollMode configures VDP Reg 11 scroll granularity (VDPReg11FullScroll 0x00,
// VDPReg11CellH 0x02, or VDPReg11LineH 0x03, optionally combined with VScroll bit 2).
func SetHScrollMode(mode uint8) {
	if (mode&0x03) == 0x01 || mode > 0x07 {
		panic("internal/hal/md: invalid VDP Reg 11 HScroll mode")
	}
	VDPRegWrite(11, mode)
}

// SetHScrollPerLine switches Reg 11 between per-line HScroll (0x03) and full-screen HScroll (0x00).
func SetHScrollPerLine(perLine bool) {
	if perLine {
		VDPRegWrite(11, VDPReg11LineH)
	} else {
		VDPRegWrite(11, VDPReg11FullScroll)
	}
}

// VDPSetScrollMode configures VDP Reg 11 horizontal (HScrollPlane/HScrollCell/HScrollLine)
// and vertical (VScrollPlane/VScroll2Tile) scroll modes.
func VDPSetScrollMode(hmode, vmode uint8) {
	if (hmode != HScrollPlane && hmode != HScrollCell && hmode != HScrollLine) ||
		(vmode != VScrollPlane && vmode != VScroll2Tile) {
		panic("internal/hal/md: invalid VDP scroll mode")
	}
	VDPRegWrite(11, (vmode<<2)|hmode)
}

// VDPSetHighlightShadow enables or disables Mega Drive VDP Shadow/Highlight mode (Reg 12 bit 3).
func VDPSetHighlightShadow(enabled bool) {
	vdpLayout.highlightShadow = enabled
	VDPRegWrite(12, ActiveVDPReg12())
}

// SetCRAMColor sets one BGR333 color entry in CRAM.
func SetCRAMColor(pal uint8, idx uint8, bgr333 uint16) {
	if pal >= CRAMPalettes {
		panic("internal/hal/md: palette index out of range")
	}
	if idx >= ColorsPerPalette {
		panic("internal/hal/md: color index out of range")
	}
	byteAddr := (uint16(pal)*ColorsPerPalette + uint16(idx)) * 2
	reg.Write32(VDPControl, CRAMWriteCmd(byteAddr))
	reg.Write16(VDPData, bgr333&0x0EEE)
}

// SetBackdrop sets the VDP backdrop palette and color index (Reg 7).
func SetBackdrop(pal uint8, idx uint8) {
	if pal >= CRAMPalettes || idx >= ColorsPerPalette {
		panic("internal/hal/md: backdrop palette or index out of range")
	}
	VDPRegWrite(7, ((pal&0x03)<<4)|(idx&0x0F))
}

// UploadTile writes one 8x8 4bpp tile (32 bytes) into VRAM. Tile 0 is reserved blank and rejected.
func UploadTile(tileIdx uint16, data *[32]byte) {
	if tileIdx == 0 || tileIdx >= ActiveMaxTiles() {
		panic("internal/hal/md: tile index out of active VRAM budget")
	}
	addr := tileIdx * TileBytes
	reg.Write32(VDPControl, VRAMWriteCmd(addr))
	for i := 0; i < 32; i += 2 {
		w := (uint16(data[i]) << 8) | uint16(data[i+1])
		reg.Write16(VDPData, w)
	}
}

func requireActivePlaneBase(planeBase uint16) {
	if planeBase != ActivePlaneABase() && planeBase != ActiveWindowBase() && planeBase != ActivePlaneBBase() {
		panic("internal/hal/md: invalid plane VRAM base")
	}
}

func planeMapDims(planeBase uint16) (uint16, uint16) {
	if planeBase == ActiveWindowBase() {
		if vdpLayout.h32 {
			return 32, 32
		}
		return 64, 32
	}
	return ActivePlaneWidthCells(), ActivePlaneHeightCells()
}

// SetPlaneCell writes one nametable cell word at (x, y) in the specified plane VRAM base.
func SetPlaneCell(planeBase uint16, x, y uint8, cell uint16) {
	requireActivePlaneBase(planeBase)
	wCells, hCells := planeMapDims(planeBase)
	if uint16(x) >= wCells || uint16(y) >= hCells {
		panic("internal/hal/md: plane coordinates out of bounds")
	}
	addr := planeBase + (uint16(y)*wCells+uint16(x))*2
	reg.Write32(VDPControl, VRAMWriteCmd(addr))
	reg.Write16(VDPData, cell)
}

// VDPMapHLine writes count nametable words horizontally from tiles starting at (x, y) on planeBase.
func VDPMapHLine(planeBase uint16, tiles []uint16, x, y, count uint16) {
	requireActivePlaneBase(planeBase)
	if count == 0 {
		return
	}
	wCells, hCells := planeMapDims(planeBase)
	if y >= hCells || uint32(x)+uint32(count) > uint32(wCells) {
		panic("internal/hal/md: VDPMapHLine coordinates out of bounds")
	}
	if uint32(count) > uint32(len(tiles)) {
		panic("internal/hal/md: VDPMapHLine count exceeds tiles slice")
	}
	addr := planeBase + (y*wCells+x)*2
	VDPRegWrite(15, VDPReg15AutoInc2)
	reg.Write32(VDPControl, VRAMWriteCmd(addr))
	for i := uint16(0); i < count; i++ {
		reg.Write16(VDPData, tiles[i])
	}
}

// VDPMapVLine writes count nametable words vertically from tiles starting at (x, y) on planeBase,
// using VDP auto-increment for 32/64-cell plane widths or per-cell writes for 128-cell width.
func VDPMapVLine(planeBase uint16, tiles []uint16, x, y, count uint16) {
	requireActivePlaneBase(planeBase)
	if count == 0 {
		return
	}
	wCells, hCells := planeMapDims(planeBase)
	if x >= wCells || uint32(y)+uint32(count) > uint32(hCells) {
		panic("internal/hal/md: VDPMapVLine coordinates out of bounds")
	}
	if uint32(count) > uint32(len(tiles)) {
		panic("internal/hal/md: VDPMapVLine count exceeds tiles slice")
	}
	if wCells == 128 {
		VDPRegWrite(15, VDPReg15AutoInc2)
		for i := uint16(0); i < count; i++ {
			addr := planeBase + ((y+i)*wCells+x)*2
			reg.Write32(VDPControl, VRAMWriteCmd(addr))
			reg.Write16(VDPData, tiles[i])
		}
		return
	}
	addr := planeBase + (y*wCells+x)*2
	VDPRegWrite(15, uint8(wCells*2))
	reg.Write32(VDPControl, VRAMWriteCmd(addr))
	for i := uint16(0); i < count; i++ {
		reg.Write16(VDPData, tiles[i])
	}
	VDPRegWrite(15, VDPReg15AutoInc2)
}

// VDPMapFillRect fills a w x h tile rectangle at (x, y) on planeBase starting from attr
// and incrementing the cell word by inc after each cell left-to-right, top-to-bottom.
func VDPMapFillRect(planeBase uint16, attr uint16, x, y, w, h, inc uint16) {
	requireActivePlaneBase(planeBase)
	if w == 0 || h == 0 {
		return
	}
	wCells, hCells := planeMapDims(planeBase)
	if uint32(x)+uint32(w) > uint32(wCells) || uint32(y)+uint32(h) > uint32(hCells) {
		panic("internal/hal/md: VDPMapFillRect bounds out of range")
	}
	VDPRegWrite(15, VDPReg15AutoInc2)
	cur := attr
	for yy := uint16(0); yy < h; yy++ {
		addr := planeBase + ((y+yy)*wCells+x)*2
		reg.Write32(VDPControl, VRAMWriteCmd(addr))
		for xx := uint16(0); xx < w; xx++ {
			reg.Write16(VDPData, cur)
			cur += inc
		}
	}
}

// SetHScrollFull writes full-screen horizontal scroll offsets for Plane A and Plane B to HScroll VRAM.
func SetHScrollFull(planeA, planeB int16) {
	reg.Write32(VDPControl, VRAMWriteCmd(ActiveHScrollBase()))
	reg.Write16(VDPData, uint16(planeA))
	reg.Write16(VDPData, uint16(planeB))
}

// SetHScrollCell writes one 8-pixel cell-row HScroll entry (row 0..27) at hscrollBase + row*32.
func SetHScrollCell(row uint8, planeA, planeB int16) {
	if row >= ScreenCellRows {
		panic("internal/hal/md: HScroll cell row out of range")
	}
	addr := ActiveHScrollBase() + uint16(row)*32
	reg.Write32(VDPControl, VRAMWriteCmd(addr))
	reg.Write16(VDPData, uint16(planeA))
	reg.Write16(VDPData, uint16(planeB))
}

// WriteHScrollCells uploads all 28 cell-row HScroll entries (rows 0..27) to hscrollBase + row*32
// using VDP auto-increment 32 in two passes (Plane A then Plane B) before restoring auto-inc 2.
func WriteHScrollCells(entries *[ScreenCellRows][2]int16) {
	hsBase := ActiveHScrollBase()
	VDPRegWrite(15, 32)
	reg.Write32(VDPControl, VRAMWriteCmd(hsBase))
	for row := 0; row < ScreenCellRows; row++ {
		reg.Write16(VDPData, uint16(entries[row][0]))
	}
	reg.Write32(VDPControl, VRAMWriteCmd(hsBase+2))
	for row := 0; row < ScreenCellRows; row++ {
		reg.Write16(VDPData, uint16(entries[row][1]))
	}
	VDPRegWrite(15, VDPReg15AutoInc2)
}

const (
	dmaBankSize     uint32 = 0x20000
	dmaBankMask     uint32 = dmaBankSize - 1
	dmaFillMaxPol   uint32 = 131072
	scdWordRAMStart uint32 = 0x200000
	scdWordRAMEnd   uint32 = 0x240000
)

// dmaTriggerCmd lives in WRAM (.bss) so the final DMA trigger write to VDPControl
// originates from WRAM rather than cartridge ROM immediate data.
var dmaTriggerCmd uint16

func dmaCopySingleBankRaw(cd uint8, srcAddr uint32, dstByte uint16, wordCount uint16) {
	srcWord := srcAddr >> 1
	reg.Write32(VDPControl, (uint32(0x9300|(wordCount&0xFF))<<16)|uint32(0x9400|((wordCount>>8)&0xFF)))
	reg.Write32(VDPControl, (uint32(0x9500|(srcWord&0xFF))<<16)|uint32(0x9600|((srcWord>>8)&0xFF)))
	reg.Write16(VDPControl, 0x9700|uint16((srcWord>>16)&0x7F))

	cmd := VDPCommand(cd, dstByte)
	reg.Write16(VDPControl, uint16(cmd>>16))
	dmaTriggerCmd = uint16(cmd)
	reg.Write16(VDPControl, dmaTriggerCmd)
}

// dmaCopySingleBankSCD compensates for the real Sega CD gate array 1-word VDP DMA
// pipeline delay when sourcing from Word RAM ($200000..$23FFFF). Hardware DMA from
// Word RAM writes a latched garbage word to dstByte on cycle 0 and shifts every
// subsequent word by +1 cycle, so we DMA from srcAddr+2 for wordCount words (when
// wordCount > 1 and srcAddr+2+wordCount*2 stays strictly within the 128 KB bank)
// and manually write the first word from srcAddr to dstByte afterward. When the
// +2 compensation would reach or cross the 128 KB bank boundary ($220000/$240000),
// the boundary word is written directly via CPU so the VDP DMA counter never wraps.
func dmaCopySingleBankSCD(cd uint8, srcAddr uint32, dstByte uint16, wordCount uint16) {
	if srcAddr >= scdWordRAMStart && srcAddr < scdWordRAMEnd {
		wordsToBoundary := (dmaBankSize - (srcAddr & dmaBankMask)) >> 1
		if wordCount > 1 && uint32(wordCount) < wordsToBoundary {
			dmaCopySingleBankRaw(cd, srcAddr+2, dstByte, wordCount)
			reg.Write32(VDPControl, VDPCommand(cd&^0x20, dstByte))
			reg.Write16(VDPData, reg.Read16(srcAddr))
			return
		}
		if wordCount > 1 && wordsToBoundary > 1 {
			safeWords := uint16(wordsToBoundary - 1)
			dmaCopySingleBankRaw(cd, srcAddr+2, dstByte, safeWords)
			reg.Write32(VDPControl, VDPCommand(cd&^0x20, dstByte))
			reg.Write16(VDPData, reg.Read16(srcAddr))
			for i := safeWords; i < wordCount; i++ {
				reg.Write32(VDPControl, VDPCommand(cd&^0x20, dstByte+i*2))
				reg.Write16(VDPData, reg.Read16(srcAddr+uint32(i)*2))
			}
			return
		}
		reg.Write32(VDPControl, VDPCommand(cd&^0x20, dstByte))
		for i := uint16(0); i < wordCount; i++ {
			reg.Write16(VDPData, reg.Read16(srcAddr+uint32(i)*2))
		}
		return
	}
	dmaCopySingleBankRaw(cd, srcAddr, dstByte, wordCount)
}

func dmaCopySplitStride(cd uint8, srcAddr uint32, dstByte uint16, wordCount uint16, autoInc uint8) {
	VDPRegWrite(15, autoInc)
	remaining := wordCount
	curSrc := srcAddr
	curDst := dstByte
	for remaining > 0 {
		bytesToBoundary := dmaBankSize - (curSrc & dmaBankMask)
		wordsToBoundary := bytesToBoundary >> 1
		chunk := uint32(remaining)
		if chunk > wordsToBoundary {
			chunk = wordsToBoundary
		}
		// Ensure Word RAM's +2 byte (1 word) DMA compensation never reaches or crosses
		// the 128 KB bank boundary ($220000/$240000) by holding back the final word of
		// the bank for a direct 1-word CPU write on the next iteration.
		if curSrc >= scdWordRAMStart && curSrc < scdWordRAMEnd && chunk == wordsToBoundary && chunk > 1 {
			chunk--
		}
		dmaCopySingleBank(cd, curSrc, curDst, uint16(chunk))
		curSrc += chunk << 1
		curDst += uint16(chunk) * uint16(autoInc)
		remaining -= uint16(chunk)
	}
	if autoInc != VDPReg15AutoInc2 {
		VDPRegWrite(15, VDPReg15AutoInc2)
	}
}

func dmaCopySplit(cd uint8, srcAddr uint32, dstByte uint16, wordCount uint16) {
	dmaCopySplitStride(cd, srcAddr, dstByte, wordCount, VDPReg15AutoInc2)
}

// DMACopyVRAM performs 68000-to-VRAM DMA from even address srcAddr to dstVRAM,
// automatically splitting transfers that cross a 128 KB (0x20000) bank boundary.
func DMACopyVRAM(srcAddr uint32, dstVRAM uint16, wordCount uint16) {
	if wordCount == 0 {
		return
	}
	if (srcAddr & 1) != 0 {
		panic("internal/hal/md: DMACopyVRAM source address must be even")
	}
	if (dstVRAM & 1) != 0 {
		panic("internal/hal/md: DMACopyVRAM destination address must be even")
	}
	if uint32(dstVRAM)+uint32(wordCount)*2 > VRAMSize {
		panic("internal/hal/md: DMACopyVRAM exceeds 64 KB VRAM bounds")
	}
	dmaCopySplit(CDDMAVRAM, srcAddr, dstVRAM, wordCount)
}

// DMACopyVRAMStride performs 68000-to-VRAM DMA with a custom VDP Reg 15 auto-increment
// (e.g., 64 or 128 for vertical nametable column transfers) and restores Reg 15 to 2 afterward.
func DMACopyVRAMStride(srcAddr uint32, dstVRAM uint16, wordCount uint16, autoInc uint8) {
	if wordCount == 0 {
		return
	}
	if (srcAddr & 1) != 0 {
		panic("internal/hal/md: DMACopyVRAMStride source address must be even")
	}
	if (dstVRAM & 1) != 0 {
		panic("internal/hal/md: DMACopyVRAMStride destination address must be even")
	}
	if autoInc == 0 {
		panic("internal/hal/md: DMACopyVRAMStride autoInc must be non-zero")
	}
	if uint32(dstVRAM)+uint32(wordCount-1)*uint32(autoInc)+2 > VRAMSize {
		panic("internal/hal/md: DMACopyVRAMStride exceeds 64 KB VRAM bounds")
	}
	dmaCopySplitStride(CDDMAVRAM, srcAddr, dstVRAM, wordCount, autoInc)
}

// DMACopyTilesFromBytes uploads tileCount 8x8 4bpp tiles from data into VRAM starting at dstTile.
// It uses hardware 68k-to-VRAM DMA when data's backing address is even-aligned and falls back
// to word-assembled VDPData writes if data starts on an odd byte address.
func DMACopyTilesFromBytes(dstTile uint16, data []byte, tileCount uint16) {
	if tileCount == 0 {
		return
	}
	if dstTile == 0 || uint32(dstTile)+uint32(tileCount) > uint32(ActiveMaxTiles()) {
		panic("internal/hal/md: DMACopyTilesFromBytes tile range out of active VRAM budget")
	}
	needBytes := uint32(tileCount) * uint32(TileBytes)
	if uint32(len(data)) < needBytes {
		panic("internal/hal/md: DMACopyTilesFromBytes data slice shorter than tileCount*32")
	}
	srcAddr := uint32(uintptr(unsafe.Pointer(&data[0])))
	dstVRAM := dstTile * TileBytes
	if (srcAddr & 1) == 0 {
		DMACopyVRAM(srcAddr, dstVRAM, tileCount*16)
		return
	}
	VDPRegWrite(15, VDPReg15AutoInc2)
	reg.Write32(VDPControl, VRAMWriteCmd(dstVRAM))
	for i := uint32(0); i < needBytes; i += 2 {
		w := (uint16(data[i]) << 8) | uint16(data[i+1])
		reg.Write16(VDPData, w)
	}
}

// DMACopyCRAM performs 68000-to-CRAM DMA from even address srcAddr to color index dstCRAMIdx,
// automatically splitting transfers that cross a 128 KB (0x20000) bank boundary.
func DMACopyCRAM(srcAddr uint32, dstCRAMIdx uint8, wordCount uint16) {
	if wordCount == 0 {
		return
	}
	if (srcAddr & 1) != 0 {
		panic("internal/hal/md: DMACopyCRAM source address must be even")
	}
	if uint32(dstCRAMIdx) >= CRAMColors || uint32(dstCRAMIdx)+uint32(wordCount) > CRAMColors {
		panic("internal/hal/md: DMACopyCRAM exceeds 64-color CRAM bounds")
	}
	dmaCopySplit(CDDMACRAM, srcAddr, uint16(dstCRAMIdx)*2, wordCount)
}

// DMACopyVSRAM performs 68000-to-VSRAM DMA from even address srcAddr to VSRAM word index dstVSRAMIdx.
func DMACopyVSRAM(srcAddr uint32, dstVSRAMIdx uint8, wordCount uint16) {
	if wordCount == 0 {
		return
	}
	if (srcAddr & 1) != 0 {
		panic("internal/hal/md: DMACopyVSRAM source address must be even")
	}
	if uint32(dstVSRAMIdx)+uint32(wordCount) > VSRAMWords {
		panic("internal/hal/md: DMACopyVSRAM exceeds 40-word VSRAM bounds")
	}
	dmaCopySplit(CDDMAVSRAM, srcAddr, uint16(dstVSRAMIdx)*2, wordCount)
}

// DMACopySAT transfers count sprite entries (up to ActiveMaxSprites()) into active SAT VRAM via DMA.
// When count == 0, it writes 4 zero words (one offscreen terminator) to ActiveSATBase().
func DMACopySAT(entries *[MaxSprites]SATEntry, count uint8) {
	if count > ActiveMaxSprites() {
		panic("internal/hal/md: DMACopySAT count exceeds active sprite limit")
	}
	if count == 0 {
		VDPRegWrite(15, VDPReg15AutoInc2)
		reg.Write32(VDPControl, VRAMWriteCmd(ActiveSATBase()))
		reg.Write16(VDPData, 0)
		reg.Write16(VDPData, 0)
		reg.Write16(VDPData, 0)
		reg.Write16(VDPData, 0)
		return
	}
	if entries == nil {
		panic("internal/hal/md: DMACopySAT entries pointer is nil")
	}
	srcAddr := uint32(uintptr(unsafe.Pointer(&entries[0])))
	DMACopyVRAM(srcAddr, ActiveSATBase(), uint16(count)*4)
}

// DMACopyCRAMTable performs 68000-to-CRAM DMA from colors to CRAM color index dstCRAMIdx.
func DMACopyCRAMTable(dstCRAMIdx uint8, colors *uint16, wordCount uint16) {
	if wordCount == 0 {
		return
	}
	if colors == nil {
		panic("internal/hal/md: DMACopyCRAMTable colors pointer is nil")
	}
	DMACopyCRAM(uint32(uintptr(unsafe.Pointer(colors))), dstCRAMIdx, wordCount)
}

// DMACopyCRAMPalette uploads one 16-color BGR333 palette to CRAM via 68000-to-CRAM DMA.
func DMACopyCRAMPalette(pal uint8, colors *[ColorsPerPalette]uint16) {
	if pal >= CRAMPalettes {
		panic("internal/hal/md: palette index out of range")
	}
	if colors == nil {
		panic("internal/hal/md: DMACopyCRAMPalette colors pointer is nil")
	}
	DMACopyCRAMTable(pal*ColorsPerPalette, &colors[0], ColorsPerPalette)
}

// DMACopyHScrollTable uploads per-scanline HScroll offsets (224 entries x 4 bytes) to active HScroll VRAM via DMA.
func DMACopyHScrollTable(entries *[ScreenHeight][2]int16) {
	if entries == nil {
		panic("internal/hal/md: DMACopyHScrollTable entries pointer is nil")
	}
	DMACopyVRAM(uint32(uintptr(unsafe.Pointer(&entries[0]))), ActiveHScrollBase(), ScreenHeight*2)
}

// DMACopyVScrollColumns uploads all 20 2-tile-column vertical scroll pairs into VSRAM via DMA.
func DMACopyVScrollColumns(entries *[VScrollColumns][2]int16) {
	if entries == nil {
		panic("internal/hal/md: DMACopyVScrollColumns entries pointer is nil")
	}
	DMACopyVSRAM(uint32(uintptr(unsafe.Pointer(&entries[0]))), 0, VScrollColumns*2)
}

func waitDMAComplete(timeoutMsg string) {
	done := false
	for i := uint32(0); i < dmaFillMaxPol; i++ {
		if (reg.Read16(VDPControl) & VDPStatusDMABusy) == 0 {
			done = true
			break
		}
	}
	if !done {
		panic(timeoutMsg)
	}
}

// DMAFillVRAM fills byteCount bytes of VRAM starting at dstVRAM with fillByte
// and polls the VDP DMA busy bit until the fill completes.
func DMAFillVRAM(dstVRAM uint16, fillByte uint8, byteCount uint16) {
	if byteCount == 0 {
		return
	}
	if uint32(dstVRAM)+uint32(byteCount) > VRAMSize {
		panic("internal/hal/md: DMAFillVRAM exceeds 64 KB VRAM bounds")
	}
	fillLen := byteCount - 1
	if fillLen == 0 {
		fillLen = 1
	}

	VDPRegWrite(15, 1)
	VDPRegWrite(19, uint8(fillLen&0xFF))
	VDPRegWrite(20, uint8((fillLen>>8)&0xFF))
	VDPRegWrite(23, 0x80)

	cmd := VDPCommand(CDDMAVRAM, dstVRAM)
	reg.Write16(VDPControl, uint16(cmd>>16))
	dmaTriggerCmd = uint16(cmd)
	reg.Write16(VDPControl, dmaTriggerCmd)

	word := (uint16(fillByte) << 8) | uint16(fillByte)
	reg.Write16(VDPData, word)

	waitDMAComplete("internal/hal/md: DMAFillVRAM busy bit timeout")
	VDPRegWrite(15, VDPReg15AutoInc2)
}

// DMACopyVRAMToVRAM performs hardware VRAM-to-VRAM copy DMA of byteCount bytes from srcVRAM to dstVRAM
// and polls the VDP DMA busy bit until completion.
func DMACopyVRAMToVRAM(srcVRAM, dstVRAM, byteCount uint16) {
	if byteCount == 0 {
		return
	}
	if uint32(srcVRAM)+uint32(byteCount) > VRAMSize {
		panic("internal/hal/md: DMACopyVRAMToVRAM source exceeds 64 KB VRAM bounds")
	}
	if uint32(dstVRAM)+uint32(byteCount) > VRAMSize {
		panic("internal/hal/md: DMACopyVRAMToVRAM destination exceeds 64 KB VRAM bounds")
	}
	VDPRegWrite(15, 1)
	VDPRegWrite(19, uint8(byteCount&0xFF))
	VDPRegWrite(20, uint8(byteCount>>8))
	VDPRegWrite(21, uint8(srcVRAM&0xFF))
	VDPRegWrite(22, uint8(srcVRAM>>8))
	VDPRegWrite(23, 0xC0)

	cmd := VDPCommand(CDDMACopy, dstVRAM)
	reg.Write16(VDPControl, uint16(cmd>>16))
	dmaTriggerCmd = uint16(cmd)
	reg.Write16(VDPControl, dmaTriggerCmd)

	waitDMAComplete("internal/hal/md: DMACopyVRAMToVRAM busy bit timeout")
	VDPRegWrite(15, VDPReg15AutoInc2)
}

// WriteHScrollTable uploads per-scanline HScroll offsets (224 entries x 4 bytes) to HScroll VRAM.
func WriteHScrollTable(entries *[ScreenHeight][2]int16) {
	VDPRegWrite(15, VDPReg15AutoInc2)
	reg.Write32(VDPControl, VRAMWriteCmd(ActiveHScrollBase()))
	for y := 0; y < ScreenHeight; y++ {
		reg.Write16(VDPData, uint16(entries[y][0]))
		reg.Write16(VDPData, uint16(entries[y][1]))
	}
}

// SetVScrollFull writes full-screen vertical scroll offsets for Plane A and Plane B to VSRAM.
func SetVScrollFull(planeA, planeB int16) {
	reg.Write32(VDPControl, VSRAMWriteCmd(0x0000))
	reg.Write16(VDPData, uint16(planeA))
	reg.Write16(VDPData, uint16(planeB))
}

// SetVScrollColumn writes one 2-tile-column vertical scroll pair (col 0..19) into VSRAM.
func SetVScrollColumn(col uint8, planeA, planeB int16) {
	if col >= VScrollColumns {
		panic("internal/hal/md: VScroll column index out of range")
	}
	reg.Write32(VDPControl, VSRAMWriteCmd(uint16(col)*4))
	reg.Write16(VDPData, uint16(planeA))
	reg.Write16(VDPData, uint16(planeB))
}

// WriteVScrollColumns writes all 20 2-tile-column vertical scroll pairs into VSRAM.
func WriteVScrollColumns(entries *[VScrollColumns][2]int16) {
	VDPRegWrite(15, VDPReg15AutoInc2)
	reg.Write32(VDPControl, VSRAMWriteCmd(0x0000))
	for col := 0; col < VScrollColumns; col++ {
		reg.Write16(VDPData, uint16(entries[col][0]))
		reg.Write16(VDPData, uint16(entries[col][1]))
	}
}

// SetWindow configures the VDP Window plane boundaries (Reg 17 and Reg 18).
func SetWindow(right bool, xCells uint8, down bool, yCells uint8) {
	if xCells > 20 {
		xCells = 20
	}
	if yCells > 28 {
		yCells = 28
	}
	reg17 := xCells & 0x1F
	if right {
		reg17 |= 0x80
	}
	reg18 := yCells & 0x1F
	if down {
		reg18 |= 0x80
	}
	VDPRegWrite(17, reg17)
	VDPRegWrite(18, reg18)
}

// UploadSAT writes count sprite entries (up to 80) into active SAT VRAM.
// When count == 0, writes one offscreen terminator entry at slot 0.
func UploadSAT(entries *[MaxSprites]SATEntry, count uint8) {
	if count > MaxSprites {
		panic("internal/hal/md: SAT count exceeds 80 sprites")
	}
	reg.Write32(VDPControl, VRAMWriteCmd(ActiveSATBase()))
	if count == 0 {
		reg.Write16(VDPData, 0)
		reg.Write16(VDPData, 0)
		reg.Write16(VDPData, 0)
		reg.Write16(VDPData, 0)
		return
	}
	for i := uint8(0); i < count; i++ {
		e := &entries[i]
		reg.Write16(VDPData, e.Y)
		reg.Write16(VDPData, e.SizeLink)
		reg.Write16(VDPData, e.Attr)
		reg.Write16(VDPData, e.X)
	}
}

// VDPFadeColorStep advances one BGR333 color toward target by one hardware step (+/- 2 per channel),
// advancing each 3-bit RGB channel independently toward target.
func VDPFadeColorStep(cur, target uint16) (uint16, bool) {
	cR := cur & 0x00E
	nR := target & 0x00E
	cG := cur & 0x0E0
	nG := target & 0x0E0
	cB := cur & 0xE00
	nB := target & 0xE00
	changed := false
	if cR != nR {
		if cR < nR {
			cur += 0x002
		} else {
			cur -= 0x002
		}
		changed = true
	}
	if cG != nG {
		if cG < nG {
			cur += 0x020
		} else {
			cur -= 0x020
		}
		changed = true
	}
	if cB != nB {
		if cB < nB {
			cur += 0x200
		} else {
			cur -= 0x200
		}
		changed = true
	}
	return cur & 0x0EEE, changed
}

// VDPFadeStepCalc advances all 64 BGR333 entries in cur one step toward target,
// returning true if any color changed.
func VDPFadeStepCalc(cur, target *[CRAMColors]uint16) bool {
	changed := false
	for i := 0; i < CRAMColors; i++ {
		next, c := VDPFadeColorStep(cur[i], target[i])
		cur[i] = next
		if c {
			changed = true
		}
	}
	return changed
}

// VDPFadeInterpolate computes a step/totalSteps BGR333 color interpolation between src and dst
// (for example, 16-step palette transitions with step in 0..15 or 0..16).
func VDPFadeInterpolate(src, dst uint16, step, totalSteps uint8) uint16 {
	if totalSteps == 0 || step >= totalSteps {
		return dst & 0x0EEE
	}
	if step == 0 {
		return src & 0x0EEE
	}
	sr := int16((src >> 1) & 0x07)
	sg := int16((src >> 5) & 0x07)
	sb := int16((src >> 9) & 0x07)
	dr := int16((dst >> 1) & 0x07)
	dg := int16((dst >> 5) & 0x07)
	db := int16((dst >> 9) & 0x07)
	s := int16(step)
	t := int16(totalSteps)
	r := uint8(sr + ((dr-sr)*s)/t)
	g := uint8(sg + ((dg-sg)*s)/t)
	b := uint8(sb + ((db-sb)*s)/t)
	return PackBGR333(r, g, b)
}

// VDPFadeState tracks multi-frame BGR333 CRAM palette transitions.
type VDPFadeState struct {
	Current [CRAMColors]uint16
	Target  [CRAMColors]uint16
	Status  uint8
	Speed   uint8
	Count   uint8
}

// Start begins a palette fade from src (if non-nil; otherwise keeps Current) to dst at frame divider speed.
func (f *VDPFadeState) Start(src, dst *[CRAMColors]uint16, speed uint8) {
	if src != nil {
		f.Current = *src
	}
	if dst != nil {
		f.Target = *dst
	}
	f.Status = FadeInProgress
	f.Speed = speed
	f.Count = 0
}

// Step advances the fade state by one frame and returns FadeNone, FadeInProgress, or FadeLastFrame.
func (f *VDPFadeState) Step() uint8 {
	if f.Status != FadeInProgress {
		return FadeNone
	}
	f.Count++
	if f.Count >= f.Speed {
		f.Count = 0
		if !VDPFadeStepCalc(&f.Current, &f.Target) {
			f.Status = FadeLastFrame
			return FadeLastFrame
		}
	}
	return FadeInProgress
}

// FlushCRAM writes the current fade palette directly to hardware CRAM when fading is active
// and clears FadeLastFrame to FadeNone.
func (f *VDPFadeState) FlushCRAM() {
	if f.Status == FadeNone {
		return
	}
	VDPRegWrite(15, VDPReg15AutoInc2)
	reg.Write32(VDPControl, CRAMWriteCmd(0x0000))
	for i := 0; i < CRAMColors; i++ {
		reg.Write16(VDPData, f.Current[i]&0x0EEE)
	}
	if f.Status == FadeLastFrame {
		f.Status = FadeNone
	}
}

// VDPFade performs a blocking or asynchronous 64-color BGR333 palette fade.
func (f *VDPFadeState) VDPFade(src, dst *[CRAMColors]uint16, speed uint8, async bool) {
	if src != nil {
		f.Current = *src
		VDPRegWrite(15, VDPReg15AutoInc2)
		reg.Write32(VDPControl, CRAMWriteCmd(0x0000))
		for i := 0; i < CRAMColors; i++ {
			reg.Write16(VDPData, f.Current[i]&0x0EEE)
		}
	}
	f.Start(nil, dst, speed)
	if !async {
		for f.Step() != FadeNone {
			WaitVBlank()
			f.FlushCRAM()
		}
	}
}

// ReadVDPStatus reads the 16-bit VDP status register from VDPControl (0xC00004).
func ReadVDPStatus() uint16 {
	return reg.Read16(VDPControl)
}

// VDPFIFOEmpty reports whether the VDP write FIFO is currently empty.
func VDPFIFOEmpty() bool {
	return (ReadVDPStatus() & VDPStatusFIFOEmpty) != 0
}

// VDPFIFOFull reports whether the VDP write FIFO is currently full.
func VDPFIFOFull() bool {
	return (ReadVDPStatus() & VDPStatusFIFOFull) != 0
}

// VDPSpriteOverflow reports whether the VDP sprite limit per scanline was exceeded.
func VDPSpriteOverflow() bool {
	return (ReadVDPStatus() & VDPStatusSpriteOverflow) != 0
}

// VDPSpriteCollision reports whether non-transparent sprite pixels collided.
func VDPSpriteCollision() bool {
	return (ReadVDPStatus() & VDPStatusSpriteCollision) != 0
}

// VDPInVBlank reports whether the VDP is currently in vertical blanking.
func VDPInVBlank() bool {
	return (ReadVDPStatus() & VDPStatusVBlank) != 0
}

// VDPInHBlank reports whether the VDP is currently in horizontal blanking.
func VDPInHBlank() bool {
	return (ReadVDPStatus() & VDPStatusHBlank) != 0
}

// ReadHVCounter reads the 16-bit VDP HV counter from VDPHVCounter (0xC00008).
func ReadHVCounter() uint16 {
	return reg.Read16(VDPHVCounter)
}

// ReadVCounter returns the vertical scanline counter (upper byte of HV counter).
func ReadVCounter() uint8 {
	return uint8(ReadHVCounter() >> 8)
}

// ReadHCounter returns the horizontal beam counter (lower byte of HV counter).
func ReadHCounter() uint8 {
	return uint8(ReadHVCounter() & 0xFF)
}

// ReadIOVersion reads the Mega Drive hardware version and region register (0xA10001).
// Bit 7: 0=Domestic (Japan), 1=Overseas (USA/Europe). Bit 6: 0=NTSC (60Hz), 1=PAL (50Hz).
func ReadIOVersion() uint8 {
	return reg.Read8(IOVersion)
}

// WaitVBlank waits until the next vertical blank interrupt via the HAL reg intrinsic.
func WaitVBlank() {
	reg.WaitVBlank()
}
