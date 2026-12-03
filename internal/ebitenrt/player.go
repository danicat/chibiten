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

package ebitenrt

import (
	"github.com/danicat/chibiten/internal/engine"
	"github.com/danicat/chibiten/internal/hal/md"
)

const (
	audioStepGuardLimit = 256

	AudioOpEnd     uint8 = 0x00
	AudioOpLoop    uint8 = 0x01
	AudioOpWait    uint8 = 0x02
	AudioOpTone    uint8 = 0x03
	AudioOpNoise   uint8 = 0x04
	AudioOpAtten   uint8 = 0x05
	AudioOpSilence uint8 = 0x06

	FMOpPatchLoad uint8 = 0x07
	FMOpNoteOn    uint8 = 0x08
	FMOpNoteOff   uint8 = 0x09
	FMOpPan       uint8 = 0x0A
	FMOpSilence   uint8 = 0x0B
)

// Player executes unified YM2612 FM + SN76489 PSG ROM bytecode streams
// in static WRAM with zero heap allocation.
type Player struct {
	stream    string
	bytes     []byte
	useBytes  bool
	pos       uint32
	wait      uint8
	active    bool
	isSFX     bool
	noiseMode uint8
	period    [3]uint16
}

// NewPlayer returns a zero-initialized bytecode audio player.
func NewPlayer() Player {
	return Player{}
}

// Start begins playback of a baked FM+PSG bytecode string (e.g. BGM).
func (p *Player) Start(stream string) {
	p.stream = stream
	p.bytes = nil
	p.useBytes = false
	p.pos = 0
	p.wait = 0
	p.active = len(stream) > 0
	p.isSFX = false
	p.noiseMode = 4
	p.period = [3]uint16{}
}

// StartSFX begins non-blocking SFX playback from a baked bytecode string.
func (p *Player) StartSFX(stream string) {
	p.Start(stream)
	p.isSFX = true
}

// StartBytes begins playback from a baked bytecode byte slice.
func (p *Player) StartBytes(stream []byte) {
	p.stream = ""
	p.bytes = stream
	p.useBytes = true
	p.pos = 0
	p.wait = 0
	p.active = len(stream) > 0
	p.isSFX = false
	p.noiseMode = 4
	p.period = [3]uint16{}
}

// StartSFXBytes begins SFX playback from a baked bytecode byte slice.
func (p *Player) StartSFXBytes(stream []byte) {
	p.StartBytes(stream)
	p.isSFX = true
}

// Stop halts playback without forcibly silencing audio channels.
func (p *Player) Stop() {
	p.active = false
	p.wait = 0
}

// Playing reports whether the stream is currently active.
func (p *Player) Playing() bool {
	return p.active
}

func (p *Player) streamLen() uint32 {
	if p.useBytes {
		return uint32(len(p.bytes))
	}
	return uint32(len(p.stream))
}

func (p *Player) readU8(off uint32) uint8 {
	if p.useBytes {
		return p.bytes[off]
	}
	return p.stream[off]
}

func psgAttenToVol(atten uint8) uint8 {
	if atten >= 15 {
		return 0
	}
	return 15 - atten
}

// Step advances the bytecode player by one 60 Hz frame and stages PSG/YM2612 updates.
func (p *Player) Step() bool {
	if !p.active {
		return false
	}
	if p.wait > 0 {
		p.wait--
		if p.wait > 0 {
			return true
		}
	}

	n := p.streamLen()
	if n == 0 {
		p.active = false
		return false
	}

	for guard := 0; guard < audioStepGuardLimit; guard++ {
		if p.pos >= n {
			p.active = false
			return false
		}
		op := p.readU8(p.pos)
		p.pos++

		switch op {
		case AudioOpEnd:
			p.active = false
			if !p.isSFX {
				engine.SilencePSG(); engine.SilenceFM()
			}
			return false

		case AudioOpLoop:
			if p.pos+2 > n {
				p.active = false
				return false
			}
			target := (uint32(p.readU8(p.pos)) << 8) | uint32(p.readU8(p.pos+1))
			if target >= n {
				p.active = false
				return false
			}
			p.pos = target

		case AudioOpWait:
			if p.pos >= n {
				p.active = false
				return false
			}
			p.wait = p.readU8(p.pos)
			p.pos++
			if p.wait > 0 {
				return true
			}

		case AudioOpTone:
			if p.pos+4 > n {
				p.active = false
				return false
			}
			ch := p.readU8(p.pos)
			per := (uint16(p.readU8(p.pos+1)) << 8) | uint16(p.readU8(p.pos+2))
			atten := p.readU8(p.pos + 3)
			p.pos += 4
			if ch <= 2 {
				p.period[ch] = per
				engine.SetPSGTone(ch, per, psgAttenToVol(atten))
			}

		case AudioOpNoise:
			if p.pos+2 > n {
				p.active = false
				return false
			}
			mode := p.readU8(p.pos)
			atten := p.readU8(p.pos + 1)
			p.pos += 2
			p.noiseMode = mode
			engine.SetPSGNoise(mode, psgAttenToVol(atten))

		case AudioOpAtten:
			if p.pos+2 > n {
				p.active = false
				return false
			}
			ch := p.readU8(p.pos)
			atten := p.readU8(p.pos + 1)
			p.pos += 2
			if ch <= 2 {
				engine.SetPSGTone(ch, p.period[ch], psgAttenToVol(atten))
			} else if ch == 3 {
				engine.SetPSGNoise(p.noiseMode, psgAttenToVol(atten))
			}

		case AudioOpSilence:
			engine.SilencePSG()

		case FMOpPatchLoad:
			if p.pos+31 > n {
				p.active = false
				return false
			}
			ch := p.readU8(p.pos)
			fbAlg := p.readU8(p.pos + 1)
			pan := p.readU8(p.pos + 2)
			if ch < md.YM2612Channels {
				patch := engine.StageFMPatchSlot(ch, fbAlg, pan)
				base := p.pos + 3
				for i := uint32(0); i < md.YM2612Operators; i++ {
					off := base + i*7
					r30 := p.readU8(off)
					r40 := p.readU8(off + 1)
					r50 := p.readU8(off + 2)
					r60 := p.readU8(off + 3)
					r70 := p.readU8(off + 4)
					r80 := p.readU8(off + 5)
					r90 := p.readU8(off + 6)
					opPtr := &patch.Ops[i]
					opPtr.DT = (r30 >> 4) & 0x07
					opPtr.MUL = r30 & 0x0F
					opPtr.TL = r40 & 0x7F
					opPtr.RS = (r50 >> 6) & 0x03
					opPtr.AR = r50 & 0x1F
					opPtr.AM = (r60 >> 7) & 0x01
					opPtr.D1R = r60 & 0x1F
					opPtr.D2R = r70 & 0x1F
					opPtr.D1L = (r80 >> 4) & 0x0F
					opPtr.RR = r80 & 0x0F
					opPtr.SSG = r90 & 0x0F
				}
			}
			p.pos += 31

		case FMOpNoteOn:
			if p.pos+4 > n {
				p.active = false
				return false
			}
			ch := p.readU8(p.pos)
			hi := p.readU8(p.pos + 1)
			lo := p.readU8(p.pos + 2)
			vel := p.readU8(p.pos + 3)
			p.pos += 4
			if ch < md.YM2612Channels {
				block := (hi >> 3) & 0x07
				fnum := (uint16(hi&0x07) << 8) | uint16(lo)
				engine.FMNoteOn(ch, block, fnum, vel)
			}

		case FMOpNoteOff:
			if p.pos+1 > n {
				p.active = false
				return false
			}
			ch := p.readU8(p.pos)
			p.pos++
			if ch < md.YM2612Channels {
				engine.FMNoteOff(ch)
			}

		case FMOpPan:
			if p.pos+2 > n {
				p.active = false
				return false
			}
			ch := p.readU8(p.pos)
			pan := p.readU8(p.pos + 1)
			p.pos += 2
			if ch < md.YM2612Channels {
				engine.SetFMPan(ch, pan)
			}

		case FMOpSilence:
			engine.SilenceFM()

		default:
			p.active = false
			return false
		}
	}

	return p.active
}
