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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/rom"
)

func TestCDDemoHeadlessDesktop(t *testing.T) {
	audio.ResetTracks()
	disc.SetRootDir("data")

	var g cdDemoGame
	host := chibiten.NewHeadlessHost(&g)

	// Frame 0: initializes disc read, SRAM load, and starts Track 2 looping.
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 0: %v", err)
	}
	if !g.bannerLoaded {
		t.Fatal("expected BANNER.TXT to be loaded via disc.ReadFile")
	}
	gotBanner := string(g.bannerBuf[:g.bannerLen])
	if gotBanner != "CHIBITEN SEGA CD DEMO" {
		t.Fatalf("banner = %q, want %q", gotBanner, "CHIBITEN SEGA CD DEMO")
	}
	if audio.CurrentTrack() != 2 || audio.GetTrackState() != audio.TrackPlaying {
		t.Fatalf("expected track 2 playing, got track=%d state=%d", audio.CurrentTrack(), audio.GetTrackState())
	}

	// BtnB toggles Pause -> Resume.
	if err := host.Step(input.BtnB, 0); err != nil {
		t.Fatalf("Step pause: %v", err)
	}
	if audio.GetTrackState() != audio.TrackPaused {
		t.Fatalf("expected TrackPaused after BtnB, got %d", audio.GetTrackState())
	}
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step release: %v", err)
	}
	if err := host.Step(input.BtnB, 0); err != nil {
		t.Fatalf("Step resume: %v", err)
	}
	if audio.GetTrackState() != audio.TrackPlaying {
		t.Fatalf("expected TrackPlaying after second BtnB, got %d", audio.GetTrackState())
	}

	// BtnC stops track; BtnA restarts Track 2.
	if err := host.Step(input.BtnC, 0); err != nil {
		t.Fatalf("Step stop: %v", err)
	}
	if audio.GetTrackState() != audio.TrackStopped {
		t.Fatalf("expected TrackStopped after BtnC, got %d", audio.GetTrackState())
	}
	if err := host.Step(input.BtnA, 0); err != nil {
		t.Fatalf("Step play: %v", err)
	}
	if audio.CurrentTrack() != 2 || audio.GetTrackState() != audio.TrackPlaying {
		t.Fatalf("expected track 2 playing after BtnA, got track=%d state=%d", audio.CurrentTrack(), audio.GetTrackState())
	}

	// Move sprite right and save counter to SRAM via BtnStart.
	startX := g.discX
	if err := host.Step(input.BtnRight|input.BtnStart, 0); err != nil {
		t.Fatalf("Step move+save: %v", err)
	}
	if g.discX <= startX {
		t.Fatalf("expected sprite to move right: start=%d now=%d", startX, g.discX)
	}
	if g.saveCount != 1 {
		t.Fatalf("saveCount = %d, want 1", g.saveCount)
	}

	// Verify non-blank frame was rendered.
	nonBlack := 0
	for i := 0; i < len(host.VDP.FrameRGBA); i += 4 {
		if host.VDP.FrameRGBA[i] != 0 || host.VDP.FrameRGBA[i+1] != 0 || host.VDP.FrameRGBA[i+2] != 0 {
			nonBlack++
		}
	}
	if nonBlack < 500 {
		t.Fatalf("expected non-blank rendered frame, got only %d non-black pixels", nonBlack)
	}

	// Verify SRAM round-trip into a fresh game instance.
	savedSRAM := host.SRAMBytes()
	var g2 cdDemoGame
	host2 := chibiten.NewHeadlessHost(&g2)
	host2.LoadSRAMBytes(savedSRAM)
	if err := host2.Step(0, 0); err != nil {
		t.Fatalf("Step reload: %v", err)
	}
	if g2.saveCount != 1 {
		t.Fatalf("SRAM round-trip saveCount = %d, want 1", g2.saveCount)
	}
}

func TestCDDemoBuildSegaCDISOAndCUE(t *testing.T) {
	outISO := filepath.Join(t.TempDir(), "cddemo.iso")
	res, err := compiler.BuildToFile(compiler.BuildConfig{
		Target:        compiler.TargetSegaCD,
		SegaCDDataDir: "data",
	}, outISO, ".")
	if err != nil {
		t.Fatalf("compiler.BuildToFile(TargetSegaCD) failed: %v", err)
	}
	if res.Target != compiler.TargetSegaCD {
		t.Fatalf("Target = %q, want %q", res.Target, compiler.TargetSegaCD)
	}
	if res.MainBinSize == 0 {
		t.Fatal("expected non-zero MAIN.BIN size")
	}

	parsed, err := rom.ParseISO9660(res.ROM)
	if err != nil {
		t.Fatalf("rom.ParseISO9660 failed: %v", err)
	}

	mainBin, err := parsed.ReadFile("MAIN.BIN")
	if err != nil {
		t.Fatalf("ISO missing MAIN.BIN: %v", err)
	}
	if len(mainBin) != res.MainBinSize {
		t.Fatalf("MAIN.BIN size = %d, want %d", len(mainBin), res.MainBinSize)
	}

	bannerBytes, err := parsed.ReadFile("BANNER.TXT")
	if err != nil {
		t.Fatalf("ISO missing BANNER.TXT: %v", err)
	}
	if strings.TrimSpace(string(bannerBytes)) != "CHIBITEN SEGA CD DEMO" {
		t.Fatalf("BANNER.TXT = %q, want %q", string(bannerBytes), "CHIBITEN SEGA CD DEMO")
	}

	cueBytes, err := os.ReadFile(res.CUEPath)
	if err != nil {
		t.Fatalf("read CUE %q: %v", res.CUEPath, err)
	}
	cue := string(cueBytes)
	if !strings.Contains(cue, `FILE "cddemo.iso" BINARY`) || !strings.Contains(cue, "TRACK 01 MODE1/2048") {
		t.Fatalf("unexpected CUE contents:\n%s", cue)
	}
}
