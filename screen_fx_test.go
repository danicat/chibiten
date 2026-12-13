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

package chibiten

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/internal/compiler"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

func TestSetHUDWindowHardwareAndDesktopNoBleed(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.SetPaletteColor(0, 1, 0, 7, 0) // Green: PlaneWindow HUD
	s.SetPaletteColor(0, 2, 7, 0, 0) // Red: PlaneA foreground
	s.SetPaletteColor(0, 3, 0, 0, 7) // Blue: PlaneB background

	s.LoadTile(1, solidTileBytes(1))
	s.LoadTile(2, solidTileBytes(2))
	s.LoadTile(3, solidTileBytes(3))

	// Fill PlaneWindow rows 0..1 with opaque high-priority HUD tile 1.
	for row := uint8(0); row < 2; row++ {
		for col := uint8(0); col < 40; col++ {
			s.SetTile(PlaneWindow, col, row, 1, 0, false, false, true)
		}
	}
	// Fill PlaneA (foreground depth) with striped red tile 2 on even columns (transparent odd columns)
	// across rows 0..31 so any bleed into rows 0..15 or vertical scroll would be immediately visible.
	for row := uint8(0); row < 32; row++ {
		for col := uint8(0); col < 64; col += 2 {
			s.SetTile(PlaneA, col, row, 2, 0, false, false, true)
		}
	}
	// Fill PlaneB with solid blue tile 3 across all rows.
	for row := uint8(0); row < 32; row++ {
		for col := uint8(0); col < 64; col++ {
			s.SetTile(PlaneB, col, row, 3, 0, false, false, false)
		}
	}

	s.SetHUDWindow(2)
	s.SetDualScroll(-17, 13, -5, 7)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	// Scanlines 0..15 must show pure stationary green HUD with zero PlaneA/PlaneB bleed.
	for _, y := range []int{0, 7, 8, 15} {
		for _, x := range []int{0, 8, 17, 160, 319} {
			r, g, b := readVRAMPixel(vdp, x, y)
			if r != 0 || g != 255 || b != 0 {
				t.Fatalf("HUD pixel (%d,%d) = (%d,%d,%d), want solid green (0,255,0)", x, y, r, g, b)
			}
		}
	}

	// Scanlines 16..223 must show diagonally scrolled PlaneA (red on even source columns) over PlaneB (blue).
	// PlaneA HScroll = -17 => source X = (x - (-17)) & 511 = (x + 17) & 511.
	// At x=0: srcX=17 -> cell 2 (even => red PlaneA). At x=8: srcX=25 -> cell 3 (odd => transparent => blue PlaneB).
	if r, g, b := readVRAMPixel(vdp, 0, 16); r != 255 || g != 0 || b != 0 {
		t.Fatalf("PlaneA foreground pixel (0,16) = (%d,%d,%d), want red (255,0,0)", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 8, 16); r != 0 || g != 0 || b != 255 {
		t.Fatalf("PlaneB background pixel (8,16) = (%d,%d,%d), want blue (0,0,255)", r, g, b)
	}

	// Idempotent SetHUDWindow(2) must be a zero-overhead no-op (winDirty stays false).
	s.SetHUDWindow(2)
	if s.winDirty {
		t.Fatalf("redundant SetHUDWindow(2) unexpectedly dirtied winDirty")
	}

	// SetHUDWindow(0) must hide Window Plane so PlaneA/PlaneB appear on rows 0..1.
	s.SetHUDWindow(0)
	if !s.winDirty {
		t.Fatalf("SetHUDWindow(0) must dirty winDirty when hiding active HUD")
	}
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()
	if r, g, b := readVRAMPixel(vdp, 0, 0); r != 255 || g != 0 || b != 0 {
		t.Fatalf("pixel (0,0) after SetHUDWindow(0) = (%d,%d,%d), want PlaneA red (255,0,0)", r, g, b)
	}
}

func TestParallaxBandsAndLineToCellTransition(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.SetPaletteColor(0, 1, 7, 0, 0) // Red
	s.SetPaletteColor(0, 2, 0, 7, 0) // Green
	s.SetPaletteColor(0, 3, 0, 0, 7) // Blue
	s.LoadTile(1, solidTileBytes(1))
	s.LoadTile(2, solidTileBytes(2))
	s.LoadTile(3, solidTileBytes(3))

	// Place landmark columns on PlaneB: col 1 = red, col 2 = green, col 3 = blue across rows 0..27.
	for row := uint8(0); row < 28; row++ {
		s.SetTile(PlaneB, 1, row, 1, 0, false, false, false)
		s.SetTile(PlaneB, 2, row, 2, 0, false, false, false)
		s.SetTile(PlaneB, 3, row, 3, 0, false, false, false)
	}

	// First enter slow 224-line HScrollLine mode on PlaneB, then switch to ParallaxBands.
	s.SetHScrollLine(PlaneB, 10, -8)
	if hMode, _ := s.effectiveScrollModes(); hMode != HScrollLine {
		t.Fatalf("expected HScrollLine after SetHScrollLine, got %d", hMode)
	}
	s.Commit()
	flushScreen(&s)

	var bands ParallaxBands
	bands.Add(0, 10, -8)           // Rows 0..9 show col 1 (red) at x=0
	bands.Add(10, 20, -16)         // Rows 10..19 show col 2 (green) at x=0
	bands.AddScaled(20, 28, 48, 1) // 48 >> 1 = 24 => offset -24 => col 3 (blue) at x=0
	if bands.Count != 3 {
		t.Fatalf("bands.Count = %d, want 3", bands.Count)
	}
	bands.Apply(&s, PlaneB)

	// Switching from SetHScrollLine -> ApplyHScrollBands must drop cleanly to HScrollCell!
	if hMode, _ := s.effectiveScrollModes(); hMode != HScrollCell {
		t.Fatalf("expected HScrollCell after ApplyHScrollBands, got %d (trapped in HScrollLine)", hMode)
	}
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()
	if vdp.HScrollMode != ebitenhost.HScrollCell {
		t.Fatalf("VDP HScrollMode = %v, want HScrollCell", vdp.HScrollMode)
	}

	// Verify coherent multi-row bands: zero tearing inside any band!
	for _, y := range []int{0, 40, 79} {
		if r, g, b := readVRAMPixel(vdp, 0, y); r != 255 || g != 0 || b != 0 {
			t.Fatalf("band 0 pixel (0,%d) = (%d,%d,%d), want red (255,0,0)", y, r, g, b)
		}
	}
	for _, y := range []int{80, 120, 159} {
		if r, g, b := readVRAMPixel(vdp, 0, y); r != 0 || g != 255 || b != 0 {
			t.Fatalf("band 1 pixel (0,%d) = (%d,%d,%d), want green (0,255,0)", y, r, g, b)
		}
	}
	for _, y := range []int{160, 200, 223} {
		if r, g, b := readVRAMPixel(vdp, 0, y); r != 0 || g != 0 || b != 255 {
			t.Fatalf("band 2 pixel (0,%d) = (%d,%d,%d), want blue (0,0,255)", y, r, g, b)
		}
	}

	// Verify ClearHScrollLines + SetHScrollStripRange also drops out of HScrollLine.
	s.SetHScrollLine(PlaneA, 5, -4)
	s.ClearHScrollLines(PlaneA)
	if hMode, _ := s.effectiveScrollModes(); hMode != HScrollCell {
		t.Fatalf("expected HScrollCell after ClearHScrollLines(PlaneA), got %d", hMode)
	}
	s.SetHScrollLine(PlaneB, 5, -4)
	s.SetHScrollStripRange(PlaneB, 0, 28, -8)
	if hMode, _ := s.effectiveScrollModes(); hMode != HScrollCell {
		t.Fatalf("expected HScrollCell after SetHScrollStripRange(PlaneB), got %d", hMode)
	}

	// Verify bands.SetOffset & bands.Reset.
	bands.SetOffset(0, -16)
	if bands.Bands[0].Offset != -16 {
		t.Fatalf("SetOffset did not update band 0")
	}
	bands.Reset()
	if bands.Count != 0 {
		t.Fatalf("Reset did not clear Count")
	}
}

func TestFadeAndLerpPaletteRGB333ZeroDiv(t *testing.T) {
	// Exhaustively verify channel math across all 8x8 pairs and all 256 alpha values:
	// exact endpoints, strict monotonicity, and exact mirror symmetry.
	for a := uint8(0); a <= 7; a++ {
		for b := uint8(0); b <= 7; b++ {
			var from, to, dst, rev [48]byte
			from[0] = a
			to[0] = b
			prev := a
			for alpha := 0; alpha <= 255; alpha++ {
				LerpPaletteRGB333(&dst, &from, &to, uint8(alpha))
				got := dst[0]
				if got > 7 {
					t.Fatalf("channel overflow for (%d->%d, alpha=%d): %d", a, b, alpha, got)
				}
				if alpha == 0 && got != a {
					t.Fatalf("alpha=0 mismatch for (%d->%d): got %d, want %d", a, b, got, a)
				}
				if alpha == 255 && got != b {
					t.Fatalf("alpha=255 mismatch for (%d->%d): got %d, want %d", a, b, got, b)
				}
				if b >= a && got < prev {
					t.Fatalf("non-monotonic up for (%d->%d) at alpha=%d: %d < %d", a, b, alpha, got, prev)
				}
				if b < a && got > prev {
					t.Fatalf("non-monotonic down for (%d->%d) at alpha=%d: %d > %d", a, b, alpha, got, prev)
				}
				LerpPaletteRGB333(&rev, &to, &from, uint8(255-alpha))
				if rev[0] != got {
					t.Fatalf("mirror asymmetry for (%d->%d) at alpha=%d: got %d vs rev %d", a, b, alpha, got, rev[0])
				}
				prev = got
			}
		}
	}

	// Verify Screen.FadePaletteRGB333 stages exact CRAM values and minimal dirty mask.
	var s Screen
	var from, to [48]byte
	for c := 0; c < 16; c++ {
		from[c*3+0] = uint8(c & 7)
		from[c*3+1] = 0
		from[c*3+2] = 7 - uint8(c&7)
		to[c*3+0] = 7 - uint8(c&7)
		to[c*3+1] = 7
		to[c*3+2] = uint8(c & 7)
	}
	s.FadePaletteRGB333(1, &from, &to, 0)
	if !s.cramAnyDirty {
		t.Fatalf("expected cramAnyDirty after initial FadePaletteRGB333")
	}
	for c := uint8(0); c < 16; c++ {
		want := RGB3(from[int(c)*3], from[int(c)*3+1], from[int(c)*3+2])
		if got := s.PaletteColor(1, c); got != want {
			t.Fatalf("alpha=0 pal[1][%d] = 0x%04X, want 0x%04X", c, got.Raw(), want.Raw())
		}
	}
	// Flushing and repeating identical fade must leave cramAnyDirty == false.
	flushScreen(&s)
	s.FadePaletteRGB333(1, &from, &to, 0)
	if s.cramAnyDirty {
		t.Fatalf("redundant identical FadePaletteRGB333 unexpectedly dirtied CRAM")
	}

	s.FadePaletteRGB333(1, &from, &to, 255)
	for c := uint8(0); c < 16; c++ {
		want := RGB3(to[int(c)*3], to[int(c)*3+1], to[int(c)*3+2])
		if got := s.PaletteColor(1, c); got != want {
			t.Fatalf("alpha=255 pal[1][%d] = 0x%04X, want 0x%04X", c, got.Raw(), want.Raw())
		}
	}

	// Verify clamping on >7 input channels.
	var hot [48]byte
	hot[0], hot[1], hot[2] = 9, 255, 8
	s.LoadPaletteRGB333(2, &hot)
	if got := s.PaletteColor(2, 0); got != RGB3(7, 7, 7) {
		t.Fatalf("LoadPaletteRGB333 clamp got 0x%04X, want 0x%04X", got.Raw(), RGB3(7, 7, 7).Raw())
	}

	// Verify exact single-slot CRAM dirty mask bit ordering for every color index 0..15
	// on both LoadPaletteRGB333 and FadePaletteRGB333, plus exact parity with LerpPaletteRGB333.
	var basePal, modPal, tmpPal [48]byte
	s.LoadPaletteRGB333(3, &basePal)
	flushScreen(&s)
	for idx := uint8(0); idx < 16; idx++ {
		modPal = basePal
		modPal[int(idx)*3] = 7
		s.LoadPaletteRGB333(3, &modPal)
		wantMask := uint16(1) << idx
		if s.cramDirtyMask[3] != wantMask {
			t.Fatalf("LoadPaletteRGB333 slot %d dirty mask = 0x%04X, want 0x%04X", idx, s.cramDirtyMask[3], wantMask)
		}
		flushScreen(&s)
		// Fade back toward basePal at alpha=128 should dirty ONLY slot idx and match LerpPaletteRGB333.
		s.FadePaletteRGB333(3, &modPal, &basePal, 128)
		if s.cramDirtyMask[3] != wantMask {
			t.Fatalf("FadePaletteRGB333 slot %d dirty mask = 0x%04X, want 0x%04X", idx, s.cramDirtyMask[3], wantMask)
		}
		LerpPaletteRGB333(&tmpPal, &modPal, &basePal, 128)
		wantCol := RGB3(tmpPal[int(idx)*3], tmpPal[int(idx)*3+1], tmpPal[int(idx)*3+2])
		if got := s.PaletteColor(3, idx); got != wantCol {
			t.Fatalf("FadePaletteRGB333 slot %d color = 0x%04X, want 0x%04X", idx, got.Raw(), wantCol.Raw())
		}
		// Reset slot back to basePal for next index check.
		s.LoadPaletteRGB333(3, &basePal)
		flushScreen(&s)
	}

	// Verify FadePaletteRGB333 out-of-range clamping (>7) and from==to fast path.
	var hotFrom, hotTo [48]byte
	hotFrom[0], hotFrom[1], hotFrom[2] = 12, 0, 200
	hotTo[0], hotTo[1], hotTo[2] = 0, 99, 255
	s.FadePaletteRGB333(2, &hotFrom, &hotTo, 128)
	LerpPaletteRGB333(&tmpPal, &hotFrom, &hotTo, 128)
	if got, want := s.PaletteColor(2, 0), RGB3(tmpPal[0], tmpPal[1], tmpPal[2]); got != want {
		t.Fatalf("FadePaletteRGB333 clamp mismatch: got 0x%04X, want 0x%04X", got.Raw(), want.Raw())
	}
	s.FadePaletteRGB333(2, &hotFrom, &hotFrom, 128)
	if got, want := s.PaletteColor(2, 0), RGB3(7, 0, 7); got != want {
		t.Fatalf("FadePaletteRGB333 from==to mismatch: got 0x%04X, want 0x%04X", got.Raw(), want.Raw())
	}
}

func TestMegaDriveCompileScreenFXAPIs(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	modDir := t.TempDir()
	goMod := "module screenfxcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + wd + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import "github.com/danicat/chibiten"

type G struct {
	bands chibiten.ParallaxBands
	pFrom [48]byte
	pTo   [48]byte
	pTmp  [48]byte
	camX  int32
	alpha uint8
}

func (g *G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *G) Update() error {
	g.camX += 2
	g.alpha++
	return nil
}
func (g *G) Draw(s *chibiten.Screen) {
	s.SetHUDWindow(2)
	s.SetDualScroll(int16(-g.camX), int16(g.camX>>1), int16(-(g.camX>>1)), int16(g.camX>>2))
	g.bands.Reset()
	g.bands.AddScaled(2, 14, g.camX, 2)
	g.bands.AddScaled(14, 28, g.camX, 1)
	g.bands.Apply(s, chibiten.PlaneB)
	chibiten.LerpPaletteRGB333(&g.pTmp, &g.pFrom, &g.pTo, g.alpha)
	s.FadePaletteRGB333(0, &g.pFrom, &g.pTo, g.alpha)
	s.LoadPaletteRGB333(1, &g.pTmp)
	s.ClearHScrollLines(chibiten.PlaneA)
	s.Commit()
}

var g G

func main() {
	_ = chibiten.Run(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := compiler.Build(compiler.BuildConfig{
		Dir:    modDir,
		Target: compiler.TargetMegaDrive,
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build(MegaDrive) failed for screen_fx APIs: %v", err)
	}
	if len(res.ROM) == 0 {
		t.Fatalf("expected non-empty compiled Mega Drive ROM")
	}
}
