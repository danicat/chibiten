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

//go:build chibiten_md || chibiten_z80

package z80

import "github.com/danicat/chibiten/internal/hal/reg"

const (
	// YM2612 hardware ports in the Z80 address space.
	YMAddr0 uint16 = 0x4000
	YMData0 uint16 = 0x4001
	YMAddr1 uint16 = 0x4002
	YMData1 uint16 = 0x4003

	// BankReg is the 9-bit serial shared-data bank register in the Z80 address space.
	BankReg uint16 = 0x6000
	// PSGPort is the SN76489 PSG write port in the Z80 address space.
	PSGPort uint16 = 0x7F11
	// DataWindowBase is the 32 KB sliding window into host immutable data (0x8000..0xFFFF).
	DataWindowBase uint16 = 0x8000
	// SharedBase is the 256-byte host<->worker shared memory window (0x1F00..0x1FFF).
	SharedBase uint16 = 0x1F00

	// Reserved shared-memory protocol header offsets (0x00..0x07).
	sharedOffCmd     uint8 = 0
	sharedOffArg     uint8 = 1
	sharedOffStatus  uint8 = 2
	sharedOffDataLo  uint8 = 4
	sharedOffDataMid uint8 = 5
	sharedOffDataHi  uint8 = 6
)

// Read8 reads one byte from an arbitrary 16-bit Z80 memory/MMIO address.
func Read8(addr uint16) uint8 {
	return reg.Read8(uint32(addr))
}

// Write8 writes one byte to an arbitrary 16-bit Z80 memory/MMIO address.
func Write8(addr uint16, val uint8) {
	reg.Write8(uint32(addr), val)
}

// YMStatus reads the YM2612 status byte (bit 7 = busy, bit 1 = Timer B overflow, bit 0 = Timer A overflow).
func YMStatus() uint8 {
	return reg.Read8(0x4000)
}

// YMWait spins until the YM2612 busy flag (bit 7 of 0x4000) clears.
func YMWait() {
	for (reg.Read8(0x4000) & 0x80) != 0 {
	}
}

// YMWrite writes a YM2612 FM register on part 0 (0x4000/0x4001) or part 1 (0x4002/0x4003).
func YMWrite(part, regAddr, val uint8) {
	for (reg.Read8(0x4000) & 0x80) != 0 {
	}
	if (part & 1) == 0 {
		reg.Write8(0x4000, regAddr)
		reg.Nop()
		reg.Nop()
		reg.Write8(0x4001, val)
	} else {
		reg.Write8(0x4002, regAddr)
		reg.Nop()
		reg.Nop()
		reg.Write8(0x4003, val)
	}
}

// YMWriteOpRun streams count bytes from the active 32 KB bank window starting at dataOff
// into consecutive YM2612 operator registers (startReg, startReg+4, ...) on part (0 or 1).
// Callers must ensure dataOff+uint16(count) <= 0x8000 (no mid-run 32 KB bank crossing).
func YMWriteOpRun(part, startReg, count uint8, dataOff uint16) {
	regAddr := startReg
	off := dataOff
	for i := uint8(0); i < count; i++ {
		YMWrite(part, regAddr, ReadData8(off))
		regAddr += 4
		off++
	}
}

// YMWriteFill writes val to count YM2612 registers (startReg, startReg+step, ...) on part (0 or 1).
func YMWriteFill(part, startReg, step, count, val uint8) {
	regAddr := startReg
	for i := uint8(0); i < count; i++ {
		YMWrite(part, regAddr, val)
		regAddr += step
	}
}

// PSGWrite writes one byte directly to the SN76489 PSG port (0x7F11).
func PSGWrite(val uint8) {
	reg.Write8(0x7F11, val)
}

// SetDataBank selects a 32 KB bank of bound host immutable data in the 0x8000..0xFFFF window.
func SetDataBank(bank uint16) {
	b := bank
	for i := uint8(0); i < 9; i++ {
		reg.Write8(0x6000, uint8(b)&1)
		b >>= 1
	}
}

// ReadData8 reads one byte from the currently selected 32 KB bound-data bank window (off 0..0x7FFF).
func ReadData8(off uint16) uint8 {
	a := uint16(0x8000) | (off & 0x7FFF)
	return reg.Read8(uint32(a))
}

// ReadData16 reads one little-endian uint16 from the active 32 KB bound-data bank window (off 0..0x7FFE).
func ReadData16(off uint16) uint16 {
	a := uint16(0x8000) | (off & 0x7FFF)
	return uint16(reg.Read8(uint32(a))) | (uint16(reg.Read8(uint32(a+1))) << 8)
}

// LoadByte reads one byte from the 256-byte shared memory window (worker side, off 0..255).
func LoadByte(off uint8) uint8 {
	a := SharedBase + uint16(off)
	return reg.Read8(uint32(a))
}

// StoreByte writes one byte to the 256-byte shared memory window (worker side, off 0..255).
func StoreByte(off uint8, val uint8) {
	a := SharedBase + uint16(off)
	reg.Write8(uint32(a), val)
}

// PendingCmd returns the current pending host command byte (0 when idle).
func PendingCmd() uint8 {
	return reg.Read8(uint32(SharedBase) + uint32(sharedOffCmd))
}

// CmdArg returns the argument byte accompanying the current host command.
func CmdArg() uint8 {
	return reg.Read8(uint32(SharedBase) + uint32(sharedOffArg))
}

// AckCmd publishes status to the host and clears the pending command doorbell to 0.
func AckCmd(status uint8) {
	reg.Write8(uint32(SharedBase)+uint32(sharedOffStatus), status)
	reg.Write8(uint32(SharedBase)+uint32(sharedOffCmd), 0)
}

// BoundDataOffset returns the low 15-bit offset (0..0x7FFF) of the data blob bound via BindData.
func BoundDataOffset() uint16 {
	b0 := uint16(reg.Read8(uint32(SharedBase) + uint32(sharedOffDataLo)))
	b1 := uint16(reg.Read8(uint32(SharedBase) + uint32(sharedOffDataMid)))
	return b0 | ((b1 & 0x7F) << 8)
}

// BoundDataBank returns the starting 32 KB bank index of the data blob bound via BindData.
func BoundDataBank() uint16 {
	b1 := uint16(reg.Read8(uint32(SharedBase) + uint32(sharedOffDataMid)))
	b2 := uint16(reg.Read8(uint32(SharedBase) + uint32(sharedOffDataHi)))
	return ((b1 >> 7) & 1) | (b2 << 1)
}

// DisableIRQ executes Z80 DI.
func DisableIRQ() {
	reg.DisableInterrupts()
}

// EnableIRQ executes Z80 EI.
func EnableIRQ() {
	reg.EnableInterrupts()
}

// Nop executes a single Z80 NOP instruction.
func Nop() {
	reg.Nop()
}

// Running returns true on Mega Drive Z80 hardware (constant-folded into an infinite loop).
// On desktop and WebAssembly hosts it paces and cancels the worker goroutine in lockstep.
func Running() bool {
	return true
}
