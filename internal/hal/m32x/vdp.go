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

package m32x

import "github.com/danicat/chibiten/internal/hal/reg"

// ActiveFramebufferDesc returns the uncached SH-2 draw and overwrite image
// framebuffer descriptors (128 KB each).
func ActiveFramebufferDesc() FramebufferDesc {
	return FramebufferDesc{
		DrawBase:      SH2FBUncachedBase,
		OverwriteBase: SH2FBOverwriteBase,
		SizeBytes:     SH2FBSize,
	}
}

// SetVDPMode writes the SH-2 32X VDP Bitmap Mode Register (0x20004100),
// setting bitmap mode (bits 1..0) and the PRI priority bit (bit 7).
func SetVDPMode(mode BitmapMode, priority bool) {
	v := uint16(mode) & VDPModeMask
	if priority {
		v |= VDPModePriority
	}
	reg.Write16(SH2VDPMode, v)
}

// VDPMode reads the SH-2 32X VDP Bitmap Mode Register (0x20004100).
func VDPMode() uint16 {
	return reg.Read16(SH2VDPMode)
}

// SetScreenShift writes the SH-2 32X VDP Screen Shift Register (0x20004102).
// When shift is true, Packed 8-bit display shifts left by 1 pixel.
func SetScreenShift(shift bool) {
	var v uint16
	if shift {
		v = VDPScreenShift
	}
	reg.Write16(SH2VDPScreen, v)
}

// VDPStatus reads the SH-2 32X Frame Buffer Control Register (0x2000410A).
func VDPStatus() uint16 {
	return reg.Read16(SH2VDPFBSelect)
}

// InVBlank reports whether the 32X VDP is currently in vertical blank (VBLK bit 15).
func InVBlank() bool {
	return (reg.Read16(SH2VDPFBSelect) & VDPStatusVBlank) != 0
}

// InHBlank reports whether the 32X VDP is currently in horizontal blank (HBLK bit 14).
func InHBlank() bool {
	return (reg.Read16(SH2VDPFBSelect) & VDPStatusHBlank) != 0
}

// PaletteAccessible reports whether 32X CRAM writes are permitted (PEN bit 13).
func PaletteAccessible() bool {
	return (reg.Read16(SH2VDPFBSelect) & VDPStatusPEN) != 0
}

// WaitVBlank polls VBLK (0x2000410A bit 15) until vertical blank begins.
func WaitVBlank() {
	for (reg.Read16(SH2VDPFBSelect) & VDPStatusVBlank) == 0 {
	}
}

// WaitNotVBlank polls VBLK (0x2000410A bit 15) until active display resumes.
func WaitNotVBlank() {
	for (reg.Read16(SH2VDPFBSelect) & VDPStatusVBlank) != 0 {
	}
}

// WaitHBlank polls HBLK (0x2000410A bit 14) until horizontal blank begins.
func WaitHBlank() {
	for (reg.Read16(SH2VDPFBSelect) & VDPStatusHBlank) == 0 {
	}
}

// WaitAutoFill polls FEN (0x2000410A bit 1) until any in-flight hardware
// Auto-Fill operation completes.
func WaitAutoFill() {
	for (reg.Read16(SH2VDPFBSelect) & VDPStatusFEN) != 0 {
	}
}

// FrameSelect returns the currently displayed framebuffer index (0 or 1).
func FrameSelect() uint8 {
	return uint8(reg.Read16(SH2VDPFBSelect) & VDPStatusFS)
}

// RequestFlip toggles the FS bit (0x2000410A bit 0) and returns the newly
// requested framebuffer index (0 or 1) without blocking for VBlank latch.
func RequestFlip() uint8 {
	next := (reg.Read16(SH2VDPFBSelect) ^ VDPStatusFS) & VDPStatusFS
	reg.Write16(SH2VDPFBSelect, next)
	return uint8(next)
}

// FlipFramebuffer toggles FS (0x2000410A bit 0) and waits until the 32X VDP
// latches the new display buffer on VBlank.
func FlipFramebuffer() error {
	want := uint16(RequestFlip())
	for (reg.Read16(SH2VDPFBSelect) & VDPStatusFS) != want {
	}
	return nil
}

// SetOverlayMode applies bitmap mode, priority, screen shift, and requested
// framebuffer page to the 32X VDP registers.
func SetOverlayMode(state VDPState) error {
	if state.Mode > BitmapRLE {
		return ErrInvalidBitmapMode
	}
	SetVDPMode(state.Mode, state.Priority)
	SetScreenShift(state.Shift)
	fs := uint16(state.FrameSelect) & VDPStatusFS
	reg.Write16(SH2VDPFBSelect, fs)
	return nil
}

// SetCRAMEntry writes a single 16-bit BGR555 color entry to 32X CRAM
// (0x20004200 + index*2). Callers must invoke during VBlank/HBlank or when PEN=1.
func SetCRAMEntry(index uint8, bgr555 uint16) {
	reg.Write16(SH2CRAMBase+uint32(index)*2, bgr555)
}

// ReadCRAMEntry reads a single 16-bit BGR555 color entry from 32X CRAM.
func ReadCRAMEntry(index uint8) uint16 {
	return reg.Read16(SH2CRAMBase + uint32(index)*2)
}

// WriteCRAM writes a contiguous slice of 16-bit BGR555 colors into 32X CRAM
// starting at startIndex, clamping cleanly at entry 255.
func WriteCRAM(startIndex uint8, entries []uint16) {
	idx := int(startIndex)
	for i := 0; i < len(entries) && idx < SH2CRAMColors; i++ {
		reg.Write16(SH2CRAMBase+uint32(idx)*2, entries[i])
		idx++
	}
}

// AutoFillRaw triggers one raw 32X hardware Auto-Fill operation writing
// (lenMinus1 + 1) 16-bit words of fillWord starting at startWord inside the
// active draw framebuffer, then waits for FEN to clear.
// Note: on 32X hardware, Auto-Fill wraps within a 256-word DRAM row.
func AutoFillRaw(startWord uint16, lenMinus1 uint8, fillWord uint16) {
	WaitAutoFill()
	reg.Write16(SH2VDPFillLen, uint16(lenMinus1))
	reg.Write16(SH2VDPFillAddr, startWord)
	reg.Write16(SH2VDPFillData, fillWord)
	WaitAutoFill()
}

// AutoFill fills countWords consecutive 16-bit words starting at startWord in
// the active draw framebuffer using 32X hardware Auto-Fill. It automatically
// splits transfers at 256-word DRAM row boundaries so hardware address wrapping
// never corrupts adjacent rows.
func AutoFill(startWord uint16, countWords uint32, fillWord uint16) {
	addr := uint32(startWord)
	rem := countWords
	for rem > 0 && addr < (SH2FBSize/2) {
		rowSpace := uint32(256) - (addr & 0xFF)
		chunk := rem
		if chunk > rowSpace {
			chunk = rowSpace
		}
		if addr+chunk > (SH2FBSize / 2) {
			chunk = (SH2FBSize / 2) - addr
		}
		if chunk == 0 {
			break
		}
		AutoFillRaw(uint16(addr), uint8(chunk-1), fillWord)
		addr += chunk
		rem -= chunk
	}
}

// SetLineTableEntry writes the 16-bit word offset for scanline y (0..255) into
// the active draw framebuffer's Line Table (0x24000000 + y*2).
func SetLineTableEntry(line uint8, wordOffset uint16) {
	reg.Write16(SH2FBUncachedBase+uint32(line)*2, wordOffset)
}

// SetLinearLineTable populates lines consecutive Line Table entries starting at
// scanline 0 with word offsets startWord, startWord+strideWords, ....
func SetLinearLineTable(lines int, startWord, strideWords uint16) {
	if lines > SH2LineTableEntries {
		lines = SH2LineTableEntries
	}
	off := startWord
	for y := 0; y < lines; y++ {
		reg.Write16(SH2FBUncachedBase+uint32(y)*2, off)
		off += strideWords
	}
}

// FramebufferAddr returns the uncached SH-2 address inside the active draw
// framebuffer (0x24000000 + byteOffset).
func FramebufferAddr(byteOffset uint32) uint32 {
	return SH2FBUncachedBase + (byteOffset & (SH2FBSize - 1))
}

// OverwriteAddr returns the uncached SH-2 address inside the active Overwrite
// Image window (0x24020000 + byteOffset), where zero bytes are not written.
func OverwriteAddr(byteOffset uint32) uint32 {
	return SH2FBOverwriteBase + (byteOffset & (SH2FBSize - 1))
}

// WriteFB8 writes one byte to the active draw framebuffer.
func WriteFB8(byteOffset uint32, val uint8) {
	reg.Write8(FramebufferAddr(byteOffset), val)
}

// WriteFB16 writes one 16-bit word to the active draw framebuffer.
func WriteFB16(byteOffset uint32, val uint16) {
	reg.Write16(FramebufferAddr(byteOffset), val)
}

// WriteFB32 writes one 32-bit longword to the active draw framebuffer.
func WriteFB32(byteOffset uint32, val uint32) {
	reg.Write32(FramebufferAddr(byteOffset), val)
}

// ReadFB8 reads one byte from the active draw framebuffer.
func ReadFB8(byteOffset uint32) uint8 {
	return reg.Read8(FramebufferAddr(byteOffset))
}

// ReadFB16 reads one 16-bit word from the active draw framebuffer.
func ReadFB16(byteOffset uint32) uint16 {
	return reg.Read16(FramebufferAddr(byteOffset))
}

// WriteOverwrite8 writes one byte through the Overwrite Image window
// (0x24020000), leaving DRAM unchanged when val == 0x00.
func WriteOverwrite8(byteOffset uint32, val uint8) {
	reg.Write8(OverwriteAddr(byteOffset), val)
}

// WriteOverwrite16 writes one 16-bit word through the Overwrite Image window
// (0x24020000), skipping any zero byte in hardware.
func WriteOverwrite16(byteOffset uint32, val uint16) {
	reg.Write16(OverwriteAddr(byteOffset), val)
}

// WriteOverwrite32 writes one 32-bit longword through the Overwrite Image window
// (0x24020000), skipping any zero byte in hardware.
func WriteOverwrite32(byteOffset uint32, val uint32) {
	reg.Write32(OverwriteAddr(byteOffset), val)
}
