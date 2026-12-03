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
	"sort"

	"github.com/danicat/chibiten/internal/ir"
)

// allocColor represents a register allocation assignment in callee-saved BC.
// allocNone is 0 so map/slice zero values never collide with RegB (whose Z80 encoding is 0).
type allocColor uint8

const (
	allocNone allocColor = iota
	allocB
	allocC
	allocBC
)

func (c allocColor) reg8() (Reg8, bool) {
	switch c {
	case allocB:
		return RegB, true
	case allocC:
		return RegC, true
	default:
		return 0, false
	}
}

// prologueClobbersBC reports whether the function's local zero-initialization prologue
// calls __z80_memzero (which clobbers BC before block 0 executes).
func (fc *funcCodegen) prologueClobbersBC() bool {
	if fc.hasRetPtr {
		return true
	}
	var totalLocalBytes uint32
	for i, loc := range fc.fn.Locals {
		if !fc.usedLocal[i] {
			continue
		}
		sz := loc.Type.Size
		if sz == 0 {
			sz = 1
		}
		totalLocalBytes += sz
	}
	return totalLocalBytes > 6
}

// instrClobbersBC reports whether emitting instruction v can clobber B or C internally.
// Because BC is callee-saved across all compiled Go functions (and hw/z80 intrinsics never
// touch BC), values whose live ranges do NOT cross or feed a BC-clobbering instruction can
// safely live in B, C, or BC even in functions that contain LDIR/MemZero/shifts!
func (fc *funcCodegen) instrClobbersBC(v *ir.Value) bool {
	if v == nil || fc.valRemat[v.ID] || fc.fusedCmp[v.ID] || fc.fusedNot[v.ID] || isStaticBoundsCheckEliminated(v) {
		return false
	}
	if v.Type != nil && z80ValSize(v.Type) == 4 {
		return true
	}
	switch v.Op {
	case ir.OpMemCopy:
		return v.AuxInt > 4
	case ir.OpMemCopyDyn:
		return true
	case ir.OpMemZero:
		return v.AuxInt > 0
	case ir.OpIndexPtr:
		return v.Args[1].Op != ir.OpConstInt && !canEmitMulHLConst(uint16(v.AuxInt))
	case ir.OpLoad:
		return z80ValSize(v.Type) == 4
	case ir.OpStore:
		return z80ValSize(v.Args[1].Type) == 4
	case ir.OpAdd, ir.OpSub, ir.OpAnd, ir.OpOr, ir.OpXor:
		return z80ValSize(v.Type) == 4
	case ir.OpMul:
		sz := z80ValSize(v.Type)
		if sz == 4 {
			return true
		}
		lhs, rhs := v.Args[0], v.Args[1]
		if lhs.Op == ir.OpConstInt && rhs.Op != ir.OpConstInt {
			rhs = lhs
		}
		if rhs.Op != ir.OpConstInt {
			return true
		}
		k := uint16(rhs.AuxInt)
		if sz == 1 {
			k &= 0xFF
		}
		return !canEmitMulHLConst(k)
	case ir.OpDiv, ir.OpMod:
		return true
	case ir.OpNeg:
		return z80ValSize(v.Type) == 4
	case ir.OpShl, ir.OpShr, ir.OpSar:
		sz := z80ValSize(v.Type)
		if sz == 4 || v.Args[1].Op != ir.OpConstInt {
			return true
		}
		cnt := int(v.Args[1].AuxInt)
		if sz == 2 && cnt > 0 {
			ok := (v.Op == ir.OpShr && cnt >= 8 && cnt <= 11) ||
				(v.Op == ir.OpShl && ((cnt >= 8 && cnt <= 11) || cnt <= 7)) ||
				cnt <= 4
			return !ok
		}
		return false
	case ir.OpCmp:
		return z80ValSize(v.Args[0].Type) == 4
	case ir.OpCall:
		if z80HWIntrinsic(v.AuxSymbol) != "" {
			return false
		}
		if fc.fastCall[v.AuxSymbol] {
			return false
		}
		return len(v.Args) > 0 || (v.Type != nil && v.Type.Kind == ir.TypeTuple)
	case ir.OpCallIndirect:
		return len(v.Args) > 1 || (v.Type != nil && v.Type.Kind == ir.TypeTuple)
	}
	return false
}

func (fc *funcCodegen) termClobbersBC(bt ir.Terminator) bool {
	if bt.Kind == ir.TermSwitch && bt.Tag != nil && z80ValSize(bt.Tag.Type) == 4 {
		return true
	}
	if bt.Kind == ir.TermIf && bt.Cond != nil && fc.fusedCmp[bt.Cond.ID] &&
		len(bt.Cond.Args) >= 1 && z80ValSize(bt.Cond.Args[0].Type) == 4 {
		return true
	}
	return false
}

// valReg returns the 8-bit register (RegB or RegC) holding v, if register-allocated.
func (fc *funcCodegen) valReg(v *ir.Value) (Reg8, bool) {
	if v == nil || fc.forwarded[v.ID] {
		return 0, false
	}
	if v.Op == ir.OpParam {
		idx := int(v.AuxInt)
		if idx >= 0 && idx < len(fc.paramReg) {
			return fc.paramReg[idx].reg8()
		}
		return 0, false
	}
	return fc.valRegMap[v.ID].reg8()
}

// isRegBC reports whether v is a 16-bit value register-allocated to BC.
func (fc *funcCodegen) isRegBC(v *ir.Value) bool {
	if v == nil || fc.forwarded[v.ID] {
		return false
	}
	if v.Op == ir.OpParam {
		idx := int(v.AuxInt)
		return idx >= 0 && idx < len(fc.paramReg) && fc.paramReg[idx] == allocBC
	}
	return fc.valRegMap[v.ID] == allocBC
}

// allocRegsAndCoalesce runs exact block-level liveness, interference construction,
// and Union-Find SSA phi coalescing across all 1-byte and 2-byte SSA values & block params.
// When allowBCReg is true, it assigns the hottest coalesced classes to callee-saved
// RegB/RegC (or RegBC). All remaining coalesced SSA classes are returned via slotClasses
// so the frame allocator assigns one shared IX slot per non-interfering class, eliminating
// redundant stack-to-stack copies on if/else/switch/loop block edges!
type coalescedSlotClass struct {
	rep       int
	size      int
	members   []int
	adjReps   map[int]bool
	prefParam int // fastcall param index to share slot with (-1 if none)
}

func (fc *funcCodegen) allocRegsAndCoalesce(paramAddrTaken []bool, allowBCReg bool) []coalescedSlotClass {
	fn := fc.fn
	if len(fn.Blocks) == 0 {
		return nil
	}

	// Scan per-instruction and prologue BC clobbers unconditionally so fc.bodyClobbersBC
	// (and thus caller-saved PUSH BC / POP BC) is always exact even when candSize is empty.
	proClobBC := fc.prologueClobbersBC()
	if proClobBC {
		fc.bodyClobbersBC = true
	}
	blkTermClobBC := make([]bool, len(fn.Blocks))
	for bi, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		for _, v := range blk.Instrs {
			if fc.instrClobbersBC(v) {
				fc.bodyClobbersBC = true
			}
		}
		if fc.termClobbersBC(fc.blockTerm(blk)) {
			blkTermClobBC[bi] = true
			fc.bodyClobbersBC = true
		}
	}

	// Canonical node IDs:
	//   >= 0      : SSA value / block param ID
	//   -1 - pIdx : fastcall function parameter pIdx (only when allowBCReg && isFastCall)
	candSize := make(map[int]int)
	candScore := make(map[int]int)
	nodeIsBlockParam := make(map[int]bool)
	bcForbidden := make(map[int]bool)

	if fc.isFastCall {
		for i, p := range fn.Params {
			if paramAddrTaken[i] {
				continue
			}
			sz := z80ValSize(p.Type)
			if sz == 1 || sz == 2 {
				candSize[-1-i] = sz
				if proClobBC {
					bcForbidden[-1-i] = true
				}
			}
		}
	}

	blkIdx := make(map[*ir.BasicBlock]int, len(fn.Blocks))
	for i, blk := range fn.Blocks {
		blkIdx[blk] = i
	}
	type edge struct {
		target   *ir.BasicBlock
		args     []*ir.Value
		isBack   bool
		fromLoop bool
	}
	blkEdges := make([][]edge, len(fn.Blocks))
	preds := make([][]int, len(fn.Blocks))
	for i, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		t := fc.blockTerm(blk)
		addEdge := func(tgt *ir.BasicBlock, args []*ir.Value) {
			if tgt == nil {
				return
			}
			ti := blkIdx[tgt]
			blkEdges[i] = append(blkEdges[i], edge{target: tgt, args: args})
			preds[ti] = append(preds[ti], i)
		}
		switch t.Kind {
		case ir.TermJump:
			addEdge(t.Target, t.Args)
		case ir.TermIf:
			addEdge(t.Then, t.ThenArgs)
			addEdge(t.Else, t.ElseArgs)
		case ir.TermSwitch:
			for _, c := range t.Cases {
				addEdge(c.Target, c.Args)
			}
			addEdge(t.Default, t.DefaultArgs)
		}
	}

	// Exact DFS back-edge & natural-loop detection (independent of fn.Blocks ordering).
	inLoop := make([]bool, len(fn.Blocks))
	isLoopHeader := make([]bool, len(fn.Blocks))
	dfsState := make([]uint8, len(fn.Blocks))
	var dfs func(u int)
	dfs = func(u int) {
		dfsState[u] = 1
		for ei := range blkEdges[u] {
			v := blkIdx[blkEdges[u][ei].target]
			switch dfsState[v] {
			case 1:
				blkEdges[u][ei].isBack = true
				isLoopHeader[v] = true
				inLoop[v] = true
				vis := make([]bool, len(fn.Blocks))
				vis[v] = true
				if !vis[u] {
					vis[u] = true
					inLoop[u] = true
					stack := []int{u}
					for len(stack) > 0 {
						cur := stack[len(stack)-1]
						stack = stack[:len(stack)-1]
						for _, p := range preds[cur] {
							if !vis[p] {
								vis[p] = true
								inLoop[p] = true
								stack = append(stack, p)
							}
						}
					}
				}
			case 0:
				dfs(v)
			}
		}
		dfsState[u] = 2
	}
	dfs(0)
	for i := range blkEdges {
		for ei := range blkEdges[i] {
			blkEdges[i][ei].fromLoop = inLoop[i]
		}
	}

	// Register all 1-byte and 2-byte SSA values and block params.
	for _, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		for _, bp := range blk.Params {
			if fc.forwarded[bp.ID] {
				continue
			}
			sz := z80ValSize(bp.Type)
			if sz == 1 || sz == 2 {
				candSize[bp.ID] = sz
				nodeIsBlockParam[bp.ID] = true
			}
		}
		for _, v := range blk.Instrs {
			if fc.valRemat[v.ID] || fc.fusedCmp[v.ID] || fc.fusedNot[v.ID] || fc.forwarded[v.ID] || fc.deadVal[v.ID] ||
				v.Type == nil || v.Type.Kind == ir.TypeVoid || v.Type.Kind == ir.TypeTuple {
				continue
			}
			sz := z80ValSize(v.Type)
			if sz == 1 || sz == 2 {
				candSize[v.ID] = sz
			}
		}
	}
	if len(candSize) == 0 {
		return nil
	}

	var collectUses func(v *ir.Value, out map[int]bool)
	collectUses = func(v *ir.Value, out map[int]bool) {
		if v == nil {
			return
		}
		if v.Op == ir.OpParam && !fc.forwarded[v.ID] {
			nid := -1 - int(v.AuxInt)
			if candSize[nid] > 0 {
				out[nid] = true
			}
			return
		}
		if fc.forwarded[v.ID] {
			// Forwarded values are computed by their own (immediately preceding) instruction,
			// which records its operand uses there; the consumer only reads A/HL.
			return
		}
		if fc.valRemat[v.ID] || fc.fusedCmp[v.ID] || fc.fusedNot[v.ID] {
			for _, a := range v.Args {
				collectUses(a, out)
			}
			return
		}
		if candSize[v.ID] > 0 {
			out[v.ID] = true
		}
	}

	type instrInfo struct {
		def        int
		uses       []int
		clobbersBC bool
	}
	const noDef = -999999
	blkInstrs := make([][]instrInfo, len(fn.Blocks))
	blkTermUses := make([][]int, len(fn.Blocks))
	edgeArgUses := make([][][]int, len(fn.Blocks))

	for bi, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		w := 1
		if inLoop[bi] {
			w = 8
		}
		var usedInHdr map[int]bool
		if isLoopHeader[bi] {
			usedInHdr = make(map[int]bool)
		}
		for _, v := range blk.Instrs {
			if fc.valRemat[v.ID] || fc.fusedCmp[v.ID] || fc.fusedNot[v.ID] || isStaticBoundsCheckEliminated(v) {
				continue
			}
			uSet := make(map[int]bool)
			for _, a := range v.Args {
				collectUses(a, uSet)
			}
			uses := make([]int, 0, len(uSet))
			for u := range uSet {
				uses = append(uses, u)
				candScore[u] += w
				if usedInHdr != nil {
					usedInHdr[u] = true
				}
			}
			def := noDef
			if candSize[v.ID] > 0 {
				def = v.ID
				candScore[def] += w
			}
			blkInstrs[bi] = append(blkInstrs[bi], instrInfo{def: def, uses: uses, clobbersBC: fc.instrClobbersBC(v)})
		}
		tSet := make(map[int]bool)
		t := fc.blockTerm(blk)
		collectUses(t.Cond, tSet)
		collectUses(t.Tag, tSet)
		for _, r := range t.Results {
			collectUses(r, tSet)
		}
		for u := range tSet {
			blkTermUses[bi] = append(blkTermUses[bi], u)
			candScore[u] += w
			if usedInHdr != nil {
				usedInHdr[u] = true
			}
		}
		if usedInHdr != nil {
			for _, bp := range blk.Params {
				if candSize[bp.ID] > 0 && usedInHdr[bp.ID] {
					candScore[bp.ID] += 100
				}
			}
		}
		edgeArgUses[bi] = make([][]int, len(blkEdges[bi]))
		for ei, e := range blkEdges[bi] {
			eSet := make(map[int]bool)
			for _, a := range e.args {
				collectUses(a, eSet)
			}
			for u := range eSet {
				edgeArgUses[bi][ei] = append(edgeArgUses[bi][ei], u)
				// Score fastcall params (which may only feed a loop header param) so they coalesce cleanly.
				if u < 0 {
					candScore[u] += w
				}
			}
		}
	}

	// Exact backward liveness fixpoint.
	liveIn := make([]map[int]bool, len(fn.Blocks))
	liveOut := make([]map[int]bool, len(fn.Blocks))
	for i := range fn.Blocks {
		liveIn[i] = make(map[int]bool)
		liveOut[i] = make(map[int]bool)
	}
	for changed := true; changed; {
		changed = false
		for bi := len(fn.Blocks) - 1; bi >= 0; bi-- {
			out := make(map[int]bool)
			for ei, e := range blkEdges[bi] {
				si := blkIdx[e.target]
				succParams := make(map[int]bool, len(e.target.Params))
				for _, sp := range e.target.Params {
					succParams[sp.ID] = true
				}
				for n := range liveIn[si] {
					if !succParams[n] {
						out[n] = true
					}
				}
				for _, u := range edgeArgUses[bi][ei] {
					out[u] = true
				}
			}
			liveOut[bi] = out

			cur := make(map[int]bool, len(out))
			for n := range out {
				cur[n] = true
			}
			for _, u := range blkTermUses[bi] {
				cur[u] = true
			}
			for ii := len(blkInstrs[bi]) - 1; ii >= 0; ii-- {
				ins := blkInstrs[bi][ii]
				if ins.def != noDef {
					delete(cur, ins.def)
				}
				for _, u := range ins.uses {
					cur[u] = true
				}
			}
			if len(cur) != len(liveIn[bi]) {
				liveIn[bi] = cur
				changed = true
			} else {
				for n := range cur {
					if !liveIn[bi][n] {
						liveIn[bi] = cur
						changed = true
						break
					}
				}
			}
		}
	}

	// Build symmetric interference graph over all candidates.
	adj := make(map[int]map[int]bool, len(candSize))
	addInterf := func(a, b int) {
		if a == b || candSize[a] == 0 || candSize[b] == 0 {
			return
		}
		if adj[a] == nil {
			adj[a] = make(map[int]bool)
		}
		if adj[b] == nil {
			adj[b] = make(map[int]bool)
		}
		adj[a][b] = true
		adj[b][a] = true
	}

	var entryParams []int
	if fc.isFastCall {
		for i := range fn.Params {
			nid := -1 - i
			if candSize[nid] > 0 {
				entryParams = append(entryParams, nid)
			}
		}
	}
	for i := 0; i < len(entryParams); i++ {
		for j := i + 1; j < len(entryParams); j++ {
			addInterf(entryParams[i], entryParams[j])
		}
		for n := range liveIn[0] {
			addInterf(entryParams[i], n)
		}
	}

	for bi, blk := range fn.Blocks {
		for _, e := range blkEdges[bi] {
			si := blkIdx[e.target]
			sParams := e.target.Params
			succParamSet := make(map[int]bool, len(sParams))
			for _, sp := range sParams {
				succParamSet[sp.ID] = true
			}
			for pi, sp := range sParams {
				if candSize[sp.ID] == 0 {
					continue
				}
				for pj := pi + 1; pj < len(sParams); pj++ {
					addInterf(sp.ID, sParams[pj].ID)
				}
				for n := range liveIn[si] {
					if !succParamSet[n] {
						addInterf(sp.ID, n)
					}
				}
				for ai, a := range e.args {
					if ai == pi {
						continue
					}
					uSet := make(map[int]bool)
					collectUses(a, uSet)
					for u := range uSet {
						addInterf(sp.ID, u)
					}
				}
			}
		}

		cur := make(map[int]bool, len(liveOut[bi]))
		for n := range liveOut[bi] {
			cur[n] = true
		}
		for _, u := range blkTermUses[bi] {
			cur[u] = true
		}
		if blkTermClobBC[bi] {
			for n := range cur {
				bcForbidden[n] = true
			}
		}
		for ii := len(blkInstrs[bi]) - 1; ii >= 0; ii-- {
			ins := blkInstrs[bi][ii]
			if ins.def != noDef {
				for n := range cur {
					addInterf(ins.def, n)
				}
				delete(cur, ins.def)
			}
			if ins.clobbersBC {
				for n := range cur {
					bcForbidden[n] = true
				}
				for _, u := range ins.uses {
					bcForbidden[u] = true
				}
			}
			for _, u := range ins.uses {
				cur[u] = true
			}
		}
		for pi, bp := range blk.Params {
			if candSize[bp.ID] == 0 {
				continue
			}
			for pj := pi + 1; pj < len(blk.Params); pj++ {
				addInterf(bp.ID, blk.Params[pj].ID)
			}
			for n := range cur {
				addInterf(bp.ID, n)
			}
		}
	}

	// Union-Find SSA phi coalescing over non-param SSA nodes (node >= 0).
	// Merging non-interfering (arg -> blockParam) pairs collapses chains of if/else/switch/loop
	// block parameters into ONE shared register or stack slot, eliminating stack-to-stack copies!
	parent := make(map[int]int, len(candSize))
	members := make(map[int][]int, len(candSize))
	for n := range candSize {
		parent[n] = n
		members[n] = []int{n}
	}
	find := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	mergeNodes := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra == rb || ra < 0 || rb < 0 || candSize[ra] != candSize[rb] {
			return
		}
		if adj[ra][rb] {
			return
		}
		if ra > rb {
			ra, rb = rb, ra
		}
		parent[rb] = ra
		members[ra] = append(members[ra], members[rb]...)
		delete(members, rb)
		candScore[ra] += candScore[rb]
		if nodeIsBlockParam[rb] {
			nodeIsBlockParam[ra] = true
		}
		if bcForbidden[rb] {
			bcForbidden[ra] = true
		}
		if adj[ra] == nil {
			adj[ra] = make(map[int]bool)
		}
		for nb := range adj[rb] {
			rnb := find(nb)
			if rnb != ra {
				adj[ra][rnb] = true
				if adj[rnb] == nil {
					adj[rnb] = make(map[int]bool)
				}
				adj[rnb][ra] = true
			}
			delete(adj[nb], rb)
		}
		delete(adj, rb)
	}

	type movePair struct {
		dst    int
		src    int
		weight int
	}
	var moves []movePair
	for bi := range fn.Blocks {
		for _, e := range blkEdges[bi] {
			w := 1
			if e.isBack {
				w = 32
			} else if e.fromLoop {
				w = 8
			}
			for pi, sp := range e.target.Params {
				if pi >= len(e.args) {
					break
				}
				a := e.args[pi]
				if a == nil || fc.forwarded[a.ID] || a.Op == ir.OpParam || fc.valRemat[a.ID] {
					continue
				}
				if candSize[sp.ID] > 0 && candSize[a.ID] == candSize[sp.ID] {
					moves = append(moves, movePair{dst: sp.ID, src: a.ID, weight: w})
				}
			}
		}
	}
	sort.Slice(moves, func(i, j int) bool {
		if moves[i].weight != moves[j].weight {
			return moves[i].weight > moves[j].weight
		}
		if moves[i].dst != moves[j].dst {
			return moves[i].dst < moves[j].dst
		}
		return moves[i].src < moves[j].src
	})
	for _, m := range moves {
		mergeNodes(m.dst, m.src)
	}

	// Build coalescing preferences between fastcall params (<0) and coalesced classes
	// (used both for BC regalloc and for spilled fastcall param slot sharing!).
	paramCoal := make(map[int][]int)
	if fc.isFastCall {
		for bi := range fn.Blocks {
			for _, e := range blkEdges[bi] {
				for pi, sp := range e.target.Params {
					if pi >= len(e.args) {
						break
					}
					a := e.args[pi]
					if a != nil && a.Op == ir.OpParam && !fc.forwarded[a.ID] {
						pn := -1 - int(a.AuxInt)
						rs := find(sp.ID)
						if candSize[pn] > 0 && candSize[pn] == candSize[rs] && !adj[pn][rs] {
							paramCoal[rs] = append(paramCoal[rs], pn)
							paramCoal[pn] = append(paramCoal[pn], rs)
						}
					}
				}
			}
		}
	}

	// Assign RegB / RegC / RegBC to the hottest coalesced classes when allowBCReg is true.
	regAssigned := make(map[int]bool)
	if allowBCReg {
		var reps1 []int
		var reps2 []int
		for r := range members {
			if bcForbidden[r] {
				continue
			}
			sc := candScore[r]
			if sc == 0 {
				continue
			}
			if sc < 2 && !nodeIsBlockParam[r] && r >= 0 {
				continue
			}
			if candSize[r] == 1 {
				reps1 = append(reps1, r)
			} else if candSize[r] == 2 && (sc >= 2 || nodeIsBlockParam[r]) {
				reps2 = append(reps2, r)
			}
		}
		sort.Slice(reps1, func(i, j int) bool {
			if candScore[reps1[i]] != candScore[reps1[j]] {
				return candScore[reps1[i]] > candScore[reps1[j]]
			}
			return reps1[i] < reps1[j]
		})
		sort.Slice(reps2, func(i, j int) bool {
			if candScore[reps2[i]] != candScore[reps2[j]] {
				return candScore[reps2[i]] > candScore[reps2[j]]
			}
			return reps2[i] < reps2[j]
		})

		colorA := make(map[int]allocColor)
		scoreA := 0
		for _, r := range reps1 {
			usedB, usedC := false, false
			for nb := range adj[r] {
				switch colorA[find(nb)] {
				case allocB:
					usedB = true
				case allocC:
					usedC = true
				}
			}
			if usedB && usedC {
				continue
			}
			var pref allocColor
			for _, partner := range paramCoal[r] {
				if cr := colorA[find(partner)]; cr == allocB || cr == allocC {
					if (cr == allocB && !usedB) || (cr == allocC && !usedC) {
						pref = cr
						break
					}
				}
			}
			if pref != allocNone {
				colorA[r] = pref
			} else if !usedB {
				colorA[r] = allocB
			} else {
				colorA[r] = allocC
			}
			scoreA += candScore[r]
		}

		colorB := make(map[int]allocColor)
		scoreB := 0
		if len(reps2) > 0 {
			for _, r := range reps2 {
				busy := false
				for nb := range adj[r] {
					if colorB[find(nb)] != allocNone {
						busy = true
						break
					}
				}
				if busy {
					continue
				}
				colorB[r] = allocBC
				scoreB += candScore[r] * 2
			}
			for _, r := range reps1 {
				usedB, usedC := false, false
				for nb := range adj[r] {
					switch colorB[find(nb)] {
					case allocBC:
						usedB, usedC = true, true
					case allocB:
						usedB = true
					case allocC:
						usedC = true
					}
				}
				if usedB && usedC {
					continue
				}
				var pref allocColor
				for _, partner := range paramCoal[r] {
					if cr := colorB[find(partner)]; cr == allocB || cr == allocC {
						if (cr == allocB && !usedB) || (cr == allocC && !usedC) {
							pref = cr
							break
						}
					}
				}
				if pref != allocNone {
					colorB[r] = pref
				} else if !usedB {
					colorB[r] = allocB
				} else {
					colorB[r] = allocC
				}
				scoreB += candScore[r]
			}
		}

		chosen := colorA
		bestScore := scoreA
		if scoreB > scoreA {
			chosen = colorB
			bestScore = scoreB
		}
		if len(chosen) > 0 && (bestScore >= 3 || len(chosen) == len(reps1)+len(reps2)) {
			for rep, col := range chosen {
				regAssigned[rep] = true
				for _, m := range members[rep] {
					if m < 0 {
						fc.paramReg[-1-m] = col
					} else {
						fc.valRegMap[m] = col
					}
				}
			}
			fc.hasRegAlloc = true
		}
	}

	// Return remaining non-param, non-register coalesced SSA classes for shared stack-slot coloring.
	var slotClasses []coalescedSlotClass
	for rep, mems := range members {
		if rep < 0 || regAssigned[rep] {
			continue
		}
		aReps := make(map[int]bool)
		for nb := range adj[rep] {
			rnb := find(nb)
			if rnb >= 0 && rnb != rep && !regAssigned[rnb] {
				aReps[rnb] = true
			}
		}
		prefParam := -1
		if fc.isFastCall {
			for _, partner := range paramCoal[rep] {
				if partner < 0 && !regAssigned[partner] && !adj[partner][rep] {
					prefParam = -1 - partner
					break
				}
			}
		}
		slotClasses = append(slotClasses, coalescedSlotClass{
			rep:       rep,
			size:      candSize[rep],
			members:   mems,
			adjReps:   aReps,
			prefParam: prefParam,
		})
	}
	sort.Slice(slotClasses, func(i, j int) bool {
		if slotClasses[i].size != slotClasses[j].size {
			return slotClasses[i].size < slotClasses[j].size
		}
		return slotClasses[i].rep < slotClasses[j].rep
	})
	return slotClasses
}
