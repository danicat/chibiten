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
	"encoding/binary"
	"math"
)

// ChipSink receives raw YM2612 and SN76489 hardware register writes from Player.
type ChipSink interface {
	YMWrite(part, reg, val uint8)
	PSGWrite(val uint8)
}

// PlayerStatus is a lock-free snapshot of live playback state for CLI/UI telemetry.
type PlayerStatus struct {
	SongName     string
	SectionName  string
	LoopSection  string
	Playing      bool
	Paused       bool
	BPM          int
	BaseBPM      int
	Bar          int
	Beat         int
	BeatsPerBar  int
	TotalBars    int
	ActiveFM     int
	ActivePSG    int
	DACActive    bool
	DACRateHz    int
	MutedMask    uint16
	SoloMask     uint16
	UsedMask     uint16
	ActiveMask   uint16
	BankBytes    int
	PendingSwap  bool
	SFXPlaying   int
	TicksElapsed uint64
}

type callFrame struct {
	retPC     int
	transpose int8
	volOff    int8
}

type trackState struct {
	active       bool
	data         []byte
	pc           int
	stack        [MaxCallDepth]callFrame
	sp           int
	waitTicks    int
	gateTicks    int
	stickyDur    uint8
	gatePct      uint8
	gateFixed    uint8
	tied         bool
	keyedOn      bool
	patchID      uint8
	patchLoaded  bool
	vol          uint8
	pan          uint8
	detune       int8
	bend         int16
	note         uint8
	baseHz       float64
	curHz        float64
	sweepActive  bool
	sweepRegMode bool
	sweepReg     uint16
	sweepStep    int16
	sweepStartHz float64
	sweepEndHz   float64
	sweepTick    int
	sweepDur     int
	sweepCurve   uint8
	vibDelay     uint8
	vibDelayC    uint8
	vibRate      uint8
	vibRateC     uint8
	vibHalf      uint8
	vibHalfC     uint8
	vibDepth     int8
	vibCurDelta  int8
	vibModeEx    bool
	vibPhase     int
	vibRawFreq   uint16
	ch3SFXActive bool
	ch3SFXDur    uint8
	ch3SFXFreq   [4]uint16
	ch3SFXDelta  [4]int8
	psgSFXActive bool
	psgSFXDur    uint8
	psgSFXTone   uint16
	psgSFXToneD  int16
	psgSFXVol2   uint8
	psgSFXVol3   uint8
	psgSFXVol2D  uint8
	psgSFXVol3D  uint8
	macroID      uint8
	macroTick    uint8
	macroIdx     uint8
	arpMacroID   uint8
	arpTick      uint8
	arpIdx       uint8
	arpSemitone  int8
	pitchMacroID uint8
	pitchTick    uint8
	pitchIdx     uint8
	pitchDelta   int16
	psgNoiseMode uint8
	psgUseNoise  bool
	psgLinkCh2   bool
	psgEnvVol    uint8 // 0..15 (15 loudest)
	transpose    int8
	volOff       int8
	ch3Special   bool
	ch3Notes     [4]uint8
	stolenBySFX  bool
}

type sfxVoice struct {
	active  bool
	prio    uint8
	class   uint8
	physCh  uint8 // 0..5 FM, 6..8 PSG, 9 Noise/DAC
	state   trackState
}

type pcmPlayback struct {
	active    bool
	sampleID  uint8
	codec     uint8
	loop      bool
	data      []byte
	pos       int // byte index (PCM8) or nibble index (DPCM4)
	dpcmAcc   uint8
	rateHz    float64
	phaseAcc  float64
	fromSFX   bool
}

// Player executes compiled .csb banks in real time against any ChipSink (YM2612 + SN76489).
type Player struct {
	sink ChipSink
	bank *Bank

	rawSize   int
	songIdx   int
	playing   bool
	paused    bool
	bpmOffset int
	baseBPM   int
	tickHz    float64

	ticksPerBar  uint32
	ticksPerBeat uint32
	tickInBar    uint32
	totalTicks   uint64
	curBar       int
	totalBars    int
	loopSection  string

	tracks   [ChannelCount]trackState
	sfxSlot  [4]sfxVoice
	pcm      pcmPlayback
	dacMode  bool
	lfoReg   uint8
	ch3Reg   uint8
	fadeVol  uint8 // 0..127 attenuation

	mutedMask uint16
	soloMask  uint16

	// Pending bar-quantized live hot-swap state.
	pendingBank *Bank
	pendingSize int
	pendingSong int
	pendingSec  string

	// Sample-accurate clock accumulators for Render().
	sampleRate float64
	tickAcc    float64
}

// NewPlayer creates a .csb Player attached to sink (e.g., YM2612+PSG synth) at sampleRate Hz.
func NewPlayer(sink ChipSink, sampleRate int) *Player {
	if sampleRate <= 0 {
		sampleRate = 44100
	}
	return &Player{
		sink:       sink,
		sampleRate: float64(sampleRate),
		pendingSong: -1,
	}
}

// LoadBank loads bank and resets playback cleanly without starting a song.
func (p *Player) LoadBank(bank *Bank, rawSize int) {
	p.bank = bank
	p.rawSize = rawSize
	p.pendingBank = nil
	p.pendingSong = -1
	p.Silence()
}

// Silence silences all YM2612 and SN76489 channels cleanly.
func (p *Player) Silence() {
	p.playing = false
	p.paused = false
	p.pcm.active = false
	p.dacMode = false
	p.ch3Reg = 0
	for i := range p.tracks {
		p.tracks[i] = trackState{}
	}
	for i := range p.sfxSlot {
		p.sfxSlot[i] = sfxVoice{}
	}
	if p.sink == nil {
		return
	}
	p.sink.YMWrite(0, 0x2B, 0x00)
	p.sink.YMWrite(0, 0x27, 0x00)
	for ch := uint8(0); ch < 6; ch++ {
		keyCh := ch
		if ch >= 3 {
			keyCh = ch + 1
		}
		p.sink.YMWrite(0, 0x28, keyCh)
	}
	p.sink.PSGWrite(0x9F)
	p.sink.PSGWrite(0xBF)
	p.sink.PSGWrite(0xDF)
	p.sink.PSGWrite(0xFF)
}

// PlaySong starts BGM song index from the beginning.
func (p *Player) PlaySong(songIdx int) {
	if p.bank == nil || songIdx < 0 || songIdx >= len(p.bank.Songs) {
		return
	}
	p.Silence()
	p.songIdx = songIdx
	p.startSongInternal(&p.bank.Songs[songIdx], 0)
}

func (p *Player) startSongInternal(song *Song, startBar int) {
	p.playing = true
	p.paused = false
	p.fadeVol = 0
	p.baseBPM = int(song.BPM)
	if p.baseBPM <= 0 {
		p.baseBPM = 120
	}
	tpb := uint32(song.TicksPerBeat)
	if tpb == 0 {
		tpb = 12
	}
	bpb := uint32(song.BeatsPerBar)
	if bpb == 0 {
		bpb = 4
	}
	p.ticksPerBeat = tpb
	p.ticksPerBar = tpb * bpb
	p.curBar = 0
	p.tickInBar = 0
	p.totalTicks = 0
	p.totalBars = 0
	for _, sec := range song.Sections {
		if end := sec.StartBar + sec.BarCount; end > p.totalBars {
			p.totalBars = end
		}
	}

	p.updateTickHz(song)
	p.tickAcc = 1.0
	p.lfoReg = song.LFO
	if p.sink != nil {
		p.sink.YMWrite(0, 0x22, p.lfoReg)
		p.sink.YMWrite(0, 0x2B, 0x00)
	}

	for ch := 0; ch < ChannelCount; ch++ {
		tr := &p.tracks[ch]
		*tr = trackState{
			active:       len(song.Tracks[ch]) > 0,
			data:         song.Tracks[ch],
			stickyDur:    uint8(tpb / 4),
			gatePct:      100,
			vol:          112,
			pan:          0xC0,
			macroID:      0xFF,
			arpMacroID:   0xFF,
			pitchMacroID: 0xFF,
			psgEnvVol:    15,
			ch3Notes:     [4]uint8{0xFF, 0xFF, 0xFF, 0xFF},
		}
		if tr.stickyDur == 0 {
			tr.stickyDur = 1
		}
	}

	if startBar > 0 {
		p.fastForwardTicks(uint32(startBar) * p.ticksPerBar)
	}
}

func (p *Player) updateTickHz(song *Song) {
	effBPM := clampInt(p.baseBPM+p.bpmOffset, MinBPM, MaxBPM)
	if song.ClockMode == ClockTimerB && p.bpmOffset == 0 {
		const ymClk = 53693175.0 / 7.0
		div := float64(song.TickDiv)
		if div < 1 {
			div = 1
		}
		p.tickHz = ymClk / (144.0 * 16.0 * float64(256-int(song.TimerB)) * div)
		return
	}
	p.tickHz = float64(effBPM) * float64(p.ticksPerBeat) / 60.0
}

// HotSwapPatches updates FM/PSG patches and macros immediately without interrupting the groove.
func (p *Player) HotSwapPatches(newBank *Bank, rawSize int) {
	if newBank == nil {
		return
	}
	p.bank = newBank
	p.rawSize = rawSize
	if !p.playing {
		return
	}
	for ch := uint8(0); ch < FMChanCount; ch++ {
		tr := &p.tracks[ch]
		if tr.active && tr.patchLoaded && !tr.stolenBySFX && int(tr.patchID) < len(p.bank.FMPatches) {
			p.applyFMPatch(ch, tr)
		}
	}
	for ch := uint8(FMChanCount); ch < ChannelCount; ch++ {
		tr := &p.tracks[ch]
		if tr.active && tr.patchLoaded && !tr.stolenBySFX && int(tr.patchID) < len(p.bank.PSGPatches) {
			p.applyPSGPatch(ch, tr, false)
		}
	}
}

// QueueBankSwap stages a compiled bank to take effect cleanly on the next bar boundary.
func (p *Player) QueueBankSwap(newBank *Bank, rawSize int, songIdx int) {
	if newBank == nil {
		return
	}
	if !p.playing {
		p.LoadBank(newBank, rawSize)
		if songIdx >= 0 && songIdx < len(newBank.Songs) {
			p.PlaySong(songIdx)
		}
		return
	}
	p.pendingBank = newBank
	p.pendingSize = rawSize
	p.pendingSong = songIdx
}

// QueueSectionJump switches playback to sectionName on the next bar boundary.
func (p *Player) QueueSectionJump(sectionName string) {
	p.pendingSec = sectionName
}

// SetSectionLoop restricts looping to sectionName ("" restores full song loop).
func (p *Player) SetSectionLoop(sectionName string) {
	p.loopSection = sectionName
}

// ToggleMute flips the mute bit for channel ch (0..9).
func (p *Player) ToggleMute(ch uint8) {
	if ch >= ChannelCount {
		return
	}
	bit := uint16(1) << ch
	p.mutedMask ^= bit
	p.syncChannelAudibility(ch)
}

// ToggleSolo solos channel ch (or un-solos if already exclusively soloed).
func (p *Player) ToggleSolo(ch uint8) {
	if ch >= ChannelCount {
		return
	}
	bit := uint16(1) << ch
	if p.soloMask == bit {
		p.soloMask = 0
	} else {
		p.soloMask = bit
	}
	for c := uint8(0); c < ChannelCount; c++ {
		p.syncChannelAudibility(c)
	}
}

func (p *Player) isChannelAudible(ch uint8) bool {
	bit := uint16(1) << ch
	if p.soloMask != 0 {
		return (p.soloMask & bit) != 0
	}
	return (p.mutedMask & bit) == 0
}

func (p *Player) syncChannelAudibility(ch uint8) {
	if p.sink == nil {
		return
	}
	tr := &p.tracks[ch]
	if tr.stolenBySFX {
		return
	}
	if !p.isChannelAudible(ch) {
		if ch < FMChanCount {
			p.fmKeyOff(ch)
		} else {
			p.psgSilenceChan(ch - FMChanCount)
		}
		return
	}
	if tr.active && tr.keyedOn {
		if ch < FMChanCount {
			p.writeFMVolume(ch, tr)
		} else {
			p.writePSGVolume(ch-FMChanCount, tr)
		}
	}
}

// UnmuteAll clears all channel mute and solo states.
func (p *Player) UnmuteAll() {
	p.mutedMask = 0
	p.soloMask = 0
	for c := uint8(0); c < ChannelCount; c++ {
		p.syncChannelAudibility(c)
	}
}

// AdjustBPM shifts live playback BPM by delta, strictly clamped to [MinBPM, MaxBPM] (20..320).
func (p *Player) AdjustBPM(delta int) {
	base := p.baseBPM
	if base <= 0 {
		base = 120
	}
	next := clampInt(base+p.bpmOffset+delta, MinBPM, MaxBPM)
	p.bpmOffset = next - base
	if p.bank != nil && p.songIdx >= 0 && p.songIdx < len(p.bank.Songs) {
		p.updateTickHz(&p.bank.Songs[p.songIdx])
	}
}

// ResetBPM restores playback BPM back to the song's authored base tempo.
func (p *Player) ResetBPM() {
	p.bpmOffset = 0
	if p.bank != nil && p.songIdx >= 0 && p.songIdx < len(p.bank.Songs) {
		p.updateTickHz(&p.bank.Songs[p.songIdx])
	}
}

// TogglePause pauses or resumes playback.
func (p *Player) TogglePause() {
	if !p.playing {
		return
	}
	p.paused = !p.paused
	if p.paused && p.sink != nil {
		for ch := uint8(0); ch < FMChanCount; ch++ {
			p.fmKeyOff(ch)
		}
		for ch := uint8(0); ch < PSGChanCount; ch++ {
			p.psgSilenceChan(ch)
		}
	}
}

// PlaySFX triggers an atomic multi-channel SFX cue by index with dynamic channel stealing.
func (p *Player) PlaySFX(sfxID int) bool {
	if p.bank == nil || sfxID < 0 || sfxID >= len(p.bank.SFX) {
		return false
	}
	fx := p.bank.SFX[sfxID]
	started := false
	for _, lane := range fx.Lanes {
		physCh, ok := p.allocateSFXChannel(lane.Class, fx.Priority)
		if !ok {
			continue
		}
		slotIdx := p.findSFXSlot(physCh, fx.Priority)
		if slotIdx < 0 {
			continue
		}
		// Release any previous SFX on that slot cleanly.
		if p.sfxSlot[slotIdx].active {
			p.releaseSFXSlot(slotIdx)
		}
		p.tracks[physCh].stolenBySFX = true
		if physCh < FMChanCount {
			p.fmKeyOff(physCh)
		} else {
			p.psgSilenceChan(physCh - FMChanCount)
		}
		p.sfxSlot[slotIdx] = sfxVoice{
			active: true,
			prio:   fx.Priority,
			class:  lane.Class,
			physCh: physCh,
			state: trackState{
				active:       true,
				data:         lane.Data,
				stickyDur:    1,
				gatePct:      100,
				vol:          120,
				pan:          0xC0,
				macroID:      0xFF,
				arpMacroID:   0xFF,
				pitchMacroID: 0xFF,
				psgEnvVol:    15,
				ch3Notes:     [4]uint8{0xFF, 0xFF, 0xFF, 0xFF},
			},
		}
		started = true
	}
	if started && !p.playing {
		if p.tickHz <= 0 {
			p.tickHz = 60.0
		}
		p.tickAcc = 1.0
	}
	return started
}

func (p *Player) allocateSFXChannel(class uint8, prio uint8) (uint8, bool) {
	var candidates []uint8
	switch class {
	case LaneClassFM:
		// Prefer FM5, FM4, FM3, FM6, FM2, FM1 so bass/lead stay untouched when possible.
		candidates = []uint8{4, 3, 2, 5, 1, 0}
	case LaneClassPSG:
		// Prefer Noise (9), PSG3 (8), PSG2 (7), PSG1 (6).
		candidates = []uint8{9, 8, 7, 6}
	case LaneClassPCM:
		candidates = []uint8{5} // FM6 DAC
	case LaneClassFMCh3:
		candidates = []uint8{2} // Dedicated FM Ch3 Special Mode
	case LaneClassPSGNoise:
		candidates = []uint8{8} // Dedicated PSG Ch2 + Noise
	default:
		return 0, false
	}
	// First pass: pick an unused or non-stolen channel.
	for _, ch := range candidates {
		if !p.tracks[ch].active && !p.tracks[ch].stolenBySFX {
			return ch, true
		}
	}
	for _, ch := range candidates {
		if !p.tracks[ch].stolenBySFX {
			return ch, true
		}
	}
	// Second pass: preempt lower-or-equal priority active SFX.
	for _, ch := range candidates {
		for i := range p.sfxSlot {
			if p.sfxSlot[i].active && p.sfxSlot[i].physCh == ch && prio >= p.sfxSlot[i].prio {
				return ch, true
			}
		}
	}
	return 0, false
}

func (p *Player) findSFXSlot(physCh uint8, prio uint8) int {
	for i := range p.sfxSlot {
		if p.sfxSlot[i].active && p.sfxSlot[i].physCh == physCh {
			return i
		}
	}
	for i := range p.sfxSlot {
		if !p.sfxSlot[i].active {
			return i
		}
	}
	best := -1
	bestPrio := prio
	for i := range p.sfxSlot {
		if p.sfxSlot[i].prio <= bestPrio {
			bestPrio = p.sfxSlot[i].prio
			best = i
		}
	}
	return best
}

func (p *Player) releaseSFXSlot(idx int) {
	v := &p.sfxSlot[idx]
	if !v.active {
		return
	}
	ch := v.physCh
	v.active = false
	if ch < FMChanCount {
		p.fmKeyOff(ch)
		if ch == 2 && (v.class == LaneClassFMCh3 || v.state.ch3SFXActive || v.state.ch3Special) {
			v.state.ch3SFXActive = false
			p.ch3Reg = 0
			if p.sink != nil {
				p.sink.YMWrite(0, 0x27, 0x00)
			}
		}
		if ch == 5 && p.pcm.active && p.pcm.fromSFX {
			p.pcm.active = false
			p.setDACMode(false)
		}
	} else {
		p.psgSilenceChan(ch - FMChanCount)
		if v.class == LaneClassPSGNoise || v.state.psgSFXActive {
			v.state.psgSFXActive = false
			p.psgSilenceChan(2)
			p.psgSilenceChan(3)
		}
	}
	tr := &p.tracks[ch]
	tr.stolenBySFX = false
	// Restore stolen BGM channel patch, pan, and volume cleanly.
	if p.playing && tr.active && tr.patchLoaded && p.isChannelAudible(ch) {
		if ch < FMChanCount {
			p.applyFMPatch(ch, tr)
		} else {
			p.applyPSGPatch(ch, tr, false)
		}
	}
}

// Status returns a snapshot of current playback telemetry.
func (p *Player) Status() PlayerStatus {
	st := PlayerStatus{
		LoopSection:  p.loopSection,
		Playing:      p.playing,
		Paused:       p.paused,
		BaseBPM:      p.baseBPM,
		BPM:          p.baseBPM + p.bpmOffset,
		Bar:          p.curBar + 1,
		BeatsPerBar:  4,
		TotalBars:    p.totalBars,
		DACActive:    p.pcm.active,
		DACRateHz:    int(p.pcm.rateHz),
		MutedMask:    p.mutedMask,
		SoloMask:     p.soloMask,
		BankBytes:    p.rawSize,
		PendingSwap:  p.pendingBank != nil || p.pendingSec != "",
		TicksElapsed: p.totalTicks,
	}
	if p.ticksPerBeat > 0 {
		st.Beat = int(p.tickInBar/p.ticksPerBeat) + 1
	}
	if p.bank != nil && p.songIdx >= 0 && p.songIdx < len(p.bank.Songs) {
		song := &p.bank.Songs[p.songIdx]
		st.SongName = song.Name
		if song.BeatsPerBar > 0 {
			st.BeatsPerBar = int(song.BeatsPerBar)
		}
		for _, sec := range song.Sections {
			if p.curBar >= sec.StartBar && p.curBar < sec.StartBar+sec.BarCount {
				st.SectionName = sec.Name
				break
			}
		}
	}
	for ch := 0; ch < ChannelCount; ch++ {
		if p.tracks[ch].active {
			st.UsedMask |= 1 << ch
			if p.tracks[ch].keyedOn || p.tracks[ch].stolenBySFX {
				st.ActiveMask |= 1 << ch
			}
			if ch < FMChanCount {
				st.ActiveFM++
			} else {
				st.ActivePSG++
			}
		}
	}
	for i := range p.sfxSlot {
		if p.sfxSlot[i].active {
			st.SFXPlaying++
			st.ActiveMask |= 1 << p.sfxSlot[i].physCh
		}
	}
	return st
}

// TickHz returns the current sequencer tick frequency in Hz.
func (p *Player) TickHz() float64 {
	if p.tickHz <= 0 {
		return 60.0
	}
	return p.tickHz
}

// StepSample advances the sequencer and DAC clock by one output sample at sampleRate Hz.
// Calling StepSample before each synth sample guarantees sample-accurate timing at any BPM.
func (p *Player) StepSample() {
	if p.paused {
		return
	}
	if p.tickHz > 0 {
		p.tickAcc += p.tickHz / p.sampleRate
		for p.tickAcc >= 1.0 {
			p.tickAcc -= 1.0
			p.StepTick()
		}
	}
	if p.pcm.active && p.pcm.rateHz > 0 {
		p.pcm.phaseAcc += p.pcm.rateHz / p.sampleRate
		for p.pcm.phaseAcc >= 1.0 {
			p.pcm.phaseAcc -= 1.0
			p.stepPCMSample()
		}
	}
}

func (p *Player) stepPCMSample() {
	if !p.pcm.active {
		return
	}
	var out uint8
	if p.pcm.codec == CodecDPCM4 {
		totalNibbles := len(p.pcm.data) * 2
		if p.pcm.pos >= totalNibbles {
			if p.pcm.loop && totalNibbles > 0 {
				p.pcm.pos = 0
				p.pcm.dpcmAcc = 0x80
			} else {
				p.pcm.active = false
				return
			}
		}
		b := p.pcm.data[p.pcm.pos>>1]
		var nib uint8
		if p.pcm.pos&1 == 0 {
			nib = (b >> 4) & 0x0F
		} else {
			nib = b & 0x0F
		}
		p.pcm.dpcmAcc = uint8(int(p.pcm.dpcmAcc) + int(DPCM4Table[nib]))
		out = p.pcm.dpcmAcc
		p.pcm.pos++
	} else {
		if p.pcm.pos >= len(p.pcm.data) {
			if p.pcm.loop && len(p.pcm.data) > 0 {
				p.pcm.pos = 0
			} else {
				p.pcm.active = false
				return
			}
		}
		out = p.pcm.data[p.pcm.pos]
		p.pcm.pos++
	}
	if p.sink != nil && p.isChannelAudible(5) {
		p.sink.YMWrite(0, 0x2A, out)
	}
}

// StepTick advances all active BGM and SFX tracks by one musical tick.
func (p *Player) StepTick() {
	if p.paused || p.bank == nil {
		return
	}
	if p.playing {
		p.stepBarBoundaryHooks()
		anyActive := false
		for ch := uint8(0); ch < ChannelCount; ch++ {
			tr := &p.tracks[ch]
			if !tr.active {
				continue
			}
			anyActive = true
			p.stepTrack(ch, tr, false)
		}
		if !anyActive {
			p.playing = false
		}
		p.totalTicks++
		p.tickInBar++
		if p.ticksPerBar > 0 && p.tickInBar >= p.ticksPerBar {
			p.tickInBar = 0
			p.curBar++
		}
	}

	// Step active SFX lanes (even when BGM is stopped).
	for i := range p.sfxSlot {
		if !p.sfxSlot[i].active {
			continue
		}
		p.stepTrack(p.sfxSlot[i].physCh, &p.sfxSlot[i].state, true)
		if !p.sfxSlot[i].state.active {
			p.releaseSFXSlot(i)
		}
	}
}

func (p *Player) stepBarBoundaryHooks() {
	if p.tickInBar != 0 {
		return
	}
	// 1. Apply queued full bank swap cleanly on beat 1 of a bar.
	if p.pendingBank != nil {
		nb := p.pendingBank
		ns := p.pendingSize
		sIdx := p.pendingSong
		p.pendingBank = nil
		p.pendingSong = -1
		if sIdx < 0 || sIdx >= len(nb.Songs) {
			sIdx = 0
		}
		targetBar := p.curBar
		if len(nb.Songs) > 0 {
			song := &nb.Songs[sIdx]
			tot := 0
			for _, sec := range song.Sections {
				if sec.StartBar+sec.BarCount > tot {
					tot = sec.StartBar + sec.BarCount
				}
			}
			if tot > 0 {
				targetBar = targetBar % tot
			} else {
				targetBar = 0
			}
			p.bank = nb
			p.rawSize = ns
			p.songIdx = sIdx
			p.startSongInternal(song, targetBar)
		}
	}

	// 2. Apply queued section jump.
	if p.pendingSec != "" && p.songIdx >= 0 && p.songIdx < len(p.bank.Songs) {
		secName := p.pendingSec
		p.pendingSec = ""
		song := &p.bank.Songs[p.songIdx]
		for _, sec := range song.Sections {
			if sec.Name == secName {
				p.startSongInternal(song, sec.StartBar)
				return
			}
		}
	}

	// 3. Enforce section loop if enabled.
	if p.loopSection != "" && p.songIdx >= 0 && p.songIdx < len(p.bank.Songs) {
		song := &p.bank.Songs[p.songIdx]
		for _, sec := range song.Sections {
			if sec.Name == p.loopSection {
				if p.curBar < sec.StartBar || p.curBar >= sec.StartBar+sec.BarCount {
					p.startSongInternal(song, sec.StartBar)
				}
				return
			}
		}
	}
}

func (p *Player) fastForwardTicks(ticks uint32) {
	savedSink := p.sink
	p.sink = nil // suppress chip writes while seeking silently
	for t := uint32(0); t < ticks; t++ {
		for ch := uint8(0); ch < ChannelCount; ch++ {
			if p.tracks[ch].active {
				p.stepTrack(ch, &p.tracks[ch], false)
			}
		}
		p.totalTicks++
		p.tickInBar++
		if p.ticksPerBar > 0 && p.tickInBar >= p.ticksPerBar {
			p.tickInBar = 0
			p.curBar++
		}
	}
	p.sink = savedSink
	// Re-sync loaded patches to hardware after silent seek.
	for ch := uint8(0); ch < ChannelCount; ch++ {
		tr := &p.tracks[ch]
		if tr.active && tr.patchLoaded && !tr.stolenBySFX {
			if ch < FMChanCount {
				p.applyFMPatch(ch, tr)
			} else {
				p.applyPSGPatch(ch, tr, false)
			}
		}
	}
}

func (p *Player) noteFreqHz(note int) float64 {
	if note < 0 {
		note = 0
	}
	if note > 95 {
		note = 95
	}
	if p.bank != nil && (p.bank.Flags&FlagOPN8MHz) != 0 {
		// 8 MHz OPN pitch table: 1 octave higher scaled by NTSC YM2612 / 8 MHz clock ratio.
		return NoteToFreqHz(note+12) * ((53693175.0 / 7.0) / 8000000.0)
	}
	return NoteToFreqHz(note)
}

func (p *Player) stepPlayerCh3SFX(tr *trackState) {
	if !tr.ch3SFXActive {
		return
	}
	tr.ch3SFXDur--
	if tr.ch3SFXDur == 0 {
		if p.sink != nil {
			p.sink.YMWrite(0, 0x28, 0x02)
			p.sink.YMWrite(0, 0x27, 0x00)
		}
		p.ch3Reg = 0
		tr.ch3SFXActive = false
		return
	}
	for i := 0; i < 4; i++ {
		cur := tr.ch3SFXFreq[i]
		next := uint16(int16(cur) + int16(tr.ch3SFXDelta[i]))
		if (uint8(next>>8) & 0x38) == (uint8(cur>>8) & 0x38) {
			cur = next
			tr.ch3SFXFreq[i] = cur
		}
		if p.sink != nil {
			hi := ch3HiRegs[i]
			p.sink.YMWrite(0, hi, uint8(cur>>8))
			p.sink.YMWrite(0, hi-4, uint8(cur))
		}
	}
}

func (p *Player) emitPlayerPSGSFX(tr *trackState) {
	if p.sink == nil {
		return
	}
	p.sink.PSGWrite(0xC0 | uint8(tr.psgSFXTone&0x0F))
	p.sink.PSGWrite(uint8((tr.psgSFXTone >> 4) & 0x3F))
	p.sink.PSGWrite(0xD0 | (tr.psgSFXVol2 >> 4))
	p.sink.PSGWrite(0xF0 | (tr.psgSFXVol3 >> 4))
}

func (p *Player) stepTrack(ch uint8, tr *trackState, isSFX bool) {
	if tr.ch3SFXActive {
		p.stepPlayerCh3SFX(tr)
		if tr.ch3SFXActive {
			return
		}
		tr.waitTicks = 0
	}
	if tr.psgSFXActive {
		tr.psgSFXDur--
		if tr.psgSFXDur > 0 {
			tr.psgSFXTone = uint16(int16(tr.psgSFXTone) + tr.psgSFXToneD)
			tr.psgSFXVol2 += tr.psgSFXVol2D
			tr.psgSFXVol3 += tr.psgSFXVol3D
			p.emitPlayerPSGSFX(tr)
			return
		}
		tr.psgSFXActive = false
		tr.waitTicks = 0
	}
	// Advance ongoing gate / modulation on active tick.
	if tr.waitTicks > 0 {
		if tr.gateTicks > 0 {
			tr.gateTicks--
			if tr.gateTicks == 0 && !tr.tied && tr.keyedOn {
				p.keyOffTrack(ch, tr, isSFX)
			}
		}
		p.stepTrackModulation(ch, tr, isSFX)
		tr.waitTicks--
		if tr.waitTicks > 0 {
			return
		}
	}

	// Decode zero-tick control opcodes until a timed event (note/rest/tie/sweep/end).
	for guard := 0; guard < 128 && tr.active; guard++ {
		if tr.pc < 0 || tr.pc >= len(tr.data) {
			tr.active = false
			p.keyOffTrack(ch, tr, isSFX)
			return
		}
		op := tr.data[tr.pc]
		tr.pc++

		switch {
		case op <= OpNoteMax:
			tr.tied = false
			p.triggerNote(ch, tr, op, int(tr.stickyDur), isSFX)
			return

		case op >= OpRestMin && op <= OpRestMax:
			dur := int(op-OpRestMin) + 1
			tr.tied = false
			p.keyOffTrack(ch, tr, isSFX)
			tr.waitTicks = dur
			return

		case op >= OpDurMin && op <= OpDurMax:
			tr.stickyDur = (op - OpDurMin) + 1

		case op == OpDurExt:
			if tr.pc < len(tr.data) {
				tr.stickyDur = tr.data[tr.pc]
				tr.pc++
				if tr.stickyDur == 0 {
					tr.stickyDur = 1
				}
			}

		case op == OpRestExt:
			if tr.pc < len(tr.data) {
				dur := int(tr.data[tr.pc])
				tr.pc++
				if dur == 0 {
					dur = 1
				}
				tr.tied = false
				p.keyOffTrack(ch, tr, isSFX)
				tr.waitTicks = dur
				return
			}

		case op == OpTieExt:
			if tr.pc < len(tr.data) {
				dur := int(tr.data[tr.pc])
				tr.pc++
				if dur == 0 {
					dur = 1
				}
				tr.tied = false
				tr.waitTicks = dur
				if tr.gateFixed > 0 && int(tr.gateFixed) < dur {
					tr.gateTicks = int(tr.gateFixed)
				} else if tr.gateFixed == 0 && tr.gatePct < 100 {
					gt := (dur * int(tr.gatePct)) / 100
					if gt < 1 {
						gt = 1
					}
					tr.gateTicks = gt
				} else {
					tr.gateTicks = 0
				}
				return
			}

		case op == OpNoteTie:
			if tr.pc < len(tr.data) {
				n := tr.data[tr.pc]
				tr.pc++
				wasTied := tr.tied
				tr.tied = true
				if wasTied && tr.keyedOn && n == tr.note {
					// Continue sustaining without re-keying!
					tr.waitTicks = int(tr.stickyDur)
					tr.gateTicks = 0
				} else {
					p.triggerNote(ch, tr, n, int(tr.stickyDur), isSFX)
					tr.gateTicks = 0
				}
				return
			}

		case op == OpKeyOff:
			tr.tied = false
			p.keyOffTrack(ch, tr, isSFX)

		case op == OpSetPatch:
			if tr.pc < len(tr.data) {
				tr.patchID = tr.data[tr.pc]
				tr.pc++
				tr.patchLoaded = true
				if !tr.stolenBySFX || isSFX {
					if ch < FMChanCount {
						p.applyFMPatch(ch, tr)
					} else {
						p.applyPSGPatch(ch, tr, true)
					}
				}
			}

		case op == OpSetVol:
			if tr.pc < len(tr.data) {
				tr.vol = tr.data[tr.pc] & 0x7F
				tr.pc++
				p.updateTrackVolume(ch, tr, isSFX)
			}

		case op == OpSetPan:
			if tr.pc < len(tr.data) {
				tr.pan = tr.data[tr.pc]
				tr.pc++
				if ch < FMChanCount && p.canWrite(ch, tr, isSFX) {
					p.writeFMPan(ch, tr.pan)
				}
			}

		case op == OpSlide:
			if tr.pc+2 < len(tr.data) {
				target := tr.data[tr.pc]
				dur := int(tr.data[tr.pc+1])
				curve := tr.data[tr.pc+2]
				tr.pc += 3
				if dur == 0 {
					dur = 1
				}
				startHz := tr.curHz
				if startHz <= 0 {
					startHz = p.noteFreqHz(int(tr.note) + int(tr.transpose))
				}
				endHz := p.noteFreqHz(int(target) + int(tr.transpose))
				tr.sweepActive = true
				tr.sweepStartHz = startHz
				tr.sweepEndHz = endHz
				tr.sweepTick = 0
				tr.sweepDur = dur
				tr.sweepCurve = curve
				tr.note = target
				tr.waitTicks = dur
				tr.gateTicks = 0
				return
			}

		case op == OpSweepHz:
			if tr.pc+5 < len(tr.data) {
				startReg := binary.LittleEndian.Uint16(tr.data[tr.pc : tr.pc+2])
				step := int16(binary.LittleEndian.Uint16(tr.data[tr.pc+2 : tr.pc+4]))
				dur := int(tr.data[tr.pc+4])
				curve := tr.data[tr.pc+5]
				tr.pc += 6
				if dur == 0 {
					dur = 1
				}
				tr.sweepActive = true
				tr.sweepRegMode = true
				tr.sweepReg = startReg
				tr.sweepStep = step
				tr.sweepTick = 0
				tr.sweepDur = dur
				tr.sweepCurve = curve
				p.resetTrackMacros(tr)
				p.writeTrackRawReg(ch, tr, startReg, isSFX)
				p.keyOnTrack(ch, tr, isSFX)
				tr.waitTicks = dur
				tr.gateTicks = 0
				return
			}

		case op == OpDetune:
			if tr.pc < len(tr.data) {
				tr.detune = int8(tr.data[tr.pc])
				tr.pc++
			}

		case op == OpVibrato:
			if tr.pc+2 < len(tr.data) {
				tr.vibDelay = tr.data[tr.pc]
				tr.vibRate = tr.data[tr.pc+1]
				tr.vibDepth = int8(tr.data[tr.pc+2])
				tr.vibHalf = 0
				tr.vibModeEx = false
				tr.pc += 3
			}

		case op == OpMacro:
			if tr.pc < len(tr.data) {
				tr.macroID = tr.data[tr.pc]
				tr.pc++
				tr.macroIdx = 0
				tr.macroTick = 0
			}

		case op == OpOpWrite:
			if tr.pc+2 < len(tr.data) {
				mask := tr.data[tr.pc]
				regBase := tr.data[tr.pc+1]
				val := tr.data[tr.pc+2]
				tr.pc += 3
				if ch < FMChanCount && p.canWrite(ch, tr, isSFX) {
					part, chOff := fmPartOff(ch)
					slotOrder := [4]uint8{0, 8, 4, 12} // Op1, Op2, Op3, Op4 register offsets
					for oi := 0; oi < 4; oi++ {
						if (mask & (1 << oi)) != 0 {
							p.sink.YMWrite(part, regBase+slotOrder[oi]+chOff, val)
						}
					}
				}
			}

		case op == OpLFO:
			if tr.pc < len(tr.data) {
				p.lfoReg = tr.data[tr.pc]
				tr.pc++
				if p.sink != nil {
					p.sink.YMWrite(0, 0x22, p.lfoReg)
				}
			}

		case op == OpCh3Chord:
			if tr.pc+3 < len(tr.data) {
				for i := 0; i < 4; i++ {
					tr.ch3Notes[i] = tr.data[tr.pc+i]
				}
				tr.pc += 4
				p.triggerCh3Chord(ch, tr, int(tr.stickyDur), isSFX)
				return
			}

		case op == OpPlayPCM:
			if tr.pc+1 < len(tr.data) {
				sampleID := tr.data[tr.pc]
				rateDiv := tr.data[tr.pc+1]
				tr.pc += 2
				p.triggerPCM(sampleID, rateDiv, isSFX)
				tr.waitTicks = int(tr.stickyDur)
				return
			}

		case op == OpDACMode:
			if tr.pc < len(tr.data) {
				mode := tr.data[tr.pc] != 0
				tr.pc++
				if p.canWrite(5, tr, isSFX) {
					p.setDACMode(mode)
					if !mode && ch == 5 && tr.patchLoaded {
						p.applyFMPatch(5, tr)
					}
				}
			}

		case op == OpTempo:
			if tr.pc < len(tr.data) {
				tb := tr.data[tr.pc]
				tr.pc++
				if !isSFX && p.songIdx >= 0 && p.songIdx < len(p.bank.Songs) {
					p.bank.Songs[p.songIdx].TimerB = tb
					p.updateTickHz(&p.bank.Songs[p.songIdx])
				}
			}

		case op == OpCall:
			if tr.pc+3 < len(tr.data) {
				rel := int(int16(binary.LittleEndian.Uint16(tr.data[tr.pc : tr.pc+2])))
				trans := int8(tr.data[tr.pc+2])
				voff := int8(tr.data[tr.pc+3])
				tr.pc += 4
				if tr.sp < MaxCallDepth {
					tr.stack[tr.sp] = callFrame{
						retPC:     tr.pc,
						transpose: tr.transpose,
						volOff:    tr.volOff,
					}
					tr.sp++
					tr.transpose += trans
					tr.volOff += voff
					tr.pc += rel
				}
			}

		case op == OpRet:
			if tr.sp > 0 {
				tr.sp--
				fr := tr.stack[tr.sp]
				tr.pc = fr.retPC
				tr.transpose = fr.transpose
				tr.volOff = fr.volOff
			}

		case op == OpGate:
			if tr.pc < len(tr.data) {
				g := tr.data[tr.pc]
				tr.pc++
				if g == 0 {
					g = 1
				}
				if g > 100 {
					g = 100
				}
				tr.gatePct = g
				tr.gateFixed = 0
			}

		case op == OpGateTicks:
			if tr.pc < len(tr.data) {
				g := tr.data[tr.pc]
				tr.pc++
				if g == 0xFF {
					g = 0
				}
				tr.gateFixed = g
			}

		case op == OpPitchBend:
			if tr.pc+1 < len(tr.data) {
				tr.bend = int16(binary.LittleEndian.Uint16(tr.data[tr.pc : tr.pc+2]))
				tr.pc += 2
				eff := clampInt(int(tr.note)+int(tr.transpose), 0, 95)
				hz := p.noteFreqHz(eff)
				if fine := int(tr.bend) + int(tr.detune); fine != 0 {
					hz *= math.Pow(2.0, float64(fine)/(12.0*64.0))
				}
				tr.baseHz = hz
				tr.curHz = hz
				if ch < FMChanCount {
					blk, fnum := FreqHzToYM2612(hz)
					tr.vibRawFreq = (uint16(blk) << 11) | (fnum & 0x7FF)
				} else {
					tr.vibRawFreq = FreqHzToPSGPeriod(hz)
				}
				p.writeTrackFreq(ch, tr, hz, isSFX)
			}

		case op == OpVibratoEx:
			if tr.pc+3 < len(tr.data) {
				tr.vibDelay = tr.data[tr.pc]
				tr.vibRate = tr.data[tr.pc+1]
				tr.vibHalf = tr.data[tr.pc+2]
				tr.vibDepth = int8(tr.data[tr.pc+3])
				tr.vibModeEx = true
				tr.pc += 4
			}

		case op == OpCh3SweepSFX:
			if tr.pc+12 < len(tr.data) {
				dur := tr.data[tr.pc]
				tr.pc++
				for i := 0; i < 4; i++ {
					tr.ch3SFXFreq[i] = binary.LittleEndian.Uint16(tr.data[tr.pc : tr.pc+2])
					tr.pc += 2
				}
				for i := 0; i < 4; i++ {
					tr.ch3SFXDelta[i] = int8(tr.data[tr.pc])
					tr.pc++
				}
				tr.ch3SFXActive = true
				tr.ch3SFXDur = dur + 1
				tr.vol = 127
				p.ch3Reg = 0x40
				if p.sink != nil {
					p.sink.YMWrite(0, 0x27, 0x40)
					p.sink.YMWrite(0, 0x28, 0x02)
					p.writeFMVolume(2, tr)
				}
				p.stepPlayerCh3SFX(tr)
				if tr.ch3SFXActive && p.sink != nil {
					p.sink.YMWrite(0, 0x28, 0xF2)
				}
				tr.waitTicks = 1
				return
			}

		case op == OpPSGSweepSFX:
			if tr.pc+9 < len(tr.data) {
				dur := tr.data[tr.pc]
				nm := tr.data[tr.pc+1]
				tone := binary.LittleEndian.Uint16(tr.data[tr.pc+2 : tr.pc+4])
				toneD := int16(binary.LittleEndian.Uint16(tr.data[tr.pc+4 : tr.pc+6]))
				v2 := tr.data[tr.pc+6]
				v3 := tr.data[tr.pc+7]
				v2d := tr.data[tr.pc+8]
				v3d := tr.data[tr.pc+9]
				tr.pc += 10
				if dur == 0 {
					dur = 1
				}
				tr.psgSFXActive = true
				tr.psgSFXDur = dur
				tr.psgSFXTone = tone
				tr.psgSFXToneD = toneD
				tr.psgSFXVol2 = v2
				tr.psgSFXVol3 = v3
				tr.psgSFXVol2D = v2d
				tr.psgSFXVol3D = v3d
				if p.sink != nil {
					p.sink.PSGWrite(0xE0 | (nm & 0x07))
					p.emitPlayerPSGSFX(tr)
				}
				tr.waitTicks = 1
				return
			}

		case op == OpLoop:
			if tr.pc+1 < len(tr.data) {
				rel := int(int16(binary.LittleEndian.Uint16(tr.data[tr.pc : tr.pc+2])))
				tr.pc += 2 + rel
				if !isSFX && ch == 0 && p.songIdx >= 0 && p.songIdx < len(p.bank.Songs) {
					if lb := p.bank.Songs[p.songIdx].LoopBar; lb >= 0 {
						p.curBar = lb
					} else {
						p.curBar = 0
					}
					p.tickInBar = 0
				}
			}

		case op == OpEnd:
			tr.active = false
			p.keyOffTrack(ch, tr, isSFX)
			return
		}
	}
}

func (p *Player) triggerNote(ch uint8, tr *trackState, note uint8, dur int, isSFX bool) {
	if dur <= 0 {
		dur = 1
	}
	tr.note = note
	tr.sweepActive = false
	tr.sweepRegMode = false
	effNote := int(note) + int(tr.transpose)
	if effNote < 0 {
		effNote = 0
	}
	if effNote > 95 {
		effNote = 95
	}
	hz := p.noteFreqHz(effNote)
	if fine := int(tr.bend) + int(tr.detune); fine != 0 {
		hz *= math.Pow(2.0, float64(fine)/(12.0*64.0))
	}
	tr.baseHz = hz
	tr.curHz = hz
	if ch < FMChanCount {
		blk, fnum := FreqHzToYM2612(hz)
		tr.vibRawFreq = (uint16(blk) << 11) | (fnum & 0x7FF)
	} else {
		tr.vibRawFreq = FreqHzToPSGPeriod(hz)
	}
	tr.vibDelayC = tr.vibDelay
	tr.vibRateC = tr.vibRate
	tr.vibHalfC = tr.vibHalf
	tr.vibCurDelta = tr.vibDepth
	tr.vibPhase = 0
	p.resetTrackMacros(tr)

	if ch == 5 && p.dacMode && p.canWrite(5, tr, isSFX) {
		p.setDACMode(false)
		if tr.patchLoaded {
			p.applyFMPatch(5, tr)
		}
	}
	if ch == 2 && tr.ch3Special && p.canWrite(2, tr, isSFX) {
		tr.ch3Special = false
		p.ch3Reg = 0
		p.sink.YMWrite(0, 0x27, 0x00)
	}

	p.keyOffTrack(ch, tr, isSFX)
	p.writeTrackFreq(ch, tr, hz, isSFX)
	p.updateTrackVolume(ch, tr, isSFX)
	p.keyOnTrack(ch, tr, isSFX)

	tr.waitTicks = dur
	if tr.tied {
		tr.gateTicks = 0
	} else if tr.gateFixed > 0 {
		if int(tr.gateFixed) < dur {
			tr.gateTicks = int(tr.gateFixed)
		} else {
			tr.gateTicks = 0
		}
	} else if tr.gatePct < 100 {
		gt := (dur * int(tr.gatePct)) / 100
		if gt < 1 {
			gt = 1
		}
		tr.gateTicks = gt
	} else {
		tr.gateTicks = 0
	}
}

func (p *Player) triggerCh3Chord(ch uint8, tr *trackState, dur int, isSFX bool) {
	if dur <= 0 {
		dur = 1
	}
	if ch == 2 && p.canWrite(2, tr, isSFX) {
		tr.ch3Special = true
		p.ch3Reg = 0x40
		p.sink.YMWrite(0, 0x27, 0x40)
		p.fmKeyOff(2)
		// YM2612 Ch3 Special Mode per-operator frequency register pairs (hi/lo):
		// Op1=AD/A9, Op2=AE/AA, Op3=AC/A8, Op4=A6/A2.
		hiRegs := [4]uint8{0xAD, 0xAE, 0xAC, 0xA6}
		loRegs := [4]uint8{0xA9, 0xAA, 0xA8, 0xA2}
		for i := 0; i < 4; i++ {
			n := tr.ch3Notes[i]
			if n == 0xFF {
				continue
			}
			eff := int(n) + int(tr.transpose)
			if eff < 0 {
				eff = 0
			}
			if eff > 95 {
				eff = 95
			}
			blk, fnum := FreqHzToYM2612(p.noteFreqHz(eff))
			p.sink.YMWrite(0, hiRegs[i], (blk<<3)|uint8((fnum>>8)&7))
			p.sink.YMWrite(0, loRegs[i], uint8(fnum&0xFF))
		}
		p.writeFMVolume(2, tr)
		p.sink.YMWrite(0, 0x28, 0xF2)
		tr.keyedOn = true
	}
	tr.waitTicks = dur
	if tr.gatePct < 100 {
		gt := (dur * int(tr.gatePct)) / 100
		if gt < 1 {
			gt = 1
		}
		tr.gateTicks = gt
	} else {
		tr.gateTicks = 0
	}
}

func (p *Player) triggerPCM(sampleID, rateDiv uint8, isSFX bool) {
	if p.bank == nil || int(sampleID) >= len(p.bank.Samples) {
		return
	}
	sm := p.bank.Samples[sampleID]
	rate := float64(sm.SampleRate)
	if rate <= 0 {
		rate = 11025
	}
	if rateDiv > 0 {
		// rateDiv encodes playback rate in 100 Hz steps (e.g. 110 = 11000 Hz, 140 = 14000 Hz).
		rate = float64(rateDiv) * 100.0
	}
	p.setDACMode(true)
	p.pcm = pcmPlayback{
		active:   true,
		sampleID: sampleID,
		codec:    sm.Codec,
		loop:     sm.Loop,
		data:     sm.Data,
		pos:      0,
		dpcmAcc:  0x80,
		rateHz:   rate,
		phaseAcc: 0,
		fromSFX:  isSFX,
	}
}

func (p *Player) setDACMode(enabled bool) {
	if p.dacMode == enabled {
		return
	}
	p.dacMode = enabled
	if p.sink != nil {
		if enabled {
			p.fmKeyOff(5)
			p.sink.YMWrite(0, 0x2B, 0x80)
			p.sink.YMWrite(1, 0xB6, 0xC0)
		} else {
			p.sink.YMWrite(0, 0x2B, 0x00)
		}
	}
}

func (p *Player) resetTrackMacros(tr *trackState) {
	tr.macroIdx = 0
	tr.macroTick = 0
	tr.arpIdx = 0
	tr.arpTick = 0
	tr.arpSemitone = 0
	tr.pitchIdx = 0
	tr.pitchTick = 0
	tr.pitchDelta = 0
	tr.psgEnvVol = 15
}

func (p *Player) stepTrackModulation(ch uint8, tr *trackState, isSFX bool) {
	if !tr.keyedOn {
		return
	}
	freqChanged := false

	// 1. Pitch sweep / portamento
	if tr.sweepActive && tr.sweepDur > 0 {
		tr.sweepTick++
		if tr.sweepRegMode {
			tr.sweepReg += uint16(tr.sweepStep)
			p.writeTrackRawReg(ch, tr, tr.sweepReg, isSFX)
			if tr.sweepTick >= tr.sweepDur {
				tr.sweepActive = false
				tr.sweepRegMode = false
			}
		} else {
			t := float64(tr.sweepTick) / float64(tr.sweepDur)
			if t > 1.0 {
				t = 1.0
			}
			var hz float64
			switch tr.sweepCurve {
			case CurveExp:
				if tr.sweepStartHz > 0 && tr.sweepEndHz > 0 {
					hz = tr.sweepStartHz * math.Pow(tr.sweepEndHz/tr.sweepStartHz, t)
				} else {
					hz = tr.sweepStartHz + (tr.sweepEndHz-tr.sweepStartHz)*t
				}
			case CurveHyper:
				k := 1.0 - (1.0-t)*(1.0-t)*(1.0-t)
				hz = tr.sweepStartHz + (tr.sweepEndHz-tr.sweepStartHz)*k
			default:
				hz = tr.sweepStartHz + (tr.sweepEndHz-tr.sweepStartHz)*t
			}
			tr.baseHz = hz
			tr.curHz = hz
			freqChanged = true
			if tr.sweepTick >= tr.sweepDur {
				tr.sweepActive = false
			}
		}
	}

	// 2. Arpeggio macro
	if tr.arpMacroID != 0xFF && int(tr.arpMacroID) < len(p.bank.Macros) {
		val, stepped := stepMacroCursor(&p.bank.Macros[tr.arpMacroID], &tr.arpTick, &tr.arpIdx)
		if stepped {
			tr.arpSemitone = val
			freqChanged = true
		}
	}

	// 3. Pitch envelope macro
	if tr.pitchMacroID != 0xFF && int(tr.pitchMacroID) < len(p.bank.Macros) {
		val, stepped := stepMacroCursor(&p.bank.Macros[tr.pitchMacroID], &tr.pitchTick, &tr.pitchIdx)
		if stepped {
			tr.pitchDelta = int16(val)
			freqChanged = true
		}
	}

	// 4. Vibrato
	vibExUpdated := false
	if tr.vibDepth != 0 && tr.vibRate > 0 {
		if tr.vibDelayC > 0 {
			tr.vibDelayC--
		} else {
			tr.vibRateC--
			if tr.vibRateC == 0 {
				tr.vibRateC = tr.vibRate
				if tr.vibModeEx {
					next := uint16(int16(tr.vibRawFreq) + int16(tr.vibCurDelta))
					if ch < FMChanCount {
						if uint8(next>>8) < 0x40 {
							tr.vibRawFreq = next
							vibExUpdated = true
						}
					} else if next >= 1 && next < 1024 {
						tr.vibRawFreq = next
						vibExUpdated = true
					}
					if tr.vibHalf != 0xFF {
						tr.vibHalfC--
						if tr.vibHalfC == 0 {
							tr.vibHalfC = (tr.vibHalf >> 1) + 1
							tr.vibCurDelta = -tr.vibCurDelta
						}
					}
				} else {
					tr.vibPhase = (tr.vibPhase + 1) & 3
					freqChanged = true
				}
			}
		}
	}

	if vibExUpdated && p.canWrite(ch, tr, isSFX) {
		if ch < FMChanCount {
			part, chOff := fmPartOff(ch)
			p.sink.YMWrite(part, 0xA4+chOff, uint8(tr.vibRawFreq>>8))
			p.sink.YMWrite(part, 0xA0+chOff, uint8(tr.vibRawFreq))
		} else {
			psgCh := ch - FMChanCount
			if psgCh > 2 {
				psgCh = 2
			}
			p.sink.PSGWrite(0x80 | (psgCh << 5) | uint8(tr.vibRawFreq&0x0F))
			p.sink.PSGWrite(uint8((tr.vibRawFreq >> 4) & 0x3F))
		}
	} else if freqChanged {
		hz := tr.baseHz
		if tr.arpSemitone != 0 {
			hz *= math.Pow(2.0, float64(tr.arpSemitone)/12.0)
		}
		if tr.pitchDelta != 0 {
			hz *= math.Pow(2.0, float64(tr.pitchDelta)/(12.0*16.0))
		}
		if !tr.vibModeEx && tr.vibDepth != 0 && tr.vibDelayC == 0 {
			tri := [4]float64{0, 1, 0, -1}[tr.vibPhase&3]
			hz *= math.Pow(2.0, tri*float64(tr.vibDepth)/(12.0*32.0))
		}
		tr.curHz = hz
		p.writeTrackFreq(ch, tr, hz, isSFX)
	}

	// 5. General / volume / FM modulator TL macro
	if tr.macroID != 0xFF && int(tr.macroID) < len(p.bank.Macros) {
		m := &p.bank.Macros[tr.macroID]
		val, stepped := stepMacroCursor(m, &tr.macroTick, &tr.macroIdx)
		if stepped {
			p.applyMacroStep(ch, tr, m.Target, val, isSFX)
		}
	}
}

func stepMacroCursor(m *Macro, tick *uint8, idx *uint8) (int8, bool) {
	if len(m.Steps) == 0 {
		return 0, false
	}
	if *tick > 0 {
		*tick--
		return 0, false
	}
	rate := m.Rate
	if rate == 0 {
		rate = 1
	}
	*tick = rate - 1
	cur := int(*idx)
	if cur >= len(m.Steps) {
		cur = len(m.Steps) - 1
	}
	val := m.Steps[cur]
	if cur+1 < len(m.Steps) {
		*idx = uint8(cur + 1)
	} else if m.LoopPoint != 0xFF && int(m.LoopPoint) < len(m.Steps) {
		*idx = m.LoopPoint
	}
	return val, true
}

func (p *Player) applyMacroStep(ch uint8, tr *trackState, target uint8, val int8, isSFX bool) {
	if !p.canWrite(ch, tr, isSFX) {
		return
	}
	switch target {
	case MacroPSGVol:
		if ch >= FMChanCount {
			v := int(val)
			if v < 0 {
				v = 0
			}
			if v > 15 {
				v = 15
			}
			tr.psgEnvVol = uint8(v)
			p.writePSGVolume(ch-FMChanCount, tr)
		}
	case MacroOp1TL, MacroOp2TL, MacroOp3TL, MacroOp4TL:
		if ch < FMChanCount {
			slotOff := [4]uint8{0, 8, 4, 12}[target-MacroOp1TL]
			part, chOff := fmPartOff(ch)
			tl := uint8(val) & 0x7F
			p.sink.YMWrite(part, 0x40+slotOff+chOff, tl)
		}
	case MacroModTL:
		if ch < FMChanCount && int(tr.patchID) < len(p.bank.FMPatches) {
			fp := p.bank.FMPatches[tr.patchID]
			part, chOff := fmPartOff(ch)
			for s := uint8(0); s < 4; s++ {
				if (fp.CarrierMask & (1 << s)) == 0 {
					tl := uint8(val) & 0x7F
					p.sink.YMWrite(part, 0x40+s*4+chOff, tl)
				}
			}
		}
	case MacroCarrier:
		if ch < FMChanCount {
			tr.vol = uint8(clampInt(127-int(val), 0, 127))
			p.writeFMVolume(ch, tr)
		}
	}
}

func (p *Player) canWrite(ch uint8, tr *trackState, isSFX bool) bool {
	if p.sink == nil {
		return false
	}
	if !isSFX && tr.stolenBySFX {
		return false
	}
	if !isSFX && !p.isChannelAudible(ch) {
		return false
	}
	return true
}

func fmPartOff(ch uint8) (part, chOff uint8) {
	if ch < 3 {
		return 0, ch
	}
	return 1, ch - 3
}

func (p *Player) applyFMPatch(ch uint8, tr *trackState) {
	if p.sink == nil || p.bank == nil || int(tr.patchID) >= len(p.bank.FMPatches) {
		return
	}
	fp := p.bank.FMPatches[tr.patchID]
	part, chOff := fmPartOff(ch)
	// Burst-write 28 YM2612 operator registers directly from pre-baked patch table.
	for row := uint8(0); row < 7; row++ {
		regBase := uint8(0x30) + row*0x10
		for s := uint8(0); s < 4; s++ {
			p.sink.YMWrite(part, regBase+s*4+chOff, fp.Regs[row*4+s])
		}
	}
	p.sink.YMWrite(part, 0xB0+chOff, fp.FBAlg)
	pan := tr.pan
	if pan == 0 {
		pan = fp.PanAMSPMS
	} else {
		pan = (pan & 0xC0) | (fp.PanAMSPMS & 0x3F)
	}
	p.sink.YMWrite(part, 0xB4+chOff, pan)
	if fp.DefaultMacro != 0xFF && tr.macroID == 0xFF {
		tr.macroID = fp.DefaultMacro
	}
	p.writeFMVolume(ch, tr)
}

func (p *Player) applyPSGPatch(ch uint8, tr *trackState, resetMacros bool) {
	if p.bank == nil || int(tr.patchID) >= len(p.bank.PSGPatches) {
		return
	}
	pp := p.bank.PSGPatches[tr.patchID]
	tr.macroID = pp.VolMacro
	tr.arpMacroID = pp.ArpMacro
	tr.pitchMacroID = pp.PitchMacro
	tr.psgNoiseMode = pp.NoiseMode
	tr.psgUseNoise = (pp.Flags & 1) != 0
	tr.psgLinkCh2 = (pp.Flags & 2) != 0
	if resetMacros {
		p.resetTrackMacros(tr)
	}
	if tr.psgUseNoise && p.sink != nil {
		p.sink.PSGWrite(0xE0 | (pp.NoiseMode & 0x07))
	}
}

func (p *Player) writeFMPan(ch uint8, pan uint8) {
	part, chOff := fmPartOff(ch)
	p.sink.YMWrite(part, 0xB4+chOff, pan)
}

func (p *Player) writeFMVolume(ch uint8, tr *trackState) {
	if p.sink == nil || p.bank == nil || int(tr.patchID) >= len(p.bank.FMPatches) {
		return
	}
	fp := p.bank.FMPatches[tr.patchID]
	part, chOff := fmPartOff(ch)
	effVol := clampInt(int(tr.vol)+int(tr.volOff)-int(p.fadeVol), 0, 127)
	atten := 127 - effVol
	for s := uint8(0); s < 4; s++ {
		if (fp.CarrierMask & (1 << s)) != 0 {
			tl := int(fp.Regs[4+s]&0x7F) + atten/2
			if tl > 127 {
				tl = 127
			}
			p.sink.YMWrite(part, 0x40+s*4+chOff, uint8(tl))
		}
	}
}

func (p *Player) writePSGVolume(psgCh uint8, tr *trackState) {
	if p.sink == nil || psgCh >= PSGChanCount {
		return
	}
	effVol := clampInt(int(tr.vol)+int(tr.volOff)-int(p.fadeVol), 0, 127)
	scaled := (effVol * int(tr.psgEnvVol)) / 127
	if scaled < 0 {
		scaled = 0
	}
	if scaled > 15 {
		scaled = 15
	}
	atten := uint8(15 - scaled)
	target := psgCh
	if tr.psgUseNoise {
		target = 3
	}
	p.sink.PSGWrite(0x90 | (target << 5) | atten)
}

func (p *Player) updateTrackVolume(ch uint8, tr *trackState, isSFX bool) {
	if !p.canWrite(ch, tr, isSFX) {
		return
	}
	if ch < FMChanCount {
		p.writeFMVolume(ch, tr)
	} else {
		p.writePSGVolume(ch-FMChanCount, tr)
	}
}

func (p *Player) writeTrackRawReg(ch uint8, tr *trackState, reg uint16, isSFX bool) {
	if !p.canWrite(ch, tr, isSFX) {
		return
	}
	if ch < FMChanCount {
		part, chOff := fmPartOff(ch)
		p.sink.YMWrite(part, 0xA4+chOff, uint8(reg>>8))
		p.sink.YMWrite(part, 0xA0+chOff, uint8(reg&0xFF))
		return
	}
	psgCh := ch - FMChanCount
	per := reg & 0x3FF
	if per == 0 {
		per = 1
	}
	if tr.psgUseNoise {
		p.sink.PSGWrite(0xE0 | (tr.psgNoiseMode & 0x07))
		if tr.psgLinkCh2 {
			p.sink.PSGWrite(0xC0 | uint8(per&0x0F))
			p.sink.PSGWrite(uint8((per >> 4) & 0x3F))
		}
		return
	}
	if psgCh > 2 {
		psgCh = 2
	}
	p.sink.PSGWrite(0x80 | (psgCh << 5) | uint8(per&0x0F))
	p.sink.PSGWrite(uint8((per >> 4) & 0x3F))
}

func (p *Player) writeTrackFreq(ch uint8, tr *trackState, hz float64, isSFX bool) {
	if !p.canWrite(ch, tr, isSFX) {
		return
	}
	if ch < FMChanCount {
		part, chOff := fmPartOff(ch)
		blk, fnum := FreqHzToYM2612(hz)
		p.sink.YMWrite(part, 0xA4+chOff, (blk<<3)|uint8((fnum>>8)&7))
		p.sink.YMWrite(part, 0xA0+chOff, uint8(fnum&0xFF))
		return
	}
	psgCh := ch - FMChanCount
	if tr.psgUseNoise {
		p.sink.PSGWrite(0xE0 | (tr.psgNoiseMode & 0x07))
		if tr.psgLinkCh2 {
			per := FreqHzToPSGPeriod(hz)
			p.sink.PSGWrite(0xC0 | uint8(per&0x0F))
			p.sink.PSGWrite(uint8((per >> 4) & 0x3F))
		}
		return
	}
	if psgCh > 2 {
		psgCh = 2
	}
	per := FreqHzToPSGPeriod(hz)
	p.sink.PSGWrite(0x80 | (psgCh << 5) | uint8(per&0x0F))
	p.sink.PSGWrite(uint8((per >> 4) & 0x3F))
}

func (p *Player) keyOnTrack(ch uint8, tr *trackState, isSFX bool) {
	tr.keyedOn = true
	if !p.canWrite(ch, tr, isSFX) {
		return
	}
	if ch < FMChanCount {
		keyCh := ch
		if ch >= 3 {
			keyCh = ch + 1
		}
		p.sink.YMWrite(0, 0x28, 0xF0|keyCh)
		return
	}
	p.writePSGVolume(ch-FMChanCount, tr)
}

func (p *Player) keyOffTrack(ch uint8, tr *trackState, isSFX bool) {
	tr.keyedOn = false
	if !p.canWrite(ch, tr, isSFX) {
		return
	}
	if ch < FMChanCount {
		p.fmKeyOff(ch)
	} else {
		p.psgSilenceChan(ch - FMChanCount)
		if tr.psgUseNoise {
			p.psgSilenceChan(3)
		}
	}
}

func (p *Player) fmKeyOff(ch uint8) {
	if p.sink == nil || ch >= FMChanCount {
		return
	}
	keyCh := ch
	if ch >= 3 {
		keyCh = ch + 1
	}
	p.sink.YMWrite(0, 0x28, keyCh)
}

func (p *Player) psgSilenceChan(psgCh uint8) {
	if p.sink == nil || psgCh >= PSGChanCount {
		return
	}
	p.sink.PSGWrite(0x90 | (psgCh << 5) | 0x0F)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
