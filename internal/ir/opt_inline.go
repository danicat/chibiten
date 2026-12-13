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

import (
	"fmt"
	"strings"
)

func inlineTinyHelpers(unit *CPUUnit) bool {
	funcMap := make(map[string]*Func, len(unit.Funcs))
	protected := make(map[*Func]bool)
	if unit.Entry != nil {
		protected[unit.Entry] = true
	}
	for _, f := range unit.InitFuncs {
		protected[f] = true
	}
	for _, f := range unit.Funcs {
		funcMap[f.Name] = f
		if f.Name == "main.main" || strings.HasSuffix(f.Name, ".main") ||
			strings.HasSuffix(f.Name, ").Draw") ||
			strings.HasSuffix(f.Name, ").Update") ||
			strings.HasSuffix(f.Name, ").Layout") ||
			f.Name == unit.HBlankSymbol ||
			strings.HasSuffix(f.Name, "/internal/hal/md.EnableHInt") ||
			strings.HasSuffix(f.Name, "/internal/hal/md.ArmHBlankFrame") {
			protected[f] = true
		}
	}

	// Build call graph edges for recursion detection and count static call sites.
	calleesOf := make(map[*Func][]*Func, len(unit.Funcs))
	callCount := make(map[*Func]int, len(unit.Funcs))
	for _, f := range unit.Funcs {
		seen := make(map[*Func]bool)
		for _, b := range f.Blocks {
			for _, v := range b.Instrs {
				switch v.Op {
				case OpCall:
					if c := funcMap[v.AuxSymbol]; c != nil {
						callCount[c]++
						if !seen[c] {
							seen[c] = true
							calleesOf[f] = append(calleesOf[f], c)
						}
					}
				case OpAddrFunc:
					if c := funcMap[v.AuxSymbol]; c != nil {
						callCount[c] += 2
					}
				}
			}
		}
	}
	for _, g := range unit.Globals {
		if g == nil {
			continue
		}
		for _, rel := range g.Relocs {
			if c := funcMap[rel.Target]; c != nil {
				callCount[c] += 2
			}
		}
	}
	for _, r := range unit.Rodata {
		if r == nil {
			continue
		}
		for _, rel := range r.Relocs {
			if c := funcMap[rel.Target]; c != nil {
				callCount[c] += 2
			}
		}
	}
	canReach := func(start, target *Func) bool {
		if start == nil || target == nil {
			return false
		}
		visited := make(map[*Func]bool)
		stack := append([]*Func(nil), calleesOf[start]...)
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if cur == target {
				return true
			}
			if visited[cur] {
				continue
			}
			visited[cur] = true
			stack = append(stack, calleesOf[cur]...)
		}
		return false
	}

	inlinedAny := false
	for _, caller := range unit.Funcs {
		if inlineIntoFunc(caller, funcMap, protected, callCount, canReach, unit.OptimizeForSize) {
			inlinedAny = true
		}
	}
	return inlinedAny
}

func hasCFGCycle(fn *Func) bool {
	if len(fn.Blocks) <= 1 {
		return false
	}
	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)
	state := make(map[*BasicBlock]int, len(fn.Blocks))
	var dfs func(*BasicBlock) bool
	dfs = func(b *BasicBlock) bool {
		state[b] = visiting
		for _, s := range blockSuccessors(b) {
			if s == nil {
				continue
			}
			if state[s] == visiting {
				return true
			}
			if state[s] == unvisited && dfs(s) {
				return true
			}
		}
		state[b] = done
		return false
	}
	return dfs(fn.Blocks[0])
}

func countFuncInstrs(fn *Func) int {
	n := 0
	for _, b := range fn.Blocks {
		n += len(b.Instrs)
	}
	return n
}

func inlineCandidateCost(fn *Func, caller *Func, protected map[*Func]bool, callCount map[*Func]int, canReach func(*Func, *Func) bool, optSize bool) (int, bool) {
	if fn == nil || fn == caller || protected[fn] || len(fn.Blocks) == 0 {
		return 0, false
	}
	if canReach(fn, caller) || canReach(fn, fn) {
		return 0, false
	}
	if len(fn.Blocks) > 64 || len(fn.Results) > 1 {
		return 0, false
	}
	for _, p := range fn.Params {
		if p.Type != nil && p.Type.IsAggregate() {
			return 0, false
		}
	}
	if hasCFGCycle(fn) || !calleeValuesClosed(fn) {
		return 0, false
	}
	hotCost := 0
	for _, b := range fn.Blocks {
		isTrapBlk := b.Term.Kind == TermTrap
		for _, v := range b.Instrs {
			if v.Op == OpCallIndirect || v.Op == OpParamAddr {
				return 0, false
			}
			if v.Op == OpCall && v.AuxSymbol == fn.Name {
				return 0, false
			}
			if isTrapBlk || v.Op == OpConstInt || v.Op == OpCopy || v.Op == OpParam || v.Op == OpConvert {
				continue
			}
			hotCost++
		}
	}
	calls := callCount[fn]
	var eligible bool
	if optSize {
		// Size-optimized (-Os) mode for tight RAM-resident layouts (e.g. Sega CD 64 KB WRAM):
		// only inline single-use functions (net smaller) or tiny 1-block accessors (<=4 ops).
		eligible = (calls == 1 && hotCost <= 80 && len(fn.Blocks) <= 64) ||
			(hotCost <= 4 && len(fn.Blocks) == 1)
	} else {
		eligible = (hotCost <= 16 && len(fn.Blocks) <= 12) ||
			(calls == 1 && hotCost <= 80 && len(fn.Blocks) <= 64) ||
			(calls <= 3 && hotCost <= 36 && len(fn.Blocks) <= 12)
	}
	if !eligible {
		return 0, false
	}
	return hotCost, true
}

func inlineIntoFunc(caller *Func, funcMap map[string]*Func, protected map[*Func]bool, callCount map[*Func]int, canReach func(*Func, *Func) bool, optSize bool) bool {
	changed := false
	inlines := 0
	const maxInlinesPerFunc = 64
	const maxCallerInstrs = 1500
	callerInstrs := countFuncInstrs(caller)

	for inlines < maxInlinesPerFunc {
		didInline := false
		for bi := 0; bi < len(caller.Blocks) && !didInline; bi++ {
			b := caller.Blocks[bi]
			for ii := 0; ii < len(b.Instrs); ii++ {
				call := b.Instrs[ii]
				if call.Op != OpCall {
					continue
				}
				callee := funcMap[call.AuxSymbol]
				cost, ok := inlineCandidateCost(callee, caller, protected, callCount, canReach, optSize)
				if !ok {
					continue
				}
				// Bloat guard: tiny helpers (<= 12 ops) always inline up to maxInlinesPerFunc;
				// larger helpers stop once caller exceeds maxCallerInstrs.
				if cost > 12 && callerInstrs+cost > maxCallerInstrs {
					continue
				}

				if len(callee.Blocks) == 1 && callee.Blocks[0].Term.Kind == TermRet {
					inlineSingleBlockCall(caller, b, ii, call, callee)
				} else {
					inlineMultiBlockCall(caller, b, ii, call, callee)
				}
				callerInstrs += cost
				changed = true
				didInline = true
				inlines++
				break
			}
		}
		if !didInline {
			break
		}
	}
	return changed
}

func inlineSingleBlockCall(caller *Func, b *BasicBlock, callIdx int, call *Value, callee *Func) {
	slotMap := make([]int, len(callee.Locals))
	for i, l := range callee.Locals {
		slotMap[i] = caller.AddLocal("inl_"+l.Name, l.Type)
	}
	valMap := make(map[*Value]*Value)

	cb := callee.Blocks[0]
	var cloned []*Value
	for _, v := range cb.Instrs {
		nv := cloneInstr(caller, b, v, call.Args, slotMap, valMap)
		cloned = append(cloned, nv)
	}

	var retRepl *Value
	if len(cb.Term.Results) == 1 {
		retRepl = mapVal(valMap, cb.Term.Results[0])
	}

	// Splice cloned instructions in place of call.
	tail := append([]*Value(nil), b.Instrs[callIdx+1:]...)
	b.Instrs = append(b.Instrs[:callIdx], cloned...)
	b.Instrs = append(b.Instrs, tail...)

	if retRepl != nil {
		replaceAllUses(caller, map[*Value]*Value{call: retRepl})
	}
}

func inlineMultiBlockCall(caller *Func, b *BasicBlock, callIdx int, call *Value, callee *Func) {
	slotMap := make([]int, len(callee.Locals))
	for i, l := range callee.Locals {
		slotMap[i] = caller.AddLocal("inl_"+l.Name, l.Type)
	}

	tailInstrs := append([]*Value(nil), b.Instrs[callIdx+1:]...)
	tailTerm := b.Term
	b.Instrs = b.Instrs[:callIdx]

	// Allocate cloned blocks and values before wiring operands/terminators so out-of-order
	// basic blocks (e.g. from prior inlining or critical-edge splitting) always map cleanly.
	blkMap := make(map[*BasicBlock]*BasicBlock, len(callee.Blocks))
	valMap := make(map[*Value]*Value)
	for _, cb := range callee.Blocks {
		nb := caller.NewBlock("inl_" + cb.Label)
		blkMap[cb] = nb
		for _, p := range cb.Params {
			np := nb.NewParam(p.Type)
			valMap[p] = np
		}
		for _, v := range cb.Instrs {
			caller.NextValID++
			nv := &Value{
				ID:        caller.NextValID,
				Op:        v.Op,
				Type:      v.Type,
				AuxInt:    v.AuxInt,
				AuxCond:   v.AuxCond,
				AuxSymbol: v.AuxSymbol,
				AuxWords:  append([]uint16(nil), v.AuxWords...),
				Block:     nb,
				Pos:       v.Pos,
			}
			valMap[v] = nv
			nb.Instrs = append(nb.Instrs, nv)
		}
	}

	contBlk := caller.NewBlock("inl_cont")
	contBlk.Instrs = tailInstrs
	for _, v := range contBlk.Instrs {
		v.Block = contBlk
	}
	contBlk.Term = tailTerm

	var retParam *Value
	if len(callee.Results) == 1 {
		retParam = contBlk.NewParam(callee.Results[0])
	}

	for _, cb := range callee.Blocks {
		nb := blkMap[cb]
		for i, v := range cb.Instrs {
			wireClonedInstr(nb.Instrs[i], v, call.Args, slotMap, valMap)
		}
		nb.Term = cloneTerm(cb.Term, blkMap, valMap, contBlk)
	}

	b.Term = Terminator{Kind: TermJump, Target: blkMap[callee.Blocks[0]]}

	if retParam != nil {
		replaceAllUses(caller, map[*Value]*Value{call: retParam})
	}
}

func cloneInstr(caller *Func, targetBlk *BasicBlock, v *Value, callArgs []*Value, slotMap []int, valMap map[*Value]*Value) *Value {
	caller.NextValID++
	nv := &Value{
		ID:        caller.NextValID,
		Op:        v.Op,
		Type:      v.Type,
		AuxInt:    v.AuxInt,
		AuxCond:   v.AuxCond,
		AuxSymbol: v.AuxSymbol,
		AuxWords:  append([]uint16(nil), v.AuxWords...),
		Block:     targetBlk,
		Pos:       v.Pos,
	}
	wireClonedInstr(nv, v, callArgs, slotMap, valMap)
	valMap[v] = nv
	return nv
}

func wireClonedInstr(nv, v *Value, callArgs []*Value, slotMap []int, valMap map[*Value]*Value) {
	switch v.Op {
	case OpParam:
		nv.Op = OpCopy
		nv.AuxInt = 0
		nv.Args = []*Value{callArgs[v.AuxInt]}
	case OpAddrLocal:
		nv.AuxInt = int64(slotMap[v.AuxInt])
	default:
		if len(v.Args) > 0 {
			nv.Args = make([]*Value, len(v.Args))
			for i, a := range v.Args {
				nv.Args[i] = mapVal(valMap, a)
			}
		}
	}
}

func cloneTerm(t Terminator, blkMap map[*BasicBlock]*BasicBlock, valMap map[*Value]*Value, contBlk *BasicBlock) Terminator {
	out := Terminator{
		Kind:    t.Kind,
		TrapMsg: t.TrapMsg,
	}
	if t.Cond != nil {
		out.Cond = mapVal(valMap, t.Cond)
	}
	if t.Tag != nil {
		out.Tag = mapVal(valMap, t.Tag)
	}
	if t.Target != nil {
		out.Target = blkMap[t.Target]
	}
	if t.Then != nil {
		out.Then = blkMap[t.Then]
	}
	if t.Else != nil {
		out.Else = blkMap[t.Else]
	}
	if t.Default != nil {
		out.Default = blkMap[t.Default]
	}
	for _, a := range t.Args {
		out.Args = append(out.Args, mapVal(valMap, a))
	}
	for _, a := range t.ThenArgs {
		out.ThenArgs = append(out.ThenArgs, mapVal(valMap, a))
	}
	for _, a := range t.ElseArgs {
		out.ElseArgs = append(out.ElseArgs, mapVal(valMap, a))
	}
	for _, a := range t.DefaultArgs {
		out.DefaultArgs = append(out.DefaultArgs, mapVal(valMap, a))
	}
	for _, c := range t.Cases {
		nc := SwitchCase{
			Value:  c.Value,
			Target: blkMap[c.Target],
		}
		for _, a := range c.Args {
			nc.Args = append(nc.Args, mapVal(valMap, a))
		}
		out.Cases = append(out.Cases, nc)
	}
	if t.Kind == TermRet {
		out.Kind = TermJump
		out.Target = contBlk
		for _, r := range t.Results {
			out.Args = append(out.Args, mapVal(valMap, r))
		}
	}
	return out
}

func calleeValuesClosed(fn *Func) bool {
	defined := make(map[*Value]bool)
	for _, b := range fn.Blocks {
		for _, p := range b.Params {
			defined[p] = true
		}
		for _, v := range b.Instrs {
			defined[v] = true
		}
	}
	checkVal := func(v *Value) bool {
		return v == nil || defined[v]
	}
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpParam || v.Op == OpAddrLocal {
				continue
			}
			for _, a := range v.Args {
				if !checkVal(a) {
					return false
				}
			}
		}
		t := b.Term
		if !checkVal(t.Cond) || !checkVal(t.Tag) {
			return false
		}
		for _, a := range t.Args {
			if !checkVal(a) {
				return false
			}
		}
		for _, a := range t.ThenArgs {
			if !checkVal(a) {
				return false
			}
		}
		for _, a := range t.ElseArgs {
			if !checkVal(a) {
				return false
			}
		}
		for _, a := range t.DefaultArgs {
			if !checkVal(a) {
				return false
			}
		}
		for _, c := range t.Cases {
			for _, a := range c.Args {
				if !checkVal(a) {
					return false
				}
			}
		}
		for _, r := range t.Results {
			if !checkVal(r) {
				return false
			}
		}
	}
	return true
}

func mapVal(valMap map[*Value]*Value, v *Value) *Value {
	if v == nil {
		return nil
	}
	mapped, ok := valMap[v]
	if !ok {
		panic(fmt.Sprintf("ir: inline missing value mapping for %s (%s)", v.String(), v.Op.String()))
	}
	return mapped
}
