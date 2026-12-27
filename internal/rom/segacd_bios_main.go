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

// buildCleanRoomMainBIOS emits the Main-CPU 68000 bootloader linked at $000400.
// Returns the machine code bytes and the absolute ROM address of its RTE stub.
func buildCleanRoomMainBIOS() ([]byte, uint32, error) {
	e := m68k.NewEmitter()

	lblSkipTMSS := e.NewLabel()
	lblZ80Wait := e.NewLabel()
	lblWaitBus := e.NewLabel()
	lblCopySub := e.NewLabel()
	lblWaitSubRun := e.NewLabel()
	lblWaitSubBoot := e.NewLabel()
	lblWaitWRMain := e.NewLabel()
	lblCopyIP := e.NewLabel()
	lblCopyIPDone := e.NewLabel()
	lblWaitSPAck := e.NewLabel()
	lblMainRTE := e.NewLabel()

	// 1. Supervisor mode, mask interrupts, initialize SP below Sega CD jump table ($FFFC00).
	_ = e.MoveToSR(m68k.Imm(0x2700))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDInitialSSP), m68k.SP)

	// 2. TMSS unlock (hardware revision != 0 -> write "SEGA" to $A14000).
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSMainVerReg), m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeB, 0x0F, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblSkipTMSS)
	_ = e.Move(m68k.SizeL, m68k.Imm(0x53454741), m68k.AbsL(scdBIOSMainTMSS))
	_ = e.Bind(lblSkipTMSS)

	// 3. Minimal VDP init (display off, V-Int ON [$8124], auto-inc 2) + silence PSG.
	//    Commercial Mega-CD IPs install their VBlank handler via _SETVINT ($0368) and
	//    rely on VDP V-Int (IE0, bit 5) already being enabled to trigger Sub-CPU INT2.
	_ = e.Tst(m68k.SizeW, m68k.AbsL(scdBIOSMainVDPCtrl))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x8004), m68k.AbsL(scdBIOSMainVDPCtrl))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x8124), m68k.AbsL(scdBIOSMainVDPCtrl))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x8F02), m68k.AbsL(scdBIOSMainVDPCtrl))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x9F), m68k.AbsL(scdBIOSMainPSG))
	_ = e.Move(m68k.SizeB, m68k.Imm(0xBF), m68k.AbsL(scdBIOSMainPSG))
	_ = e.Move(m68k.SizeB, m68k.Imm(0xDF), m68k.AbsL(scdBIOSMainPSG))
	_ = e.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.AbsL(scdBIOSMainPSG))

	// 4. Reset Z80, wait for bus grant, and install safe idle loop (DI; JR -2) at $A00000
	//    so Z80 RAM never executes uninitialized garbage if the bus is later released.
	lblZ80BusGrant := e.NewLabel()
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.AbsL(scdBIOSMainZ80Bus))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0000), m68k.AbsL(scdBIOSMainZ80Reset))
	_ = e.MoveQ(15, m68k.D0)
	_ = e.Bind(lblZ80Wait)
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblZ80Wait)
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.AbsL(scdBIOSMainZ80Reset))
	_ = e.Bind(lblZ80BusGrant)
	_ = e.BtstImm(0, m68k.AbsL(scdBIOSMainZ80Bus))
	_ = e.BccS(m68k.CondNE, lblZ80BusGrant)
	_ = e.Move(m68k.SizeB, m68k.Imm(0xF3), m68k.AbsL(0x00A00000)) // DI
	_ = e.Move(m68k.SizeB, m68k.Imm(0x18), m68k.AbsL(0x00A00001)) // JR -2
	_ = e.Move(m68k.SizeB, m68k.Imm(0xFE), m68k.AbsL(0x00A00002))

	// 5. Initialize Main RAM interrupt/TRAP jump table ($FFFD00..$FFFD77 -> JMP mainRTE)
	//    and Gate Array H-Int vector low word ($A12006 = $FD0C).
	lblInitVecMain := e.NewLabel()
	_ = e.LeaPC(lblMainRTE, m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSExtJump), m68k.A1)
	_ = e.MoveQ(19, m68k.D0) // 20 x 6-byte JMP slots ($FFFD00..$FFFD77)
	_ = e.Bind(lblInitVecMain)
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.PostInc(m68k.A1))
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblInitVecMain)
	_ = e.Move(m68k.SizeW, m68k.Imm(0xFD0C), m68k.AbsL(scdMainHIntVector))
	// Install standard external Backup RAM Cartridge _BURAM stub at $00FFFDAE ("No RAM Cart").
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.AbsL(scdBIOSRAMCartJump))
	_ = e.Move(m68k.SizeL, m68k.Imm(scdBIOSMainRAMCartOff), m68k.AbsL(scdBIOSRAMCartJump+2))

	// 6. Request Sub-CPU bus (SBRQ=1, SRES=0), unprotect PRG-RAM, select bank 0.
	_ = e.Move(m68k.SizeB, m68k.Imm(0x02), m68k.AbsL(scdBIOSMainSubCtrl))
	_ = e.Bind(lblWaitBus)
	_ = e.BtstImm(1, m68k.AbsL(scdBIOSMainSubCtrl))
	_ = e.BccS(m68k.CondEQ, lblWaitBus)

	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSMainWP))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdMainMemModeByte))

	// 7. Copy embedded 24 KB Sub-CPU BIOS ($010000) to PRG-RAM ($020000..$025FFF).
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSMainSubImageOff), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSMainPRGWin), m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(scdBIOSSubImageSize/2-1), m68k.Dn(m68k.D0))
	_ = e.Bind(lblCopySub)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblCopySub)

	// 8. Clear MainFlag and COMCMD0..7, hand Word RAM 2M to Sub-CPU (DMNA=1),
	//    and release Sub-CPU (SRES=1, SBRQ=0).
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdMainCommMainFlag))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdMainCOMCMD0))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdMainCOMCMD0+4))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdMainCOMCMD0+8))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdMainCOMCMD0+12))
	_ = e.BsetImm(1, m68k.AbsL(scdMainMemModeByte)) // DMNA=1 -> Sub-CPU owns Word RAM 2M

	_ = e.Move(m68k.SizeB, m68k.Imm(0x01), m68k.AbsL(scdBIOSMainSubCtrl))
	_ = e.Bind(lblWaitSubRun)
	_ = e.BtstImm(0, m68k.AbsL(scdBIOSMainSubCtrl))
	_ = e.BccS(m68k.CondEQ, lblWaitSubRun)

	// 9. Wait for Sub-CPU BIOS to load SP + IP, return Word RAM (RET=1), and set SubFlag=$A5.
	_ = e.Bind(lblWaitSubBoot)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSBootMagic), m68k.AbsL(scdMainCommSubFlag))
	_ = e.BccS(m68k.CondNE, lblWaitSubBoot)

	_ = e.Bind(lblWaitWRMain)
	_ = e.BtstImm(0, m68k.AbsL(scdMainMemModeByte))
	_ = e.BccS(m68k.CondEQ, lblWaitWRMain)

	// 10. Read IP size (COMSTAT0..1) and IP entry offset (COMSTAT2..3), copy IP from
	//     Word RAM ($200000) to Main WRAM ($FF0000), clamped below $FFFC00.
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdMainCOMSTAT0), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdMainCOMSTAT0+4), m68k.Dn(m68k.D1))
	lblIPSizeOK := e.NewLabel()
	_ = e.CmpI(m68k.SizeL, 0xFC00, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondLS, lblIPSizeOK)
	_ = e.Move(m68k.SizeL, m68k.Imm(0xFC00), m68k.Dn(m68k.D0))
	_ = e.Bind(lblIPSizeOK)
	_ = e.AddQ(m68k.SizeL, 1, m68k.Dn(m68k.D0))
	_ = e.LsrImm(m68k.SizeL, 1, m68k.D0)
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblCopyIPDone)
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDWordRAMMain2M), m68k.A0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDIPBase), m68k.A1)
	_ = e.Bind(lblCopyIP)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblCopyIP)
	_ = e.Bind(lblCopyIPDone)

	// 11. Signal Sub-CPU to launch SP (MainFlag = $A5), wait for SubFlag != $A5,
	//     clear MainFlag = 0, then jump to IP ($FF0000 + entryOffset).
	_ = e.Move(m68k.SizeB, m68k.Imm(uint32(scdBIOSBootMagic)), m68k.AbsL(scdMainCommMainFlag))
	_ = e.Bind(lblWaitSPAck)
	_ = e.CmpI(m68k.SizeB, uint32(scdBIOSBootMagic), m68k.AbsL(scdMainCommSubFlag))
	_ = e.BccS(m68k.CondEQ, lblWaitSPAck)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdMainCommMainFlag))

	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDIPBase), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A0)
	_ = e.Jmp(m68k.Ind(m68k.A0))

	// Default RTE stub for unused Main-CPU vectors.
	_ = e.Bind(lblMainRTE)
	_ = e.Rte()

	code, err := e.Bytes()
	if err != nil {
		return nil, 0, fmt.Errorf("rom: clean-room Main BIOS encode error: %w", err)
	}
	rteOff, err := e.LabelOffset(lblMainRTE)
	if err != nil {
		return nil, 0, fmt.Errorf("rom: clean-room Main BIOS RTE label error: %w", err)
	}
	return code, scdBIOSMainCodeBase + uint32(rteOff), nil
}

// buildBIOSUIHelpers emits three fixed-slot Main-CPU helpers placed at $016000+
// inside a UI-enabled 128 KB Universal Sega CD BIOS:
//   - initHelper ($016000): copies the 24 KB Sub-CPU BIOS to PRG-RAM and releases
//     the Sub-CPU in interactive UI mode (MainFlag = $B0), then RTSes.
//   - bootHelper ($016100): triggers Sub-CPU disc boot ($B4), copies IP from Word
//     RAM ($200000) to WRAM ($FF0000), handshakes SP launch, and jumps to IP.
//   - entryTramp ($016300): initializes the Sega CD WRAM interrupt/TRAP jump
//     table ($FFFD00-$FFFD77) with defaultRTE, installs origVInt at $FFFD06 and
//     origHInt at $FFFD0C, and jumps to the compiled UI's reset entry point.
func buildBIOSUIHelpers(origResetPC, defaultRTE, origHInt, origVInt uint32) ([]byte, []byte, []byte, error) {
	// 1. initHelper ($016000): callable via JSR $00016000 from Go UI.
	ie := m68k.NewEmitter()
	lblWaitBus := ie.NewLabel()
	lblCopySub := ie.NewLabel()
	lblWaitSubRun := ie.NewLabel()

	// Request Sub-CPU bus (SBRQ=1, SRES=0), unprotect PRG-RAM, select bank 0.
	_ = ie.Move(m68k.SizeB, m68k.Imm(0x02), m68k.AbsL(scdBIOSMainSubCtrl))
	_ = ie.Bind(lblWaitBus)
	_ = ie.BtstImm(1, m68k.AbsL(scdBIOSMainSubCtrl))
	_ = ie.BccS(m68k.CondEQ, lblWaitBus)

	_ = ie.Clr(m68k.SizeB, m68k.AbsL(scdBIOSMainWP))
	_ = ie.Clr(m68k.SizeB, m68k.AbsL(scdMainMemModeByte))

	// Copy 24 KB Sub-CPU BIOS ($010000) to PRG-RAM ($020000..$025FFF).
	_ = ie.MoveA(m68k.SizeL, m68k.Imm(scdBIOSMainSubImageOff), m68k.A0)
	_ = ie.MoveA(m68k.SizeL, m68k.Imm(scdBIOSMainPRGWin), m68k.A1)
	_ = ie.Move(m68k.SizeW, m68k.Imm(scdBIOSSubImageSize/2-1), m68k.Dn(m68k.D0))
	_ = ie.Bind(lblCopySub)
	_ = ie.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = ie.DBcc(m68k.CondRA, m68k.D0, lblCopySub)

	// Set MainFlag = $B0 (UI mode), clear COMCMD0..7, hand Word RAM 2M to Sub-CPU,
	// release Sub-CPU (SRES=1, SBRQ=0), and return to the Go BIOS UI.
	_ = ie.Move(m68k.SizeB, m68k.Imm(uint32(scdBIOSUIModeReady)), m68k.AbsL(scdMainCommMainFlag))
	_ = ie.Clr(m68k.SizeL, m68k.AbsL(scdMainCOMCMD0))
	_ = ie.Clr(m68k.SizeL, m68k.AbsL(scdMainCOMCMD0+4))
	_ = ie.Clr(m68k.SizeL, m68k.AbsL(scdMainCOMCMD0+8))
	_ = ie.Clr(m68k.SizeL, m68k.AbsL(scdMainCOMCMD0+12))
	_ = ie.BsetImm(1, m68k.AbsL(scdMainMemModeByte)) // DMNA=1 -> Sub-CPU owns Word RAM 2M

	_ = ie.Move(m68k.SizeB, m68k.Imm(0x01), m68k.AbsL(scdBIOSMainSubCtrl))
	_ = ie.Bind(lblWaitSubRun)
	_ = ie.BtstImm(0, m68k.AbsL(scdBIOSMainSubCtrl))
	_ = ie.BccS(m68k.CondEQ, lblWaitSubRun)
	_ = ie.Rts()

	initBytes, err := ie.Bytes()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("rom: BIOS UI initHelper encode: %w", err)
	}

	// 2. bootHelper ($016080): callable via JMP $00016080 when user selects BOOT DISC.
	be := m68k.NewEmitter()
	lblWaitSubZero := be.NewLabel()
	lblWaitSubBoot := be.NewLabel()
	lblWaitWRMain := be.NewLabel()
	lblIPSizeOK := be.NewLabel()
	lblCopyIP := be.NewLabel()
	lblCopyIPDone := be.NewLabel()
	lblWaitSPAck := be.NewLabel()
	lblBootRTE := be.NewLabel()

	_ = be.MoveToSR(m68k.Imm(0x2700))
	_ = be.MoveA(m68k.SizeL, m68k.Imm(SegaCDInitialSSP), m68k.SP)

	// Cleanly turn off VDP display/HInt while keeping V-Int ON ($8124 — required by
	// commercial Mega-CD IPs that use _SETVINT to drive Sub-CPU INT2), set backdrop
	// CRAM[0] to black, silence PSG, and reset/hold Z80 cleanly.
	lblBootZ80Wait := be.NewLabel()
	lblBootZ80Grant := be.NewLabel()
	_ = be.Tst(m68k.SizeW, m68k.AbsL(scdBIOSMainVDPCtrl))
	_ = be.Move(m68k.SizeW, m68k.Imm(0x8004), m68k.AbsL(scdBIOSMainVDPCtrl))
	_ = be.Move(m68k.SizeW, m68k.Imm(0x8124), m68k.AbsL(scdBIOSMainVDPCtrl))
	_ = be.Move(m68k.SizeW, m68k.Imm(0x8700), m68k.AbsL(scdBIOSMainVDPCtrl))
	_ = be.Move(m68k.SizeW, m68k.Imm(0x8F02), m68k.AbsL(scdBIOSMainVDPCtrl))
	_ = be.Move(m68k.SizeL, m68k.Imm(0xC0000000), m68k.AbsL(scdBIOSMainVDPCtrl))
	_ = be.Clr(m68k.SizeW, m68k.AbsL(scdBIOSMainVDPData))
	_ = be.Move(m68k.SizeB, m68k.Imm(0x9F), m68k.AbsL(scdBIOSMainPSG))
	_ = be.Move(m68k.SizeB, m68k.Imm(0xBF), m68k.AbsL(scdBIOSMainPSG))
	_ = be.Move(m68k.SizeB, m68k.Imm(0xDF), m68k.AbsL(scdBIOSMainPSG))
	_ = be.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.AbsL(scdBIOSMainPSG))
	_ = be.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.AbsL(scdBIOSMainZ80Bus))
	_ = be.Move(m68k.SizeW, m68k.Imm(0x0000), m68k.AbsL(scdBIOSMainZ80Reset))
	_ = be.MoveQ(15, m68k.D0)
	_ = be.Bind(lblBootZ80Wait)
	_ = be.DBcc(m68k.CondRA, m68k.D0, lblBootZ80Wait)
	_ = be.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.AbsL(scdBIOSMainZ80Reset))
	_ = be.Bind(lblBootZ80Grant)
	_ = be.BtstImm(0, m68k.AbsL(scdBIOSMainZ80Bus))
	_ = be.BccS(m68k.CondNE, lblBootZ80Grant)
	_ = be.Move(m68k.SizeB, m68k.Imm(0xF3), m68k.AbsL(0x00A00000)) // DI
	_ = be.Move(m68k.SizeB, m68k.Imm(0x18), m68k.AbsL(0x00A00001)) // JR -2
	_ = be.Move(m68k.SizeB, m68k.Imm(0xFE), m68k.AbsL(0x00A00002))

	// Point $FFFD00..$FFFD77 (Ext/VInt/HInt/TRAP #0..#15) to safe RTE stub and set H-Int vector.
	lblInitVecBoot := be.NewLabel()
	_ = be.LeaPC(lblBootRTE, m68k.A0)
	_ = be.MoveA(m68k.SizeL, m68k.Imm(scdBIOSExtJump), m68k.A1)
	_ = be.MoveQ(19, m68k.D0)
	_ = be.Bind(lblInitVecBoot)
	_ = be.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.PostInc(m68k.A1))
	_ = be.Move(m68k.SizeL, m68k.An(m68k.A0), m68k.PostInc(m68k.A1))
	_ = be.DBcc(m68k.CondRA, m68k.D0, lblInitVecBoot)
	_ = be.Move(m68k.SizeW, m68k.Imm(0xFD0C), m68k.AbsL(scdMainHIntVector))
	// Install standard external Backup RAM Cartridge _BURAM stub at $00FFFDAE ("No RAM Cart").
	_ = be.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.AbsL(scdBIOSRAMCartJump))
	_ = be.Move(m68k.SizeL, m68k.Imm(scdBIOSMainRAMCartOff), m68k.AbsL(scdBIOSRAMCartJump+2))

	// Tell Sub-CPU UI loop to boot disc ($B4), wait for SubFlag == 0, clear MainFlag = 0.
	_ = be.BsetImm(1, m68k.AbsL(scdMainMemModeByte)) // Ensure Sub-CPU owns Word RAM 2M
	_ = be.Move(m68k.SizeB, m68k.Imm(uint32(scdBIOSUICmdBoot)), m68k.AbsL(scdMainCommMainFlag))
	_ = be.Bind(lblWaitSubZero)
	_ = be.Tst(m68k.SizeB, m68k.AbsL(scdMainCommSubFlag))
	_ = be.BccS(m68k.CondNE, lblWaitSubZero)
	_ = be.Clr(m68k.SizeB, m68k.AbsL(scdMainCommMainFlag))

	// Wait for Sub-CPU BIOS to load SP + IP, return Word RAM (RET=1), and set SubFlag=$A5.
	_ = be.Bind(lblWaitSubBoot)
	_ = be.CmpI(m68k.SizeB, uint32(scdBIOSBootMagic), m68k.AbsL(scdMainCommSubFlag))
	_ = be.BccS(m68k.CondNE, lblWaitSubBoot)

	_ = be.Bind(lblWaitWRMain)
	_ = be.BtstImm(0, m68k.AbsL(scdMainMemModeByte))
	_ = be.BccS(m68k.CondEQ, lblWaitWRMain)

	// Copy IP from Word RAM ($200000) to Main WRAM ($FF0000).
	_ = be.Move(m68k.SizeL, m68k.AbsL(scdMainCOMSTAT0), m68k.Dn(m68k.D0))
	_ = be.Move(m68k.SizeL, m68k.AbsL(scdMainCOMSTAT0+4), m68k.Dn(m68k.D1))
	_ = be.CmpI(m68k.SizeL, 0xFC00, m68k.Dn(m68k.D0))
	_ = be.BccS(m68k.CondLS, lblIPSizeOK)
	_ = be.Move(m68k.SizeL, m68k.Imm(0xFC00), m68k.Dn(m68k.D0))
	_ = be.Bind(lblIPSizeOK)
	_ = be.AddQ(m68k.SizeL, 1, m68k.Dn(m68k.D0))
	_ = be.LsrImm(m68k.SizeL, 1, m68k.D0)
	_ = be.Tst(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = be.BccS(m68k.CondEQ, lblCopyIPDone)
	_ = be.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = be.MoveA(m68k.SizeL, m68k.Imm(SegaCDWordRAMMain2M), m68k.A0)
	_ = be.MoveA(m68k.SizeL, m68k.Imm(SegaCDIPBase), m68k.A1)
	_ = be.Bind(lblCopyIP)
	_ = be.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1))
	_ = be.DBcc(m68k.CondRA, m68k.D0, lblCopyIP)
	_ = be.Bind(lblCopyIPDone)

	// Signal Sub-CPU to launch SP (MainFlag = $A5), wait ack, clear MainFlag, jump to IP.
	_ = be.Move(m68k.SizeB, m68k.Imm(uint32(scdBIOSBootMagic)), m68k.AbsL(scdMainCommMainFlag))
	_ = be.Bind(lblWaitSPAck)
	_ = be.CmpI(m68k.SizeB, uint32(scdBIOSBootMagic), m68k.AbsL(scdMainCommSubFlag))
	_ = be.BccS(m68k.CondEQ, lblWaitSPAck)
	_ = be.Clr(m68k.SizeB, m68k.AbsL(scdMainCommMainFlag))

	_ = be.MoveA(m68k.SizeL, m68k.Imm(SegaCDIPBase), m68k.A0)
	_ = be.AddA(m68k.SizeL, m68k.Dn(m68k.D1), m68k.A0)
	_ = be.Jmp(m68k.Ind(m68k.A0))

	_ = be.Bind(lblBootRTE)
	_ = be.Rte()

	bootBytes, err := be.Bytes()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("rom: BIOS UI bootHelper encode: %w", err)
	}

	// 3. entryTramp ($016300): initializes the full WRAM jump table ($FFFD00-$FFFD77)
	//    to defaultRTE, installs UI V-Int ($FFFD06) and H-Int ($FFFD0C), then jumps to UI.
	te := m68k.NewEmitter()
	lblInitVecs := te.NewLabel()
	_ = te.MoveToSR(m68k.Imm(0x2700))
	_ = te.MoveA(m68k.SizeL, m68k.Imm(SegaCDInitialSSP), m68k.SP)
	_ = te.Lea(m68k.AbsL(scdBIOSExtJump), m68k.A0)
	_ = te.MoveQ(19, m68k.D0) // 20 x 6-byte JMP slots: Ext, V-Int, H-Int, spare, TRAP #0..#15
	_ = te.Bind(lblInitVecs)
	_ = te.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.PostInc(m68k.A0))
	_ = te.Move(m68k.SizeL, m68k.Imm(defaultRTE), m68k.PostInc(m68k.A0))
	_ = te.DBcc(m68k.CondRA, m68k.D0, lblInitVecs)
	_ = te.Move(m68k.SizeL, m68k.Imm(origHInt), m68k.AbsL(scdBIOSHintJump+2))
	_ = te.Move(m68k.SizeL, m68k.Imm(origVInt), m68k.AbsL(scdBIOSVintJump+2))
	_ = te.Move(m68k.SizeW, m68k.Imm(0xFD0C), m68k.AbsL(scdMainHIntVector))
	_ = te.Jmp(m68k.AbsL(origResetPC))

	trampBytes, err := te.Bytes()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("rom: BIOS UI entryTramp encode: %w", err)
	}
	return initBytes, bootBytes, trampBytes, nil
}

// installMainBIOSCompatStubs places standard Mega-CD Main-CPU BIOS compatibility
// entry points at $000280 (RTE), $00028C (RTE), $000364 (RTS no-op), and $000368
// (JMP -> _SETVINT installing A1 at $00FFFD06) so commercial JP/US/EU IPs and
// Main-CPU loaders work cleanly.
func installMainBIOSCompatStubs(bios []byte) error {
	e := m68k.NewEmitter()
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4EF9), m68k.AbsL(scdBIOSVintJump))
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A1), m68k.AbsL(scdBIOSVintJump+2))
	_ = e.Rts()
	setVIntCode, err := e.Bytes()
	if err != nil {
		return fmt.Errorf("rom: BIOS Main _SETVINT encode error: %w", err)
	}
	if len(setVIntCode) > scdBIOSMainRAMCartOff-scdBIOSMainSetVIntOff {
		return fmt.Errorf("rom: BIOS Main _SETVINT (%d B) exceeds slot", len(setVIntCode))
	}
	copy(bios[scdBIOSMainSetVIntOff:], setVIntCode)

	// External Backup RAM Cartridge _BURAM stub ($0163A0, jumped to from $00FFFDAE):
	// return Carry Set + D0=0 + D1=0 ("No RAM" per Mega-CD BIOS Manual p. 38).
	re := m68k.NewEmitter()
	_ = re.MoveQ(0, m68k.D0)
	_ = re.MoveQ(0, m68k.D1)
	_ = re.OrICCR(0x01)
	_ = re.Rts()
	ramCartCode, err := re.Bytes()
	if err != nil {
		return fmt.Errorf("rom: BIOS Main RAM Cart _BURAM stub encode error: %w", err)
	}
	if scdBIOSMainRAMCartOff+len(ramCartCode) > len(bios) {
		return fmt.Errorf("rom: BIOS Main RAM Cart _BURAM stub (%d B) exceeds BIOS ROM", len(ramCartCode))
	}
	copy(bios[scdBIOSMainRAMCartOff:], ramCartCode)

	binary.BigEndian.PutUint16(bios[scdBIOSCompatRTE1Vec:scdBIOSCompatRTE1Vec+2], 0x4E73) // RTE
	binary.BigEndian.PutUint16(bios[scdBIOSCompatRTE2Vec:scdBIOSCompatRTE2Vec+2], 0x4E73) // RTE
	binary.BigEndian.PutUint16(bios[scdBIOSCompatNoopVec:scdBIOSCompatNoopVec+2], 0x4E75) // RTS
	binary.BigEndian.PutUint16(bios[scdBIOSCompatSetVIntVec:scdBIOSCompatSetVIntVec+2], 0x4EF9)
	binary.BigEndian.PutUint32(bios[scdBIOSCompatSetVIntVec+2:scdBIOSCompatSetVIntVec+6], scdBIOSMainSetVIntOff)
	return nil
}
