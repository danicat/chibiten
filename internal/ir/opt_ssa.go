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

package ir

import "sort"

func promoteLocalsToSSA(fn *Func) bool {
	if len(fn.Blocks) == 0 || len(fn.Locals) == 0 {
		return false
	}

	// Fold degenerate TermIf(Then == Else) before computing CFG / critical edges.
	for _, b := range fn.Blocks {
		if b.Term.Kind == TermIf && b.Term.Then == b.Term.Else && len(b.Term.ThenArgs) == 0 && len(b.Term.ElseArgs) == 0 {
			b.Term = Terminator{Kind: TermJump, Target: b.Term.Then}
		}
	}

	addrSlot := make(map[*Value]int)
	aliased := make([]bool, len(fn.Locals))
	hasAccess := make([]bool, len(fn.Locals))
	for i, l := range fn.Locals {
		if l == nil || l.Type == nil || !l.Type.IsScalar() {
			aliased[i] = true
		}
	}
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpAddrLocal {
				slot := int(v.AuxInt)
				if slot < 0 || slot >= len(fn.Locals) {
					return false
				}
				addrSlot[v] = slot
			}
		}
	}
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			for argIdx, a := range v.Args {
				slot, isLocal := addrSlot[a]
				if !isLocal {
					continue
				}
				switch v.Op {
				case OpLoad:
					hasAccess[slot] = true
					if !typesEqual(v.Type, fn.Locals[slot].Type) {
						aliased[slot] = true
					}
				case OpStore:
					if argIdx == 0 {
						hasAccess[slot] = true
						if !typesEqual(v.Args[1].Type, fn.Locals[slot].Type) {
							aliased[slot] = true
						}
					} else {
						aliased[slot] = true
					}
				default:
					aliased[slot] = true
				}
			}
		}
		for _, a := range termArgValues(&b.Term) {
			if slot, isLocal := addrSlot[a]; isLocal {
				aliased[slot] = true
			}
		}
	}

	var promotable []int
	isPromotable := make([]bool, len(fn.Locals))
	for slot := range fn.Locals {
		if !aliased[slot] && hasAccess[slot] {
			promotable = append(promotable, slot)
			isPromotable[slot] = true
		}
	}
	if len(promotable) == 0 {
		return false
	}

	cfg, ok := computeCFGDom(fn)
	if !ok {
		return false
	}
	n := len(cfg.rpo)
	rpo := cfg.rpo
	rpoIdx := cfg.rpoIdx
	preds := cfg.preds
	idom := cfg.idom
	domChildren := cfg.domChildren

	// Dominance frontiers.
	df := make([][]int, n)
	dfSet := make([]map[int]bool, n)
	for i := range dfSet {
		dfSet[i] = make(map[int]bool)
	}
	for b := 1; b < n; b++ {
		if len(preds[b]) < 2 {
			continue
		}
		for _, p := range preds[b] {
			runner := p
			for runner != -1 && runner != idom[b] {
				if !dfSet[runner][b] {
					dfSet[runner][b] = true
					df[runner] = append(df[runner], b)
				}
				runner = idom[runner]
			}
		}
	}

	// Collect defining blocks for each promotable slot.
	defBlocks := make(map[int]map[int]bool, len(promotable))
	for _, slot := range promotable {
		defBlocks[slot] = make(map[int]bool)
	}
	for bi, b := range rpo {
		for _, v := range b.Instrs {
			if v.Op == OpStore {
				if slot, ok := addrSlot[v.Args[0]]; ok && isPromotable[slot] {
					defBlocks[slot][bi] = true
				}
			}
		}
	}

	// Place phi parameters via iterated dominance frontier.
	phiSlots := make([][]int, n)
	phiVal := make([]map[int]*Value, n)
	for _, slot := range promotable {
		var work []int
		for bi := 0; bi < n; bi++ {
			if defBlocks[slot][bi] {
				work = append(work, bi)
			}
		}
		hasPhi := make(map[int]bool)
		for len(work) > 0 {
			d := work[0]
			work = work[1:]
			for _, y := range df[d] {
				if y == 0 || hasPhi[y] {
					continue
				}
				hasPhi[y] = true
				phiSlots[y] = append(phiSlots[y], slot)
				if !defBlocks[slot][y] {
					work = append(work, y)
				}
			}
		}
	}

	// Split any TermIf/TermSwitch edges entering blocks that gained new phis.
	needsPhis := make(map[*BasicBlock]bool)
	for bi := 0; bi < n; bi++ {
		if len(phiSlots[bi]) > 0 {
			sort.Ints(phiSlots[bi])
			phiVal[bi] = make(map[int]*Value, len(phiSlots[bi]))
			for _, slot := range phiSlots[bi] {
				phiVal[bi][slot] = rpo[bi].NewParam(fn.Locals[slot].Type)
			}
			needsPhis[rpo[bi]] = true
		}
	}

	newEdgeBlks := make(map[*BasicBlock]bool)
	if len(needsPhis) > 0 {
		for _, b := range rpo {
			splitTarget := func(t *BasicBlock) *BasicBlock {
				if t == nil || !needsPhis[t] {
					return t
				}
				edge := fn.NewBlock("ssa_edge")
				edge.Term = Terminator{Kind: TermJump, Target: t}
				newEdgeBlks[edge] = true
				return edge
			}
			switch b.Term.Kind {
			case TermIf:
				b.Term.Then = splitTarget(b.Term.Then)
				b.Term.Else = splitTarget(b.Term.Else)
			case TermSwitch:
				for ci := range b.Term.Cases {
					b.Term.Cases[ci].Target = splitTarget(b.Term.Cases[ci].Target)
				}
				if b.Term.Default != nil {
					b.Term.Default = splitTarget(b.Term.Default)
				}
			}
		}
	}

	// Rename loads and stores over the dominator tree.
	repl := make(map[*Value]*Value)
	curDef := make(map[int]*Value, len(promotable))
	var rename func(bi int)
	rename = func(bi int) {
		b := rpo[bi]
		saved := make(map[int]*Value, len(curDef))
		for k, v := range curDef {
			saved[k] = v
		}

		for _, slot := range phiSlots[bi] {
			curDef[slot] = phiVal[bi][slot]
		}

		kept := make([]*Value, 0, len(b.Instrs))
		for _, v := range b.Instrs {
			if v.Op == OpLoad {
				if slot, ok := addrSlot[v.Args[0]]; ok && isPromotable[slot] {
					val := resolveRepl(repl, curDef[slot])
					if val == nil {
						fn.NextValID++
						val = &Value{
							ID:     fn.NextValID,
							Op:     OpConstInt,
							Type:   fn.Locals[slot].Type,
							AuxInt: 0,
							Block:  b,
						}
						kept = append(kept, val)
						curDef[slot] = val
					}
					repl[v] = val
					continue
				}
			} else if v.Op == OpStore {
				if slot, ok := addrSlot[v.Args[0]]; ok && isPromotable[slot] {
					curDef[slot] = resolveRepl(repl, v.Args[1])
					continue
				}
			}
			kept = append(kept, v)
		}
		b.Instrs = kept

		fillJump := func(jumpBlk *BasicBlock) {
			if jumpBlk == nil || jumpBlk.Term.Kind != TermJump || jumpBlk.Term.Target == nil {
				return
			}
			ti, ok := rpoIdx[jumpBlk.Term.Target]
			if !ok {
				return
			}
			for _, slot := range phiSlots[ti] {
				val := resolveRepl(repl, curDef[slot])
				if val == nil {
					val = jumpBlk.ConstInt(fn.Locals[slot].Type, 0)
				}
				jumpBlk.Term.Args = append(jumpBlk.Term.Args, val)
			}
		}

		switch b.Term.Kind {
		case TermJump:
			fillJump(b)
		case TermIf:
			if newEdgeBlks[b.Term.Then] {
				fillJump(b.Term.Then)
			}
			if newEdgeBlks[b.Term.Else] {
				fillJump(b.Term.Else)
			}
		case TermSwitch:
			for ci := range b.Term.Cases {
				if newEdgeBlks[b.Term.Cases[ci].Target] {
					fillJump(b.Term.Cases[ci].Target)
				}
			}
			if b.Term.Default != nil && newEdgeBlks[b.Term.Default] {
				fillJump(b.Term.Default)
			}
		}

		for _, child := range domChildren[bi] {
			rename(child)
		}
		curDef = saved
	}
	rename(0)

	if len(repl) > 0 {
		replaceAllUses(fn, repl)
	}
	return true
}

type cfgDom struct {
	rpo         []*BasicBlock
	rpoIdx      map[*BasicBlock]int
	preds       [][]int
	idom        []int
	domChildren [][]int
}

func computeCFGDom(fn *Func) (cfgDom, bool) {
	if fn == nil || len(fn.Blocks) == 0 {
		return cfgDom{}, false
	}
	visited := make(map[*BasicBlock]bool, len(fn.Blocks))
	post := make([]*BasicBlock, 0, len(fn.Blocks))
	var dfsPost func(*BasicBlock)
	dfsPost = func(b *BasicBlock) {
		visited[b] = true
		for _, succ := range blockSuccessors(b) {
			if succ != nil && !visited[succ] {
				dfsPost(succ)
			}
		}
		post = append(post, b)
	}
	dfsPost(fn.Blocks[0])

	n := len(post)
	rpo := make([]*BasicBlock, n)
	rpoIdx := make(map[*BasicBlock]int, n)
	for i := 0; i < n; i++ {
		b := post[n-1-i]
		rpo[i] = b
		rpoIdx[b] = i
	}

	preds := make([][]int, n)
	for bi, b := range rpo {
		for _, succ := range blockSuccessors(b) {
			if si, ok := rpoIdx[succ]; ok {
				preds[si] = append(preds[si], bi)
			}
		}
	}
	if len(preds[0]) > 0 {
		return cfgDom{}, false
	}

	idom := make([]int, n)
	for i := range idom {
		idom[i] = -1
	}
	idom[0] = 0
	intersect := func(b1, b2 int) int {
		f1, f2 := b1, b2
		for f1 != f2 {
			for f1 > f2 {
				f1 = idom[f1]
			}
			for f2 > f1 {
				f2 = idom[f2]
			}
		}
		return f1
	}
	domChanged := true
	for domChanged {
		domChanged = false
		for b := 1; b < n; b++ {
			newIdom := -1
			for _, p := range preds[b] {
				if idom[p] == -1 {
					continue
				}
				if newIdom == -1 {
					newIdom = p
				} else {
					newIdom = intersect(p, newIdom)
				}
			}
			if newIdom != -1 && idom[b] != newIdom {
				idom[b] = newIdom
				domChanged = true
			}
		}
	}

	domChildren := make([][]int, n)
	for b := 1; b < n; b++ {
		if idom[b] >= 0 {
			domChildren[idom[b]] = append(domChildren[idom[b]], b)
		}
	}

	return cfgDom{
		rpo:         rpo,
		rpoIdx:      rpoIdx,
		preds:       preds,
		idom:        idom,
		domChildren: domChildren,
	}, true
}

func dominates(idom []int, a, b int) bool {
	if a < 0 || b < 0 {
		return false
	}
	cur := b
	for cur > a && cur != 0 {
		p := idom[cur]
		if p < 0 || p == cur {
			break
		}
		cur = p
	}
	return cur == a
}

func isHoistableOp(op OpKind) bool {
	switch op {
	case OpConstInt, OpCopy,
		OpAdd, OpSub, OpMul, OpNeg, OpNot, OpBoolNot,
		OpAnd, OpOr, OpXor, OpShl, OpShr, OpSar,
		OpCmp, OpConvert,
		OpAddrLocal, OpAddrGlobal, OpAddrFunc, OpParam, OpParamAddr,
		OpFieldPtr, OpIndexPtr, OpPtrAdd:
		return true
	default:
		return false
	}
}

// hoistLoopInvariants performs Loop-Invariant Code Motion (LICM), hoisting pure,
// trap-free instructions whose operands are defined outside the natural loop
// into a dominating preheader block.
func hoistLoopInvariants(fn *Func) bool {
	if fn == nil || len(fn.Blocks) <= 1 {
		return false
	}
	changed := false
	for round := 0; round < 16; round++ {
		cfg, ok := computeCFGDom(fn)
		if !ok {
			break
		}
		rpo := cfg.rpo
		rpoIdx := cfg.rpoIdx
		preds := cfg.preds
		idom := cfg.idom

		latchesByHeader := make(map[int][]int)
		for bi, b := range rpo {
			for _, succ := range blockSuccessors(b) {
				si, exists := rpoIdx[succ]
				if !exists || si == 0 {
					continue
				}
				if dominates(idom, si, bi) {
					latchesByHeader[si] = append(latchesByHeader[si], bi)
				}
			}
		}
		if len(latchesByHeader) == 0 {
			break
		}

		type naturalLoop struct {
			header    int
			nodes     map[int]bool
			rpoBlocks []int
		}
		var loops []naturalLoop
		for hi, latches := range latchesByHeader {
			nodes := map[int]bool{hi: true}
			var work []int
			for _, latch := range latches {
				if !nodes[latch] {
					nodes[latch] = true
					work = append(work, latch)
				}
			}
			for len(work) > 0 {
				cur := work[len(work)-1]
				work = work[:len(work)-1]
				for _, p := range preds[cur] {
					if !nodes[p] {
						nodes[p] = true
						work = append(work, p)
					}
				}
			}
			rpoBlocks := make([]int, 0, len(nodes))
			for bi := range nodes {
				rpoBlocks = append(rpoBlocks, bi)
			}
			sort.Ints(rpoBlocks)
			loops = append(loops, naturalLoop{header: hi, nodes: nodes, rpoBlocks: rpoBlocks})
		}

		// Process innermost loops first (smallest block count, then later header).
		sort.Slice(loops, func(i, j int) bool {
			if len(loops[i].nodes) != len(loops[j].nodes) {
				return len(loops[i].nodes) < len(loops[j].nodes)
			}
			return loops[i].header > loops[j].header
		})

		defRPO := make(map[*Value]int)
		for bi, b := range rpo {
			for _, p := range b.Params {
				defRPO[p] = bi
			}
			for _, v := range b.Instrs {
				defRPO[v] = bi
			}
		}

		hoistedInRound := false
		for _, lp := range loops {
			var outsidePreds []int
			seenPred := make(map[int]bool)
			for _, pi := range preds[lp.header] {
				if !lp.nodes[pi] && !seenPred[pi] {
					seenPred[pi] = true
					outsidePreds = append(outsidePreds, pi)
				}
			}
			if len(outsidePreds) == 0 {
				continue
			}

			willHoist := make(map[*Value]bool)
			var hoistList []*Value

			for _, bi := range lp.rpoBlocks {
				if !dominates(idom, lp.header, bi) {
					continue
				}
				b := rpo[bi]
				for _, v := range b.Instrs {
					if !isHoistableOp(v.Op) || v.Op == OpConstInt {
						continue
					}
					allInv := true
					for _, a := range v.Args {
						defBi, hasDef := defRPO[a]
						if !hasDef {
							allInv = false
							break
						}
						if a.Op == OpConstInt && lp.nodes[defBi] {
							continue
						}
						if willHoist[a] {
							continue
						}
						if lp.nodes[defBi] || defBi == lp.header || !dominates(idom, defBi, lp.header) {
							allInv = false
							break
						}
					}
					if !allInv {
						continue
					}
					for _, a := range v.Args {
						if defBi, hasDef := defRPO[a]; hasDef && a.Op == OpConstInt && lp.nodes[defBi] && !willHoist[a] {
							willHoist[a] = true
							hoistList = append(hoistList, a)
						}
					}
					willHoist[v] = true
					hoistList = append(hoistList, v)
				}
			}

			if len(hoistList) == 0 {
				continue
			}

			header := rpo[lp.header]
			var preheader *BasicBlock
			if len(outsidePreds) == 1 {
				cand := rpo[outsidePreds[0]]
				if cand.Term.Kind == TermJump && cand.Term.Target == header {
					preheader = cand
				}
			}
			if preheader == nil {
				preheader = fn.NewBlock("loop_preheader")
				if len(header.Params) > 0 {
					passArgs := make([]*Value, 0, len(header.Params))
					for _, hp := range header.Params {
						passArgs = append(passArgs, preheader.NewParam(hp.Type))
					}
					preheader.Term = Terminator{Kind: TermJump, Target: header, Args: passArgs}
				} else {
					preheader.Term = Terminator{Kind: TermJump, Target: header}
				}
				for _, pi := range outsidePreds {
					pb := rpo[pi]
					switch pb.Term.Kind {
					case TermJump:
						if pb.Term.Target == header {
							pb.Term.Target = preheader
						}
					case TermIf:
						if pb.Term.Then == header {
							pb.Term.Then = preheader
						}
						if pb.Term.Else == header {
							pb.Term.Else = preheader
						}
					case TermSwitch:
						for ci := range pb.Term.Cases {
							if pb.Term.Cases[ci].Target == header {
								pb.Term.Cases[ci].Target = preheader
							}
						}
						if pb.Term.Default == header {
							pb.Term.Default = preheader
						}
					}
				}
			}

			touchedBlks := make(map[*BasicBlock]bool)
			for _, v := range hoistList {
				touchedBlks[v.Block] = true
				v.Block = preheader
				preheader.Instrs = append(preheader.Instrs, v)
			}
			for blk := range touchedBlks {
				kept := blk.Instrs[:0]
				for _, ins := range blk.Instrs {
					if !willHoist[ins] {
						kept = append(kept, ins)
					}
				}
				blk.Instrs = kept
			}

			changed = true
			hoistedInRound = true
			break
		}
		if !hoistedInRound {
			break
		}
	}
	return changed
}

// compactUnusedLocals removes LocalSlots with zero remaining OpAddrLocal references
// and remaps OpAddrLocal.AuxInt indices cleanly.
func compactUnusedLocals(fn *Func) {
	if len(fn.Locals) == 0 {
		return
	}
	used := make([]bool, len(fn.Locals))
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpAddrLocal {
				idx := int(v.AuxInt)
				if idx >= 0 && idx < len(used) {
					used[idx] = true
				}
			}
		}
	}
	remap := make([]int, len(fn.Locals))
	kept := make([]*LocalSlot, 0, len(fn.Locals))
	for i, l := range fn.Locals {
		if used[i] {
			remap[i] = len(kept)
			kept = append(kept, l)
		} else {
			remap[i] = -1
		}
	}
	if len(kept) == len(fn.Locals) {
		return
	}
	fn.Locals = kept
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpAddrLocal {
				v.AuxInt = int64(remap[v.AuxInt])
			}
		}
	}
}

// forwardLocalLoads eliminates redundant reloads from unaliased scalar LocalSlots
// within each basic block and removes dead writes (overwritten in-block, redundant
// identical stores, or writes to unaliased slots with zero loads).
func forwardLocalLoads(fn *Func) bool {
	if len(fn.Locals) == 0 {
		return false
	}
	changed := false

	aliased := make([]bool, len(fn.Locals))
	addrSlot := make(map[*Value]int)

	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpAddrLocal {
				addrSlot[v] = int(v.AuxInt)
			}
		}
	}
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			for argIdx, a := range v.Args {
				slot, isLocal := addrSlot[a]
				if !isLocal {
					continue
				}
				switch v.Op {
				case OpLoad:
				case OpStore:
					if argIdx == 0 {
						continue
					}
					aliased[slot] = true
				default:
					aliased[slot] = true
				}
			}
		}
		for _, r := range termArgValues(&b.Term) {
			if slot, isLocal := addrSlot[r]; isLocal {
				aliased[slot] = true
			}
		}
	}

	// Intra-block store-to-load, load-to-load, and dead overwritten store elimination.
	repl := make(map[*Value]*Value)
	for _, b := range fn.Blocks {
		known := make(map[int]*Value)
		lastStore := make(map[int]*Value)
		deadStore := make(map[*Value]bool)
		for _, v := range b.Instrs {
			switch v.Op {
			case OpStore:
				if slot, ok := addrSlot[v.Args[0]]; ok && !aliased[slot] {
					val := resolveRepl(repl, v.Args[1])
					if prevKnown, okKnown := known[slot]; okKnown && prevKnown == val {
						deadStore[v] = true
						changed = true
						continue
					}
					if prevSt := lastStore[slot]; prevSt != nil {
						deadStore[prevSt] = true
						changed = true
					}
					known[slot] = val
					lastStore[slot] = v
				}
			case OpLoad:
				if slot, ok := addrSlot[v.Args[0]]; ok && !aliased[slot] {
					delete(lastStore, slot)
					if prev, ok := known[slot]; ok && typesEqual(prev.Type, v.Type) {
						repl[v] = prev
						changed = true
					} else {
						known[slot] = v
					}
				}
			}
		}
		if len(deadStore) > 0 {
			kept := b.Instrs[:0]
			for _, v := range b.Instrs {
				if !deadStore[v] {
					kept = append(kept, v)
				}
			}
			b.Instrs = kept
		}
	}
	if len(repl) > 0 {
		replaceAllUses(fn, repl)
	}

	// Remove stores to unaliased slots that have zero remaining loads.
	hasLoad := make([]bool, len(fn.Locals))
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpLoad {
				if slot, ok := addrSlot[v.Args[0]]; ok {
					hasLoad[slot] = true
				}
			}
		}
	}
	for _, b := range fn.Blocks {
		filtered := b.Instrs[:0]
		for _, v := range b.Instrs {
			if v.Op == OpStore {
				if slot, ok := addrSlot[v.Args[0]]; ok && !aliased[slot] && !hasLoad[slot] {
					changed = true
					continue
				}
			}
			filtered = append(filtered, v)
		}
		b.Instrs = filtered
	}
	return changed
}
