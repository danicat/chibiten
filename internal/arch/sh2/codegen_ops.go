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

func (fc *funcCompiler) emitInstr(v *ir.Value) error {
	switch v.Op {
	case ir.OpConstInt:
		dst := fc.destReg(v, R0)
		fc.em.EmitLoadConst32(dst, uint32(v.AuxInt))
		fc.storeVal(v, dst)
		return nil

	case ir.OpCopy:
		dst := fc.destReg(v, R0)
		fc.loadVal(v.Args[0], dst)
		fc.storeVal(v, dst)
		return nil

	case ir.OpParam:
		idx := int(v.AuxInt)
		if idx < 0 || idx >= len(fc.params) {
			return fmt.Errorf("OpParam index %d out of range", idx)
		}
		p := fc.params[idx]
		dst := fc.destReg(v, R0)
		if p.inReg {
			if p.hasHome {
				fc.loadFP32(p.homeOff, dst)
			} else if p.reg != dst {
				fc.em.Emit(EncMov(p.reg, dst))
			}
		} else if p.aggregate {
			callerOff := fc.frameSize + fc.savedBytes + p.stackOff
			fc.addrFP(callerOff, dst)
		} else {
			callerOff := fc.frameSize + fc.savedBytes + p.stackOff
			fc.loadFP32(callerOff, dst)
		}
		fc.storeVal(v, dst)
		return nil

	case ir.OpParamAddr:
		idx := int(v.AuxInt)
		if idx < 0 || idx >= len(fc.params) {
			return fmt.Errorf("OpParamAddr index %d out of range", idx)
		}
		p := fc.params[idx]
		dst := fc.destReg(v, R0)
		if p.inReg {
			fc.addrFP(p.homeOff, dst)
		} else {
			callerOff := fc.frameSize + fc.savedBytes + p.stackOff
			fc.addrFP(callerOff, dst)
		}
		fc.storeVal(v, dst)
		return nil

	case ir.OpAddrLocal:
		slot := int(v.AuxInt)
		if slot < 0 || slot >= len(fc.localOffs) {
			return fmt.Errorf("OpAddrLocal slot %d out of range", slot)
		}
		dst := fc.destReg(v, R0)
		fc.addrFP(fc.localOffs[slot], dst)
		fc.storeVal(v, dst)
		return nil

	case ir.OpAddrGlobal, ir.OpAddrFunc:
		dst := fc.destReg(v, R0)
		fc.em.EmitLoadSym32(dst, v.AuxSymbol, 0)
		fc.storeVal(v, dst)
		return nil

	case ir.OpFieldPtr:
		dst := fc.destReg(v, R0)
		fc.loadVal(v.Args[0], dst)
		off := v.AuxInt
		if off != 0 {
			if off >= -128 && off <= 127 {
				fc.em.Emit(EncAddImm(int8(off), dst))
			} else {
				fc.em.EmitLoadConst32(R1, uint32(off))
				fc.em.Emit(EncAdd(R1, dst))
			}
		}
		fc.storeVal(v, dst)
		return nil

	case ir.OpPtrAdd:
		fc.loadVal(v.Args[0], R1)
		fc.loadVal(v.Args[1], R2)
		fc.em.Emit(EncAdd(R2, R1))
		fc.storeVal(v, R1)
		return nil

	case ir.OpIndexPtr:
		fc.loadVal(v.Args[0], R1)
		fc.loadVal(v.Args[1], R2)
		stride := uint32(v.AuxInt)
		if stride != 1 {
			if stride > 0 && (stride&(stride-1)) == 0 {
				fc.emitConstShiftLeft(R2, trailingZeros32(stride))
			} else {
				fc.em.EmitLoadConst32(R0, stride)
				fc.em.Emit(EncMulL(R0, R2))
				fc.em.Emit(EncStsMACL(R2))
			}
		}
		fc.em.Emit(EncAdd(R2, R1))
		fc.storeVal(v, R1)
		return nil

	case ir.OpBoundsCheck:
		fc.loadVal(v.Args[0], R1) // index (unsigned)
		fc.loadVal(v.Args[1], R2) // len (unsigned)
		okLbl := fc.em.NewLabel()
		// T = (uint32(R1) >= uint32(R2)) -> trap if T == 1.
		fc.em.Emit(EncCmpHS(R2, R1))
		fc.em.EmitBF(okLbl)
		fc.cg.needTrap = true
		fc.em.EmitLoadSym32(R0, rtSymTrap, 0)
		fc.em.EmitJMP(R0)
		fc.em.Bind(okLbl)
		return nil

	case ir.OpAdd:
		fc.loadVal(v.Args[0], R1)
		fc.loadVal(v.Args[1], R2)
		fc.em.Emit(EncAdd(R2, R1))
		fc.emitNormalizeWidth(R1, v.Type)
		fc.storeVal(v, R1)
		return nil

	case ir.OpSub:
		fc.loadVal(v.Args[0], R1)
		fc.loadVal(v.Args[1], R2)
		fc.em.Emit(EncSub(R2, R1))
		fc.emitNormalizeWidth(R1, v.Type)
		fc.storeVal(v, R1)
		return nil

	case ir.OpMul:
		fc.loadVal(v.Args[0], R1)
		fc.loadVal(v.Args[1], R2)
		fc.em.Emit(EncMulL(R2, R1))
		fc.em.Emit(EncStsMACL(R1))
		fc.emitNormalizeWidth(R1, v.Type)
		fc.storeVal(v, R1)
		return nil

	case ir.OpDiv, ir.OpMod:
		return fc.emitDivMod(v)

	case ir.OpNeg:
		dst := fc.destReg(v, R1)
		fc.loadVal(v.Args[0], R1)
		fc.em.Emit(EncNeg(R1, dst))
		fc.emitNormalizeWidth(dst, v.Type)
		fc.storeVal(v, dst)
		return nil

	case ir.OpNot:
		dst := fc.destReg(v, R1)
		fc.loadVal(v.Args[0], R1)
		fc.em.Emit(EncNot(R1, dst))
		fc.emitNormalizeWidth(dst, v.Type)
		fc.storeVal(v, dst)
		return nil

	case ir.OpBoolNot:
		dst := fc.destReg(v, R0)
		fc.loadVal(v.Args[0], R1)
		fc.em.Emit(EncTst(R1, R1)) // T = (R1 == 0)
		fc.em.Emit(EncMovT(dst))
		fc.storeVal(v, dst)
		return nil

	case ir.OpAnd:
		fc.loadVal(v.Args[0], R1)
		fc.loadVal(v.Args[1], R2)
		fc.em.Emit(EncAnd(R2, R1))
		fc.storeVal(v, R1)
		return nil

	case ir.OpOr:
		fc.loadVal(v.Args[0], R1)
		fc.loadVal(v.Args[1], R2)
		fc.em.Emit(EncOr(R2, R1))
		fc.storeVal(v, R1)
		return nil

	case ir.OpXor:
		fc.loadVal(v.Args[0], R1)
		fc.loadVal(v.Args[1], R2)
		fc.em.Emit(EncXor(R2, R1))
		fc.storeVal(v, R1)
		return nil

	case ir.OpShl, ir.OpShr, ir.OpSar:
		return fc.emitShift(v)

	case ir.OpCmp:
		return fc.emitCmp(v)

	case ir.OpConvert:
		return fc.emitConvert(v)

	case ir.OpLoad:
		return fc.emitLoad(v, false)

	case ir.OpStore:
		return fc.emitStore(v, false)

	case ir.OpMMIOLoad:
		return fc.emitLoad(v, true)

	case ir.OpMMIOStore:
		return fc.emitStore(v, true)

	case ir.OpMemCopy:
		fc.loadVal(v.Args[0], R4) // dst
		fc.loadVal(v.Args[1], R5) // src
		fc.em.EmitLoadConst32(R6, uint32(v.AuxInt))
		fc.cg.needMemcpy = true
		fc.em.EmitLoadSym32(R0, rtSymMemcpy, 0)
		fc.em.EmitJSR(R0)
		return nil

	case ir.OpMemCopyDyn:
		fc.loadVal(v.Args[0], R4) // dst
		fc.loadVal(v.Args[1], R5) // src
		fc.loadVal(v.Args[2], R6) // len
		fc.cg.needMemcpy = true
		fc.em.EmitLoadSym32(R0, rtSymMemcpy, 0)
		fc.em.EmitJSR(R0)
		return nil

	case ir.OpMemZero:
		fc.loadVal(v.Args[0], R4) // dst
		fc.em.Emit(EncMovImm(0, R5))
		fc.em.EmitLoadConst32(R6, uint32(v.AuxInt))
		fc.cg.needMemset = true
		fc.em.EmitLoadSym32(R0, rtSymMemset, 0)
		fc.em.EmitJSR(R0)
		return nil

	case ir.OpCall:
		return fc.emitCall(v, false)

	case ir.OpCallIndirect:
		return fc.emitCall(v, true)

	case ir.OpSelect:
		if len(v.Args) != 1 || v.Args[0] == nil {
			return fmt.Errorf("OpSelect expects tuple call arg")
		}
		slots, ok := fc.tupleLocs[v.Args[0].ID]
		idx := int(v.AuxInt)
		if !ok || idx < 0 || idx >= len(slots) {
			return fmt.Errorf("OpSelect index %d out of range", idx)
		}
		dst := fc.destReg(v, R0)
		fc.loadFP32(slots[idx].spillOff, dst)
		fc.storeVal(v, dst)
		return nil

	case ir.OpNop:
		fc.em.EmitPinned(EncNop())
		return nil

	case ir.OpDisableIRQ:
		// Save old SR, set IMASK = 0xF (bits 7..4 = 1111) to disable maskable IRQs.
		fc.em.EmitPinned(EncStcSR(R0))
		if needsLocation(v) {
			fc.em.EmitPinned(EncMov(R0, R1))
		}
		fc.em.EmitPinned(EncOrImm(uint8(SRIMaskAll)))
		fc.em.EmitPinned(EncLdcSR(R0))
		if needsLocation(v) {
			fc.storeVal(v, R1)
		}
		return nil

	case ir.OpEnableIRQ:
		if len(v.Args) > 0 && v.Args[0] != nil {
			fc.loadVal(v.Args[0], R0)
			fc.em.EmitPinned(EncLdcSR(R0))
		} else {
			// Clear IMASK (bits 7..4) while preserving all other SR bits.
			fc.em.EmitPinned(EncStcSR(R0))
			fc.em.EmitLoadConst32(R1, SRIMaskMask)
			fc.em.EmitPinned(EncAnd(R1, R0))
			fc.em.EmitPinned(EncLdcSR(R0))
		}
		return nil

	case ir.OpCacheInvalidate:
		return fc.emitCacheInvalidate(v)

	case ir.OpCacheClean:
		// SH-2 cached space is write-through; dma.Clean acts as a compiler write barrier.
		fc.em.EmitPinned(EncNop())
		return nil

	case ir.OpAsmWords:
		fc.em.EmitRawWords(v.AuxWords)
		return nil

	default:
		return fmt.Errorf("unsupported IR op %s on SH-2", v.Op.String())
	}
}

func (fc *funcCompiler) emitNormalizeWidth(r Reg, t *ir.Type) {
	if t == nil {
		return
	}
	switch t.Kind {
	case ir.TypeBool, ir.TypeU8:
		fc.em.Emit(EncExtUB(r, r))
	case ir.TypeI8:
		fc.em.Emit(EncExtSB(r, r))
	case ir.TypeU16:
		fc.em.Emit(EncExtUW(r, r))
	case ir.TypeI16:
		fc.em.Emit(EncExtSW(r, r))
	}
}

func (fc *funcCompiler) emitDivMod(v *ir.Value) error {
	fc.loadVal(v.Args[0], R4)
	fc.loadVal(v.Args[1], R5)
	if v.Type != nil {
		fc.emitNormalizeWidth(R4, v.Type)
		fc.emitNormalizeWidth(R5, v.Type)
	}

	signed := v.Type != nil && v.Type.IsSigned()
	var sym string
	if fc.cg.opts.DividerMode == DividerHardware {
		if signed {
			fc.cg.needHWSDivMod = true
			sym = rtSymHWSDivMod32
		} else {
			fc.cg.needHWUDivMod = true
			sym = rtSymHWUDivMod32
		}
	} else {
		if signed {
			fc.cg.needSDivMod = true
			sym = rtSymSDivMod32
		} else {
			fc.cg.needUDivMod = true
			sym = rtSymUDivMod32
		}
	}

	fc.em.EmitLoadSym32(R0, sym, 0)
	fc.em.EmitJSR(R0)

	// Runtime helper returns quotient in R0, remainder in R1.
	resReg := R0
	if v.Op == ir.OpMod {
		resReg = R1
	}
	fc.emitNormalizeWidth(resReg, v.Type)
	fc.storeVal(v, resReg)
	return nil
}

func (fc *funcCompiler) emitShift(v *ir.Value) error {
	fc.loadVal(v.Args[0], R1)
	if v.Op == ir.OpShr && v.Type != nil {
		switch v.Type.Kind {
		case ir.TypeU8, ir.TypeBool:
			fc.em.Emit(EncExtUB(R1, R1))
		case ir.TypeU16:
			fc.em.Emit(EncExtUW(R1, R1))
		}
	} else if v.Op == ir.OpSar && v.Type != nil {
		switch v.Type.Kind {
		case ir.TypeI8:
			fc.em.Emit(EncExtSB(R1, R1))
		case ir.TypeI16:
			fc.em.Emit(EncExtSW(R1, R1))
		}
	}

	if v.Args[1] != nil && v.Args[1].Op == ir.OpConstInt {
		cnt := uint32(v.Args[1].AuxInt)
		if cnt >= 32 {
			if v.Op == ir.OpSar {
				// Arithmetic shift right by >=32 fills with sign bit.
				fc.em.Emit(EncShal(R1))
				fc.em.Emit(EncSubC(R1, R1)) // R1 = 0 - T (0 or -1)
			} else {
				fc.em.Emit(EncMovImm(0, R1))
			}
		} else {
			switch v.Op {
			case ir.OpShl:
				fc.emitConstShiftLeft(R1, cnt)
			case ir.OpShr:
				fc.emitConstShiftRightLogical(R1, cnt)
			case ir.OpSar:
				fc.emitConstShiftRightArith(R1, cnt)
			}
		}
		fc.emitNormalizeWidth(R1, v.Type)
		fc.storeVal(v, R1)
		return nil
	}

	// Dynamic shift count: SH7604 lacks SHLD/SHAD, so loop with DT.
	fc.loadVal(v.Args[1], R2)
	doneLbl := fc.em.NewLabel()
	loopLbl := fc.em.NewLabel()
	// If count == 0, skip loop.
	fc.em.Emit(EncTst(R2, R2))
	fc.em.EmitBT(doneLbl)
	// Cap count at 32 so huge counts never spin.
	fc.em.Emit(EncMovImm(32, R0))
	fc.em.Emit(EncCmpHS(R0, R2)) // T = (R2 >= 32)
	inRangeLbl := fc.em.NewLabel()
	fc.em.EmitBF(inRangeLbl)
	fc.em.Emit(EncMov(R0, R2))
	fc.em.Bind(inRangeLbl)

	fc.em.Bind(loopLbl)
	switch v.Op {
	case ir.OpShl:
		fc.em.Emit(EncShll(R1))
	case ir.OpShr:
		fc.em.Emit(EncShlr(R1))
	case ir.OpSar:
		fc.em.Emit(EncShar(R1))
	}
	fc.em.Emit(EncDT(R2))
	fc.em.EmitBF(loopLbl)
	fc.em.Bind(doneLbl)

	fc.emitNormalizeWidth(R1, v.Type)
	fc.storeVal(v, R1)
	return nil
}

func (fc *funcCompiler) emitConstShiftLeft(r Reg, cnt uint32) {
	for cnt >= 16 {
		fc.em.Emit(EncShll16(r))
		cnt -= 16
	}
	for cnt >= 8 {
		fc.em.Emit(EncShll8(r))
		cnt -= 8
	}
	for cnt >= 2 {
		fc.em.Emit(EncShll2(r))
		cnt -= 2
	}
	if cnt == 1 {
		fc.em.Emit(EncShll(r))
	}
}

func (fc *funcCompiler) emitConstShiftRightLogical(r Reg, cnt uint32) {
	for cnt >= 16 {
		fc.em.Emit(EncShlr16(r))
		cnt -= 16
	}
	for cnt >= 8 {
		fc.em.Emit(EncShlr8(r))
		cnt -= 8
	}
	for cnt >= 2 {
		fc.em.Emit(EncShlr2(r))
		cnt -= 2
	}
	if cnt == 1 {
		fc.em.Emit(EncShlr(r))
	}
}

func (fc *funcCompiler) emitConstShiftRightArith(r Reg, cnt uint32) {
	for i := uint32(0); i < cnt; i++ {
		fc.em.Emit(EncShar(r))
	}
}

func (fc *funcCompiler) emitCmp(v *ir.Value) error {
	fc.loadVal(v.Args[0], R1)
	fc.loadVal(v.Args[1], R2)
	if v.Args[0] != nil && v.Args[0].Type != nil {
		fc.emitNormalizeWidth(R1, v.Args[0].Type)
		fc.emitNormalizeWidth(R2, v.Args[0].Type)
	}

	invert := false
	switch v.AuxCond {
	case ir.CondEQ:
		fc.em.Emit(EncCmpEq(R2, R1))
	case ir.CondNE:
		fc.em.Emit(EncCmpEq(R2, R1))
		invert = true
	case ir.CondGE:
		fc.em.Emit(EncCmpGE(R2, R1))
	case ir.CondGT:
		fc.em.Emit(EncCmpGT(R2, R1))
	case ir.CondLE:
		fc.em.Emit(EncCmpGE(R1, R2)) // R2 >= R1 <=> R1 <= R2
	case ir.CondLT:
		fc.em.Emit(EncCmpGT(R1, R2)) // R2 > R1 <=> R1 < R2
	case ir.CondUGE:
		fc.em.Emit(EncCmpHS(R2, R1))
	case ir.CondUGT:
		fc.em.Emit(EncCmpHI(R2, R1))
	case ir.CondULE:
		fc.em.Emit(EncCmpHS(R1, R2)) // R2 >= R1 <=> R1 <= R2
	case ir.CondULT:
		fc.em.Emit(EncCmpHI(R1, R2)) // R2 > R1 <=> R1 < R2
	default:
		return fmt.Errorf("unsupported CondKind %v", v.AuxCond)
	}

	dst := fc.destReg(v, R0)
	if invert {
		fc.em.Emit(EncMovT(R0))
		fc.em.Emit(EncXorImm(1))
		if dst != R0 {
			fc.em.Emit(EncMov(R0, dst))
		}
	} else {
		fc.em.Emit(EncMovT(dst))
	}
	fc.storeVal(v, dst)
	return nil
}

func (fc *funcCompiler) emitConvert(v *ir.Value) error {
	dst := fc.destReg(v, R1)
	fc.loadVal(v.Args[0], dst)
	srcT := v.Args[0].Type
	dstT := v.Type
	if dstT == nil {
		fc.storeVal(v, dst)
		return nil
	}
	switch dstT.Kind {
	case ir.TypeBool:
		fc.em.Emit(EncTst(dst, dst)) // T = (dst == 0)
		fc.em.Emit(EncMovT(R0))
		fc.em.Emit(EncXorImm(1)) // R0 = (dst != 0)
		if dst != R0 {
			fc.em.Emit(EncMov(R0, dst))
		}
	case ir.TypeI8:
		fc.em.Emit(EncExtSB(dst, dst))
	case ir.TypeU8:
		fc.em.Emit(EncExtUB(dst, dst))
	case ir.TypeI16:
		if srcT != nil && srcT.Kind == ir.TypeU8 {
			fc.em.Emit(EncExtUB(dst, dst))
		} else if srcT != nil && srcT.Kind == ir.TypeI8 {
			fc.em.Emit(EncExtSB(dst, dst))
		} else {
			fc.em.Emit(EncExtSW(dst, dst))
		}
	case ir.TypeU16:
		if srcT != nil && srcT.Kind == ir.TypeU8 {
			fc.em.Emit(EncExtUB(dst, dst))
		} else if srcT != nil && srcT.Kind == ir.TypeI8 {
			fc.em.Emit(EncExtSB(dst, dst))
			fc.em.Emit(EncExtUW(dst, dst))
		} else {
			fc.em.Emit(EncExtUW(dst, dst))
		}
	case ir.TypeI32, ir.TypeU32, ir.TypePtr, ir.TypeFunc:
		if srcT != nil {
			switch srcT.Kind {
			case ir.TypeI8:
				fc.em.Emit(EncExtSB(dst, dst))
			case ir.TypeU8, ir.TypeBool:
				fc.em.Emit(EncExtUB(dst, dst))
			case ir.TypeI16:
				fc.em.Emit(EncExtSW(dst, dst))
			case ir.TypeU16:
				fc.em.Emit(EncExtUW(dst, dst))
			}
		}
	}
	fc.storeVal(v, dst)
	return nil
}

func (fc *funcCompiler) emitLoad(v *ir.Value, pinned bool) error {
	fc.loadVal(v.Args[0], R1)
	dst := fc.destReg(v, R0)
	emit := fc.em.Emit
	if pinned {
		emit = fc.em.EmitPinned
	}
	if v.Type == nil {
		return fmt.Errorf("load with nil type")
	}
	switch v.Type.Size {
	case 1:
		emit(EncMovBLoad(R1, dst))
		if !v.Type.IsSigned() {
			emit(EncExtUB(dst, dst))
		}
	case 2:
		emit(EncMovWLoad(R1, dst))
		if !v.Type.IsSigned() {
			emit(EncExtUW(dst, dst))
		}
	case 4:
		emit(EncMovLLoad(R1, dst))
	default:
		return fmt.Errorf("unsupported load size %d", v.Type.Size)
	}
	fc.storeVal(v, dst)
	return nil
}

func (fc *funcCompiler) emitStore(v *ir.Value, pinned bool) error {
	fc.loadVal(v.Args[0], R1) // addr
	fc.loadVal(v.Args[1], R2) // val
	emit := fc.em.Emit
	if pinned {
		emit = fc.em.EmitPinned
	}
	if v.Args[1] == nil || v.Args[1].Type == nil {
		return fmt.Errorf("store with nil value type")
	}
	switch v.Args[1].Type.Size {
	case 1:
		emit(EncMovBStore(R2, R1))
	case 2:
		emit(EncMovWStore(R2, R1))
	case 4:
		emit(EncMovLStore(R2, R1))
	default:
		return fmt.Errorf("unsupported store size %d", v.Args[1].Type.Size)
	}
	return nil
}

// emitCacheInvalidate lowers dma.Invalidate(addr, size) to SH-2 associative
// cache purge writes (0x40000000 | (addr & 0x1FFFFFF0)) across every covered
// 16-byte cache line.
func (fc *funcCompiler) emitCacheInvalidate(v *ir.Value) error {
	if len(v.Args) < 2 {
		return fmt.Errorf("OpCacheInvalidate requires addr and size args")
	}
	fc.loadVal(v.Args[0], R1) // addr
	fc.loadVal(v.Args[1], R2) // size

	doneLbl := fc.em.NewLabel()
	loopLbl := fc.em.NewLabel()

	// If size == 0, nothing to invalidate.
	fc.em.EmitPinned(EncTst(R2, R2))
	fc.em.EmitBT(doneLbl)

	// endMinus1 = addr + size - 1.
	fc.em.EmitPinned(EncAdd(R1, R2))
	fc.em.EmitPinned(EncAddImm(-1, R2))

	// lineCount = ((endMinus1 >> 4) - (addr >> 4)) + 1.
	fc.em.EmitPinned(EncShlr2(R2))
	fc.em.EmitPinned(EncShlr2(R2))
	fc.em.EmitPinned(EncMov(R1, R0))
	fc.em.EmitPinned(EncShlr2(R0))
	fc.em.EmitPinned(EncShlr2(R0))
	fc.em.EmitPinned(EncSub(R0, R2))
	fc.em.EmitPinned(EncAddImm(1, R2))

	// purgeAddr = 0x40000000 | (addr & 0x1FFFFFF0).
	fc.em.EmitLoadConst32(R0, 0x1FFFFFF0)
	fc.em.EmitPinned(EncAnd(R0, R1))
	fc.em.EmitLoadConst32(R0, CachePurgeBase)
	fc.em.EmitPinned(EncOr(R0, R1))

	// Write 0 to each 16-byte associative purge address.
	fc.em.EmitPinned(EncMovImm(0, R0))
	fc.em.Bind(loopLbl)
	fc.em.EmitPinned(EncMovLStore(R0, R1))
	fc.em.EmitPinned(EncAddImm(CacheLineBytes, R1))
	fc.em.EmitPinned(EncDT(R2))
	fc.em.EmitBF(loopLbl)

	fc.em.Bind(doneLbl)
	return nil
}

func (fc *funcCompiler) emitCall(v *ir.Value, indirect bool) error {
	var fnVal *ir.Value
	args := v.Args
	if indirect {
		if len(args) == 0 {
			return fmt.Errorf("OpCallIndirect missing function pointer arg")
		}
		fnVal = args[0]
		args = args[1:]
	}

	// Determine callee param types if known (needed to identify aggregate args).
	var paramTypes []*ir.Type
	if !indirect {
		if callee, ok := fc.cg.funcs[v.AuxSymbol]; ok {
			paramTypes = make([]*ir.Type, len(callee.Params))
			for i, p := range callee.Params {
				paramTypes[i] = p.Type
			}
		}
	} else if fnVal != nil && fnVal.Type != nil && fnVal.Type.Kind == ir.TypeFunc {
		paramTypes = fnVal.Type.Params
	}

	type callArg struct {
		val       *ir.Value
		inReg     bool
		reg       Reg
		stackOff  uint32
		aggregate bool
		aggSize   uint32
		aggAlign  uint32
	}
	planned := make([]callArg, len(args))
	regIdx := 0
	var stackArgBytes uint32
	for i, a := range args {
		var pt *ir.Type
		if i < len(paramTypes) {
			pt = paramTypes[i]
		}
		if pt != nil && pt.IsAggregate() {
			planned[i] = callArg{
				val:       a,
				aggregate: true,
				aggSize:   pt.Size,
				aggAlign:  pt.Align,
				stackOff:  stackArgBytes,
			}
			stackArgBytes += alignUp32(pt.Size, 4)
			continue
		}
		if regIdx < 4 {
			planned[i] = callArg{
				val:   a,
				inReg: true,
				reg:   FirstArgReg + Reg(regIdx),
			}
			regIdx++
		} else {
			planned[i] = callArg{
				val:      a,
				stackOff: stackArgBytes,
			}
			stackArgBytes += 4
		}
	}

	// Reserve outgoing stack argument area.
	if stackArgBytes > 0 {
		if stackArgBytes <= 128 {
			fc.em.Emit(EncAddImm(-int8(stackArgBytes), SP))
		} else {
			fc.em.EmitLoadConst32(R0, stackArgBytes)
			fc.em.Emit(EncSub(R0, SP))
		}
	}

	// Populate stack arguments first (aggregate copies may call __rt_memcpy).
	for _, pa := range planned {
		if pa.inReg {
			continue
		}
		if pa.aggregate {
			// Copy aggregate onto [SP+pa.stackOff .. SP+pa.stackOff+pa.aggSize)
			// using only scratch registers R0, R1, R2 so caller-saved registers
			// R3..R7 holding other call arguments are never clobbered.
			fc.loadVal(pa.val, R1) // src
			if pa.stackOff == 0 {
				fc.em.Emit(EncMov(SP, R2))
			} else if pa.stackOff <= 127 {
				fc.em.Emit(EncMov(SP, R2))
				fc.em.Emit(EncAddImm(int8(pa.stackOff), R2))
			} else {
				fc.em.EmitLoadConst32(R2, pa.stackOff)
				fc.em.Emit(EncAdd(SP, R2))
			}
			if pa.aggSize <= 64 && pa.aggAlign >= 4 && pa.stackOff%4 == 0 {
				rem := pa.aggSize
				for rem >= 4 {
					fc.em.Emit(EncMovLLoadPostInc(R1, R0))
					fc.em.Emit(EncMovLStore(R0, R2))
					fc.em.Emit(EncAddImm(4, R2))
					rem -= 4
				}
				for rem > 0 {
					fc.em.Emit(EncMovBLoadPostInc(R1, R0))
					fc.em.Emit(EncMovBStore(R0, R2))
					fc.em.Emit(EncAddImm(1, R2))
					rem--
				}
			} else if pa.aggSize <= 16 {
				for rem := pa.aggSize; rem > 0; rem-- {
					fc.em.Emit(EncMovBLoadPostInc(R1, R0))
					fc.em.Emit(EncMovBStore(R0, R2))
					fc.em.Emit(EncAddImm(1, R2))
				}
			} else {
				// Save R3 across loop counter use so R3..R7 remain intact.
				// R2 already holds the absolute destination address (old SP + stackOff),
				// so pushing R3 onto SP does not shift R2.
				fc.em.Emit(EncMovLStorePreDec(R3, SP))
				fc.em.EmitLoadConst32(R3, pa.aggSize)
				copyLoop := fc.em.NewLabel()
				fc.em.Bind(copyLoop)
				fc.em.Emit(EncMovBLoadPostInc(R1, R0))
				fc.em.Emit(EncMovBStore(R0, R2))
				fc.em.Emit(EncAddImm(1, R2))
				fc.em.Emit(EncDT(R3))
				fc.em.EmitBF(copyLoop)
				fc.em.Emit(EncMovLLoadPostInc(SP, R3))
			}
		} else {
			fc.loadVal(pa.val, R1)
			if pa.stackOff%4 == 0 && pa.stackOff/4 <= 15 {
				fc.em.Emit(EncMovLStoreDisp(R1, uint8(pa.stackOff/4), SP))
			} else {
				fc.em.EmitLoadConst32(R0, pa.stackOff)
				fc.em.Emit(EncMovLStoreIdx(R1, SP))
			}
		}
	}

	// Populate register arguments R4..R7 (cycle-safe so loading R4 cannot
	// clobber a later argument allocated in R4..R7 by linear scan).
	var regArgs []callArg
	for _, pa := range planned {
		if pa.inReg {
			regArgs = append(regArgs, pa)
		}
	}
	if len(regArgs) == 1 {
		fc.loadVal(regArgs[0].val, regArgs[0].reg)
	} else if len(regArgs) > 1 {
		for _, pa := range regArgs {
			fc.loadVal(pa.val, R1)
			fc.em.Emit(EncMovLStorePreDec(R1, SP))
		}
		for i := len(regArgs) - 1; i >= 0; i-- {
			fc.em.Emit(EncMovLLoadPostInc(SP, regArgs[i].reg))
		}
	}

	// Invoke callee.
	if indirect {
		fc.loadVal(fnVal, R0)
		fc.em.EmitJSR(R0)
	} else {
		fc.em.EmitLoadSym32(R0, v.AuxSymbol, 0)
		fc.em.EmitJSR(R0)
	}

	// Reclaim outgoing stack argument area (R7 is caller-saved, never a return reg).
	if stackArgBytes > 0 {
		if stackArgBytes <= 127 {
			fc.em.Emit(EncAddImm(int8(stackArgBytes), SP))
		} else {
			fc.em.EmitLoadConst32(R7, stackArgBytes)
			fc.em.Emit(EncAdd(R7, SP))
		}
	}

	// Store return value(s).
	if v.Type != nil && v.Type.Kind == ir.TypeTuple {
		slots := fc.tupleLocs[v.ID]
		if len(slots) > 4 {
			return fmt.Errorf("SH-2 multi-return supports at most 4 scalar results, got %d", len(slots))
		}
		if len(slots) > 0 {
			// Move R0 to caller-saved scratch R7 so storeFP32 (which uses R0 as
			// index scratch when spillOff >= 64) never clobbers R1..R3.
			fc.em.Emit(EncMov(R0, R7))
		}
		for i, sl := range slots {
			src := R0 + Reg(i)
			if i == 0 {
				src = R7
			}
			fc.storeFP32(src, sl.spillOff)
		}
	} else if needsLocation(v) {
		fc.storeVal(v, R0)
	}
	return nil
}

func (fc *funcCompiler) emitBlockParamCopies(target *ir.BasicBlock, args []*ir.Value) error {
	if target == nil || len(target.Params) == 0 {
		return nil
	}
	if len(args) != len(target.Params) {
		return fmt.Errorf("block %s expects %d args, got %d", target.Label, len(target.Params), len(args))
	}
	if len(args) == 1 {
		fc.loadVal(args[0], R1)
		fc.storeVal(target.Params[0], R1)
		return nil
	}
	// Cycle-safe parallel copy via temporary stack pushes (SP-relative, FP-invariant).
	for _, a := range args {
		fc.loadVal(a, R1)
		fc.em.Emit(EncMovLStorePreDec(R1, SP))
	}
	for i := len(target.Params) - 1; i >= 0; i-- {
		fc.em.Emit(EncMovLLoadPostInc(SP, R1))
		fc.storeVal(target.Params[i], R1)
	}
	return nil
}

func (fc *funcCompiler) emitTerm(b *ir.BasicBlock, nextBlk *ir.BasicBlock) error {
	t := &b.Term
	switch t.Kind {
	case ir.TermJump:
		if err := fc.emitBlockParamCopies(t.Target, t.Args); err != nil {
			return err
		}
		if t.Target != nextBlk {
			fc.em.EmitBRA(fc.blkLabels[t.Target])
		}
		return nil

	case ir.TermIf:
		fc.loadVal(t.Cond, R1)
		fc.em.Emit(EncTst(R1, R1)) // T = (R1 == 0)
		if len(t.ThenArgs) == 0 && len(t.ElseArgs) == 0 {
			if t.Then == nextBlk {
				fc.em.EmitBT(fc.blkLabels[t.Else])
			} else if t.Else == nextBlk {
				fc.em.EmitBF(fc.blkLabels[t.Then])
			} else {
				fc.em.EmitBT(fc.blkLabels[t.Else])
				fc.em.EmitBRA(fc.blkLabels[t.Then])
			}
			return nil
		}
		elseEdge := fc.em.NewLabel()
		fc.em.EmitBT(elseEdge)
		if err := fc.emitBlockParamCopies(t.Then, t.ThenArgs); err != nil {
			return err
		}
		fc.em.EmitBRA(fc.blkLabels[t.Then])
		fc.em.Bind(elseEdge)
		if err := fc.emitBlockParamCopies(t.Else, t.ElseArgs); err != nil {
			return err
		}
		if t.Else != nextBlk {
			fc.em.EmitBRA(fc.blkLabels[t.Else])
		}
		return nil

	case ir.TermSwitch:
		fc.loadVal(t.Tag, R1)
		for _, c := range t.Cases {
			fc.em.EmitLoadConst32(R2, uint32(c.Value))
			fc.em.Emit(EncCmpEq(R2, R1))
			if len(c.Args) == 0 {
				fc.em.EmitBT(fc.blkLabels[c.Target])
			} else {
				nextCase := fc.em.NewLabel()
				fc.em.EmitBF(nextCase)
				if err := fc.emitBlockParamCopies(c.Target, c.Args); err != nil {
					return err
				}
				fc.em.EmitBRA(fc.blkLabels[c.Target])
				fc.em.Bind(nextCase)
			}
		}
		if t.Default != nil {
			if err := fc.emitBlockParamCopies(t.Default, t.DefaultArgs); err != nil {
				return err
			}
			if t.Default != nextBlk {
				fc.em.EmitBRA(fc.blkLabels[t.Default])
			}
		}
		return nil

	case ir.TermRet:
		if len(t.Results) > 4 {
			return fmt.Errorf("SH-2 supports at most 4 scalar return values, got %d", len(t.Results))
		}
		// Load results in reverse or via stack if multiple to avoid clobbering.
		if len(t.Results) == 1 {
			fc.loadVal(t.Results[0], R0)
		} else if len(t.Results) > 1 {
			for _, r := range t.Results {
				fc.loadVal(r, R1)
				fc.em.Emit(EncMovLStorePreDec(R1, SP))
			}
			for i := len(t.Results) - 1; i >= 0; i-- {
				fc.em.Emit(EncMovLLoadPostInc(SP, R0+Reg(i)))
			}
		}
		if nextBlk != nil {
			fc.em.EmitBRA(fc.epilogueLabel)
		}
		return nil

	case ir.TermTrap:
		fc.cg.needTrap = true
		fc.em.EmitLoadSym32(R0, rtSymTrap, 0)
		fc.em.EmitJMP(R0)
		return nil

	case ir.TermNone:
		return nil

	default:
		return fmt.Errorf("unsupported terminator kind %v", t.Kind)
	}
}

func trailingZeros32(x uint32) uint32 {
	var n uint32
	for x != 0 && (x&1) == 0 {
		n++
		x >>= 1
	}
	return n
}
