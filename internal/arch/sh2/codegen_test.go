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

package sh2

import (
	"testing"

	"github.com/danicat/chibiten/internal/ir"
)

func compileAndLinkUnit(t *testing.T, unit *ir.CPUUnit, opts CompileOptions) (*CompiledUnit, *LinkedImage) {
	t.Helper()
	cu, err := CompileUnitWithOptions(unit, opts)
	if err != nil {
		t.Fatalf("CompileUnitWithOptions: %v", err)
	}
	img, err := Link(cu, LinkConfig{
		CodeBase:    CachedROMBase + 0x400,
		CodeMaxEnd:  CachedROMBase + CartROMMaxSize,
		SDRAMBase:   CachedSDRAMBase,
		SDRAMMaxEnd: CachedSDRAMBase + SDRAMSize,
	})
	if err != nil {
		t.Fatalf("Link: %v", err)
	}
	return cu, img
}

func TestCompileMasterAndSlave(t *testing.T) {
	for _, core := range []ir.Arch{ir.ArchSH2Master, ir.ArchSH2Slave} {
		fn := &ir.Func{
			Name:    "main.entry",
			Params:  []ir.Param{{Name: "x", Type: ir.I32Type}},
			Results: []*ir.Type{ir.I32Type},
		}
		b := fn.NewBlock("entry")
		px := b.NewValue(ir.OpParam, ir.I32Type)
		px.AuxInt = 0
		res := b.NewValue(ir.OpAdd, ir.I32Type, px, b.ConstInt(ir.I32Type, 100))
		b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{res}}

		unit := &ir.CPUUnit{Name: core.String(), Arch: core, Entry: fn, Funcs: []*ir.Func{fn}}
		cu, err := CompileUnit(unit)
		if err != nil {
			t.Fatalf("CompileUnit(%s): %v", core, err)
		}
		if cu.Core != core || len(cu.Code) == 0 {
			t.Fatalf("unexpected CompiledUnit for %s", core)
		}
		img, err := Link(cu, LinkConfig{
			CodeBase:    CachedROMBase + 0x400,
			SDRAMBase:   CachedSDRAMBase,
			SDRAMMaxEnd: CachedSDRAMBase + SDRAMSize,
		})
		if err != nil {
			t.Fatalf("Link(%s): %v", core, err)
		}
		got, _ := runLinkedFunc(t, img, "main.entry", 23)
		if got != 123 {
			t.Fatalf("%s: got %d, want 123", core, got)
		}
	}
}

func TestArithmeticShiftsAndComparisons(t *testing.T) {
	fn := &ir.Func{
		Name: "main.arith",
		Params: []ir.Param{
			{Name: "a", Type: ir.I32Type},
			{Name: "b", Type: ir.I32Type},
			{Name: "sh", Type: ir.U32Type},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	b := fn.NewBlock("entry")
	a := b.NewValue(ir.OpParam, ir.I32Type)
	a.AuxInt = 0
	bp := b.NewValue(ir.OpParam, ir.I32Type)
	bp.AuxInt = 1
	sh := b.NewValue(ir.OpParam, ir.U32Type)
	sh.AuxInt = 2

	sum := b.NewValue(ir.OpAdd, ir.I32Type, a, bp)
	diff := b.NewValue(ir.OpSub, ir.I32Type, a, bp)
	prod := b.NewValue(ir.OpMul, ir.I32Type, sum, diff)       // (a+b)*(a-b) = a^2 - b^2
	shl := b.NewValue(ir.OpShl, ir.I32Type, prod, sh)        // dynamic left shift
	sar := b.NewValue(ir.OpSar, ir.I32Type, shl, b.ConstInt(ir.U32Type, 2)) // const arithmetic right shift
	x := b.NewValue(ir.OpXor, ir.I32Type, sar, b.ConstInt(ir.I32Type, 0x55))
	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{x}}

	unit := &ir.CPUUnit{Name: "sh2", Arch: ir.ArchSH2Master, Entry: fn, Funcs: []*ir.Func{fn}}
	_, img := compileAndLinkUnit(t, unit, CompileOptions{})

	tests := []struct {
		a, b int32
		sh   uint32
	}{
		{10, 3, 2},
		{-20, 5, 3},
		{1000, -999, 0},
		{7, 15, 4},
	}
	for _, tc := range tests {
		want := ((((tc.a + tc.b) * (tc.a - tc.b)) << tc.sh) >> 2) ^ 0x55
		got, _ := runLinkedFunc(t, img, "main.arith", uint32(tc.a), uint32(tc.b), tc.sh)
		if int32(got) != want {
			t.Errorf("arith(%d,%d,%d): got %d, want %d", tc.a, tc.b, tc.sh, int32(got), want)
		}
	}
}

func TestDivisionSoftwareAndHardwareDivider(t *testing.T) {
	// Build a unit with signed div, signed mod, unsigned div, unsigned mod.
	makeDivFn := func(name string, op ir.OpKind, typ *ir.Type) *ir.Func {
		fn := &ir.Func{
			Name:    name,
			Params:  []ir.Param{{Name: "a", Type: typ}, {Name: "b", Type: typ}},
			Results: []*ir.Type{typ},
		}
		b := fn.NewBlock("entry")
		a := b.NewValue(ir.OpParam, typ)
		a.AuxInt = 0
		bp := b.NewValue(ir.OpParam, typ)
		bp.AuxInt = 1
		r := b.NewValue(op, typ, a, bp)
		b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{r}}
		return fn
	}

	sdiv := makeDivFn("main.sdiv", ir.OpDiv, ir.I32Type)
	smod := makeDivFn("main.smod", ir.OpMod, ir.I32Type)
	udiv := makeDivFn("main.udiv", ir.OpDiv, ir.U32Type)
	umod := makeDivFn("main.umod", ir.OpMod, ir.U32Type)

	signedCases := []struct {
		a, b int32
	}{
		{0, 5},
		{7, 3},
		{6, 3},
		{9, 3},
		{-7, 3},
		{7, -3},
		{-7, -3},
		{1000000, 777},
		{-1000000, 777},
		{2147483647, 1},
		{2147483647, 65537},
		{-2147483648, 2},
		{-2147483648, -1},
		{42, -2147483648},
	}
	unsignedCases := []struct {
		a, b uint32
	}{
		{0, 7},
		{7, 3},
		{0xFFFFFFFF, 1},
		{0xFFFFFFFF, 2},
		{0xFFFFFFFF, 3},
		{0xFFFFFFFF, 0x80000000},
		{0x7FFFFFFF, 0x80000000},
		{0x80000000, 0x80000000},
		{0xDEADBEEF, 0x1234},
	}

	for _, mode := range []DividerMode{DividerSoftware, DividerHardware} {
		unit := &ir.CPUUnit{
			Name:  "div",
			Arch:  ir.ArchSH2Master,
			Entry: sdiv,
			Funcs: []*ir.Func{sdiv, smod, udiv, umod},
		}
		_, img := compileAndLinkUnit(t, unit, CompileOptions{DividerMode: mode})

		for _, tc := range signedCases {
			wantQ := tc.a / tc.b
			wantR := tc.a % tc.b
			gotQ, simQ := runLinkedFunc(t, img, "main.sdiv", uint32(tc.a), uint32(tc.b))
			gotR, simR := runLinkedFunc(t, img, "main.smod", uint32(tc.a), uint32(tc.b))
			if int32(gotQ) != wantQ {
				t.Errorf("mode=%d sdiv(%d,%d): got %d, want %d", mode, tc.a, tc.b, int32(gotQ), wantQ)
			}
			if int32(gotR) != wantR {
				t.Errorf("mode=%d smod(%d,%d): got %d, want %d", mode, tc.a, tc.b, int32(gotR), wantR)
			}
			if mode == DividerHardware {
				if tc.a == -2147483648 && tc.b == -1 {
					if simQ.divAccesses != 0 {
						t.Errorf("hw sdiv(INT32_MIN,-1): expected overflow guard to bypass MMIO divider, got %d accesses", simQ.divAccesses)
					}
				} else if simQ.divAccesses == 0 || !simQ.divAllIRQGuarded {
					t.Errorf("hw sdiv(%d,%d): expected IRQ-guarded divider access (accesses=%d guarded=%v)", tc.a, tc.b, simQ.divAccesses, simQ.divAllIRQGuarded)
				}
				if simR.SR&SRIMaskAll != 0 {
					t.Errorf("hw smod(%d,%d): SR IMASK not restored after division (SR=0x%X)", tc.a, tc.b, simR.SR)
				}
			}
		}

		for _, tc := range unsignedCases {
			wantQ := tc.a / tc.b
			wantR := tc.a % tc.b
			gotQ, simQ := runLinkedFunc(t, img, "main.udiv", tc.a, tc.b)
			gotR, _ := runLinkedFunc(t, img, "main.umod", tc.a, tc.b)
			if gotQ != wantQ {
				t.Errorf("mode=%d udiv(0x%X,0x%X): got 0x%X, want 0x%X", mode, tc.a, tc.b, gotQ, wantQ)
			}
			if gotR != wantR {
				t.Errorf("mode=%d umod(0x%X,0x%X): got 0x%X, want 0x%X", mode, tc.a, tc.b, gotR, wantR)
			}
			if mode == DividerHardware && tc.b >= 2 && tc.b < 0x80000000 {
				if simQ.divAccesses == 0 || !simQ.divAllIRQGuarded {
					t.Errorf("hw udiv(0x%X,0x%X): expected IRQ-guarded divider access", tc.a, tc.b)
				}
			}
		}
	}
}

func TestCallingConventionAndRegisterSpills(t *testing.T) {
	// Helper with 6 params (R4..R7 + 2 stack args) and 2 return values (R0, R1).
	helper := &ir.Func{
		Name: "main.helper",
		Params: []ir.Param{
			{Name: "p0", Type: ir.I32Type},
			{Name: "p1", Type: ir.I32Type},
			{Name: "p2", Type: ir.I32Type},
			{Name: "p3", Type: ir.I32Type},
			{Name: "p4", Type: ir.I32Type},
			{Name: "p5", Type: ir.I32Type},
		},
		Results: []*ir.Type{ir.I32Type, ir.I32Type},
	}
	hb := helper.NewBlock("entry")
	ps := make([]*ir.Value, 6)
	for i := 0; i < 6; i++ {
		p := hb.NewValue(ir.OpParam, ir.I32Type)
		p.AuxInt = int64(i)
		ps[i] = p
	}
	s01 := hb.NewValue(ir.OpAdd, ir.I32Type, ps[0], ps[1])
	s23 := hb.NewValue(ir.OpAdd, ir.I32Type, ps[2], ps[3])
	s45 := hb.NewValue(ir.OpAdd, ir.I32Type, ps[4], ps[5])
	sum := hb.NewValue(ir.OpAdd, ir.I32Type, hb.NewValue(ir.OpAdd, ir.I32Type, s01, s23), s45)
	diff := hb.NewValue(ir.OpSub, ir.I32Type, ps[5], ps[0])
	hb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{sum, diff}}

	// Caller creates 14 simultaneously live values across the call to force
	// callee-saved R8..R13 allocation AND stack spills!
	caller := &ir.Func{
		Name:    "main.caller",
		Params:  []ir.Param{{Name: "base", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	cb := caller.NewBlock("entry")
	base := cb.NewValue(ir.OpParam, ir.I32Type)
	base.AuxInt = 0

	live := make([]*ir.Value, 14)
	for i := 0; i < 14; i++ {
		live[i] = cb.NewValue(ir.OpAdd, ir.I32Type, base, cb.ConstInt(ir.I32Type, int64(i+1)))
	}
	tup := cb.NewValue(ir.OpCall, ir.TupleType(helper.Results), live[0], live[1], live[2], live[3], live[4], live[5])
	tup.AuxSymbol = "main.helper"
	r0 := cb.NewValue(ir.OpSelect, ir.I32Type, tup)
	r0.AuxInt = 0
	r1 := cb.NewValue(ir.OpSelect, ir.I32Type, tup)
	r1.AuxInt = 1

	acc := cb.NewValue(ir.OpAdd, ir.I32Type, r0, r1)
	for i := 0; i < 14; i++ {
		acc = cb.NewValue(ir.OpAdd, ir.I32Type, acc, live[i])
	}
	cb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{acc}}

	unit := &ir.CPUUnit{Name: "cc", Arch: ir.ArchSH2Master, Entry: caller, Funcs: []*ir.Func{caller, helper}}
	_, img := compileAndLinkUnit(t, unit, CompileOptions{})

	// Compute expected value for base = 10:
	// live[i] = 10 + i + 1 (11..24). sum(live[0..5]) = 11+12+13+14+15+16 = 81; diff = 16-11 = 5.
	// sum(live[0..13]) = 14*10 + 14*15/2 = 140 + 105 = 245.
	// total = 81 + 5 + 245 = 331.
	got, sim := runLinkedFunc(t, img, "main.caller", 10)
	if int32(got) != 331 {
		t.Fatalf("caller(10): got %d, want 331", int32(got))
	}
	if sim.R[15] != img.StackTop {
		t.Fatalf("SP unbalanced after call: got 0x%X, want 0x%X", sim.R[15], img.StackTop)
	}
}

func TestLoopWithCyclicBlockParams(t *testing.T) {
	// Iterative Fibonacci using cyclic block parameters (a, b) -> (b, a+b)
	// verifying parallel-copy resolution and backward CFG liveness.
	fn := &ir.Func{
		Name:    "main.fib",
		Params:  []ir.Param{{Name: "n", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	entry := fn.NewBlock("entry")
	loop := fn.NewBlock("loop")
	body := fn.NewBlock("body")
	done := fn.NewBlock("done")

	n := entry.NewValue(ir.OpParam, ir.I32Type)
	n.AuxInt = 0
	entry.Term = ir.Terminator{
		Kind:   ir.TermJump,
		Target: loop,
		Args:   []*ir.Value{n, entry.ConstInt(ir.I32Type, 0), entry.ConstInt(ir.I32Type, 1)},
	}

	iVal := loop.NewParam(ir.I32Type)
	aVal := loop.NewParam(ir.I32Type)
	bVal := loop.NewParam(ir.I32Type)
	cond := loop.NewValue(ir.OpCmp, ir.BoolType, iVal, loop.ConstInt(ir.I32Type, 0))
	cond.AuxCond = ir.CondGT
	loop.Term = ir.Terminator{Kind: ir.TermIf, Cond: cond, Then: body, Else: done}

	nextI := body.NewValue(ir.OpSub, ir.I32Type, iVal, body.ConstInt(ir.I32Type, 1))
	nextB := body.NewValue(ir.OpAdd, ir.I32Type, aVal, bVal)
	body.Term = ir.Terminator{
		Kind:   ir.TermJump,
		Target: loop,
		Args:   []*ir.Value{nextI, bVal, nextB},
	}

	done.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{aVal}}

	unit := &ir.CPUUnit{Name: "fib", Arch: ir.ArchSH2Master, Entry: fn, Funcs: []*ir.Func{fn}}
	_, img := compileAndLinkUnit(t, unit, CompileOptions{})

	got, _ := runLinkedFunc(t, img, "main.fib", 10)
	if got != 55 {
		t.Fatalf("fib(10): got %d, want 55", got)
	}
}

func TestMMIOOrderingAndCacheBarriers(t *testing.T) {
	fn := &ir.Func{
		Name:    "main.hw",
		Results: []*ir.Type{ir.U32Type},
	}
	b := fn.NewBlock("entry")

	oldSR := b.NewValue(ir.OpDisableIRQ, ir.U32Type)

	// Ordered 8, 16, 32-bit MMIO writes to 32X COMM / System regs (0x20004020+).
	a8 := b.ConstInt(ir.U32Type, int64(CommRegBase))
	a16 := b.ConstInt(ir.U32Type, int64(CommRegBase+2))
	a32 := b.ConstInt(ir.U32Type, int64(CommRegBase+4))
	b.NewValue(ir.OpMMIOStore, ir.VoidType, a8, b.ConstInt(ir.U8Type, 0xAB))
	b.NewValue(ir.OpMMIOStore, ir.VoidType, a16, b.ConstInt(ir.U16Type, 0x1234))
	b.NewValue(ir.OpMMIOStore, ir.VoidType, a32, b.ConstInt(ir.U32Type, 0xCAFEBABE))

	// Ordered MMIO reads back.
	r8 := b.NewValue(ir.OpMMIOLoad, ir.U8Type, a8)
	r16 := b.NewValue(ir.OpMMIOLoad, ir.U16Type, a16)
	r32 := b.NewValue(ir.OpMMIOLoad, ir.U32Type, a32)

	b.NewValue(ir.OpEnableIRQ, ir.VoidType, oldSR)

	// Cache barriers:
	// Invalidate [0x06000104, 0x06000104 + 29) -> [0x06000104, 0x06000120] touches 3 cache lines: 0x06000100, 0x06000110, 0x06000120!
	b.NewValue(ir.OpCacheInvalidate, ir.VoidType, b.ConstInt(ir.U32Type, 0x06000104), b.ConstInt(ir.U32Type, 29))
	// Zero-size invalidate -> 0 purge writes.
	b.NewValue(ir.OpCacheInvalidate, ir.VoidType, b.ConstInt(ir.U32Type, 0x06000200), b.ConstInt(ir.U32Type, 0))
	// Clean -> compiler write barrier (no purge writes).
	b.NewValue(ir.OpCacheClean, ir.VoidType, b.ConstInt(ir.U32Type, 0x06000300), b.ConstInt(ir.U32Type, 64))

	c8 := b.NewValue(ir.OpConvert, ir.U32Type, r8)
	c16 := b.NewValue(ir.OpConvert, ir.U32Type, r16)
	sum := b.NewValue(ir.OpAdd, ir.U32Type, b.NewValue(ir.OpAdd, ir.U32Type, c8, c16), r32)
	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{sum}}

	unit := &ir.CPUUnit{Name: "hw", Arch: ir.ArchSH2Master, Entry: fn, Funcs: []*ir.Func{fn}}
	_, img := compileAndLinkUnit(t, unit, CompileOptions{})

	got, sim := runLinkedFunc(t, img, "main.hw")
	wantSum := uint32(0xAB) + uint32(0x1234) + uint32(0xCAFEBABE)
	if got != wantSum {
		t.Fatalf("got 0x%08X, want 0x%08X", got, wantSum)
	}

	// Verify exact MMIO ordering and IRQ mask during the critical window.
	if len(sim.mmioLog) != 6 {
		t.Fatalf("expected 6 ordered MMIO events, got %d", len(sim.mmioLog))
	}
	wantEvents := []struct {
		addr    uint32
		width   int
		isWrite bool
		val     uint32
	}{
		{CommRegBase, 1, true, 0xAB},
		{CommRegBase + 2, 2, true, 0x1234},
		{CommRegBase + 4, 4, true, 0xCAFEBABE},
		{CommRegBase, 1, false, 0xAB},
		{CommRegBase + 2, 2, false, 0x1234},
		{CommRegBase + 4, 4, false, 0xCAFEBABE},
	}
	for i, w := range wantEvents {
		ev := sim.mmioLog[i]
		if ev.Addr != w.addr || ev.Width != w.width || ev.IsWrite != w.isWrite || ev.Val != w.val {
			t.Errorf("MMIO[%d] = %+v, want %+v", i, ev, w)
		}
		if (ev.SR & SRIMaskAll) != SRIMaskAll {
			t.Errorf("MMIO[%d] executed without IRQ mask set (SR=0x%X)", i, ev.SR)
		}
	}
	if (sim.SR & SRIMaskAll) != 0 {
		t.Errorf("SR IMASK not restored after OpEnableIRQ: SR=0x%X", sim.SR)
	}

	// Verify associative cache purge addresses (0x40000000 | (addr & 0x1FFFFFF0)).
	wantPurges := []uint32{0x46000100, 0x46000110, 0x46000120}
	if len(sim.purgeAddrs) != len(wantPurges) {
		t.Fatalf("purgeAddrs = %X, want %X", sim.purgeAddrs, wantPurges)
	}
	for i, wp := range wantPurges {
		if sim.purgeAddrs[i] != wp {
			t.Errorf("purge[%d] = 0x%08X, want 0x%08X", i, sim.purgeAddrs[i], wp)
		}
	}
}

func TestAggregateParamsIndirectCallAndSwitch(t *testing.T) {
	pairT := ir.StructType("Pair", []ir.Field{
		{Name: "x", Type: ir.I32Type},
		{Name: "y", Type: ir.I32Type},
	})
	ir.LayoutType(ir.ArchSH2Master, pairT)

	// sumPair(p Pair) int32
	sumPair := &ir.Func{
		Name:    "main.sumPair",
		Params:  []ir.Param{{Name: "p", Type: pairT}},
		Results: []*ir.Type{ir.I32Type},
	}
	sb := sumPair.NewBlock("entry")
	pAddr := sb.NewValue(ir.OpParamAddr, ir.PtrType(pairT))
	pAddr.AuxInt = 0
	xPtr := sb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), pAddr)
	xPtr.AuxInt = 0
	yPtr := sb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), pAddr)
	yPtr.AuxInt = 4
	xv := sb.NewValue(ir.OpLoad, ir.I32Type, xPtr)
	yv := sb.NewValue(ir.OpLoad, ir.I32Type, yPtr)
	sb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{sb.NewValue(ir.OpAdd, ir.I32Type, xv, yv)}}

	// entry(tag int32) int32: builds local Pair, calls sumPair indirectly, switches on tag.
	fn := &ir.Func{
		Name:    "main.entry",
		Params:  []ir.Param{{Name: "tag", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	slot := fn.AddLocal("pair", pairT)
	eb := fn.NewBlock("entry")
	c1 := fn.NewBlock("case1")
	c2 := fn.NewBlock("case2")
	def := fn.NewBlock("default")

	tag := eb.NewValue(ir.OpParam, ir.I32Type)
	tag.AuxInt = 0
	locPtr := eb.NewValue(ir.OpAddrLocal, ir.PtrType(pairT))
	locPtr.AuxInt = int64(slot)
	eb.NewValue(ir.OpMemZero, ir.VoidType, locPtr)
	eb.Instrs[len(eb.Instrs)-1].AuxInt = int64(pairT.Size)

	fx := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), locPtr)
	fx.AuxInt = 0
	fy := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), locPtr)
	fy.AuxInt = 4
	eb.NewValue(ir.OpStore, ir.VoidType, fx, eb.ConstInt(ir.I32Type, 17))
	eb.NewValue(ir.OpStore, ir.VoidType, fy, eb.ConstInt(ir.I32Type, 25))

	fnPtr := eb.NewValue(ir.OpAddrFunc, ir.FuncType([]*ir.Type{pairT}, []*ir.Type{ir.I32Type}))
	fnPtr.AuxSymbol = "main.sumPair"
	sumVal := eb.NewValue(ir.OpCallIndirect, ir.I32Type, fnPtr, locPtr)

	eb.Term = ir.Terminator{
		Kind: ir.TermSwitch,
		Tag:  tag,
		Cases: []ir.SwitchCase{
			{Value: 1, Target: c1},
			{Value: 2, Target: c2},
		},
		Default: def,
	}

	c1.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{c1.NewValue(ir.OpAdd, ir.I32Type, sumVal, c1.ConstInt(ir.I32Type, 10))}}
	c2.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{c2.NewValue(ir.OpAdd, ir.I32Type, sumVal, c2.ConstInt(ir.I32Type, 20))}}
	def.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{sumVal}}

	unit := &ir.CPUUnit{Name: "agg", Arch: ir.ArchSH2Master, Entry: fn, Funcs: []*ir.Func{fn, sumPair}}
	_, img := compileAndLinkUnit(t, unit, CompileOptions{})

	if got, _ := runLinkedFunc(t, img, "main.entry", 1); got != 52 {
		t.Errorf("tag=1: got %d, want 52", got)
	}
	if got, _ := runLinkedFunc(t, img, "main.entry", 2); got != 62 {
		t.Errorf("tag=2: got %d, want 62", got)
	}
	if got, _ := runLinkedFunc(t, img, "main.entry", 99); got != 42 {
		t.Errorf("tag=99: got %d, want 42", got)
	}
}

func TestSingleParamLeafDoesNotClobberR4(t *testing.T) {
	// Regression test: single-block, single-parameter leaf function that defines
	// multiple live SSA values before OpParam 0. Without a home slot for params[0],
	// linear-scan allocation assigns R4 (from callerSavedPool) to c1 and overwrites
	// the incoming argument before OpParam 0 reads it.
	fn := &ir.Func{
		Name:    "main.leaf",
		Params:  []ir.Param{{Name: "x", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	b := fn.NewBlock("entry")
	c0 := b.ConstInt(ir.I32Type, 10)
	c1 := b.ConstInt(ir.I32Type, 20)
	c2 := b.ConstInt(ir.I32Type, 30)
	px := b.NewValue(ir.OpParam, ir.I32Type)
	px.AuxInt = 0
	s0 := b.NewValue(ir.OpAdd, ir.I32Type, c0, c1)
	s1 := b.NewValue(ir.OpAdd, ir.I32Type, s0, c2)
	res := b.NewValue(ir.OpAdd, ir.I32Type, s1, px)
	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{res}}

	unit := &ir.CPUUnit{Name: "leaf", Arch: ir.ArchSH2Master, Entry: fn, Funcs: []*ir.Func{fn}}
	_, img := compileAndLinkUnit(t, unit, CompileOptions{})

	got, _ := runLinkedFunc(t, img, "main.leaf", 7)
	if int32(got) != 67 {
		t.Fatalf("leaf(7): got %d, want 67", int32(got))
	}
}

func TestMultiReturnCallLargeFramePreservesR2(t *testing.T) {
	// Regression test: 4-result TypeTuple call in a function whose frame locals
	// push tuple spill slots to FP+64 and beyond. Storing R0 via storeFP32 must
	// not clobber R2 (the 3rd return value) before it is stored.
	quad := &ir.Func{
		Name:    "main.quad",
		Params:  []ir.Param{{Name: "x", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type, ir.I32Type, ir.I32Type, ir.I32Type},
	}
	qb := quad.NewBlock("entry")
	qx := qb.NewValue(ir.OpParam, ir.I32Type)
	qx.AuxInt = 0
	r0 := qb.NewValue(ir.OpAdd, ir.I32Type, qx, qb.ConstInt(ir.I32Type, 100))
	r1 := qb.NewValue(ir.OpAdd, ir.I32Type, qx, qb.ConstInt(ir.I32Type, 200))
	r2 := qb.NewValue(ir.OpAdd, ir.I32Type, qx, qb.ConstInt(ir.I32Type, 300))
	r3 := qb.NewValue(ir.OpAdd, ir.I32Type, qx, qb.ConstInt(ir.I32Type, 400))
	qb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{r0, r1, r2, r3}}

	padType := ir.ArrayType(ir.U32Type, 20) // 80 bytes -> tuple spillOff >= 80 (>= 64)
	ir.LayoutType(ir.ArchSH2Master, padType)

	caller := &ir.Func{
		Name:    "main.caller",
		Params:  []ir.Param{{Name: "x", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	caller.AddLocal("pad", padType)
	cb := caller.NewBlock("entry")
	cx := cb.NewValue(ir.OpParam, ir.I32Type)
	cx.AuxInt = 0
	tup := cb.NewValue(ir.OpCall, ir.TupleType(quad.Results), cx)
	tup.AuxSymbol = "main.quad"
	s0 := cb.NewValue(ir.OpSelect, ir.I32Type, tup)
	s0.AuxInt = 0
	s1 := cb.NewValue(ir.OpSelect, ir.I32Type, tup)
	s1.AuxInt = 1
	s2 := cb.NewValue(ir.OpSelect, ir.I32Type, tup)
	s2.AuxInt = 2
	s3 := cb.NewValue(ir.OpSelect, ir.I32Type, tup)
	s3.AuxInt = 3

	// Weighted sum so any clobbered/swapped lane fails unambiguously:
	// s0 + 2*s1 + 3*s2 + 4*s3 for x=5: 105 + 2*205 + 3*305 + 4*405 = 105 + 410 + 915 + 1620 = 3050.
	t1 := cb.NewValue(ir.OpMul, ir.I32Type, s1, cb.ConstInt(ir.I32Type, 2))
	t2 := cb.NewValue(ir.OpMul, ir.I32Type, s2, cb.ConstInt(ir.I32Type, 3))
	t3 := cb.NewValue(ir.OpMul, ir.I32Type, s3, cb.ConstInt(ir.I32Type, 4))
	acc := cb.NewValue(ir.OpAdd, ir.I32Type, cb.NewValue(ir.OpAdd, ir.I32Type, s0, t1), cb.NewValue(ir.OpAdd, ir.I32Type, t2, t3))
	cb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{acc}}

	unit := &ir.CPUUnit{Name: "quad", Arch: ir.ArchSH2Master, Entry: caller, Funcs: []*ir.Func{caller, quad}}
	_, img := compileAndLinkUnit(t, unit, CompileOptions{})

	got, sim := runLinkedFunc(t, img, "main.caller", 5)
	if int32(got) != 3050 {
		t.Fatalf("caller(5): got %d, want 3050", int32(got))
	}
	if sim.R[15] != img.StackTop {
		t.Fatalf("SP unbalanced after 4-result call: got 0x%X, want 0x%X", sim.R[15], img.StackTop)
	}
}

func TestLargeAndUnalignedAggregateStackCopy(t *testing.T) {
	// Regression test:
	// 1. >64-byte aggregate passed by value on stack must land at exact [SP+stackOff]
	//    without shifting R2 after saving R3.
	// 2. Unaligned (Align=1) aggregate passed by value must not emit unaligned MOV.L.
	bigT := ir.ArrayType(ir.U8Type, 80) // 80 bytes (>64), Align=1
	ir.LayoutType(ir.ArchSH2Master, bigT)

	// readBig(a [80]byte) int32 -> int32(a[0]) + int32(a[79])*100
	readBig := &ir.Func{
		Name:    "main.readBig",
		Params:  []ir.Param{{Name: "a", Type: bigT}},
		Results: []*ir.Type{ir.I32Type},
	}
	rb := readBig.NewBlock("entry")
	aPtr := rb.NewValue(ir.OpParam, ir.PtrType(bigT))
	aPtr.AuxInt = 0
	p0 := rb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.U8Type), aPtr)
	p0.AuxInt = 0
	p79 := rb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.U8Type), aPtr)
	p79.AuxInt = 79
	v0 := rb.NewValue(ir.OpConvert, ir.I32Type, rb.NewValue(ir.OpLoad, ir.U8Type, p0))
	v79 := rb.NewValue(ir.OpConvert, ir.I32Type, rb.NewValue(ir.OpLoad, ir.U8Type, p79))
	scaled := rb.NewValue(ir.OpMul, ir.I32Type, v79, rb.ConstInt(ir.I32Type, 100))
	rb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{rb.NewValue(ir.OpAdd, ir.I32Type, v0, scaled)}}

	// fwdBig(a [80]byte) int32 -> readBig(a) (tests aggregate forwarding via OpParam)
	fwdBig := &ir.Func{
		Name:    "main.fwdBig",
		Params:  []ir.Param{{Name: "a", Type: bigT}},
		Results: []*ir.Type{ir.I32Type},
	}
	fb := fwdBig.NewBlock("entry")
	fa := fb.NewValue(ir.OpParam, bigT)
	fa.AuxInt = 0
	fres := fb.NewValue(ir.OpCall, ir.I32Type, fa)
	fres.AuxSymbol = "main.readBig"
	fb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{fres}}

	// entry() int32: allocates [80]byte at an unaligned offset inside a wrapper struct,
	// sets first=7, last=3, calls fwdBig(a).
	wrapT := ir.StructType("Wrap", []ir.Field{
		{Name: "pad", Type: ir.U8Type},
		{Name: "buf", Type: bigT},
	})
	ir.LayoutType(ir.ArchSH2Master, wrapT)

	entry := &ir.Func{
		Name:    "main.entry",
		Results: []*ir.Type{ir.I32Type},
	}
	slot := entry.AddLocal("w", wrapT)
	eb := entry.NewBlock("entry")
	wPtr := eb.NewValue(ir.OpAddrLocal, ir.PtrType(wrapT))
	wPtr.AuxInt = int64(slot)
	eb.NewValue(ir.OpMemZero, ir.VoidType, wPtr)
	eb.Instrs[len(eb.Instrs)-1].AuxInt = int64(wrapT.Size)

	bufPtr := eb.NewValue(ir.OpFieldPtr, ir.PtrType(bigT), wPtr)
	bufPtr.AuxInt = 1 // intentionally unaligned (+1 byte)
	b0 := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.U8Type), bufPtr)
	b0.AuxInt = 0
	b79 := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.U8Type), bufPtr)
	b79.AuxInt = 79
	eb.NewValue(ir.OpStore, ir.VoidType, b0, eb.ConstInt(ir.U8Type, 7))
	eb.NewValue(ir.OpStore, ir.VoidType, b79, eb.ConstInt(ir.U8Type, 3))

	call := eb.NewValue(ir.OpCall, ir.I32Type, bufPtr)
	call.AuxSymbol = "main.fwdBig"
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{call}}

	unit := &ir.CPUUnit{Name: "bigagg", Arch: ir.ArchSH2Master, Entry: entry, Funcs: []*ir.Func{entry, fwdBig, readBig}}
	_, img := compileAndLinkUnit(t, unit, CompileOptions{})

	got, sim := runLinkedFunc(t, img, "main.entry")
	if int32(got) != 307 {
		t.Fatalf("entry(): got %d, want 307", int32(got))
	}
	if sim.R[15] != img.StackTop {
		t.Fatalf("SP unbalanced after large aggregate call: got 0x%X, want 0x%X", sim.R[15], img.StackTop)
	}
}
