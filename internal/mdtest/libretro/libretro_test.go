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

package libretro

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseShotFrames(t *testing.T) {
	t.Run("valid specs", func(t *testing.T) {
		tests := []struct {
			name string
			spec string
			want []int
		}{
			{name: "empty", spec: "", want: nil},
			{name: "whitespace only", spec: "   \t ", want: nil},
			{name: "boundary frame 1", spec: "1, 60", want: []int{1, 60}},
			{name: "empty comma tokens", spec: " , 1 , , 2 ,", want: []int{1, 2}},
			{name: "sorted and deduplicated", spec: "180, 60, 300, 60", want: []int{60, 180, 300}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := ParseShotFrames(tc.spec)
				if err != nil {
					t.Fatalf("ParseShotFrames(%q) returned error: %v", tc.spec, err)
				}
				if tc.want == nil {
					if got != nil {
						t.Fatalf("ParseShotFrames(%q) = %v, want nil", tc.spec, got)
					}
					return
				}
				if !slices.Equal(got, tc.want) {
					t.Fatalf("ParseShotFrames(%q) = %v, want %v", tc.spec, got, tc.want)
				}
			})
		}
	})

	t.Run("invalid specs", func(t *testing.T) {
		for _, spec := range []string{"0,60", "-1,60", "abc"} {
			if _, err := ParseShotFrames(spec); err == nil {
				t.Errorf("ParseShotFrames(%q) = nil error, want error", spec)
			}
		}
	})
}

func TestParseInputSpec(t *testing.T) {
	t.Run("empty and whitespace specs", func(t *testing.T) {
		for _, spec := range []string{"", "   \t "} {
			got, err := ParseInputSpec(spec)
			if err != nil {
				t.Fatalf("ParseInputSpec(%q) returned error: %v", spec, err)
			}
			if got != nil {
				t.Fatalf("ParseInputSpec(%q) = %v, want nil", spec, got)
			}
		}
	})

	t.Run("valid specs and boundaries", func(t *testing.T) {
		allButtons := ButtonUp | ButtonDown | ButtonLeft | ButtonRight |
			ButtonA | ButtonB | ButtonC | ButtonX | ButtonY | ButtonZ |
			ButtonStart | ButtonMode

		tests := []struct {
			name string
			spec string
			want []InputEvent
		}{
			{
				name: "single and ranged events",
				spec: "220:start,260-280:right+b",
				want: []InputEvent{
					{StartFrame: 220, EndFrame: 220 + DefaultInputHoldFrames - 1, Buttons: ButtonStart},
					{StartFrame: 260, EndFrame: 280, Buttons: ButtonRight | ButtonB},
				},
			},
			{
				name: "single frame boundary 1",
				spec: "1:a",
				want: []InputEvent{
					{StartFrame: 1, EndFrame: 1 + DefaultInputHoldFrames - 1, Buttons: ButtonA},
				},
			},
			{
				name: "exact 1-frame range",
				spec: "1-1:a",
				want: []InputEvent{
					{StartFrame: 1, EndFrame: 1, Buttons: ButtonA},
				},
			},
			{
				name: "empty comma tokens",
				spec: " , 1:a , , 10:b ,",
				want: []InputEvent{
					{StartFrame: 1, EndFrame: 1 + DefaultInputHoldFrames - 1, Buttons: ButtonA},
					{StartFrame: 10, EndFrame: 10 + DefaultInputHoldFrames - 1, Buttons: ButtonB},
				},
			},
			{
				name: "all 12 6-button controller buttons",
				spec: "1:up+down+left+right+a+b+c+x+y+z+start+mode",
				want: []InputEvent{
					{StartFrame: 1, EndFrame: 1 + DefaultInputHoldFrames - 1, Buttons: allButtons},
				},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := ParseInputSpec(tc.spec)
				if err != nil {
					t.Fatalf("ParseInputSpec(%q) returned error: %v", tc.spec, err)
				}
				if !slices.Equal(got, tc.want) {
					t.Fatalf("ParseInputSpec(%q) = %+v, want %+v", tc.spec, got, tc.want)
				}
			})
		}
	})

	t.Run("individual button mapping", func(t *testing.T) {
		buttons := []struct {
			name string
			want Button
		}{
			{"up", ButtonUp},
			{"down", ButtonDown},
			{"left", ButtonLeft},
			{"right", ButtonRight},
			{"a", ButtonA},
			{"b", ButtonB},
			{"c", ButtonC},
			{"x", ButtonX},
			{"y", ButtonY},
			{"z", ButtonZ},
			{"start", ButtonStart},
			{"mode", ButtonMode},
			{"UP", ButtonUp},
		}
		for _, tc := range buttons {
			got, err := ParseInputSpec("1:" + tc.name)
			if err != nil {
				t.Fatalf("ParseInputSpec(%q) returned error: %v", tc.name, err)
			}
			if len(got) != 1 || got[0].Buttons != tc.want {
				t.Fatalf("ParseInputSpec(%q) = %+v, want single event with mask %v", tc.name, got, tc.want)
			}
		}
	})

	t.Run("invalid specs", func(t *testing.T) {
		invalid := []struct {
			name string
			spec string
		}{
			{name: "missing colon", spec: "badformat"},
			{name: "leading colon", spec: ":start"},
			{name: "trailing colon", spec: "10:"},
			{name: "leading dash", spec: "-5:a"},
			{name: "zero range start", spec: "0-5:a"},
			{name: "inverted range", spec: "250-240:start"},
			{name: "non-numeric range start", spec: "a-5:a"},
			{name: "non-numeric range end", spec: "1-b:a"},
			{name: "zero single frame", spec: "0:a"},
			{name: "non-numeric single frame", spec: "abc:a"},
			{name: "empty button token", spec: "10:a+"},
			{name: "unknown button", spec: "220:unknown"},
		}
		for _, tc := range invalid {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := ParseInputSpec(tc.spec); err == nil {
					t.Errorf("ParseInputSpec(%q) = nil error, want error", tc.spec)
				}
			})
		}
	})
}

func TestButtonsAtFrame(t *testing.T) {
	events := []InputEvent{
		{StartFrame: 10, EndFrame: 15, Buttons: ButtonStart},
		{StartFrame: 15, EndFrame: 20, Buttons: ButtonRight | ButtonB},
	}

	tests := []struct {
		frame int
		want  Button
	}{
		{frame: 9, want: 0},
		{frame: 10, want: ButtonStart},
		{frame: 12, want: ButtonStart},
		{frame: 15, want: ButtonStart | ButtonRight | ButtonB},
		{frame: 16, want: ButtonRight | ButtonB},
		{frame: 20, want: ButtonRight | ButtonB},
		{frame: 21, want: 0},
	}

	for _, tc := range tests {
		if got := buttonsAtFrame(events, tc.frame); got != tc.want {
			t.Errorf("buttonsAtFrame(events, %d) = %v, want %v", tc.frame, got, tc.want)
		}
	}

	single := []InputEvent{{StartFrame: 1, EndFrame: 1, Buttons: ButtonA}}
	if got := buttonsAtFrame(single, 0); got != 0 {
		t.Errorf("buttonsAtFrame(single, 0) = %v, want 0", got)
	}
	if got := buttonsAtFrame(single, 1); got != ButtonA {
		t.Errorf("buttonsAtFrame(single, 1) = %v, want ButtonA", got)
	}
	if got := buttonsAtFrame(single, 2); got != 0 {
		t.Errorf("buttonsAtFrame(single, 2) = %v, want 0", got)
	}
}

func TestRunValidationErrors(t *testing.T) {
	if _, err := Run(Config{}); err == nil {
		t.Fatal("expected error when ContentPath is empty")
	}
	if _, err := Run(Config{ContentPath: "/nonexistent/rom.md"}); err == nil {
		t.Fatal("expected error when ContentPath does not exist")
	}

	t.Run("content path is a directory", func(t *testing.T) {
		dir := t.TempDir()
		contentDir := filepath.Join(dir, "rom_dir")
		if err := os.Mkdir(contentDir, 0o755); err != nil {
			t.Fatalf("mkdir %q: %v", contentDir, err)
		}
		corePath := filepath.Join(dir, "dummy_core.dylib")
		if err := os.WriteFile(corePath, []byte("placeholder"), 0o644); err != nil {
			t.Fatalf("write %q: %v", corePath, err)
		}
		outDir := filepath.Join(dir, "out")

		_, err := Run(Config{
			ContentPath: contentDir,
			CorePath:    corePath,
			SystemDir:   dir,
			SaveDir:     dir,
			Frames:      10,
			ShotFrames:  []int{1},
			OutDir:      outDir,
		})
		if err == nil {
			t.Fatal("expected error when ContentPath is a directory, got nil")
		}
		if errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected directory error, got not-exist error: %v", err)
		}
		if _, statErr := os.Stat(outDir); !os.IsNotExist(statErr) {
			t.Fatalf("expected Run to fail before creating OutDir %q", outDir)
		}
	})

	t.Run("explicit core path does not exist", func(t *testing.T) {
		dir := t.TempDir()
		romPath := filepath.Join(dir, "game.md")
		if err := os.WriteFile(romPath, []byte("placeholder"), 0o644); err != nil {
			t.Fatalf("write %q: %v", romPath, err)
		}
		missingCore := filepath.Join(dir, "missing_core.dylib")
		outDir := filepath.Join(dir, "out")

		_, err := Run(Config{
			ContentPath: romPath,
			CorePath:    missingCore,
			SystemDir:   dir,
			SaveDir:     dir,
			Frames:      10,
			ShotFrames:  []int{1},
			OutDir:      outDir,
		})
		if err == nil {
			t.Fatal("expected error when CorePath does not exist, got nil")
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected os.ErrNotExist for missing CorePath, got: %v", err)
		}
		if _, statErr := os.Stat(outDir); !os.IsNotExist(statErr) {
			t.Fatalf("expected Run to fail before creating OutDir %q", outDir)
		}
	})
}

func TestRunExplicitSystemDirValidation(t *testing.T) {
	dir := t.TempDir()
	romPath := filepath.Join(dir, "game.md")
	corePath := filepath.Join(dir, "dummy_core.dylib")
	notADirPath := filepath.Join(dir, "bios_file.bin")

	for _, p := range []string{romPath, corePath, notADirPath} {
		if err := os.WriteFile(p, []byte("placeholder"), 0o644); err != nil {
			t.Fatalf("write %q: %v", p, err)
		}
	}

	t.Run("nonexistent system dir", func(t *testing.T) {
		missingDir := filepath.Join(dir, "no_such_system_dir")
		_, err := Run(Config{
			ContentPath: romPath,
			CorePath:    corePath,
			SystemDir:   missingDir,
		})
		if err == nil {
			t.Fatal("expected error for non-existent explicit SystemDir, got nil")
		}
		if !strings.Contains(err.Error(), "system dir") || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("unexpected error for non-existent SystemDir: %v", err)
		}
	})

	t.Run("file instead of directory", func(t *testing.T) {
		_, err := Run(Config{
			ContentPath: romPath,
			CorePath:    corePath,
			SystemDir:   notADirPath,
		})
		if err == nil {
			t.Fatal("expected error when explicit SystemDir is a regular file, got nil")
		}
		if !strings.Contains(err.Error(), "system dir") || !strings.Contains(err.Error(), "not a directory") {
			t.Fatalf("unexpected error when SystemDir is a regular file: %v", err)
		}
	})
}
