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
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseShotFrames(t *testing.T) {
	got, err := ParseShotFrames("180, 60, 300, 60")
	if err != nil {
		t.Fatalf("ParseShotFrames returned error: %v", err)
	}
	want := []int{60, 180, 300}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d]=%d, want %d", i, got[i], want[i])
		}
	}

	if _, err := ParseShotFrames("0,60"); err == nil {
		t.Fatal("expected error for frame 0, got nil")
	}
	if _, err := ParseShotFrames("abc"); err == nil {
		t.Fatal("expected error for non-integer frame, got nil")
	}
}

func TestParseInputSpec(t *testing.T) {
	events, err := ParseInputSpec("220:start,260-280:right+b")
	if err != nil {
		t.Fatalf("ParseInputSpec returned error: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("got %d events, want 2", len(events))
	}
	if events[0].StartFrame != 220 || events[0].EndFrame != 220+DefaultInputHoldFrames-1 || events[0].Buttons != ButtonStart {
		t.Fatalf("event[0] = %+v, unexpected", events[0])
	}
	if events[1].StartFrame != 260 || events[1].EndFrame != 280 || events[1].Buttons != (ButtonRight|ButtonB) {
		t.Fatalf("event[1] = %+v, unexpected", events[1])
	}

	if got := buttonsAtFrame(events, 222); got != ButtonStart {
		t.Fatalf("frame 222 buttons = %v, want ButtonStart", got)
	}
	if got := buttonsAtFrame(events, 270); got != (ButtonRight | ButtonB) {
		t.Fatalf("frame 270 buttons = %v, want ButtonRight|ButtonB", got)
	}
	if got := buttonsAtFrame(events, 100); got != 0 {
		t.Fatalf("frame 100 buttons = %v, want 0", got)
	}

	if _, err := ParseInputSpec("220:unknown"); err == nil {
		t.Fatal("expected error for unknown button, got nil")
	}
	if _, err := ParseInputSpec("250-240:start"); err == nil {
		t.Fatal("expected error for inverted range, got nil")
	}
	if _, err := ParseInputSpec("badformat"); err == nil {
		t.Fatal("expected error for missing colon, got nil")
	}
}

func TestRunValidationErrors(t *testing.T) {
	if _, err := Run(Config{}); err == nil {
		t.Fatal("expected error when ContentPath is empty")
	}
	if _, err := Run(Config{ContentPath: "/nonexistent/rom.md"}); err == nil {
		t.Fatal("expected error when ContentPath does not exist")
	}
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
