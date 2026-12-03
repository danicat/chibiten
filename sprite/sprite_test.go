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

package sprite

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

func TestAnimatorLoopAndOneShot(t *testing.T) {
	steps := []AnimStep{
		{FrameID: 10, Duration: 2},
		{FrameID: 11, Duration: 2},
		{FrameID: 20, Duration: 2},
		{FrameID: 21, Duration: 3},
	}
	clips := []AnimClip{
		{StepOff: 0, StepCnt: 2, Loop: true},
		{StepOff: 2, StepCnt: 2, Loop: false},
	}

	var a Animator
	a.Play(0)
	var loopGot []uint16
	for i := 0; i < 6; i++ {
		loopGot = append(loopGot, a.Update(clips, steps))
	}
	wantLoop := []uint16{10, 11, 11, 10, 10, 11}
	for i := range wantLoop {
		if loopGot[i] != wantLoop[i] {
			t.Fatalf("loop tick %d got frame %d, want %d (all=%v)", i, loopGot[i], wantLoop[i], loopGot)
		}
	}

	a.Play(1)
	if a.Finished {
		t.Fatal("Play(1) should clear Finished")
	}
	var oneshotGot []uint16
	for i := 0; i < 7; i++ {
		oneshotGot = append(oneshotGot, a.Update(clips, steps))
	}
	wantOne := []uint16{20, 21, 21, 21, 21, 21, 21}
	for i := range wantOne {
		if oneshotGot[i] != wantOne[i] {
			t.Fatalf("oneshot tick %d got frame %d, want %d (all=%v)", i, oneshotGot[i], wantOne[i], oneshotGot)
		}
	}
	if !a.Finished {
		t.Fatal("expected Finished == true after oneshot clip ends")
	}
}

type spriteTestGame struct {
	r      Renderer
	inited bool
	mode   uint8
	hFlip  bool
	vFlip  bool
	frame  uint16
}

var testBank = string(make([]byte, 32*32))

var testTiles = [4]TileDef{
	{WTiles: 2, HTiles: 2, Pal: 1, Prio: true, Bank: 0, ByteOff: 0, TileCnt: 4},
	{WTiles: 1, HTiles: 1, Pal: 2, Prio: false, Bank: 0, ByteOff: 128, TileCnt: 1},
	{WTiles: 2, HTiles: 2, Pal: 0, Prio: false, Bank: 0, ByteOff: 160, TileCnt: 4},
	{WTiles: 2, HTiles: 2, Pal: 0, Prio: false, Bank: 0, ByteOff: 288, TileCnt: 4},
}

var testParts = [4]Part{
	{TileID: 0, DX: 0, DY: 0, HFlip: false, VFlip: false},
	{TileID: 1, DX: 16, DY: 24, HFlip: true, VFlip: false},
	{TileID: 2, DX: 0, DY: 0},
	{TileID: 3, DX: 0, DY: 0},
}

var testFrames = [3]Frame{
	{PartOff: 0, PartCnt: 2, WidthPx: 24, HeightPx: 32},
	{PartOff: 2, PartCnt: 1, WidthPx: 16, HeightPx: 16},
	{PartOff: 3, PartCnt: 1, WidthPx: 16, HeightPx: 16},
}

func (g *spriteTestGame) Update() error { return nil }

func (g *spriteTestGame) Draw(scr *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		scr.SetDisplayMode(true, false)
		scr.SetVRAMLayout(0xC000, 0xE000, 0xD800, 0xD000, 0xD400)
		scr.SetPlaneSize(chibiten.PlaneSize64x32)
		scr.Commit()
		g.r.Init(Sheet{
			Tiles:  testTiles[:],
			Parts:  testParts[:],
			Frames: testFrames[:],
			Banks:  [MaxBanks]string{testBank},
		}, 100, 148, 16, 32) // 3 VRAM slots total to test eviction
		scr.SetDisplayEnabled(true)
	}
	g.r.BeginFrame(scr)
	switch g.mode {
	case 0:
		g.r.DrawFlip(scr, g.frame, 100, 80, g.hFlip, g.vFlip)
	case 1:
		g.r.DrawAnchored(scr, g.frame, 100, 112, g.hFlip)
	}
}

func (g *spriteTestGame) Layout(w, h int) (int, int) { return 256, 224 }

type satEntry struct {
	x, y  int16
	tile  uint16
	hFlip bool
	vFlip bool
}

func readSAT(vram []byte, count int) []satEntry {
	const satBase = 0xD000
	out := make([]satEntry, 0, count)
	for i := 0; i < count; i++ {
		off := satBase + i*8
		w0 := binary.BigEndian.Uint16(vram[off : off+2])
		w2 := binary.BigEndian.Uint16(vram[off+4 : off+6])
		w3 := binary.BigEndian.Uint16(vram[off+6 : off+8])
		out = append(out, satEntry{
			x:     int16(w3&0x03FF) - 128,
			y:     int16(w0&0x03FF) - 128,
			tile:  w2 & 0x07FF,
			hFlip: (w2 & (1 << 11)) != 0,
			vFlip: (w2 & (1 << 12)) != 0,
		})
	}
	return out
}

func TestRendererDrawFlipAndEviction(t *testing.T) {
	tg := &spriteTestGame{mode: 0, frame: 0, hFlip: false, vFlip: false}
	h := chibiten.NewHeadlessHost(tg)
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if tg.r.SATCount() != 2 {
		t.Fatalf("SATCount = %d, want 2", tg.r.SATCount())
	}
	s := readSAT(h.VDP.VRAM[:], 2)
	if s[0].x != 100 || s[0].y != 80 || s[0].hFlip || s[0].vFlip {
		t.Fatalf("part0 normal got %+v", s[0])
	}
	if s[1].x != 116 || s[1].y != 104 || !s[1].hFlip || s[1].vFlip {
		t.Fatalf("part1 normal got %+v", s[1])
	}

	// Test HFlip + VFlip reflection:
	// frame 0 = 24x32; part0(16x16 @ 0,0,H=0) -> x=100+(24-16-0)=108, y=80+(32-16-0)=96, H=1, V=1
	// part1(8x8 @ 16,24,H=1) -> x=100+(24-8-16)=100, y=80+(32-8-24)=80, H=0, V=1
	tg.hFlip = true
	tg.vFlip = true
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	s = readSAT(h.VDP.VRAM[:], 2)
	if s[0].x != 108 || s[0].y != 96 || !s[0].hFlip || !s[0].vFlip {
		t.Fatalf("part0 H+V flip got %+v", s[0])
	}
	if s[1].x != 100 || s[1].y != 80 || s[1].hFlip || !s[1].vFlip {
		t.Fatalf("part1 H+V flip got %+v", s[1])
	}

	// Test DrawAnchored(frame=0, cx=100, feetY=112) => top-left (100-12=88, 112-32=80).
	tg.mode = 1
	tg.hFlip = false
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	s = readSAT(h.VDP.VRAM[:], 2)
	if s[0].x != 88 || s[0].y != 80 {
		t.Fatalf("anchored part0 got (%d,%d), want (88,80)", s[0].x, s[0].y)
	}

	// Slot cache has 3 slots total; loading tile 2 and tile 3 across frames must cleanly evict LRU slots.
	tg.mode = 0
	tg.hFlip = false
	tg.vFlip = false
	tg.frame = 1
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	tg.frame = 2
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	s2 := readSAT(h.VDP.VRAM[:], 1)[0]
	if s2.tile < 100 || s2.tile >= 148 {
		t.Fatalf("evicted/allocated tile %d outside [100, 148)", s2.tile)
	}
}

type twoSlotTestGame struct {
	r      Renderer
	inited bool
	step   int
}

var twoSlotTiles = [3]TileDef{
	{WTiles: 1, HTiles: 1, Pal: 0, Prio: false, Bank: 0, ByteOff: 0, TileCnt: 1},
	{WTiles: 1, HTiles: 1, Pal: 0, Prio: false, Bank: 0, ByteOff: 32, TileCnt: 1},
	{WTiles: 1, HTiles: 1, Pal: 0, Prio: false, Bank: 0, ByteOff: 64, TileCnt: 1},
}

var twoSlotParts = [3]Part{
	{TileID: 0, DX: 0, DY: 0},
	{TileID: 1, DX: 8, DY: 0},
	{TileID: 2, DX: 16, DY: 0},
}

var twoSlotFrames = [3]Frame{
	{PartOff: 0, PartCnt: 1, WidthPx: 8, HeightPx: 8},
	{PartOff: 1, PartCnt: 1, WidthPx: 8, HeightPx: 8},
	{PartOff: 2, PartCnt: 1, WidthPx: 8, HeightPx: 8},
}

func (g *twoSlotTestGame) Update() error { return nil }

func (g *twoSlotTestGame) Draw(scr *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		scr.SetDisplayMode(true, false)
		scr.SetVRAMLayout(0xC000, 0xE000, 0xD800, 0xD000, 0xD400)
		scr.SetPlaneSize(chibiten.PlaneSize64x32)
		scr.Commit()
		g.r.Init(Sheet{
			Tiles:  twoSlotTiles[:],
			Parts:  twoSlotParts[:],
			Frames: twoSlotFrames[:],
			Banks:  [MaxBanks]string{testBank},
		}, 100, 132, 16, 32) // 2 VRAM slots total
		scr.SetDisplayEnabled(true)
	}
	g.r.BeginFrame(scr)
	if g.step == 0 {
		g.r.Draw(scr, 0, 10, 10, false)
		g.r.Draw(scr, 1, 20, 10, false)
	} else {
		// Cache hit on tile 0 (slot 0) must mark slot 0 used so drawing tile 2 evicts tile 1 (slot 1), not tile 0.
		g.r.Draw(scr, 0, 10, 10, false)
		g.r.Draw(scr, 2, 30, 10, false)
	}
}

func (g *twoSlotTestGame) Layout(w, h int) (int, int) { return 256, 224 }

func TestRendererCacheHitPreventsSameFrameEviction(t *testing.T) {
	tg := &twoSlotTestGame{step: 0}
	h := chibiten.NewHeadlessHost(tg)
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if tg.r.slotLoaded[0] != 0 || tg.r.slotLoaded[1] != 1 {
		t.Fatalf("step 0 slots = [%d, %d], want [0, 1]", tg.r.slotLoaded[0], tg.r.slotLoaded[1])
	}
	tg.step = 1
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if tg.r.slotLoaded[0] != 0 || tg.r.slotLoaded[1] != 2 {
		t.Fatalf("after same-frame hit + miss, slots = [%d, %d], want [0, 2]", tg.r.slotLoaded[0], tg.r.slotLoaded[1])
	}
	s := readSAT(h.VDP.VRAM[:], 2)
	if s[0].tile != 100 || s[1].tile != 116 {
		t.Fatalf("SAT tiles got (%d, %d), want (100, 116)", s[0].tile, s[1].tile)
	}
}

func TestStrictHardwareGoCheckAndBuildSprite(t *testing.T) {
	root := repoRoot(t)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./sprite"); err != nil {
		t.Fatalf("chibiten check ./sprite failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module sprcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/sprite"
)

var romBank = "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"

var tiles = [1]sprite.TileDef{
	{WTiles: 1, HTiles: 1, Pal: 0, Prio: true, Bank: 0, ByteOff: 0, TileCnt: 1},
}

var parts = [1]sprite.Part{
	{TileID: 0, DX: 0, DY: 0},
}

var frames = [1]sprite.Frame{
	{PartOff: 0, PartCnt: 1, WidthPx: 8, HeightPx: 8},
}

var steps = [1]sprite.AnimStep{
	{FrameID: 0, Duration: 4},
}

var clips = [1]sprite.AnimClip{
	{StepOff: 0, StepCnt: 1, Loop: true},
}

type game struct {
	r      sprite.Renderer
	anim   sprite.Animator
	inited bool
}

var g game

func (g *game) Update() error {
	_ = g.anim.Update(clips[:], steps[:])
	return nil
}

func (g *game) Draw(scr *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		g.r.Init(sprite.Sheet{
			Tiles:  tiles[:],
			Parts:  parts[:],
			Frames: frames[:],
			Banks:  [sprite.MaxBanks]string{romBank},
		}, 128, 256, 16, 16)
	}
	g.r.BeginFrame(scr)
	g.r.DrawAnchored(scr, g.anim.FrameID(clips[:], steps[:]), 128, 128, false)
}

func (g *game) Layout(w, h int) (int, int) { return 256, 224 }

func main() {
	g.anim.Play(0)
	_ = chibiten.Run(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "SPRITE CHECK",
	}, "."); err != nil {
		t.Fatalf("compiler.Build Mega Drive failed:\n%v", err)
	}
}
