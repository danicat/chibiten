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

//go:build chibiten_console && chibiten_target_scd && chibiten_cpu_sub68k

// Package main implements the custom Sega CD Sub-CPU coprocessor extension for
// Aether Vanguard (-cd-sub ./sub). It extends Chibiten's built-in SP dispatcher
// with custom Graphics ASIC render commands:
//   - 0x8000: Silpheed-style perspective trench floor (EncodeASICTracePerspective)
//   - 0x8001: Dreadnought Boss rotating/scaling core (EncodeASICTraceAffine)
package main

import (
	"github.com/danicat/chibiten/hw/mcd"
	"github.com/danicat/chibiten/internal/hal/reg"
)

const (
	subRegCOMCMD0  uint32 = 0xFF8010
	subRegCOMCMD1  uint32 = 0xFF8012
	subRegCOMCMD2  uint32 = 0xFF8014
	subRegCOMSTAT0 uint32 = 0xFF8020
	subRegCOMSTAT1 uint32 = 0xFF8022

	cmdTrenchFrame uint16 = 0x8000
	cmdBossFrame   uint16 = 0x8001

	// Word RAM offsets (relative to Sub Word RAM base $080000).
	wordRAMMapOffset   uint32 = 0x00000
	wordRAMTraceOffset uint32 = 0x04000
	wordRAMImgOffset   uint32 = 0x08000

	trenchLines uint16 = 80
	bossLines   uint16 = 64
)

var (
	traceBuf  [trenchLines * 8]byte
	frameSeq  uint16
	tickCount uint16
)

func copyToWordRAM(dstOffset uint32, src []byte) {
	base := mcd.WordRAM2MAddrSub(dstOffset)
	for i := 0; i < len(src); i++ {
		reg.Write8(base+uint32(i), src[i])
	}
}

// HandleCommand dispatches custom 0x8000+ Main-CPU IPC requests.
func HandleCommand() {
	cmd := reg.Read16(subRegCOMCMD0)
	arg1 := reg.Read16(subRegCOMCMD1)
	arg2 := reg.Read16(subRegCOMCMD2)

	switch cmd {
	case cmdTrenchFrame:
		if err := mcd.EncodeASICTracePerspective(
			traceBuf[:], 0, trenchLines,
			160, int16(arg2), 48, arg1,
		); err != nil {
			reg.Write16(subRegCOMSTAT0, mcd.IPCStatusErr)
			return
		}
		copyToWordRAM(wordRAMTraceOffset, traceBuf[:trenchLines*8])
		if err := mcd.SubASICStart(mcd.ASICParams{
			StampMapAddr:    wordRAMMapOffset,
			ImageBufferAddr: wordRAMImgOffset,
			TraceTableAddr:  wordRAMTraceOffset,
			RepeatMap:       true,
			HDotSize:        256,
			VDotSize:        trenchLines,
			VCellSize:       trenchLines/8 - 1,
		}); err != nil {
			reg.Write16(subRegCOMSTAT0, mcd.IPCStatusErr)
			return
		}
		_ = mcd.SubASICWait()
		_ = mcd.SubReturnWordRAM()
		frameSeq++
		reg.Write16(subRegCOMSTAT1, frameSeq)
		reg.Write16(subRegCOMSTAT0, mcd.IPCStatusOK)

	case cmdBossFrame:
		angle := uint8(arg1 & 0xFF)
		scale88 := uint16(0x00C0) + (arg2 << 2)
		if err := mcd.EncodeASICTraceAffine(
			traceBuf[:], 0, bossLines,
			32, 32, scale88, scale88, angle,
		); err != nil {
			reg.Write16(subRegCOMSTAT0, mcd.IPCStatusErr)
			return
		}
		copyToWordRAM(wordRAMTraceOffset, traceBuf[:bossLines*8])
		if err := mcd.SubASICStart(mcd.ASICParams{
			StampMapAddr:    wordRAMMapOffset,
			ImageBufferAddr: wordRAMImgOffset,
			TraceTableAddr:  wordRAMTraceOffset,
			HDotSize:        64,
			VDotSize:        bossLines,
			VCellSize:       bossLines/8 - 1,
		}); err != nil {
			reg.Write16(subRegCOMSTAT0, mcd.IPCStatusErr)
			return
		}
		_ = mcd.SubASICWait()
		_ = mcd.SubReturnWordRAM()
		frameSeq++
		reg.Write16(subRegCOMSTAT1, frameSeq)
		reg.Write16(subRegCOMSTAT0, mcd.IPCStatusOK)

	default:
		reg.Write16(subRegCOMSTAT0, mcd.IPCStatusErr)
	}
}

// Tick runs during Sub-CPU idle cycles between IPC commands.
func Tick() {
	tickCount++
	if (tickCount & 0x0FFF) == 0 {
		_ = mcd.SubSetLEDs(false, (tickCount&0x1000) != 0)
	}
}

func main() {
	frameSeq = 0
	tickCount = 0
	_ = mcd.SubSetLEDs(false, true)
}
