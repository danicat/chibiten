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
	"bytes"
	"encoding/binary"
	"testing"
)

func mustWords(t *testing.T, fn func(*Emitter) error, want ...uint16) {
	t.Helper()
	e := NewEmitter()
	if err := fn(e); err != nil {
		t.Fatalf("unexpected encode error: %v", err)
	}
	got, err := e.Bytes()
	if err != nil {
		t.Fatalf("unexpected Bytes() error: %v", err)
	}
	wantBytes := make([]byte, 0, len(want)*2)
	for _, w := range want {
		wantBytes = binary.BigEndian.AppendUint16(wantBytes, w)
	}
	if !bytes.Equal(got, wantBytes) {
		t.Fatalf("encoded bytes mismatch:\n got:  % X\n want: % X", got, wantBytes)
	}
}

func mustFail(t *testing.T, desc string, fn func(*Emitter) error) {
	t.Helper()
	e := NewEmitter()
	err := fn(e)
	if err == nil {
		_, err = e.Bytes()
	}
	if err == nil {
		t.Fatalf("%s: expected error, got nil", desc)
	}
}

func TestEncodeMoveVariants(t *testing.T) {
	// MOVE.B D1, D0 -> 00 01 000 000 000 001 = 0x1001
	mustWords(t, func(e *Emitter) error {
		return e.Move(SizeB, Dn(D1), Dn(D0))
	}, 0x1001)

	// MOVE.W (A0)+, -(A7) -> 00 11 111 100 011 000 = 0x3F18
	mustWords(t, func(e *Emitter) error {
		return e.Move(SizeW, PostInc(A0), PreDec(A7))
	}, 0x3F18)

	// MOVE.L #$12345678, $00C00004.L -> 0x23FC 0x1234 0x5678 0x00C0 0x0004
	mustWords(t, func(e *Emitter) error {
		return e.Move(SizeL, Imm(0x12345678), AbsL(0x00C00004))
	}, 0x23FC, 0x1234, 0x5678, 0x00C0, 0x0004)

	// MOVE.L (4, A0, D1.W), D2 -> 0x2430 0x1004
	mustWords(t, func(e *Emitter) error {
		return e.Move(SizeL, IdxD(4, A0, D1, IndexW), Dn(D2))
	}, 0x2430, 0x1004)

	// MOVE.W (-2, A6, A2.L), (8, A6) -> src 110 110 (0x36), dst 110 101 -> 0x3D76, 0xA8FE, 0x0008
	mustWords(t, func(e *Emitter) error {
		return e.Move(SizeW, IdxA(-2, A6, A2, IndexL), Disp(8, A6))
	}, 0x3D76, 0xA8FE, 0x0008)

	// MOVE.B #$AB, (A1) -> 0x12BC 0x00AB
	mustWords(t, func(e *Emitter) error {
		return e.Move(SizeB, Imm(0xAB), Ind(A1))
	}, 0x12BC, 0x00AB)

	// MOVEA.L #$00FF0000, A0 -> 0x207C 0x00FF 0x0000
	mustWords(t, func(e *Emitter) error {
		return e.MoveA(SizeL, Imm(0x00FF0000), A0)
	}, 0x207C, 0x00FF, 0x0000)

	// MOVEA.W #$8000, A1 -> 0x327C 0x8000
	mustWords(t, func(e *Emitter) error {
		return e.MoveA(SizeW, Imm(0x8000), A1)
	}, 0x327C, 0x8000)

	// MOVEQ #-1, D3 -> 0x76FF
	mustWords(t, func(e *Emitter) error {
		return e.MoveQ(-1, D3)
	}, 0x76FF)

	// MOVE.W #$2700, SR -> 0x46FC 0x2700
	mustWords(t, func(e *Emitter) error {
		return e.MoveToSR(Imm(0x2700))
	}, 0x46FC, 0x2700)

	// MOVE.W SR, D0 -> 0x40C0
	mustWords(t, func(e *Emitter) error {
		return e.MoveFromSR(Dn(D0))
	}, 0x40C0)

	// MOVE.W D1, CCR -> 0x44C1
	mustWords(t, func(e *Emitter) error {
		return e.MoveToCCR(Dn(D1))
	}, 0x44C1)
}

func TestEncodeMoveMAndPointers(t *testing.T) {
	// MOVEM.L D2-D7/A2-A5, -(A7) -> 0x48E7 0x3F3C
	mask := MaskD2 | MaskD3 | MaskD4 | MaskD5 | MaskD6 | MaskD7 | MaskA2 | MaskA3 | MaskA4 | MaskA5
	mustWords(t, func(e *Emitter) error {
		return e.MoveMToMem(SizeL, mask, PreDec(A7))
	}, 0x48E7, 0x3F3C)

	// MOVEM.L (A7)+, D2-D7/A2-A5 -> 0x4CDF 0x3CFC
	mustWords(t, func(e *Emitter) error {
		return e.MoveMFromMem(SizeL, PostInc(A7), mask)
	}, 0x4CDF, 0x3CFC)

	// MOVEM.W D0/A0, (-16, A6) (control mode: NOT reversed!) -> 0x48AE 0x0101 0xFFF0
	mustWords(t, func(e *Emitter) error {
		return e.MoveMToMem(SizeW, MaskD0|MaskA0, Disp(-16, A6))
	}, 0x48AE, 0x0101, 0xFFF0)

	// LEA $00FF0004.L, A2 -> 0x45F9 0x00FF 0x0004
	mustWords(t, func(e *Emitter) error {
		return e.Lea(AbsL(0x00FF0004), A2)
	}, 0x45F9, 0x00FF, 0x0004)

	// LEA (12, PC), A0 -> 0x41FA 0x000C
	mustWords(t, func(e *Emitter) error {
		return e.Lea(PCDisp(12), A0)
	}, 0x41FA, 0x000C)

	// PEA (8, A6) -> 0x486E 0x0008
	mustWords(t, func(e *Emitter) error {
		return e.Pea(Disp(8, A6))
	}, 0x486E, 0x0008)
}

func TestEncodeArithmeticAndMulDiv(t *testing.T) {
	// ADD.L D1, D0 -> 0xD081
	mustWords(t, func(e *Emitter) error {
		return e.Add(SizeL, Dn(D1), Dn(D0))
	}, 0xD081)

	// ADD.W D0, (A1) -> 0xD151
	mustWords(t, func(e *Emitter) error {
		return e.Add(SizeW, Dn(D0), Ind(A1))
	}, 0xD151)

	// ADDA.L #12, A7 -> 0xDFFC 0x0000 0x000C
	mustWords(t, func(e *Emitter) error {
		return e.AddA(SizeL, Imm(12), A7)
	}, 0xDFFC, 0x0000, 0x000C)

	// ADDI.L #$10000, D0 -> 0x0680 0x0001 0x0000
	mustWords(t, func(e *Emitter) error {
		return e.AddI(SizeL, 0x10000, Dn(D0))
	}, 0x0680, 0x0001, 0x0000)

	// ADDQ.L #8, A7 -> 0x508F
	mustWords(t, func(e *Emitter) error {
		return e.AddQ(SizeL, 8, An(A7))
	}, 0x508F)

	// SUB.B D2, D3 -> 0x9602
	mustWords(t, func(e *Emitter) error {
		return e.Sub(SizeB, Dn(D2), Dn(D3))
	}, 0x9602)

	// SUBA.W #4, A0 -> 0x90FC 0x0004
	mustWords(t, func(e *Emitter) error {
		return e.SubA(SizeW, Imm(4), A0)
	}, 0x90FC, 0x0004)

	// SUBI.W #$1234, (A2) -> 0x0452 0x1234
	mustWords(t, func(e *Emitter) error {
		return e.SubI(SizeW, 0x1234, Ind(A2))
	}, 0x0452, 0x1234)

	// SUBQ.W #1, D4 -> 0x5344
	mustWords(t, func(e *Emitter) error {
		return e.SubQ(SizeW, 1, Dn(D4))
	}, 0x5344)

	// MULU.W D1, D0 -> 0xC0C1
	mustWords(t, func(e *Emitter) error {
		return e.MulU(Dn(D1), D0)
	}, 0xC0C1)

	// MULS.W #10, D2 -> 0xC5FC 0x000A
	mustWords(t, func(e *Emitter) error {
		return e.MulS(Imm(10), D2)
	}, 0xC5FC, 0x000A)

	// DIVU.W D3, D0 -> 0x80C3
	mustWords(t, func(e *Emitter) error {
		return e.DivU(Dn(D3), D0)
	}, 0x80C3)

	// DIVS.W (4, A6), D1 -> 0x83EE 0x0004
	mustWords(t, func(e *Emitter) error {
		return e.DivS(Disp(4, A6), D1)
	}, 0x83EE, 0x0004)
}

func TestEncodeLogicShiftsAndBits(t *testing.T) {
	// AND.L D1, D0 -> 0xC081
	mustWords(t, func(e *Emitter) error {
		return e.And(SizeL, Dn(D1), Dn(D0))
	}, 0xC081)

	// ANDI.W #$000F, D0 -> 0x0240 0x000F
	mustWords(t, func(e *Emitter) error {
		return e.AndI(SizeW, 0x000F, Dn(D0))
	}, 0x0240, 0x000F)

	// OR.W D2, (A0) -> 0x8550
	mustWords(t, func(e *Emitter) error {
		return e.Or(SizeW, Dn(D2), Ind(A0))
	}, 0x8550)

	// ORI.B #$80, D1 -> 0x0001 0x0080
	mustWords(t, func(e *Emitter) error {
		return e.OrI(SizeB, 0x80, Dn(D1))
	}, 0x0001, 0x0080)

	// EOR.L D0, D1 -> 0xB181
	mustWords(t, func(e *Emitter) error {
		return e.Eor(SizeL, D0, Dn(D1))
	}, 0xB181)

	// EORI.W #$FFFF, D3 -> 0x0A43 0xFFFF
	mustWords(t, func(e *Emitter) error {
		return e.EorI(SizeW, 0xFFFF, Dn(D3))
	}, 0x0A43, 0xFFFF)

	// NOT.L D0 -> 0x4680, NEG.W D1 -> 0x4441
	mustWords(t, func(e *Emitter) error {
		_ = e.Not(SizeL, Dn(D0))
		return e.Neg(SizeW, Dn(D1))
	}, 0x4680, 0x4441)

	// EXT.W D0 -> 0x4880, EXT.L D0 -> 0x48C0, SWAP D0 -> 0x4840
	mustWords(t, func(e *Emitter) error {
		_ = e.ExtW(D0)
		_ = e.ExtL(D0)
		return e.Swap(D0)
	}, 0x4880, 0x48C0, 0x4840)

	// LSL.W #2, D0 -> 0xE548
	mustWords(t, func(e *Emitter) error {
		return e.LslImm(SizeW, 2, D0)
	}, 0xE548)

	// LSR.L D1, D0 -> 0xE2A8
	mustWords(t, func(e *Emitter) error {
		return e.LsrReg(SizeL, D1, D0)
	}, 0xE2A8)

	// ASL.L #8, D7 -> 0xE187
	mustWords(t, func(e *Emitter) error {
		return e.AslImm(SizeL, 8, D7)
	}, 0xE187)

	// ASR.L #1, D3 -> 0xE283
	mustWords(t, func(e *Emitter) error {
		return e.AsrImm(SizeL, 1, D3)
	}, 0xE283)

	// LSL.W (A0) -> 0xE3D0
	mustWords(t, func(e *Emitter) error {
		return e.LslMem(Ind(A0))
	}, 0xE3D0)

	// CMP.L D1, D0 -> 0xB081
	mustWords(t, func(e *Emitter) error {
		return e.Cmp(SizeL, Dn(D1), D0)
	}, 0xB081)

	// CMPA.L A0, A1 -> 0xB3C8
	mustWords(t, func(e *Emitter) error {
		return e.CmpA(SizeL, An(A0), A1)
	}, 0xB3C8)

	// CMPI.W #42, D0 -> 0x0C40 0x002A
	mustWords(t, func(e *Emitter) error {
		return e.CmpI(SizeW, 42, Dn(D0))
	}, 0x0C40, 0x002A)

	// TST.L D0 -> 0x4A80, CLR.W (A1) -> 0x4251
	mustWords(t, func(e *Emitter) error {
		_ = e.Tst(SizeL, Dn(D0))
		return e.Clr(SizeW, Ind(A1))
	}, 0x4A80, 0x4251)

	// BTST #3, $00C00005.L -> 0x0839 0x0003 0x00C0 0x0005
	mustWords(t, func(e *Emitter) error {
		return e.BtstImm(3, AbsL(0x00C00005))
	}, 0x0839, 0x0003, 0x00C0, 0x0005)

	// BTST D1, D0 -> 0x0300
	mustWords(t, func(e *Emitter) error {
		return e.BtstReg(D1, Dn(D0))
	}, 0x0300)

	// BSET #31, D0 -> 0x08C0 0x001F
	mustWords(t, func(e *Emitter) error {
		return e.BsetImm(31, Dn(D0))
	}, 0x08C0, 0x001F)

	// BCLR #0, (A0) -> 0x0890 0x0000
	mustWords(t, func(e *Emitter) error {
		return e.BclrImm(0, Ind(A0))
	}, 0x0890, 0x0000)

	// SEQ D0 -> 0x57C0
	mustWords(t, func(e *Emitter) error {
		return e.Scc(CondEQ, Dn(D0))
	}, 0x57C0)

	// ROL.L #4, D2 -> 0xE99A, ROR.W D1, D3 -> 0xE27B
	mustWords(t, func(e *Emitter) error {
		_ = e.RolImm(SizeL, 4, D2)
		return e.RorReg(SizeW, D1, D3)
	}, 0xE99A, 0xE27B)

	// BCHG #2, (A1) -> 0x0851 0x0002, BCHG D0, D1 -> 0x0141
	mustWords(t, func(e *Emitter) error {
		_ = e.BchgImm(2, Ind(A1))
		return e.BchgReg(D0, Dn(D1))
	}, 0x0851, 0x0002, 0x0141)

	// ANDI #$F8FF, SR -> 0x027C 0xF8FF, ORI #$0700, SR -> 0x007C 0x0700
	mustWords(t, func(e *Emitter) error {
		_ = e.AndISR(0xF8FF)
		return e.OrISR(0x0700)
	}, 0x027C, 0xF8FF, 0x007C, 0x0700)

	// EXG D0, D1 -> 0xC141, EXG A0, A1 -> 0xC149, EXG D2, A3 -> 0xC58B
	mustWords(t, func(e *Emitter) error {
		_ = e.ExgDD(D0, D1)
		_ = e.ExgAA(A0, A1)
		return e.ExgDA(D2, A3)
	}, 0xC141, 0xC149, 0xC58B)

	// TRAP #0 -> 0x4E40, ILLEGAL -> 0x4AFC
	mustWords(t, func(e *Emitter) error {
		_ = e.Trap(0)
		return e.Illegal()
	}, 0x4E40, 0x4AFC)

	// AbsW, PCIdxD, PCIdxA
	mustWords(t, func(e *Emitter) error {
		_ = e.Move(SizeW, AbsW(-32768), Dn(D0))
		_ = e.Move(SizeB, PCIdxD(6, D1, IndexL), Dn(D2))
		return e.Lea(PCIdxA(-4, A2, IndexW), A0)
	}, 0x3038, 0x8000, 0x143B, 0x1806, 0x41FB, 0xA0FC)
}

func TestEncodeBranchesJumpsAndSystem(t *testing.T) {
	// Forward and backward branches with label resolution:
	e := NewEmitter()
	loop := e.NewLabel()
	done := e.NewLabel()

	_ = e.MoveQ(9, D0)
	_ = e.Bind(loop)
	_ = e.Tst(SizeL, Dn(D0))
	_ = e.BccS(CondEQ, done)
	_ = e.DBcc(CondRA, D0, loop)
	_ = e.BraW(done)
	_ = e.Bind(done)
	_ = e.Link(A6, -16)
	_ = e.Unlk(A6)
	_ = e.Jsr(AbsL(0x00001234))
	_ = e.Jmp(Ind(A0))
	_ = e.Nop()
	_ = e.Stop(0x2000)
	_ = e.Rte()
	_ = e.Rts()

	got, err := e.Bytes()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Verify offsets:
	// 0: MOVEQ #9, D0        (0x7009)
	// 2: loop: TST.L D0      (0x4A80)
	// 4: BEQ.S done          (base=6, done=14 -> disp=+8 -> 0x6708)
	// 6: DBRA D0, loop       (base=8, loop=2 -> disp=-6 -> 0x51C8 0xFFFA)
	// 10: BRA.W done         (base=12, done=14 -> disp=+2 -> 0x6000 0x0002)
	// 14: done: LINK A6, -16 (0x4E56 0xFFF0)
	// 18: UNLK A6            (0x4E5E)
	// 20: JSR $00001234.L    (0x4EB9 0x0000 0x1234)
	// 26: JMP (A0)           (0x4ED0)
	// 28: NOP                (0x4E71)
	// 30: STOP #$2000        (0x4E72 0x2000)
	// 34: RTE                (0x4E73)
	// 36: RTS                (0x4E75)
	wantWords := []uint16{
		0x7009,
		0x4A80,
		0x6708,
		0x51C8, 0xFFFA,
		0x6000, 0x0002,
		0x4E56, 0xFFF0,
		0x4E5E,
		0x4EB9, 0x0000, 0x1234,
		0x4ED0,
		0x4E71,
		0x4E72, 0x2000,
		0x4E73,
		0x4E75,
	}
	wantBytes := make([]byte, 0, len(wantWords)*2)
	for _, w := range wantWords {
		wantBytes = binary.BigEndian.AppendUint16(wantBytes, w)
	}
	if !bytes.Equal(got, wantBytes) {
		t.Fatalf("branch/system encoding mismatch:\n got:  % X\n want: % X", got, wantBytes)
	}

	// BSR.W forward
	mustWords(t, func(em *Emitter) error {
		fn := em.NewLabel()
		if err := em.BsrW(fn); err != nil {
			return err
		}
		if err := em.Rts(); err != nil {
			return err
		}
		if err := em.Bind(fn); err != nil {
			return err
		}
		return em.Rts()
	}, 0x6100, 0x0004, 0x4E75, 0x4E75)

	// LEA (label, PC), A0
	mustWords(t, func(em *Emitter) error {
		data := em.NewLabel()
		if err := em.LeaPC(data, A0); err != nil {
			return err
		}
		if err := em.Rts(); err != nil {
			return err
		}
		if err := em.Bind(data); err != nil {
			return err
		}
		return em.EmitWord(0xCAFE)
	}, 0x41FA, 0x0004, 0x4E75, 0xCAFE)
}

func TestRejectInvalidAnd68020Modes(t *testing.T) {
	mustFail(t, "BRA.S disp=0 forbidden (selects .W)", func(e *Emitter) error {
		return e.BraDispS(0)
	})
	mustFail(t, "BRA.S disp=-1 forbidden (68020+ .L)", func(e *Emitter) error {
		return e.BraDispS(-1)
	})
	mustFail(t, "BSR.S disp=-1 forbidden (68020+ .L)", func(e *Emitter) error {
		return e.BsrDispS(-1)
	})
	mustFail(t, "Bcc.S disp=-1 forbidden (68020+ .L)", func(e *Emitter) error {
		return e.BccDispS(CondEQ, -1)
	})
	mustFail(t, "BRA.W odd disp forbidden", func(e *Emitter) error {
		return e.BraDispW(3)
	})
	mustFail(t, "MOVE.B to An forbidden", func(e *Emitter) error {
		return e.Move(SizeB, Dn(D0), An(A0))
	})
	mustFail(t, "MOVE to An rejected (must use MoveA)", func(e *Emitter) error {
		return e.Move(SizeL, Dn(D0), An(A0))
	})
	mustFail(t, "MOVEA.B forbidden", func(e *Emitter) error {
		return e.MoveA(SizeB, Dn(D0), A0)
	})
	mustFail(t, "MOVE to #imm forbidden", func(e *Emitter) error {
		return e.Move(SizeW, Dn(D0), Imm(1))
	})
	mustFail(t, "MOVE to PC-rel forbidden", func(e *Emitter) error {
		return e.Move(SizeW, Dn(D0), PCDisp(4))
	})
	mustFail(t, "TST PC-rel forbidden on base 68000", func(e *Emitter) error {
		return e.Tst(SizeW, PCDisp(4))
	})
	mustFail(t, "TST An forbidden on base 68000", func(e *Emitter) error {
		return e.Tst(SizeL, An(A0))
	})
	mustFail(t, "CMPI PC-rel forbidden on base 68000", func(e *Emitter) error {
		return e.CmpI(SizeW, 1, PCDisp(4))
	})
	mustFail(t, "BTST #imm, #imm forbidden", func(e *Emitter) error {
		return e.BtstImm(1, Imm(0xFF))
	})
	mustFail(t, "BTST #8, (A0) out of byte bit range", func(e *Emitter) error {
		return e.BtstImm(8, Ind(A0))
	})
	mustFail(t, "BTST #32, D0 out of long bit range", func(e *Emitter) error {
		return e.BtstImm(32, Dn(D0))
	})
	mustFail(t, "LINK odd displacement forbidden", func(e *Emitter) error {
		return e.Link(A6, -3)
	})
	mustFail(t, "ADDQ #9 out of range", func(e *Emitter) error {
		return e.AddQ(SizeL, 9, Dn(D0))
	})
	mustFail(t, "MOVEM empty mask forbidden", func(e *Emitter) error {
		return e.MoveMToMem(SizeL, 0, PreDec(A7))
	})
	mustFail(t, "MOVEM postinc destination forbidden", func(e *Emitter) error {
		return e.MoveMToMem(SizeL, MaskD0, PostInc(A7))
	})
	mustFail(t, "byte immediate overflow rejected", func(e *Emitter) error {
		return e.Move(SizeB, Imm(0x101), Dn(D0))
	})
	mustFail(t, "short branch out of range rejected", func(e *Emitter) error {
		l := e.NewLabel()
		if err := e.BraS(l); err != nil {
			return err
		}
		for i := 0; i < 70; i++ {
			if err := e.Nop(); err != nil {
				return err
			}
		}
		return e.Bind(l)
	})
	mustFail(t, "unbound label rejected", func(e *Emitter) error {
		l := e.NewLabel()
		return e.BraW(l)
	})
	mustFail(t, "unaligned instruction PC rejected", func(e *Emitter) error {
		_ = e.EmitBytes([]byte{0xAA})
		return e.Nop()
	})
}
