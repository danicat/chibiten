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

package bake

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// SN76489 PSG and YM2612 FM bytecode opcodes emitted into baked audio streams.
const (
	PSGOpEnd      uint8 = 0x00 // End of stream
	PSGOpLoop     uint8 = 0x01 // + uint16 big-endian byte offset to loop back to
	PSGOpWait     uint8 = 0x02 // + uint8 frames (1..255 NTSC 60 Hz VBlanks)
	PSGOpTone     uint8 = 0x03 // + ch (0..2), periodHi, periodLo, atten (0..15)
	PSGOpNoise    uint8 = 0x04 // + mode (0..7), atten (0..15)
	PSGOpAtten    uint8 = 0x05 // + ch (0..3), atten (0..15)
	PSGOpSilence  uint8 = 0x06 // Silence all 4 PSG channels
	FMOpPatchLoad uint8 = 0x07 // + ch (0..5), fbAlg, pan, 4x7 op bytes (31 payload bytes)
	FMOpNoteOn    uint8 = 0x08 // + ch (0..5), blockFnumHi, fnumLo, vel (0..127)
	FMOpNoteOff   uint8 = 0x09 // + ch (0..5)
	FMOpPan       uint8 = 0x0A // + ch (0..5), pan (0xC0=LR, 0x80=L, 0x40=R, 0x00=mute)
	FMOpSilence   uint8 = 0x0B // Silence all 6 FM channels
)

const (
	ntscPSGClockHz     = 3579545.0
	ntscYM2612ClockHz  = 7670454.0
	vgmSamplesPerFrame = 735 // 44100 / 60 Hz NTSC
)

type jsonFMPatch struct {
	Name string          `json:"name,omitempty"`
	ID   string          `json:"id,omitempty"`
	Alg  int             `json:"alg"`
	FB   int             `json:"fb"`
	Pan  json.RawMessage `json:"pan,omitempty"`
	AMS  int             `json:"ams,omitempty"`
	PMS  int             `json:"pms,omitempty"`
	Ops  []jsonFMOp      `json:"ops"`
}

type jsonFMOp struct {
	DT  int `json:"dt"`
	Mul int `json:"mul"`
	TL  int `json:"tl"`
	RS  int `json:"rs"`
	AR  int `json:"ar"`
	AM  int `json:"am"`
	D1R int `json:"d1r"`
	D2R int `json:"d2r"`
	D1L int `json:"d1l"`
	RR  int `json:"rr"`
	SSG int `json:"ssg"`
}

type jsonPatchTable struct {
	byIndex []jsonFMPatch
	byName  map[string]int
}

func (t *jsonPatchTable) UnmarshalJSON(raw []byte) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	t.byName = make(map[string]int)
	if strings.HasPrefix(trimmed, "[") {
		var list []jsonFMPatch
		if err := json.Unmarshal(raw, &list); err != nil {
			return err
		}
		t.byIndex = list
		for i, p := range list {
			if p.Name != "" {
				t.byName[p.Name] = i
			}
			if p.ID != "" {
				t.byName[p.ID] = i
			}
		}
		return nil
	}
	var m map[string]jsonFMPatch
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		p := m[k]
		if p.Name == "" {
			p.Name = k
		}
		t.byIndex = append(t.byIndex, p)
		t.byName[k] = i
		if p.ID != "" {
			t.byName[p.ID] = i
		}
	}
	return nil
}

type jsonAudioSeq struct {
	Channel     int              `json:"channel,omitempty"`
	Loop        bool             `json:"loop,omitempty"`
	LoopFrame   *int             `json:"loop_frame,omitempty"`
	TotalFrames int              `json:"total_frames,omitempty"`
	Patches     jsonPatchTable   `json:"patches,omitempty"`
	Events      []jsonAudioEvent `json:"events,omitempty"`
	Notes       []jsonAudioNote  `json:"notes,omitempty"`
}

type jsonAudioEvent struct {
	Frame     *int            `json:"frame,omitempty"`
	Wait      int             `json:"wait,omitempty"`
	Frames    int             `json:"frames,omitempty"`
	LoopPoint bool            `json:"loop_point,omitempty"`
	Op        string          `json:"op,omitempty"`
	Type      string          `json:"type,omitempty"`
	Chip      string          `json:"chip,omitempty"`
	Channel   *int            `json:"channel,omitempty"`
	Ch        *int            `json:"ch,omitempty"`
	Note      string          `json:"note,omitempty"`
	FreqHz    float64         `json:"freq_hz,omitempty"`
	Freq      float64         `json:"freq,omitempty"`
	Period    *int            `json:"period,omitempty"`
	Vol       *int            `json:"vol,omitempty"`
	Atten     *int            `json:"atten,omitempty"`
	NoiseMode *int            `json:"noise_mode,omitempty"`
	Silence   bool            `json:"silence,omitempty"`
	Patch     json.RawMessage `json:"patch,omitempty"`
	Block     *int            `json:"block,omitempty"`
	Fnum      *int            `json:"fnum,omitempty"`
	Vel       *int            `json:"vel,omitempty"`
	Pan       json.RawMessage `json:"pan,omitempty"`
	NoteOff   bool            `json:"note_off,omitempty"`
}

type jsonAudioNote struct {
	Channel   *int    `json:"channel,omitempty"`
	Note      string  `json:"note,omitempty"`
	FreqHz    float64 `json:"freq_hz,omitempty"`
	Freq      float64 `json:"freq,omitempty"`
	Period    *int    `json:"period,omitempty"`
	Frames    int     `json:"frames,omitempty"`
	Wait      int     `json:"wait,omitempty"`
	Vol       *int    `json:"vol,omitempty"`
	Atten     *int    `json:"atten,omitempty"`
	Envelope  []int   `json:"envelope,omitempty"`
	NoiseMode *int    `json:"noise_mode,omitempty"`
}

func bakeAudioAsset(spec AudioSpec, sceneID uint16, baseDir string, alloc allocAssetFn) (*BakedAudio, error) {
	if strings.TrimSpace(spec.Path) == "" {
		return nil, fmt.Errorf("bake: audio %q has empty path", spec.Name)
	}
	fullPath := spec.Path
	if !filepath.IsAbs(fullPath) {
		fullPath = filepath.Join(baseDir, fullPath)
	}
	raw, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, fmt.Errorf("bake: read audio %q: %w", spec.Path, err)
	}

	assetID, constName, err := alloc("Asset", spec.Name, KindAudio, sceneID)
	if err != nil {
		return nil, err
	}

	// Decompress .vgz or gzip-compressed VGM if present.
	ext := strings.ToLower(filepath.Ext(spec.Path))
	if ext == ".vgz" || (len(raw) >= 2 && raw[0] == 0x1F && raw[1] == 0x8B) {
		gr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("bake: open gzip audio %q: %w", spec.Path, err)
		}
		decompressed, err := io.ReadAll(gr)
		_ = gr.Close()
		if err != nil {
			return nil, fmt.Errorf("bake: decompress audio %q: %w", spec.Path, err)
		}
		raw = decompressed
	}

	var stream []byte
	var frameCount uint32
	var loopOff uint32
	var hasLoop bool

	if ext == ".vgm" || ext == ".vgz" || (len(raw) >= 4 && string(raw[:4]) == "Vgm ") {
		stream, frameCount, loopOff, hasLoop, err = compileVGMAudio(raw, spec.Path, spec.Loop)
		if err != nil {
			return nil, err
		}
	} else {
		stream, frameCount, loopOff, hasLoop, err = compileJSONAudio(raw, spec.Path, spec.Loop)
		if err != nil {
			return nil, err
		}
	}

	return &BakedAudio{
		AssetID:    assetID,
		ConstName:  constName,
		Name:       spec.Name,
		SceneID:    sceneID,
		Data:       stream,
		FrameCount: frameCount,
		LoopOffset: loopOff,
		HasLoop:    hasLoop,
	}, nil
}

func compileJSONAudio(raw []byte, filename string, loopOverride *bool) (stream []byte, frameCount uint32, loopOff uint32, hasLoop bool, err error) {
	var seq jsonAudioSeq
	if err := json.Unmarshal(raw, &seq); err != nil {
		return nil, 0, 0, false, fmt.Errorf("bake: parse JSON audio %q: %w", filename, err)
	}
	if len(seq.Events) == 0 && len(seq.Notes) == 0 {
		return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q contains neither events nor notes", filename)
	}

	if isFMScore(&seq) {
		return compileFMAndPSGAudio(&seq, filename, loopOverride)
	}

	if seq.Channel < 0 || seq.Channel > 3 {
		return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q default channel %d out of range 0..3", filename, seq.Channel)
	}

	hasLoop = seq.Loop
	if loopOverride != nil {
		hasLoop = *loopOverride
	}

	for i, ev := range seq.Events {
		wait := ev.Wait
		if wait == 0 && ev.Frames > 0 {
			wait = ev.Frames
		}
		if wait < 0 {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] negative wait %d", filename, i, wait)
		}
		if wait > 0 {
			stream = emitWaitFrames(stream, wait)
			frameCount += uint32(wait)
		}
		if ev.Silence {
			stream = append(stream, PSGOpSilence)
			continue
		}
		ch := seq.Channel
		if ev.Channel != nil {
			ch = *ev.Channel
		}
		if ch < 0 || ch > 3 {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] channel %d out of range 0..3", filename, i, ch)
		}
		if ev.NoiseMode != nil {
			ch = 3
		}
		atten, hasAtten, err := resolveJSONAtten(ev.Vol, ev.Atten, true)
		if err != nil {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d]: %w", filename, i, err)
		}

		if ch == 3 {
			if ev.NoiseMode != nil {
				m := *ev.NoiseMode
				if m < 0 || m > 7 {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] noise_mode %d out of range 0..7", filename, i, m)
				}
				stream = append(stream, PSGOpNoise, uint8(m), atten)
			} else if hasAtten {
				stream = append(stream, PSGOpAtten, 3, atten)
			}
			continue
		}

		period, isRest, hasPitch, err := resolveJSONPitch(ev.Note, firstPositiveFloat(ev.FreqHz, ev.Freq), ev.Period)
		if err != nil {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d]: %w", filename, i, err)
		}
		if isRest {
			stream = append(stream, PSGOpAtten, uint8(ch), 0x0F)
			continue
		}
		if hasPitch {
			stream = append(stream, PSGOpTone, uint8(ch), byte(period>>8), byte(period), atten)
		} else if hasAtten {
			stream = append(stream, PSGOpAtten, uint8(ch), atten)
		}
	}

	for i, n := range seq.Notes {
		frames := n.Frames
		if frames == 0 && n.Wait > 0 {
			frames = n.Wait
		}
		if frames <= 0 {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q note[%d] frames must be > 0", filename, i)
		}
		ch := seq.Channel
		if n.Channel != nil {
			ch = *n.Channel
		}
		if ch < 0 || ch > 3 {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q note[%d] channel %d out of range 0..3", filename, i, ch)
		}
		if n.NoiseMode != nil {
			ch = 3
		}

		baseAtten, _, err := resolveJSONAtten(n.Vol, n.Atten, true)
		if err != nil {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q note[%d]: %w", filename, i, err)
		}

		if len(n.Envelope) > 0 {
			for step, v := range n.Envelope {
				if v < 0 || v > 15 {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q note[%d] envelope[%d]=%d out of range 0..15", filename, i, step, v)
				}
			}
			baseAtten = uint8(15 - n.Envelope[0])
		}

		if ch == 3 {
			mode := 4
			if n.NoiseMode != nil {
				mode = *n.NoiseMode
			}
			if mode < 0 || mode > 7 {
				return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q note[%d] noise_mode %d out of range 0..7", filename, i, mode)
			}
			stream = append(stream, PSGOpNoise, uint8(mode), baseAtten)
			if len(n.Envelope) > 1 {
				stream, frameCount = emitEnvelopeSteps(stream, frameCount, 3, n.Envelope, frames)
			} else {
				stream = emitWaitFrames(stream, frames)
				frameCount += uint32(frames)
			}
			continue
		}

		period, isRest, hasPitch, err := resolveJSONPitch(n.Note, firstPositiveFloat(n.FreqHz, n.Freq), n.Period)
		if err != nil {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q note[%d]: %w", filename, i, err)
		}
		if isRest || !hasPitch {
			stream = append(stream, PSGOpAtten, uint8(ch), 0x0F)
			stream = emitWaitFrames(stream, frames)
			frameCount += uint32(frames)
			continue
		}
		stream = append(stream, PSGOpTone, uint8(ch), byte(period>>8), byte(period), baseAtten)
		if len(n.Envelope) > 1 {
			stream, frameCount = emitEnvelopeSteps(stream, frameCount, uint8(ch), n.Envelope, frames)
		} else {
			stream = emitWaitFrames(stream, frames)
			frameCount += uint32(frames)
		}
	}

	if hasLoop {
		stream = append(stream, PSGOpLoop, 0, 0)
	} else {
		stream = append(stream, PSGOpEnd)
	}
	return stream, frameCount, 0, hasLoop, nil
}

func emitEnvelopeSteps(stream []byte, frameCount uint32, ch uint8, env []int, totalFrames int) ([]byte, uint32) {
	steps := len(env)
	framesPerStep := totalFrames / steps
	if framesPerStep < 1 {
		framesPerStep = 1
	}
	remaining := totalFrames
	for i := 0; i < steps && remaining > 0; i++ {
		if i > 0 {
			atten := uint8(15 - env[i])
			stream = append(stream, PSGOpAtten, ch, atten)
		}
		wait := framesPerStep
		if i == steps-1 || wait > remaining {
			wait = remaining
		}
		stream = emitWaitFrames(stream, wait)
		frameCount += uint32(wait)
		remaining -= wait
	}
	return stream, frameCount
}

func resolveJSONAtten(vol, atten *int, defaultLoud bool) (uint8, bool, error) {
	if vol != nil && atten != nil {
		return 0, false, fmt.Errorf("specify either vol or atten, not both")
	}
	if atten != nil {
		if *atten < 0 || *atten > 15 {
			return 0, false, fmt.Errorf("atten %d out of range 0..15", *atten)
		}
		return uint8(*atten), true, nil
	}
	if vol != nil {
		if *vol < 0 || *vol > 15 {
			return 0, false, fmt.Errorf("vol %d out of range 0..15", *vol)
		}
		return uint8(15 - *vol), true, nil
	}
	if defaultLoud {
		return 3, false, nil // Default vol 12 (atten 3).
	}
	return 0x0F, false, nil
}

func resolveJSONPitch(note string, freqHz float64, period *int) (uint16, bool, bool, error) {
	if period != nil {
		if *period < 0 || *period > 1023 {
			return 0, false, false, fmt.Errorf("period %d out of range 0..1023", *period)
		}
		return uint16(*period), false, true, nil
	}
	trimmed := strings.TrimSpace(note)
	if trimmed != "" {
		upper := strings.ToUpper(trimmed)
		if upper == "R" || upper == "REST" || upper == "-" {
			return 0, true, false, nil
		}
		p, err := parseNoteToPeriod(trimmed)
		if err != nil {
			return 0, false, false, err
		}
		return p, false, true, nil
	}
	if freqHz > 0 {
		p, err := freqToPeriod(freqHz)
		if err != nil {
			return 0, false, false, err
		}
		return p, false, true, nil
	}
	return 0, false, false, nil
}

func parseNoteToPeriod(note string) (uint16, error) {
	freq, _, err := parseNoteToFreqOctave(note)
	if err != nil {
		return 0, err
	}
	return freqToPeriod(freq)
}

func parseNoteToFreqOctave(note string) (freq float64, octave int, err error) {
	s := strings.TrimSpace(note)
	if len(s) < 2 {
		return 0, 0, fmt.Errorf("invalid note %q", note)
	}
	base := strings.ToUpper(s[:1])
	var semi int
	switch base {
	case "C":
		semi = 0
	case "D":
		semi = 2
	case "E":
		semi = 4
	case "F":
		semi = 5
	case "G":
		semi = 7
	case "A":
		semi = 9
	case "B":
		semi = 11
	default:
		return 0, 0, fmt.Errorf("invalid note letter in %q", note)
	}

	idx := 1
	if idx < len(s) {
		switch s[idx] {
		case '#':
			semi++
			idx++
		case 'b', 'B':
			semi--
			idx++
		}
	}
	octave, err = strconv.Atoi(s[idx:])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid octave in note %q", note)
	}
	midi := (octave+1)*12 + semi
	freq = 440.0 * math.Pow(2.0, float64(midi-69)/12.0)
	return freq, octave, nil
}

func freqToYM2612(freqHz float64, preferredBlock int) (block uint8, fnum uint16, err error) {
	if freqHz <= 0 || math.IsNaN(freqHz) || math.IsInf(freqHz, 0) {
		return 0, 0, fmt.Errorf("invalid FM frequency %g Hz", freqHz)
	}
	b := preferredBlock
	if b < 0 {
		b = 0
	}
	if b > 7 {
		b = 7
	}
	for {
		fn := int(math.Round(freqHz * 144.0 * math.Exp2(float64(21-b)) / ntscYM2612ClockHz))
		if fn >= 1 && fn <= 2047 {
			return uint8(b), uint16(fn), nil
		}
		if fn > 2047 && b < 7 {
			b++
			continue
		}
		if fn < 1 && b > 0 {
			b--
			continue
		}
		return 0, 0, fmt.Errorf("frequency %.2f Hz out of YM2612 (block, fnum) range", freqHz)
	}
}

func freqToPeriod(freqHz float64) (uint16, error) {
	if freqHz <= 0 || math.IsNaN(freqHz) || math.IsInf(freqHz, 0) {
		return 0, fmt.Errorf("invalid frequency %g Hz", freqHz)
	}
	p := int(math.Round(ntscPSGClockHz / (32.0 * freqHz)))
	if p < 1 || p > 1023 {
		return 0, fmt.Errorf("frequency %.2f Hz yields SN76489 divider %d out of range 1..1023", freqHz, p)
	}
	return uint16(p), nil
}

func emitWaitFrames(stream []byte, frames int) []byte {
	for frames > 0 {
		step := frames
		if step > 255 {
			step = 255
		}
		stream = append(stream, PSGOpWait, uint8(step))
		frames -= step
	}
	return stream
}

func firstPositiveFloat(a, b float64) float64 {
	if a > 0 {
		return a
	}
	return b
}

// compileVGMAudio parses a standard VGM SN76489 stream (v1.00+) and compiles
// PSG writes and sample waits into compact 60 Hz frame-locked opcodes.
func compileVGMAudio(raw []byte, filename string, loopOverride *bool) (stream []byte, frameCount uint32, loopOff uint32, hasLoop bool, err error) {
	if len(raw) < 0x40 || string(raw[:4]) != "Vgm " {
		return nil, 0, 0, false, fmt.Errorf("bake: %q is not a valid VGM file (missing 'Vgm ' header)", filename)
	}
	version := binary.LittleEndian.Uint32(raw[0x08:0x0C])
	psgClock := binary.LittleEndian.Uint32(raw[0x0C:0x10])

	loopRel := binary.LittleEndian.Uint32(raw[0x1C:0x20])
	loopVGMOff := 0
	if loopRel != 0 {
		loopVGMOff = 0x1C + int(loopRel)
	}

	dataStart := 0x40
	if version >= 0x150 {
		rel := binary.LittleEndian.Uint32(raw[0x34:0x38])
		if rel != 0 {
			dataStart = 0x34 + int(rel)
		}
	}
	if dataStart < 0x40 || dataStart >= len(raw) {
		return nil, 0, 0, false, fmt.Errorf("bake: VGM %q invalid data offset 0x%X", filename, dataStart)
	}

	type vgmPSGState struct {
		latchedCh      uint8
		latchedIsAtten bool
		tonePeriod     [3]uint16
		toneAtten      [3]uint8
		noiseMode      uint8
		noiseAtten     uint8

		toneFreqDirty   [3]bool
		toneAttenDirty  [3]bool
		noiseModeDirty  bool
		noiseAttenDirty bool
	}
	st := vgmPSGState{
		toneAtten:  [3]uint8{0x0F, 0x0F, 0x0F},
		noiseAtten: 0x0F,
	}

	flushDirty := func() {
		for ch := uint8(0); ch < 3; ch++ {
			if st.toneFreqDirty[ch] {
				p := st.tonePeriod[ch]
				stream = append(stream, PSGOpTone, ch, byte(p>>8), byte(p), st.toneAtten[ch])
				st.toneFreqDirty[ch] = false
				st.toneAttenDirty[ch] = false
			} else if st.toneAttenDirty[ch] {
				stream = append(stream, PSGOpAtten, ch, st.toneAtten[ch])
				st.toneAttenDirty[ch] = false
			}
		}
		if st.noiseModeDirty {
			stream = append(stream, PSGOpNoise, st.noiseMode, st.noiseAtten)
			st.noiseModeDirty = false
			st.noiseAttenDirty = false
		} else if st.noiseAttenDirty {
			stream = append(stream, PSGOpAtten, 3, st.noiseAtten)
			st.noiseAttenDirty = false
		}
	}

	var sampleAccum int
	flushSamples := func(samples int) {
		sampleAccum += samples
		if sampleAccum >= vgmSamplesPerFrame {
			flushDirty()
			frames := sampleAccum / vgmSamplesPerFrame
			sampleAccum %= vgmSamplesPerFrame
			stream = emitWaitFrames(stream, frames)
			frameCount += uint32(frames)
		}
	}

	sawPSG := false
	recordedLoop := false
	pos := dataStart
	for pos < len(raw) {
		if loopVGMOff != 0 && !recordedLoop && pos == loopVGMOff {
			flushDirty()
			loopOff = uint32(len(stream))
			recordedLoop = true
		}

		cmd := raw[pos]
		pos++

		switch {
		case cmd == 0x50:
			if pos >= len(raw) {
				return nil, 0, 0, false, fmt.Errorf("bake: VGM %q truncated PSG command at 0x%X", filename, pos-1)
			}
			val := raw[pos]
			pos++
			sawPSG = true
			if (val & 0x80) != 0 {
				ch := (val >> 5) & 0x03
				isAtten := (val & 0x10) != 0
				data4 := val & 0x0F
				st.latchedCh = ch
				st.latchedIsAtten = isAtten
				if isAtten {
					if ch < 3 {
						st.toneAtten[ch] = data4
						st.toneAttenDirty[ch] = true
					} else {
						st.noiseAtten = data4
						st.noiseAttenDirty = true
					}
				} else {
					if ch < 3 {
						st.tonePeriod[ch] = (st.tonePeriod[ch] & 0x03F0) | uint16(data4)
						st.toneFreqDirty[ch] = true
					} else {
						st.noiseMode = data4 & 0x07
						st.noiseModeDirty = true
					}
				}
			} else {
				data6 := val & 0x3F
				if st.latchedIsAtten {
					if st.latchedCh < 3 {
						st.toneAtten[st.latchedCh] = data6 & 0x0F
						st.toneAttenDirty[st.latchedCh] = true
					} else {
						st.noiseAtten = data6 & 0x0F
						st.noiseAttenDirty = true
					}
				} else {
					if st.latchedCh < 3 {
						st.tonePeriod[st.latchedCh] = (uint16(data6) << 4) | (st.tonePeriod[st.latchedCh] & 0x0F)
						st.toneFreqDirty[st.latchedCh] = true
					} else {
						st.noiseMode = data6 & 0x07
						st.noiseModeDirty = true
					}
				}
			}

		case cmd == 0x4F || cmd == 0x30:
			if pos >= len(raw) {
				return nil, 0, 0, false, fmt.Errorf("bake: VGM %q truncated 1-byte command 0x%02X at 0x%X", filename, cmd, pos-1)
			}
			pos++

		case cmd >= 0x51 && cmd <= 0x5F:
			if pos+2 > len(raw) {
				return nil, 0, 0, false, fmt.Errorf("bake: VGM %q truncated 2-byte chip command 0x%02X at 0x%X", filename, cmd, pos-1)
			}
			pos += 2

		case cmd == 0x61:
			if pos+2 > len(raw) {
				return nil, 0, 0, false, fmt.Errorf("bake: VGM %q truncated 0x61 wait at 0x%X", filename, pos-1)
			}
			samples := int(binary.LittleEndian.Uint16(raw[pos : pos+2]))
			pos += 2
			flushSamples(samples)

		case cmd == 0x62:
			flushSamples(735)

		case cmd == 0x63:
			flushSamples(882)

		case cmd == 0x66:
			pos = len(raw)

		case cmd == 0x67:
			if pos+6 > len(raw) || raw[pos] != 0x66 {
				return nil, 0, 0, false, fmt.Errorf("bake: VGM %q malformed 0x67 data block at 0x%X", filename, pos-1)
			}
			blockLen := int(binary.LittleEndian.Uint32(raw[pos+2 : pos+6]))
			pos += 6
			if pos+blockLen > len(raw) {
				return nil, 0, 0, false, fmt.Errorf("bake: VGM %q truncated 0x67 data block at 0x%X", filename, pos-7)
			}
			pos += blockLen

		case cmd >= 0x70 && cmd <= 0x7F:
			flushSamples(int(cmd&0x0F) + 1)

		case cmd >= 0x80 && cmd <= 0x8F:
			flushSamples(int(cmd & 0x0F))

		case cmd == 0xE0:
			if pos+4 > len(raw) {
				return nil, 0, 0, false, fmt.Errorf("bake: VGM %q truncated 0xE0 seek at 0x%X", filename, pos-1)
			}
			pos += 4

		default:
			return nil, 0, 0, false, fmt.Errorf("bake: VGM %q unsupported command 0x%02X at 0x%X", filename, cmd, pos-1)
		}
	}

	if !sawPSG && psgClock == 0 {
		return nil, 0, 0, false, fmt.Errorf("bake: VGM %q contains no SN76489 PSG commands or PSG clock", filename)
	}
	if !sawPSG {
		return nil, 0, 0, false, fmt.Errorf("bake: VGM %q contains zero SN76489 PSG writes", filename)
	}

	flushDirty()
	if sampleAccum > 0 {
		stream = emitWaitFrames(stream, 1)
		frameCount++
	}

	hasLoop = recordedLoop
	if loopOverride != nil {
		hasLoop = *loopOverride
		if hasLoop && !recordedLoop {
			loopOff = 0
		}
	}
	if hasLoop {
		if loopOff > 0xFFFF {
			return nil, 0, 0, false, fmt.Errorf("bake: VGM %q loop offset %d exceeds uint16 bytecode limit", filename, loopOff)
		}
		stream = append(stream, PSGOpLoop, byte(loopOff>>8), byte(loopOff))
	} else {
		stream = append(stream, PSGOpEnd)
	}
	return stream, frameCount, loopOff, hasLoop, nil
}

func isFMScore(seq *jsonAudioSeq) bool {
	if len(seq.Patches.byIndex) > 0 || seq.LoopFrame != nil || seq.TotalFrames > 0 {
		return true
	}
	for _, ev := range seq.Events {
		if ev.Frame != nil || ev.LoopPoint || ev.Op != "" || ev.Type != "" || ev.Chip != "" ||
			ev.Ch != nil || len(ev.Patch) > 0 || ev.Block != nil || ev.Fnum != nil ||
			ev.Vel != nil || len(ev.Pan) > 0 || ev.NoteOff {
			return true
		}
	}
	return false
}

type encodedFMPatch struct {
	key  string
	data [30]byte // fbAlg, pan, 4 * 7 operator register bytes
}

type compiledAudioKind uint8

const (
	caLoopPoint compiledAudioKind = iota
	caFMPatchLoad
	caFMPan
	caFMNoteOff
	caFMNoteOn
	caFMSilence
	caPSGTone
	caPSGNoise
	caPSGAtten
	caPSGSilence
)

type compiledAudioEvent struct {
	frame    int
	priority int
	origIdx  int
	kind     compiledAudioKind

	ch       uint8
	patch    encodedFMPatch
	hasPatch bool
	block    uint8
	fnum     uint16
	vel      uint8
	pan      uint8
	hasPan   bool
	period   uint16
	atten    uint8
	mode     uint8
}

func compileFMAndPSGAudio(seq *jsonAudioSeq, filename string, loopOverride *bool) (stream []byte, frameCount uint32, loopOff uint32, hasLoop bool, err error) {
	if len(seq.Notes) > 0 {
		return nil, 0, 0, false, fmt.Errorf("bake: FM+PSG JSON audio %q must use \"events\" (\"notes\" is only supported on PSG-only tracks)", filename)
	}
	if seq.TotalFrames < 0 {
		return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q total_frames %d must be >= 0", filename, seq.TotalFrames)
	}
	if seq.LoopFrame != nil && *seq.LoopFrame < 0 {
		return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q loop_frame %d must be >= 0", filename, *seq.LoopFrame)
	}

	// 1. Validate and pack YM2612 patch table.
	patches := make([]encodedFMPatch, len(seq.Patches.byIndex))
	for i, p := range seq.Patches.byIndex {
		label := fmt.Sprintf("patch[%d]", i)
		if p.Name != "" {
			label = fmt.Sprintf("patch %q", p.Name)
		}
		enc, err := encodeFMPatch(p, label)
		if err != nil {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q %w", filename, err)
		}
		enc.key = fmt.Sprintf("idx:%d", i)
		patches[i] = enc
	}

	resolvePatchRef := func(raw json.RawMessage, evIdx int) (encodedFMPatch, error) {
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" || trimmed == "null" {
			return encodedFMPatch{}, fmt.Errorf("event[%d] missing patch", evIdx)
		}
		if strings.HasPrefix(trimmed, "{") {
			var inline jsonFMPatch
			if err := json.Unmarshal(raw, &inline); err != nil {
				return encodedFMPatch{}, fmt.Errorf("event[%d] invalid inline patch: %w", evIdx, err)
			}
			enc, err := encodeFMPatch(inline, fmt.Sprintf("event[%d] inline patch", evIdx))
			if err != nil {
				return encodedFMPatch{}, err
			}
			enc.key = "inline:" + trimmed
			return enc, nil
		}
		if strings.HasPrefix(trimmed, `"`) {
			var name string
			if err := json.Unmarshal(raw, &name); err != nil {
				return encodedFMPatch{}, fmt.Errorf("event[%d] invalid patch name: %w", evIdx, err)
			}
			if idx, ok := seq.Patches.byName[name]; ok {
				return patches[idx], nil
			}
			if idx, err := strconv.Atoi(name); err == nil && idx >= 0 && idx < len(patches) {
				return patches[idx], nil
			}
			return encodedFMPatch{}, fmt.Errorf("event[%d] references unknown patch %q", evIdx, name)
		}
		var idx int
		if err := json.Unmarshal(raw, &idx); err != nil {
			return encodedFMPatch{}, fmt.Errorf("event[%d] invalid patch reference %s: %w", evIdx, trimmed, err)
		}
		if idx < 0 || idx >= len(patches) {
			return encodedFMPatch{}, fmt.Errorf("event[%d] patch index %d out of range 0..%d", evIdx, idx, len(patches)-1)
		}
		return patches[idx], nil
	}

	// 2. Check timeline mode (absolute "frame" vs relative "wait") and compile events.
	hasAbsFrame := false
	for _, ev := range seq.Events {
		if ev.Frame != nil {
			hasAbsFrame = true
			break
		}
	}

	var compiled []compiledAudioEvent
	curFrame := 0
	explicitLoopCount := 0

	if seq.LoopFrame != nil {
		compiled = append(compiled, compiledAudioEvent{
			frame:    *seq.LoopFrame,
			priority: 0,
			origIdx:  -1,
			kind:     caLoopPoint,
		})
		explicitLoopCount++
	}

	for i, ev := range seq.Events {
		evFrame := 0
		if hasAbsFrame {
			if ev.Frame == nil {
				return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] missing \"frame\" in frame-timed score", filename, i)
			}
			if ev.Wait != 0 || ev.Frames != 0 {
				return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] cannot mix \"frame\" and \"wait\"", filename, i)
			}
			if *ev.Frame < 0 {
				return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] negative frame %d", filename, i, *ev.Frame)
			}
			evFrame = *ev.Frame
		} else {
			wait := ev.Wait
			if wait == 0 && ev.Frames > 0 {
				wait = ev.Frames
			}
			if wait < 0 {
				return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] negative wait %d", filename, i, wait)
			}
			curFrame += wait
			evFrame = curFrame
		}

		kindStr := strings.ToLower(strings.TrimSpace(ev.Type))
		if kindStr == "" {
			kindStr = strings.ToLower(strings.TrimSpace(ev.Op))
		}
		chipStr := strings.ToLower(strings.TrimSpace(ev.Chip))

		if ev.LoopPoint || kindStr == "loop" || kindStr == "loop_point" {
			explicitLoopCount++
			if explicitLoopCount > 1 {
				return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q declares multiple loop points", filename)
			}
			compiled = append(compiled, compiledAudioEvent{
				frame:    evFrame,
				priority: 0,
				origIdx:  i,
				kind:     caLoopPoint,
			})
			continue
		}

		chPtr := ev.Ch
		if chPtr == nil {
			chPtr = ev.Channel
		}

		// Determine if this event targets FM or PSG.
		isFM := chipStr == "fm" || chipStr == "ym2612" ||
			strings.HasPrefix(kindStr, "fm_") ||
			kindStr == "patch_load" || kindStr == "patch" ||
			kindStr == "note_on" || kindStr == "note_off" || kindStr == "pan" ||
			(chipStr == "" && kindStr == "" && (len(ev.Patch) > 0 || ev.Block != nil || ev.Fnum != nil || ev.Vel != nil || len(ev.Pan) > 0 || ev.NoteOff))

		if kindStr == "silence" && (chipStr == "" || chipStr == "psg") || (ev.Silence && !isFM) {
			compiled = append(compiled, compiledAudioEvent{
				frame:    evFrame,
				priority: 5,
				origIdx:  i,
				kind:     caPSGSilence,
			})
			continue
		}
		if kindStr == "fm_silence" || (kindStr == "silence" && chipStr == "fm") || (ev.Silence && isFM) {
			compiled = append(compiled, compiledAudioEvent{
				frame:    evFrame,
				priority: 5,
				origIdx:  i,
				kind:     caFMSilence,
			})
			continue
		}
		if kindStr == "silence" && chipStr == "all" {
			compiled = append(compiled,
				compiledAudioEvent{frame: evFrame, priority: 5, origIdx: i, kind: caPSGSilence},
				compiledAudioEvent{frame: evFrame, priority: 5, origIdx: i, kind: caFMSilence},
			)
			continue
		}

		if isFM {
			ch := 0
			if chPtr != nil {
				ch = *chPtr
			}
			if ch < 0 || ch > 5 {
				return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] FM channel %d out of range 0..5", filename, i, ch)
			}

			switch kindStr {
			case "fm_patch_load", "patch_load", "patch":
				p, err := resolvePatchRef(ev.Patch, i)
				if err != nil {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q %w", filename, err)
				}
				compiled = append(compiled, compiledAudioEvent{
					frame:    evFrame,
					priority: 1,
					origIdx:  i,
					kind:     caFMPatchLoad,
					ch:       uint8(ch),
					patch:    p,
					hasPatch: true,
				})
				continue

			case "fm_pan", "pan":
				pan, hasPan, err := parseFMPan(ev.Pan, 0, 0)
				if err != nil || !hasPan {
					if err == nil {
						err = fmt.Errorf("missing pan value")
					}
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d]: %w", filename, i, err)
				}
				compiled = append(compiled, compiledAudioEvent{
					frame:    evFrame,
					priority: 2,
					origIdx:  i,
					kind:     caFMPan,
					ch:       uint8(ch),
					pan:      pan,
					hasPan:   true,
				})
				continue

			case "fm_note_off", "note_off":
				compiled = append(compiled, compiledAudioEvent{
					frame:    evFrame,
					priority: 3,
					origIdx:  i,
					kind:     caFMNoteOff,
					ch:       uint8(ch),
				})
				continue
			}

			if ev.NoteOff {
				compiled = append(compiled, compiledAudioEvent{
					frame:    evFrame,
					priority: 3,
					origIdx:  i,
					kind:     caFMNoteOff,
					ch:       uint8(ch),
				})
				continue
			}

			// Infer pan-only or patch-only event when no pitch fields are present.
			hasPitchFields := ev.Block != nil || ev.Fnum != nil || strings.TrimSpace(ev.Note) != "" || ev.FreqHz > 0 || ev.Freq > 0
			if !hasPitchFields && len(ev.Patch) > 0 && kindStr == "" {
				p, err := resolvePatchRef(ev.Patch, i)
				if err != nil {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q %w", filename, err)
				}
				compiled = append(compiled, compiledAudioEvent{
					frame:    evFrame,
					priority: 1,
					origIdx:  i,
					kind:     caFMPatchLoad,
					ch:       uint8(ch),
					patch:    p,
					hasPatch: true,
				})
				continue
			}
			if !hasPitchFields && len(ev.Pan) > 0 && kindStr == "" {
				pan, hasPan, err := parseFMPan(ev.Pan, 0, 0)
				if err != nil || !hasPan {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d]: invalid pan", filename, i)
				}
				compiled = append(compiled, compiledAudioEvent{
					frame:    evFrame,
					priority: 2,
					origIdx:  i,
					kind:     caFMPan,
					ch:       uint8(ch),
					pan:      pan,
					hasPan:   true,
				})
				continue
			}

			// FM NoteOn (or rest via note="R").
			if strings.TrimSpace(ev.Note) != "" {
				up := strings.ToUpper(strings.TrimSpace(ev.Note))
				if up == "R" || up == "REST" || up == "-" {
					compiled = append(compiled, compiledAudioEvent{
						frame:    evFrame,
						priority: 3,
						origIdx:  i,
						kind:     caFMNoteOff,
						ch:       uint8(ch),
					})
					continue
				}
			}

			var block uint8
			var fnum uint16
			if ev.Block != nil || ev.Fnum != nil {
				if ev.Block == nil || ev.Fnum == nil {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] must specify both block and fnum", filename, i)
				}
				if *ev.Block < 0 || *ev.Block > 7 {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] FM block %d out of range 0..7", filename, i, *ev.Block)
				}
				if *ev.Fnum < 0 || *ev.Fnum > 2047 {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] FM fnum %d out of range 0..2047", filename, i, *ev.Fnum)
				}
				block = uint8(*ev.Block)
				fnum = uint16(*ev.Fnum)
			} else if strings.TrimSpace(ev.Note) != "" {
				freq, oct, err := parseNoteToFreqOctave(ev.Note)
				if err != nil {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d]: %w", filename, i, err)
				}
				block, fnum, err = freqToYM2612(freq, oct)
				if err != nil {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d]: %w", filename, i, err)
				}
			} else if fHz := firstPositiveFloat(ev.FreqHz, ev.Freq); fHz > 0 {
				var err error
				block, fnum, err = freqToYM2612(fHz, 4)
				if err != nil {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d]: %w", filename, i, err)
				}
			} else {
				return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] FM note_on requires block+fnum, note, or freq_hz", filename, i)
			}

			vel := uint8(127)
			if ev.Vel != nil {
				if *ev.Vel < 0 || *ev.Vel > 127 {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] vel %d out of range 0..127", filename, i, *ev.Vel)
				}
				vel = uint8(*ev.Vel)
			} else if ev.Vol != nil {
				if *ev.Vol < 0 || *ev.Vol > 15 {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] vol %d out of range 0..15", filename, i, *ev.Vol)
				}
				vel = uint8((*ev.Vol*127 + 7) / 15)
			}

			var optPatch encodedFMPatch
			hasOptPatch := false
			if len(ev.Patch) > 0 {
				optPatch, err = resolvePatchRef(ev.Patch, i)
				if err != nil {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q %w", filename, err)
				}
				hasOptPatch = true
			}
			panVal, hasOptPan, err := parseFMPan(ev.Pan, 0, 0)
			if err != nil {
				return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d]: %w", filename, i, err)
			}

			compiled = append(compiled, compiledAudioEvent{
				frame:    evFrame,
				priority: 4,
				origIdx:  i,
				kind:     caFMNoteOn,
				ch:       uint8(ch),
				patch:    optPatch,
				hasPatch: hasOptPatch,
				block:    block,
				fnum:     fnum,
				vel:      vel,
				pan:      panVal,
				hasPan:   hasOptPan,
			})
			continue
		}

		// PSG event in FM+PSG score.
		ch := seq.Channel
		if chPtr != nil {
			ch = *chPtr
		}
		if ev.NoiseMode != nil || kindStr == "psg_noise" || kindStr == "noise" {
			ch = 3
		}
		if ch < 0 || ch > 3 {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] PSG channel %d out of range 0..3", filename, i, ch)
		}
		atten, hasAtten, err := resolveJSONAtten(ev.Vol, ev.Atten, true)
		if err != nil {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d]: %w", filename, i, err)
		}
		if ch == 3 {
			if ev.NoiseMode != nil {
				m := *ev.NoiseMode
				if m < 0 || m > 7 {
					return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d] noise_mode %d out of range 0..7", filename, i, m)
				}
				compiled = append(compiled, compiledAudioEvent{
					frame:    evFrame,
					priority: 4,
					origIdx:  i,
					kind:     caPSGNoise,
					mode:     uint8(m),
					atten:    atten,
				})
			} else if hasAtten {
				compiled = append(compiled, compiledAudioEvent{
					frame:    evFrame,
					priority: 4,
					origIdx:  i,
					kind:     caPSGAtten,
					ch:       3,
					atten:    atten,
				})
			}
			continue
		}

		period, isRest, hasPitch, err := resolveJSONPitch(ev.Note, firstPositiveFloat(ev.FreqHz, ev.Freq), ev.Period)
		if err != nil {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q event[%d]: %w", filename, i, err)
		}
		if isRest {
			compiled = append(compiled, compiledAudioEvent{
				frame:    evFrame,
				priority: 3,
				origIdx:  i,
				kind:     caPSGAtten,
				ch:       uint8(ch),
				atten:    0x0F,
			})
		} else if hasPitch {
			compiled = append(compiled, compiledAudioEvent{
				frame:    evFrame,
				priority: 4,
				origIdx:  i,
				kind:     caPSGTone,
				ch:       uint8(ch),
				period:   period,
				atten:    atten,
			})
		} else if hasAtten {
			compiled = append(compiled, compiledAudioEvent{
				frame:    evFrame,
				priority: 4,
				origIdx:  i,
				kind:     caPSGAtten,
				ch:       uint8(ch),
				atten:    atten,
			})
		}
	}

	// 3. Deterministic frame-ordered sort.
	sort.SliceStable(compiled, func(i, j int) bool {
		if compiled[i].frame != compiled[j].frame {
			return compiled[i].frame < compiled[j].frame
		}
		if compiled[i].priority != compiled[j].priority {
			return compiled[i].priority < compiled[j].priority
		}
		return compiled[i].origIdx < compiled[j].origIdx
	})

	// 4. Emit ROM bytecode stream.
	emitFrame := 0
	recordedLoop := false
	var loadedPatchKey [6]string

	for _, ev := range compiled {
		if ev.frame > emitFrame {
			stream = emitWaitFrames(stream, ev.frame-emitFrame)
			emitFrame = ev.frame
		}
		switch ev.kind {
		case caLoopPoint:
			loopOff = uint32(len(stream))
			recordedLoop = true
		case caFMPatchLoad:
			stream = append(stream, FMOpPatchLoad, ev.ch)
			stream = append(stream, ev.patch.data[:]...)
			loadedPatchKey[ev.ch] = ev.patch.key
		case caFMPan:
			stream = append(stream, FMOpPan, ev.ch, ev.pan)
		case caFMNoteOff:
			stream = append(stream, FMOpNoteOff, ev.ch)
		case caFMNoteOn:
			if ev.hasPatch && loadedPatchKey[ev.ch] != ev.patch.key {
				stream = append(stream, FMOpPatchLoad, ev.ch)
				stream = append(stream, ev.patch.data[:]...)
				loadedPatchKey[ev.ch] = ev.patch.key
			}
			if ev.hasPan {
				stream = append(stream, FMOpPan, ev.ch, ev.pan)
			}
			blockFnumHi := ((ev.block & 0x07) << 3) | uint8((ev.fnum>>8)&0x07)
			fnumLo := uint8(ev.fnum & 0xFF)
			stream = append(stream, FMOpNoteOn, ev.ch, blockFnumHi, fnumLo, ev.vel)
		case caFMSilence:
			stream = append(stream, FMOpSilence)
		case caPSGTone:
			stream = append(stream, PSGOpTone, ev.ch, byte(ev.period>>8), byte(ev.period), ev.atten)
		case caPSGNoise:
			stream = append(stream, PSGOpNoise, ev.mode, ev.atten)
		case caPSGAtten:
			stream = append(stream, PSGOpAtten, ev.ch, ev.atten)
		case caPSGSilence:
			stream = append(stream, PSGOpSilence)
		}
	}

	if seq.TotalFrames > emitFrame {
		stream = emitWaitFrames(stream, seq.TotalFrames-emitFrame)
		emitFrame = seq.TotalFrames
	}
	frameCount = uint32(emitFrame)

	hasLoop = seq.Loop || recordedLoop
	if loopOverride != nil {
		hasLoop = *loopOverride
	}
	if hasLoop {
		if loopOff > 0xFFFF {
			return nil, 0, 0, false, fmt.Errorf("bake: JSON audio %q loop offset %d exceeds uint16 bytecode limit", filename, loopOff)
		}
		stream = append(stream, PSGOpLoop, byte(loopOff>>8), byte(loopOff))
	} else {
		stream = append(stream, PSGOpEnd)
	}
	return stream, frameCount, loopOff, hasLoop, nil
}

func encodeFMPatch(p jsonFMPatch, label string) (encodedFMPatch, error) {
	var out encodedFMPatch
	if p.Alg < 0 || p.Alg > 7 {
		return out, fmt.Errorf("%s alg %d out of range 0..7", label, p.Alg)
	}
	if p.FB < 0 || p.FB > 7 {
		return out, fmt.Errorf("%s fb %d out of range 0..7", label, p.FB)
	}
	if len(p.Ops) != 4 {
		return out, fmt.Errorf("%s must declare exactly 4 operators, got %d", label, len(p.Ops))
	}
	panByte, _, err := parseFMPan(p.Pan, p.AMS, p.PMS)
	if err != nil {
		return out, fmt.Errorf("%s: %w", label, err)
	}

	out.data[0] = uint8(((p.FB & 0x07) << 3) | (p.Alg & 0x07))
	out.data[1] = panByte

	for i, op := range p.Ops {
		if op.DT < 0 || op.DT > 7 {
			return out, fmt.Errorf("%s op[%d] dt %d out of range 0..7", label, i, op.DT)
		}
		if op.Mul < 0 || op.Mul > 15 {
			return out, fmt.Errorf("%s op[%d] mul %d out of range 0..15", label, i, op.Mul)
		}
		if op.TL < 0 || op.TL > 127 {
			return out, fmt.Errorf("%s op[%d] tl %d out of range 0..127", label, i, op.TL)
		}
		if op.RS < 0 || op.RS > 3 {
			return out, fmt.Errorf("%s op[%d] rs %d out of range 0..3", label, i, op.RS)
		}
		if op.AR < 0 || op.AR > 31 {
			return out, fmt.Errorf("%s op[%d] ar %d out of range 0..31", label, i, op.AR)
		}
		if op.AM < 0 || op.AM > 1 {
			return out, fmt.Errorf("%s op[%d] am %d out of range 0..1", label, i, op.AM)
		}
		if op.D1R < 0 || op.D1R > 31 {
			return out, fmt.Errorf("%s op[%d] d1r %d out of range 0..31", label, i, op.D1R)
		}
		if op.D2R < 0 || op.D2R > 31 {
			return out, fmt.Errorf("%s op[%d] d2r %d out of range 0..31", label, i, op.D2R)
		}
		if op.D1L < 0 || op.D1L > 15 {
			return out, fmt.Errorf("%s op[%d] d1l %d out of range 0..15", label, i, op.D1L)
		}
		if op.RR < 0 || op.RR > 15 {
			return out, fmt.Errorf("%s op[%d] rr %d out of range 0..15", label, i, op.RR)
		}
		if op.SSG < 0 || op.SSG > 15 {
			return out, fmt.Errorf("%s op[%d] ssg %d out of range 0..15", label, i, op.SSG)
		}
		off := 2 + i*7
		out.data[off+0] = uint8(((op.DT & 0x07) << 4) | (op.Mul & 0x0F))
		out.data[off+1] = uint8(op.TL & 0x7F)
		out.data[off+2] = uint8(((op.RS & 0x03) << 6) | (op.AR & 0x1F))
		out.data[off+3] = uint8(((op.AM & 0x01) << 7) | (op.D1R & 0x1F))
		out.data[off+4] = uint8(op.D2R & 0x1F)
		out.data[off+5] = uint8(((op.D1L & 0x0F) << 4) | (op.RR & 0x0F))
		out.data[off+6] = uint8(op.SSG & 0x0F)
	}
	return out, nil
}

func parseFMPan(raw json.RawMessage, ams, pms int) (uint8, bool, error) {
	if ams < 0 || ams > 3 {
		return 0, false, fmt.Errorf("ams %d out of range 0..3", ams)
	}
	if pms < 0 || pms > 7 {
		return 0, false, fmt.Errorf("pms %d out of range 0..7", pms)
	}
	modBits := uint8(((ams & 0x03) << 4) | (pms & 0x07))
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0xC0 | modBits, false, nil
	}
	if strings.HasPrefix(trimmed, `"`) {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return 0, false, fmt.Errorf("invalid pan string: %w", err)
		}
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "", "lr", "both", "center", "c":
			return 0xC0 | modBits, true, nil
		case "l", "left":
			return 0x80 | modBits, true, nil
		case "r", "right":
			return 0x40 | modBits, true, nil
		case "off", "mute", "none":
			return 0x00 | modBits, true, nil
		default:
			return 0, false, fmt.Errorf("unsupported pan %q (expected lr, l, r, or off)", s)
		}
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, false, fmt.Errorf("invalid pan %s: %w", trimmed, err)
	}
	if n < 0 || n > 255 {
		return 0, false, fmt.Errorf("pan %d out of range 0..255", n)
	}
	switch n {
	case 0:
		return 0x00 | modBits, true, nil
	case 1:
		return 0x40 | modBits, true, nil
	case 2:
		return 0x80 | modBits, true, nil
	case 3:
		return 0xC0 | modBits, true, nil
	default:
		if modBits != 0 && (n&0x3F) == 0 {
			return uint8(n) | modBits, true, nil
		}
		return uint8(n), true, nil
	}
}
