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
	"encoding/binary"
	"fmt"
	"math/bits"
	"sort"

	"github.com/danicat/chibiten/internal/ir"
)

const (
	vblankCountAddr = uint32(0x00FF0000)

	rtSymMul32      = "__rt_mul32"
	rtSymUDivMod32  = "__rt_udivmod32"
	rtSymSDivMod32  = "__rt_sdivmod32"
	rtSymDiv32u     = "__rt_div32u"
	rtSymMod32u     = "__rt_mod32u"
	rtSymDiv32s     = "__rt_div32s"
	rtSymMod32s     = "__rt_mod32s"
	rtSymMemcpy     = "__rt_memcpy"
	rtSymMemset     = "__rt_memset"
	rtSymTrap       = "__rt_trap"
	rtSymZX0Unpack  = "__rt_zx0_unpack"
	rtSymUFTCUnpack = "__rt_uftc_unpack"
)

// CompileUnit compiles a laid-out ArchM68k ir.CPUUnit into big-endian base-68000
// machine code, .rodata, .data, .bss, symbol definitions, and relocation fixups.
func CompileUnit(unit *ir.CPUUnit) (*CompiledUnit, error) {
	if unit == nil {
		return nil, fmt.Errorf("m68k: cannot compile nil CPUUnit")
	}
	if unit.Arch != ir.ArchM68k && unit.Arch != ir.ArchSub68k {
		return nil, fmt.Errorf("m68k: unsupported CPUUnit arch %s", unit.Arch)
	}
	if err := ir.LayoutUnit(unit); err != nil {
		return nil, fmt.Errorf("m68k: layout validation failed: %w", err)
	}

	baseCG := &codegen{
		unit:        unit,
		em:          NewEmitter(),
		rodataAlign: 2,
		symbols:     make(map[string]SymbolDef),
		funcs:       make(map[string]*ir.Func, len(unit.Funcs)),
	}
	for _, fn := range unit.Funcs {
		if fn == nil {
			continue
		}
		if _, dup := baseCG.funcs[fn.Name]; dup {
			return nil, fmt.Errorf("m68k: duplicate function symbol %q", fn.Name)
		}
		baseCG.funcs[fn.Name] = fn
	}
	if unit.Entry != nil {
		if _, ok := baseCG.funcs[unit.Entry.Name]; !ok {
			baseCG.funcs[unit.Entry.Name] = unit.Entry
		}
	}
	for _, fn := range baseCG.funcs {
		for _, b := range fn.Blocks {
			for _, v := range b.Instrs {
				switch v.Op {
				case ir.OpZX0Unpack:
					baseCG.needZX0 = true
				case ir.OpUFTCUnpack:
					baseCG.needUFTC = true
				}
			}
		}
	}

	if err := baseCG.emitGlobals(); err != nil {
		return nil, err
	}

	var plan *relaxPlan
	for pass := 0; pass < 4; pass++ {
		cg := baseCG.cloneForPass(plan)
		code, upgraded, nextPlan, err := cg.compileCodePass()
		if err != nil {
			return nil, err
		}
		if !upgraded || pass == 3 {
			cu := &CompiledUnit{
				Code:         code,
				Rodata:       evenPad(cg.rodata),
				RodataAlign:  cg.rodataAlign,
				Data:         evenPad(cg.data),
				BSSSize:      evenSize32(cg.bssSize),
				HBlankSymbol: unit.HBlankSymbol,
				StackBytes:   unit.StackBytes,
				Symbols:      cg.symbols,
				Relocs:       cg.relocs,
			}
			if unit.Entry != nil {
				cu.EntrySymbol = unit.Entry.Name
				if sym, ok := cg.symbols[unit.Entry.Name]; ok {
					cu.EntryOffset = sym.Offset
				}
			}
			return cu, nil
		}
		plan = nextPlan
	}
	return nil, fmt.Errorf("m68k: branch relaxation failed to converge")
}

type callRelaxKind uint8

const (
	callRelocJSR callRelaxKind = iota
	callRelocBSRW
)

type tailRelaxKind uint8

const (
	tailRelocJMP tailRelaxKind = iota
	tailRelocBraW
	tailRelocBraS
)

type relaxPlan struct {
	branchShort []bool
	callKind    []callRelaxKind
	tailKind    []tailRelaxKind
}

type branchRecord struct {
	idx   int
	opOff int
	label Label
}

type callRecord struct {
	idx    int
	opOff  int
	target string
	isTail bool
}

type codeFixup struct {
	opOff  int
	target string
	isS    bool
}

type codegen struct {
	unit        *ir.CPUUnit
	em          *Emitter
	rodata      []byte
	rodataAlign uint32
	data        []byte
	bssSize     uint32
	symbols     map[string]SymbolDef
	relocs      []Reloc
	funcs       map[string]*ir.Func
	needZX0     bool
	needUFTC    bool

	plan     *relaxPlan
	branches []branchRecord
	calls    []callRecord
	fixups   []codeFixup
	brCount  int
	callCnt  int
	tailCnt  int
}

func (base *codegen) cloneForPass(plan *relaxPlan) *codegen {
	syms := make(map[string]SymbolDef, len(base.symbols))
	for k, v := range base.symbols {
		syms[k] = v
	}
	rels := append([]Reloc(nil), base.relocs...)
	return &codegen{
		unit:        base.unit,
		em:          NewEmitter(),
		rodata:      base.rodata,
		rodataAlign: base.rodataAlign,
		data:        base.data,
		bssSize:     base.bssSize,
		symbols:     syms,
		relocs:      rels,
		funcs:       base.funcs,
		needZX0:     base.needZX0,
		needUFTC:    base.needUFTC,
		plan:        plan,
	}
}

func (cg *codegen) compileCodePass() ([]byte, bool, *relaxPlan, error) {
	if err := cg.emitRuntimeHelpers(); err != nil {
		return nil, false, nil, err
	}

	// Emit Entry first (if present) so EntryOffset is cleanly tracked, then all other funcs.
	emitted := make(map[string]bool)
	if cg.unit.Entry != nil {
		if err := cg.compileFunc(cg.unit.Entry); err != nil {
			return nil, false, nil, err
		}
		emitted[cg.unit.Entry.Name] = true
	}
	for _, fn := range cg.unit.Funcs {
		if fn == nil || emitted[fn.Name] {
			continue
		}
		if err := cg.compileFunc(fn); err != nil {
			return nil, false, nil, err
		}
		emitted[fn.Name] = true
	}

	code, err := cg.em.Bytes()
	if err != nil {
		return nil, false, nil, err
	}

	for _, f := range cg.fixups {
		sym, ok := cg.symbols[f.target]
		if !ok {
			return nil, false, nil, fmt.Errorf("m68k: undefined code fixup target %q", f.target)
		}
		if sym.Section != SecCode {
			return nil, false, nil, fmt.Errorf("m68k: PC-relative fixup target %q is in %s, expected .text", f.target, sym.Section)
		}
		disp := int(sym.Offset) - (f.opOff + 2)
		if disp%2 != 0 {
			return nil, false, nil, fmt.Errorf("m68k: odd PC-relative displacement %d to %q", disp, f.target)
		}
		if f.isS {
			if disp == 0 || disp == -1 || disp < -128 || disp > 126 {
				return nil, false, nil, fmt.Errorf("m68k: relaxed BRA.S displacement %d to %q out of range", disp, f.target)
			}
			code[f.opOff+1] = uint8(int8(disp))
		} else {
			if disp < -32768 || disp > 32766 {
				return nil, false, nil, fmt.Errorf("m68k: relaxed 16-bit displacement %d to %q out of range", disp, f.target)
			}
			binary.BigEndian.PutUint16(code[f.opOff+2:f.opOff+4], uint16(int16(disp)))
		}
	}

	next := &relaxPlan{
		branchShort: make([]bool, cg.brCount),
		callKind:    make([]callRelaxKind, cg.callCnt),
		tailKind:    make([]tailRelaxKind, cg.tailCnt),
	}
	if cg.plan != nil {
		copy(next.branchShort, cg.plan.branchShort)
		copy(next.callKind, cg.plan.callKind)
		copy(next.tailKind, cg.plan.tailKind)
	}

	upgraded := false
	for _, br := range cg.branches {
		if next.branchShort[br.idx] {
			continue
		}
		targetOff, err := cg.em.LabelOffset(br.label)
		if err != nil {
			return nil, false, nil, err
		}
		disp := targetOff - (br.opOff + 2)
		if disp != 0 && disp != 2 && disp != -1 && disp%2 == 0 && disp >= -128 && disp <= 126 {
			next.branchShort[br.idx] = true
			upgraded = true
		}
	}
	for _, c := range cg.calls {
		sym, ok := cg.symbols[c.target]
		if !ok || sym.Section != SecCode {
			continue
		}
		disp := int(sym.Offset) - (c.opOff + 2)
		if disp%2 != 0 {
			continue
		}
		if c.isTail {
			curSz := 6
			switch next.tailKind[c.idx] {
			case tailRelocBraW:
				curSz = 4
			case tailRelocBraS:
				curSz = 2
			}
			gap := disp - (curSz - 2)
			if disp != 0 && gap != 0 && disp != -1 && disp >= -128 && disp <= 126 {
				if next.tailKind[c.idx] != tailRelocBraS {
					next.tailKind[c.idx] = tailRelocBraS
					upgraded = true
				}
			} else if disp >= -32768 && disp <= 32766 {
				if next.tailKind[c.idx] == tailRelocJMP {
					next.tailKind[c.idx] = tailRelocBraW
					upgraded = true
				}
			}
		} else {
			if disp >= -32768 && disp <= 32766 {
				if next.callKind[c.idx] == callRelocJSR {
					next.callKind[c.idx] = callRelocBSRW
					upgraded = true
				}
			}
		}
	}

	return code, upgraded, next, nil
}

func (cg *codegen) addSymbol(name string, sec Section, off uint32) error {
	if name == "" {
		return fmt.Errorf("m68k: empty symbol name in %s", sec)
	}
	if _, dup := cg.symbols[name]; dup {
		return fmt.Errorf("m68k: duplicate symbol %q", name)
	}
	cg.symbols[name] = SymbolDef{Name: name, Section: sec, Offset: off}
	return nil
}

func (cg *codegen) addCodeReloc(off uint32, target string, addend int32) {
	cg.relocs = append(cg.relocs, Reloc{
		Section: SecCode,
		Offset:  off,
		Target:  target,
		Addend:  addend,
		Kind:    RelocAbs32,
	})
}

func (cg *codegen) emitJsrSymbol(target string) error {
	idx := cg.callCnt
	cg.callCnt++
	opOff := cg.em.PC()
	cg.calls = append(cg.calls, callRecord{idx: idx, opOff: opOff, target: target, isTail: false})
	if cg.plan != nil && idx < len(cg.plan.callKind) && cg.plan.callKind[idx] == callRelocBSRW {
		if err := cg.em.BsrDispW(0); err != nil {
			return err
		}
		cg.fixups = append(cg.fixups, codeFixup{opOff: opOff, target: target, isS: false})
		return nil
	}
	if err := cg.em.Jsr(AbsL(0)); err != nil {
		return err
	}
	cg.addCodeReloc(uint32(opOff)+2, target, 0)
	return nil
}

func (cg *codegen) emitBra(l Label) error {
	idx := cg.brCount
	cg.brCount++
	opOff := cg.em.PC()
	cg.branches = append(cg.branches, branchRecord{idx: idx, opOff: opOff, label: l})
	if cg.plan != nil && idx < len(cg.plan.branchShort) && cg.plan.branchShort[idx] {
		return cg.em.BraS(l)
	}
	return cg.em.BraW(l)
}

func (cg *codegen) emitBcc(c Cond, l Label) error {
	idx := cg.brCount
	cg.brCount++
	opOff := cg.em.PC()
	cg.branches = append(cg.branches, branchRecord{idx: idx, opOff: opOff, label: l})
	if cg.plan != nil && idx < len(cg.plan.branchShort) && cg.plan.branchShort[idx] {
		return cg.em.BccS(c, l)
	}
	return cg.em.BccW(c, l)
}

func (cg *codegen) emitMoveAddrSymbol(target string, dst AReg) error {
	off := uint32(cg.em.PC()) + 2
	if err := cg.em.MoveA(SizeL, Imm(0), dst); err != nil {
		return err
	}
	cg.addCodeReloc(off, target, 0)
	return nil
}

func (cg *codegen) emitMoveAddrSymbolToDReg(target string, dst DReg) error {
	off := uint32(cg.em.PC()) + 2
	wasPeep := cg.em.peepEnabled
	cg.em.peepEnabled = false
	err := cg.em.Move(SizeL, Imm(0), Dn(dst))
	cg.em.peepEnabled = wasPeep
	if err != nil {
		return err
	}
	cg.em.peepOnWriteDReg(dst)
	cg.addCodeReloc(off, target, 0)
	return nil
}

func globalSizeAlign(g *ir.Global) (size, align uint32) {
	if g.Type != nil {
		size = g.Type.Size
	}
	if uint32(len(g.InitData)) > size {
		size = uint32(len(g.InitData))
	}
	align = 2
	if g.Type != nil && g.Type.Align > align {
		align = g.Type.Align
	}
	if g.Align > align {
		align = g.Align
	}
	return size, align
}

func (cg *codegen) emitGlobals() error {
	all := make([]*ir.Global, 0, len(cg.unit.Rodata)+len(cg.unit.Globals))
	all = append(all, cg.unit.Rodata...)
	all = append(all, cg.unit.Globals...)

	overlayGroups := make(map[string]map[string][]*ir.Global)

	for _, g := range all {
		if g == nil {
			continue
		}
		size, align := globalSizeAlign(g)

		seg := g.Segment()
		switch seg {
		case ir.SegRodata:
			if align > cg.rodataAlign {
				cg.rodataAlign = align
			}
			off := ir.AlignUp(uint32(len(cg.rodata)), align)
			for uint32(len(cg.rodata)) < off {
				cg.rodata = append(cg.rodata, 0)
			}
			if err := cg.addSymbol(g.Name, SecRodata, off); err != nil {
				return err
			}
			buf := make([]byte, size)
			copy(buf, g.InitData)
			cg.rodata = append(cg.rodata, buf...)
			for _, rel := range g.Relocs {
				cg.relocs = append(cg.relocs, Reloc{
					Section: SecRodata,
					Offset:  off + rel.Offset,
					Target:  rel.Target,
					Addend:  rel.Addend,
					Kind:    RelocAbs32,
				})
			}

		case ir.SegData:
			off := ir.AlignUp(uint32(len(cg.data)), align)
			for uint32(len(cg.data)) < off {
				cg.data = append(cg.data, 0)
			}
			if err := cg.addSymbol(g.Name, SecData, off); err != nil {
				return err
			}
			buf := make([]byte, size)
			copy(buf, g.InitData)
			cg.data = append(cg.data, buf...)
			for _, rel := range g.Relocs {
				cg.relocs = append(cg.relocs, Reloc{
					Section: SecData,
					Offset:  off + rel.Offset,
					Target:  rel.Target,
					Addend:  rel.Addend,
					Kind:    RelocAbs32,
				})
			}

		case ir.SegBSS:
			if g.OverlayGroup != "" {
				slots := overlayGroups[g.OverlayGroup]
				if slots == nil {
					slots = make(map[string][]*ir.Global)
					overlayGroups[g.OverlayGroup] = slots
				}
				slots[g.OverlaySlot] = append(slots[g.OverlaySlot], g)
				continue
			}
			off := ir.AlignUp(cg.bssSize, align)
			if err := cg.addSymbol(g.Name, SecBSS, off); err != nil {
				return err
			}
			cg.bssSize = off + ir.EvenSize(size)
		}
	}

	if len(overlayGroups) > 0 {
		groupNames := make([]string, 0, len(overlayGroups))
		for name := range overlayGroups {
			groupNames = append(groupNames, name)
		}
		sort.Strings(groupNames)

		for _, gName := range groupNames {
			slots := overlayGroups[gName]
			slotNames := make([]string, 0, len(slots))
			maxGroupAlign := uint32(2)
			for sName, globals := range slots {
				slotNames = append(slotNames, sName)
				for _, g := range globals {
					_, align := globalSizeAlign(g)
					if align > maxGroupAlign {
						maxGroupAlign = align
					}
				}
			}
			sort.Strings(slotNames)

			groupBase := ir.AlignUp(cg.bssSize, maxGroupAlign)
			maxSlotSize := uint32(0)
			for _, sName := range slotNames {
				slotOff := groupBase
				for _, g := range slots[sName] {
					size, align := globalSizeAlign(g)
					off := ir.AlignUp(slotOff, align)
					if err := cg.addSymbol(g.Name, SecBSS, off); err != nil {
						return err
					}
					slotOff = off + ir.EvenSize(size)
				}
				if slotOff-groupBase > maxSlotSize {
					maxSlotSize = slotOff - groupBase
				}
			}
			cg.bssSize = groupBase + ir.EvenSize(maxSlotSize)
		}
	}
	return nil
}

func (cg *codegen) emitTailJump(target string) error {
	idx := cg.tailCnt
	cg.tailCnt++
	opOff := cg.em.PC()
	cg.calls = append(cg.calls, callRecord{idx: idx, opOff: opOff, target: target, isTail: true})
	if cg.plan != nil && idx < len(cg.plan.tailKind) {
		switch cg.plan.tailKind[idx] {
		case tailRelocBraS:
			if err := cg.em.BraDispS(2); err != nil {
				return err
			}
			cg.fixups = append(cg.fixups, codeFixup{opOff: opOff, target: target, isS: true})
			return nil
		case tailRelocBraW:
			if err := cg.em.BraDispW(0); err != nil {
				return err
			}
			cg.fixups = append(cg.fixups, codeFixup{opOff: opOff, target: target, isS: false})
			return nil
		}
	}
	if err := cg.em.Jmp(AbsL(0)); err != nil {
		return err
	}
	cg.addCodeReloc(uint32(opOff)+2, target, 0)
	return nil
}

type valLocKind uint8

const (
	locNone valLocKind = iota
	locReg
	locAReg
	locSlot
	locConst
	locParam
	locTupleBuf
	locRematGlobal
	locRematLocal
	locRematParamAddr
)

type valLoc struct {
	kind     valLocKind
	reg      DReg
	areg     AReg
	slotOff  int16 // negative offset from A6 for locSlot/locTupleBuf/locRematLocal, negative/positive for locRematParamAddr, positive base for locParam
	constVal int64
	sym      string
	size     Size
}

func (l valLoc) sameStorage(other valLoc) bool {
	if l.kind != other.kind {
		return false
	}
	switch l.kind {
	case locReg:
		return l.reg == other.reg
	case locAReg:
		return l.areg == other.areg
	case locSlot, locParam, locTupleBuf, locRematLocal, locRematParamAddr:
		return l.slotOff == other.slotOff
	case locRematGlobal:
		return l.sym == other.sym
	case locConst:
		return l.constVal == other.constVal
	default:
		return true
	}
}

type foldAddrKind uint8

const (
	foldGlobal foldAddrKind = iota + 1
	foldLocal
	foldBase
	foldIndex
	foldElided
)

type foldAddr struct {
	kind   foldAddrKind
	sym    string
	slot   int
	base   *ir.Value
	index  *ir.Value
	addend int32
}

type dbraCondInfo struct {
	pReg      DReg
	sz        Size
	bodyBlk   *ir.BasicBlock
	exitBlk   *ir.BasicBlock
	isUpward  bool
	pIdx      int
	initCount uint16
}

type dbraLatchInfo struct {
	condBlk *ir.BasicBlock
	pIdx    int
	pReg    DReg
	bodyBlk *ir.BasicBlock
	exitBlk *ir.BasicBlock
}

type abiArgKind uint8

const (
	abiStack abiArgKind = iota
	abiDReg
	abiAReg
)

type abiParamLoc struct {
	kind     abiArgKind
	dreg     DReg
	areg     AReg
	stackOff int16
	size     Size
}

type callABI struct {
	params     []abiParamLoc
	stackBytes uint32
	usesD0     bool
	usesD1     bool
	usesA0     bool
}

func computeCallABI(paramTypes []*ir.Type, numResults int) callABI {
	abi := callABI{
		params: make([]abiParamLoc, len(paramTypes)),
	}
	nextDReg := 0
	hasA0 := numResults < 2
	var stackOff uint32
	for i, pt := range paramTypes {
		if pt == nil || pt.IsAggregate() {
			abi.params[i] = abiParamLoc{kind: abiStack, stackOff: int16(stackOff)}
			stackOff += ir.StackSlotSize(ir.ArchM68k, pt)
			continue
		}
		sz, err := scalarSize(pt)
		if err != nil {
			abi.params[i] = abiParamLoc{kind: abiStack, stackOff: int16(stackOff)}
			stackOff += ir.StackSlotSize(ir.ArchM68k, pt)
			continue
		}
		if wantsAReg(pt) {
			if hasA0 {
				hasA0 = false
				abi.usesA0 = true
				abi.params[i] = abiParamLoc{kind: abiAReg, areg: A0, size: SizeL}
			} else {
				abi.params[i] = abiParamLoc{kind: abiStack, stackOff: int16(stackOff), size: sz}
				stackOff += ir.StackSlotSize(ir.ArchM68k, pt)
			}
			continue
		}
		switch nextDReg {
		case 0:
			nextDReg = 1
			abi.usesD0 = true
			abi.params[i] = abiParamLoc{kind: abiDReg, dreg: D0, size: sz}
		case 1:
			nextDReg = 2
			abi.usesD1 = true
			abi.params[i] = abiParamLoc{kind: abiDReg, dreg: D1, size: sz}
		default:
			abi.params[i] = abiParamLoc{kind: abiStack, stackOff: int16(stackOff), size: sz}
			stackOff += ir.StackSlotSize(ir.ArchM68k, pt)
		}
	}
	abi.stackBytes = stackOff
	return abi
}

type funcCompiler struct {
	cg               *codegen
	fn               *ir.Func
	em               *Emitter
	abi              callABI
	paramOffs        []int16
	regParamHome     []int16
	regParamFromHome []bool
	localOffs        []int16
	retPtrOff        int16
	locs             map[int]valLoc
	foldedAddrs      map[int]foldAddr
	fusedCmp         map[int]bool
	dbraSkipInstr    map[int]bool
	dbraCond         map[int]dbraCondInfo
	dbraLatch        map[int]dbraLatchInfo
	postIncPtr       map[int]AReg
	postIncSkip      map[int]bool
	blockLabels      map[int]Label
	epilogueLbl      Label
	frameSize        uint32
	usedCallee       RegMask
	savedRegCount    int
	omitFrame        bool
	spDelta          int32
}

func (cg *codegen) compileFunc(fn *ir.Func) error {
	if err := cg.addSymbol(fn.Name, SecCode, uint32(cg.em.PC())); err != nil {
		return err
	}
	if len(fn.Blocks) == 0 {
		return fmt.Errorf("m68k: function %q has no basic blocks", fn.Name)
	}

	paramTypes := make([]*ir.Type, len(fn.Params))
	for i, p := range fn.Params {
		paramTypes[i] = p.Type
	}
	abi := computeCallABI(paramTypes, len(fn.Results))

	fc := &funcCompiler{
		cg:               cg,
		fn:               fn,
		em:               cg.em,
		abi:              abi,
		paramOffs:        make([]int16, len(fn.Params)),
		regParamHome:     make([]int16, len(fn.Params)),
		regParamFromHome: make([]bool, len(fn.Params)),
		localOffs:        make([]int16, len(fn.Locals)),
		locs:             make(map[int]valLoc),
		foldedAddrs:      make(map[int]foldAddr),
		fusedCmp:         make(map[int]bool),
		dbraSkipInstr:    make(map[int]bool),
		dbraCond:         make(map[int]dbraCondInfo),
		dbraLatch:        make(map[int]dbraLatchInfo),
		postIncPtr:       make(map[int]AReg),
		postIncSkip:      make(map[int]bool),
		blockLabels:      make(map[int]Label, len(fn.Blocks)),
		epilogueLbl:      cg.em.NewLabel(),
	}

	// Layout incoming stack parameters starting at 8(A6) (adjusted to 4+4*saved+frameSize(SP) when frame omitted).
	for i, ap := range fc.abi.params {
		if ap.kind == abiStack {
			off := int32(8) + int32(ap.stackOff)
			if off > 32767 {
				return fmt.Errorf("m68k: function %q parameter offset overflow", fn.Name)
			}
			fc.paramOffs[i] = int16(off)
		} else {
			fc.paramOffs[i] = -1
		}
	}

	// Allocate negative frame offsets from A6.
	var frameUsed uint32
	allocSlot := func(sz uint32) (int16, error) {
		even := ir.EvenSize(sz)
		if even == 0 {
			even = 2
		}
		frameUsed += even
		if frameUsed > 32768 {
			return 0, fmt.Errorf("m68k: function %q frame size %d exceeds 32 KB LINK limit", fn.Name, frameUsed)
		}
		return -int16(frameUsed), nil
	}

	if len(fn.Results) >= 2 {
		off, err := allocSlot(4)
		if err != nil {
			return err
		}
		fc.retPtrOff = off
	}

	// Allocate home stack slots for any register-passed parameter referenced by OpParamAddr,
	// or loaded via multiple/non-entry OpParam instructions (e.g. out-param stores in return blocks).
	hasParamAddr := make([]bool, len(fn.Params))
	opParamCount := make([]int, len(fn.Params))
	opParamNonEntry := make([]bool, len(fn.Params))
	for bi, b := range fn.Blocks {
		for _, v := range b.Instrs {
			switch v.Op {
			case ir.OpParamAddr:
				idx := int(v.AuxInt)
				if idx >= 0 && idx < len(fn.Params) {
					hasParamAddr[idx] = true
				}
			case ir.OpParam:
				idx := int(v.AuxInt)
				if idx >= 0 && idx < len(fn.Params) {
					opParamCount[idx]++
					if bi != 0 {
						opParamNonEntry[idx] = true
					}
				}
			}
		}
	}
	for i, ap := range fc.abi.params {
		if ap.kind != abiStack {
			if opParamCount[i] > 1 || opParamNonEntry[i] {
				fc.regParamFromHome[i] = true
			}
			if hasParamAddr[i] || fc.regParamFromHome[i] {
				if _, err := fc.ensureRegParamHome(i, ap.size, allocSlot); err != nil {
					return err
				}
			}
		}
	}

	for i, l := range fn.Locals {
		sz := uint32(0)
		if l.Type != nil {
			sz = l.Type.Size
		}
		off, err := allocSlot(sz)
		if err != nil {
			return err
		}
		fc.localOffs[i] = off
	}

	for _, b := range fn.Blocks {
		fc.blockLabels[b.ID] = cg.em.NewLabel()
	}

	// Identify fused OpCmp + TermIf and folded address expressions before regalloc.
	fc.identifyFusedAndFolded()

	// Assign fixed locations for constants and tuple call buffers.
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if v.Type == nil || v.Type.Kind == ir.TypeVoid {
				continue
			}
			if v.Type.Kind == ir.TypeTuple {
				off, err := allocSlot(v.Type.Size)
				if err != nil {
					return err
				}
				fc.locs[v.ID] = valLoc{kind: locTupleBuf, slotOff: off}
				continue
			}
			sz, err := scalarSize(v.Type)
			if err != nil {
				return fmt.Errorf("func %s %s: %w", fn.Name, v.Op, err)
			}
			if v.Op == ir.OpConstInt {
				fc.locs[v.ID] = valLoc{kind: locConst, constVal: v.AuxInt, size: sz}
			}
		}
	}

	// Compute maximum dynamic SP adjustment and incoming stack-parameter offset
	// so SP-relative displacements under omitFrame can never overflow signed int16.
	var maxSpDelta int32 = 24
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			switch v.Op {
			case ir.OpCall:
				var abi callABI
				if callee := fc.cg.funcs[v.AuxSymbol]; callee != nil {
					ptypes := make([]*ir.Type, len(callee.Params))
					for i, p := range callee.Params {
						ptypes[i] = p.Type
					}
					abi = computeCallABI(ptypes, len(callee.Results))
				} else {
					ptypes := make([]*ir.Type, len(v.Args))
					for i, a := range v.Args {
						ptypes[i] = a.Type
					}
					abi = computeCallABI(ptypes, 1)
				}
				if d := int32(abi.stackBytes) + 12; d > maxSpDelta {
					maxSpDelta = d
				}
			case ir.OpCallIndirect:
				if len(v.Args) > 0 && v.Args[0].Type != nil {
					abi := computeCallABI(v.Args[0].Type.Params, len(v.Args[0].Type.Results))
					if d := int32(abi.stackBytes) + 12; d > maxSpDelta {
						maxSpDelta = d
					}
				}
			}
		}
		if b.Term.Kind == ir.TermJump {
			if d := int32(len(b.Term.Args)) * 4; d > maxSpDelta {
				maxSpDelta = d
			}
		}
	}
	var maxParamOff int32
	for _, off := range fc.paramOffs {
		if int32(off) > maxParamOff {
			maxParamOff = int32(off)
		}
	}
	if fc.abi.stackBytes > 0 {
		if end := int32(8) + int32(fc.abi.stackBytes); end > maxParamOff {
			maxParamOff = end
		}
	}

	// Omit frame pointer unless local frame exceeds 16 KB or SP-relative offsets could overflow int16,
	// freeing A6 as 5th callee-saved address register.
	fc.omitFrame = frameUsed <= 16384 && int32(frameUsed)+maxSpDelta+maxParamOff <= 32767

	// Snapshot pre-regalloc state so if spill slots push omitFrame past int16 range we can cleanly
	// disable omitFrame and re-run regalloc with A6 reserved as FP.
	preFrameUsed := frameUsed
	preUsedCallee := fc.usedCallee
	var preLocs map[int]valLoc
	var preRegParamHome []int16
	if fc.omitFrame {
		preLocs = make(map[int]valLoc, len(fc.locs))
		for k, v := range fc.locs {
			preLocs[k] = v
		}
		preRegParamHome = append([]int16(nil), fc.regParamHome...)
	}

	// Global cross-block + intra-block register allocation across D2..D7 and A2..A6 (or A2..A5).
	if err := fc.allocFuncRegs(allocSlot); err != nil {
		return err
	}
	savedRegBytes := int32(4 * bits.OnesCount16(uint16(fc.usedCallee)))
	if fc.omitFrame && int32(frameUsed)+maxSpDelta+maxParamOff+savedRegBytes > 32767 {
		fc.omitFrame = false
		frameUsed = preFrameUsed
		fc.locs = preLocs
		fc.regParamHome = preRegParamHome
		fc.usedCallee = preUsedCallee
		if err := fc.allocFuncRegs(allocSlot); err != nil {
			return err
		}
	}
	fc.identifyDBRALoops()
	fc.identifyPostIncWalks()

	fc.frameSize = frameUsed
	fc.savedRegCount = bits.OnesCount16(uint16(fc.usedCallee))

	fc.em.resetPeep()
	fc.em.peepEnabled = true
	defer func() {
		fc.em.resetPeep()
		fc.em.peepEnabled = false
	}()

	// Prologue: when omitFrame, save callee regs then allocate SP frame; otherwise LINK A6 + save callee regs.
	if fc.omitFrame {
		if fc.usedCallee != 0 {
			if err := fc.emitSaveCallee(fc.usedCallee); err != nil {
				return err
			}
		}
		if fc.frameSize > 0 {
			if err := adjustSP(fc.em, -int32(fc.frameSize)); err != nil {
				return err
			}
		}
	} else {
		linkDisp := int16(-int32(fc.frameSize))
		if err := fc.em.Link(FP, linkDisp); err != nil {
			return err
		}
		if fc.usedCallee != 0 {
			if err := fc.emitSaveCallee(fc.usedCallee); err != nil {
				return err
			}
		}
	}
	if err := fc.emitEntryRegParamMoves(); err != nil {
		return err
	}

	// Emit each basic block in order.
	hasEpilogueJump := false
	for bi, b := range fn.Blocks {
		if err := fc.em.Bind(fc.blockLabels[b.ID]); err != nil {
			return err
		}
		var nextBlk *ir.BasicBlock
		if bi+1 < len(fn.Blocks) {
			nextBlk = fn.Blocks[bi+1]
		}
		if tailCall, ok := fc.canTailCall(b); ok {
			for _, v := range b.Instrs[:len(b.Instrs)-1] {
				if fc.dbraSkipInstr[v.ID] || fc.postIncSkip[v.ID] {
					continue
				}
				if err := fc.emitInstr(v); err != nil {
					return fmt.Errorf("func %s %s (v%d): %w", fn.Name, v.Op, v.ID, err)
				}
			}
			if err := fc.emitTailCall(tailCall); err != nil {
				return fmt.Errorf("func %s tail call %s: %w", fn.Name, tailCall.AuxSymbol, err)
			}
			continue
		}
		for _, v := range b.Instrs {
			if fc.dbraSkipInstr[v.ID] || fc.postIncSkip[v.ID] {
				continue
			}
			if err := fc.emitInstr(v); err != nil {
				return fmt.Errorf("func %s %s (v%d): %w", fn.Name, v.Op, v.ID, err)
			}
		}
		if b.Term.Kind == ir.TermRet && nextBlk != nil {
			hasEpilogueJump = true
		}
		if err := fc.emitTerm(b, nextBlk); err != nil {
			return fmt.Errorf("func %s block %d term: %w", fn.Name, b.ID, err)
		}
	}

	// Epilogue (still emit when any block jumps to epilogueLbl or last block ends in TermRet;
	// if every block ended in tail call / trap, epilogue is only emitted if needed).
	_ = hasEpilogueJump
	if fc.spDelta != 0 {
		return fmt.Errorf("m68k: internal compiler error: non-zero spDelta %d at epilogue of %q", fc.spDelta, fn.Name)
	}
	if err := fc.em.Bind(fc.epilogueLbl); err != nil {
		return err
	}
	if fc.omitFrame {
		if fc.frameSize > 0 {
			if err := adjustSP(fc.em, int32(fc.frameSize)); err != nil {
				return err
			}
		}
		if fc.usedCallee != 0 {
			if err := fc.emitRestoreCallee(fc.usedCallee); err != nil {
				return err
			}
		}
	} else {
		if fc.usedCallee != 0 {
			if err := fc.emitRestoreCallee(fc.usedCallee); err != nil {
				return err
			}
		}
		if err := fc.em.Unlk(FP); err != nil {
			return err
		}
	}
	return fc.em.Rts()
}

func (fc *funcCompiler) ensureRegParamHome(pIdx int, sz Size, allocSlot func(uint32) (int16, error)) (int16, error) {
	if fc.regParamHome[pIdx] < 0 {
		return fc.regParamHome[pIdx], nil
	}
	off, err := allocSlot(uint32(sz))
	if err != nil {
		return 0, err
	}
	fc.regParamHome[pIdx] = off
	return off, nil
}

type regMove struct {
	srcID int
	dstID int
	sz    Size
}

type regLoadReq struct {
	dstKind   abiArgKind
	dstD      DReg
	dstA      AReg
	sz        Size
	val       *ir.Value
	tupleAddr bool
	tupleOff  int16
}

func regIDOfLoc(loc valLoc) int {
	switch loc.kind {
	case locReg:
		if loc.reg == D0 {
			return 0
		}
		if loc.reg == D1 {
			return 1
		}
	case locAReg:
		if loc.areg == A0 {
			return 2
		}
		if loc.areg == A1 {
			return 3
		}
	}
	return -1
}

func regIDOfDst(req regLoadReq) int {
	if req.dstKind == abiDReg {
		if req.dstD == D0 {
			return 0
		}
		return 1
	}
	if req.dstA == A0 {
		return 2
	}
	return 3
}

func (fc *funcCompiler) emitRegToReg(srcID, dstID int, sz Size) error {
	if srcID == dstID {
		return nil
	}
	dRegs := [2]DReg{D0, D1}
	aRegs := [2]AReg{A0, A1}
	switch {
	case srcID < 2 && dstID < 2:
		return fc.em.Move(sz, Dn(dRegs[srcID]), Dn(dRegs[dstID]))
	case srcID < 2 && dstID >= 2:
		return fc.em.MoveA(SizeL, Dn(dRegs[srcID]), aRegs[dstID-2])
	case srcID >= 2 && dstID < 2:
		if sz == SizeB {
			sz = SizeL
		}
		return fc.em.Move(sz, An(aRegs[srcID-2]), Dn(dRegs[dstID]))
	default:
		return fc.em.MoveA(SizeL, An(aRegs[srcID-2]), aRegs[dstID-2])
	}
}

func (fc *funcCompiler) emitRegExg(r1, r2 int) error {
	if r1 == r2 {
		return nil
	}
	dRegs := [2]DReg{D0, D1}
	aRegs := [2]AReg{A0, A1}
	if r1 < 2 && r2 < 2 {
		return fc.em.ExgDD(dRegs[r1], dRegs[r2])
	}
	if r1 >= 2 && r2 >= 2 {
		return fc.em.ExgAA(aRegs[r1-2], aRegs[r2-2])
	}
	if r1 < 2 {
		return fc.em.ExgDA(dRegs[r1], aRegs[r2-2])
	}
	return fc.em.ExgDA(dRegs[r2], aRegs[r1-2])
}

func (fc *funcCompiler) resolveRegMoves(in []regMove) error {
	var seenDst [4]bool
	var moves []regMove
	for _, m := range in {
		if m.dstID < 0 || m.dstID >= 4 {
			return fmt.Errorf("m68k: invalid parallel reg move dstID %d", m.dstID)
		}
		if seenDst[m.dstID] {
			return fmt.Errorf("m68k: duplicate parallel reg move dstID %d", m.dstID)
		}
		seenDst[m.dstID] = true
		if m.srcID != m.dstID {
			moves = append(moves, m)
		}
	}

	for len(moves) > 0 {
		freeIdx := -1
		for i, m := range moves {
			readElsewhere := false
			for j, other := range moves {
				if i != j && other.srcID == m.dstID {
					readElsewhere = true
					break
				}
			}
			if !readElsewhere {
				freeIdx = i
				break
			}
		}
		if freeIdx >= 0 {
			m := moves[freeIdx]
			if err := fc.emitRegToReg(m.srcID, m.dstID, m.sz); err != nil {
				return err
			}
			moves = append(moves[:freeIdx], moves[freeIdx+1:]...)
			continue
		}

		// Break cycle using EXG with zero scratch registers.
		m0 := moves[0]
		if err := fc.emitRegExg(m0.srcID, m0.dstID); err != nil {
			return err
		}
		var next []regMove
		for i := 1; i < len(moves); i++ {
			m := moves[i]
			if m.srcID == m0.dstID {
				m.srcID = m0.srcID
			}
			if m.srcID != m.dstID {
				next = append(next, m)
			}
		}
		moves = next
	}
	return nil
}

func (fc *funcCompiler) emitParallelRegLoads(reqs []regLoadReq) error {
	if len(reqs) == 0 {
		return nil
	}
	var regMoves []regMove
	var remaining []regLoadReq
	for _, req := range reqs {
		if req.tupleAddr || req.val == nil || req.val.Op == ir.OpConstInt {
			remaining = append(remaining, req)
			continue
		}
		loc, err := fc.locOf(req.val)
		if err != nil {
			return err
		}
		if srcID := regIDOfLoc(loc); srcID >= 0 {
			regMoves = append(regMoves, regMove{
				srcID: srcID,
				dstID: regIDOfDst(req),
				sz:    req.sz,
			})
		} else {
			remaining = append(remaining, req)
		}
	}

	if err := fc.resolveRegMoves(regMoves); err != nil {
		return err
	}

	for _, req := range remaining {
		if req.tupleAddr {
			if err := fc.em.Lea(fc.slotEA(req.tupleOff), req.dstA); err != nil {
				return err
			}
			continue
		}
		if req.dstKind == abiDReg {
			if err := fc.loadToDReg(req.val, req.dstD); err != nil {
				return err
			}
		} else {
			if err := fc.loadToAReg(req.val, req.dstA); err != nil {
				return err
			}
		}
	}
	return nil
}

func (fc *funcCompiler) emitEntryRegParamMoves() error {
	type entryMove struct {
		src valLoc
		dst valLoc
	}
	var nonCallerDst []entryMove
	var callerDst []regMove

	if len(fc.fn.Results) >= 2 {
		nonCallerDst = append(nonCallerDst, entryMove{
			src: valLoc{kind: locAReg, areg: A0, size: SizeL},
			dst: valLoc{kind: locSlot, slotOff: fc.retPtrOff, size: SizeL},
		})
	}

	// Index OpParam instructions by parameter index.
	paramVals := make(map[int][]*ir.Value)
	for _, b := range fc.fn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == ir.OpParam {
				idx := int(v.AuxInt)
				paramVals[idx] = append(paramVals[idx], v)
			}
		}
	}

	for i, ap := range fc.abi.params {
		if ap.kind == abiStack {
			continue
		}
		var srcLoc valLoc
		if ap.kind == abiDReg {
			srcLoc = valLoc{kind: locReg, reg: ap.dreg, size: ap.size}
		} else {
			srcLoc = valLoc{kind: locAReg, areg: ap.areg, size: SizeL}
		}
		if fc.regParamHome[i] < 0 {
			nonCallerDst = append(nonCallerDst, entryMove{
				src: srcLoc,
				dst: valLoc{kind: locSlot, slotOff: fc.regParamHome[i], size: ap.size},
			})
		}
		if fc.regParamFromHome[i] {
			continue
		}
		for _, v := range paramVals[i] {
			dstLoc, err := fc.locOf(v)
			if err != nil {
				return err
			}
			if dstLoc.kind == locNone || dstLoc.sameStorage(srcLoc) {
				continue
			}
			if fc.regParamHome[i] < 0 && dstLoc.kind == locSlot && dstLoc.slotOff == fc.regParamHome[i] {
				continue
			}
			if dstID := regIDOfLoc(dstLoc); dstID >= 0 {
				callerDst = append(callerDst, regMove{
					srcID: regIDOfLoc(srcLoc),
					dstID: dstID,
					sz:    ap.size,
				})
			} else {
				nonCallerDst = append(nonCallerDst, entryMove{src: srcLoc, dst: dstLoc})
			}
		}
	}

	for _, m := range nonCallerDst {
		if err := fc.emitCopyLoc(m.src, m.dst); err != nil {
			return err
		}
	}
	return fc.resolveRegMoves(callerDst)
}

func (fc *funcCompiler) emitSaveCallee(mask RegMask) error {
	if bits.OnesCount16(uint16(mask)) == 1 {
		ea, err := singleMaskEA(mask)
		if err == nil {
			return fc.em.Move(SizeL, ea, PreDec(SP))
		}
	}
	return fc.em.MoveMToMem(SizeL, mask, PreDec(SP))
}

func (fc *funcCompiler) emitRestoreCallee(mask RegMask) error {
	if bits.OnesCount16(uint16(mask)) == 1 {
		if ea, err := singleMaskEA(mask); err == nil && ea.Kind == EADataReg {
			return fc.em.Move(SizeL, PostInc(SP), ea)
		}
		if ea, err := singleMaskEA(mask); err == nil && ea.Kind == EAAddrReg {
			return fc.em.MoveA(SizeL, PostInc(SP), AReg(ea.Reg))
		}
	}
	return fc.em.MoveMFromMem(SizeL, PostInc(SP), mask)
}

func singleMaskEA(mask RegMask) (EA, error) {
	idx := bits.TrailingZeros16(uint16(mask))
	if idx < 8 {
		return Dn(DReg(idx)), nil
	}
	if idx < 16 {
		return An(AReg(idx - 8)), nil
	}
	return EA{}, fmt.Errorf("empty mask")
}

func scalarSize(t *ir.Type) (Size, error) {
	if t == nil {
		return 0, fmt.Errorf("m68k: nil scalar type")
	}
	switch t.Size {
	case 1:
		return SizeB, nil
	case 2:
		return SizeW, nil
	case 4:
		return SizeL, nil
	default:
		return 0, fmt.Errorf("m68k: unsupported scalar size %d for type %s", t.Size, t.String())
	}
}

func (fc *funcCompiler) slotEA(slotOff int16) EA {
	if fc.omitFrame {
		off := int32(fc.frameSize) + int32(slotOff) + fc.spDelta
		if off == 0 {
			return Ind(SP)
		}
		return Disp(int16(off), SP)
	}
	return Disp(slotOff, FP)
}

func (fc *funcCompiler) paramEA(paramOff int16) EA {
	if fc.omitFrame {
		off := int32(paramOff) - 4 + int32(4*fc.savedRegCount) + int32(fc.frameSize) + fc.spDelta
		if off == 0 {
			return Ind(SP)
		}
		return Disp(int16(off), SP)
	}
	return Disp(paramOff, FP)
}

func (fc *funcCompiler) paramAddrEA(slotOff int16) EA {
	if slotOff < 0 {
		return fc.slotEA(slotOff)
	}
	return fc.paramEA(slotOff)
}

func (fc *funcCompiler) rematLocFor(v *ir.Value) (valLoc, bool) {
	if v == nil {
		return valLoc{}, false
	}
	switch v.Op {
	case ir.OpAddrGlobal, ir.OpAddrFunc:
		return valLoc{kind: locRematGlobal, sym: v.AuxSymbol, size: SizeL}, true
	case ir.OpAddrLocal:
		idx := int(v.AuxInt)
		if idx >= 0 && idx < len(fc.localOffs) {
			return valLoc{kind: locRematLocal, slotOff: fc.localOffs[idx], size: SizeL}, true
		}
	case ir.OpParamAddr:
		idx := int(v.AuxInt)
		if idx >= 0 && idx < len(fc.paramOffs) {
			if fc.abi.params[idx].kind != abiStack {
				return valLoc{kind: locRematParamAddr, slotOff: fc.regParamHome[idx], size: SizeL}, true
			}
			return valLoc{kind: locRematParamAddr, slotOff: fc.paramOffs[idx], size: SizeL}, true
		}
	}
	return valLoc{}, false
}

func (fc *funcCompiler) locOf(v *ir.Value) (valLoc, error) {
	if v == nil {
		return valLoc{}, fmt.Errorf("m68k: nil SSA value")
	}
	loc, ok := fc.locs[v.ID]
	if !ok {
		return valLoc{}, fmt.Errorf("m68k: unallocated location for v%d (%s)", v.ID, v.Op)
	}
	return loc, nil
}

func (fc *funcCompiler) eaOf(loc valLoc) (EA, error) {
	switch loc.kind {
	case locReg:
		return Dn(loc.reg), nil
	case locAReg:
		return An(loc.areg), nil
	case locSlot:
		return fc.slotEA(loc.slotOff), nil
	case locParam:
		return fc.paramEA(loc.slotOff), nil
	case locConst:
		return Imm(uint32(loc.constVal)), nil
	default:
		return EA{}, fmt.Errorf("m68k: cannot form EA for location kind %d", loc.kind)
	}
}

func (fc *funcCompiler) loadToDReg(v *ir.Value, dst DReg) error {
	loc, err := fc.locOf(v)
	if err != nil {
		return err
	}
	sz := loc.size
	switch loc.kind {
	case locConst:
		val := uint32(loc.constVal)
		if loc.constVal >= -128 && loc.constVal <= 127 {
			return fc.em.MoveQ(int8(loc.constVal), dst)
		}
		switch sz {
		case SizeB:
			val &= 0xFF
		case SizeW:
			val &= 0xFFFF
		}
		return fc.em.Move(sz, Imm(val), Dn(dst))
	case locRematGlobal:
		return fc.cg.emitMoveAddrSymbolToDReg(loc.sym, dst)
	case locRematLocal:
		if err := fc.em.Pea(fc.slotEA(loc.slotOff)); err != nil {
			return err
		}
		return fc.em.Move(SizeL, PostInc(SP), Dn(dst))
	case locRematParamAddr:
		if err := fc.em.Pea(fc.paramAddrEA(loc.slotOff)); err != nil {
			return err
		}
		return fc.em.Move(SizeL, PostInc(SP), Dn(dst))
	case locReg:
		if loc.reg == dst {
			return nil
		}
	}
	srcEA, err := fc.eaOf(loc)
	if err != nil {
		return err
	}
	return fc.em.Move(sz, srcEA, Dn(dst))
}

func (fc *funcCompiler) loadToAReg(v *ir.Value, dst AReg) error {
	loc, err := fc.locOf(v)
	if err != nil {
		return err
	}
	switch loc.kind {
	case locConst:
		return fc.em.MoveA(SizeL, Imm(uint32(loc.constVal)), dst)
	case locRematGlobal:
		return fc.cg.emitMoveAddrSymbol(loc.sym, dst)
	case locRematLocal:
		return fc.em.Lea(fc.slotEA(loc.slotOff), dst)
	case locRematParamAddr:
		return fc.em.Lea(fc.paramAddrEA(loc.slotOff), dst)
	case locAReg:
		if loc.areg == dst {
			return nil
		}
	}
	srcEA, err := fc.eaOf(loc)
	if err != nil {
		return err
	}
	return fc.em.MoveA(SizeL, srcEA, dst)
}

func (fc *funcCompiler) storeFromDReg(v *ir.Value, src DReg) error {
	loc, err := fc.locOf(v)
	if err != nil {
		return err
	}
	switch loc.kind {
	case locNone:
		return nil
	case locReg:
		if loc.reg == src {
			return nil
		}
		return fc.em.Move(loc.size, Dn(src), Dn(loc.reg))
	case locAReg:
		return fc.em.MoveA(SizeL, Dn(src), loc.areg)
	default:
		dstEA, err := fc.eaOf(loc)
		if err != nil {
			return err
		}
		return fc.em.Move(loc.size, Dn(src), dstEA)
	}
}

func (fc *funcCompiler) storeFromAReg(v *ir.Value, src AReg) error {
	loc, err := fc.locOf(v)
	if err != nil {
		return err
	}
	switch loc.kind {
	case locNone:
		return nil
	case locAReg:
		if loc.areg == src {
			return nil
		}
		return fc.em.MoveA(SizeL, An(src), loc.areg)
	case locReg:
		return fc.em.Move(SizeL, An(src), Dn(loc.reg))
	default:
		dstEA, err := fc.eaOf(loc)
		if err != nil {
			return err
		}
		return fc.em.Move(SizeL, An(src), dstEA)
	}
}

// dstDReg returns either v's allocated DReg or fallback scratch (e.g. D0).
func (fc *funcCompiler) dstDReg(v *ir.Value, fallback DReg) (DReg, error) {
	loc, err := fc.locOf(v)
	if err != nil {
		return 0, err
	}
	if loc.kind == locReg {
		return loc.reg, nil
	}
	return fallback, nil
}

// resolveMemEA resolves a pointer operand (including folded address expressions)
// into a valid base-68000 memory EA, returning an optional reloc symbol/addend.
func (fc *funcCompiler) resolveMemEA(ptr *ir.Value) (ea EA, relocSym string, relocAddend int32, err error) {
	if fa, ok := fc.foldedAddrs[ptr.ID]; ok {
		switch fa.kind {
		case foldGlobal:
			return AbsL(0), fa.sym, fa.addend, nil
		case foldLocal:
			off := int32(fc.localOffs[fa.slot]) + fa.addend
			return fc.slotEA(int16(off)), "", 0, nil
		case foldBase:
			loc, err := fc.locOf(fa.base)
			if err != nil {
				return EA{}, "", 0, err
			}
			switch loc.kind {
			case locRematGlobal:
				return AbsL(0), loc.sym, fa.addend, nil
			case locRematLocal:
				tot := int32(loc.slotOff) + fa.addend
				if (!fc.omitFrame && tot >= -32768 && tot <= 32767) ||
					(fc.omitFrame && int32(fc.frameSize)+tot+fc.spDelta >= 0 && int32(fc.frameSize)+tot+fc.spDelta <= 32767) {
					return fc.slotEA(int16(tot)), "", 0, nil
				}
			case locRematParamAddr:
				tot := int32(loc.slotOff) + fa.addend
				if loc.slotOff < 0 {
					if (!fc.omitFrame && tot >= -32768 && tot <= 32767) ||
						(fc.omitFrame && int32(fc.frameSize)+tot+fc.spDelta >= 0 && int32(fc.frameSize)+tot+fc.spDelta <= 32767) {
						return fc.slotEA(int16(tot)), "", 0, nil
					}
				} else if (!fc.omitFrame && tot <= 32767) ||
					(fc.omitFrame && tot-4+int32(4*fc.savedRegCount)+int32(fc.frameSize)+fc.spDelta <= 32767) {
					return fc.paramEA(int16(tot)), "", 0, nil
				}
			}
			var baseReg AReg
			if loc.kind == locAReg {
				baseReg = loc.areg
			} else {
				if err := fc.loadToAReg(fa.base, A0); err != nil {
					return EA{}, "", 0, err
				}
				baseReg = A0
			}
			if fa.addend == 0 {
				return Ind(baseReg), "", 0, nil
			}
			return Disp(int16(fa.addend), baseReg), "", 0, nil
		case foldIndex:
			locB, err := fc.locOf(fa.base)
			if err != nil {
				return EA{}, "", 0, err
			}
			var baseReg AReg
			if locB.kind == locAReg {
				baseReg = locB.areg
			} else {
				if err := fc.loadToAReg(fa.base, A0); err != nil {
					return EA{}, "", 0, err
				}
				baseReg = A0
			}
			var idxReg DReg
			idxSz := IndexL
			locI, err := fc.locOf(fa.index)
			if err == nil && locI.kind == locReg && (locI.size == SizeL || (locI.size == SizeW && fa.index.Type != nil && fa.index.Type.IsSigned())) {
				idxReg = locI.reg
				if locI.size == SizeW {
					idxSz = IndexW
				}
			} else {
				if err := fc.loadExtendedTo32(fa.index, D1); err != nil {
					return EA{}, "", 0, err
				}
				idxReg = D1
			}
			return IdxD(0, baseReg, idxReg, idxSz), "", 0, nil
		}
	}

	loc, err := fc.locOf(ptr)
	if err != nil {
		return EA{}, "", 0, err
	}
	switch loc.kind {
	case locAReg:
		return Ind(loc.areg), "", 0, nil
	case locConst:
		return AbsL(uint32(loc.constVal)), "", 0, nil
	case locRematGlobal:
		return AbsL(0), loc.sym, 0, nil
	case locRematLocal:
		return fc.slotEA(loc.slotOff), "", 0, nil
	case locRematParamAddr:
		return fc.paramAddrEA(loc.slotOff), "", 0, nil
	}
	if err := fc.loadToAReg(ptr, A0); err != nil {
		return EA{}, "", 0, err
	}
	return Ind(A0), "", 0, nil
}

func (fc *funcCompiler) emitMoveWithReloc(sz Size, srcEA, dstEA EA, sym string, addend int32, relocInSrc bool) error {
	pc := uint32(fc.em.PC())
	opExtBytes := uint32(2)
	if relocInSrc {
		// AbsL is the first extension word after opcode.
		if err := fc.em.Move(sz, srcEA, dstEA); err != nil {
			return err
		}
		fc.cg.addCodeReloc(pc+opExtBytes, sym, addend)
		return nil
	}
	// Reloc is in dstEA (AbsL): skip opcode (2B) + src extension bytes.
	srcExt := eaExtSize(srcEA, sz)
	if err := fc.em.Move(sz, srcEA, dstEA); err != nil {
		return err
	}
	fc.cg.addCodeReloc(pc+opExtBytes+srcExt, sym, addend)
	return nil
}

func eaExtSize(ea EA, sz Size) uint32 {
	switch ea.Kind {
	case EADataReg, EAAddrReg, EAIndirect, EAPostInc, EAPreDec:
		return 0
	case EADisp16, EAAbsW, EAPCDisp16, EAIndex8, EAPCIndex8:
		return 2
	case EAAbsL:
		return 4
	case EAImm:
		if sz == SizeL {
			return 4
		}
		return 2
	default:
		return 0
	}
}
