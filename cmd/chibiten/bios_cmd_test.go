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

	"github.com/danicat/chibiten/internal/rom"
)

func TestBIOSBuildDefaultAndDirectColor(t *testing.T) {
	tmp := t.TempDir()
	defaultPath := filepath.Join(tmp, "bios_default.bin")
	directColorPath := filepath.Join(tmp, "bios_directcolor.bin")

	var out, errBuf bytes.Buffer
	if code := run([]string{"bios", "build", "-o", defaultPath}, &out, &errBuf); code != 0 {
		t.Fatalf("chibiten bios build failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "131072 bytes") {
		t.Fatalf("unexpected default bios stdout: %s", out.String())
	}
	if strings.Contains(out.String(), "Direct Color") {
		t.Fatalf("default bios build should not advertise Direct Color: %s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"bios", "build", "-directcolor", "-o", directColorPath}, &out, &errBuf); code != 0 {
		t.Fatalf("chibiten bios build -directcolor failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "131072 bytes") || !strings.Contains(out.String(), "512-color Direct Color intro") {
		t.Fatalf("unexpected directcolor bios stdout: %s", out.String())
	}

	defaultROM, err := os.ReadFile(defaultPath)
	if err != nil {
		t.Fatalf("read default BIOS: %v", err)
	}
	directColorROM, err := os.ReadFile(directColorPath)
	if err != nil {
		t.Fatalf("read directcolor BIOS: %v", err)
	}
	if len(defaultROM) != rom.SegaCDBIOSExpectedSize {
		t.Fatalf("default BIOS size = %d, want %d", len(defaultROM), rom.SegaCDBIOSExpectedSize)
	}
	if len(directColorROM) != rom.SegaCDBIOSExpectedSize {
		t.Fatalf("directcolor BIOS size = %d, want %d", len(directColorROM), rom.SegaCDBIOSExpectedSize)
	}
	if got := string(defaultROM[0x100:0x110]); got != "SEGA MEGA DRIVE " {
		t.Fatalf("default BIOS console header = %q, want %q", got, "SEGA MEGA DRIVE ")
	}
	if got := string(directColorROM[0x100:0x110]); got != "SEGA MEGA DRIVE " {
		t.Fatalf("directcolor BIOS console header = %q, want %q", got, "SEGA MEGA DRIVE ")
	}
	if bytes.Equal(defaultROM, directColorROM) {
		t.Fatal("expected default Option 1 BIOS and -directcolor Option 2 BIOS images to differ")
	}
}

func TestBIOSBuildFlagValidation(t *testing.T) {
	tmp := t.TempDir()

	t.Run("minimal_and_directcolor_conflict", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		outPath := filepath.Join(tmp, "conflict.bin")
		if code := run([]string{"bios", "build", "-minimal", "-directcolor", "-o", outPath}, &out, &errBuf); code == 0 {
			t.Fatal("expected non-zero exit when combining -minimal and -directcolor")
		}
		if !strings.Contains(errBuf.String(), "-directcolor cannot be combined with -minimal") {
			t.Fatalf("unexpected stderr: %s", errBuf.String())
		}
	})

	t.Run("minimal_build_succeeds", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		outPath := filepath.Join(tmp, "minimal.bin")
		if code := run([]string{"bios", "build", "-minimal", "-o", outPath}, &out, &errBuf); code != 0 {
			t.Fatalf("chibiten bios build -minimal failed (%d): %s", code, errBuf.String())
		}
		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read minimal BIOS: %v", err)
		}
		if len(data) != rom.SegaCDBIOSExpectedSize {
			t.Fatalf("minimal BIOS size = %d, want %d", len(data), rom.SegaCDBIOSExpectedSize)
		}
	})

	t.Run("unexpected_positional_arg", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		if code := run([]string{"bios", "build", "extra"}, &out, &errBuf); code == 0 {
			t.Fatal("expected non-zero exit for unexpected positional argument")
		}
		if !strings.Contains(errBuf.String(), "unexpected positional arguments") {
			t.Fatalf("unexpected stderr: %s", errBuf.String())
		}
	})
}

func TestRunBIOSOmitsBuildAndCreatesNestedDir(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "nested", "dir", "bios.bin")

	var out, errBuf bytes.Buffer
	if code := runBIOS([]string{"-minimal", "-o", outPath}, &out, &errBuf); code != 0 {
		t.Fatalf("runBIOS without build subcommand failed (%d): %s", code, errBuf.String())
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read nested BIOS %s: %v", outPath, err)
	}
	if len(data) != rom.SegaCDBIOSExpectedSize {
		t.Fatalf("BIOS size = %d, want %d", len(data), rom.SegaCDBIOSExpectedSize)
	}
	if got := string(data[0x100:0x110]); got != "SEGA MEGA DRIVE " {
		t.Fatalf("BIOS console header = %q, want %q", got, "SEGA MEGA DRIVE ")
	}

	wantMinimal, err := rom.BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOS: %v", err)
	}
	if !bytes.Equal(data, wantMinimal) {
		t.Fatal("BIOS output does not match minimal headless bootloader (check that -minimal flag was preserved)")
	}
}

func TestRunBIOSValidation(t *testing.T) {
	tmp := t.TempDir()

	invalidCases := []struct {
		name string
		args []string
	}{
		{name: "empty_output_path", args: []string{"-minimal", "-o", ""}},
		{name: "whitespace_output_path", args: []string{"-minimal", "-o", "   "}},
		{name: "unexpected_positional_args", args: []string{"extra"}},
		{name: "minimal_and_directcolor", args: []string{"-minimal", "-directcolor", "-o", filepath.Join(tmp, "conflict.bin")}},
		{name: "unknown_flag", args: []string{"-bogus"}},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			if code := runBIOS(tc.args, &out, &errBuf); code == 0 {
				t.Fatalf("runBIOS(%v) = 0, want non-zero exit (stdout=%q)", tc.args, out.String())
			}
		})
	}

	t.Run("help_flag", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		if code := runBIOS([]string{"-h"}, &out, &errBuf); code != 0 {
			t.Fatalf("runBIOS([-h]) = %d, want 0 (stderr=%q)", code, errBuf.String())
		}
	})
}
