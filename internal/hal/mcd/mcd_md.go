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
	asyncSpinLimit   uint32 = 64
)

var (
	ipcSeq   uint8 = IPCSeqMin
	asyncSeq uint8 = IPCAsyncSeqMin
)

func nextIPCSeq() uint8 {
	s := ipcSeq
	if s < IPCSeqMin || s > IPCSeqMax {
		s = IPCSeqMin
	}
	if s == IPCSeqMax {
		ipcSeq = IPCSeqMin
	} else {
		ipcSeq = s + 1
	}
	return s
}

func nextAsyncSeq() uint8 {
	s := asyncSeq
	if s < IPCAsyncSeqMin {
		s = IPCAsyncSeqMin
	}
	if s == 0xFF {
		asyncSeq = IPCAsyncSeqMin
	} else {
		asyncSeq = s + 1
	}
	return s
}

// drainAsyncBeforeLockstep ensures any previously fired async command (MainFlag >= 0x80)
// has been acknowledged by Sub-CPU and resets MainFlag to 0 so lockstep IPC can proceed.
func drainAsyncBeforeLockstep() error {
	prev := reg.Read8(RegCommMainFlag)
	if prev < IPCAsyncSeqMin {
		return nil
	}
	acked := false
	for i := uint32(0); i < ipcWaitLimit; i++ {
		if reg.Read8(RegCommSubFlag) == prev {
			acked = true
			break
		}
		reg.Nop()
	}
	reg.Write8(RegCommMainFlag, IPCFlagIdle)
	if !acked {
		return ErrIPCTimeout
	}
	return nil
}

// asyncMailboxReady checks non-blockingly whether the COMM mailbox is free for a
// zero-wait async fire-and-forget write. Returns false immediately when Sub-CPU is
// busy executing a command or a lockstep command is in flight.
func asyncMailboxReady() bool {
	for i := uint32(0); i < asyncSpinLimit; i++ {
		mf := reg.Read8(RegCommMainFlag)
		sf := reg.Read8(RegCommSubFlag)
		if mf == IPCFlagIdle && sf == IPCFlagIdle {
			return true
		}
		if mf >= IPCAsyncSeqMin && sf == mf {
			return true
		}
		if sf == IPCFlagBusy || (mf != IPCFlagIdle && mf < IPCAsyncSeqMin) {
			return false
		}
		reg.Nop()
	}
	return false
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

// IsWordRAMMainReady reports whether Sub-CPU has returned 2M Word RAM to Main-CPU (RET bit 0 == 1).
func IsWordRAMMainReady() bool {
	return HasWordRAMMain()
}

// MainWordRAMMode returns the active hardware Word RAM mode from bit 2 of $A12003.
func MainWordRAMMode() WordRAMMode {
	if (reg.Read8(RegMemModeByte) & uint8(MemMode1M)) != 0 {
		return WordRAM1M
	}
	return WordRAM2M
}

// MainWordRAMBank returns bit 0 (RET) of $A12003 (0 or 1).
func MainWordRAMBank() uint8 {
	return reg.Read8(RegMemModeByte) & uint8(MemModeRET)
}

// DualMainReadStatus reads Sub-CPU's latest Dual-CPU completion packet from COMSTAT0..7.
func DualMainReadStatus() DualStatus {
	tileLo := reg.Read16(RegCOMSTATBase + 4)
	csbLo := reg.Read16(RegCOMSTATBase + 6)
	hi := reg.Read16(RegCOMSTATBase + 14)
	tileUsed, csbLen := UnpackDualStatusHi(hi, tileLo, csbLo)
	return DualStatus{
		Status:         reg.Read16(RegCOMSTATBase + 0),
		Flags:          reg.Read16(RegCOMSTATBase + 2),
		TileStageUsed:  tileUsed,
		MirroredCSBLen: csbLen,
		AudioCueCmd:    reg.Read16(RegCOMSTATBase + 8),
		AudioCueArg:    reg.Read16(RegCOMSTATBase + 10),
		FrameSeqAck:    reg.Read16(RegCOMSTATBase + 12),
	}
}

// DualBootSub commands the Dual-CPU Boot SP to load SUB.BIN into Sub PRG-RAM ($008080),
// switch Word RAM to initialMode, jump to SUB.BIN, and waits for SUB.BIN to finish
// SubApp.Init (SubFlag == DualFlagReady).
func DualBootSub(initialMode WordRAMMode) (DualStatus, error) {
	var cmd IPCCommand
	cmd.Cmd = CmdBootSub
	if initialMode == WordRAM1M {
		cmd.Args[0] = 1
	}
	resp, err := SendIPCCommand(cmd)
	if err != nil {
		return DualStatus{}, err
	}
	if resp.Status != IPCStatusOK {
		return DualStatus{}, ErrIPCCommandFailed
	}
	// In Mode2M, wait until Boot SP has confirmed MODE=0 (2M) before handing 2M Word RAM
	// to Sub-CPU so SubApp.Init can zero FrameState, write mirrored .CSB banks, or preload
	// ASIC stamps without racing $FF8003 RMW against DMNA=1.
	if initialMode == WordRAM2M {
		if err := DualMainWaitWordRAMMode(WordRAM2M); err != nil {
			return DualStatus{}, err
		}
		_ = HandWordRAMToSubAsync()
	}
	// Wait for SUB.BIN to finish SubApp.Init and signal DualFlagReady (0xFF).
	const bootWaitLimit uint32 = 0x04000000
	for i := uint32(0); i < bootWaitLimit; i++ {
		if reg.Read8(RegCommSubFlag) == DualFlagReady {
			if initialMode == WordRAM2M {
				if err := WaitWordRAMMain(); err != nil {
					return DualStatus{}, err
				}
			}
			return DualMainReadStatus(), nil
		}
		reg.Nop()
	}
	return DualStatus{}, ErrIPCTimeout
}

// DualMainSubFlag returns the current Gate Array SubFlag byte ($A1200F).
func DualMainSubFlag() uint8 {
	return reg.Read8(RegCommSubFlag)
}

// DualMainSendCommand writes cmd into COMCMD0..5, publishes seq via MainFlag ($A1200E),
// and asserts IFL2 (Sub-CPU Level 2 interrupt) to wake Sub-CPU immediately.
func DualMainSendCommand(seq uint8, cmd DualCommand) {
	fsLo, fsHi := PackDualFrameSize(cmd.FrameSize)
	reg.Write16(RegCOMCMDBase+0, PackDualCmdWord(cmd.Cmd, cmd.Flags))
	reg.Write16(RegCOMCMDBase+2, cmd.Pad0)
	reg.Write16(RegCOMCMDBase+4, cmd.Pad1)
	reg.Write16(RegCOMCMDBase+6, cmd.FrameSeq)
	reg.Write16(RegCOMCMDBase+8, fsLo)
	reg.Write16(RegCOMCMDBase+10, fsHi)
	reg.Write8(RegCommMainFlag, seq)
	TriggerSubINT2()
}

// DualMainWaitAck waits until Sub-CPU acknowledges seq via SubFlag ($A1200F) and reads COMSTAT0..6.
func DualMainWaitAck(seq uint8) (DualStatus, error) {
	for i := uint32(0); i < ipcWaitLimit; i++ {
		if reg.Read8(RegCommSubFlag) == seq {
			return DualMainReadStatus(), nil
		}
		reg.Nop()
	}
	return DualStatus{}, ErrIPCTimeout
}

// DualMainWaitBankFlip spins (~1 us in 1M/1M mode) until Sub-CPU toggles RET bit 0 of $A12003.
func DualMainWaitBankFlip(oldBank uint8) (uint8, error) {
	for i := uint32(0); i < wordRAMWaitLimit; i++ {
		cur := MainWordRAMBank()
		if cur != oldBank {
			return cur, nil
		}
		reg.Nop()
	}
	return oldBank, ErrWordRAMTimeout
}

// DualMainWaitWordRAMMode spins (~1-2 us) until Gate Array MODE bit 2 of $A12003 matches want.
func DualMainWaitWordRAMMode(want WordRAMMode) error {
	for i := uint32(0); i < wordRAMWaitLimit; i++ {
		if MainWordRAMMode() == want {
			return nil
		}
		reg.Nop()
	}
	return ErrWordRAMTimeout
}

// HandWordRAMToSubAsync sets DMNA (bit 1 of 0xA12003) to hand 2M Word RAM to Sub-CPU
// without blocking, allowing a WRAM-resident Main-CPU to run 60 Hz gameplay in parallel.
func HandWordRAMToSubAsync() error {
	return RequestWordRAMSub()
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

// SetWordRAMMode validates or switches to the requested Word RAM mode on Main-CPU.
// Note: MODE bit (bit 2) is read-only on Main-CPU and controlled by Sub-CPU ($FF8003).
func SetWordRAMMode(mode WordRAMMode) error {
	if mode == WordRAM2M {
		if MainWordRAMMode() != WordRAM2M {
			var cmd IPCCommand
			cmd.Cmd = CmdWordRAMMode
			cmd.Args[0] = 0
			resp, err := SendIPCCommand(cmd)
			if err != nil {
				return err
			}
			if resp.Status != IPCStatusOK {
				return ErrIPCCommandFailed
			}
		}
		if !HasWordRAMMain() {
			return WaitWordRAMMain()
		}
		return nil
	}
	if mode == WordRAM1M {
		if MainWordRAMMode() == WordRAM1M {
			return nil
		}
		return SetWordRAM1M()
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
	if err := drainAsyncBeforeLockstep(); err != nil {
		return resp, err
	}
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
	if err := drainAsyncBeforeLockstep(); err != nil {
		return resp, err
	}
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

// StartStreamPRG starts a non-blocking background CD-ROM stream into Sub-CPU PRG-RAM
// ($010000..$07FFFF). prgDestAddr must be 8-byte aligned and fit within PRG-RAM.
func StartStreamPRG(lba uint32, sectors uint16, prgDestAddr uint32) error {
	if prgDestAddr < PRGStreamBase || prgDestAddr >= PRGStreamEnd || (prgDestAddr&7) != 0 {
		return ErrInvalidArg
	}
	totalBytes := uint32(sectors) * CDSectorBytes
	if totalBytes > PRGStreamEnd-prgDestAddr {
		return ErrInvalidArg
	}
	var cmd IPCCommand
	cmd.Cmd = CmdStreamPRGStart
	cmd.Args[0] = uint16(lba >> 16)
	cmd.Args[1] = uint16(lba)
	cmd.Args[2] = sectors
	cmd.Args[3] = uint16(prgDestAddr >> 16)
	cmd.Args[4] = uint16(prgDestAddr)
	resp, err := SendIPCCommand(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// PollStreamPRG queries the Sub-CPU background PRG-RAM CD stream status and remaining sectors.
func PollStreamPRG() (StreamStatus, uint16, error) {
	resp, err := SendIPCCommand(IPCCommand{Cmd: CmdStreamPRGPoll})
	if err != nil {
		return StreamIdle, 0, err
	}
	if resp.Status != IPCStatusOK {
		return StreamIdle, 0, ErrIPCCommandFailed
	}
	return StreamStatus(resp.Data[0] & 0xFF), resp.Data[1], nil
}

// CopyPRGToWordRAM copies byteLen bytes from Sub-CPU PRG-RAM (prgSrc) into 2M Word RAM
// at wordRAMOff and returns Word RAM ownership to Main-CPU.
func CopyPRGToWordRAM(prgSrc uint32, wordRAMOff uint32, byteLen uint32) error {
	if byteLen == 0 {
		return ErrInvalidArg
	}
	if prgSrc < PRGStreamBase || prgSrc >= PRGStreamEnd || byteLen > PRGStreamEnd-prgSrc {
		return ErrInvalidArg
	}
	if wordRAMOff > WordRAM2MSize || byteLen > WordRAM2MSize-wordRAMOff {
		return ErrInvalidArg
	}
	var cmd IPCCommand
	cmd.Cmd = CmdCopyPRGToWordRAM
	cmd.Args[0] = uint16(prgSrc >> 16)
	cmd.Args[1] = uint16(prgSrc)
	cmd.Args[2] = uint16(wordRAMOff >> 16)
	cmd.Args[3] = uint16(wordRAMOff)
	cmd.Args[4] = uint16(byteLen >> 16)
	cmd.Args[5] = uint16(byteLen)
	resp, err := SendIPCWithWordRAM(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// ReadBURAM reads length bytes from Sega CD internal Backup RAM (8000 B usable) at offset via Sub-CPU _BURAM.
// Uses Word RAM at wordRAMOffset as the transfer staging buffer.
func ReadBURAM(offset, length uint16, wordRAMOffset uint32, dst []byte) error {
	if length == 0 || uint32(offset)+uint32(length) > BackupRAMUsableSize {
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

// WriteBURAM writes src bytes into Sega CD internal Backup RAM (8000 B usable) at offset via Sub-CPU _BURAM.
// Stages src into Word RAM at wordRAMOffset before handing off to Sub-CPU.
// Writes larger than 2048 bytes (other than a full 8000-byte overwrite at offset 0) are chunked
// into 2048-byte IPC RMW transfers so existing Backup RAM blocks are preserved safely.
func WriteBURAM(offset uint16, wordRAMOffset uint32, src []byte) error {
	n := uint32(len(src))
	if n == 0 || uint32(offset)+n > BackupRAMUsableSize {
		return ErrInvalidArg
	}
	if wordRAMOffset > WordRAM2MSize || n > WordRAM2MSize-wordRAMOffset {
		return ErrInvalidArg
	}
	base := WordRAM2MAddrMain(wordRAMOffset)
	if offset == 0 && n == BackupRAMUsableSize {
		for i := uint32(0); i < n; i++ {
			reg.Write8(base+i, src[i])
		}
		var cmd IPCCommand
		cmd.Cmd = CmdBURAMWrite
		cmd.Args[0] = 0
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
	const maxRMWChunk uint32 = 2048
	pos := uint32(0)
	for pos < n {
		chunk := n - pos
		if chunk > maxRMWChunk {
			chunk = maxRMWChunk
		}
		for i := uint32(0); i < chunk; i++ {
			reg.Write8(base+i, src[pos+i])
		}
		var cmd IPCCommand
		cmd.Cmd = CmdBURAMWrite
		cmd.Args[0] = offset + uint16(pos)
		cmd.Args[1] = uint16(chunk)
		cmd.Args[2] = uint16(wordRAMOffset >> 16)
		cmd.Args[3] = uint16(wordRAMOffset)

		resp, err := SendIPCWithWordRAM(cmd)
		if err != nil {
			return err
		}
		if resp.Status != IPCStatusOK {
			return ErrIPCCommandFailed
		}
		pos += chunk
	}
	return nil
}

// UploadPCM stages src bytes in Word RAM at wordRAMOffset and commands Sub-CPU
// to copy them into RF5C164 PCM Wave RAM starting at pcmDestAddr.
func UploadPCM(pcmDestAddr uint16, wordRAMOffset uint32, src []byte) error {
	n := uint32(len(src))
	if n == 0 || n > 0xFFFF || uint32(pcmDestAddr)+n > PCMWaveRAMTotalSize {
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

// PlayPCMAsync triggers one RF5C164 PCM channel (0..7) via the zero-wait async doorbell
// mailbox (MainFlag $80..$FF) without spinning on 4-step lockstep IPC.
// Returns ErrIPCBusy immediately if Sub-CPU is currently executing another command.
func PlayPCMAsync(ch PCMChannel) error {
	if ch.Channel >= PCMChannelCount {
		return ErrInvalidArg
	}
	if !asyncMailboxReady() {
		return ErrIPCBusy
	}
	reg.Write16(RegCOMCMDBase, CmdPCMPlay)
	reg.Write16(RegCOMCMDBase+2, (uint16(ch.Channel)<<8)|uint16(ch.Env))
	reg.Write16(RegCOMCMDBase+4, (uint16(ch.Pan)<<8)|uint16(ch.StartMSB))
	reg.Write16(RegCOMCMDBase+6, ch.FreqStep)
	reg.Write16(RegCOMCMDBase+8, ch.LoopAddr)
	reg.Write8(RegCommMainFlag, nextAsyncSeq())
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

// RunASICAsync hands 2M Word RAM to Sub-CPU (DMNA=1) and dispatches the built-in
// Sub-CPU CmdASICRender (0x0050) asynchronously via the zero-wait doorbell mailbox
// without blocking Main-CPU. Requires WRAM-resident Main-CPU (layout="wram").
// Sub-CPU renders into Word RAM via $FF8058 and returns Word RAM (RET=1) when done.
func RunASICAsync(params ASICParams) error {
	if params.HDotSize == 0 || params.VDotSize == 0 {
		return ErrInvalidArg
	}
	if !asyncMailboxReady() {
		return ErrIPCBusy
	}
	cmd := BuildASICIPCCommand(params)
	reg.Write16(RegCOMCMDBase, cmd.Cmd)
	for i := uint32(0); i < 7; i++ {
		reg.Write16(RegCOMCMDBase+2+i*2, cmd.Args[i])
	}
	if err := HandWordRAMToSubAsync(); err != nil {
		return err
	}
	reg.Write8(RegCommMainFlag, nextAsyncSeq())
	return nil
}

func dispatchASICAsync7(cmd, a1, a2, a3, a4, a5, a6, a7 uint16) error {
	if !asyncMailboxReady() {
		return ErrIPCBusy
	}
	reg.Write16(RegCOMCMDBase, cmd)
	reg.Write16(RegCOMCMDBase+2, a1)
	reg.Write16(RegCOMCMDBase+4, a2)
	reg.Write16(RegCOMCMDBase+6, a3)
	reg.Write16(RegCOMCMDBase+8, a4)
	reg.Write16(RegCOMCMDBase+10, a5)
	reg.Write16(RegCOMCMDBase+12, a6)
	reg.Write16(RegCOMCMDBase+14, a7)
	_ = HandWordRAMToSubAsync()
	reg.Write8(RegCommMainFlag, nextAsyncSeq())
	return nil
}

// RunASICPerspectiveAsync hands 2M Word RAM to Sub-CPU (DMNA=1) and dispatches
// built-in Sub-CPU CmdASICPerspective (0x0051) asynchronously so the 12.5 MHz
// Sub-CPU computes the perspective trace table directly in Word RAM and runs ASIC.
func RunASICPerspectiveAsync(camX, camY int16, camZ, scrollY, hDot, vDot uint16) error {
	if hDot == 0 || vDot == 0 {
		return ErrInvalidArg
	}
	return dispatchASICAsync7(CmdASICPerspective, uint16(camX), uint16(camY), camZ, scrollY, hDot, vDot, 0)
}

// RunASICAffineAsync hands 2M Word RAM to Sub-CPU (DMNA=1) and dispatches
// built-in Sub-CPU CmdASICAffine (0x0052) asynchronously so the 12.5 MHz
// Sub-CPU computes sin/cos and the affine trace table directly in Word RAM and runs ASIC.
func RunASICAffineAsync(centerX, centerY int16, scaleX, scaleY uint16, angle uint8, hDot, vDot uint16) error {
	if hDot == 0 || vDot == 0 || vDot > 255 {
		return ErrInvalidArg
	}
	return dispatchASICAsync7(CmdASICAffine, uint16(centerX), uint16(centerY), scaleX, scaleY, (uint16(angle)<<8)|(vDot&0xFF), hDot, 0)
}

// RunASICPerspective2M synchronously runs Sub-CPU CmdASICPerspective (0x0051)
// via the WRAM-resident Word RAM handoff trampoline (safe in layout="2m" and "wram").
// wordRAMBase must be 256-byte aligned; when non-zero, uses the compact 32 KB ASIC
// layout (stamps +0x0000, map +0x4000, trace +0x4800, img +0x5000).
func RunASICPerspective2M(wordRAMBase uint32, camX, camY int16, camZ, scrollY, hDot, vDot uint16) error {
	if hDot == 0 || vDot == 0 || vDot > 256 || (wordRAMBase&0xFF) != 0 {
		return ErrInvalidArg
	}
	if wordRAMBase != 0 && wordRAMBase > WordRAM2MSize-ASIC2MWindowSize {
		return ErrInvalidArg
	}
	var cmd IPCCommand
	cmd.Cmd = CmdASICPerspective
	cmd.Args[0] = uint16(camX)
	cmd.Args[1] = uint16(camY)
	cmd.Args[2] = camZ
	cmd.Args[3] = scrollY
	cmd.Args[4] = hDot
	cmd.Args[5] = vDot
	cmd.Args[6] = EncodeASIC2MCmd7(wordRAMBase, true)
	resp, err := SendIPCWithWordRAM(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// RunASICAffine2M synchronously runs Sub-CPU CmdASICAffine (0x0052) via the
// WRAM-resident Word RAM handoff trampoline (safe in layout="2m" and "wram").
// wordRAMBase must be 256-byte aligned; when non-zero, uses the compact 32 KB ASIC
// layout (stamps +0x0000, map +0x4000, trace +0x4800, img +0x5000).
// Setting repeat=false disables stamp-map wrapping (RPT=0) so out-of-bounds
// texels render transparent dot 0.
func RunASICAffine2M(wordRAMBase uint32, centerX, centerY int16, scaleX, scaleY uint16, angle uint8, hDot, vDot uint16, repeat bool) error {
	if hDot == 0 || vDot == 0 || vDot > 255 || (wordRAMBase&0xFF) != 0 {
		return ErrInvalidArg
	}
	if wordRAMBase != 0 && wordRAMBase > WordRAM2MSize-ASIC2MWindowSize {
		return ErrInvalidArg
	}
	var cmd IPCCommand
	cmd.Cmd = CmdASICAffine
	cmd.Args[0] = uint16(centerX)
	cmd.Args[1] = uint16(centerY)
	cmd.Args[2] = scaleX
	cmd.Args[3] = scaleY
	cmd.Args[4] = (uint16(angle) << 8) | (vDot & 0xFF)
	cmd.Args[5] = hDot
	cmd.Args[6] = EncodeASIC2MCmd7(wordRAMBase, repeat)
	resp, err := SendIPCWithWordRAM(cmd)
	if err != nil {
		return err
	}
	if resp.Status != IPCStatusOK {
		return ErrIPCCommandFailed
	}
	return nil
}

// KickASICAsync dispatches an asynchronous Sub-CPU command (typically a custom 0x8000+
// WRAM-mode Graphics ASIC render command) via the zero-wait async doorbell mailbox
// without blocking Main-CPU. Pair with HandWordRAMToSubAsync() and IsWordRAMMainReady().
func KickASICAsync(cmd, arg1, arg2 uint16) error {
	if !asyncMailboxReady() {
		return ErrIPCBusy
	}
	reg.Write16(RegCOMCMDBase, cmd)
	reg.Write16(RegCOMCMDBase+2, arg1)
	reg.Write16(RegCOMCMDBase+4, arg2)
	reg.Write8(RegCommMainFlag, nextAsyncSeq())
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

// SubWordRAMMode is only valid on Sub-CPU.
func SubWordRAMMode() WordRAMMode { return WordRAM2M }

// SubWordRAMBank is only valid on Sub-CPU.
func SubWordRAMBank() uint8 { return 0 }

// SubWordRAMBase is only valid on Sub-CPU.
func SubWordRAMBase() uint32 { return 0 }

// SubSetWordRAMMode is only valid on Sub-CPU.
func SubSetWordRAMMode(mode WordRAMMode) error {
	_ = mode
	return ErrSubCPUOnly
}

// SubPRGCacheRange is only valid on Sub-CPU.
func SubPRGCacheRange() (uint32, uint32) { return 0, 0 }

// SubReadSectors is only valid on Sub-CPU.
func SubReadSectors(lba uint32, count uint16, dstAddr uint32) error {
	_, _, _ = lba, count, dstAddr
	return ErrSubCPUOnly
}

// SubFindISOFile is only valid on Sub-CPU.
func SubFindISOFile(name string) (ISOFileInfo, error) {
	_ = name
	return ISOFileInfo{}, ErrSubCPUOnly
}

// SubCopyToWordRAM is only valid on Sub-CPU.
func SubCopyToWordRAM(srcAddr, wordRAMDstAddr, byteLen uint32) error {
	_, _, _ = srcAddr, wordRAMDstAddr, byteLen
	return ErrSubCPUOnly
}

// SubWriteWordRAM2M is only valid on Sub-CPU.
func SubWriteWordRAM2M(offset uint32, src string) {
	_, _ = offset, src
}

// SubReadBURAM is only valid on Sub-CPU.
func SubReadBURAM(offset uint16, dst []byte) error {
	_, _ = offset, dst
	return ErrSubCPUOnly
}

// SubWriteBURAM is only valid on Sub-CPU.
func SubWriteBURAM(offset uint16, src []byte) error {
	_, _ = offset, src
	return ErrSubCPUOnly
}

// SubPlayCDDATrack is only valid on Sub-CPU.
func SubPlayCDDATrack(track uint8, loop bool) error {
	_, _ = track, loop
	return ErrSubCPUOnly
}

// SubStopCDDA is only valid on Sub-CPU.
func SubStopCDDA() error { return ErrSubCPUOnly }

// SubPauseCDDA is only valid on Sub-CPU.
func SubPauseCDDA(paused bool) error {
	_ = paused
	return ErrSubCPUOnly
}

// SubFadeCDDA is only valid on Sub-CPU.
func SubFadeCDDA(level, rate uint16) error {
	_, _ = level, rate
	return ErrSubCPUOnly
}

// SubPCMInit is only valid on Sub-CPU.
func SubPCMInit() error { return ErrSubCPUOnly }

// SubPCMWriteWaveRAM is only valid on Sub-CPU.
func SubPCMWriteWaveRAM(addr uint16, data []byte) error {
	_, _ = addr, data
	return ErrSubCPUOnly
}

// SubPCMWriteWaveRAMString is only valid on Sub-CPU.
func SubPCMWriteWaveRAMString(addr uint16, data string) error {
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

// SubPCMPlay is only valid on Sub-CPU.
func SubPCMPlay(ch PCMChannel) error {
	_ = ch
	return ErrSubCPUOnly
}

// SubPCMStop is only valid on Sub-CPU.
func SubPCMStop(channelMask uint8) error {
	_ = channelMask
	return ErrSubCPUOnly
}

// SubPCMLoadDisc is only valid on Sub-CPU.
func SubPCMLoadDisc(lba uint32, pcmDestAddr, length uint16) error {
	_, _, _ = lba, pcmDestAddr, length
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

// DualSubSignalReady is only valid on Sub-CPU.
func DualSubSignalReady(st DualStatus) { _ = st }

// DualSubWaitCommand is only valid on Sub-CPU.
func DualSubWaitCommand(lastSeq uint8) (uint8, DualCommand) {
	_ = lastSeq
	return 0, DualCommand{}
}

// DualSubSignalDone is only valid on Sub-CPU.
func DualSubSignalDone(seq uint8, st DualStatus) { _, _ = seq, st }

// DualSubWait2M is only valid on Sub-CPU.
func DualSubWait2M() error { return ErrSubCPUOnly }

// DualSubINT2Count is only valid on Sub-CPU.
func DualSubINT2Count() uint32 { return 0 }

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
