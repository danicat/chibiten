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
	"strings"

	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/arch/sh2"
	"github.com/danicat/chibiten/internal/ir"
)

// Sega 32X hardware memory map, boot handshake, and MARS boot header constants
// (Specification 06 Sections 1.3 and 2.1).
const (
	S32XBootStubOffset    = uint32(0x000200)
	S32XBootStubMaxSize   = uint32(0x0001C0) // 0x000200..0x0003BF (448 bytes)
	S32XMarsHeaderOffset  = uint32(0x0003C0)
	S32XMarsHeaderSize    = uint32(0x000040) // 0x0003C0..0x0003FF (64 bytes)
	S32XPayloadOffset     = uint32(0x000400)
	S32XMarsIDAddr        = uint32(0x00A130EC) // Reads "MARS" when 32X hardware is present
	S32XAdapterCtrlMain   = uint32(0x00A15100) // 68K Adapter Control (FM/REN/RES/ADEN)
	S32XCommBaseMain      = uint32(0x00A15120) // 68K COMM0..COMM7 base
	S32XVDPBaseMain       = uint32(0x00A15180) // 68K 32X VDP base (when FM=0)
	S32XROMWindow68k      = uint32(0x00880000) // 68K fixed 512 KB Cart ROM window (ADEN=1, RV=0)
	S32XROMWindow68kSize  = uint32(0x00080000) // 512 KB fixed 68K window
	S32XSH2ClockHz        = 23_011_000
	S32XSDRAMSize         = uint32(256 * 1024)
	S32XFramebufferSize   = uint32(128 * 1024)
	S32XPaletteCRAMColors = 256

	S32XMarsIDMagic       = uint32(0x4D415253) // "MARS"
	S32XHandshakeMasterOK = uint32(0x4D5F4F4B) // "M_OK" written to COMM0/COMM1
	S32XHandshakeSlaveOK  = uint32(0x535F4F4B) // "S_OK" written to COMM2/COMM3

	s32xHeaderConsoleName = "SEGA 32X        "
	s32xSH2VectorCount    = 128
	s32xSH2VectorSize     = s32xSH2VectorCount * 4 // 512 bytes (covers IRL 6..14 vectors 67..71 & DMAC vectors)
	s32xSH2CCRAddr        = uint32(0xFFFFFE92)     // SH7604 Cache Control Register
	s32xSH2AdapterCtrl    = uint32(0x20004000)     // SH-2 Adapter Control / Interrupt Mask (bit 7 = FM)
)

// S32XConfig describes inputs for building a bootable Sega 32X cartridge ROM (.32x).
// Callers may provide compiled units (Main68kUnit, MasterSH2Unit, SlaveSH2Unit)
// or raw machine-code byte slices (Main68kCode, MasterSH2, SlaveSH2). Omitted
// CPU cores receive a minimal idle unit so the M_OK/S_OK boot handshake always
// completes cleanly.
type S32XConfig struct {
	Copyright     string
	Title         string
	OverseasTitle string
	Serial        string
	Region        string
	ModuleName    string
	Version       uint32
	EnableSRAM    bool
	SRAMStart     uint32
	SRAMEnd       uint32

	Main68kUnit   *m68k.CompiledUnit
	MasterSH2Unit *sh2.CompiledUnit
	SlaveSH2Unit  *sh2.CompiledUnit

	// Optional raw machine-code fallbacks when CompiledUnit fields are nil.
	Main68kCode []byte
	MasterSH2   []byte
	SlaveSH2    []byte

	// Optional dual SH-2 SDRAM layout overrides.
	MasterStackBytes uint32
	SlaveStackBytes  uint32
	SharedSize       uint32
	SharedSymbols    map[string]uint32
}

// S32XBuildResult returns the packaged .32x ROM image alongside linked layout
// details for diagnostics and CLI reporting.
type S32XBuildResult struct {
	ROM         []byte
	Main68k     *m68k.LinkedImage
	SH2         *sh2.DualLinkedImage
	MasterPC    uint32
	SlavePC     uint32
	MasterVBR   uint32
	SlaveVBR    uint32
	SDRAMCopy   uint32
	Checksum    uint16
}

// Build32XROM builds a complete 64 KB-aligned, checksummed Sega 32X cartridge
// ROM image (.32x) with 68000 vector table, "SEGA 32X        " header,
// ICD/MARS 68000 boot stub, 0x0003C0 MARS boot header, and Master/Slave SH-2
// XIP boot stubs performing the M_OK/S_OK handshake.
func Build32XROM(cfg S32XConfig) ([]byte, error) {
	res, err := Build32XROMDetailed(cfg)
	if err != nil {
		return nil, err
	}
	return res.ROM, nil
}

// Build32XROMDetailed builds a bootable Sega 32X ROM and returns both the final
// ROM bytes and linked section/address metadata.
func Build32XROMDetailed(cfg S32XConfig) (*S32XBuildResult, error) {
	mainCU, mainStack, err := normalize32XMainUnit(cfg)
	if err != nil {
		return nil, err
	}
	masterCU, err := normalize32XSH2Unit(ir.ArchSH2Master, cfg.MasterSH2Unit, cfg.MasterSH2)
	if err != nil {
		return nil, err
	}
	slaveCU, err := normalize32XSH2Unit(ir.ArchSH2Slave, cfg.SlaveSH2Unit, cfg.SlaveSH2)
	if err != nil {
		return nil, err
	}

	// 1. Emit the 68000 ICD/MARS boot stub that lives at 0x000200..0x0003BF.
	hasHBlank := mainCU.HBlankSymbol != ""
	stub, err := emitS32X68kBootStub(len(mainCU.Data) > 0, mainCU.BSSSize > 0, hasHBlank)
	if err != nil {
		return nil, err
	}
	if uint32(len(stub.bytes)) > S32XBootStubMaxSize {
		return nil, fmt.Errorf("rom: 32X 68000 boot stub size %d exceeds 0x000200..0x0003BF budget (%d bytes)",
			len(stub.bytes), S32XBootStubMaxSize)
	}

	// 2. Link Main-68K code/rodata/data inside the fixed 512 KB $880000 window
	// starting immediately after the MARS boot header (ROM offset 0x000400).
	mainCodeBase := S32XROMWindow68k + S32XPayloadOffset
	linked68k, err := m68k.Link(mainCU, mainCodeBase, MDWRAMDataStart)
	if err != nil {
		return nil, fmt.Errorf("rom: link 32X Main-68K unit: %w", err)
	}
	if mainStack > 0 {
		if mainStack > mdMaxStackEstimate || linked68k.WRAMBSSBase+linked68k.BSSSize+mainStack > MDWRAMEnd {
			return nil, fmt.Errorf("rom: 32X Main-68K WRAM static (%d B) + stack (%d B) exceeds 64 KB WRAM",
				linked68k.WRAMBSSBase+linked68k.BSSSize-MDWRAMDataStart, mainStack)
		}
	}
	mainROMDataEnd := linked68k.ROMDataBase + uint32(len(linked68k.Data))
	if mainROMDataEnd > S32XROMWindow68k+S32XROMWindow68kSize {
		return nil, fmt.Errorf("rom: 32X Main-68K image end 0x%X exceeds fixed 512 KB $880000 window (limit 0x%X)",
			mainROMDataEnd, S32XROMWindow68k+S32XROMWindow68kSize)
	}

	// Patch Main-68K boot stub addresses (all inside $880000 window).
	binary.BigEndian.PutUint32(stub.bytes[stub.afterADENPatchOff:stub.afterADENPatchOff+4],
		S32XROMWindow68k+S32XBootStubOffset+uint32(stub.afterADENOff))
	if len(linked68k.Data) > 0 {
		if len(linked68k.Data)%2 != 0 {
			return nil, fmt.Errorf("rom: 32X Main-68K .data size %d is not 16-bit aligned", len(linked68k.Data))
		}
		binary.BigEndian.PutUint32(stub.bytes[stub.romDataOff:stub.romDataOff+4], linked68k.ROMDataBase)
		binary.BigEndian.PutUint32(stub.bytes[stub.wramDataOff:stub.wramDataOff+4], linked68k.WRAMDataBase)
		binary.BigEndian.PutUint16(stub.bytes[stub.dataCountOff:stub.dataCountOff+2], uint16(len(linked68k.Data)/2-1))
	}
	if linked68k.BSSSize > 0 {
		if linked68k.BSSSize%2 != 0 {
			return nil, fmt.Errorf("rom: 32X Main-68K .bss size %d is not 16-bit aligned", linked68k.BSSSize)
		}
		binary.BigEndian.PutUint32(stub.bytes[stub.wramBSSOff:stub.wramBSSOff+4], linked68k.WRAMBSSBase)
		binary.BigEndian.PutUint16(stub.bytes[stub.bssCountOff:stub.bssCountOff+2], uint16(linked68k.BSSSize/2-1))
	}
	binary.BigEndian.PutUint32(stub.bytes[stub.entryOff:stub.entryOff+4], linked68k.EntryAddr)
	if hasHBlank {
		binary.BigEndian.PutUint32(stub.bytes[stub.hblankCallOff:stub.hblankCallOff+4], linked68k.HBlankAddr)
	}

	// 3. Link Master and Slave SH-2 units XIP in cached Cart ROM (0x02000000+)
	// immediately after the Main-68K payload (4-byte aligned).
	sh2ROMOff := alignUp32(mainROMDataEnd-S32XROMWindow68k, 4)
	sh2Linked, err := sh2.LinkDual(masterCU, slaveCU, sh2.DualLinkConfig{
		CodeBase:         sh2.CachedROMBase + sh2ROMOff,
		CodeMaxEnd:       sh2.CachedROMBase + sh2.CartROMMaxSize,
		SDRAMBase:        sh2.CachedSDRAMBase,
		SDRAMMaxEnd:      sh2.CachedSDRAMBase + sh2.SDRAMSize,
		MasterStackBytes: cfg.MasterStackBytes,
		SlaveStackBytes:  cfg.SlaveStackBytes,
		SharedSize:       cfg.SharedSize,
		SharedSymbols:    cfg.SharedSymbols,
	})
	if err != nil {
		return nil, fmt.Errorf("rom: link 32X SH-2 units: %w", err)
	}

	// 4. Emit Master and Slave SH-2 boot stubs (SP init, cache enable, .data/.bss
	// init, M_OK/S_OK handshake, FM=1 on Master, JSR EntryAddr, SLEEP halt) and
	// their 512-byte exception vector tables immediately after Slave's ROM image.
	masterPWMHandler := findSH2PWMHandler(sh2Linked.Master)
	slavePWMHandler := findSH2PWMHandler(sh2Linked.Slave)
	masterStub, masterRTEOff, masterPWMISROff, err := emitS32XSH2BootStub(sh2Linked.Master, true, masterPWMHandler)
	if err != nil {
		return nil, fmt.Errorf("rom: emit Master SH-2 boot stub: %w", err)
	}
	slaveStub, slaveRTEOff, slavePWMISROff, err := emitS32XSH2BootStub(sh2Linked.Slave, false, slavePWMHandler)
	if err != nil {
		return nil, fmt.Errorf("rom: emit Slave SH-2 boot stub: %w", err)
	}

	// Launch Master/Slave SH-2 boot stubs from uncached Cart ROM (0x22xxxxxx)
	// so writing CCR=0x11 (CP=1, CE=1) executes from cache-through space as
	// required on real SH7604 hardware; JSR to img.EntryAddr then enters cached
	// Cart ROM (0x02xxxxxx).
	masterStubROMOff := alignUp32(sh2Linked.Slave.ImageEnd-sh2.CachedROMBase, 4)
	masterPC := sh2.UncachedROMBase + masterStubROMOff
	masterRTEAddr := sh2.CachedROMBase + masterStubROMOff + masterRTEOff
	masterPWMISRAddr := masterRTEAddr
	if masterPWMHandler != 0 {
		masterPWMISRAddr = sh2.CachedROMBase + masterStubROMOff + masterPWMISROff
	}

	slaveStubROMOff := alignUp32(masterStubROMOff+uint32(len(masterStub)), 4)
	slavePC := sh2.UncachedROMBase + slaveStubROMOff
	slaveRTEAddr := sh2.CachedROMBase + slaveStubROMOff + slaveRTEOff
	slavePWMISRAddr := slaveRTEAddr
	if slavePWMHandler != 0 {
		slavePWMISRAddr = sh2.CachedROMBase + slaveStubROMOff + slavePWMISROff
	}

	masterVBRROMOff := alignUp32(slaveStubROMOff+uint32(len(slaveStub)), 4)
	masterVBR := sh2.CachedROMBase + masterVBRROMOff

	slaveVBRROMOff := alignUp32(masterVBRROMOff+s32xSH2VectorSize, 4)
	slaveVBR := sh2.CachedROMBase + slaveVBRROMOff

	payloadEnd := slaveVBRROMOff + s32xSH2VectorSize
	if payloadEnd > sh2.CartROMMaxSize {
		return nil, fmt.Errorf("rom: 32X ROM payload size %d exceeds 4 MB cartridge limit", payloadEnd)
	}

	paddedLen := ((int(payloadEnd) + MDROMAlign - 1) / MDROMAlign) * MDROMAlign
	if paddedLen < MDROMAlign {
		paddedLen = MDROMAlign
	}
	if uint32(paddedLen) > sh2.CartROMMaxSize {
		return nil, fmt.Errorf("rom: padded 32X ROM size %d exceeds 4 MB cartridge limit", paddedLen)
	}

	romBytes := make([]byte, paddedLen)

	// 5. Populate 256-byte 68000 exception vector table (0x000000..0x0000FF).
	// Once ADEN=1, 68000 fetches ROM through the $880000 window, so vectors
	// route through 0x00880000 + offset.
	vblankAddr := S32XROMWindow68k + S32XBootStubOffset + uint32(stub.vblankISROff)
	rteAddr := S32XROMWindow68k + S32XBootStubOffset + uint32(stub.rteOff)
	hblankAddr := rteAddr
	if hasHBlank {
		hblankAddr = S32XROMWindow68k + S32XBootStubOffset + uint32(stub.hblankISROff)
	}
	binary.BigEndian.PutUint32(romBytes[0:4], MDInitialSSP)
	binary.BigEndian.PutUint32(romBytes[4:8], S32XBootStubOffset)
	for i := 2; i < mdVectorCount; i++ {
		vecAddr := rteAddr
		if i == mdVecVBlankIndex {
			vecAddr = vblankAddr
		}
		if i == mdVecHBlankIndex {
			vecAddr = hblankAddr
		}
		binary.BigEndian.PutUint32(romBytes[i*4:i*4+4], vecAddr)
	}

	// 6. Populate 256-byte SEGA cartridge header (0x000100..0x0001FF) with "SEGA 32X        ".
	if err := writeS32XHeader(romBytes[MDHeaderOffset:MDHeaderOffset+MDHeaderSize], cfg, uint32(paddedLen-1)); err != nil {
		return nil, err
	}

	// 7. Copy 68000 ICD/MARS boot stub (0x000200..0x0003BF).
	copy(romBytes[int(S32XBootStubOffset):], stub.bytes)

	// 8. Populate 64-byte MARS Boot Header (0x0003C0..0x0003FF).
	// Note: Master and Slave SH-2 boot stubs explicitly copy their own .data
	// and zero .bss, so the MARS BIOS SDRAM copy size is 0 (safe on both real
	// 32X BIOS and PicoDrive HLE).
	writeMarsBootHeader(romBytes[S32XMarsHeaderOffset:S32XMarsHeaderOffset+S32XMarsHeaderSize], marsHeaderParams{
		moduleName: firstNonEmpty(cfg.ModuleName, cfg.Title, "CHIBITEN 32X"),
		version:    cfg.Version,
		copySrc:    0,
		copyDst:    0,
		copySize:   0,
		masterPC:   masterPC,
		slavePC:    slavePC,
		masterVBR:  masterVBR,
		slaveVBR:   slaveVBR,
	})

	// 9. Copy Main-68K sections (at 0x000400+).
	copy(romBytes[int(linked68k.CodeBase-S32XROMWindow68k):], linked68k.Code)
	copy(romBytes[int(linked68k.RodataBase-S32XROMWindow68k):], linked68k.Rodata)
	copy(romBytes[int(linked68k.ROMDataBase-S32XROMWindow68k):], linked68k.Data)

	// 10. Copy Master & Slave SH-2 sections (XIP at 0x02000000+).
	copySH2Image := func(img *sh2.LinkedImage) {
		copy(romBytes[int(img.CodeBase-sh2.CachedROMBase):], img.Code)
		copy(romBytes[int(img.RodataBase-sh2.CachedROMBase):], img.Rodata)
		copy(romBytes[int(img.ROMDataBase-sh2.CachedROMBase):], img.Data)
	}
	copySH2Image(sh2Linked.Master)
	copySH2Image(sh2Linked.Slave)

	// 11. Copy Master & Slave SH-2 boot stubs and exception vector tables.
	copy(romBytes[int(masterStubROMOff):], masterStub)
	copy(romBytes[int(slaveStubROMOff):], slaveStub)
	writeSH2VectorTable(romBytes[masterVBRROMOff:masterVBRROMOff+s32xSH2VectorSize], masterPC, sh2Linked.Master.StackTop, masterRTEAddr, masterPWMISRAddr)
	writeSH2VectorTable(romBytes[slaveVBRROMOff:slaveVBRROMOff+s32xSH2VectorSize], slavePC, sh2Linked.Slave.StackTop, slaveRTEAddr, slavePWMISRAddr)

	// 12. Patch 16-bit big-endian ROM checksum over 0x000200..end at 0x00018E.
	checksum := ComputeChecksum(romBytes)
	binary.BigEndian.PutUint16(romBytes[0x018E:0x0190], checksum)

	return &S32XBuildResult{
		ROM:       romBytes,
		Main68k:   linked68k,
		SH2:       sh2Linked,
		MasterPC:  masterPC,
		SlavePC:   slavePC,
		MasterVBR: masterVBR,
		SlaveVBR:  slaveVBR,
		SDRAMCopy: 0,
		Checksum:  checksum,
	}, nil
}

type marsHeaderParams struct {
	moduleName string
	version    uint32
	copySrc    uint32
	copyDst    uint32
	copySize   uint32
	masterPC   uint32
	slavePC    uint32
	masterVBR  uint32
	slaveVBR   uint32
}

func writeMarsBootHeader(dst []byte, p marsHeaderParams) {
	for i := range dst {
		dst[i] = 0
	}
	for i := 0; i < 16; i++ {
		dst[i] = ' '
	}
	copy(dst[0x00:0x10], p.moduleName)
	binary.BigEndian.PutUint32(dst[0x10:0x14], p.version)
	binary.BigEndian.PutUint32(dst[0x14:0x18], p.copySrc)
	binary.BigEndian.PutUint32(dst[0x18:0x1C], p.copyDst)
	binary.BigEndian.PutUint32(dst[0x1C:0x20], p.copySize)
	binary.BigEndian.PutUint32(dst[0x20:0x24], p.masterPC)
	binary.BigEndian.PutUint32(dst[0x24:0x28], p.slavePC)
	binary.BigEndian.PutUint32(dst[0x28:0x2C], p.masterVBR)
	binary.BigEndian.PutUint32(dst[0x2C:0x30], p.slaveVBR)
}

func findSH2PWMHandler(img *sh2.LinkedImage) uint32 {
	if img == nil {
		return 0
	}
	for name, addr := range img.Symbols {
		if strings.HasSuffix(name, ".handlePWMIRQ") {
			return addr
		}
	}
	return 0
}

func writeSH2VectorTable(dst []byte, entryPC, stackTop, rteAddr, pwmISRAddr uint32) {
	// SH-2 power-on reset PC (0), SP (1), manual reset PC (2), SP (3),
	// followed by general exceptions and interrupt vectors (4..127).
	// Vector 67 = IRL 6 (32X PWM IRQ), Vector 72 = DMAC Channel 1 TE IRQ.
	binary.BigEndian.PutUint32(dst[0:4], entryPC)
	binary.BigEndian.PutUint32(dst[4:8], stackTop)
	binary.BigEndian.PutUint32(dst[8:12], entryPC)
	binary.BigEndian.PutUint32(dst[12:16], stackTop)
	for i := 4; i < s32xSH2VectorCount; i++ {
		vec := rteAddr
		if i == 67 || i == 70 || i == 72 {
			vec = pwmISRAddr
		}
		binary.BigEndian.PutUint32(dst[i*4:i*4+4], vec)
	}
}

func writeS32XHeader(hdr []byte, cfg S32XConfig, romEnd uint32) error {
	mdCfg := MegaDriveConfig{
		Copyright:     cfg.Copyright,
		DomesticTitle: cfg.Title,
		OverseasTitle: cfg.OverseasTitle,
		Serial:        cfg.Serial,
		Region:        cfg.Region,
		EnableSRAM:    cfg.EnableSRAM,
		SRAMStart:     cfg.SRAMStart,
		SRAMEnd:       cfg.SRAMEnd,
	}
	if err := writeSegaHeader(hdr, mdCfg, romEnd, false); err != nil {
		return err
	}
	copyPadded(hdr[0x00:0x10], s32xHeaderConsoleName)
	return nil
}

func normalize32XMainUnit(cfg S32XConfig) (*m68k.CompiledUnit, uint32, error) {
	if cfg.Main68kUnit != nil {
		if len(cfg.Main68kCode) > 0 {
			return nil, 0, fmt.Errorf("rom: specify either S32XConfig.Main68kUnit or Main68kCode, not both")
		}
		return cfg.Main68kUnit, cfg.Main68kUnit.StackBytes, nil
	}
	if len(cfg.Main68kCode) > 0 {
		if len(cfg.Main68kCode)%2 != 0 {
			return nil, 0, fmt.Errorf("rom: S32XConfig.Main68kCode len %d is not 16-bit aligned", len(cfg.Main68kCode))
		}
		return &m68k.CompiledUnit{
			Code: append([]byte(nil), cfg.Main68kCode...),
		}, 0, nil
	}
	// Synthesize a minimal idle Main-68K unit (RTS) so SH-2-only tests boot cleanly.
	e := m68k.NewEmitter()
	if err := e.Rts(); err != nil {
		return nil, 0, fmt.Errorf("rom: emit idle 32X Main-68K unit: %w", err)
	}
	code, err := e.Bytes()
	if err != nil {
		return nil, 0, fmt.Errorf("rom: encode idle 32X Main-68K unit: %w", err)
	}
	return &m68k.CompiledUnit{Code: code}, 0, nil
}

func normalize32XSH2Unit(core ir.Arch, unit *sh2.CompiledUnit, rawCode []byte) (*sh2.CompiledUnit, error) {
	if unit != nil {
		if len(rawCode) > 0 {
			return nil, fmt.Errorf("rom: specify either CompiledUnit or raw bytes for %s, not both", core)
		}
		if unit.Core != core {
			return nil, fmt.Errorf("rom: expected %s CompiledUnit, got %s", core, unit.Core)
		}
		return unit, nil
	}
	if len(rawCode) > 0 {
		if len(rawCode)%2 != 0 {
			return nil, fmt.Errorf("rom: raw %s code len %d is not 16-bit aligned", core, len(rawCode))
		}
		return &sh2.CompiledUnit{
			Core: core,
			Code: append([]byte(nil), rawCode...),
		}, nil
	}
	// Synthesize a minimal idle SH-2 unit (RTS; NOP) so single-CPU or
	// Master-only builds still complete the M_OK/S_OK boot handshake.
	e := sh2.NewEmitter()
	e.EmitRTS()
	code, _, _, err := e.Finalize(sh2.SecCode)
	if err != nil {
		return nil, fmt.Errorf("rom: emit idle %s unit: %w", core, err)
	}
	return &sh2.CompiledUnit{
		Core: core,
		Code: code,
	}, nil
}

type s32xBootStub struct {
	bytes             []byte
	afterADENPatchOff int
	afterADENOff      int
	romDataOff        int
	wramDataOff       int
	dataCountOff      int
	wramBSSOff        int
	bssCountOff       int
	entryOff          int
	vblankISROff      int
	hblankISROff      int
	hblankCallOff     int
	rteOff            int
}

func emitS32X68kBootStub(hasData, hasBSS, hasHBlank bool) (*s32xBootStub, error) {
	e := m68k.NewEmitter()
	s := &s32xBootStub{}
	var firstErr error
	emit := func(err error) {
		if firstErr == nil && err != nil {
			firstErr = err
		}
	}

	haltLoop := e.NewLabel()

	// 1. Supervisor mode, all IRQs masked, reset SP cleanly.
	emit(e.MoveToSR(m68k.Imm(0x2700)))
	emit(e.MoveA(m68k.SizeL, m68k.Imm(MDInitialSSP), m68k.SP))

	// 2. TMSS check & unlock: write "SEGA" to 0xA14000 when version bits 3..0 != 0.
	skipTMSS := e.NewLabel()
	emit(e.Move(m68k.SizeB, m68k.AbsL(0x00A10001), m68k.Dn(m68k.D0)))
	emit(e.AndI(m68k.SizeB, 0x0F, m68k.Dn(m68k.D0)))
	emit(e.BccS(m68k.CondEQ, skipTMSS))
	emit(e.Move(m68k.SizeL, m68k.Imm(0x53454741), m68k.AbsL(0x00A14000)))
	emit(e.Bind(skipTMSS))

	// 3. Verify 32X hardware presence ("MARS" at 0x00A130EC).
	emit(e.Move(m68k.SizeL, m68k.AbsL(S32XMarsIDAddr), m68k.Dn(m68k.D0)))
	emit(e.CmpI(m68k.SizeL, S32XMarsIDMagic, m68k.Dn(m68k.D0)))
	emit(e.BccW(m68k.CondNE, haltLoop))

	// 4. Enable 32X adapter (ADEN=1) and release SH-2 reset (RES=1), then
	// ensure PC is executing inside the fixed $880000 Cart ROM window.
	emit(e.Move(m68k.SizeW, m68k.Imm(0x0003), m68k.AbsL(S32XAdapterCtrlMain)))
	s.afterADENPatchOff = e.PC() + 2
	emit(e.Jmp(m68k.AbsL(0)))
	s.afterADENOff = e.PC()

	// 5. Silence SN76489 PSG channels 0..3.
	emit(e.MoveA(m68k.SizeL, m68k.Imm(0x00C00011), m68k.A0))
	emit(e.Move(m68k.SizeB, m68k.Imm(0x9F), m68k.Ind(m68k.A0)))
	emit(e.Move(m68k.SizeB, m68k.Imm(0xBF), m68k.Ind(m68k.A0)))
	emit(e.Move(m68k.SizeB, m68k.Imm(0xDF), m68k.Ind(m68k.A0)))
	emit(e.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.Ind(m68k.A0)))

	// 6. Initialize Z80 with a safe idle loop (DI; JR -2).
	waitZ80 := e.NewLabel()
	resetWait := e.NewLabel()
	emit(e.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.AbsL(0x00A11100)))
	emit(e.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.AbsL(0x00A11200)))
	emit(e.Bind(waitZ80))
	emit(e.BtstImm(0, m68k.AbsL(0x00A11100)))
	emit(e.BccS(m68k.CondNE, waitZ80))
	emit(e.MoveA(m68k.SizeL, m68k.Imm(0x00A00000), m68k.A0))
	emit(e.Move(m68k.SizeB, m68k.Imm(0xF3), m68k.PostInc(m68k.A0)))
	emit(e.Move(m68k.SizeB, m68k.Imm(0x18), m68k.PostInc(m68k.A0)))
	emit(e.Move(m68k.SizeB, m68k.Imm(0xFE), m68k.PostInc(m68k.A0)))
	emit(e.Move(m68k.SizeW, m68k.Imm(0x0000), m68k.AbsL(0x00A11200)))
	emit(e.MoveQ(30, m68k.D0))
	emit(e.Bind(resetWait))
	emit(e.DBcc(m68k.CondRA, m68k.D0, resetWait))
	emit(e.Move(m68k.SizeW, m68k.Imm(0x0000), m68k.AbsL(0x00A11100)))
	emit(e.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.AbsL(0x00A11200)))

	// 7. Complete Master ("M_OK" in COMM0/1) and Slave ("S_OK" in COMM2/3)
	// boot handshake, hand permanent 32X VDP ownership to SH-2 (FM=1) before
	// clearing COMM0..3 so neither SH-2 can touch 32X VDP before FM=1 latches.
	waitMaster := e.NewLabel()
	waitSlave := e.NewLabel()
	emit(e.Bind(waitMaster))
	emit(e.Move(m68k.SizeL, m68k.AbsL(S32XCommBaseMain), m68k.Dn(m68k.D0)))
	emit(e.CmpI(m68k.SizeL, S32XHandshakeMasterOK, m68k.Dn(m68k.D0)))
	emit(e.BccS(m68k.CondNE, waitMaster))

	emit(e.Bind(waitSlave))
	emit(e.Move(m68k.SizeL, m68k.AbsL(S32XCommBaseMain+4), m68k.Dn(m68k.D0)))
	emit(e.CmpI(m68k.SizeL, S32XHandshakeSlaveOK, m68k.Dn(m68k.D0)))
	emit(e.BccS(m68k.CondNE, waitSlave))

	emit(e.Move(m68k.SizeW, m68k.Imm(0x8003), m68k.AbsL(S32XAdapterCtrlMain)))
	emit(e.Clr(m68k.SizeL, m68k.AbsL(S32XCommBaseMain)))
	emit(e.Clr(m68k.SizeL, m68k.AbsL(S32XCommBaseMain+4)))

	// 8. Clear vblank_count at 0x00FF0000 and initialize 68K WRAM .data/.bss.
	emit(e.Clr(m68k.SizeL, m68k.AbsL(MDVBlankCountAddr)))
	if hasData {
		copyLoop := e.NewLabel()
		s.romDataOff = e.PC() + 2
		emit(e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A0))
		s.wramDataOff = e.PC() + 2
		emit(e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A1))
		s.dataCountOff = e.PC() + 2
		emit(e.Move(m68k.SizeW, m68k.Imm(0), m68k.Dn(m68k.D0)))
		emit(e.Bind(copyLoop))
		emit(e.Move(m68k.SizeW, m68k.PostInc(m68k.A0), m68k.PostInc(m68k.A1)))
		emit(e.DBcc(m68k.CondRA, m68k.D0, copyLoop))
	}
	if hasBSS {
		bssLoop := e.NewLabel()
		s.wramBSSOff = e.PC() + 2
		emit(e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A1))
		s.bssCountOff = e.PC() + 2
		emit(e.Move(m68k.SizeW, m68k.Imm(0), m68k.Dn(m68k.D0)))
		emit(e.Bind(bssLoop))
		emit(e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1)))
		emit(e.DBcc(m68k.CondRA, m68k.D0, bssLoop))
	}

	// 9. Enable Level 6 VBlank IRQ and call Main-68K entry point.
	emit(e.MoveToSR(m68k.Imm(0x2000)))
	s.entryOff = e.PC() + 2
	emit(e.Jsr(m68k.AbsL(0)))

	// 10. Safe halt loop (also target of missing-MARS check).
	emit(e.Bind(haltLoop))
	emit(e.MoveToSR(m68k.Imm(0x2700)))
	emit(e.Stop(0x2700))
	emit(e.BraS(haltLoop))

	// 11. Level 6 VBlank ISR.
	s.vblankISROff = e.PC()
	emit(e.AddQ(m68k.SizeL, 1, m68k.AbsL(MDVBlankCountAddr)))
	emit(e.Rte())

	// 12. Optional Level 4 HBlank ISR trampoline.
	if hasHBlank {
		s.hblankISROff = e.PC()
		emit(e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1|m68k.MaskA0|m68k.MaskA1, m68k.PreDec(m68k.SP)))
		s.hblankCallOff = e.PC() + 2
		emit(e.Jsr(m68k.AbsL(0)))
		emit(e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1|m68k.MaskA0|m68k.MaskA1))
		emit(e.Rte())
	}

	// 13. Shared safe RTE handler.
	s.rteOff = e.PC()
	emit(e.Rte())

	if firstErr != nil {
		return nil, fmt.Errorf("rom: 32X 68000 boot stub emit error: %w", firstErr)
	}
	code, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: 32X 68000 boot stub encode error: %w", err)
	}
	s.bytes = code
	return s, nil
}

func emitS32XSH2BootStub(img *sh2.LinkedImage, isMaster bool, pwmHandlerAddr uint32) ([]byte, uint32, uint32, error) {
	e := sh2.NewEmitter()

	// 1. Initialize hardware stack pointer R15 to this core's private SDRAM stack top.
	e.EmitLoadConst32(sh2.SP, img.StackTop)

	// 2. Purge and enable the 4 KB on-chip SH7604 cache (CCR = 0x11: CP=1, CE=1).
	e.EmitLoadConst32(sh2.R1, s32xSH2CCRAddr)
	e.EmitPinned(sh2.EncMovImm(0x11, sh2.R0))
	e.EmitPinned(sh2.EncMovBStore(sh2.R0, sh2.R1))

	// 3. Perform the M_OK (COMM0/1) or S_OK (COMM2/3) handshake with Main-68K
	// using 16-bit uncached MMIO accesses before copying large .data/.bss
	// regions so the boot handshake completes immediately.
	commAddr := sh2.CommRegBase
	hiWord := int16(0x4D5F) // "M_"
	if !isMaster {
		commAddr = sh2.CommRegBase + 4
		hiWord = int16(0x535F) // "S_"
	}
	loWord := int16(0x4F4B) // "OK"

	e.EmitLoadConst32(sh2.R1, commAddr)
	e.EmitLoadConst16(sh2.R0, hiWord)
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R1))
	e.EmitLoadConst32(sh2.R2, commAddr+2)
	e.EmitLoadConst16(sh2.R0, loWord)
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R2))

	// Wait for Main-68K to clear both COMM words to 0.
	waitAck := e.NewLabel()
	e.Bind(waitAck)
	e.EmitPinned(sh2.EncMovWLoad(sh2.R1, sh2.R0))
	e.EmitPinned(sh2.EncTst(sh2.R0, sh2.R0))
	e.EmitBF(waitAck)
	e.EmitPinned(sh2.EncMovWLoad(sh2.R2, sh2.R0))
	e.EmitPinned(sh2.EncTst(sh2.R0, sh2.R0))
	e.EmitBF(waitAck)

	// 4. Copy initialized .data from Cart ROM into this core's SDRAM .data region.
	if img.DataSize > 0 {
		copyLoop := e.NewLabel()
		e.EmitLoadConst32(sh2.R1, img.ROMDataBase)
		e.EmitLoadConst32(sh2.R2, img.SDRAMDataBase)
		e.EmitLoadConst32(sh2.R3, img.DataSize/4)
		e.Bind(copyLoop)
		e.EmitPinned(sh2.EncMovLLoadPostInc(sh2.R1, sh2.R0))
		e.EmitPinned(sh2.EncMovLStore(sh2.R0, sh2.R2))
		e.EmitPinned(sh2.EncAddImm(4, sh2.R2))
		e.EmitPinned(sh2.EncDT(sh2.R3))
		e.EmitBF(copyLoop)
	}

	// 5. Zero this core's SDRAM .bss region.
	if img.BSSSize > 0 {
		bssLoop := e.NewLabel()
		e.EmitLoadConst32(sh2.R2, img.SDRAMBSSBase)
		e.EmitLoadConst32(sh2.R3, img.BSSSize/4)
		e.EmitPinned(sh2.EncMovImm(0, sh2.R0))
		e.Bind(bssLoop)
		e.EmitPinned(sh2.EncMovLStore(sh2.R0, sh2.R2))
		e.EmitPinned(sh2.EncAddImm(4, sh2.R2))
		e.EmitPinned(sh2.EncDT(sh2.R3))
		e.EmitBF(bssLoop)
	}

	// 6. On Master SH-2, assert FM=1 (0x20004000 bit 7) so SH-2 owns the 32X VDP.
	if isMaster {
		e.EmitLoadConst32(sh2.R1, s32xSH2AdapterCtrl)
		e.EmitLoadConst16(sh2.R0, 0x0080)
		e.EmitPinned(sh2.EncMovBStore(sh2.R0, sh2.R1))
	}

	// 7. Call this core's compiled entry point.
	e.EmitLoadConst32(sh2.R0, img.EntryAddr)
	e.EmitJSR(sh2.R0)

	// 8. Safe idle loop if entry returns.
	halt := e.NewLabel()
	e.Bind(halt)
	e.EmitPinned(sh2.EncSleep())
	e.EmitBRA(halt)

	// 9. Shared safe RTE handler for unused exception/interrupt vectors.
	rteLbl := e.NewLabel()
	e.Bind(rteLbl)
	e.EmitPinned(sh2.EncRTE())
	e.EmitPinned(sh2.EncNop())

	// 10. Optional PWM / DMAC Channel 1 IRQ trampoline preserving caller-saved regs.
	pwmISRLbl := e.NewLabel()
	if pwmHandlerAddr != 0 {
		e.Bind(pwmISRLbl)
		for r := sh2.R0; r <= sh2.R7; r++ {
			e.EmitPinned(sh2.EncMovLStorePreDec(r, sh2.SP))
		}
		e.EmitPinned(sh2.EncStsLPR(sh2.SP))
		e.EmitPinned(sh2.EncStsLMACH(sh2.SP))
		e.EmitPinned(sh2.EncStsLMACL(sh2.SP))
		e.EmitLoadConst32(sh2.R0, pwmHandlerAddr)
		e.EmitJSR(sh2.R0)
		e.EmitPinned(sh2.EncLdsLMACL(sh2.SP))
		e.EmitPinned(sh2.EncLdsLMACH(sh2.SP))
		e.EmitPinned(sh2.EncLdsLPR(sh2.SP))
		for i := int(sh2.R7); i >= int(sh2.R0); i-- {
			e.EmitPinned(sh2.EncMovLLoadPostInc(sh2.SP, sh2.Reg(i)))
		}
		e.EmitPinned(sh2.EncRTE())
		e.EmitPinned(sh2.EncNop())
	}

	code, labels, _, err := e.Finalize(sh2.SecCode)
	if err != nil {
		return nil, 0, 0, err
	}
	return code, labels[rteLbl], labels[pwmISRLbl], nil
}

func alignUp32(n, align uint32) uint32 {
	if align <= 1 {
		return n
	}
	rem := n % align
	if rem == 0 {
		return n
	}
	return n + (align - rem)
}
