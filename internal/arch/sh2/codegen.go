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
	"fmt"

	"github.com/danicat/chibiten/internal/ir"
)

const (
	rtSymUDivMod32   = "__rt_udivmod32"
	rtSymSDivMod32   = "__rt_sdivmod32"
	rtSymHWUDivMod32 = "__rt_hw_udivmod32"
	rtSymHWSDivMod32 = "__rt_hw_sdivmod32"
	rtSymMemcpy      = "__rt_memcpy"
	rtSymMemset      = "__rt_memset"
	rtSymTrap        = "__rt_trap"
)

// CompileUnit compiles a laid-out ArchSH2Master or ArchSH2Slave ir.CPUUnit
// using the default software DIV0S/DIV1 divider helper.
func CompileUnit(unit *ir.CPUUnit) (*CompiledUnit, error) {
	return CompileUnitWithOptions(unit, CompileOptions{})
}

// CompileUnitWithOptions compiles a laid-out SH-2 ir.CPUUnit into big-endian
// SH-2 machine code, .rodata, .data, .bss, symbols, and relocations.
func CompileUnitWithOptions(unit *ir.CPUUnit, opts CompileOptions) (*CompiledUnit, error) {
	if unit == nil {
		return nil, fmt.Errorf("sh2: cannot compile nil CPUUnit")
	}
	if unit.Arch != ir.ArchSH2Master && unit.Arch != ir.ArchSH2Slave {
		return nil, fmt.Errorf("sh2: unsupported CPUUnit arch %s", unit.Arch)
	}
	if err := ir.LayoutUnit(unit); err != nil {
		return nil, fmt.Errorf("sh2: layout validation failed: %w", err)
	}

	cg := &codegen{
		unit:        unit,
		opts:        opts,
		em:          NewEmitter(),
		rodataAlign: 4,
		symbols:     make(map[string]SymbolDef),
		funcLabels:  make(map[string]Label),
		funcs:       make(map[string]*ir.Func, len(unit.Funcs)),
	}

	for _, fn := range unit.Funcs {
		if fn == nil {
			continue
		}
		if _, dup := cg.funcs[fn.Name]; dup {
			return nil, fmt.Errorf("sh2: duplicate function symbol %q", fn.Name)
		}
		cg.funcs[fn.Name] = fn
	}
	if unit.Entry != nil {
		if _, ok := cg.funcs[unit.Entry.Name]; !ok {
			cg.funcs[unit.Entry.Name] = unit.Entry
		}
	}

	if err := cg.emitGlobals(); err != nil {
		return nil, err
	}

	// Deterministic function emission order: Entry first, then unit.Funcs in order.
	var ordered []*ir.Func
	emitted := make(map[string]bool)
	if unit.Entry != nil {
		ordered = append(ordered, unit.Entry)
		emitted[unit.Entry.Name] = true
	}
	for _, fn := range unit.Funcs {
		if fn != nil && !emitted[fn.Name] {
			ordered = append(ordered, fn)
			emitted[fn.Name] = true
		}
	}

	for _, fn := range ordered {
		lbl := cg.em.NewLabel()
		cg.funcLabels[fn.Name] = lbl
		cg.em.Bind(lbl)
		if err := cg.compileFunc(fn); err != nil {
			return nil, fmt.Errorf("sh2: func %s: %w", fn.Name, err)
		}
	}

	// Emit only the runtime helpers referenced by this CPUUnit.
	cg.emitRuntimeHelpers()

	code, labelOffs, codeRelocs, err := cg.em.Finalize(SecCode)
	if err != nil {
		return nil, err
	}

	for name, lbl := range cg.funcLabels {
		off, ok := labelOffs[lbl]
		if !ok {
			return nil, fmt.Errorf("sh2: missing label offset for function %q", name)
		}
		cg.symbols[name] = SymbolDef{
			Name:    name,
			Section: SecCode,
			Offset:  off,
		}
	}

	cg.relocs = append(cg.relocs, codeRelocs...)

	cu := &CompiledUnit{
		Core:        unit.Arch,
		Code:        alignPad4(code),
		Rodata:      alignPad4(cg.rodata),
		RodataAlign: cg.rodataAlign,
		Data:        alignPad4(cg.data),
		BSSLen:      alignUp32(cg.bssSize, 4),
		StackBytes:  unit.StackBytes,
		Symbols:     cg.symbols,
		Relocs:      cg.relocs,
	}
	if unit.Entry != nil {
		cu.EntrySymbol = unit.Entry.Name
		if sym, ok := cg.symbols[unit.Entry.Name]; ok {
			cu.EntryOffset = sym.Offset
		}
	}
	return cu, nil
}

type codegen struct {
	unit        *ir.CPUUnit
	opts        CompileOptions
	em          *Emitter
	rodata      []byte
	rodataAlign uint32
	data        []byte
	bssSize     uint32
	symbols     map[string]SymbolDef
	relocs      []Reloc
	funcLabels  map[string]Label
	funcs       map[string]*ir.Func

	needUDivMod   bool
	needSDivMod   bool
	needHWUDivMod bool
	needHWSDivMod bool
	needMemcpy    bool
	needMemset    bool
	needTrap      bool
}

func alignUp32(n, align uint32) uint32 {
	if align <= 1 {
		return n
	}
	rem := n % align
	if rem == 0 {
		return n
	}
	return n + (align - rem)
}

func alignPad4(b []byte) []byte {
	rem := len(b) % 4
	if rem == 0 {
		out := make([]byte, len(b))
		copy(out, b)
		return out
	}
	out := make([]byte, len(b)+(4-rem))
	copy(out, b)
	return out
}

func (cg *codegen) emitGlobals() error {
	emitOne := func(g *ir.Global) error {
		if g == nil {
			return nil
		}
		if _, dup := cg.symbols[g.Name]; dup {
			return fmt.Errorf("sh2: duplicate global symbol %q", g.Name)
		}
		align := g.Align
		if g.Type != nil && g.Type.Align > align {
			align = g.Type.Align
		}
		if align < 4 {
			align = 4
		}
		size := uint32(len(g.InitData))
		if g.Type != nil && g.Type.Size > size {
			size = g.Type.Size
		}

		seg := g.Segment()
		switch seg {
		case ir.SegRodata:
			if align > cg.rodataAlign {
				cg.rodataAlign = align
			}
			off := alignUp32(uint32(len(cg.rodata)), align)
			for uint32(len(cg.rodata)) < off {
				cg.rodata = append(cg.rodata, 0)
			}
			cg.symbols[g.Name] = SymbolDef{Name: g.Name, Section: SecRodata, Offset: off}
			buf := make([]byte, size)
			copy(buf, g.InitData)
			cg.rodata = append(cg.rodata, buf...)
			for _, r := range g.Relocs {
				cg.relocs = append(cg.relocs, Reloc{
					Section: SecRodata,
					Offset:  off + r.Offset,
					Target:  r.Target,
					Addend:  r.Addend,
					Kind:    RelocAbs32,
				})
			}
		case ir.SegData:
			off := alignUp32(uint32(len(cg.data)), align)
			for uint32(len(cg.data)) < off {
				cg.data = append(cg.data, 0)
			}
			cg.symbols[g.Name] = SymbolDef{Name: g.Name, Section: SecData, Offset: off}
			buf := make([]byte, size)
			copy(buf, g.InitData)
			cg.data = append(cg.data, buf...)
			for _, r := range g.Relocs {
				cg.relocs = append(cg.relocs, Reloc{
					Section: SecData,
					Offset:  off + r.Offset,
					Target:  r.Target,
					Addend:  r.Addend,
					Kind:    RelocAbs32,
				})
			}
		case ir.SegBSS:
			off := alignUp32(cg.bssSize, align)
			cg.symbols[g.Name] = SymbolDef{Name: g.Name, Section: SecBSS, Offset: off}
			cg.bssSize = off + size
		}
		return nil
	}

	for _, g := range cg.unit.Rodata {
		if err := emitOne(g); err != nil {
			return err
		}
	}
	for _, g := range cg.unit.Globals {
		if err := emitOne(g); err != nil {
			return err
		}
	}
	return nil
}

type paramInfo struct {
	inReg     bool
	reg       Reg
	stackOff  uint32 // Offset from caller's SP on entry (for stack-passed params)
	hasHome   bool
	homeOff   uint32 // Offset from FP for register-passed params referenced by OpParamAddr or spilled
	aggregate bool
}

type funcCompiler struct {
	cg             *codegen
	fn             *ir.Func
	em             *Emitter
	locs           map[int]valLoc
	tupleLocs      map[int][]valLoc // Multi-return call results stored in spill slots
	blkLabels      map[*ir.BasicBlock]Label
	epilogueLabel  Label
	params         []paramInfo
	localOffs      []uint32
	localsBytes    uint32
	spillBytes     uint32
	frameSize      uint32
	savedBytes     uint32
	needPR         bool
	needFrame      bool
	usedCalleeRegs []Reg
}

func (cg *codegen) compileFunc(fn *ir.Func) error {
	fc := &funcCompiler{
		cg:            cg,
		fn:            fn,
		em:            cg.em,
		locs:          make(map[int]valLoc),
		tupleLocs:     make(map[int][]valLoc),
		blkLabels:     make(map[*ir.BasicBlock]Label, len(fn.Blocks)),
		epilogueLabel: cg.em.NewLabel(),
	}

	for _, b := range fn.Blocks {
		fc.blkLabels[b] = cg.em.NewLabel()
	}

	// Determine whether PR must be saved (any call or runtime helper).
	paramAddrUsed := make(map[int]bool)
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if opCallsHelper(v.Op) {
				fc.needPR = true
			}
			if v.Op == ir.OpParamAddr {
				paramAddrUsed[int(v.AuxInt)] = true
			}
		}
	}

	// Classify incoming parameters according to SH-2 ABI:
	// First 4 scalar/ptr params in R4..R7; aggregates and extra params on stack (4-byte aligned).
	fc.params = make([]paramInfo, len(fn.Params))
	regIdx := 0
	var stackArgOff uint32
	for i, p := range fn.Params {
		if p.Type != nil && p.Type.IsAggregate() {
			fc.params[i] = paramInfo{
				aggregate: true,
				stackOff:  stackArgOff,
			}
			stackArgOff += alignUp32(p.Type.Size, 4)
			continue
		}
		if regIdx < 4 {
			fc.params[i] = paramInfo{
				inReg: true,
				reg:   FirstArgReg + Reg(regIdx),
			}
			regIdx++
		} else {
			fc.params[i] = paramInfo{
				stackOff: stackArgOff,
			}
			stackArgOff += 4
		}
	}

	// Lay out stack locals (4-byte aligned from FP = 0 upward).
	fc.localOffs = make([]uint32, len(fn.Locals))
	var off uint32
	for i, l := range fn.Locals {
		align := l.Align
		if align < 4 {
			align = 4
		}
		off = alignUp32(off, align)
		fc.localOffs[i] = off
		sz := l.Size
		if sz == 0 {
			sz = 4
		}
		off += alignUp32(sz, 4)
	}

	// Allocate home stack slots for register-passed parameters so R4..R7 are
	// never clobbered by caller-saved register allocation before OpParam runs.
	// Skip homing only for a single-block leaf function with one parameter whose
	// sole OpParam is strictly the first instruction.
	canSkipHome := !fc.needPR && len(fn.Blocks) == 1 && len(fn.Params) == 1 &&
		!paramAddrUsed[0] && len(fn.Blocks[0].Instrs) > 0 &&
		fn.Blocks[0].Instrs[0].Op == ir.OpParam && fn.Blocks[0].Instrs[0].AuxInt == 0
	if canSkipHome {
		for _, v := range fn.Blocks[0].Instrs[1:] {
			if v.Op == ir.OpParam && v.AuxInt == 0 {
				canSkipHome = false
				break
			}
		}
	}
	for i := range fc.params {
		if fc.params[i].inReg && !canSkipHome {
			fc.params[i].hasHome = true
			fc.params[i].homeOff = off
			off += 4
		}
	}
	fc.localsBytes = off

	// Run register allocation (populates fc.locs, fc.usedCalleeRegs, fc.spillBytes).
	fc.allocateRegs()

	// Allocate spill slots for multi-return TypeTuple calls (so OpSelect can read them).
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if (v.Op == ir.OpCall || v.Op == ir.OpCallIndirect) && v.Type != nil && v.Type.Kind == ir.TypeTuple {
				n := len(v.Type.Fields)
				slots := make([]valLoc, n)
				for i := 0; i < n; i++ {
					slotOff := fc.localsBytes + fc.spillBytes
					fc.spillBytes += 4
					slots[i] = valLoc{kind: locSpill, spillOff: slotOff}
				}
				fc.tupleLocs[v.ID] = slots
			}
		}
	}

	fc.frameSize = alignUp32(fc.localsBytes+fc.spillBytes, 4)
	hasStackParams := stackArgOff > 0
	fc.needFrame = fc.frameSize > 0 || hasStackParams

	fc.emitPrologue()

	for bi, b := range fn.Blocks {
		fc.em.Bind(fc.blkLabels[b])
		for _, v := range b.Instrs {
			if err := fc.emitInstr(v); err != nil {
				return fmt.Errorf("block %s %s (%s): %w", b.Label, v.String(), v.Op.String(), err)
			}
		}
		var nextBlk *ir.BasicBlock
		if bi+1 < len(fn.Blocks) {
			nextBlk = fn.Blocks[bi+1]
		}
		if err := fc.emitTerm(b, nextBlk); err != nil {
			return fmt.Errorf("block %s term: %w", b.Label, err)
		}
	}

	fc.emitEpilogue()
	return nil
}

func (fc *funcCompiler) emitPrologue() {
	var saved uint32
	if fc.needPR {
		fc.em.Emit(EncStsLPR(SP))
		saved += 4
	}
	for _, r := range fc.usedCalleeRegs {
		fc.em.Emit(EncMovLStorePreDec(r, SP))
		saved += 4
	}
	if fc.needFrame {
		fc.em.Emit(EncMovLStorePreDec(FP, SP))
		saved += 4
	}
	fc.savedBytes = saved

	if fc.frameSize > 0 {
		if fc.frameSize <= 128 {
			fc.em.Emit(EncAddImm(-int8(fc.frameSize), SP))
		} else {
			fc.em.EmitLoadConst32(R0, fc.frameSize)
			fc.em.Emit(EncSub(R0, SP))
		}
	}
	if fc.needFrame {
		fc.em.Emit(EncMov(SP, FP))
	}

	// Store register-passed parameters into their home slots immediately on entry.
	for i := range fc.params {
		p := fc.params[i]
		if p.inReg && p.hasHome {
			fc.storeFP32(p.reg, p.homeOff)
		}
	}
}

func (fc *funcCompiler) emitEpilogue() {
	fc.em.Bind(fc.epilogueLabel)

	if fc.frameSize > 0 {
		if fc.frameSize <= 127 {
			fc.em.Emit(EncAddImm(int8(fc.frameSize), SP))
		} else {
			// R7 is caller-saved and never holds a return value (R0..R3 hold results).
			fc.em.EmitLoadConst32(R7, fc.frameSize)
			fc.em.Emit(EncAdd(R7, SP))
		}
	}
	if fc.needFrame {
		fc.em.Emit(EncMovLLoadPostInc(SP, FP))
	}
	for i := len(fc.usedCalleeRegs) - 1; i >= 0; i-- {
		fc.em.Emit(EncMovLLoadPostInc(SP, fc.usedCalleeRegs[i]))
	}
	if fc.needPR {
		fc.em.Emit(EncLdsLPR(SP))
	}
	fc.em.EmitRTS()
}

// loadFP32 loads a 32-bit word from FP + off into dst.
// Clobbers R0 only when off >= 64 (and dst != R0).
func (fc *funcCompiler) loadFP32(off uint32, dst Reg) {
	if off%4 == 0 && off/4 <= 15 {
		fc.em.Emit(EncMovLLoadDisp(uint8(off/4), FP, dst))
		return
	}
	fc.em.EmitLoadConst32(R0, off)
	fc.em.Emit(EncMovLLoadIdx(FP, dst))
}

// storeFP32 stores a 32-bit word from src into FP + off.
// Clobbers R0 (and R2 when src == R0) only when off >= 64.
func (fc *funcCompiler) storeFP32(src Reg, off uint32) {
	if off%4 == 0 && off/4 <= 15 {
		fc.em.Emit(EncMovLStoreDisp(src, uint8(off/4), FP))
		return
	}
	if src == R0 {
		// Avoid clobbering R0 when computing the indexed offset.
		fc.em.Emit(EncMov(R0, R2))
		fc.em.EmitLoadConst32(R0, off)
		fc.em.Emit(EncMovLStoreIdx(R2, FP))
		return
	}
	fc.em.EmitLoadConst32(R0, off)
	fc.em.Emit(EncMovLStoreIdx(src, FP))
}

// addrFP computes FP + off into dst.
func (fc *funcCompiler) addrFP(off uint32, dst Reg) {
	if off == 0 {
		fc.em.Emit(EncMov(FP, dst))
		return
	}
	if off <= 127 {
		if dst != FP {
			fc.em.Emit(EncMov(FP, dst))
		}
		fc.em.Emit(EncAddImm(int8(off), dst))
		return
	}
	fc.em.EmitLoadConst32(dst, off)
	fc.em.Emit(EncAdd(FP, dst))
}

// loadVal loads SSA value v into dstReg.
func (fc *funcCompiler) loadVal(v *ir.Value, dst Reg) {
	if v == nil {
		fc.em.Emit(EncMovImm(0, dst))
		return
	}
	loc, ok := fc.locs[v.ID]
	if !ok || loc.kind == locNone {
		if v.Op == ir.OpConstInt {
			fc.em.EmitLoadConst32(dst, uint32(v.AuxInt))
		}
		return
	}
	switch loc.kind {
	case locReg:
		if loc.reg != dst {
			fc.em.Emit(EncMov(loc.reg, dst))
		}
	case locSpill:
		fc.loadFP32(loc.spillOff, dst)
	}
}

// storeVal stores srcReg into SSA value v's allocated location.
func (fc *funcCompiler) storeVal(v *ir.Value, src Reg) {
	if v == nil {
		return
	}
	loc, ok := fc.locs[v.ID]
	if !ok || loc.kind == locNone {
		return
	}
	switch loc.kind {
	case locReg:
		if loc.reg != src {
			fc.em.Emit(EncMov(src, loc.reg))
		}
	case locSpill:
		fc.storeFP32(src, loc.spillOff)
	}
}

// destReg returns the register allocated to v if it is in a register, otherwise fallback.
func (fc *funcCompiler) destReg(v *ir.Value, fallback Reg) Reg {
	if v != nil {
		if loc, ok := fc.locs[v.ID]; ok && loc.kind == locReg {
			return loc.reg
		}
	}
	return fallback
}
