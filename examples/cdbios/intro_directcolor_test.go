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

//go:build !chibiten_md && cdbios_directcolor

package main

import (
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/x/directcolor"
)

func cleanupIntroDesktopVDP() {
	directcolor.ClearOverlay()
}

func TestCDBIOS512ColorIntroAndAutoTransition(t *testing.T) {
	cleanupDesktopVDP(t)
	audio.ResetTracks()
	audio.RegisterTrackWAV(2, track02WAV)

	var g cdBIOSGame
	host := chibiten.NewHeadlessHost(&g)

	// Step to peak frame (introFrame ~ 60) where diagonal light sweep gleams over emblem.
	for i := 0; i < 60; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step intro %d: %v", i, err)
		}
	}
	if g.activeScreen != screenIntro {
		t.Fatalf("frame 60: activeScreen = %d, want screenIntro", g.activeScreen)
	}
	if !g.bgmPlaying {
		t.Fatal("expected BIOS BGM to be playing continuously during screenIntro")
	}

	// Count unique RGB colors inside the 128-line direct-color band (y = 48..175).
	bandColors := make(map[rgbKey]struct{})
	for y := int(introStartLine); y < int(introStartLine+introLineCount); y++ {
		for x := 0; x < chibiten.ScreenWidth; x++ {
			off := (y*chibiten.ScreenWidth + x) * 4
			bandColors[rgbKey{
				host.VDP.FrameRGBA[off],
				host.VDP.FrameRGBA[off+1],
				host.VDP.FrameRGBA[off+2],
			}] = struct{}{}
		}
	}
	t.Logf("512-color intro unique RGB333 colors in scanlines 48..175: %d", len(bandColors))
	if len(bandColors) <= 64 {
		t.Fatalf("expected > 64 unique RGB333 colors in 512-color intro band, got %d", len(bandColors))
	}

	// Verify hybrid 320px VDP top header (0..47) and bottom footer (176..223) stay intact.
	countNonBackdrop := func(y0, y1 int) int {
		bgR := host.VDP.FrameRGBA[0]
		bgG := host.VDP.FrameRGBA[1]
		bgB := host.VDP.FrameRGBA[2]
		n := 0
		for y := y0; y < y1; y++ {
			for x := 0; x < chibiten.ScreenWidth; x++ {
				off := (y*chibiten.ScreenWidth + x) * 4
				if host.VDP.FrameRGBA[off] != bgR || host.VDP.FrameRGBA[off+1] != bgG || host.VDP.FrameRGBA[off+2] != bgB {
					n++
				}
			}
		}
		return n
	}
	topNonBg := countNonBackdrop(0, int(introStartLine))
	botNonBg := countNonBackdrop(int(introStartLine+introLineCount), chibiten.ScreenHeight)
	if topNonBg < 200 {
		t.Fatalf("expected crisp 320px VDP header in scanlines 0..47, got only %d non-backdrop pixels", topNonBg)
	}
	if botNonBg < 200 {
		t.Fatalf("expected crisp 320px VDP footer in scanlines 176..223, got only %d non-backdrop pixels", botNonBg)
	}

	// Snapshot peak frame and advance to frame 145: verify aurora & specular sweep animate.
	snapPeak := host.VDP.FrameRGBA
	for i := 60; i < 145; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step intro %d: %v", i, err)
		}
	}
	if g.activeScreen != screenIntro {
		t.Fatalf("frame 145: activeScreen = %d, want screenIntro", g.activeScreen)
	}
	changed := 0
	for y := int(introStartLine); y < int(introStartLine+introLineCount); y++ {
		for x := 0; x < chibiten.ScreenWidth; x++ {
			off := (y*chibiten.ScreenWidth + x) * 4
			if host.VDP.FrameRGBA[off] != snapPeak[off] ||
				host.VDP.FrameRGBA[off+1] != snapPeak[off+1] ||
				host.VDP.FrameRGBA[off+2] != snapPeak[off+2] {
				changed++
			}
		}
	}
	if changed < 2000 {
		t.Fatalf("expected active aurora + specular sweep animation, got only %d changed pixels", changed)
	}

	// Advance past introDurationFrames (210) and verify automatic transition to screenHome.
	for i := 145; i < int(introDurationFrames)+2; i++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step intro end %d: %v", i, err)
		}
	}
	if g.activeScreen != screenHome {
		t.Fatalf("expected automatic transition to screenHome after %d frames, got %d", introDurationFrames, g.activeScreen)
	}
	if !g.bgmPlaying {
		t.Fatal("expected BIOS BGM to continue seamlessly into screenHome")
	}
}
