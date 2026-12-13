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

//go:build chibiten_md && !chibiten_z80

package z80sram

import (
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
)

func uploadBank(songBank string) {
	n := uint16(len(songBank))
	md.Z80BusRequest()
	base := md.Z80RAMBase + uint32(BankBase)
	for i := uint16(0); i < n; i++ {
		reg.Write8(base+uint32(i), songBank[i])
	}
	md.Z80BusRelease()
}
