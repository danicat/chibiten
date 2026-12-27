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

package palette

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
	"github.com/danicat/chibiten/internal/ir"
)

func TestGradRecipQ12TableExact(t *testing.T) {
	if gradRecipQ12[0] != 0 {
		t.Fatalf("gradRecipQ12[0] = %d, want 0", gradRecipQ12[0])
	}
	for d := 1; d < MaxRasterSplits; d++ {
		want := uint16((4096 + d/2) / d)
		if gradRecipQ12[d] != want {
			t.Fatalf("gradRecipQ12[%d] = %d, want %d", d, gradRecipQ12[d], want)
		}
	}
}

func TestPackUnpackRGB333(t *testing.T) {
	for r := uint8(0); r <= 7; r++ {
		for g := uint8(0); g <= 7; g++ {
			for b := uint8(0); b <= 7; b++ {
				packed := PackRGB333(r, g, b)
				if packed != chibiten.RGB3(r, g, b).Raw() {
					t.Fatalf("PackRGB333(%d,%d,%d) = 0x%04X, want 0x%04X", r, g, b, packed, chibiten.RGB3(r, g, b).Raw())
				}
				ur, ug, ub := UnpackRGB333(packed)
				if ur != r || ug != g || ub != b {
					t.Fatalf("UnpackRGB333(0x%04X) = (%d,%d,%d), want (%d,%d,%d)", packed, ur, ug, ub, r, g, b)
				}
			}
		}
	}
	// Verify channel clamping above 7.
	if got := PackRGB333(9, 255, 8); got != PackRGB333(7, 7, 7) {
		t.Fatalf("PackRGB333 clamp = 0x%04X, want 0x%04X", got, PackRGB333(7, 7, 7))
	}
}

func TestOperatorSpriteAttr(t *testing.T) {
	if SpriteOperatorPalette != 3 || SpriteHighlightIndex != 14 || SpriteShadowIndex != 15 {
		t.Fatalf("unexpected operator constants: pal=%d hi=%d sh=%d", SpriteOperatorPalette, SpriteHighlightIndex, SpriteShadowIndex)
	}
	got := OperatorSpriteAttr(0x0123, false, false, false)
	want := uint16(0x0123) | (3 << 13)
	if got != want {
		t.Fatalf("OperatorSpriteAttr basic = 0x%04X, want 0x%04X", got, want)
	}
	gotAll := OperatorSpriteAttr(0xFFFF, true, true, true)
	wantAll := uint16(0x07FF) | (1 << 11) | (1 << 12) | (3 << 13) | (1 << 15)
	if gotAll != wantAll {
		t.Fatalf("OperatorSpriteAttr all flags = 0x%04X, want 0x%04X", gotAll, wantAll)
	}
}

func TestRasterTableValidationAndSorting(t *testing.T) {
	var tbl RasterTable

	// Out-of-range scanline.
	if err := tbl.Add(224, 0, PackRGB333(1, 2, 3)); err != ErrLineOutOfRange {
		t.Fatalf("line 224 err = %v, want %v", err, ErrLineOutOfRange)
	}
	if err := tbl.AddColor(255, 0, PackRGB333(1, 2, 3)); err != ErrLineOutOfRange {
		t.Fatalf("AddColor line 255 err = %v, want %v", err, ErrLineOutOfRange)
	}

	// Empty / over-cap color counts.
	if err := tbl.Add(10, 0); err != ErrColorCount {
		t.Fatalf("0 colors err = %v, want %v", err, ErrColorCount)
	}
	if err := tbl.Add(10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0); err != ErrColorCount {
		t.Fatalf("9 colors err = %v, want %v", err, ErrColorCount)
	}

	// CRAM index bounds.
	if err := tbl.Add(10, 64, PackRGB333(1, 1, 1)); err != ErrCRAMOutOfRange {
		t.Fatalf("startIndex 64 err = %v, want %v", err, ErrCRAMOutOfRange)
	}
	if err := tbl.Add(10, 60, 1, 2, 3, 4, 5); err != ErrCRAMOutOfRange {
		t.Fatalf("startIndex 60 + 5 err = %v, want %v", err, ErrCRAMOutOfRange)
	}
	if err := tbl.AddColor(10, 64, 0); err != ErrCRAMOutOfRange {
		t.Fatalf("AddColor cramIndex 64 err = %v, want %v", err, ErrCRAMOutOfRange)
	}

	// Out-of-order inserts must remain strictly sorted and mask CRAM bits to 0x0EEE.
	if err := tbl.Add(100, 0, 0xFFFF); err != nil {
		t.Fatalf("Add line 100: %v", err)
	}
	if err := tbl.Add(20, 4, PackRGB333(1, 0, 0), PackRGB333(0, 7, 0)); err != nil {
		t.Fatalf("Add line 20: %v", err)
	}
	if err := tbl.AddColor(0, 0, PackRGB333(0, 0, 5)); err != nil {
		t.Fatalf("AddColor line 0: %v", err)
	}
	if err := tbl.AddSlice(60, 56, []uint16{0x0200, 0x0400, 0x0600, 0x0800, 0x0A00, 0x0C00, 0x0E00, 0x0EEE}); err != nil {
		t.Fatalf("AddSlice line 60 (8 colors at 56..63): %v", err)
	}

	if tbl.Count != 4 {
		t.Fatalf("tbl.Count = %d, want 4", tbl.Count)
	}
	wantLines := []uint8{0, 20, 60, 100}
	for i, wl := range wantLines {
		if tbl.Splits[i].Line != wl {
			t.Fatalf("Splits[%d].Line = %d, want %d", i, tbl.Splits[i].Line, wl)
		}
	}
	if tbl.Splits[3].Colors[0] != 0x0EEE {
		t.Fatalf("masked color = 0x%04X, want 0x0EEE", tbl.Splits[3].Colors[0])
	}

	// Duplicate scanline rejected without mutating table.
	if err := tbl.Add(20, 1, PackRGB333(7, 7, 7)); err != ErrDuplicateLine {
		t.Fatalf("duplicate line 20 err = %v, want %v", err, ErrDuplicateLine)
	}
	if tbl.Count != 4 {
		t.Fatalf("tbl.Count mutated after duplicate error: got %d, want 4", tbl.Count)
	}

	// Capacity check: fill up to MaxRasterSplits (64), then verify 65th fails.
	tbl.Reset()
	if tbl.Count != 0 {
		t.Fatalf("Reset did not zero Count: %d", tbl.Count)
	}
	for i := uint8(0); i < MaxRasterSplits; i++ {
		if err := tbl.AddColor(i*2, 0, PackRGB333(i&7, 0, 0)); err != nil {
			t.Fatalf("fill split %d: %v", i, err)
		}
	}
	if err := tbl.AddColor(200, 0, PackRGB333(7, 7, 7)); err != ErrTableFull {
		t.Fatalf("65th split err = %v, want %v", err, ErrTableFull)
	}

	// ApplyRasterTable validation checks.
	var scr chibiten.Screen
	if err := ApplyRasterTable(nil, &tbl); err != ErrNilScreen {
		t.Fatalf("ApplyRasterTable nil screen err = %v, want %v", err, ErrNilScreen)
	}
	if err := ApplyRasterTable(&scr, nil); err != ErrNilTable {
		t.Fatalf("ApplyRasterTable nil table err = %v, want %v", err, ErrNilTable)
	}

	// Manually constructed invalid tables must fail fast.
	badCount := RasterTable{Count: MaxRasterSplits + 1}
	if err := ApplyRasterTable(&scr, &badCount); err != ErrTableFull {
		t.Fatalf("manual count overflow err = %v, want %v", err, ErrTableFull)
	}
	badUnsorted := RasterTable{Count: 2}
	badUnsorted.Splits[0] = RasterSplit{Line: 40, StartIndex: 0, Count: 1}
	badUnsorted.Splits[1] = RasterSplit{Line: 20, StartIndex: 0, Count: 1}
	if err := ApplyRasterTable(&scr, &badUnsorted); err != ErrUnsortedSplits {
		t.Fatalf("manual unsorted err = %v, want %v", err, ErrUnsortedSplits)
	}
	badDup := RasterTable{Count: 2}
	badDup.Splits[0] = RasterSplit{Line: 40, StartIndex: 0, Count: 1}
	badDup.Splits[1] = RasterSplit{Line: 40, StartIndex: 1, Count: 1}
	if err := ApplyRasterTable(&scr, &badDup); err != ErrDuplicateLine {
		t.Fatalf("manual duplicate err = %v, want %v", err, ErrDuplicateLine)
	}
	badColors := RasterTable{Count: 1}
	badColors.Splits[0] = RasterSplit{Line: 10, StartIndex: 0, Count: MaxColorsPerLine + 1}
	if err := ApplyRasterTable(&scr, &badColors); err != ErrColorCount {
		t.Fatalf("manual color count err = %v, want %v", err, ErrColorCount)
	}
	badCRAM := RasterTable{Count: 1}
	badCRAM.Splits[0] = RasterSplit{Line: 10, StartIndex: 62, Count: 3}
	if err := ApplyRasterTable(&scr, &badCRAM); err != ErrCRAMOutOfRange {
		t.Fatalf("manual CRAM range err = %v, want %v", err, ErrCRAMOutOfRange)
	}
}

func TestAddGradientEndpointsMonotonicityAndErrors(t *testing.T) {
	var tbl RasterTable

	// Validation errors.
	if err := tbl.AddGradient(224, 224, 1, 0, 0, 0x0EEE); err != ErrLineOutOfRange {
		t.Fatalf("startLine 224 err = %v, want %v", err, ErrLineOutOfRange)
	}
	if err := tbl.AddGradient(0, 224, 4, 0, 0, 0x0EEE); err != ErrLineOutOfRange {
		t.Fatalf("endLine 224 err = %v, want %v", err, ErrLineOutOfRange)
	}
	if err := tbl.AddGradient(80, 40, 4, 0, 0, 0x0EEE); err != ErrInvalidGradient {
		t.Fatalf("startLine > endLine err = %v, want %v", err, ErrInvalidGradient)
	}
	if err := tbl.AddGradient(0, 80, 0, 0, 0, 0x0EEE); err != ErrInvalidGradient {
		t.Fatalf("step 0 err = %v, want %v", err, ErrInvalidGradient)
	}
	if err := tbl.AddGradient(0, 80, 4, 64, 0, 0x0EEE); err != ErrCRAMOutOfRange {
		t.Fatalf("cramIndex 64 err = %v, want %v", err, ErrCRAMOutOfRange)
	}

	// Atomicity on table overflow (0..200 step 1 needs 201 > 64 entries).
	if err := tbl.AddColor(220, 0, PackRGB333(1, 2, 3)); err != nil {
		t.Fatalf("seed line 220: %v", err)
	}
	if err := tbl.AddGradient(0, 200, 1, 0, 0, 0x0EEE); err != ErrTableFull {
		t.Fatalf("overflow gradient err = %v, want %v", err, ErrTableFull)
	}
	if tbl.Count != 1 {
		t.Fatalf("table mutated on overflow gradient: Count=%d, want 1", tbl.Count)
	}

	// Atomicity on duplicate line collision.
	if err := tbl.AddGradient(200, 223, 10, 0, 0, 0x0EEE); err != ErrDuplicateLine {
		t.Fatalf("colliding gradient err = %v, want %v", err, ErrDuplicateLine)
	}
	if tbl.Count != 1 {
		t.Fatalf("table mutated on colliding gradient: Count=%d, want 1", tbl.Count)
	}

	// Single-step gradient.
	tbl.Reset()
	cSingle := PackRGB333(2, 5, 7)
	if err := tbl.AddGradient(32, 32, 8, 5, cSingle, PackRGB333(7, 0, 0)); err != nil {
		t.Fatalf("single-step gradient: %v", err)
	}
	if tbl.Count != 1 || tbl.Splits[0].Line != 32 || tbl.Splits[0].StartIndex != 5 || tbl.Splits[0].Colors[0] != cSingle {
		t.Fatalf("single-step split = %+v", tbl.Splits[0])
	}

	// Exhaustive monotonicity, exact endpoint, and accuracy check across all channel pairs
	// and step counts 2..MaxRasterSplits (64).
	for _, nSteps := range []uint8{2, 3, 4, 5, 7, 8, 12, 16, 28, 33, 63, 64} {
		endLine := (nSteps - 1) * 3
		for fromC := uint8(0); fromC <= 7; fromC++ {
			for toC := uint8(0); toC <= 7; toC++ {
				tbl.Reset()
				fromCol := PackRGB333(fromC, 7-fromC, fromC)
				toCol := PackRGB333(toC, 7-toC, toC)
				if err := tbl.AddGradient(0, endLine, 3, 0, fromCol, toCol); err != nil {
					t.Fatalf("AddGradient(steps=%d, %d->%d): %v", nSteps, fromC, toC, err)
				}
				if tbl.Count != nSteps {
					t.Fatalf("steps=%d: Count=%d, want %d", nSteps, tbl.Count, nSteps)
				}
				if tbl.Splits[0].Colors[0] != fromCol {
					t.Fatalf("steps=%d start color = 0x%04X, want 0x%04X", nSteps, tbl.Splits[0].Colors[0], fromCol)
				}
				if tbl.Splits[nSteps-1].Colors[0] != toCol {
					t.Fatalf("steps=%d end color = 0x%04X, want 0x%04X", nSteps, tbl.Splits[nSteps-1].Colors[0], toCol)
				}

				prevR, prevG, _ := UnpackRGB333(tbl.Splits[0].Colors[0])
				for i := uint8(1); i < nSteps; i++ {
					r, g, b := UnpackRGB333(tbl.Splits[i].Colors[0])
					if fromC <= toC && r < prevR {
						t.Fatalf("steps=%d %d->%d R not monotonic at %d: %d -> %d", nSteps, fromC, toC, i, prevR, r)
					}
					if fromC >= toC && r > prevR {
						t.Fatalf("steps=%d %d->%d R not monotonic at %d: %d -> %d", nSteps, fromC, toC, i, prevR, r)
					}
					if (7-fromC) <= (7-toC) && g < prevG {
						t.Fatalf("steps=%d G not monotonic at %d: %d -> %d", nSteps, i, prevG, g)
					}
					if (7-fromC) >= (7-toC) && g > prevG {
						t.Fatalf("steps=%d G not monotonic at %d: %d -> %d", nSteps, i, prevG, g)
					}
					if b != r {
						t.Fatalf("steps=%d B=%d != R=%d at %d", nSteps, b, r, i)
					}
					ideal := float64(fromC) + float64(int(toC)-int(fromC))*float64(i)/float64(nSteps-1)
					if math.Abs(float64(r)-ideal) > 0.6 {
						t.Fatalf("steps=%d %d->%d at %d: got %d, ideal %.3f", nSteps, fromC, toC, i, r, ideal)
					}
					prevR, prevG = r, g
				}
			}
		}
	}
}

type paletteTestGame struct {
	inited      bool
	enableSH    bool
	applyRaster bool
	clearAll    bool
}

func (g *paletteTestGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *paletteTestGame) Update() error { return nil }

func (g *paletteTestGame) Draw(s *chibiten.Screen) {
	if !g.inited {
		// Base backdrop: black at CRAM[0].
		s.SetBackdrop(0, 0)
		s.SetPaletteColor(0, 0, 0, 0, 0)
		// Palette 0 index 1: bright red (6,0,0 -> 219,0,0 in 8-bit).
		s.SetPaletteColor(0, 1, 6, 0, 0)
		// Palette 1 index 1..2: initial green/yellow for multi-color split test.
		s.SetPaletteColor(1, 1, 0, 6, 0)
		s.SetPaletteColor(1, 2, 6, 6, 0)

		var solid1, solid2, hiOpTile, shOpTile [32]byte
		for i := 0; i < 32; i++ {
			solid1[i] = 0x11
			solid2[i] = 0x22
			hiOpTile[i] = (SpriteHighlightIndex << 4) | SpriteHighlightIndex
			shOpTile[i] = (SpriteShadowIndex << 4) | SpriteShadowIndex
		}
		s.LoadTile(1, solid1)
		s.LoadTile(2, solid2)
		s.LoadTile(3, hiOpTile)
		s.LoadTile(4, shOpTile)

		// Column 2 (x=16..23): low-priority red tile (becomes Shadow when S/H is ON).
		s.SetTile(chibiten.PlaneA, 2, 4, 1, 0, false, false, false)
		// Columns 4..6 (x=32..55, y=32..39): high-priority red tiles (Normal base under S/H).
		s.SetTile(chibiten.PlaneA, 4, 4, 1, 0, false, false, true)
		s.SetTile(chibiten.PlaneA, 5, 4, 1, 0, false, false, true)
		s.SetTile(chibiten.PlaneA, 6, 4, 1, 0, false, false, true)

		// Column 10 (x=80..87): Palette 1 color 1 & 2 across top and bottom for multi-color split verification.
		s.SetTile(chibiten.PlaneA, 10, 10, 1, 1, false, false, true) // y=80..87 (before line 128 split)
		s.SetTile(chibiten.PlaneA, 11, 10, 2, 1, false, false, true)
		s.SetTile(chibiten.PlaneA, 10, 18, 1, 1, false, false, true) // y=144..151 (after line 128 split)
		s.SetTile(chibiten.PlaneA, 11, 18, 2, 1, false, false, true)

		// Sprite 0: Palette 3 highlight operator over column 5 (x=40, y=32).
		s.SetSpriteRaw(0, 40, 32, 0, OperatorSpriteAttr(3, false, false, true))
		// Sprite 1: Palette 3 shadow operator over column 6 (x=48, y=32).
		s.SetSpriteRaw(1, 48, 32, 0, OperatorSpriteAttr(4, false, false, true))

		g.inited = true
	}

	if g.clearAll {
		g.clearAll = false
		ClearRasterTable(s)
		SetShadowHighlight(s, false)
		s.Commit()
		return
	}

	if g.applyRaster {
		g.applyRaster = false
		var tbl RasterTable
		// Aurora backdrop gradient on CRAM[0] from deep blue (0,0,7) at line 0 to bright cyan (0,7,7) at line 112.
		if err := tbl.AddGradient(0, 112, 16, 0, PackRGB333(0, 0, 7), PackRGB333(0, 7, 7)); err != nil {
			panic(err)
		}
		// Multi-color HBlank split at line 128 changing Palette 1 index 1..2 (CRAM 17..18) to magenta and white.
		if err := tbl.Add(128, 17, PackRGB333(7, 0, 7), PackRGB333(7, 7, 7)); err != nil {
			panic(err)
		}
		// Second backdrop band at line 160 -> deep violet (4,0,6).
		if err := tbl.Add(160, 0, PackRGB333(4, 0, 6)); err != nil {
			panic(err)
		}
		if err := ApplyRasterTable(s, &tbl); err != nil {
			panic(err)
		}
	}

	SetShadowHighlight(s, g.enableSH)
	s.Commit()
}

func TestDesktopRasterGradientAndShadowHighlightPixels(t *testing.T) {
	t.Cleanup(func() {
		ClearRasterTable(nil)
		SetShadowHighlight(nil, false)
		ebitenhost.ResetDesktopHooks()
	})

	g := &paletteTestGame{enableSH: true, applyRaster: true}
	host := chibiten.NewHeadlessHost(g)

	px := func(x, y int) (uint8, uint8, uint8) {
		off := (y*ebitenhost.ScreenWidth + x) * 4
		return host.VDP.FrameRGBA[off], host.VDP.FrameRGBA[off+1], host.VDP.FrameRGBA[off+2]
	}

	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 1 failed: %v", err)
	}
	if !IsShadowHighlightEnabled() {
		t.Fatalf("IsShadowHighlightEnabled() = false, want true")
	}

	// Base CRAM must remain uncorrupted after RenderFrame restores HBlank edits.
	if host.VDP.CRAM[0][0] != 0 {
		t.Fatalf("base CRAM[0][0] corrupted: 0x%04X", host.VDP.CRAM[0][0])
	}
	if host.VDP.CRAM[1][1] != PackRGB333(0, 6, 0) {
		t.Fatalf("base CRAM[1][1] corrupted: 0x%04X", host.VDP.CRAM[1][1])
	}

	// 1. Backdrop raster gradient pixels (backdrop sits at Shadow shade under S/H -> 50% luminance).
	// Line 0: PackRGB333(0,0,7) -> RGBA (0,0,255) -> Shadow (0,0,127).
	if r, gr, b := px(0, 0); r != 0 || gr != 0 || b != 127 {
		t.Fatalf("line 0 aurora backdrop (S/H shadow) = (%d,%d,%d), want (0,0,127)", r, gr, b)
	}
	// Line 112: PackRGB333(0,7,7) -> RGBA (0,255,255) -> Shadow (0,127,127).
	if r, gr, b := px(0, 112); r != 0 || gr != 127 || b != 127 {
		t.Fatalf("line 112 aurora backdrop (S/H shadow) = (%d,%d,%d), want (0,127,127)", r, gr, b)
	}
	// Line 160: PackRGB333(4,0,6) -> RGBA (146,0,219) -> Shadow (73,0,109).
	if r, gr, b := px(0, 160); r != 73 || gr != 0 || b != 109 {
		t.Fatalf("line 160 violet backdrop (S/H shadow) = (%d,%d,%d), want (73,0,109)", r, gr, b)
	}
	// Verify gradient green channel increases monotonically from line 0 to line 112.
	var prevG uint8
	for y := 0; y <= 112; y += 16 {
		_, gr, _ := px(0, y)
		if gr < prevG {
			t.Fatalf("backdrop green channel decreased at line %d: %d < %d", y, gr, prevG)
		}
		prevG = gr
	}

	// 2. Shadow/Highlight compositing on tiles and Palette 3 operator sprites.
	// Palette 0 index 1 = (6,0,0) -> normal RGBA (219,0,0), shadow (109,0,0), highlight (128+109=237, 128, 128).
	if r, gr, b := px(18, 34); r != 109 || gr != 0 || b != 0 {
		t.Fatalf("low-prio tile under S/H = (%d,%d,%d), want shadow (109,0,0)", r, gr, b)
	}
	if r, gr, b := px(34, 34); r != 219 || gr != 0 || b != 0 {
		t.Fatalf("high-prio tile under S/H = (%d,%d,%d), want normal (219,0,0)", r, gr, b)
	}
	if r, gr, b := px(42, 34); r != 237 || gr != 128 || b != 128 {
		t.Fatalf("highlight operator sprite over high-prio tile = (%d,%d,%d), want (237,128,128)", r, gr, b)
	}
	if r, gr, b := px(50, 34); r != 109 || gr != 0 || b != 0 {
		t.Fatalf("shadow operator sprite over high-prio tile = (%d,%d,%d), want (109,0,0)", r, gr, b)
	}

	// 3. Multi-color HBlank split at line 128 on high-priority Palette 1 tiles.
	// Before split (y=82): CRAM[1][1] = (0,6,0) -> (0,219,0), CRAM[1][2] = (6,6,0) -> (219,219,0).
	if r, gr, b := px(82, 82); r != 0 || gr != 219 || b != 0 {
		t.Fatalf("pre-split Pal1[1] = (%d,%d,%d), want (0,219,0)", r, gr, b)
	}
	if r, gr, b := px(90, 82); r != 219 || gr != 219 || b != 0 {
		t.Fatalf("pre-split Pal1[2] = (%d,%d,%d), want (219,219,0)", r, gr, b)
	}
	// After split (y=146): CRAM[1][1] = (7,0,7) -> (255,0,255), CRAM[1][2] = (7,7,7) -> (255,255,255).
	if r, gr, b := px(82, 146); r != 255 || gr != 0 || b != 255 {
		t.Fatalf("post-split Pal1[1] = (%d,%d,%d), want (255,0,255)", r, gr, b)
	}
	if r, gr, b := px(90, 146); r != 255 || gr != 255 || b != 255 {
		t.Fatalf("post-split Pal1[2] = (%d,%d,%d), want (255,255,255)", r, gr, b)
	}

	// 4. Disable S/H while keeping raster splits active -> full 100% brightness aurora.
	g.enableSH = false
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 2 (S/H off) failed: %v", err)
	}
	if IsShadowHighlightEnabled() {
		t.Fatalf("IsShadowHighlightEnabled() = true, want false")
	}
	if r, gr, b := px(0, 0); r != 0 || gr != 0 || b != 255 {
		t.Fatalf("line 0 aurora backdrop (S/H off) = (%d,%d,%d), want (0,0,255)", r, gr, b)
	}
	if r, gr, b := px(0, 112); r != 0 || gr != 255 || b != 255 {
		t.Fatalf("line 112 aurora backdrop (S/H off) = (%d,%d,%d), want (0,255,255)", r, gr, b)
	}
	if r, gr, b := px(18, 34); r != 219 || gr != 0 || b != 0 {
		t.Fatalf("low-prio tile with S/H off = (%d,%d,%d), want normal (219,0,0)", r, gr, b)
	}

	// 5. Clear raster splits via empty ApplyRasterTable and verify base colors return cleanly.
	var empty RasterTable
	if err := ApplyRasterTable(&chibiten.Screen{}, &empty); err != nil {
		t.Fatalf("ApplyRasterTable empty: %v", err)
	}
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 3 (empty table clear) failed: %v", err)
	}
	if r, gr, b := px(0, 0); r != 0 || gr != 0 || b != 0 {
		t.Fatalf("empty-table cleared line 0 backdrop = (%d,%d,%d), want (0,0,0)", r, gr, b)
	}
	if r, gr, b := px(82, 146); r != 0 || gr != 219 || b != 0 {
		t.Fatalf("empty-table cleared line 146 Pal1[1] = (%d,%d,%d), want (0,219,0)", r, gr, b)
	}

	// 6. Line-0-only split + explicit ClearRasterTable cleanup.
	var line0Only RasterTable
	if err := line0Only.AddColor(0, 0, PackRGB333(0, 5, 0)); err != nil {
		t.Fatalf("AddColor line 0: %v", err)
	}
	if err := ApplyRasterTable(&chibiten.Screen{}, &line0Only); err != nil {
		t.Fatalf("ApplyRasterTable line0Only: %v", err)
	}
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 4 (line0Only) failed: %v", err)
	}
	if r, gr, b := px(0, 0); r != 0 || gr != 182 || b != 0 {
		t.Fatalf("line0Only line 0 backdrop = (%d,%d,%d), want (0,182,0)", r, gr, b)
	}
	g.clearAll = true
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 5 (clear all) failed: %v", err)
	}
	if r, gr, b := px(0, 0); r != 0 || gr != 0 || b != 0 {
		t.Fatalf("cleared line 0 backdrop = (%d,%d,%d), want (0,0,0)", r, gr, b)
	}
}

func TestDesktopHooksConcurrentRaceSafety(t *testing.T) {
	t.Cleanup(func() {
		ClearRasterTable(nil)
		SetShadowHighlight(nil, false)
		ebitenhost.ResetDesktopHooks()
	})

	vdp := ebitenhost.NewVDPRenderer()
	var scr chibiten.Screen
	var tbl RasterTable
	if err := tbl.AddGradient(0, 192, 16, 0, PackRGB333(0, 0, 7), PackRGB333(7, 0, 7)); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			if i%2 == 0 {
				_ = ApplyRasterTable(&scr, &tbl)
				SetShadowHighlight(nil, true)
			} else {
				ClearRasterTable(&scr)
				SetShadowHighlight(nil, false)
			}
			_ = IsShadowHighlightEnabled()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			vdp.RenderFrame()
		}
	}()
	wg.Wait()
}

func TestMegaDrive68KCompileXPalette(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Clean(filepath.Join(wd, "..", ".."))
	modDir := t.TempDir()
	goMod := "module xpalettecheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/x/palette"
)

type G struct {
	inited bool
	frame  uint16
	tbl    palette.RasterTable
	pair   [2]uint16
}

func (g *G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }

func (g *G) Update() error {
	g.frame++
	return nil
}

func (g *G) Draw(s *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		palette.SetShadowHighlight(s, true)
		var hiTile [32]byte
		hiByte := (palette.SpriteHighlightIndex << 4) | palette.SpriteHighlightIndex
		for i := 0; i < 32; i++ {
			hiTile[i] = hiByte
		}
		s.LoadTile(1, hiTile)
		s.SetSpriteRaw(0, 64, 64, 0, palette.OperatorSpriteAttr(1, false, false, true))

		g.tbl.Reset()
		c0 := palette.PackRGB333(0, 0, 5)
		c1 := palette.PackRGB333(0, 6, 7)
		r, gr, b := palette.UnpackRGB333(c1)
		_ = g.tbl.AddGradient(0, 112, 16, 0, c0, palette.PackRGB333(r, gr, b))
		g.pair[0] = palette.PackRGB333(7, 0, 7)
		g.pair[1] = palette.PackRGB333(7, 7, 7)
		_ = g.tbl.Add(128, 17, g.pair[:]...)
		_ = g.tbl.AddColor(160, 0, palette.PackRGB333(3, 0, 5))
		_ = g.tbl.AddSlice(192, 1, g.pair[:])
		_ = palette.ApplyRasterTable(s, &g.tbl)
	}
	if g.frame == 120 && palette.IsShadowHighlightEnabled() {
		palette.ClearRasterTable(s)
		palette.SetShadowHighlight(s, false)
	}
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

	chkRes, err := checker.LoadAndCheck(checker.Config{Dir: modDir}, ".")
	if err != nil {
		t.Fatalf("Strict Hardware Go checker failed for x/palette:\n%v", err)
	}
	for _, sym := range chkRes.WRAMProfile.Symbols {
		if sym.Pkg == "github.com/danicat/chibiten/x/palette" {
			if sym.Name == "gradRecipQ12" {
				t.Fatalf("gradRecipQ12 spilled into WRAM (%s, %d B); expected ROM .rodata", sym.Segment, sym.Bytes)
			}
			if sym.Segment == ".data" {
				t.Fatalf("x/palette symbol %s spilled into mutable .data (%d B); expected .bss", sym.Name, sym.Bytes)
			}
		}
	}
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "XPALETTE TEST",
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build(TargetMegaDrive) failed for x/palette: %v", err)
	}
	if len(res.ROM) < 65536 {
		t.Fatalf("unexpected short Mega Drive ROM: %d bytes", len(res.ROM))
	}
	if res.Program == nil || len(res.Program.Units) == 0 || res.Program.Units[0].HBlankSymbol == "" {
		t.Fatalf("expected Level 4 HBlank ISR symbol to be linked for x/palette raster splits")
	}
	// Verify AddGradient compiles with zero divisions or multiplies on 68000.
	foundAddGrad := false
	for _, fn := range res.Program.Units[0].Funcs {
		if strings.Contains(fn.Name, "AddGradient") {
			foundAddGrad = true
			for _, blk := range fn.Blocks {
				for _, val := range blk.Instrs {
					if val.Op == ir.OpDiv || val.Op == ir.OpMod || val.Op == ir.OpMul {
						t.Fatalf("AddGradient IR emitted forbidden op %v in %s", val.Op, fn.Name)
					}
				}
			}
		}
	}
	if !foundAddGrad {
		t.Fatalf("expected AddGradient function in lowered 68000 IR")
	}

	// Verify x/palette also compiles cleanly under Sega CD target tags (chibiten_md,chibiten_scd).
	scdRes, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetSegaCD,
		Dir:    modDir,
		Title:  "XPALETTE SCD",
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build(TargetSegaCD) failed for x/palette: %v", err)
	}
	if len(scdRes.ROM) == 0 {
		t.Fatalf("expected non-empty Sega CD ISO for x/palette")
	}
}

func TestMDRasterStateDownwardShiftAndLine0Restore(t *testing.T) {
	var st mdRasterState
	var scr chibiten.Screen

	// Base palette color: gray (2,2,2).
	baseGray := PackRGB333(2, 2, 2)
	scr.SetPaletteEntry(0, 0, chibiten.ColorFromRaw(baseGray))

	// Frame 1: single split at line 128 (interval=128 -> only one callback per frame).
	var tbl RasterTable
	c128 := PackRGB333(7, 0, 0)
	if err := tbl.AddColor(128, 0, c128); err != nil {
		t.Fatal(err)
	}
	interval, updateCb := st.apply(&scr, &tbl, 1)
	if interval != 128 || !updateCb {
		t.Fatalf("frame 1 apply = (%d, %v), want (128, true)", interval, updateCb)
	}
	// VBlank advances frameSeq 1 -> 2; line 128 fires.
	sp := st.nextSplitForLine(128, 2)
	if sp == nil || sp.Line != 128 || sp.Colors[0] != c128 {
		t.Fatalf("frame 1 line 128 split = %+v, want line 128 color 0x%04X", sp, c128)
	}

	// Frame 2: shift first split DOWNWARD to line 144 (144 > lastLine 128).
	// Previously line <= mdRasterLastLine failed and dropped every downward frame!
	tbl.Reset()
	c144 := PackRGB333(0, 7, 0)
	if err := tbl.AddColor(144, 0, c144); err != nil {
		t.Fatal(err)
	}
	interval, updateCb = st.apply(&scr, &tbl, 2)
	if interval != 144 || !updateCb {
		t.Fatalf("frame 2 apply = (%d, %v), want (144, true)", interval, updateCb)
	}
	// VBlank advances frameSeq 2 -> 3; line 144 fires.
	sp = st.nextSplitForLine(144, 3)
	if sp == nil || sp.Line != 144 || sp.Colors[0] != c144 {
		t.Fatalf("frame 2 downward split at 144 dropped: got %+v", sp)
	}

	// Frame 3: shift downward AGAIN to line 160, called EARLY during Frame 3 BEFORE line 144 fires!
	// Wait: frame 3's seq is 3; stage new table [160] at seq=3, simulate a new frame 3 callback at 144
	// (no early swap), then VBlank seq=4 fires 160!
	tbl.Reset()
	c160 := PackRGB333(0, 0, 7)
	if err := tbl.AddColor(160, 0, c160); err != nil {
		t.Fatal(err)
	}
	interval, updateCb = st.apply(&scr, &tbl, 3)
	if interval != 160 || !updateCb {
		t.Fatalf("frame 3 apply = (%d, %v), want (160, true)", interval, updateCb)
	}
	// VBlank advances frameSeq 3 -> 4; line 160 fires.
	sp = st.nextSplitForLine(160, 4)
	if sp == nil || sp.Line != 160 || sp.Colors[0] != c160 {
		t.Fatalf("frame 3 downward split at 160 dropped: got %+v", sp)
	}

	// Early mid-frame update before current frame's split fires must NOT swap early.
	tbl.Reset()
	c176 := PackRGB333(7, 7, 0)
	if err := tbl.AddColor(176, 0, c176); err != nil {
		t.Fatal(err)
	}
	// VBlank already bumped seq to 5 for the frame currently scanning out (still armed for 160).
	_, _ = st.apply(&scr, &tbl, 5)
	// Current frame (seq=5) reaches line 160: must still execute old front table [160].
	sp = st.nextSplitForLine(160, 5)
	if sp == nil || sp.Line != 160 || sp.Colors[0] != c160 {
		t.Fatalf("early mid-frame update corrupted current frame split 160: got %+v", sp)
	}
	// Next VBlank bumps seq to 6 (arms 176): must swap and fire [176].
	sp = st.nextSplitForLine(176, 6)
	if sp == nil || sp.Line != 176 || sp.Colors[0] != c176 {
		t.Fatalf("next frame after early update dropped split 176: got %+v", sp)
	}

	// P2-V13: Line-0 restore must NOT clobber a newer base color set via SetPaletteColor.
	tbl.Reset()
	line0Red := PackRGB333(7, 0, 0)
	if err := tbl.AddColor(0, 0, line0Red); err != nil {
		t.Fatal(err)
	}
	_, _ = st.apply(&scr, &tbl, 6)
	if got := scr.PaletteColor(0, 0).Raw(); got != line0Red {
		t.Fatalf("after Line-0 apply CRAM[0]=0x%04X, want 0x%04X", got, line0Red)
	}
	// Caller updates base palette color while raster table is active.
	newerBlue := PackRGB333(0, 0, 7)
	scr.SetPaletteEntry(0, 0, chibiten.ColorFromRaw(newerBlue))
	// ClearRasterTable must preserve newerBlue instead of restoring stale baseGray.
	st.clear(&scr)
	if got := scr.PaletteColor(0, 0).Raw(); got != newerBlue {
		t.Fatalf("clear clobbered newer SetPaletteColor with stale mdLine0Orig: got 0x%04X, want 0x%04X", got, newerBlue)
	}

	// Conversely, when caller did NOT modify CRAM[0], clear restores the saved base color.
	_, _ = st.apply(&scr, &tbl, 7)
	if got := scr.PaletteColor(0, 0).Raw(); got != line0Red {
		t.Fatalf("after second Line-0 apply CRAM[0]=0x%04X, want 0x%04X", got, line0Red)
	}
	st.clear(&scr)
	if got := scr.PaletteColor(0, 0).Raw(); got != newerBlue {
		t.Fatalf("clear failed to restore untouched base color: got 0x%04X, want 0x%04X", got, newerBlue)
	}
}
