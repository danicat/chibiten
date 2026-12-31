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

//go:build chibiten_md || chibiten_scd_sub || chibiten_cpu_sh2

package reg

// EmitM68k emits raw 16-bit M68000 machine words inline. Lowered directly by chibitenc.
//
//go:noinline
func EmitM68k(words ...uint16) {
	panic("internal/hal/reg.EmitM68k must be lowered by chibitenc")
}

// Asm emits inline M68000 assembly code. Lowered directly by chibitenc.
//
//go:noinline
func Asm(code string) {
	panic("internal/hal/reg.Asm must be lowered by chibitenc")
}
