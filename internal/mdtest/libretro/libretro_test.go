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
	"image"
	"image/color"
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

func TestRunCaptureFramesValidation(t *testing.T) {
	dir := t.TempDir()
	romPath := filepath.Join(dir, "game.md")
	corePath := filepath.Join(dir, "dummy_core.dylib")
	for _, p := range []string{romPath, corePath} {
		if err := os.WriteFile(p, []byte("placeholder"), 0o644); err != nil {
			t.Fatalf("write %q: %v", p, err)
		}
	}

	for _, frame := range []int{0, -1, 11} {
		_, err := Run(Config{
			ContentPath:   romPath,
			CorePath:      corePath,
			SystemDir:     dir,
			SaveDir:       dir,
			Frames:        10,
			CaptureFrames: []int{frame},
		})
		if err == nil {
			t.Fatalf("expected out-of-range error for CaptureFrames=%d, got nil", frame)
		}
		if !strings.Contains(err.Error(), "capture frame") {
			t.Fatalf("unexpected error for CaptureFrames=%d: %v", frame, err)
		}
	}
}

func TestQuantizeRGB333(t *testing.T) {
	// Linear Chibiten desktop VDP expansion: (c<<5)|(c<<2)|(c>>1)
	linear := [8]uint8{0, 36, 73, 109, 146, 182, 219, 255}
	// Real Mega Drive YM7101 non-linear DAC curve
	ym7101 := [8]uint8{0, 52, 87, 116, 144, 172, 206, 255}

	for i := uint8(0); i < 8; i++ {
		lr, lg, lb := QuantizeRGB333(linear[i], linear[i], linear[i])
		yr, yg, yb := QuantizeRGB333(ym7101[i], ym7101[i], ym7101[i])
		if lr != i || lg != i || lb != i {
			t.Errorf("QuantizeRGB333(linear[%d]=%d) = (%d,%d,%d), want (%d,%d,%d)", i, linear[i], lr, lg, lb, i, i, i)
		}
		if yr != i || yg != i || yb != i {
			t.Errorf("QuantizeRGB333(ym7101[%d]=%d) = (%d,%d,%d), want (%d,%d,%d)", i, ym7101[i], yr, yg, yb, i, i, i)
		}
	}
}

func TestComparePNGsRGB333(t *testing.T) {
	dir := t.TempDir()
	imgA := image.NewRGBA(image.Rect(0, 0, 4, 4))
	imgB := image.NewRGBA(image.Rect(0, 0, 4, 4))

	// Fill imgA with linear RGB333 (1,3,6) -> (36,109,219) and imgB with YM7101 (52,116,206).
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			imgA.SetRGBA(x, y, color.RGBA{R: 36, G: 109, B: 219, A: 255})
			imgB.SetRGBA(x, y, color.RGBA{R: 52, G: 116, B: 206, A: 255})
		}
	}
	pathA := filepath.Join(dir, "frame_0001.png")
	pathB := filepath.Join(dir, "golden_match.png")
	if err := savePNG(pathA, imgA); err != nil {
		t.Fatal(err)
	}
	if err := savePNG(pathB, imgB); err != nil {
		t.Fatal(err)
	}

	diff, err := ComparePNGsRGB333(pathA, pathB)
	if err != nil {
		t.Fatalf("ComparePNGsRGB333 matching curves: %v", err)
	}
	if diff.DiffPixels != 0 || diff.DiffPct != 0 || diff.MaxChannelDelta != 0 {
		t.Fatalf("expected 0 diff across linear vs YM7101 curves, got %+v", diff)
	}

	// Mutate 2 of 16 pixels (12.5%) with a real RGB333 color jump (1->5 = delta 4).
	imgB.SetRGBA(0, 0, color.RGBA{R: 182, G: 109, B: 219, A: 255})
	imgB.SetRGBA(3, 3, color.RGBA{R: 36, G: 0, B: 219, A: 255})
	pathC := filepath.Join(dir, "golden_diff.png")
	if err := savePNG(pathC, imgB); err != nil {
		t.Fatal(err)
	}

	diff2, err := ComparePNGsRGB333(pathA, pathC)
	if err != nil {
		t.Fatalf("ComparePNGsRGB333 differing images: %v", err)
	}
	if diff2.DiffPixels != 2 || diff2.TotalPixels != 16 || diff2.DiffPct != 12.5 || diff2.MaxChannelDelta != 4 {
		t.Fatalf("unexpected diff2 metrics: %+v", diff2)
	}

	// Dimension mismatch fails fast.
	imgSmall := image.NewRGBA(image.Rect(0, 0, 2, 2))
	pathSmall := filepath.Join(dir, "small.png")
	if err := savePNG(pathSmall, imgSmall); err != nil {
		t.Fatal(err)
	}
	if _, err := ComparePNGsRGB333(pathA, pathSmall); err == nil {
		t.Fatal("expected dimension mismatch error, got nil")
	}
}

func TestCheckThresholds(t *testing.T) {
	dir := t.TempDir()
	shotDir := filepath.Join(dir, "shots")
	goldenDir := filepath.Join(dir, "golden")
	if err := os.MkdirAll(shotDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(goldenDir, 0o755); err != nil {
		t.Fatal(err)
	}

	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 73, G: 146, B: 219, A: 255})
		}
	}
	shotPath := filepath.Join(shotDir, "frame_0060.png")
	goldenPath := filepath.Join(goldenDir, "frame_0060.png")
	if err := savePNG(shotPath, img); err != nil {
		t.Fatal(err)
	}
	if err := savePNG(goldenPath, img); err != nil {
		t.Fatal(err)
	}

	rep := &Report{
		FramesRun:          120,
		NonBlackFrames:     100,
		UniqueColorsPeak:   24,
		UniqueFrames:       30,
		AudioRMS:           0.08,
		AudioPeak:          0.45,
		AudioActiveFrames:  110,
		AudioDropoutFrames: 2,
		Screenshots:        []string{shotPath},
	}

	// Passing case.
	diffs, err := CheckThresholds(rep, VerifyThresholds{
		MinNonBlack:        60,
		MinColors:          16,
		MinUniqueFrames:    10,
		MinAudioRMS:        0.05,
		MaxAudioDropouts:   2,
		CheckAudioDropouts: true,
		GoldenDir:          goldenDir,
		MaxDiffPct:         0.0,
	})
	if err != nil {
		t.Fatalf("CheckThresholds expected pass, got error: %v", err)
	}
	if len(diffs) != 1 || diffs[0].DiffPixels != 0 {
		t.Fatalf("unexpected golden diffs: %+v", diffs)
	}

	// Zero-dropout enforcement must fail when AudioDropoutFrames == 2.
	if _, err := CheckThresholds(rep, VerifyThresholds{
		CheckAudioDropouts: true,
		MaxAudioDropouts:   0,
	}); err == nil || !strings.Contains(err.Error(), "audio dropout frames") {
		t.Fatalf("expected audio dropout failure, got %v", err)
	}

	// Blank/frozen/silent ROM failure aggregation.
	blank := &Report{
		FramesRun:          60,
		NonBlackFrames:     0,
		UniqueColorsPeak:   1,
		UniqueFrames:       1,
		AudioRMS:           0,
		AudioDropoutFrames: 5,
	}
	_, err = CheckThresholds(blank, VerifyThresholds{
		MinNonBlack:        10,
		MinColors:          4,
		MinUniqueFrames:    2,
		MinAudioRMS:        0.01,
		MaxAudioDropouts:   0,
		CheckAudioDropouts: true,
		GoldenDir:          goldenDir,
	})
	if err == nil {
		t.Fatal("expected aggregated failure for blank/frozen/silent report")
	}
	for _, wantSub := range []string{
		"non-black frames",
		"peak unique colors",
		"unique frames",
		"audio RMS",
		"audio dropout frames",
		"golden-dir comparison requires",
	} {
		if !strings.Contains(err.Error(), wantSub) {
			t.Errorf("error missing %q: %v", wantSub, err)
		}
	}

	// Golden pixel mismatch exceeding MaxDiffPct fails fast.
	img.SetRGBA(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255}) // 1/16 = 6.25%
	if err := savePNG(goldenPath, img); err != nil {
		t.Fatal(err)
	}
	diffs, err = CheckThresholds(rep, VerifyThresholds{
		GoldenDir:  goldenDir,
		MaxDiffPct: 1.0,
	})
	if err == nil || !strings.Contains(err.Error(), "golden mismatch") {
		t.Fatalf("expected golden mismatch error, got %v", err)
	}
	if len(diffs) != 1 || diffs[0].DiffPixels != 1 {
		t.Fatalf("unexpected mismatch diffs: %+v", diffs)
	}
}

func TestParseFrameRange(t *testing.T) {
	t.Run("valid ranges", func(t *testing.T) {
		tests := []struct {
			spec string
			want FrameRange
		}{
			{spec: "", want: FrameRange{}},
			{spec: "   ", want: FrameRange{}},
			{spec: "1-1", want: FrameRange{Start: 1, End: 1}},
			{spec: "60-300", want: FrameRange{Start: 60, End: 300}},
			{spec: " 10 - 25 ", want: FrameRange{Start: 10, End: 25}},
		}
		for _, tc := range tests {
			got, err := ParseFrameRange(tc.spec)
			if err != nil {
				t.Fatalf("ParseFrameRange(%q) error: %v", tc.spec, err)
			}
			if got != tc.want {
				t.Fatalf("ParseFrameRange(%q) = %+v, want %+v", tc.spec, got, tc.want)
			}
		}
	})

	t.Run("invalid ranges", func(t *testing.T) {
		for _, spec := range []string{"60", "0-10", "-1-10", "300-60", "a-10", "1-b", "1-2-3"} {
			if _, err := ParseFrameRange(spec); err == nil {
				t.Errorf("ParseFrameRange(%q) = nil error, want error", spec)
			}
		}
	})
}

func TestComputeContinuity(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		got := ComputeContinuity(nil)
		if got.FirstNonBlackFrame != 0 || got.LongestFrozenStreak != 0 || got.LongestFrozenSpan != nil ||
			len(got.PostBootBlackSpans) != 0 || got.BriefBlackFlashes != 0 || len(got.AudioDropoutSpans) != 0 {
			t.Fatalf("ComputeContinuity(nil) = %+v, want zero report", got)
		}
	})

	t.Run("boot black ignored, flashes vs long black spans, frozen streak, audio dropouts", func(t *testing.T) {
		// Frames 1-2: boot black (ignored for post-boot black spans), 1 boot audio click (ignored)
		// Frame 3: first non-black (hash 10)
		// Frame 4: brief 1-frame black flash (hash 0)
		// Frames 5-8: frozen streak of 4 identical frames (hash 20), audio starts on frames 5-8 (4 consecutive active)
		// Frames 9-10: 2-frame audio dropout while video changes (hashes 21, 22)
		// Frames 11-14: 4-frame post-boot black span (NOT a brief flash since > 3) with active audio
		// Frame 15: non-black (hash 30), audio dropout 1 frame
		// Frames 16-17: 2-frame brief black flash (<= 3) at end of run
		frames := []FrameTelemetry{
			{Frame: 1, HasVideo: true, NonBlack: false, Hash: 1, AudioActive: true},
			{Frame: 2, HasVideo: true, NonBlack: false, Hash: 1, AudioActive: false},
			{Frame: 3, HasVideo: true, NonBlack: true, Hash: 10, AudioActive: false},
			{Frame: 4, HasVideo: true, NonBlack: false, Hash: 0, AudioActive: false},
			{Frame: 5, HasVideo: true, NonBlack: true, Hash: 20, AudioActive: true},
			{Frame: 6, HasVideo: true, NonBlack: true, Hash: 20, AudioActive: true},
			{Frame: 7, HasVideo: true, NonBlack: true, Hash: 20, AudioActive: true},
			{Frame: 8, HasVideo: true, NonBlack: true, Hash: 20, AudioActive: true},
			{Frame: 9, HasVideo: true, NonBlack: true, Hash: 21, AudioActive: false},
			{Frame: 10, HasVideo: true, NonBlack: true, Hash: 22, AudioActive: false},
			{Frame: 11, HasVideo: true, NonBlack: false, Hash: 0, AudioActive: true},
			{Frame: 12, HasVideo: true, NonBlack: false, Hash: 0, AudioActive: true},
			{Frame: 13, HasVideo: true, NonBlack: false, Hash: 0, AudioActive: true},
			{Frame: 14, HasVideo: true, NonBlack: false, Hash: 0, AudioActive: true},
			{Frame: 15, HasVideo: true, NonBlack: true, Hash: 30, AudioActive: false},
			{Frame: 16, HasVideo: true, NonBlack: false, Hash: 0, AudioActive: true},
			{Frame: 17, HasVideo: true, NonBlack: false, Hash: 0, AudioActive: true},
		}

		got := ComputeContinuity(frames)
		if got.FirstNonBlackFrame != 3 {
			t.Fatalf("FirstNonBlackFrame = %d, want 3", got.FirstNonBlackFrame)
		}

		wantBlack := []FrameSpan{
			{StartFrame: 4, EndFrame: 4, Length: 1},
			{StartFrame: 11, EndFrame: 14, Length: 4},
			{StartFrame: 16, EndFrame: 17, Length: 2},
		}
		if !slices.Equal(got.PostBootBlackSpans, wantBlack) {
			t.Fatalf("PostBootBlackSpans = %+v, want %+v", got.PostBootBlackSpans, wantBlack)
		}
		if got.BriefBlackFlashes != 2 {
			t.Fatalf("BriefBlackFlashes = %d, want 2", got.BriefBlackFlashes)
		}

		if got.LongestFrozenStreak != 4 || got.LongestFrozenSpan == nil ||
			*got.LongestFrozenSpan != (FrameSpan{StartFrame: 5, EndFrame: 8, Length: 4}) {
			t.Fatalf("LongestFrozen = %d (%+v), want 4 (5-8)", got.LongestFrozenStreak, got.LongestFrozenSpan)
		}

		wantDropouts := []FrameSpan{
			{StartFrame: 9, EndFrame: 10, Length: 2},
			{StartFrame: 15, EndFrame: 15, Length: 1},
		}
		if !slices.Equal(got.AudioDropoutSpans, wantDropouts) {
			t.Fatalf("AudioDropoutSpans = %+v, want %+v", got.AudioDropoutSpans, wantDropouts)
		}
	})

	t.Run("missing video flushes open black span and frozen streak", func(t *testing.T) {
		frames := []FrameTelemetry{
			{Frame: 1, HasVideo: true, NonBlack: true, Hash: 10},
			{Frame: 2, HasVideo: true, NonBlack: false, Hash: 0},
			{Frame: 3, HasVideo: true, NonBlack: false, Hash: 0},
			{Frame: 4, HasVideo: false, NonBlack: false, Hash: 0},
			{Frame: 5, HasVideo: true, NonBlack: false, Hash: 0},
			{Frame: 6, HasVideo: true, NonBlack: true, Hash: 10},
		}
		got := ComputeContinuity(frames)
		wantBlack := []FrameSpan{
			{StartFrame: 2, EndFrame: 3, Length: 2},
			{StartFrame: 5, EndFrame: 5, Length: 1},
		}
		if !slices.Equal(got.PostBootBlackSpans, wantBlack) {
			t.Fatalf("PostBootBlackSpans = %+v, want %+v", got.PostBootBlackSpans, wantBlack)
		}
		if got.BriefBlackFlashes != 2 {
			t.Fatalf("BriefBlackFlashes = %d, want 2", got.BriefBlackFlashes)
		}
		if got.LongestFrozenStreak != 2 || got.LongestFrozenSpan == nil ||
			*got.LongestFrozenSpan != (FrameSpan{StartFrame: 2, EndFrame: 3, Length: 2}) {
			t.Fatalf("LongestFrozen = %d (%+v), want 2 (2-3)", got.LongestFrozenStreak, got.LongestFrozenSpan)
		}
	})
}

func TestRunVideoValidation(t *testing.T) {
	dir := t.TempDir()
	romPath := filepath.Join(dir, "game.md")
	corePath := filepath.Join(dir, "dummy_core.dylib")
	for _, p := range []string{romPath, corePath} {
		if err := os.WriteFile(p, []byte("placeholder"), 0o644); err != nil {
			t.Fatalf("write %q: %v", p, err)
		}
	}

	t.Run("invalid video scale", func(t *testing.T) {
		for _, scale := range []int{-1, 5} {
			_, err := Run(Config{
				ContentPath: romPath,
				CorePath:    corePath,
				SystemDir:   dir,
				SaveDir:     dir,
				Frames:      10,
				VideoScale:  scale,
			})
			if err == nil || !strings.Contains(err.Error(), "video scale") {
				t.Fatalf("Run(scale=%d) err = %v, want video scale error", scale, err)
			}
		}
	})

	t.Run("invalid video range", func(t *testing.T) {
		for _, r := range []FrameRange{{Start: 5, End: 20}, {Start: 8, End: 4}} {
			_, err := Run(Config{
				ContentPath: romPath,
				CorePath:    corePath,
				SystemDir:   dir,
				SaveDir:     dir,
				Frames:      10,
				VideoRange:  r,
			})
			if err == nil || !strings.Contains(err.Error(), "video range") {
				t.Fatalf("Run(range=%+v) err = %v, want video range error", r, err)
			}
		}
	})

	t.Run("missing ffmpeg fails fast without creating output dir", func(t *testing.T) {
		t.Setenv("PATH", "")
		nestedOut := filepath.Join(dir, "missing_ffmpeg_out")
		_, err := Run(Config{
			ContentPath: romPath,
			CorePath:    corePath,
			SystemDir:   dir,
			SaveDir:     dir,
			Frames:      10,
			VideoPath:   filepath.Join(nestedOut, "out.mp4"),
		})
		if err == nil || !strings.Contains(err.Error(), "ffmpeg") {
			t.Fatalf("Run(missing ffmpeg) err = %v, want clear ffmpeg error", err)
		}
		if _, statErr := os.Stat(nestedOut); !os.IsNotExist(statErr) {
			t.Fatalf("expected Run to fail before creating output dir %q", nestedOut)
		}
	})

	t.Run("distinct video and slowmo paths without ffmpeg", func(t *testing.T) {
		t.Setenv("PATH", "")
		nestedOut := filepath.Join(dir, "same_path_out")
		same := filepath.Join(nestedOut, "same.mp4")
		_, err := Run(Config{
			ContentPath: romPath,
			CorePath:    corePath,
			SystemDir:   dir,
			SaveDir:     dir,
			Frames:      10,
			VideoPath:   same,
			SlowmoPath:  same,
		})
		if err == nil || !strings.Contains(err.Error(), "distinct") {
			t.Fatalf("Run(same video/slowmo) err = %v, want distinct path error", err)
		}
		if _, statErr := os.Stat(nestedOut); !os.IsNotExist(statErr) {
			t.Fatalf("expected Run to fail before creating output dir %q", nestedOut)
		}
	})

	t.Run("directory video and slowmo targets fail before ffmpeg", func(t *testing.T) {
		t.Setenv("PATH", "")
		existingDir := filepath.Join(dir, "existing_dir")
		if err := os.Mkdir(existingDir, 0o755); err != nil {
			t.Fatalf("mkdir %q: %v", existingDir, err)
		}
		if _, err := Run(Config{
			ContentPath: romPath,
			CorePath:    corePath,
			SystemDir:   dir,
			SaveDir:     dir,
			Frames:      10,
			VideoPath:   existingDir,
		}); err == nil || !strings.Contains(err.Error(), "is a directory") {
			t.Fatalf("Run(video=dir) err = %v, want directory error", err)
		}
		if _, err := Run(Config{
			ContentPath: romPath,
			CorePath:    corePath,
			SystemDir:   dir,
			SaveDir:     dir,
			Frames:      10,
			SlowmoPath:  existingDir,
		}); err == nil || !strings.Contains(err.Error(), "is a directory") {
			t.Fatalf("Run(slowmo=dir) err = %v, want directory error", err)
		}
	})

	t.Run("shot and capture bounds checked before ffmpeg and mkdir", func(t *testing.T) {
		t.Setenv("PATH", "")
		nestedOut := filepath.Join(dir, "bounds_out")
		if _, err := Run(Config{
			ContentPath: romPath,
			CorePath:    corePath,
			SystemDir:   dir,
			SaveDir:     dir,
			Frames:      10,
			ShotFrames:  []int{11},
			VideoPath:   filepath.Join(nestedOut, "out.mp4"),
		}); err == nil || !strings.Contains(err.Error(), "shot frame") {
			t.Fatalf("Run(out-of-range shot) err = %v, want shot frame error", err)
		}
		if _, err := Run(Config{
			ContentPath:   romPath,
			CorePath:      corePath,
			SystemDir:     dir,
			SaveDir:       dir,
			Frames:        10,
			CaptureFrames: []int{11},
			VideoPath:     filepath.Join(nestedOut, "out.mp4"),
		}); err == nil || !strings.Contains(err.Error(), "capture frame") {
			t.Fatalf("Run(out-of-range capture) err = %v, want capture frame error", err)
		}
		if _, statErr := os.Stat(nestedOut); !os.IsNotExist(statErr) {
			t.Fatalf("expected Run to fail before creating output dir %q", nestedOut)
		}
	})
}
