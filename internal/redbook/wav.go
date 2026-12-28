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

// Package redbook validates 44.1 kHz 16-bit stereo Red Book CD-DA WAV audio
// tracks shared by Sega CD disc image builders and the Mega CD asset baker.
package redbook

import (
	"encoding/binary"
	"fmt"
	"os"
)

// Red Book CD-DA audio format constants (Sega CD Track 02..99).
const (
	FrameBytes    = 2352
	SampleRate    = 44100
	Channels      = 2
	BitsPerSample = 16
	SampleBytes   = Channels * (BitsPerSample / 8) // 4 bytes per stereo 16-bit frame
)

// WAVInfo describes validated metadata extracted from a 44.1 kHz 16-bit
// little-endian stereo PCM WAV file suitable for Red Book CD-DA.
type WAVInfo struct {
	SampleRate    uint32
	Channels      uint16
	BitsPerSample uint16
	DataBytes     int
	SampleFrames  int
	CDSectors     int
	DurationMS    int
}

// ValidateWAV validates a RIFF/WAVE payload as strict Red Book CD-DA audio
// (PCM format 1, 44,100 Hz, 16-bit signed little-endian, 2 channels) and
// returns its metadata along with the raw PCM data slice.
func ValidateWAV(wav []byte) (WAVInfo, []byte, error) {
	if len(wav) < 44 || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return WAVInfo{}, nil, fmt.Errorf("not a RIFF/WAVE file")
	}
	var (
		hasFmt  bool
		pcmData []byte
	)
	pos := 12
	for pos+8 <= len(wav) {
		chunkID := string(wav[pos : pos+4])
		chunkSize := int(binary.LittleEndian.Uint32(wav[pos+4 : pos+8]))
		dataStart := pos + 8
		if chunkSize < 0 || chunkSize > len(wav)-dataStart {
			return WAVInfo{}, nil, fmt.Errorf("truncated RIFF %q chunk (%d B exceeds %d B remaining)", chunkID, chunkSize, len(wav)-dataStart)
		}
		chunk := wav[dataStart : dataStart+chunkSize]
		switch chunkID {
		case "fmt ":
			if len(chunk) < 16 {
				return WAVInfo{}, nil, fmt.Errorf("invalid RIFF fmt chunk (%d B < 16)", len(chunk))
			}
			audioFmt := binary.LittleEndian.Uint16(chunk[0:2])
			channels := binary.LittleEndian.Uint16(chunk[2:4])
			sampleRate := binary.LittleEndian.Uint32(chunk[4:8])
			bitsPerSample := binary.LittleEndian.Uint16(chunk[14:16])
			if audioFmt != 1 || channels != Channels || sampleRate != SampleRate || bitsPerSample != BitsPerSample {
				return WAVInfo{}, nil, fmt.Errorf(
					"WAV must be %d Hz %d-bit stereo PCM (got fmt=%d ch=%d rate=%d bits=%d)",
					SampleRate, BitsPerSample, audioFmt, channels, sampleRate, bitsPerSample,
				)
			}
			hasFmt = true
		case "data":
			pcmData = chunk
		}
		pos = dataStart + chunkSize
		if chunkSize&1 != 0 {
			pos++
		}
	}
	if !hasFmt {
		return WAVInfo{}, nil, fmt.Errorf("missing RIFF fmt chunk")
	}
	if pcmData == nil {
		return WAVInfo{}, nil, fmt.Errorf("missing RIFF data chunk")
	}
	if len(pcmData) == 0 {
		return WAVInfo{}, nil, fmt.Errorf("empty RIFF data chunk")
	}
	if len(pcmData)%SampleBytes != 0 {
		return WAVInfo{}, nil, fmt.Errorf("WAV data size %d is not a multiple of %d-byte stereo 16-bit sample frames", len(pcmData), SampleBytes)
	}

	sampleFrames := len(pcmData) / SampleBytes
	cdSectors := (len(pcmData) + FrameBytes - 1) / FrameBytes
	durationMS := int((int64(sampleFrames) * 1000) / SampleRate)
	info := WAVInfo{
		SampleRate:    SampleRate,
		Channels:      Channels,
		BitsPerSample: BitsPerSample,
		DataBytes:     len(pcmData),
		SampleFrames:  sampleFrames,
		CDSectors:     cdSectors,
		DurationMS:    durationMS,
	}
	return info, pcmData, nil
}

// ValidateWAVFile reads and validates a WAV file on disk as strict 44.1 kHz
// 16-bit stereo Red Book CD-DA audio.
func ValidateWAVFile(path string) (WAVInfo, []byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return WAVInfo{}, nil, fmt.Errorf("stat Red Book WAV %q: %w", path, err)
	}
	if info.IsDir() {
		return WAVInfo{}, nil, fmt.Errorf("red book WAV path %q is a directory", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return WAVInfo{}, nil, fmt.Errorf("read Red Book WAV %q: %w", path, err)
	}
	wavInfo, pcm, err := ValidateWAV(raw)
	if err != nil {
		return WAVInfo{}, nil, fmt.Errorf("validate Red Book WAV %q: %w", path, err)
	}
	return wavInfo, pcm, nil
}
