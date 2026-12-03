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
)

const (
	psgClockHz          = 3579545.0
	psgDefaultSR        = 44100
	psgMaxChannel       = 4
	psgFrameRate        = 60
	psgRingCapFrames    = 8
	psgMaxLatencyFrames = 4
	psgLPCutoffHz       = 4800.0
	psgHPCutoffHz       = 20.0
)

// SN76489 attenuation table (~2 dB per step, step 15 = silence), scaled to Mega Drive YM2612 mix balance.
var psgVolumeTable = [16]int16{
	1191, 946, 752, 597,
	474, 377, 299, 238,
	189, 150, 119, 95,
	75, 60, 47, 0,
}

var psgVolumeTableF64 = func() [16]float64 {
	var t [16]float64
	for i, v := range psgVolumeTable {
		t[i] = float64(v) / 32768.0
	}
	return t
}()

// PSGSynth emulates the Sega Mega Drive SN76489 4-channel PSG in pure Go.
// It supports 60 Hz frame-locked float32 stereo synthesis via StepFrame and StreamF32,
// as well as 16-bit PCM synthesis via RenderPCM16 and Read.
type PSGSynth struct {
	mu              sync.Mutex
	sampleRate      float64
	samplesPerFrame int
	cyclesPer       float64

	tonePeriod [3]uint16
	atten      [4]uint8
	toneCount  [3]float64
	toneOut    [3]int8

	noiseMode  uint8
	noiseCount float64
	noiseLFSR  uint16
	noiseOut   int8

	latchedCh   uint8
	latchedType uint8
	writeCount  uint32

	lpAlpha float64
	lpY1    float64
	lpY2    float64
	hpAlpha float64
	hpPrevX float64
	hpY     float64

	ringBuf   []float32
	ringCap   int
	ringHead  int
	ringLen   int
	maxQueued int
}

// NewPSGSynth constructs a silenced SN76489 synthesizer at sampleRate Hz.
func NewPSGSynth(sampleRate int) *PSGSynth {
	if sampleRate <= 0 {
		sampleRate = psgDefaultSR
	}
	samplesPerFrame := sampleRate / psgFrameRate
	if samplesPerFrame < 1 {
		samplesPerFrame = 1
	}
	ringCap := psgRingCapFrames * samplesPerFrame
	maxQueued := psgMaxLatencyFrames * samplesPerFrame

	dt := 1.0 / float64(sampleRate)
	lpRC := 1.0 / (2.0 * math.Pi * psgLPCutoffHz)
	hpRC := 1.0 / (2.0 * math.Pi * psgHPCutoffHz)

	s := &PSGSynth{
		sampleRate:      float64(sampleRate),
		samplesPerFrame: samplesPerFrame,
		cyclesPer:       (psgClockHz / 16.0) / float64(sampleRate),
		toneOut:         [3]int8{1, 1, 1},
		noiseLFSR:       0x8000,
		noiseOut:        1,
		lpAlpha:         dt / (lpRC + dt),
		hpAlpha:         hpRC / (hpRC + dt),
		ringBuf:         make([]float32, ringCap*2),
		ringCap:         ringCap,
		maxQueued:       maxQueued,
	}
	s.Silence()
	return s
}

// Silence silences all three tone channels and the noise channel without resetting oscillator polarity.
func (s *PSGSynth) Silence() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	for i := 0; i < psgMaxChannel; i++ {
		s.atten[i] = 0x0F
	}
}

// SetTone configures tone channel ch (0..2) with 10-bit divider period and 4-bit attenuation (0..15).
func (s *PSGSynth) SetTone(ch uint8, period uint16, atten uint8) {
	if ch > 2 {
		panic("psg: tone channel must be 0..2")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	s.tonePeriod[ch] = period & 0x03FF
	s.atten[ch] = atten & 0x0F
}

// SetNoise configures the SN76489 noise channel with mode (bits 2..0) and 4-bit attenuation (0..15).
// The LFSR is reset to 0x8000 only when mode changes.
func (s *PSGSynth) SetNoise(mode uint8, atten uint8) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	m := mode & 0x07
	if m != s.noiseMode {
		s.noiseMode = m
		s.noiseLFSR = 0x8000
	}
	s.atten[3] = atten & 0x0F
}

// SetNoiseAttenuation updates the noise channel 4-bit attenuation (0..15) without resetting the LFSR.
func (s *PSGSynth) SetNoiseAttenuation(atten uint8) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	s.atten[3] = atten & 0x0F
}

// State returns a snapshot of the latched tone periods, 4-bit attenuations, and noise mode.
func (s *PSGSynth) State() (tonePeriods [3]uint16, atten [4]uint8, noiseMode uint8) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tonePeriod, s.atten, s.noiseMode
}

// WriteCount returns the total number of register/channel updates applied to the synthesizer.
func (s *PSGSynth) WriteCount() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeCount
}

// WriteByte decodes one raw SN76489 port byte (0xC00011 protocol).
func (s *PSGSynth) WriteByte(b byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	if (b & 0x80) != 0 {
		ch := (b >> 5) & 0x03
		typ := (b >> 4) & 0x01
		data := b & 0x0F
		s.latchedCh = ch
		s.latchedType = typ
		if typ == 1 {
			s.atten[ch] = data
		} else if ch == 3 {
			s.noiseMode = data & 0x07
			s.noiseLFSR = 0x8000
		} else {
			s.tonePeriod[ch] = (s.tonePeriod[ch] & 0x03F0) | uint16(data)
		}
		return nil
	}
	data6 := uint16(b & 0x3F)
	if s.latchedType == 1 {
		s.atten[s.latchedCh] = uint8(data6 & 0x0F)
	} else if s.latchedCh == 3 {
		s.noiseMode = uint8(data6 & 0x07)
		s.noiseLFSR = 0x8000
	} else {
		s.tonePeriod[s.latchedCh] = (s.tonePeriod[s.latchedCh] & 0x000F) | (data6 << 4)
	}
	return nil
}

func integrateSquare(count, period float64, out int8, cycles float64) (float64, float64, int8) {
	if count < 0 {
		count = 0
	}
	rem := cycles
	acc := 0.0
	for count <= rem {
		acc += float64(out) * count
		rem -= count
		count = period
		if out <= 0 {
			out = 1
		} else {
			out = -1
		}
	}
	acc += float64(out) * rem
	count -= rem
	return acc / cycles, count, out
}

func (s *PSGSynth) stepNoiseLFSR() int8 {
	var fb uint16
	if (s.noiseMode & 0x04) != 0 {
		// Sega SN76489 white noise taps bits 0 and 3.
		fb = ((s.noiseLFSR ^ (s.noiseLFSR >> 3)) & 1) << 15
	} else {
		fb = (s.noiseLFSR & 1) << 15
	}
	s.noiseLFSR = (s.noiseLFSR >> 1) | fb
	if s.noiseLFSR == 0 {
		s.noiseLFSR = 0x8000
	}
	if (s.noiseLFSR & 1) != 0 {
		s.noiseOut = 1
	} else {
		s.noiseOut = -1
	}
	return s.noiseOut
}

func (s *PSGSynth) integrateNoise(noisePeriod, cycles float64) float64 {
	count := s.noiseCount
	if count < 0 {
		count = 0
	}
	rem := cycles
	acc := 0.0
	for count <= rem {
		acc += float64(s.noiseOut) * count
		rem -= count
		count = noisePeriod
		s.stepNoiseLFSR()
	}
	acc += float64(s.noiseOut) * rem
	s.noiseCount = count - rem
	return acc / cycles
}

func (s *PSGSynth) stepSampleF32() float32 {
	var mix float64
	for ch := 0; ch < 3; ch++ {
		p := s.tonePeriod[ch]
		var avg float64
		if p <= 1 {
			// Sega Mega Drive VDP SN76489 holds constant +1 when tone period <= 1.
			s.toneOut[ch] = 1
			s.toneCount[ch] = 0
			avg = 1.0
		} else {
			avg, s.toneCount[ch], s.toneOut[ch] = integrateSquare(
				s.toneCount[ch],
				float64(p),
				s.toneOut[ch],
				s.cyclesPer,
			)
		}
		mix += avg * psgVolumeTableF64[s.atten[ch]&0x0F]
	}

	var noisePeriod float64
	switch s.noiseMode & 0x03 {
	case 0:
		noisePeriod = 32.0
	case 1:
		noisePeriod = 64.0
	case 2:
		noisePeriod = 128.0
	case 3:
		p2 := s.tonePeriod[2]
		if p2 <= 1 {
			p2 = 1
		}
		noisePeriod = 2.0 * float64(p2)
	}
	noiseAvg := s.integrateNoise(noisePeriod, s.cyclesPer)
	mix += noiseAvg * psgVolumeTableF64[s.atten[3]&0x0F]

	// 2nd-order cascaded Mega Drive analog low-pass filter (~4.8 kHz).
	s.lpY1 += s.lpAlpha * (mix - s.lpY1)
	if math.Abs(s.lpY1) < 1e-12 {
		s.lpY1 = 0
	}
	s.lpY2 += s.lpAlpha * (s.lpY1 - s.lpY2)
	if math.Abs(s.lpY2) < 1e-12 {
		s.lpY2 = 0
	}

	// 1st-order DC-blocking high-pass filter (~20 Hz).
	hpY := s.hpAlpha * (s.hpY + s.lpY2 - s.hpPrevX)
	s.hpPrevX = s.lpY2
	if math.Abs(hpY) < 1e-12 {
		hpY = 0
	}
	s.hpY = hpY

	if hpY > 1.0 {
		hpY = 1.0
	} else if hpY < -1.0 {
		hpY = -1.0
	}
	return float32(hpY)
}

// StepFrame synthesizes one 60 Hz frame (sampleRate/60 stereo float32 samples)
// into the frame-locked ring buffer from current PSG registers.
// If queued samples exceed 4 frames, oldest frames are dropped to cap latency.
func (s *PSGSynth) StepFrame() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i := 0; i < s.samplesPerFrame; i++ {
		sample := s.stepSampleF32()
		if s.ringLen == s.ringCap {
			s.ringHead = (s.ringHead + 1) % s.ringCap
			s.ringLen--
		}
		tail := (s.ringHead + s.ringLen) % s.ringCap
		off := tail * 2
		s.ringBuf[off] = sample
		s.ringBuf[off+1] = sample
		s.ringLen++
	}

	for s.ringLen > s.maxQueued {
		drop := s.samplesPerFrame
		if drop > s.ringLen {
			drop = s.ringLen
		}
		s.ringHead = (s.ringHead + drop) % s.ringCap
		s.ringLen -= drop
	}
}

func (s *PSGSynth) nextStereoSampleF32Locked() (float32, float32) {
	if s.ringLen > 0 {
		off := s.ringHead * 2
		l := s.ringBuf[off]
		r := s.ringBuf[off+1]
		s.ringHead = (s.ringHead + 1) % s.ringCap
		s.ringLen--
		return l, r
	}
	sample := s.stepSampleF32()
	return sample, sample
}

type psgStreamF32 struct {
	s          *PSGSynth
	pending    [8]byte
	pendingOff int
	pendingLen int
}

// StreamF32 returns an io.Reader emitting 32-bit little-endian float stereo PCM (8 bytes per stereo sample).
// Queued frame-locked samples are drained first, and any extra requested samples are synthesized
// continuously from live oscillator state so there are never zero-filled underrun clicks.
func (s *PSGSynth) StreamF32() io.Reader {
	return &psgStreamF32{s: s}
}

func putStereoF32LE(dst []byte, l, r float32) {
	binary.LittleEndian.PutUint32(dst[0:4], math.Float32bits(l))
	binary.LittleEndian.PutUint32(dst[4:8], math.Float32bits(r))
}

func (r *psgStreamF32) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	written := 0
	if r.pendingOff < r.pendingLen {
		n := copy(p, r.pending[r.pendingOff:r.pendingLen])
		r.pendingOff += n
		written += n
		if r.pendingOff == r.pendingLen {
			r.pendingOff = 0
			r.pendingLen = 0
		}
		if written == len(p) {
			return written, nil
		}
	}

	r.s.mu.Lock()
	defer r.s.mu.Unlock()

	for written+8 <= len(p) {
		l, right := r.s.nextStereoSampleF32Locked()
		putStereoF32LE(p[written:written+8], l, right)
		written += 8
	}

	if written < len(p) {
		l, right := r.s.nextStereoSampleF32Locked()
		putStereoF32LE(r.pending[:], l, right)
		rem := len(p) - written
		copy(p[written:], r.pending[:rem])
		r.pendingOff = rem
		r.pendingLen = 8
		written = len(p)
	}

	return written, nil
}

func f32ToInt16(v float32) int16 {
	scaled := math.Round(float64(v) * 32768.0)
	if scaled > 32767.0 {
		return 32767
	}
	if scaled < -32768.0 {
		return -32768
	}
	return int16(scaled)
}

// RenderPCM16 fills dst with interleaved stereo 16-bit PCM samples (L, R pairs).
func (s *PSGSynth) RenderPCM16(dst []int16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i+1 < len(dst); i += 2 {
		sample := f32ToInt16(s.stepSampleF32())
		dst[i] = sample
		dst[i+1] = sample
	}
}

// Read implements io.Reader producing signed 16-bit little-endian stereo PCM bytes.
func (s *PSGSynth) Read(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(p) &^ 3
	for i := 0; i < n; i += 4 {
		sample := uint16(f32ToInt16(s.stepSampleF32()))
		lo := byte(sample)
		hi := byte(sample >> 8)
		p[i] = lo
		p[i+1] = hi
		p[i+2] = lo
		p[i+3] = hi
	}
	return n, nil
}
