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

package hw32x

import "github.com/danicat/chibiten/internal/hal/m32x"

// Sega 32X 68000-side, SH-2-side, VDP, CRAM, and Framebuffer register constants.
const (
	RegAdapterCtrl = m32x.RegAdapterCtrl
	RegIntCtrl     = m32x.RegIntCtrl
	RegBankSet     = m32x.RegBankSet
	RegDREQCtrl    = m32x.RegDREQCtrl
	RegDREQSrcH    = m32x.RegDREQSrcH
	RegDREQSrcL    = m32x.RegDREQSrcL
	RegDREQLen     = m32x.RegDREQLen
	RegDREQFIFO    = m32x.RegDREQFIFO

	RegCOMM0 = m32x.RegCOMM0
	RegCOMM1 = m32x.RegCOMM1
	RegCOMM2 = m32x.RegCOMM2
	RegCOMM3 = m32x.RegCOMM3
	RegCOMM4 = m32x.RegCOMM4
	RegCOMM5 = m32x.RegCOMM5
	RegCOMM6 = m32x.RegCOMM6
	RegCOMM7 = m32x.RegCOMM7

	RegPWMCtrl  = m32x.RegPWMCtrl
	RegPWMCycle = m32x.RegPWMCycle
	RegPWML     = m32x.RegPWML
	RegPWMR     = m32x.RegPWMR
	RegPWMMono  = m32x.RegPWMMono

	RegVDPMode     = m32x.RegVDPMode
	RegVDPScreen   = m32x.RegVDPScreen
	RegVDPFillLen  = m32x.RegVDPFillLen
	RegVDPFillAddr = m32x.RegVDPFillAddr
	RegVDPFillData = m32x.RegVDPFillData
	RegVDPFBSelect = m32x.RegVDPFBSelect

	SH2IOBase      = m32x.SH2IOBase
	SH2IntCtrl     = m32x.SH2IntCtrl
	SH2COMM0       = m32x.SH2COMM0
	SH2PWMCtrl     = m32x.SH2PWMCtrl
	SH2VDPBase     = m32x.SH2VDPBase
	SH2VDPMode     = m32x.SH2VDPMode
	SH2VDPScreen   = m32x.SH2VDPScreen
	SH2VDPFillLen  = m32x.SH2VDPFillLen
	SH2VDPFillAddr = m32x.SH2VDPFillAddr
	SH2VDPFillData = m32x.SH2VDPFillData
	SH2VDPFBSelect = m32x.SH2VDPFBSelect
	SH2CRAMBase    = m32x.SH2CRAMBase
	SH2CRAMSize    = m32x.SH2CRAMSize
	SH2CRAMColors  = m32x.SH2CRAMColors

	SH2ClockHz          = m32x.SH2ClockHz
	SH2ROMCachedBase    = m32x.SH2ROMCachedBase
	SH2ROMUncachedBase  = m32x.SH2ROMUncachedBase
	SH2ROMSize          = m32x.SH2ROMSize
	SH2FBCachedBase     = m32x.SH2FBCachedBase
	SH2FBUncachedBase   = m32x.SH2FBUncachedBase
	SH2FBOverwriteDelta = m32x.SH2FBOverwriteDelta
	SH2FBOverwriteBase  = m32x.SH2FBOverwriteBase
	SH2FBSize           = m32x.SH2FBSize
	SH2LineTableEntries = m32x.SH2LineTableEntries
	SH2LineTableBytes   = m32x.SH2LineTableBytes
	SH2LineTableWords   = m32x.SH2LineTableWords
	SH2SDRAMCachedBase  = m32x.SH2SDRAMCachedBase
	SH2SDRAMUncachedBase = m32x.SH2SDRAMUncachedBase
	SH2SDRAMSize        = m32x.SH2SDRAMSize
	SH2CachePurgeBase   = m32x.SH2CachePurgeBase
	SH2DataArrayBase    = m32x.SH2DataArrayBase
	SH2DataArraySize    = m32x.SH2DataArraySize
	SH2CacheLineBytes   = m32x.SH2CacheLineBytes

	CtrlADEN = m32x.CtrlADEN
	CtrlRES  = m32x.CtrlRES
	CtrlFM   = m32x.CtrlFM

	VDPModeMask      = m32x.VDPModeMask
	VDPMode240Line   = m32x.VDPMode240Line
	VDPModePriority  = m32x.VDPModePriority
	VDPModeNTSC      = m32x.VDPModeNTSC
	VDPScreenShift   = m32x.VDPScreenShift
	VDPStatusFS      = m32x.VDPStatusFS
	VDPStatusFEN     = m32x.VDPStatusFEN
	VDPStatusPEN     = m32x.VDPStatusPEN
	VDPStatusHBlank  = m32x.VDPStatusHBlank
	VDPStatusVBlank  = m32x.VDPStatusVBlank
	BGR555ThroughBit = m32x.BGR555ThroughBit
)

// BitmapMode selects the 32X VDP bitmap mode.
type BitmapMode = m32x.BitmapMode

const (
	BitmapBlank    = m32x.BitmapBlank
	BitmapPacked8  = m32x.BitmapPacked8
	BitmapDirect15 = m32x.BitmapDirect15
	BitmapRLE      = m32x.BitmapRLE
)

// VDPState configures the 32X overlay VDP mode and framebuffer page.
type VDPState = m32x.VDPState

// FramebufferDesc describes the active 128 KB draw and overwrite buffers.
type FramebufferDesc = m32x.FramebufferDesc

// Sentinel errors propagated from internal/hal/m32x.
var (
	ErrInvalidBitmapMode     = m32x.ErrInvalidBitmapMode
	ErrInvalidDimensions     = m32x.ErrInvalidDimensions
	ErrDirectColorFBOverflow = m32x.ErrDirectColorFBOverflow
	ErrFramebufferOverflow   = m32x.ErrFramebufferOverflow
	ErrFlipOutsideVBlank     = m32x.ErrFlipOutsideVBlank
	ErrCRAMOutsideVBlank     = m32x.ErrCRAMOutsideVBlank
)

// PackBGR555 packs 5-bit RGB channels (0..31) and the bit-15 Through flag into BGR555.
func PackBGR555(r5, g5, b5 uint8, through bool) uint16 {
	return m32x.PackBGR555(r5, g5, b5, through)
}

// PackRGB888ToBGR555 quantizes 8-bit RGB channels and a Through flag into BGR555.
func PackRGB888ToBGR555(r, g, b uint8, through bool) uint16 {
	return m32x.PackRGB888ToBGR555(r, g, b, through)
}

// UnpackBGR555 extracts 5-bit RGB channels and the bit-15 Through flag.
func UnpackBGR555(c uint16) (r5, g5, b5 uint8, through bool) {
	return m32x.UnpackBGR555(c)
}

// BGR555ToRGBA expands BGR555 into 8-bit RGBA channels.
func BGR555ToRGBA(c uint16) (r, g, b, a uint8) {
	return m32x.BGR555ToRGBA(c)
}

// ActiveFramebufferDesc returns the uncached SH-2 draw and overwrite buffer descriptors.
func ActiveFramebufferDesc() FramebufferDesc { return m32x.ActiveFramebufferDesc() }

// SetVDPMode writes the SH-2 32X VDP Bitmap Mode Register (0x20004100).
func SetVDPMode(mode BitmapMode, priority bool) { m32x.SetVDPMode(mode, priority) }

// VDPMode reads the SH-2 32X VDP Bitmap Mode Register (0x20004100).
func VDPMode() uint16 { return m32x.VDPMode() }

// SetScreenShift writes the SH-2 32X VDP Screen Shift Register (0x20004102).
func SetScreenShift(shift bool) { m32x.SetScreenShift(shift) }

// VDPStatus reads the SH-2 32X Frame Buffer Control Register (0x2000410A).
func VDPStatus() uint16 { return m32x.VDPStatus() }

// InVBlank reports whether VBLK (0x2000410A bit 15) is set.
func InVBlank() bool { return m32x.InVBlank() }

// InHBlank reports whether HBLK (0x2000410A bit 14) is set.
func InHBlank() bool { return m32x.InHBlank() }

// PaletteAccessible reports whether PEN (0x2000410A bit 13) is set.
func PaletteAccessible() bool { return m32x.PaletteAccessible() }

// WaitVBlank polls VBLK until vertical blank begins.
func WaitVBlank() { m32x.WaitVBlank() }

// WaitNotVBlank polls VBLK until active display resumes.
func WaitNotVBlank() { m32x.WaitNotVBlank() }

// WaitHBlank polls HBLK until horizontal blank begins.
func WaitHBlank() { m32x.WaitHBlank() }

// WaitAutoFill polls FEN until hardware Auto-Fill completes.
func WaitAutoFill() { m32x.WaitAutoFill() }

// FrameSelect returns the currently displayed framebuffer index (0 or 1).
func FrameSelect() uint8 { return m32x.FrameSelect() }

// RequestFlip toggles FS without blocking for VBlank latch.
func RequestFlip() uint8 { return m32x.RequestFlip() }

// FlipFramebuffer toggles FS and waits until the VDP latches the new display buffer.
func FlipFramebuffer() error { return m32x.FlipFramebuffer() }

// SetOverlayMode applies bitmap mode, priority, shift, and framebuffer select.
func SetOverlayMode(state VDPState) error { return m32x.SetOverlayMode(state) }

// SetCRAMEntry writes a single 16-bit BGR555 entry to 32X CRAM (0x20004200 + index*2).
func SetCRAMEntry(index uint8, bgr555 uint16) { m32x.SetCRAMEntry(index, bgr555) }

// ReadCRAMEntry reads a single 16-bit BGR555 entry from 32X CRAM.
func ReadCRAMEntry(index uint8) uint16 { return m32x.ReadCRAMEntry(index) }

// WriteCRAM writes contiguous BGR555 entries into 32X CRAM starting at startIndex.
func WriteCRAM(startIndex uint8, entries []uint16) { m32x.WriteCRAM(startIndex, entries) }

// AutoFillRaw triggers one raw 32X Auto-Fill transfer (1..256 words within a 256-word row).
func AutoFillRaw(startWord uint16, lenMinus1 uint8, fillWord uint16) {
	m32x.AutoFillRaw(startWord, lenMinus1, fillWord)
}

// AutoFill fills countWords 16-bit words starting at startWord, splitting across 256-word row boundaries.
func AutoFill(startWord uint16, countWords uint32, fillWord uint16) {
	m32x.AutoFill(startWord, countWords, fillWord)
}

// SetLineTableEntry writes the 16-bit word offset for scanline y into the Line Table.
func SetLineTableEntry(line uint8, wordOffset uint16) { m32x.SetLineTableEntry(line, wordOffset) }

// SetLinearLineTable populates lines consecutive Line Table entries starting at scanline 0.
func SetLinearLineTable(lines int, startWord, strideWords uint16) {
	m32x.SetLinearLineTable(lines, startWord, strideWords)
}

// FramebufferAddr returns the uncached SH-2 draw framebuffer address (0x24000000 + byteOffset).
func FramebufferAddr(byteOffset uint32) uint32 { return m32x.FramebufferAddr(byteOffset) }

// OverwriteAddr returns the uncached SH-2 Overwrite Image address (0x24020000 + byteOffset).
func OverwriteAddr(byteOffset uint32) uint32 { return m32x.OverwriteAddr(byteOffset) }

// WriteFB8 writes one byte to the active draw framebuffer.
func WriteFB8(byteOffset uint32, val uint8) { m32x.WriteFB8(byteOffset, val) }

// WriteFB16 writes one 16-bit word to the active draw framebuffer.
func WriteFB16(byteOffset uint32, val uint16) { m32x.WriteFB16(byteOffset, val) }

// WriteFB32 writes one 32-bit longword to the active draw framebuffer.
func WriteFB32(byteOffset uint32, val uint32) { m32x.WriteFB32(byteOffset, val) }

// ReadFB8 reads one byte from the active draw framebuffer.
func ReadFB8(byteOffset uint32) uint8 { return m32x.ReadFB8(byteOffset) }

// ReadFB16 reads one 16-bit word from the active draw framebuffer.
func ReadFB16(byteOffset uint32) uint16 { return m32x.ReadFB16(byteOffset) }

// WriteOverwrite8 writes one byte through the Overwrite Image window (0x24020000).
func WriteOverwrite8(byteOffset uint32, val uint8) { m32x.WriteOverwrite8(byteOffset, val) }

// WriteOverwrite16 writes one 16-bit word through the Overwrite Image window (0x24020000).
func WriteOverwrite16(byteOffset uint32, val uint16) { m32x.WriteOverwrite16(byteOffset, val) }

// WriteOverwrite32 writes one 32-bit longword through the Overwrite Image window (0x24020000).
func WriteOverwrite32(byteOffset uint32, val uint32) { m32x.WriteOverwrite32(byteOffset, val) }
