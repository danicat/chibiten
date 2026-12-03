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

import (
	"github.com/danicat/chibiten/internal/engine"
	halmd "github.com/danicat/chibiten/internal/hal/md"
)

// YM2612, PSG, and Z80 bus MMIO register address constants.
const (
	YM2612Addr0 = halmd.YM2612Addr0
	YM2612Data0 = halmd.YM2612Data0
	YM2612Addr1 = halmd.YM2612Addr1
	YM2612Data1 = halmd.YM2612Data1
	PSGPort     = halmd.PSGPort
	Z80RAMBase  = halmd.Z80RAMBase
	Z80BusReq   = halmd.Z80BusReq
	Z80Reset    = halmd.Z80Reset
)

// WriteYM2612Reg writes val directly to YM2612 bank part (0 or 1), register regAddr.
func WriteYM2612Reg(part, regAddr, val uint8) {
	engine.WriteYM2612Reg(part, regAddr, val)
}

// SetYM2612DAC enables or disables YM2612 Channel 6 DAC mode (register 0x2B).
func SetYM2612DAC(enabled bool) {
	engine.SetYM2612DAC(enabled)
}

// WriteYM2612DAC writes one unsigned 8-bit PCM sample to YM2612 Channel 6 DAC (register 0x2A).
func WriteYM2612DAC(sample uint8) {
	engine.WriteYM2612DAC(sample)
}

// WritePSGRaw writes one raw command byte directly to the SN76489 PSG port.
func WritePSGRaw(val uint8) {
	engine.WritePSGRaw(val)
}

// Z80BusRequest requests ownership of the Z80 bus from the 68000 and waits for grant.
func Z80BusRequest() { halmd.Z80BusRequest() }

// Z80BusRelease releases the Z80 bus back to the Z80 CPU.
func Z80BusRelease() { halmd.Z80BusRelease() }

// Z80ResetAssert holds the Z80 CPU in reset.
func Z80ResetAssert() { halmd.Z80ResetAssert() }

// Z80ResetRelease releases the Z80 CPU from reset.
func Z80ResetRelease() { halmd.Z80ResetRelease() }

// Z80WriteRAM writes val to Z80 SRAM at byte offset (0x0000..0x1FFF).
// On Mega Drive hardware, the caller must hold the Z80 bus first.
func Z80WriteRAM(offset uint16, val uint8) {
	engine.Z80WriteRAM(offset, val)
}

// Z80ReadRAM reads one byte from Z80 SRAM at byte offset (0x0000..0x1FFF).
// On Mega Drive hardware, the caller must hold the Z80 bus first.
func Z80ReadRAM(offset uint16) uint8 {
	return engine.Z80ReadRAM(offset)
}

// LoadZ80Driver uploads a raw Z80 binary image into Z80 RAM and releases reset.
func LoadZ80Driver(program string) {
	engine.LoadZ80Driver(program)
}
