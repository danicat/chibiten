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
	"fmt"
	"math/bits"
	"sort"

	"github.com/danicat/chibiten/internal/ir"
)

func (fc *funcCompiler) identifyFusedAndFolded() {
	useCount := make(map[int]int)
	termUsed := make(map[int]bool)
	nonLoadStoreUse := make(map[int]bool)
	countUse := func(v *ir.Value, inTerm bool, isLoadStorePtr bool) {
		if v == nil {
			return
		}
		useCount[v.ID]++
		if inTerm {
			termUsed[v.ID] = true
			nonLoadStoreUse[v.ID] = true
		} else if !isLoadStorePtr {
			nonLoadStoreUse[v.ID] = true
		}
	}
	for _, b := range fc.fn.Blocks {
		for _, v := range b.Instrs {
			for ai, a := range v.Args {
				isPtr := ai == 0 && (v.Op == ir.OpLoad || v.Op == ir.OpStore)
				countUse(a, false, isPtr)
			}
		}
		for _, a := range termAllValues(&b.Term) {
			countUse(a, true, false)
		}
	}

	constPtrOff := func(val *ir.Value) (int64, bool) {
		switch val.Op {
		case ir.OpFieldPtr:
			return val.AuxInt, true
		case ir.OpPtrAdd:
			if val.Args[1] != nil && val.Args[1].Op == ir.OpConstInt {
				return val.Args[1].AuxInt, true
			}
		case ir.OpIndexPtr:
			if val.AuxInt == 1 && val.Args[1] != nil && val.Args[1].Op == ir.OpConstInt {
				return val.Args[1].AuxInt, true
			}
		}
		return 0, false
	}

	// Track whether any OpLoad/OpStore uses p from a different block than p.Block.
	crossBlockPtr := make(map[int]bool)
	for _, b := range fc.fn.Blocks {
		for _, v := range b.Instrs {
			if (v.Op == ir.OpLoad || v.Op == ir.OpStore) && len(v.Args) > 0 && v.Args[0] != nil {
				if v.Args[0].Block != b {
					crossBlockPtr[v.Args[0].ID] = true
				}
			}
		}
	}

	// Fold address expressions into OpLoad/OpStore EAs (including across blocks,
	// e.g. when LICM hoists OpAddrGlobal/OpFieldPtr into a loop preheader).
	foldedUseDelta := make(map[int]int)
	for _, b := range fc.fn.Blocks {
		for _, v := range b.Instrs {
			if v.Op != ir.OpLoad && v.Op != ir.OpStore {
				continue
			}
			p := v.Args[0]
			if p == nil || nonLoadStoreUse[p.ID] {
				continue
			}
			if _, done := fc.foldedAddrs[p.ID]; done {
				continue
			}
			switch p.Op {
			case ir.OpAddrGlobal:
				fc.foldedAddrs[p.ID] = foldAddr{kind: foldGlobal, sym: p.AuxSymbol}
				fc.locs[p.ID] = valLoc{kind: locNone, size: SizeL}
			case ir.OpAddrLocal:
				slot := int(p.AuxInt)
				if slot >= 0 && slot < len(fc.localOffs) {
					fc.foldedAddrs[p.ID] = foldAddr{kind: foldLocal, slot: slot}
					fc.locs[p.ID] = valLoc{kind: locNone, size: SizeL}
				}
			case ir.OpFieldPtr, ir.OpPtrAdd, ir.OpIndexPtr:
				off, isConstOff := constPtrOff(p)
				base := p.Args[0]
				if base == nil {
					continue
				}
				if !isConstOff {
					if p.Op == ir.OpIndexPtr && p.AuxInt == 1 && useCount[p.ID] == 1 && base.Op != ir.OpConstInt && p.Args[1] != nil {
						fc.foldedAddrs[p.ID] = foldAddr{kind: foldIndex, base: base, index: p.Args[1]}
						fc.locs[p.ID] = valLoc{kind: locNone, size: SizeL}
					}
					continue
				}
				// Collapse chains of single-use constant-offset pointer ops into a single EA.
				var chain []*ir.Value
				for len(chain) < 8 {
					if useCount[base.ID] != 1 || termUsed[base.ID] {
						break
					}
					stepOff, ok := constPtrOff(base)
					if !ok || len(base.Args) == 0 || base.Args[0] == nil {
						break
					}
					nextOff := off + stepOff
					if nextOff < -32768 || nextOff > 32767 {
						break
					}
					off = nextOff
					chain = append(chain, base)
					base = base.Args[0]
				}
				if off < -32768 || off > 32767 {
					continue
				}
				folded := false
				if base.Op == ir.OpAddrGlobal {
					fc.foldedAddrs[p.ID] = foldAddr{kind: foldGlobal, sym: base.AuxSymbol, addend: int32(off)}
					fc.locs[p.ID] = valLoc{kind: locNone, size: SizeL}
					foldedUseDelta[base.ID]++
					folded = true
				} else if base.Op == ir.OpAddrLocal {
					slot := int(base.AuxInt)
					if slot >= 0 && slot < len(fc.localOffs) {
						tot := int32(fc.localOffs[slot]) + int32(off)
						if tot >= -32768 && tot <= 32767 {
							fc.foldedAddrs[p.ID] = foldAddr{kind: foldLocal, slot: slot, addend: int32(off)}
							fc.locs[p.ID] = valLoc{kind: locNone, size: SizeL}
							foldedUseDelta[base.ID]++
							folded = true
						}
					}
				} else if useCount[p.ID] <= 2 || off == 0 || crossBlockPtr[p.ID] || len(chain) > 0 {
					fc.foldedAddrs[p.ID] = foldAddr{kind: foldBase, base: base, addend: int32(off)}
					fc.locs[p.ID] = valLoc{kind: locNone, size: SizeL}
					folded = true
				}
				if folded {
					for _, node := range chain {
						fc.foldedAddrs[node.ID] = foldAddr{kind: foldElided}
						fc.locs[node.ID] = valLoc{kind: locNone, size: SizeL}
					}
				}
			}
		}
	}

	// If an OpAddrGlobal/OpAddrLocal base only existed for folded address ops, fold it too.
	for _, b := range fc.fn.Blocks {
		for _, v := range b.Instrs {
			if (v.Op == ir.OpAddrGlobal || v.Op == ir.OpAddrLocal) && !termUsed[v.ID] &&
				foldedUseDelta[v.ID] > 0 && foldedUseDelta[v.ID] == useCount[v.ID] {
				if v.Op == ir.OpAddrGlobal {
					fc.foldedAddrs[v.ID] = foldAddr{kind: foldGlobal, sym: v.AuxSymbol}
				} else {
					fc.foldedAddrs[v.ID] = foldAddr{kind: foldLocal, slot: int(v.AuxInt)}
				}
				fc.locs[v.ID] = valLoc{kind: locNone, size: SizeL}
			}
		}
	}

	// Fuse trailing single-use OpCmp directly into TermIf (skipping folded no-op instrs).
	for _, b := range fc.fn.Blocks {
		if b.Term.Kind != ir.TermIf || b.Term.Cond == nil || len(b.Instrs) == 0 {
			continue
		}
		for i := len(b.Instrs) - 1; i >= 0; i-- {
			ins := b.Instrs[i]
			if fc.foldedAddrs[ins.ID].kind != 0 {
				continue
			}
			if ins == b.Term.Cond && ins.Op == ir.OpCmp && useCount[ins.ID] == 1 {
				fc.fusedCmp[ins.ID] = true
			}
			break
		}
	}
}

func termAllValues(t *ir.Terminator) []*ir.Value {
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
	out = append(out, t.Results...)
	for _, c := range t.Cases {
		out = append(out, c.Args...)
	}
	return out
}

func (fc *funcCompiler) effectiveArgs(v *ir.Value) []*ir.Value {
	if (v.Op == ir.OpLoad || v.Op == ir.OpStore) && len(v.Args) > 0 {
		if fa, ok := fc.foldedAddrs[v.Args[0].ID]; ok {
			var out []*ir.Value
			if fa.kind == foldBase && fa.base != nil {
				out = append(out, fa.base)
			} else if fa.kind == foldIndex {
				if fa.base != nil {
					out = append(out, fa.base)
				}
				if fa.index != nil {
					out = append(out, fa.index)
				}
			}
			if v.Op == ir.OpStore && len(v.Args) > 1 {
				out = append(out, v.Args[1])
			}
			return out
		}
	}
	if v.Op == ir.OpPtrAdd && v.Args[1].Op == ir.OpConstInt {
		return []*ir.Value{v.Args[0]}
	}
	return v.Args
}

func (fc *funcCompiler) effectiveTermArgs(t *ir.Terminator) []*ir.Value {
	var out []*ir.Value
	if t.Cond != nil {
		if fc.fusedCmp[t.Cond.ID] {
			out = append(out, t.Cond.Args...)
		} else {
			out = append(out, t.Cond)
		}
	}
	if t.Tag != nil {
		out = append(out, t.Tag)
	}
	out = append(out, t.Args...)
	out = append(out, t.ThenArgs...)
	out = append(out, t.ElseArgs...)
	out = append(out, t.DefaultArgs...)
	out = append(out, t.Results...)
	for _, c := range t.Cases {
		out = append(out, c.Args...)
	}
	return out
}

func wantsAReg(t *ir.Type) bool {
	return t != nil && (t.Kind == ir.TypePtr || t.Kind == ir.TypeFunc)
}

func (fc *funcCompiler) allocFuncRegs(allocSlot func(uint32) (int16, error)) error {
	fn := fc.fn
	blocks := fn.Blocks
	nBlk := len(blocks)
	blkIdx := make(map[int]int, nBlk)
	defBlock := make(map[int]int)
	for bi, b := range blocks {
		blkIdx[b.ID] = bi
		for _, p := range b.Params {
			defBlock[p.ID] = bi
		}
		for _, v := range b.Instrs {
			defBlock[v.ID] = bi
		}
	}

	// Estimate natural loop depth per block via RPO backedges.
	loopDepth := fc.computeLoopDepths(blkIdx)

	// Count total uses, cross-block uses, and loop uses to decide candidate set and weights.
	totalUses := make(map[int]int)
	crossBlock := make(map[int]bool)
	inLoop := make(map[int]bool)
	for bi, b := range blocks {
		for _, p := range b.Params {
			crossBlock[p.ID] = true
		}
		for _, v := range b.Instrs {
			if fc.fusedCmp[v.ID] || fc.foldedAddrs[v.ID].kind != 0 {
				continue
			}
			for _, a := range fc.effectiveArgs(v) {
				if a == nil {
					continue
				}
				totalUses[a.ID]++
				if defBlock[a.ID] != bi {
					crossBlock[a.ID] = true
				}
				if loopDepth[bi] > 0 {
					inLoop[a.ID] = true
				}
			}
		}
		for _, a := range fc.effectiveTermArgs(&b.Term) {
			if a == nil {
				continue
			}
			totalUses[a.ID]++
			if defBlock[a.ID] != bi {
				crossBlock[a.ID] = true
			}
			if loopDepth[bi] > 0 {
				inLoop[a.ID] = true
			}
		}
	}

	type regCand struct {
		val        *ir.Value
		sz         Size
		ptrPref    bool
		isParam    bool
		paramIdx   int
		isRemat    bool
		entryColor int
		weight     int64
	}
	var cands []regCand
	candIdx := make(map[int]int)

	addCand := func(v *ir.Value, bi int) error {
		if v == nil || v.Type == nil || v.Type.Kind == ir.TypeVoid || v.Type.Kind == ir.TypeTuple {
			return nil
		}
		if _, fixed := fc.locs[v.ID]; fixed {
			return nil
		}
		if fc.fusedCmp[v.ID] || fc.foldedAddrs[v.ID].kind != 0 {
			fc.locs[v.ID] = valLoc{kind: locNone, size: SizeL}
			return nil
		}
		sz, err := scalarSize(v.Type)
		if err != nil {
			return err
		}
		if v.Op == ir.OpInvalid {
			// Block parameter: always keep allocatable unless dead.
			if totalUses[v.ID] == 0 {
				off, err := allocSlot(uint32(sz))
				if err != nil {
					return err
				}
				fc.locs[v.ID] = valLoc{kind: locSlot, slotOff: off, size: sz}
				return nil
			}
		} else if totalUses[v.ID] == 0 {
			fc.locs[v.ID] = valLoc{kind: locNone, size: sz}
			return nil
		}

		if rematLoc, isRemat := fc.rematLocFor(v); isRemat {
			if !inLoop[v.ID] && totalUses[v.ID] <= 1 {
				fc.locs[v.ID] = rematLoc
				return nil
			}
		}

		isParam := v.Op == ir.OpParam
		pIdx := -1
		entryCol := -1
		if isParam {
			pIdx = int(v.AuxInt)
			if pIdx < 0 || pIdx >= len(fc.paramOffs) {
				return fmt.Errorf("m68k: OpParam index %d out of range in %q", pIdx, fn.Name)
			}
			ap := fc.abi.params[pIdx]
			if ap.kind == abiStack && !crossBlock[v.ID] && totalUses[v.ID] <= 1 && !inLoop[v.ID] {
				fc.locs[v.ID] = valLoc{kind: locParam, slotOff: fc.paramOffs[pIdx], size: sz}
				return nil
			}
			if !fc.regParamFromHome[pIdx] {
				switch ap.kind {
				case abiDReg:
					entryCol = int(ap.dreg)
				case abiAReg:
					entryCol = 8 + int(ap.areg)
				}
			}
		}

		_, isRemat := fc.rematLocFor(v)
		idx := len(cands)
		candIdx[v.ID] = idx
		w := int64(1)
		if loopDepth[bi] > 0 {
			w = pow10(loopDepth[bi])
		}
		if isParam {
			w = w / 2
			if w < 1 {
				w = 1
			}
		}
		cands = append(cands, regCand{
			val:        v,
			sz:         sz,
			ptrPref:    wantsAReg(v.Type),
			isParam:    isParam,
			paramIdx:   pIdx,
			isRemat:    isRemat,
			entryColor: entryCol,
			weight:     w,
		})
		return nil
	}

	for bi, b := range blocks {
		for _, p := range b.Params {
			if err := addCand(p, bi); err != nil {
				return err
			}
		}
		for _, v := range b.Instrs {
			if err := addCand(v, bi); err != nil {
				return err
			}
		}
	}

	m := len(cands)
	if m == 0 {
		return nil
	}

	// Accumulate spill cost weights from every use site.
	for bi, b := range blocks {
		w := pow10(loopDepth[bi])
		for _, v := range b.Instrs {
			if fc.fusedCmp[v.ID] || fc.foldedAddrs[v.ID].kind != 0 {
				continue
			}
			for _, a := range fc.effectiveArgs(v) {
				if a != nil {
					if ci, ok := candIdx[a.ID]; ok {
						cands[ci].weight += w
					}
				}
			}
		}
		for _, a := range fc.effectiveTermArgs(&b.Term) {
			if a != nil {
				if ci, ok := candIdx[a.ID]; ok {
					cands[ci].weight += w
				}
			}
		}
	}
	for ci := range cands {
		if cands[ci].isRemat && !inLoop[cands[ci].val.ID] {
			cands[ci].weight /= 2
			if cands[ci].weight < 1 {
				cands[ci].weight = 1
			}
		}
	}

	// Compute exact block liveness (liveIn / liveOut).
	phiDefs := make([]map[int]struct{}, nBlk)
	defs := make([]map[int]struct{}, nBlk)
	usesBeforeDef := make([]map[int]struct{}, nBlk)
	liveIn := make([]map[int]struct{}, nBlk)
	liveOut := make([]map[int]struct{}, nBlk)
	succs := make([][]int, nBlk)

	for bi, b := range blocks {
		phiDefs[bi] = make(map[int]struct{}, len(b.Params))
		defs[bi] = make(map[int]struct{})
		usesBeforeDef[bi] = make(map[int]struct{})
		liveIn[bi] = make(map[int]struct{})
		liveOut[bi] = make(map[int]struct{})

		for _, p := range b.Params {
			if ci, ok := candIdx[p.ID]; ok {
				phiDefs[bi][ci] = struct{}{}
			}
		}
		for _, v := range b.Instrs {
			if fc.fusedCmp[v.ID] || fc.foldedAddrs[v.ID].kind != 0 {
				continue
			}
			for _, a := range fc.effectiveArgs(v) {
				if a != nil {
					if ci, ok := candIdx[a.ID]; ok {
						if _, d := defs[bi][ci]; !d {
							if _, pd := phiDefs[bi][ci]; !pd {
								usesBeforeDef[bi][ci] = struct{}{}
							}
						}
					}
				}
			}
			if ci, ok := candIdx[v.ID]; ok {
				defs[bi][ci] = struct{}{}
			}
		}
		for _, a := range fc.effectiveTermArgs(&b.Term) {
			if a != nil {
				if ci, ok := candIdx[a.ID]; ok {
					if _, d := defs[bi][ci]; !d {
						if _, pd := phiDefs[bi][ci]; !pd {
							usesBeforeDef[bi][ci] = struct{}{}
						}
					}
				}
			}
		}
		for _, sb := range blockSuccs(b) {
			if sb != nil {
				if si, ok := blkIdx[sb.ID]; ok {
					succs[bi] = append(succs[bi], si)
				}
			}
		}
	}

	changed := true
	for changed {
		changed = false
		for bi := nBlk - 1; bi >= 0; bi-- {
			// liveOut[bi] = union_{si in succs[bi]} (liveIn[si] \ phiDefs[si])
			for _, si := range succs[bi] {
				for ci := range liveIn[si] {
					if _, isPhi := phiDefs[si][ci]; isPhi {
						continue
					}
					if _, exists := liveOut[bi][ci]; !exists {
						liveOut[bi][ci] = struct{}{}
						changed = true
					}
				}
			}
			// liveIn[bi] = usesBeforeDef[bi] U (liveOut[bi] \ defs[bi])
			for ci := range usesBeforeDef[bi] {
				if _, exists := liveIn[bi][ci]; !exists {
					liveIn[bi][ci] = struct{}{}
					changed = true
				}
			}
			for ci := range liveOut[bi] {
				if _, isDef := defs[bi][ci]; isDef {
					continue
				}
				if _, exists := liveIn[bi][ci]; !exists {
					liveIn[bi][ci] = struct{}{}
					changed = true
				}
			}
		}
	}

	// Build interference graph, conservative caller-saved forbidMask, and copy-coalescing hints.
	adj := make([]map[int]struct{}, m)
	for i := 0; i < m; i++ {
		adj[i] = make(map[int]struct{})
	}
	forbidMask := make([]RegMask, m)
	addEdge := func(u, w int) {
		if u == w {
			return
		}
		adj[u][w] = struct{}{}
		adj[w][u] = struct{}{}
	}

	for bi, b := range blocks {
		live := make(map[int]struct{}, len(liveOut[bi])+4)
		for ci := range liveOut[bi] {
			live[ci] = struct{}{}
		}
		termAcrossMask, termResultMask := fc.termClobberMask(&b.Term)
		if termAcrossMask != 0 {
			for ci := range live {
				forbidMask[ci] |= termAcrossMask
			}
		}
		if termResultMask != 0 {
			for _, r := range b.Term.Results {
				if r != nil {
					if ci, ok := candIdx[r.ID]; ok {
						forbidMask[ci] |= termResultMask
					}
				}
			}
		}

		var termAdded []int
		for _, a := range fc.effectiveTermArgs(&b.Term) {
			if a != nil {
				if ci, ok := candIdx[a.ID]; ok {
					if _, exists := live[ci]; !exists {
						termAdded = append(termAdded, ci)
					}
					live[ci] = struct{}{}
				}
			}
		}
		for _, ci := range termAdded {
			for w := range live {
				addEdge(ci, w)
			}
		}

		var regParamCands []int
		for ii := len(b.Instrs) - 1; ii >= 0; ii-- {
			v := b.Instrs[ii]
			if fc.fusedCmp[v.ID] || fc.foldedAddrs[v.ID].kind != 0 {
				continue
			}
			dIdx, hasDef := candIdx[v.ID]
			if hasDef {
				for w := range live {
					addEdge(dIdx, w)
				}
				if bi == 0 && v.Op == ir.OpParam && fc.abi.params[int(v.AuxInt)].kind != abiStack && !fc.regParamFromHome[int(v.AuxInt)] {
					// Register-passed params are moved into their homes before block 0,
					// so they remain live from function entry up to their OpParam position.
					live[dIdx] = struct{}{}
					regParamCands = append(regParamCands, dIdx)
				} else {
					delete(live, dIdx)
				}
			}
			acrossMask, inputMask, valInputMask, defForbid := fc.instrClobberMask(v)
			if acrossMask != 0 {
				for w := range live {
					forbidMask[w] |= acrossMask
				}
			}
			if hasDef && defForbid != 0 {
				forbidMask[dIdx] |= defForbid
			}
			effArgs := fc.effectiveArgs(v)
			if inputMask != 0 {
				for _, a := range effArgs {
					if a != nil {
						if aIdx, ok := candIdx[a.ID]; ok {
							forbidMask[aIdx] |= inputMask
						}
					}
				}
			}
			if valInputMask != 0 && len(v.Args) >= 2 && v.Args[1] != nil {
				if aIdx, ok := candIdx[v.Args[1].ID]; ok {
					forbidMask[aIdx] |= valInputMask
				}
			}
			for _, a := range effArgs {
				if a != nil {
					if aIdx, ok := candIdx[a.ID]; ok {
						live[aIdx] = struct{}{}
					}
				}
			}
		}
		if len(regParamCands) > 0 {
			for i, pIdx := range regParamCands {
				for w := range live {
					addEdge(pIdx, w)
				}
				for j := i + 1; j < len(regParamCands); j++ {
					addEdge(pIdx, regParamCands[j])
				}
			}
			for _, pIdx := range regParamCands {
				delete(live, pIdx)
			}
		}

		// Block parameters interfere with everything live at block entry and with each other.
		var paramCands []int
		for _, p := range b.Params {
			if ci, ok := candIdx[p.ID]; ok {
				paramCands = append(paramCands, ci)
			}
		}
		for i, pIdx := range paramCands {
			for w := range live {
				addEdge(pIdx, w)
			}
			for j := i + 1; j < len(paramCands); j++ {
				addEdge(pIdx, paramCands[j])
			}
		}
	}

	// Build deterministic sorted adjacency lists for Chaitin-Briggs simplify/select.
	adjList := make([][]int, m)
	for i := 0; i < m; i++ {
		if len(adj[i]) > 0 {
			nbs := make([]int, 0, len(adj[i]))
			for nb := range adj[i] {
				nbs = append(nbs, nb)
			}
			sort.Ints(nbs)
			adjList[i] = nbs
		}
	}

	// Collect register preference hints (phi args, OpCopy, 32-bit OpConvert, binop arg0).
	type hintEdge struct {
		other  int
		weight int64
	}
	hints := make([][]hintEdge, m)
	addHint := func(u, w int, weight int64) {
		if u == w {
			return
		}
		if _, interferes := adj[u][w]; interferes {
			return
		}
		hints[u] = append(hints[u], hintEdge{other: w, weight: weight})
		hints[w] = append(hints[w], hintEdge{other: u, weight: weight})
	}
	for bi, b := range blocks {
		w := pow10(loopDepth[bi])
		if b.Term.Kind == ir.TermJump && b.Term.Target != nil {
			for pi, arg := range b.Term.Args {
				if arg != nil && pi < len(b.Term.Target.Params) {
					if u, ok1 := candIdx[arg.ID]; ok1 {
						if p, ok2 := candIdx[b.Term.Target.Params[pi].ID]; ok2 {
							addHint(u, p, w*4)
						}
					}
				}
			}
		}
		for _, v := range b.Instrs {
			d, ok := candIdx[v.ID]
			if !ok {
				continue
			}
			switch v.Op {
			case ir.OpCopy:
				if len(v.Args) == 1 && v.Args[0] != nil {
					if u, ok2 := candIdx[v.Args[0].ID]; ok2 {
						addHint(d, u, w*4)
					}
				}
			case ir.OpConvert:
				if len(v.Args) == 1 && v.Args[0] != nil && v.Args[0].Type != nil && v.Type != nil && v.Args[0].Type.Size == v.Type.Size {
					if u, ok2 := candIdx[v.Args[0].ID]; ok2 {
						addHint(d, u, w*2)
					}
				}
			case ir.OpAdd, ir.OpSub, ir.OpMul, ir.OpAnd, ir.OpOr, ir.OpXor, ir.OpShl, ir.OpShr, ir.OpSar:
				if len(v.Args) >= 1 && v.Args[0] != nil {
					if u, ok2 := candIdx[v.Args[0].ID]; ok2 {
						addHint(d, u, w)
					}
				}
			}
		}
	}

	// Chaitin-Briggs simplify and select across caller-saved (D0..D1, A0..A1) and
	// callee-saved (D2..D7, A2..A6 or A2..A5) registers.
	allowedMask := make([]RegMask, m)
	for i := 0; i < m; i++ {
		base := RegMask(0x00FF) // D0..D7
		if cands[i].ptrPref {
			base |= MaskA0 | MaskA1 | MaskA2 | MaskA3 | MaskA4 | MaskA5
			if fc.omitFrame {
				base |= MaskA6
			}
		}
		allowedMask[i] = base &^ forbidMask[i]
	}

	deg := make([]int, m)
	removed := make([]bool, m)
	inLow := make([]bool, m)
	var lowQ []int

	candK := func(i int) int {
		return bits.OnesCount16(uint16(allowedMask[i]))
	}
	for i := 0; i < m; i++ {
		deg[i] = len(adjList[i])
		if deg[i] < candK(i) {
			inLow[i] = true
			lowQ = append(lowQ, i)
		}
	}

	order := make([]int, 0, m)
	activeLeft := m
	for activeLeft > 0 {
		var pick int
		if len(lowQ) > 0 {
			pick = lowQ[len(lowQ)-1]
			lowQ = lowQ[:len(lowQ)-1]
			if removed[pick] {
				continue
			}
		} else {
			// Pick node with lowest weight/(deg+1) as potential spill.
			pick = -1
			bestScore := float64(0)
			for i := 0; i < m; i++ {
				if removed[i] {
					continue
				}
				score := float64(cands[i].weight) / float64(deg[i]+1)
				if pick == -1 || score < bestScore {
					pick = i
					bestScore = score
				}
			}
		}
		removed[pick] = true
		activeLeft--
		order = append(order, pick)
		for _, nb := range adjList[pick] {
			if removed[nb] {
				continue
			}
			deg[nb]--
			if !inLow[nb] && deg[nb] < candK(nb) {
				inLow[nb] = true
				lowQ = append(lowQ, nb)
			}
		}
	}

	// Assign colors in reverse simplify order.
	// Color codes match RegMask bit indices: 0..7 -> D0..D7, 8..14 -> A0..A6, -1 -> spilled.
	color := make([]int, m)
	for i := range color {
		color[i] = -1
	}

	dataOrder := []int{0, 1, 2, 3, 4, 5, 6, 7}
	ptrOrder := []int{8, 9, 10, 11, 12, 13, 0, 1, 2, 3, 4, 5, 6, 7}
	if fc.omitFrame {
		ptrOrder = []int{8, 9, 10, 11, 12, 13, 14, 0, 1, 2, 3, 4, 5, 6, 7}
	}

	for oi := len(order) - 1; oi >= 0; oi-- {
		u := order[oi]
		var forbidden [15]bool
		for c := 0; c < 15; c++ {
			if (allowedMask[u] & RegMask(1<<uint(c))) == 0 {
				forbidden[c] = true
			}
		}
		for _, nb := range adjList[u] {
			if c := color[nb]; c >= 0 {
				forbidden[c] = true
			}
		}

		// Try best non-forbidden hint color (including entry register preference for register params).
		chosen := -1
		bestHintWeight := int64(-1)
		bestIsA := false
		if ec := cands[u].entryColor; ec >= 0 && !forbidden[ec] {
			chosen = ec
			bestHintWeight = 3
			bestIsA = ec >= 8
		}
		for _, h := range hints[u] {
			hc := color[h.other]
			if hc < 0 || forbidden[hc] {
				continue
			}
			isA := hc >= 8
			if cands[u].ptrPref {
				if chosen == -1 || (isA && !bestIsA) || (isA == bestIsA && h.weight > bestHintWeight) {
					chosen = hc
					bestHintWeight = h.weight
					bestIsA = isA
				}
			} else if h.weight > bestHintWeight {
				chosen = hc
				bestHintWeight = h.weight
			}
		}

		if chosen == -1 {
			avail := dataOrder
			if cands[u].ptrPref {
				avail = ptrOrder
			}
			for _, c := range avail {
				if !forbidden[c] {
					chosen = c
					break
				}
			}
		}

		color[u] = chosen
		c := cands[u]
		if chosen >= 0 {
			if chosen < 8 {
				r := DReg(chosen)
				if r >= D2 {
					fc.usedCallee |= DRegMask(r)
				}
				fc.locs[c.val.ID] = valLoc{kind: locReg, reg: r, size: c.sz}
			} else {
				ar := AReg(chosen - 8)
				if ar >= A2 {
					fc.usedCallee |= ARegMask(ar)
				}
				fc.locs[c.val.ID] = valLoc{kind: locAReg, areg: ar, size: SizeL}
			}
		} else if rematLoc, isRemat := fc.rematLocFor(c.val); isRemat {
			fc.locs[c.val.ID] = rematLoc
		} else if c.isParam && fc.abi.params[c.paramIdx].kind == abiStack {
			fc.locs[c.val.ID] = valLoc{kind: locParam, slotOff: fc.paramOffs[c.paramIdx], size: c.sz}
		} else if c.isParam {
			off, err := fc.ensureRegParamHome(c.paramIdx, c.sz, allocSlot)
			if err != nil {
				return err
			}
			fc.locs[c.val.ID] = valLoc{kind: locSlot, slotOff: off, size: c.sz}
		} else {
			off, err := allocSlot(uint32(c.sz))
			if err != nil {
				return err
			}
			fc.locs[c.val.ID] = valLoc{kind: locSlot, slotOff: off, size: c.sz}
		}
	}

	return nil
}

const callerSavedMask = MaskD0 | MaskD1 | MaskA0 | MaskA1

func (fc *funcCompiler) termClobberMask(t *ir.Terminator) (acrossMask, resultMask RegMask) {
	switch t.Kind {
	case ir.TermJump:
		if len(t.Args) >= 2 {
			acrossMask |= MaskD0
		}
	case ir.TermIf:
		if t.Cond != nil && fc.fusedCmp[t.Cond.ID] {
			acrossMask |= MaskD0 | MaskD1
		} else {
			acrossMask |= MaskD0
		}
	case ir.TermSwitch:
		acrossMask |= MaskD0
	case ir.TermRet:
		if len(t.Results) >= 2 {
			resultMask |= MaskD0 | MaskA0
		}
	}
	return acrossMask, resultMask
}

func (fc *funcCompiler) instrClobberMask(v *ir.Value) (acrossMask, inputMask, valInputMask, defForbid RegMask) {
	switch v.Op {
	case ir.OpCall, ir.OpCallIndirect:
		acrossMask = callerSavedMask
		if paramTypes, numResults, _, err := fc.callParamTypes(v); err == nil {
			abi := computeCallABI(paramTypes, numResults)
			if abi.stackBytes > 0 {
				inputMask = callerSavedMask
			}
		}
	case ir.OpMemCopyDyn, ir.OpZX0Unpack, ir.OpUFTCUnpack:
		acrossMask = callerSavedMask
		inputMask = callerSavedMask
	case ir.OpMemCopy:
		sz := uint32(v.AuxInt)
		inlineEven := sz <= 32 && sz%2 == 0 && isProvablyEvenPtr(v.Args[0], 0) && isProvablyEvenPtr(v.Args[1], 0)
		if sz > 0 && !inlineEven {
			acrossMask = callerSavedMask
			inputMask = callerSavedMask
		} else if sz > 0 {
			acrossMask = MaskA0 | MaskA1
		}
	case ir.OpMemZero:
		sz := uint32(v.AuxInt)
		inlineEven := sz <= 32 && sz%2 == 0 && isProvablyEvenPtr(v.Args[0], 0)
		if sz > 0 && !inlineEven {
			acrossMask = callerSavedMask
			inputMask = callerSavedMask
		} else if sz > 0 {
			acrossMask = MaskA0
		}
	case ir.OpIndexPtr:
		if fc.foldedAddrs[v.ID].kind == 0 {
			stride := uint32(v.AuxInt)
			inlined, usesD0 := fc.indexPtrInlineInfo(v)
			if !inlined {
				acrossMask = callerSavedMask
				inputMask = callerSavedMask
				return
			}
			if stride == 0 {
				acrossMask = MaskA0
			} else if usesD0 {
				acrossMask = MaskD0 | MaskD1 | MaskA0
			} else {
				acrossMask = MaskD1 | MaskA0
			}
		}
	case ir.OpMul:
		if v.Type != nil && v.Type.Size == 4 && !fc.canInlineMul32(v) {
			acrossMask = callerSavedMask
			inputMask = callerSavedMask
		} else {
			acrossMask = MaskD0 | MaskD1
		}
	case ir.OpDiv, ir.OpMod:
		if v.Type != nil && v.Type.Size == 4 && !fc.canInlineDivMod32(v) {
			acrossMask = callerSavedMask
			inputMask = callerSavedMask
		} else {
			acrossMask = MaskD0 | MaskD1
			if v.Op == ir.OpMod && v.Type != nil && v.Type.Size == 4 && v.Type.IsSigned() && v.Args[1].Op == ir.OpConstInt {
				s := int32(v.Args[1].AuxInt)
				if s > 1 && (uint32(s)&(uint32(s)-1)) == 0 {
					if shift, ok := powerOfTwoShift(uint32(s)); ok && shift > 24 {
						defForbid = MaskD0 | MaskD1
					}
				}
			}
		}
	case ir.OpAdd, ir.OpSub, ir.OpAnd, ir.OpOr, ir.OpXor, ir.OpShl, ir.OpShr, ir.OpSar, ir.OpCmp, ir.OpBoundsCheck:
		acrossMask = MaskD0 | MaskD1
	case ir.OpNeg, ir.OpNot, ir.OpBoolNot, ir.OpConvert, ir.OpCopy, ir.OpSelect, ir.OpDisableIRQ, ir.OpEnableIRQ, ir.OpWaitVBlank:
		acrossMask = MaskD0
	case ir.OpLoad:
		acrossMask = MaskD0 | MaskD1 | MaskA0
	case ir.OpStore:
		acrossMask = MaskD0 | MaskD1 | MaskA0
		valInputMask = MaskA0 | MaskD1
	case ir.OpMMIOLoad:
		acrossMask = MaskD0 | MaskA0
	case ir.OpMMIOStore:
		acrossMask = MaskD0 | MaskA0
		valInputMask = MaskA0
	case ir.OpFieldPtr, ir.OpPtrAdd:
		acrossMask = MaskD1 | MaskA0
	case ir.OpAddrLocal, ir.OpParamAddr, ir.OpAddrGlobal, ir.OpAddrFunc:
		acrossMask = MaskA0
	case ir.OpAsm, ir.OpAsmWords:
		acrossMask = callerSavedMask
	}
	return acrossMask, inputMask, valInputMask, defForbid
}

func (fc *funcCompiler) computeLoopDepths(blkIdx map[int]int) []int {
	blocks := fc.fn.Blocks
	n := len(blocks)
	depth := make([]int, n)
	if n <= 1 {
		return depth
	}

	visited := make([]bool, n)
	post := make([]int, 0, n)
	var dfs func(int)
	dfs = func(bi int) {
		visited[bi] = true
		for _, sb := range blockSuccs(blocks[bi]) {
			if sb != nil {
				if si, ok := blkIdx[sb.ID]; ok && !visited[si] {
					dfs(si)
				}
			}
		}
		post = append(post, bi)
	}
	dfs(0)

	rpoPos := make([]int, n)
	for i := range rpoPos {
		rpoPos[i] = -1
	}
	for i := 0; i < len(post); i++ {
		rpoPos[post[len(post)-1-i]] = i
	}

	preds := make([][]int, n)
	for bi, b := range blocks {
		for _, sb := range blockSuccs(b) {
			if sb != nil {
				if si, ok := blkIdx[sb.ID]; ok {
					preds[si] = append(preds[si], bi)
				}
			}
		}
	}

	for tail := 0; tail < n; tail++ {
		if rpoPos[tail] < 0 {
			continue
		}
		for _, sb := range blockSuccs(blocks[tail]) {
			if sb == nil {
				continue
			}
			head, ok := blkIdx[sb.ID]
			if !ok || rpoPos[head] < 0 || rpoPos[head] > rpoPos[tail] {
				continue
			}
			// Backedge tail -> head: mark loop nodes via backward BFS bounded at head.
			inLoop := make([]bool, n)
			inLoop[head] = true
			queue := []int{}
			if !inLoop[tail] {
				inLoop[tail] = true
				queue = append(queue, tail)
			}
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				for _, p := range preds[cur] {
					if !inLoop[p] && rpoPos[p] >= rpoPos[head] {
						inLoop[p] = true
						queue = append(queue, p)
					}
				}
			}
			for bi := 0; bi < n; bi++ {
				if inLoop[bi] && depth[bi] < 3 {
					depth[bi]++
				}
			}
		}
	}
	return depth
}

func pow10(exp int) int64 {
	r := int64(1)
	for i := 0; i < exp && i < 3; i++ {
		r *= 10
	}
	return r
}

func blockSuccs(b *ir.BasicBlock) []*ir.BasicBlock {
	switch b.Term.Kind {
	case ir.TermJump:
		return []*ir.BasicBlock{b.Term.Target}
	case ir.TermIf:
		return []*ir.BasicBlock{b.Term.Then, b.Term.Else}
	case ir.TermSwitch:
		out := make([]*ir.BasicBlock, 0, len(b.Term.Cases)+1)
		for _, c := range b.Term.Cases {
			out = append(out, c.Target)
		}
		if b.Term.Default != nil {
			out = append(out, b.Term.Default)
		}
		return out
	default:
		return nil
	}
}
