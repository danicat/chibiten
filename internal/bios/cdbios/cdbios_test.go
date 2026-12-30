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
	"github.com/danicat/chibiten/x/palette"
)

const biosIntroFrames = 32

type rgbKey struct{ r, g, b uint8 }

func cleanupDesktopVDP(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		cleanupIntroDesktopVDP()
		palette.ClearRasterTable(nil)
		palette.SetShadowHighlight(nil, false)
	})
}

func skipIntroToHome(t *testing.T, host *chibiten.HeadlessHost, g *cdBIOSGame) {
	t.Helper()
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step boot intro: %v", err)
	}
	if g.activeScreen != screenIntro {
		t.Fatalf("activeScreen = %d, want screenIntro", g.activeScreen)
	}
	if err := host.Step(input.BtnStart, 0); err != nil {
		t.Fatalf("Step skip intro: %v", err)
	}
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step release Start: %v", err)
	}
	if g.activeScreen != screenHome {
		t.Fatalf("activeScreen = %d, want screenHome after Start skip", g.activeScreen)
	}
}

func TestCDBIOSHeadlessScreens(t *testing.T) {
	cleanupDesktopVDP(t)
	audio.ResetTracks()
	audio.RegisterTrackWAV(2, track02WAV)

	var g cdBIOSGame
	host := chibiten.NewHeadlessHost(&g)

	// Boot enters screenIntro, then Start transitions cleanly into screenHome.
	skipIntroToHome(t, host, &g)

	// Let the 64-frame logo warp settle so the full 3-palette Chibiten logo sits centered.
	for i := 0; i < biosIntroFrames; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step home settle %d: %v", i, err)
		}
	}

	// Verify non-blank logo pixels and multi-color palette output inside logo area.
	colors := make(map[rgbKey]struct{})
	nonBg := 0
	for y := 8; y < 136; y++ {
		bgOff := (y * chibiten.ScreenWidth) * 4
		bgR := host.VDP.FrameRGBA[bgOff]
		bgG := host.VDP.FrameRGBA[bgOff+1]
		bgB := host.VDP.FrameRGBA[bgOff+2]
		for x := 8; x < 312; x++ {
			off := (y*chibiten.ScreenWidth + x) * 4
			r := host.VDP.FrameRGBA[off]
			gr := host.VDP.FrameRGBA[off+1]
			b := host.VDP.FrameRGBA[off+2]
			colors[rgbKey{r, gr, b}] = struct{}{}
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

	// Navigate to CD PLAYER (Down + Start).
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

func TestCDBIOSIntroSkipButtons(t *testing.T) {
	buttons := []struct {
		name string
		btn  input.Button
	}{
		{"Start", input.BtnStart},
		{"A", input.BtnA},
		{"B", input.BtnB},
		{"C", input.BtnC},
	}
	for _, tc := range buttons {
		t.Run(tc.name, func(t *testing.T) {
			cleanupDesktopVDP(t)
			var g cdBIOSGame
			host := chibiten.NewHeadlessHost(&g)
			if err := host.Step(0, 0); err != nil {
				t.Fatalf("Step 0: %v", err)
			}
			if g.activeScreen != screenIntro {
				t.Fatalf("activeScreen = %d, want screenIntro", g.activeScreen)
			}
			if err := host.Step(tc.btn, 0); err != nil {
				t.Fatalf("Step %s: %v", tc.name, err)
			}
			if g.activeScreen != screenHome {
				t.Fatalf("after pressing %s: activeScreen = %d, want screenHome", tc.name, g.activeScreen)
			}
		})
	}
}

func TestCDBIOSMenuXPaletteAndDiscBootReset(t *testing.T) {
	cleanupDesktopVDP(t)
	audio.ResetTracks()
	audio.RegisterTrackWAV(2, track02WAV)

	var g cdBIOSGame
	host := chibiten.NewHeadlessHost(&g)
	skipIntroToHome(t, host, &g)

	// Let home screen settle.
	for i := 0; i < biosIntroFrames; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step home %d: %v", i, err)
		}
	}

	// 1. Verify Shadow/Highlight mode is enabled on screenHome.
	if !palette.IsShadowHighlightEnabled() {
		t.Fatal("expected palette.IsShadowHighlightEnabled() == true on screenHome")
	}

	// 2. Verify x/palette HBlank aurora gradient produces multiple distinct vertical backdrop shades along x=0.
	gradColors := make(map[rgbKey]struct{})
	for y := 0; y < chibiten.ScreenHeight; y += 8 {
		off := (y * chibiten.ScreenWidth) * 4
		gradColors[rgbKey{
			host.VDP.FrameRGBA[off],
			host.VDP.FrameRGBA[off+1],
			host.VDP.FrameRGBA[off+2],
		}] = struct{}{}
	}
	t.Logf("screenHome HBlank aurora gradient unique vertical backdrop shades: %d", len(gradColors))
	if len(gradColors) < 5 {
		t.Fatalf("expected rich x/palette HBlank aurora gradient (>= 5 shades), got %d", len(gradColors))
	}

	// 3. Verify Shadow/Highlight menu cursor highlight (row 20, y=162) is brighter than shadowed row 21 (y=170)
	// at empty space inside the centered menu pill (x=108, left of text).
	hiOff := (162*chibiten.ScreenWidth + 108) * 4
	shOff := (170*chibiten.ScreenWidth + 108) * 4
	hiSum := int(host.VDP.FrameRGBA[hiOff]) + int(host.VDP.FrameRGBA[hiOff+1]) + int(host.VDP.FrameRGBA[hiOff+2])
	shSum := int(host.VDP.FrameRGBA[shOff]) + int(host.VDP.FrameRGBA[shOff+1]) + int(host.VDP.FrameRGBA[shOff+2])
	if hiSum <= shSum+120 {
		t.Fatalf("expected active Highlight bar (sum=%d) markedly brighter than Shadow bar (sum=%d)", hiSum, shSum)
	}

	// 4. Verify prepareDiscBootVDP cleanly resets Direct Color, HBlank raster table, and Shadow/Highlight.
	var scr chibiten.Screen
	g.prepareDiscBootVDP(&scr)
	if palette.IsShadowHighlightEnabled() {
		t.Fatal("expected Shadow/Highlight disabled after prepareDiscBootVDP")
	}
	host.VDP.HighlightShadow = false
	host.VDP.RenderFrame()
	topR, topG, topB := host.VDP.FrameRGBA[0], host.VDP.FrameRGBA[1], host.VDP.FrameRGBA[2]
	midOff := (112 * chibiten.ScreenWidth) * 4
	if host.VDP.FrameRGBA[midOff] != topR || host.VDP.FrameRGBA[midOff+1] != topG || host.VDP.FrameRGBA[midOff+2] != topB {
		t.Fatalf("expected flat CRAM[0] backdrop after ClearRasterTable, got top=(%d,%d,%d) vs y=112=(%d,%d,%d)",
			topR, topG, topB, host.VDP.FrameRGBA[midOff], host.VDP.FrameRGBA[midOff+1], host.VDP.FrameRGBA[midOff+2])
	}
}

func TestCDBIOSFrame0SkipAndFailedBootMenuEffects(t *testing.T) {
	cleanupDesktopVDP(t)
	audio.ResetTracks()
	audio.RegisterTrackWAV(2, track02WAV)

	// 1. Frame-0 skip (Start held on first Update before Draw/initVDP has run) must
	// still initialize HBlank aurora + Shadow/Highlight and draw the Home menu cleanly.
	var g cdBIOSGame
	host := chibiten.NewHeadlessHost(&g)
	if err := host.Step(input.BtnStart, 0); err != nil {
		t.Fatalf("Step frame-0 Start: %v", err)
	}
	if g.activeScreen != screenHome {
		t.Fatalf("frame-0 skip: activeScreen = %d, want screenHome", g.activeScreen)
	}
	if g.seamlessHome {
		t.Fatal("frame-0 skip: expected seamlessHome == false when skipping before VDP init")
	}
	if !g.menuEffectsOn || !palette.IsShadowHighlightEnabled() {
		t.Fatalf("frame-0 skip: expected menuEffectsOn=true and S/H enabled, got menuEffectsOn=%v sh=%v",
			g.menuEffectsOn, palette.IsShadowHighlightEnabled())
	}
	if !g.homeDrawn || !g.bgmPlaying {
		t.Fatalf("frame-0 skip: expected homeDrawn=true bgmPlaying=true, got %v/%v", g.homeDrawn, g.bgmPlaying)
	}
	gradColors := make(map[rgbKey]struct{})
	for y := 0; y < chibiten.ScreenHeight; y += 8 {
		off := (y * chibiten.ScreenWidth) * 4
		gradColors[rgbKey{host.VDP.FrameRGBA[off], host.VDP.FrameRGBA[off+1], host.VDP.FrameRGBA[off+2]}] = struct{}{}
	}
	if len(gradColors) < 5 {
		t.Fatalf("frame-0 skip: expected HBlank aurora gradient (>= 5 shades), got %d", len(gradColors))
	}

	// 2. Failed disc boot must re-arm HBlank aurora and Shadow/Highlight.
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step release Start: %v", err)
	}
	if err := host.Step(input.BtnA, 0); err != nil {
		t.Fatalf("Step failed BOOT DISC: %v", err)
	}
	if g.bootNotice == 0 {
		t.Fatal("expected bootNotice set after failed disc boot")
	}
	if !g.menuEffectsOn || !palette.IsShadowHighlightEnabled() {
		t.Fatalf("after failed boot: expected menuEffectsOn=true and S/H enabled, got menuEffectsOn=%v sh=%v",
			g.menuEffectsOn, palette.IsShadowHighlightEnabled())
	}
	gradColors = make(map[rgbKey]struct{})
	for y := 0; y < chibiten.ScreenHeight; y += 8 {
		off := (y * chibiten.ScreenWidth) * 4
		gradColors[rgbKey{host.VDP.FrameRGBA[off], host.VDP.FrameRGBA[off+1], host.VDP.FrameRGBA[off+2]}] = struct{}{}
	}
	if len(gradColors) < 5 {
		t.Fatalf("after failed boot: expected HBlank aurora gradient (>= 5 shades), got %d", len(gradColors))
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
	const (
		maxMainBIOSROM = 0x10000 // $000000-$00FFFF (512 B header + 63.5 KB Main UI code/rodata)
		maxWRAM        = 0x10000 // 64 KB Mega Drive WRAM
	)

	variants := []struct {
		name       string
		buildFlags []string
	}{
		{
			name: "default_option1_palette",
		},
		{
			name:       "optin_option2_directcolor",
			buildFlags: []string{"-tags=chibiten_md,chibiten_console,chibiten_target_md,chibiten_cpu_m68k,cdbios_directcolor"},
		},
	}

	for _, tc := range variants {
		t.Run(tc.name, func(t *testing.T) {
			res, err := compiler.Build(compiler.BuildConfig{
				Target:     compiler.TargetMegaDrive,
				BuildFlags: tc.buildFlags,
			}, ".")
			if err != nil {
				t.Fatalf("compiler.Build(%s) failed: %v", tc.name, err)
			}

			wramBytes := res.CheckResult.EstWRAMBytes
			cu := res.CompiledUnit
			t.Logf("cdbios Mega Drive build (%s): code=%d rodata=%d data=%d total=%d (limit 64256 B), WRAM=%d B (limit %d B)",
				tc.name, len(cu.Code), len(cu.Rodata), len(cu.Data), len(cu.Code)+len(cu.Rodata)+len(cu.Data), wramBytes, maxWRAM)

			if len(res.ROM) > maxMainBIOSROM {
				t.Fatalf("%s: ROM size %d B exceeds 64 KB Main-CPU BIOS slot (%d B)", tc.name, len(res.ROM), maxMainBIOSROM)
			}
			if wramBytes > maxWRAM {
				t.Fatalf("%s: WRAM size %d B exceeds 64 KB limit (%d B)", tc.name, wramBytes, maxWRAM)
			}

			bios, err := rom.BuildCleanRoomSegaCDBIOSWithUI(res.CompiledUnit)
			if err != nil {
				t.Fatalf("%s: rom.BuildCleanRoomSegaCDBIOSWithUI failed: %v", tc.name, err)
			}
			if len(bios) != rom.SegaCDBIOSExpectedSize {
				t.Fatalf("%s: BIOS ROM size = %d, want %d", tc.name, len(bios), rom.SegaCDBIOSExpectedSize)
			}
		})
	}
}
