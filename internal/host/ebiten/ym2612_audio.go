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
	"io"
	"math"
	"sync"
)

const (
	ymClockHz          = 53693175.0 / 7.0
	ymNativeRate       = ymClockHz / 144.0
	ymChannels         = 6
	ymOperators        = 4
	ymSinSize          = 1024
	ymPhaseBits        = 20
	ymPhaseMask        = (1 << ymPhaseBits) - 1
	ymMaxAtten         = 1023
	ymMasterGain       = 0.16
	ymDACGain          = 0.85
	ymLPCutoffHz       = 5600.0
	ymHPCutoffHz       = 20.0
	ymKeyOnRampSamples = 8
	mixerSoftKnee      = 0.80
	mixerSoftRange     = 0.16

	mixerRingCapFrames       = 24
	mixerMaxQueuedFrames     = 12
	mixerDriftHighFrames     = 7
	mixerDriftLowFrames      = 2
	mixerDriftFastRate       = 1.004
	mixerDriftSlowRate       = 0.996
	mixerOverflowFadeSamples = 64
	mixerFrameYMCycles       = 127841 // 60 Hz NTSC frame YM2612 master clock cycles (53,693,175 / 7 / 60)
	mixerSubFrameSamples     = 64     // fallback sub-frame slice (~1.45 ms at 44.1 kHz) when NextEventCycles is nil
)

type ymEGState uint8

const (
	ymEGOff ymEGState = iota
	ymEGAttack
	ymEGDecay1
	ymEGDecay2
	ymEGRelease
)

// YMOperator holds the 7 YM2612 operator register fields in logical Op1..Op4 order.
type YMOperator struct {
	DT  uint8
	MUL uint8
	TL  uint8
	RS  uint8
	AR  uint8
	AM  uint8
	D1R uint8
	D2R uint8
	D1L uint8
	RR  uint8
	SSG uint8
}

// YMPatch holds a complete 4-operator YM2612 voice configuration.
type YMPatch struct {
	ALG uint8
	FB  uint8
	PAN uint8
	Ops [4]YMOperator
}

var ymSinTab = func() [ymSinSize]float64 {
	var tab [ymSinSize]float64
	for i := 0; i < ymSinSize; i++ {
		tab[i] = math.Sin(2.0 * math.Pi * float64(i) / float64(ymSinSize))
	}
	return tab
}()

var ymAttenTab = func() [ymMaxAtten + 1]float64 {
	var tab [ymMaxAtten + 1]float64
	for i := 0; i < ymMaxAtten; i++ {
		tab[i] = math.Pow(2.0, -float64(i)/64.0)
	}
	tab[ymMaxAtten] = 0.0
	return tab
}()

var ymFnumNoteBits = [16]uint8{
	0, 0, 0, 0, 0, 0, 0, 1,
	2, 3, 3, 3, 3, 3, 3, 3,
}

var ymDetuneTab = [4][32]int32{
	{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
	{0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 3, 3, 3, 4, 4, 4, 5, 5, 6, 6, 7, 8, 8, 8, 8},
	{1, 1, 1, 1, 2, 2, 2, 2, 2, 3, 3, 3, 4, 4, 4, 5, 5, 6, 6, 7, 8, 8, 9, 10, 11, 12, 13, 14, 16, 16, 16, 16},
	{2, 2, 2, 2, 2, 3, 3, 3, 4, 4, 4, 5, 5, 6, 6, 7, 8, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 20, 22, 22, 22, 22},
}

var ymEGIncPatterns = [4][8]uint8{
	{0, 1, 0, 1, 0, 1, 0, 1},
	{0, 1, 0, 1, 1, 1, 0, 1},
	{0, 1, 1, 1, 0, 1, 1, 1},
	{0, 1, 1, 1, 1, 1, 1, 1},
}

// ymEGIncHighPatterns encodes exact OPN2 silicon increments for rateQ == 12 (rates 48..51);
// rateQ == 13 and rateQ == 14 shift left by 1 and 2 respectively, and rateQ == 15 is constant 8.
var ymEGIncHighPatterns = [4][8]uint8{
	{1, 1, 1, 1, 1, 1, 1, 1},
	{1, 1, 1, 2, 1, 1, 1, 2},
	{1, 2, 1, 2, 1, 2, 1, 2},
	{1, 2, 2, 2, 1, 2, 2, 2},
}

var ymLFODividers = [8]uint16{108, 77, 71, 67, 62, 44, 8, 5}

var ymPMTable = [8][8]uint8{
	{0, 0, 0, 0, 0, 0, 0, 0},
	{0, 0, 0, 0, 4, 4, 4, 4},
	{0, 0, 0, 4, 4, 4, 8, 8},
	{0, 0, 4, 4, 8, 8, 12, 12},
	{0, 0, 4, 8, 8, 8, 12, 16},
	{0, 0, 8, 12, 16, 16, 20, 24},
	{0, 0, 16, 24, 32, 32, 40, 48},
	{0, 0, 32, 48, 64, 64, 80, 96},
}

type ymOpRuntime struct {
	params   YMOperator
	phase    uint32
	envState ymEGState
	envLevel uint16
	keyOn    bool
	ssgInv   bool
	ssgHold  bool
}

type ymChRuntime struct {
	alg      uint8
	fb       uint8
	pan      uint8
	block    uint8
	fnum     uint16
	keyCode  uint8
	ops      [4]ymOpRuntime
	op1Prev0 float64
	op1Prev1 float64
	lastOut  float64
	rampFrom float64
	rampRem  uint8
}

// YM2612Synth emulates the Sega Mega Drive 6-channel 4-operator YM2612 FM synthesizer in pure Go.
type YM2612Synth struct {
	mu              sync.Mutex
	sampleRate      float64
	samplesPerFrame int
	stepRatio       float64
	stepFrac        float64

	ch              [ymChannels]ymChRuntime
	blockLatch      [ymChannels]uint8
	writeCount      uint32
	dacEnabled      bool
	dacSample       uint8
	dacFloatEnabled bool
	dacFloat        float64

	egDiv   uint8
	egClock uint32

	lfoEnabled bool
	lfoFreq    uint8
	lfoDiv     uint16
	lfoStep    uint8

	ch3Special   bool
	ch3OpBlock   [4]uint8
	ch3OpFnum    [4]uint16
	ch3OpKeyCode [4]uint8
	ch3OpLatch   [4]uint8

	curL, curR   float64
	prevL, prevR float64

	lpAlpha float64
	lpL1    float64
	lpL2    float64
	lpR1    float64
	lpR2    float64
	hpAlpha float64
	hpPrevL float64
	hpPrevR float64
	hpL     float64
	hpR     float64

	attachedMixer *AudioMixer
}

// AttachedMixer returns the AudioMixer most recently bound to this synthesizer by NewAudioMixer, or nil.
func (s *YM2612Synth) AttachedMixer() *AudioMixer {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	m := s.attachedMixer
	s.mu.Unlock()
	return m
}

// NewYM2612Synth constructs a silenced 6-channel YM2612 FM synthesizer at sampleRate Hz.
func NewYM2612Synth(sampleRate int) *YM2612Synth {
	if sampleRate <= 0 {
		sampleRate = psgDefaultSR
	}
	samplesPerFrame := sampleRate / psgFrameRate
	if samplesPerFrame < 1 {
		samplesPerFrame = 1
	}
	dt := 1.0 / float64(sampleRate)
	lpRC := 1.0 / (2.0 * math.Pi * ymLPCutoffHz)
	hpRC := 1.0 / (2.0 * math.Pi * ymHPCutoffHz)

	s := &YM2612Synth{
		sampleRate:      float64(sampleRate),
		samplesPerFrame: samplesPerFrame,
		stepRatio:       ymNativeRate / float64(sampleRate),
		lpAlpha:         dt / (lpRC + dt),
		hpAlpha:         hpRC / (hpRC + dt),
	}
	s.Silence()
	return s
}

// Silence keys off all 6 channels, disables Channel 6 DAC, sets maximum TL attenuation (127), and mutes stereo pan.
func (s *YM2612Synth) Silence() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	s.dacEnabled = false
	s.dacSample = 0x80
	s.dacFloatEnabled = false
	s.dacFloat = 0
	s.lfoEnabled = false
	s.lfoFreq = 0
	s.lfoDiv = 0
	s.lfoStep = 0
	s.ch3Special = false
	s.ch3OpBlock = [4]uint8{}
	s.ch3OpFnum = [4]uint16{}
	s.ch3OpKeyCode = [4]uint8{}
	s.ch3OpLatch = [4]uint8{}
	for c := 0; c < ymChannels; c++ {
		s.ch[c].pan = 0x00
		s.ch[c].op1Prev0 = 0
		s.ch[c].op1Prev1 = 0
		s.ch[c].lastOut = 0
		s.ch[c].rampFrom = 0
		s.ch[c].rampRem = 0
		for op := 0; op < ymOperators; op++ {
			o := &s.ch[c].ops[op]
			o.keyOn = false
			o.envState = ymEGOff
			o.envLevel = ymMaxAtten
			o.params.TL = 0x7F
			o.params.RR = 0x0F
			o.ssgInv = false
			o.ssgHold = false
		}
	}
}

// WriteCount returns the total number of register/voice updates applied to this synthesizer.
func (s *YM2612Synth) WriteCount() uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeCount
}

// SetPatch configures algorithm, feedback, pan, and all 4 operators on channel ch (0..5).
func (s *YM2612Synth) SetPatch(ch uint8, patch YMPatch) {
	if ch >= ymChannels {
		panic("ym2612: channel must be 0..5")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	c := &s.ch[ch]
	c.alg = patch.ALG & 0x07
	c.fb = patch.FB & 0x07
	c.pan = patch.PAN
	for op := 0; op < ymOperators; op++ {
		p := patch.Ops[op]
		p.DT &= 0x07
		p.MUL &= 0x0F
		p.TL &= 0x7F
		p.RS &= 0x03
		p.AR &= 0x1F
		p.AM &= 0x01
		p.D1R &= 0x1F
		p.D2R &= 0x1F
		p.D1L &= 0x0F
		p.RR &= 0x0F
		p.SSG &= 0x0F
		c.ops[op].params = p
	}
}

// SetFreq sets the 3-bit octave block (0..7) and 11-bit fnum (0..2047) on channel ch (0..5).
func (s *YM2612Synth) SetFreq(ch uint8, block uint8, fnum uint16) {
	if ch >= ymChannels {
		panic("ym2612: channel must be 0..5")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	c := &s.ch[ch]
	c.block = block & 0x07
	c.fnum = fnum & 0x07FF
	c.keyCode = (c.block << 2) | ymFnumNoteBits[(c.fnum>>7)&0x0F]
	if ch == 2 {
		s.ch3OpBlock[3] = c.block
		s.ch3OpFnum[3] = c.fnum
		s.ch3OpKeyCode[3] = c.keyCode
	}
}

// SetLFO enables or disables the hardware LFO and sets its frequency index (0..7).
func (s *YM2612Synth) SetLFO(enable bool, freq uint8) {
	if freq > 7 {
		panic("ym2612: LFO freq must be 0..7")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	s.setLFOLocked(enable, freq)
}

func (s *YM2612Synth) setLFOLocked(enable bool, freq uint8) {
	s.lfoEnabled = enable
	s.lfoFreq = freq & 0x07
	if !enable {
		s.lfoDiv = 0
		s.lfoStep = 0
	}
}

// SetCh3Mode enables or disables Channel 3 Special Mode (per-operator frequencies).
func (s *YM2612Synth) SetCh3Mode(special bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	s.ch3Special = special
}

// SetCh3OpFreq sets 3-bit octave block (0..7) and 11-bit fnum (0..2047) for operator op (0..3) in Ch3 Special Mode.
func (s *YM2612Synth) SetCh3OpFreq(op uint8, block uint8, fnum uint16) {
	if op >= ymOperators {
		panic("ym2612: operator must be 0..3")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	s.setCh3OpFreqLocked(op, block, fnum)
}

func (s *YM2612Synth) setCh3OpFreqLocked(op uint8, block uint8, fnum uint16) {
	b := block & 0x07
	f := fnum & 0x07FF
	kc := (b << 2) | ymFnumNoteBits[(f>>7)&0x0F]
	s.ch3OpBlock[op] = b
	s.ch3OpFnum[op] = f
	s.ch3OpKeyCode[op] = kc
	if op == 3 {
		s.ch[2].block = b
		s.ch[2].fnum = f
		s.ch[2].keyCode = kc
	}
}

// KeyMask sets per-operator key-on bits (Op1..Op4 = bits 0..3 of opMask) on channel ch (0..5).
func (s *YM2612Synth) KeyMask(ch uint8, opMask uint8) {
	if ch >= ymChannels {
		panic("ym2612: channel must be 0..5")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	s.setKeyMaskLocked(ch, opMask&0x0F)
}

// SetOpTL updates Total Level attenuation (0..127) for operator op (0..3) on channel ch (0..5).
func (s *YM2612Synth) SetOpTL(ch uint8, op uint8, tl uint8) {
	if ch >= ymChannels || op >= ymOperators {
		panic("ym2612: channel or operator out of range")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	s.ch[ch].ops[op].params.TL = tl & 0x7F
}

// SetPan updates register 0xB4 (LR pan + AMS/PMS) for channel ch (0..5).
func (s *YM2612Synth) SetPan(ch uint8, pan uint8) {
	if ch >= ymChannels {
		panic("ym2612: channel must be 0..5")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	s.ch[ch].pan = pan
}

// KeyOn triggers key-on for all 4 operators on channel ch (0..5).
func (s *YM2612Synth) KeyOn(ch uint8) {
	if ch >= ymChannels {
		panic("ym2612: channel must be 0..5")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	s.setKeyMaskLocked(ch, 0x0F)
}

// KeyOff triggers key-off for all 4 operators on channel ch (0..5).
func (s *YM2612Synth) KeyOff(ch uint8) {
	if ch >= ymChannels {
		panic("ym2612: channel must be 0..5")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++
	s.setKeyMaskLocked(ch, 0x00)
}

func (s *YM2612Synth) opKeyCodeLocked(ch, op int) uint8 {
	if ch == 2 && s.ch3Special {
		return s.ch3OpKeyCode[op]
	}
	return s.ch[ch].keyCode
}

func (s *YM2612Synth) setKeyMaskLocked(ch uint8, opMask uint8) {
	c := &s.ch[ch]
	keyedOn := false
	for op := 0; op < ymOperators; op++ {
		o := &c.ops[op]
		wantOn := (opMask & (1 << uint(op))) != 0
		if wantOn && !o.keyOn {
			o.keyOn = true
			o.phase = 0
			o.ssgInv = (o.params.SSG & 0x04) != 0
			o.ssgHold = false
			keyedOn = true
			if op == 0 {
				c.op1Prev0 = 0
				c.op1Prev1 = 0
			}
			ksr := int(s.opKeyCodeLocked(int(ch), op)) >> (3 - int(o.params.RS))
			arRate := 0
			if o.params.AR > 0 {
				arRate = int(o.params.AR)*2 + ksr
				if arRate > 63 {
					arRate = 63
				}
			}
			if arRate >= 62 {
				o.envLevel = 0
				o.envState = ymEGDecay1
			} else {
				o.envState = ymEGAttack
			}
		} else if !wantOn && o.keyOn {
			o.keyOn = false
			if (o.params.SSG & 0x08) != 0 {
				if o.ssgHold {
					if o.ssgInv {
						o.envLevel = 0
					} else {
						o.envLevel = ymMaxAtten
					}
				} else if o.ssgInv && o.envLevel < 512 {
					o.envLevel = 512 - o.envLevel
				}
				o.ssgInv = false
			}
			o.ssgHold = false
			if o.envState != ymEGOff {
				o.envState = ymEGRelease
			}
		}
	}
	if keyedOn {
		c.rampFrom = c.lastOut
		c.rampRem = ymKeyOnRampSamples
	}
}

func hwSlotToLogicalOp(slotReg uint8) uint8 {
	switch (slotReg >> 2) & 0x03 {
	case 0:
		return 0 // +0x00 -> Op1
	case 1:
		return 2 // +0x04 -> Op3
	case 2:
		return 1 // +0x08 -> Op2
	default:
		return 3 // +0x0C -> Op4
	}
}

// WriteReg writes one raw YM2612 register/value pair on Part 1 (part=0) or Part 2 (part=1).
func (s *YM2612Synth) WriteReg(part uint8, regAddr uint8, val uint8) {
	if part > 1 {
		panic("ym2612: part must be 0 or 1")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writeCount++

	if part == 0 && regAddr == 0x22 {
		s.setLFOLocked((val&0x08) != 0, val&0x07)
		return
	}
	if part == 0 && regAddr == 0x27 {
		s.ch3Special = (val & 0xC0) != 0
		return
	}

	if part == 0 && regAddr == 0x28 {
		hwCh := val & 0x07
		var ch uint8
		switch hwCh {
		case 0, 1, 2:
			ch = hwCh
		case 4, 5, 6:
			ch = hwCh - 1
		default:
			return
		}
		// Map hardware slot key bits [S4 S3 S2 S1] (bits 7..4) to logical Op1..Op4.
		// Hardware bit 4 (0x10)=Op1, bit 5 (0x20)=Op2, bit 6 (0x40)=Op3, bit 7 (0x80)=Op4.
		logicalMask := (val >> 4) & 0x0F
		s.setKeyMaskLocked(ch, logicalMask)
		return
	}

	if part == 0 && regAddr == 0x2A {
		s.dacFloatEnabled = false
		s.dacSample = val
		return
	}
	if part == 0 && regAddr == 0x2B {
		enabled := (val & 0x80) != 0
		if enabled != s.dacEnabled {
			s.dacEnabled = enabled
			c := &s.ch[5]
			c.rampFrom = c.lastOut
			c.rampRem = ymKeyOnRampSamples
		}
		return
	}

	if regAddr < 0x30 {
		return
	}

	if part == 0 && regAddr >= 0xA8 && regAddr <= 0xAE {
		switch regAddr {
		case 0xAD:
			s.ch3OpLatch[0] = val
		case 0xA9:
			hi := s.ch3OpLatch[0]
			s.setCh3OpFreqLocked(0, (hi>>3)&0x07, (uint16(hi&0x07)<<8)|uint16(val))
		case 0xAE:
			s.ch3OpLatch[1] = val
		case 0xAA:
			hi := s.ch3OpLatch[1]
			s.setCh3OpFreqLocked(1, (hi>>3)&0x07, (uint16(hi&0x07)<<8)|uint16(val))
		case 0xAC:
			s.ch3OpLatch[2] = val
		case 0xA8:
			hi := s.ch3OpLatch[2]
			s.setCh3OpFreqLocked(2, (hi>>3)&0x07, (uint16(hi&0x07)<<8)|uint16(val))
		}
		return
	}

	chOff := regAddr & 0x03
	if chOff == 3 {
		return
	}
	ch := part*3 + chOff
	c := &s.ch[ch]

	if regAddr >= 0x30 && regAddr < 0xA0 {
		op := hwSlotToLogicalOp(regAddr)
		p := &c.ops[op].params
		switch regAddr & 0xF0 {
		case 0x30:
			p.DT = (val >> 4) & 0x07
			p.MUL = val & 0x0F
		case 0x40:
			p.TL = val & 0x7F
		case 0x50:
			p.RS = (val >> 6) & 0x03
			p.AR = val & 0x1F
		case 0x60:
			p.AM = (val >> 7) & 0x01
			p.D1R = val & 0x1F
		case 0x70:
			p.D2R = val & 0x1F
		case 0x80:
			p.D1L = (val >> 4) & 0x0F
			p.RR = val & 0x0F
		case 0x90:
			p.SSG = val & 0x0F
		}
		return
	}

	switch regAddr & 0xFC {
	case 0xA4:
		s.blockLatch[ch] = val
		if ch == 2 {
			s.ch3OpLatch[3] = val
		}
	case 0xA0:
		hi := s.blockLatch[ch]
		c.block = (hi >> 3) & 0x07
		c.fnum = (uint16(hi&0x07) << 8) | uint16(val)
		c.keyCode = (c.block << 2) | ymFnumNoteBits[(c.fnum>>7)&0x0F]
		if ch == 2 {
			s.ch3OpBlock[3] = c.block
			s.ch3OpFnum[3] = c.fnum
			s.ch3OpKeyCode[3] = c.keyCode
		}
	case 0xB0:
		c.fb = (val >> 3) & 0x07
		c.alg = val & 0x07
	case 0xB4:
		c.pan = val
	}
}

func (s *YM2612Synth) writeDACEnableLocked(enabled bool) {
	if enabled != s.dacEnabled {
		s.dacEnabled = enabled
		c := &s.ch[5]
		c.rampFrom = c.lastOut
		c.rampRem = ymKeyOnRampSamples
	}
}

func (s *YM2612Synth) writeDACFloatLocked(v float64) {
	if v > 1.0 {
		v = 1.0
	} else if v < -1.0 {
		v = -1.0
	}
	s.dacFloatEnabled = true
	s.dacFloat = v
}

func ymEGIncrement(rate6 int, egClock uint32) uint16 {
	if rate6 <= 0 {
		return 0
	}
	if rate6 > 63 {
		rate6 = 63
	}
	rateQ := rate6 >> 2
	rateR := rate6 & 3
	if rateQ == 0 {
		if rate6 < 2 {
			return 0
		}
		rateR = 0
	}
	if rateQ < 12 {
		shift := uint(11 - rateQ)
		if (egClock & ((1 << shift) - 1)) != 0 {
			return 0
		}
		step := (egClock >> shift) & 7
		return uint16(ymEGIncPatterns[rateR][step])
	}
	step := egClock & 7
	switch rateQ {
	case 12:
		return uint16(ymEGIncHighPatterns[rateR][step])
	case 13:
		return uint16(ymEGIncHighPatterns[rateR][step]) << 1
	case 14:
		return uint16(ymEGIncHighPatterns[rateR][step]) << 2
	default:
		return 8
	}
}

func handleSSGEnd(o *ymOpRuntime) {
	if (o.params.SSG & 0x01) != 0 {
		if !o.ssgHold {
			o.ssgHold = true
			if (o.params.SSG & 0x02) != 0 {
				o.ssgInv = !o.ssgInv
			}
		}
		o.envLevel = 512
		return
	}
	if (o.params.SSG & 0x02) != 0 {
		o.ssgInv = !o.ssgInv
	}
	o.envLevel = 0
	o.envState = ymEGDecay1
}

func (s *YM2612Synth) stepEnvelopeLocked() {
	s.egClock++
	for ch := 0; ch < ymChannels; ch++ {
		c := &s.ch[ch]
		for op := 0; op < ymOperators; op++ {
			o := &c.ops[op]
			if o.envState == ymEGOff {
				continue
			}
			ksr := int(s.opKeyCodeLocked(ch, op)) >> (3 - int(o.params.RS))
			ssgEnabled := (o.params.SSG & 0x08) != 0
			switch o.envState {
			case ymEGAttack:
				if o.params.AR == 0 {
					continue
				}
				rate6 := int(o.params.AR)*2 + ksr
				if rate6 >= 62 {
					o.envLevel = 0
					o.envState = ymEGDecay1
					continue
				}
				inc := int32(ymEGIncrement(rate6, s.egClock))
				if inc > 0 {
					delta := ((^int32(o.envLevel)) * inc) >> 4
					if delta >= 0 {
						delta = -1
					}
					next := int32(o.envLevel) + delta
					if next <= 0 {
						o.envLevel = 0
						o.envState = ymEGDecay1
					} else {
						o.envLevel = uint16(next)
					}
				}
			case ymEGDecay1:
				if ssgEnabled {
					if o.ssgHold {
						continue
					}
					if o.envLevel >= 512 {
						handleSSGEnd(o)
						continue
					}
				}
				sustain := uint16(o.params.D1L) << 5
				if o.params.D1L == 15 {
					sustain = 31 << 5
				}
				if o.envLevel >= sustain {
					o.envState = ymEGDecay2
					continue
				}
				if o.params.D1R == 0 {
					continue
				}
				rate6 := int(o.params.D1R)*2 + ksr
				inc := ymEGIncrement(rate6, s.egClock)
				if ssgEnabled {
					inc <<= 2
				}
				next := o.envLevel + inc
				if ssgEnabled && next >= 512 {
					handleSSGEnd(o)
					continue
				}
				if next >= sustain {
					o.envLevel = sustain
					o.envState = ymEGDecay2
				} else {
					o.envLevel = next
				}
			case ymEGDecay2:
				if ssgEnabled {
					if o.ssgHold {
						continue
					}
					if o.envLevel >= 512 {
						handleSSGEnd(o)
						continue
					}
				}
				if o.params.D2R == 0 {
					continue
				}
				rate6 := int(o.params.D2R)*2 + ksr
				inc := ymEGIncrement(rate6, s.egClock)
				if ssgEnabled {
					inc <<= 2
				}
				next := o.envLevel + inc
				if ssgEnabled && next >= 512 {
					handleSSGEnd(o)
					continue
				}
				if next >= ymMaxAtten {
					o.envLevel = ymMaxAtten
				} else {
					o.envLevel = next
				}
			case ymEGRelease:
				rate5 := int(o.params.RR)*2 + 1
				rate6 := rate5*2 + ksr
				inc := ymEGIncrement(rate6, s.egClock)
				next := o.envLevel + inc
				if next >= ymMaxAtten {
					o.envLevel = ymMaxAtten
					o.envState = ymEGOff
				} else {
					o.envLevel = next
				}
			}
		}
	}
}

func evalOperator(o *ymOpRuntime, keyCode uint8, block uint8, fnum uint16, chAM uint16, pms uint8, lfoEnabled bool, lfoStep uint8, modCycles float64) float64 {
	fnum2 := int32(fnum) << 1
	if lfoEnabled && pms > 0 {
		pmStep := (lfoStep >> 2) & 0x1F
		qStep := pmStep & 0x07
		if (pmStep & 0x08) != 0 {
			qStep = 7 - qStep
		}
		pmBase := int32(ymPMTable[pms&0x07][qStep])
		var pmDelta int32
		fnumHi := (fnum >> 4) & 0x7F
		for b := uint(0); b < 7; b++ {
			if (fnumHi & (1 << b)) != 0 {
				pmDelta += pmBase >> (6 - b)
			}
		}
		if (pmStep & 0x10) != 0 {
			pmDelta = -pmDelta
		}
		fnum2 += pmDelta
		if fnum2 < 0 {
			fnum2 = 0
		}
	}
	baseStep := (uint32(fnum2) << block) >> 2
	dtVal := ymDetuneTab[o.params.DT&0x03][keyCode&0x1F]
	detuned := int32(baseStep)
	if (o.params.DT & 0x04) != 0 {
		detuned -= dtVal
	} else {
		detuned += dtVal
	}
	if detuned < 0 {
		detuned = 0
	}
	var step uint32
	if o.params.MUL == 0 {
		step = uint32(detuned) >> 1
	} else {
		step = uint32(detuned) * uint32(o.params.MUL)
	}
	o.phase = (o.phase + step) & ymPhaseMask

	env := o.envLevel
	if (o.params.SSG & 0x08) != 0 {
		if o.ssgHold {
			if o.ssgInv {
				env = 0
			} else {
				env = ymMaxAtten
			}
		} else if o.ssgInv && env < 512 {
			env = 512 - env
		}
	}
	am := 0
	if lfoEnabled && o.params.AM != 0 {
		am = int(chAM)
	}
	totalAtten := int(env) + (int(o.params.TL&0x7F) << 3) + am
	if totalAtten >= ymMaxAtten {
		return 0.0
	}
	amp := ymAttenTab[totalAtten]
	if amp == 0.0 {
		return 0.0
	}
	modSteps := int32(math.Round(modCycles * float64(ymSinSize)))
	sinIdx := uint32(int32(o.phase>>10)+modSteps) & (ymSinSize - 1)
	return ymSinTab[sinIdx] * amp
}

func (s *YM2612Synth) stepNativeSampleLocked() (float64, float64) {
	s.egDiv++
	if s.egDiv >= 3 {
		s.egDiv = 0
		s.stepEnvelopeLocked()
	}

	var amBase uint16
	if s.lfoEnabled {
		s.lfoDiv++
		if s.lfoDiv >= ymLFODividers[s.lfoFreq&0x07] {
			s.lfoDiv = 0
			s.lfoStep = (s.lfoStep + 1) & 0x7F
		}
		if s.lfoStep < 64 {
			amBase = uint16(s.lfoStep) << 1
		} else {
			amBase = uint16(127-s.lfoStep) << 1
		}
	}

	var outL, outR float64
	for ch := 0; ch < ymChannels; ch++ {
		c := &s.ch[ch]
		if ch == 5 && s.dacEnabled {
			var dacNorm float64
			if s.dacFloatEnabled {
				dacNorm = s.dacFloat
			} else {
				dacNorm = (float64(s.dacSample) - 128.0) / 128.0
			}
			chOut := dacNorm * ymDACGain
			if c.rampRem > 0 {
				step := ymKeyOnRampSamples - c.rampRem + 1
				alpha := float64(step) / float64(ymKeyOnRampSamples)
				chOut = c.rampFrom*(1.0-alpha) + chOut*alpha
				c.rampRem--
			}
			c.lastOut = chOut
			chOut *= ymMasterGain
			pan := c.pan
			if (pan & 0x80) != 0 {
				outL += chOut
			}
			if (pan & 0x40) != 0 {
				outR += chOut
			}
			continue
		}

		var opKeyCode [4]uint8
		var opBlock [4]uint8
		var opFnum [4]uint16
		if ch == 2 && s.ch3Special {
			opKeyCode = s.ch3OpKeyCode
			opBlock = s.ch3OpBlock
			opFnum = s.ch3OpFnum
		} else {
			for op := 0; op < ymOperators; op++ {
				opKeyCode[op] = c.keyCode
				opBlock[op] = c.block
				opFnum[op] = c.fnum
			}
		}

		if opFnum[0] == 0 && opBlock[0] == 0 &&
			opFnum[1] == 0 && opBlock[1] == 0 &&
			opFnum[2] == 0 && opBlock[2] == 0 &&
			opFnum[3] == 0 && opBlock[3] == 0 {
			// Advance only if operators are active; silent idle channels skip work cleanly.
			active := false
			for op := 0; op < ymOperators; op++ {
				if c.ops[op].envState != ymEGOff {
					active = true
					break
				}
			}
			if !active {
				c.lastOut = 0
				continue
			}
		}

		var chAM uint16
		if s.lfoEnabled {
			switch (c.pan >> 4) & 0x03 {
			case 1:
				chAM = amBase >> 3
			case 2:
				chAM = amBase >> 1
			case 3:
				chAM = amBase
			}
		}
		pms := c.pan & 0x07

		// Op1 with self-feedback.
		var fbCycles float64
		if c.fb > 0 {
			fbAvg := 0.5 * (c.op1Prev0 + c.op1Prev1)
			fbCycles = fbAvg * (1.0 / float64(uint32(1)<<(7-c.fb)))
		}
		o1 := evalOperator(&c.ops[0], opKeyCode[0], opBlock[0], opFnum[0], chAM, pms, s.lfoEnabled, s.lfoStep, fbCycles)
		c.op1Prev1 = c.op1Prev0
		c.op1Prev0 = o1

		var chOut float64
		switch c.alg {
		case 0:
			o2 := evalOperator(&c.ops[1], opKeyCode[1], opBlock[1], opFnum[1], chAM, pms, s.lfoEnabled, s.lfoStep, o1*2.0)
			o3 := evalOperator(&c.ops[2], opKeyCode[2], opBlock[2], opFnum[2], chAM, pms, s.lfoEnabled, s.lfoStep, o2*2.0)
			chOut = evalOperator(&c.ops[3], opKeyCode[3], opBlock[3], opFnum[3], chAM, pms, s.lfoEnabled, s.lfoStep, o3*2.0)
		case 1:
			o2 := evalOperator(&c.ops[1], opKeyCode[1], opBlock[1], opFnum[1], chAM, pms, s.lfoEnabled, s.lfoStep, 0)
			o3 := evalOperator(&c.ops[2], opKeyCode[2], opBlock[2], opFnum[2], chAM, pms, s.lfoEnabled, s.lfoStep, (o1+o2)*2.0)
			chOut = evalOperator(&c.ops[3], opKeyCode[3], opBlock[3], opFnum[3], chAM, pms, s.lfoEnabled, s.lfoStep, o3*2.0)
		case 2:
			o2 := evalOperator(&c.ops[1], opKeyCode[1], opBlock[1], opFnum[1], chAM, pms, s.lfoEnabled, s.lfoStep, 0)
			o3 := evalOperator(&c.ops[2], opKeyCode[2], opBlock[2], opFnum[2], chAM, pms, s.lfoEnabled, s.lfoStep, o2*2.0)
			chOut = evalOperator(&c.ops[3], opKeyCode[3], opBlock[3], opFnum[3], chAM, pms, s.lfoEnabled, s.lfoStep, (o1+o3)*2.0)
		case 3:
			o2 := evalOperator(&c.ops[1], opKeyCode[1], opBlock[1], opFnum[1], chAM, pms, s.lfoEnabled, s.lfoStep, o1*2.0)
			o3 := evalOperator(&c.ops[2], opKeyCode[2], opBlock[2], opFnum[2], chAM, pms, s.lfoEnabled, s.lfoStep, 0)
			chOut = evalOperator(&c.ops[3], opKeyCode[3], opBlock[3], opFnum[3], chAM, pms, s.lfoEnabled, s.lfoStep, (o2+o3)*2.0)
		case 4:
			o2 := evalOperator(&c.ops[1], opKeyCode[1], opBlock[1], opFnum[1], chAM, pms, s.lfoEnabled, s.lfoStep, o1*2.0)
			o3 := evalOperator(&c.ops[2], opKeyCode[2], opBlock[2], opFnum[2], chAM, pms, s.lfoEnabled, s.lfoStep, 0)
			o4 := evalOperator(&c.ops[3], opKeyCode[3], opBlock[3], opFnum[3], chAM, pms, s.lfoEnabled, s.lfoStep, o3*2.0)
			chOut = o2 + o4
		case 5:
			o2 := evalOperator(&c.ops[1], opKeyCode[1], opBlock[1], opFnum[1], chAM, pms, s.lfoEnabled, s.lfoStep, o1*2.0)
			o3 := evalOperator(&c.ops[2], opKeyCode[2], opBlock[2], opFnum[2], chAM, pms, s.lfoEnabled, s.lfoStep, o1*2.0)
			o4 := evalOperator(&c.ops[3], opKeyCode[3], opBlock[3], opFnum[3], chAM, pms, s.lfoEnabled, s.lfoStep, o1*2.0)
			chOut = o2 + o3 + o4
		case 6:
			o2 := evalOperator(&c.ops[1], opKeyCode[1], opBlock[1], opFnum[1], chAM, pms, s.lfoEnabled, s.lfoStep, o1*2.0)
			o3 := evalOperator(&c.ops[2], opKeyCode[2], opBlock[2], opFnum[2], chAM, pms, s.lfoEnabled, s.lfoStep, 0)
			o4 := evalOperator(&c.ops[3], opKeyCode[3], opBlock[3], opFnum[3], chAM, pms, s.lfoEnabled, s.lfoStep, 0)
			chOut = o2 + o3 + o4
		case 7:
			o2 := evalOperator(&c.ops[1], opKeyCode[1], opBlock[1], opFnum[1], chAM, pms, s.lfoEnabled, s.lfoStep, 0)
			o3 := evalOperator(&c.ops[2], opKeyCode[2], opBlock[2], opFnum[2], chAM, pms, s.lfoEnabled, s.lfoStep, 0)
			o4 := evalOperator(&c.ops[3], opKeyCode[3], opBlock[3], opFnum[3], chAM, pms, s.lfoEnabled, s.lfoStep, 0)
			chOut = o1 + o2 + o3 + o4
		}

		if c.rampRem > 0 {
			step := ymKeyOnRampSamples - c.rampRem + 1
			alpha := float64(step) / float64(ymKeyOnRampSamples)
			chOut = c.rampFrom*(1.0-alpha) + chOut*alpha
			c.rampRem--
		}
		c.lastOut = chOut

		chOut *= ymMasterGain
		if (c.pan & 0x80) != 0 {
			outL += chOut
		}
		if (c.pan & 0x40) != 0 {
			outR += chOut
		}
	}
	return outL, outR
}

func (s *YM2612Synth) filterChannel(x float64, lp1, lp2, hpPrev, hp *float64) float64 {
	*lp1 += s.lpAlpha * (x - *lp1)
	if math.Abs(*lp1) < 1e-12 {
		*lp1 = 0
	}
	*lp2 += s.lpAlpha * (*lp1 - *lp2)
	if math.Abs(*lp2) < 1e-12 {
		*lp2 = 0
	}
	hpOut := s.hpAlpha * (*hp + *lp2 - *hpPrev)
	*hpPrev = *lp2
	if math.Abs(hpOut) < 1e-12 {
		hpOut = 0
	}
	*hp = hpOut
	return hpOut
}

func (s *YM2612Synth) stepStereoF32Locked() (float32, float32) {
	s.stepFrac += s.stepRatio
	for s.stepFrac >= 1.0 {
		s.stepFrac -= 1.0
		s.prevL, s.prevR = s.curL, s.curR
		s.curL, s.curR = s.stepNativeSampleLocked()
	}
	rawL := s.prevL + (s.curL-s.prevL)*s.stepFrac
	rawR := s.prevR + (s.curR-s.prevR)*s.stepFrac

	outL := s.filterChannel(rawL, &s.lpL1, &s.lpL2, &s.hpPrevL, &s.hpL)
	outR := s.filterChannel(rawR, &s.lpR1, &s.lpR2, &s.hpPrevR, &s.hpR)
	return float32(outL), float32(outR)
}

// RenderPCM16 synthesizes interleaved stereo 16-bit PCM samples (L, R pairs) from YM2612 alone.
func (s *YM2612Synth) RenderPCM16(dst []int16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i+1 < len(dst); i += 2 {
		l, r := s.stepStereoF32Locked()
		dst[i] = f32ToInt16(l)
		dst[i+1] = f32ToInt16(r)
	}
}

func softLimitAudio(x float64) float32 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	ax := math.Abs(x)
	if ax <= mixerSoftKnee {
		return float32(x)
	}
	compressed := mixerSoftKnee + mixerSoftRange*math.Tanh((ax-mixerSoftKnee)/mixerSoftRange)
	if x < 0 {
		return float32(-compressed)
	}
	return float32(compressed)
}

// SubFrameCoproc drives an external desktop/WASM audio coprocessor (such as the Z80 sound
// driver) in sample-accurate sub-frame YM2612 clock slices interleaved with YM2612 + PSG synthesis.
// AudioMixer always invokes NextEventCycles and StepCycles without holding mixer or synth mutexes.
type SubFrameCoproc struct {
	// NextEventCycles optionally returns the exact number of YM2612 clock cycles (0..maxCycles)
	// until the next timer overflow or pending mailbox wakeup. When nil, AudioMixer steps in
	// fixed mixerSubFrameSamples (~64-sample / ~1.45 ms) sub-frame slices.
	NextEventCycles func(maxCycles uint32) uint32
	// StepCycles advances the coprocessor by cycles YM2612 master clock cycles (and processes
	// any immediate/due event when cycles == 0), flushing resulting writes into ym and psg.
	StepCycles func(cycles uint32, ym *YM2612Synth, psg *PSGSynth)
}

// AudioMixer mixes PSGSynth, YM2612Synth, XGMPlayer, CDDAPlayer, RF5C164Synth, and PWMSynth
// into a unified 60 Hz frame-locked stereo 44100 Hz float32/PCM16 output stream
// with headroom soft-limiting.
type AudioMixer struct {
	renderMu          sync.Mutex // serializes StepFrame, RenderPCM16, and coprocessor stepping; never acquired by StreamF32.Read
	mu                sync.Mutex // protects ring buffer and playback cursor
	psg               *PSGSynth
	ym                *YM2612Synth
	xgm               *XGMPlayer
	cdda              *CDDAPlayer
	rf5c164           *RF5C164Synth
	pwm               *PWMSynth
	samplesPerFrame   int
	ringBuf           []float32
	frameScratch      []float32
	ringCap           int
	ringHead          int
	ringLen           int
	maxQueued         int
	readFrac          float64
	renderSamplePos   int
	lastOutL          float32
	lastOutR          float32
	underrunActive    bool
	coproc            SubFrameCoproc
	armedCoproc       SubFrameCoproc
	armedCoprocActive bool
	armedCyclesRem    uint32
	armedSamplesRem   int
	coprocCycleRem    uint64
}

// NewAudioMixer constructs a stereo mixer over psg and ym.
func NewAudioMixer(psg *PSGSynth, ym *YM2612Synth) *AudioMixer {
	samplesPerFrame := psgDefaultSR / psgFrameRate
	if psg != nil && psg.samplesPerFrame > 0 {
		samplesPerFrame = psg.samplesPerFrame
	} else if ym != nil && ym.samplesPerFrame > 0 {
		samplesPerFrame = ym.samplesPerFrame
	}
	ringCap := mixerRingCapFrames * samplesPerFrame
	maxQueued := mixerMaxQueuedFrames * samplesPerFrame
	sampleRate := samplesPerFrame * psgFrameRate
	if psg != nil && psg.sampleRate > 0 {
		sampleRate = int(math.Round(psg.sampleRate))
	} else if ym != nil && ym.sampleRate > 0 {
		sampleRate = int(math.Round(ym.sampleRate))
	}
	m := &AudioMixer{
		psg:             psg,
		ym:              ym,
		cdda:            NewCDDAPlayer(sampleRate),
		rf5c164:         NewRF5C164Synth(sampleRate),
		pwm:             NewPWMSynth(sampleRate),
		samplesPerFrame: samplesPerFrame,
		ringBuf:         make([]float32, ringCap*2),
		frameScratch:    make([]float32, samplesPerFrame*2),
		ringCap:         ringCap,
		maxQueued:       maxQueued,
	}
	if ym != nil {
		ym.mu.Lock()
		ym.attachedMixer = m
		ym.mu.Unlock()
	}
	return m
}

// SetXGM attaches an XGMPlayer to advance 60 Hz XGC music frames and 14 kHz PCM SFX inside the mixer.
func (m *AudioMixer) SetXGM(xgm *XGMPlayer) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()
	m.xgm = xgm
	m.renderSamplePos = 0
}

// CDDA returns the software CD-DA streamer attached to this mixer.
func (m *AudioMixer) CDDA() *CDDAPlayer {
	if m == nil {
		return nil
	}
	m.renderMu.Lock()
	c := m.cdda
	m.renderMu.Unlock()
	return c
}

// SetCDDA replaces the software CD-DA streamer mixed by this AudioMixer.
func (m *AudioMixer) SetCDDA(cdda *CDDAPlayer) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()
	m.cdda = cdda
}

// RF5C164 returns the software Ricoh RF5C164 8-channel PCM synthesizer attached to this mixer.
func (m *AudioMixer) RF5C164() *RF5C164Synth {
	if m == nil {
		return nil
	}
	m.renderMu.Lock()
	rf := m.rf5c164
	m.renderMu.Unlock()
	return rf
}

// SetRF5C164 replaces the software Ricoh RF5C164 synthesizer mixed by this AudioMixer.
func (m *AudioMixer) SetRF5C164(rf *RF5C164Synth) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()
	m.rf5c164 = rf
}

// PWM returns the software Sega 32X stereo PWM synthesizer attached to this mixer.
func (m *AudioMixer) PWM() *PWMSynth {
	if m == nil {
		return nil
	}
	m.renderMu.Lock()
	p := m.pwm
	m.renderMu.Unlock()
	return p
}

// SetPWM replaces the software Sega 32X stereo PWM synthesizer mixed by this AudioMixer.
func (m *AudioMixer) SetPWM(p *PWMSynth) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()
	m.pwm = p
}

var (
	activeMixerMu sync.RWMutex
	activeMixer   *AudioMixer
)

// SetActiveAudioMixer binds the active desktop/headless AudioMixer so portable audio APIs
// (such as audio.PlayTrack) stream directly into the frame-locked mixer.
func SetActiveAudioMixer(m *AudioMixer) {
	activeMixerMu.Lock()
	activeMixer = m
	activeMixerMu.Unlock()
}

// ActiveAudioMixer returns the currently bound desktop/headless AudioMixer, or nil.
func ActiveAudioMixer() *AudioMixer {
	activeMixerMu.RLock()
	m := activeMixer
	activeMixerMu.RUnlock()
	return m
}

// ActiveCDDAPlayer returns the CDDAPlayer of the currently bound AudioMixer, or nil.
func ActiveCDDAPlayer() *CDDAPlayer {
	m := ActiveAudioMixer()
	if m == nil {
		return nil
	}
	return m.CDDA()
}

// ActivePWMSynth returns the PWMSynth of the currently bound AudioMixer, or nil.
func ActivePWMSynth() *PWMSynth {
	m := ActiveAudioMixer()
	if m == nil {
		return nil
	}
	return m.PWM()
}

// SetSubFrameCoproc installs a persistent sub-frame coprocessor callback invoked during every
// StepFrame and RenderPCM16 call. Pass a zero SubFrameCoproc to clear it.
func (m *AudioMixer) SetSubFrameCoproc(c SubFrameCoproc) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()
	m.coproc = c
	m.coprocCycleRem = 0
	m.armedCoproc = SubFrameCoproc{}
	m.armedCoprocActive = false
	m.armedCyclesRem = 0
	m.armedSamplesRem = 0
}

// ArmSubFrameCoproc schedules a single 60 Hz frame of sample-accurate sub-frame coprocessor
// stepping for the upcoming StepFrame or RenderPCM16 call. If a previously armed frame was not
// consumed before the next ArmSubFrameCoproc call, its remaining cycles are flushed first.
func (m *AudioMixer) ArmSubFrameCoproc(c SubFrameCoproc) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()
	if m.armedCoprocActive && m.armedCyclesRem > 0 && m.armedCoproc.StepCycles != nil {
		prev := m.armedCoproc
		rem := m.armedCyclesRem
		m.armedCoproc = SubFrameCoproc{}
		m.armedCoprocActive = false
		m.armedCyclesRem = 0
		m.armedSamplesRem = 0
		prev.StepCycles(rem, m.ym, m.psg)
	}
	if c.StepCycles == nil {
		m.armedCoproc = SubFrameCoproc{}
		m.armedCoprocActive = false
		m.armedCyclesRem = 0
		m.armedSamplesRem = 0
		return
	}
	m.armedCoproc = c
	m.armedCoprocActive = true
	m.armedCyclesRem = mixerFrameYMCycles
	m.armedSamplesRem = m.samplesPerFrame
}

func (m *AudioMixer) lockSynths() {
	if m.xgm != nil {
		m.xgm.mu.Lock()
	}
	if m.psg != nil {
		m.psg.mu.Lock()
	}
	if m.ym != nil {
		m.ym.mu.Lock()
	}
	if m.cdda != nil {
		m.cdda.mu.Lock()
	}
	if m.rf5c164 != nil {
		m.rf5c164.mu.Lock()
	}
	if m.pwm != nil {
		m.pwm.mu.Lock()
	}
}

func (m *AudioMixer) unlockSynths() {
	if m.pwm != nil {
		m.pwm.mu.Unlock()
	}
	if m.rf5c164 != nil {
		m.rf5c164.mu.Unlock()
	}
	if m.cdda != nil {
		m.cdda.mu.Unlock()
	}
	if m.ym != nil {
		m.ym.mu.Unlock()
	}
	if m.psg != nil {
		m.psg.mu.Unlock()
	}
	if m.xgm != nil {
		m.xgm.mu.Unlock()
	}
}

// sampleMixedSynthsLocked advances XGM PCM (if attached), PSG, YM2612, CD-DA, and RF5C164 by one output sample.
// Caller must hold m.renderMu and all attached synth mutexes via lockSynths.
func (m *AudioMixer) sampleMixedSynthsLocked() (float32, float32) {
	if m.xgm != nil {
		m.xgm.stepPCMSampleLocked()
	}
	var psgVal float64
	if m.psg != nil {
		psgVal = float64(m.psg.stepSampleF32())
	}
	var ymL, ymR float64
	if m.ym != nil {
		l, r := m.ym.stepStereoF32Locked()
		ymL, ymR = float64(l), float64(r)
	}
	var cddaL, cddaR float64
	if m.cdda != nil {
		l, r := m.cdda.stepStereoF32Locked()
		cddaL, cddaR = float64(l), float64(r)
	}
	var rfL, rfR float64
	if m.rf5c164 != nil {
		l, r := m.rf5c164.stepStereoF32Locked()
		rfL, rfR = float64(l), float64(r)
	}
	var pwmL, pwmR float64
	if m.pwm != nil {
		l, r := m.pwm.stepStereoF32Locked()
		pwmL, pwmR = float64(l), float64(r)
	}
	return softLimitAudio(psgVal + ymL + cddaL + rfL + pwmL), softLimitAudio(psgVal + ymR + cddaR + rfR + pwmR)
}

func (m *AudioMixer) renderSliceLocked(dstF32 []float32, dstI16 []int16, start, count int) {
	if count <= 0 {
		return
	}
	m.lockSynths()
	if dstF32 != nil {
		for i := 0; i < count; i++ {
			l, r := m.sampleMixedSynthsLocked()
			off := (start + i) * 2
			dstF32[off] = l
			dstF32[off+1] = r
		}
	} else {
		for i := 0; i < count; i++ {
			l, r := m.sampleMixedSynthsLocked()
			off := (start + i) * 2
			dstI16[off] = f32ToInt16(l)
			dstI16[off+1] = f32ToInt16(r)
		}
	}
	m.unlockSynths()
}

// renderInterleavedLocked synthesizes totalSamples stereo pairs into dstF32 or dstI16 while
// interleaving coproc.StepCycles across totalCycles YM2612 clock cycles with zero synth or mixer
// mutexes held during coprocessor callbacks. Caller must hold m.renderMu (and NOT m.mu).
func (m *AudioMixer) renderInterleavedLocked(dstF32 []float32, dstI16 []int16, totalSamples int, coproc SubFrameCoproc, totalCycles uint32) {
	if totalSamples <= 0 {
		return
	}
	if coproc.StepCycles == nil || totalCycles == 0 {
		if coproc.StepCycles != nil && coproc.NextEventCycles != nil && coproc.NextEventCycles(0) == 0 {
			coproc.StepCycles(0, m.ym, m.psg)
		}
		m.renderSliceLocked(dstF32, dstI16, 0, totalSamples)
		return
	}

	// Fixed small sub-frame slices (~64 samples / ~1.45 ms) when NextEventCycles is not provided.
	if coproc.NextEventCycles == nil {
		s := 0
		var curCycle uint32
		for s < totalSamples {
			chunk := mixerSubFrameSamples
			if s+chunk > totalSamples {
				chunk = totalSamples - s
			}
			nextS := s + chunk
			targetCycle := uint32((uint64(nextS) * uint64(totalCycles)) / uint64(totalSamples))
			stepCycles := targetCycle - curCycle
			if stepCycles > 0 {
				coproc.StepCycles(stepCycles, m.ym, m.psg)
				curCycle = targetCycle
			}
			m.renderSliceLocked(dstF32, dstI16, s, chunk)
			s = nextS
		}
		if curCycle < totalCycles {
			coproc.StepCycles(totalCycles-curCycle, m.ym, m.psg)
		}
		return
	}

	// Exact next-timer-overflow sample-accurate slicing.
	s := 0
	var curCycle uint32
	zeroSteps := 0
	const maxConsecutiveZeroSteps = 64
	for curCycle < totalCycles || s < totalSamples {
		remCycles := totalCycles - curCycle
		if remCycles == 0 {
			m.renderSliceLocked(dstF32, dstI16, s, totalSamples-s)
			break
		}
		waitCycles := coproc.NextEventCycles(remCycles)
		if waitCycles > remCycles {
			waitCycles = remCycles
		}
		if waitCycles == 0 {
			zeroSteps++
			if zeroSteps > maxConsecutiveZeroSteps {
				fallback := uint32((uint64(mixerSubFrameSamples) * uint64(totalCycles)) / uint64(totalSamples))
				if fallback == 0 {
					fallback = 1
				}
				if fallback > remCycles {
					fallback = remCycles
				}
				waitCycles = fallback
				zeroSteps = 0
			}
		} else {
			zeroSteps = 0
		}

		eventCycle := curCycle + waitCycles
		var targetS int
		if eventCycle >= totalCycles {
			targetS = totalSamples
		} else {
			targetS = int((uint64(eventCycle+1)*uint64(totalSamples) - 1) / uint64(totalCycles))
		}
		if targetS < s {
			targetS = s
		}
		if targetS > totalSamples {
			targetS = totalSamples
		}
		if targetS > s {
			m.renderSliceLocked(dstF32, dstI16, s, targetS-s)
			s = targetS
		}
		coproc.StepCycles(waitCycles, m.ym, m.psg)
		curCycle = eventCycle
	}
}

func (m *AudioMixer) takeFrameCoprocLocked() (SubFrameCoproc, uint32) {
	if m.coproc.StepCycles != nil {
		return m.coproc, mixerFrameYMCycles
	}
	if m.armedCoprocActive {
		c := m.armedCoproc
		cycles := m.armedCyclesRem
		m.armedCoproc = SubFrameCoproc{}
		m.armedCoprocActive = false
		m.armedCyclesRem = 0
		m.armedSamplesRem = 0
		return c, cycles
	}
	return SubFrameCoproc{}, 0
}

func (m *AudioMixer) renderPCM16ChunkLocked(dst []int16, totalSamples int) {
	if m.coproc.StepCycles != nil {
		num := uint64(totalSamples)*uint64(mixerFrameYMCycles) + m.coprocCycleRem
		cycles := uint32(num / uint64(m.samplesPerFrame))
		m.coprocCycleRem = num % uint64(m.samplesPerFrame)
		m.renderInterleavedLocked(nil, dst, totalSamples, m.coproc, cycles)
		return
	}
	if m.armedCoprocActive {
		covered := totalSamples
		if covered > m.armedSamplesRem {
			covered = m.armedSamplesRem
		}
		var cycles uint32
		if covered == m.armedSamplesRem {
			cycles = m.armedCyclesRem
		} else if m.armedSamplesRem > 0 {
			cycles = uint32((uint64(covered) * uint64(m.armedCyclesRem)) / uint64(m.armedSamplesRem))
		}
		c := m.armedCoproc
		m.armedSamplesRem -= covered
		m.armedCyclesRem -= cycles
		if m.armedSamplesRem <= 0 {
			m.armedCoproc = SubFrameCoproc{}
			m.armedCoprocActive = false
			m.armedCyclesRem = 0
			m.armedSamplesRem = 0
		}
		m.renderInterleavedLocked(nil, dst[:covered*2], covered, c, cycles)
		if totalSamples > covered {
			m.renderSliceLocked(nil, dst[covered*2:], 0, totalSamples-covered)
		}
		return
	}
	m.renderSliceLocked(nil, dst, 0, totalSamples)
}

func (m *AudioMixer) dropRingWithCrossfadeLocked(drop int) {
	if drop <= 0 || m.ringLen == 0 {
		return
	}
	if drop >= m.ringLen {
		m.ringHead = (m.ringHead + m.ringLen) % m.ringCap
		m.ringLen = 0
		m.readFrac = 0
		return
	}
	rem := m.ringLen - drop
	fade := mixerOverflowFadeSamples
	if fade > drop {
		fade = drop
	}
	if fade > rem {
		fade = rem
	}
	newHead := (m.ringHead + drop) % m.ringCap
	for i := 0; i < fade; i++ {
		oldOff := ((m.ringHead + i) % m.ringCap) * 2
		newOff := ((newHead + i) % m.ringCap) * 2
		alpha := float32(i) / float32(fade)
		inv := 1.0 - alpha
		m.ringBuf[newOff] = m.ringBuf[oldOff]*inv + m.ringBuf[newOff]*alpha
		m.ringBuf[newOff+1] = m.ringBuf[oldOff+1]*inv + m.ringBuf[newOff+1]*alpha
	}
	m.ringHead = newHead
	m.ringLen = rem
}

// Prewarm pre-fills the mixer ring buffer with frames*samplesPerFrame silent stereo samples
// (clamped to maxQueued) so live playback starts with a buffer cushion before Update() runs.
func (m *AudioMixer) Prewarm(frames int) {
	if frames <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	count := frames * m.samplesPerFrame
	limit := m.maxQueued
	if limit <= 0 || limit > m.ringCap {
		limit = m.ringCap
	}
	if count > limit {
		count = limit
	}
	for i := 0; i < count; i++ {
		if m.ringLen == m.ringCap {
			m.ringHead = (m.ringHead + 1) % m.ringCap
			m.ringLen--
		}
		tail := (m.ringHead + m.ringLen) % m.ringCap
		off := tail * 2
		m.ringBuf[off] = 0
		m.ringBuf[off+1] = 0
		m.ringLen++
	}
}

// StepFrame synthesizes one 60 Hz frame (samplesPerFrame stereo pairs) into the mixer ring buffer.
func (m *AudioMixer) StepFrame() {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	if m.xgm != nil {
		m.xgm.StepFrame()
	}

	coproc, frameCycles := m.takeFrameCoprocLocked()
	if len(m.frameScratch) < m.samplesPerFrame*2 {
		m.frameScratch = make([]float32, m.samplesPerFrame*2)
	}
	scratch := m.frameScratch[:m.samplesPerFrame*2]
	m.renderInterleavedLocked(scratch, nil, m.samplesPerFrame, coproc, frameCycles)

	m.mu.Lock()
	defer m.mu.Unlock()

	fadeFromUnderrun := m.underrunActive && m.ringLen == 0
	const underrunFadeSamples = 32
	fadeBaseL, fadeBaseR := m.lastOutL, m.lastOutR

	for i := 0; i < m.samplesPerFrame; i++ {
		l := scratch[i*2]
		r := scratch[i*2+1]
		if fadeFromUnderrun && i < underrunFadeSamples {
			alpha := float32(i+1) / float32(underrunFadeSamples+1)
			inv := 1.0 - alpha
			l = fadeBaseL*inv + l*alpha
			r = fadeBaseR*inv + r*alpha
		}
		if m.ringLen == m.ringCap {
			m.ringHead = (m.ringHead + 1) % m.ringCap
			m.ringLen--
		}
		tail := (m.ringHead + m.ringLen) % m.ringCap
		off := tail * 2
		m.ringBuf[off] = l
		m.ringBuf[off+1] = r
		m.ringLen++
	}
	m.underrunActive = false
	if m.ringLen > m.maxQueued {
		drop := m.ringLen - m.maxQueued
		if drop < m.samplesPerFrame && m.samplesPerFrame <= m.ringLen {
			drop = m.samplesPerFrame
		}
		m.dropRingWithCrossfadeLocked(drop)
	}
}

func (m *AudioMixer) nextStereoSampleF32Locked() (float32, float32) {
	if m.ringLen == 0 {
		m.readFrac = 0
		m.lastOutL *= 0.95
		m.lastOutR *= 0.95
		if math.Abs(float64(m.lastOutL)) < 1e-7 {
			m.lastOutL = 0
		}
		if math.Abs(float64(m.lastOutR)) < 1e-7 {
			m.lastOutR = 0
		}
		m.underrunActive = true
		return m.lastOutL, m.lastOutR
	}
	if m.ringLen == 1 {
		i0 := m.ringHead
		l0 := m.ringBuf[i0*2]
		r0 := m.ringBuf[i0*2+1]
		if m.readFrac == 0 {
			m.ringHead = (m.ringHead + 1) % m.ringCap
			m.ringLen = 0
			m.lastOutL, m.lastOutR = l0, r0
			return l0, r0
		}
		l1 := l0 * 0.95
		r1 := r0 * 0.95
		f := float32(m.readFrac)
		outL := l0 + (l1-l0)*f
		outR := r0 + (r1-r0)*f
		m.readFrac += mixerDriftSlowRate
		if m.readFrac >= 1.0 {
			m.ringHead = (m.ringHead + 1) % m.ringCap
			m.ringLen = 0
			m.readFrac = 0
		}
		m.lastOutL, m.lastOutR = outL, outR
		return outL, outR
	}

	i0 := m.ringHead
	i1 := (m.ringHead + 1) % m.ringCap
	l0, r0 := m.ringBuf[i0*2], m.ringBuf[i0*2+1]
	l1, r1 := m.ringBuf[i1*2], m.ringBuf[i1*2+1]
	f := float32(m.readFrac)
	outL := l0 + (l1-l0)*f
	outR := r0 + (r1-r0)*f

	rate := 1.0
	if m.ringLen > mixerDriftHighFrames*m.samplesPerFrame {
		rate = mixerDriftFastRate
	} else if m.ringLen < mixerDriftLowFrames*m.samplesPerFrame {
		rate = mixerDriftSlowRate
	}
	m.readFrac += rate
	for m.readFrac >= 1.0 && m.ringLen > 0 {
		m.readFrac -= 1.0
		m.ringHead = (m.ringHead + 1) % m.ringCap
		m.ringLen--
	}
	if m.ringLen == 0 {
		m.readFrac = 0
	}
	m.lastOutL, m.lastOutR = outL, outR
	return outL, outR
}

// RenderPCM16 fills dst with interleaved stereo 16-bit PCM samples directly from live XGM + PSG + YM2612 state.
func (m *AudioMixer) RenderPCM16(dst []int16) {
	m.renderMu.Lock()
	defer m.renderMu.Unlock()

	totalPairs := len(dst) / 2
	if totalPairs == 0 {
		return
	}
	if m.xgm == nil {
		m.renderPCM16ChunkLocked(dst[:totalPairs*2], totalPairs)
		return
	}

	i := 0
	for i < totalPairs {
		if m.renderSamplePos == 0 {
			m.xgm.StepFrame()
		}
		remInFrame := m.samplesPerFrame - m.renderSamplePos
		chunk := totalPairs - i
		if remInFrame < chunk {
			chunk = remInFrame
		}
		m.renderPCM16ChunkLocked(dst[i*2:(i+chunk)*2], chunk)
		i += chunk
		m.renderSamplePos += chunk
		if m.renderSamplePos >= m.samplesPerFrame {
			m.renderSamplePos = 0
		}
	}
}

// SamplesPerFrame returns the number of stereo frames synthesized per 60 Hz tick.
func (m *AudioMixer) SamplesPerFrame() int {
	return m.samplesPerFrame
}

type mixerStreamF32 struct {
	m          *AudioMixer
	pending    [8]byte
	pendingOff int
	pendingLen int
}

// StreamF32 returns an io.Reader emitting 32-bit little-endian float stereo PCM (8 bytes per stereo sample).
func (m *AudioMixer) StreamF32() io.Reader {
	return &mixerStreamF32{m: m}
}

func (r *mixerStreamF32) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	written := 0
	if r.pendingOff < r.pendingLen {
		n := copy(p, r.pending[r.pendingOff:r.pendingLen])
		r.pendingOff += n
		written += n
		if r.pendingOff == r.pendingLen {
			r.pendingOff = 0
			r.pendingLen = 0
		}
		if written == len(p) {
			return written, nil
		}
	}

	r.m.mu.Lock()
	defer r.m.mu.Unlock()

	for written+8 <= len(p) {
		l, right := r.m.nextStereoSampleF32Locked()
		putStereoF32LE(p[written:written+8], l, right)
		written += 8
	}

	if written < len(p) {
		l, right := r.m.nextStereoSampleF32Locked()
		putStereoF32LE(r.pending[:], l, right)
		rem := len(p) - written
		copy(p[written:], r.pending[:rem])
		r.pendingOff = rem
		r.pendingLen = 8
		written = len(p)
	}

	return written, nil
}
