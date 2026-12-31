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

	"golang.org/x/tools/go/packages"
)

func TestLowerDMAInvalidateAndCleanIntrinsics(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	repoRoot := filepath.Clean(filepath.Join(wd, "..", ".."))
	dir, err := os.MkdirTemp(repoRoot, ".ir-dma-test-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	src := `package main

import (
	hw32x "github.com/danicat/chibiten/hw/32x"
	"github.com/danicat/chibiten/internal/hal/dma"
)

func main() {
	dma.Invalidate(0x06001000, 64)
	dma.Clean(0x06001000, 64)
	hw32x.InvalidateCache(0x06002000, 32)
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write main.go: %v", err)
	}

	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles |
			packages.NeedImports | packages.NeedDeps | packages.NeedTypes |
			packages.NeedSyntax | packages.NeedTypesInfo,
		Dir: dir,
	}, ".")
	if err != nil {
		t.Fatalf("packages.Load: %v", err)
	}
	prog, err := LowerPackages(LowerConfig{
		Target: "sh2_master",
		Dir:    dir,
	}, pkgs)
	if err != nil {
		t.Fatalf("LowerPackages: %v", err)
	}
	if len(prog.Units) != 1 || prog.Units[0].Entry == nil {
		t.Fatalf("expected 1 SH-2 unit with entry")
	}

	var invCount, cleanCount int
	for _, fn := range prog.Units[0].Funcs {
		for _, b := range fn.Blocks {
			for _, v := range b.Instrs {
				if v.Op == OpCacheInvalidate {
					invCount++
				}
				if v.Op == OpCacheClean {
					cleanCount++
				}
			}
		}
	}
	if invCount != 2 {
		t.Fatalf("OpCacheInvalidate count = %d, want 2", invCount)
	}
	if cleanCount != 1 {
		t.Fatalf("OpCacheClean count = %d, want 1", cleanCount)
	}
}
