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

//go:build !chibiten_md && !cdbios_directcolor

package main

import (
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/x/palette"
)

func cleanupIntroDesktopVDP() {}

func countSkyShades(rgba []byte) int {
	skyShades := make(map[rgbKey]struct{})
	for y := 0; y < chibiten.ScreenHeight; y += 8 {
		off := (y * chibiten.ScreenWidth) * 4
		skyShades[rgbKey{rgba[off], rgba[off+1], rgba[off+2]}] = struct{}{}
	}
	return len(skyShades)
}

func TestCDBIOSOption1PaletteIntroAndAutoTransition(t *testing.T) {
	cleanupDesktopVDP(t)
	audio.ResetTracks()
	audio.RegisterTrackWAV(2, track02WAV)

	var g cdBIOSGame
	host := chibiten.NewHeadlessHost(&g)

	// 1. Act 1 (frame 40): Deep space starfield + golden comet igniting the aurora from the horizon.
	for i := 0; i < 40; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step act 1 %d: %v", i, err)
		}
	}
	if g.activeScreen != screenIntro {
		t.Fatalf("frame 40: activeScreen = %d, want screenIntro", g.activeScreen)
	}
	if !g.bgmPlaying {
		t.Fatal("expected BIOS BGM to be playing continuously during screenIntro")
	}
	if !palette.IsShadowHighlightEnabled() {
		t.Fatal("expected Shadow/Highlight mode enabled during Option 1 screenIntro")
	}
	act1Shades := countSkyShades(host.VDP.FrameRGBA[:])
	t.Logf("Act 1 (frame 40) horizon-ignited aurora backdrop shades: %d", act1Shades)
	if act1Shades < 5 {
		t.Fatalf("expected horizon aurora ignition (>= 5 shades at frame 40), got %d", act1Shades)
	}

	// 2. Beat 3 (frame 250): Cat-Girl Paprika + "CHIBITEN" arrived, wavy rainbow + Highlight glint.
	for i := 40; i < 250; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step beat 3 %d: %v", i, err)
		}
	}
	if g.activeScreen != screenIntro {
		t.Fatalf("frame 250: activeScreen = %d, want screenIntro", g.activeScreen)
	}
	act2Shades := countSkyShades(host.VDP.FrameRGBA[:])
	t.Logf("Beat 3 (frame 250) wavy rainbow + twilight backdrop shades: %d", act2Shades)
	if act2Shades < 9 {
		t.Fatalf("expected rich wavy rainbow + twilight gradient (>= 9 shades), got %d", act2Shades)
	}

	// Verify full-frame distinct color count exceeds single-frame 64-color limit thanks to
	// HBlank multi-band palette swaps + Shadow/Highlight compositing.
	peakColors := 0
	for i := 250; i < 268; i++ {
		frameColors := make(map[rgbKey]struct{})
		for y := 0; y < chibiten.ScreenHeight; y++ {
			for x := 0; x < chibiten.ScreenWidth; x++ {
				off := (y*chibiten.ScreenWidth + x) * 4
				frameColors[rgbKey{
					host.VDP.FrameRGBA[off],
					host.VDP.FrameRGBA[off+1],
					host.VDP.FrameRGBA[off+2],
				}] = struct{}{}
			}
		}
		if len(frameColors) > peakColors {
			peakColors = len(frameColors)
		}
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step beat 3 sweep %d: %v", i, err)
		}
	}
	t.Logf("Beat 3 (frames 250..267) peak single-frame distinct RGB colors: %d", peakColors)
	if peakColors <= 64 {
		t.Fatalf("expected > 64 distinct colors in a single frame from x/palette HBlank + Shadow/Highlight, got %d", peakColors)
	}

	// 3. Snapshot frame 268 and advance to frame 320 (Beat 4): verify aurora calm-down
	// and Window menu glide-up actively animate across the 320x224 frame.
	snap150 := host.VDP.FrameRGBA
	for i := 268; i < 320; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step beat 4 %d: %v", i, err)
		}
	}
	if g.activeScreen != screenIntro {
		t.Fatalf("frame 320: activeScreen = %d, want screenIntro", g.activeScreen)
	}
	if !g.intro.homeWinPopulated {
		t.Fatal("expected PlaneWindow Home menu pre-populated by frame 320")
	}
	changed := 0
	for i := 0; i < len(snap150); i += 4 {
		if host.VDP.FrameRGBA[i] != snap150[i] ||
			host.VDP.FrameRGBA[i+1] != snap150[i+1] ||
			host.VDP.FrameRGBA[i+2] != snap150[i+2] {
			changed++
		}
	}
	t.Logf("Option A intro changed pixels (frame 268 -> 320): %d", changed)
	if changed < 5000 {
		t.Fatalf("expected rich 60 FPS aurora + sweep + menu glide animation, got only %d changed pixels", changed)
	}

	// 4. Advance past Bar 4 downbeat (frame 327) and verify seamless auto-transition into screenHome
	// without triggering a full screenDirty redraw.
	for i := 320; i < int(introDurationFrames)+2; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step intro end %d: %v", i, err)
		}
	}
	if g.activeScreen != screenHome {
		t.Fatalf("expected automatic transition to screenHome after %d frames, got %d", introDurationFrames, g.activeScreen)
	}
	if !g.homeDrawn {
		t.Fatal("expected homeDrawn == true after seamless intro handoff")
	}
	if !g.bgmPlaying {
		t.Fatal("expected BIOS BGM to continue seamlessly into screenHome")
	}
	if !palette.IsShadowHighlightEnabled() {
		t.Fatal("expected Shadow/Highlight to remain active on screenHome")
	}

	// 5. Verify cursor movement on screenHome updates cleanly via minimal-diff path.
	if err := host.Step(input.BtnDown, 0); err != nil {
		t.Fatalf("Step home Down: %v", err)
	}
	if g.homeCursor != homeOptPlayer || g.prevHomeCursor != homeOptPlayer {
		t.Fatalf("after Down: homeCursor=%d prevHomeCursor=%d, want %d", g.homeCursor, g.prevHomeCursor, homeOptPlayer)
	}
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step home release: %v", err)
	}
	if err := host.Step(input.BtnUp, 0); err != nil {
		t.Fatalf("Step home Up: %v", err)
	}
	if g.homeCursor != homeOptBoot || g.prevHomeCursor != homeOptBoot {
		t.Fatalf("after Up: homeCursor=%d prevHomeCursor=%d, want %d", g.homeCursor, g.prevHomeCursor, homeOptBoot)
	}
}

func TestCDBIOSIntroBeat2NoHaloWrapAndCleanSkip(t *testing.T) {
	cleanupDesktopVDP(t)
	audio.ResetTracks()
	audio.RegisterTrackWAV(2, track02WAV)

	// 1. Verify Beat 2 entry (introFrame 164..166) has zero mod-256 halo wrap pixels
	// leaking at y=124..135, x=56..120 (below the rainbow).
	var g cdBIOSGame
	host := chibiten.NewHeadlessHost(&g)
	for i := 0; i <= int(introAct2Start)+2; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}
		if i >= int(introAct2Start) && i <= int(introAct2Start)+2 {
			for y := 124; y < 136; y++ {
				bgOff := (y * chibiten.ScreenWidth) * 4
				bgR := host.VDP.FrameRGBA[bgOff]
				bgG := host.VDP.FrameRGBA[bgOff+1]
				bgB := host.VDP.FrameRGBA[bgOff+2]
				for x := 56; x < 120; x++ {
					off := (y*chibiten.ScreenWidth + x) * 4
					r := host.VDP.FrameRGBA[off]
					gr := host.VDP.FrameRGBA[off+1]
					b := host.VDP.FrameRGBA[off+2]
					// Ignore single-pixel background stars; catch any warm gold/halo pixels (R > 160, G > 140, B < 160).
					if (r != bgR || gr != bgG || b != bgB) && r > 160 && gr > 140 && b < 160 {
						t.Fatalf("Beat 2 frame %d: halo wrap artifact pixel RGB(%d,%d,%d) at (%d,%d)", i, r, gr, b, x, y)
					}
				}
			}
		}
	}

	// 2. Verify skipping mid-Beat-1 cleanly finishes rainbow + Window within biosIntroFrames
	// without emitting S/H menu bars while seamlessHome is still settling.
	var g2 cdBIOSGame
	host2 := chibiten.NewHeadlessHost(&g2)
	for i := 0; i < 40; i++ {
		if err := host2.Step(0, 0); err != nil {
			t.Fatalf("Step skip setup %d: %v", i, err)
		}
	}
	if err := host2.Step(input.BtnStart, 0); err != nil {
		t.Fatalf("Step Start skip: %v", err)
	}
	if g2.activeScreen != screenHome {
		t.Fatalf("activeScreen = %d, want screenHome", g2.activeScreen)
	}
	if g2.seamlessHome {
		// While Window is still hidden, row 20 (y=162, x=108) must NOT be brightened by an orphaned Highlight bar.
		hiOff := (162*chibiten.ScreenWidth + 108) * 4
		shOff := (170*chibiten.ScreenWidth + 108) * 4
		hiSum := int(host2.VDP.FrameRGBA[hiOff]) + int(host2.VDP.FrameRGBA[hiOff+1]) + int(host2.VDP.FrameRGBA[hiOff+2])
		shSum := int(host2.VDP.FrameRGBA[shOff]) + int(host2.VDP.FrameRGBA[shOff+1]) + int(host2.VDP.FrameRGBA[shOff+2])
		if hiSum > shSum+80 {
			t.Fatalf("orphaned Highlight bar rendered while seamlessHome settling (hiSum=%d shSum=%d)", hiSum, shSum)
		}
	}
	for i := 0; i < biosIntroFrames; i++ {
		if err := host2.Step(0, 0); err != nil {
			t.Fatalf("Step skip settle %d: %v", i, err)
		}
	}
	if g2.seamlessHome || g2.intro.rainbowCols != 40 || !g2.intro.homeWinPopulated {
		t.Fatalf("skip did not finish cleanly within %d frames: seamless=%v rainbowCols=%d winPop=%v",
			biosIntroFrames, g2.seamlessHome, g2.intro.rainbowCols, g2.intro.homeWinPopulated)
	}
}

func TestCDBIOSIgnoreHomeInputDuringSettleAndClearOnSwitch(t *testing.T) {
	cleanupDesktopVDP(t)
	audio.ResetTracks()
	audio.RegisterTrackWAV(2, track02WAV)

	var g cdBIOSGame
	host := chibiten.NewHeadlessHost(&g)
	for i := 0; i < 40; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step setup %d: %v", i, err)
		}
	}
	if err := host.Step(input.BtnStart, 0); err != nil {
		t.Fatalf("Step Start skip: %v", err)
	}
	if g.activeScreen != screenHome || !g.seamlessHome {
		t.Fatalf("after mid-intro skip: activeScreen=%d seamlessHome=%v, want screenHome/true",
			g.activeScreen, g.seamlessHome)
	}

	// Home input while seamlessHome is settling must be ignored (no ghost cursor, no premature boot/switch).
	for _, btn := range []input.Button{0, input.BtnDown, 0, input.BtnA, 0, input.BtnStart, 0} {
		if err := host.Step(btn, 0); err != nil {
			t.Fatalf("Step during settle btn=%d: %v", btn, err)
		}
		if g.homeCursor != homeOptBoot {
			t.Fatalf("homeCursor changed to %d while seamlessHome settling", g.homeCursor)
		}
		if g.activeScreen != screenHome || g.bootPending {
			t.Fatalf("unexpected screen switch/boot while settling: activeScreen=%d bootPending=%v",
				g.activeScreen, g.bootPending)
		}
	}

	// Finish settling, then verify Home input works cleanly with matching cursor state.
	for i := 0; i < biosIntroFrames; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step settle %d: %v", i, err)
		}
	}
	if g.seamlessHome || !g.homeDrawn || g.homeCursor != homeOptBoot || g.prevHomeCursor != homeOptBoot {
		t.Fatalf("post-settle state mismatch: seamless=%v drawn=%v cur=%d prev=%d",
			g.seamlessHome, g.homeDrawn, g.homeCursor, g.prevHomeCursor)
	}
	if err := host.Step(input.BtnDown, 0); err != nil {
		t.Fatalf("Step Down after settle: %v", err)
	}
	if g.homeCursor != homeOptPlayer || g.prevHomeCursor != homeOptPlayer {
		t.Fatalf("after settle Down: cur=%d prev=%d, want %d", g.homeCursor, g.prevHomeCursor, homeOptPlayer)
	}

	// Verify switchScreen defensively clears seamlessHome.
	g.seamlessHome = true
	g.switchScreen(screenCDPlayer)
	if g.seamlessHome {
		t.Fatal("expected switchScreen to clear seamlessHome")
	}
}
