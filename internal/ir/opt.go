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

// OptimizeProgram runs all target-independent SSA optimization passes across
// every CPUUnit in prog.
func OptimizeProgram(prog *Program) error {
	if prog == nil {
		return fmt.Errorf("ir: cannot optimize nil Program")
	}
	for _, u := range prog.Units {
		if err := OptimizeUnit(u); err != nil {
			return err
		}
	}
	return nil
}

// OptimizeUnit runs constant folding, SSA local promotion, inlining of hot
// helpers, algebraic and power-of-2 strength reduction, copy propagation,
// dead-code elimination, and CFG cleanup on unit.
func OptimizeUnit(unit *CPUUnit) error {
	if unit == nil {
		return fmt.Errorf("ir: cannot optimize nil CPUUnit")
	}

	// Pre-inline simplification so helpers expose minimal IR op counts.
	for _, fn := range unit.Funcs {
		optimizeFunc(fn)
	}

	// Iteratively inline small hot helpers up to 4 rounds on M68k/SH2 so nested helpers
	// inline away call and stack frame overhead. Skip inlining on ArchZ80 where all code
	// shares 8 KB of Z80 RAM and call compactness is critical (-Os).
	if unit.Arch != ArchZ80 {
		for round := 0; round < 4; round++ {
			eliminateDeadFuncs(unit)
			if !inlineTinyHelpers(unit) {
				break
			}
			for _, fn := range unit.Funcs {
				optimizeFunc(fn)
			}
		}
	} else {
		eliminateDeadFuncs(unit)
	}

	// Iteratively fold scalar .bss globals that are never written non-zero,
	// re-optimize affected functions, and prune unreachable functions.
	for {
		changed := false
		if foldReadOnlyZeroGlobals(unit) {
			changed = true
			for _, fn := range unit.Funcs {
				optimizeFunc(fn)
			}
		}
		beforeFuncs := len(unit.Funcs)
		eliminateDeadFuncs(unit)
		if len(unit.Funcs) < beforeFuncs {
			changed = true
		}
		if !changed {
			break
		}
	}

	if unit.HBlankSymbol != "" && !isHBlankReferenced(unit) {
		unit.HBlankSymbol = ""
		eliminateDeadFuncs(unit)
	}

	if eliminateDeadGlobals(unit) {
		eliminateDeadFuncs(unit)
	}

	return LayoutUnit(unit)
}

// eliminateDeadFuncs drops functions unreachable from Entry, InitFuncs, or global function relocations.
func eliminateDeadFuncs(unit *CPUUnit) {
	if unit == nil || unit.Entry == nil {
		return
	}
	funcMap := make(map[string]*Func, len(unit.Funcs))
	for _, fn := range unit.Funcs {
		if fn != nil {
			funcMap[fn.Name] = fn
		}
	}

	reachable := make(map[*Func]bool, len(unit.Funcs))
	var queue []*Func
	mark := func(fn *Func) {
		if fn != nil && !reachable[fn] {
			reachable[fn] = true
			queue = append(queue, fn)
		}
	}

	mark(unit.Entry)
	if unit.HBlankSymbol != "" {
		mark(funcMap[unit.HBlankSymbol])
	}
	for _, initFn := range unit.InitFuncs {
		mark(initFn)
	}
	for _, g := range unit.Globals {
		if g == nil {
			continue
		}
		for _, rel := range g.Relocs {
			if fn, ok := funcMap[rel.Target]; ok {
				mark(fn)
			}
		}
	}
	for _, g := range unit.Rodata {
		if g == nil {
			continue
		}
		for _, rel := range g.Relocs {
			if fn, ok := funcMap[rel.Target]; ok {
				mark(fn)
			}
		}
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, b := range cur.Blocks {
			for _, v := range b.Instrs {
				if v.Op == OpCall || v.Op == OpAddrFunc {
					if callee, ok := funcMap[v.AuxSymbol]; ok {
						mark(callee)
					}
				}
			}
		}
	}

	if len(reachable) == len(unit.Funcs) {
		return
	}
	kept := make([]*Func, 0, len(reachable))
	for _, fn := range unit.Funcs {
		if reachable[fn] {
			kept = append(kept, fn)
		}
	}
	unit.Funcs = kept
}

// foldReadOnlyZeroGlobals folds .bss scalar globals whose address never escapes
// and that are only loaded or stored constant zero.
func foldReadOnlyZeroGlobals(unit *CPUUnit) bool {
	if unit == nil || len(unit.Globals) == 0 {
		return false
	}

	hasRelocRef := make(map[string]bool)
	for _, g := range unit.Globals {
		if g == nil {
			continue
		}
		for _, rel := range g.Relocs {
			hasRelocRef[rel.Target] = true
		}
	}
	for _, r := range unit.Rodata {
		if r == nil {
			continue
		}
		for _, rel := range r.Relocs {
			hasRelocRef[rel.Target] = true
		}
	}

	eligible := make(map[string]*Global)
	for _, g := range unit.Globals {
		if g == nil || g.ReadOnly || g.Type == nil || !g.Type.IsScalar() {
			continue
		}
		if g.Segment() != SegBSS || hasRelocRef[g.Name] {
			continue
		}
		eligible[g.Name] = g
	}
	if len(eligible) == 0 {
		return false
	}

	disqualified := make(map[string]bool)
	for _, fn := range unit.Funcs {
		if fn == nil {
			continue
		}
		addrVals := make(map[*Value]string)
		for _, b := range fn.Blocks {
			for _, v := range b.Instrs {
				if v.Op == OpAddrGlobal && eligible[v.AuxSymbol] != nil {
					addrVals[v] = v.AuxSymbol
				}
			}
		}
		if len(addrVals) == 0 {
			continue
		}
		for _, b := range fn.Blocks {
			for _, v := range b.Instrs {
				for argIdx, a := range v.Args {
					gName, ok := addrVals[a]
					if !ok || disqualified[gName] {
						continue
					}
					switch v.Op {
					case OpLoad:
						if argIdx == 0 && len(v.Args) == 1 && v.Type != nil && v.Type.IsScalar() && v.Type.Size <= eligible[gName].Type.Size {
							continue
						}
					case OpStore:
						if argIdx == 0 && len(v.Args) == 2 {
							stored := v.Args[1]
							if stored != nil && stored.Op == OpConstInt && stored.AuxInt == 0 && stored.Type != nil && stored.Type.IsScalar() {
								continue
							}
						}
					}
					disqualified[gName] = true
				}
			}
			for _, a := range termArgValues(&b.Term) {
				if gName, ok := addrVals[a]; ok {
					disqualified[gName] = true
				}
			}
		}
	}

	changed := false
	for _, fn := range unit.Funcs {
		if fn == nil {
			continue
		}
		for _, b := range fn.Blocks {
			kept := make([]*Value, 0, len(b.Instrs))
			for _, v := range b.Instrs {
				if v.Op == OpLoad && len(v.Args) == 1 && v.Args[0] != nil && v.Args[0].Op == OpAddrGlobal {
					gName := v.Args[0].AuxSymbol
					if eligible[gName] != nil && !disqualified[gName] {
						v.Op = OpConstInt
						v.Args = nil
						v.AuxInt = 0
						v.AuxSymbol = ""
						kept = append(kept, v)
						changed = true
						continue
					}
				}
				if v.Op == OpStore && len(v.Args) == 2 && v.Args[0] != nil && v.Args[0].Op == OpAddrGlobal {
					gName := v.Args[0].AuxSymbol
					if eligible[gName] != nil && !disqualified[gName] {
						changed = true
						continue
					}
				}
				kept = append(kept, v)
			}
			b.Instrs = kept
		}
	}
	return changed
}

func isHBlankReferenced(unit *CPUUnit) bool {
	if unit == nil || unit.HBlankSymbol == "" {
		return false
	}
	for _, fn := range unit.Funcs {
		if fn == nil || fn.Name == unit.HBlankSymbol {
			continue
		}
		for _, b := range fn.Blocks {
			for _, v := range b.Instrs {
				if v.Op == OpCall || v.Op == OpAddrFunc {
					if v.AuxSymbol == unit.HBlankSymbol ||
						strings.HasSuffix(v.AuxSymbol, "/internal/hal/md.EnableHInt") ||
						strings.HasSuffix(v.AuxSymbol, "/internal/hal/md.ArmHBlankFrame") {
						return true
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
			if rel.Target == unit.HBlankSymbol {
				return true
			}
		}
	}
	for _, r := range unit.Rodata {
		if r == nil {
			continue
		}
		for _, rel := range r.Relocs {
			if rel.Target == unit.HBlankSymbol {
				return true
			}
		}
	}
	return false
}

// eliminateDeadGlobals drops Globals unreachable from live Funcs, Rodata relocs,
// and transitive Global relocs.
func eliminateDeadGlobals(unit *CPUUnit) bool {
	if unit == nil || unit.Entry == nil {
		return false
	}
	changed := false

	// On ArchZ80 (8 KB RAM), also prune unreferenced .rodata globals so a Z80 entry
	// living inside a larger 68K game package never pulls 68K assets into Z80 RAM.
	if unit.Arch == ArchZ80 && len(unit.Rodata) > 0 {
		roMap := make(map[string]*Global, len(unit.Rodata))
		for _, r := range unit.Rodata {
			if r != nil {
				roMap[r.Name] = r
			}
		}
		liveRO := make(map[*Global]bool, len(unit.Rodata))
		var roQueue []*Global
		markRO := func(name string) {
			if g := roMap[name]; g != nil && !liveRO[g] {
				liveRO[g] = true
				roQueue = append(roQueue, g)
			}
		}
		for _, fn := range unit.Funcs {
			if fn == nil {
				continue
			}
			for _, b := range fn.Blocks {
				for _, v := range b.Instrs {
					if v.Op == OpAddrGlobal {
						markRO(v.AuxSymbol)
					}
				}
			}
		}
		for _, g := range unit.Globals {
			if g == nil {
				continue
			}
			for _, rel := range g.Relocs {
				markRO(rel.Target)
			}
		}
		for len(roQueue) > 0 {
			cur := roQueue[0]
			roQueue = roQueue[1:]
			for _, rel := range cur.Relocs {
				markRO(rel.Target)
			}
		}
		if len(liveRO) < len(unit.Rodata) {
			kept := make([]*Global, 0, len(liveRO))
			for _, r := range unit.Rodata {
				if r != nil && liveRO[r] {
					kept = append(kept, r)
				}
			}
			unit.Rodata = kept
			changed = true
		}
	}

	if len(unit.Globals) == 0 {
		return changed
	}
	globalMap := make(map[string]*Global, len(unit.Globals))
	for _, g := range unit.Globals {
		if g != nil {
			globalMap[g.Name] = g
		}
	}

	live := make(map[*Global]bool, len(unit.Globals))
	var queue []*Global
	mark := func(name string) {
		if g := globalMap[name]; g != nil && !live[g] {
			live[g] = true
			queue = append(queue, g)
		}
	}

	for _, fn := range unit.Funcs {
		if fn == nil {
			continue
		}
		for _, b := range fn.Blocks {
			for _, v := range b.Instrs {
				if v.Op == OpAddrGlobal {
					mark(v.AuxSymbol)
				}
			}
		}
	}
	for _, r := range unit.Rodata {
		if r == nil {
			continue
		}
		for _, rel := range r.Relocs {
			mark(rel.Target)
		}
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, rel := range cur.Relocs {
			mark(rel.Target)
		}
	}

	if len(live) == len(unit.Globals) {
		return changed
	}
	kept := make([]*Global, 0, len(live))
	for _, g := range unit.Globals {
		if live[g] {
			kept = append(kept, g)
		}
	}
	unit.Globals = kept
	return true
}

func optimizeFunc(fn *Func) {
	if fn == nil || len(fn.Blocks) == 0 {
		return
	}
	pruneUnreachableBlocks(fn)
	promoteLocalsToSSA(fn)

	for iter := 0; iter < 8; iter++ {
		changed := false
		if pruneUnreachableBlocks(fn) {
			changed = true
		}
		if simplifyTrivialBlockParams(fn) {
			changed = true
		}
		if forwardLocalLoads(fn) {
			changed = true
		}
		if foldConstants(fn) {
			changed = true
		}
		if propagateCopies(fn) {
			changed = true
		}
		if eliminateBoundsChecks(fn) {
			changed = true
		}
		if hoistLoopInvariants(fn) {
			changed = true
		}
		if eliminateDeadCode(fn) {
			changed = true
		}
		if !changed {
			break
		}
	}

	compactUnusedLocals(fn)
}

func pruneUnreachableBlocks(fn *Func) bool {
	if len(fn.Blocks) == 0 {
		return false
	}
	changed := threadEmptyJumpBlocks(fn)

	reachable := make(map[*BasicBlock]bool, len(fn.Blocks))
	queue := []*BasicBlock{fn.Blocks[0]}
	reachable[fn.Blocks[0]] = true
	for len(queue) > 0 {
		b := queue[0]
		queue = queue[1:]
		for _, succ := range blockSuccessors(b) {
			if succ != nil && !reachable[succ] {
				reachable[succ] = true
				queue = append(queue, succ)
			}
		}
	}
	if len(reachable) < len(fn.Blocks) {
		kept := make([]*BasicBlock, 0, len(reachable))
		for _, b := range fn.Blocks {
			if reachable[b] {
				kept = append(kept, b)
			}
		}
		fn.Blocks = kept
		changed = true
	}
	if mergeLinearJumps(fn) {
		changed = true
	}
	return changed
}

// threadEmptyJumpBlocks bypasses empty parameterless blocks that unconditionally
// jump to a parameterless target block.
func threadEmptyJumpBlocks(fn *Func) bool {
	if len(fn.Blocks) <= 1 {
		return false
	}
	forwardTo := make(map[*BasicBlock]*BasicBlock)
	for _, b := range fn.Blocks[1:] {
		if len(b.Params) == 0 && len(b.Instrs) == 0 && b.Term.Kind == TermJump &&
			b.Term.Target != nil && b.Term.Target != b && len(b.Term.Target.Params) == 0 {
			forwardTo[b] = b.Term.Target
		}
	}
	if len(forwardTo) == 0 {
		return false
	}
	resolveTarget := func(t *BasicBlock) *BasicBlock {
		cur := t
		for steps := 0; steps < len(fn.Blocks) && cur != nil; steps++ {
			next, ok := forwardTo[cur]
			if !ok || next == t {
				break
			}
			cur = next
		}
		return cur
	}
	changed := false
	for _, b := range fn.Blocks {
		switch b.Term.Kind {
		case TermJump:
			if len(b.Term.Args) == 0 {
				if nt := resolveTarget(b.Term.Target); nt != b.Term.Target {
					b.Term.Target = nt
					changed = true
				}
			}
		case TermIf:
			if nt := resolveTarget(b.Term.Then); nt != b.Term.Then {
				b.Term.Then = nt
				changed = true
			}
			if nt := resolveTarget(b.Term.Else); nt != b.Term.Else {
				b.Term.Else = nt
				changed = true
			}
		case TermSwitch:
			for ci := range b.Term.Cases {
				if nt := resolveTarget(b.Term.Cases[ci].Target); nt != b.Term.Cases[ci].Target {
					b.Term.Cases[ci].Target = nt
					changed = true
				}
			}
			if b.Term.Default != nil {
				if nt := resolveTarget(b.Term.Default); nt != b.Term.Default {
					b.Term.Default = nt
					changed = true
				}
			}
		}
	}
	return changed
}

func mergeLinearJumps(fn *Func) bool {
	preds := countPredecessors(fn)
	changed := false
	for {
		mergedOne := false
		for _, b := range fn.Blocks {
			if b.Term.Kind != TermJump {
				continue
			}
			t := b.Term.Target
			if t == nil || t == b || t == fn.Blocks[0] || preds[t] != 1 || len(t.Params) != 0 {
				continue
			}
			for _, v := range t.Instrs {
				v.Block = b
				b.Instrs = append(b.Instrs, v)
			}
			b.Term = t.Term
			next := make([]*BasicBlock, 0, len(fn.Blocks)-1)
			for _, blk := range fn.Blocks {
				if blk != t {
					next = append(next, blk)
				}
			}
			fn.Blocks = next
			preds = countPredecessors(fn)
			mergedOne = true
			changed = true
			break
		}
		if !mergedOne {
			break
		}
	}
	return changed
}

func countPredecessors(fn *Func) map[*BasicBlock]int {
	preds := make(map[*BasicBlock]int, len(fn.Blocks))
	for _, b := range fn.Blocks {
		for _, succ := range blockSuccessors(b) {
			if succ != nil {
				preds[succ]++
			}
		}
	}
	return preds
}

func blockSuccessors(b *BasicBlock) []*BasicBlock {
	switch b.Term.Kind {
	case TermJump:
		return []*BasicBlock{b.Term.Target}
	case TermIf:
		return []*BasicBlock{b.Term.Then, b.Term.Else}
	case TermSwitch:
		out := make([]*BasicBlock, 0, len(b.Term.Cases)+1)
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

func simplifyTrivialBlockParams(fn *Func) bool {
	preds := make(map[*BasicBlock][]*BasicBlock, len(fn.Blocks))
	for _, b := range fn.Blocks {
		for _, succ := range blockSuccessors(b) {
			if succ != nil {
				preds[succ] = append(preds[succ], b)
			}
		}
	}
	repl := make(map[*Value]*Value)
	for _, b := range fn.Blocks {
		if len(b.Params) == 0 {
			continue
		}
		ps := preds[b]
		if len(ps) == 0 {
			continue
		}
		allJump := true
		for _, p := range ps {
			if p.Term.Kind != TermJump || p.Term.Target != b || len(p.Term.Args) != len(b.Params) {
				allJump = false
				break
			}
		}
		if !allJump {
			continue
		}

		keepIdx := make([]bool, len(b.Params))
		removedAny := false
		for i, param := range b.Params {
			var unique *Value
			trivial := true
			for _, p := range ps {
				arg := p.Term.Args[i]
				if arg == param {
					continue
				}
				if unique == nil {
					unique = arg
				} else if unique != arg {
					trivial = false
					break
				}
			}
			if trivial && unique != nil && unique != param {
				repl[param] = unique
				removedAny = true
			} else {
				keepIdx[i] = true
			}
		}
		if !removedAny {
			continue
		}
		newParams := make([]*Value, 0, len(b.Params))
		for i, param := range b.Params {
			if keepIdx[i] {
				newParams = append(newParams, param)
			}
		}
		b.Params = newParams
		for _, p := range ps {
			newArgs := make([]*Value, 0, len(newParams))
			for i, arg := range p.Term.Args {
				if keepIdx[i] {
					newArgs = append(newArgs, arg)
				}
			}
			p.Term.Args = newArgs
		}
	}
	if len(repl) == 0 {
		return false
	}
	replaceAllUses(fn, repl)
	return true
}

func typesEqual(a, b *Type) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.Kind != b.Kind || a.Size != b.Size {
		return false
	}
	if a.Kind == TypePtr {
		return typesEqual(a.Elem, b.Elem)
	}
	return true
}

// promoteLocalsToSSA promotes unaliased scalar stack LocalSlots to SSA values
// and block parameters using Cytron iterated dominance frontiers.
func eliminateDeadCode(fn *Func) bool {
	live := make(map[*Value]bool)
	var work []*Value
	mark := func(v *Value) {
		if v != nil && !live[v] {
			live[v] = true
			work = append(work, v)
		}
	}

	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if v.Op.HasSideEffect() {
				mark(v)
			}
		}
		for _, a := range termArgValues(&b.Term) {
			mark(a)
		}
	}

	// Build block param -> incoming edge args mapping so we only trace live block params.
	preds := make(map[*BasicBlock][]*BasicBlock, len(fn.Blocks))
	for _, b := range fn.Blocks {
		for _, succ := range blockSuccessors(b) {
			if succ != nil {
				preds[succ] = append(preds[succ], b)
			}
		}
	}

	for len(work) > 0 {
		cur := work[0]
		work = work[1:]
		for _, a := range cur.Args {
			mark(a)
		}
	}

	changed := false
	for _, b := range fn.Blocks {
		kept := b.Instrs[:0]
		for _, v := range b.Instrs {
			if live[v] || v.Op.HasSideEffect() {
				kept = append(kept, v)
			} else {
				changed = true
			}
		}
		b.Instrs = kept
	}

	// Prune dead block params whose values are never read anywhere.
	for _, b := range fn.Blocks {
		if len(b.Params) == 0 {
			continue
		}
		ps := preds[b]
		allJump := len(ps) > 0
		for _, p := range ps {
			if p.Term.Kind != TermJump || p.Term.Target != b || len(p.Term.Args) != len(b.Params) {
				allJump = false
				break
			}
		}
		if !allJump {
			continue
		}
		anyDead := false
		for _, p := range b.Params {
			if !live[p] {
				anyDead = true
				break
			}
		}
		if !anyDead {
			continue
		}
		keepIdx := make([]bool, len(b.Params))
		newParams := make([]*Value, 0, len(b.Params))
		for i, param := range b.Params {
			if live[param] {
				keepIdx[i] = true
				newParams = append(newParams, param)
			}
		}
		b.Params = newParams
		for _, p := range ps {
			newArgs := make([]*Value, 0, len(newParams))
			for i, arg := range p.Term.Args {
				if keepIdx[i] {
					newArgs = append(newArgs, arg)
				}
			}
			p.Term.Args = newArgs
		}
		changed = true
	}

	return changed
}

func replaceAllUses(fn *Func, repl map[*Value]*Value) {
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			for i, a := range v.Args {
				v.Args[i] = resolveRepl(repl, a)
			}
		}
		replaceTermUses(&b.Term, repl)
	}
}

func resolveRepl(repl map[*Value]*Value, v *Value) *Value {
	for steps := 0; steps < 64 && v != nil; steps++ {
		next, ok := repl[v]
		if !ok || next == v {
			break
		}
		v = next
	}
	return v
}

func replaceTermUses(t *Terminator, repl map[*Value]*Value) {
	if t.Cond != nil {
		t.Cond = resolveRepl(repl, t.Cond)
	}
	if t.Tag != nil {
		t.Tag = resolveRepl(repl, t.Tag)
	}
	for i, a := range t.Args {
		t.Args[i] = resolveRepl(repl, a)
	}
	for i, a := range t.ThenArgs {
		t.ThenArgs[i] = resolveRepl(repl, a)
	}
	for i, a := range t.ElseArgs {
		t.ElseArgs[i] = resolveRepl(repl, a)
	}
	for ci := range t.Cases {
		for ai, a := range t.Cases[ci].Args {
			t.Cases[ci].Args[ai] = resolveRepl(repl, a)
		}
	}
	for i, a := range t.DefaultArgs {
		t.DefaultArgs[i] = resolveRepl(repl, a)
	}
	for i, r := range t.Results {
		t.Results[i] = resolveRepl(repl, r)
	}
}

func termArgValues(t *Terminator) []*Value {
	var vals []*Value
	if t.Cond != nil {
		vals = append(vals, t.Cond)
	}
	if t.Tag != nil {
		vals = append(vals, t.Tag)
	}
	vals = append(vals, t.Args...)
	vals = append(vals, t.ThenArgs...)
	vals = append(vals, t.ElseArgs...)
	for _, c := range t.Cases {
		vals = append(vals, c.Args...)
	}
	vals = append(vals, t.DefaultArgs...)
	vals = append(vals, t.Results...)
	return vals
}

// inlineTinyHelpers inlines small hot helpers (such as fixed ops, VDP/register helpers,
// sprite/tile helpers) with recursion and code-bloat guards.
