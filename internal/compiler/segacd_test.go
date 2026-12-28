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

package compiler

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/rom"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func writeTestModule(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	goMod := "module compilertest\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	for name, src := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func TestBuildSegaCDEndToEndISOAndCUE(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `//go:build chibiten_md && chibiten_scd

package main

var counter uint16 = 42

func main() {
	counter++
}
`,
	})

	dataDir := filepath.Join(dir, "cddata")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "STAGE1.DAT"), []byte("STAGE1_ASSETS"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "PAL.BIN"), []byte{0x0E, 0xEE, 0x00, 0x0E}, 0o644); err != nil {
		t.Fatal(err)
	}

	audioDir := t.TempDir()
	bgm01Path := filepath.Join(audioDir, "bgm01.wav")
	bgm02Path := filepath.Join(audioDir, "bgm02.bin")
	if err := os.WriteFile(bgm01Path, makeTestPCM16StereoWAV(16), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bgm02Path, make([]byte, 2352), 0o644); err != nil {
		t.Fatal(err)
	}

	outISO := filepath.Join(t.TempDir(), "demo.iso")
	res, err := BuildToFile(BuildConfig{
		Target:            TargetSegaCD,
		Dir:               dir,
		Title:             "CHIBI CD TEST",
		SegaCDRegion:      "us",
		SegaCDDataDir:     dataDir,
		SegaCDAudioTracks: []string{bgm01Path, bgm02Path},
	}, outISO, ".")
	if err != nil {
		t.Fatalf("BuildToFile(TargetSegaCD) failed: %v", err)
	}

	if res.Target != TargetSegaCD {
		t.Fatalf("Target = %q, want %q", res.Target, TargetSegaCD)
	}
	if res.MainBinSize == 0 || res.WordRAMUsed != res.MainBinSize {
		t.Fatalf("unexpected MainBinSize=%d WordRAMUsed=%d", res.MainBinSize, res.WordRAMUsed)
	}
	if res.CUEPath != strings.TrimSuffix(outISO, ".iso")+".cue" {
		t.Fatalf("CUEPath = %q", res.CUEPath)
	}

	isoBytes, err := os.ReadFile(outISO)
	if err != nil {
		t.Fatalf("read ISO: %v", err)
	}
	if string(isoBytes[0x00:0x10]) != rom.SegaCDHeaderMagic {
		t.Fatalf("ISO missing SEGADISCSYSTEM magic: %q", string(isoBytes[0x00:0x10]))
	}

	parsed, err := rom.ParseISO9660(isoBytes)
	if err != nil {
		t.Fatalf("ParseISO9660 failed: %v", err)
	}
	gotMain, err := parsed.ReadFile("MAIN.BIN")
	if err != nil {
		t.Fatalf("ReadFile(MAIN.BIN): %v", err)
	}
	if len(gotMain) != res.MainBinSize {
		t.Fatalf("MAIN.BIN len = %d, want %d", len(gotMain), res.MainBinSize)
	}
	gotStage, err := parsed.ReadFile("STAGE1.DAT")
	if err != nil {
		t.Fatalf("ReadFile(STAGE1.DAT): %v", err)
	}
	if string(gotStage) != "STAGE1_ASSETS" {
		t.Fatalf("STAGE1.DAT = %q, want STAGE1_ASSETS", gotStage)
	}
	gotPal, err := parsed.ReadFile("PAL.BIN")
	if err != nil {
		t.Fatalf("ReadFile(PAL.BIN): %v", err)
	}
	if !bytes.Equal(gotPal, []byte{0x0E, 0xEE, 0x00, 0x0E}) {
		t.Fatalf("PAL.BIN mismatch: % X", gotPal)
	}

	cueBytes, err := os.ReadFile(res.CUEPath)
	if err != nil {
		t.Fatalf("read CUE: %v", err)
	}
	cueStr := string(cueBytes)
	for _, want := range []string{
		`FILE "demo.iso" BINARY`,
		"TRACK 01 MODE1/2048",
		`FILE "bgm01.bin" BINARY`,
		"TRACK 02 AUDIO",
		"PREGAP 00:02:00",
		`FILE "bgm02.bin" BINARY`,
		"TRACK 03 AUDIO",
	} {
		if !strings.Contains(cueStr, want) {
			t.Fatalf("CUE missing %q:\n%s", want, cueStr)
		}
	}
}

func TestBuildSegaCDWithCustomSubCPUPackage(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `//go:build chibiten_md && chibiten_scd

package main

func main() {}
`,
		"sub/main.go": `//go:build chibiten_scd_sub

package main

var subState uint16 = 0x1234

func main() {
	subState++
}
`,
	})

	res, err := Build(BuildConfig{
		Target:           "mcd",
		Dir:              dir,
		Title:            "CUSTOM SUB",
		SegaCDSubPackage: "./sub",
	}, ".")
	if err != nil {
		t.Fatalf("Build with custom SegaCDSubPackage failed: %v", err)
	}

	spOff := binary.BigEndian.Uint32(res.ROM[0x40:0x44])
	spSize := binary.BigEndian.Uint32(res.ROM[0x44:0x48])
	if spOff == 0 || spSize == 0 {
		t.Fatalf("invalid SP bounds off=0x%X size=0x%X", spOff, spSize)
	}
	spSlice := res.ROM[spOff : spOff+spSize]
	if got := string(spSlice[:12]); got != "MAIN       \x00" {
		t.Fatalf("custom SP module header = %q", got)
	}
	if !bytes.Contains(spSlice, []byte{0x12, 0x34}) {
		t.Fatalf("custom SP missing initialized .data value 0x1234")
	}
}

func TestCheckSegaCDTarget(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `//go:build chibiten_md && chibiten_scd

package main

var buf [128]byte

func main() {
	buf[0] = 1
}
`,
	})

	res, err := Check(CheckConfig{Target: TargetSegaCD, Dir: dir}, ".")
	if err != nil {
		t.Fatalf("Check(TargetSegaCD) failed: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("unexpected diagnostics: %v", res.Diagnostics)
	}
}

func TestBuildSegaCDSubCPUImportsHWMCD(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `//go:build chibiten_md && chibiten_scd

package main

func main() {}
`,
		"sub/main.go": `//go:build chibiten_scd_sub

package main

import "github.com/danicat/chibiten/hw/mcd"

func main() {
	_ = mcd.SubSetLEDs(true, false)
	if mcd.SubHasWordRAM() {
		_ = mcd.SubReturnWordRAM()
	}
}
`,
	})

	res, err := Build(BuildConfig{
		Target:           TargetSegaCD,
		Dir:              dir,
		Title:            "SUB HWMCD",
		SegaCDSubPackage: "./sub",
	}, ".")
	if err != nil {
		t.Fatalf("Build with Sub-CPU package importing hw/mcd failed: %v", err)
	}

	spOff := binary.BigEndian.Uint32(res.ROM[0x40:0x44])
	spSize := binary.BigEndian.Uint32(res.ROM[0x44:0x48])
	if spOff == 0 || spSize == 0 {
		t.Fatalf("invalid SP bounds off=0x%X size=0x%X", spOff, spSize)
	}
	spSlice := res.ROM[spOff : spOff+spSize]
	if got := string(spSlice[:12]); got != "MAIN       \x00" {
		t.Fatalf("custom SP module header = %q", got)
	}
}

func TestBuildSegaCDSubCPULargeBSS(t *testing.T) {
	root := repoRoot(t)
	const bssBytes = 200 * 1024 // > 128 KB (would overflow uint16 word count)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `//go:build chibiten_md && chibiten_scd

package main

func main() {}
`,
		"sub/main.go": `//go:build chibiten_scd_sub

package main

var bigBSS [200 * 1024]byte

func main() {
	bigBSS[0] = 1
	bigBSS[len(bigBSS)-1] = 2
}
`,
	})

	sp, err := buildSegaCDSubProgram(dir, "./sub", true)
	if err != nil {
		t.Fatalf("buildSegaCDSubProgram with 200 KB .bss failed: %v", err)
	}

	// Verify SP_MAIN stub uses 32-bit MOVE.L #count, D0 + CLR.W (A1)+ / SUBQ.L #1, D0 / BNE.S -6.
	_, _, _, bssCountOff, err := emitSubCPUHeaderStub(true)
	if err != nil {
		t.Fatalf("emitSubCPUHeaderStub(true): %v", err)
	}
	gotCount := binary.BigEndian.Uint32(sp[bssCountOff : bssCountOff+4])
	wantMinWords := uint32(bssBytes / 2)
	if gotCount < wantMinWords {
		t.Fatalf("BSS word count = 0x%X (%d), want >= 0x%X (%d)", gotCount, gotCount, wantMinWords, wantMinWords)
	}
	wantLoop := []byte{0x42, 0x59, 0x53, 0x80, 0x66, 0xFA}
	gotLoop := sp[bssCountOff+4 : bssCountOff+4+len(wantLoop)]
	if !bytes.Equal(gotLoop, wantLoop) {
		t.Fatalf("BSS zeroing loop bytes = % X, want % X", gotLoop, wantLoop)
	}
}

func TestBuildSegaCDWRAMLayoutAndArenaMakeString(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `//go:build chibiten_console && chibiten_target_scd && chibiten_cpu_m68k

package main

import (
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/hw/mcd"
)

var arena disc.Arena
var lastLen int

func main() {
	_ = mcd.SetWordRAM1M()
	_, _ = mcd.SwapWordRAM1M()
	s, err := arena.Load("LEVEL1.DAT")
	if err == nil {
		lastLen = len(s)
	}
	arena.Reset()
}
`,
	})

	res, err := Build(BuildConfig{
		Target:       TargetSegaCD,
		Dir:          dir,
		Title:        "WRAM 1M TEST",
		SegaCDLayout: SegaCDLayoutWRAM,
	}, ".")
	if err != nil {
		t.Fatalf("Build(wram layout) failed: %v", err)
	}
	if res.SegaCDLayout != SegaCDLayoutWRAM {
		t.Fatalf("SegaCDLayout = %q, want %q", res.SegaCDLayout, SegaCDLayoutWRAM)
	}
	if res.WordRAMUsed != 0 {
		t.Fatalf("WordRAMUsed = %d, want 0 in WRAM layout", res.WordRAMUsed)
	}
	if res.MainBinSize == 0 {
		t.Fatalf("expected non-empty MainBinSize")
	}
}

func TestBuildSegaCDExtendableSubProgramHooks(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `//go:build chibiten_md && chibiten_scd

package main

func main() {}
`,
		"sub/main.go": `//go:build chibiten_console && chibiten_target_scd && chibiten_cpu_sub68k

package main

var initRan uint16
var cmdCount uint16
var tickCount uint16

func HandleCommand() {
	cmdCount++
}

func Tick() {
	tickCount++
}

func main() {
	initRan = 1
}
`,
	})

	spExt, err := buildSegaCDSubProgram(dir, "./sub", false)
	if err != nil {
		t.Fatalf("extendable buildSegaCDSubProgram failed: %v", err)
	}
	// Extended SP keeps the built-in SP dispatcher at $006000 and links user Go at $007840+.
	if uint32(len(spExt)) <= rom.SegaCDSubExtendBase-rom.SegaCDSPBase {
		t.Fatalf("extended SP len=%d too small (expected > 0x%X)", len(spExt), rom.SegaCDSubExtendBase-rom.SegaCDSPBase)
	}
	if string(spExt[:12]) != "MAIN       \x00" {
		t.Fatalf("extended SP header = %q", string(spExt[:12]))
	}
	// Verify built-in Ping reply magic 0x4344 ("CD") is still present in the SP dispatcher.
	if !bytes.Contains(spExt[:rom.SegaCDSubExtendBase-rom.SegaCDSPBase], []byte{0x43, 0x44}) {
		t.Fatalf("extended SP missing built-in Ping reply 0x4344")
	}
}

func TestParseAndLoadManifest(t *testing.T) {
	dir := t.TempDir()
	// Absent chibiten.toml returns (nil, nil).
	m, err := LoadManifest(dir)
	if err != nil || m != nil {
		t.Fatalf("LoadManifest(absent) = (%v, %v), want (nil, nil)", m, err)
	}

	toml := `
# Project manifest
title = "STAR CATS CD"
target = "segacd"
region = "jp"

[segacd]
layout = "wram"
data_dir = "assets/cd"
audio_tracks = [
  "audio/bgm01.wav",
  "audio/bgm02.wav",
]
sub_package = "./sub"
sub_raw = false
bios = "universal"
`
	if err := os.WriteFile(filepath.Join(dir, ManifestFileName), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err = LoadManifest(dir)
	if err != nil {
		t.Fatalf("LoadManifest failed: %v", err)
	}
	if m.Title != "STAR CATS CD" || m.Target != "segacd" || m.Region != "jp" {
		t.Fatalf("unexpected top-level fields: %+v", m)
	}
	if m.SegaCD.Layout != SegaCDLayoutWRAM || m.SegaCD.SubPackage != "./sub" || m.SegaCD.BIOS != "universal" {
		t.Fatalf("unexpected segacd fields: %+v", m.SegaCD)
	}
	if m.SegaCD.DataDir != filepath.Join(dir, "assets/cd") {
		t.Fatalf("DataDir = %q", m.SegaCD.DataDir)
	}
	if len(m.SegaCD.AudioTracks) != 2 || m.SegaCD.AudioTracks[0] != filepath.Join(dir, "audio/bgm01.wav") {
		t.Fatalf("AudioTracks = %v", m.SegaCD.AudioTracks)
	}
}

func TestParseDualCPUSegaCDManifest(t *testing.T) {
	dir := t.TempDir()
	toml1M := `
title = "DUAL CPU DEMO"
target = "segacd"
region = "us"

[segacd]
mode = "dual-cpu"
main_package = "./view"
sub_package = "./sim"
data_dir = "data"
`
	m, err := ParseManifest(toml1M, dir)
	if err != nil {
		t.Fatalf("ParseManifest(dual-cpu default 1m) failed: %v", err)
	}
	if m.SegaCD.Mode != SegaCDModeDualCPU {
		t.Fatalf("Mode = %q, want %q", m.SegaCD.Mode, SegaCDModeDualCPU)
	}
	if m.SegaCD.WordRAM != "" {
		t.Fatalf("WordRAM = %q, want empty (normalizes to %q)", m.SegaCD.WordRAM, SegaCDWordRAM1M)
	}
	if got, err := NormalizeSegaCDWordRAM(m.SegaCD.WordRAM); err != nil || got != SegaCDWordRAM1M {
		t.Fatalf("NormalizeSegaCDWordRAM(%q) = (%q, %v), want (%q, nil)", m.SegaCD.WordRAM, got, err, SegaCDWordRAM1M)
	}
	if m.SegaCD.MainPackage != "./view" || m.SegaCD.SubPackage != "./sim" {
		t.Fatalf("packages = (%q, %q), want (./view, ./sim)", m.SegaCD.MainPackage, m.SegaCD.SubPackage)
	}
	if m.SegaCD.DataDir != filepath.Join(dir, "data") {
		t.Fatalf("DataDir = %q", m.SegaCD.DataDir)
	}
	if len(m.SegaCD.AudioTracks) != 0 {
		t.Fatalf("AudioTracks = %v, want empty (optional for CSB games)", m.SegaCD.AudioTracks)
	}

	toml2M := `
[segacd]
mode = "dual-cpu"
word_ram = "2m"
main_package = "./view"
sub_package = "./sim"
audio_tracks = ["tracks/bgm01.wav"]
`
	m2, err := ParseManifest(toml2M, dir)
	if err != nil {
		t.Fatalf("ParseManifest(dual-cpu 2m) failed: %v", err)
	}
	if m2.SegaCD.WordRAM != SegaCDWordRAM2M {
		t.Fatalf("WordRAM = %q, want %q", m2.SegaCD.WordRAM, SegaCDWordRAM2M)
	}
	if len(m2.SegaCD.AudioTracks) != 1 || m2.SegaCD.AudioTracks[0] != filepath.Join(dir, "tracks/bgm01.wav") {
		t.Fatalf("AudioTracks = %v", m2.SegaCD.AudioTracks)
	}

	if _, err := ParseManifest("[segacd]\nmode = \"quad-cpu\"\n", dir); err == nil {
		t.Fatal("expected invalid mode to fail fast")
	}
	if _, err := ParseManifest("[segacd]\nword_ram = \"4m\"\n", dir); err == nil {
		t.Fatal("expected invalid word_ram to fail fast")
	}
	if _, err := ParseManifest("mode = \"dual-cpu\"\n", dir); err == nil {
		t.Fatal("expected [segacd] key at top level to fail fast")
	}
	if _, err := ParseManifest("[project]\nmain_package = \"./view\"\n", dir); err == nil {
		t.Fatal("expected [segacd] key in [project] section to fail fast")
	}
}

func TestDualCPUSegaCDConfigValidation(t *testing.T) {
	if _, err := Build(BuildConfig{
		Target:            TargetSegaCD,
		SegaCDMode:        SegaCDModeDualCPU,
		SegaCDMainPackage: "./view",
	}); err == nil || !strings.Contains(err.Error(), "sub_package") {
		t.Fatalf("expected missing sub_package error, got %v", err)
	}

	if _, err := Build(BuildConfig{
		Target:            TargetSegaCD,
		SegaCDMainPackage: "./view",
	}, "."); err == nil || !strings.Contains(err.Error(), SegaCDModeDualCPU) {
		t.Fatalf("expected SegaCDMainPackage without dual-cpu mode error, got %v", err)
	}

	if _, err := Build(BuildConfig{
		Target:            TargetSegaCD,
		SegaCDMode:        SegaCDModeDualCPU,
		SegaCDMainPackage: "./view",
		SegaCDSubPackage:  "./sim",
		SegaCDSubRaw:      true,
	}); err == nil || !strings.Contains(err.Error(), "SegaCDSubRaw") {
		t.Fatalf("expected SegaCDSubRaw error in dual-cpu mode, got %v", err)
	}
}

func writeDualCPUTestProject(t *testing.T, root, wordRAMMode, simExtraState string) string {
	t.Helper()
	goModeExpr := "segacd.Mode1M"
	manifestWordRAMLine := ""
	if wordRAMMode == SegaCDWordRAM2M {
		goModeExpr = "segacd.Mode2M"
		manifestWordRAMLine = "word_ram = \"2m\"\n"
	}

	dir := writeTestModule(t, root, map[string]string{
		"chibiten.toml": `title = "DUAL CPU SAMPLE"
target = "segacd"
region = "us"

[segacd]
mode = "dual-cpu"
` + manifestWordRAMLine + `main_package = "./view"
sub_package = "./sim"
data_dir = "data"
`,
		"shared/frame.go": `package shared

// FrameState is the flat cross-CPU snapshot exchanged via Word RAM.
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
	"compilertest/shared"
	"github.com/danicat/chibiten/segacd"
)

type viewApp struct {
	lastTick uint16
}

func (v *viewApp) Init(ctx *segacd.MainContext) error {
	ctx.Screen.SetBackdrop(0, 0)
	return nil
}

func (v *viewApp) Draw(ctx *segacd.MainContext, f *shared.FrameState) {
	v.lastTick = f.Tick
	ctx.Screen.SetScroll(0, f.PlayerX, f.PlayerY)
	_ = ctx.TileStage()
	_ = ctx.MirroredCSB()
	_, _ = ctx.AudioCue()
}

var app viewApp

func main() {
	_ = segacd.RunMain(&app, segacd.Config{
		Mode: ` + goModeExpr + `,
		Plan: segacd.MemoryPlan{
			TileStageBytes:   4096,
			MirroredCSBBytes: 8192,
		},
	})
}
`,
		"sim/main.go": `//go:build chibiten_scd_sub && chibiten_scd_dual_sub

package main

import (
	"compilertest/shared"
	"github.com/danicat/chibiten/segacd"
)

` + simExtraState + `

type simApp struct {
	tick    uint16
	playerX int16
	playerY int16
}

func (s *simApp) Init(ctx *segacd.SubContext) error {
	_, _ = ctx.PRGCacheRange()
	return ctx.WriteMirroredCSBString("CSB_BANK_HEADER")
}

func (s *simApp) Update(ctx *segacd.SubContext, in segacd.InputSnapshot, out *shared.FrameState) error {
	s.tick++
	if in.Pressed(0, segacd.BtnRight) {
		s.playerX += 2
	}
	if in.Pressed(0, segacd.BtnDown) {
		s.playerY++
	}
	_ = ctx.WriteTileStageString(0, "TILES001")
	out.Tick = s.tick
	out.PlayerX = s.playerX
	out.PlayerY = s.playerY
	out.Buttons = uint16(in.Pad0)
	out.Score = uint32(s.tick) * 10
	return nil
}

var app simApp

func main() {
	_ = segacd.RunSub(&app, segacd.Config{
		Mode: ` + goModeExpr + `,
		Plan: segacd.MemoryPlan{
			TileStageBytes:   4096,
			MirroredCSBBytes: 8192,
		},
	})
}
`,
	})

	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "STAGE1.PAK"), []byte("DUAL_STAGE_PACK"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestBuildSegaCDDualCPUEndToEnd1MAnd2M(t *testing.T) {
	root := repoRoot(t)

	for _, tc := range []struct {
		name        string
		wordRAMMode string
		wantWordRAM string
	}{
		{name: "default_1m", wordRAMMode: "", wantWordRAM: SegaCDWordRAM1M},
		{name: "explicit_2m", wordRAMMode: SegaCDWordRAM2M, wantWordRAM: SegaCDWordRAM2M},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeDualCPUTestProject(t, root, tc.wordRAMMode, "")
			m, err := LoadManifest(dir)
			if err != nil || m == nil {
				t.Fatalf("LoadManifest: (%v, %v)", m, err)
			}
			if m.SegaCD.Mode != SegaCDModeDualCPU {
				t.Fatalf("manifest Mode = %q, want %q", m.SegaCD.Mode, SegaCDModeDualCPU)
			}

			// 1. Verify CheckSegaCDDual with -profile reports both Main WRAM and Sub PRG-RAM.
			chk, err := CheckSegaCDDual(SegaCDDualCheckConfig{
				Dir:         dir,
				WordRAM:     m.SegaCD.WordRAM,
				MainPackage: m.SegaCD.MainPackage,
				SubPackage:  m.SegaCD.SubPackage,
				Profile:     true,
			})
			if err != nil {
				t.Fatalf("CheckSegaCDDual(%s) failed: %v", tc.name, err)
			}
			if chk.WordRAM != tc.wantWordRAM {
				t.Fatalf("WordRAM = %q, want %q", chk.WordRAM, tc.wantWordRAM)
			}
			if chk.FrameStateName == "" || chk.FrameStateBytes != 12 {
				t.Fatalf("FrameState = (%q, %d B), want (FrameState, 12 B)", chk.FrameStateName, chk.FrameStateBytes)
			}
			if chk.MainWRAMProfile == nil || chk.SubPRGRAMProfile == nil {
				t.Fatalf("missing CPU profiles: main=%v sub=%v", chk.MainWRAMProfile, chk.SubPRGRAMProfile)
			}

			// 2. Build bootable Dual-CPU ISO + CUE (no audio tracks required).
			outISO := filepath.Join(t.TempDir(), "dual_"+tc.name+".iso")
			res, err := BuildToFile(BuildConfig{
				Target:            m.Target,
				Dir:               dir,
				Title:             m.Title,
				SegaCDRegion:      m.Region,
				SegaCDMode:        m.SegaCD.Mode,
				SegaCDWordRAM:     m.SegaCD.WordRAM,
				SegaCDMainPackage: m.SegaCD.MainPackage,
				SegaCDSubPackage:  m.SegaCD.SubPackage,
				SegaCDDataDir:     m.SegaCD.DataDir,
			}, outISO)
			if err != nil {
				t.Fatalf("BuildToFile(dual-cpu %s) failed: %v", tc.name, err)
			}
			if res.Target != TargetSegaCD || res.SegaCDMode != SegaCDModeDualCPU || res.SegaCDWordRAM != tc.wantWordRAM {
				t.Fatalf("unexpected BuildResult metadata: target=%q mode=%q wordRAM=%q", res.Target, res.SegaCDMode, res.SegaCDWordRAM)
			}
			if res.SegaCDLayout != SegaCDLayoutWRAM || res.WordRAMUsed != 0 {
				t.Fatalf("expected WRAM Main layout with WordRAMUsed=0, got layout=%q wordRAMUsed=%d", res.SegaCDLayout, res.WordRAMUsed)
			}
			if res.MainWRAMProfile == nil || res.SubPRGRAMProfile == nil {
				t.Fatalf("BuildResult missing dual-CPU profiles")
			}

			mp := res.MainWRAMProfile
			sp := res.SubPRGRAMProfile
			t.Logf("[%s] Main-68K WRAM: .text=%d .rodata=%d .data=%d .bss=%d stack=%d total=%d/%d B (headroom=%d B, MAIN.BIN=%d B)",
				tc.name, mp.CodeBytes, mp.RodataBytes, mp.DataBytes, mp.BSSBytes, mp.StackBytes, mp.TotalBytes, mp.BudgetBytes, mp.HeadroomBytes, res.MainBinSize)
			t.Logf("[%s] Sub-68K PRG-RAM: .text=%d .rodata=%d .data=%d .bss=%d stack=%d total=%d/%d B (cache=%d B @ 0x%06X, SUB.BIN=%d B)",
				tc.name, sp.CodeBytes, sp.RodataBytes, sp.DataBytes, sp.BSSBytes, sp.StackBytes, sp.TotalBytes, sp.BudgetBytes, sp.CacheBytes, sp.CacheBase, res.SubBinSize)

			if mp.TotalBytes > 40*1024 {
				t.Fatalf("minimal dual-cpu Main-68K WRAM total %d B exceeds 40 KB ceiling", mp.TotalBytes)
			}
			if mp.HeadroomBytes <= 0 {
				t.Fatalf("Main-68K WRAM headroom %d B must be positive", mp.HeadroomBytes)
			}
			if sp.TotalBytes >= sp.BudgetBytes || sp.CacheBytes < 300*1024 {
				t.Fatalf("Sub-68K PRG-RAM budget check failed: total=%d budget=%d cache=%d", sp.TotalBytes, sp.BudgetBytes, sp.CacheBytes)
			}
			if res.FrameStateBytes != 12 {
				t.Fatalf("BuildResult.FrameStateBytes = %d, want 12", res.FrameStateBytes)
			}

			// 3. Verify ISO-9660 image contains valid header, MAIN.BIN, SUB.BIN, and data dir files.
			isoBytes, err := os.ReadFile(outISO)
			if err != nil {
				t.Fatalf("read ISO: %v", err)
			}
			if string(isoBytes[0x00:0x10]) != rom.SegaCDHeaderMagic {
				t.Fatalf("ISO missing SEGADISCSYSTEM magic: %q", string(isoBytes[0x00:0x10]))
			}
			parsed, err := rom.ParseISO9660(isoBytes)
			if err != nil {
				t.Fatalf("ParseISO9660: %v", err)
			}
			gotMain, err := parsed.ReadFile("MAIN.BIN")
			if err != nil || len(gotMain) != res.MainBinSize {
				t.Fatalf("MAIN.BIN = %d B err=%v, want %d B", len(gotMain), err, res.MainBinSize)
			}
			gotSub, err := parsed.ReadFile("SUB.BIN")
			if err != nil || len(gotSub) != res.SubBinSize {
				t.Fatalf("SUB.BIN = %d B err=%v, want %d B", len(gotSub), err, res.SubBinSize)
			}
			gotStage, err := parsed.ReadFile("STAGE1.PAK")
			if err != nil || string(gotStage) != "DUAL_STAGE_PACK" {
				t.Fatalf("STAGE1.PAK = %q err=%v", gotStage, err)
			}

			// 4. Verify CUE sheet has Track 01 only (optional audio_tracks omitted cleanly).
			cueBytes, err := os.ReadFile(res.CUEPath)
			if err != nil {
				t.Fatalf("read CUE: %v", err)
			}
			cueStr := string(cueBytes)
			if !strings.Contains(cueStr, "TRACK 01 MODE1/2048") {
				t.Fatalf("CUE missing Track 01:\n%s", cueStr)
			}
			if strings.Contains(cueStr, "TRACK 02 AUDIO") {
				t.Fatalf("CUE unexpectedly contains Track 02 audio when audio_tracks omitted:\n%s", cueStr)
			}
		})
	}
}

func TestBuildSegaCDDualCPUSubPRGRAMExceeds64KBWRAM(t *testing.T) {
	root := repoRoot(t)
	// Sub-68K game state > 64 KB (96 KB) must pass cleanly in 512 KB PRG-RAM without
	// inheriting Mega Drive's 64 KB WRAM limit.
	extra := `var bigSimTable [96 * 1024]byte

func touchSimTable() {
	bigSimTable[0] = 1
	bigSimTable[len(bigSimTable)-1] = 2
}
`
	dir := writeDualCPUTestProject(t, root, "", extra)
	// Reference touchSimTable from Init so live-var WRAM analysis includes bigSimTable.
	simPath := filepath.Join(dir, "sim", "main.go")
	srcBytes, err := os.ReadFile(simPath)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(srcBytes), "_, _ = ctx.PRGCacheRange()", "_, _ = ctx.PRGCacheRange()\n\ttouchSimTable()", 1)
	if err := os.WriteFile(simPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Build(BuildConfig{
		Target:            TargetSegaCD,
		Dir:               dir,
		Title:             "SUB BIG PRG",
		SegaCDMode:        SegaCDModeDualCPU,
		SegaCDMainPackage: "./view",
		SegaCDSubPackage:  "./sim",
	})
	if err != nil {
		t.Fatalf("Dual-CPU build with 96 KB Sub PRG-RAM state failed: %v", err)
	}
	if res.SubPRGRAMProfile == nil || res.SubPRGRAMProfile.BSSBytes < 96*1024 {
		t.Fatalf("expected Sub PRG-RAM .bss >= 96 KB, got %+v", res.SubPRGRAMProfile)
	}
	if res.SubPRGRAMProfile.CacheBytes < 300*1024 {
		t.Fatalf("expected >= 300 KB remaining Sub PRG-RAM cache headroom, got %d B", res.SubPRGRAMProfile.CacheBytes)
	}
}

func TestSegaCDDualCPUInvalidAndMismatchedFrameStateFailFast(t *testing.T) {
	root := repoRoot(t)

	// 1. Invalid FrameState containing a string field must fail fast.
	badDir := writeDualCPUTestProject(t, root, "", "")
	badFrame := `package shared

type FrameState struct {
	Tick uint16
	Name string
}
`
	if err := os.WriteFile(filepath.Join(badDir, "shared", "frame.go"), []byte(badFrame), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckSegaCDDual(SegaCDDualCheckConfig{
		Dir:         badDir,
		MainPackage: "./view",
		SubPackage:  "./sim",
	}); err == nil {
		t.Fatal("expected invalid FrameState (string field) to fail fast")
	}

	// 2. Divergent FrameState definitions across Main-68K and Sub-68K must fail fast.
	mismatchDir := writeDualCPUTestProject(t, root, "", "")
	if err := os.WriteFile(filepath.Join(mismatchDir, "shared", "frame_main.go"), []byte(`//go:build chibiten_scd_dual_main

package shared

type FrameState struct {
	Tick    uint16
	PlayerX int16
	PlayerY int16
	Buttons uint16
	Score   uint32
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mismatchDir, "shared", "frame_sub.go"), []byte(`//go:build chibiten_scd_dual_sub

package shared

type FrameState struct {
	Tick    uint16
	PlayerX int16
	PlayerY int16
	Buttons uint16
	Score   uint32
	Extra   uint16
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(mismatchDir, "shared", "frame.go")); err != nil {
		t.Fatal(err)
	}
	_, err := CheckSegaCDDual(SegaCDDualCheckConfig{
		Dir:         mismatchDir,
		MainPackage: "./view",
		SubPackage:  "./sim",
	})
	if err == nil || !strings.Contains(err.Error(), "layout mismatch") {
		t.Fatalf("expected cross-CPU FrameState layout mismatch error, got %v", err)
	}
}

func TestSegaCDDualSubCSBPendingBufDCE(t *testing.T) {
	root := repoRoot(t)

	// 1. Project with MirroredCSBBytes: 0 and no WriteMirroredCSB calls must DCE the 32 KB subCSBPendingBuf.
	noCSBDir := writeDualCPUTestProject(t, root, "", "")
	if err := os.WriteFile(filepath.Join(noCSBDir, "view", "main.go"), []byte(`//go:build chibiten_md && chibiten_scd && chibiten_scd_dual_main

package main

import (
	"compilertest/shared"
	"github.com/danicat/chibiten/segacd"
)

type viewApp struct{ lastTick uint16 }

func (v *viewApp) Init(ctx *segacd.MainContext) error {
	ctx.Screen.SetBackdrop(0, 0)
	return nil
}

func (v *viewApp) Draw(ctx *segacd.MainContext, state *shared.FrameState) {
	_ = ctx
	v.lastTick = state.Tick
}

var app viewApp

func main() {
	_ = segacd.RunMain(&app, segacd.Config{
		Mode: segacd.Mode1M,
		Plan: segacd.MemoryPlan{TileStageBytes: 4096},
	})
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(noCSBDir, "sim", "main.go"), []byte(`//go:build chibiten_scd_sub && chibiten_scd_dual_sub

package main

import (
	"compilertest/shared"
	"github.com/danicat/chibiten/segacd"
)

type simApp struct{ tick uint16 }

func (s *simApp) Init(ctx *segacd.SubContext) error {
	_, _ = ctx.PRGCacheRange()
	return nil
}

func (s *simApp) Update(ctx *segacd.SubContext, in segacd.InputSnapshot, out *shared.FrameState) error {
	_, _ = ctx, in
	s.tick++
	out.Tick = s.tick
	return nil
}

var app simApp

func main() {
	_ = segacd.RunSub(&app, segacd.Config{
		Mode: segacd.Mode1M,
		Plan: segacd.MemoryPlan{TileStageBytes: 4096},
	})
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	chkNoCSB, err := CheckSegaCDDual(SegaCDDualCheckConfig{
		Dir:         noCSBDir,
		WordRAM:     SegaCDWordRAM1M,
		MainPackage: "./view",
		SubPackage:  "./sim",
		Profile:     true,
	})
	if err != nil {
		t.Fatalf("CheckSegaCDDual(MirroredCSBBytes=0) failed: %v", err)
	}
	if chkNoCSB.SubPRGRAMProfile == nil {
		t.Fatal("missing SubPRGRAMProfile")
	}
	if chkNoCSB.SubPRGRAMProfile.BSSBytes >= 4096 {
		t.Fatalf("unused 32 KB subCSBPendingBuf was not stripped by DCE: Sub BSSBytes=%d, want < 4096", chkNoCSB.SubPRGRAMProfile.BSSBytes)
	}
	for _, sym := range chkNoCSB.SubCheck.WRAMProfile.Symbols {
		if sym.Name == "subCSBPendingBuf" {
			t.Fatalf("subCSBPendingBuf (%d B) should be DCE-eliminated when WriteMirroredCSB is unused", sym.Bytes)
		}
	}

	// 1b. Project using WriteMirroredCSBString (MirroredCSBBytes > 0) must ALSO DCE-eliminate subCSBPendingBuf.
	strCSBDir := writeDualCPUTestProject(t, root, "", "")
	chkStrCSB, err := CheckSegaCDDual(SegaCDDualCheckConfig{
		Dir:         strCSBDir,
		WordRAM:     SegaCDWordRAM1M,
		MainPackage: "./view",
		SubPackage:  "./sim",
		Profile:     true,
	})
	if err != nil {
		t.Fatalf("CheckSegaCDDual(WriteMirroredCSBString) failed: %v", err)
	}
	if chkStrCSB.SubPRGRAMProfile == nil || chkStrCSB.SubPRGRAMProfile.BSSBytes >= 4096 {
		t.Fatalf("WriteMirroredCSBString should DCE subCSBPendingBuf: Sub BSSBytes=%d, want < 4096", chkStrCSB.SubPRGRAMProfile.BSSBytes)
	}
	for _, sym := range chkStrCSB.SubCheck.WRAMProfile.Symbols {
		if sym.Name == "subCSBPendingBuf" {
			t.Fatalf("subCSBPendingBuf (%d B) should be DCE-eliminated when only WriteMirroredCSBString is used", sym.Bytes)
		}
	}

	// 2. Project that calls WriteMirroredCSB([]byte) must still compile cleanly and allocate subCSBPendingBuf.
	sliceCSBDir := writeDualCPUTestProject(t, root, "", "")
	if err := os.WriteFile(filepath.Join(sliceCSBDir, "sim", "main.go"), []byte(`//go:build chibiten_scd_sub && chibiten_scd_dual_sub

package main

import (
	"compilertest/shared"
	"github.com/danicat/chibiten/segacd"
)

type simApp struct {
	tick uint16
	buf  [16]byte
}

func (s *simApp) Init(ctx *segacd.SubContext) error {
	s.buf[0] = 'C'
	s.buf[1] = 'S'
	s.buf[2] = 'B'
	return ctx.WriteMirroredCSB(s.buf[:])
}

func (s *simApp) Update(ctx *segacd.SubContext, in segacd.InputSnapshot, out *shared.FrameState) error {
	_, _ = ctx, in
	s.tick++
	out.Tick = s.tick
	return nil
}

var app simApp

func main() {
	_ = segacd.RunSub(&app, segacd.Config{
		Mode: segacd.Mode1M,
		Plan: segacd.MemoryPlan{TileStageBytes: 4096, MirroredCSBBytes: 8192},
	})
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	chkSliceCSB, err := CheckSegaCDDual(SegaCDDualCheckConfig{
		Dir:         sliceCSBDir,
		WordRAM:     SegaCDWordRAM1M,
		MainPackage: "./view",
		SubPackage:  "./sim",
		Profile:     true,
	})
	if err != nil {
		t.Fatalf("CheckSegaCDDual(WriteMirroredCSB slice) failed: %v", err)
	}
	if chkSliceCSB.SubPRGRAMProfile.BSSBytes < 32768 {
		t.Fatalf("expected subCSBPendingBuf (32768 B) when WriteMirroredCSB is called, got BSSBytes=%d", chkSliceCSB.SubPRGRAMProfile.BSSBytes)
	}
	saved := int(chkSliceCSB.SubPRGRAMProfile.BSSBytes) - int(chkNoCSB.SubPRGRAMProfile.BSSBytes)
	if saved < 32768 {
		t.Fatalf("expected >= 32768 B reclaimed when WriteMirroredCSB is unused, got %d B", saved)
	}
}

func makeTestPCM16StereoWAV(frames int) []byte {
	dataSize := uint32(frames * 4)
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 36+dataSize)
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)     // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 2)     // stereo
	binary.LittleEndian.PutUint32(buf[24:28], 44100) // 44.1 kHz
	binary.LittleEndian.PutUint32(buf[28:32], 44100*4)
	binary.LittleEndian.PutUint16(buf[32:34], 4)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], dataSize)
	return buf
}
