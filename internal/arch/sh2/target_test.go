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
	"errors"
	"testing"

	"github.com/danicat/chibiten/internal/ir"
)

func TestSH2TargetNotImplemented(t *testing.T) {
	tgt, err := NewTarget(ArchSH2MasterConst())
	if err != nil {
		t.Fatalf("NewTarget failed: %v", err)
	}
	unit := &ir.CPUUnit{Name: "master", Arch: ir.ArchSH2Master}
	_, err = tgt.CompileUnit(unit)
	if !errors.Is(err, ErrTargetNotImplemented) {
		t.Fatalf("expected ErrTargetNotImplemented, got %v", err)
	}
	if _, err := NewTarget(ir.ArchM68k); err == nil {
		t.Fatalf("expected error for non-SH2 core")
	}
	if _, err := tgt.CompileUnit(&ir.CPUUnit{Arch: ir.ArchM68k}); err == nil {
		t.Fatalf("expected error for mismatched core")
	}
}

func ArchSH2MasterConst() ir.Arch { return ir.ArchSH2Master }
