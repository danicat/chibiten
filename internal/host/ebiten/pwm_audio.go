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
	"math"
	"sync"

	"github.com/danicat/chibiten/internal/hal/m32x"
)

const (
	pwmDefaultRate   = 22050
	pwmRingCapPairs  = 4096 // ~185 ms stereo buffer at 22.05 kHz
	pwmMasterGain    = 0.36 // Balanced alongside YM2612 FM and SN76489 PSG on 32X hardware
	pwmAnalogLPCutHz = 10500.0
)

// PWMSynth emulates the Sega 32X stereo PWM audio channel on Desktop Ebitengine.
// Incoming stereo PCM samples are quantized through the exact 12-bit hardware
// cycle counter (m32x.EncodePWMSample) and clocked at 23,011,360 / (cycle - 1) Hz
// locked to AudioMixer's 60 Hz frame step.
type PWMSynth struct {
	mu           sync.Mutex
	mixerRate    float64
	cycle        uint16
	center       uint16
	halfRange    float64
	nativeRate   float64
	stepRatio    float64
	stepFrac     float64
	volume       uint8
	enabled      bool
	hasSubmitted bool

	ring     [pwmRingCapPairs][2]uint16
	ringHead int
	ringLen  int

	curL, curR   float64
	prevL, prevR float64
	lpAlpha      float64
	lpL, lpR     float64

	underruns uint32
	overruns  uint32
}

// NewPWMSynth constructs a silenced Sega 32X stereo PWM synthesizer targeting mixerRate Hz.
func NewPWMSynth(mixerRate int) *PWMSynth {
	if mixerRate <= 0 {
		mixerRate = psgDefaultSR
	}
	dt := 1.0 / float64(mixerRate)
	rc := 1.0 / (2.0 * math.Pi * pwmAnalogLPCutHz)
	s := &PWMSynth{
		mixerRate: float64(mixerRate),
		volume:    255,
		lpAlpha:   dt / (rc + dt),
	}
	s.configureLocked(pwmDefaultRate)
	return s
}

func (s *PWMSynth) configureLocked(sampleRate uint32) {
	cycle := m32x.PWMCycleForRate(sampleRate)
	center := m32x.PWMCenterValue(cycle)
	halfRange := float64(center - 1)
	if halfRange < 1 {
		halfRange = 1
	}
	nativeRate := float64(m32x.SH2ClockHz) / float64(cycle-1)
	s.cycle = cycle
	s.center = center
	s.halfRange = halfRange
	s.nativeRate = nativeRate
	s.stepRatio = nativeRate / s.mixerRate
	s.stepFrac = 0
}

// Init configures the PWM hardware sample rate (e.g. 11025 or 22050 Hz), clears
// queued samples, and enables stereo PWM playback.
func (s *PWMSynth) Init(sampleRate uint32) error {
	if sampleRate < 4000 || sampleRate > 48000 {
		return m32x.ErrInvalidPWMRate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.configureLocked(sampleRate)
	s.ringHead = 0
	s.ringLen = 0
	s.curL, s.curR = 0, 0
	s.prevL, s.prevR = 0, 0
	s.lpL, s.lpR = 0, 0
	s.enabled = true
	s.hasSubmitted = false
	s.underruns = 0
	s.overruns = 0
	return nil
}

// Reset silences the PWM channel and clears its ring buffer and counters.
func (s *PWMSynth) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ringHead = 0
	s.ringLen = 0
	s.curL, s.curR = 0, 0
	s.prevL, s.prevR = 0, 0
	s.lpL, s.lpR = 0, 0
	s.stepFrac = 0
	s.enabled = false
	s.hasSubmitted = false
	s.volume = 255
	s.underruns = 0
	s.overruns = 0
}

// Silence clears queued PWM audio without changing the configured cycle/rate.
func (s *PWMSynth) Silence() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ringHead = 0
	s.ringLen = 0
	s.curL, s.curR = 0, 0
	s.prevL, s.prevR = 0, 0
	s.lpL, s.lpR = 0, 0
	s.hasSubmitted = false
}

// SetVolume sets the master PWM output volume (0 = silent, 255 = full scale).
func (s *PWMSynth) SetVolume(vol uint8) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.volume = vol
}

// Volume returns the current master PWM output volume (0..255).
func (s *PWMSynth) Volume() uint8 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.volume
}

// Cycle returns the active 12-bit hardware PWM cycle counter value.
func (s *PWMSynth) Cycle() uint16 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cycle
}

// SampleRate returns the effective quantized hardware PWM sample rate in Hz.
func (s *PWMSynth) SampleRate() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return m32x.PWMSampleRateForCycle(s.cycle)
}

// QueuedPairs returns the number of stereo sample pairs currently buffered.
func (s *PWMSynth) QueuedPairs() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ringLen
}

// Underruns returns the number of native PWM ticks where the ring buffer was empty after playback started.
func (s *PWMSynth) Underruns() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.underruns
}

// Overruns returns the number of stereo sample pairs dropped because the ring buffer was full.
func (s *PWMSynth) Overruns() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.overruns
}

// Submit quantizes interleaved stereo [L0, R0, L1, R1, ...] int16 samples using
// the exact 32X hardware PWM cycle counter and volume scaling, pushing them into
// the frame-locked stereo ring buffer. Returns the number of stereo pairs accepted.
func (s *PWMSynth) Submit(samples []int16) int {
	pairs := len(samples) / 2
	if pairs == 0 {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.enabled {
		s.enabled = true
	}
	s.hasSubmitted = true
	accepted := 0
	for i := 0; i < pairs; i++ {
		if s.ringLen >= pwmRingCapPairs {
			s.overruns += uint32(pairs - i)
			break
		}
		l := m32x.EncodePWMSample(m32x.ScalePWMSample(samples[i*2], s.volume), s.cycle)
		r := m32x.EncodePWMSample(m32x.ScalePWMSample(samples[i*2+1], s.volume), s.cycle)
		tail := (s.ringHead + s.ringLen) % pwmRingCapPairs
		s.ring[tail][0] = l
		s.ring[tail][1] = r
		s.ringLen++
		accepted++
	}
	return accepted
}

// SubmitRawPulseWidths pushes already-quantized 12-bit [L0, R0, ...] hardware
// PWM pulse widths directly into the stereo ring buffer.
func (s *PWMSynth) SubmitRawPulseWidths(lrPulses []uint16) int {
	pairs := len(lrPulses) / 2
	if pairs == 0 {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.enabled {
		s.enabled = true
	}
	s.hasSubmitted = true
	accepted := 0
	for i := 0; i < pairs; i++ {
		if s.ringLen >= pwmRingCapPairs {
			s.overruns += uint32(pairs - i)
			break
		}
		tail := (s.ringHead + s.ringLen) % pwmRingCapPairs
		s.ring[tail][0] = lrPulses[i*2] & m32x.PWMCycleMask
		s.ring[tail][1] = lrPulses[i*2+1] & m32x.PWMCycleMask
		s.ringLen++
		accepted++
	}
	return accepted
}

func (s *PWMSynth) decodePulseLocked(pw uint16) float64 {
	if pw == 0 || s.cycle < 4 {
		return 0
	}
	norm := (float64(pw) - float64(s.center)) / s.halfRange
	if norm > 1.0 {
		norm = 1.0
	} else if norm < -1.0 {
		norm = -1.0
	}
	return norm * pwmMasterGain
}

func (s *PWMSynth) stepNativeSampleLocked() (float64, float64) {
	if !s.enabled {
		return 0, 0
	}
	if s.ringLen == 0 {
		if s.hasSubmitted {
			s.underruns++
		}
		return 0, 0
	}
	pair := s.ring[s.ringHead]
	s.ringHead = (s.ringHead + 1) % pwmRingCapPairs
	s.ringLen--
	return s.decodePulseLocked(pair[0]), s.decodePulseLocked(pair[1])
}

func (s *PWMSynth) stepStereoF32Locked() (float32, float32) {
	if !s.enabled {
		return 0, 0
	}
	s.stepFrac += s.stepRatio
	for s.stepFrac >= 1.0 {
		s.stepFrac -= 1.0
		s.prevL, s.prevR = s.curL, s.curR
		s.curL, s.curR = s.stepNativeSampleLocked()
	}
	rawL := s.prevL + (s.curL-s.prevL)*s.stepFrac
	rawR := s.prevR + (s.curR-s.prevR)*s.stepFrac

	// 1st-order analog PWM reconstruction filter (~10.5 kHz).
	s.lpL += s.lpAlpha * (rawL - s.lpL)
	s.lpR += s.lpAlpha * (rawR - s.lpR)
	if math.Abs(s.lpL) < 1e-12 {
		s.lpL = 0
	}
	if math.Abs(s.lpR) < 1e-12 {
		s.lpR = 0
	}
	return float32(s.lpL), float32(s.lpR)
}

// RenderPCM16 synthesizes interleaved stereo 16-bit PCM samples from the PWM channel alone.
func (s *PWMSynth) RenderPCM16(dst []int16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i+1 < len(dst); i += 2 {
		l, r := s.stepStereoF32Locked()
		dst[i] = f32ToInt16(l)
		dst[i+1] = f32ToInt16(r)
	}
}
