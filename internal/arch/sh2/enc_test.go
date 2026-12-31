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
	"encoding/binary"
	"testing"
)

func TestInstructionEncoding(t *testing.T) {
	cases := []struct {
		name string
		got  uint16
		want uint16
	}{
		{"NOP", EncNop(), 0x0009},
		{"RTS", EncRTS(), 0x000B},
		{"RTE", EncRTE(), 0x002B},
		{"SLEEP", EncSleep(), 0x001B},
		{"DIV0U", EncDiv0U(), 0x0019},
		{"DIV0S R5,R4", EncDiv0S(R5, R4), 0x2457},
		{"DIV1 R5,R1", EncDiv1(R5, R1), 0x3154},
		{"MOV #-1,R0", EncMovImm(-1, R0), 0xE0FF},
		{"MOV #42,R4", EncMovImm(42, R4), 0xE42A},
		{"MOV.W @(4,PC),R3", EncMovWPC(4, R3), 0x9304},
		{"MOV.L @(12,PC),R7", EncMovLPC(12, R7), 0xD70C},
		{"MOV R4,R8", EncMov(R4, R8), 0x6843},
		{"MOV.L R8,@-R15", EncMovLStorePreDec(R8, R15), 0x2F86},
		{"MOV.L @R15+,R8", EncMovLLoadPostInc(R15, R8), 0x68F6},
		{"MOV.L R1,@(12,R14)", EncMovLStoreDisp(R1, 3, R14), 0x1E13},
		{"MOV.L @(16,R14),R2", EncMovLLoadDisp(4, R14, R2), 0x52E4},
		{"ADD R2,R1", EncAdd(R2, R1), 0x312C},
		{"ADD #-16,R15", EncAddImm(-16, R15), 0x7FF0},
		{"SUB R5,R4", EncSub(R5, R4), 0x3458},
		{"MUL.L R2,R1", EncMulL(R2, R1), 0x0127},
		{"DMULS.L R5,R4", EncDMulSL(R5, R4), 0x345D},
		{"DMULU.L R5,R4", EncDMulUL(R5, R4), 0x3455},
		{"STS MACH,R0", EncStsMACH(R0), 0x000A},
		{"STS MACL,R1", EncStsMACL(R1), 0x011A},
		{"STS.L PR,@-R15", EncStsLPR(R15), 0x4F22},
		{"LDS.L @R15+,PR", EncLdsLPR(R15), 0x4F26},
		{"STC SR,R2", EncStcSR(R2), 0x0202},
		{"LDC R0,SR", EncLdcSR(R0), 0x400E},
		{"CMP/EQ R2,R1", EncCmpEq(R2, R1), 0x3120},
		{"CMP/GE R2,R1", EncCmpGE(R2, R1), 0x3123},
		{"CMP/GT R2,R1", EncCmpGT(R2, R1), 0x3127},
		{"CMP/HS R2,R1", EncCmpHS(R2, R1), 0x3122},
		{"CMP/HI R2,R1", EncCmpHI(R2, R1), 0x3126},
		{"MOVT R0", EncMovT(R0), 0x0029},
		{"DT R2", EncDT(R2), 0x4210},
		{"SHLL16 R1", EncShll16(R1), 0x4128},
		{"SHLR8 R1", EncShlr8(R1), 0x4119},
		{"SHAR R1", EncShar(R1), 0x4121},
		{"ROTCL R4", EncRotCL(R4), 0x4424},
		{"BRA -2", EncBRA(-2), 0xAFFE},
		{"BSR +10", EncBSR(10), 0xB00A},
		{"BT +4", EncBT(4), 0x8904},
		{"BF -3", EncBF(-3), 0x8BFD},
		{"BT/S +2", EncBTS(2), 0x8D02},
		{"BF/S -1", EncBFS(-1), 0x8FFF},
		{"JSR @R0", EncJSR(R0), 0x400B},
		{"JMP @R3", EncJMP(R3), 0x432B},
		{"TRAPA #0xFF", EncTrapa(0xFF), 0xC3FF},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s: got 0x%04X, want 0x%04X", tc.name, tc.got, tc.want)
		}
	}
}

func TestValidateDelaySlotRejectsUnsafe(t *testing.T) {
	illegalSlots := []struct {
		name string
		op   uint16
	}{
		{"BRA", EncBRA(0)},
		{"BSR", EncBSR(0)},
		{"BT", EncBT(0)},
		{"BF", EncBF(0)},
		{"BT/S", EncBTS(0)},
		{"BF/S", EncBFS(0)},
		{"JMP", EncJMP(R0)},
		{"JSR", EncJSR(R0)},
		{"RTS", EncRTS()},
		{"RTE", EncRTE()},
		{"BRAF", EncBRAF(R1)},
		{"BSRF", EncBSRF(R1)},
		{"TRAPA", EncTrapa(0x20)},
		{"MOV.W @(PC)", EncMovWPC(2, R0)},
		{"MOV.L @(PC)", EncMovLPC(2, R0)},
		{"MOVA @(PC)", EncMovA(2)},
	}
	for _, tc := range illegalSlots {
		if err := ValidateDelaySlot(EncBRA(0), tc.op); err == nil {
			t.Errorf("expected ValidateDelaySlot to reject %s (0x%04X) in BRA delay slot", tc.name, tc.op)
		}
	}

	// SR writes in RTE delay slot must be rejected, while allowed in BRA delay slot.
	if err := ValidateDelaySlot(EncRTE(), EncLdcSR(R0)); err == nil {
		t.Errorf("expected LDC R0, SR to be rejected in RTE delay slot")
	}
	if err := ValidateDelaySlot(EncRTE(), EncLdcLSR(R15)); err == nil {
		t.Errorf("expected LDC.L @R15+, SR to be rejected in RTE delay slot")
	}
	if err := ValidateDelaySlot(EncBRA(0), EncMov(R1, R0)); err != nil {
		t.Errorf("expected MOV R1, R0 to be valid in BRA delay slot, got %v", err)
	}
	if err := ValidateDelaySlot(EncRTS(), EncAddImm(16, R15)); err != nil {
		t.Errorf("expected ADD #16, R15 to be valid in RTS delay slot, got %v", err)
	}
}

func TestDelaySlotScheduling(t *testing.T) {
	// Case 1: Safe independent instruction before RTS is hoisted into delay slot.
	em := NewEmitter()
	em.Emit(EncMovImm(7, R0))
	em.EmitRTS()
	if em.DelaySlotsFilled != 1 || em.DelaySlotsNop != 0 {
		t.Fatalf("expected MOV #7,R0 hoisted into RTS delay slot: filled=%d nop=%d", em.DelaySlotsFilled, em.DelaySlotsNop)
	}
	code, _, _, err := em.Finalize(SecCode)
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if len(code) != 4 {
		t.Fatalf("expected 4 bytes (RTS + MOV #7,R0), got %d", len(code))
	}
	w0 := binary.BigEndian.Uint16(code[0:2])
	w1 := binary.BigEndian.Uint16(code[2:4])
	if w0 != EncRTS() || w1 != EncMovImm(7, R0) {
		t.Fatalf("got [0x%04X, 0x%04X], want [RTS, MOV #7,R0]", w0, w1)
	}

	// Case 2: Instruction writing JMP's target register must NOT be hoisted.
	em2 := NewEmitter()
	em2.Emit(EncMov(R1, R0))
	em2.EmitJMP(R0)
	if em2.DelaySlotsFilled != 0 || em2.DelaySlotsNop != 1 {
		t.Fatalf("expected NOP delay slot when prev writes JMP target reg: filled=%d nop=%d", em2.DelaySlotsFilled, em2.DelaySlotsNop)
	}

	// Case 3: Pinned instruction (MMIO/barrier) must NOT be hoisted.
	em3 := NewEmitter()
	em3.EmitPinned(EncMovLStore(R1, R2))
	em3.EmitRTS()
	if em3.DelaySlotsFilled != 0 || em3.DelaySlotsNop != 1 {
		t.Fatalf("expected NOP delay slot after pinned instruction: filled=%d nop=%d", em3.DelaySlotsFilled, em3.DelaySlotsNop)
	}

	// Case 4: PC-relative load before RTS must NOT be hoisted.
	em4 := NewEmitter()
	em4.EmitLoadConst32(R0, 0x12345678)
	em4.EmitRTS()
	if em4.DelaySlotsFilled != 0 || em4.DelaySlotsNop != 1 {
		t.Fatalf("expected NOP delay slot after PC-relative load: filled=%d nop=%d", em4.DelaySlotsFilled, em4.DelaySlotsNop)
	}
}

func TestLiteralPoolTrampolinesAndReach(t *testing.T) {
	// Emit a long straight-line block (>1200 bytes) with 16-bit and 32-bit
	// PC-relative literals at the beginning and end, forcing automatic BRA
	// trampolines so MOV.W (+510 B max) and MOV.L (+1020 B max) stay in reach.
	em := NewEmitter()
	em.EmitLoadConst16(R1, 0x1234)       // MOV.W @(disp, PC), R1
	em.EmitLoadConst32(R2, 0x10203040)   // MOV.L @(disp, PC), R2
	em.Emit(EncAdd(R1, R2))              // R2 = 0x10204274
	for i := 0; i < 650; i++ {           // 1,300 bytes of instructions
		em.EmitPinned(EncNop())
	}
	em.EmitLoadConst32(R3, 0x00005000)
	em.Emit(EncAdd(R3, R2)) // R2 = 0x10209274
	em.Emit(EncMov(R2, R0))
	em.EmitRTS()

	code, _, _, err := em.Finalize(SecCode)
	if err != nil {
		t.Fatalf("Finalize failed on long block: %v", err)
	}
	if em.TrampolinesInserted == 0 {
		t.Fatalf("expected at least 1 BRA trampoline for >1200B block, got 0")
	}
	if em.LiteralPoolsPlaced < 2 {
		t.Fatalf("expected at least 2 literal pools, got %d", em.LiteralPoolsPlaced)
	}

	// Execute on the SH-2 simulator to verify the trampolines jump cleanly over
	// the literal pools and both MOV.W and MOV.L loaded the exact constants!
	sim := newSH2Sim(0x10000)
	copy(sim.rom[0x400:], code)
	res, err := sim.call(CachedROMBase+0x400, CachedSDRAMBase+0x4000)
	if err != nil {
		t.Fatalf("sim.call failed: %v", err)
	}
	const want = uint32(0x10209274)
	if res != want {
		t.Fatalf("got 0x%08X, want 0x%08X", res, want)
	}
}

func TestDMulSLAndDMulULSimulator(t *testing.T) {
	// Verify DMULS.L and DMULU.L 64-bit multiply encodings on the simulator.
	em := NewEmitter()
	// Signed: (-100000) * 50000 = -5,000,000,000 = 0xFFFFFFFE_D5F9C000
	em.Emit(EncDMulSL(R5, R4))
	em.Emit(EncStsMACH(R0))
	em.Emit(EncStsMACL(R1))
	em.EmitRTS()
	code, _, _, err := em.Finalize(SecCode)
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	sim := newSH2Sim(0x10000)
	copy(sim.rom[0x400:], code)
	a := int32(-100000)
	b := int32(50000)
	_, err = sim.call(CachedROMBase+0x400, CachedSDRAMBase+0x4000, uint32(a), uint32(b))
	if err != nil {
		t.Fatalf("sim.call: %v", err)
	}
	got64 := (int64(int32(sim.R[0])) << 32) | int64(sim.R[1])
	want64 := int64(a) * int64(b)
	if got64 != want64 {
		t.Fatalf("DMULS.L got %d, want %d", got64, want64)
	}

	// Unsigned: 0x80000000 * 3 = 0x00000001_80000000
	emU := NewEmitter()
	emU.Emit(EncDMulUL(R5, R4))
	emU.Emit(EncStsMACH(R0))
	emU.Emit(EncStsMACL(R1))
	emU.EmitRTS()
	codeU, _, _, err := emU.Finalize(SecCode)
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	copy(sim.rom[0x800:], codeU)
	_, err = sim.call(CachedROMBase+0x800, CachedSDRAMBase+0x4000, 0x80000000, 3)
	if err != nil {
		t.Fatalf("sim.call: %v", err)
	}
	gotU64 := (uint64(sim.R[0]) << 32) | uint64(sim.R[1])
	wantU64 := uint64(0x80000000) * 3
	if gotU64 != wantU64 {
		t.Fatalf("DMULU.L got 0x%X, want 0x%X", gotU64, wantU64)
	}
}

func TestConditionalBranchRelaxation(t *testing.T) {
	// Emit a BT over >300 bytes of instructions (exceeding 8-bit ±256 B reach)
	// and verify Emitter automatically relaxes it to BF skip; BRA target; NOP.
	em := NewEmitter()
	far := em.NewLabel()
	em.Emit(EncTst(R4, R4)) // T = (R4 == 0)
	em.EmitBT(far)
	for i := 0; i < 160; i++ { // 320 bytes
		em.EmitPinned(EncNop())
	}
	em.Emit(EncMovImm(99, R0))
	em.EmitRTS()
	em.Bind(far)
	em.Emit(EncMovImm(42, R0))
	em.EmitRTS()

	code, _, _, err := em.Finalize(SecCode)
	if err != nil {
		t.Fatalf("Finalize failed: %v", err)
	}

	sim := newSH2Sim(0x10000)
	copy(sim.rom[0x400:], code)

	rZero, err := sim.call(CachedROMBase+0x400, CachedSDRAMBase+0x4000, 0)
	if err != nil {
		t.Fatalf("sim.call(0): %v", err)
	}
	if rZero != 42 {
		t.Fatalf("arg=0: got %d, want 42", rZero)
	}
	rNonZero, err := sim.call(CachedROMBase+0x400, CachedSDRAMBase+0x4000, 1)
	if err != nil {
		t.Fatalf("sim.call(1): %v", err)
	}
	if rNonZero != 99 {
		t.Fatalf("arg=1: got %d, want 99", rNonZero)
	}
}
