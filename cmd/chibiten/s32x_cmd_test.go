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

	"github.com/danicat/chibiten/internal/mdtest/libretro"
)

func TestDoctor32XStatusFormatting(t *testing.T) {
	if got := format32XStatus("", ""); !strings.Contains(got, "not found") || !strings.Contains(got, "ares") || !strings.Contains(got, "picodrive_libretro") {
		t.Fatalf("missing 32X emulator status should be actionable, got: %q", got)
	}
	if got := format32XStatus("/usr/local/bin/ares", ""); !strings.Contains(got, "ready") || !strings.Contains(got, "/usr/local/bin/ares") {
		t.Fatalf("unexpected ares ready status: %q", got)
	}
	if got := format32XStatus("/usr/local/bin/retroarch", "/cores/picodrive_libretro.dylib"); !strings.Contains(got, "ready") || !strings.Contains(got, "picodrive_libretro.dylib") {
		t.Fatalf("unexpected retroarch+picodrive ready status: %q", got)
	}

	if got := formatVerify32XCoreStatus(false, "", "windows", "amd64"); !strings.Contains(got, "unavailable") || !strings.Contains(got, "CGO_ENABLED=1") {
		t.Fatalf("unexpected unsupported verify 32X status: %q", got)
	}
	if got := formatVerify32XCoreStatus(true, "", "darwin", "arm64"); !strings.Contains(got, "not found") || !strings.Contains(got, "picodrive_libretro") {
		t.Fatalf("missing PicoDrive status should be actionable, got: %q", got)
	}
	if got := formatVerify32XCoreStatus(true, "/cores/picodrive_libretro.dylib", "darwin", "arm64"); !strings.Contains(got, "ready") || !strings.Contains(got, "picodrive_libretro.dylib") {
		t.Fatalf("unexpected ready PicoDrive status: %q", got)
	}
}

func TestDoctorIncludes32XLines(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"doctor"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("chibiten doctor exited %d: stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "Sega 32X") {
		t.Fatalf("doctor output missing Sega 32X status:\n%s", out)
	}
	if !strings.Contains(out, "Verify 32X") {
		t.Fatalf("doctor output missing Verify 32X status:\n%s", out)
	}
}

func TestCLIBuildAndVerify32X(t *testing.T) {
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	modDir := t.TempDir()
	goMod := "module example.com/test32x\n\ngo 1.25.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	regDir := filepath.Join(modDir, "internal", "hal", "reg")
	if err := os.MkdirAll(regDir, 0o755); err != nil {
		t.Fatalf("mkdir internal/hal/reg: %v", err)
	}
	regSrc := "package reg\nfunc Read16(addr uint32) uint16 { return 0 }\nfunc Write16(addr uint32, val uint16) {}\nfunc Write32(addr uint32, val uint32) {}\n"
	if err := os.WriteFile(filepath.Join(regDir, "reg.go"), []byte(regSrc), 0o644); err != nil {
		t.Fatalf("write reg.go: %v", err)
	}
	masterDir := filepath.Join(modDir, "master")
	if err := os.MkdirAll(masterDir, 0o755); err != nil {
		t.Fatalf("mkdir master: %v", err)
	}
	masterSrc := `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

import "example.com/test32x/internal/hal/reg"

func main() {
	reg.Write16(0x20004100, 0x0082)
	for buf := 0; buf < 2; buf++ {
		var lineOff uint16 = 0x0100
		for y := uint32(0); y < 200; y++ {
			reg.Write16(0x24000000+y*2, lineOff)
			lineOff += 320
		}
		for i := uint32(0); i < 320*200/2; i++ {
			reg.Write32(0x24000200+i*4, 0x7C007C00) // solid BGR555 pure blue
		}
		fs := reg.Read16(0x2000410A) ^ 1
		reg.Write16(0x2000410A, fs)
		want := fs & 1
		for (reg.Read16(0x2000410A) & 1) != want {
		}
	}
	for {
	}
}
`
	if err := os.WriteFile(filepath.Join(masterDir, "main.go"), []byte(masterSrc), 0o644); err != nil {
		t.Fatalf("write master/main.go: %v", err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(modDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	// 1. chibiten check -target 32x -32x-mode=multi-cpu -32x-master ./master
	var chkOut, chkErr bytes.Buffer
	if code := run([]string{"check", "-target", "32x", "-32x-mode=multi-cpu", "-32x-master", "./master"}, &chkOut, &chkErr); code != 0 {
		t.Fatalf("chibiten check 32x failed (%d): stdout=%s stderr=%s", code, chkOut.String(), chkErr.String())
	}
	if !strings.Contains(chkOut.String(), "OK (32x/multi-cpu)") {
		t.Fatalf("unexpected check output: %s", chkOut.String())
	}

	// 2. chibiten build -target 32x -32x-mode=multi-cpu -32x-master ./master -o out.32x
	outPath := filepath.Join(modDir, "out.32x")
	var buildOut, buildErr bytes.Buffer
	if code := run([]string{"build", "-target", "32x", "-32x-mode=multi-cpu", "-32x-master", "./master", "-o", outPath}, &buildOut, &buildErr); code != 0 {
		t.Fatalf("chibiten build 32x failed (%d): stdout=%s stderr=%s", code, buildOut.String(), buildErr.String())
	}
	if !strings.Contains(buildOut.String(), "(32x/multi-cpu)") {
		t.Fatalf("unexpected build output: %s", buildOut.String())
	}

	// 3. chibiten verify -frames 30 -min-non-black 10 out.32x (auto-selects picodrive_libretro)
	if !libretro.Supported() || libretro.Default32XCorePath() == "" {
		t.Skip("picodrive_libretro not available for headless chibiten verify")
	}
	var verOut, verErr bytes.Buffer
	if code := run([]string{"verify", "-frames", "30", "-min-non-black", "10", outPath}, &verOut, &verErr); code != 0 {
		t.Fatalf("chibiten verify .32x failed (%d): stdout=%s stderr=%s", code, verOut.String(), verErr.String())
	}
	if !strings.Contains(verOut.String(), "Verify OK:") || !strings.Contains(verOut.String(), "picodrive_libretro") {
		t.Fatalf("unexpected verify output:\n%s", verOut.String())
	}
}
