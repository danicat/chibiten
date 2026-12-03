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

package z80_test

import (
	"testing"

	"github.com/danicat/chibiten/internal/arch/z80"
)

type z80Sim struct {
	*z80.Sim
}

func newZ80Sim(z80Bin []byte, rom68k []byte) *z80Sim {
	return &z80Sim{Sim: z80.NewSim(z80Bin, rom68k)}
}

func (s *z80Sim) runUntilHalt(t *testing.T, maxSteps int) {
	t.Helper()
	for i := 0; i < maxSteps && !s.Halted; i++ {
		if _, err := s.Step(); err != nil {
			t.Fatalf("z80sim error at step %d PC=0x%04X: %v", i, s.PC, err)
		}
	}
	if !s.Halted {
		t.Fatalf("z80sim did not halt within %d steps (PC=0x%04X)", maxSteps, s.PC)
	}
}

func TestZ80SimLDI(t *testing.T) {
	b := z80.NewBuilder()
	b.LD16Imm(z80.RegHL, 0x0200)
	b.LD16Imm(z80.RegDE, 0x0300)
	b.LD16Imm(z80.RegBC, 2)
	b.LDI()
	b.LDI()
	b.HALT()
	code, _, _, err := b.Finalize("")
	if err != nil {
		t.Fatal(err)
	}
	sim := z80.NewSim(code, nil)
	sim.RAM[0x0200] = 0x5A
	sim.RAM[0x0201] = 0xA5

	// Step through 3x LD16Imm (10 T each), then first LDI (16 T, BC=1 -> PV=1), then second LDI (16 T, BC=0 -> PV=0).
	for i := 0; i < 3; i++ {
		if _, err := sim.Step(); err != nil {
			t.Fatal(err)
		}
	}
	ts1, err := sim.Step()
	if err != nil {
		t.Fatal(err)
	}
	if ts1 != 16 || sim.RAM[0x0300] != 0x5A || sim.F&0x04 == 0 {
		t.Fatalf("first LDI: ts=%d dst0=0x%02X F=0x%02X", ts1, sim.RAM[0x0300], sim.F)
	}
	ts2, err := sim.Step()
	if err != nil {
		t.Fatal(err)
	}
	if ts2 != 16 || sim.RAM[0x0301] != 0xA5 || sim.F&0x04 != 0 {
		t.Fatalf("second LDI: ts=%d dst1=0x%02X F=0x%02X", ts2, sim.RAM[0x0301], sim.F)
	}
}
