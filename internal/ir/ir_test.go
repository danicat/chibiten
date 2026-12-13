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

package ir

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func writeTestModule(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	goMod := "module irtestgame\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	for name, src := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func writeInternalTestPkg(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	dir, err := os.MkdirTemp(root, ".testpkg-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(dir)
	})
	for name, src := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func findFunc(u *CPUUnit, suffix string) *Func {
	for _, fn := range u.Funcs {
		if fn.Name == suffix || strings.HasSuffix(fn.Name, suffix) {
			return fn
		}
	}
	return nil
}

func findGlobal(list []*Global, suffix string) *Global {
	for _, g := range list {
		if g.Name == suffix || strings.HasSuffix(g.Name, suffix) {
			return g
		}
	}
	return nil
}

func countOp(fn *Func, op OpKind) int {
	n := 0
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == op {
				n++
			}
		}
	}
	return n
}

func TestLayout2ByteAlignmentM68kVsSH2(t *testing.T) {
	packed := StructType("PackedMix", []Field{
		{Name: "a", Type: U8Type},
		{Name: "b", Type: U16Type},
		{Name: "c", Type: U8Type},
		{Name: "d", Type: U32Type},
		{Name: "p", Type: PtrType(U8Type)},
		{Name: "tail", Type: U8Type},
	})

	// On 68000: a@0 (1B), b@2 (2B), c@4 (1B), d@6 (4B), p@10 (4B), tail@14 (1B) -> padded to 16, align 2.
	if packed.Align != 2 {
		t.Fatalf("expected M68k Align=2, got %d", packed.Align)
	}
	wantM68kOffsets := []uint32{0, 2, 4, 6, 10, 14}
	for i, want := range wantM68kOffsets {
		if packed.Fields[i].Offset != want {
			t.Fatalf("M68k field %s offset = %d, want %d", packed.Fields[i].Name, packed.Fields[i].Offset, want)
		}
	}
	if packed.Size != 16 {
		t.Fatalf("M68k struct size = %d, want 16", packed.Size)
	}

	// Array stride of struct with trailing byte must pad each element to even boundary.
	arr := ArrayType(StructType("OddTail", []Field{
		{Name: "x", Type: U16Type},
		{Name: "tag", Type: U8Type},
	}), 4)
	if arr.Elem.Size != 4 || arr.Size != 16 {
		t.Fatalf("expected padded OddTail size 4 and [4]OddTail size 16, got elem=%d arr=%d", arr.Elem.Size, arr.Size)
	}

	// [32]byte tile must stay exactly 32 bytes (byte stride 1).
	tile := ArrayType(U8Type, 32)
	if tile.Size != 32 || tile.Align != 1 {
		t.Fatalf("expected [32]byte size=32 align=1, got size=%d align=%d", tile.Size, tile.Align)
	}

	// On SH-2: 32-bit fields require 4-byte alignment.
	LayoutType(ArchSH2Master, packed)
	if packed.Align != 4 {
		t.Fatalf("expected SH2 Align=4, got %d", packed.Align)
	}
	wantSH2Offsets := []uint32{0, 2, 4, 8, 12, 16}
	for i, want := range wantSH2Offsets {
		if packed.Fields[i].Offset != want {
			t.Fatalf("SH2 field %s offset = %d, want %d", packed.Fields[i].Name, packed.Fields[i].Offset, want)
		}
	}
	if packed.Size != 20 {
		t.Fatalf("SH2 struct size = %d, want 20", packed.Size)
	}

	// LayoutUnit rejects forced odd multi-byte field offset on M68k.
	badStruct := &Type{
		Kind: TypeStruct,
		Name: "Broken",
		Fields: []Field{
			{Name: "a", Type: U8Type, Offset: 0},
			{Name: "b", Type: U16Type, Offset: 1},
		},
	}
	if err := validateTypeAlignment(ArchM68k, badStruct); err == nil {
		t.Fatal("expected validateTypeAlignment error for odd-aligned uint16 field on ArchM68k")
	}
}

func TestLowerChibitenGameAndDevirtualization(t *testing.T) {
	root := repoRoot(t)
	dir := writeInternalTestPkg(t, root, map[string]string{
		"main.go": `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
)

type BallGame struct {
	x fixed.Q16_16
	y fixed.Q8_8
}

var (
	game      BallGame
	roPalette = [4]uint16{0x000, 0x0EE, 0xE00, 0x00E}
	rwCounter uint16 = 7
	bssTicks  uint32
	initOrderLog uint16
	errPaused error = chibiten.StaticError("paused")
)

func init() {
	initOrderLog = 42
}

func (g *BallGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return md.ScreenWidth, md.ScreenHeight
}

func (g *BallGame) Update() error {
	bssTicks++
	rwCounter++
	g.x = g.x.Add(fixed.FromFloat(1.5))
	g.y = g.y.Add(fixed.FromFloat16(0.5))
	if input.JustPressed(0, input.BtnStart) {
		return errPaused
	}
	return nil
}

func (g *BallGame) Draw(screen *chibiten.Screen) {
	screen.SetPaletteColor(0, 1, uint8(roPalette[1]&0x7), 7, 7)
	var tile [32]byte
	tile[0] = 0x11
	screen.LoadTile(1, tile)
	screen.SetSprite(0, int16(g.x.Int()), g.y.Int(), 1, 1, 1, 0, false, false, false)
	screen.Commit()
}

func main() {
	_ = reg.Read16(md.VDPControl)
	_ = chibiten.Run(&game)
}
`,
	})

	prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}
	if len(prog.Units) != 1 || prog.Units[0].Arch != ArchM68k {
		t.Fatalf("expected 1 ArchM68k CPUUnit, got %+v", prog.Units)
	}
	unit := prog.Units[0]
	if len(prog.Mailboxes) != 0 {
		t.Fatalf("expected 0 mailboxes in Milestone 1, got %d", len(prog.Mailboxes))
	}

	// Verify entry wrapper invokes init before main.main.
	if unit.Entry == nil || len(unit.InitFuncs) == 0 {
		t.Fatalf("expected InitFuncs and Entry startup wrapper, got Entry=%v InitFuncs=%d", unit.Entry, len(unit.InitFuncs))
	}
	if unit.Entry.Name != "__chibiten_start" {
		t.Fatalf("expected Entry=__chibiten_start, got %s", unit.Entry.Name)
	}

	// Verify segment separation: .rodata vs .data vs .bss.
	roPal := findGlobal(unit.Rodata, ".roPalette")
	if roPal == nil || !roPal.ReadOnly || roPal.Segment() != SegRodata {
		t.Fatalf("expected roPalette in Rodata (SegRodata), got %+v", roPal)
	}
	if got := binary.BigEndian.Uint16(roPal.InitData[2:4]); got != 0x00EE {
		t.Fatalf("roPalette[1] InitData = 0x%04X, want 0x00EE", got)
	}

	rwCtr := findGlobal(unit.Globals, ".rwCounter")
	if rwCtr == nil || rwCtr.Segment() != SegData {
		t.Fatalf("expected rwCounter in SegData, got %+v", rwCtr)
	}
	if got := binary.BigEndian.Uint16(rwCtr.InitData); got != 7 {
		t.Fatalf("rwCounter InitData = %d, want 7", got)
	}

	bss := findGlobal(unit.Globals, ".bssTicks")
	if bss == nil || bss.Segment() != SegBSS {
		t.Fatalf("expected bssTicks in SegBSS, got %+v", bss)
	}

	// Verify static interface devirtualization inside chibiten.Run.
	runFn := findFunc(unit, "github.com/danicat/chibiten.Run")
	if runFn == nil {
		t.Fatal("expected chibiten.Run to be lowered")
	}
	if countOp(runFn, OpCallIndirect) != 0 {
		t.Fatalf("expected zero dynamic OpCallIndirect in chibiten.Run, got %d", countOp(runFn, OpCallIndirect))
	}
	var callsLayout, callsUpdate, callsDraw bool
	for _, b := range runFn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpCall {
				if strings.Contains(v.AuxSymbol, "BallGame).Layout") {
					callsLayout = true
					if len(v.Args) < 1 || v.Args[0].Type.Kind != TypePtr || v.Args[0].Type.Elem == nil || v.Args[0].Type.Elem.Kind != TypeStruct {
						t.Fatalf("expected *BallGame receiver on Layout, got %v", v.Args[0].Type)
					}
				}
				if strings.Contains(v.AuxSymbol, "BallGame).Update") {
					callsUpdate = true
					if len(v.Args) < 1 || v.Args[0].Type.Kind != TypePtr || v.Args[0].Type.Elem == nil || v.Args[0].Type.Elem.Kind != TypeStruct {
						t.Fatalf("expected *BallGame receiver on Update, got %v", v.Args[0].Type)
					}
				}
				if strings.Contains(v.AuxSymbol, "BallGame).Draw") {
					callsDraw = true
					if len(v.Args) < 1 || v.Args[0].Type.Kind != TypePtr || v.Args[0].Type.Elem == nil || v.Args[0].Type.Elem.Kind != TypeStruct {
						t.Fatalf("expected *BallGame receiver on Draw, got %v", v.Args[0].Type)
					}
				}
			}
		}
	}
	if !callsLayout || !callsUpdate || !callsDraw {
		t.Fatalf("expected devirtualized calls to BallGame.Layout/Update/Draw in chibiten.Run; dump:\n%s", runFn.Format())
	}

	// Verify OptimizeProgram succeeds and leaves MMIO/CPU ops intact.
	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram failed: %v", err)
	}
	validateUnit(t, unit)
	mainFn := findFunc(unit, ".main")
	if mainFn == nil || countOp(mainFn, OpMMIOLoad) != 1 {
		t.Fatalf("expected unused reg.Read16 in main.main to stay un-eliminated; got %v", mainFn)
	}
	if unit.StackBytes == 0 || unit.StackBytes >= 65536 {
		t.Fatalf("unexpected StackBytes estimate: %d", unit.StackBytes)
	}
}

func TestLowerMMIOIntrinsicsFixedFoldAndControlFlow(t *testing.T) {
	root := repoRoot(t)
	dir := writeInternalTestPkg(t, root, map[string]string{
		"main.go": `package main

import (
	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
)

var (
	foldedGlobal16 = fixed.FromFloat(1.5)
	foldedGlobal8  = fixed.FromFloat16(-0.25)
	negFolded      = -fixed.FromFloat(2.0)
	strMsg         = "SEGA"
	sumOut         int32
)

func addLeaf(a, b int32) int32 {
	return a + b
}

func multiRet(x int16) (int16, bool, error) {
	if x < 0 {
		return 0, false, md.ErrOutOfRange()
	}
	return x + 1, true, nil
}

func helperSwitch(k int16) int16 {
	switch k {
	case 1:
		return 10
	case 2:
		return 20
	default:
		return 30
	}
}

func helperLoop() int32 {
	arr := [4]int32{1, 2, 3, 4}
	s := arr[1:4]
	var acc int32
	for _, v := range s {
		acc += v
	}
	for i := range 3 {
		acc += int32(i)
	}
	return acc
}

func main() {
	reg.DisableInterrupts()
	b := reg.Read8(0xA10001)
	reg.Write8(0xC00011, b|0x9F)
	reg.Nop()
	w := reg.Read16(0xC00004)
	reg.Write16(0xC00004, w)
	md.VDPRegWrite(0, uint8(w&0x0F))
	l := reg.Read32(0x000000)
	reg.Write32(0xC00004, l)
	reg.WaitVBlank()
	reg.EnableInterrupts()

	_, okRet, mrErr := multiRet(5)
	if !okRet || mrErr == dma.ErrInvalidSize {
		sumOut = -1
	}

	f1 := fixed.FromFloat(1.5)
	f2 := fixed.FromFloat(2.25)
	dead := addLeaf(10, 20) * 3
	_ = dead
	fn := func(v int32) int32 { return v + 5 }
	sumOut += int32(f1.Add(f2)) + int32(foldedGlobal8) + int32(helperSwitch(2)) + helperLoop() + fn(1)
}
`,
		"err.go": `package main
`,
	})

	// Replace md.ErrOutOfRange with a local StaticError since md doesn't export ErrOutOfRange.
	mainSrc, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	patched := strings.ReplaceAll(string(mainSrc), "md.ErrOutOfRange()", `dmaErr`)
	patched = strings.ReplaceAll(patched, `"github.com/danicat/chibiten/internal/hal/md"`, "\"github.com/danicat/chibiten/internal/hal/dma\"\n\t\"github.com/danicat/chibiten/internal/hal/md\"")
	patched = strings.ReplaceAll(patched, "dmaErr", "dma.ErrInvalidSize")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(patched), 0o644); err != nil {
		t.Fatal(err)
	}

	prog, err := LoadAndLower(LowerConfig{Dir: dir, AllFuncs: true}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}
	unit := prog.Units[0]

	// Check compile-time folded fixed globals in .rodata.
	g16 := findGlobal(unit.Rodata, ".foldedGlobal16")
	if g16 == nil || int32(binary.BigEndian.Uint32(g16.InitData)) != 98304 {
		t.Fatalf("foldedGlobal16 = %+v, want 98304 (1.5 in Q16_16)", g16)
	}
	g8 := findGlobal(unit.Rodata, ".foldedGlobal8")
	if g8 == nil || int16(binary.BigEndian.Uint16(g8.InitData)) != -64 {
		t.Fatalf("foldedGlobal8 = %+v, want -64 (-0.25 in Q8_8)", g8)
	}
	gNeg := findGlobal(unit.Rodata, ".negFolded")
	if gNeg == nil || int32(binary.BigEndian.Uint32(gNeg.InitData)) != -131072 {
		t.Fatalf("negFolded = %+v, want -131072 (-2.0 in Q16_16)", gNeg)
	}

	// Check multi-return signature (int16, bool, error -> I16, Bool, I32).
	mrFn := findFunc(unit, ".multiRet")
	if mrFn == nil || len(mrFn.Results) != 3 {
		t.Fatalf("expected 3 results on multiRet, got %+v", mrFn)
	}
	if mrFn.Results[0] != I16Type || mrFn.Results[1] != BoolType || mrFn.Results[2] != I32Type {
		t.Fatalf("unexpected multiRet result types: %+v", mrFn.Results)
	}

	// Optimize and verify MMIO preservation + constant folding + inlining + DCE.
	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram failed: %v", err)
	}
	validateUnit(t, unit)

	mainFn := findFunc(unit, ".main")
	if mainFn == nil {
		t.Fatal("missing main.main")
	}

	// Expect all 6 distinct reg intrinsic OpKinds lowered directly (no OpCall to reg.*).
	if countOp(mainFn, OpDisableIRQ) != 1 {
		t.Errorf("expected 1 OpDisableIRQ, got %d", countOp(mainFn, OpDisableIRQ))
	}
	if countOp(mainFn, OpEnableIRQ) != 1 {
		t.Errorf("expected 1 OpEnableIRQ, got %d", countOp(mainFn, OpEnableIRQ))
	}
	if countOp(mainFn, OpNop) != 1 {
		t.Errorf("expected 1 OpNop, got %d", countOp(mainFn, OpNop))
	}
	if countOp(mainFn, OpWaitVBlank) != 1 {
		t.Errorf("expected 1 OpWaitVBlank, got %d", countOp(mainFn, OpWaitVBlank))
	}
	if countOp(mainFn, OpMMIOLoad) != 3 {
		t.Errorf("expected 3 OpMMIOLoad (8/16/32), got %d", countOp(mainFn, OpMMIOLoad))
	}
	// 3 direct Write8/16/32 + 1 inlined md.VDPRegWrite -> total 4 OpMMIOStore!
	if countOp(mainFn, OpMMIOStore) != 4 {
		t.Errorf("expected 4 OpMMIOStore (including inlined md.VDPRegWrite), got %d\n%s", countOp(mainFn, OpMMIOStore), mainFn.Format())
	}

	// Expect tiny leaf helpers (fixed.Q16_16.Add, md.VDPRegWrite, addLeaf, helperSwitch) to be inlined!
	for _, b := range mainFn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpCall && (strings.Contains(v.AuxSymbol, "addLeaf") || strings.Contains(v.AuxSymbol, "VDPRegWrite") || strings.Contains(v.AuxSymbol, "Q16_16).Add") || strings.Contains(v.AuxSymbol, "helperSwitch")) {
				t.Errorf("expected tiny helper %s to be inlined into main.main", v.AuxSymbol)
			}
		}
	}

	// Expect constant folding of f1.Add(f2) + helperSwitch(2): (98304 + 147456) + 20 = 245780.
	foundFolded := false
	for _, b := range mainFn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpConstInt && v.AuxInt == 245780 {
				foundFolded = true
			}
		}
	}
	if !foundFolded {
		t.Errorf("expected constant-folded 245760 + helperSwitch(2)=20 = 245780 inside main.main:\n%s", mainFn.Format())
	}
}

func TestOptPassesUnit(t *testing.T) {
	fn := &Func{Name: "opt_unit"}
	b := fn.NewBlock("entry")
	c1 := b.ConstInt(I32Type, 10)
	c2 := b.ConstInt(I32Type, 20)
	sum := b.NewValue(OpAdd, I32Type, c1, c2)
	mul := b.NewValue(OpMul, I32Type, sum, b.ConstInt(I32Type, 2))
	cp := b.NewValue(OpCopy, I32Type, mul)
	// Dead pure computation must be eliminated by DCE.
	deadMul := b.NewValue(OpMul, I32Type, cp, b.ConstInt(I32Type, 99))
	_ = deadMul
	// MMIO load with unused result must NOT be eliminated.
	_ = b.NewValue(OpMMIOLoad, U16Type, b.ConstInt(U32Type, 0xC00004))

	// Constant-false branch must fold to TermJump(elseBlk) and prune thenBlk.
	cond := b.NewValue(OpCmp, BoolType, b.ConstInt(I32Type, 1), b.ConstInt(I32Type, 2))
	cond.AuxCond = CondEQ
	thenBlk := fn.NewBlock("dead_then")
	thenBlk.Term = Terminator{Kind: TermRet, Results: []*Value{thenBlk.ConstInt(I32Type, 999)}}
	elseBlk := fn.NewBlock("live_else")
	elseBlk.Term = Terminator{Kind: TermRet, Results: []*Value{cp}}
	b.Term = Terminator{Kind: TermIf, Cond: cond, Then: thenBlk, Else: elseBlk}

	unit := &CPUUnit{Name: "test", Arch: ArchM68k, Entry: fn, Funcs: []*Func{fn}}
	if err := OptimizeUnit(unit); err != nil {
		t.Fatalf("OptimizeUnit failed: %v", err)
	}

	if len(fn.Blocks) != 1 {
		t.Fatalf("expected unreachable block pruned and linear block merged to 1 block, got %d:\n%s", len(fn.Blocks), fn.Format())
	}
	if countOp(fn, OpMMIOLoad) != 1 {
		t.Fatalf("expected side-effecting OpMMIOLoad preserved")
	}
	if countOp(fn, OpCopy) != 0 {
		t.Fatalf("expected OpCopy removed by copy propagation")
	}
	if countOp(fn, OpMul) != 0 || countOp(fn, OpAdd) != 0 {
		t.Fatalf("expected dead/constant arithmetic folded and eliminated:\n%s", fn.Format())
	}
	ret := fn.Blocks[0].Term
	if ret.Kind != TermRet || len(ret.Results) != 1 || ret.Results[0].Op != OpConstInt || ret.Results[0].AuxInt != 60 {
		t.Fatalf("expected return constant 60, got %+v\n%s", ret, fn.Format())
	}
}

func TestLowerRejectsAmbiguousInterface(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `package main

type Actor interface {
	Tick()
}

type Hero struct{}
func (*Hero) Tick() {}

type Enemy struct{}
func (*Enemy) Tick() {}

func step(a Actor) {
	a.Tick()
}

func main() {
	var h Hero
	var e Enemy
	step(&h)
	step(&e)
}
`,
	})
	if _, err := LoadAndLower(LowerConfig{Dir: dir}, "."); err == nil {
		t.Fatal("expected LoadAndLower to fail on ambiguous multi-implementation interface")
	}
}

func TestLowerFullEngineAndHALCoverage(t *testing.T) {
	root := repoRoot(t)
	dir := writeInternalTestPkg(t, root, map[string]string{
		"main.go": `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/hal/dma"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/sram"
)

type FullGame struct {
	pos fixed.Q16_16
	vel fixed.Q8_8
}

var (
	fullGame = FullGame{}
	sramBuf  [16]byte
)

func (g *FullGame) Layout(w, h int) (int, int) {
	return md.ScreenWidth, md.ScreenHeight
}

func (g *FullGame) Update() error {
	pad := input.PadState(0)
	if pad&input.BtnRight != 0 {
		g.pos = g.pos.Mul(fixed.FromFloat(1.25)).Div(fixed.FromInt(2))
		g.vel = g.vel.Mul(fixed.FromFloat16(0.5)).Div(fixed.FromInt16(1))
	}
	if input.JustPressed(0, input.BtnA) {
		audio.SetPSGTone(0, 200, 12)
		audio.SetPSGNoise(3, 8)
	}
	if input.JustReleased(0, input.BtnB) {
		audio.SilenceAll()
	}
	regPool := dma.NewRegion(0xFF1000, 1024, 2, dma.TargetMDVRAM, false)
	_, err := regPool.Alloc(32)
	if err != nil {
		return err
	}
	var ops dma.M68kCacheOps
	ops.Clean(0xFF1000, 32)
	ops.Invalidate(0xFF1000, 32)
	var tmp [16]byte
	_ = sram.Read(0, tmp[:])
	copy(sramBuf[:], tmp[:])
	_ = sram.Write(0, sramBuf[:])
	return nil
}

func (g *FullGame) Draw(screen *chibiten.Screen) {
	screen.ClearSprites()
	screen.SetTile(chibiten.PlaneA, 1, 2, 3, 0, false, false, true)
	screen.SetScroll(chibiten.PlaneA, 4, -2)
	screen.SetWindow(false, 4, false, 2)
	screen.SetBackdrop(0, 0)
	screen.Commit()
}

func main() {
	_ = chibiten.Run(&fullGame)
}
`,
	})
	prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower full HAL/engine coverage failed: %v", err)
	}
	validateUnit(t, prog.Units[0])
	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram full HAL/engine coverage failed: %v", err)
	}
	validateUnit(t, prog.Units[0])
}

func validateUnit(t *testing.T, u *CPUUnit) {
	t.Helper()
	if u.Entry == nil {
		t.Fatal("validateUnit: Entry is nil")
	}
	funcMap := make(map[string]*Func, len(u.Funcs))
	for _, fn := range u.Funcs {
		funcMap[fn.Name] = fn
	}
	if funcMap[u.Entry.Name] == nil {
		t.Fatalf("validateUnit: Entry %s missing from Funcs", u.Entry.Name)
	}
	if u.HBlankSymbol != "" && funcMap[u.HBlankSymbol] == nil {
		t.Fatalf("validateUnit: HBlankSymbol %s missing from Funcs", u.HBlankSymbol)
	}
	globalMap := make(map[string]*Global, len(u.Globals)+len(u.Rodata))
	for _, g := range u.Globals {
		globalMap[g.Name] = g
	}
	for _, g := range u.Rodata {
		globalMap[g.Name] = g
	}

	for _, fn := range u.Funcs {
		for _, r := range fn.Results {
			if r.IsAggregate() || r.Size > 4 {
				t.Fatalf("validateUnit: %s has non-scalar result %s", fn.Name, r.String())
			}
		}
		if len(fn.Blocks) == 0 {
			t.Fatalf("validateUnit: %s has no basic blocks", fn.Name)
		}
		if len(fn.Blocks[0].Params) != 0 {
			t.Fatalf("validateUnit: %s entry block has %d params", fn.Name, len(fn.Blocks[0].Params))
		}
		blkSet := make(map[*BasicBlock]bool, len(fn.Blocks))
		valSet := make(map[*Value]bool)
		for _, b := range fn.Blocks {
			blkSet[b] = true
			for _, p := range b.Params {
				valSet[p] = true
			}
			for _, v := range b.Instrs {
				valSet[v] = true
			}
		}
		for _, b := range fn.Blocks {
			for _, v := range b.Instrs {
				if v.Type == nil {
					t.Fatalf("validateUnit: %s %s has nil Type", fn.Name, v.String())
				}
				if v.Type.Kind != TypeVoid && v.Type.Kind != TypeTuple && (v.Type.IsAggregate() || v.Type.Size > 4) {
					t.Fatalf("validateUnit: %s %s (%s) produces non-scalar SSA value type %s", fn.Name, v.String(), v.Op.String(), v.Type.String())
				}
				for _, a := range v.Args {
					if !valSet[a] {
						t.Fatalf("validateUnit: %s %s references unknown/pruned arg %v", fn.Name, v.String(), a)
					}
				}
				switch v.Op {
				case OpAddrLocal:
					if v.AuxInt < 0 || int(v.AuxInt) >= len(fn.Locals) {
						t.Fatalf("validateUnit: %s %s invalid LocalSlot %d", fn.Name, v.String(), v.AuxInt)
					}
				case OpParam, OpParamAddr:
					if v.AuxInt < 0 || int(v.AuxInt) >= len(fn.Params) {
						t.Fatalf("validateUnit: %s %s invalid Param index %d", fn.Name, v.String(), v.AuxInt)
					}
				case OpAddrGlobal:
					if globalMap[v.AuxSymbol] == nil {
						t.Fatalf("validateUnit: %s %s unknown global %q", fn.Name, v.String(), v.AuxSymbol)
					}
				case OpCall:
					callee := funcMap[v.AuxSymbol]
					if callee == nil {
						t.Fatalf("validateUnit: %s %s unknown callee %q", fn.Name, v.String(), v.AuxSymbol)
					}
					if len(v.Args) != len(callee.Params) {
						t.Fatalf("validateUnit: %s %s call %s arg count %d != param count %d", fn.Name, v.String(), callee.Name, len(v.Args), len(callee.Params))
					}
					for i, p := range callee.Params {
						argT := v.Args[i].Type
						if p.Type.IsAggregate() {
							if argT.Kind != TypePtr || argT.Elem == nil || argT.Elem.Kind != p.Type.Kind || argT.Elem.Size != p.Type.Size {
								t.Fatalf("validateUnit: %s call %s agg param %d expected *%s, got %s", fn.Name, callee.Name, i, p.Type.String(), argT.String())
							}
						} else if p.Type.Kind == TypePtr {
							if argT.Kind != TypePtr || argT.Elem == nil || p.Type.Elem == nil || argT.Elem.Kind != p.Type.Elem.Kind || argT.Elem.Size != p.Type.Elem.Size {
								t.Fatalf("validateUnit: %s call %s ptr param %d expected %s, got %s", fn.Name, callee.Name, i, p.Type.String(), argT.String())
							}
						} else if argT.Size != p.Type.Size {
							t.Fatalf("validateUnit: %s call %s param %d size mismatch: want %s, got %s", fn.Name, callee.Name, i, p.Type.String(), argT.String())
						}
					}
				case OpBoundsCheck:
					if len(v.Args) != 2 || v.Args[0].Type != U32Type || v.Args[1].Type != U32Type {
						t.Fatalf("validateUnit: %s %s OpBoundsCheck expects two U32 args", fn.Name, v.String())
					}
				case OpMMIOLoad:
					if v.Type.Size != 1 && v.Type.Size != 2 && v.Type.Size != 4 {
						t.Fatalf("validateUnit: %s %s OpMMIOLoad invalid width %d", fn.Name, v.String(), v.Type.Size)
					}
				case OpMMIOStore:
					if len(v.Args) != 2 || (v.Args[1].Type.Size != 1 && v.Args[1].Type.Size != 2 && v.Args[1].Type.Size != 4) {
						t.Fatalf("validateUnit: %s %s OpMMIOStore invalid value width", fn.Name, v.String())
					}
				case OpZX0Unpack:
					if len(v.Args) != 4 || v.Type != I32Type {
						t.Fatalf("validateUnit: %s %s OpZX0Unpack invalid shape: type=%v args=%d", fn.Name, v.String(), v.Type, len(v.Args))
					}
				case OpUFTCUnpack:
					if len(v.Args) != 6 || v.Type != VoidType {
						t.Fatalf("validateUnit: %s %s OpUFTCUnpack invalid shape: type=%v args=%d", fn.Name, v.String(), v.Type, len(v.Args))
					}
				}
			}

			switch b.Term.Kind {
			case TermNone:
				t.Fatalf("validateUnit: %s block b%d has TermNone", fn.Name, b.ID)
			case TermJump:
				if !blkSet[b.Term.Target] {
					t.Fatalf("validateUnit: %s block b%d jumps to unknown block", fn.Name, b.ID)
				}
				if len(b.Term.Args) != len(b.Term.Target.Params) {
					t.Fatalf("validateUnit: %s block b%d jump arg count %d != target params %d", fn.Name, b.ID, len(b.Term.Args), len(b.Term.Target.Params))
				}
			case TermIf:
				if !blkSet[b.Term.Then] || !blkSet[b.Term.Else] {
					t.Fatalf("validateUnit: %s block b%d TermIf target missing", fn.Name, b.ID)
				}
				if len(b.Term.Then.Params) != 0 || len(b.Term.Else.Params) != 0 {
					t.Fatalf("validateUnit: %s block b%d TermIf targets must have 0 params", fn.Name, b.ID)
				}
			case TermSwitch:
				for _, c := range b.Term.Cases {
					if !blkSet[c.Target] || len(c.Target.Params) != 0 {
						t.Fatalf("validateUnit: %s block b%d TermSwitch case target invalid", fn.Name, b.ID)
					}
				}
				if b.Term.Default != nil && (!blkSet[b.Term.Default] || len(b.Term.Default.Params) != 0) {
					t.Fatalf("validateUnit: %s block b%d TermSwitch default target invalid", fn.Name, b.ID)
				}
			case TermRet:
				if len(b.Term.Results) != len(fn.Results) {
					t.Fatalf("validateUnit: %s block b%d ret count %d != func results %d", fn.Name, b.ID, len(b.Term.Results), len(fn.Results))
				}
			}
			for _, a := range termArgValues(&b.Term) {
				if !valSet[a] {
					t.Fatalf("validateUnit: %s block b%d terminator references pruned value %v", fn.Name, b.ID, a)
				}
			}
		}
	}
}

func TestLowerStringDataAddr(t *testing.T) {
	root := repoRoot(t)
	dir := writeInternalTestPkg(t, root, map[string]string{
		"main.go": `package main

import "github.com/danicat/chibiten/internal/hal/reg"

const constPayload = "CONST_DATA"

var (
	globalStr   = "GLOBAL_DATA"
	strTable    = [2]string{"ROW_ZERO", "ROW_ONE"}
	outAddrs    [7]uint32
)

type holder struct {
	tag uint16
	buf string
}

func getStr(sel uint8) string {
	if sel == 0 {
		return "RET_ZERO"
	}
	return "RET_ONE"
}

func literalStringAddr() uint32 {
	return reg.StringDataAddr("LIT_DATA") + reg.StringDataAddr(constPayload) + reg.StringDataAddr("")
}

func useStrings(idx uint8) {
	localStr := "LOCAL_DATA"
	h := holder{tag: 1, buf: "FIELD_DATA"}
	outAddrs[0] = literalStringAddr()
	outAddrs[1] = reg.StringDataAddr(constPayload)
	outAddrs[2] = reg.StringDataAddr(globalStr)
	outAddrs[3] = reg.StringDataAddr(strTable[idx&1])
	outAddrs[4] = reg.StringDataAddr(localStr)
	outAddrs[5] = reg.StringDataAddr(h.buf)
	outAddrs[6] = reg.StringDataAddr("")
	_ = reg.StringDataAddr(getStr(idx))
}

func main() {
	useStrings(1)
}
`,
	})

	prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}
	litFn := findFunc(prog.Units[0], ".literalStringAddr")
	if litFn == nil {
		t.Fatal("missing literalStringAddr function before optimization")
	}
	for _, l := range litFn.Locals {
		if strings.HasPrefix(l.Name, "__str") {
			t.Fatalf("unexpected stack temp local %q allocated for string literal in StringDataAddr", l.Name)
		}
	}
	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram failed: %v", err)
	}
	unit := prog.Units[0]
	validateUnit(t, unit)

	// useStrings has a single call site in main, so it may be inlined into main.
	// Verify the lowered code is still present and zero calls to reg.StringDataAddr remain.
	mainFn := findFunc(unit, ".main")
	if mainFn == nil {
		t.Fatal("missing main function")
	}
	for _, fn := range unit.Funcs {
		for _, b := range fn.Blocks {
			for _, v := range b.Instrs {
				if v.Op == OpCall && strings.Contains(v.AuxSymbol, "StringDataAddr") {
					t.Fatalf("expected reg.StringDataAddr to be lowered as intrinsic, found OpCall %s in %s", v.AuxSymbol, fn.Name)
				}
			}
		}
	}
	// Verify literal/const payloads live in .rodata.
	for _, want := range []string{"LIT_DATA", "CONST_DATA", "GLOBAL_DATA", "ROW_ZERO", "ROW_ONE", "LOCAL_DATA", "FIELD_DATA"} {
		found := false
		for _, g := range unit.Rodata {
			if string(g.InitData) == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected string payload %q in .rodata", want)
		}
	}
}

func TestOptAlgebraicAndPowerOf2StrengthReduction(t *testing.T) {
	fn := &Func{
		Name: "strength_reduce",
		Params: []Param{
			{Name: "u", Type: U32Type},
			{Name: "s", Type: I32Type},
			{Name: "b", Type: U8Type},
		},
		Results: []*Type{U32Type},
	}
	entry := fn.NewBlock("entry")
	pu := entry.NewValue(OpParam, U32Type)
	pu.AuxInt = 0
	ps := entry.NewValue(OpParam, I32Type)
	ps.AuxInt = 1
	pb := entry.NewValue(OpParam, U8Type)
	pb.AuxInt = 2

	// Algebraic identities: x*1, x+0, x*0, x&(-1), x-x, x^x.
	t1 := entry.NewValue(OpMul, U32Type, pu, entry.ConstInt(U32Type, 1))
	t2 := entry.NewValue(OpAdd, U32Type, t1, entry.ConstInt(U32Type, 0))
	t3 := entry.NewValue(OpAnd, U32Type, t2, entry.ConstInt(U32Type, -1))
	z1 := entry.NewValue(OpMul, U32Type, pu, entry.ConstInt(U32Type, 0))
	z2 := entry.NewValue(OpSub, U32Type, pu, pu)
	z3 := entry.NewValue(OpXor, U32Type, pu, pu)

	// Power-of-2 strength reductions:
	// - u * 8 -> shl #3
	// - u / 16 -> shr #4
	// - u % 32 -> and #31
	// - provably non-negative int32(uint8) / 4 -> shr #2
	// - signed s * 4 -> shl #2
	uMul := entry.NewValue(OpMul, U32Type, t3, entry.ConstInt(U32Type, 8))
	uDiv := entry.NewValue(OpDiv, U32Type, uMul, entry.ConstInt(U32Type, 16))
	uMod := entry.NewValue(OpMod, U32Type, pu, entry.ConstInt(U32Type, 32))
	nn := entry.NewValue(OpConvert, I32Type, pb)
	nnDiv := entry.NewValue(OpDiv, I32Type, nn, entry.ConstInt(I32Type, 4))

	// Signed division/modulo where dividend may be negative MUST preserve OpDiv / OpMod!
	sMul := entry.NewValue(OpMul, I32Type, ps, entry.ConstInt(I32Type, 4))
	sDiv := entry.NewValue(OpDiv, I32Type, sMul, entry.ConstInt(I32Type, 8))
	sMod := entry.NewValue(OpMod, I32Type, ps, entry.ConstInt(I32Type, 8))

	sumS := entry.NewValue(OpAdd, I32Type, nnDiv, sDiv)
	sumS = entry.NewValue(OpAdd, I32Type, sumS, sMod)
	sumU := entry.NewValue(OpAdd, U32Type, uDiv, uMod)
	sumU = entry.NewValue(OpAdd, U32Type, sumU, z1)
	sumU = entry.NewValue(OpAdd, U32Type, sumU, z2)
	sumU = entry.NewValue(OpAdd, U32Type, sumU, z3)
	res := entry.NewValue(OpAdd, U32Type, sumU, entry.NewValue(OpConvert, U32Type, sumS))
	entry.Term = Terminator{Kind: TermRet, Results: []*Value{res}}

	unit := &CPUUnit{Name: "test", Arch: ArchM68k, Entry: fn, Funcs: []*Func{fn}}
	if err := OptimizeUnit(unit); err != nil {
		t.Fatalf("OptimizeUnit failed: %v", err)
	}

	if countOp(fn, OpMul) != 0 {
		t.Fatalf("expected all power-of-2 / 0 / 1 multiplies eliminated, got %d:\n%s", countOp(fn, OpMul), fn.Format())
	}
	if countOp(fn, OpSub) != 0 || countOp(fn, OpXor) != 0 {
		t.Fatalf("expected x-x and x^x eliminated:\n%s", fn.Format())
	}
	// Only sDiv should remain as OpDiv; unsigned and non-negative divisions must become OpShr.
	if countOp(fn, OpDiv) != 1 {
		t.Fatalf("expected exactly 1 remaining signed OpDiv (and 0 unsigned/non-neg OpDiv), got %d:\n%s", countOp(fn, OpDiv), fn.Format())
	}
	// Only sMod should remain as OpMod; unsigned uMod must become OpAnd.
	if countOp(fn, OpMod) != 1 {
		t.Fatalf("expected exactly 1 remaining signed OpMod (and 0 unsigned OpMod), got %d:\n%s", countOp(fn, OpMod), fn.Format())
	}
	if countOp(fn, OpShl) < 2 {
		t.Fatalf("expected >= 2 OpShl from power-of-2 multiplies:\n%s", fn.Format())
	}
	if countOp(fn, OpShr) < 2 {
		t.Fatalf("expected >= 2 OpShr from unsigned and non-negative power-of-2 divisions:\n%s", fn.Format())
	}
	if countOp(fn, OpAnd) != 1 {
		t.Fatalf("expected 1 OpAnd (u%%32 -> u&31, x&(-1) eliminated), got %d:\n%s", countOp(fn, OpAnd), fn.Format())
	}
}

func TestOptFourRoundInliningHotHelpers(t *testing.T) {
	root := repoRoot(t)
	dir := writeInternalTestPkg(t, root, map[string]string{
		"main.go": `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/internal/hal/md"
)

func fxInt(v fixed.Q16_16) int16 {
	return int16(v.Int())
}

func mulFx(a, b fixed.Q16_16) fixed.Q16_16 {
	return a.Mul(b)
}

func putSprite(s *chibiten.Screen, slot uint8, x, y int16, tile uint16) {
	if x <= -32 || x >= 320 || y <= -32 || y >= 224 {
		return
	}
	s.SetSprite(slot, x, y, tile, 2, 2, 1, false, false, false)
}

type HotGame struct {
	x fixed.Q16_16
	y fixed.Q16_16
}

func (g *HotGame) Layout(w, h int) (int, int) { return md.ScreenWidth, md.ScreenHeight }
func (g *HotGame) Update() error {
	g.x = mulFx(g.x, fixed.FromFloat(1.5))
	return nil
}
func (g *HotGame) Draw(screen *chibiten.Screen) {
	md.VDPRegWrite(15, 2)
	md.SetPlaneCell(md.VRAMPlaneABase, 1, 2, 0x0003)
	screen.SetTile(chibiten.PlaneA, 2, 3, 5, 0, false, false, false)
	putSprite(screen, 0, fxInt(g.x), fxInt(g.y), 1)
	screen.Commit()
}

var hg HotGame

func main() {
	_ = chibiten.Run(&hg)
}
`,
	})

	prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}
	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram failed: %v", err)
	}
	unit := prog.Units[0]
	validateUnit(t, unit)

	drawFn := findFunc(unit, "HotGame).Draw")
	if drawFn == nil {
		t.Fatal("missing HotGame.Draw")
	}
	for _, b := range drawFn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpCall {
				for _, mustInline := range []string{"VDPRegWrite", "SetPlaneCell", "SetTile", "putSprite", "SetSprite", "fxInt", "PackCell", "VRAMWriteCmd", "VDPCommand"} {
					if strings.Contains(v.AuxSymbol, mustInline) {
						t.Logf("remaining OpCall in Draw: %s", v.AuxSymbol)
						if mustInline == "SetTile" || mustInline == "SetSprite" {
							stFn := findFunc(unit, mustInline)
							if stFn != nil {
								t.Logf("candidate %s: blocks=%d instrs=%d", stFn.Name, len(stFn.Blocks), countFuncInstrs(stFn))
							}
						}
						t.Errorf("expected hot helper %s to be inlined into Draw (got OpCall %s)", mustInline, v.AuxSymbol)
					}
				}
			}
		}
	}

	updFn := findFunc(unit, "HotGame).Update")
	if updFn == nil {
		t.Fatal("missing HotGame.Update")
	}
	for _, b := range updFn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpCall && (strings.Contains(v.AuxSymbol, "mulFx") || strings.Contains(v.AuxSymbol, "Q16_16).Mul")) {
				mFn := findFunc(unit, "Q16_16).Mul")
				if mFn != nil {
					t.Logf("Q16_16.Mul: blocks=%d instrs=%d", len(mFn.Blocks), countFuncInstrs(mFn))
				}
				t.Errorf("expected %s to be inlined into Update", v.AuxSymbol)
			}
		}
	}
}

func TestValidateOptimizeExamplesDemoAndLunaris(t *testing.T) {
	root := repoRoot(t)
	fixtures := []struct {
		name string
		src  string
	}{
		{
			name: "demo_fixture",
			src: `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/input"
)

type DemoGame struct {
	x fixed.Q16_16
	y fixed.Q8_8
}

var demoGame DemoGame

func (g *DemoGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *DemoGame) Update() error {
	if input.IsHeld(0, input.BtnRight) {
		g.x = g.x.Add(fixed.FromFloat(1.5))
	}
	if input.JustPressed(0, input.BtnA) {
		audio.SetPSGTone(0, 200, 12)
	}
	return nil
}

func (g *DemoGame) Draw(s *chibiten.Screen) {
	s.SetPaletteColor(0, 1, 7, 5, 2)
	s.SetSprite(0, int16(g.x.Int()), g.y.Int(), 1, 1, 1, 0, false, false, true)
	s.Commit()
}

func main() {
	_ = chibiten.Run(&demoGame)
}
`,
		},
		{
			name: "lunaris_fixture",
			src: `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/compress"
	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/sram"
)

type Game struct {
	vx      fixed.Q16_16
	buf     [64]byte
	saveBuf [8]byte
}

var game Game

func (g *Game) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *Game) Update() error {
	if input.JustPressed(0, input.BtnStart) {
		_ = sram.Read(0, g.saveBuf[:])
		_ = compress.ZX0UnpackString("\x00\x41\xFF", g.buf[:])
	}
	if input.IsHeld(0, input.BtnLeft) {
		g.vx = g.vx.Sub(fixed.FromFloat(0.25))
	}
	audio.SetPSGTone(0, 200, 12)
	return nil
}

func (g *Game) Draw(s *chibiten.Screen) {
	s.SetScroll(chibiten.PlaneA, int16(g.vx.Int()), 0)
	s.SetHBlankScrollSplit(120, -4, 4)
	s.Commit()
}

func main() {
	_ = chibiten.Run(&game)
}
`,
		},
	}
	for _, fx := range fixtures {
		dir := writeTestModule(t, root, map[string]string{"main.go": fx.src})
		prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
		if err != nil {
			t.Fatalf("LoadAndLower(%s): %v", fx.name, err)
		}
		validateUnit(t, prog.Units[0])
		if err := OptimizeProgram(prog); err != nil {
			t.Fatalf("OptimizeProgram(%s): %v", fx.name, err)
		}
		validateUnit(t, prog.Units[0])
	}
}

func TestOptMem2RegLoopPromotionAndRecursionGuard(t *testing.T) {
	src := `package main

func sumTo(n int32) int32 {
	var acc int32 = 0
	for i := int32(0); i < n; i++ {
		acc += i
	}
	return acc
}

//go:noinline
func ping(n int32) int32 {
	if n <= 0 {
		return 1
	}
	return pong(n-1) + 2
}

func pong(n int32) int32 {
	if n <= 0 {
		return 3
	}
	return ping(n-1) + 4
}

func main() {
	_ = sumTo(10)
	_ = ping(4)
}
`
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{"main.go": src})
	prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}
	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram failed: %v", err)
	}
	u := prog.Units[0]
	validateUnit(t, u)

	sumFn := findFunc(u, "sumTo")
	if sumFn == nil {
		t.Fatal("missing sumTo")
	}
	hasMultiParamLoop := false
	for _, b := range sumFn.Blocks {
		if len(b.Params) >= 2 {
			hasMultiParamLoop = true
		}
		for _, v := range b.Instrs {
			if v.Op == OpAddrLocal {
				t.Fatalf("expected sumTo loop variables promoted to SSA without OpAddrLocal, found %s in block %s", v.String(), b.Label)
			}
		}
	}
	if !hasMultiParamLoop {
		t.Fatalf("expected mem2reg to create loop block parameters in sumTo:\n%s", sumFn.Format())
	}

	// Mutually recursive ping <-> pong must never inline into an infinite cycle.
	pingFn := findFunc(u, "ping")
	if pingFn == nil {
		t.Fatal("missing ping")
	}
	pongFn := findFunc(u, "pong")
	if pongFn == nil {
		t.Fatal("missing pong")
	}
	if countFuncInstrs(pingFn) > 30 || countFuncInstrs(pongFn) > 30 {
		t.Fatalf("mutual recursion guard failed: ping=%d pong=%d instrs", countFuncInstrs(pingFn), countFuncInstrs(pongFn))
	}
}

func TestLowerGoEmbedAlignSubSlicesAndDeadFuncElim(t *testing.T) {
	root := repoRoot(t)
	payload := make([]byte, 512)
	for i := range payload {
		payload[i] = byte(i * 7)
	}
	dir := writeInternalTestPkg(t, root, map[string]string{
		"assets/blob.bin": string(payload),
		"main.go": `package main

import (
	_ "embed"
	"github.com/danicat/chibiten/internal/hal/reg"
)

//chibiten:align 256
//go:embed assets/blob.bin
var blobBytes []byte

//chibiten:align 256
//go:embed assets/blob.bin
var blobStr string

var (
	subSliceView = blobBytes[16:64]
	cbPtr        func(int32) int32
	outVal       uint32
)

func liveHelper(x int32) int32 {
	return x + 1
}

func callbackTarget(x int32) int32 {
	return x * 3
}

func unusedDeadFunc(x int32) int32 {
	return x + 99
}

func main() {
	cbPtr = callbackTarget
	s := blobBytes[4:20]
	strSub := blobStr[2:10]
	outVal = reg.StringDataAddr(blobStr) + uint32(len(blobBytes)) + uint32(blobBytes[5]) +
		uint32(s[1]) + uint32(strSub[0]) + uint32(subSliceView[0]) +
		uint32(liveHelper(4)) + uint32(cbPtr(2))
}
`,
	})

	prog, err := LoadAndLower(LowerConfig{Dir: dir, AllFuncs: true}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}
	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram failed: %v", err)
	}
	unit := prog.Units[0]
	validateUnit(t, unit)

	// Verify embedded payloads and headers stay in .rodata (0 .data bytes!) with 256-byte alignment.
	for _, g := range unit.Globals {
		if g.Segment() == SegData && !strings.Contains(g.Name, "cbPtr") {
			t.Fatalf("unexpected mutable .data global %s", g.Name)
		}
	}
	alignedEmbeds := 0
	for _, g := range unit.Rodata {
		if strings.HasPrefix(g.Name, "__rodata.embed.") {
			alignedEmbeds++
			if g.Align != 256 {
				t.Fatalf("embed global %s Align = %d, want 256", g.Name, g.Align)
			}
			if len(g.InitData) != 512 {
				t.Fatalf("embed global %s len = %d, want 512", g.Name, len(g.InitData))
			}
		}
	}
	if alignedEmbeds != 2 {
		t.Fatalf("expected 2 aligned .rodata embed globals, got %d", alignedEmbeds)
	}
	subG := findGlobal(unit.Rodata, ".subSliceView")
	if subG == nil || !subG.ReadOnly {
		t.Fatalf("expected subSliceView in .rodata, got %+v", subG)
	}
	if gotLen := binary.BigEndian.Uint32(subG.InitData[4:8]); gotLen != 48 {
		t.Fatalf("subSliceView len = %d, want 48", gotLen)
	}

	// Verify dead-function elimination dropped unusedDeadFunc and inlined liveHelper,
	// while keeping main and address-taken callbackTarget.
	if findFunc(unit, "unusedDeadFunc") != nil {
		t.Fatalf("expected unusedDeadFunc to be eliminated by whole-program DCE")
	}
	if findFunc(unit, "liveHelper") != nil {
		t.Fatalf("expected inlined-away liveHelper to be eliminated by whole-program DCE")
	}
	if findFunc(unit, "callbackTarget") == nil {
		t.Fatalf("expected address-taken callbackTarget to be preserved")
	}
}

func TestBoundsCheckElimination(t *testing.T) {
	// 1. Constant, bool/u8/u16, mask, shift, and unprovable cases.
	fn := &Func{
		Name: "bce_cases",
		Params: []Param{
			{Name: "b", Type: BoolType},
			{Name: "u8", Type: U8Type},
			{Name: "u16", Type: U16Type},
			{Name: "u32", Type: U32Type},
			{Name: "i32", Type: I32Type},
			{Name: "dynBound", Type: U32Type},
		},
	}
	blk := fn.NewBlock("entry")
	pB := blk.NewValue(OpParam, BoolType)
	pB.AuxInt = 0
	pU8 := blk.NewValue(OpParam, U8Type)
	pU8.AuxInt = 1
	pU16 := blk.NewValue(OpParam, U16Type)
	pU16.AuxInt = 2
	pU32 := blk.NewValue(OpParam, U32Type)
	pU32.AuxInt = 3
	pI32 := blk.NewValue(OpParam, I32Type)
	pI32.AuxInt = 4
	pDyn := blk.NewValue(OpParam, U32Type)
	pDyn.AuxInt = 5

	// Provable: const 3 < 4 -> eliminated.
	blk.NewValue(OpBoundsCheck, VoidType, blk.ConstInt(U32Type, 3), blk.ConstInt(U32Type, 4))

	// Provable: bool -> u32 < 2 -> eliminated; bool -> u32 < 1 -> kept.
	convB := blk.NewValue(OpConvert, U32Type, pB)
	blk.NewValue(OpBoundsCheck, VoidType, convB, blk.ConstInt(U32Type, 2))
	blk.NewValue(OpBoundsCheck, VoidType, convB, blk.ConstInt(U32Type, 1))

	// Provable: u8 -> u32 < 256 -> eliminated; u8 -> u32 < 255 -> kept.
	convU8 := blk.NewValue(OpConvert, U32Type, pU8)
	blk.NewValue(OpBoundsCheck, VoidType, convU8, blk.ConstInt(U32Type, 256))
	blk.NewValue(OpBoundsCheck, VoidType, convU8, blk.ConstInt(U32Type, 255))

	// Provable: u16 -> u32 < 65536 -> eliminated; u16 -> u32 < 65535 -> kept.
	convU16 := blk.NewValue(OpConvert, U32Type, pU16)
	blk.NewValue(OpBoundsCheck, VoidType, convU16, blk.ConstInt(U32Type, 65536))
	blk.NewValue(OpBoundsCheck, VoidType, convU16, blk.ConstInt(U32Type, 65535))

	// Provable: (i32 & 15) converted to u32 < 16 -> eliminated; < 15 -> kept.
	maskedI32 := blk.NewValue(OpAnd, I32Type, pI32, blk.ConstInt(I32Type, 15))
	convMaskI32 := blk.NewValue(OpConvert, U32Type, maskedI32)
	blk.NewValue(OpBoundsCheck, VoidType, convMaskI32, blk.ConstInt(U32Type, 16))
	blk.NewValue(OpBoundsCheck, VoidType, convMaskI32, blk.ConstInt(U32Type, 15))

	// Negative mask on signed i32 must NOT be eliminated.
	negMaskedI32 := blk.NewValue(OpAnd, I32Type, pI32, blk.ConstInt(I32Type, -1))
	convNegMask := blk.NewValue(OpConvert, U32Type, negMaskedI32)
	blk.NewValue(OpBoundsCheck, VoidType, convNegMask, blk.ConstInt(U32Type, 16))

	// Provable: (u16 >> 8) converted to u32 < 256 -> eliminated; < 255 -> kept.
	shrU16 := blk.NewValue(OpShr, U16Type, pU16, blk.ConstInt(U32Type, 8))
	convShrU16 := blk.NewValue(OpConvert, U32Type, shrU16)
	blk.NewValue(OpBoundsCheck, VoidType, convShrU16, blk.ConstInt(U32Type, 256))
	blk.NewValue(OpBoundsCheck, VoidType, convShrU16, blk.ConstInt(U32Type, 255))

	// Duplicate dynamic bound check in same block: second eliminated.
	blk.NewValue(OpBoundsCheck, VoidType, pU32, pDyn)
	blk.NewValue(OpBoundsCheck, VoidType, pU32, pDyn)

	// Tighter/equal constant bound in same block:
	// First check pU32 < 32 (kept), then pU32 < 16 (kept, tighter), then pU32 < 20 (eliminated, >= 16).
	blk.NewValue(OpBoundsCheck, VoidType, pU32, blk.ConstInt(U32Type, 32))
	blk.NewValue(OpBoundsCheck, VoidType, pU32, blk.ConstInt(U32Type, 16))
	blk.NewValue(OpBoundsCheck, VoidType, pU32, blk.ConstInt(U32Type, 20))

	blk.Term = Terminator{Kind: TermRet}

	unit := &CPUUnit{Name: "main68k", Arch: ArchM68k, Entry: fn, Funcs: []*Func{fn}}
	if err := OptimizeUnit(unit); err != nil {
		t.Fatalf("OptimizeUnit failed: %v", err)
	}
	validateUnit(t, unit)

	// Kept checks:
	// - convB < 1
	// - convU8 < 255
	// - convU16 < 65535
	// - convMaskI32 < 15
	// - convNegMask < 16
	// - convShrU16 < 255
	// - pU32 < pDyn (1st only)
	// - pU32 < 32, pU32 < 16 (20 eliminated)
	// Total kept = 9.
	if got := countOp(fn, OpBoundsCheck); got != 9 {
		t.Fatalf("expected 9 kept OpBoundsCheck instructions, got %d\n%s", got, fn.Format())
	}
}

func makeMediumHelper(name string, ops int) *Func {
	fn := &Func{
		Name:    name,
		Params:  []Param{{Name: "x", Type: I32Type}},
		Results: []*Type{I32Type},
	}
	b := fn.NewBlock("entry")
	cur := b.NewValue(OpParam, I32Type)
	cur.AuxInt = 0
	for i := 0; i < ops; i++ {
		// Prevent constant/algebraic folding by alternating xor/add with param.
		if i%2 == 0 {
			cur = b.NewValue(OpAdd, I32Type, cur, b.ConstInt(I32Type, int64(i+1)))
		} else {
			cur = b.NewValue(OpXor, I32Type, cur, b.ConstInt(I32Type, int64(0x1357+i)))
		}
	}
	b.Term = Terminator{Kind: TermRet, Results: []*Value{cur}}
	return fn
}

func TestCallSiteAwareInlining(t *testing.T) {
	tiny := makeMediumHelper("tinyHelper", 4)        // hotCost <= 16 -> always inline
	singleBig := makeMediumHelper("singleBig", 68)   // callCount == 1, hotCost <= 80 -> inline
	singleHuge := makeMediumHelper("singleHuge", 84) // callCount == 1, hotCost > 80 -> keep call
	rareMed := makeMediumHelper("rareMed", 18)       // callCount == 2 <= 3, hotCost <= 36 -> inline
	hotMed := makeMediumHelper("hotMed", 18)         // callCount == 4 > 3, hotCost > 16 -> keep call

	mainFn := &Func{
		Name:    "main.main",
		Results: []*Type{I32Type},
	}
	b := mainFn.NewBlock("entry")
	acc := b.ConstInt(I32Type, 1)

	for i := 0; i < 5; i++ {
		c := b.NewValue(OpCall, I32Type, acc)
		c.AuxSymbol = tiny.Name
		acc = b.NewValue(OpAdd, I32Type, acc, c)
	}
	{
		c := b.NewValue(OpCall, I32Type, acc)
		c.AuxSymbol = singleBig.Name
		acc = b.NewValue(OpAdd, I32Type, acc, c)
	}
	{
		c := b.NewValue(OpCall, I32Type, acc)
		c.AuxSymbol = singleHuge.Name
		acc = b.NewValue(OpAdd, I32Type, acc, c)
	}
	for i := 0; i < 2; i++ {
		c := b.NewValue(OpCall, I32Type, acc)
		c.AuxSymbol = rareMed.Name
		acc = b.NewValue(OpAdd, I32Type, acc, c)
	}
	for i := 0; i < 4; i++ {
		c := b.NewValue(OpCall, I32Type, acc)
		c.AuxSymbol = hotMed.Name
		acc = b.NewValue(OpAdd, I32Type, acc, c)
	}
	b.Term = Terminator{Kind: TermRet, Results: []*Value{acc}}

	unit := &CPUUnit{
		Name:  "main68k",
		Arch:  ArchM68k,
		Entry: mainFn,
		Funcs: []*Func{mainFn, tiny, singleBig, singleHuge, rareMed, hotMed},
	}
	if err := OptimizeUnit(unit); err != nil {
		t.Fatalf("OptimizeUnit failed: %v", err)
	}
	validateUnit(t, unit)

	if findFunc(unit, tiny.Name) != nil {
		t.Fatalf("expected %s to be fully inlined and eliminated", tiny.Name)
	}
	if findFunc(unit, singleBig.Name) != nil {
		t.Fatalf("expected single-call-site %s to be inlined and eliminated", singleBig.Name)
	}
	if findFunc(unit, singleHuge.Name) == nil {
		t.Fatalf("expected oversized single-call-site %s (hotCost > 80) to remain outlined", singleHuge.Name)
	}
	if findFunc(unit, rareMed.Name) != nil {
		t.Fatalf("expected rarely-called medium %s to be inlined and eliminated", rareMed.Name)
	}
	if findFunc(unit, hotMed.Name) == nil {
		t.Fatalf("expected multi-site medium %s (callCount=4) to remain outlined", hotMed.Name)
	}
	if got := countOp(mainFn, OpCall); got != 5 {
		t.Fatalf("expected exactly 5 remaining OpCall (4x %s + 1x %s) in main.main, got %d", hotMed.Name, singleHuge.Name, got)
	}
}

func TestLowerSwitchFallthrough(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `package main

var out int32

func evalFallthrough(k int16) int32 {
	var acc int32
	switch k {
	case 1:
		acc += 10
		fallthrough
	case 2:
		acc += 20
		fallthrough
	default:
		acc += 30
	}
	return acc
}

func evalDefaultFirst(k int16) int32 {
	var acc int32
	switch k {
	default:
		acc += 1
		fallthrough
	case 9:
		acc += 2
	}
	return acc
}

func main() {
	out = evalFallthrough(1) + evalDefaultFirst(5)
}
`,
	})

	prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}
	unit := prog.Units[0]
	validateUnit(t, unit)

	fn := findFunc(unit, ".evalFallthrough")
	if fn == nil {
		t.Fatal("missing evalFallthrough")
	}
	var swTerm *Terminator
	for _, b := range fn.Blocks {
		if b.Term.Kind == TermSwitch {
			swTerm = &b.Term
			break
		}
	}
	if swTerm == nil || len(swTerm.Cases) != 2 || swTerm.Default == nil {
		t.Fatalf("expected TermSwitch with 2 cases and default in evalFallthrough:\n%s", fn.Format())
	}
	case1Blk := swTerm.Cases[0].Target
	case2Blk := swTerm.Cases[1].Target
	defBlk := swTerm.Default
	if case1Blk.Term.Kind != TermJump || case1Blk.Term.Target != case2Blk {
		t.Fatalf("expected case 1 to fallthrough to case 2 (%v), got %+v", case2Blk, case1Blk.Term)
	}
	if case2Blk.Term.Kind != TermJump || case2Blk.Term.Target != defBlk {
		t.Fatalf("expected case 2 to fallthrough to default (%v), got %+v", defBlk, case2Blk.Term)
	}

	defFirstFn := findFunc(unit, ".evalDefaultFirst")
	if defFirstFn == nil {
		t.Fatal("missing evalDefaultFirst")
	}
	var dfTerm *Terminator
	for _, b := range defFirstFn.Blocks {
		if b.Term.Kind == TermSwitch {
			dfTerm = &b.Term
			break
		}
	}
	if dfTerm == nil || dfTerm.Default == nil || len(dfTerm.Cases) != 1 {
		t.Fatalf("expected TermSwitch in evalDefaultFirst:\n%s", defFirstFn.Format())
	}
	if dfTerm.Default.Term.Kind != TermJump || dfTerm.Default.Term.Target != dfTerm.Cases[0].Target {
		t.Fatalf("expected default to fallthrough to case 9, got %+v", dfTerm.Default.Term)
	}

	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram failed: %v", err)
	}
	validateUnit(t, unit)
}

func TestLowerROMFuncTableRelocs(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"sub/sub.go": `package sub

func SubHandler(x int32) int32 {
	return x + 100
}
`,
		"main.go": `package main

import "irtestgame/sub"

type entry struct {
	id uint16
	fn func(int32) int32
}

var (
	fnTable = [3]func(int32) int32{
		localHandler,
		nil,
		sub.SubHandler,
	}
	structEntry = entry{id: 7, fn: localHandler}
	result      int32
)

//go:noinline
func localHandler(x int32) int32 {
	return x * 2
}

func main() {
	f := fnTable[0]
	if f != nil {
		result += f(3)
	}
	if structEntry.fn != nil {
		result += structEntry.fn(4)
	}
}
`,
	})

	prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}
	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram failed: %v", err)
	}
	unit := prog.Units[0]
	validateUnit(t, unit)

	tbl := findGlobal(unit.Rodata, ".fnTable")
	if tbl == nil || !tbl.ReadOnly || tbl.Segment() != SegRodata {
		t.Fatalf("expected fnTable in .rodata, got %+v", tbl)
	}
	if len(tbl.Relocs) != 2 {
		t.Fatalf("expected 2 relocs on fnTable (nil slot omitted), got %+v", tbl.Relocs)
	}
	if tbl.Relocs[0].Offset != 0 || !strings.HasSuffix(tbl.Relocs[0].Target, ".localHandler") {
		t.Fatalf("fnTable reloc[0] = %+v, want offset 0 -> localHandler", tbl.Relocs[0])
	}
	if tbl.Relocs[1].Offset != 8 || !strings.HasSuffix(tbl.Relocs[1].Target, ".SubHandler") {
		t.Fatalf("fnTable reloc[1] = %+v, want offset 8 -> sub.SubHandler", tbl.Relocs[1])
	}
	if findFunc(unit, ".SubHandler") == nil {
		t.Fatal("expected sub.SubHandler referenced only via ROM table reloc to survive DCE")
	}

	se := findGlobal(unit.Rodata, ".structEntry")
	if se == nil || len(se.Relocs) != 1 || se.Relocs[0].Offset != 2 {
		t.Fatalf("expected structEntry reloc at offset 2, got %+v", se)
	}
}

func TestLowerDirectivesRodataOverlayAndSmartReadOnly(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `package main

type item struct {
	a uint16
	b uint16
}

//chibiten:rodata
var roTable = [2]item{{10, 20}, {30, 40}}

//chibiten:rodata
var roZero [4]uint16

var smartRO = [2]item{{1, 2}, {3, 4}}
var mutTable = [2]item{{5, 6}, {7, 8}}

//chibiten:overlay level:enemies
var ovEnemies [64]byte

//chibiten:overlay level:boss
var ovBoss [32]uint16

var out uint16

func readItem(it *item) uint16 {
	return it.a + it.b
}

func main() {
	p := &roTable[out&1]
	q := &smartRO[out&1]
	m := &mutTable[0]
	m.a = 99
	out = p.a + readItem(q) + roZero[0] + uint16(ovEnemies[0]) + ovBoss[0]
}
`,
	})

	prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}
	unit := prog.Units[0]
	validateUnit(t, unit)

	roTbl := findGlobal(unit.Rodata, ".roTable")
	if roTbl == nil || !roTbl.ForceRodata || !roTbl.ReadOnly || roTbl.Segment() != SegRodata {
		t.Fatalf("expected roTable in .rodata with ForceRodata=true, got %+v", roTbl)
	}
	roZ := findGlobal(unit.Rodata, ".roZero")
	if roZ == nil || !roZ.ForceRodata || !roZ.ReadOnly || roZ.Segment() != SegRodata || len(roZ.InitData) != 8 {
		t.Fatalf("expected roZero in .rodata with 8 zero bytes, got %+v", roZ)
	}
	sRO := findGlobal(unit.Rodata, ".smartRO")
	if sRO == nil || !sRO.ReadOnly || sRO.Segment() != SegRodata {
		t.Fatalf("expected smartRO with read-only &smartRO[i] use to stay in .rodata, got %+v", sRO)
	}
	mTbl := findGlobal(unit.Globals, ".mutTable")
	if mTbl == nil || mTbl.ReadOnly || mTbl.Segment() != SegData {
		t.Fatalf("expected mutTable mutated through &mutTable[0] to be in .data, got %+v", mTbl)
	}

	ovA := findGlobal(unit.Globals, ".ovEnemies")
	if ovA == nil || ovA.ReadOnly || ovA.Segment() != SegBSS || ovA.OverlayGroup != "level" || ovA.OverlaySlot != "enemies" {
		t.Fatalf("expected ovEnemies in .bss with overlay level:enemies, got %+v", ovA)
	}
	ovB := findGlobal(unit.Globals, ".ovBoss")
	if ovB == nil || ovB.ReadOnly || ovB.Segment() != SegBSS || ovB.OverlayGroup != "level" || ovB.OverlaySlot != "boss" {
		t.Fatalf("expected ovBoss in .bss with overlay level:boss, got %+v", ovB)
	}

	// Verify conflicting overlay + rodata directive fails fast.
	badDir := writeTestModule(t, root, map[string]string{
		"main.go": `package main
//chibiten:rodata
//chibiten:overlay grp:slot
var bad [8]byte
func main() { _ = bad[0] }
`,
	})
	if _, err := LoadAndLower(LowerConfig{Dir: badDir}, "."); err == nil {
		t.Fatal("expected error combining //chibiten:overlay and //chibiten:rodata")
	}
}

func TestLowerCompAndAsmIntrinsics(t *testing.T) {
	root := repoRoot(t)
	dir := writeInternalTestPkg(t, root, map[string]string{
		"data.bin": "\x01\x02\x03\x04",
		"main.go": `package main

import (
	_ "embed"
	"github.com/danicat/chibiten/compress"
	"github.com/danicat/chibiten/internal/hal/reg"
)

//go:embed data.bin
var embedStr string

var (
	inBuf  [16]byte
	outBuf [64]byte
	n1     int
	n2     int
)

func main() {
	n1 = compress.ZX0Unpack(inBuf[:], outBuf[:])
	n2 = compress.ZX0UnpackString("ZX0!", outBuf[:])
	_ = compress.ZX0UnpackString(embedStr, outBuf[:])
	compress.UFTCUnpack(inBuf[:], outBuf[:], 1, 2)
	compress.UFTCUnpackString("UFTC", outBuf[:], 0, 1)
	reg.EmitM68k(0x4E71, 0x4E75)
	reg.Asm("move.w #$2700, sr")
}
`,
	})

	prog, err := LoadAndLower(LowerConfig{Dir: dir, AllFuncs: true}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}
	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram failed: %v", err)
	}
	unit := prog.Units[0]
	validateUnit(t, unit)

	mainFn := findFunc(unit, ".main")
	if mainFn == nil {
		t.Fatal("missing main")
	}
	if got := countOp(mainFn, OpZX0Unpack); got != 3 {
		t.Fatalf("expected 3 OpZX0Unpack in main, got %d\n%s", got, mainFn.Format())
	}
	if got := countOp(mainFn, OpUFTCUnpack); got != 2 {
		t.Fatalf("expected 2 OpUFTCUnpack in main, got %d\n%s", got, mainFn.Format())
	}
	if got := countOp(mainFn, OpAsmWords); got != 1 {
		t.Fatalf("expected 1 OpAsmWords in main, got %d\n%s", got, mainFn.Format())
	}
	if got := countOp(mainFn, OpAsm); got != 1 {
		t.Fatalf("expected 1 OpAsm in main, got %d\n%s", got, mainFn.Format())
	}

	var seenWords, seenAsm bool
	for _, b := range mainFn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpAsmWords {
				seenWords = true
				if len(v.AuxWords) != 2 || v.AuxWords[0] != 0x4E71 || v.AuxWords[1] != 0x4E75 {
					t.Fatalf("OpAsmWords AuxWords = %v, want [0x4E71 0x4E75]", v.AuxWords)
				}
			}
			if v.Op == OpAsm {
				seenAsm = true
				if v.AuxSymbol != "move.w #$2700, sr" {
					t.Fatalf("OpAsm AuxSymbol = %q, want %q", v.AuxSymbol, "move.w #$2700, sr")
				}
			}
			if v.Op == OpCall && (strings.Contains(v.AuxSymbol, "ZX0Unpack") || strings.Contains(v.AuxSymbol, "UFTCUnpack") || strings.Contains(v.AuxSymbol, "EmitM68k") || strings.Contains(v.AuxSymbol, ".Asm")) {
				t.Fatalf("unexpected non-lowered intrinsic OpCall %s", v.AuxSymbol)
			}
		}
	}
	if !seenWords || !seenAsm {
		t.Fatalf("missing OpAsmWords (%v) or OpAsm (%v)", seenWords, seenAsm)
	}
	if findFunc(unit, "compress.ZX0Unpack") != nil || findFunc(unit, "compress.UFTCUnpack") != nil {
		t.Fatal("expected pure-Go compress.ZX0Unpack/UFTCUnpack bodies not to be lowered")
	}
}

func TestHBlankISRSymbolDiscovery(t *testing.T) {
	root := repoRoot(t)

	noHBlankDir := writeInternalTestPkg(t, root, map[string]string{
		"main.go": `package main
import "github.com/danicat/chibiten/internal/hal/md"
func main() {
	md.VDPRegWrite(0, md.VDPReg0Default)
}
`,
	})
	progNo, err := LoadAndLower(LowerConfig{Dir: noHBlankDir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower(noHBlank) failed: %v", err)
	}
	if progNo.Units[0].HBlankSymbol != "" {
		t.Fatalf("expected empty HBlankSymbol when HBlank unused, got %q", progNo.Units[0].HBlankSymbol)
	}

	hblankDir := writeInternalTestPkg(t, root, map[string]string{
		"main.go": `package main
import "github.com/danicat/chibiten/internal/hal/md"
func main() {
	md.EnableHInt(16)
}
`,
	})
	progYes, err := LoadAndLower(LowerConfig{Dir: hblankDir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower(hblank) failed: %v", err)
	}
	unitYes := progYes.Units[0]
	if unitYes.HBlankSymbol != "github.com/danicat/chibiten/internal/hal/md.HBlankISR" {
		t.Fatalf("HBlankSymbol = %q, want %q", unitYes.HBlankSymbol, "github.com/danicat/chibiten/internal/hal/md.HBlankISR")
	}
	if err := OptimizeProgram(progYes); err != nil {
		t.Fatalf("OptimizeProgram(hblank) failed: %v", err)
	}
	validateUnit(t, unitYes)
	if findFunc(unitYes, unitYes.HBlankSymbol) == nil {
		t.Fatalf("expected %s to remain rooted after OptimizeProgram", unitYes.HBlankSymbol)
	}
}

func TestOptLICMLoopInvariantHoisting(t *testing.T) {
	fn := &Func{
		Name: "licm_test",
		Params: []Param{
			{Name: "arr", Type: PtrType(ArrayType(I32Type, 16))},
			{Name: "n", Type: I32Type},
			{Name: "a", Type: I32Type},
			{Name: "b", Type: I32Type},
			{Name: "cond", Type: BoolType},
		},
		Results: []*Type{I32Type},
	}

	entry := fn.NewBlock("entry")
	pArr := entry.NewValue(OpParam, PtrType(ArrayType(I32Type, 16)))
	pArr.AuxInt = 0
	pN := entry.NewValue(OpParam, I32Type)
	pN.AuxInt = 1
	pA := entry.NewValue(OpParam, I32Type)
	pA.AuxInt = 2
	pB := entry.NewValue(OpParam, I32Type)
	pB.AuxInt = 3
	pCond := entry.NewValue(OpParam, BoolType)
	pCond.AuxInt = 4

	header := fn.NewBlock("loop_header")
	pi := header.NewParam(I32Type)
	pacc := header.NewParam(I32Type)
	body := fn.NewBlock("loop_body")
	exit := fn.NewBlock("loop_exit")

	// Enter header via TermIf (forces LICM to split an outside preheader edge cleanly).
	entry.Term = Terminator{Kind: TermIf, Cond: pCond, Then: header, Else: exit}
	// Note: validateUnit requires TermIf targets have 0 params, so jump through an intermediate block for entry->loop_cond!
	_ = entry
	// Rebuild entry->pre_if->header with TermJump vs TermIf on a 0-param header test below,
	// or test TermIf -> preheader -> header! Wait: let's test BOTH:
	// Here header has params, so entry jumps to header via TermJump or two outside preds:
	preA := fn.NewBlock("pre_a")
	preB := fn.NewBlock("pre_b")
	entry.Term = Terminator{Kind: TermIf, Cond: pCond, Then: preA, Else: preB}
	preA.Term = Terminator{Kind: TermJump, Target: header, Args: []*Value{preA.ConstInt(I32Type, 0), preA.ConstInt(I32Type, 0)}}
	preB.Term = Terminator{Kind: TermJump, Target: header, Args: []*Value{preB.ConstInt(I32Type, 1), preB.ConstInt(I32Type, 2)}}

	cmp := header.NewValue(OpCmp, BoolType, pi, pN)
	cmp.AuxCond = CondLT
	header.Term = Terminator{Kind: TermIf, Cond: cmp, Then: body, Else: exit}

	// Loop-invariant chain inside body: (a * 3 + b) & 15, plus OpIndexPtr.
	// Trap-capable OpDiv and memory OpLoad MUST NOT be hoisted!
	invMul := body.NewValue(OpMul, I32Type, pA, body.ConstInt(I32Type, 3))
	invAdd := body.NewValue(OpAdd, I32Type, invMul, pB)
	invMask := body.NewValue(OpAnd, U32Type, body.NewValue(OpConvert, U32Type, invAdd), body.ConstInt(U32Type, 15))
	invPtr := body.NewValue(OpIndexPtr, PtrType(I32Type), pArr, invMask)
	invPtr.AuxInt = 4

	trapDiv := body.NewValue(OpDiv, I32Type, pA, pB)
	loaded := body.NewValue(OpLoad, I32Type, invPtr)
	stepAcc := body.NewValue(OpAdd, I32Type, pacc, loaded)
	stepAcc = body.NewValue(OpAdd, I32Type, stepAcc, trapDiv)
	nextI := body.NewValue(OpAdd, I32Type, pi, body.ConstInt(I32Type, 1))
	body.Term = Terminator{Kind: TermJump, Target: header, Args: []*Value{nextI, stepAcc}}

	retParam := exit.NewParam(I32Type)
	_ = retParam
	exit.Params = nil
	exit.Term = Terminator{Kind: TermRet, Results: []*Value{pacc}}

	// Fix header's Else edge: route through an edge block so exit can't receive pacc unless defined in header (header dominates exit, so pacc is valid!).
	unit := &CPUUnit{Name: "test", Arch: ArchM68k, Entry: fn, Funcs: []*Func{fn}}
	if err := OptimizeUnit(unit); err != nil {
		t.Fatalf("OptimizeUnit failed: %v", err)
	}
	validateUnit(t, unit)

	// Invariant OpMul, OpIndexPtr, and OpAnd must be hoisted out of body into loop_preheader.
	if countOp(fn, OpMul) != 1 || countOp(fn, OpIndexPtr) != 1 || countOp(fn, OpDiv) != 1 || countOp(fn, OpLoad) != 1 {
		t.Fatalf("unexpected op counts after LICM:\n%s", fn.Format())
	}
	for _, b := range fn.Blocks {
		if b == body || b == header {
			for _, v := range b.Instrs {
				if v.Op == OpMul || v.Op == OpIndexPtr || v.Op == OpAnd {
					t.Fatalf("expected invariant op %s to be hoisted out of %s:\n%s", v.Op.String(), b.Label, fn.Format())
				}
			}
		}
	}
	if divBlk := trapDiv.Block; divBlk != body {
		t.Fatalf("expected trap-capable OpDiv to stay in loop_body, moved to %s", divBlk.Label)
	}
	if loadBlk := loaded.Block; loadBlk != body {
		t.Fatalf("expected OpLoad to stay in loop_body, moved to %s", loadBlk.Label)
	}
}

func TestOptTrimUnusedRuntimeSubsystems(t *testing.T) {
	root := repoRoot(t)

	// Test 1: Minimal game using neither HBlank, raw audio, FM, nor PSG.
	minDir := writeTestModule(t, root, map[string]string{
		"main.go": `package main

import (
	"github.com/danicat/chibiten"
)

type MinimalGame struct{}

func (g *MinimalGame) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *MinimalGame) Update() error              { return nil }
func (g *MinimalGame) Draw(s *chibiten.Screen)    { s.Commit() }

var minGame MinimalGame

func main() {
	_ = chibiten.Run(&minGame)
}
`,
	})
	progMin, err := LoadAndLower(LowerConfig{Dir: minDir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower(minimal) failed: %v", err)
	}
	if err := OptimizeProgram(progMin); err != nil {
		t.Fatalf("OptimizeProgram(minimal) failed: %v", err)
	}
	unitMin := progMin.Units[0]
	validateUnit(t, unitMin)

	for _, name := range []string{
		"github.com/danicat/chibiten/internal/engine.hblank",
		"github.com/danicat/chibiten/internal/engine.fmState",
		"github.com/danicat/chibiten/internal/engine.audioState",
		"github.com/danicat/chibiten/internal/hal/md.hintSplits",
		"github.com/danicat/chibiten/internal/hal/md.hintPalettes",
	} {
		if g := findGlobal(unitMin.Globals, name); g != nil {
			t.Fatalf("expected unused global %s to be eliminated, found %+v", name, g)
		}
	}
	if unitMin.HBlankSymbol != "" {
		t.Fatalf("expected empty HBlankSymbol for minimal game, got %q", unitMin.HBlankSymbol)
	}
	if fn := findFunc(unitMin, "HBlankISR"); fn != nil {
		t.Fatalf("expected HBlankISR to be eliminated for minimal game, found %s", fn.Name)
	}

	// Test 2: Game using HBlank, raw audio, FM, and PSG preserves all corresponding globals and HBlankISR.
	fullDir := writeTestModule(t, root, map[string]string{
		"main.go": `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
)

type FullSubsysGame struct{}

func (g *FullSubsysGame) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *FullSubsysGame) Update() error {
	audio.FMNoteOn(0, 4, 644, 120)
	audio.SetPSGTone(0, 200, 12)
	return nil
}
func (g *FullSubsysGame) Draw(s *chibiten.Screen) {
	s.SetHBlankScrollSplit(100, -4, 4)
	s.Commit()
}

var fullSubsysGame FullSubsysGame

func main() {
	_ = chibiten.Run(&fullSubsysGame)
}
`,
	})
	progFull, err := LoadAndLower(LowerConfig{Dir: fullDir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower(full) failed: %v", err)
	}
	if err := OptimizeProgram(progFull); err != nil {
		t.Fatalf("OptimizeProgram(full) failed: %v", err)
	}
	unitFull := progFull.Units[0]
	validateUnit(t, unitFull)

	for _, name := range []string{
		"github.com/danicat/chibiten/internal/engine.hblank",
		"github.com/danicat/chibiten/internal/engine.fmState",
		"github.com/danicat/chibiten/internal/engine.audioState",
		"github.com/danicat/chibiten/internal/hal/md.hintSplits",
		"github.com/danicat/chibiten/internal/hal/md.hintPalettes",
	} {
		if g := findGlobal(unitFull.Globals, name); g == nil {
			t.Fatalf("expected active global %s to be preserved", name)
		}
	}
	if unitFull.HBlankSymbol != "github.com/danicat/chibiten/internal/hal/md.HBlankISR" {
		t.Fatalf("HBlankSymbol = %q, want chibiten/internal/hal/md.HBlankISR", unitFull.HBlankSymbol)
	}
	if fn := findFunc(unitFull, "HBlankISR"); fn == nil {
		t.Fatalf("expected HBlankISR to be preserved when HBlank is used")
	}
}
