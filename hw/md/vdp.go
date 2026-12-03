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

import halmd "github.com/danicat/chibiten/internal/hal/md"

// SATEntry is a raw 8-byte Mega Drive VDP Sprite Attribute Table entry.
type SATEntry = halmd.SATEntry

// HBlankSplit describes a scanline-timed raster split executed in the HBlank ISR.
type HBlankSplit = halmd.HBlankSplit

// VDP and display constants.
const (
	VDPData          = halmd.VDPData
	VDPControl       = halmd.VDPControl
	VDPHVCounter     = halmd.VDPHVCounter
	ScreenWidth      = halmd.ScreenWidth
	ScreenHeight     = halmd.ScreenHeight
	ScreenCellRows   = halmd.ScreenCellRows
	VScrollColumns   = halmd.VScrollColumns
	CRAMColors       = halmd.CRAMColors
	ColorsPerPalette = halmd.ColorsPerPalette
	MaxSprites       = halmd.MaxSprites
	MaxVRAMTiles     = halmd.MaxVRAMTiles
)

// InitVDP initializes the Mega Drive VDP registers to Chibiten's default H40 layout.
func InitVDP() { halmd.InitVDP() }

// VDPRegWrite writes val directly to VDP register regNum (0..23).
func VDPRegWrite(regNum, val uint8) { halmd.VDPRegWrite(regNum, val) }

// ReadVDPStatus reads the 16-bit VDP status register.
func ReadVDPStatus() uint16 { return halmd.ReadVDPStatus() }

// ReadHVCounter reads the 16-bit VDP HV beam counter (high byte = V, low byte = H).
func ReadHVCounter() uint16 { return halmd.ReadHVCounter() }

// ReadVCounter returns the current vertical scanline counter.
func ReadVCounter() uint8 { return halmd.ReadVCounter() }

// ReadHCounter returns the current horizontal beam counter.
func ReadHCounter() uint8 { return halmd.ReadHCounter() }

// VDPInVBlank reports whether the VDP is currently in vertical blanking.
func VDPInVBlank() bool { return halmd.VDPInVBlank() }

// VDPInHBlank reports whether the VDP is currently in horizontal blanking.
func VDPInHBlank() bool { return halmd.VDPInHBlank() }

// VDPFIFOFull reports whether the VDP write FIFO is full.
func VDPFIFOFull() bool { return halmd.VDPFIFOFull() }

// VDPFIFOEmpty reports whether the VDP write FIFO is empty.
func VDPFIFOEmpty() bool { return halmd.VDPFIFOEmpty() }

// WaitVBlank busy-waits until the next vertical blanking interval.
func WaitVBlank() { halmd.WaitVBlank() }

// SetDisplayEnabled toggles VDP display output (register 1 bit 6).
func SetDisplayEnabled(on bool) { halmd.SetDisplayEnabled(on) }

// SetDisplayMode configures H32/H40 width and interlace mode 2.
func SetDisplayMode(h32, interlace2 bool) { halmd.SetDisplayMode(h32, interlace2) }

// VDPSetHighlightShadow toggles Mega Drive VDP highlight/shadow mode (register 12 bit 3).
func VDPSetHighlightShadow(enabled bool) { halmd.VDPSetHighlightShadow(enabled) }

// SetBackdrop selects the VDP backdrop palette line (0..3) and color index (0..15).
func SetBackdrop(pal, idx uint8) { halmd.SetBackdrop(pal, idx) }

// SetPlaneSize sets VDP register 16 nametable dimensions.
func SetPlaneSize(reg16 uint8) { halmd.SetPlaneSize(reg16) }

// SetVRAMLayout reconfigures Plane A, Plane B, Window, SAT, and HScroll VRAM base addresses.
func SetVRAMLayout(planeA, planeB, planeW, sat, hscroll uint16) {
	halmd.SetVRAMLayout(planeA, planeB, planeW, sat, hscroll)
}

// PackBGR333 packs 3-bit RGB components (0..7 each) into a 16-bit Mega Drive CRAM word.
func PackBGR333(r, g, b uint8) uint16 { return halmd.PackBGR333(r, g, b) }

// SetCRAMColor writes a raw BGR333 word to palette pal (0..3), entry idx (0..15).
func SetCRAMColor(pal, idx uint8, bgr333 uint16) { halmd.SetCRAMColor(pal, idx, bgr333) }

// PackCell encodes a 16-bit VDP nametable or sprite attribute word.
func PackCell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) uint16 {
	return halmd.PackCell(tileIdx, pal, hFlip, vFlip, prio)
}

// SetPlaneCell writes a packed 16-bit cell word directly to planeBase at tile (x, y).
func SetPlaneCell(planeBase uint16, x, y uint8, cell uint16) {
	halmd.SetPlaneCell(planeBase, x, y, cell)
}

// SetWindow configures VDP Window plane split registers 17 and 18.
func SetWindow(right bool, xCells uint8, down bool, yCells uint8) {
	halmd.SetWindow(right, xCells, down, yCells)
}

// UploadTile writes one 32-byte 4bpp tile directly to VRAM tile index tileIdx.
func UploadTile(tileIdx uint16, data *[32]byte) { halmd.UploadTile(tileIdx, data) }

// UploadSAT writes count raw SAT entries to VDP Sprite Attribute Table VRAM.
func UploadSAT(entries *[MaxSprites]SATEntry, count uint8) { halmd.UploadSAT(entries, count) }

// DMACopyVRAM performs a 68K-to-VRAM DMA transfer of wordCount 16-bit words.
func DMACopyVRAM(srcAddr uint32, dstVRAM uint16, wordCount uint16) {
	halmd.DMACopyVRAM(srcAddr, dstVRAM, wordCount)
}

// DMACopyCRAM performs a 68K-to-CRAM DMA transfer of wordCount 16-bit words.
func DMACopyCRAM(srcAddr uint32, dstCRAMIdx uint8, wordCount uint16) {
	halmd.DMACopyCRAM(srcAddr, dstCRAMIdx, wordCount)
}

// DMACopyVSRAM performs a 68K-to-VSRAM DMA transfer of wordCount 16-bit words.
func DMACopyVSRAM(srcAddr uint32, dstVSRAMIdx uint8, wordCount uint16) {
	halmd.DMACopyVSRAM(srcAddr, dstVSRAMIdx, wordCount)
}

// DMAFillVRAM fills byteCount bytes of VRAM starting at dstVRAM with fillByte.
func DMAFillVRAM(dstVRAM uint16, fillByte uint8, byteCount uint16) {
	halmd.DMAFillVRAM(dstVRAM, fillByte, byteCount)
}

// DMACopyVRAMToVRAM copies byteCount bytes within VRAM from srcVRAM to dstVRAM.
func DMACopyVRAMToVRAM(srcVRAM, dstVRAM, byteCount uint16) {
	halmd.DMACopyVRAMToVRAM(srcVRAM, dstVRAM, byteCount)
}

// VDPSetScrollMode configures VDP register 11 horizontal and vertical scroll modes.
func VDPSetScrollMode(hmode, vmode uint8) { halmd.VDPSetScrollMode(hmode, vmode) }

// SetHScrollFull writes full-screen horizontal scroll offsets for Plane A and Plane B.
func SetHScrollFull(planeA, planeB int16) { halmd.SetHScrollFull(planeA, planeB) }

// WriteHScrollCells uploads a per-8px-row horizontal scroll table to VRAM.
func WriteHScrollCells(entries *[ScreenCellRows][2]int16) { halmd.WriteHScrollCells(entries) }

// WriteHScrollTable uploads a full per-scanline horizontal scroll table to VRAM.
func WriteHScrollTable(entries *[ScreenHeight][2]int16) { halmd.WriteHScrollTable(entries) }

// SetVScrollFull writes full-screen vertical scroll offsets for Plane A and Plane B.
func SetVScrollFull(planeA, planeB int16) { halmd.SetVScrollFull(planeA, planeB) }

// WriteVScrollColumns uploads a per-2-cell-column vertical scroll table to VSRAM.
func WriteVScrollColumns(entries *[VScrollColumns][2]int16) { halmd.WriteVScrollColumns(entries) }

// EnableHInt enables VDP horizontal blanking interrupts every everyNLines scanlines.
func EnableHInt(everyNLines uint8) { halmd.EnableHInt(everyNLines) }

// DisableHInt disables VDP horizontal blanking interrupts.
func DisableHInt() { halmd.DisableHInt() }

// SetHBlankCallback registers a raw scanline callback invoked from the HBlank ISR.
func SetHBlankCallback(everyNLines uint8, fn func(line uint8)) {
	halmd.SetHBlankCallback(everyNLines, fn)
}

// SetHBlankSplits installs a table of hardware HBlank splits and palettes for the frame.
func SetHBlankSplits(splits []HBlankSplit, palettes [][16]uint16) {
	halmd.SetHBlankSplits(splits, palettes)
}

// ClearHBlankSplits clears all staged raw HBlank splits.
func ClearHBlankSplits() { halmd.ClearHBlankSplits() }
