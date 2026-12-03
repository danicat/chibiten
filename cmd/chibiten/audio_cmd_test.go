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
	demoPath := filepath.Join("..", "..", "examples", "music", "stage1_rooftop.cmml")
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
