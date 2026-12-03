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

package mcd

// StaticError is a zero-allocation compile-time error string compatible with Strict Hardware Go v1.
type StaticError string

// Error returns the error message.
func (e StaticError) Error() string {
	return string(e)
}

// ErrNotImplemented is returned when Sega CD hardware paths are invoked before Milestone 2 support lands.
var ErrNotImplemented error = StaticError("internal/hal/mcd: Sega CD hardware support is not implemented in milestone 1")

// Main-CPU Gate Array and communication register addresses (0xA12000-0xA12033).
const (
	RegResetBusReq  uint32 = 0xA12000
	RegMemMode      uint32 = 0xA12002
	RegCDCMode      uint32 = 0xA12004
	RegHIntVector   uint32 = 0xA12006
	RegCDCData      uint32 = 0xA12008
	RegStopwatch    uint32 = 0xA1200C
	RegCommMainFlag uint32 = 0xA1200E
	RegCommSubFlag  uint32 = 0xA1200F
	RegCOMCMDBase   uint32 = 0xA12010
	RegCOMSTATBase  uint32 = 0xA12020
)

// Sub-CPU Gate Array, ASIC, and RF5C164 PCM register addresses.
const (
	SubRegBase        uint32 = 0xFF8000
	SubRegMemMode     uint32 = 0xFF8002
	SubRegASICStamp   uint32 = 0xFF8058
	SubRegASICMapBase uint32 = 0xFF805A
	SubRegASICVCell   uint32 = 0xFF805C
	SubRegASICImgBase uint32 = 0xFF805E
	SubRegASICOffset  uint32 = 0xFF8060
	SubRegASICHDot    uint32 = 0xFF8062
	SubRegASICVDot    uint32 = 0xFF8064
	SubRegASICTrace   uint32 = 0xFF8066

	SubPCMRegBase       uint32 = 0xFF0000
	SubPCMRegEnd        uint32 = 0xFF001F
	SubPCMWaveRAMBase   uint32 = 0xFF2000
	SubPCMWaveRAMWindow uint32 = 0x2000
	PCMWaveRAMTotalSize uint32 = 0x10000
	PCMChannelCount     uint8  = 8
	PCMSampleRateHz     uint32 = 32552
)

// Sega CD memory map constants.
const (
	SubCPUClockHz          uint32 = 12500000
	PRGRAMBase             uint32 = 0x000000
	PRGRAMSize             uint32 = 0x80000
	BIOSWorkAreaEnd        uint32 = 0x005FFF
	MainPRGWindowCDBoot    uint32 = 0x020000
	MainPRGWindowCartMode1 uint32 = 0x420000
	PRGBankSize            uint32 = 0x20000

	MainWordRAM2MCDBoot    uint32 = 0x200000
	MainWordRAM2MCartMode1 uint32 = 0x600000
	SubWordRAM2MBase       uint32 = 0x080000
	WordRAM2MSize          uint32 = 0x40000
	SubWordRAM1MBase       uint32 = 0x0C0000
	WordRAM1MBankSize      uint32 = 0x20000

	CDSectorBytes uint32 = 2048
	BackupRAMSize uint32 = 8192
)

// Memory-mode control bits in RegMemMode (0xA12002).
const (
	MemModeRET  uint16 = 1 << 0
	MemModeDMNA uint16 = 1 << 1
	MemMode1M   uint16 = 1 << 2
)

// WordRAMMode selects 2M shared or 1M dual-bank Word RAM mode.
type WordRAMMode uint8

const (
	WordRAM2M WordRAMMode = 0
	WordRAM1M WordRAMMode = 1
)

// GateArrayControl models Main-CPU to Sub-CPU Gate Array handshake state.
type GateArrayControl struct {
	SubResetReleased bool
	SubBusRequested  bool
	TriggerIFL2      bool
	PRGBank          uint8
	WordMode         WordRAMMode
}

// ASICParams configures the Sega CD graphics rotation and scaling ASIC.
type ASICParams struct {
	StampMapAddr    uint32
	ImageBufferAddr uint32
	TraceTableAddr  uint32
	StampSize32     bool
	RepeatMap       bool
	HDotSize        uint16
	VDotSize        uint16
	VCellSize       uint16
	ImageOffset     uint16
}

// PCMChannel describes one RF5C164 8-channel PCM voice configuration.
type PCMChannel struct {
	Channel  uint8
	Env      uint8
	Pan      uint8
	FreqStep uint16
	LoopAddr uint16
	StartMSB uint8
}

// CDSectorRequest describes a streaming ISO-9660 sector read.
type CDSectorRequest struct {
	LBA      uint32
	Count    uint16
	DestAddr uint32
}

// InitGateArray fails fast because Sega CD runtime support is scheduled for Milestone 2.
func InitGateArray(cfg GateArrayControl) error {
	_ = cfg
	return ErrNotImplemented
}

// SetWordRAMMode fails fast because Sega CD runtime support is scheduled for Milestone 2.
func SetWordRAMMode(mode WordRAMMode) error {
	_ = mode
	return ErrNotImplemented
}

// SwapWordRAM fails fast because Sega CD runtime support is scheduled for Milestone 2.
func SwapWordRAM() error {
	return ErrNotImplemented
}

// RunASIC fails fast because Sega CD runtime support is scheduled for Milestone 2.
func RunASIC(params ASICParams) error {
	_ = params
	return ErrNotImplemented
}

// ReadCDSector fails fast because Sega CD runtime support is scheduled for Milestone 2.
func ReadCDSector(req CDSectorRequest, dst []byte) error {
	_ = req
	_ = dst
	return ErrNotImplemented
}

// PlayCDDATrack fails fast because Sega CD runtime support is scheduled for Milestone 2.
func PlayCDDATrack(track uint8, loop bool) error {
	_ = track
	_ = loop
	return ErrNotImplemented
}

// StopCDDA fails fast because Sega CD runtime support is scheduled for Milestone 2.
func StopCDDA() error {
	return ErrNotImplemented
}
