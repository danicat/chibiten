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

package m68k

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/ir"
)

func compileGoAndRunM68k(t *testing.T, src string) (*sim68k, *CompiledUnit, *LinkedImage) {
	t.Helper()
	dir := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(wd)))
	goMod := "module m68kregtest\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
			packages.NeedImports | packages.NeedModule,
		Dir:        dir,
		BuildFlags: []string{"-tags=chibiten_md"},
	}
	pkgs, err := packages.Load(cfg, ".")
	if err != nil {
		t.Fatalf("packages.Load: %v", err)
	}
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			t.Fatalf("package error: %v", p.Errors[0])
		}
	}
	prog, err := ir.LowerPackages(ir.LowerConfig{
		Target: "megadrive",
		Dir:    dir,
	}, pkgs)
	if err != nil {
		t.Fatalf("ir.LowerPackages: %v", err)
	}
	if err := ir.OptimizeProgram(prog); err != nil {
		t.Fatalf("ir.OptimizeProgram: %v", err)
	}
	cu, err := CompileUnit(prog.Units[0])
	if err != nil {
		t.Fatalf("CompileUnit: %v", err)
	}
	img, err := Link(cu, simCodeBase, simWRAMBase)
	if err != nil {
		t.Fatalf("Link: %v", err)
	}
	sim := newSim68k(img)
	if err := sim.run(); err != nil {
		t.Fatalf("simulation failed: %v", err)
	}
	if sim.trapped {
		t.Fatalf("simulation trapped at PC=0x%06X", sim.pc)
	}
	return sim, cu, img
}

func symAddrM68k(t *testing.T, cu *CompiledUnit, img *LinkedImage, name string) uint32 {
	t.Helper()
	def, ok := cu.Symbols[name]
	if !ok {
		t.Fatalf("missing symbol %q", name)
	}
	switch def.Section {
	case SecCode:
		return img.CodeBase + def.Offset
	case SecRodata:
		return img.RodataBase + def.Offset
	case SecData:
		return img.WRAMDataBase + def.Offset
	case SecBSS:
		return img.WRAMBSSBase + def.Offset
	default:
		t.Fatalf("unexpected section %s for %q", def.Section, name)
		return 0
	}
}

func simRead32(t *testing.T, sim *sim68k, addr uint32) uint32 {
	t.Helper()
	v, err := sim.readMem(addr, SizeL)
	if err != nil {
		t.Fatalf("readMem32(0x%06X): %v", addr, err)
	}
	return v
}

func simRead8(t *testing.T, sim *sim68k, addr uint32) byte {
	t.Helper()
	v, err := sim.readMem(addr, SizeB)
	if err != nil {
		t.Fatalf("readMem8(0x%06X): %v", addr, err)
	}
	return byte(v)
}

// Regression test for P0-C1: tail-call optimization must be disallowed whenever any call argument
// originates from OpAddrLocal or OpParamAddr (directly or transitively through pointer arithmetic/copies).
func TestTailCallDisallowedForStackLocalAddr(t *testing.T) {
	// Callee clobbers stack with a large local array and then reads *p twice across a nested call.
	// If caller tail-called callee, caller's local x would be overwritten by callee's stack frame!
	arrType := ir.ArrayType(ir.U32Type, 8)
	structType := &ir.Type{
		Kind:  ir.TypeStruct,
		Name:  "Pair",
		Size:  8,
		Align: 2,
		Fields: []ir.Field{
			{Name: "A", Type: ir.I32Type, Offset: 0},
			{Name: "B", Type: ir.I32Type, Offset: 4},
		},
	}

	callee := &ir.Func{
		Name:    "callee",
		Params:  []ir.Param{{Name: "p", Type: ir.PtrType(ir.I32Type)}},
		Results: []*ir.Type{ir.I32Type},
	}
	calleeBuf := callee.AddLocal("clobber", arrType)
	cb := callee.NewBlock("entry")
	pParam := cb.NewValue(ir.OpParam, ir.PtrType(ir.I32Type))
	pParam.AuxInt = 0
	bufAddr := cb.NewValue(ir.OpAddrLocal, ir.PtrType(arrType))
	bufAddr.AuxInt = int64(calleeBuf)
	// Fill callee's local array with 0x55555555 so any dangling stack pointer gets clobbered.
	for i := int64(0); i < 8; i++ {
		ep := cb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.U32Type), bufAddr)
		ep.AuxInt = i * 4
		cb.NewValue(ir.OpStore, ir.VoidType, ep, cb.ConstInt(ir.U32Type, 0x55555555))
	}
	gotVal := cb.NewValue(ir.OpLoad, ir.I32Type, pParam)
	cb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{gotVal}}

	// callerDirect: passes &local.B (OpFieldPtr(OpAddrLocal)) in tail position.
	callerField := &ir.Func{
		Name:    "callerField",
		Results: []*ir.Type{ir.I32Type},
	}
	pairSlot := callerField.AddLocal("pair", structType)
	fb := callerField.NewBlock("entry")
	pairAddr := fb.NewValue(ir.OpAddrLocal, ir.PtrType(structType))
	pairAddr.AuxInt = int64(pairSlot)
	aPtr := fb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), pairAddr)
	aPtr.AuxInt = 0
	fb.NewValue(ir.OpStore, ir.VoidType, aPtr, fb.ConstInt(ir.I32Type, 111))
	bPtr := fb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), pairAddr)
	bPtr.AuxInt = 4
	fb.NewValue(ir.OpStore, ir.VoidType, bPtr, fb.ConstInt(ir.I32Type, 0x12345678))
	call1 := fb.NewValue(ir.OpCall, ir.I32Type, bPtr)
	call1.AuxSymbol = "callee"
	fb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{call1}}

	// callerParamAddr: passes OpParamAddr(0) in tail position.
	callerParam := &ir.Func{
		Name:    "callerParam",
		Params:  []ir.Param{{Name: "v", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	pb := callerParam.NewBlock("entry")
	pa := pb.NewValue(ir.OpParamAddr, ir.PtrType(ir.I32Type))
	pa.AuxInt = 0
	call2 := pb.NewValue(ir.OpCall, ir.I32Type, pa)
	call2.AuxSymbol = "callee"
	pb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{call2}}

	// entry calls both and sums results.
	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	eb := entry.NewBlock("entry")
	r1 := eb.NewValue(ir.OpCall, ir.I32Type)
	r1.AuxSymbol = "callerField"
	r2 := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I32Type, 0x0000002A))
	r2.AuxSymbol = "callerParam"
	sum := eb.NewValue(ir.OpAdd, ir.I32Type, r1, r2)
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{sum}}

	unit := &ir.CPUUnit{
		Name:  "main68k",
		Arch:  ir.ArchM68k,
		Entry: entry,
		Funcs: []*ir.Func{entry, callerField, callerParam, callee},
	}

	sim := compileAndRun(t, unit)
	want := uint32(0x12345678 + 0x2A)
	if sim.d[0] != want {
		t.Fatalf("tail call with local/param addr corrupted stack: got D0=0x%08X, want 0x%08X", sim.d[0], want)
	}
}

// Regression test for P0-C2: 68K shift saturation for constant and variable counts >= bitWidth
// (preventing modulo-64 hardware wrap and uint8 truncation).
func TestShiftSaturationMod64AndUint8Wrap(t *testing.T) {
	// Helper function taking (val uint32, cnt uint32) for variable shifts and testing constant shifts too.
	mkVarShift := func(name string, op ir.OpKind, valT, cntT *ir.Type) *ir.Func {
		fn := &ir.Func{
			Name:    name,
			Params:  []ir.Param{{Name: "v", Type: valT}, {Name: "c", Type: cntT}},
			Results: []*ir.Type{valT},
		}
		b := fn.NewBlock("entry")
		p0 := b.NewValue(ir.OpParam, valT)
		p0.AuxInt = 0
		p1 := b.NewValue(ir.OpParam, cntT)
		p1.AuxInt = 1
		res := b.NewValue(op, valT, p0, p1)
		b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{res}}
		return fn
	}

	shl32 := mkVarShift("shl32", ir.OpShl, ir.U32Type, ir.U32Type)
	shr32 := mkVarShift("shr32", ir.OpShr, ir.U32Type, ir.U32Type)
	sar32 := mkVarShift("sar32", ir.OpSar, ir.I32Type, ir.U32Type)
	shl16 := mkVarShift("shl16", ir.OpShl, ir.U16Type, ir.U16Type)
	sar16 := mkVarShift("sar16", ir.OpSar, ir.I16Type, ir.U16Type)
	shl8 := mkVarShift("shl8", ir.OpShl, ir.U8Type, ir.U8Type)
	sar8 := mkVarShift("sar8", ir.OpSar, ir.I8Type, ir.U8Type)

	// Const shifts >= bitWidth including 64 and 256 (which previously wrapped mod 64 / truncated via uint8).
	constChecks := &ir.Func{Name: "constChecks", Results: []*ir.Type{ir.U32Type}}
	cb := constChecks.NewBlock("entry")
	// Build non-const base via global or param? Use OpParam so IR doesn't fold it away.
	constChecks.Params = []ir.Param{{Name: "x", Type: ir.I32Type}}
	xp := cb.NewValue(ir.OpParam, ir.I32Type)
	xp.AuxInt = 0
	xu := cb.NewValue(ir.OpConvert, ir.U32Type, xp)
	cShl64 := cb.NewValue(ir.OpShl, ir.U32Type, xu, cb.ConstInt(ir.U32Type, 64))
	cShl256 := cb.NewValue(ir.OpShl, ir.U32Type, xu, cb.ConstInt(ir.U32Type, 256))
	cShr64 := cb.NewValue(ir.OpShr, ir.U32Type, xu, cb.ConstInt(ir.U32Type, 64))
	cSar64 := cb.NewValue(ir.OpSar, ir.I32Type, xp, cb.ConstInt(ir.U32Type, 64)) // -1 for negative x
	cSar256 := cb.NewValue(ir.OpSar, ir.I32Type, xp, cb.ConstInt(ir.U32Type, 256))
	// Pack check: cShl64==0, cShl256==0, cShr64==0, cSar64==-1, cSar256==-1 -> sum = -2 (0xFFFFFFFE).
	acc := cb.NewValue(ir.OpAdd, ir.U32Type, cShl64, cShl256)
	acc = cb.NewValue(ir.OpAdd, ir.U32Type, acc, cShr64)
	acc = cb.NewValue(ir.OpAdd, ir.U32Type, acc, cb.NewValue(ir.OpConvert, ir.U32Type, cSar64))
	acc = cb.NewValue(ir.OpAdd, ir.U32Type, acc, cb.NewValue(ir.OpConvert, ir.U32Type, cSar256))
	cb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{acc}}

	type tc struct {
		fn   string
		val  int64
		cnt  int64
		valT *ir.Type
		cntT *ir.Type
		want uint32
	}
	cases := []tc{
		{"shl32", 1, 0, ir.U32Type, ir.U32Type, 1},
		{"shl32", 1, 31, ir.U32Type, ir.U32Type, 0x80000000},
		{"shl32", 1, 32, ir.U32Type, ir.U32Type, 0},
		{"shl32", 1, 64, ir.U32Type, ir.U32Type, 0},
		{"shl32", 0x12345678, 65, ir.U32Type, ir.U32Type, 0},
		{"shl32", 0x12345678, 256, ir.U32Type, ir.U32Type, 0},
		{"shr32", 0x80000000, 32, ir.U32Type, ir.U32Type, 0},
		{"shr32", 0x80000000, 64, ir.U32Type, ir.U32Type, 0},
		{"sar32", -12345, 32, ir.I32Type, ir.U32Type, 0xFFFFFFFF},
		{"sar32", -12345, 64, ir.I32Type, ir.U32Type, 0xFFFFFFFF},
		{"sar32", -12345, 256, ir.I32Type, ir.U32Type, 0xFFFFFFFF},
		{"sar32", 12345, 64, ir.I32Type, ir.U32Type, 0},
		{"shl16", 0x1234, 16, ir.U16Type, ir.U16Type, 0},
		{"shl16", 0x1234, 64, ir.U16Type, ir.U16Type, 0},
		{"sar16", -100, 64, ir.I16Type, ir.U16Type, 0xFFFF},
		{"shl8", 0x55, 8, ir.U8Type, ir.U8Type, 0},
		{"shl8", 0x55, 64, ir.U8Type, ir.U8Type, 0},
		{"sar8", -5, 64, ir.I8Type, ir.U8Type, 0xFF},
	}

	outGlobal := &ir.Global{
		Name:     "out_results",
		Type:     ir.ArrayType(ir.U32Type, uint32(len(cases)+1)),
		InitData: make([]byte, (len(cases)+1)*4),
	}

	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.U32Type}}
	eb := entry.NewBlock("entry")
	outBase := eb.NewValue(ir.OpAddrGlobal, ir.PtrType(outGlobal.Type))
	outBase.AuxSymbol = outGlobal.Name

	for i, c := range cases {
		r := eb.NewValue(ir.OpCall, c.valT, eb.ConstInt(c.valT, c.val), eb.ConstInt(c.cntT, c.cnt))
		r.AuxSymbol = c.fn
		var r32 *ir.Value
		if c.valT.Size < 4 {
			// Zero-extend to U32 to inspect exact low bytes cleanly.
			if c.valT.Size == 1 {
				r = eb.NewValue(ir.OpConvert, ir.U8Type, r)
			} else {
				r = eb.NewValue(ir.OpConvert, ir.U16Type, r)
			}
			r32 = eb.NewValue(ir.OpConvert, ir.U32Type, r)
		} else {
			r32 = eb.NewValue(ir.OpConvert, ir.U32Type, r)
		}
		dst := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.U32Type), outBase)
		dst.AuxInt = int64(i * 4)
		eb.NewValue(ir.OpStore, ir.VoidType, dst, r32)
	}
	ccRes := eb.NewValue(ir.OpCall, ir.U32Type, eb.ConstInt(ir.I32Type, -7))
	ccRes.AuxSymbol = "constChecks"
	ccDst := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.U32Type), outBase)
	ccDst.AuxInt = int64(len(cases) * 4)
	eb.NewValue(ir.OpStore, ir.VoidType, ccDst, ccRes)
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{ccRes}}

	unit := &ir.CPUUnit{
		Name:    "main68k",
		Arch:    ir.ArchM68k,
		Entry:   entry,
		Globals: []*ir.Global{outGlobal},
		Funcs:   []*ir.Func{entry, shl32, shr32, sar32, shl16, sar16, shl8, sar8, constChecks},
	}

	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit: %v", err)
	}
	img, err := Link(cu, simCodeBase, simWRAMBase)
	if err != nil {
		t.Fatalf("Link: %v", err)
	}
	sim := newSim68k(img)
	if err := sim.run(); err != nil {
		t.Fatalf("sim.run: %v", err)
	}
	outAddr := symAddrM68k(t, cu, img, outGlobal.Name)
	for i, c := range cases {
		got := simRead32(t, sim, outAddr+uint32(i*4))
		if got != c.want {
			t.Errorf("case %d %s(0x%X, %d): got 0x%08X, want 0x%08X", i, c.fn, uint32(c.val), c.cnt, got, c.want)
		}
	}
	gotConst := simRead32(t, sim, outAddr+uint32(len(cases)*4))
	if gotConst != 0xFFFFFFFE {
		t.Errorf("constChecks(-7): got 0x%08X, want 0xFFFFFFFE", gotConst)
	}
}

// Regression test for P1-C10 (m68k): __rt_memcpy / OpMemCopyDyn must have memmove overlap safety.
func TestMemcpyOverlapMemmoveSemantics(t *testing.T) {
	bufGlobal := &ir.Global{
		Name:     "overlap_buf",
		Type:     ir.ArrayType(ir.U8Type, 32),
		InitData: []byte("ABCDEFGHIJKLMNOP0123456789abcdef"),
	}
	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.U32Type}}
	b := entry.NewBlock("entry")
	base := b.NewValue(ir.OpAddrGlobal, ir.PtrType(bufGlobal.Type))
	base.AuxSymbol = bufGlobal.Name

	// 1. Overlapping forward shift (dst > src, dst = base+3, src = base+0, len = 10):
	//    "ABCDEFGHIJKLMNOP..." -> "ABCABCDEFGHIJNOP..."
	dst1 := b.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), base, b.ConstInt(ir.U32Type, 3))
	src1 := b.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), base, b.ConstInt(ir.U32Type, 0))
	b.NewValue(ir.OpMemCopyDyn, ir.VoidType, dst1, src1, b.ConstInt(ir.U32Type, 10))

	// 2. Overlapping backward shift (dst < src, dst = base+16, src = base+20, len = 8):
	//    bytes[16..32] = "0123456789abcdef" -> bytes[16..24] becomes "456789ab"
	dst2 := b.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), base, b.ConstInt(ir.U32Type, 16))
	src2 := b.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), base, b.ConstInt(ir.U32Type, 20))
	b.NewValue(ir.OpMemCopyDyn, ir.VoidType, dst2, src2, b.ConstInt(ir.U32Type, 8))

	// 3. dst == src (no-op) and len == 0 (no-op).
	b.NewValue(ir.OpMemCopyDyn, ir.VoidType, dst1, dst1, b.ConstInt(ir.U32Type, 5))
	b.NewValue(ir.OpMemCopyDyn, ir.VoidType, dst1, src1, b.ConstInt(ir.U32Type, 0))

	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{b.ConstInt(ir.U32Type, 1)}}

	unit := &ir.CPUUnit{
		Name:    "main68k",
		Arch:    ir.ArchM68k,
		Entry:   entry,
		Globals: []*ir.Global{bufGlobal},
		Funcs:   []*ir.Func{entry},
	}

	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit: %v", err)
	}
	img, err := Link(cu, simCodeBase, simWRAMBase)
	if err != nil {
		t.Fatalf("Link: %v", err)
	}
	sim := newSim68k(img)
	if err := sim.run(); err != nil {
		t.Fatalf("sim.run: %v", err)
	}
	addr := symAddrM68k(t, cu, img, bufGlobal.Name)
	got := make([]byte, 32)
	for i := range got {
		got[i] = simRead8(t, sim, addr+uint32(i))
	}
	want := "ABCABCDEFGHIJNOP456789ab89abcdef"
	if string(got) != want {
		t.Fatalf("overlap memcpy mismatch:\n got: %q\nwant: %q", string(got), want)
	}
}

// Regression test for P1-C12: guard omitFrame so large stack-param + frame functions disable omitFrame
// cleanly instead of overflowing signed int16 SP-relative displacements.
func TestOmitFrameDisabledOnInt16DispOverflow(t *testing.T) {
	// Function with 16 KB local array (<= 16384 pre-regalloc!) plus an 18 KB aggregate parameter on stack
	// (total frameSize + maxParamOff > 32767). Without the guard, omitFrame=true overflows int16 Disp(SP).
	bigLocalType := ir.ArrayType(ir.U8Type, 16000)
	bigParamType := ir.ArrayType(ir.U8Type, 18000)

	worker := &ir.Func{
		Name: "worker",
		Params: []ir.Param{
			{Name: "big", Type: bigParamType},
			{Name: "tag", Type: ir.U32Type},
		},
		Results: []*ir.Type{ir.U32Type},
	}
	locSlot := worker.AddLocal("buf", bigLocalType)
	wb := worker.NewBlock("entry")
	locAddr := wb.NewValue(ir.OpAddrLocal, ir.PtrType(bigLocalType))
	locAddr.AuxInt = int64(locSlot)
	wb.NewValue(ir.OpStore, ir.VoidType, locAddr, wb.ConstInt(ir.U8Type, 0x22))
	tag := wb.NewValue(ir.OpParam, ir.U32Type)
	tag.AuxInt = 1
	p0Addr := wb.NewValue(ir.OpParamAddr, ir.PtrType(bigParamType))
	p0Addr.AuxInt = 0
	p0First := wb.NewValue(ir.OpLoad, ir.U8Type, p0Addr)
	p0First32 := wb.NewValue(ir.OpConvert, ir.U32Type, p0First)
	locRead := wb.NewValue(ir.OpLoad, ir.U8Type, locAddr)
	locRead32 := wb.NewValue(ir.OpConvert, ir.U32Type, locRead)
	res := wb.NewValue(ir.OpAdd, ir.U32Type, tag, p0First32)
	res = wb.NewValue(ir.OpAdd, ir.U32Type, res, locRead32)
	wb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{res}}

	// Verify CompileUnit succeeds and worker uses LINK A6 (opcode 0x4E56) rather than omitFrame!
	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.U32Type}}
	eb := entry.NewBlock("entry")
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{eb.ConstInt(ir.U32Type, 0)}}

	unit := &ir.CPUUnit{
		Name:  "main68k",
		Arch:  ir.ArchM68k,
		Entry: entry,
		Funcs: []*ir.Func{entry, worker},
	}

	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}
	wDef, ok := cu.Symbols["worker"]
	if !ok {
		t.Fatalf("missing symbol worker")
	}
	firstWord := binary.BigEndian.Uint16(cu.Code[wDef.Offset : wDef.Offset+2])
	if firstWord != 0x4E56 { // LINK A6, #disp16
		t.Fatalf("expected worker to disable omitFrame and emit LINK A6 (0x4E56), got 0x%04X", firstWord)
	}
}

// End-to-end M68k execution regression tests for P0-C7 (string ordering) and P1-C11 (multi-var global init).
func TestEndToEndStringOrderingAndMultiVarGlobalInitM68k(t *testing.T) {
	src := `package main

func makePair() (int32, int32) {
	return 100, 23
}

var ga, gb = makePair()
var gc, _ = makePair()

var outFlags uint32
var outSum int32

//go:noinline
func checkStrings(a, b string) uint32 {
	var f uint32
	if a == b {
		f |= 1 << 0
	}
	if a != b {
		f |= 1 << 1
	}
	if a < b {
		f |= 1 << 2
	}
	if a <= b {
		f |= 1 << 3
	}
	if a > b {
		f |= 1 << 4
	}
	if a >= b {
		f |= 1 << 5
	}
	return f
}

func main() {
	outSum = ga + gb + gc // 100 + 23 + 100 = 223
	f1 := checkStrings("abc", "abd") // !=, <, <= -> 0b001110 = 0x0E
	f2 := checkStrings("ab", "a")    // !=, >, >= -> 0b110010 = 0x32
	f3 := checkStrings("same", "same") // ==, <=, >= -> 0b101001 = 0x29
	f4 := checkStrings("\x7f", "\x80") // unsigned byte: !=, <, <= -> 0x0E
	outFlags = f1 | (f2 << 8) | (f3 << 16) | (f4 << 24)
}
`
	sim, cu, img := compileGoAndRunM68k(t, src)
	sumAddr := symAddrM68k(t, cu, img, "m68kregtest.outSum")
	flagsAddr := symAddrM68k(t, cu, img, "m68kregtest.outFlags")
	gotSum := int32(simRead32(t, sim, sumAddr))
	if gotSum != 223 {
		t.Fatalf("multi-var global init sum: got %d, want 223", gotSum)
	}
	gotFlags := simRead32(t, sim, flagsAddr)
	wantFlags := uint32(0x0E) | (uint32(0x32) << 8) | (uint32(0x29) << 16) | (uint32(0x0E) << 24)
	if gotFlags != wantFlags {
		t.Fatalf("string ordering flags: got 0x%08X, want 0x%08X", gotFlags, wantFlags)
	}
}

func TestParityAudit_OpSarSaturationPreservesLiveCountReg(t *testing.T) {
	src := `package main

var outRes int32
var outShift uint32

//go:noinline
func sarAndKeepShift(x int32, s uint32) (int32, uint32) {
	// Keep s live across multiple arithmetic right shifts with s >= 32
	// so s is register-allocated to D2..D7 and must not be overwritten by 31.
	a := x >> s
	b := (x + 1) >> s
	return a + b, s
}

func main() {
	r, s := sarAndKeepShift(-100, 40)
	outRes = r
	outShift = s
}
`
	sim, cu, img := compileGoAndRunM68k(t, src)
	resAddr := symAddrM68k(t, cu, img, "m68kregtest.outRes")
	shiftAddr := symAddrM68k(t, cu, img, "m68kregtest.outShift")
	if got := int32(simRead32(t, sim, resAddr)); got != -2 {
		t.Fatalf("saturated OpSar sum: got %d, want -2", got)
	}
	if got := simRead32(t, sim, shiftAddr); got != 40 {
		t.Fatalf("live shift count register clobbered by OpSar saturation: got %d, want 40", got)
	}
}
