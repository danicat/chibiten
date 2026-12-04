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
	"testing"
)

func TestLowerPackagesSegaCDTargets(t *testing.T) {
	dir := t.TempDir()
	goMod := "module example.com/scdtarget\n\ngo 1.24\n"
	mainGo := "package main\n\nvar counter uint16 = 1\n\nfunc main() {\n\tcounter++\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(mainGo), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		target   string
		wantArch Arch
		wantName string
		wantErr  bool
	}{
		{target: "sub68k", wantArch: ArchSub68k, wantName: "sub68k"},
		{target: "scd_sub", wantArch: ArchSub68k, wantName: "sub68k"},
		{target: "segacd", wantArch: ArchM68k, wantName: "main68k"},
		{target: "mcd", wantArch: ArchM68k, wantName: "main68k"},
		{target: "megacd", wantArch: ArchM68k, wantName: "main68k"},
		{target: "unknown_console", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.target, func(t *testing.T) {
			prog, err := LoadAndLower(LowerConfig{
				Target: tc.target,
				Dir:    dir,
			}, ".")
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for target %q, got nil", tc.target)
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadAndLower(%q) failed: %v", tc.target, err)
			}
			if len(prog.Units) != 1 || prog.Units[0] == nil {
				t.Fatalf("expected 1 CPUUnit, got %d", len(prog.Units))
			}
			u := prog.Units[0]
			if u.Arch != tc.wantArch {
				t.Fatalf("target %q: Arch = %s, want %s", tc.target, u.Arch, tc.wantArch)
			}
			if u.Name != tc.wantName {
				t.Fatalf("target %q: Unit.Name = %q, want %q", tc.target, u.Name, tc.wantName)
			}
		})
	}
}
