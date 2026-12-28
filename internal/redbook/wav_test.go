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

package redbook

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildTestWAV(audioFmt, channels uint16, sampleRate uint32, bitsPerSample uint16, dataBytes int) []byte {
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataBytes))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], audioFmt)
	binary.LittleEndian.PutUint16(buf[22:24], channels)
	binary.LittleEndian.PutUint32(buf[24:28], sampleRate)
	blockAlign := channels * (bitsPerSample / 8)
	binary.LittleEndian.PutUint32(buf[28:32], sampleRate*uint32(blockAlign))
	binary.LittleEndian.PutUint16(buf[32:34], blockAlign)
	binary.LittleEndian.PutUint16(buf[34:36], bitsPerSample)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataBytes))
	return buf
}

func TestValidateWAVValid(t *testing.T) {
	// Exactly 1 second of 44.1 kHz 16-bit stereo PCM = 176,400 bytes = 75 CD sectors.
	raw := buildTestWAV(1, 2, 44100, 16, 44100*4)
	info, pcm, err := ValidateWAV(raw)
	if err != nil {
		t.Fatalf("ValidateWAV failed: %v", err)
	}
	if info.SampleRate != 44100 || info.Channels != 2 || info.BitsPerSample != 16 {
		t.Fatalf("unexpected format metadata: %+v", info)
	}
	if info.DataBytes != 176400 || info.SampleFrames != 44100 || info.CDSectors != 75 || info.DurationMS != 1000 {
		t.Fatalf("unexpected derived metadata: %+v", info)
	}
	if len(pcm) != 176400 {
		t.Fatalf("pcm len = %d, want 176400", len(pcm))
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "track02.wav")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	finfo, fpcm, err := ValidateWAVFile(path)
	if err != nil {
		t.Fatalf("ValidateWAVFile failed: %v", err)
	}
	if finfo != info || len(fpcm) != len(pcm) {
		t.Fatalf("file info mismatch: %+v vs %+v", finfo, info)
	}
}

func TestValidateWAVRejectsInvalidFormats(t *testing.T) {
	cases := []struct {
		name    string
		data    []byte
		wantErr string
	}{
		{"not riff", []byte("OggS00000000000000000000000000000000000000000000"), "not a RIFF/WAVE"},
		{"wrong rate", buildTestWAV(1, 2, 22050, 16, 64), "44100 Hz 16-bit stereo PCM"},
		{"mono", buildTestWAV(1, 1, 44100, 16, 64), "44100 Hz 16-bit stereo PCM"},
		{"8-bit", buildTestWAV(1, 2, 44100, 8, 64), "44100 Hz 16-bit stereo PCM"},
		{"float format", buildTestWAV(3, 2, 44100, 16, 64), "44100 Hz 16-bit stereo PCM"},
		{"empty data", buildTestWAV(1, 2, 44100, 16, 0), "empty RIFF data"},
		{"unaligned frames", buildTestWAV(1, 2, 44100, 16, 6), "not a multiple of 4-byte"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := ValidateWAV(tc.data); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got err=%v, want substring %q", err, tc.wantErr)
			}
		})
	}

	if _, _, err := ValidateWAVFile(filepath.Join(t.TempDir(), "missing.wav")); err == nil {
		t.Fatal("expected error for missing WAV file")
	}
}

func appendRIFFChunk(dst []byte, id string, payload []byte) []byte {
	var hdr [8]byte
	copy(hdr[0:4], id)
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(len(payload)))
	dst = append(dst, hdr[:]...)
	dst = append(dst, payload...)
	if len(payload)&1 != 0 {
		dst = append(dst, 0x00) // RIFF word-alignment pad byte
	}
	return dst
}

func TestValidateWAVRIFFChunkEdgeCases(t *testing.T) {
	fmtPayload := make([]byte, 16)
	binary.LittleEndian.PutUint16(fmtPayload[0:2], 1)
	binary.LittleEndian.PutUint16(fmtPayload[2:4], 2)
	binary.LittleEndian.PutUint32(fmtPayload[4:8], 44100)
	binary.LittleEndian.PutUint32(fmtPayload[8:12], 44100*4)
	binary.LittleEndian.PutUint16(fmtPayload[12:14], 4)
	binary.LittleEndian.PutUint16(fmtPayload[14:16], 16)

	pcmPayload := make([]byte, 32) // 8 stereo 16-bit frames
	pcmPayload[0] = 0x34
	pcmPayload[1] = 0x12

	t.Run("non-canonical chunk order with JUNK and LIST", func(t *testing.T) {
		var wav []byte
		wav = append(wav, []byte("RIFF\x00\x00\x00\x00WAVE")...)
		wav = appendRIFFChunk(wav, "JUNK", []byte{1, 2, 3, 4})
		wav = appendRIFFChunk(wav, "LIST", []byte("INFOISFT\x04\x00\x00\x00TEST"))
		wav = appendRIFFChunk(wav, "fmt ", fmtPayload)
		wav = appendRIFFChunk(wav, "LIST", []byte("INFOICMT\x04\x00\x00\x00NOTE"))
		wav = appendRIFFChunk(wav, "data", pcmPayload)
		binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))

		info, pcm, err := ValidateWAV(wav)
		if err != nil {
			t.Fatalf("expected non-canonical RIFF order to succeed, got: %v", err)
		}
		if info.DataBytes != 32 || info.SampleFrames != 8 || pcm[0] != 0x34 || pcm[1] != 0x12 {
			t.Fatalf("unexpected decoded data: info=%+v pcm=%x", info, pcm[:4])
		}
	})

	t.Run("odd-sized RIFF chunk pad byte before fmt and data", func(t *testing.T) {
		var wav []byte
		wav = append(wav, []byte("RIFF\x00\x00\x00\x00WAVE")...)
		wav = appendRIFFChunk(wav, "JUNK", []byte("ODD5!")) // 5 bytes + 1 pad byte
		wav = appendRIFFChunk(wav, "fmt ", fmtPayload)
		wav = appendRIFFChunk(wav, "JUNK", []byte("XYZ")) // 3 bytes + 1 pad byte
		wav = appendRIFFChunk(wav, "data", pcmPayload)
		binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))

		info, pcm, err := ValidateWAV(wav)
		if err != nil {
			t.Fatalf("expected odd-sized RIFF chunk padding to succeed, got: %v", err)
		}
		if info.DataBytes != len(pcmPayload) || pcm[0] != 0x34 {
			t.Fatalf("unexpected decoded data after odd chunk: info=%+v", info)
		}
	})

	t.Run("truncated data chunk fails fast", func(t *testing.T) {
		wav := buildTestWAV(1, 2, 44100, 16, 64)
		// Truncate 16 bytes off the end while header still declares 64 bytes of data.
		wav = wav[:len(wav)-16]
		if _, _, err := ValidateWAV(wav); err == nil || !strings.Contains(err.Error(), "truncated RIFF") {
			t.Fatalf("expected truncated RIFF error, got: %v", err)
		}
	})
}
