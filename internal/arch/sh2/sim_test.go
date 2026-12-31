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
	"fmt"
	"testing"
)

const (
	srBitT = uint32(1 << 0)
	srBitS = uint32(1 << 1)
	srBitQ = uint32(1 << 8)
	srBitM = uint32(1 << 9)
)

// mmioEvent records one ordered MMIO read or write observed by sh2Sim.
type mmioEvent struct {
	Addr    uint32
	Width   int
	IsWrite bool
	Val     uint32
	SR      uint32
}

// sh2Sim is a big-endian Hitachi SH-2 (SH7604) CPU simulator for verifying
// generated machine code, delay-slot legality, DIV0S/DIV1, SH7604 MMIO divider,
// ordered MMIO accesses, associative cache purges, and Master/Slave shared SDRAM.
type sh2Sim struct {
	R    [16]uint32
	PC   uint32
	PR   uint32
	SR   uint32
	GBR  uint32
	VBR  uint32
	MACH uint32
	MACL uint32

	rom   []byte // Mapped at 0x02000000 and 0x22000000
	sdram []byte // 256 KB mapped at 0x06000000 (cached) and 0x26000000 (uncached)
	mmio  map[uint32]byte

	// SH7604 MMIO divider state (0xFFFFFF00..0xFFFFFF1F)
	dvsr             int32
	dvdnth           int32
	dvdntl           int32
	divAccesses      int
	divAllIRQGuarded bool

	mmioLog    []mmioEvent
	purgeAddrs []uint32

	steps    int
	maxSteps int
	halted   bool
	trapped  bool
}

func newSH2Sim(romSize int) *sh2Sim {
	if romSize < 0x10000 {
		romSize = 0x10000
	}
	return &sh2Sim{
		rom:              make([]byte, romSize),
		sdram:            make([]byte, SDRAMSize),
		mmio:             make(map[uint32]byte),
		divAllIRQGuarded: true,
		maxSteps:         200000,
	}
}

func (s *sh2Sim) loadLinkedImage(img *LinkedImage) {
	copyAt := func(addr uint32, b []byte) {
		for i, v := range b {
			s.writeMem8Raw(addr+uint32(i), v)
		}
	}
	copyAt(img.CodeBase, img.Code)
	copyAt(img.RodataBase, img.Rodata)
	if len(img.Data) > 0 {
		copyAt(img.SDRAMDataBase, img.Data)
	}
	// Zero BSS.
	for i := uint32(0); i < img.BSSSize; i++ {
		s.writeMem8Raw(img.SDRAMBSSBase+i, 0)
	}
}

func (s *sh2Sim) writeMem8Raw(addr uint32, v byte) {
	switch {
	case addr >= CachedROMBase && addr < CachedROMBase+uint32(len(s.rom)):
		s.rom[addr-CachedROMBase] = v
	case addr >= UncachedROMBase && addr < UncachedROMBase+uint32(len(s.rom)):
		s.rom[addr-UncachedROMBase] = v
	case addr >= CachedSDRAMBase && addr < CachedSDRAMBase+SDRAMSize:
		s.sdram[addr-CachedSDRAMBase] = v
	case addr >= UncachedSDRAMBase && addr < UncachedSDRAMBase+SDRAMSize:
		s.sdram[addr-UncachedSDRAMBase] = v
	default:
		s.mmio[addr] = v
	}
}

func (s *sh2Sim) read8(addr uint32) (uint8, error) {
	if addr >= UncachedIOBase && addr < UncachedIOBase+0x400 {
		v := s.mmio[addr]
		s.mmioLog = append(s.mmioLog, mmioEvent{Addr: addr, Width: 1, IsWrite: false, Val: uint32(v), SR: s.SR})
		return v, nil
	}
	switch {
	case addr >= CachedROMBase && addr < CachedROMBase+uint32(len(s.rom)):
		return s.rom[addr-CachedROMBase], nil
	case addr >= UncachedROMBase && addr < UncachedROMBase+uint32(len(s.rom)):
		return s.rom[addr-UncachedROMBase], nil
	case addr >= CachedSDRAMBase && addr < CachedSDRAMBase+SDRAMSize:
		return s.sdram[addr-CachedSDRAMBase], nil
	case addr >= UncachedSDRAMBase && addr < UncachedSDRAMBase+SDRAMSize:
		return s.sdram[addr-UncachedSDRAMBase], nil
	default:
		return s.mmio[addr], nil
	}
}

func (s *sh2Sim) read16(addr uint32) (uint16, error) {
	if addr%2 != 0 {
		return 0, fmt.Errorf("unaligned 16-bit read at 0x%08X (PC=0x%08X)", addr, s.PC)
	}
	if addr >= UncachedIOBase && addr < UncachedIOBase+0x400 {
		v := uint16(s.mmio[addr])<<8 | uint16(s.mmio[addr+1])
		s.mmioLog = append(s.mmioLog, mmioEvent{Addr: addr, Width: 2, IsWrite: false, Val: uint32(v), SR: s.SR})
		return v, nil
	}
	b0, err := s.read8Raw(addr)
	if err != nil {
		return 0, err
	}
	b1, err := s.read8Raw(addr + 1)
	if err != nil {
		return 0, err
	}
	return uint16(b0)<<8 | uint16(b1), nil
}

func (s *sh2Sim) read32(addr uint32) (uint32, error) {
	if addr%4 != 0 {
		return 0, fmt.Errorf("unaligned 32-bit read at 0x%08X (PC=0x%08X)", addr, s.PC)
	}
	if addr >= DivisorReg && addr <= DividendLShadowReg {
		s.divAccesses++
		if (s.SR & SRIMaskAll) != SRIMaskAll {
			s.divAllIRQGuarded = false
		}
		switch addr {
		case DivisorReg:
			return uint32(s.dvsr), nil
		case DividendHReg, DividendHShadowReg:
			return uint32(s.dvdnth), nil
		case DividendLReg, DividendLShadowReg, DividendReg:
			return uint32(s.dvdntl), nil
		default:
			return 0, nil
		}
	}
	if addr >= UncachedIOBase && addr < UncachedIOBase+0x400 {
		v := uint32(s.mmio[addr])<<24 | uint32(s.mmio[addr+1])<<16 | uint32(s.mmio[addr+2])<<8 | uint32(s.mmio[addr+3])
		s.mmioLog = append(s.mmioLog, mmioEvent{Addr: addr, Width: 4, IsWrite: false, Val: v, SR: s.SR})
		return v, nil
	}
	b0, _ := s.read8Raw(addr)
	b1, _ := s.read8Raw(addr + 1)
	b2, _ := s.read8Raw(addr + 2)
	b3, _ := s.read8Raw(addr + 3)
	return uint32(b0)<<24 | uint32(b1)<<16 | uint32(b2)<<8 | uint32(b3), nil
}

func (s *sh2Sim) read8Raw(addr uint32) (uint8, error) {
	switch {
	case addr >= CachedROMBase && addr < CachedROMBase+uint32(len(s.rom)):
		return s.rom[addr-CachedROMBase], nil
	case addr >= UncachedROMBase && addr < UncachedROMBase+uint32(len(s.rom)):
		return s.rom[addr-UncachedROMBase], nil
	case addr >= CachedSDRAMBase && addr < CachedSDRAMBase+SDRAMSize:
		return s.sdram[addr-CachedSDRAMBase], nil
	case addr >= UncachedSDRAMBase && addr < UncachedSDRAMBase+SDRAMSize:
		return s.sdram[addr-UncachedSDRAMBase], nil
	default:
		return s.mmio[addr], nil
	}
}

func (s *sh2Sim) write8(addr uint32, v uint8) error {
	if addr >= UncachedIOBase && addr < UncachedIOBase+0x400 {
		s.mmio[addr] = v
		s.mmioLog = append(s.mmioLog, mmioEvent{Addr: addr, Width: 1, IsWrite: true, Val: uint32(v), SR: s.SR})
		return nil
	}
	s.writeMem8Raw(addr, v)
	return nil
}

func (s *sh2Sim) write16(addr uint32, v uint16) error {
	if addr%2 != 0 {
		return fmt.Errorf("unaligned 16-bit write at 0x%08X (PC=0x%08X)", addr, s.PC)
	}
	if addr >= UncachedIOBase && addr < UncachedIOBase+0x400 {
		s.mmio[addr] = byte(v >> 8)
		s.mmio[addr+1] = byte(v)
		s.mmioLog = append(s.mmioLog, mmioEvent{Addr: addr, Width: 2, IsWrite: true, Val: uint32(v), SR: s.SR})
		return nil
	}
	s.writeMem8Raw(addr, byte(v>>8))
	s.writeMem8Raw(addr+1, byte(v))
	return nil
}

func (s *sh2Sim) write32(addr uint32, v uint32) error {
	if addr%4 != 0 {
		return fmt.Errorf("unaligned 32-bit write at 0x%08X (PC=0x%08X)", addr, s.PC)
	}
	// Associative cache purge space (0x40000000..0x5FFFFFFF).
	if addr >= CachePurgeBase && addr < 0x60000000 {
		s.purgeAddrs = append(s.purgeAddrs, addr)
		return nil
	}
	// SH7604 MMIO divider registers (0xFFFFFF00..0xFFFFFF1F).
	if addr >= DivisorReg && addr <= DividendLShadowReg {
		s.divAccesses++
		if (s.SR & SRIMaskAll) != SRIMaskAll {
			s.divAllIRQGuarded = false
		}
		switch addr {
		case DivisorReg:
			s.dvsr = int32(v)
		case DividendReg:
			// 32/32 signed division.
			dvd := int32(v)
			if s.dvsr == 0 {
				s.dvdntl = 0
				s.dvdnth = 0
			} else if dvd == -2147483648 && s.dvsr == -1 {
				// Real SH7604 silicon saturates DVDNTL to 0x7FFFFFFF on overflow.
				s.dvdntl = 0x7FFFFFFF
				s.dvdnth = 0
			} else {
				s.dvdntl = dvd / s.dvsr
				s.dvdnth = dvd % s.dvsr
			}
		case DividendHReg:
			s.dvdnth = int32(v)
		case DividendLReg:
			// 64/32 signed division: (dvdnth:v) / dvsr.
			dvd64 := (int64(s.dvdnth) << 32) | int64(v)
			if s.dvsr == 0 {
				s.dvdntl = 0
				s.dvdnth = 0
			} else {
				q := dvd64 / int64(s.dvsr)
				r := dvd64 % int64(s.dvsr)
				s.dvdntl = int32(q)
				s.dvdnth = int32(r)
			}
		}
		return nil
	}
	if addr >= UncachedIOBase && addr < UncachedIOBase+0x400 {
		s.mmio[addr] = byte(v >> 24)
		s.mmio[addr+1] = byte(v >> 16)
		s.mmio[addr+2] = byte(v >> 8)
		s.mmio[addr+3] = byte(v)
		s.mmioLog = append(s.mmioLog, mmioEvent{Addr: addr, Width: 4, IsWrite: true, Val: v, SR: s.SR})
		return nil
	}
	s.writeMem8Raw(addr, byte(v>>24))
	s.writeMem8Raw(addr+1, byte(v>>16))
	s.writeMem8Raw(addr+2, byte(v>>8))
	s.writeMem8Raw(addr+3, byte(v))
	return nil
}

func (s *sh2Sim) setT(cond bool) {
	if cond {
		s.SR |= srBitT
	} else {
		s.SR &^= srBitT
	}
}

func (s *sh2Sim) getT() bool { return (s.SR & srBitT) != 0 }

// call invokes function at addr with args (first 4 in R4..R7, rest on stack)
// and runs until it returns to the sentinel return address.
func (s *sh2Sim) call(addr, sp uint32, args ...uint32) (uint32, error) {
	const sentinelPR = uint32(0xDEAD0000)
	s.R[15] = sp
	// Push extra stack args if > 4.
	if len(args) > 4 {
		extra := uint32((len(args) - 4) * 4)
		s.R[15] -= extra
		for i := 4; i < len(args); i++ {
			if err := s.write32(s.R[15]+uint32((i-4)*4), args[i]); err != nil {
				return 0, err
			}
		}
	}
	for i := 0; i < len(args) && i < 4; i++ {
		s.R[4+i] = args[i]
	}
	s.PR = sentinelPR
	s.PC = addr
	s.halted = false
	s.trapped = false
	s.steps = 0

	for !s.halted && s.PC != sentinelPR {
		if s.steps >= s.maxSteps {
			return 0, fmt.Errorf("sh2 sim exceeded %d steps at PC=0x%08X", s.maxSteps, s.PC)
		}
		if err := s.step(false); err != nil {
			return 0, err
		}
	}
	return s.R[0], nil
}

func signExt12(v uint16) int32 {
	v &= 0x0FFF
	if v&0x0800 != 0 {
		return int32(v) | ^int32(0x0FFF)
	}
	return int32(v)
}

func (s *sh2Sim) execDelaySlot(branchOp uint16, slotPC uint32) error {
	slotOp, err := s.read16(slotPC)
	if err != nil {
		return err
	}
	if err := ValidateDelaySlot(branchOp, slotOp); err != nil {
		return fmt.Errorf("simulator delay-slot violation at PC=0x%08X: %w", slotPC, err)
	}
	s.PC = slotPC
	return s.step(true)
}

func (s *sh2Sim) step(inDelaySlot bool) error {
	pc := s.PC
	op, err := s.read16(pc)
	if err != nil {
		return err
	}
	s.steps++
	nextPC := pc + 2

	hi := op >> 12
	rn := (op >> 8) & 0xF
	rm := (op >> 4) & 0xF
	lo := op & 0xF
	imm8 := uint8(op & 0xFF)

	switch hi {
	case 0xE: // MOV #imm8, Rn
		s.R[rn] = uint32(int32(int8(imm8)))
	case 0x7: // ADD #imm8, Rn
		s.R[rn] += uint32(int32(int8(imm8)))
	case 0x9: // MOV.W @(disp8, PC), Rn
		addr := pc + 4 + uint32(imm8)*2
		w, err := s.read16(addr)
		if err != nil {
			return err
		}
		s.R[rn] = uint32(int32(int16(w)))
	case 0xD: // MOV.L @(disp8, PC), Rn
		addr := (pc &^ 3) + 4 + uint32(imm8)*4
		v, err := s.read32(addr)
		if err != nil {
			return err
		}
		s.R[rn] = v
	case 0x1: // MOV.L Rm, @(disp4*4, Rn)
		if err := s.write32(s.R[rn]+uint32(lo)*4, s.R[rm]); err != nil {
			return err
		}
	case 0x5: // MOV.L @(disp4*4, Rm), Rn
		v, err := s.read32(s.R[rm] + uint32(lo)*4)
		if err != nil {
			return err
		}
		s.R[rn] = v
	case 0x2:
		switch lo {
		case 0x0: // MOV.B Rm, @Rn
			if err := s.write8(s.R[rn], uint8(s.R[rm])); err != nil {
				return err
			}
		case 0x1: // MOV.W Rm, @Rn
			if err := s.write16(s.R[rn], uint16(s.R[rm])); err != nil {
				return err
			}
		case 0x2: // MOV.L Rm, @Rn
			if err := s.write32(s.R[rn], s.R[rm]); err != nil {
				return err
			}
		case 0x4: // MOV.B Rm, @-Rn
			s.R[rn] -= 1
			if err := s.write8(s.R[rn], uint8(s.R[rm])); err != nil {
				return err
			}
		case 0x5: // MOV.W Rm, @-Rn
			s.R[rn] -= 2
			if err := s.write16(s.R[rn], uint16(s.R[rm])); err != nil {
				return err
			}
		case 0x6: // MOV.L Rm, @-Rn
			s.R[rn] -= 4
			if err := s.write32(s.R[rn], s.R[rm]); err != nil {
				return err
			}
		case 0x7: // DIV0S Rm, Rn
			q := (s.R[rn] & 0x80000000) != 0
			m := (s.R[rm] & 0x80000000) != 0
			if q {
				s.SR |= srBitQ
			} else {
				s.SR &^= srBitQ
			}
			if m {
				s.SR |= srBitM
			} else {
				s.SR &^= srBitM
			}
			s.setT(m != q)
		case 0x8: // TST Rm, Rn
			s.setT((s.R[rn] & s.R[rm]) == 0)
		case 0x9: // AND Rm, Rn
			s.R[rn] &= s.R[rm]
		case 0xA: // XOR Rm, Rn
			s.R[rn] ^= s.R[rm]
		case 0xB: // OR Rm, Rn
			s.R[rn] |= s.R[rm]
		case 0xE: // MULU.W Rm, Rn
			s.MACL = uint32(uint16(s.R[rn])) * uint32(uint16(s.R[rm]))
		case 0xF: // MULS.W Rm, Rn
			s.MACL = uint32(int32(int16(s.R[rn])) * int32(int16(s.R[rm])))
		default:
			return fmt.Errorf("unimplemented opcode 0x%04X at PC=0x%08X", op, pc)
		}
	case 0x3:
		switch lo {
		case 0x0: // CMP/EQ Rm, Rn
			s.setT(s.R[rn] == s.R[rm])
		case 0x2: // CMP/HS Rm, Rn
			s.setT(s.R[rn] >= s.R[rm])
		case 0x3: // CMP/GE Rm, Rn
			s.setT(int32(s.R[rn]) >= int32(s.R[rm]))
		case 0x4: // DIV1 Rm, Rn
			s.execDiv1(uint8(rm), uint8(rn))
		case 0x5: // DMULU.L Rm, Rn
			p := uint64(s.R[rn]) * uint64(s.R[rm])
			s.MACH = uint32(p >> 32)
			s.MACL = uint32(p)
		case 0x6: // CMP/HI Rm, Rn
			s.setT(s.R[rn] > s.R[rm])
		case 0x7: // CMP/GT Rm, Rn
			s.setT(int32(s.R[rn]) > int32(s.R[rm]))
		case 0x8: // SUB Rm, Rn
			s.R[rn] -= s.R[rm]
		case 0xA: // SUBC Rm, Rn
			var borrow uint32
			if s.getT() {
				borrow = 1
			}
			tmp1 := s.R[rn] - s.R[rm]
			tmp0 := s.R[rn]
			s.R[rn] = tmp1 - borrow
			t := tmp0 < tmp1 || tmp1 < s.R[rn]
			s.setT(t)
		case 0xC: // ADD Rm, Rn
			s.R[rn] += s.R[rm]
		case 0xD: // DMULS.L Rm, Rn
			p := int64(int32(s.R[rn])) * int64(int32(s.R[rm]))
			s.MACH = uint32(uint64(p) >> 32)
			s.MACL = uint32(p)
		case 0xE: // ADDC Rm, Rn
			var carry uint32
			if s.getT() {
				carry = 1
			}
			tmp1 := s.R[rn] + s.R[rm]
			tmp0 := s.R[rn]
			s.R[rn] = tmp1 + carry
			s.setT(tmp0 > tmp1 || tmp1 > s.R[rn])
		default:
			return fmt.Errorf("unimplemented opcode 0x%04X at PC=0x%08X", op, pc)
		}
	case 0x6:
		switch lo {
		case 0x0: // MOV.B @Rm, Rn
			b, err := s.read8(s.R[rm])
			if err != nil {
				return err
			}
			s.R[rn] = uint32(int32(int8(b)))
		case 0x1: // MOV.W @Rm, Rn
			w, err := s.read16(s.R[rm])
			if err != nil {
				return err
			}
			s.R[rn] = uint32(int32(int16(w)))
		case 0x2: // MOV.L @Rm, Rn
			v, err := s.read32(s.R[rm])
			if err != nil {
				return err
			}
			s.R[rn] = v
		case 0x3: // MOV Rm, Rn
			s.R[rn] = s.R[rm]
		case 0x4: // MOV.B @Rm+, Rn
			b, err := s.read8(s.R[rm])
			if err != nil {
				return err
			}
			s.R[rn] = uint32(int32(int8(b)))
			if rn != rm {
				s.R[rm] += 1
			}
		case 0x5: // MOV.W @Rm+, Rn
			w, err := s.read16(s.R[rm])
			if err != nil {
				return err
			}
			s.R[rn] = uint32(int32(int16(w)))
			if rn != rm {
				s.R[rm] += 2
			}
		case 0x6: // MOV.L @Rm+, Rn
			v, err := s.read32(s.R[rm])
			if err != nil {
				return err
			}
			s.R[rn] = v
			if rn != rm {
				s.R[rm] += 4
			}
		case 0x7: // NOT Rm, Rn
			s.R[rn] = ^s.R[rm]
		case 0x8: // SWAP.B Rm, Rn
			v := s.R[rm]
			s.R[rn] = (v & 0xFFFF0000) | ((v & 0xFF) << 8) | ((v >> 8) & 0xFF)
		case 0x9: // SWAP.W Rm, Rn
			v := s.R[rm]
			s.R[rn] = (v << 16) | (v >> 16)
		case 0xB: // NEG Rm, Rn
			s.R[rn] = uint32(-int32(s.R[rm]))
		case 0xC: // EXTU.B Rm, Rn
			s.R[rn] = s.R[rm] & 0xFF
		case 0xD: // EXTU.W Rm, Rn
			s.R[rn] = s.R[rm] & 0xFFFF
		case 0xE: // EXTS.B Rm, Rn
			s.R[rn] = uint32(int32(int8(s.R[rm])))
		case 0xF: // EXTS.W Rm, Rn
			s.R[rn] = uint32(int32(int16(s.R[rm])))
		default:
			return fmt.Errorf("unimplemented opcode 0x%04X at PC=0x%08X", op, pc)
		}
	case 0x8:
		switch rn {
		case 0x0: // MOV.B R0, @(disp4, Rm)
			if err := s.write8(s.R[rm]+uint32(lo), uint8(s.R[0])); err != nil {
				return err
			}
		case 0x1: // MOV.W R0, @(disp4*2, Rm)
			if err := s.write16(s.R[rm]+uint32(lo)*2, uint16(s.R[0])); err != nil {
				return err
			}
		case 0x4: // MOV.B @(disp4, Rm), R0
			b, err := s.read8(s.R[rm] + uint32(lo))
			if err != nil {
				return err
			}
			s.R[0] = uint32(int32(int8(b)))
		case 0x5: // MOV.W @(disp4*2, Rm), R0
			w, err := s.read16(s.R[rm] + uint32(lo)*2)
			if err != nil {
				return err
			}
			s.R[0] = uint32(int32(int16(w)))
		case 0x8: // CMP/EQ #imm8, R0
			s.setT(s.R[0] == uint32(int32(int8(imm8))))
		case 0x9: // BT disp8 (non-delayed)
			if s.getT() {
				nextPC = uint32(int32(pc+4) + int32(int8(imm8))*2)
			}
		case 0xB: // BF disp8 (non-delayed)
			if !s.getT() {
				nextPC = uint32(int32(pc+4) + int32(int8(imm8))*2)
			}
		case 0xD: // BT/S disp8 (delayed)
			if s.getT() {
				target := uint32(int32(pc+4) + int32(int8(imm8))*2)
				if err := s.execDelaySlot(op, pc+2); err != nil {
					return err
				}
				s.PC = target
				return nil
			}
		case 0xF: // BF/S disp8 (delayed)
			if !s.getT() {
				target := uint32(int32(pc+4) + int32(int8(imm8))*2)
				if err := s.execDelaySlot(op, pc+2); err != nil {
					return err
				}
				s.PC = target
				return nil
			}
		default:
			return fmt.Errorf("unimplemented opcode 0x%04X at PC=0x%08X", op, pc)
		}
	case 0xA: // BRA disp12 (delayed)
		target := uint32(int32(pc+4) + signExt12(op)*2)
		if err := s.execDelaySlot(op, pc+2); err != nil {
			return err
		}
		s.PC = target
		return nil
	case 0xB: // BSR disp12 (delayed)
		target := uint32(int32(pc+4) + signExt12(op)*2)
		s.PR = pc + 4
		if err := s.execDelaySlot(op, pc+2); err != nil {
			return err
		}
		s.PC = target
		return nil
	case 0xC:
		switch rn {
		case 0x3: // TRAPA #imm8
			s.trapped = true
			s.halted = true
			return nil
		case 0x7: // MOVA @(disp8, PC), R0
			s.R[0] = (pc &^ 3) + 4 + uint32(imm8)*4
		case 0x8: // TST #imm8, R0
			s.setT((s.R[0] & uint32(imm8)) == 0)
		case 0x9: // AND #imm8, R0
			s.R[0] &= uint32(imm8)
		case 0xA: // XOR #imm8, R0
			s.R[0] ^= uint32(imm8)
		case 0xB: // OR #imm8, R0
			s.R[0] |= uint32(imm8)
		default:
			return fmt.Errorf("unimplemented opcode 0x%04X at PC=0x%08X", op, pc)
		}
	case 0x0:
		switch op {
		case NopOpcode:
			// NOP
		case 0x0008: // CLRT
			s.setT(false)
		case 0x0018: // SETT
			s.setT(true)
		case 0x0019: // DIV0U
			s.SR &^= srBitM | srBitQ | srBitT
		case 0x0028: // CLRMAC
			s.MACH = 0
			s.MACL = 0
		case 0x001B: // SLEEP
			s.halted = true
			return nil
		case 0x000B: // RTS (delayed)
			target := s.PR
			if err := s.execDelaySlot(op, pc+2); err != nil {
				return err
			}
			s.PC = target
			return nil
		default:
			lo8 := op & 0xFF
			switch lo8 {
			case 0x02: // STC SR, Rn
				s.R[rn] = s.SR
			case 0x12: // STC GBR, Rn
				s.R[rn] = s.GBR
			case 0x22: // STC VBR, Rn
				s.R[rn] = s.VBR
			case 0x0A: // STS MACH, Rn
				s.R[rn] = s.MACH
			case 0x1A: // STS MACL, Rn
				s.R[rn] = s.MACL
			case 0x2A: // STS PR, Rn
				s.R[rn] = s.PR
			case 0x29: // MOVT Rn
				if s.getT() {
					s.R[rn] = 1
				} else {
					s.R[rn] = 0
				}
			case 0x03: // BSRF Rn (delayed)
				target := pc + 4 + s.R[rn]
				s.PR = pc + 4
				if err := s.execDelaySlot(op, pc+2); err != nil {
					return err
				}
				s.PC = target
				return nil
			case 0x23: // BRAF Rn (delayed)
				target := pc + 4 + s.R[rn]
				if err := s.execDelaySlot(op, pc+2); err != nil {
					return err
				}
				s.PC = target
				return nil
			default:
				switch lo {
				case 0x4: // MOV.B Rm, @(R0, Rn)
					if err := s.write8(s.R[0]+s.R[rn], uint8(s.R[rm])); err != nil {
						return err
					}
				case 0x5: // MOV.W Rm, @(R0, Rn)
					if err := s.write16(s.R[0]+s.R[rn], uint16(s.R[rm])); err != nil {
						return err
					}
				case 0x6: // MOV.L Rm, @(R0, Rn)
					if err := s.write32(s.R[0]+s.R[rn], s.R[rm]); err != nil {
						return err
					}
				case 0x7: // MUL.L Rm, Rn
					s.MACL = s.R[rn] * s.R[rm]
				case 0xC: // MOV.B @(R0, Rm), Rn
					b, err := s.read8(s.R[0] + s.R[rm])
					if err != nil {
						return err
					}
					s.R[rn] = uint32(int32(int8(b)))
				case 0xD: // MOV.W @(R0, Rm), Rn
					w, err := s.read16(s.R[0] + s.R[rm])
					if err != nil {
						return err
					}
					s.R[rn] = uint32(int32(int16(w)))
				case 0xE: // MOV.L @(R0, Rm), Rn
					v, err := s.read32(s.R[0] + s.R[rm])
					if err != nil {
						return err
					}
					s.R[rn] = v
				default:
					return fmt.Errorf("unimplemented opcode 0x%04X at PC=0x%08X", op, pc)
				}
			}
		}
	case 0x4:
		lo8 := op & 0xFF
		switch lo8 {
		case 0x00, 0x20: // SHLL, SHAL
			s.setT((s.R[rn] & 0x80000000) != 0)
			s.R[rn] <<= 1
		case 0x01: // SHLR
			s.setT((s.R[rn] & 1) != 0)
			s.R[rn] >>= 1
		case 0x21: // SHAR
			s.setT((s.R[rn] & 1) != 0)
			s.R[rn] = uint32(int32(s.R[rn]) >> 1)
		case 0x08: // SHLL2
			s.R[rn] <<= 2
		case 0x09: // SHLR2
			s.R[rn] >>= 2
		case 0x18: // SHLL8
			s.R[rn] <<= 8
		case 0x19: // SHLR8
			s.R[rn] >>= 8
		case 0x28: // SHLL16
			s.R[rn] <<= 16
		case 0x29: // SHLR16
			s.R[rn] >>= 16
		case 0x04: // ROTL
			msb := (s.R[rn] >> 31) & 1
			s.setT(msb != 0)
			s.R[rn] = (s.R[rn] << 1) | msb
		case 0x05: // ROTR
			lsb := s.R[rn] & 1
			s.setT(lsb != 0)
			s.R[rn] = (s.R[rn] >> 1) | (lsb << 31)
		case 0x24: // ROTCL
			oldT := uint32(0)
			if s.getT() {
				oldT = 1
			}
			s.setT((s.R[rn] & 0x80000000) != 0)
			s.R[rn] = (s.R[rn] << 1) | oldT
		case 0x25: // ROTCR
			oldT := uint32(0)
			if s.getT() {
				oldT = 1
			}
			s.setT((s.R[rn] & 1) != 0)
			s.R[rn] = (s.R[rn] >> 1) | (oldT << 31)
		case 0x10: // DT Rn
			s.R[rn]--
			s.setT(s.R[rn] == 0)
		case 0x11: // CMP/PZ Rn
			s.setT(int32(s.R[rn]) >= 0)
		case 0x15: // CMP/PL Rn
			s.setT(int32(s.R[rn]) > 0)
		case 0x0B: // JSR @Rn (delayed)
			target := s.R[rn]
			s.PR = pc + 4
			if err := s.execDelaySlot(op, pc+2); err != nil {
				return err
			}
			s.PC = target
			return nil
		case 0x2B: // JMP @Rn (delayed)
			target := s.R[rn]
			if err := s.execDelaySlot(op, pc+2); err != nil {
				return err
			}
			s.PC = target
			return nil
		case 0x22: // STS.L PR, @-Rn
			s.R[rn] -= 4
			if err := s.write32(s.R[rn], s.PR); err != nil {
				return err
			}
		case 0x26: // LDS.L @Rn+, PR
			v, err := s.read32(s.R[rn])
			if err != nil {
				return err
			}
			s.PR = v
			s.R[rn] += 4
		case 0x2A: // LDS Rn, PR
			s.PR = s.R[rn]
		case 0x0E: // LDC Rn, SR
			s.SR = s.R[rn] & 0x000003F3
		case 0x07: // LDC.L @Rn+, SR
			v, err := s.read32(s.R[rn])
			if err != nil {
				return err
			}
			s.SR = v & 0x000003F3
			s.R[rn] += 4
		case 0x03: // STC.L SR, @-Rn
			s.R[rn] -= 4
			if err := s.write32(s.R[rn], s.SR); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unimplemented opcode 0x%04X at PC=0x%08X", op, pc)
		}
	default:
		return fmt.Errorf("unimplemented opcode 0x%04X at PC=0x%08X", op, pc)
	}

	if !inDelaySlot {
		s.PC = nextPC
	}
	return nil
}

// execDiv1 implements the exact Hitachi SH-1/SH-2 Programming Manual DIV1 algorithm.
func (s *sh2Sim) execDiv1(rm, rn uint8) {
	oldQ := (s.SR & srBitQ) != 0
	m := (s.SR & srBitM) != 0
	q := (s.R[rn] & 0x80000000) != 0

	var t uint32
	if s.getT() {
		t = 1
	}
	s.R[rn] = (s.R[rn] << 1) | t

	tmp0 := s.R[rn]
	var tmp1 bool
	if !oldQ {
		if !m {
			s.R[rn] -= s.R[rm]
			tmp1 = s.R[rn] > tmp0
			q = q != tmp1
		} else {
			s.R[rn] += s.R[rm]
			tmp1 = s.R[rn] < tmp0
			q = q == tmp1
		}
	} else {
		if !m {
			s.R[rn] += s.R[rm]
			tmp1 = s.R[rn] < tmp0
			q = q != tmp1
		} else {
			s.R[rn] -= s.R[rm]
			tmp1 = s.R[rn] > tmp0
			q = q == tmp1
		}
	}

	if q {
		s.SR |= srBitQ
	} else {
		s.SR &^= srBitQ
	}
	s.setT(q == m)
}

func runLinkedFunc(t *testing.T, img *LinkedImage, funcName string, args ...uint32) (uint32, *sh2Sim) {
	t.Helper()
	sim := newSH2Sim(0x40000)
	sim.loadLinkedImage(img)
	addr, ok := img.Symbols[funcName]
	if !ok {
		t.Fatalf("symbol %q not found in linked image", funcName)
	}
	res, err := sim.call(addr, img.StackTop, args...)
	if err != nil {
		t.Fatalf("sim.call(%s): %v", funcName, err)
	}
	return res, sim
}

func readSDRAM32(sim *sh2Sim, addr uint32) uint32 {
	off := addr & sdramMask
	return binary.BigEndian.Uint32(sim.sdram[off : off+4])
}
