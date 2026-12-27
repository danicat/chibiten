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

package ebiten

import (
	"encoding/binary"
	"io"
	"math"
	"sync"
	"testing"
)

func simpleSinePatch(pan uint8) YMPatch {
	return YMPatch{
		ALG: 7,
		FB:  0,
		PAN: pan,
		Ops: [4]YMOperator{
			{MUL: 1, TL: 0, AR: 31, D1R: 0, D2R: 0, D1L: 0, RR: 10},
			{MUL: 1, TL: 127, AR: 31, RR: 15},
			{MUL: 1, TL: 127, AR: 31, RR: 15},
			{MUL: 1, TL: 127, AR: 31, RR: 15},
		},
	}
}

func brassLeadPatch(alg uint8, fb uint8, pan uint8) YMPatch {
	return YMPatch{
		ALG: alg,
		FB:  fb,
		PAN: pan,
		Ops: [4]YMOperator{
			{DT: 1, MUL: 1, TL: 28, RS: 1, AR: 28, D1R: 12, D2R: 2, D1L: 4, RR: 8},
			{DT: 0, MUL: 2, TL: 22, RS: 1, AR: 30, D1R: 10, D2R: 2, D1L: 3, RR: 8},
			{DT: 2, MUL: 1, TL: 24, RS: 0, AR: 26, D1R: 14, D2R: 3, D1L: 5, RR: 8},
			{DT: 0, MUL: 1, TL: 6, RS: 1, AR: 31, D1R: 8, D2R: 1, D1L: 2, RR: 9},
		},
	}
}

func goertzelMag(samples []float64, sampleRate, targetHz float64) float64 {
	n := len(samples)
	k := math.Round(float64(n) * targetHz / sampleRate)
	omega := (2.0 * math.Pi * k) / float64(n)
	coeff := 2.0 * math.Cos(omega)
	var q0, q1, q2 float64
	for _, x := range samples {
		q0 = coeff*q1 - q2 + x
		q2 = q1
		q1 = q0
	}
	realPart := q1 - q2*math.Cos(omega)
	imagPart := q2 * math.Sin(omega)
	return math.Sqrt(realPart*realPart+imagPart*imagPart) / (float64(n) * 0.5)
}

func TestYM2612SilencePitchPanAndFeedback(t *testing.T) {
	ym := NewYM2612Synth(44100)
	var zeroBuf [512]int16
	ym.RenderPCM16(zeroBuf[:])
	for i, s := range zeroBuf {
		if s != 0 {
			t.Fatalf("silenced YM2612 sample[%d] = %d, want 0", i, s)
		}
	}

	// Pitch accuracy check: block=4, fnum=1083 -> ~440.1 Hz on Left channel only.
	ym.SetPatch(0, simpleSinePatch(0x80))
	ym.SetFreq(0, 4, 1083)
	ym.KeyOn(0)

	pcm := make([]int16, 4096*2)
	ym.RenderPCM16(pcm)

	left := make([]float32, 4096)
	for i := 0; i < 4096; i++ {
		left[i] = float32(pcm[i*2]) / 32768.0
		if pcm[i*2+1] != 0 {
			t.Fatalf("expected silent right channel when pan=0x80, got %d at frame %d", pcm[i*2+1], i)
		}
	}
	freq := measureZeroCrossingFreq(left[256:], 44100)
	if math.Abs(freq-440.1) > 10.0 {
		t.Fatalf("YM2612 A4 pitch got %.2f Hz, want ~440.1 Hz", freq)
	}

	// Pan right-only on Part 2 channel 4 on a fresh synth -> exact 0 on Left channel.
	ymR := NewYM2612Synth(44100)
	ymR.SetPatch(4, simpleSinePatch(0x40))
	ymR.SetFreq(4, 5, 644) // ~523.4 Hz
	ymR.KeyOn(4)
	ymR.RenderPCM16(pcm)
	rightRMS := 0.0
	for i := 0; i < 4096; i++ {
		if pcm[i*2] != 0 {
			t.Fatalf("expected exact 0 left channel when pan=0x40, got %d at %d", pcm[i*2], i)
		}
		v := float64(pcm[i*2+1]) / 32768.0
		rightRMS += v * v
	}
	rightRMS = math.Sqrt(rightRMS / 4096.0)
	if rightRMS < 0.03 {
		t.Fatalf("expected active right channel RMS >= 0.03, got %v", rightRMS)
	}

	// Silence on playing synth decays filter tail smoothly to near zero without DC pop.
	ym.Silence()
	ym.RenderPCM16(pcm)
	if tail := math.Abs(float64(pcm[len(pcm)-2]) / 32768.0); tail > 0.002 {
		t.Fatalf("silenced left filter tail did not decay: %v", tail)
	}

	// Op1 feedback introduces harmonics (2nd harmonic energy > pure sine).
	ymNoFB := NewYM2612Synth(44100)
	ymFB := NewYM2612Synth(44100)
	ymNoFB.SetPatch(0, simpleSinePatch(0xC0))
	pFB := simpleSinePatch(0xC0)
	pFB.FB = 6
	ymFB.SetPatch(0, pFB)
	ymNoFB.SetFreq(0, 4, 1083)
	ymFB.SetFreq(0, 4, 1083)
	ymNoFB.KeyOn(0)
	ymFB.KeyOn(0)

	bufA := make([]int16, 4096*2)
	bufB := make([]int16, 4096*2)
	ymNoFB.RenderPCM16(bufA)
	ymFB.RenderPCM16(bufB)
	fA := make([]float64, 4096)
	fB := make([]float64, 4096)
	for i := 0; i < 4096; i++ {
		fA[i] = float64(bufA[i*2]) / 32768.0
		fB[i] = float64(bufB[i*2]) / 32768.0
	}
	h2NoFB := goertzelMag(fA[512:], 44100, 880.0)
	h2FB := goertzelMag(fB[512:], 44100, 880.0)
	if h2FB <= h2NoFB*3.0 || h2FB < 0.005 {
		t.Fatalf("expected FB=6 to generate strong 2nd harmonic: noFB=%v fb6=%v", h2NoFB, h2FB)
	}
}

func TestYM2612AllAlgorithmsEnvelopeAndWriteReg(t *testing.T) {
	for alg := uint8(0); alg < 8; alg++ {
		ym := NewYM2612Synth(44100)
		ym.SetPatch(0, brassLeadPatch(alg, 5, 0xC0))
		ym.SetFreq(0, 4, 900)
		ym.KeyOn(0)

		pcm := make([]int16, 2048*2)
		ym.RenderPCM16(pcm)
		sumSq := 0.0
		peak := 0.0
		for _, s := range pcm {
			v := float64(s) / 32768.0
			sumSq += v * v
			if a := math.Abs(v); a > peak {
				peak = a
			}
		}
		rms := math.Sqrt(sumSq / float64(len(pcm)))
		if rms < 0.01 || peak >= 0.99 {
			t.Fatalf("alg %d bad signal metrics: rms=%v peak=%v", alg, rms, peak)
		}
	}

	// Verify KeyOff release envelope decays smoothly toward 0.
	ym := NewYM2612Synth(44100)
	ym.SetPatch(0, YMPatch{
		ALG: 7,
		PAN: 0xC0,
		Ops: [4]YMOperator{
			{MUL: 1, TL: 0, AR: 31, D1R: 0, D2R: 0, D1L: 0, RR: 11},
			{MUL: 1, TL: 127, AR: 31, RR: 15},
			{MUL: 1, TL: 127, AR: 31, RR: 15},
			{MUL: 1, TL: 127, AR: 31, RR: 15},
		},
	})
	ym.SetFreq(0, 4, 1083)
	ym.KeyOn(0)
	activePCM := make([]int16, 1024*2)
	ym.RenderPCM16(activePCM)

	ym.KeyOff(0)
	relPCM := make([]int16, 16384*2)
	ym.RenderPCM16(relPCM)
	tailPeak := 0.0
	for _, s := range relPCM[len(relPCM)-1024:] {
		if a := math.Abs(float64(s) / 32768.0); a > tailPeak {
			tailPeak = a
		}
	}
	if tailPeak > 0.002 {
		t.Fatalf("release tail did not decay near zero: peak=%v", tailPeak)
	}

	// Verify raw WriteReg Part 2 frequency, patch, and key-on.
	ymReg := NewYM2612Synth(44100)
	ymReg.WriteReg(1, 0xB2, (4<<3)|7)    // ch 5 (part 1 chOff 2), FB=4 ALG=7
	ymReg.WriteReg(1, 0xB6, 0xC0)        // Pan L+R
	ymReg.WriteReg(1, 0x32, 0x01)        // Op1 MUL=1
	ymReg.WriteReg(1, 0x42, 0x00)        // Op1 TL=0
	ymReg.WriteReg(1, 0x52, 0x1F)        // Op1 AR=31
	ymReg.WriteReg(1, 0x82, 0x0F)        // Op1 RR=15
	ymReg.WriteReg(1, 0x4A, 0x7F)        // Op2 mute
	ymReg.WriteReg(1, 0x46, 0x7F)        // Op3 mute
	ymReg.WriteReg(1, 0x4E, 0x7F)        // Op4 mute
	ymReg.WriteReg(1, 0xA6, (4<<3)|0x04) // block 4 fnum hi
	ymReg.WriteReg(1, 0xA2, 0x3B)        // fnum lo -> 0x43B
	ymReg.WriteReg(0, 0x28, 0xF6)        // KeyOn ch 5 (chHw = 6)

	regPCM := make([]int16, 2048*2)
	ymReg.RenderPCM16(regPCM)
	regPeak := 0.0
	for _, s := range regPCM {
		if a := math.Abs(float64(s) / 32768.0); a > regPeak {
			regPeak = a
		}
	}
	if regPeak < 0.04 {
		t.Fatalf("WriteReg Part 2 ch 5 produced too quiet signal: peak=%v", regPeak)
	}
}

func TestAudioMixerFMAndPSGMixedMetrics(t *testing.T) {
	psg := NewPSGSynth(44100)
	ym := NewYM2612Synth(44100)
	mixer := NewAudioMixer(psg, ym)

	// Drive 6 FM channels across Part 1 & Part 2 + PSG tone & noise simultaneously.
	freqs := [6]struct {
		block uint8
		fnum  uint16
	}{
		{4, 644},  // ~261.7 Hz
		{4, 811},  // ~329.6 Hz
		{4, 964},  // ~391.8 Hz
		{3, 644},  // ~130.9 Hz
		{5, 644},  // ~523.4 Hz
		{4, 1083}, // ~440.1 Hz
	}
	for ch := uint8(0); ch < 6; ch++ {
		ym.SetPatch(ch, brassLeadPatch(ch%8, 5, 0xC0))
		ym.SetFreq(ch, freqs[ch].block, freqs[ch].fnum)
		ym.KeyOn(ch)
	}
	psg.SetTone(0, 127, 3) // ~880.8 Hz
	psg.SetTone(1, 254, 4) // ~440.4 Hz
	psg.SetNoise(4, 6)

	for f := 0; f < 4; f++ {
		mixer.StepFrame()
	}

	stream := mixer.StreamF32()
	buf := make([]byte, 4096*8)
	if _, err := io.ReadFull(stream, buf); err != nil {
		t.Fatalf("ReadFull mixer stream: %v", err)
	}

	mono := make([]float64, 4096)
	sumSq := 0.0
	sumDC := 0.0
	peak := 0.0
	maxStep := 0.0
	for i := 0; i < 4096; i++ {
		l := float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[i*8 : i*8+4])))
		r := float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[i*8+4 : i*8+8])))
		if math.IsNaN(l) || math.IsInf(l, 0) || math.IsNaN(r) || math.IsInf(r, 0) {
			t.Fatalf("non-finite mixer sample at %d: (%v, %v)", i, l, r)
		}
		mono[i] = 0.5 * (l + r)
		sumSq += l*l + r*r
		sumDC += mono[i]
		if a := math.Abs(l); a > peak {
			peak = a
		}
		if a := math.Abs(r); a > peak {
			peak = a
		}
		if i > 0 {
			if d := math.Abs(mono[i] - mono[i-1]); d > maxStep {
				maxStep = d
			}
		}
	}

	rms := math.Sqrt(sumSq / float64(4096*2))
	dc := math.Abs(sumDC / float64(4096))
	if rms < 0.05 {
		t.Fatalf("mixed FM+PSG RMS too low: %v", rms)
	}
	if peak >= 0.99 {
		t.Fatalf("mixed FM+PSG peak exceeded clipping threshold: %v", peak)
	}
	if dc >= 0.01 {
		t.Fatalf("mixed FM+PSG DC offset too high: %v", dc)
	}
	if maxStep > 0.7 {
		t.Fatalf("unexpected click/discontinuity in mixed output: maxStep=%v", maxStep)
	}

	// Spectrum check: confirm presence of both FM chord (261.7 Hz) and PSG tone (880.8 Hz).
	specFM := goertzelMag(mono[512:], 44100, 261.7)
	specPSG := goertzelMag(mono[512:], 44100, 880.8)
	if specFM < 0.005 || specPSG < 0.005 {
		t.Fatalf("expected spectral energy at FM(261.7)=%v and PSG(880.8)=%v", specFM, specPSG)
	}
}

func TestYM2612FB5PatchStability(t *testing.T) {
	patches := []struct {
		name  string
		patch YMPatch
		block uint8
		fnum  uint16
		f0Hz  float64
	}{
		{
			name: "ym2612_bass_fb5",
			patch: YMPatch{
				ALG: 2,
				FB:  5,
				PAN: 0xC0,
				Ops: [4]YMOperator{
					{DT: 1, MUL: 1, TL: 19, RS: 1, AR: 31, D1R: 13, D2R: 3, D1L: 3, RR: 8},
					{DT: 2, MUL: 2, TL: 25, RS: 2, AR: 31, D1R: 19, D2R: 8, D1L: 8, RR: 9},
					{DT: 5, MUL: 1, TL: 20, RS: 1, AR: 31, D1R: 14, D2R: 4, D1L: 4, RR: 8},
					{DT: 0, MUL: 1, TL: 0, RS: 1, AR: 31, D1R: 8, D2R: 1, D1L: 1, RR: 8},
				},
			},
			block: 3,
			fnum:  1083, // ~220.0 Hz (A3)
			f0Hz:  220.0,
		},
		{
			name: "ym2612_guitar_fb5",
			patch: YMPatch{
				ALG: 2,
				FB:  5,
				PAN: 0xC0,
				Ops: [4]YMOperator{
					{DT: 2, MUL: 1, TL: 17, RS: 1, AR: 31, D1R: 7, D2R: 1, D1L: 2, RR: 8},
					{DT: 5, MUL: 2, TL: 20, RS: 1, AR: 31, D1R: 9, D2R: 2, D1L: 2, RR: 8},
					{DT: 1, MUL: 1, TL: 18, RS: 1, AR: 31, D1R: 8, D2R: 1, D1L: 2, RR: 8},
					{DT: 0, MUL: 1, TL: 1, RS: 1, AR: 31, D1R: 6, D2R: 1, D1L: 1, RR: 7},
				},
			},
			block: 4,
			fnum:  1083, // ~440.1 Hz (A4)
			f0Hz:  440.1,
		},
		{
			name: "ym2612_brass_fb5",
			patch: YMPatch{
				ALG: 4,
				FB:  5,
				PAN: 0xC0,
				Ops: [4]YMOperator{
					{DT: 2, MUL: 1, TL: 18, RS: 1, AR: 22, D1R: 8, D2R: 1, D1L: 2, RR: 7},
					{DT: 0, MUL: 1, TL: 7, RS: 1, AR: 26, D1R: 8, D2R: 1, D1L: 1, RR: 7},
					{DT: 6, MUL: 2, TL: 20, RS: 1, AR: 21, D1R: 9, D2R: 1, D1L: 2, RR: 7},
					{DT: 0, MUL: 1, TL: 9, RS: 1, AR: 25, D1R: 8, D2R: 1, D1L: 1, RR: 7},
				},
			},
			block: 4,
			fnum:  1083,
			f0Hz:  440.1,
		},
	}

	for _, tc := range patches {
		t.Run(tc.name, func(t *testing.T) {
			ym := NewYM2612Synth(44100)
			ym.SetPatch(0, tc.patch)
			ym.SetFreq(0, tc.block, tc.fnum)
			ym.KeyOn(0)

			const totalSamples = 16384
			pcm := make([]int16, totalSamples*2)
			ym.RenderPCM16(pcm)

			mono := make([]float64, totalSamples)
			sumSq := 0.0
			for i := 0; i < totalSamples; i++ {
				v := float64(pcm[i*2]) / 32768.0
				mono[i] = v
				sumSq += v * v
			}
			rms := math.Sqrt(sumSq / float64(totalSamples))
			if rms < 0.015 {
				t.Fatalf("%s RMS too low: %v", tc.name, rms)
			}

			steady := mono[4096:]
			fundMag := goertzelMag(steady, 44100, tc.f0Hz)
			if fundMag < 0.01 {
				t.Fatalf("%s fundamental at %.1f Hz too weak: %v", tc.name, tc.f0Hz, fundMag)
			}

			// Verify no chaotic sub-harmonic rumble / low-frequency noise below f0.
			for _, subHz := range []float64{30.0, 50.0, 75.0, tc.f0Hz * 0.5, tc.f0Hz * 0.7} {
				subMag := goertzelMag(steady, 44100, subHz)
				if subMag > fundMag*0.08 {
					t.Fatalf("%s sub-harmonic energy at %.1f Hz too high: sub=%v fund=%v (ratio=%.3f)",
						tc.name, subHz, subMag, fundMag, subMag/fundMag)
				}
			}

			// Verify instant AR=31 KeyOn retrigger mid-note stays click-free via the 8-sample ramp.
			ym.KeyOff(0)
			ym.KeyOn(0)
			retrigPCM := make([]int16, 1024*2)
			ym.RenderPCM16(retrigPCM)
			maxStep := 0.0
			prev := mono[totalSamples-1]
			for i := 0; i < 1024; i++ {
				cur := float64(retrigPCM[i*2]) / 32768.0
				if d := math.Abs(cur - prev); d > maxStep {
					maxStep = d
				}
				prev = cur
			}
			if maxStep >= 0.08 {
				t.Fatalf("%s retrigger click step too large: maxStep=%v", tc.name, maxStep)
			}
		})
	}
}

func TestAudioMixerIrregularWASMBurstsAndAdaptiveDrift(t *testing.T) {
	psg := NewPSGSynth(44100)
	ym := NewYM2612Synth(44100)
	mixer := NewAudioMixer(psg, ym)
	spf := mixer.SamplesPerFrame()

	if mixer.ringCap != 24*spf || mixer.maxQueued != 12*spf {
		t.Fatalf("unexpected ring sizing: cap=%d maxQueued=%d (want %d, %d)",
			mixer.ringCap, mixer.maxQueued, 24*spf, 12*spf)
	}

	// Steady harmonic patch + PSG tone so any click or phase jump stands out clearly.
	ym.SetPatch(0, brassLeadPatch(2, 5, 0xC0))
	ym.SetFreq(0, 4, 1083)
	ym.KeyOn(0)
	psg.SetTone(0, 254, 6)

	stream := mixer.StreamF32()

	readSamples := func(count int) []float32 {
		t.Helper()
		buf := make([]byte, count*8)
		if _, err := io.ReadFull(stream, buf); err != nil {
			t.Fatalf("ReadFull(%d) failed: %v", count, err)
		}
		out := make([]float32, count*2)
		for i := 0; i < count; i++ {
			out[i*2] = math.Float32frombits(binary.LittleEndian.Uint32(buf[i*8 : i*8+4]))
			out[i*2+1] = math.Float32frombits(binary.LittleEndian.Uint32(buf[i*8+4 : i*8+8]))
		}
		return out
	}

	// 1. High-water adaptive speed-up (ringLen > 7*spf -> 1.004x drainage).
	for f := 0; f < 10; f++ {
		mixer.StepFrame()
	}
	beforeHigh := mixer.ringLen
	if beforeHigh <= 7*spf {
		t.Fatalf("expected ringLen > 7*spf before drift test, got %d", beforeHigh)
	}
	highSamples := readSamples(1000)
	consumedHigh := beforeHigh - mixer.ringLen
	if consumedHigh < 1003 || consumedHigh > 1005 {
		t.Fatalf("expected ~1004 samples drained at 1.004x speed-up, drained %d", consumedHigh)
	}

	// 2. Low-water adaptive slow-down (ringLen < 2*spf -> 0.996x drainage).
	for mixer.ringLen >= 2*spf {
		_ = readSamples(spf)
	}
	beforeLow := mixer.ringLen
	if beforeLow < 500 || beforeLow >= 2*spf {
		t.Fatalf("unexpected ringLen before low-water check: %d", beforeLow)
	}
	lowSamples := readSamples(500)
	consumedLow := beforeLow - mixer.ringLen
	if consumedLow < 497 || consumedLow > 499 {
		t.Fatalf("expected ~498 samples drained at 0.996x slow-down, drained %d", consumedLow)
	}

	// 3. Irregular WASM bursts: varying StepFrame bursts, Read sizes, overflow crossfade, and underrun.
	burstFrames := []int{3, 0, 2, 1, 0, 4, 1, 0, 14, 0, 0, 2, 1, 0, 0, 0, 2}
	readSizes := []int{512, 256, 384, 128, 768, 512, 640, 256, 512, 1024, 1024, 384, 512, 1024, 1024, 512, 512}

	var streamSamples []float32
	streamSamples = append(streamSamples, highSamples...)
	streamSamples = append(streamSamples, lowSamples...)

	for i := range burstFrames {
		for f := 0; f < burstFrames[i]; f++ {
			mixer.StepFrame()
		}
		streamSamples = append(streamSamples, readSamples(readSizes[i])...)
	}

	var sumDC, maxStepL, maxStepR float64
	n := len(streamSamples) / 2
	for i := 0; i < n; i++ {
		l := float64(streamSamples[i*2])
		r := float64(streamSamples[i*2+1])
		if math.IsNaN(l) || math.IsInf(l, 0) || math.IsNaN(r) || math.IsInf(r, 0) {
			t.Fatalf("non-finite sample at %d: (%v, %v)", i, l, r)
		}
		sumDC += 0.5 * (l + r)
		if i > 0 {
			if d := math.Abs(l - float64(streamSamples[(i-1)*2])); d > maxStepL {
				maxStepL = d
			}
			if d := math.Abs(r - float64(streamSamples[(i-1)*2+1])); d > maxStepR {
				maxStepR = d
			}
		}
	}
	dc := math.Abs(sumDC / float64(n))
	if dc >= 0.01 {
		t.Fatalf("irregular burst DC offset too high: %v", dc)
	}
	if maxStepL >= 0.08 || maxStepR >= 0.08 {
		t.Fatalf("click spike detected during irregular bursts: maxStepL=%v maxStepR=%v", maxStepL, maxStepR)
	}
}

func TestYM2612WriteReg0x28Op2Op3SlotMapping(t *testing.T) {
	ym := NewYM2612Synth(44100)
	ym.SetPatch(0, YMPatch{
		ALG: 7,
		PAN: 0xC0,
		Ops: [4]YMOperator{
			{MUL: 1, TL: 0, AR: 31, D1L: 0, RR: 15},
			{MUL: 1, TL: 0, AR: 31, D1L: 0, RR: 15},
			{MUL: 1, TL: 0, AR: 31, D1L: 0, RR: 15},
			{MUL: 1, TL: 0, AR: 31, D1L: 0, RR: 15},
		},
	})
	ym.SetFreq(0, 4, 1083)

	// Bit 5 (0x20) must key ONLY Op2 (index 1), not Op3 (index 2).
	ym.WriteReg(0, 0x28, 0x20)
	if !ym.ch[0].ops[1].keyOn || ym.ch[0].ops[0].keyOn || ym.ch[0].ops[2].keyOn || ym.ch[0].ops[3].keyOn {
		t.Fatalf("0x28=0x20 keyOn mismatch: [op1=%v op2=%v op3=%v op4=%v]",
			ym.ch[0].ops[0].keyOn, ym.ch[0].ops[1].keyOn, ym.ch[0].ops[2].keyOn, ym.ch[0].ops[3].keyOn)
	}

	// Bit 6 (0x40) must key ONLY Op3 (index 2), leaving Op2 keyed off.
	ym.WriteReg(0, 0x28, 0x40)
	if !ym.ch[0].ops[2].keyOn || ym.ch[0].ops[0].keyOn || ym.ch[0].ops[1].keyOn || ym.ch[0].ops[3].keyOn {
		t.Fatalf("0x28=0x40 keyOn mismatch: [op1=%v op2=%v op3=%v op4=%v]",
			ym.ch[0].ops[0].keyOn, ym.ch[0].ops[1].keyOn, ym.ch[0].ops[2].keyOn, ym.ch[0].ops[3].keyOn)
	}
}

func TestAudioMixerPrewarmDrainAndUnderrunDecay(t *testing.T) {
	psg := NewPSGSynth(44100)
	ym := NewYM2612Synth(44100)
	mixer := NewAudioMixer(psg, ym)
	spf := mixer.SamplesPerFrame()

	mixer.Prewarm(3)
	if mixer.ringLen != 3*spf {
		t.Fatalf("Prewarm(3) ringLen = %d, want %d", mixer.ringLen, 3*spf)
	}
	stream := mixer.StreamF32()
	preBuf := make([]byte, 3*spf*8)
	if _, err := io.ReadFull(stream, preBuf); err != nil {
		t.Fatalf("ReadFull prewarm: %v", err)
	}
	for i := 0; i < 3*spf; i++ {
		l := math.Float32frombits(binary.LittleEndian.Uint32(preBuf[i*8 : i*8+4]))
		r := math.Float32frombits(binary.LittleEndian.Uint32(preBuf[i*8+4 : i*8+8]))
		if l != 0 || r != 0 {
			t.Fatalf("prewarm sample %d non-zero: (%v, %v)", i, l, r)
		}
	}

	// Drive active PSG white noise and verify ringLen==1 drains cleanly and true underrun decays without advancing LFSR.
	psg.SetNoise(4, 1)
	mixer.StepFrame()
	// Drain down to ringLen == 1 with non-zero readFrac.
	mixer.mu.Lock()
	mixer.ringHead = (mixer.ringHead + mixer.ringLen - 1) % mixer.ringCap
	mixer.ringLen = 1
	mixer.readFrac = 0.25
	lfsrBefore := psg.noiseLFSR
	mixer.mu.Unlock()

	var oneSample [8]byte
	for step := 0; step < 3 && mixer.ringLen > 0; step++ {
		if _, err := io.ReadFull(stream, oneSample[:]); err != nil {
			t.Fatalf("drain ringLen==1 failed: %v", err)
		}
	}
	if mixer.ringLen != 0 {
		t.Fatalf("ringLen stuck at %d instead of draining to 0", mixer.ringLen)
	}

	// Read 256 underrun samples and verify LFSR stays frozen and output decays smoothly toward 0.
	underrunBuf := make([]byte, 256*8)
	if _, err := io.ReadFull(stream, underrunBuf); err != nil {
		t.Fatalf("ReadFull underrun: %v", err)
	}
	if psg.noiseLFSR != lfsrBefore {
		t.Fatalf("underrun advanced frozen PSG LFSR: got 0x%04X want 0x%04X", psg.noiseLFSR, lfsrBefore)
	}
	tailL := math.Float32frombits(binary.LittleEndian.Uint32(underrunBuf[255*8 : 255*8+4]))
	if math.Abs(float64(tailL)) > 1e-4 {
		t.Fatalf("underrun output did not decay toward 0: tail=%v", tailL)
	}
}

func TestYM2612LFOAmplitudeAndPitchModulation(t *testing.T) {
	// Invalid LFO frequency must fail fast.
	func() {
		ym := NewYM2612Synth(44100)
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic on invalid LFO freq")
			}
		}()
		ym.SetLFO(true, 8)
	}()

	// 1. Hardware AM attenuation varies output envelope across LFO steps, scaled by AMS.
	measureAMRatio := func(ams uint8, amOp uint8, lfoOn bool) float64 {
		ym := NewYM2612Synth(44100)
		if lfoOn {
			ym.SetLFO(true, 5) // ~9.5 Hz LFO (~4660 output samples per cycle)
		}
		p := simpleSinePatch(0xC0 | ((ams & 0x03) << 4))
		p.Ops[0].AM = amOp
		ym.SetPatch(0, p)
		ym.SetFreq(0, 4, 1083)
		ym.KeyOn(0)

		// Skip initial 8-sample ramp and HP filter settle, then measure 10 consecutive 512-sample chunks (~116 ms > 1 LFO period).
		skip := make([]int16, 1024*2)
		ym.RenderPCM16(skip)

		minRMS := math.MaxFloat64
		maxRMS := 0.0
		chunk := make([]int16, 512*2)
		for k := 0; k < 10; k++ {
			ym.RenderPCM16(chunk)
			sumSq := 0.0
			for i := 0; i < 512; i++ {
				v := float64(chunk[i*2]) / 32768.0
				sumSq += v * v
			}
			rms := math.Sqrt(sumSq / 512.0)
			if rms < minRMS {
				minRMS = rms
			}
			if rms > maxRMS {
				maxRMS = rms
			}
		}
		return maxRMS / minRMS
	}

	ratioOff := measureAMRatio(3, 1, false)
	ratioNoAMOp := measureAMRatio(3, 0, true)
	ratioAMS0 := measureAMRatio(0, 1, true)
	ratioAMS1 := measureAMRatio(1, 1, true)
	ratioAMS2 := measureAMRatio(2, 1, true)
	ratioAMS3 := measureAMRatio(3, 1, true)

	if ratioOff > 1.03 || ratioNoAMOp > 1.03 || ratioAMS0 > 1.03 {
		t.Fatalf("expected flat amplitude without AM active: off=%.3f noAMOp=%.3f ams0=%.3f", ratioOff, ratioNoAMOp, ratioAMS0)
	}
	if !(ratioAMS1 > 1.08 && ratioAMS2 > ratioAMS1*1.3 && ratioAMS3 > ratioAMS2*1.3) {
		t.Fatalf("expected increasing AM depth across AMS 1..3: ams1=%.3f ams2=%.3f ams3=%.3f", ratioAMS1, ratioAMS2, ratioAMS3)
	}

	// 2. Hardware PM pitch modulation sweeps frequency above and below base fnum (~440.1 Hz).
	ymPM := NewYM2612Synth(44100)
	ymPM.WriteReg(0, 0x22, 0x0E) // enable LFO freq 6 (~48 Hz)
	if !ymPM.lfoEnabled || ymPM.lfoFreq != 6 {
		t.Fatalf("WriteReg 0x22=0x0E state mismatch: enabled=%v freq=%d", ymPM.lfoEnabled, ymPM.lfoFreq)
	}
	ymPM.SetPatch(0, simpleSinePatch(0xC7)) // PMS = 7 (+/- 80 cents)
	ymPM.SetFreq(0, 4, 1083)
	ymPM.KeyOn(0)

	skip := make([]int16, 1024*2)
	ymPM.RenderPCM16(skip)

	minFreq := math.MaxFloat64
	maxFreq := 0.0
	win := make([]int16, 256*2)
	winF := make([]float32, 256)
	for k := 0; k < 12; k++ {
		ymPM.RenderPCM16(win)
		for i := 0; i < 256; i++ {
			winF[i] = float32(win[i*2]) / 32768.0
		}
		f := measureZeroCrossingFreq(winF, 44100)
		if f < minFreq {
			minFreq = f
		}
		if f > maxFreq {
			maxFreq = f
		}
	}
	if minFreq > 428.0 || maxFreq < 452.0 {
		t.Fatalf("expected PMS=7 pitch swing around 440.1 Hz, got min=%.2f Hz max=%.2f Hz", minFreq, maxFreq)
	}

	// Disabling LFO via WriteReg 0x22 resets LFO phase and restores steady 440.1 Hz pitch.
	ymPM.WriteReg(0, 0x22, 0x00)
	if ymPM.lfoEnabled || ymPM.lfoDiv != 0 || ymPM.lfoStep != 0 {
		t.Fatalf("WriteReg 0x22=0x00 did not reset LFO state: enabled=%v div=%d step=%d",
			ymPM.lfoEnabled, ymPM.lfoDiv, ymPM.lfoStep)
	}
	steadyBuf := make([]int16, 2048*2)
	ymPM.RenderPCM16(steadyBuf)
	steadyF := make([]float32, 2048)
	for i := 0; i < 2048; i++ {
		steadyF[i] = float32(steadyBuf[i*2]) / 32768.0
	}
	steadyHz := measureZeroCrossingFreq(steadyF[256:], 44100)
	if math.Abs(steadyHz-440.1) > 4.0 {
		t.Fatalf("expected steady 440.1 Hz after LFO off, got %.2f Hz", steadyHz)
	}
}

func TestYM2612Ch3SpecialModeAndKeyMask(t *testing.T) {
	ym := NewYM2612Synth(44100)
	ym.SetPatch(2, YMPatch{
		ALG: 7,
		FB:  0,
		PAN: 0xC0,
		Ops: [4]YMOperator{
			{MUL: 1, TL: 6, AR: 31, D1R: 0, D2R: 0, D1L: 0, RR: 15},
			{MUL: 1, TL: 6, AR: 31, D1R: 0, D2R: 0, D1L: 0, RR: 15},
			{MUL: 1, TL: 6, AR: 31, D1R: 0, D2R: 0, D1L: 0, RR: 15},
			{MUL: 1, TL: 6, AR: 31, D1R: 0, D2R: 0, D1L: 0, RR: 15},
		},
	})

	// Program Ch3 Special Mode via raw WriteReg calls (0x27=0x40, 0xAD/0xA9, 0xAE/0xAA, 0xAC/0xA8, 0xA6/0xA2).
	ym.WriteReg(0, 0x27, 0x40)
	ym.WriteReg(0, 0xAD, (4<<3)|0x02) // Op1: block 4, fnum 644 (0x284, ~261.7 Hz)
	ym.WriteReg(0, 0xA9, 0x84)
	ym.WriteReg(0, 0xAE, (4<<3)|0x03) // Op2: block 4, fnum 811 (0x32B, ~329.6 Hz)
	ym.WriteReg(0, 0xAA, 0x2B)
	ym.WriteReg(0, 0xAC, (4<<3)|0x03) // Op3: block 4, fnum 964 (0x3C4, ~391.8 Hz)
	ym.WriteReg(0, 0xA8, 0xC4)
	ym.WriteReg(0, 0xA6, (5<<3)|0x02) // Op4: block 5, fnum 644 (0x284, ~523.4 Hz)
	ym.WriteReg(0, 0xA2, 0x84)

	ym.KeyMask(2, 0x0F)

	pcm := make([]int16, 4096*2)
	ym.RenderPCM16(pcm)
	mono := make([]float64, 4096)
	for i := 0; i < 4096; i++ {
		mono[i] = float64(pcm[i*2]) / 32768.0
	}
	freqs := []float64{261.7, 329.6, 391.8, 523.4}
	for idx, f := range freqs {
		mag := goertzelMag(mono[512:], 44100, f)
		if mag < 0.03 {
			t.Fatalf("Ch3 Special Op%d at %.1f Hz too weak: mag=%v", idx+1, f, mag)
		}
	}

	// KeyMask(2, 0x05) keeps Op1 and Op3 active while releasing Op2 and Op4.
	ym.KeyMask(2, 0x05)
	ym.RenderPCM16(pcm) // decay fast RR=15
	ym.RenderPCM16(pcm)
	for i := 0; i < 4096; i++ {
		mono[i] = float64(pcm[i*2]) / 32768.0
	}
	if m1 := goertzelMag(mono[512:], 44100, 261.7); m1 < 0.03 {
		t.Fatalf("Op1 (261.7 Hz) dropped after KeyMask 0x05: %v", m1)
	}
	if m2 := goertzelMag(mono[512:], 44100, 329.6); m2 > 0.002 {
		t.Fatalf("Op2 (329.6 Hz) did not release after KeyMask 0x05: %v", m2)
	}
	if m3 := goertzelMag(mono[512:], 44100, 391.8); m3 < 0.03 {
		t.Fatalf("Op3 (391.8 Hz) dropped after KeyMask 0x05: %v", m3)
	}
	if m4 := goertzelMag(mono[512:], 44100, 523.4); m4 > 0.002 {
		t.Fatalf("Op4 (523.4 Hz) did not release after KeyMask 0x05: %v", m4)
	}

	// Disabling Ch3 Special Mode via SetCh3Mode(false) collapses all 4 operators back to Ch3 frequency (~523.4 Hz).
	ym.SetCh3Mode(false)
	ym.SetCh3OpFreq(3, 5, 644) // updates Ch3/Op4 frequency
	ym.KeyMask(2, 0x00)
	ym.KeyMask(2, 0x0F)
	ym.RenderPCM16(pcm)
	for i := 0; i < 4096; i++ {
		mono[i] = float64(pcm[i*2]) / 32768.0
	}
	mC5 := goertzelMag(mono[512:], 44100, 523.4)
	if mC5 < 0.08 {
		t.Fatalf("expected combined Ch3 523.4 Hz energy in normal mode, got %v", mC5)
	}
	if mC4 := goertzelMag(mono[512:], 44100, 261.7); mC4 > mC5*0.1 {
		t.Fatalf("unexpected Op1 261.7 Hz energy in normal Ch3 mode: c4=%v c5=%v", mC4, mC5)
	}

	// Silence resets LFO and Ch3 Special state.
	ym.SetLFO(true, 4)
	ym.SetCh3Mode(true)
	ym.Silence()
	if ym.lfoEnabled || ym.ch3Special || ym.ch3OpFnum != ([4]uint16{}) {
		t.Fatalf("Silence did not reset LFO/Ch3 Special state")
	}

	// Invalid arguments fail fast.
	for _, bad := range []func(){
		func() { ym.SetCh3OpFreq(4, 4, 644) },
		func() { ym.KeyMask(6, 0x0F) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid argument")
				}
			}()
			bad()
		}()
	}
}

func TestYM2612SSGEGAllModesAndKeyOff(t *testing.T) {
	// Verify KeyOn initializes ssgInv from SSG bit 2 and clears ssgHold.
	for _, tc := range []struct {
		ssg     uint8
		wantInv bool
	}{
		{0x08, false},
		{0x0A, false},
		{0x0C, true},
		{0x0E, true},
	} {
		ym := NewYM2612Synth(44100)
		p := simpleSinePatch(0xC0)
		p.Ops[0].SSG = tc.ssg
		p.Ops[0].D1R = 24
		p.Ops[0].D2R = 24
		p.Ops[0].D1L = 15 // sustain=992 > 512 to exercise Decay1 SSG wrap too
		ym.SetPatch(0, p)
		ym.SetFreq(0, 4, 1083)
		ym.KeyOn(0)

		o := &ym.ch[0].ops[0]
		if o.ssgInv != tc.wantInv || o.ssgHold {
			t.Fatalf("SSG=0x%02X KeyOn state = (inv=%v, hold=%v), want (inv=%v, hold=false)",
				tc.ssg, o.ssgInv, o.ssgHold, tc.wantInv)
		}
	}

	// Verify looping modes (0x08 saw down, 0x0A tri, 0x0C saw up, 0x0E inv tri) reset envLevel=0 and toggle ssgInv per ALT.
	loopCases := []struct {
		ssg       uint8
		initInv   bool
		wantTogg  bool
	}{
		{ssg: 0x08, initInv: false, wantTogg: false},
		{ssg: 0x0A, initInv: false, wantTogg: true},
		{ssg: 0x0C, initInv: true, wantTogg: false},
		{ssg: 0x0E, initInv: true, wantTogg: true},
	}
	for _, tc := range loopCases {
		ym := NewYM2612Synth(44100)
		p := simpleSinePatch(0xC0)
		p.Ops[0].SSG = tc.ssg
		p.Ops[0].D1R = 28
		p.Ops[0].D2R = 28
		p.Ops[0].D1L = 15
		ym.SetPatch(0, p)
		ym.SetFreq(0, 4, 1083)
		ym.KeyOn(0)

		o := &ym.ch[0].ops[0]
		flipped := false
		looped := false
		prevLevel := o.envLevel
		for step := 0; step < 600; step++ {
			ym.stepEnvelopeLocked()
			if o.ssgHold {
				t.Fatalf("SSG=0x%02X unexpectedly entered ssgHold", tc.ssg)
			}
			if o.ssgInv != tc.initInv {
				flipped = true
			}
			if o.envLevel < prevLevel {
				looped = true
			}
			prevLevel = o.envLevel
		}
		if !looped {
			t.Fatalf("SSG=0x%02X did not loop envLevel", tc.ssg)
		}
		if flipped != tc.wantTogg {
			t.Fatalf("SSG=0x%02X ssgInv toggle=%v, want %v", tc.ssg, flipped, tc.wantTogg)
		}
	}

	// Verify HOLD modes (0x09 quiet, 0x0B loud, 0x0D loud, 0x0F quiet) freeze output properly and clear ssgHold on KeyOff.
	holdCases := []struct {
		ssg       uint8
		wantLoud  bool
		wantFinal bool
	}{
		{ssg: 0x09, wantLoud: false, wantFinal: false}, // ATT=0, ALT=0 -> holds quiet
		{ssg: 0x0B, wantLoud: true, wantFinal: true},   // ATT=0, ALT=1 -> inverts once, holds loud
		{ssg: 0x0D, wantLoud: true, wantFinal: true},   // ATT=1, ALT=0 -> stays inverted, holds loud
		{ssg: 0x0F, wantLoud: false, wantFinal: false}, // ATT=1, ALT=1 -> un-inverts once, holds quiet
	}
	for _, tc := range holdCases {
		ym := NewYM2612Synth(44100)
		p := simpleSinePatch(0xC0)
		p.Ops[0].SSG = tc.ssg
		p.Ops[0].D1R = 28
		p.Ops[0].D2R = 28
		p.Ops[0].D1L = 4
		p.Ops[0].RR = 12
		ym.SetPatch(0, p)
		ym.SetFreq(0, 4, 1083)
		ym.KeyOn(0)

		o := &ym.ch[0].ops[0]
		for step := 0; step < 400 && !o.ssgHold; step++ {
			ym.stepEnvelopeLocked()
		}
		if !o.ssgHold || o.ssgInv != tc.wantFinal {
			t.Fatalf("SSG=0x%02X did not reach expected hold state: hold=%v inv=%v wantInv=%v",
				tc.ssg, o.ssgHold, o.ssgInv, tc.wantFinal)
		}
		// Advance more steps to ensure hold stays frozen and doesn't flip again.
		for step := 0; step < 100; step++ {
			ym.stepEnvelopeLocked()
		}
		if !o.ssgHold || o.ssgInv != tc.wantFinal {
			t.Fatalf("SSG=0x%02X hold mutated on further ticks: hold=%v inv=%v", tc.ssg, o.ssgHold, o.ssgInv)
		}

		pcm := make([]int16, 1024*2)
		ym.RenderPCM16(pcm)
		peak := 0.0
		for _, s := range pcm[512:] {
			if a := math.Abs(float64(s) / 32768.0); a > peak {
				peak = a
			}
		}
		if tc.wantLoud && peak < 0.05 {
			t.Fatalf("SSG=0x%02X expected loud hold, got peak=%v", tc.ssg, peak)
		}
		if !tc.wantLoud && peak > 1e-4 {
			t.Fatalf("SSG=0x%02X expected silent hold, got peak=%v", tc.ssg, peak)
		}

		// KeyOff clears ssgHold and decays cleanly to silence.
		ym.KeyOff(0)
		if o.ssgHold {
			t.Fatalf("SSG=0x%02X KeyOff did not clear ssgHold", tc.ssg)
		}
		rel := make([]int16, 4096*2)
		ym.RenderPCM16(rel)
		relTail := math.Abs(float64(rel[len(rel)-2]) / 32768.0)
		if relTail > 0.001 {
			t.Fatalf("SSG=0x%02X did not decay to silence after KeyOff: tail=%v", tc.ssg, relTail)
		}
	}
}

func TestAudioMixerSubFrameCoprocSlicingAndConcurrency(t *testing.T) {
	// 1. Fixed ~64-sample slicing (NextEventCycles == nil) across partial-frame RenderPCM16 chunks.
	t.Run("FixedSliceZeroDrift", func(t *testing.T) {
		psg := NewPSGSynth(44100)
		ym := NewYM2612Synth(44100)
		mixer := NewAudioMixer(psg, ym)
		if ym.AttachedMixer() != mixer {
			t.Fatal("expected ym.AttachedMixer() == mixer")
		}

		var totalCycles uint64
		var stepCalls int
		mixer.SetSubFrameCoproc(SubFrameCoproc{
			StepCycles: func(cycles uint32, sym *YM2612Synth, spsg *PSGSynth) {
				stepCalls++
				totalCycles += uint64(cycles)
				// Calling WriteReg/WriteByte inside StepCycles proves synth locks are NOT held.
				sym.WriteReg(0, 0x2B, 0x80)
				sym.WriteReg(0, 0x2A, uint8(0x80+(stepCalls&0x3F)))
				if err := spsg.WriteByte(0x9F); err != nil {
					t.Errorf("WriteByte failed: %v", err)
				}
			},
		})

		// 7 * 105 = 735 stereo samples = exactly 1 frame = exactly 127,841 YM2612 cycles.
		chunk := make([]int16, 105*2)
		for i := 0; i < 7; i++ {
			mixer.RenderPCM16(chunk)
		}
		if totalCycles != mixerFrameYMCycles {
			t.Fatalf("partial-frame fixed-slice cycles = %d, want %d", totalCycles, mixerFrameYMCycles)
		}
		if stepCalls < 12 {
			t.Fatalf("expected >= 12 fixed sub-frame slices across 735 samples, got %d", stepCalls)
		}
	})

	// 2. Exact next-event slicing + concurrent StreamF32 reader under -race.
	t.Run("ExactEventSlicingAndConcurrentStream", func(t *testing.T) {
		psg := NewPSGSynth(44100)
		ym := NewYM2612Synth(44100)
		mixer := NewAudioMixer(psg, ym)
		stream := mixer.StreamF32()

		const eventPeriod = uint32(31960) // ~240 Hz (~4 overflows/frame)
		var acc uint32
		var totalCycles uint64
		var events int
		mixer.SetSubFrameCoproc(SubFrameCoproc{
			NextEventCycles: func(maxCycles uint32) uint32 {
				need := eventPeriod - acc
				if need < maxCycles {
					return need
				}
				return maxCycles
			},
			StepCycles: func(cycles uint32, sym *YM2612Synth, spsg *PSGSynth) {
				totalCycles += uint64(cycles)
				acc += cycles
				for acc >= eventPeriod {
					acc -= eventPeriod
					events++
					sym.WriteReg(0, 0x2B, 0x80)
					if (events & 1) == 0 {
						sym.WriteReg(0, 0x2A, 0xE0)
					} else {
						sym.WriteReg(0, 0x2A, 0x20)
					}
					_ = spsg.WriteByte(0x90 | uint8(events&0x0F))
				}
			},
		})

		stopReader := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 128*8)
			for {
				select {
				case <-stopReader:
					return
				default:
					if _, err := io.ReadFull(stream, buf); err != nil {
						return
					}
				}
			}
		}()

		for f := 0; f < 20; f++ {
			mixer.StepFrame()
		}
		close(stopReader)
		wg.Wait()

		if totalCycles != 20*mixerFrameYMCycles {
			t.Fatalf("total exact-sliced cycles = %d, want %d", totalCycles, 20*mixerFrameYMCycles)
		}
		if events != 80 {
			t.Fatalf("240 Hz events over 20 frames = %d, want 80", events)
		}
	})

	// 3. ArmSubFrameCoproc drains unconsumed cycles if re-armed twice without StepFrame,
	//    and zero-step safety valve prevents infinite loops on buggy callbacks.
	t.Run("ArmedDrainAndZeroStepSafetyValve", func(t *testing.T) {
		psg := NewPSGSynth(44100)
		ym := NewYM2612Synth(44100)
		mixer := NewAudioMixer(psg, ym)

		var drained uint64
		mixer.ArmSubFrameCoproc(SubFrameCoproc{
			StepCycles: func(cycles uint32, _ *YM2612Synth, _ *PSGSynth) {
				drained += uint64(cycles)
			},
		})
		// Re-arming without calling StepFrame must flush the unconsumed prior frame first.
		var secondCycles uint64
		mixer.ArmSubFrameCoproc(SubFrameCoproc{
			NextEventCycles: func(uint32) uint32 { return 0 }, // Pathological always-zero callback
			StepCycles: func(cycles uint32, _ *YM2612Synth, _ *PSGSynth) {
				secondCycles += uint64(cycles)
			},
		})
		if drained != mixerFrameYMCycles {
			t.Fatalf("re-arm flushed %d cycles, want %d", drained, mixerFrameYMCycles)
		}
		mixer.StepFrame()
		if secondCycles != mixerFrameYMCycles {
			t.Fatalf("zero-step safety valve completed %d cycles, want %d", secondCycles, mixerFrameYMCycles)
		}
	})
}

func TestYM2612EGIncrementMonotonicOPN2Parity(t *testing.T) {
	// Regression P1-A2: ymEGIncrement must follow OPN2 silicon rates (shift = 11 - rateQ
	// for rateQ < 12; rate 48 = {1,1,1,1,1,1,1,1} = 8/8 per 8 EG clocks, continuous from rate 47 = 7/8).
	sumOver := func(rate6 int, ticks uint32) uint32 {
		var total uint32
		for c := uint32(0); c < ticks; c++ {
			total += uint32(ymEGIncrement(rate6, c))
		}
		return total
	}
	// Exact OPN2 8-clock sums for rates 44..63.
	want8 := map[int]uint32{
		44: 4, 45: 5, 46: 6, 47: 7,
		48: 8, 49: 10, 50: 12, 51: 14,
		52: 16, 53: 20, 54: 24, 55: 28,
		56: 32, 57: 40, 58: 48, 59: 56,
		60: 64, 61: 64, 62: 64, 63: 64,
	}
	for r, want := range want8 {
		if got := sumOver(r, 8); got != want {
			t.Fatalf("rate %d: 8-clock EG sum = %d, want %d", r, got, want)
		}
	}
	// Rate 40 (rateQ=10, shift=1): 4 increments over 16 clocks (half of rate 44's 8 over 16 clocks).
	if got := sumOver(40, 16); got != 4 {
		t.Fatalf("rate 40: 16-clock EG sum = %d, want 4", got)
	}
	// Verify strict monotonicity across rates 4..60 over a full 2048*8 period.
	prev := uint32(0)
	for r := 4; r <= 60; r++ {
		cur := sumOver(r, 16384)
		if cur < prev {
			t.Fatalf("EG rate %d (%d) regressed below rate %d (%d)", r, cur, r-1, prev)
		}
		prev = cur
	}
}

func TestYM2612Channel6DACPanAfterSilence(t *testing.T) {
	// Regression P1-A4: Silence() resets 0xB6 = 0x00 (muted pan). Writing 0x2B=0x80 and
	// 0x2A=0xFF without enabling pan in 0xB6 must stay silent, matching real YM2612 hardware.
	ym := NewYM2612Synth(44100)
	ym.Silence()
	ym.WriteReg(0, 0x2B, 0x80) // Enable Ch6 DAC
	ym.WriteReg(0, 0x2A, 0xFF) // Full positive DAC level

	buf := make([]int16, 256*2)
	ym.RenderPCM16(buf)
	for i, v := range buf {
		if v != 0 {
			t.Fatalf("expected silent DAC after Silence() with 0xB6=0x00, got sample[%d]=%d", i, v)
		}
	}

	// Enabling stereo pan (0xB6 = 0xC0) makes DAC audible on both L and R.
	ym.WriteReg(1, 0xB6, 0xC0)
	ym.RenderPCM16(buf)
	var peakL, peakR int16
	for i := 0; i < len(buf); i += 2 {
		if v := buf[i]; v < 0 && -v > peakL {
			peakL = -v
		} else if v > peakL {
			peakL = v
		}
		if v := buf[i+1]; v < 0 && -v > peakR {
			peakR = -v
		} else if v > peakR {
			peakR = v
		}
	}
	if peakL < 100 || peakR < 100 {
		t.Fatalf("expected audible stereo DAC after 0xB6=0xC0, got peakL=%d peakR=%d", peakL, peakR)
	}
}

func TestCDDAPlayerPreservesFaderVolumeAcrossPlayPCM16(t *testing.T) {
	// Regression P1-A5: CDDAPlayer defaults fader to 1.0 and preserves hardware fader
	// volume across PlayPCM16 calls (matching Sega CD $FF8034 persistence).
	p := NewCDDAPlayer(44100)
	if got := p.Volume(); got != 1.0 {
		t.Fatalf("initial Volume() = %f, want 1.0", got)
	}
	pcm := make([]int16, 512*2)
	for i := 0; i < len(pcm); i += 2 {
		pcm[i] = 16000
		pcm[i+1] = 16000
	}
	if err := p.PlayPCM16(pcm, 44100, true); err != nil {
		t.Fatalf("PlayPCM16(1): %v", err)
	}
	p.Fade(0x0200, 0) // 50% volume
	if got := p.Volume(); got < 0.499 || got > 0.501 {
		t.Fatalf("Volume() after SetFade(0x0200,0) = %f, want 0.5", got)
	}
	if err := p.PlayPCM16(pcm, 44100, true); err != nil {
		t.Fatalf("PlayPCM16(2): %v", err)
	}
	if got := p.Volume(); got < 0.499 || got > 0.501 {
		t.Fatalf("Volume() after second PlayPCM16 = %f, want preserved 0.5", got)
	}
}


