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

//go:build !chibiten_md && !chibiten_z80

package mdtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildSegaCD(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))

	pkgDir := t.TempDir()
	goMod := "module example.com/mdtestscd\n\n" +
		"go 1.24\n\n" +
		"require github.com/danicat/chibiten v0.0.0\n\n" +
		"replace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(pkgDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	mainSrc := `//go:build chibiten_md && chibiten_scd

package main

var ticks uint16

func main() {
	ticks++
}
`
	if err := os.WriteFile(filepath.Join(pkgDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	dataDir := filepath.Join(pkgDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const wantHello = "HELLO SEGA CD\n"
	if err := os.WriteFile(filepath.Join(dataDir, "HELLO.TXT"), []byte(wantHello), 0o644); err != nil {
		t.Fatal(err)
	}

	res := BuildSegaCD(t, pkgDir, dataDir)

	if res.MainBinSize == 0 || res.WordRAMUsed != res.MainBinSize {
		t.Fatalf("unexpected MainBinSize=%d WordRAMUsed=%d", res.MainBinSize, res.WordRAMUsed)
	}
	if !strings.HasSuffix(res.ISOPath, ".iso") {
		t.Fatalf("ISOPath = %q, want .iso suffix", res.ISOPath)
	}
	if !strings.HasSuffix(res.CUEPath, ".cue") {
		t.Fatalf("CUEPath = %q, want .cue suffix", res.CUEPath)
	}

	mainBin, err := res.ISO.ReadFile("MAIN.BIN")
	if err != nil {
		t.Fatalf("ReadFile(MAIN.BIN): %v", err)
	}
	if len(mainBin) != res.MainBinSize {
		t.Fatalf("MAIN.BIN len = %d, want %d", len(mainBin), res.MainBinSize)
	}

	gotHello, err := res.ISO.ReadFile("HELLO.TXT")
	if err != nil {
		t.Fatalf("ReadFile(HELLO.TXT): %v", err)
	}
	if string(gotHello) != wantHello {
		t.Fatalf("HELLO.TXT = %q, want %q", string(gotHello), wantHello)
	}

	cueBytes, err := os.ReadFile(res.CUEPath)
	if err != nil {
		t.Fatalf("read CUE: %v", err)
	}
	if !strings.Contains(string(cueBytes), "TRACK 01 MODE1/2048") {
		t.Fatalf("CUE missing Track 01 declaration:\n%s", string(cueBytes))
	}
}

func TestBlastEmSegaCDDemo(t *testing.T) {
	if os.Getenv("CHIBITEN_BLASTEM_SEGACD") == "" {
		t.Skip("set CHIBITEN_BLASTEM_SEGACD=1 to run live BlastEm Sega CD test (BlastEm 1.0.0 macOS arm64 currently segfaults in -b headless mode and hangs at PC=$200 on Sega CD)")
	}
	if _, err := exec.LookPath("blastem"); err != nil {
		t.Skip("blastem not found on PATH; skipping live Sega CD hardware test")
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	demoDir := filepath.Join(repoRoot, "examples", "cddemo")
	dataDir := filepath.Join(demoDir, "data")

	buildRes := BuildSegaCD(t, demoDir, dataDir)
	perf := VerifyBlastEmSegaCD(t, buildRes.CUEPath, 8)
	t.Logf("BlastEm Sega CD live boot OK: MAIN.BIN reached at 0x%08X, VBlanks=%d", perf.MainBinPC, perf.VBlanks)
}
