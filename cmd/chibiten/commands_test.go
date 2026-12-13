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

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/compiler"
)

func TestInitGeneratesBuildableMegaDriveProject(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	projDir := filepath.Join(t.TempDir(), "starship")

	var out, errBuf bytes.Buffer
	code := run([]string{"init", "-dir", projDir, "-chibiten-path", repoRoot, "starship"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("chibiten init failed (code=%d): stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "Initialized Chibiten project") {
		t.Fatalf("unexpected init stdout: %s", out.String())
	}

	// Verify the scaffolded project passes Strict Hardware Go check and builds a Mega Drive ROM.
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    projDir,
	}, ".")
	if err != nil {
		t.Fatalf("scaffolded project failed compiler.Build:\n%v", err)
	}
	if len(res.ROM) < 65536 {
		t.Fatalf("unexpected short ROM length %d", len(res.ROM))
	}
}

func TestDoctorCommand(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"doctor"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("chibiten doctor failed (code=%d): stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "Go toolchain") {
		t.Fatalf("expected Go toolchain line in doctor output, got:\n%s", out.String())
	}
}

func TestCheckProfileTopMegaDrive(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	projDir := filepath.Join(t.TempDir(), "profgame")

	var initOut, initErr bytes.Buffer
	if code := run([]string{"init", "-dir", projDir, "-chibiten-path", repoRoot, "profgame"}, &initOut, &initErr); code != 0 {
		t.Fatalf("chibiten init failed (code=%d): stderr=%s", code, initErr.String())
	}

	// Verify Build populates CodeProfile on Mega Drive builds.
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    projDir,
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build failed: %v", err)
	}
	if res.CodeProfile == nil {
		t.Fatalf("expected non-nil CodeProfile on Mega Drive BuildResult")
	}
	if res.CodeProfile.TotalTextBytes == 0 || len(res.CodeProfile.Functions) == 0 {
		t.Fatalf("expected populated .text profile, got %+v", res.CodeProfile)
	}
	var sawInsns bool
	for _, fn := range res.CodeProfile.Functions {
		if fn.InsnCount > 0 {
			sawInsns = true
			break
		}
	}
	if !sawInsns {
		t.Fatalf("expected at least one function with InsnCount > 0, got %+v", res.CodeProfile.Functions)
	}

	// Verify `chibiten check -profile -top 5` prints the aligned tables.
	t.Chdir(projDir)
	var out, errBuf bytes.Buffer
	code := run([]string{"check", "-target", "megadrive", "-profile", "-top", "5", "."}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("chibiten check -profile -top 5 failed (code=%d): stderr=%s", code, errBuf.String())
	}
	got := out.String()
	for _, want := range []string{
		"Top ",
		"68000 .text functions",
		"Mul/Div",
		"Calls",
		"Loops",
		"Stack",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in check -profile -top output, got:\n%s", want, got)
		}
	}
}

func TestCheckProfileTopSegaCDDual(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	aetherDir := filepath.Join(filepath.Dir(filepath.Dir(wd)), "examples", "aethervanguard")

	var out, errBuf bytes.Buffer
	code := run([]string{"check", "-target", "segacd", "-profile", "-top", "5", aetherDir}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("chibiten check -target segacd -profile -top 5 failed (code=%d): stderr=%s", code, errBuf.String())
	}
	got := out.String()
	for _, want := range []string{
		"Top 5 Main-68K .text functions",
		"Top 5 Main-68K .rodata symbols",
		"Top 5 Sub-68K .text functions",
		"Top 5 Sub-68K .rodata symbols",
		"Mul/Div",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in dual-cpu check -profile -top output, got:\n%s", want, got)
		}
	}
}

func TestCheckProfileTopNegativeFailsFast(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"check", "-profile", "-top", "-1", "."}, &out, &errBuf)
	if code == 0 {
		t.Fatalf("expected non-zero exit code for -top -1")
	}
	if !strings.Contains(errBuf.String(), "-top must be >= 0") {
		t.Fatalf("unexpected stderr for -top -1: %s", errBuf.String())
	}
}

func TestVerifyCommandDispatch(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"verify"}, &out, &errBuf)
	if code == 0 {
		t.Fatalf("expected non-zero exit code for chibiten verify with no ROM path")
	}
	if !strings.Contains(errBuf.String(), "chibiten verify") {
		t.Fatalf("expected verify command error message, got stderr=%q", errBuf.String())
	}
}
