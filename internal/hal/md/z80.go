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

func waitZ80BusGrant() {
	for i := uint16(0); i < z80BusWaitLimit; i++ {
		if (reg.Read16(Z80BusReq) & 0x0100) == 0 {
			return
		}
	}
	panic("internal/hal/md: Z80 bus request timeout")
}

var z80BusPinDepth uint8

// Z80BusRequest asserts BUSREQ, releases Z80 RESET (so a reset-held Z80 cannot hang BUSREQ),
// and waits (bounded) until bit 8 clears.
func Z80BusRequest() {
	reg.Write16(Z80BusReq, 0x0100)
	reg.Write16(Z80Reset, 0x0100)
	waitZ80BusGrant()
}

// Z80BusRelease writes 0x0000 to Z80BusReq to return bus control to the Z80,
// unless an outer caller currently holds the bus pinned or locked (Z80BusPin,
// YM2612LockBus, or XGMLockBus).
func Z80BusRelease() {
	if (z80BusPinDepth | ymBusLockDepth | xgmBusLockDepth) != 0 {
		return
	}
	reg.Write16(Z80BusReq, 0x0000)
}

// Z80BusPin acquires and pins the Z80 bus so nested Z80BusRelease calls
// (such as csb.PlaySFX during a pipelined Sega CD 2M Word RAM handoff)
// cannot release the Z80 until matching Z80BusUnpin calls complete.
func Z80BusPin() {
	if z80BusPinDepth == 0 {
		Z80BusRequest()
	}
	if z80BusPinDepth < 0xFF {
		z80BusPinDepth++
	}
}

// Z80BusUnpin decrements the Z80 bus pin count and releases bus control back
// to the Z80 once no pin, YM2612 bus lock, or XGM bus lock remains held.
func Z80BusUnpin() {
	if z80BusPinDepth > 0 {
		z80BusPinDepth--
	}
	if z80BusPinDepth == 0 && ymBusLockDepth == 0 && xgmBusLockDepth == 0 {
		reg.Write16(Z80BusReq, 0x0000)
	}
}

// Z80ResetAssert asserts the Z80 reset line (active low: writes 0x0000 to Z80Reset).
func Z80ResetAssert() {
	reg.Write16(Z80Reset, 0x0000)
}

// Z80ResetRelease releases the Z80 reset line (writes 0x0100 to Z80Reset).
func Z80ResetRelease() {
	reg.Write16(Z80Reset, 0x0100)
}

// Z80WaitReset executes ~21 NOP instructions to satisfy the Z80 hardware reset pulse duration.
func Z80WaitReset() {
	for i := 0; i < 21; i++ {
		reg.Nop()
	}
}

func z80LoadPrepare() {
	Z80ResetAssert()
	reg.Write16(Z80BusReq, 0x0100)
	Z80ResetRelease()
	waitZ80BusGrant()
}

func z80LoadFinish() {
	Z80ResetAssert()
	Z80WaitReset()
	Z80ResetRelease()
	z80BusPinDepth = 0
	reg.Write16(Z80BusReq, 0x0000)
}

// Z80LoadDriver uploads a custom Z80 driver binary (1..8192 bytes) into Z80 RAM at 0xA00000
// with a clean reset and bus request handshake, then resets and starts the Z80.
func Z80LoadDriver(program []byte) {
	n := uint32(len(program))
	if n == 0 || n > Z80RAMSize {
		panic("internal/hal/md: Z80 driver length must be 1..8192")
	}
	z80LoadPrepare()
	for i := uint16(0); i < uint16(n); i++ {
		reg.Write8(Z80RAMBase+uint32(i), program[i])
	}
	for i := uint16(n); i < uint16(Z80RAMSize); i++ {
		reg.Write8(Z80RAMBase+uint32(i), 0)
	}
	z80LoadFinish()
}

// Z80LoadDriverString uploads a custom Z80 driver string (1..8192 bytes) into Z80 RAM at 0xA00000
// with zero heap allocation, then resets and starts the Z80.
func Z80LoadDriverString(program string) {
	n := uint32(len(program))
	if n == 0 || n > Z80RAMSize {
		panic("internal/hal/md: Z80 driver length must be 1..8192")
	}
	z80LoadPrepare()
	for i := uint16(0); i < uint16(n); i++ {
		reg.Write8(Z80RAMBase+uint32(i), program[i])
	}
	for i := uint16(n); i < uint16(Z80RAMSize); i++ {
		reg.Write8(Z80RAMBase+uint32(i), 0)
	}
	z80LoadFinish()
}

// Z80WriteRAM writes one byte to Z80 RAM at offset (0..8191), safely acquiring and releasing the Z80 bus.
func Z80WriteRAM(offset uint16, val uint8) {
	if uint32(offset) >= Z80RAMSize {
		panic("internal/hal/md: Z80 RAM offset out of range")
	}
	Z80BusRequest()
	reg.Write8(Z80RAMBase+uint32(offset), val)
	Z80BusRelease()
}

// Z80ReadRAM reads one byte from Z80 RAM at offset (0..8191), safely acquiring and releasing the Z80 bus.
func Z80ReadRAM(offset uint16) uint8 {
	if uint32(offset) >= Z80RAMSize {
		panic("internal/hal/md: Z80 RAM offset out of range")
	}
	Z80BusRequest()
	v := reg.Read8(Z80RAMBase + uint32(offset))
	Z80BusRelease()
	return v
}
