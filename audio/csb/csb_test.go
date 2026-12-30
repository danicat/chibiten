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

//go:build !chibiten_md && !chibiten_z80

package csb

import (
	"bytes"
	"encoding/binary"
	"math"
	"sync"
	"testing"

	"github.com/danicat/chibiten/hw/z80"
	"github.com/danicat/chibiten/internal/engine"
)

type spySink struct {
	ymWrites  [][3]uint8
	psgWrites []uint8
}

func (s *spySink) YMWrite(part, reg, val uint8) {
	s.ymWrites = append(s.ymWrites, [3]uint8{part, reg, val})
}

func (s *spySink) PSGWrite(val uint8) {
	s.psgWrites = append(s.psgWrites, val)
}

func (s *spySink) countYMReg(part, reg uint8) int {
	n := 0
	for _, w := range s.ymWrites {
		if w[0] == part && w[1] == reg {
			n++
		}
	}
	return n
}

func TestBankEncodeDecodeRoundTrip(t *testing.T) {
	pSpec, ok := LookupFMPreset("ym2612_slap_bass")
	if !ok {
		t.Fatal("missing built-in preset ym2612_slap_bass")
	}
	fmPatch := PackFMPatch(pSpec.Name, pSpec.Alg, pSpec.FB, 0xC0, 0, 0, pSpec.Ops, 0xFF)
	rawPCM := []byte{0x80, 0x90, 0xB0, 0xE0, 0xC0, 0x80, 0x40, 0x20}
	dpcm := EncodeDPCM4(rawPCM)

	orig := &Bank{
		FMPatches: []FMPatch{fmPatch},
		PSGPatches: []PSGPatch{
			{Name: "arp", VolMacro: 0, PitchMacro: 0xFF, ArpMacro: 1, NoiseMode: 0, Flags: 0},
		},
		Macros: []Macro{
			{Name: "vol", Target: MacroPSGVol, Rate: 1, LoopPoint: 0xFF, Steps: []int8{15, 12, 8, 4, 0}},
			{Name: "arp", Target: MacroArp, Rate: 2, LoopPoint: 0, Steps: []int8{0, 7, 12}},
		},
		Samples: []Sample{
			{Name: "kick", SampleRate: 11025, Codec: CodecDPCM4, Data: dpcm},
		},
		Songs: []Song{
			{
				Name:         "test_song",
				ClockMode:    Clock60Hz,
				BPM:          138,
				TicksPerBeat: 12,
				BeatsPerBar:  4,
				LFO:          0x09,
				Tracks: [ChannelCount][]byte{
					0: {OpSetPatch, 0, OpSetVol, 120, OpDurMin + 5, 36, 43, OpEnd},
					6: {OpSetPatch, 0, OpDurMin + 5, 48, 55, OpEnd},
				},
			},
		},
		SFX: []SFX{
			{
				Name:     "slash",
				Priority: 8,
				Lanes: []SFXLane{
					{Class: LaneClassFM, Data: []byte{OpSetPatch, 0, OpDurMin + 3, 60, OpEnd}},
					{Class: LaneClassPCM, Data: []byte{OpPlayPCM, 0, 140, OpEnd}},
				},
			},
		},
	}

	raw, err := orig.Encode()
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	dec, err := Decode(raw)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if len(dec.FMPatches) != 1 || dec.FMPatches[0].Regs != orig.FMPatches[0].Regs || dec.FMPatches[0].CarrierMask != orig.FMPatches[0].CarrierMask {
		t.Fatalf("FM patch mismatch after round-trip")
	}
	if len(dec.PSGPatches) != 1 || dec.PSGPatches[0].VolMacro != 0 || dec.PSGPatches[0].ArpMacro != 1 {
		t.Fatalf("PSG patch mismatch after round-trip")
	}
	if len(dec.Macros) != 2 || len(dec.Macros[0].Steps) != 5 || dec.Macros[1].LoopPoint != 0 {
		t.Fatalf("macro mismatch after round-trip")
	}
	if len(dec.Samples) != 1 || !bytes.Equal(dec.Samples[0].Data, dpcm) || dec.Samples[0].SampleRate != 11025 {
		t.Fatalf("sample mismatch after round-trip")
	}
	if len(dec.Songs) != 1 || !bytes.Equal(dec.Songs[0].Tracks[0], orig.Songs[0].Tracks[0]) {
		t.Fatalf("song track 0 mismatch after round-trip")
	}
	if len(dec.SFX) != 1 || len(dec.SFX[0].Lanes) != 2 || dec.SFX[0].Priority != 8 {
		t.Fatalf("sfx mismatch after round-trip")
	}
}

func TestPlayerOpcodesSubroutinesCh3SFXAndHotSwap(t *testing.T) {
	bassSpec, _ := LookupFMPreset("ym2612_slap_bass")
	organSpec, _ := LookupFMPreset("ym2612_organ")
	metalSpec, _ := LookupFMPreset("ym2612_metal")

	// Pattern subroutine at end of track 0: play C3 then G3 then OpRet.
	// Header: OpSetPatch 0 (2), OpCall rel=+4 trans=+2 volOff=-8 (5), OpEnd (1) -> offset 8
	var tr0 []byte
	tr0 = append(tr0, OpSetPatch, 0, OpSetVol, 110, OpDurMin+1) // 5 bytes
	// Call subroutine right after OpEnd (rel = +1)
	tr0 = append(tr0, OpCall)
	relBytes := make([]byte, 2)
	binary.LittleEndian.PutUint16(relBytes, 1)
	tr0 = append(tr0, relBytes...)
	volOff := int8(-8)
	tr0 = append(tr0, 2, byte(volOff)) // transpose +2, volOff -8
	tr0 = append(tr0, OpEnd)
	// Subroutine body:
	tr0 = append(tr0, 36, 43, OpRet)

	// Track 2 (FM3): Ch3 Special Mode chord
	tr2 := []byte{OpSetPatch, 1, OpDurMin + 3, OpCh3Chord, 48, 52, 55, 60, OpEnd}

	// Track 5 (FM6): PCM drum hit
	pcmData := EncodeDPCM4([]byte{0x80, 0xA0, 0xD0, 0xF0, 0xA0, 0x60, 0x30, 0x80})
	tr5 := []byte{OpDurMin + 3, OpPlayPCM, 0, 0, OpEnd}

	// Track 6 (PSG1): arpeggio + volume envelope macro
	tr6 := []byte{OpSetPatch, 0, OpDurMin + 5, 48, OpEnd}

	bank := &Bank{
		FMPatches: []FMPatch{
			PackFMPatch("bass", bassSpec.Alg, bassSpec.FB, 0xC0, 0, 0, bassSpec.Ops, 0xFF),
			PackFMPatch("organ", organSpec.Alg, organSpec.FB, 0xC0, 0, 0, organSpec.Ops, 0xFF),
			PackFMPatch("metal", metalSpec.Alg, metalSpec.FB, 0xC0, 0, 0, metalSpec.Ops, 0xFF),
		},
		PSGPatches: []PSGPatch{
			{Name: "arp", VolMacro: 0, PitchMacro: 0xFF, ArpMacro: 1},
		},
		Macros: []Macro{
			{Target: MacroPSGVol, Rate: 1, LoopPoint: 0xFF, Steps: []int8{15, 12, 9, 6, 3, 0}},
			{Target: MacroArp, Rate: 1, LoopPoint: 0, Steps: []int8{0, 7, 12}},
		},
		Samples: []Sample{
			{Name: "kick", SampleRate: 11025, Codec: CodecDPCM4, Data: pcmData},
		},
		Songs: []Song{
			{
				Name:         "demo",
				ClockMode:    Clock60Hz,
				BPM:          120,
				TicksPerBeat: 4,
				BeatsPerBar:  4,
				Tracks: [ChannelCount][]byte{
					0: tr0,
					2: tr2,
					5: tr5,
					6: tr6,
				},
				Sections: []SongSection{{Name: "main", StartBar: 0, BarCount: 1}},
			},
		},
		SFX: []SFX{
			{
				Name:     "clash",
				Priority: 9,
				Lanes: []SFXLane{
					{Class: LaneClassFM, Data: []byte{OpSetPatch, 2, OpDurMin + 1, 60, OpEnd}},
				},
			},
		},
	}

	sink := &spySink{}
	pl := NewPlayer(sink, 44100)
	raw, err := bank.Encode()
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	pl.LoadBank(bank, len(raw))
	pl.PlaySong(0)

	// Step several samples so both ticks and DAC samples run.
	for i := 0; i < 4000; i++ {
		pl.StepSample()
	}

	if sink.countYMReg(0, 0x28) == 0 {
		t.Fatal("expected YM2612 key-on writes")
	}
	if sink.countYMReg(0, 0x27) == 0 {
		t.Fatal("expected Ch3 Special Mode 0x27 write")
	}
	if sink.countYMReg(0, 0x2A) == 0 {
		t.Fatal("expected DAC 0x2A PCM sample writes")
	}
	if len(sink.psgWrites) == 0 {
		t.Fatal("expected SN76489 PSG writes")
	}

	// Trigger SFX and confirm dynamic channel steal + restoration.
	if !pl.PlaySFX(0) {
		t.Fatal("expected PlaySFX(0) to allocate a channel")
	}
	for i := 0; i < 10; i++ {
		pl.StepTick()
	}
	if st := pl.Status(); st.SFXPlaying != 0 {
		t.Fatalf("expected short SFX to finish and release slot, still playing=%d", st.SFXPlaying)
	}

	// Verify immediate patch hot-swap does not panic or stop playback.
	bank2 := *bank
	bank2.FMPatches = append([]FMPatch(nil), bank.FMPatches...)
	bank2.FMPatches[0].FBAlg = (3 << 3) | 2
	pl.PlaySong(0)
	pl.StepTick()
	before := len(sink.ymWrites)
	pl.HotSwapPatches(&bank2, len(raw))
	if len(sink.ymWrites) <= before {
		t.Fatal("expected HotSwapPatches to reload active FM patch registers immediately")
	}
}

func TestDPCM4RoundTripSignal(t *testing.T) {
	src := make([]byte, 64)
	for i := range src {
		v := 128.0 + 90.0*math.Sin(2.0*math.Pi*float64(i)/16.0)
		src[i] = uint8(v)
	}
	enc := EncodeDPCM4(src)
	if len(enc) != 32 {
		t.Fatalf("expected 2:1 compression (32 bytes), got %d", len(enc))
	}
	dec := DecodeDPCM4(enc, len(src))
	var maxDiff int
	for i := range src {
		d := int(src[i]) - int(dec[i])
		if d < 0 {
			d = -d
		}
		if d > maxDiff {
			maxDiff = d
		}
	}
	if maxDiff > 40 {
		t.Fatalf("DPCM4 reconstruction drift too large: maxDiff=%d", maxDiff)
	}
}

func TestBPMToTimerBFullRangeAccuracy(t *testing.T) {
	const ymTimerBaseHz = (53693175.0 / 7.0) / (144.0 * 16.0)
	for bpm := MinBPM; bpm <= MaxBPM; bpm++ {
		tb, div := BPMToTimerB(bpm, 24)
		if div < 1 {
			t.Fatalf("bpm=%d returned invalid tickDiv=%d", bpm, div)
		}
		if bpm <= 32 && div < 2 {
			t.Fatalf("bpm=%d below bare Timer B floor must enable tickDiv>=2, got %d", bpm, div)
		}
		actualHz := ymTimerBaseHz / (float64(256-int(tb)) * float64(div))
		wantHz := float64(bpm) * 24.0 / 60.0
		errPct := math.Abs(actualHz-wantHz) / wantHz * 100.0
		if errPct > 2.5 {
			t.Fatalf("bpm=%d -> TimerB=%d div=%d actual=%.2fHz want=%.2fHz (err=%.2f%%)", bpm, tb, div, actualHz, wantHz, errPct)
		}
	}
}

func TestPlayerExtendedOpcodesAndOPN8MHzTuning(t *testing.T) {
	brassSpec, _ := LookupFMPreset("ym2612_brass")
	fmPatch := PackFMPatch("lead", brassSpec.Alg, brassSpec.FB, 0xC0, 0, 0, brassSpec.Ops, 0xFF)
	// Set SSG-EG on op1 to ensure OpSetPatch writes 0x90..0x9C.
	fmPatch.Regs[24] = 0x0B

	// Track 0 (FM1): OPN 8 MHz note 48 + OpGateTicks + OpPitchBend + OpVibratoEx + OpTieExt
	tr0 := []byte{
		OpSetPatch, 0,
		OpSetVol, 120,
		OpGateTicks, 3,
		OpVibratoEx, 0, 1, 0xFF, 0xFE, // monotonic pitch drop (-2/tick)
		OpDurMin + 5, 48,
		OpPitchBend, 0x40, 0x00, // +1 semitone (+64)
		OpTieExt, 4,
		OpEnd,
	}
	// FM Ch3 sweep SFX (dur=3, 4 freqs, 4 deltas)
	fmSFX := []byte{
		OpSetPatch, 0,
		OpSetPan, 0xC0,
		OpCh3SweepSFX, 3,
		0x80, 0x22, 0x90, 0x22, 0xA0, 0x22, 0xB0, 0x22,
		0x02, 0xFE, 0x04, 0xFC,
		OpEnd,
	}
	// PSG Ch2+Noise 2-segment sweep SFX
	psgSFX := []byte{
		OpPSGSweepSFX, 2, 0x07, 0x40, 0x01, 0x02, 0x00, 0x10, 0x20, 0x10, 0x10,
		OpPSGSweepSFX, 2, 0x05, 0x80, 0x00, 0xFE, 0xFF, 0x30, 0x40, 0x10, 0x10,
		OpEnd,
	}

	bank := &Bank{
		Flags:     FlagOPN8MHz,
		FMPatches: []FMPatch{fmPatch},
		Songs: []Song{{
			Name:         "v3_opcodes",
			ClockMode:    ClockTimerB,
			TimerB:       200,
			TickDiv:      1,
			BPM:          120,
			TicksPerBeat: 12,
			Tracks:       [ChannelCount][]byte{0: tr0},
		}},
		SFX: []SFX{
			{Name: "fm_sweep", Priority: 8, Lanes: []SFXLane{{Class: LaneClassFMCh3, Data: fmSFX}}},
			{Name: "psg_sweep", Priority: 8, Lanes: []SFXLane{{Class: LaneClassPSGNoise, Data: psgSFX}}},
		},
	}

	raw, err := bank.Encode()
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	dec, err := Decode(raw)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if (dec.Flags & FlagOPN8MHz) == 0 {
		t.Fatal("FlagOPN8MHz lost across Encode/Decode")
	}

	sink := &spySink{}
	pl := NewPlayer(sink, 44100)
	pl.LoadBank(dec, len(raw))
	pl.PlaySong(0)
	if !pl.PlaySFX(0) || !pl.PlaySFX(1) {
		t.Fatal("expected FMCh3 and PSGNoise SFX to start")
	}
	for i := 0; i < 20; i++ {
		pl.StepTick()
	}

	// Verify SSG-EG reg 0x90 was written, Ch3 Special Mode engaged and later cleared, and PSG noise wrote 0xE7/0xE5.
	if sink.countYMReg(0, 0x90) == 0 {
		t.Fatal("expected OpSetPatch to write SSG-EG reg 0x90")
	}
	sawCh3On, sawCh3Off := false, false
	for _, w := range sink.ymWrites {
		if w[0] == 0 && w[1] == 0x27 {
			if (w[2] & 0x40) != 0 {
				sawCh3On = true
			} else if sawCh3On {
				sawCh3Off = true
			}
		}
	}
	if !sawCh3On || !sawCh3Off {
		t.Fatalf("expected Ch3 Special Mode on then off (on=%v off=%v)", sawCh3On, sawCh3Off)
	}
	sawE7, sawE5 := false, false
	for _, b := range sink.psgWrites {
		if b == 0xE7 {
			sawE7 = true
		}
		if b == 0xE5 {
			sawE5 = true
		}
	}
	if !sawE7 || !sawE5 {
		t.Fatalf("expected chained OpPSGSweepSFX noise bytes 0xE7 and 0xE5 (e7=%v e5=%v)", sawE7, sawE5)
	}
}

func TestDesktopZ80HostDriverRingQueueSFXAndRestart(t *testing.T) {
	brassSpec, _ := LookupFMPreset("ym2612_brass")
	fmPatch := PackFMPatch("lead", brassSpec.Alg, brassSpec.FB, 0xC0, 0, 0, brassSpec.Ops, 0xFF)
	bank := &Bank{
		Flags:     FlagOPN8MHz,
		FMPatches: []FMPatch{fmPatch},
		Songs: []Song{{
			Name:         "bgm0",
			ClockMode:    ClockTimerB,
			TimerB:       200,
			TickDiv:      1,
			BPM:          120,
			TicksPerBeat: 12,
			Tracks: [ChannelCount][]byte{
				0: {OpSetPatch, 0, OpSetVol, 110, OpDurMin + 3, 48, 52, 55, OpLoop, 0xFC, 0xFF},
				2: {OpSetPatch, 0, OpSetVol, 110, OpDurMin + 3, 60, 64, OpLoop, 0xFD, 0xFF},
			},
		}},
		SFX: []SFX{
			{Name: "ch3", Priority: 8, Lanes: []SFXLane{{Class: LaneClassFMCh3, Data: []byte{
				OpSetPatch, 0, OpSetPan, 0xC0,
				OpCh3SweepSFX, 4,
				0x80, 0x22, 0x90, 0x22, 0xA0, 0x22, 0xB0, 0x22,
				0x02, 0xFE, 0x02, 0xFE,
				OpEnd,
			}}}},
			{Name: "psg", Priority: 8, Lanes: []SFXLane{{Class: LaneClassPSGNoise, Data: []byte{
				OpPSGSweepSFX, 4, 0x07, 0x40, 0x01, 0x02, 0x00, 0x10, 0x20, 0x10, 0x10,
				OpEnd,
			}}}},
		},
	}
	raw, err := bank.Encode()
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	bankStr := string(raw)

	var mu sync.Mutex
	var ymLog [][3]uint8
	var psgLog []uint8
	z80.SetDesktopWriteObserver(
		func(part, reg, val uint8) {
			mu.Lock()
			ymLog = append(ymLog, [3]uint8{part, reg, val})
			mu.Unlock()
		},
		func(val uint8) {
			mu.Lock()
			psgLog = append(psgLog, val)
			mu.Unlock()
		},
	)
	defer z80.SetDesktopWriteObserver(nil, nil)

	Start(bankStr)
	defer Stop()

	// Fire a 6-command lock-free burst and confirm zero drops.
	PlayBGM(0)
	SetBGMVolume(16)
	PauseBGM()
	ResumeBGM()
	PlaySFX(0)
	PlaySFX(1)

	if !PlayingBGM() {
		t.Fatal("expected PlayingBGM() == true after ring-queue burst")
	}

	// Step several frames so both Timer A (SFX) and Timer B (BGM) advance.
	for f := 0; f < 8; f++ {
		engine.SyncYM2612Desktop(nil, nil)
	}

	// StopBGM must clear PlayingBGM() while active SFX continue.
	PlaySFX(0)
	PlaySFX(1)
	StopBGM()
	if PlayingBGM() {
		t.Fatal("expected PlayingBGM() == false after StopBGM()")
	}
	mu.Lock()
	preYM := len(ymLog)
	prePSG := len(psgLog)
	mu.Unlock()
	for f := 0; f < 8; f++ {
		engine.SyncYM2612Desktop(nil, nil)
	}
	mu.Lock()
	postYM := len(ymLog)
	postPSG := len(psgLog)
	mu.Unlock()
	if postYM <= preYM || postPSG <= prePSG {
		t.Fatalf("expected active FM+PSG SFX to continue after StopBGM (ym=%d->%d psg=%d->%d)",
			preYM, postYM, prePSG, postPSG)
	}

	// Verify Stop -> Start cleanly re-syncs mbTail and restarts BGM.
	Stop()
	Start(bankStr)
	PlayBGM(0)
	FadeBGM(1)
	if !PlayingBGM() {
		t.Fatal("expected PlayingBGM() == true after Stop/Start restart")
	}
	for f := 0; f < 160; f++ {
		engine.SyncYM2612Desktop(nil, nil)
		if !PlayingBGM() {
			break
		}
	}
	if PlayingBGM() {
		t.Fatal("expected FadeBGM(1) to fade out and stop BGM")
	}
}

func TestDesktopZ80SwapBankSwitchesSoundtracksCleanly(t *testing.T) {
	brassSpec, _ := LookupFMPreset("ym2612_brass")
	bassSpec, _ := LookupFMPreset("ym2612_slap_bass")
	patchA := PackFMPatch("lead", brassSpec.Alg, brassSpec.FB, 0xC0, 0, 0, brassSpec.Ops, 0xFF)
	patchB := PackFMPatch("bass", bassSpec.Alg, bassSpec.FB, 0xC0, 0, 0, bassSpec.Ops, 0xFF)

	// Bank A: 1 song (song 0) on FM1 only.
	bankA := &Bank{
		Flags:     FlagOPN8MHz,
		FMPatches: []FMPatch{patchA},
		Songs: []Song{{
			Name:         "act1",
			ClockMode:    ClockTimerB,
			TimerB:       200,
			TickDiv:      1,
			BPM:          120,
			TicksPerBeat: 12,
			Tracks: [ChannelCount][]byte{
				0: {OpSetPatch, 0, OpSetVol, 110, OpDurMin + 3, 48, 52, OpLoop, 0xFD, 0xFF},
			},
		}},
	}
	// Bank B: 2 songs (song 0 and song 1) so PlayBGM(1) ONLY succeeds if SwapBank bound Bank B!
	bankB := &Bank{
		Flags:     FlagOPN8MHz,
		FMPatches: []FMPatch{patchB},
		Songs: []Song{
			{
				Name:         "act2_a",
				ClockMode:    ClockTimerB,
				TimerB:       200,
				TickDiv:      1,
				BPM:          126,
				TicksPerBeat: 12,
				Tracks: [ChannelCount][]byte{
					0: {OpSetPatch, 0, OpSetVol, 110, OpDurMin + 3, 53, 57, OpLoop, 0xFD, 0xFF},
				},
			},
			{
				Name:         "act2_b",
				ClockMode:    ClockTimerB,
				TimerB:       195,
				TickDiv:      1,
				BPM:          146,
				TicksPerBeat: 12,
				Tracks: [ChannelCount][]byte{
					1: {OpSetPatch, 0, OpSetVol, 115, OpDurMin + 2, 60, 63, OpLoop, 0xFD, 0xFF},
				},
			},
		},
		SFX: []SFX{{
			Name:     "ping",
			Priority: 8,
			Lanes: []SFXLane{{
				Class: LaneClassPSGNoise,
				Data:  []byte{OpPSGSweepSFX, 3, 0x07, 0x40, 0x01, 0x02, 0x00, 0x10, 0x20, 0x10, 0x10, OpEnd},
			}},
		}},
	}

	rawA, err := bankA.Encode()
	if err != nil {
		t.Fatalf("encode bankA: %v", err)
	}
	rawB, err := bankB.Encode()
	if err != nil {
		t.Fatalf("encode bankB: %v", err)
	}

	var mu sync.Mutex
	var ymWrites int
	var psgWrites int
	z80.SetDesktopWriteObserver(
		func(_, _, _ uint8) {
			mu.Lock()
			ymWrites++
			mu.Unlock()
		},
		func(_ uint8) {
			mu.Lock()
			psgWrites++
			mu.Unlock()
		},
	)
	defer z80.SetDesktopWriteObserver(nil, nil)

	Start(string(rawA))
	defer Stop()

	PlayBGM(0)
	if !PlayingBGM() {
		t.Fatal("expected Bank A song 0 playing")
	}
	for f := 0; f < 4; f++ {
		engine.SyncYM2612Desktop(nil, nil)
	}

	// SwapBank stops Bank A, binds Bank B, and re-inits cleanly.
	SwapBank(string(rawB))
	if PlayingBGM() {
		t.Fatal("expected PlayingBGM() == false immediately after SwapBank")
	}

	// Bank B has song 1 (Bank A only had 1 song), proving the new bank is active.
	PlayBGM(1)
	if !PlayingBGM() {
		t.Fatal("expected Bank B song 1 to start after SwapBank")
	}
	PlaySFX(0)

	mu.Lock()
	preYM, prePSG := ymWrites, psgWrites
	mu.Unlock()
	for f := 0; f < 6; f++ {
		engine.SyncYM2612Desktop(nil, nil)
	}
	mu.Lock()
	postYM, postPSG := ymWrites, psgWrites
	mu.Unlock()
	if postYM <= preYM || postPSG <= prePSG {
		t.Fatalf("expected YM+PSG activity from Bank B after SwapBank (ym=%d->%d psg=%d->%d)",
			preYM, postYM, prePSG, postPSG)
	}
}

func TestDesktopZ80SwapBankValidationStopsSFXAndBadMagicInit(t *testing.T) {
	brassSpec, _ := LookupFMPreset("ym2612_brass")
	patchA := PackFMPatch("lead", brassSpec.Alg, brassSpec.FB, 0xC0, 0, 0, brassSpec.Ops, 0xFF)

	bankA := &Bank{
		Flags:     FlagOPN8MHz,
		FMPatches: []FMPatch{patchA},
		Songs: []Song{{
			Name:         "act1",
			ClockMode:    ClockTimerB,
			TimerB:       200,
			TickDiv:      1,
			BPM:          120,
			TicksPerBeat: 12,
			Tracks: [ChannelCount][]byte{
				0: {OpSetPatch, 0, OpSetVol, 110, OpDurMin + 3, 48, 52, OpLoop, 0xFD, 0xFF},
			},
		}},
		SFX: []SFX{
			{Name: "fm_long", Priority: 8, Lanes: []SFXLane{{Class: LaneClassFMCh3, Data: []byte{
				OpSetPatch, 0, OpSetPan, 0xC0,
				OpCh3SweepSFX, 40,
				0x80, 0x22, 0x90, 0x22, 0xA0, 0x22, 0xB0, 0x22,
				0x01, 0xFF, 0x01, 0xFF,
				OpEnd,
			}}}},
			{Name: "psg_long", Priority: 8, Lanes: []SFXLane{{Class: LaneClassPSGNoise, Data: []byte{
				OpPSGSweepSFX, 40, 0x07, 0x40, 0x01, 0x02, 0x00, 0x10, 0x20, 0x10, 0x10,
				OpEnd,
			}}}},
		},
	}
	bankB := &Bank{
		Flags:     FlagOPN8MHz,
		FMPatches: []FMPatch{patchA},
		Songs: []Song{{
			Name:         "act2",
			ClockMode:    ClockTimerB,
			TimerB:       200,
			TickDiv:      1,
			BPM:          120,
			TicksPerBeat: 12,
			Tracks: [ChannelCount][]byte{
				0: {OpSetPatch, 0, OpSetVol, 110, OpDurMin + 3, 55, 59, OpLoop, 0xFD, 0xFF},
			},
		}},
	}

	rawA, err := bankA.Encode()
	if err != nil {
		t.Fatalf("encode bankA: %v", err)
	}
	rawB, err := bankB.Encode()
	if err != nil {
		t.Fatalf("encode bankB: %v", err)
	}

	var mu sync.Mutex
	var ymWrites, psgWrites int
	z80.SetDesktopWriteObserver(
		func(_, _, _ uint8) {
			mu.Lock()
			ymWrites++
			mu.Unlock()
		},
		func(_ uint8) {
			mu.Lock()
			psgWrites++
			mu.Unlock()
		},
	)
	defer z80.SetDesktopWriteObserver(nil, nil)

	Start(string(rawA))
	defer Stop()

	PlayBGM(0)
	if !PlayingBGM() {
		t.Fatal("expected Bank A BGM playing")
	}

	// SwapBank must reject short or bad-magic banks before touching Z80 state.
	for _, bad := range []string{"CSB1", "BAD1" + string(make([]byte, HeaderSize))} {
		panicked := false
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
				}
			}()
			SwapBank(bad)
		}()
		if !panicked {
			t.Fatalf("expected SwapBank(%q) to panic", bad[:4])
		}
		if !PlayingBGM() {
			t.Fatalf("SwapBank(%q) must not disturb running BGM on validation failure", bad[:4])
		}
	}

	// Start long-running FM + PSG SFX, then SwapBank to Bank B and verify SFX are stopped before re-init.
	PlaySFX(0)
	PlaySFX(1)
	engine.SyncYM2612Desktop(nil, nil)
	SwapBank(string(rawB))
	if PlayingBGM() {
		t.Fatal("expected PlayingBGM() == false after SwapBank")
	}
	if slotHW[sfxFMSlot] != 0 || slotHW[sfxPSGSlot] != 0 {
		t.Fatalf("expected SwapBank to clear active SFX slots, got fm=0x%02X psg=0x%02X",
			slotHW[sfxFMSlot], slotHW[sfxPSGSlot])
	}

	// Start BGM + SFX on Bank A, then trigger CmdInit on bad magic directly to test initDriver cleanup.
	SwapBank(string(rawA))
	PlayBGM(0)
	PlaySFX(0)
	PlaySFX(1)
	engine.SyncYM2612Desktop(nil, nil)

	z80.BindData("NOPE" + string(make([]byte, HeaderSize)))
	sendCmd(CmdInit, 0, 0, 0)
	waitMailboxDrained()

	if PlayingBGM() {
		t.Fatal("expected initDriver on bad magic to clear PlayingBGM()")
	}
	if (z80.GetByte(MBStatus) & StatusReady) != 0 {
		t.Fatal("expected initDriver on bad magic to clear StatusReady")
	}
	if slotHW[sfxFMSlot] != 0 || slotHW[sfxPSGSlot] != 0 {
		t.Fatalf("expected initDriver on bad magic to clear SFX slots, got fm=0x%02X psg=0x%02X",
			slotHW[sfxFMSlot], slotHW[sfxPSGSlot])
	}

	// Ensure no stale SFX or BGM writes occur after bad-magic initDriver.
	mu.Lock()
	preYM, prePSG := ymWrites, psgWrites
	mu.Unlock()
	for f := 0; f < 4; f++ {
		engine.SyncYM2612Desktop(nil, nil)
	}
	mu.Lock()
	postYM, postPSG := ymWrites, psgWrites
	mu.Unlock()
	if postYM != preYM || postPSG != prePSG {
		t.Fatalf("expected zero YM/PSG writes after bad-magic initDriver, got ym=%d->%d psg=%d->%d",
			preYM, postYM, prePSG, postPSG)
	}
}

func TestEncodeSweepRegFMAndPSG(t *testing.T) {
	// FM downward 2-octave sweep C5 -> C3 shares one block so step is negative without wrap.
	fmStart, fmStep := EncodeSweepReg(false, NoteToFreqHz(60), NoteToFreqHz(36), 16)
	if fmStep >= 0 {
		t.Fatalf("expected negative FM downward sweep step, got start=0x%04X step=%d", fmStart, fmStep)
	}
	fmEnd := uint16(int(fmStart) + int(fmStep)*15)
	if (fmStart >> 11) != (fmEnd >> 11) {
		t.Fatalf("FM sweep crossed block boundary: start=0x%04X end=0x%04X", fmStart, fmEnd)
	}
	if (fmEnd & 0x7FF) == 0 {
		t.Fatalf("FM sweep underflowed F-number: end=0x%04X", fmEnd)
	}

	// PSG upward sweep 180Hz -> 640Hz decreases 10-bit period smoothly.
	psgStart, psgStep := EncodeSweepReg(true, 180, 640, 12)
	if psgStep >= 0 {
		t.Fatalf("expected negative PSG period delta for upward pitch sweep, got start=%d step=%d", psgStart, psgStep)
	}
	psgEnd := int(psgStart) + int(psgStep)*11
	if psgEnd < 1 || psgEnd > 1023 {
		t.Fatalf("PSG sweep end out of 10-bit range: %d", psgEnd)
	}
}

func TestZ80DriverApplyMacroIgnoresNoneAndArpInSlot0(t *testing.T) {
	// Regression P0-A4: applyMacro() in driver_z80.go must never fall through for
	// MacroNone (0) or MacroArp (2) and corrupt YM2612 Op1/Op3 TL registers (0x40/0x44).
	brassSpec, _ := LookupFMPreset("ym2612_brass")
	fmPatch := PackFMPatch("lead", brassSpec.Alg, brassSpec.FB, 0xC0, 0, 0, brassSpec.Ops, 0xFF)
	const sentinelTL = 0x55
	bank := &Bank{
		Flags:     FlagOPN8MHz,
		FMPatches: []FMPatch{fmPatch},
		Macros: []Macro{
			{Name: "none", Target: MacroNone, Rate: 1, LoopPoint: 0, Steps: []int8{sentinelTL}},
			{Name: "arp", Target: MacroArp, Rate: 1, LoopPoint: 0, Steps: []int8{sentinelTL}},
		},
		Songs: []Song{{
			Name:         "macro_guard",
			ClockMode:    ClockTimerB,
			TimerB:       200,
			TickDiv:      1,
			BPM:          120,
			TicksPerBeat: 12,
			Tracks: [ChannelCount][]byte{
				// Deliberately assign MacroNone (id 0) on ch0 and MacroArp (id 1) on ch1 via OpMacro (slot 0).
				0: {OpSetPatch, 0, OpMacro, 0, OpDurMin + 6, 48, OpEnd},
				1: {OpSetPatch, 0, OpMacro, 1, OpDurMin + 6, 48, OpEnd},
			},
		}},
	}
	raw, err := bank.Encode()
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	var mu sync.Mutex
	var badWrites [][3]uint8
	z80.SetDesktopWriteObserver(
		func(part, reg, val uint8) {
			if part == 0 && (reg == 0x40 || reg == 0x41 || reg == 0x44 || reg == 0x45) && val == sentinelTL {
				mu.Lock()
				badWrites = append(badWrites, [3]uint8{part, reg, val})
				mu.Unlock()
			}
		},
		nil,
	)
	defer z80.SetDesktopWriteObserver(nil, nil)

	Start(string(raw))
	defer Stop()
	PlayBGM(0)
	for i := 0; i < 8; i++ {
		engine.SyncYM2612Desktop(nil, nil)
	}

	mu.Lock()
	got := append([][3]uint8(nil), badWrites...)
	mu.Unlock()
	if len(got) != 0 {
		t.Fatalf("Z80 applyMacro corrupted YM2612 TL registers for MacroNone/MacroArp: %v", got)
	}
}

func TestDecodeRejectsOutOfBoundsDirectoryOffsets(t *testing.T) {
	mkMalformed := func(sfxCount, sampleCount uint8, sfxDirOff, sampleDirOff uint16) []byte {
		buf := make([]byte, 66)
		copy(buf[0:4], "CSB1")
		buf[5] = 1 // SongCount
		buf[6] = sfxCount
		buf[10] = sampleCount
		binary.LittleEndian.PutUint16(buf[12:14], 32)           // FMPatchOff
		binary.LittleEndian.PutUint16(buf[14:16], 32)           // PSGPatchOff
		binary.LittleEndian.PutUint16(buf[16:18], 32)           // MacroTblOff
		binary.LittleEndian.PutUint16(buf[18:20], 32)           // SongDirOff
		binary.LittleEndian.PutUint16(buf[20:22], sfxDirOff)    // SfxDirOff
		binary.LittleEndian.PutUint16(buf[22:24], sampleDirOff) // SampleDirOff
		binary.LittleEndian.PutUint32(buf[32:36], 36)           // SongDir[0] = 36
		return buf
	}

	t.Run("sfx_dir_oob", func(t *testing.T) {
		if _, err := Decode(mkMalformed(1, 0, 0xFFFF, 0)); err == nil {
			t.Fatal("expected error for out-of-bounds SfxDirOff, got nil")
		}
	})
	t.Run("sample_dir_oob", func(t *testing.T) {
		if _, err := Decode(mkMalformed(0, 1, 32, 0xFFFF)); err == nil {
			t.Fatal("expected error for out-of-bounds SampleDirOff, got nil")
		}
	})
}
