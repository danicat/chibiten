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

	// 2. Act 2 (frame 150): Chibiten + "CHIBITEN" arrived, full Cyber-Pastel Aurora + twin-blade Highlight sweep.
	for i := 40; i < 150; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step act 2 %d: %v", i, err)
		}
	}
	if g.activeScreen != screenIntro {
		t.Fatalf("frame 150: activeScreen = %d, want screenIntro", g.activeScreen)
	}
	act2Shades := countSkyShades(host.VDP.FrameRGBA[:])
	t.Logf("Act 2 (frame 150) full Cyber-Pastel Aurora backdrop shades: %d", act2Shades)
	if act2Shades < 9 {
		t.Fatalf("expected rich Cyber-Pastel Aurora gradient (>= 9 shades), got %d", act2Shades)
	}

	// Verify full-frame distinct color count exceeds single-frame 64-color limit thanks to
	// HBlank multi-band palette swaps + Shadow/Highlight compositing.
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
	t.Logf("Act 2 (frame 150) distinct RGB colors: %d", len(frameColors))
	if len(frameColors) <= 64 {
		t.Fatalf("expected > 64 distinct colors from x/palette HBlank + Shadow/Highlight, got %d", len(frameColors))
	}

	// 3. Snapshot frame 150 and advance to frame 210 (Act 3): verify light-sweep, aurora calm-down,
	// and Window menu glide-up actively animate across the 320x224 frame.
	snap150 := host.VDP.FrameRGBA
	for i := 150; i < 210; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step act 3 %d: %v", i, err)
		}
	}
	if g.activeScreen != screenIntro {
		t.Fatalf("frame 210: activeScreen = %d, want screenIntro", g.activeScreen)
	}
	if !g.intro.homeWinPopulated {
		t.Fatal("expected PlaneWindow Home menu pre-populated by frame 210")
	}
	changed := 0
	for i := 0; i < len(snap150); i += 4 {
		if host.VDP.FrameRGBA[i] != snap150[i] ||
			host.VDP.FrameRGBA[i+1] != snap150[i+1] ||
			host.VDP.FrameRGBA[i+2] != snap150[i+2] {
			changed++
		}
	}
	t.Logf("Option A intro changed pixels (frame 150 -> 210): %d", changed)
	if changed < 5000 {
		t.Fatalf("expected rich 60 FPS aurora + sweep + menu glide animation, got only %d changed pixels", changed)
	}

	// 4. Advance to frame 242 and verify seamless auto-transition into screenHome
	// without triggering a full screenDirty redraw.
	for i := 210; i < int(introDurationFrames)+2; i++ {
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
