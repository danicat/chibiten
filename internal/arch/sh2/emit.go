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
	"encoding/binary"
	"fmt"
)

// Label identifies a symbolic code location inside an Emitter stream.
type Label int

type branchKind uint8

const (
	brNone branchKind = iota
	brBRA
	brBSR
	brBT
	brBF
	brBTS
	brBFS
)

type litKind uint8

const (
	litConst16 litKind = iota
	litConst32
	litSym32
)

type litEntry struct {
	kind    litKind
	val16   uint16
	val32   uint32
	sym     string
	addend  int32
	poolOff uint32 // Final byte offset in .text once placed
}

type itemKind uint8

const (
	itemInstr itemKind = iota
	itemLabel
	itemRawWords
	itemLitPool
)

type emitItem struct {
	kind       itemKind
	op         uint16
	pinned     bool // Cannot be moved into a delay slot (MMIO, barrier, raw)
	brKind     branchKind
	target     Label
	lit        *litEntry // Non-nil for MOV.W/MOV.L @(disp, PC), Rn
	label      Label
	rawWords   []uint16
	poolLits   []*litEntry
	isDelaySlt bool // True if this item is the delay slot of the immediately preceding branch
	offset     uint32
}

// Emitter builds a big-endian SH-2 instruction stream with static branch
// delay-slot scheduling and automatic PC-relative literal pool placement.
type Emitter struct {
	items     []emitItem
	nextLabel Label
	// DelaySlotsFilled counts how many delayed branches had a preceding
	// instruction safely hoisted into their delay slot (for diagnostics/tests).
	DelaySlotsFilled int
	// DelaySlotsNop counts how many delayed branches received a NOP delay slot.
	DelaySlotsNop int
	// LiteralPoolsPlaced counts how many literal pools were flushed during Finalize.
	LiteralPoolsPlaced int
	// TrampolinesInserted counts how many short BRA trampolines were inserted
	// to keep PC-relative literal pools within reach.
	TrampolinesInserted int
}

// NewEmitter creates an empty SH-2 instruction emitter.
func NewEmitter() *Emitter {
	return &Emitter{nextLabel: 1}
}

// NewLabel allocates a fresh unbound Label.
func (e *Emitter) NewLabel() Label {
	l := e.nextLabel
	e.nextLabel++
	return l
}

// Bind binds label l at the current stream position.
func (e *Emitter) Bind(l Label) {
	e.items = append(e.items, emitItem{
		kind:  itemLabel,
		label: l,
	})
}

// Emit appends a single 16-bit SH-2 instruction that may be hoisted into a
// subsequent branch delay slot if dependency checks pass.
func (e *Emitter) Emit(op uint16) {
	e.items = append(e.items, emitItem{
		kind: itemInstr,
		op:   op,
	})
}

// EmitPinned appends a single 16-bit SH-2 instruction that is never reordered
// or hoisted into a delay slot (used for MMIO, barriers, IRQ masks, NOPs).
func (e *Emitter) EmitPinned(op uint16) {
	e.items = append(e.items, emitItem{
		kind:   itemInstr,
		op:     op,
		pinned: true,
	})
}

// EmitRawWords appends raw 16-bit machine words (e.g. OpAsmWords), pinned.
func (e *Emitter) EmitRawWords(words []uint16) {
	if len(words) == 0 {
		return
	}
	cp := make([]uint16, len(words))
	copy(cp, words)
	e.items = append(e.items, emitItem{
		kind:     itemRawWords,
		pinned:   true,
		rawWords: cp,
	})
}

// EmitLoadConst16 emits the shortest legal sequence to load a signed 16-bit
// constant into dst: MOV #imm8 for [-128, 127], or MOV.W @(disp8, PC), dst.
func (e *Emitter) EmitLoadConst16(dst Reg, val int16) {
	if val >= -128 && val <= 127 {
		e.Emit(EncMovImm(int8(val), dst))
		return
	}
	lit := &litEntry{kind: litConst16, val16: uint16(val)}
	e.items = append(e.items, emitItem{
		kind:   itemInstr,
		op:     EncMovWPC(0, dst),
		pinned: true, // PC-relative loads are illegal in delay slots
		lit:    lit,
	})
}

// EmitLoadConst32 emits the shortest legal sequence to load a 32-bit constant
// into dst: MOV #imm8 for [-128, 127], MOV.W @(disp8, PC) for [-32768, 32767],
// or MOV.L @(disp8, PC) otherwise.
func (e *Emitter) EmitLoadConst32(dst Reg, val uint32) {
	s := int32(val)
	if s >= -128 && s <= 127 {
		e.Emit(EncMovImm(int8(s), dst))
		return
	}
	if s >= -32768 && s <= 32767 {
		e.EmitLoadConst16(dst, int16(s))
		return
	}
	lit := &litEntry{kind: litConst32, val32: val}
	e.items = append(e.items, emitItem{
		kind:   itemInstr,
		op:     EncMovLPC(0, dst),
		pinned: true, // PC-relative loads are illegal in delay slots
		lit:    lit,
	})
}

// EmitLoadSym32 emits MOV.L @(disp8, PC), dst backed by a RelocAbs32 entry.
func (e *Emitter) EmitLoadSym32(dst Reg, sym string, addend int32) {
	lit := &litEntry{kind: litSym32, sym: sym, addend: addend}
	e.items = append(e.items, emitItem{
		kind:   itemInstr,
		op:     EncMovLPC(0, dst),
		pinned: true,
		lit:    lit,
	})
}

// canHoistIntoDelaySlot checks whether the immediately preceding item in e.items
// can be safely moved into the delay slot of branchOp.
func (e *Emitter) canHoistIntoDelaySlot(branchOp uint16) bool {
	if len(e.items) == 0 {
		return false
	}
	prev := &e.items[len(e.items)-1]
	if prev.kind != itemInstr || prev.pinned || prev.isDelaySlt || prev.lit != nil {
		return false
	}
	if ValidateDelaySlot(branchOp, prev.op) != nil {
		return false
	}
	brReads, brWrites := InstrRegUsage(branchOp)
	pReads, pWrites := InstrRegUsage(prev.op)

	// Preceding instruction must not write anything the branch reads
	// (e.g., JMP @Rm reads Rm, RTS reads PR, BT/S reads T).
	if pWrites&brReads != 0 {
		return false
	}
	// Preceding instruction must not read or write anything the branch writes
	// (e.g., JSR/BSR writes PR; RTE writes SP & SR).
	if (pReads|pWrites)&brWrites != 0 {
		return false
	}
	// Do not hoist memory writes/reads across RTE or calls (conservative for calls
	// because stack pushes/pops before JSR/BSR are fine only if callee doesn't
	// depend on them before PR is written—actually delay slot executes BEFORE
	// jumping to callee, so memory stores ARE visible to callee! Still, keep
	// stack/memory ops pinned if they touch SP or MEM for RTE).
	if branchOp == EncRTE() && ((pReads|pWrites)&RegMaskMem != 0) {
		return false
	}
	return true
}

func (e *Emitter) emitAutoDelayed(br emitItem) {
	if e.canHoistIntoDelaySlot(br.op) {
		prev := e.items[len(e.items)-1]
		prev.isDelaySlt = true
		e.items[len(e.items)-1] = br
		e.items = append(e.items, prev)
		e.DelaySlotsFilled++
		return
	}
	e.items = append(e.items, br, emitItem{
		kind:       itemInstr,
		op:         EncNop(),
		pinned:     true,
		isDelaySlt: true,
	})
	e.DelaySlotsNop++
}

// EmitBRA emits a delayed BRA target and schedules its delay slot.
func (e *Emitter) EmitBRA(target Label) {
	e.emitAutoDelayed(emitItem{
		kind:   itemInstr,
		op:     EncBRA(0),
		pinned: true,
		brKind: brBRA,
		target: target,
	})
}

// EmitBSR emits a delayed BSR target and schedules its delay slot.
func (e *Emitter) EmitBSR(target Label) {
	e.emitAutoDelayed(emitItem{
		kind:   itemInstr,
		op:     EncBSR(0),
		pinned: true,
		brKind: brBSR,
		target: target,
	})
}

// EmitBT emits a non-delayed BT target (automatically relaxed if out of range).
func (e *Emitter) EmitBT(target Label) {
	e.items = append(e.items, emitItem{
		kind:   itemInstr,
		op:     EncBT(0),
		pinned: true,
		brKind: brBT,
		target: target,
	})
}

// EmitBF emits a non-delayed BF target (automatically relaxed if out of range).
func (e *Emitter) EmitBF(target Label) {
	e.items = append(e.items, emitItem{
		kind:   itemInstr,
		op:     EncBF(0),
		pinned: true,
		brKind: brBF,
		target: target,
	})
}

// EmitBTS emits a delayed BT/S target and schedules its delay slot.
func (e *Emitter) EmitBTS(target Label) {
	e.emitAutoDelayed(emitItem{
		kind:   itemInstr,
		op:     EncBTS(0),
		pinned: true,
		brKind: brBTS,
		target: target,
	})
}

// EmitBFS emits a delayed BF/S target and schedules its delay slot.
func (e *Emitter) EmitBFS(target Label) {
	e.emitAutoDelayed(emitItem{
		kind:   itemInstr,
		op:     EncBFS(0),
		pinned: true,
		brKind: brBFS,
		target: target,
	})
}

// EmitJMP emits a delayed JMP @reg and schedules its delay slot.
func (e *Emitter) EmitJMP(reg Reg) {
	e.emitAutoDelayed(emitItem{
		kind:   itemInstr,
		op:     EncJMP(reg),
		pinned: true,
	})
}

// EmitJSR emits a delayed JSR @reg and schedules its delay slot.
func (e *Emitter) EmitJSR(reg Reg) {
	e.emitAutoDelayed(emitItem{
		kind:   itemInstr,
		op:     EncJSR(reg),
		pinned: true,
	})
}

// EmitRTS emits a delayed RTS and schedules its delay slot.
func (e *Emitter) EmitRTS() {
	e.emitAutoDelayed(emitItem{
		kind:   itemInstr,
		op:     EncRTS(),
		pinned: true,
	})
}

// EmitRTE emits a delayed RTE and schedules its delay slot.
func (e *Emitter) EmitRTE() {
	e.emitAutoDelayed(emitItem{
		kind:   itemInstr,
		op:     EncRTE(),
		pinned: true,
	})
}

// EmitBRAF emits a delayed BRAF reg and schedules its delay slot.
func (e *Emitter) EmitBRAF(reg Reg) {
	e.emitAutoDelayed(emitItem{
		kind:   itemInstr,
		op:     EncBRAF(reg),
		pinned: true,
	})
}

// EmitBSRF emits a delayed BSRF reg and schedules its delay slot.
func (e *Emitter) EmitBSRF(reg Reg) {
	e.emitAutoDelayed(emitItem{
		kind:   itemInstr,
		op:     EncBSRF(reg),
		pinned: true,
	})
}

// EmitDelayed emits an explicit delayed branch instruction paired with slotOp,
// statically rejecting illegal delay-slot instructions.
func (e *Emitter) EmitDelayed(branchOp, slotOp uint16) error {
	if err := ValidateDelaySlot(branchOp, slotOp); err != nil {
		return err
	}
	e.items = append(e.items,
		emitItem{kind: itemInstr, op: branchOp, pinned: true},
		emitItem{kind: itemInstr, op: slotOp, pinned: true, isDelaySlt: true},
	)
	if slotOp == EncNop() {
		e.DelaySlotsNop++
	} else {
		e.DelaySlotsFilled++
	}
	return nil
}

// placeLiteralPools walks the instruction stream and inserts itemLitPool nodes
// after unconditional branches (zero trampoline cost) or via short BRA
// trampolines whenever a pending literal approaches its PC-relative reach limit.
func (e *Emitter) placeLiteralPools(in []emitItem) []emitItem {
	const (
		// Conservative byte budgets from earliest referencing PC to pool end,
		// leaving headroom for 4-byte alignment, BRA+NOP trampoline (4 B), and
		// any conditional branch relaxations (4 B each).
		safeReach16 = 400
		safeReach32 = 880
	)

	type pendingLit struct {
		refPC uint32
		lit   *litEntry
	}

	out := make([]emitItem, 0, len(in)+16)
	var pending []pendingLit
	var pc uint32

	poolByteSize := func(lits []pendingLit) uint32 {
		// Group 32-bit entries first (4-byte aligned), then 16-bit entries.
		var n32, n16 uint32
		for _, p := range lits {
			if p.lit.kind == litConst16 {
				n16++
			} else {
				n32++
			}
		}
		sz := uint32(0)
		if n32 > 0 {
			sz += 2 // worst-case 4-byte alignment pad
			sz += n32 * 4
		}
		sz += n16 * 2
		return sz
	}

	flushPool := func(needTrampoline bool) {
		if len(pending) == 0 {
			return
		}
		// Deduplicate identical literals within this pool by sharing the canonical entry.
		unique := make([]*litEntry, 0, len(pending))
		for _, p := range pending {
			unique = append(unique, p.lit)
		}
		var skipLabel Label
		if needTrampoline {
			skipLabel = e.NewLabel()
			out = append(out,
				emitItem{kind: itemInstr, op: EncBRA(0), pinned: true, brKind: brBRA, target: skipLabel},
				emitItem{kind: itemInstr, op: EncNop(), pinned: true, isDelaySlt: true},
			)
			pc += 4
			e.TrampolinesInserted++
		}
		out = append(out, emitItem{
			kind:     itemLitPool,
			poolLits: unique,
		})
		pc += poolByteSize(pending)
		if needTrampoline {
			out = append(out, emitItem{kind: itemLabel, label: skipLabel})
		}
		e.LiteralPoolsPlaced++
		pending = pending[:0]
	}

	needsFlushBefore := func(nextPC uint32) bool {
		if len(pending) == 0 {
			return false
		}
		estEnd := nextPC + 4 + poolByteSize(pending)
		for _, p := range pending {
			dist := estEnd - p.refPC
			if p.lit.kind == litConst16 && dist >= safeReach16 {
				return true
			}
			if p.lit.kind != litConst16 && dist >= safeReach32 {
				return true
			}
		}
		return false
	}

	for i := 0; i < len(in); i++ {
		it := in[i]

		// Never insert a trampoline between a delayed branch and its delay slot.
		if !it.isDelaySlt && needsFlushBefore(pc) {
			flushPool(true)
		}

		out = append(out, it)

		switch it.kind {
		case itemInstr:
			if it.lit != nil {
				pending = append(pending, pendingLit{refPC: pc, lit: it.lit})
			}
			pc += 2
			// If this instruction is the delay slot of an unconditional branch,
			// we can flush pending literals right here with zero trampoline cost!
			if it.isDelaySlt && len(out) >= 2 && IsUncondBranch(out[len(out)-2].op) && len(pending) > 0 {
				flushPool(false)
			}
		case itemRawWords:
			pc += uint32(len(it.rawWords) * 2)
		case itemLabel:
			// Zero size.
		}
	}

	if len(pending) > 0 {
		flushPool(false)
	}
	return out
}

// Finalize places literal pools, relaxes out-of-range conditional branches,
// computes exact byte offsets, patches all PC-relative displacements, and
// returns the final big-endian machine code, label offsets, and relocations.
func (e *Emitter) Finalize(sec Section) ([]byte, map[Label]uint32, []Reloc, error) {
	items := e.placeLiteralPools(e.items)

	// Iterative branch relaxation loop for conditional branches (BT/BF disp8).
	var labelOff map[Label]uint32
	for pass := 0; pass < 8; pass++ {
		labelOff = assignOffsets(items)
		relaxed, changed, err := e.relaxBranches(items, labelOff)
		if err != nil {
			return nil, nil, nil, err
		}
		items = relaxed
		if !changed {
			break
		}
		if pass == 7 {
			return nil, nil, nil, fmt.Errorf("sh2: branch relaxation failed to converge")
		}
	}

	labelOff = assignOffsets(items)

	// Emit final bytes and collect relocations.
	var buf []byte
	var relocs []Reloc

	emitU16 := func(w uint16) {
		buf = append(buf, byte(w>>8), byte(w))
	}
	emitU32 := func(v uint32) {
		buf = append(buf, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
	}

	for i := range items {
		it := &items[i]
		if uint32(len(buf)) != it.offset {
			return nil, nil, nil, fmt.Errorf("sh2: internal offset mismatch at item %d: got %d, want %d", i, len(buf), it.offset)
		}
		switch it.kind {
		case itemLabel:
			continue
		case itemRawWords:
			for _, w := range it.rawWords {
				emitU16(w)
			}
		case itemLitPool:
			// Place 32-bit entries first (4-byte aligned), then 16-bit entries.
			var lits32, lits16 []*litEntry
			for _, l := range it.poolLits {
				if l.kind == litConst16 {
					lits16 = append(lits16, l)
				} else {
					lits32 = append(lits32, l)
				}
			}
			if len(lits32) > 0 && len(buf)%4 != 0 {
				emitU16(0x0000) // 2-byte alignment pad
			}
			// Deduplicate identical entries inside the pool.
			emitted32 := make(map[string]uint32)
			for _, l := range lits32 {
				key := litKey(l)
				if prevOff, ok := emitted32[key]; ok {
					l.poolOff = prevOff
					continue
				}
				off := uint32(len(buf))
				l.poolOff = off
				emitted32[key] = off
				if l.kind == litSym32 {
					relocs = append(relocs, Reloc{
						Section: sec,
						Offset:  off,
						Target:  l.sym,
						Addend:  l.addend,
						Kind:    RelocAbs32,
					})
					emitU32(0)
				} else {
					emitU32(l.val32)
				}
			}
			emitted16 := make(map[uint16]uint32)
			for _, l := range lits16 {
				if prevOff, ok := emitted16[l.val16]; ok {
					l.poolOff = prevOff
					continue
				}
				off := uint32(len(buf))
				l.poolOff = off
				emitted16[l.val16] = off
				emitU16(l.val16)
			}
		case itemInstr:
			op := it.op
			if it.lit != nil {
				// Patched in second pass below once all poolOffs are written.
				emitU16(op)
				continue
			}
			if it.brKind != brNone {
				tgt, ok := labelOff[it.target]
				if !ok {
					return nil, nil, nil, fmt.Errorf("sh2: unbound branch target label %d", it.target)
				}
				delta := int64(tgt) - int64(it.offset+4)
				if delta%2 != 0 {
					return nil, nil, nil, fmt.Errorf("sh2: odd branch displacement %d", delta)
				}
				steps := delta / 2
				switch it.brKind {
				case brBRA:
					if steps < -2048 || steps > 2047 {
						return nil, nil, nil, fmt.Errorf("sh2: BRA displacement %d bytes out of 12-bit range", delta)
					}
					op = EncBRA(int16(steps))
				case brBSR:
					if steps < -2048 || steps > 2047 {
						return nil, nil, nil, fmt.Errorf("sh2: BSR displacement %d bytes out of 12-bit range", delta)
					}
					op = EncBSR(int16(steps))
				case brBT:
					if steps < -128 || steps > 127 {
						return nil, nil, nil, fmt.Errorf("sh2: BT displacement %d bytes out of 8-bit range", delta)
					}
					op = EncBT(int8(steps))
				case brBF:
					if steps < -128 || steps > 127 {
						return nil, nil, nil, fmt.Errorf("sh2: BF displacement %d bytes out of 8-bit range", delta)
					}
					op = EncBF(int8(steps))
				case brBTS:
					if steps < -128 || steps > 127 {
						return nil, nil, nil, fmt.Errorf("sh2: BT/S displacement %d bytes out of 8-bit range", delta)
					}
					op = EncBTS(int8(steps))
				case brBFS:
					if steps < -128 || steps > 127 {
						return nil, nil, nil, fmt.Errorf("sh2: BF/S displacement %d bytes out of 8-bit range", delta)
					}
					op = EncBFS(int8(steps))
				}
			}
			emitU16(op)
		}
	}

	// Patch all PC-relative literal loads now that every pool entry has its exact poolOff.
	for i := range items {
		it := &items[i]
		if it.kind != itemInstr || it.lit == nil {
			continue
		}
		l := it.lit
		rn := Reg((it.op >> 8) & 0xF)
		if l.kind == litConst16 {
			base := it.offset + 4
			if l.poolOff < base || (l.poolOff-base)%2 != 0 {
				return nil, nil, nil, fmt.Errorf("sh2: invalid MOV.W literal offset 0x%X from PC 0x%X", l.poolOff, it.offset)
			}
			disp := (l.poolOff - base) / 2
			if disp > 255 {
				return nil, nil, nil, fmt.Errorf("sh2: MOV.W literal displacement %d bytes exceeds +510 limit", l.poolOff-base)
			}
			binary.BigEndian.PutUint16(buf[it.offset:it.offset+2], EncMovWPC(uint8(disp), rn))
		} else {
			base := (it.offset &^ 3) + 4
			if l.poolOff < base || (l.poolOff-base)%4 != 0 {
				return nil, nil, nil, fmt.Errorf("sh2: invalid MOV.L literal offset 0x%X from PC 0x%X", l.poolOff, it.offset)
			}
			disp := (l.poolOff - base) / 4
			if disp > 255 {
				return nil, nil, nil, fmt.Errorf("sh2: MOV.L literal displacement %d bytes exceeds +1020 limit", l.poolOff-base)
			}
			binary.BigEndian.PutUint16(buf[it.offset:it.offset+2], EncMovLPC(uint8(disp), rn))
		}
	}

	return buf, labelOff, relocs, nil
}

func litKey(l *litEntry) string {
	if l.kind == litSym32 {
		return fmt.Sprintf("S:%s:%d", l.sym, l.addend)
	}
	return fmt.Sprintf("C:%08x", l.val32)
}

func assignOffsets(items []emitItem) map[Label]uint32 {
	labels := make(map[Label]uint32)
	var off uint32
	for i := range items {
		it := &items[i]
		it.offset = off
		switch it.kind {
		case itemLabel:
			labels[it.label] = off
		case itemInstr:
			off += 2
		case itemRawWords:
			off += uint32(len(it.rawWords) * 2)
		case itemLitPool:
			var lits32, lits16 []*litEntry
			for _, l := range it.poolLits {
				if l.kind == litConst16 {
					lits16 = append(lits16, l)
				} else {
					lits32 = append(lits32, l)
				}
			}
			if len(lits32) > 0 && off%4 != 0 {
				off += 2
			}
			seen32 := make(map[string]bool)
			for _, l := range lits32 {
				k := litKey(l)
				if !seen32[k] {
					seen32[k] = true
					off += 4
				}
			}
			seen16 := make(map[uint16]bool)
			for _, l := range lits16 {
				if !seen16[l.val16] {
					seen16[l.val16] = true
					off += 2
				}
			}
		}
	}
	return labels
}

func (e *Emitter) relaxBranches(items []emitItem, labelOff map[Label]uint32) ([]emitItem, bool, error) {
	changed := false
	out := make([]emitItem, 0, len(items))
	for i := 0; i < len(items); i++ {
		it := items[i]
		if it.kind == itemInstr && (it.brKind == brBT || it.brKind == brBF) {
			tgt, ok := labelOff[it.target]
			if !ok {
				return nil, false, fmt.Errorf("sh2: unbound branch target label %d", it.target)
			}
			steps := (int64(tgt) - int64(it.offset+4)) / 2
			if steps < -128 || steps > 127 {
				skip := e.NewLabel()
				invKind := brBF
				invOp := EncBF(0)
				if it.brKind == brBF {
					invKind = brBT
					invOp = EncBT(0)
				}
				out = append(out,
					emitItem{kind: itemInstr, op: invOp, pinned: true, brKind: invKind, target: skip},
					emitItem{kind: itemInstr, op: EncBRA(0), pinned: true, brKind: brBRA, target: it.target},
					emitItem{kind: itemInstr, op: EncNop(), pinned: true, isDelaySlt: true},
					emitItem{kind: itemLabel, label: skip},
				)
				changed = true
				continue
			}
		}
		out = append(out, it)
	}
	return out, changed, nil
}
