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

// Package sh2 implements the pure-Go Hitachi SH-2 (SH7604) compiler backend
// and linker for Sega 32X Master and Slave CPUs.
package sh2

import (
	"errors"
	"fmt"

	"github.com/danicat/chibiten/internal/ir"
)

// ErrTargetNotImplemented is retained for API compatibility with Milestone 1 callers.
var ErrTargetNotImplemented = errors.New("sh2: target codegen is not implemented")

// General-purpose and control register identifiers on Hitachi SH-2.
type Reg uint8

const (
	R0 Reg = iota
	R1
	R2
	R3
	R4
	R5
	R6
	R7
	R8
	R9
	R10
	R11
	R12
	R13
	R14
	R15

	// FP is the frame pointer (R14).
	FP = R14
	// SP is the hardware stack pointer (R15).
	SP = R15
)

// String returns the canonical SH-2 register name.
func (r Reg) String() string {
	return fmt.Sprintf("R%d", r)
}

// System and control register identifiers on Hitachi SH-2.
type SysReg uint8

const (
	SysPR SysReg = iota
	SysGBR
	SysVBR
	SysSR
	SysMACH
	SysMACL
)

// Architecture, instruction encoding, delay slot, literal pool, and memory map
// constants from Specifications 02, 04, and 06.
const (
	InstrSizeBytes       = 2
	NopOpcode            = uint16(0x0009)
	DelaySlotCount       = 1
	LiteralPoolAlign     = 4
	LiteralPoolMaxDisp   = 1020 // disp8 * 4 bytes ahead of (PC & ^3) + 4
	LiteralPoolMaxDisp16 = 510  // disp8 * 2 bytes ahead of PC + 4

	CacheLineBytes = 16
	CacheSizeBytes = 4096

	// Calling convention register ranges.
	FirstArgReg         = R4
	LastArgReg          = R7
	FirstCalleeSavedReg = R8
	LastCalleeSavedReg  = R13

	// 32X SH-2 physical address spaces (bits 31..29 select cache behavior).
	CachedROMBase     = uint32(0x02000000)
	UncachedROMBase   = uint32(0x22000000)
	CartROMMaxSize    = uint32(0x00400000) // 4 MB Cartridge ROM window
	CachedFBBase      = uint32(0x04000000)
	UncachedFBBase    = uint32(0x24000000)
	CachedSDRAMBase   = uint32(0x06000000)
	UncachedSDRAMBase = uint32(0x26000000)
	SDRAMSize         = uint32(0x00040000) // 256 KB shared SDRAM
	UncachedIOBase    = uint32(0x20004000)
	CommRegBase       = uint32(0x20004020)
	CachePurgeBase    = uint32(0x40000000)
	DataArrayBase     = uint32(0xC0000000)

	// SH7604 on-chip 32-bit MMIO Divider registers (0xFFFFFF00-0xFFFFFF1F).
	DivisorReg         = uint32(0xFFFFFF00) // DVSR: 32-bit divisor
	DividendReg        = uint32(0xFFFFFF04) // DVDNT: 32-bit dividend (write starts 32/32 div)
	DivCtrlReg         = uint32(0xFFFFFF08) // DVCR: divider control/overflow status
	DivVCRReg          = uint32(0xFFFFFF0C) // VCRDIV: divider interrupt vector
	DividendHReg       = uint32(0xFFFFFF10) // DVDNTH: high 32-bit dividend / 32-bit remainder
	DividendLReg       = uint32(0xFFFFFF14) // DVDNTL: low 32-bit dividend / 32-bit quotient
	DividendHShadowReg = uint32(0xFFFFFF18) // DVDNTUH: shadow remainder
	DividendLShadowReg = uint32(0xFFFFFF1C) // DVDNTUL: shadow quotient

	// SR interrupt mask field (bits 7..4 = I3..I0).
	SRIMaskAll  = uint32(0x000000F0)
	SRIMaskMask = uint32(0xFFFFFF0F)
)

// DividerMode selects how 32-bit integer division and modulo are lowered.
type DividerMode uint8

const (
	// DividerSoftware lowers 32-bit / and % to a per-core DIV0S/DIV1 helper.
	DividerSoftware DividerMode = iota
	// DividerHardware lowers 32-bit / and % to an IRQ-guarded SH7604 MMIO
	// divider (0xFFFFFF00-0xFFFFFF1F) helper.
	DividerHardware
)

// CompileOptions configures SH-2 code generation behavior.
type CompileOptions struct {
	DividerMode DividerMode
}

// Section identifies which binary segment owns a symbol or relocation.
type Section uint8

const (
	SecCode Section = iota
	SecRodata
	SecData
	SecBSS
)

// String returns the ELF-style section name.
func (s Section) String() string {
	switch s {
	case SecCode:
		return ".text"
	case SecRodata:
		return ".rodata"
	case SecData:
		return ".data"
	case SecBSS:
		return ".bss"
	default:
		return fmt.Sprintf("section(%d)", s)
	}
}

// SymbolDef records the section and section-relative byte offset of a symbol.
type SymbolDef struct {
	Name    string
	Section Section
	Offset  uint32
}

// RelocKind identifies the encoding of a relocation slot.
type RelocKind uint8

const (
	// RelocAbs32 patches a 32-bit big-endian absolute address slot.
	RelocAbs32 RelocKind = iota
)

// Reloc records an unresolved symbol reference inside a compiled section.
type Reloc struct {
	Section Section
	Offset  uint32
	Target  string
	Addend  int32
	Kind    RelocKind
}

// CompiledUnit holds machine code, static data sections, symbols, and
// relocations produced from a single SH-2 ir.CPUUnit.
type CompiledUnit struct {
	Core        ir.Arch
	Code        []byte
	Rodata      []byte
	RodataAlign uint32
	Data        []byte
	BSSLen      uint32
	EntrySymbol string
	EntryOffset uint32
	StackBytes  uint32
	Symbols     map[string]SymbolDef
	Relocs      []Reloc
}

// Target defines the Hitachi SH-2 code generator contract.
type Target struct {
	Core        ir.Arch
	DividerMode DividerMode
}

// NewTarget constructs an SH-2 target for ArchSH2Master or ArchSH2Slave.
func NewTarget(core ir.Arch) (*Target, error) {
	if core != ir.ArchSH2Master && core != ir.ArchSH2Slave {
		return nil, fmt.Errorf("sh2: invalid SH-2 core %s", core)
	}
	return &Target{Core: core}, nil
}

// CompileUnit compiles an SH-2 CPUUnit into native big-endian SH-2 machine code.
func (t *Target) CompileUnit(unit *ir.CPUUnit) (*CompiledUnit, error) {
	if unit == nil {
		return nil, fmt.Errorf("sh2: cannot compile nil CPUUnit")
	}
	if unit.Arch != ir.ArchSH2Master && unit.Arch != ir.ArchSH2Slave {
		return nil, fmt.Errorf("sh2: expected SH-2 CPUUnit, got %s", unit.Arch)
	}
	if t != nil && t.Core != unit.Arch {
		return nil, fmt.Errorf("sh2: target core %s does not match CPUUnit arch %s", t.Core, unit.Arch)
	}
	var opts CompileOptions
	if t != nil {
		opts.DividerMode = t.DividerMode
	}
	return CompileUnitWithOptions(unit, opts)
}
