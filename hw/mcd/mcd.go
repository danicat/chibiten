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

import halmcd "github.com/danicat/chibiten/internal/hal/mcd"

// Sega CD Gate Array, memory map, and BIOS constants.
const (
	RegResetBusReq  = halmcd.RegResetBusReq
	RegResetCtrl    = halmcd.RegResetCtrl
	RegMemMode      = halmcd.RegMemMode
	RegMemModeByte  = halmcd.RegMemModeByte
	RegCDCMode      = halmcd.RegCDCMode
	RegHIntVector   = halmcd.RegHIntVector
	RegCDCData      = halmcd.RegCDCData
	RegStopwatch    = halmcd.RegStopwatch
	RegCommMainFlag = halmcd.RegCommMainFlag
	RegCommSubFlag  = halmcd.RegCommSubFlag
	RegCOMCMDBase   = halmcd.RegCOMCMDBase
	RegCOMSTATBase  = halmcd.RegCOMSTATBase

	SubBIOSBURAM  = halmcd.SubBIOSBURAM
	SubBIOSCDBIOS = halmcd.SubBIOSCDBIOS

	SubCPUClockHz              = halmcd.SubCPUClockHz
	PRGRAMBase                 = halmcd.PRGRAMBase
	PRGRAMSize                 = halmcd.PRGRAMSize
	SPBaseAddr                 = halmcd.SPBaseAddr
	MainWordRAM2MCDBoot        = halmcd.MainWordRAM2MCDBoot
	MainWordRAM1MBankBase      = halmcd.MainWordRAM1MBankBase
	MainWordRAM1MCellImageBase = halmcd.MainWordRAM1MCellImageBase
	SubWordRAM2MBase           = halmcd.SubWordRAM2MBase
	WordRAM2MSize              = halmcd.WordRAM2MSize
	WordRAM1MBankSize          = halmcd.WordRAM1MBankSize
	CDSectorBytes              = halmcd.CDSectorBytes
	BackupRAMSize              = halmcd.BackupRAMSize
	PRGStreamBase              = halmcd.PRGStreamBase
	PRGStreamEnd               = halmcd.PRGStreamEnd
	MemModeRET                 = halmcd.MemModeRET
	MemModeDMNA                = halmcd.MemModeDMNA
	MemMode1M                  = halmcd.MemMode1M
)

// WordRAMMode selects 2M shared or 1M dual-bank Word RAM mode.
type WordRAMMode = halmcd.WordRAMMode

const (
	WordRAM2M = halmcd.WordRAM2M
	WordRAM1M = halmcd.WordRAM1M
)

// GateArrayControl configures Main-CPU to Sub-CPU Gate Array handshake state.
type GateArrayControl = halmcd.GateArrayControl

// Sentinel errors propagated from internal/hal/mcd.
var (
	ErrHardwareRequired = halmcd.ErrHardwareRequired
	ErrMainCPUOnly      = halmcd.ErrMainCPUOnly
	ErrSubCPUOnly       = halmcd.ErrSubCPUOnly
	ErrIPCTimeout       = halmcd.ErrIPCTimeout
	ErrIPCBusy          = halmcd.ErrIPCBusy
	ErrIPCCommandFailed = halmcd.ErrIPCCommandFailed
	ErrWordRAMTimeout   = halmcd.ErrWordRAMTimeout
	ErrASICTimeout      = halmcd.ErrASICTimeout
	ErrInvalidArg       = halmcd.ErrInvalidArg
	ErrFileNotFound     = halmcd.ErrFileNotFound
)

// InitGateArray configures the Main-CPU Gate Array reset, bus request, INT2, and PRG bank state.
func InitGateArray(cfg GateArrayControl) error { return halmcd.InitGateArray(cfg) }

// SetPRGBank selects the 128 KB Sub-CPU PRG-RAM bank (0..3) visible at 0x020000.
func SetPRGBank(bank uint8) { halmcd.SetPRGBank(bank) }

// SetHintVector programs the Main-CPU Level 4 HBlank vector mirror at 0xA12006.
func SetHintVector(addr uint32) { halmcd.SetHintVector(addr) }

// TriggerSubINT2 asserts IFL2 to trigger a Sub-CPU Level 2 interrupt.
func TriggerSubINT2() { halmcd.TriggerSubINT2() }

// HasWordRAMMain reports whether Main-CPU currently owns Word RAM in 2M mode.
func HasWordRAMMain() bool { return halmcd.HasWordRAMMain() }

// IsWordRAMMainReady reports whether Sub-CPU has returned 2M Word RAM to Main-CPU (RET bit 0 == 1).
func IsWordRAMMainReady() bool { return halmcd.IsWordRAMMainReady() }

// HandWordRAMToSubAsync sets DMNA=1 without blocking so a WRAM-resident Main-CPU can run in parallel.
func HandWordRAMToSubAsync() error { return halmcd.HandWordRAMToSubAsync() }

// RequestWordRAMSub hands Word RAM ownership to Sub-CPU (2M) or requests a bank swap (1M).
func RequestWordRAMSub() error { return halmcd.RequestWordRAMSub() }

// WaitWordRAMMain waits until Sub-CPU returns Word RAM ownership to Main-CPU.
func WaitWordRAMMain() error { return halmcd.WaitWordRAMMain() }

// SetWordRAMMode validates or switches to the target Word RAM mode on Main-CPU via Sub-CPU IPC.
func SetWordRAMMode(mode WordRAMMode) error { return halmcd.SetWordRAMMode(mode) }

// SwapWordRAM hands Word RAM to Sub-CPU and waits until ownership returns to Main-CPU.
func SwapWordRAM() error { return halmcd.SwapWordRAM() }

// SetWordRAM1M switches Word RAM to 1M/1M double-buffered mode via Sub-CPU IPC.
// Main-CPU must be running from WRAM (-cd-layout=wram) before calling SetWordRAM1M.
func SetWordRAM1M() error { return halmcd.SetWordRAM1M() }

// SwapWordRAM1M toggles the active 1M/1M Word RAM banks between Main-CPU and Sub-CPU
// and returns the new Main-CPU bank index (0 or 1).
func SwapWordRAM1M() (uint8, error) { return halmcd.SwapWordRAM1M() }

// WordRAM2MAddrMain converts a 2M Word RAM byte offset into a Main-CPU 68000 address ($200000+).
func WordRAM2MAddrMain(offset uint32) uint32 { return halmcd.WordRAM2MAddrMain(offset) }

// WordRAM2MAddrSub converts a 2M Word RAM byte offset into a Sub-CPU 68000 address ($080000+).
func WordRAM2MAddrSub(offset uint32) uint32 { return halmcd.WordRAM2MAddrSub(offset) }

// WordRAM1MCellImageAddr converts a 1M Word RAM byte offset into the Main-CPU
// Cell Image address ($220000..$23FFFF) used for VDP DMA in 1M/1M mode.
func WordRAM1MCellImageAddr(offset uint32) uint32 { return halmcd.WordRAM1MCellImageAddr(offset) }

// SubSetLEDs sets the Mega-CD front-panel Red and Green LEDs (Sub-CPU only).
func SubSetLEDs(red, green bool) error { return halmcd.SubSetLEDs(red, green) }

// SubReturnWordRAM returns Word RAM to Main-CPU (Sub-CPU only).
func SubReturnWordRAM() error { return halmcd.SubReturnWordRAM() }

// SubHasWordRAM reports whether Sub-CPU owns Word RAM in 2M mode (Sub-CPU only).
func SubHasWordRAM() bool { return halmcd.SubHasWordRAM() }

// SubSetWordRAMMode selects 2M or 1M Word RAM mode (Sub-CPU only).
func SubSetWordRAMMode(mode WordRAMMode) error { return halmcd.SubSetWordRAMMode(mode) }

// BIOSInitSubCPU initializes the embedded Sub-CPU BIOS when running as the Universal CD BIOS.
func BIOSInitSubCPU() { halmcd.BIOSInitSubCPU() }

// BIOSSubReady reports whether the Sub-CPU BIOS UI command loop is ready.
func BIOSSubReady() bool { return halmcd.BIOSSubReady() }

// BIOSSubFlag returns the raw Gate Array SubFlag ($A1200F) byte.
func BIOSSubFlag() uint8 { return halmcd.BIOSSubFlag() }

// BIOSCDDStatus returns the live (RS0<<4)|RS1 CDD status byte mirrored in COMSTAT7.
func BIOSCDDStatus() uint8 { return halmcd.BIOSCDDStatus() }

// BIOSPlayTrack plays a CD-DA audio track via the Sub-CPU BIOS UI loop.
func BIOSPlayTrack(track uint16, loop bool) bool { return halmcd.BIOSPlayTrack(track, loop) }

// BIOSStopTrack stops CD-DA audio playback via the Sub-CPU BIOS UI loop.
func BIOSStopTrack() bool { return halmcd.BIOSStopTrack() }

// BIOSPauseTrack pauses or resumes CD-DA audio playback via the Sub-CPU BIOS UI loop.
func BIOSPauseTrack(paused bool) bool { return halmcd.BIOSPauseTrack(paused) }

// BIOSBootDisc transfers control from the interactive BIOS UI to the disc's IP/SP boot loader.
func BIOSBootDisc() { halmcd.BIOSBootDisc() }

// BIOSReadBURAMDir reads the Sega CD internal Backup RAM superblock + directory via Sub-CPU _BURAM.
func BIOSReadBURAMDir(dst []byte) bool { return halmcd.BIOSReadBURAMDir(dst) }

// BIOSDeleteBURAM deletes a named 11-byte file from Sega CD internal Backup RAM via Sub-CPU _BURAM.
func BIOSDeleteBURAM(name [11]byte) bool { return halmcd.BIOSDeleteBURAM(name) }

// BIOSFormatBURAM formats Sega CD internal Backup RAM via Sub-CPU _BURAM.
func BIOSFormatBURAM() bool { return halmcd.BIOSFormatBURAM() }
