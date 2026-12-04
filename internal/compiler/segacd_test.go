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
