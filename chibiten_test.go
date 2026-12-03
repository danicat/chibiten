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

	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/engine"
	"github.com/danicat/chibiten/internal/hal/md"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

func TestScreenCommitAndLargeTileOverflowToVDP(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.SetPaletteColor(0, 1, 7, 3, 1)
	s.SetBackdrop(0, 0)

	var tile [32]byte
	for i := range tile {
		tile[i] = 0x11
	}
	for tid := uint16(1); tid <= 80; tid++ {
		s.LoadTile(tid, tile)
	}
	s.SetTile(PlaneA, 1, 1, 80, 0, false, false, false)
	s.SetSprite(5, 32, 40, 80, 1, 1, 0, false, false, true)

	vdp.RenderFrame()
	if vdp.FrameRGBA[(8*320+8)*4] != 0 {
		t.Fatalf("VDP mutated before Commit()")
	}

	s.Commit()
	if !s.committed {
		t.Fatalf("expected s.committed == true after Commit()")
	}
	vdp.RenderFrame()
	if vdp.FrameRGBA[(8*320+8)*4] != 0 {
		t.Fatalf("VDP mutated on active-display Commit() before VBlank flush")
	}

	flushScreen(&s)
	vdp.RenderFrame()

	offPlane := (8*320 + 8) * 4
	if vdp.FrameRGBA[offPlane] != 255 || vdp.FrameRGBA[offPlane+1] != 109 || vdp.FrameRGBA[offPlane+2] != 36 {
		t.Fatalf("Plane A pixel got (%d,%d,%d), want (255,109,36)",
			vdp.FrameRGBA[offPlane], vdp.FrameRGBA[offPlane+1], vdp.FrameRGBA[offPlane+2])
	}
	offSprite := (40*320 + 32) * 4
	if vdp.FrameRGBA[offSprite] != 255 || vdp.FrameRGBA[offSprite+1] != 109 || vdp.FrameRGBA[offSprite+2] != 36 {
		t.Fatalf("Sprite pixel got (%d,%d,%d), want (255,109,36)",
			vdp.FrameRGBA[offSprite], vdp.FrameRGBA[offSprite+1], vdp.FrameRGBA[offSprite+2])
	}
}

func TestTier1PublicConstantsMatchHAL(t *testing.T) {
	// Verify Tier-1 public constants stay aligned with MD HAL backing constants.
	if PaletteColors != md.CRAMColors || MaxScanlines != md.ScreenHeight || MaxScrollColumns != md.VScrollColumns {
		t.Fatalf("Tier-1 constant mismatch: PaletteColors=%d MaxScanlines=%d MaxScrollColumns=%d",
			PaletteColors, MaxScanlines, MaxScrollColumns)
	}
	if HScrollFull != md.HScrollPlane || HScrollCell != md.HScrollCell || HScrollLine != md.HScrollLine ||
		VScrollFull != md.VScrollPlane || VScroll2Tile != md.VScroll2Tile ||
		FadeNone != md.FadeNone || FadeInProgress != md.FadeInProgress || FadeLastFrame != md.FadeLastFrame {
		t.Fatalf("Tier-1 scroll/fade constant mismatch")
	}
}

type mockHeadlessGame struct {
	x           int16
	inited      bool
	soundPlayed bool
}

func (g *mockHeadlessGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return ScreenWidth, ScreenHeight
}

func (g *mockHeadlessGame) Update() error {
	if (input.PadState(0) & input.BtnRight) != 0 {
		g.x += 2
	}
	if input.JustPressed(0, input.BtnA) {
		audio.SetPSGTone(0, 180, 12)
		g.soundPlayed = true
	}
	return nil
}

func (g *mockHeadlessGame) Draw(screen *Screen) {
	if !g.inited {
		screen.SetPaletteColor(0, 1, 7, 7, 7)
		var tile [32]byte
		for i := range tile {
			tile[i] = 0x11
		}
		screen.LoadTile(1, tile)
		g.inited = true
	}
	screen.SetSprite(0, g.x, 20, 1, 1, 1, 0, false, false, true)
	screen.SetScroll(PlaneA, g.x, 0)
}

func TestHeadlessHostStep(t *testing.T) {
	g := &mockHeadlessGame{}
	host := NewHeadlessHost(g)

	if err := host.Step(input.BtnRight|input.BtnA, 0); err != nil {
		t.Fatalf("Step 1 failed: %v", err)
	}
	if err := host.Step(input.BtnRight, 0); err != nil {
		t.Fatalf("Step 2 failed: %v", err)
	}
	if g.x != 4 || !g.soundPlayed {
		t.Fatalf("unexpected game state x=%d soundPlayed=%v", g.x, g.soundPlayed)
	}
	off := (20*320 + 4) * 4
	if host.VDP.FrameRGBA[off] != 255 || host.VDP.FrameRGBA[off+1] != 255 || host.VDP.FrameRGBA[off+2] != 255 {
		t.Fatalf("headless VDP sprite pixel got (%d,%d,%d), want (255,255,255)",
			host.VDP.FrameRGBA[off], host.VDP.FrameRGBA[off+1], host.VDP.FrameRGBA[off+2])
	}
	periods, atten, _ := host.PSG.State()
	if periods[0] != 180 || atten[0] != 3 {
		t.Fatalf("unexpected PSG state period=%d atten=%d", periods[0], atten[0])
	}
}

func TestScreenHScrollStripsAndClearPreservesSetScroll(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var tile1, tile2, tile3, tile4 [32]byte
	for i := 0; i < 32; i++ {
		tile1[i] = 0x11
		tile2[i] = 0x22
		tile3[i] = 0x33
		tile4[i] = 0x44
	}

	var s Screen
	s.SetPaletteColor(0, 1, 7, 0, 0)
	s.SetPaletteColor(0, 2, 0, 7, 0)
	s.SetPaletteColor(0, 3, 0, 0, 7)
	s.SetPaletteColor(0, 4, 7, 7, 0)
	s.LoadTile(1, tile1)
	s.LoadTile(2, tile2)
	s.LoadTile(3, tile3)
	s.LoadTile(4, tile4)

	s.SetTile(PlaneB, 0, 0, 1, 0, false, false, false)
	s.SetTile(PlaneB, 1, 0, 2, 0, false, false, false)
	s.SetTile(PlaneB, 0, 1, 1, 0, false, false, false)
	s.SetTile(PlaneB, 2, 1, 3, 0, false, false, false)
	s.SetTile(PlaneB, 0, 27, 1, 0, false, false, false)
	s.SetTile(PlaneB, 3, 27, 4, 0, false, false, false)
	s.SetTile(PlaneA, 1, 3, 2, 0, false, false, false)

	var stripsB [28]int16
	stripsB[0] = -8
	stripsB[1] = -16
	stripsB[27] = -24

	s.SetScroll(PlaneA, -8, 0)
	s.SetScroll(PlaneB, -8, 0)
	s.SetHScrollStrips(PlaneB, stripsB)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	if vdp.HScrollMode != ebitenhost.HScrollCell {
		t.Fatalf("expected HScrollCell mode, got %v", vdp.HScrollMode)
	}
	checkPixel := func(x, y int, wr, wg, wb uint8, label string) {
		t.Helper()
		off := (y*ebitenhost.ScreenWidth + x) * 4
		r, g, b := vdp.FrameRGBA[off], vdp.FrameRGBA[off+1], vdp.FrameRGBA[off+2]
		if r != wr || g != wg || b != wb {
			t.Fatalf("%s pixel (%d,%d) got (%d,%d,%d), want (%d,%d,%d)", label, x, y, r, g, b, wr, wg, wb)
		}
	}
	checkPixel(0, 0, 0, 255, 0, "row 0 Plane B")
	checkPixel(0, 8, 0, 0, 255, "row 1 Plane B")
	checkPixel(0, 24, 0, 255, 0, "row 3 Plane A uniform SetScroll")
	checkPixel(0, 216, 255, 255, 0, "row 27 Plane B")

	s.SetScroll(PlaneA, 0, 0)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()
	checkPixel(0, 24, 0, 0, 0, "row 3 Plane A after SetScroll(0,0)")
	checkPixel(0, 216, 255, 255, 0, "row 27 Plane B still stripped")

	s.ClearHScrollStrips(PlaneB)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()
	if vdp.HScrollMode != ebitenhost.HScrollFull {
		t.Fatalf("expected HScrollFull after ClearHScrollStrips, got %v", vdp.HScrollMode)
	}
	checkPixel(0, 0, 0, 255, 0, "row 0 Plane B preserved SetScroll(-8)")
	checkPixel(0, 8, 0, 0, 0, "row 1 Plane B full-screen -8")
	checkPixel(0, 216, 0, 0, 0, "row 27 Plane B full-screen -8")

	for _, fn := range []func(){
		func() { s.SetHScrollStrips(PlaneWindow, stripsB) },
		func() { s.ClearHScrollStrips(PlaneWindow) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic when calling HScroll strip method on PlaneWindow")
				}
			}()
			fn()
		}()
	}
}

type sramTestGame struct {
	writeOnA   bool
	commitSave bool
	magic      [8]byte
	roomID     uint16
	counter    uint16
	loaded     bool
	lastErr    error
}

func (g *sramTestGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return ScreenWidth, ScreenHeight
}

func (g *sramTestGame) Update() error {
	if (input.PadState(0) & input.BtnA) != 0 {
		var buf [12]byte
		copy(buf[0:8], "CHBSAVE!")
		buf[8] = byte(g.roomID >> 8)
		buf[9] = byte(g.roomID)
		buf[10] = byte(g.counter >> 8)
		buf[11] = byte(g.counter)
		if err := engine.WriteSRAM(16, buf[:]); err != nil {
			g.lastErr = err
			return err
		}
		if g.commitSave {
			if err := engine.CommitSRAM(); err != nil {
				g.lastErr = err
				return err
			}
		}
		g.writeOnA = true
		return nil
	}

	var buf [12]byte
	if err := engine.ReadSRAM(16, buf[:]); err != nil {
		g.lastErr = err
		return err
	}
	copy(g.magic[:], buf[0:8])
	if string(g.magic[:]) == "CHBSAVE!" {
		g.loaded = true
		g.roomID = (uint16(buf[8]) << 8) | uint16(buf[9])
		g.counter = (uint16(buf[10]) << 8) | uint16(buf[11])
	}
	return nil
}

func (g *sramTestGame) Draw(screen *Screen) {
	screen.Commit()
}

func TestSRAMBoundsAndHeadlessResetPersistence(t *testing.T) {
	if engine.SRAMSize() != md.SRAMSize {
		t.Fatalf("engine.SRAMSize() = %d, want %d", engine.SRAMSize(), md.SRAMSize)
	}
	var scratch [4]byte
	if err := engine.ReadSRAM(md.SRAMSize, scratch[:1]); err == nil {
		t.Fatalf("expected out-of-bounds Read error")
	}
	if err := engine.WriteSRAM(md.SRAMSize-1, scratch[:2]); err == nil {
		t.Fatalf("expected out-of-bounds Write error")
	}

	g1 := &sramTestGame{roomID: 3, counter: 420}
	h1 := NewHeadlessHost(g1)
	if err := h1.Step(input.BtnA, 0); err != nil {
		t.Fatalf("h1.Step failed: %v", err)
	}
	if !g1.writeOnA {
		t.Fatalf("expected g1 to write SRAM on BtnA")
	}

	snap := h1.SRAMBytes()
	if len(snap) != int(md.SRAMSize) {
		t.Fatalf("SRAMBytes len = %d, want %d", len(snap), md.SRAMSize)
	}

	gCold := &sramTestGame{}
	hCold := NewHeadlessHost(gCold)
	if err := hCold.Step(0, 0); err != nil {
		t.Fatalf("hCold.Step failed: %v", err)
	}
	if gCold.loaded {
		t.Fatalf("fresh HeadlessHost unexpectedly leaked prior SRAM state")
	}

	gReset := &sramTestGame{}
	hReset := NewHeadlessHost(gReset)
	hReset.LoadSRAMBytes(snap)
	if err := hReset.Step(0, 0); err != nil {
		t.Fatalf("hReset.Step failed: %v", err)
	}
	if !gReset.loaded || gReset.roomID != 3 || gReset.counter != 420 {
		t.Fatalf("SRAM across reset failed: loaded=%v room=%d counter=%d", gReset.loaded, gReset.roomID, gReset.counter)
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic for oversized LoadSRAMBytes")
			}
		}()
		hReset.LoadSRAMBytes(make([]byte, md.SRAMSize+1))
	}()
}

func TestSRAMFilePersistenceAndFailFast(t *testing.T) {
	dir := t.TempDir()
	sramPath := filepath.Join(dir, "saves", "lunaris.srm")

	g1 := &sramTestGame{roomID: 2, counter: 99, commitSave: true}
	h1, err := NewHeadlessHostWithSRAMFile(g1, sramPath)
	if err != nil {
		t.Fatalf("NewHeadlessHostWithSRAMFile create failed: %v", err)
	}
	if err := h1.Step(input.BtnA, 0); err != nil {
		t.Fatalf("h1.Step failed: %v", err)
	}

	info, err := os.Stat(sramPath)
	if err != nil {
		t.Fatalf("expected committed SRAM file on disk: %v", err)
	}
	if info.Size() != int64(md.SRAMSize) {
		t.Fatalf("SRAM file size = %d, want %d", info.Size(), md.SRAMSize)
	}

	g2 := &sramTestGame{}
	h2, err := NewHeadlessHostWithSRAMFile(g2, sramPath)
	if err != nil {
		t.Fatalf("NewHeadlessHostWithSRAMFile reload failed: %v", err)
	}
	if err := h2.Step(0, 0); err != nil {
		t.Fatalf("h2.Step failed: %v", err)
	}
	if !g2.loaded || g2.roomID != 2 || g2.counter != 99 {
		t.Fatalf("reloaded SRAM file mismatch: loaded=%v room=%d counter=%d", g2.loaded, g2.roomID, g2.counter)
	}

	if err := RunWithSRAMFile(g2, "   "); err == nil {
		t.Fatalf("expected RunWithSRAMFile to fail on empty path")
	}
	if _, err := NewHeadlessHostWithSRAMFile(g2, ""); err == nil {
		t.Fatalf("expected NewHeadlessHostWithSRAMFile to fail on empty path")
	}
	oversized := filepath.Join(dir, "bad.srm")
	if err := os.WriteFile(oversized, make([]byte, md.SRAMSize+1), 0o644); err != nil {
		t.Fatalf("write oversized SRAM test file: %v", err)
	}
	if _, err := NewHeadlessHostWithSRAMFile(g2, oversized); err == nil {
		t.Fatalf("expected NewHeadlessHostWithSRAMFile to fail on oversized SRAM file")
	}
}

func TestScreenVBlankGatingAndBulkDMAParity(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.SetDisplayEnabled(false)
	s.SetPaletteColor(0, 1, 7, 0, 0)
	s.SetPaletteColor(0, 2, 0, 7, 0)

	var t1, t2 [32]byte
	for i := 0; i < 32; i++ {
		t1[i] = 0x11
		t2[i] = 0x22
	}
	tileBytes := string(append(t1[:], t2[:]...))
	s.LoadTilesBulk(10, tileBytes)

	c1 := md.PackCell(10, 0, false, false, false)
	c2 := md.PackCell(11, 0, false, false, false)
	planeBytes := string([]byte{
		byte(c1 >> 8), byte(c1),
		byte(c2 >> 8), byte(c2),
	})
	s.LoadPlaneDMA(PlaneA, planeBytes)
	s.SetTile(PlaneA, 2, 0, 10, 0, false, false, false)

	s.Commit()
	if vdp.DisplayEnabled {
		t.Fatalf("expected VDPRenderer DisplayEnabled == false after blanked Commit")
	}
	vdp.RenderFrame()
	if r, g, b, _ := vdp.FrameRGBA[0], vdp.FrameRGBA[1], vdp.FrameRGBA[2], vdp.FrameRGBA[3]; r != 0 || g != 0 || b != 0 {
		t.Fatalf("expected blanked backdrop (0,0,0), got (%d,%d,%d)", r, g, b)
	}

	s.SetDisplayEnabled(true)
	s.Commit()
	if vdp.DisplayEnabled {
		t.Fatalf("expected DisplayEnabled to stay false until VBlank flush after unblank Commit")
	}
	flushScreen(&s)
	vdp.RenderFrame()

	checkPx := func(x, y int, wr, wg, wb uint8) {
		t.Helper()
		off := (y*ebitenhost.ScreenWidth + x) * 4
		r, g, b := vdp.FrameRGBA[off], vdp.FrameRGBA[off+1], vdp.FrameRGBA[off+2]
		if r != wr || g != wg || b != wb {
			t.Fatalf("pixel (%d,%d) got (%d,%d,%d), want (%d,%d,%d)", x, y, r, g, b, wr, wg, wb)
		}
	}
	checkPx(0, 0, 255, 0, 0)
	checkPx(8, 0, 0, 255, 0)
	checkPx(16, 0, 255, 0, 0)
}

func TestMegaDriveCompileNewDMAAudioAndVBlankAPIs(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := wd
	modDir, err := os.MkdirTemp(root, ".testpkg-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(modDir)
	})

	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
)

const testTileStr = "\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11"
const testPlaneStr = "\x00\x01\x00\x01"
const testAudioStr = "\x07\x00\x2C\xC0" +
	"\x11\x18\x5E\x0A\x02\x47\x00" +
	"\x01\x06\x5F\x08\x01\x28\x00" +
	"\x22\x1A\x5C\x0C\x02\x57\x00" +
	"\x01\x04\x5F\x06\x01\x18\x00" +
	"\x08\x00\x22\x84\x78" +
	"\x03\x00\x00\x7F\x04" +
	"\x02\x04" +
	"\x0A\x00\x80" +
	"\x09\x00" +
	"\x0B" +
	"\x01\x00\x00"

type G struct {
	inited bool
	strips [28]int16
}

func (g *G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }

func (g *G) Update() error {
	if !g.inited {
		g.inited = true
		audio.FMNoteOn(0, 4, 644, 0)
		_ = reg.StringDataAddr(testTileStr)
		md.DMAFillVRAM(0xC000, 0x00, 64)
		md.DMACopyCRAM(reg.StringDataAddr(testPlaneStr), 0, 2)
		var hs [md.ScreenCellRows][2]int16
		hs[0][0] = 4
		md.WriteHScrollCells(&hs)
	}
	audio.SetPSGTone(0, 200, 12)
	return nil
}

func (g *G) Draw(s *chibiten.Screen) {
	s.SetDisplayEnabled(false)
	s.LoadTilesBulk(1, testTileStr)
	s.LoadPlaneDMA(chibiten.PlaneA, testPlaneStr)
	s.Commit()
	s.SetDisplayEnabled(true)
	g.strips[0] = -2
	s.SetHScrollStrips(chibiten.PlaneB, g.strips)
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
		t.Fatalf("Strict Hardware Go checker failed on HAL/Engine APIs:\n%v", err)
	}
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "WAVE1 HAL CHECK",
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build failed on HAL/Engine APIs:\n%v", err)
	}
	if len(res.ROM) < 65536 {
		t.Fatalf("unexpected short ROM len %d", len(res.ROM))
	}
}

func TestScreenExtendedLayoutDMAQueueMapScrollHighlightAndFade(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	const (
		testPlaneWBase  uint16 = 0xB000
		testPlaneABase  uint16 = 0xC000
		testPlaneBBase  uint16 = 0xE000
		testSATBase     uint16 = 0xF800
		testHScrollBase uint16 = 0xFC00
	)

	var s Screen
	s.SetVRAMLayout(testPlaneABase, testPlaneBBase, testPlaneWBase, testSATBase, testHScrollBase)
	s.SetPaletteColor(0, 1, 6, 0, 0)
	s.SetPaletteColor(0, 2, 0, 6, 0)
	s.SetPaletteColor(0, 3, 0, 0, 6)

	var tiles [3 * 32]byte
	for i := 0; i < 32; i++ {
		tiles[i] = 0x11
		tiles[32+i] = 0x22
		tiles[64+i] = 0x33
	}

	s.QueueTileDMA(1700, string(tiles[:]), 32, 1)
	s.LoadRawTiles(1701, tiles[:], 1)
	s.QueueTileBytesDMA(1702, tiles[64:96])
	s.FlushDMA()

	s.SetWindow(false, 0, false, 1)
	s.MapFillRect(PlaneWindow, s.PackCell(1702, 0, false, false, true), 0, 0, 2, 1, 0)
	s.MapHLine(PlaneA, []uint16{
		s.PackCell(1701, 0, false, false, false),
		s.PackCell(1700, 0, false, false, false),
	}, 0, 2, 2)
	s.MapVLine(PlaneB, []uint16{
		s.PackCell(1701, 0, false, false, false),
		s.PackCell(1700, 0, false, false, true),
	}, 3, 4, 2)

	s.SetScrollMode(HScrollLine, VScroll2Tile)
	s.SetHScrollLine(PlaneA, 16, 0)
	s.SetHScrollLine(PlaneA, 17, -8)
	s.SetVScrollColumn(PlaneB, 1, 8)
	s.SetHighlightShadow(true)
	s.Commit()
	flushScreen(&s)
	vdp.RenderFrame()

	px := func(x, y int) (uint8, uint8, uint8) {
		off := (y*ebitenhost.ScreenWidth + x) * 4
		return vdp.FrameRGBA[off], vdp.FrameRGBA[off+1], vdp.FrameRGBA[off+2]
	}
	if r, g, b := px(0, 0); r != 0 || g != 0 || b != 219 {
		t.Fatalf("Window (0,0) got (%d,%d,%d), want (0,0,219)", r, g, b)
	}
	if r, g, b := px(0, 16); r != 109 || g != 0 || b != 0 {
		t.Fatalf("Line 16 Shadow Plane A got (%d,%d,%d), want (109,0,0)", r, g, b)
	}
	if r, g, b := px(0, 17); r != 0 || g != 109 || b != 0 {
		t.Fatalf("Line 17 per-line HScroll Shadow Plane A got (%d,%d,%d), want (0,109,0)", r, g, b)
	}
	if r, g, b := px(24, 32); r != 0 || g != 219 || b != 0 {
		t.Fatalf("Col 1 2-tile VScroll Normal Plane B got (%d,%d,%d), want (0,219,0)", r, g, b)
	}

	var srcPal, dstPal [PaletteColors]Color
	srcPal[1] = RGB3(0, 0, 0)
	dstPal[1] = RGB3(7, 3, 1)
	s.FadeStart(&srcPal, &dstPal, 1)
	for i := 0; i < 7; i++ {
		if st := s.FadeStep(); st != FadeInProgress {
			t.Fatalf("fade step %d status = %d, want FadeInProgress", i, st)
		}
	}
	if st := s.FadeStep(); st != FadeLastFrame {
		t.Fatalf("expected FadeLastFrame, got %d", st)
	}
	if st := s.FadeStep(); st != FadeNone {
		t.Fatalf("expected FadeNone, got %d", st)
	}
	if s.PaletteColor(0, 1) != dstPal[1] {
		t.Fatalf("Screen fade final PaletteColor(0,1) = 0x%04X, want 0x%04X", s.PaletteColor(0, 1).Raw(), dstPal[1].Raw())
	}
}

func TestMegaDriveCompileWave11VDPAndCompAPIs(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := wd
	modDir := t.TempDir()
	goMod := "module wave11vdpcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/compress"
)

const romTiles = "\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11\x11"

type G struct {
	inited   bool
	rawTiles [64]byte
	mapCells [4]uint16
	srcPal   [chibiten.PaletteColors]chibiten.Color
	dstPal   [chibiten.PaletteColors]chibiten.Color
}

func (g *G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }

func (g *G) Update() error {
	if !g.inited {
		g.inited = true
		compress.UFTCUnpackString("\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00", g.rawTiles[:], 0, 0)
		_ = compress.ZX0UnpackString("\x00\x41\xFF", g.rawTiles[:])
		g.dstPal[1] = chibiten.RGB3(7, 3, 1)
	}
	return nil
}

func (g *G) Draw(s *chibiten.Screen) {
	s.SetVRAMLayout(0xC000, 0xE000, 0xB000, 0xF800, 0xFC00)
	s.QueueTileDMA(1700, romTiles, 0, 1)
	s.QueueTileBytesDMA(1701, g.rawTiles[:32])
	s.LoadRawTiles(1702, g.rawTiles[:], 2)
	s.FlushDMA()

	cell := s.MakeCell(1700, 0, false, false, true)
	g.mapCells[0] = cell.Raw()
	s.SetTileCell(chibiten.PlaneA, 0, 1, cell)
	s.SetSpriteCell(0, 16, 16, 2, 2, cell)
	s.MapHLine(chibiten.PlaneA, g.mapCells[:1], 0, 0, 1)
	s.MapVLine(chibiten.PlaneB, g.mapCells[:1], 1, 0, 1)
	s.MapFillRect(chibiten.PlaneWindow, g.mapCells[0], 0, 0, 2, 2, 1)

	s.SetScrollMode(chibiten.HScrollLine, chibiten.VScroll2Tile)
	s.SetHScrollLine(chibiten.PlaneA, 0, -4)
	s.SetVScrollColumn(chibiten.PlaneB, 0, 4)
	s.SetHighlightShadow(true)
	s.FadeStart(&g.srcPal, &g.dstPal, 1)
	_ = s.FadeStep()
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
		t.Fatalf("Strict Hardware Go checker failed on VDP/compress APIs:\n%v", err)
	}
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "WAVE11 VDP COMP",
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build failed on VDP/compress APIs:\n%v", err)
	}
	if len(res.ROM) < 65536 {
		t.Fatalf("unexpected short ROM len %d", len(res.ROM))
	}
}

type hblankHeadlessGame struct {
	inited      bool
	mode        int
	applyHBlank bool
	seenLines   []uint8
}

func (g *hblankHeadlessGame) Layout(w, h int) (int, int) {
	return ScreenWidth, ScreenHeight
}

func (g *hblankHeadlessGame) Update() error {
	g.seenLines = g.seenLines[:0]
	return nil
}

func (g *hblankHeadlessGame) Draw(s *Screen) {
	if !g.inited {
		s.SetPaletteColor(0, 1, 7, 0, 0)
		s.SetPaletteColor(0, 2, 0, 7, 0)
		s.SetPaletteColor(1, 3, 0, 0, 7)
		s.SetBackdrop(0, 0)

		var tile1, tile2 [32]byte
		for i := 0; i < 32; i++ {
			tile1[i] = 0x11
			tile2[i] = 0x22
		}
		s.LoadTile(1, tile1)
		s.LoadTile(2, tile2)

		for row := uint8(0); row < md.ScreenCellRows; row++ {
			s.SetTile(PlaneA, 0, row, 1, 0, false, false, false)
			s.SetTile(PlaneA, 1, row, 2, 0, false, false, false)
		}
		g.inited = true
	}

	if g.applyHBlank {
		g.applyHBlank = false
		s.ClearHBlankEffects()
		switch g.mode {
		case 0:
			var splitPal [16]Color
			splitPal[1] = RGB3(0, 0, 7)
			splitPal[2] = RGB3(7, 7, 0)
			s.SetHBlankPaletteSplit(80, 0, splitPal)
			s.SetHBlankScrollSplit(120, -8, 0)
			s.SetHBlankBackdropSplit(160, 1, 3)
		case 1:
			s.SetHBlankCallback(50, func(line uint8, ctx *HBlankContext) {
				g.seenLines = append(g.seenLines, line)
				switch line {
				case 50:
					ctx.SetPaletteRaw(0, 1, RGB3(0, 7, 7).Raw())
				case 100:
					ctx.SetScroll(-8, 0)
				case 150:
					ctx.SetBackdrop(1, 3)
				}
			})
		}
	}

	s.Commit()
}

func TestScreenHBlankSplitsAndCallback(t *testing.T) {
	g := &hblankHeadlessGame{mode: 0, applyHBlank: true}
	host := NewHeadlessHost(g)

	checkPixel := func(frame, x, y int, wr, wg, wb uint8, label string) {
		t.Helper()
		off := (y*ebitenhost.ScreenWidth + x) * 4
		r, gotG, b := host.VDP.FrameRGBA[off], host.VDP.FrameRGBA[off+1], host.VDP.FrameRGBA[off+2]
		if r != wr || gotG != wg || b != wb {
			t.Fatalf("frame %d %s (%d,%d) got (%d,%d,%d), want (%d,%d,%d)",
				frame, label, x, y, r, gotG, b, wr, wg, wb)
		}
	}

	for f := 1; f <= 2; f++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step %d (splits) failed: %v", f, err)
		}
		checkPixel(f, 0, 0, 255, 0, 0, "top of frame base color")
		checkPixel(f, 0, 79, 255, 0, 0, "before palette split")
		checkPixel(f, 0, 80, 0, 0, 255, "at palette split")
		checkPixel(f, 0, 119, 0, 0, 255, "before scroll split")
		checkPixel(f, 0, 120, 255, 255, 0, "at scroll split")
		checkPixel(f, 16, 159, 0, 0, 0, "before backdrop split")
		checkPixel(f, 16, 160, 0, 0, 255, "at backdrop split")
		if host.VDP.CRAM[0][1] != RGB3(7, 0, 0).Raw() {
			t.Fatalf("frame %d base CRAM[0][1] not restored: 0x%04X", f, host.VDP.CRAM[0][1])
		}
		if host.VDP.BackdropPal != 0 || host.VDP.BackdropIdx != 0 {
			t.Fatalf("frame %d base backdrop not restored: (%d,%d)", f, host.VDP.BackdropPal, host.VDP.BackdropIdx)
		}
	}

	g.mode = 1
	g.applyHBlank = true
	for f := 3; f <= 4; f++ {
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step %d (callback) failed: %v", f, err)
		}
		if len(g.seenLines) != 4 || g.seenLines[0] != 50 || g.seenLines[1] != 100 || g.seenLines[2] != 150 || g.seenLines[3] != 200 {
			t.Fatalf("frame %d callback lines = %v, want [50 100 150 200]", f, g.seenLines)
		}
		checkPixel(f, 0, 0, 255, 0, 0, "callback top of frame")
		checkPixel(f, 0, 49, 255, 0, 0, "before callback line 50")
		checkPixel(f, 0, 50, 0, 255, 255, "at callback line 50 CRAM")
		checkPixel(f, 0, 99, 0, 255, 255, "before callback line 100")
		checkPixel(f, 0, 100, 0, 255, 0, "at callback line 100 scroll")
		checkPixel(f, 16, 149, 0, 0, 0, "before callback line 150")
		checkPixel(f, 16, 150, 0, 0, 255, "at callback line 150 backdrop")
	}

	g.mode = 2
	g.applyHBlank = true
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 5 (clear) failed: %v", err)
	}
	checkPixel(5, 0, 0, 255, 0, 0, "cleared line 0")
	checkPixel(5, 0, 80, 255, 0, 0, "cleared line 80")
	checkPixel(5, 0, 120, 255, 0, 0, "cleared line 120")
	checkPixel(5, 16, 160, 0, 0, 0, "cleared line 160 backdrop")
}

type mapCellOrderGame struct {
	phase  int
	inited bool
}

func (g *mapCellOrderGame) Update() error                     { return nil }
func (g *mapCellOrderGame) Layout(w, h int) (int, int)        { return ScreenWidth, ScreenHeight }
func (g *mapCellOrderGame) Draw(s *Screen) {
	if !g.inited {
		g.inited = true
		s.SetDisplayMode(false, false)
		s.SetVRAMLayout(0xC000, 0xE000, 0xB000, 0xF800, 0xFC00)
		s.SetPlaneSize(PlaneSize64x32)
		s.Commit()
		s.SetDisplayEnabled(true)
	}
	const fillCell = uint16(0x8004)
	switch g.phase {
	case 0:
		// SetTile BEFORE MapFillRect must be overwritten by FillRect.
		s.SetTile(PlaneWindow, 5, 2, 0x0042, 0, false, false, true)
		s.MapFillRect(PlaneWindow, fillCell, 2, 2, 10, 1, 0)
	case 1:
		// FillRect BEFORE SetTile must keep SetTile on top.
		s.MapFillRect(PlaneWindow, fillCell, 2, 3, 10, 1, 0)
		s.SetTile(PlaneWindow, 6, 3, 0x0043, 0, false, false, true)
	case 2:
		// Exceed cellQueue (512 entries) with SetTile calls before and after FillRects.
		for i := 0; i < 600; i++ {
			s.SetTile(PlaneWindow, uint8(i%32), 4, 0x0050, 0, false, false, true)
		}
		s.MapFillRect(PlaneWindow, fillCell, 0, 4, 32, 1, 0)
		s.SetTile(PlaneWindow, 7, 4, 0x0051, 0, false, false, true)
	}
}

func TestSetTileAndMapFillRectOrder(t *testing.T) {
	g := &mapCellOrderGame{phase: 0}
	h := NewHeadlessHost(g)

	readWinCell := func(x, y int) uint16 {
		off := 0xB000 + (y*64+x)*2
		return (uint16(h.VDP.VRAM[off]) << 8) | uint16(h.VDP.VRAM[off+1])
	}

	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if got := readWinCell(5, 2); got != 0x8004 {
		t.Fatalf("SetTile then FillRect: got 0x%04X, want 0x8004", got)
	}

	g.phase = 1
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if got := readWinCell(6, 3); got != 0x8043 {
		t.Fatalf("FillRect then SetTile: got 0x%04X, want 0x8043", got)
	}

	g.phase = 2
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if got := readWinCell(6, 4); got != 0x8004 {
		t.Fatalf("overflow SetTiles then FillRect: cell(6,4) = 0x%04X, want 0x8004", got)
	}
	if got := readWinCell(7, 4); got != 0x8051 {
		t.Fatalf("overflow FillRect then SetTile: cell(7,4) = 0x%04X, want 0x8051", got)
	}
}

type singlePassFrameGame struct {
	inited bool
	frames int
}

func (g *singlePassFrameGame) Layout(w, h int) (int, int) { return ScreenWidth, ScreenHeight }

func (g *singlePassFrameGame) Step(scr *Screen) error {
	if !g.inited {
		g.inited = true
		scr.SetDisplayMode(false, false)
		scr.SetVRAMLayout(0xC000, 0xE000, 0xB000, 0xF800, 0xFC00)
		scr.SetPlaneSize(PlaneSize64x32)
		scr.SetDisplayEnabled(true)
	}
	g.frames++
	scr.SetTile(PlaneWindow, 3, 2, 0x0042, 0, false, false, true)
	scr.MapFillRect(PlaneWindow, 0x8004, 1, 2, 4, 1, 0)
	scr.SetTile(PlaneWindow, 4, 2, 0x0055, 0, false, false, true)
	scr.Commit()
	return nil
}

func TestFrameGameHeadlessAndMultiPkg68KBuild(t *testing.T) {
	fg := &singlePassFrameGame{}
	h := NewHeadlessHostFrame(fg)
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if fg.frames != 1 {
		t.Fatalf("frames = %d, want 1", fg.frames)
	}
	cellAt := func(x, y int) uint16 {
		off := 0xB000 + (y*64+x)*2
		return (uint16(h.VDP.VRAM[off]) << 8) | uint16(h.VDP.VRAM[off+1])
	}
	if got := cellAt(3, 2); got != 0x8004 {
		t.Fatalf("FrameGame SetTile->FillRect got 0x%04X, want 0x8004", got)
	}
	if got := cellAt(4, 2); got != 0x8055 {
		t.Fatalf("FrameGame FillRect->SetTile got 0x%04X, want 0x8055", got)
	}

	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	modDir := t.TempDir()
	goMod := "module fgcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(modDir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	dataSrc := `package data

//chibiten:rodata
var Tiles = [4]uint16{1, 2, 3, 4}
`
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"fgcheck/data"
)

type game struct {
	tick uint16
}

var g game

func (g *game) Step(scr *chibiten.Screen) error {
	scr.SetTile(chibiten.PlaneA, 0, 0, data.Tiles[g.tick&3], 0, false, false, true)
	g.tick++
	scr.Commit()
	return nil
}

func (g *game) Layout(w, h int) (int, int) { return 320, 224 }

func main() {
	_ = chibiten.RunFrame(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "data", "tiles.go"), []byte(dataSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := checker.LoadAndCheck(checker.Config{Dir: modDir}, "."); err != nil {
		t.Fatalf("checker.LoadAndCheck FrameGame multi-pkg failed:\n%v", err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "FRAMEGAME MULTIPKG",
	}, "."); err != nil {
		t.Fatalf("compiler.Build Mega Drive FrameGame multi-pkg failed:\n%v", err)
	}
}

func TestFadeStepSWAREquivalence(t *testing.T) {
	refStep := func(cur, tgt uint16) uint16 {
		if cR, nR := cur&0x00E, tgt&0x00E; cR != nR {
			if cR < nR {
				cur += 0x002
			} else {
				cur -= 0x002
			}
		}
		if cG, nG := cur&0x0E0, tgt&0x0E0; cG != nG {
			if cG < nG {
				cur += 0x020
			} else {
				cur -= 0x020
			}
		}
		if cB, nB := cur&0xE00, tgt&0xE00; cB != nB {
			if cB < nB {
				cur += 0x200
			} else {
				cur -= 0x200
			}
		}
		return cur & 0x0EEE
	}

	var scr Screen
	var srcPal, dstPal [PaletteColors]Color
	var expected [PaletteColors]uint16

	// Cover all 8x8 channel level pairs across R, G, and B independently and in mixed directions,
	// including 0x000 -> 0xEEE fade-in and 0xEEE -> 0x000 fade-out.
	for i := 0; i < PaletteColors; i++ {
		srcLvl := uint8(i & 7)
		dstLvl := uint8((i >> 3) & 7)
		// Reverse G and B relative to R so every color entry mixes fade-in and fade-out channels.
		srcPal[i] = RGB3(srcLvl, dstLvl, 7-srcLvl)
		dstPal[i] = RGB3(dstLvl, srcLvl, 7-dstLvl)
		expected[i] = srcPal[i].Raw()
	}

	scr.FadeStart(&srcPal, &dstPal, 1)
	for step := 0; step < 7; step++ {
		gotStatus := scr.FadeStep()
		anyChanged := false
		for i := 0; i < PaletteColors; i++ {
			next := refStep(expected[i], dstPal[i].Raw())
			if next != expected[i] {
				expected[i] = next
				anyChanged = true
			}
		}
		wantStatus := FadeLastFrame
		if anyChanged {
			wantStatus = FadeInProgress
		}
		if gotStatus != wantStatus {
			t.Fatalf("mixed fade step %d status=%d, want %d", step, gotStatus, wantStatus)
		}
		for i := 0; i < PaletteColors; i++ {
			pal := i >> 4
			idx := i & 0x0F
			if got := scr.cram[pal][idx]; got != expected[i] {
				t.Fatalf("mixed fade step %d entry %d: got 0x%04X, want 0x%04X", step, i, got, expected[i])
			}
		}
	}
	if st := scr.FadeStep(); st != FadeLastFrame {
		t.Fatalf("expected FadeLastFrame after 7 steps, got %d", st)
	}
	if st := scr.FadeStep(); st != FadeNone {
		t.Fatalf("expected FadeNone when idle, got %d", st)
	}

	// Verify 0x000 -> 0xEEE fade-in followed by src == nil fade-out back to 0x000,
	// including pre-masking unaligned CRAM bits in src == nil mode.
	for i := 0; i < PaletteColors; i++ {
		srcPal[i] = 0x0000
		dstPal[i] = 0x0EEE
	}
	scr.FadeStart(&srcPal, &dstPal, 1)
	for step := 0; step < 7; step++ {
		if st := scr.FadeStep(); st != FadeInProgress {
			t.Fatalf("fade-in step %d status=%d, want FadeInProgress", step, st)
		}
	}
	if st := scr.FadeStep(); st != FadeLastFrame {
		t.Fatalf("fade-in expected FadeLastFrame, got %d", st)
	}
	for pal := 0; pal < 4; pal++ {
		for idx := 0; idx < 16; idx++ {
			if got := scr.cram[pal][idx]; got != 0x0EEE {
				t.Fatalf("fade-in end cram[%d][%d]=0x%04X, want 0x0EEE", pal, idx, got)
			}
			// Inject dirty LSB bits in nibble slots to verify src == nil masks them cleanly.
			scr.cram[pal][idx] = 0xFFFF
		}
	}
	for i := 0; i < PaletteColors; i++ {
		dstPal[i] = 0x0000
	}
	scr.FadeStart(nil, &dstPal, 1)
	for pal := 0; pal < 4; pal++ {
		for idx := 0; idx < 16; idx++ {
			if got := scr.cram[pal][idx]; got != 0x0EEE {
				t.Fatalf("src==nil mask cram[%d][%d]=0x%04X, want 0x0EEE", pal, idx, got)
			}
		}
	}
	for step := 0; step < 7; step++ {
		if st := scr.FadeStep(); st != FadeInProgress {
			t.Fatalf("fade-out step %d status=%d, want FadeInProgress", step, st)
		}
	}
	if st := scr.FadeStep(); st != FadeLastFrame {
		t.Fatalf("fade-out expected FadeLastFrame, got %d", st)
	}
	for pal := 0; pal < 4; pal++ {
		for idx := 0; idx < 16; idx++ {
			if got := scr.cram[pal][idx]; got != 0x0000 {
				t.Fatalf("fade-out end cram[%d][%d]=0x%04X, want 0x0000", pal, idx, got)
			}
		}
	}
}

func TestConfigureModeAllTransitions(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.resetAll()

	type combo struct {
		mode      DisplayMode
		planeSize uint8
		wantW     int
		wantH     int
		wantH32   bool
		wantInt2  bool
	}
	combos := []combo{
		{Mode320x224, PlaneSize64x32, 64, 32, false, false},
		{Mode320x224, PlaneSize64x64, 64, 64, false, false},
		{Mode256x224, PlaneSize64x32, 64, 32, true, false},
		{Mode256x224, PlaneSize64x64, 64, 64, true, false},
		{Mode320x448, PlaneSize64x32, 64, 32, false, true},
		{Mode256x448, PlaneSize128x32, 128, 32, true, true},
	}

	for _, from := range combos {
		for _, to := range combos {
			s.BeginBulkLoad()
			s.ConfigureMode(from.mode, from.planeSize)
			s.EndBulkLoad()
			flushScreen(&s)

			s.BeginBulkLoad()
			s.ConfigureMode(to.mode, to.planeSize)
			s.EndBulkLoad()
			flushScreen(&s)

			if vdp.PlaneWidth != to.wantW || vdp.PlaneHeight != to.wantH {
				t.Fatalf("transition (%d,%d)->(%d,%d): plane=%dx%d, want %dx%d",
					from.mode, from.planeSize, to.mode, to.planeSize, vdp.PlaneWidth, vdp.PlaneHeight, to.wantW, to.wantH)
			}
			if vdp.H32Mode != to.wantH32 || vdp.Interlace2 != to.wantInt2 {
				t.Fatalf("transition (%d,%d)->(%d,%d): mode=(%v,%v), want (%v,%v)",
					from.mode, from.planeSize, to.mode, to.planeSize, vdp.H32Mode, vdp.Interlace2, to.wantH32, to.wantInt2)
			}
		}
	}
}

func TestBulkLoadFillAndClear(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	// Pre-populate Plane A and tile 10 with non-zero bytes.
	vdp.FillVRAM(md.VRAMPlaneABase, 0x55, 4096)
	vdp.FillVRAM(10*32, 0x77, 64)

	var s Screen
	s.resetAll()
	s.BeginBulkLoad()
	s.ClearPlane(PlaneA)
	s.ClearTiles(10, 2)
	s.SetTile(PlaneA, 3, 2, 5, 1, false, false, true)
	s.EndBulkLoad()

	// ClearPlane must zero Plane A before SetTile writes (3,2).
	if got := vdp.VRAM[md.VRAMPlaneABase]; got != 0 {
		t.Fatalf("PlaneA[0] after ClearPlane = 0x%02X, want 0x00", got)
	}
	cellOff := md.VRAMPlaneABase + uint16((2*64+3)*2)
	gotCell := uint16(vdp.VRAM[cellOff])<<8 | uint16(vdp.VRAM[cellOff+1])
	wantCell := s.PackCell(5, 1, false, false, true)
	if gotCell != wantCell {
		t.Fatalf("PlaneA(3,2) = 0x%04X, want 0x%04X", gotCell, wantCell)
	}
	for i := uint16(0); i < 64; i++ {
		if vdp.VRAM[10*32+i] != 0 {
			t.Fatalf("ClearTiles(10,2) byte %d = 0x%02X, want 0", i, vdp.VRAM[10*32+i])
		}
	}
	if s.displayBlanked {
		t.Fatalf("EndBulkLoad must schedule display re-enable")
	}
	if s.blankedFlushed {
		t.Fatalf("EndBulkLoad must clear blankedFlushed for next VBlank sync")
	}
}

func TestWindowDockingHelpers(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	defer attachDesktopVDP(nil)

	var s Screen
	s.resetAll()

	s.DockWindowTop(4)
	flushScreen(&s)
	if vdp.WinRight || vdp.WinXCells != 0 || vdp.WinDown || vdp.WinYCells != 4 {
		t.Fatalf("DockWindowTop(4) got (%v,%d,%v,%d)", vdp.WinRight, vdp.WinXCells, vdp.WinDown, vdp.WinYCells)
	}

	s.DockWindowBottom(6)
	flushScreen(&s)
	if vdp.WinRight || vdp.WinXCells != 0 || !vdp.WinDown || vdp.WinYCells != 22 {
		t.Fatalf("DockWindowBottom(6) got (%v,%d,%v,%d)", vdp.WinRight, vdp.WinXCells, vdp.WinDown, vdp.WinYCells)
	}

	s.DockWindowLeft(8)
	flushScreen(&s)
	if vdp.WinRight || vdp.WinXCells != 4 || vdp.WinDown || vdp.WinYCells != 0 {
		t.Fatalf("DockWindowLeft(8) got (%v,%d,%v,%d)", vdp.WinRight, vdp.WinXCells, vdp.WinDown, vdp.WinYCells)
	}

	s.DockWindowRight(10)
	flushScreen(&s)
	if !vdp.WinRight || vdp.WinXCells != 15 || vdp.WinDown || vdp.WinYCells != 0 {
		t.Fatalf("DockWindowRight(10) in H40 got (%v,%d,%v,%d)", vdp.WinRight, vdp.WinXCells, vdp.WinDown, vdp.WinYCells)
	}

	// Switch to H32 (32 tile cols) and dock right 8 tile cols -> start col 24 -> xCells=12.
	s.ConfigureMode(Mode256x224, PlaneSize64x32)
	s.DockWindowRight(8)
	flushScreen(&s)
	if !vdp.WinRight || vdp.WinXCells != 12 {
		t.Fatalf("DockWindowRight(8) in H32 got (%v,%d), want (true,12)", vdp.WinRight, vdp.WinXCells)
	}

	s.HideWindow()
	flushScreen(&s)
	if vdp.WinRight || vdp.WinXCells != 0 || vdp.WinDown || vdp.WinYCells != 0 {
		t.Fatalf("HideWindow got (%v,%d,%v,%d)", vdp.WinRight, vdp.WinXCells, vdp.WinDown, vdp.WinYCells)
	}

	// Odd tileCols must panic fail-fast.
	for _, fn := range []func(){
		func() { s.DockWindowLeft(3) },
		func() { s.DockWindowRight(5) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on odd tileCols")
				}
			}()
			fn()
		}()
	}
}

func TestConsoleRegionAndPaletteHelpers(t *testing.T) {
	defer SetDesktopRegion(RegionUSA)

	SetDesktopRegion(RegionJapan)
	if ConsoleRegion() != RegionJapan || IsPAL() || FrameRate() != 60 {
		t.Fatalf("Japan got region=%d pal=%v hz=%d", ConsoleRegion(), IsPAL(), FrameRate())
	}
	SetDesktopRegion(RegionUSA)
	if ConsoleRegion() != RegionUSA || IsPAL() || FrameRate() != 60 {
		t.Fatalf("USA got region=%d pal=%v hz=%d", ConsoleRegion(), IsPAL(), FrameRate())
	}
	SetDesktopRegion(RegionEurope)
	if ConsoleRegion() != RegionEurope || !IsPAL() || FrameRate() != 50 {
		t.Fatalf("Europe got region=%d pal=%v hz=%d", ConsoleRegion(), IsPAL(), FrameRate())
	}

	if got := RGB(255, 0, 128); got != RGB3(7, 0, 4) {
		t.Fatalf("RGB(255,0,128) = 0x%04X, want 0x%04X", got.Raw(), RGB3(7, 0, 4).Raw())
	}
	if ColorFromRaw(0x080E) != RGB3(7, 0, 4) || RGB3(7, 0, 4).Raw() != 0x080E {
		t.Fatalf("ColorFromRaw / Raw mismatch")
	}

	cell := MakeTileCell(0x123, 2, true, false, true)
	if cell.Tile() != 0x123 || cell.Palette() != 2 || !cell.HFlip() || cell.VFlip() || !cell.Priority() {
		t.Fatalf("TileCell accessors mismatch: 0x%04X", cell.Raw())
	}
	if TileCellFromRaw(cell.Raw()) != cell {
		t.Fatalf("TileCellFromRaw round-trip mismatch")
	}

	var s Screen
	s.resetAll()
	for i := uint8(1); i <= 4; i++ {
		s.SetPaletteEntry(2, i, RGB3(i, 0, 0))
	}
	s.cramDirtyMask[2] = 0
	s.cramAnyDirty = false

	// Forward rotate [1..4] by +1: [1,2,3,4] -> [4,1,2,3].
	s.CyclePalette(2, 1, 4, 1)
	wantFwd := [4]Color{RGB3(4, 0, 0), RGB3(1, 0, 0), RGB3(2, 0, 0), RGB3(3, 0, 0)}
	for i := uint8(0); i < 4; i++ {
		if got := s.PaletteColor(2, 1+i); got != wantFwd[i] {
			t.Fatalf("CyclePalette(+1) slot %d = 0x%04X, want 0x%04X", 1+i, got.Raw(), wantFwd[i].Raw())
		}
	}
	if s.cramDirtyMask[2] != 0x001E || !s.cramAnyDirty {
		t.Fatalf("CyclePalette dirty mask = 0x%04X any=%v, want 0x001E true", s.cramDirtyMask[2], s.cramAnyDirty)
	}

	// Backward rotate [1..4] by -1 restores [1,2,3,4].
	s.CyclePalette(2, 1, 4, -1)
	for i := uint8(1); i <= 4; i++ {
		if got := s.PaletteColor(2, i); got != RGB3(i, 0, 0) {
			t.Fatalf("CyclePalette(-1) slot %d = 0x%04X, want 0x%04X", i, got.Raw(), RGB3(i, 0, 0).Raw())
		}
	}
}

func TestMegaDriveCompileErgonomicAPIs(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	modDir := t.TempDir()
	goMod := "module ergocheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + wd + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import "github.com/danicat/chibiten"

type G struct {
	inited bool
	tick   uint16
}

var g G

func (g *G) Layout(w, h int) (int, int) { return 320, 224 }

func (g *G) Step(scr *chibiten.Screen) error {
	if !g.inited {
		g.inited = true
		scr.BeginBulkLoad()
		scr.ConfigureMode(chibiten.Mode256x224, chibiten.PlaneSize64x32)
		scr.ClearPlane(chibiten.PlaneA)
		scr.ClearPlane(chibiten.PlaneB)
		scr.ClearTiles(1, 16)
		scr.DockWindowTop(4)
		if chibiten.ConsoleRegion() == chibiten.RegionEurope || chibiten.IsPAL() || chibiten.FrameRate() == 50 {
			scr.SetPaletteEntry(0, 1, chibiten.RGB(40, 120, 240))
		} else {
			scr.SetPaletteEntry(0, 1, chibiten.RGB(240, 80, 40))
		}
		scr.SetPaletteEntry(0, 2, chibiten.RGB(200, 200, 60))
		scr.SetPaletteEntry(0, 3, chibiten.RGB(60, 220, 120))
		scr.EndBulkLoad()
	}
	g.tick++
	if (g.tick & 7) == 0 {
		scr.CyclePalette(0, 1, 3, 1)
		_ = scr.PaletteColor(0, 1)
	}
	if g.tick == 120 {
		scr.DockWindowBottom(3)
	} else if g.tick == 240 {
		scr.HideWindow()
	}
	scr.Commit()
	return nil
}

func main() {
	_ = chibiten.RunFrame(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := checker.LoadAndCheck(checker.Config{Dir: modDir}, "."); err != nil {
		t.Fatalf("checker.LoadAndCheck failed:\n%v", err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "ERGO API CHECK",
	}, "."); err != nil {
		t.Fatalf("compiler.Build Mega Drive failed:\n%v", err)
	}
}
