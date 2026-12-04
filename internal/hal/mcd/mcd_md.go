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

//go:build chibiten_md && !chibiten_scd_sub

package mcd

import "github.com/danicat/chibiten/internal/hal/reg"

const (
	ipcWaitLimit     uint32 = 0x00100000
	wordRAMWaitLimit uint32 = 0x00100000
)

var ipcSeq uint8 = IPCSeqMin

func nextIPCSeq() uint8 {
	s := ipcSeq
	if s < IPCSeqMin {
		s = IPCSeqMin
	}
	if s == 0xFF {
		ipcSeq = IPCSeqMin
	} else {
		ipcSeq = s + 1
	}
	return s
}

// InitGateArray configures the Main-CPU Gate Array reset, bus request, INT2, and PRG bank state.
func InitGateArray(cfg GateArrayControl) error {
	var ctrl uint16
	if cfg.SubResetReleased {
		ctrl |= ResetBitSRES
	}
	if cfg.SubBusRequested {
		ctrl |= ResetBitSBRQ
	}
	if cfg.TriggerIFL2 {
		ctrl |= ResetBitIFL2
	}
	reg.Write16(RegResetBusReq, ctrl)
	SetPRGBank(cfg.PRGBank)
	return nil
}

// SetPRGBank selects the 128 KB Sub-CPU PRG-RAM bank (0..3) visible to Main-CPU at 0x020000.
func SetPRGBank(bank uint8) {
	cur := reg.Read8(RegMemModeByte)
	// Clear DMNA (bit 1) along with BK1..0 (bits 7..6) so RMW never re-triggers a Word RAM handoff.
	cur = (cur & 0x3D) | ((bank & 0x03) << 6)
	reg.Write8(RegMemModeByte, cur)
}

// SetHintVector programs the Main-CPU Level 4 HBlank vector mirror at 0xA12006.
func SetHintVector(addr uint32) {
	reg.Write16(RegHIntVector, uint16(addr))
}

// TriggerSubINT2 asserts IFL2 (bit 8 of 0xA12000) to interrupt the Sub-CPU.
func TriggerSubINT2() {
	cur := reg.Read16(RegResetBusReq)
	reg.Write16(RegResetBusReq, cur|ResetBitIFL2)
}

// HasWordRAMMain reports whether Main-CPU currently owns Word RAM in 2M mode (RET == 1).
func HasWordRAMMain() bool {
	return (reg.Read8(RegMemModeByte) & uint8(MemModeRET)) != 0
}

// RequestWordRAMSub sets DMNA (bit 1 of 0xA12003) to hand Word RAM ownership to Sub-CPU
// in 2M mode or request a bank swap in 1M mode.
func RequestWordRAMSub() error {
	cur := reg.Read8(RegMemModeByte)
	reg.Write8(RegMemModeByte, cur|uint8(MemModeDMNA))
	return nil
}

// WaitWordRAMMain polls 0xA12003 until RET == 1 (Main-CPU owns Word RAM).
func WaitWordRAMMain() error {
	for i := uint32(0); i < wordRAMWaitLimit; i++ {
		if HasWordRAMMain() {
			return nil
		}
		reg.Nop()
	}
	return ErrWordRAMTimeout
}

// SetWordRAMMode validates or waits for the requested Word RAM mode on Main-CPU.
// Note: MODE bit (bit 2) is read-only on Main-CPU and controlled by Sub-CPU ($FF8003).
func SetWordRAMMode(mode WordRAMMode) error {
	if mode == WordRAM2M {
		if !HasWordRAMMain() {
			return WaitWordRAMMain()
		}
		return nil
	}
	if mode == WordRAM1M {
		return RequestWordRAMSub()
	}
	return ErrInvalidArg
}

// SwapWordRAM hands Word RAM to Sub-CPU and waits until Sub-CPU returns it.
func SwapWordRAM() error {
	if err := RequestWordRAMSub(); err != nil {
		return err
	}
	return WaitWordRAMMain()
}

// SetWordRAM1M switches Sega CD Word RAM into 1M/1M double-buffered mode via Sub-CPU IPC.
// Main-CPU must be executing from WRAM (-cd-layout=wram) before calling SetWordRAM1M.
func SetWordRAM1M() error {
	var cmd IPCCommand
	cmd.Cmd = CmdWordRAMMode
	cmd.Args[0] = 1
	resp, err := SendIPCCommand(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// SwapWordRAM1M toggles the active 1M/1M Word RAM banks between Main-CPU and Sub-CPU
// and returns the new Main-CPU bank index (0 or 1).
func SwapWordRAM1M() (uint8, error) {
	resp, err := SendIPCCommand(IPCCommand{Cmd: CmdWordRAMSwap})
	if err != nil {
		return 0, err
	}
	if resp.Status != IPCStatusOK {
		return 0, ErrIPCCommandFailed
	}
	return uint8(resp.Data[0] & 0x01), nil
}

// SendIPCCommand executes one lockstep Main->Sub COMM command via 0xA1200E-0xA1202F.
func SendIPCCommand(cmd IPCCommand) (IPCResponse, error) {
	var resp IPCResponse
	// 1. Wait for Sub-CPU idle (SubFlag == 0).
	idle := false
	for i := uint32(0); i < ipcWaitLimit; i++ {
		if reg.Read8(RegCommSubFlag) == IPCFlagIdle {
			idle = true
			break
		}
		reg.Nop()
	}
	if !idle {
		return resp, ErrIPCTimeout
	}

	// 2. Write COMCMD0..7.
	reg.Write16(RegCOMCMDBase, cmd.Cmd)
	for i := uint32(0); i < 7; i++ {
		reg.Write16(RegCOMCMDBase+2+i*2, cmd.Args[i])
	}

	// 3. Signal Sub-CPU with non-zero, non-busy sequence byte (2..255).
	seq := nextIPCSeq()
	reg.Write8(RegCommMainFlag, seq)

	// 4. Wait for Sub-CPU completion (SubFlag == seq).
	done := false
	for i := uint32(0); i < ipcWaitLimit; i++ {
		if reg.Read8(RegCommSubFlag) == seq {
			done = true
			break
		}
		reg.Nop()
	}
	if !done {
		reg.Write8(RegCommMainFlag, IPCFlagIdle)
		return resp, ErrIPCTimeout
	}

	// 5. Read COMSTAT0..7 and release handshake.
	resp.Status = reg.Read16(RegCOMSTATBase)
	for i := uint32(0); i < 7; i++ {
		resp.Data[i] = reg.Read16(RegCOMSTATBase + 2 + i*2)
	}
	reg.Write8(RegCommMainFlag, IPCFlagIdle)
	return resp, nil
}

// callWordRAMTrampoline jumps to the WRAM-resident 68000 trampoline installed by
// rom.BuildSegaCDMainBinary at WordRAMTrampolineAddr ($00FF0014). The trampoline
// executes entirely from Main WRAM so it can safely hand Word RAM 2M ($200000) to
// Sub-CPU, run the lockstep COMM IPC handshake, wait for RET==1, and RTS back.
//
//go:noinline
//chibiten:asm
func callWordRAMTrampoline() {
	reg.EmitM68k(0x4EB9, uint16(WordRAMTrampolineAddr>>16), uint16(WordRAMTrampolineAddr&0xFFFF))
}

// SendIPCWithWordRAM hands Word RAM to Sub-CPU, executes cmd via the WRAM-resident
// trampoline, and returns COMSTAT0..7 after Word RAM ownership returns to Main-CPU.
func SendIPCWithWordRAM(cmd IPCCommand) (IPCResponse, error) {
	var resp IPCResponse
	// 1. Wait for Sub-CPU idle (SubFlag == 0) while Main-CPU still owns Word RAM.
	idle := false
	for i := uint32(0); i < ipcWaitLimit; i++ {
		if reg.Read8(RegCommSubFlag) == IPCFlagIdle {
			idle = true
			break
		}
		reg.Nop()
	}
	if !idle {
		return resp, ErrIPCTimeout
	}

	// 2. Write COMCMD0..7 while still executing from Word RAM.
	reg.Write16(RegCOMCMDBase, cmd.Cmd)
	for i := uint32(0); i < 7; i++ {
		reg.Write16(RegCOMCMDBase+2+i*2, cmd.Args[i])
	}

	// 3. Pass sequence byte to WRAM trampoline and run DMNA + COMM IPC + RET from WRAM.
	seq := nextIPCSeq()
	reg.Write8(WordRAMTrampolineSeqAddr, seq)
	callWordRAMTrampoline()

	// 4. Word RAM has been returned to Main-CPU; read COMSTAT0..7.
	resp.Status = reg.Read16(RegCOMSTATBase)
	for i := uint32(0); i < 7; i++ {
		resp.Data[i] = reg.Read16(RegCOMSTATBase + 2 + i*2)
	}
	return resp, nil
}

// Ping verifies the Sub-CPU SP driver is alive and responding on COMM IPC.
func Ping() (uint16, error) {
	resp, err := SendIPCCommand(IPCCommand{Cmd: CmdPing})
	if err != nil {
		return 0, err
	}
	if resp.Status != IPCStatusOK {
		return resp.Data[0], ErrIPCCommandFailed
	}
	return resp.Data[0], nil
}

// PlayCDDATrack requests Sub-CPU _CDBIOS playback of audio track (1..99).
func PlayCDDATrack(track uint8, loop bool) error {
	if track == 0 || track > 99 {
		return ErrInvalidArg
	}
	var loopFlag uint16
	if loop {
		loopFlag = 1
	}
	var cmd IPCCommand
	cmd.Cmd = CmdCDPlay
	cmd.Args[0] = uint16(track)
	cmd.Args[1] = loopFlag
	resp, err := SendIPCCommand(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// StopCDDA stops active CD-DA audio playback via Sub-CPU _CDBIOS.
func StopCDDA() error {
	resp, err := SendIPCCommand(IPCCommand{Cmd: CmdCDStop})
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// PauseCDDA pauses (paused=true) or resumes (paused=false) CD-DA audio playback.
func PauseCDDA(paused bool) error {
	var cmd IPCCommand
	cmd.Cmd = CmdCDPause
	if paused {
		cmd.Args[0] = 1
	}
	resp, err := SendIPCCommand(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// FadeCDDA sets or fades CD-DA audio volume via Sub-CPU _CDBIOS (FDRSET when rate==0, FDRCHG when rate>0).
// Level ranges from 0 (mute) to 1024 (full volume).
func FadeCDDA(level, rate uint16) error {
	if level > 0x0400 {
		level = 0x0400
	}
	var cmd IPCCommand
	cmd.Cmd = CmdCDFade
	cmd.Args[0] = level
	cmd.Args[1] = rate
	resp, err := SendIPCCommand(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// FindISOFile queries the Sub-CPU ISO-9660 root directory for an 8.3 filename.
func FindISOFile(name string) (ISOFileInfo, error) {
	var info ISOFileInfo
	if len(name) == 0 {
		return info, ErrInvalidArg
	}
	packed := PackFilename12(name)
	var cmd IPCCommand
	cmd.Cmd = CmdFindFile
	for i := 0; i < 6; i++ {
		cmd.Args[i] = packed[i]
	}
	resp, err := SendIPCCommand(cmd)
	if err != nil {
		return info, err
	}
	if resp.Status == IPCStatusNotFound {
		return info, ErrFileNotFound
	}
	if resp.Status != IPCStatusOK {
		return info, ErrIPCCommandFailed
	}
	info.LBA = uint32(resp.Data[0])<<16 | uint32(resp.Data[1])
	info.Size = uint32(resp.Data[2])<<16 | uint32(resp.Data[3])
	return info, nil
}

// ReadCDSector reads req.Count ISO-9660 sectors starting at req.LBA into Word RAM at req.DestAddr.
// If len(dst) > 0, copies len(dst) bytes from Word RAM into dst after ownership returns to Main-CPU.
func ReadCDSector(req CDSectorRequest, dst []byte) error {
	if req.Count == 0 {
		return ErrInvalidArg
	}
	totalBytes := uint32(req.Count) * CDSectorBytes
	if req.DestAddr > WordRAM2MSize || totalBytes > WordRAM2MSize-req.DestAddr {
		return ErrInvalidArg
	}
	if uint32(len(dst)) > totalBytes {
		return ErrInvalidArg
	}

	var cmd IPCCommand
	cmd.Cmd = CmdReadSectors
	cmd.Args[0] = uint16(req.LBA >> 16)
	cmd.Args[1] = uint16(req.LBA)
	cmd.Args[2] = req.Count
	cmd.Args[3] = uint16(req.DestAddr >> 16)
	cmd.Args[4] = uint16(req.DestAddr)

	resp, err := SendIPCWithWordRAM(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	if len(dst) > 0 {
		base := WordRAM2MAddrMain(req.DestAddr)
		for i := uint32(0); i < uint32(len(dst)); i++ {
			dst[i] = reg.Read8(base + i)
		}
	}
	return nil
}

// ReadBURAM reads length bytes from Sega CD internal Backup RAM (8 KB) at offset via Sub-CPU _BURAM.
// Uses Word RAM at wordRAMOffset as the transfer staging buffer.
func ReadBURAM(offset, length uint16, wordRAMOffset uint32, dst []byte) error {
	if length == 0 || uint32(offset)+uint32(length) > BackupRAMSize {
		return ErrInvalidArg
	}
	if wordRAMOffset > WordRAM2MSize || uint32(length) > WordRAM2MSize-wordRAMOffset || len(dst) < int(length) {
		return ErrInvalidArg
	}
	var cmd IPCCommand
	cmd.Cmd = CmdBURAMRead
	cmd.Args[0] = offset
	cmd.Args[1] = length
	cmd.Args[2] = uint16(wordRAMOffset >> 16)
	cmd.Args[3] = uint16(wordRAMOffset)

	resp, err := SendIPCWithWordRAM(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	base := WordRAM2MAddrMain(wordRAMOffset)
	for i := uint32(0); i < uint32(length); i++ {
		dst[i] = reg.Read8(base + i)
	}
	return nil
}

// WriteBURAM writes src bytes into Sega CD internal Backup RAM (8 KB) at offset via Sub-CPU _BURAM.
// Stages src into Word RAM at wordRAMOffset before handing off to Sub-CPU.
func WriteBURAM(offset uint16, wordRAMOffset uint32, src []byte) error {
	n := uint32(len(src))
	if n == 0 || uint32(offset)+n > BackupRAMSize {
		return ErrInvalidArg
	}
	if wordRAMOffset > WordRAM2MSize || n > WordRAM2MSize-wordRAMOffset {
		return ErrInvalidArg
	}
	base := WordRAM2MAddrMain(wordRAMOffset)
	for i := uint32(0); i < n; i++ {
		reg.Write8(base+i, src[i])
	}
	var cmd IPCCommand
	cmd.Cmd = CmdBURAMWrite
	cmd.Args[0] = offset
	cmd.Args[1] = uint16(n)
	cmd.Args[2] = uint16(wordRAMOffset >> 16)
	cmd.Args[3] = uint16(wordRAMOffset)

	resp, err := SendIPCWithWordRAM(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// UploadPCM stages src bytes in Word RAM at wordRAMOffset and commands Sub-CPU
// to copy them into RF5C164 PCM Wave RAM starting at pcmDestAddr.
func UploadPCM(pcmDestAddr uint16, wordRAMOffset uint32, src []byte) error {
	n := uint32(len(src))
	if n == 0 || uint32(pcmDestAddr)+n > PCMWaveRAMTotalSize {
		return ErrInvalidArg
	}
	if wordRAMOffset > WordRAM2MSize || n > WordRAM2MSize-wordRAMOffset {
		return ErrInvalidArg
	}
	base := WordRAM2MAddrMain(wordRAMOffset)
	for i := uint32(0); i < n; i++ {
		reg.Write8(base+i, src[i])
	}
	var cmd IPCCommand
	cmd.Cmd = CmdPCMUpload
	cmd.Args[0] = pcmDestAddr
	cmd.Args[1] = uint16(n)
	cmd.Args[2] = uint16(wordRAMOffset >> 16)
	cmd.Args[3] = uint16(wordRAMOffset)

	resp, err := SendIPCWithWordRAM(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// PlayPCM configures and triggers one RF5C164 PCM channel (0..7) via Sub-CPU IPC.
func PlayPCM(ch PCMChannel) error {
	if ch.Channel >= PCMChannelCount {
		return ErrInvalidArg
	}
	var cmd IPCCommand
	cmd.Cmd = CmdPCMPlay
	cmd.Args[0] = (uint16(ch.Channel) << 8) | uint16(ch.Env)
	cmd.Args[1] = (uint16(ch.Pan) << 8) | uint16(ch.StartMSB)
	cmd.Args[2] = ch.FreqStep
	cmd.Args[3] = ch.LoopAddr

	resp, err := SendIPCCommand(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// StopPCM stops all RF5C164 PCM channels whose bits are set in channelMask (bit i = ch i).
func StopPCM(channelMask uint8) error {
	var cmd IPCCommand
	cmd.Cmd = CmdPCMStop
	cmd.Args[0] = uint16(channelMask)

	resp, err := SendIPCCommand(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// LoadPCMFromDisc streams length bytes directly from ISO-9660 LBA on the disc
// through Sub-CPU PRG RAM into RF5C164 PCM Wave RAM at pcmDestAddr without
// touching Main-CPU Word RAM.
func LoadPCMFromDisc(lba uint32, pcmDestAddr, length uint16) error {
	if length == 0 || uint32(pcmDestAddr)+uint32(length) > PCMWaveRAMTotalSize {
		return ErrInvalidArg
	}
	var cmd IPCCommand
	cmd.Cmd = CmdPCMLoadDisc
	cmd.Args[0] = uint16(lba >> 16)
	cmd.Args[1] = uint16(lba)
	cmd.Args[2] = pcmDestAddr
	cmd.Args[3] = length

	resp, err := SendIPCCommand(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// RunASIC hands Word RAM to Sub-CPU, triggers the Graphics ASIC rotation/scaling engine
// with params, and waits for Sub-CPU to return Word RAM with the rendered image buffer.
func RunASIC(params ASICParams) error {
	if params.HDotSize == 0 || params.VDotSize == 0 {
		return ErrInvalidArg
	}
	cmd := BuildASICIPCCommand(params)
	resp, err := SendIPCWithWordRAM(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// Sub-CPU direct MMIO entry points fail fast when compiled for Main-CPU.

// SubSetLEDs is only valid on Sub-CPU.
func SubSetLEDs(red, green bool) error {
	_, _ = red, green
	return ErrSubCPUOnly
}

// SubReturnWordRAM is only valid on Sub-CPU.
func SubReturnWordRAM() error { return ErrSubCPUOnly }

// SubHasWordRAM is only valid on Sub-CPU.
func SubHasWordRAM() bool { return false }

// SubSetWordRAMMode is only valid on Sub-CPU.
func SubSetWordRAMMode(mode WordRAMMode) error {
	_ = mode
	return ErrSubCPUOnly
}

// SubPCMInit is only valid on Sub-CPU.
func SubPCMInit() error { return ErrSubCPUOnly }

// SubPCMWriteWaveRAM is only valid on Sub-CPU.
func SubPCMWriteWaveRAM(addr uint16, data []byte) error {
	_, _ = addr, data
	return ErrSubCPUOnly
}

// SubPCMConfigureChannel is only valid on Sub-CPU.
func SubPCMConfigureChannel(ch PCMChannel) error {
	_ = ch
	return ErrSubCPUOnly
}

// SubPCMSetChannelMask is only valid on Sub-CPU.
func SubPCMSetChannelMask(activeLowMask uint8) error {
	_ = activeLowMask
	return ErrSubCPUOnly
}

// SubASICStart is only valid on Sub-CPU.
func SubASICStart(params ASICParams) error {
	_ = params
	return ErrSubCPUOnly
}

// SubASICBusy is only valid on Sub-CPU.
func SubASICBusy() bool { return false }

// SubASICWait is only valid on Sub-CPU.
func SubASICWait() error { return ErrSubCPUOnly }

const (
	biosUIModeReady   uint8  = 0xB0
	biosUICmdPlay     uint8  = 0xB1
	biosUICmdStop     uint8  = 0xB2
	biosUICmdPause    uint8  = 0xB3
	biosUICmdBURAMDir uint8  = 0xB5
	biosUICmdBURAMDel uint8  = 0xB6
	biosUICmdBURAMFmt uint8  = 0xB7
	biosHelperInit    uint32 = 0x00016000
	biosHelperBoot    uint32 = 0x00016080
)

//go:noinline
//chibiten:asm
func callBIOSInitSubCPU() {
	reg.EmitM68k(0x4EB9, uint16(biosHelperInit>>16), uint16(biosHelperInit&0xFFFF))
}

//go:noinline
//chibiten:asm
func jumpBIOSBootDisc() {
	reg.EmitM68k(0x4EF9, uint16(biosHelperBoot>>16), uint16(biosHelperBoot&0xFFFF))
}

// BIOSInitSubCPU initializes the embedded Sub-CPU BIOS at $010000 and starts
// Sub-CPU in interactive UI mode ($B0) when running inside the 128 KB Universal BIOS.
func BIOSInitSubCPU() {
	// Only invoke when running as the 128 KB Universal CD BIOS (Sub BIOS marker at $010000).
	marker := reg.Read32(0x00010000)
	if marker == 0 || marker == 0xFFFFFFFF {
		return
	}
	callBIOSInitSubCPU()
}

// BIOSSubReady reports whether the Sub-CPU BIOS has finished CDD settle and is
// ready to accept interactive BIOS UI commands ($B0).
func BIOSSubReady() bool {
	return reg.Read8(RegCommSubFlag) == biosUIModeReady
}

// BIOSSubFlag returns the raw Gate Array SubFlag ($A1200F) byte for BIOS diagnostics.
func BIOSSubFlag() uint8 {
	return reg.Read8(RegCommSubFlag)
}

// BIOSCDDStatus returns the live (RS0<<4)|RS1 CDD status byte mirrored in COMSTAT7 ($A1202E).
func BIOSCDDStatus() uint8 {
	return uint8(reg.Read16(RegCOMSTATBase + 14))
}

func sendBIOSUICmd(cmd uint8) bool {
	if !BIOSSubReady() {
		return false
	}
	reg.Write8(RegCommMainFlag, cmd)
	for i := uint32(0); i < ipcWaitLimit; i++ {
		if reg.Read8(RegCommSubFlag) == cmd {
			reg.Write8(RegCommMainFlag, biosUIModeReady)
			for j := uint32(0); j < ipcWaitLimit; j++ {
				if reg.Read8(RegCommSubFlag) == biosUIModeReady {
					return true
				}
				reg.Nop()
			}
			return false
		}
		reg.Nop()
	}
	reg.Write8(RegCommMainFlag, biosUIModeReady)
	return false
}

// BIOSPlayTrack plays a CD-DA audio track via the Sub-CPU BIOS UI loop.
func BIOSPlayTrack(track uint16, loop bool) bool {
	if !BIOSSubReady() {
		return false
	}
	reg.Write16(RegCOMCMDBase+2, track)
	if loop {
		reg.Write16(RegCOMCMDBase+4, 1)
	} else {
		reg.Write16(RegCOMCMDBase+4, 0)
	}
	return sendBIOSUICmd(biosUICmdPlay)
}

// BIOSStopTrack stops CD-DA audio playback via the Sub-CPU BIOS UI loop.
func BIOSStopTrack() bool {
	return sendBIOSUICmd(biosUICmdStop)
}

// BIOSPauseTrack pauses or resumes CD-DA audio playback via the Sub-CPU BIOS UI loop.
func BIOSPauseTrack(paused bool) bool {
	if !BIOSSubReady() {
		return false
	}
	if paused {
		reg.Write16(RegCOMCMDBase+2, 1)
	} else {
		reg.Write16(RegCOMCMDBase+2, 0)
	}
	return sendBIOSUICmd(biosUICmdPause)
}

// BIOSBootDisc hands off from the interactive BIOS UI to the disc's IP/SP boot loader.
func BIOSBootDisc() {
	if !BIOSSubReady() {
		return
	}
	jumpBIOSBootDisc()
}

// BIOSReadBURAMDir copies the internal Sega CD Backup RAM superblock + directory
// (up to 176 bytes) from Sub-CPU Backup RAM via Word RAM 2M ($200000).
func BIOSReadBURAMDir(dst []byte) bool {
	if len(dst) == 0 || !BIOSSubReady() {
		return false
	}
	// Ensure Sub-CPU owns Word RAM 2M before requesting directory copy.
	_ = RequestWordRAMSub()
	if !sendBIOSUICmd(biosUICmdBURAMDir) {
		return false
	}
	if err := WaitWordRAMMain(); err != nil {
		return false
	}
	n := len(dst)
	if n > 176 {
		n = 176
	}
	for i := 0; i < n; i++ {
		dst[i] = reg.Read8(WordRAM2MAddrMain(uint32(i)))
	}
	// Return Word RAM 2M to Sub-CPU for subsequent commands or disc boot.
	_ = RequestWordRAMSub()
	return true
}

// BIOSDeleteBURAM deletes a named 11-byte file from Sega CD internal Backup RAM.
func BIOSDeleteBURAM(name [11]byte) bool {
	if !BIOSSubReady() {
		return false
	}
	reg.Write16(RegCOMCMDBase+2, uint16(name[0])<<8|uint16(name[1]))
	reg.Write16(RegCOMCMDBase+4, uint16(name[2])<<8|uint16(name[3]))
	reg.Write16(RegCOMCMDBase+6, uint16(name[4])<<8|uint16(name[5]))
	reg.Write16(RegCOMCMDBase+8, uint16(name[6])<<8|uint16(name[7]))
	reg.Write16(RegCOMCMDBase+10, uint16(name[8])<<8|uint16(name[9]))
	reg.Write16(RegCOMCMDBase+12, uint16(name[10])<<8)
	return sendBIOSUICmd(biosUICmdBURAMDel)
}

// BIOSFormatBURAM formats Sega CD internal Backup RAM via Sub-CPU _BURAM.
func BIOSFormatBURAM() bool {
	return sendBIOSUICmd(biosUICmdBURAMFmt)
}
