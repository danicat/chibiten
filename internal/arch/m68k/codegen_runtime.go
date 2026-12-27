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

func (cg *codegen) emitRuntimeHelpers() error {
	e := cg.em

	// 1. __rt_mul32(a, b uint32) uint32: stack args 4(SP)=a, 8(SP)=b -> D0.
	if err := cg.addSymbol(rtSymMul32, SecCode, uint32(e.PC())); err != nil {
		return err
	}
	_ = e.Move(SizeW, Disp(6, SP), Dn(D0))  // aL
	_ = e.Move(SizeW, Disp(10, SP), Dn(D1)) // bL
	_ = e.MulU(Dn(D1), D0)                  // aL * bL
	_ = e.Move(SizeW, Disp(4, SP), Dn(D1))  // aH
	_ = e.MulU(Disp(10, SP), D1)            // aH * bL
	_ = e.Swap(D1)
	_ = e.Clr(SizeW, Dn(D1))
	_ = e.Add(SizeL, Dn(D1), Dn(D0))
	_ = e.Move(SizeW, Disp(6, SP), Dn(D1)) // aL
	_ = e.MulU(Disp(8, SP), D1)            // aL * bH
	_ = e.Swap(D1)
	_ = e.Clr(SizeW, Dn(D1))
	_ = e.Add(SizeL, Dn(D1), Dn(D0))
	_ = e.Rts()

	// 2. __rt_udivmod32: D0=dividend, D1=divisor -> D0=quotient, D1=remainder.
	if err := cg.addSymbol(rtSymUDivMod32, SecCode, uint32(e.PC())); err != nil {
		return err
	}
	udivTrap := e.NewLabel()
	udiv32by16 := e.NewLabel()
	udivLargeDiv := e.NewLabel()
	udivGeneral := e.NewLabel()
	udivGE := e.NewLabel()
	udivLoop := e.NewLabel()
	udivNoCarry := e.NewLabel()
	udivNoSub := e.NewLabel()

	_ = e.Tst(SizeL, Dn(D1))
	_ = e.BccS(CondEQ, udivTrap)
	// Fast hardware path when divisor fits in 16 bits (1..65535).
	_ = e.CmpI(SizeL, 0xFFFF, Dn(D1))
	_ = e.BccS(CondHI, udivLargeDiv)
	_ = e.DivU(Dn(D1), D0)
	_ = e.BccS(CondVS, udiv32by16)
	// Quotient fits in 16 bits: D0 = rem16:quot16.
	_ = e.Move(SizeL, Dn(D0), Dn(D1))
	_ = e.Clr(SizeW, Dn(D1))
	_ = e.Swap(D1) // D1 = 0:rem16
	_ = e.Swap(D0)
	_ = e.Clr(SizeW, Dn(D0))
	_ = e.Swap(D0) // D0 = 0:quot16
	_ = e.Rts()

	_ = e.Bind(udivTrap)
	_ = e.MoveToSR(Imm(0x2700))
	_ = e.Stop(0x2700)
	_ = e.BraS(udivTrap)

	// 32 / 16 unsigned division when quotient >= 65536 (DIVU overflow leaves D0 unchanged).
	// qH = aH / b, rH = aH % b; then qL = ((rH << 16) | aL) / b, r = rem.
	_ = e.Bind(udiv32by16)
	_ = e.Move(SizeL, Dn(D2), PreDec(SP))
	_ = e.Move(SizeW, Dn(D0), Dn(D2)) // D2.W = aL
	_ = e.Clr(SizeW, Dn(D0))
	_ = e.Swap(D0)                    // D0 = 0:aH
	_ = e.DivU(Dn(D1), D0)            // D0 = rH:qH (never overflows: aH <= 65535, b >= 1)
	_ = e.Swap(D2)                    // D2 = aL:xxxx
	_ = e.Move(SizeW, Dn(D0), Dn(D2)) // D2 = aL:qH
	_ = e.Swap(D2)                    // D2 = qH:aL
	_ = e.Move(SizeW, Dn(D2), Dn(D0)) // D0 = rH:aL (preserves rH in high word)
	_ = e.DivU(Dn(D1), D0)            // D0 = r:qL (never overflows: rH < b)
	_ = e.Move(SizeW, Dn(D0), Dn(D2)) // D2 = qH:qL
	_ = e.Clr(SizeW, Dn(D0))
	_ = e.Swap(D0)
	_ = e.Move(SizeL, Dn(D0), Dn(D1)) // D1 = 0:r
	_ = e.Move(SizeL, Dn(D2), Dn(D0)) // D0 = qH:qL
	_ = e.Move(SizeL, PostInc(SP), Dn(D2))
	_ = e.Rts()

	// Divisor > 65535: handle >= 0x80000000 in O(1), else general 32-bit shift-subtract.
	_ = e.Bind(udivLargeDiv)
	_ = e.Tst(SizeL, Dn(D1))
	_ = e.BccS(CondPL, udivGeneral)
	// Divisor >= 0x80000000: quotient is 0 or 1.
	_ = e.Cmp(SizeL, Dn(D1), D0)
	_ = e.BccS(CondHS, udivGE)
	_ = e.Move(SizeL, Dn(D0), Dn(D1))
	_ = e.MoveQ(0, D0)
	_ = e.Rts()
	_ = e.Bind(udivGE)
	_ = e.Sub(SizeL, Dn(D1), Dn(D0))
	_ = e.Move(SizeL, Dn(D0), Dn(D1))
	_ = e.MoveQ(1, D0)
	_ = e.Rts()

	_ = e.Bind(udivGeneral)
	_ = e.MoveMToMem(SizeL, MaskD2|MaskD3, PreDec(SP))
	_ = e.Clr(SizeL, Dn(D2))
	_ = e.MoveQ(31, D3)
	_ = e.Bind(udivLoop)
	_ = e.LslImm(SizeL, 1, D2)
	_ = e.LslImm(SizeL, 1, D0)
	_ = e.BccS(CondCC, udivNoCarry)
	_ = e.AddQ(SizeL, 1, Dn(D2))
	_ = e.Bind(udivNoCarry)
	_ = e.Cmp(SizeL, Dn(D1), D2)
	_ = e.BccS(CondCS, udivNoSub)
	_ = e.Sub(SizeL, Dn(D1), Dn(D2))
	_ = e.AddQ(SizeL, 1, Dn(D0))
	_ = e.Bind(udivNoSub)
	_ = e.DBcc(CondRA, D3, udivLoop)
	_ = e.Move(SizeL, Dn(D2), Dn(D1))
	_ = e.MoveMFromMem(SizeL, PostInc(SP), MaskD2|MaskD3)
	_ = e.Rts()

	// 3. __rt_div32u(a, b uint32) uint32
	if err := cg.addSymbol(rtSymDiv32u, SecCode, uint32(e.PC())); err != nil {
		return err
	}
	_ = e.Move(SizeL, Disp(4, SP), Dn(D0))
	_ = e.Move(SizeL, Disp(8, SP), Dn(D1))
	_ = cg.emitTailJump(rtSymUDivMod32)

	// 4. __rt_mod32u(a, b uint32) uint32
	if err := cg.addSymbol(rtSymMod32u, SecCode, uint32(e.PC())); err != nil {
		return err
	}
	_ = e.Move(SizeL, Disp(4, SP), Dn(D0))
	_ = e.Move(SizeL, Disp(8, SP), Dn(D1))
	_ = cg.emitJsrSymbol(rtSymUDivMod32)
	_ = e.Move(SizeL, Dn(D1), Dn(D0))
	_ = e.Rts()

	// 5. __rt_sdivmod32: D0=a, D1=b -> D0=quotient, D1=remainder.
	if err := cg.addSymbol(rtSymSDivMod32, SecCode, uint32(e.PC())); err != nil {
		return err
	}
	sPosA := e.NewLabel()
	sPosB := e.NewLabel()
	sPosQ := e.NewLabel()
	sPosR := e.NewLabel()

	_ = e.Move(SizeL, Dn(D2), PreDec(SP))
	_ = e.MoveQ(0, D2)
	_ = e.Tst(SizeL, Dn(D0))
	_ = e.BccS(CondPL, sPosA)
	_ = e.Neg(SizeL, Dn(D0))
	_ = e.EorI(SizeB, 3, Dn(D2))
	_ = e.Bind(sPosA)
	_ = e.Tst(SizeL, Dn(D1))
	_ = e.BccS(CondPL, sPosB)
	_ = e.Neg(SizeL, Dn(D1))
	_ = e.EorI(SizeB, 2, Dn(D2))
	_ = e.Bind(sPosB)
	_ = cg.emitJsrSymbol(rtSymUDivMod32)
	_ = e.BtstImm(1, Dn(D2))
	_ = e.BccS(CondEQ, sPosQ)
	_ = e.Neg(SizeL, Dn(D0))
	_ = e.Bind(sPosQ)
	_ = e.BtstImm(0, Dn(D2))
	_ = e.BccS(CondEQ, sPosR)
	_ = e.Neg(SizeL, Dn(D1))
	_ = e.Bind(sPosR)
	_ = e.Move(SizeL, PostInc(SP), Dn(D2))
	_ = e.Rts()

	// 6. __rt_div32s(a, b int32) int32
	if err := cg.addSymbol(rtSymDiv32s, SecCode, uint32(e.PC())); err != nil {
		return err
	}
	_ = e.Move(SizeL, Disp(4, SP), Dn(D0))
	_ = e.Move(SizeL, Disp(8, SP), Dn(D1))
	_ = cg.emitTailJump(rtSymSDivMod32)

	// 7. __rt_mod32s(a, b int32) int32
	if err := cg.addSymbol(rtSymMod32s, SecCode, uint32(e.PC())); err != nil {
		return err
	}
	_ = e.Move(SizeL, Disp(4, SP), Dn(D0))
	_ = e.Move(SizeL, Disp(8, SP), Dn(D1))
	_ = cg.emitJsrSymbol(rtSymSDivMod32)
	_ = e.Move(SizeL, Dn(D1), Dn(D0))
	_ = e.Rts()

	// 8. __rt_memcpy(dst, src, len uint32) dst: 4(SP)=dst, 8(SP)=src, 12(SP)=len.
	// Overlap-safe (memmove semantics): copies backward via -(A0), -(A1) when dst > src && dst-src < len.
	if err := cg.addSymbol(rtSymMemcpy, SecCode, uint32(e.PC())); err != nil {
		return err
	}
	mcDone := e.NewLabel()
	mcForward := e.NewLabel()
	mcBackLoop := e.NewLabel()
	mcByteLoop := e.NewLabel()
	mcFastLongs := e.NewLabel()
	mcTailWords := e.NewLabel()
	mcTailByte := e.NewLabel()

	_ = e.MoveA(SizeL, Disp(4, SP), A1)
	_ = e.MoveA(SizeL, Disp(8, SP), A0)
	_ = e.Move(SizeL, Disp(12, SP), Dn(D0))
	_ = e.BccW(CondEQ, mcDone)
	_ = e.CmpA(SizeL, An(A0), A1)
	_ = e.BccW(CondEQ, mcDone)
	_ = e.BccS(CondCS, mcForward) // dst < src -> safe to copy forward
	_ = e.Move(SizeL, An(A1), Dn(D1))
	_ = e.Sub(SizeL, An(A0), Dn(D1))
	_ = e.Cmp(SizeL, Dn(D0), D1)
	_ = e.BccS(CondHS, mcForward) // dst - src >= len -> non-overlapping
	_ = e.AddA(SizeL, Dn(D0), A0)
	_ = e.AddA(SizeL, Dn(D0), A1)
	_ = e.Bind(mcBackLoop)
	_ = e.Move(SizeB, PreDec(A0), PreDec(A1))
	_ = e.SubQ(SizeL, 1, Dn(D0))
	_ = e.BccS(CondNE, mcBackLoop)
	_ = e.BraW(mcDone)

	_ = e.Bind(mcForward)
	_ = e.Move(SizeL, Disp(4, SP), Dn(D1))
	_ = e.Or(SizeL, Disp(8, SP), Dn(D1))
	_ = e.BtstImm(0, Dn(D1))
	_ = e.BccS(CondNE, mcByteLoop)

	mcUnrollLoop := e.NewLabel()
	_ = e.CmpI(SizeL, 16, Dn(D0))
	_ = e.BccS(CondCS, mcFastLongs)
	_ = e.Move(SizeL, Dn(D0), Dn(D1))
	_ = e.LsrImm(SizeL, 4, D1)
	_ = e.CmpI(SizeL, 65536, Dn(D1))
	_ = e.BccS(CondHS, mcFastLongs)
	_ = e.AndI(SizeL, 15, Dn(D0))
	_ = e.SubQ(SizeW, 1, Dn(D1))
	_ = e.Bind(mcUnrollLoop)
	_ = e.Move(SizeL, PostInc(A0), PostInc(A1))
	_ = e.Move(SizeL, PostInc(A0), PostInc(A1))
	_ = e.Move(SizeL, PostInc(A0), PostInc(A1))
	_ = e.Move(SizeL, PostInc(A0), PostInc(A1))
	_ = e.DBcc(CondRA, D1, mcUnrollLoop)

	_ = e.Bind(mcFastLongs)
	_ = e.CmpI(SizeL, 4, Dn(D0))
	_ = e.BccS(CondCS, mcTailWords)
	_ = e.Move(SizeL, PostInc(A0), PostInc(A1))
	_ = e.SubQ(SizeL, 4, Dn(D0))
	_ = e.BraS(mcFastLongs)

	_ = e.Bind(mcTailWords)
	_ = e.CmpI(SizeL, 2, Dn(D0))
	_ = e.BccS(CondCS, mcTailByte)
	_ = e.Move(SizeW, PostInc(A0), PostInc(A1))
	_ = e.SubQ(SizeL, 2, Dn(D0))

	_ = e.Bind(mcTailByte)
	_ = e.Tst(SizeL, Dn(D0))
	_ = e.BccS(CondEQ, mcDone)
	_ = e.Move(SizeB, PostInc(A0), PostInc(A1))
	_ = e.BraS(mcDone)

	_ = e.Bind(mcByteLoop)
	_ = e.Move(SizeB, PostInc(A0), PostInc(A1))
	_ = e.SubQ(SizeL, 1, Dn(D0))
	_ = e.BccS(CondNE, mcByteLoop)

	_ = e.Bind(mcDone)
	_ = e.Move(SizeL, Disp(4, SP), Dn(D0))
	_ = e.MoveA(SizeL, Dn(D0), A0)
	_ = e.Rts()

	// 9. __rt_memset(dst, val, len uint32) dst: 4(SP)=dst, 11(SP)=byte val, 12(SP)=len.
	if err := cg.addSymbol(rtSymMemset, SecCode, uint32(e.PC())); err != nil {
		return err
	}
	msDone := e.NewLabel()
	msEven := e.NewLabel()
	msLongs := e.NewLabel()
	msTailW := e.NewLabel()
	msTailB := e.NewLabel()

	_ = e.MoveA(SizeL, Disp(4, SP), A0)
	_ = e.Move(SizeL, Disp(12, SP), Dn(D0))
	_ = e.BccS(CondEQ, msDone)
	_ = e.BtstImm(0, Disp(7, SP))
	_ = e.BccS(CondEQ, msEven)
	_ = e.Move(SizeB, Disp(11, SP), PostInc(A0))
	_ = e.SubQ(SizeL, 1, Dn(D0))
	_ = e.BccS(CondEQ, msDone)

	_ = e.Bind(msEven)
	_ = e.Move(SizeB, Disp(11, SP), Dn(D1))
	_ = e.LslImm(SizeW, 8, D1)
	_ = e.Move(SizeB, Disp(11, SP), Dn(D1))
	_ = e.Move(SizeW, Dn(D1), PreDec(SP))
	_ = e.Move(SizeW, Dn(D1), PreDec(SP))
	_ = e.Move(SizeL, PostInc(SP), Dn(D1))

	msUnrollLoop := e.NewLabel()
	_ = e.CmpI(SizeL, 16, Dn(D0))
	_ = e.BccS(CondCS, msLongs)
	_ = e.CmpI(SizeL, 0x100000, Dn(D0))
	_ = e.BccS(CondHS, msLongs)
	_ = e.Move(SizeL, Dn(D2), PreDec(SP))
	_ = e.Move(SizeL, Dn(D0), Dn(D2))
	_ = e.LsrImm(SizeL, 4, D2)
	_ = e.AndI(SizeL, 15, Dn(D0))
	_ = e.SubQ(SizeW, 1, Dn(D2))
	_ = e.Bind(msUnrollLoop)
	_ = e.Move(SizeL, Dn(D1), PostInc(A0))
	_ = e.Move(SizeL, Dn(D1), PostInc(A0))
	_ = e.Move(SizeL, Dn(D1), PostInc(A0))
	_ = e.Move(SizeL, Dn(D1), PostInc(A0))
	_ = e.DBcc(CondRA, D2, msUnrollLoop)
	_ = e.Move(SizeL, PostInc(SP), Dn(D2))

	_ = e.Bind(msLongs)
	_ = e.CmpI(SizeL, 4, Dn(D0))
	_ = e.BccS(CondCS, msTailW)
	_ = e.Move(SizeL, Dn(D1), PostInc(A0))
	_ = e.SubQ(SizeL, 4, Dn(D0))
	_ = e.BraS(msLongs)

	_ = e.Bind(msTailW)
	_ = e.CmpI(SizeL, 2, Dn(D0))
	_ = e.BccS(CondCS, msTailB)
	_ = e.Move(SizeW, Dn(D1), PostInc(A0))
	_ = e.SubQ(SizeL, 2, Dn(D0))

	_ = e.Bind(msTailB)
	_ = e.Tst(SizeL, Dn(D0))
	_ = e.BccS(CondEQ, msDone)
	_ = e.Move(SizeB, Dn(D1), PostInc(A0))

	_ = e.Bind(msDone)
	_ = e.Move(SizeL, Disp(4, SP), Dn(D0))
	_ = e.MoveA(SizeL, Dn(D0), A0)
	_ = e.Rts()

	// 10. __rt_trap: shared fatal trap loop.
	if err := cg.addSymbol(rtSymTrap, SecCode, uint32(e.PC())); err != nil {
		return err
	}
	trapLoop := e.NewLabel()
	_ = e.Bind(trapLoop)
	_ = e.MoveToSR(Imm(0x2700))
	_ = e.Stop(0x2700)
	_ = e.BraS(trapLoop)

	if cg.needZX0 {
		if err := cg.emitRuntimeZX0(); err != nil {
			return err
		}
	}
	if cg.needUFTC {
		if err := cg.emitRuntimeUFTC(); err != nil {
			return err
		}
	}

	return e.Err()
}

// emitAddXReg emits base-68000 ADDX.<sz> src, dst (1101 dst 1 sz 000 src).
func emitAddXReg(e *Emitter, sz Size, src, dst DReg) error {
	var szBits uint16
	switch sz {
	case SizeB:
		szBits = 0
	case SizeW:
		szBits = 1
	case SizeL:
		szBits = 2
	}
	return e.EmitWord(0xD100 | (uint16(dst) << 9) | (szBits << 6) | uint16(src))
}

// emitRuntimeZX0 emits __rt_zx0_unpack(dstPtr, dstLen, srcPtr, srcLen) -> D0 (outPos).
// Stack args: 4(SP)=dstPtr, 8(SP)=dstLen, 12(SP)=srcPtr, 16(SP)=srcLen.
// Uses an inline sentinel-bit reader (`add.b d2,d2; bne.s +; ...; move.b (a0)+,d2; addx.b d2,d2`)
// with ADDX.L Elias accumulation, zero BSR/RTS calls inside the decompression loop,
// tracked remaining dstRem (D5), and fast unrolled match copy paths.
func (cg *codegen) emitRuntimeZX0() error {
	e := cg.em
	if err := cg.addSymbol(rtSymZX0Unpack, SecCode, uint32(e.PC())); err != nil {
		return err
	}

	zx0Literals := e.NewLabel()
	zx0LitMulti := e.NewLabel()
	zx0LitElias := e.NewLabel()
	zx0LitLoop := e.NewLabel()
	zx0AfterLit := e.NewLabel()
	zx0RepMulti := e.NewLabel()
	zx0RepElias := e.NewLabel()
	zx0DoMatch := e.NewLabel()
	zx0MatchShort := e.NewLabel()
	zx0MatchLong := e.NewLabel()
	zx0AfterMatch := e.NewLabel()
	zx0NewOffset := e.NewLabel()
	zx0OffMulti := e.NewLabel()
	zx0OffElias := e.NewLabel()
	zx0OffMSBReady := e.NewLabel()
	zx0OffHaveMSB := e.NewLabel()
	zx0MLenElias := e.NewLabel()
	zx0NewOffLen2 := e.NewLabel()
	zx0Done := e.NewLabel()
	zx0Trap1 := e.NewLabel()
	zx0Trap2 := e.NewLabel()
	zx0Trap3 := e.NewLabel()
	zx0Trap := e.NewLabel()

	// emitReadBit shifts the next MSB bit from D2.B into both Carry (C) and Extend (X).
	// D2.B carries a trailing sentinel '1' bit: when ADD.B D2,D2 produces Z=1, the sentinel
	// just shifted out into X=1; CMPA/BHS/MOVE.B all preserve X=1, so ADDX.B D2,D2 shifts
	// the new byte's MSB into C/X and inserts the new sentinel '1' at bit 0.
	emitReadBit := func(trapLbl Label) {
		have := e.NewLabel()
		_ = e.Add(SizeB, Dn(D2), Dn(D2))
		_ = e.BccS(CondNE, have)
		_ = e.CmpA(SizeL, An(A2), A0)
		_ = e.BccS(CondHS, trapLbl)
		_ = e.Move(SizeB, PostInc(A0), Dn(D2))
		_ = emitAddXReg(e, SizeB, D2, D2)
		_ = e.Bind(have)
	}

	// emitEliasTail decodes the remainder of a non-inverted Elias gamma code into D4 starting from D4=1.
	emitEliasTail := func(loopLbl Label, trapLbl Label) {
		_ = e.MoveQ(1, D4)
		_ = e.Bind(loopLbl)
		emitReadBit(trapLbl)
		_ = emitAddXReg(e, SizeL, D4, D4)
		_ = e.BccS(CondMI, trapLbl)
		emitReadBit(trapLbl)
		_ = e.BccS(CondCC, loopLbl)
	}

	// emitEliasInvTail decodes an inverted Elias gamma code into D4 using ~val accumulation:
	// starting at D4 = -2 (~1), ADDX.L D4,D4 shifts raw bit r into ~(2*val + (1-r)); NOT.L yields val.
	emitEliasInvTail := func(loopLbl Label, trapLbl Label) {
		_ = e.MoveQ(-2, D4)
		_ = e.Bind(loopLbl)
		emitReadBit(trapLbl)
		_ = emitAddXReg(e, SizeL, D4, D4)
		_ = e.BccS(CondPL, trapLbl)
		emitReadBit(trapLbl)
		_ = e.BccS(CondCC, loopLbl)
		_ = e.Not(SizeL, Dn(D4))
	}

	// Save D2-D5/A2/A4/A5 (7 regs = 28 bytes; stack args shift by +28).
	const zx0SaveMask = MaskD2 | MaskD3 | MaskD4 | MaskD5 | MaskA2 | MaskA4 | MaskA5
	_ = e.MoveMToMem(SizeL, zx0SaveMask, PreDec(SP))
	_ = e.Move(SizeL, Disp(44, SP), Dn(D0)) // srcLen
	_ = e.Tst(SizeL, Dn(D0))
	_ = e.BccW(CondLE, zx0Trap)
	_ = e.Move(SizeL, Disp(36, SP), Dn(D5)) // dstRem = dstLen
	_ = e.Tst(SizeL, Dn(D5))
	_ = e.BccW(CondLT, zx0Trap)

	_ = e.MoveA(SizeL, Disp(32, SP), A1) // dstCur
	_ = e.MoveA(SizeL, An(A1), A4)       // dstStart
	_ = e.MoveA(SizeL, Disp(40, SP), A0) // srcCur
	_ = e.MoveA(SizeL, An(A0), A2)
	_ = e.AddA(SizeL, Dn(D0), A2) // srcEnd
	_ = e.MoveQ(1, D1)            // lastOffset = 1
	_ = e.MoveQ(-128, D2)         // bitBuf = 0x80 (sentinel only -> triggers refill on 1st bit)
	_ = e.MoveQ(0, D3)            // bit index 0 for BTST in long copy alignment check

	// Main decompression loop: starts with literals block.
	_ = e.Bind(zx0Literals)
	emitReadBit(zx0Trap1)
	_ = e.BccS(CondCC, zx0LitMulti)
	// Fast path: 1-byte literal (first control bit == 1).
	_ = e.CmpA(SizeL, An(A2), A0)
	_ = e.BccS(CondHS, zx0Trap1)
	_ = e.SubQ(SizeL, 1, Dn(D5))
	_ = e.BccS(CondCS, zx0Trap1)
	_ = e.Move(SizeB, PostInc(A0), PostInc(A1))
	_ = e.BraS(zx0AfterLit)

	// Local short-branch trap trampoline for literal section.
	_ = e.Bind(zx0Trap1)
	_ = e.BraW(zx0Trap)

	_ = e.Bind(zx0LitMulti)
	emitEliasTail(zx0LitElias, zx0Trap1)
	_ = e.Move(SizeL, An(A2), Dn(D0))
	_ = e.Sub(SizeL, An(A0), Dn(D0))
	_ = e.Cmp(SizeL, Dn(D4), D0)
	_ = e.BccS(CondCS, zx0Trap1)
	_ = e.Sub(SizeL, Dn(D4), Dn(D5))
	_ = e.BccS(CondCS, zx0Trap1)
	_ = e.SubQ(SizeL, 1, Dn(D4))
	_ = e.Move(SizeL, Dn(D4), Dn(D0))
	_ = e.Swap(D0)
	_ = e.Bind(zx0LitLoop)
	_ = e.Move(SizeB, PostInc(A0), PostInc(A1))
	_ = e.DBcc(CondRA, D4, zx0LitLoop)
	_ = e.DBcc(CondRA, D0, zx0LitLoop)

	// Next block: 0 = rep-match (using lastOffset D1), 1 = new-offset match.
	_ = e.Bind(zx0AfterLit)
	emitReadBit(zx0Trap2)
	_ = e.BccS(CondCS, zx0NewOffset)

	// Rep-match: lastOffset D1 is already validated (1 <= D1 <= outPos).
	emitReadBit(zx0Trap2)
	_ = e.BccS(CondCC, zx0RepMulti)
	// Fast path: 1-byte rep-match.
	_ = e.SubQ(SizeL, 1, Dn(D5))
	_ = e.BccS(CondCS, zx0Trap2)
	_ = e.MoveA(SizeL, An(A1), A5)
	_ = e.SubA(SizeL, Dn(D1), A5)
	_ = e.Move(SizeB, Ind(A5), PostInc(A1))
	_ = e.BraS(zx0AfterMatch)

	// Local short-branch trap trampoline for rep/match section.
	_ = e.Bind(zx0Trap2)
	_ = e.BraW(zx0Trap)

	_ = e.Bind(zx0RepMulti)
	emitEliasTail(zx0RepElias, zx0Trap2)
	_ = e.MoveA(SizeL, An(A1), A5)
	_ = e.SubA(SizeL, Dn(D1), A5)
	// Fall through directly into zx0DoMatch (A5 = A1 - D1 already set and validated).

	// zx0DoMatch: copy D4 bytes (>= 2) from A5 (= A1 - D1, >= A4) to A1.
	_ = e.Bind(zx0DoMatch)
	_ = e.Sub(SizeL, Dn(D4), Dn(D5))
	_ = e.BccS(CondCS, zx0Trap2)
	_ = e.MoveQ(7, D0)
	_ = e.Cmp(SizeL, Dn(D4), D0) // 7 - D4: Carry set iff D4 >= 8
	_ = e.BccW(CondCS, zx0MatchLong)
	// Short match (2..7 bytes): single word DBRA with zero outer-loop overhead.
	_ = e.SubQ(SizeW, 1, Dn(D4))
	_ = e.Bind(zx0MatchShort)
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.DBcc(CondRA, D4, zx0MatchShort)

	// Consecutive new-offset matches loop until next bit is 0 (literals).
	_ = e.Bind(zx0AfterMatch)
	emitReadBit(zx0Trap3)
	_ = e.BccW(CondCC, zx0Literals)

	// New-offset match: decode inverted Elias MSB; 256 signals EOF.
	_ = e.Bind(zx0NewOffset)
	emitReadBit(zx0Trap3)
	_ = e.BccS(CondCC, zx0OffMulti)
	// Fast path: msb == 1 -> D1 = 128.
	_ = e.MoveQ(127, D1)
	_ = e.AddQ(SizeW, 1, Dn(D1))
	_ = e.BraS(zx0OffHaveMSB)

	// Local short-branch trap trampoline for after-match / offset-MSB section.
	_ = e.Bind(zx0Trap3)
	_ = e.BraW(zx0Trap)

	_ = e.Bind(zx0OffMulti)
	emitEliasInvTail(zx0OffElias, zx0Trap3)
	_ = e.CmpI(SizeL, 256, Dn(D4))
	_ = e.BccS(CondCS, zx0OffMSBReady) // fast path: msb < 256 (all offsets <= 32 KB)
	_ = e.BccW(CondEQ, zx0Done)
	_ = e.CmpI(SizeL, 0x01000000, Dn(D4))
	_ = e.BccS(CondHI, zx0Trap3)
	_ = e.Bind(zx0OffMSBReady)
	_ = e.LslImm(SizeL, 7, D4)
	_ = e.Move(SizeL, Dn(D4), Dn(D1))

	// D1 = msb << 7. Read low byte: offset = (msb << 7) - (low >> 1), bit 0 selects len=2 vs Elias+1.
	_ = e.Bind(zx0OffHaveMSB)
	_ = e.CmpA(SizeL, An(A2), A0)
	_ = e.BccS(CondHS, zx0Trap)
	_ = e.MoveQ(0, D0)
	_ = e.Move(SizeB, PostInc(A0), Dn(D0))
	_ = e.LsrImm(SizeW, 1, D0) // Carry = low & 1, D0 = low >> 1
	_ = e.BccS(CondCS, zx0NewOffLen2)

	// low & 1 == 0: compute lastOffset, set & validate A5 = A1 - D1 >= A4, decode readEliasPrefix() + 1.
	_ = e.Sub(SizeL, Dn(D0), Dn(D1))
	_ = e.MoveA(SizeL, An(A1), A5)
	_ = e.SubA(SizeL, Dn(D1), A5)
	_ = e.CmpA(SizeL, An(A4), A5)
	_ = e.BccS(CondLT, zx0Trap)
	emitEliasTail(zx0MLenElias, zx0Trap)
	_ = e.AddQ(SizeL, 1, Dn(D4))
	_ = e.BraW(zx0DoMatch)

	// low & 1 == 1: fast 2-byte match.
	_ = e.Bind(zx0NewOffLen2)
	_ = e.Sub(SizeL, Dn(D0), Dn(D1))
	_ = e.MoveA(SizeL, An(A1), A5)
	_ = e.SubA(SizeL, Dn(D1), A5)
	_ = e.CmpA(SizeL, An(A4), A5)
	_ = e.BccS(CondLT, zx0Trap)
	_ = e.SubQ(SizeL, 2, Dn(D5))
	_ = e.BccS(CondCS, zx0Trap)
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.BraW(zx0AfterMatch)

	_ = e.Bind(zx0Trap)
	if err := cg.emitTailJump(rtSymTrap); err != nil {
		return err
	}

	_ = e.Bind(zx0Done)
	_ = e.Move(SizeL, An(A1), Dn(D0))
	_ = e.Sub(SizeL, An(A4), Dn(D0))
	_ = e.MoveMFromMem(SizeL, PostInc(SP), zx0SaveMask)
	_ = e.Rts()

	// Out-of-line fast long-match copy (D4 >= 8, A5 = A1 - D1 already validated, D5 already updated).
	zx0MatchNotRLE := e.NewLabel()
	zx0RLEEven := e.NewLabel()
	zx0RLELoop8 := e.NewLabel()
	zx0RLETail := e.NewLabel()
	zx0RLETailLoop := e.NewLabel()
	zx0LongEven := e.NewLabel()
	zx0LongLoop8 := e.NewLabel()
	zx0LongTail := e.NewLabel()
	zx0LongTailLoop := e.NewLabel()
	zx0ByteUnroll := e.NewLabel()
	zx0Byte4 := e.NewLabel()
	zx0ByteTail := e.NewLabel()

	_ = e.Bind(zx0MatchLong)
	_ = e.MoveQ(1, D0)
	_ = e.Cmp(SizeL, Dn(D1), D0)
	_ = e.BccS(CondNE, zx0MatchNotRLE)

	// RLE fill (offset == 1, D4 >= 8): align A1 even, then 4x MOVE.W D0, (A1)+ (8 B/iter).
	_ = e.Move(SizeL, An(A1), Dn(D0))
	_ = e.BtstReg(D3, Dn(D0))
	_ = e.BccS(CondEQ, zx0RLEEven)
	_ = e.Move(SizeB, Ind(A5), PostInc(A1))
	_ = e.SubQ(SizeL, 1, Dn(D4))
	_ = e.Bind(zx0RLEEven)
	_ = e.Move(SizeB, Ind(A5), Dn(D0))
	_ = e.LslImm(SizeW, 8, D0)
	_ = e.Move(SizeB, Ind(A5), Dn(D0))
	_ = e.SubQ(SizeL, 8, Dn(D4))
	_ = e.BccS(CondCS, zx0RLETail)
	_ = e.Bind(zx0RLELoop8)
	_ = e.Move(SizeW, Dn(D0), PostInc(A1))
	_ = e.Move(SizeW, Dn(D0), PostInc(A1))
	_ = e.Move(SizeW, Dn(D0), PostInc(A1))
	_ = e.Move(SizeW, Dn(D0), PostInc(A1))
	_ = e.SubQ(SizeL, 8, Dn(D4))
	_ = e.BccS(CondCC, zx0RLELoop8)
	_ = e.Bind(zx0RLETail)
	_ = e.AddQ(SizeW, 7, Dn(D4))
	_ = e.BccW(CondMI, zx0AfterMatch)
	_ = e.Bind(zx0RLETailLoop)
	_ = e.Move(SizeB, Dn(D0), PostInc(A1))
	_ = e.DBcc(CondRA, D4, zx0RLETailLoop)
	_ = e.BraW(zx0AfterMatch)

	// Non-RLE long match (D4 >= 8): if offset >= 4 and even, A5 and A1 share parity -> 2x MOVE.L (8 B/iter).
	_ = e.Bind(zx0MatchNotRLE)
	_ = e.MoveQ(3, D0)
	_ = e.Cmp(SizeL, Dn(D1), D0) // 3 - D1: Carry set iff D1 >= 4
	_ = e.BccS(CondCC, zx0ByteUnroll)
	_ = e.BtstReg(D3, Dn(D1))
	_ = e.BccS(CondNE, zx0ByteUnroll)
	_ = e.Move(SizeL, An(A1), Dn(D0))
	_ = e.BtstReg(D3, Dn(D0))
	_ = e.BccS(CondEQ, zx0LongEven)
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.SubQ(SizeL, 1, Dn(D4))
	_ = e.Bind(zx0LongEven)
	_ = e.SubQ(SizeL, 8, Dn(D4))
	_ = e.BccS(CondCS, zx0LongTail)
	_ = e.Bind(zx0LongLoop8)
	_ = e.Move(SizeL, PostInc(A5), PostInc(A1))
	_ = e.Move(SizeL, PostInc(A5), PostInc(A1))
	_ = e.SubQ(SizeL, 8, Dn(D4))
	_ = e.BccS(CondCC, zx0LongLoop8)
	_ = e.Bind(zx0LongTail)
	_ = e.AddQ(SizeW, 7, Dn(D4))
	_ = e.BccW(CondMI, zx0AfterMatch)
	_ = e.Bind(zx0LongTailLoop)
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.DBcc(CondRA, D4, zx0LongTailLoop)
	_ = e.BraW(zx0AfterMatch)

	// Odd offset or offset 2..3 (D4 >= 8): 4x unrolled byte copy.
	_ = e.Bind(zx0ByteUnroll)
	_ = e.SubQ(SizeL, 4, Dn(D4))
	_ = e.Bind(zx0Byte4)
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.SubQ(SizeL, 4, Dn(D4))
	_ = e.BccS(CondCC, zx0Byte4)
	_ = e.AddQ(SizeW, 3, Dn(D4))
	_ = e.BccW(CondMI, zx0AfterMatch)
	_ = e.Bind(zx0ByteTail)
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.DBcc(CondRA, D4, zx0ByteTail)
	_ = e.BraW(zx0AfterMatch)

	return nil
}

// emitRuntimeUFTC emits __rt_uftc_unpack(dstPtr, dstLen, srcPtr, srcLen, startTile, numTiles).
// Stack args: 4(SP)=dstPtr, 8(SP)=dstLen, 12(SP)=srcPtr, 16(SP)=srcLen, 20(SP)=startTile, 24(SP)=numTiles.
func (cg *codegen) emitRuntimeUFTC() error {
	e := cg.em
	if err := cg.addSymbol(rtSymUFTCUnpack, SecCode, uint32(e.PC())); err != nil {
		return err
	}

	uftcStart := e.NewLabel()
	uftcEvenLoop := e.NewLabel()
	uftcOddLoop := e.NewLabel()
	uftcOddTop := e.NewLabel()
	uftcOddBot := e.NewLabel()
	uftcDone := e.NewLabel()
	uftcTrap := e.NewLabel()

	// Early return if numTiles == 0.
	_ = e.Move(SizeL, Disp(24, SP), Dn(D0))
	_ = e.BccS(CondNE, uftcStart)
	_ = e.Rts()
	_ = e.Bind(uftcStart)

	// Save D2-D7/A2-A5 (10 regs = 40 bytes; stack args shift by +40).
	_ = e.MoveMToMem(SizeL, MaskD2|MaskD3|MaskD4|MaskD5|MaskD6|MaskD7|MaskA2|MaskA3|MaskA4|MaskA5, PreDec(SP))
	_ = e.Move(SizeL, Disp(56, SP), Dn(D3)) // srcLen
	_ = e.CmpI(SizeL, 2, Dn(D3))
	_ = e.BccW(CondLT, uftcTrap)
	_ = e.Move(SizeL, Disp(48, SP), Dn(D4)) // dstLen
	_ = e.BccW(CondLT, uftcTrap)

	_ = e.MoveA(SizeL, Disp(52, SP), A0) // srcPtr
	_ = e.MoveA(SizeL, Disp(44, SP), A1) // dstPtr

	// dictSize := (uint32(in[0]) << 8) | uint32(in[1]) (byte-safe for any srcPtr alignment).
	_ = e.MoveQ(0, D2)
	_ = e.Move(SizeB, Ind(A0), Dn(D2))
	_ = e.LslImm(SizeW, 8, D2)
	_ = e.Move(SizeB, Disp(1, A0), Dn(D2))
	_ = e.CmpI(SizeL, 8, Dn(D2))
	_ = e.BccW(CondCS, uftcTrap)
	_ = e.BtstImm(0, Dn(D2))
	_ = e.BccW(CondNE, uftcTrap)

	// dictEnd = 2 + dictSize; check dictEnd <= srcLen.
	_ = e.Move(SizeL, Dn(D2), Dn(D5))
	_ = e.AddQ(SizeL, 2, Dn(D5))
	_ = e.Cmp(SizeL, Dn(D3), D5)
	_ = e.BccW(CondHI, uftcTrap)

	// needStream = (startTile + numTiles) * 8; check srcLen - dictEnd >= needStream.
	_ = e.Move(SizeL, Disp(60, SP), Dn(D0))
	_ = e.Move(SizeL, Disp(64, SP), Dn(D7))
	_ = e.Add(SizeL, Dn(D7), Dn(D0))
	_ = e.LslImm(SizeL, 3, D0)
	_ = e.Sub(SizeL, Dn(D5), Dn(D3))
	_ = e.Cmp(SizeL, Dn(D0), D3)
	_ = e.BccW(CondCS, uftcTrap)

	// needOut = numTiles * 32; check dstLen >= needOut.
	_ = e.Move(SizeL, Dn(D7), Dn(D0))
	_ = e.LslImm(SizeL, 5, D0)
	_ = e.Cmp(SizeL, Dn(D0), D4)
	_ = e.BccW(CondCS, uftcTrap)

	// A2 = dictBase (srcPtr + 2), A3 = refPtr (srcPtr + dictEnd + startTile*8), D6 = dictSize - 8.
	_ = e.Lea(Disp(2, A0), A2)
	_ = e.MoveA(SizeL, An(A0), A3)
	_ = e.AddA(SizeL, Dn(D5), A3)
	_ = e.Move(SizeL, Disp(60, SP), Dn(D0))
	_ = e.LslImm(SizeL, 3, D0)
	_ = e.AddA(SizeL, Dn(D0), A3)
	_ = e.Move(SizeL, Dn(D2), Dn(D6))
	_ = e.SubQ(SizeL, 8, Dn(D6))
	_ = e.SubQ(SizeW, 1, Dn(D7)) // DBRA count = numTiles - 1

	// Use fast word-aligned path when both srcPtr and dstPtr are even.
	_ = e.Move(SizeL, An(A0), Dn(D0))
	_ = e.Move(SizeL, An(A1), Dn(D1))
	_ = e.Or(SizeL, Dn(D1), Dn(D0))
	_ = e.BtstImm(0, Dn(D0))
	_ = e.BccW(CondNE, uftcOddLoop)

	// Aligned tile loop: read 4 uint16 offsets, validate, copy 4x4 top + 4x4 bottom.
	_ = e.Bind(uftcEvenLoop)
	_ = e.MoveQ(0, D0)
	_ = e.Move(SizeW, PostInc(A3), Dn(D0))
	_ = e.MoveQ(0, D1)
	_ = e.Move(SizeW, PostInc(A3), Dn(D1))
	_ = e.MoveQ(0, D2)
	_ = e.Move(SizeW, PostInc(A3), Dn(D2))
	_ = e.MoveQ(0, D3)
	_ = e.Move(SizeW, PostInc(A3), Dn(D3))

	_ = e.Move(SizeL, Dn(D0), Dn(D4))
	_ = e.Or(SizeL, Dn(D1), Dn(D4))
	_ = e.Or(SizeL, Dn(D2), Dn(D4))
	_ = e.Or(SizeL, Dn(D3), Dn(D4))
	_ = e.BtstImm(0, Dn(D4))
	_ = e.BccW(CondNE, uftcTrap)
	_ = e.Cmp(SizeL, Dn(D6), D0)
	_ = e.BccW(CondHI, uftcTrap)
	_ = e.Cmp(SizeL, Dn(D6), D1)
	_ = e.BccW(CondHI, uftcTrap)
	_ = e.Cmp(SizeL, Dn(D6), D2)
	_ = e.BccW(CondHI, uftcTrap)
	_ = e.Cmp(SizeL, Dn(D6), D3)
	_ = e.BccW(CondHI, uftcTrap)

	// Top 4 rows (d0, d1).
	_ = e.MoveA(SizeL, An(A2), A4)
	_ = e.AddA(SizeL, Dn(D0), A4)
	_ = e.MoveA(SizeL, An(A2), A5)
	_ = e.AddA(SizeL, Dn(D1), A5)
	for r := 0; r < 4; r++ {
		_ = e.Move(SizeW, PostInc(A4), PostInc(A1))
		_ = e.Move(SizeW, PostInc(A5), PostInc(A1))
	}
	// Bottom 4 rows (d2, d3).
	_ = e.MoveA(SizeL, An(A2), A4)
	_ = e.AddA(SizeL, Dn(D2), A4)
	_ = e.MoveA(SizeL, An(A2), A5)
	_ = e.AddA(SizeL, Dn(D3), A5)
	for r := 0; r < 4; r++ {
		_ = e.Move(SizeW, PostInc(A4), PostInc(A1))
		_ = e.Move(SizeW, PostInc(A5), PostInc(A1))
	}
	_ = e.DBcc(CondRA, D7, uftcEvenLoop)
	_ = e.BraW(uftcDone)

	// Byte-safe fallback loop when srcPtr or dstPtr is odd.
	readU16ByteSafe := func(dst DReg) {
		_ = e.MoveQ(0, dst)
		_ = e.Move(SizeB, PostInc(A3), Dn(dst))
		_ = e.LslImm(SizeW, 8, dst)
		_ = e.Move(SizeB, PostInc(A3), Dn(dst))
	}
	_ = e.Bind(uftcOddLoop)
	readU16ByteSafe(D0)
	readU16ByteSafe(D1)
	readU16ByteSafe(D2)
	readU16ByteSafe(D3)

	_ = e.Move(SizeL, Dn(D0), Dn(D4))
	_ = e.Or(SizeL, Dn(D1), Dn(D4))
	_ = e.Or(SizeL, Dn(D2), Dn(D4))
	_ = e.Or(SizeL, Dn(D3), Dn(D4))
	_ = e.BtstImm(0, Dn(D4))
	_ = e.BccW(CondNE, uftcTrap)
	_ = e.Cmp(SizeL, Dn(D6), D0)
	_ = e.BccW(CondHI, uftcTrap)
	_ = e.Cmp(SizeL, Dn(D6), D1)
	_ = e.BccW(CondHI, uftcTrap)
	_ = e.Cmp(SizeL, Dn(D6), D2)
	_ = e.BccW(CondHI, uftcTrap)
	_ = e.Cmp(SizeL, Dn(D6), D3)
	_ = e.BccW(CondHI, uftcTrap)

	_ = e.MoveA(SizeL, An(A2), A4)
	_ = e.AddA(SizeL, Dn(D0), A4)
	_ = e.MoveA(SizeL, An(A2), A5)
	_ = e.AddA(SizeL, Dn(D1), A5)
	_ = e.MoveQ(3, D4)
	_ = e.Bind(uftcOddTop)
	_ = e.Move(SizeB, PostInc(A4), PostInc(A1))
	_ = e.Move(SizeB, PostInc(A4), PostInc(A1))
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.DBcc(CondRA, D4, uftcOddTop)

	_ = e.MoveA(SizeL, An(A2), A4)
	_ = e.AddA(SizeL, Dn(D2), A4)
	_ = e.MoveA(SizeL, An(A2), A5)
	_ = e.AddA(SizeL, Dn(D3), A5)
	_ = e.MoveQ(3, D4)
	_ = e.Bind(uftcOddBot)
	_ = e.Move(SizeB, PostInc(A4), PostInc(A1))
	_ = e.Move(SizeB, PostInc(A4), PostInc(A1))
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.Move(SizeB, PostInc(A5), PostInc(A1))
	_ = e.DBcc(CondRA, D4, uftcOddBot)
	_ = e.DBcc(CondRA, D7, uftcOddLoop)

	_ = e.Bind(uftcDone)
	_ = e.MoveMFromMem(SizeL, PostInc(SP), MaskD2|MaskD3|MaskD4|MaskD5|MaskD6|MaskD7|MaskA2|MaskA3|MaskA4|MaskA5)
	_ = e.Rts()

	_ = e.Bind(uftcTrap)
	return cg.emitTailJump(rtSymTrap)
}
