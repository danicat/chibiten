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

//go:build !chibiten_md

package ebitenrt

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/internal/engine"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

func TestAudioStagingAndSilence(t *testing.T) {
	engine.ResetAudioState()
	psg := ebitenhost.NewPSGSynth(44100)

	audio.SetPSGTone(0, 200, 15)
	engine.SyncAudioDesktop(psg)
	periods, atten, _ := psg.State()
	if periods[0] != 200 || atten[0] != 0 {
		t.Fatalf("expected period=200 atten=0, got period=%d atten=%d", periods[0], atten[0])
	}

	audio.SetPSGNoise(5, 0)
	engine.SyncAudioDesktop(psg)
	_, atten, noiseMode := psg.State()
	if atten[3] != 15 || noiseMode != 5 {
		t.Fatalf("expected noiseMode=5 atten=15, got mode=%d atten=%d", noiseMode, atten[3])
	}

	audio.SilenceAll()
	engine.SyncAudioDesktop(psg)
	_, atten, _ = psg.State()
	if atten[0] != 15 || atten[3] != 15 {
		t.Fatalf("SilenceAll did not silence PSG channels: %v", atten)
	}
}

type fmPsgBytecodeGame struct {
	player  Player
	started bool
}

func (g *fmPsgBytecodeGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *fmPsgBytecodeGame) Update() error {
	if !g.started {
		g.started = true
		var stream []byte
		for _, ch := range []byte{0, 1} {
			stream = append(stream, FMOpPatchLoad, ch, (5<<3)|4, 0xC0)
			stream = append(stream, (1<<4)|1, 24, (1<<6)|30, 10, 2, (4<<4)|7, 0)
			stream = append(stream, 1, 6, 31, 8, 1, (2<<4)|8, 0)
			stream = append(stream, (2<<4)|2, 26, 28, 12, 2, (5<<4)|7, 0)
			stream = append(stream, 1, 4, 31, 6, 1, (1<<4)|8, 0)
		}
		stream = append(stream, FMOpNoteOn, 0, (4<<3)|byte(644>>8), byte(644&0xFF), 120)
		stream = append(stream, FMOpNoteOn, 1, (4<<3)|byte(964>>8), byte(964&0xFF), 110)
		stream = append(stream, AudioOpTone, 0, 0, 127, 4)
		stream = append(stream, AudioOpNoise, 4, 7)
		stream = append(stream, AudioOpWait, 15)
		stream = append(stream, FMOpPan, 0, audio.PanLeft)
		stream = append(stream, FMOpPan, 1, audio.PanRight)
		stream = append(stream, AudioOpAtten, 0, 6)
		stream = append(stream, AudioOpWait, 15)
		stream = append(stream, FMOpNoteOff, 0)
		stream = append(stream, AudioOpEnd)
		g.player.Start(string(stream))
	}
	g.player.Step()
	return nil
}

func (g *fmPsgBytecodeGame) Draw(screen *chibiten.Screen) {
	screen.Commit()
}

func TestAudioPlayerUnifiedFMAndPSGAndWAV(t *testing.T) {
	g := &fmPsgBytecodeGame{}
	host := chibiten.NewHeadlessHost(g)

	const numFrames = 32
	samples := host.RenderAudioSamples(numFrames)
	wantSamples := numFrames * 735 * 2
	if len(samples) != wantSamples {
		t.Fatalf("RenderAudioSamples(%d) len = %d, want %d", numFrames, len(samples), wantSamples)
	}

	var sumSq, sumDC, peak, maxStep float64
	mono := make([]float64, len(samples)/2)
	for i := 0; i < len(mono); i++ {
		l := float64(samples[i*2]) / 32768.0
		r := float64(samples[i*2+1]) / 32768.0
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
	rms := math.Sqrt(sumSq / float64(len(samples)))
	dc := math.Abs(sumDC / float64(len(mono)))
	if rms < 0.03 {
		t.Fatalf("mixed Player RMS too low: %v", rms)
	}
	if peak >= 0.99 {
		t.Fatalf("mixed Player peak clipped: %v", peak)
	}
	if dc >= 0.01 {
		t.Fatalf("mixed Player DC offset too high: %v", dc)
	}
	if maxStep > 0.7 {
		t.Fatalf("unexpected click in Player output: maxStep=%v", maxStep)
	}
	specAt := func(buf []float64, targetHz float64) float64 {
		n := len(buf)
		k := math.Round(float64(n) * targetHz / 44100.0)
		omega := (2.0 * math.Pi * k) / float64(n)
		coeff := 2.0 * math.Cos(omega)
		var q0, q1, q2 float64
		for _, x := range buf {
			q0 = coeff*q1 - q2 + x
			q2 = q1
			q1 = q0
		}
		rp := q1 - q2*math.Cos(omega)
		ip := q2 * math.Sin(omega)
		return math.Sqrt(rp*rp+ip*ip) / (float64(n) * 0.5)
	}
	if specFM, specPSG := specAt(mono[512:4608], 261.7), specAt(mono[512:4608], 880.8); specFM < 0.005 || specPSG < 0.005 {
		t.Fatalf("missing FM/PSG spectrum presence: FM(261.7)=%v PSG(880.8)=%v", specFM, specPSG)
	}

	wavPath := filepath.Join(t.TempDir(), "fm_psg_mix.wav")
	gWav := &fmPsgBytecodeGame{}
	hWav := chibiten.NewHeadlessHost(gWav)
	if err := hWav.WriteWAV(wavPath, numFrames); err != nil {
		t.Fatalf("WriteWAV failed: %v", err)
	}
	wavBytes, err := os.ReadFile(wavPath)
	if err != nil {
		t.Fatalf("read WAV: %v", err)
	}
	if len(wavBytes) != 44+wantSamples*2 {
		t.Fatalf("WAV byte len = %d, want %d", len(wavBytes), 44+wantSamples*2)
	}
	if string(wavBytes[0:4]) != "RIFF" || string(wavBytes[8:12]) != "WAVE" || string(wavBytes[36:40]) != "data" {
		t.Fatalf("invalid WAV header")
	}
	if sr := binary.LittleEndian.Uint32(wavBytes[24:28]); sr != 44100 {
		t.Fatalf("WAV sample rate = %d, want 44100", sr)
	}
	if ch := binary.LittleEndian.Uint16(wavBytes[22:24]); ch != 2 {
		t.Fatalf("WAV channels = %d, want 2", ch)
	}
	if bps := binary.LittleEndian.Uint16(wavBytes[34:36]); bps != 16 {
		t.Fatalf("WAV bitsPerSample = %d, want 16", bps)
	}
}

func pcmRMS(samples []int16) float64 {
	var sumSq float64
	for _, s := range samples {
		v := float64(s) / 32768.0
		sumSq += v * v
	}
	return math.Sqrt(sumSq / float64(len(samples)))
}

func goertzelMagAudioTest(buf []float64, sampleRate, targetHz float64) float64 {
	n := len(buf)
	k := math.Round(float64(n) * targetHz / sampleRate)
	omega := (2.0 * math.Pi * k) / float64(n)
	coeff := 2.0 * math.Cos(omega)
	var q0, q1, q2 float64
	for _, x := range buf {
		q0 = coeff*q1 - q2 + x
		q2 = q1
		q1 = q0
	}
	rp := q1 - q2*math.Cos(omega)
	ip := q2 * math.Sin(omega)
	return math.Sqrt(rp*rp+ip*ip) / (float64(n) * 0.5)
}

func TestAudioFMHardwareLFOCh3SpecialAndKeyMask(t *testing.T) {
	engine.ResetAudioState()
	defer engine.ResetAudioState()

	ym := ebitenhost.NewYM2612Synth(44100)

	// 1. Test audio.SetFMLFO + SetFMPan sensitivity.
	audio.SetFMPatch(0, audio.FMPatch{
		ALG: 7,
		FB:  0,
		PAN: audio.PanBoth | (3 << 4) | 7,
		Ops: [4]audio.FMOperator{
			{MUL: 1, TL: 10, AM: 1, AR: 31, D1R: 0, D2R: 0, D1L: 0, RR: 15},
			{MUL: 1, TL: 127, AR: 31, RR: 15},
			{MUL: 1, TL: 127, AR: 31, RR: 15},
			{MUL: 1, TL: 127, AR: 31, RR: 15},
		},
	})
	audio.SetFMLFO(true, 6)
	audio.FMNoteOn(0, 4, 644, 127)
	engine.SyncYM2612Desktop(ym, nil)

	buf := make([]int16, 4096*2)
	ym.RenderPCM16(buf)
	if rms := pcmRMS(buf); rms < 0.01 {
		t.Fatalf("FM LFO audio RMS too low: %v", rms)
	}

	// Disable LFO and silence before testing Ch3 Special Mode.
	audio.SetFMLFO(false, 0)
	audio.SilenceFM()
	engine.SyncYM2612Desktop(ym, nil)

	// 2. Test audio.SetFMCh3Special + audio.SetFMCh3OpFreq + audio.FMKeyMask.
	audio.SetFMPatch(2, audio.FMPatch{
		ALG: 7,
		FB:  0,
		PAN: audio.PanBoth,
		Ops: [4]audio.FMOperator{
			{MUL: 1, TL: 6, AR: 31, D1R: 0, D2R: 0, D1L: 0, RR: 15},
			{MUL: 1, TL: 6, AR: 31, D1R: 0, D2R: 0, D1L: 0, RR: 15},
			{MUL: 1, TL: 6, AR: 31, D1R: 0, D2R: 0, D1L: 0, RR: 15},
			{MUL: 1, TL: 6, AR: 31, D1R: 0, D2R: 0, D1L: 0, RR: 15},
		},
	})
	audio.SetFMCh3Special(true)
	audio.SetFMCh3OpFreq(0, 4, 0x284) // ~261.7 Hz
	audio.SetFMCh3OpFreq(1, 4, 0x32B) // ~329.6 Hz
	audio.SetFMCh3OpFreq(2, 4, 0x3C4) // ~391.8 Hz
	audio.SetFMCh3OpFreq(3, 5, 0x284) // ~523.4 Hz
	audio.FMKeyMask(2, 0x0F)
	engine.SyncYM2612Desktop(ym, nil)

	ym.RenderPCM16(buf)
	mono := make([]float64, 4096)
	for i := 0; i < 4096; i++ {
		mono[i] = float64(buf[i*2]) / 32768.0
	}
	freqs := []float64{261.7, 329.6, 391.8, 523.4}
	for idx, f := range freqs {
		if mag := goertzelMagAudioTest(mono[512:], 44100, f); mag < 0.03 {
			t.Fatalf("Ch3 Special Op%d at %.1f Hz too weak: mag=%v", idx+1, f, mag)
		}
	}

	// audio.FMKeyMask(2, 0x05) keeps Op1 and Op3 active while releasing Op2 and Op4.
	audio.FMKeyMask(2, 0x05)
	engine.SyncYM2612Desktop(ym, nil)
	ym.RenderPCM16(buf)
	ym.RenderPCM16(buf)
	for i := 0; i < 4096; i++ {
		mono[i] = float64(buf[i*2]) / 32768.0
	}
	if m1 := goertzelMagAudioTest(mono[512:], 44100, 261.7); m1 < 0.03 {
		t.Fatalf("Op1 (261.7 Hz) dropped after audio.FMKeyMask(2, 0x05): %v", m1)
	}
	if m2 := goertzelMagAudioTest(mono[512:], 44100, 329.6); m2 > 0.002 {
		t.Fatalf("Op2 (329.6 Hz) did not release after audio.FMKeyMask(2, 0x05): %v", m2)
	}
	if m3 := goertzelMagAudioTest(mono[512:], 44100, 391.8); m3 < 0.03 {
		t.Fatalf("Op3 (391.8 Hz) dropped after audio.FMKeyMask(2, 0x05): %v", m3)
	}
	if m4 := goertzelMagAudioTest(mono[512:], 44100, 523.4); m4 > 0.002 {
		t.Fatalf("Op4 (523.4 Hz) did not release after audio.FMKeyMask(2, 0x05): %v", m4)
	}

	// Disabling Ch3 Special Mode collapses all 4 ops back to Ch3 base frequency.
	audio.SetFMCh3Special(false)
	audio.SetFMFreq(2, 5, 0x284)
	audio.FMKeyMask(2, 0x00)
	engine.SyncYM2612Desktop(ym, nil)
	audio.FMKeyMask(2, 0x0F)
	engine.SyncYM2612Desktop(ym, nil)
	ym.RenderPCM16(buf)
	for i := 0; i < 4096; i++ {
		mono[i] = float64(buf[i*2]) / 32768.0
	}
	mC5 := goertzelMagAudioTest(mono[512:], 44100, 523.4)
	if mC5 < 0.08 {
		t.Fatalf("expected combined Ch3 523.4 Hz energy in normal mode, got %v", mC5)
	}
	if mC4 := goertzelMagAudioTest(mono[512:], 44100, 261.7); mC4 > mC5*0.1 {
		t.Fatalf("unexpected Op1 261.7 Hz energy in normal Ch3 mode: c4=%v c5=%v", mC4, mC5)
	}

	// 3. Fail-fast panics on out-of-range arguments.
	for _, bad := range []func(){
		func() { audio.SetFMLFO(true, 8) },
		func() { audio.SetFMCh3OpFreq(4, 4, 644) },
		func() { audio.FMKeyMask(6, 0x0F) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid FM hardware argument")
				}
			}()
			bad()
		}()
	}
}
