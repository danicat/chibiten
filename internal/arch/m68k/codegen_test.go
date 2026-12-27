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
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/internal/ir"
)

func TestCompileUnitSegmentsAndRelocs(t *testing.T) {
	paletteType := ir.ArrayType(ir.U16Type, 2)
	ptrToRodata := ir.PtrType(ir.U16Type)

	unit := &ir.CPUUnit{
		Name: "main68k",
		Arch: ir.ArchM68k,
		Rodata: []*ir.Global{
			{
				Name:     "ro_pal",
				Type:     paletteType,
				ReadOnly: true,
				InitData: []byte{0x0E, 0xEE, 0x00, 0x0E},
			},
		},
		Globals: []*ir.Global{
			{
				Name:     "rw_ptr",
				Type:     ptrToRodata,
				InitData: make([]byte, 4),
				Relocs: []ir.GlobalReloc{
					{Offset: 0, Target: "ro_pal", Addend: 2},
				},
			},
			{
				Name:     "rw_bss_buf",
				Type:     ir.ArrayType(ir.U8Type, 5), // odd size -> padded to 6
				InitData: make([]byte, 5),
			},
		},
	}

	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.U16Type}}
	b := entry.NewBlock("entry")
	pGlob := b.NewValue(ir.OpAddrGlobal, ir.PtrType(ptrToRodata))
	pGlob.AuxSymbol = "rw_ptr"
	ptrVal := b.NewValue(ir.OpLoad, ptrToRodata, pGlob)
	loaded := b.NewValue(ir.OpLoad, ir.U16Type, ptrVal)
	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{loaded}}
	unit.Entry = entry
	unit.Funcs = []*ir.Func{entry}

	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}

	// Verify all required runtime helper symbols exist in Code.
	for _, sym := range []string{rtSymMul32, rtSymDiv32s, rtSymDiv32u, rtSymMod32s, rtSymMod32u, rtSymMemcpy, rtSymMemset, rtSymTrap, "_entry"} {
		def, ok := cu.Symbols[sym]
		if !ok {
			t.Fatalf("missing required symbol %q", sym)
		}
		if def.Section != SecCode {
			t.Fatalf("symbol %q in section %s, want .text", sym, def.Section)
		}
	}

	if cu.Symbols["ro_pal"].Section != SecRodata {
		t.Fatalf("ro_pal section = %s, want .rodata", cu.Symbols["ro_pal"].Section)
	}
	if cu.Symbols["rw_ptr"].Section != SecData {
		t.Fatalf("rw_ptr section = %s, want .data", cu.Symbols["rw_ptr"].Section)
	}
	if cu.Symbols["rw_bss_buf"].Section != SecBSS {
		t.Fatalf("rw_bss_buf section = %s, want .bss", cu.Symbols["rw_bss_buf"].Section)
	}
	if cu.BSSSize != 6 {
		t.Fatalf("BSSSize = %d, want even-aligned 6", cu.BSSSize)
	}

	linked, err := Link(cu, 0x00000400, 0x00FF0004)
	if err != nil {
		t.Fatalf("Link failed: %v", err)
	}
	// rw_ptr in linked .data should point to RodataBase + 2.
	wantTarget := linked.RodataBase + 2
	gotTarget := binary.BigEndian.Uint32(linked.Data[0:4])
	if gotTarget != wantTarget {
		t.Fatalf("relocated rw_ptr = 0x%08X, want 0x%08X", gotTarget, wantTarget)
	}
}

func TestCodegenMMIOLoweringAndIRQ(t *testing.T) {
	fn := &ir.Func{Name: "mmio_test", Results: []*ir.Type{ir.U16Type}}
	b := fn.NewBlock("entry")

	// Disable IRQ (saving old SR), write 8/16/32 MMIO, read 16 MMIO, Nop, WaitVBlank, restore SR.
	oldSR := b.NewValue(ir.OpDisableIRQ, ir.U16Type)
	addr8 := b.ConstInt(ir.U32Type, 0x00C00011)
	val8 := b.ConstInt(ir.U8Type, 0x9F)
	b.NewValue(ir.OpMMIOStore, ir.VoidType, addr8, val8)

	addr16 := b.ConstInt(ir.U32Type, 0x00C00004)
	val16 := b.ConstInt(ir.U16Type, 0x8174)
	b.NewValue(ir.OpMMIOStore, ir.VoidType, addr16, val16)

	addr32 := b.ConstInt(ir.U32Type, 0x00A14000)
	val32 := b.ConstInt(ir.U32Type, 0x53454741)
	b.NewValue(ir.OpMMIOStore, ir.VoidType, addr32, val32)

	b.NewValue(ir.OpNop, ir.VoidType)
	b.NewValue(ir.OpWaitVBlank, ir.VoidType)
	stat := b.NewValue(ir.OpMMIOLoad, ir.U16Type, addr16)
	b.NewValue(ir.OpEnableIRQ, ir.VoidType, oldSR)
	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{stat}}

	unit := &ir.CPUUnit{
		Name:  "main68k",
		Arch:  ir.ArchM68k,
		Entry: fn,
		Funcs: []*ir.Func{fn},
	}
	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}

	entryOff := cu.Symbols["mmio_test"].Offset
	body := cu.Code[entryOff:]

	// Verify exact-width instructions appear in body in order:
	// MOVE.W SR, ... (0x40C0 or 0x40C2) + MOVE.W #$2700, SR (0x46FC 0x2700)
	if !bytes.Contains(body, []byte{0x46, 0xFC, 0x27, 0x00}) {
		t.Fatalf("missing MOVE.W #$2700, SR in emitted MMIO function")
	}
	// MOVE.B #$9F, $00C00011.L -> 0x13FC 0x009F 0x00C0 0x0011
	if !bytes.Contains(body, []byte{0x13, 0xFC, 0x00, 0x9F, 0x00, 0xC0, 0x00, 0x11}) {
		t.Fatalf("missing exact MOVE.B #$9F, $00C00011.L")
	}
	// MOVE.W #$8174, $00C00004.L -> 0x33FC 0x8174 0x00C0 0x0004
	if !bytes.Contains(body, []byte{0x33, 0xFC, 0x81, 0x74, 0x00, 0xC0, 0x00, 0x04}) {
		t.Fatalf("missing exact MOVE.W #$8174, $00C00004.L")
	}
	// MOVE.L #$53454741, $00A14000.L -> 0x23FC 0x5345 0x4741 0x00A1 0x4000
	if !bytes.Contains(body, []byte{0x23, 0xFC, 0x53, 0x45, 0x47, 0x41, 0x00, 0xA1, 0x40, 0x00}) {
		t.Fatalf("missing exact MOVE.L #$53454741, $00A14000.L")
	}
	// NOP -> 0x4E71
	if !bytes.Contains(body, []byte{0x4E, 0x71}) {
		t.Fatalf("missing NOP")
	}
	// WaitVBlank polling 0x00FF0000 -> MOVE.L $00FF0000.L, D0 (0x2039 0x00FF 0x0000) + CMP.L $00FF0000.L, D0 (0xB0B9 0x00FF 0x0000)
	if !bytes.Contains(body, []byte{0x20, 0x39, 0x00, 0xFF, 0x00, 0x00, 0xB0, 0xB9, 0x00, 0xFF, 0x00, 0x00}) {
		t.Fatalf("missing OpWaitVBlank poll sequence on 0x00FF0000")
	}
}

func TestCodegenRejectsUnsupportedArch(t *testing.T) {
	if _, err := CompileUnit(nil); err == nil {
		t.Fatalf("expected error for nil CPUUnit")
	}
	if _, err := CompileUnit(&ir.CPUUnit{Arch: ir.ArchSH2Master}); err == nil {
		t.Fatalf("expected error for SH2 unit")
	}
}

func TestCodegenStrictMC68000OpcodesOnly(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("repo root: %v", err)
	}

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
		modDir := t.TempDir()
		goMod := "module " + fx.name + "\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
		if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(fx.src), 0o644); err != nil {
			t.Fatal(err)
		}
		prog, err := ir.LoadAndLower(ir.LowerConfig{Dir: modDir}, ".")
		if err != nil {
			t.Fatalf("LoadAndLower(%s): %v", fx.name, err)
		}
		if err := ir.OptimizeProgram(prog); err != nil {
			t.Fatalf("OptimizeProgram(%s): %v", fx.name, err)
		}
		cu, err := CompileUnit(prog.Units[0])
		if err != nil {
			t.Fatalf("CompileUnit(%s): %v", fx.name, err)
		}
		if err := verifyStrictMC68000Code(cu.Code); err != nil {
			t.Fatalf("strict MC68000 check failed for %s: %v", fx.name, err)
		}
	}

	for _, tc := range []struct {
		pattern    string
		buildFlags []string
	}{
		{pattern: "./internal/bios/cdbios"},
		{pattern: "./internal/mdtest/testdata/md_parity"},
		{pattern: "./internal/mdtest/testdata/scd_single", buildFlags: []string{"-tags=chibiten_md,chibiten_scd"}},
	} {
		prog, err := ir.LoadAndLower(ir.LowerConfig{Dir: root, BuildFlags: tc.buildFlags}, tc.pattern)
		if err != nil {
			t.Fatalf("LoadAndLower(%s): %v", tc.pattern, err)
		}
		if err := ir.OptimizeProgram(prog); err != nil {
			t.Fatalf("OptimizeProgram(%s): %v", tc.pattern, err)
		}
		cu, err := CompileUnit(prog.Units[0])
		if err != nil {
			t.Fatalf("CompileUnit(%s): %v", tc.pattern, err)
		}
		if err := verifyStrictMC68000Code(cu.Code); err != nil {
			t.Fatalf("strict MC68000 check failed for %s: %v", tc.pattern, err)
		}
	}
}

func TestCodegenCrossBlockRegAllocAndLeafFrameOmission(t *testing.T) {
	// Leaf loop function with zero locals: must omit LINK/UNLK and allocate loop vars to D2-D7 without spills.
	leaf := &ir.Func{
		Name:    "leafLoop",
		Params:  []ir.Param{{Name: "n", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	entry := leaf.NewBlock("entry")
	hdr := leaf.NewBlock("hdr")
	body := leaf.NewBlock("body")
	exit := leaf.NewBlock("exit")

	nVal := entry.NewValue(ir.OpParam, ir.I32Type)
	nVal.AuxInt = 0
	entry.Term = ir.Terminator{
		Kind:   ir.TermJump,
		Target: hdr,
		Args:   []*ir.Value{entry.ConstInt(ir.I32Type, 0), entry.ConstInt(ir.I32Type, 0)},
	}
	iParam := hdr.NewParam(ir.I32Type)
	accParam := hdr.NewParam(ir.I32Type)
	cond := hdr.NewValue(ir.OpCmp, ir.BoolType, iParam, nVal)
	cond.AuxCond = ir.CondLT
	hdr.Term = ir.Terminator{Kind: ir.TermIf, Cond: cond, Then: body, Else: exit}

	nextAcc := body.NewValue(ir.OpAdd, ir.I32Type, accParam, iParam)
	nextI := body.NewValue(ir.OpAdd, ir.I32Type, iParam, body.ConstInt(ir.I32Type, 1))
	body.Term = ir.Terminator{Kind: ir.TermJump, Target: hdr, Args: []*ir.Value{nextI, nextAcc}}
	exit.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{accParam}}

	cu, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: leaf, Funcs: []*ir.Func{leaf}})
	if err != nil {
		t.Fatalf("CompileUnit(leafLoop) failed: %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code: %v", err)
	}
	sym := cu.Symbols["leafLoop"]
	bodyBytes := cu.Code[sym.Offset:]
	// Must NOT contain LINK (0x4E56) or UNLK (0x4E5E) in a leaf with zero locals.
	if bytes.Contains(bodyBytes, []byte{0x4E, 0x56}) || bytes.Contains(bodyBytes, []byte{0x4E, 0x5E}) {
		t.Fatalf("expected leafLoop without locals to omit LINK/UNLK; bytes=%x", bodyBytes)
	}
	// ADDQ.L #1, Dn -> 0x5282..0x5287 (uses D2-D7 register directly, not stack slot).
	foundAddQReg := false
	for i := 0; i+1 < len(bodyBytes); i += 2 {
		w := binary.BigEndian.Uint16(bodyBytes[i : i+2])
		if w >= 0x5282 && w <= 0x5287 {
			foundAddQReg = true
			break
		}
	}
	if !foundAddQReg {
		t.Fatalf("expected ADDQ.L #1, D2..D7 in leafLoop loop increment; bytes=%x", bodyBytes)
	}
}

func TestCodegenPeepholesMoveQAddQLeaMul16(t *testing.T) {
	ptrSt := ir.PtrType(ir.StructType("S", []ir.Field{
		{Name: "a", Type: ir.I32Type, Offset: 0},
		{Name: "b", Type: ir.I32Type, Offset: 12},
	}))
	fn := &ir.Func{
		Name: "peep",
		Params: []ir.Param{
			{Name: "p", Type: ptrSt},
			{Name: "x", Type: ir.I16Type},
			{Name: "y", Type: ir.I16Type},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	b := fn.NewBlock("entry")
	pVal := b.NewValue(ir.OpParam, ptrSt)
	pVal.AuxInt = 0
	x16 := b.NewValue(ir.OpParam, ir.I16Type)
	x16.AuxInt = 1
	y16 := b.NewValue(ir.OpParam, ir.I16Type)
	y16.AuxInt = 2
	x32 := b.NewValue(ir.OpConvert, ir.I32Type, x16)
	y32 := b.NewValue(ir.OpConvert, ir.I32Type, y16)
	prod := b.NewValue(ir.OpMul, ir.I32Type, x32, y32) // 16-bit inputs widened to i32 -> MULS.W without __rt_mul32!
	fp := b.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), pVal)
	fp.AuxInt = 12
	b.NewValue(ir.OpStore, ir.VoidType, fp, prod)
	val := b.NewValue(ir.OpAdd, ir.I32Type, prod, b.ConstInt(ir.I32Type, 5))   // ADDQ.L #5
	val2 := b.NewValue(ir.OpSub, ir.I32Type, val, b.ConstInt(ir.I32Type, 3))   // SUBQ.L #3
	val3 := b.NewValue(ir.OpAdd, ir.I32Type, val2, b.ConstInt(ir.I32Type, -7)) // SUBQ.L #7
	cNeg := b.ConstInt(ir.I32Type, -40)                                        // MOVEQ #-40
	fp2 := b.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), pVal)             // LEA 12(An), Am (multiple uses prevents store-folding)
	fp2.AuxInt = 12
	b.NewValue(ir.OpStore, ir.VoidType, fp2, val3)
	b.NewValue(ir.OpStore, ir.VoidType, fp2, cNeg)
	ret := b.NewValue(ir.OpAdd, ir.I32Type, val3, cNeg)
	b.NewValue(ir.OpStore, ir.VoidType, fp2, ret)
	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{b.ConstInt(ir.I32Type, -40)}}

	cu, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn}})
	if err != nil {
		t.Fatalf("CompileUnit(peep) failed: %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code: %v", err)
	}
	sym := cu.Symbols["peep"]
	code := cu.Code[sym.Offset:]
	// Must have NO JSR (__rt_mul32) in peep!
	if bytes.Contains(code, []byte{0x4E, 0xB9}) || bytes.Contains(code, []byte{0x4E, 0xB8}) {
		t.Fatalf("expected 16-bit widened multiply in peep to avoid __rt_mul32 JSR; code=%x", code)
	}
	// Check MULS.W, ADDQ.L #5, SUBQ.L #3, SUBQ.L #7, MOVEQ #-40 (0xD8), and LEA disp(An), Am.
	hasMulSW, hasAddQ5, hasSubQ3, hasSubQ7, hasMoveQNeg40, hasLeaDisp := false, false, false, false, false, false
	for i := 0; i+1 < len(code); i += 2 {
		w := binary.BigEndian.Uint16(code[i : i+2])
		if (w & 0xF1C0) == 0xC1C0 {
			hasMulSW = true
		}
		if (w & 0xFFF8) == 0x5A80 { // ADDQ.L #5, Dn
			hasAddQ5 = true
		}
		if (w & 0xFFF8) == 0x5780 { // SUBQ.L #3, Dn
			hasSubQ3 = true
		}
		if (w & 0xFFF8) == 0x5F80 { // SUBQ.L #7, Dn
			hasSubQ7 = true
		}
		if (w & 0xF1FF) == 0x70D8 { // MOVEQ #-40 (0xD8), Dn
			hasMoveQNeg40 = true
		}
		if (w&0xF1F8) == 0x41E8 && i+3 < len(code) && binary.BigEndian.Uint16(code[i+2:i+4]) == 12 { // LEA 12(An), Am
			hasLeaDisp = true
		}
	}
	if !hasMulSW || !hasAddQ5 || !hasSubQ3 || !hasSubQ7 || !hasMoveQNeg40 || !hasLeaDisp {
		t.Fatalf("missing expected peephole opcodes: mulSW=%v addQ5=%v subQ3=%v subQ7=%v moveQ(-40)=%v lea12=%v code=%x",
			hasMulSW, hasAddQ5, hasSubQ3, hasSubQ7, hasMoveQNeg40, hasLeaDisp, code)
	}
}

// verifyStrictMC68000Code linearly decodes all instructions in textBytes and rejects
// any 68020+ opcodes, scaled indexing, full extension words, or 32-bit branches.
func verifyStrictMC68000Code(code []byte) error {
	eaExt := func(off int, sz Size, mode, reg uint8) (int, error) {
		switch mode {
		case 0, 1, 2, 3, 4:
			return 0, nil
		case 5:
			if off+2 > len(code) {
				return 0, fmt.Errorf("truncated (d16,An) at 0x%x", off)
			}
			return 2, nil
		case 6:
			if off+2 > len(code) {
				return 0, fmt.Errorf("truncated (d8,An,Xn) at 0x%x", off)
			}
			ext := binary.BigEndian.Uint16(code[off : off+2])
			if (ext & 0x0700) != 0 {
				return 0, fmt.Errorf("68020+ brief/full extension word 0x%04x at 0x%x", ext, off)
			}
			return 2, nil
		case 7:
			switch reg {
			case 0, 2:
				if off+2 > len(code) {
					return 0, fmt.Errorf("truncated mode7 reg%d at 0x%x", reg, off)
				}
				return 2, nil
			case 1:
				if off+4 > len(code) {
					return 0, fmt.Errorf("truncated AbsL at 0x%x", off)
				}
				return 4, nil
			case 3:
				if off+2 > len(code) {
					return 0, fmt.Errorf("truncated (d8,PC,Xn) at 0x%x", off)
				}
				ext := binary.BigEndian.Uint16(code[off : off+2])
				if (ext & 0x0700) != 0 {
					return 0, fmt.Errorf("68020+ PC-indexed extension word 0x%04x at 0x%x", ext, off)
				}
				return 2, nil
			case 4:
				n := 2
				if sz == SizeL {
					n = 4
				}
				if off+n > len(code) {
					return 0, fmt.Errorf("truncated Imm at 0x%x", off)
				}
				return n, nil
			default:
				return 0, fmt.Errorf("invalid EA mode 7 reg %d at 0x%x", reg, off)
			}
		}
		return 0, nil
	}

	off := 0
	for off < len(code) {
		if off+2 > len(code) {
			return fmt.Errorf("odd trailing byte at 0x%x", off)
		}
		insPC := off
		op := binary.BigEndian.Uint16(code[off : off+2])
		off += 2
		mode := uint8((op >> 3) & 7)
		reg := uint8(op & 7)

		switch op >> 12 {
		case 0x0:
			switch {
			case op == 0x003C || op == 0x007C || op == 0x023C || op == 0x027C || op == 0x0A3C || op == 0x0A7C:
				off += 2
			case (op & 0xFF00) == 0x0E00:
				return fmt.Errorf("68010+ MOVES opcode 0x%04x at 0x%x", op, insPC)
			case (op & 0xF138) == 0x0108:
				off += 2
			case (op & 0xF100) == 0x0100:
				n, err := eaExt(off, SizeB, mode, reg)
				if err != nil {
					return err
				}
				off += n
			case (op & 0xFF00) == 0x0800:
				off += 2
				n, err := eaExt(off, SizeB, mode, reg)
				if err != nil {
					return err
				}
				off += n
			default:
				szBits := (op >> 6) & 3
				if szBits == 3 {
					return fmt.Errorf("68020+ CHK2/CMP2/CAS opcode 0x%04x at 0x%x", op, insPC)
				}
				if (op>>8) == 0x0C && mode == 7 && (reg == 2 || reg == 3) {
					return fmt.Errorf("68020+ CMPI PC-rel opcode 0x%04x at 0x%x", op, insPC)
				}
				sz := SizeB
				immLen := 2
				switch szBits {
				case 1:
					sz = SizeW
				case 2:
					sz = SizeL
					immLen = 4
				}
				off += immLen
				n, err := eaExt(off, sz, mode, reg)
				if err != nil {
					return err
				}
				off += n
			}
		case 0x1, 0x2, 0x3:
			sz := SizeB
			switch op >> 12 {
			case 0x2:
				sz = SizeL
			case 0x3:
				sz = SizeW
			}
			dstMode := uint8((op >> 6) & 7)
			dstReg := uint8((op >> 9) & 7)
			if sz == SizeB && dstMode == 1 {
				return fmt.Errorf("illegal MOVEA.B opcode 0x%04x at 0x%x", op, insPC)
			}
			n1, err := eaExt(off, sz, mode, reg)
			if err != nil {
				return err
			}
			off += n1
			n2, err := eaExt(off, sz, dstMode, dstReg)
			if err != nil {
				return err
			}
			off += n2
		case 0x4:
			switch {
			case op == 0x4E71 || op == 0x4E73 || op == 0x4E75 || op == 0x4E70 || op == 0x4E76 || op == 0x4E77 || op == 0x4AFC:
				// Fixed 1-word 68000 instructions.
			case op == 0x4E74 || op == 0x4E7A || op == 0x4E7B:
				return fmt.Errorf("68010+ control opcode 0x%04x at 0x%x", op, insPC)
			case op == 0x4E72:
				off += 2
			case (op&0xFFF0) == 0x4E40 || (op&0xFFF8) == 0x4E58 || (op&0xFFF0) == 0x4E60:
				// TRAP, UNLK, MOVE USP.
			case (op & 0xFFF8) == 0x4E50:
				off += 2 // LINK.W
			case (op & 0xFFF8) == 0x4808:
				return fmt.Errorf("68020+ LINK.L opcode 0x%04x at 0x%x", op, insPC)
			case (op & 0xFF80) == 0x4E80:
				n, err := eaExt(off, SizeL, mode, reg)
				if err != nil {
					return err
				}
				off += n
			case (op&0xFFF8) == 0x4840 || (op&0xFFF8) == 0x4880 || (op&0xFFF8) == 0x48C0:
				// SWAP, EXT.W, EXT.L
			case (op & 0xFFF8) == 0x49C0:
				return fmt.Errorf("68020+ EXTB.L opcode 0x%04x at 0x%x", op, insPC)
			case (op & 0xFF80) == 0x4C00:
				return fmt.Errorf("68020+ MULS.L/MULU.L/DIVS.L/DIVU.L opcode 0x%04x at 0x%x", op, insPC)
			case (op&0xFB80) == 0x4880 && mode >= 2:
				sz := SizeW
				if (op & 0x0040) != 0 {
					sz = SizeL
				}
				off += 2 // regmask
				n, err := eaExt(off, sz, mode, reg)
				if err != nil {
					return err
				}
				off += n
			case (op&0xFFC0) == 0x4840 && mode >= 2:
				n, err := eaExt(off, SizeL, mode, reg)
				if err != nil {
					return err
				}
				off += n
			case (op & 0xFFC0) == 0x42C0:
				return fmt.Errorf("68010+ MOVE FROM CCR opcode 0x%04x at 0x%x", op, insPC)
			case (op & 0xF9C0) == 0x40C0:
				n, err := eaExt(off, SizeW, mode, reg)
				if err != nil {
					return err
				}
				off += n
			case (op & 0xF1C0) == 0x41C0:
				n, err := eaExt(off, SizeL, mode, reg)
				if err != nil {
					return err
				}
				off += n
			case (op & 0xFF00) == 0x4A00:
				if mode == 1 || (mode == 7 && reg >= 2) {
					return fmt.Errorf("68020+ TST addressing mode opcode 0x%04x at 0x%x", op, insPC)
				}
				sz := Size([]Size{SizeB, SizeW, SizeL}[(op>>6)&3])
				n, err := eaExt(off, sz, mode, reg)
				if err != nil {
					return err
				}
				off += n
			case (op&0xF100) == 0x4000 && ((op>>6)&3) < 3:
				if mode == 1 {
					return fmt.Errorf("illegal An addressing mode in opcode 0x%04x at 0x%x", op, insPC)
				}
				sz := Size([]Size{SizeB, SizeW, SizeL}[(op>>6)&3])
				n, err := eaExt(off, sz, mode, reg)
				if err != nil {
					return err
				}
				off += n
			default:
				return fmt.Errorf("unrecognized group-4 opcode 0x%04x at 0x%x", op, insPC)
			}
		case 0x5:
			if (op & 0x00C0) == 0x00C0 {
				if mode == 1 {
					off += 2 // DBcc disp16
				} else if mode == 7 && reg >= 2 {
					return fmt.Errorf("68020+ TRAPcc opcode 0x%04x at 0x%x", op, insPC)
				} else {
					n, err := eaExt(off, SizeB, mode, reg)
					if err != nil {
						return err
					}
					off += n
				}
			} else {
				sz := Size([]Size{SizeB, SizeW, SizeL}[(op>>6)&3])
				if sz == SizeB && mode == 1 {
					return fmt.Errorf("illegal ADDQ.B/SUBQ.B An opcode 0x%04x at 0x%x", op, insPC)
				}
				n, err := eaExt(off, sz, mode, reg)
				if err != nil {
					return err
				}
				off += n
			}
		case 0x6:
			disp8 := op & 0xFF
			if disp8 == 0xFF {
				return fmt.Errorf("68020+ 32-bit branch opcode 0x%04x at 0x%x", op, insPC)
			}
			if disp8 == 0x00 {
				off += 2
			}
		case 0x7:
			if (op & 0x0100) != 0 {
				return fmt.Errorf("invalid MOVEQ opcode 0x%04x at 0x%x", op, insPC)
			}
		case 0x8, 0xC:
			opmode := (op >> 6) & 7
			if opmode == 3 || opmode == 7 {
				n, err := eaExt(off, SizeW, mode, reg)
				if err != nil {
					return err
				}
				off += n
			} else if (op&0x01F0) == 0x0100 && opmode == 4 && mode <= 1 {
				// SBCD / ABCD
			} else if (op>>12) == 0xC && (opmode == 5 || opmode == 6) && mode <= 1 {
				// EXG
			} else {
				sz := Size([]Size{SizeB, SizeW, SizeL}[opmode&3])
				n, err := eaExt(off, sz, mode, reg)
				if err != nil {
					return err
				}
				off += n
			}
		case 0x9, 0xD:
			opmode := (op >> 6) & 7
			if opmode == 3 || opmode == 7 {
				sz := SizeW
				if opmode == 7 {
					sz = SizeL
				}
				n, err := eaExt(off, sz, mode, reg)
				if err != nil {
					return err
				}
				off += n
			} else if (op&0x0130) == 0x0100 && opmode >= 4 && mode <= 1 {
				// ADDX / SUBX
			} else {
				sz := Size([]Size{SizeB, SizeW, SizeL}[opmode&3])
				n, err := eaExt(off, sz, mode, reg)
				if err != nil {
					return err
				}
				off += n
			}
		case 0xB:
			opmode := (op >> 6) & 7
			if opmode == 3 || opmode == 7 {
				sz := SizeW
				if opmode == 7 {
					sz = SizeL
				}
				n, err := eaExt(off, sz, mode, reg)
				if err != nil {
					return err
				}
				off += n
			} else if opmode >= 4 && mode == 1 {
				// CMPM
			} else {
				sz := Size([]Size{SizeB, SizeW, SizeL}[opmode&3])
				n, err := eaExt(off, sz, mode, reg)
				if err != nil {
					return err
				}
				off += n
			}
		case 0xE:
			if (op & 0x00C0) == 0x00C0 {
				if (op & 0x0800) != 0 {
					return fmt.Errorf("68020+ bitfield opcode 0x%04x at 0x%x", op, insPC)
				}
				n, err := eaExt(off, SizeW, mode, reg)
				if err != nil {
					return err
				}
				off += n
			}
		default:
			return fmt.Errorf("unrecognized/Line-A/F opcode 0x%04x at 0x%x", op, insPC)
		}
		if off > len(code) {
			return fmt.Errorf("instruction overran code buffer at 0x%x", insPC)
		}
	}
	return nil
}

func TestCodegenRelaxationSwitchDBRATailCallAndAlign256(t *testing.T) {
	// 1. Test 256-byte .rodata alignment propagation in Link().
	roUnit := &ir.CPUUnit{
		Name: "m",
		Arch: ir.ArchM68k,
		Rodata: []*ir.Global{
			{Name: "unaligned_hdr", Type: ir.U8Type, ReadOnly: true, InitData: []byte{0x42}},
			{Name: "xgm_buf", Type: ir.ArrayType(ir.U8Type, 4), Align: 256, ReadOnly: true, InitData: []byte{1, 2, 3, 4}},
		},
	}
	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I16Type}}
	eb := entry.NewBlock("entry")

	// Dense switch (>= 5 cases) inside helper called via BSR.W.
	swFn := &ir.Func{
		Name:    "dense_sw",
		Params:  []ir.Param{{Name: "k", Type: ir.I16Type}},
		Results: []*ir.Type{ir.I16Type},
	}
	sb := swFn.NewBlock("entry")
	pk := sb.NewValue(ir.OpParam, ir.I16Type)
	pk.AuxInt = 0
	var swCases []ir.SwitchCase
	for i := 0; i < 6; i++ {
		cb := swFn.NewBlock(fmt.Sprintf("c%d", i))
		cb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{cb.ConstInt(ir.I16Type, int64(100+i))}}
		swCases = append(swCases, ir.SwitchCase{Value: int64(i), Target: cb})
	}
	defB := swFn.NewBlock("def")
	defB.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{defB.ConstInt(ir.I16Type, -1)}}
	sb.Term = ir.Terminator{Kind: ir.TermSwitch, Tag: pk, Cases: swCases, Default: defB}

	// DBRA countdown loop helper: for i := int16(4); i >= 0; i-- { acc += i }
	loopFn := &ir.Func{
		Name:    "dbra_sum",
		Params:  []ir.Param{{Name: "n", Type: ir.I16Type}},
		Results: []*ir.Type{ir.I16Type},
	}
	le := loopFn.NewBlock("entry")
	lc := loopFn.NewBlock("cond")
	lb := loopFn.NewBlock("body")
	lx := loopFn.NewBlock("exit")
	ln := le.NewValue(ir.OpParam, ir.I16Type)
	ln.AuxInt = 0
	le.Term = ir.Terminator{Kind: ir.TermJump, Target: lc, Args: []*ir.Value{ln, le.ConstInt(ir.I16Type, 0)}}
	li := lc.NewParam(ir.I16Type)
	lacc := lc.NewParam(ir.I16Type)
	lcmp := lc.NewValue(ir.OpCmp, ir.BoolType, li, lc.ConstInt(ir.I16Type, 0))
	lcmp.AuxCond = ir.CondGE
	lc.Term = ir.Terminator{Kind: ir.TermIf, Cond: lcmp, Then: lb, Else: lx}
	lacc2 := lb.NewValue(ir.OpAdd, ir.I16Type, lacc, li)
	li2 := lb.NewValue(ir.OpSub, ir.I16Type, li, lb.ConstInt(ir.I16Type, 1))
	lb.Term = ir.Terminator{Kind: ir.TermJump, Target: lc, Args: []*ir.Value{li2, lacc2}}
	lx.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{lacc}}

	// _entry calls dbra_sum(4) via BSR.W and tail-calls dense_sw(3) via BRA.S/BRA.W.
	r1 := eb.NewValue(ir.OpCall, ir.I16Type, eb.ConstInt(ir.I16Type, 4))
	r1.AuxSymbol = "dbra_sum"
	_ = r1
	r2 := eb.NewValue(ir.OpCall, ir.I16Type, eb.ConstInt(ir.I16Type, 3))
	r2.AuxSymbol = "dense_sw"
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{r2}}

	roUnit.Entry = entry
	roUnit.Funcs = []*ir.Func{entry, swFn, loopFn}

	cu, err := CompileUnit(roUnit)
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code failed: %v", err)
	}
	img, err := Link(cu, 0x0000024A, 0x00FF0004)
	if err != nil {
		t.Fatalf("Link failed: %v", err)
	}
	xgmAddr := img.RodataBase + cu.Symbols["xgm_buf"].Offset
	if xgmAddr%256 != 0 {
		t.Fatalf("expected xgm_buf addr 0x%08X to be 256-byte aligned", xgmAddr)
	}

	// Verify BSR.W (0x6100) in _entry, no JSR (0x4EB9) in _entry, JMP (2,PC,D0.W) (0x4EFB) in dense_sw,
	// and DBRA (0x51C8..0x51CF) in dbra_sum.
	entryStart := cu.Symbols["_entry"].Offset
	swStart := cu.Symbols["dense_sw"].Offset
	loopStart := cu.Symbols["dbra_sum"].Offset
	entryCode := cu.Code[entryStart:swStart]
	swCode := cu.Code[swStart:loopStart]
	loopCode := cu.Code[loopStart:]

	if bytes.Contains(entryCode, []byte{0x4E, 0xB9}) {
		t.Fatalf("expected _entry intra-unit call/tailcall to relax away JSR abs.L: %x", entryCode)
	}
	if !bytes.Contains(entryCode, []byte{0x61, 0x00}) {
		t.Fatalf("expected BSR.W (61 00) in _entry: %x", entryCode)
	}
	if !bytes.Contains(swCode, []byte{0x4E, 0xFB}) {
		t.Fatalf("expected JMP (d8,PC,Xn) (4E FB) jump table in dense_sw: %x", swCode)
	}
	hasDBRA := false
	for i := 0; i+1 < len(loopCode); i += 2 {
		w := binary.BigEndian.Uint16(loopCode[i : i+2])
		if w >= 0x51C8 && w <= 0x51CF {
			hasDBRA = true
			break
		}
	}
	if !hasDBRA {
		t.Fatalf("expected DBRA Dn, label (0x51C8..0x51CF) in dbra_sum: %x", loopCode)
	}
}

func TestCodegenSharedTrapAndCompactBoundsCheck(t *testing.T) {
	fn := &ir.Func{
		Name: "bc_test",
		Params: []ir.Param{
			{Name: "idx", Type: ir.U32Type},
			{Name: "dynLen", Type: ir.U32Type},
		},
		Results: []*ir.Type{ir.U32Type},
	}
	b := fn.NewBlock("entry")
	okBlk := fn.NewBlock("ok")
	trapBlk := fn.NewBlock("trap")

	idx := b.NewValue(ir.OpParam, ir.U32Type)
	idx.AuxInt = 0
	dynLen := b.NewValue(ir.OpParam, ir.U32Type)
	dynLen.AuxInt = 1

	// Constant bound check: should emit CMPI.L #16, Dn + BCS.S + BRA.W/BRA.S __rt_trap.
	b.NewValue(ir.OpBoundsCheck, ir.VoidType, idx, b.ConstInt(ir.U32Type, 16))
	// Dynamic bound check: should emit CMP.L D1, D0 + BCS.S + BRA.W/BRA.S __rt_trap.
	b.NewValue(ir.OpBoundsCheck, ir.VoidType, idx, dynLen)

	cond := b.NewValue(ir.OpCmp, ir.BoolType, idx, b.ConstInt(ir.U32Type, 0))
	cond.AuxCond = ir.CondNE
	b.Term = ir.Terminator{Kind: ir.TermIf, Cond: cond, Then: okBlk, Else: trapBlk}

	okBlk.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{idx}}
	trapBlk.Term = ir.Terminator{Kind: ir.TermTrap, TrapMsg: "zero"}

	unit := &ir.CPUUnit{
		Name:  "main68k",
		Arch:  ir.ArchM68k,
		Entry: fn,
		Funcs: []*ir.Func{fn},
	}
	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code failed: %v", err)
	}

	trapDef, ok := cu.Symbols[rtSymTrap]
	if !ok || trapDef.Section != SecCode {
		t.Fatalf("missing %s in .text: %+v", rtSymTrap, trapDef)
	}
	// __rt_trap: MOVE #$2700, SR (46 FC 27 00) ; STOP #$2700 (4E 72 27 00) ; BRA.S -10 (60 F6)
	wantTrapStub := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00, 0x60, 0xF6}
	if int(trapDef.Offset)+len(wantTrapStub) > len(cu.Code) ||
		!bytes.Equal(cu.Code[trapDef.Offset:int(trapDef.Offset)+len(wantTrapStub)], wantTrapStub) {
		t.Fatalf("unexpected __rt_trap bytes at 0x%X: %x", trapDef.Offset, cu.Code[trapDef.Offset:])
	}

	fnCode := cu.Code[cu.Symbols["bc_test"].Offset:]
	// User function must NOT emit inline STOP #$2700 loops; all traps branch to __rt_trap.
	if bytes.Contains(fnCode, []byte{0x4E, 0x72, 0x27, 0x00}) {
		t.Fatalf("expected bc_test to jump to __rt_trap instead of inline STOP #$2700: %x", fnCode)
	}
	// Constant-bound check must emit CMPI.L #16, D0 (0C 80 00 00 00 10) or another Dn (0C 8x 00 00 00 10).
	hasCmpI16 := false
	for r := 0; r < 8; r++ {
		pat := []byte{0x0C, byte(0x80 | r), 0x00, 0x00, 0x00, 0x10}
		if bytes.Contains(fnCode, pat) {
			hasCmpI16 = true
			break
		}
	}
	if !hasCmpI16 {
		t.Fatalf("expected CMPI.L #16, Dn for constant-bound OpBoundsCheck in bc_test: %x", fnCode)
	}
	// Intra-unit jump to __rt_trap should relax away JMP abs.L (4E F9).
	if bytes.Contains(fnCode, []byte{0x4E, 0xF9}) {
		t.Fatalf("expected bc_test trap jumps to relax away JMP abs.L: %x", fnCode)
	}
}

func TestWRAMOverlayBSSLayout(t *testing.T) {
	unit := &ir.CPUUnit{
		Name: "main68k",
		Arch: ir.ArchM68k,
		Globals: []*ir.Global{
			{
				Name:     "seq_a",
				Type:     ir.ArrayType(ir.U8Type, 3), // 4 bytes after even-size
				InitData: make([]byte, 3),
			},
			// Group "scene" with slots "stage", "title", "credits" (out of alpha order + varying aligns).
			{
				Name:         "stage_buf",
				Type:         ir.ArrayType(ir.U8Type, 10),
				OverlayGroup: "scene",
				OverlaySlot:  "stage",
				InitData:     make([]byte, 10),
			},
			{
				Name:         "title_hdr",
				Type:         ir.I32Type,
				Align:        4,
				OverlayGroup: "scene",
				OverlaySlot:  "title",
				InitData:     make([]byte, 4),
			},
			{
				Name:         "title_extra",
				Type:         ir.ArrayType(ir.U8Type, 12),
				OverlayGroup: "scene",
				OverlaySlot:  "title",
				InitData:     make([]byte, 12),
			},
			{
				Name:         "credits_buf",
				Type:         ir.ArrayType(ir.U8Type, 6),
				OverlayGroup: "scene",
				OverlaySlot:  "credits",
				InitData:     make([]byte, 6),
			},
			// Second group "audio" to ensure groups lay out sequentially after max(scene).
			{
				Name:         "aud_a",
				Type:         ir.ArrayType(ir.U8Type, 8),
				OverlayGroup: "audio",
				OverlaySlot:  "sfx",
				InitData:     make([]byte, 8),
			},
			{
				Name:         "aud_b",
				Type:         ir.ArrayType(ir.U8Type, 4),
				OverlayGroup: "audio",
				OverlaySlot:  "bgm",
				InitData:     make([]byte, 4),
			},
		},
	}

	fn := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	b := fn.NewBlock("entry")
	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{b.ConstInt(ir.I32Type, 0)}}
	unit.Entry = fn
	unit.Funcs = []*ir.Func{fn}

	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}

	if got := cu.Symbols["seq_a"].Offset; got != 0 {
		t.Fatalf("seq_a offset = %d, want 0", got)
	}
	// Group "audio" comes alphabetically before "scene", starting at offset 4.
	if got := cu.Symbols["aud_b"].Offset; got != 4 {
		t.Fatalf("aud_b offset = %d, want 4", got)
	}
	if got := cu.Symbols["aud_a"].Offset; got != 4 {
		t.Fatalf("aud_a offset = %d, want 4 (overlap with aud_b)", got)
	}
	// Group "audio" advances by max(8, 4) = 8 -> bss=12.
	// Group "scene" has maxGroupAlign=4 -> groupBase = AlignUp(12, 4) = 12.
	const wantSceneBase = 12
	for _, sym := range []string{"credits_buf", "stage_buf", "title_hdr"} {
		if got := cu.Symbols[sym].Offset; got != wantSceneBase {
			t.Fatalf("%s offset = %d, want %d (overlapping slots in scene group)", sym, got, wantSceneBase)
		}
	}
	if got := cu.Symbols["title_extra"].Offset; got != wantSceneBase+4 {
		t.Fatalf("title_extra offset = %d, want %d", got, wantSceneBase+4)
	}
	// Max slot in "scene": credits=6, stage=10, title=4+12=16 -> total BSS = 12 + 16 = 28.
	if cu.BSSSize != 28 {
		t.Fatalf("BSSSize = %d, want 28", cu.BSSSize)
	}
}

func TestCodegenHotLoopOptimizationsAndNoBloat(t *testing.T) {
	// 1. Function WITHOUT ZX0/UFTC must NOT emit __rt_zx0_unpack or __rt_uftc_unpack.
	// Also exercises: stride-1 IdxD folding, post-increment (An)+ walk, upward DBRA,
	// shift-by-16 SWAP, strength-reduced mul, OpAsmWords, and OpAsm.
	fn := &ir.Func{
		Name: "hot_opt",
		Params: []ir.Param{
			{Name: "buf", Type: ir.PtrType(ir.U8Type)},
			{Name: "idx", Type: ir.I32Type},
			{Name: "x", Type: ir.I32Type},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	eb := fn.NewBlock("entry")
	pBuf := eb.NewValue(ir.OpParam, ir.PtrType(ir.U8Type))
	pBuf.AuxInt = 0
	pIdx := eb.NewValue(ir.OpParam, ir.I32Type)
	pIdx.AuxInt = 1
	pX := eb.NewValue(ir.OpParam, ir.I32Type)
	pX.AuxInt = 2

	// Stride-1 OpIndexPtr + OpLoad -> IdxD without ADD.L D1, A0.
	idxPtr := eb.NewValue(ir.OpIndexPtr, ir.PtrType(ir.U8Type), pBuf, pIdx)
	idxPtr.AuxInt = 1
	loaded := eb.NewValue(ir.OpLoad, ir.U8Type, idxPtr)
	loaded32 := eb.NewValue(ir.OpConvert, ir.I32Type, loaded)

	// Shift-by-16 -> SWAP.
	shl16 := eb.NewValue(ir.OpShl, ir.I32Type, pX, eb.ConstInt(ir.I32Type, 16))
	shr16 := eb.NewValue(ir.OpShr, ir.U32Type, eb.NewValue(ir.OpConvert, ir.U32Type, pX), eb.ConstInt(ir.U32Type, 16))
	sar16 := eb.NewValue(ir.OpSar, ir.I32Type, pX, eb.ConstInt(ir.I32Type, 16))

	// Constant multiply strength reduction by 15 & 40 (no __rt_mul32 call).
	mul15 := eb.NewValue(ir.OpMul, ir.I32Type, pX, eb.ConstInt(ir.I32Type, 15))
	mul40 := eb.NewValue(ir.OpMul, ir.I32Type, pX, eb.ConstInt(ir.I32Type, 40))

	sum := eb.NewValue(ir.OpAdd, ir.I32Type, loaded32, shl16)
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, eb.NewValue(ir.OpConvert, ir.I32Type, shr16))
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, sar16)
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, mul15)
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, mul40)

	// OpAsmWords + OpAsm.
	aw := eb.NewValue(ir.OpAsmWords, ir.VoidType)
	aw.AuxWords = []uint16{0x4E71}
	as := eb.NewValue(ir.OpAsm, ir.VoidType)
	as.AuxSymbol = "nop; moveq #1, d0; cmpi.w #1, d0; beq done; nop; done: nop"

	// Upward DBRA loop + post-increment (An)+ walk: for i := 0; i < 16; i++ { acc += *p; p += 2 }
	condB := fn.NewBlock("cond")
	bodyB := fn.NewBlock("body")
	exitB := fn.NewBlock("exit")
	eb.Term = ir.Terminator{Kind: ir.TermJump, Target: condB, Args: []*ir.Value{eb.ConstInt(ir.I32Type, 0), pBuf, sum}}

	li := condB.NewParam(ir.I32Type)
	lp := condB.NewParam(ir.PtrType(ir.U16Type))
	lacc := condB.NewParam(ir.I32Type)
	cmp := condB.NewValue(ir.OpCmp, ir.BoolType, li, condB.ConstInt(ir.I32Type, 16))
	cmp.AuxCond = ir.CondLT
	condB.Term = ir.Terminator{Kind: ir.TermIf, Cond: cmp, Then: bodyB, Else: exitB}

	elem := bodyB.NewValue(ir.OpLoad, ir.U16Type, lp)
	elem32 := bodyB.NewValue(ir.OpConvert, ir.I32Type, elem)
	acc2 := bodyB.NewValue(ir.OpAdd, ir.I32Type, lacc, elem32)
	lpNext := bodyB.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U16Type), lp, bodyB.ConstInt(ir.I32Type, 2))
	liNext := bodyB.NewValue(ir.OpAdd, ir.I32Type, li, bodyB.ConstInt(ir.I32Type, 1))
	bodyB.Term = ir.Terminator{Kind: ir.TermJump, Target: condB, Args: []*ir.Value{liNext, lpNext, acc2}}

	exitB.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{lacc}}

	unit := &ir.CPUUnit{
		Name:         "main68k",
		Arch:         ir.ArchM68k,
		HBlankSymbol: "hot_opt",
		Entry:        fn,
		Funcs:        []*ir.Func{fn},
	}
	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code failed: %v", err)
	}
	if cu.HBlankSymbol != "hot_opt" {
		t.Fatalf("HBlankSymbol = %q, want hot_opt", cu.HBlankSymbol)
	}
	if _, ok := cu.Symbols[rtSymZX0Unpack]; ok {
		t.Fatalf("did not expect %s when OpZX0Unpack unused", rtSymZX0Unpack)
	}
	if _, ok := cu.Symbols[rtSymUFTCUnpack]; ok {
		t.Fatalf("did not expect %s when OpUFTCUnpack unused", rtSymUFTCUnpack)
	}

	fnCode := cu.Code[cu.Symbols["hot_opt"].Offset:]
	// Verify SWAP (0x4840..0x4847) and DBRA (0x51C8..0x51CF) appear, and NO JSR/BSR to __rt_mul32!
	hasSwap, hasDBRA := false, false
	for i := 0; i+1 < len(fnCode); i += 2 {
		w := binary.BigEndian.Uint16(fnCode[i : i+2])
		if w >= 0x4840 && w <= 0x4847 {
			hasSwap = true
		}
		if w >= 0x51C8 && w <= 0x51CF {
			hasDBRA = true
		}
	}
	if !hasSwap {
		t.Fatalf("expected SWAP instruction for shift-by-16")
	}
	if !hasDBRA {
		t.Fatalf("expected DBRA instruction for upward loop")
	}
	if bytes.Contains(fnCode, []byte{0x4E, 0xB9}) || bytes.Contains(fnCode, []byte{0x61, 0x00}) {
		t.Fatalf("did not expect JSR/BSR call when mul15/mul40 are strength-reduced: %x", fnCode)
	}

	// Verify (An)+ is emitted for post-increment loop walk (MOVE.W (A2..A5)+, Dn -> 0x301A..0x3E1D).
	hasPostIncWordLoad := false
	for i := 0; i+1 < len(fnCode); i += 2 {
		w := binary.BigEndian.Uint16(fnCode[i : i+2])
		// MOVE.W (Am)+, Dn: top bits 0011, dst mode 000, src mode 011, src reg 2..5
		if (w&0xF1F8) == 0x3018 && (w&7) >= 2 && (w&7) <= 5 {
			hasPostIncWordLoad = true
			break
		}
	}
	if !hasPostIncWordLoad {
		t.Fatalf("expected MOVE.W (An)+, Dn for post-increment loop walk: %x", fnCode)
	}

	// Verify OpZX0Unpack / OpUFTCUnpack conditionally emit runtime helpers only when used.
	zxFn := &ir.Func{Name: "zx_only", Results: []*ir.Type{ir.I32Type}}
	zb := zxFn.NewBlock("entry")
	zRes := zb.NewValue(ir.OpZX0Unpack, ir.I32Type,
		zb.ConstInt(ir.PtrType(ir.U8Type), 0x00FF0100),
		zb.ConstInt(ir.I32Type, 64),
		zb.ConstInt(ir.PtrType(ir.U8Type), 0x00001000),
		zb.ConstInt(ir.I32Type, 16))
	zb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{zRes}}
	cuZX, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: zxFn, Funcs: []*ir.Func{zxFn}})
	if err != nil {
		t.Fatalf("CompileUnit zx_only failed: %v", err)
	}
	if err := verifyStrictMC68000Code(cuZX.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code zx_only failed: %v", err)
	}
	if _, ok := cuZX.Symbols[rtSymZX0Unpack]; !ok {
		t.Fatalf("expected %s when OpZX0Unpack is used", rtSymZX0Unpack)
	}
	if _, ok := cuZX.Symbols[rtSymUFTCUnpack]; ok {
		t.Fatalf("did not expect %s when OpUFTCUnpack is unused", rtSymUFTCUnpack)
	}

	ufFn := &ir.Func{Name: "uf_only"}
	ub := ufFn.NewBlock("entry")
	ub.NewValue(ir.OpUFTCUnpack, ir.VoidType,
		ub.ConstInt(ir.PtrType(ir.U8Type), 0x00FF0100),
		ub.ConstInt(ir.I32Type, 64),
		ub.ConstInt(ir.PtrType(ir.U8Type), 0x00001000),
		ub.ConstInt(ir.I32Type, 16),
		ub.ConstInt(ir.U16Type, 0),
		ub.ConstInt(ir.U16Type, 0))
	ub.Term = ir.Terminator{Kind: ir.TermRet}
	cuUF, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: ufFn, Funcs: []*ir.Func{ufFn}})
	if err != nil {
		t.Fatalf("CompileUnit uf_only failed: %v", err)
	}
	if err := verifyStrictMC68000Code(cuUF.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code uf_only failed: %v", err)
	}
	if _, ok := cuUF.Symbols[rtSymUFTCUnpack]; !ok {
		t.Fatalf("expected %s when OpUFTCUnpack is used", rtSymUFTCUnpack)
	}
	if _, ok := cuUF.Symbols[rtSymZX0Unpack]; ok {
		t.Fatalf("did not expect %s when OpZX0Unpack is unused", rtSymZX0Unpack)
	}
}

func TestAssembleTextOpcodesAndErrors(t *testing.T) {
	em := NewEmitter()
	src := `
		// Core mnemonics, sizes, addressing modes, and forward/backward labels
		nop
		move.w #$2700, sr
		move.w sr, d0
		moveq #-1, d1
		movea.l #$00FF0100, a0
		move.l a0, a1
		lea 16(a1), a2
		addq.l #4, d1
		subq.w #2, d1
		addi.l #$10, d1
		subi.w #1, d1
		add.l d1, d0
		sub.w d1, d0
		adda.l #8, a0
		suba.l #4, a0
		andi.w #$00FF, d0
		ori.w #$0100, d0
		eori.b #$55, d0
		clr.w (a0)+
		tst.l -(a0)
		cmp.l d1, d0
		cmpi.w #0, d0
		beq.w fwd
		bne fwd
		blt fwd
		ble fwd
		bgt fwd
		bge fwd
		bcc fwd
		bcs fwd
		bpl fwd
		bmi fwd
		bra fwd
	fwd:
		swap d0
		ext.w d0
		ext.l d0
		lsl.l #2, d0
		lsr.w #1, d0
		asr.l #1, d0
		asl.w #1, d0
		move.b (0, a0, d0.l), d2
		moveq #2, d3
	loop:
		nop
		dbra d3, loop
		rts
	`
	if err := AssembleText(em, src); err != nil {
		t.Fatalf("AssembleText failed: %v", err)
	}
	code, err := em.Bytes()
	if err != nil {
		t.Fatalf("em.Bytes failed: %v", err)
	}
	if err := verifyStrictMC68000Code(code); err != nil {
		t.Fatalf("verifyStrictMC68000Code failed: %v", err)
	}

	for _, bad := range []string{
		"bra missing_lbl",
		"dup:\nnop\ndup:\nnop",
		"bogus d0, d1",
		"moveq #2000, d0",
	} {
		if err := AssembleText(NewEmitter(), bad); err == nil {
			t.Fatalf("expected AssembleText error for %q", bad)
		}
	}
}

func TestM68kOmitFramePointerAndA6Alloc(t *testing.T) {
	// 1. Function with locals <= 16 KB and 5 live pointers across a call:
	// must omit LINK/UNLK and allocate A6 as 5th callee-saved address register.
	callee := &ir.Func{Name: "ping", Results: []*ir.Type{ir.I32Type}}
	cb := callee.NewBlock("entry")
	cb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{cb.ConstInt(ir.I32Type, 1)}}

	fn := &ir.Func{
		Name: "omit_fp_a6",
		Locals: []*ir.LocalSlot{
			{Name: "buf", Type: ir.ArrayType(ir.I32Type, 2)},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	eb := fn.NewBlock("entry")
	laddr := eb.NewValue(ir.OpAddrLocal, ir.PtrType(ir.I32Type))
	laddr.AuxInt = 0
	eb.NewValue(ir.OpStore, ir.VoidType, laddr, eb.ConstInt(ir.I32Type, 7))

	var ptrs [5]*ir.Value
	for i := 0; i < 5; i++ {
		g := eb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.I32Type))
		g.AuxSymbol = fmt.Sprintf("g%d", i)
		p := eb.NewValue(ir.OpLoad, ir.PtrType(ir.I32Type), g)
		ptrs[i] = p
	}
	call := eb.NewValue(ir.OpCall, ir.I32Type)
	call.AuxSymbol = "ping"
	sum := call
	for i := 0; i < 5; i++ {
		v := eb.NewValue(ir.OpLoad, ir.I32Type, ptrs[i])
		sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, v)
	}
	lv := eb.NewValue(ir.OpLoad, ir.I32Type, laddr)
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, lv)
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{sum}}

	var globals []*ir.Global
	for i := 0; i < 5; i++ {
		globals = append(globals, &ir.Global{
			Name:     fmt.Sprintf("g%d", i),
			Type:     ir.PtrType(ir.I32Type),
			InitData: make([]byte, 4),
		})
	}
	cu, err := CompileUnit(&ir.CPUUnit{
		Name:    "m",
		Arch:    ir.ArchM68k,
		Entry:   fn,
		Funcs:   []*ir.Func{fn, callee},
		Globals: globals,
	})
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code: %v", err)
	}

	fnOff := cu.Symbols["omit_fp_a6"].Offset
	pingOff := cu.Symbols["ping"].Offset
	fnCode := cu.Code[fnOff:pingOff]
	if bytes.Contains(fnCode, []byte{0x4E, 0x56}) || bytes.Contains(fnCode, []byte{0x4E, 0x5E}) {
		t.Fatalf("expected omit_fp_a6 to omit LINK/UNLK: %x", fnCode)
	}
	// MOVEM.L <mask>, -(SP) has opcode 0x48E7 followed by reversed mask (A6 = bit 1 of reversed word -> 0x0002? Wait: bits.Reverse16(MaskA6=0x4000) = 0x0002!).
	foundA6Save := false
	for i := 0; i+3 < len(fnCode); i += 2 {
		op := binary.BigEndian.Uint16(fnCode[i : i+2])
		if op == 0x48E7 {
			revMask := binary.BigEndian.Uint16(fnCode[i+2 : i+4])
			if (revMask & 0x0002) != 0 { // A6 in PreDec MOVEM reversed mask
				foundA6Save = true
				break
			}
		}
	}
	if !foundA6Save {
		t.Fatalf("expected A6 saved via MOVEM in omit_fp_a6 with 5 live ptrs: %x", fnCode)
	}

	// 2. Function with > 16 KB local frame must fall back to LINK A6 / UNLK A6 and NOT use A6.
	bigFn := &ir.Func{
		Name: "big_frame",
		Locals: []*ir.LocalSlot{
			{Name: "big", Type: ir.ArrayType(ir.U8Type, 16400)},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	bb := bigFn.NewBlock("entry")
	ba := bb.NewValue(ir.OpAddrLocal, ir.PtrType(ir.U8Type))
	ba.AuxInt = 0
	bb.NewValue(ir.OpStore, ir.VoidType, ba, bb.ConstInt(ir.U8Type, 42))
	bVal := bb.NewValue(ir.OpLoad, ir.U8Type, ba)
	b32 := bb.NewValue(ir.OpConvert, ir.I32Type, bVal)
	bb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{b32}}

	cuBig, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: bigFn, Funcs: []*ir.Func{bigFn}})
	if err != nil {
		t.Fatalf("CompileUnit(big_frame): %v", err)
	}
	if err := verifyStrictMC68000Code(cuBig.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code(big_frame): %v", err)
	}
	bigCode := cuBig.Code[cuBig.Symbols["big_frame"].Offset:]
	if !bytes.Contains(bigCode, []byte{0x4E, 0x56}) || !bytes.Contains(bigCode, []byte{0x4E, 0x5E}) {
		t.Fatalf("expected big_frame (>16KB) to keep LINK A6 / UNLK A6: %x", bigCode)
	}
}

func TestM68kRegisterABIAndIndirectTailCalls(t *testing.T) {
	// Verify deterministic computeCallABI assignment rules.
	aggT := ir.StructType("Pair", []ir.Field{
		{Name: "x", Type: ir.I32Type, Offset: 0},
		{Name: "y", Type: ir.I32Type, Offset: 4},
	})
	ir.LayoutType(ir.ArchM68k, aggT)
	ptrT := ir.PtrType(ir.I32Type)

	abi1 := computeCallABI([]*ir.Type{ir.I32Type, ptrT, ir.U16Type, ptrT, aggT, ir.I32Type}, 1)
	if abi1.params[0].kind != abiDReg || abi1.params[0].dreg != D0 {
		t.Fatalf("param 0 want D0, got %+v", abi1.params[0])
	}
	if abi1.params[1].kind != abiAReg || abi1.params[1].areg != A0 {
		t.Fatalf("param 1 want A0, got %+v", abi1.params[1])
	}
	if abi1.params[2].kind != abiDReg || abi1.params[2].dreg != D1 {
		t.Fatalf("param 2 want D1, got %+v", abi1.params[2])
	}
	if abi1.params[3].kind != abiStack || abi1.params[3].stackOff != 0 {
		t.Fatalf("param 3 want stack@0, got %+v", abi1.params[3])
	}
	if abi1.params[4].kind != abiStack || abi1.params[4].stackOff != 4 {
		t.Fatalf("param 4 (agg) want stack@4, got %+v", abi1.params[4])
	}
	if abi1.params[5].kind != abiStack || abi1.params[5].stackOff != 12 {
		t.Fatalf("param 5 want stack@12, got %+v", abi1.params[5])
	}
	if abi1.stackBytes != 16 {
		t.Fatalf("abi1 stackBytes = %d, want 16", abi1.stackBytes)
	}

	// When numResults >= 2, A0 is reserved for hidden tuple buffer ptr, so ptr param goes on stack.
	abi2 := computeCallABI([]*ir.Type{ir.I32Type, ptrT}, 2)
	if abi2.params[0].kind != abiDReg || abi2.params[0].dreg != D0 {
		t.Fatalf("multi-ret param 0 want D0, got %+v", abi2.params[0])
	}
	if abi2.params[1].kind != abiStack || abi2.params[1].stackOff != 0 {
		t.Fatalf("multi-ret param 1 (ptr) want stack@0, got %+v", abi2.params[1])
	}

	// Verify tail call with swapped register args uses BRA/JMP (no JSR/BSR) and parallel moves.
	callee := &ir.Func{
		Name:    "sub_pair",
		Params:  []ir.Param{{Name: "a", Type: ir.I32Type}, {Name: "b", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	cb := callee.NewBlock("entry")
	pa := cb.NewValue(ir.OpParam, ir.I32Type)
	pa.AuxInt = 0
	pb := cb.NewValue(ir.OpParam, ir.I32Type)
	pb.AuxInt = 1
	diff := cb.NewValue(ir.OpSub, ir.I32Type, pa, pb)
	cb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{diff}}

	caller := &ir.Func{
		Name:    "swap_tail",
		Params:  []ir.Param{{Name: "x", Type: ir.I32Type}, {Name: "y", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	eb := caller.NewBlock("entry")
	px := eb.NewValue(ir.OpParam, ir.I32Type)
	px.AuxInt = 0
	py := eb.NewValue(ir.OpParam, ir.I32Type)
	py.AuxInt = 1
	tc := eb.NewValue(ir.OpCall, ir.I32Type, py, px)
	tc.AuxSymbol = "sub_pair"
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{tc}}

	cu, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: caller, Funcs: []*ir.Func{caller, callee}})
	if err != nil {
		t.Fatalf("CompileUnit(swap_tail): %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code: %v", err)
	}
	callerCode := cu.Code[cu.Symbols["swap_tail"].Offset:cu.Symbols["sub_pair"].Offset]
	if bytes.Contains(callerCode, []byte{0x4E, 0xB9}) || bytes.Contains(callerCode, []byte{0x61, 0x00}) {
		t.Fatalf("expected tail call in swap_tail with no JSR/BSR: %x", callerCode)
	}
	// EXG D0, D1 (0xC141) or EXG D1, D0 (0xC340)
	if !bytes.Contains(callerCode, []byte{0xC1, 0x41}) && !bytes.Contains(callerCode, []byte{0xC3, 0x40}) {
		t.Fatalf("expected EXG D0/D1 (0xC141 or 0xC340) for swapped tail call args: %x", callerCode)
	}
}

func TestM68kCallerSavedLeafNoMovem(t *testing.T) {
	// 1. Leaf function using pointer param in A0 -> zero MOVEM / LINK / pushes.
	ptrU16 := ir.PtrType(ir.U16Type)
	leafPtr := &ir.Func{
		Name:    "leaf_ptr",
		Params:  []ir.Param{{Name: "p", Type: ptrU16}},
		Results: []*ir.Type{ir.I32Type},
	}
	lpb := leafPtr.NewBlock("entry")
	lp := lpb.NewValue(ir.OpParam, ptrU16)
	lp.AuxInt = 0
	loaded := lpb.NewValue(ir.OpLoad, ir.U16Type, lp)
	l32 := lpb.NewValue(ir.OpConvert, ir.I32Type, loaded)
	lres := lpb.NewValue(ir.OpAdd, ir.I32Type, l32, lpb.ConstInt(ir.I32Type, 5))
	lpb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{lres}}

	// 2. Leaf function using two scalar params in D0, D1 -> zero MOVEM / LINK / pushes.
	leafALU := &ir.Func{
		Name: "leaf_alu",
		Params: []ir.Param{
			{Name: "a", Type: ir.I32Type},
			{Name: "b", Type: ir.I32Type},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	lab := leafALU.NewBlock("entry")
	a := lab.NewValue(ir.OpParam, ir.I32Type)
	a.AuxInt = 0
	b := lab.NewValue(ir.OpParam, ir.I32Type)
	b.AuxInt = 1
	s1 := lab.NewValue(ir.OpAdd, ir.I32Type, a, b)
	s2 := lab.NewValue(ir.OpXor, ir.I32Type, s1, lab.ConstInt(ir.I32Type, 0x5A))
	s3 := lab.NewValue(ir.OpAdd, ir.I32Type, s2, lab.ConstInt(ir.I32Type, 12))
	lab.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{s3}}

	cu, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: leafPtr, Funcs: []*ir.Func{leafPtr, leafALU}})
	if err != nil {
		t.Fatalf("CompileUnit(leaf): %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code: %v", err)
	}
	code := cu.Code[cu.Symbols["leaf_ptr"].Offset:]
	if bytes.Contains(code, []byte{0x48, 0xE7}) || bytes.Contains(code, []byte{0x4C, 0xDF}) {
		t.Fatalf("expected leaf functions to emit zero MOVEM instructions: %x", code)
	}
	if bytes.Contains(code, []byte{0x4E, 0x56}) || bytes.Contains(code, []byte{0x4E, 0x5E}) {
		t.Fatalf("expected leaf functions to omit LINK/UNLK: %x", code)
	}
	// Must not push/pop callee-saved regs via MOVE.L reg, -(SP) (0x2F00..0x2F0F) either.
	for i := 0; i+1 < len(code); i += 2 {
		w := binary.BigEndian.Uint16(code[i : i+2])
		if w >= 0x2F00 && w <= 0x2F0F {
			t.Fatalf("unexpected callee-saved register push 0x%04X in leaf code: %x", w, code)
		}
	}
}

func TestM68kRematerializationNoSpill(t *testing.T) {
	sinkFn := &ir.Func{
		Name:   "sink_ptr",
		Params: []ir.Param{{Name: "p", Type: ir.PtrType(ir.I32Type)}},
	}
	sb := sinkFn.NewBlock("entry")
	sp := sb.NewValue(ir.OpParam, ir.PtrType(ir.I32Type))
	sp.AuxInt = 0
	sb.NewValue(ir.OpStore, ir.VoidType, sp, sb.ConstInt(ir.I32Type, 99))
	sb.Term = ir.Terminator{Kind: ir.TermRet}

	// Create 12 address values live across a call so regalloc must spill some;
	// spilled address ops must rematerialize without allocating stack spill slots.
	fn := &ir.Func{
		Name: "remat_test",
		Locals: []*ir.LocalSlot{
			{Name: "loc0", Type: ir.I32Type},
		},
		Params: []ir.Param{
			{Name: "p0", Type: ir.I32Type},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	eb := fn.NewBlock("entry")
	la := eb.NewValue(ir.OpAddrLocal, ir.PtrType(ir.I32Type))
	la.AuxInt = 0
	pa := eb.NewValue(ir.OpParamAddr, ir.PtrType(ir.I32Type))
	pa.AuxInt = 0

	var globals []*ir.Global
	var gAddrs []*ir.Value
	for i := 0; i < 10; i++ {
		name := fmt.Sprintf("rg_%d", i)
		globals = append(globals, &ir.Global{Name: name, Type: ir.I32Type, InitData: make([]byte, 4)})
		ga := eb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.I32Type))
		ga.AuxSymbol = name
		gAddrs = append(gAddrs, ga)
	}
	// Call sinkFn using each address twice across calls so they enter regalloc and spill.
	c1 := eb.NewValue(ir.OpCall, ir.VoidType, la)
	c1.AuxSymbol = "sink_ptr"
	c2 := eb.NewValue(ir.OpCall, ir.VoidType, pa)
	c2.AuxSymbol = "sink_ptr"
	for _, ga := range gAddrs {
		c := eb.NewValue(ir.OpCall, ir.VoidType, ga)
		c.AuxSymbol = "sink_ptr"
	}
	// Second use after calls forces liveness across calls (causing spills into locRemat*).
	c3 := eb.NewValue(ir.OpCall, ir.VoidType, la)
	c3.AuxSymbol = "sink_ptr"
	c4 := eb.NewValue(ir.OpCall, ir.VoidType, pa)
	c4.AuxSymbol = "sink_ptr"
	sum := eb.NewValue(ir.OpLoad, ir.I32Type, la)
	for _, ga := range gAddrs {
		v := eb.NewValue(ir.OpLoad, ir.I32Type, ga)
		sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, v)
	}
	pv := eb.NewValue(ir.OpLoad, ir.I32Type, pa)
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, pv)
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{sum}}

	cu, err := CompileUnit(&ir.CPUUnit{
		Name:    "m",
		Arch:    ir.ArchM68k,
		Entry:   fn,
		Funcs:   []*ir.Func{fn, sinkFn},
		Globals: globals,
	})
	if err != nil {
		t.Fatalf("CompileUnit(remat_test): %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code: %v", err)
	}
	// Only local0 (4B) + regParamHome[0] (4B) = 8B frame; zero spill slots for the 12 address values!
	// Verify SP frame adjust is SUBQ.L #8, SP (0x518F) / ADDQ.L #8, SP (0x508F), not a larger spill frame.
	fnCode := cu.Code[cu.Symbols["remat_test"].Offset:cu.Symbols["sink_ptr"].Offset]
	if !bytes.Contains(fnCode, []byte{0x51, 0x8F}) || !bytes.Contains(fnCode, []byte{0x50, 0x8F}) {
		t.Fatalf("expected 8-byte frame (SUBQ.L #8, SP / ADDQ.L #8, SP) with zero spill slots for remat_test: %x", fnCode)
	}
}

func TestM68kPeepholeRulesAndOverflowSafety(t *testing.T) {
	// 1. Move(SizeL, Imm(0), Dn) -> MoveQ(0, Dn) and TST elision on logic ops.
	e := NewEmitter()
	e.peepEnabled = true
	_ = e.Move(SizeL, Imm(0), Dn(D0)) // -> MOVEQ #0, D0 (0x7000)
	_ = e.Tst(SizeL, Dn(D0))          // elided!
	_ = e.MoveA(SizeL, An(A2), A3)    // preserves ccrExactTst
	_ = e.Tst(SizeL, Dn(D0))          // STILL elided!
	_ = e.Nop()                       // preserves ccrExactTst
	_ = e.Tst(SizeL, Dn(D0))          // STILL elided!
	code, err := e.Bytes()
	if err != nil {
		t.Fatalf("peep emitter 1: %v", err)
	}
	// MOVEQ #0, D0 (70 00) + MOVEA.L A2, A3 (26 4A) + NOP (4E 71) = 6 bytes.
	want := []byte{0x70, 0x00, 0x26, 0x4A, 0x4E, 0x71}
	if !bytes.Equal(code, want) {
		t.Fatalf("peep rule 1/2 got %x, want %x", code, want)
	}

	// 2. Overflow safety: Add/Sub/Neg/Cmp must NOT elide Tst.
	for _, tc := range []struct {
		name string
		emit func(em *Emitter)
	}{
		{"Add", func(em *Emitter) { _ = em.Add(SizeL, Dn(D1), Dn(D0)) }},
		{"Sub", func(em *Emitter) { _ = em.Sub(SizeL, Dn(D1), Dn(D0)) }},
		{"Neg", func(em *Emitter) { _ = em.Neg(SizeL, Dn(D0)) }},
		{"Cmp", func(em *Emitter) { _ = em.Cmp(SizeL, Dn(D1), D0) }},
	} {
		eRef := NewEmitter()
		tc.emit(eRef)
		_ = eRef.Tst(SizeL, Dn(D0))
		refBytes, _ := eRef.Bytes()

		ePeep := NewEmitter()
		ePeep.peepEnabled = true
		tc.emit(ePeep)
		_ = ePeep.Tst(SizeL, Dn(D0))
		peepBytes, _ := ePeep.Bytes()
		if !bytes.Equal(peepBytes, refBytes) {
			t.Fatalf("%s unexpectedly elided TST: got %x, want %x", tc.name, peepBytes, refBytes)
		}
	}

	// 3. Zero-offset and small-offset address folding.
	eAddr := NewEmitter()
	eAddr.peepEnabled = true
	_ = eAddr.AddA(SizeL, Imm(0), A2) // skipped
	_ = eAddr.SubA(SizeL, Imm(0), A2) // skipped
	_ = eAddr.Lea(Disp(0, A2), A2)    // skipped
	_ = eAddr.Lea(Ind(A2), A2)        // skipped
	_ = eAddr.Lea(Disp(4, A2), A2)    // -> ADDQ.L #4, A2 (0x588A)
	_ = eAddr.Lea(Disp(-6, A2), A2)   // -> SUBQ.L #6, A2 (0x5D8A)
	_ = eAddr.AddA(SizeL, Imm(3), A2) // -> ADDQ.L #3, A2 (0x568A)
	_ = eAddr.SubA(SizeL, Imm(5), A2) // -> SUBQ.L #5, A2 (0x5B8A)
	addrBytes, err := eAddr.Bytes()
	if err != nil {
		t.Fatalf("addr folding: %v", err)
	}
	wantAddr := []byte{0x58, 0x8A, 0x5D, 0x8A, 0x56, 0x8A, 0x5B, 0x8A}
	if !bytes.Equal(addrBytes, wantAddr) {
		t.Fatalf("addr folding got %x, want %x", addrBytes, wantAddr)
	}

	// 4. Duplicate MoveQ elision & CCR invalidation when ccrReg != d.
	eMQ := NewEmitter()
	eMQ.peepEnabled = true
	_ = eMQ.MoveQ(7, D1)
	_ = eMQ.MoveQ(3, D2)
	_ = eMQ.MoveQ(7, D1)       // elided, clears ccrExactTst because ccrReg was D2 != D1
	_ = eMQ.Tst(SizeL, Dn(D1)) // MUST NOT be elided!
	mqBytes, err := eMQ.Bytes()
	if err != nil {
		t.Fatalf("duplicate MoveQ: %v", err)
	}
	// MOVEQ #7, D1 (72 07) + MOVEQ #3, D2 (74 03) + TST.L D1 (4A 81)
	wantMQ := []byte{0x72, 0x07, 0x74, 0x03, 0x4A, 0x81}
	if !bytes.Equal(mqBytes, wantMQ) {
		t.Fatalf("duplicate MoveQ got %x, want %x", mqBytes, wantMQ)
	}

	// 5. Stack-slot reload folding + invalidation + MMIO untouched.
	eSlot := NewEmitter()
	eSlot.peepEnabled = true
	_ = eSlot.Move(SizeL, Dn(D2), Disp(4, SP))      // cache: 4(SP) == D2
	_ = eSlot.Move(SizeL, Disp(4, SP), Dn(D2))      // skipped!
	_ = eSlot.Move(SizeL, Disp(4, SP), Dn(D3))      // folded to MOVE.L D2, D3 (0x2602)
	_ = eSlot.Move(SizeW, Dn(D4), AbsL(0x00C00004)) // MMIO store invalidates slot cache & never cached
	_ = eSlot.Move(SizeW, AbsL(0x00C00004), Dn(D4)) // MMIO load MUST be emitted!
	slotBytes, err := eSlot.Bytes()
	if err != nil {
		t.Fatalf("slot reload: %v", err)
	}
	if !bytes.Contains(slotBytes, []byte{0x26, 0x02}) {
		t.Fatalf("expected folded MOVE.L D2, D3 (26 02) in %x", slotBytes)
	}
	if bytes.Count(slotBytes, []byte{0x00, 0xC0, 0x00, 0x04}) != 2 {
		t.Fatalf("expected both MMIO AbsL accesses preserved, got %x", slotBytes)
	}
}
