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

package z80sram

import "github.com/danicat/chibiten/hw/z80"

// Standard NTSC A440 frequency lookup tables (12 semitones: C..B) and channel maps.
var (
	fmFnumTbl = [12]uint16{
		644, 682, 723, 766, 811, 859, 910, 965, 1022, 1083, 1147, 1215,
	}
	psgPerTbl = [12]uint16{
		855, 807, 762, 719, 679, 641, 605, 571, 539, 508, 480, 453,
	}
	algCarrier = [8]uint8{0x08, 0x08, 0x08, 0x08, 0x0C, 0x0E, 0x0E, 0x0F}
	// Bit 7=0: FM (bit2=part, bits1..0=hwCh, bits2..0=keyOnCh).
	// Bit 7=1: PSG (bits1..0=psgCh 0..3).
	slotHWMap = [12]uint8{0x00, 0x01, 0x02, 0x04, 0x05, 0x06, 0x80, 0x81, 0x82, 0x83, 0x06, 0x82}
)

// chState is exactly 16 bytes (power-of-2 shift <<4, zero mul16 on Z80).
type chState struct {
	pc     uint16
	retPC  uint16
	freq   uint16
	dur    uint8
	sticky uint8
	patch  uint8
	vol    uint8
	pan    uint8
	detune int8
	sweep  int8
	env    uint8
	envCnt uint8
	envVol uint8
}

var (
	// 12 channel slots: 0..5 FM BGM, 6..9 PSG BGM, 10 FM SFX, 11 PSG SFX (192 B BSS).
	chans [12]chState
	ch    chState // active working channel copy (direct Z80 addressing)

	// Parsed Z8SR bank header directory (all offsets relative to BankBase).
	bankValid   uint8
	patchCount  uint8
	songCount   uint8
	sfxCount    uint8
	patchTblOff uint16
	songDirOff  uint16
	sfxDirOff   uint16

	// Sequencer, SFX, and 0-arg scratch globals.
	tickDiv     uint8
	tickCnt     uint8
	sfxFMPrio   uint8
	sfxPSGPrio  uint8
	sfxPSGNoise uint8
	curSlot     uint8
	curHW       uint8
	curPart     uint8
	curCh       uint8
	curStolen   uint8
	d12Oct      uint8
	d12Rem      uint8
)

func next8() uint8 {
	v := readBank8(ch.pc)
	ch.pc++
	return v
}

func next16() uint16 {
	v := readBank16(ch.pc)
	ch.pc += 2
	return v
}

func div12(note uint8) {
	oct := uint8(0)
	rem := note
	for rem >= 12 {
		rem -= 12
		oct++
	}
	d12Oct = oct
	d12Rem = rem
}

func ymWriteCur(regBase, val uint8) {
	z80.YMWrite(curPart, regBase+curCh, val)
}

func psgSetVol(psgCh, atten uint8) {
	z80.PSGWrite(0x90 | (psgCh << 5) | (atten & 0x0F))
}

func silenceCur() {
	if (curHW & 0x80) == 0 {
		z80.YMWrite(0, 0x28, curHW)
	} else {
		psgSetVol(curCh, 15)
	}
}

func silenceAllHW() {
	for i := uint8(0); i < SlotBGMCount; i++ {
		curHW = slotHWMap[i]
		curCh = curHW & 3
		silenceCur()
	}
}

func applyFMVol() {
	if ch.patch >= patchCount {
		return
	}
	off := patchTblOff + (uint16(ch.patch) << 5)
	mask := algCarrier[readBank8(off+28)&7]
	tlOff := off + 4
	regAddr := uint8(0x40)
	bit := uint8(1)
	for op := uint8(0); op < 4; op++ {
		tl := readBank8(tlOff) & 0x7F
		tlOff++
		if (mask & bit) != 0 {
			tl += ch.vol
			if tl > 127 {
				tl = 127
			}
		}
		ymWriteCur(regAddr, tl)
		regAddr += 4
		bit <<= 1
	}
}

func loadFMPatch() {
	if ch.patch >= patchCount {
		return
	}
	off := patchTblOff + (uint16(ch.patch) << 5)
	z80.YMWrite(0, 0x28, curHW)
	regAddr := uint8(0x30)
	for i := uint8(0); i < 28; i++ {
		ymWriteCur(regAddr, readBank8(off))
		off++
		regAddr += 4
	}
	ymWriteCur(0xB0, readBank8(off))
	pan := ch.pan
	if pan == 0 {
		pan = readBank8(off + 1)
	}
	if pan == 0 {
		pan = 0xC0
	}
	ymWriteCur(0xB4, pan)
	applyFMVol()
}

func writeFMFreq() {
	ymWriteCur(0xA4, uint8(ch.freq>>8))
	ymWriteCur(0xA0, uint8(ch.freq))
}

func writePSGTone() {
	per := ch.freq
	z80.PSGWrite(0x80 | (curCh << 5) | uint8(per&0x0F))
	z80.PSGWrite(uint8((per >> 4) & 0x3F))
}

func updateStatus() {
	st := uint8(0)
	if bankValid != 0 {
		st |= StatusReady
	}
	for i := uint8(0); i < SlotBGMCount; i++ {
		if chans[i].pc != 0 {
			st |= StatusSongPlaying
			break
		}
	}
	if chans[SlotSFXFM].pc != 0 || chans[SlotSFXPSG].pc != 0 {
		st |= StatusSFXPlaying
	}
	z80.StoreByte(MBStatus, st)
}

func startTimerB(reload uint8) {
	z80.YMWrite(0, 0x26, reload)
	z80.YMWrite(0, 0x27, 0x2A)
}

func stopAll() {
	for i := uint8(0); i < SlotCount; i++ {
		chans[i].pc = 0
	}
	sfxFMPrio = 0
	sfxPSGPrio = 0
	sfxPSGNoise = 0
	silenceAllHW()
	updateStatus()
}

func initBank() {
	tickDiv = 1
	tickCnt = 0
	stopAll()
	z80.YMWrite(0, 0x2B, 0x00)
	z80.YMWrite(0, 0x22, 0x00)

	ch.pc = 0
	if next8() == BankMagic0 && next8() == BankMagic1 &&
		next8() == BankMagic2 && next8() == BankMagic3 &&
		next8() == BankVersion {
		bankValid = 1
		patchCount = next8()
		songCount = next8()
		sfxCount = next8()
		patchTblOff = next16()
		songDirOff = next16()
		sfxDirOff = next16()
		startTimerB(DefaultTimerBReload)
	} else {
		bankValid = 0
	}
	updateStatus()
}

func stopSong() {
	for i := uint8(0); i < SlotBGMCount; i++ {
		chans[i].pc = 0
		curHW = slotHWMap[i]
		curCh = curHW & 3
		if (i == 5 && chans[SlotSFXFM].pc != 0) ||
			(chans[SlotSFXPSG].pc != 0 && i == 8+sfxPSGNoise) {
			continue
		}
		silenceCur()
	}
	updateStatus()
}

func initSlot(slot uint8, pc uint16) {
	ch = chState{}
	ch.pc = pc
	ch.dur = 1
	ch.sticky = 6
	ch.pan = 0xC0
	chans[slot] = ch
}

func playSong(songID uint8) {
	if bankValid == 0 || songID >= songCount {
		return
	}
	stopSong()
	hdrOff := readBank16(songDirOff + (uint16(songID) << 1))
	tb := readBank8(hdrOff)
	if tb == 0 {
		tb = DefaultTimerBReload
	}
	div := readBank8(hdrOff + 1)
	if div == 0 {
		div = 1
	}
	tickDiv = div
	tickCnt = 0
	startTimerB(tb)

	off := hdrOff + 2
	for i := uint8(0); i < SlotBGMCount; i++ {
		trk := readBank16(off)
		off += 2
		if trk != 0 {
			initSlot(i, trk)
		}
	}
	updateStatus()
}

func playSFX(sfxID uint8) {
	if bankValid == 0 || sfxID >= sfxCount {
		return
	}
	ch.pc = readBank16(sfxDirOff + (uint16(sfxID) << 1))
	prio := next8()
	flags := next8()
	fmOff := next16()
	psgOff := next16()

	if (flags&SFXFlagFM) != 0 && fmOff != 0 && (chans[SlotSFXFM].pc == 0 || prio >= sfxFMPrio) {
		initSlot(SlotSFXFM, fmOff)
		sfxFMPrio = prio
		z80.YMWrite(0, 0x28, 0x06)
	}
	if (flags&SFXFlagPSG) != 0 && psgOff != 0 && (chans[SlotSFXPSG].pc == 0 || prio >= sfxPSGPrio) {
		if chans[SlotSFXPSG].pc != 0 {
			psgSetVol(2+sfxPSGNoise, 15)
		}
		initSlot(SlotSFXPSG, psgOff)
		sfxPSGPrio = prio
		sfxPSGNoise = (flags >> 2) & 1
		psgSetVol(2+sfxPSGNoise, 15)
	}
	updateStatus()
}

func stepHold() {
	if curStolen != 0 {
		return
	}
	if ch.sweep != 0 {
		delta := uint16(int16(ch.sweep))
		if (curHW & 0x80) == 0 {
			ch.freq = (ch.freq & 0x3800) | ((ch.freq + delta) & 0x07FF)
			writeFMFreq()
		} else if curCh < 3 {
			ch.freq = (ch.freq + delta) & 0x03FF
			writePSGTone()
		}
	}
	if (curHW&0x80) != 0 && ch.env != 0 {
		ch.envCnt++
		if ch.envCnt >= ch.env {
			ch.envCnt = 0
			if ch.envVol < 15 {
				ch.envVol++
				psgSetVol(curCh, ch.envVol)
			}
		}
	}
}

func triggerNote(note uint8) {
	ch.dur = ch.sticky
	if curStolen != 0 {
		return
	}
	delta := uint16(int16(ch.detune))
	if (curHW & 0x80) == 0 {
		z80.YMWrite(0, 0x28, curHW)
		div12(note)
		ch.freq = (uint16(d12Oct&7) << 11) | ((fmFnumTbl[d12Rem] + delta) & 0x07FF)
		writeFMFreq()
		z80.YMWrite(0, 0x28, 0xF0|curHW)
		return
	}
	if curCh == 3 {
		z80.PSGWrite(0xE0 | (note & 7))
	} else {
		div12(note)
		per := psgPerTbl[d12Rem]
		if d12Oct > 3 {
			per >>= (d12Oct - 3)
		}
		ch.freq = (per + delta) & 0x03FF
		writePSGTone()
	}
	ch.envCnt = 0
	ch.envVol = ch.vol & 0x0F
	psgSetVol(curCh, ch.envVol)
}

func endChannel() {
	ch.pc = 0
	ch.dur = 0
	if curStolen == 0 {
		silenceCur()
	}
	if curSlot == SlotSFXFM {
		sfxFMPrio = 0
		chans[SlotSFXFM] = ch
		if chans[5].pc != 0 {
			ch = chans[5]
			loadFMPatch()
			ch = chans[SlotSFXFM]
		}
	} else if curSlot == SlotSFXPSG {
		sfxPSGPrio = 0
	}
}

func stepChannel(slot uint8) {
	ch = chans[slot]
	if ch.pc == 0 {
		return
	}
	curSlot = slot
	curHW = slotHWMap[slot]
	if slot == SlotSFXPSG {
		curHW = 0x82 + sfxPSGNoise
	}
	curPart = (curHW >> 2) & 1
	curCh = curHW & 3
	curStolen = 0
	if (slot == 5 && chans[SlotSFXFM].pc != 0) ||
		(chans[SlotSFXPSG].pc != 0 && slot == 8+sfxPSGNoise) {
		curStolen = 1
	}

	if ch.dur > 1 {
		ch.dur--
		stepHold()
		chans[slot] = ch
		return
	}

	done := uint8(0)
	for guard := uint8(0); guard < 32 && done == 0; guard++ {
		op := next8()
		if op < OpDurShortBase {
			triggerNote(op)
			break
		}
		if op < 0x80 {
			ch.sticky = (op - OpDurShortBase) + 1
			continue
		}
		switch op {
		case OpRest:
			ch.dur = ch.sticky
			if curStolen == 0 {
				silenceCur()
			}
			done = 1
		case OpTie:
			ch.dur = ch.sticky
			done = 1
		case OpEndTrack:
			endChannel()
			chans[slot] = ch
			updateStatus()
			return
		case OpDurLong:
			ch.sticky = next8()
		case OpPatch:
			ch.patch = next8()
			if (curHW&0x80) == 0 && curStolen == 0 {
				loadFMPatch()
			}
		case OpVol:
			ch.vol = next8()
			if curStolen == 0 {
				if (curHW & 0x80) == 0 {
					applyFMVol()
				} else {
					ch.envVol = ch.vol & 0x0F
					psgSetVol(curCh, ch.envVol)
				}
			}
		case OpPan:
			ch.pan = next8()
			if (curHW&0x80) == 0 && curStolen == 0 {
				ymWriteCur(0xB4, ch.pan)
			}
		case OpDetune:
			ch.detune = int8(next8())
		case OpJump:
			ch.pc = next16()
		case OpCall:
			target := next16()
			ch.retPC = ch.pc
			ch.pc = target
		case OpRet:
			if ch.retPC != 0 {
				ch.pc = ch.retPC
				ch.retPC = 0
			}
		case OpPSGEnv:
			ch.env = next8()
		case OpSweep:
			ch.sweep = int8(next8())
		}
	}
	chans[slot] = ch
}

func drainMailbox() {
	tail := z80.LoadByte(MBTail) & 7
	for {
		head := z80.LoadByte(MBHead) & 7
		if tail == head {
			return
		}
		slot := MBQueueBase + (tail << 1)
		cmd := z80.LoadByte(slot)
		arg := z80.LoadByte(slot + 1)
		tail = (tail + 1) & 7
		z80.StoreByte(MBTail, tail)

		switch cmd {
		case CmdInit:
			initBank()
		case CmdPlaySong:
			playSong(arg)
		case CmdStopSong:
			stopSong()
		case CmdPlaySFX:
			playSFX(arg)
		case CmdStopAll:
			stopAll()
		}
	}
}

func tickSequencer() {
	if chans[SlotSFXFM].pc != 0 {
		stepChannel(SlotSFXFM)
	}
	if chans[SlotSFXPSG].pc != 0 {
		stepChannel(SlotSFXPSG)
	}
	tickCnt++
	if tickCnt < tickDiv {
		return
	}
	tickCnt = 0
	for i := uint8(0); i < SlotBGMCount; i++ {
		if chans[i].pc != 0 {
			stepChannel(i)
		}
	}
}

// MainLoop is the Z80 coprocessor entry loop launched via z80.Launch(MainLoop).
// It runs 100% inside private 8 KB Z80 SRAM with zero 68K bus steals.
func MainLoop() {
	z80.DisableIRQ()
	silenceAllHW()
	z80.StoreByte(MBStatus, 0)
	for z80.Running() {
		drainMailbox()
		if (z80.YMStatus() & 0x02) != 0 {
			z80.YMWrite(0, 0x27, 0x2A)
			tickSequencer()
		}
	}
}
