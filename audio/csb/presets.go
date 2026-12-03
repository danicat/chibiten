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

package csb

import (
	"math"
	"sort"
)

// DPCM4Table is the 16-entry non-linear delta table used for 4-bit DPCM sample packing and decoding
// (matches classic Sega Mega Drive SMPS / Genesis 4-bit DPCM response).
var DPCM4Table = [16]int8{
	0, 1, 2, 4, 8, 16, 32, 64,
	-128, -64, -32, -16, -8, -4, -2, -1,
}

// EncodeDPCM4 compresses unsigned 8-bit PCM (0..255, 0x80 center) into packed 4-bit DPCM nibbles
// (high nibble first, then low nibble).
func EncodeDPCM4(pcm []byte) []byte {
	if len(pcm) == 0 {
		return nil
	}
	out := make([]byte, (len(pcm)+1)/2)
	acc := int(0x80)
	for i, target := range pcm {
		bestIdx := 0
		bestErr := 1 << 30
		bestVal := acc
		for idx, d := range DPCM4Table {
			cand := (acc + int(d)) & 0xFF
			diff := int(target) - cand
			if diff < 0 {
				diff = -diff
			}
			if diff < bestErr {
				bestErr = diff
				bestIdx = idx
				bestVal = cand
			}
		}
		acc = bestVal
		if i&1 == 0 {
			out[i>>1] = byte(bestIdx << 4)
		} else {
			out[i>>1] |= byte(bestIdx & 0x0F)
		}
	}
	return out
}

// DecodeDPCM4 expands packed 4-bit DPCM nibbles back into unsigned 8-bit PCM samples.
func DecodeDPCM4(dpcm []byte, sampleCount int) []byte {
	if sampleCount <= 0 {
		sampleCount = len(dpcm) * 2
	}
	out := make([]byte, sampleCount)
	acc := uint8(0x80)
	for i := 0; i < sampleCount; i++ {
		byteIdx := i >> 1
		if byteIdx >= len(dpcm) {
			out[i] = acc
			continue
		}
		var nib uint8
		if i&1 == 0 {
			nib = (dpcm[byteIdx] >> 4) & 0x0F
		} else {
			nib = dpcm[byteIdx] & 0x0F
		}
		acc = uint8(int(acc) + int(DPCM4Table[nib]))
		out[i] = acc
	}
	return out
}

// PSGPresetSpec defines a built-in SN76489 PSG instrument preset with optional volume/arp macros.
type PSGPresetSpec struct {
	Name      string
	Desc      string
	NoiseMode uint8 // 0x00 for tone; 0xE0..0xE7 for SN76489 noise control
	LinkCh2   bool
	VolEnv    []int8
	Arp       []int8
	PitchEnv  []int8
	MacroRate uint8
}

// FMPresetSpec defines a built-in YM2612 4-operator FM instrument preset.
type FMPresetSpec struct {
	Name string
	Desc string
	Alg  uint8
	FB   uint8
	AMS  uint8
	PMS  uint8
	Ops  [4]FMOpParams
}

var fmPresets = map[string]FMPresetSpec{
	"ym2612_slap_bass": {
		Name: "ym2612_slap_bass",
		Desc: "Punchy Sega Mega Drive slap bass",
		Alg:  2, FB: 6,
		Ops: [4]FMOpParams{
			{DT: 0, MUL: 1, TL: 22, RS: 1, AR: 31, D1R: 14, D2R: 3, SL: 4, RR: 7},
			{DT: 3, MUL: 2, TL: 18, RS: 1, AR: 31, D1R: 16, D2R: 4, SL: 5, RR: 7},
			{DT: 0, MUL: 1, TL: 28, RS: 0, AR: 31, D1R: 10, D2R: 2, SL: 3, RR: 7},
			{DT: 0, MUL: 1, TL: 0, RS: 0, AR: 31, D1R: 8, D2R: 2, SL: 2, RR: 8},
		},
	},
	"ym2612_bass": {
		Name: "ym2612_bass",
		Desc: "Warm solid FM synth bass",
		Alg:  4, FB: 5,
		Ops: [4]FMOpParams{
			{DT: 0, MUL: 1, TL: 26, RS: 0, AR: 31, D1R: 10, D2R: 2, SL: 3, RR: 7},
			{DT: 0, MUL: 1, TL: 2, RS: 0, AR: 31, D1R: 6, D2R: 2, SL: 2, RR: 8},
			{DT: 7, MUL: 2, TL: 30, RS: 0, AR: 31, D1R: 12, D2R: 3, SL: 4, RR: 7},
			{DT: 0, MUL: 1, TL: 4, RS: 0, AR: 31, D1R: 6, D2R: 2, SL: 2, RR: 8},
		},
	},
	"ym2612_brass": {
		Name: "ym2612_brass",
		Desc: "Bright 4-op FM synth brass for hero melodies and stabs",
		Alg:  4, FB: 6,
		Ops: [4]FMOpParams{
			{DT: 1, MUL: 1, TL: 24, RS: 1, AR: 20, D1R: 8, D2R: 1, SL: 2, RR: 6},
			{DT: 0, MUL: 1, TL: 2, RS: 0, AR: 22, D1R: 5, D2R: 1, SL: 2, RR: 7},
			{DT: 5, MUL: 1, TL: 26, RS: 1, AR: 19, D1R: 9, D2R: 1, SL: 2, RR: 6},
			{DT: 3, MUL: 1, TL: 4, RS: 0, AR: 22, D1R: 5, D2R: 1, SL: 2, RR: 7},
		},
	},
	"ym2612_saw_lead": {
		Name: "ym2612_saw_lead",
		Desc: "Cutting Mega Drive synth lead (streets / rooftop action)",
		Alg:  4, FB: 7,
		Ops: [4]FMOpParams{
			{DT: 0, MUL: 1, TL: 26, RS: 0, AR: 31, D1R: 10, D2R: 1, SL: 2, RR: 7},
			{DT: 0, MUL: 1, TL: 2, RS: 0, AR: 31, D1R: 6, D2R: 0, SL: 1, RR: 8},
			{DT: 6, MUL: 2, TL: 24, RS: 0, AR: 31, D1R: 12, D2R: 2, SL: 3, RR: 7},
			{DT: 2, MUL: 1, TL: 3, RS: 0, AR: 31, D1R: 6, D2R: 0, SL: 1, RR: 8},
		},
	},
	"ym2612_guitar": {
		Name: "ym2612_guitar",
		Desc: "Overdriven FM rock guitar",
		Alg:  2, FB: 7,
		Ops: [4]FMOpParams{
			{DT: 0, MUL: 1, TL: 16, RS: 1, AR: 31, D1R: 9, D2R: 2, SL: 3, RR: 6},
			{DT: 3, MUL: 3, TL: 22, RS: 1, AR: 31, D1R: 11, D2R: 3, SL: 4, RR: 6},
			{DT: 5, MUL: 2, TL: 24, RS: 0, AR: 31, D1R: 10, D2R: 2, SL: 3, RR: 6},
			{DT: 0, MUL: 1, TL: 0, RS: 0, AR: 31, D1R: 5, D2R: 1, SL: 2, RR: 7},
		},
	},
	"ym2612_epiano": {
		Name: "ym2612_epiano",
		Desc: "Glassy 16-bit FM electric piano",
		Alg:  4, FB: 3,
		Ops: [4]FMOpParams{
			{DT: 0, MUL: 14, TL: 36, RS: 2, AR: 31, D1R: 15, D2R: 5, SL: 6, RR: 7},
			{DT: 0, MUL: 1, TL: 4, RS: 1, AR: 31, D1R: 8, D2R: 3, SL: 3, RR: 7},
			{DT: 3, MUL: 1, TL: 30, RS: 1, AR: 31, D1R: 10, D2R: 3, SL: 4, RR: 7},
			{DT: 7, MUL: 1, TL: 4, RS: 1, AR: 31, D1R: 8, D2R: 3, SL: 3, RR: 7},
		},
	},
	"ym2612_bell": {
		Name: "ym2612_bell",
		Desc: "Crystalline metallic FM chime / tubular bell",
		Alg:  5, FB: 4,
		Ops: [4]FMOpParams{
			{DT: 0, MUL: 7, TL: 26, RS: 1, AR: 31, D1R: 12, D2R: 4, SL: 5, RR: 5},
			{DT: 1, MUL: 2, TL: 4, RS: 1, AR: 31, D1R: 9, D2R: 4, SL: 4, RR: 5},
			{DT: 5, MUL: 4, TL: 10, RS: 1, AR: 31, D1R: 11, D2R: 5, SL: 5, RR: 5},
			{DT: 0, MUL: 1, TL: 2, RS: 1, AR: 31, D1R: 8, D2R: 3, SL: 3, RR: 5},
		},
	},
	"ym2612_organ": {
		Name: "ym2612_organ",
		Desc: "Drawbar FM house / rock organ (great for Ch3 chords)",
		Alg:  7, FB: 2,
		Ops: [4]FMOpParams{
			{DT: 0, MUL: 1, TL: 6, RS: 0, AR: 31, D1R: 4, D2R: 0, SL: 1, RR: 9},
			{DT: 0, MUL: 2, TL: 10, RS: 0, AR: 31, D1R: 4, D2R: 0, SL: 1, RR: 9},
			{DT: 0, MUL: 3, TL: 16, RS: 0, AR: 31, D1R: 4, D2R: 0, SL: 1, RR: 9},
			{DT: 0, MUL: 4, TL: 20, RS: 0, AR: 31, D1R: 4, D2R: 0, SL: 1, RR: 9},
		},
	},
	"ym2612_strings": {
		Name: "ym2612_strings",
		Desc: "Lush slow-attack FM ensemble strings",
		Alg:  4, FB: 4,
		Ops: [4]FMOpParams{
			{DT: 2, MUL: 1, TL: 28, RS: 0, AR: 14, D1R: 4, D2R: 0, SL: 1, RR: 5},
			{DT: 1, MUL: 1, TL: 6, RS: 0, AR: 14, D1R: 4, D2R: 0, SL: 1, RR: 5},
			{DT: 6, MUL: 2, TL: 32, RS: 0, AR: 13, D1R: 4, D2R: 0, SL: 1, RR: 5},
			{DT: 5, MUL: 1, TL: 6, RS: 0, AR: 14, D1R: 4, D2R: 0, SL: 1, RR: 5},
		},
	},
	"ym2612_flute": {
		Name: "ym2612_flute",
		Desc: "Breathy FM flute / shakuhachi lead (Shinobi style)",
		Alg:  4, FB: 3,
		Ops: [4]FMOpParams{
			{DT: 0, MUL: 2, TL: 36, RS: 0, AR: 19, D1R: 12, D2R: 2, SL: 5, RR: 7},
			{DT: 0, MUL: 1, TL: 4, RS: 0, AR: 20, D1R: 4, D2R: 0, SL: 1, RR: 7},
			{DT: 0, MUL: 3, TL: 42, RS: 0, AR: 24, D1R: 18, D2R: 4, SL: 8, RR: 7},
			{DT: 1, MUL: 1, TL: 8, RS: 0, AR: 19, D1R: 4, D2R: 0, SL: 1, RR: 7},
		},
	},
	"ym2612_kick": {
		Name: "ym2612_kick",
		Desc: "Tight FM punch kick drum",
		Alg:  0, FB: 6,
		Ops: [4]FMOpParams{
			{DT: 0, MUL: 1, TL: 14, RS: 0, AR: 31, D1R: 26, D2R: 16, SL: 12, RR: 10},
			{DT: 0, MUL: 2, TL: 18, RS: 0, AR: 31, D1R: 24, D2R: 14, SL: 10, RR: 10},
			{DT: 0, MUL: 1, TL: 20, RS: 0, AR: 31, D1R: 22, D2R: 12, SL: 9, RR: 10},
			{DT: 0, MUL: 1, TL: 0, RS: 0, AR: 31, D1R: 18, D2R: 10, SL: 8, RR: 11},
		},
	},
	"ym2612_snare": {
		Name: "ym2612_snare",
		Desc: "Snappy metallic FM snare drum",
		Alg:  4, FB: 7,
		Ops: [4]FMOpParams{
			{DT: 3, MUL: 7, TL: 10, RS: 0, AR: 31, D1R: 20, D2R: 12, SL: 10, RR: 10},
			{DT: 7, MUL: 11, TL: 4, RS: 0, AR: 31, D1R: 18, D2R: 11, SL: 10, RR: 10},
			{DT: 1, MUL: 2, TL: 14, RS: 0, AR: 31, D1R: 22, D2R: 12, SL: 10, RR: 10},
			{DT: 0, MUL: 1, TL: 2, RS: 0, AR: 31, D1R: 17, D2R: 10, SL: 9, RR: 10},
		},
	},
	"ym2612_tom": {
		Name: "ym2612_tom",
		Desc: "Resonant FM rock tom",
		Alg:  2, FB: 5,
		Ops: [4]FMOpParams{
			{DT: 0, MUL: 2, TL: 22, RS: 0, AR: 31, D1R: 18, D2R: 10, SL: 8, RR: 9},
			{DT: 2, MUL: 3, TL: 28, RS: 0, AR: 31, D1R: 20, D2R: 10, SL: 8, RR: 9},
			{DT: 0, MUL: 1, TL: 24, RS: 0, AR: 31, D1R: 16, D2R: 8, SL: 7, RR: 9},
			{DT: 0, MUL: 1, TL: 0, RS: 0, AR: 31, D1R: 14, D2R: 8, SL: 7, RR: 9},
		},
	},
	"ym2612_hat": {
		Name: "ym2612_hat",
		Desc: "Crisp FM metallic hi-hat",
		Alg:  5, FB: 7,
		Ops: [4]FMOpParams{
			{DT: 3, MUL: 13, TL: 6, RS: 0, AR: 31, D1R: 26, D2R: 18, SL: 12, RR: 12},
			{DT: 7, MUL: 15, TL: 8, RS: 0, AR: 31, D1R: 26, D2R: 18, SL: 12, RR: 12},
			{DT: 5, MUL: 11, TL: 10, RS: 0, AR: 31, D1R: 25, D2R: 18, SL: 12, RR: 12},
			{DT: 2, MUL: 9, TL: 8, RS: 0, AR: 31, D1R: 26, D2R: 18, SL: 12, RR: 12},
		},
	},
	"ym2612_metal": {
		Name: "ym2612_metal",
		Desc: "Clangorous FM impact / sword clash SFX",
		Alg:  5, FB: 7,
		Ops: [4]FMOpParams{
			{DT: 3, MUL: 11, TL: 8, RS: 0, AR: 31, D1R: 18, D2R: 10, SL: 10, RR: 10},
			{DT: 7, MUL: 7, TL: 2, RS: 0, AR: 31, D1R: 16, D2R: 9, SL: 9, RR: 10},
			{DT: 5, MUL: 13, TL: 6, RS: 0, AR: 31, D1R: 17, D2R: 10, SL: 10, RR: 10},
			{DT: 1, MUL: 3, TL: 4, RS: 0, AR: 31, D1R: 15, D2R: 8, SL: 8, RR: 10},
		},
	},
}

var psgPresets = map[string]PSGPresetSpec{
	"psg_square": {
		Name: "psg_square", Desc: "Clean SN76489 square lead with gentle decay",
		VolEnv: []int8{15, 14, 13, 12, 11, 10}, MacroRate: 2,
	},
	"psg_arp": {
		Name: "psg_arp", Desc: "Snappy SN76489 arpeggio pluck",
		VolEnv: []int8{15, 13, 11, 9, 7, 5, 3, 1, 0}, MacroRate: 1,
	},
	"psg_bell": {
		Name: "psg_bell", Desc: "Sparkling PSG chime with octave sparkle",
		VolEnv: []int8{15, 14, 12, 10, 8, 6, 4, 2, 1, 0}, Arp: []int8{0, 12, 0}, MacroRate: 2,
	},
	"psg_hat": {
		Name: "psg_hat", Desc: "Crisp 909-style white-noise closed hi-hat",
		NoiseMode: 0xE4, VolEnv: []int8{14, 9, 4, 1, 0}, MacroRate: 1,
	},
	"psg_open_hat": {
		Name: "psg_open_hat", Desc: "Sustained white-noise open hi-hat",
		NoiseMode: 0xE4, VolEnv: []int8{14, 12, 10, 8, 6, 5, 4, 3, 2, 1, 0}, MacroRate: 2,
	},
	"psg_snare": {
		Name: "psg_snare", Desc: "Punchy white-noise PSG snare",
		NoiseMode: 0xE5, VolEnv: []int8{15, 13, 11, 8, 6, 4, 2, 0}, MacroRate: 1,
	},
	"psg_noise_ch2": {
		Name: "psg_noise_ch2", Desc: "Pitched white noise linked to PSG Tone Ch2",
		NoiseMode: 0xE7, LinkCh2: true, VolEnv: []int8{15, 12, 9, 6, 3, 1, 0}, MacroRate: 1,
	},
	"psg_laser": {
		Name: "psg_laser", Desc: "Arcade PSG laser sweep tone",
		VolEnv: []int8{15, 15, 14, 12, 9, 6, 3, 0}, MacroRate: 1,
	},
}

// LookupFMPreset returns a built-in YM2612 FM preset by name.
func LookupFMPreset(name string) (FMPresetSpec, bool) {
	p, ok := fmPresets[name]
	return p, ok
}

// LookupPSGPreset returns a built-in SN76489 PSG preset by name.
func LookupPSGPreset(name string) (PSGPresetSpec, bool) {
	p, ok := psgPresets[name]
	return p, ok
}

// ListFMPresets returns all built-in FM presets sorted by name.
func ListFMPresets() []FMPresetSpec {
	names := make([]string, 0, len(fmPresets))
	for k := range fmPresets {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]FMPresetSpec, 0, len(names))
	for _, n := range names {
		out = append(out, fmPresets[n])
	}
	return out
}

// ListPSGPresets returns all built-in PSG presets sorted by name.
func ListPSGPresets() []PSGPresetSpec {
	names := make([]string, 0, len(psgPresets))
	for k := range psgPresets {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]PSGPresetSpec, 0, len(names))
	for _, n := range names {
		out = append(out, psgPresets[n])
	}
	return out
}

// NoteToFreqHz returns the equal-tempered frequency in Hz for note 0..95 (0=C0, 48=C4, 57=A4=440Hz).
func NoteToFreqHz(note int) float64 {
	return 440.0 * math.Pow(2.0, float64(note-57)/12.0)
}

// FreqHzToYM2612 converts a frequency in Hz to Mega Drive NTSC YM2612 (block 0..7, fnum 0..2047).
func FreqHzToYM2612(hz float64) (block uint8, fnum uint16) {
	if hz <= 0 {
		return 0, 0
	}
	const ymClk = 53693175.0 / 7.0
	for b := uint8(0); b <= 7; b++ {
		f := hz * 144.0 * float64(uint32(1)<<(20-b)) / ymClk
		if f < 2048.0 || b == 7 {
			if f < 1 {
				f = 1
			}
			if f > 2047 {
				f = 2047
			}
			return b, uint16(math.Round(f))
		}
	}
	return 7, 2047
}

// FreqHzToPSGPeriod converts a frequency in Hz to a Mega Drive NTSC SN76489 10-bit divider (1..1023).
func FreqHzToPSGPeriod(hz float64) uint16 {
	if hz <= 0 {
		return 1023
	}
	const psgClk = 3579545.0
	p := int(math.Round(psgClk / (32.0 * hz)))
	if p < 1 {
		p = 1
	}
	if p > 1023 {
		p = 1023
	}
	return uint16(p)
}

// EncodeSweepReg precomputes the hardware start register value and signed per-tick
// register delta for OpSweepHz so the Z80 runtime performs zero Hz->register division.
// For FM channels, both endpoints share a single YM2612 block so linear stepping is
// smooth across up to 3+ octaves with zero block-wrap glitches.
func EncodeSweepReg(isPSG bool, startHz, endHz float64, dur uint8) (startReg uint16, step int16) {
	d := int(dur) - 1
	if d < 1 {
		d = 1
	}
	if isPSG {
		s := int(FreqHzToPSGPeriod(startHz))
		e := int(FreqHzToPSGPeriod(endHz))
		return uint16(s), int16((e - s) / d)
	}
	maxHz := startHz
	if endHz > maxHz {
		maxHz = endHz
	}
	blk, _ := FreqHzToYM2612(maxHz)
	const ymClk = 53693175.0 / 7.0
	scale := 144.0 * float64(uint32(1)<<(20-blk)) / ymClk
	clampF := func(hz float64) int {
		f := int(math.Round(hz * scale))
		if f < 1 {
			return 1
		}
		if f > 2047 {
			return 2047
		}
		return f
	}
	sf := clampF(startHz)
	ef := clampF(endHz)
	return (uint16(blk) << 11) | uint16(sf), int16((ef - sf) / d)
}

// BPMToTimerB computes an exact Mega Drive NTSC YM2612 Timer B latch byte (0..255)
// and hardware prescaler (tickDiv >= 1) for any BPM in [MinBPM, MaxBPM].
// Below ~33 BPM at 24 ticks/beat, tickDiv automatically scales to >= 2 so Timer B stays in range.
func BPMToTimerB(bpm, ticksPerBeat int) (timerB, tickDiv uint8) {
	if bpm < MinBPM {
		bpm = MinBPM
	}
	if bpm > MaxBPM {
		bpm = MaxBPM
	}
	if ticksPerBeat <= 0 {
		ticksPerBeat = 24
	}
	const ymTimerBaseHz = (53693175.0 / 7.0) / (144.0 * 16.0) // ~3329.190 Hz
	tickHz := float64(bpm) * float64(ticksPerBeat) / 60.0
	div := 1
	for ymTimerBaseHz/(tickHz*float64(div)) > 256.0 && div < 255 {
		div++
	}
	period := int(math.Round(ymTimerBaseHz / (tickHz * float64(div))))
	if period < 1 {
		period = 1
	}
	if period > 256 {
		period = 256
	}
	return uint8(256 - period), uint8(div)
}
