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

package rom

import (
	"encoding/binary"
	"fmt"

	"github.com/danicat/chibiten/internal/arch/m68k"
)

// Sega CD lockstep Gate Array COMM IPC protocol constants (shared with internal/hal/mcd).
//
// Handshake:
//  1. Idle: SubFlag ($A1200F / $FF800F) == 0x00.
//  2. Main waits for SubFlag == 0, writes COMCMD0 (cmd) + COMCMD1..7 (args),
//     then writes MainFlag ($A1200E) = seq (non-zero).
//  3. Sub sees MainFlag != 0, sets SubFlag = 0x01 (busy), executes command,
//     writes COMSTAT0..7, then sets SubFlag = MainFlag.
//  4. Main waits for SubFlag == MainFlag, reads COMSTAT0..7, clears MainFlag = 0.
//  5. Sub waits for MainFlag == 0, clears SubFlag = 0.
const (
	SCDCmdPing             uint16 = 0x0001
	SCDCmdWordRAMMode      uint16 = 0x0002
	SCDCmdWordRAMSwap      uint16 = 0x0003
	SCDCmdBootSub          uint16 = 0x0004
	SCDCmdCDPlay           uint16 = 0x0010
	SCDCmdCDStop           uint16 = 0x0011
	SCDCmdCDPause          uint16 = 0x0012
	SCDCmdCDFade           uint16 = 0x0013
	SCDCmdReadSectors      uint16 = 0x0020
	SCDCmdFindFile         uint16 = 0x0021
	SCDCmdStreamPRGStart   uint16 = 0x0022
	SCDCmdStreamPRGPoll    uint16 = 0x0023
	SCDCmdCopyPRGToWordRAM uint16 = 0x0024
	SCDCmdBURAMRead        uint16 = 0x0030
	SCDCmdBURAMWrite       uint16 = 0x0031
	SCDCmdPCMUpload        uint16 = 0x0040
	SCDCmdPCMPlay          uint16 = 0x0041
	SCDCmdPCMStop          uint16 = 0x0042
	SCDCmdPCMLoadDisc      uint16 = 0x0043
	SCDCmdASICRender       uint16 = 0x0050
	SCDCmdASICPerspective  uint16 = 0x0051
	SCDCmdASICAffine       uint16 = 0x0052

	SCDPingReply uint16 = 0x4344 // "CD"

	SCDStatusOK            uint16 = 0x0000
	SCDStatusErrIO         uint16 = 0x0001
	SCDStatusErrNotFound   uint16 = 0x0002
	SCDStatusErrUnknownCmd uint16 = 0xFFFF
)

// Sega CD Main-CPU & Sub-CPU hardware register and BIOS addresses used by boot stubs.
const (
	scdMainZ80BusReq    uint32 = 0x00A11100
	scdMainMemModeByte  uint32 = 0x00A12003
	scdMainHIntVector   uint32 = 0x00A12006
	scdMainCommMainFlag uint32 = 0x00A1200E
	scdMainCommSubFlag  uint32 = 0x00A1200F
	scdMainCOMCMD0      uint32 = 0x00A12010
	scdMainCOMSTAT0     uint32 = 0x00A12020

	// BIOS RAM interrupt jump table in Main-CPU WRAM ($FFFD00-$FFFFFF):
	// Official Sega CD layout: $FFFD00 = Level 2 Ext, $FFFD06 = Level 6 V-Int, $FFFD0C = Level 4 H-Int.
	scdBIOSVintJump uint32 = 0x00FFFD06
	scdBIOSHintJump uint32 = 0x00FFFD0C

	// Sub-CPU BIOS entry points and registers.
	scdSubCDBIOS       uint32 = 0x00005F22
	scdSubBURAM        uint32 = 0x00005F16
	scdSubMemModeByte  uint32 = 0x00FF8003
	scdSubCDCMode      uint32 = 0x00FF8004
	scdSubCDCDMAAddr   uint32 = 0x00FF800A
	scdSubCommMainFlag uint32 = 0x00FF800E
	scdSubCommSubFlag  uint32 = 0x00FF800F
	scdSubCOMCMD0      uint32 = 0x00FF8010
	scdSubCOMSTAT0     uint32 = 0x00FF8020
	scdSubASICBase     uint32 = 0x00FF8058

	// RF5C164 PCM registers on Sub-CPU (odd-byte mapped).
	scdSubPCMENV     uint32 = 0x00FF0001
	scdSubPCMPAN     uint32 = 0x00FF0003
	scdSubPCMFDL     uint32 = 0x00FF0005
	scdSubPCMFDH     uint32 = 0x00FF0007
	scdSubPCMLSL     uint32 = 0x00FF0009
	scdSubPCMLSH     uint32 = 0x00FF000B
	scdSubPCMST      uint32 = 0x00FF000D
	scdSubPCMCTRL    uint32 = 0x00FF000F
	scdSubPCMCDIS    uint32 = 0x00FF0011
	scdSubPCMWaveRAM uint32 = 0x00FF2001

	// Sub-CPU PRG RAM scratch buffers (SP code lives at $006000..$006FFF).
	scdSubScratchSector uint32 = 0x00007000 // 2048-byte sector buffer ($7000..$77FF)
	scdSubScratchParams uint32 = 0x00007800 // 16-byte _CDBIOS/_BURAM param block
	scdSubScratchHeader uint32 = 0x00007810 // 4-byte CDC sector header
	scdSubScratchName   uint32 = 0x00007814 // 12-byte ISO filename buffer
	scdSubScratchDirLBA uint32 = 0x00007820 // 4-byte current root dir LBA
	scdSubScratchDirRem uint32 = 0x00007824 // 2-byte remaining root dir sectors
	scdSubPCMCDISShadow uint32 = 0x00007826 // 1-byte shadow of write-only RF5C164 CDIS ($FF0011)
	scdSubDirCacheState uint32 = 0x00007827 // 1-byte ISO root dir cache state (0=cold, 1=dir0 cached, 2=pvd only)
	scdSubDirCacheLBA   uint32 = 0x00007828 // 4-byte cached root dir start LBA
	scdSubDirCacheSecs  uint32 = 0x0000782C // 2-byte cached root dir sector count
	scdSubStreamState   uint32 = 0x0000782E // 1-byte PRG-RAM background stream state (0=idle, 1=active, 2=done)
	scdSubLastAsyncSeq  uint32 = 0x0000782F // 1-byte last consumed async MainFlag seq ($80..$FF)
	scdSubStreamRemSecs uint32 = 0x00007830 // 2-byte remaining PRG-RAM stream sectors
	scdSubStreamDest    uint32 = 0x00007832 // 4-byte current PRG-RAM stream destination address
	scdSubBURAMInited   uint32 = 0x00007836 // 1-byte _BURAM BRMINIT completion flag (0=uninit, 1=ready)
	scdSubDirCacheBuf   uint32 = 0x00007840 // 2048-byte cached ISO root dir sector 0 ($7840..$803F)

	// _CDBIOS function codes.
	cdBIOSMSCStop     = 0x0002
	cdBIOSMSCPauseOn  = 0x0003
	cdBIOSMSCPauseOff = 0x0004
	cdBIOSFDRSet      = 0x0085
	cdBIOSFDRChg      = 0x0086
	cdBIOSMSCPlay1    = 0x0012
	cdBIOSMSCPlayR    = 0x0013
	cdBIOSROMReadN    = 0x0020
	cdBIOSCDCStat     = 0x008A
	cdBIOSCDCRead     = 0x008B
	cdBIOSCDCTrn      = 0x008C
	cdBIOSCDCAck      = 0x008D

	// SegaCDSubExtendBase is the Sub-CPU PRG RAM address immediately after the
	// built-in SP scratch and ISO-9660 directory cache buffers ($007000..$00803F)
	// where extendable -cd-sub Go code is linked.
	SegaCDSubExtendBase uint32 = 0x00008080

	// _BURAM function codes (buramInit and buramFormat are declared in segacd_bios.go).
	buramRead  = 0x0003
	buramWrite = 0x0004
)

// BuildCleanRoomSecurityStub returns a 0x600-byte clean-room security block for
// LBA 0 ($0200-$07FF) that branches straight to the IP entry at $0800 ($FF0600
// in Main-CPU WRAM). It contains zero Sega-copyrighted bytes and is intended for
// unit tests and security-free development BIOSes.
func BuildCleanRoomSecurityStub() ([]byte, error) {
	e := m68k.NewEmitter()
	// BRA.W +0x5FE (PC at displacement word is $0202; $0202 + $05FE = $0800).
	_ = e.BraDispW(0x05FE)
	code, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: clean-room security stub encode error: %w", err)
	}
	buf := make([]byte, SegaCDSecurityBlockSize)
	copy(buf, code)
	return buf, nil
}

// BuildDefaultSegaCDIP builds the built-in 68000 Main-CPU Initial Program (IP).
// It runs in Main-CPU WRAM, handshakes with the Sub-CPU SP over Gate Array COMM
// registers, locates and loads "MAIN.BIN" from ISO-9660 into Word RAM 2M
// ($200000), initializes the VBlank counter and H-Int vector, and jumps to
// $200000.
func BuildDefaultSegaCDIP() ([]byte, error) {
	e := m68k.NewEmitter()

	// 1. Supervisor mode, mask interrupts, set SP below BIOS jump table ($FFFD00).
	_ = e.MoveToSR(m68k.Imm(0x2700))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDInitialSSP), m68k.SP)

	// 2. Clear VBlank counter at $00FF0000 and set default H-Int vector register.
	_ = e.Clr(m68k.SizeL, m68k.AbsL(MDVBlankCountAddr))
	_ = e.Move(m68k.SizeW, m68k.Imm(0xFD0C), m68k.AbsL(scdMainHIntVector))

	// 3. Clear MainFlag and wait for Sub-CPU SP to reach idle (SubFlag == 0).
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdMainCommMainFlag))
	waitSPReady := e.NewLabel()
	_ = e.Bind(waitSPReady)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdMainCommSubFlag))
	_ = e.BccS(m68k.CondNE, waitSPReady)

	// 4. Send CMD_FIND_FILE (0x0021) for "MAIN.BIN    " (12 bytes in COMCMD1..6).
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDCmdFindFile)), m68k.AbsL(scdMainCOMCMD0))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4D41), m68k.AbsL(scdMainCOMCMD0+2))  // "MA"
	_ = e.Move(m68k.SizeW, m68k.Imm(0x494E), m68k.AbsL(scdMainCOMCMD0+4))  // "IN"
	_ = e.Move(m68k.SizeW, m68k.Imm(0x2E42), m68k.AbsL(scdMainCOMCMD0+6))  // ".B"
	_ = e.Move(m68k.SizeW, m68k.Imm(0x494E), m68k.AbsL(scdMainCOMCMD0+8))  // "IN"
	_ = e.Move(m68k.SizeW, m68k.Imm(0x2020), m68k.AbsL(scdMainCOMCMD0+10)) // "  "
	_ = e.Move(m68k.SizeW, m68k.Imm(0x2020), m68k.AbsL(scdMainCOMCMD0+12)) // "  "
	_ = e.Move(m68k.SizeB, m68k.Imm(0x02), m68k.AbsL(scdMainCommMainFlag))

	waitFindDone := e.NewLabel()
	_ = e.Bind(waitFindDone)
	_ = e.CmpI(m68k.SizeB, 0x02, m68k.AbsL(scdMainCommSubFlag))
	_ = e.BccS(m68k.CondNE, waitFindDone)

	// Read FindFile result: D0=status, D1=LBA, D2=size.
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdMainCOMSTAT0), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdMainCOMSTAT0+2), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdMainCOMSTAT0+6), m68k.Dn(m68k.D2))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdMainCommMainFlag))

	waitFindIdle := e.NewLabel()
	_ = e.Bind(waitFindIdle)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdMainCommSubFlag))
	_ = e.BccS(m68k.CondNE, waitFindIdle)

	// Halt on FindFile error (D0 != 0) or empty file (D2 == 0).
	haltErr := e.NewLabel()
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondNE, haltErr)
	_ = e.Tst(m68k.SizeL, m68k.Dn(m68k.D2))
	_ = e.BccW(m68k.CondEQ, haltErr)

	// Compute sector count: D2 = (D2 + 2047) >> 11.
	_ = e.AddI(m68k.SizeL, ISOSectorSize-1, m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D2)
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D2)

	// 5. Hand Word RAM 2M to Sub-CPU: set DMNA (bit 1 of $A12003), wait RET (bit 0) == 0.
	_ = e.BsetImm(1, m68k.AbsL(scdMainMemModeByte))
	waitSubOwnsWR := e.NewLabel()
	_ = e.Bind(waitSubOwnsWR)
	_ = e.BtstImm(0, m68k.AbsL(scdMainMemModeByte))
	_ = e.BccS(m68k.CondNE, waitSubOwnsWR)

	// 6. Send CMD_READ_SECTORS (0x0020): LBA=D1, count=D2.W, Word RAM offset=0 ($080000 on Sub-CPU).
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDCmdReadSectors)), m68k.AbsL(scdMainCOMCMD0))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.AbsL(scdMainCOMCMD0+2))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.AbsL(scdMainCOMCMD0+6))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdMainCOMCMD0+8))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x03), m68k.AbsL(scdMainCommMainFlag))

	waitReadDone := e.NewLabel()
	_ = e.Bind(waitReadDone)
	_ = e.CmpI(m68k.SizeB, 0x03, m68k.AbsL(scdMainCommSubFlag))
	_ = e.BccS(m68k.CondNE, waitReadDone)

	_ = e.Move(m68k.SizeW, m68k.AbsL(scdMainCOMSTAT0), m68k.Dn(m68k.D0))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdMainCommMainFlag))

	waitReadIdle := e.NewLabel()
	_ = e.Bind(waitReadIdle)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdMainCommSubFlag))
	_ = e.BccS(m68k.CondNE, waitReadIdle)

	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, haltErr)

	// 7. Wait for Sub-CPU to return Word RAM 2M to Main-CPU (RET bit 0 == 1).
	waitMainOwnsWR := e.NewLabel()
	_ = e.Bind(waitMainOwnsWR)
	_ = e.BtstImm(0, m68k.AbsL(scdMainMemModeByte))
	_ = e.BccS(m68k.CondEQ, waitMainOwnsWR)

	// 8. Jump to MAIN.BIN entry in Word RAM 2M ($00200000).
	_ = e.Jmp(m68k.AbsL(SegaCDWordRAMMain2M))

	// Error halt loop.
	_ = e.Bind(haltErr)
	_ = e.MoveToSR(m68k.Imm(0x2700))
	_ = e.Stop(0x2700)
	_ = e.BraS(haltErr)

	code, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: default Sega CD IP encode error: %w", err)
	}
	return code, nil
}

// SegaCDSPHooks configures optional Sub-CPU Go extension entry points called by
// the built-in SP dispatcher when extending -cd-sub without replacing the driver.
type SegaCDSPHooks struct {
	InitAddr uint32 // Called once during SP_INIT after clearing BSS (0 = none)
	CmdAddr  uint32 // Called for unrecognized / 0x8000+ IPC commands (0 = return SCDStatusErrUnknownCmd)
	TickAddr uint32 // Called on each idle poll iteration while MainFlag == 0 (0 = none)
	BSSBase  uint32 // Optional .bss base address to zero in SP_INIT
	BSSSize  uint32 // Optional .bss byte size (even) to zero in SP_INIT
}

// BuildDefaultSegaCDSP builds the built-in 68000 Sub-CPU System Program (SP),
// linked to execute at Sub-CPU PRG RAM $006000. It includes the standard Sega CD
// SP module header ("MAIN") and user call table (SP_INIT, SP_MAIN, SP_INT2,
// SP_USER) and implements the full Chibiten Gate Array COMM IPC protocol.
func BuildDefaultSegaCDSP() ([]byte, error) {
	return BuildDefaultSegaCDSPWithHooks(SegaCDSPHooks{})
}

// BuildDefaultSegaCDSPWithHooks builds the built-in Sub-CPU SP dispatcher with
// optional Go extension hooks for init, custom IPC commands (0x8000+), and idle ticks.
func BuildDefaultSegaCDSPWithHooks(hooks SegaCDSPHooks) ([]byte, error) {
	if hooks.BSSSize%2 != 0 {
		return nil, fmt.Errorf("rom: SP hooks BSSSize (%d) must be 2-byte aligned", hooks.BSSSize)
	}
	if hooks.BSSSize > 0 && hooks.BSSBase%2 != 0 {
		return nil, fmt.Errorf("rom: SP hooks BSSBase ($%X) must be 2-byte aligned", hooks.BSSBase)
	}
	if hooks.InitAddr%2 != 0 || hooks.CmdAddr%2 != 0 || hooks.TickAddr%2 != 0 {
		return nil, fmt.Errorf("rom: SP hook addresses (init=$%X cmd=$%X tick=$%X) must be 2-byte aligned", hooks.InitAddr, hooks.CmdAddr, hooks.TickAddr)
	}

	e := m68k.NewEmitter()

	// Standard 32-byte Sega CD SP module header at $006000..$00601F.
	_ = e.EmitBytes([]byte("MAIN       \x00")) // $00..$0B: module name + 0
	_ = e.EmitWord(0x0100)                     // $0C..$0D: version 1.00
	_ = e.EmitWord(0x0000)                     // $0E..$0F: type
	_ = e.EmitLong(0x00000000)                 // $10..$13: next module
	_ = e.EmitLong(0x00000000)                 // $14..$17: length
	_ = e.EmitLong(0x00000020)                 // $18..$1B: user call table offset
	_ = e.EmitLong(0x00000000)                 // $1C..$1F: work RAM size

	// User call table at $006020 (patched with relative offsets after labels bind).
	tableOff := e.PC()
	_ = e.EmitWord(0) // SP_INIT
	_ = e.EmitWord(0) // SP_MAIN
	_ = e.EmitWord(0) // SP_INT2
	_ = e.EmitWord(0) // SP_USER
	_ = e.EmitWord(0) // Terminator

	lblInit := e.NewLabel()
	lblMain := e.NewLabel()
	lblInt2 := e.NewLabel()
	lblUser := e.NewLabel()

	// --- SP_INIT ---
	_ = e.Bind(lblInit)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubCommSubFlag))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0+4))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0+8))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0+12))
	// Shadow write-only RF5C164 CDIS register (0xFF = all 8 PCM channels off).
	_ = e.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.AbsL(scdSubPCMCDISShadow))
	_ = e.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.AbsL(scdSubPCMCDIS))
	// Clear ISO-9660 root directory cache, PRG stream state, and async mailbox seq on boot.
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubDirCacheState))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubStreamState))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubLastAsyncSeq))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubStreamRemSecs))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubStreamDest))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubBURAMInited))
	if hooks.BSSSize > 0 {
		bssLoop := e.NewLabel()
		_ = e.MoveA(m68k.SizeL, m68k.Imm(hooks.BSSBase), m68k.A1)
		_ = e.Move(m68k.SizeL, m68k.Imm(hooks.BSSSize/2), m68k.Dn(m68k.D0))
		_ = e.Bind(bssLoop)
		_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
		_ = e.SubQ(m68k.SizeL, 1, m68k.Dn(m68k.D0))
		_ = e.BccS(m68k.CondNE, bssLoop)
	}
	if hooks.InitAddr != 0 {
		_ = e.Jsr(m68k.AbsL(hooks.InitAddr))
	}
	_ = e.Rts()

	// --- SP_INT2 & SP_USER ---
	_ = e.Bind(lblInt2)
	_ = e.Rts()
	_ = e.Bind(lblUser)
	_ = e.Rts()

	// --- Helper subroutine: readSectors(D1=LBA, D2.W=count, A2=dst) -> D0.W=status ---
	// Uses native LC89510 Hardware CDC DMA:
	//   - DD=7 ($FF8004=0x07) for 8-byte-aligned 2M Word RAM destinations ($080000..$0BFFFF)
	//   - DD=5 ($FF8004=0x05) for 8-byte-aligned Sub-CPU PRG-RAM destinations (< $080000)
	//   - DD=3 + CDCTRN fallback only for unaligned destinations ((dst & 7) != 0)
	lblReadSub := e.NewLabel()
	lblReadDone := e.NewLabel()
	lblReadModePRGDMA := e.NewLabel()
	lblReadModeCDCTRN := e.NewLabel()
	lblReadModeReady := e.NewLabel()
	lblReadLoop := e.NewLabel()
	lblWaitCDCStat := e.NewLabel()
	lblReadUseTrn := e.NewLabel()
	lblWaitDMARead := e.NewLabel()
	lblWaitDMAEDT := e.NewLabel()
	lblWaitTrnRead := e.NewLabel()
	lblReadAck := e.NewLabel()

	_ = e.Bind(lblReadSub)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD1|m68k.MaskD2|m68k.MaskD3|m68k.MaskD4|m68k.MaskA0|m68k.MaskA1|m68k.MaskA2, m68k.PreDec(m68k.SP))
	// A synchronous CD read supersedes any active background PRG-RAM stream.
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubStreamState))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubStreamRemSecs))
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D2))
	_ = e.BccW(m68k.CondEQ, lblReadDone)

	// Select CDC transfer mode in D4.B: 0x07 (Word RAM DMA), 0x05 (PRG-RAM DMA), or 0x03 (CDCTRN).
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A2), m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeL, 0x07, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, lblReadModeCDCTRN)
	_ = e.CmpA(m68k.SizeL, m68k.Imm(SegaCDWordRAMSub2M), m68k.A2)
	_ = e.BccS(m68k.CondLO, lblReadModePRGDMA)
	_ = e.MoveQ(0x07, m68k.D4) // DD=7: 2M Word RAM Hardware CDC DMA
	_ = e.BraS(lblReadModeReady)
	_ = e.Bind(lblReadModePRGDMA)
	_ = e.MoveQ(0x05, m68k.D4) // DD=5: Sub-CPU PRG-RAM Hardware CDC DMA
	_ = e.BraS(lblReadModeReady)
	_ = e.Bind(lblReadModeCDCTRN)
	_ = e.MoveQ(0x03, m68k.D4) // DD=3: Sub-CPU CDCTRN fallback (unaligned dst)
	_ = e.Bind(lblReadModeReady)

	// Populate ROMREADN param block at scdSubScratchParams: [LBA.L, count.L]
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Disp(0, m68k.A0))
	_ = e.MoveQ(0, m68k.D3)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D3))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D3), m68k.Disp(4, m68k.A0))
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSROMReadN), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))

	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D2))
	_ = e.Bind(lblReadLoop)
	// Poll CDCSTAT until Carry == 0.
	_ = e.Bind(lblWaitCDCStat)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCStat), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblWaitCDCStat)

	_ = e.CmpI(m68k.SizeB, 0x03, m68k.Dn(m68k.D4))
	_ = e.BccS(m68k.CondEQ, lblReadUseTrn)

	// Hardware CDC DMA path (DD=7 Word RAM or DD=5 PRG-RAM):
	// Configure $FF8004=DD and $FF800A=(dst>>3).W, trigger via _CDBIOS CDCREAD, poll EDT bit 7.
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D4), m68k.AbsL(scdSubCDCMode))
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A2), m68k.Dn(m68k.D0))
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D0)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubCDCDMAAddr))
	_ = e.Bind(lblWaitDMARead)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCRead), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblWaitDMARead)
	_ = e.Bind(lblWaitDMAEDT)
	_ = e.BtstImm(7, m68k.AbsL(scdSubCDCMode))
	_ = e.BccS(m68k.CondEQ, lblWaitDMAEDT)
	_ = e.BraS(lblReadAck)

	// Unaligned CDCTRN fallback path (DD=3).
	_ = e.Bind(lblReadUseTrn)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x03), m68k.AbsL(scdSubCDCMode))
	_ = e.Bind(lblWaitTrnRead)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCRead), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblWaitTrnRead)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchHeader), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCTrn), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))

	// Acknowledge sector via CDCACK.
	_ = e.Bind(lblReadAck)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCAck), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))

	_ = e.AddA(m68k.SizeL, m68k.Imm(ISOSectorSize), m68k.A2)
	_ = e.DBcc(m68k.CondRA, m68k.D2, lblReadLoop)

	_ = e.Bind(lblReadDone)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD1|m68k.MaskD2|m68k.MaskD3|m68k.MaskD4|m68k.MaskA0|m68k.MaskA1|m68k.MaskA2)
	_ = e.Rts()

	// --- SP_MAIN: Lockstep + Async COMM IPC & Background PRG-RAM Stream Polling Loop ---
	_ = e.Bind(lblMain)
	lblPoll := e.NewLabel()
	lblPollMain := e.NewLabel()
	lblStreamWaitEDT := e.NewLabel()
	lblCheckAsync := e.NewLabel()
	lblStartLockstep := e.NewLabel()
	lblDispatch := e.NewLabel()
	lblFinish := e.NewLabel()
	lblWaitMainClear := e.NewLabel()

	lblCmdPing := e.NewLabel()
	lblCmdWordRAMMode := e.NewLabel()
	lblCmdWordRAMSwap := e.NewLabel()
	lblCmdCDPlay := e.NewLabel()
	lblCmdCDStop := e.NewLabel()
	lblCmdCDPause := e.NewLabel()
	lblCmdCDFade := e.NewLabel()
	lblCmdReadSec := e.NewLabel()
	lblCmdFindFile := e.NewLabel()
	lblCmdStreamPRGStart := e.NewLabel()
	lblCmdStreamPRGPoll := e.NewLabel()
	lblCmdCopyPRGToWordRAM := e.NewLabel()
	lblCmdBURAMRead := e.NewLabel()
	lblCmdBURAMWrite := e.NewLabel()
	lblCmdPCMUpload := e.NewLabel()
	lblCmdPCMPlay := e.NewLabel()
	lblCmdPCMStop := e.NewLabel()
	lblCmdPCMLoadDisc := e.NewLabel()
	lblCmdASIC := e.NewLabel()
	lblCmdASICPersp := e.NewLabel()
	lblCmdASICAffine := e.NewLabel()

	_ = e.Bind(lblPoll)
	if hooks.TickAddr != 0 {
		_ = e.Jsr(m68k.AbsL(hooks.TickAddr))
	}

	// Non-blocking background CD-ROM -> PRG-RAM stream poller:
	// when scdSubStreamState == 1 (active), poll _CDBIOS CDCSTAT; if a sector is ready,
	// pull it via DD=5 PRG-RAM Hardware CDC DMA + CDCACK and advance pointers.
	_ = e.CmpI(m68k.SizeB, 1, m68k.AbsL(scdSubStreamState))
	_ = e.BccS(m68k.CondNE, lblPollMain)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCStat), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblPollMain)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x05), m68k.AbsL(scdSubCDCMode)) // DD=5: PRG-RAM Hardware CDC DMA
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubStreamDest), m68k.Dn(m68k.D0))
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D0)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubCDCDMAAddr))
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCRead), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblPollMain)
	_ = e.Bind(lblStreamWaitEDT)
	_ = e.BtstImm(7, m68k.AbsL(scdSubCDCMode))
	_ = e.BccS(m68k.CondEQ, lblStreamWaitEDT)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCAck), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.AddI(m68k.SizeL, ISOSectorSize, m68k.AbsL(scdSubStreamDest))
	_ = e.SubQ(m68k.SizeW, 1, m68k.AbsL(scdSubStreamRemSecs))
	_ = e.BccS(m68k.CondNE, lblPollMain)
	_ = e.Move(m68k.SizeB, m68k.Imm(2), m68k.AbsL(scdSubStreamState)) // StreamDone

	// Poll MainFlag ($FF800E):
	//   0x00       -> idle (clear SubFlag and lastAsyncSeq)
	//   0x02..0x7F -> lockstep IPC (bit 7 == 0)
	//   0x80..0xFF -> zero-wait async fire-and-forget IPC (bit 7 == 1)
	_ = e.Bind(lblPollMain)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubCommMainFlag), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondNE, lblCheckAsync)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubCommSubFlag))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubLastAsyncSeq))
	_ = e.BraW(lblPoll)

	_ = e.Bind(lblCheckAsync)
	_ = e.BccS(m68k.CondPL, lblStartLockstep)
	_ = e.Cmp(m68k.SizeB, m68k.AbsL(scdSubLastAsyncSeq), m68k.D7)
	_ = e.BccW(m68k.CondEQ, lblPoll)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D7), m68k.AbsL(scdSubLastAsyncSeq))
	_ = e.BraS(lblDispatch)

	_ = e.Bind(lblStartLockstep)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubLastAsyncSeq))

	// Mark Sub-CPU busy (SubFlag = 0x01) while executing command.
	_ = e.Bind(lblDispatch)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x01), m68k.AbsL(scdSubCommSubFlag))

	// Dispatch on COMCMD0.
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdPing), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdPing)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdWordRAMMode), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdWordRAMMode)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdWordRAMSwap), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdWordRAMSwap)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdCDPlay), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdCDPlay)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdCDStop), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdCDStop)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdCDPause), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdCDPause)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdCDFade), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdCDFade)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdReadSectors), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdReadSec)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdFindFile), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdFindFile)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdStreamPRGStart), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdStreamPRGStart)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdStreamPRGPoll), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdStreamPRGPoll)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdCopyPRGToWordRAM), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdCopyPRGToWordRAM)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdBURAMRead), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdBURAMRead)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdBURAMWrite), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdBURAMWrite)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdPCMUpload), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdPCMUpload)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdPCMPlay), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdPCMPlay)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdPCMStop), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdPCMStop)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdPCMLoadDisc), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdPCMLoadDisc)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdASICRender), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdASIC)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdASICPerspective), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdASICPersp)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdASICAffine), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdASICAffine)

	// Unknown / custom command (0x8000+): call extension hook if present, else return 0xFFFF.
	if hooks.CmdAddr != 0 {
		_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D7), m68k.PreDec(m68k.SP))
		_ = e.Jsr(m68k.AbsL(hooks.CmdAddr))
		_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D7))
		_ = e.BraW(lblFinish)
	} else {
		_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDStatusErrUnknownCmd)), m68k.AbsL(scdSubCOMSTAT0))
		_ = e.BraW(lblFinish)
	}

	// 0x0001 Ping -> COMSTAT0 = 0x0000 (OK), COMSTAT1 = 0x4344 ("CD").
	_ = e.Bind(lblCmdPing)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDPingReply)), m68k.AbsL(scdSubCOMSTAT0+2))
	_ = e.BraW(lblFinish)

	// 0x0002 WordRAMMode (CMD1=0 -> 2M mode with RET=1, CMD1=1 -> 1M/1M mode).
	// When clearing MODE (1M -> 2M), set RET=1 atomically so Main-CPU owns 2M Word RAM
	// immediately and never deadlocks in WaitWordRAMMain() if 1M had RET==0.
	_ = e.Bind(lblCmdWordRAMMode)
	lblSet1M := e.NewLabel()
	lblModeDone := e.NewLabel()
	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2))
	_ = e.BccS(m68k.CondNE, lblSet1M)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubMemModeByte), m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeB, 0xFB, m68k.Dn(m68k.D0)) // clear MODE bit 2 (2M)
	_ = e.OrI(m68k.SizeB, 0x01, m68k.Dn(m68k.D0))  // set RET bit 0 (Main owns 2M)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubMemModeByte))
	_ = e.BraS(lblModeDone)
	_ = e.Bind(lblSet1M)
	_ = e.BsetImm(2, m68k.AbsL(scdSubMemModeByte))
	_ = e.Bind(lblModeDone)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)

	// 0x0003 WordRAMSwap (1M/1M bank swap: toggle RET bit 0 of $FF8003, return new RET in COMSTAT1).
	_ = e.Bind(lblCmdWordRAMSwap)
	_ = e.BchgImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubMemModeByte), m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeW, 0x0001, m68k.Dn(m68k.D0))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubCOMSTAT0+2))
	_ = e.BraW(lblFinish)

	// 0x0010 CDPlay (CMD1=track, CMD2=loop).
	_ = e.Bind(lblCmdCDPlay)
	lblCDPlayLoop := e.NewLabel()
	lblCDPlayCall := e.NewLabel()
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A0)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.Ind(m68k.A0))
	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4))
	_ = e.BccS(m68k.CondNE, lblCDPlayLoop)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSMSCPlay1), m68k.Dn(m68k.D0))
	_ = e.BraS(lblCDPlayCall)
	_ = e.Bind(lblCDPlayLoop)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSMSCPlayR), m68k.Dn(m68k.D0))
	_ = e.Bind(lblCDPlayCall)
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)

	// 0x0011 CDStop.
	_ = e.Bind(lblCmdCDStop)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSMSCStop), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)

	// 0x0012 CDPause (CMD1=1 pause, 0 resume).
	_ = e.Bind(lblCmdCDPause)
	lblCDResume := e.NewLabel()
	lblCDPauseCall := e.NewLabel()
	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2))
	_ = e.BccS(m68k.CondEQ, lblCDResume)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSMSCPauseOn), m68k.Dn(m68k.D0))
	_ = e.BraS(lblCDPauseCall)
	_ = e.Bind(lblCDResume)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSMSCPauseOff), m68k.Dn(m68k.D0))
	_ = e.Bind(lblCDPauseCall)
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)

	// 0x0013 CDFade (CMD1=level 0..1024, CMD2=rate; rate==0 uses FDRSET, rate>0 uses FDRCHG).
	_ = e.Bind(lblCmdCDFade)
	lblCDFadeChg := e.NewLabel()
	lblCDFadeCall := e.NewLabel()
	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4))
	_ = e.BccS(m68k.CondNE, lblCDFadeChg)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSFDRSet), m68k.Dn(m68k.D0))
	_ = e.BraS(lblCDFadeCall)
	_ = e.Bind(lblCDFadeChg)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSFDRChg), m68k.Dn(m68k.D0))
	_ = e.Bind(lblCDFadeCall)
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)

	// 0x0020 ReadSectors (CMD1..2=LBA, CMD3=count, CMD4..5=Word RAM byte offset 0..$3FFFF).
	_ = e.Bind(lblCmdReadSec)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D2))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+8), m68k.Dn(m68k.D4))
	_ = e.AndI(m68k.SizeL, SegaCDWordRAM2MSize-1, m68k.Dn(m68k.D4))
	_ = e.AddI(m68k.SizeL, SegaCDWordRAMSub2M, m68k.Dn(m68k.D4))
	_ = e.MoveA(m68k.SizeL, m68k.Dn(m68k.D4), m68k.A2)
	_ = e.BsrW(lblReadSub)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubCOMSTAT0))
	// Always return Word RAM 2M to Main-CPU (RET = 1).
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BraW(lblFinish)

	// 0x0021 FindFile (CMD1..6 = 12-byte NUL- or space-padded uppercase filename).
	// Caches the PVD root directory metadata and (when root dir fits in 1 sector)
	// the entire 2 KB root directory sector in Sub-CPU PRG RAM ($7840..$803F) so
	// subsequent FindFile calls require 0 physical CD seeks.
	_ = e.Bind(lblCmdFindFile)
	lblFindNotFound := e.NewLabel()
	lblFindCold := e.NewLabel()
	lblFindMultiCached := e.NewLabel()
	lblFindMultiCold := e.NewLabel()
	lblFindSecLoop := e.NewLabel()
	lblFindScanBuf := e.NewLabel()
	lblFindNextSec := e.NewLabel()
	lblFindRecLoop := e.NewLabel()
	lblFindCmpLoop := e.NewLabel()
	lblFindNextRec := e.NewLabel()
	lblFindMatched := e.NewLabel()

	// Copy 12-byte target name from COMCMD1..6 to scdSubScratchName.
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+2), m68k.AbsL(scdSubScratchName))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+6), m68k.AbsL(scdSubScratchName+4))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+10), m68k.AbsL(scdSubScratchName+8))

	// Check ISO-9660 root directory cache state (0=cold, 1=single-sector cached, 2=multi-sector PVD cached).
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubDirCacheState), m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblFindCold)
	_ = e.CmpI(m68k.SizeB, 1, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, lblFindMultiCached)
	// Fast path (0 CD reads): scan cached single-sector root directory at scdSubDirCacheBuf.
	_ = e.Move(m68k.SizeW, m68k.Imm(1), m68k.AbsL(scdSubScratchDirRem))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubDirCacheBuf), m68k.A3)
	_ = e.BraW(lblFindScanBuf)

	// Multi-sector PVD-cached path (skips LBA 16 seek).
	_ = e.Bind(lblFindMultiCached)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubDirCacheLBA), m68k.AbsL(scdSubScratchDirLBA))
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubDirCacheSecs), m68k.AbsL(scdSubScratchDirRem))
	_ = e.BraS(lblFindSecLoop)

	// Cold path: read PVD (LBA 16, 1 sector) into scdSubScratchSector once.
	_ = e.Bind(lblFindCold)
	_ = e.MoveQ(ISOPVDSector, m68k.D1)
	_ = e.MoveQ(1, m68k.D2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A2)
	_ = e.BsrW(lblReadSub)

	// Extract Root Directory LBA (PVD+162 BE u32) and Root Directory Size (PVD+170 BE u32).
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubScratchSector+162), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.AbsL(scdSubDirCacheLBA))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.AbsL(scdSubScratchDirLBA))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubScratchSector+170), m68k.Dn(m68k.D2))
	_ = e.BccW(m68k.CondEQ, lblFindNotFound)
	// Root directory sector count = (RootDirSize + 2047) >> 11.
	_ = e.AddI(m68k.SizeL, ISOSectorSize-1, m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D2)
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D2)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.AbsL(scdSubDirCacheSecs))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.AbsL(scdSubScratchDirRem))
	_ = e.CmpI(m68k.SizeW, 1, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondNE, lblFindMultiCold)
	// Single-sector root dir: read into scdSubDirCacheBuf and mark state=1.
	_ = e.MoveQ(1, m68k.D2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubDirCacheBuf), m68k.A2)
	_ = e.BsrW(lblReadSub)
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdSubDirCacheState))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubDirCacheBuf), m68k.A3)
	_ = e.BraS(lblFindScanBuf)

	_ = e.Bind(lblFindMultiCold)
	_ = e.Move(m68k.SizeB, m68k.Imm(2), m68k.AbsL(scdSubDirCacheState))

	// Scan all root directory sectors one sector at a time.
	_ = e.Bind(lblFindSecLoop)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubScratchDirLBA), m68k.Dn(m68k.D1))
	_ = e.MoveQ(1, m68k.D2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A2)
	_ = e.BsrW(lblReadSub)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A3)

	// Walk directory records in buffer pointed to by A3 (end pointer in A6).
	_ = e.Bind(lblFindScanBuf)
	_ = e.Lea(m68k.Disp(ISOSectorSize, m68k.A3), m68k.A6)
	_ = e.Bind(lblFindRecLoop)
	_ = e.CmpA(m68k.SizeL, m68k.An(m68k.A6), m68k.A3)
	_ = e.BccW(m68k.CondHS, lblFindNextSec)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.Ind(m68k.A3), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblFindNextSec)

	// Skip directory entries (flags bit 1 at offset 25).
	_ = e.BtstImm(1, m68k.Disp(25, m68k.A3))
	_ = e.BccS(m68k.CondNE, lblFindNextRec)

	// Compare record identifier (A3+33, len at A3+32) up to ';' against 12-byte target at scdSubScratchName.
	// Both 0x00 (NUL) and 0x20 (' ') are accepted as trailing padding in the target name.
	_ = e.Lea(m68k.Disp(33, m68k.A3), m68k.A4)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchName), m68k.A5)
	_ = e.MoveQ(0, m68k.D3)
	_ = e.Move(m68k.SizeB, m68k.Disp(32, m68k.A3), m68k.Dn(m68k.D3))
	_ = e.MoveQ(11, m68k.D4) // Compare 12 positions (0..11)
	_ = e.Bind(lblFindCmpLoop)
	lblUseSpace := e.NewLabel()
	lblHaveRecChar := e.NewLabel()
	lblHaveTargetChar := e.NewLabel()
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondEQ, lblUseSpace)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A4), m68k.Dn(m68k.D5))
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D3))
	_ = e.CmpI(m68k.SizeB, ';', m68k.Dn(m68k.D5))
	_ = e.BccS(m68k.CondNE, lblHaveRecChar)
	_ = e.MoveQ(0, m68k.D3) // Hit ';': treat remainder as spaces
	_ = e.Bind(lblUseSpace)
	_ = e.MoveQ(' ', m68k.D5)
	_ = e.Bind(lblHaveRecChar)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A5), m68k.Dn(m68k.D6))
	_ = e.BccS(m68k.CondNE, lblHaveTargetChar)
	_ = e.MoveQ(' ', m68k.D6) // Normalize NUL padding (0x00) to space (' ')
	_ = e.Bind(lblHaveTargetChar)
	_ = e.Cmp(m68k.SizeB, m68k.Dn(m68k.D6), m68k.D5)
	_ = e.BccS(m68k.CondNE, lblFindNextRec)
	_ = e.DBcc(m68k.CondRA, m68k.D4, lblFindCmpLoop)
	_ = e.BraS(lblFindMatched)

	_ = e.Bind(lblFindNextRec)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D0), m68k.A3)
	_ = e.BraW(lblFindRecLoop)

	_ = e.Bind(lblFindNextSec)
	_ = e.AddQ(m68k.SizeL, 1, m68k.AbsL(scdSubScratchDirLBA))
	_ = e.SubQ(m68k.SizeW, 1, m68k.AbsL(scdSubScratchDirRem))
	_ = e.BccW(m68k.CondNE, lblFindSecLoop)
	_ = e.BraS(lblFindNotFound)

	_ = e.Bind(lblFindMatched)
	// Return status=0, LBA=big-endian at A3+6, Size=big-endian at A3+14.
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Move(m68k.SizeL, m68k.Disp(6, m68k.A3), m68k.AbsL(scdSubCOMSTAT0+2))
	_ = e.Move(m68k.SizeL, m68k.Disp(14, m68k.A3), m68k.AbsL(scdSubCOMSTAT0+6))
	_ = e.BraW(lblFinish)

	_ = e.Bind(lblFindNotFound)
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDStatusErrNotFound)), m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)

	// 0x0022 StreamPRGStart (CMD1..2=LBA, CMD3=sectors, CMD4..5=PRG-RAM dest addr $010000..$07FFFF):
	// Starts a non-blocking background ROMREADN stream drained inside lblPoll via DD=5 PRG-RAM DMA.
	_ = e.Bind(lblCmdStreamPRGStart)
	lblStreamZero := e.NewLabel()
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D1)) // LBA
	_ = e.MoveQ(0, m68k.D2)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D2)) // sectors
	_ = e.BccS(m68k.CondEQ, lblStreamZero)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+8), m68k.Dn(m68k.D3)) // prgDestAddr
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.AbsL(scdSubStreamRemSecs))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D3), m68k.AbsL(scdSubStreamDest))
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdSubStreamState)) // StreamActive
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Disp(0, m68k.A0))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D2), m68k.Disp(4, m68k.A0))
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSROMReadN), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)
	_ = e.Bind(lblStreamZero)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubStreamRemSecs))
	_ = e.Move(m68k.SizeB, m68k.Imm(2), m68k.AbsL(scdSubStreamState)) // StreamDone
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)

	// 0x0023 StreamPRGPoll -> COMSTAT0=OK, COMSTAT1=status (0=idle,1=active,2=done), COMSTAT2=sectorsRemaining.
	_ = e.Bind(lblCmdStreamPRGPoll)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubStreamState), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubCOMSTAT0+2))
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubStreamRemSecs), m68k.AbsL(scdSubCOMSTAT0+4))
	_ = e.BraW(lblFinish)

	// 0x0024 CopyPRGToWordRAM (CMD1..2=prgSrc, CMD3..4=wordRAMOff, CMD5..6=byteLen):
	// Copies byteLen bytes from Sub-CPU PRG-RAM into 2M Word RAM using fast longword copies,
	// then returns Word RAM 2M to Main-CPU (RET = 1).
	_ = e.Bind(lblCmdCopyPRGToWordRAM)
	lblCopyPRGDone := e.NewLabel()
	lblCopyPRGByteOnly := e.NewLabel()
	lblCopyPRGLongLoop := e.NewLabel()
	lblCopyPRGTail := e.NewLabel()
	lblCopyPRGByteLoop := e.NewLabel()
	_ = e.MoveA(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+2), m68k.A0) // prgSrc
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D1))
	_ = e.AndI(m68k.SizeL, SegaCDWordRAM2MSize-1, m68k.Dn(m68k.D1))
	_ = e.AddI(m68k.SizeL, SegaCDWordRAMSub2M, m68k.Dn(m68k.D1))
	_ = e.MoveA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A1) // Word RAM dst
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+10), m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblCopyPRGDone)
	// Fast longword path when both src and dst are even-aligned.
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A0), m68k.Dn(m68k.D2))
	_ = e.Or(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Dn(m68k.D2))
	_ = e.BtstImm(0, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondNE, lblCopyPRGByteOnly)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeL, 2, m68k.D2)
	_ = e.BccS(m68k.CondEQ, lblCopyPRGTail)
	_ = e.Bind(lblCopyPRGLongLoop)
	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.SubQ(m68k.SizeL, 1, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondNE, lblCopyPRGLongLoop)
	_ = e.Bind(lblCopyPRGTail)
	_ = e.AndI(m68k.SizeL, 0x03, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblCopyPRGDone)
	_ = e.Bind(lblCopyPRGByteOnly)
	_ = e.Bind(lblCopyPRGByteLoop)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.SubQ(m68k.SizeL, 1, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, lblCopyPRGByteLoop)
	_ = e.Bind(lblCopyPRGDone)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte)) // RET = 1
	_ = e.BraW(lblFinish)

	// 0x0030 BURAMRead / 0x0031 BURAMWrite via _BURAM ($5F16).
	// Contract: CMD1=offset, CMD2=length, CMD3..4=Word RAM byte offset (0..$3FFFF).
	// Runs BRMINIT (auto-formatting unformatted BRAM via BRMFORMAT $0006 on first use),
	// stages fixed-filename "_BURAM" record ("CHIBISAV   ") in Word RAM, and always returns RET=1.
	lblEnsureBURAMInit := e.NewLabel()
	_ = e.Bind(lblCmdBURAMRead)
	lblBURAMReadErr := e.NewLabel()
	lblBURAMReadRet := e.NewLabel()
	lblBURAMReadMissing := e.NewLabel()
	lblBURAMReadMissingLoop := e.NewLabel()
	lblBURAMReadShiftOK := e.NewLabel()
	lblBURAMReadClampOK := e.NewLabel()
	lblBURAMReadZeroTailLoop := e.NewLabel()
	lblBURAMReadTailDone := e.NewLabel()
	lblBURAMShiftLoop := e.NewLabel()
	lblBURAMReadOK := e.NewLabel()
	_ = e.BsrW(lblEnsureBURAMInit)
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondNE, lblBURAMReadErr)
	_ = e.Move(m68k.SizeL, m68k.Imm(0x43484942), m68k.AbsL(scdSubScratchParams+0)) // "CHIB"
	_ = e.Move(m68k.SizeL, m68k.Imm(0x49534156), m68k.AbsL(scdSubScratchParams+4)) // "ISAV"
	_ = e.Move(m68k.SizeL, m68k.Imm(0x20202000), m68k.AbsL(scdSubScratchParams+8)) // "   \0"
	_ = e.MoveQ(0, m68k.D4)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D4)) // offset
	_ = e.MoveQ(0, m68k.D5)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4), m68k.Dn(m68k.D5)) // length
	_ = e.BccW(m68k.CondEQ, lblBURAMReadOK)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D4), m68k.Dn(m68k.D2))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D5), m68k.Dn(m68k.D2)) // D2.L = offset + length
	_ = e.CmpI(m68k.SizeL, 8000, m68k.Dn(m68k.D2))
	_ = e.BccW(m68k.CondHI, lblBURAMReadErr)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D1)) // Word RAM offset
	_ = e.AndI(m68k.SizeL, SegaCDWordRAM2MSize-1, m68k.Dn(m68k.D1))
	_ = e.AddI(m68k.SizeL, SegaCDWordRAMSub2M, m68k.Dn(m68k.D1))
	_ = e.MoveA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A2)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD2|m68k.MaskD4|m68k.MaskD5|m68k.MaskA2, m68k.PreDec(m68k.SP))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(buramRead), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubBURAM))
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD2|m68k.MaskD4|m68k.MaskD5|m68k.MaskA2)
	_ = e.BccS(m68k.CondCS, lblBURAMReadMissing)
	// Compute readBytes in D3.L and zero any requested tail [readBytes : offset+length).
	_ = e.MoveQ(0, m68k.D3)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D3))
	_ = e.LslImm(m68k.SizeL, 5, m68k.D3) // blocks * 32 (flag != 0)
	_ = e.Tst(m68k.SizeB, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondNE, lblBURAMReadShiftOK)
	_ = e.LslImm(m68k.SizeL, 1, m68k.D3) // blocks * 64 (flag == 0)
	_ = e.Bind(lblBURAMReadShiftOK)
	_ = e.CmpI(m68k.SizeL, 8000, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondLS, lblBURAMReadClampOK)
	_ = e.Move(m68k.SizeL, m68k.Imm(8000), m68k.Dn(m68k.D3))
	_ = e.Bind(lblBURAMReadClampOK)
	_ = e.Cmp(m68k.SizeL, m68k.Dn(m68k.D2), m68k.D3)
	_ = e.BccS(m68k.CondHS, lblBURAMReadTailDone)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A1)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D3), m68k.A1)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D2), m68k.Dn(m68k.D0))
	_ = e.Sub(m68k.SizeL, m68k.Dn(m68k.D3), m68k.Dn(m68k.D0))
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.Bind(lblBURAMReadZeroTailLoop)
	_ = e.Clr(m68k.SizeB, m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblBURAMReadZeroTailLoop)
	_ = e.Bind(lblBURAMReadTailDone)
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D4))
	_ = e.BccS(m68k.CondEQ, lblBURAMReadOK)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D4), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A1)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D5))
	_ = e.Bind(lblBURAMShiftLoop)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D5, lblBURAMShiftLoop)
	_ = e.BraS(lblBURAMReadOK)
	// Missing "CHIBISAV   " on formatted BRAM: zero length bytes at A2 and return OK.
	_ = e.Bind(lblBURAMReadMissing)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A1)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D5))
	_ = e.Bind(lblBURAMReadMissingLoop)
	_ = e.Clr(m68k.SizeB, m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D5, lblBURAMReadMissingLoop)
	_ = e.Bind(lblBURAMReadOK)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraS(lblBURAMReadRet)
	_ = e.Bind(lblBURAMReadErr)
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDStatusErrIO)), m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Bind(lblBURAMReadRet)
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BraW(lblFinish)

	_ = e.Bind(lblCmdBURAMWrite)
	lblBURAMWriteErr := e.NewLabel()
	lblBURAMWriteRet := e.NewLabel()
	lblBURAMWriteOK := e.NewLabel()
	lblBURAMWriteRMW := e.NewLabel()
	lblBURAMWriteDoWrite := e.NewLabel()
	lblBURAMWriteStageLoop := e.NewLabel()
	lblBURAMWriteNoPrev := e.NewLabel()
	lblBURAMWritePrevShiftOK := e.NewLabel()
	lblBURAMWritePrevClampOK := e.NewLabel()
	lblBURAMWriteZeroGap := e.NewLabel()
	lblBURAMWriteZeroLoop := e.NewLabel()
	lblBURAMWriteGapDone := e.NewLabel()
	lblBURAMWriteCopyLoop := e.NewLabel()
	_ = e.BsrW(lblEnsureBURAMInit)
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondNE, lblBURAMWriteErr)
	_ = e.Move(m68k.SizeL, m68k.Imm(0x43484942), m68k.AbsL(scdSubScratchParams+0)) // "CHIB"
	_ = e.Move(m68k.SizeL, m68k.Imm(0x49534156), m68k.AbsL(scdSubScratchParams+4)) // "ISAV"
	_ = e.Move(m68k.SizeL, m68k.Imm(0x20202000), m68k.AbsL(scdSubScratchParams+8)) // "   \0"
	_ = e.MoveQ(0, m68k.D4)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D4)) // offset
	_ = e.MoveQ(0, m68k.D5)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4), m68k.Dn(m68k.D5)) // length
	_ = e.BccW(m68k.CondEQ, lblBURAMWriteOK)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D4), m68k.Dn(m68k.D2))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D5), m68k.Dn(m68k.D2)) // D2.L = offset + length
	_ = e.CmpI(m68k.SizeL, 8000, m68k.Dn(m68k.D2))            // 125 * 64-byte _BURAM blocks
	_ = e.BccW(m68k.CondHI, lblBURAMWriteErr)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D1)) // Word RAM offset
	_ = e.AndI(m68k.SizeL, SegaCDWordRAM2MSize-1, m68k.Dn(m68k.D1))
	_ = e.AddI(m68k.SizeL, SegaCDWordRAMSub2M, m68k.Dn(m68k.D1))
	_ = e.MoveA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A2)
	// Direct full-overwrite fast path ONLY when offset == 0 && length == 8000 (e.g. sram.Clear()).
	// Any smaller write (including offset == 0, length < 8000 such as SlotStore headers) uses RMW
	// so existing blocks beyond offset+length are never truncated.
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D4))
	_ = e.BccS(m68k.CondNE, lblBURAMWriteRMW)
	_ = e.CmpI(m68k.SizeW, 8000, m68k.Dn(m68k.D5))
	_ = e.BccW(m68k.CondEQ, lblBURAMWriteDoWrite)
	_ = e.Bind(lblBURAMWriteRMW)
	// Stage src[0:len] in scdSubScratchSector (2048 B), then read-modify-write in A2.
	_ = e.CmpI(m68k.SizeW, 2048, m68k.Dn(m68k.D5))
	_ = e.BccW(m68k.CondHI, lblBURAMWriteErr)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D0))
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.Bind(lblBURAMWriteStageLoop)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblBURAMWriteStageLoop)
	// Read existing "CHIBISAV   " into A2 to preserve [0:offset] and any tail past offset+len.
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD2|m68k.MaskD4|m68k.MaskD5|m68k.MaskA2, m68k.PreDec(m68k.SP))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(buramRead), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubBURAM))
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD2|m68k.MaskD4|m68k.MaskD5|m68k.MaskA2)
	_ = e.BccS(m68k.CondCS, lblBURAMWriteNoPrev)
	_ = e.MoveQ(0, m68k.D3)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D3))
	_ = e.LslImm(m68k.SizeL, 5, m68k.D3) // blocks * 32 (flag != 0)
	_ = e.Tst(m68k.SizeB, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondNE, lblBURAMWritePrevShiftOK)
	_ = e.LslImm(m68k.SizeL, 1, m68k.D3) // blocks * 64 (flag == 0)
	_ = e.Bind(lblBURAMWritePrevShiftOK)
	_ = e.CmpI(m68k.SizeL, 8000, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondLS, lblBURAMWritePrevClampOK)
	_ = e.Move(m68k.SizeL, m68k.Imm(8000), m68k.Dn(m68k.D3))
	_ = e.Bind(lblBURAMWritePrevClampOK)
	_ = e.BraS(lblBURAMWriteZeroGap)
	_ = e.Bind(lblBURAMWriteNoPrev)
	_ = e.MoveQ(0, m68k.D3)
	// D2.L = max(existingBytes, offset + length); zero any unwritten tail [existingBytes : alignedBytes).
	_ = e.Bind(lblBURAMWriteZeroGap)
	_ = e.Cmp(m68k.SizeL, m68k.Dn(m68k.D2), m68k.D3)
	_ = e.BccS(m68k.CondLS, lblBURAMWriteGapDone)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D3), m68k.Dn(m68k.D2))
	_ = e.Bind(lblBURAMWriteGapDone)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D2), m68k.Dn(m68k.D1))
	_ = e.AddI(m68k.SizeL, 63, m68k.Dn(m68k.D1))
	_ = e.AndI(m68k.SizeL, 0xFFFFFFC0, m68k.Dn(m68k.D1)) // alignedBytes = (D2 + 63) &^ 63
	_ = e.Cmp(m68k.SizeL, m68k.Dn(m68k.D1), m68k.D3)
	_ = e.BccS(m68k.CondHS, lblBURAMWriteCopyLoop)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A1)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D3), m68k.A1)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Dn(m68k.D0))
	_ = e.Sub(m68k.SizeL, m68k.Dn(m68k.D3), m68k.Dn(m68k.D0))
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.Bind(lblBURAMWriteZeroLoop)
	_ = e.Clr(m68k.SizeB, m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblBURAMWriteZeroLoop)
	// Copy staged src[0:len] into A2 + offset.
	_ = e.Bind(lblBURAMWriteCopyLoop)
	lblBURAMWriteCopyBytes := e.NewLabel()
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A1)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D4), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D0))
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.Bind(lblBURAMWriteCopyBytes)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblBURAMWriteCopyBytes)
	_ = e.Bind(lblBURAMWriteDoWrite)
	_ = e.AddI(m68k.SizeL, 63, m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeL, 6, m68k.D2) // 64-byte _BURAM block count
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.AbsL(scdSubScratchParams+12))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(buramWrite), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubBURAM))
	_ = e.BccS(m68k.CondCS, lblBURAMWriteErr)
	_ = e.Bind(lblBURAMWriteOK)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraS(lblBURAMWriteRet)
	_ = e.Bind(lblBURAMWriteErr)
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDStatusErrIO)), m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Bind(lblBURAMWriteRet)
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BraW(lblFinish)

	// Helper subroutine lblEnsureBURAMInit() -> D0.W == 0 on success, != 0 on error.
	// Invokes BRMINIT ($0000); if Carry=1 and D1.W != 0 (unformatted), runs BRMFORMAT ($0006)
	// and re-runs BRMINIT so fresh consoles/emulators auto-format internal Backup RAM cleanly.
	_ = e.Bind(lblEnsureBURAMInit)
	lblBURAMInitDone := e.NewLabel()
	lblBURAMInitFail := e.NewLabel()
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdSubBURAMInited))
	_ = e.BccS(m68k.CondNE, lblBURAMInitDone)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(buramInit), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubBURAM))
	_ = e.BccS(m68k.CondCC, lblBURAMInitDone)
	// Carry=1: D1.W == 0 means no BRAM hardware; non-zero means unformatted -> BRMFORMAT.
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondEQ, lblBURAMInitFail)
	_ = e.Move(m68k.SizeW, m68k.Imm(buramFormat), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubBURAM))
	_ = e.BccS(m68k.CondCS, lblBURAMInitFail)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(buramInit), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubBURAM))
	_ = e.BccS(m68k.CondCS, lblBURAMInitFail)
	_ = e.Bind(lblBURAMInitDone)
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdSubBURAMInited))
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Rts()
	_ = e.Bind(lblBURAMInitFail)
	_ = e.MoveQ(1, m68k.D0)
	_ = e.Rts()

	// 0x0040 PCMUpload (matches mcd.UploadPCM):
	//   CMD1=pcmDestAddr (0..65535), CMD2=len, CMD3..4=Word RAM src offset (0..$3FFFF).
	// Performs per-byte 4 KB RF5C164 Wave RAM bank switching and returns Word RAM (RET=1).
	_ = e.Bind(lblCmdPCMUpload)
	lblPCMCopyLoop := e.NewLabel()
	lblPCMSameBank := e.NewLabel()
	lblPCMCopyDone := e.NewLabel()
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D0)) // pcmDestAddr
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4), m68k.Dn(m68k.D2)) // len
	_ = e.BccS(m68k.CondEQ, lblPCMCopyDone)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D1)) // Word RAM src offset
	_ = e.AndI(m68k.SizeL, SegaCDWordRAM2MSize-1, m68k.Dn(m68k.D1))
	_ = e.AddI(m68k.SizeL, SegaCDWordRAMSub2M, m68k.Dn(m68k.D1))
	_ = e.MoveA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A0)
	_ = e.MoveQ(-1, m68k.D3) // cached bank = invalid so first byte selects bank
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D2))
	_ = e.Bind(lblPCMCopyLoop)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D4))
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D4)
	_ = e.LsrImm(m68k.SizeW, 4, m68k.D4) // bank = (pcmDestAddr >> 12) & 0x0F
	_ = e.Cmp(m68k.SizeB, m68k.Dn(m68k.D3), m68k.D4)
	_ = e.BccS(m68k.CondEQ, lblPCMSameBank)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D4), m68k.Dn(m68k.D3))
	_ = e.OrI(m68k.SizeB, 0x80, m68k.Dn(m68k.D4)) // ON=1, MOD=0 (wave bank select)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D4), m68k.AbsL(scdSubPCMCTRL))
	_ = e.Bind(lblPCMSameBank)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D5))
	_ = e.AndI(m68k.SizeL, 0x0FFF, m68k.Dn(m68k.D5))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D5), m68k.Dn(m68k.D5)) // odd-byte stride = 2
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubPCMWaveRAM), m68k.A1)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D5), m68k.A1)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Ind(m68k.A1))
	_ = e.AddQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.DBcc(m68k.CondRA, m68k.D2, lblPCMCopyLoop)
	_ = e.Bind(lblPCMCopyDone)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BraW(lblFinish)

	// 0x0041 PCMPlay (CMD1=ch<<8|env, CMD2=pan<<8|st, CMD3=freqStep, CMD4=loopAddr).
	_ = e.Bind(lblCmdPCMPlay)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D1)
	_ = e.AndI(m68k.SizeB, 0x07, m68k.Dn(m68k.D1))

	// Key-off channel D1 first (CDIS bit D1 = 1) before programming channel registers
	// so the final BCLR guarantees a 1 -> 0 (OFF -> ON) edge on real RF5C164 silicon,
	// forcing the hardware to reload the ST wave start pointer on every trigger.
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubPCMCDISShadow), m68k.Dn(m68k.D2))
	_ = e.BsetReg(m68k.D1, m68k.Dn(m68k.D2))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D2), m68k.AbsL(scdSubPCMCDISShadow))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D2), m68k.AbsL(scdSubPCMCDIS))

	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.Dn(m68k.D2))
	_ = e.OrI(m68k.SizeB, 0xC0, m68k.Dn(m68k.D2))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D2), m68k.AbsL(scdSubPCMCTRL))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMENV))

	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMST))
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMPAN))

	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMFDL))
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMFDH))

	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+8), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMLSL))
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMLSH))

	// Enable channel bit in PRG-RAM CDIS shadow (0 = on), then write to write-only CDIS.
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubPCMCDISShadow), m68k.Dn(m68k.D0))
	_ = e.BclrReg(m68k.D1, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMCDISShadow))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMCDIS))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)

	// 0x0042 PCMStop (CMD1 = disable mask; OR into CDIS shadow so other channels stay unchanged).
	_ = e.Bind(lblCmdPCMStop)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D0))
	_ = e.Or(m68k.SizeB, m68k.AbsL(scdSubPCMCDISShadow), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMCDISShadow))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMCDIS))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)

	// 0x0043 PCMLoadDisc (CMD1..2=LBA, CMD3=pcmDestAddr, CMD4=len):
	// Streams directly from ISO-9660 -> Sub-CPU scratch sector ($7000) via DD=5 PRG-RAM
	// Hardware CDC DMA in a SINGLE continuous ROMREADN stream, then copies to RF5C164
	// Wave RAM split by 4 KB bank with a 4x-unrolled inner loop (0 per-byte bank checks).
	_ = e.Bind(lblCmdPCMLoadDisc)
	lblPCMDiscLoop := e.NewLabel()
	lblPCMDiscWaitStat := e.NewLabel()
	lblPCMDiscWaitRead := e.NewLabel()
	lblPCMDiscWaitEDT := e.NewLabel()
	lblPCMDiscChunkOK := e.NewLabel()
	lblPCMDiscBankLoop := e.NewLabel()
	lblPCMDiscBankFit := e.NewLabel()
	lblPCMDiscUnroll4 := e.NewLabel()
	lblPCMDiscTailCheck := e.NewLabel()
	lblPCMDiscTailLoop := e.NewLabel()
	lblPCMDiscBankNext := e.NewLabel()
	lblPCMDiscDone := e.NewLabel()
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubStreamState))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubStreamRemSecs))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D6)) // LBA
	_ = e.MoveQ(0, m68k.D4)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D4)) // pcmDestAddr
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+8), m68k.Dn(m68k.D5)) // remaining len
	_ = e.BccW(m68k.CondEQ, lblPCMDiscDone)
	// Issue ONE continuous ROMREADN for totalSectors = (len + 2047) >> 11.
	_ = e.MoveQ(0, m68k.D1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D1))
	_ = e.AddI(m68k.SizeL, ISOSectorSize-1, m68k.Dn(m68k.D1))
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D1)
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D1)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD4|m68k.MaskD5, m68k.PreDec(m68k.SP))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D6), m68k.Disp(0, m68k.A0))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Disp(4, m68k.A0))
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSROMReadN), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD4|m68k.MaskD5)
	_ = e.Bind(lblPCMDiscLoop)
	// Pull next contiguous sector via DD=5 PRG-RAM Hardware CDC DMA into scdSubScratchSector ($7000).
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD4|m68k.MaskD5, m68k.PreDec(m68k.SP))
	_ = e.Bind(lblPCMDiscWaitStat)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCStat), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblPCMDiscWaitStat)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x05), m68k.AbsL(scdSubCDCMode))
	_ = e.Move(m68k.SizeW, m68k.Imm(scdSubScratchSector>>3), m68k.AbsL(scdSubCDCDMAAddr))
	_ = e.Bind(lblPCMDiscWaitRead)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCRead), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblPCMDiscWaitRead)
	_ = e.Bind(lblPCMDiscWaitEDT)
	_ = e.BtstImm(7, m68k.AbsL(scdSubCDCMode))
	_ = e.BccS(m68k.CondEQ, lblPCMDiscWaitEDT)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCAck), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD4|m68k.MaskD5)
	// D2 = min(D5, 2048); D5 -= D2.
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D2))
	_ = e.CmpI(m68k.SizeW, ISOSectorSize, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondLS, lblPCMDiscChunkOK)
	_ = e.Move(m68k.SizeW, m68k.Imm(ISOSectorSize), m68k.Dn(m68k.D2))
	_ = e.Bind(lblPCMDiscChunkOK)
	_ = e.Sub(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D5))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A0)
	// Copy D2 bytes split by 4 KB RF5C164 Wave RAM bank boundaries.
	_ = e.Bind(lblPCMDiscBankLoop)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D4), m68k.Dn(m68k.D0))
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D0)
	_ = e.LsrImm(m68k.SizeW, 4, m68k.D0) // bank = (pcmDestAddr >> 12) & 0x0F
	_ = e.OrI(m68k.SizeB, 0x80, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMCTRL))
	_ = e.MoveQ(0, m68k.D1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D4), m68k.Dn(m68k.D1))
	_ = e.AndI(m68k.SizeL, 0x0FFF, m68k.Dn(m68k.D1)) // bankOff
	// D3 = min(D2, 0x1000 - bankOff).
	_ = e.Move(m68k.SizeW, m68k.Imm(0x1000), m68k.Dn(m68k.D3))
	_ = e.Sub(m68k.SizeW, m68k.Dn(m68k.D1), m68k.Dn(m68k.D3))
	_ = e.Cmp(m68k.SizeW, m68k.Dn(m68k.D2), m68k.D3)
	_ = e.BccS(m68k.CondLS, lblPCMDiscBankFit)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D3))
	_ = e.Bind(lblPCMDiscBankFit)
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D3), m68k.Dn(m68k.D4))
	_ = e.Sub(m68k.SizeW, m68k.Dn(m68k.D3), m68k.Dn(m68k.D2))
	// A1 = scdSubPCMWaveRAM + (bankOff << 1).
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Dn(m68k.D1))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubPCMWaveRAM), m68k.A1)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A1)
	// 4x unrolled byte -> odd-byte Wave RAM copy while D3 >= 4.
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D3), m68k.Dn(m68k.D0))
	_ = e.LsrImm(m68k.SizeW, 2, m68k.D0)
	_ = e.BccS(m68k.CondEQ, lblPCMDiscTailCheck)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.Bind(lblPCMDiscUnroll4)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Disp(0, m68k.A1))
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Disp(2, m68k.A1))
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Disp(4, m68k.A1))
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Disp(6, m68k.A1))
	_ = e.AddQ(m68k.SizeL, 8, m68k.An(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblPCMDiscUnroll4)
	_ = e.Bind(lblPCMDiscTailCheck)
	_ = e.AndI(m68k.SizeW, 0x03, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondEQ, lblPCMDiscBankNext)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D3))
	_ = e.Bind(lblPCMDiscTailLoop)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Ind(m68k.A1))
	_ = e.AddQ(m68k.SizeL, 2, m68k.An(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D3, lblPCMDiscTailLoop)
	_ = e.Bind(lblPCMDiscBankNext)
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondNE, lblPCMDiscBankLoop)
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D5))
	_ = e.BccW(m68k.CondNE, lblPCMDiscLoop)
	_ = e.Bind(lblPCMDiscDone)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)

	// 0x0050 ASICRender (matches mcd.BuildASICIPCCommand):
	//   CMD1 -> $FF8058 (StampDataSize)
	//   CMD2 -> $FF805A (StampMapBase)
	//   CMD3 -> $FF805E (ImageBufferBase)
	//   CMD4 -> $FF8066 (TraceTableBase; written last to start ASIC)
	//   CMD5 -> $FF8062 (HDotSize)
	//   CMD6 -> $FF8064 (VDotSize)
	//   CMD7 -> hi byte $FF805C (VCellSize), lo 3 bits $FF8060 (ImageOffset)
	_ = e.Bind(lblCmdASIC)
	lblASICWaitWR := e.NewLabel()
	lblWaitASIC := e.NewLabel()
	// Wait until Sub-CPU owns 2M Word RAM (RET bit 0 of $FF8003 == 0) before starting ASIC.
	_ = e.Bind(lblASICWaitWR)
	_ = e.BtstImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BccS(m68k.CondNE, lblASICWaitWR)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.AbsL(scdSubASICBase+0)) // StampDataSize ($FF8058)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4), m68k.AbsL(scdSubASICBase+2)) // StampMapBase ($FF805A)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+14), m68k.Dn(m68k.D0))           // CMD7 = (VCell<<8)|Offset
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(scdSubASICBase+4))           // VCellSize ($FF805C)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+6), m68k.AbsL(scdSubASICBase+6)) // ImageBufferBase ($FF805E)
	_ = e.AndI(m68k.SizeW, 0x0007, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubASICBase+8))             // ImageOffset ($FF8060)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+10), m68k.AbsL(scdSubASICBase+10)) // HDotSize ($FF8062)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+12), m68k.AbsL(scdSubASICBase+12)) // VDotSize ($FF8064)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+8), m68k.AbsL(scdSubASICBase+14))  // TraceTableBase ($FF8066, starts ASIC)
	lblASICDone := e.NewLabel()
	_ = e.Bind(lblWaitASIC)
	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdSubASICBase))
	_ = e.BccS(m68k.CondMI, lblWaitASIC)
	_ = e.Bind(lblASICDone)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	// Return Word RAM 2M to Main-CPU (RET = 1).
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BraW(lblFinish)

	// 0x0051 ASICPerspective: Sub-CPU generates 3D perspective floor trace directly in
	// 2M Word RAM (12.5 MHz, zero Main-CPU trace math) and runs ASIC.
	//   CMD1=camX (i16), CMD2=camY (i16), CMD3=camZ (u16), CMD4=scrollY (u16),
	//   CMD5=HDotSize, CMD6=VDotSize, CMD7=(noRepeat<<15)|((wordRAMBase>>8)&0x03FF).
	//   When (CMD7&0x7FFF)==0: legacy layout map=$04000, trace=$04800, img=$08000.
	//   Otherwise: compact 32 KB layout map=base+$4000, trace=base+$4800, img=base+$5000.
	lblRunStdASIC := e.NewLabel()
	_ = e.Bind(lblCmdASICPersp)
	lblPerspWaitWR := e.NewLabel()
	lblPerspZNonZero := e.NewLabel()
	lblPerspZClamped := e.NewLabel()
	lblPerspLoop := e.NewLabel()
	_ = e.Bind(lblPerspWaitWR)
	_ = e.BtstImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BccS(m68k.CondNE, lblPerspWaitWR)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D7), m68k.PreDec(m68k.SP))
	// A0 = SegaCDWordRAMSub2M + ((COMCMD7 & 0x03FF) << 8) + 0x04800
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+14), m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeW, 0x03FF, m68k.Dn(m68k.D0))
	_ = e.LslImm(m68k.SizeL, 8, m68k.D0)
	_ = e.AddI(m68k.SizeL, SegaCDWordRAMSub2M+0x04800, m68k.Dn(m68k.D0))
	_ = e.MoveA(m68k.SizeL, m68k.Dn(m68k.D0), m68k.A0)
	// D1.L = int32(camX) << 3
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D1))
	_ = e.ExtL(m68k.D1)
	_ = e.AslImm(m68k.SizeL, 3, m68k.D1)
	// D2.L = (int32(camY) + int32(uint16(scrollY))) << 3
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4), m68k.Dn(m68k.D2))
	_ = e.ExtL(m68k.D2)
	_ = e.Clr(m68k.SizeL, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+8), m68k.Dn(m68k.D0))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Dn(m68k.D2))
	_ = e.AslImm(m68k.SizeL, 3, m68k.D2)
	// D3.L = uint32(clamp(camZ, 1..2047)) << 8
	_ = e.Clr(m68k.SizeL, m68k.Dn(m68k.D3))
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondNE, lblPerspZNonZero)
	_ = e.Move(m68k.SizeW, m68k.Imm(48), m68k.Dn(m68k.D3))
	_ = e.Bind(lblPerspZNonZero)
	_ = e.CmpI(m68k.SizeW, 2047, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondLS, lblPerspZClamped)
	_ = e.Move(m68k.SizeW, m68k.Imm(2047), m68k.Dn(m68k.D3))
	_ = e.Bind(lblPerspZClamped)
	_ = e.LslImm(m68k.SizeL, 8, m68k.D3)
	// D4.W = halfW = HDotSize >> 1 (COMCMD5), D5.W = 16 (denom), D6.W = VDotSize (COMCMD6)
	lblPerspEmpty := e.NewLabel()
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+10), m68k.Dn(m68k.D4))
	_ = e.LsrImm(m68k.SizeW, 1, m68k.D4)
	_ = e.Move(m68k.SizeW, m68k.Imm(16), m68k.Dn(m68k.D5))
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+12), m68k.Dn(m68k.D6))
	_ = e.BccS(m68k.CondEQ, lblPerspEmpty)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D6))
	_ = e.Bind(lblPerspLoop)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D3), m68k.Dn(m68k.D0))
	_ = e.DivU(m68k.Dn(m68k.D5), m68k.D0)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D7))
	_ = e.MulU(m68k.Dn(m68k.D4), m68k.D7)
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D7)
	_ = e.Neg(m68k.SizeL, m68k.Dn(m68k.D7))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Dn(m68k.D7))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D7), m68k.PostInc(m68k.A0)) // StartX
	_ = e.Clr(m68k.SizeL, m68k.Dn(m68k.D7))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D7))
	_ = e.LsrImm(m68k.SizeW, 1, m68k.D7)
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D2), m68k.Dn(m68k.D7))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D7), m68k.PostInc(m68k.A0)) // StartY
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.PostInc(m68k.A0)) // DeltaX
	_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A0))                    // DeltaY = 0
	_ = e.AddQ(m68k.SizeW, 1, m68k.Dn(m68k.D5))
	_ = e.DBcc(m68k.CondRA, m68k.D6, lblPerspLoop)
	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D7))
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+10), m68k.Dn(m68k.D5)) // HDotSize
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+12), m68k.Dn(m68k.D6)) // VDotSize
	_ = e.BraW(lblRunStdASIC)
	_ = e.Bind(lblPerspEmpty)
	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D7))
	_ = e.BraW(lblASICDone)

	// 0x0052 ASICAffine: Sub-CPU computes sin/cos + 2D affine trace at $084800 and runs ASIC.
	//   CMD1=centerX (i16), CMD2=centerY (i16), CMD3=scaleX (u16 8.8), CMD4=scaleY (u16 8.8),
	//   CMD5=(angle<<8)|VDotSize, CMD6=HDotSize.
	lblSubSin511 := e.NewLabel()
	lblQSinTbl := e.NewLabel()
	_ = e.Bind(lblCmdASICAffine)
	lblAffWaitWR := e.NewLabel()
	lblAffLoop := e.NewLabel()
	_ = e.Bind(lblAffWaitWR)
	_ = e.BtstImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BccS(m68k.CondNE, lblAffWaitWR)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D7), m68k.PreDec(m68k.SP))
	// Compute sinA (D1.W) and cosA (D2.W) in 5.11 fixed-point via Sub-CPU quarter-wave LUT.
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+10), m68k.Dn(m68k.D5))
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D5) // D5.W = angle (0..255)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D0))
	_ = e.BsrW(lblSubSin511)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1)) // D1.W = sinA
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D0))
	_ = e.AddI(m68k.SizeW, 64, m68k.Dn(m68k.D0))
	_ = e.BsrW(lblSubSin511)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D2)) // D2.W = cosA
	// dxdx = (cosA * scaleX) >> 8 -> D3.W; dydx = (sinA * scaleX) >> 8 -> D4.W
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D3))
	_ = e.MulS(m68k.AbsL(scdSubCOMCMD0+6), m68k.D3)
	_ = e.AsrImm(m68k.SizeL, 8, m68k.D3)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.Dn(m68k.D4))
	_ = e.MulS(m68k.AbsL(scdSubCOMCMD0+6), m68k.D4)
	_ = e.AsrImm(m68k.SizeL, 8, m68k.D4)
	// dxdy = (-sinA * scaleY) >> 8 -> A1 (sign-ext 32); dydy = (cosA * scaleY) >> 8 -> A2
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.Dn(m68k.D7))
	_ = e.Neg(m68k.SizeW, m68k.Dn(m68k.D7))
	_ = e.MulS(m68k.AbsL(scdSubCOMCMD0+8), m68k.D7)
	_ = e.AsrImm(m68k.SizeL, 8, m68k.D7)
	_ = e.MoveA(m68k.SizeW, m68k.Dn(m68k.D7), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D7))
	_ = e.MulS(m68k.AbsL(scdSubCOMCMD0+8), m68k.D7)
	_ = e.AsrImm(m68k.SizeL, 8, m68k.D7)
	_ = e.MoveA(m68k.SizeW, m68k.Dn(m68k.D7), m68k.A2)
	// A0 = trace table ($080000 + base + $04800), D6.W = VDotSize,
	// D5.W = halfX = HDotSize >> 1, D0.W = halfY = VDotSize >> 1.
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+14), m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeW, 0x03FF, m68k.Dn(m68k.D0))
	_ = e.LslImm(m68k.SizeL, 8, m68k.D0)
	_ = e.AddI(m68k.SizeL, SegaCDWordRAMSub2M+0x04800, m68k.Dn(m68k.D0))
	_ = e.MoveA(m68k.SizeL, m68k.Dn(m68k.D0), m68k.A0)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+12), m68k.Dn(m68k.D5))
	_ = e.LsrImm(m68k.SizeW, 1, m68k.D5)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+10), m68k.Dn(m68k.D6))
	_ = e.AndI(m68k.SizeW, 0x00FF, m68k.Dn(m68k.D6))
	_ = e.BccW(m68k.CondEQ, lblPerspEmpty)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D6), m68k.Dn(m68k.D0))
	_ = e.LsrImm(m68k.SizeW, 1, m68k.D0)
	// D1.L = (int32(centerX)<<11) - halfX*dxdx - halfY*dxdy
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D1))
	_ = e.ExtL(m68k.D1)
	_ = e.AslImm(m68k.SizeL, 8, m68k.D1)
	_ = e.AslImm(m68k.SizeL, 3, m68k.D1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D7))
	_ = e.MulS(m68k.Dn(m68k.D3), m68k.D7)
	_ = e.Sub(m68k.SizeL, m68k.Dn(m68k.D7), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeW, m68k.An(m68k.A1), m68k.Dn(m68k.D7))
	_ = e.MulS(m68k.Dn(m68k.D0), m68k.D7)
	_ = e.Sub(m68k.SizeL, m68k.Dn(m68k.D7), m68k.Dn(m68k.D1))
	// D2.L = (int32(centerY)<<11) - halfX*dydx - halfY*dydy
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4), m68k.Dn(m68k.D2))
	_ = e.ExtL(m68k.D2)
	_ = e.AslImm(m68k.SizeL, 8, m68k.D2)
	_ = e.AslImm(m68k.SizeL, 3, m68k.D2)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D7))
	_ = e.MulS(m68k.Dn(m68k.D4), m68k.D7)
	_ = e.Sub(m68k.SizeL, m68k.Dn(m68k.D7), m68k.Dn(m68k.D2))
	_ = e.Move(m68k.SizeW, m68k.An(m68k.A2), m68k.Dn(m68k.D7))
	_ = e.MulS(m68k.Dn(m68k.D0), m68k.D7)
	_ = e.Sub(m68k.SizeL, m68k.Dn(m68k.D7), m68k.Dn(m68k.D2))
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D6))
	_ = e.Bind(lblAffLoop)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Dn(m68k.D7))
	_ = e.AsrImm(m68k.SizeL, 8, m68k.D7)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D7), m68k.PostInc(m68k.A0)) // StartX
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D2), m68k.Dn(m68k.D7))
	_ = e.AsrImm(m68k.SizeL, 8, m68k.D7)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D7), m68k.PostInc(m68k.A0)) // StartY
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D3), m68k.PostInc(m68k.A0)) // DeltaX
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D4), m68k.PostInc(m68k.A0)) // DeltaY
	_ = e.Add(m68k.SizeL, m68k.An(m68k.A1), m68k.Dn(m68k.D1))
	_ = e.Add(m68k.SizeL, m68k.An(m68k.A2), m68k.Dn(m68k.D2))
	_ = e.DBcc(m68k.CondRA, m68k.D6, lblAffLoop)
	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D7))
	// D5.W = HDotSize (CMD6), D6.W = VDotSize (CMD5 & 0xFF)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+12), m68k.Dn(m68k.D5))
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+10), m68k.Dn(m68k.D6))
	_ = e.AndI(m68k.SizeW, 0x00FF, m68k.Dn(m68k.D6))

	// Shared ASIC trigger (D5.W=HDotSize, D6.W=VDotSize, COMCMD7=(noRepeat<<15)|(base>>8)):
	//   StampDataSize=$0001 (RPT=1) or $0000 (RPT=0 when COMCMD7 bit 15 == 1).
	//   Legacy (base==0): Map=$04000, Trace=$04800, Img=$08000.
	//   Compact 2M (base!=0): Map=base+$4000, Trace=base+$4800, Img=base+$5000.
	_ = e.Bind(lblRunStdASIC)
	lblStdNoRpt := e.NewLabel()
	lblStdStampWr := e.NewLabel()
	lblStdImgCompact := e.NewLabel()
	lblStdImgWr := e.NewLabel()
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+14), m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondMI, lblStdNoRpt)
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0001), m68k.Dn(m68k.D0))
	_ = e.BraS(lblStdStampWr)
	_ = e.Bind(lblStdNoRpt)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Bind(lblStdStampWr)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubASICBase+0)) // StampDataSize ($FF8058)
	_ = e.AndI(m68k.SizeW, 0x03FF, m68k.Dn(m68k.D2))
	_ = e.LslImm(m68k.SizeW, 6, m68k.D2) // D2.W = wordRAMBase >> 2
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D0))
	_ = e.AddI(m68k.SizeW, 0x1000, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubASICBase+2)) // StampMapBase ((base+$04000)>>2)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D6), m68k.Dn(m68k.D0))
	_ = e.LsrImm(m68k.SizeW, 3, m68k.D0)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubASICBase+4)) // VCellSize ($FF805C)
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondNE, lblStdImgCompact)
	_ = e.Move(m68k.SizeW, m68k.Imm(0x2000), m68k.Dn(m68k.D0)) // Legacy ImageBufferBase ($08000>>2)
	_ = e.BraS(lblStdImgWr)
	_ = e.Bind(lblStdImgCompact)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D0))
	_ = e.AddI(m68k.SizeW, 0x1400, m68k.Dn(m68k.D0)) // Compact 2M ImageBufferBase ((base+$05000)>>2)
	_ = e.Bind(lblStdImgWr)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubASICBase+6))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubASICBase+8)) // ImageOffset = 0
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.AbsL(scdSubASICBase+10))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D6), m68k.AbsL(scdSubASICBase+12))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D0))
	_ = e.AddI(m68k.SizeW, 0x1200, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubASICBase+14)) // TraceTableBase ((base+$04800)>>2, starts ASIC)
	_ = e.BraW(lblWaitASIC)

	// Completion: acknowledge SubFlag = MainFlag (D7.B).
	// For async fire-and-forget commands (D7.B >= 0x80), return directly to lblPoll
	// without waiting for MainFlag == 0. For lockstep commands (0x02..0x7F), wait for
	// MainFlag == 0 and clear SubFlag = 0.
	_ = e.Bind(lblFinish)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D7), m68k.AbsL(scdSubCommSubFlag))
	_ = e.Tst(m68k.SizeB, m68k.Dn(m68k.D7))
	_ = e.BccW(m68k.CondMI, lblPoll)
	_ = e.Bind(lblWaitMainClear)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdSubCommMainFlag))
	_ = e.BccS(m68k.CondNE, lblWaitMainClear)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubCommSubFlag))
	_ = e.BraW(lblPoll)

	// Subroutine lblSubSin511: D0.B = angle (0..255) -> D0.W = signed 5.11 sine (-2048..2048).
	// Clobbers D0, D7, A3.
	_ = e.Bind(lblSubSin511)
	lblSinNoMirror := e.NewLabel()
	lblSinDone := e.NewLabel()
	_ = e.AndI(m68k.SizeW, 0x00FF, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D7))
	_ = e.AndI(m68k.SizeW, 63, m68k.Dn(m68k.D0))
	_ = e.BtstImm(6, m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondEQ, lblSinNoMirror)
	_ = e.Neg(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = e.AddI(m68k.SizeW, 64, m68k.Dn(m68k.D0))
	_ = e.Bind(lblSinNoMirror)
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D0))
	_ = e.LeaPC(lblQSinTbl, m68k.A3)
	_ = e.AddA(m68k.SizeW, m68k.Dn(m68k.D0), m68k.A3)
	_ = e.Move(m68k.SizeW, m68k.Ind(m68k.A3), m68k.Dn(m68k.D0))
	_ = e.BtstImm(7, m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondEQ, lblSinDone)
	_ = e.Neg(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = e.Bind(lblSinDone)
	_ = e.Rts()

	// 65-entry quarter-wave 5.11 sine LUT (angles 0..64 -> 0..90 deg, 130 bytes).
	_ = e.Bind(lblQSinTbl)
	qSin511 := [65]uint16{
		0, 50, 100, 151, 201, 251, 301, 350,
		400, 449, 498, 546, 595, 642, 690, 737,
		784, 830, 876, 921, 965, 1009, 1053, 1096,
		1138, 1179, 1220, 1260, 1299, 1338, 1375, 1412,
		1448, 1483, 1517, 1551, 1583, 1615, 1645, 1674,
		1703, 1730, 1757, 1782, 1806, 1829, 1851, 1872,
		1892, 1911, 1928, 1945, 1960, 1974, 1987, 1998,
		2009, 2018, 2026, 2033, 2038, 2042, 2046, 2047,
		2048,
	}
	for _, w := range qSin511 {
		_ = e.EmitWord(w)
	}

	code, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: default Sega CD SP encode error: %w", err)
	}
	maxSPSize := int(scdSubScratchSector - SegaCDSPBase)
	if len(code) > maxSPSize {
		return nil, fmt.Errorf("rom: default Sega CD SP (%d B) exceeds $%X..$%X budget (%d B)", len(code), SegaCDSPBase, scdSubScratchSector-1, maxSPSize)
	}

	// Patch user call table relative word offsets from tableOff ($006020).
	labels := []m68k.Label{lblInit, lblMain, lblInt2, lblUser}
	for i, lbl := range labels {
		off, err := e.LabelOffset(lbl)
		if err != nil {
			return nil, fmt.Errorf("rom: SP label %d unresolved: %w", i, err)
		}
		rel := off - tableOff
		if rel < 0 || rel > 0x7FFF {
			return nil, fmt.Errorf("rom: SP user call table offset %d out of range", rel)
		}
		binary.BigEndian.PutUint16(code[tableOff+i*2:tableOff+i*2+2], uint16(rel))
	}
	return code, nil
}

type scdMainBootStub struct {
	bytes          []byte
	wramBlobSrcOff int
	wramBlobOff    int
	romDataOff     int
	wramDataOff    int
	dataCountOff   int
	wramBSSOff     int
	bssCountOff    int
	entryOff       int
	vblankPtrOff   int
	hblankPtrOff   int
	hblankISROff   int
	hblankCallOff  int
}

func emitSegaCDWRAMTrampolineBlob() ([]byte, error) {
	e := m68k.NewEmitter()

	// Offset 0 ($00FF0008): Level 6 VBlank ISR (8 bytes).
	_ = e.AddQ(m68k.SizeL, 1, m68k.AbsL(MDVBlankCountAddr))
	_ = e.Rte()
	if e.PC() != int(SegaCDWRAMHBlankRTEAddr-SegaCDWRAMVBlankISRAddr) {
		return nil, fmt.Errorf("rom: unexpected WRAM VBlank ISR size %d", e.PC())
	}

	// Offset 8 ($00FF0010): Default Level 4 HBlank RTE + pad (4 bytes).
	_ = e.Rte()
	_ = e.Nop()
	if e.PC() != int(SegaCDWordRAMTrampolineAddr-SegaCDWRAMVBlankISRAddr) {
		return nil, fmt.Errorf("rom: unexpected WRAM HBlank RTE offset %d", e.PC())
	}

	// Offset 12 ($00FF0014): Word RAM 2M handoff + COMM IPC lockstep trampoline.
	// Executes entirely in Main WRAM so Word RAM ($200000) can be safely owned by Sub-CPU.
	// Captures prior Z80 BUSREQ state, releases Z80 RESET ($A11200=$0100) before polling
	// BUSREQ so a reset-held Z80 never hangs, and restores prior BUSREQ state after RET=1
	// so callers holding Z80 bus pins never lose ownership. Fits in exactly 120 bytes ($FF0008..$FF007F).
	waitZ80Bus := e.NewLabel()
	waitDone := e.NewLabel()
	waitIdle := e.NewLabel()
	waitRET := e.NewLabel()
	skipRelease := e.NewLabel()

	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskA0, m68k.PreDec(m68k.SP))

	// Base A0 = $00A1200F (SubFlag): -$0F0F(A0) = $A11100 (BUSREQ), -$0E0F(A0) = $A11200 (RESET), -1(A0) = $A1200E (MainFlag).
	_ = e.Lea(m68k.AbsL(scdMainCommSubFlag), m68k.A0)
	// Save prior BUSREQ bit 0 into bit 15 (sign bit) of D0.W (1 = Z80 was running, 0 = already held).
	_ = e.Move(m68k.SizeB, m68k.Disp(-0x0F0F, m68k.A0), m68k.Dn(m68k.D0))
	_ = e.RorImm(m68k.SizeW, 1, m68k.D0)

	// Assert Z80 BUSREQ, deassert Z80 RESET ($A11200=$0100), and wait for bus grant (bit 0 clear).
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.AbsL(scdMainZ80BusReq))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.Disp(-0x0E0F, m68k.A0))
	_ = e.Bind(waitZ80Bus)
	_ = e.BtstImm(0, m68k.AbsL(scdMainZ80BusReq))
	_ = e.BccS(m68k.CondNE, waitZ80Bus)

	// Hand Word RAM 2M to Sub-CPU (DMNA = 1).
	_ = e.BsetImm(1, m68k.AbsL(scdMainMemModeByte))

	// Lockstep COMM IPC: MainFlag = seq, poll SubFlag == seq, MainFlag = 0, poll SubFlag == 0.
	// Byte ops on D0 preserve bits 8..15 of D0.W (bit 15 = prior Z80 BUSREQ state).
	_ = e.Move(m68k.SizeB, m68k.AbsL(SegaCDWRAMIPCSeqAddr), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdMainCommMainFlag))
	_ = e.Bind(waitDone)
	_ = e.Cmp(m68k.SizeB, m68k.Ind(m68k.A0), m68k.D0)
	_ = e.BccS(m68k.CondNE, waitDone)
	_ = e.Clr(m68k.SizeB, m68k.Disp(-1, m68k.A0))
	_ = e.Bind(waitIdle)
	_ = e.Tst(m68k.SizeB, m68k.Ind(m68k.A0))
	_ = e.BccS(m68k.CondNE, waitIdle)

	// Wait for Sub-CPU to return Word RAM 2M to Main-CPU (RET bit 0 == 1).
	_ = e.Bind(waitRET)
	_ = e.BtstImm(0, m68k.AbsL(scdMainMemModeByte))
	_ = e.BccS(m68k.CondEQ, waitRET)

	// Release Z80 BUSREQ only if Z80 was running on entry (D0.W bit 15 == 1).
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondPL, skipRelease)
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0000), m68k.AbsL(scdMainZ80BusReq))

	_ = e.Bind(skipRelease)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskA0)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.Rts()

	blob, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: Sega CD WRAM trampoline encode error: %w", err)
	}
	if len(blob)%2 != 0 || SegaCDWRAMVBlankISRAddr+uint32(len(blob)) > SegaCDWRAMDataStart {
		return nil, fmt.Errorf("rom: Sega CD WRAM trampoline size %d exceeds reserved region", len(blob))
	}
	return blob, nil
}

func emitSegaCDMainBootStub(hasData, hasBSS, hasHBlank bool) (*scdMainBootStub, error) {
	wramBlob, err := emitSegaCDWRAMTrampolineBlob()
	if err != nil {
		return nil, err
	}

	e := m68k.NewEmitter()
	s := &scdMainBootStub{}

	// 1. Supervisor mode, mask interrupts, reset SP below BIOS jump table.
	_ = e.MoveToSR(m68k.Imm(0x2700))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDInitialSSP), m68k.SP)

	// 2. Clear VBlank counter at $00FF0000 and trampoline sequence slot at $00FF0004.
	_ = e.Clr(m68k.SizeL, m68k.AbsL(MDVBlankCountAddr))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(SegaCDWRAMIPCSeqAddr))

	// 2b. Copy WRAM-resident VBlank/HBlank ISRs and Word RAM IPC trampoline to $00FF0008.
	copyTrampLoop := e.NewLabel()
	s.wramBlobSrcOff = e.PC() + 2
	_ = e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDWRAMVBlankISRAddr), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(len(wramBlob)/2-1)), m68k.Dn(m68k.D0))
	_ = e.Bind(copyTrampLoop)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, copyTrampLoop)

	// 3. Install Level 6 VBlank ISR into BIOS RAM jump table ($FFFD0C: JMP abs.l -> $00FF0008).
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.AbsL(scdBIOSVintJump))
	s.vblankPtrOff = e.PC() + 2
	_ = e.Move(m68k.SizeL, m68k.Imm(0), m68k.AbsL(scdBIOSVintJump+2))

	// 4. Install Level 4 HBlank ISR into BIOS RAM jump table ($FFFD06: JMP abs.l)
	//    and route Gate Array H-Int vector ($A12006) to $FD06.
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.AbsL(scdBIOSHintJump))
	s.hblankPtrOff = e.PC() + 2
	_ = e.Move(m68k.SizeL, m68k.Imm(0), m68k.AbsL(scdBIOSHintJump+2))
	_ = e.Move(m68k.SizeW, m68k.Imm(0xFD0C), m68k.AbsL(scdMainHIntVector))

	// 5. Copy .data from Word RAM to WRAM ($00FF0080+).
	if hasData {
		copyLoop := e.NewLabel()
		s.romDataOff = e.PC() + 2
		_ = e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A0)
		s.wramDataOff = e.PC() + 2
		_ = e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A1)
		s.dataCountOff = e.PC() + 2
		_ = e.Move(m68k.SizeW, m68k.Imm(0), m68k.Dn(m68k.D0))
		_ = e.Bind(copyLoop)
		_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
		_ = e.DBcc(m68k.CondRA, m68k.D0, copyLoop)
	}

	// 6. Zero .bss in WRAM immediately after .data.
	if hasBSS {
		bssLoop := e.NewLabel()
		s.wramBSSOff = e.PC() + 2
		_ = e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A1)
		s.bssCountOff = e.PC() + 2
		_ = e.Move(m68k.SizeW, m68k.Imm(0), m68k.Dn(m68k.D0))
		_ = e.Bind(bssLoop)
		_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
		_ = e.DBcc(m68k.CondRA, m68k.D0, bssLoop)
	}

	// 7. Enable interrupts and call compiled Main-CPU entry point.
	_ = e.MoveToSR(m68k.Imm(0x2000))
	s.entryOff = e.PC() + 2
	_ = e.Jsr(m68k.AbsL(0))

	// 8. Safe halt loop if entry returns.
	haltLoop := e.NewLabel()
	_ = e.Bind(haltLoop)
	_ = e.MoveToSR(m68k.Imm(0x2700))
	_ = e.Stop(0x2700)
	_ = e.BraS(haltLoop)

	// 9. Level 4 HBlank ISR trampoline (optional; runs only when interrupts are unmasked).
	if hasHBlank {
		s.hblankISROff = e.PC()
		_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1|m68k.MaskA0|m68k.MaskA1, m68k.PreDec(m68k.SP))
		s.hblankCallOff = e.PC() + 2
		_ = e.Jsr(m68k.AbsL(0))
		_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1|m68k.MaskA0|m68k.MaskA1)
		_ = e.Rte()
	}

	// 10. Embedded WRAM-resident trampoline blob (copied to $00FF0008 at boot).
	e.Align2()
	s.wramBlobOff = e.PC()
	_ = e.EmitBytes(wramBlob)

	code, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: Sega CD main boot stub encode error: %w", err)
	}
	s.bytes = code
	return s, nil
}

type scdMainWRAMBootStub struct {
	bytes          []byte
	wramBlobSrcOff int
	wramBlobOff    int
	imgSrcOff      int
	imgDstOff      int
	imgCountOff    int
	wramBSSOff     int
	bssCountOff    int
	entryOff       int
	vblankPtrOff   int
	hblankPtrOff   int
}

// emitSegaCDMainWRAMBootStub emits a relocating boot stub at Word RAM $200000
// that copies the WRAM trampoline to $FF0008 and the entire single-region
// Main-CPU game image (.text+.rodata+.data) into Main WRAM ($FF0080+), zeros
// .bss, installs WRAM-resident VBlank/HBlank vectors, enables interrupts, and
// jumps into WRAM — freeing all 256 KB of Word RAM for 1M/1M double buffering.
func emitSegaCDMainWRAMBootStub(hasBSS bool) (*scdMainWRAMBootStub, error) {
	wramBlob, err := emitSegaCDWRAMTrampolineBlob()
	if err != nil {
		return nil, err
	}

	e := m68k.NewEmitter()
	s := &scdMainWRAMBootStub{}

	// 1. Supervisor mode, mask interrupts, reset SP below BIOS jump table.
	_ = e.MoveToSR(m68k.Imm(0x2700))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDInitialSSP), m68k.SP)

	// 2. Clear VBlank counter at $00FF0000 and trampoline sequence slot at $00FF0004.
	_ = e.Clr(m68k.SizeL, m68k.AbsL(MDVBlankCountAddr))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(SegaCDWRAMIPCSeqAddr))

	// 3. Copy WRAM-resident VBlank/HBlank ISRs and Word RAM IPC trampoline to $00FF0008.
	copyTrampLoop := e.NewLabel()
	s.wramBlobSrcOff = e.PC() + 2
	_ = e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDWRAMVBlankISRAddr), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(len(wramBlob)/2-1)), m68k.Dn(m68k.D0))
	_ = e.Bind(copyTrampLoop)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, copyTrampLoop)

	// 4. Copy WRAM-resident game image (optional HBlank ISR + .text + .rodata + .data)
	//    from Word RAM ($200000 + len(stub)) into Main WRAM ($FF0080+).
	copyImgLoop := e.NewLabel()
	s.imgSrcOff = e.PC() + 2
	_ = e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A0)
	s.imgDstOff = e.PC() + 2
	_ = e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A1)
	s.imgCountOff = e.PC() + 2
	_ = e.Move(m68k.SizeW, m68k.Imm(0), m68k.Dn(m68k.D0))
	_ = e.Bind(copyImgLoop)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, copyImgLoop)

	// 5. Zero .bss in WRAM immediately after .data.
	if hasBSS {
		bssLoop := e.NewLabel()
		s.wramBSSOff = e.PC() + 2
		_ = e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A1)
		s.bssCountOff = e.PC() + 2
		_ = e.Move(m68k.SizeW, m68k.Imm(0), m68k.Dn(m68k.D0))
		_ = e.Bind(bssLoop)
		_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
		_ = e.DBcc(m68k.CondRA, m68k.D0, bssLoop)
	}

	// 6. Install WRAM-resident Level 6 VBlank ISR ($FFFD0C) and Level 4 HBlank ISR ($FFFD06).
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.AbsL(scdBIOSVintJump))
	s.vblankPtrOff = e.PC() + 2
	_ = e.Move(m68k.SizeL, m68k.Imm(0), m68k.AbsL(scdBIOSVintJump+2))

	_ = e.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.AbsL(scdBIOSHintJump))
	s.hblankPtrOff = e.PC() + 2
	_ = e.Move(m68k.SizeL, m68k.Imm(0), m68k.AbsL(scdBIOSHintJump+2))
	_ = e.Move(m68k.SizeW, m68k.Imm(0xFD0C), m68k.AbsL(scdMainHIntVector))

	// 7. Enable interrupts and jump into WRAM-resident entry point (never returning to Word RAM).
	_ = e.MoveToSR(m68k.Imm(0x2000))
	s.entryOff = e.PC() + 2
	_ = e.Jmp(m68k.AbsL(0))

	// 8. Embedded WRAM-resident trampoline blob (copied to $00FF0008 at boot).
	e.Align2()
	s.wramBlobOff = e.PC()
	_ = e.EmitBytes(wramBlob)
	e.Align2()

	code, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: Sega CD WRAM boot stub encode error: %w", err)
	}
	s.bytes = code
	return s, nil
}

// emitWRAMHBlankISR emits a 16-byte WRAM-resident Level 4 HBlank ISR wrapper
// calling the WRAM-linked Go HBlank handler at targetAddr.
func emitWRAMHBlankISR(targetAddr uint32) ([]byte, error) {
	e := m68k.NewEmitter()
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1|m68k.MaskA0|m68k.MaskA1, m68k.PreDec(m68k.SP))
	_ = e.Jsr(m68k.AbsL(targetAddr))
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1|m68k.MaskA0|m68k.MaskA1)
	_ = e.Rte()
	return e.Bytes()
}

type scdDualSubBootStub struct {
	bytes        []byte
	cacheBaseOff int
	cacheEndOff  int
	bssBaseOff   int
	bssCountOff  int
	entryOff     int
}

// emitSegaCDDualSubBootStub emits the compact Sub-68K boot stub at $008080 for SUB.BIN.
// It switches SP to $080000 (8 KB+ PRG-RAM stack), records free PRG-RAM cache bounds at
// $008040/$008044/$008048, zeroes .bss, enables interrupts, and calls Go main().
func emitSegaCDDualSubBootStub(hasBSS bool) (*scdDualSubBootStub, error) {
	e := m68k.NewEmitter()
	s := &scdDualSubBootStub{}

	_ = e.MoveToSR(m68k.Imm(0x2700))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDDualSubStackTop), m68k.SP)

	s.cacheBaseOff = e.PC() + 2
	_ = e.Move(m68k.SizeL, m68k.Imm(0), m68k.AbsL(SegaCDSubCacheBaseAddr))
	s.cacheEndOff = e.PC() + 2
	_ = e.Move(m68k.SizeL, m68k.Imm(0), m68k.AbsL(SegaCDSubCacheEndAddr))
	_ = e.Move(m68k.SizeL, m68k.Imm(SegaCDSubHeaderMagic), m68k.AbsL(SegaCDSubHeaderMagicAddr))

	if hasBSS {
		bssLoop := e.NewLabel()
		s.bssBaseOff = e.PC() + 2
		_ = e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A1)
		s.bssCountOff = e.PC() + 2
		_ = e.Move(m68k.SizeL, m68k.Imm(0), m68k.Dn(m68k.D0))
		_ = e.Bind(bssLoop)
		_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
		_ = e.SubQ(m68k.SizeL, 1, m68k.Dn(m68k.D0))
		_ = e.BccS(m68k.CondNE, bssLoop)
	}

	_ = e.MoveToSR(m68k.Imm(0x2000))
	s.entryOff = e.PC() + 2
	_ = e.Jsr(m68k.AbsL(0))

	haltLoop := e.NewLabel()
	_ = e.Bind(haltLoop)
	_ = e.MoveToSR(m68k.Imm(0x2700))
	_ = e.Stop(0x2700)
	_ = e.BraS(haltLoop)

	e.Align2()
	code, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: Sega CD Dual-CPU Sub boot stub encode error: %w", err)
	}
	s.bytes = code
	return s, nil
}

// BuildDualCPUSegaCDSP builds the compact Dual-CPU Sub-CPU Boot SP (~1.2 KB at $006000)
// that fits inside the 30 KB Sega CD System Area (LBA 1..15) alongside BuildDefaultSegaCDIP.
//
// Boot lifecycle:
//  1. Serves IP's FindFile("MAIN.BIN") + ReadSectors into 2M Word RAM ($080000 -> RET=1),
//     caching ISO-9660 root directory sector 0 at $007840..$00803F.
//  2. Serves WRAM-resident MAIN.BIN's CmdBootSub (0x0004, COMCMD1=initial Word RAM mode):
//     locates "SUB.BIN" in the cached root dir, streams it directly into Sub PRG-RAM
//     at SegaCDDualSubBase ($008080) via Hardware CDC DMA (DD=5), configures Word RAM
//     1M/1M or 2M mode, completes lockstep ack, sets SubFlag=0xFE (DualFlagBooting),
//     and jumps to $008080.
//  3. Keeps SP_INT2 resident to count Main->Sub INT2 interrupts at $00804C.
func BuildDualCPUSegaCDSP() ([]byte, error) {
	e := m68k.NewEmitter()

	// Standard 32-byte Sega CD SP module header at $006000..$00601F.
	_ = e.EmitBytes([]byte("MAIN       \x00"))
	_ = e.EmitWord(0x0100)
	_ = e.EmitWord(0x0000)
	_ = e.EmitLong(0x00000000)
	_ = e.EmitLong(0x00000000)
	_ = e.EmitLong(0x00000020)
	_ = e.EmitLong(0x00000000)

	tableOff := e.PC()
	_ = e.EmitWord(0) // SP_INIT
	_ = e.EmitWord(0) // SP_MAIN
	_ = e.EmitWord(0) // SP_INT2
	_ = e.EmitWord(0) // SP_USER
	_ = e.EmitWord(0) // Terminator

	lblInit := e.NewLabel()
	lblMain := e.NewLabel()
	lblInt2 := e.NewLabel()
	lblUser := e.NewLabel()

	// --- SP_INIT ---
	_ = e.Bind(lblInit)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubCommSubFlag))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0+4))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0+8))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0+12))
	_ = e.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.AbsL(scdSubPCMCDISShadow))
	_ = e.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.AbsL(scdSubPCMCDIS))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubDirCacheState))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(SegaCDSubINT2CountAddr))
	_ = e.Rts()

	// --- SP_INT2 (kept resident for Dual-CPU Main->Sub INT2 doorbells) ---
	_ = e.Bind(lblInt2)
	_ = e.AddQ(m68k.SizeL, 1, m68k.AbsL(SegaCDSubINT2CountAddr))
	_ = e.Rts()

	// --- SP_USER ---
	_ = e.Bind(lblUser)
	_ = e.Rts()

	// --- Helper: lblReadSub(D1.L=LBA, D2.W=count, A2=dst) -> D0.W=0 ---
	lblReadSub := e.NewLabel()
	lblReadDone := e.NewLabel()
	lblReadModePRGDMA := e.NewLabel()
	lblReadModeCDCTRN := e.NewLabel()
	lblReadModeReady := e.NewLabel()
	lblReadLoop := e.NewLabel()
	lblWaitCDCStat := e.NewLabel()
	lblReadUseTrn := e.NewLabel()
	lblWaitDMARead := e.NewLabel()
	lblWaitDMAEDT := e.NewLabel()
	lblWaitTrnRead := e.NewLabel()
	lblReadAck := e.NewLabel()

	_ = e.Bind(lblReadSub)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD1|m68k.MaskD2|m68k.MaskD3|m68k.MaskD4|m68k.MaskA0|m68k.MaskA1|m68k.MaskA2, m68k.PreDec(m68k.SP))
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D2))
	_ = e.BccW(m68k.CondEQ, lblReadDone)

	_ = e.Move(m68k.SizeL, m68k.An(m68k.A2), m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeL, 0x07, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, lblReadModeCDCTRN)
	_ = e.CmpA(m68k.SizeL, m68k.Imm(SegaCDWordRAMSub2M), m68k.A2)
	_ = e.BccS(m68k.CondLO, lblReadModePRGDMA)
	_ = e.MoveQ(0x07, m68k.D4) // DD=7: 2M Word RAM Hardware CDC DMA
	_ = e.BraS(lblReadModeReady)
	_ = e.Bind(lblReadModePRGDMA)
	_ = e.MoveQ(0x05, m68k.D4) // DD=5: Sub-CPU PRG-RAM Hardware CDC DMA
	_ = e.BraS(lblReadModeReady)
	_ = e.Bind(lblReadModeCDCTRN)
	_ = e.MoveQ(0x03, m68k.D4) // DD=3: CDCTRN fallback
	_ = e.Bind(lblReadModeReady)

	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Disp(0, m68k.A0))
	_ = e.MoveQ(0, m68k.D3)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D3))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D3), m68k.Disp(4, m68k.A0))
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSROMReadN), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))

	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D2))
	_ = e.Bind(lblReadLoop)
	_ = e.Bind(lblWaitCDCStat)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCStat), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblWaitCDCStat)

	_ = e.CmpI(m68k.SizeB, 0x03, m68k.Dn(m68k.D4))
	_ = e.BccS(m68k.CondEQ, lblReadUseTrn)

	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D4), m68k.AbsL(scdSubCDCMode))
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A2), m68k.Dn(m68k.D0))
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D0)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubCDCDMAAddr))
	_ = e.Bind(lblWaitDMARead)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCRead), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblWaitDMARead)
	_ = e.Bind(lblWaitDMAEDT)
	_ = e.BtstImm(7, m68k.AbsL(scdSubCDCMode))
	_ = e.BccS(m68k.CondEQ, lblWaitDMAEDT)
	_ = e.BraS(lblReadAck)

	_ = e.Bind(lblReadUseTrn)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x03), m68k.AbsL(scdSubCDCMode))
	_ = e.Bind(lblWaitTrnRead)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCRead), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblWaitTrnRead)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchHeader), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCTrn), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))

	_ = e.Bind(lblReadAck)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCAck), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))

	_ = e.AddA(m68k.SizeL, m68k.Imm(ISOSectorSize), m68k.A2)
	_ = e.DBcc(m68k.CondRA, m68k.D2, lblReadLoop)

	_ = e.Bind(lblReadDone)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD1|m68k.MaskD2|m68k.MaskD3|m68k.MaskD4|m68k.MaskA0|m68k.MaskA1|m68k.MaskA2)
	_ = e.Rts()

	// --- Helper: lblFindNameSub() -> D0.W=status, D1.L=LBA, D2.L=size ---
	// Target 12-byte uppercase name must already be in scdSubScratchName.
	lblFindNameSub := e.NewLabel()
	lblFindNotFound := e.NewLabel()
	lblFindCold := e.NewLabel()
	lblFindMultiCached := e.NewLabel()
	lblFindMultiCold := e.NewLabel()
	lblFindSecLoop := e.NewLabel()
	lblFindScanBuf := e.NewLabel()
	lblFindNextSec := e.NewLabel()
	lblFindRecLoop := e.NewLabel()
	lblFindCmpLoop := e.NewLabel()
	lblFindNextRec := e.NewLabel()
	lblFindMatched := e.NewLabel()
	lblFindRet := e.NewLabel()

	_ = e.Bind(lblFindNameSub)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD3|m68k.MaskD4|m68k.MaskD5|m68k.MaskD6|m68k.MaskA2|m68k.MaskA3|m68k.MaskA4|m68k.MaskA5|m68k.MaskA6, m68k.PreDec(m68k.SP))
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubDirCacheState), m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblFindCold)
	_ = e.CmpI(m68k.SizeB, 1, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, lblFindMultiCached)
	_ = e.Move(m68k.SizeW, m68k.Imm(1), m68k.AbsL(scdSubScratchDirRem))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubDirCacheBuf), m68k.A3)
	_ = e.BraW(lblFindScanBuf)

	_ = e.Bind(lblFindMultiCached)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubDirCacheLBA), m68k.AbsL(scdSubScratchDirLBA))
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubDirCacheSecs), m68k.AbsL(scdSubScratchDirRem))
	_ = e.BraS(lblFindSecLoop)

	_ = e.Bind(lblFindCold)
	_ = e.MoveQ(ISOPVDSector, m68k.D1)
	_ = e.MoveQ(1, m68k.D2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A2)
	_ = e.BsrW(lblReadSub)

	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubScratchSector+162), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.AbsL(scdSubDirCacheLBA))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.AbsL(scdSubScratchDirLBA))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubScratchSector+170), m68k.Dn(m68k.D2))
	_ = e.BccW(m68k.CondEQ, lblFindNotFound)
	_ = e.AddI(m68k.SizeL, ISOSectorSize-1, m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D2)
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D2)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.AbsL(scdSubDirCacheSecs))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.AbsL(scdSubScratchDirRem))
	_ = e.CmpI(m68k.SizeW, 1, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondNE, lblFindMultiCold)
	_ = e.MoveQ(1, m68k.D2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubDirCacheBuf), m68k.A2)
	_ = e.BsrW(lblReadSub)
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdSubDirCacheState))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubDirCacheBuf), m68k.A3)
	_ = e.BraS(lblFindScanBuf)

	_ = e.Bind(lblFindMultiCold)
	_ = e.Move(m68k.SizeB, m68k.Imm(2), m68k.AbsL(scdSubDirCacheState))

	_ = e.Bind(lblFindSecLoop)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubScratchDirLBA), m68k.Dn(m68k.D1))
	_ = e.MoveQ(1, m68k.D2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A2)
	_ = e.BsrW(lblReadSub)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A3)

	_ = e.Bind(lblFindScanBuf)
	_ = e.Lea(m68k.Disp(ISOSectorSize, m68k.A3), m68k.A6)
	_ = e.Bind(lblFindRecLoop)
	_ = e.CmpA(m68k.SizeL, m68k.An(m68k.A6), m68k.A3)
	_ = e.BccW(m68k.CondHS, lblFindNextSec)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.Ind(m68k.A3), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblFindNextSec)
	_ = e.BtstImm(1, m68k.Disp(25, m68k.A3))
	_ = e.BccS(m68k.CondNE, lblFindNextRec)

	_ = e.Lea(m68k.Disp(33, m68k.A3), m68k.A4)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchName), m68k.A5)
	_ = e.MoveQ(0, m68k.D3)
	_ = e.Move(m68k.SizeB, m68k.Disp(32, m68k.A3), m68k.Dn(m68k.D3))
	_ = e.MoveQ(11, m68k.D4)
	_ = e.Bind(lblFindCmpLoop)
	lblUseSpace := e.NewLabel()
	lblHaveRecChar := e.NewLabel()
	lblHaveTargetChar := e.NewLabel()
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondEQ, lblUseSpace)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A4), m68k.Dn(m68k.D5))
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D3))
	_ = e.CmpI(m68k.SizeB, ';', m68k.Dn(m68k.D5))
	_ = e.BccS(m68k.CondNE, lblHaveRecChar)
	_ = e.MoveQ(0, m68k.D3)
	_ = e.Bind(lblUseSpace)
	_ = e.MoveQ(' ', m68k.D5)
	_ = e.Bind(lblHaveRecChar)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A5), m68k.Dn(m68k.D6))
	_ = e.BccS(m68k.CondNE, lblHaveTargetChar)
	_ = e.MoveQ(' ', m68k.D6)
	_ = e.Bind(lblHaveTargetChar)
	_ = e.Cmp(m68k.SizeB, m68k.Dn(m68k.D6), m68k.D5)
	_ = e.BccS(m68k.CondNE, lblFindNextRec)
	_ = e.DBcc(m68k.CondRA, m68k.D4, lblFindCmpLoop)
	_ = e.BraS(lblFindMatched)

	_ = e.Bind(lblFindNextRec)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D0), m68k.A3)
	_ = e.BraW(lblFindRecLoop)

	_ = e.Bind(lblFindNextSec)
	_ = e.AddQ(m68k.SizeL, 1, m68k.AbsL(scdSubScratchDirLBA))
	_ = e.SubQ(m68k.SizeW, 1, m68k.AbsL(scdSubScratchDirRem))
	_ = e.BccW(m68k.CondNE, lblFindSecLoop)
	_ = e.BraS(lblFindNotFound)

	_ = e.Bind(lblFindMatched)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeL, m68k.Disp(6, m68k.A3), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeL, m68k.Disp(14, m68k.A3), m68k.Dn(m68k.D2))
	_ = e.BraS(lblFindRet)

	_ = e.Bind(lblFindNotFound)
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDStatusErrNotFound)), m68k.Dn(m68k.D0))
	_ = e.MoveQ(0, m68k.D1)
	_ = e.MoveQ(0, m68k.D2)

	_ = e.Bind(lblFindRet)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD3|m68k.MaskD4|m68k.MaskD5|m68k.MaskD6|m68k.MaskA2|m68k.MaskA3|m68k.MaskA4|m68k.MaskA5|m68k.MaskA6)
	_ = e.Rts()

	// --- SP_MAIN: Boot IPC loop ---
	_ = e.Bind(lblMain)
	lblPoll := e.NewLabel()
	lblFinish := e.NewLabel()
	lblWaitMainClear := e.NewLabel()
	lblCmdPing := e.NewLabel()
	lblCmdFindFile := e.NewLabel()
	lblCmdReadSec := e.NewLabel()
	lblCmdBootSub := e.NewLabel()

	_ = e.Bind(lblPoll)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubCommMainFlag), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondEQ, lblPoll)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x01), m68k.AbsL(scdSubCommSubFlag))

	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdPing), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdPing)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdFindFile), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdFindFile)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdReadSectors), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdReadSec)
	_ = e.CmpI(m68k.SizeW, uint32(SCDCmdBootSub), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCmdBootSub)

	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDStatusErrUnknownCmd)), m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraW(lblFinish)

	// 0x0001 Ping
	_ = e.Bind(lblCmdPing)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDPingReply)), m68k.AbsL(scdSubCOMSTAT0+2))
	_ = e.BraW(lblFinish)

	// 0x0021 FindFile
	_ = e.Bind(lblCmdFindFile)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+2), m68k.AbsL(scdSubScratchName))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+6), m68k.AbsL(scdSubScratchName+4))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+10), m68k.AbsL(scdSubScratchName+8))
	_ = e.BsrW(lblFindNameSub)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.AbsL(scdSubCOMSTAT0+2))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D2), m68k.AbsL(scdSubCOMSTAT0+6))
	_ = e.BraW(lblFinish)

	// 0x0020 ReadSectors (for IP loading MAIN.BIN into 2M Word RAM $080000 -> RET=1)
	_ = e.Bind(lblCmdReadSec)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D2))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+8), m68k.Dn(m68k.D4))
	_ = e.AndI(m68k.SizeL, SegaCDWordRAM2MSize-1, m68k.Dn(m68k.D4))
	_ = e.AddI(m68k.SizeL, SegaCDWordRAMSub2M, m68k.Dn(m68k.D4))
	_ = e.MoveA(m68k.SizeL, m68k.Dn(m68k.D4), m68k.A2)
	_ = e.BsrW(lblReadSub)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BraW(lblFinish)

	// 0x0004 BootSub (CMD1=initial Word RAM mode: 0=2M, 1=1M/1M):
	// Finds "SUB.BIN", loads it via DD=5 PRG-RAM CDC DMA into $008080, configures
	// Word RAM mode, completes lockstep ack, sets SubFlag=0xFE, and jumps to $008080.
	_ = e.Bind(lblCmdBootSub)
	lblBootSubErr := e.NewLabel()
	lblBootSubSet1M := e.NewLabel()
	lblBootSubModeDone := e.NewLabel()
	lblBootWaitClear := e.NewLabel()
	_ = e.Move(m68k.SizeL, m68k.Imm(0x5355422E), m68k.AbsL(scdSubScratchName+0)) // "SUB."
	_ = e.Move(m68k.SizeL, m68k.Imm(0x42494E20), m68k.AbsL(scdSubScratchName+4)) // "BIN "
	_ = e.Move(m68k.SizeL, m68k.Imm(0x20202020), m68k.AbsL(scdSubScratchName+8)) // "    "
	_ = e.BsrW(lblFindNameSub)
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, lblBootSubErr)
	_ = e.Tst(m68k.SizeL, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondEQ, lblBootSubErr)
	// sectors = (size + 2047) >> 11
	_ = e.AddI(m68k.SizeL, ISOSectorSize-1, m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D2)
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDDualSubBase), m68k.A2)
	_ = e.BsrW(lblReadSub)

	// Configure Word RAM mode requested by COMCMD1 (0=2M with RET=1, non-zero=1M/1M with RET=0).
	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2))
	_ = e.BccS(m68k.CondNE, lblBootSubSet1M)
	_ = e.BclrImm(2, m68k.AbsL(scdSubMemModeByte)) // MODE = 0 (2M)
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte)) // RET = 1 (Main owns 2M until handoff)
	_ = e.BraS(lblBootSubModeDone)
	_ = e.Bind(lblBootSubSet1M)
	_ = e.BsetImm(2, m68k.AbsL(scdSubMemModeByte)) // MODE = 1 (1M/1M)
	_ = e.BclrImm(0, m68k.AbsL(scdSubMemModeByte)) // RET = 0 (Main=Bank0, Sub=Bank1)
	_ = e.Bind(lblBootSubModeDone)

	// Acknowledge CmdBootSub cleanly, wait MainFlag==0, mark DualFlagBooting (0xFE), jump to SUB.BIN.
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D7), m68k.AbsL(scdSubCommSubFlag))
	_ = e.Bind(lblBootWaitClear)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdSubCommMainFlag))
	_ = e.BccS(m68k.CondNE, lblBootWaitClear)
	_ = e.Move(m68k.SizeB, m68k.Imm(0xFE), m68k.AbsL(scdSubCommSubFlag))
	_ = e.Jmp(m68k.AbsL(SegaCDDualSubBase))

	_ = e.Bind(lblBootSubErr)
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDStatusErrNotFound)), m68k.AbsL(scdSubCOMSTAT0))

	_ = e.Bind(lblFinish)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D7), m68k.AbsL(scdSubCommSubFlag))
	_ = e.Bind(lblWaitMainClear)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdSubCommMainFlag))
	_ = e.BccS(m68k.CondNE, lblWaitMainClear)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubCommSubFlag))
	_ = e.BraW(lblPoll)

	code, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: dual-CPU Sega CD SP encode error: %w", err)
	}
	maxSPSize := int(scdSubScratchSector - SegaCDSPBase)
	if len(code) > maxSPSize {
		return nil, fmt.Errorf("rom: dual-CPU Sega CD SP (%d B) exceeds $%X..$%X budget (%d B)", len(code), SegaCDSPBase, scdSubScratchSector-1, maxSPSize)
	}

	labels := []m68k.Label{lblInit, lblMain, lblInt2, lblUser}
	for i, lbl := range labels {
		off, err := e.LabelOffset(lbl)
		if err != nil {
			return nil, fmt.Errorf("rom: dual-CPU SP label %d unresolved: %w", i, err)
		}
		rel := off - tableOff
		if rel < 0 || rel > 0x7FFF {
			return nil, fmt.Errorf("rom: dual-CPU SP user call table offset %d out of range", rel)
		}
		binary.BigEndian.PutUint16(code[tableOff+i*2:tableOff+i*2+2], uint16(rel))
	}
	return code, nil
}
