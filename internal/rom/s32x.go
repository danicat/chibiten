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

package rom

import "fmt"

// Sega 32X hardware memory map and MARS boot header constants (Milestone 2 spec).
const (
	S32XMarsHeaderOffset  = uint32(0x0003C0)
	S32XAdapterCtrlMain   = uint32(0x00A15100)
	S32XCommBaseMain      = uint32(0x00A15120)
	S32XVDPBaseMain       = uint32(0x00A15180)
	S32XROMWindow68k      = uint32(0x00880000)
	S32XSH2ClockHz        = 23_011_000
	S32XSDRAMSize         = uint32(256 * 1024)
	S32XFramebufferSize   = uint32(128 * 1024)
	S32XPaletteCRAMColors = 256
)

// S32XConfig describes inputs for building a bootable Sega 32X ROM image.
type S32XConfig struct {
	Title       string
	Serial      string
	Region      string
	Main68kCode []byte
	MasterSH2   []byte
	SlaveSH2    []byte
}

// Build32XROM builds a bootable Sega 32X cartridge ROM image (.32x).
// In Milestone 1, this fails fast with ErrTargetNotImplemented.
func Build32XROM(cfg S32XConfig) ([]byte, error) {
	return nil, fmt.Errorf("%w: Sega 32X ROM builder", ErrTargetNotImplemented)
}
