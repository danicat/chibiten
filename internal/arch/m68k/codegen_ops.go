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

	"github.com/danicat/chibiten/internal/ir"
)

func (fc *funcCompiler) emitInstr(v *ir.Value) error {
	if fc.fusedCmp[v.ID] || fc.foldedAddrs[v.ID].kind != 0 || fc.postIncSkip[v.ID] {
		return nil
	}

	switch v.Op {
	case ir.OpConstInt:
		return nil // Materialized on demand.

	case ir.OpParam:
		pIdx := int(v.AuxInt)
		if pIdx < 0 || pIdx >= len(fc.abi.params) {
			return fmt.Errorf("m68k: OpParam index %d out of range in %q", pIdx, fc.fn.Name)
		}
		var srcEA EA
		if fc.abi.params[pIdx].kind != abiStack {
			if !fc.regParamFromHome[pIdx] {
				return nil // Already moved from entry ABI register before block 0.
			}
			srcEA = fc.slotEA(fc.regParamHome[pIdx])
		} else {
			srcEA = fc.paramEA(fc.paramOffs[pIdx])
		}
		loc, err := fc.locOf(v)
		if err != nil {
			return err
		}
		switch loc.kind {
		case locParam, locNone:
			return nil
		case locReg:
			return fc.em.Move(loc.size, srcEA, Dn(loc.reg))
		case locAReg:
			return fc.em.MoveA(SizeL, srcEA, loc.areg)
		default:
			if fc.regParamFromHome[pIdx] && loc.kind == locSlot && loc.slotOff == fc.regParamHome[pIdx] {
				return nil
			}
			return fc.em.Move(loc.size, srcEA, fc.slotEA(loc.slotOff))
		}

	case ir.OpCopy:
		loc, err := fc.locOf(v)
		if err != nil {
			return err
		}
		if loc.kind == locAReg {
			return fc.loadToAReg(v.Args[0], loc.areg)
		}
		dst, err := fc.dstDReg(v, D0)
		if err != nil {
			return err
		}
		if err := fc.loadToDReg(v.Args[0], dst); err != nil {
			return err
		}
		return fc.storeFromDReg(v, dst)

	case ir.OpAdd, ir.OpSub, ir.OpAnd, ir.OpOr, ir.OpXor:
		return fc.emitSimpleBinOp(v)

	case ir.OpMul:
		return fc.emitMul(v)

	case ir.OpDiv, ir.OpMod:
		return fc.emitDivMod(v)

	case ir.OpNeg:
		return fc.emitUnary(v, func(sz Size, d DReg) error { return fc.em.Neg(sz, Dn(d)) })

	case ir.OpNot:
		return fc.emitUnary(v, func(sz Size, d DReg) error { return fc.em.Not(sz, Dn(d)) })

	case ir.OpBoolNot:
		dst, err := fc.dstDReg(v, D0)
		if err != nil {
			return err
		}
		if err := fc.loadToDReg(v.Args[0], dst); err != nil {
			return err
		}
		_ = fc.em.Tst(SizeB, Dn(dst))
		_ = fc.em.Scc(CondEQ, Dn(dst))
		_ = fc.em.Neg(SizeB, Dn(dst))
		return fc.storeFromDReg(v, dst)

	case ir.OpShl, ir.OpShr, ir.OpSar:
		return fc.emitShift(v)

	case ir.OpCmp:
		return fc.emitCmp(v)

	case ir.OpConvert:
		return fc.emitConvert(v)

	case ir.OpAddrLocal:
		idx := int(v.AuxInt)
		if idx < 0 || idx >= len(fc.localOffs) {
			return fmt.Errorf("local slot %d out of range", idx)
		}
		loc, err := fc.locOf(v)
		if err != nil {
			return err
		}
		if loc.kind == locRematLocal || loc.kind == locNone {
			return nil
		}
		if loc.kind == locAReg {
			return fc.em.Lea(fc.slotEA(fc.localOffs[idx]), loc.areg)
		}
		_ = fc.em.Lea(fc.slotEA(fc.localOffs[idx]), A0)
		return fc.storeFromAReg(v, A0)

	case ir.OpParamAddr:
		idx := int(v.AuxInt)
		if idx < 0 || idx >= len(fc.paramOffs) {
			return fmt.Errorf("param index %d out of range", idx)
		}
		loc, err := fc.locOf(v)
		if err != nil {
			return err
		}
		if loc.kind == locRematParamAddr || loc.kind == locNone {
			return nil
		}
		var pea EA
		if fc.abi.params[idx].kind != abiStack {
			pea = fc.slotEA(fc.regParamHome[idx])
		} else {
			pea = fc.paramEA(fc.paramOffs[idx])
		}
		if loc.kind == locAReg {
			return fc.em.Lea(pea, loc.areg)
		}
		_ = fc.em.Lea(pea, A0)
		return fc.storeFromAReg(v, A0)

	case ir.OpAddrGlobal, ir.OpAddrFunc:
		loc, err := fc.locOf(v)
		if err != nil {
			return err
		}
		if loc.kind == locRematGlobal || loc.kind == locNone {
			return nil
		}
		if loc.kind == locAReg {
			return fc.cg.emitMoveAddrSymbol(v.AuxSymbol, loc.areg)
		}
		if loc.kind == locReg {
			return fc.cg.emitMoveAddrSymbolToDReg(v.AuxSymbol, loc.reg)
		}
		if err := fc.cg.emitMoveAddrSymbol(v.AuxSymbol, A0); err != nil {
			return err
		}
		return fc.storeFromAReg(v, A0)

	case ir.OpFieldPtr:
		return fc.emitPtrOffset(v, v.Args[0], v.AuxInt)

	case ir.OpIndexPtr:
		return fc.emitIndexPtr(v)

	case ir.OpPtrAdd:
		if v.Args[1].Op == ir.OpConstInt {
			return fc.emitPtrOffset(v, v.Args[0], v.Args[1].AuxInt)
		}
		loc, err := fc.locOf(v)
		if err != nil {
			return err
		}
		dstA := A0
		if loc.kind == locAReg {
			dstA = loc.areg
		}
		loc0, err0 := fc.locOf(v.Args[0])
		if err0 == nil && loc0.kind == locReg {
			// Load base pointer out of data reg before D1 is clobbered by index extension.
			if err := fc.loadToAReg(v.Args[0], dstA); err != nil {
				return err
			}
			if err := fc.loadExtendedTo32(v.Args[1], D1); err != nil {
				return err
			}
		} else {
			if err := fc.loadExtendedTo32(v.Args[1], D1); err != nil {
				return err
			}
			if err := fc.loadToAReg(v.Args[0], dstA); err != nil {
				return err
			}
		}
		_ = fc.em.AddA(SizeL, Dn(D1), dstA)
		if loc.kind == locAReg {
			return nil
		}
		return fc.storeFromAReg(v, dstA)

	case ir.OpBoundsCheck:
		okLbl := fc.em.NewLabel()
		if v.Args[1].Op == ir.OpConstInt {
			bound := uint32(v.Args[1].AuxInt)
			loc0, err := fc.locOf(v.Args[0])
			if err != nil {
				return err
			}
			cmpReg := D0
			if loc0.kind == locReg && loc0.size == SizeL {
				cmpReg = loc0.reg
			} else if err := fc.loadExtendedTo32(v.Args[0], D0); err != nil {
				return err
			}
			_ = fc.em.CmpI(SizeL, bound, Dn(cmpReg))
		} else {
			loc0, err0 := fc.locOf(v.Args[0])
			loc1, err1 := fc.locOf(v.Args[1])
			if err0 == nil && err1 == nil && loc1.kind == locReg && loc1.reg == D0 {
				if loc0.kind == locReg && loc0.reg == D1 {
					_ = fc.em.ExgDD(D0, D1)
					if err := fc.extendLoadedTo32(v.Args[0], D0); err != nil {
						return err
					}
					if err := fc.extendLoadedTo32(v.Args[1], D1); err != nil {
						return err
					}
				} else {
					if err := fc.loadExtendedTo32(v.Args[1], D1); err != nil {
						return err
					}
					if err := fc.loadExtendedTo32(v.Args[0], D0); err != nil {
						return err
					}
				}
			} else {
				if err := fc.loadExtendedTo32(v.Args[0], D0); err != nil {
					return err
				}
				if err := fc.loadExtendedTo32(v.Args[1], D1); err != nil {
					return err
				}
			}
			_ = fc.em.Cmp(SizeL, Dn(D1), D0)
		}
		_ = fc.em.BccS(CondCS, okLbl)
		if err := fc.cg.emitTailJump(rtSymTrap); err != nil {
			return err
		}
		return fc.em.Bind(okLbl)

	case ir.OpLoad:
		sz, err := scalarSize(v.Type)
		if err != nil {
			return err
		}
		var srcEA EA
		var sym string
		var addend int32
		if pReg, ok := fc.postIncPtr[v.ID]; ok {
			srcEA = PostInc(pReg)
		} else {
			srcEA, sym, addend, err = fc.resolveMemEA(v.Args[0])
			if err != nil {
				return err
			}
		}
		loc, err := fc.locOf(v)
		if err != nil {
			return err
		}
		if loc.kind == locAReg && sz == SizeL {
			pc := uint32(fc.em.PC())
			if err := fc.em.MoveA(SizeL, srcEA, loc.areg); err != nil {
				return err
			}
			if sym != "" {
				fc.cg.addCodeReloc(pc+2, sym, addend)
			}
			return nil
		}
		dst, err := fc.dstDReg(v, D0)
		if err != nil {
			return err
		}
		if sym != "" {
			if err := fc.emitMoveWithReloc(sz, srcEA, Dn(dst), sym, addend, true); err != nil {
				return err
			}
		} else {
			if err := fc.em.Move(sz, srcEA, Dn(dst)); err != nil {
				return err
			}
		}
		return fc.storeFromDReg(v, dst)

	case ir.OpStore:
		sz, err := scalarSize(v.Args[1].Type)
		if err != nil {
			return err
		}
		var dstEA EA
		var sym string
		var addend int32
		if pReg, ok := fc.postIncPtr[v.ID]; ok {
			dstEA = PostInc(pReg)
		} else {
			dstEA, sym, addend, err = fc.resolveMemEA(v.Args[0])
			if err != nil {
				return err
			}
		}
		var srcEA EA
		val := v.Args[1]
		if val.Op == ir.OpConstInt {
			imm := maskImmForSize(uint32(val.AuxInt), sz)
			isStackSlot := (dstEA.Kind == EADisp16 && (dstEA.Reg == uint8(FP) || dstEA.Reg == uint8(SP))) ||
				(dstEA.Kind == EAIndirect && dstEA.Reg == uint8(SP))
			if imm == 0 && isStackSlot && sym == "" {
				return fc.em.Clr(sz, dstEA)
			}
			srcEA = Imm(imm)
		} else {
			loc1, err := fc.locOf(val)
			if err != nil {
				return err
			}
			switch loc1.kind {
			case locReg:
				srcEA = Dn(loc1.reg)
			case locAReg:
				if sz == SizeB {
					if err := fc.loadToDReg(val, D0); err != nil {
						return err
					}
					srcEA = Dn(D0)
				} else {
					srcEA = An(loc1.areg)
				}
			default:
				if err := fc.loadToDReg(val, D0); err != nil {
					return err
				}
				srcEA = Dn(D0)
			}
		}
		if sym != "" {
			return fc.emitMoveWithReloc(sz, srcEA, dstEA, sym, addend, false)
		}
		return fc.em.Move(sz, srcEA, dstEA)

	case ir.OpMemCopy:
		return fc.emitMemCopy(v.Args[0], v.Args[1], uint32(v.AuxInt))

	case ir.OpMemCopyDyn:
		return fc.emitMemcpyCall(v.Args[0], v.Args[1], v.Args[2])

	case ir.OpMemZero:
		return fc.emitMemZero(v.Args[0], uint32(v.AuxInt))

	case ir.OpCall, ir.OpCallIndirect:
		return fc.emitCall(v)

	case ir.OpSelect:
		callLoc, err := fc.locOf(v.Args[0])
		if err != nil {
			return err
		}
		if callLoc.kind != locTupleBuf {
			return fmt.Errorf("OpSelect expects tuple call arg")
		}
		idx := int(v.AuxInt)
		t := v.Args[0].Type
		if idx < 0 || idx >= len(t.Fields) {
			return fmt.Errorf("OpSelect index %d out of range", idx)
		}
		f := t.Fields[idx]
		sz, err := scalarSize(v.Type)
		if err != nil {
			return err
		}
		off := callLoc.slotOff + int16(f.Offset)
		loc, err := fc.locOf(v)
		if err != nil {
			return err
		}
		if loc.kind == locAReg && sz == SizeL {
			return fc.em.MoveA(SizeL, fc.slotEA(off), loc.areg)
		}
		dst, err := fc.dstDReg(v, D0)
		if err != nil {
			return err
		}
		_ = fc.em.Move(sz, fc.slotEA(off), Dn(dst))
		return fc.storeFromDReg(v, dst)

	case ir.OpMMIOLoad:
		sz, err := scalarSize(v.Type)
		if err != nil {
			return err
		}
		dst, err := fc.dstDReg(v, D0)
		if err != nil {
			return err
		}
		if v.Args[0].Op == ir.OpConstInt {
			_ = fc.em.Move(sz, AbsL(uint32(v.Args[0].AuxInt)), Dn(dst))
		} else {
			loc0, err := fc.locOf(v.Args[0])
			if err != nil {
				return err
			}
			if loc0.kind == locAReg {
				_ = fc.em.Move(sz, Ind(loc0.areg), Dn(dst))
			} else {
				if err := fc.loadToAReg(v.Args[0], A0); err != nil {
					return err
				}
				_ = fc.em.Move(sz, Ind(A0), Dn(dst))
			}
		}
		return fc.storeFromDReg(v, dst)

	case ir.OpMMIOStore:
		sz, err := scalarSize(v.Args[1].Type)
		if err != nil {
			return err
		}
		var dstEA EA
		if v.Args[0].Op == ir.OpConstInt {
			dstEA = AbsL(uint32(v.Args[0].AuxInt))
		} else {
			loc0, err := fc.locOf(v.Args[0])
			if err != nil {
				return err
			}
			if loc0.kind == locAReg {
				dstEA = Ind(loc0.areg)
			} else {
				if err := fc.loadToAReg(v.Args[0], A0); err != nil {
					return err
				}
				dstEA = Ind(A0)
			}
		}
		if v.Args[1].Op == ir.OpConstInt {
			return fc.em.Move(sz, Imm(maskImmForSize(uint32(v.Args[1].AuxInt), sz)), dstEA)
		}
		loc1, err := fc.locOf(v.Args[1])
		if err == nil && loc1.kind == locReg {
			return fc.em.Move(sz, Dn(loc1.reg), dstEA)
		}
		if err == nil && loc1.kind == locAReg && sz == SizeL {
			return fc.em.Move(SizeL, An(loc1.areg), dstEA)
		}
		if err := fc.loadToDReg(v.Args[1], D0); err != nil {
			return err
		}
		return fc.em.Move(sz, Dn(D0), dstEA)

	case ir.OpNop:
		return fc.em.Nop()

	case ir.OpDisableIRQ:
		if v.Type != nil && v.Type.Kind != ir.TypeVoid {
			dst, err := fc.dstDReg(v, D0)
			if err != nil {
				return err
			}
			_ = fc.em.MoveFromSR(Dn(dst))
			_ = fc.em.MoveToSR(Imm(0x2700))
			return fc.storeFromDReg(v, dst)
		}
		return fc.em.MoveToSR(Imm(0x2700))

	case ir.OpEnableIRQ:
		if len(v.Args) > 0 {
			if err := fc.loadToDReg(v.Args[0], D0); err != nil {
				return err
			}
			return fc.em.MoveToSR(Dn(D0))
		}
		return fc.em.MoveToSR(Imm(0x2000))

	case ir.OpWaitVBlank:
		if fc.cg.unit != nil && fc.cg.unit.Arch == ir.ArchSub68k {
			return fmt.Errorf("m68k: OpWaitVBlank is not supported on Sega CD Sub-CPU (%s): 0x%08X is the RF5C164 PCM register base, not Mega Drive VBlank counter", fc.cg.unit.Arch, vblankCountAddr)
		}
		waitLbl := fc.em.NewLabel()
		_ = fc.em.Move(SizeL, AbsL(vblankCountAddr), Dn(D0))
		_ = fc.em.Bind(waitLbl)
		_ = fc.em.Cmp(SizeL, AbsL(vblankCountAddr), D0)
		return fc.em.BccS(CondEQ, waitLbl)

	case ir.OpZX0Unpack:
		if len(v.Args) != 4 {
			return fmt.Errorf("OpZX0Unpack expects 4 args, got %d", len(v.Args))
		}
		// Push in reverse order: srcLen, srcPtr, dstLen, dstPtr.
		for i := 3; i >= 0; i-- {
			if err := fc.pushArg32(v.Args[i], false); err != nil {
				return err
			}
			fc.spDelta += 4
		}
		if err := fc.cg.emitJsrSymbol(rtSymZX0Unpack); err != nil {
			return err
		}
		if err := adjustSP(fc.em, 16); err != nil {
			return err
		}
		fc.spDelta -= 16
		return fc.storeFromDReg(v, D0)

	case ir.OpUFTCUnpack:
		if len(v.Args) != 6 {
			return fmt.Errorf("OpUFTCUnpack expects 6 args, got %d", len(v.Args))
		}
		// Push in reverse order: numTiles(u16), startTile(u16), srcLen, srcPtr, dstLen, dstPtr.
		for i := 5; i >= 0; i-- {
			if err := fc.pushArg32(v.Args[i], i >= 4); err != nil {
				return err
			}
			fc.spDelta += 4
		}
		if err := fc.cg.emitJsrSymbol(rtSymUFTCUnpack); err != nil {
			return err
		}
		if err := adjustSP(fc.em, 24); err != nil {
			return err
		}
		fc.spDelta -= 24
		return nil

	case ir.OpAsmWords:
		for _, w := range v.AuxWords {
			if err := fc.em.EmitWord(w); err != nil {
				return err
			}
		}
		return nil

	case ir.OpAsm:
		return AssembleText(fc.em, v.AuxSymbol)

	case ir.OpCacheClean, ir.OpCacheInvalidate:
		return nil

	default:
		return fmt.Errorf("m68k: unsupported IR op %s", v.Op)
	}
}

func (fc *funcCompiler) pushArg32(arg *ir.Value, zeroExt bool) error {
	if arg.Op == ir.OpConstInt {
		val := uint32(arg.AuxInt)
		if zeroExt && arg.Type != nil {
			switch arg.Type.Size {
			case 2:
				val &= 0xFFFF
			case 1:
				val &= 0xFF
			}
		}
		if val == 0 {
			return fc.em.Clr(SizeL, PreDec(SP))
		}
		return fc.em.Move(SizeL, Imm(val), PreDec(SP))
	}
	if zeroExt && arg.Type != nil && arg.Type.Size < 4 {
		if err := fc.loadExtendedTo32(arg, D0); err != nil {
			return err
		}
		return fc.em.Move(SizeL, Dn(D0), PreDec(SP))
	}
	loc, err := fc.locOf(arg)
	if err != nil {
		return err
	}
	switch loc.kind {
	case locRematGlobal:
		pc := uint32(fc.em.PC())
		if err := fc.em.Pea(AbsL(0)); err != nil {
			return err
		}
		fc.cg.addCodeReloc(pc+2, loc.sym, 0)
		return nil
	case locRematLocal:
		return fc.em.Pea(fc.slotEA(loc.slotOff))
	case locRematParamAddr:
		return fc.em.Pea(fc.paramAddrEA(loc.slotOff))
	case locReg:
		if loc.size == SizeL {
			return fc.em.Move(SizeL, Dn(loc.reg), PreDec(SP))
		}
		if err := fc.loadExtendedTo32(arg, D0); err != nil {
			return err
		}
		return fc.em.Move(SizeL, Dn(D0), PreDec(SP))
	case locAReg:
		return fc.em.Move(SizeL, An(loc.areg), PreDec(SP))
	default:
		if err := fc.loadToDReg(arg, D0); err != nil {
			return err
		}
		return fc.em.Move(SizeL, Dn(D0), PreDec(SP))
	}
}

func (fc *funcCompiler) emitPtrOffset(v, base *ir.Value, off int64) error {
	loc, err := fc.locOf(v)
	if err != nil {
		return err
	}
	baseLoc, err := fc.locOf(base)
	if err != nil {
		return err
	}

	var srcA AReg
	if baseLoc.kind == locAReg {
		srcA = baseLoc.areg
	} else {
		if err := fc.loadToAReg(base, A0); err != nil {
			return err
		}
		srcA = A0
	}

	dstA := A0
	if loc.kind == locAReg {
		dstA = loc.areg
	}

	if off == 0 {
		if dstA != srcA {
			_ = fc.em.MoveA(SizeL, An(srcA), dstA)
		}
	} else if off >= 1 && off <= 8 && dstA == srcA {
		_ = fc.em.AddQ(SizeL, uint8(off), An(dstA))
	} else if off >= -8 && off <= -1 && dstA == srcA {
		_ = fc.em.SubQ(SizeL, uint8(-off), An(dstA))
	} else if off >= -32768 && off <= 32767 {
		_ = fc.em.Lea(Disp(int16(off), srcA), dstA)
	} else {
		if dstA != srcA {
			_ = fc.em.MoveA(SizeL, An(srcA), dstA)
		}
		_ = fc.em.AddA(SizeL, Imm(uint32(off)), dstA)
	}
	return fc.storeFromAReg(v, dstA)
}

func (fc *funcCompiler) prepareBinOpOperands(arg0, arg1 *ir.Value, dst, rhsReg DReg) (actualRhs DReg, srcEA EA, rhsPreloaded, arg0Preloaded bool, err error) {
	loc1, err := fc.locOf(arg1)
	if err != nil {
		return rhsReg, EA{}, false, false, err
	}
	if loc1.kind == locReg && loc1.reg == dst {
		if loc0, err0 := fc.locOf(arg0); err0 == nil && loc0.kind == locReg && loc0.reg == rhsReg {
			if err := fc.em.ExgDD(dst, rhsReg); err != nil {
				return rhsReg, EA{}, false, false, err
			}
			return rhsReg, Dn(rhsReg), true, true, nil
		}
		if err := fc.loadToDReg(arg1, rhsReg); err != nil {
			return rhsReg, EA{}, false, false, err
		}
		return rhsReg, Dn(rhsReg), true, false, nil
	}
	if loc1.kind == locReg {
		return loc1.reg, Dn(loc1.reg), true, false, nil
	}
	return rhsReg, EA{}, false, false, nil
}

func (fc *funcCompiler) emitSimpleBinOp(v *ir.Value) error {
	sz, err := scalarSize(v.Type)
	if err != nil {
		return err
	}
	dst, err := fc.dstDReg(v, D0)
	if err != nil {
		return err
	}

	arg0, arg1 := v.Args[0], v.Args[1]
	// For commutative ops, prefer keeping an operand already in dst on LHS.
	if v.Op == ir.OpAdd || v.Op == ir.OpAnd || v.Op == ir.OpOr || v.Op == ir.OpXor {
		if arg0.Op == ir.OpConstInt && arg1.Op != ir.OpConstInt {
			arg0, arg1 = arg1, arg0
		} else if loc1, err1 := fc.locOf(arg1); err1 == nil && loc1.kind == locReg && loc1.reg == dst {
			if loc0, err0 := fc.locOf(arg0); err0 != nil || loc0.kind != locReg || loc0.reg != dst {
				arg0, arg1 = arg1, arg0
			}
		}
	}

	// Quick ADDQ/SUBQ #1..8 peephole on ADD/SUB with constant.
	if (v.Op == ir.OpAdd || v.Op == ir.OpSub) && arg1.Op == ir.OpConstInt {
		c := signExtendConst(arg1.AuxInt, sz)
		if v.Op == ir.OpSub {
			c = -c
		}
		if err := fc.loadToDReg(arg0, dst); err != nil {
			return err
		}
		if c == 0 {
			return fc.storeFromDReg(v, dst)
		}
		if c >= 1 && c <= 8 {
			_ = fc.em.AddQ(sz, uint8(c), Dn(dst))
			return fc.storeFromDReg(v, dst)
		}
		if c >= -8 && c <= -1 {
			_ = fc.em.SubQ(sz, uint8(-c), Dn(dst))
			return fc.storeFromDReg(v, dst)
		}
		val := maskImmForSize(uint32(arg1.AuxInt), sz)
		if v.Op == ir.OpAdd {
			_ = fc.em.Add(sz, Imm(val), Dn(dst))
		} else {
			_ = fc.em.Sub(sz, Imm(val), Dn(dst))
		}
		return fc.storeFromDReg(v, dst)
	}

	// Protect non-commutative arg1 if it currently lives in dst.
	rhsReg := D1
	if dst == D1 {
		rhsReg = D0
	}
	var srcEA EA
	var rhsPreloaded, arg0Preloaded bool
	if arg1.Op == ir.OpConstInt {
		val := maskImmForSize(uint32(arg1.AuxInt), sz)
		if v.Op == ir.OpXor {
			if err := fc.loadToDReg(arg0, dst); err != nil {
				return err
			}
			_ = fc.em.EorI(sz, val, Dn(dst))
			return fc.storeFromDReg(v, dst)
		}
		srcEA = Imm(val)
	} else {
		rhsReg, srcEA, rhsPreloaded, arg0Preloaded, err = fc.prepareBinOpOperands(arg0, arg1, dst, rhsReg)
		if err != nil {
			return err
		}
	}

	if !arg0Preloaded {
		if err := fc.loadToDReg(arg0, dst); err != nil {
			return err
		}
	}
	if !rhsPreloaded && arg1.Op != ir.OpConstInt {
		if err := fc.loadToDReg(arg1, rhsReg); err != nil {
			return err
		}
		srcEA = Dn(rhsReg)
	}

	switch v.Op {
	case ir.OpAdd:
		_ = fc.em.Add(sz, srcEA, Dn(dst))
	case ir.OpSub:
		_ = fc.em.Sub(sz, srcEA, Dn(dst))
	case ir.OpAnd:
		_ = fc.em.And(sz, srcEA, Dn(dst))
	case ir.OpOr:
		_ = fc.em.Or(sz, srcEA, Dn(dst))
	case ir.OpXor:
		_ = fc.em.Eor(sz, rhsReg, Dn(dst))
	}
	return fc.storeFromDReg(v, dst)
}

func signExtendConst(v int64, sz Size) int32 {
	switch sz {
	case SizeB:
		return int32(int8(v))
	case SizeW:
		return int32(int16(v))
	default:
		return int32(v)
	}
}

func maskImmForSize(val uint32, sz Size) uint32 {
	switch sz {
	case SizeB:
		return val & 0xFF
	case SizeW:
		return val & 0xFFFF
	default:
		return val
	}
}

func (fc *funcCompiler) emitUnary(v *ir.Value, fn func(Size, DReg) error) error {
	sz, err := scalarSize(v.Type)
	if err != nil {
		return err
	}
	dst, err := fc.dstDReg(v, D0)
	if err != nil {
		return err
	}
	if err := fc.loadToDReg(v.Args[0], dst); err != nil {
		return err
	}
	if err := fn(sz, dst); err != nil {
		return err
	}
	return fc.storeFromDReg(v, dst)
}

func fitsSigned16(v *ir.Value) bool {
	if v == nil || v.Type == nil {
		return false
	}
	switch v.Type.Kind {
	case ir.TypeBool, ir.TypeI8, ir.TypeU8, ir.TypeI16:
		return true
	}
	if v.Op == ir.OpConstInt {
		s := signExtendConst(v.AuxInt, SizeL)
		return s >= -32768 && s <= 32767
	}
	if v.Op == ir.OpConvert && v.Args[0].Type != nil && v.Type.Size >= v.Args[0].Type.Size {
		switch v.Args[0].Type.Kind {
		case ir.TypeBool, ir.TypeI8, ir.TypeU8, ir.TypeI16:
			return true
		}
	}
	if v.Op == ir.OpAnd {
		if (v.Args[1].Op == ir.OpConstInt && (uint32(v.Args[1].AuxInt)&0xFFFF8000) == 0) ||
			(v.Args[0].Op == ir.OpConstInt && (uint32(v.Args[0].AuxInt)&0xFFFF8000) == 0) {
			return true
		}
	}
	if v.Op == ir.OpSar && v.Args[1].Op == ir.OpConstInt && v.Args[1].AuxInt >= 16 {
		return true
	}
	if v.Op == ir.OpShr && v.Args[1].Op == ir.OpConstInt && v.Args[1].AuxInt >= 17 {
		return true
	}
	return false
}

func fitsUnsigned16(v *ir.Value) bool {
	if v == nil || v.Type == nil {
		return false
	}
	switch v.Type.Kind {
	case ir.TypeBool, ir.TypeU8, ir.TypeU16:
		return true
	case ir.TypeI8, ir.TypeI16:
		return false
	}
	if v.Op == ir.OpConstInt {
		return uint32(v.AuxInt) <= 0xFFFF
	}
	if v.Op == ir.OpConvert && v.Args[0].Type != nil && v.Type.Size >= v.Args[0].Type.Size {
		switch v.Args[0].Type.Kind {
		case ir.TypeBool, ir.TypeU8, ir.TypeU16:
			return true
		}
	}
	if v.Op == ir.OpAnd {
		if (v.Args[1].Op == ir.OpConstInt && (uint32(v.Args[1].AuxInt)&0xFFFF0000) == 0) ||
			(v.Args[0].Op == ir.OpConstInt && (uint32(v.Args[0].AuxInt)&0xFFFF0000) == 0) {
			return true
		}
	}
	if v.Op == ir.OpShr && v.Args[1].Op == ir.OpConstInt && v.Args[1].AuxInt >= 16 {
		return true
	}
	return false
}

type mulNAFTerm struct {
	pos  uint8
	sign int8 // +1 or -1
}

// nafMulPlan decomposes a non-power-of-two multiplier u (>= 3) into a trailing
// left shift tz and a non-adjacent signed-digit form with at most maxTerms terms.
func nafMulPlan(u uint32, sz Size, maxTerms int) (tz uint8, terms []mulNAFTerm, ok bool) {
	if u <= 2 || (u&(u-1)) == 0 {
		return 0, nil, false
	}
	tz = uint8(bits.TrailingZeros32(u))
	odd := u >> tz
	if odd <= 1 {
		return 0, nil, false
	}
	if odd == 3 {
		// 2+1 uses ADD + ADD (16 cyc) instead of LSL #2 + SUB (20 cyc).
		terms = []mulNAFTerm{{pos: 0, sign: +1}, {pos: 1, sign: +1}}
	} else {
		n := uint64(odd)
		var pos uint8
		for n > 0 {
			if (n & 1) != 0 {
				if (n & 3) == 3 {
					terms = append(terms, mulNAFTerm{pos: pos, sign: -1})
					n++
				} else {
					terms = append(terms, mulNAFTerm{pos: pos, sign: +1})
					n--
				}
				if len(terms) > maxTerms {
					return 0, nil, false
				}
			}
			n >>= 1
			pos++
		}
	}
	maxPos := uint8(30)
	maxGap := uint8(16)
	if sz == SizeW {
		maxPos = 14
		maxGap = 8
		if tz > 8 {
			return 0, nil, false
		}
	}
	if len(terms) < 2 || terms[len(terms)-1].pos > maxPos {
		return 0, nil, false
	}
	for i := len(terms) - 2; i >= 0; i-- {
		if terms[i+1].pos-terms[i].pos > maxGap {
			return 0, nil, false
		}
	}
	return tz, terms, true
}

func (fc *funcCompiler) emitShiftLeftConst(sz Size, shift uint8, dst DReg) {
	if shift == 0 {
		return
	}
	if shift == 1 {
		_ = fc.em.Add(sz, Dn(dst), Dn(dst))
		return
	}
	if sz == SizeL {
		_ = fc.emitShiftImmLong(ir.OpShl, shift, dst)
		return
	}
	if shift <= 8 {
		_ = fc.em.LslImm(sz, shift, dst)
		return
	}
	_ = fc.em.LslImm(sz, 8, dst)
	_ = fc.em.LslImm(sz, shift-8, dst)
}

func (fc *funcCompiler) emitNAFMul(sz Size, tz uint8, terms []mulNAFTerm, dst, tmp DReg) {
	_ = fc.em.Move(sz, Dn(dst), Dn(tmp))
	for i := len(terms) - 2; i >= 0; i-- {
		gap := terms[i+1].pos - terms[i].pos
		fc.emitShiftLeftConst(sz, gap, dst)
		if terms[i].sign > 0 {
			_ = fc.em.Add(sz, Dn(tmp), Dn(dst))
		} else {
			_ = fc.em.Sub(sz, Dn(tmp), Dn(dst))
		}
	}
	fc.emitShiftLeftConst(sz, tz, dst)
}

// emitMul32ByU16Const computes exact 32-bit (dst * u) mod 2^32 for any 1 <= u <= 65535
// using two hardware MULU.W instructions: (xL * u) + ((xH * u) << 16).
// Exact for both signed and unsigned 32-bit dst.
func (fc *funcCompiler) emitMul32ByU16Const(u uint32, dst, tmp DReg) {
	_ = fc.em.Move(SizeL, Dn(dst), Dn(tmp))
	_ = fc.em.Swap(tmp)
	_ = fc.em.MulU(Imm(u), tmp)
	_ = fc.em.Swap(tmp)
	_ = fc.em.Clr(SizeW, Dn(tmp))
	_ = fc.em.MulU(Imm(u), dst)
	_ = fc.em.Add(SizeL, Dn(tmp), Dn(dst))
}

func (fc *funcCompiler) canInlineMul32(v *ir.Value) bool {
	a, b := v.Args[0], v.Args[1]
	if a.Op == ir.OpConstInt || b.Op == ir.OpConstInt {
		c := a
		if b.Op == ir.OpConstInt {
			c = b
		}
		u := uint32(c.AuxInt)
		if u == 0 || u == 1 || u == 0xFFFFFFFF || (u&(u-1)) == 0 || u <= 0xFFFF {
			return true
		}
		if _, _, ok := nafMulPlan(u, SizeL, 4); ok {
			return true
		}
		if int32(u) < 0 {
			neg := uint32(-int32(u))
			if (neg & (neg - 1)) == 0 {
				return true
			}
			if _, _, ok := nafMulPlan(neg, SizeL, 3); ok {
				return true
			}
		}
	}
	if fitsUnsigned16(a) && fitsUnsigned16(b) {
		return true
	}
	if fitsSigned16(a) && fitsSigned16(b) {
		return true
	}
	return false
}

func (fc *funcCompiler) canInlineDivMod32(v *ir.Value) bool {
	a, b := v.Args[0], v.Args[1]
	if b.Op != ir.OpConstInt {
		return false
	}
	if v.Type.IsSigned() {
		s := int32(b.AuxInt)
		if s == 1 || s == -1 || (s > 1 && (uint32(s)&(uint32(s)-1)) == 0) {
			return true
		}
		if fitsSigned16(a) && s != 0 && s >= -32768 && s <= 32767 {
			return true
		}
		if fitsUnsigned16(a) && s >= 2 && s <= 65535 {
			return true
		}
		return false
	}
	u := uint32(b.AuxInt)
	if u == 1 || (u > 1 && (u&(u-1)) == 0) {
		return true
	}
	if fitsUnsigned16(a) && u >= 1 && u <= 65535 {
		return true
	}
	return false
}

func (fc *funcCompiler) emitMul(v *ir.Value) error {
	sz, err := scalarSize(v.Type)
	if err != nil {
		return err
	}
	arg0, arg1 := v.Args[0], v.Args[1]
	if arg0.Op == ir.OpConstInt && arg1.Op != ir.OpConstInt {
		arg0, arg1 = arg1, arg0
	}

	dst, err := fc.dstDReg(v, D0)
	if err != nil {
		return err
	}
	tmp := D1
	if dst == D1 {
		tmp = D0
	}

	if sz == SizeL {
		if arg1.Op == ir.OpConstInt {
			u := uint32(arg1.AuxInt)
			if u == 0 {
				_ = fc.em.MoveQ(0, dst)
				return fc.storeFromDReg(v, dst)
			}
			if u == 1 {
				if err := fc.loadToDReg(arg0, dst); err != nil {
					return err
				}
				return fc.storeFromDReg(v, dst)
			}
			if u == 0xFFFFFFFF {
				if err := fc.loadToDReg(arg0, dst); err != nil {
					return err
				}
				_ = fc.em.Neg(SizeL, Dn(dst))
				return fc.storeFromDReg(v, dst)
			}
			if shift, ok := powerOfTwoShift(u); ok {
				if err := fc.loadToDReg(arg0, dst); err != nil {
					return err
				}
				if err := fc.emitShiftImmLong(ir.OpShl, shift, dst); err != nil {
					return err
				}
				return fc.storeFromDReg(v, dst)
			}
			if tz, terms, ok := nafMulPlan(u, SizeL, 2); ok {
				if err := fc.loadToDReg(arg0, dst); err != nil {
					return err
				}
				fc.emitNAFMul(SizeL, tz, terms, dst, tmp)
				return fc.storeFromDReg(v, dst)
			}
		}
		if fitsUnsigned16(arg0) && fitsUnsigned16(arg1) {
			return fc.emitMul16(v, arg0, arg1, dst, false)
		}
		if fitsSigned16(arg0) && fitsSigned16(arg1) {
			return fc.emitMul16(v, arg0, arg1, dst, true)
		}
		if arg1.Op == ir.OpConstInt {
			u := uint32(arg1.AuxInt)
			if tz, terms, ok := nafMulPlan(u, SizeL, 4); ok {
				if err := fc.loadToDReg(arg0, dst); err != nil {
					return err
				}
				fc.emitNAFMul(SizeL, tz, terms, dst, tmp)
				return fc.storeFromDReg(v, dst)
			}
			if u <= 0xFFFF {
				if err := fc.loadToDReg(arg0, dst); err != nil {
					return err
				}
				fc.emitMul32ByU16Const(u, dst, tmp)
				return fc.storeFromDReg(v, dst)
			}
			if int32(u) < 0 {
				neg := uint32(-int32(u))
				if shift, ok := powerOfTwoShift(neg); ok {
					if err := fc.loadToDReg(arg0, dst); err != nil {
						return err
					}
					if err := fc.emitShiftImmLong(ir.OpShl, shift, dst); err != nil {
						return err
					}
					_ = fc.em.Neg(SizeL, Dn(dst))
					return fc.storeFromDReg(v, dst)
				}
				if tz, terms, ok := nafMulPlan(neg, SizeL, 3); ok {
					if err := fc.loadToDReg(arg0, dst); err != nil {
						return err
					}
					fc.emitNAFMul(SizeL, tz, terms, dst, tmp)
					_ = fc.em.Neg(SizeL, Dn(dst))
					return fc.storeFromDReg(v, dst)
				}
			}
		}
		return fc.emitRuntimeBinCall(v, rtSymMul32)
	}

	if sz == SizeB {
		if loc1, err1 := fc.locOf(arg1); err1 == nil && loc1.kind == locReg && loc1.reg == dst {
			if loc0, err0 := fc.locOf(arg0); err0 != nil || loc0.kind != locReg || loc0.reg != dst {
				arg0, arg1 = arg1, arg0
			}
		}
		rhsReg := D1
		if dst == D1 {
			rhsReg = D0
		}
		if loc1, err1 := fc.locOf(arg1); err1 == nil && loc1.kind == locReg && loc1.reg == dst {
			if err := fc.loadToDReg(arg1, rhsReg); err != nil {
				return err
			}
			widenByte(fc.em, rhsReg, v.Type.IsSigned())
			if err := fc.loadToDReg(arg0, dst); err != nil {
				return err
			}
		} else {
			if err := fc.loadToDReg(arg0, dst); err != nil {
				return err
			}
			if err := fc.loadToDReg(arg1, rhsReg); err != nil {
				return err
			}
			widenByte(fc.em, rhsReg, v.Type.IsSigned())
		}
		widenByte(fc.em, dst, v.Type.IsSigned())
		if v.Type.IsSigned() {
			_ = fc.em.MulS(Dn(rhsReg), dst)
		} else {
			_ = fc.em.MulU(Dn(rhsReg), dst)
		}
		return fc.storeFromDReg(v, dst)
	}

	// SizeW: strength reduction for 2-term NAF constants, else native MULS.W / MULU.W.
	if arg1.Op == ir.OpConstInt {
		u := uint32(arg1.AuxInt) & 0xFFFF
		if tz, terms, ok := nafMulPlan(u, SizeW, 2); ok {
			if err := fc.loadToDReg(arg0, dst); err != nil {
				return err
			}
			fc.emitNAFMul(SizeW, tz, terms, dst, tmp)
			return fc.storeFromDReg(v, dst)
		}
	}
	return fc.emitMul16(v, arg0, arg1, dst, v.Type.IsSigned())
}

func (fc *funcCompiler) emitMul16(v, arg0, arg1 *ir.Value, dst DReg, signed bool) error {
	if loc1, err1 := fc.locOf(arg1); err1 == nil && loc1.kind == locReg && loc1.reg == dst {
		if loc0, err0 := fc.locOf(arg0); err0 != nil || loc0.kind != locReg || loc0.reg != dst {
			arg0, arg1 = arg1, arg0
		}
	}
	rhsReg := D1
	if dst == D1 {
		rhsReg = D0
	}
	var srcEA EA
	var rhsPreloaded, arg0Preloaded bool
	if arg1.Op == ir.OpConstInt {
		srcEA = Imm(uint32(arg1.AuxInt) & 0xFFFF)
	} else {
		var err error
		rhsReg, srcEA, rhsPreloaded, arg0Preloaded, err = fc.prepareBinOpOperands(arg0, arg1, dst, rhsReg)
		if err != nil {
			return err
		}
	}
	if !arg0Preloaded {
		if err := fc.loadToDReg(arg0, dst); err != nil {
			return err
		}
	}
	if !rhsPreloaded && arg1.Op != ir.OpConstInt {
		if err := fc.loadToDReg(arg1, rhsReg); err != nil {
			return err
		}
		srcEA = Dn(rhsReg)
	}
	if signed {
		_ = fc.em.MulS(srcEA, dst)
	} else {
		_ = fc.em.MulU(srcEA, dst)
	}
	return fc.storeFromDReg(v, dst)
}

func (fc *funcCompiler) emitDivMod(v *ir.Value) error {
	sz, err := scalarSize(v.Type)
	if err != nil {
		return err
	}
	signed := v.Type.IsSigned()
	if sz == SizeL {
		if v.Args[1].Op == ir.OpConstInt {
			if signed {
				s := int32(v.Args[1].AuxInt)
				if s == 1 {
					dst, err := fc.dstDReg(v, D0)
					if err != nil {
						return err
					}
					if v.Op == ir.OpMod {
						_ = fc.em.MoveQ(0, dst)
					} else if err := fc.loadToDReg(v.Args[0], dst); err != nil {
						return err
					}
					return fc.storeFromDReg(v, dst)
				}
				if s == -1 {
					dst, err := fc.dstDReg(v, D0)
					if err != nil {
						return err
					}
					if v.Op == ir.OpMod {
						_ = fc.em.MoveQ(0, dst)
					} else {
						if err := fc.loadToDReg(v.Args[0], dst); err != nil {
							return err
						}
						_ = fc.em.Neg(SizeL, Dn(dst))
					}
					return fc.storeFromDReg(v, dst)
				}
				if s > 1 && (uint32(s)&(uint32(s)-1)) == 0 {
					shift, _ := powerOfTwoShift(uint32(s))
					dst, err := fc.dstDReg(v, D0)
					if err != nil {
						return err
					}
					if v.Op == ir.OpDiv {
						if err := fc.loadToDReg(v.Args[0], dst); err != nil {
							return err
						}
						skipBias := fc.em.NewLabel()
						_ = fc.em.Tst(SizeL, Dn(dst))
						_ = fc.em.BccS(CondPL, skipBias)
						bias := uint32(s - 1)
						if bias <= 8 {
							_ = fc.em.AddQ(SizeL, uint8(bias), Dn(dst))
						} else {
							_ = fc.em.AddI(SizeL, bias, Dn(dst))
						}
						_ = fc.em.Bind(skipBias)
						if err := fc.emitShiftImmLong(ir.OpSar, shift, dst); err != nil {
							return err
						}
						return fc.storeFromDReg(v, dst)
					}
					// Signed OpMod by 2^k: x - ((trunc(x / 2^k)) << k)
					if err := fc.loadToDReg(v.Args[0], dst); err != nil {
						return err
					}
					tmp := D1
					if dst == D1 {
						tmp = D0
					}
					_ = fc.em.Move(SizeL, Dn(dst), Dn(tmp))
					skipBias := fc.em.NewLabel()
					_ = fc.em.Tst(SizeL, Dn(tmp))
					_ = fc.em.BccS(CondPL, skipBias)
					bias := uint32(s - 1)
					if bias <= 8 {
						_ = fc.em.AddQ(SizeL, uint8(bias), Dn(tmp))
					} else {
						_ = fc.em.AddI(SizeL, bias, Dn(tmp))
					}
					_ = fc.em.Bind(skipBias)
					if err := fc.emitShiftImmLong(ir.OpSar, shift, tmp); err != nil {
						return err
					}
					if err := fc.emitShiftImmLong(ir.OpShl, shift, tmp); err != nil {
						return err
					}
					_ = fc.em.Sub(SizeL, Dn(tmp), Dn(dst))
					return fc.storeFromDReg(v, dst)
				}
				// Provably signed 16-bit dividend with non-zero 16-bit divisor (s != -1):
				// |arg0 / s| <= 16384, so DIVS.W can never overflow.
				if fitsSigned16(v.Args[0]) && s != 0 && s >= -32768 && s <= 32767 {
					dst, err := fc.dstDReg(v, D0)
					if err != nil {
						return err
					}
					if err := fc.loadToDReg(v.Args[0], dst); err != nil {
						return err
					}
					_ = fc.em.DivS(Imm(uint32(s)&0xFFFF), dst)
					if v.Op == ir.OpMod {
						_ = fc.em.Swap(dst)
					}
					_ = fc.em.ExtL(dst)
					return fc.storeFromDReg(v, dst)
				}
				// Provably unsigned 16-bit dividend (0..65535) with positive 16-bit divisor:
				// quotient and remainder both fit in 0..65535, so DIVU.W can never overflow.
				if fitsUnsigned16(v.Args[0]) && s >= 2 && s <= 65535 {
					dst, err := fc.dstDReg(v, D0)
					if err != nil {
						return err
					}
					if err := fc.loadToDReg(v.Args[0], dst); err != nil {
						return err
					}
					_ = fc.em.AndI(SizeL, 0x0000FFFF, Dn(dst))
					_ = fc.em.DivU(Imm(uint32(s)), dst)
					if v.Op == ir.OpMod {
						_ = fc.em.Clr(SizeW, Dn(dst))
						_ = fc.em.Swap(dst)
					} else {
						_ = fc.em.Swap(dst)
						_ = fc.em.Clr(SizeW, Dn(dst))
						_ = fc.em.Swap(dst)
					}
					return fc.storeFromDReg(v, dst)
				}
				// General 32-bit signed dividend by 16-bit constant divisor: try hardware DIVS.W
				// (~140 cyc fast path) and fall back to __rt_div32s/__rt_mod32s only on V=1 overflow
				// (hardware DIVS.W leaves dst unchanged on overflow).
				if s != 0 && s >= -32768 && s <= 32767 {
					dst, err := fc.dstDReg(v, D0)
					if err != nil {
						return err
					}
					if err := fc.loadToDReg(v.Args[0], dst); err != nil {
						return err
					}
					slowLbl := fc.em.NewLabel()
					doneLbl := fc.em.NewLabel()
					_ = fc.em.DivS(Imm(uint32(s)&0xFFFF), dst)
					_ = fc.em.BccS(CondVS, slowLbl)
					if v.Op == ir.OpMod {
						_ = fc.em.Swap(dst)
					}
					_ = fc.em.ExtL(dst)
					_ = fc.em.BraS(doneLbl)
					_ = fc.em.Bind(slowLbl)
					_ = fc.em.Move(SizeL, Imm(uint32(s)), PreDec(SP))
					fc.spDelta += 4
					_ = fc.em.Move(SizeL, Dn(dst), PreDec(SP))
					fc.spDelta += 4
					sym := rtSymDiv32s
					if v.Op == ir.OpMod {
						sym = rtSymMod32s
					}
					if err := fc.cg.emitJsrSymbol(sym); err != nil {
						return err
					}
					_ = fc.em.AddQ(SizeL, 8, An(SP))
					fc.spDelta -= 8
					if dst != D0 {
						_ = fc.em.Move(SizeL, Dn(D0), Dn(dst))
					}
					_ = fc.em.Bind(doneLbl)
					return fc.storeFromDReg(v, dst)
				}
			} else {
				u := uint32(v.Args[1].AuxInt)
				if u == 1 {
					dst, err := fc.dstDReg(v, D0)
					if err != nil {
						return err
					}
					if v.Op == ir.OpMod {
						_ = fc.em.MoveQ(0, dst)
					} else if err := fc.loadToDReg(v.Args[0], dst); err != nil {
						return err
					}
					return fc.storeFromDReg(v, dst)
				}
				if u > 1 && (u&(u-1)) == 0 {
					shift, _ := powerOfTwoShift(u)
					dst, err := fc.dstDReg(v, D0)
					if err != nil {
						return err
					}
					if err := fc.loadToDReg(v.Args[0], dst); err != nil {
						return err
					}
					if v.Op == ir.OpDiv {
						if err := fc.emitShiftImmLong(ir.OpShr, shift, dst); err != nil {
							return err
						}
					} else {
						_ = fc.em.AndI(SizeL, u-1, Dn(dst))
					}
					return fc.storeFromDReg(v, dst)
				}
				if fitsUnsigned16(v.Args[0]) && u >= 1 && u <= 0xFFFF {
					dst, err := fc.dstDReg(v, D0)
					if err != nil {
						return err
					}
					if err := fc.loadToDReg(v.Args[0], dst); err != nil {
						return err
					}
					_ = fc.em.AndI(SizeL, 0x0000FFFF, Dn(dst))
					_ = fc.em.DivU(Imm(u), dst)
					if v.Op == ir.OpMod {
						_ = fc.em.Clr(SizeW, Dn(dst))
						_ = fc.em.Swap(dst)
					} else {
						_ = fc.em.Swap(dst)
						_ = fc.em.Clr(SizeW, Dn(dst))
						_ = fc.em.Swap(dst)
					}
					return fc.storeFromDReg(v, dst)
				}
				// General 32-bit unsigned dividend by 16-bit constant divisor: try hardware DIVU.W
				// and fall back to __rt_div32u/__rt_mod32u only on V=1 overflow.
				if u >= 3 && u <= 0xFFFF {
					dst, err := fc.dstDReg(v, D0)
					if err != nil {
						return err
					}
					if err := fc.loadToDReg(v.Args[0], dst); err != nil {
						return err
					}
					slowLbl := fc.em.NewLabel()
					doneLbl := fc.em.NewLabel()
					_ = fc.em.DivU(Imm(u), dst)
					_ = fc.em.BccS(CondVS, slowLbl)
					if v.Op == ir.OpMod {
						_ = fc.em.Clr(SizeW, Dn(dst))
						_ = fc.em.Swap(dst)
					} else {
						_ = fc.em.Swap(dst)
						_ = fc.em.Clr(SizeW, Dn(dst))
						_ = fc.em.Swap(dst)
					}
					_ = fc.em.BraS(doneLbl)
					_ = fc.em.Bind(slowLbl)
					_ = fc.em.Move(SizeL, Imm(u), PreDec(SP))
					fc.spDelta += 4
					_ = fc.em.Move(SizeL, Dn(dst), PreDec(SP))
					fc.spDelta += 4
					sym := rtSymDiv32u
					if v.Op == ir.OpMod {
						sym = rtSymMod32u
					}
					if err := fc.cg.emitJsrSymbol(sym); err != nil {
						return err
					}
					_ = fc.em.AddQ(SizeL, 8, An(SP))
					fc.spDelta -= 8
					if dst != D0 {
						_ = fc.em.Move(SizeL, Dn(D0), Dn(dst))
					}
					_ = fc.em.Bind(doneLbl)
					return fc.storeFromDReg(v, dst)
				}
			}
		}
		sym := rtSymDiv32u
		switch {
		case v.Op == ir.OpDiv && signed:
			sym = rtSymDiv32s
		case v.Op == ir.OpMod && signed:
			sym = rtSymMod32s
		case v.Op == ir.OpMod && !signed:
			sym = rtSymMod32u
		}
		return fc.emitRuntimeBinCall(v, sym)
	}

	dst, err := fc.dstDReg(v, D0)
	if err != nil {
		return err
	}
	rhsReg := D1
	if dst == D1 {
		rhsReg = D0
	}
	// Preload divisor to rhsReg if it lives in dst.
	rhsPreloaded := false
	arg0Preloaded := false
	if v.Args[1].Op != ir.OpConstInt {
		if loc1, err1 := fc.locOf(v.Args[1]); err1 == nil && loc1.kind == locReg && loc1.reg == dst {
			if loc0, err0 := fc.locOf(v.Args[0]); err0 == nil && loc0.kind == locReg && loc0.reg == rhsReg {
				if err := fc.em.ExgDD(dst, rhsReg); err != nil {
					return err
				}
				rhsPreloaded = true
				arg0Preloaded = true
			} else {
				if err := fc.loadToDReg(v.Args[1], rhsReg); err != nil {
					return err
				}
				rhsPreloaded = true
			}
		}
	}

	if !arg0Preloaded {
		if err := fc.loadToDReg(v.Args[0], dst); err != nil {
			return err
		}
	}
	if sz == SizeB {
		widenByte(fc.em, dst, signed)
	}
	if signed {
		_ = fc.em.ExtL(dst)
	} else {
		_ = fc.em.AndI(SizeL, 0xFFFF, Dn(dst))
	}

	var divEA EA
	if v.Args[1].Op == ir.OpConstInt && sz == SizeW {
		divEA = Imm(uint32(v.Args[1].AuxInt) & 0xFFFF)
	} else {
		if !rhsPreloaded {
			if err := fc.loadToDReg(v.Args[1], rhsReg); err != nil {
				return err
			}
		}
		if sz == SizeB {
			widenByte(fc.em, rhsReg, signed)
		}
		divEA = Dn(rhsReg)
	}
	if signed {
		_ = fc.em.DivS(divEA, dst)
	} else {
		_ = fc.em.DivU(divEA, dst)
	}
	if v.Op == ir.OpMod {
		if signed {
			// On 68000, -32768 / -1 overflows DIVS.W (V set) leaving dst unchanged; true mod is 0.
			okMod := fc.em.NewLabel()
			_ = fc.em.BccS(CondVC, okMod)
			_ = fc.em.Clr(SizeL, Dn(dst))
			_ = fc.em.Bind(okMod)
		}
		_ = fc.em.Swap(dst)
	}
	return fc.storeFromDReg(v, dst)
}

func widenByte(em *Emitter, r DReg, signed bool) {
	if signed {
		_ = em.ExtW(r)
	} else {
		_ = em.AndI(SizeW, 0x00FF, Dn(r))
	}
}

func (fc *funcCompiler) emitRuntimeBinCall(v *ir.Value, sym string) error {
	// Push arg1 then arg0 (so 4(SP)=arg0, 8(SP)=arg1).
	if v.Args[1].Op == ir.OpConstInt {
		_ = fc.em.Move(SizeL, Imm(uint32(v.Args[1].AuxInt)), PreDec(SP))
	} else {
		if err := fc.loadToDReg(v.Args[1], D0); err != nil {
			return err
		}
		_ = fc.em.Move(SizeL, Dn(D0), PreDec(SP))
	}
	fc.spDelta += 4
	if v.Args[0].Op == ir.OpConstInt {
		_ = fc.em.Move(SizeL, Imm(uint32(v.Args[0].AuxInt)), PreDec(SP))
	} else {
		if err := fc.loadToDReg(v.Args[0], D0); err != nil {
			return err
		}
		_ = fc.em.Move(SizeL, Dn(D0), PreDec(SP))
	}
	fc.spDelta += 4
	if err := fc.cg.emitJsrSymbol(sym); err != nil {
		return err
	}
	_ = fc.em.AddQ(SizeL, 8, An(SP))
	fc.spDelta -= 8
	return fc.storeFromDReg(v, D0)
}

func (fc *funcCompiler) emitShiftSaturate(op ir.OpKind, sz Size, dst DReg) {
	if op == ir.OpSar {
		_ = fc.em.Tst(sz, Dn(dst))
		_ = fc.em.Scc(CondMI, Dn(dst))
		if sz == SizeW || sz == SizeL {
			_ = fc.em.ExtW(dst)
		}
		if sz == SizeL {
			_ = fc.em.ExtL(dst)
		}
		return
	}
	_ = fc.em.Clr(sz, Dn(dst))
}

func (fc *funcCompiler) emitShiftImmLong(op ir.OpKind, cnt uint8, dst DReg) error {
	if cnt == 0 {
		return nil
	}
	if cnt >= 32 {
		fc.emitShiftSaturate(op, SizeL, dst)
		return nil
	}
	if cnt <= 8 {
		return fc.emitShiftImmOp(op, SizeL, cnt, dst)
	}
	if cnt == 16 {
		switch op {
		case ir.OpShl:
			_ = fc.em.Swap(dst)
			return fc.em.Clr(SizeW, Dn(dst))
		case ir.OpShr:
			_ = fc.em.Clr(SizeW, Dn(dst))
			return fc.em.Swap(dst)
		case ir.OpSar:
			_ = fc.em.Swap(dst)
			return fc.em.ExtL(dst)
		}
	}
	if cnt < 16 {
		_ = fc.emitShiftImmOp(op, SizeL, 8, dst)
		return fc.emitShiftImmOp(op, SizeL, cnt-8, dst)
	}
	if cnt > 16 && cnt <= 24 {
		switch op {
		case ir.OpShl:
			_ = fc.em.Swap(dst)
			_ = fc.em.Clr(SizeW, Dn(dst))
			return fc.em.LslImm(SizeL, cnt-16, dst)
		case ir.OpShr:
			_ = fc.em.Clr(SizeW, Dn(dst))
			_ = fc.em.Swap(dst)
			return fc.em.LsrImm(SizeL, cnt-16, dst)
		case ir.OpSar:
			_ = fc.em.Swap(dst)
			_ = fc.em.ExtL(dst)
			return fc.em.AsrImm(SizeL, cnt-16, dst)
		}
	}
	cntReg := D1
	if dst == D1 {
		cntReg = D0
	}
	_ = fc.em.MoveQ(int8(cnt), cntReg)
	switch op {
	case ir.OpShl:
		return fc.em.LslReg(SizeL, cntReg, dst)
	case ir.OpShr:
		return fc.em.LsrReg(SizeL, cntReg, dst)
	default:
		return fc.em.AsrReg(SizeL, cntReg, dst)
	}
}

func (fc *funcCompiler) emitShift(v *ir.Value) error {
	sz, err := scalarSize(v.Type)
	if err != nil {
		return err
	}
	dst, err := fc.dstDReg(v, D0)
	if err != nil {
		return err
	}
	bitWidth := int64(sz) * 8

	if v.Args[1].Op == ir.OpConstInt {
		cnt := v.Args[1].AuxInt
		if cnt < 0 {
			return fmt.Errorf("negative shift count %d", cnt)
		}
		if cnt >= bitWidth {
			if v.Op == ir.OpSar {
				if err := fc.loadToDReg(v.Args[0], dst); err != nil {
					return err
				}
				fc.emitShiftSaturate(v.Op, sz, dst)
			} else {
				_ = fc.em.Clr(sz, Dn(dst))
			}
			return fc.storeFromDReg(v, dst)
		}
		if err := fc.loadToDReg(v.Args[0], dst); err != nil {
			return err
		}
		if cnt == 0 {
			return fc.storeFromDReg(v, dst)
		}
		if sz == SizeL {
			if err := fc.emitShiftImmLong(v.Op, uint8(cnt), dst); err != nil {
				return err
			}
			return fc.storeFromDReg(v, dst)
		}
		if cnt <= 8 {
			if err := fc.emitShiftImmOp(v.Op, sz, uint8(cnt), dst); err != nil {
				return err
			}
			return fc.storeFromDReg(v, dst)
		}
		// sz == SizeW and 9 <= cnt <= 15.
		_ = fc.emitShiftImmOp(v.Op, sz, 8, dst)
		_ = fc.emitShiftImmOp(v.Op, sz, uint8(cnt-8), dst)
		return fc.storeFromDReg(v, dst)
	}

	cntSz, err := scalarSize(v.Args[1].Type)
	if err != nil {
		return err
	}
	cntReg := D1
	if dst == D1 {
		cntReg = D0
	}
	rhsPreloaded := false
	arg0Preloaded := false
	cntReg, _, rhsPreloaded, arg0Preloaded, err = fc.prepareBinOpOperands(v.Args[0], v.Args[1], dst, cntReg)
	if err != nil {
		return err
	}
	if !arg0Preloaded {
		if err := fc.loadToDReg(v.Args[0], dst); err != nil {
			return err
		}
	}
	if !rhsPreloaded {
		if err := fc.loadToDReg(v.Args[1], cntReg); err != nil {
			return err
		}
	}
	if fc.shiftCountBounded(v.Args[1], bitWidth, 0) {
		switch v.Op {
		case ir.OpShl:
			_ = fc.em.LslReg(sz, cntReg, dst)
		case ir.OpShr:
			_ = fc.em.LsrReg(sz, cntReg, dst)
		case ir.OpSar:
			_ = fc.em.AsrReg(sz, cntReg, dst)
		}
		return fc.storeFromDReg(v, dst)
	}
	// M68k register shifts mask the count modulo 64; saturate counts >= bitWidth to match Go semantics.
	if dst != cntReg {
		// Execute shift first (ASR preserves sign bit; LSL/LSR will be cleared on rare cnt >= bitWidth),
		// eliminating BraS and saving 2 bytes + 10 cycles on every hot shift.
		doneLbl := fc.em.NewLabel()
		switch v.Op {
		case ir.OpShl:
			_ = fc.em.LslReg(sz, cntReg, dst)
		case ir.OpShr:
			_ = fc.em.LsrReg(sz, cntReg, dst)
		case ir.OpSar:
			_ = fc.em.AsrReg(sz, cntReg, dst)
		}
		_ = fc.em.CmpI(cntSz, uint32(bitWidth), Dn(cntReg))
		_ = fc.em.BccS(CondLO, doneLbl)
		if v.Op == ir.OpSar {
			_ = fc.em.MoveQ(int8(bitWidth-1), cntReg)
			_ = fc.em.AsrReg(sz, cntReg, dst)
		} else {
			_ = fc.em.Clr(sz, Dn(dst))
		}
		_ = fc.em.Bind(doneLbl)
		return fc.storeFromDReg(v, dst)
	}
	satLbl := fc.em.NewLabel()
	doneLbl := fc.em.NewLabel()
	_ = fc.em.CmpI(cntSz, uint32(bitWidth), Dn(cntReg))
	_ = fc.em.BccS(CondHS, satLbl)
	switch v.Op {
	case ir.OpShl:
		_ = fc.em.LslReg(sz, cntReg, dst)
	case ir.OpShr:
		_ = fc.em.LsrReg(sz, cntReg, dst)
	case ir.OpSar:
		_ = fc.em.AsrReg(sz, cntReg, dst)
	}
	_ = fc.em.BraS(doneLbl)
	_ = fc.em.Bind(satLbl)
	fc.emitShiftSaturate(v.Op, sz, dst)
	_ = fc.em.Bind(doneLbl)
	return fc.storeFromDReg(v, dst)
}

// isUnsignedIRType reports whether t is an unsigned integer IR type.
func isUnsignedIRType(t *ir.Type) bool {
	return t != nil && (t.Kind == ir.TypeU8 || t.Kind == ir.TypeU16 || t.Kind == ir.TypeU32)
}

// shiftCountBounded reports whether shift count v is statically provable to lie in [0, bitWidth-1].
func (fc *funcCompiler) shiftCountBounded(v *ir.Value, bitWidth int64, depth int) bool {
	if v == nil || depth >= 6 {
		return false
	}
	switch v.Op {
	case ir.OpCopy:
		return len(v.Args) == 1 && fc.shiftCountBounded(v.Args[0], bitWidth, depth+1)
	case ir.OpConvert:
		return len(v.Args) == 1 && fc.shiftCountBounded(v.Args[0], bitWidth, depth+1)
	case ir.OpConstInt:
		return v.AuxInt >= 0 && v.AuxInt < bitWidth
	case ir.OpAnd:
		for _, a := range v.Args {
			if a != nil && a.Op == ir.OpConstInt && a.AuxInt >= 0 && a.AuxInt < bitWidth {
				return true
			}
		}
		return false
	case ir.OpShr:
		if len(v.Args) == 2 && v.Args[1] != nil && v.Args[1].Op == ir.OpConstInt &&
			v.Args[0] != nil && isUnsignedIRType(v.Args[0].Type) {
			srcBits := int64(v.Args[0].Type.Size) * 8
			if srcBits > 0 && v.Args[1].AuxInt >= 0 && v.Args[1].AuxInt < srcBits {
				maxVal := int64((uint64(1)<<uint(srcBits-v.Args[1].AuxInt)) - 1)
				if maxVal < bitWidth {
					return true
				}
			}
		}
		return false
	case ir.OpInvalid:
		if fc == nil || fc.fn == nil || v.Block == nil {
			return false
		}
		ownerBlk := v.Block
		paramIdx := -1
		for idx, p := range ownerBlk.Params {
			if p == v {
				paramIdx = idx
				break
			}
		}
		if paramIdx < 0 {
			return false
		}
		sawPred := false
		for _, b := range fc.fn.Blocks {
			if b.Term.Kind == ir.TermJump && b.Term.Target == ownerBlk {
				if paramIdx >= len(b.Term.Args) {
					return false
				}
				sawPred = true
				arg := b.Term.Args[paramIdx]
				if arg == v {
					continue
				}
				if !fc.shiftCountBounded(arg, bitWidth, depth+1) {
					return false
				}
			}
		}
		return sawPred
	default:
		return false
	}
}

func (fc *funcCompiler) emitShiftImmOp(op ir.OpKind, sz Size, cnt uint8, dst DReg) error {
	switch op {
	case ir.OpShl:
		return fc.em.LslImm(sz, cnt, dst)
	case ir.OpShr:
		return fc.em.LsrImm(sz, cnt, dst)
	case ir.OpSar:
		return fc.em.AsrImm(sz, cnt, dst)
	default:
		return fmt.Errorf("invalid shift op %s", op)
	}
}

func flipIRCond(c ir.CondKind) ir.CondKind {
	switch c {
	case ir.CondLT:
		return ir.CondGT
	case ir.CondLE:
		return ir.CondGE
	case ir.CondGT:
		return ir.CondLT
	case ir.CondGE:
		return ir.CondLE
	case ir.CondULT:
		return ir.CondUGT
	case ir.CondULE:
		return ir.CondUGE
	case ir.CondUGT:
		return ir.CondULT
	case ir.CondUGE:
		return ir.CondULE
	default:
		return c
	}
}

func invertCond(c Cond) Cond {
	switch c {
	case CondEQ:
		return CondNE
	case CondNE:
		return CondEQ
	case CondLT:
		return CondGE
	case CondGE:
		return CondLT
	case CondLE:
		return CondGT
	case CondGT:
		return CondLE
	case CondCS:
		return CondCC
	case CondCC:
		return CondCS
	case CondLS:
		return CondHI
	case CondHI:
		return CondLS
	default:
		return c
	}
}

// emitCmpSetFlags emits CMP/TST/CMPA setting CCR for arg0 <auxCond> arg1 and returns the 68000 Cond.
func (fc *funcCompiler) emitCmpSetFlags(cmp *ir.Value) (Cond, error) {
	sz, err := scalarSize(cmp.Args[0].Type)
	if err != nil {
		return 0, err
	}
	arg0, arg1, auxCond := cmp.Args[0], cmp.Args[1], cmp.AuxCond
	if arg0.Op == ir.OpConstInt && arg1.Op != ir.OpConstInt {
		arg0, arg1 = arg1, arg0
		auxCond = flipIRCond(auxCond)
	}
	cond, err := mapCond(auxCond)
	if err != nil {
		return 0, err
	}

	loc0, err := fc.locOf(arg0)
	if err != nil {
		return 0, err
	}

	// Fast path: arg0 in A2..A5 (CMPA.L srcEA, A_lhs).
	if loc0.kind == locAReg && sz == SizeL {
		var srcEA EA
		if arg1.Op == ir.OpConstInt {
			srcEA = Imm(uint32(arg1.AuxInt))
		} else {
			loc1, err := fc.locOf(arg1)
			if err != nil {
				return 0, err
			}
			if loc1.kind == locReg || loc1.kind == locAReg {
				srcEA, _ = fc.eaOf(loc1)
			} else {
				if err := fc.loadToDReg(arg1, D1); err != nil {
					return 0, err
				}
				srcEA = Dn(D1)
			}
		}
		return cond, fc.em.CmpA(SizeL, srcEA, loc0.areg)
	}

	var lhsReg DReg
	lhsIsScratch := false
	if loc0.kind == locReg {
		lhsReg = loc0.reg
	} else {
		lhsReg = D0
		lhsIsScratch = true
	}

	if arg1.Op == ir.OpConstInt {
		imm := maskImmForSize(uint32(arg1.AuxInt), sz)
		if lhsIsScratch {
			if err := fc.loadToDReg(arg0, lhsReg); err != nil {
				return 0, err
			}
		}
		if imm == 0 {
			return cond, fc.em.Tst(sz, Dn(lhsReg))
		}
		return cond, fc.em.Cmp(sz, Imm(imm), lhsReg)
	}

	loc1, err := fc.locOf(arg1)
	if err != nil {
		return 0, err
	}
	var srcEA EA
	if loc1.kind == locReg {
		if lhsIsScratch {
			if loc1.reg == lhsReg {
				lhsReg = D1
			}
			if err := fc.loadToDReg(arg0, lhsReg); err != nil {
				return 0, err
			}
		}
		srcEA = Dn(loc1.reg)
	} else {
		rhsReg := D1
		if lhsReg == D1 {
			rhsReg = D0
		}
		if err := fc.loadToDReg(arg1, rhsReg); err != nil {
			return 0, err
		}
		if lhsIsScratch {
			if err := fc.loadToDReg(arg0, lhsReg); err != nil {
				return 0, err
			}
		}
		srcEA = Dn(rhsReg)
	}
	return cond, fc.em.Cmp(sz, srcEA, lhsReg)
}

func (fc *funcCompiler) emitCmp(v *ir.Value) error {
	dst, err := fc.dstDReg(v, D0)
	if err != nil {
		return err
	}
	cond, err := fc.emitCmpSetFlags(v)
	if err != nil {
		return err
	}
	_ = fc.em.Scc(cond, Dn(dst))
	_ = fc.em.Neg(SizeB, Dn(dst))
	return fc.storeFromDReg(v, dst)
}

func mapCond(c ir.CondKind) (Cond, error) {
	switch c {
	case ir.CondEQ:
		return CondEQ, nil
	case ir.CondNE:
		return CondNE, nil
	case ir.CondLT:
		return CondLT, nil
	case ir.CondLE:
		return CondLE, nil
	case ir.CondGT:
		return CondGT, nil
	case ir.CondGE:
		return CondGE, nil
	case ir.CondULT:
		return CondCS, nil
	case ir.CondULE:
		return CondLS, nil
	case ir.CondUGT:
		return CondHI, nil
	case ir.CondUGE:
		return CondCC, nil
	default:
		return 0, fmt.Errorf("m68k: unsupported CondKind %d", c)
	}
}

func (fc *funcCompiler) emitConvert(v *ir.Value) error {
	srcT := v.Args[0].Type
	dstT := v.Type
	srcSz, err := scalarSize(srcT)
	if err != nil {
		return err
	}
	dstSz, err := scalarSize(dstT)
	if err != nil {
		return err
	}
	loc, err := fc.locOf(v)
	if err != nil {
		return err
	}
	if loc.kind == locAReg && srcSz == SizeL && dstSz == SizeL {
		return fc.loadToAReg(v.Args[0], loc.areg)
	}
	dst, err := fc.dstDReg(v, D0)
	if err != nil {
		return err
	}
	if err := fc.loadToDReg(v.Args[0], dst); err != nil {
		return err
	}
	if dstSz > srcSz {
		switch {
		case srcSz == SizeB && dstSz == SizeW:
			widenByte(fc.em, dst, srcT.IsSigned())
		case srcSz == SizeB && dstSz == SizeL:
			if srcT.IsSigned() {
				_ = fc.em.ExtW(dst)
				_ = fc.em.ExtL(dst)
			} else {
				_ = fc.em.AndI(SizeL, 0x000000FF, Dn(dst))
			}
		case srcSz == SizeW && dstSz == SizeL:
			if srcT.IsSigned() {
				_ = fc.em.ExtL(dst)
			} else {
				_ = fc.em.AndI(SizeL, 0x0000FFFF, Dn(dst))
			}
		}
	}
	return fc.storeFromDReg(v, dst)
}

func (fc *funcCompiler) extendLoadedTo32(v *ir.Value, dst DReg) error {
	sz, err := scalarSize(v.Type)
	if err != nil {
		return err
	}
	switch sz {
	case SizeB:
		if v.Type.IsSigned() {
			_ = fc.em.ExtW(dst)
			_ = fc.em.ExtL(dst)
		} else {
			_ = fc.em.AndI(SizeL, 0x000000FF, Dn(dst))
		}
	case SizeW:
		if v.Type.IsSigned() {
			_ = fc.em.ExtL(dst)
		} else {
			_ = fc.em.AndI(SizeL, 0x0000FFFF, Dn(dst))
		}
	}
	return nil
}

func (fc *funcCompiler) loadExtendedTo32(v *ir.Value, dst DReg) error {
	if err := fc.loadToDReg(v, dst); err != nil {
		return err
	}
	return fc.extendLoadedTo32(v, dst)
}

// indexPtrClobbers reports whether emitIndexPtr avoids calling __rt_mul32 and
// whether it uses D0 as a scratch register for shift-add / 2x MULU.W scaling.
func (fc *funcCompiler) indexPtrInlineInfo(v *ir.Value) (inlined, usesD0 bool) {
	stride := uint32(v.AuxInt)
	if stride <= 1 {
		return true, false
	}
	if shift, ok := powerOfTwoShift(stride); ok {
		return true, shift > 24
	}
	if fitsUnsigned16(v.Args[1]) && stride <= 65535 {
		return true, false
	}
	if _, _, ok := nafMulPlan(stride, SizeL, 2); ok {
		return true, true
	}
	if fitsSigned16(v.Args[1]) && stride <= 32767 {
		return true, false
	}
	if _, _, ok := nafMulPlan(stride, SizeL, 4); ok {
		return true, true
	}
	if stride <= 65535 {
		return true, true
	}
	return false, true
}

func (fc *funcCompiler) emitIndexPtr(v *ir.Value) error {
	stride := uint32(v.AuxInt)
	if stride == 0 {
		loc, err := fc.locOf(v)
		if err != nil {
			return err
		}
		if loc.kind == locAReg {
			return fc.loadToAReg(v.Args[0], loc.areg)
		}
		if err := fc.loadToAReg(v.Args[0], A0); err != nil {
			return err
		}
		return fc.storeFromAReg(v, A0)
	}

	loc, err := fc.locOf(v)
	if err != nil {
		return err
	}
	dstA := A0
	if loc.kind == locAReg {
		dstA = loc.areg
	}
	basePreloaded := false
	if loc0, err0 := fc.locOf(v.Args[0]); err0 == nil && loc0.kind == locReg {
		// Load base pointer out of data reg before D1 is clobbered by index extension.
		if err := fc.loadToAReg(v.Args[0], dstA); err != nil {
			return err
		}
		basePreloaded = true
	}

	if err := fc.loadExtendedTo32(v.Args[1], D1); err != nil {
		return err
	}
	if stride > 1 {
		if shift, ok := powerOfTwoShift(stride); ok {
			if err := fc.emitShiftImmLong(ir.OpShl, shift, D1); err != nil {
				return err
			}
		} else if fitsUnsigned16(v.Args[1]) && stride <= 65535 {
			// codegen_regalloc.go preserves D0 across this path, so only touch D1.
			_ = fc.em.MulU(Imm(stride), D1)
		} else if tz, terms, ok := nafMulPlan(stride, SizeL, 2); ok {
			// Non-u16 path: codegen_regalloc.go reserves callerSavedMask (including D0).
			fc.emitNAFMul(SizeL, tz, terms, D1, D0)
		} else if fitsSigned16(v.Args[1]) && stride <= 32767 {
			_ = fc.em.MulS(Imm(stride), D1)
		} else if tz, terms, ok := nafMulPlan(stride, SizeL, 4); ok {
			fc.emitNAFMul(SizeL, tz, terms, D1, D0)
		} else if stride <= 65535 {
			fc.emitMul32ByU16Const(stride, D1, D0)
		} else {
			// General 32-bit stride (> 65535 with > 4 NAF terms) via __rt_mul32.
			_ = fc.em.Move(SizeL, Imm(stride), PreDec(SP))
			fc.spDelta += 4
			_ = fc.em.Move(SizeL, Dn(D1), PreDec(SP))
			fc.spDelta += 4
			if err := fc.cg.emitJsrSymbol(rtSymMul32); err != nil {
				return err
			}
			_ = fc.em.AddQ(SizeL, 8, An(SP))
			fc.spDelta -= 8
			_ = fc.em.Move(SizeL, Dn(D0), Dn(D1))
		}
	}
	if !basePreloaded {
		if err := fc.loadToAReg(v.Args[0], dstA); err != nil {
			return err
		}
	}
	_ = fc.em.AddA(SizeL, Dn(D1), dstA)
	if loc.kind == locAReg {
		return nil
	}
	return fc.storeFromAReg(v, dstA)
}

func powerOfTwoShift(n uint32) (uint8, bool) {
	if n == 0 || (n&(n-1)) != 0 {
		return 0, false
	}
	var s uint8
	for n > 1 {
		n >>= 1
		s++
	}
	return s, true
}

func isProvablyEvenPtr(v *ir.Value, depth int) bool {
	if v == nil || depth > 8 {
		return false
	}
	if v.Op == ir.OpAddrLocal || v.Op == ir.OpParamAddr || v.Op == ir.OpAddrGlobal {
		return true
	}
	if v.Op == ir.OpFieldPtr {
		return v.AuxInt%2 == 0 && isProvablyEvenPtr(v.Args[0], depth+1)
	}
	if v.Op == ir.OpPtrAdd && v.Args[1].Op == ir.OpConstInt {
		return v.Args[1].AuxInt%2 == 0 && isProvablyEvenPtr(v.Args[0], depth+1)
	}
	if v.Op == ir.OpIndexPtr && v.AuxInt%2 == 0 {
		return isProvablyEvenPtr(v.Args[0], depth+1)
	}
	if v.Type != nil && v.Type.Kind == ir.TypePtr && v.Type.Elem != nil && v.Type.Elem.Align >= 2 {
		return true
	}
	return false
}

func (fc *funcCompiler) emitMemCopy(dstPtr, srcPtr *ir.Value, size uint32) error {
	if size == 0 {
		return nil
	}
	if size <= 32 && size%2 == 0 && isProvablyEvenPtr(dstPtr, 0) && isProvablyEvenPtr(srcPtr, 0) {
		if err := fc.emitParallelRegLoads([]regLoadReq{
			{dstKind: abiAReg, dstA: A1, sz: SizeL, val: dstPtr},
			{dstKind: abiAReg, dstA: A0, sz: SizeL, val: srcPtr},
		}); err != nil {
			return err
		}
		rem := size
		for rem >= 4 {
			_ = fc.em.Move(SizeL, PostInc(A0), PostInc(A1))
			rem -= 4
		}
		for rem >= 2 {
			_ = fc.em.Move(SizeW, PostInc(A0), PostInc(A1))
			rem -= 2
		}
		return nil
	}
	// Delegate to __rt_memcpy(dst, src, size).
	_ = fc.em.Move(SizeL, Imm(size), PreDec(SP))
	fc.spDelta += 4
	if err := fc.loadToDReg(srcPtr, D0); err != nil {
		return err
	}
	_ = fc.em.Move(SizeL, Dn(D0), PreDec(SP))
	fc.spDelta += 4
	if err := fc.loadToDReg(dstPtr, D0); err != nil {
		return err
	}
	_ = fc.em.Move(SizeL, Dn(D0), PreDec(SP))
	fc.spDelta += 4
	if err := fc.cg.emitJsrSymbol(rtSymMemcpy); err != nil {
		return err
	}
	if err := fc.em.AddA(SizeL, Imm(12), SP); err != nil {
		return err
	}
	fc.spDelta -= 12
	return nil
}

func (fc *funcCompiler) emitMemcpyCall(dstPtr, srcPtr, lenVal *ir.Value) error {
	if err := fc.loadExtendedTo32(lenVal, D0); err != nil {
		return err
	}
	_ = fc.em.Move(SizeL, Dn(D0), PreDec(SP))
	fc.spDelta += 4
	if err := fc.loadToDReg(srcPtr, D0); err != nil {
		return err
	}
	_ = fc.em.Move(SizeL, Dn(D0), PreDec(SP))
	fc.spDelta += 4
	if err := fc.loadToDReg(dstPtr, D0); err != nil {
		return err
	}
	_ = fc.em.Move(SizeL, Dn(D0), PreDec(SP))
	fc.spDelta += 4
	if err := fc.cg.emitJsrSymbol(rtSymMemcpy); err != nil {
		return err
	}
	if err := fc.em.AddA(SizeL, Imm(12), SP); err != nil {
		return err
	}
	fc.spDelta -= 12
	return nil
}

func (fc *funcCompiler) emitMemZero(dstPtr *ir.Value, size uint32) error {
	if size == 0 {
		return nil
	}
	if size <= 32 && size%2 == 0 && isProvablyEvenPtr(dstPtr, 0) {
		if err := fc.loadToAReg(dstPtr, A0); err != nil {
			return err
		}
		rem := size
		for rem >= 4 {
			_ = fc.em.Clr(SizeL, PostInc(A0))
			rem -= 4
		}
		for rem >= 2 {
			_ = fc.em.Clr(SizeW, PostInc(A0))
			rem -= 2
		}
		return nil
	}
	_ = fc.em.Move(SizeL, Imm(size), PreDec(SP))
	fc.spDelta += 4
	_ = fc.em.Clr(SizeL, PreDec(SP))
	fc.spDelta += 4
	if err := fc.loadToDReg(dstPtr, D0); err != nil {
		return err
	}
	_ = fc.em.Move(SizeL, Dn(D0), PreDec(SP))
	fc.spDelta += 4
	if err := fc.cg.emitJsrSymbol(rtSymMemset); err != nil {
		return err
	}
	if err := fc.em.AddA(SizeL, Imm(12), SP); err != nil {
		return err
	}
	fc.spDelta -= 12
	return nil
}

func (fc *funcCompiler) callParamTypes(v *ir.Value) ([]*ir.Type, int, []*ir.Value, error) {
	if v.Op == ir.OpCallIndirect {
		if len(v.Args) == 0 || v.Args[0].Type == nil || v.Args[0].Type.Kind != ir.TypeFunc {
			return nil, 0, nil, fmt.Errorf("OpCallIndirect missing FuncType arg")
		}
		ft := v.Args[0].Type
		if len(ft.Params) != len(v.Args)-1 {
			return nil, 0, nil, fmt.Errorf("OpCallIndirect arg count %d != param count %d", len(v.Args)-1, len(ft.Params))
		}
		return ft.Params, len(ft.Results), v.Args[1:], nil
	}
	callee, ok := fc.cg.funcs[v.AuxSymbol]
	if !ok {
		return nil, 0, nil, fmt.Errorf("call to unknown function %q", v.AuxSymbol)
	}
	if len(callee.Params) != len(v.Args) {
		return nil, 0, nil, fmt.Errorf("call %q arg count %d != param count %d", v.AuxSymbol, len(v.Args), len(callee.Params))
	}
	types := make([]*ir.Type, len(callee.Params))
	for i, p := range callee.Params {
		types[i] = p.Type
	}
	return types, len(callee.Results), v.Args, nil
}

func (fc *funcCompiler) emitCall(v *ir.Value) error {
	paramTypes, numResults, callArgs, err := fc.callParamTypes(v)
	if err != nil {
		return err
	}

	abi := computeCallABI(paramTypes, numResults)

	if abi.stackBytes > 0 {
		if err := adjustSP(fc.em, -int32(abi.stackBytes)); err != nil {
			return err
		}
		fc.spDelta += int32(abi.stackBytes)

		for i, pt := range paramTypes {
			ap := abi.params[i]
			if ap.kind != abiStack {
				continue
			}
			arg := callArgs[i]
			slotEA := Disp(ap.stackOff, SP)
			if ap.stackOff == 0 {
				slotEA = Ind(SP)
			}
			if pt.IsAggregate() {
				copySz := ir.EvenSize(pt.Size)
				if copySz == 0 {
					continue
				}
				if err := fc.loadToAReg(arg, A0); err != nil {
					return err
				}
				_ = fc.em.Lea(slotEA, A1)
				if isProvablyEvenPtr(arg, 0) && copySz <= 32 {
					rem := copySz
					for rem >= 4 {
						_ = fc.em.Move(SizeL, PostInc(A0), PostInc(A1))
						rem -= 4
					}
					for rem >= 2 {
						_ = fc.em.Move(SizeW, PostInc(A0), PostInc(A1))
						rem -= 2
					}
				} else {
					_ = fc.em.Move(SizeL, Imm(pt.Size), PreDec(SP))
					fc.spDelta += 4
					_ = fc.em.Move(SizeL, An(A0), PreDec(SP))
					fc.spDelta += 4
					_ = fc.em.Move(SizeL, An(A1), PreDec(SP))
					fc.spDelta += 4
					if err := fc.cg.emitJsrSymbol(rtSymMemcpy); err != nil {
						return err
					}
					_ = fc.em.AddA(SizeL, Imm(12), SP)
					fc.spDelta -= 12
				}
				continue
			}

			sz := ap.size
			if arg.Op == ir.OpConstInt {
				imm := maskImmForSize(uint32(arg.AuxInt), sz)
				if imm == 0 {
					_ = fc.em.Clr(sz, slotEA)
				} else {
					_ = fc.em.Move(sz, Imm(imm), slotEA)
				}
			} else {
				argLoc, err := fc.locOf(arg)
				if err == nil && argLoc.kind == locReg {
					_ = fc.em.Move(sz, Dn(argLoc.reg), slotEA)
				} else if err == nil && argLoc.kind == locAReg && sz == SizeL {
					_ = fc.em.Move(SizeL, An(argLoc.areg), slotEA)
				} else {
					if err := fc.loadToDReg(arg, D0); err != nil {
						return err
					}
					_ = fc.em.Move(sz, Dn(D0), slotEA)
				}
			}
		}
	}

	var reqs []regLoadReq
	for i := range paramTypes {
		ap := abi.params[i]
		switch ap.kind {
		case abiDReg:
			reqs = append(reqs, regLoadReq{
				dstKind: abiDReg,
				dstD:    ap.dreg,
				sz:      ap.size,
				val:     callArgs[i],
			})
		case abiAReg:
			reqs = append(reqs, regLoadReq{
				dstKind: abiAReg,
				dstA:    ap.areg,
				sz:      SizeL,
				val:     callArgs[i],
			})
		}
	}

	if numResults >= 2 {
		loc, err := fc.locOf(v)
		if err != nil {
			return err
		}
		if loc.kind != locTupleBuf {
			return fmt.Errorf("expected tuple buffer for multi-return call")
		}
		reqs = append(reqs, regLoadReq{
			dstKind:   abiAReg,
			dstA:      A0,
			sz:        SizeL,
			tupleAddr: true,
			tupleOff:  loc.slotOff,
		})
	}

	if v.Op == ir.OpCallIndirect {
		reqs = append(reqs, regLoadReq{
			dstKind: abiAReg,
			dstA:    A1,
			sz:      SizeL,
			val:     v.Args[0],
		})
	}

	if err := fc.emitParallelRegLoads(reqs); err != nil {
		return err
	}

	if v.Op == ir.OpCallIndirect {
		_ = fc.em.Jsr(Ind(A1))
	} else {
		if err := fc.cg.emitJsrSymbol(v.AuxSymbol); err != nil {
			return err
		}
	}

	if abi.stackBytes > 0 {
		if err := adjustSP(fc.em, int32(abi.stackBytes)); err != nil {
			return err
		}
		fc.spDelta -= int32(abi.stackBytes)
	}

	if numResults == 1 {
		return fc.storeFromDReg(v, D0)
	}
	return nil
}

func adjustSP(em *Emitter, delta int32) error {
	if delta == 0 {
		return nil
	}
	if delta > 0 && delta <= 8 {
		return em.AddQ(SizeL, uint8(delta), An(SP))
	}
	if delta < 0 && -delta <= 8 {
		return em.SubQ(SizeL, uint8(-delta), An(SP))
	}
	if delta >= -32768 && delta <= 32767 {
		return em.Lea(Disp(int16(delta), SP), SP)
	}
	if delta > 0 {
		return em.AddA(SizeL, Imm(uint32(delta)), SP)
	}
	return em.SubA(SizeL, Imm(uint32(-delta)), SP)
}

func (fc *funcCompiler) emitTerm(b *ir.BasicBlock, nextBlk *ir.BasicBlock) error {
	if dc, ok := fc.dbraCond[b.ID]; ok {
		if dc.isUpward {
			if dc.initCount <= 127 {
				_ = fc.em.MoveQ(int8(dc.initCount), dc.pReg)
			} else {
				_ = fc.em.Move(SizeW, Imm(uint32(dc.initCount)), Dn(dc.pReg))
			}
			if nextBlk == nil || dc.bodyBlk.ID != nextBlk.ID {
				return fc.cg.emitBra(fc.blockLabels[dc.bodyBlk.ID])
			}
			return nil
		}
		_ = fc.em.Tst(dc.sz, Dn(dc.pReg))
		_ = fc.cg.emitBcc(CondMI, fc.blockLabels[dc.exitBlk.ID])
		if nextBlk == nil || dc.bodyBlk.ID != nextBlk.ID {
			return fc.cg.emitBra(fc.blockLabels[dc.bodyBlk.ID])
		}
		return nil
	}
	if dl, ok := fc.dbraLatch[b.ID]; ok {
		if err := fc.emitJumpArgsExcept(dl.condBlk, b.Term.Args, dl.pIdx); err != nil {
			return err
		}
		_ = fc.em.DBcc(CondRA, dl.pReg, fc.blockLabels[dl.bodyBlk.ID])
		if nextBlk == nil || dl.exitBlk.ID != nextBlk.ID {
			return fc.cg.emitBra(fc.blockLabels[dl.exitBlk.ID])
		}
		return nil
	}

	t := b.Term
	switch t.Kind {
	case ir.TermJump:
		if dc, ok := fc.dbraCond[t.Target.ID]; ok && dc.isUpward {
			if err := fc.emitJumpArgsExcept(t.Target, t.Args, dc.pIdx); err != nil {
				return err
			}
		} else {
			if err := fc.emitJumpArgs(t.Target, t.Args); err != nil {
				return err
			}
		}
		if nextBlk == nil || t.Target.ID != nextBlk.ID {
			return fc.cg.emitBra(fc.blockLabels[t.Target.ID])
		}
		return nil

	case ir.TermIf:
		if len(t.ThenArgs) > 0 || len(t.ElseArgs) > 0 {
			return fmt.Errorf("m68k: TermIf target block args are not supported directly")
		}
		if t.Cond != nil && fc.fusedCmp[t.Cond.ID] {
			cond, err := fc.emitCmpSetFlags(t.Cond)
			if err != nil {
				return err
			}
			switch {
			case nextBlk != nil && t.Then.ID == nextBlk.ID:
				return fc.cg.emitBcc(invertCond(cond), fc.blockLabels[t.Else.ID])
			case nextBlk != nil && t.Else.ID == nextBlk.ID:
				return fc.cg.emitBcc(cond, fc.blockLabels[t.Then.ID])
			default:
				_ = fc.cg.emitBcc(cond, fc.blockLabels[t.Then.ID])
				return fc.cg.emitBra(fc.blockLabels[t.Else.ID])
			}
		}

		loc, err := fc.locOf(t.Cond)
		if err != nil {
			return err
		}
		if loc.kind == locReg {
			_ = fc.em.Tst(SizeB, Dn(loc.reg))
		} else {
			if err := fc.loadToDReg(t.Cond, D0); err != nil {
				return err
			}
			_ = fc.em.Tst(SizeB, Dn(D0))
		}
		switch {
		case nextBlk != nil && t.Then.ID == nextBlk.ID:
			return fc.cg.emitBcc(CondEQ, fc.blockLabels[t.Else.ID])
		case nextBlk != nil && t.Else.ID == nextBlk.ID:
			return fc.cg.emitBcc(CondNE, fc.blockLabels[t.Then.ID])
		default:
			_ = fc.cg.emitBcc(CondNE, fc.blockLabels[t.Then.ID])
			return fc.cg.emitBra(fc.blockLabels[t.Else.ID])
		}

	case ir.TermSwitch:
		if handled, err := fc.tryEmitSwitchJumpTable(t); handled || err != nil {
			return err
		}
		sz, err := scalarSize(t.Tag.Type)
		if err != nil {
			return err
		}
		var tagReg DReg
		loc, err := fc.locOf(t.Tag)
		if err != nil {
			return err
		}
		if loc.kind == locReg {
			tagReg = loc.reg
		} else {
			tagReg = D0
			if err := fc.loadToDReg(t.Tag, D0); err != nil {
				return err
			}
		}
		for _, c := range t.Cases {
			if len(c.Args) > 0 {
				return fmt.Errorf("m68k: TermSwitch case args are not supported directly")
			}
			imm := maskImmForSize(uint32(c.Value), sz)
			if imm == 0 {
				_ = fc.em.Tst(sz, Dn(tagReg))
			} else {
				_ = fc.em.CmpI(sz, imm, Dn(tagReg))
			}
			_ = fc.cg.emitBcc(CondEQ, fc.blockLabels[c.Target.ID])
		}
		if t.Default != nil {
			if len(t.DefaultArgs) > 0 {
				return fmt.Errorf("m68k: TermSwitch default args are not supported directly")
			}
			if nextBlk == nil || t.Default.ID != nextBlk.ID {
				return fc.cg.emitBra(fc.blockLabels[t.Default.ID])
			}
		}
		return nil

	case ir.TermRet:
		if len(t.Results) == 1 {
			if err := fc.loadToDReg(t.Results[0], D0); err != nil {
				return err
			}
			if t.Results[0].Type != nil && (t.Results[0].Type.Kind == ir.TypePtr || t.Results[0].Type.Kind == ir.TypeFunc) {
				_ = fc.em.MoveA(SizeL, Dn(D0), A0)
			}
		} else if len(t.Results) >= 2 {
			tuple := ir.TupleType(fc.fn.Results)
			_ = fc.em.MoveA(SizeL, fc.slotEA(fc.retPtrOff), A0)
			for i, r := range t.Results {
				sz, err := scalarSize(r.Type)
				if err != nil {
					return err
				}
				if err := fc.loadToDReg(r, D0); err != nil {
					return err
				}
				_ = fc.em.Move(sz, Dn(D0), Disp(int16(tuple.Fields[i].Offset), A0))
			}
		}
		if nextBlk != nil {
			return fc.cg.emitBra(fc.epilogueLbl)
		}
		return nil

	case ir.TermTrap:
		return fc.cg.emitTailJump(rtSymTrap)

	default:
		return fmt.Errorf("m68k: invalid block terminator %d", t.Kind)
	}
}

func (fc *funcCompiler) emitCopyLoc(src, dst valLoc) error {
	if src.sameStorage(dst) {
		return nil
	}
	sz := dst.size
	switch src.kind {
	case locConst:
		val := maskImmForSize(uint32(src.constVal), sz)
		switch dst.kind {
		case locReg:
			if src.constVal >= -128 && src.constVal <= 127 {
				return fc.em.MoveQ(int8(src.constVal), dst.reg)
			}
			return fc.em.Move(sz, Imm(val), Dn(dst.reg))
		case locAReg:
			return fc.em.MoveA(SizeL, Imm(uint32(src.constVal)), dst.areg)
		case locSlot:
			if val == 0 {
				return fc.em.Clr(sz, fc.slotEA(dst.slotOff))
			}
			return fc.em.Move(sz, Imm(val), fc.slotEA(dst.slotOff))
		default:
			dstEA, err := fc.eaOf(dst)
			if err != nil {
				return err
			}
			return fc.em.Move(sz, Imm(val), dstEA)
		}
	case locRematGlobal:
		switch dst.kind {
		case locAReg:
			return fc.cg.emitMoveAddrSymbol(src.sym, dst.areg)
		case locReg:
			return fc.cg.emitMoveAddrSymbolToDReg(src.sym, dst.reg)
		default:
			pc := uint32(fc.em.PC())
			dstEA, err := fc.eaOf(dst)
			if err != nil {
				return err
			}
			if err := fc.em.Move(SizeL, Imm(0), dstEA); err != nil {
				return err
			}
			fc.cg.addCodeReloc(pc+2, src.sym, 0)
			return nil
		}
	case locRematLocal, locRematParamAddr:
		var srcAddrEA EA
		if src.kind == locRematLocal {
			srcAddrEA = fc.slotEA(src.slotOff)
		} else {
			srcAddrEA = fc.paramAddrEA(src.slotOff)
		}
		switch dst.kind {
		case locAReg:
			return fc.em.Lea(srcAddrEA, dst.areg)
		case locReg:
			if err := fc.em.Pea(srcAddrEA); err != nil {
				return err
			}
			return fc.em.Move(SizeL, PostInc(SP), Dn(dst.reg))
		default:
			if err := fc.em.Pea(srcAddrEA); err != nil {
				return err
			}
			// PostInc(SP) increments SP before dstEA is resolved on MC68000.
			dstEA, err := fc.eaOf(dst)
			if err != nil {
				return err
			}
			return fc.em.Move(SizeL, PostInc(SP), dstEA)
		}
	}

	srcEA, err := fc.eaOf(src)
	if err != nil {
		return err
	}
	if dst.kind == locAReg {
		return fc.em.MoveA(SizeL, srcEA, dst.areg)
	}
	dstEA, err := fc.eaOf(dst)
	if err != nil {
		return err
	}
	if src.kind == locAReg && sz == SizeB {
		_ = fc.em.Move(SizeL, srcEA, Dn(D1))
		return fc.em.Move(SizeB, Dn(D1), dstEA)
	}
	return fc.em.Move(sz, srcEA, dstEA)
}

func (fc *funcCompiler) emitJumpArgs(target *ir.BasicBlock, args []*ir.Value) error {
	return fc.emitJumpArgsExcept(target, args, -1)
}

func (fc *funcCompiler) emitJumpArgsExcept(target *ir.BasicBlock, args []*ir.Value, skipIdx int) error {
	if len(args) != len(target.Params) {
		return fmt.Errorf("jump arg count %d != target block %d param count %d", len(args), target.ID, len(target.Params))
	}
	if len(args) == 0 {
		return nil
	}

	type copyItem struct {
		src         valLoc
		dst         valLoc
		srcStackTop bool
		stackSz     Size
		stackBytes  int32
	}
	var copies []copyItem
	var consts []copyItem

	for i, arg := range args {
		if i == skipIdx {
			continue
		}
		srcLoc, err := fc.locOf(arg)
		if err != nil {
			return err
		}
		dstLoc, err := fc.locOf(target.Params[i])
		if err != nil {
			return err
		}
		if srcLoc.sameStorage(dstLoc) {
			continue
		}
		if srcLoc.kind == locConst {
			consts = append(consts, copyItem{src: srcLoc, dst: dstLoc})
		} else {
			copies = append(copies, copyItem{src: srcLoc, dst: dstLoc})
		}
	}

	// Parallel copy resolution using D0 when free, or temporary -(SP)/(SP)+ if D0 is occupied.
	var writtenDsts []valLoc
	for len(copies) > 0 {
		freeIdx := -1
		for i, c := range copies {
			if c.srcStackTop {
				freeIdx = i
				break
			}
			readElsewhere := false
			for j, other := range copies {
				if i != j && !other.srcStackTop && other.src.sameStorage(c.dst) {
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
			c := copies[freeIdx]
			if c.srcStackTop {
				// PostInc(SP) increments SP before dstEA is resolved on MC68000.
				fc.spDelta -= c.stackBytes
				if c.dst.kind == locAReg {
					if err := fc.em.MoveA(SizeL, PostInc(SP), c.dst.areg); err != nil {
						return err
					}
				} else {
					dstEA, err := fc.eaOf(c.dst)
					if err != nil {
						return err
					}
					if err := fc.em.Move(c.stackSz, PostInc(SP), dstEA); err != nil {
						return err
					}
				}
			} else {
				if err := fc.emitCopyLoc(c.src, c.dst); err != nil {
					return err
				}
			}
			writtenDsts = append(writtenDsts, c.dst)
			copies = append(copies[:freeIdx], copies[freeIdx+1:]...)
			continue
		}

		c0 := copies[0]
		d0Loc := valLoc{kind: locReg, reg: D0, size: c0.dst.size}
		d0Busy := false
		for _, c := range copies {
			if (!c.srcStackTop && c.src.sameStorage(d0Loc)) || c.dst.sameStorage(d0Loc) {
				d0Busy = true
				break
			}
		}
		if !d0Busy {
			for _, wd := range writtenDsts {
				if wd.sameStorage(d0Loc) {
					d0Busy = true
					break
				}
			}
		}
		if !d0Busy {
			if err := fc.emitCopyLoc(c0.dst, d0Loc); err != nil {
				return err
			}
			for i := 1; i < len(copies); i++ {
				if !copies[i].srcStackTop && copies[i].src.sameStorage(c0.dst) {
					copies[i].src = d0Loc
				}
			}
			if err := fc.emitCopyLoc(c0.src, c0.dst); err != nil {
				return err
			}
			writtenDsts = append(writtenDsts, c0.dst)
			copies = copies[1:]
			continue
		}

		// D0 is live/busy in the copy set; save c0.dst onto SP temporarily.
		stackSz := c0.dst.size
		if c0.dst.kind == locAReg {
			stackSz = SizeL
		}
		pushBytes := int32(stackSz)
		if stackSz == SizeB {
			pushBytes = 2
		}
		dstAsSrcEA, err := fc.eaOf(c0.dst)
		if err != nil {
			return err
		}
		if err := fc.em.Move(stackSz, dstAsSrcEA, PreDec(SP)); err != nil {
			return err
		}
		fc.spDelta += pushBytes
		for i := 1; i < len(copies); i++ {
			if !copies[i].srcStackTop && copies[i].src.sameStorage(c0.dst) {
				copies[i].srcStackTop = true
				copies[i].stackSz = stackSz
				copies[i].stackBytes = pushBytes
			}
		}
		if err := fc.emitCopyLoc(c0.src, c0.dst); err != nil {
			return err
		}
		writtenDsts = append(writtenDsts, c0.dst)
		copies = copies[1:]
	}

	for _, c := range consts {
		if err := fc.emitCopyLoc(c.src, c.dst); err != nil {
			return err
		}
	}
	return nil
}

func (fc *funcCompiler) identifyDBRALoops() {
	preds := make(map[int][]*ir.BasicBlock, len(fc.fn.Blocks))
	uses := make(map[int]int)
	usedBlks := make(map[int]map[*ir.BasicBlock]bool)
	recordUse := func(v *ir.Value, b *ir.BasicBlock) {
		if v == nil {
			return
		}
		uses[v.ID]++
		if usedBlks[v.ID] == nil {
			usedBlks[v.ID] = make(map[*ir.BasicBlock]bool)
		}
		usedBlks[v.ID][b] = true
	}

	for _, b := range fc.fn.Blocks {
		for _, v := range b.Instrs {
			for _, a := range v.Args {
				recordUse(a, b)
			}
		}
		for _, a := range termAllValues(&b.Term) {
			recordUse(a, b)
		}
		for _, succ := range blockSuccs(b) {
			if succ != nil {
				preds[succ.ID] = append(preds[succ.ID], b)
			}
		}
	}

	usedAddrs := make(map[int]bool)
	for _, condBlk := range fc.fn.Blocks {
		if condBlk.Term.Kind != ir.TermIf || len(condBlk.Instrs) == 0 {
			continue
		}
		cmp := condBlk.Term.Cond
		if cmp == nil || cmp != condBlk.Instrs[len(condBlk.Instrs)-1] || !fc.fusedCmp[cmp.ID] {
			continue
		}
		onlyConstAndCmp := true
		for _, ins := range condBlk.Instrs[:len(condBlk.Instrs)-1] {
			if ins.Op != ir.OpConstInt {
				onlyConstAndCmp = false
				break
			}
		}
		if !onlyConstAndCmp {
			continue
		}
		if cmp.Op != ir.OpCmp || len(cmp.Args) != 2 {
			continue
		}

		isUpward := false
		var upwardBound int64
		switch {
		case cmp.AuxCond == ir.CondGE && cmp.Args[1].Op == ir.OpConstInt && cmp.Args[1].AuxInt == 0:
			isUpward = false
		case (cmp.AuxCond == ir.CondLT || cmp.AuxCond == ir.CondULT) && cmp.Args[1].Op == ir.OpConstInt &&
			cmp.Args[1].AuxInt >= 1 && cmp.Args[1].AuxInt <= 32768:
			isUpward = true
			upwardBound = cmp.Args[1].AuxInt
		default:
			continue
		}

		p := cmp.Args[0]
		pIdx := -1
		for i, param := range condBlk.Params {
			if param == p {
				pIdx = i
				break
			}
		}
		if pIdx < 0 {
			continue
		}
		pLoc, err := fc.locOf(p)
		if err != nil || pLoc.kind != locReg {
			continue
		}
		if p.Type == nil {
			continue
		}
		if isUpward {
			if p.Type.Kind != ir.TypeI16 && p.Type.Kind != ir.TypeU16 && p.Type.Kind != ir.TypeI32 && p.Type.Kind != ir.TypeU32 {
				continue
			}
			// Upward loop counter must have NO uses outside cmp and latch stepVal.
			if uses[p.ID] != 2 {
				continue
			}
		} else {
			if p.Type.Kind != ir.TypeI16 && p.Type.Kind != ir.TypeI32 {
				continue
			}
		}
		bodyBlk := condBlk.Term.Then
		exitBlk := condBlk.Term.Else
		if bodyBlk == nil || exitBlk == nil || bodyBlk == condBlk || len(bodyBlk.Params) != 0 {
			continue
		}
		if fc.dbraCond[condBlk.ID].bodyBlk != nil || fc.dbraLatch[condBlk.ID].condBlk != nil {
			continue
		}

		ps := preds[condBlk.ID]
		if len(ps) < 2 {
			continue
		}

		var latchBlk *ir.BasicBlock
		var stepVal *ir.Value
		validPreds := true
		for _, pr := range ps {
			if pr.Term.Kind != ir.TermJump || pr.Term.Target != condBlk || len(pr.Term.Args) != len(condBlk.Params) {
				validPreds = false
				break
			}
			arg := pr.Term.Args[pIdx]
			if isUpward {
				isStep := arg != nil && arg.Op == ir.OpAdd && arg.Block == pr && len(arg.Args) == 2 && uses[arg.ID] == 1 &&
					((arg.Args[0] == p && arg.Args[1].Op == ir.OpConstInt && arg.Args[1].AuxInt == 1) ||
						(arg.Args[1] == p && arg.Args[0].Op == ir.OpConstInt && arg.Args[0].AuxInt == 1))
				if isStep {
					if latchBlk != nil {
						validPreds = false
						break
					}
					latchBlk = pr
					stepVal = arg
				} else if arg == nil || arg.Op != ir.OpConstInt || arg.AuxInt != 0 {
					validPreds = false
					break
				}
			} else {
				if arg != nil && arg.Op == ir.OpSub && arg.Block == pr && len(arg.Args) == 2 &&
					arg.Args[0] == p && arg.Args[1].Op == ir.OpConstInt && arg.Args[1].AuxInt == 1 && uses[arg.ID] == 1 {
					if latchBlk != nil {
						validPreds = false
						break
					}
					latchBlk = pr
					stepVal = arg
				} else if p.Type.Kind == ir.TypeI32 && !fitsSigned16(arg) {
					validPreds = false
					break
				}
			}
		}
		if !validPreds || latchBlk == nil || stepVal == nil || usedAddrs[latchBlk.ID] {
			continue
		}

		if !isUpward && p.Type.Kind == ir.TypeI32 {
			// Verify p is never referenced outside the natural loop body.
			inLoop := map[*ir.BasicBlock]bool{condBlk: true, latchBlk: true}
			queue := []*ir.BasicBlock{latchBlk}
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				if cur == condBlk {
					continue
				}
				for _, pr := range preds[cur.ID] {
					if !inLoop[pr] {
						inLoop[pr] = true
						queue = append(queue, pr)
					}
				}
			}
			outsideUse := false
			for ub := range usedBlks[p.ID] {
				if !inLoop[ub] {
					outsideUse = true
					break
				}
			}
			if outsideUse {
				continue
			}
		}

		fc.dbraSkipInstr[stepVal.ID] = true
		fc.dbraCond[condBlk.ID] = dbraCondInfo{
			pReg:      pLoc.reg,
			sz:        pLoc.size,
			bodyBlk:   bodyBlk,
			exitBlk:   exitBlk,
			isUpward:  isUpward,
			pIdx:      pIdx,
			initCount: uint16(upwardBound - 1),
		}
		fc.dbraLatch[latchBlk.ID] = dbraLatchInfo{
			condBlk: condBlk,
			pIdx:    pIdx,
			pReg:    pLoc.reg,
			bodyBlk: bodyBlk,
			exitBlk: exitBlk,
		}
		usedAddrs[latchBlk.ID] = true
	}
}

func (fc *funcCompiler) identifyPostIncWalks() {
	type useSite struct {
		blk *ir.BasicBlock
		idx int
		val *ir.Value
	}
	rawUses := make(map[int]int)
	valSites := make(map[int][]useSite)

	for _, b := range fc.fn.Blocks {
		for idx, v := range b.Instrs {
			for _, a := range v.Args {
				if a == nil {
					continue
				}
				rawUses[a.ID]++
				if a.Op == ir.OpInvalid && len(valSites[a.ID]) < 3 {
					valSites[a.ID] = append(valSites[a.ID], useSite{blk: b, idx: idx, val: v})
				}
			}
		}
		for _, a := range termAllValues(&b.Term) {
			if a != nil {
				rawUses[a.ID]++
			}
		}
	}

	for _, hdr := range fc.fn.Blocks {
		for _, p := range hdr.Params {
			if p == nil || p.Op != ir.OpInvalid || rawUses[p.ID] != 2 {
				continue
			}
			pLoc, err := fc.locOf(p)
			if err != nil || pLoc.kind != locAReg {
				continue
			}
			sites := valSites[p.ID]
			if len(sites) != 2 {
				continue
			}
			s0, s1 := sites[0], sites[1]
			if s0.blk != s1.blk || s0.idx >= s1.idx {
				continue
			}
			accessInstr, stepInstr := s0.val, s1.val
			if accessInstr.Op != ir.OpLoad && accessInstr.Op != ir.OpStore {
				continue
			}
			if len(accessInstr.Args) == 0 || accessInstr.Args[0] != p || fc.foldedAddrs[p.ID].kind != 0 {
				continue
			}
			if _, already := fc.postIncPtr[accessInstr.ID]; already {
				continue
			}
			var sz Size
			if accessInstr.Op == ir.OpLoad {
				sz, err = scalarSize(accessInstr.Type)
				if err != nil {
					continue
				}
				if dstLoc, err2 := fc.locOf(accessInstr); err2 == nil && dstLoc.kind == locAReg && dstLoc.areg == pLoc.areg {
					continue
				}
			} else {
				if len(accessInstr.Args) < 2 || accessInstr.Args[1] == p {
					continue
				}
				sz, err = scalarSize(accessInstr.Args[1].Type)
				if err != nil {
					continue
				}
				if valLoc, err2 := fc.locOf(accessInstr.Args[1]); err2 == nil && valLoc.kind == locAReg && valLoc.areg == pLoc.areg {
					continue
				}
			}
			if stepInstr.Op != ir.OpPtrAdd || len(stepInstr.Args) != 2 || stepInstr.Args[0] != p {
				continue
			}
			if stepInstr.Args[1].Op != ir.OpConstInt || stepInstr.Args[1].AuxInt != int64(sz) {
				continue
			}
			stepLoc, err := fc.locOf(stepInstr)
			if err != nil || stepLoc.kind != locAReg || stepLoc.areg != pLoc.areg {
				continue
			}
			// Guard: ensure no intervening instruction overwrites pLoc.areg.
			clobbered := false
			for k := s0.idx + 1; k < s1.idx; k++ {
				if l, err2 := fc.locOf(s0.blk.Instrs[k]); err2 == nil && l.kind == locAReg && l.areg == pLoc.areg {
					clobbered = true
					break
				}
			}
			if clobbered {
				continue
			}

			fc.postIncPtr[accessInstr.ID] = pLoc.areg
			fc.postIncSkip[stepInstr.ID] = true
		}
	}
}

func (fc *funcCompiler) canTailCall(b *ir.BasicBlock) (*ir.Value, bool) {
	if len(b.Instrs) == 0 || b.Term.Kind != ir.TermRet {
		return nil, false
	}
	if _, isLatch := fc.dbraLatch[b.ID]; isLatch {
		return nil, false
	}
	last := b.Instrs[len(b.Instrs)-1]
	if last.Op != ir.OpCall {
		return nil, false
	}
	callee, ok := fc.cg.funcs[last.AuxSymbol]
	if !ok || callee == nil {
		return nil, false
	}
	if len(fc.fn.Results) > 1 || len(callee.Results) > 1 {
		return nil, false
	}
	if len(fc.fn.Results) == 0 {
		if len(b.Term.Results) != 0 || len(callee.Results) != 0 {
			return nil, false
		}
	} else {
		if len(b.Term.Results) != 1 || b.Term.Results[0] != last || len(callee.Results) != 1 {
			return nil, false
		}
		sz1, err1 := scalarSize(last.Type)
		sz2, err2 := scalarSize(fc.fn.Results[0])
		if err1 != nil || err2 != nil || sz1 != sz2 || wantsAReg(last.Type) != wantsAReg(fc.fn.Results[0]) {
			return nil, false
		}
	}
	if len(callee.Params) != len(last.Args) {
		return nil, false
	}

	calleeParamTypes := make([]*ir.Type, len(callee.Params))
	for i, p := range callee.Params {
		if p.Type == nil || p.Type.IsAggregate() {
			return nil, false
		}
		calleeParamTypes[i] = p.Type
	}
	calleeABI := computeCallABI(calleeParamTypes, len(callee.Results))
	if calleeABI.stackBytes > fc.abi.stackBytes {
		return nil, false
	}
	for i, arg := range last.Args {
		loc, err := fc.locOf(arg)
		if err != nil {
			return nil, false
		}
		ap := calleeABI.params[i]
		if ap.kind == abiStack {
			if loc.kind == locParam && loc.slotOff < 8+ap.stackOff {
				return nil, false
			}
		} else if calleeABI.stackBytes > 0 {
			if loc.kind == locParam && uint32(loc.slotOff-8) < calleeABI.stackBytes {
				return nil, false
			}
		}
	}
	// Disallow tail calls if any argument may carry a pointer into the current stack frame,
	// because tearing down our frame before jumping to callee would cause a stack use-after-free.
	if fc.argsMayReferToFrame(last.Args) {
		return nil, false
	}
	return last, true
}

func (fc *funcCompiler) argsMayReferToFrame(args []*ir.Value) bool {
	rootFrameSlot := func(p *ir.Value) (isLocal bool, isParam bool, idx int) {
		seen := make(map[int]bool)
		for p != nil && !seen[p.ID] {
			seen[p.ID] = true
			switch p.Op {
			case ir.OpAddrLocal:
				return true, false, int(p.AuxInt)
			case ir.OpParamAddr:
				return false, true, int(p.AuxInt)
			case ir.OpFieldPtr, ir.OpIndexPtr, ir.OpPtrAdd, ir.OpCopy, ir.OpConvert:
				if len(p.Args) == 0 {
					return false, false, -1
				}
				p = p.Args[0]
			default:
				return false, false, -1
			}
		}
		return false, false, -1
	}

	taintedLocal := make(map[int]bool)
	taintedParam := make(map[int]bool)

	var valFromFrame func(v *ir.Value, seen map[int]bool) bool
	valFromFrame = func(v *ir.Value, seen map[int]bool) bool {
		if v == nil || seen[v.ID] {
			return false
		}
		seen[v.ID] = true
		if v.Op == ir.OpInvalid && v.Block != nil {
			pi := -1
			for idx, p := range v.Block.Params {
				if p == v {
					pi = idx
					break
				}
			}
			if pi >= 0 {
				for _, pb := range fc.fn.Blocks {
					if pb.Term.Kind == ir.TermJump && pb.Term.Target == v.Block && pi < len(pb.Term.Args) {
						if valFromFrame(pb.Term.Args[pi], seen) {
							return true
						}
					}
				}
			}
			return false
		}
		switch v.Op {
		case ir.OpAddrLocal, ir.OpParamAddr:
			return true
		case ir.OpCopy, ir.OpConvert, ir.OpFieldPtr, ir.OpIndexPtr, ir.OpPtrAdd,
			ir.OpAdd, ir.OpSub, ir.OpAnd, ir.OpOr, ir.OpXor:
			for _, a := range v.Args {
				if valFromFrame(a, seen) {
					return true
				}
			}
		case ir.OpLoad:
			if len(v.Args) > 0 {
				if isL, isP, slot := rootFrameSlot(v.Args[0]); (isL && taintedLocal[slot]) || (isP && taintedParam[slot]) {
					return true
				}
			}
		}
		return false
	}

	// Propagate frame-address taint through stores and copies into local/param stack slots.
	for changed := true; changed; {
		changed = false
		for _, blk := range fc.fn.Blocks {
			for _, ins := range blk.Instrs {
				switch ins.Op {
				case ir.OpStore:
					if len(ins.Args) >= 2 && valFromFrame(ins.Args[1], make(map[int]bool)) {
						isL, isP, slot := rootFrameSlot(ins.Args[0])
						if isL && !taintedLocal[slot] {
							taintedLocal[slot] = true
							changed = true
						} else if isP && !taintedParam[slot] {
							taintedParam[slot] = true
							changed = true
						}
					}
				case ir.OpMemCopy, ir.OpMemCopyDyn:
					if len(ins.Args) >= 2 {
						sL, sP, sSlot := rootFrameSlot(ins.Args[1])
						if (sL && taintedLocal[sSlot]) || (sP && taintedParam[sSlot]) {
							dL, dP, dSlot := rootFrameSlot(ins.Args[0])
							if dL && !taintedLocal[dSlot] {
								taintedLocal[dSlot] = true
								changed = true
							} else if dP && !taintedParam[dSlot] {
								taintedParam[dSlot] = true
								changed = true
							}
						}
					}
				}
			}
		}
	}

	for _, arg := range args {
		if valFromFrame(arg, make(map[int]bool)) {
			return true
		}
	}
	return false
}

func (fc *funcCompiler) emitTailCall(v *ir.Value) error {
	callee := fc.cg.funcs[v.AuxSymbol]
	calleeParamTypes := make([]*ir.Type, len(callee.Params))
	for i, p := range callee.Params {
		calleeParamTypes[i] = p.Type
	}
	calleeABI := computeCallABI(calleeParamTypes, len(callee.Results))

	for i := range callee.Params {
		ap := calleeABI.params[i]
		if ap.kind != abiStack {
			continue
		}
		arg := v.Args[i]
		sz := ap.size
		dstEA := fc.paramEA(8 + ap.stackOff)
		if arg.Op == ir.OpConstInt {
			imm := maskImmForSize(uint32(arg.AuxInt), sz)
			if imm == 0 {
				_ = fc.em.Clr(sz, dstEA)
			} else {
				_ = fc.em.Move(sz, Imm(imm), dstEA)
			}
			continue
		}
		argLoc, err := fc.locOf(arg)
		if err != nil {
			return err
		}
		if argLoc.kind == locParam && argLoc.slotOff == 8+ap.stackOff && argLoc.size == sz {
			continue
		}
		if argLoc.kind == locReg {
			_ = fc.em.Move(sz, Dn(argLoc.reg), dstEA)
		} else if argLoc.kind == locAReg && sz == SizeL {
			_ = fc.em.Move(SizeL, An(argLoc.areg), dstEA)
		} else {
			if err := fc.loadToDReg(arg, D0); err != nil {
				return err
			}
			_ = fc.em.Move(sz, Dn(D0), dstEA)
		}
	}

	var reqs []regLoadReq
	for i := range callee.Params {
		ap := calleeABI.params[i]
		switch ap.kind {
		case abiDReg:
			reqs = append(reqs, regLoadReq{
				dstKind: abiDReg,
				dstD:    ap.dreg,
				sz:      ap.size,
				val:     v.Args[i],
			})
		case abiAReg:
			reqs = append(reqs, regLoadReq{
				dstKind: abiAReg,
				dstA:    ap.areg,
				sz:      SizeL,
				val:     v.Args[i],
			})
		}
	}
	if err := fc.emitParallelRegLoads(reqs); err != nil {
		return err
	}

	if fc.spDelta != 0 {
		return fmt.Errorf("m68k: internal compiler error: non-zero spDelta %d at tail call in %q", fc.spDelta, fc.fn.Name)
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
	return fc.cg.emitTailJump(v.AuxSymbol)
}

func (fc *funcCompiler) tryEmitSwitchJumpTable(t ir.Terminator) (bool, error) {
	if len(t.Cases) < 5 || len(t.DefaultArgs) > 0 || t.Tag == nil || t.Tag.Type == nil {
		return false, nil
	}
	sz, err := scalarSize(t.Tag.Type)
	if err != nil {
		return false, err
	}
	signed := t.Tag.Type.IsSigned()

	caseMap := make(map[int64]*ir.BasicBlock, len(t.Cases))
	var minV, maxV int64
	first := true
	for _, c := range t.Cases {
		if len(c.Args) > 0 || c.Target == nil {
			return false, nil
		}
		var val int64
		if signed {
			val = int64(signExtendConst(c.Value, sz))
		} else {
			val = int64(maskImmForSize(uint32(c.Value), sz))
		}
		if _, dup := caseMap[val]; !dup {
			caseMap[val] = c.Target
		}
		if first {
			minV, maxV = val, val
			first = false
		} else {
			if val < minV {
				minV = val
			}
			if val > maxV {
				maxV = val
			}
		}
	}
	if len(caseMap) < 5 {
		return false, nil
	}
	span64 := maxV - minV
	if span64 < 4 || span64 > 512 || int64(len(caseMap))*2 < span64+1 {
		return false, nil
	}

	var defaultLbl Label
	var fallLbl Label
	hasFallLbl := false
	if t.Default != nil {
		defaultLbl = fc.blockLabels[t.Default.ID]
	} else {
		fallLbl = fc.em.NewLabel()
		defaultLbl = fallLbl
		hasFallLbl = true
	}

	if err := fc.loadExtendedTo32(t.Tag, D0); err != nil {
		return true, err
	}
	if minV > 0 && minV <= 8 {
		_ = fc.em.SubQ(SizeL, uint8(minV), Dn(D0))
	} else if minV < 0 && -minV <= 8 {
		_ = fc.em.AddQ(SizeL, uint8(-minV), Dn(D0))
	} else if minV != 0 {
		_ = fc.em.Sub(SizeL, Imm(uint32(int32(minV))), Dn(D0))
	}

	_ = fc.em.CmpI(SizeL, uint32(span64), Dn(D0))
	_ = fc.cg.emitBcc(CondHI, defaultLbl)
	_ = fc.em.LslImm(SizeW, 2, D0)
	_ = fc.em.Jmp(PCIdxD(2, D0, IndexW))

	for k := int64(0); k <= span64; k++ {
		lbl := defaultLbl
		if target, ok := caseMap[minV+k]; ok {
			lbl = fc.blockLabels[target.ID]
		}
		if err := fc.em.BraW(lbl); err != nil {
			return true, err
		}
	}
	if hasFallLbl {
		if err := fc.em.Bind(fallLbl); err != nil {
			return true, err
		}
	}
	return true, nil
}
