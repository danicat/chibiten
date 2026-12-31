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
	"testing"

	"github.com/danicat/chibiten/internal/hal/m32x"
)

func TestPWMSynthQuantizationStereoAndVolume(t *testing.T) {
	s := NewPWMSynth(44100)
	if err := s.Init(22050); err != nil {
		t.Fatalf("Init(22050): %v", err)
	}
	if s.Cycle() != m32x.PWMCycleForRate(22050) {
		t.Fatalf("Cycle() = %d, want %d", s.Cycle(), m32x.PWMCycleForRate(22050))
	}

	// Submit a hard-left 440 Hz sine wave (L active, R silent) for 2 frames (~736 pairs at 22050 Hz).
	pairs := 736
	samples := make([]int16, pairs*2)
	for i := 0; i < pairs; i++ {
		ph := 2.0 * math.Pi * 440.0 * float64(i) / float64(s.SampleRate())
		samples[i*2] = int16(math.Sin(ph) * 24000)
		samples[i*2+1] = 0
	}
	if n := s.Submit(samples); n != pairs {
		t.Fatalf("Submit = %d, want %d", n, pairs)
	}

	// Render 1 frame at 44100 Hz (735 stereo pairs).
	pcm := make([]int16, 735*2)
	s.RenderPCM16(pcm)

	var sumSqL, sumSqR float64
	for i := 0; i < 735; i++ {
		l := float64(pcm[i*2]) / 32768.0
		r := float64(pcm[i*2+1]) / 32768.0
		sumSqL += l * l
		sumSqR += r * r
	}
	rmsL := math.Sqrt(sumSqL / 735.0)
	rmsR := math.Sqrt(sumSqR / 735.0)
	if rmsL < 0.08 {
		t.Fatalf("expected strong left channel RMS >= 0.08, got %.5f", rmsL)
	}
	if rmsR > 0.001 {
		t.Fatalf("expected silent right channel RMS <= 0.001, got %.5f", rmsR)
	}
	if s.Underruns() != 0 || s.Overruns() != 0 {
		t.Fatalf("expected zero underruns/overruns, got under=%d over=%d", s.Underruns(), s.Overruns())
	}

	// Verify half-volume scales RMS down proportionally.
	if err := s.Init(22050); err != nil {
		t.Fatalf("re-Init: %v", err)
	}
	s.SetVolume(128)
	s.Submit(samples)
	pcmHalf := make([]int16, 735*2)
	s.RenderPCM16(pcmHalf)
	var sumSqHalf float64
	for i := 0; i < 735; i++ {
		l := float64(pcmHalf[i*2]) / 32768.0
		sumSqHalf += l * l
	}
	rmsHalf := math.Sqrt(sumSqHalf / 735.0)
	ratio := rmsHalf / rmsL
	if ratio < 0.45 || ratio > 0.55 {
		t.Fatalf("half-volume RMS ratio = %.3f (rmsHalf=%.5f rmsFull=%.5f), want ~0.50", ratio, rmsHalf, rmsL)
	}
}

func TestAudioMixerMixesPWMWithYM2612AndPSG(t *testing.T) {
	psg := NewPSGSynth(44100)
	ym := NewYM2612Synth(44100)
	mixer := NewAudioMixer(psg, ym)
	pwm := mixer.PWM()
	if pwm == nil {
		t.Fatal("expected non-nil PWMSynth on AudioMixer")
	}
	if err := pwm.Init(22050); err != nil {
		t.Fatalf("pwm.Init: %v", err)
	}

	// Enable PSG tone on ch0, YM2612 tone on ch0, and stereo PWM tone.
	psg.SetTone(0, 254, 4)
	ym.WriteReg(0, 0x28, 0x00)
	ym.WriteReg(0, 0xB0, 0x07)
	ym.WriteReg(0, 0xB4, 0xC0)
	for _, opOff := range []uint8{0x00, 0x04, 0x08, 0x0C} {
		ym.WriteReg(0, 0x30+opOff, 0x01)
		ym.WriteReg(0, 0x40+opOff, 0x18)
		ym.WriteReg(0, 0x50+opOff, 0x1F)
		ym.WriteReg(0, 0x60+opOff, 0x00)
		ym.WriteReg(0, 0x80+opOff, 0x0F)
	}
	ym.WriteReg(0, 0xA4, 0x22)
	ym.WriteReg(0, 0xA0, 0x69)
	ym.WriteReg(0, 0x28, 0xF0)

	// Feed 4 frames of stereo PWM audio (~368 pairs per frame at 22050 Hz).
	const pairsPerFrame = 368
	buf := make([]int16, pairsPerFrame*2)
	for frame := 0; frame < 4; frame++ {
		for i := 0; i < pairsPerFrame; i++ {
			idx := frame*pairsPerFrame + i
			phL := 2.0 * math.Pi * 330.0 * float64(idx) / 22050.0
			phR := 2.0 * math.Pi * 495.0 * float64(idx) / 22050.0
			buf[i*2] = int16(math.Sin(phL) * 20000)
			buf[i*2+1] = int16(math.Sin(phR) * 20000)
		}
		pwm.Submit(buf)
		out := make([]int16, 735*2)
		mixer.RenderPCM16(out)

		var sumSqL, sumSqR float64
		for i := 0; i < 735; i++ {
			l := float64(out[i*2]) / 32768.0
			r := float64(out[i*2+1]) / 32768.0
			sumSqL += l * l
			sumSqR += r * r
		}
		rmsL := math.Sqrt(sumSqL / 735.0)
		rmsR := math.Sqrt(sumSqR / 735.0)
		if rmsL < 0.05 || rmsR < 0.05 {
			t.Fatalf("frame %d: expected active mixed RMS >= 0.05, got L=%.5f R=%.5f", frame, rmsL, rmsR)
		}
	}
	if pwm.Underruns() != 0 || pwm.Overruns() != 0 {
		t.Fatalf("expected zero PWM underruns/overruns, got under=%d over=%d", pwm.Underruns(), pwm.Overruns())
	}
}
