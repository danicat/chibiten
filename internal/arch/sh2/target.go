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

// Package sh2 defines the Hitachi SH-2 target specification constants and
// Milestone 2 expansion codegen seam for Sega 32X Master and Slave CPUs.
package sh2

import (
	"errors"
	"fmt"

	"github.com/danicat/chibiten/internal/ir"
)

// ErrTargetNotImplemented indicates that SH-2 native codegen is reserved for
// Milestone 2 Sega 32X support and fails fast in Milestone 1.
var ErrTargetNotImplemented = errors.New("sh2: target codegen is not implemented in Milestone 1")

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

	// FP is the optional frame pointer (R14).
	FP = R14
	// SP is the hardware stack pointer (R15).
	SP = R15
)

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
// constants from Specifications 02 and 04.
const (
	InstrSizeBytes     = 2
	NopOpcode          = uint16(0x0009)
	DelaySlotCount     = 1
	LiteralPoolAlign   = 4
	LiteralPoolMaxDisp = 1020 // disp8 * 4 bytes ahead of PC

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
	CachedFBBase      = uint32(0x04000000)
	UncachedFBBase    = uint32(0x24000000)
	CachedSDRAMBase   = uint32(0x06000000)
	UncachedSDRAMBase = uint32(0x26000000)
	UncachedIOBase    = uint32(0x20004000)
	CommRegBase       = uint32(0x20004020)
	CachePurgeBase    = uint32(0x40000000)
	DataArrayBase     = uint32(0xC0000000)
)

// CompiledUnit holds machine code and section payloads for an SH-2 CPUUnit.
type CompiledUnit struct {
	Core   ir.Arch
	Code   []byte
	Rodata []byte
	Data   []byte
	BSSLen uint32
}

// Target defines the Hitachi SH-2 code generator contract.
type Target struct {
	Core ir.Arch
}

// NewTarget constructs an SH-2 target for ArchSH2Master or ArchSH2Slave.
func NewTarget(core ir.Arch) (*Target, error) {
	if core != ir.ArchSH2Master && core != ir.ArchSH2Slave {
		return nil, fmt.Errorf("sh2: invalid SH-2 core %s", core)
	}
	return &Target{Core: core}, nil
}

// CompileUnit compiles an SH-2 CPUUnit into native machine code.
// In Milestone 1, this fails fast with ErrTargetNotImplemented.
func (t *Target) CompileUnit(unit *ir.CPUUnit) (*CompiledUnit, error) {
	if unit == nil {
		return nil, fmt.Errorf("sh2: cannot compile nil CPUUnit")
	}
	if unit.Arch != ir.ArchSH2Master && unit.Arch != ir.ArchSH2Slave {
		return nil, fmt.Errorf("sh2: expected SH-2 CPUUnit, got %s", unit.Arch)
	}
	return nil, fmt.Errorf("%w: %s", ErrTargetNotImplemented, unit.Arch)
}
