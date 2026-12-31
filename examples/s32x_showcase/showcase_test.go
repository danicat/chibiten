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

//go:build !chibiten_console

package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/examples/s32x_showcase/render"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/mdtest/libretro"
)

func TestS32XShowcaseDesktopAllActs(t *testing.T) {
	var app showcaseApp
	host := chibiten.NewHeadlessHostFrame(&app)
	defer app.Close()

	// Step through key frames in Act 0 (SplitBand+DREQ), Act 1 (Packed8),
	// Act 2 (Direct15), and Act 3 (RLE).
	targets := []uint32{
		5,
		render.Act0Frames + 5,
		render.Act0Frames + render.Act1Frames + 5,
		render.Act0Frames + render.Act1Frames + render.Act2Frames + 5,
	}
	for _, targetTick := range targets {
		for app.tick <= targetTick {
			if err := host.Step(0, 0); err != nil {
				t.Fatalf("Step(tick=%d): %v", app.tick, err)
			}
		}
	}

	if app.runner == nil {
		t.Fatal("expected s32x.HeadlessRunner to be initialized")
	}
	intm, ints := app.runner.DoorbellCounts()
	if intm != app.tick || ints != app.tick {
		t.Fatalf("doorbells (INTM=%d, INTS=%d), want (%d, %d)", intm, ints, app.tick, app.tick)
	}
	if got := app.runner.DREQTransferCount(); got != app.tick {
		t.Fatalf("DREQTransferCount = %d, want %d", got, app.tick)
	}
	if last := app.runner.LastFrame(); last.DREQOK != 1 {
		t.Fatalf("expected DREQOK=1 on Desktop lockstep runner, got %+v", last)
	}
	if host.Audio.PWM().Underruns() != 0 || host.Audio.PWM().Overruns() != 0 {
		t.Fatalf("expected 0 Desktop PWM underruns/overruns during 60 Hz playback, got under=%d over=%d",
			host.Audio.PWM().Underruns(), host.Audio.PWM().Overruns())
	}

	// Verify live Desktop Ebitengine AudioMixer produces active stereo PWM + FM + PSG audio.
	// Synthesize one frame (184 stereo PWM pairs at 11,025 Hz) and render from a fresh PCM slice.
	var synth render.PWMSynthState
	var pwmBuf [render.PWMFrameSamples]int16
	synth.SynthesizePWMFrame(app.tick, 0, &pwmBuf)
	host.Audio.PWM().Submit(pwmBuf[:])
	pcm := make([]int16, 735*2)
	host.Audio.RenderPCM16(pcm)
	var sumSqL, sumSqR float64
	for i := 0; i < 735; i++ {
		l := float64(pcm[i*2]) / 32768.0
		r := float64(pcm[i*2+1]) / 32768.0
		sumSqL += l * l
		sumSqR += r * r
	}
	rmsL := math.Sqrt(sumSqL / 735.0)
	rmsR := math.Sqrt(sumSqR / 735.0)
	t.Logf("Desktop showcase audio: RMS_L=%.5f RMS_R=%.5f", rmsL, rmsR)
	if rmsL < 0.05 || rmsR < 0.05 {
		t.Fatalf("expected active Desktop stereo PWM+FM+PSG RMS >= 0.05, got L=%.5f R=%.5f", rmsL, rmsR)
	}
}

func TestS32XShowcaseBuildAndVerify(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	repoRoot := filepath.Clean(filepath.Join(wd, "..", ".."))

	if _, err := compiler.Check32XMulti(compiler.S32XMultiCheckConfig{
		Dir:           repoRoot,
		MainPackage:   "./examples/s32x_showcase/main68k",
		MasterPackage: "./examples/s32x_showcase/master",
		SlavePackage:  "./examples/s32x_showcase/slave",
	}); err != nil {
		t.Fatalf("Check32XMulti: %v", err)
	}

	res, err := compiler.Build(compiler.BuildConfig{
		Target:            compiler.Target32X,
		S32XMode:          compiler.S32XModeMultiCPU,
		S32XMainPackage:   "./examples/s32x_showcase/main68k",
		S32XMasterPackage: "./examples/s32x_showcase/master",
		S32XSlavePackage:  "./examples/s32x_showcase/slave",
		Dir:               repoRoot,
		Title:             "CHIBITEN 32X SHOWCASE",
	})
	if err != nil {
		t.Fatalf("compiler.Build(32x showcase): %v", err)
	}

	if !libretro.Supported() || libretro.Default32XCorePath() == "" {
		t.Skip("picodrive_libretro not available")
	}
	romPath := filepath.Join(t.TempDir(), "s32x_showcase.32x")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatalf("write ROM: %v", err)
	}

	const verifyFrames = 1560
	rep, err := libretro.Run(libretro.Config{
		ContentPath:   romPath,
		Frames:        verifyFrames,
		CaptureFrames: []int{60, 460, 780, 1080, 1520},
	})
	if err != nil {
		t.Fatalf("libretro.Run: %v", err)
	}
	if rep.NonBlackFrames < verifyFrames-30 {
		t.Fatalf("expected animated non-black frames, got %d/%d", rep.NonBlackFrames, rep.FramesRun)
	}
	t.Logf("PicoDrive showcase audio: RMS=%.5f peak=%.5f active=%d/%d dropouts=%d uniqueFrames=%d",
		rep.AudioRMS, rep.AudioPeak, rep.AudioActiveFrames, rep.FramesRun, rep.AudioDropoutFrames, rep.UniqueFrames)
	if rep.AudioRMS < 0.05 {
		t.Fatalf("expected active stereo PWM+FM+PSG audio RMS >= 0.05, got %.5f", rep.AudioRMS)
	}
	if rep.AudioDropoutFrames != 0 {
		t.Fatalf("expected 0 audio dropout frames, got %d", rep.AudioDropoutFrames)
	}
	// Direct Color act produces far more than Genesis's 61-color limit.
	if rep.UniqueColorsPeak <= 500 {
		t.Fatalf("expected >500 peak colors from 32X Direct15 VDP, got %d", rep.UniqueColorsPeak)
	}
	if rep.UniqueFrames < 100 {
		t.Fatalf("expected smooth animation (>=100 unique frames), got %d", rep.UniqueFrames)
	}

	// Verify Act 0 Dual SH-2 Split-Band + DREQ OK badge on both initial boot
	// (frame 60) and after wrapping from Act 3 ModeRLE back to Act 0 ModePacked8
	// (frame 1520), proving zero VDP mode-transition corruption.
	for _, cf := range []int{60, 1520} {
		img := rep.CapturedFrames[cf]
		if img == nil {
			t.Fatalf("missing captured frame %d", cf)
		}
		up := img.RGBAAt(80, 65)
		lo := img.RGBAAt(80, 155)
		badge := img.RGBAAt(223, 190)
		t.Logf("frame %d: upper=(%d,%d,%d) lower=(%d,%d,%d) dreqBadge=(%d,%d,%d)",
			cf, up.R, up.G, up.B, lo.R, lo.G, lo.B, badge.R, badge.G, badge.B)
		if up.R <= up.B {
			t.Fatalf("frame %d: expected warm Master SH-2 upper band (R > B), got RGBA(%d,%d,%d)", cf, up.R, up.G, up.B)
		}
		if lo.B <= lo.R {
			t.Fatalf("frame %d: expected cool Slave SH-2 lower band (B > R), got RGBA(%d,%d,%d)", cf, lo.R, lo.G, lo.B)
		}
		if badge.G < 200 || badge.R > 80 {
			t.Fatalf("frame %d: expected bright green DREQ OK badge at (223,190), got RGBA(%d,%d,%d)", cf, badge.R, badge.G, badge.B)
		}
	}
}
