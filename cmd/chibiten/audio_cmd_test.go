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
)

func TestAudioCLISubcommands(t *testing.T) {
	demoPath := filepath.Join("..", "..", "internal", "cmml", "testdata", "csb_bench.cmml")
	if _, err := os.Stat(demoPath); err != nil {
		t.Fatalf("missing demo cmml %s: %v", demoPath, err)
	}

	// 1. chibiten audio presets
	var out, errBuf bytes.Buffer
	if code := run([]string{"audio", "presets"}, &out, &errBuf); code != 0 {
		t.Fatalf("audio presets failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "ym2612_slap_bass") || !strings.Contains(out.String(), "psg_arp") {
		t.Fatalf("unexpected presets output:\n%s", out.String())
	}

	// 2. chibiten audio check
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"audio", "check", demoPath}, &out, &errBuf); code != 0 {
		t.Fatalf("audio check failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "OK (") {
		t.Fatalf("unexpected check output: %s", out.String())
	}

	// 3. chibiten audio bake
	tmpDir := t.TempDir()
	csbOut := filepath.Join(tmpDir, "stage1.csb")
	goOut := filepath.Join(tmpDir, "audio_ids_gen.go")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"audio", "bake", "-o", csbOut, "-go", goOut, "-pkg", "demo", demoPath}, &out, &errBuf); code != 0 {
		t.Fatalf("audio bake failed (%d): %s", code, errBuf.String())
	}
	rawCSB, err := os.ReadFile(csbOut)
	if err != nil || len(rawCSB) < 64 || string(rawCSB[:4]) != "CSB1" {
		t.Fatalf("invalid baked CSB file: err=%v len=%d", err, len(rawCSB))
	}
	goSrc, err := os.ReadFile(goOut)
	if err != nil || !strings.Contains(string(goSrc), "package demo") || !strings.Contains(string(goSrc), "SFXSlash") {
		t.Fatalf("invalid generated Go IDs: err=%v\n%s", err, string(goSrc))
	}

	// 4. chibiten audio wav (song + SFX)
	wavOut := filepath.Join(tmpDir, "stage1.wav")
	sfxOut := filepath.Join(tmpDir, "slash.wav")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"audio", "wav", "-o", wavOut, "-loops", "1", demoPath}, &out, &errBuf); code != 0 {
		t.Fatalf("audio wav song failed (%d): %s", code, errBuf.String())
	}
	if fi, err := os.Stat(wavOut); err != nil || fi.Size() < 100000 {
		t.Fatalf("unexpected song WAV output: err=%v fi=%v", err, fi)
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"audio", "wav", "-o", sfxOut, "-sfx", "slash", demoPath}, &out, &errBuf); code != 0 {
		t.Fatalf("audio wav sfx failed (%d): %s", code, errBuf.String())
	}
	if fi, err := os.Stat(sfxOut); err != nil || fi.Size() < 4000 {
		t.Fatalf("unexpected sfx WAV output: err=%v fi=%v", err, fi)
	}
}

func TestAudioWAVRejectsUnsafeDerivedNames(t *testing.T) {
	demoPath := filepath.Join("..", "..", "internal", "cmml", "testdata", "csb_bench.cmml")
	demoBytes, err := os.ReadFile(demoPath)
	if err != nil {
		t.Fatalf("read demo cmml: %v", err)
	}
	tmpDir := t.TempDir()
	localCMML := filepath.Join(tmpDir, "stage1.cmml")
	extraSFX := "\nsfx \"foo..bar\" {\n  prio = 5\n  psg laser_psg: 180Hz->640Hz:130ms @curve=exp @ff\n}\n"
	if err := os.WriteFile(localCMML, append(demoBytes, []byte(extraSFX)...), 0o644); err != nil {
		t.Fatalf("write temp cmml: %v", err)
	}

	unsafeCases := []struct {
		flagName string
		value    string
	}{
		{flagName: "-sfx", value: "../escape"},
		{flagName: "-sfx", value: "sub/dir"},
		{flagName: "-sfx", value: `sub\dir`},
		{flagName: "-sfx", value: "bad\x00name"},
		{flagName: "-song", value: "../escape"},
		{flagName: "-song", value: "dir/song"},
		{flagName: "-song", value: `dir\song`},
		{flagName: "-song", value: "song\x00name"},
	}

	for _, tc := range unsafeCases {
		var out, errBuf bytes.Buffer
		code := run([]string{"audio", "wav", tc.flagName, tc.value, localCMML}, &out, &errBuf)
		if code == 0 {
			t.Errorf("expected audio wav %s %q without -o to fail fast", tc.flagName, tc.value)
		}
		if !strings.Contains(errBuf.String(), "-o <path>") {
			t.Errorf("expected stderr to recommend -o <path> for %s %q, got: %q", tc.flagName, tc.value, errBuf.String())
		}
	}

	// Harmless cue names containing ".." (without path separators or NUL) are allowed.
	for _, safeName := range []string{"slash", "foo..bar"} {
		var out, errBuf bytes.Buffer
		if code := run([]string{"audio", "wav", "-sfx", safeName, localCMML}, &out, &errBuf); code != 0 {
			t.Fatalf("expected safe derived -sfx name %q to succeed (%d): %s", safeName, code, errBuf.String())
		}
		derivedPath := filepath.Join(tmpDir, "stage1_"+safeName+".wav")
		if fi, err := os.Stat(derivedPath); err != nil || fi.Size() < 4000 {
			t.Fatalf("expected derived WAV %s, got err=%v fi=%v", derivedPath, err, fi)
		}
	}
}

func writeMinimalTestCMML(t *testing.T, path string) {
	t.Helper()
	const src = `song "theme" {
  tempo = 180
  time  = 4/4
}

inst psg lead {
  preset = psg_arp
}

inst psg laser_psg {
  preset = psg_laser
}

pattern p1 = C5:4 E5:4 G5:4 C6:4 |

arrange {
  section main (1 bars) {
    psg1 lead: p1
  }
}

sfx "foo..bar" {
  prio = 5
  psg laser_psg: 180Hz->640Hz:130ms @curve=exp @ff
}
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write test cmml %s: %v", path, err)
	}
}

func assertValidWAV(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read derived WAV %s: %v", path, err)
	}
	if len(data) <= 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		t.Fatalf("invalid RIFF/WAVE file at %s (len=%d)", path, len(data))
	}
}

func TestAudioWAVDerivedDefaultPaths(t *testing.T) {
	t.Run("default_no_flags", func(t *testing.T) {
		tmpDir := t.TempDir()
		inPath := filepath.Join(tmpDir, "track.cmml")
		writeMinimalTestCMML(t, inPath)

		var out, errBuf bytes.Buffer
		if code := run([]string{"audio", "wav", inPath}, &out, &errBuf); code != 0 {
			t.Fatalf("audio wav default failed (%d): %s", code, errBuf.String())
		}
		assertValidWAV(t, filepath.Join(tmpDir, "track.wav"))
	})

	t.Run("sfx_derived_path", func(t *testing.T) {
		tmpDir := t.TempDir()
		inPath := filepath.Join(tmpDir, "track.cmml")
		writeMinimalTestCMML(t, inPath)

		var out, errBuf bytes.Buffer
		if code := run([]string{"audio", "wav", "-sfx", "foo..bar", inPath}, &out, &errBuf); code != 0 {
			t.Fatalf("audio wav -sfx failed (%d): %s", code, errBuf.String())
		}
		assertValidWAV(t, filepath.Join(tmpDir, "track_foo..bar.wav"))
	})

	t.Run("song_derived_path", func(t *testing.T) {
		tmpDir := t.TempDir()
		inPath := filepath.Join(tmpDir, "track.cmml")
		writeMinimalTestCMML(t, inPath)

		var out, errBuf bytes.Buffer
		if code := run([]string{"audio", "wav", "-song", "theme", inPath}, &out, &errBuf); code != 0 {
			t.Fatalf("audio wav -song failed (%d): %s", code, errBuf.String())
		}
		assertValidWAV(t, filepath.Join(tmpDir, "track_theme.wav"))
	})

	t.Run("song_not_found_fails", func(t *testing.T) {
		tmpDir := t.TempDir()
		inPath := filepath.Join(tmpDir, "track.cmml")
		writeMinimalTestCMML(t, inPath)

		var out, errBuf bytes.Buffer
		if code := run([]string{"audio", "wav", "-song", "missing", inPath}, &out, &errBuf); code == 0 {
			t.Fatalf("expected non-zero exit for missing song, stdout=%s", out.String())
		}
		if _, err := os.Stat(filepath.Join(tmpDir, "track_missing.wav")); !os.IsNotExist(err) {
			t.Fatalf("expected no WAV file for missing song, stat err=%v", err)
		}
	})

	t.Run("sfx_overrides_song_selection", func(t *testing.T) {
		tmpDir := t.TempDir()
		inPath := filepath.Join(tmpDir, "track.cmml")
		writeMinimalTestCMML(t, inPath)

		var out, errBuf bytes.Buffer
		if code := run([]string{"audio", "wav", "-song", "missing", "-sfx", "foo..bar", inPath}, &out, &errBuf); code != 0 {
			t.Fatalf("expected -sfx to bypass -song lookup (%d): %s", code, errBuf.String())
		}
		assertValidWAV(t, filepath.Join(tmpDir, "track_foo..bar.wav"))
	})
}

func TestAudioCheckAndBakeMissingArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "check_missing_args", args: []string{"audio", "check"}},
		{name: "bake_missing_args", args: []string{"audio", "bake"}},
		{name: "wav_missing_args", args: []string{"audio", "wav"}},
		{name: "wav_extra_args", args: []string{"audio", "wav", "a.cmml", "b.cmml"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			if code := run(tc.args, &out, &errBuf); code != 1 {
				t.Fatalf("run(%v) = %d, want 1 (stdout=%q stderr=%q)", tc.args, code, out.String(), errBuf.String())
			}
		})
	}
}

func TestAudioBakeNestedOutputDirs(t *testing.T) {
	tmpDir := t.TempDir()
	inPath := filepath.Join(tmpDir, "track.cmml")
	writeMinimalTestCMML(t, inPath)

	csbOut := filepath.Join(tmpDir, "sub", "dir", "bank.csb")
	goOut := filepath.Join(tmpDir, "gen", "sub", "ids.go")

	var out, errBuf bytes.Buffer
	if code := run([]string{"audio", "bake", "-o", csbOut, "-go", goOut, "-pkg", "soundfx", inPath}, &out, &errBuf); code != 0 {
		t.Fatalf("audio bake nested dirs failed (%d): %s", code, errBuf.String())
	}

	rawCSB, err := os.ReadFile(csbOut)
	if err != nil || len(rawCSB) < 64 || string(rawCSB[:4]) != "CSB1" {
		t.Fatalf("invalid baked CSB at %s: err=%v len=%d", csbOut, err, len(rawCSB))
	}
	goSrc, err := os.ReadFile(goOut)
	if err != nil || !strings.Contains(string(goSrc), "package soundfx") || !strings.Contains(string(goSrc), "BGMTheme") || !strings.Contains(string(goSrc), "SFXFooBar") {
		t.Fatalf("invalid generated Go IDs at %s: err=%v\n%s", goOut, err, string(goSrc))
	}

	// Omitting -o defaults to <input>.csb alongside the source file.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"audio", "bake", inPath}, &out, &errBuf); code != 0 {
		t.Fatalf("audio bake default path failed (%d): %s", code, errBuf.String())
	}
	defaultCSB := filepath.Join(tmpDir, "track.csb")
	rawDefault, err := os.ReadFile(defaultCSB)
	if err != nil || len(rawDefault) < 64 || string(rawDefault[:4]) != "CSB1" {
		t.Fatalf("invalid default baked CSB at %s: err=%v len=%d", defaultCSB, err, len(rawDefault))
	}
}
