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

func emitRuntimeHelper(b *Builder, name string) {
	switch name {
	case "__z80_trap":
		b.DI()
		b.HALT()
		b.JRSelf(-2)

	case "__z80_enter":
		// Shared IX frame prologue called via RST 08h (1 byte at callee entry!).
		// Preserves A, BC, DE, HL; uses IY as return-PC scratch.
		b.POPIY()
		b.PUSHIX()
		b.LDIXImm(0)
		b.ADDIXSP()
		b.JPIY()

	case "__z80_switch8":
		// Dense 8-bit jump table dispatcher. Preserves BC; clobbers A, DE, HL.
		// Entry: A = tag. Inline table immediately follows CALL __z80_switch8:
		//   db minVal, db span (1..127), dw caseAddr[0..span-1], dw defaultAddr
		inRange := name + "_ok"
		b.POP(PushHL)
		b.ALUR(ALUSub, RegIndHL)
		b.INC16(RegHL)
		b.ALUR(ALUCp, RegIndHL)
		b.JRCcLabel(CondC, inRange)
		b.LDRR(RegA, RegIndHL) // out of range -> index == span -> defaultAddr
		b.Label(inRange)
		b.INC16(RegHL)
		b.ALUR(ALUAdd, RegA) // 2*index (safe: span <= 127 -> 2*span <= 254)
		b.LDRR(RegE, RegA)
		b.LDRN(RegD, 0)
		b.ADDHL(RegDE)
		b.LDRR(RegE, RegIndHL)
		b.INC16(RegHL)
		b.LDRR(RegD, RegIndHL)
		b.EXDEHL()
		b.JPHL()

	case "__z80_set_bank":
		// Entry: HL = 9-bit bank index. Shifts bits 0..8 serially into 0x6000. Clobbers A, DE.
		b.LD16Imm(RegDE, 0x6000)
		b.LDRR(RegA, RegL)
		b.LDIndDEA()
		for i := 0; i < 7; i++ {
			b.RRCA()
			b.LDIndDEA()
		}
		b.LDRR(RegA, RegH)
		b.LDIndDEA()
		b.RET()

	case "__z80_ym_write0":
		// Entry: D = regAddr, E = val. Writes YM2612 Part 0 (0x4000/0x4001). Clobbers A, HL.
		b.LD16Imm(RegHL, 0x4000)
		b.JRLabel("__z80_ym_write_t")

	case "__z80_ym_write1":
		// Entry: D = regAddr, E = val. Writes YM2612 Part 1 (0x4002/0x4003). Clobbers A, HL.
		b.LD16Imm(RegHL, 0x4002)
		b.JRLabel("__z80_ym_write_t")

	case "__z80_ym_write_d":
		// Entry: A = part (bit 0), D = regAddr, E = val. Writes YM2612 Part 0/1. Clobbers A, HL.
		// Sorted immediately before __z80_ym_write_t so it falls straight through with zero branch!
		b.ALUN(ALUAnd, 0x01)
		b.ALUR(ALUAdd, RegA)
		b.LDRR(RegL, RegA)
		b.LDRN(RegH, 0x40)

	case "__z80_ym_write_t":
		// Shared wait + write tail: HL = 0x4000 or 0x4002, D = regAddr, E = val.
		b.LDAIndImm(0x4000)
		b.ALUR(ALUAdd, RegA)
		b.JRCcLabel(CondC, "__z80_ym_write_t")
		b.LDRR(RegIndHL, RegD)
		b.INC8(RegL)
		b.NOP()
		b.NOP()
		b.LDRR(RegIndHL, RegE)
		b.RET()

	case "__z80_ym_op_run":
		// Entry: A = part (bit 0), D = startReg, E = count, HL = dataOff (0..0x7FFF).
		// Streams count ROM bytes from 0x8000|dataOff to YM2612 regs startReg, startReg+4, ...
		// Preserves BC.
		done := name + "_dn"
		loop := name + "_lp"
		wait := name + "_wt"
		b.PUSH(PushBC)
		b.LDRR(RegB, RegE) // B = count
		b.LDRR(RegC, RegD) // C = regAddr
		b.SET(7, RegH)     // HL = 0x8000 | (dataOff & 0x7FFF)
		b.EXDEHL()         // DE = ROM cursor
		b.ALUN(ALUAnd, 0x01)
		b.ALUR(ALUAdd, RegA)
		b.LDRR(RegL, RegA)
		b.LDRN(RegH, 0x40) // HL = 0x4000 or 0x4002
		b.LDRR(RegA, RegB)
		b.ALUR(ALUOr, RegA)
		b.JRCcLabel(CondZ, done)
		b.Label(loop)
		b.Label(wait)
		b.LDAIndImm(0x4000)
		b.ALUR(ALUAdd, RegA)
		b.JRCcLabel(CondC, wait)
		b.LDRR(RegIndHL, RegC)
		b.INC8(RegL)
		b.LDAIndDE()   // 7 T + INC DE 6 T + INC L 4 T = 17 T address settle >= 12 T spec!
		b.INC16(RegDE) // advance ROM ptr
		b.LDRR(RegIndHL, RegA)
		b.DEC8(RegL)
		b.LDRR(RegA, RegC)
		b.ALUN(ALUAdd, 4)
		b.LDRR(RegC, RegA)
		b.DJNZLabel(loop)
		b.Label(done)
		b.POP(PushBC)
		b.RET()

	case "__z80_ym_fill":
		// Entry: A = part (bit 0), D = startReg, E = count, H = step, L = val.
		// Writes val to count YM2612 registers startReg, startReg+step, ... Preserves BC.
		done := name + "_dn"
		loop := name + "_lp"
		wait := name + "_wt"
		b.PUSH(PushBC)
		b.LDRR(RegB, RegE) // B = count
		b.LDRR(RegC, RegD) // C = regAddr
		b.LDRR(RegD, RegH) // D = step
		b.LDRR(RegE, RegL) // E = val
		b.ALUN(ALUAnd, 0x01)
		b.ALUR(ALUAdd, RegA)
		b.LDRR(RegL, RegA)
		b.LDRN(RegH, 0x40) // HL = 0x4000 or 0x4002
		b.LDRR(RegA, RegB)
		b.ALUR(ALUOr, RegA)
		b.JRCcLabel(CondZ, done)
		b.Label(loop)
		b.Label(wait)
		b.LDAIndImm(0x4000)
		b.ALUR(ALUAdd, RegA)
		b.JRCcLabel(CondC, wait)
		b.LDRR(RegIndHL, RegC)
		b.INC8(RegL)
		b.NOP()
		b.NOP()
		b.LDRR(RegIndHL, RegE)
		b.DEC8(RegL)
		b.LDRR(RegA, RegC)
		b.ALUR(ALUAdd, RegD)
		b.LDRR(RegC, RegA)
		b.DJNZLabel(loop)
		b.Label(done)
		b.POP(PushBC)
		b.RET()

	case "__z80_bchk16":
		// Entry: HL = idx, DE = lim. Traps if HL >= DE (unsigned).
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE)
		b.RETCc(CondC)
		b.DI()
		b.HALT()
		b.JRSelf(-2)

	case "__z80_bchk32":
		// Entry: A = hi16_lo|hi16_hi, HL = idxLo, DE = limLo. Traps if A != 0 || HL >= DE.
		trap := name + "_tr"
		b.ALUR(ALUOr, RegA)
		b.JRCcLabel(CondNZ, trap)
		b.SBCHL(RegDE)
		b.RETCc(CondC)
		b.Label(trap)
		b.DI()
		b.HALT()
		b.JRSelf(-2)

	case "__z80_ldi16":
		// Unrolled 5..16-byte copy slide (16 T/byte vs 21 T/byte LDIR, zero LD BC setup).
		// Entry: HL = src, DE = dst. Clobbers BC (decremented by LDI), HL, DE.
		ldiSlide := [12]string{
			"", "__z80_ldi15", "__z80_ldi14", "__z80_ldi13",
			"__z80_ldi12", "__z80_ldi11", "__z80_ldi10", "__z80_ldi9",
			"__z80_ldi8", "__z80_ldi7", "__z80_ldi6", "__z80_ldi5",
		}
		for _, lbl := range ldiSlide {
			if lbl != "" {
				b.Label(lbl)
			}
			b.LDI()
		}
		b.LDI()
		b.LDI()
		b.LDI()
		b.LDI()
		b.RET()

	case "__z80_memzero":
		// Entry: HL = dst, BC = len (> 0). Clobbers A, BC, DE, HL.
		done := name + "_done"
		b.LDRR(RegA, RegB)
		b.ALUR(ALUOr, RegC)
		b.JRCcLabel(CondZ, done)
		b.LDRN(RegIndHL, 0)
		b.DEC16(RegBC)
		b.LDRR(RegA, RegB)
		b.ALUR(ALUOr, RegC)
		b.JRCcLabel(CondZ, done)
		b.LDRR(RegD, RegH)
		b.LDRR(RegE, RegL)
		b.INC16(RegDE)
		b.LDIR()
		b.Label(done)
		b.RET()

	case "__z80_load32":
		// Entry: HL = ptr. Exit: DE:HL = uint32 LE at (ptr). Clobbers A, BC.
		b.LDRR(RegC, RegIndHL)
		b.INC16(RegHL)
		b.LDRR(RegB, RegIndHL)
		b.INC16(RegHL)
		b.LDRR(RegE, RegIndHL)
		b.INC16(RegHL)
		b.LDRR(RegD, RegIndHL)
		b.LDRR(RegH, RegB)
		b.LDRR(RegL, RegC)
		b.RET()

	case "__z80_store32":
		// Entry: HL = dst, BC = lo16, DE = hi16. Stores LE 32-bit value.
		b.LDRR(RegIndHL, RegC)
		b.INC16(RegHL)
		b.LDRR(RegIndHL, RegB)
		b.INC16(RegHL)
		b.LDRR(RegIndHL, RegE)
		b.INC16(RegHL)
		b.LDRR(RegIndHL, RegD)
		b.RET()

	case "__z80_mul16":
		// Entry: DE = a, BC = b. Exit: HL = a * b (low 16 bits).
		loop := name + "_lp"
		skip := name + "_sk"
		b.LD16Imm(RegHL, 0)
		b.LDRN(RegA, 16)
		b.Label(loop)
		b.ADDHL(RegHL)
		b.Shift(ShiftSLA, RegE)
		b.Shift(ShiftRL, RegD)
		b.JRCcLabel(CondNC, skip)
		b.ADDHL(RegBC)
		b.Label(skip)
		b.DEC8(RegA)
		b.JRCcLabel(CondNZ, loop)
		b.RET()

	case "__z80_udiv16":
		// Entry: HL = dividend, DE = divisor. Exit: HL = quotient, DE = remainder.
		// Standard 16-bit restoring division (dividend shifted left out of BC into rem HL).
		okDiv := name + "_ok"
		loop := name + "_lp"
		noSub := name + "_ns"
		b.LDRR(RegA, RegD)
		b.ALUR(ALUOr, RegE)
		b.JRCcLabel(CondNZ, okDiv)
		b.DI()
		b.HALT()
		b.JRSelf(-2)
		b.Label(okDiv)
		b.LDRR(RegB, RegH)
		b.LDRR(RegC, RegL)  // BC = dividend/quotient
		b.LD16Imm(RegHL, 0) // HL = remainder
		b.LDRN(RegA, 16)
		b.Label(loop)
		b.Shift(ShiftSLA, RegC)
		b.Shift(ShiftRL, RegB)
		b.ADCHL(RegHL) // HL = (HL << 1) | carry
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE)
		b.JRCcLabel(CondC, noSub)
		b.INC8(RegC)
		b.JRLabel(name + "_next")
		b.Label(noSub)
		b.ADDHL(RegDE)
		b.Label(name + "_next")
		b.DEC8(RegA)
		b.JRCcLabel(CondNZ, loop)
		b.EXDEHL()         // DE = remainder
		b.LDRR(RegH, RegB) // HL = quotient
		b.LDRR(RegL, RegC)
		b.RET()

	case "__z80_sdiv16":
		// Entry: HL = signed dividend, DE = signed divisor.
		// Exit: HL = signed quotient, DE = signed remainder (sign matches dividend).
		// Saves sign flags in stack byte: bit 7 = quotSign (div^dvs), bit 6 = remSign (div).
		posHL := name + "_phl"
		posDE := name + "_pde"
		doneQ := name + "_dq"
		doneR := name + "_dr"
		b.LDRR(RegA, RegH)
		b.ALUR(ALUXor, RegD)
		b.ALUN(ALUAnd, 0x80)
		b.LDRR(RegB, RegA) // bit 7 = quotSign
		b.LDRR(RegA, RegH)
		b.ALUN(ALUAnd, 0x80)
		b.Shift(ShiftSRL, RegA) // bit 6 = remSign
		b.ALUR(ALUOr, RegB)
		b.PUSH(PushAF) // save sign flags

		b.BIT(7, RegH)
		b.JRCcLabel(CondZ, posHL)
		b.PUSH(PushDE)
		b.EXDEHL()
		b.LD16Imm(RegHL, 0)
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE)
		b.POP(PushDE)
		b.Label(posHL)

		b.BIT(7, RegD)
		b.JRCcLabel(CondZ, posDE)
		b.PUSH(PushHL)
		b.LD16Imm(RegHL, 0)
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE)
		b.EXDEHL()
		b.POP(PushHL)
		b.Label(posDE)

		// Inline unsigned divide body via CALL to __z80_udiv16? Better: self-contained inline loop
		// so __z80_sdiv16 does not require __z80_udiv16 to be separately marked.
		okDiv := name + "_ok"
		loop := name + "_lp"
		noSub := name + "_ns"
		b.LDRR(RegA, RegD)
		b.ALUR(ALUOr, RegE)
		b.JRCcLabel(CondNZ, okDiv)
		b.DI()
		b.HALT()
		b.JRSelf(-2)
		b.Label(okDiv)
		b.LDRR(RegB, RegH)
		b.LDRR(RegC, RegL)
		b.LD16Imm(RegHL, 0)
		b.LDRN(RegA, 16)
		b.Label(loop)
		b.Shift(ShiftSLA, RegC)
		b.Shift(ShiftRL, RegB)
		b.ADCHL(RegHL)
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE)
		b.JRCcLabel(CondC, noSub)
		b.INC8(RegC)
		b.JRLabel(name + "_nx")
		b.Label(noSub)
		b.ADDHL(RegDE)
		b.Label(name + "_nx")
		b.DEC8(RegA)
		b.JRCcLabel(CondNZ, loop)
		b.EXDEHL()         // DE = unsigned rem
		b.LDRR(RegH, RegB) // HL = unsigned quot
		b.LDRR(RegL, RegC)

		b.POP(PushAF)
		b.PUSH(PushAF)
		b.BIT(7, RegA)
		b.JRCcLabel(CondZ, doneQ)
		b.PUSH(PushDE)
		b.EXDEHL()
		b.LD16Imm(RegHL, 0)
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE)
		b.POP(PushDE)
		b.Label(doneQ)

		b.POP(PushAF)
		b.BIT(6, RegA)
		b.JRCcLabel(CondZ, doneR)
		b.PUSH(PushHL)
		b.LD16Imm(RegHL, 0)
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE)
		b.EXDEHL()
		b.POP(PushHL)
		b.Label(doneR)
		b.RET()

	case "__z80_shl16":
		done := name + "_dn"
		loop := name + "_lp"
		b.LDRR(RegA, RegB)
		b.ALUR(ALUOr, RegA)
		b.JRCcLabel(CondZ, done)
		b.Label(loop)
		b.ADDHL(RegHL)
		b.DJNZLabel(loop)
		b.Label(done)
		b.RET()

	case "__z80_shr16":
		done := name + "_dn"
		loop := name + "_lp"
		b.LDRR(RegA, RegB)
		b.ALUR(ALUOr, RegA)
		b.JRCcLabel(CondZ, done)
		b.Label(loop)
		b.Shift(ShiftSRL, RegH)
		b.Shift(ShiftRR, RegL)
		b.DJNZLabel(loop)
		b.Label(done)
		b.RET()

	case "__z80_sar16":
		done := name + "_dn"
		loop := name + "_lp"
		b.LDRR(RegA, RegB)
		b.ALUR(ALUOr, RegA)
		b.JRCcLabel(CondZ, done)
		b.Label(loop)
		b.Shift(ShiftSRA, RegH)
		b.Shift(ShiftRR, RegL)
		b.DJNZLabel(loop)
		b.Label(done)
		b.RET()

	case "__z80_shl32":
		done := name + "_dn"
		loop := name + "_lp"
		b.LDRR(RegA, RegB)
		b.ALUR(ALUOr, RegA)
		b.JRCcLabel(CondZ, done)
		b.Label(loop)
		b.ADDHL(RegHL)
		b.Shift(ShiftRL, RegE)
		b.Shift(ShiftRL, RegD)
		b.DJNZLabel(loop)
		b.Label(done)
		b.RET()

	case "__z80_shr32":
		done := name + "_dn"
		loop := name + "_lp"
		b.LDRR(RegA, RegB)
		b.ALUR(ALUOr, RegA)
		b.JRCcLabel(CondZ, done)
		b.Label(loop)
		b.Shift(ShiftSRL, RegD)
		b.Shift(ShiftRR, RegE)
		b.Shift(ShiftRR, RegH)
		b.Shift(ShiftRR, RegL)
		b.DJNZLabel(loop)
		b.Label(done)
		b.RET()

	case "__z80_sar32":
		done := name + "_dn"
		loop := name + "_lp"
		b.LDRR(RegA, RegB)
		b.ALUR(ALUOr, RegA)
		b.JRCcLabel(CondZ, done)
		b.Label(loop)
		b.Shift(ShiftSRA, RegD)
		b.Shift(ShiftRR, RegE)
		b.Shift(ShiftRR, RegH)
		b.Shift(ShiftRR, RegL)
		b.DJNZLabel(loop)
		b.Label(done)
		b.RET()

	case "__z80_neg32":
		// Entry/Exit: DE:HL = -DE:HL
		b.LDRR(RegB, RegH)
		b.LDRR(RegC, RegL)
		b.LD16Imm(RegHL, 0)
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegBC)
		b.LDRR(RegB, RegD)
		b.LDRR(RegC, RegE)
		b.EXDEHL()
		b.LD16Imm(RegHL, 0)
		b.SBCHL(RegBC)
		b.EXDEHL()
		b.RET()

	case "__z80_add32":
		// Stack: [ret, lhsLo, lhsHi]; DE:HL = rhs. Exit: DE:HL = lhs + rhs.
		b.POPIY()
		b.POP(PushBC)
		b.ADDHL(RegBC)
		b.POP(PushBC)
		b.EXDEHL()
		b.ADCHL(RegBC)
		b.EXDEHL()
		b.JPIY()

	case "__z80_sub32":
		// Stack: [ret, lhsLo, lhsHi]; DE:HL = rhs. Exit: DE:HL = lhs - rhs.
		b.POPIY()
		b.LDRR(RegB, RegH)
		b.LDRR(RegC, RegL)
		b.POP(PushHL)
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegBC)
		b.LDRR(RegB, RegD)
		b.LDRR(RegC, RegE)
		b.EXDEHL()
		b.POP(PushHL)
		b.SBCHL(RegBC)
		b.EXDEHL()
		b.JPIY()

	case "__z80_and32":
		emitBit32Helper(b, ALUAnd)

	case "__z80_or32":
		emitBit32Helper(b, ALUOr)

	case "__z80_xor32":
		emitBit32Helper(b, ALUXor)

	case "__z80_cmp32u":
		// Stack: [ret, lhsLo, lhsHi]; DE:HL = rhs.
		// Exit: Z=1 if lhs==rhs, C=1 if lhs<rhs (unsigned).
		done := name + "_dn"
		b.POPIY()
		b.POP(PushBC) // BC = lhsLo
		b.EXSPHL()    // HL = lhsHi, (SP) = rhsLo
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE) // compare lhsHi vs rhsHi
		b.POP(PushDE)  // DE = rhsLo (flags preserved!)
		b.JRCcLabel(CondNZ, done)
		b.LDRR(RegH, RegB)
		b.LDRR(RegL, RegC)
		b.ALUR(ALUOr, RegA)
		b.SBCHL(RegDE)
		b.Label(done)
		b.JPIY()

	case "__z80_mul32":
		// Stack: [ret, lhsLo, lhsHi]; DE:HL = rhs. Exit: DE:HL = lhs * rhs (low 32 bits).
		// Uses 12-byte local stack frame via IX:
		//   (IX-4..IX-1) = acc (32-bit)
		//   (IX-8..IX-5) = rhs (32-bit)
		//   (IX-12..IX-9) = lhs (32-bit, shifted right)
		loop := name + "_lp"
		skip := name + "_sk"
		b.POPIY()
		b.POP(PushBC) // lhsLo -> BC
		b.EXSPHL()    // HL = lhsHi, (SP) = rhsLo
		// Save registers neatly on stack in a small IX frame.
		b.PUSH(PushDE) // rhsHi
		b.PUSH(PushHL) // lhsHi
		b.PUSH(PushBC) // lhsLo
		b.PUSHIX()
		// Stack now:
		//   IX+0..1 = oldIX
		//   IX+2..3 = lhsLo
		//   IX+4..5 = lhsHi
		//   IX+6..7 = rhsHi
		//   IX+8..9 = rhsLo
		b.LDIXImm(0)
		b.ADDIXSP()
		// Push acc = 0 (4 bytes at IX-4..IX-1)
		b.LD16Imm(RegHL, 0)
		b.PUSH(PushHL)
		b.PUSH(PushHL)
		b.LDRN(RegB, 32)
		b.Label(loop)
		// Shift lhs right by 1 bit -> CY = lsb of lhs
		b.LDRIX(RegA, 5)
		b.Shift(ShiftSRL, RegA)
		b.LDIXR(5, RegA)
		b.LDRIX(RegA, 4)
		b.Shift(ShiftRR, RegA)
		b.LDIXR(4, RegA)
		b.LDRIX(RegA, 3)
		b.Shift(ShiftRR, RegA)
		b.LDIXR(3, RegA)
		b.LDRIX(RegA, 2)
		b.Shift(ShiftRR, RegA)
		b.LDIXR(2, RegA)
		b.JRCcLabel(CondNC, skip)
		// acc += rhs
		b.LDRIX(RegA, -4)
		b.ALUIX(ALUAdd, 8)
		b.LDIXR(-4, RegA)
		b.LDRIX(RegA, -3)
		b.ALUIX(ALUAdc, 9)
		b.LDIXR(-3, RegA)
		b.LDRIX(RegA, -2)
		b.ALUIX(ALUAdc, 6)
		b.LDIXR(-2, RegA)
		b.LDRIX(RegA, -1)
		b.ALUIX(ALUAdc, 7)
		b.LDIXR(-1, RegA)
		b.Label(skip)
		// rhs <<= 1
		b.LDRIX(RegA, 8)
		b.Shift(ShiftSLA, RegA)
		b.LDIXR(8, RegA)
		b.LDRIX(RegA, 9)
		b.Shift(ShiftRL, RegA)
		b.LDIXR(9, RegA)
		b.LDRIX(RegA, 6)
		b.Shift(ShiftRL, RegA)
		b.LDIXR(6, RegA)
		b.LDRIX(RegA, 7)
		b.Shift(ShiftRL, RegA)
		b.LDIXR(7, RegA)
		b.DJNZLabel(loop)
		// Load acc into DE:HL and unwind frame
		b.POP(PushHL) // IX-4..IX-3
		b.POP(PushDE) // IX-2..IX-1
		b.POPIX()
		b.POP(PushBC) // drop lhsLo
		b.POP(PushBC) // drop lhsHi
		b.POP(PushBC) // drop rhsHi
		b.POP(PushBC) // drop rhsLo
		b.JPIY()

	case "__z80_udiv32":
		emitDivMod32Helper(b, name, false, false)

	case "__z80_umod32":
		emitDivMod32Helper(b, name, false, true)

	case "__z80_sdiv32":
		emitDivMod32Helper(b, name, true, false)

	case "__z80_smod32":
		emitDivMod32Helper(b, name, true, true)
	}
}

func emitBit32Helper(b *Builder, op ALUOp) {
	// Stack: [ret, lhsLo, lhsHi]; DE:HL = rhs. Exit: DE:HL = lhs op rhs.
	b.POPIY()
	b.POP(PushBC) // BC = lhsLo
	b.LDRR(RegA, RegL)
	b.ALUR(op, RegC)
	b.LDRR(RegL, RegA)
	b.LDRR(RegA, RegH)
	b.ALUR(op, RegB)
	b.LDRR(RegH, RegA)
	b.POP(PushBC) // BC = lhsHi
	b.LDRR(RegA, RegE)
	b.ALUR(op, RegC)
	b.LDRR(RegE, RegA)
	b.LDRR(RegA, RegD)
	b.ALUR(op, RegB)
	b.LDRR(RegD, RegA)
	b.JPIY()
}

func emitDivMod32Helper(b *Builder, name string, signed, isMod bool) {
	// Stack: [ret, lhsLo, lhsHi]; DE:HL = rhs.
	// Frame layout relative to IX:
	//   IX+0..1  = oldIX
	//   IX+2..5  = dividend / quotient (LE)
	//   IX+6..9  = divisor (LE)
	//   IX-4..IX-1 = remainder (LE)
	//   IX-5     = sign flags (if signed)
	b.POPIY()
	b.POP(PushBC) // BC = lhsLo
	b.EXSPHL()    // HL = lhsHi, (SP) = rhsLo
	// Reorder onto stack so IX+2..5 = lhs (LE) and IX+6..9 = rhs (LE):
	// Currently (SP) = rhsLo. Push rhsHi, then lhsHi, then lhsLo!
	// Wait: stack grows down, so pushing rhsHi puts rhsHi at lower addr than rhsLo!
	// Let's push explicitly in exact order so offsets are crystal-clear:
	// Save rhsLo in IX-temp? Even cleaner: pop rhsLo into A/stack:
	// After EXSPHL: HL=lhsHi, BC=lhsLo, DE=rhsHi, (SP)=rhsLo.
	// Let's pop rhsLo into A/E? No, just push:
	// Stack top -> bottom:
	//   (SP+0..1) = rhsLo
	//   PUSH DE -> (SP+0..1)=rhsHi, (SP+2..3)=rhsLo
	//   PUSH HL -> (SP+0..1)=lhsHi, (SP+2..3)=rhsHi, (SP+4..5)=rhsLo
	//   PUSH BC -> (SP+0..1)=lhsLo, (SP+2..3)=lhsHi, (SP+4..5)=rhsHi, (SP+6..7)=rhsLo
	//   PUSH IX ->
	//     IX+0..1 = oldIX
	//     IX+2..3 = lhsLo (b0,b1), IX+4..5 = lhsHi (b2,b3)
	//     IX+6..7 = rhsHi (b2,b3), IX+8..9 = rhsLo (b0,b1)
	b.PUSH(PushDE)
	b.PUSH(PushHL)
	b.PUSH(PushBC)
	b.PUSHIX()
	b.LDIXImm(0)
	b.ADDIXSP()

	// Check divisor == 0 -> trap!
	okDiv := name + "_ok"
	b.LDRIX(RegA, 8)
	b.ALUIX(ALUOr, 9)
	b.ALUIX(ALUOr, 6)
	b.ALUIX(ALUOr, 7)
	b.JRCcLabel(CondNZ, okDiv)
	b.DI()
	b.HALT()
	b.JRSelf(-2)
	b.Label(okDiv)

	// Push 4 zero bytes for rem (IX-4..IX-1) and 2 bytes for sign flag (IX-6..IX-5).
	b.LD16Imm(RegHL, 0)
	b.PUSH(PushHL)
	b.PUSH(PushHL)

	negSlot := func(o0, o1, o2, o3 int8) {
		b.ALUR(ALUXor, RegA)
		b.ALUIX(ALUSub, o0)
		b.LDIXR(o0, RegA)
		b.LDRN(RegA, 0)
		b.ALUIX(ALUSbc, o1)
		b.LDIXR(o1, RegA)
		b.LDRN(RegA, 0)
		b.ALUIX(ALUSbc, o2)
		b.LDIXR(o2, RegA)
		b.LDRN(RegA, 0)
		b.ALUIX(ALUSbc, o3)
		b.LDIXR(o3, RegA)
	}

	if signed {
		// Record result sign bit in IX-5: for div = lhsSign^rhsSign, for mod = lhsSign.
		if isMod {
			b.LDRIX(RegA, 5)
		} else {
			b.LDRIX(RegA, 5)
			b.ALUIX(ALUXor, 7)
		}
		b.PUSH(PushAF) // IX-5 = sign byte (MSB of AF -> A is at IX-5!)
		posL := name + "_pl"
		posR := name + "_pr"
		b.LDRIX(RegA, 5)
		b.BIT(7, RegA)
		b.JRCcLabel(CondZ, posL)
		negSlot(2, 3, 4, 5)
		b.Label(posL)
		b.LDRIX(RegA, 7)
		b.BIT(7, RegA)
		b.JRCcLabel(CondZ, posR)
		negSlot(8, 9, 6, 7)
		b.Label(posR)
	}

	// 32-iteration restoring unsigned division loop.
	loop := name + "_lp"
	noSub := name + "_ns"
	b.LDRN(RegB, 32)
	b.Label(loop)
	// Shift dividend/quotient (IX+2..5) left by 1, carry into rem (IX-4..IX-1)
	b.LDRIX(RegA, 2)
	b.Shift(ShiftSLA, RegA)
	b.LDIXR(2, RegA)
	b.LDRIX(RegA, 3)
	b.Shift(ShiftRL, RegA)
	b.LDIXR(3, RegA)
	b.LDRIX(RegA, 4)
	b.Shift(ShiftRL, RegA)
	b.LDIXR(4, RegA)
	b.LDRIX(RegA, 5)
	b.Shift(ShiftRL, RegA)
	b.LDIXR(5, RegA)

	b.LDRIX(RegA, -4)
	b.Shift(ShiftRL, RegA)
	b.LDIXR(-4, RegA)
	b.LDRIX(RegA, -3)
	b.Shift(ShiftRL, RegA)
	b.LDIXR(-3, RegA)
	b.LDRIX(RegA, -2)
	b.Shift(ShiftRL, RegA)
	b.LDIXR(-2, RegA)
	b.LDRIX(RegA, -1)
	b.Shift(ShiftRL, RegA)
	b.LDIXR(-1, RegA)

	// Trial subtract rem -= divisor (IX+8,9,6,7)
	b.LDRIX(RegA, -4)
	b.ALUIX(ALUSub, 8)
	b.LDRR(RegC, RegA)
	b.LDRIX(RegA, -3)
	b.ALUIX(ALUSbc, 9)
	b.LDRR(RegE, RegA)
	b.LDRIX(RegA, -2)
	b.ALUIX(ALUSbc, 6)
	b.LDRR(RegD, RegA)
	b.LDRIX(RegA, -1)
	b.ALUIX(ALUSbc, 7)
	b.JRCcLabel(CondC, noSub)
	// Commit subtracted remainder and set quotient bit 0!
	b.LDIXR(-1, RegA)
	b.LDIXR(-2, RegD)
	b.LDIXR(-3, RegE)
	b.LDIXR(-4, RegC)
	b.LDRIX(RegA, 2)
	b.INC8(RegA)
	b.LDIXR(2, RegA)
	b.Label(noSub)
	b.DJNZLabel(loop)

	if signed {
		b.POP(PushAF) // A = result sign byte
		doneSign := name + "_ds"
		b.BIT(7, RegA)
		b.JRCcLabel(CondZ, doneSign)
		if isMod {
			negSlot(-4, -3, -2, -1)
		} else {
			negSlot(2, 3, 4, 5)
		}
		b.Label(doneSign)
	}

	if isMod {
		b.POP(PushHL) // IX-4..IX-3 = remLo
		b.POP(PushDE) // IX-2..IX-1 = remHi
	} else {
		b.POP(PushBC) // drop rem
		b.POP(PushBC)
		b.LDRIX(RegL, 2)
		b.LDRIX(RegH, 3)
		b.LDRIX(RegE, 4)
		b.LDRIX(RegD, 5)
	}
	b.POPIX()
	b.POP(PushBC)
	b.POP(PushBC)
	b.POP(PushBC)
	b.POP(PushBC)
	b.JPIY()
}
