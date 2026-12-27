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
	"encoding/binary"
	"sort"
)

// peepholeOptimize shrinks redundant adjacent Z80 instruction patterns inside b.buf
// while keeping all labels, localFixups, external Relocs, and inline dataSpans byte-exact.
// Runs before JP->JR relaxation so shrunk code enables even more 2-byte JR branches.
func peepholeOptimize(buf []byte, labels map[string]uint32, fixups []localFixup, rels []Reloc, spans []dataSpan, noRetHLFuncs map[string]bool, hotRST [3]string) ([]byte, map[string]uint32, []localFixup, []Reloc, []dataSpan) {
	dataSpanEnd := func(pos uint32) (uint32, bool) {
		for _, ds := range spans {
			if pos >= ds.start && pos < ds.end {
				return ds.end, true
			}
		}
		return 0, false
	}

	// Mark only branch targets actually referenced by a fixup/reloc or exported symbol
	// (skip unreferenced fallthrough .L_ block labels so peepholes optimize across fallthroughs!).
	rebuildProtected := func(n int) []bool {
		prot := make([]bool, n+1)
		referenced := make(map[string]bool, len(fixups)+len(rels))
		for _, f := range fixups {
			referenced[f.label] = true
		}
		for _, r := range rels {
			referenced[r.Target] = true
		}
		for name, off := range labels {
			if int(off) > n {
				continue
			}
			if len(name) == 0 || name[0] != '.' || referenced[name] {
				prot[off] = true
			}
		}
		for _, ds := range spans {
			if int(ds.start) <= n {
				prot[ds.start] = true
			}
		}
		return prot
	}

	fixupIdxAt := func(off uint32) int {
		for fi := range fixups {
			if fixups[fi].offset == off {
				return fi
			}
		}
		return -1
	}

	relocIdxAt := func(off uint32) int {
		for ri := range rels {
			if rels[ri].Offset == off {
				return ri
			}
		}
		return -1
	}

	// Build map from byte offset -> reloc index so we can compare exact symbol targets.
	relocAt := func(off uint32) (Reloc, bool) {
		if ri := relocIdxAt(off); ri >= 0 {
			return rels[ri], true
		}
		return Reloc{}, false
	}

	// prevStart[pos] = start offset of the instruction preceding the instruction at pos
	// (-1 unknown / not an instruction start, -2 = preceded by an inline data span, i.e. no fallthrough).
	var prevStart []int
	prevDirty := true
	predNoFallthrough := func(pos int) bool {
		if prevDirty {
			prevStart = make([]int, len(buf)+1)
			for k := range prevStart {
				prevStart[k] = -1
			}
			last := -1
			for p := 0; p < len(buf); {
				if end, inData := dataSpanEnd(uint32(p)); inData {
					last = -2
					p = int(end)
					continue
				}
				prevStart[p] = last
				last = p
				p += z80InstrLen(buf, p)
			}
			prevDirty = false
		}
		if pos <= 0 || pos >= len(prevStart) {
			return false
		}
		ps := prevStart[pos]
		if ps == -2 {
			return true
		}
		if ps < 0 {
			return false
		}
		switch buf[ps] {
		case 0xC3, 0x18, 0xC9, 0xD7, 0xDF, 0xE9:
			return true
		}
		return false
	}
	labelRefCount := func(lbl string) int {
		n := 0
		for _, f := range fixups {
			if f.label == lbl {
				n++
			}
		}
		for _, r := range rels {
			if r.Target == lbl {
				n++
			}
		}
		return n
	}
	sameAbsOperand := func(p1, p2 int) bool {
		r1, ok1 := relocAt(uint32(p1))
		r2, ok2 := relocAt(uint32(p2))
		if ok1 != ok2 {
			return false
		}
		if ok1 {
			return r1.Target == r2.Target && r1.Addend == r2.Addend
		}
		return binary.LittleEndian.Uint16(buf[p1:p1+2]) == binary.LittleEndian.Uint16(buf[p2:p2+2])
	}
	// sameSymOperand matches only symbol-relocated Z80 RAM operands; raw immediate
	// addresses without relocations may refer to volatile hardware MMIO ports.
	sameSymOperand := func(p1, p2 int) bool {
		r1, ok1 := relocAt(uint32(p1))
		r2, ok2 := relocAt(uint32(p2))
		return ok1 && ok2 && r1.Target == r2.Target && r1.Addend == r2.Addend
	}

	deleteSpan := func(pos, count int) {
		prevDirty = true
		buf = append(buf[:pos], buf[pos+count:]...)
		p32 := uint32(pos)
		c32 := uint32(count)
		for k, v := range labels {
			if v > p32 {
				labels[k] = v - c32
			}
		}
		keptFix := fixups[:0]
		for _, f := range fixups {
			if f.offset >= p32 && f.offset < p32+c32 {
				continue
			}
			if f.offset >= p32+c32 {
				f.offset -= c32
			}
			keptFix = append(keptFix, f)
		}
		fixups = keptFix

		keptRel := rels[:0]
		for _, r := range rels {
			if r.Offset >= p32 && r.Offset < p32+c32 {
				continue
			}
			if r.Offset >= p32+c32 {
				r.Offset -= c32
			}
			keptRel = append(keptRel, r)
		}
		rels = keptRel

		for j := range spans {
			if spans[j].start > p32 {
				spans[j].start -= c32
			}
			if spans[j].end > p32 {
				spans[j].end -= c32
			}
		}
	}

	for pass := 0; pass < 6; pass++ {
		changed := false

		// Pattern 21: Jump-to-jump redirection (including switch jump-table words!).
		// Any branch/jump/table-word targeting an unconditional local JP/JR skips the trampoline.
		for fi := range fixups {
			f := fixups[fi]
			_, inData := dataSpanEnd(f.offset)
			if !inData {
				if f.offset == 0 || int(f.offset-1) >= len(buf) {
					continue
				}
				op := buf[f.offset-1]
				if op == 0xCD || op == 0x10 { // never redirect CALL or DJNZ
					continue
				}
			}
			tgt, ok := labels[f.label]
			if !ok || int(tgt) >= len(buf) {
				continue
			}
			if _, tgtInData := dataSpanEnd(tgt); tgtInData {
				continue
			}
			if buf[tgt] != 0xC3 && buf[tgt] != 0x18 {
				continue
			}
			fi2 := fixupIdxAt(tgt + 1)
			if fi2 < 0 || fixups[fi2].label == f.label {
				continue
			}
			nextLbl := fixups[fi2].label
			if !f.relative {
				fixups[fi].label = nextLbl
				changed = true
			} else if newTgt, ok2 := labels[nextLbl]; ok2 {
				disp := int32(newTgt) - int32(f.offset+1)
				if disp >= -128 && disp <= 127 {
					fixups[fi].label = nextLbl
					changed = true
				}
			}
		}

		prot := rebuildProtected(len(buf))

		for i := 0; i < len(buf); {
			if end, inData := dataSpanEnd(uint32(i)); inData {
				i = int(end)
				continue
			}
			// Pattern 1: LD (IX+d), A [DD 77 d] followed by LD A, (IX+d) [DD 7E d] -> delete reload (3 B).
			if i+6 <= len(buf) && !prot[i+3] &&
				buf[i] == 0xDD && buf[i+1] == 0x77 &&
				buf[i+3] == 0xDD && buf[i+4] == 0x7E && buf[i+2] == buf[i+5] {
				deleteSpan(i+3, 3)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 2: LD (IX+d1), L; LD (IX+d2), H [DD 75 d1 DD 74 d2] followed by
			//            LD L, (IX+d1); LD H, (IX+d2) [DD 6E d1 DD 66 d2] -> delete reload (6 B).
			if i+12 <= len(buf) && !prot[i+3] && !prot[i+6] && !prot[i+9] &&
				buf[i] == 0xDD && buf[i+1] == 0x75 &&
				buf[i+3] == 0xDD && buf[i+4] == 0x74 &&
				buf[i+6] == 0xDD && buf[i+7] == 0x6E && buf[i+8] == buf[i+2] &&
				buf[i+9] == 0xDD && buf[i+10] == 0x66 && buf[i+11] == buf[i+5] {
				deleteSpan(i+6, 6)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 3: LD (sym), A [32 xx yy] followed by LD A, (sym) [3A xx yy] -> delete reload (3 B).
			// Only fold symbol-relocated RAM variables; never eliminate raw immediate MMIO loads.
			if i+6 <= len(buf) && !prot[i+3] && buf[i] == 0x32 && buf[i+3] == 0x3A {
				if sameSymOperand(i+1, i+4) {
					deleteSpan(i+3, 3)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 4: LD (sym), HL [22 xx yy] followed by LD HL, (sym) [2A xx yy] -> delete reload (3 B).
			// Only fold symbol-relocated RAM variables; never eliminate raw immediate MMIO loads.
			if i+6 <= len(buf) && !prot[i+3] && buf[i] == 0x22 && buf[i+3] == 0x2A {
				if sameSymOperand(i+1, i+4) {
					deleteSpan(i+3, 3)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 5: PUSH rr; POP rr -> delete (2 B).
			if i+2 <= len(buf) && !prot[i+1] &&
				((buf[i] == 0xE5 && buf[i+1] == 0xE1) || (buf[i] == 0xD5 && buf[i+1] == 0xD1) || (buf[i] == 0xF5 && buf[i+1] == 0xF1)) {
				deleteSpan(i, 2)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 6: LD (sym), A; ... -> delete JP nn / JR e whose target is the exact next byte!
			if i+3 <= len(buf) && buf[i] == 0xC3 {
				isFallthrough := false
				for _, f := range fixups {
					if f.offset == uint32(i+1) && !f.relative {
						if tgt, ok := labels[f.label]; ok && tgt == uint32(i+3) {
							isFallthrough = true
						}
						break
					}
				}
				if isFallthrough {
					deleteSpan(i, 3)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}
			if i+2 <= len(buf) && buf[i] == 0x18 {
				isFallthrough := false
				for _, f := range fixups {
					if f.offset == uint32(i+1) && f.relative {
						if tgt, ok := labels[f.label]; ok && tgt == uint32(i+2) {
							isFallthrough = true
						}
						break
					}
				}
				if isFallthrough {
					deleteSpan(i, 2)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 7: Tail call CALL nn; RET [CD xx yy C9] -> JP nn [C3 xx yy] (1 B + 2 B stack).
			if i+4 <= len(buf) && !prot[i+3] && buf[i] == 0xCD && buf[i+3] == 0xC9 {
				buf[i] = 0xC3
				deleteSpan(i+3, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 8: LD A, 0 [3E 00] -> XOR A [AF] (1 B) when followed by an instruction that does not read flags.
			if i+3 <= len(buf) && !prot[i+2] && buf[i] == 0x3E && buf[i+1] == 0x00 && isFlagSafeAfterZeroA(buf, i+2) {
				buf[i] = 0xAF
				deleteSpan(i+1, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 9: Redundant LD r, A; LD A, r (or LD A, r; LD r, A) for L, B, C -> delete second (1 B, 4 T).
			if i+2 <= len(buf) && !prot[i+1] &&
				((buf[i] == 0x6F && buf[i+1] == 0x7D) || (buf[i] == 0x7D && buf[i+1] == 0x6F) ||
					(buf[i] == 0x47 && buf[i+1] == 0x78) || (buf[i] == 0x78 && buf[i+1] == 0x47) ||
					(buf[i] == 0x4F && buf[i+1] == 0x79) || (buf[i] == 0x79 && buf[i+1] == 0x4F)) {
				deleteSpan(i+1, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 9b: LD B, H; LD C, L; LD H, B; LD L, C [44 4D 60 69] -> delete reload (2 B, 8 T).
			if i+4 <= len(buf) && !prot[i+1] && !prot[i+2] && !prot[i+3] &&
				buf[i] == 0x44 && buf[i+1] == 0x4D && buf[i+2] == 0x60 && buf[i+3] == 0x69 {
				deleteSpan(i+2, 2)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 10: LD A, (sym); INC/DEC A; LD (sym), A [3A xx yy 3C/3D 32 xx yy] ->
			//             LD HL, sym; INC/DEC (HL) [21 xx yy 34/35] (saves 3 B) when next instr overwrites A and HL is dead.
			if i+8 <= len(buf) && !prot[i+3] && !prot[i+4] && !prot[i+7] &&
				buf[i] == 0x3A && (buf[i+3] == 0x3C || buf[i+3] == 0x3D) && buf[i+4] == 0x32 &&
				overwritesAOrJumpsToOverwriteA(buf, i+7, labels, fixups) &&
				isHLDeadAt(buf, i+7, labels, fixups, relocAt, noRetHLFuncs, hotRST) {
				r1, ok1 := relocAt(uint32(i + 1))
				r2, ok2 := relocAt(uint32(i + 5))
				sameImm := !ok1 && !ok2 && binary.LittleEndian.Uint16(buf[i+1:i+3]) == binary.LittleEndian.Uint16(buf[i+5:i+7])
				sameSym := ok1 && ok2 && r1.Target == r2.Target && r1.Addend == r2.Addend
				if sameImm || sameSym {
					buf[i] = 0x21 // LD HL, sym
					if buf[i+3] == 0x3C {
						buf[i+3] = 0x34 // INC (HL)
					} else {
						buf[i+3] = 0x35 // DEC (HL)
					}
					deleteSpan(i+4, 3)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 11: LD A, (IX+d); INC/DEC A; LD (IX+d), A [DD 7E d 3C/3D DD 77 d] ->
			//             INC/DEC (IX+d) [DD 34/35 d] (saves 4 B) when next instr (or unconditional branch target) overwrites A.
			if i+8 <= len(buf) && !prot[i+3] && !prot[i+4] && !prot[i+7] &&
				buf[i] == 0xDD && buf[i+1] == 0x7E &&
				(buf[i+3] == 0x3C || buf[i+3] == 0x3D) &&
				buf[i+4] == 0xDD && buf[i+5] == 0x77 && buf[i+2] == buf[i+6] &&
				overwritesAOrJumpsToOverwriteA(buf, i+7, labels, fixups) {
				if buf[i+3] == 0x3C {
					buf[i+1] = 0x34 // INC (IX+d)
				} else {
					buf[i+1] = 0x35 // DEC (IX+d)
				}
				deleteSpan(i+3, 4)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 11b: LD A, B/C; INC/DEC A; LD B/C, A [78/79 3C/3D 47/4F] -> INC/DEC B/C (saves 2 B, 8 T)
			//              when followed by OR A + JR/JP Z/NZ (also deletes OR A!) or by overwrite of A.
			if i+4 <= len(buf) && !prot[i+1] && !prot[i+2] && !prot[i+3] &&
				((buf[i] == 0x78 && buf[i+2] == 0x47) || (buf[i] == 0x79 && buf[i+2] == 0x4F)) &&
				(buf[i+1] == 0x3C || buf[i+1] == 0x3D) {
				isB := buf[i] == 0x78
				incOp := byte(0x04) // INC B
				if !isB {
					incOp = 0x0C // INC C
				}
				if buf[i+1] == 0x3D {
					incOp++ // DEC B (0x05) or DEC C (0x0D)
				}
				if i+5 <= len(buf) && !prot[i+4] && buf[i+3] == 0xB7 && isZeroBranch(buf[i+4]) {
					buf[i] = incOp
					deleteSpan(i+1, 3) // delete INC/DEC A, LD r,A, OR A
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
				if overwritesAOrJumpsToOverwriteA(buf, i+3, labels, fixups) {
					buf[i] = incOp
					deleteSpan(i+1, 2) // delete INC/DEC A, LD r,A
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 12: AND/OR/XOR n [E6/F6/EE n] followed by OR A [B7] -> delete redundant OR A (1 B, 4 T).
			if i+3 <= len(buf) && !prot[i+2] &&
				(buf[i] == 0xE6 || buf[i] == 0xF6 || buf[i] == 0xEE) && buf[i+2] == 0xB7 {
				deleteSpan(i+2, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 13: AND/OR/XOR r [A0..B7] followed by OR A [B7] -> delete redundant OR A (1 B, 4 T).
			if i+2 <= len(buf) && !prot[i+1] &&
				buf[i] >= 0xA0 && buf[i] <= 0xB7 && buf[i+1] == 0xB7 {
				deleteSpan(i+1, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 14: INC/DEC A [3C/3D] + OR A [B7] + JR/JP Z/NZ -> delete redundant OR A (1 B, 4 T).
			if i+3 <= len(buf) && !prot[i+1] && !prot[i+2] &&
				(buf[i] == 0x3C || buf[i] == 0x3D) && buf[i+1] == 0xB7 && isZeroBranch(buf[i+2]) {
				deleteSpan(i+1, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 15: INC/DEC A [3C/3D] + LD (sym),A [32 xx yy] + OR A [B7] + JR/JP Z/NZ -> delete OR A (1 B, 4 T).
			if i+6 <= len(buf) && !prot[i+1] && !prot[i+4] && !prot[i+5] &&
				(buf[i] == 0x3C || buf[i] == 0x3D) && buf[i+1] == 0x32 && buf[i+4] == 0xB7 && isZeroBranch(buf[i+5]) {
				deleteSpan(i+4, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 16: INC/DEC A [3C/3D] + LD (IX+d),A [DD 77 d] + OR A [B7] + JR/JP Z/NZ -> delete OR A (1 B, 4 T).
			if i+6 <= len(buf) && !prot[i+1] && !prot[i+4] && !prot[i+5] &&
				(buf[i] == 0x3C || buf[i] == 0x3D) && buf[i+1] == 0xDD && buf[i+2] == 0x77 &&
				buf[i+4] == 0xB7 && isZeroBranch(buf[i+5]) {
				deleteSpan(i+4, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 17: XOR A; LD (sym)/(IX+d), A; XOR A -> delete duplicate XOR A (1 B, 4 T).
			// (LD (nn),A and LD (IX+d),A do not modify A or flags.)
			if i+5 <= len(buf) && !prot[i+1] && !prot[i+4] &&
				buf[i] == 0xAF && buf[i+4] == 0xAF &&
				(buf[i+1] == 0x32 || (buf[i+1] == 0xDD && buf[i+2] == 0x77)) {
				deleteSpan(i+4, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 18: LD A, n; LD (sym)/(IX+d), A; LD A, n -> delete duplicate LD A, n (2 B, 7 T).
			if i+7 <= len(buf) && !prot[i+2] && !prot[i+5] &&
				buf[i] == 0x3E && buf[i+5] == 0x3E && buf[i+1] == buf[i+6] &&
				(buf[i+2] == 0x32 || (buf[i+2] == 0xDD && buf[i+3] == 0x77)) {
				deleteSpan(i+5, 2)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 19: LD (sym), HL [22 xx yy] or LD HL, (sym) [2A xx yy]; LD A, H [7C]; CP n [FE n];
			//             JR/JP cc, tgt; LD HL, (sym) [2A xx yy] -> delete redundant second LD HL, (sym) (3 B, 16 T).
			if i+11 <= len(buf) && !prot[i+3] && !prot[i+4] && !prot[i+6] &&
				(buf[i] == 0x2A || buf[i] == 0x22) && buf[i+3] == 0x7C && buf[i+4] == 0xFE {
				brOp := buf[i+6]
				brLen := 0
				switch brOp {
				case 0x20, 0x28, 0x30, 0x38:
					brLen = 2
				case 0xC2, 0xCA, 0xD2, 0xDA:
					brLen = 3
				}
				if brLen > 0 && i+6+brLen+3 <= len(buf) && !prot[i+6+brLen] && buf[i+6+brLen] == 0x2A {
					if sameSymOperand(i+1, i+6+brLen+1) {
						deleteSpan(i+6+brLen, 3)
						prot = rebuildProtected(len(buf))
						changed = true
						continue
					}
				}
			}

			// Pattern 19b: LD HL, (sym) [2A xx yy]; LD A, H [7C]; OR L [B5]; JR/JP Z/NZ, tgt;
			//              LD HL, (sym) [2A xx yy] -> delete redundant second LD HL, (sym) (3 B, 16 T).
			if i+10 <= len(buf) && !prot[i+3] && !prot[i+4] && !prot[i+5] &&
				buf[i] == 0x2A && buf[i+3] == 0x7C && buf[i+4] == 0xB5 {
				brOp := buf[i+5]
				brLen := 0
				switch brOp {
				case 0x20, 0x28:
					brLen = 2
				case 0xC2, 0xCA:
					brLen = 3
				}
				if brLen > 0 && i+5+brLen+3 <= len(buf) && !prot[i+5+brLen] && buf[i+5+brLen] == 0x2A {
					if sameSymOperand(i+1, i+5+brLen+1) {
						deleteSpan(i+5+brLen, 3)
						prot = rebuildProtected(len(buf))
						changed = true
						continue
					}
				}
			}

			// Pattern 19c: LD (IX+d1), L; LD (IX+d2), H [DD 75 d1 DD 74 d2] followed by
			//              LD A, (IX+d2) -> LD A, H (saves 2 B, 15 T) or LD A, (IX+d1) -> LD A, L (saves 2 B, 15 T).
			if i+9 <= len(buf) && !prot[i+3] && !prot[i+6] &&
				buf[i] == 0xDD && buf[i+1] == 0x75 &&
				buf[i+3] == 0xDD && buf[i+4] == 0x74 &&
				buf[i+6] == 0xDD && buf[i+7] == 0x7E {
				if buf[i+8] == buf[i+5] {
					buf[i+6] = 0x7C // LD A, H
					deleteSpan(i+7, 2)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
				if buf[i+8] == buf[i+2] {
					buf[i+6] = 0x7D // LD A, L
					deleteSpan(i+7, 2)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 19d: LD (IX+d1), L; LD (IX+d2), H [DD 75 d1 DD 74 d2];
			//              (LD A, H; CP n) or (LD A, H; OR L); JR/JP cc, tgt;
			//              LD L, (IX+d1); LD H, (IX+d2) -> delete redundant 6-byte reload (6 B, 38 T)!
			if i+17 <= len(buf) && !prot[i+3] && !prot[i+6] && !prot[i+7] &&
				buf[i] == 0xDD && buf[i+1] == 0x75 &&
				buf[i+3] == 0xDD && buf[i+4] == 0x74 && buf[i+6] == 0x7C {
				testEnd := 0
				if buf[i+7] == 0xB5 { // OR L
					testEnd = i + 8
				} else if buf[i+7] == 0xFE && i+9 <= len(buf) { // CP n
					testEnd = i + 9
				}
				if testEnd > 0 && testEnd < len(buf) && !prot[testEnd] {
					brLen := 0
					switch buf[testEnd] {
					case 0x20, 0x28, 0x30, 0x38:
						brLen = 2
					case 0xC2, 0xCA, 0xD2, 0xDA:
						brLen = 3
					}
					pRel := testEnd + brLen
					if brLen > 0 && pRel+6 <= len(buf) && !prot[pRel] && !prot[pRel+3] &&
						buf[pRel] == 0xDD && buf[pRel+1] == 0x6E && buf[pRel+2] == buf[i+2] &&
						buf[pRel+3] == 0xDD && buf[pRel+4] == 0x66 && buf[pRel+5] == buf[i+5] {
						deleteSpan(pRel, 6)
						prot = rebuildProtected(len(buf))
						changed = true
						continue
					}
				}
			}

			// Pattern 20: Tail-call elimination: CALL nn [CD lo hi]; RET [C9] -> JP nn [C3 lo hi] (1 B, 17 T).
			if i+4 <= len(buf) && !prot[i+3] && buf[i] == 0xCD && buf[i+3] == 0xC9 {
				buf[i] = 0xC3
				deleteSpan(i+3, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 22: Unconditional JP/JR to a 1-byte RET / RST 10h / RST 18h -> inline 1-byte return (1-2 B, 10-12 T).
			// Pattern 22b: Unconditional 3-byte JP to a 2-byte return (`XOR A; RET/RST10/RST18` or `POP BC; RET`) -> inline (1 B, 10 T),
			//              or 3-byte return (`LD A, n; RET/RST10/RST18`) -> inline (0 B, 10 T, may dead-eliminate target!).
			if (buf[i] == 0xC3 && i+3 <= len(buf)) || (buf[i] == 0x18 && i+2 <= len(buf)) {
				if fi := fixupIdxAt(uint32(i + 1)); fi >= 0 {
					if tgt, ok := labels[fixups[fi].label]; ok && int(tgt) < len(buf) {
						if _, tgtInData := dataSpanEnd(tgt); !tgtInData {
							tb := buf[tgt]
							if tb == 0xC9 || tb == 0xD7 || tb == 0xDF {
								delLen := 1
								if buf[i] == 0xC3 {
									delLen = 2
								}
								buf[i] = tb
								deleteSpan(i+1, delLen)
								prot = rebuildProtected(len(buf))
								changed = true
								continue
							}
							if buf[i] == 0xC3 && int(tgt)+2 <= len(buf) {
								t1 := buf[tgt+1]
								if (tb == 0xAF && (t1 == 0xC9 || t1 == 0xD7 || t1 == 0xDF)) || (tb == 0xC1 && t1 == 0xC9) {
									buf[i] = tb
									buf[i+1] = t1
									deleteSpan(i+2, 1)
									// Remove the local fixup that was at i+1.
									keptFix := fixups[:0]
									for _, f := range fixups {
										if f.offset == uint32(i+1) {
											continue
										}
										keptFix = append(keptFix, f)
									}
									fixups = keptFix
									prot = rebuildProtected(len(buf))
									changed = true
									continue
								}
							}
							if buf[i] == 0xC3 && int(tgt)+3 <= len(buf) && tb == 0x3E {
								t2 := buf[tgt+2]
								if t2 == 0xC9 || t2 == 0xD7 || t2 == 0xDF {
									buf[i] = 0x3E
									buf[i+1] = buf[tgt+1]
									buf[i+2] = t2
									keptFix := fixups[:0]
									for _, f := range fixups {
										if f.offset == uint32(i+1) {
											continue
										}
										keptFix = append(keptFix, f)
									}
									fixups = keptFix
									prot = rebuildProtected(len(buf))
									changed = true
									continue
								}
							}
						}
					}
				}
			}

			// Pattern 22c: Merge adjacent identical 1-byte returns (e.g. `RST 18h; RST 18h` -> single `RST 18h`).
			if i+2 <= len(buf) && buf[i] == buf[i+1] && (buf[i] == 0xC9 || buf[i] == 0xD7 || buf[i] == 0xDF) {
				if _, nextInData := dataSpanEnd(uint32(i + 1)); !nextInData {
					// Redirect any label at i+1 to i before deleting i+1.
					canMerge := true
					for name, off := range labels {
						if off == uint32(i+1) && len(name) > 0 && name[0] != '.' {
							canMerge = false
							break
						}
					}
					if canMerge {
						for name, off := range labels {
							if off == uint32(i+1) {
								labels[name] = uint32(i)
							}
						}
						deleteSpan(i+1, 1)
						prot = rebuildProtected(len(buf))
						changed = true
						continue
					}
				}
			}

			// Pattern 23: Branch-over-RET / Branch-over-JP / Branch-over-JR inversion.
			if buf[i] == 0x20 || buf[i] == 0x28 || buf[i] == 0x30 || buf[i] == 0x38 ||
				buf[i] == 0xC2 || buf[i] == 0xCA || buf[i] == 0xD2 || buf[i] == 0xDA {
				brLen := 2
				cc := (buf[i] - 0x20) >> 3
				if buf[i] >= 0xC0 {
					brLen = 3
					cc = (buf[i] - 0xC2) >> 3
				}
				if fi := fixupIdxAt(uint32(i + 1)); fi >= 0 {
					if skipTgt, ok := labels[fixups[fi].label]; ok {
						// 23a: JR/JP cc, next; RET -> RET !cc (saves 2-3 B).
						if i+brLen+1 <= len(buf) && !prot[i+brLen] && buf[i+brLen] == 0xC9 && skipTgt == uint32(i+brLen+1) {
							buf[i] = 0xC0 | ((cc ^ 1) << 3)
							deleteSpan(i+1, brLen)
							prot = rebuildProtected(len(buf))
							changed = true
							continue
						}
						// 23b: JR/JP cc, next; JP target -> JP !cc, target (saves 2-3 B, relaxable!).
						if i+brLen+3 <= len(buf) && !prot[i+brLen] && buf[i+brLen] == 0xC3 && skipTgt == uint32(i+brLen+3) {
							buf[i+brLen] = 0xC2 | ((cc ^ 1) << 3)
							if fi2 := fixupIdxAt(uint32(i + brLen + 1)); fi2 >= 0 {
								fixups[fi2].relaxJP = true
							}
							deleteSpan(i, brLen)
							prot = rebuildProtected(len(buf))
							changed = true
							continue
						}
						// 23c: JR/JP cc, next; JR target -> JR !cc, target (saves 2-3 B, always in range!).
						if i+brLen+2 <= len(buf) && !prot[i+brLen] && buf[i+brLen] == 0x18 && skipTgt == uint32(i+brLen+2) {
							buf[i+brLen] = 0x20 | ((cc ^ 1) << 3)
							deleteSpan(i, brLen)
							prot = rebuildProtected(len(buf))
							changed = true
							continue
						}
					}
				}
			}

			// Pattern 24: Delete unreachable dead code immediately after unconditional JP/JR/RET/RST10/RST18/JP(HL).
			if buf[i] == 0xC3 || buf[i] == 0x18 || buf[i] == 0xC9 || buf[i] == 0xD7 || buf[i] == 0xDF || buf[i] == 0xE9 {
				endI := i + z80InstrLen(buf, i)
				j := endI
				for j < len(buf) && !prot[j] {
					j++
				}
				if j > endI {
					deleteSpan(endI, j-endI)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 25: Double bitwise immediate folding: AND/OR/XOR n1; AND/OR/XOR n2 (2 B, 7 T).
			if i+4 <= len(buf) && !prot[i+2] && buf[i] == buf[i+2] &&
				(buf[i] == 0xE6 || buf[i] == 0xF6 || buf[i] == 0xEE) {
				switch buf[i] {
				case 0xE6:
					buf[i+1] &= buf[i+3]
				case 0xF6:
					buf[i+1] |= buf[i+3]
				case 0xEE:
					buf[i+1] ^= buf[i+3]
				}
				deleteSpan(i+2, 2)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 26: AND/XOR/OR (IX+d) [DD A6/AE/B6 d] followed by OR A [B7] -> delete redundant OR A (1 B, 4 T).
			if i+4 <= len(buf) && !prot[i+3] && buf[i] == 0xDD &&
				(buf[i+1] == 0xA6 || buf[i+1] == 0xAE || buf[i+1] == 0xB6) && buf[i+3] == 0xB7 {
				deleteSpan(i+3, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 27: In-place CB shift on B/C: LD A, B/C; CB <shift> A; LD B/C, A -> CB <shift> B/C (2 B, 8 T).
			if i+4 <= len(buf) && !prot[i+1] && !prot[i+2] && !prot[i+3] &&
				buf[i+1] == 0xCB && (buf[i+2]&7) == 7 && buf[i+2] < 0x40 &&
				((buf[i] == 0x78 && buf[i+3] == 0x47) || (buf[i] == 0x79 && buf[i+3] == 0x4F)) &&
				isADeadSkip(buf, i+4, labels, fixups) {
				regIdx := byte(0) // B
				if buf[i] == 0x79 {
					regIdx = 1 // C
				}
				buf[i] = 0xCB
				buf[i+1] = (buf[i+2] &^ 7) | regIdx
				deleteSpan(i+2, 2)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 27b: In-place CB shift on (IX+d): LD A, (IX+d); CB <shift> A; LD (IX+d), A -> DD CB d <shift>(IX+d) (saves 4 B, 23 T!).
			if i+8 <= len(buf) && !prot[i+3] && !prot[i+5] &&
				buf[i] == 0xDD && buf[i+1] == 0x7E &&
				buf[i+3] == 0xCB && (buf[i+4]&7) == 7 && buf[i+4] < 0x40 &&
				buf[i+5] == 0xDD && buf[i+6] == 0x77 && buf[i+2] == buf[i+7] &&
				isADeadSkip(buf, i+8, labels, fixups) {
				disp := buf[i+2]
				cbOp := (buf[i+4] &^ 7) | 6 // (IX+d) target
				buf[i] = 0xDD
				buf[i+1] = 0xCB
				buf[i+2] = disp
				buf[i+3] = cbOp
				deleteSpan(i+4, 4)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 28: Redundant reload of A from B/C/(IX+d)/(sym) right after flag-only CP/OR A + conditional branch.
			{
				const (
					srcNone = iota
					srcB
					srcC
					srcIX
					srcSym
				)
				srcKind := srcNone
				prodLen := 0
				var ixDisp byte
				if buf[i] == 0x78 || buf[i] == 0x47 {
					srcKind, prodLen = srcB, 1
				} else if buf[i] == 0x79 || buf[i] == 0x4F {
					srcKind, prodLen = srcC, 1
				} else if i+3 <= len(buf) && buf[i] == 0xDD && (buf[i+1] == 0x7E || buf[i+1] == 0x77) {
					srcKind, prodLen, ixDisp = srcIX, 3, buf[i+2]
				} else if i+3 <= len(buf) && (buf[i] == 0x3A || buf[i] == 0x32) {
					srcKind, prodLen = srcSym, 3
				}
				if srcKind != srcNone && i+prodLen < len(buf) && !prot[i+prodLen] {
					p1 := i + prodLen
					deleted := false
					for seg := 0; seg < 3 && !deleted; seg++ {
						// Skip up to 2 neutral `LD HL,nn` / `LD DE,nn` setups (preserve A, B, C, IX slots, memory).
						for skips := 0; skips < 2 && p1+3 <= len(buf) && !prot[p1] && (buf[p1] == 0x21 || buf[p1] == 0x11); skips++ {
							p1 += 3
						}
						if p1 >= len(buf) || prot[p1] {
							break
						}
						testLen := 0
						switch {
						case buf[p1] == 0xB7 || (buf[p1] >= 0xB8 && buf[p1] <= 0xBF):
							testLen = 1
						case buf[p1] == 0xFE && p1+2 <= len(buf):
							testLen = 2
						case buf[p1] == 0xDD && p1+3 <= len(buf) && buf[p1+1] == 0xBE:
							testLen = 3
						}
						if testLen == 0 || p1+testLen >= len(buf) || prot[p1+testLen] {
							break
						}
						p2 := p1 + testLen
						brLen := 0
						switch buf[p2] {
						case 0x20, 0x28, 0x30, 0x38:
							brLen = 2
						case 0xC2, 0xCA, 0xD2, 0xDA:
							brLen = 3
						}
						if brLen == 0 || p2+brLen >= len(buf) || prot[p2+brLen] {
							break
						}
						p3 := p2 + brLen
						delLen := 0
						switch srcKind {
						case srcB:
							if buf[p3] == 0x78 {
								delLen = 1
							}
						case srcC:
							if buf[p3] == 0x79 {
								delLen = 1
							}
						case srcIX:
							if p3+3 <= len(buf) && buf[p3] == 0xDD && buf[p3+1] == 0x7E && buf[p3+2] == ixDisp {
								delLen = 3
							}
						case srcSym:
							if p3+3 <= len(buf) && buf[p3] == 0x3A {
								if sameSymOperand(i+1, p3+1) {
									delLen = 3
								}
							}
						}
						if delLen > 0 {
							deleteSpan(p3, delLen)
							deleted = true
							break
						}
						p1 = p3
					}
					if deleted {
						prot = rebuildProtected(len(buf))
						changed = true
						continue
					}
				}
			}

			// Pattern 29: LD HL, sym; ALU (HL); LD (sym), A -> LD HL, sym; ALU (HL); LD (HL), A (saves 2 B, 6 T).
			if i+7 <= len(buf) && !prot[i+3] && !prot[i+4] &&
				buf[i] == 0x21 && buf[i+4] == 0x32 &&
				(buf[i+3] == 0x86 || buf[i+3] == 0x8E || buf[i+3] == 0x96 || buf[i+3] == 0x9E ||
					buf[i+3] == 0xA6 || buf[i+3] == 0xAE || buf[i+3] == 0xB6) {
				r1, ok1 := relocAt(uint32(i + 1))
				r2, ok2 := relocAt(uint32(i + 5))
				sameImm := !ok1 && !ok2 && binary.LittleEndian.Uint16(buf[i+1:i+3]) == binary.LittleEndian.Uint16(buf[i+5:i+7])
				sameSym := ok1 && ok2 && r1.Target == r2.Target && r1.Addend == r2.Addend
				if sameImm || sameSym {
					buf[i+4] = 0x77 // LD (HL), A
					deleteSpan(i+5, 2)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 30: Dead LD A, r [78..7D] or LD A, n [3E n] immediately overwritten by LD A, ... / XOR A.
			if (buf[i] >= 0x78 && buf[i] <= 0x7D) || (buf[i] == 0x3E && i+2 <= len(buf)) {
				ln := 1
				if buf[i] == 0x3E {
					ln = 2
				}
				next := i + ln
				if next < len(buf) && !prot[next] {
					nb := buf[next]
					overwrites := nb == 0x3E || nb == 0x3A || nb == 0xAF ||
						(nb >= 0x78 && nb <= 0x7E) ||
						(nb == 0xDD && next+1 < len(buf) && buf[next+1] == 0x7E)
					if overwrites {
						deleteSpan(i, ln)
						prot = rebuildProtected(len(buf))
						changed = true
						continue
					}
				}
			}

			// Pattern 31a: LD A, r1 [78..7D]; LD r2, A [47/4F/57/5F/67/6F/77] -> LD r2, r1 (saves 1 B, 4 T) when A dead after.
			if i+2 < len(buf) && !prot[i+1] && !prot[i+2] &&
				buf[i] >= 0x78 && buf[i] <= 0x7D &&
				(buf[i+1] == 0x47 || buf[i+1] == 0x4F || buf[i+1] == 0x57 || buf[i+1] == 0x5F ||
					buf[i+1] == 0x67 || buf[i+1] == 0x6F || buf[i+1] == 0x77) &&
				overwritesAWithoutHL(buf, i+2) {
				r1 := buf[i] & 7
				r2 := (buf[i+1] >> 3) & 7
				buf[i] = 0x40 | (r2 << 3) | r1
				deleteSpan(i+1, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 31b: LD A, (IX+d) [DD 7E d]; LD r2, A [47/4F/57/5F/67/6F] -> LD r2, (IX+d) (saves 1 B, 4 T) when A dead after.
			if i+4 < len(buf) && !prot[i+3] && !prot[i+4] &&
				buf[i] == 0xDD && buf[i+1] == 0x7E &&
				(buf[i+3] == 0x47 || buf[i+3] == 0x4F || buf[i+3] == 0x57 || buf[i+3] == 0x5F ||
					buf[i+3] == 0x67 || buf[i+3] == 0x6F) &&
				overwritesAWithoutHL(buf, i+4) {
				r2 := (buf[i+3] >> 3) & 7
				buf[i+1] = 0x46 | (r2 << 3)
				deleteSpan(i+3, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 32: Adjacent constant byte stores to same global (sym+k and sym+k±1) -> LD HL, imm16; LD (sym+minK), HL (saves 1-4 B, 4-14 T).
			if buf[i] == 0xAF || (buf[i] == 0x3E && i+2 <= len(buf)) {
				l1 := 1
				var c1 byte
				if buf[i] == 0x3E {
					l1 = 2
					c1 = buf[i+1]
				}
				st1 := i + l1
				if st1+3 <= len(buf) && !prot[st1] && buf[st1] == 0x32 {
					p2 := st1 + 3
					if p2 < len(buf) && !prot[p2] {
						l2 := -1
						var c2 byte
						if buf[p2] == 0xAF {
							l2, c2 = 1, 0
						} else if buf[p2] == 0x3E && p2+2 <= len(buf) {
							l2, c2 = 2, buf[p2+1]
						} else if buf[p2] == 0x32 {
							l2, c2 = 0, c1
						}
						if l2 >= 0 {
							st2 := p2 + l2
							end2 := st2 + 3
							if end2 <= len(buf) && (l2 == 0 || !prot[st2]) && buf[st2] == 0x32 &&
								isADeadSkip(buf, end2, labels, fixups) &&
								isHLDeadAt(buf, end2, labels, fixups, relocAt, noRetHLFuncs, hotRST) {
								ri1 := relocIdxAt(uint32(st1 + 1))
								ri2 := relocIdxAt(uint32(st2 + 1))
								if ri1 >= 0 && ri2 >= 0 && rels[ri1].Target == rels[ri2].Target {
									diff := rels[ri2].Addend - rels[ri1].Addend
									if diff == 1 || diff == -1 {
										var lo, hi byte
										var minAddend int32
										if diff == 1 {
											lo, hi, minAddend = c1, c2, rels[ri1].Addend
										} else {
											lo, hi, minAddend = c2, c1, rels[ri2].Addend
										}
										oldLen := end2 - i
										// Keep reloc ri1 relocated to i+4, remove ri2 before deleting trailing bytes.
										rels[ri1].Offset = uint32(i + 4)
										rels[ri1].Addend = minAddend
										rels = append(rels[:ri2], rels[ri2+1:]...)
										buf[i] = 0x21
										buf[i+1] = lo
										buf[i+2] = hi
										buf[i+3] = 0x22
										buf[i+4] = 0
										buf[i+5] = 0
										deleteSpan(i+6, oldLen-6)
										prot = rebuildProtected(len(buf))
										changed = true
										continue
									}
								}
							}
						}
					}
				}
			}

			// Pattern 33: Consecutive constant writes to the same immediate MMIO address (e.g. PSG 0x7F11):
			//             LD A, c1; LD (imm), A; LD A, c2; LD (imm), A [10 B] ->
			//             LD HL, imm; LD (HL), c1; LD (HL), c2 [7 B] (saves 3 B + 10 T per pair, 3 B per extra write!).
			if i+10 <= len(buf) && buf[i] == 0x3E && !prot[i+2] && buf[i+2] == 0x32 &&
				!prot[i+5] && buf[i+5] == 0x3E && !prot[i+7] && buf[i+7] == 0x32 &&
				relocIdxAt(uint32(i+3)) < 0 && relocIdxAt(uint32(i+8)) < 0 &&
				buf[i+3] == buf[i+8] && buf[i+4] == buf[i+9] {
				addrLo, addrHi := buf[i+3], buf[i+4]
				vals := []byte{buf[i+1], buf[i+6]}
				endPos := i + 10
				for endPos+5 <= len(buf) && !prot[endPos] && !prot[endPos+2] &&
					buf[endPos] == 0x3E && buf[endPos+2] == 0x32 &&
					relocIdxAt(uint32(endPos+3)) < 0 &&
					buf[endPos+3] == addrLo && buf[endPos+4] == addrHi {
					vals = append(vals, buf[endPos+1])
					endPos += 5
				}
				if isADeadSkip(buf, endPos, labels, fixups) && isHLDeadAt(buf, endPos, labels, fixups, relocAt, noRetHLFuncs, hotRST) {
					oldLen := endPos - i
					newLen := 3 + 2*len(vals)
					buf[i] = 0x21
					buf[i+1] = addrLo
					buf[i+2] = addrHi
					for k, v := range vals {
						buf[i+3+2*k] = 0x36 // LD (HL), n
						buf[i+4+2*k] = v
					}
					deleteSpan(i+newLen, oldLen-newLen)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 34: CP 0x80; JR/JP C/NC -> ADD A, A; JR/JP NC/C (saves 1 B + 3 T) when A is dead on BOTH paths!
			// (Only safe when A is dead after branch; conservative: check fallthrough overwrites A and branch target overwrites A.)
			if i+4 <= len(buf) && !prot[i+2] && buf[i] == 0xFE && buf[i+1] == 0x80 {
				var invOp byte
				brLen := 0
				switch buf[i+2] {
				case 0x30: // JR NC -> JR C
					invOp, brLen = 0x38, 2
				case 0x38: // JR C -> JR NC
					invOp, brLen = 0x30, 2
				case 0xD2: // JP NC -> JP C
					invOp, brLen = 0xDA, 3
				case 0xDA: // JP C -> JP NC
					invOp, brLen = 0xD2, 3
				}
				if brLen > 0 && i+2+brLen <= len(buf) && isADeadSkip(buf, i+2+brLen, labels, fixups) {
					if fi := fixupIdxAt(uint32(i + 3)); fi >= 0 {
						if tgt, ok := labels[fixups[fi].label]; ok && isADeadSkip(buf, int(tgt), labels, fixups) {
							buf[i] = 0x87 // ADD A, A
							buf[i+2] = invOp
							deleteSpan(i+1, 1)
							prot = rebuildProtected(len(buf))
							changed = true
							continue
						}
					}
				}
			}

			// Pattern 35: Redundant reload at a single-predecessor branch target:
			//   LD HL,(nn) | LD A,(nn) | LD A,(IX+d); <reg-preserving tests>; JR/JP [cc], L
			//   ... (unconditional transfer) ...
			//   L: <same load>  -> delete the reload at L (3 B, 16/13/19 T).
			if (buf[i] == 0x2A || buf[i] == 0x3A || (buf[i] == 0xDD && i+3 <= len(buf) && buf[i+1] == 0x7E)) && i+3 <= len(buf) {
				isHL := buf[i] == 0x2A
				j := i + 3
				ok := true
				for steps := 0; steps < 5 && ok; steps++ {
					if j >= len(buf) || prot[j] {
						ok = false
						break
					}
					if isJumpOp(buf[j]) {
						break
					}
					if !preservesLoadedReg(buf, j, isHL, relocAt, i) {
						ok = false
						break
					}
					j += z80InstrLen(buf, j)
				}
				if ok && j < len(buf) && isJumpOp(buf[j]) {
					if fi := fixupIdxAt(uint32(j + 1)); fi >= 0 {
						lbl := fixups[fi].label
						if t, okT := labels[lbl]; okT && len(lbl) > 0 && lbl[0] == '.' && int(t)+3 <= len(buf) && int(t) != i {
							tt := int(t)
							_, tInData := dataSpanEnd(t)
							same := false
							if !tInData && buf[tt] == buf[i] {
								if buf[i] == 0xDD {
									same = buf[tt+1] == 0x7E && buf[tt+2] == buf[i+2]
								} else {
									same = sameSymOperand(i+1, tt+1)
								}
							}
							if same && labelRefCount(lbl) == 1 && predNoFallthrough(tt) {
								deleteSpan(tt, 3)
								if tt < i {
									i -= 3
								}
								prot = rebuildProtected(len(buf))
								changed = true
								continue
							}
						}
					}
				}
			}

			// Pattern 36: BC used as a scratch copy around a 16-bit RMW store:
			//   LD B,H; LD C,L; INC/DEC HL (x1..2); LD (nn),HL; LD H,B; LD L,C
			// -> INC/DEC HL (xk); LD (nn),HL; DEC/INC HL (xk) when BC is dead afterwards (saves 2-3 B, 6-10 T).
			if i+2 <= len(buf) && buf[i] == 0x44 && buf[i+1] == 0x4D && !prot[i+1] {
				k := i + 2
				n := 0
				var stepOp byte
				for k < len(buf) && n < 3 && !prot[k] && (buf[k] == 0x23 || buf[k] == 0x2B) {
					if n == 0 {
						stepOp = buf[k]
					} else if buf[k] != stepOp {
						break
					}
					n++
					k++
				}
				if n >= 1 && n <= 2 && k+5 <= len(buf) && !prot[k] && buf[k] == 0x22 &&
					!prot[k+3] && buf[k+3] == 0x60 && !prot[k+4] && buf[k+4] == 0x69 && bcDeadAt(buf, k+5) {
					inv := byte(0x2B)
					if stepOp == 0x2B {
						inv = 0x23
					}
					if n == 1 {
						buf[k+3] = inv
						deleteSpan(k+4, 1)
					} else {
						buf[k+3] = inv
						buf[k+4] = inv
					}
					deleteSpan(i, 2)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 37: LD H,B; LD L,C; INC/DEC HL; LD B,H; LD C,L -> INC/DEC BC when HL is dead (saves 4 B, 16 T).
			if i+5 <= len(buf) && buf[i] == 0x60 && buf[i+1] == 0x69 && (buf[i+2] == 0x23 || buf[i+2] == 0x2B) &&
				buf[i+3] == 0x44 && buf[i+4] == 0x4D && !prot[i+1] && !prot[i+2] && !prot[i+3] && !prot[i+4] &&
				hlOverwrittenAt(buf, i+5) {
				if buf[i+2] == 0x23 {
					buf[i] = 0x03 // INC BC
				} else {
					buf[i] = 0x0B // DEC BC
				}
				deleteSpan(i+1, 4)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 38: LD H,B; LD L,C; LD (nn),HL; LD H,B; LD L,C -> drop the second copy (2 B, 8 T).
			if i+7 <= len(buf) && buf[i] == 0x60 && buf[i+1] == 0x69 && buf[i+2] == 0x22 &&
				buf[i+5] == 0x60 && buf[i+6] == 0x69 && !prot[i+2] && !prot[i+5] && !prot[i+6] {
				deleteSpan(i+5, 2)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 40: Dead write to B or C (LD B/C, A|r|n) whose value is never read on any path.
			if (buf[i] == 0x47 || buf[i] == 0x4F || buf[i] == 0x06 || buf[i] == 0x0E ||
				(buf[i] >= 0x41 && buf[i] <= 0x45) || (buf[i] >= 0x48 && buf[i] <= 0x4D && buf[i] != 0x49)) && i+1 <= len(buf) {
				reg := 0 // B
				if buf[i] == 0x4F || buf[i] == 0x0E || (buf[i] >= 0x48 && buf[i] <= 0x4D) {
					reg = 1 // C
				}
				ln := z80InstrLen(buf, i)
				if i+ln <= len(buf) && regBCDeadAt(buf, i+ln, reg, labels, fixups, dataSpanEnd, relocAt) {
					deleteSpan(i, ln)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 41: Pointless round-trip copy via B/C of an untouched D/E/A-free register:
			//   LD r1,r2; <straight-line code not touching r1/r2, no calls>; LD r2,r1 (r1 in B/C, r2 in D/E)
			// -> delete both copies when r1 is dead afterwards (2 B, 8 T).
			if i+1 < len(buf) && (buf[i] == 0x4B || buf[i] == 0x4A || buf[i] == 0x43 || buf[i] == 0x42) {
				r1 := int((buf[i] >> 3) & 7) // 0=B, 1=C
				r2 := int(buf[i] & 7)        // 2=D, 3=E
				back := byte(0x40 | (r2 << 3) | r1)
				j := i + 1
				found := -1
				for steps := 0; steps < 12 && j < len(buf); steps++ {
					if prot[j] || isCtrlTransfer(buf, j) {
						break
					}
					if buf[j] == back {
						found = j
						break
					}
					if instrTouchesReg8(buf, j, r1) || instrTouchesReg8(buf, j, r2) {
						break
					}
					j += z80InstrLen(buf, j)
				}
				if found > 0 && regBCDeadAt(buf, found+1, r1, labels, fixups, dataSpanEnd, relocAt) {
					deleteSpan(found, 1)
					deleteSpan(i, 1)
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 42: Rename a short-lived B/C copy of A to free D/E:
			//   LD B,A; <reads of B, no D use>; ... (D overwritten before read)
			// -> LD D,A; <reads of D> (lets the B/C save be dropped entirely).
			if buf[i] == 0x47 || buf[i] == 0x4F {
				from := 0
				if buf[i] == 0x4F {
					from = 1
				}
				for _, to := range []int{2, 3} {
					if tryRenameReg8(buf, i, from, to, prot, labels, fixups, dataSpanEnd, relocAt) {
						changed = true
						break
					}
				}
			}

			// Pattern 43: Repeated array-address idiom with unchanged index register and HL/DE:
			//   LD L,B|C; LD H,0; LD DE,sym; ADD HL,DE ... (HL/DE/index untouched) ... same idiom
			// -> delete the second idiom (7 B, 38 T).
			if i+7 <= len(buf) && isIdxIdiom(buf, i) {
				r := int(buf[i] & 7)
				j := i + 7
				deleted := false
				for steps := 0; steps < 10 && j < len(buf); steps++ {
					if prot[j] {
						break
					}
					if j+7 <= len(buf) && isIdxIdiom(buf, j) && buf[j] == buf[i] &&
						!prot[j+1] && !prot[j+3] && !prot[j+6] && sameAbsOperand(i+4, j+4) {
						deleteSpan(j, 7)
						deleted = true
						break
					}
					if isCtrlTransfer(buf, j) || !instrPreservesIdxRegs(buf, j, r) {
						break
					}
					j += z80InstrLen(buf, j)
				}
				if deleted {
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 44: LD HL, sym; INC/DEC (HL); LD A, (sym) [21 lo hi 34/35 3A lo hi] ->
			//   44a: if followed by OR A + JR/JP Z/NZ with A dead on both paths, delete LD A,(sym); OR A (4 B, 17 T)!
			//   44b: otherwise replace LD A,(sym) with LD A,(HL) (2 B, 6 T)!
			if i+7 <= len(buf) && !prot[i+3] && !prot[i+4] &&
				buf[i] == 0x21 && (buf[i+3] == 0x34 || buf[i+3] == 0x35) && buf[i+4] == 0x3A &&
				sameAbsOperand(i+1, i+5) {
				if i+9 <= len(buf) && !prot[i+7] && !prot[i+8] && buf[i+7] == 0xB7 && isZeroBranch(buf[i+8]) {
					brLen := 2
					if buf[i+8] >= 0xC0 {
						brLen = 3
					}
					if i+8+brLen <= len(buf) && isADeadSkip(buf, i+8+brLen, labels, fixups) {
						if fi := fixupIdxAt(uint32(i + 9)); fi >= 0 {
							if tgt, ok := labels[fixups[fi].label]; ok && isADeadSkip(buf, int(tgt), labels, fixups) {
								deleteSpan(i+4, 4)
								prot = rebuildProtected(len(buf))
								changed = true
								continue
							}
						}
					}
				}
				buf[i+4] = 0x7E // LD A, (HL)
				deleteSpan(i+5, 2)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 45c: Struct-pointer BC+k offset reuse:
			//   LD B,H; LD C,L; <k x INC HL + HL/BC-preserving ops>; LD H,B; LD L,C; <m x INC HL>
			// -> replace `LD H,B; LD L,C; <m x INC HL>` with `<(m-k) x INC HL>` when 0 <= m-k <= 2 (saves >= 2 B).
			if i+2 <= len(buf) && buf[i] == 0x44 && buf[i+1] == 0x4D && !prot[i+1] {
				j := i + 2
				hlOff := 0
				rewrote := false
				for steps := 0; steps < 16 && j < len(buf); steps++ {
					if prot[j] {
						break
					}
					if buf[j] == 0x23 {
						hlOff++
						j++
						continue
					}
					if buf[j] == 0x60 && j+1 < len(buf) && !prot[j+1] && buf[j+1] == 0x69 {
						m := 0
						for j+2+m < len(buf) && !prot[j+2+m] && buf[j+2+m] == 0x23 {
							m++
						}
						if m >= hlOff {
							deleteSpan(j, 2+hlOff)
							rewrote = true
						}
						break
					}
					if !instrPreservesHL(buf, j) || instrTouchesReg8(buf, j, 0) || instrTouchesReg8(buf, j, 1) || isCtrlTransfer(buf, j) {
						break
					}
					j += z80InstrLen(buf, j)
				}
				if rewrote {
					prot = rebuildProtected(len(buf))
					changed = true
					continue
				}
			}

			// Pattern 46a: LD L, r [68..6F]; LD H, 0 [26 00]; LD H, L [65]; LD L, 0 [2E 00] -> LD H, r; LD L, 0 (3 B, 11 T).
			if i+6 <= len(buf) && !prot[i+1] && !prot[i+3] && !prot[i+4] &&
				buf[i] >= 0x68 && buf[i] <= 0x6F && buf[i] != 0x6E &&
				buf[i+1] == 0x26 && buf[i+2] == 0x00 && relocIdxAt(uint32(i+2)) < 0 && buf[i+3] == 0x65 &&
				buf[i+4] == 0x2E && buf[i+5] == 0x00 {
				buf[i] = 0x60 | (buf[i] & 7) // LD H, r
				deleteSpan(i+1, 3)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 46b: (uint16(A) << 8) | uint16(r):
			//   LD H, A [67]; LD L, 0 [2E 00]; LD E, r [58..5D]; LD D, 0 [16 00];
			//   LD A, L [7D]; OR E [B3]; LD L, A [6F]; LD A, H [7C]; OR D [B2]; LD H, A [67]
			// -> LD H, A; LD L, r (saves 10 B, 35 T).
			if i+12 <= len(buf) && !prot[i+1] && !prot[i+3] && !prot[i+4] && !prot[i+6] &&
				!prot[i+7] && !prot[i+8] && !prot[i+9] && !prot[i+10] && !prot[i+11] &&
				buf[i] == 0x67 && buf[i+1] == 0x2E && buf[i+2] == 0x00 &&
				buf[i+3] >= 0x58 && buf[i+3] <= 0x5D && buf[i+4] == 0x16 && buf[i+5] == 0x00 &&
				buf[i+6] == 0x7D && buf[i+7] == 0xB3 && buf[i+8] == 0x6F &&
				buf[i+9] == 0x7C && buf[i+10] == 0xB2 && buf[i+11] == 0x67 {
				r := buf[i+3] & 7
				buf[i+1] = 0x68 | r // LD L, r
				deleteSpan(i+2, 10)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 46c: (uint16(A) << 8) | (IX+d1..d2):
			//   LD H, A [67]; LD L, 0 [2E 00]; LD E, (IX+d1) [DD 5E d1]; LD D, (IX+d2) [DD 56 d2];
			//   LD A, L [7D]; OR E [B3]; LD L, A [6F]; LD A, H [7C]; OR D [B2]; LD H, A [67]
			// -> OR (IX+d2) [DD B6 d2]; LD H, A [67]; LD L, (IX+d1) [DD 6E d1] (saves 8 B, 35 T).
			if i+15 <= len(buf) && !prot[i+1] && !prot[i+3] && !prot[i+6] && !prot[i+9] &&
				!prot[i+10] && !prot[i+11] && !prot[i+12] && !prot[i+13] && !prot[i+14] &&
				buf[i] == 0x67 && buf[i+1] == 0x2E && buf[i+2] == 0x00 &&
				buf[i+3] == 0xDD && buf[i+4] == 0x5E &&
				buf[i+6] == 0xDD && buf[i+7] == 0x56 &&
				buf[i+9] == 0x7D && buf[i+10] == 0xB3 && buf[i+11] == 0x6F &&
				buf[i+12] == 0x7C && buf[i+13] == 0xB2 && buf[i+14] == 0x67 {
				d1, d2 := buf[i+5], buf[i+8]
				buf[i] = 0xDD
				buf[i+1] = 0xB6 // OR (IX+d2)
				buf[i+2] = d2
				buf[i+3] = 0x67 // LD H, A
				buf[i+4] = 0xDD
				buf[i+5] = 0x6E // LD L, (IX+d1)
				buf[i+6] = d1
				deleteSpan(i+7, 8)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 47: LD A, B/C; ADD A, A; LD B/C, A -> SLA B/C (1 B, 4 T) and
			//             LD A, (IX+d); ADD A, A; LD (IX+d), A -> SLA (IX+d) (3 B, 19 T) when A dead after.
			if i+3 <= len(buf) && !prot[i+1] && !prot[i+2] && buf[i+1] == 0x87 &&
				((buf[i] == 0x78 && buf[i+2] == 0x47) || (buf[i] == 0x79 && buf[i+2] == 0x4F)) &&
				isADeadSkip(buf, i+3, labels, fixups) {
				cbOp := byte(0x20) // SLA B
				if buf[i] == 0x79 {
					cbOp = 0x21 // SLA C
				}
				buf[i] = 0xCB
				buf[i+1] = cbOp
				deleteSpan(i+2, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}
			if i+7 <= len(buf) && !prot[i+3] && !prot[i+4] &&
				buf[i] == 0xDD && buf[i+1] == 0x7E && buf[i+3] == 0x87 &&
				buf[i+4] == 0xDD && buf[i+5] == 0x77 && buf[i+2] == buf[i+6] &&
				isADeadSkip(buf, i+7, labels, fixups) {
				disp := buf[i+2]
				buf[i] = 0xDD
				buf[i+1] = 0xCB
				buf[i+2] = disp
				buf[i+3] = 0x26 // SLA (IX+d)
				deleteSpan(i+4, 3)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Pattern 48: Adjacent non-overlapping global byte-to-byte copies:
			//   LD A,(s1+k1); LD (s2+k2),A; LD A,(s1+k1±1); LD (s2+k2±1),A [12 B, 52 T]
			// -> LD HL,(s1+min1); LD (s2+min2),HL [6 B, 32 T] (saves 6 B, 20 T) when A dead after.
			if i+12 <= len(buf) && !prot[i+3] && !prot[i+6] && !prot[i+9] &&
				buf[i] == 0x3A && buf[i+3] == 0x32 && buf[i+6] == 0x3A && buf[i+9] == 0x32 &&
				isADeadSkip(buf, i+12, labels, fixups) &&
				isHLDeadAt(buf, i+12, labels, fixups, relocAt, noRetHLFuncs, hotRST) {
				ri1 := relocIdxAt(uint32(i + 1))
				ri2 := relocIdxAt(uint32(i + 4))
				ri3 := relocIdxAt(uint32(i + 7))
				ri4 := relocIdxAt(uint32(i + 10))
				if ri1 >= 0 && ri2 >= 0 && ri3 >= 0 && ri4 >= 0 &&
					rels[ri1].Target == rels[ri3].Target && rels[ri2].Target == rels[ri4].Target {
					d1 := rels[ri3].Addend - rels[ri1].Addend
					d2 := rels[ri4].Addend - rels[ri2].Addend
					if (d1 == 1 && d2 == 1) || (d1 == -1 && d2 == -1) {
						min1, min2 := rels[ri1].Addend, rels[ri2].Addend
						if d1 == -1 {
							min1, min2 = rels[ri3].Addend, rels[ri4].Addend
						}
						noAlias := rels[ri1].Target != rels[ri2].Target || min1+2 <= min2 || min2+2 <= min1
						if noAlias {
							rels[ri1].Offset = uint32(i + 1)
							rels[ri1].Addend = min1
							rels[ri2].Offset = uint32(i + 4)
							rels[ri2].Addend = min2
							// Remove ri3 and ri4 (highest index first) before deleting trailing bytes.
							hi, lo := ri3, ri4
							if lo > hi {
								hi, lo = lo, hi
							}
							rels = append(rels[:hi], rels[hi+1:]...)
							rels = append(rels[:lo], rels[lo+1:]...)
							buf[i] = 0x2A   // LD HL, (s1+min1)
							buf[i+3] = 0x22 // LD (s2+min2), HL
							deleteSpan(i+6, 6)
							prot = rebuildProtected(len(buf))
							changed = true
							continue
						}
					}
				}
			}

			// Pattern 49: Single-bit test on register / (HL) / (IX+d) followed by Z/NZ branch with A dead:
			//   LD A, r/(HL) [78..7E]; AND 1<<k [E6 imm]; JR/JP Z/NZ -> BIT k, r/(HL) [CB (40|k<<3|r)] (saves 1 B, 2-3 T)
			//   LD A, (IX+d) [DD 7E d]; AND 1<<k [E6 imm]; JR/JP Z/NZ -> BIT k, (IX+d) [DD CB d (46|k<<3)] (saves 1 B, 6 T)
			if i+5 <= len(buf) && !prot[i+1] && !prot[i+3] &&
				buf[i] >= 0x78 && buf[i] <= 0x7E && buf[i+1] == 0xE6 &&
				buf[i+2] != 0 && (buf[i+2]&(buf[i+2]-1)) == 0 && isZeroBranch(buf[i+3]) {
				brLen := 2
				if buf[i+3] >= 0xC0 {
					brLen = 3
				}
				if i+3+brLen <= len(buf) && isADeadSkip(buf, i+3+brLen, labels, fixups) {
					if fi := fixupIdxAt(uint32(i + 4)); fi >= 0 {
						if tgt, ok := labels[fixups[fi].label]; ok && isADeadSkip(buf, int(tgt), labels, fixups) {
							var bit uint8
							for m := buf[i+2]; m > 1; m >>= 1 {
								bit++
							}
							r := buf[i] & 7
							buf[i] = 0xCB
							buf[i+1] = 0x40 | (bit << 3) | r
							deleteSpan(i+2, 1)
							prot = rebuildProtected(len(buf))
							changed = true
							continue
						}
					}
				}
			}
			if i+7 <= len(buf) && !prot[i+3] && !prot[i+5] &&
				buf[i] == 0xDD && buf[i+1] == 0x7E && buf[i+3] == 0xE6 &&
				buf[i+4] != 0 && (buf[i+4]&(buf[i+4]-1)) == 0 && isZeroBranch(buf[i+5]) {
				brLen := 2
				if buf[i+5] >= 0xC0 {
					brLen = 3
				}
				if i+5+brLen <= len(buf) && isADeadSkip(buf, i+5+brLen, labels, fixups) {
					if fi := fixupIdxAt(uint32(i + 6)); fi >= 0 {
						if tgt, ok := labels[fixups[fi].label]; ok && isADeadSkip(buf, int(tgt), labels, fixups) {
							var bit uint8
							for m := buf[i+4]; m > 1; m >>= 1 {
								bit++
							}
							disp := buf[i+2]
							buf[i] = 0xDD
							buf[i+1] = 0xCB
							buf[i+2] = disp
							buf[i+3] = 0x46 | (bit << 3)
							deleteSpan(i+4, 1)
							prot = rebuildProtected(len(buf))
							changed = true
							continue
						}
					}
				}
			}

			// Pattern 50: LD A, (HL) [7E]; LD r, A [47/4F/57/5F/67/6F] -> LD r, (HL) when A is dead (1 B, 4 T).
			if i+2 <= len(buf) && !prot[i+1] && buf[i] == 0x7E &&
				(buf[i+1] == 0x47 || buf[i+1] == 0x4F || buf[i+1] == 0x57 || buf[i+1] == 0x5F ||
					buf[i+1] == 0x67 || buf[i+1] == 0x6F) &&
				isADeadSkip(buf, i+2, labels, fixups) {
				buf[i] = 0x46 | (buf[i+1] & 0x38) // LD r, (HL)
				deleteSpan(i+1, 1)
				prot = rebuildProtected(len(buf))
				changed = true
				continue
			}

			// Advance by exact Z80 instruction length so we never match mid-instruction!
			i += z80InstrLen(buf, i)
		}
		if !changed {
			break
		}
	}
	return buf, labels, fixups, rels, spans
}

func isZeroBranch(op byte) bool {
	return op == 0x20 || op == 0x28 || op == 0xC2 || op == 0xCA
}

// isJumpOp reports whether op is a local JR/JR cc/JP/JP cc opcode.
func isJumpOp(op byte) bool {
	switch op {
	case 0x18, 0x20, 0x28, 0x30, 0x38, 0xC3, 0xC2, 0xCA, 0xD2, 0xDA:
		return true
	}
	return false
}

// preservesLoadedReg reports whether the instruction at p keeps both the register loaded at
// loadPos (HL when isHL, else A) and the memory it was loaded from unchanged.
func preservesLoadedReg(buf []byte, p int, isHL bool, relocAt func(uint32) (Reloc, bool), loadPos int) bool {
	op := buf[p]
	if isHL {
		switch op {
		case 0x7C, 0x7D, 0xB4, 0xB5, 0xBC, 0xBD, 0xA4, 0xA5, 0xB7, 0xA7, 0x47, 0x4F, 0x57, 0x5F:
			return true
		case 0xFE, 0xE6, 0xF6:
			return p+2 <= len(buf)
		case 0xCB:
			if p+2 > len(buf) {
				return false
			}
			cb := buf[p+1]
			return cb >= 0x40 && cb <= 0x7F && ((cb&7) == 4 || (cb&7) == 5)
		case 0x22:
			if p+3 > len(buf) {
				return false
			}
			r1, ok1 := relocAt(uint32(loadPos + 1))
			r2, ok2 := relocAt(uint32(p + 1))
			return ok1 && ok2 && r1.Target == r2.Target && r1.Addend == r2.Addend
		}
		return false
	}
	switch op {
	case 0xB7, 0xA7, 0xB8, 0xB9, 0xBA, 0xBB, 0xBC, 0xBD, 0xBE, 0xBF,
		0x47, 0x4F, 0x57, 0x5F, 0x67, 0x6F, 0x77:
		return true
	case 0xFE:
		return p+2 <= len(buf)
	case 0x21, 0x2A, 0x32:
		return p+3 <= len(buf)
	case 0xCB:
		if p+2 > len(buf) {
			return false
		}
		cb := buf[p+1]
		return cb >= 0x40 && cb <= 0x7F
	case 0xDD:
		if p+3 > len(buf) {
			return false
		}
		return buf[p+1] == 0xBE || buf[p+1] == 0x77
	}
	return false
}

// z80TouchesBC conservatively reports whether the instruction at p reads or writes B, C, or BC
// (or transfers control in a way that may observe BC).
func z80TouchesBC(buf []byte, p int) bool {
	if p >= len(buf) {
		return true
	}
	op := buf[p]
	switch op {
	case 0xDD, 0xFD:
		if p+1 >= len(buf) {
			return true
		}
		switch buf[p+1] {
		case 0x09, 0x46, 0x4E, 0x70, 0x71, 0x44, 0x45, 0x4C, 0x4D, 0x60, 0x61, 0x68, 0x69, 0xC5, 0xC1:
			return true
		}
		return false
	case 0xCB:
		if p+1 >= len(buf) {
			return true
		}
		r := buf[p+1] & 7
		return r == 0 || r == 1
	case 0xED:
		if p+1 >= len(buf) {
			return true
		}
		switch buf[p+1] {
		case 0x5B, 0x53, 0x52, 0x5A, 0x44, 0x56, 0x4D, 0x6B, 0x63, 0x62, 0x6A:
			return false
		}
		return true
	}
	x, y, z := op>>6, (op>>3)&7, op&7
	switch x {
	case 0:
		switch z {
		case 0:
			return y == 2 // DJNZ
		case 1, 3:
			return (y >> 1) == 0 // LD BC,nn / ADD HL,BC / INC BC / DEC BC
		case 2:
			return (y >> 1) == 0 // LD (BC),A / LD A,(BC)
		case 4, 5, 6:
			return y == 0 || y == 1
		}
		return false
	case 1:
		if op == 0x76 {
			return false
		}
		return y == 0 || y == 1 || z == 0 || z == 1
	case 2:
		return z == 0 || z == 1
	default:
		return op == 0xC5 || op == 0xC1
	}
}

// isCtrlTransfer reports whether the instruction at p may transfer control.
func isCtrlTransfer(buf []byte, p int) bool {
	op := buf[p]
	if op == 0xDD || op == 0xFD {
		return p+1 < len(buf) && buf[p+1] == 0xE9
	}
	if op == 0xED {
		return p+1 < len(buf) && (buf[p+1] == 0x4D || buf[p+1] == 0x45)
	}
	switch op {
	case 0x10, 0x18, 0x20, 0x28, 0x30, 0x38, 0xC3, 0xC9, 0xCD, 0xE9:
		return true
	}
	if (op & 0xC7) == 0xC0 { // RET cc
		return true
	}
	if (op & 0xC7) == 0xC2 { // JP cc
		return true
	}
	if (op & 0xC7) == 0xC4 { // CALL cc
		return true
	}
	if (op & 0xC7) == 0xC7 { // RST
		return true
	}
	return false
}

// bcDeadAt reports whether BC is overwritten (POP BC / LD BC,nn / RST 18h epilogue)
// on the straight-line path starting at p before any read of B or C.
func bcDeadAt(buf []byte, p int) bool {
	for steps := 0; steps < 16 && p < len(buf); steps++ {
		switch buf[p] {
		case 0xC1, 0x01, 0xDF:
			return true
		}
		if z80TouchesBC(buf, p) || isCtrlTransfer(buf, p) {
			return false
		}
		p += z80InstrLen(buf, p)
	}
	return false
}

// hlOverwrittenAt reports whether the instruction(s) at p overwrite HL completely before reading it.
func hlOverwrittenAt(buf []byte, p int) bool {
	if p >= len(buf) {
		return false
	}
	op := buf[p]
	switch op {
	case 0x21, 0x2A:
		return p+3 <= len(buf)
	case 0xE1:
		return true
	}
	isLoadHFromSafe := func(b byte) bool { return b >= 0x60 && b <= 0x63 || b == 0x67 }
	isLoadLFromSafe := func(b byte) bool { return b >= 0x68 && b <= 0x6B || b == 0x6F }
	if p+1 < len(buf) {
		if isLoadHFromSafe(op) && (isLoadLFromSafe(buf[p+1]) || (buf[p+1] == 0x2E && p+2 < len(buf))) {
			return true
		}
		if isLoadLFromSafe(op) && (isLoadHFromSafe(buf[p+1]) || (buf[p+1] == 0x26 && p+2 < len(buf))) {
			return true
		}
		if op == 0x26 && p+2 < len(buf) && (isLoadLFromSafe(buf[p+2]) || (buf[p+2] == 0x2E && p+3 < len(buf))) {
			return true
		}
		if op == 0x2E && p+2 < len(buf) && (isLoadHFromSafe(buf[p+2]) || (buf[p+2] == 0x26 && p+3 < len(buf))) {
			return true
		}
	}
	if op == 0xDD && p+4 <= len(buf) {
		a := buf[p+1]
		if a == 0x6E {
			if p+6 <= len(buf) && buf[p+3] == 0xDD && buf[p+4] == 0x66 {
				return true
			}
			if isLoadHFromSafe(buf[p+3]) || (buf[p+3] == 0x26 && p+5 <= len(buf)) {
				return true
			}
		}
		if a == 0x66 {
			if p+6 <= len(buf) && buf[p+3] == 0xDD && buf[p+4] == 0x6E {
				return true
			}
			if isLoadLFromSafe(buf[p+3]) || (buf[p+3] == 0x2E && p+5 <= len(buf)) {
				return true
			}
		}
	}
	return false
}

// isHLDeadAt reports whether HL is completely overwritten before being read along all
// reachable paths starting at next (bounded lookahead, following unconditional JR/JP,
// verifying both arms of conditional branches, and checking CALL targets whose entry
// overwrites HL before reading it).
func isHLDeadAt(buf []byte, next int, labels map[string]uint32, fixups []localFixup, relocAt func(uint32) (Reloc, bool), noRetHLFuncs map[string]bool, hotRST [3]string) bool {
	return isHLDeadAtDepth(buf, next, labels, fixups, relocAt, noRetHLFuncs, hotRST, 0)
}

func enclosingFuncNoRetHL(p int, labels map[string]uint32, noRetHLFuncs map[string]bool) bool {
	if len(noRetHLFuncs) == 0 {
		return false
	}
	bestName := ""
	bestOff := -1
	for name, off := range labels {
		if len(name) == 0 || name[0] == '.' {
			continue
		}
		ioff := int(off)
		if ioff <= p && ioff > bestOff {
			bestOff = ioff
			bestName = name
		}
	}
	return bestName != "" && noRetHLFuncs[bestName]
}

func isHLDeadAtDepth(buf []byte, next int, labels map[string]uint32, fixups []localFixup, relocAt func(uint32) (Reloc, bool), noRetHLFuncs map[string]bool, hotRST [3]string, depth int) bool {
	p := next
	jumps := 0
	hDead, lDead := false, false
	for step := 0; step < 24 && p < len(buf); step++ {
		if hlOverwrittenAt(buf, p) {
			return true
		}
		op := buf[p]
		// Track independent overwrites of H and L (possibly interleaved with HL-independent ops).
		if (op >= 0x60 && op <= 0x63) || op == 0x67 {
			hDead = true
			if hDead && lDead {
				return true
			}
			p++
			continue
		}
		if op == 0x26 && p+2 <= len(buf) {
			hDead = true
			if hDead && lDead {
				return true
			}
			p += 2
			continue
		}
		if (op >= 0x68 && op <= 0x6B) || op == 0x6F {
			lDead = true
			if hDead && lDead {
				return true
			}
			p++
			continue
		}
		if op == 0x2E && p+2 <= len(buf) {
			lDead = true
			if hDead && lDead {
				return true
			}
			p += 2
			continue
		}
		if op == 0xDD && p+3 <= len(buf) && (buf[p+1] == 0x66 || buf[p+1] == 0x6E) {
			if buf[p+1] == 0x66 {
				hDead = true
			} else {
				lDead = true
			}
			if hDead && lDead {
				return true
			}
			p += 3
			continue
		}
		if op == 0xC9 || op == 0xD7 || op == 0xDF {
			return enclosingFuncNoRetHL(p, labels, noRetHLFuncs)
		}
		if op == 0xC0 || op == 0xC8 || op == 0xD0 || op == 0xD8 {
			// Conditional RET: if enclosing func does not return HL, taken arm kills HL; check fallthrough.
			if !enclosingFuncNoRetHL(p, labels, noRetHLFuncs) {
				return false
			}
			p++
			continue
		}
		if (op == 0xC3 || op == 0x18) && jumps < 2 {
			followed := false
			for _, f := range fixups {
				if f.offset == uint32(p+1) {
					if tgt, ok := labels[f.label]; ok {
						p = int(tgt)
						jumps++
						followed = true
					}
					break
				}
			}
			if followed {
				continue
			}
			if op == 0xC3 && p+3 <= len(buf) {
				if r, ok := relocAt(uint32(p + 1)); ok {
					switch r.Target {
					case "__z80_ym_write0", "__z80_ym_write1", "__z80_ym_write_d":
						return true
					}
					if depth < 2 {
						if tgt, okT := labels[r.Target]; okT {
							return isHLDeadAtDepth(buf, int(tgt), labels, fixups, relocAt, noRetHLFuncs, hotRST, depth+1)
						}
					}
				}
			}
			return false
		}
		if op == 0xE7 || op == 0xEF || op == 0xF7 {
			slot := int((op - 0xE7) / 8)
			target := hotRST[slot]
			switch target {
			case "__z80_ym_write0", "__z80_ym_write1", "__z80_ym_write_d":
				return true
			}
			if target != "" && depth < 2 {
				if tgt, okT := labels[target]; okT {
					return isHLDeadAtDepth(buf, int(tgt), labels, fixups, relocAt, noRetHLFuncs, hotRST, depth+1)
				}
			}
			return false
		}
		if op == 0xCD && p+3 <= len(buf) {
			if r, ok := relocAt(uint32(p + 1)); ok {
				switch r.Target {
				case "__z80_ym_write0", "__z80_ym_write1", "__z80_ym_write_d":
					return true
				case "__z80_enter":
					// Frame setup prologue preserves HL (only touches IX/SP/stack), skip it.
					p += 3
					continue
				}
				if depth < 2 {
					if tgt, okT := labels[r.Target]; okT {
						return isHLDeadAtDepth(buf, int(tgt), labels, fixups, relocAt, noRetHLFuncs, hotRST, depth+1)
					}
				}
			}
			return false
		}
		if depth < 2 && (op == 0x10 || op == 0x20 || op == 0x28 || op == 0x30 || op == 0x38 || op == 0xC2 || op == 0xCA || op == 0xD2 || op == 0xDA) {
			brLen := 2
			if op >= 0xC0 {
				brLen = 3
			}
			for _, f := range fixups {
				if f.offset == uint32(p+1) {
					if tgt, ok := labels[f.label]; ok {
						return isHLDeadAtDepth(buf, p+brLen, labels, fixups, relocAt, noRetHLFuncs, hotRST, depth+1) &&
							isHLDeadAtDepth(buf, int(tgt), labels, fixups, relocAt, noRetHLFuncs, hotRST, depth+1)
					}
					break
				}
			}
			return false
		}
		if !instrIndependentOfHL(buf, p) {
			return false
		}
		p += z80InstrLen(buf, p)
	}
	return false
}

// instrIndependentOfHL reports whether the instruction at p neither reads nor writes H, L, or (HL)
// and does not transfer control.
func instrIndependentOfHL(buf []byte, p int) bool {
	if p >= len(buf) {
		return false
	}
	op := buf[p]
	switch op {
	case 0x00, // NOP
		0x02, 0x0A, 0x12, 0x1A, // LD (BC/DE),A / LD A,(BC/DE)
		0x03, 0x0B, 0x13, 0x1B, // INC/DEC BC/DE
		0x04, 0x05, 0x0C, 0x0D, 0x14, 0x15, 0x1C, 0x1D, 0x3C, 0x3D, // INC/DEC B/C/D/E/A
		0x07, 0x0F, 0x17, 0x1F, 0x2F, 0x37, 0x3F, // A rotates, CPL, SCF, CCF
		0xC1, 0xC5, 0xD1, 0xD5, 0xF1, 0xF5, // POP/PUSH BC/DE/AF
		0xF3, 0xFB: // DI, EI
		return true
	case 0x06, 0x0E, 0x16, 0x1E, 0x3E, // LD B/C/D/E/A, n
		0xC6, 0xCE, 0xD6, 0xDE, 0xE6, 0xEE, 0xF6, 0xFE: // ALU A, n
		return p+2 <= len(buf)
	case 0x01, 0x11, 0x32, 0x3A: // LD BC/DE,nn, LD (nn),A, LD A,(nn)
		return p+3 <= len(buf)
	case 0xCB:
		if p+2 > len(buf) {
			return false
		}
		r := buf[p+1] & 7
		return r != 4 && r != 5 && r != 6
	case 0xDD:
		if p+2 > len(buf) {
			return false
		}
		op2 := buf[p+1]
		switch {
		case op2 == 0xE5 || op2 == 0xE1 || op2 == 0x39 || op2 == 0xF9: // PUSH IX, POP IX, ADD IX, SP, LD SP, IX
			return true
		case op2 == 0x21: // LD IX, nn
			return p+4 <= len(buf)
		case op2 == 0x36 || op2 == 0xCB:
			return p+4 <= len(buf)
		case op2 == 0x34 || op2 == 0x35:
			return p+3 <= len(buf)
		case op2 == 0x70 || op2 == 0x71 || op2 == 0x72 || op2 == 0x73 || op2 == 0x77: // LD (IX+d), B/C/D/E/A
			return p+3 <= len(buf)
		case op2 == 0x46 || op2 == 0x4E || op2 == 0x56 || op2 == 0x5E || op2 == 0x7E: // LD B/C/D/E/A, (IX+d)
			return p+3 <= len(buf)
		case (op2 & 0xC7) == 0x86: // ALU (IX+d)
			return p+3 <= len(buf)
		}
		return false
	case 0xED:
		if p+2 > len(buf) {
			return false
		}
		switch buf[p+1] {
		case 0x44: // NEG
			return true
		case 0x43, 0x4B, 0x53, 0x5B: // LD (nn),BC/DE, LD BC/DE,(nn)
			return p+4 <= len(buf)
		}
		return false
	}
	if op >= 0x40 && op <= 0x7F {
		if op == 0x76 {
			return false
		}
		dst, src := (op>>3)&7, op&7
		return dst != 4 && dst != 5 && dst != 6 && src != 4 && src != 5 && src != 6
	}
	if op >= 0x80 && op <= 0xBF {
		src := op & 7
		return src != 4 && src != 5 && src != 6
	}
	return false
}
var bcSafeRuntimeHelpers = map[string]bool{
	"__z80_trap": true, "__z80_enter": true, "__z80_switch8": true, "__z80_set_bank": true,
	"__z80_ym_write0": true, "__z80_ym_write1": true, "__z80_ym_write_d": true, "__z80_ym_write_t": true,
	"__z80_ym_op_run": true, "__z80_ym_fill": true, "__z80_bchk16": true,
}

func isBCSafeCallTarget(name string) bool {
	if len(name) >= 6 && name[:6] == "__z80_" {
		return bcSafeRuntimeHelpers[name]
	}
	return true // compiled Go functions preserve BC (callee-saved ABI)
}

// dropUnusedBCSaves removes the callee-saved `PUSH BC` prologue and matching `POP BC` / `RST 18h`
// epilogues of compiled functions whose bodies no longer touch B or C after peephole rewriting
// (saves 1-2 B and 21 T per call).
func dropUnusedBCSaves(buf []byte, labels map[string]uint32, fixups []localFixup, rels []Reloc, spans []dataSpan, hotRST [3]string) ([]byte, map[string]uint32, []localFixup, []Reloc, []dataSpan) {
	type fnRegion struct {
		name       string
		start, end int
	}
	var starts []fnRegion
	for name, off := range labels {
		if len(name) == 0 || name[0] == '.' {
			continue
		}
		starts = append(starts, fnRegion{name: name, start: int(off)})
	}
	sort.Slice(starts, func(i, j int) bool {
		if starts[i].start != starts[j].start {
			return starts[i].start < starts[j].start
		}
		return starts[i].name < starts[j].name
	})
	var regions []fnRegion
	for k := 0; k < len(starts); k++ {
		end := len(buf)
		for m := k + 1; m < len(starts); m++ {
			if starts[m].start > starts[k].start {
				end = starts[m].start
				break
			}
		}
		if k > 0 && starts[k-1].start == starts[k].start {
			continue
		}
		regions = append(regions, fnRegion{name: starts[k].name, start: starts[k].start, end: end})
	}
	dataSpanEnd := func(pos int) (int, bool) {
		for _, ds := range spans {
			if uint32(pos) >= ds.start && uint32(pos) < ds.end {
				return int(ds.end), true
			}
		}
		return 0, false
	}
	relAt := make(map[uint32]Reloc, len(rels))
	for _, r := range rels {
		relAt[r.Offset] = r
	}
	fixAt := make(map[uint32]bool, len(fixups))
	for _, f := range fixups {
		fixAt[f.offset] = true
	}
	rstTarget := func(op byte) string {
		switch op {
		case 0xE7:
			return hotRST[0]
		case 0xEF:
			return hotRST[1]
		case 0xF7:
			return hotRST[2]
		}
		return ""
	}

	var delPositions []int
	for _, rg := range regions {
		if rg.start >= len(buf) || buf[rg.start] != 0xC5 || len(rg.name) >= 6 && rg.name[:6] == "__z80_" {
			continue
		}
		ok := true
		local := []int{rg.start}
		for p := rg.start + 1; p < rg.end && ok; {
			if end, inData := dataSpanEnd(p); inData {
				p = end
				continue
			}
			op := buf[p]
			ln := z80InstrLen(buf, p)
			switch {
			case op == 0xC1:
				isRet := p+1 < rg.end && buf[p+1] == 0xC9
				isTailJP := false
				if p+4 <= rg.end && buf[p+1] == 0xC3 {
					if r, has := relAt[uint32(p+2)]; has && isBCSafeCallTarget(r.Target) {
						isTailJP = true
					}
				}
				if isRet || isTailJP {
					local = append(local, p)
				} else {
					ok = false
				}
			case op == 0xDF:
				ok = false // RST 18h frame epilogue: RST 10h slot is occupied by the inline __z80_enter body
			case op == 0xC5:
				ok = false
			case op == 0xE7 || op == 0xEF || op == 0xF7:
				if t := rstTarget(op); t == "" || !isBCSafeCallTarget(t) {
					ok = false
				}
			case op == 0xCD || op == 0xC3 || (op&0xC7) == 0xC4 || (op&0xC7) == 0xC2:
				if r, has := relAt[uint32(p+1)]; has {
					if !isBCSafeCallTarget(r.Target) {
						ok = false
					}
				} else if !fixAt[uint32(p+1)] {
					ok = false
				}
			case op == 0xE9:
				ok = false
			case op == 0xDD || op == 0xFD:
				if z80TouchesBC(buf, p) {
					ok = false
				}
				// Reject positive IX displacements (stack args / hidden ret ptr sit above saved BC).
				if ln >= 3 && op == 0xDD {
					if ddOpHasDisp(buf[p+1]) && int8(buf[p+2]) >= 0 {
						ok = false
					}
				}
			default:
				if z80TouchesBC(buf, p) {
					ok = false
				}
			}
			p += ln
		}
		if ok {
			delPositions = append(delPositions, local...)
		}
	}
	if len(delPositions) == 0 {
		return buf, labels, fixups, rels, spans
	}
	delAt := make(map[int]bool, len(delPositions))
	for _, pos := range delPositions {
		delAt[pos] = true
	}
	newOff := make([]uint32, len(buf)+1)
	out := make([]byte, 0, len(buf))
	for k := 0; k < len(buf); k++ {
		newOff[k] = uint32(len(out))
		if delAt[k] {
			continue
		}
		out = append(out, buf[k])
	}
	newOff[len(buf)] = uint32(len(out))
	for k, v := range labels {
		labels[k] = newOff[v]
	}
	for j := range fixups {
		fixups[j].offset = newOff[fixups[j].offset]
	}
	for j := range rels {
		rels[j].Offset = newOff[rels[j].Offset]
	}
	for j := range spans {
		spans[j].start = newOff[spans[j].start]
		spans[j].end = newOff[spans[j].end]
	}
	return out, labels, fixups, rels, spans
}

func overwritesAWithoutHL(buf []byte, next int) bool {
	if next >= len(buf) {
		return false
	}
	b := buf[next]
	switch b {
	case 0x3A, 0x3E, 0xAF, 0x78, 0x79, 0x7A, 0x7B: // LD A,(nn), LD A,n, XOR A, LD A,B/C/D/E (never reads HL)
		return true
	case 0xDD:
		return next+1 < len(buf) && buf[next+1] == 0x7E // LD A,(IX+d)
	}
	return false
}

func overwritesAOrJumpsToOverwriteA(buf []byte, next int, labels map[string]uint32, fixups []localFixup) bool {
	if overwritesAWithoutHL(buf, next) {
		return true
	}
	if next >= len(buf) {
		return false
	}
	if buf[next] == 0xC3 || buf[next] == 0x18 {
		for _, f := range fixups {
			if f.offset == uint32(next+1) {
				if tgt, ok := labels[f.label]; ok {
					return overwritesAWithoutHL(buf, int(tgt))
				}
				break
			}
		}
	}
	return false
}

// isADeadSkip returns true if register A is overwritten before being read, skipping up to 4
// non-A-reading setup/counter/HL instructions (e.g. INC/DEC B/C/HL, LD rr,nn, LD (nn),HL).
func isADeadSkip(buf []byte, next int, labels map[string]uint32, fixups []localFixup) bool {
	p := next
	for step := 0; step < 5 && p < len(buf); step++ {
		if overwritesAOrJumpsToOverwriteA(buf, p, labels, fixups) {
			return true
		}
		op := buf[p]
		switch op {
		case 0x03, 0x0B, 0x13, 0x1B, 0x23, 0x2B, // INC/DEC BC/DE/HL
			0x04, 0x05, 0x0C, 0x0D, 0x14, 0x15, 0x1C, 0x1D, // INC/DEC B/C/D/E
			0x34, 0x35, // INC/DEC (HL)
			0x09, 0x19, 0x29, 0xEB: // ADD HL, rr / EX DE, HL
			p++
		case 0x06, 0x0E, 0x16, 0x1E, 0x26, 0x2E, 0x36: // LD B/C/D/E/H/L/(HL), n
			p += 2
		case 0x01, 0x11, 0x21, 0x22, 0x2A: // LD BC/DE/HL, nn or LD (nn)/HL,(nn)
			p += 3
		case 0xCB:
			if p+2 <= len(buf) && (buf[p+1]&7) != 7 { // non-A CB shift/bit/set/res
				p += 2
				continue
			}
			return false
		case 0xDD:
			if p+3 <= len(buf) {
				op2 := buf[p+1]
				if op2 == 0x70 || op2 == 0x71 || op2 == 0x72 || op2 == 0x73 || op2 == 0x74 || op2 == 0x75 ||
					op2 == 0x46 || op2 == 0x4E || op2 == 0x56 || op2 == 0x5E || op2 == 0x66 || op2 == 0x6E ||
					op2 == 0x34 || op2 == 0x35 {
					p += 3
					continue
				}
				if op2 == 0x36 && p+4 <= len(buf) {
					p += 4
					continue
				}
			}
			return false
		default:
			if op >= 0x40 && op <= 0x75 && (op&7) != 7 { // non-A LD r, r'
				p++
				continue
			}
			return false
		}
	}
	return false
}

// hlReusePass eliminates redundant `LD HL, sym/imm`, rewrites adjacent `LD HL, sym±1` to
// `INC/DEC HL`, and folds `LD A,(sym)` / `LD (sym),A` to `LD A,(HL)` / `LD (HL),A` when HL
// already holds that exact symbol address. Runs after peepholeOptimize so earlier patterns
// (e.g. 16-bit constant/copy stores) never clobber an HL dependency introduced here.
func hlReusePass(buf []byte, labels map[string]uint32, fixups []localFixup, rels []Reloc, spans []dataSpan) ([]byte, map[string]uint32, []localFixup, []Reloc, []dataSpan) {
	dataSpanEnd := func(pos uint32) (uint32, bool) {
		for _, ds := range spans {
			if pos >= ds.start && pos < ds.end {
				return ds.end, true
			}
		}
		return 0, false
	}
	rebuildProtected := func(n int) []bool {
		prot := make([]bool, n+1)
		referenced := make(map[string]bool, len(fixups)+len(rels))
		for _, f := range fixups {
			referenced[f.label] = true
		}
		for _, r := range rels {
			referenced[r.Target] = true
		}
		for name, off := range labels {
			if int(off) <= n && (len(name) == 0 || name[0] != '.' || referenced[name]) {
				prot[off] = true
			}
		}
		for _, ds := range spans {
			if int(ds.start) <= n {
				prot[ds.start] = true
			}
		}
		return prot
	}
	relocIdxAt := func(off uint32) int {
		for ri := range rels {
			if rels[ri].Offset == off {
				return ri
			}
		}
		return -1
	}
	deleteSpan := func(pos, count int) {
		buf = append(buf[:pos], buf[pos+count:]...)
		p32 := uint32(pos)
		c32 := uint32(count)
		for k, v := range labels {
			if v > p32 {
				labels[k] = v - c32
			}
		}
		keptFix := fixups[:0]
		for _, f := range fixups {
			if f.offset >= p32 && f.offset < p32+c32 {
				continue
			}
			if f.offset >= p32+c32 {
				f.offset -= c32
			}
			keptFix = append(keptFix, f)
		}
		fixups = keptFix
		keptRel := rels[:0]
		for _, r := range rels {
			if r.Offset >= p32 && r.Offset < p32+c32 {
				continue
			}
			if r.Offset >= p32+c32 {
				r.Offset -= c32
			}
			keptRel = append(keptRel, r)
		}
		rels = keptRel
		for j := range spans {
			if spans[j].start > p32 {
				spans[j].start -= c32
			}
			if spans[j].end > p32 {
				spans[j].end -= c32
			}
		}
	}

	for pass := 0; pass < 4; pass++ {
		changed := false
		prot := rebuildProtected(len(buf))
		for i := 0; i < len(buf); {
			if end, inData := dataSpanEnd(uint32(i)); inData {
				i = int(end)
				continue
			}
			if buf[i] == 0x21 && i+3 <= len(buf) {
				ri1 := relocIdxAt(uint32(i + 1))
				if ri1 >= 0 {
					baseTgt := rels[ri1].Target
					curAdd := rels[ri1].Addend
					j := i + 3
					did := false
					for steps := 0; steps < 10 && j < len(buf); steps++ {
						if prot[j] {
							break
						}
						if _, inData := dataSpanEnd(uint32(j)); inData {
							break
						}
						if buf[j] == 0x23 {
							curAdd++
							j++
							continue
						}
						if buf[j] == 0x2B {
							curAdd--
							j++
							continue
						}
						if buf[j] == 0x21 && j+3 <= len(buf) {
							ri2 := relocIdxAt(uint32(j + 1))
							if ri2 >= 0 && rels[ri2].Target == baseTgt {
								diff := rels[ri2].Addend - curAdd
								if diff == 0 {
									deleteSpan(j, 3)
									did = true
									break
								}
								if diff == 1 {
									buf[j] = 0x23 // INC HL
									deleteSpan(j+1, 2)
									did = true
									break
								}
								if diff == -1 {
									buf[j] = 0x2B // DEC HL
									deleteSpan(j+1, 2)
									did = true
									break
								}
							}
							break
						}
						if (buf[j] == 0x3A || buf[j] == 0x32) && j+3 <= len(buf) {
							ri2 := relocIdxAt(uint32(j + 1))
							if ri2 >= 0 && rels[ri2].Target == baseTgt && rels[ri2].Addend == curAdd {
								if buf[j] == 0x3A {
									buf[j] = 0x7E // LD A, (HL)
								} else {
									buf[j] = 0x77 // LD (HL), A
								}
								deleteSpan(j+1, 2)
								did = true
								break
							}
						}
						if !instrPreservesHL(buf, j) {
							break
						}
						j += z80InstrLen(buf, j)
					}
					if did {
						prot = rebuildProtected(len(buf))
						changed = true
						continue
					}
				} else {
					imm := binary.LittleEndian.Uint16(buf[i+1 : i+3])
					j := i + 3
					did := false
					for steps := 0; steps < 10 && j < len(buf); steps++ {
						if prot[j] {
							break
						}
						if _, inData := dataSpanEnd(uint32(j)); inData {
							break
						}
						if buf[j] == 0x21 && j+3 <= len(buf) && relocIdxAt(uint32(j+1)) < 0 &&
							binary.LittleEndian.Uint16(buf[j+1:j+3]) == imm {
							deleteSpan(j, 3)
							did = true
							break
						}
						if !instrPreservesHL(buf, j) {
							break
						}
						j += z80InstrLen(buf, j)
					}
					if did {
						prot = rebuildProtected(len(buf))
						changed = true
						continue
					}
				}
			}
			i += z80InstrLen(buf, i)
		}
		if !changed {
			break
		}
	}
	return buf, labels, fixups, rels, spans
}

func isFlagSafeAfterZeroA(buf []byte, next int) bool {
	if next >= len(buf) {
		return false
	}
	switch buf[next] {
	case 0x32, 0x77, 0x67, 0x6F, 0x57, 0x5F, 0x47, 0x4F, 0xC3, 0x18, 0xCD, 0xC9, 0xD7, 0xDF, 0xE7, 0xEF, 0xF7:
		return true
	case 0xDD:
		return next+1 < len(buf) && buf[next+1] == 0x77 // LD (IX+d), A
	}
	return false
}

// promoteHotCallsToRST rewrites calls to the top 3 most frequently called internal
// SecCode functions (called >= 3 times) from 3-byte `CALL nn` into 1-byte `RST 20h/28h/30h`.
func promoteHotCallsToRST(buf []byte, labels map[string]uint32, fixups []localFixup, rels []Reloc, spans []dataSpan) ([]byte, map[string]uint32, []localFixup, []Reloc, []dataSpan, [3]string) {
	var hot [3]string
	dataSpanEnd := func(pos uint32) (uint32, bool) {
		for _, ds := range spans {
			if pos >= ds.start && pos < ds.end {
				return ds.end, true
			}
		}
		return 0, false
	}
	prot := make([]bool, len(buf)+1)
	referenced := make(map[string]bool, len(fixups)+len(rels))
	for _, f := range fixups {
		referenced[f.label] = true
	}
	for _, r := range rels {
		referenced[r.Target] = true
	}
	for name, off := range labels {
		if int(off) <= len(buf) && (len(name) == 0 || name[0] != '.' || referenced[name]) {
			prot[off] = true
		}
	}

	relIdxAt := make(map[uint32]int, len(rels))
	for ri, r := range rels {
		if r.Section == SecCode && r.Kind == RelocAbs16 && r.Addend == 0 {
			relIdxAt[r.Offset] = ri
		}
	}

	counts := make(map[string]int)
	for i := 0; i < len(buf); {
		if end, inData := dataSpanEnd(uint32(i)); inData {
			i = int(end)
			continue
		}
		ln := z80InstrLen(buf, i)
		if buf[i] == 0xCD && i+3 <= len(buf) && !prot[i+1] && !prot[i+2] {
			if ri, ok := relIdxAt[uint32(i+1)]; ok {
				tgt := rels[ri].Target
				if _, isCodeSym := labels[tgt]; isCodeSym && tgt != "__z80_trap" {
					counts[tgt]++
				}
			}
		}
		i += ln
	}

	type cand struct {
		name  string
		count int
	}
	var cands []cand
	for name, c := range counts {
		if c >= 3 {
			cands = append(cands, cand{name, c})
		}
	}
	if len(cands) == 0 {
		return buf, labels, fixups, rels, spans, hot
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].count != cands[j].count {
			return cands[i].count > cands[j].count
		}
		return cands[i].name < cands[j].name
	})

	rstOpcodes := [3]byte{0xE7, 0xEF, 0xF7} // RST 20h, RST 28h, RST 30h
	promoOp := make(map[string]byte, 3)
	for k := 0; k < len(cands) && k < 3; k++ {
		hot[k] = cands[k].name
		promoOp[cands[k].name] = rstOpcodes[k]
	}

	newOff := make([]uint32, len(buf)+1)
	out := make([]byte, 0, len(buf))
	removedRel := make([]bool, len(rels))
	for i := 0; i < len(buf); {
		if end, inData := dataSpanEnd(uint32(i)); inData {
			for k := i; k < int(end) && k < len(buf); k++ {
				newOff[k] = uint32(len(out))
				out = append(out, buf[k])
			}
			i = int(end)
			continue
		}
		ln := z80InstrLen(buf, i)
		if buf[i] == 0xCD && i+3 <= len(buf) && !prot[i+1] && !prot[i+2] {
			if ri, ok := relIdxAt[uint32(i+1)]; ok {
				if op, promoted := promoOp[rels[ri].Target]; promoted {
					newOff[i] = uint32(len(out))
					out = append(out, op)
					newOff[i+1] = uint32(len(out))
					newOff[i+2] = uint32(len(out))
					removedRel[ri] = true
					i += 3
					continue
				}
			}
		}
		for k := 0; k < ln && i+k < len(buf); k++ {
			newOff[i+k] = uint32(len(out))
			out = append(out, buf[i+k])
		}
		i += ln
	}
	newOff[len(buf)] = uint32(len(out))

	for k, v := range labels {
		labels[k] = newOff[v]
	}
	for j := range fixups {
		fixups[j].offset = newOff[fixups[j].offset]
	}
	keptRel := rels[:0]
	for ri, r := range rels {
		if removedRel[ri] {
			continue
		}
		r.Offset = newOff[r.Offset]
		keptRel = append(keptRel, r)
	}
	for j := range spans {
		spans[j].start = newOff[spans[j].start]
		spans[j].end = newOff[spans[j].end]
	}
	return out, labels, fixups, keptRel, spans, hot
}

func z80InstrLen(buf []byte, pc int) int {
	if pc >= len(buf) {
		return 1
	}
	op := buf[pc]
	switch op {
	case 0xDD, 0xFD:
		if pc+1 >= len(buf) {
			return 1
		}
		op2 := buf[pc+1]
		switch op2 {
		case 0xCB:
			return 4
		case 0x21, 0x22, 0x2A:
			return 4
		case 0x36:
			return 4
		case 0x09, 0x19, 0x23, 0x29, 0x2B, 0x39, 0xE1, 0xE3, 0xE5, 0xE9, 0xF9:
			return 2
		default:
			// IX/IY indexed (d) instructions: 3 bytes (prefix + op + disp8)
			return 3
		}
	case 0xCB:
		return 2
	case 0xED:
		if pc+1 >= len(buf) {
			return 1
		}
		op2 := buf[pc+1]
		if (op2 & 0xC7) == 0x43 { // LD (nn),rr / LD rr,(nn)
			return 4
		}
		return 2
	}
	// Unprefixed opcodes.
	x, y, z := op>>6, (op>>3)&7, op&7
	p, q := y>>1, y&1
	switch x {
	case 0:
		switch z {
		case 0:
			if y >= 2 {
				return 2 // DJNZ, JR, JR cc
			}
			return 1
		case 1:
			if q == 0 {
				return 3 // LD rr, nn
			}
			return 1
		case 2:
			if p >= 2 {
				return 3 // LD (nn),HL/A, LD HL/A,(nn)
			}
			return 1
		case 6:
			return 2 // LD r, n
		default:
			return 1
		}
	case 1, 2:
		return 1
	default: // x == 3
		switch z {
		case 2, 4:
			return 3 // JP cc, CALL cc
		case 3:
			if y == 0 {
				return 3 // JP nn
			}
			if y == 2 || y == 3 {
				return 2 // OUT (n),A / IN A,(n)
			}
			return 1
		case 5:
			if q == 1 && p == 0 {
				return 3 // CALL nn
			}
			return 1
		case 6:
			return 2 // ALU A, n
		default:
			return 1
		}
	}
}
