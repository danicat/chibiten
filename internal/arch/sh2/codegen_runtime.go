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

// emitRuntimeHelpers emits only the per-core SH-2 runtime helpers referenced
// by the compiled CPUUnit.
func (cg *codegen) emitRuntimeHelpers() {
	if cg.needSDivMod {
		// Signed software helper calls/uses unsigned DIV0U/DIV1 helper.
		cg.needUDivMod = true
	}
	if cg.needUDivMod {
		cg.emitUDivMod32()
	}
	if cg.needSDivMod {
		cg.emitSDivMod32()
	}
	if cg.needHWUDivMod {
		cg.emitHWUDivMod32()
	}
	if cg.needHWSDivMod {
		cg.emitHWSDivMod32()
	}
	if cg.needMemcpy {
		cg.emitMemcpy()
	}
	if cg.needMemset {
		cg.emitMemset()
	}
	if cg.needTrap {
		cg.emitTrap()
	}
}

// emitUDivMod32 emits __rt_udivmod32:
//
//	In:  R4 = dividend (uint32), R5 = divisor (uint32)
//	Out: R0 = quotient (uint32), R1 = remainder (uint32)
//
// Uses native SH-2 DIV0U + 32x (ROTCL + DIV1) with a fast path for divisors
// with MSB set (>= 0x80000000) and a safe guard for divisor == 0.
func (cg *codegen) emitUDivMod32() {
	lbl := cg.em.NewLabel()
	cg.funcLabels[rtSymUDivMod32] = lbl
	cg.em.Bind(lbl)

	divZero := cg.em.NewLabel()
	highDiv := cg.em.NewLabel()
	highSub := cg.em.NewLabel()
	noRestore := cg.em.NewLabel()

	// Guard divisor == 0 -> return 0, 0.
	cg.em.Emit(EncTst(R5, R5))
	cg.em.EmitBT(divZero)

	// Fast path if divisor >= 0x80000000 (signed < 0): quotient is 0 or 1.
	cg.em.Emit(EncCmpPZ(R5)) // T = (int32(R5) >= 0)
	cg.em.EmitBF(highDiv)

	// Standard 32-step unsigned non-restoring division using DIV0U + DIV1.
	// R1:R4 holds the 64-bit dividend (R1 = 0, R4 = dividend).
	cg.em.Emit(EncMovImm(0, R1))
	cg.em.EmitPinned(EncDiv0U())
	for i := 0; i < 32; i++ {
		cg.em.EmitPinned(EncRotCL(R4))
		cg.em.EmitPinned(EncDiv1(R5, R1))
	}
	// If final T == 0 (Q == 1, negative remainder), restore R1 += R5.
	// ADD does not modify T, so ROTCL R4 still shifts in the 32nd quotient bit.
	cg.em.EmitBT(noRestore)
	cg.em.EmitPinned(EncAdd(R5, R1))
	cg.em.Bind(noRestore)
	cg.em.EmitPinned(EncRotCL(R4))
	cg.em.Emit(EncMov(R4, R0))
	cg.em.EmitRTS()

	// High-divisor fast path (divisor >= 0x80000000):
	cg.em.Bind(highDiv)
	cg.em.Emit(EncCmpHS(R5, R4)) // T = (uint32(R4) >= uint32(R5))
	cg.em.Emit(EncMovT(R0))
	cg.em.Emit(EncMov(R4, R1))
	cg.em.EmitBF(highSub)
	cg.em.Emit(EncSub(R5, R1))
	cg.em.Bind(highSub)
	cg.em.EmitRTS()

	// Divide-by-zero path:
	cg.em.Bind(divZero)
	cg.em.Emit(EncMovImm(0, R0))
	cg.em.Emit(EncMovImm(0, R1))
	cg.em.EmitRTS()
}

// emitSDivMod32 emits __rt_sdivmod32:
//
//	In:  R4 = dividend (int32), R5 = divisor (int32)
//	Out: R0 = quotient (int32), R1 = remainder (int32)
//
// Uses SH-2 DIV0S to compute the quotient sign (T = MSB(R4) ^ MSB(R5)),
// normalizes operands, calls __rt_udivmod32 (DIV0U/DIV1), and restores signs
// per Go truncated-toward-zero semantics (including INT32_MIN / -1 = INT32_MIN).
func (cg *codegen) emitSDivMod32() {
	lbl := cg.em.NewLabel()
	cg.funcLabels[rtSymSDivMod32] = lbl
	cg.em.Bind(lbl)

	cg.em.Emit(EncStsLPR(SP))
	cg.em.Emit(EncMovLStorePreDec(R8, SP))
	cg.em.Emit(EncMovLStorePreDec(R9, SP))

	// DIV0S R5, R4 sets T = MSB(R4) ^ MSB(R5) (1 iff quotient is negative).
	cg.em.EmitPinned(EncDiv0S(R5, R4))
	cg.em.Emit(EncMovT(R8)) // R8 = quotNeg (0 or 1)

	// R9 = 1 if dividend >= 0, else 0 (remainder has dividend's sign).
	cg.em.Emit(EncCmpPZ(R4))
	cg.em.Emit(EncMovT(R9))

	// R4 = abs(R4)
	posDividend := cg.em.NewLabel()
	cg.em.EmitBT(posDividend)
	cg.em.Emit(EncNeg(R4, R4))
	cg.em.Bind(posDividend)

	// R5 = abs(R5)
	posDivisor := cg.em.NewLabel()
	cg.em.Emit(EncCmpPZ(R5))
	cg.em.EmitBT(posDivisor)
	cg.em.Emit(EncNeg(R5, R5))
	cg.em.Bind(posDivisor)

	// Call __rt_udivmod32(abs(R4), abs(R5)) -> R0 = |q|, R1 = |r|.
	cg.em.EmitLoadSym32(R0, rtSymUDivMod32, 0)
	cg.em.EmitJSR(R0)

	// Negate quotient if R8 != 0.
	keepQuot := cg.em.NewLabel()
	cg.em.Emit(EncTst(R8, R8))
	cg.em.EmitBT(keepQuot)
	cg.em.Emit(EncNeg(R0, R0))
	cg.em.Bind(keepQuot)

	// Negate remainder if R9 == 0 (original dividend was negative).
	keepRem := cg.em.NewLabel()
	cg.em.Emit(EncTst(R9, R9))
	cg.em.EmitBF(keepRem)
	cg.em.Emit(EncNeg(R1, R1))
	cg.em.Bind(keepRem)

	cg.em.Emit(EncMovLLoadPostInc(SP, R9))
	cg.em.Emit(EncMovLLoadPostInc(SP, R8))
	cg.em.Emit(EncLdsLPR(SP))
	cg.em.EmitRTS()
}

// emitHWSDivMod32 emits __rt_hw_sdivmod32 using the SH7604 MMIO divider
// (0xFFFFFF00-0xFFFFFF1F) guarded by an IRQ mask (SR IMASK = 0xF) so an
// interrupt handler on the same core can never clobber an in-flight division.
func (cg *codegen) emitHWSDivMod32() {
	lbl := cg.em.NewLabel()
	cg.funcLabels[rtSymHWSDivMod32] = lbl
	cg.em.Bind(lbl)

	divZero := cg.em.NewLabel()
	doDiv := cg.em.NewLabel()
	cg.em.Emit(EncTst(R5, R5))
	cg.em.EmitBT(divZero)

	// Guard INT32_MIN / -1 overflow: real SH7604 hardware saturates DVDNTL to
	// 0x7FFFFFFF and sets DVCR.OVF instead of wrapping to 0x80000000 (Go semantics).
	cg.em.Emit(EncMov(R5, R0))
	cg.em.Emit(EncCmpEqImm(-1))
	cg.em.EmitBF(doDiv)
	cg.em.EmitLoadConst32(R0, 0x80000000)
	cg.em.Emit(EncCmpEq(R4, R0))
	cg.em.EmitBF(doDiv)
	// R0 already holds 0x80000000 (quotient); return remainder 0 without touching MMIO divider.
	cg.em.Emit(EncMovImm(0, R1))
	cg.em.EmitRTS()

	cg.em.Bind(doDiv)
	// Save SR in R2 and mask all IRQs (IMASK = 0xF).
	cg.em.EmitPinned(EncStcSR(R2))
	cg.em.EmitPinned(EncMov(R2, R0))
	cg.em.EmitPinned(EncOrImm(uint8(SRIMaskAll)))
	cg.em.EmitPinned(EncLdcSR(R0))

	// Write DVSR (0xFFFFFF00) and DVDNT (0xFFFFFF04); read DVDNTL (0x14) & DVDNTH (0x10).
	cg.em.EmitLoadConst32(R3, DivisorReg)
	cg.em.EmitPinned(EncMovLStoreDisp(R5, 0, R3)) // DVSR = divisor
	cg.em.EmitPinned(EncMovLStoreDisp(R4, 1, R3)) // DVDNT = dividend (starts 32/32 div)
	cg.em.EmitPinned(EncMovLLoadDisp(5, R3, R0))  // R0 = DVDNTL (quotient)
	cg.em.EmitPinned(EncMovLLoadDisp(4, R3, R1))  // R1 = DVDNTH (remainder)

	// Restore original SR.
	cg.em.EmitPinned(EncLdcSR(R2))
	cg.em.EmitRTS()

	cg.em.Bind(divZero)
	cg.em.Emit(EncMovImm(0, R0))
	cg.em.Emit(EncMovImm(0, R1))
	cg.em.EmitRTS()
}

// emitHWUDivMod32 emits __rt_hw_udivmod32 using the IRQ-guarded SH7604 MMIO
// divider in 64/32 mode (DVDNTH=0, DVDNTL=dividend) for divisors in [2, 0x7FFFFFFF],
// with fast paths for divisor == 0, divisor == 1, and divisor >= 0x80000000.
func (cg *codegen) emitHWUDivMod32() {
	lbl := cg.em.NewLabel()
	cg.funcLabels[rtSymHWUDivMod32] = lbl
	cg.em.Bind(lbl)

	divZero := cg.em.NewLabel()
	divOne := cg.em.NewLabel()
	highDiv := cg.em.NewLabel()
	highDone := cg.em.NewLabel()

	// Guard divisor == 0.
	cg.em.Emit(EncTst(R5, R5))
	cg.em.EmitBT(divZero)

	// Guard divisor == 1 (avoids signed 32-bit overflow in 64/32 divider for R4 >= 0x80000000).
	cg.em.Emit(EncMov(R5, R0))
	cg.em.Emit(EncCmpEqImm(1))
	cg.em.EmitBT(divOne)

	// Fast path for divisor >= 0x80000000 (int32(R5) < 0): quotient is 0 or 1.
	cg.em.Emit(EncCmpPZ(R5))
	cg.em.EmitBF(highDiv)

	// IRQ-guarded 64/32 hardware division: 0:R4 / R5 (fits cleanly in positive int32).
	cg.em.EmitPinned(EncStcSR(R2))
	cg.em.EmitPinned(EncMov(R2, R0))
	cg.em.EmitPinned(EncOrImm(uint8(SRIMaskAll)))
	cg.em.EmitPinned(EncLdcSR(R0))

	cg.em.EmitLoadConst32(R3, DivisorReg)
	cg.em.EmitPinned(EncMovImm(0, R0))
	cg.em.EmitPinned(EncMovLStoreDisp(R5, 0, R3)) // DVSR = divisor
	cg.em.EmitPinned(EncMovLStoreDisp(R0, 4, R3)) // DVDNTH = 0
	cg.em.EmitPinned(EncMovLStoreDisp(R4, 5, R3)) // DVDNTL = dividend (starts 64/32 div)
	cg.em.EmitPinned(EncMovLLoadDisp(5, R3, R0))  // R0 = DVDNTL (quotient)
	cg.em.EmitPinned(EncMovLLoadDisp(4, R3, R1))  // R1 = DVDNTH (remainder)

	cg.em.EmitPinned(EncLdcSR(R2))
	cg.em.EmitRTS()

	cg.em.Bind(divOne)
	cg.em.Emit(EncMov(R4, R0))
	cg.em.Emit(EncMovImm(0, R1))
	cg.em.EmitRTS()

	cg.em.Bind(highDiv)
	cg.em.Emit(EncCmpHS(R5, R4))
	cg.em.Emit(EncMovT(R0))
	cg.em.Emit(EncMov(R4, R1))
	cg.em.EmitBF(highDone)
	cg.em.Emit(EncSub(R5, R1))
	cg.em.Bind(highDone)
	cg.em.EmitRTS()

	cg.em.Bind(divZero)
	cg.em.Emit(EncMovImm(0, R0))
	cg.em.Emit(EncMovImm(0, R1))
	cg.em.EmitRTS()
}

// emitMemcpy emits __rt_memcpy(R4=dst, R5=src, R6=len).
func (cg *codegen) emitMemcpy() {
	lbl := cg.em.NewLabel()
	cg.funcLabels[rtSymMemcpy] = lbl
	cg.em.Bind(lbl)

	done := cg.em.NewLabel()
	loop := cg.em.NewLabel()

	cg.em.Emit(EncTst(R6, R6))
	cg.em.EmitBT(done)

	cg.em.Bind(loop)
	cg.em.Emit(EncMovBLoadPostInc(R5, R0))
	cg.em.Emit(EncMovBStore(R0, R4))
	cg.em.Emit(EncAddImm(1, R4))
	cg.em.Emit(EncDT(R6))
	cg.em.EmitBF(loop)

	cg.em.Bind(done)
	cg.em.EmitRTS()
}

// emitMemset emits __rt_memset(R4=dst, R5=val, R6=len).
func (cg *codegen) emitMemset() {
	lbl := cg.em.NewLabel()
	cg.funcLabels[rtSymMemset] = lbl
	cg.em.Bind(lbl)

	done := cg.em.NewLabel()
	loop := cg.em.NewLabel()

	cg.em.Emit(EncTst(R6, R6))
	cg.em.EmitBT(done)

	cg.em.Bind(loop)
	cg.em.Emit(EncMovBStore(R5, R4))
	cg.em.Emit(EncAddImm(1, R4))
	cg.em.Emit(EncDT(R6))
	cg.em.EmitBF(loop)

	cg.em.Bind(done)
	cg.em.EmitRTS()
}

// emitTrap emits __rt_trap: halts the core cleanly via TRAPA #0xFF followed by SLEEP loop.
func (cg *codegen) emitTrap() {
	lbl := cg.em.NewLabel()
	cg.funcLabels[rtSymTrap] = lbl
	cg.em.Bind(lbl)

	halt := cg.em.NewLabel()
	cg.em.EmitPinned(EncTrapa(0xFF))
	cg.em.Bind(halt)
	cg.em.EmitPinned(EncSleep())
	cg.em.EmitBRA(halt)
}
