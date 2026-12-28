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

//go:build !chibiten_md && !chibiten_z80

package mdtest

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/mdtest/libretro"
)

func TestBuildSegaCD(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))

	pkgDir := t.TempDir()
	goMod := "module example.com/mdtestscd\n\n" +
		"go 1.24\n\n" +
		"require github.com/danicat/chibiten v0.0.0\n\n" +
		"replace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(pkgDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	mainSrc := `//go:build chibiten_md && chibiten_scd

package main

var ticks uint16

func main() {
	ticks++
}
`
	if err := os.WriteFile(filepath.Join(pkgDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	dataDir := filepath.Join(pkgDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const wantHello = "HELLO SEGA CD\n"
	if err := os.WriteFile(filepath.Join(dataDir, "HELLO.TXT"), []byte(wantHello), 0o644); err != nil {
		t.Fatal(err)
	}

	res := BuildSegaCD(t, pkgDir, dataDir)

	if res.MainBinSize == 0 || res.WordRAMUsed != res.MainBinSize {
		t.Fatalf("unexpected MainBinSize=%d WordRAMUsed=%d", res.MainBinSize, res.WordRAMUsed)
	}
	if !strings.HasSuffix(res.ISOPath, ".iso") {
		t.Fatalf("ISOPath = %q, want .iso suffix", res.ISOPath)
	}
	if !strings.HasSuffix(res.CUEPath, ".cue") {
		t.Fatalf("CUEPath = %q, want .cue suffix", res.CUEPath)
	}

	mainBin, err := res.ISO.ReadFile("MAIN.BIN")
	if err != nil {
		t.Fatalf("ReadFile(MAIN.BIN): %v", err)
	}
	if len(mainBin) != res.MainBinSize {
		t.Fatalf("MAIN.BIN len = %d, want %d", len(mainBin), res.MainBinSize)
	}

	gotHello, err := res.ISO.ReadFile("HELLO.TXT")
	if err != nil {
		t.Fatalf("ReadFile(HELLO.TXT): %v", err)
	}
	if string(gotHello) != wantHello {
		t.Fatalf("HELLO.TXT = %q, want %q", string(gotHello), wantHello)
	}

	cueBytes, err := os.ReadFile(res.CUEPath)
	if err != nil {
		t.Fatalf("read CUE: %v", err)
	}
	if !strings.Contains(string(cueBytes), "TRACK 01 MODE1/2048") {
		t.Fatalf("CUE missing Track 01 declaration:\n%s", string(cueBytes))
	}
}

func TestStageCleanRoomSegaCDBIOS(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bios")
	if err := StageCleanRoomSegaCDBIOS(dir); err != nil {
		t.Fatalf("StageCleanRoomSegaCDBIOS: %v", err)
	}
	for _, name := range []string{"bios_CD_U.bin", "bios_CD_E.bin", "bios_CD_J.bin"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("missing staged BIOS %q: %v", name, err)
		}
		if info.Size() != 128*1024 {
			t.Fatalf("staged BIOS %q size = %d, want 131072", name, info.Size())
		}
	}
}

func TestBuildSegaCDProjectDualCPU(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	dualDir := filepath.Join(repoRoot, "internal", "mdtest", "testdata", "scd_dual")

	res := BuildSegaCDProject(t, dualDir)
	if res.Mode != "dual-cpu" || res.WordRAM != "1m" {
		t.Fatalf("unexpected build mode=%q wordRAM=%q, want dual-cpu / 1m", res.Mode, res.WordRAM)
	}
	if res.MainBinSize == 0 || res.SubBinSize == 0 {
		t.Fatalf("expected non-zero MAIN.BIN (%d) and SUB.BIN (%d)", res.MainBinSize, res.SubBinSize)
	}
	if res.MainWRAMUsed == 0 || res.SubPRGRAMUsed == 0 {
		t.Fatalf("expected populated RAM profiles: MainWRAMUsed=%d SubPRGRAMUsed=%d", res.MainWRAMUsed, res.SubPRGRAMUsed)
	}
	if _, err := res.ISO.ReadFile("MAIN.BIN"); err != nil {
		t.Fatalf("ReadFile(MAIN.BIN): %v", err)
	}
	if _, err := res.ISO.ReadFile("SUB.BIN"); err != nil {
		t.Fatalf("ReadFile(SUB.BIN): %v", err)
	}
}

func TestBuildSegaCDDualConfig(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	dualDir := filepath.Join(repoRoot, "internal", "mdtest", "testdata", "scd_dual")

	res := BuildSegaCDDual(t, SegaCDDualBuildConfig{
		Dir:         dualDir,
		Title:       "SCD DUAL PARITY",
		Region:      "us",
		WordRAM:     "1m",
		MainPackage: "./view",
		SubPackage:  "./sim",
		DataDir:     filepath.Join(dualDir, "data"),
	})
	if res.Mode != "dual-cpu" || res.WordRAM != "1m" {
		t.Fatalf("BuildSegaCDDual mode=%q wordRAM=%q, want dual-cpu/1m", res.Mode, res.WordRAM)
	}
	if res.MainBinSize == 0 || res.SubBinSize == 0 {
		t.Fatalf("expected non-zero MAIN.BIN (%d) and SUB.BIN (%d)", res.MainBinSize, res.SubBinSize)
	}
	if _, err := res.ISO.ReadFile("MUSIC.CSB"); err != nil {
		t.Fatalf("expected data file MUSIC.CSB in ISO: %v", err)
	}
}

func writeSquareWaveWAV(t *testing.T, path string, frames int, amp int16) {
	t.Helper()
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
	for i := 0; i < frames; i++ {
		s := amp
		if (i/50)&1 != 0 {
			s = -amp
		}
		off := 44 + i*4
		binary.LittleEndian.PutUint16(buf[off:off+2], uint16(s))
		binary.LittleEndian.PutUint16(buf[off+2:off+4], uint16(s))
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSegaCDCleanRoomBIOSCDDALoopAndSteppedFade(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))

	projDir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(projDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module cddabioscheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => "+repoRoot+"\n")
	write("shared/frame.go", `package shared

type FrameState struct {
	Tick  uint16
	Phase uint16
}
`)
	write("view/main.go", `//go:build chibiten_md && chibiten_scd && chibiten_scd_dual_main

package main

import (
	"cddabioscheck/shared"

	"github.com/danicat/chibiten/segacd"
)

type viewApp struct{ lastPhase uint16 }

func (v *viewApp) Init(ctx *segacd.MainContext) error {
	ctx.Screen.SetPaletteColor(0, 1, 0, 4, 7)
	ctx.Screen.SetBackdrop(0, 1)
	return nil
}

func (v *viewApp) Draw(ctx *segacd.MainContext, f *shared.FrameState) {
	v.lastPhase = f.Phase
	ctx.Screen.SetPaletteColor(0, 1, uint8(f.Phase&7), 4, 7)
	ctx.Screen.SetBackdrop(0, 1)
}

var app viewApp

func main() {
	_ = segacd.RunMain(&app, segacd.Config{
		Mode: segacd.Mode1M,
		Plan: segacd.MemoryPlan{TileStageBytes: 2048},
	})
}
`)
	write("sim/main.go", `//go:build chibiten_scd_sub && chibiten_scd_dual_sub

package main

import (
	"cddabioscheck/shared"

	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/segacd"
)

type simApp struct {
	tick  uint16
	phase uint16
}

func (s *simApp) Init(ctx *segacd.SubContext) error {
	_ = ctx
	_ = audio.FadeTrack(0x0400, 0)
	_ = audio.PlayTrack(2, true) // MSCPLAYR: loop Track 2
	s.phase = 1
	return nil
}

func (s *simApp) Update(ctx *segacd.SubContext, in segacd.InputSnapshot, out *shared.FrameState) error {
	_ = ctx
	s.tick++
	if in.JustPressed(0, segacd.BtnA) {
		_ = audio.FadeTrack(0x0000, 12) // FDRCHG: smooth ~1.15s fade to 0
		s.phase = 2
	}
	if in.JustPressed(0, segacd.BtnB) {
		_ = audio.FadeTrack(0x0400, 0)  // FDRSET: immediate restore to full
		_ = audio.PlayTrack(2, false)   // MSCPLAY1: play once and stop
		s.phase = 3
	}
	out.Tick = s.tick
	out.Phase = s.phase
	return nil
}

var app simApp

func main() {
	_ = segacd.RunSub(&app, segacd.Config{
		Mode: segacd.Mode1M,
		Plan: segacd.MemoryPlan{TileStageBytes: 2048},
	})
}
`)

	// 1.5 second (90 NTSC frames) loud 440 Hz stereo Red Book WAV track.
	wavPath := filepath.Join(projDir, "track02.wav")
	writeSquareWaveWAV(t, wavPath, 44100*3/2, 20000)

	res := BuildSegaCDDual(t, SegaCDDualBuildConfig{
		Dir:         projDir,
		Title:       "CDDA LOOP FADE",
		Region:      "us",
		WordRAM:     "1m",
		MainPackage: "./view",
		SubPackage:  "./sim",
		AudioTracks: []string{wavPath},
	})

	rep := VerifyLibretroSegaCD(t, res.CUEPath, VerifyLibretroSegaCDConfig{
		Frames: 560,
		Inputs: []libretro.InputEvent{
			{StartFrame: 250, EndFrame: 255, Buttons: libretro.ButtonA},
			{StartFrame: 380, EndFrame: 385, Buttons: libretro.ButtonB},
		},
		Thresholds: libretro.VerifyThresholds{
			MinNonBlack: 100,
			MinAudioRMS: 0.01,
		},
	})

	avgPeak := func(startFrame, endFrame int) int {
		sum := 0
		n := 0
		for f := startFrame; f <= endFrame && f <= len(rep.FrameAudioPeaks); f++ {
			sum += rep.FrameAudioPeaks[f-1]
			n++
		}
		if n == 0 {
			return 0
		}
		return sum / n
	}
	maxPeak := func(startFrame, endFrame int) int {
		m := 0
		for f := startFrame; f <= endFrame && f <= len(rep.FrameAudioPeaks); f++ {
			if rep.FrameAudioPeaks[f-1] > m {
				m = rep.FrameAudioPeaks[f-1]
			}
		}
		return m
	}

	loop1Peak := avgPeak(110, 140)
	loop2Peak := avgPeak(215, 245) // > 1.5s past loop 1 start -> proves MSCPLAYR looped!
	midFadePeak := avgPeak(275, 295)
	postFadePeak := maxPeak(345, 370)
	oneShotPeak := avgPeak(410, 440)
	oneShotEndPeak := maxPeak(520, 555)

	t.Logf("Genesis Plus GX clean-room BIOS CD-DA peaks: loop1=%d loop2=%d midFade=%d postFade=%d oneShot=%d oneShotEnd=%d",
		loop1Peak, loop2Peak, midFadePeak, postFadePeak, oneShotPeak, oneShotEndPeak)

	if loop1Peak < 2000 {
		t.Fatalf("expected loud CD-DA during initial MSCPLAYR playback (frames 110..140), got avg peak=%d", loop1Peak)
	}
	if loop2Peak < 2000 {
		t.Fatalf("MSCPLAYR did not loop past 1.5s track end (frames 215..245): avg peak=%d, want >= 2000", loop2Peak)
	}
	if midFadePeak < 500 || midFadePeak >= (loop2Peak*80)/100 {
		t.Fatalf("FDRCHG did not ramp smoothly mid-fade (frames 275..295): midFade=%d vs preFade=%d", midFadePeak, loop2Peak)
	}
	if postFadePeak > 100 {
		t.Fatalf("FDRCHG did not reach silence (frames 345..370): max peak=%d, want <= 100", postFadePeak)
	}
	if oneShotPeak < 2000 {
		t.Fatalf("FDRSET + MSCPLAY1 did not immediately restore loud playback (frames 410..440): avg peak=%d", oneShotPeak)
	}
	if oneShotEndPeak > 100 {
		t.Fatalf("MSCPLAY1 did not stop cleanly at track end (frames 520..555): max peak=%d, want <= 100", oneShotEndPeak)
	}
}
