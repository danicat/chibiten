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

//go:build chibiten_md && !chibiten_z80

package z80

import (
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
)

// Launch boots a statically known Go function on the Z80 coprocessor.
// Chibiten's multi-CPU compiler compiles entry's reachable call graph to Z80 machine code,
// embeds the linked 8 KB image in the main binary, and uploads + starts it automatically.
func Launch(entry func()) {
	_ = entry
	panic("github.com/danicat/chibiten/hw/z80: Launch requires Chibiten multi-CPU lowering")
}

// launchImage is called by compiler-lowered Launch sites to upload and boot a linked Z80 binary.
func launchImage(img string) {
	md.Z80LoadDriverString(img)
}

// Stop halts the Z80 coprocessor cleanly.
func Stop() {
	md.Z80ResetAssert()
}

// BindData shares an immutable host data blob (such as a sound bank) with the Z80 worker,
// readable on the worker via BoundDataOffset, BoundDataBank, SetDataBank, and ReadData8.
func BindData(data string) {
	base := reg.StringDataAddr(data)
	md.Z80WriteRAM(SharedBase+uint16(sharedOffDataLo), uint8(base))
	md.Z80WriteRAM(SharedBase+uint16(sharedOffDataMid), uint8(base>>8))
	md.Z80WriteRAM(SharedBase+uint16(sharedOffDataHi), uint8(base>>16))
}

// Send waits for the worker to finish any prior command, then posts (cmd, arg).
func Send(cmd, arg uint8) {
	for w := uint16(0); w < 4096; w++ {
		if md.Z80ReadRAM(SharedBase+uint16(sharedOffCmd)) == 0 {
			break
		}
	}
	md.Z80WriteRAM(SharedBase+uint16(sharedOffArg), arg)
	md.Z80WriteRAM(SharedBase+uint16(sharedOffCmd), cmd)
}

// Status returns the worker's latest published status byte.
func Status() uint8 {
	return md.Z80ReadRAM(SharedBase + uint16(sharedOffStatus))
}

// PutByte writes one byte from the host to the 256-byte shared memory window (off 0..255).
func PutByte(off uint8, val uint8) {
	md.Z80WriteRAM(SharedBase+uint16(off), val)
}

// GetByte reads one byte from the 256-byte shared memory window on the host (off 0..255).
func GetByte(off uint8) uint8 {
	return md.Z80ReadRAM(SharedBase + uint16(off))
}
