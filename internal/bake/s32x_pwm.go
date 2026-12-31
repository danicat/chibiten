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
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/internal/hal/m32x"
)

const (
	pwmBankLowRate     = 11025
	pwmBankDefaultRate = 22050
	pwmBankVersion     = 1
	pwmBankHeaderBytes = 12
	pwmBankClipBytes   = 12
)

// S32XPWMBankSpec declares a baked 11/22 kHz Sega 32X stereo/mono PWM audio bank.
type S32XPWMBankSpec struct {
	Name       string            `json:"name"`
	SampleRate int               `json:"sample_rate,omitempty"` // 11025 or 22050 Hz (default 22050)
	Channels   int               `json:"channels,omitempty"`    // 1=mono, 2=stereo (default 2)
	Clips      []S32XPWMClipSpec `json:"clips"`
}

// S32XPWMClipSpec declares one WAV clip inside a Sega 32X PWM audio bank.
type S32XPWMClipSpec struct {
	Name      string `json:"name,omitempty"`
	Path      string `json:"path"`
	LoopStart *int   `json:"loop_start,omitempty"`
}

// BakedS32XPWMBank holds a compiled "CPWM" 11/22 kHz PWM audio bank ready for ROM emission.
type BakedS32XPWMBank struct {
	AssetID    uint16
	ConstName  string
	Name       string
	SampleRate uint16
	Cycle      uint16
	Channels   uint8
	ClipCount  uint16
	Data       []byte
}

func bakeS32XPWMBank(spec S32XPWMBankSpec, baseDir string, alloc allocAssetFn) (*BakedS32XPWMBank, error) {
	if strings.TrimSpace(spec.Name) == "" {
		return nil, fmt.Errorf("bake: 32X PWM bank has empty name")
	}
	sr := spec.SampleRate
	if sr == 0 {
		sr = pwmBankDefaultRate
	}
	if sr != pwmBankLowRate && sr != pwmBankDefaultRate {
		return nil, fmt.Errorf("bake: 32X PWM bank %q sample_rate %d Hz unsupported (must be 11025 or 22050)", spec.Name, sr)
	}
	ch := spec.Channels
	if ch == 0 {
		ch = 2
	}
	if ch != 1 && ch != 2 {
		return nil, fmt.Errorf("bake: 32X PWM bank %q channels %d unsupported (must be 1 or 2)", spec.Name, ch)
	}
	if len(spec.Clips) == 0 {
		return nil, fmt.Errorf("bake: 32X PWM bank %q must declare at least one clip", spec.Name)
	}
	if len(spec.Clips) > 0xFFFF {
		return nil, fmt.Errorf("bake: 32X PWM bank %q exceeds max clip count", spec.Name)
	}

	cycle := m32x.PWMCycleForRate(uint32(sr))
	type encodedClip struct {
		samples   []int16
		loopStart uint32
	}
	clips := make([]encodedClip, len(spec.Clips))
	for i, cs := range spec.Clips {
		if strings.TrimSpace(cs.Path) == "" {
			return nil, fmt.Errorf("bake: 32X PWM bank %q clip[%d] missing wav path", spec.Name, i)
		}
		wavPath := cs.Path
		if !filepath.IsAbs(wavPath) {
			wavPath = filepath.Join(baseDir, wavPath)
		}
		raw, err := os.ReadFile(wavPath)
		if err != nil {
			return nil, fmt.Errorf("bake: 32X PWM bank %q clip[%d] read %q: %w", spec.Name, i, cs.Path, err)
		}
		srcL, srcR, srcRate, err := decodeWAVStereoPCM16(raw)
		if err != nil {
			return nil, fmt.Errorf("bake: 32X PWM bank %q clip[%d] %q: %w", spec.Name, i, cs.Path, err)
		}
		resL, resR := resampleStereoPCM16(srcL, srcR, srcRate, sr)
		frameCount := len(resL)
		loopStart := uint32(0xFFFFFFFF)
		if cs.LoopStart != nil {
			if *cs.LoopStart < 0 || *cs.LoopStart >= frameCount {
				return nil, fmt.Errorf("bake: 32X PWM bank %q clip[%d] loop_start %d out of range [0..%d)", spec.Name, i, *cs.LoopStart, frameCount)
			}
			loopStart = uint32(*cs.LoopStart)
		}
		// Quantize through the exact hardware 12-bit PWM cycle steps and store as int16.
		out := make([]int16, frameCount*ch)
		for f := 0; f < frameCount; f++ {
			if ch == 2 {
				out[f*2] = quantizePWMToInt16(resL[f], cycle)
				out[f*2+1] = quantizePWMToInt16(resR[f], cycle)
			} else {
				mono := int16((int32(resL[f]) + int32(resR[f])) >> 1)
				out[f] = quantizePWMToInt16(mono, cycle)
			}
		}
		clips[i] = encodedClip{samples: out, loopStart: loopStart}
	}

	headerAndDirSize := pwmBankHeaderBytes + len(clips)*pwmBankClipBytes
	totalBytes := headerAndDirSize
	for _, c := range clips {
		totalBytes += len(c.samples) * 2
	}
	buf := make([]byte, totalBytes)
	copy(buf[0:4], "CPWM")
	buf[4] = pwmBankVersion
	buf[5] = uint8(ch)
	binary.BigEndian.PutUint16(buf[6:8], cycle)
	binary.BigEndian.PutUint16(buf[8:10], uint16(sr))
	binary.BigEndian.PutUint16(buf[10:12], uint16(len(clips)))

	dataOff := uint32(headerAndDirSize)
	for i, c := range clips {
		dirOff := pwmBankHeaderBytes + i*pwmBankClipBytes
		framePairs := uint32(len(c.samples) / ch)
		binary.BigEndian.PutUint32(buf[dirOff:dirOff+4], dataOff)
		binary.BigEndian.PutUint32(buf[dirOff+4:dirOff+8], framePairs)
		binary.BigEndian.PutUint32(buf[dirOff+8:dirOff+12], c.loopStart)
		for j, s := range c.samples {
			pos := int(dataOff) + j*2
			binary.BigEndian.PutUint16(buf[pos:pos+2], uint16(s))
		}
		dataOff += uint32(len(c.samples) * 2)
	}

	id, constName, err := alloc("PWMBank32X", spec.Name, KindS32XPWMBank, 0)
	if err != nil {
		return nil, err
	}
	return &BakedS32XPWMBank{
		AssetID:    id,
		ConstName:  constName,
		Name:       spec.Name,
		SampleRate: uint16(sr),
		Cycle:      cycle,
		Channels:   uint8(ch),
		ClipCount:  uint16(len(clips)),
		Data:       buf,
	}, nil
}

func quantizePWMToInt16(sample int16, cycle uint16) int16 {
	pw := m32x.EncodePWMSample(sample, cycle)
	center := int32(m32x.PWMCenterValue(cycle))
	maxAmp := center - 1
	if maxAmp < 1 {
		return 0
	}
	v := ((int32(pw) - center) * 32767) / maxAmp
	if v > 32767 {
		v = 32767
	}
	if v < -32768 {
		v = -32768
	}
	return int16(v)
}

func decodeWAVStereoPCM16(raw []byte) (left, right []int16, sampleRate int, err error) {
	if len(raw) < 44 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return nil, nil, 0, fmt.Errorf("not a RIFF/WAVE file")
	}
	var (
		audioFmt   uint16
		numCh      uint16
		bitsPerSmp uint16
		sr         uint32
		pcmData    []byte
		gotFmt     bool
	)
	off := 12
	for off+8 <= len(raw) {
		id := string(raw[off : off+4])
		size := int(binary.LittleEndian.Uint32(raw[off+4 : off+8]))
		off += 8
		if size < 0 || off+size > len(raw) {
			return nil, nil, 0, fmt.Errorf("truncated WAV chunk %q", id)
		}
		chunk := raw[off : off+size]
		switch id {
		case "fmt ":
			if len(chunk) < 16 {
				return nil, nil, 0, fmt.Errorf("truncated WAV fmt chunk")
			}
			audioFmt = binary.LittleEndian.Uint16(chunk[0:2])
			numCh = binary.LittleEndian.Uint16(chunk[2:4])
			sr = binary.LittleEndian.Uint32(chunk[4:8])
			bitsPerSmp = binary.LittleEndian.Uint16(chunk[14:16])
			gotFmt = true
		case "data":
			pcmData = chunk
		}
		off += size
		if (size & 1) != 0 {
			off++
		}
	}
	if !gotFmt || len(pcmData) == 0 {
		return nil, nil, 0, fmt.Errorf("WAV missing fmt or data chunk")
	}
	if audioFmt != 1 {
		return nil, nil, 0, fmt.Errorf("unsupported WAV format %d (expected uncompressed PCM=1)", audioFmt)
	}
	if numCh != 1 && numCh != 2 {
		return nil, nil, 0, fmt.Errorf("unsupported WAV channel count %d (expected 1 or 2)", numCh)
	}
	if bitsPerSmp != 8 && bitsPerSmp != 16 {
		return nil, nil, 0, fmt.Errorf("unsupported WAV bit depth %d (expected 8 or 16)", bitsPerSmp)
	}
	if sr == 0 {
		return nil, nil, 0, fmt.Errorf("WAV sample rate is zero")
	}
	bytesPerFrame := int(numCh) * int(bitsPerSmp/8)
	frames := len(pcmData) / bytesPerFrame
	if frames == 0 {
		return nil, nil, 0, fmt.Errorf("WAV contains zero sample frames")
	}
	left = make([]int16, frames)
	right = make([]int16, frames)
	for i := 0; i < frames; i++ {
		base := i * bytesPerFrame
		var l, r int16
		if bitsPerSmp == 8 {
			l = int16(int(pcmData[base])-128) << 8
			if numCh == 2 {
				r = int16(int(pcmData[base+1])-128) << 8
			} else {
				r = l
			}
		} else {
			l = int16(binary.LittleEndian.Uint16(pcmData[base : base+2]))
			if numCh == 2 {
				r = int16(binary.LittleEndian.Uint16(pcmData[base+2 : base+4]))
			} else {
				r = l
			}
		}
		left[i] = l
		right[i] = r
	}
	return left, right, int(sr), nil
}

func resampleStereoPCM16(srcL, srcR []int16, srcRate, dstRate int) ([]int16, []int16) {
	if srcRate == dstRate || len(srcL) <= 1 {
		outL := make([]int16, len(srcL))
		outR := make([]int16, len(srcR))
		copy(outL, srcL)
		copy(outR, srcR)
		return outL, outR
	}
	outLen := int(math.Round(float64(len(srcL)) * float64(dstRate) / float64(srcRate)))
	if outLen < 1 {
		outLen = 1
	}
	outL := make([]int16, outLen)
	outR := make([]int16, outLen)
	ratio := float64(srcRate) / float64(dstRate)
	lastIdx := len(srcL) - 1
	for i := 0; i < outLen; i++ {
		pos := float64(i) * ratio
		idx := int(pos)
		if idx >= lastIdx {
			outL[i] = srcL[lastIdx]
			outR[i] = srcR[lastIdx]
			continue
		}
		frac := pos - float64(idx)
		l := float64(srcL[idx])*(1.0-frac) + float64(srcL[idx+1])*frac
		r := float64(srcR[idx])*(1.0-frac) + float64(srcR[idx+1])*frac
		outL[i] = int16(math.Round(l))
		outR[i] = int16(math.Round(r))
	}
	return outL, outR
}

func emitGoS32XPWMBankAccessors(b *bytes.Buffer, proj *BakedProject) {
	b.WriteString(`// S32XPWMBankBytes returns the baked "CPWM" 11/22 kHz PWM audio bank for id as a .rodata string.
func S32XPWMBankBytes(id AssetID) string {
	switch id {
`)
	for _, bank := range proj.S32XPWMBanks {
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn rawS32XPWM%d\n", bank.ConstName, bank.AssetID)
	}
	b.WriteString("\tdefault:\n\t\treturn \"\"\n\t}\n}\n\n")

	b.WriteString(`// S32XPWMBankData returns the baked "CPWM" PWM audio bank for id as a byte slice.
func S32XPWMBankData(id AssetID) []byte {
	s := S32XPWMBankBytes(id)
	if len(s) == 0 {
		return nil
	}
	return []byte(s)
}

// S32XPWMBankMetadata returns sample rate, hardware cycle, channel count, and byte size for id.
func S32XPWMBankMetadata(id AssetID) S32XPWMBankInfo {
	switch id {
`)
	for _, bank := range proj.S32XPWMBanks {
		fmt.Fprintf(b, "\tcase %s:\n\t\treturn S32XPWMBankInfo{ID: %s, SampleRate: %d, Cycle: %d, Channels: %d, ClipCount: %d, ByteSize: %d}\n",
			bank.ConstName, bank.ConstName, bank.SampleRate, bank.Cycle, bank.Channels, bank.ClipCount, len(bank.Data))
	}
	b.WriteString("\tdefault:\n\t\treturn S32XPWMBankInfo{}\n\t}\n}\n\n")
}
