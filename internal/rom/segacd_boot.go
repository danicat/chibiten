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
	SCDCmdPing        uint16 = 0x0001
	SCDCmdWordRAMMode uint16 = 0x0002
	SCDCmdWordRAMSwap uint16 = 0x0003
	SCDCmdCDPlay      uint16 = 0x0010
	SCDCmdCDStop      uint16 = 0x0011
	SCDCmdCDPause     uint16 = 0x0012
	SCDCmdCDFade      uint16 = 0x0013
	SCDCmdReadSectors uint16 = 0x0020
	SCDCmdFindFile    uint16 = 0x0021
	SCDCmdBURAMRead   uint16 = 0x0030
	SCDCmdBURAMWrite  uint16 = 0x0031
	SCDCmdPCMUpload   uint16 = 0x0040
	SCDCmdPCMPlay     uint16 = 0x0041
	SCDCmdPCMStop     uint16 = 0x0042
	SCDCmdPCMLoadDisc uint16 = 0x0043
	SCDCmdASICRender  uint16 = 0x0050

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
	scdSubDirCacheBuf   uint32 = 0x00007840 // 2048-byte cached ISO root dir sector 0 ($7840..$803F)

	// _CDBIOS function codes.
	cdBIOSMSCStop     = 0x0002
	cdBIOSMSCPauseOn  = 0x0003
	cdBIOSMSCPauseOff = 0x0004
	cdBIOSFDRSet      = 0x0008
	cdBIOSFDRChg      = 0x0009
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

	// _BURAM function codes.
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
	// Clear ISO-9660 root directory cache state on boot.
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubDirCacheState))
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
	lblReadSub := e.NewLabel()
	lblReadDone := e.NewLabel()
	lblReadLoop := e.NewLabel()
	lblWaitCDCStat := e.NewLabel()
	lblWaitCDCRead := e.NewLabel()

	_ = e.Bind(lblReadSub)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD1|m68k.MaskD2|m68k.MaskD3|m68k.MaskA0|m68k.MaskA1|m68k.MaskA2, m68k.PreDec(m68k.SP))
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D2))
	_ = e.BccW(m68k.CondEQ, lblReadDone)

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

	// Poll CDCREAD until Carry == 0.
	_ = e.Bind(lblWaitCDCRead)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCRead), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblWaitCDCRead)

	// Transfer 2048 bytes via CDCTRN (A0=dst, A1=header scratch).
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchHeader), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCTrn), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))

	// Acknowledge sector via CDCACK.
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCAck), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))

	_ = e.AddA(m68k.SizeL, m68k.Imm(ISOSectorSize), m68k.A2)
	_ = e.DBcc(m68k.CondRA, m68k.D2, lblReadLoop)

	_ = e.Bind(lblReadDone)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD1|m68k.MaskD2|m68k.MaskD3|m68k.MaskA0|m68k.MaskA1|m68k.MaskA2)
	_ = e.Rts()

	// --- SP_MAIN: Lockstep COMM IPC polling loop ---
	_ = e.Bind(lblMain)
	lblPoll := e.NewLabel()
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
	lblCmdBURAMRead := e.NewLabel()
	lblCmdBURAMWrite := e.NewLabel()
	lblCmdPCMUpload := e.NewLabel()
	lblCmdPCMPlay := e.NewLabel()
	lblCmdPCMStop := e.NewLabel()
	lblCmdPCMLoadDisc := e.NewLabel()
	lblCmdASIC := e.NewLabel()

	_ = e.Bind(lblPoll)
	if hooks.TickAddr != 0 {
		_ = e.Jsr(m68k.AbsL(hooks.TickAddr))
	}
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubCommMainFlag), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondEQ, lblPoll)

	// Mark Sub-CPU busy (SubFlag = 0x01).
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

	// 0x0002 WordRAMMode (CMD1=0 -> 2M mode, CMD1=1 -> 1M/1M mode).
	_ = e.Bind(lblCmdWordRAMMode)
	lblSet1M := e.NewLabel()
	lblModeDone := e.NewLabel()
	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2))
	_ = e.BccS(m68k.CondNE, lblSet1M)
	_ = e.BclrImm(2, m68k.AbsL(scdSubMemModeByte))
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

	// 0x0030 BURAMRead / 0x0031 BURAMWrite via _BURAM ($5F16).
	// Contract: CMD1=offset, CMD2=length, CMD3..4=Word RAM byte offset (0..$3FFFF).
	// Stages fixed-filename "_BURAM" record ("CHIBISAV   ") in Word RAM and always returns RET=1.
	_ = e.Bind(lblCmdBURAMRead)
	lblBURAMReadErr := e.NewLabel()
	lblBURAMReadRet := e.NewLabel()
	lblBURAMShiftLoop := e.NewLabel()
	lblBURAMReadOK := e.NewLabel()
	_ = e.Move(m68k.SizeL, m68k.Imm(0x43484942), m68k.AbsL(scdSubScratchParams+0)) // "CHIB"
	_ = e.Move(m68k.SizeL, m68k.Imm(0x49534156), m68k.AbsL(scdSubScratchParams+4)) // "ISAV"
	_ = e.Move(m68k.SizeL, m68k.Imm(0x20202000), m68k.AbsL(scdSubScratchParams+8)) // "   \0"
	_ = e.MoveQ(0, m68k.D4)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D4)) // offset
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4), m68k.Dn(m68k.D5)) // length
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D1)) // Word RAM offset
	_ = e.AndI(m68k.SizeL, SegaCDWordRAM2MSize-1, m68k.Dn(m68k.D1))
	_ = e.AddI(m68k.SizeL, SegaCDWordRAMSub2M, m68k.Dn(m68k.D1))
	_ = e.MoveA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(buramRead), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubBURAM))
	_ = e.BccS(m68k.CondCS, lblBURAMReadErr)
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D4))
	_ = e.BccS(m68k.CondEQ, lblBURAMReadOK)
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D5))
	_ = e.BccS(m68k.CondEQ, lblBURAMReadOK)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D4), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A1)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D5))
	_ = e.Bind(lblBURAMShiftLoop)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D5, lblBURAMShiftLoop)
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
	_ = e.Move(m68k.SizeL, m68k.Imm(0x43484942), m68k.AbsL(scdSubScratchParams+0)) // "CHIB"
	_ = e.Move(m68k.SizeL, m68k.Imm(0x49534156), m68k.AbsL(scdSubScratchParams+4)) // "ISAV"
	_ = e.Move(m68k.SizeL, m68k.Imm(0x20202000), m68k.AbsL(scdSubScratchParams+8)) // "   \0"
	_ = e.MoveQ(0, m68k.D2)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4), m68k.Dn(m68k.D2)) // length
	_ = e.AddI(m68k.SizeL, 63, m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeL, 6, m68k.D2) // 64-byte _BURAM block count
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.AbsL(scdSubScratchParams+12))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D1)) // Word RAM offset
	_ = e.AndI(m68k.SizeL, SegaCDWordRAM2MSize-1, m68k.Dn(m68k.D1))
	_ = e.AddI(m68k.SizeL, SegaCDWordRAMSub2M, m68k.Dn(m68k.D1))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(buramWrite), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubBURAM))
	_ = e.BccS(m68k.CondCS, lblBURAMWriteErr)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	_ = e.BraS(lblBURAMWriteRet)
	_ = e.Bind(lblBURAMWriteErr)
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDStatusErrIO)), m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Bind(lblBURAMWriteRet)
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BraW(lblFinish)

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
	// Streams directly from ISO-9660 -> Sub-CPU scratch sector ($7000) -> RF5C164 Wave RAM
	// in a SINGLE continuous ROMREADN stream (0 per-sector re-seeks!) without touching Word RAM.
	_ = e.Bind(lblCmdPCMLoadDisc)
	lblPCMDiscLoop := e.NewLabel()
	lblPCMDiscWaitStat := e.NewLabel()
	lblPCMDiscWaitRead := e.NewLabel()
	lblPCMDiscChunkOK := e.NewLabel()
	lblPCMDiscCopy := e.NewLabel()
	lblPCMDiscSameBank := e.NewLabel()
	lblPCMDiscDone := e.NewLabel()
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
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD3|m68k.MaskD4|m68k.MaskD5, m68k.PreDec(m68k.SP))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchParams), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D6), m68k.Disp(0, m68k.A0))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Disp(4, m68k.A0))
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSROMReadN), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD3|m68k.MaskD4|m68k.MaskD5)
	_ = e.MoveQ(-1, m68k.D3) // cached Wave RAM bank = invalid
	_ = e.Bind(lblPCMDiscLoop)
	// Pull next contiguous sector from CDC into scdSubScratchSector without re-seeking.
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD3|m68k.MaskD4|m68k.MaskD5, m68k.PreDec(m68k.SP))
	_ = e.Bind(lblPCMDiscWaitStat)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCStat), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblPCMDiscWaitStat)
	_ = e.Bind(lblPCMDiscWaitRead)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCRead), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BccS(m68k.CondCS, lblPCMDiscWaitRead)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchHeader), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCTrn), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCAck), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD3|m68k.MaskD4|m68k.MaskD5)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D2))
	_ = e.CmpI(m68k.SizeW, ISOSectorSize, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondLS, lblPCMDiscChunkOK)
	_ = e.Move(m68k.SizeW, m68k.Imm(ISOSectorSize), m68k.Dn(m68k.D2))
	_ = e.Bind(lblPCMDiscChunkOK)
	_ = e.Sub(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D5))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubScratchSector), m68k.A0)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D2))
	_ = e.Bind(lblPCMDiscCopy)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D4), m68k.Dn(m68k.D0))
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D0)
	_ = e.LsrImm(m68k.SizeW, 4, m68k.D0) // bank = (pcmDestAddr >> 12) & 0x0F
	_ = e.Cmp(m68k.SizeB, m68k.Dn(m68k.D3), m68k.D0)
	_ = e.BccS(m68k.CondEQ, lblPCMDiscSameBank)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.Dn(m68k.D3))
	_ = e.OrI(m68k.SizeB, 0x80, m68k.Dn(m68k.D0)) // ON=1, MOD=0 (wave bank select)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMCTRL))
	_ = e.Bind(lblPCMDiscSameBank)
	_ = e.MoveQ(0, m68k.D1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D4), m68k.Dn(m68k.D1))
	_ = e.AndI(m68k.SizeL, 0x0FFF, m68k.Dn(m68k.D1))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Dn(m68k.D1)) // odd-byte stride = 2
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubPCMWaveRAM), m68k.A1)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A1)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Ind(m68k.A1))
	_ = e.AddQ(m68k.SizeW, 1, m68k.Dn(m68k.D4))
	_ = e.DBcc(m68k.CondRA, m68k.D2, lblPCMDiscCopy)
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
	lblWaitASIC := e.NewLabel()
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
	_ = e.Bind(lblWaitASIC)
	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdSubASICBase))
	_ = e.BccS(m68k.CondMI, lblWaitASIC)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdSubCOMSTAT0))
	// Return Word RAM 2M to Main-CPU (RET = 1).
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte))

	// Lockstep completion: SubFlag = MainFlag (D7.B), wait MainFlag == 0, clear SubFlag.
	_ = e.Bind(lblFinish)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D7), m68k.AbsL(scdSubCommSubFlag))
	_ = e.Bind(lblWaitMainClear)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdSubCommMainFlag))
	_ = e.BccS(m68k.CondNE, lblWaitMainClear)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubCommSubFlag))
	_ = e.BraW(lblPoll)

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
	// Asserts Z80 BUSREQ before DMNA=1 and releases it after RET=1 so the Z80 CSB
	// audio driver never reads unmapped Word RAM through its 68K bank window.
	waitZ80Bus := e.NewLabel()
	waitDone := e.NewLabel()
	waitIdle := e.NewLabel()
	waitRET := e.NewLabel()

	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.PreDec(m68k.SP))

	// Pause Z80 (BUSREQ=1 and wait bit 0 of $A11100 clear).
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.AbsL(scdMainZ80BusReq))
	_ = e.Bind(waitZ80Bus)
	_ = e.BtstImm(0, m68k.AbsL(scdMainZ80BusReq))
	_ = e.BccS(m68k.CondNE, waitZ80Bus)

	// Hand Word RAM 2M to Sub-CPU (DMNA = 1).
	_ = e.BsetImm(1, m68k.AbsL(scdMainMemModeByte))

	// Lockstep COMM IPC: MainFlag = seq, poll SubFlag == seq, MainFlag = 0, poll SubFlag == 0.
	_ = e.Move(m68k.SizeB, m68k.AbsL(SegaCDWRAMIPCSeqAddr), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdMainCommMainFlag))
	_ = e.Bind(waitDone)
	_ = e.Cmp(m68k.SizeB, m68k.AbsL(scdMainCommSubFlag), m68k.D0)
	_ = e.BccS(m68k.CondNE, waitDone)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdMainCommMainFlag))
	_ = e.Bind(waitIdle)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdMainCommSubFlag))
	_ = e.BccS(m68k.CondNE, waitIdle)

	// Wait for Sub-CPU to return Word RAM 2M to Main-CPU (RET bit 0 == 1).
	_ = e.Bind(waitRET)
	_ = e.BtstImm(0, m68k.AbsL(scdMainMemModeByte))
	_ = e.BccS(m68k.CondEQ, waitRET)

	// Release Z80 BUSREQ now that Word RAM is mapped back to Main-CPU.
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0000), m68k.AbsL(scdMainZ80BusReq))

	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D0))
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
