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

import "github.com/danicat/chibiten/internal/arch/m68k"

// emitBootAndUILoop emits Sub-CPU reset init, CDD settle, interactive BIOS UI
// command handling ($B1..$B7), universal LBA 0 + IP/SP loading, SP launch, and bootReadSectors.
func (b *subBIOSBuilder) emitBootAndUILoop() {
	e := b.e

	// --- Sub-CPU Boot Entry ($000200) ---
	_ = e.Bind(b.lblSubBoot)
	_ = e.MoveToSR(m68k.Imm(0x2700))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubInitialSSP), m68k.SP)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x01), m68k.AbsL(scdSubCommSubFlag)) // Stage 1: Sub-CPU running

	// Clear BIOS state RAM ($5D00..$5DFF, 128 words).
	lblClrVars := e.NewLabel()
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubVarsBase), m68k.A0)
	_ = e.Move(m68k.SizeW, m68k.Imm(127), m68k.Dn(m68k.D0))
	_ = e.Bind(lblClrVars)
	_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A0))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblClrVars)

	// Initialize CD-DA fader volume shadow/target to full volume ($0400) matching power-on.
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0400), m68k.AbsL(scdBIOSSubFaderVol))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0400), m68k.AbsL(scdBIOSSubFaderTarg))

	// Initialize default TOC table and queue CDD REQUEST(3) for disc TOC.
	_ = e.BsrW(b.lblInitDefaultTOC)

	// Deassert peripheral reset (RES0=1) and wait until hardware completes reset.
	_ = e.BsetImm(0, m68k.AbsL(scdBIOSSubReset))
	lblWaitRES0 := e.NewLabel()
	_ = e.Bind(lblWaitRES0)
	_ = e.BtstImm(0, m68k.AbsL(scdBIOSSubReset))
	_ = e.BccS(m68k.CondEQ, lblWaitRES0)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x02), m68k.AbsL(scdSubCommSubFlag)) // Stage 2: RES0 ready, waiting CDD
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4000), m68k.AbsL(scdBIOSSubFader)) // Full CD-DA volume ($0400 << 4)

	// Initialize LC89510 CDC: RESET, IFCTRL=$20 (DECIEN), CTRL0=$84 (DECEN|WRRQ), CTRL1=$00.
	emitCDCRegWrite(e, 15, 0x00) // RESET
	emitCDCRegWrite(e, 1, 0x20)  // IFCTRL: DECIEN=1
	emitCDCRegWrite(e, 10, 0x84) // CTRL0: DECEN=1, WRRQ=1
	emitCDCRegWrite(e, 11, 0x00) // CTRL1: Mode 1

	// Enable CDD HOCK ($FF8037 = $04), unmask Gate Array interrupts (IEN5|IEN4|IEN2 = $34),
	// and commit an initial CDD NOP ($FF8042..$FF804B, CMD9=$0F) to start the 75 Hz CDD loop.
	_ = e.Move(m68k.SizeB, m68k.Imm(0x04), m68k.AbsL(scdBIOSSubCDDCtrl))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x34), m68k.AbsL(scdBIOSSubIntMask))
	_ = e.MoveToSR(m68k.Imm(0x2000))

	// Commit initial CDD NOP ($FF8042..$FF804A) as five 16-bit words (word write to $FF804A commits on real hardware & Genesis Plus GX).
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubCDDCmd0), m68k.A1)
	_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
	_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
	_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
	_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x000F), m68k.Ind(m68k.A1))

	// Wait for 4 CDD ticks so CDD completes power-on settle.
	lblWaitCDDSettle := e.NewLabel()
	_ = e.Bind(lblWaitCDDSettle)
	_ = e.CmpI(m68k.SizeL, 4, m68k.AbsL(scdBIOSSubCDDTicks))
	_ = e.BccS(m68k.CondLO, lblWaitCDDSettle)

	// If Main-CPU requested interactive BIOS UI mode (MainFlag == $B0), serve
	// CD-DA Play/Stop/Pause commands until Main-CPU sends $B4 (Boot Disc).
	lblStartDiscBoot := e.NewLabel()
	lblUILoop := e.NewLabel()
	lblUIChkStop := e.NewLabel()
	lblUIChkPause := e.NewLabel()
	lblUIChkBoot := e.NewLabel()
	lblUIAck := e.NewLabel()
	lblUIWaitReturn := e.NewLabel()
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUIModeReady), m68k.AbsL(scdSubCommMainFlag))
	_ = e.BccW(m68k.CondNE, lblStartDiscBoot)
	_ = e.Move(m68k.SizeB, m68k.Imm(uint32(scdBIOSUIModeReady)), m68k.AbsL(scdSubCommSubFlag))

	_ = e.Bind(lblUILoop)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubCommMainFlag), m68k.Dn(m68k.D7))
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUIModeReady), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondEQ, lblUILoop)

	// $B1: Play CD-DA track (COMCMD1 = track, COMCMD2 = loop).
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUICmdPlay), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondNE, lblUIChkStop)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubCOMCMD0+2), m68k.A0)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSMSCPlay1), m68k.Dn(m68k.D0))
	lblUIPlayNoLoop := e.NewLabel()
	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4))
	_ = e.BccS(m68k.CondEQ, lblUIPlayNoLoop)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSMSCPlayR), m68k.Dn(m68k.D0))
	_ = e.Bind(lblUIPlayNoLoop)
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BraW(lblUIAck)

	// $B2: Stop CD-DA.
	_ = e.Bind(lblUIChkStop)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUICmdStop), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondNE, lblUIChkPause)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSMSCStop), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BraW(lblUIAck)

	// $B3: Pause/Resume CD-DA (COMCMD1 != 0 -> pause, 0 -> resume).
	_ = e.Bind(lblUIChkPause)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUICmdPause), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondNE, lblUIChkBoot)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSMSCPauseOff), m68k.Dn(m68k.D0))
	lblUIPauseResume := e.NewLabel()
	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2))
	_ = e.BccS(m68k.CondEQ, lblUIPauseResume)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSMSCPauseOn), m68k.Dn(m68k.D0))
	_ = e.Bind(lblUIPauseResume)
	_ = e.Jsr(m68k.AbsL(scdSubCDBIOS))
	_ = e.BraW(lblUIAck)

	// $B4: Boot disc (exit UI loop, sync flags to 0, proceed to LBA 0 loader).
	_ = e.Bind(lblUIChkBoot)
	lblUIChkBURAMDir := e.NewLabel()
	lblUIChkBURAMDel := e.NewLabel()
	lblUIChkBURAMFmt := e.NewLabel()
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUICmdBoot), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondNE, lblUIChkBURAMDir)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubCommSubFlag))
	lblUIBootWaitZero := e.NewLabel()
	_ = e.Bind(lblUIBootWaitZero)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdSubCommMainFlag))
	_ = e.BccS(m68k.CondNE, lblUIBootWaitZero)
	_ = e.BraW(lblStartDiscBoot)

	// $B5: Copy 176 logical bytes of internal Backup RAM superblock+directory ($FE0001..$FE015F)
	// into Word RAM ($080000..$0800AF) and hand Word RAM to Main-CPU (RET=1).
	_ = e.Bind(lblUIChkBURAMDir)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUICmdBURAMDir), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondNE, lblUIChkBURAMDel)
	lblUIWaitWRSub := e.NewLabel()
	lblUIBURAMCopy := e.NewLabel()
	_ = e.Bind(lblUIWaitWRSub)
	_ = e.BtstImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BccS(m68k.CondNE, lblUIWaitWRSub)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubBURAMBase), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDWordRAMSub2M), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(buramSuperBytes+buramMaxFiles*buramDirEntryBytes-1), m68k.Dn(m68k.D0))
	_ = e.Bind(lblUIBURAMCopy)
	_ = e.Move(m68k.SizeB, m68k.Ind(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.AddQ(m68k.SizeL, 2, m68k.An(m68k.A0))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblUIBURAMCopy)
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte)) // RET=1 -> Main-CPU owns Word RAM 2M
	_ = e.BraW(lblUIAck)

	// $B6: Delete internal Backup RAM file named in COMCMD1..6 (11 bytes + pad).
	_ = e.Bind(lblUIChkBURAMDel)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUICmdBURAMDel), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondNE, lblUIChkBURAMFmt)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+2), m68k.AbsL(scdBIOSSubBootParams+0))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+6), m68k.AbsL(scdBIOSSubBootParams+4))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdSubCOMCMD0+10), m68k.AbsL(scdBIOSSubBootParams+8))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubBootParams), m68k.A0)
	_ = e.Move(m68k.SizeW, m68k.Imm(buramDelete), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubBURAM))
	_ = e.BraW(lblUIAck)

	// $B7: Format internal Backup RAM via _BURAM(BRMFORMAT).
	lblUIChkIntroStart := e.NewLabel()
	lblUIChkIntroStep := e.NewLabel()
	lblUIChkIntroEnd := e.NewLabel()
	_ = e.Bind(lblUIChkBURAMFmt)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUICmdBURAMFmt), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondNE, lblUIChkIntroStart)
	_ = e.Move(m68k.SizeW, m68k.Imm(buramFormat), m68k.Dn(m68k.D0))
	_ = e.Jsr(m68k.AbsL(scdSubBURAM))
	_ = e.BraW(lblUIAck)

	// $B8: Intro 1M/1M start/init (COMCMD1=0: enter 1M/1M; COMCMD1=1: cache master, build LUTs, fill both banks).
	_ = e.Bind(lblUIChkIntroStart)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUICmdIntro1MStart), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondNE, lblUIChkIntroStep)
	_ = e.BsrW(b.lblIntro1MStart)
	_ = e.BraS(lblUIAck)

	// $B9: Async pipelined 1M/1M intro frame step (COMCMD1 = next introFrame).
	// Flips RET immediately, acks Main to $BB (busy) so Main runs CRAM DMA on Bank A
	// in parallel while Sub renders Bank B ($0C0000), then restores SubFlag = $B0.
	_ = e.Bind(lblUIChkIntroStep)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUICmdIntro1MStep), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondNE, lblUIChkIntroEnd)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2), m68k.Dn(m68k.D6))
	_ = e.BchgImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.Nop()
	_ = e.Nop()
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D7), m68k.AbsL(scdSubCommSubFlag))
	lblUIStepWaitMain := e.NewLabel()
	_ = e.Bind(lblUIStepWaitMain)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUIModeReady), m68k.AbsL(scdSubCommMainFlag))
	_ = e.BccS(m68k.CondNE, lblUIStepWaitMain)
	_ = e.Move(m68k.SizeB, m68k.Imm(uint32(scdBIOSUIIntroBusy)), m68k.AbsL(scdSubCommSubFlag))
	_ = e.BsrW(b.lblIntro1MStep)
	_ = e.Move(m68k.SizeB, m68k.Imm(uint32(scdBIOSUIModeReady)), m68k.AbsL(scdSubCommSubFlag))
	_ = e.BraW(lblUILoop)

	// $BA: Exit 1M/1M intro and restore 2M Word RAM (MODE=0, PM=00, RET=1) cleanly.
	_ = e.Bind(lblUIChkIntroEnd)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUICmdIntro1MEnd), m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondNE, lblUIAck)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x01), m68k.AbsL(scdSubMemModeByte))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdBIOSIntroInitFlag))

	// Acknowledge UI command (SubFlag = D7), wait for MainFlag == $B0, restore SubFlag = $B0.
	_ = e.Bind(lblUIAck)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D7), m68k.AbsL(scdSubCommSubFlag))
	_ = e.Bind(lblUIWaitReturn)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSUIModeReady), m68k.AbsL(scdSubCommMainFlag))
	_ = e.BccS(m68k.CondNE, lblUIWaitReturn)
	_ = e.Move(m68k.SizeB, m68k.Imm(uint32(scdBIOSUIModeReady)), m68k.AbsL(scdSubCommSubFlag))
	_ = e.BraW(lblUILoop)

	_ = e.Bind(lblStartDiscBoot)

	// Read LBA 0 (disc header + security block) into scdBIOSSubSectorBuf ($5000).
	_ = e.MoveQ(0, m68k.D1)
	_ = e.MoveQ(1, m68k.D2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubSectorBuf), m68k.A2)
	_ = e.BsrW(b.lblBootReadSectors)

	// Parse LBA 0 disc header ($5030=ipOff, $5034=ipSize, $5040=spOff, $5044=spSize).
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubSectorBuf+0x30), m68k.AbsL(scdBIOSSubBootIPOff))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubSectorBuf+0x34), m68k.AbsL(scdBIOSSubBootIPSize))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubSectorBuf+0x40), m68k.AbsL(scdBIOSSubBootSPOff))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubSectorBuf+0x44), m68k.AbsL(scdBIOSSubBootSPSize))

	// Wait until Sub-CPU owns Word RAM 2M (RET bit 0 of $FF8003 == 0).
	lblWaitSubWR := e.NewLabel()
	_ = e.Bind(lblWaitSubWR)
	_ = e.BtstImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.BccS(m68k.CondNE, lblWaitSubWR)

	// Load IP into Word RAM 2M ($080000).
	// Real Mega-CD hardware always copies LBA 0 [$0200..$07FF] (0x600 bytes) to $080000..$0805FF
	// (JP discs place IP at $0354 inside LBA 0 while US/EU discs place IP at LBA 1 / $0800).
	lblIPFromSector := e.NewLabel()
	lblIPLoadDone := e.NewLabel()
	lblCopySecBlock := e.NewLabel()

	// Always copy LBA 0 [$0200..$07FF] (768 words = 0x600 bytes) into Word RAM $080000..$0805FF.
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubSectorBuf+SegaCDSecurityBlockOffset), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDWordRAMSub2M), m68k.A2)
	_ = e.Move(m68k.SizeW, m68k.Imm(SegaCDSecurityBlockSize/2-1), m68k.Dn(m68k.D4))
	_ = e.Bind(lblCopySecBlock)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A2))
	_ = e.DBcc(m68k.CondRA, m68k.D4, lblCopySecBlock)

	// If ipOffset < 2048 (e.g. $0200), read any remaining bytes beyond $0600 from LBA 1+.
	// If ipOffset >= 2048 (e.g. $0800 on JP/US commercial discs), read ipSize bytes from ipOffset>>11
	// into $080600+ and add $0600 to reported IP copy size.
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubBootIPOff), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeL, ISOSectorSize, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondHS, lblIPFromSector)

	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubBootIPSize), m68k.Dn(m68k.D2))
	_ = e.SubI(m68k.SizeL, SegaCDSecurityBlockSize, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondLE, lblIPLoadDone)
	_ = e.AddI(m68k.SizeL, ISOSectorSize-1, m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D2)
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D2)
	_ = e.MoveQ(1, m68k.D1)
	_ = e.BsrW(b.lblBootReadSectors)
	_ = e.BraS(lblIPLoadDone)

	_ = e.Bind(lblIPFromSector)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D1)
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D1)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubBootIPSize), m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondEQ, lblIPLoadDone)
	_ = e.AddI(m68k.SizeL, ISOSectorSize-1, m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D2)
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D2)
	// A2 is already $080600 right after the $0600 LBA 0 block.
	_ = e.BsrW(b.lblBootReadSectors)
	_ = e.AddI(m68k.SizeL, SegaCDSecurityBlockSize, m68k.AbsL(scdBIOSSubBootIPSize))

	_ = e.Bind(lblIPLoadDone)

	// Load SP into PRG-RAM $006000.
	lblSPLoadDone := e.NewLabel()
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubBootSPSize), m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondEQ, lblSPLoadDone)
	_ = e.AddI(m68k.SizeL, ISOSectorSize-1, m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D2)
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D2)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubBootSPOff), m68k.Dn(m68k.D1))
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D1)
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D1)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDSPBase), m68k.A2)
	_ = e.BsrW(b.lblBootReadSectors)
	_ = e.Bind(lblSPLoadDone)

	// Universal IP entry offset detection relative to $FF0000:
	//  1. $080000 starts with BRA.W ($6000) -> entry 0 (clean-room / homebrew IP)
	//  2. $08002A has JP security BRA.W ($6000) -> entry = $002C + disp16 ($0156 on JP Mega-CD discs)
	//  3. Otherwise -> entry $0600 (US/EU Sega CD IP after 1536B security block)
	lblIPEntryUSEU := e.NewLabel()
	lblIPEntrySet := e.NewLabel()
	_ = e.MoveQ(0, m68k.D0)
	_ = e.CmpI(m68k.SizeW, 0x6000, m68k.AbsL(SegaCDWordRAMSub2M))
	_ = e.BccS(m68k.CondEQ, lblIPEntrySet)
	_ = e.CmpI(m68k.SizeW, 0x6000, m68k.AbsL(SegaCDWordRAMSub2M+0x002A))
	_ = e.BccS(m68k.CondNE, lblIPEntryUSEU)
	_ = e.Move(m68k.SizeW, m68k.AbsL(SegaCDWordRAMSub2M+0x002C), m68k.Dn(m68k.D0))
	_ = e.AddI(m68k.SizeL, 0x002C, m68k.Dn(m68k.D0))
	_ = e.BraS(lblIPEntrySet)
	_ = e.Bind(lblIPEntryUSEU)
	_ = e.Move(m68k.SizeL, m68k.Imm(SegaCDSecurityBlockSize), m68k.Dn(m68k.D0))
	_ = e.Bind(lblIPEntrySet)

	// Report IP size (COMSTAT0..1) and entry offset (COMSTAT2..3), return Word RAM (RET=1),
	// and signal Main-CPU (SubFlag = $A5).
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubBootIPSize), m68k.AbsL(scdSubCOMSTAT0))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(scdSubCOMSTAT0+4))
	_ = e.BsetImm(0, m68k.AbsL(scdSubMemModeByte)) // RET=1 -> Main-CPU owns Word RAM 2M
	_ = e.Move(m68k.SizeB, m68k.Imm(uint32(scdBIOSBootMagic)), m68k.AbsL(scdSubCommSubFlag))

	// Wait for Main-CPU to finish copying IP and acknowledge (MainFlag == $A5).
	lblWaitMainBootAck := e.NewLabel()
	_ = e.Bind(lblWaitMainBootAck)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSBootMagic), m68k.AbsL(scdSubCommMainFlag))
	_ = e.BccS(m68k.CondNE, lblWaitMainBootAck)

	// Clear COMSTAT0..7 so game SP/IP never sees stale BIOS boot metadata.
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0+0))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0+4))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0+8))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdSubCOMSTAT0+12))

	// Resolve SP user call table from $006018: [0]=SP_INIT, [1]=SP_MAIN, [2]=SP_INT2.
	_ = e.Move(m68k.SizeL, m68k.AbsL(SegaCDSPBase+0x18), m68k.Dn(m68k.D0))
	_ = e.AddI(m68k.SizeL, SegaCDSPBase, m68k.Dn(m68k.D0))
	_ = e.MoveA(m68k.SizeL, m68k.Dn(m68k.D0), m68k.A5) // A5 = user call table base

	// Install SP_INT2 handler into standard $005F34 (_USERCALL2) JMP slot if non-zero.
	// Mask Level 2 INT2 (and SR while patching $005F34) BEFORE patching, matching _SETJMPTBL.
	_ = e.Move(m68k.SizeB, m68k.Imm(0x30), m68k.AbsL(scdBIOSSubIntMask))
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	lblNoSPInt2 := e.NewLabel()
	_ = e.Move(m68k.SizeW, m68k.Disp(4, m68k.A5), m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondEQ, lblNoSPInt2)
	_ = e.ExtL(m68k.D1)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A5), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A0), m68k.AbsL(scdBIOSSubSPInt2Addr))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.AbsL(scdSubUserCall2))
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A0), m68k.AbsL(scdSubUserCall2+2))
	_ = e.Bind(lblNoSPInt2)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))

	// Call SP_INIT (_usercall0) with Level 2 INT2 masked (Mega-CD BIOS Manual p. 34),
	// then re-enable Level 2 INT2 (IEN5|IEN4|IEN2 = $34).
	_ = e.Move(m68k.SizeW, m68k.Disp(0, m68k.A5), m68k.Dn(m68k.D1))
	_ = e.ExtL(m68k.D1)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A5), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A5), m68k.PreDec(m68k.SP))
	_ = e.Jsr(m68k.Ind(m68k.A0))
	_ = e.MoveA(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.A5)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x34), m68k.AbsL(scdBIOSSubIntMask))

	// Ensure SubFlag is cleared (acknowledges $A5 to Main-CPU), wait for MainFlag == 0,
	// then call SP_MAIN (_usercall1) with D0.W = 0 in a BIOS loop (waiting for INT2 if it returns).
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdSubCommSubFlag))
	lblWaitMainZero := e.NewLabel()
	_ = e.Bind(lblWaitMainZero)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdSubCommMainFlag))
	_ = e.BccS(m68k.CondNE, lblWaitMainZero)

	_ = e.Move(m68k.SizeW, m68k.Disp(2, m68k.A5), m68k.Dn(m68k.D1))
	_ = e.ExtL(m68k.D1)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A5), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A0)
	lblSPMainLoop := e.NewLabel()
	_ = e.Bind(lblSPMainLoop)
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A0), m68k.PreDec(m68k.SP))
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Jsr(m68k.Ind(m68k.A0))
	_ = e.BsrW(b.lblWaitVSync)
	_ = e.MoveA(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.A0)
	_ = e.BraS(lblSPMainLoop)

	// --- Boot helper: bootReadSectors(D1=LBA, D2.W=count, A2=dst) ---
	_ = e.Bind(b.lblBootReadSectors)
	lblBRDone := e.NewLabel()
	lblBRLoop := e.NewLabel()
	lblBRWaitStat := e.NewLabel()
	lblBRWaitRead := e.NewLabel()
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1|m68k.MaskD2|m68k.MaskD3|m68k.MaskA0|m68k.MaskA1|m68k.MaskA2, m68k.PreDec(m68k.SP))
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D2))
	_ = e.BccW(m68k.CondEQ, lblBRDone)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubBootParams), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Disp(0, m68k.A0))
	_ = e.MoveQ(0, m68k.D3)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D3))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D3), m68k.Disp(4, m68k.A0))
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSROMReadN), m68k.Dn(m68k.D0))
	_ = e.BsrW(b.lblCDBIOSDispatch)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D2))
	_ = e.Bind(lblBRLoop)
	_ = e.Bind(lblBRWaitStat)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCStat), m68k.Dn(m68k.D0))
	_ = e.BsrW(b.lblCDBIOSDispatch)
	_ = e.BccS(m68k.CondCS, lblBRWaitStat)
	_ = e.Bind(lblBRWaitRead)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCRead), m68k.Dn(m68k.D0))
	_ = e.BsrW(b.lblCDBIOSDispatch)
	_ = e.BccS(m68k.CondCS, lblBRWaitRead)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A2), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubBootHdr), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCTrn), m68k.Dn(m68k.D0))
	_ = e.BsrW(b.lblCDBIOSDispatch)
	_ = e.Move(m68k.SizeW, m68k.Imm(cdBIOSCDCAck), m68k.Dn(m68k.D0))
	_ = e.BsrW(b.lblCDBIOSDispatch)
	_ = e.AddA(m68k.SizeL, m68k.Imm(ISOSectorSize), m68k.A2)
	_ = e.DBcc(m68k.CondRA, m68k.D2, lblBRLoop)
	_ = e.Bind(lblBRDone)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1|m68k.MaskD2|m68k.MaskD3|m68k.MaskA0|m68k.MaskA1|m68k.MaskA2)
	_ = e.Rts()

}

// emitISRsAndCDHelpers emits the Sub-CPU default RTE, Level 2 INT2 ($5F34),
// Level 4 CDD (75 Hz), Level 5 CDC (LC89510), LBA-to-BCD, and TOC helpers.
func (b *subBIOSBuilder) emitISRsAndCDHelpers() {
	e := b.e

	// --- Default Sub-CPU RTE ---
	_ = e.Bind(b.lblSubDefaultRTE)
	_ = e.Rte()

	// --- Level 2 INT2 ISR: save all registers, increment INT2 counter, call $005F34 (_USERCALL2) ---
	_ = e.Bind(b.lblSubInt2ISR)
	_ = e.MoveMToMem(m68k.SizeL, 0x7FFF, m68k.PreDec(m68k.SP)) // D0-D7/A0-A6
	_ = e.AddQ(m68k.SizeL, 1, m68k.AbsL(scdBIOSSubInt2Ticks))
	_ = e.Jsr(m68k.AbsL(scdSubUserCall2))
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), 0x7FFF) // D0-D7/A0-A6
	_ = e.Rte()

	// --- Level 4 CDD ISR (75 Hz): read RS0..RS9, update TOC cache, send queued CMD0..CMD9 or NOP ---
	_ = e.Bind(b.lblSubCDDISR)
	lblCDDReadLoop := e.NewLabel()
	lblCDDSkipTOC3 := e.NewLabel()
	lblCDDSkipTOC5Cache := e.NewLabel()
	lblCDDTrackFlagSet := e.NewLabel()
	lblCDDSkipTOC := e.NewLabel()
	lblCDDSendNOP := e.NewLabel()
	lblCDDCksumLoop := e.NewLabel()
	lblCDDSendLoop := e.NewLabel()
	lblCDDDone := e.NewLabel()

	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1|m68k.MaskD2|m68k.MaskA0|m68k.MaskA1, m68k.PreDec(m68k.SP))
	// Mask Level 5 CDC ISR unconditionally before touching shared CDD state
	// (TOC, CDDPending, CDDCmd); RTE restores the pre-interrupt SR automatically.
	_ = e.OrISR(0x0700)
	_ = e.AddQ(m68k.SizeL, 1, m68k.AbsL(scdBIOSSubCDDTicks))

	// Read 10 status nibbles from $FF8038..$FF8041 into scdBIOSSubCDDStatus.
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubCDDStat0), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubCDDStatus), m68k.A1)
	_ = e.MoveQ(9, m68k.D0)
	_ = e.Bind(lblCDDReadLoop)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Dn(m68k.D1))
	_ = e.AndI(m68k.SizeB, 0x0F, m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblCDDReadLoop)

	// Step active FDRCHG volume ramp once per 75 Hz CDD tick toward scdBIOSSubFaderTarg.
	lblFaderDone := e.NewLabel()
	lblFaderClear := e.NewLabel()
	lblFaderDown := e.NewLabel()
	lblFaderReached := e.NewLabel()
	lblFaderWrite := e.NewLabel()
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSSubFaderStep), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblFaderDone)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSSubFaderVol), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSSubFaderTarg), m68k.Dn(m68k.D2))
	_ = e.Cmp(m68k.SizeW, m68k.Dn(m68k.D2), m68k.D1)
	_ = e.BccS(m68k.CondEQ, lblFaderClear)
	_ = e.BccS(m68k.CondHI, lblFaderDown)
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = e.Cmp(m68k.SizeW, m68k.Dn(m68k.D2), m68k.D1)
	_ = e.BccS(m68k.CondLO, lblFaderWrite)
	_ = e.BraS(lblFaderReached)
	_ = e.Bind(lblFaderDown)
	_ = e.Sub(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondCS, lblFaderReached)
	_ = e.Cmp(m68k.SizeW, m68k.Dn(m68k.D2), m68k.D1)
	_ = e.BccS(m68k.CondHI, lblFaderWrite)
	_ = e.Bind(lblFaderReached)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D1))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdBIOSSubFaderStep))
	_ = e.Bind(lblFaderWrite)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubFaderVol))
	_ = e.LslImm(m68k.SizeW, 4, m68k.D1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubFader))
	_ = e.BraS(lblFaderDone)
	_ = e.Bind(lblFaderClear)
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdBIOSSubFaderStep))
	_ = e.Bind(lblFaderDone)

	// Pack RS2..RS8 into D1.L = (M_bcd<<24)|(S_bcd<<16)|(F_bcd<<8)|RS8 for RS1 == 0/1/3 caching.
	lblCDDSkipAbs := e.NewLabel()
	lblCDDSkipRel := e.NewLabel()
	lblCDDSkipLeadOut := e.NewLabel()
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+1), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeB, 3, m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondHI, lblCDDSkipLeadOut)
	_ = e.MoveQ(0, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+2), m68k.Dn(m68k.D1))
	_ = e.LslImm(m68k.SizeB, 4, m68k.D1)
	_ = e.Or(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+3), m68k.Dn(m68k.D1))
	_ = e.LslImm(m68k.SizeL, 8, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+4), m68k.Dn(m68k.D2))
	_ = e.LslImm(m68k.SizeB, 4, m68k.D2)
	_ = e.Or(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+5), m68k.Dn(m68k.D2))
	_ = e.Or(m68k.SizeB, m68k.Dn(m68k.D2), m68k.Dn(m68k.D1))
	_ = e.LslImm(m68k.SizeL, 8, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+6), m68k.Dn(m68k.D2))
	_ = e.LslImm(m68k.SizeB, 4, m68k.D2)
	_ = e.Or(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+7), m68k.Dn(m68k.D2))
	_ = e.Or(m68k.SizeB, m68k.Dn(m68k.D2), m68k.Dn(m68k.D1))
	_ = e.LslImm(m68k.SizeL, 8, m68k.D1)
	_ = e.Or(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+8), m68k.Dn(m68k.D1))
	_ = e.Tst(m68k.SizeB, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, lblCDDSkipAbs)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubAbsTime))
	_ = e.BraS(lblCDDSkipLeadOut)
	_ = e.Bind(lblCDDSkipAbs)
	_ = e.CmpI(m68k.SizeB, 1, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, lblCDDSkipRel)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubRelTime))
	_ = e.BraS(lblCDDSkipLeadOut)
	_ = e.Bind(lblCDDSkipRel)
	_ = e.CmpI(m68k.SizeB, 3, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, lblCDDSkipLeadOut)
	_ = e.AndI(m68k.SizeL, 0xFFFFFF00, m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubLeadOut))
	_ = e.Bind(lblCDDSkipLeadOut)

	// If RS1 == 0x4 (first/last track TOC report), cache firstTrack/lastTrack and kick off per-track TOC scan.
	_ = e.CmpI(m68k.SizeB, 4, m68k.AbsL(scdBIOSSubCDDStatus+1))
	_ = e.BccW(m68k.CondNE, lblCDDSkipTOC3)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+2), m68k.Dn(m68k.D0))
	_ = e.MulU(m68k.Imm(10), m68k.D0)
	_ = e.MoveQ(0, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+3), m68k.Dn(m68k.D1))
	_ = e.Add(m68k.SizeB, m68k.Dn(m68k.D1), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubTOCFirst))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubTOCTable+0))
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+4), m68k.Dn(m68k.D0))
	_ = e.MulU(m68k.Imm(10), m68k.D0)
	_ = e.MoveQ(0, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+5), m68k.Dn(m68k.D1))
	_ = e.Add(m68k.SizeB, m68k.Dn(m68k.D1), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubTOCLast))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubTOCTable+1))
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubTOCValid))
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCFirst), m68k.AbsL(scdBIOSSubTOCScanNext))
	_ = e.Bind(lblCDDSkipTOC3)

	// If RS1 == 0x5 (track start time) and no new command is pending (guards against stale
	// in-flight REQUEST(5, oldTrack) responses clobbering TOCTable[newTrack] or State 2/4/6/7):
	// pack RS2..RS7 once into D0.L = (M_bcd<<24)|(S_bcd<<16)|(F_bcd<<8), cache into TOCTable,
	// and advance State 2/6 (play) or State 4/7 (seek).
	_ = e.CmpI(m68k.SizeB, 5, m68k.AbsL(scdBIOSSubCDDStatus+1))
	_ = e.BccW(m68k.CondNE, lblCDDSkipTOC)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.BccW(m68k.CondNE, lblCDDSkipTOC)

	// Pack RS2..RS7 into D0.L = (M_bcd<<24)|(S_bcd<<16)|(F_bcd<<8)|0x00.
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+2), m68k.Dn(m68k.D0))
	_ = e.LslImm(m68k.SizeB, 4, m68k.D0)
	_ = e.Or(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+3), m68k.Dn(m68k.D0))
	_ = e.LslImm(m68k.SizeL, 8, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+4), m68k.Dn(m68k.D1))
	_ = e.LslImm(m68k.SizeB, 4, m68k.D1)
	_ = e.Or(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+5), m68k.Dn(m68k.D1))
	_ = e.Or(m68k.SizeB, m68k.Dn(m68k.D1), m68k.Dn(m68k.D0))
	_ = e.LslImm(m68k.SizeL, 8, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+6), m68k.Dn(m68k.D1))
	_ = e.LslImm(m68k.SizeB, 4, m68k.D1)
	_ = e.Or(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+7), m68k.Dn(m68k.D1))
	_ = e.Or(m68k.SizeB, m68k.Dn(m68k.D1), m68k.Dn(m68k.D0))
	_ = e.LslImm(m68k.SizeL, 8, m68k.D0)

	// Cache D0.L + track type flag into TOCTable[reqTrack*4] when 1 <= reqTrack <= 99.
	_ = e.MoveQ(0, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDReqTrack), m68k.Dn(m68k.D1))
	_ = e.CmpI(m68k.SizeB, 1, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondLO, lblCDDSkipTOC5Cache)
	_ = e.CmpI(m68k.SizeB, 99, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondHI, lblCDDSkipTOC5Cache)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Dn(m68k.D2))
	_ = e.LslImm(m68k.SizeL, 2, m68k.D2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubTOCTable), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D2), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Ind(m68k.A0)) // MM:SS:FF:00
	_ = e.BtstImm(2, m68k.AbsL(scdBIOSSubCDDStatus+8))
	_ = e.BccS(m68k.CondEQ, lblCDDTrackFlagSet)
	_ = e.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.Disp(3, m68k.A0)) // $FF for data track
	_ = e.Bind(lblCDDTrackFlagSet)
	_ = e.Bind(lblCDDSkipTOC5Cache)

	// Shared next-track resolver for single-track play (State 2 -> 6) and seek (State 4 -> 7):
	// D0.L holds track start MSF, D1.B holds reqTrack.
	lblCDDWaitTOCTrack := e.NewLabel()
	lblCDDCheckWaitNextTrack := e.NewLabel()
	lblCDDWaitNextTrack := e.NewLabel()
	lblCDDQueryNextTrack := e.NewLabel()
	lblCDDSetNextSeek := e.NewLabel()
	lblCDDQueueNextTrack := e.NewLabel()
	lblCDDDispatchAudio := e.NewLabel()
	lblCDDStartAudioSeek := e.NewLabel()

	_ = e.CmpI(m68k.SizeB, 2, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BccS(m68k.CondEQ, lblCDDWaitTOCTrack)
	_ = e.CmpI(m68k.SizeB, 4, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BccS(m68k.CondNE, lblCDDCheckWaitNextTrack)

	_ = e.Bind(lblCDDWaitTOCTrack)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubAudioStart))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdBIOSSubAudioEnd))
	// Single-track modes (1=MSCPLAY1/MSCSEEK1, 2=MSCPLAYR) on non-last tracks resolve next track start MSF.
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDAudioLp))
	_ = e.BccS(m68k.CondEQ, lblCDDDispatchAudio) // continuous MSCPLAY / MSCSEEK
	_ = e.CmpI(m68k.SizeB, 1, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondLO, lblCDDDispatchAudio)
	_ = e.CmpI(m68k.SizeB, 99, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondHS, lblCDDDispatchAudio)
	_ = e.Cmp(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCLast), m68k.D1)
	_ = e.BccS(m68k.CondHS, lblCDDDispatchAudio) // last track: end detected via lead-out
	// TOCTable[(reqTrack+1)*4] is at 4(A0) because 1 <= D1 < 99 guaranteed A0 was set above.
	_ = e.Move(m68k.SizeL, m68k.Disp(4, m68k.A0), m68k.Dn(m68k.D2))
	_ = e.AndI(m68k.SizeL, 0xFFFFFF00, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondEQ, lblCDDQueryNextTrack)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D2), m68k.AbsL(scdBIOSSubAudioEnd))
	_ = e.BraS(lblCDDDispatchAudio)

	// Next track not yet scanned: query REQUEST(5, reqTrack+1) and finish in State 6 (play) or 7 (seek).
	_ = e.Bind(lblCDDQueryNextTrack)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.Dn(m68k.D0))
	_ = e.AddQ(m68k.SizeB, 1, m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeB, 2, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BccS(m68k.CondNE, lblCDDSetNextSeek)
	_ = e.Move(m68k.SizeB, m68k.Imm(6), m68k.AbsL(scdBIOSSubCDDState)) // waitTOC-next-play
	_ = e.BraS(lblCDDQueueNextTrack)
	_ = e.Bind(lblCDDSetNextSeek)
	_ = e.Move(m68k.SizeB, m68k.Imm(7), m68k.AbsL(scdBIOSSubCDDState)) // waitTOC-next-seek
	_ = e.Bind(lblCDDQueueNextTrack)
	_ = e.BsrW(b.lblQueueTrackReq)
	_ = e.BraS(lblCDDSkipTOC)

	// State 6 (waitTOC-next-play) and State 7 (waitTOC-next-seek): D0.L holds next-track start MSF.
	_ = e.Bind(lblCDDCheckWaitNextTrack)
	_ = e.CmpI(m68k.SizeB, 6, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BccS(m68k.CondEQ, lblCDDWaitNextTrack)
	_ = e.CmpI(m68k.SizeB, 7, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BccS(m68k.CondNE, lblCDDSkipTOC)

	_ = e.Bind(lblCDDWaitNextTrack)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubAudioEnd))
	_ = e.SubQ(m68k.SizeB, 1, m68k.AbsL(scdBIOSSubCDDReqTrack))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubAudioStart), m68k.Dn(m68k.D0))

	// Dispatch play (State 2/6) vs seek (State 4/7) from D0.L start MSF.
	_ = e.Bind(lblCDDDispatchAudio)
	_ = e.CmpI(m68k.SizeB, 4, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BccS(m68k.CondEQ, lblCDDStartAudioSeek)
	_ = e.CmpI(m68k.SizeB, 7, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BccS(m68k.CondEQ, lblCDDStartAudioSeek)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubAudioActive))
	_ = e.Move(m68k.SizeB, m68k.Imm(3), m68k.AbsL(scdBIOSSubCDDState)) // audio
	_ = e.BsrW(b.lblQueuePlayMSF)
	_ = e.BraS(lblCDDSkipTOC)

	_ = e.Bind(lblCDDStartAudioSeek)
	_ = e.Move(m68k.SizeB, m68k.Imm(5), m68k.AbsL(scdBIOSSubCDDState)) // paused
	_ = e.BsrW(b.lblQueueSeekMSF)
	_ = e.Bind(lblCDDSkipTOC)

	// Monitor active Red Book CD-DA track playback (CDDState == 3):
	// restart cleanly on track end when scdBIOSSubCDDAudioLp == scdAudioModeSingleLoop (MSCPLAYR),
	// or stop cleanly when non-looping (MSCPLAY / MSCPLAY1).
	lblCDDAudioDone := e.NewLabel()
	lblCDDAudioCheckEnd := e.NewLabel()
	lblCDDAudioAtEnd := e.NewLabel()
	lblCDDAudioNotPlaying := e.NewLabel()
	lblCDDAudioTrackEnd := e.NewLabel()
	lblCDDAudioStop := e.NewLabel()
	_ = e.CmpI(m68k.SizeB, 3, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BccW(m68k.CondNE, lblCDDAudioDone)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.BccW(m68k.CondNE, lblCDDAudioDone)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+0), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeB, 1, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, lblCDDAudioNotPlaying)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubAudioEnd), m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondNE, lblCDDAudioCheckEnd)
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubAudioActive))
	_ = e.BraW(lblCDDAudioDone)

	// AudioEnd != 0: latch AudioActive only after RS1==0 reports AbsTime < AudioEnd,
	// and fire TrackEnd only once AudioActive is set (ignores stale pipelined AbsTime).
	_ = e.Bind(lblCDDAudioCheckEnd)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+1)) // RS1 == 0 (AbsTime)
	_ = e.BccW(m68k.CondNE, lblCDDAudioDone)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubAbsTime), m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeL, 0xFFFFFF00, m68k.Dn(m68k.D0))
	_ = e.Cmp(m68k.SizeL, m68k.Dn(m68k.D1), m68k.D0)
	_ = e.BccS(m68k.CondHS, lblCDDAudioAtEnd)
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubAudioActive))
	_ = e.BraW(lblCDDAudioDone)

	_ = e.Bind(lblCDDAudioAtEnd)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubAudioActive))
	_ = e.BccW(m68k.CondEQ, lblCDDAudioDone)
	_ = e.BraS(lblCDDAudioTrackEnd)

	_ = e.Bind(lblCDDAudioNotPlaying)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubAudioActive))
	_ = e.BccW(m68k.CondEQ, lblCDDAudioDone)
	_ = e.Tst(m68k.SizeB, m68k.Dn(m68k.D0)) // RS0 == 0 (Stopped)
	_ = e.BccS(m68k.CondEQ, lblCDDAudioTrackEnd)
	_ = e.CmpI(m68k.SizeB, 4, m68k.Dn(m68k.D0)) // RS0 == 4 (Paused)
	_ = e.BccS(m68k.CondEQ, lblCDDAudioTrackEnd)
	_ = e.CmpI(m68k.SizeB, 0x0C, m68k.Dn(m68k.D0)) // RS0 == 0x0C (CD_END: Lead-Out)
	_ = e.BccW(m68k.CondNE, lblCDDAudioDone)

	_ = e.Bind(lblCDDAudioTrackEnd)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubAudioActive))
	_ = e.CmpI(m68k.SizeB, scdAudioModeSingleLoop, m68k.AbsL(scdBIOSSubCDDAudioLp))
	_ = e.BccS(m68k.CondNE, lblCDDAudioStop)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubAudioStart), m68k.Dn(m68k.D0))
	_ = e.BsrW(b.lblQueuePlayMSF)
	_ = e.BraW(lblCDDAudioDone)

	_ = e.Bind(lblCDDAudioStop)
	emitClearAudioTrackState(e)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x01), m68k.AbsL(scdBIOSSubCDDCmd+0)) // STOP
	for i := 1; i <= 8; i++ {
		_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+uint32(i)))
	}
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.Bind(lblCDDAudioDone)

	// If idle (CDDPending==0 && CDDState==0) and TOCScanNext!=0, advance background TOC scan
	// (query REQUEST(5, track) for each track 1..lastTrack, then REQUEST(3) for lead-out).
	lblCDDNoTOCScan := e.NewLabel()
	lblCDDScanLeadOut := e.NewLabel()
	lblCDDScanMore := e.NewLabel()
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.BccW(m68k.CondNE, lblCDDNoTOCScan)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BccW(m68k.CondNE, lblCDDNoTOCScan)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCScanNext), m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCDDNoTOCScan)
	_ = e.CmpI(m68k.SizeB, 0xFF, m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondEQ, lblCDDScanLeadOut)
	// Query track start time REQUEST(5, track_bcd).
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.Dn(m68k.D2))
	_ = e.AddQ(m68k.SizeB, 1, m68k.Dn(m68k.D2))
	_ = e.Cmp(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCLast), m68k.D2)
	_ = e.BccS(m68k.CondLS, lblCDDScanMore)
	_ = e.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.Dn(m68k.D2)) // next: query lead-out
	_ = e.Bind(lblCDDScanMore)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D2), m68k.AbsL(scdBIOSSubTOCScanNext))
	_ = e.BsrW(b.lblQueueTrackReq)
	_ = e.BraS(lblCDDNoTOCScan)
	_ = e.Bind(lblCDDScanLeadOut)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCScanNext))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x02), m68k.AbsL(scdBIOSSubCDDCmd+0)) // REQUEST
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+1))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+2))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x03), m68k.AbsL(scdBIOSSubCDDCmd+3)) // Lead-out time
	for i := 4; i <= 8; i++ {
		_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+uint32(i)))
	}
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.Bind(lblCDDNoTOCScan)

	// Send queued command or NOP (0..0, 0x0F).
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.BccS(m68k.CondEQ, lblCDDSendNOP)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDPending))

	// Compute checksum: CMD9 = (~sum(CMD0..8)) & 0x0F.
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubCDDCmd), m68k.A0)
	_ = e.MoveQ(0, m68k.D1)
	_ = e.MoveQ(8, m68k.D0)
	_ = e.Bind(lblCDDCksumLoop)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Dn(m68k.D2))
	_ = e.AndI(m68k.SizeB, 0x0F, m68k.Dn(m68k.D2))
	_ = e.Add(m68k.SizeB, m68k.Dn(m68k.D2), m68k.Dn(m68k.D1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblCDDCksumLoop)
	_ = e.Not(m68k.SizeB, m68k.Dn(m68k.D1))
	_ = e.AndI(m68k.SizeB, 0x0F, m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.Ind(m68k.A0))

	// Transmit CMD0..CMD9 as five 16-bit words to $FF8042..$FF804A (word write to $FF804A commits command).
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubCDDCmd), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubCDDCmd0), m68k.A1)
	_ = e.MoveQ(4, m68k.D0)
	_ = e.Bind(lblCDDSendLoop)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Dn(m68k.D1))
	_ = e.AndI(m68k.SizeW, 0x000F, m68k.Dn(m68k.D1))
	_ = e.LslImm(m68k.SizeW, 8, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Dn(m68k.D2))
	_ = e.AndI(m68k.SizeW, 0x000F, m68k.Dn(m68k.D2))
	_ = e.Or(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblCDDSendLoop)
	_ = e.BraS(lblCDDDone)

	_ = e.Bind(lblCDDSendNOP)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubCDDCmd0), m68k.A1)
	_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
	_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
	_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
	_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x000F), m68k.Ind(m68k.A1))

	_ = e.Bind(lblCDDDone)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1|m68k.MaskD2|m68k.MaskA0|m68k.MaskA1)
	_ = e.Rte()

	// --- Level 5 CDC ISR: decode LC89510 sector header + PT into 4-entry FIFO ---
	_ = e.Bind(b.lblSubCDCISR)
	lblCDCDone := e.NewLabel()
	lblCDCCheckMiss := e.NewLabel()
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1|m68k.MaskD2|m68k.MaskD3|m68k.MaskA0, m68k.PreDec(m68k.SP))
	_ = e.AddQ(m68k.SizeL, 1, m68k.AbsL(scdBIOSSubCDCTicks))

	// Check IFSTAT (reg 1) bit 5 (/DECI == 0 means decoder interrupt pending).
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDCRS0))
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCRS1), m68k.Dn(m68k.D0))
	_ = e.BtstImm(5, m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondNE, lblCDCDone)

	// Read HEAD0..HEAD3 (regs 4..7) into D1.L, then PTL/PTH (regs 8..9) into D2.W.
	_ = e.Move(m68k.SizeB, m68k.Imm(4), m68k.AbsL(scdBIOSSubCDCRS0))
	_ = e.MoveQ(0, m68k.D1)
	for i := 0; i < 4; i++ {
		if i > 0 {
			_ = e.LslImm(m68k.SizeL, 8, m68k.D1)
		}
		_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCRS1), m68k.Dn(m68k.D0))
		_ = e.Or(m68k.SizeB, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	}
	// Auto-incremented to reg 8 (PTL) and reg 9 (PTH).
	_ = e.MoveQ(0, m68k.D2)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCRS1), m68k.Dn(m68k.D2)) // PTL
	_ = e.MoveQ(0, m68k.D3)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCRS1), m68k.Dn(m68k.D3)) // PTH
	_ = e.AndI(m68k.SizeW, 0x003F, m68k.Dn(m68k.D3))
	_ = e.LslImm(m68k.SizeW, 8, m68k.D3)
	_ = e.Or(m68k.SizeW, m68k.Dn(m68k.D3), m68k.Dn(m68k.D2))

	// Acknowledge DECI by reading STAT3 (reg 15).
	_ = e.Move(m68k.SizeB, m68k.Imm(15), m68k.AbsL(scdBIOSSubCDCRS0))
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCRS1))

	// If actively reading and FIFO has space (< 4 entries), match HEAD0..2 against target MSF.
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCReading))
	_ = e.BccW(m68k.CondEQ, lblCDCDone)
	_ = e.CmpI(m68k.SizeB, 4, m68k.AbsL(scdBIOSSubCDCFIFOCnt))
	_ = e.BccW(m68k.CondHS, lblCDCDone)

	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeL, 0xFFFFFF00, m68k.Dn(m68k.D0))
	_ = e.Cmp(m68k.SizeL, m68k.AbsL(scdBIOSSubCDCTargMSF), m68k.D0)
	_ = e.BccS(m68k.CondNE, lblCDCCheckMiss)

	// Exact target sector decoded! Push (HEAD, PT) into FIFO[tail] and advance target LBA/MSF.
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOTail), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.Dn(m68k.D3))
	_ = e.AddQ(m68k.SizeB, 1, m68k.Dn(m68k.D3))
	_ = e.AndI(m68k.SizeB, 3, m68k.Dn(m68k.D3))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D3), m68k.AbsL(scdBIOSSubCDCFIFOTail))
	_ = e.LslImm(m68k.SizeW, 3, m68k.D0) // slot * 8
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubCDCFIFOBuf), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D0), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Disp(0, m68k.A0)) // hdr.L
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Disp(4, m68k.A0)) // pt.W
	_ = e.AddQ(m68k.SizeB, 1, m68k.AbsL(scdBIOSSubCDCFIFOCnt))
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDCSecReady))
	// Advance target LBA/MSF for the next consecutive sector in the 16 KB CDC buffer.
	_ = e.AddQ(m68k.SizeL, 1, m68k.AbsL(scdBIOSSubCDCTargLBA))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubCDCTargLBA), m68k.Dn(m68k.D0))
	_ = e.BsrW(b.lblLbaToBCD)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubCDCTargMSF))
	_ = e.BraS(lblCDCDone)

	// If decoded sector passed target MSF (D0 > targetMSF), re-seek to target MSF.
	_ = e.Bind(lblCDCCheckMiss)
	_ = e.BccS(m68k.CondLS, lblCDCDone)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubCDCTargMSF), m68k.Dn(m68k.D0))
	_ = e.BsrW(b.lblQueuePlayMSF)

	_ = e.Bind(lblCDCDone)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1|m68k.MaskD2|m68k.MaskD3|m68k.MaskA0)
	_ = e.Rte()

	// --- Helper: lbaToBCDMSF(D0.L = LBA) -> D0.L = (M_bcd<<24)|(S_bcd<<16)|(F_bcd<<8) ---
	_ = e.Bind(b.lblLbaToBCD)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD1|m68k.MaskD2|m68k.MaskD3, m68k.PreDec(m68k.SP))
	_ = e.AddI(m68k.SizeL, 150, m68k.Dn(m68k.D0)) // +2s CD lead-in
	_ = e.DivU(m68k.Imm(75), m68k.D0)             // D0.W = totalSec, high word = F (0..74)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = e.Swap(m68k.D1)
	_ = e.AndI(m68k.SizeL, 0xFFFF, m68k.Dn(m68k.D1)) // D1.L = F
	_ = e.AndI(m68k.SizeL, 0xFFFF, m68k.Dn(m68k.D0)) // D0.L = totalSec
	_ = e.DivU(m68k.Imm(60), m68k.D0)                // D0.W = M, high word = S (0..59)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Dn(m68k.D2))
	_ = e.Swap(m68k.D2)
	_ = e.AndI(m68k.SizeL, 0xFFFF, m68k.Dn(m68k.D2)) // D2.L = S
	_ = e.AndI(m68k.SizeL, 0xFFFF, m68k.Dn(m68k.D0)) // D0.L = M

	// Convert M (D0), S (D2), F (D1) to BCD bytes and pack into D0.L.
	emitBinToBCDByte(e, m68k.D0, m68k.D3) // D0.B = M_bcd
	emitBinToBCDByte(e, m68k.D2, m68k.D3) // D2.B = S_bcd
	emitBinToBCDByte(e, m68k.D1, m68k.D3) // D1.B = F_bcd

	_ = e.LslImm(m68k.SizeL, 8, m68k.D0)
	_ = e.Or(m68k.SizeB, m68k.Dn(m68k.D2), m68k.Dn(m68k.D0))
	_ = e.LslImm(m68k.SizeL, 8, m68k.D0)
	_ = e.Or(m68k.SizeB, m68k.Dn(m68k.D1), m68k.Dn(m68k.D0))
	_ = e.LslImm(m68k.SizeL, 8, m68k.D0)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD1|m68k.MaskD2|m68k.MaskD3)
	_ = e.Rts()

	// --- Helpers: queueCDDPlayMSF / queueCDDSeekMSF(D0.L = (M_bcd<<24)|(S_bcd<<16)|(F_bcd<<8)) ---
	// Caller must hold interrupts masked or be inside ISR.
	_ = e.Bind(b.lblQueuePlayMSF)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.PreDec(m68k.SP))
	_ = e.MoveQ(0x03, m68k.D1) // PLAY
	_ = e.BraS(b.lblQueueCDDMSFCmd)

	_ = e.Bind(b.lblQueueSeekMSF)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.PreDec(m68k.SP))
	_ = e.MoveQ(0x04, m68k.D1) // SEEK

	_ = e.Bind(b.lblQueueCDDMSFCmd)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDDCmd+0))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+1))
	// Unpack 6 nibbles from D0 bits 31..8 into CMD2..CMD7.
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = e.RolImm(m68k.SizeL, 4, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDDCmd+2))
	_ = e.RolImm(m68k.SizeL, 4, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDDCmd+3))
	_ = e.RolImm(m68k.SizeL, 4, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDDCmd+4))
	_ = e.RolImm(m68k.SizeL, 4, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDDCmd+5))
	_ = e.RolImm(m68k.SizeL, 4, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDDCmd+6))
	_ = e.RolImm(m68k.SizeL, 4, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDDCmd+7))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+8))
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D1))
	_ = e.Rts()

	// --- Helper: queueCDDTrackReq(D0.B = 1-based binary track#) ---
	// Records scdBIOSSubCDDReqTrack, encodes REQUEST(5, track_bcd) into CDDCmd, and sets CDDPending=1.
	// Caller must hold interrupts masked or be inside ISR.
	_ = e.Bind(b.lblQueueTrackReq)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1, m68k.PreDec(m68k.SP))
	_ = e.AndI(m68k.SizeL, 0xFF, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubCDDReqTrack))
	emitBinToBCDByte(e, m68k.D0, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x02), m68k.AbsL(scdBIOSSubCDDCmd+0)) // REQUEST
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+1))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+2))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x05), m68k.AbsL(scdBIOSSubCDDCmd+3)) // Track start time
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = e.LsrImm(m68k.SizeB, 4, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDDCmd+4))
	_ = e.AndI(m68k.SizeB, 0x0F, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubCDDCmd+5))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+6))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+7))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+8))
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1)
	_ = e.Rts()

	// --- Helper: initDefaultTOC ---
	// Initializes default TOC table (track 1 at 00:02:00 data $FF) if not yet populated,
	// and queues CDD REQUEST(4) to query real first/last track from disc.
	_ = e.Bind(b.lblInitDefaultTOC)
	lblInitTOCSkipDef := e.NewLabel()
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCValid))
	_ = e.BccS(m68k.CondNE, lblInitTOCSkipDef)
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubTOCFirst))
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubTOCLast))
	_ = e.Move(m68k.SizeL, m68k.Imm(0x01010000), m68k.AbsL(scdBIOSSubTOCTable+0))
	_ = e.Move(m68k.SizeL, m68k.Imm(0x000200FF), m68k.AbsL(scdBIOSSubTOCTable+4)) // Track 1: 00:02:00 data
	_ = e.Bind(lblInitTOCSkipDef)
	// Queue CDD REQUEST(4) (first/last track TOC report).
	_ = e.Move(m68k.SizeB, m68k.Imm(0x02), m68k.AbsL(scdBIOSSubCDDCmd+0)) // REQUEST
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+1))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+2))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x04), m68k.AbsL(scdBIOSSubCDDCmd+3)) // TOC first/last track
	for i := 4; i <= 8; i++ {
		_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+uint32(i)))
	}
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.Rts()
}

// emitSystemCalls emits _SETJMPTBL ($5F0A), _WAITVSYNC ($5F10), and _CDBIOSBOOT ($5F28).
func (b *subBIOSBuilder) emitSystemCalls() {
	e := b.e

	// --- _SETJMPTBL ($005F0A): install user jump table from A0 (updates SP_INT2 handler) ---
	_ = e.Bind(b.lblSetJmpTbl)
	lblSetJmpClear := e.NewLabel()
	lblSetJmpDone := e.NewLabel()
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskA1, m68k.PreDec(m68k.SP))
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A0), m68k.AbsL(scdBIOSSubUserTbl))
	_ = e.Move(m68k.SizeW, m68k.Disp(4, m68k.A0), m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblSetJmpClear)
	_ = e.ExtL(m68k.D0)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A0), m68k.A1)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D0), m68k.A1)
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A1), m68k.AbsL(scdBIOSSubSPInt2Addr))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.AbsL(scdSubUserCall2))
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A1), m68k.AbsL(scdSubUserCall2+2))
	_ = e.BraS(lblSetJmpDone)
	_ = e.Bind(lblSetJmpClear)
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdBIOSSubSPInt2Addr))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4E75), m68k.AbsL(scdSubUserCall2))
	_ = e.Bind(lblSetJmpDone)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskA1)
	_ = e.Rts()

	// --- _WAITVSYNC ($005F10): wait for next Level 2 INT2 from Main-CPU ---
	_ = e.Bind(b.lblWaitVSync)
	lblWaitVSyncLoop := e.NewLabel()
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.PreDec(m68k.SP))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubInt2Ticks), m68k.Dn(m68k.D0))
	_ = e.Bind(lblWaitVSyncLoop)
	_ = e.Cmp(m68k.SizeL, m68k.AbsL(scdBIOSSubInt2Ticks), m68k.D0)
	_ = e.BccS(m68k.CondEQ, lblWaitVSyncLoop)
	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D0))
	_ = e.Rts()

	// --- _CDBOOT ($005F1C): clean ready stub (CBTCHKSTAT returns 6 = game disc) ---
	_ = e.Bind(b.lblCDBootStub)
	lblCDBootDone := e.NewLabel()
	_ = e.CmpI(m68k.SizeW, 5, m68k.Dn(m68k.D0)) // CBTCHKSTAT
	_ = e.BccS(m68k.CondNE, lblCDBootDone)
	_ = e.MoveQ(6, m68k.D0) // 6 = game disc
	_ = e.Bind(lblCDBootDone)
	_ = e.AndICCR(0xFE)
	_ = e.Rts()

	// --- _CDBIOSBOOT ($005F28): re-initialize CDD/CDC hardware state ---
	_ = e.Bind(b.lblCDBIOSBoot)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x04), m68k.AbsL(scdBIOSSubCDDCtrl))
	emitCDCRegWrite(e, 1, 0x20)  // IFCTRL: DECIEN=1
	emitCDCRegWrite(e, 10, 0x84) // CTRL0: DECEN=1, WRRQ=1
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCReading))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCSecReady))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOHead))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOTail))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOCnt))
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BsrW(b.lblInitDefaultTOC)
	_ = e.AndICCR(0xFE)
	_ = e.Rts()
}

// emitIntro1MHelpers emits the 12.5 MHz Sub-68K 1M/1M bank-switched 512-color
// intro renderer ($B8 init/cache/mirror + $B9 async per-frame aurora shimmer &
// diagonal prismatic chrome light sweep).
func (b *subBIOSBuilder) emitIntro1MHelpers() {
	e := b.e

	lblBuildLUT := e.NewLabel()
	lblFillBank := e.NewLabel()
	lblApplyAuroraRow := e.NewLabel()
	lblSweepPass := e.NewLabel()

	// --- $B8 handler: lblIntro1MStart ---
	// COMCMD1 == 0: switch Word RAM to 1M/1M mode (MODE=1, PM=00, RET=0).
	// COMCMD1 != 0: cache 64*activeWords tagged base frame from Bank 0 into PRG-RAM,
	//               precompute RGB333 LUTs + dx->2*lx map, and fill both 1M banks.
	//               COMCMD2=strideWords, COMCMD3=visOffWords, COMCMD4=backdropWord, COMCMD5=activeWords.
	_ = e.Bind(b.lblIntro1MStart)
	const startSaveMask = m68k.MaskD0 | m68k.MaskD1 | m68k.MaskD2 | m68k.MaskD3 |
		m68k.MaskD4 | m68k.MaskD5 | m68k.MaskD6 |
		m68k.MaskA0 | m68k.MaskA1 | m68k.MaskA2 | m68k.MaskA3 | m68k.MaskA4 | m68k.MaskA5
	_ = e.MoveMToMem(m68k.SizeL, startSaveMask, m68k.PreDec(m68k.SP))

	lblStartPhase1 := e.NewLabel()
	lblStartDone := e.NewLabel()
	lblWait1M0 := e.NewLabel()

	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+2))
	_ = e.BccS(m68k.CondNE, lblStartPhase1)
	// Phase 0: enter 1M/1M mode (MODE=1, PM=00, RET=0 -> Bank0->Main $200000, Bank1->Sub $0C0000).
	_ = e.Move(m68k.SizeB, m68k.Imm(0x04), m68k.AbsL(scdSubMemModeByte))
	_ = e.Bind(lblWait1M0)
	_ = e.BtstImm(2, m68k.AbsL(scdSubMemModeByte))
	_ = e.BccS(m68k.CondEQ, lblWait1M0)
	_ = e.BraW(lblStartDone)

	// Phase 1: cache master frame, precompute LUTs, and populate both 1M banks.
	_ = e.Bind(lblStartPhase1)
	lblAlready1M := e.NewLabel()
	lblWait1M1 := e.NewLabel()
	_ = e.BtstImm(2, m68k.AbsL(scdSubMemModeByte))
	_ = e.BccS(m68k.CondNE, lblAlready1M)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x04), m68k.AbsL(scdSubMemModeByte))
	_ = e.Bind(lblWait1M1)
	_ = e.BtstImm(2, m68k.AbsL(scdSubMemModeByte))
	_ = e.BccS(m68k.CondEQ, lblWait1M1)
	_ = e.Bind(lblAlready1M)

	// Load and sanitize COMCMD2..5 (strideWords, visOffWords, backdropWord, activeWords).
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+4), m68k.Dn(m68k.D0))  // strideWords
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+6), m68k.Dn(m68k.D1))  // visOffWords
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+8), m68k.Dn(m68k.D2))  // backdropWord
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+10), m68k.Dn(m68k.D3)) // activeWords
	lblActiveOK := e.NewLabel()
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondNE, lblActiveOK)
	_ = e.Move(m68k.SizeW, m68k.Imm(155), m68k.Dn(m68k.D3))
	_ = e.Bind(lblActiveOK)
	lblStrideOK := e.NewLabel()
	_ = e.Cmp(m68k.SizeW, m68k.Dn(m68k.D3), m68k.D0)
	_ = e.BccS(m68k.CondHS, lblStrideOK)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D3), m68k.Dn(m68k.D0))
	_ = e.Bind(lblStrideOK)

	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSIntroStrideW))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSIntroVisOffW))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.AbsL(scdBIOSIntroBackdrop))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D3), m68k.AbsL(scdBIOSIntroActiveW))
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSIntroStrideB))
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D1), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSIntroVisOffB))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D3), m68k.Dn(m68k.D4))
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D4), m68k.Dn(m68k.D4))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D4), m68k.AbsL(scdBIOSIntroRowBytes))

	// Flip RET so Bank 0 (holding Main's unpacked 64*activeWords tagged base) maps to Sub $0C0000.
	_ = e.BchgImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.Nop()
	_ = e.Nop()

	// Copy 64 * activeWords words from $0C0000 -> scdBIOSIntroMaster ($010100).
	lblCopyMaster := e.NewLabel()
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubWordRAM1MBase), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroMaster), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D3), m68k.Dn(m68k.D0))
	_ = e.LslImm(m68k.SizeW, 6, m68k.D0) // 64 * activeWords
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.Bind(lblCopyMaster)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblCopyMaster)

	// Build 6 precomputed O(1) RGB333 LUTs in Sub PRG-RAM.
	for _, lut := range []struct {
		addr       uint32
		dr, dg, db int8
	}{
		{scdBIOSIntroLUTCyan, 1, 7, 7},
		{scdBIOSIntroLUTRose, 7, 2, 1},
		{scdBIOSIntroLUTSoft, 1, 1, 1},
		{scdBIOSIntroLUTAurCool, 0, 1, 1},
		{scdBIOSIntroLUTAurPeak, 1, 1, 1},
		{scdBIOSIntroLUTAurWarm, 1, 0, 1},
	} {
		_ = e.MoveA(m68k.SizeL, m68k.Imm(lut.addr), m68k.A1)
		_ = e.MoveQ(lut.dr, m68k.D4)
		_ = e.MoveQ(lut.dg, m68k.D5)
		_ = e.MoveQ(lut.db, m68k.D6)
		_ = e.BsrW(lblBuildLUT)
	}

	// Build LUT_LX_TO_DX ($01E000, 161 bytes): maps logical X (0..160) -> compacted active column dx.
	// For any half-open logical range [lxA, lxB), compacted DMA columns are exactly [LUT[lxA], LUT[lxB]).
	lblLxLoop := e.NewLabel()
	lblLxInc := e.NewLabel()
	lblLxNext := e.NewLabel()
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroLUTLxToDx), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSIntroActiveW), m68k.Dn(m68k.D3))
	_ = e.MoveQ(0, m68k.D0) // lx = 0..160
	_ = e.MoveQ(0, m68k.D2) // curDx = 0..activeW
	_ = e.Bind(lblLxLoop)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D2), m68k.PostInc(m68k.A1))
	_ = e.CmpI(m68k.SizeW, 160, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondHS, lblLxNext)
	_ = e.CmpI(m68k.SizeW, 155, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondNE, lblLxInc)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = e.AndI(m68k.SizeW, 31, m68k.Dn(m68k.D1))
	_ = e.CmpI(m68k.SizeW, 25, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondEQ, lblLxNext)
	_ = e.Bind(lblLxInc)
	_ = e.AddQ(m68k.SizeW, 1, m68k.Dn(m68k.D2))
	_ = e.Bind(lblLxNext)
	_ = e.AddQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeW, 161, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondLO, lblLxLoop)

	// Build 3 pre-clamped 384-byte band lookup tables (lx in [-128..+255] -> LUT_LX_TO_DX[clamp(lx, xMin, xMax)])
	// so every sweep bound is a single 12-cycle MOVE.B disp(A3), D1 with zero clamping branches.
	lblBuildBandTbl := e.NewLabel()
	lblAfterBandHelper := e.NewLabel()
	for _, band := range []struct {
		addr   uint32
		x0, x1 uint16
	}{
		{scdBIOSIntroBandCat, 60, 100},
		{scdBIOSIntroBandWord, 18, 142},
		{scdBIOSIntroBandAccent, 24, 136},
	} {
		_ = e.MoveA(m68k.SizeL, m68k.Imm(band.addr), m68k.A1)
		_ = e.Move(m68k.SizeW, m68k.Imm(uint32(band.x0)), m68k.Dn(m68k.D4))
		_ = e.Move(m68k.SizeW, m68k.Imm(uint32(band.x1)), m68k.Dn(m68k.D5))
		_ = e.BsrS(lblBuildBandTbl)
	}
	_ = e.BraS(lblAfterBandHelper)

	// Local helper: fill 384 bytes at (A1)+ for lx = -128..+255 clamped to [D4.W, D5.W].
	_ = e.Bind(lblBuildBandTbl)
	lblBTLoop := e.NewLabel()
	lblBTLoOK := e.NewLabel()
	lblBTHiOK := e.NewLabel()
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroLUTLxToDx), m68k.A0)
	_ = e.Move(m68k.SizeW, m68k.Imm(0xFF80), m68k.Dn(m68k.D0)) // -128 signed
	_ = e.Bind(lblBTLoop)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = e.Cmp(m68k.SizeW, m68k.Dn(m68k.D4), m68k.D1)
	_ = e.BccS(m68k.CondGE, lblBTLoOK)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D4), m68k.Dn(m68k.D1))
	_ = e.Bind(lblBTLoOK)
	_ = e.Cmp(m68k.SizeW, m68k.Dn(m68k.D5), m68k.D1)
	_ = e.BccS(m68k.CondLE, lblBTHiOK)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D1))
	_ = e.Bind(lblBTHiOK)
	_ = e.Move(m68k.SizeB, m68k.IdxD(0, m68k.A0, m68k.D1, m68k.IndexW), m68k.PostInc(m68k.A1))
	_ = e.AddQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeW, 256, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondLT, lblBTLoop)
	_ = e.Rts()

	_ = e.Bind(lblAfterBandHelper)

	// Fill Bank 0 (currently mapped to Sub $0C0000), flip RET back so Main owns Bank 0,
	// then fill Bank 1 (now mapped to Sub $0C0000) identically.
	_ = e.BsrW(lblFillBank)
	_ = e.BchgImm(0, m68k.AbsL(scdSubMemModeByte))
	_ = e.Nop()
	_ = e.Nop()
	_ = e.BsrW(lblFillBank)

	// Initialize per-bank sweep & aurora state.
	_ = e.Move(m68k.SizeW, m68k.Imm(0xFC18), m68k.AbsL(scdBIOSIntroPrevSweep0)) // -1000
	_ = e.Move(m68k.SizeW, m68k.Imm(0xFC18), m68k.AbsL(scdBIOSIntroPrevSweep1)) // -1000
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdBIOSIntroPrevWave0))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdBIOSIntroPrevWave1))
	_ = e.Move(m68k.SizeW, m68k.Imm(1), m68k.AbsL(scdBIOSIntroInitFlag))

	_ = e.Bind(lblStartDone)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), startSaveMask)
	_ = e.Rts()

	// --- Helper: lblBuildLUT(A1=dstBase, D4.W=dR, D5.W=dG, D6.W=dB) ---
	// Populates all 512 valid RGB333 offsets (0x0000..0x0EEE, step 2) in dstBase.
	_ = e.Bind(lblBuildLUT)
	const lutSaveMask = m68k.MaskD0 | m68k.MaskD1 | m68k.MaskD2 | m68k.MaskD3 | m68k.MaskD7 |
		m68k.MaskA2 | m68k.MaskA3 | m68k.MaskA4 | m68k.MaskA5
	_ = e.MoveMToMem(m68k.SizeL, lutSaveMask, m68k.PreDec(m68k.SP))
	lblLutBLoop := e.NewLabel()
	lblLutBClamp := e.NewLabel()
	lblLutGLoop := e.NewLabel()
	lblLutGClamp := e.NewLabel()
	lblLutRLoop := e.NewLabel()
	lblLutRClamp := e.NewLabel()

	_ = e.MoveQ(0, m68k.D2) // b = 0..7
	_ = e.Bind(lblLutBLoop)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D3))
	_ = e.LslImm(m68k.SizeW, 8, m68k.D3)
	_ = e.LslImm(m68k.SizeW, 1, m68k.D3) // b << 9
	_ = e.MoveA(m68k.SizeW, m68k.Dn(m68k.D3), m68k.A3)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D3))
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D6), m68k.Dn(m68k.D3))
	_ = e.CmpI(m68k.SizeW, 7, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondLE, lblLutBClamp)
	_ = e.MoveQ(7, m68k.D3)
	_ = e.Bind(lblLutBClamp)
	_ = e.LslImm(m68k.SizeW, 8, m68k.D3)
	_ = e.LslImm(m68k.SizeW, 1, m68k.D3) // nb << 9
	_ = e.MoveA(m68k.SizeW, m68k.Dn(m68k.D3), m68k.A2)

	_ = e.MoveQ(0, m68k.D1) // g = 0..7
	_ = e.Bind(lblLutGLoop)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.Dn(m68k.D3))
	_ = e.LslImm(m68k.SizeW, 5, m68k.D3)
	_ = e.Add(m68k.SizeW, m68k.An(m68k.A3), m68k.Dn(m68k.D3))
	_ = e.MoveA(m68k.SizeW, m68k.Dn(m68k.D3), m68k.A5) // (b<<9)|(g<<5)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.Dn(m68k.D3))
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D3))
	_ = e.CmpI(m68k.SizeW, 7, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondLE, lblLutGClamp)
	_ = e.MoveQ(7, m68k.D3)
	_ = e.Bind(lblLutGClamp)
	_ = e.LslImm(m68k.SizeW, 5, m68k.D3)
	_ = e.Add(m68k.SizeW, m68k.An(m68k.A2), m68k.Dn(m68k.D3))
	_ = e.MoveA(m68k.SizeW, m68k.Dn(m68k.D3), m68k.A4) // (nb<<9)|(ng<<5)

	_ = e.MoveQ(0, m68k.D0) // r = 0..7
	_ = e.Bind(lblLutRLoop)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D7))
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D7), m68k.Dn(m68k.D7))
	_ = e.Add(m68k.SizeW, m68k.An(m68k.A5), m68k.Dn(m68k.D7)) // idx = (b<<9)|(g<<5)|(r<<1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D3))
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D4), m68k.Dn(m68k.D3))
	_ = e.CmpI(m68k.SizeW, 7, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondLE, lblLutRClamp)
	_ = e.MoveQ(7, m68k.D3)
	_ = e.Bind(lblLutRClamp)
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D3), m68k.Dn(m68k.D3))
	_ = e.Add(m68k.SizeW, m68k.An(m68k.A4), m68k.Dn(m68k.D3)) // val = (nb<<9)|(ng<<5)|(nr<<1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D3), m68k.IdxD(0, m68k.A1, m68k.D7, m68k.IndexW))

	_ = e.AddQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeW, 8, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondLO, lblLutRLoop)
	_ = e.AddQ(m68k.SizeW, 1, m68k.Dn(m68k.D1))
	_ = e.CmpI(m68k.SizeW, 8, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondLO, lblLutGLoop)
	_ = e.AddQ(m68k.SizeW, 1, m68k.Dn(m68k.D2))
	_ = e.CmpI(m68k.SizeW, 8, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondLO, lblLutBLoop)

	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), lutSaveMask)
	_ = e.Rts()

	// --- Helper: lblFillBank ---
	// Renders all 128 HBlank-padded scanlines into current Sub 1M bank ($0C0000)
	// with clean 0x0EEE RGB333 words and initial waveY=0 aurora curtain shimmer.
	_ = e.Bind(lblFillBank)
	const fillSaveMask = m68k.MaskD0 | m68k.MaskD1 | m68k.MaskD2 | m68k.MaskD4 |
		m68k.MaskD5 | m68k.MaskD6 | m68k.MaskD7 | m68k.MaskA0 | m68k.MaskA1 | m68k.MaskA2
	_ = e.MoveMToMem(m68k.SizeL, fillSaveMask, m68k.PreDec(m68k.SP))

	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubWordRAM1MBase), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSIntroVisOffW), m68k.Dn(m68k.D4))  // leading pad count
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSIntroBackdrop), m68k.Dn(m68k.D5)) // backdrop RGB333
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSIntroStrideW), m68k.Dn(m68k.D6))
	_ = e.Sub(m68k.SizeW, m68k.Dn(m68k.D4), m68k.Dn(m68k.D6))
	_ = e.Sub(m68k.SizeW, m68k.AbsL(scdBIOSIntroActiveW), m68k.Dn(m68k.D6)) // trailing pad count

	lblFillYLoop := e.NewLabel()
	lblFillLeadLoop := e.NewLabel()
	lblFillLeadDone := e.NewLabel()
	lblFillChkPeak := e.NewLabel()
	lblFillChkWarm := e.NewLabel()
	lblFillPlain := e.NewLabel()
	lblFillShimLoop := e.NewLabel()
	lblFillShimNotAur := e.NewLabel()
	lblFillPlainLoop := e.NewLabel()
	lblFillTrail := e.NewLabel()
	lblFillTrailLoop := e.NewLabel()
	lblFillTrailDone := e.NewLabel()

	_ = e.MoveQ(0, m68k.D7) // y = 0..127
	_ = e.Bind(lblFillYLoop)
	// Leading HBlank padding (visOffWords words).
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D4), m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondLE, lblFillLeadDone)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D1))
	_ = e.Bind(lblFillLeadLoop)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D1, lblFillLeadLoop)
	_ = e.Bind(lblFillLeadDone)

	// Master row pointer A0 = scdBIOSIntroMaster + (y >> 1) * rowBytes.
	_ = e.MoveQ(0, m68k.D2)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D7), m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeW, 1, m68k.D2)
	_ = e.MulU(m68k.AbsL(scdBIOSIntroRowBytes), m68k.D2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroMaster), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D2), m68k.A0)

	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSIntroActiveW), m68k.Dn(m68k.D1))
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D1))

	// Select initial waveY=0 aurora LUT (bit 14 == 1 aurora -> -0x4000-biased LUT bases).
	_ = e.CmpI(m68k.SizeW, 12, m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondHS, lblFillChkPeak)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroLUTAurCool-0x4000), m68k.A2)
	_ = e.BraS(lblFillShimLoop)
	_ = e.Bind(lblFillChkPeak)
	_ = e.CmpI(m68k.SizeW, 20, m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondHS, lblFillChkWarm)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroLUTAurPeak-0x4000), m68k.A2)
	_ = e.BraS(lblFillShimLoop)
	_ = e.Bind(lblFillChkWarm)
	_ = e.CmpI(m68k.SizeW, 32, m68k.Dn(m68k.D7))
	_ = e.BccS(m68k.CondHS, lblFillPlain)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroLUTAurWarm-0x4000), m68k.A2)

	_ = e.Bind(lblFillShimLoop)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.Dn(m68k.D0))
	_ = e.BtstImm(14, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblFillShimNotAur) // bit 14 clear -> emblem/outline/shadow
	_ = e.Move(m68k.SizeW, m68k.IdxD(0, m68k.A2, m68k.D0, m68k.IndexW), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D1, lblFillShimLoop)
	_ = e.BraS(lblFillTrail)
	_ = e.Bind(lblFillShimNotAur)
	_ = e.AndI(m68k.SizeW, 0x0EEE, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D1, lblFillShimLoop)
	_ = e.BraS(lblFillTrail)

	_ = e.Bind(lblFillPlain)
	_ = e.Bind(lblFillPlainLoop)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeW, 0x0EEE, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D1, lblFillPlainLoop)

	// Trailing HBlank padding.
	_ = e.Bind(lblFillTrail)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D6), m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondLE, lblFillTrailDone)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D1))
	_ = e.Bind(lblFillTrailLoop)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D1, lblFillTrailLoop)
	_ = e.Bind(lblFillTrailDone)

	_ = e.AddQ(m68k.SizeW, 1, m68k.Dn(m68k.D7))
	_ = e.CmpI(m68k.SizeW, 128, m68k.Dn(m68k.D7))
	_ = e.BccW(m68k.CondLO, lblFillYLoop)

	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), fillSaveMask)
	_ = e.Rts()

	// --- Helper: lblApplyAuroraRow(D0.W = y [0..127], A2 = lutBase+0x8000 or 0 for restore) ---
	// Updates ONLY aurora-tagged pixels (bit 15 == 1) on scanline y in Sub 1M bank ($0C0000).
	_ = e.Bind(lblApplyAuroraRow)
	const aurSaveMask = m68k.MaskD0 | m68k.MaskD1 | m68k.MaskD2 | m68k.MaskD3 | m68k.MaskA0 | m68k.MaskA1
	_ = e.MoveMToMem(m68k.SizeL, aurSaveMask, m68k.PreDec(m68k.SP))

	_ = e.MoveQ(0, m68k.D2)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeW, 1, m68k.D2)
	_ = e.MulU(m68k.AbsL(scdBIOSIntroRowBytes), m68k.D2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroMaster), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D2), m68k.A0)

	_ = e.MoveQ(0, m68k.D3)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D3))
	_ = e.MulU(m68k.AbsL(scdBIOSIntroStrideB), m68k.D3)
	_ = e.MoveQ(0, m68k.D2)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSIntroVisOffB), m68k.Dn(m68k.D2))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D2), m68k.Dn(m68k.D3))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdSubWordRAM1MBase), m68k.A1)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D3), m68k.A1)

	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSIntroActiveW), m68k.Dn(m68k.D1))
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D1))

	lblAurRestLoop := e.NewLabel()
	lblAurRestSkip := e.NewLabel()
	lblAurLutLoop := e.NewLabel()
	lblAurLutSkip := e.NewLabel()
	lblAurDone := e.NewLabel()

	_ = e.Move(m68k.SizeL, m68k.An(m68k.A2), m68k.Dn(m68k.D2))
	_ = e.Tst(m68k.SizeL, m68k.Dn(m68k.D2))
	_ = e.BccS(m68k.CondEQ, lblAurRestLoop)

	// Apply aurora LUT via direct positive word index (bit 14 == 1: 0x4000|rgb333 -> lutBase+rgb333).
	_ = e.Bind(lblAurLutLoop)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.Dn(m68k.D0))
	_ = e.BtstImm(14, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblAurLutSkip)
	_ = e.Move(m68k.SizeW, m68k.IdxD(0, m68k.A2, m68k.D0, m68k.IndexW), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D1, lblAurLutLoop)
	_ = e.BraS(lblAurDone)
	_ = e.Bind(lblAurLutSkip)
	_ = e.AddQ(m68k.SizeL, 2, m68k.An(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D1, lblAurLutLoop)
	_ = e.BraS(lblAurDone)

	// Restore aurora pixels back to clean base RGB333.
	_ = e.Bind(lblAurRestLoop)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.Dn(m68k.D0))
	_ = e.BtstImm(14, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblAurRestSkip)
	_ = e.AndI(m68k.SizeW, 0x0EEE, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D1, lblAurRestLoop)
	_ = e.BraS(lblAurDone)
	_ = e.Bind(lblAurRestSkip)
	_ = e.AddQ(m68k.SizeL, 2, m68k.An(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D1, lblAurRestLoop)

	_ = e.Bind(lblAurDone)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), aurSaveMask)
	_ = e.Rts()

	// --- Helper: lblSweepPass(D5.W = sweepPos [signed, even], D4.W = mode [0=full restore, 1=draw, 2=incRestore+draw]) ---
	// Paired-scanline (2-row) zero-branch span engine:
	//   - Processes 40 emblem row pairs (cat 22, CHIBITEN 16, accent 2) instead of 80 single rows.
	//   - Emblem tag is bit 15 (0x8000): MOVE.W (A0)+,D0 sets N flag for free (zero BTST!).
	//   - Pre-clamped band tables turn all 7 span bounds into single 12-cycle MOVE.B disp(A3), D1!
	//   - Writes both even (A1)+ and odd (A6)+ scanlines from one master read + one LUT lookup!
	_ = e.Bind(lblSweepPass)
	const swSaveMask = m68k.MaskD0 | m68k.MaskD1 | m68k.MaskD2 | m68k.MaskD3 |
		m68k.MaskD4 | m68k.MaskD5 | m68k.MaskD6 | m68k.MaskD7 |
		m68k.MaskA0 | m68k.MaskA1 | m68k.MaskA2 | m68k.MaskA3 | m68k.MaskA4 | m68k.MaskA5 | m68k.MaskA6
	_ = e.MoveMToMem(m68k.SizeL, swSaveMask, m68k.PreDec(m68k.SP))

	// Preload +0x8000-biased LUT bases so emblem word (0x8000|rgb333) indexes directly with zero masking.
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroLUTSoft+0x8000), m68k.A2)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroLUTCyan+0x8000), m68k.A4)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroLUTRose+0x8000), m68k.A5)

	lblSwBandBody := e.NewLabel()
	lblSwDone := e.NewLabel()

	// Helper to emit a tight emblem-only paired-row span loop for (endDx - curDx) columns:
	// A3 points at bandTable + 128 + h; disp is the constant half-column offset from h.
	// kind: 0=restore (&0x0EEE), 1=white (0x0EEE), 2=LUT in lutReg (A2/A4/A5).
	emitSpanDisp := func(disp int16, kind int, lutReg m68k.AReg) {
		lblLoop := e.NewLabel()
		lblSkip := e.NewLabel()
		lblEnd := e.NewLabel()
		_ = e.MoveQ(0, m68k.D1)
		_ = e.Move(m68k.SizeB, m68k.Disp(disp, m68k.A3), m68k.Dn(m68k.D1))
		_ = e.Sub(m68k.SizeW, m68k.Dn(m68k.D2), m68k.Dn(m68k.D1)) // count = endDx - curDx
		_ = e.BccS(m68k.CondLE, lblEnd)
		_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D1), m68k.Dn(m68k.D2)) // curDx = endDx
		_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D1))               // DBRA count
		_ = e.Bind(lblLoop)
		_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.Dn(m68k.D0))
		_ = e.BccS(m68k.CondPL, lblSkip) // bit 15 clear -> not a sweepable emblem pixel!
		switch kind {
		case 0:
			_ = e.AndI(m68k.SizeW, 0x0EEE, m68k.Dn(m68k.D0))
			_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.PostInc(m68k.A1))
			_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.PostInc(m68k.A6))
		case 1:
			_ = e.Move(m68k.SizeW, m68k.Imm(0x0EEE), m68k.PostInc(m68k.A1))
			_ = e.Move(m68k.SizeW, m68k.Imm(0x0EEE), m68k.PostInc(m68k.A6))
		case 2:
			_ = e.Move(m68k.SizeW, m68k.IdxD(0, lutReg, m68k.D0, m68k.IndexW), m68k.Dn(m68k.D0))
			_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.PostInc(m68k.A1))
			_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.PostInc(m68k.A6))
		}
		_ = e.DBcc(m68k.CondRA, m68k.D1, lblLoop)
		_ = e.BraS(lblEnd)
		_ = e.Bind(lblSkip)
		_ = e.AddQ(m68k.SizeL, 2, m68k.An(m68k.A1))
		_ = e.AddQ(m68k.SizeL, 2, m68k.An(m68k.A6))
		_ = e.DBcc(m68k.CondRA, m68k.D1, lblLoop)
		_ = e.Bind(lblEnd)
	}

	// Dispatch the 3 tight emblem bands (y0..y1 in steps of 2 scanlines):
	// Cat (10..53 = 22 pairs), CHIBITEN (64..95 = 16 pairs), Accent (102..105 = 2 pairs).
	for _, band := range []struct {
		y0, pairs uint16
		tblOrigin uint32
	}{
		{10, 22, scdBIOSIntroBandCat + 0x80},
		{64, 16, scdBIOSIntroBandWord + 0x80},
		{102, 2, scdBIOSIntroBandAccent + 0x80},
	} {
		_ = e.Move(m68k.SizeW, m68k.Imm(uint32(band.y0)), m68k.Dn(m68k.D7))
		_ = e.Move(m68k.SizeW, m68k.Imm(uint32(band.pairs-1)), m68k.Dn(m68k.D6))
		_ = e.MoveA(m68k.SizeL, m68k.Imm(band.tblOrigin), m68k.A3)
		_ = e.BsrW(lblSwBandBody)
	}
	_ = e.BraW(lblSwDone)

	// Shared band body: D7=y0 (even), D6=pairs-1, A3=bandTblOrigin (lx=0), D5=sweepPos (even), D4=mode (0,1,2).
	// Computes master/bank row bases ONCE per band (zero MULU inside the row loop!).
	_ = e.Bind(lblSwBandBody)
	lblSwRowLoop := e.NewLabel()
	lblSwStartAtLx0 := e.NewLabel()
	lblSwHaveStart := e.NewLabel()
	lblSwDrawMode := e.NewLabel()
	lblSwSkipIncRest := e.NewLabel()
	lblSwNextY := e.NewLabel()

	// Precompute A3 = bandTblOrigin + ((sweepPos - y0) >> 1) (steps -1 per 2-row pair!).
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D0))
	_ = e.Sub(m68k.SizeW, m68k.Dn(m68k.D7), m68k.Dn(m68k.D0))
	_ = e.AsrImm(m68k.SizeW, 1, m68k.D0)
	_ = e.AddA(m68k.SizeW, m68k.Dn(m68k.D0), m68k.A3) // A3 = bandTbl[h] for first pair

	// Save masterRowBase at 0(SP), bankRowBase at 4(SP), strideBytes(L) in D3 (only 2 MULU per band!).
	_ = e.MoveQ(0, m68k.D3)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSIntroStrideB), m68k.Dn(m68k.D3))

	_ = e.MoveQ(0, m68k.D1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D7), m68k.Dn(m68k.D1))
	_ = e.MulU(m68k.Dn(m68k.D3), m68k.D1)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSIntroVisOffB), m68k.Dn(m68k.D0))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = e.AddI(m68k.SizeL, scdSubWordRAM1MBase, m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.PreDec(m68k.SP)) // 4(SP) after next push

	_ = e.MoveQ(0, m68k.D1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D7), m68k.Dn(m68k.D1))
	_ = e.LsrImm(m68k.SizeW, 1, m68k.D1)
	_ = e.MulU(m68k.AbsL(scdBIOSIntroRowBytes), m68k.D1)
	_ = e.AddI(m68k.SizeL, scdBIOSIntroMaster, m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.PreDec(m68k.SP)) // 0(SP) = masterRowBase, 4(SP) = bankRowBase

	_ = e.Bind(lblSwRowLoop)
	// Fast reject: compare dxStart vs dxEnd (9(A3)). If equal, sweep misses this row pair completely!
	_ = e.MoveQ(0, m68k.D2)
	_ = e.CmpI(m68k.SizeW, 2, m68k.Dn(m68k.D4))
	_ = e.BccS(m68k.CondNE, lblSwStartAtLx0)
	_ = e.Move(m68k.SizeB, m68k.Disp(-12, m68k.A3), m68k.Dn(m68k.D2))
	_ = e.BraS(lblSwHaveStart)
	_ = e.Bind(lblSwStartAtLx0)
	_ = e.Move(m68k.SizeB, m68k.Disp(-8, m68k.A3), m68k.Dn(m68k.D2))
	_ = e.Bind(lblSwHaveStart)
	_ = e.Cmp(m68k.SizeB, m68k.Disp(9, m68k.A3), m68k.D2)
	_ = e.BccW(m68k.CondEQ, lblSwNextY)

	// Hit! Set A0 = masterRowBase + curDx*2, A1 = bankRowBase + curDx*2, A6 = A1 + strideBytes.
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D2), m68k.Dn(m68k.D0))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Dn(m68k.D0)) // curDx << 1
	_ = e.MoveA(m68k.SizeL, m68k.Disp(0, m68k.SP), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D0), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Disp(4, m68k.SP), m68k.A1)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D0), m68k.A1)
	_ = e.MoveA(m68k.SizeL, m68k.An(m68k.A1), m68k.A6)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D3), m68k.A6)

	// Mode 0: full restore [h-8, h+9).
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D4))
	_ = e.BccS(m68k.CondNE, lblSwDrawMode)
	emitSpanDisp(9, 0, m68k.A2)
	_ = e.BraW(lblSwNextY)

	// Mode 1 (draw) or Mode 2 (incremental restore [h-12, h-8) + draw 5 spans [h-8..h+9)).
	_ = e.Bind(lblSwDrawMode)
	_ = e.CmpI(m68k.SizeW, 2, m68k.Dn(m68k.D4))
	_ = e.BccS(m68k.CondNE, lblSwSkipIncRest)
	emitSpanDisp(-8, 0, m68k.A2) // Restore 4 trailing columns!
	_ = e.Bind(lblSwSkipIncRest)

	emitSpanDisp(-5, 2, m68k.A2) // Soft left (diag -17..-12)
	emitSpanDisp(-2, 2, m68k.A4) // Cyan fringe (diag -11..-5)
	emitSpanDisp(3, 1, m68k.A2)  // White core (diag -4..+4)
	emitSpanDisp(6, 2, m68k.A5)  // Rose fringe (diag +5..+11)
	emitSpanDisp(9, 2, m68k.A2)  // Soft right (diag +12..+17)

	_ = e.Bind(lblSwNextY)
	// Advance pair: h -= 1 (A3 -= 1), masterRowBase += rowBytes, bankRowBase += strideBytes*2.
	_ = e.SubQ(m68k.SizeL, 1, m68k.An(m68k.A3))
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSIntroRowBytes), m68k.Dn(m68k.D0))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Disp(0, m68k.SP))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D3), m68k.Disp(4, m68k.SP))
	_ = e.Add(m68k.SizeL, m68k.Dn(m68k.D3), m68k.Disp(4, m68k.SP))
	_ = e.DBcc(m68k.CondRA, m68k.D6, lblSwRowLoop)

	_ = e.AddQ(m68k.SizeL, 8, m68k.An(m68k.SP))
	_ = e.Rts()

	_ = e.Bind(lblSwDone)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), swSaveMask)
	_ = e.Rts()

	// --- $B9 handler: lblIntro1MStep(D6.W = next introFrame) ---
	// Advances aurora shimmer curtain and diagonal specular light sweep in Sub 1M bank ($0C0000).
	_ = e.Bind(b.lblIntro1MStep)
	const stepSaveMask = m68k.MaskD0 | m68k.MaskD3 | m68k.MaskD4 | m68k.MaskD5 | m68k.MaskD6 | m68k.MaskA0 | m68k.MaskA2
	_ = e.MoveMToMem(m68k.SizeL, stepSaveMask, m68k.PreDec(m68k.SP))

	lblStepDone := e.NewLabel()
	lblWaveLoop := e.NewLabel()
	lblWaveDone := e.NewLabel()
	lblSweepInc := e.NewLabel()
	lblSweepDrawOnly := e.NewLabel()
	lblSweepSave := e.NewLabel()

	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdBIOSIntroInitFlag))
	_ = e.BccW(m68k.CondEQ, lblStepDone)

	// D3.W = (RET & 1) << 1 (0 for Sub bank slot 0, 2 for Sub bank slot 1).
	_ = e.MoveQ(0, m68k.D3)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubMemModeByte), m68k.Dn(m68k.D3))
	_ = e.AndI(m68k.SizeW, 1, m68k.Dn(m68k.D3))
	_ = e.Add(m68k.SizeW, m68k.Dn(m68k.D3), m68k.Dn(m68k.D3))

	// 1. Advance 32-row 3-tier aurora curtain wave to targetWave = (nextFrame >> 1) & 127.
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D6), m68k.Dn(m68k.D4))
	_ = e.LsrImm(m68k.SizeW, 1, m68k.D4)
	_ = e.AndI(m68k.SizeW, 127, m68k.Dn(m68k.D4)) // targetWave

	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroPrevWave0), m68k.A0)
	_ = e.Move(m68k.SizeW, m68k.IdxD(0, m68k.A0, m68k.D3, m68k.IndexW), m68k.Dn(m68k.D5)) // curWave

	_ = e.Bind(lblWaveLoop)
	_ = e.Cmp(m68k.SizeW, m68k.Dn(m68k.D4), m68k.D5)
	_ = e.BccS(m68k.CondEQ, lblWaveDone)

	// Row curWave leaves wave -> restore to clean base aurora.
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D0))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A2)
	_ = e.BsrW(lblApplyAuroraRow)

	// Row (curWave + 12) & 127 -> Tier 0 (Cool).
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D0))
	_ = e.AddI(m68k.SizeW, 12, m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeW, 127, m68k.Dn(m68k.D0))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroLUTAurCool-0x4000), m68k.A2)
	_ = e.BsrW(lblApplyAuroraRow)

	// Row (curWave + 20) & 127 -> Tier 1 (Peak).
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D0))
	_ = e.AddI(m68k.SizeW, 20, m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeW, 127, m68k.Dn(m68k.D0))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroLUTAurPeak-0x4000), m68k.A2)
	_ = e.BsrW(lblApplyAuroraRow)

	// Row (curWave + 32) & 127 -> Tier 2 (Warm).
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D0))
	_ = e.AddI(m68k.SizeW, 32, m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeW, 127, m68k.Dn(m68k.D0))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroLUTAurWarm-0x4000), m68k.A2)
	_ = e.BsrW(lblApplyAuroraRow)

	_ = e.AddQ(m68k.SizeW, 1, m68k.Dn(m68k.D5))
	_ = e.AndI(m68k.SizeW, 127, m68k.Dn(m68k.D5))
	_ = e.BraS(lblWaveLoop)

	_ = e.Bind(lblWaveDone)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroPrevWave0), m68k.A0)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.IdxD(0, m68k.A0, m68k.D3, m68k.IndexW))

	// 2. Diagonal specular light sweep (single-pass incremental when newSweep == oldSweep + 8).
	// Compute newSweep = ((nextFrame & 127) << 2) - 40 in D0.W.
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D6), m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeW, 127, m68k.Dn(m68k.D0))
	_ = e.LslImm(m68k.SizeW, 2, m68k.D0)
	_ = e.SubI(m68k.SizeW, 40, m68k.Dn(m68k.D0))

	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroPrevSweep0), m68k.A0)
	_ = e.Move(m68k.SizeW, m68k.IdxD(0, m68k.A0, m68k.D3, m68k.IndexW), m68k.Dn(m68k.D5)) // oldSweep
	_ = e.CmpI(m68k.SizeW, 0xFE0C, m68k.Dn(m68k.D5))                                      // <= -500 (no previous sweep)
	_ = e.BccS(m68k.CondLE, lblSweepDrawOnly)

	// Fast path: if oldSweep + 8 == newSweep, run fused single-pass restore+draw (mode 2)!
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.Dn(m68k.D4))
	_ = e.AddQ(m68k.SizeW, 8, m68k.Dn(m68k.D4))
	_ = e.Cmp(m68k.SizeW, m68k.Dn(m68k.D0), m68k.D4)
	_ = e.BccS(m68k.CondEQ, lblSweepInc)

	// Wrap/jump path: full restore oldSweep (mode 0), then draw newSweep (mode 1).
	_ = e.MoveQ(0, m68k.D4)
	_ = e.BsrW(lblSweepPass)

	_ = e.Bind(lblSweepDrawOnly)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D5))
	_ = e.MoveQ(1, m68k.D4)
	_ = e.BsrW(lblSweepPass)
	_ = e.BraS(lblSweepSave)

	_ = e.Bind(lblSweepInc)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D5))
	_ = e.MoveQ(2, m68k.D4)
	_ = e.BsrW(lblSweepPass)

	_ = e.Bind(lblSweepSave)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSIntroPrevSweep0), m68k.A0)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D5), m68k.IdxD(0, m68k.A0, m68k.D3, m68k.IndexW))

	_ = e.Bind(lblStepDone)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), stepSaveMask)
	_ = e.Rts()
}
