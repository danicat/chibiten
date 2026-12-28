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

	"github.com/danicat/chibiten/internal/bake/discpack"
)

func TestBakeDiscPackCLI(t *testing.T) {
	dir := t.TempDir()

	// Create one minimal synthetic sprite + Red Book WAV CD-DA manifest.
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 0xDB, G: 0x92, B: 0x49, A: 255})
		}
	}
	f, err := os.Create(filepath.Join(dir, "actor.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	sprSpec, _ := json.Marshal(map[string]any{
		"schema":    discpack.SchemaSpriteV1,
		"name":      "ACTOR",
		"pack_name": "ACTOR.CPK",
		"image":     "actor.png",
		"frame_w":   16,
		"frame_h":   16,
	})
	if err := os.WriteFile(filepath.Join(dir, "actor.sprite.json"), sprSpec, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bgm02.wav"), makeCLITestWAV(32), 0o644); err != nil {
		t.Fatal(err)
	}
	cddaSpec, _ := json.Marshal(map[string]any{
		"schema": discpack.SchemaCDDAV1,
		"tracks": []map[string]any{{"track": 2, "id": "bgm02", "wav": "bgm02.wav"}},
	})
	if err := os.WriteFile(filepath.Join(dir, "cdda.json"), cddaSpec, 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Canonical subcommand: chibiten bake discpack -o <outDir> <dir>
	out1 := filepath.Join(t.TempDir(), "out1")
	var stdout, stderr bytes.Buffer
	code := run([]string{"bake", "discpack", "-o", out1, dir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("chibiten bake discpack failed (code=%d): stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "ACTOR.CPK") || !strings.Contains(stdout.String(), "cdda_manifest.json") {
		t.Fatalf("unexpected bake discpack stdout:\n%s", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(out1, "ACTOR.CPK")); err != nil {
		t.Fatalf("expected ACTOR.CPK output: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out1, "cdda_manifest.json")); err != nil {
		t.Fatalf("expected cdda_manifest.json output: %v", err)
	}

	// 2. Missing -o fails fast.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"bake", "discpack", dir}, &stdout, &stderr); code == 0 {
		t.Fatal("expected error when -o is omitted in discpack mode")
	}

	// 3. Removed legacy flags (-target, -mode) are rejected on legacy chibiten bake.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"bake", "-mode", "discpack", "-o", out1, dir}, &stdout, &stderr); code == 0 {
		t.Fatal("expected legacy chibiten bake to reject removed -mode flag")
	}
}
