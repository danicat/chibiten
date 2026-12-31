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
	"github.com/danicat/chibiten/internal/arch/sh2"
	"github.com/danicat/chibiten/internal/ir"
)

// Sega 32X CD SH2.BIN header constants.
// The 64-byte header sits at SDRAM base 0x06000000 and matches the MARS Boot
// Header field offsets at +0x20..+0x2F (MasterPC, SlavePC, MasterVBR, SlaveVBR)
// while carrying Chibiten's "CH32" signature and exact SDRAM payload length.
const (
	S32XCDSH2HeaderSize   = uint32(0x40)
	S32XCDSH2Magic        = uint32(0x43483332) // "CH32"
	S32XCDSH2HeaderName   = "CHIBITEN 32XCD  "
	S32XCDMagicCD         = uint32(0x5F43445F) // "_CD_" written to COMM0/1 to start 32X CD BIOS IPL
	S32XCDStage1SDRAMAddr = uint32(0x2603FC00) // Uncached top 1 KB of SDRAM for Stage-1 DREQ receiver
	S32XCDStage1SDRAMOff  = S32XCDStage1SDRAMAddr - sh2.UncachedSDRAMBase
	s32xcdDREQMaxChunk    = uint32(0x8000) // 32,768 words (64 KB) per DREQ transaction; avoids 16-bit DREQLen wraparound
	S32XCDMainFBBase      = uint32(0x00840000) // 68K 32X Framebuffer window (FM=0)
	S32XCDMainDREQCtrl    = uint32(0x00A15106)
	S32XCDMainDREQSrc     = uint32(0x00A15108)
	S32XCDMainDREQDst     = uint32(0x00A1510C)
	S32XCDMainDREQLen     = uint32(0x00A15110)
	S32XCDMainDREQFIFO    = uint32(0x00A15112)
	s32xcdVDPDataPort     = uint32(0x00C00000)
	s32xcdVDPCtrlPort     = uint32(0x00C00004)
)

// S32XCDSH2Config configures linking Master and Slave SH-2 units into a single
// 256 KB SDRAM-resident SH2.BIN image for Sega 32X CD (-target 32xcd).
type S32XCDSH2Config struct {
	MasterSH2Unit    *sh2.CompiledUnit
	SlaveSH2Unit     *sh2.CompiledUnit
	MasterSH2        []byte
	SlaveSH2         []byte
	MasterStackBytes uint32
	SlaveStackBytes  uint32
	SharedSize       uint32
	SharedSymbols    map[string]uint32
}

// S32XCDSH2Result holds the linked SDRAM-resident SH2.BIN image and exact
// memory addresses / SDRAM footprint.
type S32XCDSH2Result struct {
	SH2Bin          []byte
	SH2             *sh2.DualLinkedImage
	MasterPC        uint32
	SlavePC         uint32
	MasterVBR       uint32
	SlaveVBR        uint32
	TotalSDRAMBytes uint32
}

// Build32XCDSH2Binary links Master and Slave SH-2 units in SingleRegionRAM mode
// inside the 256 KB 32X SDRAM (0x06000000..0x0603FFFF) and packages them into
// SH2.BIN with a 64-byte header, boot stubs, and 512-byte VBR tables.
//
// Because 32X CD has no cartridge ROM at 0x02000000, all SH-2 .text, .rodata,
// .data, .bss, stacks, boot stubs, VBR tables, and uncached shared mailboxes
// must fit within 256 KB SDRAM. The bootable SH2.BIN payload must also stay
// below S32XCDStage1SDRAMOff (0x3FC00) so the Stage-1 DREQ receiver at
// 0x2603FC00 cannot overwrite itself while streaming SH2.BIN, and below
// sh2Linked.SharedBase when SharedSize > 0.
func Build32XCDSH2Binary(cfg S32XCDSH2Config) (*S32XCDSH2Result, error) {
	masterCU, err := normalize32XSH2Unit(ir.ArchSH2Master, cfg.MasterSH2Unit, cfg.MasterSH2)
	if err != nil {
		return nil, err
	}
	slaveCU, err := normalize32XSH2Unit(ir.ArchSH2Slave, cfg.SlaveSH2Unit, cfg.SlaveSH2)
	if err != nil {
		return nil, err
	}

	sharedAligned := alignUp32(cfg.SharedSize, sh2.CacheLineBytes)
	if S32XCDSH2HeaderSize+sharedAligned > sh2.SDRAMSize {
		return nil, fmt.Errorf("rom: 32X CD SDRAM reservations (header=%d shared=%d) exceed 256 KB SDRAM",
			S32XCDSH2HeaderSize, sharedAligned)
	}

	// Link Master + Slave SH-2 directly into cached SDRAM starting after the
	// 64-byte SH2.BIN header, with uncached shared mailboxes anchored at the top
	// of 256 KB SDRAM (0x26040000 - sharedAligned).
	sdramEndForUnits := sh2.CachedSDRAMBase + sh2.SDRAMSize
	sh2Linked, err := sh2.LinkDual(masterCU, slaveCU, sh2.DualLinkConfig{
		CodeBase:         sh2.CachedSDRAMBase + S32XCDSH2HeaderSize,
		CodeMaxEnd:       sdramEndForUnits,
		SDRAMBase:        sh2.CachedSDRAMBase + S32XCDSH2HeaderSize,
		SDRAMMaxEnd:      sdramEndForUnits,
		SingleRegionRAM:  true,
		MasterStackBytes: cfg.MasterStackBytes,
		SlaveStackBytes:  cfg.SlaveStackBytes,
		SharedSize:       cfg.SharedSize,
		SharedSymbols:    cfg.SharedSymbols,
	})
	if err != nil {
		return nil, fmt.Errorf("rom: link 32X CD SH-2 SDRAM units: %w", err)
	}

	// Emit Master and Slave SH-2 SDRAM boot stubs (no ROM->SDRAM .data copy
	// needed because SingleRegionRAM places .data directly in SDRAM).
	masterPWMHandler := findSH2PWMHandler(sh2Linked.Master)
	slavePWMHandler := findSH2PWMHandler(sh2Linked.Slave)
	masterStub, masterRTEOff, masterPWMISROff, err := emitS32XCDSH2BootStub(sh2Linked.Master, true, masterPWMHandler)
	if err != nil {
		return nil, fmt.Errorf("rom: emit 32X CD Master SH-2 boot stub: %w", err)
	}
	slaveStub, slaveRTEOff, slavePWMISROff, err := emitS32XCDSH2BootStub(sh2Linked.Slave, false, slavePWMHandler)
	if err != nil {
		return nil, fmt.Errorf("rom: emit 32X CD Slave SH-2 boot stub: %w", err)
	}

	// Place boot stubs and VBR tables immediately after Slave's SDRAM stack.
	masterStubOff := alignUp32(sh2Linked.Slave.SDRAMEnd-sh2.CachedSDRAMBase, 4)
	masterPC := sh2.UncachedSDRAMBase + masterStubOff
	masterRTEAddr := sh2.CachedSDRAMBase + masterStubOff + masterRTEOff
	masterPWMISRAddr := masterRTEAddr
	if masterPWMHandler != 0 {
		masterPWMISRAddr = sh2.CachedSDRAMBase + masterStubOff + masterPWMISROff
	}

	slaveStubOff := alignUp32(masterStubOff+uint32(len(masterStub)), 4)
	slavePC := sh2.UncachedSDRAMBase + slaveStubOff
	slaveRTEAddr := sh2.CachedSDRAMBase + slaveStubOff + slaveRTEOff
	slavePWMISRAddr := slaveRTEAddr
	if slavePWMHandler != 0 {
		slavePWMISRAddr = sh2.CachedSDRAMBase + slaveStubOff + slavePWMISROff
	}

	masterVBROff := alignUp32(slaveStubOff+uint32(len(slaveStub)), 4)
	masterVBR := sh2.CachedSDRAMBase + masterVBROff

	slaveVBROff := alignUp32(masterVBROff+s32xSH2VectorSize, 4)
	slaveVBR := sh2.CachedSDRAMBase + slaveVBROff

	payloadEndOff := alignUp32(slaveVBROff+s32xSH2VectorSize, 4)
	if payloadEndOff > S32XCDStage1SDRAMOff {
		return nil, fmt.Errorf("rom: 32X CD SH2.BIN payload %d B (0x%X) exceeds Stage-1 DREQ loader boundary 0x%X (%d B) at 0x%08X",
			payloadEndOff, payloadEndOff, S32XCDStage1SDRAMOff, S32XCDStage1SDRAMOff, S32XCDStage1SDRAMAddr)
	}
	if sh2Linked.SharedSize > 0 {
		sharedPhysOff := sh2Linked.SharedBase - sh2.UncachedSDRAMBase
		if payloadEndOff > sharedPhysOff {
			return nil, fmt.Errorf("rom: 32X CD SH2.BIN stubs/VBRs end at 0x%X (%d B), overlapping shared SDRAM at 0x%08X (offset 0x%X, size %d B)",
				payloadEndOff, payloadEndOff, sh2Linked.SharedBase, sharedPhysOff, sh2Linked.SharedSize)
		}
	}
	totalSDRAM := payloadEndOff + sh2Linked.SharedSize
	if totalSDRAM > sh2.SDRAMSize {
		return nil, fmt.Errorf("rom: 32X CD SH2.BIN SDRAM footprint %d B (payload=%d shared=%d) exceeds 256 KB SDRAM limit (%d B)",
			totalSDRAM, payloadEndOff, sh2Linked.SharedSize, sh2.SDRAMSize)
	}

	bin := make([]byte, payloadEndOff)

	// 1. Write 64-byte SH2.BIN header at SDRAM offset 0x000000.
	writeMarsBootHeader(bin[0:S32XCDSH2HeaderSize], marsHeaderParams{
		moduleName: S32XCDSH2HeaderName,
		version:    S32XCDSH2Magic,
		copySrc:    sh2.CachedSDRAMBase,
		copyDst:    payloadEndOff,
		copySize:   0,
		masterPC:   masterPC,
		slavePC:    slavePC,
		masterVBR:  masterVBR,
		slaveVBR:   slaveVBR,
	})

	// 2. Copy Master & Slave SH-2 sections into their exact SDRAM offsets.
	copySec := func(img *sh2.LinkedImage) {
		copy(bin[img.CodeBase-sh2.CachedSDRAMBase:], img.Code)
		copy(bin[img.RodataBase-sh2.CachedSDRAMBase:], img.Rodata)
		copy(bin[img.SDRAMDataBase-sh2.CachedSDRAMBase:], img.Data)
	}
	copySec(sh2Linked.Master)
	copySec(sh2Linked.Slave)

	// 3. Copy boot stubs and VBR tables.
	copy(bin[masterStubOff:], masterStub)
	copy(bin[slaveStubOff:], slaveStub)
	writeSH2VectorTable(bin[masterVBROff:masterVBROff+s32xSH2VectorSize], masterPC, sh2Linked.Master.StackTop, masterRTEAddr, masterPWMISRAddr)
	writeSH2VectorTable(bin[slaveVBROff:slaveVBROff+s32xSH2VectorSize], slavePC, sh2Linked.Slave.StackTop, slaveRTEAddr, slavePWMISRAddr)

	return &S32XCDSH2Result{
		SH2Bin:          bin,
		SH2:             sh2Linked,
		MasterPC:        masterPC,
		SlavePC:         slavePC,
		MasterVBR:       masterVBR,
		SlaveVBR:        slaveVBR,
		TotalSDRAMBytes: totalSDRAM,
	}, nil
}

// emitS32XCDSH2BootStub emits an SDRAM-resident SH-2 boot stub for 32X CD.
// Unlike cartridge XIP, .data is already loaded in SDRAM by the DREQ boot
// loader, so the stub initializes SP, enables cache (CCR=0x11), performs the
// M_OK/S_OK handshake, zeroes .bss, asserts FM=1 on Master, and calls EntryAddr.
func emitS32XCDSH2BootStub(img *sh2.LinkedImage, isMaster bool, pwmHandlerAddr uint32) ([]byte, uint32, uint32, error) {
	// Reuse emitS32XSH2BootStub with DataSize=0 so it skips ROM->SDRAM copy.
	sdramImg := *img
	sdramImg.DataSize = 0
	return emitS32XSH2BootStub(&sdramImg, isMaster, pwmHandlerAddr)
}

// Build32XCDIP builds the 68000 Initial Program (IP) for Sega 32X CD discs.
//
// Boot sequence:
//  1. Checks 0x00A130EC == "MARS" (0x4D415253). If absent (bare Sega CD without
//     32X hardware), initializes the Mega Drive VDP and displays a clean
//     "SEGA 32X REQUIRED" screen instead of hanging.
//  2. Handshakes with Sub-CPU SP, locates "SH2.BIN" in ISO-9660, and loads it
//     into Word RAM 2M ($00200000).
//  3. Enables the 32X adapter (ADEN=1, REN=1), streams SH2.BIN from Word RAM
//     into SH-2 SDRAM (0x06000000) over the 68K-to-SH2 DREQ FIFO (0xA15106..
//     0xA15112), waits for Master ("M_OK") and Slave ("S_OK") handshakes in
//     COMM0..3, asserts FM=1, and clears COMM0..3.
//  4. Locates and loads "MAIN.BIN" from ISO-9660 into Word RAM 2M ($00200000)
//     and jumps to $00200000.
func Build32XCDIP() ([]byte, error) {
	e := m68k.NewEmitter()

	// 1. Supervisor mode, mask interrupts, set SP below BIOS jump table ($FFFD00).
	_ = e.MoveToSR(m68k.Imm(0x2700))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDInitialSSP), m68k.SP)

	// 2. Clear VBlank counter at $00FF0000 and set default H-Int vector register.
	_ = e.Clr(m68k.SizeL, m68k.AbsL(MDVBlankCountAddr))
	_ = e.Move(m68k.SizeW, m68k.Imm(0xFD0C), m68k.AbsL(scdMainHIntVector))

	// 3. Check 32X hardware presence ("MARS" at 0x00A130EC).
	lblNo32X := e.NewLabel()
	_ = e.Move(m68k.SizeL, m68k.AbsL(S32XMarsIDAddr), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeL, S32XMarsIDMagic, m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondNE, lblNo32X)

	// 4. Clear MainFlag and wait for Sub-CPU SP idle (SubFlag == 0).
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdMainCommMainFlag))
	waitSPReady := e.NewLabel()
	_ = e.Bind(waitSPReady)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdMainCommSubFlag))
	_ = e.BccS(m68k.CondNE, waitSPReady)

	haltErr := e.NewLabel()

	// Helper routine: loadFileToWordRAM(COMCMD1..6 already set) -> D2.L = byte size.
	lblLoadFile := e.NewLabel()

	// 5. Load "SH2.BIN     " into Word RAM 2M ($00200000).
	_ = e.Move(m68k.SizeW, m68k.Imm(0x5348), m68k.AbsL(scdMainCOMCMD0+2))  // "SH"
	_ = e.Move(m68k.SizeW, m68k.Imm(0x322E), m68k.AbsL(scdMainCOMCMD0+4))  // "2."
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4249), m68k.AbsL(scdMainCOMCMD0+6))  // "BI"
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4E20), m68k.AbsL(scdMainCOMCMD0+8))  // "N "
	_ = e.Move(m68k.SizeW, m68k.Imm(0x2020), m68k.AbsL(scdMainCOMCMD0+10)) // "  "
	_ = e.Move(m68k.SizeW, m68k.Imm(0x2020), m68k.AbsL(scdMainCOMCMD0+12)) // "  "
	_ = e.BsrW(lblLoadFile)

	// 6. Enable 32X adapter (ADEN=1, REN=1, FM=0) and bootstrap Stage-1 SH-2
	// DREQ receiver via the official Sega 32X CD BIOS protocol ("_CD_" in COMM0/1
	// + IPL header at 0x00840018 -> 0x24000018), then stream SH2.BIN from Word RAM
	// ($00200000) into SH-2 SDRAM (0x06000000) over the 68K-to-SH2 DREQ FIFO.
	stage1Code, masterOff, slaveOff, err := emitS32XCDStage1Stub()
	if err != nil {
		return nil, fmt.Errorf("rom: emit 32X CD Stage-1 SH-2 DREQ receiver: %w", err)
	}
	stage1PaddedLen := alignUp32(uint32(len(stage1Code)), 4)

	_ = e.Move(m68k.SizeW, m68k.Imm(0x0003), m68k.AbsL(S32XAdapterCtrlMain))

	// Write 32X CD BIOS IPL header at 0x00840018 (FM=0):
	//   +0x00: dst        = S32XCDStage1SDRAMAddr (0x2603FC00)
	//   +0x04: len        = stage1PaddedLen
	//   +0x08: masterPC   = S32XCDStage1SDRAMAddr + masterOff
	//   +0x0C: slavePC    = S32XCDStage1SDRAMAddr + slaveOff
	//   +0x10: masterVBR  = S32XCDStage1SDRAMAddr
	//   +0x14: slaveVBR   = S32XCDStage1SDRAMAddr
	//   +0x20: Stage-1 SH-2 machine code (copied by 32X CD BIOS into SDRAM)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(S32XCDMainFBBase+0x18), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.Imm(S32XCDStage1SDRAMAddr), m68k.PostInc(m68k.A0))
	_ = e.Move(m68k.SizeL, m68k.Imm(stage1PaddedLen), m68k.PostInc(m68k.A0))
	_ = e.Move(m68k.SizeL, m68k.Imm(S32XCDStage1SDRAMAddr+masterOff), m68k.PostInc(m68k.A0))
	_ = e.Move(m68k.SizeL, m68k.Imm(S32XCDStage1SDRAMAddr+slaveOff), m68k.PostInc(m68k.A0))
	_ = e.Move(m68k.SizeL, m68k.Imm(S32XCDStage1SDRAMAddr), m68k.PostInc(m68k.A0))
	_ = e.Move(m68k.SizeL, m68k.Imm(S32XCDStage1SDRAMAddr), m68k.PostInc(m68k.A0))
	_ = e.Clr(m68k.SizeL, m68k.PostInc(m68k.A0))
	_ = e.Clr(m68k.SizeL, m68k.PostInc(m68k.A0))

	lblStage1Data := e.NewLabel()
	_ = e.LeaPC(lblStage1Data, m68k.A1)
	_ = e.Move(m68k.SizeW, m68k.Imm(stage1PaddedLen/2-1), m68k.Dn(m68k.D0))
	lblCopyStage1 := e.NewLabel()
	_ = e.Bind(lblCopyStage1)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A1), m68k.PostInc(m68k.A0))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblCopyStage1)

	// Trigger 32X CD BIOS IPL by writing "_CD_" to COMM0/1 and wait for BIOS
	// "M_OK" (COMM0/1) and "S_OK" (COMM2/3), then clear COMM0..3 to start DREQ.
	_ = e.Move(m68k.SizeL, m68k.Imm(S32XCDMagicCD), m68k.AbsL(S32XCommBaseMain))
	waitBIOSMaster := e.NewLabel()
	waitBIOSSlave := e.NewLabel()
	_ = e.Bind(waitBIOSMaster)
	_ = e.Move(m68k.SizeL, m68k.AbsL(S32XCommBaseMain), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeL, S32XHandshakeMasterOK, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, waitBIOSMaster)

	_ = e.Bind(waitBIOSSlave)
	_ = e.Move(m68k.SizeL, m68k.AbsL(S32XCommBaseMain+4), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeL, S32XHandshakeSlaveOK, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, waitBIOSSlave)

	// Read exact payload length from SH2.BIN header (+0x18) if non-zero, else D2.
	_ = e.Move(m68k.SizeL, m68k.AbsL(SegaCDWordRAMMain2M+0x18), m68k.Dn(m68k.D3))
	lblHaveLen := e.NewLabel()
	_ = e.Tst(m68k.SizeL, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondNE, lblHaveLen)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D2), m68k.Dn(m68k.D3))
	_ = e.Bind(lblHaveLen)

	// Word count = (payloadBytes + 1) >> 1. Publish 32-bit word count in COMM4/5
	// and clear COMM6 (burst doorbell) before clearing BIOS M_OK/S_OK.
	_ = e.AddQ(m68k.SizeL, 1, m68k.Dn(m68k.D3))
	_ = e.LsrImm(m68k.SizeL, 1, m68k.D3)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D3), m68k.AbsL(S32XCommBaseMain+8))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(S32XCommBaseMain+12))

	// Clear BIOS M_OK/S_OK so Stage-1 Master enters its DREQ receive loop.
	_ = e.Clr(m68k.SizeL, m68k.AbsL(S32XCommBaseMain))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(S32XCommBaseMain+4))

	// Program static DREQ Src/Dst, then stream D3.L 16-bit words from Word RAM
	// ($00200000) to DREQ FIFO ($A15112) in <= s32xcdDREQMaxChunk (32,768-word /
	// 64 KB) DREQ transactions so the 16-bit DREQLen register never wraps around
	// for SH2.BIN >= 128 KB. Within each chunk, push 4-word bursts synchronized
	// via COMM6 (matching the 4-word hardware FIFO).
	_ = e.Move(m68k.SizeL, m68k.Imm(SegaCDWordRAMMain2M), m68k.AbsL(S32XCDMainDREQSrc))
	_ = e.Move(m68k.SizeL, m68k.Imm(sh2.CachedSDRAMBase), m68k.AbsL(S32XCDMainDREQDst))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(SegaCDWordRAMMain2M), m68k.A0)

	lblChunkLoop := e.NewLabel()
	lblChunkCap := e.NewLabel()
	lblBurstLoop := e.NewLabel()
	lblBurstCap := e.NewLabel()
	lblPushWord := e.NewLabel()
	lblWaitDrain := e.NewLabel()

	_ = e.Bind(lblChunkLoop)
	_ = e.Move(m68k.SizeL, m68k.Imm(s32xcdDREQMaxChunk), m68k.Dn(m68k.D6))
	_ = e.Cmp(m68k.SizeL, m68k.Dn(m68k.D6), m68k.D3)
	_ = e.BccS(m68k.CondHS, lblChunkCap)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D3), m68k.Dn(m68k.D6))
	_ = e.Bind(lblChunkCap)
	_ = e.Sub(m68k.SizeL, m68k.Dn(m68k.D6), m68k.Dn(m68k.D3))

	// Arm DREQ for D6.W words (1..0x8000): reset 68S=0, set DREQLen, set 68S=1.
	_ = e.Clr(m68k.SizeW, m68k.AbsL(S32XCDMainDREQCtrl))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D6), m68k.AbsL(S32XCDMainDREQLen))
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0004), m68k.AbsL(S32XCDMainDREQCtrl))

	_ = e.Bind(lblBurstLoop)
	_ = e.MoveQ(4, m68k.D4)
	_ = e.Cmp(m68k.SizeL, m68k.Dn(m68k.D4), m68k.D6)
	_ = e.BccS(m68k.CondHS, lblBurstCap)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D6), m68k.Dn(m68k.D4))
	_ = e.Bind(lblBurstCap)
	// Push D4 (1..4) words into DREQ FIFO ($A15112).
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D4), m68k.Dn(m68k.D5))
	_ = e.SubQ(m68k.SizeW, 1, m68k.Dn(m68k.D5))
	_ = e.Bind(lblPushWord)
	_ = e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.AbsL(S32XCDMainDREQFIFO))
	_ = e.DBcc(m68k.CondRA, m68k.D5, lblPushWord)
	// Signal Master SH-2 with burst word count in COMM6 and wait for COMM6 == 0.
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D4), m68k.AbsL(S32XCommBaseMain+12))
	_ = e.Bind(lblWaitDrain)
	_ = e.Tst(m68k.SizeW, m68k.AbsL(S32XCommBaseMain+12))
	_ = e.BccS(m68k.CondNE, lblWaitDrain)
	_ = e.Sub(m68k.SizeL, m68k.Dn(m68k.D4), m68k.Dn(m68k.D6))
	_ = e.BccS(m68k.CondNE, lblBurstLoop)

	_ = e.Tst(m68k.SizeL, m68k.Dn(m68k.D3))
	_ = e.BccS(m68k.CondNE, lblChunkLoop)

	// Clear 68S after streaming completes.
	_ = e.Clr(m68k.SizeW, m68k.AbsL(S32XCDMainDREQCtrl))

	// 7. Complete SH2.BIN Master ("M_OK" in COMM0/1) and Slave ("S_OK" in COMM2/3)
	// handshake, assert FM=1 (0x8003), and clear COMM0..3.
	waitMaster := e.NewLabel()
	waitSlave := e.NewLabel()
	_ = e.Bind(waitMaster)
	_ = e.Move(m68k.SizeL, m68k.AbsL(S32XCommBaseMain), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeL, S32XHandshakeMasterOK, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, waitMaster)

	_ = e.Bind(waitSlave)
	_ = e.Move(m68k.SizeL, m68k.AbsL(S32XCommBaseMain+4), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeL, S32XHandshakeSlaveOK, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondNE, waitSlave)

	_ = e.Move(m68k.SizeW, m68k.Imm(0x8003), m68k.AbsL(S32XAdapterCtrlMain))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(S32XCommBaseMain))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(S32XCommBaseMain+4))

	// 8. Load "MAIN.BIN    " into Word RAM 2M ($00200000) and jump to $00200000.
	_ = e.Move(m68k.SizeW, m68k.Imm(0x4D41), m68k.AbsL(scdMainCOMCMD0+2))  // "MA"
	_ = e.Move(m68k.SizeW, m68k.Imm(0x494E), m68k.AbsL(scdMainCOMCMD0+4))  // "IN"
	_ = e.Move(m68k.SizeW, m68k.Imm(0x2E42), m68k.AbsL(scdMainCOMCMD0+6))  // ".B"
	_ = e.Move(m68k.SizeW, m68k.Imm(0x494E), m68k.AbsL(scdMainCOMCMD0+8))  // "IN"
	_ = e.Move(m68k.SizeW, m68k.Imm(0x2020), m68k.AbsL(scdMainCOMCMD0+10)) // "  "
	_ = e.Move(m68k.SizeW, m68k.Imm(0x2020), m68k.AbsL(scdMainCOMCMD0+12)) // "  "
	_ = e.BsrW(lblLoadFile)

	_ = e.Jmp(m68k.AbsL(SegaCDWordRAMMain2M))

	// Embedded Stage-1 SH-2 DREQ receiver machine code (padded to 4-byte boundary).
	_ = e.Bind(lblStage1Data)
	stage1Padded := make([]byte, stage1PaddedLen)
	copy(stage1Padded, stage1Code)
	_ = e.EmitBytes(stage1Padded)

	// --- Subroutine: lblLoadFile ---
	// Expects 12-byte uppercase filename in scdMainCOMCMD0+2..+13.
	// Returns D2.L = file byte size, with file loaded into Word RAM 2M ($200000)
	// and owned by Main-68K (RET=1). Halts on error.
	_ = e.Bind(lblLoadFile)
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(SCDCmdFindFile)), m68k.AbsL(scdMainCOMCMD0))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x02), m68k.AbsL(scdMainCommMainFlag))

	waitFindDone := e.NewLabel()
	_ = e.Bind(waitFindDone)
	_ = e.CmpI(m68k.SizeB, 0x02, m68k.AbsL(scdMainCommSubFlag))
	_ = e.BccS(m68k.CondNE, waitFindDone)

	_ = e.Move(m68k.SizeW, m68k.AbsL(scdMainCOMSTAT0), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdMainCOMSTAT0+2), m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdMainCOMSTAT0+6), m68k.Dn(m68k.D2))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdMainCommMainFlag))

	waitFindIdle := e.NewLabel()
	_ = e.Bind(waitFindIdle)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdMainCommSubFlag))
	_ = e.BccS(m68k.CondNE, waitFindIdle)

	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = e.BccW(m68k.CondNE, haltErr)
	_ = e.Tst(m68k.SizeL, m68k.Dn(m68k.D2))
	_ = e.BccW(m68k.CondEQ, haltErr)

	// Save exact byte size in D4, compute sector count in D2 = (D2 + 2047) >> 11.
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D2), m68k.Dn(m68k.D4))
	_ = e.AddI(m68k.SizeL, ISOSectorSize-1, m68k.Dn(m68k.D2))
	_ = e.LsrImm(m68k.SizeL, 8, m68k.D2)
	_ = e.LsrImm(m68k.SizeL, 3, m68k.D2)

	// Hand Word RAM 2M to Sub-CPU (DMNA=1, wait RET==0).
	_ = e.BsetImm(1, m68k.AbsL(scdMainMemModeByte))
	waitSubOwnsWR := e.NewLabel()
	_ = e.Bind(waitSubOwnsWR)
	_ = e.BtstImm(0, m68k.AbsL(scdMainMemModeByte))
	_ = e.BccS(m68k.CondNE, waitSubOwnsWR)

	// Send CMD_READ_SECTORS (0x0020): LBA=D1, count=D2.W, Word RAM offset=0.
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
	_ = e.BccW(m68k.CondNE, haltErr)

	// Wait for Sub-CPU to return Word RAM 2M to Main-CPU (RET==1).
	waitMainOwnsWR := e.NewLabel()
	_ = e.Bind(waitMainOwnsWR)
	_ = e.BtstImm(0, m68k.AbsL(scdMainMemModeByte))
	_ = e.BccS(m68k.CondEQ, waitMainOwnsWR)

	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D4), m68k.Dn(m68k.D2))
	_ = e.Rts()

	// --- Missing-32X Fallback Screen ("SEGA 32X REQUIRED") ---
	_ = e.Bind(lblNo32X)
	emitS32XRequiredScreen(e)

	// Error / fallback halt loop.
	_ = e.Bind(haltErr)
	_ = e.MoveToSR(m68k.Imm(0x2700))
	_ = e.Stop(0x2700)
	_ = e.BraS(haltErr)

	code, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: 32X CD IP encode error: %w", err)
	}
	return code, nil
}

// emitS32XRequiredScreen emits pure 68000 Mega Drive VDP code that renders a
// clean "SEGA 32X REQUIRED" notice screen when a 32X CD disc is booted on bare
// Sega CD hardware without a 32X expansion attached.
func emitS32XRequiredScreen(e *m68k.Emitter) {
	// Read VDP control port to reset command latch.
	_ = e.MoveA(m68k.SizeL, m68k.Imm(s32xcdVDPCtrlPort), m68k.A5)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(s32xcdVDPDataPort), m68k.A6)
	_ = e.Tst(m68k.SizeW, m68k.Ind(m68k.A5))

	// Program standard Mega Drive H40 (320x224) VDP registers with display OFF while loading.
	vdpRegs := [][2]uint8{
		{0x00, 0x04}, // Mode 1: HInt off, normal palette
		{0x01, 0x04}, // Mode 2: Display OFF, VInt OFF, DMA OFF, V28 (224px)
		{0x02, 0x30}, // Plane A nametable = $C000
		{0x03, 0x3C}, // Window nametable  = $F000
		{0x04, 0x07}, // Plane B nametable = $E000
		{0x05, 0x78}, // Sprite table      = $F000
		{0x07, 0x00}, // Background color  = palette 0, index 0
		{0x0B, 0x00}, // Full screen scroll
		{0x0C, 0x81}, // H40 (320px wide)
		{0x0D, 0x3F}, // HScroll table     = $FC00
		{0x0F, 0x02}, // Auto-increment    = 2 bytes
		{0x10, 0x01}, // Plane size        = 64x32 cells
		{0x11, 0x00}, // Window H = 0
		{0x12, 0x00}, // Window V = 0
	}
	for _, r := range vdpRegs {
		cmd := uint32(0x8000 | (uint16(r[0]) << 8) | uint16(r[1]))
		_ = e.Move(m68k.SizeW, m68k.Imm(cmd), m68k.Ind(m68k.A5))
	}

	// Write CRAM palette 0 (BGR333: 0000 BBB0 GGG0 RRR0).
	// Index 0: deep Sega navy (#002266 -> 0x0620)
	// Index 1: crisp white    (#EEEEEE -> 0x0EEE)
	// Index 2: Sega cyan      (#00EEEE -> 0x0EE0)
	// Index 3: soft sky blue  (#66CCEE -> 0x0EC6)
	// Index 4: dark box fill  (#000044 -> 0x0400)
	_ = e.Move(m68k.SizeL, m68k.Imm(0xC0000000), m68k.Ind(m68k.A5))
	for _, col := range []uint32{0x0620, 0x0EEE, 0x0EE0, 0x0EC6, 0x0400} {
		_ = e.Move(m68k.SizeW, m68k.Imm(col), m68k.Ind(m68k.A6))
	}

	// Clear VSRAM (2 words = 0).
	_ = e.Move(m68k.SizeL, m68k.Imm(0x40000010), m68k.Ind(m68k.A5))
	_ = e.Clr(m68k.SizeL, m68k.Ind(m68k.A6))

	// Clear VRAM ($0000..$FFFF: 16384 longwords = 64 KB).
	_ = e.Move(m68k.SizeL, m68k.Imm(0x40000000), m68k.Ind(m68k.A5))
	_ = e.Move(m68k.SizeW, m68k.Imm(16384-1), m68k.Dn(m68k.D0))
	lblClearVRAM := e.NewLabel()
	_ = e.Bind(lblClearVRAM)
	_ = e.Clr(m68k.SizeL, m68k.Ind(m68k.A6))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblClearVRAM)

	// Load solid fill tile (tile 1 = color 4 dark navy) and border tile (tile 2 = color 2 cyan)
	// and 1bpp->4bpp 8x8 bitmap font (tiles 3..3+len(glyphs)-1) at VRAM $0020+.
	lblFontData := e.NewLabel()
	lblAfterData := e.NewLabel()

	// VRAM write at $0020 (tile 1).
	_ = e.Move(m68k.SizeL, m68k.Imm(0x40200000), m68k.Ind(m68k.A5))
	// Tile 1: solid color 4 (0x44444444 x 8 rows).
	_ = e.Move(m68k.SizeL, m68k.Imm(0x44444444), m68k.Dn(m68k.D0))
	for i := 0; i < 8; i++ {
		_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Ind(m68k.A6))
	}
	// Tile 2: cyan frame tile (top/bottom cyan bars, dark box interior).
	_ = e.Move(m68k.SizeL, m68k.Imm(0x22222222), m68k.Ind(m68k.A6))
	_ = e.Move(m68k.SizeL, m68k.Imm(0x22222222), m68k.Ind(m68k.A6))
	for i := 0; i < 4; i++ {
		_ = e.Move(m68k.SizeL, m68k.Imm(0x44444444), m68k.Ind(m68k.A6))
	}
	_ = e.Move(m68k.SizeL, m68k.Imm(0x22222222), m68k.Ind(m68k.A6))
	_ = e.Move(m68k.SizeL, m68k.Imm(0x22222222), m68k.Ind(m68k.A6))

	// Expand 1bpp font table (each byte = 8 pixels -> 1 longword in 4bpp, fg=1 white, bg=4 dark box).
	_ = e.LeaPC(lblFontData, m68k.A0)
	_ = e.Move(m68k.SizeW, m68k.Imm(uint32(len(s32xFallbackGlyphs)*8-1)), m68k.Dn(m68k.D2))
	lblRowLoop := e.NewLabel()
	lblBitLoop := e.NewLabel()
	lblBitZero := e.NewLabel()
	lblBitNext := e.NewLabel()
	_ = e.Bind(lblRowLoop)
	_ = e.Move(m68k.SizeB, m68k.PostInc(m68k.A0), m68k.Dn(m68k.D0))
	_ = e.MoveQ(0, m68k.D1)
	_ = e.MoveQ(7, m68k.D3)
	_ = e.Bind(lblBitLoop)
	_ = e.LslImm(m68k.SizeL, 4, m68k.D1)
	_ = e.Add(m68k.SizeB, m68k.Dn(m68k.D0), m68k.Dn(m68k.D0)) // MSB -> C
	_ = e.BccS(m68k.CondCC, lblBitZero)
	_ = e.OrI(m68k.SizeL, 1, m68k.Dn(m68k.D1)) // fg = color 1 (white)
	_ = e.BraS(lblBitNext)
	_ = e.Bind(lblBitZero)
	_ = e.OrI(m68k.SizeL, 4, m68k.Dn(m68k.D1)) // bg = color 4 (dark box)
	_ = e.Bind(lblBitNext)
	_ = e.DBcc(m68k.CondRA, m68k.D3, lblBitLoop)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.Ind(m68k.A6))
	_ = e.DBcc(m68k.CondRA, m68k.D2, lblRowLoop)

	// Draw framed box on Plane A ($C000, stride 64 cells = 128 bytes per row):
	// Rows 8..19, columns 4..35 (32 columns wide).
	vdpVRAMWriteCmd := func(addr uint16) uint32 {
		lo := uint32(addr & 0x3FFF)
		hi := uint32((addr >> 14) & 0x03)
		return 0x40000000 | (lo << 16) | hi
	}
	for row := 8; row <= 19; row++ {
		addr := uint16(0xC000 + row*128 + 4*2)
		_ = e.Move(m68k.SizeL, m68k.Imm(vdpVRAMWriteCmd(addr)), m68k.Ind(m68k.A5))
		tile := uint32(1)
		if row == 8 || row == 19 {
			tile = 2
		}
		_ = e.MoveQ(31, m68k.D0)
		lblFillRow := e.NewLabel()
		_ = e.Bind(lblFillRow)
		_ = e.Move(m68k.SizeW, m68k.Imm(tile), m68k.Ind(m68k.A6))
		_ = e.DBcc(m68k.CondRA, m68k.D0, lblFillRow)
	}

	// Render the three centered notice lines on Plane A.
	lines := []struct {
		row  int
		col  int
		text string
	}{
		{11, 11, "SEGA 32X REQUIRED"},
		{14, 7, "PLEASE ATTACH THE SEGA 32X"},
		{16, 6, "EXPANSION TO PLAY THIS DISC"},
	}
	for _, ln := range lines {
		addr := uint16(0xC000 + ln.row*128 + ln.col*2)
		_ = e.Move(m68k.SizeL, m68k.Imm(vdpVRAMWriteCmd(addr)), m68k.Ind(m68k.A5))
		for i := 0; i < len(ln.text); i++ {
			tile := s32xFallbackTileIndex(ln.text[i])
			_ = e.Move(m68k.SizeW, m68k.Imm(uint32(tile)), m68k.Ind(m68k.A6))
		}
	}

	// Turn Mega Drive VDP display ON (reg 1 = 0x44: Display ON, V28, VInt OFF).
	_ = e.Move(m68k.SizeW, m68k.Imm(0x8144), m68k.Ind(m68k.A5))
	_ = e.BraW(lblAfterData)

	// Embedded 1bpp 8x8 glyph bitmaps (A-Z, 0-9, space).
	_ = e.Bind(lblFontData)
	for _, g := range s32xFallbackGlyphs {
		_ = e.EmitBytes(g[:])
	}
	_ = e.Bind(lblAfterData)
}

// s32xFallbackTileIndex maps an ASCII character to its VRAM tile index
// (tile 1 = box fill, tile 3+ = font glyphs).
func s32xFallbackTileIndex(ch byte) uint16 {
	switch {
	case ch == ' ':
		return 1
	case ch >= 'A' && ch <= 'Z':
		return uint16(3 + (ch - 'A'))
	case ch >= '0' && ch <= '9':
		return uint16(3 + 26 + (ch - '0'))
	default:
		return 1
	}
}

// s32xFallbackGlyphs holds compact 8x8 1bpp bitmap glyphs for A..Z and 0..9.
var s32xFallbackGlyphs = [36][8]byte{
	// A..Z
	{0x3C, 0x66, 0x66, 0x7E, 0x66, 0x66, 0x66, 0x00}, // A
	{0x7C, 0x66, 0x66, 0x7C, 0x66, 0x66, 0x7C, 0x00}, // B
	{0x3C, 0x66, 0x60, 0x60, 0x60, 0x66, 0x3C, 0x00}, // C
	{0x78, 0x6C, 0x66, 0x66, 0x66, 0x6C, 0x78, 0x00}, // D
	{0x7E, 0x60, 0x60, 0x78, 0x60, 0x60, 0x7E, 0x00}, // E
	{0x7E, 0x60, 0x60, 0x78, 0x60, 0x60, 0x60, 0x00}, // F
	{0x3C, 0x66, 0x60, 0x6E, 0x66, 0x66, 0x3E, 0x00}, // G
	{0x66, 0x66, 0x66, 0x7E, 0x66, 0x66, 0x66, 0x00}, // H
	{0x3C, 0x18, 0x18, 0x18, 0x18, 0x18, 0x3C, 0x00}, // I
	{0x1E, 0x0C, 0x0C, 0x0C, 0x6C, 0x6C, 0x38, 0x00}, // J
	{0x66, 0x6C, 0x78, 0x70, 0x78, 0x6C, 0x66, 0x00}, // K
	{0x60, 0x60, 0x60, 0x60, 0x60, 0x60, 0x7E, 0x00}, // L
	{0x63, 0x77, 0x7F, 0x6B, 0x63, 0x63, 0x63, 0x00}, // M
	{0x66, 0x76, 0x7E, 0x7E, 0x6E, 0x66, 0x66, 0x00}, // N
	{0x3C, 0x66, 0x66, 0x66, 0x66, 0x66, 0x3C, 0x00}, // O
	{0x7C, 0x66, 0x66, 0x7C, 0x60, 0x60, 0x60, 0x00}, // P
	{0x3C, 0x66, 0x66, 0x66, 0x6A, 0x6C, 0x36, 0x00}, // Q
	{0x7C, 0x66, 0x66, 0x7C, 0x6C, 0x66, 0x66, 0x00}, // R
	{0x3C, 0x66, 0x60, 0x3C, 0x06, 0x66, 0x3C, 0x00}, // S
	{0x7E, 0x18, 0x18, 0x18, 0x18, 0x18, 0x18, 0x00}, // T
	{0x66, 0x66, 0x66, 0x66, 0x66, 0x66, 0x3C, 0x00}, // U
	{0x66, 0x66, 0x66, 0x66, 0x66, 0x3C, 0x18, 0x00}, // V
	{0x63, 0x63, 0x63, 0x6B, 0x7F, 0x77, 0x63, 0x00}, // W
	{0x66, 0x66, 0x3C, 0x18, 0x3C, 0x66, 0x66, 0x00}, // X
	{0x66, 0x66, 0x66, 0x3C, 0x18, 0x18, 0x18, 0x00}, // Y
	{0x7E, 0x06, 0x0C, 0x18, 0x30, 0x60, 0x7E, 0x00}, // Z
	// 0..9
	{0x3C, 0x66, 0x6E, 0x76, 0x66, 0x66, 0x3C, 0x00}, // 0
	{0x18, 0x38, 0x18, 0x18, 0x18, 0x18, 0x7E, 0x00}, // 1
	{0x3C, 0x66, 0x06, 0x1C, 0x30, 0x60, 0x7E, 0x00}, // 2
	{0x3C, 0x66, 0x06, 0x1C, 0x06, 0x66, 0x3C, 0x00}, // 3
	{0x0C, 0x1C, 0x3C, 0x6C, 0x7E, 0x0C, 0x0C, 0x00}, // 4
	{0x7E, 0x60, 0x7C, 0x06, 0x06, 0x66, 0x3C, 0x00}, // 5
	{0x3C, 0x60, 0x7C, 0x66, 0x66, 0x66, 0x3C, 0x00}, // 6
	{0x7E, 0x66, 0x0C, 0x18, 0x18, 0x18, 0x18, 0x00}, // 7
	{0x3C, 0x66, 0x66, 0x3C, 0x66, 0x66, 0x3C, 0x00}, // 8
	{0x3C, 0x66, 0x66, 0x3E, 0x06, 0x66, 0x3C, 0x00}, // 9
}

// emitS32XCDStage1Stub emits the compact (~160 B) SDRAM-resident Stage-1 SH-2
// DREQ receiver copied by the 32X CD BIOS IPL to S32XCDStage1SDRAMAddr
// (0x2603FC00). Master drains SH2.BIN from the 68K-to-SH2 DREQ FIFO into
// SDRAM 0x26000000+, loads MasterVBR, wakes Slave via COMM4=0xCAFE, and jumps
// to MasterPC. Slave loads SlaveVBR and jumps to SlavePC.
func emitS32XCDStage1Stub() ([]byte, uint32, uint32, error) {
	e := sh2.NewEmitter()

	// --- Master SH-2 Stage-1 DREQ Receiver ---
	masterLbl := e.NewLabel()
	e.Bind(masterLbl)

	// 1. Wait for 68K to clear BIOS "M_OK" in COMM0 (0x20004020).
	e.EmitLoadConst32(sh2.R1, sh2.CommRegBase)
	waitClear := e.NewLabel()
	e.Bind(waitClear)
	e.EmitPinned(sh2.EncMovWLoad(sh2.R1, sh2.R0))
	e.EmitPinned(sh2.EncTst(sh2.R0, sh2.R0))
	e.EmitBF(waitClear)

	// 2. Read 32-bit word count from COMM4/5 (0x20004028) into R3.
	e.EmitLoadConst32(sh2.R1, sh2.CommRegBase+8)
	e.EmitPinned(sh2.EncMovLLoad(sh2.R1, sh2.R3))

	// 3. Drain R3 16-bit words from SH2DREQFIFO (0x20004012) into 0x26000000+
	// in 4-word bursts synchronized via COMM6 (0x2000402C). Using COMM6 avoids
	// hanging on emulators (e.g. PicoDrive) that leave SH2DREQCtrl bit 14 set
	// in CPU-write DREQ FIFO mode while respecting the 4-word hardware FIFO.
	e.EmitLoadConst32(sh2.R2, sh2.UncachedSDRAMBase)
	e.EmitLoadConst32(sh2.R4, sh2.CommRegBase+12) // COMM6 burst count
	e.EmitLoadConst32(sh2.R5, 0x20004012)         // SH2DREQFIFO
	burstLoop := e.NewLabel()
	waitBurst := e.NewLabel()
	drainLoop := e.NewLabel()
	e.Bind(burstLoop)
	e.Bind(waitBurst)
	e.EmitPinned(sh2.EncMovWLoad(sh2.R4, sh2.R6))
	e.EmitPinned(sh2.EncExtUW(sh2.R6, sh2.R6))
	e.EmitPinned(sh2.EncTst(sh2.R6, sh2.R6))
	e.EmitBT(waitBurst) // T=1 when COMM6 == 0
	// Save burst count in R7, drain R6 words from DREQFIFO to @R2.
	e.EmitPinned(sh2.EncMov(sh2.R6, sh2.R7))
	e.Bind(drainLoop)
	e.EmitPinned(sh2.EncMovWLoad(sh2.R5, sh2.R0))
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R2))
	e.EmitPinned(sh2.EncAddImm(2, sh2.R2))
	e.EmitPinned(sh2.EncDT(sh2.R6))
	e.EmitBF(drainLoop)
	// Ack burst by clearing COMM6 = 0, then R3 -= R7.
	e.EmitPinned(sh2.EncMovImm(0, sh2.R0))
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R4))
	e.EmitPinned(sh2.EncSub(sh2.R7, sh2.R3))
	e.EmitPinned(sh2.EncTst(sh2.R3, sh2.R3))
	e.EmitBF(burstLoop)

	// 5. Load MasterVBR (0x26000028) and MasterPC (0x26000020), wake Slave via
	// COMM4=0xCAFE, and jump to SH2.BIN MasterPC.
	e.EmitLoadConst32(sh2.R8, sh2.UncachedSDRAMBase)
	e.EmitPinned(sh2.EncMovLLoadDisp(0x28/4, sh2.R8, sh2.R0))
	e.EmitPinned(sh2.EncLdcVBR(sh2.R0))
	e.EmitPinned(sh2.EncMovLLoadDisp(0x20/4, sh2.R8, sh2.R9))
	e.EmitLoadConst32(sh2.R1, sh2.CommRegBase+8)
	e.EmitLoadConst32(sh2.R0, 0x0000CAFE)
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R1))
	e.EmitJMP(sh2.R9)

	// --- Slave SH-2 Stage-1 Receiver ---
	slaveLbl := e.NewLabel()
	e.Bind(slaveLbl)

	e.EmitLoadConst32(sh2.R1, sh2.CommRegBase+8)
	e.EmitLoadConst32(sh2.R2, 0x0000CAFE)
	waitSlaveGo := e.NewLabel()
	e.Bind(waitSlaveGo)
	e.EmitPinned(sh2.EncMovWLoad(sh2.R1, sh2.R0))
	e.EmitPinned(sh2.EncExtUW(sh2.R0, sh2.R0))
	e.EmitPinned(sh2.EncCmpEq(sh2.R2, sh2.R0))
	e.EmitBF(waitSlaveGo)

	// Clear COMM4/5 (0x20004028) before entering SH2.BIN.
	e.EmitPinned(sh2.EncMovImm(0, sh2.R0))
	e.EmitPinned(sh2.EncMovLStore(sh2.R0, sh2.R1))

	// Load SlaveVBR (0x2600002C) and SlavePC (0x26000024), jump to SH2.BIN SlavePC.
	e.EmitLoadConst32(sh2.R8, sh2.UncachedSDRAMBase)
	e.EmitPinned(sh2.EncMovLLoadDisp(0x2C/4, sh2.R8, sh2.R0))
	e.EmitPinned(sh2.EncLdcVBR(sh2.R0))
	e.EmitPinned(sh2.EncMovLLoadDisp(0x24/4, sh2.R8, sh2.R9))
	e.EmitJMP(sh2.R9)

	code, labels, _, err := e.Finalize(sh2.SecCode)
	if err != nil {
		return nil, 0, 0, err
	}
	return code, labels[masterLbl], labels[slaveLbl], nil
}

// Parse32XCDSH2Header validates and decodes the 64-byte CH32 header at the
// start of an SH2.BIN image.
func Parse32XCDSH2Header(bin []byte) (masterPC, slavePC, masterVBR, slaveVBR, payloadLen uint32, err error) {
	if uint32(len(bin)) < S32XCDSH2HeaderSize {
		return 0, 0, 0, 0, 0, fmt.Errorf("rom: SH2.BIN too small (%d B, need >= %d B)", len(bin), S32XCDSH2HeaderSize)
	}
	magic := binary.BigEndian.Uint32(bin[0x10:0x14])
	if magic != S32XCDSH2Magic {
		return 0, 0, 0, 0, 0, fmt.Errorf("rom: invalid SH2.BIN magic 0x%08X (want 0x%08X)", magic, S32XCDSH2Magic)
	}
	payloadLen = binary.BigEndian.Uint32(bin[0x18:0x1C])
	masterPC = binary.BigEndian.Uint32(bin[0x20:0x24])
	slavePC = binary.BigEndian.Uint32(bin[0x24:0x28])
	masterVBR = binary.BigEndian.Uint32(bin[0x28:0x2C])
	slaveVBR = binary.BigEndian.Uint32(bin[0x2C:0x30])
	return masterPC, slavePC, masterVBR, slaveVBR, payloadLen, nil
}
