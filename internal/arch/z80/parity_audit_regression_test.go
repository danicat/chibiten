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

package z80

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/danicat/chibiten/internal/ir"
)

// Regression test for P0-C3: Patterns 3, 4, 19, 19b, 28, and 35 must NEVER eliminate
// raw immediate hardware MMIO loads (no symbol relocation), while still folding symbol-relocated RAM vars.
func TestPeepholePreservesRawImmediateMMIOLoads(t *testing.T) {
	noRet := map[string]bool{}
	var noRST [3]string

	// Pattern 3: LD (0x4000), A; LD A, (0x4000) -> must keep reload for raw MMIO!
	p3Raw := []byte{0x32, 0x00, 0x40, 0x3A, 0x00, 0x40, 0xC9}
	out, _, _, _, _ := peepholeOptimize(append([]byte(nil), p3Raw...), map[string]uint32{}, nil, nil, nil, noRet, noRST)
	if !bytes.Equal(out, p3Raw) {
		t.Fatalf("Pattern 3 eliminated raw MMIO reload: got % X, want % X", out, p3Raw)
	}
	// Pattern 3 with symbol relocs -> should fold!
	p3SymRels := []Reloc{{Offset: 1, Target: "ramVar"}, {Offset: 4, Target: "ramVar"}}
	outSym, _, _, _, _ := peepholeOptimize([]byte{0x32, 0, 0, 0x3A, 0, 0, 0xC9}, map[string]uint32{}, nil, p3SymRels, nil, noRet, noRST)
	if len(outSym) != 4 {
		t.Fatalf("Pattern 3 failed to fold relocated RAM var: got % X", outSym)
	}

	// Pattern 4: LD (0x4000), HL; LD HL, (0x4000) -> must keep reload for raw MMIO!
	p4Raw := []byte{0x22, 0x00, 0x40, 0x2A, 0x00, 0x40, 0xC9}
	out, _, _, _, _ = peepholeOptimize(append([]byte(nil), p4Raw...), map[string]uint32{}, nil, nil, nil, noRet, noRST)
	if !bytes.Equal(out, p4Raw) {
		t.Fatalf("Pattern 4 eliminated raw MMIO reload: got % X, want % X", out, p4Raw)
	}

	// Pattern 19: LD HL, (0x4000); LD A, H; CP 0x80; JR NZ, .done; LD HL, (0x4000); .done: RET
	p19Raw := []byte{0x2A, 0x00, 0x40, 0x7C, 0xFE, 0x80, 0x20, 0x03, 0x2A, 0x00, 0x40, 0xC9}
	p19Labels := map[string]uint32{".done": 11}
	p19Fixups := []localFixup{{offset: 7, label: ".done", relative: true}}
	out, _, _, _, _ = peepholeOptimize(append([]byte(nil), p19Raw...), p19Labels, p19Fixups, nil, nil, noRet, noRST)
	if len(out) != len(p19Raw) {
		t.Fatalf("Pattern 19 eliminated raw MMIO reload: got % X, want len %d", out, len(p19Raw))
	}

	// Pattern 19b: LD HL, (0x4000); LD A, H; OR L; JR Z, .done; LD HL, (0x4000); .done: RET
	p19bRaw := []byte{0x2A, 0x00, 0x40, 0x7C, 0xB5, 0x28, 0x03, 0x2A, 0x00, 0x40, 0xC9}
	p19bLabels := map[string]uint32{".done": 10}
	p19bFixups := []localFixup{{offset: 6, label: ".done", relative: true}}
	out, _, _, _, _ = peepholeOptimize(append([]byte(nil), p19bRaw...), p19bLabels, p19bFixups, nil, nil, noRet, noRST)
	if len(out) != len(p19bRaw) {
		t.Fatalf("Pattern 19b eliminated raw MMIO reload: got % X, want len %d", out, len(p19bRaw))
	}

	// Pattern 28: LD A, (0x4000); OR A; JR Z, .done; LD A, (0x4000); .done: RET
	p28Raw := []byte{0x3A, 0x00, 0x40, 0xB7, 0x28, 0x03, 0x3A, 0x00, 0x40, 0xC9}
	p28Labels := map[string]uint32{".done": 9}
	p28Fixups := []localFixup{{offset: 5, label: ".done", relative: true}}
	out, _, _, _, _ = peepholeOptimize(append([]byte(nil), p28Raw...), p28Labels, p28Fixups, nil, nil, noRet, noRST)
	if len(out) != len(p28Raw) {
		t.Fatalf("Pattern 28 eliminated raw MMIO reload: got % X, want len %d", out, len(p28Raw))
	}

	// Pattern 35: LD A, (0x4000); JR .tgt; RET; .tgt: LD A, (0x4000); RET
	p35Raw := []byte{0x3A, 0x00, 0x40, 0x18, 0x01, 0xC9, 0x3A, 0x00, 0x40, 0xC9}
	p35Labels := map[string]uint32{".tgt": 6}
	p35Fixups := []localFixup{{offset: 4, label: ".tgt", relative: true}}
	out, _, _, _, _ = peepholeOptimize(append([]byte(nil), p35Raw...), p35Labels, p35Fixups, nil, nil, noRet, noRST)
	// Count occurrences of 0x3A 0x00 0x40 (must remain 2).
	if bytes.Count(out, []byte{0x3A, 0x00, 0x40}) != 2 {
		t.Fatalf("Pattern 35 eliminated raw MMIO reload: got % X", out)
	}
}

// Regression test for P0-C4: Patterns 10, 32, 33, and 48 must NOT clobber live HL.
func TestPeepholePreservesLiveHLAcrossPatterns10_32_33_48(t *testing.T) {
	noRet := map[string]bool{}
	var noRST [3]string

	// Pattern 10 with live HL right after (LD A, (HL)): must NOT emit LD HL, sym!
	p10Live := []byte{0x3A, 0, 0, 0x3C, 0x32, 0, 0, 0x7E, 0xC9} // LD A,(s); INC A; LD (s),A; LD A,(HL); RET
	p10Rels := []Reloc{{Offset: 1, Target: "g"}, {Offset: 5, Target: "g"}}
	out, _, _, _, _ := peepholeOptimize(append([]byte(nil), p10Live...), map[string]uint32{}, nil, p10Rels, nil, noRet, noRST)
	if out[0] == 0x21 {
		t.Fatalf("Pattern 10 clobbered live HL: got % X", out)
	}

	// Pattern 32 with live HL right after (INC HL; LD A, (HL)): must NOT emit LD HL, imm16!
	p32Live := []byte{0x3E, 0x11, 0x32, 0, 0, 0x3E, 0x22, 0x32, 0, 0, 0x23, 0x7E, 0xC9}
	p32Rels := []Reloc{{Offset: 3, Target: "g", Addend: 0}, {Offset: 8, Target: "g", Addend: 1}}
	out, _, _, _, _ = peepholeOptimize(append([]byte(nil), p32Live...), map[string]uint32{}, nil, p32Rels, nil, noRet, noRST)
	if out[0] == 0x21 {
		t.Fatalf("Pattern 32 clobbered live HL: got % X", out)
	}

	// Pattern 33 with live HL right after (LD A, (HL)): must NOT emit LD HL, 0x7F11!
	p33Live := []byte{0x3E, 0x9F, 0x32, 0x11, 0x7F, 0x3E, 0xBF, 0x32, 0x11, 0x7F, 0x7E, 0xC9}
	out, _, _, _, _ = peepholeOptimize(append([]byte(nil), p33Live...), map[string]uint32{}, nil, nil, nil, noRet, noRST)
	if out[0] == 0x21 {
		t.Fatalf("Pattern 33 clobbered live HL: got % X", out)
	}

	// Pattern 48 with live HL right after (INC HL; LD A, (HL)): must NOT emit LD HL, (s1)!
	p48Live := []byte{0x3A, 0, 0, 0x32, 0, 0, 0x3A, 0, 0, 0x32, 0, 0, 0x23, 0x7E, 0xC9}
	p48Rels := []Reloc{
		{Offset: 1, Target: "src", Addend: 0},
		{Offset: 4, Target: "dst", Addend: 0},
		{Offset: 7, Target: "src", Addend: 1},
		{Offset: 10, Target: "dst", Addend: 1},
	}
	out, _, _, _, _ = peepholeOptimize(append([]byte(nil), p48Live...), map[string]uint32{}, nil, p48Rels, nil, noRet, noRST)
	if out[0] == 0x2A {
		t.Fatalf("Pattern 48 clobbered live HL: got % X", out)
	}

	// End-to-end interaction with Pattern 45c: LD B,H; LD C,L; <Pattern 32 stores>; LD H,B; LD L,C; INC HL; LD A,(HL); LD HL,0; RET
	// Pattern 45c deletes LD H,B; LD L,C, leaving HL live across the stores; Pattern 32 MUST NOT clobber it!
	p45cAnd32 := []byte{
		0x44, 0x4D, // LD B, H; LD C, L
		0x3E, 0x11, 0x32, 0, 0, // LD A, 0x11; LD (g+0), A
		0x3E, 0x22, 0x32, 0, 0, // LD A, 0x22; LD (g+1), A
		0x60, 0x69, // LD H, B; LD L, C
		0x23,       // INC HL
		0x7E,       // LD A, (HL)
		0x21, 0, 0, // LD HL, 0
		0xC9,
	}
	p45Rels := []Reloc{{Offset: 5, Target: "g", Addend: 0}, {Offset: 10, Target: "g", Addend: 1}}
	out, _, _, _, _ = peepholeOptimize(append([]byte(nil), p45cAnd32...), map[string]uint32{}, nil, p45Rels, nil, noRet, noRST)
	// Ensure HL is never overwritten before INC HL (0x23) / LD A, (HL) (0x7E) without a reload from BC!
	incIdx := bytes.IndexByte(out, 0x23)
	if incIdx >= 0 && bytes.Contains(out[:incIdx], []byte{0x21}) && !bytes.Contains(out[:incIdx], []byte{0x60, 0x69}) {
		t.Fatalf("Pattern 32 clobbered HL kept live by Pattern 45c: got % X", out)
	}
}

func runZ80SimToHalt(t *testing.T, img *LinkedImage, maxSteps int) *Sim {
	t.Helper()
	sim := NewSim(img.Binary, nil)
	for i := 0; i < maxSteps && !sim.Halted; i++ {
		if _, err := sim.Step(); err != nil {
			t.Fatalf("z80 sim error at step %d PC=0x%04X: %v", i, sim.PC, err)
		}
	}
	if !sim.Halted {
		t.Fatalf("z80 sim did not halt within %d steps (PC=0x%04X)", maxSteps, sim.PC)
	}
	return sim
}

// Regression test for P0-C5: 2-arg fastcall must preserve DE/E (arg1) when loading arg0 via loadVal16.
func TestFastCallTwoArgPreservesDEAcrossArg0Load(t *testing.T) {
	// Leaf 2-arg fastcall helper: addPtrVal(p *uint16, delta uint16) uint16 -> *p + delta.
	helper := &ir.Func{
		Name: "addPtrVal",
		Params: []ir.Param{
			{Name: "p", Type: ir.PtrType(ir.U16Type)},
			{Name: "delta", Type: ir.U16Type},
		},
		Results: []*ir.Type{ir.U16Type},
	}
	hb := helper.NewBlock("entry")
	hp0 := hb.NewValue(ir.OpParam, ir.PtrType(ir.U16Type))
	hp0.AuxInt = 0
	hp1 := hb.NewValue(ir.OpParam, ir.U16Type)
	hp1.AuxInt = 1
	loaded := hb.NewValue(ir.OpLoad, ir.U16Type, hp0)
	hsum := hb.NewValue(ir.OpAdd, ir.U16Type, loaded, hp1)
	hb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{hsum}}

	outGlob := &ir.Global{
		Name:     "res16",
		Type:     ir.U16Type,
		InitData: make([]byte, 2),
	}

	// Entry computes local struct field pointer (OpAddrLocal + OpFieldPtr -> loadVal16 uses DE!),
	// then computes arg1 right before the call so arg1 is forwarded in HL while arg0 is NOT forwarded.
	stType := &ir.Type{
		Kind:  ir.TypeStruct,
		Name:  "Box",
		Size:  4,
		Align: 2,
		Fields: []ir.Field{
			{Name: "A", Type: ir.U16Type, Offset: 0},
			{Name: "B", Type: ir.U16Type, Offset: 2},
		},
	}
	entry := &ir.Func{Name: "_entry"}
	slot := entry.AddLocal("box", stType)
	eb := entry.NewBlock("entry")
	boxAddr := eb.NewValue(ir.OpAddrLocal, ir.PtrType(stType))
	boxAddr.AuxInt = int64(slot)
	bFieldPtr := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.U16Type), boxAddr)
	bFieldPtr.AuxInt = 2
	eb.NewValue(ir.OpStore, ir.VoidType, bFieldPtr, eb.ConstInt(ir.U16Type, 0x1000))

	// Compute arg1 immediately before OpCall so arg1 is forwarded in HL.
	arg1 := eb.NewValue(ir.OpAdd, ir.U16Type, eb.ConstInt(ir.U16Type, 0x0200), eb.ConstInt(ir.U16Type, 0x0034))
	// Build fresh rematerialized OpFieldPtr(OpAddrLocal) as arg0 (not forwarded, loadVal16 clobbers DE!).
	arg0Base := eb.NewValue(ir.OpAddrLocal, ir.PtrType(stType))
	arg0Base.AuxInt = int64(slot)
	arg0 := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.U16Type), arg0Base)
	arg0.AuxInt = 2

	call := eb.NewValue(ir.OpCall, ir.U16Type, arg0, arg1)
	call.AuxSymbol = "addPtrVal"
	gAddr := eb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U16Type))
	gAddr.AuxSymbol = outGlob.Name
	eb.NewValue(ir.OpStore, ir.VoidType, gAddr, call)
	eb.Term = ir.Terminator{Kind: ir.TermTrap}

	unit := &ir.CPUUnit{
		Name:    "z80",
		Arch:    ir.ArchZ80,
		Entry:   entry,
		Globals: []*ir.Global{outGlob},
		Funcs:   []*ir.Func{entry, helper},
	}

	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit: %v", err)
	}
	img, err := Link(cu)
	if err != nil {
		t.Fatalf("Link: %v", err)
	}
	sim := runZ80SimToHalt(t, img, 20000)
	resAddr := img.Symbols[outGlob.Name]
	got := binary.LittleEndian.Uint16(sim.RAM[resAddr : resAddr+2])
	if got != 0x1234 {
		t.Fatalf("2-arg fastcall clobbered DE (arg1): got 0x%04X, want 0x1234", got)
	}
}

// Regression test for P0-C6: variable shift counts wider than 8 bits (e.g. uint16(256), uint32(256))
// must saturate cleanly instead of truncating via loadVal8 and wrapping mod 256.
func TestShiftCountWiderThan8BitsSaturates(t *testing.T) {
	mkShiftFn := func(name string, op ir.OpKind, valT, cntT *ir.Type) *ir.Func {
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
		r := b.NewValue(op, valT, p0, p1)
		b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{r}}
		return fn
	}

	shl16u16 := mkShiftFn("shl16u16", ir.OpShl, ir.U16Type, ir.U16Type)
	shr16u32 := mkShiftFn("shr16u32", ir.OpShr, ir.U16Type, ir.U32Type)
	sar16u16 := mkShiftFn("sar16u16", ir.OpSar, ir.I16Type, ir.U16Type)
	shl32u32 := mkShiftFn("shl32u32", ir.OpShl, ir.U32Type, ir.U32Type)
	sar32u32 := mkShiftFn("sar32u32", ir.OpSar, ir.I32Type, ir.U32Type)
	shl8u16 := mkShiftFn("shl8u16", ir.OpShl, ir.U8Type, ir.U16Type)

	outGlob := &ir.Global{
		Name:     "shift_out",
		Type:     ir.ArrayType(ir.U32Type, 7),
		InitData: make([]byte, 7*4),
	}

	entry := &ir.Func{Name: "_entry"}
	eb := entry.NewBlock("entry")
	outBase := eb.NewValue(ir.OpAddrGlobal, ir.PtrType(outGlob.Type))
	outBase.AuxSymbol = outGlob.Name

	storeSlot := func(idx int, v *ir.Value) {
		fp := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.U32Type), outBase)
		fp.AuxInt = int64(idx * 4)
		eb.NewValue(ir.OpStore, ir.VoidType, fp, v)
	}

	// 0: uint16(0x1234) << uint16(256) == 0 (previously 0x1234!)
	c0 := eb.NewValue(ir.OpCall, ir.U16Type, eb.ConstInt(ir.U16Type, 0x1234), eb.ConstInt(ir.U16Type, 256))
	c0.AuxSymbol = "shl16u16"
	storeSlot(0, eb.NewValue(ir.OpConvert, ir.U32Type, c0))

	// 1: uint16(0x1234) >> uint32(0x00010000) == 0
	c1 := eb.NewValue(ir.OpCall, ir.U16Type, eb.ConstInt(ir.U16Type, 0x1234), eb.ConstInt(ir.U32Type, 65536))
	c1.AuxSymbol = "shr16u32"
	storeSlot(1, eb.NewValue(ir.OpConvert, ir.U32Type, c1))

	// 2: int16(-5) >> uint16(256) == -1 (0xFFFF)
	c2 := eb.NewValue(ir.OpCall, ir.I16Type, eb.ConstInt(ir.I16Type, -5), eb.ConstInt(ir.U16Type, 256))
	c2.AuxSymbol = "sar16u16"
	storeSlot(2, eb.NewValue(ir.OpConvert, ir.U32Type, eb.NewValue(ir.OpConvert, ir.U16Type, c2)))

	// 3: uint32(0x12345678) << uint32(256) == 0
	c3 := eb.NewValue(ir.OpCall, ir.U32Type, eb.ConstInt(ir.U32Type, 0x12345678), eb.ConstInt(ir.U32Type, 256))
	c3.AuxSymbol = "shl32u32"
	storeSlot(3, c3)

	// 4: int32(-999) >> uint32(256) == -1 (0xFFFFFFFF)
	c4 := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I32Type, -999), eb.ConstInt(ir.U32Type, 256))
	c4.AuxSymbol = "sar32u32"
	storeSlot(4, eb.NewValue(ir.OpConvert, ir.U32Type, c4))

	// 5: uint8(0xAA) << uint16(256) == 0
	c5 := eb.NewValue(ir.OpCall, ir.U8Type, eb.ConstInt(ir.U8Type, 0xAA), eb.ConstInt(ir.U16Type, 256))
	c5.AuxSymbol = "shl8u16"
	storeSlot(5, eb.NewValue(ir.OpConvert, ir.U32Type, c5))

	// 6: uint16(0x0001) << uint16(4) == 0x0010 (normal in-range shift still exact)
	c6 := eb.NewValue(ir.OpCall, ir.U16Type, eb.ConstInt(ir.U16Type, 1), eb.ConstInt(ir.U16Type, 4))
	c6.AuxSymbol = "shl16u16"
	storeSlot(6, eb.NewValue(ir.OpConvert, ir.U32Type, c6))

	eb.Term = ir.Terminator{Kind: ir.TermTrap}

	unit := &ir.CPUUnit{
		Name:    "z80",
		Arch:    ir.ArchZ80,
		Entry:   entry,
		Globals: []*ir.Global{outGlob},
		Funcs:   []*ir.Func{entry, shl16u16, shr16u32, sar16u16, shl32u32, sar32u32, shl8u16},
	}

	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit: %v", err)
	}
	img, err := Link(cu)
	if err != nil {
		t.Fatalf("Link: %v", err)
	}
	sim := runZ80SimToHalt(t, img, 100000)
	base := img.Symbols[outGlob.Name]
	wants := []uint32{0, 0, 0xFFFF, 0, 0xFFFFFFFF, 0, 0x10}
	for i, want := range wants {
		got := binary.LittleEndian.Uint32(sim.RAM[base+uint16(i*4) : base+uint16(i*4)+4])
		if got != want {
			t.Errorf("slot %d: got 0x%08X, want 0x%08X", i, got, want)
		}
	}
}

// Regression test for P1-C10 (Z80): OpMemCopyDyn must have overlap-safe memmove semantics using LDDR.
func TestMemCopyDynOverlapMemmoveSemantics(t *testing.T) {
	bufGlob := &ir.Global{
		Name:     "z80_buf",
		Type:     ir.ArrayType(ir.U8Type, 32),
		InitData: []byte("ABCDEFGHIJKLMNOP0123456789abcdef"),
	}
	entry := &ir.Func{Name: "_entry"}
	b := entry.NewBlock("entry")
	base := b.NewValue(ir.OpAddrGlobal, ir.PtrType(bufGlob.Type))
	base.AuxSymbol = bufGlob.Name

	// 1. Overlapping dst > src (dst = base+3, src = base+0, len = 10)
	dst1 := b.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), base, b.ConstInt(ir.U16Type, 3))
	src1 := b.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), base, b.ConstInt(ir.U16Type, 0))
	b.NewValue(ir.OpMemCopyDyn, ir.VoidType, dst1, src1, b.ConstInt(ir.U16Type, 10))

	// 2. Overlapping dst < src (dst = base+16, src = base+20, len = 8)
	dst2 := b.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), base, b.ConstInt(ir.U16Type, 16))
	src2 := b.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), base, b.ConstInt(ir.U16Type, 20))
	b.NewValue(ir.OpMemCopyDyn, ir.VoidType, dst2, src2, b.ConstInt(ir.U16Type, 8))

	// 3. dst == src and len == 0
	b.NewValue(ir.OpMemCopyDyn, ir.VoidType, dst1, dst1, b.ConstInt(ir.U16Type, 4))
	b.NewValue(ir.OpMemCopyDyn, ir.VoidType, dst1, src1, b.ConstInt(ir.U16Type, 0))
	b.Term = ir.Terminator{Kind: ir.TermTrap}

	unit := &ir.CPUUnit{
		Name:    "z80",
		Arch:    ir.ArchZ80,
		Entry:   entry,
		Globals: []*ir.Global{bufGlob},
		Funcs:   []*ir.Func{entry},
	}

	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit: %v", err)
	}
	img, err := Link(cu)
	if err != nil {
		t.Fatalf("Link: %v", err)
	}
	sim := runZ80SimToHalt(t, img, 50000)
	addr := img.Symbols[bufGlob.Name]
	got := string(sim.RAM[addr : addr+32])
	want := "ABCABCDEFGHIJNOP456789ab89abcdef"
	if got != want {
		t.Fatalf("z80 overlap OpMemCopyDyn mismatch:\n got: %q\nwant: %q", got, want)
	}
}
