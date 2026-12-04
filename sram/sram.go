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

//go:build !(chibiten_md && chibiten_scd)

package sram

import "github.com/danicat/chibiten/internal/engine"

// Size returns the battery-backed cartridge SRAM capacity in bytes.
func Size() uint32 {
	return engine.SRAMSize()
}

// Read copies len(dst) bytes from battery SRAM starting at offset.
func Read(offset uint32, dst []byte) error {
	return engine.ReadSRAM(offset, dst)
}

// Write copies src into battery SRAM starting at offset.
func Write(offset uint32, src []byte) error {
	return engine.WriteSRAM(offset, src)
}

// Clear zeroes all bytes in battery SRAM.
func Clear() error {
	return engine.ClearSRAM()
}

// Commit flushes pending SRAM writes to persistent storage on desktop hosts.
func Commit() error {
	return engine.CommitSRAM()
}
