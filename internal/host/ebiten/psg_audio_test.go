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
)

func readStereoF32Samples(t *testing.T, r io.Reader, count int) []float32 {
	t.Helper()
	buf := make([]byte, count*8)
	if _, err := io.ReadFull(r, buf); err != nil {
		t.Fatalf("io.ReadFull(%d bytes) failed: %v", len(buf), err)
	}
	out := make([]float32, count)
	for i := 0; i < count; i++ {
		lBits := binary.LittleEndian.Uint32(buf[i*8 : i*8+4])
		rBits := binary.LittleEndian.Uint32(buf[i*8+4 : i*8+8])
		l := math.Float32frombits(lBits)
		right := math.Float32frombits(rBits)
		if math.IsNaN(float64(l)) || math.IsInf(float64(l), 0) {
			t.Fatalf("non-finite left sample at %d: %v", i, l)
		}
		if l != right {
			t.Fatalf("stereo L/R mismatch at %d: L=%v R=%v", i, l, right)
		}
		out[i] = l
	}
	return out
}

func measureZeroCrossingFreq(samples []float32, sampleRate float64) float64 {
	var crossings []int
	for i := 1; i < len(samples); i++ {
		if samples[i-1] < 0 && samples[i] >= 0 {
			crossings = append(crossings, i)
		}
	}
	if len(crossings) < 2 {
		return 0
	}
	span := float64(crossings[len(crossings)-1] - crossings[0])
	cycles := float64(len(crossings) - 1)
	return (cycles * sampleRate) / span
}

func slicePeakAbs(samples []float32) float64 {
	peak := 0.0
	for _, s := range samples {
		if a := math.Abs(float64(s)); a > peak {
			peak = a
		}
	}
	return peak
}

func sliceRMS(samples []float32) float64 {
	if len(samples) == 0 {
		return 0
	}
	sum := 0.0
	for _, s := range samples {
		v := float64(s)
		sum += v * v
	}
	return math.Sqrt(sum / float64(len(samples)))
}

func TestPSGFrameLockedQueueTiming(t *testing.T) {
	p := NewPSGSynth(44100)
	stream := p.StreamF32()

	var all []float32

	// Step 1 (frames 0..2, samples 0..2204): period 140 (~799 Hz), atten 8 (quiet).
	p.SetTone(0, 140, 8)
	for f := 0; f < 3; f++ {
		p.StepFrame()
	}
	all = append(all, readStereoF32Samples(t, stream, 2205)...)

	// Step 2 (frames 3..5, samples 2205..4409): period 70 (~1598 Hz), atten 0 (loud).
	p.SetTone(0, 70, 0)
	for f := 0; f < 3; f++ {
		p.StepFrame()
	}
	all = append(all, readStereoF32Samples(t, stream, 2205)...)

	// Step 3 (frames 6..8, samples 4410..6614): period 280 (~399.5 Hz), atten 10 (soft).
	p.SetTone(0, 280, 10)
	for f := 0; f < 3; f++ {
		p.StepFrame()
	}
	all = append(all, readStereoF32Samples(t, stream, 2205)...)

	if len(all) != 6615 {
		t.Fatalf("total sample count = %d, want 6615", len(all))
	}

	// Verify envelope transition occurs at exact offset 2205 (never before, jumps immediately after).
	preJumpPeak := slicePeakAbs(all[1500:2205])
	if preJumpPeak > 0.009 {
		t.Fatalf("pre-2205 quiet segment peak = %v, want <= 0.009", preJumpPeak)
	}
	postJumpPeak := slicePeakAbs(all[2205:2300])
	if postJumpPeak < 0.026 {
		t.Fatalf("post-2205 loud segment peak = %v, want >= 0.026", postJumpPeak)
	}
	firstLoudOffset := -1
	for i := 0; i < 4410; i++ {
		if math.Abs(float64(all[i])) > 0.012 {
			firstLoudOffset = i
			break
		}
	}
	if firstLoudOffset < 2205 || firstLoudOffset > 2208 {
		t.Fatalf("loud envelope onset at sample %d, want exact boundary 2205..2208", firstLoudOffset)
	}

	// Verify envelope drop occurs at exact offset 4410.
	preDropPeak := slicePeakAbs(all[4000:4410])
	if preDropPeak < 0.026 {
		t.Fatalf("pre-4410 loud segment peak = %v, want >= 0.026", preDropPeak)
	}
	postDropPeak := slicePeakAbs(all[4440:6615])
	if postDropPeak > 0.009 {
		t.Fatalf("post-4410 soft segment peak = %v, want <= 0.009", postDropPeak)
	}

	// Verify pitch in each 3-frame segment matches expected SN76489 divider frequencies.
	f1 := measureZeroCrossingFreq(all[200:2205], 44100)
	f2 := measureZeroCrossingFreq(all[2350:4410], 44100)
	f3 := measureZeroCrossingFreq(all[4600:6615], 44100)
	if math.Abs(f1-799.0) > 15.0 {
		t.Fatalf("step 1 freq = %.2f Hz, want ~799 Hz", f1)
	}
	if math.Abs(f2-1598.0) > 25.0 {
		t.Fatalf("step 2 freq = %.2f Hz, want ~1598 Hz", f2)
	}
	if math.Abs(f3-399.5) > 15.0 {
		t.Fatalf("step 3 freq = %.2f Hz, want ~399.5 Hz", f3)
	}
}

func TestPSGQueueLatencyCap(t *testing.T) {
	p := NewPSGSynth(44100)
	stream := p.StreamF32()

	// Push 2 silent frames (dropped once queue exceeds 4 frames), then 4 active frames.
	p.StepFrame()
	p.StepFrame()
	p.SetTone(0, 120, 0)
	for i := 0; i < 4; i++ {
		p.StepFrame()
	}

	if p.ringLen != 4*735 {
		t.Fatalf("queued samples = %d, want %d (4 frames cap)", p.ringLen, 4*735)
	}

	samples := readStereoF32Samples(t, stream, 4*735)
	if sliceRMS(samples[0:735]) < 0.014 {
		t.Fatalf("expected oldest silent frames to be dropped so remaining first frame is active")
	}
	if p.ringLen != 0 {
		t.Fatalf("expected ring buffer drained to 0, got %d", p.ringLen)
	}
}

func TestPSGStreamF32SeamlessLiveContinuation(t *testing.T) {
	p := NewPSGSynth(44100)
	stream := p.StreamF32()

	p.SetTone(0, 100, 0)
	p.StepFrame() // Queues 735 stereo samples.

	// Read 1470 stereo samples: 0..734 from ring buffer, 735..1469 from continuous live synthesis.
	samples := readStereoF32Samples(t, stream, 1470)

	normalMaxStep := 0.0
	for i := 100; i < 700; i++ {
		d := math.Abs(float64(samples[i] - samples[i-1]))
		if d > normalMaxStep {
			normalMaxStep = d
		}
	}
	boundaryMaxStep := 0.0
	for i := 730; i <= 742; i++ {
		d := math.Abs(float64(samples[i] - samples[i-1]))
		if d > boundaryMaxStep {
			boundaryMaxStep = d
		}
	}
	if boundaryMaxStep > normalMaxStep*1.05 {
		t.Fatalf("underrun boundary step %v exceeds normal intra-frame max step %v", boundaryMaxStep, normalMaxStep)
	}

	rmsQueued := sliceRMS(samples[600:735])
	rmsLive := sliceRMS(samples[735:870])
	if math.Abs(rmsQueued-rmsLive) > rmsQueued*0.08 {
		t.Fatalf("RMS discontinuity at ring->live boundary: queued=%v live=%v", rmsQueued, rmsLive)
	}

	// Verify odd/small buffer Read calls never return 0, nil and maintain stream integrity.
	var odd [5]byte
	n, err := stream.Read(odd[:])
	if err != nil || n != 5 {
		t.Fatalf("small odd Read(5) returned (%d, %v), want (5, nil)", n, err)
	}
	var tail [11]byte
	n, err = stream.Read(tail[:])
	if err != nil || n != 11 {
		t.Fatalf("small odd Read(11) returned (%d, %v), want (11, nil)", n, err)
	}
	var merged [16]byte
	copy(merged[0:5], odd[:])
	copy(merged[5:16], tail[:])
	l0 := math.Float32frombits(binary.LittleEndian.Uint32(merged[0:4]))
	r0 := math.Float32frombits(binary.LittleEndian.Uint32(merged[4:8]))
	l1 := math.Float32frombits(binary.LittleEndian.Uint32(merged[8:12]))
	r1 := math.Float32frombits(binary.LittleEndian.Uint32(merged[12:16]))
	if l0 != r0 || l1 != r1 || l0 == 0 && l1 == 0 {
		t.Fatalf("unaligned small reads corrupted stereo alignment: (%v,%v) (%v,%v)", l0, r0, l1, r1)
	}
}

func TestPSGSN76489NoiseDividerRate(t *testing.T) {
	// Periodic noise shifts a single 1-bit across 16 LFSR stages every N PSG ticks:
	//   mode 0: N=32  -> 223721.5625 / (16*32)  = 436.96 Hz
	//   mode 1: N=64  -> 223721.5625 / (16*64)  = 218.48 Hz
	//   mode 2: N=128 -> 223721.5625 / (16*128) = 109.24 Hz
	//   mode 3 (p2=50): N=100 -> 223721.5625 / (16*100) = 139.83 Hz
	cases := []struct {
		name   string
		mode   uint8
		p2     uint16
		wantHz float64
	}{
		{name: "mode0_div32", mode: 0, p2: 0, wantHz: 437},
		{name: "mode1_div64", mode: 1, p2: 0, wantHz: 218.5},
		{name: "mode2_div128", mode: 2, p2: 0, wantHz: 109.2},
		{name: "mode3_2xp2_50", mode: 3, p2: 50, wantHz: 139.8},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := NewPSGSynth(44100)
			if tc.p2 > 0 {
				p.SetTone(2, tc.p2, 15)
			}
			p.SetNoise(tc.mode, 0)
			samples := readStereoF32Samples(t, p.StreamF32(), 44100)
			pulses := 0
			for i := 1; i < len(samples); i++ {
				if samples[i-1] <= 0.02 && samples[i] > 0.02 {
					pulses++
				}
			}
			if math.Abs(float64(pulses)-tc.wantHz) > 3.0 {
				t.Fatalf("%s pulse rate = %d Hz, want ~%.1f Hz", tc.name, pulses, tc.wantHz)
			}
		})
	}

	// Verify p2 <= 1 guard in noise mode 3 never loops infinitely or produces NaN.
	for _, p2 := range []uint16{0, 1} {
		p := NewPSGSynth(44100)
		p.SetTone(2, p2, 15)
		p.SetNoise(7, 0)
		samples := readStereoF32Samples(t, p.StreamF32(), 512)
		if slicePeakAbs(samples) == 0 {
			t.Fatalf("expected non-zero guarded white noise for p2=%d", p2)
		}
	}
}

func TestPSGTonePeriodLe1FlatOutput(t *testing.T) {
	for _, period := range []uint16{0, 1} {
		p := NewPSGSynth(44100)
		p.SetTone(0, period, 0)
		samples := readStereoF32Samples(t, p.StreamF32(), 2048)

		if p.toneOut[0] != 1 {
			t.Fatalf("period=%d expected toneOut[0]==1, got %d", period, p.toneOut[0])
		}
		if samples[2] <= 0.014 {
			t.Fatalf("period=%d expected strong initial +1 pulse, got %v", period, samples[2])
		}
		for i, s := range samples {
			if s < 0 {
				t.Fatalf("period=%d sample[%d]=%v should stay non-negative (flat +1, no oscillation)", period, i, s)
			}
		}
		// 20 Hz DC blocker attenuates steady flat +1 toward 0 over ~46ms.
		if samples[len(samples)-1] >= 0.005 {
			t.Fatalf("period=%d expected DC blocker decay near 0, got %v", period, samples[len(samples)-1])
		}
	}

	// Period 2 must oscillate with negative and positive excursions.
	p2 := NewPSGSynth(44100)
	p2.SetTone(0, 2, 0)
	s2 := readStereoF32Samples(t, p2.StreamF32(), 256)
	hasNeg := false
	for _, v := range s2 {
		if v < -0.0005 {
			hasNeg = true
			break
		}
	}
	if !hasNeg {
		t.Fatalf("period=2 should oscillate below zero, got none")
	}
}

func TestPSGNoiseAttenuationPreservesLFSR(t *testing.T) {
	p := NewPSGSynth(44100)
	p.SetNoise(4, 0)
	_ = readStereoF32Samples(t, p.StreamF32(), 256)
	if p.noiseLFSR == 0x8000 {
		t.Fatalf("expected LFSR to advance from 0x8000 during playback")
	}
	before := p.noiseLFSR

	// Same mode via SetNoise must preserve LFSR.
	p.SetNoise(4, 6)
	if p.noiseLFSR != before {
		t.Fatalf("SetNoise with unchanged mode reset LFSR: got 0x%04X, want 0x%04X", p.noiseLFSR, before)
	}

	// SetNoiseAttenuation must preserve LFSR.
	p.SetNoiseAttenuation(10)
	if p.noiseLFSR != before || p.atten[3] != 10 {
		t.Fatalf("SetNoiseAttenuation modified LFSR or missed atten: lfsr=0x%04X atten=%d", p.noiseLFSR, p.atten[3])
	}

	// Mode change via SetNoise must reset LFSR to 0x8000.
	p.SetNoise(5, 10)
	if p.noiseLFSR != 0x8000 {
		t.Fatalf("SetNoise mode change did not reset LFSR: got 0x%04X", p.noiseLFSR)
	}

	// Raw hardware port write 0xE0|mode always resets LFSR even if mode is unchanged.
	_ = readStereoF32Samples(t, p.StreamF32(), 256)
	if p.noiseLFSR == 0x8000 {
		t.Fatalf("expected LFSR to advance again before WriteByte check")
	}
	if err := p.WriteByte(0xE5); err != nil {
		t.Fatalf("WriteByte failed: %v", err)
	}
	if p.noiseLFSR != 0x8000 {
		t.Fatalf("raw WriteByte(0xE5) did not reset LFSR per hardware spec: got 0x%04X", p.noiseLFSR)
	}
}

func TestPSGSilenceZeroAndNoDCPop(t *testing.T) {
	// Silenced from reset produces exact zero across all output paths.
	p := NewPSGSynth(44100)
	p.StepFrame()
	f32 := readStereoF32Samples(t, p.StreamF32(), 1470)
	for i, v := range f32 {
		if v != 0 {
			t.Fatalf("silenced StreamF32 sample[%d] = %v, want 0", i, v)
		}
	}
	var pcm16 [512]int16
	p.RenderPCM16(pcm16[:])
	for i, v := range pcm16 {
		if v != 0 {
			t.Fatalf("silenced RenderPCM16[%d] = %d, want 0", i, v)
		}
	}
	var rawBytes [256]byte
	if n, err := p.Read(rawBytes[:]); err != nil || n != len(rawBytes) {
		t.Fatalf("silenced Read returned (%d, %v)", n, err)
	}
	for i, b := range rawBytes {
		if b != 0 {
			t.Fatalf("silenced Read byte[%d] = %d, want 0", i, b)
		}
	}

	// Silence must not reset toneOut/noiseOut polarity to +1.
	p.SetTone(0, 100, 0)
	p.SetNoise(4, 0)
	for i := 0; i < 4096; i++ {
		_ = p.stepSampleF32()
		if p.toneOut[0] == -1 && p.noiseOut == -1 {
			break
		}
	}
	if p.toneOut[0] != -1 || p.noiseOut != -1 {
		t.Fatalf("expected negative oscillator phase before Silence test")
	}
	p.Silence()
	if p.toneOut[0] != -1 || p.noiseOut != -1 {
		t.Fatalf("Silence forcibly reset oscillator polarity: toneOut=%d noiseOut=%d", p.toneOut[0], p.noiseOut)
	}
	for ch := 0; ch < 4; ch++ {
		if p.atten[ch] != 0x0F {
			t.Fatalf("Silence did not mute ch %d: atten=%d", ch, p.atten[ch])
		}
	}

	// Bounded max sample-to-sample step on Silence transition (no DC pop).
	p2 := NewPSGSynth(44100)
	p2.SetTone(0, 100, 0)
	pre := readStereoF32Samples(t, p2.StreamF32(), 735)
	p2.Silence()
	post := readStereoF32Samples(t, p2.StreamF32(), 2205)

	boundaryStep := math.Abs(float64(post[0] - pre[len(pre)-1]))
	if boundaryStep > 0.085 {
		t.Fatalf("silence transition boundary step = %v, want <= 0.085 (below raw single-channel 0.125)", boundaryStep)
	}
	for i := 1; i < len(post); i++ {
		step := math.Abs(float64(post[i] - post[i-1]))
		if step > 0.085 {
			t.Fatalf("post-silence sample step[%d] = %v, want <= 0.085", i, step)
		}
	}
	if math.Abs(float64(post[len(post)-1])) > 1e-3 {
		t.Fatalf("post-silence DC tail did not settle near 0: got %v", post[len(post)-1])
	}
}

func TestPSGBoxcarFractionalIntegration(t *testing.T) {
	p := NewPSGSynth(44100)
	p.SetTone(0, 20, 0)
	samples := readStereoF32Samples(t, p.StreamF32(), 256)

	// Fractional edge samples must produce intermediate values between -0.028 and +0.028,
	// not exclusively saturated +/-peak levels from naive point sampling.
	intermediate := 0
	for _, s := range samples[20:] {
		a := math.Abs(float64(s))
		if a > 0.0015 && a < 0.028 {
			intermediate++
		}
	}
	if intermediate < 10 {
		t.Fatalf("expected fractional boxcar edge samples, found only %d intermediate values", intermediate)
	}
}
