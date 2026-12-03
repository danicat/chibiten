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
	"testing"

	"github.com/danicat/chibiten/internal/bake"
)

func buildSyntheticMultiBandXGC(t *testing.T, loopFrames int) []byte {
	t.Helper()
	var data []byte
	ym0 := func(reg, val byte) { data = append(data, 0x52, reg, val) }
	psg := func(val byte) { data = append(data, 0x50, val) }

	// Configure FM Ch0 (bass ~110 Hz, Block 2 Fnum 0x29A) and FM Ch1 (mid ~440 Hz, Block 4 Fnum 0x29A).
	for ch := byte(0); ch < 2; ch++ {
		ym0(0xB0+ch, 0x07) // ALG=7, FB=0
		ym0(0xB4+ch, 0xC0) // L+R pan
		for op := byte(0); op < 4; op++ {
			off := op*4 + ch
			ym0(0x30+off, 0x01)
			if op == 3 {
				ym0(0x40+off, 0x04) // loud carrier
			} else {
				ym0(0x40+off, 0x7F)
			}
			ym0(0x50+off, 0x1F)
			ym0(0x80+off, 0x0F)
		}
	}
	loopOff := len(data)
	ym0(0xA4, 0x12) // Ch0 Block 2 (~110 Hz)
	ym0(0xA0, 0x9A)
	ym0(0x28, 0xF0) // Key-On Ch0
	ym0(0xA5, 0x22) // Ch1 Block 4 (~440 Hz)
	ym0(0xA1, 0x9A)
	ym0(0x28, 0xF1) // Key-On Ch1
	// PSG Ch0 high tone (~1318 Hz: period = 3579545 / (32 * 1318) = 85 = 0x055)
	psg(0x80 | (0x55 & 0x0F))
	psg((0x55 >> 4) & 0x3F)
	psg(0x90 | 0x04) // moderate volume

	for f := 0; f < loopFrames; f++ {
		if f > 0 && f%16 == 0 {
			ym0(0x28, 0x00)
			ym0(0x28, 0x01)
			ym0(0x28, 0xF0)
			ym0(0x28, 0xF1)
			psg(0x90 | 0x04)
		}
		data = append(data, 0x62)
	}
	data = append(data, 0x66)

	vgm := make([]byte, 0x40+len(data))
	copy(vgm[0:4], "Vgm ")
	binary.LittleEndian.PutUint32(vgm[0x04:0x08], uint32(len(vgm)-4))
	binary.LittleEndian.PutUint32(vgm[0x08:0x0C], 0x00000150)
	binary.LittleEndian.PutUint32(vgm[0x0C:0x10], 3579545)
	binary.LittleEndian.PutUint32(vgm[0x18:0x1C], uint32(loopFrames*735))
	binary.LittleEndian.PutUint32(vgm[0x1C:0x20], uint32(0x40+loopOff-0x1C))
	binary.LittleEndian.PutUint32(vgm[0x20:0x24], uint32(loopFrames*735))
	binary.LittleEndian.PutUint32(vgm[0x24:0x28], 60)
	binary.LittleEndian.PutUint32(vgm[0x2C:0x30], 7670454)
	binary.LittleEndian.PutUint32(vgm[0x34:0x38], 0x40-0x34)
	copy(vgm[0x40:], data)

	xgc, err := bake.VGMToXGC(vgm)
	if err != nil {
		t.Fatalf("bake.VGMToXGC: %v", err)
	}
	return xgc
}

func buildSyntheticPCMSFX(freqDiv float64) []byte {
	const n = 2048
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		v := int(math.Round(70.0 * math.Sin(2*math.Pi*float64(i)/freqDiv)))
		out[i] = byte(int8(v))
	}
	return out
}

func analyzeStereoPCM16(samples []int16) (rms, peak, dc, maxStep float64) {
	n := len(samples) / 2
	var sumSq, sumDC, prevMono float64
	for i := 0; i < n; i++ {
		l := float64(samples[i*2]) / 32768.0
		r := float64(samples[i*2+1]) / 32768.0
		mono := 0.5 * (l + r)
		sumSq += l*l + r*r
		sumDC += mono
		if a := math.Abs(l); a > peak {
			peak = a
		}
		if a := math.Abs(r); a > peak {
			peak = a
		}
		if i > 0 {
			if d := math.Abs(mono - prevMono); d > maxStep {
				maxStep = d
			}
		}
		prevMono = mono
	}
	rms = math.Sqrt(sumSq / float64(len(samples)))
	dc = math.Abs(sumDC / float64(n))
	return rms, peak, dc, maxStep
}

func bandEnergyGoertzel(samples []float64, sampleRate float64, freqs []float64) float64 {
	total := 0.0
	for _, f := range freqs {
		m := goertzelMag(samples, sampleRate, f)
		total += m * m
	}
	return math.Sqrt(total)
}

func TestYM2612Channel6DACAndPan(t *testing.T) {
	ym := NewYM2612Synth(44100)
	ym.WriteReg(0, 0x2B, 0x80) // Enable Ch6 DAC
	ym.WriteReg(1, 0xB6, 0x80) // Pan Ch6 Left only

	const totalSamples = 4096
	pcm := make([]int16, totalSamples*2)
	const freqHz = 350.0
	for i := 0; i < totalSamples; i++ {
		v := math.Sin(2.0 * math.Pi * freqHz * float64(i) / 44100.0)
		u8 := uint8(math.Round(v*110.0 + 128.0))
		ym.WriteReg(0, 0x2A, u8)
		ym.RenderPCM16(pcm[i*2 : i*2+2])
	}

	left := make([]float32, totalSamples)
	sumSqL := 0.0
	for i := 0; i < totalSamples; i++ {
		if pcm[i*2+1] != 0 {
			t.Fatalf("expected silent right channel with 0xB6=0x80, got %d at %d", pcm[i*2+1], i)
		}
		v := float32(pcm[i*2]) / 32768.0
		left[i] = v
		sumSqL += float64(v) * float64(v)
	}
	rmsL := math.Sqrt(sumSqL / float64(totalSamples))
	if rmsL < 0.04 {
		t.Fatalf("DAC left RMS too low: %v", rmsL)
	}
	gotHz := measureZeroCrossingFreq(left[512:], 44100)
	if math.Abs(gotHz-freqHz) > 8.0 {
		t.Fatalf("DAC sine frequency got %.2f Hz, want ~%.1f Hz", gotHz, freqHz)
	}

	// Disable DAC and confirm smooth decay without a step spike.
	ym.WriteReg(0, 0x2B, 0x00)
	ym.WriteReg(1, 0xB6, 0xC0)
	tail := make([]int16, 2048*2)
	ym.RenderPCM16(tail)
	_, _, _, maxStep := analyzeStereoPCM16(tail)
	if maxStep >= 0.08 {
		t.Fatalf("DAC disable step spike too large: maxStep=%v", maxStep)
	}
}

func TestXGMPlayerSyntheticBGMMetricsAndLoopContinuity(t *testing.T) {
	tracks := []struct {
		name      string
		numFrames int
		loopFrame int
	}{
		{name: "synthetic_track_a", numFrames: 420, loopFrame: 300},
		{name: "synthetic_track_b", numFrames: 380, loopFrame: 240},
	}

	for _, tc := range tracks {
		t.Run(tc.name, func(t *testing.T) {
			xgc := buildSyntheticMultiBandXGC(t, tc.loopFrame)
			psg := NewPSGSynth(44100)
			ym := NewYM2612Synth(44100)
			xgm := NewXGMPlayer(psg, ym)
			mixer := NewAudioMixer(psg, ym)
			mixer.SetXGM(xgm)

			if err := xgm.LoadXGC(xgc); err != nil {
				t.Fatalf("LoadXGC(%s): %v", tc.name, err)
			}

			spf := mixer.SamplesPerFrame()
			pcm := make([]int16, tc.numFrames*spf*2)
			mixer.RenderPCM16(pcm)

			if xgm.LoopCount() == 0 {
				t.Fatalf("%s did not reach loop within %d frames", tc.name, tc.numFrames)
			}

			rms, peak, dc, maxStep := analyzeStereoPCM16(pcm)
			preLoopRMS, _, _, _ := analyzeStereoPCM16(pcm[(tc.loopFrame-60)*spf*2 : tc.loopFrame*spf*2])
			postLoopRMS, _, _, _ := analyzeStereoPCM16(pcm[tc.loopFrame*spf*2 : (tc.loopFrame+60)*spf*2])
			t.Logf("%s metrics: rms=%.4f peak=%.4f dc=%.5f maxStep=%.4f preLoopRMS=%.4f postLoopRMS=%.4f loops=%d",
				tc.name, rms, peak, dc, maxStep, preLoopRMS, postLoopRMS, xgm.LoopCount())

			if rms < 0.04 {
				t.Fatalf("%s RMS too low: %v", tc.name, rms)
			}
			if peak >= 0.99 {
				t.Fatalf("%s peak clipped: %v", tc.name, peak)
			}
			if dc >= 0.01 {
				t.Fatalf("%s DC offset too high: %v", tc.name, dc)
			}
			if maxStep >= 0.25 {
				t.Fatalf("%s unexpected click/spike: maxStep=%v", tc.name, maxStep)
			}
			if preLoopRMS < 0.01 || postLoopRMS < 0.01 {
				t.Fatalf("%s silent across loop boundary: pre=%v post=%v", tc.name, preLoopRMS, postLoopRMS)
			}

			// Multi-band spectral check across bass, mid, and high bands (FM + PSG + PCM drums).
			mono := make([]float64, 32768)
			offset := 4 * 44100
			for i := 0; i < len(mono); i++ {
				idx := (offset + i) * 2
				mono[i] = 0.5 * (float64(pcm[idx]) + float64(pcm[idx+1])) / 32768.0
			}
			lowBand := bandEnergyGoertzel(mono, 44100, []float64{65, 82, 98, 110, 130, 146, 164})
			midBand := bandEnergyGoertzel(mono, 44100, []float64{261.6, 329.6, 392.0, 440.0, 523.3, 659.3})
			highBand := bandEnergyGoertzel(mono, 44100, []float64{1046.5, 1318.5, 1568.0, 2093.0, 3136.0})
			t.Logf("%s bands: low=%.5f mid=%.5f high=%.5f", tc.name, lowBand, midBand, highBand)
			if lowBand < 0.0015 || midBand < 0.0014 || highBand < 0.0004 {
				t.Fatalf("%s missing multi-band FM+PSG+PCM energy: low=%v mid=%v high=%v",
					tc.name, lowBand, midBand, highBand)
			}
		})
	}
}

func TestXGMPlayerStreamF32BufferingAndFourChannelPCMSFX(t *testing.T) {
	xgc := buildSyntheticMultiBandXGC(t, 240)
	sfxDivs := []float64{16.0, 24.0, 32.0, 48.0}

	psg := NewPSGSynth(44100)
	ym := NewYM2612Synth(44100)
	xgm := NewXGMPlayer(psg, ym)
	mixer := NewAudioMixer(psg, ym)
	mixer.SetXGM(xgm)

	for i, div := range sfxDivs {
		pcmData := buildSyntheticPCMSFX(div)
		if err := xgm.PCMSet(uint8(0x40+i), pcmData); err != nil {
			t.Fatalf("PCMSet(%d): %v", i, err)
		}
	}
	if err := xgm.LoadXGC(xgc); err != nil {
		t.Fatalf("LoadXGC: %v", err)
	}

	// Verify 4 concurrent 14 kHz PCM SFX channels trigger over active BGM with priority handling.
	xgm.PCMPlay(0x40, 8, 0)
	xgm.PCMPlay(0x41, 8, 1)
	xgm.PCMPlay(0x42, 8, 2)
	xgm.PCMPlay(0x43, 8, 3)

	// Lower priority must not preempt active channel 1.
	xgm.PCMPlay(0x40, 2, 1)
	xgm.mu.Lock()
	ch1Pos := xgm.pcmCh[1].pos
	ch1Len := len(xgm.pcmCh[1].data)
	xgm.mu.Unlock()
	if ch1Pos != 0 || ch1Len == 0 {
		t.Fatalf("expected channel 1 active at pos 0, got pos=%d len=%d", ch1Pos, ch1Len)
	}

	stream := mixer.StreamF32()
	spf := mixer.SamplesPerFrame()
	var collected []float32
	tmp := make([]byte, spf*8)

	for f := 0; f < 90; f++ {
		mixer.StepFrame()
		if _, err := io.ReadFull(stream, tmp); err != nil {
			t.Fatalf("StreamF32 ReadFull frame %d: %v", f, err)
		}
		for i := 0; i < spf; i++ {
			l := math.Float32frombits(binary.LittleEndian.Uint32(tmp[i*8 : i*8+4]))
			r := math.Float32frombits(binary.LittleEndian.Uint32(tmp[i*8+4 : i*8+8]))
			collected = append(collected, l, r)
		}
	}

	var sumSq, sumDC, peak, maxStep float64
	n := len(collected) / 2
	for i := 0; i < n; i++ {
		l := float64(collected[i*2])
		r := float64(collected[i*2+1])
		mono := 0.5 * (l + r)
		sumSq += l*l + r*r
		sumDC += mono
		if a := math.Abs(l); a > peak {
			peak = a
		}
		if a := math.Abs(r); a > peak {
			peak = a
		}
		if i > 0 {
			prevMono := 0.5 * (float64(collected[(i-1)*2]) + float64(collected[(i-1)*2+1]))
			if d := math.Abs(mono - prevMono); d > maxStep {
				maxStep = d
			}
		}
	}
	rms := math.Sqrt(sumSq / float64(len(collected)))
	dc := math.Abs(sumDC / float64(n))
	t.Logf("StreamF32 BGM+4xSFX metrics: rms=%.4f peak=%.4f dc=%.5f maxStep=%.4f", rms, peak, dc, maxStep)

	if rms < 0.04 || peak >= 0.99 || dc >= 0.01 || maxStep >= 0.15 {
		t.Fatalf("StreamF32 BGM+4xSFX out of bounds: rms=%v peak=%v dc=%v maxStep=%v", rms, peak, dc, maxStep)
	}

	// Verify AudioMixer 80 ms buffering, overflow crossfade, and adaptive drift resampling stay click-free (maxStep < 0.08)
	// when streaming XGM BGM + PCM through irregular WASM-like StepFrame/Read bursts.
	xgm2 := NewXGMPlayer(NewPSGSynth(44100), NewYM2612Synth(44100))
	mixer2 := NewAudioMixer(xgm2.psg, xgm2.ym)
	mixer2.SetXGM(xgm2)
	if err := xgm2.LoadXGC(xgc); err != nil {
		t.Fatalf("LoadXGC: %v", err)
	}
	stream2 := mixer2.StreamF32()
	bursts := []int{4, 1, 0, 3, 14, 0, 0, 2, 1, 0, 2, 1}
	reads := []int{512, 384, 512, 256, 512, 1024, 1024, 512, 735, 1024, 512, 512}
	var burstCollected []float32
	for bi := range bursts {
		for f := 0; f < bursts[bi]; f++ {
			mixer2.StepFrame()
		}
		buf := make([]byte, reads[bi]*8)
		if _, err := io.ReadFull(stream2, buf); err != nil {
			t.Fatalf("burst %d ReadFull: %v", bi, err)
		}
		for i := 0; i < reads[bi]; i++ {
			l := math.Float32frombits(binary.LittleEndian.Uint32(buf[i*8 : i*8+4]))
			r := math.Float32frombits(binary.LittleEndian.Uint32(buf[i*8+4 : i*8+8]))
			burstCollected = append(burstCollected, l, r)
		}
	}
	burstMaxStep := 0.0
	for i := 1; i < len(burstCollected)/2; i++ {
		m0 := 0.5 * (float64(burstCollected[(i-1)*2]) + float64(burstCollected[(i-1)*2+1]))
		m1 := 0.5 * (float64(burstCollected[i*2]) + float64(burstCollected[i*2+1]))
		if d := math.Abs(m1 - m0); d > burstMaxStep {
			burstMaxStep = d
		}
	}
	t.Logf("StreamF32 irregular WASM bursts maxStep=%.4f", burstMaxStep)
	if burstMaxStep >= 0.08 {
		t.Fatalf("StreamF32 irregular bursts click spike: maxStep=%v", burstMaxStep)
	}

	// Verify Pause/Resume stops and restores music cleanly (silence PCM first so long SFX 11.pcm doesn't mask pause tail).
	xgm2.Pause()
	if xgm2.Playing() {
		t.Fatalf("expected Playing()==false while paused")
	}
	pausePCM := make([]int16, 4096*2)
	mixer2.RenderPCM16(pausePCM)
	tailRMS, _, _, _ := analyzeStereoPCM16(pausePCM[len(pausePCM)-1024:])
	if tailRMS > 0.005 {
		t.Fatalf("paused music tail did not decay: rms=%v", tailRMS)
	}

	xgm2.Resume()
	if !xgm2.Playing() {
		t.Fatalf("expected Playing()==true after Resume")
	}
	resPCM := make([]int16, 45*mixer2.SamplesPerFrame()*2)
	mixer2.RenderPCM16(resPCM)
	resRMS, _, _, _ := analyzeStereoPCM16(resPCM)
	if resRMS < 0.02 {
		t.Fatalf("resumed music RMS too low: %v", resRMS)
	}
}

func TestXGMPlayerFailFastValidation(t *testing.T) {
	psg := NewPSGSynth(44100)
	ym := NewYM2612Synth(44100)
	xgm := NewXGMPlayer(psg, ym)

	if err := xgm.LoadXGC([]byte{1, 2, 3}); err == nil {
		t.Fatalf("expected error on short XGC")
	}
	badVer := make([]byte, 0x110)
	badVer[0xFE] = 0x09
	if err := xgm.LoadXGC(badVer); err == nil {
		t.Fatalf("expected error on unsupported XGC version")
	}
	if err := xgm.PCMSet(0, make([]byte, 256)); err == nil {
		t.Fatalf("expected error on PCMSet id 0")
	}
	if err := xgm.PCMSet(0x40, make([]byte, 128)); err == nil {
		t.Fatalf("expected error on short PCMSet sample")
	}
}

func TestXGMPlayerFloat64DACAndRawDACFallback(t *testing.T) {
	psg := NewPSGSynth(44100)
	ym := NewYM2612Synth(44100)
	xgm := NewXGMPlayer(psg, ym)
	mixer := NewAudioMixer(psg, ym)
	mixer.SetXGM(xgm)

	pcm := make([]byte, 512)
	for i := range pcm {
		pcm[i] = byte(int8(60 * math.Sin(2.0*math.Pi*float64(i)/16.0)))
	}
	if err := xgm.PCMSet(0x40, pcm); err != nil {
		t.Fatalf("PCMSet: %v", err)
	}
	xgm.PCMPlay(0x40, 8, 0)

	buf := make([]int16, 256*2)
	mixer.RenderPCM16(buf)
	if !ym.dacFloatEnabled {
		t.Fatalf("expected XGMPlayer PCM playback to use smooth float64 DAC mode")
	}

	// Direct 0x2A register write must revert to raw 8-bit DAC mode.
	ym.WriteReg(0, 0x2A, 0xA0)
	if ym.dacFloatEnabled || ym.dacSample != 0xA0 {
		t.Fatalf("WriteReg(0, 0x2A) did not revert to raw DAC: floatEnabled=%v sample=0x%02X",
			ym.dacFloatEnabled, ym.dacSample)
	}
}

func TestXGMPlayerSpectralNoiseRatioSyntheticTracks(t *testing.T) {
	tracks := []struct {
		name       string
		loopFrames int
	}{
		{name: "synthetic_a", loopFrames: 240},
		{name: "synthetic_b", loopFrames: 300},
	}

	const sampleRate = 44100.0
	const fftSize = 4096

	binHz := sampleRate / float64(fftSize)
	maxMusicBin := int(2000.0 / binHz)
	minHighBin := int(8000.0 / binHz)
	maxHighBin := int(21800.0 / binHz)

	// Build frequency bin list for < 2 kHz music band and 8-22 kHz noise band.
	var musicFreqs []float64
	for k := 2; k <= maxMusicBin; k++ {
		musicFreqs = append(musicFreqs, float64(k)*binHz)
	}
	var highFreqs []float64
	for k := minHighBin; k <= maxHighBin; k++ {
		highFreqs = append(highFreqs, float64(k)*binHz)
	}

	for _, tc := range tracks {
		t.Run(tc.name, func(t *testing.T) {
			xgc := buildSyntheticMultiBandXGC(t, tc.loopFrames)
			psg := NewPSGSynth(44100)
			ym := NewYM2612Synth(44100)
			xgm := NewXGMPlayer(psg, ym)
			mixer := NewAudioMixer(psg, ym)
			mixer.SetXGM(xgm)

			if err := xgm.LoadXGC(xgc); err != nil {
				t.Fatalf("LoadXGC(%s): %v", tc.name, err)
			}

			// Render 6 seconds of audio and measure steady window at 3..3.1s.
			spf := mixer.SamplesPerFrame()
			pcm := make([]int16, 360*spf*2)
			mixer.RenderPCM16(pcm)

			start := 180 * spf
			mono := make([]float64, fftSize)
			for i := 0; i < fftSize; i++ {
				idx := (start + i) * 2
				mono[i] = 0.5 * (float64(pcm[idx]) + float64(pcm[idx+1])) / 32768.0
			}

			musicEnergy := bandEnergyGoertzel(mono, sampleRate, musicFreqs)
			noiseEnergy := bandEnergyGoertzel(mono, sampleRate, highFreqs)
			ratioDB := 20.0 * math.Log10((noiseEnergy+1e-12)/(musicEnergy+1e-12))
			t.Logf("%s spectral energy: <2kHz=%.5f, 8-22kHz=%.5f, high/music=%.2f dB",
				tc.name, musicEnergy, noiseEnergy, ratioDB)

			if musicEnergy < 0.012 {
				t.Fatalf("%s <2kHz music energy too low: %v", tc.name, musicEnergy)
			}
			if ratioDB > -24.0 {
				t.Fatalf("%s 8-22kHz noise too loud relative to <2kHz music: %.2f dB (want <= -24 dB)", tc.name, ratioDB)
			}
		})
	}
}
