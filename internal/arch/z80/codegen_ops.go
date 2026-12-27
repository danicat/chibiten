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
	"math/bits"

	"github.com/danicat/chibiten/internal/ir"
)

// isStaticBoundsCheckEliminated reports whether OpBoundsCheck v is proven in-bounds at compile time.
func isStaticBoundsCheckEliminated(v *ir.Value) bool {
	if v == nil || v.Op != ir.OpBoundsCheck || len(v.Args) != 2 || v.Args[1].Op != ir.OpConstInt {
		return false
	}
	lim := uint64(v.Args[1].AuxInt)
	if v.Args[0].Op == ir.OpConstInt && uint64(v.Args[0].AuxInt) < lim {
		return true
	}
	if v.Args[0].Op == ir.OpConvert && v.Args[0].Args[0].Type.Kind == ir.TypeU8 && lim >= 256 {
		return true
	}
	if v.Args[0].Type.Kind == ir.TypeU8 && lim >= 256 {
		return true
	}
	idxSrc := v.Args[0]
	if idxSrc.Op == ir.OpConvert && !idxSrc.Args[0].Type.IsSigned() {
		idxSrc = idxSrc.Args[0]
	}
	if idxSrc.Op == ir.OpAnd && len(idxSrc.Args) == 2 && idxSrc.Args[1].Op == ir.OpConstInt {
		if uint64(idxSrc.Args[1].AuxInt) < lim {
			return true
		}
	}
	return false
}

// canEmitMulHLConst reports whether multiplying HL by k decomposes cleanly into
// shifts and adds instead of calling __z80_mul16 (~908 T).
func canEmitMulHLConst(k uint16) bool {
	if k <= 1 {
		return true
	}
	if (k & (k - 1)) == 0 {
		return true
	}
	return k <= 255 && bits.OnesCount16(k) <= 4
}

// emitMulHLConst computes HL = HL * k (mod 65536) using shifts and adds (clobbers DE).
func (fc *funcCodegen) emitMulHLConst(k uint16) {
	b := fc.b
	if k == 0 {
		b.LD16Imm(RegHL, 0)
		return
	}
	if k == 1 {
		return
	}
	if (k & (k - 1)) == 0 {
		tz := bits.TrailingZeros16(k)
		if tz >= 8 {
			b.LDRR(RegH, RegL)
			b.LDRN(RegL, 0)
			tz -= 8
		}
		for i := 0; i < tz; i++ {
			b.ADDHL(RegHL)
		}
		return
	}
	// Binary double-and-add from MSB-1 down to bit 0: HL starts at 1*x, DE holds x.
	b.LDRR(RegD, RegH)
	b.LDRR(RegE, RegL)
	top := 15 - bits.LeadingZeros16(k)
	for bit := top - 1; bit >= 0; bit-- {
		b.ADDHL(RegHL)
		if (k & (1 << uint(bit))) != 0 {
			b.ADDHL(RegDE)
		}
	}
}

func (fc *funcCodegen) emitValue(v *ir.Value) error {
	b := fc.b
	switch v.Op {
	case ir.OpConstInt, ir.OpAddrGlobal, ir.OpAddrFunc, ir.OpAddrLocal:
		return nil

	case ir.OpCopy:
		switch z80ValSize(v.Type) {
		case 1:
			fc.loadVal8(v.Args[0])
			fc.storeVal8(v, RegA)
		case 2:
			fc.loadVal16(v.Args[0])
			fc.storeVal16(v)
		case 4:
			fc.loadVal32(v.Args[0])
			fc.storeVal32(v)
		}
		return nil

	case ir.OpParam:
		idx := int(v.AuxInt)
		off := fc.paramOff[idx]
		switch z80ValSize(v.Type) {
		case 1:
			fc.loadByteIX(off, RegA)
			fc.storeVal8(v, RegA)
		case 2:
			fc.load16IX(off)
			fc.storeVal16(v)
		case 4:
			fc.load32IX(off)
			fc.storeVal32(v)
		}
		return nil

	case ir.OpParamAddr:
		idx := int(v.AuxInt)
		fc.emitAddrIX(fc.paramOff[idx])
		fc.storeVal16(v)
		return nil

	case ir.OpFieldPtr:
		fc.loadVal16(v.Args[0])
		off := int16(v.AuxInt)
		if off > 0 && off <= 3 {
			for i := int16(0); i < off; i++ {
				b.INC16(RegHL)
			}
		} else if off != 0 {
			b.LD16Imm(RegDE, uint16(off))
			b.ADDHL(RegDE)
		}
		fc.storeVal16(v)
		return nil

	case ir.OpPtrAdd:
		if c, okC := constIntVal(v.Args[1]); okC {
			if sym, addend, ok := constGlobalAddr(v); ok {
				b.LD16Sym(RegHL, sym, addend)
				fc.storeVal16(v)
				return nil
			}
			fc.loadVal16(v.Args[0])
			off := uint16(c)
			if off > 0 && off <= 3 {
				for i := uint16(0); i < off; i++ {
					b.INC16(RegHL)
				}
			} else if off != 0 {
				b.LD16Imm(RegDE, off)
				b.ADDHL(RegDE)
			}
			fc.storeVal16(v)
			return nil
		}
		fc.loadVal16(v.Args[0])
		b.PUSH(PushHL)
		fc.loadVal16(v.Args[1])
		b.POP(PushDE)
		b.ADDHL(RegDE)
		fc.storeVal16(v)
		return nil

	case ir.OpIndexPtr:
		stride := uint16(v.AuxInt)
		if v.Args[1].Op == ir.OpConstInt {
			off := uint16(v.Args[1].AuxInt) * stride
			fc.loadVal16(v.Args[0])
			if off != 0 {
				b.LD16Imm(RegDE, off)
				b.ADDHL(RegDE)
			}
			fc.storeVal16(v)
			return nil
		}
		// Fast 8-bit page-local array indexing for small fixed-size global arrays (<= 256 B)
		// indexed by an unsigned 8-bit value with power-of-2 stride (1, 2, 4, or 8):
		//   <0..3 x ADD A, A>; ADD A, lo(sym+addend); LD L, A; LD H, hi(sym+addend)
		// Saves 1-2 B and 10-35 T per lookup AND preserves DE! CompileUnit packs marked globals
		// within single 256-byte pages and Link verifies no page crossing occurs.
		if sym, addend, ok := constGlobalAddr(v.Args[0]); ok {
			if gSize := fc.globalSizes[sym]; gSize > 0 && gSize <= 256 && addend >= 0 &&
				(stride == 1 || stride == 2 || stride == 4 || stride == 8) &&
				v.Args[0].Type != nil && v.Args[0].Type.Kind == ir.TypePtr &&
				v.Args[0].Type.Elem != nil && v.Args[0].Type.Elem.Kind == ir.TypeArray &&
				uint32(addend)+v.Args[0].Type.Elem.Size <= gSize {
				idx8 := v.Args[1]
				for idx8.Op == ir.OpConvert && fc.valRemat[idx8.ID] && !idx8.Args[0].Type.IsSigned() {
					idx8 = idx8.Args[0]
				}
				if z80ValSize(idx8.Type) == 1 && !idx8.Type.IsSigned() {
					fc.loadVal8(idx8)
					for s := stride; s > 1; s >>= 1 {
						b.ALUR(ALUAdd, RegA)
					}
					b.Emit(0xC6) // ADD A, lo(sym+addend)
					b.AddRelocLo8(sym, addend)
					b.LDRR(RegL, RegA)
					b.Emit(0x26) // LD H, hi(sym+addend)
					b.AddRelocHi8(sym, addend)
					fc.noPageCross[sym] = true
					fc.storeVal16(v)
					return nil
				}
			}
		}
		fc.loadVal16(v.Args[1]) // HL = index (low 16 bits)
		if canEmitMulHLConst(stride) {
			fc.emitMulHLConst(stride)
		} else {
			b.EXDEHL()
			b.LD16Imm(RegBC, stride)
			fc.useRT("__z80_mul16")
			b.CALLSym("__z80_mul16") // HL = DE * BC
		}
		if sym, addend, ok := constGlobalAddr(v.Args[0]); ok {
			b.LD16Sym(RegDE, sym, addend)
			b.ADDHL(RegDE)
			fc.storeVal16(v)
			return nil
		}
		b.PUSH(PushHL)
		fc.loadVal16(v.Args[0])
		b.POP(PushDE)
		b.ADDHL(RegDE)
		fc.storeVal16(v)
		return nil

	case ir.OpBoundsCheck:
		// Static elimination when index and length are compile-time constants or u8 < >=256.
		if v.Args[1].Op == ir.OpConstInt {
			lim := uint64(v.Args[1].AuxInt)
			if v.Args[0].Op == ir.OpConstInt && uint64(v.Args[0].AuxInt) < lim {
				return nil
			}
			if v.Args[0].Op == ir.OpConvert && v.Args[0].Args[0].Type.Kind == ir.TypeU8 && lim >= 256 {
				return nil
			}
			if v.Args[0].Type.Kind == ir.TypeU8 && lim >= 256 {
				return nil
			}
			// Static elimination for masked index (x & mask) where mask < lim.
			idxSrc := v.Args[0]
			if idxSrc.Op == ir.OpConvert && !idxSrc.Args[0].Type.IsSigned() {
				idxSrc = idxSrc.Args[0]
			}
			if idxSrc.Op == ir.OpAnd && len(idxSrc.Args) == 2 && idxSrc.Args[1].Op == ir.OpConstInt {
				if uint64(idxSrc.Args[1].AuxInt) < lim {
					return nil
				}
			}
			// Fast 8-bit check when idx comes from u8 and lim <= 255.
			if lim <= 255 && ((v.Args[0].Op == ir.OpConvert && v.Args[0].Args[0].Type.Kind == ir.TypeU8) || v.Args[0].Type.Kind == ir.TypeU8) {
				if v.Args[0].Op == ir.OpConvert {
					fc.loadVal8(v.Args[0].Args[0])
				} else {
					fc.loadVal8(v.Args[0])
				}
				b.ALUN(ALUCp, uint8(lim))
				fc.useRT("__z80_trap")
				b.Emit(0xD4) // CALL NC, __z80_trap
				b.AddReloc16("__z80_trap", 0)
				return nil
			}
			// Fast 16-bit helper when idx comes from u8/u16 zero-extension and lim <= 0xFFFF.
			if lim <= 0xFFFF && v.Args[0].Op == ir.OpConvert &&
				(v.Args[0].Args[0].Type.Kind == ir.TypeU8 || v.Args[0].Args[0].Type.Kind == ir.TypeU16) {
				fc.loadVal16(v.Args[0].Args[0])
				b.LD16Imm(RegDE, uint16(lim))
				fc.useRT("__z80_bchk16")
				b.CALLSym("__z80_bchk16")
				return nil
			}
		}
		fc.loadVal32(v.Args[0])
		b.PUSH(PushHL)
		b.LDRR(RegA, RegD)
		b.ALUR(ALUOr, RegE)
		fc.loadVal16(v.Args[1])
		b.EXDEHL()
		b.POP(PushHL)
		fc.useRT("__z80_bchk32")
		b.CALLSym("__z80_bchk32")
		return nil

	case ir.OpLoad:
		return fc.emitLoad(v)

	case ir.OpStore:
		return fc.emitStore(v)

	case ir.OpMemCopy:
		n := uint16(v.AuxInt)
		if n == 0 {
			return nil
		}
		emitCopyHLToDE := func() {
			if n <= 4 {
				// Unrolled small copy without touching BC (keeps BC callee-saved regalloc enabled).
				for k := uint16(0); k < n; k++ {
					b.LDRR(RegA, RegIndHL)
					b.LDIndDEA()
					if k+1 < n {
						b.INC16(RegHL)
						b.INC16(RegDE)
					}
				}
				return
			}
			if n <= 16 {
				fc.useRT("__z80_ldi16")
				b.CALLSym(fmt.Sprintf("__z80_ldi%d", n))
				return
			}
			b.LD16Imm(RegBC, n)
			b.LDIR()
		}
		if dSym, dAdd, dOK := constGlobalAddr(v.Args[0]); dOK {
			fc.loadVal16(v.Args[1]) // HL = src
			b.LD16Sym(RegDE, dSym, dAdd)
			emitCopyHLToDE()
			return nil
		}
		if sSym, sAdd, sOK := constGlobalAddr(v.Args[1]); sOK {
			fc.loadVal16(v.Args[0]) // HL = dst
			b.EXDEHL()              // DE = dst
			b.LD16Sym(RegHL, sSym, sAdd)
			emitCopyHLToDE()
			return nil
		}
		fc.loadVal16(v.Args[0]) // dst
		b.PUSH(PushHL)
		fc.loadVal16(v.Args[1]) // src
		b.POP(PushDE)           // DE = dst, HL = src
		emitCopyHLToDE()
		return nil

	case ir.OpMemCopyDyn:
		fc.loadVal16(v.Args[2]) // len -> HL
		b.LDRR(RegA, RegH)
		b.ALUR(ALUOr, RegL)
		done := fc.nextLbl("mcd_done")
		doFwd := fc.nextLbl("mcd_fwd")
		eqDone := fc.nextLbl("mcd_eq")
		b.JPCcLabel(CondZ, done)
		b.PUSH(PushHL)          // save len
		fc.loadVal16(v.Args[0]) // dst
		b.PUSH(PushHL)
		fc.loadVal16(v.Args[1]) // src -> HL
		b.POP(PushDE)           // DE = dst
		b.POP(PushBC)           // BC = len
		// Overlap-safe memmove semantics: copy backward via LDDR when dst > src && dst-src < len.
		b.PUSH(PushDE) // [SP+2] = dst
		b.PUSH(PushHL) // [SP+0] = src
		b.EXDEHL()     // HL = dst, DE = src
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE) // HL = dst - src; Z if dst==src, C if dst<src
		b.JRCcLabel(CondZ, eqDone)
		b.JRCcLabel(CondC, doFwd)
		b.SBCHL(RegBC) // C=1 iff (dst - src) < len
		b.JRCcLabel(CondNC, doFwd)
		// Overlapping with dst > src: HL = src+len-1, DE = dst+len-1, BC = len.
		b.POP(PushHL)
		b.ADDHL(RegBC)
		b.DEC16(RegHL)
		b.EXDEHL()
		b.POP(PushHL)
		b.ADDHL(RegBC)
		b.DEC16(RegHL)
		b.EXDEHL()
		b.LDDR()
		b.JRLabel(done)
		b.Label(doFwd)
		b.POP(PushHL)
		b.POP(PushDE)
		b.LDIR()
		b.JRLabel(done)
		b.Label(eqDone)
		b.POP(PushHL)
		b.POP(PushDE)
		b.Label(done)
		return nil

	case ir.OpMemZero:
		n := uint16(v.AuxInt)
		if n == 0 {
			return nil
		}
		fc.loadVal16(v.Args[0])
		b.LD16Imm(RegBC, n)
		fc.useRT("__z80_memzero")
		b.CALLSym("__z80_memzero")
		return nil

	case ir.OpMMIOLoad:
		return fc.emitMMIOLoad(v)

	case ir.OpMMIOStore:
		return fc.emitMMIOStore(v)

	case ir.OpNop:
		b.NOP()
		return nil

	case ir.OpDisableIRQ:
		b.DI()
		if v.Type != nil && v.Type.Kind != ir.TypeVoid {
			b.LD16Imm(RegHL, 0)
			fc.storeVal16(v)
		}
		return nil

	case ir.OpEnableIRQ:
		b.EI()
		return nil

	case ir.OpAdd, ir.OpSub, ir.OpAnd, ir.OpOr, ir.OpXor:
		return fc.emitBinArithBit(v)

	case ir.OpMul:
		return fc.emitMul(v)

	case ir.OpDiv, ir.OpMod:
		return fc.emitDivMod(v)

	case ir.OpNeg:
		return fc.emitNeg(v)

	case ir.OpNot:
		return fc.emitBitNot(v)

	case ir.OpBoolNot:
		fc.loadVal8(v.Args[0])
		b.ALUN(ALUXor, 1)
		if v.Args[0].Type == nil || v.Args[0].Type.Kind != ir.TypeBool {
			b.ALUN(ALUAnd, 1)
		}
		fc.storeVal8(v, RegA)
		return nil

	case ir.OpShl, ir.OpShr, ir.OpSar:
		return fc.emitShift(v)

	case ir.OpCmp:
		return fc.emitCmp(v)

	case ir.OpConvert:
		return fc.emitConvert(v)

	case ir.OpCall:
		return fc.emitCall(v, false)

	case ir.OpCallIndirect:
		return fc.emitCall(v, true)

	case ir.OpSelect:
		tup := v.Args[0].Type
		idx := int(v.AuxInt)
		fOff := fc.valOff[v.Args[0].ID] + int16(tup.Fields[idx].Offset)
		switch z80ValSize(v.Type) {
		case 1:
			fc.loadByteIX(fOff, RegA)
			fc.storeVal8(v, RegA)
		case 2:
			fc.load16IX(fOff)
			fc.storeVal16(v)
		case 4:
			fc.load32IX(fOff)
			fc.storeVal32(v)
		}
		return nil

	default:
		return fmt.Errorf("z80: unsupported IR op %s", v.Op)
	}
}

func (fc *funcCodegen) emitLoad(v *ir.Value) error {
	b := fc.b
	sz := z80ValSize(v.Type)
	if sym, addend, ok := constGlobalAddr(v.Args[0]); ok {
		switch sz {
		case 1:
			b.LDAIndSym(sym, addend)
			fc.storeVal8(v, RegA)
			return nil
		case 2:
			b.LDHLIndSym(sym, addend)
			fc.storeVal16(v)
			return nil
		}
	}
	if loff, ok := fc.constLocalOff(v.Args[0]); ok {
		switch sz {
		case 1:
			fc.loadByteIX(loff, RegA)
			fc.storeVal8(v, RegA)
			return nil
		case 2:
			fc.load16IX(loff)
			fc.storeVal16(v)
			return nil
		case 4:
			fc.load32IX(loff)
			fc.storeVal32(v)
			return nil
		}
	}
	fc.loadVal16(v.Args[0])
	switch sz {
	case 1:
		b.LDRR(RegA, RegIndHL)
		fc.storeVal8(v, RegA)
	case 2:
		b.LDRR(RegE, RegIndHL)
		b.INC16(RegHL)
		b.LDRR(RegH, RegIndHL)
		b.LDRR(RegL, RegE)
		fc.storeVal16(v)
	case 4:
		fc.useRT("__z80_load32")
		b.CALLSym("__z80_load32")
		fc.storeVal32(v)
	default:
		return fmt.Errorf("z80: unsupported OpLoad size %d", sz)
	}
	return nil
}

func (fc *funcCodegen) hasForwarded(v *ir.Value) bool {
	if v == nil {
		return false
	}
	if fc.forwarded[v.ID] {
		return true
	}
	if fc.valRemat[v.ID] {
		for _, sub := range v.Args {
			if fc.hasForwarded(sub) {
				return true
			}
		}
	}
	return false
}

func (fc *funcCodegen) emitStore(v *ir.Value) error {
	b := fc.b
	if rmw, ok := fc.rmwStore[v.ID]; ok {
		b.LD16Sym(RegHL, rmw.sym, rmw.addend)
		switch rmw.kind {
		case rmwInc:
			b.INC8(RegIndHL)
		case rmwDec:
			b.DEC8(RegIndHL)
		case rmwSet:
			b.SET(rmw.bit, RegIndHL)
		case rmwRes:
			b.RES(rmw.bit, RegIndHL)
		}
		return nil
	}
	val := v.Args[1]
	isPtrMem := val.Type.Kind == ir.TypePtr || val.Type.Kind == ir.TypeFunc
	sz := z80ValSize(val.Type)

	if !isPtrMem {
		if sym, addend, ok := constGlobalAddr(v.Args[0]); ok {
			switch sz {
			case 1:
				fc.loadVal8(val)
				b.LDIndSymA(sym, addend)
				return nil
			case 2:
				fc.loadVal16(val)
				b.LDIndSymHL(sym, addend)
				return nil
			}
		}
		if loff, ok := fc.constLocalOff(v.Args[0]); ok {
			switch sz {
			case 1:
				if val.Op == ir.OpConstInt && loff >= -128 && loff <= 127 {
					b.LDIXN(int8(loff), uint8(val.AuxInt))
					return nil
				}
				fc.loadVal8(val)
				fc.storeByteIX(loff, RegA)
				return nil
			case 2:
				fc.loadVal16(val)
				fc.store16IX(loff)
				return nil
			case 4:
				fc.loadVal32(val)
				fc.store32IX(loff)
				return nil
			}
		}
	}

	switch sz {
	case 1:
		if fc.hasForwarded(val) {
			fc.loadVal8(val) // A = val
			if fc.isPtrSafeForA(v.Args[0]) {
				fc.loadVal16(v.Args[0]) // HL = dst (preserves A!)
				b.LDRR(RegIndHL, RegA)
				return nil
			}
			b.PUSH(PushAF)
			fc.loadVal16(v.Args[0])
			b.POP(PushAF)
			b.LDRR(RegIndHL, RegA)
			return nil
		}
		fc.loadVal16(v.Args[0])
		if val.Op == ir.OpConstInt {
			b.LDRN(RegIndHL, uint8(val.AuxInt))
			return nil
		}
		if r, ok := fc.valReg(fc.unwrapSameWidthConv(val)); ok {
			b.LDRR(RegIndHL, r)
			return nil
		}
		if sym, addend, ok := fc.unwrapRematGlobalLoad(val); ok {
			b.LDAIndSym(sym, addend)
			b.LDRR(RegIndHL, RegA)
			return nil
		}
		if fc.fastNearSlot(fc.unwrapSameWidthConv(val)) && !fc.forwarded[val.ID] {
			fc.loadVal8(val)
			b.LDRR(RegIndHL, RegA)
			return nil
		}
		b.PUSH(PushHL)
		fc.loadVal8(val)
		b.POP(PushHL)
		b.LDRR(RegIndHL, RegA)
	case 2:
		if !isPtrMem && val.Op == ir.OpConstInt {
			fc.loadVal16(v.Args[0])
			imm := uint16(val.AuxInt)
			b.LDRN(RegIndHL, byte(imm))
			b.INC16(RegHL)
			b.LDRN(RegIndHL, byte(imm>>8))
			return nil
		}
		if !isPtrMem && fc.hasForwarded(v.Args[0]) {
			fc.loadVal16(v.Args[0]) // HL = dst (already live!)
			if fc.canLoad16ToDE(val) {
				fc.loadVal16ToDE(val)
				b.LDRR(RegIndHL, RegE)
				b.INC16(RegHL)
				b.LDRR(RegIndHL, RegD)
				return nil
			}
			b.PUSH(PushHL)
			fc.loadVal16(val)
			b.EXDEHL()
			b.POP(PushHL)
			b.LDRR(RegIndHL, RegE)
			b.INC16(RegHL)
			b.LDRR(RegIndHL, RegD)
			return nil
		}
		if !isPtrMem && !fc.hasForwarded(val) && fc.canLoad16ToDE(val) {
			fc.loadVal16(v.Args[0]) // HL = dst
			fc.loadVal16ToDE(val)   // DE = val (preserves HL!)
			b.LDRR(RegIndHL, RegE)
			b.INC16(RegHL)
			b.LDRR(RegIndHL, RegD)
			return nil
		}
		fc.loadVal16(val)
		if fc.isPtrSafeForDE(v.Args[0]) {
			b.EXDEHL()              // DE = val
			fc.loadVal16(v.Args[0]) // HL = dst (preserves DE!)
			b.LDRR(RegIndHL, RegE)
			b.INC16(RegHL)
			b.LDRR(RegIndHL, RegD)
			if isPtrMem {
				b.INC16(RegHL)
				b.LDRN(RegIndHL, 0)
				b.INC16(RegHL)
				b.LDRN(RegIndHL, 0)
			}
			return nil
		}
		b.PUSH(PushHL)
		fc.loadVal16(v.Args[0])
		b.POP(PushDE) // DE = val, HL = dst
		b.LDRR(RegIndHL, RegE)
		b.INC16(RegHL)
		b.LDRR(RegIndHL, RegD)
		if isPtrMem {
			b.INC16(RegHL)
			b.LDRN(RegIndHL, 0)
			b.INC16(RegHL)
			b.LDRN(RegIndHL, 0)
		}
	case 4:
		fc.loadVal32(val)
		b.PUSH(PushDE)
		b.PUSH(PushHL)
		fc.loadVal16(v.Args[0]) // HL = dst
		b.POP(PushBC)           // BC = lo16
		b.POP(PushDE)           // DE = hi16
		fc.useRT("__z80_store32")
		b.CALLSym("__z80_store32")
	default:
		return fmt.Errorf("z80: unsupported OpStore size %d", sz)
	}
	return nil
}

func (fc *funcCodegen) fastNearSlot(v *ir.Value) bool {
	if _, ok := fc.valReg(v); ok || fc.isRegBC(v) {
		return true
	}
	switch v.Op {
	case ir.OpConstInt:
		return true
	case ir.OpParam:
		off := fc.paramOff[int(v.AuxInt)]
		return off >= -128 && off <= 127
	default:
		if fc.valRemat[v.ID] {
			return false
		}
		off := fc.valOff[v.ID]
		return off >= -128 && off <= 127
	}
}

func (fc *funcCodegen) emitMMIOLoad(v *ir.Value) error {
	b := fc.b
	sz := z80ValSize(v.Type)
	addrVal := v.Args[0]
	if addrVal.Op == ir.OpConvert && z80ValSize(addrVal.Args[0].Type) == 2 && !addrVal.Args[0].Type.IsSigned() {
		addrVal = addrVal.Args[0]
	}
	if addrVal.Op == ir.OpConstInt {
		addr := uint16(addrVal.AuxInt)
		switch sz {
		case 1:
			b.LDAIndImm(addr)
			fc.storeVal8(v, RegA)
			return nil
		case 2:
			b.LDHLIndImm(addr)
			fc.storeVal16(v)
			return nil
		}
	}
	fc.loadVal16(addrVal)
	switch sz {
	case 1:
		b.LDRR(RegA, RegIndHL)
		fc.storeVal8(v, RegA)
		return nil
	case 2:
		b.LDRR(RegE, RegIndHL)
		b.INC16(RegHL)
		b.LDRR(RegH, RegIndHL)
		b.LDRR(RegL, RegE)
		fc.storeVal16(v)
		return nil
	}
	return fc.emitLoad(v)
}

func (fc *funcCodegen) emitMMIOStore(v *ir.Value) error {
	b := fc.b
	val := v.Args[1]
	sz := z80ValSize(val.Type)
	addrVal := v.Args[0]
	if addrVal.Op == ir.OpConvert && z80ValSize(addrVal.Args[0].Type) == 2 && !addrVal.Args[0].Type.IsSigned() {
		addrVal = addrVal.Args[0]
	}
	if addrVal.Op == ir.OpConstInt {
		addr := uint16(addrVal.AuxInt)
		switch sz {
		case 1:
			fc.loadVal8(val)
			b.LDIndImmA(addr)
			return nil
		case 2:
			fc.loadVal16(val)
			b.LDIndImmHL(addr)
			return nil
		}
	}
	if sz == 1 {
		fc.loadVal16(addrVal)
		if val.Op == ir.OpConstInt {
			b.LDRN(RegIndHL, uint8(val.AuxInt))
			return nil
		}
		if fc.fastNearSlot(val) {
			fc.loadVal8(val)
			b.LDRR(RegIndHL, RegA)
			return nil
		}
		b.PUSH(PushHL)
		fc.loadVal8(val)
		b.POP(PushHL)
		b.LDRR(RegIndHL, RegA)
		return nil
	}
	return fc.emitStore(v)
}

func (fc *funcCodegen) emitBinArithBit(v *ir.Value) error {
	b := fc.b
	sz := z80ValSize(v.Type)
	lhs, rhs := v.Args[0], v.Args[1]
	if (v.Op == ir.OpAdd || v.Op == ir.OpAnd || v.Op == ir.OpOr || v.Op == ir.OpXor) &&
		lhs.Op == ir.OpConstInt && rhs.Op != ir.OpConstInt {
		lhs, rhs = rhs, lhs
	}
	switch sz {
	case 1:
		isComm := v.Op == ir.OpAdd || v.Op == ir.OpAnd || v.Op == ir.OpOr || v.Op == ir.OpXor
		if isComm && rhs.Op != ir.OpConstInt {
			_, _, lhsRemat := fc.unwrapRematGlobalLoad(lhs)
			_, _, rhsRemat := fc.unwrapRematGlobalLoad(rhs)
			if fc.hasForwarded(rhs) && !fc.hasForwarded(lhs) &&
				((fc.fastNearSlot(fc.unwrapSameWidthConv(lhs)) && !fc.forwarded[lhs.ID]) || lhsRemat) {
				lhs, rhs = rhs, lhs
			} else if !fc.hasForwarded(lhs) && !fc.hasForwarded(rhs) && lhsRemat && !rhsRemat {
				lhs, rhs = rhs, lhs
			}
		}
		var alu ALUOp
		switch v.Op {
		case ir.OpAdd:
			alu = ALUAdd
		case ir.OpSub:
			alu = ALUSub
		case ir.OpAnd:
			alu = ALUAnd
		case ir.OpOr:
			alu = ALUOr
		case ir.OpXor:
			alu = ALUXor
		}
		if rhs.Op == ir.OpConstInt {
			imm := uint8(rhs.AuxInt)
			fc.loadVal8(lhs)
			switch {
			case v.Op == ir.OpAdd && imm == 1:
				b.INC8(RegA)
			case v.Op == ir.OpSub && imm == 1:
				b.DEC8(RegA)
			case (v.Op == ir.OpAdd || v.Op == ir.OpSub || v.Op == ir.OpOr || v.Op == ir.OpXor) && imm == 0:
			default:
				b.ALUN(alu, imm)
			}
			fc.storeVal8(v, RegA)
			return nil
		}
		if sym, addend, ok := fc.unwrapRematGlobalLoad(rhs); ok {
			fc.loadVal8(lhs)
			b.LD16Sym(RegHL, sym, addend)
			b.ALUR(alu, RegIndHL)
			fc.storeVal8(v, RegA)
			return nil
		}
		rhsU := fc.unwrapSameWidthConv(rhs)
		if r, ok := fc.valReg(rhsU); ok {
			fc.loadVal8(lhs)
			b.ALUR(alu, r)
			fc.storeVal8(v, RegA)
			return nil
		}
		if fc.fastNearSlot(rhsU) && !fc.forwarded[rhsU.ID] {
			fc.loadVal8(lhs)
			if rhsU.Op == ir.OpParam {
				b.ALUIX(alu, int8(fc.paramOff[int(rhsU.AuxInt)]))
			} else {
				b.ALUIX(alu, int8(fc.valOff[rhsU.ID]))
			}
			fc.storeVal8(v, RegA)
			return nil
		}
		fc.loadVal8(rhs)
		if fc.isRegSafeLoad8(lhs) {
			b.LDRR(RegD, RegA)
			fc.loadVal8(lhs)
			b.ALUR(alu, RegD)
		} else {
			b.PUSH(PushAF)
			fc.loadVal8(lhs)
			b.POP(PushDE) // D = saved rhs (A), preserves A and BC
			b.ALUR(alu, RegD)
		}
		fc.storeVal8(v, RegA)
		return nil

	case 2:
		isComm := v.Op == ir.OpAdd || v.Op == ir.OpAnd || v.Op == ir.OpOr || v.Op == ir.OpXor
		if isComm && rhs.Op != ir.OpConstInt {
			_, _, lhsRemat := fc.unwrapRematGlobalLoad(lhs)
			_, _, rhsRemat := fc.unwrapRematGlobalLoad(rhs)
			if fc.hasForwarded(rhs) && !fc.hasForwarded(lhs) {
				lhs, rhs = rhs, lhs
			} else if !fc.hasForwarded(lhs) && !fc.hasForwarded(rhs) && lhsRemat && !rhsRemat {
				lhs, rhs = rhs, lhs
			}
		}
		if rhs.Op == ir.OpConstInt {
			imm := uint16(rhs.AuxInt)
			fc.loadVal16(lhs)
			switch v.Op {
			case ir.OpAdd:
				if imm <= 3 {
					for i := uint16(0); i < imm; i++ {
						b.INC16(RegHL)
					}
				} else {
					b.LD16Imm(RegDE, imm)
					b.ADDHL(RegDE)
				}
			case ir.OpSub:
				if imm <= 3 {
					for i := uint16(0); i < imm; i++ {
						b.DEC16(RegHL)
					}
				} else {
					b.LD16Imm(RegDE, uint16(-int16(imm)))
					b.ADDHL(RegDE)
				}
			case ir.OpAnd:
				if byte(imm) != 0xFF {
					b.LDRR(RegA, RegL)
					b.ALUN(ALUAnd, byte(imm))
					b.LDRR(RegL, RegA)
				}
				if byte(imm>>8) != 0xFF {
					b.LDRR(RegA, RegH)
					b.ALUN(ALUAnd, byte(imm>>8))
					b.LDRR(RegH, RegA)
				}
			case ir.OpOr:
				if byte(imm) != 0 {
					b.LDRR(RegA, RegL)
					b.ALUN(ALUOr, byte(imm))
					b.LDRR(RegL, RegA)
				}
				if byte(imm>>8) != 0 {
					b.LDRR(RegA, RegH)
					b.ALUN(ALUOr, byte(imm>>8))
					b.LDRR(RegH, RegA)
				}
			case ir.OpXor:
				if byte(imm) != 0 {
					b.LDRR(RegA, RegL)
					b.ALUN(ALUXor, byte(imm))
					b.LDRR(RegL, RegA)
				}
				if byte(imm>>8) != 0 {
					b.LDRR(RegA, RegH)
					b.ALUN(ALUXor, byte(imm>>8))
					b.LDRR(RegH, RegA)
				}
			}
			fc.storeVal16(v)
			return nil
		}
		fc.loadVal16(lhs)
		if fc.isRegBC(rhs) {
			switch v.Op {
			case ir.OpAdd:
				b.ADDHL(RegBC)
			case ir.OpSub:
				b.ALUR(ALUOr, RegA)
				b.SBCHL(RegBC)
			case ir.OpAnd:
				b.LDRR(RegA, RegL)
				b.ALUR(ALUAnd, RegC)
				b.LDRR(RegL, RegA)
				b.LDRR(RegA, RegH)
				b.ALUR(ALUAnd, RegB)
				b.LDRR(RegH, RegA)
			case ir.OpOr:
				b.LDRR(RegA, RegL)
				b.ALUR(ALUOr, RegC)
				b.LDRR(RegL, RegA)
				b.LDRR(RegA, RegH)
				b.ALUR(ALUOr, RegB)
				b.LDRR(RegH, RegA)
			case ir.OpXor:
				b.LDRR(RegA, RegL)
				b.ALUR(ALUXor, RegC)
				b.LDRR(RegL, RegA)
				b.LDRR(RegA, RegH)
				b.ALUR(ALUXor, RegB)
				b.LDRR(RegH, RegA)
			}
			fc.storeVal16(v)
			return nil
		}
		if sym, addend, ok := fc.unwrapRematGlobalLoad(rhs); ok {
			b.LD16IndSym(RegDE, sym, addend)
		} else if fc.canLoad16ToDE(rhs) {
			fc.loadVal16ToDE(rhs)
		} else {
			b.PUSH(PushHL)
			fc.loadVal16(rhs)
			b.EXDEHL() // DE = rhs
			b.POP(PushHL)
		}
		switch v.Op {
		case ir.OpAdd:
			b.ADDHL(RegDE)
		case ir.OpSub:
			b.ALUR(ALUOr, RegA)
			b.SBCHL(RegDE)
		case ir.OpAnd:
			b.LDRR(RegA, RegL)
			b.ALUR(ALUAnd, RegE)
			b.LDRR(RegL, RegA)
			b.LDRR(RegA, RegH)
			b.ALUR(ALUAnd, RegD)
			b.LDRR(RegH, RegA)
		case ir.OpOr:
			b.LDRR(RegA, RegL)
			b.ALUR(ALUOr, RegE)
			b.LDRR(RegL, RegA)
			b.LDRR(RegA, RegH)
			b.ALUR(ALUOr, RegD)
			b.LDRR(RegH, RegA)
		case ir.OpXor:
			b.LDRR(RegA, RegL)
			b.ALUR(ALUXor, RegE)
			b.LDRR(RegL, RegA)
			b.LDRR(RegA, RegH)
			b.ALUR(ALUXor, RegD)
			b.LDRR(RegH, RegA)
		}
		fc.storeVal16(v)
		return nil

	case 4:
		// Push lhs (DE:HL), load rhs into DE:HL, call 32-bit runtime helper.
		fc.loadVal32(v.Args[0])
		b.PUSH(PushDE)
		b.PUSH(PushHL)
		fc.loadVal32(v.Args[1])
		var rt string
		switch v.Op {
		case ir.OpAdd:
			rt = "__z80_add32"
		case ir.OpSub:
			rt = "__z80_sub32"
		case ir.OpAnd:
			rt = "__z80_and32"
		case ir.OpOr:
			rt = "__z80_or32"
		case ir.OpXor:
			rt = "__z80_xor32"
		}
		fc.useRT(rt)
		b.CALLSym(rt) // pops lhs from stack, returns DE:HL
		fc.storeVal32(v)
		return nil
	}
	return fmt.Errorf("z80: unsupported binary op width %d", sz)
}

func (fc *funcCodegen) emitMul(v *ir.Value) error {
	b := fc.b
	sz := z80ValSize(v.Type)
	switch sz {
	case 1, 2:
		lhs, rhs := v.Args[0], v.Args[1]
		if lhs.Op == ir.OpConstInt && rhs.Op != ir.OpConstInt {
			lhs, rhs = rhs, lhs
		}
		if rhs.Op == ir.OpConstInt {
			k := uint16(rhs.AuxInt)
			if sz == 1 {
				k &= 0xFF
			}
			if canEmitMulHLConst(k) {
				fc.loadVal16(lhs)
				fc.emitMulHLConst(k)
				if sz == 1 {
					fc.storeVal8(v, RegL)
				} else {
					fc.storeVal16(v)
				}
				return nil
			}
		}
		fc.loadVal16(v.Args[0])
		b.PUSH(PushHL)
		fc.loadVal16(v.Args[1])
		b.LDRR(RegB, RegH)
		b.LDRR(RegC, RegL)
		b.POP(PushDE)
		fc.useRT("__z80_mul16")
		b.CALLSym("__z80_mul16") // HL = DE * BC
		if sz == 1 {
			fc.storeVal8(v, RegL)
		} else {
			fc.storeVal16(v)
		}
		return nil
	case 4:
		fc.loadVal32(v.Args[0])
		b.PUSH(PushDE)
		b.PUSH(PushHL)
		fc.loadVal32(v.Args[1])
		fc.useRT("__z80_mul32")
		b.CALLSym("__z80_mul32")
		fc.storeVal32(v)
		return nil
	}
	return fmt.Errorf("z80: unsupported mul width %d", sz)
}

func (fc *funcCodegen) emitDivMod(v *ir.Value) error {
	b := fc.b
	sz := z80ValSize(v.Type)
	signed := v.Type.IsSigned()
	isMod := v.Op == ir.OpMod
	switch sz {
	case 1, 2:
		if sz == 1 && signed {
			fc.loadVal8(v.Args[0])
			fc.emitSignExtendAtoHL()
		} else {
			fc.loadVal16(v.Args[0])
		}
		b.PUSH(PushHL)
		if sz == 1 && signed {
			fc.loadVal8(v.Args[1])
			fc.emitSignExtendAtoHL()
		} else {
			fc.loadVal16(v.Args[1])
		}
		b.EXDEHL()    // DE = divisor
		b.POP(PushHL) // HL = dividend
		rt := "__z80_udiv16"
		if signed {
			rt = "__z80_sdiv16"
		}
		fc.useRT(rt)
		b.CALLSym(rt) // HL = quotient, DE = remainder
		if isMod {
			b.EXDEHL()
		}
		if sz == 1 {
			fc.storeVal8(v, RegL)
		} else {
			fc.storeVal16(v)
		}
		return nil

	case 4:
		fc.loadVal32(v.Args[0])
		b.PUSH(PushDE)
		b.PUSH(PushHL)
		fc.loadVal32(v.Args[1])
		var rt string
		switch {
		case !signed && !isMod:
			rt = "__z80_udiv32"
		case !signed && isMod:
			rt = "__z80_umod32"
		case signed && !isMod:
			rt = "__z80_sdiv32"
		default:
			rt = "__z80_smod32"
		}
		fc.useRT(rt)
		b.CALLSym(rt)
		fc.storeVal32(v)
		return nil
	}
	return fmt.Errorf("z80: unsupported div/mod width %d", sz)
}

func (fc *funcCodegen) emitNeg(v *ir.Value) error {
	b := fc.b
	switch z80ValSize(v.Type) {
	case 1:
		fc.loadVal8(v.Args[0])
		b.NEG()
		fc.storeVal8(v, RegA)
	case 2:
		fc.loadVal16(v.Args[0])
		b.EXDEHL()
		b.LD16Imm(RegHL, 0)
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE)
		fc.storeVal16(v)
	case 4:
		fc.loadVal32(v.Args[0])
		fc.useRT("__z80_neg32")
		b.CALLSym("__z80_neg32")
		fc.storeVal32(v)
	}
	return nil
}

func (fc *funcCodegen) emitBitNot(v *ir.Value) error {
	b := fc.b
	switch z80ValSize(v.Type) {
	case 1:
		fc.loadVal8(v.Args[0])
		b.CPL()
		fc.storeVal8(v, RegA)
	case 2:
		fc.loadVal16(v.Args[0])
		b.LDRR(RegA, RegL)
		b.CPL()
		b.LDRR(RegL, RegA)
		b.LDRR(RegA, RegH)
		b.CPL()
		b.LDRR(RegH, RegA)
		fc.storeVal16(v)
	case 4:
		fc.loadVal32(v.Args[0])
		for _, r := range [4]Reg8{RegL, RegH, RegE, RegD} {
			b.LDRR(RegA, r)
			b.CPL()
			b.LDRR(r, RegA)
		}
		fc.storeVal32(v)
	}
	return nil
}

func (fc *funcCodegen) loadShiftCountClamped(cntVal *ir.Value, bitWidth uint8) {
	b := fc.b
	// Determine effective unsigned width across zero-extending OpConvert chains
	// (e.g. U8 -> U32 added by IR shift lowering) while loading cntVal itself so
	// its own register/slot liveness is always respected.
	effVal := cntVal
	for effVal.Op == ir.OpConvert && len(effVal.Args) == 1 &&
		effVal.Args[0].Type != nil && !effVal.Args[0].Type.IsSigned() &&
		z80ValSize(effVal.Args[0].Type) < z80ValSize(effVal.Type) {
		effVal = effVal.Args[0]
	}
	if effVal.Op == ir.OpConstInt {
		c := effVal.AuxInt
		if c >= int64(bitWidth) {
			b.LDRN(RegA, bitWidth)
		} else if c <= 0 {
			b.ALUR(ALUXor, RegA)
		} else {
			b.LDRN(RegA, uint8(c))
		}
		return
	}
	cntSz := z80ValSize(effVal.Type)
	clampLbl := fc.nextLbl("shc_clamp")
	okLbl := fc.nextLbl("shc_ok")
	switch cntSz {
	case 1:
		// 8-bit shift count (0..255): DJNZ loops already saturate counts >= bitWidth
		// without wrapping mod 256.
		fc.loadVal8(cntVal)
	case 2:
		fc.loadVal16(cntVal)
		b.LDRR(RegA, RegH)
		b.ALUR(ALUOr, RegA)
		b.JRCcLabel(CondNZ, clampLbl)
		b.LDRR(RegA, RegL)
		b.ALUN(ALUCp, bitWidth)
		b.JRCcLabel(CondC, okLbl)
		b.Label(clampLbl)
		b.LDRN(RegA, bitWidth)
		b.Label(okLbl)
	default:
		fc.loadVal32(cntVal)
		b.LDRR(RegA, RegD)
		b.ALUR(ALUOr, RegE)
		b.ALUR(ALUOr, RegH)
		b.JRCcLabel(CondNZ, clampLbl)
		b.LDRR(RegA, RegL)
		b.ALUN(ALUCp, bitWidth)
		b.JRCcLabel(CondC, okLbl)
		b.Label(clampLbl)
		b.LDRN(RegA, bitWidth)
		b.Label(okLbl)
	}
}

func (fc *funcCodegen) emitShift(v *ir.Value) error {
	b := fc.b
	sz := z80ValSize(v.Type)
	// Fast constant shifts for 1-byte, 2-byte, and 4-byte values.
	if v.Args[1].Op == ir.OpConstInt {
		cnt := int(v.Args[1].AuxInt)
		if cnt <= 0 {
			switch sz {
			case 1:
				fc.loadVal8(v.Args[0])
				fc.storeVal8(v, RegA)
			case 2:
				fc.loadVal16(v.Args[0])
				fc.storeVal16(v)
			case 4:
				fc.loadVal32(v.Args[0])
				fc.storeVal32(v)
			}
			return nil
		}
		if sz == 4 && cnt >= 32 {
			if v.Op == ir.OpSar {
				fc.loadVal32(v.Args[0])
				b.LDRR(RegA, RegD)
				b.ALUR(ALUAdd, RegA)
				b.ALUR(ALUSbc, RegA)
				b.LDRR(RegD, RegA)
				b.LDRR(RegE, RegA)
				b.LDRR(RegH, RegA)
				b.LDRR(RegL, RegA)
			} else {
				b.LD16Imm(RegHL, 0)
				b.LD16Imm(RegDE, 0)
			}
			fc.storeVal32(v)
			return nil
		}
		if sz == 1 {
			fc.loadVal8(v.Args[0])
			if cnt >= 8 {
				if v.Op == ir.OpSar {
					b.ALUR(ALUAdd, RegA)
					b.ALUR(ALUSbc, RegA)
				} else {
					b.ALUR(ALUXor, RegA)
				}
				fc.storeVal8(v, RegA)
				return nil
			}
			if v.Op == ir.OpShl && cnt >= 5 {
				for i := 0; i < 8-cnt; i++ {
					b.RRCA()
				}
				b.ALUN(ALUAnd, uint8(0xFF<<cnt))
				fc.storeVal8(v, RegA)
				return nil
			}
			if v.Op == ir.OpShr && cnt >= 2 {
				if cnt <= 4 {
					for i := 0; i < cnt; i++ {
						b.RRCA()
					}
				} else {
					for i := 0; i < 8-cnt; i++ {
						b.RLCA()
					}
				}
				b.ALUN(ALUAnd, uint8(0xFF>>cnt))
				fc.storeVal8(v, RegA)
				return nil
			}
			if v.Op == ir.OpShl {
				for i := 0; i < cnt; i++ {
					b.ALUR(ALUAdd, RegA) // ADD A, A (1 B, 4 T vs SLA A 2 B, 8 T)
				}
				fc.storeVal8(v, RegA)
				return nil
			}
			var sop ShiftOp
			switch v.Op {
			case ir.OpShr:
				sop = ShiftSRL
			case ir.OpSar:
				sop = ShiftSRA
			}
			for i := 0; i < cnt; i++ {
				b.Shift(sop, RegA)
			}
			fc.storeVal8(v, RegA)
			return nil
		}
		if sz == 2 {
			if cnt >= 16 {
				if v.Op == ir.OpSar {
					fc.loadVal16(v.Args[0])
					b.LDRR(RegA, RegH)
					b.ALUR(ALUAdd, RegA)
					b.ALUR(ALUSbc, RegA)
					b.LDRR(RegH, RegA)
					b.LDRR(RegL, RegA)
				} else {
					b.LD16Imm(RegHL, 0)
				}
				fc.storeVal16(v)
				return nil
			}
			if v.Op == ir.OpShr && cnt >= 8 && cnt <= 11 {
				fc.loadVal16(v.Args[0])
				if cnt == 8 {
					b.LDRR(RegL, RegH)
					b.LDRN(RegH, 0)
				} else {
					b.LDRR(RegA, RegH)
					for i := 8; i < cnt; i++ {
						b.Shift(ShiftSRL, RegA)
					}
					b.LDRR(RegL, RegA)
					b.LDRN(RegH, 0)
				}
				fc.storeVal16(v)
				return nil
			}
			if v.Op == ir.OpShl && cnt >= 8 && cnt <= 11 {
				fc.loadVal16(v.Args[0])
				if cnt == 8 {
					b.LDRR(RegH, RegL)
					b.LDRN(RegL, 0)
				} else {
					b.LDRR(RegA, RegL)
					for i := 8; i < cnt; i++ {
						b.ALUR(ALUAdd, RegA)
					}
					b.LDRR(RegH, RegA)
					b.LDRN(RegL, 0)
				}
				fc.storeVal16(v)
				return nil
			}
			if v.Op == ir.OpShl && cnt <= 7 {
				fc.loadVal16(v.Args[0])
				for i := 0; i < cnt; i++ {
					b.ADDHL(RegHL)
				}
				fc.storeVal16(v)
				return nil
			}
			if cnt <= 4 {
				fc.loadVal16(v.Args[0])
				for i := 0; i < cnt; i++ {
					switch v.Op {
					case ir.OpShl:
						b.ADDHL(RegHL)
					case ir.OpShr:
						b.Shift(ShiftSRL, RegH)
						b.Shift(ShiftRR, RegL)
					case ir.OpSar:
						b.Shift(ShiftSRA, RegH)
						b.Shift(ShiftRR, RegL)
					}
				}
				fc.storeVal16(v)
				return nil
			}
		}
	}

	switch sz {
	case 1:
		fc.loadShiftCountClamped(v.Args[1], 8)
		b.LDRR(RegB, RegA)
		fc.loadVal8(v.Args[0])
		done := fc.nextLbl("sh8_done")
		loop := fc.nextLbl("sh8_loop")
		b.LDRR(RegC, RegA)
		b.LDRR(RegA, RegB)
		b.ALUR(ALUOr, RegA)
		b.JRCcLabel(CondZ, done)
		b.LDRR(RegA, RegC)
		var sop ShiftOp
		switch v.Op {
		case ir.OpShl:
			sop = ShiftSLA
		case ir.OpShr:
			sop = ShiftSRL
		case ir.OpSar:
			sop = ShiftSRA
		}
		b.Label(loop)
		b.Shift(sop, RegA)
		b.DJNZLabel(loop)
		b.LDRR(RegC, RegA)
		b.Label(done)
		fc.storeVal8(v, RegC)
		return nil

	case 2:
		fc.loadShiftCountClamped(v.Args[1], 16)
		b.PUSH(PushAF)
		fc.loadVal16(v.Args[0])
		b.POP(PushAF)
		b.LDRR(RegB, RegA)
		var rt string
		switch v.Op {
		case ir.OpShl:
			rt = "__z80_shl16"
		case ir.OpShr:
			rt = "__z80_shr16"
		case ir.OpSar:
			rt = "__z80_sar16"
		}
		fc.useRT(rt)
		b.CALLSym(rt)
		fc.storeVal16(v)
		return nil

	case 4:
		fc.loadShiftCountClamped(v.Args[1], 32)
		b.PUSH(PushAF)
		fc.loadVal32(v.Args[0])
		b.POP(PushAF)
		b.LDRR(RegB, RegA)
		var rt string
		switch v.Op {
		case ir.OpShl:
			rt = "__z80_shl32"
		case ir.OpShr:
			rt = "__z80_shr32"
		case ir.OpSar:
			rt = "__z80_sar32"
		}
		fc.useRT(rt)
		b.CALLSym(rt)
		fc.storeVal32(v)
		return nil
	}
	return fmt.Errorf("z80: unsupported shift width %d", sz)
}

func invertCond(c Cond) Cond {
	return c ^ 1
}

// emitCmpFlags emits the Z80 comparison for OpCmp v and returns the Z80 Cond that is true when v is true.
func (fc *funcCodegen) emitCmpFlags(v *ir.Value) (Cond, error) {
	b := fc.b
	a0, a1 := v.Args[0], v.Args[1]
	sz := z80ValSize(a0.Type)
	cond := v.AuxCond

	signed := false
	switch cond {
	case ir.CondLT, ir.CondLE, ir.CondGT, ir.CondGE:
		signed = true
	}

	// Fast signed comparison with 0: bit 7 -> Carry via ADD A, A (saves 3 B on 8-bit, 8 B on 16-bit!).
	if signed && a1.Op == ir.OpConstInt && a1.AuxInt == 0 {
		if sz == 1 && (cond == ir.CondLT || cond == ir.CondGE) {
			fc.loadVal8(a0)
			b.ALUR(ALUAdd, RegA)
			if cond == ir.CondLT {
				return CondC, nil
			}
			return CondNC, nil
		}
		if sz == 2 && (cond == ir.CondLT || cond == ir.CondGE) {
			fc.loadVal16(a0)
			b.LDRR(RegA, RegH)
			b.ALUR(ALUAdd, RegA)
			if cond == ir.CondLT {
				return CondC, nil
			}
			return CondNC, nil
		}
	}

	// Fold 8-bit/16-bit x > k / x <= k into x >= k+1 / x < k+1 so we avoid swapping operands!
	// Unsigned x > 0 / x >= 1 <=> x != 0 (OR A; NZ) and x <= 0 / x < 1 <=> x == 0 (OR A; Z).
	if a1.Op == ir.OpConstInt {
		if sz == 1 && !signed {
			imm := uint8(a1.AuxInt)
			if (cond == ir.CondUGT && imm == 0) || (cond == ir.CondUGE && imm == 1) {
				fc.loadVal8(a0)
				b.ALUR(ALUOr, RegA)
				return CondNZ, nil
			}
			if (cond == ir.CondULE && imm == 0) || (cond == ir.CondULT && imm == 1) {
				fc.loadVal8(a0)
				b.ALUR(ALUOr, RegA)
				return CondZ, nil
			}
			if cond == ir.CondUGT && imm < 255 {
				fc.loadVal8(a0)
				b.ALUN(ALUCp, imm+1)
				return CondNC, nil
			}
			if cond == ir.CondULE && imm < 255 {
				fc.loadVal8(a0)
				b.ALUN(ALUCp, imm+1)
				return CondC, nil
			}
		}
		if sz == 1 && signed {
			imm := int8(a1.AuxInt)
			if cond == ir.CondGT && imm < 127 {
				fc.loadVal8(a0)
				b.ALUN(ALUXor, 0x80)
				b.ALUN(ALUCp, uint8(imm+1)^0x80)
				return CondNC, nil
			}
			if cond == ir.CondLE && imm < 127 {
				fc.loadVal8(a0)
				b.ALUN(ALUXor, 0x80)
				b.ALUN(ALUCp, uint8(imm+1)^0x80)
				return CondC, nil
			}
		}
		if sz == 2 && !signed {
			imm := uint16(a1.AuxInt)
			if (cond == ir.CondUGT && imm == 0) || (cond == ir.CondUGE && imm == 1) {
				fc.loadVal16(a0)
				b.LDRR(RegA, RegH)
				b.ALUR(ALUOr, RegL)
				return CondNZ, nil
			}
			if (cond == ir.CondULE && imm == 0) || (cond == ir.CondULT && imm == 1) {
				fc.loadVal16(a0)
				b.LDRR(RegA, RegH)
				b.ALUR(ALUOr, RegL)
				return CondZ, nil
			}
			if cond == ir.CondUGT && imm < 0xFFFF {
				fc.loadVal16(a0)
				b.LD16Imm(RegDE, imm+1)
				b.ALUR(ALUOr, RegA)
				b.SBCHL(RegDE)
				return CondNC, nil
			}
			if cond == ir.CondULE && imm < 0xFFFF {
				fc.loadVal16(a0)
				b.LD16Imm(RegDE, imm+1)
				b.ALUR(ALUOr, RegA)
				b.SBCHL(RegDE)
				return CondC, nil
			}
		}
		if sz == 2 && signed {
			imm := int16(a1.AuxInt)
			if cond == ir.CondGT && imm < 32767 {
				fc.loadVal16(a0)
				b.LDRR(RegA, RegH)
				b.ALUN(ALUXor, 0x80)
				b.LDRR(RegH, RegA)
				b.LD16Imm(RegDE, uint16(imm+1)^0x8000)
				b.ALUR(ALUOr, RegA)
				b.SBCHL(RegDE)
				return CondNC, nil
			}
			if cond == ir.CondLE && imm < 32767 {
				fc.loadVal16(a0)
				b.LDRR(RegA, RegH)
				b.ALUN(ALUXor, 0x80)
				b.LDRR(RegH, RegA)
				b.LD16Imm(RegDE, uint16(imm+1)^0x8000)
				b.ALUR(ALUOr, RegA)
				b.SBCHL(RegDE)
				return CondC, nil
			}
		}
	}

	swap := cond == ir.CondGT || cond == ir.CondUGT || cond == ir.CondLE || cond == ir.CondULE
	if swap {
		a0, a1 = a1, a0
	}
	var wantTrue Cond
	switch cond {
	case ir.CondEQ:
		wantTrue = CondZ
	case ir.CondNE:
		wantTrue = CondNZ
	case ir.CondLT, ir.CondULT, ir.CondGT, ir.CondUGT:
		wantTrue = CondC
	case ir.CondGE, ir.CondUGE, ir.CondLE, ir.CondULE:
		wantTrue = CondNC
	default:
		return 0, fmt.Errorf("z80: unsupported cmp cond %v", cond)
	}

	switch sz {
	case 1:
		if (cond == ir.CondEQ || cond == ir.CondNE) && a1.Op != ir.OpConstInt {
			_, _, a0Remat := fc.unwrapRematGlobalLoad(a0)
			_, _, a1Remat := fc.unwrapRematGlobalLoad(a1)
			if fc.hasForwarded(a1) && !fc.hasForwarded(a0) &&
				((fc.fastNearSlot(fc.unwrapSameWidthConv(a0)) && !fc.forwarded[a0.ID]) || a0Remat) {
				a0, a1 = a1, a0
			} else if !fc.hasForwarded(a0) && !fc.hasForwarded(a1) && a0Remat && !a1Remat {
				a0, a1 = a1, a0
			}
		}
		if a1.Op == ir.OpConstInt {
			imm := uint8(a1.AuxInt)
			fc.loadVal8(a0)
			if signed {
				b.ALUN(ALUXor, 0x80)
				imm ^= 0x80
			}
			if imm == 0 && (wantTrue == CondZ || wantTrue == CondNZ) {
				b.ALUR(ALUOr, RegA)
			} else {
				b.ALUN(ALUCp, imm)
			}
			return wantTrue, nil
		}
		if !signed {
			if sym, addend, ok := fc.unwrapRematGlobalLoad(a1); ok {
				fc.loadVal8(a0)
				b.LD16Sym(RegHL, sym, addend)
				b.ALUR(ALUCp, RegIndHL)
				return wantTrue, nil
			}
		}
		a1U := fc.unwrapSameWidthConv(a1)
		if !signed && !fc.forwarded[a1U.ID] {
			if r, ok := fc.valReg(a1U); ok {
				fc.loadVal8(a0)
				b.ALUR(ALUCp, r)
				return wantTrue, nil
			}
		}
		if !signed && fc.fastNearSlot(a1U) && !fc.forwarded[a1U.ID] && a1U.Op != ir.OpConstInt {
			fc.loadVal8(a0)
			if a1U.Op == ir.OpParam {
				b.ALUIX(ALUCp, int8(fc.paramOff[int(a1U.AuxInt)]))
			} else {
				b.ALUIX(ALUCp, int8(fc.valOff[a1U.ID]))
			}
			return wantTrue, nil
		}
		fc.loadVal8(a1)
		if signed {
			b.ALUN(ALUXor, 0x80)
		}
		if fc.isRegSafeLoad8(a0) {
			b.LDRR(RegD, RegA)
			fc.loadVal8(a0)
			if signed {
				b.ALUN(ALUXor, 0x80)
			}
			b.ALUR(ALUCp, RegD)
		} else {
			b.PUSH(PushAF)
			fc.loadVal8(a0)
			if signed {
				b.ALUN(ALUXor, 0x80)
			}
			b.POP(PushDE) // D = saved a1 (A), preserves A and BC
			b.ALUR(ALUCp, RegD)
		}
	case 2:
		if (cond == ir.CondEQ || cond == ir.CondNE) && a1.Op != ir.OpConstInt {
			_, _, a0Remat := fc.unwrapRematGlobalLoad(a0)
			_, _, a1Remat := fc.unwrapRematGlobalLoad(a1)
			if fc.hasForwarded(a1) && !fc.hasForwarded(a0) {
				a0, a1 = a1, a0
			} else if !fc.hasForwarded(a0) && !fc.hasForwarded(a1) && a0Remat && !a1Remat {
				a0, a1 = a1, a0
			}
		}
		if !signed && a1.Op == ir.OpConstInt && uint16(a1.AuxInt) == 0 && (wantTrue == CondZ || wantTrue == CondNZ) {
			fc.loadVal16(a0)
			b.LDRR(RegA, RegH)
			b.ALUR(ALUOr, RegL)
			return wantTrue, nil
		}
		fc.loadVal16(a0)
		if signed {
			b.LDRR(RegA, RegH)
			b.ALUN(ALUXor, 0x80)
			b.LDRR(RegH, RegA)
		}
		if a1.Op == ir.OpConstInt {
			imm := uint16(a1.AuxInt)
			if signed {
				imm ^= 0x8000
			}
			b.LD16Imm(RegDE, imm)
		} else if !signed && fc.isRegBC(fc.unwrapSameWidthConv(a1)) {
			b.ALUR(ALUOr, RegA)
			b.SBCHL(RegBC)
			return wantTrue, nil
		} else if !signed && fc.canLoad16ToDE(a1) {
			fc.loadVal16ToDE(a1)
		} else {
			b.PUSH(PushHL)
			fc.loadVal16(a1)
			if signed {
				b.LDRR(RegA, RegH)
				b.ALUN(ALUXor, 0x80)
				b.LDRR(RegH, RegA)
			}
			b.EXDEHL()
			b.POP(PushHL)
		}
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE)
	case 4:
		fc.loadVal32(a0)
		if signed {
			b.LDRR(RegA, RegD)
			b.ALUN(ALUXor, 0x80)
			b.LDRR(RegD, RegA)
		}
		b.PUSH(PushDE)
		b.PUSH(PushHL)
		fc.loadVal32(a1)
		if signed {
			b.LDRR(RegA, RegD)
			b.ALUN(ALUXor, 0x80)
			b.LDRR(RegD, RegA)
		}
		fc.useRT("__z80_cmp32u")
		b.CALLSym("__z80_cmp32u")
	default:
		return 0, fmt.Errorf("z80: unsupported cmp width %d", sz)
	}
	return wantTrue, nil
}

func (fc *funcCodegen) emitCmp(v *ir.Value) error {
	b := fc.b
	wantTrue, err := fc.emitCmpFlags(v)
	if err != nil {
		return err
	}
	b.LDRN(RegA, 1)
	done := fc.nextLbl("cmp_done")
	b.JRCcLabel(wantTrue, done)
	b.ALUR(ALUXor, RegA)
	b.Label(done)
	fc.storeVal8(v, RegA)
	return nil
}

func (fc *funcCodegen) emitSignExtendAtoHL() {
	b := fc.b
	b.LDRR(RegL, RegA)
	b.ALUR(ALUAdd, RegA) // bit 7 -> Carry
	b.ALUR(ALUSbc, RegA) // A = 0xFF if C else 0x00
	b.LDRR(RegH, RegA)
}

func (fc *funcCodegen) emitConvert(v *ir.Value) error {
	b := fc.b
	src := v.Args[0]
	srcSz := z80ValSize(src.Type)
	dstSz := z80ValSize(v.Type)
	srcSigned := src.Type.IsSigned()

	switch dstSz {
	case 1:
		switch srcSz {
		case 1:
			fc.loadVal8(src)
			if v.Type.Kind == ir.TypeBool {
				done := fc.nextLbl("bconv")
				b.ALUR(ALUOr, RegA)
				b.JRCcLabel(CondZ, done)
				b.LDRN(RegA, 1)
				b.Label(done)
			}
			fc.storeVal8(v, RegA)
		case 2:
			fc.loadVal16(src)
			fc.storeVal8(v, RegL)
		case 4:
			fc.loadVal32(src)
			fc.storeVal8(v, RegL)
		}
	case 2:
		switch srcSz {
		case 1:
			fc.loadVal8(src)
			if srcSigned {
				fc.emitSignExtendAtoHL()
			} else {
				b.LDRR(RegL, RegA)
				b.LDRN(RegH, 0)
			}
			fc.storeVal16(v)
		case 2:
			fc.loadVal16(src)
			fc.storeVal16(v)
		case 4:
			fc.loadVal32(src)
			fc.storeVal16(v)
		}
	case 4:
		switch srcSz {
		case 1:
			fc.loadVal8(src)
			if srcSigned {
				fc.emitSignExtendAtoHL()
				b.LDRR(RegD, RegH)
				b.LDRR(RegE, RegH)
			} else {
				b.LDRR(RegL, RegA)
				b.LDRN(RegH, 0)
				b.LD16Imm(RegDE, 0)
			}
			fc.storeVal32(v)
		case 2:
			fc.loadVal16(src)
			if srcSigned {
				b.LDRR(RegA, RegH)
				b.ALUR(ALUAdd, RegA)
				b.ALUR(ALUSbc, RegA)
				b.LDRR(RegD, RegA)
				b.LDRR(RegE, RegA)
			} else {
				b.LD16Imm(RegDE, 0)
			}
			fc.storeVal32(v)
		case 4:
			fc.loadVal32(src)
			fc.storeVal32(v)
		}
	}
	return nil
}

func (fc *funcCodegen) tryEmitHWIntrinsic(v *ir.Value) bool {
	b := fc.b
	name := z80HWIntrinsic(v.AuxSymbol)
	if name == "" {
		return false
	}
	args := v.Args
	switch name {
	case "PSGWrite":
		if len(args) != 1 {
			return false
		}
		fc.loadVal8(args[0])
		b.LDIndImmA(0x7F11)
		return true

	case "SetDataBank":
		if len(args) != 1 {
			return false
		}
		fc.loadVal16(args[0])
		fc.useRT("__z80_set_bank")
		b.CALLSym("__z80_set_bank")
		return true

	case "Read8":
		if len(args) != 1 {
			return false
		}
		if args[0].Op == ir.OpConstInt {
			b.LDAIndImm(uint16(args[0].AuxInt))
		} else {
			fc.loadVal16(args[0])
			b.LDRR(RegA, RegIndHL)
		}
		fc.storeVal8(v, RegA)
		return true

	case "ReadData8":
		if len(args) != 1 {
			return false
		}
		if args[0].Op == ir.OpConstInt {
			b.LDAIndImm(0x8000 | (uint16(args[0].AuxInt) & 0x7FFF))
		} else {
			fc.loadVal16(args[0])
			b.SET(7, RegH) // 0x8000 | (off & 0x7FFF)
			b.LDRR(RegA, RegIndHL)
		}
		fc.storeVal8(v, RegA)
		return true

	case "ReadData16":
		if len(args) != 1 {
			return false
		}
		if args[0].Op == ir.OpConstInt {
			b.LDHLIndImm(0x8000 | (uint16(args[0].AuxInt) & 0x7FFF))
		} else {
			fc.loadVal16(args[0])
			b.SET(7, RegH) // 0x8000 | (off & 0x7FFF)
			b.LDRR(RegE, RegIndHL)
			b.INC16(RegHL)
			b.LDRR(RegD, RegIndHL)
			b.EXDEHL()
		}
		fc.storeVal16(v)
		return true

	case "YMStatus":
		if len(args) != 0 {
			return false
		}
		b.LDAIndImm(0x4000)
		fc.storeVal8(v, RegA)
		return true

	case "PendingCmd":
		if len(args) != 0 {
			return false
		}
		b.LDAIndImm(0x1F00)
		fc.storeVal8(v, RegA)
		return true

	case "CmdArg":
		if len(args) != 0 {
			return false
		}
		b.LDAIndImm(0x1F01)
		fc.storeVal8(v, RegA)
		return true

	case "AckCmd":
		if len(args) != 1 {
			return false
		}
		fc.loadVal8(args[0])
		b.LDIndImmA(0x1F02)
		b.ALUR(ALUXor, RegA)
		b.LDIndImmA(0x1F00)
		return true

	case "BoundDataOffset":
		if len(args) != 0 {
			return false
		}
		b.LDHLIndImm(0x1F04)
		b.RES(7, RegH)
		fc.storeVal16(v)
		return true

	case "BoundDataBank":
		if len(args) != 0 {
			return false
		}
		// 0x1F05 = b1, 0x1F06 = b2 -> result = ((b1 >> 7) & 1) | (b2 << 1).
		b.LDHLIndImm(0x1F05)
		b.ADDHL(RegHL) // H = ((b1>>7)&1) | ((b2&0x7F)<<1), C = b2>>7
		b.LDRR(RegL, RegH)
		b.LDRN(RegA, 0)
		b.RLA()
		b.LDRR(RegH, RegA)
		fc.storeVal16(v)
		return true

	case "LoadByte":
		if len(args) != 1 {
			return false
		}
		if args[0].Op == ir.OpConstInt {
			b.LDAIndImm(0x1F00 + uint16(uint8(args[0].AuxInt)))
		} else {
			fc.loadVal8(args[0])
			b.LDRR(RegL, RegA)
			b.LDRN(RegH, 0x1F)
			b.LDRR(RegA, RegIndHL)
		}
		fc.storeVal8(v, RegA)
		return true

	case "StoreByte":
		if len(args) != 2 {
			return false
		}
		if args[0].Op == ir.OpConstInt {
			fc.loadVal8(args[1])
			b.LDIndImmA(0x1F00 + uint16(uint8(args[0].AuxInt)))
			return true
		}
		if fc.hasForwarded(args[1]) {
			b.LDRR(RegE, RegA)
			fc.loadVal8(args[0])
			b.LDRR(RegL, RegA)
			b.LDRN(RegH, 0x1F)
			b.LDRR(RegIndHL, RegE)
			return true
		}
		fc.loadVal8(args[0])
		b.LDRR(RegL, RegA)
		b.LDRN(RegH, 0x1F)
		if args[1].Op == ir.OpConstInt {
			b.LDRN(RegIndHL, uint8(args[1].AuxInt))
			return true
		}
		if fc.fastNearSlot(args[1]) {
			fc.loadVal8(args[1])
			b.LDRR(RegIndHL, RegA)
			return true
		}
		b.PUSH(PushHL)
		fc.loadVal8(args[1])
		b.POP(PushHL)
		b.LDRR(RegIndHL, RegA)
		return true

	case "YMWriteOpRun":
		if len(args) != 4 {
			return false
		}
		// args: part (u8), startReg (u8), count (u8), dataOff (u16)
		// __z80_ym_op_run ABI: A=part, D=startReg, E=count, HL=dataOff (preserves BC).
		partArg, regArg, cntArg, offArg := args[0], args[1], args[2], args[3]
		lateOff := offArg.Op == ir.OpConstInt || fc.isRegBC(offArg) ||
			func() bool { _, _, ok := fc.unwrapRematGlobalLoad(offArg); return ok }()
		if !lateOff {
			fc.loadVal16(offArg)
			b.PUSH(PushHL)
		}
		switch {
		case regArg.Op == ir.OpConstInt && cntArg.Op == ir.OpConstInt:
			b.LD16Imm(RegDE, (uint16(uint8(regArg.AuxInt))<<8)|uint16(uint8(cntArg.AuxInt)))
		case cntArg.Op == ir.OpConstInt:
			fc.loadVal8(regArg)
			b.LDRR(RegD, RegA)
			b.LDRN(RegE, uint8(cntArg.AuxInt))
		case regArg.Op == ir.OpConstInt:
			fc.loadVal8(cntArg)
			b.LDRR(RegE, RegA)
			b.LDRN(RegD, uint8(regArg.AuxInt))
		default:
			fc.loadVal8(regArg)
			b.PUSH(PushAF)
			fc.loadVal8(cntArg)
			b.LDRR(RegE, RegA)
			b.POP(PushAF)
			b.LDRR(RegD, RegA)
		}
		if fc.isRegSafeLoad8(partArg) {
			fc.loadVal8(partArg)
		} else {
			b.PUSH(PushDE)
			fc.loadVal8(partArg)
			b.POP(PushDE)
		}
		if lateOff {
			fc.loadVal16(offArg)
		} else {
			b.POP(PushHL)
		}
		fc.useRT("__z80_ym_op_run")
		b.CALLSym("__z80_ym_op_run")
		return true

	case "YMWriteFill":
		if len(args) != 5 {
			return false
		}
		// args: part (u8), startReg (u8), step (u8), count (u8), val (u8)
		// __z80_ym_fill ABI: A=part, D=startReg, E=count, H=step, L=val (preserves BC).
		partArg, regArg, stepArg, cntArg, valArg := args[0], args[1], args[2], args[3], args[4]
		constHL := stepArg.Op == ir.OpConstInt && valArg.Op == ir.OpConstInt
		if !constHL {
			fc.loadVal8(stepArg)
			b.PUSH(PushAF)
			fc.loadVal8(valArg)
			b.LDRR(RegL, RegA)
			b.POP(PushAF)
			b.LDRR(RegH, RegA)
			b.PUSH(PushHL)
		}
		switch {
		case regArg.Op == ir.OpConstInt && cntArg.Op == ir.OpConstInt:
			b.LD16Imm(RegDE, (uint16(uint8(regArg.AuxInt))<<8)|uint16(uint8(cntArg.AuxInt)))
		case cntArg.Op == ir.OpConstInt:
			fc.loadVal8(regArg)
			b.LDRR(RegD, RegA)
			b.LDRN(RegE, uint8(cntArg.AuxInt))
		case regArg.Op == ir.OpConstInt:
			fc.loadVal8(cntArg)
			b.LDRR(RegE, RegA)
			b.LDRN(RegD, uint8(regArg.AuxInt))
		default:
			fc.loadVal8(regArg)
			b.PUSH(PushAF)
			fc.loadVal8(cntArg)
			b.LDRR(RegE, RegA)
			b.POP(PushAF)
			b.LDRR(RegD, RegA)
		}
		if fc.isRegSafeLoad8(partArg) {
			fc.loadVal8(partArg)
		} else {
			b.PUSH(PushDE)
			fc.loadVal8(partArg)
			b.POP(PushDE)
		}
		if constHL {
			b.LD16Imm(RegHL, (uint16(uint8(stepArg.AuxInt))<<8)|uint16(uint8(valArg.AuxInt)))
		} else {
			b.POP(PushHL)
		}
		fc.useRT("__z80_ym_fill")
		b.CALLSym("__z80_ym_fill")
		return true

	case "YMWrite":
		if len(args) != 3 {
			return false
		}
		partArg, regArg, valArg := args[0], args[1], args[2]
		loadNearOrReg8 := func(arg *ir.Value, dst Reg8) {
			if arg.Op == ir.OpConstInt {
				b.LDRN(dst, uint8(arg.AuxInt))
				return
			}
			if r, ok := fc.valReg(arg); ok {
				if r != dst {
					b.LDRR(dst, r)
				}
				return
			}
			if arg.Op == ir.OpParam {
				b.LDRIX(dst, int8(fc.paramOff[int(arg.AuxInt)]))
				return
			}
			b.LDRIX(dst, int8(fc.valOff[arg.ID]))
		}
		var hasFwd func(arg *ir.Value) bool
		hasFwd = func(arg *ir.Value) bool {
			if arg == nil {
				return false
			}
			if fc.forwarded[arg.ID] {
				return true
			}
			if fc.valRemat[arg.ID] {
				for _, sub := range arg.Args {
					if hasFwd(sub) {
						return true
					}
				}
			}
			return false
		}
		// Load D = regAddr, E = val without clobbering each other or a forwarded A/HL arg.
		switch {
		case regArg.Op == ir.OpConstInt && valArg.Op == ir.OpConstInt:
			b.LD16Imm(RegDE, (uint16(uint8(regArg.AuxInt))<<8)|uint16(uint8(valArg.AuxInt)))
		case regArg.Op == ir.OpConstInt:
			fc.loadVal8(valArg)
			b.LDRR(RegE, RegA)
			b.LDRN(RegD, uint8(regArg.AuxInt))
		case valArg.Op == ir.OpConstInt:
			fc.loadVal8(regArg)
			b.LDRR(RegD, RegA)
			b.LDRN(RegE, uint8(valArg.AuxInt))
		case hasFwd(valArg):
			fc.loadVal8(valArg)
			b.LDRR(RegE, RegA)
			if fc.fastNearSlot(regArg) && !fc.forwarded[regArg.ID] {
				loadNearOrReg8(regArg, RegD)
			} else {
				b.PUSH(PushDE)
				fc.loadVal8(regArg)
				b.POP(PushDE)
				b.LDRR(RegD, RegA)
			}
		case fc.fastNearSlot(valArg) && !fc.forwarded[valArg.ID]:
			fc.loadVal8(regArg)
			b.LDRR(RegD, RegA)
			loadNearOrReg8(valArg, RegE)
		case fc.fastNearSlot(regArg) && !fc.forwarded[regArg.ID] && !hasFwd(regArg):
			fc.loadVal8(valArg)
			b.LDRR(RegE, RegA)
			loadNearOrReg8(regArg, RegD)
		case fc.isRegSafeLoad8(valArg) && !hasFwd(valArg):
			fc.loadVal8(regArg)
			b.LDRR(RegD, RegA)
			fc.loadVal8(valArg)
			b.LDRR(RegE, RegA)
		case fc.isRegSafeLoad8(regArg) && !hasFwd(regArg):
			fc.loadVal8(valArg)
			b.LDRR(RegE, RegA)
			fc.loadVal8(regArg)
			b.LDRR(RegD, RegA)
		default:
			fc.loadVal8(regArg)
			b.PUSH(PushAF)
			fc.loadVal8(valArg)
			b.LDRR(RegE, RegA)
			b.POP(PushAF)
			b.LDRR(RegD, RegA)
		}
		if partArg.Op == ir.OpConstInt {
			fc.useRT("__z80_ym_write_t")
			if (partArg.AuxInt & 1) == 0 {
				fc.useRT("__z80_ym_write0")
				b.CALLSym("__z80_ym_write0")
			} else {
				fc.useRT("__z80_ym_write1")
				b.CALLSym("__z80_ym_write1")
			}
			return true
		}
		if fc.isRegSafeLoad8(partArg) {
			fc.loadVal8(partArg)
		} else {
			b.PUSH(PushDE)
			fc.loadVal8(partArg)
			b.POP(PushDE)
		}
		fc.useRT("__z80_ym_write_t")
		fc.useRT("__z80_ym_write_d")
		b.CALLSym("__z80_ym_write_d")
		return true
	}
	return false
}

// isRegSafeLoad8 reports whether loadVal8(v) preserves DE and HL (never emits address math).
func (fc *funcCodegen) isRegSafeLoad8(v *ir.Value) bool {
	if v == nil {
		return false
	}
	if v.Op == ir.OpConstInt || fc.fastNearSlot(v) {
		return true
	}
	if fc.valRemat[v.ID] {
		switch v.Op {
		case ir.OpLoad:
			_, _, ok := constGlobalAddr(v.Args[0])
			return ok
		case ir.OpAnd, ir.OpOr, ir.OpXor, ir.OpShr, ir.OpShl:
			return len(v.Args) == 2 && v.Args[1].Op == ir.OpConstInt && fc.isRegSafeLoad8(v.Args[0])
		case ir.OpConvert:
			if len(v.Args) == 1 && z80ValSize(v.Type) == 1 {
				src := v.Args[0]
				if src.Op == ir.OpShr && fc.valRemat[src.ID] && len(src.Args) == 2 &&
					src.Args[1].Op == ir.OpConstInt && src.Args[1].AuxInt == 8 && z80ValSize(src.Args[0].Type) == 2 {
					s0 := fc.unwrapSameWidthConv(src.Args[0])
					if fc.forwarded[s0.ID] {
						return false
					}
					if fc.isRegBC(s0) || s0.Op == ir.OpConstInt {
						return true
					}
					if _, _, ok := fc.unwrapRematGlobalLoad(s0); ok {
						return true
					}
					if s0.Op == ir.OpParam {
						off := fc.paramOff[int(s0.AuxInt)]
						return off >= -128 && off+1 <= 127
					}
					if !fc.valRemat[s0.ID] {
						off := fc.valOff[s0.ID]
						return off >= -128 && off+1 <= 127
					}
					return false
				}
				switch z80ValSize(src.Type) {
				case 1:
					return fc.isRegSafeLoad8(src)
				case 2:
					srcU := fc.unwrapSameWidthConv(src)
					if fc.forwarded[srcU.ID] {
						return false
					}
					if fc.isRegBC(srcU) || srcU.Op == ir.OpConstInt {
						return true
					}
					if _, _, ok := fc.unwrapRematGlobalLoad(srcU); ok {
						return true
					}
					if srcU.Op == ir.OpParam {
						off := fc.paramOff[int(srcU.AuxInt)]
						return off >= -128 && off <= 127
					}
					if !fc.valRemat[srcU.ID] {
						off := fc.valOff[srcU.ID]
						return off >= -128 && off <= 127
					}
				}
			}
		}
	}
	return false
}

// loadPreservesDE reports whether loading v at width sz via loadVal8/loadVal16
// is guaranteed not to clobber DE/E.
func (fc *funcCodegen) loadPreservesDE(v *ir.Value, sz int) bool {
	if v == nil || fc.hasForwarded(v) {
		return false
	}
	u := fc.unwrapSameWidthConv(v)
	if sz == 1 {
		if fc.fastNearSlot(u) {
			return true
		}
		if _, _, ok := fc.unwrapRematGlobalLoad(v); ok {
			return true
		}
		if fc.valRemat[v.ID] {
			switch v.Op {
			case ir.OpAnd, ir.OpOr, ir.OpXor, ir.OpShr, ir.OpShl:
				if len(v.Args) == 2 && v.Args[1].Op == ir.OpConstInt {
					return fc.loadPreservesDE(v.Args[0], 1)
				}
			case ir.OpConvert:
				if len(v.Args) == 1 {
					src := v.Args[0]
					if src.Op == ir.OpShr && fc.valRemat[src.ID] && len(src.Args) == 2 &&
						src.Args[1].Op == ir.OpConstInt && src.Args[1].AuxInt == 8 && z80ValSize(src.Args[0].Type) == 2 {
						return fc.loadPreservesDE(src.Args[0], 2)
					}
					if z80ValSize(src.Type) == 1 {
						return fc.loadPreservesDE(src, 1)
					}
				}
			}
		}
		return false
	}
	if sz == 2 {
		if _, _, ok := constGlobalAddr(u); ok {
			return true
		}
		if fc.isRegBC(u) {
			return true
		}
		switch u.Op {
		case ir.OpConstInt, ir.OpAddrGlobal, ir.OpAddrFunc:
			return true
		case ir.OpLoad:
			if fc.valRemat[u.ID] {
				if z80ValSize(u.Type) == 2 {
					_, _, ok := constGlobalAddr(u.Args[0])
					return ok
				}
				return false
			}
		case ir.OpParam:
			off := fc.paramOff[int(u.AuxInt)]
			return z80ValSize(u.Type) == 2 && off >= -128 && off+1 <= 127
		}
		if !fc.valRemat[u.ID] && z80ValSize(u.Type) == 2 {
			off := fc.valOff[u.ID]
			return off >= -128 && off+1 <= 127
		}
	}
	return false
}

func (fc *funcCodegen) emitCall(v *ir.Value, indirect bool) error {
	if !indirect && fc.tryEmitHWIntrinsic(v) {
		return nil
	}
	b := fc.b
	args := v.Args
	var fnVal *ir.Value
	var paramTypes []*ir.Type
	if indirect {
		fnVal = args[0]
		args = args[1:]
		if fnVal.Type != nil {
			paramTypes = fnVal.Type.Params
		}
	} else if callee := fc.unitFuncs[v.AuxSymbol]; callee != nil {
		paramTypes = make([]*ir.Type, len(callee.Params))
		for i, p := range callee.Params {
			paramTypes[i] = p.Type
		}
	}

	if !indirect && fc.fastCall[v.AuxSymbol] {
		// Fastcall register-passing ABI: arg0 in A (1B) / HL (2B), arg1 in E (1B) / DE (2B).
		if len(args) == 1 {
			if z80ValSize(args[0].Type) == 1 {
				fc.loadVal8(args[0])
			} else {
				fc.loadVal16(args[0])
			}
		} else if len(args) == 2 {
			// Load arg0 first (in case arg0 is forwarded in A/HL!), save if arg1 could clobber it.
			sz0 := z80ValSize(args[0].Type)
			sz1 := z80ValSize(args[1].Type)
			if args[1].Op == ir.OpConstInt {
				if sz0 == 1 {
					fc.loadVal8(args[0])
				} else {
					fc.loadVal16(args[0])
				}
				if sz1 == 1 {
					b.LDRN(RegE, uint8(args[1].AuxInt))
				} else {
					b.LD16Imm(RegDE, uint16(args[1].AuxInt))
				}
			} else if args[0].Op == ir.OpConstInt {
				if sz1 == 1 {
					fc.loadVal8(args[1])
					b.LDRR(RegE, RegA)
				} else {
					fc.loadVal16(args[1])
					b.EXDEHL()
				}
				if sz0 == 1 {
					b.LDRN(RegA, uint8(args[0].AuxInt))
				} else {
					b.LD16Imm(RegHL, uint16(args[0].AuxInt))
				}
			} else if fc.hasForwarded(args[1]) && !fc.hasForwarded(args[0]) {
				if sz1 == 1 {
					fc.loadVal8(args[1])
					b.LDRR(RegE, RegA)
				} else {
					fc.loadVal16(args[1])
					b.EXDEHL()
				}
				saveDE := !fc.loadPreservesDE(args[0], sz0)
				if saveDE {
					b.PUSH(PushDE)
				}
				if sz0 == 1 {
					fc.loadVal8(args[0])
				} else {
					fc.loadVal16(args[0])
				}
				if saveDE {
					b.POP(PushDE)
				}
			} else if sz1 == 1 && fc.fastNearSlot(fc.unwrapSameWidthConv(args[1])) && !fc.forwarded[args[1].ID] {
				if sz0 == 1 {
					fc.loadVal8(args[0])
				} else {
					fc.loadVal16(args[0])
				}
				a1U := fc.unwrapSameWidthConv(args[1])
				if r, ok := fc.valReg(a1U); ok {
					b.LDRR(RegE, r)
				} else if a1U.Op == ir.OpParam {
					b.LDRIX(RegE, int8(fc.paramOff[int(a1U.AuxInt)]))
				} else {
					b.LDRIX(RegE, int8(fc.valOff[a1U.ID]))
				}
			} else if sz1 == 2 && fc.canLoad16ToDE(args[1]) && !fc.hasForwarded(args[1]) {
				if sz0 == 1 {
					fc.loadVal8(args[0])
				} else {
					fc.loadVal16(args[0])
				}
				fc.loadVal16ToDE(args[1])
			} else if sz0 == 2 && sz1 == 1 && func() bool { _, _, ok := fc.unwrapRematGlobalLoad(args[1]); return ok }() {
				fc.loadVal16(args[0])
				sym, addend, _ := fc.unwrapRematGlobalLoad(args[1])
				b.LDAIndSym(sym, addend)
				b.LDRR(RegE, RegA)
			} else {
				if sz0 == 1 {
					fc.loadVal8(args[0])
					b.PUSH(PushAF)
				} else {
					fc.loadVal16(args[0])
					b.PUSH(PushHL)
				}
				if sz1 == 1 {
					fc.loadVal8(args[1])
					b.LDRR(RegE, RegA)
				} else {
					fc.loadVal16(args[1])
					b.EXDEHL()
				}
				if sz0 == 1 {
					b.POP(PushAF)
				} else {
					b.POP(PushHL)
				}
			}
		}
		b.CALLSym(v.AuxSymbol)
		if v.Type != nil && v.Type.Kind != ir.TypeVoid && v.Type.Kind != ir.TypeTuple {
			switch z80ValSize(v.Type) {
			case 1:
				fc.storeVal8(v, RegA)
			case 2:
				fc.storeVal16(v)
			case 4:
				fc.storeVal32(v)
			}
		}
		return nil
	}

	// Push arguments right-to-left so arg 0 sits at the lowest stack offset (IX+4 or IX+6).
	var pushed uint16
	for i := len(args) - 1; i >= 0; i-- {
		a := args[i]
		if i < len(paramTypes) && paramTypes[i] != nil && paramTypes[i].IsAggregate() {
			aggSz := uint16(paramTypes[i].Size)
			slotSz := uint16(ir.EvenSize(paramTypes[i].Size))
			if slotSz > 0 {
				b.LD16Imm(RegHL, uint16(-int16(slotSz)))
				b.ADDHL(RegSP)
				b.LDSPHL()
				if aggSz > 0 {
					b.PUSH(PushHL)  // save dst (new SP)
					fc.loadVal16(a) // HL = src pointer
					b.POP(PushDE)   // DE = dst on stack
					b.LD16Imm(RegBC, aggSz)
					b.LDIR()
				}
				pushed += slotSz
			}
			continue
		}
		sz := z80ValSize(a.Type)
		switch sz {
		case 1:
			if a.Op == ir.OpConstInt {
				b.LD16Imm(RegHL, uint16(uint8(a.AuxInt)))
			} else {
				fc.loadVal8(a)
				b.LDRR(RegL, RegA)
			}
			b.PUSH(PushHL)
			pushed += 2
		case 2:
			fc.loadVal16(a)
			b.PUSH(PushHL)
			pushed += 2
		case 4:
			fc.loadVal32(a)
			b.PUSH(PushDE)
			b.PUSH(PushHL)
			pushed += 4
		default:
			return fmt.Errorf("z80: unsupported call arg size %d", sz)
		}
	}

	// If this call returns a multi-return tuple, push pointer to our tuple buffer at IX+4..5.
	if v.Type != nil && v.Type.Kind == ir.TypeTuple {
		fc.emitAddrIX(fc.valOff[v.ID])
		b.PUSH(PushHL)
		pushed += 2
	}

	if indirect {
		fc.loadVal16(fnVal)
		retLbl := fc.nextLbl("icall_ret")
		b.LD16Sym(RegDE, retLbl, 0)
		b.PUSH(PushDE)
		b.JPHL()
		b.Label(retLbl)
	} else {
		b.CALLSym(v.AuxSymbol)
	}

	// Clean pushed arguments off the stack without clobbering return registers DE:HL!
	if pushed > 0 {
		if pushed <= 6 {
			for i := uint16(0); i < pushed; i += 2 {
				b.POP(PushBC)
			}
		} else {
			b.LDRR(RegB, RegH)
			b.LDRR(RegC, RegL)
			b.LD16Imm(RegHL, pushed)
			b.ADDHL(RegSP)
			b.LDSPHL()
			b.LDRR(RegH, RegB)
			b.LDRR(RegL, RegC)
		}
	}

	// Capture scalar return value.
	if v.Type != nil && v.Type.Kind != ir.TypeVoid && v.Type.Kind != ir.TypeTuple {
		switch z80ValSize(v.Type) {
		case 1:
			fc.storeVal8(v, RegA)
		case 2:
			fc.storeVal16(v)
		case 4:
			fc.storeVal32(v)
		}
	}
	return nil
}
