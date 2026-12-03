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

package audiolive

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/danicat/chibiten/internal/cmml"
)

// WAVReport summarizes a rendered 16-bit 44.1 kHz stereo WAV and its acoustic QA metrics.
type WAVReport struct {
	OutPath     string
	Frames      int
	DurationSec float64
	PeakDBFS    float64
	RMSDBFS     float64
	NonSilent   bool
	BankBytes   int
}

// RenderFileToWAV compiles cmmlPath and renders either the song (loops >= 1) or a named SFX cue
// to a 16-bit 44.1 kHz stereo WAV file using Chibiten's real YM2612 + SN76489 synthesizers.
func RenderFileToWAV(cmmlPath, outPath string, loops int, sfxName string) (WAVReport, error) {
	res, err := cmml.CompileFile(cmmlPath)
	if err != nil {
		return WAVReport{}, err
	}
	return RenderCompiledToWAV(res, outPath, loops, sfxName)
}

// RenderCompiledToWAV renders a compiled CompileResult to a 4-byte aligned 16-bit 44.1 kHz stereo WAV.
func RenderCompiledToWAV(res *cmml.CompileResult, outPath string, loops int, sfxName string) (WAVReport, error) {
	if res == nil {
		return WAVReport{}, fmt.Errorf("audiolive: nil CompileResult")
	}
	if loops < 1 {
		loops = 1
	}
	ctrl := NewController(DefaultSampleRate)
	ctrl.mu.Lock()
	ctrl.compiled = res
	ctrl.player.LoadBank(res.Bank, len(res.Raw))
	var durSec float64
	if sfxName != "" {
		found := false
		for i, n := range res.SFXNames {
			if n == sfxName {
				ctrl.player.PlaySFX(i)
				found = true
				break
			}
		}
		if !found {
			ctrl.mu.Unlock()
			return WAVReport{}, fmt.Errorf("audiolive: SFX %q not found (available: %v)", sfxName, res.SFXNames)
		}
		durSec = 1.5
	} else {
		if len(res.Bank.Songs) == 0 {
			ctrl.mu.Unlock()
			return WAVReport{}, fmt.Errorf("audiolive: bank has no song (pass -sfx to render an SFX cue)")
		}
		ctrl.player.PlaySong(0)
		durSec = res.DurationSec * float64(loops)
		if durSec < 0.5 {
			durSec = 2.0
		}
	}
	ctrl.mu.Unlock()

	totalFrames := int(math.Round(durSec * float64(DefaultSampleRate)))
	if totalFrames < 1 {
		totalFrames = DefaultSampleRate
	}
	pcm := make([]int16, totalFrames*2)
	ctrl.RenderPCM16(pcm)

	// Trim trailing silence for standalone SFX renders (keep >= 200 ms tail).
	if sfxName != "" {
		lastActive := 0
		for i := 0; i < totalFrames; i++ {
			if absI16(pcm[i*2]) > 32 || absI16(pcm[i*2+1]) > 32 {
				lastActive = i
			}
		}
		cut := lastActive + DefaultSampleRate/5
		if cut < totalFrames && cut > DefaultSampleRate/10 {
			totalFrames = cut
			pcm = pcm[:totalFrames*2]
		}
	}

	var peak float64
	var sumSq float64
	for _, s := range pcm {
		f := math.Abs(float64(s)) / 32768.0
		if f > peak {
			peak = f
		}
		sumSq += f * f
	}
	rms := math.Sqrt(sumSq / float64(len(pcm)))
	peakDB := -120.0
	if peak > 0 {
		peakDB = 20.0 * math.Log10(peak)
	}
	rmsDB := -120.0
	if rms > 0 {
		rmsDB = 20.0 * math.Log10(rms)
	}

	if err := WriteStereoWAV16(outPath, DefaultSampleRate, pcm); err != nil {
		return WAVReport{}, err
	}
	return WAVReport{
		OutPath:     outPath,
		Frames:      totalFrames,
		DurationSec: float64(totalFrames) / float64(DefaultSampleRate),
		PeakDBFS:    peakDB,
		RMSDBFS:     rmsDB,
		NonSilent:   peakDB > -60.0,
		BankBytes:   len(res.Raw),
	}, nil
}

// WriteStereoWAV16 writes a 4-byte aligned 16-bit little-endian stereo WAV file.
func WriteStereoWAV16(outPath string, sampleRate int, pcm []int16) error {
	// Enforce 4-byte stereo frame alignment (&^ 3).
	frames := len(pcm) / 2
	dataBytes := (frames * 4) &^ 3
	out := make([]byte, 44+dataBytes)
	copy(out[0:4], "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], uint32(36+dataBytes))
	copy(out[8:12], "WAVE")
	copy(out[12:16], "fmt ")
	binary.LittleEndian.PutUint32(out[16:20], 16)
	binary.LittleEndian.PutUint16(out[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(out[22:24], 2) // stereo
	binary.LittleEndian.PutUint32(out[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(out[28:32], uint32(sampleRate*4))
	binary.LittleEndian.PutUint16(out[32:34], 4)
	binary.LittleEndian.PutUint16(out[34:36], 16)
	copy(out[36:40], "data")
	binary.LittleEndian.PutUint32(out[40:44], uint32(dataBytes))
	for i := 0; i < dataBytes/2; i++ {
		binary.LittleEndian.PutUint16(out[44+i*2:], uint16(pcm[i]))
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(outPath, out, 0o644)
}

func absI16(v int16) int {
	if v < 0 {
		return -int(v)
	}
	return int(v)
}
