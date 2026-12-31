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
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/examples/s32xcd_showcase/game"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/mdtest/libretro"
	"github.com/danicat/chibiten/internal/rom"
	"github.com/danicat/chibiten/s32x"
)

func TestDesktopStarbreaker32XCD(t *testing.T) {
	runner, err := s32x.NewHeadlessRunner[game.FrameState](
		s32x.Config{
			Plan: game.ShowcasePlan,
			Surface: s32x.SurfaceConfig{
				Mode:     s32x.ModePacked8,
				Width:    game.ScreenW,
				Height:   game.ScreenH,
				Priority: true,
			},
		},
		&desktopMainApp{},
		&desktopMasterApp{},
		&desktopSlaveApp{},
	)
	if err != nil {
		t.Fatalf("NewHeadlessRunner: %v", err)
	}
	defer runner.Close()

	// Step 90 frames with interactive D-Pad + Fire inputs.
	for i := 0; i < 90; i++ {
		var pad s32x.Button
		if i >= 10 && i < 30 {
			pad = s32x.BtnLeft | s32x.BtnA
		} else if i >= 40 && i < 60 {
			pad = s32x.BtnRight | s32x.BtnB
		}
		if err := runner.Step(pad, 0); err != nil {
			t.Fatalf("Step(%d): %v", i, err)
		}
		if err := runner.Surface().Flip(); err != nil {
			t.Fatalf("Flip(%d): %v", i, err)
		}
	}

	frame := runner.LastFrame()
	if frame.CDLoaded != 1 {
		t.Fatalf("expected CDLoaded=1 from STAGE1.BIN, got %d", frame.CDLoaded)
	}
	if frame.DREQOK != 1 {
		t.Fatalf("expected DREQOK=1, got %d", frame.DREQOK)
	}
	if frame.Score == 0 {
		t.Fatalf("expected positive score after plasma fire, got 0")
	}
}

func TestBuildAndVerifyStarbreaker32XCD(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	m, err := compiler.LoadManifest(wd)
	if err != nil {
		t.Fatalf("LoadManifest: %v", err)
	}
	if m == nil || m.Target != compiler.Target32XCD {
		t.Fatalf("expected chibiten.toml target=32xcd, got %+v", m)
	}

	outDir := t.TempDir()
	isoPath := filepath.Join(outDir, "s32xcd_showcase.iso")
	res, err := compiler.BuildToFile(compiler.BuildConfig{
		Target:            m.Target,
		Dir:               m.Dir,
		Title:             m.Title,
		Region:            m.Region,
		SegaCDRegion:      m.Region,
		SegaCDDataDir:     m.SegaCD.DataDir,
		SegaCDWordRAM:     m.SegaCD.WordRAM,
		SegaCDSubPackage:  m.SegaCD.SubPackage,
		S32XMode:          m.S32X.Mode,
		S32XMainPackage:   m.S32X.MainPackage,
		S32XMasterPackage: m.S32X.MasterPackage,
		S32XSlavePackage:  m.S32X.SlavePackage,
	}, isoPath)
	if err != nil {
		t.Fatalf("BuildToFile(-target 32xcd): %v", err)
	}
	t.Logf("Built 32X CD ISO=%d B, MAIN=%d B, SUB=%d B, SH2=%d B, SDRAM=%d/262144 B",
		len(res.ROM), res.MainBinSize, res.SubBinSize, res.SH2BinSize, res.SH2SDRAMBytes)
	if res.SubBinSize == 0 || res.SH2BinSize == 0 || res.MainBinSize == 0 {
		t.Fatalf("expected non-zero MAIN/SUB/SH2 binaries, got main=%d sub=%d sh2=%d",
			res.MainBinSize, res.SubBinSize, res.SH2BinSize)
	}
	if !libretro.Is32XContent(res.CUEPath) {
		t.Fatalf("expected libretro.Is32XContent(%q) == true", res.CUEPath)
	}

	if !libretro.Supported() {
		t.Skip("libretro requires cgo on darwin/linux")
	}
	pico := libretro.Default32XCorePath()
	gpgx := libretro.DefaultCorePath()
	if pico == "" || gpgx == "" {
		t.Skip("picodrive_libretro or genesis_plus_gx_libretro not installed")
	}

	biosDir := t.TempDir()
	cleanBIOS, err := rom.BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOS: %v", err)
	}
	for _, name := range []string{"bios_CD_U.bin", "bios_CD_E.bin", "bios_CD_J.bin"} {
		if err := os.WriteFile(filepath.Join(biosDir, name), cleanBIOS, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	// 1. Verify full 4-CPU 32X CD gameplay in PicoDrive (auto-selected core!).
	picoRep, err := libretro.Run(libretro.Config{
		SystemDir:     biosDir,
		ContentPath:   res.CUEPath,
		Frames:        480,
		CaptureFrames: []int{240, 480},
		Inputs: []libretro.InputEvent{
			{StartFrame: 200, EndFrame: 260, Buttons: libretro.ButtonLeft | libretro.ButtonA},
			{StartFrame: 280, EndFrame: 340, Buttons: libretro.ButtonRight | libretro.ButtonB},
			{StartFrame: 360, EndFrame: 370, Buttons: libretro.ButtonStart},
		},
	})
	if err != nil {
		t.Fatalf("PicoDrive verify failed: %v", err)
	}
	t.Logf("PicoDrive 32X CD: nonBlack=%d/%d unique=%d colors=%d audioRMS=%.5f dropouts=%d blackFlashes=%d",
		picoRep.NonBlackFrames, picoRep.FramesRun, picoRep.UniqueFrames, picoRep.UniqueColorsPeak,
		picoRep.AudioRMS, picoRep.AudioDropoutFrames, picoRep.Continuity.BriefBlackFlashes)

	if picoRep.NonBlackFrames < 300 {
		t.Fatalf("expected >= 300 non-black frames, got %d", picoRep.NonBlackFrames)
	}
	if picoRep.UniqueFrames < 30 {
		t.Fatalf("expected animated gameplay (>= 30 unique frames), got %d", picoRep.UniqueFrames)
	}
	if picoRep.Continuity.BriefBlackFlashes != 0 {
		t.Fatalf("expected 0 post-boot black flashes, got %d", picoRep.Continuity.BriefBlackFlashes)
	}
	if picoRep.AudioRMS < 0.01 {
		t.Fatalf("expected active audio RMS >= 0.01, got %.5f", picoRep.AudioRMS)
	}
	if picoRep.AudioDropoutFrames != 0 {
		t.Fatalf("expected 0 audio dropout frames, got %d", picoRep.AudioDropoutFrames)
	}

	// Verify both CD->WordRAM (24,22) and DREQ->SDRAM (42,22) status badges are GREEN!
	img := picoRep.CapturedFrames[480]
	if img == nil {
		t.Fatal("missing frame 480")
	}
	cdBadge := img.RGBAAt(24, 22)
	dreqBadge := img.RGBAAt(42, 22)
	if cdBadge.G < 180 || cdBadge.R > 100 {
		t.Fatalf("CD->WordRAM badge at (24,22) = %v, want green (STAGE1.BIN streamed from ISO-9660)", cdBadge)
	}
	if dreqBadge.G < 180 || dreqBadge.R > 100 {
		t.Fatalf("DREQ->SDRAM badge at (42,22) = %v, want green (DREQ FIFO checksum verified on SH-2)", dreqBadge)
	}

	// 2. Verify the exact same .iso/.cue in Genesis Plus GX (no 32X hardware) renders
	// the "SEGA 32X REQUIRED" Mega Drive VDP fallback screen cleanly!
	gpgxRep, err := libretro.Run(libretro.Config{
		CorePath:      gpgx,
		SystemDir:     biosDir,
		ContentPath:   res.CUEPath,
		Frames:        90,
		CaptureFrames: []int{90},
	})
	if err != nil {
		t.Fatalf("Genesis Plus GX fallback verify failed: %v", err)
	}
	fbImg := gpgxRep.CapturedFrames[90]
	if fbImg == nil {
		t.Fatal("missing Genesis Plus GX fallback frame 90")
	}
	bg := fbImg.RGBAAt(4, 4)
	if bg.B < 60 || bg.R > 30 {
		t.Fatalf("fallback bg at (4,4) = %v, want deep navy blue", bg)
	}
	if gpgxRep.UniqueColorsPeak < 4 {
		t.Fatalf("fallback screen peak unique colors = %d, want >= 4", gpgxRep.UniqueColorsPeak)
	}
}
