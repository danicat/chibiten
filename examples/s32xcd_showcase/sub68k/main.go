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

//go:build chibiten_console && chibiten_target_32xcd && chibiten_cpu_sub68k

package main

import (
	"github.com/danicat/chibiten/hw/mcd"
	"github.com/danicat/chibiten/target"
)

// main executes on the 12.5 MHz Sega CD Sub-68K in PRG-RAM ($008080) after
// Boot SP streams SH2.BIN, MAIN.BIN, and STAGE1.BIN from ISO-9660 into Word RAM.
func main() {
	if !target.Is32XCD {
		return
	}
	var tick uint32
	for {
		tick++
		if (tick & 0x3FFF) == 0 {
			green := (tick & 0x4000) != 0
			_ = mcd.SubSetLEDs(false, green)
		}
	}
}
