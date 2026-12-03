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

// ddOpHasDisp reports whether a 0xDD-prefixed opcode carries an IX+d displacement byte.
func ddOpHasDisp(op2 byte) bool {
	switch op2 {
	case 0x09, 0x19, 0x21, 0x22, 0x23, 0x29, 0x2A, 0x2B, 0x39, 0xE1, 0xE3, 0xE5, 0xE9, 0xF9:
		return false
	default:
		return true
	}
}

// isIdxIdiom reports whether buf[i:] starts with `LD L,B|C; LD H,0; LD DE,nn; ADD HL,DE`.
func isIdxIdiom(buf []byte, i int) bool {
	return i+7 <= len(buf) && (buf[i] == 0x68 || buf[i] == 0x69) && buf[i+1] == 0x26 && buf[i+2] == 0x00 &&
		buf[i+3] == 0x11 && buf[i+6] == 0x19
}

// instrPreservesIdxRegs reports whether the instruction at p leaves H, L, D, E and index register r
// (0=B, 1=C) unchanged. Conservative whitelist.
func instrPreservesIdxRegs(buf []byte, p int, r int) bool {
	op := buf[p]
	bad := func(dst int) bool { return dst == 2 || dst == 3 || dst == 4 || dst == 5 || dst == r }
	switch op {
	case 0x07, 0x0F, 0x17, 0x1F, 0x2F, 0x37, 0x3F, 0x3C, 0x3D, 0x34, 0x35, 0x36, 0x32, 0x3A, 0x3E:
		return true
	case 0x04, 0x05, 0x06:
		return r != 0
	case 0x0C, 0x0D, 0x0E:
		return r != 1
	case 0xCB:
		if p+1 >= len(buf) {
			return false
		}
		cb := buf[p+1]
		if cb >= 0x40 && cb <= 0x7F { // BIT
			return true
		}
		reg := int(cb & 7)
		return reg == 6 || reg == 7 || !bad(reg)
	case 0xDD:
		if p+1 >= len(buf) {
			return false
		}
		op2 := buf[p+1]
		switch {
		case op2 == 0x36 || op2 == 0x34 || op2 == 0x35 || op2 == 0xCB:
			return true
		case op2 >= 0x70 && op2 <= 0x77 && op2 != 0x76:
			return true
		case (op2 & 0xC7) == 0x46: // LD r,(IX+d)
			return !bad(int((op2 >> 3) & 7))
		case (op2 & 0xC7) == 0x86: // ALU (IX+d)
			return true
		}
		return false
	}
	x, y := int(op>>6), int((op>>3)&7)
	switch x {
	case 1:
		if op == 0x76 {
			return false
		}
		return y == 6 || y == 7 || !bad(y)
	case 2:
		return true
	case 3:
		return (op & 7) == 6 // ALU n
	}
	return false
}

// instrPreservesHL reports whether the instruction at p strictly leaves H and L unchanged
// (allowing conditional branches whose fallthrough path preserves HL).
func instrPreservesHL(buf []byte, p int) bool {
	if p >= len(buf) {
		return false
	}
	op := buf[p]
	switch op {
	case 0x01, 0x11, 0x22, 0x32, 0x3A: // LD BC/DE,nn, LD (nn),HL/A, LD A,(nn)
		return p+3 <= len(buf)
	case 0x03, 0x0B, 0x13, 0x1B, // INC/DEC BC/DE
		0x04, 0x05, 0x0C, 0x0D, 0x14, 0x15, 0x1C, 0x1D, 0x3C, 0x3D, // INC/DEC B/C/D/E/A
		0x34, 0x35, // INC/DEC (HL)
		0x07, 0x0F, 0x17, 0x1F, 0x2F, 0x37, 0x3F: // rotates, CPL, SCF, CCF
		return true
	case 0x06, 0x0E, 0x16, 0x1E, 0x36, 0x3E: // LD B/C/D/E/(HL)/A, n
		return p+2 <= len(buf)
	case 0x20, 0x28, 0x30, 0x38: // JR cc (preserves HL on fallthrough)
		return p+2 <= len(buf)
	case 0xC2, 0xCA, 0xD2, 0xDA: // JP cc (preserves HL on fallthrough)
		return p+3 <= len(buf)
	case 0xCB:
		if p+2 > len(buf) {
			return false
		}
		cb := buf[p+1]
		if cb >= 0x40 && cb <= 0x7F { // BIT
			return true
		}
		r := cb & 7
		return r != 4 && r != 5 // not H or L
	case 0xDD:
		if p+3 > len(buf) {
			return false
		}
		op2 := buf[p+1]
		switch {
		case op2 == 0x36 || op2 == 0xCB:
			return p+4 <= len(buf)
		case op2 == 0x34 || op2 == 0x35:
			return true
		case op2 >= 0x70 && op2 <= 0x77 && op2 != 0x76: // LD (IX+d), r
			return true
		case (op2 & 0xC7) == 0x46: // LD r, (IX+d)
			dst := (op2 >> 3) & 7
			return dst != 4 && dst != 5
		case (op2 & 0xC7) == 0x86: // ALU (IX+d)
			return true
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
	x, y := op>>6, (op>>3)&7
	switch x {
	case 1:
		return op != 0x76 && y != 4 && y != 5 // LD r,r' where r != H,L
	case 2:
		return true // ALU A, r/(HL)
	case 3:
		return (op&7) == 6 && p+2 <= len(buf) // ALU A, n
	}
	return false
}

// Register-level liveness helpers for the byte-code peephole optimizer.
// Register indices follow Z80 encoding: 0=B, 1=C, 2=D, 3=E.

func reg8Pair(r int) int { return r >> 1 } // 0 = BC, 1 = DE

// instrTouchesReg8 conservatively reports whether the instruction at p reads or writes 8-bit
// register r (B/C/D/E), directly or through its register pair.
func instrTouchesReg8(buf []byte, p int, r int) bool {
	if p >= len(buf) {
		return true
	}
	op := buf[p]
	pair := reg8Pair(r)
	switch op {
	case 0xDD, 0xFD:
		if p+1 >= len(buf) {
			return true
		}
		op2 := buf[p+1]
		if op2 == byte(0x46|(r<<3)) || op2 == byte(0x70|r) {
			return true
		}
		if (pair == 0 && op2 == 0x09) || (pair == 1 && op2 == 0x19) {
			return true
		}
		if op2 == 0xE5 || op2 == 0xE1 || op2 == 0xE9 || op2 == 0xE3 {
			return false
		}
		return false
	case 0xCB:
		if p+1 >= len(buf) {
			return true
		}
		return int(buf[p+1]&7) == r
	case 0xED:
		if p+1 >= len(buf) {
			return true
		}
		switch buf[p+1] {
		case 0x44: // NEG (only touches A)
			return false
		case 0x53, 0x5B: // LD (nn), DE / LD DE, (nn)
			return pair == 1
		case 0x43, 0x4B: // LD (nn), BC / LD BC, (nn)
			return pair == 0
		}
		return true
	case 0xEB:
		return pair == 1
	}
	x, y, z := int(op>>6), int((op>>3)&7), int(op&7)
	switch x {
	case 0:
		switch z {
		case 0:
			return op == 0x10 && r == 0
		case 1, 3:
			return (y >> 1) == pair
		case 2:
			return (y>>1) == pair && pair <= 1 && y < 4
		case 4, 5, 6:
			return y == r
		}
		return false
	case 1:
		if op == 0x76 {
			return false
		}
		return y == r || z == r
	case 2:
		return z == r
	default:
		if pair == 0 {
			return op == 0xC5 || op == 0xC1
		}
		return op == 0xD5 || op == 0xD1
	}
}

// overwritesReg8 reports whether the instruction at p writes register r without reading it first.
func overwritesReg8(buf []byte, p int, r int) bool {
	if p >= len(buf) {
		return false
	}
	op := buf[p]
	pair := reg8Pair(r)
	if op == 0xDD && p+1 < len(buf) && buf[p+1] == byte(0x46|(r<<3)) {
		return true
	}
	if op == 0xED && p+1 < len(buf) && ((pair == 0 && buf[p+1] == 0x4B) || (pair == 1 && buf[p+1] == 0x5B)) {
		return true
	}
	if pair == 0 && (op == 0x01 || op == 0xC1) {
		return true
	}
	if pair == 1 && (op == 0x11 || op == 0xD1) {
		return true
	}
	if op == byte(0x06|(r<<3)) { // LD r,n
		return true
	}
	if op>>6 == 1 && int((op>>3)&7) == r && int(op&7) != r && op != 0x76 { // LD r,r'
		return true
	}
	return false
}

// regBCDeadAt reports whether register r (B/C/D/E) is dead on every path starting at p.
func regBCDeadAt(buf []byte, p int, r int, labels map[string]uint32, fixups []localFixup,
	dataSpanEnd func(uint32) (uint32, bool), relocAt func(uint32) (Reloc, bool)) bool {
	return regDeadAt(buf, p, r, false, labels, fixups, dataSpanEnd, relocAt)
}

func regDeadAt(buf []byte, p int, r int, deDeadAtRet bool, labels map[string]uint32, fixups []localFixup,
	dataSpanEnd func(uint32) (uint32, bool), relocAt func(uint32) (Reloc, bool)) bool {
	visited := make(map[int]bool)
	budget := 64
	isBC := reg8Pair(r) == 0
	deadAtRet := isBC || deDeadAtRet
	fixTarget := func(off int) (int, bool) {
		for _, f := range fixups {
			if f.offset == uint32(off) {
				if t, ok := labels[f.label]; ok {
					return int(t), true
				}
				return 0, false
			}
		}
		return 0, false
	}
	var walk func(p int) bool
	walk = func(p int) bool {
		for {
			if budget <= 0 || p >= len(buf) {
				return false
			}
			budget--
			if visited[p] {
				return true
			}
			visited[p] = true
			if _, in := dataSpanEnd(uint32(p)); in {
				return false
			}
			if overwritesReg8(buf, p, r) {
				return true
			}
			op := buf[p]
			ln := z80InstrLen(buf, p)
			switch {
			case op == 0xC9 || op == 0xD7:
				return deadAtRet
			case op == 0xDF:
				return deadAtRet
			case op == 0xCF:
				// RST 08h __z80_enter preserves all registers.
			case op == 0xE9 || op == 0xE7 || op == 0xEF || op == 0xF7:
				return false
			case op == 0x18 || op == 0xC3:
				if t, ok := fixTarget(p + 1); ok {
					p = t
					continue
				}
				return false
			case op == 0x20 || op == 0x28 || op == 0x30 || op == 0x38 || (op&0xC7) == 0xC2:
				t, ok := fixTarget(p + 1)
				if !ok || !walk(t) {
					return false
				}
			case op == 0x10:
				if r == 0 {
					return false
				}
				t, ok := fixTarget(p + 1)
				if !ok || !walk(t) {
					return false
				}
			case (op & 0xC7) == 0xC0: // RET cc
				if !deadAtRet {
					return false
				}
			case op == 0xCD || (op&0xC7) == 0xC4:
				if !isBC {
					return false
				}
				rel, ok := relocAt(uint32(p + 1))
				if !ok || !isBCSafeCallTarget(rel.Target) || rel.Target == "__z80_switch8" {
					return false
				}
			default:
				if instrTouchesReg8(buf, p, r) {
					return false
				}
			}
			p += ln
		}
	}
	return walk(p)
}

// tryRenameReg8 rewrites `LD from,A` at i and its following straight-line reads of `from`
// to use register `to` instead, when `to` is untouched in the range and both registers are
// dead at the end of the range. Returns true if the rewrite happened (in place, no length change).
func tryRenameReg8(buf []byte, i int, from, to int, prot []bool, labels map[string]uint32, fixups []localFixup,
	dataSpanEnd func(uint32) (uint32, bool), relocAt func(uint32) (Reloc, bool)) bool {
	if i >= len(buf) || buf[i] != byte(0x47|(from<<3)) {
		return false
	}
	var reads []int
	j := i + 1
	for steps := 0; steps < 12 && j < len(buf); steps++ {
		if len(reads) > 0 && regBCDeadAt(buf, j, from, labels, fixups, dataSpanEnd, relocAt) &&
			regBCDeadAt(buf, j, to, labels, fixups, dataSpanEnd, relocAt) {
			buf[i] = byte(0x47 | (to << 3))
			for _, rp := range reads {
				buf[rp] = (buf[rp] &^ 7) | byte(to)
			}
			return true
		}
		if prot[j] || isCtrlTransfer(buf, j) {
			return false
		}
		if _, in := dataSpanEnd(uint32(j)); in {
			return false
		}
		if instrTouchesReg8(buf, j, to) {
			return false
		}
		if instrTouchesReg8(buf, j, from) {
			op := buf[j]
			x, y, z := int(op>>6), int((op>>3)&7), int(op&7)
			okRead := (x == 1 && z == from && y != from && y != to && op != 0x76) || (x == 2 && z == from)
			if !okRead {
				return false
			}
			reads = append(reads, j)
		}
		j += z80InstrLen(buf, j)
	}
	return false
}

// stripInlinedRSTRT removes the 5-byte __z80_ym_write0 / __z80_ym_write1 runtime helper body
// from .text once it has been promoted to an RST vector (where Link inlines the 6-byte body
// directly into the 8-byte RST slot and redirects any remaining symbol refs to that vector).
func stripInlinedRSTRT(buf []byte, labels map[string]uint32, fixups []localFixup, rels []Reloc, spans []dataSpan, hotRST [3]string) ([]byte, map[string]uint32, []localFixup, []Reloc, []dataSpan) {
	for _, tgt := range hotRST {
		if tgt != "__z80_ym_write0" && tgt != "__z80_ym_write1" {
			continue
		}
		off, ok := labels[tgt]
		if !ok || int(off)+5 > len(buf) {
			continue
		}
		// Match `LD HL, 0x4000/0x4002; JR __z80_ym_write_t` (5 B) or `...; JP __z80_ym_write_t` (6 B).
		stubLen := 0
		if buf[off] == 0x21 && buf[off+2] == 0x40 && (buf[off+1] == 0x00 || buf[off+1] == 0x02) {
			if buf[off+3] == 0x18 {
				stubLen = 5
			} else if buf[off+3] == 0xC3 && int(off)+6 <= len(buf) {
				stubLen = 6
			}
		}
		if stubLen == 0 {
			continue
		}
		// Ensure no other label points inside (off, off+stubLen).
		safe := true
		for name, loff := range labels {
			if name != tgt && loff >= off && loff < off+uint32(stubLen) {
				safe = false
				break
			}
		}
		if !safe {
			continue
		}
		c32 := uint32(stubLen)
		buf = append(buf[:off], buf[off+c32:]...)
		delete(labels, tgt)
		for k, v := range labels {
			if v > off {
				labels[k] = v - c32
			}
		}
		keptFix := fixups[:0]
		for _, f := range fixups {
			if f.offset >= off && f.offset < off+c32 {
				continue
			}
			if f.offset >= off+c32 {
				f.offset -= c32
			}
			keptFix = append(keptFix, f)
		}
		fixups = keptFix
		keptRel := rels[:0]
		for _, r := range rels {
			if r.Offset >= off && r.Offset < off+c32 {
				continue
			}
			if r.Offset >= off+c32 {
				r.Offset -= c32
			}
			keptRel = append(keptRel, r)
		}
		rels = keptRel
		for j := range spans {
			if spans[j].start > off {
				spans[j].start -= c32
			}
			if spans[j].end > off {
				spans[j].end -= c32
			}
		}
	}
	return buf, labels, fixups, rels, spans
}

// tailCallThroughPopBC rewrites `CALL target; POP BC; RET` (5 B, 37 T) into
// `POP BC; JP target` (4 B, 20 T, -2 B stack) when `target` is a zero-stack-arg function
// (so the POP BC is guaranteed to be the caller's callee-saved epilogue, not stack-arg cleanup).
func tailCallThroughPopBC(buf []byte, labels map[string]uint32, fixups []localFixup, rels []Reloc, spans []dataSpan, noStackArg map[string]bool) ([]byte, map[string]uint32, []localFixup, []Reloc, []dataSpan) {
	if len(noStackArg) == 0 {
		return buf, labels, fixups, rels, spans
	}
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
	for _, ds := range spans {
		if int(ds.start) <= len(buf) {
			prot[ds.start] = true
		}
	}
	relIdxAt := make(map[uint32]int, len(rels))
	for ri, r := range rels {
		if r.Section == SecCode && r.Kind == RelocAbs16 && r.Addend == 0 {
			relIdxAt[r.Offset] = ri
		}
	}

	delAt := make(map[int]bool)
	shiftRel := make(map[int]uint32)
	for i := 0; i < len(buf); {
		if end, inData := dataSpanEnd(uint32(i)); inData {
			i = int(end)
			continue
		}
		ln := z80InstrLen(buf, i)
		if buf[i] == 0xCD && i+5 <= len(buf) && !prot[i+3] && !prot[i+4] &&
			buf[i+3] == 0xC1 && buf[i+4] == 0xC9 {
			if ri, ok := relIdxAt[uint32(i+1)]; ok && noStackArg[rels[ri].Target] {
				// Rewrite [CD lo hi C1 C9] -> [C1 C3 lo hi] (delete i+4, move reloc i+1 -> i+2).
				lo, hi := buf[i+1], buf[i+2]
				buf[i] = 0xC1   // POP BC
				buf[i+1] = 0xC3 // JP nn
				buf[i+2] = lo
				buf[i+3] = hi
				delAt[i+4] = true
				shiftRel[ri] = uint32(i + 2)
				i += 5
				continue
			}
		}
		i += ln
	}
	if len(delAt) == 0 {
		return buf, labels, fixups, rels, spans
	}
	for ri, newOff := range shiftRel {
		rels[ri].Offset = newOff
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

// promoteIXScratchToDE promotes straight-line, single-store/single-use negative `(IX+d)`
// scratch temporaries (both 1-byte and 2-byte pairs) into free caller-saved D / E / DE
// registers, and deletes write-only dead negative `(IX+d)` stores, inside functions that
// never take local stack addresses (no `PUSH IX` in body).
func promoteIXScratchToDE(buf []byte, labels map[string]uint32, fixups []localFixup, rels []Reloc, spans []dataSpan, ret32Funcs map[string]bool) ([]byte, map[string]uint32, []localFixup, []Reloc, []dataSpan) {
	const (
		ixAccOther = iota
		ixAccStoreR
		ixAccStoreImm
		ixAccLoadR
		ixAccALU
	)
	type ixAccess struct {
		pos  int
		kind int
		reg  int // srcR for store, dstR for load, aluOp for ALU
	}
	type fnRegion struct {
		name       string
		start, end int
	}

	for pass := 0; pass < 4; pass++ {
		dataSpanEnd := func(pos uint32) (uint32, bool) {
			for _, ds := range spans {
				if pos >= ds.start && pos < ds.end {
					return ds.end, true
				}
			}
			return 0, false
		}
		relocAt := func(off uint32) (Reloc, bool) {
			for _, r := range rels {
				if r.Offset == off {
					return r, true
				}
			}
			return Reloc{}, false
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
		for _, ds := range spans {
			if int(ds.start) <= len(buf) {
				prot[ds.start] = true
			}
		}

		var starts []fnRegion
		for name, off := range labels {
			if len(name) == 0 || name[0] == '.' {
				continue
			}
			starts = append(starts, fnRegion{name: name, start: int(off)})
		}
		// Sort deterministically by code offset.
		for a := 1; a < len(starts); a++ {
			for b := a; b > 0 && (starts[b].start < starts[b-1].start || (starts[b].start == starts[b-1].start && starts[b].name < starts[b-1].name)); b-- {
				starts[b], starts[b-1] = starts[b-1], starts[b]
			}
		}
		var regions []fnRegion
		for k := 0; k < len(starts); k++ {
			if k > 0 && starts[k-1].start == starts[k].start {
				continue
			}
			end := len(buf)
			for m := k + 1; m < len(starts); m++ {
				if starts[m].start > starts[k].start {
					end = starts[m].start
					break
				}
			}
			regions = append(regions, fnRegion{name: starts[k].name, start: starts[k].start, end: end})
		}

		type bytePatch struct {
			start, end int
			repl       []byte
		}
		var patches []bytePatch

		for _, rg := range regions {
			if rg.start >= len(buf) || (len(rg.name) >= 6 && rg.name[:6] == "__z80_") {
				continue
			}
			// Scan all DD instructions; reject function if PUSH IX appears (could alias stack slots).
			hasAddrIX := false
			byDisp := make(map[int8][]ixAccess)
			for p := rg.start; p < rg.end; {
				if end, inData := dataSpanEnd(uint32(p)); inData {
					p = int(end)
					continue
				}
				ln := z80InstrLen(buf, p)
				if buf[p] == 0xDD && p+1 < rg.end {
					op2 := buf[p+1]
					if op2 == 0xE5 {
						hasAddrIX = true
						break
					}
					if ddOpHasDisp(op2) && p+2 < rg.end {
						d := int8(buf[p+2])
						acc := ixAccess{pos: p, kind: ixAccOther}
						switch {
						case op2 >= 0x70 && op2 <= 0x77 && op2 != 0x76:
							acc.kind = ixAccStoreR
							acc.reg = int(op2 & 7)
						case op2 == 0x36 && p+3 < rg.end:
							acc.kind = ixAccStoreImm
						case (op2 & 0xC7) == 0x46:
							acc.kind = ixAccLoadR
							acc.reg = int((op2 >> 3) & 7)
						case (op2 & 0xC7) == 0x86:
							acc.kind = ixAccALU
							acc.reg = int((op2 >> 3) & 7)
						}
						byDisp[d] = append(byDisp[d], acc)
					}
				}
				p += ln
			}
			if hasAddrIX || len(byDisp) == 0 {
				continue
			}

			// Collect deterministic sorted negative displacements.
			var disps []int8
			for d := range byDisp {
				if d < 0 {
					disps = append(disps, d)
				}
			}
			for a := 1; a < len(disps); a++ {
				for b := a; b > 0 && disps[b] < disps[b-1]; b-- {
					disps[b], disps[b-1] = disps[b-1], disps[b]
				}
			}

			deDeadAtRet := !ret32Funcs[rg.name]
			didFn := false
			// 0. Delete write-only dead negative `(IX+d)` stores (never read anywhere in function).
			for _, d := range disps {
				accs := byDisp[d]
				if len(accs) == 0 {
					continue
				}
				allStore := true
				for _, acc := range accs {
					if acc.kind != ixAccStoreR && acc.kind != ixAccStoreImm {
						allStore = false
						break
					}
				}
				if allStore {
					for _, acc := range accs {
						ln := 3
						if acc.kind == ixAccStoreImm {
							ln = 4
						}
						patches = append(patches, bytePatch{start: acc.pos, end: acc.pos + ln, repl: nil})
					}
					didFn = true
					break
				}
			}
			if didFn {
				continue
			}
			// 1. Try 2-byte pair promotion first: LD (IX+d1),L; LD (IX+d2),H -> LD D,H; LD E,L.
			for _, d1 := range disps {
				if d1 == -1 {
					continue
				}
				d2 := d1 + 1
				a1, a2 := byDisp[d1], byDisp[d2]
				if len(a1) != 2 || len(a2) != 2 {
					continue
				}
				if a1[0].kind != ixAccStoreR || a1[0].reg != 5 || a2[0].kind != ixAccStoreR || a2[0].reg != 4 ||
					a2[0].pos != a1[0].pos+3 || prot[a2[0].pos] {
					continue
				}
				if a1[1].kind != ixAccLoadR || a2[1].kind != ixAccLoadR || a2[1].pos != a1[1].pos+3 || prot[a2[1].pos] {
					continue
				}
				sPos, uPos := a1[0].pos, a1[1].pos
				if uPos < sPos+6 {
					continue
				}
				toDE := a1[1].reg == 3 && a2[1].reg == 2 // LD E,(IX+d1); LD D,(IX+d2)
				toHL := a1[1].reg == 5 && a2[1].reg == 4 // LD L,(IX+d1); LD H,(IX+d2)
				if !toDE && !toHL {
					continue
				}
				clean := true
				for p := sPos + 6; p < uPos; {
					if prot[p] || isCtrlTransfer(buf, p) || instrTouchesReg8(buf, p, 2) || instrTouchesReg8(buf, p, 3) {
						clean = false
						break
					}
					if _, inData := dataSpanEnd(uint32(p)); inData {
						clean = false
						break
					}
					p += z80InstrLen(buf, p)
				}
				if !clean || prot[uPos] {
					continue
				}
				if toDE {
					patches = append(patches,
						bytePatch{start: sPos, end: sPos + 6, repl: []byte{0x54, 0x5D}}, // LD D,H; LD E,L
						bytePatch{start: uPos, end: uPos + 6, repl: nil},
					)
					didFn = true
					break
				}
				if toHL && regDeadAt(buf, uPos+6, 2, deDeadAtRet, labels, fixups, dataSpanEnd, relocAt) &&
					regDeadAt(buf, uPos+6, 3, deDeadAtRet, labels, fixups, dataSpanEnd, relocAt) {
					patches = append(patches,
						bytePatch{start: sPos, end: sPos + 6, repl: []byte{0x54, 0x5D}}, // LD D,H; LD E,L
						bytePatch{start: uPos, end: uPos + 6, repl: []byte{0xEB}},       // EX DE,HL
					)
					didFn = true
					break
				}
			}
			if didFn {
				continue
			}

			// 2. Try 1-byte scratch promotion: LD (IX+d), r1; ...; LD r2,(IX+d) / ALU (IX+d).
			for _, d := range disps {
				accs := byDisp[d]
				if len(accs) != 2 || accs[0].kind != ixAccStoreR ||
					(accs[1].kind != ixAccLoadR && accs[1].kind != ixAccALU) {
					continue
				}
				sPos, uPos := accs[0].pos, accs[1].pos
				if uPos < sPos+3 || prot[uPos] {
					continue
				}
				for _, to := range []int{2, 3} {
					clean := true
					for p := sPos + 3; p < uPos; {
						if prot[p] || isCtrlTransfer(buf, p) || instrTouchesReg8(buf, p, to) {
							clean = false
							break
						}
						if _, inData := dataSpanEnd(uint32(p)); inData {
							clean = false
							break
						}
						p += z80InstrLen(buf, p)
					}
					if !clean {
						continue
					}
					overwritesTo := accs[1].kind == ixAccLoadR && accs[1].reg == to
					if !overwritesTo && !regDeadAt(buf, uPos+3, to, deDeadAtRet, labels, fixups, dataSpanEnd, relocAt) {
						continue
					}
					var sRepl []byte
					if accs[0].reg != to {
						sRepl = []byte{byte(0x40 | (to << 3) | accs[0].reg)}
					}
					var uRepl []byte
					if accs[1].kind == ixAccLoadR {
						if accs[1].reg != to {
							uRepl = []byte{byte(0x40 | (accs[1].reg << 3) | to)}
						}
					} else {
						uRepl = []byte{byte(0x80 | (accs[1].reg << 3) | to)}
					}
					patches = append(patches,
						bytePatch{start: sPos, end: sPos + 3, repl: sRepl},
						bytePatch{start: uPos, end: uPos + 3, repl: uRepl},
					)
					didFn = true
					break
				}
				if didFn {
					break
				}
			}
		}

		if len(patches) == 0 {
			break
		}
		// Sort patches by start offset (guaranteed non-overlapping across/within functions).
		for a := 1; a < len(patches); a++ {
			for b := a; b > 0 && patches[b].start < patches[b-1].start; b-- {
				patches[b], patches[b-1] = patches[b-1], patches[b]
			}
		}
		newOff := make([]uint32, len(buf)+1)
		out := make([]byte, 0, len(buf))
		pi := 0
		for k := 0; k < len(buf); {
			if pi < len(patches) && k == patches[pi].start {
				pt := patches[pi]
				pi++
				base := uint32(len(out))
				out = append(out, pt.repl...)
				for m := pt.start; m < pt.end; m++ {
					newOff[m] = base
				}
				k = pt.end
				continue
			}
			newOff[k] = uint32(len(out))
			out = append(out, buf[k])
			k++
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
		buf = out
	}
	return buf, labels, fixups, rels, spans
}

// dropUnusedIXFrames strips the `RST 08h; <frame alloc>` prologue and rewrites `RST 18h`
// exits to `POP BC; RET` (or `RET` when BC is also unused) for functions whose last `(IX+d)`
// spill was promoted or deleted by promoteIXScratchToDE. Runs before JP->JR relaxation.
func dropUnusedIXFrames(buf []byte, labels map[string]uint32, fixups []localFixup, rels []Reloc, spans []dataSpan) ([]byte, map[string]uint32, []localFixup, []Reloc, []dataSpan) {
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
	for _, ds := range spans {
		if int(ds.start) <= len(buf) {
			prot[ds.start] = true
		}
	}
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
	for a := 1; a < len(starts); a++ {
		for b := a; b > 0 && (starts[b].start < starts[b-1].start || (starts[b].start == starts[b-1].start && starts[b].name < starts[b-1].name)); b-- {
			starts[b], starts[b-1] = starts[b-1], starts[b]
		}
	}
	var regions []fnRegion
	for k := 0; k < len(starts); k++ {
		if k > 0 && starts[k-1].start == starts[k].start {
			continue
		}
		end := len(buf)
		for m := k + 1; m < len(starts); m++ {
			if starts[m].start > starts[k].start {
				end = starts[m].start
				break
			}
		}
		regions = append(regions, fnRegion{name: starts[k].name, start: starts[k].start, end: end})
	}

	// Refuse any expansion inside regions containing pre-existing relative fixups.
	hasRelFix := func(start, end int) bool {
		for _, f := range fixups {
			if f.relative && int(f.offset) >= start && int(f.offset) < end {
				return true
			}
		}
		return false
	}

	type bytePatch struct {
		start, end int
		repl       []byte
	}
	var patches []bytePatch

	for _, rg := range regions {
		if rg.start+2 > rg.end || (len(rg.name) >= 6 && rg.name[:6] == "__z80_") {
			continue
		}
		if buf[rg.start] != 0xC5 || buf[rg.start+1] != 0xCF || prot[rg.start+1] {
			continue
		}
		// Match optional frame allocation immediately after RST 08h.
		proStart := rg.start + 1
		allocEnd := proStart + 1
		if allocEnd+5 <= rg.end && !prot[allocEnd] && buf[allocEnd] == 0x21 &&
			!prot[allocEnd+3] && buf[allocEnd+3] == 0x39 && !prot[allocEnd+4] && buf[allocEnd+4] == 0xF9 {
			allocEnd += 5
		} else {
			for allocEnd < rg.end && !prot[allocEnd] && (buf[allocEnd] == 0xE5 || buf[allocEnd] == 0x3B) {
				allocEnd++
			}
		}
		allocBytes := allocEnd - proStart
		ok := true
		var rets []int
		for p := allocEnd; p < rg.end; {
			if end, inData := dataSpanEnd(uint32(p)); inData {
				p = int(end)
				continue
			}
			op := buf[p]
			ln := z80InstrLen(buf, p)
			if op == 0xDD || op == 0xCF || op == 0xD7 || op == 0xC9 || op == 0xF9 || op == 0x33 || op == 0x3B || op == 0xE9 {
				ok = false
				break
			}
			if op == 0xDF {
				rets = append(rets, p)
			}
			p += ln
		}
		if !ok || len(rets) == 0 || len(rets) > allocBytes || hasRelFix(rg.start, rg.end) {
			continue
		}
		patches = append(patches, bytePatch{start: proStart, end: allocEnd, repl: nil})
		for _, rpos := range rets {
			patches = append(patches, bytePatch{start: rpos, end: rpos + 1, repl: []byte{0xC1, 0xC9}})
		}
	}
	if len(patches) == 0 {
		return buf, labels, fixups, rels, spans
	}
	for a := 1; a < len(patches); a++ {
		for b := a; b > 0 && patches[b].start < patches[b-1].start; b-- {
			patches[b], patches[b-1] = patches[b-1], patches[b]
		}
	}
	newOff := make([]uint32, len(buf)+1)
	out := make([]byte, 0, len(buf)+len(patches))
	pi := 0
	for k := 0; k < len(buf); {
		if pi < len(patches) && k == patches[pi].start {
			pt := patches[pi]
			pi++
			base := uint32(len(out))
			out = append(out, pt.repl...)
			for m := pt.start; m < pt.end; m++ {
				newOff[m] = base
			}
			k = pt.end
			continue
		}
		newOff[k] = uint32(len(out))
		out = append(out, buf[k])
		k++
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
