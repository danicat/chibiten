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

	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/rom"
)

func TestCLISegaCDCheckBuildAndDoctor(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	goMod := "module clisegacd\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `//go:build chibiten_md && chibiten_scd

package main

var ticks uint16

func main() {
	ticks++
}
`
	if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	cdDir := filepath.Join(tmp, "discfiles")
	if err := os.MkdirAll(cdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cdDir, "INTRO.TXT"), []byte("HELLO SEGA CD"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(tmp)

	track02Path := filepath.Join(tmp, "track02.wav")
	if err := os.WriteFile(track02Path, makeCLITestWAV(16), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. chibiten check -target segacd .
	var out, errBuf bytes.Buffer
	if code := run([]string{"check", "-target", "segacd", "."}, &out, &errBuf); code != 0 {
		t.Fatalf("check -target segacd failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "OK (.)") {
		t.Fatalf("unexpected check stdout: %s", out.String())
	}

	// 2. chibiten build -target segacd -region eu -cd-dir ... -cd-audio ... -o out.iso .
	outISO := filepath.Join(tmp, "game.iso")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{
		"build", "-target", "segacd", "-region", "eu",
		"-title", "CLI CD DEMO",
		"-cd-dir", cdDir,
		"-cd-audio", "track02.wav",
		"-o", outISO, ".",
	}, &out, &errBuf); code != 0 {
		t.Fatalf("build -target segacd failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "cue=") || !strings.Contains(out.String(), "wordram=") {
		t.Fatalf("unexpected build stdout: %s", out.String())
	}

	isoBytes, err := os.ReadFile(outISO)
	if err != nil {
		t.Fatalf("read built ISO: %v", err)
	}
	if got := strings.TrimSpace(string(isoBytes[0x1F0:0x200])); got != "E" {
		t.Fatalf("ISO region = %q, want E", got)
	}
	parsed, err := rom.ParseISO9660(isoBytes)
	if err != nil {
		t.Fatalf("ParseISO9660: %v", err)
	}
	gotIntro, err := parsed.ReadFile("INTRO.TXT")
	if err != nil || string(gotIntro) != "HELLO SEGA CD" {
		t.Fatalf("INTRO.TXT = %q err=%v", gotIntro, err)
	}

	cuePath := filepath.Join(tmp, "game.cue")
	cueBytes, err := os.ReadFile(cuePath)
	if err != nil {
		t.Fatalf("read built CUE: %v", err)
	}
	if !strings.Contains(string(cueBytes), `FILE "track02.bin" BINARY`) {
		t.Fatalf("CUE missing audio track:\n%s", string(cueBytes))
	}

	// 3. chibiten doctor reports Sega CD readiness.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"doctor"}, &out, &errBuf); code != 0 {
		t.Fatalf("doctor failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "Sega CD") {
		t.Fatalf("doctor output missing Sega CD line:\n%s", out.String())
	}
}

func TestDefaultOutputPathForTarget(t *testing.T) {
	if got := defaultOutputPathForTarget("./examples/demo", compiler.TargetMegaDrive); got != "demo.md" {
		t.Fatalf("megadrive output = %q, want demo.md", got)
	}
	if got := defaultOutputPathForTarget("./examples/demo", compiler.TargetSegaCD); got != "demo.iso" {
		t.Fatalf("segacd output = %q, want demo.iso", got)
	}
	if got := defaultOutputPathForTarget("./examples/demo", compiler.TargetZ80); got != "demo.z80" {
		t.Fatalf("z80 output = %q, want demo.z80", got)
	}
}

func TestBiosSubcommand(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "chibiten_cd_bios.bin")
	var out, errBuf bytes.Buffer
	if code := run([]string{"bios", "-o", outPath}, &out, &errBuf); code != 0 {
		t.Fatalf("chibiten bios failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "131072 bytes") {
		t.Fatalf("unexpected bios stdout: %s", out.String())
	}
	biosBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read generated BIOS: %v", err)
	}
	if len(biosBytes) != rom.SegaCDBIOSExpectedSize {
		t.Fatalf("BIOS len = %d, want %d", len(biosBytes), rom.SegaCDBIOSExpectedSize)
	}
	if got := string(biosBytes[0x100:0x110]); got != "SEGA MEGA DRIVE " {
		t.Fatalf("BIOS console header = %q, want %q", got, "SEGA MEGA DRIVE ")
	}
}

func TestCLISegaCDManifestAndWRAMLayout(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	goMod := "module climanifest\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `//go:build chibiten_md && chibiten_scd

package main

var counter uint16

func main() {
	counter++
}
`
	if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := `title = "MANIFEST CD"
target = "segacd"
region = "jp"

[segacd]
layout = "wram"
`
	if err := os.WriteFile(filepath.Join(tmp, compiler.ManifestFileName), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Chdir(tmp)

	track02Path := filepath.Join(tmp, "track02.wav")
	if err := os.WriteFile(track02Path, makeCLITestWAV(16), 0o644); err != nil {
		t.Fatal(err)
	}

	outISO := filepath.Join(tmp, "manifest.iso")
	var out, errBuf bytes.Buffer
	if code := run([]string{"build", "-o", outISO, "."}, &out, &errBuf); code != 0 {
		t.Fatalf("build with chibiten.toml failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "(segacd/wram)") {
		t.Fatalf("expected (segacd/wram) in stdout, got: %s", out.String())
	}
	isoBytes, err := os.ReadFile(outISO)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(isoBytes[0x1F0:0x200])); got != "J" {
		t.Fatalf("ISO region from manifest = %q, want J", got)
	}
}

func makeCLITestWAV(frames int) []byte {
	dataSize := uint32(frames * 4)
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	buf[4] = byte(36 + dataSize)
	buf[5] = byte((36 + dataSize) >> 8)
	buf[6] = byte((36 + dataSize) >> 16)
	buf[7] = byte((36 + dataSize) >> 24)
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	buf[16] = 16
	buf[20] = 1 // PCM
	buf[22] = 2 // stereo
	// 44100 = 0x0000AC44
	buf[24], buf[25] = 0x44, 0xAC
	// byteRate = 176400 = 0x0002B110
	buf[28], buf[29], buf[30] = 0x10, 0xB1, 0x02
	buf[32] = 4  // blockAlign
	buf[34] = 16 // bitsPerSample
	copy(buf[36:40], "data")
	buf[40] = byte(dataSize)
	buf[41] = byte(dataSize >> 8)
	buf[42] = byte(dataSize >> 16)
	buf[43] = byte(dataSize >> 24)
	return buf
}
