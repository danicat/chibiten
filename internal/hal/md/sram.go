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

package md

import "github.com/danicat/chibiten/internal/hal/reg"

// UnlockSRAMReadWrite maps battery-backed cartridge SRAM over 0x200000+ with writes enabled.
func UnlockSRAMReadWrite() {
	reg.Write8(SRAMReg, 0x01)
}

// UnlockSRAMReadOnly maps battery-backed cartridge SRAM over 0x200000+ in read-only mode.
func UnlockSRAMReadOnly() {
	reg.Write8(SRAMReg, 0x03)
}

// LockSRAM restores cartridge ROM mapping above 0x200000.
func LockSRAM() {
	reg.Write8(SRAMReg, 0x00)
}

// ReadSRAM unlocks odd-byte cartridge SRAM, reads len(dst) bytes from offset, and restores ROM mapping.
func ReadSRAM(offset uint32, dst []byte) {
	n := uint32(len(dst))
	if n > MaxSRAMBytes || offset > MaxSRAMBytes-n {
		panic("internal/hal/md: SRAM read out of bounds")
	}
	if n == 0 {
		return
	}
	UnlockSRAMReadOnly()
	for i := uint32(0); i < n; i++ {
		dst[i] = reg.Read8(SRAMBase + (offset+i)*2)
	}
	LockSRAM()
}

// WriteSRAM unlocks odd-byte cartridge SRAM, writes src starting at offset, and restores ROM mapping.
func WriteSRAM(offset uint32, src []byte) {
	n := uint32(len(src))
	if n > MaxSRAMBytes || offset > MaxSRAMBytes-n {
		panic("internal/hal/md: SRAM write out of bounds")
	}
	if n == 0 {
		return
	}
	UnlockSRAMReadWrite()
	for i := uint32(0); i < n; i++ {
		reg.Write8(SRAMBase+(offset+i)*2, src[i])
	}
	LockSRAM()
}
