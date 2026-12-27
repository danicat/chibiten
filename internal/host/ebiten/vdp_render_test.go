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

package ebiten

import "testing"

func solidTile(colorIdx uint8) [32]byte {
	var t [32]byte
	b := (colorIdx << 4) | (colorIdx & 0x0F)
	for i := range t {
		t[i] = b
	}
	return t
}

func pixelRGBA(v *VDPRenderer, x, y int) (r, g, b, a uint8) {
	off := (y*ScreenWidth + x) * 4
	return v.FrameRGBA[off], v.FrameRGBA[off+1], v.FrameRGBA[off+2], v.FrameRGBA[off+3]
}

func TestBGR333QuantizationAndVRAMBudget(t *testing.T) {
	v := NewVDPRenderer()

	// Color 7 -> (7<<5)|(7<<2)|(7>>1) = 255, Color 4 -> (4<<5)|(4<<2)|(4>>1) = 146.
	v.SetPaletteColor(0, 1, 7, 4, 0)
	v.SetBackdrop(0, 1)
	v.RenderFrame()
	r, g, b, a := pixelRGBA(v, 0, 0)
	if r != 255 || g != 146 || b != 0 || a != 255 {
		t.Fatalf("BGR333 backdrop got (%d,%d,%d,%d), want (255,146,0,255)", r, g, b, a)
	}

	// Channels above 7 clamp to 7.
	if got := PackBGR333(9, 8, 7); got != PackBGR333(7, 7, 7) {
		t.Fatalf("BGR333 clamp mismatch: got 0x%04x", got)
	}

	// Tile 0 and Tile >= 1536 must fail fast; Tile 1535 must succeed.
	tile := solidTile(1)
	v.LoadTile(1535, tile)

	for _, bad := range []uint16{0, 1536, 2000} {
		func(idx uint16) {
			defer func() {
				if recover() == nil {
					t.Fatalf("LoadTile(%d) did not panic", idx)
				}
			}()
			v.LoadTile(idx, tile)
		}(bad)
	}
}

func TestPlanesScrollingFlipsAndWindow(t *testing.T) {
	v := NewVDPRenderer()
	v.SetPaletteColor(0, 1, 7, 0, 0) // Red
	v.SetPaletteColor(1, 2, 0, 7, 0) // Green
	v.SetPaletteColor(2, 3, 0, 0, 7) // Blue
	v.SetPaletteColor(3, 4, 7, 7, 0) // Yellow

	// Tile 1: solid color 1.
	v.LoadTile(1, solidTile(1))
	// Tile 2: asymmetric tile where only (x=0, y=0) is color 2 (left nibble of byte 0).
	var asym [32]byte
	asym[0] = 0x20
	v.LoadTile(2, asym)

	// Tile 3: solid color 3 (for Plane B).
	v.LoadTile(3, solidTile(3))
	// Tile 4: solid color 4 (for Window).
	v.LoadTile(4, solidTile(4))

	// Plane B has low-priority tile 3 at cell (1, 0) -> x=8..15, y=0..7.
	v.SetTileCell(VRAMPlaneBBase, 1, 0, PackCell(3, 2, false, false, false))
	// Plane A has tile 2 at (0, 0) with HFlip + VFlip -> pixel (0,0) flips to (7,7).
	v.SetTileCell(VRAMPlaneABase, 0, 0, PackCell(2, 1, true, true, false))

	// Window covers top 1 tile row (y = 0..7) with tile 4 at (2, 0).
	v.SetWindow(false, 0, false, 1)
	v.SetTileCell(VRAMWindowBase, 2, 0, PackCell(4, 3, false, false, false))

	// Scroll Plane B left by 8 px via VSRAM/HScroll:
	// HScroll = -8 -> screen x=0 reads Plane B x=(0 - (-8))=8 -> cell (1, 0) = Blue!
	v.SetScrollFull(true, -8, 0)
	// Put Plane A at (0, 1) (y = 8..15) so Window at y=0..7 does not cover it.
	v.SetTileCell(VRAMPlaneABase, 0, 1, PackCell(2, 1, true, true, false))

	v.RenderFrame()

	// At (0, 0): Plane A is covered by Window (which has empty tile 0 at (0,0)), so Plane B shows through -> Blue.
	r, g, b, _ := pixelRGBA(v, 0, 0)
	if r != 0 || g != 0 || b != 255 {
		t.Fatalf("pixel (0,0) Plane B scrolled got (%d,%d,%d), want (0,0,255)", r, g, b)
	}

	// At (16, 0): Window cell (2,0) has tile 4 -> Yellow, overriding Plane A/B!
	r, g, b, _ = pixelRGBA(v, 16, 0)
	if r != 255 || g != 255 || b != 0 {
		t.Fatalf("pixel (16,0) Window got (%d,%d,%d), want (255,255,0)", r, g, b)
	}

	// At (7, 15): Plane A cell (0,1) with HFlip+VFlip places asymmetric pixel at (7, 8+7=15) -> Green.
	r, g, b, _ = pixelRGBA(v, 7, 15)
	if r != 0 || g != 255 || b != 0 {
		t.Fatalf("pixel (7,15) flipped tile got (%d,%d,%d), want (0,255,0)", r, g, b)
	}
	// At (0, 8): unflipped origin should now be transparent -> Plane B/Backdrop (0,0,0).
	r, g, b, _ = pixelRGBA(v, 0, 8)
	if r != 0 || g != 0 || b != 0 {
		t.Fatalf("pixel (0,8) expected transparent after flip, got (%d,%d,%d)", r, g, b)
	}
}

func TestLayerPrioritiesAnd20SpritesPerScanlineCutoff(t *testing.T) {
	v := NewVDPRenderer()
	v.SetPaletteColor(0, 1, 7, 0, 0) // Red (Plane A)
	v.SetPaletteColor(1, 1, 0, 7, 0) // Green (Sprite)
	v.SetPaletteColor(2, 1, 0, 0, 7) // Blue (Plane B)

	v.LoadTile(1, solidTile(1))

	// Plane B high priority at (1, 1) -> x=8..15, y=8..15.
	v.SetTileCell(VRAMPlaneBBase, 1, 1, PackCell(1, 2, false, false, true))
	// Plane A low priority at (1, 1).
	v.SetTileCell(VRAMPlaneABase, 1, 1, PackCell(1, 0, false, false, false))
	// Low priority sprite at (8, 8). High Plane B must appear in front of Low Sprite!
	v.WriteSATEntry(0, uint16(8+128), 0x0000, PackCell(1, 1, false, false, false), uint16(8+128))
	v.RenderFrame()
	r, g, b, _ := pixelRGBA(v, 8, 8)
	if r != 0 || g != 0 || b != 255 {
		t.Fatalf("High Plane B vs Low Sprite got (%d,%d,%d), want Blue (0,0,255)", r, g, b)
	}

	// Make sprite high priority -> High Sprite must beat High Plane B!
	v.WriteSATEntry(0, uint16(8+128), 0x0000, PackCell(1, 1, false, false, true), uint16(8+128))
	v.RenderFrame()
	r, g, b, _ = pixelRGBA(v, 8, 8)
	if r != 0 || g != 255 || b != 0 {
		t.Fatalf("High Sprite vs High Plane B got (%d,%d,%d), want Green (0,255,0)", r, g, b)
	}

	// Strict 20-sprites-per-scanline test: place 25 1x1 sprites across y=50 at distinct x = i*10.
	v.ClearSAT()
	for i := uint8(0); i < 25; i++ {
		link := uint16(i + 1)
		if i == 24 {
			link = 0
		}
		x := uint16(int(i)*10 + 128)
		y := uint16(50 + 128)
		v.WriteSATEntry(i, y, link, PackCell(1, 1, false, false, true), x)
	}
	v.RenderFrame()

	if v.ScanlineOverflowCount == 0 {
		t.Fatalf("expected ScanlineOverflowCount > 0 when 25 sprites occupy scanline 50")
	}
	if !v.LastFrameOverflowLines[50] {
		t.Fatalf("expected LastFrameOverflowLines[50] == true")
	}

	// Sprite 19 (at x=190) must render Green; Sprite 20 (at x=200) must be dropped!
	r, g, b, _ = pixelRGBA(v, 190, 50)
	if r != 0 || g != 255 || b != 0 {
		t.Fatalf("sprite 19 at x=190 got (%d,%d,%d), want Green (0,255,0)", r, g, b)
	}
	r, g, b, _ = pixelRGBA(v, 200, 50)
	if r != 0 || g != 0 || b != 0 {
		t.Fatalf("sprite 20 at x=200 should be dropped by 20/line cap, got (%d,%d,%d)", r, g, b)
	}
}

func TestCellRowHScrollAndModeSwitching(t *testing.T) {
	v := NewVDPRenderer()
	v.SetPaletteColor(0, 1, 7, 0, 0) // Red
	v.SetPaletteColor(0, 2, 0, 7, 0) // Green
	v.SetPaletteColor(0, 3, 0, 0, 7) // Blue
	v.SetPaletteColor(0, 4, 7, 7, 0) // Yellow

	v.LoadTile(1, solidTile(1))
	v.LoadTile(2, solidTile(2))
	v.LoadTile(3, solidTile(3))
	v.LoadTile(4, solidTile(4))

	// Plane B row 0 (y=0..7): Red at cell 0, Green at cell 1.
	v.SetTileCell(VRAMPlaneBBase, 0, 0, PackCell(1, 0, false, false, false))
	v.SetTileCell(VRAMPlaneBBase, 1, 0, PackCell(2, 0, false, false, false))
	// Plane B row 1 (y=8..15): Red at cell 0, Blue at cell 2.
	v.SetTileCell(VRAMPlaneBBase, 0, 1, PackCell(1, 0, false, false, false))
	v.SetTileCell(VRAMPlaneBBase, 2, 1, PackCell(3, 0, false, false, false))
	// Plane A row 2 (y=16..23): Green at cell 0, Blue at cell 1.
	v.SetTileCell(VRAMPlaneABase, 0, 2, PackCell(2, 0, false, false, false))
	v.SetTileCell(VRAMPlaneABase, 1, 2, PackCell(3, 0, false, false, false))
	// Plane B row 27 (y=216..223): Red at cell 0, Yellow at cell 3.
	v.SetTileCell(VRAMPlaneBBase, 0, 27, PackCell(1, 0, false, false, false))
	v.SetTileCell(VRAMPlaneBBase, 3, 27, PackCell(4, 0, false, false, false))

	v.SetHScrollCell(0, 0, -8)
	v.SetHScrollCell(1, 0, -16)
	v.SetHScrollCell(2, -8, 0)
	v.SetHScrollCell(27, 0, -24)
	v.SetVScrollFull(0, 0)

	if v.HScrollMode != HScrollCell || v.PerLineHScroll {
		t.Fatalf("unexpected HScroll state: mode=%v perLine=%v", v.HScrollMode, v.PerLineHScroll)
	}

	v.RenderFrame()

	// All 8 scanlines in row 0 (y=0..7) read Plane B cell (1,0) -> Green.
	for _, y := range []int{0, 4, 7} {
		r, g, b, _ := pixelRGBA(v, 0, y)
		if r != 0 || g != 255 || b != 0 {
			t.Fatalf("row 0 line y=%d got (%d,%d,%d), want Green", y, r, g, b)
		}
	}
	// All 8 scanlines in row 1 (y=8..15) read Plane B cell (2,1) -> Blue.
	for _, y := range []int{8, 12, 15} {
		r, g, b, _ := pixelRGBA(v, 0, y)
		if r != 0 || g != 0 || b != 255 {
			t.Fatalf("row 1 line y=%d got (%d,%d,%d), want Blue", y, r, g, b)
		}
	}
	// Row 2 (y=16..23) reads Plane A cell (1,2) -> Blue.
	for _, y := range []int{16, 23} {
		r, g, b, _ := pixelRGBA(v, 0, y)
		if r != 0 || g != 0 || b != 255 {
			t.Fatalf("row 2 Plane A line y=%d got (%d,%d,%d), want Blue", y, r, g, b)
		}
	}
	// Row 27 (y=216..223) reads Plane B cell (3,27) -> Yellow.
	for _, y := range []int{216, 223} {
		r, g, b, _ := pixelRGBA(v, 0, y)
		if r != 255 || g != 255 || b != 0 {
			t.Fatalf("row 27 line y=%d got (%d,%d,%d), want Yellow", y, r, g, b)
		}
	}

	// Verify VRAM address layout matches hardware (row*32 = (line &^ 7)*4).
	row1A := int16((uint16(v.VRAM[VRAMHScrollBase+32]) << 8) | uint16(v.VRAM[VRAMHScrollBase+33]))
	row1B := int16((uint16(v.VRAM[VRAMHScrollBase+34]) << 8) | uint16(v.VRAM[VRAMHScrollBase+35]))
	if row1A != 0 || row1B != -16 {
		t.Fatalf("VRAM[0xFC20] got (%d,%d), want (0,-16)", row1A, row1B)
	}

	// Switch back to full-screen scroll mode (0,0) and confirm row 0, 1, 27 revert to Red.
	v.SetHScrollMode(HScrollFull)
	v.SetScrollFull(false, 0, 0)
	v.SetScrollFull(true, 0, 0)
	v.RenderFrame()
	for _, y := range []int{0, 8, 216} {
		r, g, b, _ := pixelRGBA(v, 0, y)
		if r != 255 || g != 0 || b != 0 {
			t.Fatalf("full mode y=%d got (%d,%d,%d), want Red", y, r, g, b)
		}
	}

	for _, bad := range []func(){
		func() { v.SetHScrollCell(28, 0, 0) },
		func() { v.SetHScrollMode(0x01) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid cell HScroll call")
				}
			}()
			bad()
		}()
	}
}

func TestVDPBulkTilesPlaneAndDisplayBlank(t *testing.T) {
	v := NewVDPRenderer()
	v.SetPaletteColor(0, 1, 7, 0, 0) // Red
	v.SetPaletteColor(0, 2, 0, 7, 0) // Green

	// Pack 2 tiles (64 bytes): tile 1 solid color 1, tile 2 solid color 2.
	t1 := solidTile(1)
	t2 := solidTile(2)
	tileBytes := string(append(t1[:], t2[:]...))
	v.LoadTilesBulk(1, tileBytes)

	// Pack 2 cells in Plane A row 0 (cell 0 -> tile 1, cell 1 -> tile 2).
	c1 := PackCell(1, 0, false, false, false)
	c2 := PackCell(2, 0, false, false, false)
	planeBytes := string([]byte{
		byte(c1 >> 8), byte(c1),
		byte(c2 >> 8), byte(c2),
	})
	v.LoadPlaneBulk(VRAMPlaneABase, planeBytes)

	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 0, 0); r != 255 || g != 0 || b != 0 {
		t.Fatalf("bulk tile 1 pixel got (%d,%d,%d), want Red", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 8, 0); r != 0 || g != 255 || b != 0 {
		t.Fatalf("bulk tile 2 pixel got (%d,%d,%d), want Green", r, g, b)
	}

	// Display blanked -> outputs backdrop (0,0,0), then re-enabling restores Plane A.
	v.SetDisplayEnabled(false)
	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 8, 0); r != 0 || g != 0 || b != 0 {
		t.Fatalf("blanked pixel got (%d,%d,%d), want black backdrop", r, g, b)
	}
	v.SetDisplayEnabled(true)
	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 8, 0); r != 0 || g != 255 || b != 0 {
		t.Fatalf("unblanked pixel got (%d,%d,%d), want Green", r, g, b)
	}

	// Invalid bulk args must fail fast.
	for _, bad := range []func(){
		func() { v.LoadTilesBulk(0, tileBytes) },
		func() { v.LoadTilesBulk(1, "odd") },
		func() { v.LoadTilesBulk(MaxTiles-1, tileBytes) },
		func() { v.LoadPlaneBulk(VRAMTilesBase, planeBytes) },
		func() { v.LoadPlaneBulk(VRAMPlaneABase, "odd") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid bulk VDP call")
				}
			}()
			bad()
		}()
	}
}

func TestConfigurableLayout2048TilesLineScrollVColAndHighlightShadow(t *testing.T) {
	const (
		testPlaneWBase  uint16 = 0xB000
		testPlaneABase  uint16 = 0xC000
		testPlaneBBase  uint16 = 0xE000
		testSATBase     uint16 = 0xF800
		testHScrollBase uint16 = 0xFC00
	)
	v := NewVDPRenderer()
	v.SetVRAMLayout(testPlaneABase, testPlaneBBase, testPlaneWBase, testSATBase, testHScrollBase)
	if v.ActiveMaxTiles() != MaxVRAMTiles {
		t.Fatalf("ActiveMaxTiles = %d, want %d", v.ActiveMaxTiles(), MaxVRAMTiles)
	}

	v.SetPaletteColor(0, 1, 6, 0, 0) // Red
	v.SetPaletteColor(0, 2, 0, 6, 0) // Green
	v.SetPaletteColor(0, 3, 0, 0, 6) // Blue
	v.SetPaletteColor(3, 1, 6, 6, 0) // Yellow

	// Tile 1700 (above 1536!) in gap 0xD000..0xDFFF, Tile 1701, Tile 1702, and operator sprites.
	v.LoadTile(1700, solidTile(1))
	v.LoadTile(1701, solidTile(2))
	v.LoadTile(1702, solidTile(3))
	opHi := solidTile(14)
	opSh := solidTile(15)
	v.LoadRawTiles(1703, append(opHi[:], opSh[:]...), 2)

	// Window at testPlaneWBase (0xB000), top 1 tile row (y=0..7).
	v.SetWindow(false, 0, false, 1)
	v.VDPMapFillRect(testPlaneWBase, v.PackCell(1702, 0, false, false, true), 0, 0, 2, 1, 0)

	// Plane A HLine and VLine.
	v.VDPMapHLine(testPlaneABase, []uint16{
		v.PackCell(1700, 0, false, false, false),
		v.PackCell(1701, 0, false, false, false),
	}, 0, 2, 2) // y=16..23
	v.VDPMapVLine(testPlaneBBase, []uint16{
		v.PackCell(1700, 0, false, false, false),
		v.PackCell(1701, 0, false, false, true),
	}, 3, 4, 2) // x=24..31, y=32..47

	// 224-line per-scanline HScroll + 2-tile VScroll.
	v.VDPSetScrollMode(uint8(HScrollLine), uint8(VScroll2Tile))
	v.SetHScrollLine(16, 0, 0)
	v.SetHScrollLine(17, -8, 0) // Scanline 17 shifts Plane A left by 8px -> reads cell (1,2) Green!
	v.SetVScrollColumn(1, 0, 8) // 2-tile column 1 (x=16..31) scrolls Plane B down by 8px -> y=32 reads y=40 (tile 1701, prio=true)!

	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 0, 0); r != 0 || g != 0 || b >= 200 {
		// Blue (0,0,6) -> (0,0,219)
		if b != 219 {
			t.Fatalf("Window tile 1702 at (0,0) got (%d,%d,%d), want (0,0,219)", r, g, b)
		}
	}
	if r, g, b, _ := pixelRGBA(v, 0, 16); r != 219 || g != 0 || b != 0 {
		t.Fatalf("Line 16 Plane A got (%d,%d,%d), want (219,0,0)", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 0, 17); r != 0 || g != 219 || b != 0 {
		t.Fatalf("Line 17 per-line HScroll Plane A got (%d,%d,%d), want (0,219,0)", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 24, 32); r != 0 || g != 219 || b != 0 {
		t.Fatalf("Col 1 2-tile VScroll Plane B got (%d,%d,%d), want (0,219,0)", r, g, b)
	}

	// Highlight/Shadow mode verification:
	// - Low-prio Plane A at (0,16) is Shadow (219>>1 = 109)
	// - High-prio Window at (0,0) is Normal (219)
	// - High-prio Highlight operator sprite (pal=3, col=14 -> tile 1703) over Window at (0,0) -> Highlight (128 + 219>>1 = 237)!
	// - High-prio Shadow operator sprite (pal=3, col=15 -> tile 1704) over High-prio Plane B at (24,32) -> Shadow (109)!
	v.VDPSetHighlightShadow(true)
	v.WriteSATEntry(0, uint16(0+128), 0x0001, v.PackCell(1703, 3, false, false, true), uint16(0+128))
	v.WriteSATEntry(1, uint16(32+128), 0x0000, v.PackCell(1704, 3, false, false, true), uint16(24+128))
	v.RenderFrame()

	if r, g, b, _ := pixelRGBA(v, 0, 16); r != 109 || g != 0 || b != 0 {
		t.Fatalf("Shadow low-prio Plane A at (0,16) got (%d,%d,%d), want (109,0,0)", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 8, 0); r != 0 || g != 0 || b != 219 {
		t.Fatalf("Normal high-prio Window at (8,0) got (%d,%d,%d), want (0,0,219)", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 0, 0); r != 128 || g != 128 || b != 237 {
		t.Fatalf("Highlight sprite operator over high-prio Window at (0,0) got (%d,%d,%d), want (128,128,237)", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 24, 32); r != 0 || g != 109 || b != 0 {
		t.Fatalf("Shadow sprite operator over high-prio Plane B at (24,32) got (%d,%d,%d), want (0,109,0)", r, g, b)
	}
}

func TestHBlankSplitsAndCallbackScanlineAccuracy(t *testing.T) {
	v := NewVDPRenderer()

	// Base palettes: Pal 0 color 1 = Red, Pal 0 color 2 = Green, Pal 1 color 3 = Blue.
	v.SetPaletteColor(0, 1, 7, 0, 0)
	v.SetPaletteColor(0, 2, 0, 7, 0)
	v.SetPaletteColor(1, 3, 0, 0, 7)
	v.SetBackdrop(0, 0)

	v.LoadTile(1, solidTile(1))
	v.LoadTile(2, solidTile(2))

	// Fill Plane A column 0 (x=0..7) with Tile 1 (color 1) and column 1 (x=8..15) with Tile 2 (color 2)
	// across rows 0..27 so every scanline 0..223 can be tested for palette and scroll splits.
	for row := uint8(0); row < ScreenCellRows; row++ {
		v.SetTileCell(VRAMPlaneABase, 0, row, PackCell(1, 0, false, false, false))
		v.SetTileCell(VRAMPlaneABase, 1, row, PackCell(2, 0, false, false, false))
	}

	// 1) Palette split at line 80: replace Pal 0 so color 1 becomes Blue (0,0,7).
	var splitPal [16]uint16
	splitPal[1] = PackBGR333(0, 0, 7)
	splitPal[2] = PackBGR333(7, 7, 0)
	v.AddHBlankPaletteSplit(80, 0, splitPal)

	// 2) Scroll split at line 120: shift Plane A left by 8 px (-8) so x=0 reads cell 1 (color 2 -> Yellow).
	v.AddHBlankScrollSplit(120, -8, 0)

	// 3) Backdrop split at line 160: switch backdrop to Pal 1 color 3 (Blue).
	// Clear Plane A at x=16..23 (cell 2 is tile 0 = transparent) so backdrop is visible at x=16.
	v.AddHBlankBackdropSplit(160, 1, 3)

	v.RenderFrame()

	// Scanline 79 (before palette split): x=0 is Red (255,0,0), x=16 is backdrop Black (0,0,0).
	if r, g, b, _ := pixelRGBA(v, 0, 79); r != 255 || g != 0 || b != 0 {
		t.Fatalf("line 79 x=0 before palette split got (%d,%d,%d), want Red (255,0,0)", r, g, b)
	}
	// Scanline 80 (first line of palette split): x=0 is Blue (0,0,255).
	if r, g, b, _ := pixelRGBA(v, 0, 80); r != 0 || g != 0 || b != 255 {
		t.Fatalf("line 80 x=0 at palette split got (%d,%d,%d), want Blue (0,0,255)", r, g, b)
	}

	// Scanline 119 (before scroll split): x=0 reads cell 0 (color 1 -> Blue).
	if r, g, b, _ := pixelRGBA(v, 0, 119); r != 0 || g != 0 || b != 255 {
		t.Fatalf("line 119 x=0 before scroll split got (%d,%d,%d), want Blue (0,0,255)", r, g, b)
	}
	// Scanline 120 (first line of scroll split): x=0 reads cell 1 (color 2 -> Yellow 255,255,0).
	if r, g, b, _ := pixelRGBA(v, 0, 120); r != 255 || g != 255 || b != 0 {
		t.Fatalf("line 120 x=0 at scroll split got (%d,%d,%d), want Yellow (255,255,0)", r, g, b)
	}

	// Scanline 159 (before backdrop split): x=16 is Black (0,0,0).
	if r, g, b, _ := pixelRGBA(v, 16, 159); r != 0 || g != 0 || b != 0 {
		t.Fatalf("line 159 x=16 before backdrop split got (%d,%d,%d), want Black (0,0,0)", r, g, b)
	}
	// Scanline 160 (first line of backdrop split): x=16 is Blue (0,0,255).
	if r, g, b, _ := pixelRGBA(v, 16, 160); r != 0 || g != 0 || b != 255 {
		t.Fatalf("line 160 x=16 at backdrop split got (%d,%d,%d), want Blue (0,0,255)", r, g, b)
	}

	// Verify base CRAM and Backdrop were cleanly restored at end of RenderFrame.
	if v.CRAM[0][1] != PackBGR333(7, 0, 0) {
		t.Fatalf("base CRAM[0][1] mutated after RenderFrame: got 0x%04X", v.CRAM[0][1])
	}
	if v.BackdropPal != 0 || v.BackdropIdx != 0 {
		t.Fatalf("base Backdrop mutated after RenderFrame: (%d,%d)", v.BackdropPal, v.BackdropIdx)
	}

	// Test HBlankCallback interval firing and active scroll/CRAM mutation.
	v.ClearHBlank()
	var seenLines []uint8
	v.SetHBlankCallback(50, func(line uint8, r *VDPRenderer) {
		seenLines = append(seenLines, line)
		switch line {
		case 50:
			r.SetCRAMRaw(0, 1, PackBGR333(0, 7, 7)) // Cyan
		case 100:
			r.SetHBlankActiveScroll(true, -8, 0) // Shift to Tile 2 (Green)
		}
	})
	v.RenderFrame()

	// Callback fires at lines 50, 100, 150, 200.
	if len(seenLines) != 4 || seenLines[0] != 50 || seenLines[1] != 100 || seenLines[2] != 150 || seenLines[3] != 200 {
		t.Fatalf("HBlankCallback lines = %v, want [50 100 150 200]", seenLines)
	}
	if r, g, b, _ := pixelRGBA(v, 0, 49); r != 255 || g != 0 || b != 0 {
		t.Fatalf("callback line 49 got (%d,%d,%d), want Red (255,0,0)", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 0, 50); r != 0 || g != 255 || b != 255 {
		t.Fatalf("callback line 50 got (%d,%d,%d), want Cyan (0,255,255)", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 0, 99); r != 0 || g != 255 || b != 255 {
		t.Fatalf("callback line 99 got (%d,%d,%d), want Cyan (0,255,255)", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 0, 100); r != 0 || g != 255 || b != 0 {
		t.Fatalf("callback line 100 scroll override got (%d,%d,%d), want Green (0,255,0)", r, g, b)
	}
}

func TestCopyVRAMToVRAM(t *testing.T) {
	v := NewVDPRenderer()
	for i := 0; i < 16; i++ {
		v.VRAM[0x0100+i] = byte(i + 1)
	}

	// Zero-length copy at end of VRAM returns early without panic.
	v.CopyVRAMToVRAM(0xFFFF, 0xFFFF, 0)

	// Non-overlapping sequential copy.
	v.CopyVRAMToVRAM(0x0100, 0x0200, 16)
	for i := 0; i < 16; i++ {
		if v.VRAM[0x0200+i] != byte(i+1) {
			t.Fatalf("CopyVRAMToVRAM[%d] = %d, want %d", i, v.VRAM[0x0200+i], i+1)
		}
	}

	// Overlapping forward copy repeats pattern sequentially (hardware DMA behavior).
	v.VRAM[0x0300] = 0xAA
	v.VRAM[0x0301] = 0xBB
	v.CopyVRAMToVRAM(0x0300, 0x0302, 4)
	want := []byte{0xAA, 0xBB, 0xAA, 0xBB}
	for i, w := range want {
		if v.VRAM[0x0302+i] != w {
			t.Fatalf("overlap CopyVRAMToVRAM[%d] = 0x%02X, want 0x%02X", i, v.VRAM[0x0302+i], w)
		}
	}

	// Out-of-bounds source or destination must panic.
	for _, bad := range []func(){
		func() { v.CopyVRAMToVRAM(0xFFF0, 0x0100, 17) },
		func() { v.CopyVRAMToVRAM(0x0100, 0xFFF0, 17) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on out-of-bounds CopyVRAMToVRAM")
				}
			}()
			bad()
		}()
	}
}

func TestFillVRAMAndSetVRAMConfig(t *testing.T) {
	v := NewVDPRenderer()
	v.FillVRAM(0x0400, 0xAB, 32)
	for i := 0; i < 32; i++ {
		if v.VRAM[0x0400+i] != 0xAB {
			t.Fatalf("FillVRAM[%d] = 0x%02X, want 0xAB", i, v.VRAM[0x0400+i])
		}
	}
	v.FillVRAM(0x0400, 0x00, 32)
	for i := 0; i < 32; i++ {
		if v.VRAM[0x0400+i] != 0 {
			t.Fatalf("FillVRAM zero[%d] = 0x%02X, want 0", i, v.VRAM[0x0400+i])
		}
	}
	v.SetVRAMConfig(0xC000, 0xE000, 0xB000, 0xB800, 0xBC00, 64, 64, true, false)
	if !v.H32Mode || v.PlaneWidth != 64 || v.PlaneHeight != 64 || v.activeWindow() != 0xB000 {
		t.Fatalf("SetVRAMConfig H32 64x64 failed: h32=%v plane=%dx%d win=0x%04X", v.H32Mode, v.PlaneWidth, v.PlaneHeight, v.activeWindow())
	}
	v.SetVRAMConfig(0xC000, 0xE000, 0xD000, 0xF000, 0xFC00, 64, 32, false, true)
	if v.H32Mode || !v.Interlace2 || v.PlaneWidth != 64 || v.PlaneHeight != 32 || v.activeWindow() != 0xD000 {
		t.Fatalf("SetVRAMConfig H40 64x32 interlace failed: h32=%v int2=%v plane=%dx%d win=0x%04X", v.H32Mode, v.Interlace2, v.PlaneWidth, v.PlaneHeight, v.activeWindow())
	}
}

func TestConfigurablePlaneSizes(t *testing.T) {
	v := NewVDPRenderer()
	if v.PlaneWidth != 64 || v.PlaneHeight != 32 {
		t.Fatalf("default plane size = %dx%d, want 64x32", v.PlaneWidth, v.PlaneHeight)
	}

	v.SetPaletteColor(0, 1, 7, 0, 0) // Red
	v.SetPaletteColor(0, 2, 0, 7, 0) // Green
	v.SetPaletteColor(0, 3, 0, 0, 7) // Blue
	v.LoadTile(1, solidTile(1))
	v.LoadTile(2, solidTile(2))
	v.LoadTile(3, solidTile(3))

	// 32x32 plane wraps horizontally at 256px and vertically at 256px.
	v.SetPlaneSize(32, 32)
	v.SetPlaneCell(VRAMPlaneABase, 0, 0, PackCell(1, 0, false, false, false))
	v.SetPlaneCell(VRAMPlaneABase, 1, 0, PackCell(2, 0, false, false, false))
	v.SetScrollFull(false, 0, 0)
	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 256, 0); r != 255 || g != 0 || b != 0 {
		t.Fatalf("32x32 wrap x=256 got (%d,%d,%d), want Red", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 264, 0); r != 0 || g != 255 || b != 0 {
		t.Fatalf("32x32 wrap x=264 got (%d,%d,%d), want Green", r, g, b)
	}

	// Default layout must reject 64x64 and 128x32 because 8 KB planes overlap Window/SAT.
	for _, bad := range []func(){
		func() { v.SetPlaneSize(64, 64) },
		func() { v.SetPlaneSize(128, 32) },
		func() { v.SetPlaneSize(128, 64) },
		func() { v.SetPlaneSize(16, 32) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid or overlapping SetPlaneSize")
				}
			}()
			bad()
		}()
	}

	// Non-overlapping 8 KB plane layout supports 128x32 and 64x64.
	v.SetVRAMLayout(0x8000, 0xA000, 0xC000, 0xD000, 0xD400)
	v.SetPlaneSize(128, 32)
	v.VDPMapHLine(0x8000, []uint16{PackCell(3, 0, false, false, false)}, 100, 1, 1)
	v.SetScrollFull(false, -800, 0) // x=0 samples px=800 (cell 100), y=8 samples py=8 (row 1)
	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 0, 8); r != 0 || g != 0 || b != 255 {
		t.Fatalf("128x32 cell (100,1) got (%d,%d,%d), want Blue", r, g, b)
	}

	v.SetPlaneSize(64, 64)
	v.VDPMapFillRect(0x8000, PackCell(2, 0, false, false, false), 0, 40, 2, 1, 0)
	v.VDPMapVLine(0xA000, []uint16{PackCell(1, 0, false, false, false)}, 3, 50, 1)
	v.SetScrollFull(false, 0, 320) // y=0 samples py=320 (row 40)
	v.SetScrollFull(true, 0, 400)  // y=0 samples py=400 (row 50)
	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 0, 0); r != 0 || g != 255 || b != 0 {
		t.Fatalf("64x64 Plane A row 40 got (%d,%d,%d), want Green", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 24, 0); r != 255 || g != 0 || b != 0 {
		t.Fatalf("64x64 Plane B row 50 got (%d,%d,%d), want Red", r, g, b)
	}

	// 32x64 Plane A uses 32-cell stride and wraps vertically at 512px.
	v.SetPlaneSize(32, 64)
	v.SetPlaneCell(0x8000, 1, 63, PackCell(3, 0, false, false, false))
	v.SetScrollFull(false, 0, 504)
	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 8, 0); r != 0 || g != 0 || b != 255 {
		t.Fatalf("32x64 Plane A row 63 got (%d,%d,%d), want Blue", r, g, b)
	}
}

func TestH32ModeAndWindowBoundary(t *testing.T) {
	v := NewVDPRenderer()
	v.SetPaletteColor(0, 1, 7, 0, 0) // Red (Plane A)
	v.SetPaletteColor(0, 2, 0, 7, 0) // Green (Window)
	v.SetPaletteColor(0, 3, 0, 0, 7) // Blue (Sprite / Backdrop)
	v.LoadTile(1, solidTile(1))
	v.LoadTile(2, solidTile(2))
	v.LoadTile(3, solidTile(3))

	v.SetDisplayMode(true, false)
	if v.ActiveScreenWidth() != 256 || v.ActiveScreenHeight() != 224 {
		t.Fatalf("H32 active dims = %dx%d, want 256x224", v.ActiveScreenWidth(), v.ActiveScreenHeight())
	}

	// H32 allows 2 KB Window (0xD800) and 512 B SAT (0xFA00).
	v.SetVRAMLayout(0xC000, 0xE000, 0xD800, 0xFA00, 0xFC00)
	v.SetBackdrop(0, 3) // Blue backdrop

	// Window right from cell 15 (x=240..255), and clamp >16 to 16.
	v.SetWindow(false, 20, false, 0)
	if v.WinXCells != 16 {
		t.Fatalf("H32 SetWindow clamped WinXCells = %d, want 16", v.WinXCells)
	}
	v.SetWindow(true, 15, false, 0)
	v.VDPMapFillRect(0xD800, v.PackCell(2, 0, false, false, false), 30, 0, 2, 1, 0)
	v.SetPlaneCell(0xC000, 0, 0, v.PackCell(1, 0, false, false, false))
	v.RenderFrame()

	if r, g, b, _ := pixelRGBA(v, 0, 0); r != 255 || g != 0 || b != 0 {
		t.Fatalf("H32 Plane A (0,0) got (%d,%d,%d), want Red", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 240, 0); r != 0 || g != 255 || b != 0 {
		t.Fatalf("H32 Window (240,0) got (%d,%d,%d), want Green", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 256, 0); r != 0 || g != 0 || b != 255 {
		t.Fatalf("H32 overscan border (256,0) got (%d,%d,%d), want Blue backdrop", r, g, b)
	}

	// H32 enforces 16 sprites per scanline limit.
	v.ClearSAT()
	v.SetBackdrop(0, 0)
	for i := uint8(0); i < 18; i++ {
		link := uint16(i + 1)
		if i == 17 {
			link = 0
		}
		v.WriteSATEntry(i, uint16(40+128), link, v.PackCell(3, 0, false, false, true), uint16(int(i)*10+128))
	}
	v.RenderFrame()
	if !v.SpriteOverflow || !v.LastFrameOverflowLines[40] {
		t.Fatalf("H32 expected SpriteOverflow on 18 sprites at line 40")
	}
	if r, g, b, _ := pixelRGBA(v, 150, 40); r != 0 || g != 0 || b != 255 {
		t.Fatalf("H32 sprite 15 at x=150 got (%d,%d,%d), want Blue", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 160, 40); r != 0 || g != 0 || b != 0 {
		t.Fatalf("H32 sprite 16 at x=160 should be dropped, got (%d,%d,%d)", r, g, b)
	}

	// Switching back to H40 with 2 KB Window / 512 B SAT must panic.
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic switching to H40 with H32-only Window/SAT alignment")
			}
		}()
		v.SetDisplayMode(false, false)
	}()
}

func TestInterlaceMode2(t *testing.T) {
	v := NewVDPRenderer()
	if v.FrameRGBAInterlaced != nil {
		t.Fatalf("expected FrameRGBAInterlaced nil in normal 224p mode")
	}
	v.RenderFrame()
	if v.FrameRGBAInterlaced != nil {
		t.Fatalf("expected FrameRGBAInterlaced still nil after 224p RenderFrame")
	}

	v.SetPaletteColor(0, 1, 7, 0, 0) // Red
	v.SetPaletteColor(0, 2, 0, 7, 0) // Green
	v.SetPaletteColor(0, 3, 0, 0, 7) // Blue

	// Build 8x16 64-byte tile at tile index 1 (byte offset 64..127):
	// top 8 rows (y=0..7) = color 1 (Red), bottom 8 rows (y=8..15) = color 2 (Green).
	v.LoadTile(2, solidTile(1))
	v.LoadTile(3, solidTile(2))

	// Build 8x16 sprite tile at tile index 2 (byte offset 128..191):
	// only row 0 is color 3 (Blue), row 1..15 transparent.
	var topRow [32]byte
	for i := 0; i < 4; i++ {
		topRow[i] = 0x33
	}
	v.LoadTile(4, topRow)

	v.SetDisplayMode(false, true)
	if v.ActiveScreenWidth() != 320 || v.ActiveScreenHeight() != 448 {
		t.Fatalf("Interlace2 dims = %dx%d, want 320x448", v.ActiveScreenWidth(), v.ActiveScreenHeight())
	}

	// Place Plane A tile 1 at (0, 0) and (1, 0) with VFlip.
	v.SetPlaneCell(VRAMPlaneABase, 0, 0, PackCell(1, 0, false, false, false))
	v.SetPlaneCell(VRAMPlaneABase, 1, 0, PackCell(1, 0, false, true, false))

	// Place 8x16 sprite tile 2 at screen (16, 1) (SAT Y = 256 + 1) with VFlip -> row 0 moves to y = 1+15 = 16!
	v.WriteSATEntry(0, uint16(256+1), 0x0000, PackCell(2, 0, false, true, true), uint16(128+16))

	v.RenderFrame()
	if len(v.FrameRGBAInterlaced) != 320*448*4 {
		t.Fatalf("FrameRGBAInterlaced len = %d, want %d", len(v.FrameRGBAInterlaced), 320*448*4)
	}

	getI := func(x, y int) (r, g, b uint8) {
		p := (y*320 + x) * 4
		return v.FrameRGBAInterlaced[p], v.FrameRGBAInterlaced[p+1], v.FrameRGBAInterlaced[p+2]
	}

	// Unflipped 8x16 tile: y=0 Red, y=15 Green.
	if r, g, b := getI(0, 0); r != 255 || g != 0 || b != 0 {
		t.Fatalf("Interlace2 (0,0) got (%d,%d,%d), want Red", r, g, b)
	}
	if r, g, b := getI(0, 15); r != 0 || g != 255 || b != 0 {
		t.Fatalf("Interlace2 (0,15) got (%d,%d,%d), want Green", r, g, b)
	}
	// VFlipped 8x16 tile: y=0 Green, y=15 Red.
	if r, g, b := getI(8, 0); r != 0 || g != 255 || b != 0 {
		t.Fatalf("Interlace2 VFlip (8,0) got (%d,%d,%d), want Green", r, g, b)
	}
	if r, g, b := getI(8, 15); r != 255 || g != 0 || b != 0 {
		t.Fatalf("Interlace2 VFlip (8,15) got (%d,%d,%d), want Red", r, g, b)
	}
	// VFlipped 8x16 sprite: row 0 mapped to y=16 -> Blue.
	if r, g, b := getI(16, 16); r != 0 || g != 0 || b != 255 {
		t.Fatalf("Interlace2 VFlip sprite (16,16) got (%d,%d,%d), want Blue", r, g, b)
	}
	// Downsampled 224p preview in FrameRGBA has Red at (0,0) and Green at (0,7).
	if r, g, b, _ := pixelRGBA(v, 0, 0); r != 255 || g != 0 || b != 0 {
		t.Fatalf("Interlace2 preview (0,0) got (%d,%d,%d), want Red", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 0, 7); r != 0 || g != 255 || b != 0 {
		t.Fatalf("Interlace2 preview (0,7) got (%d,%d,%d), want Green", r, g, b)
	}
}

func TestExtendedVBlankLetterboxing(t *testing.T) {
	v := NewVDPRenderer()
	v.SetPaletteColor(0, 1, 7, 0, 0) // Red
	v.SetPaletteColor(0, 2, 0, 0, 7) // Blue (Backdrop)
	v.SetBackdrop(0, 2)
	v.LoadTile(1, solidTile(1))
	v.VDPMapFillRect(VRAMPlaneABase, PackCell(1, 0, false, false, false), 0, 0, 40, 28, 0)

	var cbLines []uint8
	v.SetHBlankCallback(20, func(line uint8, r *VDPRenderer) {
		cbLines = append(cbLines, line)
	})
	v.SetExtendedVBlankLines(24) // Active lines: 0..199, letterbox: 200..223
	v.RenderFrame()

	if r, g, b, _ := pixelRGBA(v, 0, 199); r != 255 || g != 0 || b != 0 {
		t.Fatalf("line 199 before letterbox got (%d,%d,%d), want Red", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 0, 200); r != 0 || g != 0 || b != 255 {
		t.Fatalf("line 200 in letterbox got (%d,%d,%d), want Blue backdrop", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 0, 223); r != 0 || g != 0 || b != 255 {
		t.Fatalf("line 223 in letterbox got (%d,%d,%d), want Blue backdrop", r, g, b)
	}
	// Callback at line 200 and 220 must be skipped during extended VBlank.
	for _, ln := range cbLines {
		if ln >= 200 {
			t.Fatalf("HBlankCallback fired during extended VBlank at line %d", ln)
		}
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic for ExtendedVBlankLines > 64")
			}
		}()
		v.SetExtendedVBlankLines(65)
	}()
}

func TestVDPStatusFlagsAndHVCounter(t *testing.T) {
	v := NewVDPRenderer()
	if got := v.StatusFlags(); got != VDPStatusFIFOEmpty {
		t.Fatalf("initial StatusFlags = 0x%04X, want 0x%04X", got, VDPStatusFIFOEmpty)
	}
	if got := v.HVCounter(); got != 0 {
		t.Fatalf("initial HVCounter = 0x%04X, want 0", got)
	}

	v.SetPaletteColor(0, 1, 7, 0, 0)
	v.LoadTile(1, solidTile(1))

	// Transparent sprite over solid sprite must NOT collide.
	var emptyTile [32]byte
	v.LoadTile(2, emptyTile)
	v.WriteSATEntry(0, uint16(10+128), 0x0001, PackCell(2, 0, false, false, true), uint16(10+128))
	v.WriteSATEntry(1, uint16(10+128), 0x0000, PackCell(1, 0, false, false, true), uint16(10+128))

	var cbStatus uint16
	var cbHV uint16
	v.SetHBlankCallback(50, func(line uint8, r *VDPRenderer) {
		if line == 50 {
			cbStatus = r.StatusFlags()
			cbHV = r.HVCounter()
		}
	})
	v.RenderFrame()
	if v.SpriteCollision {
		t.Fatalf("expected no SpriteCollision on transparent overlap")
	}
	if (cbStatus & VDPStatusVBlank) != 0 {
		t.Fatalf("expected VBlank clear at scanline 50, got status 0x%04X", cbStatus)
	}
	if cbHV != (50 << 8) {
		t.Fatalf("HVCounter at line 50 = 0x%04X, want 0x%04X", cbHV, 50<<8)
	}
	if v.CurrentScanline != ScreenHeight || v.HVCounter() != (ScreenHeight<<8) {
		t.Fatalf("post-frame scanline/HV = %d / 0x%04X", v.CurrentScanline, v.HVCounter())
	}
	if want := VDPStatusFIFOEmpty | VDPStatusVBlank; v.StatusFlags() != want {
		t.Fatalf("post-frame StatusFlags = 0x%04X, want 0x%04X", v.StatusFlags(), want)
	}

	// Overlapping solid sprites set SpriteCollision.
	v.ClearHBlank()
	v.WriteSATEntry(0, uint16(10+128), 0x0001, PackCell(1, 0, false, false, true), uint16(10+128))
	v.WriteSATEntry(1, uint16(10+128), 0x0000, PackCell(1, 0, false, false, true), uint16(14+128))
	v.RenderFrame()
	if !v.SpriteCollision || (v.StatusFlags()&VDPStatusSpriteCollision) == 0 {
		t.Fatalf("expected SpriteCollision set in status 0x%04X", v.StatusFlags())
	}
}

func TestHardwareSpriteMaskingX0(t *testing.T) {
	v := NewVDPRenderer()
	v.SetPaletteColor(0, 1, 7, 0, 0) // Red
	v.SetPaletteColor(0, 2, 0, 7, 0) // Green
	v.SetPaletteColor(0, 3, 0, 0, 7) // Blue
	v.LoadTile(1, solidTile(1))
	v.LoadTile(2, solidTile(2))
	v.LoadTile(3, solidTile(3))

	// Link order: 0 (rawX=0 at y=40) -> 2 (visible Red at x=16, y=40) -> 1 (rawX=0 mask at y=40) -> 3 (Blue at x=40, y=40, masked!) -> 4 (Green at x=60, y=60, not covered by mask).
	v.WriteSATEntry(0, uint16(40+128), 0x0002, PackCell(1, 0, false, false, true), 0)
	v.WriteSATEntry(2, uint16(40+128), 0x0001, PackCell(1, 0, false, false, true), uint16(16+128))
	v.WriteSATEntry(1, uint16(40+128), 0x0003, PackCell(1, 0, false, false, true), 0)
	v.WriteSATEntry(3, uint16(40+128), 0x0004, PackCell(3, 0, false, false, true), uint16(40+128))
	v.WriteSATEntry(4, uint16(60+128), 0x0000, PackCell(2, 0, false, false, true), uint16(60+128))

	v.RenderFrame()

	// Sprite 2 (before mask) renders Red at (16, 40).
	if r, g, b, _ := pixelRGBA(v, 16, 40); r != 255 || g != 0 || b != 0 {
		t.Fatalf("sprite 2 before X=0 mask got (%d,%d,%d), want Red", r, g, b)
	}
	// Sprite 3 (after X=0 mask on y=40) is masked out -> backdrop Black.
	if r, g, b, _ := pixelRGBA(v, 40, 40); r != 0 || g != 0 || b != 0 {
		t.Fatalf("sprite 3 after X=0 mask got (%d,%d,%d), want Black backdrop", r, g, b)
	}
	// Sprite 4 on y=60 is NOT covered by sprite 1's y=40..47 mask -> renders Green!
	if r, g, b, _ := pixelRGBA(v, 60, 60); r != 0 || g != 255 || b != 0 {
		t.Fatalf("sprite 4 on y=60 got (%d,%d,%d), want Green", r, g, b)
	}
}

func TestDynamicDisplayModeAndLayoutTransitions(t *testing.T) {
	v := NewVDPRenderer()
	v.SetDisplayEnabled(true)
	v.SetPaletteColor(0, 1, 7, 0, 0) // Red
	v.SetPaletteColor(0, 2, 0, 7, 0) // Green
	v.SetPaletteColor(0, 3, 0, 0, 7) // Blue

	// 1. H40 (320x224, 64x32 default layout)
	if w := v.ActiveScreenWidth(); w != 320 {
		t.Fatalf("initial ActiveScreenWidth = %d, want 320", w)
	}
	v.LoadTile(1, solidTile(1))
	v.SetTileCell(VRAMPlaneABase, 38, 10, PackCell(1, 0, false, false, false)) // x=304 (visible in H40)
	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 304, 80); r != 255 || g != 0 || b != 0 {
		t.Fatalf("H40 right edge pixel = (%d,%d,%d), want Red", r, g, b)
	}

	// 2. H40 (64x32) -> H32 (64x64) Cutscene layout: C000/E000/B000/B800/BC00
	v.SetDisplayMode(true, false)
	v.SetVRAMLayout(0xC000, 0xE000, 0xB000, 0xB800, 0xBC00)
	v.SetPlaneSize(64, 64)
	if w := v.ActiveScreenWidth(); w != 256 {
		t.Fatalf("H32 ActiveScreenWidth = %d, want 256", w)
	}
	v.LoadTile(2, solidTile(2))
	v.SetTileCell(0xE000, 10, 40, PackCell(2, 0, false, false, false)) // lower half of 64x64 plane
	v.SetVScrollFull(0, 32*8)
	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 80, 64); r != 0 || g != 255 || b != 0 {
		t.Fatalf("H32 64x64 Plane B pixel = (%d,%d,%d), want Green", r, g, b)
	}

	// 3. H32 (64x64) -> H32 (64x32) Stage 1 layout: C000/E000/D800/D000/D400
	v.SetPlaneSize(64, 32)
	v.SetVRAMLayout(0xC000, 0xE000, 0xD800, 0xD000, 0xD400)
	v.SetVScrollFull(0, 0)
	v.SetWindow(false, 0, false, 4)
	v.LoadTile(3, solidTile(3))
	v.SetTileCell(0xD800, 4, 1, PackCell(3, 0, false, false, false)) // HUD row 1
	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 32, 8); r != 0 || g != 0 || b != 255 {
		t.Fatalf("H32 Stage 1 HUD pixel = (%d,%d,%d), want Blue", r, g, b)
	}

	// 4. H32 (64x32) -> H40 (64x32) Title layout: C000/E000/D000/F000/FC00
	v.SetVRAMLayout(VRAMPlaneABase, VRAMPlaneBBase, VRAMWindowBase, VRAMSATBase, VRAMHScrollBase)
	v.SetDisplayMode(false, false)
	v.SetWindow(false, 0, false, 0)
	if w := v.ActiveScreenWidth(); w != 320 {
		t.Fatalf("restored H40 ActiveScreenWidth = %d, want 320", w)
	}
	v.LoadTile(1, solidTile(1))
	v.SetTileCell(VRAMPlaneABase, 38, 10, PackCell(1, 0, false, false, false))
	v.RenderFrame()
	if r, g, b, _ := pixelRGBA(v, 304, 80); r != 255 || g != 0 || b != 0 {
		t.Fatalf("restored H40 right edge pixel = (%d,%d,%d), want Red", r, g, b)
	}
}

func TestSprite9BitXYWraparoundAndX0MaskParity(t *testing.T) {
	v := NewVDPRenderer()
	v.SetDisplayEnabled(true)
	v.SetPaletteColor(0, 0, 0, 0, 0)
	v.SetPaletteColor(0, 1, 7, 0, 0) // Red
	v.SetPaletteColor(0, 2, 0, 7, 0) // Green
	v.SetPaletteColor(0, 3, 0, 0, 7) // Blue
	v.LoadTile(1, solidTile(1))
	v.LoadTile(2, solidTile(2))
	v.LoadTile(3, solidTile(3))

	// Sprite 0: Red at (16, 40) -> sets seenNonZeroX = true on scanlines 40..47.
	// Sprite 1: x = 384 -> rawX = (384+128)&0x1FF = 0! Must act as hardware X=0 mask on y=40..47!
	// Sprite 2: Green at (60, 40) -> must be masked out by Sprite 1!
	// Sprite 3: Blue at x = 512+80 (rawX = (592+128)&0x3FF = 720 -> 9-bit = 208 -> sx = 80),
	//           y = 512+80 (rawY = (592+128)&0x3FF = 720 -> 9-bit = 208 -> sy = 80) -> wraps to (80, 80)!
	v.WriteSATEntry(0, 40+128, 1, PackCell(1, 0, false, false, true), 16+128)
	v.WriteSATEntry(1, 40+128, 2, PackCell(2, 0, false, false, true), 384+128) // bit 9 set: 0x0200 -> 9-bit 0!
	v.WriteSATEntry(2, 40+128, 3, PackCell(2, 0, false, false, true), 60+128)
	v.WriteSATEntry(3, 512+80+128, 0, PackCell(3, 0, false, false, true), 512+80+128)
	v.RenderFrame()

	if r, g, b, _ := pixelRGBA(v, 16, 40); r != 255 || g != 0 || b != 0 {
		t.Fatalf("sprite 0 got (%d,%d,%d), want Red", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 60, 40); r != 0 || g != 0 || b != 0 {
		t.Fatalf("sprite 2 after x=384 (rawX=0x200->0) mask got (%d,%d,%d), want Black backdrop", r, g, b)
	}
	if r, g, b, _ := pixelRGBA(v, 80, 80); r != 0 || g != 0 || b != 255 {
		t.Fatalf("9-bit wrapped sprite 3 at (80,80) got (%d,%d,%d), want Blue", r, g, b)
	}

	// Interlace Mode 2 preserves 10-bit Y (y=320 -> rawY = 320+256 = 576 = 0x0240, bit 9 must NOT be stripped).
	v.Reset()
	v.SetDisplayEnabled(true)
	v.SetDisplayMode(false, true)
	v.SetPaletteColor(0, 1, 7, 0, 0)
	// Interlace2 tile 1 occupies VRAM tiles 2..3 (bytes 64..127).
	v.LoadTile(2, solidTile(1))
	v.LoadTile(3, solidTile(1))
	v.WriteSATEntry(0, 320+256, 0, PackCell(1, 0, false, false, true), 40+128)
	v.RenderFrame()
	// Interlaced line 320 averages into FrameRGBA row 160; non-interlaced 9-bit truncation would wrongly land at y=-192.
	if r, g, b, _ := pixelRGBA(v, 40, 160); r != 255 || g != 0 || b != 0 {
		t.Fatalf("Interlace2 10-bit Y sprite at row 160 got (%d,%d,%d), want Red", r, g, b)
	}
}

func TestVScroll2TileAlignsWithFineHScroll(t *testing.T) {
	v := NewVDPRenderer()
	v.SetDisplayEnabled(true)
	v.SetPaletteColor(0, 0, 0, 0, 0)
	v.SetPaletteColor(0, 1, 7, 0, 0) // Red (row 0 of tile col 0)
	v.SetPaletteColor(0, 2, 0, 7, 0) // Green (row 1 of tile col 0)
	v.SetPaletteColor(0, 3, 0, 0, 7) // Blue (row 1 of tile col 1)
	v.LoadTile(1, solidTile(1))
	v.LoadTile(2, solidTile(2))
	v.LoadTile(3, solidTile(3))

	// Plane A 2-cell column 0 (cells x=0..1): row 0 = Red, row 1 = Green.
	// Plane A 2-cell column 1 (cells x=2..3): row 0 = Red, row 1 = Blue.
	v.SetTileCell(VRAMPlaneABase, 0, 0, PackCell(1, 0, false, false, false))
	v.SetTileCell(VRAMPlaneABase, 1, 0, PackCell(1, 0, false, false, false))
	v.SetTileCell(VRAMPlaneABase, 0, 1, PackCell(2, 0, false, false, false))
	v.SetTileCell(VRAMPlaneABase, 1, 1, PackCell(2, 0, false, false, false))
	v.SetTileCell(VRAMPlaneABase, 2, 0, PackCell(1, 0, false, false, false))
	v.SetTileCell(VRAMPlaneABase, 3, 0, PackCell(1, 0, false, false, false))
	v.SetTileCell(VRAMPlaneABase, 2, 1, PackCell(3, 0, false, false, false))
	v.SetTileCell(VRAMPlaneABase, 3, 1, PackCell(3, 0, false, false, false))

	// Shift Plane A right by hScrollA = +8 (fine = 8):
	// Plane A column 0 (cells 0..1) spans screen x = 8..23, and column 1 (cells 2..3) spans x = 24..39.
	// Set VSRAM column 0 vScrollA = 0 (shows row 0 Red) and column 1 vScrollA = 8 (shows row 1 Blue).
	v.VDPSetScrollMode(uint8(HScrollFull), uint8(VScroll2Tile))
	v.SetScrollFull(false, 8, 0)
	v.SetVScrollColumn(0, 0, 0)
	v.SetVScrollColumn(1, 8, 0)
	v.RenderFrame()

	// Screen x=18 lies inside Plane A's 2-cell column 0 (x=8..23): must use VSRAM col 0 (Red),
	// NOT fixed x>>4 == 1 (Green)!
	if r, g, b, _ := pixelRGBA(v, 18, 2); r != 255 || g != 0 || b != 0 {
		t.Fatalf("fine HScroll=+8 pixel x=18 (col 0) got (%d,%d,%d), want Red", r, g, b)
	}
	// Screen x=26 lies inside Plane A's 2-cell column 1 (x=24..39): must use VSRAM col 1 (Blue)!
	if r, g, b, _ := pixelRGBA(v, 26, 2); r != 0 || g != 0 || b != 255 {
		t.Fatalf("fine HScroll=+8 pixel x=26 (col 1) got (%d,%d,%d), want Blue", r, g, b)
	}
}
