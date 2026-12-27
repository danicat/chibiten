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
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/mdtest"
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

	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "frames zero", args: []string{"-frames", "0", "dummy.md"}, want: "-frames must be >= 1"},
		{name: "invalid shot", args: []string{"-shot", "bad", "dummy.md"}, want: "invalid shot frame"},
		{name: "invalid input", args: []string{"-input", "10:bogus", "dummy.md"}, want: "unknown button"},
		{name: "negative min-non-black", args: []string{"-min-non-black", "-1", "dummy.md"}, want: "-min-non-black"},
		{name: "negative min-colors", args: []string{"-min-colors", "-1", "dummy.md"}, want: "-min-colors"},
		{name: "negative min-unique-frames", args: []string{"-min-unique-frames", "-1", "dummy.md"}, want: "-min-unique-frames"},
		{name: "negative min-audio-rms", args: []string{"-min-audio-rms", "-0.1", "dummy.md"}, want: "-min-audio-rms"},
		{name: "invalid max-audio-dropouts", args: []string{"-max-audio-dropouts", "-2", "dummy.md"}, want: "-max-audio-dropouts"},
		{name: "negative max-diff-pct", args: []string{"-max-diff-pct", "-0.5", "dummy.md"}, want: "-max-diff-pct"},
		{name: "over-100 max-diff-pct", args: []string{"-max-diff-pct", "100.1", "dummy.md"}, want: "-max-diff-pct"},
		{name: "golden-dir without shot", args: []string{"-golden-dir", "/tmp/golden", "dummy.md"}, want: "-golden-dir requires -shot"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout.Reset()
			stderr.Reset()
			if code := runVerifyCmd(tc.args, &stdout, &stderr); code == 0 {
				t.Fatalf("expected non-zero exit for %v", tc.args)
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("stderr = %q, want substring %q", stderr.String(), tc.want)
			}
		})
	}
}

func TestRunVerifyCmdLiveThresholdsAndGolden(t *testing.T) {
	if !libretro.Supported() || libretro.DefaultCorePath() == "" {
		if os.Getenv("CHIBITEN_REQUIRE_VERIFY") == "1" {
			t.Fatal("CHIBITEN_REQUIRE_VERIFY=1 but genesis_plus_gx_libretro is not available")
		}
		t.Skip("genesis_plus_gx_libretro not installed")
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))

	res, err := mdtest.BuildMegaDrive(repoRoot, "./internal/mdtest/testdata/md_parity")
	if err != nil {
		t.Fatalf("BuildMegaDrive(md_parity): %v", err)
	}
	tmpDir := t.TempDir()
	romPath := filepath.Join(tmpDir, "md_parity.md")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatal(err)
	}

	goldenDir := filepath.Join(tmpDir, "golden")
	outDir := filepath.Join(tmpDir, "shots")

	// 1. Capture golden reference and verify passing thresholds in text mode.
	var stdout, stderr bytes.Buffer
	code := runVerifyCmd([]string{
		"-frames", "40",
		"-shot", "30",
		"-out", goldenDir,
		"-input", "10-25:right",
		"-min-non-black", "20",
		"-min-colors", "3",
		"-min-unique-frames", "2",
		romPath,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("runVerifyCmd pass case failed (code=%d)\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Verify OK:") || !strings.Contains(stdout.String(), "unique=") {
		t.Fatalf("unexpected text output:\n%s", stdout.String())
	}

	// 2. Verify against matching golden dir in -json mode.
	stdout.Reset()
	stderr.Reset()
	code = runVerifyCmd([]string{
		"-frames", "40",
		"-shot", "30",
		"-out", outDir,
		"-input", "10-25:right",
		"-golden-dir", goldenDir,
		"-max-diff-pct", "0.0",
		"-json",
		romPath,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("runVerifyCmd golden JSON pass failed (code=%d)\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	var parsed verifyJSONOutput
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal verify JSON: %v\nraw:\n%s", err, stdout.String())
	}
	if parsed.Report == nil || parsed.UniqueFrames < 2 || len(parsed.GoldenDiffs) != 1 || parsed.GoldenDiffs[0].DiffPixels != 0 {
		t.Fatalf("unexpected JSON report: %+v", parsed)
	}

	// 3. Fail fast on unsatisfied audio threshold (md_parity is silent until Start).
	stdout.Reset()
	stderr.Reset()
	code = runVerifyCmd([]string{
		"-frames", "20",
		"-min-audio-rms", "0.05",
		romPath,
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("expected exit code 1 when -min-audio-rms fails, got %d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Verify FAILED:") || !strings.Contains(stderr.String(), "audio RMS") {
		t.Fatalf("unexpected failure diagnostics:\nstdout:\n%s\nstderr:\n%s", stdout.String(), stderr.String())
	}

	// 4. Fail fast on corrupted golden PNG.
	badGolden := image.NewRGBA(image.Rect(0, 0, parsed.Width, parsed.Height))
	for y := 0; y < parsed.Height; y++ {
		for x := 0; x < parsed.Width; x++ {
			badGolden.SetRGBA(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	f, err := os.Create(filepath.Join(goldenDir, "frame_0030.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, badGolden); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	stdout.Reset()
	stderr.Reset()
	code = runVerifyCmd([]string{
		"-frames", "40",
		"-shot", "30",
		"-out", outDir,
		"-input", "10-25:right",
		"-golden-dir", goldenDir,
		"-max-diff-pct", "0.5",
		romPath,
	}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "golden mismatch") {
		t.Fatalf("expected exit code 1 with golden mismatch, got code=%d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
}
