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

import "unsafe"

// PhysAddr returns the 32-bit physical 68000 bus address of a byte pointer
// (used by DMA routines to program VDP source registers without leaking unsafe).
func PhysAddr(p *byte) uint32 {
	if p == nil {
		return 0
	}
	return uint32(uintptr(unsafe.Pointer(p)))
}
