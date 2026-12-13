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

//go:build chibiten_md || chibiten_z80

package z80sram

import "github.com/danicat/chibiten/hw/z80"

// readBank8 reads one byte directly from Z80 private SRAM (BankBase + off).
// It never touches the 68K bank register ($6000) or 68K bank window ($8000..$FFFF).
func readBank8(off uint16) uint8 {
	return z80.Read8(BankBase + off)
}

func readBank16(off uint16) uint16 {
	lo := uint16(z80.Read8(BankBase + off))
	hi := uint16(z80.Read8(BankBase + off + 1))
	return lo | (hi << 8)
}
