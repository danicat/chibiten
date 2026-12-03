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

package compiler_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/hw/z80"
)

func TestSingleBuildMultiCPUZ80LaunchAndSwap(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))

	tmpDir := t.TempDir()
	goMod := "module z80launchtest\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	// Single game package containing 68K main() plus TWO distinct Z80 coprocessor routines
	// launched on demand via z80.Launch, alongside a large 68K-only read-only table that
	// must NOT leak into either 8 KB Z80 RAM image.
	src := `package main

import "github.com/danicat/chibiten/hw/z80"

var big68kTable = [16384]uint8{1, 2, 3, 4}

func z80DriverA() {
	z80.DisableIRQ()
	for z80.Running() {
		if z80.PendingCmd() != 0 {
			z80.AckCmd(z80.CmdArg() + 10)
		}
	}
}

func z80DriverB() {
	z80.DisableIRQ()
	for z80.Running() {
		if z80.PendingCmd() != 0 {
			z80.AckCmd(z80.CmdArg() * 2)
		}
	}
}

func main() {
	_ = big68kTable[0]
	z80.Launch(z80DriverA)
	z80.Send(1, 5)
	_ = z80.Status()
	z80.Launch(z80DriverB)
	z80.Send(1, 7)
	_ = z80.Status()
	z80.Stop()
}
`
	if err := os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    tmpDir,
		Title:  "Z80 LAUNCH TEST",
	}, ".")
	if err != nil {
		t.Fatalf("multi-CPU Mega Drive build failed: %v", err)
	}
	if len(res.Z80Images) != 2 {
		t.Fatalf("embedded Z80 images = %d, want 2", len(res.Z80Images))
	}
	for i, img := range res.Z80Images {
		if len(img.Binary) == 0 || len(img.Binary) > 4096 {
			t.Fatalf("Z80 image[%d] unexpected size %d B (possible 68K rodata leak?)", i, len(img.Binary))
		}
	}
}

func TestZ80LaunchRejectsClosure(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))

	tmpDir := t.TempDir()
	goMod := "module z80launchbad\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `package main

import "github.com/danicat/chibiten/hw/z80"

func main() {
	z80.Launch(func() {
		z80.AckCmd(1)
	})
}
`
	if err := os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = compiler.Check(compiler.CheckConfig{Dir: tmpDir}, ".")
	if err == nil {
		t.Fatal("expected checker to reject closure passed to z80.Launch")
	}
	if !strings.Contains(err.Error(), "z80.Launch") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestZ80DesktopLockstepLaunchSwapAndStop(t *testing.T) {
	defer z80.Stop()

	driverA := func() {
		for z80.Running() {
			if z80.PendingCmd() == 1 {
				z80.AckCmd(z80.CmdArg() + 10)
			}
		}
	}
	driverB := func() {
		for z80.Running() {
			if z80.PendingCmd() == 1 {
				z80.AckCmd(z80.CmdArg() * 3)
			}
		}
	}

	z80.Launch(driverA)
	z80.Send(1, 5)
	if got := z80.Status(); got != 15 {
		t.Fatalf("driverA status = %d, want 15", got)
	}

	// Swapping to driverB cleanly stops driverA and runs driverB in lockstep.
	z80.Launch(driverB)
	z80.Send(1, 7)
	if got := z80.Status(); got != 21 {
		t.Fatalf("driverB status = %d, want 21", got)
	}
}
