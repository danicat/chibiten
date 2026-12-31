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

import "fmt"

// Register/flag bitmask bits for dependency analysis in delay-slot scheduling.
const (
	RegMaskT   uint32 = 1 << 16 // SR.T flag
	RegMaskPR  uint32 = 1 << 17 // PR link register
	RegMaskSR  uint32 = 1 << 18 // SR control register
	RegMaskMAC uint32 = 1 << 19 // MACH / MACL
	RegMaskMem uint32 = 1 << 20 // Memory side effect / read
)

func regBit(r Reg) uint32 {
	return 1 << uint(r&0xF)
}

// --- Data Transfer Instructions ---

// EncMovImm encodes MOV #imm8, Rn (sign-extends imm8 to 32-bit).
func EncMovImm(imm int8, rn Reg) uint16 {
	return 0xE000 | uint16(rn&0xF)<<8 | uint16(uint8(imm))
}

// EncMovWPC encodes MOV.W @(disp8, PC), Rn (target = PC + 4 + disp8*2, sign-extended).
func EncMovWPC(disp8 uint8, rn Reg) uint16 {
	return 0x9000 | uint16(rn&0xF)<<8 | uint16(disp8)
}

// EncMovLPC encodes MOV.L @(disp8, PC), Rn (target = (PC & ^3) + 4 + disp8*4).
func EncMovLPC(disp8 uint8, rn Reg) uint16 {
	return 0xD000 | uint16(rn&0xF)<<8 | uint16(disp8)
}

// EncMov encodes MOV Rm, Rn.
func EncMov(rm, rn Reg) uint16 {
	return 0x6003 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovBStore encodes MOV.B Rm, @Rn.
func EncMovBStore(rm, rn Reg) uint16 {
	return 0x2000 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovWStore encodes MOV.W Rm, @Rn.
func EncMovWStore(rm, rn Reg) uint16 {
	return 0x2001 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovLStore encodes MOV.L Rm, @Rn.
func EncMovLStore(rm, rn Reg) uint16 {
	return 0x2002 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovBLoad encodes MOV.B @Rm, Rn (sign-extends byte to 32-bit).
func EncMovBLoad(rm, rn Reg) uint16 {
	return 0x6000 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovWLoad encodes MOV.W @Rm, Rn (sign-extends word to 32-bit).
func EncMovWLoad(rm, rn Reg) uint16 {
	return 0x6001 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovLLoad encodes MOV.L @Rm, Rn.
func EncMovLLoad(rm, rn Reg) uint16 {
	return 0x6002 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovBStorePreDec encodes MOV.B Rm, @-Rn.
func EncMovBStorePreDec(rm, rn Reg) uint16 {
	return 0x2004 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovWStorePreDec encodes MOV.W Rm, @-Rn.
func EncMovWStorePreDec(rm, rn Reg) uint16 {
	return 0x2005 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovLStorePreDec encodes MOV.L Rm, @-Rn.
func EncMovLStorePreDec(rm, rn Reg) uint16 {
	return 0x2006 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovBLoadPostInc encodes MOV.B @Rm+, Rn.
func EncMovBLoadPostInc(rm, rn Reg) uint16 {
	return 0x6004 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovWLoadPostInc encodes MOV.W @Rm+, Rn.
func EncMovWLoadPostInc(rm, rn Reg) uint16 {
	return 0x6005 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovLLoadPostInc encodes MOV.L @Rm+, Rn.
func EncMovLLoadPostInc(rm, rn Reg) uint16 {
	return 0x6006 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovBStoreDisp encodes MOV.B R0, @(disp4, Rn).
func EncMovBStoreDisp(disp4 uint8, rn Reg) uint16 {
	return 0x8000 | uint16(rn&0xF)<<4 | uint16(disp4&0xF)
}

// EncMovWStoreDisp encodes MOV.W R0, @(disp4*2, Rn).
func EncMovWStoreDisp(disp4 uint8, rn Reg) uint16 {
	return 0x8100 | uint16(rn&0xF)<<4 | uint16(disp4&0xF)
}

// EncMovLStoreDisp encodes MOV.L Rm, @(disp4*4, Rn).
func EncMovLStoreDisp(rm Reg, disp4 uint8, rn Reg) uint16 {
	return 0x1000 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4 | uint16(disp4&0xF)
}

// EncMovBLoadDisp encodes MOV.B @(disp4, Rm), R0.
func EncMovBLoadDisp(disp4 uint8, rm Reg) uint16 {
	return 0x8400 | uint16(rm&0xF)<<4 | uint16(disp4&0xF)
}

// EncMovWLoadDisp encodes MOV.W @(disp4*2, Rm), R0.
func EncMovWLoadDisp(disp4 uint8, rm Reg) uint16 {
	return 0x8500 | uint16(rm&0xF)<<4 | uint16(disp4&0xF)
}

// EncMovLLoadDisp encodes MOV.L @(disp4*4, Rm), Rn.
func EncMovLLoadDisp(disp4 uint8, rm, rn Reg) uint16 {
	return 0x5000 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4 | uint16(disp4&0xF)
}

// EncMovBStoreIdx encodes MOV.B Rm, @(R0, Rn).
func EncMovBStoreIdx(rm, rn Reg) uint16 {
	return 0x0004 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovWStoreIdx encodes MOV.W Rm, @(R0, Rn).
func EncMovWStoreIdx(rm, rn Reg) uint16 {
	return 0x0005 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovLStoreIdx encodes MOV.L Rm, @(R0, Rn).
func EncMovLStoreIdx(rm, rn Reg) uint16 {
	return 0x0006 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovBLoadIdx encodes MOV.B @(R0, Rm), Rn.
func EncMovBLoadIdx(rm, rn Reg) uint16 {
	return 0x000C | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovWLoadIdx encodes MOV.W @(R0, Rm), Rn.
func EncMovWLoadIdx(rm, rn Reg) uint16 {
	return 0x000D | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovLLoadIdx encodes MOV.L @(R0, Rm), Rn.
func EncMovLLoadIdx(rm, rn Reg) uint16 {
	return 0x000E | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMovA encodes MOVA @(disp8, PC), R0.
func EncMovA(disp8 uint8) uint16 {
	return 0xC700 | uint16(disp8)
}

// EncMovT encodes MOVT Rn (Rn = T).
func EncMovT(rn Reg) uint16 {
	return 0x0029 | uint16(rn&0xF)<<8
}

// EncSwapB encodes SWAP.B Rm, Rn.
func EncSwapB(rm, rn Reg) uint16 {
	return 0x6008 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncSwapW encodes SWAP.W Rm, Rn.
func EncSwapW(rm, rn Reg) uint16 {
	return 0x6009 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// --- Arithmetic Instructions ---

// EncAdd encodes ADD Rm, Rn (Rn += Rm).
func EncAdd(rm, rn Reg) uint16 {
	return 0x300C | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncAddImm encodes ADD #imm8, Rn (Rn += int32(imm8)).
func EncAddImm(imm int8, rn Reg) uint16 {
	return 0x7000 | uint16(rn&0xF)<<8 | uint16(uint8(imm))
}

// EncAddC encodes ADDC Rm, Rn (Rn += Rm + T, T = carry).
func EncAddC(rm, rn Reg) uint16 {
	return 0x300E | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncAddV encodes ADDV Rm, Rn (Rn += Rm, T = overflow).
func EncAddV(rm, rn Reg) uint16 {
	return 0x300F | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncSub encodes SUB Rm, Rn (Rn -= Rm).
func EncSub(rm, rn Reg) uint16 {
	return 0x3008 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncSubC encodes SUBC Rm, Rn (Rn -= Rm + T, T = borrow).
func EncSubC(rm, rn Reg) uint16 {
	return 0x300A | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncSubV encodes SUBV Rm, Rn (Rn -= Rm, T = overflow).
func EncSubV(rm, rn Reg) uint16 {
	return 0x300B | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncNeg encodes NEG Rm, Rn (Rn = -Rm).
func EncNeg(rm, rn Reg) uint16 {
	return 0x600B | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncNegC encodes NEGC Rm, Rn (Rn = 0 - Rm - T, T = borrow).
func EncNegC(rm, rn Reg) uint16 {
	return 0x600A | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncDT encodes DT Rn (Rn -= 1; T = (Rn == 0)).
func EncDT(rn Reg) uint16 {
	return 0x4010 | uint16(rn&0xF)<<8
}

// EncExtSB encodes EXTS.B Rm, Rn.
func EncExtSB(rm, rn Reg) uint16 {
	return 0x600E | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncExtSW encodes EXTS.W Rm, Rn.
func EncExtSW(rm, rn Reg) uint16 {
	return 0x600F | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncExtUB encodes EXTU.B Rm, Rn.
func EncExtUB(rm, rn Reg) uint16 {
	return 0x600C | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncExtUW encodes EXTU.W Rm, Rn.
func EncExtUW(rm, rn Reg) uint16 {
	return 0x600D | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMulL encodes MUL.L Rm, Rn (MACL = Rn * Rm).
func EncMulL(rm, rn Reg) uint16 {
	return 0x0007 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMulSW encodes MULS.W Rm, Rn (MACL = int16(Rn) * int16(Rm)).
func EncMulSW(rm, rn Reg) uint16 {
	return 0x200F | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncMulUW encodes MULU.W Rm, Rn (MACL = uint16(Rn) * uint16(Rm)).
func EncMulUW(rm, rn Reg) uint16 {
	return 0x200E | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncDMulSL encodes DMULS.L Rm, Rn (MACH:MACL = int64(int32(Rn)) * int64(int32(Rm))).
func EncDMulSL(rm, rn Reg) uint16 {
	return 0x300D | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncDMulUL encodes DMULU.L Rm, Rn (MACH:MACL = uint64(uint32(Rn)) * uint64(uint32(Rm))).
func EncDMulUL(rm, rn Reg) uint16 {
	return 0x3005 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncDiv0S encodes DIV0S Rm, Rn (Q = MSB(Rn), M = MSB(Rm), T = M ^ Q).
func EncDiv0S(rm, rn Reg) uint16 {
	return 0x2007 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncDiv0U encodes DIV0U (M = 0, Q = 0, T = 0).
func EncDiv0U() uint16 {
	return 0x0019
}

// EncDiv1 encodes DIV1 Rm, Rn (1-bit division step).
func EncDiv1(rm, rn Reg) uint16 {
	return 0x3004 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// --- Comparison Instructions ---

// EncCmpEqImm encodes CMP/EQ #imm8, R0 (sign-extends imm8).
func EncCmpEqImm(imm int8) uint16 {
	return 0x8800 | uint16(uint8(imm))
}

// EncCmpEq encodes CMP/EQ Rm, Rn (T = (Rn == Rm)).
func EncCmpEq(rm, rn Reg) uint16 {
	return 0x3000 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncCmpHS encodes CMP/HS Rm, Rn (T = (uint32(Rn) >= uint32(Rm))).
func EncCmpHS(rm, rn Reg) uint16 {
	return 0x3002 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncCmpGE encodes CMP/GE Rm, Rn (T = (int32(Rn) >= int32(Rm))).
func EncCmpGE(rm, rn Reg) uint16 {
	return 0x3003 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncCmpHI encodes CMP/HI Rm, Rn (T = (uint32(Rn) > uint32(Rm))).
func EncCmpHI(rm, rn Reg) uint16 {
	return 0x3006 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncCmpGT encodes CMP/GT Rm, Rn (T = (int32(Rn) > int32(Rm))).
func EncCmpGT(rm, rn Reg) uint16 {
	return 0x3007 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncCmpPL encodes CMP/PL Rn (T = (int32(Rn) > 0)).
func EncCmpPL(rn Reg) uint16 {
	return 0x4015 | uint16(rn&0xF)<<8
}

// EncCmpPZ encodes CMP/PZ Rn (T = (int32(Rn) >= 0)).
func EncCmpPZ(rn Reg) uint16 {
	return 0x4011 | uint16(rn&0xF)<<8
}

// EncTst encodes TST Rm, Rn (T = ((Rn & Rm) == 0)).
func EncTst(rm, rn Reg) uint16 {
	return 0x2008 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncTstImm encodes TST #imm8, R0 (T = ((R0 & uint32(imm8)) == 0)).
func EncTstImm(imm uint8) uint16 {
	return 0xC800 | uint16(imm)
}

// --- Bitwise / Logic Instructions ---

// EncAnd encodes AND Rm, Rn (Rn &= Rm).
func EncAnd(rm, rn Reg) uint16 {
	return 0x2009 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncAndImm encodes AND #imm8, R0 (R0 &= uint32(imm8)).
func EncAndImm(imm uint8) uint16 {
	return 0xC900 | uint16(imm)
}

// EncOr encodes OR Rm, Rn (Rn |= Rm).
func EncOr(rm, rn Reg) uint16 {
	return 0x200B | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncOrImm encodes OR #imm8, R0 (R0 |= uint32(imm8)).
func EncOrImm(imm uint8) uint16 {
	return 0xCB00 | uint16(imm)
}

// EncXor encodes XOR Rm, Rn (Rn ^= Rm).
func EncXor(rm, rn Reg) uint16 {
	return 0x200A | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// EncXorImm encodes XOR #imm8, R0 (R0 ^= uint32(imm8)).
func EncXorImm(imm uint8) uint16 {
	return 0xCA00 | uint16(imm)
}

// EncNot encodes NOT Rm, Rn (Rn = ^Rm).
func EncNot(rm, rn Reg) uint16 {
	return 0x6007 | uint16(rn&0xF)<<8 | uint16(rm&0xF)<<4
}

// --- Shift and Rotate Instructions ---

// EncShal encodes SHAL Rn (T = MSB, Rn <<= 1).
func EncShal(rn Reg) uint16 { return 0x4020 | uint16(rn&0xF)<<8 }

// EncShar encodes SHAR Rn (T = LSB, Rn = int32(Rn) >> 1).
func EncShar(rn Reg) uint16 { return 0x4021 | uint16(rn&0xF)<<8 }

// EncShll encodes SHLL Rn (T = MSB, Rn <<= 1).
func EncShll(rn Reg) uint16 { return 0x4000 | uint16(rn&0xF)<<8 }

// EncShlr encodes SHLR Rn (T = LSB, Rn >>= 1).
func EncShlr(rn Reg) uint16 { return 0x4001 | uint16(rn&0xF)<<8 }

// EncShll2 encodes SHLL2 Rn (Rn <<= 2).
func EncShll2(rn Reg) uint16 { return 0x4008 | uint16(rn&0xF)<<8 }

// EncShlr2 encodes SHLR2 Rn (Rn >>= 2).
func EncShlr2(rn Reg) uint16 { return 0x4009 | uint16(rn&0xF)<<8 }

// EncShll8 encodes SHLL8 Rn (Rn <<= 8).
func EncShll8(rn Reg) uint16 { return 0x4018 | uint16(rn&0xF)<<8 }

// EncShlr8 encodes SHLR8 Rn (Rn >>= 8).
func EncShlr8(rn Reg) uint16 { return 0x4019 | uint16(rn&0xF)<<8 }

// EncShll16 encodes SHLL16 Rn (Rn <<= 16).
func EncShll16(rn Reg) uint16 { return 0x4028 | uint16(rn&0xF)<<8 }

// EncShlr16 encodes SHLR16 Rn (Rn >>= 16).
func EncShlr16(rn Reg) uint16 { return 0x4029 | uint16(rn&0xF)<<8 }

// EncRotL encodes ROTL Rn.
func EncRotL(rn Reg) uint16 { return 0x4004 | uint16(rn&0xF)<<8 }

// EncRotR encodes ROTR Rn.
func EncRotR(rn Reg) uint16 { return 0x4005 | uint16(rn&0xF)<<8 }

// EncRotCL encodes ROTCL Rn (rotate left through T).
func EncRotCL(rn Reg) uint16 { return 0x4024 | uint16(rn&0xF)<<8 }

// EncRotCR encodes ROTCR Rn (rotate right through T).
func EncRotCR(rn Reg) uint16 { return 0x4025 | uint16(rn&0xF)<<8 }

// --- Branch and Control-Flow Instructions ---

// EncBF encodes BF disp8 (no delay slot; target = PC + 4 + int8(disp8)*2).
func EncBF(disp8 int8) uint16 { return 0x8B00 | uint16(uint8(disp8)) }

// EncBFS encodes BF/S disp8 (delayed).
func EncBFS(disp8 int8) uint16 { return 0x8F00 | uint16(uint8(disp8)) }

// EncBT encodes BT disp8 (no delay slot).
func EncBT(disp8 int8) uint16 { return 0x8900 | uint16(uint8(disp8)) }

// EncBTS encodes BT/S disp8 (delayed).
func EncBTS(disp8 int8) uint16 { return 0x8D00 | uint16(uint8(disp8)) }

// EncBRA encodes BRA disp12 (delayed; target = PC + 4 + signExt12(disp12)*2).
func EncBRA(disp12 int16) uint16 { return 0xA000 | uint16(disp12)&0x0FFF }

// EncBSR encodes BSR disp12 (delayed; PR = PC + 4, target = PC + 4 + signExt12(disp12)*2).
func EncBSR(disp12 int16) uint16 { return 0xB000 | uint16(disp12)&0x0FFF }

// EncBRAF encodes BRAF Rm (delayed; target = PC + 4 + Rm).
func EncBRAF(rm Reg) uint16 { return 0x0023 | uint16(rm&0xF)<<8 }

// EncBSRF encodes BSRF Rm (delayed; PR = PC + 4, target = PC + 4 + Rm).
func EncBSRF(rm Reg) uint16 { return 0x0003 | uint16(rm&0xF)<<8 }

// EncJMP encodes JMP @Rm (delayed).
func EncJMP(rm Reg) uint16 { return 0x402B | uint16(rm&0xF)<<8 }

// EncJSR encodes JSR @Rm (delayed; PR = PC + 4).
func EncJSR(rm Reg) uint16 { return 0x400B | uint16(rm&0xF)<<8 }

// EncRTS encodes RTS (delayed; PC = PR).
func EncRTS() uint16 { return 0x000B }

// EncRTE encodes RTE (delayed; pops PC and SR from @R15+).
func EncRTE() uint16 { return 0x002B }

// EncTrapa encodes TRAPA #imm8.
func EncTrapa(imm uint8) uint16 { return 0xC300 | uint16(imm) }

// --- System & Control Register Instructions ---

// EncNop encodes NOP (0x0009).
func EncNop() uint16 { return NopOpcode }

// EncSleep encodes SLEEP (0x001B).
func EncSleep() uint16 { return 0x001B }

// EncClrT encodes CLRT (0x0008).
func EncClrT() uint16 { return 0x0008 }

// EncSetT encodes SETT (0x0018).
func EncSetT() uint16 { return 0x0018 }

// EncClrMAC encodes CLRMAC (0x0028).
func EncClrMAC() uint16 { return 0x0028 }

// EncStcSR encodes STC SR, Rn.
func EncStcSR(rn Reg) uint16 { return 0x0002 | uint16(rn&0xF)<<8 }

// EncStcGBR encodes STC GBR, Rn.
func EncStcGBR(rn Reg) uint16 { return 0x0012 | uint16(rn&0xF)<<8 }

// EncStcVBR encodes STC VBR, Rn.
func EncStcVBR(rn Reg) uint16 { return 0x0022 | uint16(rn&0xF)<<8 }

// EncLdcSR encodes LDC Rm, SR.
func EncLdcSR(rm Reg) uint16 { return 0x400E | uint16(rm&0xF)<<8 }

// EncLdcGBR encodes LDC Rm, GBR.
func EncLdcGBR(rm Reg) uint16 { return 0x401E | uint16(rm&0xF)<<8 }

// EncLdcVBR encodes LDC Rm, VBR.
func EncLdcVBR(rm Reg) uint16 { return 0x402E | uint16(rm&0xF)<<8 }

// EncStcLSR encodes STC.L SR, @-Rn.
func EncStcLSR(rn Reg) uint16 { return 0x4003 | uint16(rn&0xF)<<8 }

// EncLdcLSR encodes LDC.L @Rm+, SR.
func EncLdcLSR(rm Reg) uint16 { return 0x4007 | uint16(rm&0xF)<<8 }

// EncStsMACH encodes STS MACH, Rn.
func EncStsMACH(rn Reg) uint16 { return 0x000A | uint16(rn&0xF)<<8 }

// EncStsMACL encodes STS MACL, Rn.
func EncStsMACL(rn Reg) uint16 { return 0x001A | uint16(rn&0xF)<<8 }

// EncStsPR encodes STS PR, Rn.
func EncStsPR(rn Reg) uint16 { return 0x002A | uint16(rn&0xF)<<8 }

// EncLdsMACH encodes LDS Rm, MACH.
func EncLdsMACH(rm Reg) uint16 { return 0x400A | uint16(rm&0xF)<<8 }

// EncLdsMACL encodes LDS Rm, MACL.
func EncLdsMACL(rm Reg) uint16 { return 0x401A | uint16(rm&0xF)<<8 }

// EncLdsPR encodes LDS Rm, PR.
func EncLdsPR(rm Reg) uint16 { return 0x402A | uint16(rm&0xF)<<8 }

// EncStsLMACH encodes STS.L MACH, @-Rn.
func EncStsLMACH(rn Reg) uint16 { return 0x4002 | uint16(rn&0xF)<<8 }

// EncStsLMACL encodes STS.L MACL, @-Rn.
func EncStsLMACL(rn Reg) uint16 { return 0x4012 | uint16(rn&0xF)<<8 }

// EncStsLPR encodes STS.L PR, @-Rn.
func EncStsLPR(rn Reg) uint16 { return 0x4022 | uint16(rn&0xF)<<8 }

// EncLdsLMACH encodes LDS.L @Rm+, MACH.
func EncLdsLMACH(rm Reg) uint16 { return 0x4006 | uint16(rm&0xF)<<8 }

// EncLdsLMACL encodes LDS.L @Rm+, MACL.
func EncLdsLMACL(rm Reg) uint16 { return 0x4016 | uint16(rm&0xF)<<8 }

// EncLdsLPR encodes LDS.L @Rm+, PR.
func EncLdsLPR(rm Reg) uint16 { return 0x4026 | uint16(rm&0xF)<<8 }

// --- Delay-Slot Classification & Static Validation ---

// IsDelayedBranch reports whether op is an SH-2 delayed control-flow instruction.
func IsDelayedBranch(op uint16) bool {
	hi := op >> 12
	switch hi {
	case 0xA, 0xB: // BRA, BSR
		return true
	case 0x8:
		sub := (op >> 8) & 0xF
		return sub == 0xD || sub == 0xF // BT/S, BF/S
	case 0x0:
		if op == 0x000B || op == 0x002B { // RTS, RTE
			return true
		}
		lo := op & 0xFF
		return lo == 0x03 || lo == 0x23 // BSRF, BRAF
	case 0x4:
		lo := op & 0xFF
		return lo == 0x0B || lo == 0x2B // JSR, JMP
	}
	return false
}

// IsUncondBranch reports whether op unconditionally transfers control (allowing
// a literal pool to be flushed immediately after its delay slot).
func IsUncondBranch(op uint16) bool {
	hi := op >> 12
	switch hi {
	case 0xA: // BRA
		return true
	case 0x0:
		if op == 0x000B || op == 0x002B { // RTS, RTE
			return true
		}
		return (op & 0xFF) == 0x23 // BRAF
	case 0x4:
		return (op & 0xFF) == 0x2B // JMP
	}
	return false
}

// IsBranch reports whether op is any control-flow instruction (delayed or not).
func IsBranch(op uint16) bool {
	if IsDelayedBranch(op) {
		return true
	}
	if op>>12 == 0x8 {
		sub := (op >> 8) & 0xF
		return sub == 0x9 || sub == 0xB // BT, BF
	}
	return false
}

// IsPCRelative reports whether op performs a PC-relative load or address calculation.
func IsPCRelative(op uint16) bool {
	hi := op >> 12
	if hi == 0x9 || hi == 0xD { // MOV.W @(disp,PC),Rn ; MOV.L @(disp,PC),Rn
		return true
	}
	return (op >> 8) == 0xC7 // MOVA @(disp,PC),R0
}

// IsSRWrite reports whether op writes to SR (LDC Rm, SR or LDC.L @Rm+, SR).
func IsSRWrite(op uint16) bool {
	if op>>12 != 0x4 {
		return false
	}
	lo := op & 0xFF
	return lo == 0x0E || lo == 0x07
}

// IsIllegalDelaySlot reports whether op is unconditionally illegal inside any
// SH-2 branch delay slot (branches, TRAPA, PC-relative loads/MOVA).
func IsIllegalDelaySlot(op uint16) bool {
	if IsBranch(op) {
		return true
	}
	if (op >> 8) == 0xC3 { // TRAPA
		return true
	}
	if IsPCRelative(op) {
		return true
	}
	return false
}

// ValidateDelaySlot statically verifies that slotOp is legal inside branchOp's
// delay slot. It rejects branches, TRAPA, PC-relative loads, and SR writes in
// an RTE delay slot.
func ValidateDelaySlot(branchOp, slotOp uint16) error {
	if !IsDelayedBranch(branchOp) {
		return fmt.Errorf("sh2: opcode 0x%04X is not a delayed branch", branchOp)
	}
	if IsIllegalDelaySlot(slotOp) {
		return fmt.Errorf("sh2: illegal instruction 0x%04X in delay slot of 0x%04X", slotOp, branchOp)
	}
	if branchOp == EncRTE() && IsSRWrite(slotOp) {
		return fmt.Errorf("sh2: SR write 0x%04X is forbidden in RTE delay slot", slotOp)
	}
	return nil
}

// InstrRegUsage returns conservative read and write bitmasks for op so the
// delay-slot scheduler can determine whether hoisting op into a branch delay
// slot preserves exact program semantics.
func InstrRegUsage(op uint16) (reads, writes uint32) {
	hi := op >> 12
	rn := Reg((op >> 8) & 0xF)
	rm := Reg((op >> 4) & 0xF)
	lo := op & 0xF

	switch hi {
	case 0xE: // MOV #imm, Rn
		return 0, regBit(rn)
	case 0x7: // ADD #imm, Rn
		return regBit(rn), regBit(rn)
	case 0x9, 0xD: // MOV.W/L @(disp, PC), Rn
		return RegMaskMem, regBit(rn)
	case 0x1: // MOV.L Rm, @(disp4, Rn)
		return regBit(rm) | regBit(rn), RegMaskMem
	case 0x5: // MOV.L @(disp4, Rm), Rn
		return regBit(rm) | RegMaskMem, regBit(rn)
	case 0x2:
		switch lo {
		case 0x0, 0x1, 0x2: // MOV.B/W/L Rm, @Rn
			return regBit(rm) | regBit(rn), RegMaskMem
		case 0x4, 0x5, 0x6: // MOV.B/W/L Rm, @-Rn
			return regBit(rm) | regBit(rn), regBit(rn) | RegMaskMem
		case 0x7: // DIV0S Rm, Rn
			return regBit(rm) | regBit(rn), RegMaskT | RegMaskSR
		case 0x8: // TST Rm, Rn
			return regBit(rm) | regBit(rn), RegMaskT
		case 0x9, 0xA, 0xB: // AND, XOR, OR Rm, Rn
			return regBit(rm) | regBit(rn), regBit(rn)
		case 0xC: // CMP/STR
			return regBit(rm) | regBit(rn), RegMaskT
		case 0xE, 0xF: // MULU.W, MULS.W
			return regBit(rm) | regBit(rn), RegMaskMAC
		}
	case 0x3:
		switch lo {
		case 0x0, 0x2, 0x3, 0x6, 0x7: // CMP/EQ, HS, GE, HI, GT
			return regBit(rm) | regBit(rn), RegMaskT
		case 0x4: // DIV1
			return regBit(rm) | regBit(rn) | RegMaskT | RegMaskSR, regBit(rn) | RegMaskT | RegMaskSR
		case 0x5, 0xD: // DMULU.L, DMULS.L
			return regBit(rm) | regBit(rn), RegMaskMAC
		case 0x8, 0xC: // SUB, ADD
			return regBit(rm) | regBit(rn), regBit(rn)
		case 0xA, 0xB, 0xE, 0xF: // SUBC, SUBV, ADDC, ADDV
			return regBit(rm) | regBit(rn) | RegMaskT, regBit(rn) | RegMaskT
		}
	case 0x6:
		switch lo {
		case 0x0, 0x1, 0x2: // MOV.B/W/L @Rm, Rn
			return regBit(rm) | RegMaskMem, regBit(rn)
		case 0x3: // MOV Rm, Rn
			return regBit(rm), regBit(rn)
		case 0x4, 0x5, 0x6: // MOV.B/W/L @Rm+, Rn
			return regBit(rm) | RegMaskMem, regBit(rm) | regBit(rn)
		case 0x7, 0x8, 0x9, 0xB, 0xC, 0xD, 0xE, 0xF: // NOT, SWAP, NEG, EXTU, EXTS
			return regBit(rm), regBit(rn)
		case 0xA: // NEGC
			return regBit(rm) | RegMaskT, regBit(rn) | RegMaskT
		}
	case 0x8:
		sub := (op >> 8) & 0xF
		switch sub {
		case 0x0, 0x1: // MOV.B/W R0, @(disp, Rm)
			return regBit(R0) | regBit(rm), RegMaskMem
		case 0x4, 0x5: // MOV.B/W @(disp, Rm), R0
			return regBit(rm) | RegMaskMem, regBit(R0)
		case 0x8: // CMP/EQ #imm, R0
			return regBit(R0), RegMaskT
		case 0x9, 0xB, 0xD, 0xF: // BT, BF, BT/S, BF/S
			return RegMaskT, 0
		}
	case 0xC:
		sub := (op >> 8) & 0xF
		switch sub {
		case 0x8: // TST #imm, R0
			return regBit(R0), RegMaskT
		case 0x9, 0xA, 0xB: // AND/XOR/OR #imm, R0
			return regBit(R0), regBit(R0)
		}
	case 0x0:
		if op == NopOpcode {
			return 0, 0
		}
		if op == 0x0008 || op == 0x0018 { // CLRT, SETT
			return 0, RegMaskT
		}
		if op == 0x0019 { // DIV0U
			return 0, RegMaskT | RegMaskSR
		}
		if op == 0x000B { // RTS
			return RegMaskPR, 0
		}
		if op == 0x002B { // RTE
			return regBit(SP) | RegMaskMem, regBit(SP) | RegMaskSR
		}
		lo8 := op & 0xFF
		switch lo8 {
		case 0x03: // BSRF
			return regBit(rn), RegMaskPR
		case 0x23: // BRAF
			return regBit(rn), 0
		case 0x02: // STC SR, Rn
			return RegMaskSR | RegMaskT, regBit(rn)
		case 0x0A, 0x1A: // STS MACH/MACL, Rn
			return RegMaskMAC, regBit(rn)
		case 0x2A: // STS PR, Rn
			return RegMaskPR, regBit(rn)
		case 0x29: // MOVT Rn
			return RegMaskT, regBit(rn)
		}
		switch lo {
		case 0x4, 0x5, 0x6: // MOV.B/W/L Rm, @(R0, Rn)
			return regBit(R0) | regBit(rm) | regBit(rn), RegMaskMem
		case 0x7: // MUL.L Rm, Rn
			return regBit(rm) | regBit(rn), RegMaskMAC
		case 0xC, 0xD, 0xE: // MOV.B/W/L @(R0, Rm), Rn
			return regBit(R0) | regBit(rm) | RegMaskMem, regBit(rn)
		}
	case 0x4:
		lo8 := op & 0xFF
		switch lo8 {
		case 0x00, 0x01, 0x04, 0x05, 0x20, 0x21: // SHLL, SHLR, ROTL, ROTR, SHAL, SHAR
			return regBit(rn), regBit(rn) | RegMaskT
		case 0x08, 0x09, 0x18, 0x19, 0x28, 0x29: // SHLL2/8/16, SHLR2/8/16
			return regBit(rn), regBit(rn)
		case 0x24, 0x25: // ROTCL, ROTCR
			return regBit(rn) | RegMaskT, regBit(rn) | RegMaskT
		case 0x10: // DT Rn
			return regBit(rn), regBit(rn) | RegMaskT
		case 0x11, 0x15: // CMP/PZ, CMP/PL
			return regBit(rn), RegMaskT
		case 0x0B: // JSR @Rn
			return regBit(rn), RegMaskPR
		case 0x2B: // JMP @Rn
			return regBit(rn), 0
		case 0x22: // STS.L PR, @-Rn
			return RegMaskPR | regBit(rn), regBit(rn) | RegMaskMem
		case 0x26: // LDS.L @Rn+, PR
			return regBit(rn) | RegMaskMem, regBit(rn) | RegMaskPR
		case 0x2A: // LDS Rn, PR
			return regBit(rn), RegMaskPR
		case 0x0E: // LDC Rn, SR
			return regBit(rn), RegMaskSR | RegMaskT
		case 0x07: // LDC.L @Rn+, SR
			return regBit(rn) | RegMaskMem, regBit(rn) | RegMaskSR | RegMaskT
		case 0x03: // STC.L SR, @-Rn
			return RegMaskSR | RegMaskT | regBit(rn), regBit(rn) | RegMaskMem
		}
	case 0xA: // BRA
		return 0, 0
	case 0xB: // BSR
		return 0, RegMaskPR
	}

	// Conservative fallback for any unrecognized instruction: touches everything.
	all := ^uint32(0)
	return all, all
}
