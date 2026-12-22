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

package tilemap

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cur := wd
	for {
		if _, err := os.Stat(filepath.Join(cur, "go.mod")); err == nil {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			t.Fatalf("could not find go.mod from %s", wd)
		}
		cur = parent
	}
}

func TestFlatAndChunkedMapAndCollision(t *testing.T) {
	// Flat 4x4 column-major map with low-nibble-first collision table.
	flatTiles := make([]byte, 4*4*2)
	for wc := 0; wc < 4; wc++ {
		for r := 0; r < 4; r++ {
			off := (wc*4 + r) * 2
			binary.BigEndian.PutUint16(flatTiles[off:off+2], uint16(wc*16+r+1))
		}
	}
	// Column 1 attributes: row0=Air(0), row1=OneWay(2), row2=Solid(1), row3=Solid(1) -> [0x20, 0x11].
	// Column 2 attributes: row0=Solid(1), row1=Air(0), row2=Air(0), row3=Solid(1) -> [0x01, 0x10].
	flatAttr := []byte{
		0x00, 0x00,
		0x20, 0x11,
		0x01, 0x10,
		0x00, 0x00,
	}
	fm := Map{
		WidthTiles:    4,
		HeightTiles:   4,
		Tiles:         string(flatTiles),
		Attr:          string(flatAttr),
		AttrHighFirst: false,
	}
	if fm.WorldWidthPx() != 32 || fm.WorldHeightPx() != 32 {
		t.Fatalf("unexpected flat size: %dx%d", fm.WorldWidthPx(), fm.WorldHeightPx())
	}
	if got := fm.TileAt(2, 3); got != 36 {
		t.Fatalf("TileAt(2,3) = %d, want 36", got)
	}
	if fy, attr, ok := fm.ProbeFloor(12, 4, 24, true); !ok || fy != 8 || attr != AttrOneWay {
		t.Fatalf("ProbeFloor one-way got (%d,%d,%v), want (8,%d,true)", fy, attr, ok, AttrOneWay)
	}
	if fy, attr, ok := fm.ProbeFloor(12, 4, 24, false); !ok || fy != 16 || attr != AttrSolid {
		t.Fatalf("ProbeFloor solid got (%d,%d,%v), want (16,%d,true)", fy, attr, ok, AttrSolid)
	}
	// Starting inside/below a one-way tile top (startY=10 > top=8) must fall through to solid floor at 16.
	if fy, attr, ok := fm.ProbeFloor(12, 10, 24, true); !ok || fy != 16 || attr != AttrSolid {
		t.Fatalf("ProbeFloor below one-way top got (%d,%d,%v), want (16,%d,true)", fy, attr, ok, AttrSolid)
	}
	if !fm.ProbeWall(20, 0, 8) || fm.ProbeWall(20, 8, 24) {
		t.Fatalf("ProbeWall failed at column 2")
	}
	if !fm.ProbeCeiling(8, 20, 2) || fm.ProbeCeiling(0, 12, 2) {
		t.Fatalf("ProbeCeiling failed at row 0")
	}

	// 2-level chunked map: 2x1 room grid of 2x2 tile chunks (stride = 4*2 + 2 = 10 bytes, AttrHighFirst = true).
	chunk1 := []byte{
		0x01, 0x01, 0x01, 0x02,
		0x01, 0x03, 0x01, 0x04,
		0x02, // idx0(Air=0), idx1(OneWay=2)
		0x11, // idx2(Solid=1), idx3(Solid=1)
	}
	cm := Map{
		IsChunked:     true,
		GridW:         2,
		GridH:         1,
		ChunkW:        2,
		ChunkH:        2,
		ChunkStride:   10,
		AttrOffset:    8,
		AttrHighFirst: true,
		Grid:          "\x00\x01", // room (0,0)=empty, room (1,0)=chunk 1
		Chunks:        string(chunk1),
	}
	if got := cm.TileAt(0, 0); got != 0 {
		t.Fatalf("empty room TileAt(0,0) = %d, want 0", got)
	}
	if got := cm.TileAt(3, 1); got != 0x0104 {
		t.Fatalf("chunked TileAt(3,1) = 0x%04X, want 0x0104", got)
	}
	if fy, attr, ok := cm.ProbeFloor(28, 0, 16, true); !ok || fy != 0 || attr != AttrOneWay {
		t.Fatalf("chunked ProbeFloor one-way got (%d,%d,%v), want (0,%d,true)", fy, attr, ok, AttrOneWay)
	}
	if fy, attr, ok := cm.ProbeFloor(20, 0, 16, false); !ok || fy != 8 || attr != AttrSolid {
		t.Fatalf("chunked ProbeFloor solid got (%d,%d,%v), want (8,%d,true)", fy, attr, ok, AttrSolid)
	}
}

type scrollerTestGame struct {
	m        Map
	sc       Scroller
	parallax ParallaxConfig
	initDone bool
	tick     uint16
}

func (g *scrollerTestGame) Update() error {
	g.tick++
	return nil
}

func (g *scrollerTestGame) Draw(scr *chibiten.Screen) {
	if !g.initDone {
		g.initDone = true
		g.sc.Reset(scr, g.m.WorldWidthPx()-256, -32, -32, g.parallax)
		g.sc.StreamInitial(scr, &g.m)
	}
	g.sc.Sync(scr, &g.m, g.tick)
}

func (g *scrollerTestGame) Layout(w, h int) (int, int) {
	return 256, 224
}

func TestScrollerParallaxAndIncrementalStream(t *testing.T) {
	// 96x32 flat column-major Plane A map so column streaming triggers across CamX advances.
	pa := make([]byte, 96*32*2)
	for wc := 0; wc < 96; wc++ {
		for r := 0; r < 24; r++ {
			off := (wc*32 + r) * 2
			binary.BigEndian.PutUint16(pa[off:off+2], uint16(100+wc))
		}
	}
	tg := &scrollerTestGame{
		m: Map{
			WidthTiles:  96,
			HeightTiles: 32,
			VisibleRows: 24,
			Tiles:       string(pa),
		},
		parallax: ParallaxConfig{
			Count: 2,
			Bands: [MaxParallaxBands]ParallaxBand{
				{StartRow: 4, EndRow: 7, AutoRight: true, AutoShift: 1, AutoMask: 0x1FF},
				{StartRow: 7, EndRow: 28, UseCam: true, CamShift: 2},
			},
		},
	}
	h := chibiten.NewHeadlessHost(tg)

	// Run 1 frame to initialize, then advance camera to 200 and tick to 20.
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	tg.sc.SetCamX(200)
	for i := 0; i < 20; i++ {
		if err := h.Step(0, 0); err != nil {
			t.Fatal(err)
		}
	}
	sb := tg.sc.StripsB()
	for r := 0; r < 4; r++ {
		if sb[r] != 0 {
			t.Fatalf("row %d under HUD = %d, want 0", r, sb[r])
		}
	}
	for r := 4; r < 7; r++ {
		if sb[r] != 10 {
			t.Fatalf("cloud row %d = %d, want 10 (tick 21 >> 1)", r, sb[r])
		}
	}
	for r := 7; r < 28; r++ {
		if sb[r] != -50 {
			t.Fatalf("city row %d = %d, want -50 (-(200 >> 2)); building split detected", r, sb[r])
		}
	}

	// Verify VDP HScroll table in VRAM matches HScrollCell mode (mode 0x02) and column 65 streamed to PlaneA slot 1.
	if h.VDP.HScrollMode != 0x02 {
		t.Fatalf("VDP HScrollMode = %d, want 0x02 (HScrollCell)", h.VDP.HScrollMode)
	}
	// Jumping camX to 280 puts columns 33..73 in view. Each column takes 3 frames (8 rows/frame for 24 rows),
	// so 36 frames streams all 10 new columns (73..64) into PlaneA ring buffer.
	tg.sc.SetCamX(280)
	for i := 0; i < 36; i++ {
		if err := h.Step(0, 0); err != nil {
			t.Fatal(err)
		}
	}
	planeABase := 0xC000
	off := planeABase + (0*64+1)*2
	gotTile := binary.BigEndian.Uint16(h.VDP.VRAM[off : off+2])
	if gotTile != 165 {
		t.Fatalf("streamed PlaneA col 65 row 0 tile = %d, want 165", gotTile)
	}

	// Reset with Count == 0 must restore HScrollFull (0x00).
	tg.parallax = ParallaxConfig{}
	tg.initDone = false
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if h.VDP.HScrollMode != 0x00 {
		t.Fatalf("VDP HScrollMode after empty ParallaxConfig = %d, want 0x00 (HScrollFull)", h.VDP.HScrollMode)
	}
}

type queueTestGame struct {
	sq       StreamQueue
	mq       MapQueue
	inited   bool
	doFlush  bool
	doDraw9  bool
}

func (g *queueTestGame) Update() error { return nil }

func (g *queueTestGame) Draw(scr *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		scr.SetDisplayMode(false, false)
		scr.SetVRAMLayout(0xC000, 0xE000, 0xB000, 0xF800, 0xFC00)
		scr.SetPlaneSize(chibiten.PlaneSize64x32)
		scr.Commit()
		scr.SetDisplayEnabled(true)
	}
	if g.doFlush {
		g.doFlush = false
		g.sq.Flush(scr, chibiten.PlaneA)
		g.mq.Flush(scr, chibiten.PlaneWindow)
	}
	if g.doDraw9 {
		g.doDraw9 = false
		DrawBox9(scr, chibiten.PlaneWindow, 1, 1, 5, 4, 200, 1, true, true)
	}
}

func (g *queueTestGame) Layout(w, h int) (int, int) { return 320, 224 }

func TestStreamQueueOverflowAndFlush(t *testing.T) {
	tg := &queueTestGame{}
	h := chibiten.NewHeadlessHost(tg)

	// Queue 5 columns (capacity 4) -> column 64 is evicted, 65..68 survive wrapped to 1..4.
	for x := uint16(64); x <= 68; x++ {
		col := tg.sq.AllocCol(x)
		for r := 0; r < StreamColHeight; r++ {
			col[r] = PackCell(x+uint16(r), 2, false, false, true)
		}
	}
	if tg.sq.PendingCols() != StreamColCap {
		t.Fatalf("PendingCols = %d, want %d", tg.sq.PendingCols(), StreamColCap)
	}

	// Queue 5 rows (capacity 4) -> row 32 is evicted, 33..36 survive wrapped to 1..4.
	for y := uint16(32); y <= 36; y++ {
		row := tg.sq.AllocRow(y)
		for c := 0; c < StreamRowWidth; c++ {
			row[c] = PackCell(300+y+uint16(c), 1, true, false, false)
		}
	}
	if tg.sq.PendingRows() != StreamRowCap {
		t.Fatalf("PendingRows = %d, want %d", tg.sq.PendingRows(), StreamRowCap)
	}

	tg.doFlush = true
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if tg.sq.PendingCols() != 0 || tg.sq.PendingRows() != 0 {
		t.Fatalf("expected queues empty after Flush, got (%d,%d)", tg.sq.PendingCols(), tg.sq.PendingRows())
	}

	const planeABase = 0xC000
	// Col 65 wrapped to VDP x=1 (cols overwrite row 0..31 before rows overwrite rows 1..4). Verify row 10 col 1.
	colCell := binary.BigEndian.Uint16(h.VDP.VRAM[planeABase+(10*64+1)*2 : planeABase+(10*64+1)*2+2])
	wantColCell := PackCell(65+10, 2, false, false, true)
	if colCell != wantColCell {
		t.Fatalf("PlaneA (1,10) = 0x%04X, want 0x%04X", colCell, wantColCell)
	}
	// Row 36 wrapped to VDP y=4; verify cell (10, 4).
	rowCell := binary.BigEndian.Uint16(h.VDP.VRAM[planeABase+(4*64+10)*2 : planeABase+(4*64+10)*2+2])
	wantRowCell := PackCell(300+36+10, 1, true, false, false)
	if rowCell != wantRowCell {
		t.Fatalf("PlaneA (10,4) = 0x%04X, want 0x%04X", rowCell, wantRowCell)
	}
}

func TestMapQueueAndBox9(t *testing.T) {
	tg := &queueTestGame{}
	h := chibiten.NewHeadlessHost(tg)

	tg.mq.QueueBox9(2, 3, 6, 4, 100, 0, true, true)
	tg.mq.QueueCell(10, 12, PackCell(42, 3, true, true, true))
	tg.mq.QueueFillRect(12, 12, 3, 2, PackCell(50, 1, false, false, false), 1)
	if tg.mq.Len() == 0 {
		t.Fatal("expected MapQueue Len > 0 before Flush")
	}

	tg.doFlush = true
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if tg.mq.Len() != 0 {
		t.Fatalf("expected MapQueue Len == 0 after Flush, got %d", tg.mq.Len())
	}

	const winBase = 0xB000
	// PlaneWindow width is 64 in H40 mode (PlaneSize64x32).
	cellAt := func(x, y int) uint16 {
		off := winBase + (y*64+x)*2
		return binary.BigEndian.Uint16(h.VDP.VRAM[off : off+2])
	}
	if got, want := cellAt(2, 3), PackCell(100, 0, false, false, true); got != want {
		t.Fatalf("Box9 TL = 0x%04X, want 0x%04X", got, want)
	}
	if got, want := cellAt(4, 3), PackCell(101, 0, false, false, true); got != want {
		t.Fatalf("Box9 Top = 0x%04X, want 0x%04X", got, want)
	}
	if got, want := cellAt(7, 3), PackCell(102, 0, false, false, true); got != want {
		t.Fatalf("Box9 TR = 0x%04X, want 0x%04X", got, want)
	}
	if got, want := cellAt(4, 4), PackCell(104, 0, false, false, true); got != want {
		t.Fatalf("Box9 Center = 0x%04X, want 0x%04X", got, want)
	}
	if got, want := cellAt(7, 6), PackCell(108, 0, false, false, true); got != want {
		t.Fatalf("Box9 BR = 0x%04X, want 0x%04X", got, want)
	}
	if got, want := cellAt(10, 12), PackCell(42, 3, true, true, true); got != want {
		t.Fatalf("QueueCell = 0x%04X, want 0x%04X", got, want)
	}
	if got, want := cellAt(14, 13), PackCell(55, 1, false, false, false); got != want {
		t.Fatalf("FillRect(2,1) = 0x%04X, want 0x%04X", got, want)
	}

	tg.doDraw9 = true
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if got, want := cellAt(1, 1), PackCell(200, 1, false, false, true); got != want {
		t.Fatalf("DrawBox9 TL = 0x%04X, want 0x%04X", got, want)
	}
	if got, want := cellAt(5, 4), PackCell(208, 1, false, false, true); got != want {
		t.Fatalf("DrawBox9 BR = 0x%04X, want 0x%04X", got, want)
	}
}

func TestStrictHardwareGoCheckAndBuildTilemap(t *testing.T) {
	root := repoRoot(t)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./tilemap"); err != nil {
		t.Fatalf("chibiten check ./tilemap failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module tmcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/tilemap"
)

type game struct {
	m    tilemap.Map
	sc   tilemap.Scroller
	sq   tilemap.StreamQueue
	mq   tilemap.MapQueue
	sc2d tilemap.Scroller2D
	cam  tilemap.Camera2D
	mm   tilemap.MetatileMap
	bb   [256]uint16
}

var g game
var mapData = [64]byte{1, 1, 1, 1}

func (g *game) Update() error {
	col := g.sq.AllocCol(1)
	col[0] = tilemap.PackCell(1, 0, false, false, true)
	g.mq.QueueBox9(1, 1, 4, 4, 10, 0, true, false)
	g.cam.SubShift = 9
	g.cam.Approach(64<<9, 64<<9, 4)
	return nil
}

func (g *game) Draw(scr *chibiten.Screen) {
	if !g.sc2d.Inited {
		g.mm = tilemap.MetatileMap{
			WidthBlocks:  8,
			HeightBlocks: 8,
			Data:         mapData[:],
			BlockBase:    g.bb[:],
		}
		g.sc2d.Reset(chibiten.PlaneA, 30, 15)
		g.sc2d.FillFull(scr, &g.mm, 4, 4)
	}
	tx, ty := g.cam.CenterTile()
	_, _ = g.sc2d.SyncCenter(scr, &g.mm, tx, ty)
	sx, sy := g.cam.TopLeftPx()
	scr.SetScroll(chibiten.PlaneA, -sx, sy)
	g.sc.Sync(scr, &g.m, 0)
	g.sq.Flush(scr, chibiten.PlaneA)
	g.mq.Flush(scr, chibiten.PlaneWindow)
	tilemap.DrawBox9(scr, chibiten.PlaneWindow, 10, 1, 4, 4, 10, 0, true, true)
	scr.Commit()
}

func (g *game) Layout(w, h int) (int, int) {
	return 256, 224
}

func main() {
	g.m = tilemap.Map{WidthTiles: 64, HeightTiles: 32, Tiles: "\x00\x01\x00\x02"}
	_ = chibiten.Run(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := checker.LoadAndCheck(checker.Config{Dir: modDir}, "."); err != nil {
		t.Fatalf("Strict Hardware Go checker failed:\n%v", err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "TILEMAP CHECK",
	}, "."); err != nil {
		t.Fatalf("compiler.Build Mega Drive failed:\n%v", err)
	}
}

func TestChunkDivModAndScrollerStartRowRowsPerFrame(t *testing.T) {
	// Verify chunkDivMod for both power-of-2 and non-power-of-2 chunk sizes.
	for _, size := range []uint8{1, 2, 4, 8, 12, 16, 20, 32, 64, 128} {
		for v := 0; v < 300; v++ {
			q, r := chunkDivMod(v, size)
			if q != v/int(size) || r != v%int(size) {
				t.Fatalf("chunkDivMod(%d, %d) = (%d, %d), want (%d, %d)", v, size, q, r, v/int(size), v%int(size))
			}
		}
	}

	// Verify Scroller StartRow + RowsPerFrame streaming on a 96x32 flat map.
	const wTiles, hTiles = 96, 32
	tiles := make([]byte, wTiles*hTiles*2)
	for x := 0; x < wTiles; x++ {
		for y := 0; y < hTiles; y++ {
			off := (x*hTiles + y) * 2
			val := uint16(100 + x*4 + y)
			tiles[off] = byte(val >> 8)
			tiles[off+1] = byte(val)
		}
	}
	m := &Map{
		WidthTiles:  wTiles,
		HeightTiles: hTiles,
		VisibleRows: 20,
		Tiles:       string(tiles),
	}

	var sc Scroller
	sc.StartRow = 3
	sc.RowsPerFrame = 10
	tg := &queueTestGame{}
	h := chibiten.NewHeadlessHost(tg)
	var scr chibiten.Screen
	_ = h
	sc.Reset(&scr, 256, 0, 0, ParallaxConfig{})
	sc.StreamInitial(&scr, m)
	// Advance CamX to trigger incremental Sync streaming of a new column at 10 rows/frame (2 frames for 20 rows).
	sc.SetCamX(160)
	if !sc.Sync(&scr, m, 0) {
		t.Fatal("expected first Sync frame to stream 10 rows")
	}
	if sc.streamRow != 10 {
		t.Fatalf("after first Sync frame streamRow = %d, want 10", sc.streamRow)
	}
	if !sc.Sync(&scr, m, 1) {
		t.Fatal("expected second Sync frame to stream remaining 10 rows")
	}
	if sc.streamRow != 0 {
		t.Fatalf("after second Sync frame streamRow = %d, want 0 (column complete)", sc.streamRow)
	}
}

func TestScrollerFastHScrollNoPartialColumns(t *testing.T) {
	const wTiles, hTiles = 160, 32
	tiles := make([]byte, wTiles*hTiles*2)
	for x := 0; x < wTiles; x++ {
		for y := 0; y < hTiles; y++ {
			off := (x*hTiles + y) * 2
			val := uint16(1 + ((x*31 + y*7) & 0x03FF))
			tiles[off] = byte(val >> 8)
			tiles[off+1] = byte(val)
		}
	}
	tg := &scrollerTestGame{
		m: Map{
			WidthTiles:  wTiles,
			HeightTiles: hTiles,
			VisibleRows: 28,
			Tiles:       string(tiles),
		},
	}
	h := chibiten.NewHeadlessHost(tg)
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	const planeABase = 0xC000
	verifyVisible := func(step int, camX int16) {
		t.Helper()
		camCol := int(camX) >> 3
		endCol := camCol + 40
		if endCol >= wTiles {
			endCol = wTiles - 1
		}
		for wc := camCol; wc <= endCol; wc++ {
			colX := wc & 63
			for r := 0; r < 28; r++ {
				off := planeABase + (r*64+colX)*2
				got := binary.BigEndian.Uint16(h.VDP.VRAM[off : off+2])
				want := tg.m.TileAt(int16(wc), int16(r))
				if got != want {
					t.Fatalf("step %d camX=%d col=%d row=%d: VRAM tile=%d, want %d (partial or stale column artifact)",
						step, camX, wc, r, got, want)
				}
			}
		}
	}

	// Fast right scroll at 3 px/frame (Pure Cat) and 8 px/frame, then fast left scroll at -6 px/frame.
	var cam int16
	step := 0
	for _, vel := range []struct {
		dx     int16
		frames int
	}{
		{3, 180},
		{8, 50},
		{-6, 120},
	} {
		for i := 0; i < vel.frames; i++ {
			cam += vel.dx
			if cam < 0 {
				cam = 0
			}
			maxCam := int16(wTiles*8 - chibiten.ScreenWidth)
			if cam > maxCam {
				cam = maxCam
			}
			tg.sc.SetCamX(cam)
			if err := h.Step(0, 0); err != nil {
				t.Fatal(err)
			}
			verifyVisible(step, cam)
			step++
		}
	}
}
