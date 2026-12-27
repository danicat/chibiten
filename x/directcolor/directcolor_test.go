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

package directcolor_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/internal/compiler"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
	"github.com/danicat/chibiten/x/directcolor"
)

func TestPackUnpackRGB333(t *testing.T) {
	// Exhaustively test all 512 9-bit Mega Drive colors.
	seen := make(map[uint16]bool, 512)
	for r := uint8(0); r <= 7; r++ {
		for g := uint8(0); g <= 7; g++ {
			for b := uint8(0); b <= 7; b++ {
				packed := directcolor.PackRGB333(r, g, b)
				want := (uint16(b) << 9) | (uint16(g) << 5) | (uint16(r) << 1)
				if packed != want {
					t.Fatalf("PackRGB333(%d,%d,%d) = 0x%04X, want 0x%04X", r, g, b, packed, want)
				}
				if (packed &^ 0x0EEE) != 0 {
					t.Fatalf("PackRGB333(%d,%d,%d) set unused bits: 0x%04X", r, g, b, packed)
				}
				seen[packed] = true

				ur, ug, ub := directcolor.UnpackRGB333(packed | 0xF111)
				if ur != r || ug != g || ub != b {
					t.Fatalf("UnpackRGB333(0x%04X) = (%d,%d,%d), want (%d,%d,%d)", packed, ur, ug, ub, r, g, b)
				}
			}
		}
	}
	if len(seen) != 512 {
		t.Fatalf("unique RGB333 colors = %d, want 512", len(seen))
	}

	// Channels > 7 clamp cleanly to 7.
	if got := directcolor.PackRGB333(9, 255, 8); got != 0x0EEE {
		t.Fatalf("PackRGB333(9,255,8) = 0x%04X, want 0x0EEE", got)
	}
}

func TestConfigValidate(t *testing.T) {
	valid := []directcolor.Config{
		{StartLine: 0, LineCount: 1},
		{StartLine: 0, LineCount: directcolor.MaxLines},
		{StartLine: 223, LineCount: 1},
		{StartLine: 32, LineCount: 144, BackdropRGB333: 0x0200, CompensateRefresh: true},
	}
	for _, cfg := range valid {
		if err := cfg.Validate(); err != nil {
			t.Fatalf("Config%+v.Validate() unexpected error: %v", cfg, err)
		}
	}

	invalid := []directcolor.Config{
		{StartLine: 0, LineCount: 0},
		{StartLine: 100, LineCount: 0},
		{StartLine: 224, LineCount: 1},
		{StartLine: 200, LineCount: 25},
		{StartLine: 255, LineCount: 1},
	}
	for _, cfg := range invalid {
		err := cfg.Validate()
		if !errors.Is(err, directcolor.ErrInvalidConfig) {
			t.Fatalf("Config%+v.Validate() = %v, want ErrInvalidConfig", cfg, err)
		}
	}
}

func TestSurfaceOperationsAndClipping(t *testing.T) {
	ws := directcolor.NewWordRAMSurface(0x1000, 16)
	if ws.BaseAddr != directcolor.WordRAMBase+0x1000 {
		t.Fatalf("BaseAddr = 0x%06X, want 0x%06X", ws.BaseAddr, directcolor.WordRAMBase+0x1000)
	}
	if ws.Lines != 16 {
		t.Fatalf("Lines = %d, want 16", ws.Lines)
	}

	bg := directcolor.PackRGB333(1, 2, 3)
	ws.Fill(bg)
	if got := ws.Pixel(0, 0); got != bg {
		t.Fatalf("Pixel(0,0) = 0x%04X, want 0x%04X", got, bg)
	}
	if got := ws.Pixel(159, 15); got != bg {
		t.Fatalf("Pixel(159,15) = 0x%04X, want 0x%04X", got, bg)
	}
	// Out-of-bounds reads/writes are safe no-ops.
	ws.SetPixel(160, 0, 0x0EEE)
	ws.SetPixel(0, 16, 0x0EEE)
	if got := ws.Pixel(160, 0); got != 0 {
		t.Fatalf("OOB Pixel(160,0) = 0x%04X, want 0", got)
	}

	// FillRect clips across right and bottom edges without uint8 wrap.
	rectCol := directcolor.PackRGB333(7, 4, 1)
	ws.FillRect(155, 14, 200, 200, rectCol|0xF111)
	if got := ws.Pixel(154, 14); got != bg {
		t.Fatalf("Pixel(154,14) = 0x%04X, want bg 0x%04X", got, bg)
	}
	if got := ws.Pixel(155, 14); got != rectCol {
		t.Fatalf("Pixel(155,14) = 0x%04X, want rect 0x%04X", got, rectCol)
	}
	if got := ws.Pixel(159, 15); got != rectCol {
		t.Fatalf("Pixel(159,15) = 0x%04X, want rect 0x%04X", got, rectCol)
	}

	// BlitRGB333 onto a slice-backed surface with right-edge clipping and full 198-word stride.
	backing := make([]uint16, directcolor.StrideWords*8)
	ss := directcolor.NewSliceSurface(backing, 8)
	hblankCol := directcolor.PackRGB333(5, 0, 5)
	ss.FillHBlank(hblankCol | 0xF111)
	c0 := directcolor.PackRGB333(7, 0, 0)
	c1 := directcolor.PackRGB333(0, 7, 0)
	c2 := directcolor.PackRGB333(0, 0, 7)
	c3 := directcolor.PackRGB333(7, 7, 0)
	ss.BlitRGB333(158, 2, 3, 2, []uint16{
		c0, c1, c2, // row 0 (col 2 clipped)
		c3, c0, c1, // row 1 (col 2 clipped)
	})
	if ss.Pixel(158, 2) != c0 || ss.Pixel(159, 2) != c1 {
		t.Fatalf("BlitRGB333 row 0 mismatch: got (0x%04X, 0x%04X)", ss.Pixel(158, 2), ss.Pixel(159, 2))
	}
	if ss.Pixel(158, 3) != c3 || ss.Pixel(159, 3) != c0 {
		t.Fatalf("BlitRGB333 row 1 mismatch: got (0x%04X, 0x%04X)", ss.Pixel(158, 3), ss.Pixel(159, 3))
	}
	if backing[2*directcolor.StrideWords+directcolor.VisibleOffsetWords+158] != c0 {
		t.Fatalf("NewSliceSurface did not write through to backing slice at StrideWords/VisibleOffsetWords")
	}
	// Verify FillHBlank populated leading [0..VisibleOffsetWords) and trailing [VisibleOffsetWords+Width..StrideWords).
	for row := 0; row < 8; row++ {
		rowBase := row * directcolor.StrideWords
		for col := 0; col < directcolor.VisibleOffsetWords; col++ {
			if got := backing[rowBase+col]; got != hblankCol {
				t.Fatalf("row %d leading HBlank col %d = 0x%04X, want 0x%04X", row, col, got, hblankCol)
			}
		}
		for col := directcolor.VisibleOffsetWords + directcolor.Width; col < directcolor.StrideWords; col++ {
			if got := backing[rowBase+col]; got != hblankCol {
				t.Fatalf("row %d trailing HBlank col %d = 0x%04X, want 0x%04X", row, col, got, hblankCol)
			}
		}
	}

	// BlitRGB333Bytes parses big-endian 16-bit RGB333 words and masks unused bits.
	srcBE := string([]byte{
		byte((c2 | 0xF111) >> 8), byte(c2 | 0xF111),
		byte(c3 >> 8), byte(c3),
		byte(c1 >> 8), byte(c1),
		byte(c0 >> 8), byte(c0),
	})
	ss.BlitRGB333Bytes(10, 4, 2, 2, srcBE)
	if ss.Pixel(10, 4) != c2 || ss.Pixel(11, 4) != c3 || ss.Pixel(10, 5) != c1 || ss.Pixel(11, 5) != c0 {
		t.Fatalf("BlitRGB333Bytes mismatch: got (%04X,%04X,%04X,%04X)",
			ss.Pixel(10, 4), ss.Pixel(11, 4), ss.Pixel(10, 5), ss.Pixel(11, 5))
	}
}

func TestStrideAndWordRAM1MConstants(t *testing.T) {
	if directcolor.VisibleOffsetWords+directcolor.Width > directcolor.StrideWords {
		t.Fatalf("visible window [%d..%d) exceeds StrideWords %d",
			directcolor.VisibleOffsetWords, directcolor.VisibleOffsetWords+directcolor.Width, directcolor.StrideWords)
	}
	if got := directcolor.SurfaceBytes(128); got != 128*directcolor.StrideBytes {
		t.Fatalf("SurfaceBytes(128) = %d, want %d", got, 128*directcolor.StrideBytes)
	}
	if got := directcolor.SurfaceBytes(directcolor.MaxLines); got != uint32(directcolor.MaxLines)*directcolor.StrideBytes {
		t.Fatalf("SurfaceBytes(%d) = %d, want %d", directcolor.MaxLines, got, uint32(directcolor.MaxLines)*directcolor.StrideBytes)
	}
	if directcolor.SurfaceBytes(directcolor.MaxLines) > directcolor.WordRAM1MSize {
		t.Fatalf("full 224-line surface (%d B) must fit inside one 128 KB 1M Word RAM bank",
			directcolor.SurfaceBytes(directcolor.MaxLines))
	}

	// Exact end-of-1M-bank boundary must succeed.
	maxOff1M := directcolor.WordRAM1MSize - directcolor.SurfaceBytes(16)
	s1m := directcolor.NewWordRAM1MSurface(maxOff1M, 16)
	if s1m.BaseAddr != directcolor.WordRAM1MMainBase+maxOff1M || s1m.Lines != 16 {
		t.Fatalf("NewWordRAM1MSurface(maxOff1M, 16) = {0x%06X, %d}", s1m.BaseAddr, s1m.Lines)
	}
	// Exact end-of-2M-bank boundary must succeed.
	maxOff2M := directcolor.WordRAM2MSize - directcolor.SurfaceBytes(16)
	s2m := directcolor.NewWordRAMSurface(maxOff2M, 16)
	if s2m.BaseAddr != directcolor.WordRAMBase+maxOff2M || s2m.Lines != 16 {
		t.Fatalf("NewWordRAMSurface(maxOff2M, 16) = {0x%06X, %d}", s2m.BaseAddr, s2m.Lines)
	}
}

func TestSurfaceConstructorsFailFast(t *testing.T) {
	assertPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("%s: expected panic, got none", name)
			}
		}()
		fn()
	}

	assertPanic("odd Word RAM offset", func() {
		_ = directcolor.NewWordRAMSurface(1, 16)
	})
	assertPanic("Word RAM lines > MaxLines", func() {
		_ = directcolor.NewWordRAMSurface(0, directcolor.MaxLines+1)
	})
	assertPanic("Word RAM 2M overflow", func() {
		_ = directcolor.NewWordRAMSurface(directcolor.WordRAM2MSize-directcolor.SurfaceBytes(16)+2, 16)
	})
	assertPanic("odd 1M Word RAM offset", func() {
		_ = directcolor.NewWordRAM1MSurface(1, 16)
	})
	assertPanic("1M Word RAM lines > MaxLines", func() {
		_ = directcolor.NewWordRAM1MSurface(0, directcolor.MaxLines+1)
	})
	assertPanic("1M Word RAM > 128 KB overflow", func() {
		_ = directcolor.NewWordRAM1MSurface(directcolor.WordRAM1MSize-directcolor.SurfaceBytes(16)+2, 16)
	})
	assertPanic("1M Word RAM offset past 128 KB", func() {
		_ = directcolor.NewWordRAM1MSurface(directcolor.WordRAM1MSize+2, 0)
	})
	assertPanic("short slice surface (< StrideWords)", func() {
		_ = directcolor.NewSliceSurface(make([]uint16, directcolor.StrideWords-1), 1)
	})
	assertPanic("slice lines > MaxLines", func() {
		_ = directcolor.NewSliceSurface(make([]uint16, directcolor.StrideWords*225), 225)
	})
}

func TestRefreshSlotCompensation(t *testing.T) {
	wantRefresh := map[uint8]bool{25: true, 57: true, 89: true, 121: true, 153: true}
	for x := uint8(0); x < directcolor.Width; x++ {
		if got := directcolor.IsRefreshSlot(x); got != wantRefresh[x] {
			t.Fatalf("IsRefreshSlot(%d) = %v, want %v", x, got, wantRefresh[x])
		}
	}

	// Verify MapX monotonicity, exact stall repeats at refresh slots, and clamping.
	for x := uint8(1); x < directcolor.Width; x++ {
		prev := directcolor.MapX(x - 1)
		cur := directcolor.MapX(x)
		if wantRefresh[x] {
			if cur != prev {
				t.Fatalf("refresh slot %d: MapX(%d)=%d, want repeat of MapX(%d)=%d", x, x, cur, x-1, prev)
			}
		} else if cur != prev+1 {
			t.Fatalf("non-refresh slot %d: MapX(%d)=%d, want %d", x, x, cur, prev+1)
		}
	}
	if got := directcolor.MapX(directcolor.Width - 1); got != directcolor.ActiveDMAWordsPerLine-1 {
		t.Fatalf("MapX(159) = %d, want %d", got, directcolor.ActiveDMAWordsPerLine-1)
	}
	if got := directcolor.MapX(255); got != directcolor.ActiveDMAWordsPerLine-1 {
		t.Fatalf("MapX(255) = %d, want clamped %d", got, directcolor.ActiveDMAWordsPerLine-1)
	}

	// Build a logical scanline with distinct RGB333 colors at every column.
	var src, dst [directcolor.Width]uint16
	for x := 0; x < directcolor.Width; x++ {
		src[x] = directcolor.PackRGB333(uint8(x&7), uint8((x>>3)&7), uint8((x>>6)&7))
	}
	directcolor.CompensateScanline(&dst, &src)

	// Every non-refresh logical column must land at dst[MapX(x)] == src[x].
	for x := uint8(0); x < directcolor.Width; x++ {
		if directcolor.IsRefreshSlot(x) {
			if dst[directcolor.MapX(x)] != src[x-1] {
				t.Fatalf("refresh slot %d: dst[MapX(%d)] = 0x%04X, want preceding 0x%04X", x, x, dst[directcolor.MapX(x)], src[x-1])
			}
		} else if dst[directcolor.MapX(x)] != src[x] {
			t.Fatalf("col %d: dst[MapX(%d)] = 0x%04X, want 0x%04X", x, x, dst[directcolor.MapX(x)], src[x])
		}
	}
	for i := directcolor.ActiveDMAWordsPerLine; i < directcolor.Width; i++ {
		if dst[i] != 0 {
			t.Fatalf("trailing overscan slot dst[%d] = 0x%04X, want 0", i, dst[i])
		}
	}

	// In-place aliasing CompensateScanline(&inPlace, &inPlace) must match dst identically.
	inPlace := src
	directcolor.CompensateScanline(&inPlace, &inPlace)
	if inPlace != dst {
		t.Fatalf("in-place CompensateScanline diverged from out-of-place result")
	}

	// (*Surface).CompensateRefresh() must match CompensateScanline on every row while
	// preserving leading and trailing HBlank padding words untouched.
	compBacking := make([]uint16, directcolor.StrideWords*2)
	surf := directcolor.NewSliceSurface(compBacking, 2)
	hblankSentinel := directcolor.PackRGB333(3, 1, 5)
	surf.FillHBlank(hblankSentinel)
	for x := uint8(0); x < directcolor.Width; x++ {
		surf.SetPixel(x, 0, src[x])
		surf.SetPixel(x, 1, src[directcolor.Width-1-x])
	}
	surf.CompensateRefresh()
	for x := uint8(0); x < directcolor.Width; x++ {
		if got := surf.Pixel(x, 0); got != dst[x] {
			t.Fatalf("Surface.CompensateRefresh row 0 col %d = 0x%04X, want 0x%04X", x, got, dst[x])
		}
	}
	for row := 0; row < 2; row++ {
		rowBase := row * directcolor.StrideWords
		if compBacking[rowBase] != hblankSentinel || compBacking[rowBase+directcolor.VisibleOffsetWords-1] != hblankSentinel {
			t.Fatalf("CompensateRefresh modified leading HBlank padding on row %d", row)
		}
		if compBacking[rowBase+directcolor.VisibleOffsetWords+directcolor.Width] != hblankSentinel || compBacking[rowBase+directcolor.StrideWords-1] != hblankSentinel {
			t.Fatalf("CompensateRefresh modified trailing HBlank padding on row %d", row)
		}
	}
}

type splitScreenTestGame struct {
	surf    directcolor.Surface
	cfg     directcolor.Config
	present bool
	useAddr bool
	inited  bool
}

func solidTile(idx uint8) [32]byte {
	var b [32]byte
	px := (idx << 4) | (idx & 0x0F)
	for i := range b {
		b[i] = px
	}
	return b
}

func (g *splitScreenTestGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *splitScreenTestGame) Update() error { return nil }

func (g *splitScreenTestGame) Draw(s *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		s.SetPaletteColor(0, 0, 0, 0, 1) // dark blue backdrop
		s.SetPaletteColor(0, 1, 7, 0, 0) // bright red top VDP band
		s.SetPaletteColor(0, 2, 0, 7, 0) // bright green bottom VDP band
		s.LoadTile(1, solidTile(1))
		s.LoadTile(2, solidTile(2))

		// Top 16px (tile rows 0..1): solid red Plane A.
		for y := uint8(0); y < 2; y++ {
			for x := uint8(0); x < 40; x++ {
				s.SetTile(chibiten.PlaneA, x, y, 1, 0, false, false, false)
			}
		}
		// Bottom 80px (tile rows 18..27, y=144..223): solid green Plane A.
		for y := uint8(18); y < 28; y++ {
			for x := uint8(0); x < 40; x++ {
				s.SetTile(chibiten.PlaneA, x, y, 2, 0, false, false, false)
			}
		}
	}

	if g.present {
		var err error
		if g.useAddr {
			err = directcolor.PresentAddrDMA(s, g.surf.BaseAddr, g.cfg)
		} else {
			err = directcolor.PresentDMA(s, &g.surf, g.cfg)
		}
		if err != nil {
			panic(err)
		}
	} else {
		directcolor.ClearOverlay()
	}
	s.Commit()
}

func readFramePixel(vdp *ebitenhost.VDPRenderer, x, y int) (r, g, b, a uint8) {
	p := (y*ebitenhost.ScreenWidth + x) * 4
	return vdp.FrameRGBA[p], vdp.FrameRGBA[p+1], vdp.FrameRGBA[p+2], vdp.FrameRGBA[p+3]
}

func TestDesktopHeadlessParity512ColorsAndSplitScreen(t *testing.T) {
	t.Cleanup(directcolor.ClearOverlay)

	surf := directcolor.NewWordRAM1MSurface(0, 128)
	// Fill leading/trailing HBlank slots with a bright magenta sentinel to prove
	// Desktop/Headless reads ONLY the Width (160) visible pixels at VisibleOffsetWords.
	surf.FillHBlank(directcolor.PackRGB333(7, 0, 7))
	// Paint all 512 distinct RGB333 colors across rows 0..3 (128 colors per row).
	for c := 0; c < 512; c++ {
		r := uint8(c & 7)
		g := uint8((c >> 3) & 7)
		b := uint8((c >> 6) & 7)
		col := uint8(c % 128)
		row := uint8(c / 128)
		surf.SetPixel(col, row, directcolor.PackRGB333(r, g, b))
	}
	// Paint a distinct cyan marker in the remaining band.
	cyan := directcolor.PackRGB333(0, 7, 7)
	surf.FillRect(0, 4, directcolor.Width, 124, cyan)

	game := &splitScreenTestGame{
		surf: surf,
		cfg: directcolor.Config{
			StartLine:      16,
			LineCount:      128,
			BackdropRGB333: directcolor.PackRGB333(0, 0, 1),
		},
		present: true,
	}
	host := chibiten.NewHeadlessHost(game)
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step failed: %v", err)
	}

	assertRGB333 := func(x, y int, want uint16) {
		t.Helper()
		wr, wg, wb, wa := ebitenhost.BGR333ToRGBA(want)
		gr, gg, gb, ga := readFramePixel(host.VDP, x, y)
		if gr != wr || gg != wg || gb != wb || ga != wa {
			t.Fatalf("FrameRGBA(%d,%d) = (%d,%d,%d,%d), want (%d,%d,%d,%d) for 0x%04X",
				x, y, gr, gg, gb, ga, wr, wg, wb, wa, want)
		}
	}

	// Top lines 0..15 show normal 320px VDP Plane A (bright red).
	assertRGB333(0, 0, directcolor.PackRGB333(7, 0, 0))
	assertRGB333(319, 15, directcolor.PackRGB333(7, 0, 0))

	// Middle lines 16..143 show 2x horizontally stretched RGB333 pixels, with all 512 unique colors!
	uniqueRGB := make(map[[3]uint8]bool, 512)
	for c := 0; c < 512; c++ {
		r := uint8(c & 7)
		g := uint8((c >> 3) & 7)
		b := uint8((c >> 6) & 7)
		want := directcolor.PackRGB333(r, g, b)
		lx := c % 128
		y := 16 + (c / 128)
		assertRGB333(lx*2, y, want)
		assertRGB333(lx*2+1, y, want)
		pr, pg, pb, _ := readFramePixel(host.VDP, lx*2, y)
		uniqueRGB[[3]uint8{pr, pg, pb}] = true
	}
	if len(uniqueRGB) != 512 {
		t.Fatalf("simultaneous unique RGB333 colors in FrameRGBA = %d, want 512", len(uniqueRGB))
	}
	assertRGB333(318, 143, cyan)
	assertRGB333(319, 143, cyan)

	// Bottom lines 144..223 show normal 320px VDP Plane A (bright green).
	assertRGB333(0, 144, directcolor.PackRGB333(0, 7, 0))
	assertRGB333(319, 223, directcolor.PackRGB333(0, 7, 0))

	// PresentAddrDMA using Word RAM base address renders the exact same surface.
	game.useAddr = true
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step with PresentAddrDMA failed: %v", err)
	}
	assertRGB333(0, 16, directcolor.PackRGB333(0, 0, 0))
	assertRGB333(127*2+1, 19, directcolor.PackRGB333(7, 7, 7))

	// Refresh-compensated mode: pre-compensate surface and present with CompensateRefresh=true.
	var origLine [directcolor.Width]uint16
	for x := 0; x < directcolor.Width; x++ {
		origLine[x] = directcolor.PackRGB333(uint8(x&7), uint8((x>>3)&7), uint8((x>>6)&7))
	}
	compSurf := directcolor.NewWordRAMSurface(0x8000, 16)
	for x := uint8(0); x < directcolor.Width; x++ {
		compSurf.SetPixel(x, 0, origLine[x])
	}
	compSurf.CompensateRefresh()
	game.surf = compSurf
	game.useAddr = false
	game.cfg = directcolor.Config{
		StartLine:         32,
		LineCount:         16,
		BackdropRGB333:    0,
		CompensateRefresh: true,
	}
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step with CompensateRefresh failed: %v", err)
	}
	for x := uint8(0); x < directcolor.Width; x++ {
		want := origLine[x]
		if directcolor.IsRefreshSlot(x) {
			want = origLine[x-1]
		}
		assertRGB333(int(x)*2, 32, want)
		assertRGB333(int(x)*2+1, 32, want)
	}

	// ClearOverlay immediately restores normal 320x224 VDP rendering on the next frame.
	game.present = false
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step after ClearOverlay failed: %v", err)
	}
	// Line 32 is backdrop (dark blue), top is still red, bottom is still green.
	assertRGB333(10, 32, directcolor.PackRGB333(0, 0, 1))
	assertRGB333(10, 0, directcolor.PackRGB333(7, 0, 0))
	assertRGB333(10, 144, directcolor.PackRGB333(0, 7, 0))
}

func TestPresentValidationErrors(t *testing.T) {
	t.Cleanup(directcolor.ClearOverlay)

	if err := directcolor.PresentDMA(nil, nil, directcolor.Config{StartLine: 0, LineCount: 16}); !errors.Is(err, directcolor.ErrInvalidSurface) {
		t.Fatalf("PresentDMA(nil surface) = %v, want ErrInvalidSurface", err)
	}

	surf := directcolor.NewWordRAMSurface(0xC000, 8)
	if err := directcolor.PresentDMA(nil, &surf, directcolor.Config{StartLine: 0, LineCount: 0}); !errors.Is(err, directcolor.ErrInvalidConfig) {
		t.Fatalf("PresentDMA(LineCount=0) = %v, want ErrInvalidConfig", err)
	}
	if err := directcolor.PresentDMA(nil, &surf, directcolor.Config{StartLine: 0, LineCount: 16}); !errors.Is(err, directcolor.ErrInvalidConfig) {
		t.Fatalf("PresentDMA(LineCount > surf.Lines) = %v, want ErrInvalidConfig", err)
	}
	if err := directcolor.PresentAddrDMA(nil, 0, directcolor.Config{StartLine: 0, LineCount: 8}); !errors.Is(err, directcolor.ErrInvalidAddress) {
		t.Fatalf("PresentAddrDMA(addr=0) = %v, want ErrInvalidAddress", err)
	}
	if err := directcolor.PresentAddrDMA(nil, 0x200001, directcolor.Config{StartLine: 0, LineCount: 8}); !errors.Is(err, directcolor.ErrInvalidAddress) {
		t.Fatalf("PresentAddrDMA(odd addr) = %v, want ErrInvalidAddress", err)
	}
	if err := directcolor.PresentAddrDMA(nil, 0x23FF00, directcolor.Config{StartLine: 0, LineCount: 8}); !errors.Is(err, directcolor.ErrInvalidAddress) {
		t.Fatalf("PresentAddrDMA(unmapped desktop addr) = %v, want ErrInvalidAddress", err)
	}
}

func TestDirectColor68000MegaDriveAndSegaCDBuild(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	modDir := t.TempDir()
	goMod := "module directcolorcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/x/directcolor"
)

const sampleArtBE = "\x0E\x00\x00\xE0\x00\x0E\x0E\xEE"

type dcGame struct {
	surf     directcolor.Surface
	slice    directcolor.Surface
	sliceBuf [directcolor.StrideWords]uint16
	rowIn    [directcolor.Width]uint16
	rowOut   [directcolor.Width]uint16
	inited   bool
	frame    uint16
}

var g dcGame

func (g *dcGame) Update() error {
	if !g.inited {
		g.inited = true
		g.surf = directcolor.NewWordRAM1MSurface(0, 64)
		g.slice = directcolor.NewSliceSurface(g.sliceBuf[:], 1)
		c := directcolor.PackRGB333(7, 3, 5)
		r, gr, b := directcolor.UnpackRGB333(c)
		g.surf.Fill(directcolor.PackRGB333(r, gr, b))
		g.surf.FillHBlank(directcolor.PackRGB333(0, 0, 1))
		g.slice.SetPixel(0, 0, c)
		g.surf.SetPixel(directcolor.MapX(30), 2, g.slice.Pixel(0, 0))
		g.surf.FillRect(4, 4, 24, 16, directcolor.PackRGB333(1, 6, 7))
		g.surf.BlitRGB333(8, 8, 2, 1, g.rowIn[:2])
		g.surf.BlitRGB333Bytes(16, 16, 2, 2, sampleArtBE)
		directcolor.CompensateScanline(&g.rowOut, &g.rowIn)
		g.surf.CompensateRefresh()
	}
	g.frame++
	return nil
}

func (g *dcGame) Draw(s *chibiten.Screen) {
	s.Commit()
	if g.frame < 60 {
		_ = directcolor.PresentDMA(s, &g.surf, directcolor.Config{
			StartLine:         0,
			LineCount:         64,
			BackdropRGB333:    directcolor.PackRGB333(0, 0, 1),
			CompensateRefresh: true,
		})
	} else if g.frame < 120 {
		_ = directcolor.PresentAddrDMA(s, directcolor.WordRAM1MMainBase, directcolor.Config{
			StartLine:      16,
			LineCount:      64,
			BackdropRGB333: directcolor.PackRGB333(0, 0, 1),
		})
	} else {
		directcolor.ClearOverlay()
	}
}

func (g *dcGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func main() {
	_ = chibiten.Run(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Mega Drive cartridge ROM build + verify zero framebuffer WRAM in x/directcolor.
	mdRes, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "DIRECTCOLOR MD",
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build(TargetMegaDrive) with x/directcolor failed:\n%v", err)
	}
	if len(mdRes.ROM) < 0x400 {
		t.Fatalf("Mega Drive ROM unexpectedly small: %d bytes", len(mdRes.ROM))
	}
	var dcWRAM uint32
	for _, sym := range mdRes.CheckResult.WRAMProfile.Symbols {
		if sym.Pkg == "github.com/danicat/chibiten/x/directcolor" {
			dcWRAM += sym.Bytes
		}
	}
	if dcWRAM > 4 {
		t.Fatalf("x/directcolor static WRAM = %d bytes, want <= 4 (only dmaTriggerWord)", dcWRAM)
	}
	// Plain Mega Drive cartridge build must NOT link Sega CD Word RAM +2 B DMA shift.
	for _, fn := range mdRes.Program.Units[0].Funcs {
		if strings.Contains(fn.Name, "adjustWordRAMDMASCD") {
			t.Fatalf("plain Mega Drive ROM unexpectedly linked Sega CD Word RAM shift %s", fn.Name)
		}
	}

	// 2. Sega CD ISO build with x/directcolor Word RAM surface.
	scdRes, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetSegaCD,
		Dir:    modDir,
		Title:  "DIRECTCOLOR SCD",
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build(TargetSegaCD) with x/directcolor failed:\n%v", err)
	}
	if len(scdRes.ROM) < 0x1000 {
		t.Fatalf("Sega CD ISO unexpectedly small: %d bytes", len(scdRes.ROM))
	}
	// Verify Sega CD Main-68K build links or inlines the Word RAM DMA adjustment (PresentAddrDMA checks $200000).
	sawSCDShift := false
	for _, fn := range scdRes.Program.Units[0].Funcs {
		if strings.Contains(fn.Name, "adjustWordRAMDMASCD") {
			sawSCDShift = true
			break
		}
		if strings.Contains(fn.Name, "PresentAddrDMA") {
			for _, blk := range fn.Blocks {
				for _, val := range blk.Instrs {
					if val.AuxInt == int64(directcolor.WordRAMBase) || val.AuxInt == int64(directcolor.WordRAMBase+directcolor.WordRAM2MSize) {
						sawSCDShift = true
					}
				}
			}
		}
	}
	if !sawSCDShift {
		t.Fatalf("expected Sega CD build to apply Word RAM DMA shift and $240000 guard")
	}
}
