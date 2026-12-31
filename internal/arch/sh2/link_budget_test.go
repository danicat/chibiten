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

package sh2

import (
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/ir"
)

func TestLinkDualRejectsSDRAMOverrunWithBudgetBreakdown(t *testing.T) {
	master := &CompiledUnit{
		Core:    ir.ArchSH2Master,
		Code:    []byte{0x00, 0x0B, 0x00, 0x09},
		Data:    make([]byte, 128*1024),
		BSSLen:  16 * 1024,
		Symbols: map[string]SymbolDef{"main": {Section: SecCode, Offset: 0}},
	}
	slave := &CompiledUnit{
		Core:    ir.ArchSH2Slave,
		Code:    []byte{0x00, 0x0B, 0x00, 0x09},
		Data:    make([]byte, 64*1024),
		BSSLen:  64 * 1024,
		Symbols: map[string]SymbolDef{"main": {Section: SecCode, Offset: 0}},
	}

	_, err := LinkDual(master, slave, DualLinkConfig{
		SharedSize: 4096,
	})
	if err == nil {
		t.Fatal("expected LinkDual to reject SDRAM overrun")
	}
	msg := err.Error()
	for _, want := range []string{"SDRAM budget overflow", "master(data=", "slave(data=", "shared="} {
		if !strings.Contains(msg, want) {
			t.Fatalf("LinkDual error %q missing %q", msg, want)
		}
	}
}
