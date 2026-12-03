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

package engine

import "github.com/danicat/chibiten/internal/hal/md"

type psgAudioState struct {
	tonePeriod [3]uint16
	toneAtten  [3]uint8
	toneDirty  [3]bool

	noiseMode       uint8
	lastNoiseMode   uint8
	noiseAtten      uint8
	noiseModeValid  bool
	noiseModeDirty  bool
	noiseAttenDirty bool
	noiseDirty      bool

	silenceReq bool
}

type fmChannelState struct {
	patch        md.FMPatch
	block        uint8
	fnum         uint16
	lastVelInv   uint8
	carrierTL    [4]uint8
	tlDirtyMask  uint8
	keyMask      uint8
	patchDirty   bool
	panDirty     bool
	freqDirty    bool
	keyOffReq    bool
	keyOnReq     bool
	keyMaskDirty bool
}

type fmAudioState struct {
	dirty              bool
	silenceReq         bool
	lfoEnabled         bool
	lfoFreq            uint8
	lfoDirty           bool
	ch3Special         bool
	ch3SpecialDirty    bool
	ch3OpBlock         [md.YM2612Operators]uint8
	ch3OpFnum          [md.YM2612Operators]uint16
	ch3OpFreqDirtyMask uint8
	ch                 [md.YM2612Channels]fmChannelState
}

var (
	audioState psgAudioState
	fmState    fmAudioState
	psgUsed    bool
	fmUsed     bool
)

func volToAtten(vol uint8) uint8 {
	if vol > 15 {
		vol = 15
	}
	return 15 - vol
}

// SetPSGTone sets SN76489 tone channel ch (0..2) divider period (0..1023) and volume (0=silent, 15=loudest).
func SetPSGTone(ch uint8, period uint16, vol uint8) {
	psgUsed = true
	if ch > 2 {
		panic("github.com/danicat/chibiten/audio: PSG tone channel must be 0..2")
	}
	audioState.tonePeriod[ch] = period & 0x03FF
	audioState.toneAtten[ch] = volToAtten(vol)
	audioState.toneDirty[ch] = true
}

// SetPSGNoise sets the SN76489 noise channel mode (bits 2..0) and volume (0=silent, 15=loudest).
func SetPSGNoise(mode uint8, vol uint8) {
	psgUsed = true
	m := mode & 0x07
	audioState.noiseMode = m
	if !audioState.noiseModeValid || m != audioState.lastNoiseMode {
		audioState.noiseModeDirty = true
	} else {
		audioState.noiseModeDirty = false
	}
	audioState.noiseAtten = volToAtten(vol)
	audioState.noiseAttenDirty = true
	audioState.noiseDirty = true
}

// SilencePSG silences all four SN76489 PSG channels without disturbing YM2612 FM channels.
func SilencePSG() {
	psgUsed = true
	audioState.silenceReq = true
	for ch := 0; ch < 3; ch++ {
		audioState.toneAtten[ch] = 0x0F
		audioState.toneDirty[ch] = false
	}
	audioState.noiseAtten = 0x0F
	audioState.noiseModeDirty = false
	audioState.noiseAttenDirty = false
	audioState.noiseDirty = false
}

func fmCarrierMask(alg uint8) uint8 {
	switch alg & 0x07 {
	case 0, 1, 2, 3:
		return 0x08
	case 4:
		return 0x0A
	case 5, 6:
		return 0x0E
	default:
		return 0x0F
	}
}

// StageFMPatchSlot prepares an FM channel slot for bytecode patch loading and returns its patch pointer.
func StageFMPatchSlot(ch, fbAlg, pan uint8) *md.FMPatch {
	fmUsed = true
	c := &fmState.ch[ch]
	c.patch.FB = (fbAlg >> 3) & 0x07
	c.patch.ALG = fbAlg & 0x07
	c.patch.PAN = pan
	c.patchDirty = true
	c.panDirty = false
	c.tlDirtyMask = 0
	c.lastVelInv = 0
	fmState.dirty = true
	return &c.patch
}

// SetFMPatch stages a 4-operator YM2612 FM voice patch onto channel ch (0..5).
func SetFMPatch(ch uint8, patch md.FMPatch) {
	fmUsed = true
	if ch >= md.YM2612Channels {
		panic("github.com/danicat/chibiten/audio: FM channel must be 0..5")
	}
	c := &fmState.ch[ch]
	c.patch = patch
	c.patchDirty = true
	c.panDirty = false
	c.tlDirtyMask = 0
	c.lastVelInv = 0
	fmState.dirty = true
}

// SetFMFreq stages frequency parameters (block 0..7, fnum 0..2047) on FM channel ch (0..5).
func SetFMFreq(ch uint8, block uint8, fnum uint16) {
	fmUsed = true
	if ch >= md.YM2612Channels {
		panic("github.com/danicat/chibiten/audio: FM channel must be 0..5")
	}
	c := &fmState.ch[ch]
	c.block = block & 0x07
	c.fnum = fnum & 0x07FF
	c.freqDirty = true
	fmState.dirty = true
}

// SetFMPan stages stereo pan / LFO sensitivity register 0xB4 for FM channel ch (0..5).
func SetFMPan(ch uint8, pan uint8) {
	fmUsed = true
	if ch >= md.YM2612Channels {
		panic("github.com/danicat/chibiten/audio: FM channel must be 0..5")
	}
	c := &fmState.ch[ch]
	c.patch.PAN = pan
	if !c.patchDirty {
		c.panDirty = true
	}
	fmState.dirty = true
}

// FMNoteOn keys off (retrigger), sets frequency, scales carrier TLs by vel (0..127),
// and keys on all 4 operators for FM channel ch (0..5).
func FMNoteOn(ch uint8, block uint8, fnum uint16, vel uint8) {
	fmUsed = true
	if ch >= md.YM2612Channels {
		panic("github.com/danicat/chibiten/audio: FM channel must be 0..5")
	}
	if vel > 127 {
		vel = 127
	}
	c := &fmState.ch[ch]
	c.block = block & 0x07
	c.fnum = fnum & 0x07FF
	c.freqDirty = true
	c.keyOffReq = true
	c.keyOnReq = true
	c.keyMaskDirty = false
	fmState.dirty = true

	velInv := 127 - vel
	if velInv != c.lastVelInv {
		velAtten := velInv >> 1
		mask := fmCarrierMask(c.patch.ALG)
		for op := uint8(0); op < md.YM2612Operators; op++ {
			if (mask & (1 << op)) != 0 {
				tl := uint16(c.patch.Ops[op].TL&0x7F) + uint16(velAtten)
				if tl > 127 {
					tl = 127
				}
				c.carrierTL[op] = uint8(tl)
				c.tlDirtyMask |= 1 << op
			}
		}
		c.lastVelInv = velInv
	}
}

// FMNoteOff triggers key-off on FM channel ch (0..5).
func FMNoteOff(ch uint8) {
	fmUsed = true
	if ch >= md.YM2612Channels {
		panic("github.com/danicat/chibiten/audio: FM channel must be 0..5")
	}
	c := &fmState.ch[ch]
	c.keyOffReq = true
	c.keyOnReq = false
	c.keyMaskDirty = false
	fmState.dirty = true
}

// SetFMLFO enables or disables the global YM2612 hardware LFO and sets its frequency (0..7).
func SetFMLFO(enable bool, freq uint8) {
	fmUsed = true
	if freq > 7 {
		panic("github.com/danicat/chibiten/audio: YM2612 LFO freq must be 0..7")
	}
	fmState.lfoEnabled = enable
	fmState.lfoFreq = freq
	fmState.lfoDirty = true
	fmState.dirty = true
}

// SetFMCh3Special enables or disables YM2612 Channel 3 Special Mode (per-operator frequencies).
func SetFMCh3Special(enabled bool) {
	fmUsed = true
	fmState.ch3Special = enabled
	fmState.ch3SpecialDirty = true
	fmState.dirty = true
}

// SetFMCh3OpFreq stages 3-bit octave block (0..7) and 11-bit fnum (0..2047)
// for operator op (0..3) in Channel 3 Special Mode.
func SetFMCh3OpFreq(op, block uint8, fnum uint16) {
	fmUsed = true
	if op >= md.YM2612Operators {
		panic("github.com/danicat/chibiten/audio: YM2612 operator must be 0..3")
	}
	fmState.ch3OpBlock[op] = block & 0x07
	fmState.ch3OpFnum[op] = fnum & 0x07FF
	fmState.ch3OpFreqDirtyMask |= 1 << op
	fmState.dirty = true
}

// FMKeyMask stages per-operator key-on bits (Op1..Op4 = bits 0..3 of opMask) for FM channel ch (0..5).
func FMKeyMask(ch, opMask uint8) {
	fmUsed = true
	if ch >= md.YM2612Channels {
		panic("github.com/danicat/chibiten/audio: FM channel must be 0..5")
	}
	c := &fmState.ch[ch]
	c.keyMask = opMask & 0x0F
	c.keyMaskDirty = true
	c.keyOnReq = false
	fmState.dirty = true
}

// SilenceFM silences all 6 YM2612 FM channels without disturbing SN76489 PSG channels.
func SilenceFM() {
	fmUsed = true
	fmState.silenceReq = true
	fmState.dirty = true
	fmState.lfoEnabled = false
	fmState.lfoFreq = 0
	fmState.lfoDirty = false
	fmState.ch3Special = false
	fmState.ch3SpecialDirty = false
	fmState.ch3OpBlock = [md.YM2612Operators]uint8{}
	fmState.ch3OpFnum = [md.YM2612Operators]uint16{}
	fmState.ch3OpFreqDirtyMask = 0
	for ch := 0; ch < md.YM2612Channels; ch++ {
		c := &fmState.ch[ch]
		c.patchDirty = false
		c.panDirty = false
		c.freqDirty = false
		c.keyOffReq = false
		c.keyOnReq = false
		c.keyMask = 0
		c.keyMaskDirty = false
		c.tlDirtyMask = 0
		c.lastVelInv = 0
	}
}

// SilenceAudio silences all SN76489 PSG channels and all YM2612 FM channels.
func SilenceAudio() {
	if psgUsed || rawAudioUsed {
		SilencePSG()
	}
	if fmUsed || rawAudioUsed {
		SilenceFM()
	}
}

func markNoiseModeFlushed() {
	audioState.lastNoiseMode = audioState.noiseMode
	audioState.noiseModeValid = true
	audioState.noiseModeDirty = false
	audioState.noiseAttenDirty = false
	audioState.noiseDirty = false
}

func markNoiseAttenFlushed() {
	audioState.noiseAttenDirty = false
	audioState.noiseDirty = false
}

// ResetAudioState resets staged PSG and FM state back to silence.
func ResetAudioState() {
	if psgUsed {
		audioState = psgAudioState{}
		for ch := 0; ch < 3; ch++ {
			audioState.toneAtten[ch] = 0x0F
		}
		audioState.noiseAtten = 0x0F
		psgUsed = false
	}
	if fmUsed {
		fmState = fmAudioState{}
		fmUsed = false
	}
}
