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
	"math"
	"math/bits"
	"testing"

	"github.com/danicat/chibiten/compress"
	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/ir"
)

// estimateM68kStepCycles returns an approximate MC68000 cycle count for the
// executed instruction op at pcBefore (using pcAfter to distinguish taken branches).
func estimateM68kStepCycles(s *sim68k, op uint16, pcBefore, pcAfter uint32) int {
	top := (op >> 12) & 0xF
	mode := (op >> 3) & 7
	reg := op & 7

	eaCycles := func(m, r uint16, sz Size) int {
		long := sz == SizeL
		switch m {
		case 0, 1:
			return 0
		case 2, 3:
			if long {
				return 8
			}
			return 4
		case 4:
			if long {
				return 10
			}
			return 6
		case 5:
			if long {
				return 12
			}
			return 8
		case 6:
			if long {
				return 14
			}
			return 10
		case 7:
			switch r {
			case 0, 2:
				if long {
					return 12
				}
				return 8
			case 1:
				if long {
					return 16
				}
				return 12
			case 3:
				if long {
					return 14
				}
				return 10
			case 4:
				if long {
					return 8
				}
				return 4
			}
		}
		return 4
	}

	switch top {
	case 0x1, 0x2, 0x3: // MOVE / MOVEA
		sz := SizeB
		switch top {
		case 0x2:
			sz = SizeL
		case 0x3:
			sz = SizeW
		}
		dstMode := (op >> 6) & 7
		dstReg := (op >> 9) & 7
		return 4 + eaCycles(mode, reg, sz) + eaCycles(dstMode, dstReg, sz)

	case 0x7: // MOVEQ
		return 4

	case 0x6: // BRA / BSR / Bcc
		cond := (op >> 8) & 0xF
		d8 := int8(op & 0xFF)
		if cond == 0x1 { // BSR
			return 18
		}
		if cond == 0x0 { // BRA
			return 10
		}
		fallthroughPC := pcBefore + 2
		if d8 == 0 {
			fallthroughPC = pcBefore + 4
		}
		if pcAfter != fallthroughPC {
			return 10 // branch taken
		}
		if d8 == 0 {
			return 12 // Bcc.W not taken
		}
		return 8 // Bcc.S not taken

	case 0x5: // ADDQ / SUBQ / DBcc / Scc
		if (op & 0x00C0) == 0x00C0 {
			if mode == 1 { // DBcc
				if pcAfter != pcBefore+4 {
					return 10 // loop taken
				}
				return 14 // loop expired
			}
			return 4 + eaCycles(mode, reg, SizeB)
		}
		sz := Size([]Size{SizeB, SizeW, SizeL}[(op>>6)&3])
		if mode == 0 || mode == 1 {
			if sz == SizeL || mode == 1 {
				return 8
			}
			return 4
		}
		if sz == SizeL {
			return 12 + eaCycles(mode, reg, sz)
		}
		return 8 + eaCycles(mode, reg, sz)

	case 0x8, 0xC: // OR / DIVU / DIVS / AND / MULU / MULS / EXG
		opmode := (op >> 6) & 7
		if opmode == 3 || opmode == 7 {
			ea := eaCycles(mode, reg, SizeW)
			if top == 0xC { // MULU / MULS
				return 54 + ea
			}
			if s.flagV() {
				return 18 + ea
			}
			if opmode == 7 {
				return 140 + ea
			}
			return 124 + ea
		}
		if top == 0xC && (op&0x0130) == 0x0100 && opmode >= 4 && opmode <= 6 {
			return 6 // EXG
		}
		sz := Size([]Size{SizeB, SizeW, SizeL}[opmode&3])
		if sz == SizeL {
			return 8 + eaCycles(mode, reg, sz)
		}
		return 4 + eaCycles(mode, reg, sz)

	case 0x9, 0xD: // SUB / SUBA / ADD / ADDA / ADDX / SUBX
		opmode := (op >> 6) & 7
		if opmode == 3 || opmode == 7 {
			sz := SizeW
			if opmode == 7 {
				sz = SizeL
			}
			return 8 + eaCycles(mode, reg, sz)
		}
		sz := Size([]Size{SizeB, SizeW, SizeL}[opmode&3])
		if sz == SizeL {
			return 8 + eaCycles(mode, reg, sz)
		}
		return 4 + eaCycles(mode, reg, sz)

	case 0xB: // CMP / CMPA / EOR
		opmode := (op >> 6) & 7
		if opmode == 3 || opmode == 7 {
			sz := SizeW
			if opmode == 7 {
				sz = SizeL
			}
			return 6 + eaCycles(mode, reg, sz)
		}
		sz := Size([]Size{SizeB, SizeW, SizeL}[opmode&3])
		if sz == SizeL {
			return 6 + eaCycles(mode, reg, sz)
		}
		return 4 + eaCycles(mode, reg, sz)

	case 0xE: // Shifts / Rotates
		if (op & 0x00C0) == 0x00C0 {
			return 8 + eaCycles(mode, reg, SizeW)
		}
		sz := Size([]Size{SizeB, SizeW, SizeL}[(op>>6)&3])
		var cnt int
		if (op & 0x0020) != 0 {
			cnt = int(s.d[(op>>9)&7] & 63)
		} else {
			cnt = int((op >> 9) & 7)
			if cnt == 0 {
				cnt = 8
			}
		}
		base := 6
		if sz == SizeL {
			base = 8
		}
		return base + 2*cnt

	case 0x0: // Immediate ALU / Bit ops
		if (op & 0xFF00) == 0x0800 {
			if mode == 0 {
				return 12
			}
			return 12 + eaCycles(mode, reg, SizeB)
		}
		if (op & 0x0100) != 0 {
			if mode == 0 {
				return 8
			}
			return 8 + eaCycles(mode, reg, SizeB)
		}
		sz := Size([]Size{SizeB, SizeW, SizeL}[(op>>6)&3])
		if sz == SizeL {
			return 14 + eaCycles(mode, reg, sz)
		}
		return 8 + eaCycles(mode, reg, sz)

	case 0x4:
		switch {
		case op == 0x4E75:
			return 16
		case op == 0x4E71:
			return 4
		case (op & 0xFFC0) == 0x4E80:
			return 20
		case (op & 0xFFC0) == 0x4EC0:
			return 12
		case (op&0xFFF8) == 0x4840 || (op&0xFFF8) == 0x4880 || (op&0xFFF8) == 0x48C0:
			return 4
		case (op & 0xFB80) == 0x4880:
			w, _ := s.readMem(pcBefore+2, SizeW)
			n := bits.OnesCount16(uint16(w))
			if (op & 0x0400) != 0 {
				return 12 + 8*n
			}
			return 8 + 8*n
		case (op & 0xF1C0) == 0x41C0:
			return 4 + eaCycles(mode, reg, SizeW)
		case (op & 0xF9C0) == 0x40C0: // MOVE SR/CCR
			return 12
		case (op & 0xFF00) == 0x4200: // CLR
			sz := Size([]Size{SizeB, SizeW, SizeL}[(op>>6)&3])
			if mode == 0 {
				if sz == SizeL {
					return 6
				}
				return 4
			}
			return 8 + eaCycles(mode, reg, sz)
		case (op&0xFF00) == 0x4400 || (op&0xFF00) == 0x4600: // NEG / NOT
			sz := Size([]Size{SizeB, SizeW, SizeL}[(op>>6)&3])
			if mode == 0 && sz == SizeL {
				return 6
			}
			return 4 + eaCycles(mode, reg, sz)
		case (op & 0xFF00) == 0x4A00:
			return 4 + eaCycles(mode, reg, Size([]Size{SizeB, SizeW, SizeL}[(op>>6)&3]))
		}
	}
	return 8
}

func runSimWithCycles(sim *sim68k) (int, error) {
	cycles := 0
	for !sim.halted {
		if sim.pc == simReturnSentry {
			return cycles, nil
		}
		sim.steps++
		if sim.steps > sim.maxSteps {
			return cycles, fmt.Errorf("simulation step limit %d exceeded at PC=0x%06X", sim.maxSteps, sim.pc)
		}
		pcBefore := sim.pc
		opW, err := sim.readMem(pcBefore, SizeW)
		if err != nil {
			return cycles, err
		}
		if err := sim.step(); err != nil {
			return cycles, err
		}
		cycles += estimateM68kStepCycles(sim, uint16(opW), pcBefore, sim.pc)
	}
	return cycles, nil
}

// inspectCodeCalls linearly decodes valid MC68000 machine code and counts
// BSR, JSR, and RTS instructions inside the given slice.
func inspectCodeCalls(code []byte) (bsrCount, jsrCount, rtsCount int, err error) {
	eaExt := func(off int, sz Size, mode, reg uint8) (int, error) {
		switch mode {
		case 0, 1, 2, 3, 4:
			return 0, nil
		case 5, 6:
			return 2, nil
		case 7:
			switch reg {
			case 0, 2, 3:
				return 2, nil
			case 1:
				return 4, nil
			case 4:
				if sz == SizeL {
					return 4, nil
				}
				return 2, nil
			}
		}
		return 0, fmt.Errorf("invalid EA mode %d reg %d at 0x%x", mode, reg, off)
	}

	off := 0
	for off < len(code) {
		op := binary.BigEndian.Uint16(code[off : off+2])
		off += 2
		mode := uint8((op >> 3) & 7)
		reg := uint8(op & 7)

		switch op >> 12 {
		case 0x0:
			switch {
			case op == 0x003C || op == 0x007C || op == 0x023C || op == 0x027C || op == 0x0A3C || op == 0x0A7C:
				off += 2
			case (op & 0xF138) == 0x0108:
				off += 2
			case (op & 0xF100) == 0x0100:
				n, e := eaExt(off, SizeB, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			case (op & 0xFF00) == 0x0800:
				off += 2
				n, e := eaExt(off, SizeB, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			default:
				szBits := (op >> 6) & 3
				sz := Size([]Size{SizeB, SizeW, SizeL}[szBits])
				if sz == SizeL {
					off += 4
				} else {
					off += 2
				}
				n, e := eaExt(off, sz, mode, reg)
				if e != nil {
					return 0, 0, 0, e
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
			n1, e := eaExt(off, sz, mode, reg)
			if e != nil {
				return 0, 0, 0, e
			}
			off += n1
			n2, e := eaExt(off, sz, dstMode, dstReg)
			if e != nil {
				return 0, 0, 0, e
			}
			off += n2
		case 0x4:
			switch {
			case op == 0x4E75:
				rtsCount++
			case op == 0x4E71 || op == 0x4E73 || op == 0x4E70 || op == 0x4E76 || op == 0x4E77 || op == 0x4AFC:
			case op == 0x4E72:
				off += 2
			case (op&0xFFF0) == 0x4E40 || (op&0xFFF8) == 0x4E58 || (op&0xFFF0) == 0x4E60:
			case (op & 0xFFF8) == 0x4E50:
				off += 2
			case (op & 0xFFC0) == 0x4E80:
				jsrCount++
				n, e := eaExt(off, SizeL, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			case (op & 0xFFC0) == 0x4EC0:
				n, e := eaExt(off, SizeL, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			case (op&0xFFF8) == 0x4840 || (op&0xFFF8) == 0x4880 || (op&0xFFF8) == 0x48C0:
			case (op&0xFB80) == 0x4880 && mode >= 2:
				sz := SizeW
				if (op & 0x0040) != 0 {
					sz = SizeL
				}
				off += 2
				n, e := eaExt(off, sz, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			case (op&0xFFC0) == 0x4840 && mode >= 2:
				n, e := eaExt(off, SizeL, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			case (op & 0xF9C0) == 0x40C0:
				n, e := eaExt(off, SizeW, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			case (op & 0xF1C0) == 0x41C0:
				n, e := eaExt(off, SizeL, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			default:
				sz := Size([]Size{SizeB, SizeW, SizeL}[(op>>6)&3])
				n, e := eaExt(off, sz, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			}
		case 0x5:
			if (op & 0x00C0) == 0x00C0 {
				if mode == 1 {
					off += 2
				} else {
					n, e := eaExt(off, SizeB, mode, reg)
					if e != nil {
						return 0, 0, 0, e
					}
					off += n
				}
			} else {
				sz := Size([]Size{SizeB, SizeW, SizeL}[(op>>6)&3])
				n, e := eaExt(off, sz, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			}
		case 0x6:
			if (op & 0xFF00) == 0x6100 {
				bsrCount++
			}
			if (op & 0xFF) == 0 {
				off += 2
			}
		case 0x7:
		case 0x8, 0xC:
			opmode := (op >> 6) & 7
			if opmode == 3 || opmode == 7 {
				n, e := eaExt(off, SizeW, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			} else if (op&0x01F0) == 0x0100 && opmode == 4 && mode <= 1 {
			} else if (op>>12) == 0xC && (opmode == 5 || opmode == 6) && mode <= 1 {
			} else {
				sz := Size([]Size{SizeB, SizeW, SizeL}[opmode&3])
				n, e := eaExt(off, sz, mode, reg)
				if e != nil {
					return 0, 0, 0, e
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
				n, e := eaExt(off, sz, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			} else if (op&0x0130) == 0x0100 && opmode >= 4 && mode <= 1 {
				// ADDX / SUBX
			} else {
				sz := Size([]Size{SizeB, SizeW, SizeL}[opmode&3])
				n, e := eaExt(off, sz, mode, reg)
				if e != nil {
					return 0, 0, 0, e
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
				n, e := eaExt(off, sz, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			} else if opmode >= 4 && mode == 1 {
			} else {
				sz := Size([]Size{SizeB, SizeW, SizeL}[opmode&3])
				n, e := eaExt(off, sz, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			}
		case 0xE:
			if (op & 0x00C0) == 0x00C0 {
				n, e := eaExt(off, SizeW, mode, reg)
				if e != nil {
					return 0, 0, 0, e
				}
				off += n
			}
		}
	}
	return bsrCount, jsrCount, rtsCount, nil
}

func TestZX0UnpackInlineNoBSRAndRealPatterns(t *testing.T) {
	// 1. Verify __rt_zx0_unpack contains ZERO BSR, ZERO JSR, and only its single return RTS.
	{
		fn := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
		eb := fn.NewBlock("entry")
		res := eb.NewValue(ir.OpZX0Unpack, ir.I32Type,
			eb.ConstInt(ir.PtrType(ir.U8Type), 0x00FF0400),
			eb.ConstInt(ir.I32Type, 64),
			eb.ConstInt(ir.PtrType(ir.U8Type), 0x00001000),
			eb.ConstInt(ir.I32Type, 16))
		eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{res}}

		cu, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn}})
		if err != nil {
			t.Fatalf("CompileUnit: %v", err)
		}
		if err := verifyStrictMC68000Code(cu.Code); err != nil {
			t.Fatalf("verifyStrictMC68000Code: %v", err)
		}
		zxOff := cu.Symbols[rtSymZX0Unpack].Offset
		entryOff := cu.Symbols["_entry"].Offset
		if entryOff <= zxOff {
			t.Fatalf("unexpected layout: zx0=0x%X entry=0x%X", zxOff, entryOff)
		}
		zxCode := cu.Code[zxOff:entryOff]
		bsrN, jsrN, rtsN, err := inspectCodeCalls(zxCode)
		if err != nil {
			t.Fatalf("inspectCodeCalls(__rt_zx0_unpack): %v", err)
		}
		if bsrN != 0 || jsrN != 0 {
			t.Fatalf("__rt_zx0_unpack must emit zero BSR/JSR inside bit loop; got bsr=%d jsr=%d (size=%d B)", bsrN, jsrN, len(zxCode))
		}
		if rtsN != 1 {
			t.Fatalf("__rt_zx0_unpack expected exactly 1 RTS (function return), got %d", rtsN)
		}
		t.Logf("__rt_zx0_unpack code size = %d bytes (bsr=%d, jsr=%d, rts=%d)", len(zxCode), bsrN, jsrN, rtsN)
	}

	runZX0 := func(src []byte, dstLen int, oddSrc, oddDst bool) (*sim68k, uint32, int) {
		t.Helper()
		dstAddr := uint32(0x00FF0400)
		if oddDst {
			dstAddr = 0x00FF0401
		}
		fn := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
		eb := fn.NewBlock("entry")
		var globals []*ir.Global
		var srcPtr *ir.Value
		if len(src) > 0 {
			init := append([]byte(nil), src...)
			if oddSrc {
				init = append([]byte{0xEE}, init...)
			}
			globals = append(globals, &ir.Global{
				Name:     "zx_src",
				Type:     ir.ArrayType(ir.U8Type, uint32(len(init))),
				ReadOnly: true,
				InitData: init,
			})
			g := eb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U8Type))
			g.AuxSymbol = "zx_src"
			if oddSrc {
				g = eb.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), g, eb.ConstInt(ir.I32Type, 1))
			}
			srcPtr = g
		} else {
			srcPtr = eb.ConstInt(ir.PtrType(ir.U8Type), 0x00001000)
		}
		res := eb.NewValue(ir.OpZX0Unpack, ir.I32Type,
			eb.ConstInt(ir.PtrType(ir.U8Type), int64(dstAddr)),
			eb.ConstInt(ir.I32Type, int64(dstLen)),
			srcPtr,
			eb.ConstInt(ir.I32Type, int64(len(src))))
		eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{res}}

		cu, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn}, Rodata: globals})
		if err != nil {
			t.Fatalf("CompileUnit: %v", err)
		}
		if err := verifyStrictMC68000Code(cu.Code); err != nil {
			t.Fatalf("verifyStrictMC68000Code: %v", err)
		}
		img, err := Link(cu, simCodeBase, simWRAMBase)
		if err != nil {
			t.Fatalf("Link: %v", err)
		}
		sim := newSim68k(img)
		sim.maxSteps = 5_000_000
		cyc, err := runSimWithCycles(sim)
		if err != nil {
			t.Fatalf("runSimWithCycles: %v", err)
		}
		return sim, dstAddr, cyc
	}

	// 2. Synthetic small, medium, and large edge-case patterns (RLE, even/odd offsets, msb >= 2, odd alignment).
	largeMix := make([]byte, 0, 20000)
	largeMix = append(largeMix, bytes.Repeat([]byte{0x00}, 77)...)                      // long RLE (offset=1)
	largeMix = append(largeMix, bytes.Repeat([]byte{0xAA, 0x55}, 33)...)                // offset=2 overlap
	largeMix = append(largeMix, bytes.Repeat([]byte{0x11, 0x22, 0x33}, 41)...)          // offset=3 overlap
	largeMix = append(largeMix, bytes.Repeat([]byte{0x10, 0x20, 0x30, 0x40}, 65)...)    // offset=4 aligned
	largeMix = append(largeMix, bytes.Repeat([]byte{1, 2, 3, 4, 5}, 57)...)             // offset=5 odd
	seed := uint32(0x13579BDF)
	for i := 0; i < 400; i++ {
		seed = seed*1664525 + 1013904223
		largeMix = append(largeMix, byte(seed>>24))
	}
	// Repeat an earlier 300-byte block across >256-byte distance (forces msb >= 2).
	largeMix = append(largeMix, largeMix[10:310]...)
	// Tile-like 32-byte blocks with sparse pixels and repeated patterns.
	for tIdx := 0; tIdx < 300; tIdx++ {
		var tile [32]byte
		for b := 0; b < 32; b++ {
			if (b+tIdx)%7 == 0 {
				tile[b] = byte((tIdx*3 + b) & 0xFF)
			}
		}
		largeMix = append(largeMix, tile[:]...)
	}

	synthInputs := []struct {
		name           string
		raw            []byte
		oddSrc, oddDst bool
	}{
		{"1B", []byte{0x7F}, false, false},
		{"2B_same", []byte{0x42, 0x42}, true, true},
		{"8B_rle_oddDst", bytes.Repeat([]byte{0x5A}, 8), false, true},
		{"9B_rle_oddBoth", bytes.Repeat([]byte{0xA5}, 9), true, true},
		{"17B_rle", bytes.Repeat([]byte{0x00}, 17), false, false},
		{"64B_off3_oddDst", bytes.Repeat([]byte{0x12, 0x34, 0x56}, 21), false, true},
		{"large_mix_even", largeMix, false, false},
		{"large_mix_oddBoth", largeMix, true, true},
	}
	for _, tc := range synthInputs {
		comp, err := bake.CompressZX0(tc.raw)
		if err != nil {
			t.Fatalf("CompressZX0(%s): %v", tc.name, err)
		}
		sim, dstAddr, _ := runZX0(comp, len(tc.raw), tc.oddSrc, tc.oddDst)
		if sim.trapped {
			t.Fatalf("%s unexpectedly trapped", tc.name)
		}
		if int(sim.d[0]) != len(tc.raw) {
			t.Fatalf("%s outPos=%d want %d", tc.name, sim.d[0], len(tc.raw))
		}
		off := dstAddr - 0x00FF0000
		if !bytes.Equal(sim.wram[off:off+uint32(len(tc.raw))], tc.raw) {
			t.Fatalf("%s decompressed bytes mismatch", tc.name)
		}
	}

	// 3. Corrupted / malformed stream trap cases (including all-zero Elias overflow).
	allZeros := make([]byte, 32)
	for _, bad := range []struct {
		name   string
		src    []byte
		dstLen int
	}{
		{"all_zeros_elias_overflow", allZeros, 4096},
		{"single_zero_truncated", []byte{0x00}, 4096},
		{"exact_dst_short_by_1", func() []byte { c, _ := bake.CompressZX0(largeMix[:128]); return c }(), 127},
	} {
		sim, _, _ := runZX0(bad.src, bad.dstLen, false, false)
		if !sim.trapped {
			t.Fatalf("expected trap for %s, got D0=%d", bad.name, sim.d[0])
		}
	}

	// 4. Synthetic game-like 4bpp tile, sprite, map, and font .zx0 streams & cycle budget assertion.
	makeSynthStream := func(size int, seed byte, tileCount int) []byte {
		// Build a realistic 4bpp Mega Drive palette of 32-byte tiles with transparent runs
		// and repeating tile/row motifs (comparable compression ratio to real MD assets).
		paletteTiles := make([][32]byte, tileCount)
		for tIdx := range paletteTiles {
			for b := 0; b < 32; b++ {
				if b < 8 || b >= 24 {
					paletteTiles[tIdx][b] = 0x00 // transparent border rows
				} else {
					paletteTiles[tIdx][b] = byte((tIdx*5 + int(seed) + (b/4)*3) & 0xFF)
				}
			}
		}
		raw := make([]byte, size)
		for off := 0; off < size; off += 32 {
			tile := paletteTiles[(off/32+int(seed))%tileCount]
			if (off/32)%5 == 0 {
				tile[12] ^= byte(off >> 5)
			}
			copy(raw[off:], tile[:])
		}
		c, err := bake.CompressZX0(raw)
		if err != nil {
			t.Fatalf("CompressZX0: %v", err)
		}
		return c
	}
	synthStreams := []struct {
		name string
		src  []byte
	}{
		{"synth_stage_tiles.zx0", makeSynthStream(16384, 0x11, 24)},
		{"synth_stage_sprites.zx0", makeSynthStream(12288, 0x22, 18)},
		{"synth_hud_tiles.zx0", makeSynthStream(4096, 0x33, 12)},
		{"synth_planeb_map.zx0", makeSynthStream(8192, 0x44, 16)},
		{"synth_char_sheet.zx0", makeSynthStream(10240, 0x55, 20)},
		{"synth_collision_map.zx0", makeSynthStream(4096, 0x66, 8)},
		{"synth_font_tiles.zx0", makeSynthStream(6144, 0x77, 16)},
	}

	totalOut := 0
	totalCycles := 0
	for idx, st := range synthStreams {
		wantOut := make([]byte, 56*1024)
		wantN := compress.ZX0Unpack(st.src, wantOut)
		wantOut = wantOut[:wantN]

		sim, dstAddr, cyc := runZX0(st.src, wantN, idx%2 == 1, idx%3 == 1)
		if sim.trapped {
			t.Fatalf("%s unexpectedly trapped at PC=0x%06X", st.name, sim.pc)
		}
		if int(sim.d[0]) != wantN {
			t.Fatalf("%s outPos=%d want %d", st.name, sim.d[0], wantN)
		}
		off := dstAddr - 0x00FF0000
		if !bytes.Equal(sim.wram[off:off+uint32(wantN)], wantOut) {
			t.Fatalf("%s byte mismatch", st.name)
		}
		totalOut += wantN
		totalCycles += cyc
		t.Logf("%-28s in=%5d out=%5d cyc=%8d (%.1f cyc/B, %.2f VBlanks)",
			st.name, len(st.src), wantN, cyc, float64(cyc)/float64(wantN), float64(cyc)/127841.0)
	}
	avgCycPerByte := float64(totalCycles) / float64(totalOut)
	t.Logf("Synthetic TOTAL (7 streams): out=%d B, cyc=%d (%.1f cyc/B, %.2f VBlanks)",
		totalOut, totalCycles, avgCycPerByte, float64(totalCycles)/127841.0)
	if avgCycPerByte > 55.0 {
		t.Fatalf("Synthetic ZX0 avg %.1f cyc/B exceeds 55.0 cyc/B performance target", avgCycPerByte)
	}
}

func TestConstantStrideIndexPtrAndMulAvoidRtMul32(t *testing.T) {
	// 1. Constant-stride OpIndexPtr across common struct strides (including 14, 30, 36, 171, 320)
	// on 32-bit int indices AND native u8/u16/i16 indices must emit ZERO calls to __rt_mul32.
	strides := []int64{3, 5, 6, 7, 10, 12, 14, 15, 18, 20, 22, 24, 25, 28, 30, 36, 40, 48, 52, 60, 100, 171, 320}
	mulConsts := []int64{0, 1, -1, 2, 3, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15, 19, 24, 25, 30, 36, 40, 45, 100, 171, 320, 1000, 65535, -3, -6, -14, -24, -30}

	idxFn := &ir.Func{
		Name: "idx_strides",
		Params: []ir.Param{
			{Name: "base", Type: ir.PtrType(ir.U8Type)},
			{Name: "idx32", Type: ir.I32Type},
			{Name: "idxU16", Type: ir.U16Type},
			{Name: "idxI16", Type: ir.I16Type},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	ib := idxFn.NewBlock("entry")
	pBase := ib.NewValue(ir.OpParam, ir.PtrType(ir.U8Type))
	pBase.AuxInt = 0
	pI32 := ib.NewValue(ir.OpParam, ir.I32Type)
	pI32.AuxInt = 1
	pU16 := ib.NewValue(ir.OpParam, ir.U16Type)
	pU16.AuxInt = 2
	pI16 := ib.NewValue(ir.OpParam, ir.I16Type)
	pI16.AuxInt = 3

	baseInt := ib.NewValue(ir.OpConvert, ir.I32Type, pBase)
	acc := ib.ConstInt(ir.I32Type, 0)
	for _, st := range strides {
		p := ib.NewValue(ir.OpIndexPtr, ir.PtrType(ir.U8Type), pBase, pI32)
		p.AuxInt = st
		diff := ib.NewValue(ir.OpSub, ir.I32Type, ib.NewValue(ir.OpConvert, ir.I32Type, p), baseInt)
		acc = ib.NewValue(ir.OpAdd, ir.I32Type, acc, diff)
	}
	// Native u16 and i16 indices directly into OpIndexPtr (stride 14 and 30) with live acc across them!
	pU16Ptr := ib.NewValue(ir.OpIndexPtr, ir.PtrType(ir.U8Type), pBase, pU16)
	pU16Ptr.AuxInt = 14
	acc = ib.NewValue(ir.OpAdd, ir.I32Type, acc, ib.NewValue(ir.OpSub, ir.I32Type, ib.NewValue(ir.OpConvert, ir.I32Type, pU16Ptr), baseInt))

	pI16Ptr := ib.NewValue(ir.OpIndexPtr, ir.PtrType(ir.U8Type), pBase, pI16)
	pI16Ptr.AuxInt = 30
	acc = ib.NewValue(ir.OpAdd, ir.I32Type, acc, ib.NewValue(ir.OpSub, ir.I32Type, ib.NewValue(ir.OpConvert, ir.I32Type, pI16Ptr), baseInt))
	ib.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{acc}}

	// Dedicated single-stride helper to measure cycles for OpIndexPtr(i32, 14).
	idx14Fn := &ir.Func{
		Name: "idx14",
		Params: []ir.Param{
			{Name: "base", Type: ir.PtrType(ir.U8Type)},
			{Name: "idx", Type: ir.I32Type},
		},
		Results: []*ir.Type{ir.PtrType(ir.U8Type)},
	}
	b14 := idx14Fn.NewBlock("entry")
	b14Base := b14.NewValue(ir.OpParam, ir.PtrType(ir.U8Type))
	b14Base.AuxInt = 0
	b14Idx := b14.NewValue(ir.OpParam, ir.I32Type)
	b14Idx.AuxInt = 1
	b14Ptr := b14.NewValue(ir.OpIndexPtr, ir.PtrType(ir.U8Type), b14Base, b14Idx)
	b14Ptr.AuxInt = 14
	b14.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{b14Ptr}}

	// Constant OpMul function summing x * c across all mulConsts (32-bit) plus 16-bit edge checks.
	mulFn := &ir.Func{
		Name: "mul_consts",
		Params: []ir.Param{
			{Name: "x", Type: ir.I32Type},
			{Name: "w", Type: ir.I16Type},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	mb := mulFn.NewBlock("entry")
	mx := mb.NewValue(ir.OpParam, ir.I32Type)
	mx.AuxInt = 0
	mw := mb.NewValue(ir.OpParam, ir.I16Type)
	mw.AuxInt = 1
	mAcc := mb.ConstInt(ir.I32Type, 0)
	for _, c := range mulConsts {
		prod := mb.NewValue(ir.OpMul, ir.I32Type, mx, mb.ConstInt(ir.I32Type, c))
		mAcc = mb.NewValue(ir.OpAdd, ir.I32Type, mAcc, prod)
	}
	for _, c := range []int64{3, 6, 7, 14, 15, 24, 30, 36, 40, 171} {
		prodW := mb.NewValue(ir.OpMul, ir.I16Type, mw, mb.ConstInt(ir.I16Type, c))
		mAcc = mb.NewValue(ir.OpAdd, ir.I32Type, mAcc, mb.NewValue(ir.OpConvert, ir.I32Type, prodW))
	}
	mb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{mAcc}}

	// Entry driver calling idx_strides and mul_consts across edge values and storing results to WRAM.
	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	eb := entry.NewBlock("entry")
	outBase := uint32(0x00FF2000)

	testCases := []struct {
		x   int32
		u16 uint16
		i16 int16
	}{
		{0, 0, 0},
		{1, 1, 1},
		{-1, 65535, -1},
		{13, 40000, -32768},
		{32767, 32768, 32767},
		{-32768, 12345, -12345},
		{70000, 50000, 1000},
		{-70000, 2, -2},
		{math.MaxInt32, 65535, 32767},
		{math.MinInt32, 1, -32768},
		{0x12345678, 0xBEEF, -1234},
	}
	slotIdx := uint32(0)
	for _, tc := range testCases {
		rIdx := eb.NewValue(ir.OpCall, ir.I32Type,
			eb.ConstInt(ir.PtrType(ir.U8Type), 0x00FF4000),
			eb.ConstInt(ir.I32Type, int64(tc.x)),
			eb.ConstInt(ir.U16Type, int64(tc.u16)),
			eb.ConstInt(ir.I16Type, int64(tc.i16)))
		rIdx.AuxSymbol = "idx_strides"
		eb.NewValue(ir.OpStore, ir.VoidType, eb.ConstInt(ir.PtrType(ir.I32Type), int64(outBase+slotIdx*4)), rIdx)
		slotIdx++

		rMul := eb.NewValue(ir.OpCall, ir.I32Type,
			eb.ConstInt(ir.I32Type, int64(tc.x)),
			eb.ConstInt(ir.I16Type, int64(tc.i16)))
		rMul.AuxSymbol = "mul_consts"
		eb.NewValue(ir.OpStore, ir.VoidType, eb.ConstInt(ir.PtrType(ir.I32Type), int64(outBase+slotIdx*4)), rMul)
		slotIdx++
	}
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{eb.ConstInt(ir.I32Type, 1)}}

	unit := &ir.CPUUnit{
		Name:  "m",
		Arch:  ir.ArchM68k,
		Entry: entry,
		Funcs: []*ir.Func{entry, idxFn, idx14Fn, mulFn},
	}
	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit: %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code: %v", err)
	}

	// Verify ZERO BSR/JSR calls inside idx_strides, idx14, and mul_consts (no __rt_mul32!).
	for _, check := range []struct {
		name string
		next string
	}{
		{"idx_strides", "idx14"},
		{"idx14", "mul_consts"},
		{"mul_consts", ""},
	} {
		start := cu.Symbols[check.name].Offset
		end := uint32(len(cu.Code))
		if check.next != "" {
			end = cu.Symbols[check.next].Offset
		}
		fnCode := cu.Code[start:end]
		bsrN, jsrN, _, err := inspectCodeCalls(fnCode)
		if err != nil {
			t.Fatalf("inspectCodeCalls(%s): %v", check.name, err)
		}
		if bsrN != 0 || jsrN != 0 {
			t.Fatalf("%s unexpectedly emitted BSR=%d JSR=%d (must avoid __rt_mul32): %x", check.name, bsrN, jsrN, fnCode)
		}
		t.Logf("%s code size = %d B (bsr=%d, jsr=%d)", check.name, len(fnCode), bsrN, jsrN)
	}

	// Simulate and verify exact results across every edge case.
	img, err := Link(cu, simCodeBase, simWRAMBase)
	if err != nil {
		t.Fatalf("Link: %v", err)
	}
	sim := newSim68k(img)
	if err := sim.run(); err != nil {
		t.Fatalf("sim run: %v", err)
	}
	if sim.trapped {
		t.Fatalf("unexpected trap at PC=0x%06X", sim.pc)
	}

	var strideSum int32
	for _, st := range strides {
		strideSum += int32(st)
	}
	var mulSum32 int32
	for _, c := range mulConsts {
		mulSum32 += int32(c)
	}
	wConsts := []int16{3, 6, 7, 14, 15, 24, 30, 36, 40, 171}

	slotIdx = 0
	for i, tc := range testCases {
		gotIdx, err := sim.readMem(outBase+slotIdx*4, SizeL)
		if err != nil {
			t.Fatal(err)
		}
		slotIdx++
		wantIdx := tc.x*strideSum + int32(uint32(tc.u16)*14) + int32(tc.i16)*30
		if int32(gotIdx) != wantIdx {
			t.Fatalf("case %d idx_strides(x=%d,u16=%d,i16=%d) = %d, want %d", i, tc.x, tc.u16, tc.i16, int32(gotIdx), wantIdx)
		}

		gotMul, err := sim.readMem(outBase+slotIdx*4, SizeL)
		if err != nil {
			t.Fatal(err)
		}
		slotIdx++
		wantMul := tc.x * mulSum32
		for _, c := range wConsts {
			wantMul += int32(tc.i16 * c)
		}
		if int32(gotMul) != wantMul {
			t.Fatalf("case %d mul_consts(x=%d,i16=%d) = %d, want %d", i, tc.x, tc.i16, int32(gotMul), wantMul)
		}
	}

	// Measure exact cycle count of standalone idx14(base, 7).
	benchUnit := &ir.CPUUnit{Name: "b", Arch: ir.ArchM68k, Entry: idx14Fn, Funcs: []*ir.Func{idx14Fn}}
	bcu, err := CompileUnit(benchUnit)
	if err != nil {
		t.Fatal(err)
	}
	bimg, err := Link(bcu, simCodeBase, simWRAMBase)
	if err != nil {
		t.Fatal(err)
	}
	bsim := newSim68k(bimg)
	bsim.a[0] = 0x00FF4000
	bsim.d[0] = 7
	idx14Cyc, err := runSimWithCycles(bsim)
	if err != nil {
		t.Fatal(err)
	}
	if bsim.d[0] != 0x00FF4000+7*14 {
		t.Fatalf("idx14(0xFF4000, 7) = 0x%X, want 0x%X", bsim.d[0], 0x00FF4000+7*14)
	}
	t.Logf("idx14(base, 7) = %d cycles (vs ~310 cycles via __rt_mul32)", idx14Cyc)
	if idx14Cyc > 100 {
		t.Fatalf("idx14 took %d cycles, expected <= 100", idx14Cyc)
	}
}

func TestOptimizedDivModExactEdgeCasesAndCycles(t *testing.T) {
	// 1. Provably 16-bit widened dividends divided/modded by 24 and -7 must emit ZERO BSR/JSR calls!
	narrowDivFn := &ir.Func{
		Name: "narrow_div",
		Params: []ir.Param{
			{Name: "s16", Type: ir.I16Type},
			{Name: "u16", Type: ir.U16Type},
		},
		Results: []*ir.Type{ir.I32Type, ir.I32Type, ir.I32Type, ir.I32Type, ir.I32Type, ir.I32Type},
	}
	nb := narrowDivFn.NewBlock("entry")
	ps16 := nb.NewValue(ir.OpParam, ir.I16Type)
	ps16.AuxInt = 0
	pu16 := nb.NewValue(ir.OpParam, ir.U16Type)
	pu16.AuxInt = 1
	s32 := nb.NewValue(ir.OpConvert, ir.I32Type, ps16)
	u32Signed := nb.NewValue(ir.OpConvert, ir.I32Type, pu16)
	q1 := nb.NewValue(ir.OpDiv, ir.I32Type, s32, nb.ConstInt(ir.I32Type, 24))
	r1 := nb.NewValue(ir.OpMod, ir.I32Type, s32, nb.ConstInt(ir.I32Type, 24))
	q2 := nb.NewValue(ir.OpDiv, ir.I32Type, s32, nb.ConstInt(ir.I32Type, -7))
	r2 := nb.NewValue(ir.OpMod, ir.I32Type, s32, nb.ConstInt(ir.I32Type, -7))
	q3 := nb.NewValue(ir.OpDiv, ir.I32Type, u32Signed, nb.ConstInt(ir.I32Type, 24))
	r3 := nb.NewValue(ir.OpMod, ir.I32Type, u32Signed, nb.ConstInt(ir.I32Type, 24))
	nb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{q1, r1, q2, r2, q3, r3}}

	// 2. General 32-bit signed/unsigned constant div/mod (fast DIVS/DIVU + BVS fallback on overflow).
	constDivFn := &ir.Func{
		Name: "const_div32",
		Params: []ir.Param{
			{Name: "x", Type: ir.I32Type},
			{Name: "ux", Type: ir.U32Type},
		},
		Results: []*ir.Type{ir.I32Type, ir.I32Type, ir.I32Type, ir.I32Type, ir.I32Type, ir.I32Type, ir.U32Type, ir.U32Type},
	}
	cb := constDivFn.NewBlock("entry")
	cx := cb.NewValue(ir.OpParam, ir.I32Type)
	cx.AuxInt = 0
	cux := cb.NewValue(ir.OpParam, ir.U32Type)
	cux.AuxInt = 1
	cd24 := cb.NewValue(ir.OpDiv, ir.I32Type, cx, cb.ConstInt(ir.I32Type, 24))
	cm24 := cb.NewValue(ir.OpMod, ir.I32Type, cx, cb.ConstInt(ir.I32Type, 24))
	cdm7 := cb.NewValue(ir.OpDiv, ir.I32Type, cx, cb.ConstInt(ir.I32Type, -7))
	cmm7 := cb.NewValue(ir.OpMod, ir.I32Type, cx, cb.ConstInt(ir.I32Type, -7))
	cdm1 := cb.NewValue(ir.OpDiv, ir.I32Type, cx, cb.ConstInt(ir.I32Type, -1))
	cmm1 := cb.NewValue(ir.OpMod, ir.I32Type, cx, cb.ConstInt(ir.I32Type, -1))
	cud24 := cb.NewValue(ir.OpDiv, ir.U32Type, cux, cb.ConstInt(ir.U32Type, 24))
	cum24 := cb.NewValue(ir.OpMod, ir.U32Type, cux, cb.ConstInt(ir.U32Type, 24))
	cb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{cd24, cm24, cdm7, cmm7, cdm1, cmm1, cud24, cum24}}

	// 3. General variable 32-bit div/mod exercising __rt_udivmod32 (fast DIVU, 32/16, >65535, >=0x80000000).
	varDivFn := &ir.Func{
		Name: "var_div32",
		Params: []ir.Param{
			{Name: "x", Type: ir.I32Type},
			{Name: "y", Type: ir.I32Type},
		},
		Results: []*ir.Type{ir.I32Type, ir.I32Type, ir.U32Type, ir.U32Type},
	}
	vb := varDivFn.NewBlock("entry")
	vx := vb.NewValue(ir.OpParam, ir.I32Type)
	vx.AuxInt = 0
	vy := vb.NewValue(ir.OpParam, ir.I32Type)
	vy.AuxInt = 1
	vux := vb.NewValue(ir.OpConvert, ir.U32Type, vx)
	vuy := vb.NewValue(ir.OpConvert, ir.U32Type, vy)
	vds := vb.NewValue(ir.OpDiv, ir.I32Type, vx, vy)
	vms := vb.NewValue(ir.OpMod, ir.I32Type, vx, vy)
	vdu := vb.NewValue(ir.OpDiv, ir.U32Type, vux, vuy)
	vmu := vb.NewValue(ir.OpMod, ir.U32Type, vux, vuy)
	vb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{vds, vms, vdu, vmu}}

	// Entry driver testing all boundary cases.
	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	eb := entry.NewBlock("entry")
	outBase := uint32(0x00FF2000)
	outOff := uint32(0)

	narrowCases := []struct {
		s16 int16
		u16 uint16
	}{
		{0, 0},
		{23, 23},
		{24, 24},
		{191, 191},
		{-1, 65535},
		{-24, 65534},
		{-32768, 32768},
		{32767, 32767},
	}
	for _, tc := range narrowCases {
		tup := eb.NewValue(ir.OpCall, ir.TupleType(narrowDivFn.Results),
			eb.ConstInt(ir.I16Type, int64(tc.s16)),
			eb.ConstInt(ir.U16Type, int64(tc.u16)))
		tup.AuxSymbol = "narrow_div"
		for r := 0; r < 6; r++ {
			sel := eb.NewValue(ir.OpSelect, ir.I32Type, tup)
			sel.AuxInt = int64(r)
			eb.NewValue(ir.OpStore, ir.VoidType, eb.ConstInt(ir.PtrType(ir.I32Type), int64(outBase+outOff)), sel)
			outOff += 4
		}
	}

	constCases := []struct {
		x  int32
		ux uint32
	}{
		{0, 0},
		{1, 1},
		{-1, 0xFFFFFFFF},
		{120, 120},
		{191, 191},
		{-191, 65535},
		{24 * 32767, 24 * 65535},
		{24*32767 + 23, 24*65535 + 23},
		{24 * 32768, 24 * 65536},       // right across DIVS / DIVU overflow threshold!
		{-24 * 32768, 24*65536 + 17},   // exact -32768 quotient boundary!
		{-24*32768 - 1, 0x80000000},    // overflow!
		{math.MaxInt32, 0x7FFFFFFF},
		{math.MinInt32, 0xFFFFFFFE},
		{math.MinInt32 + 1, 0x12345678},
	}
	for _, tc := range constCases {
		tup := eb.NewValue(ir.OpCall, ir.TupleType(constDivFn.Results),
			eb.ConstInt(ir.I32Type, int64(tc.x)),
			eb.ConstInt(ir.U32Type, int64(tc.ux)))
		tup.AuxSymbol = "const_div32"
		for r := 0; r < 8; r++ {
			sel := eb.NewValue(ir.OpSelect, constDivFn.Results[r], tup)
			sel.AuxInt = int64(r)
			eb.NewValue(ir.OpStore, ir.VoidType, eb.ConstInt(ir.PtrType(constDivFn.Results[r]), int64(outBase+outOff)), sel)
			outOff += 4
		}
	}

	varCases := []struct {
		x, y int32
	}{
		{120, 24},
		{-120, 24},
		{120, -24},
		{-120, -24},
		{0x12345678, 13},
		{-0x12345678, 13},
		{math.MinInt32, 1},
		{math.MinInt32, -1},
		{math.MinInt32, 3},
		{math.MinInt32, -32768},
		{-1, 65535},       // 0xFFFFFFFF /u 0xFFFF = 0x10001
		{-1, 65536},       // divisor > 65535
		{1000000, 100000}, // divisor > 65535
		{-1, int32(-0x7FFFFFFF)},
		{int32(-0x7FFFFFFF), int32(-0x7FFFFFFF)},
	}
	for _, tc := range varCases {
		tup := eb.NewValue(ir.OpCall, ir.TupleType(varDivFn.Results),
			eb.ConstInt(ir.I32Type, int64(tc.x)),
			eb.ConstInt(ir.I32Type, int64(tc.y)))
		tup.AuxSymbol = "var_div32"
		for r := 0; r < 4; r++ {
			sel := eb.NewValue(ir.OpSelect, varDivFn.Results[r], tup)
			sel.AuxInt = int64(r)
			eb.NewValue(ir.OpStore, ir.VoidType, eb.ConstInt(ir.PtrType(varDivFn.Results[r]), int64(outBase+outOff)), sel)
			outOff += 4
		}
	}
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{eb.ConstInt(ir.I32Type, 1)}}

	unit := &ir.CPUUnit{
		Name:  "m",
		Arch:  ir.ArchM68k,
		Entry: entry,
		Funcs: []*ir.Func{entry, narrowDivFn, constDivFn, varDivFn},
	}
	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit: %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code: %v", err)
	}

	// narrow_div must emit ZERO BSR/JSR calls (pure hardware DIVS.W / DIVU.W).
	nCode := cu.Code[cu.Symbols["narrow_div"].Offset:cu.Symbols["const_div32"].Offset]
	bsrN, jsrN, _, err := inspectCodeCalls(nCode)
	if err != nil {
		t.Fatalf("inspectCodeCalls(narrow_div): %v", err)
	}
	if bsrN != 0 || jsrN != 0 {
		t.Fatalf("narrow_div unexpectedly emitted BSR=%d JSR=%d: %x", bsrN, jsrN, nCode)
	}

	img, err := Link(cu, simCodeBase, simWRAMBase)
	if err != nil {
		t.Fatalf("Link: %v", err)
	}
	sim := newSim68k(img)
	if err := sim.run(); err != nil {
		t.Fatalf("sim run: %v", err)
	}
	if sim.trapped {
		t.Fatalf("unexpected trap at PC=0x%06X", sim.pc)
	}

	readAt := uint32(0)
	nextI32 := func() int32 {
		v, err := sim.readMem(outBase+readAt, SizeL)
		if err != nil {
			t.Fatal(err)
		}
		readAt += 4
		return int32(v)
	}

	for i, tc := range narrowCases {
		s := int32(tc.s16)
		u := int32(tc.u16)
		wants := [6]int32{s / 24, s % 24, s / -7, s % -7, u / 24, u % 24}
		for r, w := range wants {
			if got := nextI32(); got != w {
				t.Fatalf("narrow case %d[%d] (s16=%d, u16=%d) = %d, want %d", i, r, tc.s16, tc.u16, got, w)
			}
		}
	}
	for i, tc := range constCases {
		x := tc.x
		ux := tc.ux
		wants := [8]uint32{
			uint32(x / 24), uint32(x % 24),
			uint32(x / -7), uint32(x % -7),
			uint32(x / -1), uint32(x % -1),
			ux / 24, ux % 24,
		}
		for r, w := range wants {
			if got := uint32(nextI32()); got != w {
				t.Fatalf("const case %d[%d] (x=%d, ux=%d) = 0x%X, want 0x%X", i, r, x, ux, got, w)
			}
		}
	}
	for i, tc := range varCases {
		wants := [4]uint32{
			uint32(tc.x / tc.y),
			uint32(tc.x % tc.y),
			uint32(tc.x) / uint32(tc.y),
			uint32(tc.x) % uint32(tc.y),
		}
		for r, w := range wants {
			if got := uint32(nextI32()); got != w {
				t.Fatalf("var case %d[%d] (x=%d, y=%d) = 0x%X, want 0x%X", i, r, tc.x, tc.y, got, w)
			}
		}
	}

	// 4. Verify div-by-zero still traps cleanly.
	{
		zFn := &ir.Func{Name: "div_zero", Params: []ir.Param{{Name: "x", Type: ir.I32Type}}, Results: []*ir.Type{ir.I32Type}}
		zb := zFn.NewBlock("entry")
		px := zb.NewValue(ir.OpParam, ir.I32Type)
		px.AuxInt = 0
		q := zb.NewValue(ir.OpDiv, ir.I32Type, px, zb.ConstInt(ir.I32Type, 0))
		zb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{q}}

		zcu, err := CompileUnit(&ir.CPUUnit{Name: "z", Arch: ir.ArchM68k, Entry: zFn, Funcs: []*ir.Func{zFn}})
		if err != nil {
			t.Fatal(err)
		}
		zimg, err := Link(zcu, simCodeBase, simWRAMBase)
		if err != nil {
			t.Fatal(err)
		}
		zsim := newSim68k(zimg)
		zsim.d[0] = 42
		if err := zsim.run(); err != nil {
			t.Fatalf("div-by-zero run err: %v", err)
		}
		if !zsim.trapped {
			t.Fatalf("expected div-by-zero to trap cleanly")
		}
	}

	// 5. Measure exact cycle counts for int32(120) / 24 (constant inline fast path vs runtime __rt_div32s).
	{
		d24 := &ir.Func{Name: "div24", Params: []ir.Param{{Name: "ty", Type: ir.I32Type}}, Results: []*ir.Type{ir.I32Type}}
		db := d24.NewBlock("entry")
		pty := db.NewValue(ir.OpParam, ir.I32Type)
		pty.AuxInt = 0
		q := db.NewValue(ir.OpDiv, ir.I32Type, pty, db.ConstInt(ir.I32Type, 24))
		db.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{q}}
		dcu, err := CompileUnit(&ir.CPUUnit{Name: "d", Arch: ir.ArchM68k, Entry: d24, Funcs: []*ir.Func{d24}})
		if err != nil {
			t.Fatal(err)
		}
		dimg, err := Link(dcu, simCodeBase, simWRAMBase)
		if err != nil {
			t.Fatal(err)
		}
		dsim := newSim68k(dimg)
		dsim.d[0] = 120
		cyc, err := runSimWithCycles(dsim)
		if err != nil {
			t.Fatal(err)
		}
		if dsim.d[0] != 5 {
			t.Fatalf("div24(120) = %d, want 5", dsim.d[0])
		}
		t.Logf("div24(120) inline fast path = %d cycles (vs ~1,762 cycles previously)", cyc)
		if cyc > 220 {
			t.Fatalf("div24(120) took %d cycles, expected <= 220", cyc)
		}
	}
	{
		dvar := &ir.Func{
			Name:    "div_var",
			Params:  []ir.Param{{Name: "a", Type: ir.I32Type}, {Name: "b", Type: ir.I32Type}},
			Results: []*ir.Type{ir.I32Type},
		}
		db := dvar.NewBlock("entry")
		pa := db.NewValue(ir.OpParam, ir.I32Type)
		pa.AuxInt = 0
		pb := db.NewValue(ir.OpParam, ir.I32Type)
		pb.AuxInt = 1
		q := db.NewValue(ir.OpDiv, ir.I32Type, pa, pb)
		db.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{q}}
		dcu, err := CompileUnit(&ir.CPUUnit{Name: "d", Arch: ir.ArchM68k, Entry: dvar, Funcs: []*ir.Func{dvar}})
		if err != nil {
			t.Fatal(err)
		}
		dimg, err := Link(dcu, simCodeBase, simWRAMBase)
		if err != nil {
			t.Fatal(err)
		}
		dsim := newSim68k(dimg)
		dsim.d[0] = 120
		dsim.d[1] = 24
		cyc, err := runSimWithCycles(dsim)
		if err != nil {
			t.Fatal(err)
		}
		if dsim.d[0] != 5 {
			t.Fatalf("div_var(120, 24) = %d, want 5", dsim.d[0])
		}
		t.Logf("div_var(120, 24) via __rt_div32s = %d cycles (vs ~1,762 cycles previously)", cyc)
		if cyc > 550 {
			t.Fatalf("div_var(120, 24) took %d cycles, expected <= 550", cyc)
		}
	}
}
