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
	"sort"

	"github.com/danicat/chibiten/internal/ir"
)

type locKind uint8

const (
	locNone locKind = iota
	locReg
	locSpill
)

// valLoc describes where an SSA value lives: a hardware register or a 4-byte
// aligned frame-pointer-relative spill slot.
type valLoc struct {
	kind     locKind
	reg      Reg
	spillOff uint32
}

// Allocatable register pools (R0, R1, R2 are reserved as lowering scratch;
// R14 is FP; R15 is SP).
var (
	callerSavedPool = []Reg{R3, R4, R5, R6, R7}
	calleeSavedPool = []Reg{R8, R9, R10, R11, R12, R13}
)

type liveInterval struct {
	valID       int
	start       int
	end         int
	crossesCall bool
	loc         valLoc
}

func opCallsHelper(op ir.OpKind) bool {
	switch op {
	case ir.OpCall, ir.OpCallIndirect, ir.OpDiv, ir.OpMod,
		ir.OpMemCopy, ir.OpMemCopyDyn, ir.OpMemZero:
		return true
	default:
		return false
	}
}

func termValues(t *ir.Terminator) []*ir.Value {
	var out []*ir.Value
	if t.Cond != nil {
		out = append(out, t.Cond)
	}
	if t.Tag != nil {
		out = append(out, t.Tag)
	}
	out = append(out, t.Args...)
	out = append(out, t.ThenArgs...)
	out = append(out, t.ElseArgs...)
	out = append(out, t.DefaultArgs...)
	for _, c := range t.Cases {
		out = append(out, c.Args...)
	}
	out = append(out, t.Results...)
	return out
}

func termSuccs(t *ir.Terminator) []*ir.BasicBlock {
	var out []*ir.BasicBlock
	if t.Target != nil {
		out = append(out, t.Target)
	}
	if t.Then != nil {
		out = append(out, t.Then)
	}
	if t.Else != nil {
		out = append(out, t.Else)
	}
	for _, c := range t.Cases {
		if c.Target != nil {
			out = append(out, c.Target)
		}
	}
	if t.Default != nil {
		out = append(out, t.Default)
	}
	return out
}

func needsLocation(v *ir.Value) bool {
	if v == nil || v.Type == nil {
		return false
	}
	if v.Type.Kind == ir.TypeVoid || v.Type.Kind == ir.TypeTuple {
		return false
	}
	return true
}

// allocateRegs runs CFG liveness analysis and linear-scan register allocation
// over fc.fn, populating fc.locs, fc.usedCalleeRegs, and fc.spillBytes.
func (fc *funcCompiler) allocateRegs() {
	fn := fc.fn
	if len(fn.Blocks) == 0 {
		return
	}

	// Step 1: Assign linear instruction positions and record block ranges.
	type blkRange struct {
		start int
		end   int
	}
	blkIdx := make(map[*ir.BasicBlock]int, len(fn.Blocks))
	ranges := make([]blkRange, len(fn.Blocks))
	var callPositions []int

	pos := 0
	for bi, b := range fn.Blocks {
		blkIdx[b] = bi
		ranges[bi].start = pos
		if len(b.Params) > 0 {
			pos++
		}
		for _, v := range b.Instrs {
			if opCallsHelper(v.Op) {
				callPositions = append(callPositions, pos)
			}
			pos++
		}
		pos++ // terminator
		ranges[bi].end = pos - 1
	}

	// Step 2: Backward dataflow liveness per block (handles loops accurately).
	useSet := make([]map[int]bool, len(fn.Blocks))
	defSet := make([]map[int]bool, len(fn.Blocks))
	liveIn := make([]map[int]bool, len(fn.Blocks))
	liveOut := make([]map[int]bool, len(fn.Blocks))

	for bi, b := range fn.Blocks {
		useSet[bi] = make(map[int]bool)
		defSet[bi] = make(map[int]bool)
		liveIn[bi] = make(map[int]bool)
		liveOut[bi] = make(map[int]bool)

		for _, p := range b.Params {
			if needsLocation(p) {
				defSet[bi][p.ID] = true
			}
		}
		for _, v := range b.Instrs {
			for _, a := range v.Args {
				if needsLocation(a) && !defSet[bi][a.ID] {
					useSet[bi][a.ID] = true
				}
			}
			if needsLocation(v) {
				defSet[bi][v.ID] = true
			}
		}
		for _, a := range termValues(&b.Term) {
			if needsLocation(a) && !defSet[bi][a.ID] {
				useSet[bi][a.ID] = true
			}
		}
	}

	for {
		changed := false
		for bi := len(fn.Blocks) - 1; bi >= 0; bi-- {
			b := fn.Blocks[bi]
			for _, succ := range termSuccs(&b.Term) {
				si, ok := blkIdx[succ]
				if !ok {
					continue
				}
				for id := range liveIn[si] {
					if !liveOut[bi][id] {
						liveOut[bi][id] = true
						changed = true
					}
				}
			}
			for id := range useSet[bi] {
				if !liveIn[bi][id] {
					liveIn[bi][id] = true
					changed = true
				}
			}
			for id := range liveOut[bi] {
				if !defSet[bi][id] && !liveIn[bi][id] {
					liveIn[bi][id] = true
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}

	// Step 3: Build live intervals [start, end] for every SSA value.
	ivMap := make(map[int]*liveInterval)
	touch := func(id, p int) {
		iv, ok := ivMap[id]
		if !ok {
			iv = &liveInterval{valID: id, start: p, end: p}
			ivMap[id] = iv
			return
		}
		if p < iv.start {
			iv.start = p
		}
		if p > iv.end {
			iv.end = p
		}
	}

	pos = 0
	for bi, b := range fn.Blocks {
		for id := range liveIn[bi] {
			touch(id, ranges[bi].start)
		}
		if len(b.Params) > 0 {
			for _, p := range b.Params {
				if needsLocation(p) {
					touch(p.ID, pos)
				}
			}
			pos++
		}
		for _, v := range b.Instrs {
			for _, a := range v.Args {
				if needsLocation(a) {
					touch(a.ID, pos)
				}
			}
			if needsLocation(v) {
				touch(v.ID, pos)
			}
			pos++
		}
		for _, a := range termValues(&b.Term) {
			if needsLocation(a) {
				touch(a.ID, pos)
			}
		}
		pos++
		for id := range liveOut[bi] {
			touch(id, ranges[bi].end)
		}
	}

	// Step 4: Mark intervals that cross any call/helper site.
	intervals := make([]*liveInterval, 0, len(ivMap))
	for _, iv := range ivMap {
		for _, cp := range callPositions {
			if iv.start < cp && cp <= iv.end {
				iv.crossesCall = true
				break
			}
		}
		intervals = append(intervals, iv)
	}
	sort.Slice(intervals, func(i, j int) bool {
		if intervals[i].start != intervals[j].start {
			return intervals[i].start < intervals[j].start
		}
		return intervals[i].valID < intervals[j].valID
	})

	// Step 5: Linear-scan register allocation.
	var active []*liveInterval
	inUse := make(map[Reg]bool)
	usedCallee := make(map[Reg]bool)

	allocSpill := func() valLoc {
		off := fc.localsBytes + fc.spillBytes
		fc.spillBytes += 4
		return valLoc{kind: locSpill, spillOff: off}
	}

	expireOld := func(curStart int) {
		kept := active[:0]
		for _, a := range active {
			if a.end < curStart {
				delete(inUse, a.loc.reg)
			} else {
				kept = append(kept, a)
			}
		}
		active = kept
	}

	pickReg := func(crossesCall bool) (Reg, bool) {
		if !crossesCall {
			for _, r := range callerSavedPool {
				if !inUse[r] {
					return r, true
				}
			}
		}
		for _, r := range calleeSavedPool {
			if !inUse[r] {
				return r, true
			}
		}
		return 0, false
	}

	isCalleeSaved := func(r Reg) bool {
		return r >= FirstCalleeSavedReg && r <= LastCalleeSavedReg
	}

	for _, iv := range intervals {
		expireOld(iv.start)

		if r, ok := pickReg(iv.crossesCall); ok {
			iv.loc = valLoc{kind: locReg, reg: r}
			inUse[r] = true
			if isCalleeSaved(r) {
				usedCallee[r] = true
			}
			active = append(active, iv)
			continue
		}

		// Spill candidate: active interval with the furthest end that has a compatible register.
		bestIdx := -1
		for i, a := range active {
			if iv.crossesCall && !isCalleeSaved(a.loc.reg) {
				continue
			}
			if bestIdx == -1 || a.end > active[bestIdx].end {
				bestIdx = i
			}
		}
		if bestIdx != -1 && active[bestIdx].end > iv.end {
			victim := active[bestIdx]
			r := victim.loc.reg
			victim.loc = allocSpill()
			iv.loc = valLoc{kind: locReg, reg: r}
			active[bestIdx] = iv
		} else {
			iv.loc = allocSpill()
		}
	}

	for _, iv := range intervals {
		fc.locs[iv.valID] = iv.loc
	}

	for _, r := range calleeSavedPool {
		if usedCallee[r] {
			fc.usedCalleeRegs = append(fc.usedCalleeRegs, r)
		}
	}
}
