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

// Package z80 implements Chibiten's native Zilog Z80 code generator,
// assembler/encoder, and Mega Drive 8 KB Z80 RAM linker.
package z80

import (
	"encoding/binary"
	"fmt"
)

// Reg8 identifies an 8-bit Z80 register operand (bits 0..2 of standard opcodes).
type Reg8 uint8

const (
	RegB     Reg8 = 0
	RegC     Reg8 = 1
	RegD     Reg8 = 2
	RegE     Reg8 = 3
	RegH     Reg8 = 4
	RegL     Reg8 = 5
	RegIndHL Reg8 = 6 // (HL)
	RegA     Reg8 = 7
)

// Reg16 identifies a 16-bit Z80 register pair for LD/INC/DEC/ADD/ADC/SBC.
type Reg16 uint8

const (
	RegBC Reg16 = 0
	RegDE Reg16 = 1
	RegHL Reg16 = 2
	RegSP Reg16 = 3
)

// Reg16Push identifies a 16-bit Z80 register pair for PUSH/POP.
type Reg16Push uint8

const (
	PushBC Reg16Push = 0
	PushDE Reg16Push = 1
	PushHL Reg16Push = 2
	PushAF Reg16Push = 3
)

// Cond identifies a Z80 branch/call/return condition code.
type Cond uint8

const (
	CondNZ Cond = 0
	CondZ  Cond = 1
	CondNC Cond = 2
	CondC  Cond = 3
	CondPO Cond = 4
	CondPE Cond = 5
	CondP  Cond = 6
	CondM  Cond = 7
)

// ALUOp identifies an 8-bit Z80 ALU operation (bits 5..3 of 0x80..0xBF / 0xC6..0xFE).
type ALUOp uint8

const (
	ALUAdd ALUOp = 0
	ALUAdc ALUOp = 1
	ALUSub ALUOp = 2
	ALUSbc ALUOp = 3
	ALUAnd ALUOp = 4
	ALUXor ALUOp = 5
	ALUOr  ALUOp = 6
	ALUCp  ALUOp = 7
)

// ShiftOp identifies a CB-prefix rotate/shift operation.
type ShiftOp uint8

const (
	ShiftRLC ShiftOp = 0
	ShiftRRC ShiftOp = 1
	ShiftRL  ShiftOp = 2
	ShiftRR  ShiftOp = 3
	ShiftSLA ShiftOp = 4
	ShiftSRA ShiftOp = 5
	ShiftSRL ShiftOp = 7
)

// Section identifies a binary output section in a compiled Z80 unit.
type Section uint8

const (
	SecCode Section = iota
	SecRodata
	SecData
	SecBSS
)

func (s Section) String() string {
	switch s {
	case SecCode:
		return ".text"
	case SecRodata:
		return ".rodata"
	case SecData:
		return ".data"
	case SecBSS:
		return ".bss"
	default:
		return fmt.Sprintf("section(%d)", s)
	}
}

// SymbolDef records a defined symbol's section and section-relative byte offset.
type SymbolDef struct {
	Name    string
	Section Section
	Offset  uint16
}

// RelocKind identifies how a relocation slot is patched at link time.
type RelocKind uint8

const (
	// RelocAbs16 patches a 16-bit little-endian absolute Z80 address.
	RelocAbs16 RelocKind = iota
	// RelocAbs32LE patches a 32-bit little-endian pointer slot (low 16 bits = Z80 addr, high 16 = 0).
	RelocAbs32LE
	// RelocLo8 patches an 8-bit immediate with the low byte of a resolved Z80 address.
	RelocLo8
	// RelocHi8 patches an 8-bit immediate with the high byte of a resolved Z80 address.
	RelocHi8
)

// Reloc records an unresolved symbol reference inside a compiled Z80 section.
type Reloc struct {
	Section Section
	Offset  uint32
	Target  string
	Addend  int32
	Kind    RelocKind
}

type localFixup struct {
	offset   uint32
	label    string
	relative bool
	relaxJP  bool // true for JP/JP cc (NZ,Z,NC,C) eligible to relax to 2-byte JR/JR cc
}

type dataSpan struct {
	start uint32
	end   uint32
}

// Builder emits Zilog Z80 machine code with local labels and external relocations.
type Builder struct {
	buf       []byte
	labels    map[string]uint32
	fixups    []localFixup
	relocs    []Reloc
	dataSpans []dataSpan
}

// NewBuilder creates an empty Z80 instruction builder.
func NewBuilder() *Builder {
	return &Builder{
		labels: make(map[string]uint32),
	}
}

// Len returns the number of emitted bytes.
func (b *Builder) Len() uint32 {
	return uint32(len(b.buf))
}

// Emit appends raw bytes.
func (b *Builder) Emit(raw ...byte) {
	b.buf = append(b.buf, raw...)
}

// EmitU16 appends a 16-bit little-endian value.
func (b *Builder) EmitU16(v uint16) {
	b.buf = append(b.buf, byte(v), byte(v>>8))
}

// EmitLabelWord appends a 16-bit little-endian placeholder fixed up to local label lbl.
func (b *Builder) EmitLabelWord(lbl string) {
	b.fixups = append(b.fixups, localFixup{offset: uint32(len(b.buf)), label: lbl})
	b.EmitU16(0)
}

// AddDataSpan marks [start, end) in the code buffer as inline read-only data (e.g. jump tables)
// so peephole optimization and RST promotion never decode it as instructions.
func (b *Builder) AddDataSpan(start, end uint32) {
	if end > start {
		b.dataSpans = append(b.dataSpans, dataSpan{start: start, end: end})
	}
}

// Label binds a local label at the current byte offset.
func (b *Builder) Label(name string) {
	b.labels[name] = uint32(len(b.buf))
}

// AddReloc16 emits a 16-bit placeholder and records an absolute 16-bit relocation.
func (b *Builder) AddReloc16(target string, addend int32) {
	b.relocs = append(b.relocs, Reloc{
		Section: SecCode,
		Offset:  uint32(len(b.buf)),
		Target:  target,
		Addend:  addend,
		Kind:    RelocAbs16,
	})
	b.EmitU16(0)
}

// AddRelocLo8 emits an 8-bit placeholder and records a low-byte relocation for target+addend.
func (b *Builder) AddRelocLo8(target string, addend int32) {
	b.relocs = append(b.relocs, Reloc{
		Section: SecCode,
		Offset:  uint32(len(b.buf)),
		Target:  target,
		Addend:  addend,
		Kind:    RelocLo8,
	})
	b.Emit(0)
}

// AddRelocHi8 emits an 8-bit placeholder and records a high-byte relocation for target+addend.
func (b *Builder) AddRelocHi8(target string, addend int32) {
	b.relocs = append(b.relocs, Reloc{
		Section: SecCode,
		Offset:  uint32(len(b.buf)),
		Target:  target,
		Addend:  addend,
		Kind:    RelocHi8,
	})
	b.Emit(0)
}

// Resolve patches all local label branches and returns the code slice and relocations.
// baseOffset is the starting address of this code stream (typically Z80CodeBase = 0x0040)
// used only for absolute local JP/CALL targets; external targets use Relocs.
func (b *Builder) Resolve(baseOffset uint16) ([]byte, []Reloc, error) {
	out := make([]byte, len(b.buf))
	copy(out, b.buf)
	for _, f := range b.fixups {
		target, ok := b.labels[f.label]
		if !ok {
			return nil, nil, fmt.Errorf("z80: undefined local label %q", f.label)
		}
		if f.relative {
			disp := int32(target) - int32(f.offset+1)
			if disp < -128 || disp > 127 {
				return nil, nil, fmt.Errorf("z80: relative branch to %q out of range (%d)", f.label, disp)
			}
			out[f.offset] = byte(int8(disp))
		} else {
			addr := uint32(baseOffset) + target
			if addr > 0xFFFF {
				return nil, nil, fmt.Errorf("z80: local label %q address 0x%X exceeds 16-bit range", f.label, addr)
			}
			binary.LittleEndian.PutUint16(out[f.offset:f.offset+2], uint16(addr))
		}
	}
	return out, b.relocs, nil
}

// Finalize relaxes short 3-byte local JP/JP cc instructions to 2-byte JR/JR cc,
// resolves all relative branches, and converts remaining local absolute fixups into SecCode relocations.
func (b *Builder) Finalize(localPrefix string) ([]byte, map[string]uint16, []Reloc, error) {
	code, syms, rels, _, err := b.FinalizeWithRST(localPrefix, false, nil, nil, nil)
	return code, syms, rels, err
}

// FinalizeWithRST runs peephole optimization, optional hot-call RST promotion (slots 0x20/0x28/0x30),
// and iterative JP->JR relaxation.
func (b *Builder) FinalizeWithRST(localPrefix string, promoteHotCalls bool, noStackArg map[string]bool, ret32Funcs map[string]bool, noRetHLFuncs map[string]bool) ([]byte, map[string]uint16, []Reloc, [3]string, error) {
	// Iterative JP -> JR relaxation pass: shrink any relaxable JP/JP cc within [-128, +127] bytes.
	buf := append([]byte(nil), b.buf...)
	labels := make(map[string]uint32, len(b.labels))
	for k, v := range b.labels {
		labels[k] = v
	}
	fixups := append([]localFixup(nil), b.fixups...)
	rels := append([]Reloc(nil), b.relocs...)
	spans := append([]dataSpan(nil), b.dataSpans...)
	var hotRST [3]string

	// Run bytecode peephole optimization before RST promotion and JP->JR relaxation.
	buf, labels, fixups, rels, spans = peepholeOptimize(buf, labels, fixups, rels, spans, noRetHLFuncs, hotRST)

	if promoteHotCalls {
		buf, labels, fixups, rels, spans, hotRST = promoteHotCallsToRST(buf, labels, fixups, rels, spans)
		buf, labels, fixups, rels, spans = stripInlinedRSTRT(buf, labels, fixups, rels, spans, hotRST)
		buf, labels, fixups, rels, spans = promoteIXScratchToDE(buf, labels, fixups, rels, spans, ret32Funcs)
		buf, labels, fixups, rels, spans = dropUnusedIXFrames(buf, labels, fixups, rels, spans)
		buf, labels, fixups, rels, spans = tailCallThroughPopBC(buf, labels, fixups, rels, spans, noStackArg)
		buf, labels, fixups, rels, spans = dropUnusedBCSaves(buf, labels, fixups, rels, spans, hotRST)
	}

	relaxPass := func() (bool, error) {
		anyShrunk := false
		for {
			shrunk := false
			for fi := 0; fi < len(fixups); fi++ {
				f := fixups[fi]
				if f.relative || !f.relaxJP {
					continue
				}
				target, ok := labels[f.label]
				if !ok {
					return false, fmt.Errorf("z80: undefined local label %q", f.label)
				}
				// Instruction starts at opPos = f.offset - 1. As a 2-byte JR, PC after fetch is opPos + 2 = f.offset + 1.
				opPos := f.offset - 1
				adjTarget := target
				if target > f.offset+1 {
					adjTarget-- // target shifts left by 1 when we remove the 3rd byte
				}
				disp := int32(adjTarget) - int32(opPos+2)
				if disp < -128 || disp > 127 {
					continue
				}
				// Convert opcode at opPos from JP/JP cc to JR/JR cc and drop byte at f.offset+1.
				switch buf[opPos] {
				case 0xC3: // JP nn -> JR e
					buf[opPos] = 0x18
				case 0xC2: // JP NZ -> JR NZ
					buf[opPos] = 0x20
				case 0xCA: // JP Z -> JR Z
					buf[opPos] = 0x28
				case 0xD2: // JP NC -> JR NC
					buf[opPos] = 0x30
				case 0xDA: // JP C -> JR C
					buf[opPos] = 0x38
				default:
					continue
				}
				delPos := f.offset + 1
				buf = append(buf[:delPos], buf[delPos+1:]...)
				fixups[fi].relative = true
				fixups[fi].relaxJP = false
				for k, v := range labels {
					if v > delPos {
						labels[k] = v - 1
					}
				}
				for j := range fixups {
					if fixups[j].offset > delPos {
						fixups[j].offset--
					}
				}
				for j := range rels {
					if rels[j].Offset > delPos {
						rels[j].Offset--
					}
				}
				for j := range spans {
					if spans[j].start > delPos {
						spans[j].start--
					}
					if spans[j].end > delPos {
						spans[j].end--
					}
				}
				shrunk = true
				anyShrunk = true
			}
			if !shrunk {
				break
			}
		}
		return anyShrunk, nil
	}

	for round := 0; round < 3; round++ {
		shrunkRelax, err := relaxPass()
		if err != nil {
			return nil, nil, nil, hotRST, err
		}
		prevLen := len(buf)
		buf, labels, fixups, rels, spans = peepholeOptimize(buf, labels, fixups, rels, spans, noRetHLFuncs, hotRST)
		if promoteHotCalls {
			buf, labels, fixups, rels, spans = promoteIXScratchToDE(buf, labels, fixups, rels, spans, ret32Funcs)
			buf, labels, fixups, rels, spans = tailCallThroughPopBC(buf, labels, fixups, rels, spans, noStackArg)
			buf, labels, fixups, rels, spans = dropUnusedBCSaves(buf, labels, fixups, rels, spans, hotRST)
		}
		if !shrunkRelax && len(buf) == prevLen {
			break
		}
	}
	buf, labels, fixups, rels, spans = hlReusePass(buf, labels, fixups, rels, spans)
	if _, err := relaxPass(); err != nil {
		return nil, nil, nil, hotRST, err
	}

	syms := make(map[string]uint16, len(labels))
	for name, off := range labels {
		if off > 0xFFFF {
			return nil, nil, nil, hotRST, fmt.Errorf("z80: label %q offset 0x%X exceeds 16-bit range", name, off)
		}
		syms[localPrefix+name] = uint16(off)
	}
	for _, f := range fixups {
		target, ok := labels[f.label]
		if !ok {
			return nil, nil, nil, hotRST, fmt.Errorf("z80: undefined local label %q", f.label)
		}
		if f.relative {
			disp := int32(target) - int32(f.offset+1)
			if disp < -128 || disp > 127 {
				return nil, nil, nil, hotRST, fmt.Errorf("z80: relative branch to %q out of range (%d)", f.label, disp)
			}
			buf[f.offset] = byte(int8(disp))
		} else {
			rels = append(rels, Reloc{
				Section: SecCode,
				Offset:  f.offset,
				Target:  localPrefix + f.label,
				Addend:  0,
				Kind:    RelocAbs16,
			})
		}
	}
	return buf, syms, rels, hotRST, nil
}

// --- Core Z80 instruction emitters ---

func (b *Builder) NOP()  { b.Emit(0x00) }
func (b *Builder) HALT() { b.Emit(0x76) }
func (b *Builder) DI()   { b.Emit(0xF3) }
func (b *Builder) EI()   { b.Emit(0xFB) }
func (b *Builder) IM1()  { b.Emit(0xED, 0x56) }
func (b *Builder) RET()  { b.Emit(0xC9) }
func (b *Builder) RETI() { b.Emit(0xED, 0x4D) }
func (b *Builder) RST(vec uint8) {
	b.Emit(0xC7 | (vec & 0x38))
}
func (b *Builder) RETCc(cc Cond) {
	b.Emit(0xC0 | (uint8(cc) << 3))
}

func (b *Builder) EXDEHL()  { b.Emit(0xEB) }
func (b *Builder) EXSPHL()  { b.Emit(0xE3) }
func (b *Builder) EXAF()    { b.Emit(0x08) }
func (b *Builder) EXX()     { b.Emit(0xD9) }
func (b *Builder) LDI()     { b.Emit(0xED, 0xA0) }
func (b *Builder) LDIR()    { b.Emit(0xED, 0xB0) }
func (b *Builder) LDDR()    { b.Emit(0xED, 0xB8) }
func (b *Builder) CPL()     { b.Emit(0x2F) }
func (b *Builder) NEG()     { b.Emit(0xED, 0x44) }
func (b *Builder) SCF()     { b.Emit(0x37) }
func (b *Builder) CCF()     { b.Emit(0x3F) }
func (b *Builder) RLCA()    { b.Emit(0x07) }
func (b *Builder) RRCA()    { b.Emit(0x0F) }
func (b *Builder) RLA()     { b.Emit(0x17) }
func (b *Builder) RRA()     { b.Emit(0x1F) }
func (b *Builder) LDSPHL()  { b.Emit(0xF9) }
func (b *Builder) LDSPIX()  { b.Emit(0xDD, 0xF9) }
func (b *Builder) JPHL()    { b.Emit(0xE9) }
func (b *Builder) JPIY()    { b.Emit(0xFD, 0xE9) }
func (b *Builder) PUSHIX()  { b.Emit(0xDD, 0xE5) }
func (b *Builder) POPIX()   { b.Emit(0xDD, 0xE1) }
func (b *Builder) PUSHIY()  { b.Emit(0xFD, 0xE5) }
func (b *Builder) POPIY()   { b.Emit(0xFD, 0xE1) }
func (b *Builder) INCIX()   { b.Emit(0xDD, 0x23) }
func (b *Builder) DECIX()   { b.Emit(0xDD, 0x2B) }
func (b *Builder) ADDIXSP() { b.Emit(0xDD, 0x39) }
func (b *Builder) ADDIXBC() { b.Emit(0xDD, 0x09) }
func (b *Builder) ADDIXDE() { b.Emit(0xDD, 0x19) }

// 8-bit loads.
func (b *Builder) LDRR(dst, src Reg8) { b.Emit(0x40 | (uint8(dst) << 3) | uint8(src)) }
func (b *Builder) LDRN(dst Reg8, n uint8) {
	b.Emit(0x06|(uint8(dst)<<3), n)
}
func (b *Builder) LDAIndBC()             { b.Emit(0x0A) }
func (b *Builder) LDAIndDE()             { b.Emit(0x1A) }
func (b *Builder) LDIndBCA()             { b.Emit(0x02) }
func (b *Builder) LDIndDEA()             { b.Emit(0x12) }
func (b *Builder) LDAIndImm(addr uint16) { b.Emit(0x3A); b.EmitU16(addr) }
func (b *Builder) LDIndImmA(addr uint16) { b.Emit(0x32); b.EmitU16(addr) }
func (b *Builder) LDAIndSym(sym string, addend int32) {
	b.Emit(0x3A)
	b.AddReloc16(sym, addend)
}
func (b *Builder) LDIndSymA(sym string, addend int32) {
	b.Emit(0x32)
	b.AddReloc16(sym, addend)
}

// IX-indexed 8-bit loads.
func (b *Builder) LDRIX(dst Reg8, disp int8)  { b.Emit(0xDD, 0x46|(uint8(dst)<<3), byte(disp)) }
func (b *Builder) LDIXR(disp int8, src Reg8)  { b.Emit(0xDD, 0x70|uint8(src), byte(disp)) }
func (b *Builder) LDIXN(disp int8, imm uint8) { b.Emit(0xDD, 0x36, byte(disp), imm) }
func (b *Builder) LDIXImm(imm uint16)         { b.Emit(0xDD, 0x21); b.EmitU16(imm) }
func (b *Builder) LDIYImm(imm uint16)         { b.Emit(0xFD, 0x21); b.EmitU16(imm) }

// 16-bit loads & stack ops.
func (b *Builder) LD16Imm(dst Reg16, imm uint16) {
	b.Emit(0x01 | (uint8(dst) << 4))
	b.EmitU16(imm)
}
func (b *Builder) LD16Sym(dst Reg16, sym string, addend int32) {
	b.Emit(0x01 | (uint8(dst) << 4))
	b.AddReloc16(sym, addend)
}
func (b *Builder) LDHLIndImm(addr uint16) { b.Emit(0x2A); b.EmitU16(addr) }
func (b *Builder) LDIndImmHL(addr uint16) { b.Emit(0x22); b.EmitU16(addr) }
func (b *Builder) LDHLIndSym(sym string, addend int32) {
	b.Emit(0x2A)
	b.AddReloc16(sym, addend)
}
func (b *Builder) LDIndSymHL(sym string, addend int32) {
	b.Emit(0x22)
	b.AddReloc16(sym, addend)
}
func (b *Builder) LD16IndImm(dst Reg16, addr uint16) {
	if dst == RegHL {
		b.LDHLIndImm(addr)
		return
	}
	b.Emit(0xED, 0x4B|(uint8(dst)<<4))
	b.EmitU16(addr)
}
func (b *Builder) LD16IndSym(dst Reg16, sym string, addend int32) {
	if dst == RegHL {
		b.LDHLIndSym(sym, addend)
		return
	}
	b.Emit(0xED, 0x4B|(uint8(dst)<<4))
	b.AddReloc16(sym, addend)
}
func (b *Builder) LDIndImm16(addr uint16, src Reg16) {
	if src == RegHL {
		b.LDIndImmHL(addr)
		return
	}
	b.Emit(0xED, 0x43|(uint8(src)<<4))
	b.EmitU16(addr)
}
func (b *Builder) PUSH(r Reg16Push) { b.Emit(0xC5 | (uint8(r) << 4)) }
func (b *Builder) POP(r Reg16Push)  { b.Emit(0xC1 | (uint8(r) << 4)) }

// 8-bit ALU.
func (b *Builder) ALUR(op ALUOp, src Reg8)   { b.Emit(0x80 | (uint8(op) << 3) | uint8(src)) }
func (b *Builder) ALUN(op ALUOp, imm uint8)  { b.Emit(0xC6|(uint8(op)<<3), imm) }
func (b *Builder) ALUIX(op ALUOp, disp int8) { b.Emit(0xDD, 0x86|(uint8(op)<<3), byte(disp)) }
func (b *Builder) INC8(r Reg8)               { b.Emit(0x04 | (uint8(r) << 3)) }
func (b *Builder) DEC8(r Reg8)               { b.Emit(0x05 | (uint8(r) << 3)) }

// 16-bit ALU.
func (b *Builder) ADDHL(r Reg16) { b.Emit(0x09 | (uint8(r) << 4)) }
func (b *Builder) ADCHL(r Reg16) { b.Emit(0xED, 0x4A|(uint8(r)<<4)) }
func (b *Builder) SBCHL(r Reg16) { b.Emit(0xED, 0x42|(uint8(r)<<4)) }
func (b *Builder) INC16(r Reg16) { b.Emit(0x03 | (uint8(r) << 4)) }
func (b *Builder) DEC16(r Reg16) { b.Emit(0x0B | (uint8(r) << 4)) }

// CB-prefix shifts and bit operations.
func (b *Builder) Shift(op ShiftOp, r Reg8) { b.Emit(0xCB, (uint8(op)<<3)|uint8(r)) }
func (b *Builder) BIT(bit uint8, r Reg8)    { b.Emit(0xCB, 0x40|((bit&7)<<3)|uint8(r)) }
func (b *Builder) RES(bit uint8, r Reg8)    { b.Emit(0xCB, 0x80|((bit&7)<<3)|uint8(r)) }
func (b *Builder) SET(bit uint8, r Reg8)    { b.Emit(0xCB, 0xC0|((bit&7)<<3)|uint8(r)) }

// Jumps & calls (local labels and external symbols).
func (b *Builder) JPLabel(lbl string) {
	b.Emit(0xC3)
	b.fixups = append(b.fixups, localFixup{offset: uint32(len(b.buf)), label: lbl, relaxJP: true})
	b.EmitU16(0)
}
func (b *Builder) JPCcLabel(cc Cond, lbl string) {
	b.Emit(0xC2 | (uint8(cc) << 3))
	b.fixups = append(b.fixups, localFixup{offset: uint32(len(b.buf)), label: lbl, relaxJP: cc <= CondC})
	b.EmitU16(0)
}
func (b *Builder) JRSelf(disp int8) { b.Emit(0x18, byte(disp)) }
func (b *Builder) JRLabel(lbl string) {
	b.Emit(0x18)
	b.fixups = append(b.fixups, localFixup{offset: uint32(len(b.buf)), label: lbl, relative: true})
	b.Emit(0)
}
func (b *Builder) JRCcLabel(cc Cond, lbl string) {
	// Only NZ(0), Z(1), NC(2), C(3) are valid for JR cc.
	b.Emit(0x20 | ((uint8(cc) & 3) << 3))
	b.fixups = append(b.fixups, localFixup{offset: uint32(len(b.buf)), label: lbl, relative: true})
	b.Emit(0)
}
func (b *Builder) DJNZLabel(lbl string) {
	b.Emit(0x10)
	b.fixups = append(b.fixups, localFixup{offset: uint32(len(b.buf)), label: lbl, relative: true})
	b.Emit(0)
}
func (b *Builder) JPSym(sym string) {
	b.Emit(0xC3)
	b.AddReloc16(sym, 0)
}
func (b *Builder) CALLSym(sym string) {
	b.Emit(0xCD)
	b.AddReloc16(sym, 0)
}
func (b *Builder) CALLLabel(lbl string) {
	b.Emit(0xCD)
	b.fixups = append(b.fixups, localFixup{offset: uint32(len(b.buf)), label: lbl})
	b.EmitU16(0)
}
