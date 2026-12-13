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

//go:build !chibiten_md && !chibiten_scd_sub

package mcd

import (
	"errors"
	"testing"

	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

func TestEncodePCM16ToRF5C164SignMagnitudeAndClamp(t *testing.T) {
	cases := []struct {
		in      int16
		want    byte
		decoded int8
	}{
		{0, 0x80, 0},
		{1, 0x80, 0},
		{256, 0x81, 1},
		{16384, 0xC0, 64},
		{32256, 0xFE, 126},  // 126 << 8
		{32512, 0xFE, 126},  // 127 << 8 would be 0xFF -> clamped to 0xFE
		{32767, 0xFE, 126},  // max positive -> clamped to 0xFE (never 0xFF)
		{-1, 0x00, 0},       // small negative magnitude truncates to 0
		{-256, 0x01, -1},    // -1 << 8
		{-16384, 0x40, -64}, // -64 << 8
		{-32512, 0x7F, -127},
		{-32767, 0x7F, -127},
		{-32768, 0x7F, -127}, // min int16 clamped to magnitude 127 without sign flip
	}

	src := make([]int16, len(cases))
	for i, tc := range cases {
		src[i] = tc.in
	}
	dst := make([]byte, len(cases))
	n := EncodePCM16ToRF5C164(src, dst)
	if n != len(cases) {
		t.Fatalf("EncodePCM16ToRF5C164 wrote %d bytes, want %d", n, len(cases))
	}
	for i, tc := range cases {
		if dst[i] == PCMLoopSentinel {
			t.Fatalf("case %d (in=%d) emitted forbidden 0xFF loop sentinel", i, tc.in)
		}
		if dst[i] != tc.want {
			t.Errorf("EncodePCM16ToRF5C164(%d) = 0x%02X, want 0x%02X", tc.in, dst[i], tc.want)
		}
		if got := ebitenhost.DecodeRF5C164Sample(dst[i]); got != tc.decoded {
			t.Errorf("DecodeRF5C164Sample(0x%02X) = %d, want %d", dst[i], got, tc.decoded)
		}
	}

	// Exhaustive check: no int16 input may ever produce 0xFF.
	allSrc := make([]int16, 65536)
	allDst := make([]byte, 65536)
	for i := 0; i < 65536; i++ {
		allSrc[i] = int16(i - 32768)
	}
	if n := EncodePCM16ToRF5C164(allSrc, allDst); n != 65536 {
		t.Fatalf("exhaustive encode wrote %d, want 65536", n)
	}
	for i, b := range allDst {
		if b == PCMLoopSentinel {
			t.Fatalf("input %d produced forbidden 0xFF sentinel", allSrc[i])
		}
	}

	// Destination shorter than source writes len(dst) bytes.
	shortDst := make([]byte, 3)
	if n := EncodePCM16ToRF5C164(src, shortDst); n != 3 {
		t.Fatalf("short dst wrote %d, want 3", n)
	}
}

func TestAppendRF5C164StopPad(t *testing.T) {
	// Empty destination writes 0 bytes.
	if n := AppendRF5C164StopPad(nil, 16); n != 0 {
		t.Fatalf("nil dst wrote %d, want 0", n)
	}

	// padLen <= 0 still writes at least 1 sentinel byte.
	buf := make([]byte, 4)
	if n := AppendRF5C164StopPad(buf, 0); n != 1 {
		t.Fatalf("padLen=0 wrote %d, want 1", n)
	}
	if buf[0] != PCMLoopSentinel || buf[1] != 0 {
		t.Fatalf("padLen=0 wrote %x, want [ff 00 00 00]", buf)
	}

	// Standard 16-byte stop pad.
	pad := make([]byte, 20)
	if n := AppendRF5C164StopPad(pad, 16); n != 16 {
		t.Fatalf("padLen=16 wrote %d, want 16", n)
	}
	for i := 0; i < 16; i++ {
		if pad[i] != PCMLoopSentinel {
			t.Fatalf("pad[%d] = 0x%02X, want 0xFF", i, pad[i])
		}
	}
	if pad[16] != 0 {
		t.Fatalf("pad[16] = 0x%02X, want untouched 0x00", pad[16])
	}

	// padLen larger than dst clamps to len(dst).
	small := make([]byte, 5)
	if n := AppendRF5C164StopPad(small, 32); n != 5 {
		t.Fatalf("clamped pad wrote %d, want 5", n)
	}
	for i, b := range small {
		if b != PCMLoopSentinel {
			t.Fatalf("small[%d] = 0x%02X, want 0xFF", i, b)
		}
	}
}

func peakStereoAbs(samples []int16) (int, int) {
	maxL, maxR := 0, 0
	for i := 0; i+1 < len(samples); i += 2 {
		l := int(samples[i])
		if l < 0 {
			l = -l
		}
		if l > maxL {
			maxL = l
		}
		r := int(samples[i+1])
		if r < 0 {
			r = -r
		}
		if r > maxR {
			maxR = r
		}
	}
	return maxL, maxR
}

func TestDesktopPCMBridgeUploadPlayStop(t *testing.T) {
	// Without an active mixer, UploadPCM/PlayPCM/StopPCM/LoadPCMFromDisc must fail fast.
	ebitenhost.SetActiveAudioMixer(nil)
	if err := UploadPCM(0x0100, 0, []byte{0xC0}); !errors.Is(err, ErrHardwareRequired) {
		t.Fatalf("UploadPCM without mixer = %v, want ErrHardwareRequired", err)
	}
	if err := PlayPCM(PCMChannel{Channel: 0}); !errors.Is(err, ErrHardwareRequired) {
		t.Fatalf("PlayPCM without mixer = %v, want ErrHardwareRequired", err)
	}
	if err := StopPCM(0x01); !errors.Is(err, ErrHardwareRequired) {
		t.Fatalf("StopPCM without mixer = %v, want ErrHardwareRequired", err)
	}
	if err := LoadPCMFromDisc(16, 0x0100, 64); !errors.Is(err, ErrHardwareRequired) {
		t.Fatalf("LoadPCMFromDisc without mixer = %v, want ErrHardwareRequired", err)
	}

	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() { ebitenhost.SetActiveAudioMixer(nil) })

	// Argument validation with active mixer.
	if err := UploadPCM(0x0100, 0, nil); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("UploadPCM empty = %v, want ErrInvalidArg", err)
	}
	if err := UploadPCM(0xFFFF, 0, []byte{0xC0, 0xC0}); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("UploadPCM overflow = %v, want ErrInvalidArg", err)
	}
	if err := PlayPCM(PCMChannel{Channel: PCMChannelCount}); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("PlayPCM invalid channel = %v, want ErrInvalidArg", err)
	}
	if err := LoadPCMFromDisc(16, 0x0100, 64); !errors.Is(err, ErrHardwareRequired) {
		t.Fatalf("LoadPCMFromDisc with mixer = %v, want ErrHardwareRequired", err)
	}

	// Encode a positive PCM16 wave + stop pad and upload to 0x0100.
	raw := make([]int16, 64)
	for i := range raw {
		raw[i] = 24576
	}
	encoded := make([]byte, len(raw)+16)
	n := EncodePCM16ToRF5C164(raw, encoded)
	n += AppendRF5C164StopPad(encoded[n:], 16)
	if err := UploadPCM(0x0100, 0, encoded[:n]); err != nil {
		t.Fatalf("UploadPCM: %v", err)
	}

	// Verify Wave RAM bytes landed in the mixer's RF5C164Synth.
	rf := mixer.RF5C164()
	if got := rf.ReadWaveRAM(0x0100); got != 0xE0 {
		t.Fatalf("ReadWaveRAM(0x0100) = 0x%02X, want 0xE0", got)
	}
	if got := rf.ReadWaveRAM(0x0140); got != PCMLoopSentinel {
		t.Fatalf("ReadWaveRAM(0x0140) = 0x%02X, want 0xFF", got)
	}

	// Looping playback on channel 0, left-only pan (L=15, R=0).
	if err := PlayPCM(PCMChannel{
		Channel:  0,
		Env:      0xFF,
		Pan:      PackPCMPan(0x0F, 0x00),
		FreqStep: CalcPCMFreqStep(PCMSampleRateHz),
		LoopAddr: 0x0100,
		StartMSB: 0x01,
	}); err != nil {
		t.Fatalf("PlayPCM looping: %v", err)
	}

	frame := make([]int16, mixer.SamplesPerFrame()*2)
	mixer.RenderPCM16(frame)
	maxL, maxR := peakStereoAbs(frame)
	if maxL == 0 {
		t.Fatalf("expected non-zero left audio from PlayPCM, got 0")
	}
	if maxR != 0 {
		t.Fatalf("expected zero right audio for left-only pan, got %d", maxR)
	}

	// Stop channel 0 and verify silence on subsequent rendered frame.
	if err := StopPCM(1 << 0); err != nil {
		t.Fatalf("StopPCM(0x01): %v", err)
	}
	// Drain one sample of interpolation and render a clean frame.
	mixer.RenderPCM16(frame)
	mixer.RenderPCM16(frame)
	maxL, maxR = peakStereoAbs(frame)
	if maxL != 0 || maxR != 0 {
		t.Fatalf("expected silence after StopPCM, got L=%d R=%d", maxL, maxR)
	}

	// One-shot playback with LoopAddr pointing into the 0xFF stop pad at 0x0140.
	if err := PlayPCM(PCMChannel{
		Channel:  2,
		Env:      0xFF,
		Pan:      PackPCMPan(0x00, 0x0F), // right-only
		FreqStep: CalcPCMFreqStep(PCMSampleRateHz),
		LoopAddr: 0x0140,
		StartMSB: 0x01,
	}); err != nil {
		t.Fatalf("PlayPCM one-shot: %v", err)
	}
	mixer.RenderPCM16(frame)
	maxL, maxR = peakStereoAbs(frame)
	if maxR == 0 {
		t.Fatalf("expected non-zero right audio during one-shot playback")
	}
	if maxL != 0 {
		t.Fatalf("expected zero left audio for right-only pan, got %d", maxL)
	}
	// After 64 samples at 32.552 kHz (~2 ms), the next full 16.7 ms frame must be silent.
	mixer.RenderPCM16(frame)
	maxL, maxR = peakStereoAbs(frame)
	if maxL != 0 || maxR != 0 {
		t.Fatalf("expected silence after one-shot hit 0xFF stop pad, got L=%d R=%d", maxL, maxR)
	}

	// PlayPCMAsync must match PlayPCM on desktop RF5C164Synth.
	if err := PlayPCMAsync(PCMChannel{
		Channel:  3,
		Env:      0xFF,
		Pan:      PackPCMPan(0x0F, 0x0F),
		FreqStep: CalcPCMFreqStep(PCMSampleRateHz),
		LoopAddr: 0x0140,
		StartMSB: 0x01,
	}); err != nil {
		t.Fatalf("PlayPCMAsync: %v", err)
	}
	mixer.RenderPCM16(frame)
	maxL, maxR = peakStereoAbs(frame)
	if maxL == 0 || maxR == 0 {
		t.Fatalf("expected stereo audio from PlayPCMAsync, got L=%d R=%d", maxL, maxR)
	}
}
