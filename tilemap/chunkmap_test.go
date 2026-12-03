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

package tilemap

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/ir"
)

func buildTestChunkMap(t *testing.T, numChunks int) []byte {
	t.Helper()
	raw := make([]byte, ChunkGridBytes+numChunks*ChunkStride)
	for cid := 1; cid <= numChunks; cid++ {
		base := ChunkGridBytes + (cid-1)*ChunkStride
		for ly := 0; ly < ChunkTileH; ly++ {
			for lx := 0; lx < ChunkTileW; lx++ {
				idx := ly*ChunkTileW + lx
				cell := uint16((cid&0x07)<<12) | uint16(ly<<5) | uint16(lx)
				binary.BigEndian.PutUint16(raw[base+idx*2:base+idx*2+2], cell)
				attr := uint8((cid + lx + ly) & 0x0F)
				attrOff := base + ChunkNametableBytes + (idx >> 1)
				if (idx & 1) == 0 {
					raw[attrOff] = (raw[attrOff] & 0x0F) | (attr << 4)
				} else {
					raw[attrOff] = (raw[attrOff] & 0xF0) | attr
				}
			}
		}
	}
	return raw
}

func TestChunkMapInitLookupAndBounds(t *testing.T) {
	raw := buildTestChunkMap(t, 3)
	// Place chunk 1 at (0,0), chunk 2 at (2,0) (leaving (1,0) empty), chunk 3 at (1,2).
	raw[0*ChunkGridW+0] = 1
	raw[0*ChunkGridW+2] = 2
	raw[2*ChunkGridW+1] = 3

	var cm ChunkMap
	cm.Init(raw)

	if cm.ChunkCount() != 3 {
		t.Fatalf("ChunkCount = %d, want 3", cm.ChunkCount())
	}
	w, h := cm.Bounds()
	if w != 3*ChunkTileW || h != 3*ChunkTileH {
		t.Fatalf("Bounds = (%d, %d), want (%d, %d)", w, h, 3*ChunkTileW, 3*ChunkTileH)
	}
	if cm.RoomAt(0, 0) != 1 || cm.RoomAt(1, 0) != 0 || cm.RoomAt(2, 0) != 2 || cm.RoomAt(1, 2) != 3 {
		t.Fatalf("RoomAt mismatch: (0,0)=%d (1,0)=%d (2,0)=%d (1,2)=%d",
			cm.RoomAt(0, 0), cm.RoomAt(1, 0), cm.RoomAt(2, 0), cm.RoomAt(1, 2))
	}

	// Verify cells and attributes inside chunk 1 (0,0), empty room (1,0), chunk 2 (2,0), chunk 3 (1,2).
	if got, want := cm.CellAt(5, 7), uint16((1<<12)|(7<<5)|5); got != want {
		t.Fatalf("CellAt(5,7) = 0x%04X, want 0x%04X", got, want)
	}
	if got, want := cm.AttrAt(5, 7), uint8((1+5+7)&0x0F); got != want {
		t.Fatalf("AttrAt(5,7) = %d, want %d", got, want)
	}
	if got, want := cm.AttrAt(6, 7), uint8((1+6+7)&0x0F); got != want {
		t.Fatalf("AttrAt(6,7) = %d, want %d", got, want)
	}
	// Empty room (1,0) => tx in [32..63], ty in [0..23]
	if got := cm.CellAt(40, 10); got != 0 {
		t.Fatalf("CellAt empty room = 0x%04X, want 0", got)
	}
	if got := cm.AttrAt(40, 10); got != AttrAir {
		t.Fatalf("AttrAt empty room = %d, want 0", got)
	}
	// Chunk 2 at (2,0) => tx=64+3, ty=4
	if got, want := cm.CellAt(67, 4), uint16((2<<12)|(4<<5)|3); got != want {
		t.Fatalf("CellAt(67,4) = 0x%04X, want 0x%04X", got, want)
	}
	// Chunk 3 at (1,2) => tx=32+11, ty=48+9
	if got, want := cm.CellAt(43, 57), uint16((3<<12)|(9<<5)|11); got != want {
		t.Fatalf("CellAt(43,57) = 0x%04X, want 0x%04X", got, want)
	}
	if got, want := cm.AttrAt(43, 57), uint8((3+11+9)&0x0F); got != want {
		t.Fatalf("AttrAt(43,57) = %d, want %d", got, want)
	}
	// Out-of-bounds checks
	if cm.CellAt(-1, 0) != 0 || cm.CellAt(0, -1) != 0 || cm.CellAt(ChunkMaxWidthTiles, 0) != 0 || cm.CellAt(0, ChunkMaxHeightTiles) != 0 {
		t.Fatal("expected 0 for out-of-bounds CellAt")
	}
	if cm.AttrAt(-1, 0) != AttrAir || cm.AttrAt(ChunkMaxWidthTiles, 0) != AttrAir {
		t.Fatal("expected AttrAir for out-of-bounds AttrAt")
	}

	// Verify InitString matches Init identically.
	var cmStr ChunkMap
	cmStr.InitString(string(raw))
	if cmStr.CellAt(43, 57) != cm.CellAt(43, 57) || cmStr.AttrAt(43, 57) != cm.AttrAt(43, 57) {
		t.Fatal("InitString lookup diverged from Init")
	}

	// Verify InitZeroBased indexes chunk 0..N-1 directly.
	rawZB := buildTestChunkMap(t, 2)
	rawZB[0] = 0 // room (0,0) -> chunk 0
	rawZB[1] = 1 // room (1,0) -> chunk 1
	var cmZB ChunkMap
	cmZB.InitZeroBased(rawZB)
	if !cmZB.ZeroBased {
		t.Fatal("expected ZeroBased=true")
	}
	// Chunk 0 (written with cid=1 in buildTestChunkMap) at (0,0), chunk 1 (cid=2) at (32,0).
	if got, want := cmZB.CellAt(5, 7), uint16((1<<12)|(7<<5)|5); got != want {
		t.Fatalf("ZeroBased CellAt(5,7) = 0x%04X, want 0x%04X", got, want)
	}
	if got, want := cmZB.CellAt(35, 4), uint16((2<<12)|(4<<5)|3); got != want {
		t.Fatalf("ZeroBased CellAt(35,4) = 0x%04X, want 0x%04X", got, want)
	}
	if got, want := cmZB.AttrAt(35, 4), uint8((2+3+4)&0x0F); got != want {
		t.Fatalf("ZeroBased AttrAt(35,4) = %d, want %d", got, want)
	}

	// Verify chunkRowDiv24 / chunkRowMod24 LUTs match division and modulo for every valid ty.
	for ty := 0; ty < ChunkMaxHeightTiles; ty++ {
		if int(chunkRowDiv24[ty]) != ty/ChunkTileH || int(chunkRowMod24[ty]) != ty%ChunkTileH {
			t.Fatalf("LUT mismatch at ty=%d: div=%d mod=%d", ty, chunkRowDiv24[ty], chunkRowMod24[ty])
		}
	}
}

func TestChunkMapHasAttrInRectEquivalence(t *testing.T) {
	raw := buildTestChunkMap(t, 4)
	raw[0*ChunkGridW+0] = 1
	raw[0*ChunkGridW+1] = 2
	raw[1*ChunkGridW+0] = 3
	// Leave (1,1) empty to exercise empty room handling across boundaries.

	var cm, cmStr ChunkMap
	cm.Init(raw)
	cmStr.InitString(string(raw))

	rects := [][4]int{
		{0, 0, 2, 3},     // single chunk
		{30, 22, 33, 25}, // spans 2x2 chunk seam including empty (1,1)
		{-2, -1, 1, 1},   // partially negative out-of-bounds
		{35, 28, 40, 30}, // completely inside empty room (1,1)
		{510, 190, 515, 195},
		{5, 5, 4, 5}, // empty inverted rect
	}
	for _, r := range rects {
		for target := uint8(0); target < 16; target++ {
			want := false
			for ty := r[1]; ty <= r[3] && !want; ty++ {
				for tx := r[0]; tx <= r[2]; tx++ {
					if cm.AttrAt(tx, ty) == target {
						want = true
						break
					}
				}
			}
			if got := cm.HasAttrInRect(r[0], r[1], r[2], r[3], target); got != want {
				t.Fatalf("HasAttrInRect(%v, %d) = %v, want %v", r, target, got, want)
			}
			if got := cmStr.HasAttrInRect(r[0], r[1], r[2], r[3], target); got != want {
				t.Fatalf("InitString HasAttrInRect(%v, %d) = %v, want %v", r, target, got, want)
			}
		}
	}
}

func TestChunkMapFillRowAndFillColumnCrossRooms(t *testing.T) {
	raw := buildTestChunkMap(t, 4)
	raw[0*ChunkGridW+0] = 1
	raw[0*ChunkGridW+1] = 2
	raw[1*ChunkGridW+0] = 3
	raw[1*ChunkGridW+1] = 4

	var cm ChunkMap
	cm.Init(raw)

	// FillRow spanning negative X, room (0,0), room (1,0), and empty room (2,0).
	var row [64]uint16
	for _, startTX := range []int16{-4, 0, 17, 48} {
		for _, ty := range []int16{-1, 0, 23, 24, 47, 50} {
			cm.FillRow(&row, startTX, ty)
			for i := int16(0); i < 64; i++ {
				tx := startTX + i
				slot := uint16(tx) & 63
				want := cm.CellAt(int(tx), int(ty))
				if row[slot] != want {
					t.Fatalf("FillRow(startTX=%d, ty=%d) at tx=%d slot=%d got 0x%04X, want 0x%04X",
						startTX, ty, tx, slot, row[slot], want)
				}
			}
		}
	}

	// FillColumn spanning negative Y, room (*,0), room (*,1), and empty room (*,2).
	var col [32]uint16
	for _, tx := range []int16{-1, 0, 31, 32, 63, 70} {
		for _, startTY := range []int16{-5, 0, 12, 24, 40} {
			cm.FillColumn(&col, tx, startTY)
			for i := int16(0); i < 32; i++ {
				ty := startTY + i
				slot := uint16(ty) & 31
				want := cm.CellAt(int(tx), int(ty))
				if col[slot] != want {
					t.Fatalf("FillColumn(tx=%d, startTY=%d) at ty=%d slot=%d got 0x%04X, want 0x%04X",
						tx, startTY, ty, slot, col[slot], want)
				}
			}
		}
	}
}

func TestChunkMapInitPanicsOnInvalidSize(t *testing.T) {
	mustPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("%s did not panic", name)
			}
		}()
		fn()
	}
	var cm ChunkMap
	mustPanic("short buffer", func() { cm.Init(make([]byte, ChunkGridBytes-1)) })
	mustPanic("misaligned chunk tail", func() { cm.Init(make([]byte, ChunkGridBytes+10)) })
	mustPanic("short string", func() { cm.InitString("short") })
}

func TestScroller2DChunkStreaming(t *testing.T) {
	raw := buildTestChunkMap(t, 4)
	raw[0*ChunkGridW+0] = 1
	raw[0*ChunkGridW+1] = 2
	raw[1*ChunkGridW+0] = 3
	raw[1*ChunkGridW+1] = 4

	var cm ChunkMap
	cm.Init(raw)

	var sc Scroller2D
	sc.Reset(chibiten.PlaneA, 30, 15)
	sc.FillFullChunk(nil, &cm, 20, 16)
	if !sc.Inited || sc.LastTX != 20 || sc.LastTY != 16 {
		t.Fatalf("FillFullChunk state = (%v, %d, %d)", sc.Inited, sc.LastTX, sc.LastTY)
	}
	dC, dR := sc.SyncCenterChunk(nil, &cm, 23, 18)
	if dC != 3 || dR != 2 {
		t.Fatalf("SyncCenterChunk(+3,+2) got (%d,%d)", dC, dR)
	}
	dC, dR = sc.SyncCenterChunk(nil, &cm, 21, 15)
	if dC != -2 || dR != -3 {
		t.Fatalf("SyncCenterChunk(-2,-3) got (%d,%d)", dC, dR)
	}
}

func TestStrictHardwareGoCheckAndBuildChunkMap(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(wd)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./tilemap"); err != nil {
		t.Fatalf("chibiten check ./tilemap failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module chunkmapcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/tilemap"
)

type game struct {
	sc  tilemap.Scroller2D
	cm  tilemap.ChunkMap
	cam tilemap.Camera2D
	tx  int16
	ty  int16
}

var g game
var rawMap [tilemap.ChunkGridBytes + tilemap.ChunkStride]byte

func (g *game) Step(scr *chibiten.Screen) error {
	if !g.sc.Inited {
		rawMap[0] = 1
		g.cm.Init(rawMap[:])
		g.sc.Reset(chibiten.PlaneA, 30, 15)
		g.sc.FillFullChunk(scr, &g.cm, 16, 12)
	}
	w, h := g.cm.Bounds()
	if w > 0 && h > 0 {
		_ = g.cm.CellAt(int(g.tx), int(g.ty))
		_ = g.cm.AttrAt(int(g.tx), int(g.ty))
		_ = g.cm.HasAttrInRect(int(g.tx), int(g.ty), int(g.tx)+2, int(g.ty)+3, 1)
	}
	_, _ = g.sc.SyncCenterChunk(scr, &g.cm, g.tx+1, g.ty)
	scr.Commit()
	return nil
}

func (g *game) Layout(w, h int) (int, int) { return 320, 224 }

func main() {
	_ = chibiten.RunFrame(&g)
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
		Title:  "CHUNKMAP TEST",
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build Mega Drive failed:\n%v", err)
	}

	// Verify ChunkMap hot paths emit zero software div/mod/mul and zero byteAt/chunkBaseOffset calls.
	hotSuffixes := []string{
		"ChunkMap).AttrAt",
		"ChunkMap).CellAt",
		"ChunkMap).HasAttrInRect",
		"ChunkMap).FillColumn",
		"ChunkMap).FillRow",
	}
	foundHot := make(map[string]bool, len(hotSuffixes))
	for _, unit := range res.Program.Units {
		for _, fn := range unit.Funcs {
			matched := ""
			for _, suffix := range hotSuffixes {
				if strings.HasSuffix(fn.Name, suffix) {
					matched = suffix
					break
				}
			}
			if matched == "" {
				continue
			}
			foundHot[matched] = true
			for _, blk := range fn.Blocks {
				for _, v := range blk.Instrs {
					switch v.Op {
					case ir.OpDiv, ir.OpMod, ir.OpMul:
						t.Errorf("%s emitted forbidden arithmetic op %s (must use LUT/shifts)", fn.Name, v.Op)
					case ir.OpCall:
						if strings.Contains(v.AuxSymbol, "byteAt") || strings.Contains(v.AuxSymbol, "chunkBaseOffset") {
							t.Errorf("%s emitted non-inlined helper call %s", fn.Name, v.AuxSymbol)
						}
					}
				}
			}
		}
	}
	for _, suffix := range hotSuffixes {
		if !foundHot[suffix] {
			t.Errorf("expected compiled IR function matching %q", suffix)
		}
	}

	// Verify chunkRowDiv24 and chunkRowMod24 live in ROM (.rodata), adding zero WRAM/BSS.
	foundDiv24, foundMod24 := false, false
	for name, sym := range res.CompiledUnit.Symbols {
		if strings.HasSuffix(name, "chunkRowDiv24") {
			foundDiv24 = true
			if sym.Section != m68k.SecRodata {
				t.Errorf("%s placed in section %v, want SecRodata", name, sym.Section)
			}
		}
		if strings.HasSuffix(name, "chunkRowMod24") {
			foundMod24 = true
			if sym.Section != m68k.SecRodata {
				t.Errorf("%s placed in section %v, want SecRodata", name, sym.Section)
			}
		}
	}
	if !foundDiv24 || !foundMod24 {
		t.Errorf("expected chunkRowDiv24 (%v) and chunkRowMod24 (%v) symbols in compiled unit", foundDiv24, foundMod24)
	}
}
