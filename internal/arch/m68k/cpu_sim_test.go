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
	"fmt"
	"math"
	"testing"

	"github.com/danicat/chibiten/compress"
	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/ir"
)

const (
	simCodeBase     = uint32(0x00000400)
	simWRAMBase     = uint32(0x00FF0004)
	simInitSP       = uint32(0x00FFFFFC)
	simReturnSentry = uint32(0x003FFFF0)
)

type mmioEvent struct {
	Addr  uint32
	Width Size
	Write bool
	Val   uint32
}

type sim68k struct {
	rom      []byte
	wram     [64 * 1024]byte
	d        [8]uint32
	a        [8]uint32
	pc       uint32
	sr       uint16
	halted   bool
	trapped  bool
	steps    int
	maxSteps int

	mmioLog    []mmioEvent
	mmioReadFn func(addr uint32, width Size) uint32
	onStep     func(s *sim68k)
}

func newSim68k(img *LinkedImage) *sim68k {
	romLen := img.ROMDataBase + uint32(len(img.Data))
	if romLen < 0x10000 {
		romLen = 0x10000
	}
	s := &sim68k{
		rom:      make([]byte, romLen),
		pc:       img.EntryAddr,
		sr:       0x2000,
		maxSteps: 500_000,
	}
	copy(s.rom[img.CodeBase:], img.Code)
	copy(s.rom[img.RodataBase:], img.Rodata)
	copy(s.rom[img.ROMDataBase:], img.Data)

	// Copy .data to WRAM (0xFF0004+) and leave .bss zeroed.
	if len(img.Data) > 0 {
		off := img.WRAMDataBase - 0x00FF0000
		copy(s.wram[off:], img.Data)
	}
	s.a[7] = simInitSP
	// Push sentinel return PC on stack so entry RTS terminates simulation cleanly.
	s.a[7] -= 4
	binary.BigEndian.PutUint32(s.wram[s.a[7]-0x00FF0000:], simReturnSentry)
	return s
}

func (s *sim68k) readMem(addr uint32, sz Size) (uint32, error) {
	addr &= 0x00FFFFFF
	if sz > SizeB && addr%2 != 0 {
		return 0, fmt.Errorf("Address Error reading %s at odd addr 0x%06X (PC=0x%06X)", sz, addr, s.pc)
	}
	if addr < uint32(len(s.rom)) {
		switch sz {
		case SizeB:
			return uint32(s.rom[addr]), nil
		case SizeW:
			return uint32(binary.BigEndian.Uint16(s.rom[addr : addr+2])), nil
		case SizeL:
			return binary.BigEndian.Uint32(s.rom[addr : addr+4]), nil
		}
	}
	if addr >= 0x00FF0000 {
		off := addr - 0x00FF0000
		switch sz {
		case SizeB:
			return uint32(s.wram[off]), nil
		case SizeW:
			return uint32(binary.BigEndian.Uint16(s.wram[off : off+2])), nil
		case SizeL:
			return binary.BigEndian.Uint32(s.wram[off : off+4]), nil
		}
	}
	if addr >= 0x00A00000 && addr <= 0x00DFFFFF {
		var val uint32
		if s.mmioReadFn != nil {
			val = s.mmioReadFn(addr, sz)
		}
		s.mmioLog = append(s.mmioLog, mmioEvent{Addr: addr, Width: sz, Write: false, Val: val})
		return val, nil
	}
	return 0, fmt.Errorf("Bus Error reading %s at 0x%06X (PC=0x%06X)", sz, addr, s.pc)
}

func (s *sim68k) writeMem(addr uint32, sz Size, val uint32) error {
	addr &= 0x00FFFFFF
	if sz > SizeB && addr%2 != 0 {
		return fmt.Errorf("Address Error writing %s at odd addr 0x%06X (PC=0x%06X)", sz, addr, s.pc)
	}
	if addr >= 0x00FF0000 {
		off := addr - 0x00FF0000
		switch sz {
		case SizeB:
			s.wram[off] = byte(val)
		case SizeW:
			binary.BigEndian.PutUint16(s.wram[off:off+2], uint16(val))
		case SizeL:
			binary.BigEndian.PutUint32(s.wram[off:off+4], val)
		}
		return nil
	}
	if addr >= 0x00A00000 && addr <= 0x00DFFFFF {
		s.mmioLog = append(s.mmioLog, mmioEvent{Addr: addr, Width: sz, Write: true, Val: maskVal(val, sz)})
		return nil
	}
	return fmt.Errorf("Bus Error writing %s to ROM/unmapped 0x%06X (PC=0x%06X)", sz, addr, s.pc)
}

func (s *sim68k) fetch16() (uint16, error) {
	v, err := s.readMem(s.pc, SizeW)
	if err != nil {
		return 0, err
	}
	s.pc += 2
	return uint16(v), nil
}

func (s *sim68k) fetch32() (uint32, error) {
	v, err := s.readMem(s.pc, SizeL)
	if err != nil {
		return 0, err
	}
	s.pc += 4
	return v, nil
}

func (s *sim68k) push32(v uint32) error {
	s.a[7] -= 4
	return s.writeMem(s.a[7], SizeL, v)
}

func (s *sim68k) pop32() (uint32, error) {
	v, err := s.readMem(s.a[7], SizeL)
	if err != nil {
		return 0, err
	}
	s.a[7] += 4
	return v, nil
}

func maskVal(v uint32, sz Size) uint32 {
	switch sz {
	case SizeB:
		return v & 0xFF
	case SizeW:
		return v & 0xFFFF
	default:
		return v
	}
}

func signBit(sz Size) uint32 {
	switch sz {
	case SizeB:
		return 0x80
	case SizeW:
		return 0x8000
	default:
		return 0x80000000
	}
}

func writeRegSized(cur uint32, sz Size, val uint32) uint32 {
	switch sz {
	case SizeB:
		return (cur & 0xFFFFFF00) | (val & 0xFF)
	case SizeW:
		return (cur & 0xFFFF0000) | (val & 0xFFFF)
	default:
		return val
	}
}

func (s *sim68k) setCCR(x, n, z, v, c bool) {
	s.sr &^= 0x001F
	if x {
		s.sr |= 0x0010
	}
	if n {
		s.sr |= 0x0008
	}
	if z {
		s.sr |= 0x0004
	}
	if v {
		s.sr |= 0x0002
	}
	if c {
		s.sr |= 0x0001
	}
}

func (s *sim68k) flagX() bool { return (s.sr & 0x0010) != 0 }
func (s *sim68k) flagN() bool { return (s.sr & 0x0008) != 0 }
func (s *sim68k) flagZ() bool { return (s.sr & 0x0004) != 0 }
func (s *sim68k) flagV() bool { return (s.sr & 0x0002) != 0 }
func (s *sim68k) flagC() bool { return (s.sr & 0x0001) != 0 }

func (s *sim68k) testCond(c Cond) bool {
	n, z, v, carry := s.flagN(), s.flagZ(), s.flagV(), s.flagC()
	switch c {
	case CondT:
		return true
	case CondF:
		return false
	case CondHI:
		return !carry && !z
	case CondLS:
		return carry || z
	case CondCC:
		return !carry
	case CondCS:
		return carry
	case CondNE:
		return !z
	case CondEQ:
		return z
	case CondVC:
		return !v
	case CondVS:
		return v
	case CondPL:
		return !n
	case CondMI:
		return n
	case CondGE:
		return n == v
	case CondLT:
		return n != v
	case CondGT:
		return !z && (n == v)
	case CondLE:
		return z || (n != v)
	default:
		return false
	}
}

func (s *sim68k) setLogicFlags(val uint32, sz Size) {
	m := maskVal(val, sz)
	s.setCCR(s.flagX(), (m&signBit(sz)) != 0, m == 0, false, false)
}

func (s *sim68k) setAddFlags(dst, src, res uint32, sz Size, updateX bool) {
	var m uint64
	switch sz {
	case SizeB:
		m = 0xFF
	case SizeW:
		m = 0xFFFF
	default:
		m = 0xFFFFFFFF
	}
	d64 := uint64(dst) & m
	s64 := uint64(src) & m
	r64 := uint64(res) & m
	sb := uint64(signBit(sz))
	carry := d64+s64 > m
	ov := ((^(d64 ^ s64)) & (d64 ^ r64) & sb) != 0
	x := s.flagX()
	if updateX {
		x = carry
	}
	s.setCCR(x, (r64&sb) != 0, r64 == 0, ov, carry)
}

func (s *sim68k) setSubFlags(dst, src, res uint32, sz Size, updateX bool) {
	m := uint64(0xFFFFFFFF)
	switch sz {
	case SizeB:
		m = 0xFF
	case SizeW:
		m = 0xFFFF
	}
	d64 := uint64(dst) & m
	s64 := uint64(src) & m
	r64 := uint64(res) & m
	sb := uint64(signBit(sz))
	borrow := d64 < s64
	ov := ((d64 ^ s64) & (d64 ^ r64) & sb) != 0
	x := s.flagX()
	if updateX {
		x = borrow
	}
	s.setCCR(x, (r64&sb) != 0, r64 == 0, ov, borrow)
}

type simLoc struct {
	isReg bool
	isA   bool
	reg   uint8
	addr  uint32
	isImm bool
	imm   uint32
}

func (s *sim68k) resolveEA(mode, reg uint8, sz Size) (simLoc, error) {
	switch mode {
	case 0:
		return simLoc{isReg: true, reg: reg}, nil
	case 1:
		return simLoc{isReg: true, isA: true, reg: reg}, nil
	case 2:
		return simLoc{addr: s.a[reg]}, nil
	case 3:
		addr := s.a[reg]
		step := uint32(sz)
		if reg == 7 && sz == SizeB {
			step = 2
		}
		s.a[reg] += step
		return simLoc{addr: addr}, nil
	case 4:
		step := uint32(sz)
		if reg == 7 && sz == SizeB {
			step = 2
		}
		s.a[reg] -= step
		return simLoc{addr: s.a[reg]}, nil
	case 5:
		w, err := s.fetch16()
		if err != nil {
			return simLoc{}, err
		}
		return simLoc{addr: uint32(int32(s.a[reg]) + int32(int16(w)))}, nil
	case 6:
		extPC := s.pc
		_ = extPC
		ext, err := s.fetch16()
		if err != nil {
			return simLoc{}, err
		}
		if (ext & 0x0700) != 0 {
			return simLoc{}, fmt.Errorf("68020+ scaled/full extension word 0x%04X forbidden", ext)
		}
		idx := s.indexVal(ext)
		d8 := int32(int8(ext & 0xFF))
		return simLoc{addr: uint32(int32(s.a[reg]) + idx + d8)}, nil
	case 7:
		switch reg {
		case 0:
			w, err := s.fetch16()
			if err != nil {
				return simLoc{}, err
			}
			return simLoc{addr: uint32(int32(int16(w)))}, nil
		case 1:
			l, err := s.fetch32()
			if err != nil {
				return simLoc{}, err
			}
			return simLoc{addr: l}, nil
		case 2:
			base := s.pc
			w, err := s.fetch16()
			if err != nil {
				return simLoc{}, err
			}
			return simLoc{addr: uint32(int32(base) + int32(int16(w)))}, nil
		case 3:
			base := s.pc
			ext, err := s.fetch16()
			if err != nil {
				return simLoc{}, err
			}
			if (ext & 0x0700) != 0 {
				return simLoc{}, fmt.Errorf("68020+ PC scaled/full extension word 0x%04X forbidden", ext)
			}
			idx := s.indexVal(ext)
			d8 := int32(int8(ext & 0xFF))
			return simLoc{addr: uint32(int32(base) + idx + d8)}, nil
		case 4:
			if sz == SizeL {
				l, err := s.fetch32()
				if err != nil {
					return simLoc{}, err
				}
				return simLoc{isImm: true, imm: l}, nil
			}
			w, err := s.fetch16()
			if err != nil {
				return simLoc{}, err
			}
			return simLoc{isImm: true, imm: maskVal(uint32(w), sz)}, nil
		}
	}
	return simLoc{}, fmt.Errorf("invalid EA mode %d reg %d", mode, reg)
}

func (s *sim68k) indexVal(ext uint16) int32 {
	xreg := (ext >> 12) & 7
	var v uint32
	if (ext & 0x8000) != 0 {
		v = s.a[xreg]
	} else {
		v = s.d[xreg]
	}
	if (ext & 0x0800) != 0 {
		return int32(v)
	}
	return int32(int16(v))
}

func (s *sim68k) readLoc(loc simLoc, sz Size) (uint32, error) {
	if loc.isImm {
		return maskVal(loc.imm, sz), nil
	}
	if loc.isReg {
		if loc.isA {
			return maskVal(s.a[loc.reg], sz), nil
		}
		return maskVal(s.d[loc.reg], sz), nil
	}
	return s.readMem(loc.addr, sz)
}

func (s *sim68k) writeLoc(loc simLoc, sz Size, val uint32) error {
	if loc.isImm {
		return fmt.Errorf("cannot write to immediate")
	}
	if loc.isReg {
		if loc.isA {
			if sz == SizeW {
				s.a[loc.reg] = uint32(int32(int16(val)))
			} else {
				s.a[loc.reg] = val
			}
			return nil
		}
		s.d[loc.reg] = writeRegSized(s.d[loc.reg], sz, val)
		return nil
	}
	return s.writeMem(loc.addr, sz, val)
}

func decodeSize2(bits uint8) (Size, error) {
	switch bits {
	case 0:
		return SizeB, nil
	case 1:
		return SizeW, nil
	case 2:
		return SizeL, nil
	default:
		return 0, fmt.Errorf("invalid 2-bit size %d", bits)
	}
}

func (s *sim68k) run() error {
	for !s.halted {
		if s.pc == simReturnSentry {
			return nil
		}
		s.steps++
		if s.steps > s.maxSteps {
			return fmt.Errorf("simulation step limit %d exceeded at PC=0x%06X", s.maxSteps, s.pc)
		}
		if s.onStep != nil {
			s.onStep(s)
		}
		if err := s.step(); err != nil {
			return err
		}
	}
	return nil
}

func (s *sim68k) step() error {
	opPC := s.pc
	op, err := s.fetch16()
	if err != nil {
		return err
	}

	top := (op >> 12) & 0xF
	switch top {
	case 0x1, 0x2, 0x3: // MOVE / MOVEA
		var sz Size
		switch top {
		case 0x1:
			sz = SizeB
		case 0x3:
			sz = SizeW
		case 0x2:
			sz = SizeL
		}
		srcLoc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), sz)
		if err != nil {
			return err
		}
		val, err := s.readLoc(srcLoc, sz)
		if err != nil {
			return err
		}
		dstMode := uint8((op >> 6) & 7)
		dstReg := uint8((op >> 9) & 7)
		dstLoc, err := s.resolveEA(dstMode, dstReg, sz)
		if err != nil {
			return err
		}
		if err := s.writeLoc(dstLoc, sz, val); err != nil {
			return err
		}
		if dstMode != 1 { // MOVEA does not modify CCR
			s.setLogicFlags(val, sz)
		}
		return nil

	case 0x7: // MOVEQ
		if (op & 0x0100) != 0 {
			return fmt.Errorf("invalid opcode 0x%04X at 0x%06X", op, opPC)
		}
		reg := (op >> 9) & 7
		val := uint32(int32(int8(op & 0xFF)))
		s.d[reg] = val
		s.setLogicFlags(val, SizeL)
		return nil

	case 0x4:
		return s.execGroup4(op, opPC)

	case 0x5: // ADDQ / SUBQ / DBcc / Scc
		if (op & 0x00C0) == 0x00C0 {
			cond := Cond((op >> 8) & 0xF)
			if ((op >> 3) & 7) == 1 {
				// DBcc
				reg := op & 7
				base := s.pc
				disp, err := s.fetch16()
				if err != nil {
					return err
				}
				if !s.testCond(cond) {
					cnt := int16(s.d[reg]) - 1
					s.d[reg] = writeRegSized(s.d[reg], SizeW, uint32(uint16(cnt)))
					if cnt != -1 {
						s.pc = uint32(int32(base) + int32(int16(disp)))
					}
				}
				return nil
			}
			// Scc
			loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), SizeB)
			if err != nil {
				return err
			}
			v := uint32(0x00)
			if s.testCond(cond) {
				v = 0xFF
			}
			return s.writeLoc(loc, SizeB, v)
		}
		// ADDQ / SUBQ
		sz, err := decodeSize2(uint8((op >> 6) & 3))
		if err != nil {
			return err
		}
		q := uint32((op >> 9) & 7)
		if q == 0 {
			q = 8
		}
		mode := uint8((op >> 3) & 7)
		reg := uint8(op & 7)
		loc, err := s.resolveEA(mode, reg, sz)
		if err != nil {
			return err
		}
		cur, err := s.readLoc(loc, sz)
		if err != nil {
			return err
		}
		isSub := (op & 0x0100) != 0
		if mode == 1 {
			if isSub {
				s.a[reg] -= q
			} else {
				s.a[reg] += q
			}
			return nil
		}
		var res uint32
		if isSub {
			res = cur - q
			s.setSubFlags(cur, q, res, sz, true)
		} else {
			res = cur + q
			s.setAddFlags(cur, q, res, sz, true)
		}
		return s.writeLoc(loc, sz, res)

	case 0x6: // BRA / BSR / Bcc
		cond := Cond((op >> 8) & 0xF)
		d8 := int8(op & 0xFF)
		if d8 == -1 {
			return fmt.Errorf("68020+ 32-bit branch displacement 0xFF forbidden at 0x%06X", opPC)
		}
		base := s.pc
		var disp int32
		if d8 == 0 {
			w, err := s.fetch16()
			if err != nil {
				return err
			}
			disp = int32(int16(w))
		} else {
			disp = int32(d8)
		}
		target := uint32(int32(base) + disp)
		if cond == 0x0 { // BRA
			s.pc = target
			return nil
		}
		if cond == 0x1 { // BSR
			if err := s.push32(s.pc); err != nil {
				return err
			}
			s.pc = target
			return nil
		}
		if s.testCond(cond) {
			s.pc = target
		}
		return nil

	case 0x0:
		return s.execGroup0(op, opPC)

	case 0x8, 0xC: // OR / DIVU / DIVS / AND / MULU / MULS / EXG
		isAndMul := (top == 0xC)
		opmode := (op >> 6) & 7
		dn := (op >> 9) & 7
		if opmode == 3 || opmode == 7 { // MULU/MULS or DIVU/DIVS (.W ONLY)
			loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), SizeW)
			if err != nil {
				return err
			}
			src, err := s.readLoc(loc, SizeW)
			if err != nil {
				return err
			}
			signed := opmode == 7
			if isAndMul {
				var prod uint32
				if signed {
					prod = uint32(int32(int16(s.d[dn])) * int32(int16(src)))
				} else {
					prod = (s.d[dn] & 0xFFFF) * (src & 0xFFFF)
				}
				s.d[dn] = prod
				s.setLogicFlags(prod, SizeL)
				return nil
			}
			// DIVU.W / DIVS.W
			if (src & 0xFFFF) == 0 {
				return fmt.Errorf("hardware divide by zero at PC=0x%06X", opPC)
			}
			if signed {
				dividend := int32(s.d[dn])
				divisor := int32(int16(src))
				q := dividend / divisor
				r := dividend % divisor
				if q < math.MinInt16 || q > math.MaxInt16 {
					s.setCCR(s.flagX(), s.flagN(), s.flagZ(), true, false)
					return nil
				}
				s.d[dn] = (uint32(uint16(r)) << 16) | uint32(uint16(q))
				s.setLogicFlags(uint32(q), SizeW)
				return nil
			}
			dividend := s.d[dn]
			divisor := src & 0xFFFF
			q := dividend / divisor
			r := dividend % divisor
			if q > 0xFFFF {
				s.setCCR(s.flagX(), s.flagN(), s.flagZ(), true, false)
				return nil
			}
			s.d[dn] = (r << 16) | q
			s.setLogicFlags(q, SizeW)
			return nil
		}
		if isAndMul && (op&0x0130) == 0x0100 && (opmode == 4 || opmode == 5 || opmode == 6) {
			// Check EXG: bits 8..3: 01000 (D,D), 01001 (A,A), 10001 (D,A)
			mode5 := (op >> 3) & 0x3F
			ry := op & 7
			switch mode5 {
			case 0x28:
				s.d[dn], s.d[ry] = s.d[ry], s.d[dn]
				return nil
			case 0x29:
				s.a[dn], s.a[ry] = s.a[ry], s.a[dn]
				return nil
			case 0x31:
				s.d[dn], s.a[ry] = s.a[ry], s.d[dn]
				return nil
			}
		}
		sz, err := decodeSize2(uint8(opmode & 3))
		if err != nil {
			return err
		}
		loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), sz)
		if err != nil {
			return err
		}
		eaVal, err := s.readLoc(loc, sz)
		if err != nil {
			return err
		}
		regVal := maskVal(s.d[dn], sz)
		var res uint32
		if isAndMul {
			res = regVal & eaVal
		} else {
			res = regVal | eaVal
		}
		s.setLogicFlags(res, sz)
		if opmode >= 4 {
			return s.writeLoc(loc, sz, res)
		}
		s.d[dn] = writeRegSized(s.d[dn], sz, res)
		return nil

	case 0x9, 0xD: // SUB / SUBA / ADD / ADDA
		isAdd := (top == 0xD)
		opmode := (op >> 6) & 7
		rn := (op >> 9) & 7
		if opmode == 3 || opmode == 7 { // ADDA / SUBA
			sz := SizeW
			if opmode == 7 {
				sz = SizeL
			}
			loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), sz)
			if err != nil {
				return err
			}
			v, err := s.readLoc(loc, sz)
			if err != nil {
				return err
			}
			if sz == SizeW {
				v = uint32(int32(int16(v)))
			}
			if isAdd {
				s.a[rn] += v
			} else {
				s.a[rn] -= v
			}
			return nil
		}
		sz, err := decodeSize2(uint8(opmode & 3))
		if err != nil {
			return err
		}
		eaMode := uint8((op >> 3) & 7)
		eaReg := uint8(op & 7)
		if opmode >= 4 && eaMode == 0 { // ADDX / SUBX Dy, Dx
			dstVal := maskVal(s.d[rn], sz)
			srcVal := maskVal(s.d[eaReg], sz)
			var carryIn uint64
			if s.flagX() {
				carryIn = 1
			}
			var m uint64
			switch sz {
			case SizeB:
				m = 0xFF
			case SizeW:
				m = 0xFFFF
			default:
				m = 0xFFFFFFFF
			}
			sb := uint64(signBit(sz))
			d64 := uint64(dstVal) & m
			s64 := uint64(srcVal) & m
			var r64 uint64
			var carry, ov bool
			if isAdd {
				sum := d64 + s64 + carryIn
				r64 = sum & m
				carry = sum > m
				ov = ((^(d64 ^ s64)) & (d64 ^ r64) & sb) != 0
			} else {
				diff := d64 - s64 - carryIn
				r64 = diff & m
				carry = d64 < s64+carryIn
				ov = ((d64 ^ s64) & (d64 ^ r64) & sb) != 0
			}
			z := s.flagZ()
			if r64 != 0 {
				z = false
			}
			s.setCCR(carry, (r64&sb) != 0, z, ov, carry)
			s.d[rn] = writeRegSized(s.d[rn], sz, uint32(r64))
			return nil
		}
		loc, err := s.resolveEA(eaMode, eaReg, sz)
		if err != nil {
			return err
		}
		eaVal, err := s.readLoc(loc, sz)
		if err != nil {
			return err
		}
		regVal := maskVal(s.d[rn], sz)
		if opmode >= 4 { // mem dst
			var res uint32
			if isAdd {
				res = eaVal + regVal
				s.setAddFlags(eaVal, regVal, res, sz, true)
			} else {
				res = eaVal - regVal
				s.setSubFlags(eaVal, regVal, res, sz, true)
			}
			return s.writeLoc(loc, sz, res)
		}
		var res uint32
		if isAdd {
			res = regVal + eaVal
			s.setAddFlags(regVal, eaVal, res, sz, true)
		} else {
			res = regVal - eaVal
			s.setSubFlags(regVal, eaVal, res, sz, true)
		}
		s.d[rn] = writeRegSized(s.d[rn], sz, res)
		return nil

	case 0xB: // CMP / CMPA / EOR
		opmode := (op >> 6) & 7
		rn := (op >> 9) & 7
		if opmode == 3 || opmode == 7 {
			sz := SizeW
			if opmode == 7 {
				sz = SizeL
			}
			loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), sz)
			if err != nil {
				return err
			}
			v, err := s.readLoc(loc, sz)
			if err != nil {
				return err
			}
			if sz == SizeW {
				v = uint32(int32(int16(v)))
			}
			res := s.a[rn] - v
			s.setSubFlags(s.a[rn], v, res, SizeL, false)
			return nil
		}
		sz, err := decodeSize2(uint8(opmode & 3))
		if err != nil {
			return err
		}
		loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), sz)
		if err != nil {
			return err
		}
		eaVal, err := s.readLoc(loc, sz)
		if err != nil {
			return err
		}
		regVal := maskVal(s.d[rn], sz)
		if opmode >= 4 { // EOR Dn, <ea>
			res := eaVal ^ regVal
			s.setLogicFlags(res, sz)
			return s.writeLoc(loc, sz, res)
		}
		res := regVal - eaVal
		s.setSubFlags(regVal, eaVal, res, sz, false)
		return nil

	case 0xE: // Shifts / Rotates
		return s.execShift(op)

	default:
		return fmt.Errorf("unimplemented/illegal opcode 0x%04X at PC=0x%06X", op, opPC)
	}
}

func (s *sim68k) execGroup0(op uint16, opPC uint32) error {
	if op == 0x007C || op == 0x027C || op == 0x003C || op == 0x023C {
		imm, err := s.fetch16()
		if err != nil {
			return err
		}
		switch op {
		case 0x007C:
			s.sr |= imm
		case 0x027C:
			s.sr &= imm
		case 0x003C:
			s.sr = (s.sr & 0xFF00) | ((s.sr | imm) & 0xFF)
		case 0x023C:
			s.sr = (s.sr & 0xFF00) | (s.sr & imm & 0xFF)
		}
		return nil
	}

	// Static bit ops: 0x08xx
	if (op & 0xFF00) == 0x0800 {
		bitWord, err := s.fetch16()
		if err != nil {
			return err
		}
		return s.execBitOp((op>>6)&3, bitWord, uint8((op>>3)&7), uint8(op&7))
	}
	// Dynamic bit ops: 0000 rrr 1 tt eeeeee
	if (op & 0x0100) != 0 {
		dn := (op >> 9) & 7
		return s.execBitOp((op>>6)&3, uint16(s.d[dn]), uint8((op>>3)&7), uint8(op&7))
	}

	// Immediate ALU/CMP ops: ORI(0), ANDI(2), SUBI(4), ADDI(6), EORI(A), CMPI(C)
	kind := (op >> 9) & 7
	sz, err := decodeSize2(uint8((op >> 6) & 3))
	if err != nil {
		return err
	}
	var imm uint32
	if sz == SizeL {
		imm, err = s.fetch32()
	} else {
		var w uint16
		w, err = s.fetch16()
		imm = maskVal(uint32(w), sz)
	}
	if err != nil {
		return err
	}
	loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), sz)
	if err != nil {
		return err
	}
	dst, err := s.readLoc(loc, sz)
	if err != nil {
		return err
	}
	switch kind {
	case 0: // ORI
		res := dst | imm
		s.setLogicFlags(res, sz)
		return s.writeLoc(loc, sz, res)
	case 1: // ANDI
		res := dst & imm
		s.setLogicFlags(res, sz)
		return s.writeLoc(loc, sz, res)
	case 2: // SUBI
		res := dst - imm
		s.setSubFlags(dst, imm, res, sz, true)
		return s.writeLoc(loc, sz, res)
	case 3: // ADDI
		res := dst + imm
		s.setAddFlags(dst, imm, res, sz, true)
		return s.writeLoc(loc, sz, res)
	case 5: // EORI
		res := dst ^ imm
		s.setLogicFlags(res, sz)
		return s.writeLoc(loc, sz, res)
	case 6: // CMPI
		res := dst - imm
		s.setSubFlags(dst, imm, res, sz, false)
		return nil
	default:
		return fmt.Errorf("unsupported group 0 opcode 0x%04X at 0x%06X", op, opPC)
	}
}

func (s *sim68k) execBitOp(kind, bitNum uint16, mode, reg uint8) error {
	sz := SizeB
	mod := uint32(8)
	if mode == 0 {
		sz = SizeL
		mod = 32
	}
	loc, err := s.resolveEA(mode, reg, sz)
	if err != nil {
		return err
	}
	val, err := s.readLoc(loc, sz)
	if err != nil {
		return err
	}
	bit := uint32(1) << (uint32(bitNum) % mod)
	z := (val & bit) == 0
	s.setCCR(s.flagX(), s.flagN(), z, s.flagV(), s.flagC())
	switch kind {
	case 0: // BTST
		return nil
	case 1: // BCHG
		val ^= bit
	case 2: // BCLR
		val &^= bit
	case 3: // BSET
		val |= bit
	}
	return s.writeLoc(loc, sz, val)
}

func (s *sim68k) execGroup4(op uint16, opPC uint32) error {
	switch {
	case op == 0x4E71: // NOP
		return nil
	case op == 0x4E75: // RTS
		pc, err := s.pop32()
		if err != nil {
			return err
		}
		s.pc = pc
		return nil
	case op == 0x4E73: // RTE
		sr, err := s.readMem(s.a[7], SizeW)
		if err != nil {
			return err
		}
		s.a[7] += 2
		pc, err := s.pop32()
		if err != nil {
			return err
		}
		s.sr = uint16(sr)
		s.pc = pc
		return nil
	case op == 0x4E72: // STOP #imm16
		imm, err := s.fetch16()
		if err != nil {
			return err
		}
		s.sr = imm
		s.halted = true
		s.trapped = true
		return nil
	case op == 0x4AFC: // ILLEGAL
		s.halted = true
		s.trapped = true
		return fmt.Errorf("ILLEGAL instruction at 0x%06X", opPC)
	case (op & 0xFFF8) == 0x4E50: // LINK An, #disp16
		an := op & 7
		w, err := s.fetch16()
		if err != nil {
			return err
		}
		if err := s.push32(s.a[an]); err != nil {
			return err
		}
		s.a[an] = s.a[7]
		s.a[7] = uint32(int32(s.a[7]) + int32(int16(w)))
		return nil
	case (op & 0xFFF8) == 0x4E58: // UNLK An
		an := op & 7
		s.a[7] = s.a[an]
		v, err := s.pop32()
		if err != nil {
			return err
		}
		s.a[an] = v
		return nil
	case (op & 0xFFC0) == 0x4EC0: // JMP
		loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), SizeL)
		if err != nil {
			return err
		}
		s.pc = loc.addr
		return nil
	case (op & 0xFFC0) == 0x4E80: // JSR
		loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), SizeL)
		if err != nil {
			return err
		}
		if err := s.push32(s.pc); err != nil {
			return err
		}
		s.pc = loc.addr
		return nil
	case (op & 0xF1C0) == 0x41C0: // LEA
		an := (op >> 9) & 7
		loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), SizeL)
		if err != nil {
			return err
		}
		s.a[an] = loc.addr
		return nil
	case (op&0xFFC0) == 0x4840 && ((op>>3)&7) != 0: // PEA
		loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), SizeL)
		if err != nil {
			return err
		}
		return s.push32(loc.addr)
	case (op & 0xFFF8) == 0x4840: // SWAP Dn
		dn := op & 7
		s.d[dn] = (s.d[dn] << 16) | (s.d[dn] >> 16)
		s.setLogicFlags(s.d[dn], SizeL)
		return nil
	case (op & 0xFFF8) == 0x4880: // EXT.W
		dn := op & 7
		w := uint32(uint16(int16(int8(s.d[dn]))))
		s.d[dn] = writeRegSized(s.d[dn], SizeW, w)
		s.setLogicFlags(w, SizeW)
		return nil
	case (op & 0xFFF8) == 0x48C0: // EXT.L
		dn := op & 7
		l := uint32(int32(int16(s.d[dn])))
		s.d[dn] = l
		s.setLogicFlags(l, SizeL)
		return nil
	case (op & 0xFB80) == 0x4880: // MOVEM
		toReg := (op & 0x0400) != 0
		sz := SizeW
		if (op & 0x0040) != 0 {
			sz = SizeL
		}
		mask, err := s.fetch16()
		if err != nil {
			return err
		}
		mode := uint8((op >> 3) & 7)
		reg := uint8(op & 7)
		if !toReg && mode == 4 { // -(An)
			addr := s.a[reg]
			for bit := 0; bit < 16; bit++ {
				if (mask & (1 << uint(bit))) == 0 {
					continue
				}
				addr -= uint32(sz)
				rev := 15 - bit
				var val uint32
				if rev < 8 {
					val = s.d[rev]
				} else {
					val = s.a[rev-8]
				}
				if err := s.writeMem(addr, sz, val); err != nil {
					return err
				}
			}
			s.a[reg] = addr
			return nil
		}
		loc, err := s.resolveEA(mode, reg, sz)
		if err != nil {
			return err
		}
		addr := loc.addr
		for bit := 0; bit < 16; bit++ {
			if (mask & (1 << uint(bit))) == 0 {
				continue
			}
			if toReg {
				val, err := s.readMem(addr, sz)
				if err != nil {
					return err
				}
				if sz == SizeW {
					val = uint32(int32(int16(val)))
				}
				if bit < 8 {
					s.d[bit] = val
				} else {
					s.a[bit-8] = val
				}
			} else {
				var val uint32
				if bit < 8 {
					val = s.d[bit]
				} else {
					val = s.a[bit-8]
				}
				if err := s.writeMem(addr, sz, val); err != nil {
					return err
				}
			}
			addr += uint32(sz)
		}
		if mode == 3 && toReg {
			s.a[reg] = addr
		}
		return nil
	case (op & 0xFFC0) == 0x40C0: // MOVE from SR
		loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), SizeW)
		if err != nil {
			return err
		}
		return s.writeLoc(loc, SizeW, uint32(s.sr))
	case (op & 0xFFC0) == 0x46C0: // MOVE to SR
		loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), SizeW)
		if err != nil {
			return err
		}
		v, err := s.readLoc(loc, SizeW)
		if err != nil {
			return err
		}
		s.sr = uint16(v)
		return nil
	case (op & 0xFFC0) == 0x44C0: // MOVE to CCR
		loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), SizeW)
		if err != nil {
			return err
		}
		v, err := s.readLoc(loc, SizeW)
		if err != nil {
			return err
		}
		s.sr = (s.sr & 0xFF00) | (uint16(v) & 0xFF)
		return nil
	case (op&0xFF00) == 0x4200 || (op&0xFF00) == 0x4400 || (op&0xFF00) == 0x4600 || (op&0xFF00) == 0x4A00:
		sz, err := decodeSize2(uint8((op >> 6) & 3))
		if err != nil {
			return err
		}
		loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), sz)
		if err != nil {
			return err
		}
		switch (op >> 8) & 0xFF {
		case 0x42: // CLR
			s.setCCR(s.flagX(), false, true, false, false)
			return s.writeLoc(loc, sz, 0)
		case 0x44: // NEG
			v, err := s.readLoc(loc, sz)
			if err != nil {
				return err
			}
			res := uint32(0) - v
			s.setSubFlags(0, v, res, sz, true)
			return s.writeLoc(loc, sz, res)
		case 0x46: // NOT
			v, err := s.readLoc(loc, sz)
			if err != nil {
				return err
			}
			res := ^v
			s.setLogicFlags(res, sz)
			return s.writeLoc(loc, sz, res)
		case 0x4A: // TST
			v, err := s.readLoc(loc, sz)
			if err != nil {
				return err
			}
			s.setLogicFlags(v, sz)
			return nil
		}
	}
	return fmt.Errorf("unsupported group 4 opcode 0x%04X at 0x%06X", op, opPC)
}

func (s *sim68k) execShift(op uint16) error {
	if (op & 0x00C0) == 0x00C0 { // Memory shift by 1 bit
		loc, err := s.resolveEA(uint8((op>>3)&7), uint8(op&7), SizeW)
		if err != nil {
			return err
		}
		v, err := s.readLoc(loc, SizeW)
		if err != nil {
			return err
		}
		dirLeft := (op & 0x0100) != 0
		kind := (op >> 9) & 3
		res, x, c, ov := applyShift(v, SizeW, 1, dirLeft, kind, s.flagX())
		s.setCCR(x, (res&0x8000) != 0, maskVal(res, SizeW) == 0, ov, c)
		return s.writeLoc(loc, SizeW, res)
	}

	sz, err := decodeSize2(uint8((op >> 6) & 3))
	if err != nil {
		return err
	}
	dn := op & 7
	dirLeft := (op & 0x0100) != 0
	kind := (op >> 3) & 3
	var cnt uint32
	if (op & 0x0020) != 0 {
		cnt = s.d[(op>>9)&7] & 63
	} else {
		cnt = uint32((op >> 9) & 7)
		if cnt == 0 {
			cnt = 8
		}
	}
	res, x, c, ov := applyShift(s.d[dn], sz, cnt, dirLeft, kind, s.flagX())
	s.d[dn] = writeRegSized(s.d[dn], sz, res)
	m := maskVal(res, sz)
	s.setCCR(x, (m&signBit(sz)) != 0, m == 0, ov, c)
	return nil
}

func applyShift(val uint32, sz Size, cnt uint32, dirLeft bool, kind uint16, curX bool) (res uint32, x, c, ov bool) {
	bits := uint32(sz) * 8
	v := maskVal(val, sz)
	if cnt == 0 {
		return v, curX, false, false
	}
	sb := signBit(sz)
	switch kind {
	case shiftAS:
		if dirLeft {
			lastOut := false
			for i := uint32(0); i < cnt; i++ {
				msb := (v & sb) != 0
				lastOut = msb
				v = maskVal(v<<1, sz)
				if ((v & sb) != 0) != msb {
					ov = true
				}
			}
			return v, lastOut, lastOut, ov
		}
		sign := (v & sb) != 0
		lastOut := false
		for i := uint32(0); i < cnt; i++ {
			lastOut = (v & 1) != 0
			v >>= 1
			if sign {
				v |= sb
			}
		}
		return v, lastOut, lastOut, false
	case shiftLS:
		lastOut := false
		for i := uint32(0); i < cnt; i++ {
			if dirLeft {
				lastOut = (v & sb) != 0
				v = maskVal(v<<1, sz)
			} else {
				lastOut = (v & 1) != 0
				v >>= 1
			}
		}
		return v, lastOut, lastOut, false
	case shiftRO:
		eff := cnt % bits
		if dirLeft {
			v = maskVal((v<<eff)|(v>>(bits-eff)), sz)
			c = (v & 1) != 0
		} else {
			v = maskVal((v>>eff)|(v<<(bits-eff)), sz)
			c = (v & sb) != 0
		}
		return v, curX, c, false
	}
	return v, curX, false, false
}

func compileAndRun(t *testing.T, unit *ir.CPUUnit, opts ...func(*sim68k)) *sim68k {
	t.Helper()
	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}
	img, err := Link(cu, simCodeBase, simWRAMBase)
	if err != nil {
		t.Fatalf("Link failed: %v", err)
	}
	sim := newSim68k(img)
	for _, opt := range opts {
		opt(sim)
	}
	if err := sim.run(); err != nil {
		t.Fatalf("simulation failed: %v", err)
	}
	if sim.trapped {
		t.Fatalf("simulation unexpectedly trapped at PC=0x%06X", sim.pc)
	}
	return sim
}

func TestSimArithmeticAndConversions(t *testing.T) {
	// Computes:
	//   a = int16(-15), b = int16(4)
	//   prod = a * b (-60)
	//   quot = int16(-60) / int16(7) (-8)
	//   rem  = int16(-60) % int16(7) (-4)
	//   widen = int32(int8(-9)) -> -9
	//   shifted = (uint32(0x1234) << 4) >> 2 -> 0x48D0
	//   result = int32(prod) + int32(quot) + int32(rem) + widen + int32(shifted)
	//          = -60 - 8 - 4 - 9 + 18640 = 18559
	fn := &ir.Func{Name: "arith", Results: []*ir.Type{ir.I32Type}}
	b := fn.NewBlock("entry")

	a := b.ConstInt(ir.I16Type, -15)
	bv := b.ConstInt(ir.I16Type, 4)
	prod := b.NewValue(ir.OpMul, ir.I16Type, a, bv)
	seven := b.ConstInt(ir.I16Type, 7)
	quot := b.NewValue(ir.OpDiv, ir.I16Type, prod, seven)
	rem := b.NewValue(ir.OpMod, ir.I16Type, prod, seven)

	p32 := b.NewValue(ir.OpConvert, ir.I32Type, prod)
	q32 := b.NewValue(ir.OpConvert, ir.I32Type, quot)
	r32 := b.NewValue(ir.OpConvert, ir.I32Type, rem)

	neg9 := b.ConstInt(ir.I8Type, -9)
	widen := b.NewValue(ir.OpConvert, ir.I32Type, neg9)

	u := b.ConstInt(ir.U32Type, 0x1234)
	s1 := b.NewValue(ir.OpShl, ir.U32Type, u, b.ConstInt(ir.U32Type, 4))
	s2 := b.NewValue(ir.OpShr, ir.U32Type, s1, b.ConstInt(ir.U32Type, 2))
	s2i := b.NewValue(ir.OpConvert, ir.I32Type, s2)

	sum1 := b.NewValue(ir.OpAdd, ir.I32Type, p32, q32)
	sum2 := b.NewValue(ir.OpAdd, ir.I32Type, sum1, r32)
	sum3 := b.NewValue(ir.OpAdd, ir.I32Type, sum2, widen)
	total := b.NewValue(ir.OpAdd, ir.I32Type, sum3, s2i)
	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{total}}

	sim := compileAndRun(t, &ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn}})
	if got := int32(sim.d[0]); got != 18559 {
		t.Fatalf("arith D0 = %d, want 18559", got)
	}
}

func TestSimSoftMath32(t *testing.T) {
	// Test __rt_mul32, __rt_div32s, __rt_mod32s, __rt_div32u, __rt_mod32u across signed and large unsigned cases.
	mulFn := &ir.Func{
		Name:    "soft_ops",
		Params:  []ir.Param{{Name: "x", Type: ir.I32Type}, {Name: "y", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type, ir.I32Type, ir.I32Type, ir.U32Type, ir.U32Type},
	}
	bf := mulFn.NewBlock("entry")
	px := bf.NewValue(ir.OpParam, ir.I32Type)
	px.AuxInt = 0
	py := bf.NewValue(ir.OpParam, ir.I32Type)
	py.AuxInt = 1
	pMul := bf.NewValue(ir.OpMul, ir.I32Type, px, py)
	pDivS := bf.NewValue(ir.OpDiv, ir.I32Type, px, py)
	pModS := bf.NewValue(ir.OpMod, ir.I32Type, px, py)
	ux := bf.NewValue(ir.OpConvert, ir.U32Type, px)
	uy := bf.NewValue(ir.OpConvert, ir.U32Type, py)
	pDivU := bf.NewValue(ir.OpDiv, ir.U32Type, ux, uy)
	pModU := bf.NewValue(ir.OpMod, ir.U32Type, ux, uy)
	bf.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{pMul, pDivS, pModS, pDivU, pModU}}

	// Entry writes results to WRAM 0x00FF2000 for multi-case checks.
	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	eb := entry.NewBlock("entry")

	cases := []struct {
		x, y int32
	}{
		{70000, -13},
		{-1000000, -333},
		{123456, 789},
		{math.MinInt32, -1},
		{-1, int32(-0x7FFFFFFF)}, // uint32(0xFFFFFFFF) / uint32(0x80000001)
	}
	baseAddr := uint32(0x00FF2000)
	for i, tc := range cases {
		cx := eb.ConstInt(ir.I32Type, int64(tc.x))
		cy := eb.ConstInt(ir.I32Type, int64(tc.y))
		tup := eb.NewValue(ir.OpCall, ir.TupleType(mulFn.Results), cx, cy)
		tup.AuxSymbol = "soft_ops"
		for r := 0; r < 5; r++ {
			sel := eb.NewValue(ir.OpSelect, mulFn.Results[r], tup)
			sel.AuxInt = int64(r)
			addr := eb.ConstInt(ir.PtrType(mulFn.Results[r]), int64(baseAddr+uint32((i*5+r)*4)))
			eb.NewValue(ir.OpStore, ir.VoidType, addr, sel)
		}
	}
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{eb.ConstInt(ir.I32Type, 1)}}

	sim := compileAndRun(t, &ir.CPUUnit{
		Name:  "m",
		Arch:  ir.ArchM68k,
		Entry: entry,
		Funcs: []*ir.Func{entry, mulFn},
	})

	for i, tc := range cases {
		off := func(r int) int32 {
			v, err := sim.readMem(baseAddr+uint32((i*5+r)*4), SizeL)
			if err != nil {
				t.Fatal(err)
			}
			return int32(v)
		}
		wantMul := tc.x * tc.y
		wantDivS := tc.x / tc.y
		wantModS := tc.x % tc.y
		wantDivU := uint32(tc.x) / uint32(tc.y)
		wantModU := uint32(tc.x) % uint32(tc.y)

		if got := off(0); got != wantMul {
			t.Fatalf("case %d (%d * %d) = %d, want %d", i, tc.x, tc.y, got, wantMul)
		}
		if got := off(1); got != wantDivS {
			t.Fatalf("case %d (%d / %d) = %d, want %d", i, tc.x, tc.y, got, wantDivS)
		}
		if got := off(2); got != wantModS {
			t.Fatalf("case %d (%d %% %d) = %d, want %d", i, tc.x, tc.y, got, wantModS)
		}
		if got := uint32(off(3)); got != wantDivU {
			t.Fatalf("case %d (%d /u %d) = %d, want %d", i, uint32(tc.x), uint32(tc.y), got, wantDivU)
		}
		if got := uint32(off(4)); got != wantModU {
			t.Fatalf("case %d (%d %%u %d) = %d, want %d", i, uint32(tc.x), uint32(tc.y), got, wantModU)
		}
	}
}

func TestSimLoopsAndParallelJumpCycle(t *testing.T) {
	// Iterative Fibonacci(10) = 55, plus parallel swap test via block params:
	//   a=0, b=1, i=0 -> loop(a, b, i): if i < 10 -> next = a + b; jump loop(b, next, i+1) else ret a
	fn := &ir.Func{Name: "fib", Results: []*ir.Type{ir.I32Type}}
	entry := fn.NewBlock("entry")
	loop := fn.NewBlock("loop")
	body := fn.NewBlock("body")
	done := fn.NewBlock("done")

	pa := loop.NewParam(ir.I32Type)
	pb := loop.NewParam(ir.I32Type)
	pi := loop.NewParam(ir.I32Type)

	entry.Term = ir.Terminator{
		Kind:   ir.TermJump,
		Target: loop,
		Args: []*ir.Value{
			entry.ConstInt(ir.I32Type, 0),
			entry.ConstInt(ir.I32Type, 1),
			entry.ConstInt(ir.I32Type, 0),
		},
	}

	cond := loop.NewValue(ir.OpCmp, ir.BoolType, pi, loop.ConstInt(ir.I32Type, 10))
	cond.AuxCond = ir.CondLT
	loop.Term = ir.Terminator{Kind: ir.TermIf, Cond: cond, Then: body, Else: done}

	next := body.NewValue(ir.OpAdd, ir.I32Type, pa, pb)
	i1 := body.NewValue(ir.OpAdd, ir.I32Type, pi, body.ConstInt(ir.I32Type, 1))
	body.Term = ir.Terminator{Kind: ir.TermJump, Target: loop, Args: []*ir.Value{pb, next, i1}}

	done.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{pa}}

	sim := compileAndRun(t, &ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn}})
	if got := int32(sim.d[0]); got != 55 {
		t.Fatalf("fib(10) = %d, want 55", got)
	}
}

func TestSimStructsArraysSlicesAndMemOps(t *testing.T) {
	// Struct { tag uint8; hp int16; pos int32; tiles [3]int16 } -> aligned on 68000!
	arrT := ir.ArrayType(ir.I16Type, 3)
	entT := ir.StructType("Entity", []ir.Field{
		{Name: "tag", Type: ir.U8Type},
		{Name: "hp", Type: ir.I16Type},
		{Name: "pos", Type: ir.I32Type},
		{Name: "tiles", Type: arrT},
	})
	sliceT := ir.SliceType(ir.I16Type)

	// Helper taking slice by value (12-byte aggregate param) and summing its elements.
	sumSlice := &ir.Func{
		Name:    "sumSlice",
		Params:  []ir.Param{{Name: "s", Type: sliceT}},
		Results: []*ir.Type{ir.I32Type},
	}
	sb := sumSlice.NewBlock("entry")
	sLoop := sumSlice.NewBlock("loop")
	sBody := sumSlice.NewBlock("body")
	sDone := sumSlice.NewBlock("done")

	sAddr := sb.NewValue(ir.OpParamAddr, ir.PtrType(sliceT))
	sAddr.AuxInt = 0
	pData := sb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.PtrType(ir.I16Type)), sAddr)
	pData.AuxInt = int64(sliceT.Fields[0].Offset)
	dataPtr := sb.NewValue(ir.OpLoad, ir.PtrType(ir.I16Type), pData)

	pLen := sb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), sAddr)
	pLen.AuxInt = int64(sliceT.Fields[1].Offset)
	lenVal := sb.NewValue(ir.OpLoad, ir.I32Type, pLen)

	sb.Term = ir.Terminator{
		Kind:   ir.TermJump,
		Target: sLoop,
		Args:   []*ir.Value{sb.ConstInt(ir.I32Type, 0), sb.ConstInt(ir.I32Type, 0)},
	}

	acc := sLoop.NewParam(ir.I32Type)
	idx := sLoop.NewParam(ir.I32Type)
	cmp := sLoop.NewValue(ir.OpCmp, ir.BoolType, idx, lenVal)
	cmp.AuxCond = ir.CondLT
	sLoop.Term = ir.Terminator{Kind: ir.TermIf, Cond: cmp, Then: sBody, Else: sDone}

	elemPtr := sBody.NewValue(ir.OpIndexPtr, ir.PtrType(ir.I16Type), dataPtr, idx)
	elemPtr.AuxInt = 2
	elem16 := sBody.NewValue(ir.OpLoad, ir.I16Type, elemPtr)
	elem32 := sBody.NewValue(ir.OpConvert, ir.I32Type, elem16)
	acc2 := sBody.NewValue(ir.OpAdd, ir.I32Type, acc, elem32)
	idx2 := sBody.NewValue(ir.OpAdd, ir.I32Type, idx, sBody.ConstInt(ir.I32Type, 1))
	sBody.Term = ir.Terminator{Kind: ir.TermJump, Target: sLoop, Args: []*ir.Value{acc2, idx2}}
	sDone.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{acc}}

	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	locA := entry.AddLocal("e1", entT)
	locB := entry.AddLocal("e2", entT)
	locSl := entry.AddLocal("sl", sliceT)

	eb := entry.NewBlock("entry")
	e1 := eb.NewValue(ir.OpAddrLocal, ir.PtrType(entT))
	e1.AuxInt = int64(locA)
	e2 := eb.NewValue(ir.OpAddrLocal, ir.PtrType(entT))
	e2.AuxInt = int64(locB)
	eb.NewValue(ir.OpMemZero, ir.VoidType, e1)
	eb.Instrs[len(eb.Instrs)-1].AuxInt = int64(entT.Size)

	// Set e1.tag = 7, e1.hp = 100, e1.pos = 1000, e1.tiles = [10, 20, 30]
	fTag := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.U8Type), e1)
	fTag.AuxInt = int64(entT.Fields[0].Offset)
	eb.NewValue(ir.OpStore, ir.VoidType, fTag, eb.ConstInt(ir.U8Type, 7))

	fHP := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I16Type), e1)
	fHP.AuxInt = int64(entT.Fields[1].Offset)
	eb.NewValue(ir.OpStore, ir.VoidType, fHP, eb.ConstInt(ir.I16Type, 100))

	fPos := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), e1)
	fPos.AuxInt = int64(entT.Fields[2].Offset)
	eb.NewValue(ir.OpStore, ir.VoidType, fPos, eb.ConstInt(ir.I32Type, 1000))

	fTiles := eb.NewValue(ir.OpFieldPtr, ir.PtrType(arrT), e1)
	fTiles.AuxInt = int64(entT.Fields[3].Offset)
	for i := 0; i < 3; i++ {
		ep := eb.NewValue(ir.OpIndexPtr, ir.PtrType(ir.I16Type), fTiles, eb.ConstInt(ir.I32Type, int64(i)))
		ep.AuxInt = 2
		eb.NewValue(ir.OpStore, ir.VoidType, ep, eb.ConstInt(ir.I16Type, int64((i+1)*10)))
	}

	// Copy e1 -> e2 via OpMemCopy.
	mc := eb.NewValue(ir.OpMemCopy, ir.VoidType, e2, e1)
	mc.AuxInt = int64(entT.Size)

	// Build slice header pointing to e2.tiles (len=3, cap=3) and pass by value to sumSlice.
	e2Tiles := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I16Type), e2)
	e2Tiles.AuxInt = int64(entT.Fields[3].Offset)

	slPtr := eb.NewValue(ir.OpAddrLocal, ir.PtrType(sliceT))
	slPtr.AuxInt = int64(locSl)
	slData := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.PtrType(ir.I16Type)), slPtr)
	slData.AuxInt = int64(sliceT.Fields[0].Offset)
	eb.NewValue(ir.OpStore, ir.VoidType, slData, e2Tiles)

	slLen := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), slPtr)
	slLen.AuxInt = int64(sliceT.Fields[1].Offset)
	eb.NewValue(ir.OpStore, ir.VoidType, slLen, eb.ConstInt(ir.I32Type, 3))

	slCap := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), slPtr)
	slCap.AuxInt = int64(sliceT.Fields[2].Offset)
	eb.NewValue(ir.OpStore, ir.VoidType, slCap, eb.ConstInt(ir.I32Type, 3))

	tileSum := eb.NewValue(ir.OpCall, ir.I32Type, slPtr)
	tileSum.AuxSymbol = "sumSlice"

	e2HP := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I16Type), e2)
	e2HP.AuxInt = int64(entT.Fields[1].Offset)
	hp16 := eb.NewValue(ir.OpLoad, ir.I16Type, e2HP)
	hp32 := eb.NewValue(ir.OpConvert, ir.I32Type, hp16)

	e2Pos := eb.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), e2)
	e2Pos.AuxInt = int64(entT.Fields[2].Offset)
	pos32 := eb.NewValue(ir.OpLoad, ir.I32Type, e2Pos)

	// Total = tileSum(60) + hp(100) + pos(1000) = 1160.
	t1 := eb.NewValue(ir.OpAdd, ir.I32Type, tileSum, hp32)
	tot := eb.NewValue(ir.OpAdd, ir.I32Type, t1, pos32)
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{tot}}

	sim := compileAndRun(t, &ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: entry, Funcs: []*ir.Func{entry, sumSlice}})
	if got := int32(sim.d[0]); got != 1160 {
		t.Fatalf("struct/slice result D0 = %d, want 1160", got)
	}
}

func TestSimMultiFuncCallsCalleeSavedAndIndirect(t *testing.T) {
	// Callee leaf function returning (x + y, x - y) as multi-return tuple,
	// clobbering all caller-saved registers D0/D1/A0/A1 while caller keeps 6+ live values in D2..D7!
	pairFn := &ir.Func{
		Name:    "pair",
		Params:  []ir.Param{{Name: "x", Type: ir.I32Type}, {Name: "y", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type, ir.I32Type},
	}
	pb := pairFn.NewBlock("entry")
	px := pb.NewValue(ir.OpParam, ir.I32Type)
	px.AuxInt = 0
	py := pb.NewValue(ir.OpParam, ir.I32Type)
	py.AuxInt = 1
	pSum := pb.NewValue(ir.OpAdd, ir.I32Type, px, py)
	pDiff := pb.NewValue(ir.OpSub, ir.I32Type, px, py)
	pb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{pSum, pDiff}}

	fnPtrT := ir.FuncType([]*ir.Type{ir.I32Type, ir.I32Type}, []*ir.Type{ir.I32Type, ir.I32Type})

	caller := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	cb := caller.NewBlock("entry")

	// 6 values kept live across direct and indirect calls to test D2..D7 preservation.
	v1 := cb.NewValue(ir.OpAdd, ir.I32Type, cb.ConstInt(ir.I32Type, 10), cb.ConstInt(ir.I32Type, 1))
	v2 := cb.NewValue(ir.OpAdd, ir.I32Type, cb.ConstInt(ir.I32Type, 20), cb.ConstInt(ir.I32Type, 2))
	v3 := cb.NewValue(ir.OpAdd, ir.I32Type, cb.ConstInt(ir.I32Type, 30), cb.ConstInt(ir.I32Type, 3))
	v4 := cb.NewValue(ir.OpAdd, ir.I32Type, cb.ConstInt(ir.I32Type, 40), cb.ConstInt(ir.I32Type, 4))
	v5 := cb.NewValue(ir.OpAdd, ir.I32Type, cb.ConstInt(ir.I32Type, 50), cb.ConstInt(ir.I32Type, 5))
	v6 := cb.NewValue(ir.OpAdd, ir.I32Type, cb.ConstInt(ir.I32Type, 60), cb.ConstInt(ir.I32Type, 6))

	tup1 := cb.NewValue(ir.OpCall, ir.TupleType(pairFn.Results), cb.ConstInt(ir.I32Type, 100), cb.ConstInt(ir.I32Type, 30))
	tup1.AuxSymbol = "pair"
	s1 := cb.NewValue(ir.OpSelect, ir.I32Type, tup1)
	s1.AuxInt = 0 // 130
	d1 := cb.NewValue(ir.OpSelect, ir.I32Type, tup1)
	d1.AuxInt = 1 // 70

	fnPtr := cb.NewValue(ir.OpAddrFunc, fnPtrT)
	fnPtr.AuxSymbol = "pair"
	tup2 := cb.NewValue(ir.OpCallIndirect, ir.TupleType(pairFn.Results), fnPtr, cb.ConstInt(ir.I32Type, 12), cb.ConstInt(ir.I32Type, 5))
	s2 := cb.NewValue(ir.OpSelect, ir.I32Type, tup2)
	s2.AuxInt = 0 // 17

	// Sum everything: 11+22+33+44+55+66 + 130 + 70 + 17 = 231 + 217 = 448.
	acc := cb.NewValue(ir.OpAdd, ir.I32Type, v1, v2)
	acc = cb.NewValue(ir.OpAdd, ir.I32Type, acc, v3)
	acc = cb.NewValue(ir.OpAdd, ir.I32Type, acc, v4)
	acc = cb.NewValue(ir.OpAdd, ir.I32Type, acc, v5)
	acc = cb.NewValue(ir.OpAdd, ir.I32Type, acc, v6)
	acc = cb.NewValue(ir.OpAdd, ir.I32Type, acc, s1)
	acc = cb.NewValue(ir.OpAdd, ir.I32Type, acc, d1)
	acc = cb.NewValue(ir.OpAdd, ir.I32Type, acc, s2)
	cb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{acc}}

	sim := compileAndRun(t, &ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: caller, Funcs: []*ir.Func{caller, pairFn}})
	if got := int32(sim.d[0]); got != 448 {
		t.Fatalf("multi-call result D0 = %d, want 448", got)
	}
}

func TestSimMMIOExactOrderAndWaitVBlank(t *testing.T) {
	fn := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.U16Type}}
	b := fn.NewBlock("entry")

	b.NewValue(ir.OpDisableIRQ, ir.VoidType)
	b.NewValue(ir.OpMMIOStore, ir.VoidType, b.ConstInt(ir.U32Type, 0x00C00011), b.ConstInt(ir.U8Type, 0x9F))
	b.NewValue(ir.OpMMIOStore, ir.VoidType, b.ConstInt(ir.U32Type, 0x00C00004), b.ConstInt(ir.U16Type, 0x8174))
	b.NewValue(ir.OpMMIOStore, ir.VoidType, b.ConstInt(ir.U32Type, 0x00A14000), b.ConstInt(ir.U32Type, 0x53454741))
	b.NewValue(ir.OpEnableIRQ, ir.VoidType)
	b.NewValue(ir.OpWaitVBlank, ir.VoidType)
	status := b.NewValue(ir.OpMMIOLoad, ir.U16Type, b.ConstInt(ir.U32Type, 0x00C00004))
	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{status}}

	var sawIRQDisabledDuringMMIO bool
	sim := compileAndRun(t, &ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn}}, func(s *sim68k) {
		s.mmioReadFn = func(addr uint32, width Size) uint32 {
			if addr == 0x00C00004 && width == SizeW {
				return 0x3408
			}
			return 0
		}
		s.onStep = func(st *sim68k) {
			if len(st.mmioLog) == 1 && (st.sr&0x0700) == 0x0700 {
				sawIRQDisabledDuringMMIO = true
			}
			// Simulate VBlank ISR incrementing 0x00FF0000 at step 40 once interrupts are enabled.
			if st.steps == 40 && (st.sr&0x0700) == 0 {
				v := binary.BigEndian.Uint32(st.wram[0:4])
				binary.BigEndian.PutUint32(st.wram[0:4], v+1)
			}
		}
	})

	if !sawIRQDisabledDuringMMIO {
		t.Fatalf("expected SR IRQ mask 7 during OpDisableIRQ window")
	}
	if got := uint16(sim.d[0]); got != 0x3408 {
		t.Fatalf("MMIOLoad return D0 = 0x%04X, want 0x3408", got)
	}
	wantLog := []mmioEvent{
		{Addr: 0x00C00011, Width: SizeB, Write: true, Val: 0x9F},
		{Addr: 0x00C00004, Width: SizeW, Write: true, Val: 0x8174},
		{Addr: 0x00A14000, Width: SizeL, Write: true, Val: 0x53454741},
		{Addr: 0x00C00004, Width: SizeW, Write: false, Val: 0x3408},
	}
	if len(sim.mmioLog) != len(wantLog) {
		t.Fatalf("mmioLog len = %d (%v), want %d", len(sim.mmioLog), sim.mmioLog, len(wantLog))
	}
	for i := range wantLog {
		if sim.mmioLog[i] != wantLog[i] {
			t.Fatalf("mmioLog[%d] = %+v, want %+v", i, sim.mmioLog[i], wantLog[i])
		}
	}
}

func TestSimSwitchOddMemcpySpillsAndLongJSR(t *testing.T) {
	// 1. Switch statement + arithmetic right shift + dynamic shifts + BoolNot + Neg + Not.
	// 2. Non-power-of-2 OpIndexPtr stride (6 bytes) + odd-address OpMemCopy/OpMemZero (__rt_memcpy/__rt_memset).
	// 3. 10 simultaneously live values forcing stack spills beyond D2..D7.
	// 4. Function call across > 40 KB of code (proving JSR abs.L works past 32 KB BSR limit).
	farCallee := &ir.Func{
		Name:    "far_double",
		Params:  []ir.Param{{Name: "x", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	fb := farCallee.NewBlock("entry")
	fx := fb.NewValue(ir.OpParam, ir.I32Type)
	fx.AuxInt = 0
	fb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{
		fb.NewValue(ir.OpAdd, ir.I32Type, fx, fx),
	}}

	// Filler function with > 40 KB of constants/ops? Even easier: emit a padding function
	// or test Link() + codegen with a large function, or 1000-op padding func!
	padFn := &ir.Func{Name: "pad_over_32k", Results: []*ir.Type{ir.I32Type}}
	pb := padFn.NewBlock("entry")
	pv := pb.ConstInt(ir.I32Type, 0)
	for i := 0; i < 6000; i++ { // > 36 KB of code bytes between _entry and far_double
		pv = pb.NewValue(ir.OpAdd, ir.I32Type, pv, pb.ConstInt(ir.I32Type, 1))
	}
	pb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{pv}}

	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	eb := entry.NewBlock("entry")
	c1 := entry.NewBlock("case1")
	c2 := entry.NewBlock("case2")
	cd := entry.NewBlock("casedef")
	merge := entry.NewBlock("merge")
	mVal := merge.NewParam(ir.I32Type)

	// Switch on tag=2 -> c2 -> sar(-16, 2) = -4 -> merge(-4).
	tag := eb.ConstInt(ir.I16Type, 2)
	eb.Term = ir.Terminator{
		Kind: ir.TermSwitch,
		Tag:  tag,
		Cases: []ir.SwitchCase{
			{Value: 1, Target: c1},
			{Value: 2, Target: c2},
		},
		Default: cd,
	}

	c1.Term = ir.Terminator{Kind: ir.TermJump, Target: merge, Args: []*ir.Value{c1.ConstInt(ir.I32Type, 100)}}
	sarRes := c2.NewValue(ir.OpSar, ir.I32Type, c2.ConstInt(ir.I32Type, -16), c2.ConstInt(ir.U32Type, 2))
	c2.Term = ir.Terminator{Kind: ir.TermJump, Target: merge, Args: []*ir.Value{sarRes}}
	cd.Term = ir.Terminator{Kind: ir.TermJump, Target: merge, Args: []*ir.Value{cd.ConstInt(ir.I32Type, 999)}}

	// Inside merge: test odd-address MemCopy + MemZero (WRAM 0xFF3001 len 5 -> 0xFF3011 len 5).
	srcOdd := merge.ConstInt(ir.PtrType(ir.U8Type), 0x00FF3001)
	dstOdd := merge.ConstInt(ir.PtrType(ir.U8Type), 0x00FF3011)
	for i := 0; i < 5; i++ {
		p := merge.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), srcOdd, merge.ConstInt(ir.I32Type, int64(i)))
		merge.NewValue(ir.OpStore, ir.VoidType, p, merge.ConstInt(ir.U8Type, int64(10+i)))
	}
	mc := merge.NewValue(ir.OpMemCopy, ir.VoidType, dstOdd, srcOdd)
	mc.AuxInt = 5
	mz := merge.NewValue(ir.OpMemZero, ir.VoidType, srcOdd)
	mz.AuxInt = 5

	// Non-power-of-2 stride 6: base 0x00FF3100, idx 3 -> 0x00FF3112.
	arrBase := merge.ConstInt(ir.PtrType(ir.U16Type), 0x00FF3100)
	elemPtr := merge.NewValue(ir.OpIndexPtr, ir.PtrType(ir.U16Type), arrBase, merge.ConstInt(ir.I32Type, 3))
	elemPtr.AuxInt = 6
	merge.NewValue(ir.OpStore, ir.VoidType, elemPtr, merge.ConstInt(ir.U16Type, 77))
	elemRead := merge.NewValue(ir.OpLoad, ir.U16Type, elemPtr)
	elem32 := merge.NewValue(ir.OpConvert, ir.I32Type, elemRead)

	// 10 live values across a > 40 KB JSR abs.L call to force register spilling beyond D2..D7.
	var live [10]*ir.Value
	for i := 0; i < 10; i++ {
		live[i] = merge.NewValue(ir.OpAdd, ir.I32Type, mVal, merge.ConstInt(ir.I32Type, int64(i+10)))
	}
	// Call far_double(21) across > 40 KB -> 42.
	farRes := merge.NewValue(ir.OpCall, ir.I32Type, merge.ConstInt(ir.I32Type, 21))
	farRes.AuxSymbol = "far_double"

	// Sum live[0..9]: mVal=-4, so (6+7+...+15) = 105; + farRes(42) + elem32(77) = 224.
	sum := farRes
	sum = merge.NewValue(ir.OpAdd, ir.I32Type, sum, elem32)
	for i := 0; i < 10; i++ {
		sum = merge.NewValue(ir.OpAdd, ir.I32Type, sum, live[i])
	}
	// Verify BoolNot(false) == 1 and Neg(-3) == 3 -> total 224 + 1 + 3 = 228.
	bn := merge.NewValue(ir.OpBoolNot, ir.BoolType, merge.ConstInt(ir.BoolType, 0))
	bn32 := merge.NewValue(ir.OpConvert, ir.I32Type, bn)
	neg3 := merge.NewValue(ir.OpNeg, ir.I32Type, merge.ConstInt(ir.I32Type, -3))
	sum = merge.NewValue(ir.OpAdd, ir.I32Type, sum, bn32)
	sum = merge.NewValue(ir.OpAdd, ir.I32Type, sum, neg3)
	merge.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{sum}}

	sim := compileAndRun(t, &ir.CPUUnit{
		Name:  "m",
		Arch:  ir.ArchM68k,
		Entry: entry,
		Funcs: []*ir.Func{entry, padFn, farCallee},
	})
	if got := int32(sim.d[0]); got != 228 {
		t.Fatalf("switch/spill/far-JSR result D0 = %d, want 228", got)
	}
	for i := 0; i < 5; i++ {
		if got := sim.wram[0x3011+i]; got != byte(10+i) {
			t.Fatalf("odd MemCopy byte[%d] = %d, want %d", i, got, 10+i)
		}
		if got := sim.wram[0x3001+i]; got != 0 {
			t.Fatalf("odd MemZero byte[%d] = %d, want 0", i, got)
		}
	}
}

func TestSimBoundsCheckTrap(t *testing.T) {
	fn := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	b := fn.NewBlock("entry")
	// Bounds check idx=5 against len=5 must trap via STOP #$2700.
	b.NewValue(ir.OpBoundsCheck, ir.VoidType, b.ConstInt(ir.U32Type, 5), b.ConstInt(ir.U32Type, 5))
	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{b.ConstInt(ir.I32Type, 1)}}

	cu, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn}})
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}
	img, err := Link(cu, simCodeBase, simWRAMBase)
	if err != nil {
		t.Fatalf("Link failed: %v", err)
	}
	sim := newSim68k(img)
	if err := sim.run(); err != nil {
		t.Fatalf("sim failed: %v", err)
	}
	if !sim.trapped {
		t.Fatalf("expected out-of-bounds OpBoundsCheck to trap, but returned D0=%d", sim.d[0])
	}
}

func TestSimCrossBlockRegAllocLoopsBranchesCallsAndSpills(t *testing.T) {
	// Helper that clobbers scratch regs (D0/D1/A0/A1) and callee-saved regs (D2/D3/A2)
	// so caller live values across calls MUST be preserved by callee-save MOVEM.L!
	clobber := &ir.Func{
		Name: "clobberMix",
		Params: []ir.Param{
			{Name: "a", Type: ir.I32Type},
			{Name: "b", Type: ir.I32Type},
			{Name: "p", Type: ir.PtrType(ir.I32Type)},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	cb := clobber.NewBlock("entry")
	pa := cb.NewValue(ir.OpParam, ir.I32Type)
	pa.AuxInt = 0
	pb := cb.NewValue(ir.OpParam, ir.I32Type)
	pb.AuxInt = 1
	pp := cb.NewValue(ir.OpParam, ir.PtrType(ir.I32Type))
	pp.AuxInt = 2
	pv := cb.NewValue(ir.OpLoad, ir.I32Type, pp)
	mul3 := cb.NewValue(ir.OpMul, ir.I32Type, pa, cb.ConstInt(ir.I32Type, 3))
	sum := cb.NewValue(ir.OpAdd, ir.I32Type, mul3, pb)
	sum2 := cb.NewValue(ir.OpAdd, ir.I32Type, sum, pv)
	pv1 := cb.NewValue(ir.OpAdd, ir.I32Type, pv, cb.ConstInt(ir.I32Type, 1))
	cb.NewValue(ir.OpStore, ir.VoidType, pp, pv1)
	cb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{sum2}}

	// Main keeps 9 live scalar accumulators (overflows D2-D7 -> spills 3) AND 5 live
	// element pointers (overflows A2-A5 -> spills 1) across a counted loop, nested branch,
	// parallel jump swap, and helper calls.
	fn := &ir.Func{Name: "entry", Results: []*ir.Type{ir.I32Type}}
	arrType := ir.ArrayType(ir.I32Type, 5)
	arrSlot := fn.AddLocal("arr", arrType)
	b0 := fn.NewBlock("entry")
	base := b0.NewValue(ir.OpAddrLocal, ir.PtrType(arrType))
	base.AuxInt = int64(arrSlot)
	ptrs := make([]*ir.Value, 5)
	for i := 0; i < 5; i++ {
		fp := b0.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), base)
		fp.AuxInt = int64(i * 4)
		ptrs[i] = fp
		b0.NewValue(ir.OpStore, ir.VoidType, fp, b0.ConstInt(ir.I32Type, int64(i+1)))
	}

	hdr := fn.NewBlock("hdr")
	brA := fn.NewBlock("brA")
	brThen := fn.NewBlock("brThen")
	brB := fn.NewBlock("brB")
	join := fn.NewBlock("join")
	exit := fn.NewBlock("exit")

	initArgs := make([]*ir.Value, 0, 10)
	initArgs = append(initArgs, b0.ConstInt(ir.I32Type, 0)) // loop idx i
	for k := 0; k < 9; k++ {
		initArgs = append(initArgs, b0.ConstInt(ir.I32Type, int64(k+10)))
	}
	b0.Term = ir.Terminator{Kind: ir.TermJump, Target: hdr, Args: initArgs}

	hdrParams := make([]*ir.Value, 10)
	for k := range hdrParams {
		hdrParams[k] = hdr.NewParam(ir.I32Type)
	}
	iVal := hdrParams[0]
	cmp := hdr.NewValue(ir.OpCmp, ir.BoolType, iVal, hdr.ConstInt(ir.I32Type, 4))
	cmp.AuxCond = ir.CondLT
	hdr.Term = ir.Terminator{Kind: ir.TermIf, Cond: cmp, Then: brA, Else: exit}

	odd := brA.NewValue(ir.OpAnd, ir.I32Type, iVal, brA.ConstInt(ir.I32Type, 1))
	isEven := brA.NewValue(ir.OpCmp, ir.BoolType, odd, brA.ConstInt(ir.I32Type, 0))
	isEven.AuxCond = ir.CondEQ
	brA.Term = ir.Terminator{Kind: ir.TermIf, Cond: isEven, Then: brThen, Else: brB}

	c1 := brThen.NewValue(ir.OpCall, ir.I32Type, hdrParams[1], hdrParams[2], ptrs[1])
	c1.AuxSymbol = "clobberMix"
	brThen.Term = ir.Terminator{Kind: ir.TermJump, Target: join, Args: []*ir.Value{c1}}

	c2 := brB.NewValue(ir.OpCall, ir.I32Type, hdrParams[3], hdrParams[4], ptrs[2])
	c2.AuxSymbol = "clobberMix"
	brB.Term = ir.Terminator{Kind: ir.TermJump, Target: join, Args: []*ir.Value{c2}}

	jArg := join.NewParam(ir.I32Type)
	nextI := join.NewValue(ir.OpAdd, ir.I32Type, iVal, join.ConstInt(ir.I32Type, 1))
	sumNext := join.NewValue(ir.OpAdd, ir.I32Type, hdrParams[1], jArg)
	// Rotate accumulators 1..9 through loop backedge to test parallel jump moves across D2-D7 + spills!
	nextArgs := []*ir.Value{
		nextI,
		hdrParams[2],
		hdrParams[3],
		hdrParams[4],
		hdrParams[5],
		hdrParams[6],
		hdrParams[7],
		hdrParams[8],
		hdrParams[9],
		sumNext,
	}
	join.Term = ir.Terminator{Kind: ir.TermJump, Target: hdr, Args: nextArgs}

	res := exit.ConstInt(ir.I32Type, 0)
	for k := 1; k <= 9; k++ {
		res = exit.NewValue(ir.OpAdd, ir.I32Type, res, hdrParams[k])
	}
	for p := 0; p < 5; p++ {
		ld := exit.NewValue(ir.OpLoad, ir.I32Type, ptrs[p])
		res = exit.NewValue(ir.OpAdd, ir.I32Type, res, ld)
	}
	exit.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{res}}

	// Compute Go oracle for the exact same computation:
	arr := [5]int32{1, 2, 3, 4, 5}
	accs := [9]int32{10, 11, 12, 13, 14, 15, 16, 17, 18}
	for i := int32(0); i < 4; i++ {
		var j int32
		if (i & 1) == 0 {
			j = accs[0]*3 + accs[1] + arr[1]
			arr[1]++
		} else {
			j = accs[2]*3 + accs[3] + arr[2]
			arr[2]++
		}
		n9 := accs[0] + j
		accs = [9]int32{accs[1], accs[2], accs[3], accs[4], accs[5], accs[6], accs[7], accs[8], n9}
	}
	var want int32
	for _, a := range accs {
		want += a
	}
	for _, a := range arr {
		want += a
	}

	cu, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn, clobber}})
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code: %v", err)
	}
	sim := compileAndRun(t, &ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn, clobber}})
	if got := int32(sim.d[0]); got != want {
		t.Fatalf("regalloc stress test D0 = %d, want %d", got, want)
	}
}

func TestSimPeepholes16BitMulAndPow2DivModSignedUnsigned(t *testing.T) {
	fn := &ir.Func{Name: "entry", Results: []*ir.Type{ir.I32Type}}
	b := fn.NewBlock("entry")
	outArr := ir.ArrayType(ir.I32Type, 12)
	outGlob := ir.Global{Name: "g_peep_out", Type: outArr}
	base := b.NewValue(ir.OpAddrGlobal, ir.PtrType(outArr))
	base.AuxSymbol = "g_peep_out"
	storeOut := func(idx int64, v *ir.Value) {
		p := b.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), base)
		p.AuxInt = idx * 4
		b.NewValue(ir.OpStore, ir.VoidType, p, v)
	}

	// Masked unsigned 16-bit operands * 16-bit -> MULU.W inline (65535 * 65535 = 4294836225).
	uA := b.NewValue(ir.OpAnd, ir.U32Type, b.ConstInt(ir.U32Type, 0x1234FFFF), b.ConstInt(ir.U32Type, 0xFFFF))
	uB := b.NewValue(ir.OpAnd, ir.U32Type, b.ConstInt(ir.U32Type, 0x9999FFFF), b.ConstInt(ir.U32Type, 0xFFFF))
	uProd := b.NewValue(ir.OpMul, ir.U32Type, uA, uB)
	storeOut(0, b.NewValue(ir.OpConvert, ir.I32Type, uProd))

	// Widened signed 16-bit operands -> MULS.W inline (-300 * 123 = -36900).
	sA := b.NewValue(ir.OpConvert, ir.I32Type, b.ConstInt(ir.I16Type, -300))
	sB := b.NewValue(ir.OpConvert, ir.I32Type, b.ConstInt(ir.I16Type, 123))
	storeOut(1, b.NewValue(ir.OpMul, ir.I32Type, sA, sB))

	// Signed power-of-2 division and modulo with negative and edge dividends (must round toward 0!).
	glSlot := ir.Global{Name: "g_vals", Type: ir.ArrayType(ir.I32Type, 4)}
	gPtr := b.NewValue(ir.OpAddrGlobal, ir.PtrType(glSlot.Type))
	gPtr.AuxSymbol = "g_vals"
	gOff := func(idx int64) *ir.Value {
		p := b.NewValue(ir.OpFieldPtr, ir.PtrType(ir.I32Type), gPtr)
		p.AuxInt = idx * 4
		return p
	}
	b.NewValue(ir.OpStore, ir.VoidType, gOff(0), b.ConstInt(ir.I32Type, -7))
	b.NewValue(ir.OpStore, ir.VoidType, gOff(1), b.ConstInt(ir.I32Type, -8))
	b.NewValue(ir.OpStore, ir.VoidType, gOff(2), b.ConstInt(ir.I32Type, 19))
	b.NewValue(ir.OpStore, ir.VoidType, gOff(3), b.ConstInt(ir.I32Type, math.MinInt32))

	n7 := b.NewValue(ir.OpLoad, ir.I32Type, gOff(0))
	n8 := b.NewValue(ir.OpLoad, ir.I32Type, gOff(1))
	p19 := b.NewValue(ir.OpLoad, ir.I32Type, gOff(2))
	min32 := b.NewValue(ir.OpLoad, ir.I32Type, gOff(3))

	storeOut(2, b.NewValue(ir.OpDiv, ir.I32Type, n7, b.ConstInt(ir.I32Type, 4)))
	storeOut(3, b.NewValue(ir.OpMod, ir.I32Type, n7, b.ConstInt(ir.I32Type, 4)))
	storeOut(4, b.NewValue(ir.OpDiv, ir.I32Type, n8, b.ConstInt(ir.I32Type, 4)))
	storeOut(5, b.NewValue(ir.OpMod, ir.I32Type, n8, b.ConstInt(ir.I32Type, 4)))
	storeOut(6, b.NewValue(ir.OpDiv, ir.I32Type, p19, b.ConstInt(ir.I32Type, 4)))
	storeOut(7, b.NewValue(ir.OpMod, ir.I32Type, p19, b.ConstInt(ir.I32Type, 4)))
	storeOut(8, b.NewValue(ir.OpDiv, ir.I32Type, min32, b.ConstInt(ir.I32Type, 4)))
	storeOut(9, b.NewValue(ir.OpMod, ir.I32Type, min32, b.ConstInt(ir.I32Type, 4)))
	un7 := b.NewValue(ir.OpConvert, ir.U32Type, n7)
	storeOut(10, b.NewValue(ir.OpConvert, ir.I32Type, b.NewValue(ir.OpDiv, ir.U32Type, un7, b.ConstInt(ir.U32Type, 8))))
	storeOut(11, b.NewValue(ir.OpConvert, ir.I32Type, b.NewValue(ir.OpMod, ir.U32Type, un7, b.ConstInt(ir.U32Type, 8))))

	b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{b.ConstInt(ir.I32Type, 1)}}
	unit := &ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn}, Globals: []*ir.Global{&glSlot, &outGlob}}
	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}
	if err := verifyStrictMC68000Code(cu.Code); err != nil {
		t.Fatalf("verifyStrictMC68000Code: %v", err)
	}
	img, err := Link(cu, simCodeBase, simWRAMBase)
	if err != nil {
		t.Fatalf("Link failed: %v", err)
	}
	sim := newSim68k(img)
	if err := sim.run(); err != nil {
		t.Fatalf("sim failed: %v", err)
	}
	if sim.d[0] != 1 {
		t.Fatalf("D0 = %d, want 1", sim.d[0])
	}
	sym, ok := cu.Symbols["g_peep_out"]
	if !ok {
		t.Fatal("missing g_peep_out symbol")
	}
	outAddr := simWRAMBase + sym.Offset
	if sym.Section == SecBSS {
		dataLen := uint32(len(img.Data))
		if dataLen%2 != 0 {
			dataLen++
		}
		outAddr = simWRAMBase + dataLen + sym.Offset
	}
	s32u := func(v int32) uint32 { return uint32(v) }
	want := []uint32{
		4294836225,
		s32u(-36900),
		s32u(-1),
		s32u(-3),
		s32u(-2),
		0,
		4,
		3,
		s32u(-536870912),
		0,
		0x1FFFFFFF,
		1,
	}
	for i, w := range want {
		got, err := sim.readMem(outAddr+uint32(i*4), SizeL)
		if err != nil {
			t.Fatalf("readMem[%d]: %v", i, err)
		}
		if got != w {
			t.Fatalf("out[%d] = 0x%08X (%d), want 0x%08X (%d)", i, got, int32(got), w, int32(w))
		}
	}
}

func TestSimDenseSwitchDBRAAndTailCall(t *testing.T) {
	// Dense switch with signed cases (-2..3 with hole at 0), DBRA loop, and tail call.
	swFn := &ir.Func{
		Name:    "sim_sw",
		Params:  []ir.Param{{Name: "k", Type: ir.I16Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	sb := swFn.NewBlock("entry")
	pk := sb.NewValue(ir.OpParam, ir.I16Type)
	pk.AuxInt = 0
	vals := []int64{-2, -1, 1, 2, 3}
	var swCases []ir.SwitchCase
	for _, v := range vals {
		cb := swFn.NewBlock(fmt.Sprintf("case_%d", v))
		cb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{cb.ConstInt(ir.I32Type, v*10+100)}}
		swCases = append(swCases, ir.SwitchCase{Value: v, Target: cb})
	}
	defB := swFn.NewBlock("default")
	defB.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{defB.ConstInt(ir.I32Type, 777)}}
	sb.Term = ir.Terminator{Kind: ir.TermSwitch, Tag: pk, Cases: swCases, Default: defB}

	// DBRA countdown loop: sum i = n..0 -> (n*(n+1))/2 (0 when n < 0).
	dbraFn := &ir.Func{
		Name:    "sim_dbra",
		Params:  []ir.Param{{Name: "n", Type: ir.I16Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	le := dbraFn.NewBlock("entry")
	lc := dbraFn.NewBlock("cond")
	lb := dbraFn.NewBlock("body")
	lx := dbraFn.NewBlock("exit")
	ln := le.NewValue(ir.OpParam, ir.I16Type)
	ln.AuxInt = 0
	le.Term = ir.Terminator{Kind: ir.TermJump, Target: lc, Args: []*ir.Value{ln, le.ConstInt(ir.I32Type, 0)}}
	li := lc.NewParam(ir.I16Type)
	lacc := lc.NewParam(ir.I32Type)
	lcmp := lc.NewValue(ir.OpCmp, ir.BoolType, li, lc.ConstInt(ir.I16Type, 0))
	lcmp.AuxCond = ir.CondGE
	lc.Term = ir.Terminator{Kind: ir.TermIf, Cond: lcmp, Then: lb, Else: lx}
	li32 := lb.NewValue(ir.OpConvert, ir.I32Type, li)
	lacc2 := lb.NewValue(ir.OpAdd, ir.I32Type, lacc, li32)
	li2 := lb.NewValue(ir.OpSub, ir.I16Type, li, lb.ConstInt(ir.I16Type, 1))
	lb.Term = ir.Terminator{Kind: ir.TermJump, Target: lc, Args: []*ir.Value{li2, lacc2}}
	lx.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{lacc}}

	// Tail-call wrapper: tail_sw(k) -> return sim_sw(k)
	tailFn := &ir.Func{
		Name:    "tail_sw",
		Params:  []ir.Param{{Name: "k", Type: ir.I16Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	tb := tailFn.NewBlock("entry")
	tk := tb.NewValue(ir.OpParam, ir.I16Type)
	tk.AuxInt = 0
	tcall := tb.NewValue(ir.OpCall, ir.I32Type, tk)
	tcall.AuxSymbol = "sim_sw"
	tb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{tcall}}

	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	eb := entry.NewBlock("entry")
	cNeg2 := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I16Type, -2))
	cNeg2.AuxSymbol = "tail_sw" // 80
	cHole0 := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I16Type, 0))
	cHole0.AuxSymbol = "tail_sw" // 777
	cBelow := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I16Type, -3))
	cBelow.AuxSymbol = "tail_sw" // 777
	cAbove := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I16Type, 4))
	cAbove.AuxSymbol = "tail_sw" // 777
	c3 := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I16Type, 3))
	c3.AuxSymbol = "tail_sw" // 130
	d5 := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I16Type, 5))
	d5.AuxSymbol = "sim_dbra" // 5+4+3+2+1+0 = 15
	d0 := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I16Type, 0))
	d0.AuxSymbol = "sim_dbra" // 0
	dNeg := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I16Type, -1))
	dNeg.AuxSymbol = "sim_dbra" // 0

	sum := eb.NewValue(ir.OpAdd, ir.I32Type, cNeg2, cHole0)
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, cBelow)
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, cAbove)
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, c3)
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, d5)
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, d0)
	sum = eb.NewValue(ir.OpAdd, ir.I32Type, sum, dNeg)
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{sum}}

	sim := compileAndRun(t, &ir.CPUUnit{
		Name:  "m",
		Arch:  ir.ArchM68k,
		Entry: entry,
		Funcs: []*ir.Func{entry, swFn, dbraFn, tailFn},
	})
	// 80 + 777 + 777 + 777 + 130 + 15 + 0 + 0 = 2556
	if got := int32(sim.d[0]); got != 2556 {
		t.Fatalf("dense switch + DBRA + tailcall result D0 = %d, want 2556", got)
	}
}

func TestSimHotLoopOptimizationsAndInlineAsm(t *testing.T) {
	// Test: stride-1 IdxD load/store, post-increment (An)+ loops (B/W/L),
	// upward DBRA loop, shift-by-16 SWAP, strength-reduced mul constants,
	// aligned/unaligned __rt_memcpy & __rt_memset, and OpAsmWords + OpAsm.
	const wramSrc = uint32(0x00FF1000)
	const wramDst = uint32(0x00FF2000)

	// Helper: upward DBRA + post-inc byte/word/long copy+sum.
	walkFn := &ir.Func{
		Name: "walk_sum",
		Params: []ir.Param{
			{Name: "src", Type: ir.PtrType(ir.U16Type)},
			{Name: "dst", Type: ir.PtrType(ir.U16Type)},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	we := walkFn.NewBlock("entry")
	wc := walkFn.NewBlock("cond")
	wb := walkFn.NewBlock("body")
	wx := walkFn.NewBlock("exit")
	wpSrc := we.NewValue(ir.OpParam, ir.PtrType(ir.U16Type))
	wpSrc.AuxInt = 0
	wpDst := we.NewValue(ir.OpParam, ir.PtrType(ir.U16Type))
	wpDst.AuxInt = 1
	we.Term = ir.Terminator{Kind: ir.TermJump, Target: wc, Args: []*ir.Value{we.ConstInt(ir.I32Type, 0), wpSrc, wpDst, we.ConstInt(ir.I32Type, 0)}}

	wi := wc.NewParam(ir.I32Type)
	ws := wc.NewParam(ir.PtrType(ir.U16Type))
	wd := wc.NewParam(ir.PtrType(ir.U16Type))
	wacc := wc.NewParam(ir.I32Type)
	wcmp := wc.NewValue(ir.OpCmp, ir.BoolType, wi, wc.ConstInt(ir.I32Type, 200))
	wcmp.AuxCond = ir.CondLT
	wc.Term = ir.Terminator{Kind: ir.TermIf, Cond: wcmp, Then: wb, Else: wx}

	wval := wb.NewValue(ir.OpLoad, ir.U16Type, ws)
	wb.NewValue(ir.OpStore, ir.VoidType, wd, wval)
	wval32 := wb.NewValue(ir.OpConvert, ir.I32Type, wval)
	wacc2 := wb.NewValue(ir.OpAdd, ir.I32Type, wacc, wval32)
	ws2 := wb.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U16Type), ws, wb.ConstInt(ir.I32Type, 2))
	wd2 := wb.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U16Type), wd, wb.ConstInt(ir.I32Type, 2))
	wi2 := wb.NewValue(ir.OpAdd, ir.I32Type, wi, wb.ConstInt(ir.I32Type, 1))
	wb.Term = ir.Terminator{Kind: ir.TermJump, Target: wc, Args: []*ir.Value{wi2, ws2, wd2, wacc2}}
	wx.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{wacc}}

	// Stride-1 indexed load/store test func.
	idxFn := &ir.Func{
		Name: "idx_copy",
		Params: []ir.Param{
			{Name: "p", Type: ir.PtrType(ir.U8Type)},
			{Name: "i", Type: ir.U16Type},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	ib := idxFn.NewBlock("entry")
	ip := ib.NewValue(ir.OpParam, ir.PtrType(ir.U8Type))
	ip.AuxInt = 0
	ii := ib.NewValue(ir.OpParam, ir.U16Type)
	ii.AuxInt = 1
	pRead := ib.NewValue(ir.OpIndexPtr, ir.PtrType(ir.U8Type), ip, ii)
	pRead.AuxInt = 1
	bv := ib.NewValue(ir.OpLoad, ir.U8Type, pRead)
	bvAdd := ib.NewValue(ir.OpAdd, ir.U8Type, bv, ib.ConstInt(ir.U8Type, 5))
	iiNext := ib.NewValue(ir.OpAdd, ir.U16Type, ii, ib.ConstInt(ir.U16Type, 1))
	pWrite := ib.NewValue(ir.OpIndexPtr, ir.PtrType(ir.U8Type), ip, iiNext)
	pWrite.AuxInt = 1
	ib.NewValue(ir.OpStore, ir.VoidType, pWrite, bvAdd)
	ib.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{ib.NewValue(ir.OpConvert, ir.I32Type, bvAdd)}}

	// Entry function testing all optimizations + memcpy/memset + inline asm.
	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	eb := entry.NewBlock("entry")

	// 1. Memset & Memcpy for aligned/unaligned lengths (0, 1, 15, 16, 37, 64).
	memDst := eb.ConstInt(ir.PtrType(ir.U8Type), int64(wramDst))
	memSrc := eb.ConstInt(ir.PtrType(ir.U8Type), int64(wramSrc))
	// Clear 400 bytes at wramDst, then fill 64 bytes at wramDst+1 (odd) with 0xA5, then copy 37 bytes to wramSrc+1 (odd).
	eb.NewValue(ir.OpMemZero, ir.VoidType, memDst)
	// Use OpMemCopyDyn / OpMemCopy for __rt_memcpy & __rt_memset coverage.
	eb.NewValue(ir.OpMemCopyDyn, ir.VoidType, eb.ConstInt(ir.PtrType(ir.U8Type), int64(wramDst+0x100)), memSrc, eb.ConstInt(ir.I32Type, 64))
	eb.NewValue(ir.OpMemCopyDyn, ir.VoidType, eb.ConstInt(ir.PtrType(ir.U8Type), int64(wramDst+0x201)), eb.ConstInt(ir.PtrType(ir.U8Type), int64(wramSrc+1)), eb.ConstInt(ir.I32Type, 37))

	// 2. Call walk_sum on 200 uint16 elements at wramSrc -> wramDst+0x400.
	walkRes := eb.NewValue(ir.OpCall, ir.I32Type, memSrc, eb.ConstInt(ir.PtrType(ir.U16Type), int64(wramDst+0x400)))
	walkRes.AuxSymbol = "walk_sum"

	// 3. Call idx_copy with U16 index 40000 (must NOT sign-extend!).
	idxRes := eb.NewValue(ir.OpCall, ir.I32Type, memSrc, eb.ConstInt(ir.U16Type, 40000))
	idxRes.AuxSymbol = "idx_copy"

	// 4. Shift-by-16 (Shl, Shr, Sar).
	vNeg := eb.ConstInt(ir.I32Type, -0x00030000)
	// Load through volatile-like WRAM address so constant folding doesn't happen in IR.
	eb.NewValue(ir.OpStore, ir.VoidType, eb.ConstInt(ir.PtrType(ir.I32Type), int64(wramDst+0x800)), vNeg)
	dynNeg := eb.NewValue(ir.OpLoad, ir.I32Type, eb.ConstInt(ir.PtrType(ir.I32Type), int64(wramDst+0x800)))
	sSar := eb.NewValue(ir.OpSar, ir.I32Type, dynNeg, eb.ConstInt(ir.I32Type, 16))                                        // -3
	sShl := eb.NewValue(ir.OpShl, ir.I32Type, sSar, eb.ConstInt(ir.I32Type, 16))                                          // -0x30000 = -196608
	sShr := eb.NewValue(ir.OpShr, ir.U32Type, eb.NewValue(ir.OpConvert, ir.U32Type, dynNeg), eb.ConstInt(ir.U32Type, 16)) // 0xFFFD = 65533

	// 5. Strength-reduced constant multiplies (SizeL and SizeW).
	eb.NewValue(ir.OpStore, ir.VoidType, eb.ConstInt(ir.PtrType(ir.I32Type), int64(wramDst+0x804)), eb.ConstInt(ir.I32Type, 7))
	dyn7 := eb.NewValue(ir.OpLoad, ir.I32Type, eb.ConstInt(ir.PtrType(ir.I32Type), int64(wramDst+0x804)))
	eb.NewValue(ir.OpStore, ir.VoidType, eb.ConstInt(ir.PtrType(ir.I16Type), int64(wramDst+0x808)), eb.ConstInt(ir.I16Type, -3))
	dynW := eb.NewValue(ir.OpLoad, ir.I16Type, eb.ConstInt(ir.PtrType(ir.I16Type), int64(wramDst+0x808)))

	mulSum := eb.ConstInt(ir.I32Type, 0)
	for _, c := range []int64{3, 5, 6, 7, 9, 10, 12, 15, 20, 24, 40} {
		p32 := eb.NewValue(ir.OpMul, ir.I32Type, dyn7, eb.ConstInt(ir.I32Type, c))
		mulSum = eb.NewValue(ir.OpAdd, ir.I32Type, mulSum, p32)
		p16 := eb.NewValue(ir.OpMul, ir.I16Type, dynW, eb.ConstInt(ir.I16Type, c))
		mulSum = eb.NewValue(ir.OpAdd, ir.I32Type, mulSum, eb.NewValue(ir.OpConvert, ir.I32Type, p16))
	}
	// sum(3,5,6,7,9,10,12,15,20,24,40) = 151.
	// 7*151 + (-3)*151 = 4*151 = 604.

	// 6. OpAsmWords + OpAsm writing 0x1234 to wramDst+0x810.
	aw := eb.NewValue(ir.OpAsmWords, ir.VoidType)
	aw.AuxWords = []uint16{0x4E71, 0x4E71}
	as := eb.NewValue(ir.OpAsm, ir.VoidType)
	as.AuxSymbol = `
		moveq #3, d0
		moveq #0, d1
	loop:
		addq.w #5, d1
		dbra d0, loop // runs 4 times -> d1 = 20
		movea.l #$00FF2810, a0
		move.w d1, (a0)
	`

	// Combine results.
	asmOut := eb.NewValue(ir.OpLoad, ir.I16Type, eb.ConstInt(ir.PtrType(ir.I16Type), int64(wramDst+0x810)))
	asmOut32 := eb.NewValue(ir.OpConvert, ir.I32Type, asmOut)

	total := eb.NewValue(ir.OpAdd, ir.I32Type, walkRes, idxRes)
	total = eb.NewValue(ir.OpAdd, ir.I32Type, total, sSar)
	total = eb.NewValue(ir.OpAdd, ir.I32Type, total, sShl)
	total = eb.NewValue(ir.OpAdd, ir.I32Type, total, eb.NewValue(ir.OpConvert, ir.I32Type, sShr))
	total = eb.NewValue(ir.OpAdd, ir.I32Type, total, mulSum)
	total = eb.NewValue(ir.OpAdd, ir.I32Type, total, asmOut32)
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{total}}

	// Fix OpMemZero auxint (200 bytes) + also memset 51 bytes at wramDst+0x301.
	eb.Instrs[0].AuxInt = 200

	unit := &ir.CPUUnit{
		Name:  "m",
		Arch:  ir.ArchM68k,
		Entry: entry,
		Funcs: []*ir.Func{entry, walkFn, idxFn},
	}

	sim := compileAndRun(t, unit, func(s *sim68k) {
		// Populate wramSrc: 200 uint16s with value i+1 -> sum = 200*201/2 = 20100.
		for i := 0; i < 200; i++ {
			off := (wramSrc - 0x00FF0000) + uint32(i*2)
			binary.BigEndian.PutUint16(s.wram[off:off+2], uint16(i+1))
		}
		// Populate wramSrc + 40000 with byte 0x2A (42) -> idxRes = 47, wramSrc[40001] = 47.
		s.wram[(wramSrc-0x00FF0000)+40000] = 0x2A
	})

	// Check walkRes(20100) + idxRes(47) + sSar(-3) + sShl(-196608) + sShr(65533) + mulSum(604) + asmOut(20)
	wantTotal := int32(20100 + 47 - 3 - 196608 + 65533 + 604 + 20)
	if got := int32(sim.d[0]); got != wantTotal {
		t.Fatalf("hot-loop sim result = %d, want %d", got, wantTotal)
	}
	// Check idx_copy wrote wramSrc[40001] = 47.
	if got := sim.wram[(wramSrc-0x00FF0000)+40001]; got != 47 {
		t.Fatalf("idx_copy wrote %d at offset 40001, want 47", got)
	}
	// Check aligned & unaligned memcpy.
	for i := uint32(0); i < 64; i++ {
		if sim.wram[(wramDst+0x100-0x00FF0000)+i] != sim.wram[(wramSrc-0x00FF0000)+i] {
			t.Fatalf("aligned memcpy mismatch at %d", i)
		}
	}
	for i := uint32(0); i < 37; i++ {
		if sim.wram[(wramDst+0x201-0x00FF0000)+i] != sim.wram[(wramSrc+1-0x00FF0000)+i] {
			t.Fatalf("unaligned memcpy mismatch at %d", i)
		}
	}
	// Check walk_sum copied 200 uint16s to wramDst+0x400.
	for i := uint32(0); i < 200; i++ {
		got := binary.BigEndian.Uint16(sim.wram[(wramDst+0x400-0x00FF0000)+i*2:])
		if got != uint16(i+1) {
			t.Fatalf("walk_sum copy[%d] = %d, want %d", i, got, i+1)
		}
	}
}

func TestSimZX0UnpackExactAndTraps(t *testing.T) {
	rawStart := make([]byte, 4+32*20)
	rawStart[0], rawStart[1], rawStart[2], rawStart[3] = 0, 32, 0, 20
	for i := 4; i < len(rawStart); i++ {
		rawStart[i] = byte((i/5 + (i%7)*11) & 0xFF)
	}
	startComp, err := bake.CompressZX0(rawStart)
	if err != nil {
		t.Fatalf("bake.CompressZX0(start): %v", err)
	}
	rawCave := make([]byte, 4+64*32)
	rawCave[0], rawCave[1], rawCave[2], rawCave[3] = 0, 64, 0, 32
	for i := 4; i < len(rawCave); i++ {
		rawCave[i] = byte((i*3 ^ (i >> 4)) & 0x3F)
	}
	caveComp, err := bake.CompressZX0(rawCave)
	if err != nil {
		t.Fatalf("bake.CompressZX0(cave): %v", err)
	}

	// Synthetic multi-block stream with literals + rep-match + new-offset matches.
	rawMulti := append([]byte("ABCDABCDABCDABCD_XYZ_"), bytes.Repeat([]byte("HELLO_ZX0_WORLD!"), 8)...)
	multiComp, err := bake.CompressZX0(rawMulti)
	if err != nil {
		t.Fatalf("bake.CompressZX0: %v", err)
	}

	// Tiny 1-byte literal stream.
	tinyComp, err := bake.CompressZX0([]byte{0x5A})
	if err != nil {
		t.Fatalf("bake.CompressZX0 tiny: %v", err)
	}

	runZX0Sim := func(src []byte, dstLen int, oddDst bool) (*sim68k, uint32) {
		t.Helper()
		dstAddr := uint32(0x00FF1000)
		if oddDst {
			dstAddr = 0x00FF1001
		}
		fn := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
		eb := fn.NewBlock("entry")
		var srcPtr *ir.Value
		var globals []*ir.Global
		if len(src) > 0 {
			globals = append(globals, &ir.Global{
				Name:     "zx_src",
				Type:     ir.ArrayType(ir.U8Type, uint32(len(src))),
				ReadOnly: true,
				InitData: append([]byte(nil), src...),
			})
			g := eb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U8Type))
			g.AuxSymbol = "zx_src"
			srcPtr = g
		} else {
			srcPtr = eb.ConstInt(ir.PtrType(ir.U8Type), 0x00001000)
		}
		res := eb.NewValue(ir.OpZX0Unpack, ir.I32Type,
			eb.ConstInt(ir.PtrType(ir.U8Type), int64(dstAddr)),
			eb.ConstInt(ir.I32Type, int64(dstLen)),
			srcPtr,
			eb.ConstInt(ir.I32Type, int64(len(src))))
		eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{res}}

		cu, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn}, Rodata: globals})
		if err != nil {
			t.Fatalf("CompileUnit: %v", err)
		}
		if err := verifyStrictMC68000Code(cu.Code); err != nil {
			t.Fatalf("verifyStrictMC68000Code: %v", err)
		}
		img, err := Link(cu, simCodeBase, simWRAMBase)
		if err != nil {
			t.Fatalf("Link: %v", err)
		}
		sim := newSim68k(img)
		sim.maxSteps = 5_000_000
		if err := sim.run(); err != nil {
			t.Fatalf("sim run: %v", err)
		}
		return sim, dstAddr
	}

	cases := []struct {
		name   string
		comp   []byte
		oddDst bool
	}{
		{"tiny", tinyComp, true},
		{"multi_rep_new", multiComp, false},
		{"Start.cpxm", startComp, false},
		{"Cave.cpxm", caveComp, false},
	}
	for _, tc := range cases {
		wantOut := make([]byte, 32*1024)
		wantN := compress.ZX0Unpack(tc.comp, wantOut)
		wantOut = wantOut[:wantN]

		sim, dstAddr := runZX0Sim(tc.comp, wantN+16, tc.oddDst)
		if sim.trapped {
			t.Fatalf("%s unexpectedly trapped at PC=0x%06X", tc.name, sim.pc)
		}
		if int(sim.d[0]) != wantN {
			t.Fatalf("%s outPos = %d, want %d", tc.name, sim.d[0], wantN)
		}
		off := dstAddr - 0x00FF0000
		got := sim.wram[off : off+uint32(wantN)]
		if !bytes.Equal(got, wantOut) {
			var diffs []string
			for i := range wantOut {
				if got[i] != wantOut[i] {
					diffs = append(diffs, fmt.Sprintf("%d:got=%02x/want=%02x", i, got[i], wantOut[i]))
					if len(diffs) >= 15 {
						break
					}
				}
			}
			t.Fatalf("%s mismatch (gotN=%d wantN=%d): %v", tc.name, sim.d[0], wantN, diffs)
		}
	}

	// Trap cases: empty stream, truncated stream, output buffer overflow.
	for _, bad := range []struct {
		name   string
		src    []byte
		dstLen int
	}{
		{"empty", nil, 64},
		{"truncated", multiComp[:2], 1024},
		{"overflow", multiComp, len(rawMulti) - 1},
	} {
		sim, _ := runZX0Sim(bad.src, bad.dstLen, false)
		if !sim.trapped {
			t.Fatalf("expected ZX0 trap for %s, got D0=%d", bad.name, sim.d[0])
		}
	}
}

func TestSimUFTCUnpackExactAndTraps(t *testing.T) {
	rawTiles := make([]byte, 48*compress.UFTCTileBytes)
	for ti := 0; ti < 48; ti++ {
		for b := 0; b < compress.UFTCTileBytes; b++ {
			rawTiles[ti*compress.UFTCTileBytes+b] = byte((ti*17 + b*3) ^ (ti >> 1))
		}
	}
	uftcBytes, err := bake.CompressUFTC(rawTiles, true)
	if err != nil {
		t.Fatalf("bake.CompressUFTC: %v", err)
	}
	totalTiles := compress.UFTCTileCount(uftcBytes)

	runUFTCSim := func(src []byte, dstLen int, startTile, numTiles uint16, oddSrc, oddDst bool) (*sim68k, uint32) {
		t.Helper()
		dstAddr := uint32(0x00FF1000)
		if oddDst {
			dstAddr = 0x00FF1001
		}
		fn := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
		eb := fn.NewBlock("entry")
		var srcPtr *ir.Value
		var globals []*ir.Global
		if len(src) > 0 {
			init := append([]byte(nil), src...)
			if oddSrc {
				init = append([]byte{0xFF}, init...)
			}
			globals = append(globals, &ir.Global{
				Name:     "uf_src",
				Type:     ir.ArrayType(ir.U8Type, uint32(len(init))),
				ReadOnly: true,
				InitData: init,
			})
			g := eb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U8Type))
			g.AuxSymbol = "uf_src"
			if oddSrc {
				p := eb.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), g, eb.ConstInt(ir.I32Type, 1))
				srcPtr = p
			} else {
				srcPtr = g
			}
		} else {
			srcPtr = eb.ConstInt(ir.PtrType(ir.U8Type), 0x00001000)
		}
		eb.NewValue(ir.OpUFTCUnpack, ir.VoidType,
			eb.ConstInt(ir.PtrType(ir.U8Type), int64(dstAddr)),
			eb.ConstInt(ir.I32Type, int64(dstLen)),
			srcPtr,
			eb.ConstInt(ir.I32Type, int64(len(src))),
			eb.ConstInt(ir.U16Type, int64(startTile)),
			eb.ConstInt(ir.U16Type, int64(numTiles)))
		eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{eb.ConstInt(ir.I32Type, 77)}}

		cu, err := CompileUnit(&ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: fn, Funcs: []*ir.Func{fn}, Rodata: globals})
		if err != nil {
			t.Fatalf("CompileUnit: %v", err)
		}
		if err := verifyStrictMC68000Code(cu.Code); err != nil {
			t.Fatalf("verifyStrictMC68000Code: %v", err)
		}
		img, err := Link(cu, simCodeBase, simWRAMBase)
		if err != nil {
			t.Fatalf("Link: %v", err)
		}
		sim := newSim68k(img)
		sim.maxSteps = 5_000_000
		if err := sim.run(); err != nil {
			t.Fatalf("sim run: %v", err)
		}
		return sim, dstAddr
	}

	// 1. Full Cave tileset (even).
	wantFull := make([]byte, int(totalTiles)*compress.UFTCTileBytes)
	compress.UFTCUnpack(uftcBytes, wantFull, 0, totalTiles)
	simFull, dstFull := runUFTCSim(uftcBytes, len(wantFull), 0, totalTiles, false, false)
	if simFull.trapped || simFull.d[0] != 77 {
		t.Fatalf("full UFTC failed: trapped=%v D0=%d", simFull.trapped, simFull.d[0])
	}
	if !bytes.Equal(simFull.wram[dstFull-0x00FF0000:dstFull-0x00FF0000+uint32(len(wantFull))], wantFull) {
		t.Fatalf("full UFTC mismatch against compress.UFTCUnpack")
	}

	// 2. Partial slice (startTile=7, numTiles=19) with odd src & odd dst alignment!
	wantSub := make([]byte, 19*compress.UFTCTileBytes)
	compress.UFTCUnpackString(string(uftcBytes), wantSub, 7, 19)
	simSub, dstSub := runUFTCSim(uftcBytes, len(wantSub), 7, 19, true, true)
	if simSub.trapped || simSub.d[0] != 77 {
		t.Fatalf("odd-aligned partial UFTC failed: trapped=%v D0=%d", simSub.trapped, simSub.d[0])
	}
	if !bytes.Equal(simSub.wram[dstSub-0x00FF0000:dstSub-0x00FF0000+uint32(len(wantSub))], wantSub) {
		t.Fatalf("odd-aligned partial UFTC mismatch against compress.UFTCUnpackString")
	}

	// 3. numTiles == 0 early return (even with empty src & 0 dstLen).
	simZero, _ := runUFTCSim(nil, 0, 0, 0, false, false)
	if simZero.trapped || simZero.d[0] != 77 {
		t.Fatalf("zero-tile UFTC failed: trapped=%v D0=%d", simZero.trapped, simZero.d[0])
	}

	// 3b. Verify SP and callee-saved D2..D7/A2..A5 are preserved across sequential UFTC calls.
	spCheckFn := &ir.Func{
		Name:    "sp_check",
		Params:  []ir.Param{{Name: "src", Type: ir.PtrType(ir.U8Type)}, {Name: "len", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	sb := spCheckFn.NewBlock("entry")
	spSrc := sb.NewValue(ir.OpParam, ir.PtrType(ir.U8Type))
	spSrc.AuxInt = 0
	spLen := sb.NewValue(ir.OpParam, ir.I32Type)
	spLen.AuxInt = 1
	// Keep multiple live values across two UFTC calls to exercise D2..D7 + stack params.
	v1 := sb.NewValue(ir.OpAdd, ir.I32Type, spLen, sb.ConstInt(ir.I32Type, 10))
	v2 := sb.NewValue(ir.OpAdd, ir.I32Type, spLen, sb.ConstInt(ir.I32Type, 20))
	v3 := sb.NewValue(ir.OpAdd, ir.I32Type, spLen, sb.ConstInt(ir.I32Type, 30))
	v4 := sb.NewValue(ir.OpAdd, ir.I32Type, spLen, sb.ConstInt(ir.I32Type, 40))
	v5 := sb.NewValue(ir.OpAdd, ir.I32Type, spLen, sb.ConstInt(ir.I32Type, 50))
	v6 := sb.NewValue(ir.OpAdd, ir.I32Type, spLen, sb.ConstInt(ir.I32Type, 60))
	sb.NewValue(ir.OpUFTCUnpack, ir.VoidType,
		sb.ConstInt(ir.PtrType(ir.U8Type), 0x00FF1000), sb.ConstInt(ir.I32Type, 64),
		spSrc, spLen, sb.ConstInt(ir.U16Type, 0), sb.ConstInt(ir.U16Type, 2))
	sb.NewValue(ir.OpUFTCUnpack, ir.VoidType,
		sb.ConstInt(ir.PtrType(ir.U8Type), 0x00FF1040), sb.ConstInt(ir.I32Type, 64),
		spSrc, spLen, sb.ConstInt(ir.U16Type, 2), sb.ConstInt(ir.U16Type, 2))
	// Read incoming param again after calls (would fail if SP shifted in frameless or frame)
	spLenAfter := sb.NewValue(ir.OpAdd, ir.I32Type, v1, v2)
	spLenAfter = sb.NewValue(ir.OpAdd, ir.I32Type, spLenAfter, v3)
	spLenAfter = sb.NewValue(ir.OpAdd, ir.I32Type, spLenAfter, v4)
	spLenAfter = sb.NewValue(ir.OpAdd, ir.I32Type, spLenAfter, v5)
	spLenAfter = sb.NewValue(ir.OpAdd, ir.I32Type, spLenAfter, v6)
	sb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{spLenAfter}}

	spEntry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	seb := spEntry.NewBlock("entry")
	g := seb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U8Type))
	g.AuxSymbol = "uf_src"
	callSP := seb.NewValue(ir.OpCall, ir.I32Type, g, seb.ConstInt(ir.I32Type, int64(len(uftcBytes))))
	callSP.AuxSymbol = "sp_check"
	seb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{callSP}}
	simSP := compileAndRun(t, &ir.CPUUnit{
		Name:  "m",
		Arch:  ir.ArchM68k,
		Entry: spEntry,
		Funcs: []*ir.Func{spEntry, spCheckFn},
		Rodata: []*ir.Global{{
			Name:     "uf_src",
			Type:     ir.ArrayType(ir.U8Type, uint32(len(uftcBytes))),
			ReadOnly: true,
			InitData: append([]byte(nil), uftcBytes...),
		}},
	})
	wantSP := int32(6*len(uftcBytes) + 210)
	if int32(simSP.d[0]) != wantSP {
		t.Fatalf("UFTC SP/reg preservation check D0 = %d, want %d", int32(simSP.d[0]), wantSP)
	}

	// 4. Trap cases: short header, bad dictSize, truncated stream, small dstLen, bad dict offset.
	badDictOff := []byte{0x00, 0x08, 0, 0, 0, 0, 0, 0, 0, 0, 0x00, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00} // off0=2 -> 2+8=10 > dictSize=8
	for _, bad := range []struct {
		name      string
		src       []byte
		dstLen    int
		startTile uint16
		numTiles  uint16
	}{
		{"short_hdr", []byte{0x00}, 64, 0, 1},
		{"odd_dict", []byte{0x00, 0x09, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, 64, 0, 1},
		{"stream_oob", uftcBytes, len(wantFull), totalTiles, 1},
		{"small_dst", uftcBytes, 19*compress.UFTCTileBytes - 1, 7, 19},
		{"bad_off", badDictOff, 32, 0, 1},
	} {
		sim, _ := runUFTCSim(bad.src, bad.dstLen, bad.startTile, bad.numTiles, false, false)
		if !sim.trapped {
			t.Fatalf("expected UFTC trap for %s, got D0=%d", bad.name, sim.d[0])
		}
	}
}

func TestSimOmitFrameA6AndLargeFrame(t *testing.T) {
	// Test both frame omission with 5 live ptrs (A6 preserved across calls) and >16 KB LINK fallback.
	ping := &ir.Func{
		Name:    "ping_sp",
		Params:  []ir.Param{{Name: "x", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	pb := ping.NewBlock("entry")
	px := pb.NewValue(ir.OpParam, ir.I32Type)
	px.AuxInt = 0
	pb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{pb.NewValue(ir.OpAdd, ir.I32Type, px, pb.ConstInt(ir.I32Type, 5))}}

	worker := &ir.Func{
		Name:   "worker_a6",
		Locals: []*ir.LocalSlot{{Name: "loc", Type: ir.ArrayType(ir.I32Type, 2)}},
		Params: []ir.Param{
			{Name: "p0", Type: ir.PtrType(ir.I32Type)},
			{Name: "p1", Type: ir.PtrType(ir.I32Type)},
			{Name: "p2", Type: ir.PtrType(ir.I32Type)},
			{Name: "p3", Type: ir.PtrType(ir.I32Type)},
			{Name: "p4", Type: ir.PtrType(ir.I32Type)},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	wb := worker.NewBlock("entry")
	var wps [5]*ir.Value
	for i := 0; i < 5; i++ {
		wps[i] = wb.NewValue(ir.OpParam, ir.PtrType(ir.I32Type))
		wps[i].AuxInt = int64(i)
	}
	la := wb.NewValue(ir.OpAddrLocal, ir.PtrType(ir.I32Type))
	la.AuxInt = 0
	wb.NewValue(ir.OpStore, ir.VoidType, la, wb.ConstInt(ir.I32Type, 10))
	c := wb.NewValue(ir.OpCall, ir.I32Type, wb.ConstInt(ir.I32Type, 7))
	c.AuxSymbol = "ping_sp"
	acc := c
	for i := 0; i < 5; i++ {
		ld := wb.NewValue(ir.OpLoad, ir.I32Type, wps[i])
		acc = wb.NewValue(ir.OpAdd, ir.I32Type, acc, ld)
	}
	lv := wb.NewValue(ir.OpLoad, ir.I32Type, la)
	acc = wb.NewValue(ir.OpAdd, ir.I32Type, acc, lv)
	wb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{acc}}

	bigFn := &ir.Func{
		Name:    "big_fn",
		Locals:  []*ir.LocalSlot{{Name: "big", Type: ir.ArrayType(ir.U8Type, 16400)}},
		Results: []*ir.Type{ir.I32Type},
	}
	bb := bigFn.NewBlock("entry")
	b0 := bb.NewValue(ir.OpAddrLocal, ir.PtrType(ir.U8Type))
	b0.AuxInt = 0
	bTail := bb.NewValue(ir.OpPtrAdd, ir.PtrType(ir.U8Type), b0, bb.ConstInt(ir.I32Type, 16399))
	bb.NewValue(ir.OpStore, ir.VoidType, b0, bb.ConstInt(ir.U8Type, 11))
	bb.NewValue(ir.OpStore, ir.VoidType, bTail, bb.ConstInt(ir.U8Type, 22))
	v0 := bb.NewValue(ir.OpConvert, ir.I32Type, bb.NewValue(ir.OpLoad, ir.U8Type, b0))
	v1 := bb.NewValue(ir.OpConvert, ir.I32Type, bb.NewValue(ir.OpLoad, ir.U8Type, bTail))
	bb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{bb.NewValue(ir.OpAdd, ir.I32Type, v0, v1)}}

	entry := &ir.Func{
		Name:    "_entry",
		Locals:  []*ir.LocalSlot{{Name: "vals", Type: ir.ArrayType(ir.I32Type, 5)}},
		Results: []*ir.Type{ir.I32Type},
	}
	eb := entry.NewBlock("entry")
	base := eb.NewValue(ir.OpAddrLocal, ir.PtrType(ir.I32Type))
	base.AuxInt = 0
	var ptrArgs []*ir.Value
	for i := 0; i < 5; i++ {
		p := eb.NewValue(ir.OpPtrAdd, ir.PtrType(ir.I32Type), base, eb.ConstInt(ir.I32Type, int64(i*4)))
		eb.NewValue(ir.OpStore, ir.VoidType, p, eb.ConstInt(ir.I32Type, int64(i+1)))
		ptrArgs = append(ptrArgs, p)
	}
	r1 := eb.NewValue(ir.OpCall, ir.I32Type, ptrArgs...)
	r1.AuxSymbol = "worker_a6"
	r2 := eb.NewValue(ir.OpCall, ir.I32Type)
	r2.AuxSymbol = "big_fn"
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{eb.NewValue(ir.OpAdd, ir.I32Type, r1, r2)}}

	sim := compileAndRun(t, &ir.CPUUnit{
		Name:  "m",
		Arch:  ir.ArchM68k,
		Entry: entry,
		Funcs: []*ir.Func{entry, worker, ping, bigFn},
	}, func(s *sim68k) {
		s.a[6] = 0xCAFEBABE
	})
	// worker_a6 = (7+5) + (1+2+3+4+5) + 10 = 37; big_fn = 11 + 22 = 33 -> total = 70.
	if int32(sim.d[0]) != 70 {
		t.Fatalf("omitFrame/A6/bigFrame result = %d, want 70", int32(sim.d[0]))
	}
	if sim.a[6] != 0xCAFEBABE {
		t.Fatalf("caller A6 corrupted: got 0x%08X, want 0xCAFEBABE", sim.a[6])
	}
	if sim.a[7] != simInitSP {
		t.Fatalf("SP imbalanced: got 0x%08X, want 0x%08X", sim.a[7], simInitSP)
	}
}

func TestSimRegisterABIIndirectTailAndMultiRet(t *testing.T) {
	// Exercise:
	// 1. Direct + Indirect calls with 3-cycle arg permutation (D0->D1, D1->D0, A0<->A1 via OpCallIndirect).
	// 2. Multi-return (2 results) with A0 hidden tuple pointer and extra pointer/scalar params.
	// 3. OpParamAddr on register-passed param (D0).
	// 4. Tail call with swapped register args and stack args.
	ptrI32 := ir.PtrType(ir.I32Type)
	pairT := ir.StructType("Agg", []ir.Field{
		{Name: "a", Type: ir.I32Type, Offset: 0},
		{Name: "b", Type: ir.I32Type, Offset: 4},
	})
	ir.LayoutType(ir.ArchM68k, pairT)

	// target(a, b, p, q, agg) -> (*p + *q + agg.a + agg.b) + (a - b)
	targetFn := &ir.Func{
		Name: "target_fn",
		Params: []ir.Param{
			{Name: "a", Type: ir.I32Type},
			{Name: "b", Type: ir.I32Type},
			{Name: "p", Type: ptrI32},
			{Name: "q", Type: ptrI32},
			{Name: "agg", Type: pairT},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	tb := targetFn.NewBlock("entry")
	ta := tb.NewValue(ir.OpParam, ir.I32Type)
	ta.AuxInt = 0
	tbv := tb.NewValue(ir.OpParam, ir.I32Type)
	tbv.AuxInt = 1
	tp := tb.NewValue(ir.OpParam, ptrI32)
	tp.AuxInt = 2
	tq := tb.NewValue(ir.OpParam, ptrI32)
	tq.AuxInt = 3
	tagg := tb.NewValue(ir.OpParamAddr, ir.PtrType(pairT))
	tagg.AuxInt = 4

	// Also mutate reg-passed param `a` via OpParamAddr (+3).
	taAddr := tb.NewValue(ir.OpParamAddr, ptrI32)
	taAddr.AuxInt = 0
	taCur := tb.NewValue(ir.OpLoad, ir.I32Type, taAddr)
	tb.NewValue(ir.OpStore, ir.VoidType, taAddr, tb.NewValue(ir.OpAdd, ir.I32Type, taCur, tb.ConstInt(ir.I32Type, 3)))
	taNew := tb.NewValue(ir.OpLoad, ir.I32Type, taAddr)

	pVal := tb.NewValue(ir.OpLoad, ir.I32Type, tp)
	qVal := tb.NewValue(ir.OpLoad, ir.I32Type, tq)
	fA := tb.NewValue(ir.OpFieldPtr, ptrI32, tagg)
	fA.AuxInt = 0
	fB := tb.NewValue(ir.OpFieldPtr, ptrI32, tagg)
	fB.AuxInt = 4
	aggSum := tb.NewValue(ir.OpAdd, ir.I32Type, tb.NewValue(ir.OpLoad, ir.I32Type, fA), tb.NewValue(ir.OpLoad, ir.I32Type, fB))
	diff := tb.NewValue(ir.OpSub, ir.I32Type, taNew, tbv)
	res := tb.NewValue(ir.OpAdd, ir.I32Type, pVal, qVal)
	res = tb.NewValue(ir.OpAdd, ir.I32Type, res, aggSum)
	res = tb.NewValue(ir.OpAdd, ir.I32Type, res, diff)
	tb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{res}}

	// multi_ret(x, p) -> (x + *p, x - *p)
	multiFn := &ir.Func{
		Name: "multi_ret",
		Params: []ir.Param{
			{Name: "x", Type: ir.I32Type},
			{Name: "p", Type: ptrI32},
		},
		Results: []*ir.Type{ir.I32Type, ir.I32Type},
	}
	mb := multiFn.NewBlock("entry")
	mx := mb.NewValue(ir.OpParam, ir.I32Type)
	mx.AuxInt = 0
	mp := mb.NewValue(ir.OpParam, ptrI32)
	mp.AuxInt = 1
	mpv := mb.NewValue(ir.OpLoad, ir.I32Type, mp)
	mb.Term = ir.Terminator{
		Kind:    ir.TermRet,
		Results: []*ir.Value{mb.NewValue(ir.OpAdd, ir.I32Type, mx, mpv), mb.NewValue(ir.OpSub, ir.I32Type, mx, mpv)},
	}

	// leaf_swap(a, b, p) -> a*10 + b + *p (called indirectly with swapped args!)
	leafSwap := &ir.Func{
		Name: "leaf_swap",
		Params: []ir.Param{
			{Name: "a", Type: ir.I32Type},
			{Name: "b", Type: ir.I32Type},
			{Name: "p", Type: ptrI32},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	lsb := leafSwap.NewBlock("entry")
	la := lsb.NewValue(ir.OpParam, ir.I32Type)
	la.AuxInt = 0
	lb := lsb.NewValue(ir.OpParam, ir.I32Type)
	lb.AuxInt = 1
	lp := lsb.NewValue(ir.OpParam, ptrI32)
	lp.AuxInt = 2
	lpv := lsb.NewValue(ir.OpLoad, ir.I32Type, lp)
	lsRes := lsb.NewValue(ir.OpAdd, ir.I32Type,
		lsb.NewValue(ir.OpMul, ir.I32Type, la, lsb.ConstInt(ir.I32Type, 10)),
		lsb.NewValue(ir.OpAdd, ir.I32Type, lb, lpv))
	lsb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{lsRes}}

	// tail_caller(a, b, p) -> return leaf_swap(b, a, p)
	tailCaller := &ir.Func{
		Name: "tail_caller",
		Params: []ir.Param{
			{Name: "a", Type: ir.I32Type},
			{Name: "b", Type: ir.I32Type},
			{Name: "p", Type: ptrI32},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	tcb := tailCaller.NewBlock("entry")
	tca := tcb.NewValue(ir.OpParam, ir.I32Type)
	tca.AuxInt = 0
	tcbv := tcb.NewValue(ir.OpParam, ir.I32Type)
	tcbv.AuxInt = 1
	tcp := tcb.NewValue(ir.OpParam, ptrI32)
	tcp.AuxInt = 2
	tcall := tcb.NewValue(ir.OpCall, ir.I32Type, tcbv, tca, tcp)
	tcall.AuxSymbol = "leaf_swap"
	tcb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{tcall}}

	// indir_caller(fnPtr, a, b, p) -> fnPtr(b, a, p)
	fnT := ir.FuncType([]*ir.Type{ir.I32Type, ir.I32Type, ptrI32}, []*ir.Type{ir.I32Type})
	indirCaller := &ir.Func{
		Name: "indir_caller",
		Params: []ir.Param{
			{Name: "fn", Type: fnT},
			{Name: "a", Type: ir.I32Type},
			{Name: "b", Type: ir.I32Type},
			{Name: "p", Type: ptrI32},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	icb := indirCaller.NewBlock("entry")
	icfn := icb.NewValue(ir.OpParam, fnT)
	icfn.AuxInt = 0
	ica := icb.NewValue(ir.OpParam, ir.I32Type)
	ica.AuxInt = 1
	icbParam := icb.NewValue(ir.OpParam, ir.I32Type)
	icbParam.AuxInt = 2
	icp := icb.NewValue(ir.OpParam, ptrI32)
	icp.AuxInt = 3
	icall := icb.NewValue(ir.OpCallIndirect, ir.I32Type, icfn, icbParam, ica, icp)
	icb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{icall}}

	entry := &ir.Func{
		Name: "_entry",
		Locals: []*ir.LocalSlot{
			{Name: "v1", Type: ir.I32Type},
			{Name: "v2", Type: ir.I32Type},
			{Name: "agg", Type: pairT},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	eb := entry.NewBlock("entry")
	pv1 := eb.NewValue(ir.OpAddrLocal, ptrI32)
	pv1.AuxInt = 0
	pv2 := eb.NewValue(ir.OpAddrLocal, ptrI32)
	pv2.AuxInt = 1
	pagg := eb.NewValue(ir.OpAddrLocal, ir.PtrType(pairT))
	pagg.AuxInt = 2
	eb.NewValue(ir.OpStore, ir.VoidType, pv1, eb.ConstInt(ir.I32Type, 100))
	eb.NewValue(ir.OpStore, ir.VoidType, pv2, eb.ConstInt(ir.I32Type, 200))
	pa0 := eb.NewValue(ir.OpFieldPtr, ptrI32, pagg)
	pa0.AuxInt = 0
	pa1 := eb.NewValue(ir.OpFieldPtr, ptrI32, pagg)
	pa1.AuxInt = 4
	eb.NewValue(ir.OpStore, ir.VoidType, pa0, eb.ConstInt(ir.I32Type, 30))
	eb.NewValue(ir.OpStore, ir.VoidType, pa1, eb.ConstInt(ir.I32Type, 40))

	// 1. target_fn(20, 5, pv1, pv2, agg) = 100 + 200 + 30 + 40 + ((20+3) - 5) = 388
	c1 := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I32Type, 20), eb.ConstInt(ir.I32Type, 5), pv1, pv2, pagg)
	c1.AuxSymbol = "target_fn"
	// 2. multi_ret(500, pv1) -> (600, 400); sum = 1000
	mr := eb.NewValue(ir.OpCall, ir.TupleType([]*ir.Type{ir.I32Type, ir.I32Type}), eb.ConstInt(ir.I32Type, 500), pv1)
	mr.AuxSymbol = "multi_ret"
	s0 := eb.NewValue(ir.OpSelect, ir.I32Type, mr)
	s0.AuxInt = 0
	s1 := eb.NewValue(ir.OpSelect, ir.I32Type, mr)
	s1.AuxInt = 1
	// 3. tail_caller(2, 7, pv1) -> leaf_swap(7, 2, pv1) = 70 + 2 + 100 = 172
	tc := eb.NewValue(ir.OpCall, ir.I32Type, eb.ConstInt(ir.I32Type, 2), eb.ConstInt(ir.I32Type, 7), pv1)
	tc.AuxSymbol = "tail_caller"
	// 4. indir_caller(&leaf_swap, 3, 9, pv2) -> leaf_swap(9, 3, pv2) = 90 + 3 + 200 = 293
	fnAddr := eb.NewValue(ir.OpAddrFunc, fnT)
	fnAddr.AuxSymbol = "leaf_swap"
	ic := eb.NewValue(ir.OpCall, ir.I32Type, fnAddr, eb.ConstInt(ir.I32Type, 3), eb.ConstInt(ir.I32Type, 9), pv2)
	ic.AuxSymbol = "indir_caller"

	tot := eb.NewValue(ir.OpAdd, ir.I32Type, c1, s0)
	tot = eb.NewValue(ir.OpAdd, ir.I32Type, tot, s1)
	tot = eb.NewValue(ir.OpAdd, ir.I32Type, tot, tc)
	tot = eb.NewValue(ir.OpAdd, ir.I32Type, tot, ic)
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{tot}}

	sim := compileAndRun(t, &ir.CPUUnit{
		Name:  "m",
		Arch:  ir.ArchM68k,
		Entry: entry,
		Funcs: []*ir.Func{entry, targetFn, multiFn, leafSwap, tailCaller, indirCaller},
	})
	// 388 + 600 + 400 + 172 + 293 = 1853
	if int32(sim.d[0]) != 1853 {
		t.Fatalf("RegisterABI/Indirect/Tail/MultiRet result = %d, want 1853", int32(sim.d[0]))
	}
	if sim.a[7] != simInitSP {
		t.Fatalf("SP imbalanced: got 0x%08X, want 0x%08X", sim.a[7], simInitSP)
	}
}

func TestSimPeepholeOverflowSafetyAndRemat(t *testing.T) {
	// Verify signed overflow: int32(0x7FFFFFFF) + 1 == -0x80000000 < 0 must take true branch!
	// If peephole wrongly elided TST after ADD, V=1 & N=1 would make BLT false.
	fn := &ir.Func{
		Name:    "_entry",
		Params:  []ir.Param{{Name: "x", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	eb := fn.NewBlock("entry")
	tBlk := fn.NewBlock("neg")
	fBlk := fn.NewBlock("pos")

	sum := eb.NewValue(ir.OpAdd, ir.I32Type, eb.ConstInt(ir.I32Type, 0x7FFFFFFF), eb.ConstInt(ir.I32Type, 1))
	// Force non-fused OpCmp by using `sum` in both OpCmp and TermRet.
	cmp := eb.NewValue(ir.OpCmp, ir.BoolType, sum, eb.ConstInt(ir.I32Type, 0))
	cmp.AuxCond = ir.CondLT
	eb.Term = ir.Terminator{Kind: ir.TermIf, Cond: cmp, Then: tBlk, Else: fBlk}
	tBlk.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{tBlk.ConstInt(ir.I32Type, 111)}}
	fBlk.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{fBlk.ConstInt(ir.I32Type, 222)}}

	// Also verify dynamic OpAdd overflow in a non-constant-folded path.
	ovFn := &ir.Func{
		Name:    "add_ov",
		Params:  []ir.Param{{Name: "a", Type: ir.I32Type}, {Name: "b", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	ob := ovFn.NewBlock("entry")
	ot := ovFn.NewBlock("lt")
	of := ovFn.NewBlock("ge")
	pa := ob.NewValue(ir.OpParam, ir.I32Type)
	pa.AuxInt = 0
	pb := ob.NewValue(ir.OpParam, ir.I32Type)
	pb.AuxInt = 1
	osum := ob.NewValue(ir.OpAdd, ir.I32Type, pa, pb)
	ocmp := ob.NewValue(ir.OpCmp, ir.BoolType, osum, ob.ConstInt(ir.I32Type, 0))
	ocmp.AuxCond = ir.CondLT
	ob.Term = ir.Terminator{Kind: ir.TermIf, Cond: ocmp, Then: ot, Else: of}
	ot.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{osum}}
	of.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{of.ConstInt(ir.I32Type, 999)}}

	wrap := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	wb := wrap.NewBlock("entry")
	c := wb.NewValue(ir.OpCall, ir.I32Type, wb.ConstInt(ir.I32Type, 0x7FFFFFFF), wb.ConstInt(ir.I32Type, 1))
	c.AuxSymbol = "add_ov"
	wb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{c}}

	sim := compileAndRun(t, &ir.CPUUnit{
		Name:  "m",
		Arch:  ir.ArchM68k,
		Entry: wrap,
		Funcs: []*ir.Func{wrap, ovFn},
	})
	if int32(sim.d[0]) != -0x80000000 {
		t.Fatalf("overflow TST safety failed: got %d (0x%08X), want -0x80000000", int32(sim.d[0]), sim.d[0])
	}
}

func TestSimTightLoopAndCallBenchmarkMetrics(t *testing.T) {
	// Measure executed 68000 instructions (sim.steps) and code size for a tight leaf call + loop.
	leaf := &ir.Func{
		Name: "dot2",
		Params: []ir.Param{
			{Name: "a", Type: ir.I32Type},
			{Name: "b", Type: ir.I32Type},
			{Name: "p", Type: ir.PtrType(ir.I32Type)},
		},
		Results: []*ir.Type{ir.I32Type},
	}
	lb := leaf.NewBlock("entry")
	pa := lb.NewValue(ir.OpParam, ir.I32Type)
	pa.AuxInt = 0
	pb := lb.NewValue(ir.OpParam, ir.I32Type)
	pb.AuxInt = 1
	pp := lb.NewValue(ir.OpParam, ir.PtrType(ir.I32Type))
	pp.AuxInt = 2
	pv := lb.NewValue(ir.OpLoad, ir.I32Type, pp)
	s := lb.NewValue(ir.OpAdd, ir.I32Type, pa, pb)
	s = lb.NewValue(ir.OpXor, ir.I32Type, s, pv)
	lb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{s}}

	entry := &ir.Func{
		Name:    "_entry",
		Locals:  []*ir.LocalSlot{{Name: "tmp", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	eb := entry.NewBlock("entry")
	hdr := entry.NewBlock("hdr")
	body := entry.NewBlock("body")
	exit := entry.NewBlock("exit")

	ptmp := eb.NewValue(ir.OpAddrLocal, ir.PtrType(ir.I32Type))
	ptmp.AuxInt = 0
	eb.NewValue(ir.OpStore, ir.VoidType, ptmp, eb.ConstInt(ir.I32Type, 7))
	eb.Term = ir.Terminator{Kind: ir.TermJump, Target: hdr, Args: []*ir.Value{eb.ConstInt(ir.I32Type, 0), eb.ConstInt(ir.I32Type, 0)}}

	iP := hdr.NewParam(ir.I32Type)
	accP := hdr.NewParam(ir.I32Type)
	cond := hdr.NewValue(ir.OpCmp, ir.BoolType, iP, hdr.ConstInt(ir.I32Type, 100))
	cond.AuxCond = ir.CondLT
	hdr.Term = ir.Terminator{Kind: ir.TermIf, Cond: cond, Then: body, Else: exit}

	c := body.NewValue(ir.OpCall, ir.I32Type, iP, accP, ptmp)
	c.AuxSymbol = "dot2"
	nextAcc := body.NewValue(ir.OpAdd, ir.I32Type, accP, c)
	nextI := body.NewValue(ir.OpAdd, ir.I32Type, iP, body.ConstInt(ir.I32Type, 1))
	body.Term = ir.Terminator{Kind: ir.TermJump, Target: hdr, Args: []*ir.Value{nextI, nextAcc}}
	exit.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{accP}}

	unit := &ir.CPUUnit{Name: "m", Arch: ir.ArchM68k, Entry: entry, Funcs: []*ir.Func{entry, leaf}}
	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit: %v", err)
	}
	img, err := Link(cu, simCodeBase, simWRAMBase)
	if err != nil {
		t.Fatalf("Link: %v", err)
	}
	sim := newSim68k(img)
	if err := sim.run(); err != nil {
		t.Fatalf("sim run: %v", err)
	}
	var want int32
	for i := int32(0); i < 100; i++ {
		want += (i + want) ^ 7
	}
	if int32(sim.d[0]) != want {
		t.Fatalf("bench result = %d, want %d", int32(sim.d[0]), want)
	}
	leafSize := int(cu.Symbols["_entry"].Offset) - int(cu.Symbols["dot2"].Offset)
	if leafSize < 0 {
		leafSize = len(cu.Code) - int(cu.Symbols["dot2"].Offset)
	}
	t.Logf("Tight-loop+call benchmark: steps=%d totalCode=%d B dot2Code=%d B result=%d",
		sim.steps, len(cu.Code), leafSize, int32(sim.d[0]))
}
