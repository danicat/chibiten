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

//go:build chibiten_scd_sub

package sram

import halmcd "github.com/danicat/chibiten/internal/hal/mcd"

type sramError string

func (e sramError) Error() string { return string(e) }

const errOutOfBounds sramError = "sram: offset and length out of bounds"

// Size returns the Sega CD internal Backup RAM usable capacity in bytes (8000 = 125 * 64B _BURAM blocks).
func Size() uint32 {
	return halmcd.BackupRAMUsableSize
}

// Read copies len(dst) bytes directly from Sega CD internal Backup RAM (_BURAM
// $5F16) into Sub-68K PRG-RAM starting at offset with zero Word RAM staging.
func Read(offset uint32, dst []byte) error {
	n := uint32(len(dst))
	if n == 0 {
		return nil
	}
	if offset > halmcd.BackupRAMUsableSize || n > halmcd.BackupRAMUsableSize-offset {
		return errOutOfBounds
	}
	return halmcd.SubReadBURAM(uint16(offset), dst)
}

// Write copies src directly from Sub-68K PRG-RAM into Sega CD internal Backup
// RAM (_BURAM $5F16) starting at offset with zero Word RAM staging.
func Write(offset uint32, src []byte) error {
	n := uint32(len(src))
	if n == 0 {
		return nil
	}
	if offset > halmcd.BackupRAMUsableSize || n > halmcd.BackupRAMUsableSize-offset {
		return errOutOfBounds
	}
	return halmcd.SubWriteBURAM(uint16(offset), src)
}

// subClearZero provides an 8000-byte zero buffer in Sub-68K PRG-RAM .bss (dead-code
// eliminated when Clear is unused) so Clear performs a single _BURAM write
// without consuming the 8 KB Sub-68K stack.
var subClearZero [halmcd.BackupRAMUsableSize]byte

// Clear zeroes all 8000 usable bytes (125 _BURAM blocks) of Sega CD internal Backup RAM in a single _BURAM write.
func Clear() error {
	return halmcd.SubWriteBURAM(0, subClearZero[:])
}

// Commit is a no-op on Sega CD Sub-CPU because Write commits directly via _BURAM.
func Commit() error {
	return nil
}
