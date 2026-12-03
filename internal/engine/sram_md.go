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

//go:build chibiten_md

package engine

import "github.com/danicat/chibiten/internal/hal/md"

// ReadSRAM reads len(dst) bytes from Mega Drive cartridge SRAM at offset.
func ReadSRAM(offset uint32, dst []byte) error {
	if uint32(len(dst)) > md.SRAMSize || offset > md.SRAMSize-uint32(len(dst)) {
		return errSRAMReadBounds
	}
	md.ReadSRAM(offset, dst)
	return nil
}

// WriteSRAM writes src to Mega Drive cartridge SRAM at offset.
func WriteSRAM(offset uint32, src []byte) error {
	if uint32(len(src)) > md.SRAMSize || offset > md.SRAMSize-uint32(len(src)) {
		return errSRAMWriteBounds
	}
	md.WriteSRAM(offset, src)
	return nil
}

// CommitSRAM is a no-op on Mega Drive hardware where writes go directly to battery SRAM.
func CommitSRAM() error {
	return nil
}

// ClearSRAM zeroes all bytes in Mega Drive cartridge SRAM with zero heap allocation.
func ClearSRAM() error {
	var zeros [64]byte
	for off := uint32(0); off < md.SRAMSize; off += uint32(len(zeros)) {
		md.WriteSRAM(off, zeros[:])
	}
	return nil
}
