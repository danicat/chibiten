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

// Mega Drive ROM, WRAM, and hardware boot constants from Specifications 02 and 04.
const (
	MDVectorTableSize = 0x0100
	MDHeaderOffset    = 0x0100
	MDHeaderSize      = 0x0100
	MDBootPC          = uint32(0x000200)
	MDInitialSSP      = uint32(0x00FFFFFC)
	MDVBlankCountAddr = uint32(0x00FF0000)
	MDWRAMDataStart   = uint32(0x00FF0004)
	MDWRAMEnd         = uint32(0x01000000)
	MDROMAlign        = 64 * 1024
	MDROMMaxBytes     = 4 * 1024 * 1024
	MDSSF2MaxBytes    = 32 * 1024 * 1024
	MDSSF2BankSize    = 512 * 1024

	mdHeaderConsoleName     = "SEGA MEGA DRIVE "
	mdHeaderSSF2ConsoleName = "SEGA SSF        "
	mdHeaderDefaultCopy     = "(C)CHIBI2026.NOV"
	mdHeaderDefaultSerial = "GM 00000000-00"
	mdHeaderDefaultIO     = "J6              "
	mdHeaderDefaultRegion = "JUE             "

	mdVectorCount      = 64
	mdVecHBlankIndex   = 28 // 0x0070 Level 4 Autovector
	mdVecVBlankIndex   = 30 // 0x0078 Level 6 Autovector
	mdMaxStackEstimate = uint32(65532)
	mdDefaultSRAMStart = uint32(0x00200001)
	mdDefaultSRAMEnd   = uint32(0x0020FFFF)
)

// MegaDriveConfig configures a bootable Sega Mega Drive cartridge ROM (.md).
// Provide either Unit (linked automatically with full symbol relocations) or
// raw Code/Rodata/Data/BSSSize/EntryOffset.
type MegaDriveConfig struct {
	Copyright     string
	DomesticTitle string
	OverseasTitle string
	Serial        string
	Region        string
	EnableSRAM    bool
	SRAMStart     uint32
	SRAMEnd       uint32
	EnableSSF2    bool
	BankedData    []byte

	Unit        *m68k.CompiledUnit
	Code        []byte
	Rodata      []byte
	Data        []byte
	BSSSize     uint32
	EntryOffset uint32
	StackBytes  uint32
}

// BuildMegaDriveROM builds a complete 64 KB-aligned (or 512 KB SSF2 bank-aligned), checksummed Mega Drive ROM.
func BuildMegaDriveROM(cfg MegaDriveConfig) ([]byte, error) {
	cu, stackBytes, err := normalizeUnit(cfg)
	if err != nil {
		return nil, err
	}

	hasHBlank := cu.HBlankSymbol != ""
	stub, err := emitBootStubHeader(len(cu.Data) > 0, cu.BSSSize > 0, hasHBlank)
	if err != nil {
		return nil, err
	}
	codeBase := MDBootPC + uint32(len(stub.bytes))
	if codeBase%2 != 0 {
		return nil, fmt.Errorf("rom: unaligned code base 0x%X", codeBase)
	}

	linked, err := m68k.Link(cu, codeBase, MDWRAMDataStart)
	if err != nil {
		return nil, err
	}
	if stackBytes > 0 {
		if stackBytes > mdMaxStackEstimate || linked.WRAMBSSBase+linked.BSSSize+stackBytes > MDWRAMEnd {
			return nil, fmt.Errorf("rom: WRAM static (%d B) + stack (%d B) exceeds 64 KB WRAM",
				linked.WRAMBSSBase+linked.BSSSize-MDWRAMDataStart, stackBytes)
		}
	}

	if len(linked.Data) > 0 {
		if len(linked.Data)%2 != 0 {
			return nil, fmt.Errorf("rom: linked .data size %d is not 16-bit aligned", len(linked.Data))
		}
		binary.BigEndian.PutUint32(stub.bytes[stub.romDataOff:stub.romDataOff+4], linked.ROMDataBase)
		binary.BigEndian.PutUint32(stub.bytes[stub.wramDataOff:stub.wramDataOff+4], linked.WRAMDataBase)
		binary.BigEndian.PutUint16(stub.bytes[stub.dataCountOff:stub.dataCountOff+2], uint16(len(linked.Data)/2-1))
	}
	if linked.BSSSize > 0 {
		if linked.BSSSize%2 != 0 {
			return nil, fmt.Errorf("rom: linked .bss size %d is not 16-bit aligned", linked.BSSSize)
		}
		binary.BigEndian.PutUint32(stub.bytes[stub.wramBSSOff:stub.wramBSSOff+4], linked.WRAMBSSBase)
		binary.BigEndian.PutUint16(stub.bytes[stub.bssCountOff:stub.bssCountOff+2], uint16(linked.BSSSize/2-1))
	}
	binary.BigEndian.PutUint32(stub.bytes[stub.entryOff:stub.entryOff+4], linked.EntryAddr)
	if hasHBlank {
		binary.BigEndian.PutUint32(stub.bytes[stub.hblankCallOff:stub.hblankCallOff+4], linked.HBlankAddr)
	}

	payloadLen := int(linked.ROMDataBase) + len(linked.Data)
	useSSF2 := cfg.EnableSSF2 || payloadLen > MDROMMaxBytes || len(cfg.BankedData) > 0
	var paddedLen int
	var basePadded int
	if useSSF2 {
		if payloadLen > MDSSF2MaxBytes || len(cfg.BankedData) > MDSSF2MaxBytes {
			return nil, fmt.Errorf("rom: SSF2 image size exceeds 32 MB cartridge limit")
		}
		basePadded = ((payloadLen + MDSSF2BankSize - 1) / MDSSF2BankSize) * MDSSF2BankSize
		if basePadded < MDSSF2BankSize {
			basePadded = MDSSF2BankSize
		}
		totalRaw := basePadded + len(cfg.BankedData)
		paddedLen = ((totalRaw + MDSSF2BankSize - 1) / MDSSF2BankSize) * MDSSF2BankSize
		if paddedLen > MDSSF2MaxBytes {
			return nil, fmt.Errorf("rom: SSF2 image size %d exceeds 32 MB cartridge limit", paddedLen)
		}
	} else {
		paddedLen = ((payloadLen + MDROMAlign - 1) / MDROMAlign) * MDROMAlign
		if paddedLen < MDROMAlign {
			paddedLen = MDROMAlign
		}
	}

	rom := make([]byte, paddedLen)

	// 1. 256-byte 68000 vector table at 0x000000..0x0000FF.
	vblankAddr := MDBootPC + uint32(stub.vblankISROff)
	rteAddr := MDBootPC + uint32(stub.rteOff)
	hblankAddr := rteAddr
	if hasHBlank {
		hblankAddr = MDBootPC + uint32(stub.hblankISROff)
	}
	binary.BigEndian.PutUint32(rom[0:4], MDInitialSSP)
	binary.BigEndian.PutUint32(rom[4:8], MDBootPC)
	for i := 2; i < mdVectorCount; i++ {
		vecAddr := rteAddr
		if i == mdVecVBlankIndex {
			vecAddr = vblankAddr
		}
		if i == mdVecHBlankIndex {
			vecAddr = hblankAddr
		}
		binary.BigEndian.PutUint32(rom[i*4:i*4+4], vecAddr)
	}

	// 2. 256-byte SEGA cartridge header at 0x000100..0x0001FF.
	if err := writeSegaHeader(rom[MDHeaderOffset:MDHeaderOffset+MDHeaderSize], cfg, uint32(paddedLen-1), useSSF2); err != nil {
		return nil, err
	}

	// 3. Boot stub, linked code, .rodata, .data, and optional SSF2 banked data.
	copy(rom[int(MDBootPC):], stub.bytes)
	copy(rom[int(linked.CodeBase):], linked.Code)
	copy(rom[int(linked.RodataBase):], linked.Rodata)
	copy(rom[int(linked.ROMDataBase):], linked.Data)
	if len(cfg.BankedData) > 0 {
		copy(rom[basePadded:], cfg.BankedData)
	}

	// 4. Patch final 16-bit big-endian checksum over 0x000200..end at 0x00018E.
	checksum := ComputeChecksum(rom)
	binary.BigEndian.PutUint16(rom[0x018E:0x0190], checksum)

	return rom, nil
}

// ComputeChecksum computes the Mega Drive 16-bit word sum over 0x000200..len(rom).
func ComputeChecksum(rom []byte) uint16 {
	var sum uint16
	for off := int(MDBootPC); off+1 < len(rom); off += 2 {
		sum += binary.BigEndian.Uint16(rom[off : off+2])
	}
	return sum
}

func normalizeUnit(cfg MegaDriveConfig) (*m68k.CompiledUnit, uint32, error) {
	if cfg.Unit != nil {
		if len(cfg.Code) > 0 || len(cfg.Rodata) > 0 || len(cfg.Data) > 0 || cfg.BSSSize > 0 {
			return nil, 0, fmt.Errorf("rom: specify either MegaDriveConfig.Unit or raw Code/Rodata/Data/BSSSize, not both")
		}
		sb := cfg.StackBytes
		if cfg.Unit.StackBytes > sb {
			sb = cfg.Unit.StackBytes
		}
		return cfg.Unit, sb, nil
	}
	if len(cfg.Code) == 0 {
		return nil, 0, fmt.Errorf("rom: MegaDriveConfig requires non-empty Code or Unit")
	}
	if cfg.EntryOffset >= uint32(len(cfg.Code)) || cfg.EntryOffset%2 != 0 {
		return nil, 0, fmt.Errorf("rom: invalid EntryOffset 0x%X for Code len %d", cfg.EntryOffset, len(cfg.Code))
	}
	return &m68k.CompiledUnit{
		Code:        cfg.Code,
		Rodata:      cfg.Rodata,
		Data:        cfg.Data,
		BSSSize:     cfg.BSSSize,
		EntryOffset: cfg.EntryOffset,
		StackBytes:  cfg.StackBytes,
	}, cfg.StackBytes, nil
}

type bootStub struct {
	bytes         []byte
	romDataOff    int
	wramDataOff   int
	dataCountOff  int
	wramBSSOff    int
	bssCountOff   int
	entryOff      int
	vblankISROff  int
	hblankISROff  int
	hblankCallOff int
	rteOff        int
}

func emitBootStubHeader(hasData, hasBSS, hasHBlank bool) (*bootStub, error) {
	return emitBootStubHeaderWithSSP(hasData, hasBSS, hasHBlank, MDInitialSSP)
}

func emitBootStubHeaderWithSSP(hasData, hasBSS, hasHBlank bool, initialSSP uint32) (*bootStub, error) {
	e := m68k.NewEmitter()
	s := &bootStub{}
	var firstErr error
	emit := func(err error) {
		if firstErr == nil && err != nil {
			firstErr = err
		}
	}

	// 1. Supervisor mode, all IRQs masked, reset SP cleanly.
	emit(e.MoveToSR(m68k.Imm(0x2700)))
	emit(e.MoveA(m68k.SizeL, m68k.Imm(initialSSP), m68k.SP))

	// 2. TMSS check & unlock: write "SEGA" to 0xA14000 when version bits 3..0 != 0.
	skipTMSS := e.NewLabel()
	emit(e.Move(m68k.SizeB, m68k.AbsL(0x00A10001), m68k.Dn(m68k.D0)))
	emit(e.AndI(m68k.SizeB, 0x0F, m68k.Dn(m68k.D0)))
	emit(e.BccS(m68k.CondEQ, skipTMSS))
	emit(e.Move(m68k.SizeL, m68k.Imm(0x53454741), m68k.AbsL(0x00A14000)))
	emit(e.Bind(skipTMSS))

	// 3. Silence SN76489 PSG channels 0..3.
	emit(e.MoveA(m68k.SizeL, m68k.Imm(0x00C00011), m68k.A0))
	emit(e.Move(m68k.SizeB, m68k.Imm(0x9F), m68k.Ind(m68k.A0)))
	emit(e.Move(m68k.SizeB, m68k.Imm(0xBF), m68k.Ind(m68k.A0)))
	emit(e.Move(m68k.SizeB, m68k.Imm(0xDF), m68k.Ind(m68k.A0)))
	emit(e.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.Ind(m68k.A0)))

	// 4. Request Z80 bus, release reset to receive bus grant, install safe idle
	// loop (DI; JR -2) in Z80 RAM, hold Z80/YM2612 reset pulse, and release Z80 bus.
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

	// 5. Clear vblank_count at 0x00FF0000 before copying .data or zeroing .bss.
	emit(e.Clr(m68k.SizeL, m68k.AbsL(MDVBlankCountAddr)))

	// 6. Copy .data from ROM to WRAM at 0x00FF0004+.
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

	// 7. Zero .bss in WRAM immediately after .data.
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

	// 8. Enable Level 6 VBlank IRQ in SR and jump to compiled entry point.
	emit(e.MoveToSR(m68k.Imm(0x2000)))
	s.entryOff = e.PC() + 2
	emit(e.Jsr(m68k.AbsL(0)))

	// 9. Safe halt loop if entry ever returns.
	haltLoop := e.NewLabel()
	emit(e.Bind(haltLoop))
	emit(e.MoveToSR(m68k.Imm(0x2700)))
	emit(e.Stop(0x2700))
	emit(e.BraS(haltLoop))

	// 10. Level 6 VBlank ISR: atomically increment 32-bit vblank_count at 0x00FF0000.
	s.vblankISROff = e.PC()
	emit(e.AddQ(m68k.SizeL, 1, m68k.AbsL(MDVBlankCountAddr)))
	emit(e.Rte())

	// 11. Level 4 HBlank ISR trampoline (only emitted when HBlankSymbol is set).
	if hasHBlank {
		s.hblankISROff = e.PC()
		emit(e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1|m68k.MaskA0|m68k.MaskA1, m68k.PreDec(m68k.SP)))
		s.hblankCallOff = e.PC() + 2
		emit(e.Jsr(m68k.AbsL(0)))
		emit(e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1|m68k.MaskA0|m68k.MaskA1))
		emit(e.Rte())
	}

	// 12. Shared safe RTE handler for Level 4 HBlank (when unused) and other exceptions.
	s.rteOff = e.PC()
	emit(e.Rte())

	if firstErr != nil {
		return nil, fmt.Errorf("rom: boot stub emit error: %w", firstErr)
	}
	code, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: boot stub encode error: %w", err)
	}
	s.bytes = code
	return s, nil
}

func writeSegaHeader(hdr []byte, cfg MegaDriveConfig, romEnd uint32, useSSF2 bool) error {
	if len(hdr) != MDHeaderSize {
		return fmt.Errorf("rom: invalid header slice len %d", len(hdr))
	}
	for i := range hdr {
		hdr[i] = ' '
	}

	consoleName := mdHeaderConsoleName
	if useSSF2 {
		consoleName = mdHeaderSSF2ConsoleName
	}
	copyPadded(hdr[0x00:0x10], consoleName)
	copyPadded(hdr[0x10:0x20], firstNonEmpty(cfg.Copyright, mdHeaderDefaultCopy))
	copyPadded(hdr[0x20:0x50], firstNonEmpty(cfg.DomesticTitle, "CHIBITEN"))
	copyPadded(hdr[0x50:0x80], firstNonEmpty(cfg.OverseasTitle, cfg.DomesticTitle, "CHIBITEN"))
	copyPadded(hdr[0x80:0x8E], firstNonEmpty(cfg.Serial, mdHeaderDefaultSerial))
	// 0x8E..0x8F checksum is patched after ROM padding.
	copyPadded(hdr[0x90:0xA0], mdHeaderDefaultIO)

	binary.BigEndian.PutUint32(hdr[0xA0:0xA4], 0x00000000)
	binary.BigEndian.PutUint32(hdr[0xA4:0xA8], romEnd)
	binary.BigEndian.PutUint32(hdr[0xA8:0xAC], MDVBlankCountAddr)
	binary.BigEndian.PutUint32(hdr[0xAC:0xB0], 0x00FFFFFF)

	if cfg.EnableSRAM {
		sramStart := cfg.SRAMStart
		if sramStart == 0 {
			sramStart = mdDefaultSRAMStart
		}
		sramEnd := cfg.SRAMEnd
		if sramEnd == 0 {
			sramEnd = mdDefaultSRAMEnd
		}
		if sramEnd < sramStart {
			return fmt.Errorf("rom: SRAM end 0x%X < start 0x%X", sramEnd, sramStart)
		}
		hdr[0xB0] = 'R'
		hdr[0xB1] = 'A'
		binary.BigEndian.PutUint16(hdr[0xB2:0xB4], 0xF820)
		binary.BigEndian.PutUint32(hdr[0xB4:0xB8], sramStart)
		binary.BigEndian.PutUint32(hdr[0xB8:0xBC], sramEnd)
	}

	copyPadded(hdr[0xF0:0x100], firstNonEmpty(cfg.Region, mdHeaderDefaultRegion))
	return nil
}

func copyPadded(dst []byte, s string) {
	copy(dst, s)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
