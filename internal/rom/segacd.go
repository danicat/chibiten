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

// Package rom constructs console-ready bootable binary images for Sega
// platforms, starting with the Mega Drive (.md) builder in Milestone 1 and
// typed expansion seams for Sega CD and Sega 32X in Milestone 2.
package rom

import (
	"errors"
	"fmt"
)

// ErrTargetNotImplemented is returned by expansion ROM/ISO builders reserved
// for Milestone 2 (Sega CD and Sega 32X).
var ErrTargetNotImplemented = errors.New("rom: expansion target builder is not implemented in Milestone 1")

// Sega CD hardware memory map and Gate Array constants (Milestone 2 spec).
const (
	SegaCDSubClockHz       = 12_500_000
	SegaCDISOSectorBytes   = 2048
	SegaCDGateArrayMain    = uint32(0x00A12000)
	SegaCDGateArraySub     = uint32(0x00FF8000)
	SegaCDWordRAMMain2M    = uint32(0x00200000)
	SegaCDWordRAMSub2M     = uint32(0x00080000)
	SegaCDWordRAM2MSize    = uint32(256 * 1024)
	SegaCDWordRAM1MBankLen = uint32(128 * 1024)
	SegaCDPRGRAMSize       = uint32(512 * 1024)
	SegaCDPCMRAMSub        = uint32(0x00FF2000)
	SegaCDPCMRAMSize       = uint32(64 * 1024)
)

// SegaCDConfig describes inputs for building a bootable Sega CD ISO image.
type SegaCDConfig struct {
	Title       string
	Serial      string
	Region      string
	MainProgram []byte
	SubProgram  []byte
}

// BuildSegaCDISO builds a bootable Sega CD disc image.
// In Milestone 1, this fails fast with ErrTargetNotImplemented.
func BuildSegaCDISO(cfg SegaCDConfig) ([]byte, error) {
	return nil, fmt.Errorf("%w: Sega CD ISO builder", ErrTargetNotImplemented)
}
