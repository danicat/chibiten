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

//go:build !chibiten_md && !chibiten_scd_sub && !chibiten_cpu_sh2

package reg

// AsmBus is the test-only inline assembly capture interface used in host unit tests under !chibiten_md builds.
type AsmBus interface {
	EmitM68k(words ...uint16)
	Asm(code string)
}

var testAsmBus AsmBus

// SetTestAsmBus installs a test AsmBus for !chibiten_md unit tests and returns the previous AsmBus.
// By default no AsmBus is installed, so any inline assembly call fails fast with a panic.
func SetTestAsmBus(b AsmBus) AsmBus {
	prev := testAsmBus
	testAsmBus = b
	return prev
}

func requireAsmBus(op string) AsmBus {
	if testAsmBus == nil {
		panic("internal/hal/reg: " + op + " called without chibiten_md target or installed test asm bus")
	}
	return testAsmBus
}

// EmitM68k emits raw 16-bit M68000 machine words via the installed test AsmBus.
func EmitM68k(words ...uint16) {
	requireAsmBus("EmitM68k").EmitM68k(words...)
}

// Asm emits inline M68000 assembly code via the installed test AsmBus.
func Asm(code string) {
	requireAsmBus("Asm").Asm(code)
}
