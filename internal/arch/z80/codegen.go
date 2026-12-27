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
	"fmt"
	"sort"
	"strings"

	"github.com/danicat/chibiten/internal/ir"
)

func z80HWIntrinsic(sym string) string {
	const prefix = "github.com/danicat/chibiten/hw/z80."
	var name string
	if strings.HasPrefix(sym, prefix) {
		name = sym[len(prefix):]
	} else if idx := strings.LastIndex(sym, "/"+prefix); idx >= 0 {
		name = sym[idx+1+len(prefix):]
	} else {
		return ""
	}
	switch name {
	case "YMWrite", "YMWriteOpRun", "YMWriteFill", "PSGWrite", "SetDataBank", "Read8", "ReadData8", "ReadData16",
		"YMStatus", "PendingCmd", "CmdArg", "AckCmd", "BoundDataOffset", "BoundDataBank",
		"LoadByte", "StoreByte":
		return name
	default:
		return ""
	}
}

// CompileUnit lowers an optimized ArchZ80 ir.CPUUnit into native Z80 machine code,
// static sections, symbol table, and relocations ready for Link.
func CompileUnit(unit *ir.CPUUnit) (*CompiledUnit, error) {
	if unit == nil {
		return nil, fmt.Errorf("z80: cannot compile nil CPUUnit")
	}
	if unit.Arch != ir.ArchZ80 {
		return nil, fmt.Errorf("z80: expected ArchZ80 CPUUnit, got %s", unit.Arch)
	}
	if unit.Entry == nil {
		return nil, fmt.Errorf("z80: CPUUnit missing Entry function")
	}

	cu := &CompiledUnit{
		EntrySymbol: unit.Entry.Name,
		IRQSymbol:   unit.HBlankSymbol, // Optional IM 1 IRQ handler symbol if set
		Symbols:     make(map[string]SymbolDef),
	}

	// 1. Collect static globals by segment (packed after codegen so page-local indexed arrays
	// never cross 256-byte page boundaries relative to exact CodeBase + len(cu.Code)).
	globalSizes := make(map[string]uint32, len(unit.Rodata)+len(unit.Globals))
	noPageCross := make(map[string]bool)
	var roGlobals, dataGlobals, bssGlobals []*ir.Global
	collectGlobals := func(list []*ir.Global) {
		for _, g := range list {
			if g == nil || g.Type == nil {
				continue
			}
			globalSizes[g.Name] = g.Type.Size
			switch g.Segment() {
			case ir.SegRodata:
				roGlobals = append(roGlobals, g)
			case ir.SegData:
				dataGlobals = append(dataGlobals, g)
			case ir.SegBSS:
				bssGlobals = append(bssGlobals, g)
			}
		}
	}
	collectGlobals(unit.Rodata)
	collectGlobals(unit.Globals)

	// 2. Compile every function in unit into a single code Builder.
	b := NewBuilder()
	needRT := make(map[string]bool)
	unitFuncs := make(map[string]*ir.Func, len(unit.Funcs))
	addrTaken := make(map[string]bool)
	for _, fn := range unit.Funcs {
		if fn != nil {
			unitFuncs[fn.Name] = fn
			for _, blk := range fn.Blocks {
				for _, ins := range blk.Instrs {
					if ins.Op == ir.OpAddrFunc && ins.AuxSymbol != "" {
						addrTaken[ins.AuxSymbol] = true
					}
				}
			}
		}
	}
	for _, g := range unit.Rodata {
		for _, r := range g.Relocs {
			addrTaken[r.Target] = true
		}
	}
	for _, g := range unit.Globals {
		for _, r := range g.Relocs {
			addrTaken[r.Target] = true
		}
	}

	// Eligible functions with 1-2 small scalar args (never address-taken, non-IRQ, single/void return)
	// use register-passing fastcall: arg0 in A (1B) / HL (2B), arg1 in E (1B) / DE (2B).
	fastCall := make(map[string]bool, len(unit.Funcs))
	for _, fn := range unit.Funcs {
		if fn == nil || addrTaken[fn.Name] || isIRQFuncName(fn.Name) || len(fn.Results) >= 2 {
			continue
		}
		if len(fn.Params) >= 1 && len(fn.Params) <= 2 {
			ok := true
			for _, p := range fn.Params {
				sz := z80ValSize(p.Type)
				if p.Type.IsAggregate() || (sz != 1 && sz != 2) {
					ok = false
					break
				}
			}
			if ok {
				fastCall[fn.Name] = true
			}
		}
	}
	funcFrameBytes := make(map[string]uint32, len(unit.Funcs))

	for fi, fn := range unit.Funcs {
		if fn == nil {
			continue
		}
		// Skip emitting dead Go bodies for direct-only chibiten/hw/z80 intrinsics.
		if fn != unit.Entry && !addrTaken[fn.Name] && z80HWIntrinsic(fn.Name) != "" {
			funcFrameBytes[fn.Name] = 2
			continue
		}
		b.Label(fn.Name)

		// Auto-detect an exported Z80IRQ function if no explicit IRQSymbol was set.
		if cu.IRQSymbol == "" && isIRQFuncName(fn.Name) {
			cu.IRQSymbol = fn.Name
		}

		fc, err := newFuncCodegen(fn, fi, b, needRT, unitFuncs, fastCall, globalSizes, noPageCross)
		if err != nil {
			return nil, fmt.Errorf("z80: layout %s: %w", fn.Name, err)
		}
		frameCost := uint32(fc.frameSize) + 6 // retAddr(2) + savedIX(2) + temp pushes(2)
		if fc.noFrame {
			frameCost = 4
		}
		if fc.savesBC {
			frameCost += 2
		}
		funcFrameBytes[fn.Name] = frameCost
		if err := fc.emit(); err != nil {
			return nil, fmt.Errorf("z80: codegen %s: %w", fn.Name, err)
		}
	}

	// 3. Emit only the shared runtime helpers actually referenced by compiled functions.
	rtNames := make([]string, 0, len(needRT))
	for name := range needRT {
		if name == "__z80_leave_bc" || name == "__z80_enter" {
			continue // emitted inline in the RST 08h (spanning 0x08..0x13) / RST 18h vectors by Link
		}
		rtNames = append(rtNames, name)
	}
	sort.Strings(rtNames)
	for _, name := range rtNames {
		b.Label(name)
		emitRuntimeHelper(b, name)
	}

	// Functions that take zero stack arguments (0-arg or fastcall Go funcs, plus register-ABI
	// runtime helpers) can safely tail-call through a frameless `POP BC; RET` epilogue.
	noStackArg := make(map[string]bool, len(unit.Funcs)+8)
	ret32Funcs := make(map[string]bool)
	noRetHLFuncs := make(map[string]bool)
	for _, fn := range unit.Funcs {
		if fn != nil {
			if len(fn.Results) < 2 && (len(fn.Params) == 0 || fastCall[fn.Name]) {
				noStackArg[fn.Name] = true
			}
			if len(fn.Results) == 1 && z80ValSize(fn.Results[0]) == 4 {
				ret32Funcs[fn.Name] = true
			}
			if len(fn.Results) == 0 || (len(fn.Results) == 1 && z80ValSize(fn.Results[0]) == 1) {
				noRetHLFuncs[fn.Name] = true
			}
		}
	}
	for _, rt := range []string{"__z80_set_bank", "__z80_ym_write0", "__z80_ym_write1", "__z80_ym_write_d", "__z80_ym_write_t", "__z80_ym_op_run", "__z80_ym_fill"} {
		noStackArg[rt] = true
	}

	codeBytes, localSyms, relocs, hotRST, err := b.FinalizeWithRST("", true, noStackArg, ret32Funcs, noRetHLFuncs)
	if err != nil {
		return nil, err
	}
	for name, off := range localSyms {
		cu.Symbols[name] = SymbolDef{Name: name, Section: SecCode, Offset: off}
	}
	cu.Code = codeBytes
	cu.Relocs = append(cu.Relocs, relocs...)

	// Pack .rodata, .data, and .bss using First-Fit Decreasing page packing so every
	// noPageCross global (<= 256 B) stays within a single 256-byte page with minimal padding.
	packSection := func(list []*ir.Global, sec Section, startAddr uint32, emitBytes bool) ([]byte, uint32) {
		var constrained, free []*ir.Global
		for _, g := range list {
			if noPageCross[g.Name] && g.Type.Size > 0 && g.Type.Size <= 256 {
				constrained = append(constrained, g)
			} else {
				free = append(free, g)
			}
		}
		sort.SliceStable(constrained, func(i, j int) bool {
			return constrained[i].Type.Size > constrained[j].Type.Size
		})
		var secBuf []byte
		var secOff uint32
		place := func(g *ir.Global) {
			sz := g.Type.Size
			off := secOff
			cu.Symbols[g.Name] = SymbolDef{Name: g.Name, Section: sec, Offset: uint16(off)}
			if emitBytes {
				payload := make([]byte, sz)
				copy(payload, g.InitData)
				secBuf = append(secBuf, payload...)
				for _, r := range g.Relocs {
					cu.Relocs = append(cu.Relocs, Reloc{
						Section: sec,
						Offset:  off + r.Offset,
						Target:  r.Target,
						Addend:  r.Addend,
						Kind:    RelocAbs32LE,
					})
				}
			}
			secOff += sz
		}
		for len(constrained) > 0 || len(free) > 0 {
			rem := 256 - ((startAddr + secOff) & 0xFF)
			pick := -1
			for i, g := range constrained {
				if g.Type.Size <= rem {
					pick = i
					break
				}
			}
			if pick >= 0 {
				g := constrained[pick]
				constrained = append(constrained[:pick], constrained[pick+1:]...)
				place(g)
				continue
			}
			if len(free) > 0 {
				g := free[0]
				free = free[1:]
				place(g)
				continue
			}
			if emitBytes {
				secBuf = append(secBuf, make([]byte, rem)...)
			}
			secOff += rem
		}
		return secBuf, secOff
	}
	roBase := uint32(CodeBase) + uint32(len(codeBytes))
	rodataBuf, roLen := packSection(roGlobals, SecRodata, roBase, true)
	dataBase := roBase + roLen
	dataBuf, dataLen := packSection(dataGlobals, SecData, dataBase, true)
	bssBase := dataBase + dataLen
	_, bssSize := packSection(bssGlobals, SecBSS, bssBase, false)
	cu.Rodata = rodataBuf
	cu.Data = dataBuf
	cu.BSSSize = bssSize
	if len(noPageCross) > 0 {
		cu.NoPageCross = make(map[string]uint32, len(noPageCross))
		for sym := range noPageCross {
			cu.NoPageCross[sym] = globalSizes[sym]
		}
	}
	if needRT["__z80_enter"] {
		cu.RSTTargets[0] = "__z80_enter"
	}
	if needRT["__z80_leave_bc"] {
		cu.RSTTargets[2] = "__z80_leave_bc"
	}
	cu.RSTTargets[3] = hotRST[0]
	cu.RSTTargets[4] = hotRST[1]
	cu.RSTTargets[5] = hotRST[2]

	// Compute exact Z80 call-graph worst-case stack depth + 32 B safety/IRQ margin.
	visited := make(map[string]bool)
	memo := make(map[string]uint32)
	var calcStack func(name string) uint32
	calcStack = func(name string) uint32 {
		if v, ok := memo[name]; ok {
			return v
		}
		if visited[name] {
			return funcFrameBytes[name] + 16
		}
		visited[name] = true
		fn := unitFuncs[name]
		var maxCallee uint32
		if fn != nil {
			for _, blk := range fn.Blocks {
				for _, ins := range blk.Instrs {
					if ins.Op == ir.OpCall && ins.AuxSymbol != "" {
						var argBytes uint32
						if !fastCall[ins.AuxSymbol] {
							for _, a := range ins.Args {
								argBytes += uint32(z80ArgStackSize(a.Type))
							}
						}
						c := argBytes + calcStack(ins.AuxSymbol)
						if c > maxCallee {
							maxCallee = c
						}
					}
				}
			}
		}
		visited[name] = false
		tot := funcFrameBytes[name] + maxCallee
		memo[name] = tot
		return tot
	}
	estStack := calcStack(unit.Entry.Name) + 32
	if estStack < uint32(MinStack) {
		estStack = uint32(MinStack)
	}
	cu.StackBytes = estStack
	return cu, nil
}

func isIRQFuncName(name string) bool {
	return name == "main.Z80IRQ" || (len(name) > 7 && name[len(name)-7:] == ".Z80IRQ")
}

// z80ValSize returns the stack/register slot size in bytes for an IR value on Z80.
// Pointers and function pointers occupy 2 bytes in SSA slots (16-bit Z80 address).
func z80ValSize(t *ir.Type) int {
	if t == nil {
		return 0
	}
	switch t.Kind {
	case ir.TypeVoid:
		return 0
	case ir.TypeBool, ir.TypeI8, ir.TypeU8:
		return 1
	case ir.TypeI16, ir.TypeU16, ir.TypePtr, ir.TypeFunc:
		return 2
	case ir.TypeI32, ir.TypeU32:
		return 4
	case ir.TypeTuple:
		return int(t.Size)
	default:
		return int(t.Size)
	}
}

// z80ArgStackSize returns the stack space occupied by one pushed call argument.
func z80ArgStackSize(t *ir.Type) int {
	if t == nil || t.Kind == ir.TypeVoid {
		return 0
	}
	switch t.Kind {
	case ir.TypeBool, ir.TypeI8, ir.TypeU8, ir.TypeI16, ir.TypeU16, ir.TypePtr, ir.TypeFunc:
		return 2
	case ir.TypeI32, ir.TypeU32:
		return 4
	default:
		return int(ir.EvenSize(t.Size))
	}
}

type rmwKind uint8

const (
	rmwNone rmwKind = iota
	rmwInc
	rmwDec
	rmwSet
	rmwRes
)

type rmwInfo struct {
	kind   rmwKind
	bit    uint8
	sym    string
	addend int32
}

type funcCodegen struct {
	fn          *ir.Func
	fnIdx       int
	b           *Builder
	needRT      map[string]bool
	unitFuncs   map[string]*ir.Func
	fastCall    map[string]bool
	globalSizes map[string]uint32
	noPageCross map[string]bool
	isFastCall  bool
	isIRQ       bool
	hasRetPtr   bool // true when len(fn.Results) >= 2 (hidden pointer at IX+4)

	paramOff       []int16                          // IX offsets for fn.Params (positive for stack ABI, negative for fastcall spill slots)
	paramReg       []allocColor                     // allocB/allocC/allocBC if fastcall param i is register-allocated
	needParamSlot  []bool                           // true if fastcall param i needs a stack spill slot on IX frame
	localOff       []int16                          // negative IX offsets for fn.Locals
	usedLocal      []bool                           // true only for fn.Locals actually referenced by an OpAddrLocal after mem2reg
	valOff         map[int]int16                    // negative IX offsets for SSA values (by Value.ID)
	valRegMap      map[int]allocColor               // allocB/allocC/allocBC for register-allocated SSA values
	valRemat       map[int]bool                     // values rematerialized on demand (constants, params, global/local/func/field addrs)
	fusedCmp       map[int]bool                     // OpCmp values fused directly into a single-use TermIf in the same block
	fusedNot       map[int]bool                     // OpBoolNot values fused directly into a single-use TermIf in the same block
	forwarded      map[int]bool                     // single-use values forwarded directly in A (1B) or HL (2B) to immediate next consumer
	deadVal        map[int]bool                     // 0-use scalar values (e.g. discarded call results) whose store is omitted
	rmwStore       map[int]rmwInfo                  // fused global/local 1-byte SET/RES/INC/DEC read-modify-write stores
	effTerm        map[*ir.BasicBlock]ir.Terminator // effective terminators after boolean-phi and trampoline threading
	skipBlock      map[*ir.BasicBlock]bool          // dead/threaded blocks omitted from analysis and emission
	bodyClobbersBC bool                             // true if function body clobbers B/C internally
	hasRegAlloc    bool                             // true if at least one value is allocated to B/C/BC
	savesBC        bool                             // true if prologue/epilogue must PUSH BC / POP BC (callee-saved ABI)
	noFrame        bool                             // true when leaf/zero-frame function needs no IX prologue/epilogue
	frameSize      uint16
	epilogue       string
	lblSeq         int
}

func (fc *funcCodegen) retPtrOff() int16 {
	if fc.savesBC {
		return 6
	}
	return 4
}

func (fc *funcCodegen) blockTerm(blk *ir.BasicBlock) ir.Terminator {
	if t, ok := fc.effTerm[blk]; ok {
		return t
	}
	return blk.Term
}

func cloneTerm(t ir.Terminator) ir.Terminator {
	if len(t.Cases) > 0 {
		cs := make([]ir.SwitchCase, len(t.Cases))
		copy(cs, t.Cases)
		t.Cases = cs
	}
	return t
}

// threadBoolPhis eliminates short-circuit && / || boolean-phi join blocks:
//
//	J(p: bool) { TermIf(p, T, E) }
//
// by threading every predecessor's jump directly to T, E, or TermIf(arg, T, E).
// Also threads resulting empty 0-param TermJump trampolines before liveness/regalloc.
func (fc *funcCodegen) threadBoolPhis() {
	fn := fc.fn
	if len(fn.Blocks) <= 1 {
		return
	}
	for _, blk := range fn.Blocks {
		fc.effTerm[blk] = cloneTerm(blk.Term)
	}

	// Iteratively thread qualifying boolean-phi join blocks.
	for {
		changed := false
		// Count total uses of every value across all non-skipped blocks.
		valUses := make(map[int]int)
		addUse := func(v *ir.Value) {
			if v != nil {
				valUses[v.ID]++
			}
		}
		for _, blk := range fn.Blocks {
			if fc.skipBlock[blk] {
				continue
			}
			for _, ins := range blk.Instrs {
				for _, a := range ins.Args {
					addUse(a)
				}
			}
			t := fc.effTerm[blk]
			addUse(t.Cond)
			addUse(t.Tag)
			for _, a := range t.Args {
				addUse(a)
			}
			for _, a := range t.ThenArgs {
				addUse(a)
			}
			for _, a := range t.ElseArgs {
				addUse(a)
			}
			for _, a := range t.DefaultArgs {
				addUse(a)
			}
			for _, c := range t.Cases {
				for _, a := range c.Args {
					addUse(a)
				}
			}
			for _, r := range t.Results {
				addUse(r)
			}
		}

		for bi := 1; bi < len(fn.Blocks); bi++ {
			J := fn.Blocks[bi]
			if fc.skipBlock[J] || len(J.Params) != 1 || len(J.Instrs) != 0 {
				continue
			}
			p := J.Params[0]
			if z80ValSize(p.Type) != 1 || valUses[p.ID] != 1 {
				continue
			}
			jt := fc.effTerm[J]
			if jt.Kind != ir.TermIf || jt.Cond != p ||
				len(jt.ThenArgs) != 0 || len(jt.ElseArgs) != 0 ||
				jt.Then == J || jt.Else == J {
				continue
			}

			// Verify every incoming edge to J can be threaded cleanly.
			canThread := true
			hasPred := false
			for _, pred := range fn.Blocks {
				if fc.skipBlock[pred] {
					continue
				}
				pt := fc.effTerm[pred]
				switch pt.Kind {
				case ir.TermJump:
					if pt.Target == J {
						hasPred = true
						if len(pt.Args) != 1 {
							canThread = false
						}
					}
				case ir.TermIf:
					if pt.Then == J {
						hasPred = true
						if len(pt.ThenArgs) != 1 || pt.ThenArgs[0].Op != ir.OpConstInt {
							canThread = false
						}
					}
					if pt.Else == J {
						hasPred = true
						if len(pt.ElseArgs) != 1 || pt.ElseArgs[0].Op != ir.OpConstInt {
							canThread = false
						}
					}
				case ir.TermSwitch:
					for _, c := range pt.Cases {
						if c.Target == J {
							hasPred = true
							if len(c.Args) != 1 || c.Args[0].Op != ir.OpConstInt {
								canThread = false
							}
						}
					}
					if pt.Default == J {
						hasPred = true
						if len(pt.DefaultArgs) != 1 || pt.DefaultArgs[0].Op != ir.OpConstInt {
							canThread = false
						}
					}
				}
				if !canThread {
					break
				}
			}
			if !canThread || !hasPred {
				continue
			}

			// Rewrite every predecessor edge targeting J.
			for _, pred := range fn.Blocks {
				if fc.skipBlock[pred] {
					continue
				}
				pt := fc.effTerm[pred]
				switch pt.Kind {
				case ir.TermJump:
					if pt.Target == J {
						arg := pt.Args[0]
						if arg.Op == ir.OpConstInt {
							tgt := jt.Else
							if arg.AuxInt != 0 {
								tgt = jt.Then
							}
							fc.effTerm[pred] = ir.Terminator{Kind: ir.TermJump, Target: tgt}
						} else {
							fc.effTerm[pred] = ir.Terminator{
								Kind: ir.TermIf,
								Cond: arg,
								Then: jt.Then,
								Else: jt.Else,
							}
						}
					}
				case ir.TermIf:
					if pt.Then == J {
						if pt.ThenArgs[0].AuxInt != 0 {
							pt.Then = jt.Then
						} else {
							pt.Then = jt.Else
						}
						pt.ThenArgs = nil
					}
					if pt.Else == J {
						if pt.ElseArgs[0].AuxInt != 0 {
							pt.Else = jt.Then
						} else {
							pt.Else = jt.Else
						}
						pt.ElseArgs = nil
					}
					fc.effTerm[pred] = pt
				case ir.TermSwitch:
					for ci := range pt.Cases {
						if pt.Cases[ci].Target == J {
							if pt.Cases[ci].Args[0].AuxInt != 0 {
								pt.Cases[ci].Target = jt.Then
							} else {
								pt.Cases[ci].Target = jt.Else
							}
							pt.Cases[ci].Args = nil
						}
					}
					if pt.Default == J {
						if pt.DefaultArgs[0].AuxInt != 0 {
							pt.Default = jt.Then
						} else {
							pt.Default = jt.Else
						}
						pt.DefaultArgs = nil
					}
					fc.effTerm[pred] = pt
				}
			}
			fc.skipBlock[J] = true
			changed = true
		}

		// Also thread single-phi return join blocks:
		//   R(p: 1B/2B) { TermRet(p) }
		// when every predecessor is an unconditional TermJump(R, arg). Eliminates pointless
		// return-phi register/IX allocation (and often eliminates PUSH BC / POP BC completely!).
		if !fc.isIRQ && !fc.hasRetPtr {
			for bi := 1; bi < len(fn.Blocks); bi++ {
				R := fn.Blocks[bi]
				if fc.skipBlock[R] || len(R.Params) != 1 || len(R.Instrs) != 0 {
					continue
				}
				p := R.Params[0]
				if z80ValSize(p.Type) > 2 || valUses[p.ID] != 1 {
					continue
				}
				rt := fc.effTerm[R]
				if rt.Kind != ir.TermRet || len(rt.Results) != 1 || rt.Results[0] != p {
					continue
				}
				canThread := true
				hasPred := false
				for _, pred := range fn.Blocks {
					if fc.skipBlock[pred] {
						continue
					}
					pt := fc.effTerm[pred]
					switch pt.Kind {
					case ir.TermJump:
						if pt.Target == R {
							hasPred = true
							if len(pt.Args) != 1 {
								canThread = false
							}
						}
					case ir.TermIf:
						if pt.Then == R || pt.Else == R {
							canThread = false
						}
					case ir.TermSwitch:
						if pt.Default == R {
							canThread = false
						}
						for _, c := range pt.Cases {
							if c.Target == R {
								canThread = false
								break
							}
						}
					}
					if !canThread {
						break
					}
				}
				if !canThread || !hasPred {
					continue
				}
				for _, pred := range fn.Blocks {
					if fc.skipBlock[pred] {
						continue
					}
					pt := fc.effTerm[pred]
					if pt.Kind == ir.TermJump && pt.Target == R {
						fc.effTerm[pred] = ir.Terminator{
							Kind:    ir.TermRet,
							Results: []*ir.Value{pt.Args[0]},
						}
					}
				}
				fc.skipBlock[R] = true
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	// Thread simple empty 0-param TermJump trampolines created by bool-phi elimination
	// (e.g. b_false: jump E) so regalloc sees the clean direct CFG.
	resolveSimple := func(tgt *ir.BasicBlock) *ir.BasicBlock {
		seen := make(map[*ir.BasicBlock]bool)
		cur := tgt
		for cur != nil && cur != fn.Blocks[0] && !seen[cur] && !fc.skipBlock[cur] {
			seen[cur] = true
			if len(cur.Params) != 0 || len(cur.Instrs) != 0 {
				break
			}
			ct := fc.effTerm[cur]
			if ct.Kind != ir.TermJump || len(ct.Args) != 0 || ct.Target == cur {
				break
			}
			cur = ct.Target
		}
		return cur
	}
	for _, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		t := fc.effTerm[blk]
		switch t.Kind {
		case ir.TermJump:
			if len(t.Args) == 0 {
				t.Target = resolveSimple(t.Target)
			}
		case ir.TermIf:
			if len(t.ThenArgs) == 0 {
				t.Then = resolveSimple(t.Then)
			}
			if len(t.ElseArgs) == 0 {
				t.Else = resolveSimple(t.Else)
			}
		case ir.TermSwitch:
			for ci := range t.Cases {
				if len(t.Cases[ci].Args) == 0 {
					t.Cases[ci].Target = resolveSimple(t.Cases[ci].Target)
				}
			}
			if len(t.DefaultArgs) == 0 && t.Default != nil {
				t.Default = resolveSimple(t.Default)
			}
		}
		fc.effTerm[blk] = t
	}
	fc.markUnreachableSkipped()
}

func (fc *funcCodegen) markUnreachableSkipped() {
	fn := fc.fn
	if len(fn.Blocks) == 0 {
		return
	}
	reach := make(map[*ir.BasicBlock]bool, len(fn.Blocks))
	queue := []*ir.BasicBlock{fn.Blocks[0]}
	reach[fn.Blocks[0]] = true
	visit := func(b *ir.BasicBlock) {
		if b != nil && !reach[b] && !fc.skipBlock[b] {
			reach[b] = true
			queue = append(queue, b)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		t := fc.blockTerm(cur)
		switch t.Kind {
		case ir.TermJump:
			visit(t.Target)
		case ir.TermIf:
			visit(t.Then)
			visit(t.Else)
		case ir.TermSwitch:
			for _, c := range t.Cases {
				visit(c.Target)
			}
			visit(t.Default)
		}
	}
	for _, blk := range fn.Blocks {
		if !reach[blk] {
			fc.skipBlock[blk] = true
		}
	}
}

// threadNoOpTrampolines redirects edges through blocks whose instructions and phi moves
// all became empty/no-ops after coalescing, then returns blocks in greedy fallthrough order.
func (fc *funcCodegen) threadAndOrderBlocks() []*ir.BasicBlock {
	fn := fc.fn
	if len(fn.Blocks) == 0 {
		return nil
	}
	isEmptyNoOpJump := func(blk *ir.BasicBlock) bool {
		if blk == nil || blk == fn.Blocks[0] || fc.skipBlock[blk] {
			return false
		}
		for _, v := range blk.Instrs {
			if !fc.valRemat[v.ID] && !fc.fusedCmp[v.ID] && !fc.fusedNot[v.ID] && !isStaticBoundsCheckEliminated(v) {
				return false
			}
		}
		t := fc.blockTerm(blk)
		return t.Kind == ir.TermJump && t.Target != blk && fc.allMovesNoOp(t.Target.Params, t.Args)
	}
	resolve := func(tgt *ir.BasicBlock) *ir.BasicBlock {
		seen := make(map[*ir.BasicBlock]bool)
		cur := tgt
		for isEmptyNoOpJump(cur) && !seen[cur] {
			seen[cur] = true
			cur = fc.blockTerm(cur).Target
		}
		return cur
	}
	for _, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		t := fc.blockTerm(blk)
		switch t.Kind {
		case ir.TermJump:
			if fc.allMovesNoOp(t.Target.Params, t.Args) {
				if nt := resolve(t.Target); nt != t.Target {
					t.Target = nt
					t.Args = nil
				}
			}
		case ir.TermIf:
			if fc.allMovesNoOp(t.Then.Params, t.ThenArgs) {
				if nt := resolve(t.Then); nt != t.Then {
					t.Then = nt
					t.ThenArgs = nil
				}
			}
			if fc.allMovesNoOp(t.Else.Params, t.ElseArgs) {
				if nt := resolve(t.Else); nt != t.Else {
					t.Else = nt
					t.ElseArgs = nil
				}
			}
		case ir.TermSwitch:
			for ci := range t.Cases {
				if fc.allMovesNoOp(t.Cases[ci].Target.Params, t.Cases[ci].Args) {
					if nt := resolve(t.Cases[ci].Target); nt != t.Cases[ci].Target {
						t.Cases[ci].Target = nt
						t.Cases[ci].Args = nil
					}
				}
			}
			if t.Default != nil && fc.allMovesNoOp(t.Default.Params, t.DefaultArgs) {
				if nt := resolve(t.Default); nt != t.Default {
					t.Default = nt
					t.DefaultArgs = nil
				}
			}
		}
		fc.effTerm[blk] = t
	}
	fc.markUnreachableSkipped()

	// Greedy fallthrough trace layout starting at entry block 0.
	order := make([]*ir.BasicBlock, 0, len(fn.Blocks))
	placed := make(map[*ir.BasicBlock]bool, len(fn.Blocks))
	var live []*ir.BasicBlock
	for _, blk := range fn.Blocks {
		if !fc.skipBlock[blk] {
			live = append(live, blk)
		}
	}
	pickNext := func(cur *ir.BasicBlock) *ir.BasicBlock {
		t := fc.blockTerm(cur)
		switch t.Kind {
		case ir.TermJump:
			if t.Target != nil && !placed[t.Target] && !fc.skipBlock[t.Target] {
				return t.Target
			}
		case ir.TermIf:
			// Place single-arm diamond bodies (`if cond { body }` where body jumps straight
			// to the other branch target) immediately so body falls through with 0-byte jump
			// and the skip branch stays a short 2-byte JR!
			if t.Then != nil && t.Else != nil {
				if !placed[t.Then] && !fc.skipBlock[t.Then] && !placed[t.Else] && !fc.skipBlock[t.Else] {
					thenT := fc.blockTerm(t.Then)
					elseT := fc.blockTerm(t.Else)
					if thenT.Kind == ir.TermJump && thenT.Target == t.Else && elseT.Kind != ir.TermJump {
						return t.Then
					}
					if elseT.Kind == ir.TermJump && elseT.Target == t.Then && thenT.Kind != ir.TermJump {
						return t.Else
					}
				}
			}
			if t.Else != nil && !placed[t.Else] && !fc.skipBlock[t.Else] {
				return t.Else
			}
			if t.Then != nil && !placed[t.Then] && !fc.skipBlock[t.Then] {
				return t.Then
			}
		case ir.TermSwitch:
			if t.Default != nil && !placed[t.Default] && !fc.skipBlock[t.Default] {
				return t.Default
			}
		}
		return nil
	}
	cur := fn.Blocks[0]
	for len(order) < len(live) {
		if cur == nil || placed[cur] {
			cur = nil
			for _, b := range live {
				if !placed[b] {
					cur = b
					break
				}
			}
			if cur == nil {
				break
			}
		}
		placed[cur] = true
		order = append(order, cur)
		cur = pickNext(cur)
	}
	return order
}

func newFuncCodegen(fn *ir.Func, fnIdx int, b *Builder, needRT map[string]bool, unitFuncs map[string]*ir.Func, fastCall map[string]bool, globalSizes map[string]uint32, noPageCross map[string]bool) (*funcCodegen, error) {
	fc := &funcCodegen{
		fn:            fn,
		fnIdx:         fnIdx,
		b:             b,
		needRT:        needRT,
		unitFuncs:     unitFuncs,
		fastCall:      fastCall,
		globalSizes:   globalSizes,
		noPageCross:   noPageCross,
		isFastCall:    fastCall[fn.Name],
		isIRQ:         isIRQFuncName(fn.Name),
		hasRetPtr:     len(fn.Results) >= 2,
		paramOff:      make([]int16, len(fn.Params)),
		paramReg:      make([]allocColor, len(fn.Params)),
		needParamSlot: make([]bool, len(fn.Params)),
		localOff:      make([]int16, len(fn.Locals)),
		usedLocal:     make([]bool, len(fn.Locals)),
		valOff:        make(map[int]int16),
		valRegMap:     make(map[int]allocColor),
		valRemat:      make(map[int]bool),
		fusedCmp:      make(map[int]bool),
		fusedNot:      make(map[int]bool),
		forwarded:     make(map[int]bool),
		deadVal:       make(map[int]bool),
		rmwStore:      make(map[int]rmwInfo),
		effTerm:       make(map[*ir.BasicBlock]ir.Terminator, len(fn.Blocks)),
		skipBlock:     make(map[*ir.BasicBlock]bool),
		epilogue:      fmt.Sprintf(".L_f%d_epi", fnIdx),
	}

	// Thread short-circuit && / || boolean-phi join blocks and simple empty trampolines
	// before use counting, rematerialization, forwarding, and register allocation.
	fc.threadBoolPhis()

	// Scan local address-taking and parameter usage before frame/register allocation.
	hasUsedLocals := false
	paramAddrTaken := make([]bool, len(fn.Params))
	paramUsed := make([]bool, len(fn.Params))
	for _, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		for _, v := range blk.Instrs {
			switch v.Op {
			case ir.OpAddrLocal:
				idx := int(v.AuxInt)
				if idx >= 0 && idx < len(fc.usedLocal) {
					fc.usedLocal[idx] = true
					hasUsedLocals = true
				}
			case ir.OpParamAddr:
				idx := int(v.AuxInt)
				if idx >= 0 && idx < len(paramAddrTaken) {
					paramAddrTaken[idx] = true
					paramUsed[idx] = true
				}
			}
		}
	}

	// Count value uses and detect def/use blocks so we can rematerialize cheap values
	// and fuse single-use OpCmp directly into TermIf.
	defBlock := make(map[int]*ir.BasicBlock)
	useCount := make(map[int]int)
	crossBlock := make(map[int]bool)
	for _, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		for _, bp := range blk.Params {
			defBlock[bp.ID] = blk
			crossBlock[bp.ID] = true
		}
		for _, v := range blk.Instrs {
			defBlock[v.ID] = blk
		}
	}
	countUse := func(v *ir.Value, useBlk *ir.BasicBlock) {
		if v == nil {
			return
		}
		useCount[v.ID]++
		if defBlock[v.ID] != useBlk {
			crossBlock[v.ID] = true
		}
	}
	for _, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		for _, v := range blk.Instrs {
			if isStaticBoundsCheckEliminated(v) {
				continue
			}
			for _, a := range v.Args {
				countUse(a, blk)
			}
		}
		t := fc.blockTerm(blk)
		countUse(t.Cond, blk)
		countUse(t.Tag, blk)
		for _, a := range t.Args {
			countUse(a, blk)
		}
		for _, a := range t.ThenArgs {
			countUse(a, blk)
		}
		for _, a := range t.ElseArgs {
			countUse(a, blk)
		}
		for _, a := range t.DefaultArgs {
			countUse(a, blk)
		}
		for _, c := range t.Cases {
			for _, a := range c.Args {
				countUse(a, blk)
			}
		}
		for _, r := range t.Results {
			countUse(r, blk)
		}
	}

	// Mark rematerializable values: constants, params (already at IX+paramOff),
	// addresses of globals/funcs/locals, single-use/chainable OpFieldPtr/const OpIndexPtr/OpPtrAdd,
	// and single-use same-block same-width/widening/truncating OpConvert.
	for _, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		for _, v := range blk.Instrs {
			switch v.Op {
			case ir.OpConstInt, ir.OpAddrGlobal, ir.OpAddrFunc, ir.OpAddrLocal, ir.OpParam, ir.OpParamAddr:
				fc.valRemat[v.ID] = true
			case ir.OpFieldPtr:
				if fc.valRemat[v.Args[0].ID] || (!crossBlock[v.ID] && useCount[v.ID] <= 1) {
					fc.valRemat[v.ID] = true
				}
			case ir.OpIndexPtr, ir.OpPtrAdd:
				if _, okConst := constIntVal(v.Args[1]); okConst && (fc.valRemat[v.Args[0].ID] || (!crossBlock[v.ID] && useCount[v.ID] <= 1)) {
					fc.valRemat[v.ID] = true
				}
			case ir.OpConvert:
				if !crossBlock[v.ID] && v.Type.Kind != ir.TypeBool {
					src := v.Args[0]
					dstSz := z80ValSize(v.Type)
					srcSz := z80ValSize(src.Type)
					if dstSz == srcSz || (!src.Type.IsSigned() && dstSz > srcSz) {
						if useCount[v.ID] <= 1 {
							fc.valRemat[v.ID] = true
						} else if dstSz == 4 && srcSz <= 2 && !src.Type.IsSigned() {
							// Rematerialize unsigned index widening to 32-bit even across multiple
							// array accesses; reflect expanded uses on src so src is never forwarded.
							fc.valRemat[v.ID] = true
							useCount[src.ID] += useCount[v.ID] - 1
						}
					} else if useCount[v.ID] <= 1 && dstSz < srcSz {
						fc.valRemat[v.ID] = true
						// Also rematerialize single-use same-block uint8(u16 >> 8) as direct LD A, H!
						if dstSz == 1 && src.Op == ir.OpShr &&
							!crossBlock[src.ID] && useCount[src.ID] == 1 &&
							len(src.Args) == 2 && src.Args[1].Op == ir.OpConstInt &&
							src.Args[1].AuxInt == 8 && z80ValSize(src.Args[0].Type) == 2 {
							fc.valRemat[src.ID] = true
						}
					}
				}
			}
		}
		// Fuse single-use same-block OpCmp or OpBoolNot into TermIf.
		bt := fc.blockTerm(blk)
		if bt.Kind == ir.TermIf && bt.Cond != nil &&
			defBlock[bt.Cond.ID] == blk &&
			useCount[bt.Cond.ID] == 1 {
			switch bt.Cond.Op {
			case ir.OpCmp:
				fc.fusedCmp[bt.Cond.ID] = true
			case ir.OpBoolNot:
				fc.fusedNot[bt.Cond.ID] = true
			}
		}

		// Rematerialize single-use same-block 1B/2B global OpLoads past pure side-effect-free ops
		// directly into their consumer (OpStore, binary ALU, OpCmp, YMWrite/YMWriteOpRun/YMWriteFill),
		// avoiding IX spills/reloads via `LD A,(sym)`, `LD DE,(sym)`, and `LD HL,sym; ALU (HL)`.
		for ii, v := range blk.Instrs {
			if v.Op != ir.OpLoad || crossBlock[v.ID] || useCount[v.ID] != 1 {
				continue
			}
			sz := z80ValSize(v.Type)
			if sz != 1 && sz != 2 {
				continue
			}
			if _, _, ok := constGlobalAddr(v.Args[0]); !ok {
				continue
			}
			// Follow a single-use same-width rematerializable OpConvert wrapper (e.g. int16(ch.freq)).
			eff := v
			for jj := ii + 1; jj < len(blk.Instrs); jj++ {
				cand := blk.Instrs[jj]
				if cand.Op == ir.OpConvert && fc.valRemat[cand.ID] &&
					len(cand.Args) == 1 && cand.Args[0] == eff &&
					z80ValSize(cand.Type) == sz && !crossBlock[cand.ID] && useCount[cand.ID] == 1 {
					eff = cand
					continue
				}
				usesEff := false
				for _, a := range cand.Args {
					if a == eff {
						usesEff = true
						break
					}
				}
				if usesEff {
					switch cand.Op {
					case ir.OpStore:
						if len(cand.Args) == 2 && cand.Args[1] == eff && cand.Args[0] != eff &&
							eff.Type.Kind != ir.TypePtr && eff.Type.Kind != ir.TypeFunc {
							fc.valRemat[v.ID] = true
						}
					case ir.OpCall:
						hwName := z80HWIntrinsic(cand.AuxSymbol)
						if sz == 1 && (hwName == "YMWrite" || hwName == "YMWriteOpRun" || hwName == "YMWriteFill") &&
							len(cand.Args) >= 1 && cand.Args[0] == eff {
							fc.valRemat[v.ID] = true
						}
						if sz == 2 && hwName == "YMWriteOpRun" && len(cand.Args) == 4 && cand.Args[3] == eff {
							fc.valRemat[v.ID] = true
						}
						// Also rematerialize a global load passed as arg1 of a 2-arg fastcall when
						// loading it into E/DE will not clobber arg0 (sz0==2 or sz1==2)!
						if hwName == "" && fc.fastCall[cand.AuxSymbol] && len(cand.Args) == 2 &&
							cand.Args[1] == eff && cand.Args[0] != eff &&
							(sz == 2 || z80ValSize(cand.Args[0].Type) == 2) {
							fc.valRemat[v.ID] = true
						}
					case ir.OpAdd, ir.OpAnd, ir.OpOr, ir.OpXor:
						if len(cand.Args) == 2 && z80ValSize(cand.Type) == sz && cand.Args[0] != cand.Args[1] {
							fc.valRemat[v.ID] = true
						}
					case ir.OpSub:
						if len(cand.Args) == 2 && z80ValSize(cand.Type) == sz && cand.Args[1] == eff && cand.Args[0] != eff {
							fc.valRemat[v.ID] = true
						}
					case ir.OpCmp:
						if len(cand.Args) == 2 && z80ValSize(cand.Args[0].Type) == sz && !cand.Args[0].Type.IsSigned() &&
							cand.Args[0] != cand.Args[1] {
							if cand.Args[1] == eff && (cand.AuxCond == ir.CondEQ || cand.AuxCond == ir.CondNE ||
								cand.AuxCond == ir.CondULT || cand.AuxCond == ir.CondUGE) {
								fc.valRemat[v.ID] = true
							} else if cand.Args[0] == eff && (cand.AuxCond == ir.CondEQ || cand.AuxCond == ir.CondNE) {
								fc.valRemat[v.ID] = true
							}
						}
					}
					break
				}
				// Stop immediately on any memory-modifying or side-effecting instruction.
				switch cand.Op {
				case ir.OpStore, ir.OpMMIOStore, ir.OpMemCopy, ir.OpMemCopyDyn, ir.OpMemZero,
					ir.OpCall, ir.OpCallIndirect, ir.OpDisableIRQ, ir.OpEnableIRQ:
					jj = len(blk.Instrs)
				}
			}
		}

		// Rematerialize pure single-use 1-byte bit-extract chains rooted in a global OpLoad
		// (e.g. `(ch.hwID >> 2) & 1`) passed as the `part` argument of YMWrite/YMWriteOpRun/YMWriteFill,
		// so they evaluate directly into A after D/E are loaded instead of forcing IX spills!
		instrPos := make(map[int]int, len(blk.Instrs))
		for ii, ins := range blk.Instrs {
			instrPos[ins.ID] = ii
		}
		for ii, cand := range blk.Instrs {
			if cand.Op != ir.OpCall || len(cand.Args) < 1 {
				continue
			}
			hwName := z80HWIntrinsic(cand.AuxSymbol)
			if hwName != "YMWrite" && hwName != "YMWriteOpRun" && hwName != "YMWriteFill" {
				continue
			}
			cur := cand.Args[0]
			var chain []*ir.Value
			rootLoadIdx := -1
			for cur != nil && len(chain) < 4 {
				if crossBlock[cur.ID] || useCount[cur.ID] != 1 || z80ValSize(cur.Type) != 1 || fc.valRemat[cur.ID] {
					break
				}
				if cur.Op == ir.OpLoad {
					if _, _, ok := constGlobalAddr(cur.Args[0]); ok {
						if p, okP := instrPos[cur.ID]; okP {
							chain = append(chain, cur)
							rootLoadIdx = p
						}
					}
					break
				}
				if (cur.Op == ir.OpAnd || cur.Op == ir.OpOr || cur.Op == ir.OpXor || cur.Op == ir.OpShr || cur.Op == ir.OpShl) &&
					len(cur.Args) == 2 && cur.Args[1].Op == ir.OpConstInt {
					chain = append(chain, cur)
					cur = cur.Args[0]
					continue
				}
				break
			}
			if rootLoadIdx >= 0 && len(chain) >= 2 {
				safe := true
				for jj := rootLoadIdx + 1; jj < ii; jj++ {
					switch blk.Instrs[jj].Op {
					case ir.OpStore, ir.OpMMIOStore, ir.OpMemCopy, ir.OpMemCopyDyn, ir.OpMemZero,
						ir.OpCall, ir.OpCallIndirect, ir.OpDisableIRQ, ir.OpEnableIRQ:
						safe = false
					}
					if !safe {
						break
					}
				}
				if safe {
					for _, node := range chain {
						fc.valRemat[node.ID] = true
					}
				}
			}
		}

		// Fuse 1-byte global read-modify-write patterns:
		//   ld = OpLoad(global); op = OpOr/And/Add/Sub(ld, const); OpStore(global, op)
		// directly into `LD HL, sym; SET/RES/INC/DEC (HL)` (saves 3 B + 8-9 T, zero clobber on A!).
		for ii, st := range blk.Instrs {
			if st.Op != ir.OpStore || len(st.Args) != 2 {
				continue
			}
			op := st.Args[1]
			if op == nil || crossBlock[op.ID] || useCount[op.ID] != 1 || z80ValSize(op.Type) != 1 ||
				op.Type.Kind == ir.TypePtr || op.Type.Kind == ir.TypeFunc {
				continue
			}
			sym, addend, okG := constGlobalAddr(st.Args[0])
			if !okG {
				continue
			}
			if len(op.Args) != 2 {
				continue
			}
			lhs, rhs := op.Args[0], op.Args[1]
			if (op.Op == ir.OpAdd || op.Op == ir.OpAnd || op.Op == ir.OpOr) && lhs.Op == ir.OpConstInt && rhs.Op != ir.OpConstInt {
				lhs, rhs = rhs, lhs
			}
			if rhs.Op != ir.OpConstInt || lhs.Op != ir.OpLoad || crossBlock[lhs.ID] || useCount[lhs.ID] != 1 {
				continue
			}
			lsym, ladd, okL := constGlobalAddr(lhs.Args[0])
			if !okL || lsym != sym || ladd != addend {
				continue
			}
			imm := uint8(rhs.AuxInt)
			var info rmwInfo
			switch op.Op {
			case ir.OpAdd:
				if imm == 1 {
					info = rmwInfo{kind: rmwInc, sym: sym, addend: addend}
				}
			case ir.OpSub:
				if imm == 1 {
					info = rmwInfo{kind: rmwDec, sym: sym, addend: addend}
				}
			case ir.OpOr:
				if imm != 0 && (imm&(imm-1)) == 0 {
					var bit uint8
					for (imm >> bit) > 1 {
						bit++
					}
					info = rmwInfo{kind: rmwSet, bit: bit, sym: sym, addend: addend}
				}
			case ir.OpAnd:
				inv := ^imm
				if inv != 0 && (inv&(inv-1)) == 0 {
					var bit uint8
					for (inv >> bit) > 1 {
						bit++
					}
					info = rmwInfo{kind: rmwRes, bit: bit, sym: sym, addend: addend}
				}
			}
			if info.kind == rmwNone {
				continue
			}
			// Verify no side-effecting instruction sits between lhs (load) and st (store).
			ldIdx := -1
			for jj := ii - 1; jj >= 0; jj-- {
				if blk.Instrs[jj] == lhs {
					ldIdx = jj
					break
				}
				switch blk.Instrs[jj].Op {
				case ir.OpStore, ir.OpMMIOStore, ir.OpMemCopy, ir.OpMemCopyDyn, ir.OpMemZero,
					ir.OpCall, ir.OpCallIndirect, ir.OpDisableIRQ, ir.OpEnableIRQ:
					jj = -1
				}
			}
			if ldIdx >= 0 {
				fc.valRemat[lhs.ID] = true
				fc.valRemat[op.ID] = true
				fc.rmwStore[st.ID] = info
			}
		}

		// Identify single-use 1-byte / 2-byte values consumed immediately by the very next
		// emitted instruction or terminator so they stay in A/HL with zero stack spill/reload!
		emitted := make([]*ir.Value, 0, len(blk.Instrs))
		for _, v := range blk.Instrs {
			if fc.valRemat[v.ID] || fc.fusedCmp[v.ID] || fc.fusedNot[v.ID] || isStaticBoundsCheckEliminated(v) {
				continue
			}
			emitted = append(emitted, v)
		}
		for ei, v := range emitted {
			if crossBlock[v.ID] || useCount[v.ID] != 1 || v.Type == nil {
				continue
			}
			sz := z80ValSize(v.Type)
			if sz != 1 && sz != 2 {
				continue
			}
			if ei+1 < len(emitted) {
				if fc.canForwardToInstr(v, emitted[ei+1]) {
					fc.forwarded[v.ID] = true
				}
			} else if fc.canForwardToTerm(v, bt) {
				fc.forwarded[v.ID] = true
			}
		}
	}

	// Record which parameters are actually referenced and whether any SSA value requires a slot.
	// A 1B/2B return-join block param R(p){ return p } lives directly in A/HL: every incoming edge
	// loads its value into A/HL and jumps, so p needs no B/C register or IX slot at all.
	if !fc.isIRQ && !fc.hasRetPtr {
		for bi, blk := range fn.Blocks {
			if bi == 0 || fc.skipBlock[blk] || len(blk.Params) != 1 || len(blk.Instrs) != 0 {
				continue
			}
			p := blk.Params[0]
			sz := z80ValSize(p.Type)
			if (sz != 1 && sz != 2) || useCount[p.ID] != 1 {
				continue
			}
			rt := fc.blockTerm(blk)
			if rt.Kind == ir.TermRet && len(rt.Results) == 1 && rt.Results[0] == p {
				fc.forwarded[p.ID] = true
			}
		}
	}
	hasOtherSlots := hasUsedLocals
	for _, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		for _, bp := range blk.Params {
			if !fc.forwarded[bp.ID] {
				hasOtherSlots = true
			}
		}
		for _, v := range blk.Instrs {
			if v.Op == ir.OpParam && useCount[v.ID] > 0 {
				idx := int(v.AuxInt)
				if idx >= 0 && idx < len(paramUsed) {
					paramUsed[idx] = true
				}
			}
			if fc.valRemat[v.ID] || fc.fusedCmp[v.ID] || fc.fusedNot[v.ID] || fc.forwarded[v.ID] || v.Type == nil || v.Type.Kind == ir.TypeVoid {
				continue
			}
			if useCount[v.ID] == 0 && v.Type.Kind != ir.TypeTuple {
				fc.deadVal[v.ID] = true
				continue
			}
			hasOtherSlots = true
		}
	}

	// Frameless 1-arg fastcall: if a 1-param fastcall function has no other locals/spills
	// across any block and consumes its param directly from A/HL in the first emitted
	// instruction (or terminator) of the entry block, keep it live in A/HL with zero frame/BC cost!
	frameless1Arg := false
	if !fc.isIRQ && fc.isFastCall && len(fn.Params) == 1 && !fc.hasRetPtr &&
		!hasOtherSlots && !paramAddrTaken[0] && len(fn.Blocks) >= 1 {
		blk := fn.Blocks[0]
		var paramVal *ir.Value
		paramCount := 0
		for _, b0 := range fn.Blocks {
			for _, v := range b0.Instrs {
				if v.Op == ir.OpParam && v.AuxInt == 0 {
					paramVal = v
					paramCount++
				}
			}
		}
		var firstEmitted *ir.Value
		for _, v := range blk.Instrs {
			if !fc.valRemat[v.ID] && !fc.fusedCmp[v.ID] && !fc.fusedNot[v.ID] && !isStaticBoundsCheckEliminated(v) {
				firstEmitted = v
				break
			}
		}
		if paramCount == 0 || (paramCount == 1 && useCount[paramVal.ID] == 0) {
			frameless1Arg = true
		} else if paramCount == 1 && useCount[paramVal.ID] == 1 && !crossBlock[paramVal.ID] && defBlock[paramVal.ID] == blk {
			canFwd := false
			if firstEmitted != nil {
				canFwd = fc.canForwardToInstr(paramVal, firstEmitted)
			} else {
				canFwd = fc.canForwardToTerm(paramVal, fc.blockTerm(blk))
			}
			if canFwd {
				fc.forwarded[paramVal.ID] = true
				frameless1Arg = true
			}
		}
	}

	// Coalesce SSA phi classes, track per-instruction BC clobbers, and allocate hot variables to B/C/BC.
	allowBCReg := !fc.isIRQ && !fc.hasRetPtr && !frameless1Arg &&
		(hasOtherSlots || (fc.isFastCall && len(fn.Params) > 0))
	slotClasses := fc.allocRegsAndCoalesce(paramAddrTaken, allowBCReg)
	fc.savesBC = !fc.isIRQ && (fc.bodyClobbersBC || fc.hasRegAlloc)

	// Allocate local/param/SSA slots at negative IX offsets (skipping register-allocated values).
	var frame uint16
	allocSlot := func(sz int) int16 {
		if sz <= 0 {
			return 0
		}
		frame += uint16(sz)
		return -int16(frame)
	}

	if fc.isFastCall {
		// Fastcall parameters arrive in A/HL (arg0) and E/DE (arg1). Only spill params that
		// were not register-allocated to B/C/BC and not forwarded in A/HL.
		for i := range fn.Params {
			needSlot := paramAddrTaken[i] || (paramUsed[i] && fc.paramReg[i] == allocNone && !frameless1Arg)
			if needSlot {
				fc.needParamSlot[i] = true
				fc.paramOff[i] = allocSlot(2)
			}
		}
	} else {
		// Incoming stack args sit above saved IX (IX+0..1), optional saved BC (IX+2..3), and retAddr.
		pOff := fc.retPtrOff()
		if fc.hasRetPtr {
			pOff += 2 // hidden 16-bit tuple return buffer pointer at IX+4..5 (or IX+6..7 with saved BC)
		}
		for i, p := range fn.Params {
			fc.paramOff[i] = pOff
			pOff += int16(z80ArgStackSize(p.Type))
		}
	}

	for i, loc := range fn.Locals {
		if !fc.usedLocal[i] {
			continue
		}
		sz := int(loc.Type.Size)
		if sz == 0 {
			sz = 1
		}
		fc.localOff[i] = allocSlot(sz)
	}

	// Graph-color coalesced 1-byte and 2-byte SSA classes onto shared negative IX slots!
	// Non-interfering classes of the same size safely share one stack slot (or a non-interfering
	// spilled fastcall parameter's slot!), turning coalesced phi moves into zero-cost no-ops.
	classSlot := make(map[int]int16, len(slotClasses))
	var slots1 []int16
	var slots2 []int16
	for _, sc := range slotClasses {
		used := make(map[int16]bool)
		for nb := range sc.adjReps {
			if off, ok := classSlot[nb]; ok {
				used[off] = true
			}
		}
		var pool *[]int16
		if sc.size == 1 {
			pool = &slots1
		} else {
			pool = &slots2
		}
		var chosen int16
		found := false
		// Prefer sharing a coalesced, non-interfering spilled fastcall parameter slot!
		if fc.isFastCall && sc.prefParam >= 0 && sc.prefParam < len(fc.paramOff) &&
			fc.needParamSlot[sc.prefParam] && fc.paramReg[sc.prefParam] == allocNone &&
			z80ValSize(fn.Params[sc.prefParam].Type) == sc.size {
			poff := fc.paramOff[sc.prefParam]
			if !used[poff] {
				chosen = poff
				found = true
			}
		}
		if !found {
			for _, off := range *pool {
				if !used[off] {
					chosen = off
					found = true
					break
				}
			}
		}
		if !found {
			chosen = allocSlot(sc.size)
			*pool = append(*pool, chosen)
		}
		classSlot[sc.rep] = chosen
		for _, m := range sc.members {
			fc.valOff[m] = chosen
		}
	}

	// Allocate persistent negative IX slots for remaining (4-byte / tuple) cross-block values.
	for _, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		for _, bp := range blk.Params {
			if fc.forwarded[bp.ID] || fc.valRegMap[bp.ID] != allocNone || fc.valOff[bp.ID] != 0 {
				continue
			}
			fc.valOff[bp.ID] = allocSlot(z80ValSize(bp.Type))
		}
		for _, v := range blk.Instrs {
			if fc.valRemat[v.ID] || fc.fusedCmp[v.ID] || fc.fusedNot[v.ID] || fc.forwarded[v.ID] || fc.deadVal[v.ID] ||
				fc.valRegMap[v.ID] != allocNone || fc.valOff[v.ID] != 0 ||
				v.Type == nil || v.Type.Kind == ir.TypeVoid {
				continue
			}
			if crossBlock[v.ID] || v.Type.Kind == ir.TypeTuple {
				fc.valOff[v.ID] = allocSlot(z80ValSize(v.Type))
			}
		}
	}

	// Reuse a per-block temporary pool for single-block SSA values so frames stay tiny!
	tempBase := frame
	maxFrame := frame
	for _, blk := range fn.Blocks {
		if fc.skipBlock[blk] {
			continue
		}
		// Compute last instruction index within blk that uses each single-block value.
		lastUse := make(map[int]int)
		var recordUse func(v *ir.Value, idx int)
		recordUse = func(v *ir.Value, idx int) {
			if v == nil {
				return
			}
			if fc.valRemat[v.ID] || fc.fusedCmp[v.ID] || fc.fusedNot[v.ID] {
				for _, a := range v.Args {
					recordUse(a, idx)
				}
				return
			}
			if crossBlock[v.ID] {
				return
			}
			if defBlock[v.ID] == blk {
				lastUse[v.ID] = idx
			}
		}
		for idx, v := range blk.Instrs {
			if fc.valRemat[v.ID] || fc.fusedCmp[v.ID] || fc.fusedNot[v.ID] || isStaticBoundsCheckEliminated(v) {
				continue
			}
			for _, a := range v.Args {
				recordUse(a, idx)
			}
		}
		termIdx := len(blk.Instrs)
		t := fc.blockTerm(blk)
		recordUse(t.Cond, termIdx)
		recordUse(t.Tag, termIdx)
		for _, a := range t.Args {
			recordUse(a, termIdx)
		}
		for _, a := range t.ThenArgs {
			recordUse(a, termIdx)
		}
		for _, a := range t.ElseArgs {
			recordUse(a, termIdx)
		}
		for _, a := range t.DefaultArgs {
			recordUse(a, termIdx)
		}
		for _, c := range t.Cases {
			for _, a := range c.Args {
				recordUse(a, termIdx)
			}
		}
		for _, r := range t.Results {
			recordUse(r, termIdx)
		}

		// Simple interval-based free-list allocator for single-block temporaries.
		type freeSlot struct {
			off  int16
			size int
		}
		type liveTemp struct {
			id   int
			off  int16
			size int
			end  int
		}
		blkCursor := tempBase
		var free []freeSlot
		var live []liveTemp

		for idx, v := range blk.Instrs {
			// Expire temporaries whose last use was strictly before idx.
			kept := live[:0]
			for _, lt := range live {
				if lt.end < idx {
					free = append(free, freeSlot{off: lt.off, size: lt.size})
				} else {
					kept = append(kept, lt)
				}
			}
			live = kept

			if fc.valRemat[v.ID] || fc.fusedCmp[v.ID] || fc.fusedNot[v.ID] || fc.forwarded[v.ID] || fc.deadVal[v.ID] ||
				fc.valRegMap[v.ID] != allocNone || fc.valOff[v.ID] != 0 || crossBlock[v.ID] ||
				v.Type == nil || v.Type.Kind == ir.TypeVoid || v.Type.Kind == ir.TypeTuple {
				continue
			}
			sz := z80ValSize(v.Type)
			if sz <= 0 {
				continue
			}
			endIdx, used := lastUse[v.ID]
			if !used {
				endIdx = idx
			}
			var chosen int16
			found := false
			for fi, fs := range free {
				if fs.size == sz {
					chosen = fs.off
					free = append(free[:fi], free[fi+1:]...)
					found = true
					break
				}
			}
			if !found {
				blkCursor += uint16(sz)
				chosen = -int16(blkCursor)
				if blkCursor > maxFrame {
					maxFrame = blkCursor
				}
			}
			fc.valOff[v.ID] = chosen
			live = append(live, liveTemp{id: v.ID, off: chosen, size: sz, end: endIdx})
		}
	}

	fc.frameSize = maxFrame
	fc.noFrame = !fc.isIRQ && fc.frameSize == 0 && !fc.hasRetPtr && (len(fn.Params) == 0 || fc.isFastCall)
	return fc, nil
}

func constIntVal(v *ir.Value) (int64, bool) {
	if v == nil {
		return 0, false
	}
	if v.Op == ir.OpConstInt {
		return v.AuxInt, true
	}
	if v.Op == ir.OpConvert && len(v.Args) == 1 && v.Args[0].Op == ir.OpConstInt {
		src := v.Args[0]
		raw := src.AuxInt
		switch src.Type.Kind {
		case ir.TypeU8, ir.TypeBool:
			raw = int64(uint8(raw))
		case ir.TypeI8:
			raw = int64(int8(raw))
		case ir.TypeU16:
			raw = int64(uint16(raw))
		case ir.TypeI16:
			raw = int64(int16(raw))
		case ir.TypeU32:
			raw = int64(uint32(raw))
		case ir.TypeI32:
			raw = int64(int32(raw))
		}
		return raw, true
	}
	return 0, false
}

func (fc *funcCodegen) unwrapSameWidthConv(v *ir.Value) *ir.Value {
	for v != nil && v.Op == ir.OpConvert && fc.valRemat[v.ID] && len(v.Args) == 1 &&
		z80ValSize(v.Type) == z80ValSize(v.Args[0].Type) {
		v = v.Args[0]
	}
	return v
}

func (fc *funcCodegen) unwrapRematGlobalLoad(v *ir.Value) (string, int32, bool) {
	v = fc.unwrapSameWidthConv(v)
	if v != nil && v.Op == ir.OpLoad && fc.valRemat[v.ID] {
		return constGlobalAddr(v.Args[0])
	}
	return "", 0, false
}

func (fc *funcCodegen) stripZeroPtr(v *ir.Value) *ir.Value {
	for v != nil && fc.valRemat[v.ID] {
		if v.Op == ir.OpFieldPtr && v.AuxInt == 0 {
			v = v.Args[0]
			continue
		}
		if (v.Op == ir.OpPtrAdd || v.Op == ir.OpIndexPtr) && len(v.Args) == 2 {
			if c, ok := constIntVal(v.Args[1]); ok && c == 0 {
				v = v.Args[0]
				continue
			}
		}
		break
	}
	return v
}

// isPtrSafeForA reports whether loadVal16(ptr) preserves register A.
func (fc *funcCodegen) isPtrSafeForA(ptr *ir.Value) bool {
	if ptr == nil || fc.forwarded[ptr.ID] {
		return false
	}
	if _, _, ok := constGlobalAddr(ptr); ok {
		return true
	}
	ptr = fc.stripZeroPtr(ptr)
	if fc.isRegBC(ptr) {
		return true
	}
	switch ptr.Op {
	case ir.OpConstInt, ir.OpAddrGlobal, ir.OpAddrFunc:
		return true
	case ir.OpParam:
		off := fc.paramOff[int(ptr.AuxInt)]
		return z80ValSize(ptr.Type) == 2 && off >= -128 && off+1 <= 127
	case ir.OpLoad:
		if fc.valRemat[ptr.ID] {
			_, _, ok := constGlobalAddr(ptr.Args[0])
			return ok
		}
		off := fc.valOff[ptr.ID]
		return z80ValSize(ptr.Type) == 2 && off >= -128 && off+1 <= 127
	case ir.OpFieldPtr:
		return fc.valRemat[ptr.ID] && fc.isPtrSafeForA(ptr.Args[0])
	case ir.OpPtrAdd, ir.OpIndexPtr:
		if fc.valRemat[ptr.ID] && len(ptr.Args) == 2 {
			if _, ok := constIntVal(ptr.Args[1]); ok {
				return fc.isPtrSafeForA(ptr.Args[0])
			}
		}
		return false
	default:
		if fc.valRemat[ptr.ID] {
			return false
		}
		off := fc.valOff[ptr.ID]
		return z80ValSize(ptr.Type) == 2 && off >= -128 && off+1 <= 127
	}
}

// isPtrSafeForDE reports whether loadVal16(ptr) preserves register pair DE.
func (fc *funcCodegen) isPtrSafeForDE(ptr *ir.Value) bool {
	if ptr == nil || fc.forwarded[ptr.ID] {
		return false
	}
	if _, _, ok := constGlobalAddr(ptr); ok {
		return true
	}
	ptr = fc.stripZeroPtr(ptr)
	if fc.isRegBC(ptr) {
		return true
	}
	switch ptr.Op {
	case ir.OpConstInt, ir.OpAddrGlobal, ir.OpAddrFunc:
		return true
	case ir.OpParam:
		off := fc.paramOff[int(ptr.AuxInt)]
		return z80ValSize(ptr.Type) == 2 && off >= -128 && off+1 <= 127
	case ir.OpLoad:
		if fc.valRemat[ptr.ID] {
			_, _, ok := constGlobalAddr(ptr.Args[0])
			return ok
		}
		off := fc.valOff[ptr.ID]
		return z80ValSize(ptr.Type) == 2 && off >= -128 && off+1 <= 127
	case ir.OpFieldPtr:
		return fc.valRemat[ptr.ID] && ptr.AuxInt >= 0 && ptr.AuxInt <= 3 && fc.isPtrSafeForDE(ptr.Args[0])
	case ir.OpPtrAdd:
		if fc.valRemat[ptr.ID] && len(ptr.Args) == 2 {
			if c, ok := constIntVal(ptr.Args[1]); ok && c >= 0 && c <= 3 {
				return fc.isPtrSafeForDE(ptr.Args[0])
			}
		}
		return false
	case ir.OpIndexPtr:
		if fc.valRemat[ptr.ID] && len(ptr.Args) == 2 {
			if c, ok := constIntVal(ptr.Args[1]); ok && c*ptr.AuxInt >= 0 && c*ptr.AuxInt <= 3 {
				return fc.isPtrSafeForDE(ptr.Args[0])
			}
		}
		return false
	default:
		if fc.valRemat[ptr.ID] {
			return false
		}
		off := fc.valOff[ptr.ID]
		return z80ValSize(ptr.Type) == 2 && off >= -128 && off+1 <= 127
	}
}

// canLoad16ToDE reports whether v (2-byte scalar/ptr) can be loaded directly into DE
// without clobbering A or HL.
func (fc *funcCodegen) canLoad16ToDE(v *ir.Value) bool {
	v = fc.unwrapSameWidthConv(v)
	if v == nil || fc.forwarded[v.ID] {
		return false
	}
	if _, _, ok := constGlobalAddr(v); ok {
		return true
	}
	if fc.isRegBC(v) {
		return true
	}
	switch v.Op {
	case ir.OpConstInt, ir.OpAddrGlobal, ir.OpAddrFunc:
		return true
	case ir.OpLoad:
		if fc.valRemat[v.ID] {
			_, _, ok := constGlobalAddr(v.Args[0])
			return ok
		}
		off := fc.valOff[v.ID]
		return z80ValSize(v.Type) == 2 && off >= -128 && off+1 <= 127
	case ir.OpParam:
		off := fc.paramOff[int(v.AuxInt)]
		if z80ValSize(v.Type) == 1 {
			return off >= -128 && off <= 127
		}
		return z80ValSize(v.Type) == 2 && off >= -128 && off+1 <= 127
	case ir.OpConvert:
		if fc.valRemat[v.ID] && len(v.Args) == 1 && z80ValSize(v.Args[0].Type) == 1 && !v.Args[0].Type.IsSigned() {
			src := v.Args[0]
			if _, ok := fc.valReg(src); ok {
				return true
			}
			if !fc.forwarded[src.ID] && !fc.valRemat[src.ID] {
				off := fc.valOff[src.ID]
				return off >= -128 && off <= 127
			}
			if src.Op == ir.OpParam && !fc.forwarded[src.ID] {
				off := fc.paramOff[int(src.AuxInt)]
				return off >= -128 && off <= 127
			}
		}
		return false
	default:
		if fc.valRemat[v.ID] {
			return false
		}
		off := fc.valOff[v.ID]
		if z80ValSize(v.Type) == 1 {
			return off >= -128 && off <= 127
		}
		return z80ValSize(v.Type) == 2 && off >= -128 && off+1 <= 127
	}
}

// loadVal16ToDE loads a 16-bit value into DE without clobbering A or HL (requires canLoad16ToDE(v)).
func (fc *funcCodegen) loadVal16ToDE(v *ir.Value) {
	b := fc.b
	v = fc.unwrapSameWidthConv(v)
	if sym, addend, ok := constGlobalAddr(v); ok {
		b.LD16Sym(RegDE, sym, addend)
		return
	}
	if fc.isRegBC(v) {
		b.LDRR(RegD, RegB)
		b.LDRR(RegE, RegC)
		return
	}
	if r, ok := fc.valReg(v); ok {
		b.LDRR(RegE, r)
		b.LDRN(RegD, 0)
		return
	}
	switch v.Op {
	case ir.OpConstInt:
		b.LD16Imm(RegDE, uint16(v.AuxInt))
		return
	case ir.OpAddrGlobal, ir.OpAddrFunc:
		b.LD16Sym(RegDE, v.AuxSymbol, 0)
		return
	case ir.OpLoad:
		if fc.valRemat[v.ID] {
			if sym, addend, ok := constGlobalAddr(v.Args[0]); ok {
				b.LD16IndSym(RegDE, sym, addend)
				return
			}
		}
	case ir.OpParam:
		off := fc.paramOff[int(v.AuxInt)]
		if z80ValSize(v.Type) == 1 {
			b.LDRIX(RegE, int8(off))
			b.LDRN(RegD, 0)
			return
		}
		b.LDRIX(RegE, int8(off))
		b.LDRIX(RegD, int8(off+1))
		return
	case ir.OpConvert:
		if fc.valRemat[v.ID] && len(v.Args) == 1 && z80ValSize(v.Args[0].Type) == 1 {
			src := v.Args[0]
			if r, ok := fc.valReg(src); ok {
				b.LDRR(RegE, r)
				b.LDRN(RegD, 0)
				return
			}
			off := fc.valOff[src.ID]
			if src.Op == ir.OpParam {
				off = fc.paramOff[int(src.AuxInt)]
			}
			b.LDRIX(RegE, int8(off))
			b.LDRN(RegD, 0)
			return
		}
	}
	off := fc.valOff[v.ID]
	if z80ValSize(v.Type) == 1 {
		b.LDRIX(RegE, int8(off))
		b.LDRN(RegD, 0)
		return
	}
	b.LDRIX(RegE, int8(off))
	b.LDRIX(RegD, int8(off+1))
}

func (fc *funcCodegen) isFwdTarget(arg, v *ir.Value) bool {
	if arg == v {
		return true
	}
	if arg != nil && arg.Op == ir.OpConvert && fc.valRemat[arg.ID] && len(arg.Args) == 1 {
		return fc.isFwdTarget(arg.Args[0], v)
	}
	if arg != nil && arg.Op == ir.OpShr && fc.valRemat[arg.ID] && len(arg.Args) == 2 {
		return fc.isFwdTarget(arg.Args[0], v)
	}
	return false
}

func (fc *funcCodegen) canForwardToInstr(v, next *ir.Value) bool {
	if next == nil {
		return false
	}
	sz := z80ValSize(v.Type)
	switch next.Op {
	case ir.OpCopy, ir.OpNeg, ir.OpNot, ir.OpBoolNot, ir.OpConvert:
		return len(next.Args) == 1 && fc.isFwdTarget(next.Args[0], v)
	case ir.OpFieldPtr:
		return len(next.Args) == 1 && fc.isFwdTarget(next.Args[0], v) && sz == 2
	case ir.OpLoad:
		return len(next.Args) == 1 && fc.isFwdTarget(next.Args[0], v) && sz == 2
	case ir.OpStore:
		if len(next.Args) != 2 {
			return false
		}
		valSz := z80ValSize(next.Args[1].Type)
		isPtrMem := next.Args[1].Type.Kind == ir.TypePtr || next.Args[1].Type.Kind == ir.TypeFunc
		// Forward destination pointer in HL when storing a 1-byte or 2-byte HL-safe value!
		if next.Args[0] == v && sz == 2 && !isPtrMem {
			if valSz == 1 {
				if next.Args[1].Op == ir.OpConstInt ||
					(fc.fastNearSlot(next.Args[1]) && !fc.forwarded[next.Args[1].ID]) ||
					func() bool { _, _, ok := fc.unwrapRematGlobalLoad(next.Args[1]); return ok }() {
					return true
				}
			} else if valSz == 2 && fc.canLoad16ToDE(next.Args[1]) {
				return true
			}
		}
		if !fc.isFwdTarget(next.Args[1], v) {
			return false
		}
		if isPtrMem {
			return false
		}
		if _, _, ok := constGlobalAddr(next.Args[0]); ok {
			return true
		}
		if loff, ok := fc.constLocalOff(next.Args[0]); ok {
			return loff >= -128 && loff+int16(valSz)-1 <= 127
		}
		// Forward 1B (in A) when destination pointer is A-safe, or 2B (in HL) when DE-safe!
		if !fc.isFwdTarget(next.Args[0], v) {
			if valSz == 1 && fc.isPtrSafeForA(next.Args[0]) {
				return true
			}
			if valSz == 2 && fc.isPtrSafeForDE(next.Args[0]) {
				return true
			}
		}
		return false
	case ir.OpMMIOLoad:
		return len(next.Args) == 1 && fc.isFwdTarget(next.Args[0], v) && sz == 2
	case ir.OpMMIOStore:
		return len(next.Args) == 2 && fc.isFwdTarget(next.Args[1], v) && next.Args[0].Op == ir.OpConstInt
	case ir.OpAdd, ir.OpSub, ir.OpAnd, ir.OpOr, ir.OpXor:
		if len(next.Args) != 2 {
			return false
		}
		lhs, rhs := next.Args[0], next.Args[1]
		if (next.Op == ir.OpAdd || next.Op == ir.OpAnd || next.Op == ir.OpOr || next.Op == ir.OpXor) &&
			lhs.Op == ir.OpConstInt && rhs.Op != ir.OpConstInt {
			lhs, rhs = rhs, lhs
		}
		nsz := z80ValSize(next.Type)
		if rhs.Op == ir.OpConstInt {
			return fc.isFwdTarget(lhs, v)
		}
		if nsz == 2 {
			if fc.isFwdTarget(lhs, v) {
				return true
			}
			// Commutative 16-bit ops can swap so a forwarded rhs stays in HL.
			if (next.Op == ir.OpAdd || next.Op == ir.OpAnd || next.Op == ir.OpOr || next.Op == ir.OpXor) &&
				fc.isFwdTarget(rhs, v) && !fc.isFwdTarget(lhs, v) {
				return true
			}
			return false
		}
		if nsz == 1 {
			_, _, rhsRemat := fc.unwrapRematGlobalLoad(rhs)
			_, _, lhsRemat := fc.unwrapRematGlobalLoad(lhs)
			if (fc.fastNearSlot(rhs) && !fc.forwarded[rhs.ID]) || rhsRemat {
				if fc.isFwdTarget(lhs, v) {
					return true
				}
			}
			// Commutative 8-bit ops can swap so a forwarded rhs stays in A while lhs is (IX+d)/r/(HL).
			if (next.Op == ir.OpAdd || next.Op == ir.OpAnd || next.Op == ir.OpOr || next.Op == ir.OpXor) &&
				((fc.fastNearSlot(lhs) && !fc.forwarded[lhs.ID]) || lhsRemat) &&
				fc.isFwdTarget(rhs, v) && !fc.isFwdTarget(lhs, v) {
				return true
			}
			return fc.isFwdTarget(rhs, v)
		}
		return false
	case ir.OpMul:
		return len(next.Args) == 2 && z80ValSize(next.Type) <= 2 && fc.isFwdTarget(next.Args[0], v)
	case ir.OpShl, ir.OpShr, ir.OpSar:
		if len(next.Args) != 2 || !fc.isFwdTarget(next.Args[0], v) || next.Args[1].Op != ir.OpConstInt {
			return false
		}
		cnt := int(next.Args[1].AuxInt)
		nsz := z80ValSize(next.Type)
		return nsz == 1 || (nsz == 2 && (cnt <= 4 || (cnt >= 8 && cnt <= 11)))
	case ir.OpCmp:
		return fc.canForwardToCmp(v, next)
	case ir.OpCall:
		switch z80HWIntrinsic(next.AuxSymbol) {
		case "YMWrite":
			if len(next.Args) != 3 {
				return false
			}
			partArg, regArg, valArg := next.Args[0], next.Args[1], next.Args[2]
			if fc.isFwdTarget(partArg, v) {
				return false
			}
			// Match tryEmitHWIntrinsic load order so forwarded value stays in A/HL.
			switch {
			case regArg.Op == ir.OpConstInt && valArg.Op != ir.OpConstInt:
				return fc.isFwdTarget(valArg, v)
			case valArg.Op == ir.OpConstInt && regArg.Op != ir.OpConstInt:
				return fc.isFwdTarget(regArg, v)
			case regArg.Op != ir.OpConstInt && valArg.Op != ir.OpConstInt:
				if fc.fastNearSlot(valArg) && !fc.forwarded[valArg.ID] && !fc.isFwdTarget(valArg, v) {
					return fc.isFwdTarget(regArg, v)
				}
				if fc.fastNearSlot(regArg) && !fc.forwarded[regArg.ID] && !fc.isFwdTarget(regArg, v) {
					return fc.isFwdTarget(valArg, v)
				}
				return fc.isFwdTarget(regArg, v)
			}
			return false
		case "YMWriteOpRun":
			if len(next.Args) != 4 {
				return false
			}
			partArg, regArg, cntArg, offArg := next.Args[0], next.Args[1], next.Args[2], next.Args[3]
			if fc.isFwdTarget(partArg, v) {
				return false
			}
			lateOff := offArg.Op == ir.OpConstInt || fc.isRegBC(offArg) ||
				func() bool { _, _, ok := fc.unwrapRematGlobalLoad(offArg); return ok }()
			if !lateOff {
				return fc.isFwdTarget(offArg, v) && !fc.isFwdTarget(regArg, v) && !fc.isFwdTarget(cntArg, v)
			}
			if regArg.Op != ir.OpConstInt {
				return fc.isFwdTarget(regArg, v) && !fc.isFwdTarget(cntArg, v) && !fc.isFwdTarget(offArg, v)
			}
			if cntArg.Op != ir.OpConstInt {
				return fc.isFwdTarget(cntArg, v) && !fc.isFwdTarget(offArg, v)
			}
			return false
		case "YMWriteFill":
			if len(next.Args) != 5 {
				return false
			}
			partArg, regArg, stepArg, cntArg, valArg := next.Args[0], next.Args[1], next.Args[2], next.Args[3], next.Args[4]
			if fc.isFwdTarget(partArg, v) {
				return false
			}
			constHL := stepArg.Op == ir.OpConstInt && valArg.Op == ir.OpConstInt
			if !constHL {
				return fc.isFwdTarget(stepArg, v) && !fc.isFwdTarget(valArg, v) && !fc.isFwdTarget(regArg, v) && !fc.isFwdTarget(cntArg, v)
			}
			if regArg.Op != ir.OpConstInt {
				return fc.isFwdTarget(regArg, v) && !fc.isFwdTarget(cntArg, v)
			}
			if cntArg.Op != ir.OpConstInt {
				return fc.isFwdTarget(cntArg, v)
			}
			return false
		case "StoreByte":
			if len(next.Args) != 2 {
				return false
			}
			if next.Args[0].Op == ir.OpConstInt {
				return fc.isFwdTarget(next.Args[1], v)
			}
			if fc.isFwdTarget(next.Args[1], v) && !fc.isFwdTarget(next.Args[0], v) {
				return fc.isRegSafeLoad8(next.Args[0])
			}
			return fc.isFwdTarget(next.Args[0], v)
		case "PSGWrite", "SetDataBank", "Read8", "ReadData8", "ReadData16", "LoadByte":
			return len(next.Args) == 1 && fc.isFwdTarget(next.Args[0], v)
		case "YMStatus", "PendingCmd", "CmdArg", "AckCmd", "BoundDataOffset", "BoundDataBank":
			return false
		}
		if !fc.fastCall[next.AuxSymbol] {
			if len(next.Args) != 1 || !fc.isFwdTarget(next.Args[0], v) {
				return false
			}
			if callee := fc.unitFuncs[next.AuxSymbol]; callee != nil && len(callee.Params) == 1 && callee.Params[0].Type.IsAggregate() {
				return false
			}
			return true
		}
		if len(next.Args) == 1 {
			return fc.isFwdTarget(next.Args[0], v)
		}
		if len(next.Args) == 2 {
			// In 2-arg fastcall:
			// - if args[0] is const, args[1] loads first;
			// - if args[1] is forwarded and args[0] can be loaded without clobbering E/DE, args[1] stays forwarded;
			// - otherwise args[0] loads first!
			if next.Args[0].Op == ir.OpConstInt {
				return fc.isFwdTarget(next.Args[1], v)
			}
			if fc.isFwdTarget(next.Args[1], v) && !fc.isFwdTarget(next.Args[0], v) {
				sz0 := z80ValSize(next.Args[0].Type)
				sz1 := z80ValSize(next.Args[1].Type)
				if sz1 == 1 && ((sz0 == 1 && fc.isRegSafeLoad8(next.Args[0])) || (sz0 == 2 && fc.isPtrSafeForDE(next.Args[0]))) {
					return true
				}
				if sz1 == 2 && ((sz0 == 1 && fc.isRegSafeLoad8(next.Args[0])) || (sz0 == 2 && fc.isPtrSafeForDE(next.Args[0]))) {
					return true
				}
			}
			return fc.isFwdTarget(next.Args[0], v)
		}
		return false
	case ir.OpIndexPtr:
		return len(next.Args) == 2 && fc.isFwdTarget(next.Args[1], v) && next.Args[1].Op != ir.OpConstInt && sz <= 2
	case ir.OpMemCopy:
		if len(next.Args) != 2 || sz != 2 {
			return false
		}
		if _, _, ok := constGlobalAddr(next.Args[0]); ok {
			return fc.isFwdTarget(next.Args[1], v)
		}
		if _, _, ok := constGlobalAddr(next.Args[1]); ok {
			return fc.isFwdTarget(next.Args[0], v)
		}
		return fc.isFwdTarget(next.Args[0], v)
	}
	return false
}

func (fc *funcCodegen) canForwardToCmp(v, cmp *ir.Value) bool {
	if len(cmp.Args) != 2 {
		return false
	}
	sz := z80ValSize(cmp.Args[0].Type)
	// Allow forwarding a1 for symmetric 1B/2B EQ/NE comparisons (emitCmpFlags swaps a0/a1),
	// or for any unsigned 1B comparison when a0 can be loaded into A without clobbering D!
	if !fc.isFwdTarget(cmp.Args[0], v) {
		if fc.isFwdTarget(cmp.Args[1], v) {
			if cmp.AuxCond == ir.CondEQ || cmp.AuxCond == ir.CondNE {
				if sz == 2 {
					return true
				}
				if sz == 1 && !cmp.Args[0].Type.IsSigned() {
					_, _, a0Remat := fc.unwrapRematGlobalLoad(cmp.Args[0])
					if (fc.fastNearSlot(cmp.Args[0]) && !fc.forwarded[cmp.Args[0].ID]) || a0Remat {
						return true
					}
				}
			}
			if sz == 1 && !cmp.Args[0].Type.IsSigned() &&
				(cmp.AuxCond == ir.CondULT || cmp.AuxCond == ir.CondUGE || cmp.AuxCond == ir.CondUGT || cmp.AuxCond == ir.CondULE) &&
				fc.isRegSafeLoad8(cmp.Args[0]) && !fc.isFwdTarget(cmp.Args[0], v) {
				return true
			}
		}
		return false
	}
	if cmp.Args[1].Op != ir.OpConstInt {
		// Allow forwarding a0 for unsigned 1-byte comparison when a1 is a near IX slot or remat global load.
		_, _, a1Remat := fc.unwrapRematGlobalLoad(cmp.Args[1])
		if sz == 1 && !cmp.Args[0].Type.IsSigned() &&
			(cmp.AuxCond == ir.CondEQ || cmp.AuxCond == ir.CondNE || cmp.AuxCond == ir.CondULT || cmp.AuxCond == ir.CondUGE) &&
			((fc.fastNearSlot(cmp.Args[1]) && !fc.forwarded[cmp.Args[1].ID]) || a1Remat) &&
			!fc.isFwdTarget(cmp.Args[1], v) {
			return true
		}
		// Allow forwarding a0 in HL for non-swapped 2-byte comparisons (emitCmpFlags loads a0 first).
		if sz == 2 &&
			(cmp.AuxCond == ir.CondEQ || cmp.AuxCond == ir.CondNE || cmp.AuxCond == ir.CondLT ||
				cmp.AuxCond == ir.CondGE || cmp.AuxCond == ir.CondULT || cmp.AuxCond == ir.CondUGE) &&
			!fc.isFwdTarget(cmp.Args[1], v) {
			return true
		}
		return false
	}
	switch cmp.AuxCond {
	case ir.CondGT, ir.CondLE:
		if sz == 1 {
			return int8(cmp.Args[1].AuxInt) < 127
		}
		if sz == 2 {
			return int16(cmp.Args[1].AuxInt) < 32767
		}
		return false
	case ir.CondUGT, ir.CondULE:
		if sz == 1 && !cmp.Args[0].Type.IsSigned() {
			return uint64(uint8(cmp.Args[1].AuxInt)) < 255
		}
		if sz == 2 && !cmp.Args[0].Type.IsSigned() {
			return uint16(cmp.Args[1].AuxInt) < 0xFFFF
		}
		return false
	}
	return true
}

func (fc *funcCodegen) canForwardToTerm(v *ir.Value, term ir.Terminator) bool {
	sz := z80ValSize(v.Type)
	switch term.Kind {
	case ir.TermJump:
		return len(term.Args) == 1 && fc.isFwdTarget(term.Args[0], v)
	case ir.TermIf:
		if fc.isFwdTarget(term.Cond, v) {
			return sz == 1
		}
		if term.Cond != nil && fc.fusedNot[term.Cond.ID] && len(term.Cond.Args) == 1 && fc.isFwdTarget(term.Cond.Args[0], v) {
			return sz == 1
		}
		if term.Cond != nil && fc.fusedCmp[term.Cond.ID] && fc.canForwardToCmp(v, term.Cond) {
			return true
		}
	case ir.TermSwitch:
		if fc.isFwdTarget(term.Tag, v) && (sz == 1 || sz == 2) {
			for _, c := range term.Cases {
				if len(c.Args) > 0 {
					return false
				}
			}
			return true
		}
	case ir.TermRet:
		return len(term.Results) == 1 && fc.isFwdTarget(term.Results[0], v)
	}
	return false
}

func (fc *funcCodegen) useRT(name string) {
	fc.needRT[name] = true
}

func (fc *funcCodegen) nextLbl(prefix string) string {
	fc.lblSeq++
	return fmt.Sprintf(".L_f%d_%s_%d", fc.fnIdx, prefix, fc.lblSeq)
}

func (fc *funcCodegen) blockLbl(blk *ir.BasicBlock) string {
	return fmt.Sprintf(".L_f%d_b%d", fc.fnIdx, blk.ID)
}

func (fc *funcCodegen) emit() error {
	b := fc.b

	// Prologue.
	if fc.savesBC {
		b.PUSH(PushBC)
	}
	if fc.isFastCall {
		if len(fc.fn.Params) >= 1 {
			if fc.paramReg[0] == allocBC {
				b.LDRR(RegB, RegH)
				b.LDRR(RegC, RegL)
			} else if r, ok := fc.paramReg[0].reg8(); ok {
				b.LDRR(r, RegA)
			}
		}
		if len(fc.fn.Params) >= 2 {
			if fc.paramReg[1] == allocBC {
				b.LDRR(RegB, RegD)
				b.LDRR(RegC, RegE)
			} else if r, ok := fc.paramReg[1].reg8(); ok {
				b.LDRR(r, RegE)
			}
		}
	}
	if !fc.noFrame {
		if fc.isIRQ {
			b.PUSH(PushAF)
			b.PUSH(PushBC)
			b.PUSH(PushDE)
			b.PUSH(PushHL)
			b.PUSHIY()
			b.PUSHIX()
			b.LDIXImm(0)
			b.ADDIXSP()
		} else {
			fc.useRT("__z80_enter")
			b.RST(0x08)
		}
		var pushedParams uint16
		if fc.isFastCall {
			if len(fc.fn.Params) >= 1 && fc.needParamSlot[0] {
				if z80ValSize(fc.fn.Params[0].Type) == 1 {
					b.LDRR(RegL, RegA)
				}
				b.PUSH(PushHL)
				pushedParams += 2
			}
			if len(fc.fn.Params) >= 2 && fc.needParamSlot[1] {
				b.PUSH(PushDE)
				pushedParams += 2
			}
		}
		remFrame := fc.frameSize - pushedParams
		if remFrame > 0 {
			if remFrame <= 6 {
				for remFrame >= 2 {
					b.PUSH(PushHL)
					remFrame -= 2
				}
				if remFrame == 1 {
					b.DEC16(RegSP)
				}
			} else {
				b.LD16Imm(RegHL, uint16(-int16(remFrame)))
				b.ADDHL(RegSP)
				b.LDSPHL()
			}
		}
	}

	// Zero-initialize only live local aggregate/scalar slots (Go guarantees zero-initialized locals).
	{
		var minLocal int16
		var maxLocal int16
		foundLocal := false
		for i, loc := range fc.fn.Locals {
			if !fc.usedLocal[i] {
				continue
			}
			lo := fc.localOff[i]
			sz := int16(loc.Type.Size)
			if sz == 0 {
				sz = 1
			}
			hi := lo + sz
			if !foundLocal || lo < minLocal {
				minLocal = lo
			}
			if !foundLocal || hi > maxLocal {
				maxLocal = hi
			}
			foundLocal = true
		}
		if foundLocal {
			zeroBytes := uint16(maxLocal - minLocal)
			if zeroBytes <= 6 && minLocal >= -128 && maxLocal-1 <= 127 {
				for off := minLocal; off < maxLocal; off++ {
					b.LDIXN(int8(off), 0)
				}
			} else if zeroBytes > 0 {
				fc.emitAddrIX(minLocal) // HL = IX + minLocal
				b.LD16Imm(RegBC, zeroBytes)
				fc.useRT("__z80_memzero")
				b.CALLSym("__z80_memzero")
			}
		}
	}

	order := fc.threadAndOrderBlocks()
	for bi, blk := range order {
		b.Label(fc.blockLbl(blk))
		for _, v := range blk.Instrs {
			if fc.valRemat[v.ID] || fc.fusedCmp[v.ID] || fc.fusedNot[v.ID] {
				continue
			}
			if err := fc.emitValue(v); err != nil {
				return err
			}
		}
		var nextBlk *ir.BasicBlock
		if bi+1 < len(order) {
			nextBlk = order[bi+1]
		}
		if err := fc.emitTerm(fc.blockTerm(blk), nextBlk); err != nil {
			return err
		}
	}

	// Non-IRQ functions emit inline RET or 1-byte RST 10h/18h at every TermRet.
	// Only IRQ handlers need a shared multi-register epilogue label.
	if !fc.isIRQ {
		return nil
	}
	b.Label(fc.epilogue)
	if fc.frameSize > 0 {
		b.LDSPIX()
	}
	b.POPIX()
	b.POPIY()
	b.POP(PushHL)
	b.POP(PushDE)
	b.POP(PushBC)
	b.POP(PushAF)
	b.EI()
	b.RETI()
	return nil
}

// --- Frame & value load/store helpers ---

// emitAddrIX computes HL = IX + off (clobbers DE).
func (fc *funcCodegen) emitAddrIX(off int16) {
	fc.b.PUSHIX()
	fc.b.POP(PushHL)
	if off != 0 {
		fc.b.LD16Imm(RegDE, uint16(off))
		fc.b.ADDHL(RegDE)
	}
}

func (fc *funcCodegen) loadByteIX(off int16, dst Reg8) {
	if off >= -128 && off <= 127 {
		fc.b.LDRIX(dst, int8(off))
		return
	}
	fc.b.PUSH(PushHL)
	fc.b.PUSH(PushDE)
	fc.emitAddrIX(off)
	if dst == RegA {
		fc.b.LDRR(RegA, RegIndHL)
		fc.b.POP(PushDE)
		fc.b.POP(PushHL)
		return
	}
	fc.b.LDRR(RegA, RegIndHL)
	fc.b.POP(PushDE)
	fc.b.POP(PushHL)
	fc.b.LDRR(dst, RegA)
}

func (fc *funcCodegen) storeByteIX(off int16, src Reg8) {
	if off >= -128 && off <= 127 {
		fc.b.LDIXR(int8(off), src)
		return
	}
	fc.b.PUSH(PushAF)
	if src != RegA {
		fc.b.LDRR(RegA, src)
	}
	fc.b.PUSH(PushHL)
	fc.b.PUSH(PushDE)
	fc.emitAddrIX(off)
	fc.b.LDRR(RegIndHL, RegA)
	fc.b.POP(PushDE)
	fc.b.POP(PushHL)
	fc.b.POP(PushAF)
}

func (fc *funcCodegen) load16IX(off int16) {
	if off >= -128 && off+1 <= 127 {
		fc.b.LDRIX(RegL, int8(off))
		fc.b.LDRIX(RegH, int8(off+1))
		return
	}
	fc.b.PUSH(PushDE)
	fc.emitAddrIX(off)
	fc.b.LDRR(RegE, RegIndHL)
	fc.b.INC16(RegHL)
	fc.b.LDRR(RegH, RegIndHL)
	fc.b.LDRR(RegL, RegE)
	fc.b.POP(PushDE)
}

func (fc *funcCodegen) store16IX(off int16) {
	if off >= -128 && off+1 <= 127 {
		fc.b.LDIXR(int8(off), RegL)
		fc.b.LDIXR(int8(off+1), RegH)
		return
	}
	fc.b.PUSH(PushBC)
	fc.b.LDRR(RegB, RegH)
	fc.b.LDRR(RegC, RegL)
	fc.b.PUSH(PushDE)
	fc.emitAddrIX(off)
	fc.b.LDRR(RegIndHL, RegC)
	fc.b.INC16(RegHL)
	fc.b.LDRR(RegIndHL, RegB)
	fc.b.POP(PushDE)
	fc.b.LDRR(RegH, RegB)
	fc.b.LDRR(RegL, RegC)
	fc.b.POP(PushBC)
}

// load32IX loads a 32-bit little-endian value from IX+off into DE:HL (HL=lo16, DE=hi16).
func (fc *funcCodegen) load32IX(off int16) {
	if off >= -128 && off+3 <= 127 {
		fc.b.LDRIX(RegL, int8(off))
		fc.b.LDRIX(RegH, int8(off+1))
		fc.b.LDRIX(RegE, int8(off+2))
		fc.b.LDRIX(RegD, int8(off+3))
		return
	}
	fc.emitAddrIX(off)
	fc.useRT("__z80_load32")
	fc.b.CALLSym("__z80_load32")
}

// store32IX stores DE:HL (HL=lo16, DE=hi16) to IX+off.
func (fc *funcCodegen) store32IX(off int16) {
	if off >= -128 && off+3 <= 127 {
		fc.b.LDIXR(int8(off), RegL)
		fc.b.LDIXR(int8(off+1), RegH)
		fc.b.LDIXR(int8(off+2), RegE)
		fc.b.LDIXR(int8(off+3), RegD)
		return
	}
	fc.b.PUSH(PushDE)
	fc.b.PUSH(PushHL)
	fc.emitAddrIX(off) // HL = dst addr
	fc.b.POP(PushBC)   // BC = lo16
	fc.b.POP(PushDE)   // DE = hi16
	fc.b.LDRR(RegIndHL, RegC)
	fc.b.INC16(RegHL)
	fc.b.LDRR(RegIndHL, RegB)
	fc.b.INC16(RegHL)
	fc.b.LDRR(RegIndHL, RegE)
	fc.b.INC16(RegHL)
	fc.b.LDRR(RegIndHL, RegD)
}

// loadVal8 loads an 8-bit value v into A (may clobber HL/DE if rematerialized or far offset).
func (fc *funcCodegen) loadVal8(v *ir.Value) {
	if fc.forwarded[v.ID] {
		return // already live in A!
	}
	if r, ok := fc.valReg(v); ok {
		fc.b.LDRR(RegA, r)
		return
	}
	switch v.Op {
	case ir.OpConstInt:
		if uint8(v.AuxInt) == 0 {
			fc.b.ALUR(ALUXor, RegA)
		} else {
			fc.b.LDRN(RegA, uint8(v.AuxInt))
		}
		return
	case ir.OpParam:
		fc.loadByteIX(fc.paramOff[int(v.AuxInt)], RegA)
		return
	case ir.OpLoad:
		if fc.valRemat[v.ID] {
			if sym, addend, ok := constGlobalAddr(v.Args[0]); ok {
				fc.b.LDAIndSym(sym, addend)
				return
			}
		}
	case ir.OpAnd, ir.OpOr, ir.OpXor:
		if fc.valRemat[v.ID] && len(v.Args) == 2 && v.Args[1].Op == ir.OpConstInt {
			fc.loadVal8(v.Args[0])
			var alu ALUOp
			switch v.Op {
			case ir.OpAnd:
				alu = ALUAnd
			case ir.OpOr:
				alu = ALUOr
			case ir.OpXor:
				alu = ALUXor
			}
			fc.b.ALUN(alu, uint8(v.Args[1].AuxInt))
			return
		}
	case ir.OpShr, ir.OpShl:
		if fc.valRemat[v.ID] && len(v.Args) == 2 && v.Args[1].Op == ir.OpConstInt {
			cnt := int(v.Args[1].AuxInt)
			fc.loadVal8(v.Args[0])
			if cnt >= 8 {
				fc.b.ALUR(ALUXor, RegA)
				return
			}
			if v.Op == ir.OpShl {
				if cnt >= 5 {
					for i := 0; i < 8-cnt; i++ {
						fc.b.RRCA()
					}
					fc.b.ALUN(ALUAnd, uint8(0xFF<<cnt))
				} else {
					for i := 0; i < cnt; i++ {
						fc.b.ALUR(ALUAdd, RegA)
					}
				}
				return
			}
			if cnt >= 2 {
				if cnt <= 4 {
					for i := 0; i < cnt; i++ {
						fc.b.RRCA()
					}
				} else {
					for i := 0; i < 8-cnt; i++ {
						fc.b.RLCA()
					}
				}
				fc.b.ALUN(ALUAnd, uint8(0xFF>>cnt))
			} else if cnt == 1 {
				fc.b.Shift(ShiftSRL, RegA)
			}
			return
		}
	case ir.OpConvert:
		if fc.valRemat[v.ID] {
			src := v.Args[0]
			if src.Op == ir.OpShr && fc.valRemat[src.ID] && len(src.Args) == 2 &&
				src.Args[1].Op == ir.OpConstInt && src.Args[1].AuxInt == 8 && z80ValSize(src.Args[0].Type) == 2 {
				s0 := fc.unwrapSameWidthConv(src.Args[0])
				if !fc.forwarded[s0.ID] {
					if fc.isRegBC(s0) {
						fc.b.LDRR(RegA, RegB)
						return
					}
					if s0.Op == ir.OpConstInt {
						hi := uint8(uint16(s0.AuxInt) >> 8)
						if hi == 0 {
							fc.b.ALUR(ALUXor, RegA)
						} else {
							fc.b.LDRN(RegA, hi)
						}
						return
					}
					if sym, addend, ok := fc.unwrapRematGlobalLoad(s0); ok {
						fc.b.LDAIndSym(sym, addend+1)
						return
					}
					if s0.Op == ir.OpParam {
						if off := fc.paramOff[int(s0.AuxInt)]; off >= -128 && off+1 <= 127 {
							fc.b.LDRIX(RegA, int8(off+1))
							return
						}
					}
					if !fc.valRemat[s0.ID] {
						if off := fc.valOff[s0.ID]; off >= -128 && off+1 <= 127 {
							fc.b.LDRIX(RegA, int8(off+1))
							return
						}
					}
				}
				fc.loadVal16(src.Args[0])
				fc.b.LDRR(RegA, RegH)
				return
			}
			srcU := fc.unwrapSameWidthConv(src)
			switch z80ValSize(src.Type) {
			case 1:
				fc.loadVal8(src)
			case 2:
				if !fc.forwarded[srcU.ID] {
					if fc.isRegBC(srcU) {
						fc.b.LDRR(RegA, RegC)
						return
					}
					if srcU.Op == ir.OpConstInt {
						lo := uint8(srcU.AuxInt)
						if lo == 0 {
							fc.b.ALUR(ALUXor, RegA)
						} else {
							fc.b.LDRN(RegA, lo)
						}
						return
					}
					if sym, addend, ok := fc.unwrapRematGlobalLoad(srcU); ok {
						fc.b.LDAIndSym(sym, addend)
						return
					}
					if srcU.Op == ir.OpParam {
						if off := fc.paramOff[int(srcU.AuxInt)]; off >= -128 && off <= 127 {
							fc.b.LDRIX(RegA, int8(off))
							return
						}
					}
					if !fc.valRemat[srcU.ID] {
						if off := fc.valOff[srcU.ID]; off >= -128 && off <= 127 {
							fc.b.LDRIX(RegA, int8(off))
							return
						}
					}
				}
				fc.loadVal16(src)
				fc.b.LDRR(RegA, RegL)
			case 4:
				if !fc.forwarded[srcU.ID] {
					if srcU.Op == ir.OpParam {
						if off := fc.paramOff[int(srcU.AuxInt)]; off >= -128 && off <= 127 {
							fc.b.LDRIX(RegA, int8(off))
							return
						}
					} else if !fc.valRemat[srcU.ID] {
						if off := fc.valOff[srcU.ID]; off >= -128 && off <= 127 {
							fc.b.LDRIX(RegA, int8(off))
							return
						}
					}
				}
				fc.loadVal32(src)
				fc.b.LDRR(RegA, RegL)
			}
			return
		}
	}
	fc.loadByteIX(fc.valOff[v.ID], RegA)
}

// loadVal16 loads a 16-bit scalar or 16-bit pointer/func value v into HL (clobbers DE on AddrLocal/FieldPtr).
func (fc *funcCodegen) loadVal16(v *ir.Value) {
	if fc.forwarded[v.ID] {
		if z80ValSize(v.Type) == 1 {
			fc.b.LDRR(RegL, RegA)
			fc.b.LDRN(RegH, 0)
		}
		return // already live in HL!
	}
	if fc.isRegBC(v) {
		fc.b.LDRR(RegH, RegB)
		fc.b.LDRR(RegL, RegC)
		return
	}
	if r, ok := fc.valReg(v); ok {
		fc.b.LDRR(RegL, r)
		fc.b.LDRN(RegH, 0)
		return
	}
	switch v.Op {
	case ir.OpConstInt:
		fc.b.LD16Imm(RegHL, uint16(v.AuxInt))
		return
	case ir.OpAddrGlobal:
		fc.b.LD16Sym(RegHL, v.AuxSymbol, 0)
		return
	case ir.OpAddrFunc:
		fc.b.LD16Sym(RegHL, v.AuxSymbol, 0)
		return
	case ir.OpAddrLocal:
		fc.emitAddrIX(fc.localOff[int(v.AuxInt)])
		return
	case ir.OpParam:
		off := fc.paramOff[int(v.AuxInt)]
		if z80ValSize(v.Type) == 1 {
			fc.loadByteIX(off, RegL)
			fc.b.LDRN(RegH, 0)
			return
		}
		fc.load16IX(off)
		return
	case ir.OpParamAddr:
		fc.emitAddrIX(fc.paramOff[int(v.AuxInt)])
		return
	case ir.OpLoad:
		if fc.valRemat[v.ID] {
			if sym, addend, ok := constGlobalAddr(v.Args[0]); ok {
				fc.b.LDHLIndSym(sym, addend)
				return
			}
		}
	case ir.OpConvert:
		if fc.valRemat[v.ID] {
			src := v.Args[0]
			if z80ValSize(v.Type) == 1 {
				fc.loadVal8(v)
				fc.b.LDRR(RegL, RegA)
				fc.b.LDRN(RegH, 0)
				return
			}
			switch z80ValSize(src.Type) {
			case 1:
				if src.Op == ir.OpConstInt {
					fc.b.LD16Imm(RegHL, uint16(uint8(src.AuxInt)))
				} else {
					fc.loadVal16(src)
				}
			case 2:
				fc.loadVal16(src)
			case 4:
				srcU := fc.unwrapSameWidthConv(src)
				if srcU.Op == ir.OpParam {
					fc.load16IX(fc.paramOff[int(srcU.AuxInt)])
					return
				}
				if !fc.valRemat[srcU.ID] {
					fc.load16IX(fc.valOff[srcU.ID])
					return
				}
				fc.loadVal32(src)
			}
			return
		}
	case ir.OpFieldPtr:
		if fc.valRemat[v.ID] {
			if sym, addend, ok := constGlobalAddr(v); ok {
				fc.b.LD16Sym(RegHL, sym, addend)
				return
			}
			fc.loadVal16(v.Args[0])
			off := int16(v.AuxInt)
			if off > 0 && off <= 3 {
				for i := int16(0); i < off; i++ {
					fc.b.INC16(RegHL)
				}
			} else if off != 0 {
				fc.b.LD16Imm(RegDE, uint16(off))
				fc.b.ADDHL(RegDE)
			}
			return
		}
	case ir.OpIndexPtr:
		if fc.valRemat[v.ID] {
			if c, okC := constIntVal(v.Args[1]); okC {
				if sym, addend, ok := constGlobalAddr(v); ok {
					fc.b.LD16Sym(RegHL, sym, addend)
					return
				}
				fc.loadVal16(v.Args[0])
				off := uint16(c) * uint16(v.AuxInt)
				if off > 0 && off <= 3 {
					for i := uint16(0); i < off; i++ {
						fc.b.INC16(RegHL)
					}
				} else if off != 0 {
					fc.b.LD16Imm(RegDE, off)
					fc.b.ADDHL(RegDE)
				}
				return
			}
		}
	case ir.OpPtrAdd:
		if fc.valRemat[v.ID] {
			if c, okC := constIntVal(v.Args[1]); okC {
				if sym, addend, ok := constGlobalAddr(v); ok {
					fc.b.LD16Sym(RegHL, sym, addend)
					return
				}
				fc.loadVal16(v.Args[0])
				off := uint16(c)
				if off > 0 && off <= 3 {
					for i := uint16(0); i < off; i++ {
						fc.b.INC16(RegHL)
					}
				} else if off != 0 {
					fc.b.LD16Imm(RegDE, off)
					fc.b.ADDHL(RegDE)
				}
				return
			}
		}
	}
	if z80ValSize(v.Type) == 1 {
		fc.loadByteIX(fc.valOff[v.ID], RegL)
		fc.b.LDRN(RegH, 0)
		return
	}
	fc.load16IX(fc.valOff[v.ID])
}

// loadVal32 loads a 32-bit value (or zero-extended 16-bit ptr/func) into DE:HL.
func (fc *funcCodegen) loadVal32(v *ir.Value) {
	if fc.isRegBC(v) {
		fc.b.LDRR(RegH, RegB)
		fc.b.LDRR(RegL, RegC)
		fc.b.LD16Imm(RegDE, 0)
		return
	}
	if r, ok := fc.valReg(v); ok {
		fc.b.LDRR(RegL, r)
		fc.b.LDRN(RegH, 0)
		fc.b.LD16Imm(RegDE, 0)
		return
	}
	switch v.Op {
	case ir.OpConstInt:
		u := uint32(v.AuxInt)
		fc.b.LD16Imm(RegHL, uint16(u))
		fc.b.LD16Imm(RegDE, uint16(u>>16))
		return
	case ir.OpAddrGlobal, ir.OpAddrFunc:
		fc.b.LD16Sym(RegHL, v.AuxSymbol, 0)
		fc.b.LD16Imm(RegDE, 0)
		return
	case ir.OpAddrLocal:
		fc.emitAddrIX(fc.localOff[int(v.AuxInt)])
		fc.b.LD16Imm(RegDE, 0)
		return
	case ir.OpParam:
		off := fc.paramOff[int(v.AuxInt)]
		switch z80ValSize(v.Type) {
		case 1:
			fc.loadByteIX(off, RegL)
			fc.b.LDRN(RegH, 0)
			fc.b.LD16Imm(RegDE, 0)
		case 2:
			fc.load16IX(off)
			fc.b.LD16Imm(RegDE, 0)
		default:
			fc.load32IX(off)
		}
		return
	case ir.OpParamAddr, ir.OpFieldPtr, ir.OpIndexPtr:
		if fc.valRemat[v.ID] {
			fc.loadVal16(v)
			fc.b.LD16Imm(RegDE, 0)
			return
		}
	case ir.OpConvert:
		if fc.valRemat[v.ID] {
			src := v.Args[0]
			switch z80ValSize(src.Type) {
			case 1:
				fc.loadVal8(src)
				fc.b.LDRR(RegL, RegA)
				fc.b.LDRN(RegH, 0)
				fc.b.LD16Imm(RegDE, 0)
			case 2:
				fc.loadVal16(src)
				fc.b.LD16Imm(RegDE, 0)
			default:
				fc.loadVal32(src)
			}
			return
		}
	}
	sz := z80ValSize(v.Type)
	switch sz {
	case 1:
		fc.loadByteIX(fc.valOff[v.ID], RegL)
		fc.b.LDRN(RegH, 0)
		fc.b.LD16Imm(RegDE, 0)
	case 2:
		fc.load16IX(fc.valOff[v.ID])
		fc.b.LD16Imm(RegDE, 0)
	default:
		fc.load32IX(fc.valOff[v.ID])
	}
}

// constLocalOff checks if addr is a compile-time constant local stack address IX + off.
func (fc *funcCodegen) constLocalOff(v *ir.Value) (int16, bool) {
	if v == nil {
		return 0, false
	}
	switch v.Op {
	case ir.OpAddrLocal:
		return fc.localOff[int(v.AuxInt)], true
	case ir.OpParamAddr:
		return fc.paramOff[int(v.AuxInt)], true
	case ir.OpFieldPtr:
		if off, ok := fc.constLocalOff(v.Args[0]); ok {
			return off + int16(v.AuxInt), true
		}
	case ir.OpIndexPtr:
		if len(v.Args) == 2 {
			if c, okC := constIntVal(v.Args[1]); okC {
				if off, ok := fc.constLocalOff(v.Args[0]); ok {
					return off + int16(c)*int16(v.AuxInt), true
				}
			}
		}
	case ir.OpPtrAdd:
		if len(v.Args) == 2 {
			if c, okC := constIntVal(v.Args[1]); okC {
				if off, ok := fc.constLocalOff(v.Args[0]); ok {
					return off + int16(c), true
				}
			}
		}
	}
	return 0, false
}

func (fc *funcCodegen) storeVal8(v *ir.Value, src Reg8) {
	if fc.deadVal[v.ID] {
		return
	}
	if fc.forwarded[v.ID] {
		if src != RegA {
			fc.b.LDRR(RegA, src)
		}
		return
	}
	if r, ok := fc.valReg(v); ok {
		if src != r {
			fc.b.LDRR(r, src)
		}
		return
	}
	fc.storeByteIX(fc.valOff[v.ID], src)
}

func (fc *funcCodegen) storeVal16(v *ir.Value) {
	if fc.deadVal[v.ID] {
		return
	}
	if fc.forwarded[v.ID] {
		return
	}
	if fc.isRegBC(v) {
		fc.b.LDRR(RegB, RegH)
		fc.b.LDRR(RegC, RegL)
		return
	}
	fc.store16IX(fc.valOff[v.ID])
}

func (fc *funcCodegen) storeVal32(v *ir.Value) {
	if fc.deadVal[v.ID] {
		return
	}
	fc.store32IX(fc.valOff[v.ID])
}

// constGlobalAddr checks if addr is a compile-time constant global + static offset.
func constGlobalAddr(v *ir.Value) (sym string, addend int32, ok bool) {
	if v == nil {
		return "", 0, false
	}
	switch v.Op {
	case ir.OpAddrGlobal:
		return v.AuxSymbol, 0, true
	case ir.OpFieldPtr:
		s, a, ok := constGlobalAddr(v.Args[0])
		if ok {
			return s, a + int32(v.AuxInt), true
		}
	case ir.OpIndexPtr:
		if len(v.Args) == 2 {
			if c, okC := constIntVal(v.Args[1]); okC {
				s, a, ok := constGlobalAddr(v.Args[0])
				if ok {
					return s, a + int32(c)*int32(v.AuxInt), true
				}
			}
		}
	case ir.OpPtrAdd:
		if len(v.Args) == 2 {
			if c, okC := constIntVal(v.Args[1]); okC {
				s, a, ok := constGlobalAddr(v.Args[0])
				if ok {
					return s, a + int32(c), true
				}
			}
		}
	}
	return "", 0, false
}

// --- Block terminators ---

func (fc *funcCodegen) isNoOpMove(p, a *ir.Value) bool {
	if a.ID == p.ID {
		return true
	}
	if fc.forwarded[p.ID] || fc.forwarded[a.ID] {
		return false
	}
	if rDst, ok := fc.valReg(p); ok {
		rSrc, ok2 := fc.valReg(a)
		return ok2 && rSrc == rDst
	}
	if fc.isRegBC(p) {
		return fc.isRegBC(a)
	}
	if _, ok := fc.valReg(a); ok || fc.isRegBC(a) {
		return false
	}
	if a.Op == ir.OpParam && fc.isFastCall {
		idx := int(a.AuxInt)
		if idx >= 0 && idx < len(fc.paramOff) && fc.needParamSlot[idx] && fc.paramReg[idx] == allocNone {
			offP, okP := fc.valOff[p.ID]
			return okP && offP != 0 && offP == fc.paramOff[idx]
		}
		return false
	}
	if a.Op == ir.OpConstInt || a.Op == ir.OpParam || fc.valRemat[a.ID] {
		return false
	}
	offP, okP := fc.valOff[p.ID]
	offA, okA := fc.valOff[a.ID]
	return okP && okA && offP == offA && offP != 0
}

func (fc *funcCodegen) allMovesNoOp(params, args []*ir.Value) bool {
	if len(args) == 0 {
		return true
	}
	if len(params) != len(args) {
		return false
	}
	for i := range args {
		if !fc.isNoOpMove(params[i], args[i]) {
			return false
		}
	}
	return true
}

func (fc *funcCodegen) emitSingleMove(p, a *ir.Value) {
	if fc.isNoOpMove(p, a) {
		return
	}
	switch z80ValSize(p.Type) {
	case 1:
		if rDst, ok := fc.valReg(p); ok {
			if a.Op == ir.OpConstInt {
				fc.b.LDRN(rDst, uint8(a.AuxInt))
				return
			}
			if rSrc, ok2 := fc.valReg(a); ok2 {
				if rSrc != rDst {
					fc.b.LDRR(rDst, rSrc)
				}
				return
			}
			fc.loadVal8(a)
			fc.storeVal8(p, RegA)
			return
		}
		if a.Op == ir.OpConstInt && !fc.forwarded[p.ID] {
			if off := fc.valOff[p.ID]; off >= -128 && off <= 127 {
				fc.b.LDIXN(int8(off), uint8(a.AuxInt))
				return
			}
		}
		fc.loadVal8(a)
		fc.storeVal8(p, RegA)
	case 2:
		if fc.isRegBC(p) {
			if a.Op == ir.OpConstInt {
				fc.b.LD16Imm(RegBC, uint16(a.AuxInt))
				return
			}
			if fc.isRegBC(a) {
				return
			}
			fc.loadVal16(a)
			fc.storeVal16(p)
			return
		}
		fc.loadVal16(a)
		fc.storeVal16(p)
	case 4:
		fc.loadVal32(a)
		fc.storeVal32(p)
	}
}

func (fc *funcCodegen) regMaskOf(v *ir.Value) uint8 {
	if v == nil || fc.forwarded[v.ID] {
		return 0
	}
	if fc.isRegBC(v) {
		return 0x03 // B | C
	}
	if r, ok := fc.valReg(v); ok {
		if r == RegB {
			return 0x01
		}
		if r == RegC {
			return 0x02
		}
	}
	return 0
}

func (fc *funcCodegen) slotOffOf(v *ir.Value) int16 {
	if v == nil || fc.forwarded[v.ID] || v.Op == ir.OpConstInt {
		return 0
	}
	if _, ok := fc.valReg(v); ok || fc.isRegBC(v) {
		return 0
	}
	if v.Op == ir.OpParam {
		if fc.isFastCall {
			idx := int(v.AuxInt)
			if idx >= 0 && idx < len(fc.paramOff) && fc.needParamSlot[idx] && fc.paramReg[idx] == allocNone {
				return fc.paramOff[idx]
			}
		}
		return 0
	}
	if fc.valRemat[v.ID] {
		return 0
	}
	return fc.valOff[v.ID]
}

func (fc *funcCodegen) emitParallelMoves(params, args []*ir.Value) error {
	if len(args) == 0 {
		return nil
	}
	if len(params) != len(args) {
		return fmt.Errorf("z80: block param count mismatch (%d != %d)", len(params), len(args))
	}
	// Filter out coalesced no-op moves first!
	var actParams, actArgs []*ir.Value
	for i := range args {
		if !fc.isNoOpMove(params[i], args[i]) {
			actParams = append(actParams, params[i])
			actArgs = append(actArgs, args[i])
		}
	}
	if len(actArgs) == 0 {
		return nil
	}
	if len(actArgs) == 1 {
		fc.emitSingleMove(actParams[0], actArgs[0])
		return nil
	}
	// Check if any arg (or its remat sub-expression) reads a param, register, or shared slot
	// written by another active move.
	var argConflicts func(v *ir.Value, skipIdx int) bool
	argConflicts = func(v *ir.Value, skipIdx int) bool {
		if v == nil {
			return false
		}
		if fc.valRemat[v.ID] && v.Op != ir.OpParam {
			for _, sub := range v.Args {
				if argConflicts(sub, skipIdx) {
					return true
				}
			}
			return false
		}
		vMask := fc.regMaskOf(v)
		vOff := fc.slotOffOf(v)
		for j, pj := range actParams {
			if j == skipIdx {
				continue
			}
			if v.ID == pj.ID {
				return true
			}
			if vMask != 0 && (vMask&fc.regMaskOf(pj)) != 0 {
				return true
			}
			if vOff != 0 && vOff == fc.slotOffOf(pj) {
				return true
			}
		}
		return false
	}
	hasCycle := false
	for i, a := range actArgs {
		if argConflicts(a, i) {
			hasCycle = true
			break
		}
	}
	if !hasCycle {
		for i, a := range actArgs {
			fc.emitSingleMove(actParams[i], a)
		}
		return nil
	}
	// Push all args, then pop into params in reverse order to handle parallel cycles safely.
	for i, a := range actArgs {
		switch z80ValSize(actParams[i].Type) {
		case 1:
			fc.loadVal8(a)
			fc.b.LDRR(RegL, RegA)
			fc.b.PUSH(PushHL)
		case 2:
			fc.loadVal16(a)
			fc.b.PUSH(PushHL)
		case 4:
			fc.loadVal32(a)
			fc.b.PUSH(PushDE)
			fc.b.PUSH(PushHL)
		}
	}
	for i := len(actParams) - 1; i >= 0; i-- {
		p := actParams[i]
		switch z80ValSize(p.Type) {
		case 1:
			fc.b.POP(PushHL)
			fc.storeVal8(p, RegL)
		case 2:
			fc.b.POP(PushHL)
			fc.storeVal16(p)
		case 4:
			fc.b.POP(PushHL)
			fc.b.POP(PushDE)
			fc.storeVal32(p)
		}
	}
	return nil
}

func (fc *funcCodegen) tryEmitDenseSwitch8(term ir.Terminator, nextBlk *ir.BasicBlock) (bool, error) {
	if len(term.Cases) < 4 || term.Default == nil {
		return false, nil
	}
	type denseCase struct {
		val uint8
		idx int
		lbl string
	}
	seen := make(map[uint8]bool, len(term.Cases))
	var eligible []denseCase
	for idx, c := range term.Cases {
		v := uint8(c.Value)
		if seen[v] {
			continue
		}
		seen[v] = true
		if fc.allMovesNoOp(c.Target.Params, c.Args) {
			eligible = append(eligible, denseCase{val: v, idx: idx, lbl: fc.blockLbl(c.Target)})
		}
	}
	if len(eligible) < 7 {
		return false, nil
	}
	sort.Slice(eligible, func(i, j int) bool { return eligible[i].val < eligible[j].val })

	bestI, bestJ, bestSavings := -1, -1, 5
	for i := 0; i < len(eligible); i++ {
		for j := i + 6; j < len(eligible); j++ {
			span := int(eligible[j].val) - int(eligible[i].val) + 1
			if span > 127 {
				break
			}
			cnt := j - i + 1
			if span > cnt+2 {
				continue
			}
			savings := cnt*4 - (7 + 2*span)
			if savings > bestSavings {
				bestSavings = savings
				bestI, bestJ = i, j
			}
		}
	}
	if bestI < 0 {
		return false, nil
	}

	b := fc.b
	minVal := eligible[bestI].val
	maxVal := eligible[bestJ].val
	span := int(maxVal) - int(minVal) + 1
	inTable := make(map[int]bool, bestJ-bestI+1)
	targetByVal := make(map[uint8]string, bestJ-bestI+1)
	for k := bestI; k <= bestJ; k++ {
		inTable[eligible[k].idx] = true
		targetByVal[eligible[k].val] = eligible[k].lbl
	}

	// Emit any sparse outlier cases (or cases with edge moves) before the dense jump table.
	for idx, c := range term.Cases {
		if inTable[idx] {
			continue
		}
		if uint8(c.Value) == 0 {
			b.ALUR(ALUOr, RegA)
		} else {
			b.ALUN(ALUCp, uint8(c.Value))
		}
		if fc.allMovesNoOp(c.Target.Params, c.Args) {
			b.JPCcLabel(CondZ, fc.blockLbl(c.Target))
		} else {
			skip := fc.nextLbl("sw_next")
			b.JRCcLabel(CondNZ, skip)
			if err := fc.emitParallelMoves(c.Target.Params, c.Args); err != nil {
				return false, err
			}
			b.JPLabel(fc.blockLbl(c.Target))
			b.Label(skip)
			fc.loadVal8(term.Tag)
		}
	}

	defNoOp := fc.allMovesNoOp(term.Default.Params, term.DefaultArgs)
	defLbl := fc.blockLbl(term.Default)
	if !defNoOp {
		defLbl = fc.nextLbl("sw_def")
	}

	fc.useRT("__z80_switch8")
	b.CALLSym("__z80_switch8")
	dsStart := b.Len()
	b.Emit(minVal, byte(span))
	for k := 0; k < span; k++ {
		if tgt, ok := targetByVal[minVal+byte(k)]; ok {
			b.EmitLabelWord(tgt)
		} else {
			b.EmitLabelWord(defLbl)
		}
	}
	b.EmitLabelWord(defLbl)
	b.AddDataSpan(dsStart, b.Len())

	if !defNoOp {
		b.Label(defLbl)
		if err := fc.emitParallelMoves(term.Default.Params, term.DefaultArgs); err != nil {
			return false, err
		}
		if term.Default != nextBlk {
			b.JPLabel(fc.blockLbl(term.Default))
		}
	}
	return true, nil
}

func (fc *funcCodegen) emitTerm(term ir.Terminator, nextBlk *ir.BasicBlock) error {
	b := fc.b
	switch term.Kind {
	case ir.TermJump:
		if err := fc.emitParallelMoves(term.Target.Params, term.Args); err != nil {
			return err
		}
		if term.Target != nextBlk {
			b.JPLabel(fc.blockLbl(term.Target))
		}
		return nil

	case ir.TermIf:
		var trueCond Cond
		if term.Cond != nil && fc.fusedCmp[term.Cond.ID] {
			var err error
			trueCond, err = fc.emitCmpFlags(term.Cond)
			if err != nil {
				return err
			}
		} else if term.Cond != nil && fc.fusedNot[term.Cond.ID] {
			fc.loadVal8(term.Cond.Args[0])
			b.ALUR(ALUOr, RegA)
			trueCond = CondZ
		} else {
			fc.loadVal8(term.Cond)
			b.ALUR(ALUOr, RegA)
			trueCond = CondNZ
		}
		falseCond := invertCond(trueCond)
		thenNoOp := fc.allMovesNoOp(term.Then.Params, term.ThenArgs)
		elseNoOp := fc.allMovesNoOp(term.Else.Params, term.ElseArgs)
		if thenNoOp && elseNoOp {
			if term.Else == nextBlk {
				b.JPCcLabel(trueCond, fc.blockLbl(term.Then))
				return nil
			}
			if term.Then == nextBlk {
				b.JPCcLabel(falseCond, fc.blockLbl(term.Else))
				return nil
			}
			b.JPCcLabel(trueCond, fc.blockLbl(term.Then))
			b.JPLabel(fc.blockLbl(term.Else))
			return nil
		}
		if thenNoOp {
			b.JPCcLabel(trueCond, fc.blockLbl(term.Then))
			if err := fc.emitParallelMoves(term.Else.Params, term.ElseArgs); err != nil {
				return err
			}
			if term.Else != nextBlk {
				b.JPLabel(fc.blockLbl(term.Else))
			}
			return nil
		}
		if elseNoOp {
			b.JPCcLabel(falseCond, fc.blockLbl(term.Else))
			if err := fc.emitParallelMoves(term.Then.Params, term.ThenArgs); err != nil {
				return err
			}
			if term.Then != nextBlk {
				b.JPLabel(fc.blockLbl(term.Then))
			}
			return nil
		}
		elseLbl := fc.nextLbl("if_else")
		b.JPCcLabel(falseCond, elseLbl)
		if err := fc.emitParallelMoves(term.Then.Params, term.ThenArgs); err != nil {
			return err
		}
		b.JPLabel(fc.blockLbl(term.Then))
		b.Label(elseLbl)
		if err := fc.emitParallelMoves(term.Else.Params, term.ElseArgs); err != nil {
			return err
		}
		if term.Else != nextBlk {
			b.JPLabel(fc.blockLbl(term.Else))
		}
		return nil

	case ir.TermSwitch:
		tagSz := z80ValSize(term.Tag.Type)
		switch tagSz {
		case 1:
			fc.loadVal8(term.Tag)
			if emitted, err := fc.tryEmitDenseSwitch8(term, nextBlk); err != nil {
				return err
			} else if emitted {
				return nil
			}
			for _, c := range term.Cases {
				if uint8(c.Value) == 0 {
					b.ALUR(ALUOr, RegA)
				} else {
					b.ALUN(ALUCp, uint8(c.Value))
				}
				if fc.allMovesNoOp(c.Target.Params, c.Args) {
					b.JPCcLabel(CondZ, fc.blockLbl(c.Target))
				} else {
					skip := fc.nextLbl("sw_next")
					b.JRCcLabel(CondNZ, skip)
					if err := fc.emitParallelMoves(c.Target.Params, c.Args); err != nil {
						return err
					}
					b.JPLabel(fc.blockLbl(c.Target))
					b.Label(skip)
					fc.loadVal8(term.Tag)
				}
			}
		case 2:
			fc.loadVal16(term.Tag)
			for _, c := range term.Cases {
				// Compare HL == uint16(c.Value) without clobbering HL.
				v := uint16(c.Value)
				b.LDRR(RegA, RegL)
				b.ALUN(ALUCp, byte(v))
				skip := fc.nextLbl("sw_next")
				b.JRCcLabel(CondNZ, skip)
				b.LDRR(RegA, RegH)
				b.ALUN(ALUCp, byte(v>>8))
				if fc.allMovesNoOp(c.Target.Params, c.Args) {
					b.JPCcLabel(CondZ, fc.blockLbl(c.Target))
				} else {
					b.JRCcLabel(CondNZ, skip)
					if err := fc.emitParallelMoves(c.Target.Params, c.Args); err != nil {
						return err
					}
					b.JPLabel(fc.blockLbl(c.Target))
					b.Label(skip)
					fc.loadVal16(term.Tag)
					continue
				}
				b.Label(skip)
			}
		case 4:
			for _, c := range term.Cases {
				fc.loadVal32(term.Tag)
				u := uint32(c.Value)
				b.LD16Imm(RegBC, uint16(u))
				b.ALUR(ALUOr, RegA)
				b.SBCHL(RegBC)
				skip := fc.nextLbl("sw_next")
				b.JRCcLabel(CondNZ, skip)
				b.EXDEHL()
				b.LD16Imm(RegBC, uint16(u>>16))
				b.ALUR(ALUOr, RegA)
				b.SBCHL(RegBC)
				if fc.allMovesNoOp(c.Target.Params, c.Args) {
					b.JPCcLabel(CondZ, fc.blockLbl(c.Target))
				} else {
					b.JRCcLabel(CondNZ, skip)
					if err := fc.emitParallelMoves(c.Target.Params, c.Args); err != nil {
						return err
					}
					b.JPLabel(fc.blockLbl(c.Target))
				}
				b.Label(skip)
			}
		}
		if term.Default != nil {
			if err := fc.emitParallelMoves(term.Default.Params, term.DefaultArgs); err != nil {
				return err
			}
			if term.Default != nextBlk {
				b.JPLabel(fc.blockLbl(term.Default))
			}
		}
		return nil

	case ir.TermRet:
		if len(term.Results) == 1 {
			r := term.Results[0]
			switch z80ValSize(r.Type) {
			case 1:
				fc.loadVal8(r)
			case 2:
				fc.loadVal16(r)
			case 4:
				fc.loadVal32(r)
			}
		} else if len(term.Results) >= 2 {
			// Write each result into the caller's tuple buffer passed at IX+retPtrOff.
			tup := ir.TupleType(fc.fn.Results)
			retOff := fc.retPtrOff()
			for i, r := range term.Results {
				fOff := uint16(tup.Fields[i].Offset)
				sz := z80ValSize(r.Type)
				switch sz {
				case 1:
					fc.load16IX(retOff)
					if fOff > 0 {
						b.LD16Imm(RegDE, fOff)
						b.ADDHL(RegDE)
					}
					fc.loadVal8(r)
					b.LDRR(RegIndHL, RegA)
				case 2:
					fc.loadVal16(r)
					b.LDRR(RegB, RegH)
					b.LDRR(RegC, RegL)
					fc.load16IX(retOff)
					if fOff > 0 {
						b.LD16Imm(RegDE, fOff)
						b.ADDHL(RegDE)
					}
					b.LDRR(RegIndHL, RegC)
					b.INC16(RegHL)
					b.LDRR(RegIndHL, RegB)
					if r.Type.Kind == ir.TypePtr || r.Type.Kind == ir.TypeFunc {
						b.INC16(RegHL)
						b.LDRN(RegIndHL, 0)
						b.INC16(RegHL)
						b.LDRN(RegIndHL, 0)
					}
				case 4:
					fc.loadVal32(r)
					b.PUSH(PushDE)
					b.PUSH(PushHL)
					fc.load16IX(retOff)
					if fOff > 0 {
						b.LD16Imm(RegDE, fOff)
						b.ADDHL(RegDE)
					}
					b.POP(PushBC)
					b.POP(PushDE)
					b.LDRR(RegIndHL, RegC)
					b.INC16(RegHL)
					b.LDRR(RegIndHL, RegB)
					b.INC16(RegHL)
					b.LDRR(RegIndHL, RegE)
					b.INC16(RegHL)
					b.LDRR(RegIndHL, RegD)
				}
			}
		}
		if fc.isIRQ {
			if nextBlk != nil {
				b.JPLabel(fc.epilogue)
			}
		} else if fc.noFrame {
			if fc.savesBC {
				b.POP(PushBC)
			}
			b.RET()
		} else {
			if fc.savesBC {
				fc.useRT("__z80_leave_bc")
				b.RST(0x18)
			} else {
				// Inline LD SP,IX; POP IX; RET (RST 10h is occupied by the inline __z80_enter body).
				b.LDSPIX()
				b.POPIX()
				b.RET()
			}
		}
		return nil

	case ir.TermTrap:
		// Halt Z80 cleanly on panic/trap (DI; HALT; JR $-1).
		b.DI()
		b.HALT()
		b.JRSelf(-2)
		return nil

	default:
		return fmt.Errorf("z80: unsupported terminator %d", term.Kind)
	}
}
