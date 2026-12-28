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
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/asic"
	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/input"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
	"github.com/danicat/chibiten/internal/mdtest/libretro"
	"github.com/danicat/chibiten/internal/rom"
	"github.com/danicat/chibiten/segacd"
	"github.com/danicat/chibiten/sram"
)

func requireOrSkipLibretro(t *testing.T) string {
	t.Helper()
	if !libretro.Supported() {
		if os.Getenv("CHIBITEN_REQUIRE_VERIFY") == "1" {
			t.Fatal("CHIBITEN_REQUIRE_VERIFY=1 but libretro cgo runner is not supported on this platform")
		}
		t.Skip("libretro cgo runner unsupported on this platform")
	}
	corePath := libretro.DefaultCorePath()
	if corePath == "" {
		if os.Getenv("CHIBITEN_REQUIRE_VERIFY") == "1" {
			t.Fatal("CHIBITEN_REQUIRE_VERIFY=1 but genesis_plus_gx_libretro was not found")
		}
		t.Skip("genesis_plus_gx_libretro not installed (set CHIBITEN_REQUIRE_VERIFY=1 to require)")
	}
	return corePath
}

func repoRootDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(filepath.Dir(wd))
}

func TestCompareImagesRGB333(t *testing.T) {
	// Linear desktop VDP curve vs YM7101 hardware DAC curve must yield 100.0% RGB333 match.
	desktop := image.NewRGBA(image.Rect(0, 0, 8, 4))
	emu := image.NewRGBA(image.Rect(0, 0, 8, 4))
	linear := [8]uint8{0, 36, 73, 109, 146, 182, 219, 255}
	ym7101 := [8]uint8{0, 52, 87, 116, 144, 172, 206, 255}
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			desktop.SetRGBA(x, y, color.RGBA{R: linear[x], G: linear[(x+y)&7], B: linear[7-x], A: 255})
			emu.SetRGBA(x, y, color.RGBA{R: ym7101[x], G: ym7101[(x+y)&7], B: ym7101[7-x], A: 255})
		}
	}

	rep := CompareImagesRGB333(desktop, emu, DiffOptions{})
	if rep.Width != 8 || rep.Height != 4 || rep.TotalPixels != 32 || rep.MatchingPixels != 32 || rep.DiffPixels != 0 {
		t.Fatalf("expected 32/32 RGB333 match across DAC curves, got %+v", rep)
	}
	if rep.MatchPct != 100.0 || rep.MaxChannelDeltaRGB333 != 0 || !rep.DiffBounds.Empty() {
		t.Fatalf("unexpected exact-match report fields: %+v", rep)
	}
	if rep.DesktopUniqueColors != rep.EmuUniqueColors || rep.DesktopUniqueColors == 0 {
		t.Fatalf("unexpected unique color counts: desktop=%d emu=%d", rep.DesktopUniqueColors, rep.EmuUniqueColors)
	}
	CheckParityReport(t, rep, ParityThresholds{
		MinMatchPct:          100.0,
		CheckMaxDiffPixels:   true,
		MaxDiffPixels:        0,
		CheckMaxChannelDelta: true,
		MinDesktopColors:     8,
		MinEmuColors:         8,
		CheckColorCountDelta: true,
	})

	// Real 2-pixel RGB333 mismatch must report exact DiffBounds and MaxChannelDeltaRGB333.
	emu.SetRGBA(2, 1, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	emu.SetRGBA(6, 3, color.RGBA{R: 0, G: 255, B: 0, A: 255})
	diffRep := CompareImagesRGB333(desktop, emu, DiffOptions{})
	if diffRep.DiffPixels != 2 || diffRep.MatchingPixels != 30 {
		t.Fatalf("expected 2 diff pixels, got %+v", diffRep)
	}
	wantBounds := image.Rect(2, 1, 7, 4)
	if diffRep.DiffBounds != wantBounds {
		t.Fatalf("DiffBounds = %v, want %v", diffRep.DiffBounds, wantBounds)
	}
	if diffRep.MaxChannelDeltaRGB333 < 5 {
		t.Fatalf("expected large channel delta >= 5, got %d", diffRep.MaxChannelDeltaRGB333)
	}

	// Ignoring the diff region restores 100% match over the remaining pixels.
	maskedRep := CompareImagesRGB333(desktop, emu, DiffOptions{
		IgnoreRects: []image.Rectangle{wantBounds},
	})
	if maskedRep.DiffPixels != 0 || maskedRep.MatchPct != 100.0 {
		t.Fatalf("expected 100%% match with diff region ignored, got %+v", maskedRep)
	}

	// Dimension mismatch fails cleanly unless CropToOverlap is enabled.
	small := image.NewRGBA(image.Rect(0, 0, 4, 4))
	misRep := CompareImagesRGB333(desktop, small, DiffOptions{})
	if !misRep.DimensionMismatch || misRep.MatchPct != 0 {
		t.Fatalf("expected DimensionMismatch for 8x4 vs 4x4, got %+v", misRep)
	}
	if err := CheckParityReportErr(misRep, ParityThresholds{MinMatchPct: 90.0}); err == nil || !strings.Contains(err.Error(), "dimension mismatch") {
		t.Fatalf("expected dimension mismatch error, got %v", err)
	}

	cropRep := CompareImagesRGB333(desktop, small, DiffOptions{CropToOverlap: true})
	if cropRep.DimensionMismatch || cropRep.Width != 4 || cropRep.Height != 4 || cropRep.TotalPixels != 16 {
		t.Fatalf("expected 4x4 cropped comparison, got %+v", cropRep)
	}
}

func TestConvertInputEventsToButtons(t *testing.T) {
	events := []libretro.InputEvent{
		{StartFrame: 5, EndFrame: 10, Buttons: libretro.ButtonRight | libretro.ButtonA},
		{StartFrame: 8, EndFrame: 12, Buttons: libretro.ButtonStart},
	}
	if got := ConvertInputEventsToButtons(events, 4); got != 0 {
		t.Fatalf("frame 4 = %v, want 0", got)
	}
	if got := ConvertInputEventsToButtons(events, 6); got != input.BtnRight|input.BtnA {
		t.Fatalf("frame 6 = %v, want Right|A", got)
	}
	if got := ConvertInputEventsToButtons(events, 9); got != input.BtnRight|input.BtnA|input.BtnStart {
		t.Fatalf("frame 9 = %v, want Right|A|Start", got)
	}
	if got := ConvertInputEventsToButtons(events, 12); got != input.BtnStart {
		t.Fatalf("frame 12 = %v, want Start", got)
	}
	if got := ConvertInputEventsToButtons(events, 13); got != 0 {
		t.Fatalf("frame 13 = %v, want 0", got)
	}
}

// parityTestScene is a deterministic Mega Drive VDP test scene exercising
// Backdrop, Plane B parallax scrolling, Plane A foreground tiles across
// Palettes 0..3, and input-driven hardware sprites (1x1 + 2x2 with H-flip).
// The exact same logic is compiled into a bare-metal Mega Drive ROM in
// TestParityMegaDriveDesktopVsLibretro and compared pixel-for-pixel against
// Desktop Ebitengine via CompareImagesRGB333.
type parityTestScene struct {
	inited  bool
	scrollX int16
	scrollY int16
	px      int16
	py      int16
	flipped bool
	flash   uint8
}

var (
	parityCheckerTile = [32]byte{
		0x11, 0x11, 0x22, 0x22,
		0x11, 0x11, 0x22, 0x22,
		0x11, 0x11, 0x22, 0x22,
		0x11, 0x11, 0x22, 0x22,
		0x22, 0x22, 0x11, 0x11,
		0x22, 0x22, 0x11, 0x11,
		0x22, 0x22, 0x11, 0x11,
		0x22, 0x22, 0x11, 0x11,
	}
	parityBlockTile = [32]byte{
		0x33, 0x33, 0x33, 0x33,
		0x34, 0x44, 0x44, 0x43,
		0x34, 0x55, 0x55, 0x43,
		0x34, 0x55, 0x55, 0x43,
		0x34, 0x55, 0x55, 0x43,
		0x34, 0x55, 0x55, 0x43,
		0x34, 0x44, 0x44, 0x43,
		0x33, 0x33, 0x33, 0x33,
	}
	paritySpriteTile = [32]byte{
		0x00, 0x11, 0x11, 0x00,
		0x01, 0x22, 0x22, 0x10,
		0x12, 0x32, 0x23, 0x21,
		0x12, 0x22, 0x22, 0x21,
		0x12, 0x44, 0x44, 0x21,
		0x01, 0x22, 0x22, 0x10,
		0x01, 0x00, 0x00, 0x10,
		0x11, 0x00, 0x00, 0x11,
	}
)

func (g *parityTestScene) Layout(_, _ int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *parityTestScene) Update() error {
	if !g.inited {
		g.px = 80
		g.py = 96
	}
	if input.IsHeld(0, input.BtnRight) {
		g.px += 2
		g.scrollX += 2
	}
	if input.IsHeld(0, input.BtnDown) {
		g.py += 1
		g.scrollY += 1
	}
	if input.IsHeld(0, input.BtnA) {
		g.flipped = true
		g.flash = 1
	}
	return nil
}

func (g *parityTestScene) Draw(s *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		s.BeginBulkLoad()
		// Palette 0: deep navy backdrop + cyan/blue checker
		s.SetPaletteColor(0, 0, 0, 0, 2)
		s.SetPaletteColor(0, 1, 1, 3, 6)
		s.SetPaletteColor(0, 2, 0, 5, 7)
		s.SetPaletteColor(0, 3, 7, 7, 7)
		// Palette 1: warm gold/crimson Plane A blocks
		s.SetPaletteColor(1, 3, 7, 5, 0)
		s.SetPaletteColor(1, 4, 7, 2, 0)
		s.SetPaletteColor(1, 5, 7, 7, 2)
		// Palette 2: emerald/mint sprite
		s.SetPaletteColor(2, 1, 7, 7, 7)
		s.SetPaletteColor(2, 2, 1, 6, 2)
		s.SetPaletteColor(2, 3, 7, 1, 3)
		s.SetPaletteColor(2, 4, 0, 3, 1)
		// Palette 3: violet accent sprite
		s.SetPaletteColor(3, 1, 7, 6, 7)
		s.SetPaletteColor(3, 2, 5, 1, 7)
		s.SetPaletteColor(3, 3, 7, 7, 0)
		s.SetPaletteColor(3, 4, 2, 0, 4)

		s.LoadTile(1, parityCheckerTile)
		s.LoadTile(2, parityBlockTile)
		s.LoadTile(3, paritySpriteTile)

		// Plane B: repeating checker tiles across a band.
		for ty := uint8(4); ty < 24; ty++ {
			for tx := uint8(0); tx < 40; tx += 2 {
				s.SetTile(chibiten.PlaneB, tx, ty, 1, 0, false, false, false)
			}
		}
		// Plane A: fixed HUD frame & center columns with palette 1.
		for tx := uint8(2); tx < 38; tx++ {
			s.SetTile(chibiten.PlaneA, tx, 2, 2, 1, false, false, true)
			s.SetTile(chibiten.PlaneA, tx, 25, 2, 1, false, false, true)
		}
		for ty := uint8(6); ty < 22; ty += 2 {
			s.SetTile(chibiten.PlaneA, 4, ty, 2, 1, false, false, false)
			s.SetTile(chibiten.PlaneA, 35, ty, 2, 1, false, false, false)
		}
		s.EndBulkLoad()
	}

	s.SetScroll(chibiten.PlaneB, -g.scrollX, g.scrollY)
	s.SetScroll(chibiten.PlaneA, 0, 0)

	pal := uint8(2)
	if g.flash != 0 {
		pal = 3
	}
	s.ClearSprites()
	s.AddSprite(g.px, g.py, 3, 1, 1, pal, g.flipped, false, true)
	s.AddSprite(g.px+32, g.py+16, 3, 2, 2, 2, false, false, true)
}

const parityTestSceneROMMain = `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
)

type parityTestScene struct {
	inited  bool
	scrollX int16
	scrollY int16
	px      int16
	py      int16
	flipped bool
	flash   uint8
}

var (
	parityCheckerTile = [32]byte{
		0x11, 0x11, 0x22, 0x22,
		0x11, 0x11, 0x22, 0x22,
		0x11, 0x11, 0x22, 0x22,
		0x11, 0x11, 0x22, 0x22,
		0x22, 0x22, 0x11, 0x11,
		0x22, 0x22, 0x11, 0x11,
		0x22, 0x22, 0x11, 0x11,
		0x22, 0x22, 0x11, 0x11,
	}
	parityBlockTile = [32]byte{
		0x33, 0x33, 0x33, 0x33,
		0x34, 0x44, 0x44, 0x43,
		0x34, 0x55, 0x55, 0x43,
		0x34, 0x55, 0x55, 0x43,
		0x34, 0x55, 0x55, 0x43,
		0x34, 0x55, 0x55, 0x43,
		0x34, 0x44, 0x44, 0x43,
		0x33, 0x33, 0x33, 0x33,
	}
	paritySpriteTile = [32]byte{
		0x00, 0x11, 0x11, 0x00,
		0x01, 0x22, 0x22, 0x10,
		0x12, 0x32, 0x23, 0x21,
		0x12, 0x22, 0x22, 0x21,
		0x12, 0x44, 0x44, 0x21,
		0x01, 0x22, 0x22, 0x10,
		0x01, 0x00, 0x00, 0x10,
		0x11, 0x00, 0x00, 0x11,
	}
	scene parityTestScene
)

func (g *parityTestScene) Layout(_, _ int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *parityTestScene) Update() error {
	if !g.inited {
		g.px = 80
		g.py = 96
	}
	if input.IsHeld(0, input.BtnRight) {
		g.px += 2
		g.scrollX += 2
	}
	if input.IsHeld(0, input.BtnDown) {
		g.py += 1
		g.scrollY += 1
	}
	if input.IsHeld(0, input.BtnA) {
		g.flipped = true
		g.flash = 1
	}
	return nil
}

func (g *parityTestScene) Draw(s *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		s.BeginBulkLoad()
		s.SetPaletteColor(0, 0, 0, 0, 2)
		s.SetPaletteColor(0, 1, 1, 3, 6)
		s.SetPaletteColor(0, 2, 0, 5, 7)
		s.SetPaletteColor(0, 3, 7, 7, 7)
		s.SetPaletteColor(1, 3, 7, 5, 0)
		s.SetPaletteColor(1, 4, 7, 2, 0)
		s.SetPaletteColor(1, 5, 7, 7, 2)
		s.SetPaletteColor(2, 1, 7, 7, 7)
		s.SetPaletteColor(2, 2, 1, 6, 2)
		s.SetPaletteColor(2, 3, 7, 1, 3)
		s.SetPaletteColor(2, 4, 0, 3, 1)
		s.SetPaletteColor(3, 1, 7, 6, 7)
		s.SetPaletteColor(3, 2, 5, 1, 7)
		s.SetPaletteColor(3, 3, 7, 7, 0)
		s.SetPaletteColor(3, 4, 2, 0, 4)

		s.LoadTile(1, parityCheckerTile)
		s.LoadTile(2, parityBlockTile)
		s.LoadTile(3, paritySpriteTile)

		for ty := uint8(4); ty < 24; ty++ {
			for tx := uint8(0); tx < 40; tx += 2 {
				s.SetTile(chibiten.PlaneB, tx, ty, 1, 0, false, false, false)
			}
		}
		for tx := uint8(2); tx < 38; tx++ {
			s.SetTile(chibiten.PlaneA, tx, 2, 2, 1, false, false, true)
			s.SetTile(chibiten.PlaneA, tx, 25, 2, 1, false, false, true)
		}
		for ty := uint8(6); ty < 22; ty += 2 {
			s.SetTile(chibiten.PlaneA, 4, ty, 2, 1, false, false, false)
			s.SetTile(chibiten.PlaneA, 35, ty, 2, 1, false, false, false)
		}
		s.EndBulkLoad()
	}

	s.SetScroll(chibiten.PlaneB, -g.scrollX, g.scrollY)
	s.SetScroll(chibiten.PlaneA, 0, 0)

	pal := uint8(2)
	if g.flash != 0 {
		pal = 3
	}
	s.ClearSprites()
	s.AddSprite(g.px, g.py, 3, 1, 1, pal, g.flipped, false, true)
	s.AddSprite(g.px+32, g.py+16, 3, 2, 2, 2, false, false, true)
}

func main() {
	if err := chibiten.Run(&scene); err != nil {
		panic(err)
	}
}
`

// TestParityMegaDriveDesktopVsLibretro compiles a deterministic Mega Drive VDP
// scene (Plane A, Plane B scrolling, Palettes 0..3, 1x1 + 2x2 sprites, H-flip,
// priority), runs it on BOTH Desktop Ebitengine (NewHeadlessHost) and Genesis
// Plus GX (libretro.Run) with identical scripted inputs, and asserts RGB333
// pixel-for-pixel visual parity.
func TestParityMegaDriveDesktopVsLibretro(t *testing.T) {
	corePath := requireOrSkipLibretro(t)
	root := repoRootDir(t)

	pkgDir := t.TempDir()
	goMod := "module example.com/mdparityscene\n\n" +
		"go 1.26.0\n\n" +
		"require github.com/danicat/chibiten v0.0.0\n\n" +
		"replace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(pkgDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "main.go"), []byte(parityTestSceneROMMain), 0o644); err != nil {
		t.Fatal(err)
	}

	buildRes, err := BuildMegaDrive(pkgDir, ".")
	if err != nil {
		t.Fatalf("BuildMegaDrive(parity scene): %v", err)
	}
	romPath := filepath.Join(t.TempDir(), "parity_scene.md")
	if err := os.WriteFile(romPath, buildRes.ROM, 0o644); err != nil {
		t.Fatal(err)
	}

	// Scripted inputs start after hardware VDP boot/VRAM clear completes (~10 frames):
	// Frame 14 = pre-input steady state, Frames 20..39 = 20 frames of Right+Down,
	// Frames 45..50 = A (H-flip + palette 3 switch), Frame 55 = post-input steady state.
	inputs := []libretro.InputEvent{
		{StartFrame: 20, EndFrame: 39, Buttons: libretro.ButtonRight | libretro.ButtonDown},
		{StartFrame: 45, EndFrame: 50, Buttons: libretro.ButtonA},
	}
	const totalFrames = 60
	captureFrames := []int{14, 55}

	// 1. Run on Desktop Ebitengine HeadlessHost.
	var desktopScene parityTestScene
	host := chibiten.NewHeadlessHost(&desktopScene)
	host.SetAudioSynthesis(false)
	desktopFrames := make(map[int]*image.RGBA, len(captureFrames))
	for f := 1; f <= totalFrames; f++ {
		pad := ConvertInputEventsToButtons(inputs, f)
		if err := host.Step(pad, 0); err != nil {
			t.Fatalf("HeadlessHost.Step frame %d: %v", f, err)
		}
		for _, want := range captureFrames {
			if f == want {
				desktopFrames[f] = RGBAImageFromBytes(host.VDP.FrameRGBA[:], ScreenWidth, ScreenHeight)
			}
		}
	}

	// 2. Run on Genesis Plus GX libretro core.
	emuRep, err := libretro.Run(libretro.Config{
		CorePath:      corePath,
		ContentPath:   romPath,
		Frames:        totalFrames,
		Inputs:        inputs,
		CaptureFrames: captureFrames,
	})
	if err != nil {
		t.Fatalf("libretro.Run(parity scene): %v", err)
	}
	t.Logf("parity scene emuRep: %dx%d nonBlack=%d/%d colorsPeak=%d unique=%d",
		emuRep.Width, emuRep.Height, emuRep.NonBlackFrames, emuRep.FramesRun, emuRep.UniqueColorsPeak, emuRep.UniqueFrames)
	if emuRep.NonBlackFrames < 50 || emuRep.UniqueFrames < 10 {
		t.Fatalf("unexpected Genesis Plus GX video activity: nonBlack=%d unique=%d colors=%d",
			emuRep.NonBlackFrames, emuRep.UniqueFrames, emuRep.UniqueColorsPeak)
	}

	// 3. Compare initial steady frame (14) and post-input steady frame (55) in canonical RGB333.
	for _, f := range captureFrames {
		emuImg := emuRep.CapturedFrames[f]
		if emuImg == nil {
			t.Fatalf("missing CapturedFrames[%d]", f)
		}
		diff := CompareImagesRGB333(desktopFrames[f], emuImg, DiffOptions{})
		t.Logf("Frame %d Desktop vs Genesis Plus GX: %dx%d match=%.3f%% (%d/%d px, diff=%d, maxDeltaRGB333=%d, colors desktop=%d emu=%d, bounds=%v)",
			f, diff.Width, diff.Height, diff.MatchPct, diff.MatchingPixels, diff.TotalPixels,
			diff.DiffPixels, diff.MaxChannelDeltaRGB333, diff.DesktopUniqueColors, diff.EmuUniqueColors, diff.DiffBounds)
		CheckParityReport(t, diff, ParityThresholds{
			MinMatchPct:           100.0,
			CheckMaxDiffPixels:    true,
			MaxDiffPixels:         0,
			CheckMaxChannelDelta:  true,
			MaxChannelDeltaRGB333: 0,
			MinDesktopColors:      8,
			MinEmuColors:          8,
			CheckColorCountDelta:  true,
			MaxColorCountDelta:    0,
		})
	}
}

// TestParityMegaDriveAudioAndZ80CSB compiles internal/mdtest/testdata/md_parity,
// runs it in Genesis Plus GX with scripted Start + Right gameplay inputs,
// verifies non-black animated video + active Z80/YM2612/PSG audio with low
// dropouts, and verifies steady 60 FPS under BlastEm.
func TestParityMegaDriveAudioAndZ80CSB(t *testing.T) {
	corePath := requireOrSkipLibretro(t)
	root := repoRootDir(t)

	res, err := BuildMegaDrive(root, "./internal/mdtest/testdata/md_parity")
	if err != nil {
		t.Fatalf("BuildMegaDrive(./internal/mdtest/testdata/md_parity): %v", err)
	}
	romPath := filepath.Join(t.TempDir(), "md_parity.md")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatal(err)
	}

	inputs, err := libretro.ParseInputSpec("45:start,150-240:right")
	if err != nil {
		t.Fatal(err)
	}
	rep, err := libretro.Run(libretro.Config{
		CorePath:    corePath,
		ContentPath: romPath,
		Frames:      260,
		Inputs:      inputs,
	})
	if err != nil {
		t.Fatalf("libretro.Run(md_parity): %v", err)
	}
	t.Logf("MD Parity Genesis Plus GX: %dx%d nonBlack=%d/%d colors=%d unique=%d audioRMS=%.5f audioPeak=%.5f active=%d dropouts=%d elapsed=%s",
		rep.Width, rep.Height, rep.NonBlackFrames, rep.FramesRun, rep.UniqueColorsPeak, rep.UniqueFrames,
		rep.AudioRMS, rep.AudioPeak, rep.AudioActiveFrames, rep.AudioDropoutFrames, rep.Elapsed)

	if _, err := libretro.CheckThresholds(rep, libretro.VerifyThresholds{
		MinNonBlack:        150,
		MinColors:          16,
		MinUniqueFrames:    5,
		MinAudioRMS:        0.01,
		MaxAudioDropouts:   30,
		CheckAudioDropouts: true,
	}); err != nil {
		t.Fatalf("MD Parity threshold check failed: %v", err)
	}
	if rep.AudioPeak < 0.05 {
		t.Fatalf("MD Parity AudioPeak = %.5f, want >= 0.05", rep.AudioPeak)
	}

	// Verify BlastEm 60 FPS (skip slow BlastEm run in -short).
	if testing.Short() {
		t.Log("skipping BlastEm 60 FPS check in -short mode")
		return
	}
	codeBase, err := res.CodeBase()
	if err != nil {
		t.Fatalf("CodeBase: %v", err)
	}
	updateSym, ok := res.CodeSymbol("github.com/danicat/chibiten/internal/mdtest/testdata/md_parity.(*main.parityGame).Update")
	if !ok {
		t.Fatal("missing parityGame.Update symbol")
	}
	perf, err := VerifyBlastEm60FPS(romPath, codeBase+updateSym, 15, 45)
	if err != nil {
		if errors.Is(err, ErrBlastEmNotFound) && os.Getenv("CHIBITEN_REQUIRE_VERIFY") != "1" {
			t.Logf("blastem not installed; skipping BlastEm 60 FPS sub-check: %v", err)
			return
		}
		t.Fatalf("VerifyBlastEm60FPS(md_parity): %v", err)
	}
	t.Logf("MD Parity BlastEm 60 FPS: steadyFPS=%.2f (frames=%d, vblanks=%d, slow=%d)",
		perf.SteadyFPS, perf.Frames, perf.VBlanks, perf.SlowFrames)
	if perf.SlowFrames > 0 || perf.SteadyFPS < 59.0 {
		t.Fatalf("MD Parity BlastEm dropped frames: %+v", perf)
	}
}

// TestParitySegaCDDualCPU1M1M builds internal/mdtest/testdata/scd_dual
// (Dual-CPU 1M/1M Word RAM + disc.Cache + MirroredCSB Z80 audio), boots it in
// Genesis Plus GX using Chibiten's clean-room universal Sega CD BIOS (zero
// retail BIOS), sends scripted Start + Right inputs, and asserts live video,
// animation, and audio parity.
func TestParitySegaCDDualCPU1M1M(t *testing.T) {
	corePath := requireOrSkipLibretro(t)
	root := repoRootDir(t)

	built := BuildSegaCDProject(t, filepath.Join(root, "internal", "mdtest", "testdata", "scd_dual"))
	t.Logf("SCD Dual Parity ISO: mode=%s wordRAM=%s MAIN.BIN=%d B SUB.BIN=%d B MainWRAM=%d B SubPRGRAM=%d B",
		built.Mode, built.WordRAM, built.MainBinSize, built.SubBinSize, built.MainWRAMUsed, built.SubPRGRAMUsed)

	inputs, err := libretro.ParseInputSpec("120:start,160-280:right")
	if err != nil {
		t.Fatal(err)
	}
	rep := VerifyLibretroSegaCD(t, built.CUEPath, VerifyLibretroSegaCDConfig{
		CorePath: corePath,
		Frames:   360,
		Inputs:   inputs,
		Thresholds: libretro.VerifyThresholds{
			MinNonBlack:        150,
			MinColors:          16,
			MinUniqueFrames:    6,
			MinAudioRMS:        0.01,
			MaxAudioDropouts:   40,
			CheckAudioDropouts: true,
		},
	})
	t.Logf("SCD Dual Parity Genesis Plus GX (clean-room BIOS): %dx%d nonBlack=%d/%d colors=%d unique=%d audioRMS=%.5f audioPeak=%.5f active=%d dropouts=%d elapsed=%s",
		rep.Width, rep.Height, rep.NonBlackFrames, rep.FramesRun, rep.UniqueColorsPeak, rep.UniqueFrames,
		rep.AudioRMS, rep.AudioPeak, rep.AudioActiveFrames, rep.AudioDropoutFrames, rep.Elapsed)
	if rep.AudioPeak < 0.05 {
		t.Fatalf("SCD Dual Parity AudioPeak = %.5f, want >= 0.05", rep.AudioPeak)
	}
}

// TestParitySegaCDSingleCPU builds internal/mdtest/testdata/scd_single
// (single-CPU Sega CD with ISO-9660 data files) and verifies live boot, video
// rendering, and frame animation in Genesis Plus GX using Chibiten's clean-room
// universal BIOS.
func TestParitySegaCDSingleCPU(t *testing.T) {
	corePath := requireOrSkipLibretro(t)
	root := repoRootDir(t)

	built := BuildSegaCDProject(t, filepath.Join(root, "internal", "mdtest", "testdata", "scd_single"))
	t.Logf("SCD Single Parity ISO: mode=%s layout=%s MAIN.BIN=%d B WordRAMUsed=%d B",
		built.Mode, built.Layout, built.MainBinSize, built.WordRAMUsed)

	inputs, err := libretro.ParseInputSpec("120-160:right")
	if err != nil {
		t.Fatal(err)
	}
	rep := VerifyLibretroSegaCD(t, built.CUEPath, VerifyLibretroSegaCDConfig{
		CorePath: corePath,
		Frames:   200,
		Inputs:   inputs,
		Thresholds: libretro.VerifyThresholds{
			MinNonBlack:     60,
			MinColors:       4,
			MinUniqueFrames: 2,
		},
	})
	t.Logf("SCD Single Parity Genesis Plus GX (clean-room BIOS): %dx%d nonBlack=%d/%d colors=%d unique=%d audioRMS=%.5f elapsed=%s",
		rep.Width, rep.Height, rep.NonBlackFrames, rep.FramesRun, rep.UniqueColorsPeak, rep.UniqueFrames,
		rep.AudioRMS, rep.Elapsed)
}

// TestParityDesktopBudgetsAndHardwareLimits verifies Desktop Ebitengine
// honest hardware-limit parity: VBlank DMA spill tracking, 20-sprite-per-scanline
// overflow detection, Sega CD 1M/1M Word RAM DMNA/RET + MirroredCSB parity,
// SRAM/_BURAM persistence parity, and Graphics ASIC column-major tile layout.
func TestParityDesktopBudgetsAndHardwareLimits(t *testing.T) {
	t.Run("VBlankDMABudgetAndSpillTracking", func(t *testing.T) {
		chibiten.SetUnrestrictedDesktop(false)
		t.Cleanup(chibiten.ResetUnrestrictedDesktop)

		var capturedSpills uint32
		var capturedLastDMA uint32
		g := &budgetProbeGame{
			tileCount: 160, // 160 * 32 = 5120 B (> 2048 B budget -> must spill)
			dmaBudget: 2048,
			onFrame: func(s *chibiten.Screen) {
				capturedSpills = s.VBlankSpillCount()
				capturedLastDMA = s.LastFrameDMABytes()
			},
		}
		host := chibiten.NewHeadlessHost(g)
		host.SetAudioSynthesis(false)
		for f := 0; f < 3; f++ {
			if err := host.Step(0, 0); err != nil {
				t.Fatalf("Step %d: %v", f, err)
			}
		}
		if capturedSpills == 0 {
			t.Fatalf("expected VBlankSpillCount > 0 when queuing 5120 B against 2048 B DMA budget, got 0 (lastDMA=%d)", capturedLastDMA)
		}

		// DMAScheduler enforces the 7200 B NTSC active-display budget and defers overflow without data loss.
		var sched chibiten.DMAScheduler
		sched.Init(0)
		payload := make([]byte, 9600)
		for i := range payload {
			payload[i] = byte(i * 13)
		}
		sched.EnqueueTiles(1, payload, 1, false)
		flushed1, def1 := sched.DrainFrameTiles(func(src []byte, dstTile uint16) {})
		if flushed1 != chibiten.DefaultNTSCVBlankDMABytes || def1 != 1 {
			t.Fatalf("DMAScheduler frame 1 = (%d B, %d deferred), want (7200 B, 1 deferred)", flushed1, def1)
		}
		flushed2, def2 := sched.DrainFrameTiles(func(src []byte, dstTile uint16) {})
		if flushed2 != 2400 || def2 != 0 {
			t.Fatalf("DMAScheduler frame 2 = (%d B, %d deferred), want (2400 B, 0 deferred)", flushed2, def2)
		}
	})

	t.Run("SpriteScanlineOverflowDetection", func(t *testing.T) {
		// 20 sprites on scanline y=64 fits H40 hardware limit -> SpriteOverflow must be false.
		g20 := &spriteOverflowProbeGame{count: ebitenhost.MaxSpritesPerScanline}
		host20 := chibiten.NewHeadlessHost(g20)
		host20.SetAudioSynthesis(false)
		if err := host20.Step(0, 0); err != nil {
			t.Fatalf("20-sprite Step: %v", err)
		}
		if (host20.VDP.StatusFlags() & ebitenhost.VDPStatusSpriteOverflow) != 0 {
			t.Fatalf("20 sprites on one H40 scanline unexpectedly triggered VDPStatusSpriteOverflow")
		}

		// 21 sprites on scanline y=64 exceeds H40 limit -> VDPStatusSpriteOverflow & Screen.SpriteOverflow must be true.
		g21 := &spriteOverflowProbeGame{count: ebitenhost.MaxSpritesPerScanline + 1}
		host21 := chibiten.NewHeadlessHost(g21)
		host21.SetAudioSynthesis(false)
		if err := host21.Step(0, 0); err != nil {
			t.Fatalf("21-sprite Step 1: %v", err)
		}
		if (host21.VDP.StatusFlags() & ebitenhost.VDPStatusSpriteOverflow) == 0 {
			t.Fatalf("21 sprites on one H40 scanline did not set VDPStatusSpriteOverflow")
		}
		// On frame 2, Screen.SpriteOverflow() observes the hardware VDP status flag set during frame 1 render.
		if err := host21.Step(0, 0); err != nil {
			t.Fatalf("21-sprite Step 2: %v", err)
		}
		if !g21.sawOverflow {
			t.Fatalf("Screen.SpriteOverflow() did not report scanline overflow on frame 2")
		}
	})

	t.Run("SegaCDWordRAM1M1MDMNARETAndMirroredCSB", func(t *testing.T) {
		// Verify MemoryPlan enforces 128 KB 1M bank boundary fail-fast.
		if _, err := (segacd.MemoryPlan{
			FrameStateBytes:  4096,
			TileStageBytes:   65536,
			MirroredCSBBytes: 65536,
		}).Resolve(64); !errors.Is(err, segacd.ErrBank1MOverflow) {
			t.Fatalf("expected ErrBank1MOverflow for >128 KB 1M plan, got %v", err)
		}

		// Run Dual-CPU 1M/1M harness verifying bank ping-pong (DMNA/RET) and MirroredCSB double-bank mirroring.
		sub := &dualParitySub{}
		view := &dualParityMain{}
		harness, err := segacd.NewHeadlessRunner(sub, view, segacd.Config{
			Mode: segacd.Mode1M,
			Plan: segacd.MemoryPlan{
				FrameStateBytes:  64,
				TileStageBytes:   64,
				MirroredCSBBytes: 32,
			},
		})
		if err != nil {
			t.Fatalf("NewHeadlessRunner(Mode1M): %v", err)
		}
		for f := 0; f < 6; f++ {
			if err := harness.Step(0, 0); err != nil {
				t.Fatalf("harness.Step(%d): %v", f, err)
			}
		}
		if view.framesSeen < 5 {
			t.Fatalf("expected MainApp to draw >= 5 pipelined 1M/1M frames, saw %d", view.framesSeen)
		}
		if !view.sawBothBanks {
			t.Fatalf("expected 1M/1M DMNA/RET ping-pong across both Word RAM banks (0 and 1)")
		}
		if view.csbMismatch {
			t.Fatalf("MirroredCSB mismatch observed across 1M/1M bank flip: %s", view.csbErr)
		}
	})

	t.Run("SRAMAndBURAMSaveReloadParity", func(t *testing.T) {
		g1 := &sramProbeGame{writeVal: 0x5A, doWrite: true}
		h1 := chibiten.NewHeadlessHost(g1)
		h1.SetAudioSynthesis(false)
		if err := h1.Step(0, 0); err != nil {
			t.Fatalf("sram write Step: %v", err)
		}
		saved := h1.SRAMBytes()

		g2 := &sramProbeGame{}
		h2 := chibiten.NewHeadlessHost(g2)
		h2.SetAudioSynthesis(false)
		h2.LoadSRAMBytes(saved)
		if err := h2.Step(0, 0); err != nil {
			t.Fatalf("sram read Step: %v", err)
		}
		if g2.readVal != 0x5A {
			t.Fatalf("reloaded SRAM byte = 0x%02X, want 0x5A", g2.readVal)
		}

		// Clean-room Sega CD BIOS exposes standard _BURAM jump entry at Sub-CPU $005F16.
		bios, err := rom.BuildCleanRoomSegaCDBIOS()
		if err != nil {
			t.Fatalf("BuildCleanRoomSegaCDBIOS: %v", err)
		}
		const subImgOff = 0x010000
		const buramEntry = 0x005F16
		op := binary.BigEndian.Uint16(bios[subImgOff+buramEntry : subImgOff+buramEntry+2])
		if op != 0x4EF9 {
			t.Fatalf("clean-room BIOS _BURAM ($005F16) opcode = 0x%04X, want 0x4EF9 (JMP abs.l)", op)
		}
	})

	t.Run("ASICColumnMajorOutputParity", func(t *testing.T) {
		// Build a 2-stamp scene where stamp 1 has distinct top-left (color 3) vs bottom-right (color 6)
		// to verify column-major tile ordering (tileIdx = baseTile + col*rows + row) on Plane B.
		stamps := make([]byte, 256)
		for i := 128; i < 256; i++ {
			stamps[i] = 0x33
		}
		stampMap := make([]byte, asic.StampMapBytes)
		for i := 0; i < asic.StampMapBytes; i += 2 {
			stampMap[i+1] = 0x01
		}

		g := &asicProbeGame{stamps: string(stamps), stampMap: string(stampMap)}
		host := chibiten.NewHeadlessHost(g)
		host.SetAudioSynthesis(false)
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("asic Step: %v", err)
		}

		// Plane B cells at (col=2+c, row=4+r) must follow column-major order: baseTile + c*rows + r.
		const (
			baseTile = 500
			cols     = 4 // 32px / 8
			rows     = 3 // 24px / 8
			startCol = 2
			startRow = 4
		)
		for c := 0; c < cols; c++ {
			for r := 0; r < rows; r++ {
				cellAddr := int(VRAMPlaneBBase) + ((startRow+r)*64+(startCol+c))*2
				cell := uint16(host.VDP.VRAM[cellAddr])<<8 | uint16(host.VDP.VRAM[cellAddr+1])
				gotTile := cell & 0x07FF
				wantTile := baseTile + uint16(c*rows+r)
				if gotTile != wantTile {
					t.Fatalf("Plane B ASIC cell (%d,%d) tile = %d, want column-major %d", c, r, gotTile, wantTile)
				}
			}
		}
	})
}

type budgetProbeGame struct {
	inited    bool
	tileCount int
	dmaBudget uint16
	tileBuf   []byte
	onFrame   func(s *chibiten.Screen)
}

func (g *budgetProbeGame) Layout(_, _ int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *budgetProbeGame) Update() error              { return nil }
func (g *budgetProbeGame) Draw(s *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		g.tileBuf = make([]byte, g.tileCount*32)
		for i := range g.tileBuf {
			g.tileBuf[i] = 0x11
		}
		s.SetDMABudget(g.dmaBudget)
		s.SetDisplayEnabled(true)
	}
	s.QueueTileBytesDMA(1, g.tileBuf)
	if g.onFrame != nil {
		g.onFrame(s)
	}
}

type spriteOverflowProbeGame struct {
	inited      bool
	count       int
	sawOverflow bool
}

func (g *spriteOverflowProbeGame) Layout(_, _ int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *spriteOverflowProbeGame) Update() error              { return nil }
func (g *spriteOverflowProbeGame) Draw(s *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		s.BeginBulkLoad()
		s.SetPaletteColor(0, 1, 7, 7, 7)
		s.LoadTile(1, paritySpriteTile)
		s.EndBulkLoad()
	}
	if s.SpriteOverflow() {
		g.sawOverflow = true
	}
	s.ClearSprites()
	for i := 0; i < g.count; i++ {
		s.AddSprite(int16(8+i*10), 64, 1, 1, 1, 0, false, false, true)
	}
}

type dualParityFrame struct {
	Tick    uint16
	BankTag uint8
}

type dualParitySub struct {
	tick uint16
}

func (s *dualParitySub) Init(ctx *segacd.SubContext) error {
	return ctx.WriteMirroredCSBString("CSB1-PARITY-BANK-MIRROR-00000000")
}

func (s *dualParitySub) Update(ctx *segacd.SubContext, _ segacd.InputSnapshot, out *dualParityFrame) error {
	s.tick++
	out.Tick = s.tick
	out.BankTag = ctx.Bank()
	return ctx.WriteTileStageString(0, "TILE")
}

type dualParityMain struct {
	framesSeen   int
	seenBank0    bool
	seenBank1    bool
	sawBothBanks bool
	csbMismatch  bool
	csbErr       string
}

func (m *dualParityMain) Init(ctx *segacd.MainContext) error { return nil }

func (m *dualParityMain) Draw(ctx *segacd.MainContext, frame *dualParityFrame) {
	if frame.Tick == 0 {
		return
	}
	m.framesSeen++
	if ctx.Bank() == 0 {
		m.seenBank0 = true
	} else {
		m.seenBank1 = true
	}
	if m.seenBank0 && m.seenBank1 {
		m.sawBothBanks = true
	}
	gotCSB := ctx.MirroredCSB()
	const wantCSB = "CSB1-PARITY-BANK-MIRROR-00000000"
	if gotCSB != wantCSB {
		m.csbMismatch = true
		m.csbErr = "bank " + string(rune('0'+ctx.Bank())) + " got " + gotCSB
	}
}

type sramProbeGame struct {
	doWrite  bool
	writeVal byte
	readVal  byte
}

func (g *sramProbeGame) Layout(_, _ int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *sramProbeGame) Draw(_ *chibiten.Screen)    {}
func (g *sramProbeGame) Update() error {
	if g.doWrite {
		if err := sram.WriteUint8(0, g.writeVal); err != nil {
			return err
		}
	}
	v, err := sram.ReadUint8(0)
	if err != nil {
		return err
	}
	g.readVal = v
	return nil
}

type asicProbeGame struct {
	stamps   string
	stampMap string
	vp       asic.Viewport
	inited   bool
}

func (g *asicProbeGame) Layout(_, _ int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *asicProbeGame) Update() error              { return nil }
func (g *asicProbeGame) Draw(s *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		g.vp = asic.NewViewport(32, 24, 500)
		_ = g.vp.LoadScene(g.stamps, g.stampMap)
		s.BeginBulkLoad()
		s.SetPaletteColor(0, 3, 7, 4, 1)
		g.vp.BindPlane(s, chibiten.PlaneB, 2, 4, 0, false)
		s.EndBulkLoad()
	}
	g.vp.RenderAffine(s, asic.Affine{
		CenterX: 128,
		CenterY: 128,
		ScaleX:  0x0100,
		ScaleY:  0x0100,
		NoWrap:  true,
	})
}

type extVBlankToggleScene struct {
	inited bool
	frame  uint16
}

var extVBlankSolidTile = [32]byte{
	0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
	0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
	0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
	0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
}

func (g *extVBlankToggleScene) Layout(_, _ int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *extVBlankToggleScene) Update() error {
	g.frame++
	return nil
}

func (g *extVBlankToggleScene) Draw(s *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		s.BeginBulkLoad()
		s.SetPaletteColor(0, 0, 0, 0, 4) // Backdrop dark blue
		s.SetPaletteColor(0, 1, 0, 7, 0) // Active Plane A bright green
		s.LoadTile(1, extVBlankSolidTile)
		for ty := uint8(0); ty < 28; ty++ {
			for tx := uint8(0); tx < 40; tx++ {
				s.SetTile(chibiten.PlaneA, tx, ty, 1, 0, false, false, false)
			}
		}
		s.EndBulkLoad()
		s.SetExtendedVBlank(32)
		return
	}
	if g.frame == 20 {
		// Clear extended VBlank without calling SetDisplayEnabled(true).
		// Mega Drive VBlank end must re-enable VDP display output automatically.
		s.SetExtendedVBlank(0)
	}
}

const extVBlankToggleROMMain = `package main

import "github.com/danicat/chibiten"

type extVBlankToggleScene struct {
	inited bool
	frame  uint16
}

var (
	game      extVBlankToggleScene
	solidTile = [32]byte{
		0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
		0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
		0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
		0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
	}
)

func (g *extVBlankToggleScene) Layout(_, _ int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *extVBlankToggleScene) Update() error {
	g.frame++
	return nil
}

func (g *extVBlankToggleScene) Draw(s *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		s.BeginBulkLoad()
		s.SetPaletteColor(0, 0, 0, 0, 4)
		s.SetPaletteColor(0, 1, 0, 7, 0)
		s.LoadTile(1, solidTile)
		for ty := uint8(0); ty < 28; ty++ {
			for tx := uint8(0); tx < 40; tx++ {
				s.SetTile(chibiten.PlaneA, tx, ty, 1, 0, false, false, false)
			}
		}
		s.EndBulkLoad()
		s.SetExtendedVBlank(32)
		return
	}
	if g.frame == 20 {
		s.SetExtendedVBlank(0)
	}
}

func main() {
	if err := chibiten.Run(&game); err != nil {
		panic(err)
	}
}
`

// TestMegaDriveExtendedVBlankDisableReenablesDisplay verifies that turning
// extended VBlank off (non-zero -> 0) automatically re-enables VDP display
// output on Mega Drive hardware instead of leaving the screen blanked by the
// previous frame's extended-VBlank H-Interrupt.
func TestMegaDriveExtendedVBlankDisableReenablesDisplay(t *testing.T) {
	corePath := requireOrSkipLibretro(t)
	root := repoRootDir(t)

	pkgDir := t.TempDir()
	goMod := "module example.com/extvblanktoggle\n\n" +
		"go 1.26.0\n\n" +
		"require github.com/danicat/chibiten v0.0.0\n\n" +
		"replace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(pkgDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "main.go"), []byte(extVBlankToggleROMMain), 0o644); err != nil {
		t.Fatal(err)
	}

	buildRes, err := BuildMegaDrive(pkgDir, ".")
	if err != nil {
		t.Fatalf("BuildMegaDrive(extVBlank toggle): %v", err)
	}
	romPath := filepath.Join(t.TempDir(), "extvblank_toggle.md")
	if err := os.WriteFile(romPath, buildRes.ROM, 0o644); err != nil {
		t.Fatal(err)
	}

	const totalFrames = 50
	captureFrames := []int{15, 45}

	var desktopScene extVBlankToggleScene
	host := chibiten.NewHeadlessHost(&desktopScene)
	host.SetAudioSynthesis(false)
	desktopFrames := make(map[int]*image.RGBA, len(captureFrames))
	for f := 1; f <= totalFrames; f++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("HeadlessHost.Step frame %d: %v", f, err)
		}
		for _, want := range captureFrames {
			if f == want {
				desktopFrames[f] = RGBAImageFromBytes(host.VDP.FrameRGBA[:], ScreenWidth, ScreenHeight)
			}
		}
	}

	emuRep, err := libretro.Run(libretro.Config{
		CorePath:      corePath,
		ContentPath:   romPath,
		Frames:        totalFrames,
		CaptureFrames: captureFrames,
	})
	if err != nil {
		t.Fatalf("libretro.Run(extVBlank toggle): %v", err)
	}

	// Frame 15: extended VBlank (32 lines) active -> top green, bottom backdrop blue.
	emu15 := emuRep.CapturedFrames[15]
	if emu15 == nil {
		t.Fatalf("missing CapturedFrames[15]")
	}
	top15 := emu15.RGBAAt(160, 100)
	bot15 := emu15.RGBAAt(160, 208)
	if top15.G < 200 || top15.B > 50 {
		t.Fatalf("frame 15 top pixel (160,100) = %+v, want bright green active display", top15)
	}
	if bot15.B < 100 || bot15.G > 50 {
		t.Fatalf("frame 15 bottom pixel (160,208) = %+v, want dark blue extended-VBlank letterbox", bot15)
	}

	// Frame 45: extended VBlank cleared -> entire screen re-enabled (both top and bottom green).
	emu45 := emuRep.CapturedFrames[45]
	if emu45 == nil {
		t.Fatalf("missing CapturedFrames[45]")
	}
	top45 := emu45.RGBAAt(160, 100)
	bot45 := emu45.RGBAAt(160, 208)
	if top45.G < 200 || top45.B > 50 {
		t.Fatalf("frame 45 top pixel (160,100) = %+v, want bright green (display stayed blanked after clearing extended VBlank)", top45)
	}
	if bot45.G < 200 || bot45.B > 50 {
		t.Fatalf("frame 45 bottom pixel (160,208) = %+v, want bright green after clearing extended VBlank", bot45)
	}

	for _, f := range captureFrames {
		diff := CompareImagesRGB333(desktopFrames[f], emuRep.CapturedFrames[f], DiffOptions{})
		CheckParityReport(t, diff, ParityThresholds{
			MinMatchPct:           100.0,
			CheckMaxDiffPixels:    true,
			MaxDiffPixels:         0,
			CheckMaxChannelDelta:  true,
			MaxChannelDeltaRGB333: 0,
		})
	}
}

const scdDualCSBSwapFrameGo = `package shared

import "github.com/danicat/chibiten/segacd"

const (
	AudioCueStartA uint16 = 1
	AudioCueSwapB  uint16 = 2
	Return2MTo1M   bool   = __RETURN_2M_TO_1M__
)

type FrameState struct {
	Tick    uint16
	PlayerX int16
}

func DualConfig() segacd.Config {
	return segacd.Config{
		Mode:        segacd.Mode1M,
		Lockstep:    __LOCKSTEP__,
		WindowTitle: "SCD CSB SWAP",
		Plan: segacd.MemoryPlan{
			MirroredCSBBytes: 4096,
		},
	}
}
`

const scdDualCSBSwapSimGo = `//go:build chibiten_scd_sub && chibiten_scd_dual_sub

package main

import (
	"example.com/scdcbswap/shared"
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/segacd"
)

type simApp struct {
	cache   disc.Cache
	bankB   string
	tick    uint16
	swapped bool
}

func (s *simApp) Init(ctx *segacd.SubContext) error {
	base, capBytes := ctx.PRGCacheRange()
	s.cache = disc.NewCache(base, capBytes)
	bankA, err := s.cache.Load("BANKA.CSB")
	if err != nil {
		return err
	}
	bankB, err := s.cache.Load("BANKB.CSB")
	if err != nil {
		return err
	}
	s.bankB = bankB
	return ctx.WriteMirroredCSBString(bankA)
}

func (s *simApp) Update(ctx *segacd.SubContext, _ segacd.InputSnapshot, out *shared.FrameState) error {
	s.tick++
	if s.tick == 10 {
		ctx.QueueAudioCue(shared.AudioCueStartA, 0)
	}
	if shared.Return2MTo1M {
		if s.tick == 30 {
			if err := ctx.RequestMode2M(); err != nil {
				return err
			}
		}
		if ctx.Mode() == segacd.Mode2M && s.tick >= 38 {
			ctx.RequestMode1M()
		}
		if s.tick >= 39 && ctx.Mode() == segacd.Mode1M && !s.swapped {
			s.swapped = true
			if err := ctx.WriteMirroredCSBString(s.bankB); err != nil {
				return err
			}
			ctx.QueueAudioCue(shared.AudioCueSwapB, 1)
		}
	} else if s.tick == 50 {
		if err := ctx.WriteMirroredCSBString(s.bankB); err != nil {
			return err
		}
		ctx.QueueAudioCue(shared.AudioCueSwapB, 1)
	}
	out.Tick = s.tick
	out.PlayerX = int16((s.tick * 2) & 0xFF)
	return nil
}

var app simApp

func main() {
	_ = segacd.RunSub(&app, shared.DualConfig())
}
`

const scdDualCSBSwapViewGo = `//go:build chibiten_md && chibiten_scd

//chibiten:title "SCD CSB SWAP"
//chibiten:overseas_title "SCD CSB SWAP"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region U

package main

import (
	"example.com/scdcbswap/shared"
	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/segacd"
)

type viewApp struct {
	started   bool
	swapped   bool
	confirmed bool
	swapErr   bool
	lastTick  uint16
}

var (
	app       viewApp
	solidTile = [32]byte{
		0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
		0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
		0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
		0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
	}
)

func (v *viewApp) Init(ctx *segacd.MainContext) error {
	ctx.Screen.BeginBulkLoad()
	ctx.Screen.SetPaletteColor(0, 0, 0, 0, 4) // Blue before swap
	ctx.Screen.SetPaletteColor(0, 1, 7, 7, 0) // Yellow sprite
	ctx.Screen.LoadTile(1, solidTile)
	ctx.Screen.EndBulkLoad()
	return nil
}

func (v *viewApp) Draw(ctx *segacd.MainContext, f *shared.FrameState) {
	if cue, ok := ctx.AudioCue(); ok {
		if cue.Cmd == shared.AudioCueStartA && !v.started {
			v.started = true
			csb.Start(ctx.MirroredCSB())
			csb.PlayBGM(0)
		} else if cue.Cmd == shared.AudioCueSwapB && !v.swapped {
			v.swapped = true
			csb.SwapBank(ctx.MirroredCSB())
			if csb.PlayingBGM() {
				v.swapErr = true
				ctx.Screen.SetPaletteColor(0, 0, 7, 0, 0) // Red: SwapBank failed to stop Bank A
			} else {
				csb.PlayBGM(uint8(cue.Arg))
			}
		}
	}
	if f.Tick < v.lastTick {
		v.swapErr = true
		ctx.Screen.SetPaletteColor(0, 0, 7, 0, 0) // Red: stale FrameState after extra bank flip
	}
	v.lastTick = f.Tick
	if v.confirmed && !v.swapErr && !csb.PlayingBGM() {
		v.swapErr = true
		ctx.Screen.SetPaletteColor(0, 0, 7, 0, 0) // Red: sticky CSB swap flag silenced BGM on later frame
	}
	if v.swapped && !v.swapErr && !v.confirmed && csb.PlayingBGM() {
		v.confirmed = true
		ctx.Screen.SetPaletteColor(0, 0, 0, 7, 0) // Bright green: SwapBank stopped A and started B song 1
	}
	ctx.Screen.ClearSprites()
	ctx.Screen.AddSprite(f.PlayerX, 96, 1, 2, 2, 0, false, false, false)
}

func main() {
	if err := segacd.RunMain(&app, shared.DualConfig()); err != nil {
		panic(err)
	}
}
`

// TestParitySegaCDDualCPUSoundBankSwap verifies live Sega CD Dual-CPU sound
// bank swapping (WriteMirroredCSB + csb.SwapBank inside MainApp.Draw) in both
// pipelined 1M/1M and Lockstep 1M/1M modes on headless Genesis Plus GX.
func TestParitySegaCDDualCPUSoundBankSwap(t *testing.T) {
	corePath := requireOrSkipLibretro(t)
	root := repoRootDir(t)

	brassSpec, _ := csb.LookupFMPreset("ym2612_brass")
	bassSpec, _ := csb.LookupFMPreset("ym2612_slap_bass")
	patchA := csb.PackFMPatch("lead", brassSpec.Alg, brassSpec.FB, 0xC0, 0, 0, brassSpec.Ops, 0xFF)
	patchB := csb.PackFMPatch("bass", bassSpec.Alg, bassSpec.FB, 0xC0, 0, 0, bassSpec.Ops, 0xFF)

	rawA, err := (&csb.Bank{
		Flags:     csb.FlagOPN8MHz,
		FMPatches: []csb.FMPatch{patchA},
		Songs: []csb.Song{{
			Name:         "act1",
			ClockMode:    csb.ClockTimerB,
			TimerB:       200,
			TickDiv:      1,
			BPM:          120,
			TicksPerBeat: 12,
			Tracks: [csb.ChannelCount][]byte{
				0: {csb.OpSetPatch, 0, csb.OpSetVol, 115, csb.OpDurMin + 4, 48, 52, csb.OpLoop, 0xFB, 0xFF},
			},
		}},
	}).Encode()
	if err != nil {
		t.Fatalf("encode BANKA.CSB: %v", err)
	}
	rawB, err := (&csb.Bank{
		Flags:     csb.FlagOPN8MHz,
		FMPatches: []csb.FMPatch{patchB},
		Songs: []csb.Song{
			{
				Name:         "act2_a",
				ClockMode:    csb.ClockTimerB,
				TimerB:       200,
				TickDiv:      1,
				BPM:          126,
				TicksPerBeat: 12,
				Tracks: [csb.ChannelCount][]byte{
					0: {csb.OpSetPatch, 0, csb.OpSetVol, 115, csb.OpDurMin + 4, 53, 57, csb.OpLoop, 0xFB, 0xFF},
				},
			},
			{
				Name:         "act2_b",
				ClockMode:    csb.ClockTimerB,
				TimerB:       195,
				TickDiv:      1,
				BPM:          146,
				TicksPerBeat: 12,
				Tracks: [csb.ChannelCount][]byte{
					1: {csb.OpSetPatch, 0, csb.OpSetVol, 120, csb.OpDurMin + 3, 60, 63, csb.OpLoop, 0xFB, 0xFF},
				},
			},
		},
	}).Encode()
	if err != nil {
		t.Fatalf("encode BANKB.CSB: %v", err)
	}

	cases := []struct {
		name         string
		lockstep     bool
		return2MTo1M bool
	}{
		{name: "Pipelined1M1M", lockstep: false, return2MTo1M: false},
		{name: "Lockstep1M1M", lockstep: true, return2MTo1M: false},
		{name: "Pipelined2MTo1MReturn", lockstep: false, return2MTo1M: true},
		{name: "Lockstep2MTo1MReturn", lockstep: true, return2MTo1M: true},
	}

	for _, tc := range cases {
		name := tc.name
		lockstepStr := "false"
		if tc.lockstep {
			lockstepStr = "true"
		}
		return2MStr := "false"
		if tc.return2MTo1M {
			return2MStr = "true"
		}
		t.Run(name, func(t *testing.T) {
			projDir := t.TempDir()
			for _, sub := range []string{"shared", "sim", "view", "data"} {
				if err := os.MkdirAll(filepath.Join(projDir, sub), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			goMod := "module example.com/scdcbswap\n\n" +
				"go 1.26.0\n\n" +
				"require github.com/danicat/chibiten v0.0.0\n\n" +
				"replace github.com/danicat/chibiten => " + root + "\n"
			toml := "title = \"SCD CSB SWAP\"\ntarget = \"segacd\"\nregion = \"us\"\n\n[segacd]\nmode = \"dual-cpu\"\nword_ram = \"1m\"\nmain_package = \"./view\"\nsub_package = \"./sim\"\ndata_dir = \"data\"\n"
			frameSrc := strings.ReplaceAll(scdDualCSBSwapFrameGo, "__LOCKSTEP__", lockstepStr)
			frameSrc = strings.ReplaceAll(frameSrc, "__RETURN_2M_TO_1M__", return2MStr)
			files := map[string][]byte{
				"go.mod":          []byte(goMod),
				"chibiten.toml":   []byte(toml),
				"shared/frame.go": []byte(frameSrc),
				"sim/main.go":     []byte(scdDualCSBSwapSimGo),
				"view/main.go":    []byte(scdDualCSBSwapViewGo),
				"data/BANKA.CSB":  rawA,
				"data/BANKB.CSB":  rawB,
			}
			for rel, content := range files {
				if err := os.WriteFile(filepath.Join(projDir, rel), content, 0o644); err != nil {
					t.Fatal(err)
				}
			}

			built := BuildSegaCDProject(t, projDir)
			rep := VerifyLibretroSegaCD(t, built.CUEPath, VerifyLibretroSegaCDConfig{
				CorePath:      corePath,
				Frames:        260,
				CaptureFrames: []int{240},
				Thresholds: libretro.VerifyThresholds{
					MinNonBlack:        100,
					MinColors:          2,
					MinUniqueFrames:    20,
					MinAudioRMS:        0.01,
					MaxAudioDropouts:   40,
					CheckAudioDropouts: true,
				},
			})
			if rep.AudioPeak < 0.05 {
				t.Fatalf("%s AudioPeak = %.5f, want >= 0.05", name, rep.AudioPeak)
			}
			f240 := rep.CapturedFrames[240]
			if f240 == nil {
				t.Fatalf("%s missing CapturedFrames[240]", name)
			}
			bg := f240.RGBAAt(16, 16)
			if bg.G < 200 || bg.B > 50 {
				t.Fatalf("%s frame 240 backdrop = %+v, want bright green confirming csb.SwapBank + PlayBGM(1) succeeded without Z80 stall", name, bg)
			}
		})
	}
}
