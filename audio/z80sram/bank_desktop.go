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

//go:build !chibiten_md && !chibiten_z80 && !chibiten_scd_sub

package z80sram

import "github.com/danicat/chibiten/hw/z80"

func readBank8(off uint16) uint8 {
	return z80.ReadData8(off)
}

func readBank16(off uint16) uint16 {
	return z80.ReadData16(off)
}
