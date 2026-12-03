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

import halmd "github.com/danicat/chibiten/internal/hal/md"

// Joypad, I/O, SRAM, and cartridge hardware constants.
const (
	IOVersion = halmd.IOVersion
	Pad1Data  = halmd.Pad1Data
	Pad1Ctrl  = halmd.Pad1Ctrl
	Pad2Data  = halmd.Pad2Data
	Pad2Ctrl  = halmd.Pad2Ctrl
	SRAMReg   = halmd.SRAMReg
	SRAMBase  = halmd.SRAMBase
	SRAMSize  = halmd.SRAMSize
)

// InitPads initializes the Mega Drive controller I/O ports.
func InitPads() { halmd.InitPads() }

// ReadPad reads raw button bits, connected status, and 6-button detection for port (0 or 1).
func ReadPad(port uint8) (buttons uint16, connected bool, sixButton bool) {
	return halmd.ReadPad(port)
}

// ReadIOVersion reads the Mega Drive hardware version/region register (0xA10001).
func ReadIOVersion() uint8 { return halmd.ReadIOVersion() }

// UnlockSRAMReadOnly enables cartridge SRAM mapping in read-only mode.
func UnlockSRAMReadOnly() { halmd.UnlockSRAMReadOnly() }

// UnlockSRAMReadWrite enables cartridge SRAM mapping in read-write mode.
func UnlockSRAMReadWrite() { halmd.UnlockSRAMReadWrite() }

// LockSRAM disables cartridge SRAM mapping and restores upper ROM space.
func LockSRAM() { halmd.LockSRAM() }

// SetSSF2Bank maps a 512 KB ROM bank into SSF2 mapper slot (1..7).
func SetSSF2Bank(slot, bank uint8) { halmd.SetSSF2Bank(slot, bank) }

// ResetSSF2Banks resets all SSF2 mapper slots to linear ROM banks 1..7.
func ResetSSF2Banks() { halmd.ResetSSF2Banks() }

// SSF2SlotAddr returns the 68000 base address of SSF2 mapper slot (0..7).
func SSF2SlotAddr(slot uint8) uint32 { return halmd.SSF2SlotAddr(slot) }

// PhysAddr returns the 68000 physical address of p for raw DMA transfers.
func PhysAddr(p *byte) uint32 { return halmd.PhysAddr(p) }
