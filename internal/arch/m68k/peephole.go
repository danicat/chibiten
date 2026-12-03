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

type peepState struct {
	ccrExactTst bool
	ccrReg      DReg
	ccrSize     Size

	constDValid [8]bool
	constDVal   [8]int8

	slotValid bool
	slotReg   DReg
	slotSize  Size
	slotEA    EA
}

func (e *Emitter) resetPeep() {
	e.peep = peepState{}
}

func isStackSlotEA(ea EA) bool {
	if ea.Kind == EADisp16 && (ea.Reg == uint8(SP) || ea.Reg == uint8(FP)) {
		return true
	}
	return ea.Kind == EAIndirect && ea.Reg == uint8(SP)
}

func sameStackSlotEA(a, b EA) bool {
	return a.Kind == b.Kind && a.Reg == b.Reg && a.Disp == b.Disp
}

func (e *Emitter) peepInvalidateDReg(d DReg) {
	if d > D7 {
		return
	}
	e.peep.constDValid[d] = false
	if e.peep.slotValid && e.peep.slotReg == d {
		e.peep.slotValid = false
	}
}

func (e *Emitter) peepInvalidateAReg(a AReg) {
	if a == SP || a == FP {
		e.peep.slotValid = false
	}
}

func (e *Emitter) peepCheckSideEffects(ea EA, isWrite bool) {
	if ea.Kind == EAPostInc || ea.Kind == EAPreDec {
		e.peepInvalidateAReg(AReg(ea.Reg))
		if isWrite {
			e.peep.slotValid = false
		}
		return
	}
	if isWrite && ea.Kind != EADataReg && ea.Kind != EAAddrReg {
		e.peep.slotValid = false
	}
}

func (e *Emitter) peepOnWriteDReg(d DReg) {
	if !e.peepEnabled {
		return
	}
	e.peepInvalidateDReg(d)
	e.peep.ccrExactTst = false
}

func (e *Emitter) peepOnLogic(sz Size, src, dst EA) {
	if !e.peepEnabled {
		return
	}
	e.peepCheckSideEffects(src, false)
	e.peepCheckSideEffects(dst, dst.Kind != EADataReg)
	if dst.Kind == EADataReg {
		d := DReg(dst.Reg)
		e.peepInvalidateDReg(d)
		e.peep.ccrExactTst = true
		e.peep.ccrReg = d
		e.peep.ccrSize = sz
	} else {
		e.peep.ccrExactTst = false
	}
}

func (e *Emitter) peepOnLogicEA(sz Size, dst EA, isClr bool) {
	if !e.peepEnabled {
		return
	}
	e.peepCheckSideEffects(dst, dst.Kind != EADataReg)
	if dst.Kind == EADataReg {
		d := DReg(dst.Reg)
		e.peepInvalidateDReg(d)
		if isClr && sz == SizeL {
			e.peep.constDValid[d] = true
			e.peep.constDVal[d] = 0
		}
		e.peep.ccrExactTst = true
		e.peep.ccrReg = d
		e.peep.ccrSize = sz
	} else {
		e.peep.ccrExactTst = false
	}
}

func (e *Emitter) peepTryElideTst(sz Size, dst EA) bool {
	if !e.peepEnabled || dst.Kind != EADataReg {
		return false
	}
	d := DReg(dst.Reg)
	return e.peep.ccrExactTst && e.peep.ccrReg == d && e.peep.ccrSize == sz
}

func (e *Emitter) peepOnTst(sz Size, dst EA) {
	if !e.peepEnabled {
		return
	}
	e.peepCheckSideEffects(dst, false)
	if dst.Kind == EADataReg {
		e.peep.ccrExactTst = true
		e.peep.ccrReg = DReg(dst.Reg)
		e.peep.ccrSize = sz
	} else {
		e.peep.ccrExactTst = false
	}
}

func (e *Emitter) peepTryElideMoveQ(imm int8, dst DReg) bool {
	if !e.peepEnabled || dst > D7 {
		return false
	}
	if e.peep.constDValid[dst] && e.peep.constDVal[dst] == imm {
		if !e.peep.ccrExactTst || e.peep.ccrReg != dst || e.peep.ccrSize != SizeL {
			e.peep.ccrExactTst = false
		}
		return true
	}
	return false
}

func (e *Emitter) peepOnMoveQ(imm int8, dst DReg) {
	if !e.peepEnabled {
		return
	}
	e.peepInvalidateDReg(dst)
	e.peep.constDValid[dst] = true
	e.peep.constDVal[dst] = imm
	e.peep.ccrExactTst = true
	e.peep.ccrReg = dst
	e.peep.ccrSize = SizeL
}

func (e *Emitter) peepRewriteMove(sz Size, src, dst EA) (newSrc EA, handled bool, err error) {
	if !e.peepEnabled {
		return src, false, nil
	}
	if sz == SizeL && src.Kind == EAImm && dst.Kind == EADataReg {
		v := int32(src.Addr)
		if v >= -128 && v <= 127 {
			return EA{}, true, e.MoveQ(int8(v), DReg(dst.Reg))
		}
	}
	if dst.Kind == EADataReg && isStackSlotEA(src) && e.peep.slotValid && e.peep.slotSize == sz && sameStackSlotEA(src, e.peep.slotEA) {
		d := DReg(dst.Reg)
		r := e.peep.slotReg
		if r == d {
			if !e.peep.ccrExactTst || e.peep.ccrReg != d || e.peep.ccrSize != sz {
				e.peep.ccrExactTst = false
			}
			return EA{}, true, nil
		}
		return Dn(r), false, nil
	}
	return src, false, nil
}

func (e *Emitter) peepOnMove(sz Size, src, dst EA) {
	if !e.peepEnabled {
		return
	}
	e.peepCheckSideEffects(src, false)
	e.peepCheckSideEffects(dst, dst.Kind != EADataReg && dst.Kind != EAAddrReg)
	if dst.Kind == EADataReg {
		d := DReg(dst.Reg)
		wasConst := false
		var constVal int8
		if sz == SizeL && src.Kind == EADataReg && src.Reg <= 7 && e.peep.constDValid[src.Reg] {
			wasConst = true
			constVal = e.peep.constDVal[src.Reg]
		} else if sz == SizeL && src.Kind == EAImm && int32(src.Addr) >= -128 && int32(src.Addr) <= 127 {
			wasConst = true
			constVal = int8(int32(src.Addr))
		}
		e.peepInvalidateDReg(d)
		if wasConst {
			e.peep.constDValid[d] = true
			e.peep.constDVal[d] = constVal
		}
		e.peep.ccrExactTst = true
		e.peep.ccrReg = d
		e.peep.ccrSize = sz
		return
	}
	e.peep.ccrExactTst = false
	if src.Kind == EADataReg && isStackSlotEA(dst) {
		e.peep.slotValid = true
		e.peep.slotReg = DReg(src.Reg)
		e.peep.slotSize = sz
		e.peep.slotEA = dst
	}
}

func (e *Emitter) peepRewriteLea(src EA, dst AReg) (handled bool, err error) {
	if !e.peepEnabled {
		return false, nil
	}
	if src.Kind == EAIndirect && AReg(src.Reg) == dst {
		return true, nil
	}
	if src.Kind == EADisp16 && AReg(src.Reg) == dst {
		if src.Disp == 0 {
			return true, nil
		}
		if src.Disp >= 1 && src.Disp <= 8 {
			return true, e.AddQ(SizeL, uint8(src.Disp), An(dst))
		}
		if src.Disp >= -8 && src.Disp <= -1 {
			return true, e.SubQ(SizeL, uint8(-src.Disp), An(dst))
		}
	}
	return false, nil
}

func (e *Emitter) peepRewriteAddSubA(isSub bool, sz Size, src EA, dst AReg) (handled bool, err error) {
	if !e.peepEnabled || sz != SizeL || src.Kind != EAImm {
		return false, nil
	}
	d := int32(src.Addr)
	if d == 0 {
		return true, nil
	}
	if d >= 1 && d <= 8 {
		if isSub {
			return true, e.SubQ(SizeL, uint8(d), An(dst))
		}
		return true, e.AddQ(SizeL, uint8(d), An(dst))
	}
	if d >= -8 && d <= -1 {
		if isSub {
			return true, e.AddQ(SizeL, uint8(-d), An(dst))
		}
		return true, e.SubQ(SizeL, uint8(-d), An(dst))
	}
	return false, nil
}
