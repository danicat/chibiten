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
	cddaMaxFadeLevel   = 0x0400 // Sega CD BIOS full CD-DA volume (10-bit, 1024 = 1.0)
	cddaSectorsPerSec  = 75.0   // Red Book CD-DA sector rate (75 Hz)
	cddaDefaultMixGain = 0.75   // Keeps full-scale CD-DA below mixerSoftKnee (0.80)
)

// DecodeWAVPCM16Stereo decodes an uncompressed RIFF/WAVE PCM file (8-bit or 16-bit, mono or stereo)
// into interleaved stereo 16-bit PCM samples (L, R pairs) and returns the source sample rate in Hz.
func DecodeWAVPCM16Stereo(data []byte) ([]int16, int, error) {
	if len(data) < 44 {
		return nil, 0, fmt.Errorf("cdda: WAV data too short (%d bytes)", len(data))
	}
	if string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, 0, fmt.Errorf("cdda: invalid WAV RIFF/WAVE header")
	}

	var (
		hasFmt        bool
		hasData       bool
		audioFormat   uint16
		numChannels   uint16
		sampleRate    uint32
		bitsPerSample uint16
		pcmBytes      []byte
	)

	off := 12
	for off+8 <= len(data) {
		chunkID := string(data[off : off+4])
		chunkSize := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		off += 8
		if chunkSize < 0 || chunkSize > len(data)-off {
			return nil, 0, fmt.Errorf("cdda: WAV chunk %q truncated", chunkID)
		}
		payload := data[off : off+chunkSize]
		switch chunkID {
		case "fmt ":
			if chunkSize < 16 {
				return nil, 0, fmt.Errorf("cdda: WAV fmt chunk too short (%d bytes)", chunkSize)
			}
			audioFormat = binary.LittleEndian.Uint16(payload[0:2])
			numChannels = binary.LittleEndian.Uint16(payload[2:4])
			sampleRate = binary.LittleEndian.Uint32(payload[4:8])
			bitsPerSample = binary.LittleEndian.Uint16(payload[14:16])
			hasFmt = true
		case "data":
			pcmBytes = payload
			hasData = true
		}
		off += chunkSize
		if (chunkSize & 1) != 0 {
			off++ // RIFF chunks are word-aligned
		}
	}

	if !hasFmt {
		return nil, 0, fmt.Errorf("cdda: WAV missing fmt chunk")
	}
	if !hasData {
		return nil, 0, fmt.Errorf("cdda: WAV missing data chunk")
	}
	if audioFormat != 1 {
		return nil, 0, fmt.Errorf("cdda: unsupported WAV format %d (expected PCM=1)", audioFormat)
	}
	if numChannels != 1 && numChannels != 2 {
		return nil, 0, fmt.Errorf("cdda: unsupported WAV channel count %d (expected 1 or 2)", numChannels)
	}
	if bitsPerSample != 8 && bitsPerSample != 16 {
		return nil, 0, fmt.Errorf("cdda: unsupported WAV bit depth %d (expected 8 or 16)", bitsPerSample)
	}
	if sampleRate == 0 {
		return nil, 0, fmt.Errorf("cdda: invalid WAV sample rate 0")
	}

	bytesPerSample := int(bitsPerSample / 8)
	frameBytes := int(numChannels) * bytesPerSample
	numFrames := len(pcmBytes) / frameBytes
	out := make([]int16, numFrames*2)

	for i := 0; i < numFrames; i++ {
		base := i * frameBytes
		var l, r int16
		if bitsPerSample == 16 {
			l = int16(binary.LittleEndian.Uint16(pcmBytes[base : base+2]))
			if numChannels == 2 {
				r = int16(binary.LittleEndian.Uint16(pcmBytes[base+2 : base+4]))
			} else {
				r = l
			}
		} else {
			// 8-bit WAV PCM is unsigned [0..255], centered at 128.
			l = int16(int(pcmBytes[base])-128) << 8
			if numChannels == 2 {
				r = int16(int(pcmBytes[base+1])-128) << 8
			} else {
				r = l
			}
		}
		out[i*2] = l
		out[i*2+1] = r
	}

	return out, int(sampleRate), nil
}

// CDDAPlayer is a pure-Go frame-locked software CD-DA audio streamer mixed directly
// inside AudioMixer alongside SN76489 PSG, YM2612 FM, XGM, and RF5C164 PCM.
type CDDAPlayer struct {
	mu                sync.Mutex
	outSampleRate     float64
	srcSampleRate     float64
	samples           []int16
	numFrames         int
	pos               float64
	step              float64
	playing           bool
	paused            bool
	loop              bool
	vol               float64
	targetVol         float64
	fadeStepPerSample float64
	gain              float64
}

// NewCDDAPlayer constructs an idle software CD-DA streamer targeting outSampleRate Hz.
func NewCDDAPlayer(outSampleRate int) *CDDAPlayer {
	if outSampleRate <= 0 {
		outSampleRate = psgDefaultSR
	}
	return &CDDAPlayer{
		outSampleRate: float64(outSampleRate),
		srcSampleRate: float64(outSampleRate),
		step:          1.0,
		vol:           1.0,
		targetVol:     1.0,
		gain:          cddaDefaultMixGain,
	}
}

// PlayWAV decodes wavData (44.1 kHz stereo WAV or compatible PCM WAV) and starts playback.
func (p *CDDAPlayer) PlayWAV(wavData []byte, loop bool) error {
	pcm, sr, err := DecodeWAVPCM16Stereo(wavData)
	if err != nil {
		return err
	}
	return p.PlayPCM16(pcm, sr, loop)
}

// PlayPCM16 loads interleaved stereo 16-bit PCM samples at srcSampleRate Hz and starts playback.
func (p *CDDAPlayer) PlayPCM16(samples []int16, srcSampleRate int, loop bool) error {
	if len(samples) < 2 {
		return errors.New("cdda: PCM buffer must contain at least one stereo frame")
	}
	if len(samples)%2 != 0 {
		return fmt.Errorf("cdda: stereo PCM sample count must be even (got %d)", len(samples))
	}
	if srcSampleRate <= 0 {
		return fmt.Errorf("cdda: invalid source sample rate %d", srcSampleRate)
	}
	numFrames := len(samples) / 2
	copied := make([]int16, len(samples))
	copy(copied, samples)

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.outSampleRate <= 0 {
		return errors.New("cdda: player output sample rate is not initialized (use NewCDDAPlayer)")
	}
	p.samples = copied
	p.numFrames = numFrames
	p.srcSampleRate = float64(srcSampleRate)
	p.step = p.srcSampleRate / p.outSampleRate
	p.pos = 0
	p.playing = true
	p.paused = false
	p.loop = loop
	p.vol = 1.0
	p.targetVol = 1.0
	p.fadeStepPerSample = 0
	return nil
}

// Stop halts CD-DA playback and resets the playback cursor.
func (p *CDDAPlayer) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.playing = false
	p.paused = false
	p.loop = false
	p.pos = 0
	p.samples = nil
	p.numFrames = 0
}

// Pause suspends active CD-DA playback while preserving the playback cursor.
func (p *CDDAPlayer) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.playing {
		p.paused = true
	}
}

// Resume resumes a previously paused CD-DA track.
func (p *CDDAPlayer) Resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.playing {
		p.paused = false
	}
}

// Fade ramps CD-DA output volume toward level (0x0000=silent .. 0x0400=full) at Sega CD BIOS
// FDRCHG rate (units per 1/75s CD sector; rate == 0 or >= 0x0400 snaps immediately).
func (p *CDDAPlayer) Fade(level uint16, rate uint16) {
	if level > cddaMaxFadeLevel {
		level = cddaMaxFadeLevel
	}
	target := float64(level) / float64(cddaMaxFadeLevel)

	p.mu.Lock()
	defer p.mu.Unlock()
	p.targetVol = target
	if rate == 0 || rate >= cddaMaxFadeLevel || p.outSampleRate <= 0 {
		p.vol = target
		p.fadeStepPerSample = 0
		return
	}
	p.fadeStepPerSample = (float64(rate) / float64(cddaMaxFadeLevel)) * cddaSectorsPerSec / p.outSampleRate
}

// IsPlaying reports whether a CD-DA track is actively playing (and not paused).
func (p *CDDAPlayer) IsPlaying() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.playing && !p.paused
}

// IsPaused reports whether a CD-DA track is loaded and currently paused.
func (p *CDDAPlayer) IsPaused() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.playing && p.paused
}

// IsLooping reports whether the active CD-DA track is configured to loop.
func (p *CDDAPlayer) IsLooping() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.playing && p.loop
}

// Volume returns the current linear CD-DA fader volume in [0.0, 1.0].
func (p *CDDAPlayer) Volume() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.vol
}

func (p *CDDAPlayer) stepStereoF32Locked() (float32, float32) {
	if !p.playing || p.paused || p.numFrames == 0 {
		return 0, 0
	}

	if p.fadeStepPerSample > 0 {
		if p.vol < p.targetVol {
			p.vol += p.fadeStepPerSample
			if p.vol >= p.targetVol {
				p.vol = p.targetVol
				p.fadeStepPerSample = 0
			}
		} else if p.vol > p.targetVol {
			p.vol -= p.fadeStepPerSample
			if p.vol <= p.targetVol {
				p.vol = p.targetVol
				p.fadeStepPerSample = 0
			}
		} else {
			p.fadeStepPerSample = 0
		}
	}

	idx0 := int(p.pos)
	if idx0 >= p.numFrames {
		if p.loop {
			idx0 %= p.numFrames
		} else {
			p.playing = false
			p.pos = 0
			return 0, 0
		}
	}

	frac := p.pos - float64(idx0)
	l0 := float64(p.samples[idx0*2])
	r0 := float64(p.samples[idx0*2+1])
	var sampleL, sampleR float64
	if frac == 0 {
		sampleL, sampleR = l0, r0
	} else {
		idx1 := idx0 + 1
		if idx1 >= p.numFrames {
			if p.loop {
				idx1 = 0
			} else {
				idx1 = idx0
			}
		}
		l1 := float64(p.samples[idx1*2])
		r1 := float64(p.samples[idx1*2+1])
		sampleL = l0 + (l1-l0)*frac
		sampleR = r0 + (r1-r0)*frac
	}

	scale := (1.0 / 32768.0) * p.vol * p.gain
	outL := float32(sampleL * scale)
	outR := float32(sampleR * scale)

	p.pos += p.step
	if p.pos >= float64(p.numFrames) {
		if p.loop {
			p.pos = math.Mod(p.pos, float64(p.numFrames))
		} else {
			p.playing = false
			p.pos = 0
		}
	}

	return outL, outR
}

// RenderPCM16 synthesizes interleaved stereo 16-bit PCM samples from the CD-DA player alone.
func (p *CDDAPlayer) RenderPCM16(dst []int16) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := 0; i+1 < len(dst); i += 2 {
		l, r := p.stepStereoF32Locked()
		dst[i] = f32ToInt16(l)
		dst[i+1] = f32ToInt16(r)
	}
}
