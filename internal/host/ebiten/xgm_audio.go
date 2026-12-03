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
	"errors"
	"fmt"
	"math"
	"sync"
)

const (
	xgmPCMRateHz         = 14000.0
	xgmPCMLPCutoffHz     = 5200.0
	xgmMusicSampleSlots  = 63
	xgmMaxChunksPerFrame = 16
	xgmDACHoldFrames     = 4
)

type xgmPCMChannel struct {
	data   []byte
	pos    int
	prio   uint8
	active bool
}

// XGMPlayer executes compiled SGDK .xgc music streams (YM2612 FM + SN76489 PSG + DAC triggers)
// and mixes up to 4 concurrent 14 kHz signed 8-bit PCM channels into YM2612 Channel 6 DAC.
type XGMPlayer struct {
	mu sync.Mutex

	psg           *PSGSynth
	ym            *YM2612Synth
	sampleRate    float64
	pcmStep       float64
	pcmPhase      float64
	pcmPrev       float64
	pcmCurr       float64
	pcmLPAlpha    float64
	pcmLP1        float64
	pcmLP2        float64
	pcmActiveTick bool

	sampleTable [256][]byte
	pcmCh       [4]xgmPCMChannel

	musicData []byte
	musicPos  int
	pal       bool
	playing   bool
	paused    bool
	tempoCnt  int
	loopCount uint32

	ymRRSav       [24]byte
	psgEnvSav     [4]byte
	ym2BSav       uint8
	dacHoldFrames uint8
}

// NewXGMPlayer constructs an idle XGMPlayer bound to psg and ym.
func NewXGMPlayer(psg *PSGSynth, ym *YM2612Synth) *XGMPlayer {
	sr := float64(psgDefaultSR)
	if ym != nil && ym.sampleRate > 0 {
		sr = ym.sampleRate
	} else if psg != nil && psg.sampleRate > 0 {
		sr = psg.sampleRate
	}
	dt := 1.0 / sr
	lpRC := 1.0 / (2.0 * math.Pi * xgmPCMLPCutoffHz)
	x := &XGMPlayer{
		psg:        psg,
		ym:         ym,
		sampleRate: sr,
		pcmStep:    xgmPCMRateHz / sr,
		pcmLPAlpha: dt / (lpRC + dt),
	}
	x.initSavedStateLocked()
	return x
}

func (x *XGMPlayer) initSavedStateLocked() {
	for i := range x.ymRRSav {
		x.ymRRSav[i] = 0xFF
	}
	x.psgEnvSav = [4]byte{0x9F, 0xBF, 0xDF, 0xFF}
	x.ym2BSav = 0x00
}

// Silence stops music playback and all 4 PCM channels and silences PSG and YM2612.
func (x *XGMPlayer) Silence() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.playing = false
	x.paused = false
	x.musicData = nil
	x.musicPos = 0
	x.tempoCnt = 0
	x.loopCount = 0
	x.dacHoldFrames = 0
	x.pcmPhase = 0
	x.pcmPrev = 0
	x.pcmCurr = 0
	x.pcmLP1 = 0
	x.pcmLP2 = 0
	x.pcmActiveTick = false
	for ch := 0; ch < 4; ch++ {
		x.pcmCh[ch] = xgmPCMChannel{}
	}
	x.initSavedStateLocked()
	if x.psg != nil {
		x.psg.Silence()
	}
	if x.ym != nil {
		x.ym.Silence()
	}
}

// LoadXGC parses an SGDK compiled .xgc stream, populates music sample slots 1..63
// (preserving external SFX slots 64..255), and starts music playback from frame 0.
func (x *XGMPlayer) LoadXGC(data []byte) error {
	if len(data) < 0x104 {
		return fmt.Errorf("xgm: XGC buffer too short (%d bytes)", len(data))
	}
	if data[0xFE] != 0x00 {
		return fmt.Errorf("xgm: unsupported XGC version 0x%02X", data[0xFE])
	}

	var parsedSamples [xgmMusicSampleSlots][]byte
	for i := 0; i < xgmMusicSampleSlots; i++ {
		offDiv256 := binary.LittleEndian.Uint16(data[i*4 : i*4+2])
		lenDiv256 := binary.LittleEndian.Uint16(data[i*4+2 : i*4+4])
		if offDiv256 == 0xFFFF {
			continue
		}
		start := 0x100 + int(offDiv256)*256
		length := int(lenDiv256) * 256
		if start < 0x100 || length <= 0 || start+length > len(data) {
			return fmt.Errorf("xgm: sample %d out of bounds [%d..%d) in %d-byte XGC", i+1, start, start+length, len(data))
		}
		parsedSamples[i] = data[start : start+length]
	}

	smpBlockBytes := int(binary.LittleEndian.Uint16(data[0xFC:0xFE])) * 256
	musicLenOff := 0x100 + smpBlockBytes
	if musicLenOff+4 > len(data) {
		return fmt.Errorf("xgm: XGC sample block size %d exceeds file length %d", smpBlockBytes, len(data))
	}
	musicLen := int(binary.LittleEndian.Uint32(data[musicLenOff : musicLenOff+4]))
	musicStart := musicLenOff + 4
	if musicLen <= 0 || musicStart+musicLen > len(data) {
		return fmt.Errorf("xgm: invalid XGC music stream bounds [%d..%d) in %d-byte XGC", musicStart, musicStart+musicLen, len(data))
	}

	x.mu.Lock()
	defer x.mu.Unlock()

	x.sampleTable[0] = nil
	for i := 0; i < xgmMusicSampleSlots; i++ {
		x.sampleTable[i+1] = parsedSamples[i]
	}
	x.musicData = data[musicStart : musicStart+musicLen]
	x.musicPos = 0
	x.pal = (data[0xFF] & 0x01) != 0
	x.playing = true
	x.paused = false
	x.tempoCnt = 0
	x.loopCount = 0
	x.initSavedStateLocked()
	return nil
}

// PCMSet registers a 14 kHz signed 8-bit PCM sample in slot id (1..255).
func (x *XGMPlayer) PCMSet(id uint8, data []byte) error {
	if id == 0 {
		return errors.New("xgm: sample ID 0 is reserved for silence")
	}
	if len(data) < 256 {
		return fmt.Errorf("xgm: PCM sample %d length %d must be at least 256 bytes", id, len(data))
	}
	buf := make([]byte, len(data))
	copy(buf, data)

	x.mu.Lock()
	defer x.mu.Unlock()
	x.sampleTable[id] = buf
	return nil
}

// PCMPlay triggers playback of registered PCM sample id on channel ch (0..3) with priority (0..15).
func (x *XGMPlayer) PCMPlay(id, priority, ch uint8) {
	if ch > 3 {
		panic("xgm: PCM channel must be 0..3")
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.playPCMLocked(id, priority&0x0F, ch)
}

func (x *XGMPlayer) playPCMLocked(id, priority, ch uint8) {
	c := &x.pcmCh[ch]
	if c.active && priority < c.prio {
		return
	}
	if id == 0 || len(x.sampleTable[id]) == 0 {
		*c = xgmPCMChannel{}
		return
	}
	*c = xgmPCMChannel{
		data:   x.sampleTable[id],
		pos:    0,
		prio:   priority,
		active: true,
	}
	x.dacHoldFrames = xgmDACHoldFrames
	if x.pcmPhase < 1.0 {
		x.pcmPhase = 1.0
	}
}

// Playing reports whether an XGC music stream is currently playing (and not paused).
func (x *XGMPlayer) Playing() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.playing && !x.paused
}

// LoopCount returns the number of XGM loop jumps executed since the current song started.
func (x *XGMPlayer) LoopCount() uint32 {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.loopCount
}

// Pause pauses XGM music playback and silences active FM and PSG notes while preserving SFX PCM.
func (x *XGMPlayer) Pause() {
	x.mu.Lock()
	defer x.mu.Unlock()
	if !x.playing || x.paused {
		return
	}
	x.paused = true
	x.applyPauseStateLocked()
}

// Resume resumes a paused XGM music stream and restores saved YM2612 RR and PSG envelope levels.
func (x *XGMPlayer) Resume() {
	x.mu.Lock()
	defer x.mu.Unlock()
	if !x.playing || !x.paused {
		return
	}
	x.paused = false
	x.applyResumeStateLocked()
}

var ymRRRegs = [12]uint8{
	0x80, 0x81, 0x82,
	0x84, 0x85, 0x86,
	0x88, 0x89, 0x8A,
	0x8C, 0x8D, 0x8E,
}

func (x *XGMPlayer) applyPauseStateLocked() {
	if x.ym != nil {
		for port := uint8(0); port < 2; port++ {
			for _, r := range ymRRRegs {
				x.ym.WriteReg(port, r, 0xFF)
			}
		}
		for _, chHw := range [6]uint8{0, 1, 2, 4, 5, 6} {
			x.ym.WriteReg(0, 0x28, chHw)
		}
	}
	if x.psg != nil {
		_ = x.psg.WriteByte(0x9F)
		_ = x.psg.WriteByte(0xBF)
		_ = x.psg.WriteByte(0xDF)
		_ = x.psg.WriteByte(0xFF)
	}
}

func (x *XGMPlayer) applyResumeStateLocked() {
	if x.ym != nil {
		idx := 0
		for port := uint8(0); port < 2; port++ {
			for _, r := range ymRRRegs {
				x.ym.WriteReg(port, r, x.ymRRSav[idx])
				idx++
			}
		}
	}
	if x.psg != nil {
		for ch := 0; ch < 4; ch++ {
			_ = x.psg.WriteByte(x.psgEnvSav[ch])
		}
	}
}

// StepFrame advances the XGM sequencer by one 60 Hz frame tick, updating YM2612, PSG, and PCM triggers.
func (x *XGMPlayer) StepFrame() {
	x.mu.Lock()
	defer x.mu.Unlock()

	if x.playing && !x.paused {
		if x.pal {
			x.tempoCnt += 50
			if x.tempoCnt >= 60 {
				x.tempoCnt -= 60
				x.executeOneXGCFrameLocked()
			}
		} else {
			x.executeOneXGCFrameLocked()
		}
	}

	anyPCM := false
	for ch := 0; ch < 4; ch++ {
		if x.pcmCh[ch].active {
			anyPCM = true
			break
		}
	}
	if anyPCM {
		x.dacHoldFrames = xgmDACHoldFrames
	} else if x.dacHoldFrames > 0 {
		x.dacHoldFrames--
		if x.dacHoldFrames == 0 && x.ym != nil {
			x.ym.WriteReg(0, 0x2B, x.ym2BSav)
		}
	}
}

func (x *XGMPlayer) executeOneXGCFrameLocked() {
	for chunkIdx := 0; chunkIdx < xgmMaxChunksPerFrame; chunkIdx++ {
		if x.musicPos >= len(x.musicData) {
			x.playing = false
			return
		}
		frameSize := int(x.musicData[x.musicPos])
		if frameSize == 0 || x.musicPos+frameSize > len(x.musicData) {
			x.playing = false
			return
		}
		chunk := x.musicData[x.musicPos+1 : x.musicPos+frameSize]
		x.musicPos += frameSize

		extraFrame := false
		cp := 0
		for cp < len(chunk) {
			cmd := chunk[cp] >> 1
			cp++

			switch {
			case cmd == 0x00:
				cp = len(chunk)

			case cmd >= 0x10 && cmd <= 0x17:
				n := int(cmd&0x07) + 1
				if cp+n > len(chunk) {
					x.playing = false
					return
				}
				if x.psg != nil {
					for i := 0; i < n; i++ {
						_ = x.psg.WriteByte(chunk[cp+i])
					}
				}
				cp += n

			case cmd >= 0x18 && cmd <= 0x1B:
				n := int(cmd&0x03) + 1
				if cp+n > len(chunk) {
					x.playing = false
					return
				}
				for i := 0; i < n; i++ {
					b := chunk[cp+i]
					x.psgEnvSav[(b>>5)&0x03] = b
					if x.psg != nil {
						_ = x.psg.WriteByte(b)
					}
				}
				cp += n

			case cmd >= 0x20 && cmd <= 0x2F:
				n := int(cmd&0x0F) + 1
				if cp+n*2 > len(chunk) {
					x.playing = false
					return
				}
				if x.ym != nil {
					for i := 0; i < n; i++ {
						x.ym.WriteReg(0, chunk[cp+i*2], chunk[cp+i*2+1])
					}
				}
				cp += n * 2

			case cmd >= 0x30 && cmd <= 0x3F:
				n := int(cmd&0x0F) + 1
				if cp+n*2 > len(chunk) {
					x.playing = false
					return
				}
				if x.ym != nil {
					for i := 0; i < n; i++ {
						x.ym.WriteReg(1, chunk[cp+i*2], chunk[cp+i*2+1])
					}
				}
				cp += n * 2

			case cmd >= 0x40 && cmd <= 0x45:
				n := int(cmd&0x07) + 1
				if cp+n > len(chunk) {
					x.playing = false
					return
				}
				if x.ym != nil {
					for i := 0; i < n; i++ {
						x.ym.WriteReg(0, 0x28, chunk[cp+i])
					}
				}
				cp += n

			case cmd >= 0x50 && cmd <= 0x5F:
				if cp+1 > len(chunk) {
					x.playing = false
					return
				}
				ch := cmd & 0x03
				prio := (cmd >> 2) & 0x03
				id := chunk[cp]
				cp++
				x.playPCMLocked(id, prio, ch)

			case cmd >= 0x60 && cmd <= 0x6F:
				n := int(cmd&0x0F) + 1
				if cp+n*2 > len(chunk) {
					x.playing = false
					return
				}
				for i := 0; i < n; i++ {
					addr := chunk[cp+i*2]
					val := chunk[cp+i*2+1]
					if addr >= 0x44 && addr < 0x5C {
						x.ymRRSav[addr-0x44] = val
					} else if addr == 0x60 {
						x.ym2BSav = val
					}
				}
				cp += n * 2

			case cmd == 0x7D:
				extraFrame = true

			case cmd == 0x7E:
				if cp+3 > len(chunk) {
					x.playing = false
					return
				}
				loopOff := int(chunk[cp]) | (int(chunk[cp+1]) << 8) | (int(chunk[cp+2]) << 16)
				x.loopCount++
				if loopOff < 0 || loopOff >= len(x.musicData) {
					x.playing = false
					return
				}
				x.musicPos = loopOff
				cp = len(chunk)

			case cmd == 0x7F:
				x.playing = false
				x.applyPauseStateLocked()
				return
			}
		}

		if !extraFrame {
			return
		}
	}
}

// stepPCMSampleLocked advances the 14 kHz 4-channel PCM mixer by one host output sample
// and updates YM2612 Channel 6 DAC directly. Caller must hold x.mu and x.ym.mu (if non-nil).
func (x *XGMPlayer) stepPCMSampleLocked() {
	x.pcmPhase += x.pcmStep
	for x.pcmPhase >= 1.0 {
		x.pcmPhase -= 1.0
		x.pcmPrev = x.pcmCurr
		var sum int
		tickActive := false
		for ch := 0; ch < 4; ch++ {
			c := &x.pcmCh[ch]
			if !c.active {
				continue
			}
			tickActive = true
			if c.pos < len(c.data) {
				sum += int(int8(c.data[c.pos]))
				c.pos++
			}
			if c.pos >= len(c.data) {
				c.active = false
				c.prio = 0
			}
		}
		if tickActive {
			if sum > 127 {
				sum = 127
			} else if sum < -128 {
				sum = -128
			}
			x.pcmCurr = float64(sum) / 128.0
			x.pcmActiveTick = true
		} else {
			x.pcmCurr = 0.0
			x.pcmActiveTick = false
		}
	}

	if x.ym != nil {
		if x.pcmActiveTick || x.pcmPrev != 0 || x.pcmLP1 != 0 || x.pcmLP2 != 0 {
			interp := x.pcmPrev + (x.pcmCurr-x.pcmPrev)*x.pcmPhase
			x.pcmLP1 += x.pcmLPAlpha * (interp - x.pcmLP1)
			if math.Abs(x.pcmLP1) < 1e-12 {
				x.pcmLP1 = 0
			}
			x.pcmLP2 += x.pcmLPAlpha * (x.pcmLP1 - x.pcmLP2)
			if math.Abs(x.pcmLP2) < 1e-12 {
				x.pcmLP2 = 0
			}
			x.ym.writeDACEnableLocked(true)
			x.ym.writeDACFloatLocked(x.pcmLP2)
		} else if x.dacHoldFrames > 0 {
			x.ym.writeDACFloatLocked(0)
		}
	}
}
