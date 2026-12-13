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

package csb

import "github.com/danicat/chibiten/hw/z80"

// Track flag bits packed into chanState.flags.
const (
	flagSweeping    uint8 = 1 << 0 // active OpSweepHz linear reg sweep (delta in ch.bend)
	flagKeyedOn     uint8 = 1 << 1
	flagTied        uint8 = 1 << 2
	flagGateTicks   uint8 = 1 << 3 // 0 = gate holds OpGate %; 1 = gate holds exact ticks (OpGateTicks)
	flagPatchLoaded uint8 = 1 << 4
	flagVibModeEx   uint8 = 1 << 5 // 0 = OpVibrato triangle; 1 = OpVibratoEx raw delta
	flagPSGNoise    uint8 = 1 << 6 // PSG noise mode active
	flagSpecial     uint8 = 1 << 7 // FM3 Ch3 Special Mode or PSG LinkCh2

	sfxFMSlot    uint8 = 10
	sfxPSGSlot   uint8 = 11
	z80CallDepth uint8 = 2 // Max subroutine call nesting depth on Z80
)

// Power-of-2 rodata LUTs: [0..15] = standard NTSC A440, [16..31] = 8 MHz OPN tuning.
var (
	fmFnumTbl = [32]uint16{
		644, 682, 723, 766, 811, 859, 910, 965, 1022, 1083, 1147, 1215, 1288, 1288, 1288, 1288,
		618, 655, 694, 735, 779, 825, 874, 926, 981, 1040, 1102, 1167, 1236, 1236, 1236, 1236,
	}
	psgPerTbl = [32]uint16{
		855, 807, 762, 719, 679, 641, 605, 571, 539, 508, 480, 453, 453, 453, 453, 453,
		879, 843, 804, 739, 711, 671, 634, 600, 562, 525, 499, 468, 468, 468, 468, 468,
	}
	ch3HiRegs   = [4]uint8{0xAD, 0xAE, 0xAC, 0xA6}
	opSlotOff   = [4]uint8{0, 8, 4, 12}
	psgLatchVol = [4]uint8{0x90, 0xB0, 0xD0, 0xF0}
	// Mutable slot->hwID map: slots 0..9 fixed BGM, slots 10..11 active FM/PSG SFX hwID (0 = inactive).
	slotHW = [16]uint8{0x80, 0x81, 0x82, 0x84, 0x85, 0x86, 0x40, 0x41, 0x42, 0x43}
	// SFX lane class -> target hardware ID (all non-zero so 0 = inactive in slotHW[10..11]).
	laneHW = [8]uint8{0x85, 0x42, 0x86, 0x82, 0x42, 0, 0, 0}
)

// chanState holds 29 bytes (padded to 30 B, shift-add stride 16+8+4+2, zero mul16) of per-channel state.
// On FM channels pan holds YM 0xB4 (pan|AMS|PMS); on PSG channels pan packs (envAtten<<4)|noiseMode.
// Bit 7 of note tracks OpVibratoEx sign-flip polarity (note value occupies bits 6..0).
type chanState struct {
	pc        uint16
	freq      uint16
	bend      int16 // OpPitchBend / MacroPitch offset, or per-tick sweep delta when flagSweeping != 0
	flags     uint8
	stickyDur uint8
	gate      uint8 // OpGate % (flagGateTicks==0) or exact gate ticks (flagGateTicks==1)
	patchID   uint8
	vol       uint8
	pan       uint8
	note      uint8 // bits 6..0 = note (0..95), bit 7 = OpVibratoEx negated delta flag
	detune    int8
	trans     int8
	volOff    int8
	vibDelay  uint8
	vibRate   uint8
	vibHalf   uint8
	vibDelta  int8
	vibCnt    uint8 // combined delay + rate countdown
	vibHalfC  uint8
	macID     [2]uint8 // [0]=main macro, [1]=PSG arpeggio macro
	macTick   [2]uint8
	macIdx    [2]uint8
	arpSemi   int8
}

type callEntry struct {
	retPC  uint16
	trans  int8
	volOff int8
}

// drvState packs all zero-reset driver flags & SFX state so initDriver clears them in 9 B via MemZero.
type drvState struct {
	sfxPrio   [2]uint8
	psgSFXCls uint8
	ch3SFXDur uint8
	psgSFXDur uint8
	ch3Mode   uint8
	bgmAtten  uint8
	bgmTotAtt uint8
	fadeSpeed uint8 // 0 = fade off
	fadeCnt   uint8
	fadeAtten uint8
	status    uint8 // StatusReady | StatusBGMPlaying | StatusPaused | StatusPCMActive
}

var (
	// Bound CSB1 bank addressing & parsed header directory offsets.
	bankBaseLo   uint16
	bankBaseHi   uint16
	curBank      uint16
	romAddr      uint16
	trackStart   uint16
	songBaseLo   uint16
	songBaseHi   uint16
	curBaseLo    uint16
	curBaseHi    uint16
	resLo        uint16
	resHi        uint16
	sfxBaseLo    [2]uint16
	sfxBaseHi    [2]uint16
	tblBase      uint8 // 0 = std NTSC A440, 16 = 8 MHz OPN
	fmNoteOff    uint8 // 12 = std, 0 = OPN
	songCount    uint8
	sfxCount     uint8
	fmPatchCount uint8
	psgPatchCnt  uint8
	macroCount   uint8
	fmPatchOff   uint16
	psgPatchOff  uint16
	macroTblOff  uint16
	songDirOff   uint16
	sfxDirOff    uint16

	// Working channel copy + fast gating arrays (12 slots: 0..9 BGM, 10 FM SFX, 11 PSG SFX).
	chans     [12]chanState // 336 B BSS (28-byte shift-add stride)
	ch        chanState     // 28 B
	drv       drvState
	curSlot   uint8
	curHW     uint8
	curDur    uint8
	curGate   uint8
	freqDirty bool
	volDirty  bool
	songTickD uint8
	tickDivC  uint8
	d12Oct    uint8
	d12Rem    uint8

	// 0-arg macro & spill-avoidance scratch globals.
	macTgt uint8
	macVal int8
	volAtt uint8

	chDur  [16]uint8
	chGate [16]uint8
	chMod  [16]uint8 // bit0=TimerA vib, bit1=TimerB sweep/macro, bit2=keyedOn mirror, bits 7..6=callSP (0..2)

	// Cached FM voice TLs & carrier masks indexed by hwID&7 (0,1,2,4,5,6).
	fmOpTL    [32]uint8
	fmCarrier [8]uint8

	// BGM call stacks: 10 channels x z80CallDepth(2) = 80 B BSS.
	callStack [20]callEntry

	// Ch3 & PSG sweep SFX state.
	ch3SFXFreq  [4]uint16
	ch3SFXDelta [4]int8
	psgSFXTone  uint16
	psgSFXToneD int16
	psgSFXVol2  uint8
	psgSFXVol3  uint8
	psgSFXVol2D uint8
	psgSFXVol3D uint8

	mbTail uint8
)

func seekOff() {
	off := romAddr
	if uint8(off>>8) >= 0x80 {
		off &^= 0x8000
		resHi++
	}
	off += resLo
	if uint8(off>>8) >= 0x80 {
		off &^= 0x8000
		resHi++
	}
	romAddr = off
	if curBank != resHi {
		curBank = resHi
		z80.SetDataBank(resHi)
	}
}

func seekTable(off uint16) {
	romAddr = off
	resLo = bankBaseLo
	resHi = bankBaseHi
	seekOff()
}

func seekTrack() {
	romAddr = ch.pc
	resLo = curBaseLo
	resHi = curBaseHi
	seekOff()
	trackStart = romAddr
}

func syncPC() {
	ch.pc += (romAddr - trackStart) & 0x7FFF
	trackStart = romAddr
}

func nextROM8() uint8 {
	if uint8(romAddr>>8) < 0x80 {
		a := romAddr
		romAddr = a + 1
		return z80.ReadData8(a)
	}
	romAddr = 1
	curBank++
	z80.SetDataBank(curBank)
	return z80.ReadData8(0)
}

func nextROM16() uint16 {
	if uint8(romAddr>>8) < 0x7F {
		a := romAddr
		romAddr = a + 2
		return z80.ReadData16(a)
	}
	lo := uint16(nextROM8())
	return lo | (uint16(nextROM8()) << 8)
}

func fetchDur() uint8 {
	d := nextROM8()
	if d == 0 {
		return 1
	}
	return d
}

func readOff32() {
	resHi = nextROM16()
	resLo = nextROM16()
	romAddr = resHi
	resHi = bankBaseHi + (resLo << 1)
	resLo = bankBaseLo
	seekOff()
	resLo = romAddr
	resHi = curBank
}

func ymCh(reg, val uint8) {
	z80.YMWrite((curHW>>2)&1, reg+(curHW&3), val)
}

func ymKey(val uint8) {
	z80.YMWrite(0, 0x28, val)
}

func ym27(mask uint8) {
	z80.YMWrite(0, 0x27, drv.ch3Mode|mask)
}

func setCh3(m uint8) {
	drv.ch3Mode = m
	ym27(0x0F)
}

func clamp7(v uint8) uint8 {
	if v >= 128 {
		return 127
	}
	return v
}

func bgmRunning() bool {
	return (drv.status & (StatusBGMPlaying | StatusPaused)) == StatusBGMPlaying
}

func writePSGTone(latch uint8) {
	z80.PSGWrite(latch | (uint8(ch.freq) & 0x0F))
	z80.PSGWrite(uint8(ch.freq>>4) & 0x3F)
}

func writeCh3Op(k uint8, f uint16) {
	hi := ch3HiRegs[k&3]
	z80.YMWrite(0, hi, uint8(f>>8))
	z80.YMWrite(0, hi-4, uint8(f))
}

func setMod(bit uint8) {
	chMod[curSlot&15] |= bit
}

func div12(n uint8) {
	var o uint8
	for n >= 12 {
		n -= 12
		o++
	}
	d12Oct = o
	d12Rem = n
}

func publishStatus() {
	z80.StoreByte(MBStatus, drv.status)
}

func canWrite() bool {
	if (slotHW[sfxFMSlot]|slotHW[sfxPSGSlot]) == 0 || curSlot >= sfxFMSlot {
		return true
	}
	if curHW == slotHW[sfxFMSlot] || curHW == slotHW[sfxPSGSlot] {
		return false
	}
	return curHW != 0x43 || drv.psgSFXCls != LaneClassPSGNoise
}

func loadSlot(s uint8) {
	curSlot = s
	curHW = slotHW[s&15]
	ch = chans[s]
}

func saveSlot() {
	chans[curSlot] = ch
}

func resetMac() {
	ch.macIdx[0] = 0
	ch.macTick[0] = 0
	ch.arpSemi = 0
	ch.macIdx[1] = 0
	ch.macTick[1] = 0
	if (curHW & 0x40) != 0 {
		ch.pan &^= 0xF0
	}
}

func resetSlot(s uint8) {
	curSlot = s
	curHW = slotHW[s&15]
	ch = chanState{}
	ch.stickyDur = 1
	ch.gate = 100
	ch.vol = 120
	if (curHW & 0x40) == 0 {
		ch.pan = 0xC0
	}
	ch.macID[0] = 0xFF
	ch.macID[1] = 0xFF
	i := curSlot & 15
	chDur[i] = 1
	chGate[i] = 0
	chMod[i] = 0
}

func writeVol() {
	if !canWrite() {
		return
	}
	ev := ch.vol + uint8(ch.volOff)
	if ev >= 128 {
		ev = 127
		if ch.volOff < 0 {
			ev = 0
		}
	}
	volAtt = 127 - ev
	var gAtt uint8
	if curSlot < sfxFMSlot {
		gAtt = drv.bgmTotAtt
	}
	if (curHW & 0x40) == 0 {
		volAtt = clamp7((volAtt >> 1) + gAtt)
		cm := fmCarrier[curHW&7]
		for reg := uint8(0x40); reg < 0x50; reg += 4 {
			tl := fmOpTL[(((curHW&7)<<2)|((reg>>2)&3))&31]
			if (cm & 1) != 0 {
				tl += volAtt
				if tl >= 128 {
					tl = 127
				}
			}
			ymCh(reg, tl)
			cm >>= 1
		}
		return
	}
	if (ch.flags & flagKeyedOn) == 0 {
		return
	}
	att := (volAtt >> 3) + (gAtt >> 3) + (ch.pan >> 4)
	if att > 15 {
		att = 15
	}
	l := psgLatchVol[curHW&3]
	if (ch.flags & flagPSGNoise) != 0 {
		l = 0xF0
	}
	z80.PSGWrite(l | att)
}

func loadFMPatch() {
	if ch.patchID >= fmPatchCount {
		return
	}
	seekTable(fmPatchOff + (uint16(ch.patchID) << 5))
	for reg := uint8(0x30); reg < 0xA0; reg += 4 {
		v := nextROM8()
		if (reg & 0xF0) == 0x40 {
			fmOpTL[(((curHW&7)<<2)|((reg>>2)&3))&31] = v
			v = 0x7F
		}
		ymCh(reg, v)
	}
	ymCh(0xB0, nextROM8())
	ch.pan = (ch.pan & 0xC0) | (nextROM8() & 0x3F)
	cm := nextROM8()
	fmCarrier[curHW&7] = cm
	dm := nextROM8()
	if dm != 0xFF && ch.macID[0] == 0xFF {
		ch.macID[0] = dm
		setMod(2)
	}
	ymCh(0xB4, ch.pan)
	volDirty = true
}

func reloadPatch() {
	if (curHW & 0x40) == 0 {
		loadFMPatch()
		return
	}
	if ch.patchID >= psgPatchCnt {
		return
	}
	seekTable(psgPatchOff + (uint16(ch.patchID) << 3))
	ch.macID[0] = nextROM8()
	if pm := nextROM8(); ch.macID[0] == 0xFF {
		ch.macID[0] = pm
	}
	ch.macID[1] = nextROM8()
	ch.pan = (ch.pan & 0xF0) | (nextROM8() & 0x07)
	ch.flags = (ch.flags & 0x3F) | ((nextROM8() & 3) << 6)
	setMod(2)
	if (ch.flags & flagPSGNoise) != 0 {
		z80.PSGWrite(0xE0 | (ch.pan & 0x07))
	}
}

func keyOff() {
	ch.flags &^= flagTied
	if (ch.flags & flagKeyedOn) == 0 {
		return
	}
	ch.flags &^= flagKeyedOn
	chMod[curSlot&15] &^= 4
	if !canWrite() {
		return
	}
	if (curHW & 0x40) == 0 {
		ymKey(curHW & 7)
		return
	}
	z80.PSGWrite(psgLatchVol[curHW&3] | 0x0F)
	if (ch.flags & flagPSGNoise) != 0 {
		z80.PSGWrite(0xFF)
	}
}

func keyOn() {
	ch.flags |= flagKeyedOn
	setMod(4)
	if !canWrite() {
		return
	}
	if (curHW & 0x40) == 0 {
		ymKey(0xF0 | (curHW & 7))
		return
	}
	writeVol()
}

func writeFreq() {
	if !canWrite() {
		return
	}
	if (curHW & 0x40) == 0 {
		ymCh(0xA4, uint8(ch.freq>>8))
		ymCh(0xA0, uint8(ch.freq))
		return
	}
	if (ch.flags & flagPSGNoise) != 0 {
		z80.PSGWrite(0xE0 | (ch.pan & 0x07))
		if (ch.flags & flagSpecial) != 0 {
			writePSGTone(0xC0)
		}
		return
	}
	writePSGTone(psgLatchVol[curHW&3] &^ 0x10)
}

func fireFreq() {
	if volDirty {
		volDirty = false
		writeVol()
	}
	writeFreq()
	freqDirty = false
	keyOn()
}

func noteToFM(n, frac uint8) uint16 {
	if n >= 96 {
		n = 95
	}
	if n < fmNoteOff {
		return fmFnumTbl[(tblBase+n)&31] >> 1
	}
	div12(n - fmNoteOff)
	idx := (tblBase + d12Rem) & 31
	resLo = fmFnumTbl[idx]
	if frac != 0 {
		d := uint8(fmFnumTbl[(idx+1)&31] - resLo)
		frac <<= 2
		for frac != 0 {
			d >>= 1
			if frac >= 0x80 {
				resLo += uint16(d)
			}
			frac <<= 1
		}
	}
	return resLo | (uint16(d12Oct<<3) << 8)
}

func calcFreq() {
	resLo = uint16(ch.bend + int16(ch.detune))
	n := (ch.note & 0x7F) + uint8(ch.trans) + uint8(ch.arpSemi) + uint8((resLo<<2)>>8)
	if n >= 128 {
		n = 0
	} else if n >= 96 {
		n = 95
	}
	freqDirty = true
	if (curHW & 0x40) == 0 {
		ch.freq = noteToFM(n, uint8(resLo)&63)
		return
	}
	psgOff := fmNoteOff + 24
	if n < psgOff {
		if n < 33 {
			ch.freq = 1023
			return
		}
		ch.freq = psgPerTbl[(n-24)&31] << 1
		return
	}
	div12(n - psgOff)
	ch.freq = psgPerTbl[(tblBase+d12Rem)&31] >> d12Oct
}

func calcGate() {
	if (ch.flags & flagGateTicks) != 0 {
		if ch.gate < curDur {
			curGate = ch.gate
		}
		return
	}
	if ch.gate >= 100 || curDur <= 1 {
		return
	}
	g := curDur >> 1
	if ch.gate <= 37 {
		g = curDur >> 2
	} else if ch.gate > 62 {
		g = curDur - (curDur >> 2)
	}
	if g == 0 {
		g = 1
	}
	curGate = g
}

func triggerNote(n uint8) {
	ch.note = n
	if curHW == 0x86 && (drv.status&StatusPCMActive) != 0 && canWrite() {
		drv.status &^= StatusPCMActive
		z80.YMWrite(0, 0x2B, 0x00)
	} else if curHW == 0x82 && (ch.flags&flagSpecial) != 0 && canWrite() {
		ch.flags &^= flagSpecial
		setCh3(0x00)
	}
	resetMac()
	vc := ch.vibDelay + ch.vibRate
	if vc < ch.vibDelay {
		vc = 255
	}
	ch.vibCnt = vc
	ch.vibHalfC = ch.vibHalf
	if (ch.flags & flagVibModeEx) == 0 {
		ch.vibHalfC = 1
	}
	calcFreq()
	keyOff()
	fireFreq()
	curDur = ch.stickyDur
	calcGate()
}

func stepCh3SweepSFX() bool {
	drv.ch3SFXDur--
	if drv.ch3SFXDur == 0 {
		ymKey(0x02)
		setCh3(0x00)
		return false
	}
	for i := uint8(0); i < 4; i++ {
		k := i & 3
		resLo = ch3SFXFreq[k]
		resHi = resLo + uint16(int16(ch3SFXDelta[k]))
		if (uint8((resHi^resLo)>>8) & 0x38) == 0 {
			ch3SFXFreq[k] = resHi
		}
		writeCh3Op(k, ch3SFXFreq[k])
	}
	return true
}

func emitPSGSweep() {
	ch.freq = psgSFXTone
	writePSGTone(0xC0)
	z80.PSGWrite(0xD0 | (psgSFXVol2 >> 4))
	z80.PSGWrite(0xF0 | (psgSFXVol3 >> 4))
}

func doCh3Chord() {
	curDur = ch.stickyDur
	calcGate()
	if curHW != 0x82 || !canWrite() {
		_ = nextROM16()
		_ = nextROM16()
		return
	}
	ch.flags |= flagSpecial
	setCh3(0x40)
	ymKey(0x02)
	for i := uint8(0); i < 4; i++ {
		nv := nextROM8()
		if nv != 0xFF {
			writeCh3Op(i, noteToFM(nv+uint8(ch.trans), 0))
		}
	}
	volDirty = false
	writeVol()
	keyOn()
}

func doCall() {
	resLo = nextROM16()
	resHi = nextROM16()
	syncPC()
	s := curSlot & 15
	if s >= sfxFMSlot {
		return
	}
	m := chMod[s]
	if m >= 0x80 {
		return
	}
	chMod[s] = m + 0x40
	idx := s << 1
	if m >= 0x40 {
		idx |= 1
	}
	e := &callStack[idx]
	e.retPC = ch.pc
	e.trans = ch.trans
	e.volOff = ch.volOff
	ch.trans += int8(resHi)
	ch.volOff += int8(resHi >> 8)
	ch.pc += resLo
	seekTrack()
}

func doRet() {
	s := curSlot & 15
	if s < sfxFMSlot && chMod[s] >= 0x40 {
		m := chMod[s] - 0x40
		chMod[s] = m
		idx := s << 1
		if m >= 0x40 {
			idx |= 1
		}
		e := &callStack[idx]
		ch.pc = e.retPC
		ch.trans = e.trans
		ch.volOff = e.volOff
		seekTrack()
	}
}

func doCh3SweepSFX() {
	drv.ch3SFXDur = nextROM8() + 1
	for i := uint8(0); i < 4; i++ {
		resLo = nextROM16()
		ch3SFXFreq[i&3] = resLo
	}
	for i := uint8(0); i < 4; i++ {
		d := int8(nextROM8())
		ch3SFXDelta[i&3] = d
	}
	setCh3(0x40)
	ymKey(0x02)
	ch.vol = 127
	volDirty = false
	writeVol()
	if stepCh3SweepSFX() {
		ymKey(0xF2)
	}
	curDur = 1
}

// execOp handles contiguous opcodes OpDurExt(0x90)..OpPSGSweepSFX(0xAA).
// Opcodes that consume ticks set curDur > 0; zero-tick opcodes leave curDur == 0.
func execOp(op uint8) {
	switch op {
	case OpDurExt:
		ch.stickyDur = fetchDur()
	case OpRestExt:
		keyOff()
		curDur = fetchDur()
	case OpTieExt:
		ch.flags &^= flagTied
		curDur = fetchDur()
		calcGate()
	case OpKeyOff:
		keyOff()
	case OpSetPatch:
		p := nextROM8()
		if p != ch.patchID || (ch.flags&flagPatchLoaded) == 0 {
			ch.patchID = p
			ch.flags |= flagPatchLoaded
			if canWrite() {
				syncPC()
				reloadPatch()
				resetMac()
				seekTrack()
			}
		}
	case OpSetVol:
		ch.vol = nextROM8() & 0x7F
		volDirty = true
	case OpSetPan:
		if v := nextROM8(); (curHW & 0x40) == 0 {
			ch.pan = v
			if canWrite() {
				ymCh(0xB4, ch.pan)
			}
		}
	case OpSlide:
		ch.note = nextROM8()
		curDur = fetchDur()
		_ = nextROM8()
		calcFreq()
	case OpDetune:
		ch.detune = int8(nextROM8())
	case OpVibrato, OpVibratoEx:
		ch.flags &^= flagVibModeEx
		if op == OpVibratoEx {
			ch.flags |= flagVibModeEx
		}
		ch.vibDelay = nextROM8()
		ch.vibRate = nextROM8()
		ch.vibHalf = 2
		if (ch.flags & flagVibModeEx) != 0 {
			ch.vibHalf = nextROM8()
		}
		d := int8(nextROM8())
		if (ch.flags & flagVibModeEx) == 0 {
			d <<= 1
		}
		ch.vibDelta = d
		if d == 0 {
			ch.vibRate = 0
		} else {
			setMod(1)
		}
	case OpMacro:
		ch.macID[0] = nextROM8()
		ch.macIdx[0] = 0
		ch.macTick[0] = 0
		setMod(2)
	case OpOpWrite:
		m := nextROM8()
		r := nextROM8()
		v := nextROM8()
		if (curHW&0x40) == 0 && canWrite() {
			for i := uint8(0); i < 4; i++ {
				if (m & 1) != 0 {
					ymCh(r+opSlotOff[i&3], v)
				}
				m >>= 1
			}
		}
	case OpLFO:
		z80.YMWrite(0, 0x22, nextROM8())
	case OpCh3Chord:
		doCh3Chord()
	case OpPlayPCM:
		_ = nextROM16()
		curDur = ch.stickyDur
	case OpDACMode:
		drv.status &^= StatusPCMActive
		m := nextROM8()
		if m != 0 {
			m = 0x80
			drv.status |= StatusPCMActive
		}
		z80.YMWrite(0, 0x2B, m)
	case OpTempo:
		if tb := nextROM8(); curSlot < sfxFMSlot {
			z80.YMWrite(0, 0x26, tb)
			ym27(0x2F)
		}
	case OpCall:
		doCall()
	case OpRet:
		doRet()
	case OpGate:
		ch.gate = nextROM8()
		ch.flags &^= flagGateTicks
	case OpNoteTie:
		n := nextROM8()
		curDur = ch.stickyDur
		if (ch.flags&(flagTied|flagKeyedOn)) != (flagTied|flagKeyedOn) || n != (ch.note&0x7F) {
			triggerNote(n)
			ch.flags |= flagTied
			curGate = 0
		}
	case OpSweepHz:
		ch.freq = nextROM16()
		ch.bend = int16(nextROM16())
		curDur = fetchDur()
		swFlags := nextROM8()
		ch.flags |= flagSweeping
		if (swFlags & SweepContFlag) != 0 {
			writeFreq()
			freqDirty = false
		} else {
			setMod(2)
			resetMac()
			fireFreq()
		}
	case OpGateTicks:
		g := nextROM8()
		ch.flags &^= flagGateTicks
		if g == 0 || g == 0xFF {
			g = 100
		} else {
			ch.flags |= flagGateTicks
		}
		ch.gate = g
	case OpPitchBend:
		ch.bend = int16(nextROM16())
		calcFreq()
	case OpCh3SweepSFX:
		doCh3SweepSFX()
	case OpPSGSweepSFX:
		drv.psgSFXDur = fetchDur()
		z80.PSGWrite(0xE0 | (nextROM8() & 0x07))
		psgSFXTone = nextROM16()
		psgSFXToneD = int16(nextROM16())
		psgSFXVol2 = nextROM8()
		psgSFXVol3 = nextROM8()
		psgSFXVol2D = nextROM8()
		psgSFXVol3D = nextROM8()
		drv.psgSFXCls = LaneClassPSGNoise
		emitPSGSweep()
		curDur = 1
	}
}

func stepTrack() {
	freqDirty = false
	volDirty = false
	curDur = 0
	curGate = 0
	if (ch.flags & flagSweeping) != 0 {
		ch.flags &^= flagSweeping
		ch.bend = 0
	}
	seekTrack()
	for guard := uint8(64); guard != 0; guard-- {
		op := nextROM8()
		if op <= OpNoteMax {
			triggerNote(op)
			break
		}
		if op <= OpRestMax {
			keyOff()
			curDur = op - (OpRestMin - 1)
			break
		}
		if op <= OpDurMax {
			ch.stickyDur = op - (OpDurMin - 1)
			continue
		}
		if op == OpLoop {
			resLo = nextROM16()
			syncPC()
			ch.pc += resLo
			seekTrack()
			continue
		}
		if op == OpEnd {
			keyOff()
			break
		}
		execOp(op)
		if curDur != 0 {
			break
		}
	}
	syncPC()
	if volDirty {
		writeVol()
	}
	if freqDirty {
		writeFreq()
	}
	s := curSlot & 15
	chDur[s] = curDur
	chGate[s] = curGate
}

func stepMacro(k uint8) bool {
	k &= 1
	id := ch.macID[k]
	if id >= macroCount || ch.macIdx[k] == 0xFF {
		return false
	}
	if ch.macTick[k] > 0 {
		ch.macTick[k]--
		return false
	}
	seekTable(macroTblOff + (uint16(id) << 1))
	seekTable(nextROM16())
	macTgt = nextROM8()
	t := nextROM8()
	if t != 0 {
		t--
	}
	ch.macTick[k] = t
	macVal = int8(nextROM8()) // temp loopPt
	nSteps := nextROM8()
	if nSteps == 0 {
		return false
	}
	idx := ch.macIdx[k]
	resLo = uint16(idx)
	if idx+1 < nSteps {
		idx++
	} else if uint8(macVal) < nSteps {
		idx = uint8(macVal)
	} else {
		idx = 0xFF
	}
	ch.macIdx[k] = idx
	resHi = curBank
	seekOff()
	macVal = int8(nextROM8())
	return true
}

func applyMacro() {
	if !canWrite() {
		return
	}
	v := macVal
	if macTgt == MacroPSGVol {
		if v < 0 {
			v = 0
		}
		u := uint8(v)
		if u > 15 {
			u = 15
		}
		ch.pan = (ch.pan & 0x0F) | ((15 - u) << 4)
		writeVol()
		return
	}
	if macTgt == MacroPitch {
		ch.flags &^= flagSweeping
		ch.bend = int16(v) << 2
		calcFreq()
		return
	}
	if (curHW & 0x40) != 0 {
		return
	}
	if macTgt < MacroModTL {
		ymCh(0x40+opSlotOff[macTgt&3], uint8(v)&0x7F)
	} else if macTgt == MacroModTL {
		macVal = int8(uint8(v) & 0x7F)
		cm := fmCarrier[curHW&7]
		for reg := uint8(0x40); reg < 0x50; reg += 4 {
			if (cm & 1) == 0 {
				ymCh(reg, uint8(macVal))
			}
			cm >>= 1
		}
	} else if macTgt == MacroCarrier {
		if v < 0 {
			v = 0
		}
		ch.vol = 127 - uint8(v)
		writeVol()
	}
}

func stepTickMod() {
	if (ch.flags & flagKeyedOn) == 0 {
		return
	}
	if (ch.flags & flagSweeping) != 0 {
		ch.freq += uint16(ch.bend)
		freqDirty = true
	}
	if stepMacro(1) {
		ch.arpSemi = macVal
		calcFreq()
	}
	if stepMacro(0) {
		applyMacro()
	}
}

func stepVib() {
	if (ch.flags&flagKeyedOn) == 0 || ch.vibRate == 0 {
		return
	}
	ch.vibCnt--
	if ch.vibCnt != 0 {
		return
	}
	ch.vibCnt = ch.vibRate
	d := ch.vibDelta
	if (ch.note & 0x80) != 0 {
		d = -d
	}
	if ch.vibHalf != 0xFF {
		ch.vibHalfC--
		if ch.vibHalfC == 0 {
			ch.vibHalfC = (ch.vibHalf >> 1) + 1
			ch.note ^= 0x80
		}
	}
	resLo = ch.freq + uint16(int16(d))
	lim := uint8(0x40)
	if (curHW & 0x40) != 0 {
		lim = 4
	}
	if resLo != 0 && uint8(resLo>>8) < lim {
		ch.freq = resLo
		writeFreq()
	}
}

func stepChan(s uint8) {
	i := s & 15
	d := chDur[i] - 1
	chDur[i] = d
	curGate = chGate[i]
	if curGate != 0 {
		curGate--
		chGate[i] = curGate
		if curGate == 0 && d != 0 {
			loadSlot(i)
			if (ch.flags & flagTied) == 0 {
				keyOff()
				saveSlot()
				return
			}
		}
	}
	if d == 0 {
		loadSlot(i)
		stepTrack()
	} else {
		if (chMod[i]&6) != 6 && i < sfxFMSlot {
			return
		}
		loadSlot(i)
		freqDirty = false
		stepTickMod()
		if i >= sfxFMSlot {
			stepVib()
		}
		if freqDirty {
			writeFreq()
		}
	}
	saveSlot()
}

func releaseSFX(k uint8) {
	k &= 1
	drv.sfxPrio[k] = 0
	slot := (sfxFMSlot + k) & 15
	hw := slotHW[slot]
	if hw == 0 {
		return
	}
	slotHW[slot] = 0
	chDur[slot] = 0
	if (hw & 0x40) == 0 {
		ymKey(hw & 7)
		if hw == 0x82 {
			drv.ch3SFXDur = 0
			setCh3(0x00)
		}
	} else {
		if drv.psgSFXCls == LaneClassPSGNoise {
			z80.PSGWrite(0xFF)
		}
		drv.psgSFXDur = 0
		drv.psgSFXCls = 0
		z80.PSGWrite(0xDF)
	}
	b := hw & 7
	if hw == 0x42 {
		b = 8
	} else if b >= 4 {
		b--
	}
	if bgmRunning() && chDur[b&15] != 0 {
		loadSlot(b)
		if (ch.flags & flagPatchLoaded) != 0 {
			reloadPatch()
			writeVol()
			saveSlot()
		}
	}
}

func startSFX(sfxID uint8) {
	if sfxID >= sfxCount {
		return
	}
	seekTable(sfxDirOff + (uint16(sfxID) << 3))
	prio := nextROM8()
	laneCnt := nextROM8()
	_ = nextROM16()
	readOff32()
	curBaseLo = resLo
	curBaseHi = resHi
	for li := uint8(0); li < laneCnt; li++ {
		ch.pc = uint16(li) << 2
		seekTrack()
		cls := uint8(nextROM16()) & 7
		rel := nextROM16()
		hw := laneHW[cls]
		k := (hw >> 6) & 1
		if prio < drv.sfxPrio[k] {
			continue
		}
		releaseSFX(k)
		slot := (sfxFMSlot + k) & 15
		slotHW[slot] = hw
		drv.sfxPrio[k] = prio
		sfxBaseLo[k] = curBaseLo
		sfxBaseHi[k] = curBaseHi
		if k == 0 {
			ymKey(hw & 7)
		} else {
			drv.psgSFXCls = cls
			z80.PSGWrite(0xDF)
			z80.PSGWrite(0xFF)
		}
		resetSlot(slot)
		ch.pc = rel
		stepTrack()
		saveSlot()
		if curDur == 0 {
			releaseSFX(k)
		}
	}
}

func stepSFX(k uint8) {
	k &= 1
	slot := (sfxFMSlot + k) & 15
	curBaseLo = sfxBaseLo[k]
	curBaseHi = sfxBaseHi[k]
	if k == 0 {
		if drv.ch3SFXDur != 0 && stepCh3SweepSFX() {
			return
		}
	} else if drv.psgSFXDur != 0 {
		drv.psgSFXDur--
		if drv.psgSFXDur != 0 {
			psgSFXTone += uint16(psgSFXToneD)
			psgSFXVol2 += psgSFXVol2D
			psgSFXVol3 += psgSFXVol3D
			emitPSGSweep()
			return
		}
	}
	stepChan(slot)
	if chDur[slot] == 0 {
		releaseSFX(k)
	}
}

func silenceBGM() {
	if slotHW[sfxFMSlot] != 0x82 {
		setCh3(0x00)
	}
	for s := uint8(0); s < ChannelCount; s++ {
		curSlot = s
		curHW = slotHW[s&15]
		if !canWrite() {
			continue
		}
		if (curHW & 0x40) != 0 {
			z80.PSGWrite(psgLatchVol[curHW&3] | 0x0F)
			continue
		}
		ymKey(curHW & 7)
		for r := uint8(0x40); r < 0x50; r += 4 {
			ymCh(r, 0x7F)
		}
	}
}

func clearBGM() {
	silenceBGM()
	z80.YMWrite(0, 0x2B, 0x00)
	drv.fadeAtten = 0
	drv.fadeSpeed = 0
	drv.bgmTotAtt = drv.bgmAtten
	drv.status &^= StatusBGMPlaying | StatusPaused | StatusPCMActive
	publishStatus()
}

func clearSFX() {
	releaseSFX(0)
	releaseSFX(1)
}

func startBGM(songID uint8) {
	if songID >= songCount {
		return
	}
	clearBGM()
	seekTable(songDirOff + (uint16(songID) << 2))
	readOff32()
	songBaseLo = resLo
	songBaseHi = resHi
	z80.YMWrite(0, 0x26, uint8(nextROM16()>>8))
	_ = nextROM16()
	defDur := uint8(nextROM16()) >> 2
	if defDur == 0 {
		defDur = 1
	}
	z80.YMWrite(0, 0x22, nextROM8())
	songTickD = fetchDur()
	tickDivC = 1
	_ = nextROM16()
	for s := uint8(0); s < ChannelCount; s++ {
		chDur[s&15] = 0
		resLo = nextROM16()
		if resLo != 0 {
			resetSlot(s)
			ch.pc = resLo
			ch.stickyDur = defDur
			ch.vol = 112
			saveSlot()
		}
	}
	drv.status |= StatusBGMPlaying
	ym27(0x2F)
	publishStatus()
}

func refreshBGMVol() {
	drv.bgmTotAtt = clamp7(drv.bgmAtten + drv.fadeAtten)
	for s := uint8(0); s < ChannelCount; s++ {
		if chDur[s&15] != 0 {
			loadSlot(s)
			writeVol()
		}
	}
}

func resumeBGM() {
	if (drv.status & (StatusBGMPlaying | StatusPaused)) != (StatusBGMPlaying | StatusPaused) {
		return
	}
	drv.status &^= StatusPaused
	for s := uint8(0); s < ChannelCount; s++ {
		if chDur[s&15] == 0 {
			continue
		}
		loadSlot(s)
		if canWrite() && (ch.flags&flagPatchLoaded) != 0 {
			reloadPatch()
			if (ch.flags & flagKeyedOn) != 0 {
				fireFreq()
			}
		}
	}
	publishStatus()
}

func initDriver() {
	drv = drvState{}
	clearBGM()
	clearSFX()
	bankBaseLo = z80.BoundDataOffset()
	bankBaseHi = z80.BoundDataBank()
	curBank = 0xFFFF
	seekTable(0)
	if nextROM16() != 0x5343 || nextROM16() != 0x3142 {
		return
	}
	tblBase = 0
	fmNoteOff = 12
	if (nextROM8() & FlagOPN8MHz) != 0 {
		tblBase = 16
		fmNoteOff = 0
	}
	songCount = nextROM8()
	sfxCount = nextROM8()
	fmPatchCount = nextROM8()
	psgPatchCnt = nextROM8()
	macroCount = nextROM8()
	_ = nextROM16()
	fmPatchOff = nextROM16()
	psgPatchOff = nextROM16()
	macroTblOff = nextROM16()
	songDirOff = nextROM16()
	sfxDirOff = nextROM16()
	z80.YMWrite(0, 0x22, 0x00)
	z80.YMWrite(0, 0x25, 0x02)
	z80.YMWrite(0, 0x24, 0x18)
	z80.YMWrite(0, 0x26, 200)
	ym27(0x3F)
	drv.status = StatusReady
	publishStatus()
}

func drainCommands() {
	for {
		if mbTail == (z80.LoadByte(MBHead) & 7) {
			return
		}
		slot := MBQueueBase + (mbTail << 2)
		cmd := z80.LoadByte(slot)
		arg0 := z80.LoadByte(slot + 1)
		if (drv.status&StatusReady) != 0 || cmd == CmdInit {
			switch cmd {
			case CmdInit:
				initDriver()
			case CmdPlayBGM:
				startBGM(arg0)
			case CmdStopBGM:
				clearBGM()
				if arg0 != 0 {
					clearSFX()
				}
			case CmdFadeBGM:
				if (drv.status & StatusBGMPlaying) != 0 {
					if arg0 == 0 {
						arg0 = 2
					}
					drv.fadeSpeed = arg0
					drv.fadeCnt = arg0
				}
			case CmdPauseBGM:
				if bgmRunning() {
					silenceBGM()
					drv.status |= StatusPaused
					publishStatus()
				}
			case CmdResumeBGM:
				resumeBGM()
			case CmdSetBGMVolume:
				drv.bgmAtten = clamp7(arg0)
				if bgmRunning() {
					refreshBGMVol()
				}
			case CmdPlaySFX:
				startSFX(arg0)
			}
		}
		mbTail = (mbTail + 1) & 7
		z80.StoreByte(MBTail, mbTail)
	}
}

func tickTimerB() {
	if bgmRunning() {
		tickDivC--
		if tickDivC == 0 {
			tickDivC = songTickD
			curBaseLo = songBaseLo
			curBaseHi = songBaseHi
			any := false
			for s := uint8(0); s < ChannelCount; s++ {
				if chDur[s&15] != 0 {
					any = true
					stepChan(s)
				}
			}
			if !any {
				drv.status &^= StatusBGMPlaying
				publishStatus()
			}
		}
	}
	ym27(0x2F)
}

func tickTimerA() {
	if bgmRunning() {
		for s := uint8(0); s < ChannelCount; s++ {
			i := s & 15
			if chDur[i] != 0 && (chMod[i]&5) == 5 {
				loadSlot(i)
				stepVib()
				saveSlot()
			}
		}
		if drv.fadeSpeed != 0 {
			drv.fadeCnt--
			if drv.fadeCnt == 0 {
				drv.fadeCnt = drv.fadeSpeed
				if drv.fadeAtten < 127 {
					drv.fadeAtten++
					refreshBGMVol()
				} else {
					clearBGM()
				}
			}
		}
	}
	if slotHW[sfxFMSlot] != 0 {
		stepSFX(0)
	}
	if slotHW[sfxPSGSlot] != 0 {
		stepSFX(1)
	}
	ym27(0x1F)
}

// PollOnce executes one iteration of the CSB Z80 sound driver loop.
func PollOnce() {
	drainCommands()
	if (drv.status & StatusReady) == 0 {
		return
	}
	st := z80.YMStatus()
	if (st & 0x02) != 0 {
		tickTimerB()
	}
	if (st & 0x01) != 0 {
		tickTimerA()
	}
}

// MainLoop is the Z80 entry loop launched via z80.Launch(csb.MainLoop).
func MainLoop() {
	z80.DisableIRQ()
	mbTail = z80.LoadByte(MBTail) & 7
	drv.status = 0
	for z80.Running() {
		PollOnce()
	}
}
