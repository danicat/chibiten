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

// StaticError is a zero-allocation compile-time error string compatible with Strict Hardware Go v1.
type StaticError string

// Error returns the error message.
func (e StaticError) Error() string {
	return string(e)
}

// Sentinel errors returned by internal/hal/m32x and chibiten/hw/32x.
var (
	ErrNotImplemented        error = StaticError("m32x: feature not implemented in current milestone")
	ErrInvalidBitmapMode     error = StaticError("m32x: invalid 32X VDP bitmap mode")
	ErrInvalidDimensions     error = StaticError("m32x: invalid framebuffer dimensions")
	ErrDirectColorFBOverflow error = StaticError("m32x: Direct Color 15-bit framebuffer exceeds 128 KB 32X DRAM limit (max 320x200 or 256x224; use -unrestricted to lift cap)")
	ErrFramebufferOverflow   error = StaticError("m32x: framebuffer payload exceeds 128 KB 32X DRAM limit")
	ErrFlipOutsideVBlank     error = StaticError("m32x: framebuffer Flip requires VBlank unless -unrestricted is enabled")
	ErrInvalidMailboxAddr    error = StaticError("m32x: shared mailbox must reside in uncached SDRAM (0x26000000..0x2603FFFF)")
	ErrMailboxUnaligned      error = StaticError("m32x: shared mailbox address must be 16-byte cache-line aligned")
	ErrMailboxOutOfBounds    error = StaticError("m32x: shared mailbox exceeds 256 KB SDRAM bounds")
	ErrDREQInvalidLength     error = StaticError("m32x: DREQ transfer length must be non-zero and fit 16-bit word count")
	ErrDREQTimeout           error = StaticError("m32x: DREQ FIFO transfer timed out")
	ErrCOMMTimeout           error = StaticError("m32x: COMM register handshake timed out")
)

// 68000-side 32X adapter, communication, PWM, and VDP registers (0xA15100-0xA153FF).
const (
	RegAdapterCtrl uint32 = 0xA15100
	RegIntCtrl     uint32 = 0xA15102
	RegBankSet     uint32 = 0xA15104
	RegDREQCtrl    uint32 = 0xA15106
	RegDREQSrcH    uint32 = 0xA15108
	RegDREQSrcL    uint32 = 0xA1510A
	RegDREQDstH    uint32 = 0xA1510C
	RegDREQDstL    uint32 = 0xA1510E
	RegDREQLen     uint32 = 0xA15110
	RegDREQFIFO    uint32 = 0xA15112

	RegCOMM0 uint32 = 0xA15120
	RegCOMM1 uint32 = 0xA15122
	RegCOMM2 uint32 = 0xA15124
	RegCOMM3 uint32 = 0xA15126
	RegCOMM4 uint32 = 0xA15128
	RegCOMM5 uint32 = 0xA1512A
	RegCOMM6 uint32 = 0xA1512C
	RegCOMM7 uint32 = 0xA1512E

	RegPWMCtrl  uint32 = 0xA15130
	RegPWMCycle uint32 = 0xA15132
	RegPWML     uint32 = 0xA15134
	RegPWMR     uint32 = 0xA15136
	RegPWMMono  uint32 = 0xA15138

	RegVDPMode     uint32 = 0xA15180
	RegVDPScreen   uint32 = 0xA15182
	RegVDPFillLen  uint32 = 0xA15184
	RegVDPFillAddr uint32 = 0xA15186
	RegVDPFillData uint32 = 0xA15188
	RegVDPFBSelect uint32 = 0xA1518A
)

// SH-2 uncached I/O register window (0x20004000-0x200043FF).
const (
	SH2IOBase      uint32 = 0x20004000
	SH2IntMask     uint32 = 0x20004000 // Bits 15=FM, 7=ADEN, 3=VEN, 2=HEN, 1=CEN, 0=PEN
	SH2IntCtrl     uint32 = 0x20004002 // Boot-ROM-only Standby Change Register (application writes prohibited)
	SH2DREQCtrl    uint32 = 0x20004006 // SH-2 DREQ Control (68S, FULL, EMPTY)
	SH2DREQSrcH    uint32 = 0x20004008
	SH2DREQSrcL    uint32 = 0x2000400A
	SH2DREQDstH    uint32 = 0x2000400C
	SH2DREQDstL    uint32 = 0x2000400E
	SH2DREQLen     uint32 = 0x20004010
	SH2DREQFIFO    uint32 = 0x20004012 // SH-2 16-bit DREQ FIFO read port
	SH2VRESClear   uint32 = 0x20004014
	SH2VIntClear   uint32 = 0x20004016
	SH2HIntClear   uint32 = 0x20004018
	SH2CMDClear    uint32 = 0x2000401A
	SH2PWMClear    uint32 = 0x2000401C
	SH2COMM0       uint32 = 0x20004020
	SH2COMM1       uint32 = 0x20004022
	SH2COMM2       uint32 = 0x20004024
	SH2COMM3       uint32 = 0x20004026
	SH2COMM4       uint32 = 0x20004028
	SH2COMM5       uint32 = 0x2000402A
	SH2COMM6       uint32 = 0x2000402C
	SH2COMM7       uint32 = 0x2000402E
	SH2PWMCtrl     uint32 = 0x20004030
	SH2VDPBase     uint32 = 0x20004100
	SH2VDPMode     uint32 = 0x20004100
	SH2VDPScreen   uint32 = 0x20004102
	SH2VDPFillLen  uint32 = 0x20004104
	SH2VDPFillAddr uint32 = 0x20004106
	SH2VDPFillData uint32 = 0x20004108
	SH2VDPFBSelect uint32 = 0x2000410A
	SH2CRAMBase    uint32 = 0x20004200
	SH2CRAMSize    uint32 = 0x200
	SH2CRAMColors  int    = 256
)

// Dual Hitachi SH-2 cached and uncached memory map constants.
const (
	SH2ClockHz uint32 = 23011360

	SH2ROMCachedBase   uint32 = 0x02000000
	SH2ROMUncachedBase uint32 = 0x22000000
	SH2ROMSize         uint32 = 0x400000

	SH2FBCachedBase     uint32 = 0x04000000
	SH2FBUncachedBase   uint32 = 0x24000000
	SH2FBOverwriteDelta uint32 = 0x20000
	SH2FBOverwriteBase  uint32 = SH2FBUncachedBase + SH2FBOverwriteDelta
	SH2FBSize           uint32 = 0x20000 // 128 KB per framebuffer
	SH2LineTableEntries int    = 256
	SH2LineTableBytes   uint32 = 512 // 256 x 16-bit word offsets at FB offset 0x0000..0x01FF
	SH2LineTableWords   uint16 = 0x0100

	SH2SDRAMCachedBase   uint32 = 0x06000000
	SH2SDRAMUncachedBase uint32 = 0x26000000
	SH2SDRAMSize         uint32 = 0x40000

	SH2CachePurgeBase uint32 = 0x40000000
	SH2DataArrayBase  uint32 = 0xC0000000
	SH2DataArraySize  uint32 = 0x1000
	SH2CacheLineBytes uint32 = 16
)

// Adapter control bits in RegAdapterCtrl (0xA15100), RegIntCtrl (0xA15102),
// RegDREQCtrl (0xA15106 / 0x20004006), and SH-2 VDP status/mode flags.
const (
	CtrlADEN uint16 = 1 << 0
	CtrlRES  uint16 = 1 << 1
	CtrlFM   uint16 = 1 << 15

	// Doorbell interrupt bits in Main-68K RegIntCtrl (0xA15102).
	// SH-2 0x20004002 is the Boot-ROM-only Standby Change Register and must not be written by apps.
	IntCtrlINTM uint16 = 1 << 0 // Trigger Master SH-2 CMD interrupt
	IntCtrlINTS uint16 = 1 << 1 // Trigger Slave SH-2 CMD interrupt

	// SH-2 Interrupt Mask bits in SH2IntMask (0x20004000).
	SH2IntMaskPWM    uint16 = 1 << 0 // PEN
	SH2IntMaskCMD    uint16 = 1 << 1 // CEN
	SH2IntMaskHBlank uint16 = 1 << 2 // HEN
	SH2IntMaskVBlank uint16 = 1 << 3 // VEN

	// DREQ Control bits in RegDREQCtrl (0xA15106) and SH2DREQCtrl (0x20004006).
	DREQCtrlRV    uint16 = 1 << 0  // ROM-to-VRAM DMA (MUST stay 0 during gameplay)
	DREQCtrlDMA   uint16 = 1 << 1  // DMA mode select
	DREQCtrl68S   uint16 = 1 << 2  // 68K-to-SH2 DREQ FIFO active
	DREQCtrlFull  uint16 = 1 << 7  // FIFO full (read-only)
	DREQCtrlEmpty uint16 = 1 << 14 // SH-2 FIFO empty (read-only)

	// Hardware DREQ FIFO burst alignment (4 x 16-bit words = 8 bytes).
	DREQFIFOWords = 4

	// Boot handshake magic words in COMM0..3.
	HandshakeMasterHi uint16 = 0x4D5F // "M_"
	HandshakeSlaveHi  uint16 = 0x535F // "S_"
	HandshakeOKLo     uint16 = 0x4F4B // "OK"

	VDPModeMask      uint16 = 0x0003
	VDPMode240Line   uint16 = 1 << 6
	VDPModePriority  uint16 = 1 << 7  // PRI: 0=Genesis front, 1=32X front
	VDPModeNTSC      uint16 = 1 << 15 // Read-only: 1=NTSC, 0=PAL
	VDPScreenShift   uint16 = 1 << 0  // SFT: 1-pixel horizontal shift in Packed 8-bit mode
	VDPStatusFS      uint16 = 1 << 0  // Framebuffer Select (0=FB0, 1=FB1)
	VDPStatusFEN     uint16 = 1 << 1  // Framebuffer/Auto-Fill busy (1=busy)
	VDPStatusPEN     uint16 = 1 << 13 // Palette Access Enable (1=writable)
	VDPStatusHBlank  uint16 = 1 << 14 // HBlank active
	VDPStatusVBlank  uint16 = 1 << 15 // VBlank active
	BGR555ThroughBit uint16 = 1 << 15 // Bit 15: Through/Priority bit in CRAM and Direct Color pixels
)

// BitmapMode selects the Sega 32X VDP overlay mode in RegVDPMode bits 1..0.
type BitmapMode uint8

const (
	BitmapBlank    BitmapMode = 0
	BitmapPacked8  BitmapMode = 1
	BitmapDirect15 BitmapMode = 2
	BitmapRLE      BitmapMode = 3
)

// AdapterConfig describes 32X adapter initialization settings.
type AdapterConfig struct {
	EnableAdapter bool
	ReleaseSH2    bool
	GrantVDPToSH2 bool
	ROMBankSlice  uint8
}

// VDPState configures the 32X overlay VDP mode and framebuffer page.
type VDPState struct {
	Mode        BitmapMode
	Priority    bool
	Shift       bool
	FrameSelect uint8
}

// PWMConfig configures the stereo 32X PWM audio generator.
type PWMConfig struct {
	Control uint16
	Cycle   uint16
}

// FramebufferDesc describes the active 128 KB draw and overwrite buffers.
type FramebufferDesc struct {
	DrawBase      uint32
	OverwriteBase uint32
	SizeBytes     uint32
}

// PackBGR555 packs 5-bit RGB channels (0..31) and the bit-15 Through flag into
// a 16-bit Sega 32X BGR555 word (T BBBBB GGGGG RRRRR).
func PackBGR555(r5, g5, b5 uint8, through bool) uint16 {
	v := uint16(r5&0x1F) | (uint16(g5&0x1F) << 5) | (uint16(b5&0x1F) << 10)
	if through {
		v |= BGR555ThroughBit
	}
	return v
}

// PackRGB888ToBGR555 quantizes 8-bit RGB channels (0..255) and a Through flag
// into a 16-bit Sega 32X BGR555 word (T BBBBB GGGGG RRRRR).
func PackRGB888ToBGR555(r, g, b uint8, through bool) uint16 {
	return PackBGR555(r>>3, g>>3, b>>3, through)
}

// UnpackBGR555 extracts 5-bit RGB channels (0..31) and the bit-15 Through flag
// from a 16-bit Sega 32X BGR555 word.
func UnpackBGR555(c uint16) (r5, g5, b5 uint8, through bool) {
	r5 = uint8(c & 0x1F)
	g5 = uint8((c >> 5) & 0x1F)
	b5 = uint8((c >> 10) & 0x1F)
	through = (c & BGR555ThroughBit) != 0
	return r5, g5, b5, through
}

// BGR555ToRGBA expands a 16-bit Sega 32X BGR555 word into 8-bit RGBA channels
// using hardware-accurate 5-to-8 bit replication ((v<<3)|(v>>2)).
func BGR555ToRGBA(c uint16) (r, g, b, a uint8) {
	r5 := uint8(c & 0x1F)
	g5 := uint8((c >> 5) & 0x1F)
	b5 := uint8((c >> 10) & 0x1F)
	return (r5 << 3) | (r5 >> 2), (g5 << 3) | (g5 >> 2), (b5 << 3) | (b5 >> 2), 255
}

// ValidateFramebufferBudget checks whether mode and dimensions fit within the
// Sega 32X 128 KB framebuffer DRAM (including the 512-byte Line Table).
// When unrestricted is false, 320x224 Direct Color is rejected with
// ErrDirectColorFBOverflow (max 320x200 or 256x224).
func ValidateFramebufferBudget(mode BitmapMode, width, height int, unrestricted bool) error {
	if mode > BitmapRLE {
		return ErrInvalidBitmapMode
	}
	if mode == BitmapBlank {
		return nil
	}
	if width <= 0 || height <= 0 || width > 320 || height > 224 {
		return ErrInvalidDimensions
	}
	if unrestricted {
		return nil
	}
	switch mode {
	case BitmapPacked8:
		total := uint32(SH2LineTableBytes) + uint32(width*height)
		if total > SH2FBSize {
			return ErrFramebufferOverflow
		}
	case BitmapDirect15:
		total := uint32(SH2LineTableBytes) + uint32(width*height*2)
		if total > SH2FBSize {
			return ErrDirectColorFBOverflow
		}
	case BitmapRLE:
		// RLE scanlines are variable-length; validate line table fits.
		if height > SH2LineTableEntries {
			return ErrInvalidDimensions
		}
	}
	return nil
}

// SubmitPWM fails fast until Milestone 4 PWM audio support lands.
func SubmitPWM(lrSamples []uint16) (int, error) {
	_ = lrSamples
	return 0, ErrNotImplemented
}
