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

//go:build !chibiten_scd

package md

import "github.com/danicat/chibiten/internal/hal/reg"

// dmaCopySingleBank executes a single-bank 68000-to-VDP DMA transfer with zero
// extra instructions on standard Mega Drive builds.
func dmaCopySingleBank(cd uint8, srcAddr uint32, dstByte uint16, wordCount uint16) {
	srcWord := srcAddr >> 1
	reg.Write32(VDPControl, (uint32(0x9300|(wordCount&0xFF))<<16)|uint32(0x9400|((wordCount>>8)&0xFF)))
	reg.Write32(VDPControl, (uint32(0x9500|(srcWord&0xFF))<<16)|uint32(0x9600|((srcWord>>8)&0xFF)))
	reg.Write16(VDPControl, 0x9700|uint16((srcWord>>16)&0x7F))

	cmd := VDPCommand(cd, dstByte)
	reg.Write16(VDPControl, uint16(cmd>>16))
	dmaTriggerCmd = uint16(cmd)
	reg.Write16(VDPControl, dmaTriggerCmd)
}
