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

//go:build !chibiten_md

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/rom"
)

func TestCDBIOSHeadlessScreens(t *testing.T) {
	audio.ResetTracks()
	audio.RegisterTrackWAV(2, track02WAV)

	var g cdBIOSGame
	host := chibiten.NewHeadlessHost(&g)

	// Step 0: Home / Splash screen renders 3-palette Chibiten logo + menu.
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 0: %v", err)
	}
	if g.activeScreen != screenHome {
		t.Fatalf("activeScreen = %d, want screenHome", g.activeScreen)
	}

	// Verify non-blank logo pixels and multi-color palette output inside logo area.
	type rgb struct{ r, g, b uint8 }
	colors := make(map[rgb]struct{})
	nonBg := 0
	bgR := host.VDP.FrameRGBA[0]
	bgG := host.VDP.FrameRGBA[1]
	bgB := host.VDP.FrameRGBA[2]
	for y := 8; y < 136; y++ {
		for x := 8; x < 312; x++ {
			off := (y*chibiten.ScreenWidth + x) * 4
			r := host.VDP.FrameRGBA[off]
			gr := host.VDP.FrameRGBA[off+1]
			b := host.VDP.FrameRGBA[off+2]
			colors[rgb{r, gr, b}] = struct{}{}
			if r != bgR || gr != bgG || b != bgB {
				nonBg++
			}
		}
	}
	if nonBg < 4000 {
		t.Fatalf("expected rich rendered Chibiten logo, got only %d non-backdrop pixels", nonBg)
	}
	if len(colors) < 16 {
		t.Fatalf("expected multi-palette logo (>15 colors), got only %d distinct RGB colors", len(colors))
	}

	// Select BOOT DISC -> displays notice.
	if err := host.Step(input.BtnA, 0); err != nil {
		t.Fatalf("Step boot: %v", err)
	}
	if g.bootNotice == 0 {
		t.Fatal("expected bootNotice to be set after selecting BOOT DISC")
	}
	_ = host.Step(0, 0)

	// Navigate to CD PLAYER (Down + A).
	_ = host.Step(input.BtnDown, 0)
	_ = host.Step(0, 0)
	_ = host.Step(input.BtnStart, 0)
	_ = host.Step(0, 0)
	if g.activeScreen != screenCDPlayer {
		t.Fatalf("activeScreen = %d, want screenCDPlayer", g.activeScreen)
	}

	// Play Track 02 (cursor starts on [PLAY]).
	_ = host.Step(input.BtnA, 0)
	_ = host.Step(0, 0)
	if audio.CurrentTrack() != 2 || audio.GetTrackState() != audio.TrackPlaying {
		t.Fatalf("expected track 2 playing, got track=%d state=%d", audio.CurrentTrack(), audio.GetTrackState())
	}

	// Advance 64 frames: timer ticks to >= 1s and equalizer bars animate.
	eqActive := false
	for i := 0; i < 64; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step play %d: %v", i, err)
		}
		for _, lvl := range g.cdEqLevels {
			if lvl > 0 {
				eqActive = true
			}
		}
	}
	if g.cdElapsedSec < 1 {
		t.Fatalf("cdElapsedSec = %d, want >= 1", g.cdElapsedSec)
	}
	if !eqActive {
		t.Fatal("expected equalizer bars to animate while playing")
	}

	// Move right to [PAUSE], toggle Pause -> Resume.
	_ = host.Step(input.BtnRight, 0)
	_ = host.Step(0, 0)
	_ = host.Step(input.BtnA, 0)
	_ = host.Step(0, 0)
	if audio.GetTrackState() != audio.TrackPaused {
		t.Fatalf("expected TrackPaused, got %d", audio.GetTrackState())
	}
	_ = host.Step(input.BtnA, 0)
	_ = host.Step(0, 0)
	if audio.GetTrackState() != audio.TrackPlaying {
		t.Fatalf("expected TrackPlaying after resume, got %d", audio.GetTrackState())
	}

	// Move right to [STOP], stop playback.
	_ = host.Step(input.BtnRight, 0)
	_ = host.Step(0, 0)
	_ = host.Step(input.BtnA, 0)
	_ = host.Step(0, 0)
	if audio.GetTrackState() != audio.TrackStopped {
		t.Fatalf("expected TrackStopped, got %d", audio.GetTrackState())
	}
	if g.cdElapsedSec != 0 {
		t.Fatalf("expected cdElapsedSec reset to 0 on stop, got %d", g.cdElapsedSec)
	}

	// Step track up/down and toggle loop.
	_ = host.Step(input.BtnUp, 0)
	_ = host.Step(0, 0)
	if g.cdTrack != 3 {
		t.Fatalf("cdTrack = %d, want 3", g.cdTrack)
	}
	_ = host.Step(input.BtnDown, 0)
	_ = host.Step(0, 0)
	if g.cdTrack != 2 {
		t.Fatalf("cdTrack = %d, want 2", g.cdTrack)
	}
	origLoop := g.cdLoop
	_ = host.Step(input.BtnC, 0)
	_ = host.Step(0, 0)
	if g.cdLoop == origLoop {
		t.Fatal("expected BtnC to toggle cdLoop")
	}

	// Return to Home (BtnB) and open MEMORY (Down + A).
	_ = host.Step(input.BtnB, 0)
	_ = host.Step(0, 0)
	if g.activeScreen != screenHome {
		t.Fatalf("expected screenHome after BtnB, got %d", g.activeScreen)
	}
	_ = host.Step(input.BtnDown, 0)
	_ = host.Step(0, 0)
	_ = host.Step(input.BtnA, 0)
	_ = host.Step(0, 0)
	if g.activeScreen != screenMemory {
		t.Fatalf("activeScreen = %d, want screenMemory", g.activeScreen)
	}
	if g.mem.entryCount != 2 || g.mem.usedBlocks != 24 || g.mem.freeBlocks != 101 {
		t.Fatalf("unexpected initial desktop demo saves: count=%d used=%d free=%d",
			g.mem.entryCount, g.mem.usedBlocks, g.mem.freeBlocks)
	}

	// Delete prompt -> cancel with B.
	_ = host.Step(input.BtnA, 0)
	_ = host.Step(0, 0)
	if g.memConfirm != memConfirmDelete {
		t.Fatalf("memConfirm = %d, want memConfirmDelete", g.memConfirm)
	}
	_ = host.Step(input.BtnB, 0)
	_ = host.Step(0, 0)
	if g.memConfirm != memConfirmNone || g.mem.entryCount != 2 {
		t.Fatalf("cancel delete failed: confirm=%d count=%d", g.memConfirm, g.mem.entryCount)
	}

	// Delete first save -> confirm with A.
	_ = host.Step(input.BtnA, 0)
	_ = host.Step(0, 0)
	_ = host.Step(input.BtnA, 0)
	_ = host.Step(0, 0)
	if g.mem.entryCount != 1 || g.mem.usedBlocks != 6 || g.mem.freeBlocks != 119 {
		t.Fatalf("after delete: count=%d used=%d free=%d, want 1/6/119",
			g.mem.entryCount, g.mem.usedBlocks, g.mem.freeBlocks)
	}

	// Format all -> confirm with A.
	_ = host.Step(input.BtnC, 0)
	_ = host.Step(0, 0)
	if g.memConfirm != memConfirmFormat {
		t.Fatalf("memConfirm = %d, want memConfirmFormat", g.memConfirm)
	}
	_ = host.Step(input.BtnA, 0)
	_ = host.Step(0, 0)
	if g.mem.entryCount != 0 || g.mem.usedBlocks != 0 || g.mem.freeBlocks != 125 {
		t.Fatalf("after format: count=%d used=%d free=%d, want 0/0/125",
			g.mem.entryCount, g.mem.usedBlocks, g.mem.freeBlocks)
	}

	// Verify formatted state persists across SRAM reload.
	savedSRAM := host.SRAMBytes()
	var g2 cdBIOSGame
	host2 := chibiten.NewHeadlessHost(&g2)
	host2.LoadSRAMBytes(savedSRAM)
	if err := host2.Step(0, 0); err != nil {
		t.Fatalf("Step reload: %v", err)
	}
	if g2.mem.entryCount != 0 || g2.mem.usedBlocks != 0 {
		t.Fatalf("formatted SRAM round-trip failed: count=%d used=%d", g2.mem.entryCount, g2.mem.usedBlocks)
	}
}

func TestCDBIOSWASMBuild(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "cdbios.wasm")
	cmd := exec.Command("go", "build", "-o", outPath, ".")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("GOOS=js GOARCH=wasm go build failed: %v\n%s", err, string(out))
	}
}

func TestCDBIOSBuildMegaDriveFitsBIOSBudget(t *testing.T) {
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build(TargetMegaDrive) failed: %v", err)
	}

	const (
		maxMainBIOSROM = 0x10000 // $000000-$00FFFF (512 B header + 63.5 KB Main UI code/rodata)
		maxWRAM        = 0x10000 // 64 KB Mega Drive WRAM
	)
	wramBytes := res.CheckResult.EstWRAMBytes
	t.Logf("cdbios Mega Drive build: ROM=%d B (limit %d B), WRAM=%d B (limit %d B)",
		len(res.ROM), maxMainBIOSROM, wramBytes, maxWRAM)

	if len(res.ROM) > maxMainBIOSROM {
		t.Fatalf("ROM size %d B exceeds 64 KB Main-CPU BIOS slot (%d B)", len(res.ROM), maxMainBIOSROM)
	}
	if wramBytes > maxWRAM {
		t.Fatalf("WRAM size %d B exceeds 64 KB limit (%d B)", wramBytes, maxWRAM)
	}

	bios, err := rom.BuildCleanRoomSegaCDBIOSWithUI(res.CompiledUnit)
	if err != nil {
		t.Fatalf("rom.BuildCleanRoomSegaCDBIOSWithUI failed: %v", err)
	}
	if len(bios) != rom.SegaCDBIOSExpectedSize {
		t.Fatalf("BIOS ROM size = %d, want %d", len(bios), rom.SegaCDBIOSExpectedSize)
	}
}
