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

//go:build !chibiten_md && !chibiten_scd_sub

package mcd

import ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"

func activeRF5C164() *ebitenhost.RF5C164Synth {
	m := ebitenhost.ActiveAudioMixer()
	if m == nil {
		return nil
	}
	return m.RF5C164()
}

// On host/desktop builds, raw Sega CD MMIO operations fail fast with ErrHardwareRequired
// rather than silently faking hardware state. Pure-Go encoding/layout helpers live in helpers.go.

// InitGateArray fails fast on host builds without Sega CD hardware.
func InitGateArray(cfg GateArrayControl) error {
	_ = cfg
	return ErrHardwareRequired
}

// SetPRGBank panics fast on host builds because PRG-RAM bank switching requires Sega CD hardware.
func SetPRGBank(bank uint8) {
	_ = bank
	panic(ErrHardwareRequired.Error())
}

// SetHintVector panics fast on host builds because 0xA12006 requires Sega CD hardware.
func SetHintVector(addr uint32) {
	_ = addr
	panic(ErrHardwareRequired.Error())
}

// TriggerSubINT2 panics fast on host builds because IFL2 requires Sega CD hardware.
func TriggerSubINT2() {
	panic(ErrHardwareRequired.Error())
}

// HasWordRAMMain returns false on host builds without Sega CD hardware.
func HasWordRAMMain() bool { return false }

// IsWordRAMMainReady returns false on host builds without Sega CD hardware.
func IsWordRAMMainReady() bool { return false }

// MainWordRAMMode returns WordRAM2M on host builds without Sega CD hardware.
func MainWordRAMMode() WordRAMMode { return WordRAM2M }

// MainWordRAMBank returns 0 on host builds without Sega CD hardware.
func MainWordRAMBank() uint8 { return 0 }

// DualMainReadStatus returns an empty DualStatus on host builds without Sega CD hardware.
func DualMainReadStatus() DualStatus { return DualStatus{} }

// DualBootSub fails fast on host builds without Sega CD hardware.
func DualBootSub(initialMode WordRAMMode) (DualStatus, error) {
	_ = initialMode
	return DualStatus{}, ErrHardwareRequired
}

// DualMainSubFlag returns 0 on host builds without Sega CD hardware.
func DualMainSubFlag() uint8 { return 0 }

// DualMainSendCommand panics fast on host builds without Sega CD hardware.
func DualMainSendCommand(seq uint8, cmd DualCommand) {
	_, _ = seq, cmd
	panic(ErrHardwareRequired.Error())
}

// DualMainWaitAck fails fast on host builds without Sega CD hardware.
func DualMainWaitAck(seq uint8) (DualStatus, error) {
	_ = seq
	return DualStatus{}, ErrHardwareRequired
}

// DualMainWaitBankFlip fails fast on host builds without Sega CD hardware.
func DualMainWaitBankFlip(oldBank uint8) (uint8, error) {
	_ = oldBank
	return 0, ErrHardwareRequired
}

// DualMainWaitWordRAMMode fails fast on host builds without Sega CD hardware.
func DualMainWaitWordRAMMode(want WordRAMMode) error {
	_ = want
	return ErrHardwareRequired
}

// HandWordRAMToSubAsync fails fast on host builds without Sega CD hardware.
func HandWordRAMToSubAsync() error { return ErrHardwareRequired }

// RequestWordRAMSub fails fast on host builds without Sega CD hardware.
func RequestWordRAMSub() error { return ErrHardwareRequired }

// WaitWordRAMMain fails fast on host builds without Sega CD hardware.
func WaitWordRAMMain() error { return ErrHardwareRequired }

// SetWordRAMMode fails fast on host builds without Sega CD hardware.
func SetWordRAMMode(mode WordRAMMode) error {
	_ = mode
	return ErrHardwareRequired
}

// SwapWordRAM fails fast on host builds without Sega CD hardware.
func SwapWordRAM() error { return ErrHardwareRequired }

// SetWordRAM1M fails fast on host builds without Sega CD hardware.
func SetWordRAM1M() error { return ErrHardwareRequired }

// SwapWordRAM1M fails fast on host builds without Sega CD hardware.
func SwapWordRAM1M() (uint8, error) { return 0, ErrHardwareRequired }

// SendIPCCommand fails fast on host builds without Sega CD hardware.
func SendIPCCommand(cmd IPCCommand) (IPCResponse, error) {
	_ = cmd
	return IPCResponse{}, ErrHardwareRequired
}

// SendIPCWithWordRAM fails fast on host builds without Sega CD hardware.
func SendIPCWithWordRAM(cmd IPCCommand) (IPCResponse, error) {
	_ = cmd
	return IPCResponse{}, ErrHardwareRequired
}

// Ping fails fast on host builds without Sega CD hardware.
func Ping() (uint16, error) { return 0, ErrHardwareRequired }

// PlayCDDATrack fails fast on host builds without Sega CD hardware.
func PlayCDDATrack(track uint8, loop bool) error {
	_, _ = track, loop
	return ErrHardwareRequired
}

// StopCDDA fails fast on host builds without Sega CD hardware.
func StopCDDA() error { return ErrHardwareRequired }

// PauseCDDA fails fast on host builds without Sega CD hardware.
func PauseCDDA(paused bool) error {
	_ = paused
	return ErrHardwareRequired
}

// FadeCDDA fails fast on host builds without Sega CD hardware.
func FadeCDDA(level, rate uint16) error {
	_, _ = level, rate
	return ErrHardwareRequired
}

// FindISOFile fails fast on host builds without Sega CD hardware.
func FindISOFile(name string) (ISOFileInfo, error) {
	_ = name
	return ISOFileInfo{}, ErrHardwareRequired
}

// ReadCDSector fails fast on host builds without Sega CD hardware.
func ReadCDSector(req CDSectorRequest, dst []byte) error {
	_, _ = req, dst
	return ErrHardwareRequired
}

// StartStreamPRG fails fast on host builds without Sega CD hardware.
func StartStreamPRG(lba uint32, sectors uint16, prgDestAddr uint32) error {
	_, _, _ = lba, sectors, prgDestAddr
	return ErrHardwareRequired
}

// PollStreamPRG fails fast on host builds without Sega CD hardware.
func PollStreamPRG() (StreamStatus, uint16, error) {
	return StreamIdle, 0, ErrHardwareRequired
}

// CopyPRGToWordRAM fails fast on host builds without Sega CD hardware.
func CopyPRGToWordRAM(prgSrc uint32, wordRAMOff uint32, byteLen uint32) error {
	_, _, _ = prgSrc, wordRAMOff, byteLen
	return ErrHardwareRequired
}

// ReadBURAM fails fast on host builds without Sega CD hardware.
func ReadBURAM(offset, length uint16, wordRAMOffset uint32, dst []byte) error {
	_, _, _, _ = offset, length, wordRAMOffset, dst
	return ErrHardwareRequired
}

// WriteBURAM fails fast on host builds without Sega CD hardware.
func WriteBURAM(offset uint16, wordRAMOffset uint32, src []byte) error {
	_, _, _ = offset, wordRAMOffset, src
	return ErrHardwareRequired
}

// UploadPCM writes sample bytes into the active desktop RF5C164Synth Wave RAM
// when an AudioMixer is active, or fails fast with ErrHardwareRequired otherwise.
func UploadPCM(pcmDestAddr uint16, wordRAMOffset uint32, src []byte) error {
	_ = wordRAMOffset
	rf := activeRF5C164()
	if rf == nil {
		return ErrHardwareRequired
	}
	n := uint32(len(src))
	if n == 0 || uint32(pcmDestAddr)+n > PCMWaveRAMTotalSize {
		return ErrInvalidArg
	}
	if err := rf.WriteWaveRAM(pcmDestAddr, src); err != nil {
		return ErrInvalidArg
	}
	return nil
}

// PlayPCM configures and triggers one RF5C164 PCM channel (0..7) on the active
// desktop RF5C164Synth, or fails fast with ErrHardwareRequired when inactive.
func PlayPCM(ch PCMChannel) error {
	rf := activeRF5C164()
	if rf == nil {
		return ErrHardwareRequired
	}
	if ch.Channel >= PCMChannelCount {
		return ErrInvalidArg
	}
	rf.SetEnabled(true)
	rf.SetChannel(ch.Channel, ebitenhost.RF5C164ChannelConfig{
		ENV: ch.Env,
		PAN: ch.Pan,
		FD:  ch.FreqStep,
		LS:  ch.LoopAddr,
		ST:  ch.StartMSB,
	})
	rf.KeyOn(ch.Channel)
	return nil
}

// PlayPCMAsync triggers one RF5C164 PCM channel (0..7) on the active desktop
// RF5C164Synth, or fails fast with ErrHardwareRequired when inactive.
func PlayPCMAsync(ch PCMChannel) error {
	return PlayPCM(ch)
}

// StopPCM stops RF5C164 PCM channels matching channelMask (bit i = 1 stops ch i)
// on the active desktop RF5C164Synth, or fails fast with ErrHardwareRequired when inactive.
func StopPCM(channelMask uint8) error {
	rf := activeRF5C164()
	if rf == nil {
		return ErrHardwareRequired
	}
	if channelMask == 0xFF {
		rf.Silence()
		return nil
	}
	for i := uint8(0); i < PCMChannelCount; i++ {
		if (channelMask & (1 << i)) != 0 {
			rf.KeyOff(i)
		}
	}
	return nil
}

// LoadPCMFromDisc fails fast on host builds without Sega CD hardware.
func LoadPCMFromDisc(lba uint32, pcmDestAddr, length uint16) error {
	_, _, _ = lba, pcmDestAddr, length
	return ErrHardwareRequired
}

// RunASIC fails fast on host builds without Sega CD hardware.
func RunASIC(params ASICParams) error {
	_ = params
	return ErrHardwareRequired
}

// RunASICAsync fails fast on host builds without Sega CD hardware.
func RunASICAsync(params ASICParams) error {
	_ = params
	return ErrHardwareRequired
}

// RunASICPerspectiveAsync fails fast on host builds without Sega CD hardware.
func RunASICPerspectiveAsync(camX, camY int16, camZ, scrollY, hDot, vDot uint16) error {
	_, _, _, _, _, _ = camX, camY, camZ, scrollY, hDot, vDot
	return ErrHardwareRequired
}

// RunASICAffineAsync fails fast on host builds without Sega CD hardware.
func RunASICAffineAsync(centerX, centerY int16, scaleX, scaleY uint16, angle uint8, hDot, vDot uint16) error {
	_, _, _, _, _, _, _ = centerX, centerY, scaleX, scaleY, angle, hDot, vDot
	return ErrHardwareRequired
}

// RunASICPerspective2M fails fast on host builds without Sega CD hardware.
func RunASICPerspective2M(wordRAMBase uint32, camX, camY int16, camZ, scrollY, hDot, vDot uint16) error {
	_, _, _, _, _, _, _ = wordRAMBase, camX, camY, camZ, scrollY, hDot, vDot
	return ErrHardwareRequired
}

// RunASICAffine2M fails fast on host builds without Sega CD hardware.
func RunASICAffine2M(wordRAMBase uint32, centerX, centerY int16, scaleX, scaleY uint16, angle uint8, hDot, vDot uint16, repeat bool) error {
	_, _, _, _, _, _, _, _, _ = wordRAMBase, centerX, centerY, scaleX, scaleY, angle, hDot, vDot, repeat
	return ErrHardwareRequired
}

// KickASICAsync fails fast on host builds without Sega CD hardware.
func KickASICAsync(cmd, arg1, arg2 uint16) error {
	_, _, _ = cmd, arg1, arg2
	return ErrHardwareRequired
}

// SubSetLEDs fails fast on host builds without Sega CD hardware.
func SubSetLEDs(red, green bool) error {
	_, _ = red, green
	return ErrHardwareRequired
}

// SubReturnWordRAM fails fast on host builds without Sega CD hardware.
func SubReturnWordRAM() error { return ErrHardwareRequired }

// SubHasWordRAM returns false on host builds without Sega CD hardware.
func SubHasWordRAM() bool { return false }

// SubWordRAMMode returns WordRAM2M on host builds without Sega CD hardware.
func SubWordRAMMode() WordRAMMode { return WordRAM2M }

// SubWordRAMBank returns 0 on host builds without Sega CD hardware.
func SubWordRAMBank() uint8 { return 0 }

// SubWordRAMBase returns 0 on host builds without Sega CD hardware.
func SubWordRAMBase() uint32 { return 0 }

// SubSetWordRAMMode fails fast on host builds without Sega CD hardware.
func SubSetWordRAMMode(mode WordRAMMode) error {
	_ = mode
	return ErrHardwareRequired
}

// SubPRGCacheRange returns (0, 0) on host builds without Sega CD hardware.
func SubPRGCacheRange() (uint32, uint32) { return 0, 0 }

// SubReadSectors fails fast on host builds without Sega CD hardware.
func SubReadSectors(lba uint32, count uint16, dstAddr uint32) error {
	_, _, _ = lba, count, dstAddr
	return ErrHardwareRequired
}

// SubFindISOFile fails fast on host builds without Sega CD hardware.
func SubFindISOFile(name string) (ISOFileInfo, error) {
	_ = name
	return ISOFileInfo{}, ErrHardwareRequired
}

// SubCopyToWordRAM fails fast on host builds without Sega CD hardware.
func SubCopyToWordRAM(srcAddr, wordRAMDstAddr, byteLen uint32) error {
	_, _, _ = srcAddr, wordRAMDstAddr, byteLen
	return ErrHardwareRequired
}

// SubWriteWordRAM2M panics fast on host builds without Sega CD hardware.
func SubWriteWordRAM2M(offset uint32, src string) {
	_, _ = offset, src
	panic(ErrHardwareRequired.Error())
}

// SubReadBURAM fails fast on host builds without Sega CD hardware.
func SubReadBURAM(offset uint16, dst []byte) error {
	_, _ = offset, dst
	return ErrHardwareRequired
}

// SubWriteBURAM fails fast on host builds without Sega CD hardware.
func SubWriteBURAM(offset uint16, src []byte) error {
	_, _ = offset, src
	return ErrHardwareRequired
}

// SubPlayCDDATrack fails fast on host builds without Sega CD hardware.
func SubPlayCDDATrack(track uint8, loop bool) error {
	_, _ = track, loop
	return ErrHardwareRequired
}

// SubStopCDDA fails fast on host builds without Sega CD hardware.
func SubStopCDDA() error { return ErrHardwareRequired }

// SubPauseCDDA fails fast on host builds without Sega CD hardware.
func SubPauseCDDA(paused bool) error {
	_ = paused
	return ErrHardwareRequired
}

// SubFadeCDDA fails fast on host builds without Sega CD hardware.
func SubFadeCDDA(level, rate uint16) error {
	_, _ = level, rate
	return ErrHardwareRequired
}

// SubPCMInit fails fast on host builds without Sega CD hardware.
func SubPCMInit() error { return ErrHardwareRequired }

// SubPCMWriteWaveRAM fails fast on host builds without Sega CD hardware.
func SubPCMWriteWaveRAM(addr uint16, data []byte) error {
	_, _ = addr, data
	return ErrHardwareRequired
}

// SubPCMWriteWaveRAMString fails fast on host builds without Sega CD hardware.
func SubPCMWriteWaveRAMString(addr uint16, data string) error {
	_, _ = addr, data
	return ErrHardwareRequired
}

// SubPCMConfigureChannel fails fast on host builds without Sega CD hardware.
func SubPCMConfigureChannel(ch PCMChannel) error {
	_ = ch
	return ErrHardwareRequired
}

// SubPCMSetChannelMask fails fast on host builds without Sega CD hardware.
func SubPCMSetChannelMask(activeLowMask uint8) error {
	_ = activeLowMask
	return ErrHardwareRequired
}

// SubPCMPlay fails fast on host builds without Sega CD hardware.
func SubPCMPlay(ch PCMChannel) error {
	_ = ch
	return ErrHardwareRequired
}

// SubPCMStop fails fast on host builds without Sega CD hardware.
func SubPCMStop(channelMask uint8) error {
	_ = channelMask
	return ErrHardwareRequired
}

// SubPCMLoadDisc fails fast on host builds without Sega CD hardware.
func SubPCMLoadDisc(lba uint32, pcmDestAddr, length uint16) error {
	_, _, _ = lba, pcmDestAddr, length
	return ErrHardwareRequired
}

// SubASICStart fails fast on host builds without Sega CD hardware.
func SubASICStart(params ASICParams) error {
	_ = params
	return ErrHardwareRequired
}

// SubASICBusy returns false on host builds without Sega CD hardware.
func SubASICBusy() bool { return false }

// SubASICWait fails fast on host builds without Sega CD hardware.
func SubASICWait() error { return ErrHardwareRequired }

// DualSubSignalReady panics fast on host builds without Sega CD hardware.
func DualSubSignalReady(st DualStatus) {
	_ = st
	panic(ErrHardwareRequired.Error())
}

// DualSubWaitCommand panics fast on host builds without Sega CD hardware.
func DualSubWaitCommand(lastSeq uint8) (uint8, DualCommand) {
	_ = lastSeq
	panic(ErrHardwareRequired.Error())
}

// DualSubSignalDone panics fast on host builds without Sega CD hardware.
func DualSubSignalDone(seq uint8, st DualStatus) {
	_, _ = seq, st
	panic(ErrHardwareRequired.Error())
}

// DualSubWait2M fails fast on host builds without Sega CD hardware.
func DualSubWait2M() error { return ErrHardwareRequired }

// DualSubINT2Count returns 0 on host builds without Sega CD hardware.
func DualSubINT2Count() uint32 { return 0 }

// BIOSInitSubCPU is a no-op on host builds without Sega CD hardware.
func BIOSInitSubCPU() {}

// BIOSSubReady returns false on host builds without Sega CD hardware.
func BIOSSubReady() bool { return false }

// BIOSSubFlag returns 0 on host builds without Sega CD hardware.
func BIOSSubFlag() uint8 { return 0 }

// BIOSCDDStatus returns 0 on host builds without Sega CD hardware.
func BIOSCDDStatus() uint8 { return 0 }

// BIOSPlayTrack returns false on host builds without Sega CD hardware.
func BIOSPlayTrack(track uint16, loop bool) bool {
	_, _ = track, loop
	return false
}

// BIOSStopTrack returns false on host builds without Sega CD hardware.
func BIOSStopTrack() bool { return false }

// BIOSPauseTrack returns false on host builds without Sega CD hardware.
func BIOSPauseTrack(paused bool) bool {
	_ = paused
	return false
}

// BIOSBootDisc is a no-op on host builds without Sega CD hardware.
func BIOSBootDisc() {}

// BIOSReadBURAMDir returns false on host builds without Sega CD hardware.
func BIOSReadBURAMDir(dst []byte) bool {
	_ = dst
	return false
}

// BIOSDeleteBURAM returns false on host builds without Sega CD hardware.
func BIOSDeleteBURAM(name [11]byte) bool {
	_ = name
	return false
}

// BIOSFormatBURAM returns false on host builds without Sega CD hardware.
func BIOSFormatBURAM() bool { return false }
