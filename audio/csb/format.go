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

//go:build !chibiten_md && !chibiten_z80

// Package csb implements the Chibiten Sound Bank (.csb) binary format,
// built-in Mega Drive YM2612/PSG presets, and the unified sound driver.
package csb

import (
	"encoding/binary"
	"fmt"
)

// FMPatch holds a 32-byte pre-baked YM2612 instrument ready for direct burst writes.
type FMPatch struct {
	Name string
	// Regs holds the 28 YM2612 operator register values in exact register order:
	// [0..3]: 0x30..0x3C (DT/MUL) in YM slot order (Op1, Op3, Op2, Op4)
	// [4..7]: 0x40..0x4C (TL)
	// [8..11]: 0x50..0x5C (RS/AR)
	// [12..15]: 0x60..0x6C (AM/D1R)
	// [16..19]: 0x70..0x7C (D2R)
	// [20..23]: 0x80..0x8C (SL/RR)
	// [24..27]: 0x90..0x9C (SSG-EG)
	Regs         [28]uint8
	FBAlg        uint8 // 0xB0: (FB<<3) | ALG
	PanAMSPMS    uint8 // 0xB4: pan | (AMS<<4) | PMS
	CarrierMask  uint8 // bits 0..3 in YM slot order (Op1=1, Op3=2, Op2=4, Op4=8)
	DefaultMacro uint8 // 0xFF = none
}

// FMOpParams describes one logical FM operator (Op1..Op4).
type FMOpParams struct {
	DT  uint8 // 0..7
	MUL uint8 // 0..15
	TL  uint8 // 0..127 (0=loudest)
	RS  uint8 // 0..3
	AR  uint8 // 0..31
	AM  uint8 // 0..1
	D1R uint8 // 0..31
	D2R uint8 // 0..31
	SL  uint8 // 0..15 (D1L)
	RR  uint8 // 0..15
	SSG uint8 // 0..15
}

// CarrierMaskForAlg returns the 4-bit YM slot-order carrier mask (bit0=Op1, bit1=Op3, bit2=Op2, bit3=Op4).
func CarrierMaskForAlg(alg uint8) uint8 {
	switch alg & 7 {
	case 0, 1, 2, 3:
		return 0x08 // Op4 only (slot 3)
	case 4:
		return 0x0C // Op2 (slot 2) + Op4 (slot 3)
	case 5, 6:
		return 0x0E // Op3 (slot 1) + Op2 (slot 2) + Op4 (slot 3)
	case 7:
		return 0x0F // All 4 ops
	default:
		return 0x08
	}
}

// PackFMPatch converts logical Op1..Op4 operator parameters into a 32-byte YM-ordered FMPatch.
func PackFMPatch(name string, alg, fb, pan, ams, pms uint8, ops [4]FMOpParams, defaultMacro uint8) FMPatch {
	// YM2612 channel register slots are offset +0=Op1, +4=Op3, +8=Op2, +C=Op4.
	slotOrder := [4]int{0, 2, 1, 3}
	var p FMPatch
	p.Name = name
	if pan == 0 {
		pan = 0xC0
	}
	for s, opIdx := range slotOrder {
		op := ops[opIdx]
		p.Regs[0+s] = ((op.DT & 7) << 4) | (op.MUL & 0x0F)
		p.Regs[4+s] = op.TL & 0x7F
		p.Regs[8+s] = ((op.RS & 3) << 6) | (op.AR & 0x1F)
		p.Regs[12+s] = ((op.AM & 1) << 7) | (op.D1R & 0x1F)
		p.Regs[16+s] = op.D2R & 0x1F
		p.Regs[20+s] = ((op.SL & 0x0F) << 4) | (op.RR & 0x0F)
		p.Regs[24+s] = op.SSG & 0x0F
	}
	p.FBAlg = ((fb & 7) << 3) | (alg & 7)
	p.PanAMSPMS = (pan & 0xC0) | ((ams & 3) << 4) | (pms & 7)
	p.CarrierMask = CarrierMaskForAlg(alg)
	p.DefaultMacro = defaultMacro
	return p
}

// UnpackOps returns the 4 logical operators (Op1..Op4) from a pre-baked FMPatch.
func (p FMPatch) UnpackOps() [4]FMOpParams {
	slotOrder := [4]int{0, 2, 1, 3}
	var ops [4]FMOpParams
	for s, opIdx := range slotOrder {
		ops[opIdx] = FMOpParams{
			DT:  (p.Regs[0+s] >> 4) & 7,
			MUL: p.Regs[0+s] & 0x0F,
			TL:  p.Regs[4+s] & 0x7F,
			RS:  (p.Regs[8+s] >> 6) & 3,
			AR:  p.Regs[8+s] & 0x1F,
			AM:  (p.Regs[12+s] >> 7) & 1,
			D1R: p.Regs[12+s] & 0x1F,
			D2R: p.Regs[16+s] & 0x1F,
			SL:  (p.Regs[20+s] >> 4) & 0x0F,
			RR:  p.Regs[20+s] & 0x0F,
			SSG: p.Regs[24+s] & 0x0F,
		}
	}
	return ops
}

// PSGPatch holds an 8-byte SN76489 instrument definition.
type PSGPatch struct {
	Name       string
	VolMacro   uint8 // 0xFF = none
	PitchMacro uint8 // 0xFF = none
	ArpMacro   uint8 // 0xFF = none
	NoiseMode  uint8 // 0x00 = tone only; 0xE0..0xE7 = SN76489 noise control byte
	Flags      uint8 // bit0=useNoise, bit1=linkCh2
	Reserved   [3]uint8
}

// Macro holds a compact step table for PSG ADSR, arpeggio, pitch envelope, or FM TL sweep.
type Macro struct {
	Name      string
	Target    uint8
	Rate      uint8  // ticks per step (1..255)
	LoopPoint uint8  // 0xFF = hold last step (no loop)
	Steps     []int8 // up to 255 steps
}

// Sample holds a baked 8-bit PCM or 4-bit DPCM sample.
type Sample struct {
	Name       string
	SampleRate uint16 // Hz (e.g., 11025)
	Codec      uint8  // CodecPCM8 or CodecDPCM4
	Loop       bool
	Data       []byte // unsigned 8-bit PCM (0x80 center) or packed 4-bit DPCM nibbles
}

// SongSection records bar metadata for live-coding section looping and jumping.
type SongSection struct {
	Name       string
	StartBar   int
	BarCount   int
	StartTick  uint32
	TickCount  uint32
	IsLoopMark bool
}

// Song holds a compiled multi-track BGM inside a Bank.
type Song struct {
	Name         string
	ClockMode    uint8   // ClockTimerB or Clock60Hz
	TimerB       uint8   // YM2612 Timer B latch (0..255)
	TickDiv      uint8   // Hardware Timer B prescaler (1 = direct, >=2 for ultra-slow tempos down to 20 BPM)
	BPM          uint16  // nominal BPM for telemetry/live scaling
	TicksPerBeat uint8   // e.g. 12 or 24 or 48
	BeatsPerBar  uint8   // e.g. 4 for 4/4
	LFO          uint8   // initial YM2612 0x22 byte
	ChannelMask  uint16  // bit i = channel i active (0..9)
	Tracks       [ChannelCount][]byte
	Sections     []SongSection // metadata (not required by Z80 runtime)
	LoopBar      int           // -1 if non-looping
}

// SFXLane is one channel stream inside an atomic multi-channel SFX cue.
type SFXLane struct {
	Class uint8 // LaneClassFM, LaneClassPSG, LaneClassPCM
	Data  []byte
}

// SFX holds an atomic multi-channel SFX cue (1..3 lanes).
type SFX struct {
	Name     string
	Priority uint8
	Lanes    []SFXLane
}

// Bank is the in-memory representation of a .csb (Chibiten Sound Bank) file.
type Bank struct {
	Flags      uint8
	FMPatches  []FMPatch
	PSGPatches []PSGPatch
	Macros     []Macro
	Samples    []Sample
	Songs      []Song
	SFX        []SFX
}

// Header summarizes the decoded 32-byte .csb binary header.
type Header struct {
	Flags        uint8
	SongCount    uint8
	SfxCount     uint8
	FMPatchCount uint8
	PSGPatchCnt  uint8
	MacroCount   uint8
	SampleCount  uint8
	FMPatchOff   uint16
	PSGPatchOff  uint16
	MacroTblOff  uint16
	SongDirOff   uint16
	SfxDirOff    uint16
	SampleDirOff uint16
}

// Encode serializes b into the compact little-endian CSB1 binary format.
func (b *Bank) Encode() ([]byte, error) {
	if len(b.FMPatches) > 255 || len(b.PSGPatches) > 255 || len(b.Macros) > 255 ||
		len(b.Samples) > 255 || len(b.Songs) > 255 || len(b.SFX) > 255 {
		return nil, fmt.Errorf("csb: table counts must each be <= 255")
	}

	flags := b.Flags
	if len(b.Samples) > 0 {
		flags |= FlagHasPCM
	}

	buf := make([]byte, HeaderSize)
	buf[0], buf[1], buf[2], buf[3] = Magic0, Magic1, Magic2, Magic3
	buf[4] = flags
	buf[5] = uint8(len(b.Songs))
	buf[6] = uint8(len(b.SFX))
	buf[7] = uint8(len(b.FMPatches))
	buf[8] = uint8(len(b.PSGPatches))
	buf[9] = uint8(len(b.Macros))
	buf[10] = uint8(len(b.Samples))

	// 1. FM patches (32 bytes each)
	fmPatchOff := len(buf)
	for _, p := range b.FMPatches {
		buf = append(buf, p.Regs[:]...)
		buf = append(buf, p.FBAlg, p.PanAMSPMS, p.CarrierMask, p.DefaultMacro)
	}

	// 2. PSG patches (8 bytes each)
	psgPatchOff := len(buf)
	for _, p := range b.PSGPatches {
		buf = append(buf, p.VolMacro, p.PitchMacro, p.ArpMacro, p.NoiseMode, p.Flags, p.Reserved[0], p.Reserved[1], p.Reserved[2])
	}

	// 3. Macro directory (uint16 offsets) + macro payloads
	macroTblOff := len(buf)
	macroDirStart := len(buf)
	buf = append(buf, make([]byte, len(b.Macros)*2)...)
	for i, m := range b.Macros {
		if len(m.Steps) > 255 {
			return nil, fmt.Errorf("csb: macro %q has %d steps (max 255)", m.Name, len(m.Steps))
		}
		off := len(buf)
		if off > 0xFFFF {
			return nil, fmt.Errorf("csb: macro table offset %d exceeds uint16", off)
		}
		binary.LittleEndian.PutUint16(buf[macroDirStart+i*2:], uint16(off))
		rate := m.Rate
		if rate == 0 {
			rate = 1
		}
		buf = append(buf, m.Target, rate, m.LoopPoint, uint8(len(m.Steps)))
		for _, st := range m.Steps {
			buf = append(buf, byte(st))
		}
	}

	// 4. Directories for Songs, SFX, and Samples (fixed-size descriptors placed in first 64 KB)
	songDirOff := len(buf)
	buf = append(buf, make([]byte, len(b.Songs)*SongEntrySize)...)

	sfxDirOff := len(buf)
	buf = append(buf, make([]byte, len(b.SFX)*SfxEntrySize)...)

	sampleDirOff := len(buf)
	buf = append(buf, make([]byte, len(b.Samples)*SampleDescSize)...)

	if fmPatchOff > 0xFFFF || psgPatchOff > 0xFFFF || macroTblOff > 0xFFFF ||
		songDirOff > 0xFFFF || sfxDirOff > 0xFFFF || sampleDirOff > 0xFFFF {
		return nil, fmt.Errorf("csb: directory tables exceed 64 KB header window")
	}

	binary.LittleEndian.PutUint16(buf[12:14], uint16(fmPatchOff))
	binary.LittleEndian.PutUint16(buf[14:16], uint16(psgPatchOff))
	binary.LittleEndian.PutUint16(buf[16:18], uint16(macroTblOff))
	binary.LittleEndian.PutUint16(buf[18:20], uint16(songDirOff))
	binary.LittleEndian.PutUint16(buf[20:22], uint16(sfxDirOff))
	binary.LittleEndian.PutUint16(buf[22:24], uint16(sampleDirOff))

	// 5. Song payloads
	for i, s := range b.Songs {
		songStart := len(buf)
		binary.LittleEndian.PutUint32(buf[songDirOff+i*SongEntrySize:], uint32(songStart))

		// Song header: clock(1), timerB(1), bpm(2), ticksPerBeat(1), beatsPerBar(1), lfo(1), pad(1), chanMask(2) = 10 B
		// Followed by 10 x uint16 relative track offsets (20 B) -> total 30 B song header.
		shStart := len(buf)
		buf = append(buf, make([]byte, 30)...)
		buf[shStart+0] = s.ClockMode
		buf[shStart+1] = s.TimerB
		binary.LittleEndian.PutUint16(buf[shStart+2:shStart+4], s.BPM)
		buf[shStart+4] = s.TicksPerBeat
		buf[shStart+5] = s.BeatsPerBar
		buf[shStart+6] = s.LFO
		tickDiv := s.TickDiv
		if tickDiv == 0 {
			tickDiv = 1
		}
		buf[shStart+7] = tickDiv
		var chMask uint16
		for ch := 0; ch < ChannelCount; ch++ {
			if len(s.Tracks[ch]) > 0 {
				chMask |= 1 << ch
			}
		}
		binary.LittleEndian.PutUint16(buf[shStart+8:shStart+10], chMask)

		for ch := 0; ch < ChannelCount; ch++ {
			if len(s.Tracks[ch]) == 0 {
				continue
			}
			rel := len(buf) - songStart
			if rel > 0xFFFF {
				return nil, fmt.Errorf("csb: song %q exceeds 64 KB track window", s.Name)
			}
			binary.LittleEndian.PutUint16(buf[shStart+10+ch*2:], uint16(rel))
			buf = append(buf, s.Tracks[ch]...)
		}
	}

	// 6. SFX payloads
	for i, fx := range b.SFX {
		if len(fx.Lanes) > 4 {
			return nil, fmt.Errorf("csb: sfx %q has %d lanes (max 4)", fx.Name, len(fx.Lanes))
		}
		sfxStart := len(buf)
		descOff := sfxDirOff + i*SfxEntrySize
		buf[descOff+0] = fx.Priority
		buf[descOff+1] = uint8(len(fx.Lanes))
		buf[descOff+2] = 0
		buf[descOff+3] = 0
		binary.LittleEndian.PutUint32(buf[descOff+4:], uint32(sfxStart))

		// SFX header: laneCount x (class(1), pad(1), relOff(2)) = laneCount * 4 bytes.
		hdrStart := len(buf)
		buf = append(buf, make([]byte, len(fx.Lanes)*4)...)
		for li, lane := range fx.Lanes {
			rel := len(buf) - sfxStart
			if rel > 0xFFFF {
				return nil, fmt.Errorf("csb: sfx %q exceeds 64 KB window", fx.Name)
			}
			buf[hdrStart+li*4+0] = lane.Class
			buf[hdrStart+li*4+1] = 0
			binary.LittleEndian.PutUint16(buf[hdrStart+li*4+2:], uint16(rel))
			buf = append(buf, lane.Data...)
		}
	}

	// 7. PCM/DPCM sample payloads (256-byte aligned for clean Z80 bank paging)
	for i, sm := range b.Samples {
		if rem := len(buf) & 0xFF; rem != 0 {
			buf = append(buf, make([]byte, 256-rem)...)
		}
		off := len(buf)
		descOff := sampleDirOff + i*SampleDescSize
		binary.LittleEndian.PutUint32(buf[descOff+0:descOff+4], uint32(off))
		binary.LittleEndian.PutUint32(buf[descOff+4:descOff+8], uint32(len(sm.Data)))
		binary.LittleEndian.PutUint16(buf[descOff+8:descOff+10], sm.SampleRate)
		buf[descOff+10] = sm.Codec
		if sm.Loop {
			buf[descOff+11] = 1
		}
		buf = append(buf, sm.Data...)
	}

	return buf, nil
}

// DecodeHeader validates and parses the 32-byte CSB1 header from raw bytes.
func DecodeHeader(data []byte) (Header, error) {
	if len(data) < HeaderSize {
		return Header{}, fmt.Errorf("csb: truncated bank (%d < %d bytes)", len(data), HeaderSize)
	}
	if data[0] != Magic0 || data[1] != Magic1 || data[2] != Magic2 || data[3] != Magic3 {
		return Header{}, fmt.Errorf("csb: invalid magic %q (want CSB1)", string(data[:4]))
	}
	return Header{
		Flags:        data[4],
		SongCount:    data[5],
		SfxCount:     data[6],
		FMPatchCount: data[7],
		PSGPatchCnt:  data[8],
		MacroCount:   data[9],
		SampleCount:  data[10],
		FMPatchOff:   binary.LittleEndian.Uint16(data[12:14]),
		PSGPatchOff:  binary.LittleEndian.Uint16(data[14:16]),
		MacroTblOff:  binary.LittleEndian.Uint16(data[16:18]),
		SongDirOff:   binary.LittleEndian.Uint16(data[18:20]),
		SfxDirOff:    binary.LittleEndian.Uint16(data[20:22]),
		SampleDirOff: binary.LittleEndian.Uint16(data[22:24]),
	}, nil
}

// Decode parses a complete CSB1 binary bank back into a Bank struct.
func Decode(data []byte) (*Bank, error) {
	h, err := DecodeHeader(data)
	if err != nil {
		return nil, err
	}
	b := &Bank{
		Flags:      h.Flags,
		FMPatches:  make([]FMPatch, h.FMPatchCount),
		PSGPatches: make([]PSGPatch, h.PSGPatchCnt),
		Macros:     make([]Macro, h.MacroCount),
		Samples:    make([]Sample, h.SampleCount),
		Songs:      make([]Song, h.SongCount),
		SFX:        make([]SFX, h.SfxCount),
	}

	// FM patches
	fmEnd := int(h.FMPatchOff) + int(h.FMPatchCount)*FMPatchSize
	if fmEnd > len(data) {
		return nil, fmt.Errorf("csb: FM patch table out of bounds")
	}
	for i := 0; i < int(h.FMPatchCount); i++ {
		off := int(h.FMPatchOff) + i*FMPatchSize
		copy(b.FMPatches[i].Regs[:], data[off:off+28])
		b.FMPatches[i].FBAlg = data[off+28]
		b.FMPatches[i].PanAMSPMS = data[off+29]
		b.FMPatches[i].CarrierMask = data[off+30]
		b.FMPatches[i].DefaultMacro = data[off+31]
	}

	// PSG patches
	psgEnd := int(h.PSGPatchOff) + int(h.PSGPatchCnt)*PSGPatchSize
	if psgEnd > len(data) {
		return nil, fmt.Errorf("csb: PSG patch table out of bounds")
	}
	for i := 0; i < int(h.PSGPatchCnt); i++ {
		off := int(h.PSGPatchOff) + i*PSGPatchSize
		b.PSGPatches[i] = PSGPatch{
			VolMacro:   data[off+0],
			PitchMacro: data[off+1],
			ArpMacro:   data[off+2],
			NoiseMode:  data[off+3],
			Flags:      data[off+4],
			Reserved:   [3]uint8{data[off+5], data[off+6], data[off+7]},
		}
	}

	// Macros
	macroDirEnd := int(h.MacroTblOff) + int(h.MacroCount)*2
	if macroDirEnd > len(data) {
		return nil, fmt.Errorf("csb: macro directory out of bounds")
	}
	for i := 0; i < int(h.MacroCount); i++ {
		off := int(binary.LittleEndian.Uint16(data[int(h.MacroTblOff)+i*2:]))
		if off+4 > len(data) {
			return nil, fmt.Errorf("csb: macro %d header out of bounds", i)
		}
		nSteps := int(data[off+3])
		if off+4+nSteps > len(data) {
			return nil, fmt.Errorf("csb: macro %d payload out of bounds", i)
		}
		steps := make([]int8, nSteps)
		for k := 0; k < nSteps; k++ {
			steps[k] = int8(data[off+4+k])
		}
		b.Macros[i] = Macro{
			Target:    data[off+0],
			Rate:      data[off+1],
			LoopPoint: data[off+2],
			Steps:     steps,
		}
	}

	// Validate all directory bounds upfront so cross-section lookups in song and
	// SFX parsing cannot index out of bounds.
	songDirEnd := int(h.SongDirOff) + int(h.SongCount)*SongEntrySize
	if songDirEnd > len(data) {
		return nil, fmt.Errorf("csb: song directory out of bounds")
	}
	sfxDirEnd := int(h.SfxDirOff) + int(h.SfxCount)*SfxEntrySize
	if sfxDirEnd > len(data) {
		return nil, fmt.Errorf("csb: sfx directory out of bounds")
	}
	sampleDirEnd := int(h.SampleDirOff) + int(h.SampleCount)*SampleDescSize
	if sampleDirEnd > len(data) {
		return nil, fmt.Errorf("csb: sample directory out of bounds")
	}

	// Songs
	songStarts := make([]int, h.SongCount)
	for i := 0; i < int(h.SongCount); i++ {
		songStarts[i] = int(binary.LittleEndian.Uint32(data[int(h.SongDirOff)+i*SongEntrySize:]))
	}
	for i := 0; i < int(h.SongCount); i++ {
		st := songStarts[i]
		if st < 0 || st > len(data) || len(data)-st < 30 {
			return nil, fmt.Errorf("csb: song %d header out of bounds", i)
		}
		tickDiv := data[st+7]
		if tickDiv == 0 {
			tickDiv = 1
		}
		s := Song{
			ClockMode:    data[st+0],
			TimerB:       data[st+1],
			TickDiv:      tickDiv,
			BPM:          binary.LittleEndian.Uint16(data[st+2 : st+4]),
			TicksPerBeat: data[st+4],
			BeatsPerBar:  data[st+5],
			LFO:          data[st+6],
			ChannelMask:  binary.LittleEndian.Uint16(data[st+8 : st+10]),
			LoopBar:      -1,
		}
		// Compute song end bound from next section/song or EOF.
		songEnd := len(data)
		if i+1 < int(h.SongCount) && songStarts[i+1] > st {
			songEnd = songStarts[i+1]
		} else if h.SfxCount > 0 {
			firstSFX := int(binary.LittleEndian.Uint32(data[int(h.SfxDirOff)+4:]))
			if firstSFX > st && firstSFX < songEnd {
				songEnd = firstSFX
			}
		} else if h.SampleCount > 0 {
			firstSample := int(binary.LittleEndian.Uint32(data[int(h.SampleDirOff):]))
			if firstSample > st && firstSample < songEnd {
				songEnd = firstSample
			}
		}

		var trackOffs [ChannelCount]int
		for ch := 0; ch < ChannelCount; ch++ {
			rel := int(binary.LittleEndian.Uint16(data[st+10+ch*2:]))
			if rel > 0 {
				trackOffs[ch] = st + rel
			}
		}
		for ch := 0; ch < ChannelCount; ch++ {
			tStart := trackOffs[ch]
			if tStart == 0 {
				continue
			}
			tEnd := songEnd
			for nxt := ch + 1; nxt < ChannelCount; nxt++ {
				if trackOffs[nxt] > tStart && trackOffs[nxt] < tEnd {
					tEnd = trackOffs[nxt]
					break
				}
			}
			if tStart > len(data) || tEnd > len(data) || tEnd < tStart {
				return nil, fmt.Errorf("csb: song %d track %d out of bounds", i, ch)
			}
			cp := make([]byte, tEnd-tStart)
			copy(cp, data[tStart:tEnd])
			s.Tracks[ch] = cp
		}
		b.Songs[i] = s
	}

	// SFX
	sfxStarts := make([]int, h.SfxCount)
	for i := 0; i < int(h.SfxCount); i++ {
		sfxStarts[i] = int(binary.LittleEndian.Uint32(data[int(h.SfxDirOff)+i*SfxEntrySize+4:]))
	}
	for i := 0; i < int(h.SfxCount); i++ {
		descOff := int(h.SfxDirOff) + i*SfxEntrySize
		prio := data[descOff+0]
		laneCount := int(data[descOff+1])
		st := sfxStarts[i]
		if st < 0 || st > len(data) || len(data)-st < laneCount*4 {
			return nil, fmt.Errorf("csb: sfx %d header out of bounds", i)
		}
		sfxEnd := len(data)
		if i+1 < int(h.SfxCount) && sfxStarts[i+1] > st {
			sfxEnd = sfxStarts[i+1]
		} else if h.SampleCount > 0 {
			firstSample := int(binary.LittleEndian.Uint32(data[int(h.SampleDirOff):]))
			if firstSample > st && firstSample < sfxEnd {
				sfxEnd = firstSample
			}
		}
		lanes := make([]SFXLane, laneCount)
		laneOffs := make([]int, laneCount)
		for li := 0; li < laneCount; li++ {
			lanes[li].Class = data[st+li*4]
			laneOffs[li] = st + int(binary.LittleEndian.Uint16(data[st+li*4+2:]))
		}
		for li := 0; li < laneCount; li++ {
			lStart := laneOffs[li]
			lEnd := sfxEnd
			if li+1 < laneCount && laneOffs[li+1] > lStart {
				lEnd = laneOffs[li+1]
			}
			if lStart > len(data) || lEnd > len(data) || lEnd < lStart {
				return nil, fmt.Errorf("csb: sfx %d lane %d out of bounds", i, li)
			}
			cp := make([]byte, lEnd-lStart)
			copy(cp, data[lStart:lEnd])
			lanes[li].Data = cp
		}
		b.SFX[i] = SFX{Priority: prio, Lanes: lanes}
	}

	// Samples
	for i := 0; i < int(h.SampleCount); i++ {
		descOff := int(h.SampleDirOff) + i*SampleDescSize
		off := int(binary.LittleEndian.Uint32(data[descOff+0 : descOff+4]))
		length := int(binary.LittleEndian.Uint32(data[descOff+4 : descOff+8]))
		rate := binary.LittleEndian.Uint16(data[descOff+8 : descOff+10])
		codec := data[descOff+10]
		loop := data[descOff+11] != 0
		if off < 0 || length < 0 || off > len(data) || length > len(data)-off {
			return nil, fmt.Errorf("csb: sample %d payload out of bounds", i)
		}
		cp := make([]byte, length)
		copy(cp, data[off:off+length])
		b.Samples[i] = Sample{
			SampleRate: rate,
			Codec:      codec,
			Loop:       loop,
			Data:       cp,
		}
	}

	return b, nil
}
