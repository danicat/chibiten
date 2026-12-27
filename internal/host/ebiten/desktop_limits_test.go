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

package ebiten_test

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

func buildTestStereoWAV(sampleRate int, numFrames int, amp int16) []byte {
	dataBytes := uint32(numFrames * 4)
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 36+dataBytes)
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 2) // stereo
	binary.LittleEndian.PutUint32(buf[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(sampleRate*4))
	binary.LittleEndian.PutUint16(buf[32:34], 4)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], dataBytes)
	for i := 0; i < numFrames; i++ {
		s := int16(float64(amp) * math.Sin(2.0*math.Pi*440.0*float64(i)/float64(sampleRate)))
		off := 44 + i*4
		binary.LittleEndian.PutUint16(buf[off:off+2], uint16(s))
		binary.LittleEndian.PutUint16(buf[off+2:off+4], uint16(s))
	}
	return buf
}

func peakStereoAbs(pcm []int16) (int, int) {
	var maxL, maxR int
	for i := 0; i+1 < len(pcm); i += 2 {
		l := int(pcm[i])
		if l < 0 {
			l = -l
		}
		r := int(pcm[i+1])
		if r < 0 {
			r = -r
		}
		if l > maxL {
			maxL = l
		}
		if r > maxR {
			maxR = r
		}
	}
	return maxL, maxR
}

func TestRF5C164SignMagnitudeAndWaveRAMBounds(t *testing.T) {
	cases := []struct {
		in   byte
		want int8
	}{
		{0x00, 0},
		{0x80, 0},
		{0x81, 1},
		{0xFE, 126},
		{0x01, -1},
		{0x7F, -127},
		{0xFF, 0}, // loop sentinel
	}
	for _, tc := range cases {
		if got := ebitenhost.DecodeRF5C164Sample(tc.in); got != tc.want {
			t.Fatalf("DecodeRF5C164Sample(0x%02X) = %d, want %d", tc.in, got, tc.want)
		}
	}

	rf := ebitenhost.NewRF5C164Synth(44100)
	if err := rf.WriteWaveRAM(65535, []byte{0x81}); err != nil {
		t.Fatalf("WriteWaveRAM at final byte failed: %v", err)
	}
	if got := rf.ReadWaveRAM(65535); got != 0x81 {
		t.Fatalf("ReadWaveRAM(65535) = 0x%02X, want 0x81", got)
	}
	if err := rf.WriteWaveRAM(65535, []byte{0x81, 0x82}); err == nil {
		t.Fatalf("expected error writing past 64 KB Wave RAM")
	}

	if err := rf.WriteWaveRAMBank(15, 4095, []byte{0xC0}); err != nil {
		t.Fatalf("WriteWaveRAMBank(15, 4095) failed: %v", err)
	}
	if got := rf.ReadWaveRAM(65535); got != 0xC0 {
		t.Fatalf("ReadWaveRAM(65535) after bank write = 0x%02X, want 0xC0", got)
	}
	if err := rf.WriteWaveRAMBank(16, 0, []byte{0x81}); err == nil {
		t.Fatalf("expected error for bank 16 out of range")
	}
	if err := rf.WriteWaveRAMBank(0, 4096, []byte{0x81}); err == nil {
		t.Fatalf("expected error for offset 4096 exceeding 4 KB bank")
	}
}

func TestRF5C164LoopSentinelPanAndMixerCapture(t *testing.T) {
	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	rf := mixer.RF5C164()
	if rf == nil {
		t.Fatalf("expected AudioMixer to attach a default RF5C164Synth")
	}

	// Positive DC-ish loop at 0x0100 terminated by 0xFF hardware loop sentinel.
	if err := rf.WriteWaveRAM(0x0100, []byte{0xE0, 0xE0, 0xE0, 0xFF}); err != nil {
		t.Fatalf("WriteWaveRAM: %v", err)
	}
	rf.SetEnabled(true)
	// Left-only pan: low nibble = 0x0F (Left=15), high nibble = 0x00 (Right=0).
	rf.SetChannel(0, ebitenhost.RF5C164ChannelConfig{
		ENV: 0xFF,
		PAN: 0x0F,
		FD:  0x0800, // 1.0 byte per native 32,552 Hz tick
		LS:  0x0100,
		ST:  0x01,
	})
	rf.KeyOn(0)

	buf := make([]int16, mixer.SamplesPerFrame()*2)
	mixer.RenderPCM16(buf)
	maxL, maxR := peakStereoAbs(buf)
	if maxL == 0 {
		t.Fatalf("expected non-zero left channel from RF5C164 in AudioMixer.RenderPCM16")
	}
	if maxR != 0 {
		t.Fatalf("expected zero right channel with PAN=0x0F, got %d", maxR)
	}
	addr := rf.ChannelAddr(0)
	if addr < 0x0100 || addr > 0x0103 {
		t.Fatalf("RF5C164 loop cursor escaped [0x0100..0x0103]: got 0x%04X", addr)
	}

	// One-shot sample whose LS points directly to 0xFF should stop producing audio after sentinel.
	rf.Silence()
	if err := rf.WriteWaveRAM(0x0200, []byte{0x40, 0xFF}); err != nil {
		t.Fatalf("WriteWaveRAM one-shot: %v", err)
	}
	rf.SetChannel(1, ebitenhost.RF5C164ChannelConfig{
		ENV: 0xFF,
		PAN: 0xF0, // Right-only
		FD:  0x0800,
		LS:  0x0201, // points to 0xFF sentinel
		ST:  0x02,
	})
	rf.KeyOn(1)
	mixer.RenderPCM16(buf)
	// Render a second frame; by now the 1-byte sample has hit 0xFF and must be silent.
	mixer.RenderPCM16(buf)
	maxL2, maxR2 := peakStereoAbs(buf)
	if maxL2 != 0 || maxR2 != 0 {
		t.Fatalf("expected silence after 0xFF end sentinel, got L=%d R=%d", maxL2, maxR2)
	}
}

func TestCDDAMixingFadeAndSingleLaserPolicy(t *testing.T) {
	t.Setenv("CHIBITEN_UNRESTRICTED", "")
	ebitenhost.ResetUnrestrictedDesktop()
	t.Cleanup(ebitenhost.ResetUnrestrictedDesktop)
	audio.ResetTracks()
	t.Cleanup(audio.ResetTracks)

	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() { ebitenhost.SetActiveAudioMixer(nil) })

	wavData := buildTestStereoWAV(44100, 4410, 20000)
	audio.RegisterTrackWAV(2, wavData)

	if err := audio.PlayTrack(2, true); err != nil {
		t.Fatalf("PlayTrack(2, true): %v", err)
	}
	frameBuf := make([]int16, mixer.SamplesPerFrame()*2)
	mixer.RenderPCM16(frameBuf)
	fullL, fullR := peakStereoAbs(frameBuf)
	if fullL < 5000 || fullR < 5000 {
		t.Fatalf("expected audible CD-DA output in AudioMixer.RenderPCM16, got L=%d R=%d", fullL, fullR)
	}

	// Immediate fade to 50% volume (level 0x0200, rate 0).
	if err := audio.FadeTrack(0x0200, 0); err != nil {
		t.Fatalf("FadeTrack(0x0200, 0): %v", err)
	}
	if got := mixer.CDDA().Volume(); math.Abs(got-0.5) > 1e-6 {
		t.Fatalf("CDDA volume after immediate fade = %f, want 0.5", got)
	}
	mixer.RenderPCM16(frameBuf)
	halfL, _ := peakStereoAbs(frameBuf)
	if halfL >= fullL {
		t.Fatalf("expected attenuated CD-DA peak after fade: half=%d full=%d", halfL, fullL)
	}

	// Gradual fade toward silence (level 0x0000, rate 0x0100 per 1/75s sector).
	if err := audio.FadeTrack(0x0000, 0x0100); err != nil {
		t.Fatalf("FadeTrack gradual: %v", err)
	}
	for f := 0; f < 10; f++ {
		mixer.RenderPCM16(frameBuf)
	}
	if got := mixer.CDDA().Volume(); got != 0 {
		t.Fatalf("expected gradual fade to reach 0.0, got %f", got)
	}

	// Restart track and verify hardware fader persistence (volume stays 0.0 across PlayTrack)
	// and honest-by-default single-laser policy stops CD-DA on disc access.
	if err := audio.PlayTrack(2, true); err != nil {
		t.Fatalf("PlayTrack restart: %v", err)
	}
	if got := mixer.CDDA().Volume(); got != 0 {
		t.Fatalf("expected hardware fader volume to persist at 0.0 across PlayTrack, got %f", got)
	}
	audio.NotifyDiscAccess()
	if audio.GetTrackState() != audio.TrackStopped || mixer.CDDA().IsPlaying() {
		t.Fatalf("expected NotifyDiscAccess to stop CD-DA in default honest mode")
	}
	mixer.RenderPCM16(frameBuf)
	stopL, stopR := peakStereoAbs(frameBuf)
	if stopL != 0 || stopR != 0 {
		t.Fatalf("expected silent CD-DA after NotifyDiscAccess, got L=%d R=%d", stopL, stopR)
	}

	// Restore fader to full volume and verify opt-in unrestricted Steam/desktop bypass keeps CD-DA playing.
	if err := audio.FadeTrack(0x0400, 0); err != nil {
		t.Fatalf("FadeTrack restore full: %v", err)
	}
	ebitenhost.SetUnrestrictedDesktop(true)
	if err := audio.PlayTrack(2, true); err != nil {
		t.Fatalf("PlayTrack unrestricted: %v", err)
	}
	audio.NotifyDiscAccess()
	if !audio.IsTrackPlaying() || !mixer.CDDA().IsPlaying() {
		t.Fatalf("expected NotifyDiscAccess to preserve CD-DA when unrestricted")
	}
	mixer.RenderPCM16(frameBuf)
	unrL, unrR := peakStereoAbs(frameBuf)
	if unrL < 5000 || unrR < 5000 {
		t.Fatalf("expected audible CD-DA in unrestricted mode, got L=%d R=%d", unrL, unrR)
	}
}

type dmaBurstFrameGame struct {
	tileData  string
	queued    bool
	lastBytes uint32
	pending   uint32
	spills    uint32
}

func (g *dmaBurstFrameGame) Step(s *chibiten.Screen) error {
	if !g.queued {
		// Queue 10 x 32 tiles (10 * 1024 = 10,240 bytes > 7,200 byte NTSC VBlank cap).
		for i := uint16(0); i < 10; i++ {
			s.QueueTileDMA(1+i*32, g.tileData, i*32, 32)
		}
		g.queued = true
	}
	g.lastBytes = s.LastFrameDMABytes()
	g.pending = s.PendingDMABytes()
	g.spills = s.VBlankSpillCount()
	return nil
}

func (g *dmaBurstFrameGame) Layout(w, h int) (int, int) {
	return ebitenhost.ScreenWidth, ebitenhost.ScreenHeight
}

func TestDesktopVBlankDMACapAndUnrestrictedBypass(t *testing.T) {
	t.Setenv("CHIBITEN_UNRESTRICTED", "")
	chibiten.ResetUnrestrictedDesktop()
	t.Cleanup(chibiten.ResetUnrestrictedDesktop)

	tileData := strings.Repeat("\x11", 10*1024)

	// Default honest mode: 7.2 KB NTSC VBlank cap must spill excess DMA transfers to next frame.
	honestGame := &dmaBurstFrameGame{tileData: tileData}
	host := chibiten.NewHeadlessHostFrame(honestGame)
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("honest Step 1: %v", err)
	}
	// Step 2 observes the stats recorded after Step 1's flushScreen.
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("honest Step 2: %v", err)
	}
	if honestGame.lastBytes > chibiten.DefaultNTSCVBlankDMABytes {
		t.Fatalf("honest desktop flushed %d bytes in one VBlank, exceeds %d byte NTSC cap",
			honestGame.lastBytes, chibiten.DefaultNTSCVBlankDMABytes)
	}
	if honestGame.pending == 0 {
		t.Fatalf("expected excess DMA bytes to spill to next frame in honest mode")
	}
	if honestGame.spills == 0 {
		t.Fatalf("expected VBlankSpillCount > 0 when DMA exceeds 7.2 KB cap")
	}
	// Step 3 observes that the spilled remainder drained completely during Step 2.
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("honest Step 3: %v", err)
	}
	if honestGame.pending != 0 {
		t.Fatalf("expected spilled DMA queue to finish draining on next frame, still pending %d bytes", honestGame.pending)
	}

	// Unrestricted mode: full 10,240-byte burst completes in a single frame with zero spills.
	chibiten.SetUnrestrictedDesktop(true)
	unrGame := &dmaBurstFrameGame{tileData: tileData}
	unrHost := chibiten.NewHeadlessHostFrame(unrGame)
	if err := unrHost.Step(0, 0); err != nil {
		t.Fatalf("unrestricted Step 1: %v", err)
	}
	if err := unrHost.Step(0, 0); err != nil {
		t.Fatalf("unrestricted Step 2: %v", err)
	}
	if unrGame.lastBytes != 10240 {
		t.Fatalf("unrestricted desktop flushed %d bytes, want 10240", unrGame.lastBytes)
	}
	if unrGame.pending != 0 {
		t.Fatalf("unrestricted desktop left %d pending bytes, want 0", unrGame.pending)
	}
	if unrGame.spills != 0 {
		t.Fatalf("unrestricted desktop reported %d spills, want 0", unrGame.spills)
	}
}
