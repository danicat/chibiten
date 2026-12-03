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

// ErrNotImplemented is returned when Sega 32X hardware paths are invoked before Milestone 2 support lands.
var ErrNotImplemented error = StaticError("internal/hal/m32x: Sega 32X hardware support is not implemented in milestone 1")

// 68000-side 32X adapter, communication, PWM, and VDP registers (0xA15100-0xA153FF).
const (
	RegAdapterCtrl uint32 = 0xA15100
	RegIntCtrl     uint32 = 0xA15102
	RegBankSet     uint32 = 0xA15104
	RegDREQCtrl    uint32 = 0xA15106
	RegDREQSrcH    uint32 = 0xA15108
	RegDREQSrcL    uint32 = 0xA1510A
	RegDREQLen     uint32 = 0xA1510C
	RegDREQFIFO    uint32 = 0xA1510E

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
	SH2IntCtrl     uint32 = 0x20004002
	SH2COMM0       uint32 = 0x20004020
	SH2PWMCtrl     uint32 = 0x20004030
	SH2VDPBase     uint32 = 0x20004100
	SH2VDPFBSelect uint32 = 0x2000410A
	SH2CRAMBase    uint32 = 0x20004200
	SH2CRAMSize    uint32 = 0x200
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
	SH2FBSize           uint32 = 0x20000

	SH2SDRAMCachedBase   uint32 = 0x06000000
	SH2SDRAMUncachedBase uint32 = 0x26000000
	SH2SDRAMSize         uint32 = 0x40000

	SH2CachePurgeBase uint32 = 0x40000000
	SH2DataArrayBase  uint32 = 0xC0000000
	SH2DataArraySize  uint32 = 0x1000
	SH2CacheLineBytes uint32 = 16
)

// Adapter control bits in RegAdapterCtrl (0xA15100).
const (
	CtrlADEN uint16 = 1 << 0
	CtrlRES  uint16 = 1 << 1
	CtrlFM   uint16 = 1 << 15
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

// InitAdapter fails fast because Sega 32X runtime support is scheduled for Milestone 2.
func InitAdapter(cfg AdapterConfig) error {
	_ = cfg
	return ErrNotImplemented
}

// BootSH2 fails fast because Sega 32X runtime support is scheduled for Milestone 2.
func BootSH2() error {
	return ErrNotImplemented
}

// SetOverlayMode fails fast because Sega 32X runtime support is scheduled for Milestone 2.
func SetOverlayMode(state VDPState) error {
	_ = state
	return ErrNotImplemented
}

// FlipFramebuffer fails fast because Sega 32X runtime support is scheduled for Milestone 2.
func FlipFramebuffer() error {
	return ErrNotImplemented
}

// SubmitPWM fails fast because Sega 32X runtime support is scheduled for Milestone 2.
func SubmitPWM(lrSamples []uint16) (int, error) {
	_ = lrSamples
	return 0, ErrNotImplemented
}
