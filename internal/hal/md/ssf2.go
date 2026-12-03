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

// SSF2 mapper hardware constants for Sega 32 MB bank-switched cartridges.
const (
	SSF2RegBase  uint32 = 0xA130F1
	SSF2BankSize uint32 = 0x80000
	SSF2MaxBanks uint8  = 64
)

func requireSSF2Slot(slot uint8) {
	if slot < 1 || slot > 7 {
		panic("internal/hal/md: SSF2 bank slot must be 1..7")
	}
}

// SetSSF2Bank maps a 512 KB ROM bank (0..63) into cartridge slot (1..7).
func SetSSF2Bank(slot uint8, bank uint8) {
	requireSSF2Slot(slot)
	if bank >= SSF2MaxBanks {
		panic("internal/hal/md: SSF2 bank index out of range")
	}
	reg.Write8(SSF2RegBase+uint32(slot)*2, bank)
}

// ResetSSF2Banks restores default identity bank mapping for SSF2 slots 1..7.
func ResetSSF2Banks() {
	for slot := uint8(1); slot <= 7; slot++ {
		SetSSF2Bank(slot, slot)
	}
}

// SSF2SlotAddr returns the 68000 physical base address of SSF2 cartridge slot (1..7).
func SSF2SlotAddr(slot uint8) uint32 {
	requireSSF2Slot(slot)
	return uint32(slot) * SSF2BankSize
}
