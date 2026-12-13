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
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"unsafe"

	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
	"github.com/danicat/chibiten/internal/ir"
)

func solidTileBytes(colorIdx uint8) [32]byte {
	var b [32]byte
	px := (colorIdx << 4) | (colorIdx & 0x0F)
	for i := range b {
		b[i] = px
	}
	return b
}

func readVRAMPixel(vdp *ebitenhost.VDPRenderer, x, y int) (uint8, uint8, uint8) {
	off := (y*ebitenhost.ScreenWidth + x) * 4
	return vdp.FrameRGBA[off], vdp.FrameRGBA[off+1], vdp.FrameRGBA[off+2]
}

func TestScreenStructDoesNotGrowWRAM(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	modDir := t.TempDir()
	goMod := "module wrambudgetcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + wd + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import "github.com/danicat/chibiten"

type G struct{}

func (g *G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *G) Update() error              { return nil }
func (g *G) Draw(s *chibiten.Screen)    { s.Commit() }

var g G

func main() {
	_ = chibiten.Run(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := checker.LoadAndCheck(checker.Config{Dir: modDir}, ".")
	if err != nil {
		t.Fatalf("LoadAndCheck failed: %v", err)
	}
	const baselineMDScreenBytes = 9104
	found := false
	for _, sym := range res.WRAMProfile.Symbols {
		if sym.Pkg == "github.com/danicat/chibiten" && sym.Name == "mdScreen" {
			found = true
			if sym.Bytes > baselineMDScreenBytes {
				t.Fatalf("github.com/danicat/chibiten.mdScreen grew to %d bytes (budget max %d bytes)", sym.Bytes, baselineMDScreenBytes)
			}
		}
	}
	if !found {
		t.Fatalf("expected chibiten.mdScreen in WRAMProfile")
	}
	if got := unsafe.Sizeof(Screen{}); got > 10632 {
		t.Fatalf("desktop Screen size %d unexpectedly large", got)
	}
}

func TestCopyVRAMToVRAMAndCopyTilesVRAM(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.resetAll()
	s.SetPaletteColor(0, 1, 7, 0, 0)
	s.SetPaletteColor(0, 2, 0, 7, 0)
	s.LoadTile(1, solidTileBytes(1))
	s.LoadTile(2, solidTileBytes(2))

	// Copy 2 tiles from tiles 1..2 into tiles 5..6 and render them on Plane A.
	s.CopyTilesVRAM(1, 5, 2)
	s.SetTile(PlaneA, 0, 0, 5, 0, false, false, false)
	s.SetTile(PlaneA, 1, 0, 6, 0, false, false, false)

	// Zero-length copy must be a safe no-op.
	s.CopyVRAMToVRAM(0x0020, 0x0040, 0)
	s.CopyTilesVRAM(1, 2, 0)

	// Exercise overflow queue (> 16 copies) cleanly.
	for i := 0; i < 20; i++ {
		s.CopyTilesVRAM(1, 10+uint16(i), 1)
	}
	s.SetTile(PlaneA, 2, 0, 29, 0, false, false, false)

	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	if r, g, b := readVRAMPixel(vdp, 0, 0); r != 255 || g != 0 || b != 0 {
		t.Fatalf("copied tile 5 pixel got (%d,%d,%d), want (255,0,0)", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 8, 0); r != 0 || g != 255 || b != 0 {
		t.Fatalf("copied tile 6 pixel got (%d,%d,%d), want (0,255,0)", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 16, 0); r != 255 || g != 0 || b != 0 {
		t.Fatalf("overflow copied tile 29 pixel got (%d,%d,%d), want (255,0,0)", r, g, b)
	}

	for _, bad := range []func(){
		func() { s.CopyVRAMToVRAM(0xFFF0, 0x0020, 32) },
		func() { s.CopyVRAMToVRAM(0x0020, 0xFFF0, 32) },
		func() { s.CopyTilesVRAM(1, 0, 1) },
		func() { s.CopyTilesVRAM(1, MaxTiles, 1) },
		func() { s.CopyTilesVRAM(MaxTiles, 1, 1) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid VRAM copy bounds")
				}
			}()
			bad()
		}()
	}
}

func TestScreenPlaneSizeBoundsAndStrides(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.resetAll()
	s.SetPaletteColor(0, 1, 7, 0, 0)
	s.SetPaletteColor(0, 2, 0, 7, 0)
	s.SetPaletteColor(0, 3, 0, 0, 7)
	s.LoadTile(1, solidTileBytes(1))
	s.LoadTile(2, solidTileBytes(2))
	s.LoadTile(3, solidTileBytes(3))

	// 32x32 wraps horizontally at 256px (32 cells).
	s.SetPlaneSize(PlaneSize32x32)
	s.SetTile(PlaneA, 0, 0, 1, 0, false, false, false)
	s.SetTile(PlaneA, 1, 0, 2, 0, false, false, false)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	if r, g, b := readVRAMPixel(vdp, 256, 0); r != 255 || g != 0 || b != 0 {
		t.Fatalf("32x32 wrap x=256 got (%d,%d,%d), want (255,0,0)", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 264, 0); r != 0 || g != 255 || b != 0 {
		t.Fatalf("32x32 wrap x=264 got (%d,%d,%d), want (0,255,0)", r, g, b)
	}

	// Out-of-bounds x=32 must panic on 32x32 plane.
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic for SetTile x=32 on 32x32 plane")
			}
		}()
		s.SetTile(PlaneA, 32, 0, 1, 0, false, false, false)
	}()

	// Switch to non-overlapping 8 KB plane layout for 128x32 and 64x64.
	s.SetVRAMLayout(0x8000, 0xA000, 0xC000, 0xD000, 0xD400)
	s.SetPlaneSize(PlaneSize128x32)
	s.MapHLine(PlaneA, []uint16{s.PackCell(3, 0, false, false, false)}, 100, 1, 1)
	s.SetScroll(PlaneA, -800, 0)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	if r, g, b := readVRAMPixel(vdp, 0, 8); r != 0 || g != 0 || b != 255 {
		t.Fatalf("128x32 cell (100,1) got (%d,%d,%d), want (0,0,255)", r, g, b)
	}

	s.SetPlaneSize(PlaneSize64x64)
	s.MapFillRect(PlaneA, s.PackCell(2, 0, false, false, false), 0, 40, 2, 1, 0)
	s.MapVLine(PlaneB, []uint16{s.PackCell(1, 0, false, false, false)}, 3, 50, 1)
	s.SetScroll(PlaneA, 0, 320)
	s.SetScroll(PlaneB, 0, 400)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	if r, g, b := readVRAMPixel(vdp, 0, 0); r != 0 || g != 255 || b != 0 {
		t.Fatalf("64x64 Plane A row 40 got (%d,%d,%d), want (0,255,0)", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 24, 0); r != 255 || g != 0 || b != 0 {
		t.Fatalf("64x64 Plane B row 50 got (%d,%d,%d), want (255,0,0)", r, g, b)
	}

	// 32x64 Plane A must allow 4 KB LoadPlaneDMA (32*64*2 = 4096) and reject invalid size.
	s.SetPlaneSize(PlaneSize32x64)
	s.SetTile(PlaneA, 1, 63, 3, 0, false, false, false)
	s.SetScroll(PlaneA, 0, 504)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	if r, g, b := readVRAMPixel(vdp, 8, 0); r != 0 || g != 0 || b != 255 {
		t.Fatalf("32x64 row 63 got (%d,%d,%d), want (0,0,255)", r, g, b)
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic for invalid plane size 0x20")
			}
		}()
		s.SetPlaneSize(0x20)
	}()
}

func TestScreenDisplayModeExtendedVBlankAndStatusHV(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.resetAll()
	s.SetPaletteColor(0, 1, 7, 0, 0)
	s.SetPaletteColor(0, 2, 0, 7, 0)
	s.SetPaletteColor(0, 3, 0, 0, 7)
	s.LoadTile(1, solidTileBytes(1))
	s.LoadTile(2, solidTileBytes(2))

	// H32 mode (256px wide) with 2 KB Window at 0xD800 and 512 B SAT at 0xFA00.
	s.SetDisplayMode(true, false)
	s.SetVRAMLayout(0xC000, 0xE000, 0xD800, 0xFA00, 0xFC00)
	s.SetBackdrop(0, 3)
	s.SetWindow(false, 20, false, 0)
	if s.winXCells != 16 {
		t.Fatalf("H32 SetWindow clamped winXCells = %d, want 16", s.winXCells)
	}
	s.SetWindow(false, 0, false, 0)

	// Place overlapping sprites in slots 0 and 1 to trigger SpriteCollision.
	s.SetSprite(0, 16, 16, 1, 1, 1, 0, false, false, true)
	s.SetSprite(1, 16, 16, 2, 1, 1, 0, false, false, true)
	s.SetExtendedVBlank(24) // Lines 200..223 show backdrop color (0,0,255).

	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	if !vdp.H32Mode || vdp.ExtendedVBlankLines != 24 {
		t.Fatalf("desktop VDP state mismatch: H32=%v extVBlank=%d", vdp.H32Mode, vdp.ExtendedVBlankLines)
	}
	// Border x >= 256 and extended VBlank y=210 must show Blue backdrop.
	if r, g, b := readVRAMPixel(vdp, 280, 10); r != 0 || g != 0 || b != 255 {
		t.Fatalf("H32 border pixel got (%d,%d,%d), want (0,0,255)", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 10, 210); r != 0 || g != 0 || b != 255 {
		t.Fatalf("extended VBlank pixel got (%d,%d,%d), want (0,0,255)", r, g, b)
	}

	if !s.SpriteCollision() {
		t.Fatalf("expected SpriteCollision() == true")
	}
	if !s.InVBlank() {
		t.Fatalf("expected InVBlank() == true after RenderFrame")
	}
	if s.Scanline() != MaxScanlines {
		t.Fatalf("Scanline() = %d, want %d", s.Scanline(), MaxScanlines)
	}

	// Slot 64 must panic in H32 mode.
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic for slot 64 in H32 mode")
			}
		}()
		s.SetSprite(64, 0, 0, 1, 1, 1, 0, false, false, true)
	}()

	// Interlace Mode 2 in H40: 8x16 tile 1 spans VRAM bytes 64..127 (32-byte slots 2..3).
	s.SetVRAMLayout(0xC000, 0xE000, 0xD000, 0xF000, 0xFC00)
	s.SetDisplayMode(false, true)
	s.SetExtendedVBlank(0)
	s.ClearSprites()
	s.LoadTile(2, solidTileBytes(1))
	s.LoadTile(3, solidTileBytes(1))
	s.SetSprite(0, 32, 40, 1, 1, 1, 0, false, false, true)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	if !vdp.Interlace2 || len(vdp.FrameRGBAInterlaced) != 320*448*4 {
		t.Fatalf("expected Interlace2 320x448 framebuffer")
	}
	if r, g, b := readVRAMPixel(vdp, 32, 20); r != 255 || g != 0 || b != 0 {
		t.Fatalf("Interlace2 sprite pixel got (%d,%d,%d), want (255,0,0)", r, g, b)
	}
}

func TestScreenSpriteMaskAndZSortAndFlickerRotation(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.resetAll()
	defer s.resetAll()

	s.SetPaletteColor(0, 1, 7, 0, 0) // Red
	s.SetPaletteColor(0, 2, 0, 7, 0) // Green
	s.SetPaletteColor(0, 3, 0, 0, 7) // Blue
	s.LoadTile(1, solidTileBytes(1))
	s.LoadTile(2, solidTileBytes(2))
	s.LoadTile(3, solidTileBytes(3))

	// 1. Hardware sprite mask (X = 0) hides lower-priority sprites on overlapping scanlines
	// once at least one non-zero-X sprite has appeared on that scanline.
	s.SetSprite(0, 16, 32, 1, 1, 1, 0, false, false, true) // visible Red at (16, 32)
	s.SetSpriteMask(1, 32, 1)
	s.SetSprite(2, 40, 32, 2, 1, 1, 0, false, false, true) // masked at (40, 32)!
	s.SetSprite(3, 16, 48, 3, 1, 1, 0, false, false, true) // below mask, visible Blue!
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	if r, g, b := readVRAMPixel(vdp, 16, 32); r != 255 || g != 0 || b != 0 {
		t.Fatalf("before-mask sprite got (%d,%d,%d), want Red", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 40, 32); r != 0 || g != 0 || b != 0 {
		t.Fatalf("masked sprite pixel got (%d,%d,%d), want backdrop (0,0,0)", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 16, 48); r != 0 || g != 0 || b != 255 {
		t.Fatalf("below-mask sprite got (%d,%d,%d), want Blue", r, g, b)
	}

	// 2. Z-sorting: slot 2 has highest Z=50 (Green), slot 5 has Z=20 (Blue), slot 1 has Z=10 (Red).
	// Slot 0 is inactive initially; winning head (slot 2, Green) swaps into slot 0.
	s.ClearSprites()
	s.SetSpritePrioritySort(true)
	s.SetSprite(1, 40, 40, 1, 1, 1, 0, false, false, true)
	s.SetSpriteZ(1, 10)
	s.SetSprite(2, 40, 40, 2, 1, 1, 0, false, false, true)
	s.SetSpriteZ(2, 50)
	s.SetSprite(5, 40, 40, 3, 1, 1, 0, false, false, true)
	s.SetSpriteZ(5, 20)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	if r, g, b := readVRAMPixel(vdp, 40, 40); r != 0 || g != 255 || b != 0 {
		t.Fatalf("Z-sorted top sprite got (%d,%d,%d), want Green (Z=50)", r, g, b)
	}

	// 3. 60 Hz flicker rotation across 3 overlapping sprites at (80, 80).
	// On each frame, a different sprite becomes head (slot 0) and wins on screen.
	s.ClearSprites()
	s.SetSpritePrioritySort(false)
	s.SetSpriteFlickerRotation(true)

	submitThree := func() {
		s.ClearSprites()
		s.SetSprite(0, 80, 80, 1, 1, 1, 0, false, false, true) // Red
		s.SetSprite(1, 80, 80, 2, 1, 1, 0, false, false, true) // Green
		s.SetSprite(2, 80, 80, 3, 1, 1, 0, false, false, true) // Blue
	}

	wantColors := [3][3]uint8{
		{255, 0, 0},
		{0, 255, 0},
		{0, 0, 255},
	}
	for frame := 0; frame < 3; frame++ {
		s.beginFrame()
		submitThree()
		s.Commit()
		flushScreen(&s)
		vdp.RenderFrame()
		r, g, b := readVRAMPixel(vdp, 80, 80)
		w := wantColors[frame]
		if r != w[0] || g != w[1] || b != w[2] {
			t.Fatalf("flicker frame %d pixel got (%d,%d,%d), want (%d,%d,%d)", frame, r, g, b, w[0], w[1], w[2])
		}
	}

	// Also verify rotation continues cleanly without re-submitting sprites every frame.
	s.SetSpriteFlickerRotation(false)
	s.SetSpriteFlickerRotation(true)
	submitThree()
	for frame := 0; frame < 3; frame++ {
		s.beginFrame()
		s.Commit()
		flushScreen(&s)
		vdp.RenderFrame()
		r, g, b := readVRAMPixel(vdp, 80, 80)
		w := wantColors[frame]
		if r != w[0] || g != w[1] || b != w[2] {
			t.Fatalf("static-sprites flicker frame %d pixel got (%d,%d,%d), want (%d,%d,%d)", frame, r, g, b, w[0], w[1], w[2])
		}
	}
}

func TestMegaDriveCompileWaveBVDPAndDMAFlushes(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	modDir := t.TempDir()
	goMod := "module wavebvdpcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + wd + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
)

const testTileStr = "\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11"

type G struct {
	inited   bool
	lines    [chibiten.MaxScanlines]int16
	cols     [chibiten.MaxScrollColumns]int16
	sched    chibiten.DMAScheduler
	tileBuf  [32]byte
	inVBlank bool
	scanline uint16
	hit      bool
	ovf      bool
}

func (g *G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }

func (g *G) Update() error {
	if !g.inited {
		g.inited = true
		g.lines[0] = -4
		g.cols[0] = 2
		g.sched.Init(0)
	}
	return nil
}

func (g *G) Draw(s *chibiten.Screen) {
	s.SetDisplayEnabled(false)
	s.SetVRAMLayout(0x8000, 0xA000, 0xC000, 0xD000, 0xD400)
	s.SetPlaneSize(chibiten.PlaneSize64x64)
	s.SetDisplayMode(false, false)
	s.SetExtendedVBlank(16)
	for i := uint8(0); i < 16; i++ {
		s.SetPaletteColor(0, i, 7, 3, 1)
	}
	s.LoadTilesBulk(1, testTileStr)
	s.CopyTilesVRAM(1, 2, 1)
	s.CopyVRAMToVRAM(0x0020, 0x0060, 32)
	g.sched.EnqueueTiles(1, g.tileBuf[:], 4, true)
	_, _ = g.sched.DrainToScreen(s)
	s.SetTile(chibiten.PlaneA, 0, 40, 2, 0, false, false, false)
	s.SetHScrollLines(chibiten.PlaneA, g.lines)
	s.SetVScrollColumns(chibiten.PlaneB, g.cols)
	s.SetSpritePrioritySort(true)
	s.SetSpriteFlickerRotation(true)
	s.SetSprite(0, 16, 16, 1, 1, 1, 0, false, false, true)
	s.SetSpriteZ(0, 10)
	s.SetSpriteMask(1, 40, 1)
	s.Commit()
	s.SetDisplayEnabled(true)
	g.inVBlank = s.InVBlank()
	g.hit = s.SpriteCollision()
	g.ovf = s.SpriteOverflow()
	g.scanline = s.Scanline()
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

	if _, err := checker.LoadAndCheck(checker.Config{Dir: modDir}, "."); err != nil {
		t.Fatalf("Strict Hardware Go checker failed:\n%v", err)
	}
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "WAVE B VDP CHECK",
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build failed:\n%v", err)
	}
	if len(res.ROM) < 65536 {
		t.Fatalf("unexpected short ROM len %d", len(res.ROM))
	}
}

func TestScreenSATCursorAndAddSprite(t *testing.T) {
	var s Screen
	s.resetAll()
	if s.SpriteCount() != 0 {
		t.Fatalf("initial SpriteCount = %d, want 0", s.SpriteCount())
	}
	if !s.AddSprite(10, 20, 1, 2, 2, 0, false, false, true) {
		t.Fatal("first AddSprite failed")
	}
	if !s.AddSpriteCell(20, 30, 2, 1, MakeTileCell(2, 1, true, false, true)) {
		t.Fatal("AddSpriteCell failed")
	}
	if !s.AddSpriteRaw(30, 40, 0, 2) {
		t.Fatal("AddSpriteRaw failed")
	}
	if !s.AddSpriteMask(60, 1) {
		t.Fatal("AddSpriteMask failed")
	}
	if s.SpriteCount() != 4 {
		t.Fatalf("SpriteCount = %d, want 4", s.SpriteCount())
	}
	// Fill up to H40 cap (80) and verify graceful false on overflow.
	s.SetSpriteCursor(79)
	if !s.AddSprite(0, 0, 1, 1, 1, 0, false, false, false) {
		t.Fatal("slot 79 AddSprite should succeed")
	}
	if s.AddSprite(0, 0, 1, 1, 1, 0, false, false, false) {
		t.Fatal("slot 80 AddSprite should return false at H40 cap")
	}
	// H32 cap is 64.
	s.ClearSprites()
	if s.SpriteCount() != 0 {
		t.Fatalf("after ClearSprites SpriteCount = %d, want 0", s.SpriteCount())
	}
	s.ConfigureMode(Mode256x224, PlaneSize64x32)
	s.SetSpriteCursor(64)
	if s.AddSprite(0, 0, 1, 1, 1, 0, false, false, false) {
		t.Fatal("slot 64 AddSprite should return false at H32 cap")
	}
}

func TestTileCellAndSpriteCellRenderParity(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.resetAll()
	s.SetPaletteEntry(0, 1, RGB(255, 0, 0))
	s.SetPaletteEntry(1, 2, RGB(0, 255, 0))
	s.LoadTile(1, solidTileBytes(1))
	for tid := uint16(2); tid <= 5; tid++ {
		s.LoadTile(tid, solidTileBytes(2))
	}

	planeCell := s.MakeCell(1, 0, false, false, false)
	spriteCell := s.MakeCell(2, 1, false, false, true)
	s.SetTileCell(PlaneA, 2, 1, planeCell)
	s.SetSpriteCell(0, 40, 24, 2, 2, spriteCell)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	if r, g, b := readVRAMPixel(vdp, 16, 8); r != 255 || g != 0 || b != 0 {
		t.Fatalf("SetTileCell pixel got (%d,%d,%d), want (255,0,0)", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 40, 24); r != 0 || g != 255 || b != 0 {
		t.Fatalf("SetSpriteCell 2x2 top-left pixel got (%d,%d,%d), want (0,255,0)", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 48, 32); r != 0 || g != 255 || b != 0 {
		t.Fatalf("SetSpriteCell 2x2 bottom-right pixel got (%d,%d,%d), want (0,255,0)", r, g, b)
	}
}

func TestScreenSATFastPathLazyClearAndSparseEdgeCases(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.resetAll()
	defer s.resetAll()

	s.SetPaletteColor(0, 1, 7, 0, 0) // Red
	s.SetPaletteColor(0, 2, 0, 7, 0) // Green
	s.SetPaletteColor(0, 3, 0, 0, 7) // Blue
	s.LoadTile(1, solidTileBytes(1))
	s.LoadTile(2, solidTileBytes(2))
	s.LoadTile(3, solidTileBytes(3))

	// Frame 1: 70 sequential sprites via AddSprite + AddSpriteRaw (dense O(1) fast path).
	for i := uint8(0); i < 35; i++ {
		if !s.AddSprite(int16(i)*8, 8, 1, 1, 1, 0, false, false, true) {
			t.Fatalf("AddSprite %d failed", i)
		}
		if !s.AddSpriteRaw(int16(i)*8, 24, 0, s.PackCell(2, 0, false, false, true)) {
			t.Fatalf("AddSpriteRaw %d failed", i)
		}
	}
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()
	if r, g, b := readVRAMPixel(vdp, 0, 8); r != 255 || g != 0 || b != 0 {
		t.Fatalf("Frame 1 sprite 0 got (%d,%d,%d), want Red", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 0, 24); r != 0 || g != 255 || b != 0 {
		t.Fatalf("Frame 1 sprite 1 got (%d,%d,%d), want Green", r, g, b)
	}

	// Frame 2: O(1) lazy ClearSprites followed by only 2 sequential sprites.
	// Previous slots 2..69 must NOT appear on screen.
	s.ClearSprites()
	s.AddSprite(16, 40, 3, 1, 1, 0, false, false, true)
	s.AddSpriteRaw(32, 40, 0, s.PackCell(1, 0, false, false, true))
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()
	if r, g, b := readVRAMPixel(vdp, 0, 8); r != 0 || g != 0 || b != 0 {
		t.Fatalf("Frame 2 stale sprite leaked at (0,8): (%d,%d,%d)", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 16, 40); r != 0 || g != 0 || b != 255 {
		t.Fatalf("Frame 2 sprite 0 got (%d,%d,%d), want Blue", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 32, 40); r != 255 || g != 0 || b != 0 {
		t.Fatalf("Frame 2 sprite 1 got (%d,%d,%d), want Red", r, g, b)
	}

	// Frame 3: Extend WITHOUT ClearSprites (slot 1 was terminated in Frame 2 -> must relink to slot 2!).
	s.AddSprite(48, 40, 2, 1, 1, 0, false, false, true)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()
	if r, g, b := readVRAMPixel(vdp, 48, 40); r != 0 || g != 255 || b != 0 {
		t.Fatalf("Frame 3 extended sprite 2 got (%d,%d,%d), want Green", r, g, b)
	}

	// Frame 4: ClearSprites -> empty frame (0 sprites) -> preserves unclean-tail marker cleanly.
	s.ClearSprites()
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()
	if r, g, b := readVRAMPixel(vdp, 16, 40); r != 0 || g != 0 || b != 0 {
		t.Fatalf("Frame 4 empty frame leaked sprite at (16,40): (%d,%d,%d)", r, g, b)
	}

	// Frame 5: Sparse SetSprite(5) after empty frame must scrub stale tail 0..79 and render ONLY slot 5.
	s.SetSprite(5, 64, 56, 2, 1, 1, 0, false, false, true)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()
	if r, g, b := readVRAMPixel(vdp, 0, 8); r != 0 || g != 0 || b != 0 {
		t.Fatalf("Frame 5 sparse write leaked stale sprite at (0,8): (%d,%d,%d)", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 64, 56); r != 0 || g != 255 || b != 0 {
		t.Fatalf("Frame 5 sparse slot 5 got (%d,%d,%d), want Green", r, g, b)
	}

	// Frame 6: Overwrite slot 0 and add slot 7 without ClearSprites -> 0 -> 5 -> 7 -> 0.
	s.SetSprite(0, 80, 56, 1, 1, 1, 0, false, false, true)
	s.SetSprite(7, 96, 56, 3, 1, 1, 0, false, false, true)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()
	if r, g, b := readVRAMPixel(vdp, 80, 56); r != 255 || g != 0 || b != 0 {
		t.Fatalf("Frame 6 slot 0 got (%d,%d,%d), want Red", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 64, 56); r != 0 || g != 255 || b != 0 {
		t.Fatalf("Frame 6 slot 5 got (%d,%d,%d), want Green", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 96, 56); r != 0 || g != 0 || b != 255 {
		t.Fatalf("Frame 6 slot 7 got (%d,%d,%d), want Blue", r, g, b)
	}

	// Frame 7: Gap created via SetSpriteCursor after ClearSprites.
	s.ClearSprites()
	s.AddSprite(8, 72, 1, 1, 1, 0, false, false, true)
	s.SetSpriteCursor(6)
	s.AddSprite(24, 72, 3, 1, 1, 0, false, false, true)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()
	if r, g, b := readVRAMPixel(vdp, 8, 72); r != 255 || g != 0 || b != 0 {
		t.Fatalf("Frame 7 slot 0 got (%d,%d,%d), want Red", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 24, 72); r != 0 || g != 0 || b != 255 {
		t.Fatalf("Frame 7 cursor-jumped slot 6 got (%d,%d,%d), want Blue", r, g, b)
	}
	if r, g, b := readVRAMPixel(vdp, 64, 56); r != 0 || g != 0 || b != 0 {
		t.Fatalf("Frame 7 stale slot 5 leaked at (64,56): (%d,%d,%d)", r, g, b)
	}
}

func TestEngineHotPath68KCodegen(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	modDir := t.TempDir()
	goMod := "module hotpath68k\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + wd + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import "github.com/danicat/chibiten"

type G struct {
	pFrom [48]byte
	pTo   [48]byte
	pTmp  [48]byte
	tick  uint8
	cell  chibiten.TileCell
	flag  bool
}

func (g *G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }

func (g *G) Update() error {
	g.tick++
	g.flag = (g.tick & 1) != 0
	return nil
}

func (g *G) Draw(s *chibiten.Screen) {
	s.ClearSprites()
	for i := uint8(0); i < 8; i++ {
		_ = s.AddSprite(int16(i)*16, int16(g.tick), uint16(i)+1, 2, 2, i&3, g.flag, false, true)
		_ = s.AddSpriteRaw(int16(i)*16+8, int16(g.tick)+8, 0x05, uint16(i)+1)
	}
	_ = s.AddSpriteRaw(4, 4, 0x00, 1)
	if g.tick == 200 {
		s.SetSprite(4, 10, 10, 1, 1, 1, 0, false, false, false)
	}
	s.SetTile(chibiten.PlaneA, g.tick&31, g.tick&15, 1, 0, g.flag, false, true)
	s.SetTile(chibiten.PlaneWindow, g.tick&31, 0, 2, 1, false, false, true)
	s.SetTileCell(chibiten.PlaneB, g.tick&31, g.tick&15, g.cell)
	s.SetTileCell(chibiten.PlaneA, (g.tick+1)&31, g.tick&15, g.cell)
	chibiten.LerpPaletteRGB333(&g.pTmp, &g.pFrom, &g.pTo, g.tick)
	s.FadePaletteRGB333(0, &g.pFrom, &g.pTo, g.tick)
	s.LoadPaletteRGB333(1, &g.pTmp)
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
		t.Fatalf("compiler.Build(MegaDrive) failed: %v", err)
	}
	if res.CompiledUnit == nil || res.Program == nil || len(res.Program.Units) == 0 {
		t.Fatalf("expected non-nil CompiledUnit and IR Program")
	}

	// Verify rgb3LerpLUT stays strictly in ROM .rodata (zero WRAM / .data / .bss).
	lutSym, ok := res.CompiledUnit.Symbols["github.com/danicat/chibiten.rgb3LerpLUT"]
	if !ok {
		t.Fatalf("expected rgb3LerpLUT symbol in compiled unit")
	}
	if lutSym.Section != m68k.SecRodata {
		t.Fatalf("rgb3LerpLUT placed in %s, want .rodata (zero WRAM)", lutSym.Section)
	}
	if len(res.CompiledUnit.Data) != 0 {
		t.Fatalf("unexpected non-empty .data section (%d bytes); read-only tables must stay in .rodata", len(res.CompiledUnit.Data))
	}

	// Verify hot IR functions contain zero OpMul (MULU/MULS) and zero planeDims calls.
	noMulFuncs := map[string]bool{
		"github.com/danicat/chibiten.(*chibiten.Screen).SetTile":           true,
		"github.com/danicat/chibiten.(*chibiten.Screen).SetTileCell":       true,
		"github.com/danicat/chibiten.(*chibiten.Screen).FadePaletteRGB333": true,
		"github.com/danicat/chibiten.LerpPaletteRGB333":                    true,
		"github.com/danicat/chibiten.(*chibiten.Screen).LoadPaletteRGB333": true,
		"github.com/danicat/chibiten.flushCellRangeMD":                     true,
	}
	seenFuncs := make(map[string]bool)
	for _, fn := range res.Program.Units[0].Funcs {
		if !noMulFuncs[fn.Name] {
			continue
		}
		seenFuncs[fn.Name] = true
		for _, blk := range fn.Blocks {
			for _, ins := range blk.Instrs {
				if ins.Op == ir.OpMul {
					t.Errorf("%s unexpectedly contains OpMul (MULU/MULS)", fn.Name)
				}
				if ins.Op == ir.OpCall && ins.AuxSymbol == "github.com/danicat/chibiten.(*chibiten.Screen).planeDims" {
					t.Errorf("%s unexpectedly calls planeDims", fn.Name)
				}
			}
		}
	}
	for name := range noMulFuncs {
		if !seenFuncs[name] {
			t.Errorf("expected compiled hot function %s to be present in IR", name)
		}
	}

	if dumpPath := os.Getenv("CHIBITEN_DUMP_68K"); dumpPath != "" {
		syms := make(map[string]uint32)
		for name, def := range res.CompiledUnit.Symbols {
			if def.Section == m68k.SecCode {
				syms[name] = def.Offset
			}
		}
		relocs := make(map[string]string)
		for _, r := range res.CompiledUnit.Relocs {
			if r.Section == m68k.SecCode {
				relocs[strconv.FormatUint(uint64(r.Offset), 10)] = r.Target
			}
		}
		payload := struct {
			CodeHex string            `json:"code_hex"`
			Symbols map[string]uint32 `json:"symbols"`
			Relocs  map[string]string `json:"relocs"`
			Rodata  int               `json:"rodata_bytes"`
			BSS     uint32            `json:"bss_bytes"`
		}{
			CodeHex: hex.EncodeToString(res.CompiledUnit.Code),
			Symbols: syms,
			Relocs:  relocs,
			Rodata:  len(res.CompiledUnit.Rodata),
			BSS:     res.CompiledUnit.BSSSize,
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dumpPath, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
