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

//go:build chibiten_scd_sub

package mcd

import "github.com/danicat/chibiten/internal/hal/reg"

const asicWaitLimit uint32 = 0x00100000

// SubSetLEDs sets the Mega-CD front-panel Red and Green status LEDs via $FF8000.
func SubSetLEDs(red, green bool) error {
	var v uint8
	if green {
		v |= 1 << 0
	}
	if red {
		v |= 1 << 1
	}
	reg.Write8(SubRegLED, v)
	return nil
}

// SubReturnWordRAM returns Word RAM to Main-CPU (setting RET=1 in 2M mode)
// or swaps the active 1M banks (toggling RET in 1M/1M mode).
func SubReturnWordRAM() error {
	cur := reg.Read8(SubRegMemModeByte)
	if (cur & uint8(MemMode1M)) != 0 {
		reg.Write8(SubRegMemModeByte, cur^uint8(MemModeRET))
	} else {
		reg.Write8(SubRegMemModeByte, cur|uint8(MemModeRET))
	}
	return nil
}

// SubHasWordRAM reports whether Sub-CPU currently owns Word RAM in 2M mode (DMNA == 1).
func SubHasWordRAM() bool {
	return (reg.Read8(SubRegMemModeByte) & uint8(MemModeDMNA)) != 0
}

// SubSetWordRAMMode sets Word RAM to 2M (0) or 1M (1) mode via MODE bit 2 of $FF8003.
func SubSetWordRAMMode(mode WordRAMMode) error {
	cur := reg.Read8(SubRegMemModeByte)
	if mode == WordRAM1M {
		cur |= uint8(MemMode1M)
	} else if mode == WordRAM2M {
		cur &^= uint8(MemMode1M)
	} else {
		return ErrInvalidArg
	}
	reg.Write8(SubRegMemModeByte, cur)
	return nil
}

// SubPCMInit enables the RF5C164 PCM sound chip ($FF000F) and silences all 8 channels ($FF0011).
func SubPCMInit() error {
	reg.Write8(SubPCMRegCtrl, 0x80)    // ON=1, MOD=0 (Wave bank 0)
	reg.Write8(SubPCMRegChOnOff, 0xFF) // All 8 channels off (active low)
	return nil
}

// SubPCMWriteWaveRAM writes sample bytes into RF5C164 64 KB Wave RAM starting at addr,
// automatically switching 4 KB Wave RAM banks ($FF000F) and writing odd-byte addresses ($FF2001..$FF3FFF).
func SubPCMWriteWaveRAM(addr uint16, data []byte) error {
	n := uint32(len(data))
	if n == 0 || uint32(addr)+n > PCMWaveRAMTotalSize {
		return ErrInvalidArg
	}
	curBank := uint8(0xFF)
	for i := uint32(0); i < n; i++ {
		dst := uint32(addr) + i
		bank := uint8(dst >> 12)
		if bank != curBank {
			curBank = bank
			reg.Write8(SubPCMRegCtrl, 0x80|(bank&0x0F))
		}
		off := dst & 0x0FFF
		reg.Write8(SubPCMWaveRAMBase+1+(off<<1), data[i])
	}
	return nil
}

// SubPCMConfigureChannel selects ch.Channel (0..7) in $FF000F and programs ENV, PAN, FD, LS, and ST.
func SubPCMConfigureChannel(ch PCMChannel) error {
	if ch.Channel >= PCMChannelCount {
		return ErrInvalidArg
	}
	reg.Write8(SubPCMRegCtrl, 0xC0|(ch.Channel&0x07)) // ON=1, MOD=1 (channel select)
	reg.Write8(SubPCMRegEnv, ch.Env)
	reg.Write8(SubPCMRegPan, ch.Pan)
	reg.Write8(SubPCMRegFDL, uint8(ch.FreqStep))
	reg.Write8(SubPCMRegFDH, uint8(ch.FreqStep>>8))
	reg.Write8(SubPCMRegLSL, uint8(ch.LoopAddr))
	reg.Write8(SubPCMRegLSH, uint8(ch.LoopAddr>>8))
	reg.Write8(SubPCMRegST, ch.StartMSB)
	return nil
}

// SubPCMSetChannelMask writes the active-low RF5C164 channel enable register ($FF0011).
// Bit i == 0 enables channel i; bit i == 1 disables channel i.
func SubPCMSetChannelMask(activeLowMask uint8) error {
	reg.Write8(SubPCMRegChOnOff, activeLowMask)
	return nil
}

// SubASICStart programs the Sub-CPU Graphics ASIC ($FF8058-$FF8066) and starts rendering.
// Writing SubRegASICTrace ($FF8066) last triggers the hardware operation.
func SubASICStart(params ASICParams) error {
	if params.HDotSize == 0 || params.VDotSize == 0 {
		return ErrInvalidArg
	}
	reg.Write16(SubRegASICStamp, EncodeASICStampReg(params))
	reg.Write16(SubRegASICMapBase, ASICAddrToReg(params.StampMapAddr))
	reg.Write16(SubRegASICVCell, params.VCellSize&0x001F)
	reg.Write16(SubRegASICImgBase, ASICAddrToReg(params.ImageBufferAddr))
	reg.Write16(SubRegASICOffset, params.ImageOffset&0x0007)
	reg.Write16(SubRegASICHDot, params.HDotSize)
	reg.Write16(SubRegASICVDot, params.VDotSize)
	reg.Write16(SubRegASICTrace, ASICAddrToReg(params.TraceTableAddr))
	return nil
}

// SubASICBusy reports whether the Graphics ASIC GRON flag (bit 15 of $FF8058) is set.
func SubASICBusy() bool {
	return (reg.Read16(SubRegASICStamp) & ASICFlagBusy) != 0
}

// SubASICWait polls $FF8058 until the Graphics ASIC finishes rendering.
func SubASICWait() error {
	for i := uint32(0); i < asicWaitLimit; i++ {
		if !SubASICBusy() {
			return nil
		}
		reg.Nop()
	}
	return ErrASICTimeout
}

// Main-CPU direct MMIO entry points fail fast when compiled for Sub-CPU.

// InitGateArray is only valid on Main-CPU.
func InitGateArray(cfg GateArrayControl) error {
	_ = cfg
	return ErrMainCPUOnly
}

// SetPRGBank is only valid on Main-CPU.
func SetPRGBank(bank uint8) {
	_ = bank
	panic("internal/hal/mcd: SetPRGBank is only valid on Sega CD Main-CPU")
}

// SetHintVector is only valid on Main-CPU.
func SetHintVector(addr uint32) {
	_ = addr
	panic("internal/hal/mcd: SetHintVector is only valid on Sega CD Main-CPU")
}

// TriggerSubINT2 is only valid on Main-CPU.
func TriggerSubINT2() {
	panic("internal/hal/mcd: TriggerSubINT2 is only valid on Sega CD Main-CPU")
}

// HasWordRAMMain is only valid on Main-CPU.
func HasWordRAMMain() bool { return false }

// RequestWordRAMSub is only valid on Main-CPU.
func RequestWordRAMSub() error { return ErrMainCPUOnly }

// WaitWordRAMMain is only valid on Main-CPU.
func WaitWordRAMMain() error { return ErrMainCPUOnly }

// SetWordRAMMode is only valid on Main-CPU (use SubSetWordRAMMode on Sub-CPU).
func SetWordRAMMode(mode WordRAMMode) error {
	_ = mode
	return ErrMainCPUOnly
}

// SwapWordRAM is only valid on Main-CPU (use SubReturnWordRAM on Sub-CPU).
func SwapWordRAM() error { return ErrMainCPUOnly }

// SetWordRAM1M is only valid on Main-CPU (use SubSetWordRAMMode on Sub-CPU).
func SetWordRAM1M() error { return ErrMainCPUOnly }

// SwapWordRAM1M is only valid on Main-CPU (use SubReturnWordRAM on Sub-CPU).
func SwapWordRAM1M() (uint8, error) { return 0, ErrMainCPUOnly }

// SendIPCCommand is only valid on Main-CPU.
func SendIPCCommand(cmd IPCCommand) (IPCResponse, error) {
	_ = cmd
	return IPCResponse{}, ErrMainCPUOnly
}

// SendIPCWithWordRAM is only valid on Main-CPU.
func SendIPCWithWordRAM(cmd IPCCommand) (IPCResponse, error) {
	_ = cmd
	return IPCResponse{}, ErrMainCPUOnly
}

// Ping is only valid on Main-CPU.
func Ping() (uint16, error) { return 0, ErrMainCPUOnly }

// PlayCDDATrack is only valid on Main-CPU.
func PlayCDDATrack(track uint8, loop bool) error {
	_, _ = track, loop
	return ErrMainCPUOnly
}

// StopCDDA is only valid on Main-CPU.
func StopCDDA() error { return ErrMainCPUOnly }

// PauseCDDA is only valid on Main-CPU.
func PauseCDDA(paused bool) error {
	_ = paused
	return ErrMainCPUOnly
}

// FadeCDDA is only valid on Main-CPU.
func FadeCDDA(level, rate uint16) error {
	_, _ = level, rate
	return ErrMainCPUOnly
}

// FindISOFile is only valid on Main-CPU.
func FindISOFile(name string) (ISOFileInfo, error) {
	_ = name
	return ISOFileInfo{}, ErrMainCPUOnly
}

// ReadCDSector is only valid on Main-CPU.
func ReadCDSector(req CDSectorRequest, dst []byte) error {
	_, _ = req, dst
	return ErrMainCPUOnly
}

// ReadBURAM is only valid on Main-CPU.
func ReadBURAM(offset, length uint16, wordRAMOffset uint32, dst []byte) error {
	_, _, _, _ = offset, length, wordRAMOffset, dst
	return ErrMainCPUOnly
}

// WriteBURAM is only valid on Main-CPU.
func WriteBURAM(offset uint16, wordRAMOffset uint32, src []byte) error {
	_, _, _ = offset, wordRAMOffset, src
	return ErrMainCPUOnly
}

// UploadPCM is only valid on Main-CPU.
func UploadPCM(pcmDestAddr uint16, wordRAMOffset uint32, src []byte) error {
	_, _, _ = pcmDestAddr, wordRAMOffset, src
	return ErrMainCPUOnly
}

// PlayPCM is only valid on Main-CPU.
func PlayPCM(ch PCMChannel) error {
	_ = ch
	return ErrMainCPUOnly
}

// StopPCM is only valid on Main-CPU.
func StopPCM(channelMask uint8) error {
	_ = channelMask
	return ErrMainCPUOnly
}

// LoadPCMFromDisc is only valid on Main-CPU.
func LoadPCMFromDisc(lba uint32, pcmDestAddr, length uint16) error {
	_, _, _ = lba, pcmDestAddr, length
	return ErrMainCPUOnly
}

// RunASIC is only valid on Main-CPU (use SubASICStart/SubASICWait on Sub-CPU).
func RunASIC(params ASICParams) error {
	_ = params
	return ErrMainCPUOnly
}

// BIOSInitSubCPU is only valid on Main-CPU.
func BIOSInitSubCPU() {}

// BIOSSubReady is only valid on Main-CPU.
func BIOSSubReady() bool { return false }

// BIOSSubFlag is only valid on Main-CPU.
func BIOSSubFlag() uint8 { return 0 }

// BIOSCDDStatus is only valid on Main-CPU.
func BIOSCDDStatus() uint8 { return 0 }

// BIOSPlayTrack is only valid on Main-CPU.
func BIOSPlayTrack(track uint16, loop bool) bool {
	_, _ = track, loop
	return false
}

// BIOSStopTrack is only valid on Main-CPU.
func BIOSStopTrack() bool { return false }

// BIOSPauseTrack is only valid on Main-CPU.
func BIOSPauseTrack(paused bool) bool {
	_ = paused
	return false
}

// BIOSBootDisc is only valid on Main-CPU.
func BIOSBootDisc() {}

// BIOSReadBURAMDir is only valid on Main-CPU.
func BIOSReadBURAMDir(dst []byte) bool {
	_ = dst
	return false
}

// BIOSDeleteBURAM is only valid on Main-CPU.
func BIOSDeleteBURAM(name [11]byte) bool {
	_ = name
	return false
}

// BIOSFormatBURAM is only valid on Main-CPU.
func BIOSFormatBURAM() bool { return false }
