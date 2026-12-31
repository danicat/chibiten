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

// Package rom constructs console-ready bootable binary images for Sega
// platforms, including Mega Drive (.md), Sega CD (.iso/.cue), and reserved
// expansion seams for Sega 32X.
package rom

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/internal/arch/m68k"
)

// ErrTargetNotImplemented is returned by expansion ROM builders that are not
// yet implemented (such as Sega 32X).
var ErrTargetNotImplemented = errors.New("rom: expansion target builder is not implemented in Milestone 1")

// Sega CD hardware memory map, Gate Array, and boot sector constants.
const (
	SegaCDSubClockHz            = 12_500_000
	SegaCDISOSectorBytes        = 2048
	SegaCDGateArrayMain         = uint32(0x00A12000)
	SegaCDGateArraySub          = uint32(0x00FF8000)
	SegaCDWordRAMMain2M         = uint32(0x00200000)
	SegaCDWordRAMSub2M          = uint32(0x00080000)
	SegaCDWordRAM2MSize         = uint32(256 * 1024)
	SegaCDWordRAMMain2MEnd      = SegaCDWordRAMMain2M + SegaCDWordRAM2MSize
	SegaCDWordRAM2MStageReserve = uint32(ISOSectorSize) // Top 2 KB of 2M Word RAM reserved for disc staging slot
	SegaCDWordRAM1MBankLen      = uint32(128 * 1024)
	SegaCDPRGRAMSize            = uint32(512 * 1024)
	SegaCDPCMRAMSub             = uint32(0x00FF2000)
	SegaCDPCMRAMSize            = uint32(64 * 1024)

	SegaCDInitialSSP          = uint32(0x00FFFC00) // Below BIOS RAM jump table ($FFFD00..$FFFFFF)
	SegaCDIPBase              = uint32(0x00FF0000)
	SegaCDSPBase              = uint32(0x00006000)
	SegaCDHeaderMagic         = "SEGADISCSYSTEM  "
	SegaCDSecurityBlockOffset = 0x0200
	SegaCDSecurityBlockSize   = 0x0600
	SegaCDIPDiscOffset        = 0x0800
	SegaCDBIOSExpectedSize    = 128 * 1024

	// Main-CPU WRAM trampoline layout ($00FF0004..$00FF007F), copied into WRAM by
	// BuildSegaCDMainBinary at boot so Word RAM 2M handoffs and VBlank/HBlank ISRs
	// execute safely from WRAM while Word RAM ($200000..$23FFFF) is owned by Sub-CPU.
	SegaCDWRAMIPCSeqAddr        = uint32(0x00FF0004) // 1-byte IPC sequence number passed to trampoline
	SegaCDWRAMVBlankISRAddr     = uint32(0x00FF0008) // 8-byte WRAM-resident VBlank ISR
	SegaCDWRAMHBlankRTEAddr     = uint32(0x00FF0010) // 2-byte WRAM-resident default HBlank RTE (+ 2B pad)
	SegaCDWordRAMTrampolineAddr = uint32(0x00FF0014) // WRAM-resident DMNA + COMM IPC + RET trampoline
	SegaCDWRAMDataStart         = uint32(0x00FF0080) // Start of Main-CPU .data/.bss in WRAM

	// Dual-CPU Sub-68K PRG-RAM layout ($008040..$07FFFF), matching internal/hal/mcd:
	//   $008040..$00807F: 64-byte Dual-CPU runtime header & BIOS call block
	//   $008080..$07DFFF: Linked SUB.BIN + dynamic PRG-RAM disc.Cache (483,200 B usable)
	//   $07E000..$07FFFF: Default 8 KB Sub-CPU stack (SP initialized to $080000)
	SegaCDSubCacheBaseAddr   = uint32(0x00008040) // uint32: 8B-aligned start of free PRG-RAM disc.Cache
	SegaCDSubCacheEndAddr    = uint32(0x00008044) // uint32: end of free PRG-RAM disc.Cache below stack
	SegaCDSubHeaderMagicAddr = uint32(0x00008048) // uint32: SegaCDSubHeaderMagic ("CDS2")
	SegaCDSubINT2CountAddr   = uint32(0x0000804C) // uint32: incremented by Dual-CPU Boot SP INT2 handler
	SegaCDSubHeaderMagic     = uint32(0x43445332) // "CDS2"
	SegaCDDualSubBase        = uint32(0x00008080)
	SegaCDDualSubStackTop    = uint32(0x00080000)
	SegaCDDualSubMinStack    = uint32(8192) // 8 KB default Sub-CPU stack

	scdDefaultVolumeName = "CHIBITEN    "
	scdDefaultSystemName = "SEGABOOTDISC"
	scdDefaultRegion     = "U"
)

// SegaCDConfig describes inputs for building a bootable Sega CD ISO-9660 image.
//
// Region security block handling (LBA 0 $0200-$07FF):
//   - Provide SecurityBlock (<= 0x600 bytes), OR
//   - Provide BIOSPath pointing to a user-supplied 128 KB Sega CD BIOS ROM so
//     the matching US/EU/JP security block is extracted locally at build time.
//   - If neither is provided, BuildSegaCDISO emits a clean-room branch stub
//     suitable for unit tests and security-free development BIOSes (never
//     copyrighted Sega bytes).
type SegaCDConfig struct {
	Title         string
	DomesticTitle string
	OverseasTitle string
	Copyright     string
	Serial        string
	Region        string
	VolumeID      string

	MainProgram   []byte    // Stored as MAIN.BIN in ISO-9660 root directory
	SubBin        []byte    // Optional Dual-CPU Sub-68K binary stored as SUB.BIN in ISO-9660 root dir
	SH2Bin        []byte    // Optional Sega 32X CD SH-2 SDRAM binary stored as SH2.BIN in ISO-9660 root dir
	Is32XCD       bool      // When true (or len(SH2Bin) > 0), emit 32X CD header ("SEGA 32X        ") and 32X CD IP
	SubProgram    []byte    // Optional custom SP binary (alias for SPBinary)
	IPBinary      []byte    // Optional custom IP binary (defaults to BuildDefaultSegaCDIP)
	SPBinary      []byte    // Optional custom SP binary (defaults to BuildDualCPUSegaCDSP when SubBin set, else BuildDefaultSegaCDSP)
	Files         []ISOFile // Additional ISO-9660 root directory files
	SecurityBlock []byte    // Optional caller-provided security block for $0200-$07FF
	BIOSPath      string    // Optional path to user-supplied Sega CD BIOS for local extraction
}

// SegaCDMainConfig configures a Main-CPU game binary linked to execute from
// Sega CD Word RAM 2M ($200000..$23FFFF) with mutable state in WRAM ($FF0080..$FFFBFF)
// after the VBlank counter ($FF0000) and WRAM trampoline region ($FF0004..$FF007F).
type SegaCDMainConfig struct {
	Unit        *m68k.CompiledUnit
	Code        []byte
	Rodata      []byte
	Data        []byte
	BSSSize     uint32
	EntryOffset uint32
	StackBytes  uint32
}

// BuildSegaCDMainBinary links a Main-CPU program into a flat binary designed to
// be loaded into Word RAM 2M ($00200000) as MAIN.BIN by the Sega CD IP loader.
func BuildSegaCDMainBinary(cfg SegaCDMainConfig) ([]byte, error) {
	cu, stackBytes, err := normalizeSegaCDMainUnit(cfg)
	if err != nil {
		return nil, err
	}

	hasHBlank := cu.HBlankSymbol != ""
	stub, err := emitSegaCDMainBootStub(len(cu.Data) > 0, cu.BSSSize > 0, hasHBlank)
	if err != nil {
		return nil, err
	}
	codeBase := SegaCDWordRAMMain2M + uint32(len(stub.bytes))
	if codeBase%2 != 0 {
		return nil, fmt.Errorf("rom: unaligned Sega CD main code base 0x%X", codeBase)
	}

	linked, err := m68k.Link(cu, codeBase, SegaCDWRAMDataStart)
	if err != nil {
		return nil, err
	}

	payloadEnd := linked.ROMDataBase + uint32(len(linked.Data))
	maxMainEnd := SegaCDWordRAMMain2MEnd - SegaCDWordRAM2MStageReserve
	if payloadEnd > maxMainEnd {
		return nil, fmt.Errorf("rom: Sega CD MAIN.BIN size %d bytes exceeds %d-byte Word RAM 2M limit (2 KB top staging slot reserved)",
			payloadEnd-SegaCDWordRAMMain2M, maxMainEnd-SegaCDWordRAMMain2M)
	}
	wramEnd := linked.WRAMBSSBase + linked.BSSSize
	if wramEnd > SegaCDInitialSSP || (stackBytes > 0 && (stackBytes > SegaCDInitialSSP-SegaCDWRAMDataStart || wramEnd+stackBytes > SegaCDInitialSSP)) {
		return nil, fmt.Errorf("rom: Sega CD Main WRAM static (%d B) + stack (%d B) exceeds safe WRAM limit below $FFFC00",
			wramEnd-SegaCDWRAMDataStart, stackBytes)
	}

	// Patch WRAM trampoline copy source address in the boot stub.
	binary.BigEndian.PutUint32(stub.bytes[stub.wramBlobSrcOff:stub.wramBlobSrcOff+4], SegaCDWordRAMMain2M+uint32(stub.wramBlobOff))

	// Point BIOS VBlank jump vector ($FFFD0C) to the WRAM-resident VBlank ISR ($FF0008),
	// and HBlank jump vector ($FFFD06) to the WRAM-resident RTE ($FF0010) unless a custom HBlank handler is linked.
	vblankAddr := SegaCDWRAMVBlankISRAddr
	hblankAddr := SegaCDWRAMHBlankRTEAddr
	if hasHBlank {
		hblankAddr = SegaCDWordRAMMain2M + uint32(stub.hblankISROff)
		binary.BigEndian.PutUint32(stub.bytes[stub.hblankCallOff:stub.hblankCallOff+4], linked.HBlankAddr)
	}
	binary.BigEndian.PutUint32(stub.bytes[stub.vblankPtrOff:stub.vblankPtrOff+4], vblankAddr)
	binary.BigEndian.PutUint32(stub.bytes[stub.hblankPtrOff:stub.hblankPtrOff+4], hblankAddr)

	if len(linked.Data) > 0 {
		binary.BigEndian.PutUint32(stub.bytes[stub.romDataOff:stub.romDataOff+4], linked.ROMDataBase)
		binary.BigEndian.PutUint32(stub.bytes[stub.wramDataOff:stub.wramDataOff+4], linked.WRAMDataBase)
		binary.BigEndian.PutUint16(stub.bytes[stub.dataCountOff:stub.dataCountOff+2], uint16(len(linked.Data)/2-1))
	}
	if linked.BSSSize > 0 {
		binary.BigEndian.PutUint32(stub.bytes[stub.wramBSSOff:stub.wramBSSOff+4], linked.WRAMBSSBase)
		binary.BigEndian.PutUint16(stub.bytes[stub.bssCountOff:stub.bssCountOff+2], uint16(linked.BSSSize/2-1))
	}
	binary.BigEndian.PutUint32(stub.bytes[stub.entryOff:stub.entryOff+4], linked.EntryAddr)

	out := make([]byte, payloadEnd-SegaCDWordRAMMain2M)
	copy(out[0:], stub.bytes)
	copy(out[linked.CodeBase-SegaCDWordRAMMain2M:], linked.Code)
	copy(out[linked.RodataBase-SegaCDWordRAMMain2M:], linked.Rodata)
	copy(out[linked.ROMDataBase-SegaCDWordRAMMain2M:], linked.Data)
	return out, nil
}

// BuildSegaCDMainWRAMBinary links a Main-CPU program (<= ~63 KB total including
// .text, .rodata, .data, .bss, and stack) to execute directly from Main-CPU WRAM
// ($00FF0080..$00FFFBFF). The resulting MAIN.BIN starts with a relocating boot
// stub at Word RAM $200000 that copies the program into WRAM and jumps into WRAM,
// freeing all 256 KB of Word RAM for 1M/1M double-buffered ASIC and streaming
// with zero Main-CPU stalls.
func BuildSegaCDMainWRAMBinary(cfg SegaCDMainConfig) ([]byte, error) {
	cu, stackBytes, err := normalizeSegaCDMainUnit(cfg)
	if err != nil {
		return nil, err
	}

	hasHBlank := cu.HBlankSymbol != ""
	var hblankReserve uint32
	if hasHBlank {
		hblankReserve = 16
	}

	codeBase := SegaCDWRAMDataStart + hblankReserve
	linked, err := m68k.LinkWithConfig(cu, m68k.LinkConfig{
		CodeBase:        codeBase,
		CodeMaxEnd:      SegaCDInitialSSP,
		SingleRegionRAM: true,
	})
	if err != nil {
		return nil, fmt.Errorf("rom: Sega CD WRAM-resident link failed (use -cd-layout=2m for binaries > ~63 KB): %w", err)
	}

	wramEnd := linked.ImageEnd
	maxWRAM := SegaCDInitialSSP - SegaCDWRAMDataStart
	if wramEnd > SegaCDInitialSSP || (stackBytes > 0 && (stackBytes > maxWRAM || wramEnd+stackBytes > SegaCDInitialSSP)) {
		return nil, fmt.Errorf("rom: Sega CD WRAM-resident binary (%d B) + stack (%d B) exceeds %d-byte WRAM budget below $FFFC00 (use -cd-layout=2m for larger binaries)",
			wramEnd-SegaCDWRAMDataStart, stackBytes, maxWRAM)
	}

	stub, err := emitSegaCDMainWRAMBootStub(linked.BSSSize > 0)
	if err != nil {
		return nil, err
	}

	// Assemble the WRAM-resident payload: [optional 16B HBlank ISR] + .text + .rodata + .data.
	payloadEnd := linked.ROMDataBase + uint32(len(linked.Data))
	if payloadEnd%2 != 0 {
		payloadEnd++
	}
	payloadLen := payloadEnd - SegaCDWRAMDataStart
	if payloadLen == 0 || payloadLen%2 != 0 || payloadLen/2 > 0xFFFF {
		return nil, fmt.Errorf("rom: invalid Sega CD WRAM payload length %d", payloadLen)
	}
	wramPayload := make([]byte, payloadLen)
	hblankAddr := SegaCDWRAMHBlankRTEAddr
	if hasHBlank {
		hblankISR, err := emitWRAMHBlankISR(linked.HBlankAddr)
		if err != nil {
			return nil, fmt.Errorf("rom: WRAM HBlank ISR encode error: %w", err)
		}
		if uint32(len(hblankISR)) != hblankReserve {
			return nil, fmt.Errorf("rom: unexpected WRAM HBlank ISR size %d (want %d)", len(hblankISR), hblankReserve)
		}
		copy(wramPayload[0:], hblankISR)
		hblankAddr = SegaCDWRAMDataStart
	}
	copy(wramPayload[linked.CodeBase-SegaCDWRAMDataStart:], linked.Code)
	copy(wramPayload[linked.RodataBase-SegaCDWRAMDataStart:], linked.Rodata)
	copy(wramPayload[linked.ROMDataBase-SegaCDWRAMDataStart:], linked.Data)

	// Patch boot stub addresses.
	binary.BigEndian.PutUint32(stub.bytes[stub.wramBlobSrcOff:stub.wramBlobSrcOff+4], SegaCDWordRAMMain2M+uint32(stub.wramBlobOff))
	binary.BigEndian.PutUint32(stub.bytes[stub.imgSrcOff:stub.imgSrcOff+4], SegaCDWordRAMMain2M+uint32(len(stub.bytes)))
	binary.BigEndian.PutUint32(stub.bytes[stub.imgDstOff:stub.imgDstOff+4], SegaCDWRAMDataStart)
	binary.BigEndian.PutUint16(stub.bytes[stub.imgCountOff:stub.imgCountOff+2], uint16(payloadLen/2-1))

	if linked.BSSSize > 0 {
		binary.BigEndian.PutUint32(stub.bytes[stub.wramBSSOff:stub.wramBSSOff+4], linked.WRAMBSSBase)
		binary.BigEndian.PutUint16(stub.bytes[stub.bssCountOff:stub.bssCountOff+2], uint16(linked.BSSSize/2-1))
	}
	binary.BigEndian.PutUint32(stub.bytes[stub.vblankPtrOff:stub.vblankPtrOff+4], SegaCDWRAMVBlankISRAddr)
	binary.BigEndian.PutUint32(stub.bytes[stub.hblankPtrOff:stub.hblankPtrOff+4], hblankAddr)
	binary.BigEndian.PutUint32(stub.bytes[stub.entryOff:stub.entryOff+4], linked.EntryAddr)

	out := make([]byte, len(stub.bytes)+len(wramPayload))
	copy(out[0:], stub.bytes)
	copy(out[len(stub.bytes):], wramPayload)
	return out, nil
}

// SegaCDSubConfig configures a Dual-CPU Sub-68K game binary (SUB.BIN) linked to
// execute from Sub-CPU PRG-RAM ($008080..$07DFFF) alongside the resident Boot SP
// ($006000..$00807F) and an 8 KB+ Sub-CPU stack at the top of 512 KB PRG-RAM.
type SegaCDSubConfig struct {
	Unit        *m68k.CompiledUnit
	Code        []byte
	Rodata      []byte
	Data        []byte
	BSSSize     uint32
	EntryOffset uint32
	StackBytes  uint32
}

// SegaCDSubStats reports exact PRG-RAM section sizes and free dynamic disc.Cache
// headroom for a linked Dual-CPU Sub-68K binary (SUB.BIN).
type SegaCDSubStats struct {
	StubBytes     uint32
	CodeBytes     uint32
	RodataBytes   uint32
	DataBytes     uint32
	BSSBytes      uint32
	StackBytes    uint32
	TotalBytes    uint32 // Stub + Code + Rodata + Data + BSS + Stack
	CacheBase     uint32 // 8-byte aligned PRG-RAM start of free dynamic disc.Cache
	CacheCapacity uint32 // Available PRG-RAM bytes for dynamic disc.Cache
}

// BuildSegaCDSubBinary links a Dual-CPU Sub-68K Go program into a flat SUB.BIN
// image loaded at SegaCDDualSubBase ($008080) by BuildDualCPUSegaCDSP.
// Its boot stub switches SP to $080000, records free PRG-RAM cache bounds at
// $008040/$008044/$008048, zeroes .bss, enables interrupts, and calls main().
func BuildSegaCDSubBinary(cfg SegaCDSubConfig) ([]byte, SegaCDSubStats, error) {
	cu, stackBytes, err := normalizeSegaCDMainUnit(SegaCDMainConfig(cfg))
	if err != nil {
		return nil, SegaCDSubStats{}, err
	}

	stackReserve := stackBytes
	if stackReserve < SegaCDDualSubMinStack {
		stackReserve = SegaCDDualSubMinStack
	}
	// Align stack reserve up to 256 bytes so CacheEnd is clean and 8-byte aligned.
	stackReserve = (stackReserve + 255) &^ 255
	if stackReserve >= SegaCDDualSubStackTop-SegaCDDualSubBase {
		return nil, SegaCDSubStats{}, fmt.Errorf("rom: Sega CD Sub-68K stack (%d B) exceeds PRG-RAM capacity (%d B)",
			stackReserve, SegaCDDualSubStackTop-SegaCDDualSubBase)
	}
	cacheEnd := SegaCDDualSubStackTop - stackReserve

	stub, err := emitSegaCDDualSubBootStub(cu.BSSSize > 0)
	if err != nil {
		return nil, SegaCDSubStats{}, err
	}
	codeBase := SegaCDDualSubBase + uint32(len(stub.bytes))
	if codeBase%2 != 0 {
		return nil, SegaCDSubStats{}, fmt.Errorf("rom: unaligned Sega CD Sub-68K code base 0x%X", codeBase)
	}

	linked, err := m68k.LinkWithConfig(cu, m68k.LinkConfig{
		CodeBase:        codeBase,
		CodeMaxEnd:      cacheEnd,
		SingleRegionRAM: true,
	})
	if err != nil {
		return nil, SegaCDSubStats{}, fmt.Errorf("rom: Sega CD Sub-68K PRG-RAM link failed (budget %d B below stack): %w",
			cacheEnd-SegaCDDualSubBase, err)
	}

	cacheBase := (linked.ImageEnd + 7) &^ 7
	if cacheBase > cacheEnd {
		return nil, SegaCDSubStats{}, fmt.Errorf("rom: Sega CD Sub-68K binary (%d B) + stack (%d B) exceeds PRG-RAM limit (%d B)",
			linked.ImageEnd-SegaCDDualSubBase, stackReserve, SegaCDDualSubStackTop-SegaCDDualSubBase)
	}

	binary.BigEndian.PutUint32(stub.bytes[stub.cacheBaseOff:stub.cacheBaseOff+4], cacheBase)
	binary.BigEndian.PutUint32(stub.bytes[stub.cacheEndOff:stub.cacheEndOff+4], cacheEnd)
	if linked.BSSSize > 0 {
		binary.BigEndian.PutUint32(stub.bytes[stub.bssBaseOff:stub.bssBaseOff+4], linked.WRAMBSSBase)
		binary.BigEndian.PutUint32(stub.bytes[stub.bssCountOff:stub.bssCountOff+4], linked.BSSSize/2)
	}
	binary.BigEndian.PutUint32(stub.bytes[stub.entryOff:stub.entryOff+4], linked.EntryAddr)

	payloadEnd := linked.ROMDataBase + uint32(len(linked.Data))
	if payloadEnd%2 != 0 {
		payloadEnd++
	}
	out := make([]byte, payloadEnd-SegaCDDualSubBase)
	copy(out[0:], stub.bytes)
	copy(out[linked.CodeBase-SegaCDDualSubBase:], linked.Code)
	copy(out[linked.RodataBase-SegaCDDualSubBase:], linked.Rodata)
	copy(out[linked.ROMDataBase-SegaCDDualSubBase:], linked.Data)

	stats := SegaCDSubStats{
		StubBytes:     uint32(len(stub.bytes)),
		CodeBytes:     uint32(len(linked.Code)),
		RodataBytes:   uint32(len(linked.Rodata)),
		DataBytes:     uint32(len(linked.Data)),
		BSSBytes:      linked.BSSSize,
		StackBytes:    stackReserve,
		TotalBytes:    (linked.ImageEnd - SegaCDDualSubBase) + stackReserve,
		CacheBase:     cacheBase,
		CacheCapacity: cacheEnd - cacheBase,
	}
	return out, stats, nil
}

func normalizeSegaCDMainUnit(cfg SegaCDMainConfig) (*m68k.CompiledUnit, uint32, error) {
	if cfg.Unit != nil {
		if len(cfg.Code) > 0 || len(cfg.Rodata) > 0 || len(cfg.Data) > 0 || cfg.BSSSize > 0 {
			return nil, 0, fmt.Errorf("rom: specify either SegaCDMainConfig.Unit or raw Code/Rodata/Data/BSSSize, not both")
		}
		sb := cfg.StackBytes
		if cfg.Unit.StackBytes > sb {
			sb = cfg.Unit.StackBytes
		}
		return cfg.Unit, sb, nil
	}
	if len(cfg.Code) == 0 {
		return nil, 0, fmt.Errorf("rom: SegaCDMainConfig requires non-empty Code or Unit")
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

// BuildSegaCDISO builds a bootable Sega CD ISO-9660 Mode 1 disc image.
func BuildSegaCDISO(cfg SegaCDConfig) ([]byte, error) {
	if len(cfg.SecurityBlock) > 0 && cfg.BIOSPath != "" {
		return nil, fmt.Errorf("rom: specify either SegaCDConfig.SecurityBlock or BIOSPath, not both")
	}
	if len(cfg.SPBinary) > 0 && len(cfg.SubProgram) > 0 {
		return nil, fmt.Errorf("rom: specify either SegaCDConfig.SPBinary or SubProgram, not both")
	}

	region, err := normalizeSegaCDRegion(cfg.Region)
	if err != nil {
		return nil, err
	}

	// 1. Resolve security block ($0200-$07FF).
	var secBlock []byte
	switch {
	case len(cfg.SecurityBlock) > 0:
		if len(cfg.SecurityBlock) > SegaCDSecurityBlockSize {
			return nil, fmt.Errorf("rom: SecurityBlock size %d exceeds %d-byte limit ($0200-$07FF)", len(cfg.SecurityBlock), SegaCDSecurityBlockSize)
		}
		secBlock = cfg.SecurityBlock
	case cfg.BIOSPath != "":
		bios, err := os.ReadFile(cfg.BIOSPath)
		if err != nil {
			return nil, fmt.Errorf("rom: read Sega CD BIOS %q: %w", cfg.BIOSPath, err)
		}
		secBlock, err = ExtractSegaCDSecurityBlock(bios, region)
		if err != nil {
			return nil, err
		}
	default:
		secBlock, err = BuildCleanRoomSecurityStub()
		if err != nil {
			return nil, err
		}
	}

	is32XCD := cfg.Is32XCD || len(cfg.SH2Bin) > 0

	// 2. Resolve Main-CPU IP and Sub-CPU SP binaries.
	ipBin := cfg.IPBinary
	if len(ipBin) == 0 {
		if is32XCD {
			ipBin, err = Build32XCDIP()
		} else {
			ipBin, err = BuildDefaultSegaCDIP()
		}
		if err != nil {
			return nil, err
		}
	}
	spBin := cfg.SPBinary
	if len(spBin) == 0 {
		spBin = cfg.SubProgram
	}
	if len(spBin) == 0 {
		if len(cfg.SubBin) > 0 {
			spBin, err = BuildDualCPUSegaCDSP()
		} else {
			spBin, err = BuildDefaultSegaCDSP()
		}
		if err != nil {
			return nil, err
		}
	}

	// 3. Layout System Area (LBA 0..15, 32 KB).
	// LBA 0: $0000-$00FF disc header, $0100-$01FF MD header, $0200-$07FF security block.
	// LBA 1..: IP binary (padded to 2048B boundary), then SP binary (padded to 2048B boundary).
	ipPaddedLen := alignSector(len(ipBin))
	spDiscOffset := SegaCDIPDiscOffset + ipPaddedLen
	spPaddedLen := alignSector(len(spBin))
	if spDiscOffset+spPaddedLen > ISOSystemAreaBytes {
		return nil, fmt.Errorf("rom: IP (%d B) + SP (%d B) exceeds 30 KB Sega CD system area (LBA 1..15)", len(ipBin), len(spBin))
	}

	sysArea := make([]byte, ISOSystemAreaBytes)

	// Disc header at $0000-$00FF.
	ipLoadSize := uint32(SegaCDSecurityBlockSize + len(ipBin))
	if ipLoadSize%2 != 0 {
		ipLoadSize++
	}
	writeSegaCDDiscHeader(sysArea[0x0000:0x0100], cfg, uint32(SegaCDSecurityBlockOffset), ipLoadSize, uint32(spDiscOffset), uint32(spPaddedLen))

	// Standard Mega Drive header at $0100-$01FF.
	mdCfg := MegaDriveConfig{
		Copyright:     cfg.Copyright,
		DomesticTitle: firstNonEmpty(cfg.DomesticTitle, cfg.Title, "CHIBITEN CD"),
		OverseasTitle: firstNonEmpty(cfg.OverseasTitle, cfg.DomesticTitle, cfg.Title, "CHIBITEN CD"),
		Serial:        firstNonEmpty(cfg.Serial, mdHeaderDefaultSerial),
		Region:        region,
	}
	if err := writeSegaHeader(sysArea[0x0100:0x0200], mdCfg, uint32(SegaCDWordRAM2MSize-1), false); err != nil {
		return nil, err
	}
	if is32XCD {
		copyPadded(sysArea[0x0100:0x0110], s32xHeaderConsoleName)
	}

	// Security block ($0200-$07FF), IP ($0800+), and SP (spDiscOffset+).
	copy(sysArea[SegaCDSecurityBlockOffset:SegaCDSecurityBlockOffset+SegaCDSecurityBlockSize], secBlock)
	copy(sysArea[SegaCDIPDiscOffset:], ipBin)
	copy(sysArea[spDiscOffset:], spBin)

	// 4. Collect ISO-9660 files (MAIN.BIN + optional SUB.BIN + optional SH2.BIN + extra files).
	files := make([]ISOFile, 0, len(cfg.Files)+3)
	if len(cfg.MainProgram) > 0 {
		files = append(files, ISOFile{Name: "MAIN.BIN", Data: cfg.MainProgram})
	}
	if len(cfg.SubBin) > 0 {
		files = append(files, ISOFile{Name: "SUB.BIN", Data: cfg.SubBin})
	}
	if len(cfg.SH2Bin) > 0 {
		files = append(files, ISOFile{Name: "SH2.BIN", Data: cfg.SH2Bin})
	}
	files = append(files, cfg.Files...)

	volID := firstNonEmpty(cfg.VolumeID, cfg.Title, isoDefaultVolumeID)
	img, err := BuildISO9660(ISOConfig{
		SystemArea:    sysArea,
		SystemID:      isoDefaultSystemID,
		VolumeID:      volID,
		ApplicationID: "CHIBITEN",
		Files:         files,
	})
	if err != nil {
		return nil, err
	}
	return img.Data, nil
}

// ExtractSegaCDSecurityBlock extracts the region security block from a
// user-supplied 128 KB Sega CD BIOS ROM image without embedding any copyrighted
// Sega bytes in Chibiten.
func ExtractSegaCDSecurityBlock(bios []byte, region string) ([]byte, error) {
	if len(bios) != SegaCDBIOSExpectedSize {
		return nil, fmt.Errorf("rom: invalid Sega CD BIOS size %d bytes (expected %d bytes / 128 KB)", len(bios), SegaCDBIOSExpectedSize)
	}
	if !bytes.Contains(bios[0x0100:0x0120], []byte("SEGA")) {
		return nil, fmt.Errorf("rom: invalid Sega CD BIOS header (missing SEGA signature at $0100)")
	}
	normRegion, err := normalizeSegaCDRegion(region)
	if err != nil {
		return nil, err
	}
	biosRegion := strings.TrimSpace(string(bios[0x01F0:0x0200]))
	if biosRegion != "" && !strings.Contains(biosRegion, normRegion) {
		return nil, fmt.Errorf("rom: Sega CD BIOS region %q does not match requested region %q", biosRegion, normRegion)
	}

	// Locate security block via standard ASCII anchor present in Sega CD BIOSes
	// (or the clean-room test marker "CHIBISEC" in synthetic unit-test BIOSes).
	if idx := bytes.Index(bios, []byte("CHIBISEC")); idx >= 0 && idx+SegaCDSecurityBlockSize <= len(bios) {
		out := make([]byte, SegaCDSecurityBlockSize)
		copy(out, bios[idx:idx+SegaCDSecurityBlockSize])
		return out, nil
	}

	anchor := []byte("PRODUCED BY OR UNDER LICENSE")
	idx := bytes.Index(bios, anchor)
	if idx < 0 {
		return nil, fmt.Errorf("rom: could not locate region security block in Sega CD BIOS")
	}
	// In Sega CD BIOS ROMs, the 68000 security code precedes the license text
	// by up to 0x200 bytes; scan backward on even boundaries for a 68k BRA.W
	// (0x6000) or LEA (0x41FA) prologue.
	start := idx
	searchMin := idx - 0x200
	if searchMin < 0x0200 {
		searchMin = 0x0200
	}
	for off := idx &^ 1; off >= searchMin; off -= 2 {
		op := binary.BigEndian.Uint16(bios[off : off+2])
		if op == 0x6000 || op == 0x41FA {
			start = off
			break
		}
	}
	end := start + SegaCDSecurityBlockSize
	if end > len(bios) {
		end = len(bios)
	}
	out := make([]byte, SegaCDSecurityBlockSize)
	copy(out, bios[start:end])
	return out, nil
}

// GenerateCUE generates a standard Sega CD CUE sheet referencing isoFilename as
// Track 01 (MODE1/2048) and optional Red Book CD-DA audio tracks as Track 02..99.
func GenerateCUE(isoFilename string, audioTracks []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "FILE %q BINARY\n", isoFilename)
	b.WriteString("  TRACK 01 MODE1/2048\n")
	b.WriteString("    INDEX 01 00:00:00\n")

	for i, track := range audioTracks {
		trackNum := i + 2
		fileType := "BINARY"
		if strings.EqualFold(filepath.Ext(track), ".wav") {
			fileType = "WAVE"
		}
		fmt.Fprintf(&b, "FILE %q %s\n", track, fileType)
		fmt.Fprintf(&b, "  TRACK %02d AUDIO\n", trackNum)
		if i == 0 {
			b.WriteString("    PREGAP 00:02:00\n")
		}
		b.WriteString("    INDEX 01 00:00:00\n")
	}
	return b.String()
}

func writeSegaCDDiscHeader(hdr []byte, cfg SegaCDConfig, ipOffset, ipSize, spOffset, spSize uint32) {
	for i := range hdr {
		hdr[i] = ' '
	}
	copy(hdr[0x00:0x10], SegaCDHeaderMagic)
	copy(hdr[0x10:0x1C], firstNonEmpty(strings.ToUpper(cfg.VolumeID), strings.ToUpper(cfg.Title), scdDefaultVolumeName))
	binary.BigEndian.PutUint16(hdr[0x1C:0x1E], 0x0100) // Volume version 1.00
	binary.BigEndian.PutUint16(hdr[0x1E:0x20], 0x0001) // Volume type: CD-ROM

	copy(hdr[0x20:0x2C], scdDefaultSystemName)
	binary.BigEndian.PutUint16(hdr[0x2C:0x2E], 0x0100) // System version 1.00
	binary.BigEndian.PutUint16(hdr[0x2E:0x30], 0x0000) // System type

	binary.BigEndian.PutUint32(hdr[0x30:0x34], ipOffset)
	binary.BigEndian.PutUint32(hdr[0x34:0x38], ipSize)
	binary.BigEndian.PutUint32(hdr[0x38:0x3C], 0x00000000) // IP entry offset relative to $FF0000
	binary.BigEndian.PutUint32(hdr[0x3C:0x40], 0x00000000) // IP work RAM size

	binary.BigEndian.PutUint32(hdr[0x40:0x44], spOffset)
	binary.BigEndian.PutUint32(hdr[0x44:0x48], spSize)
	binary.BigEndian.PutUint32(hdr[0x48:0x4C], 0x00000000) // SP entry offset relative to $006000
	binary.BigEndian.PutUint32(hdr[0x4C:0x50], 0x00000000) // SP work RAM size
}

func normalizeSegaCDRegion(region string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(region)) {
	case "", "U", "US", "USA":
		return "U", nil
	case "E", "EU", "EUR", "EUROPE":
		return "E", nil
	case "J", "JP", "JPN", "JAPAN":
		return "J", nil
	default:
		return "", fmt.Errorf("rom: unsupported Sega CD region %q (want U/US, E/EU, or J/JP)", region)
	}
}

func alignSector(n int) int {
	if n <= 0 {
		return 0
	}
	return ((n + ISOSectorSize - 1) / ISOSectorSize) * ISOSectorSize
}
