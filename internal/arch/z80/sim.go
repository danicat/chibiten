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

import "fmt"

// YMWriteEvent records one YM2612 data-port register write observed by Sim.
type YMWriteEvent struct {
	Part   byte
	Reg    byte
	Val    byte
	Cycles uint64 // Z80 T-states elapsed at time of write
}

// Sim is a cycle-accurate Mega Drive Z80 CPU + memory bus + YM2612 timer simulator.
// It models 8 KB Z80 RAM (0x0000..0x1FFF), YM2612 ports (0x4000..0x4003),
// 68K ROM bank shift register (0x6000), SN76489 PSG (0x7F11), and the 32 KB
// 68K ROM bank window (0x8000..0xFFFF), with official Zilog Z80 T-state timings.
type Sim struct {
	RAM     [0x2000]byte
	ROM68K  []byte
	BankReg uint16

	A, F       byte
	B, C, D, E byte
	H, L       byte
	IX, IY, SP uint16
	PC         uint16
	IFF1, IFF2 bool
	IM         byte
	Halted     bool

	Steps   uint64
	TStates uint64

	// YM2612 register, status, and optional hardware Timer A/B + busy simulation.
	YMAddr          [2]byte
	YMStatus        byte
	EnableYMTimers  bool
	YMBusyYMCycles  uint32 // YM2612 7.67 MHz cycles busy lasts after a data write (real silicon ~192)
	TimerALatch     uint16
	TimerBLatch     uint8
	TimerCtrl27     uint8
	TimerAAcc       uint32
	TimerBAcc       uint32
	TimerAOverflows uint64
	TimerBOverflows uint64
	TimerBClears    uint64
	TimerAClears    uint64
	ymBusyRem       uint32
	mclkRem         uint32

	YMWrites  []YMWriteEvent
	PSGWrites []byte
}

const (
	flagC  byte = 1 << 0
	flagN  byte = 1 << 1
	flagPV byte = 1 << 2
	flagH  byte = 1 << 4
	flagZ  byte = 1 << 6
	flagS  byte = 1 << 7
)

// NewSim initializes a Mega Drive Z80 simulator with the linked Z80 RAM binary and 68K ROM image.
func NewSim(z80Bin []byte, rom68k []byte) *Sim {
	s := &Sim{ROM68K: rom68k}
	copy(s.RAM[:], z80Bin)
	return s
}

func (s *Sim) read8(addr uint16) byte {
	switch {
	case addr < 0x2000:
		return s.RAM[addr]
	case addr >= 0x4000 && addr <= 0x4003:
		st := s.YMStatus & 0x7F
		if s.ymBusyRem > 0 {
			st |= 0x80
		}
		return st
	case addr >= 0x8000:
		off := (uint32(s.BankReg&0x1FF) << 15) | uint32(addr&0x7FFF)
		if int(off) < len(s.ROM68K) {
			return s.ROM68K[off]
		}
		return 0xFF
	default:
		return 0xFF
	}
}

func (s *Sim) write8(addr uint16, val byte) {
	switch {
	case addr < 0x2000:
		s.RAM[addr] = val
	case addr == 0x4000:
		s.YMAddr[0] = val
	case addr == 0x4001:
		reg := s.YMAddr[0]
		s.YMWrites = append(s.YMWrites, YMWriteEvent{Part: 0, Reg: reg, Val: val, Cycles: s.TStates})
		if s.YMBusyYMCycles > 0 {
			s.ymBusyRem = s.YMBusyYMCycles
		}
		switch reg {
		case 0x24:
			s.TimerALatch = (s.TimerALatch & 0x0003) | (uint16(val) << 2)
		case 0x25:
			s.TimerALatch = (s.TimerALatch & 0x03FC) | uint16(val&3)
		case 0x26:
			s.TimerBLatch = val
		case 0x27:
			if (val & 0x10) != 0 {
				if (s.YMStatus & 0x01) != 0 {
					s.TimerAClears++
				}
				s.YMStatus &^= 0x01
			}
			if (val & 0x20) != 0 {
				if (s.YMStatus & 0x02) != 0 {
					s.TimerBClears++
				}
				s.YMStatus &^= 0x02
			}
			if (s.TimerCtrl27&0x01) == 0 && (val&0x01) != 0 {
				s.TimerAAcc = 0
			}
			if (s.TimerCtrl27&0x02) == 0 && (val&0x02) != 0 {
				s.TimerBAcc = 0
			}
			s.TimerCtrl27 = val
		}
	case addr == 0x4002:
		s.YMAddr[1] = val
	case addr == 0x4003:
		s.YMWrites = append(s.YMWrites, YMWriteEvent{Part: 1, Reg: s.YMAddr[1], Val: val, Cycles: s.TStates})
		if s.YMBusyYMCycles > 0 {
			s.ymBusyRem = s.YMBusyYMCycles
		}
	case addr >= 0x6000 && addr < 0x6100:
		// 9-bit serial shift register: bit 0 shifted into MSB (bit 8).
		s.BankReg = ((s.BankReg >> 1) & 0xFF) | (uint16(val&1) << 8)
	case addr == 0x7F11:
		s.PSGWrites = append(s.PSGWrites, val)
	}
}

func (s *Sim) advanceYMClocks(tstates uint32) {
	if !s.EnableYMTimers && s.ymBusyRem == 0 {
		return
	}
	// Exact NTSC Mega Drive clock ratio: Z80 = MCLK/15, YM2612 = MCLK/7.
	mclk := s.mclkRem + tstates*15
	ymCycles := mclk / 7
	s.mclkRem = mclk % 7
	if ymCycles == 0 {
		return
	}
	if s.ymBusyRem > 0 {
		if ymCycles >= s.ymBusyRem {
			s.ymBusyRem = 0
		} else {
			s.ymBusyRem -= ymCycles
		}
	}
	if !s.EnableYMTimers {
		return
	}
	if (s.TimerCtrl27 & 0x01) != 0 {
		periodA := uint32(144) * uint32(1024-uint32(s.TimerALatch&0x3FF))
		if periodA == 0 {
			periodA = 144
		}
		s.TimerAAcc += ymCycles
		for s.TimerAAcc >= periodA {
			s.TimerAAcc -= periodA
			s.TimerAOverflows++
			if (s.TimerCtrl27 & 0x04) != 0 {
				s.YMStatus |= 0x01
			}
		}
	}
	if (s.TimerCtrl27 & 0x02) != 0 {
		periodB := uint32(2304) * uint32(256-uint32(s.TimerBLatch))
		if periodB == 0 {
			periodB = 2304
		}
		s.TimerBAcc += ymCycles
		for s.TimerBAcc >= periodB {
			s.TimerBAcc -= periodB
			s.TimerBOverflows++
			if (s.TimerCtrl27 & 0x08) != 0 {
				s.YMStatus |= 0x02
			}
		}
	}
}

func (s *Sim) read16(addr uint16) uint16 {
	return uint16(s.read8(addr)) | (uint16(s.read8(addr+1)) << 8)
}

func (s *Sim) write16(addr, val uint16) {
	s.write8(addr, byte(val))
	s.write8(addr+1, byte(val>>8))
}

func (s *Sim) push16(v uint16) {
	s.SP -= 2
	s.write16(s.SP, v)
}

func (s *Sim) pop16() uint16 {
	v := s.read16(s.SP)
	s.SP += 2
	return v
}

func (s *Sim) fetch8() byte {
	v := s.read8(s.PC)
	s.PC++
	return v
}

func (s *Sim) fetch16() uint16 {
	lo := s.fetch8()
	hi := s.fetch8()
	return uint16(lo) | (uint16(hi) << 8)
}

func parity8(v byte) byte {
	v ^= v >> 4
	v ^= v >> 2
	v ^= v >> 1
	if (v & 1) == 0 {
		return flagPV
	}
	return 0
}

func szpFlags(v byte) byte {
	var fl byte
	if v == 0 {
		fl |= flagZ
	}
	if (v & 0x80) != 0 {
		fl |= flagS
	}
	fl |= parity8(v)
	return fl
}

func (s *Sim) getR8(idx byte, idxPtr *uint16, hasDisp bool, disp int8) byte {
	switch idx {
	case 0:
		return s.B
	case 1:
		return s.C
	case 2:
		return s.D
	case 3:
		return s.E
	case 4:
		if idxPtr != nil {
			return byte(*idxPtr >> 8)
		}
		return s.H
	case 5:
		if idxPtr != nil {
			return byte(*idxPtr)
		}
		return s.L
	case 6:
		if hasDisp {
			return s.read8(uint16(int32(*idxPtr) + int32(disp)))
		}
		return s.read8((uint16(s.H) << 8) | uint16(s.L))
	default:
		return s.A
	}
}

func (s *Sim) setR8(idx byte, val byte, idxPtr *uint16, hasDisp bool, disp int8) {
	switch idx {
	case 0:
		s.B = val
	case 1:
		s.C = val
	case 2:
		s.D = val
	case 3:
		s.E = val
	case 4:
		if idxPtr != nil {
			*idxPtr = (*idxPtr & 0x00FF) | (uint16(val) << 8)
		} else {
			s.H = val
		}
	case 5:
		if idxPtr != nil {
			*idxPtr = (*idxPtr & 0xFF00) | uint16(val)
		} else {
			s.L = val
		}
	case 6:
		if hasDisp {
			s.write8(uint16(int32(*idxPtr)+int32(disp)), val)
		} else {
			s.write8((uint16(s.H)<<8)|uint16(s.L), val)
		}
	default:
		s.A = val
	}
}

func (s *Sim) getRP(p byte, idxPtr *uint16) uint16 {
	switch p {
	case 0:
		return (uint16(s.B) << 8) | uint16(s.C)
	case 1:
		return (uint16(s.D) << 8) | uint16(s.E)
	case 2:
		if idxPtr != nil {
			return *idxPtr
		}
		return (uint16(s.H) << 8) | uint16(s.L)
	default:
		return s.SP
	}
}

func (s *Sim) setRP(p byte, v uint16, idxPtr *uint16) {
	switch p {
	case 0:
		s.B, s.C = byte(v>>8), byte(v)
	case 1:
		s.D, s.E = byte(v>>8), byte(v)
	case 2:
		if idxPtr != nil {
			*idxPtr = v
		} else {
			s.H, s.L = byte(v>>8), byte(v)
		}
	default:
		s.SP = v
	}
}

func (s *Sim) getRP2(p byte, idxPtr *uint16) uint16 {
	if p == 3 {
		return (uint16(s.A) << 8) | uint16(s.F)
	}
	return s.getRP(p, idxPtr)
}

func (s *Sim) setRP2(p byte, v uint16, idxPtr *uint16) {
	if p == 3 {
		s.A, s.F = byte(v>>8), byte(v)
		return
	}
	s.setRP(p, v, idxPtr)
}

func (s *Sim) cond(cc byte) bool {
	switch cc & 7 {
	case 0:
		return (s.F & flagZ) == 0
	case 1:
		return (s.F & flagZ) != 0
	case 2:
		return (s.F & flagC) == 0
	case 3:
		return (s.F & flagC) != 0
	case 4:
		return (s.F & flagPV) == 0
	case 5:
		return (s.F & flagPV) != 0
	case 6:
		return (s.F & flagS) == 0
	default:
		return (s.F & flagS) != 0
	}
}

func (s *Sim) execALU8(op byte, v byte) {
	switch op & 7 {
	case 0: // ADD
		r := uint16(s.A) + uint16(v)
		var fl byte
		if byte(r) == 0 {
			fl |= flagZ
		}
		if (r & 0x80) != 0 {
			fl |= flagS
		}
		if r > 0xFF {
			fl |= flagC
		}
		if ((s.A^v)&0x80) == 0 && ((s.A^byte(r))&0x80) != 0 {
			fl |= flagPV
		}
		s.A = byte(r)
		s.F = fl
	case 1: // ADC
		cy := uint16(s.F & flagC)
		r := uint16(s.A) + uint16(v) + cy
		var fl byte
		if byte(r) == 0 {
			fl |= flagZ
		}
		if (r & 0x80) != 0 {
			fl |= flagS
		}
		if r > 0xFF {
			fl |= flagC
		}
		if ((s.A^v)&0x80) == 0 && ((s.A^byte(r))&0x80) != 0 {
			fl |= flagPV
		}
		s.A = byte(r)
		s.F = fl
	case 2: // SUB
		r := int(s.A) - int(v)
		fl := flagN
		if byte(r) == 0 {
			fl |= flagZ
		}
		if (r & 0x80) != 0 {
			fl |= flagS
		}
		if r < 0 {
			fl |= flagC
		}
		if ((s.A^v)&0x80) != 0 && ((s.A^byte(r))&0x80) != 0 {
			fl |= flagPV
		}
		s.A = byte(r)
		s.F = fl
	case 3: // SBC
		cy := int(s.F & flagC)
		r := int(s.A) - int(v) - cy
		fl := flagN
		if byte(r) == 0 {
			fl |= flagZ
		}
		if (r & 0x80) != 0 {
			fl |= flagS
		}
		if r < 0 {
			fl |= flagC
		}
		if ((s.A^v)&0x80) != 0 && ((s.A^byte(r))&0x80) != 0 {
			fl |= flagPV
		}
		s.A = byte(r)
		s.F = fl
	case 4: // AND
		s.A &= v
		s.F = szpFlags(s.A) | flagH
	case 5: // XOR
		s.A ^= v
		s.F = szpFlags(s.A)
	case 6: // OR
		s.A |= v
		s.F = szpFlags(s.A)
	case 7: // CP
		r := int(s.A) - int(v)
		fl := flagN
		if byte(r) == 0 {
			fl |= flagZ
		}
		if (r & 0x80) != 0 {
			fl |= flagS
		}
		if r < 0 {
			fl |= flagC
		}
		if ((s.A^v)&0x80) != 0 && ((s.A^byte(r))&0x80) != 0 {
			fl |= flagPV
		}
		s.F = fl
	}
}

func (s *Sim) execCB(cb byte, idxPtr *uint16, hasDisp bool, disp int8) uint32 {
	x, y, z := cb>>6, (cb>>3)&7, cb&7
	v := s.getR8(z, idxPtr, hasDisp, disp)
	if hasDisp {
		v = s.getR8(6, idxPtr, true, disp)
	}
	switch x {
	case 0: // rotate/shift
		var out byte
		var cy byte
		switch y {
		case 0: // RLC
			cy = (v >> 7) & 1
			out = (v << 1) | cy
		case 1: // RRC
			cy = v & 1
			out = (v >> 1) | (cy << 7)
		case 2: // RL
			cy = (v >> 7) & 1
			out = (v << 1) | (s.F & flagC)
		case 3: // RR
			cy = v & 1
			out = (v >> 1) | ((s.F & flagC) << 7)
		case 4: // SLA
			cy = (v >> 7) & 1
			out = v << 1
		case 5: // SRA
			cy = v & 1
			out = (v >> 1) | (v & 0x80)
		case 7: // SRL
			cy = v & 1
			out = v >> 1
		}
		s.F = szpFlags(out) | cy
		if hasDisp {
			s.setR8(6, out, idxPtr, true, disp)
			return 23
		}
		s.setR8(z, out, nil, false, 0)
		if z == 6 {
			return 15
		}
		return 8
	case 1: // BIT
		fl := (s.F & flagC) | flagH
		if (v & (1 << y)) == 0 {
			fl |= flagZ | flagPV
		} else if y == 7 {
			fl |= flagS
		}
		s.F = fl
		if hasDisp {
			return 20
		}
		if z == 6 {
			return 12
		}
		return 8
	case 2: // RES
		out := v &^ (1 << y)
		if hasDisp {
			s.setR8(6, out, idxPtr, true, disp)
			return 23
		}
		s.setR8(z, out, nil, false, 0)
		if z == 6 {
			return 15
		}
		return 8
	case 3: // SET
		out := v | (1 << y)
		if hasDisp {
			s.setR8(6, out, idxPtr, true, disp)
			return 23
		}
		s.setR8(z, out, nil, false, 0)
		if z == 6 {
			return 15
		}
		return 8
	}
	return 8
}

// Step executes one Z80 instruction, advances TStates and optional YM2612 clocks,
// and returns the number of Z80 T-states consumed by that instruction.
func (s *Sim) Step() (uint32, error) {
	if s.Halted {
		s.TStates += 4
		s.advanceYMClocks(4)
		return 4, nil
	}
	s.Steps++
	ts, err := s.execOp(nil)
	if err != nil {
		return 0, err
	}
	s.TStates += uint64(ts)
	s.advanceYMClocks(ts)
	return ts, nil
}

func (s *Sim) execOp(idxPtr *uint16) (uint32, error) {
	op := s.fetch8()
	if idxPtr == nil && op == 0xDD {
		return s.execOp(&s.IX)
	}
	if idxPtr == nil && op == 0xFD {
		return s.execOp(&s.IY)
	}
	if op == 0xCB {
		if idxPtr != nil {
			disp := int8(s.fetch8())
			cb := s.fetch8()
			return s.execCB(cb, idxPtr, true, disp), nil
		}
		cb := s.fetch8()
		return s.execCB(cb, nil, false, 0), nil
	}
	if op == 0xED {
		ed := s.fetch8()
		x, y, z := ed>>6, (ed>>3)&7, ed&7
		p, q := y>>1, y&1
		switch ed {
		case 0x44: // NEG
			orig := s.A
			s.A = 0
			s.execALU8(2, orig)
			return 8, nil
		case 0x4D, 0x45: // RETI / RETN
			s.PC = s.pop16()
			return 14, nil
		case 0x56: // IM 1
			s.IM = 1
			return 8, nil
		case 0xA0: // LDI
			hl := s.getRP(2, nil)
			de := s.getRP(1, nil)
			bc := s.getRP(0, nil)
			s.write8(de, s.read8(hl))
			s.setRP(2, hl+1, nil)
			s.setRP(1, de+1, nil)
			bc--
			s.setRP(0, bc, nil)
			s.F &^= flagH | flagPV | flagN
			if bc != 0 {
				s.F |= flagPV
			}
			return 16, nil
		case 0xB0: // LDIR
			var ts uint32
			for {
				hl := s.getRP(2, nil)
				de := s.getRP(1, nil)
				bc := s.getRP(0, nil)
				s.write8(de, s.read8(hl))
				s.setRP(2, hl+1, nil)
				s.setRP(1, de+1, nil)
				bc--
				s.setRP(0, bc, nil)
				if bc == 0 {
					ts += 16
					break
				}
				ts += 21
			}
			s.F &^= flagH | flagPV | flagN
			return ts, nil
		case 0xB8: // LDDR
			var ts uint32
			for {
				hl := s.getRP(2, nil)
				de := s.getRP(1, nil)
				bc := s.getRP(0, nil)
				s.write8(de, s.read8(hl))
				s.setRP(2, hl-1, nil)
				s.setRP(1, de-1, nil)
				bc--
				s.setRP(0, bc, nil)
				if bc == 0 {
					ts += 16
					break
				}
				ts += 21
			}
			s.F &^= flagH | flagPV | flagN
			return ts, nil
		}
		if x == 1 && z == 2 { // SBC/ADC HL, rr
			hl := int(s.getRP(2, nil))
			rr := int(s.getRP(p, nil))
			cy := int(s.F & flagC)
			if q == 0 { // SBC
				r := hl - rr - cy
				fl := flagN
				if uint16(r) == 0 {
					fl |= flagZ
				}
				if (r & 0x8000) != 0 {
					fl |= flagS
				}
				if r < 0 {
					fl |= flagC
				}
				s.setRP(2, uint16(r), nil)
				s.F = fl
			} else { // ADC
				r := hl + rr + cy
				var fl byte
				if uint16(r) == 0 {
					fl |= flagZ
				}
				if (r & 0x8000) != 0 {
					fl |= flagS
				}
				if r > 0xFFFF {
					fl |= flagC
				}
				s.setRP(2, uint16(r), nil)
				s.F = fl
			}
			return 15, nil
		}
		if x == 1 && z == 3 {
			addr := s.fetch16()
			if q == 0 {
				s.write16(addr, s.getRP(p, nil))
			} else {
				s.setRP(p, s.read16(addr), nil)
			}
			return 20, nil
		}
		return 0, fmt.Errorf("z80sim: unsupported ED opcode 0x%02X at PC=0x%04X", ed, s.PC-2)
	}

	x, y, z := op>>6, (op>>3)&7, op&7
	p, q := y>>1, y&1
	pfx := uint32(0)
	if idxPtr != nil {
		pfx = 4
	}

	switch x {
	case 0:
		switch z {
		case 0:
			switch y {
			case 0: // NOP
				return 4, nil
			case 2: // DJNZ
				d := int8(s.fetch8())
				s.B--
				if s.B != 0 {
					s.PC = uint16(int32(s.PC) + int32(d))
					return 13, nil
				}
				return 8, nil
			case 3: // JR
				d := int8(s.fetch8())
				s.PC = uint16(int32(s.PC) + int32(d))
				return 12, nil
			default: // JR cc
				d := int8(s.fetch8())
				if s.cond(y - 4) {
					s.PC = uint16(int32(s.PC) + int32(d))
					return 12, nil
				}
				return 7, nil
			}
		case 1:
			if q == 0 {
				s.setRP(p, s.fetch16(), idxPtr)
				return 10 + pfx, nil
			}
			a := uint32(s.getRP(2, idxPtr))
			b := uint32(s.getRP(p, idxPtr))
			r := a + b
			s.setRP(2, uint16(r), idxPtr)
			s.F = (s.F & (flagS | flagZ | flagPV))
			if r > 0xFFFF {
				s.F |= flagC
			}
			return 11 + pfx, nil
		case 2:
			switch {
			case q == 0 && p == 0:
				s.write8(s.getRP(0, nil), s.A)
				return 7, nil
			case q == 0 && p == 1:
				s.write8(s.getRP(1, nil), s.A)
				return 7, nil
			case q == 0 && p == 2:
				s.write16(s.fetch16(), s.getRP(2, idxPtr))
				return 16 + pfx, nil
			case q == 0 && p == 3:
				s.write8(s.fetch16(), s.A)
				return 13, nil
			case q == 1 && p == 0:
				s.A = s.read8(s.getRP(0, nil))
				return 7, nil
			case q == 1 && p == 1:
				s.A = s.read8(s.getRP(1, nil))
				return 7, nil
			case q == 1 && p == 2:
				s.setRP(2, s.read16(s.fetch16()), idxPtr)
				return 16 + pfx, nil
			case q == 1 && p == 3:
				s.A = s.read8(s.fetch16())
				return 13, nil
			}
		case 3:
			if q == 0 {
				s.setRP(p, s.getRP(p, idxPtr)+1, idxPtr)
			} else {
				s.setRP(p, s.getRP(p, idxPtr)-1, idxPtr)
			}
			return 6 + pfx, nil
		case 4, 5: // INC/DEC r8
			hasDisp := idxPtr != nil && y == 6
			var disp int8
			if hasDisp {
				disp = int8(s.fetch8())
			}
			v := s.getR8(y, idxPtr, hasDisp, disp)
			var out byte
			fl := s.F & flagC
			if z == 4 {
				out = v + 1
				if v == 0x7F {
					fl |= flagPV
				}
			} else {
				out = v - 1
				fl |= flagN
				if v == 0x80 {
					fl |= flagPV
				}
			}
			if out == 0 {
				fl |= flagZ
			}
			if (out & 0x80) != 0 {
				fl |= flagS
			}
			s.F = fl
			s.setR8(y, out, idxPtr, hasDisp, disp)
			if hasDisp {
				return 23, nil
			}
			if y == 6 {
				return 11, nil
			}
			return 4 + pfx, nil
		case 6: // LD r, n
			hasDisp := idxPtr != nil && y == 6
			var disp int8
			if hasDisp {
				disp = int8(s.fetch8())
			}
			imm := s.fetch8()
			s.setR8(y, imm, idxPtr, hasDisp, disp)
			if hasDisp {
				return 19, nil
			}
			if y == 6 {
				return 10, nil
			}
			return 7 + pfx, nil
		case 7:
			switch y {
			case 0: // RLCA
				cy := (s.A >> 7) & 1
				s.A = (s.A << 1) | cy
				s.F = (s.F & (flagS | flagZ | flagPV)) | cy
			case 1: // RRCA
				cy := s.A & 1
				s.A = (s.A >> 1) | (cy << 7)
				s.F = (s.F & (flagS | flagZ | flagPV)) | cy
			case 2: // RLA
				cy := (s.A >> 7) & 1
				s.A = (s.A << 1) | (s.F & flagC)
				s.F = (s.F & (flagS | flagZ | flagPV)) | cy
			case 3: // RRA
				cy := s.A & 1
				s.A = (s.A >> 1) | ((s.F & flagC) << 7)
				s.F = (s.F & (flagS | flagZ | flagPV)) | cy
			case 5: // CPL
				s.A = ^s.A
				s.F |= flagH | flagN
			case 6: // SCF
				s.F = (s.F & (flagS | flagZ | flagPV)) | flagC
			case 7: // CCF
				s.F = (s.F & (flagS | flagZ | flagPV)) | ((s.F & flagC) ^ flagC)
			}
			return 4, nil
		}

	case 1:
		if y == 6 && z == 6 {
			s.Halted = true
			return 4, nil
		}
		if idxPtr != nil && (y == 6 || z == 6) {
			disp := int8(s.fetch8())
			if y == 6 {
				v := s.getR8(z, nil, false, 0)
				s.setR8(6, v, idxPtr, true, disp)
			} else {
				v := s.getR8(6, idxPtr, true, disp)
				s.setR8(y, v, nil, false, 0)
			}
			return 19, nil
		}
		v := s.getR8(z, idxPtr, false, 0)
		s.setR8(y, v, idxPtr, false, 0)
		if y == 6 || z == 6 {
			return 7, nil
		}
		return 4 + pfx, nil

	case 2:
		hasDisp := idxPtr != nil && z == 6
		var disp int8
		if hasDisp {
			disp = int8(s.fetch8())
		}
		v := s.getR8(z, idxPtr, hasDisp, disp)
		s.execALU8(y, v)
		if hasDisp {
			return 19, nil
		}
		if z == 6 {
			return 7, nil
		}
		return 4 + pfx, nil

	case 3:
		switch z {
		case 0: // RET cc
			if s.cond(y) {
				s.PC = s.pop16()
				return 11, nil
			}
			return 5, nil
		case 1:
			if q == 0 {
				s.setRP2(p, s.pop16(), idxPtr)
				return 10 + pfx, nil
			}
			switch p {
			case 0: // RET
				s.PC = s.pop16()
				return 10, nil
			case 2: // JP (HL/IX/IY)
				s.PC = s.getRP(2, idxPtr)
				return 4 + pfx, nil
			case 3: // LD SP, HL/IX/IY
				s.SP = s.getRP(2, idxPtr)
				return 6 + pfx, nil
			default:
				return 0, fmt.Errorf("z80sim: unsupported x=3 z=1 q=1 p=%d", p)
			}
		case 2: // JP cc, nn
			addr := s.fetch16()
			if s.cond(y) {
				s.PC = addr
			}
			return 10, nil
		case 3:
			switch y {
			case 0: // JP nn
				s.PC = s.fetch16()
				return 10, nil
			case 4: // EX (SP), HL/IX/IY
				top := s.read16(s.SP)
				cur := s.getRP(2, idxPtr)
				s.write16(s.SP, cur)
				s.setRP(2, top, idxPtr)
				return 19 + pfx, nil
			case 5: // EX DE, HL
				s.D, s.H = s.H, s.D
				s.E, s.L = s.L, s.E
				return 4, nil
			case 6: // DI
				s.IFF1, s.IFF2 = false, false
				return 4, nil
			case 7: // EI
				s.IFF1, s.IFF2 = true, true
				return 4, nil
			default:
				return 0, fmt.Errorf("z80sim: unsupported x=3 z=3 y=%d", y)
			}
		case 4: // CALL cc, nn
			addr := s.fetch16()
			if s.cond(y) {
				s.push16(s.PC)
				s.PC = addr
				return 17, nil
			}
			return 10, nil
		case 5:
			if q == 0 {
				s.push16(s.getRP2(p, idxPtr))
				return 11 + pfx, nil
			}
			if p == 0 {
				addr := s.fetch16()
				s.push16(s.PC)
				s.PC = addr
				return 17, nil
			}
		case 6: // ALU A, n
			s.execALU8(y, s.fetch8())
			return 7, nil
		case 7: // RST
			s.push16(s.PC)
			s.PC = uint16(y) * 8
			return 11, nil
		}
	}
	return 4, nil
}
