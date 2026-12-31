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

//go:build chibiten_md || chibiten_scd_sub || chibiten_cpu_sh2

package reg

// Read8 performs a fixed 8-bit MMIO read from addr. Lowered directly by chibitenc.
//
//go:noinline
func Read8(addr uint32) uint8 {
	panic("internal/hal/reg.Read8 must be lowered by chibitenc")
}

// Write8 performs a fixed 8-bit MMIO write of v to addr. Lowered directly by chibitenc.
//
//go:noinline
func Write8(addr uint32, v uint8) {
	panic("internal/hal/reg.Write8 must be lowered by chibitenc")
}

// Read16 performs a fixed 16-bit MMIO read from addr. Lowered directly by chibitenc.
//
//go:noinline
func Read16(addr uint32) uint16 {
	panic("internal/hal/reg.Read16 must be lowered by chibitenc")
}

// Write16 performs a fixed 16-bit MMIO write of v to addr. Lowered directly by chibitenc.
//
//go:noinline
func Write16(addr uint32, v uint16) {
	panic("internal/hal/reg.Write16 must be lowered by chibitenc")
}

// Read32 performs a fixed 32-bit MMIO read from addr. Lowered directly by chibitenc.
//
//go:noinline
func Read32(addr uint32) uint32 {
	panic("internal/hal/reg.Read32 must be lowered by chibitenc")
}

// Write32 performs a fixed 32-bit MMIO write of v to addr. Lowered directly by chibitenc.
//
//go:noinline
func Write32(addr uint32, v uint32) {
	panic("internal/hal/reg.Write32 must be lowered by chibitenc")
}

// Nop emits a single non-eliminable hardware NOP instruction. Lowered directly by chibitenc.
//
//go:noinline
func Nop() {
	panic("internal/hal/reg.Nop must be lowered by chibitenc")
}

// DisableInterrupts masks CPU interrupts. Lowered directly by chibitenc.
//
//go:noinline
func DisableInterrupts() {
	panic("internal/hal/reg.DisableInterrupts must be lowered by chibitenc")
}

// EnableInterrupts enables CPU interrupts. Lowered directly by chibitenc.
//
//go:noinline
func EnableInterrupts() {
	panic("internal/hal/reg.EnableInterrupts must be lowered by chibitenc")
}

// WaitVBlank waits until the next vertical blank interval. Lowered directly by chibitenc.
//
//go:noinline
func WaitVBlank() {
	panic("internal/hal/reg.WaitVBlank must be lowered by chibitenc")
}

// StringDataAddr returns the 32-bit physical address of the backing byte buffer of s.
// Lowered directly by chibitenc.
//
//go:noinline
func StringDataAddr(s string) uint32 {
	panic("internal/hal/reg.StringDataAddr must be lowered by chibitenc")
}

// BytesDataAddr returns the 32-bit physical address of the backing byte buffer of b.
// Lowered directly by chibitenc.
//
//go:noinline
func BytesDataAddr(b []byte) uint32 {
	panic("internal/hal/reg.BytesDataAddr must be lowered by chibitenc")
}

// MakeString constructs a zero-allocation 8-byte string header {ptr: addr, len: length}
// pointing directly to memory at addr (e.g. Sega CD Word RAM). Lowered directly by chibitenc.
//
//go:noinline
func MakeString(addr, length uint32) string {
	panic("internal/hal/reg.MakeString must be lowered by chibitenc")
}

// MakeBytes constructs a zero-allocation 12-byte []byte slice header
// {ptr: addr, len: length, cap: length} pointing directly to memory at addr
// (e.g. uncached 32X SDRAM 0x26xxxxxx). Lowered directly by chibitenc.
//
//go:noinline
func MakeBytes(addr, length uint32) []byte {
	panic("internal/hal/reg.MakeBytes must be lowered by chibitenc")
}
