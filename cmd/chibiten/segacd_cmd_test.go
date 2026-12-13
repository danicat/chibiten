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

func TestCLISegaCDDualCPUCheckProfileAndBuild(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	goMod := "module clidualcd\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	files := map[string]string{
		"go.mod": goMod,
		compiler.ManifestFileName: `title = "CLI DUAL CD"
target = "segacd"
region = "us"

[segacd]
mode = "dual-cpu"
word_ram = "1m"
main_package = "./view"
sub_package = "./sim"
data_dir = "data"
`,
		"data/BOOT.PAK": "BOOTDATA",
		"shared/frame.go": `package shared

type FrameState struct {
	Tick    uint16
	PlayerX int16
	PlayerY int16
	Buttons uint16
	Score   uint32
}
`,
		"view/main.go": `//go:build chibiten_md && chibiten_scd && chibiten_scd_dual_main

package main

import (
	"clidualcd/shared"
	"github.com/danicat/chibiten/segacd"
)

type viewApp struct{ lastTick uint16 }

func (v *viewApp) Init(ctx *segacd.MainContext) error {
	ctx.Screen.SetBackdrop(0, 0)
	return nil
}

func (v *viewApp) Draw(ctx *segacd.MainContext, f *shared.FrameState) {
	v.lastTick = f.Tick
	ctx.Screen.SetScroll(0, f.PlayerX, f.PlayerY)
}

var app viewApp

func main() {
	_ = segacd.RunMain(&app, segacd.Config{
		Mode: segacd.Mode1M,
		Plan: segacd.MemoryPlan{TileStageBytes: 2048},
	})
}
`,
		"sim/main.go": `//go:build chibiten_scd_sub && chibiten_scd_dual_sub

package main

import (
	"clidualcd/shared"
	"github.com/danicat/chibiten/segacd"
)

type simApp struct{ tick uint16 }

func (s *simApp) Init(ctx *segacd.SubContext) error {
	_, _ = ctx.PRGCacheRange()
	return nil
}

func (s *simApp) Update(ctx *segacd.SubContext, in segacd.InputSnapshot, out *shared.FrameState) error {
	s.tick++
	out.Tick = s.tick
	out.Buttons = uint16(in.Pad0)
	out.Score = uint32(s.tick)
	return nil
}

var app simApp

func main() {
	_ = segacd.RunSub(&app, segacd.Config{
		Mode: segacd.Mode1M,
		Plan: segacd.MemoryPlan{TileStageBytes: 2048},
	})
}
`,
	}
	for rel, content := range files {
		full := filepath.Join(tmp, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Chdir(tmp)

	// 1. chibiten check -target segacd -profile .
	var out, errBuf bytes.Buffer
	if code := run([]string{"check", "-target", "segacd", "-profile", "."}, &out, &errBuf); code != 0 {
		t.Fatalf("check -target segacd -profile failed (%d): stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}
	profOut := out.String()
	for _, want := range []string{
		"OK (segacd/dual-cpu, word_ram=1m):",
		"Main-68K WRAM Profile (MAIN.BIN):",
		".text=",
		".rodata=",
		".data=",
		".bss=",
		"stack~=",
		"headroom=",
		"Sub-68K PRG-RAM Profile (SUB.BIN):",
		"cache headroom=",
		"Cross-CPU FrameState:",
		"(12 B)",
	} {
		if !strings.Contains(profOut, want) {
			t.Fatalf("dual-cpu check -profile output missing %q:\n%s", want, profOut)
		}
	}

	// 2. chibiten build -o dual.iso . (uses chibiten.toml defaults: dual-cpu / 1m)
	outISO := filepath.Join(tmp, "dual.iso")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"build", "-o", outISO, "."}, &out, &errBuf); code != 0 {
		t.Fatalf("dual-cpu build failed (%d): %s", code, errBuf.String())
	}
	buildOut := out.String()
	for _, want := range []string{
		"(segacd/dual-cpu/1m)",
		"main WRAM=",
		"sub PRG-RAM=",
		"cache_headroom=",
	} {
		if !strings.Contains(buildOut, want) {
			t.Fatalf("dual-cpu build output missing %q:\n%s", want, buildOut)
		}
	}
	isoBytes, err := os.ReadFile(outISO)
	if err != nil {
		t.Fatalf("read built dual ISO: %v", err)
	}
	parsed, err := rom.ParseISO9660(isoBytes)
	if err != nil {
		t.Fatalf("ParseISO9660: %v", err)
	}
	if _, err := parsed.ReadFile("MAIN.BIN"); err != nil {
		t.Fatalf("dual ISO missing MAIN.BIN: %v", err)
	}
	if _, err := parsed.ReadFile("SUB.BIN"); err != nil {
		t.Fatalf("dual ISO missing SUB.BIN: %v", err)
	}
	if gotBoot, err := parsed.ReadFile("BOOT.PAK"); err != nil || string(gotBoot) != "BOOTDATA" {
		t.Fatalf("dual ISO BOOT.PAK = %q err=%v", gotBoot, err)
	}

	// 3. CLI flag override: -cd-word-ram 2m overrides manifest word_ram = "1m".
	outISO2M := filepath.Join(tmp, "dual2m.iso")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"build", "-cd-word-ram", "2m", "-o", outISO2M, "."}, &out, &errBuf); code != 0 {
		t.Fatalf("dual-cpu build -cd-word-ram 2m failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "(segacd/dual-cpu/2m)") {
		t.Fatalf("expected (segacd/dual-cpu/2m) in stdout, got: %s", out.String())
	}

	// 4. Parent-directory invocation: chibiten check/build on a subdirectory containing chibiten.toml.
	parentDir := filepath.Dir(tmp)
	relProj := "./" + filepath.Base(tmp)
	t.Chdir(parentDir)
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"check", "-target", "segacd", "-profile", relProj}, &out, &errBuf); code != 0 {
		t.Fatalf("parent-dir check -target segacd -profile failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "Main-68K WRAM Profile (MAIN.BIN):") || !strings.Contains(out.String(), "Sub-68K PRG-RAM Profile (SUB.BIN):") {
		t.Fatalf("parent-dir check -profile missing dual profiles:\n%s", out.String())
	}
	outISOParent := filepath.Join(t.TempDir(), "parent_dual.iso")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"build", "-o", outISOParent, relProj}, &out, &errBuf); code != 0 {
		t.Fatalf("parent-dir dual-cpu build failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "(segacd/dual-cpu/1m)") {
		t.Fatalf("parent-dir build stdout unexpected: %s", out.String())
	}

	// 5. Invalid FrameState fails chibiten check -target segacd fast.
	t.Chdir(tmp)
	badFrame := `package shared

type FrameState struct {
	Tick uint16
	Ptr  *int
}
`
	if err := os.WriteFile(filepath.Join(tmp, "shared", "frame.go"), []byte(badFrame), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"check", "-target", "segacd", "."}, &out, &errBuf); code == 0 {
		t.Fatalf("expected check to fail on invalid FrameState pointer field, stdout=%s", out.String())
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
