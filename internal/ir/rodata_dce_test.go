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

package ir

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRodataDCEM68kAndSub68k(t *testing.T) {
	for _, arch := range []Arch{ArchM68k, ArchSub68k} {
		t.Run(arch.String(), func(t *testing.T) {
			entry := &Func{Name: "main.main"}
			b := &BasicBlock{ID: 0}
			addrLive := &Value{ID: 1, Op: OpAddrGlobal, Type: PtrType(U16Type), AuxSymbol: "ro_live", Block: b}
			loadLive := &Value{ID: 2, Op: OpLoad, Type: U16Type, Args: []*Value{addrLive}, Block: b}
			addrSink := &Value{ID: 3, Op: OpAddrGlobal, Type: PtrType(U16Type), AuxSymbol: "wram_sink", Block: b}
			storeSink := &Value{ID: 4, Op: OpStore, Args: []*Value{addrSink, loadLive}, Block: b}
			b.Instrs = []*Value{addrLive, loadLive, addrSink, storeSink}
			b.Term = Terminator{Kind: TermRet}
			entry.Blocks = []*BasicBlock{b}

			unit := &CPUUnit{
				Name:  arch.String(),
				Arch:  arch,
				Entry: entry,
				Funcs: []*Func{entry},
				Globals: []*Global{
					{Name: "wram_sink", Type: U16Type},
					{
						Name:   "dead_global",
						Type:   U32Type,
						Relocs: []GlobalReloc{{Offset: 0, Target: "ro_only_from_dead_global"}},
					},
				},
				Rodata: []*Global{
					{
						Name:     "ro_live",
						Type:     U16Type,
						ReadOnly: true,
						InitData: []byte{0x12, 0x34},
						Relocs:   []GlobalReloc{{Offset: 0, Target: "ro_transitive"}},
					},
					{
						Name:     "ro_transitive",
						Type:     U16Type,
						ReadOnly: true,
						InitData: []byte{0x56, 0x78},
					},
					{
						Name:     "ro_dead",
						Type:     U16Type,
						ReadOnly: true,
						InitData: []byte{0xDE, 0xAD},
					},
					{
						Name:     "ro_only_from_dead_global",
						Type:     U16Type,
						ReadOnly: true,
						InitData: []byte{0xBE, 0xEF},
					},
				},
			}

			if err := OptimizeUnit(unit); err != nil {
				t.Fatalf("OptimizeUnit(%s) failed: %v", arch, err)
			}

			roNames := make(map[string]bool, len(unit.Rodata))
			for _, r := range unit.Rodata {
				roNames[r.Name] = true
			}
			if !roNames["ro_live"] {
				t.Fatalf("expected ro_live to remain in Rodata, got %v", roNames)
			}
			if !roNames["ro_transitive"] {
				t.Fatalf("expected ro_transitive to remain in Rodata, got %v", roNames)
			}
			if roNames["ro_dead"] {
				t.Fatalf("expected ro_dead to be pruned from Rodata, got %v", roNames)
			}
			if roNames["ro_only_from_dead_global"] {
				t.Fatalf("expected ro_only_from_dead_global to be pruned from Rodata, got %v", roNames)
			}
		})
	}
}

func TestRodataDCEStripsDeadBranchAssetsOnM68k(t *testing.T) {
	dir := t.TempDir()
	goMod := "module example.com/rodatadce\n\ngo 1.24\n"
	mainGo := `package main

const hasCDDA = false

var cddaOnlyTable = [8]uint16{1, 2, 3, 4, 5, 6, 7, 8}
var mdFallbackTable = [8]uint16{10, 20, 30, 40, 50, 60, 70, 80}
var out uint16

func main() {
	if hasCDDA {
		out = cddaOnlyTable[3]
	} else {
		out = mdFallbackTable[3]
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(mainGo), 0o644); err != nil {
		t.Fatal(err)
	}

	prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}
	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram failed: %v", err)
	}

	u := prog.Units[0]
	var hasLive, hasDead bool
	for _, r := range u.Rodata {
		if strings.Contains(r.Name, "mdFallbackTable") {
			hasLive = true
		}
		if strings.Contains(r.Name, "cddaOnlyTable") {
			hasDead = true
		}
	}
	if !hasLive {
		t.Fatalf("expected mdFallbackTable in .rodata after optimization")
	}
	if hasDead {
		t.Fatalf("expected cddaOnlyTable to be stripped from .rodata when branch is dead")
	}
}
