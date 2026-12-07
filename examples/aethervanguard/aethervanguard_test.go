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

//go:build !chibiten_md && !chibiten_scd_sub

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
	"github.com/danicat/chibiten/target"
)

func TestAetherVanguardProgression600Frames(t *testing.T) {
	if err := target.SetDesktopTarget("scd"); err != nil {
		t.Fatalf("SetDesktopTarget(scd): %v", err)
	}
	audio.ResetTracks()
	audio.RegisterTrackWAV(2, track02WAV)
	audio.RegisterTrackWAV(3, track03WAV)
	audio.RegisterTrackWAV(4, track04WAV)
	disc.SetRootDir("data")

	var g aetherGame
	host := chibiten.NewHeadlessHost(&g)

	// Frame 0: Title screen initializes, loads default high scores, plays Track 02.
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 0: %v", err)
	}
	if g.state != stateTitle {
		t.Fatalf("initial state = %d, want stateTitle", g.state)
	}
	if audio.CurrentTrack() != trackTitle || audio.GetTrackState() != audio.TrackPlaying {
		t.Fatalf("title track = (%d, %d), want (%d, Playing)", audio.CurrentTrack(), audio.GetTrackState(), trackTitle)
	}

	// Verify Title screen rendered non-black pixels.
	nonBlack := 0
	for i := 0; i < len(host.VDP.FrameRGBA); i += 4 {
		if host.VDP.FrameRGBA[i] != 0 || host.VDP.FrameRGBA[i+1] != 0 || host.VDP.FrameRGBA[i+2] != 0 {
			nonBlack++
		}
	}
	if nonBlack < 1000 {
		t.Fatalf("title frame has only %d non-black pixels, want >= 1000", nonBlack)
	}

	// Press Start -> Stage 1 loads disc.Arena assets + RF5C164 PCM BEFORE starting Track 03.
	if err := host.Step(input.BtnStart, 0); err != nil {
		t.Fatalf("Step Start: %v", err)
	}
	if g.state != stateStage1 {
		t.Fatalf("state after Start = %d, want stateStage1", g.state)
	}
	if !g.stageLoaded {
		t.Fatal("expected STAGE1.DAT, TRENCH.DAT, BOSS.DAT to load via disc.Arena")
	}
	if !g.pcmLoaded {
		t.Fatal("expected SFX_PCM.BIN to upload to RF5C164 Wave RAM")
	}
	if audio.CurrentTrack() != trackStage1 || audio.GetTrackState() != audio.TrackPlaying {
		t.Fatalf("stage 1 track = (%d, %d), want (%d, Playing)", audio.CurrentTrack(), audio.GetTrackState(), trackStage1)
	}

	// Drive 600 frames of automated combat: track enemies, siphon a weapon, clear Stage 1.
	sawBossWarning := false
	sawBoss := false
	for frame := 0; frame < 600; frame++ {
		var btn input.Button

		// Keep ship safe from damage during deterministic progression test.
		g.invulnTimer = 10

		if g.state == stateStage1 || g.state == stateBoss {
			btn |= input.BtnA
			// Align Y with the nearest active target so bullets and Siphon Drone hit reliably.
			tx, ty, ok := g.nearestHostile(g.playerX, g.playerY)
			if ok {
				_ = tx
				if ty > g.playerY+8 {
					btn |= input.BtnDown
				} else if ty < g.playerY+4 {
					btn |= input.BtnUp
				}
				// Launch Siphon Drone when docked and we haven't stolen a weapon yet.
				if g.siphonSteals == 0 && g.drone.state == droneDocked && frame%25 == 0 {
					btn |= input.BtnB
				}
			}
		}

		if err := host.Step(btn, 0); err != nil {
			t.Fatalf("Step frame %d: %v", frame, err)
		}
		if g.state == stateBossWarning {
			sawBossWarning = true
		}
		if g.state == stateBoss {
			sawBoss = true
		}
	}

	if g.siphonSteals == 0 {
		t.Fatal("expected Siphon Drone to steal at least one enemy weapon during Stage 1")
	}
	if g.pcmPlayCount == 0 {
		t.Fatal("expected RF5C164 PCM SFX to be triggered during combat")
	}
	if g.score == 0 {
		t.Fatal("expected non-zero score after Stage 1 combat")
	}

	// Continue combat until Dreadnought Boss is reached and defeated (capped for determinism).
	for frame := 0; frame < 1200 && !g.bossDefeated; frame++ {
		btn := input.BtnA
		g.invulnTimer = 10
		if _, ty, ok := g.nearestHostile(g.playerX, g.playerY); ok {
			if ty > g.playerY+10 {
				btn |= input.BtnDown
			} else if ty < g.playerY+6 {
				btn |= input.BtnUp
			}
		}
		if err := host.Step(btn, 0); err != nil {
			t.Fatalf("Boss step %d: %v", frame, err)
		}
		if g.state == stateBossWarning {
			sawBossWarning = true
		}
		if g.state == stateBoss {
			sawBoss = true
			if audio.CurrentTrack() != trackBoss {
				t.Fatalf("boss track = %d, want %d", audio.CurrentTrack(), trackBoss)
			}
		}
	}

	if !sawBossWarning || !sawBoss {
		t.Fatalf("boss progression incomplete: sawBossWarning=%v sawBoss=%v state=%d wave=%d",
			sawBossWarning, sawBoss, g.state, g.wave)
	}
	if !g.bossDefeated {
		t.Fatalf("expected Dreadnought Boss to be defeated (coreHP=%d)", g.boss.coreHP)
	}
	if g.state != stateVictory {
		t.Fatalf("state after boss defeat = %d, want stateVictory", g.state)
	}
	if !g.sramSaved {
		t.Fatal("expected new high score to be saved to Backup RAM (_BURAM)")
	}

	// Verify Backup RAM / SRAM round-trip into a fresh game instance.
	finalScore := g.score
	savedSRAM := host.SRAMBytes()
	var g2 aetherGame
	host2 := chibiten.NewHeadlessHost(&g2)
	host2.LoadSRAMBytes(savedSRAM)
	if err := host2.Step(0, 0); err != nil {
		t.Fatalf("Step reload: %v", err)
	}
	found := false
	for i := 0; i < maxHighScores; i++ {
		if g2.highScores[i].score == finalScore {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("SRAM round-trip missing saved score %d in table %+v", finalScore, g2.highScores)
	}
}

func TestAetherVanguardBuildSegaCDISOAndCUE(t *testing.T) {
	m, err := compiler.LoadManifest(".")
	if err != nil {
		t.Fatalf("LoadManifest(.): %v", err)
	}
	if m == nil {
		t.Fatal("expected chibiten.toml manifest to load")
	}

	outISO := filepath.Join(t.TempDir(), "aethervanguard.iso")
	res, err := compiler.BuildToFile(compiler.BuildConfig{
		Target:            compiler.TargetSegaCD,
		SegaCDLayout:      m.SegaCD.Layout,
		SegaCDDataDir:     m.SegaCD.DataDir,
		SegaCDAudioTracks: m.SegaCD.AudioTracks,
		SegaCDSubPackage:  m.SegaCD.SubPackage,
		Region:            m.Region,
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
	for _, name := range []string{"MAIN.BIN", "SFX_PCM.BIN", "TRENCH.DAT", "BOSS.DAT", "STAGE1.DAT"} {
		data, err := parsed.ReadFile(name)
		if err != nil || len(data) == 0 {
			t.Fatalf("ISO missing or empty %s: err=%v len=%d", name, err, len(data))
		}
	}

	cueBytes, err := os.ReadFile(res.CUEPath)
	if err != nil {
		t.Fatalf("read CUE %q: %v", res.CUEPath, err)
	}
	cue := string(cueBytes)
	for _, want := range []string{
		`FILE "aethervanguard.iso" BINARY`,
		"TRACK 01 MODE1/2048",
		"TRACK 02 AUDIO",
		"TRACK 03 AUDIO",
		"TRACK 04 AUDIO",
	} {
		if !strings.Contains(cue, want) {
			t.Fatalf("CUE missing %q:\n%s", want, cue)
		}
	}
}
