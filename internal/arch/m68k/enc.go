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

// Package m68k implements a pure-Go big-endian Motorola 68000 machine-code
// encoder and SSA IR code generator for Sega Mega Drive targets.
// Only base MC68000 instructions and addressing modes are permitted; all 68020+
// extensions are rejected at encode time.
package m68k

import (
	"encoding/binary"
	"fmt"
	"math/bits"
)

// Size specifies the operand width of a 68000 instruction.
type Size uint8

const (
	SizeB Size = 1
	SizeW Size = 2
	SizeL Size = 4
)

func (s Size) String() string {
	switch s {
	case SizeB:
		return "B"
	case SizeW:
		return "W"
	case SizeL:
		return "L"
	default:
		return fmt.Sprintf("Size(%d)", s)
	}
}

func (s Size) bits() (uint16, error) {
	switch s {
	case SizeB:
		return 0, nil
	case SizeW:
		return 1, nil
	case SizeL:
		return 2, nil
	default:
		return 0, fmt.Errorf("m68k: invalid operand size %d", s)
	}
}

func (s Size) moveBits() (uint16, error) {
	switch s {
	case SizeB:
		return 1, nil
	case SizeW:
		return 3, nil
	case SizeL:
		return 2, nil
	default:
		return 0, fmt.Errorf("m68k: invalid MOVE size %d", s)
	}
}

// DReg identifies a 68000 data register (D0..D7).
type DReg uint8

const (
	D0 DReg = iota
	D1
	D2
	D3
	D4
	D5
	D6
	D7
)

// AReg identifies a 68000 address register (A0..A7).
type AReg uint8

const (
	A0 AReg = iota
	A1
	A2
	A3
	A4
	A5
	A6
	A7

	// FP is the ABI frame pointer (A6).
	FP = A6
	// SP is the hardware stack pointer (A7).
	SP = A7
)

// RegMask is a bitmask of registers for MOVEM instructions in canonical order
// (bit 0 = D0 .. bit 7 = D7, bit 8 = A0 .. bit 15 = A7).
type RegMask uint16

const (
	MaskD0 RegMask = 1 << 0
	MaskD1 RegMask = 1 << 1
	MaskD2 RegMask = 1 << 2
	MaskD3 RegMask = 1 << 3
	MaskD4 RegMask = 1 << 4
	MaskD5 RegMask = 1 << 5
	MaskD6 RegMask = 1 << 6
	MaskD7 RegMask = 1 << 7
	MaskA0 RegMask = 1 << 8
	MaskA1 RegMask = 1 << 9
	MaskA2 RegMask = 1 << 10
	MaskA3 RegMask = 1 << 11
	MaskA4 RegMask = 1 << 12
	MaskA5 RegMask = 1 << 13
	MaskA6 RegMask = 1 << 14
	MaskA7 RegMask = 1 << 15
)

// DRegMask returns the RegMask bit for a data register.
func DRegMask(r DReg) RegMask { return RegMask(1 << uint(r)) }

// ARegMask returns the RegMask bit for an address register.
func ARegMask(r AReg) RegMask { return RegMask(1 << (8 + uint(r))) }

// IndexSize specifies whether an index register is sign-extended 16-bit or 32-bit.
type IndexSize uint8

const (
	IndexW IndexSize = 0
	IndexL IndexSize = 1
)

// Cond identifies a 68000 4-bit condition code for Bcc, DBcc, and Scc.
type Cond uint8

const (
	CondT  Cond = 0x0
	CondF  Cond = 0x1
	CondHI Cond = 0x2
	CondLS Cond = 0x3
	CondCC Cond = 0x4
	CondCS Cond = 0x5
	CondNE Cond = 0x6
	CondEQ Cond = 0x7
	CondVC Cond = 0x8
	CondVS Cond = 0x9
	CondPL Cond = 0xA
	CondMI Cond = 0xB
	CondGE Cond = 0xC
	CondLT Cond = 0xD
	CondGT Cond = 0xE
	CondLE Cond = 0xF

	CondHS = CondCC
	CondLO = CondCS
	CondRA = CondF
)

// EAKind identifies a base-68000 effective addressing mode.
type EAKind uint8

const (
	eaInvalid EAKind = iota
	EADataReg
	EAAddrReg
	EAIndirect
	EAPostInc
	EAPreDec
	EADisp16
	EAIndex8
	EAAbsW
	EAAbsL
	EAPCDisp16
	EAPCIndex8
	EAImm
)

// EA represents a base-68000 effective address operand.
type EA struct {
	Kind     EAKind
	Reg      uint8
	Disp     int32
	Addr     uint32
	IndexIsA bool
	IndexReg uint8
	IndexSz  IndexSize
}

func Dn(r DReg) EA            { return EA{Kind: EADataReg, Reg: uint8(r)} }
func An(r AReg) EA            { return EA{Kind: EAAddrReg, Reg: uint8(r)} }
func Ind(r AReg) EA           { return EA{Kind: EAIndirect, Reg: uint8(r)} }
func PostInc(r AReg) EA       { return EA{Kind: EAPostInc, Reg: uint8(r)} }
func PreDec(r AReg) EA        { return EA{Kind: EAPreDec, Reg: uint8(r)} }
func Disp(d int16, r AReg) EA { return EA{Kind: EADisp16, Reg: uint8(r), Disp: int32(d)} }
func AbsW(addr int16) EA      { return EA{Kind: EAAbsW, Disp: int32(addr)} }
func AbsL(addr uint32) EA     { return EA{Kind: EAAbsL, Addr: addr} }
func PCDisp(d int16) EA       { return EA{Kind: EAPCDisp16, Disp: int32(d)} }
func Imm(val uint32) EA       { return EA{Kind: EAImm, Addr: val} }
func ImmS(val int32) EA       { return EA{Kind: EAImm, Addr: uint32(val)} }
func IdxD(d int8, base AReg, idx DReg, sz IndexSize) EA {
	return EA{Kind: EAIndex8, Reg: uint8(base), Disp: int32(d), IndexIsA: false, IndexReg: uint8(idx), IndexSz: sz}
}
func IdxA(d int8, base AReg, idx AReg, sz IndexSize) EA {
	return EA{Kind: EAIndex8, Reg: uint8(base), Disp: int32(d), IndexIsA: true, IndexReg: uint8(idx), IndexSz: sz}
}
func PCIdxD(d int8, idx DReg, sz IndexSize) EA {
	return EA{Kind: EAPCIndex8, Disp: int32(d), IndexIsA: false, IndexReg: uint8(idx), IndexSz: sz}
}
func PCIdxA(d int8, idx AReg, sz IndexSize) EA {
	return EA{Kind: EAPCIndex8, Disp: int32(d), IndexIsA: true, IndexReg: uint8(idx), IndexSz: sz}
}

type eaCat uint8

const (
	eaAny eaCat = iota
	eaData
	eaMemory
	eaControl
	eaAlterable
	eaDataAlterable
	eaMemAlterable
	eaCtrlAlterable
	eaCtrlOrPreDec
	eaCtrlOrPostInc
	eaDataNoImm
)

func (ea EA) validate(cat eaCat, sz Size) error {
	switch ea.Kind {
	case EADataReg, EAAddrReg, EAIndirect, EAPostInc, EAPreDec, EADisp16, EAIndex8:
		if ea.Reg > 7 {
			return fmt.Errorf("m68k: register %d out of range 0..7", ea.Reg)
		}
	case EAAbsW, EAAbsL, EAPCDisp16, EAPCIndex8, EAImm:
	default:
		return fmt.Errorf("m68k: invalid EA kind %d", ea.Kind)
	}

	if ea.Kind == EAIndex8 || ea.Kind == EAPCIndex8 {
		if ea.IndexReg > 7 {
			return fmt.Errorf("m68k: index register %d out of range 0..7", ea.IndexReg)
		}
		if ea.IndexSz != IndexW && ea.IndexSz != IndexL {
			return fmt.Errorf("m68k: invalid index size %d", ea.IndexSz)
		}
		if ea.Disp < -128 || ea.Disp > 127 {
			return fmt.Errorf("m68k: index displacement %d out of int8 range", ea.Disp)
		}
	}
	if ea.Kind == EADisp16 || ea.Kind == EAPCDisp16 || ea.Kind == EAAbsW {
		if ea.Disp < -32768 || ea.Disp > 32767 {
			return fmt.Errorf("m68k: 16-bit displacement %d out of range", ea.Disp)
		}
	}
	if ea.Kind == EAAddrReg && sz == SizeB {
		return fmt.Errorf("m68k: address register An cannot be used with byte size")
	}

	switch cat {
	case eaAny:
		return nil
	case eaData:
		if ea.Kind == EAAddrReg {
			return fmt.Errorf("m68k: An not allowed for data operand")
		}
	case eaDataNoImm:
		if ea.Kind == EAAddrReg || ea.Kind == EAImm {
			return fmt.Errorf("m68k: EA kind %d not allowed here", ea.Kind)
		}
	case eaMemory:
		if ea.Kind == EADataReg || ea.Kind == EAAddrReg {
			return fmt.Errorf("m68k: register direct not allowed for memory operand")
		}
	case eaControl:
		if !ea.isControl() {
			return fmt.Errorf("m68k: EA kind %d is not a control addressing mode", ea.Kind)
		}
	case eaAlterable:
		if !ea.isAlterable() {
			return fmt.Errorf("m68k: EA kind %d is not alterable", ea.Kind)
		}
	case eaDataAlterable:
		if ea.Kind == EAAddrReg || !ea.isAlterable() {
			return fmt.Errorf("m68k: EA kind %d is not data alterable", ea.Kind)
		}
	case eaMemAlterable:
		if ea.Kind == EADataReg || ea.Kind == EAAddrReg || !ea.isAlterable() {
			return fmt.Errorf("m68k: EA kind %d is not memory alterable", ea.Kind)
		}
	case eaCtrlAlterable:
		if !ea.isControl() || !ea.isAlterable() {
			return fmt.Errorf("m68k: EA kind %d is not control alterable", ea.Kind)
		}
	case eaCtrlOrPreDec:
		if ea.Kind != EAPreDec && (!ea.isControl() || !ea.isAlterable()) {
			return fmt.Errorf("m68k: EA kind %d is not control alterable or predecrement", ea.Kind)
		}
	case eaCtrlOrPostInc:
		if ea.Kind != EAPostInc && !ea.isControl() {
			return fmt.Errorf("m68k: EA kind %d is not control or postincrement", ea.Kind)
		}
	}
	return nil
}

func (ea EA) isControl() bool {
	switch ea.Kind {
	case EAIndirect, EADisp16, EAIndex8, EAAbsW, EAAbsL, EAPCDisp16, EAPCIndex8:
		return true
	default:
		return false
	}
}

func (ea EA) isAlterable() bool {
	switch ea.Kind {
	case EADataReg, EAAddrReg, EAIndirect, EAPostInc, EAPreDec, EADisp16, EAIndex8, EAAbsW, EAAbsL:
		return true
	default:
		return false
	}
}

func (ea EA) modeReg() (mode uint16, reg uint16, err error) {
	switch ea.Kind {
	case EADataReg:
		return 0, uint16(ea.Reg), nil
	case EAAddrReg:
		return 1, uint16(ea.Reg), nil
	case EAIndirect:
		return 2, uint16(ea.Reg), nil
	case EAPostInc:
		return 3, uint16(ea.Reg), nil
	case EAPreDec:
		return 4, uint16(ea.Reg), nil
	case EADisp16:
		return 5, uint16(ea.Reg), nil
	case EAIndex8:
		return 6, uint16(ea.Reg), nil
	case EAAbsW:
		return 7, 0, nil
	case EAAbsL:
		return 7, 1, nil
	case EAPCDisp16:
		return 7, 2, nil
	case EAPCIndex8:
		return 7, 3, nil
	case EAImm:
		return 7, 4, nil
	default:
		return 0, 0, fmt.Errorf("m68k: invalid EA kind %d", ea.Kind)
	}
}

func (ea EA) encodeBits() (uint16, error) {
	m, r, err := ea.modeReg()
	if err != nil {
		return 0, err
	}
	return (m << 3) | r, nil
}

// briefExtWord encodes a 68000 brief index extension word with scale=0 (x1).
func (ea EA) briefExtWord() uint16 {
	var w uint16
	if ea.IndexIsA {
		w |= 1 << 15
	}
	w |= uint16(ea.IndexReg&7) << 12
	if ea.IndexSz == IndexL {
		w |= 1 << 11
	}
	// Bits 10..8 must be 000 on base 68000 (scale = 1, brief format).
	w |= uint16(uint8(int8(ea.Disp)))
	return w
}

func (ea EA) appendExt(buf []byte, sz Size) ([]byte, error) {
	switch ea.Kind {
	case EADataReg, EAAddrReg, EAIndirect, EAPostInc, EAPreDec:
		return buf, nil
	case EADisp16, EAAbsW, EAPCDisp16:
		return binary.BigEndian.AppendUint16(buf, uint16(int16(ea.Disp))), nil
	case EAIndex8, EAPCIndex8:
		return binary.BigEndian.AppendUint16(buf, ea.briefExtWord()), nil
	case EAAbsL:
		return binary.BigEndian.AppendUint32(buf, ea.Addr), nil
	case EAImm:
		switch sz {
		case SizeB:
			if ea.Addr > 0xFF && ea.Addr < 0xFFFFFF80 {
				return nil, fmt.Errorf("m68k: immediate 0x%X out of byte range", ea.Addr)
			}
			return binary.BigEndian.AppendUint16(buf, uint16(ea.Addr&0xFF)), nil
		case SizeW:
			if ea.Addr > 0xFFFF && ea.Addr < 0xFFFF8000 {
				return nil, fmt.Errorf("m68k: immediate 0x%X out of word range", ea.Addr)
			}
			return binary.BigEndian.AppendUint16(buf, uint16(ea.Addr&0xFFFF)), nil
		case SizeL:
			return binary.BigEndian.AppendUint32(buf, ea.Addr), nil
		default:
			return nil, fmt.Errorf("m68k: invalid immediate size %d", sz)
		}
	default:
		return nil, fmt.Errorf("m68k: invalid EA kind %d", ea.Kind)
	}
}

// Label identifies a local branch or PC-relative target inside an Emitter stream.
type Label int

type labelRefKind uint8

const (
	refBranchS labelRefKind = iota
	refBranchW
	refDBcc
	refLeaPC
)

type labelRef struct {
	label  Label
	kind   labelRefKind
	opOff  int // offset of the opcode word
	extOff int // offset of the word containing disp16 (or opcode word for .S)
}

type labelState struct {
	bound bool
	off   int
}

// Emitter builds big-endian base-68000 machine code and resolves local labels.
type Emitter struct {
	buf         []byte
	labels      []labelState
	refs        []labelRef
	err         error
	peepEnabled bool
	peep        peepState
}

// NewEmitter returns an empty 68000 code emitter.
func NewEmitter() *Emitter {
	return &Emitter{}
}

// PC returns the current byte offset within the emitted buffer.
func (e *Emitter) PC() int {
	return len(e.buf)
}

// Err returns the first sticky encoding error, if any occurred.
func (e *Emitter) Err() error {
	return e.err
}

// NewLabel allocates a new unbound local label.
func (e *Emitter) NewLabel() Label {
	l := Label(len(e.labels))
	e.labels = append(e.labels, labelState{})
	return l
}

// Bind binds label l to the current byte offset.
func (e *Emitter) Bind(l Label) error {
	if e.err != nil {
		return e.err
	}
	if int(l) < 0 || int(l) >= len(e.labels) {
		return e.fail(fmt.Errorf("m68k: invalid label %d", l))
	}
	if e.labels[l].bound {
		return e.fail(fmt.Errorf("m68k: label %d already bound", l))
	}
	if len(e.buf)%2 != 0 {
		return e.fail(fmt.Errorf("m68k: label %d bound at odd offset 0x%X", l, len(e.buf)))
	}
	e.labels[l] = labelState{bound: true, off: len(e.buf)}
	e.resetPeep()
	return nil
}

// Align2 pads the buffer with a zero byte if the current offset is odd.
func (e *Emitter) Align2() {
	if len(e.buf)%2 != 0 {
		e.buf = append(e.buf, 0)
	}
}

// EmitBytes appends raw bytes (typically read-only data aligned afterward).
func (e *Emitter) EmitBytes(b []byte) error {
	if e.err != nil {
		return e.err
	}
	e.buf = append(e.buf, b...)
	e.resetPeep()
	return nil
}

// EmitWord appends a big-endian 16-bit word.
func (e *Emitter) EmitWord(w uint16) error {
	if e.err != nil {
		return e.err
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, w)
	e.resetPeep()
	return nil
}

// EmitLong appends a big-endian 32-bit longword.
func (e *Emitter) EmitLong(v uint32) error {
	if e.err != nil {
		return e.err
	}
	e.buf = binary.BigEndian.AppendUint32(e.buf, v)
	e.resetPeep()
	return nil
}

// PatchUint32 overwrites a big-endian 32-bit value at byte offset off.
func (e *Emitter) PatchUint32(off int, v uint32) error {
	if e.err != nil {
		return e.err
	}
	if off < 0 || off+4 > len(e.buf) {
		return e.fail(fmt.Errorf("m68k: patch offset %d out of bounds (len %d)", off, len(e.buf)))
	}
	binary.BigEndian.PutUint32(e.buf[off:off+4], v)
	return nil
}

// LabelOffset returns the byte offset of bound label l, or an error if invalid/unbound.
func (e *Emitter) LabelOffset(l Label) (int, error) {
	if int(l) < 0 || int(l) >= len(e.labels) || !e.labels[l].bound {
		return 0, fmt.Errorf("m68k: label %d is not bound", l)
	}
	return e.labels[l].off, nil
}

// Resolve resolves all label references in place and returns the machine code.
func (e *Emitter) Bytes() ([]byte, error) {
	if e.err != nil {
		return nil, e.err
	}
	out := make([]byte, len(e.buf))
	copy(out, e.buf)
	for _, ref := range e.refs {
		if int(ref.label) < 0 || int(ref.label) >= len(e.labels) || !e.labels[ref.label].bound {
			return nil, fmt.Errorf("m68k: unresolved label %d at offset 0x%X", ref.label, ref.opOff)
		}
		target := e.labels[ref.label].off
		base := ref.opOff + 2
		disp := target - base
		if disp%2 != 0 {
			return nil, fmt.Errorf("m68k: odd branch displacement %d to label %d", disp, ref.label)
		}
		switch ref.kind {
		case refBranchS:
			if disp == 0 || disp == -1 || disp < -128 || disp > 126 {
				return nil, fmt.Errorf("m68k: short branch displacement %d out of valid 68000 range [-128..126, !=0]", disp)
			}
			out[ref.opOff+1] = uint8(int8(disp))
		case refBranchW, refDBcc, refLeaPC:
			if disp < -32768 || disp > 32766 {
				return nil, fmt.Errorf("m68k: 16-bit displacement %d out of range [-32768..32766]", disp)
			}
			binary.BigEndian.PutUint16(out[ref.extOff:ref.extOff+2], uint16(int16(disp)))
		}
	}
	return out, nil
}

func (e *Emitter) fail(err error) error {
	if e.err == nil {
		e.err = err
	}
	return e.err
}

func (e *Emitter) preflight() error {
	if e.err != nil {
		return e.err
	}
	if len(e.buf)%2 != 0 {
		return e.fail(fmt.Errorf("m68k: unaligned instruction PC 0x%X", len(e.buf)))
	}
	return nil
}

func checkDReg(r DReg) error {
	if r > D7 {
		return fmt.Errorf("m68k: invalid data register D%d", r)
	}
	return nil
}

func checkAReg(r AReg) error {
	if r > A7 {
		return fmt.Errorf("m68k: invalid address register A%d", r)
	}
	return nil
}

func checkCond(c Cond) error {
	if c > CondLE {
		return fmt.Errorf("m68k: invalid condition code 0x%X", c)
	}
	return nil
}

// Move emits MOVE.<sz> src, dst (for data-alterable destinations; use MoveA for An).
func (e *Emitter) Move(sz Size, src, dst EA) error {
	if err := e.preflight(); err != nil {
		return err
	}
	szBits, err := sz.moveBits()
	if err != nil {
		return e.fail(err)
	}
	if err := src.validate(eaAny, sz); err != nil {
		return e.fail(err)
	}
	if dst.Kind == EAAddrReg {
		return e.fail(fmt.Errorf("m68k: MOVE destination cannot be An; use MoveA"))
	}
	if err := dst.validate(eaDataAlterable, sz); err != nil {
		return e.fail(err)
	}
	if newSrc, handled, err := e.peepRewriteMove(sz, src, dst); handled {
		return err
	} else {
		src = newSrc
	}
	srcBits, err := src.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	dstMode, dstReg, err := dst.modeReg()
	if err != nil {
		return e.fail(err)
	}
	op := (szBits << 12) | (dstReg << 9) | (dstMode << 6) | srcBits
	e.buf = binary.BigEndian.AppendUint16(e.buf, op)
	if e.buf, err = src.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	if e.buf, err = dst.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	e.peepOnMove(sz, src, dst)
	return nil
}

// MoveA emits MOVEA.<sz> src, dst (Word or Long only).
func (e *Emitter) MoveA(sz Size, src EA, dst AReg) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if sz != SizeW && sz != SizeL {
		return e.fail(fmt.Errorf("m68k: MOVEA requires SizeW or SizeL, got %s", sz))
	}
	if err := checkAReg(dst); err != nil {
		return e.fail(err)
	}
	if err := src.validate(eaAny, sz); err != nil {
		return e.fail(err)
	}
	szBits, err := sz.moveBits()
	if err != nil {
		return e.fail(err)
	}
	srcBits, err := src.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	op := (szBits << 12) | (uint16(dst) << 9) | (1 << 6) | srcBits
	e.buf = binary.BigEndian.AppendUint16(e.buf, op)
	if e.buf, err = src.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	if e.peepEnabled {
		e.peepCheckSideEffects(src, false)
		e.peepInvalidateAReg(dst)
	}
	return nil
}

// MoveQ emits MOVEQ #imm8, Dn.
func (e *Emitter) MoveQ(imm int8, dst DReg) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkDReg(dst); err != nil {
		return e.fail(err)
	}
	if e.peepTryElideMoveQ(imm, dst) {
		return nil
	}
	op := uint16(0x7000) | (uint16(dst) << 9) | uint16(uint8(imm))
	e.buf = binary.BigEndian.AppendUint16(e.buf, op)
	e.peepOnMoveQ(imm, dst)
	return nil
}

// MoveMToMem emits MOVEM.<sz> <mask>, <dst> (SizeW or SizeL).
// Canonical mask bits are automatically reversed when dst uses predecrement -(An).
func (e *Emitter) MoveMToMem(sz Size, mask RegMask, dst EA) error {
	return e.emitMoveM(false, sz, mask, dst)
}

// MoveMFromMem emits MOVEM.<sz> <src>, <mask> (SizeW or SizeL).
func (e *Emitter) MoveMFromMem(sz Size, src EA, mask RegMask) error {
	return e.emitMoveM(true, sz, mask, src)
}

func (e *Emitter) emitMoveM(toReg bool, sz Size, mask RegMask, ea EA) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if sz != SizeW && sz != SizeL {
		return e.fail(fmt.Errorf("m68k: MOVEM requires SizeW or SizeL, got %s", sz))
	}
	if mask == 0 {
		return e.fail(fmt.Errorf("m68k: MOVEM register mask cannot be empty"))
	}
	cat := eaCtrlOrPreDec
	base := uint16(0x4880)
	if toReg {
		cat = eaCtrlOrPostInc
		base = 0x4C80
	}
	if err := ea.validate(cat, sz); err != nil {
		return e.fail(err)
	}
	eaBits, err := ea.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	var szBit uint16
	if sz == SizeL {
		szBit = 1 << 6
	}
	encodedMask := uint16(mask)
	if !toReg && ea.Kind == EAPreDec {
		encodedMask = bits.Reverse16(encodedMask)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, base|szBit|eaBits)
	e.buf = binary.BigEndian.AppendUint16(e.buf, encodedMask)
	if e.buf, err = ea.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	if e.peepEnabled {
		e.peepCheckSideEffects(ea, !toReg)
		if toReg {
			for bit := 0; bit < 8; bit++ {
				if (mask & (1 << uint(bit))) != 0 {
					e.peepInvalidateDReg(DReg(bit))
					if e.peep.ccrExactTst && e.peep.ccrReg == DReg(bit) {
						e.peep.ccrExactTst = false
					}
				}
			}
			for bit := 8; bit < 16; bit++ {
				if (mask & (1 << uint(bit))) != 0 {
					e.peepInvalidateAReg(AReg(bit - 8))
				}
			}
		}
	}
	return nil
}

// MoveToSR emits MOVE.W <src>, SR (privileged).
func (e *Emitter) MoveToSR(src EA) error {
	err := e.emitSingleEA(0x46C0, eaData, SizeW, src)
	if err == nil && e.peepEnabled {
		e.peepCheckSideEffects(src, false)
		e.peep.ccrExactTst = false
	}
	return err
}

// MoveFromSR emits MOVE.W SR, <dst>.
func (e *Emitter) MoveFromSR(dst EA) error {
	err := e.emitSingleEA(0x40C0, eaDataAlterable, SizeW, dst)
	if err == nil && e.peepEnabled {
		e.peepCheckSideEffects(dst, dst.Kind != EADataReg)
		if dst.Kind == EADataReg {
			d := DReg(dst.Reg)
			e.peepInvalidateDReg(d)
			if e.peep.ccrExactTst && e.peep.ccrReg == d {
				e.peep.ccrExactTst = false
			}
		}
	}
	return err
}

// MoveToCCR emits MOVE.W <src>, CCR.
func (e *Emitter) MoveToCCR(src EA) error {
	err := e.emitSingleEA(0x44C0, eaData, SizeW, src)
	if err == nil && e.peepEnabled {
		e.peepCheckSideEffects(src, false)
		e.peep.ccrExactTst = false
	}
	return err
}

// Lea emits LEA <src>, An.
func (e *Emitter) Lea(src EA, dst AReg) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkAReg(dst); err != nil {
		return e.fail(err)
	}
	if err := src.validate(eaControl, SizeL); err != nil {
		return e.fail(err)
	}
	if handled, err := e.peepRewriteLea(src, dst); handled {
		return err
	}
	eaBits, err := src.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0x41C0|(uint16(dst)<<9)|eaBits)
	if e.buf, err = src.appendExt(e.buf, SizeL); err != nil {
		return e.fail(err)
	}
	if e.peepEnabled {
		e.peepInvalidateAReg(dst)
	}
	return nil
}

// LeaPC emits LEA (d16, PC), An targeting label l.
func (e *Emitter) LeaPC(l Label, dst AReg) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkAReg(dst); err != nil {
		return e.fail(err)
	}
	if int(l) < 0 || int(l) >= len(e.labels) {
		return e.fail(fmt.Errorf("m68k: invalid label %d", l))
	}
	opOff := len(e.buf)
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0x41FA|(uint16(dst)<<9))
	extOff := len(e.buf)
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0)
	e.refs = append(e.refs, labelRef{label: l, kind: refLeaPC, opOff: opOff, extOff: extOff})
	if e.peepEnabled {
		e.peepInvalidateAReg(dst)
	}
	return nil
}

// Pea emits PEA <src>.
func (e *Emitter) Pea(src EA) error {
	err := e.emitSingleEA(0x4840, eaControl, SizeL, src)
	if err == nil && e.peepEnabled {
		e.peep.slotValid = false
	}
	return err
}

// Add emits ADD.<sz> src, dst (either dst is Dn, or src is Dn and dst is memory alterable).
func (e *Emitter) Add(sz Size, src, dst EA) error {
	return e.emitAddSub(0xD000, sz, src, dst)
}

// Sub emits SUB.<sz> src, dst (either dst is Dn, or src is Dn and dst is memory alterable).
func (e *Emitter) Sub(sz Size, src, dst EA) error {
	return e.emitAddSub(0x9000, sz, src, dst)
}

func (e *Emitter) emitAddSub(base uint16, sz Size, src, dst EA) error {
	if err := e.preflight(); err != nil {
		return err
	}
	szBits, err := sz.bits()
	if err != nil {
		return e.fail(err)
	}
	if dst.Kind == EADataReg {
		if err := checkDReg(DReg(dst.Reg)); err != nil {
			return e.fail(err)
		}
		if err := src.validate(eaAny, sz); err != nil {
			return e.fail(err)
		}
		eaBits, err := src.encodeBits()
		if err != nil {
			return e.fail(err)
		}
		e.buf = binary.BigEndian.AppendUint16(e.buf, base|(uint16(dst.Reg)<<9)|(szBits<<6)|eaBits)
		if e.buf, err = src.appendExt(e.buf, sz); err != nil {
			return e.fail(err)
		}
		if e.peepEnabled {
			e.peepCheckSideEffects(src, false)
			e.peepInvalidateDReg(DReg(dst.Reg))
			e.peep.ccrExactTst = false
		}
		return nil
	}
	if src.Kind == EADataReg {
		if err := checkDReg(DReg(src.Reg)); err != nil {
			return e.fail(err)
		}
		if err := dst.validate(eaMemAlterable, sz); err != nil {
			return e.fail(err)
		}
		eaBits, err := dst.encodeBits()
		if err != nil {
			return e.fail(err)
		}
		e.buf = binary.BigEndian.AppendUint16(e.buf, base|(uint16(src.Reg)<<9)|(1<<8)|(szBits<<6)|eaBits)
		if e.buf, err = dst.appendExt(e.buf, sz); err != nil {
			return e.fail(err)
		}
		if e.peepEnabled {
			e.peepCheckSideEffects(dst, true)
			e.peep.ccrExactTst = false
		}
		return nil
	}
	return e.fail(fmt.Errorf("m68k: ADD/SUB requires Dn as source or destination"))
}

// AddA emits ADDA.<sz> src, dst (SizeW or SizeL).
func (e *Emitter) AddA(sz Size, src EA, dst AReg) error {
	if handled, err := e.peepRewriteAddSubA(false, sz, src, dst); handled {
		return err
	}
	return e.emitArithA(0xD000, sz, src, dst, false)
}

// SubA emits SUBA.<sz> src, dst (SizeW or SizeL).
func (e *Emitter) SubA(sz Size, src EA, dst AReg) error {
	if handled, err := e.peepRewriteAddSubA(true, sz, src, dst); handled {
		return err
	}
	return e.emitArithA(0x9000, sz, src, dst, false)
}

// CmpA emits CMPA.<sz> src, dst (SizeW or SizeL).
func (e *Emitter) CmpA(sz Size, src EA, dst AReg) error {
	return e.emitArithA(0xB000, sz, src, dst, true)
}

func (e *Emitter) emitArithA(base uint16, sz Size, src EA, dst AReg, isCmp bool) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkAReg(dst); err != nil {
		return e.fail(err)
	}
	var opmode uint16
	switch sz {
	case SizeW:
		opmode = 3 << 6
	case SizeL:
		opmode = 7 << 6
	default:
		return e.fail(fmt.Errorf("m68k: ADDA/SUBA/CMPA requires SizeW or SizeL, got %s", sz))
	}
	if err := src.validate(eaAny, sz); err != nil {
		return e.fail(err)
	}
	eaBits, err := src.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, base|(uint16(dst)<<9)|opmode|eaBits)
	if e.buf, err = src.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	if e.peepEnabled {
		e.peepCheckSideEffects(src, false)
		if isCmp {
			e.peep.ccrExactTst = false
		} else {
			e.peepInvalidateAReg(dst)
		}
	}
	return nil
}

// AddI emits ADDI.<sz> #imm, dst.
func (e *Emitter) AddI(sz Size, imm uint32, dst EA) error {
	return e.emitImmOp(0x0600, sz, imm, dst, false)
}

// SubI emits SUBI.<sz> #imm, dst.
func (e *Emitter) SubI(sz Size, imm uint32, dst EA) error {
	return e.emitImmOp(0x0400, sz, imm, dst, false)
}

// AndI emits ANDI.<sz> #imm, dst.
func (e *Emitter) AndI(sz Size, imm uint32, dst EA) error {
	return e.emitImmOp(0x0200, sz, imm, dst, true)
}

// OrI emits ORI.<sz> #imm, dst.
func (e *Emitter) OrI(sz Size, imm uint32, dst EA) error {
	return e.emitImmOp(0x0000, sz, imm, dst, true)
}

// EorI emits EORI.<sz> #imm, dst.
func (e *Emitter) EorI(sz Size, imm uint32, dst EA) error {
	return e.emitImmOp(0x0A00, sz, imm, dst, true)
}

// CmpI emits CMPI.<sz> #imm, dst (data alterable only on base 68000).
func (e *Emitter) CmpI(sz Size, imm uint32, dst EA) error {
	return e.emitImmOp(0x0C00, sz, imm, dst, false)
}

func (e *Emitter) emitImmOp(base uint16, sz Size, imm uint32, dst EA, isLogic bool) error {
	if err := e.preflight(); err != nil {
		return err
	}
	szBits, err := sz.bits()
	if err != nil {
		return e.fail(err)
	}
	if err := dst.validate(eaDataAlterable, sz); err != nil {
		return e.fail(err)
	}
	eaBits, err := dst.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, base|(szBits<<6)|eaBits)
	if e.buf, err = Imm(imm).appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	if e.buf, err = dst.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	if e.peepEnabled {
		if isLogic {
			e.peepOnLogicEA(sz, dst, false)
		} else {
			isCmp := base == 0x0C00
			e.peepCheckSideEffects(dst, !isCmp && dst.Kind != EADataReg)
			if !isCmp && dst.Kind == EADataReg {
				e.peepInvalidateDReg(DReg(dst.Reg))
			}
			e.peep.ccrExactTst = false
		}
	}
	return nil
}

// AndISR emits ANDI.W #imm, SR.
func (e *Emitter) AndISR(imm uint16) error { return e.emitImmWordOp(0x027C, imm) }

// OrISR emits ORI.W #imm, SR.
func (e *Emitter) OrISR(imm uint16) error { return e.emitImmWordOp(0x007C, imm) }

// AndICCR emits ANDI.B #imm, CCR.
func (e *Emitter) AndICCR(imm uint8) error { return e.emitImmWordOp(0x023C, uint16(imm)) }

// OrICCR emits ORI.B #imm, CCR.
func (e *Emitter) OrICCR(imm uint8) error { return e.emitImmWordOp(0x003C, uint16(imm)) }

func (e *Emitter) emitImmWordOp(opcode, imm uint16) error {
	if err := e.preflight(); err != nil {
		return err
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, opcode)
	e.buf = binary.BigEndian.AppendUint16(e.buf, imm)
	if e.peepEnabled {
		e.peep.ccrExactTst = false
	}
	return nil
}

// AddQ emits ADDQ.<sz> #imm, dst where imm is in 1..8.
func (e *Emitter) AddQ(sz Size, imm uint8, dst EA) error {
	return e.emitQuick(0x5000, sz, imm, dst)
}

// SubQ emits SUBQ.<sz> #imm, dst where imm is in 1..8.
func (e *Emitter) SubQ(sz Size, imm uint8, dst EA) error {
	return e.emitQuick(0x5100, sz, imm, dst)
}

func (e *Emitter) emitQuick(base uint16, sz Size, imm uint8, dst EA) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if imm < 1 || imm > 8 {
		return e.fail(fmt.Errorf("m68k: ADDQ/SUBQ immediate %d out of range 1..8", imm))
	}
	szBits, err := sz.bits()
	if err != nil {
		return e.fail(err)
	}
	if err := dst.validate(eaAlterable, sz); err != nil {
		return e.fail(err)
	}
	eaBits, err := dst.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	q := uint16(imm & 7)
	e.buf = binary.BigEndian.AppendUint16(e.buf, base|(q<<9)|(szBits<<6)|eaBits)
	if e.buf, err = dst.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	if e.peepEnabled {
		e.peepCheckSideEffects(dst, dst.Kind != EADataReg && dst.Kind != EAAddrReg)
		if dst.Kind == EAAddrReg {
			e.peepInvalidateAReg(AReg(dst.Reg))
		} else {
			if dst.Kind == EADataReg {
				e.peepInvalidateDReg(DReg(dst.Reg))
			}
			e.peep.ccrExactTst = false
		}
	}
	return nil
}

// MulU emits MULU.W src, dst (16x16 -> 32 unsigned; base 68000 only).
func (e *Emitter) MulU(src EA, dst DReg) error {
	return e.emitMulDiv(0xC0C0, src, dst)
}

// MulS emits MULS.W src, dst (16x16 -> 32 signed; base 68000 only).
func (e *Emitter) MulS(src EA, dst DReg) error {
	return e.emitMulDiv(0xC1C0, src, dst)
}

// DivU emits DIVU.W src, dst (32/16 -> 16r:16q unsigned; base 68000 only).
func (e *Emitter) DivU(src EA, dst DReg) error {
	return e.emitMulDiv(0x80C0, src, dst)
}

// DivS emits DIVS.W src, dst (32/16 -> 16r:16q signed; base 68000 only).
func (e *Emitter) DivS(src EA, dst DReg) error {
	return e.emitMulDiv(0x81C0, src, dst)
}

func (e *Emitter) emitMulDiv(base uint16, src EA, dst DReg) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkDReg(dst); err != nil {
		return e.fail(err)
	}
	if err := src.validate(eaData, SizeW); err != nil {
		return e.fail(err)
	}
	eaBits, err := src.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, base|(uint16(dst)<<9)|eaBits)
	if e.buf, err = src.appendExt(e.buf, SizeW); err != nil {
		return e.fail(err)
	}
	if e.peepEnabled {
		e.peepCheckSideEffects(src, false)
		e.peepOnWriteDReg(dst)
	}
	return nil
}

// And emits AND.<sz> src, dst.
func (e *Emitter) And(sz Size, src, dst EA) error {
	return e.emitLogic(0xC000, sz, src, dst)
}

// Or emits OR.<sz> src, dst.
func (e *Emitter) Or(sz Size, src, dst EA) error {
	return e.emitLogic(0x8000, sz, src, dst)
}

func (e *Emitter) emitLogic(base uint16, sz Size, src, dst EA) error {
	if err := e.preflight(); err != nil {
		return err
	}
	szBits, err := sz.bits()
	if err != nil {
		return e.fail(err)
	}
	if dst.Kind == EADataReg {
		if err := checkDReg(DReg(dst.Reg)); err != nil {
			return e.fail(err)
		}
		if err := src.validate(eaData, sz); err != nil {
			return e.fail(err)
		}
		eaBits, err := src.encodeBits()
		if err != nil {
			return e.fail(err)
		}
		e.buf = binary.BigEndian.AppendUint16(e.buf, base|(uint16(dst.Reg)<<9)|(szBits<<6)|eaBits)
		if e.buf, err = src.appendExt(e.buf, sz); err != nil {
			return e.fail(err)
		}
		e.peepOnLogic(sz, src, dst)
		return nil
	}
	if src.Kind == EADataReg {
		if err := checkDReg(DReg(src.Reg)); err != nil {
			return e.fail(err)
		}
		if err := dst.validate(eaMemAlterable, sz); err != nil {
			return e.fail(err)
		}
		eaBits, err := dst.encodeBits()
		if err != nil {
			return e.fail(err)
		}
		e.buf = binary.BigEndian.AppendUint16(e.buf, base|(uint16(src.Reg)<<9)|(1<<8)|(szBits<<6)|eaBits)
		if e.buf, err = dst.appendExt(e.buf, sz); err != nil {
			return e.fail(err)
		}
		e.peepOnLogic(sz, src, dst)
		return nil
	}
	return e.fail(fmt.Errorf("m68k: AND/OR requires Dn as source or destination"))
}

// Eor emits EOR.<sz> src, dst (on 68000, source is always Dn and dst is data alterable).
func (e *Emitter) Eor(sz Size, src DReg, dst EA) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkDReg(src); err != nil {
		return e.fail(err)
	}
	szBits, err := sz.bits()
	if err != nil {
		return e.fail(err)
	}
	if err := dst.validate(eaDataAlterable, sz); err != nil {
		return e.fail(err)
	}
	eaBits, err := dst.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0xB100|(uint16(src)<<9)|(szBits<<6)|eaBits)
	if e.buf, err = dst.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	e.peepOnLogic(sz, Dn(src), dst)
	return nil
}

// Not emits NOT.<sz> dst.
func (e *Emitter) Not(sz Size, dst EA) error {
	err := e.emitSizedSingleEA(0x4600, eaDataAlterable, sz, dst)
	if err == nil {
		e.peepOnLogicEA(sz, dst, false)
	}
	return err
}

// Neg emits NEG.<sz> dst.
func (e *Emitter) Neg(sz Size, dst EA) error {
	err := e.emitSizedSingleEA(0x4400, eaDataAlterable, sz, dst)
	if err == nil && e.peepEnabled {
		e.peepCheckSideEffects(dst, dst.Kind != EADataReg)
		if dst.Kind == EADataReg {
			e.peepInvalidateDReg(DReg(dst.Reg))
		}
		e.peep.ccrExactTst = false
	}
	return err
}

// Tst emits TST.<sz> dst (data alterable only on base 68000).
func (e *Emitter) Tst(sz Size, dst EA) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if e.peepTryElideTst(sz, dst) {
		return nil
	}
	err := e.emitSizedSingleEA(0x4A00, eaDataAlterable, sz, dst)
	if err == nil {
		e.peepOnTst(sz, dst)
	}
	return err
}

// Clr emits CLR.<sz> dst.
func (e *Emitter) Clr(sz Size, dst EA) error {
	err := e.emitSizedSingleEA(0x4200, eaDataAlterable, sz, dst)
	if err == nil {
		e.peepOnLogicEA(sz, dst, true)
	}
	return err
}

func (e *Emitter) emitSizedSingleEA(base uint16, cat eaCat, sz Size, ea EA) error {
	if err := e.preflight(); err != nil {
		return err
	}
	szBits, err := sz.bits()
	if err != nil {
		return e.fail(err)
	}
	return e.emitSingleEA(base|(szBits<<6), cat, sz, ea)
}

func (e *Emitter) emitSingleEA(opcode uint16, cat eaCat, sz Size, ea EA) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := ea.validate(cat, sz); err != nil {
		return e.fail(err)
	}
	eaBits, err := ea.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, opcode|eaBits)
	if e.buf, err = ea.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	return nil
}

// ExtW emits EXT.W Dn (byte -> word sign extension).
func (e *Emitter) ExtW(dst DReg) error {
	err := e.emitExt(0x4880, dst)
	if err == nil && e.peepEnabled {
		e.peepInvalidateDReg(dst)
		e.peep.ccrExactTst = true
		e.peep.ccrReg = dst
		e.peep.ccrSize = SizeW
	}
	return err
}

// ExtL emits EXT.L Dn (word -> long sign extension).
func (e *Emitter) ExtL(dst DReg) error {
	err := e.emitExt(0x48C0, dst)
	if err == nil && e.peepEnabled {
		e.peepInvalidateDReg(dst)
		e.peep.ccrExactTst = true
		e.peep.ccrReg = dst
		e.peep.ccrSize = SizeL
	}
	return err
}

// Swap emits SWAP Dn.
func (e *Emitter) Swap(dst DReg) error {
	err := e.emitExt(0x4840, dst)
	if err == nil {
		e.peepOnWriteDReg(dst)
	}
	return err
}

func (e *Emitter) emitExt(base uint16, dst DReg) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkDReg(dst); err != nil {
		return e.fail(err)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, base|uint16(dst))
	return nil
}

// ExgDD emits EXG Dx, Dy.
func (e *Emitter) ExgDD(rx, ry DReg) error {
	if err := checkDReg(rx); err != nil {
		return e.fail(err)
	}
	if err := checkDReg(ry); err != nil {
		return e.fail(err)
	}
	err := e.emitFixed(0xC140 | (uint16(rx) << 9) | uint16(ry))
	if err == nil && e.peepEnabled {
		e.peepInvalidateDReg(rx)
		e.peepInvalidateDReg(ry)
		if e.peep.ccrExactTst && (e.peep.ccrReg == rx || e.peep.ccrReg == ry) {
			e.peep.ccrExactTst = false
		}
	}
	return err
}

// ExgAA emits EXG Ax, Ay.
func (e *Emitter) ExgAA(rx, ry AReg) error {
	if err := checkAReg(rx); err != nil {
		return e.fail(err)
	}
	if err := checkAReg(ry); err != nil {
		return e.fail(err)
	}
	err := e.emitFixed(0xC148 | (uint16(rx) << 9) | uint16(ry))
	if err == nil && e.peepEnabled {
		e.peepInvalidateAReg(rx)
		e.peepInvalidateAReg(ry)
	}
	return err
}

// ExgDA emits EXG Dx, Ay.
func (e *Emitter) ExgDA(dx DReg, ay AReg) error {
	if err := checkDReg(dx); err != nil {
		return e.fail(err)
	}
	if err := checkAReg(ay); err != nil {
		return e.fail(err)
	}
	err := e.emitFixed(0xC188 | (uint16(dx) << 9) | uint16(ay))
	if err == nil && e.peepEnabled {
		e.peepInvalidateDReg(dx)
		e.peepInvalidateAReg(ay)
		if e.peep.ccrExactTst && e.peep.ccrReg == dx {
			e.peep.ccrExactTst = false
		}
	}
	return err
}

// Shift/rotate types for 68000 encoding.
const (
	shiftAS  uint16 = 0
	shiftLS  uint16 = 1
	shiftROX uint16 = 2
	shiftRO  uint16 = 3
)

func (e *Emitter) LslImm(sz Size, count uint8, dst DReg) error {
	return e.shiftImm(sz, 1, shiftLS, count, dst)
}
func (e *Emitter) LsrImm(sz Size, count uint8, dst DReg) error {
	return e.shiftImm(sz, 0, shiftLS, count, dst)
}
func (e *Emitter) AslImm(sz Size, count uint8, dst DReg) error {
	return e.shiftImm(sz, 1, shiftAS, count, dst)
}
func (e *Emitter) AsrImm(sz Size, count uint8, dst DReg) error {
	return e.shiftImm(sz, 0, shiftAS, count, dst)
}
func (e *Emitter) RolImm(sz Size, count uint8, dst DReg) error {
	return e.shiftImm(sz, 1, shiftRO, count, dst)
}
func (e *Emitter) RorImm(sz Size, count uint8, dst DReg) error {
	return e.shiftImm(sz, 0, shiftRO, count, dst)
}

func (e *Emitter) LslReg(sz Size, count DReg, dst DReg) error {
	return e.shiftReg(sz, 1, shiftLS, count, dst)
}
func (e *Emitter) LsrReg(sz Size, count DReg, dst DReg) error {
	return e.shiftReg(sz, 0, shiftLS, count, dst)
}
func (e *Emitter) AslReg(sz Size, count DReg, dst DReg) error {
	return e.shiftReg(sz, 1, shiftAS, count, dst)
}
func (e *Emitter) AsrReg(sz Size, count DReg, dst DReg) error {
	return e.shiftReg(sz, 0, shiftAS, count, dst)
}
func (e *Emitter) RolReg(sz Size, count DReg, dst DReg) error {
	return e.shiftReg(sz, 1, shiftRO, count, dst)
}
func (e *Emitter) RorReg(sz Size, count DReg, dst DReg) error {
	return e.shiftReg(sz, 0, shiftRO, count, dst)
}

func (e *Emitter) LslMem(dst EA) error { return e.shiftMem(1, shiftLS, dst) }
func (e *Emitter) LsrMem(dst EA) error { return e.shiftMem(0, shiftLS, dst) }
func (e *Emitter) AslMem(dst EA) error { return e.shiftMem(1, shiftAS, dst) }
func (e *Emitter) AsrMem(dst EA) error { return e.shiftMem(0, shiftAS, dst) }

func (e *Emitter) shiftImm(sz Size, dir, kind uint16, count uint8, dst DReg) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if count < 1 || count > 8 {
		return e.fail(fmt.Errorf("m68k: shift immediate count %d out of range 1..8", count))
	}
	if err := checkDReg(dst); err != nil {
		return e.fail(err)
	}
	szBits, err := sz.bits()
	if err != nil {
		return e.fail(err)
	}
	c := uint16(count & 7)
	op := 0xE000 | (c << 9) | (dir << 8) | (szBits << 6) | (kind << 3) | uint16(dst)
	e.buf = binary.BigEndian.AppendUint16(e.buf, op)
	e.peepOnWriteDReg(dst)
	return nil
}

func (e *Emitter) shiftReg(sz Size, dir, kind uint16, count, dst DReg) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkDReg(count); err != nil {
		return e.fail(err)
	}
	if err := checkDReg(dst); err != nil {
		return e.fail(err)
	}
	szBits, err := sz.bits()
	if err != nil {
		return e.fail(err)
	}
	op := 0xE020 | (uint16(count) << 9) | (dir << 8) | (szBits << 6) | (kind << 3) | uint16(dst)
	e.buf = binary.BigEndian.AppendUint16(e.buf, op)
	e.peepOnWriteDReg(dst)
	return nil
}

func (e *Emitter) shiftMem(dir, kind uint16, dst EA) error {
	err := e.emitSingleEA(0xE0C0|(kind<<9)|(dir<<8), eaMemAlterable, SizeW, dst)
	if err == nil && e.peepEnabled {
		e.peepCheckSideEffects(dst, true)
		e.peep.ccrExactTst = false
	}
	return err
}

// Cmp emits CMP.<sz> src, dst (computes dst - src).
func (e *Emitter) Cmp(sz Size, src EA, dst DReg) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkDReg(dst); err != nil {
		return e.fail(err)
	}
	szBits, err := sz.bits()
	if err != nil {
		return e.fail(err)
	}
	if err := src.validate(eaAny, sz); err != nil {
		return e.fail(err)
	}
	eaBits, err := src.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0xB000|(uint16(dst)<<9)|(szBits<<6)|eaBits)
	if e.buf, err = src.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	if e.peepEnabled {
		e.peepCheckSideEffects(src, false)
		e.peep.ccrExactTst = false
	}
	return nil
}

const (
	bitBTST uint16 = 0
	bitBCHG uint16 = 1
	bitBCLR uint16 = 2
	bitBSET uint16 = 3
)

func (e *Emitter) BtstImm(bit uint8, ea EA) error { return e.bitImm(bitBTST, eaDataNoImm, bit, ea) }
func (e *Emitter) BchgImm(bit uint8, ea EA) error { return e.bitImm(bitBCHG, eaDataAlterable, bit, ea) }
func (e *Emitter) BclrImm(bit uint8, ea EA) error { return e.bitImm(bitBCLR, eaDataAlterable, bit, ea) }
func (e *Emitter) BsetImm(bit uint8, ea EA) error { return e.bitImm(bitBSET, eaDataAlterable, bit, ea) }

func (e *Emitter) BtstReg(bit DReg, ea EA) error { return e.bitReg(bitBTST, eaData, bit, ea) }
func (e *Emitter) BchgReg(bit DReg, ea EA) error { return e.bitReg(bitBCHG, eaDataAlterable, bit, ea) }
func (e *Emitter) BclrReg(bit DReg, ea EA) error { return e.bitReg(bitBCLR, eaDataAlterable, bit, ea) }
func (e *Emitter) BsetReg(bit DReg, ea EA) error { return e.bitReg(bitBSET, eaDataAlterable, bit, ea) }

func bitOpSize(ea EA) Size {
	if ea.Kind == EADataReg {
		return SizeL
	}
	return SizeB
}

func (e *Emitter) bitImm(kind uint16, cat eaCat, bit uint8, ea EA) error {
	if err := e.preflight(); err != nil {
		return err
	}
	sz := bitOpSize(ea)
	if err := ea.validate(cat, sz); err != nil {
		return e.fail(err)
	}
	maxBit := uint8(7)
	if ea.Kind == EADataReg {
		maxBit = 31
	}
	if bit > maxBit {
		return e.fail(fmt.Errorf("m68k: bit index %d exceeds max %d for EA kind %d", bit, maxBit, ea.Kind))
	}
	eaBits, err := ea.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0x0800|(kind<<6)|eaBits)
	e.buf = binary.BigEndian.AppendUint16(e.buf, uint16(bit))
	if e.buf, err = ea.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	if e.peepEnabled {
		isWrite := kind != bitBTST
		e.peepCheckSideEffects(ea, isWrite && ea.Kind != EADataReg)
		if isWrite && ea.Kind == EADataReg {
			e.peepInvalidateDReg(DReg(ea.Reg))
		}
		e.peep.ccrExactTst = false
	}
	return nil
}

func (e *Emitter) bitReg(kind uint16, cat eaCat, bit DReg, ea EA) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkDReg(bit); err != nil {
		return e.fail(err)
	}
	sz := bitOpSize(ea)
	if err := ea.validate(cat, sz); err != nil {
		return e.fail(err)
	}
	eaBits, err := ea.encodeBits()
	if err != nil {
		return e.fail(err)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0x0100|(uint16(bit)<<9)|(kind<<6)|eaBits)
	if e.buf, err = ea.appendExt(e.buf, sz); err != nil {
		return e.fail(err)
	}
	if e.peepEnabled {
		isWrite := kind != bitBTST
		e.peepCheckSideEffects(ea, isWrite && ea.Kind != EADataReg)
		if isWrite && ea.Kind == EADataReg {
			e.peepInvalidateDReg(DReg(ea.Reg))
		}
		e.peep.ccrExactTst = false
	}
	return nil
}

// Scc emits Scc <dst> (sets byte to 0xFF if c is true, 0x00 otherwise).
func (e *Emitter) Scc(c Cond, dst EA) error {
	if err := checkCond(c); err != nil {
		return e.fail(err)
	}
	err := e.emitSingleEA(0x50C0|(uint16(c)<<8), eaDataAlterable, SizeB, dst)
	if err == nil && e.peepEnabled {
		e.peepCheckSideEffects(dst, dst.Kind != EADataReg)
		if dst.Kind == EADataReg {
			d := DReg(dst.Reg)
			e.peepInvalidateDReg(d)
			if e.peep.ccrExactTst && e.peep.ccrReg == d {
				e.peep.ccrExactTst = false
			}
		}
	}
	return err
}

// BraS emits BRA.S to label l.
func (e *Emitter) BraS(l Label) error { return e.emitBranchLabel(0x0, refBranchS, l) }

// BraW emits BRA.W to label l.
func (e *Emitter) BraW(l Label) error { return e.emitBranchLabel(0x0, refBranchW, l) }

// BsrS emits BSR.S to label l.
func (e *Emitter) BsrS(l Label) error { return e.emitBranchLabel(0x1, refBranchS, l) }

// BsrW emits BSR.W to label l.
func (e *Emitter) BsrW(l Label) error { return e.emitBranchLabel(0x1, refBranchW, l) }

// BccS emits Bcc.S to label l (c must be >= CondHI).
func (e *Emitter) BccS(c Cond, l Label) error {
	if err := checkBccCond(c); err != nil {
		return e.fail(err)
	}
	return e.emitBranchLabel(uint16(c), refBranchS, l)
}

// BccW emits Bcc.W to label l (c must be >= CondHI).
func (e *Emitter) BccW(c Cond, l Label) error {
	if err := checkBccCond(c); err != nil {
		return e.fail(err)
	}
	return e.emitBranchLabel(uint16(c), refBranchW, l)
}

func checkBccCond(c Cond) error {
	if c < CondHI || c > CondLE {
		return fmt.Errorf("m68k: invalid Bcc condition 0x%X (use BRA/BSR for 0/1)", c)
	}
	return nil
}

func (e *Emitter) emitBranchLabel(cond uint16, kind labelRefKind, l Label) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if int(l) < 0 || int(l) >= len(e.labels) {
		return e.fail(fmt.Errorf("m68k: invalid label %d", l))
	}
	opOff := len(e.buf)
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0x6000|(cond<<8))
	extOff := len(e.buf)
	if kind == refBranchW {
		e.buf = binary.BigEndian.AppendUint16(e.buf, 0)
	}
	e.refs = append(e.refs, labelRef{label: l, kind: kind, opOff: opOff, extOff: extOff})
	e.resetPeep()
	return nil
}

// DBcc emits DBcc Dn, label.
func (e *Emitter) DBcc(c Cond, dn DReg, l Label) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkCond(c); err != nil {
		return e.fail(err)
	}
	if err := checkDReg(dn); err != nil {
		return e.fail(err)
	}
	if int(l) < 0 || int(l) >= len(e.labels) {
		return e.fail(fmt.Errorf("m68k: invalid label %d", l))
	}
	opOff := len(e.buf)
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0x50C8|(uint16(c)<<8)|uint16(dn))
	extOff := len(e.buf)
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0)
	e.refs = append(e.refs, labelRef{label: l, kind: refDBcc, opOff: opOff, extOff: extOff})
	e.resetPeep()
	return nil
}

// BraDispS emits BRA.S with an explicit PC-relative displacement.
func (e *Emitter) BraDispS(disp int8) error { return e.emitBranchDispS(0x0, disp) }

// BraDispW emits BRA.W with an explicit PC-relative displacement.
func (e *Emitter) BraDispW(disp int16) error { return e.emitBranchDispW(0x0, disp) }

// BsrDispS emits BSR.S with an explicit PC-relative displacement.
func (e *Emitter) BsrDispS(disp int8) error { return e.emitBranchDispS(0x1, disp) }

// BsrDispW emits BSR.W with an explicit PC-relative displacement.
func (e *Emitter) BsrDispW(disp int16) error { return e.emitBranchDispW(0x1, disp) }

// BccDispS emits Bcc.S with an explicit PC-relative displacement.
func (e *Emitter) BccDispS(c Cond, disp int8) error {
	if err := checkBccCond(c); err != nil {
		return e.fail(err)
	}
	return e.emitBranchDispS(uint16(c), disp)
}

// BccDispW emits Bcc.W with an explicit PC-relative displacement.
func (e *Emitter) BccDispW(c Cond, disp int16) error {
	if err := checkBccCond(c); err != nil {
		return e.fail(err)
	}
	return e.emitBranchDispW(uint16(c), disp)
}

func (e *Emitter) emitBranchDispS(cond uint16, disp int8) error {
	if err := e.preflight(); err != nil {
		return err
	}
	// 0x00 selects 16-bit displacement and 0xFF selects 68020+ 32-bit displacement.
	if disp == 0 || disp == -1 || disp%2 != 0 {
		return e.fail(fmt.Errorf("m68k: invalid short branch displacement %d", disp))
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0x6000|(cond<<8)|uint16(uint8(disp)))
	e.resetPeep()
	return nil
}

func (e *Emitter) emitBranchDispW(cond uint16, disp int16) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if disp%2 != 0 {
		return e.fail(fmt.Errorf("m68k: odd word branch displacement %d", disp))
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0x6000|(cond<<8))
	e.buf = binary.BigEndian.AppendUint16(e.buf, uint16(disp))
	e.resetPeep()
	return nil
}

// DBccDisp emits DBcc Dn, disp16 with an explicit PC-relative displacement.
func (e *Emitter) DBccDisp(c Cond, dn DReg, disp int16) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkCond(c); err != nil {
		return e.fail(err)
	}
	if err := checkDReg(dn); err != nil {
		return e.fail(err)
	}
	if disp%2 != 0 {
		return e.fail(fmt.Errorf("m68k: odd DBcc displacement %d", disp))
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0x50C8|(uint16(c)<<8)|uint16(dn))
	e.buf = binary.BigEndian.AppendUint16(e.buf, uint16(disp))
	e.resetPeep()
	return nil
}

// Jmp emits JMP <target>.
func (e *Emitter) Jmp(target EA) error {
	err := e.emitSingleEA(0x4EC0, eaControl, SizeL, target)
	if err == nil {
		e.resetPeep()
	}
	return err
}

// Jsr emits JSR <target>.
func (e *Emitter) Jsr(target EA) error {
	err := e.emitSingleEA(0x4E80, eaControl, SizeL, target)
	if err == nil {
		e.resetPeep()
	}
	return err
}

// Rts emits RTS.
func (e *Emitter) Rts() error {
	err := e.emitFixed(0x4E75)
	if err == nil {
		e.resetPeep()
	}
	return err
}

// Rte emits RTE (privileged).
func (e *Emitter) Rte() error {
	err := e.emitFixed(0x4E73)
	if err == nil {
		e.resetPeep()
	}
	return err
}

// Nop emits NOP.
func (e *Emitter) Nop() error { return e.emitFixed(0x4E71) }

// Illegal emits ILLEGAL (0x4AFC).
func (e *Emitter) Illegal() error {
	err := e.emitFixed(0x4AFC)
	if err == nil {
		e.resetPeep()
	}
	return err
}

// Stop emits STOP #imm16 (privileged).
func (e *Emitter) Stop(sr uint16) error {
	err := e.emitImmWordOp(0x4E72, sr)
	if err == nil {
		e.resetPeep()
	}
	return err
}

// Trap emits TRAP #vec (vec in 0..15).
func (e *Emitter) Trap(vec uint8) error {
	if vec > 15 {
		return e.fail(fmt.Errorf("m68k: TRAP vector %d out of range 0..15", vec))
	}
	err := e.emitFixed(0x4E40 | uint16(vec))
	if err == nil {
		e.resetPeep()
	}
	return err
}

// Link emits LINK An, #disp16 (disp must be even).
func (e *Emitter) Link(an AReg, disp int16) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkAReg(an); err != nil {
		return e.fail(err)
	}
	if disp%2 != 0 {
		return e.fail(fmt.Errorf("m68k: LINK displacement %d must be even", disp))
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0x4E50|uint16(an))
	e.buf = binary.BigEndian.AppendUint16(e.buf, uint16(disp))
	if e.peepEnabled {
		e.peep.slotValid = false
	}
	return nil
}

// Unlk emits UNLK An.
func (e *Emitter) Unlk(an AReg) error {
	if err := e.preflight(); err != nil {
		return err
	}
	if err := checkAReg(an); err != nil {
		return e.fail(err)
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, 0x4E58|uint16(an))
	if e.peepEnabled {
		e.peep.slotValid = false
	}
	return nil
}

func (e *Emitter) emitFixed(op uint16) error {
	if err := e.preflight(); err != nil {
		return err
	}
	e.buf = binary.BigEndian.AppendUint16(e.buf, op)
	return nil
}
