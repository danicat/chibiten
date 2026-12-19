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
	"runtime/debug"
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
	got := out.String()
	for _, want := range []string{"Go toolchain", "Emulator", "Sega CD", "Verify core"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in doctor output, got:\n%s", want, got)
		}
	}
}

func TestDoctorVerifyCoreStatus(t *testing.T) {
	if got := formatVerifyCoreStatus(false, "", "", "windows", "amd64"); !strings.Contains(got, "unavailable") || !strings.Contains(got, "cgo") {
		t.Fatalf("unexpected unsupported verify status: %q", got)
	}
	if got := formatVerifyCoreStatus(true, "", "", "darwin", "arm64"); !strings.Contains(got, "not found") || !strings.Contains(got, "-core") || !strings.Contains(got, "-system-dir") {
		t.Fatalf("unexpected missing core verify status: %q", got)
	}
	if got := formatVerifyCoreStatus(true, "/cores/gpgx.dylib", "", "darwin", "arm64"); !strings.Contains(got, "ready for Mega Drive") || !strings.Contains(got, "-system-dir") {
		t.Fatalf("unexpected missing systemDir verify status: %q", got)
	}
	if got := formatVerifyCoreStatus(true, "/cores/gpgx.dylib", "/retroarch/system", "darwin", "arm64"); !strings.Contains(got, "ready (/cores/gpgx.dylib; system dir /retroarch/system)") {
		t.Fatalf("unexpected ready verify status: %q", got)
	}
}

func TestInitRejectsInvalidNamesBeforeMkdir(t *testing.T) {
	badNames := []string{
		"",
		".",
		"..",
		"a/b",
		`a\b`,
		"foo bar",
		" leading",
		"trailing ",
		"tab\tname",
		"nul\x00byte",
		".leadingdot",
		"trailingdot.",
		"-leadinghyphen",
		"trailinghyphen-",
		"bad@char",
		"bad$char",
		"café",
	}
	for _, name := range badNames {
		targetDir := filepath.Join(t.TempDir(), "should-not-exist")
		var out, errBuf bytes.Buffer
		code := run([]string{"init", "-dir", targetDir, "--", name}, &out, &errBuf)
		if code == 0 {
			t.Errorf("expected init to reject invalid name %q", name)
		}
		if !strings.Contains(errBuf.String(), "invalid project name") {
			t.Errorf("expected invalid project name error for %q, got stderr=%q", name, errBuf.String())
		}
		if _, err := os.Stat(targetDir); !os.IsNotExist(err) {
			t.Errorf("expected targetDir %q not to be created for invalid name %q (stat err=%v)", targetDir, name, err)
		}
	}
}

func TestInitPreChecksAllFilesBeforeWritingAny(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	targetDir := t.TempDir()

	// Pre-create tiles.go (the last file in slice order) to prove pre-check
	// prevents writing earlier files (go.mod, main.go).
	existingTiles := filepath.Join(targetDir, "tiles.go")
	const sentinel = "// sentinel tiles\n"
	if err := os.WriteFile(existingTiles, []byte(sentinel), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := run([]string{"init", "-dir", targetDir, "-chibiten-path", repoRoot, "mygame"}, &out, &errBuf)
	if code == 0 {
		t.Fatal("expected init to fail when tiles.go already exists")
	}
	if !strings.Contains(errBuf.String(), "refusing to overwrite existing file") || !strings.Contains(errBuf.String(), "tiles.go") {
		t.Fatalf("unexpected stderr: %q", errBuf.String())
	}
	for _, mustNotExist := range []string{"go.mod", "main.go"} {
		if _, err := os.Stat(filepath.Join(targetDir, mustNotExist)); !os.IsNotExist(err) {
			t.Fatalf("expected %s not to be written on collision (stat err=%v)", mustNotExist, err)
		}
	}
	got, err := os.ReadFile(existingTiles)
	if err != nil || string(got) != sentinel {
		t.Fatalf("existing tiles.go was modified: got=%q err=%v", string(got), err)
	}
}

func TestInitGoModVersionResolution(t *testing.T) {
	// 1. Local replace path preserves v0.0.0 + replace directive and omits go mod tidy.
	modReplace := formatInitGoMod("starship", "/tmp/chibiten", "")
	if !strings.Contains(modReplace, "require github.com/danicat/chibiten v0.0.0\n") || !strings.Contains(modReplace, "replace github.com/danicat/chibiten => ") {
		t.Fatalf("unexpected go.mod with replace:\n%s", modReplace)
	}
	nextReplace := formatInitNextSteps("starship", "starship", "/tmp/chibiten", "")
	if strings.Contains(nextReplace, "go mod tidy") || strings.Contains(nextReplace, "go get") {
		t.Fatalf("expected replace Next steps to skip go get/tidy, got:\n%s", nextReplace)
	}

	// 2. Released build version stamps exact semver without replace and runs go mod tidy before check.
	if got := resolveChibitenModuleVersion(&debug.BuildInfo{Main: debug.Module{Version: "v0.3.1"}}); got != "v0.3.1" {
		t.Fatalf("resolveChibitenModuleVersion(v0.3.1) = %q, want v0.3.1", got)
	}
	modTagged := formatInitGoMod("starship", "", "v0.3.1")
	if !strings.Contains(modTagged, "require github.com/danicat/chibiten v0.3.1\n") || strings.Contains(modTagged, "replace ") {
		t.Fatalf("unexpected tagged go.mod:\n%s", modTagged)
	}
	nextTagged := formatInitNextSteps("starship", "starship", "", "v0.3.1")
	tidyIdx := strings.Index(nextTagged, "  go mod tidy\n")
	checkIdx := strings.Index(nextTagged, "  chibiten check -profile .\n")
	if tidyIdx < 0 || checkIdx < 0 || tidyIdx > checkIdx || strings.Contains(nextTagged, "go get") {
		t.Fatalf("expected tagged non-replace Next steps to include 'go mod tidy' before check, got:\n%s", nextTagged)
	}

	// 3. Unresolvable/dev versions omit fake v0.0.0 and emit go get && go mod tidy guidance.
	for _, badVer := range []string{"", "(devel)", "v0.0.0", "v0.0.0+dirty", "v0.2.0+dirty", "not-a-version"} {
		if got := resolveChibitenModuleVersion(&debug.BuildInfo{Main: debug.Module{Version: badVer}}); got != "" {
			t.Errorf("resolveChibitenModuleVersion(%q) = %q, want empty", badVer, got)
		}
	}
	modDev := formatInitGoMod("starship", "", "")
	if strings.Contains(modDev, "v0.0.0") || strings.Contains(modDev, "require ") {
		t.Fatalf("unexpected require/v0.0.0 in dev go.mod:\n%s", modDev)
	}
	nextDev := formatInitNextSteps("starship", "starship", "", "")
	getIdx := strings.Index(nextDev, "  go get github.com/danicat/chibiten@latest && go mod tidy\n")
	checkIdx = strings.Index(nextDev, "  chibiten check -profile .\n")
	if getIdx < 0 || checkIdx < 0 || getIdx > checkIdx {
		t.Fatalf("expected devel non-replace Next steps to include go get && go mod tidy before check, got:\n%s", nextDev)
	}

	// 4. End-to-end init outside chibiten repo (where test binary BuildInfo is (devel)).
	outside := t.TempDir()
	t.Chdir(outside)
	var out, errBuf bytes.Buffer
	code := run([]string{"init", "my_game-1.0"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("chibiten init outside repo failed (%d): %s", code, errBuf.String())
	}
	goModBytes, err := os.ReadFile(filepath.Join(outside, "my_game-1.0", "go.mod"))
	if err != nil {
		t.Fatalf("read generated go.mod: %v", err)
	}
	if strings.Contains(string(goModBytes), "v0.0.0") || strings.Contains(string(goModBytes), "replace ") {
		t.Fatalf("expected clean go.mod without fake v0.0.0 outside repo, got:\n%s", string(goModBytes))
	}
	if !strings.Contains(out.String(), "go get github.com/danicat/chibiten@latest && go mod tidy") {
		t.Fatalf("expected go get guidance in Next steps, got:\n%s", out.String())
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
