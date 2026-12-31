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

package pwm

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"github.com/danicat/chibiten/internal/hal/m32x"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

func TestPWMInitSubmitVolumeAndMixerParity(t *testing.T) {
	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() {
		Stop()
		ebitenhost.SetActiveAudioMixer(nil)
	})

	if err := Init(100); !errors.Is(err, ErrInvalidRate) {
		t.Fatalf("expected ErrInvalidRate, got %v", err)
	}
	if err := Init(DefaultSampleRate); err != nil {
		t.Fatalf("Init(22050): %v", err)
	}
	if Cycle() != m32x.PWMCycleForRate(DefaultSampleRate) {
		t.Fatalf("Cycle() = %d, want %d", Cycle(), m32x.PWMCycleForRate(DefaultSampleRate))
	}
	Volume(224)
	if CurrentVolume() != 224 {
		t.Fatalf("CurrentVolume() = %d, want 224", CurrentVolume())
	}

	const pairsPerFrame = 368
	buf := make([]int16, pairsPerFrame*2)
	for frame := 0; frame < 6; frame++ {
		for i := 0; i < pairsPerFrame; i++ {
			idx := frame*pairsPerFrame + i
			phL := 2.0 * math.Pi * 440.0 * float64(idx) / float64(SampleRate())
			phR := 2.0 * math.Pi * 660.0 * float64(idx) / float64(SampleRate())
			buf[i*2] = int16(math.Sin(phL) * 22000)
			buf[i*2+1] = int16(math.Sin(phR) * 22000)
		}
		if n := Submit(buf); n != pairsPerFrame {
			t.Fatalf("frame %d: Submit = %d, want %d", frame, n, pairsPerFrame)
		}
		out := make([]int16, 735*2)
		mixer.RenderPCM16(out)
		var sumSqL, sumSqR float64
		for i := 0; i < 735; i++ {
			l := float64(out[i*2]) / 32768.0
			r := float64(out[i*2+1]) / 32768.0
			sumSqL += l * l
			sumSqR += r * r
		}
		if math.Sqrt(sumSqL/735.0) < 0.05 || math.Sqrt(sumSqR/735.0) < 0.05 {
			t.Fatalf("frame %d: expected active stereo PWM RMS >= 0.05", frame)
		}
	}

	if mixer.PWM().Underruns() != 0 || mixer.PWM().Overruns() != 0 {
		t.Fatalf("expected zero PWM underruns/overruns, got under=%d over=%d",
			mixer.PWM().Underruns(), mixer.PWM().Overruns())
	}
}

func TestParseCPWMBank(t *testing.T) {
	// Build a minimal valid 1-clip stereo CPWM bank.
	dataOff := uint32(BankHeaderBytes + BankClipEntryBytes)
	raw := make([]byte, int(dataOff)+4*4)
	copy(raw[0:4], "CPWM")
	raw[4] = BankVersion
	raw[5] = 2 // stereo
	binary.BigEndian.PutUint16(raw[6:8], m32x.PWMCycleForRate(22050))
	binary.BigEndian.PutUint16(raw[8:10], 22050)
	binary.BigEndian.PutUint16(raw[10:12], 1)

	binary.BigEndian.PutUint32(raw[12:16], dataOff)
	binary.BigEndian.PutUint32(raw[16:20], 4)
	binary.BigEndian.PutUint32(raw[20:24], 0xFFFFFFFF)

	info, err := ParseBankInfo(raw)
	if err != nil {
		t.Fatalf("ParseBankInfo: %v", err)
	}
	if info.Channels != 2 || info.SampleRate != 22050 || info.ClipCount != 1 {
		t.Fatalf("unexpected BankInfo: %+v", info)
	}
	clip, err := ParseBankClip(raw, 0)
	if err != nil {
		t.Fatalf("ParseBankClip: %v", err)
	}
	if clip.DataOffset != dataOff || clip.SamplePairs != 4 {
		t.Fatalf("unexpected ClipInfo: %+v", clip)
	}
	if _, err := ParseBankInfo([]byte("BAD!")); !errors.Is(err, ErrInvalidBank) {
		t.Fatalf("expected ErrInvalidBank, got %v", err)
	}
}
