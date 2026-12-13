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
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/mdtest/libretro"
)

func TestRunVerifyCmdUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runVerifyCmd(nil, &stdout, &stderr); code == 0 {
		t.Fatalf("expected non-zero exit when missing ROM arg")
	}
	if !strings.Contains(stderr.String(), "expected single <rom-or-cue-path>") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}

	stderr.Reset()
	if code := runVerifyCmd([]string{"-frames", "0", "dummy.md"}, &stdout, &stderr); code == 0 {
		t.Fatalf("expected non-zero exit for -frames 0")
	}

	stderr.Reset()
	if code := runVerifyCmd([]string{"-shot", "bad", "dummy.md"}, &stdout, &stderr); code == 0 {
		t.Fatalf("expected non-zero exit for invalid -shot")
	}

	stderr.Reset()
	if code := runVerifyCmd([]string{"-input", "10:bogus", "dummy.md"}, &stdout, &stderr); code == 0 {
		t.Fatalf("expected non-zero exit for invalid -input")
	}
}

func TestRunVerifyCmdLiveJSON(t *testing.T) {
	if !libretro.Supported() {
		t.Skip("libretro runner requires cgo on darwin or linux; skipping live verify CLI test")
	}
	if libretro.DefaultCorePath() == "" {
		t.Skip("genesis_plus_gx_libretro core not installed; skipping live verify CLI test")
	}
	sysDir := libretro.DefaultSystemDir()
	if sysDir == "" {
		t.Skip("RetroArch system directory not found; skipping live verify CLI test")
	}
	if _, err := os.Stat(filepath.Join(sysDir, "bios_CD_U.bin")); err != nil {
		t.Skip("bios_CD_U.bin not found; skipping live verify CLI test")
	}
	cuePath := os.Getenv("CHIBITEN_VERIFY_CUE")
	if cuePath == "" {
		t.Skip("CHIBITEN_VERIFY_CUE not set; skipping live verify CLI test")
	}
	if _, err := os.Stat(cuePath); err != nil {
		t.Skip("playtest CUE not present; skipping live verify CLI test")
	}

	outDir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := runVerifyCmd([]string{
		"-frames", "120",
		"-shot", "90",
		"-out", outDir,
		"-json",
		cuePath,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("runVerifyCmd returned %d, stderr: %s", code, stderr.String())
	}

	var rep libretro.Report
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal JSON output: %v\nraw:\n%s", err, stdout.String())
	}
	if rep.FramesRun != 120 || rep.NonBlackFrames == 0 || len(rep.Screenshots) != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestRunVerifyCmdLiveText(t *testing.T) {
	if !libretro.Supported() {
		t.Skip("libretro runner requires cgo on darwin or linux; skipping live verify CLI test")
	}
	if libretro.DefaultCorePath() == "" {
		t.Skip("genesis_plus_gx_libretro core not installed; skipping live verify CLI test")
	}
	sysDir := libretro.DefaultSystemDir()
	if sysDir == "" {
		t.Skip("RetroArch system directory not found; skipping live verify CLI test")
	}
	if _, err := os.Stat(filepath.Join(sysDir, "bios_CD_U.bin")); err != nil {
		t.Skip("bios_CD_U.bin not found; skipping live verify CLI test")
	}
	cuePath := os.Getenv("CHIBITEN_VERIFY_CUE")
	if cuePath == "" {
		t.Skip("CHIBITEN_VERIFY_CUE not set; skipping live verify CLI test")
	}
	if _, err := os.Stat(cuePath); err != nil {
		t.Skip("playtest CUE not present; skipping live verify CLI test")
	}

	outDir := os.Getenv("CHIBITEN_VERIFY_OUT_DIR")
	if outDir == "" {
		outDir = t.TempDir()
	}
	var stdout, stderr bytes.Buffer
	code := runVerifyCmd([]string{
		"-frames", "300",
		"-shot", "150,300",
		"-out", outDir,
		"-input", "290:down",
		cuePath,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("runVerifyCmd returned %d, stderr: %s", code, stderr.String())
	}
	out := stdout.String()
	t.Logf("\n%s", out)
	for _, want := range []string{"Verify OK:", "Frames:      300", "Audio RMS:", "Screenshots:"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output:\n%s", want, out)
		}
	}
}
