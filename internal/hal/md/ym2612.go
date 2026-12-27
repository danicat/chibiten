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

package md

import "github.com/danicat/chibiten/internal/hal/reg"

const (
	// YM2612 hardware channel and operator limits.
	YM2612Channels  = 6
	YM2612Operators = 4

	// YM2612 status busy flag (bit 7 of 0xA04000).
	YM2612BusyBit uint8 = 0x80

	// YM2612 stereo pan bits in register 0xB4 (bits 7..6).
	YM2612PanMute  uint8 = 0x00
	YM2612PanRight uint8 = 0x40
	YM2612PanLeft  uint8 = 0x80
	YM2612PanBoth  uint8 = 0xC0

	ym2612WaitLimit = 4096
	z80BusWaitLimit = 4096
)

var (
	ymBusLockDepth   uint8
	ymReg27TimerBits uint8 // shadow of YM2612 Part 1 reg 0x27 Timer A/B load & enable bits (bits 0..3)
)

// FMOperator holds the 7 YM2612 operator register fields in logical Op1..Op4 order.
type FMOperator struct {
	DT  uint8 // Detune (0..7)
	MUL uint8 // Multiplier (0..15)
	TL  uint8 // Total Level attenuation (0..127, 0=loudest)
	RS  uint8 // Rate Scaling (0..3)
	AR  uint8 // Attack Rate (0..31)
	AM  uint8 // Amplitude Modulation LFO enable (0..1)
	D1R uint8 // Decay 1 Rate (0..31)
	D2R uint8 // Decay 2 Rate / Sustain Rate (0..31)
	D1L uint8 // Decay 1 Level / Sustain Level (0..15)
	RR  uint8 // Release Rate (0..15)
	SSG uint8 // SSG-EG envelope mode (0..15)
}

// FMPatch holds a complete 4-operator YM2612 voice configuration.
type FMPatch struct {
	ALG uint8         // Algorithm (0..7)
	FB  uint8         // Op1 Feedback (0..7)
	PAN uint8         // Register 0xB4 (LR bits 7..6, AMS bits 5..4, PMS bits 2..0)
	Ops [4]FMOperator // Logical operators Op1..Op4
}

func acquireZ80Bus() {
	reg.Write16(Z80BusReq, 0x0100)
	Z80ResetRelease()
	waitZ80BusGrant()
}

func releaseZ80Bus() {
	Z80BusRelease()
}

// YM2612LockBus acquires the Z80 bus once for a batch of YM2612 writes,
// nesting safely with YM2612UnlockBus.
func YM2612LockBus() {
	if ymBusLockDepth == 0 {
		acquireZ80Bus()
	}
	ymBusLockDepth++
}

// YM2612UnlockBus releases the Z80 bus acquired by YM2612LockBus.
func YM2612UnlockBus() {
	if ymBusLockDepth == 0 {
		panic("internal/hal/md: YM2612UnlockBus without matching lock")
	}
	ymBusLockDepth--
	if ymBusLockDepth == 0 {
		releaseZ80Bus()
	}
}

// YM2612Wait polls YM2612 status bit 7 (0x80) until the chip is ready,
// failing fast if the busy bit stays set beyond the bounded poll limit.
func YM2612Wait() {
	for i := uint16(0); i < ym2612WaitLimit; i++ {
		if (reg.Read8(YM2612Addr0) & YM2612BusyBit) == 0 {
			return
		}
	}
	panic("internal/hal/md: YM2612 busy timeout")
}

func ym2612WriteRaw(addrPort, dataPort uint32, regAddr, val uint8) {
	if (reg.Read8(YM2612Addr0) & YM2612BusyBit) != 0 {
		YM2612Wait()
	}
	reg.Write8(addrPort, regAddr)
	reg.Nop()
	reg.Nop()
	reg.Write8(dataPort, val)
}

func ym2612LoadOp(addrPort, dataPort uint32, slot uint8, o *FMOperator) {
	ym2612WriteRaw(addrPort, dataPort, 0x30+slot, ((o.DT&0x07)<<4)|(o.MUL&0x0F))
	ym2612WriteRaw(addrPort, dataPort, 0x40+slot, o.TL&0x7F)
	ym2612WriteRaw(addrPort, dataPort, 0x50+slot, ((o.RS&0x03)<<6)|(o.AR&0x1F))
	ym2612WriteRaw(addrPort, dataPort, 0x60+slot, ((o.AM&0x01)<<7)|(o.D1R&0x1F))
	ym2612WriteRaw(addrPort, dataPort, 0x70+slot, o.D2R&0x1F)
	ym2612WriteRaw(addrPort, dataPort, 0x80+slot, ((o.D1L&0x0F)<<4)|(o.RR&0x0F))
	ym2612WriteRaw(addrPort, dataPort, 0x90+slot, o.SSG&0x0F)
}

// YM2612WritePart writes a register/value pair to Part 1 (part=0, 0xA04000) or Part 2 (part=1, 0xA04002).
func YM2612WritePart(part uint8, regAddr, val uint8) {
	if part > 1 {
		panic("internal/hal/md: YM2612 part must be 0 or 1")
	}
	addrPort := YM2612Addr0
	dataPort := YM2612Data0
	if part == 1 {
		addrPort = YM2612Addr1
		dataPort = YM2612Data1
	}
	if part == 0 && regAddr == 0x27 {
		ymReg27TimerBits = val & 0x0F
	}
	if ymBusLockDepth == 0 {
		acquireZ80Bus()
	}
	ym2612WriteRaw(addrPort, dataPort, regAddr, val)
	if ymBusLockDepth == 0 {
		releaseZ80Bus()
	}
}

// YM2612SetDACEnable enables or disables YM2612 Channel 6 DAC mode (Part 1 register 0x2B).
func YM2612SetDACEnable(enabled bool) {
	var val uint8
	if enabled {
		val = 0x80
	}
	YM2612WritePart(0, 0x2B, val)
}

// YM2612WriteDAC writes an unsigned 8-bit PCM sample to YM2612 Channel 6 DAC (Part 1 register 0x2A).
func YM2612WriteDAC(sample uint8) {
	YM2612WritePart(0, 0x2A, sample)
}

// YM2612LoadPatch programs all 4 operators, FB/ALG, and stereo pan/LFO for channel ch (0..5).
func YM2612LoadPatch(ch uint8, patch *FMPatch) {
	if patch == nil {
		panic("internal/hal/md: nil FMPatch")
	}
	if ch >= YM2612Channels {
		panic("internal/hal/md: YM2612 channel must be 0..5")
	}
	addrPort := YM2612Addr0
	dataPort := YM2612Data0
	chOff := ch
	if ch >= 3 {
		addrPort = YM2612Addr1
		dataPort = YM2612Data1
		chOff = ch - 3
	}
	if ymBusLockDepth == 0 {
		acquireZ80Bus()
	}
	ym2612WriteRaw(addrPort, dataPort, 0xB0+chOff, ((patch.FB&0x07)<<3)|(patch.ALG&0x07))
	ym2612WriteRaw(addrPort, dataPort, 0xB4+chOff, patch.PAN)
	// Write Op1 inline rather than passing &patch.Ops[0] as *FMOperator (zero-offset PtrAdd elision).
	o0 := &patch.Ops[0]
	ym2612WriteRaw(addrPort, dataPort, 0x30+chOff, ((o0.DT&0x07)<<4)|(o0.MUL&0x0F))
	ym2612WriteRaw(addrPort, dataPort, 0x40+chOff, o0.TL&0x7F)
	ym2612WriteRaw(addrPort, dataPort, 0x50+chOff, ((o0.RS&0x03)<<6)|(o0.AR&0x1F))
	ym2612WriteRaw(addrPort, dataPort, 0x60+chOff, ((o0.AM&0x01)<<7)|(o0.D1R&0x1F))
	ym2612WriteRaw(addrPort, dataPort, 0x70+chOff, o0.D2R&0x1F)
	ym2612WriteRaw(addrPort, dataPort, 0x80+chOff, ((o0.D1L&0x0F)<<4)|(o0.RR&0x0F))
	ym2612WriteRaw(addrPort, dataPort, 0x90+chOff, o0.SSG&0x0F)
	ym2612LoadOp(addrPort, dataPort, chOff+0x08, &patch.Ops[1])
	ym2612LoadOp(addrPort, dataPort, chOff+0x04, &patch.Ops[2])
	ym2612LoadOp(addrPort, dataPort, chOff+0x0C, &patch.Ops[3])
	if ymBusLockDepth == 0 {
		releaseZ80Bus()
	}
}

// YM2612SetFreq writes 3-bit octave block (0..7) and 11-bit fnum (0..2047) for channel ch (0..5).
// Hardware requires writing high byte (0xA4) before low byte (0xA0).
func YM2612SetFreq(ch uint8, block uint8, fnum uint16) {
	if ch >= YM2612Channels {
		panic("internal/hal/md: YM2612 channel must be 0..5")
	}
	addrPort := YM2612Addr0
	dataPort := YM2612Data0
	chOff := ch
	if ch >= 3 {
		addrPort = YM2612Addr1
		dataPort = YM2612Data1
		chOff = ch - 3
	}
	hi := ((block & 0x07) << 3) | uint8((fnum>>8)&0x07)
	lo := uint8(fnum & 0xFF)
	if ymBusLockDepth == 0 {
		acquireZ80Bus()
	}
	ym2612WriteRaw(addrPort, dataPort, 0xA4+chOff, hi)
	ym2612WriteRaw(addrPort, dataPort, 0xA0+chOff, lo)
	if ymBusLockDepth == 0 {
		releaseZ80Bus()
	}
}

// YM2612SetOpTL updates Total Level attenuation (0..127) for one logical operator (0..3) of channel ch (0..5).
func YM2612SetOpTL(ch uint8, op uint8, tl uint8) {
	if ch >= YM2612Channels {
		panic("internal/hal/md: YM2612 channel must be 0..5")
	}
	if op >= YM2612Operators {
		panic("internal/hal/md: YM2612 operator must be 0..3")
	}
	addrPort := YM2612Addr0
	dataPort := YM2612Data0
	chOff := ch
	if ch >= 3 {
		addrPort = YM2612Addr1
		dataPort = YM2612Data1
		chOff = ch - 3
	}
	slot := chOff + ((op & 1) << 3) + ((op & 2) << 1)
	if ymBusLockDepth == 0 {
		acquireZ80Bus()
	}
	ym2612WriteRaw(addrPort, dataPort, 0x40+slot, tl&0x7F)
	if ymBusLockDepth == 0 {
		releaseZ80Bus()
	}
}

// YM2612SetPan updates register 0xB4 (LR pan + AMS/PMS) for channel ch (0..5).
func YM2612SetPan(ch uint8, pan uint8) {
	if ch >= YM2612Channels {
		panic("internal/hal/md: YM2612 channel must be 0..5")
	}
	addrPort := YM2612Addr0
	dataPort := YM2612Data0
	chOff := ch
	if ch >= 3 {
		addrPort = YM2612Addr1
		dataPort = YM2612Data1
		chOff = ch - 3
	}
	if ymBusLockDepth == 0 {
		acquireZ80Bus()
	}
	ym2612WriteRaw(addrPort, dataPort, 0xB4+chOff, pan)
	if ymBusLockDepth == 0 {
		releaseZ80Bus()
	}
}

// YM2612SetLFO enables or disables the global YM2612 hardware LFO and sets its frequency (0..7).
func YM2612SetLFO(enable bool, freq uint8) {
	if freq > 7 {
		panic("internal/hal/md: YM2612 LFO freq must be 0..7")
	}
	val := freq & 0x07
	if enable {
		val |= 0x08
	}
	YM2612WritePart(0, 0x22, val)
}

// YM2612SetCh3Mode enables or disables Channel 3 Special Mode (Part 1 register 0x27)
// while preserving shadowed Timer A/B load & enable bits (bits 0..3).
func YM2612SetCh3Mode(special bool) {
	val := ymReg27TimerBits & 0x0F
	if special {
		val |= 0x40
	}
	YM2612WritePart(0, 0x27, val)
}

// YM2612SetCh3OpFreq writes 3-bit octave block (0..7) and 11-bit fnum (0..2047)
// for one logical operator (0..3) in Channel 3 Special Mode.
// Hardware requires writing the high byte before the low byte.
func YM2612SetCh3OpFreq(op uint8, block uint8, fnum uint16) {
	var hiReg, loReg uint8
	switch op {
	case 0:
		hiReg, loReg = 0xAD, 0xA9
	case 1:
		hiReg, loReg = 0xAE, 0xAA
	case 2:
		hiReg, loReg = 0xAC, 0xA8
	case 3:
		hiReg, loReg = 0xA6, 0xA2
	default:
		panic("internal/hal/md: YM2612 operator must be 0..3")
	}
	hi := ((block & 0x07) << 3) | uint8((fnum>>8)&0x07)
	lo := uint8(fnum & 0xFF)
	if ymBusLockDepth == 0 {
		acquireZ80Bus()
	}
	ym2612WriteRaw(YM2612Addr0, YM2612Data0, hiReg, hi)
	ym2612WriteRaw(YM2612Addr0, YM2612Data0, loReg, lo)
	if ymBusLockDepth == 0 {
		releaseZ80Bus()
	}
}

// YM2612KeyMask sets per-operator key-on bits (Op1..Op4 = bits 0..3 of opMask) for channel ch (0..5).
func YM2612KeyMask(ch uint8, opMask uint8) {
	if ch >= YM2612Channels {
		panic("internal/hal/md: YM2612 channel must be 0..5")
	}
	chHw := ch
	if ch >= 3 {
		chHw = ch + 1
	}
	if ymBusLockDepth == 0 {
		acquireZ80Bus()
	}
	ym2612WriteRaw(YM2612Addr0, YM2612Data0, 0x28, ((opMask&0x0F)<<4)|chHw)
	if ymBusLockDepth == 0 {
		releaseZ80Bus()
	}
}

// YM2612KeyOn keys on all four operators for channel ch (0..5).
func YM2612KeyOn(ch uint8) {
	YM2612KeyMask(ch, 0x0F)
}

// YM2612KeyOff keys off all four operators for channel ch (0..5).
func YM2612KeyOff(ch uint8) {
	YM2612KeyMask(ch, 0x00)
}

// YM2612SilenceAll resets global YM2612 modes, keys off all 6 channels,
// sets maximum attenuation (TL=127) and fast release on all 24 operators, and mutes pan.
func YM2612SilenceAll() {
	if ymBusLockDepth == 0 {
		acquireZ80Bus()
	}
	ym2612WriteRaw(YM2612Addr0, YM2612Data0, 0x22, 0x00)
	ymReg27TimerBits = 0
	ym2612WriteRaw(YM2612Addr0, YM2612Data0, 0x27, 0x00)
	ym2612WriteRaw(YM2612Addr0, YM2612Data0, 0x2B, 0x00)
	for ch := uint8(0); ch < YM2612Channels; ch++ {
		addrPort := YM2612Addr0
		dataPort := YM2612Data0
		chOff := ch
		chHw := ch
		if ch >= 3 {
			addrPort = YM2612Addr1
			dataPort = YM2612Data1
			chOff = ch - 3
			chHw = ch + 1
		}
		ym2612WriteRaw(YM2612Addr0, YM2612Data0, 0x28, chHw)
		ym2612WriteRaw(addrPort, dataPort, 0xB4+chOff, YM2612PanMute)
		for op := uint8(0); op < YM2612Operators; op++ {
			slot := chOff + ((op & 1) << 3) + ((op & 2) << 1)
			ym2612WriteRaw(addrPort, dataPort, 0x40+slot, 0x7F)
			ym2612WriteRaw(addrPort, dataPort, 0x80+slot, 0x0F)
		}
	}
	if ymBusLockDepth == 0 {
		releaseZ80Bus()
	}
}
