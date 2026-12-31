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

//go:build !chibiten_md && !chibiten_scd_sub && !chibiten_cpu_sh2

package reg

import "unsafe"

// Bus is the test-only MMIO bus interface used in host unit tests under !chibiten_md builds.
type Bus interface {
	Read8(addr uint32) uint8
	Write8(addr uint32, v uint8)
	Read16(addr uint32) uint16
	Write16(addr uint32, v uint16)
	Read32(addr uint32) uint32
	Write32(addr uint32, v uint32)
	Nop()
	DisableInterrupts()
	EnableInterrupts()
	WaitVBlank()
}

var testBus Bus

// SetTestBus installs a test MMIO bus for !chibiten_md unit tests and returns the previous bus.
// By default no bus is installed, so any MMIO call fails fast with a panic.
func SetTestBus(b Bus) Bus {
	prev := testBus
	testBus = b
	return prev
}

func requireBus(op string) Bus {
	if testBus == nil {
		panic("internal/hal/reg: " + op + " called without chibiten_md target or installed test bus")
	}
	return testBus
}

// Read8 performs a fixed 8-bit MMIO read from addr.
func Read8(addr uint32) uint8 {
	return requireBus("Read8").Read8(addr)
}

// Write8 performs a fixed 8-bit MMIO write of v to addr.
func Write8(addr uint32, v uint8) {
	requireBus("Write8").Write8(addr, v)
}

// Read16 performs a fixed 16-bit MMIO read from addr.
func Read16(addr uint32) uint16 {
	return requireBus("Read16").Read16(addr)
}

// Write16 performs a fixed 16-bit MMIO write of v to addr.
func Write16(addr uint32, v uint16) {
	requireBus("Write16").Write16(addr, v)
}

// Read32 performs a fixed 32-bit MMIO read from addr.
func Read32(addr uint32) uint32 {
	return requireBus("Read32").Read32(addr)
}

// Write32 performs a fixed 32-bit MMIO write of v to addr.
func Write32(addr uint32, v uint32) {
	requireBus("Write32").Write32(addr, v)
}

// Nop emits a single non-eliminable hardware NOP instruction.
func Nop() {
	requireBus("Nop").Nop()
}

// DisableInterrupts masks CPU interrupts on the target hardware.
func DisableInterrupts() {
	requireBus("DisableInterrupts").DisableInterrupts()
}

// EnableInterrupts enables CPU interrupts on the target hardware.
func EnableInterrupts() {
	requireBus("EnableInterrupts").EnableInterrupts()
}

// WaitVBlank suspends execution until the next vertical blank interval.
func WaitVBlank() {
	requireBus("WaitVBlank").WaitVBlank()
}

// StringDataAddr returns the 32-bit address of the backing byte buffer of s.
func StringDataAddr(s string) uint32 {
	if len(s) == 0 {
		return 0
	}
	return uint32(uintptr(unsafe.Pointer(unsafe.StringData(s))))
}

// BytesDataAddr returns the 32-bit address of the backing byte buffer of b.
func BytesDataAddr(b []byte) uint32 {
	if len(b) == 0 {
		return 0
	}
	return uint32(uintptr(unsafe.Pointer(unsafe.SliceData(b))))
}

// MakeString constructs a string header {ptr: addr, len: length} on 68000 console
// targets. On desktop/host builds, non-empty calls fail fast because raw 32-bit
// hardware addresses are not valid Go pointers.
func MakeString(addr, length uint32) string {
	if length == 0 {
		return ""
	}
	_ = addr
	panic("internal/hal/reg: MakeString called without chibiten_md target")
}

// MakeBytes constructs a []byte slice header {ptr: addr, len: length, cap: length}
// on console targets (e.g. uncached 32X SDRAM 0x26xxxxxx). On desktop/host builds,
// non-empty calls fail fast because raw 32-bit hardware addresses are not valid Go pointers.
func MakeBytes(addr, length uint32) []byte {
	if length == 0 {
		return nil
	}
	_ = addr
	panic("internal/hal/reg: MakeBytes called without console target")
}
