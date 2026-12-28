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

package discpack

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/audio/pcm"
	"github.com/danicat/chibiten/internal/bake"
)

// DefaultRF5C164SampleRateHz is the default playback sample rate for baked CPCM SFX banks.
const DefaultRF5C164SampleRateHz uint32 = 16000

// PCMBankAuthoringSpec is the JSON authoring schema for a Sega CD RF5C164 sound bank (schema: "chibiten.pcm.v1").
type PCMBankAuthoringSpec struct {
	Schema     string        `json:"schema"`
	BankName   string        `json:"bank_name"`
	SampleRate uint32        `json:"sample_rate,omitempty"`
	Slots      []PCMSlotSpec `json:"slots"`
}

// PCMSlotSpec references one SFX or voice WAV clip inside a CPCM bank.
type PCMSlotSpec struct {
	Name string `json:"name,omitempty"`
	WAV  string `json:"wav"`
}

func bakePCMDiscBank(
	specPath string,
	claimOutput func(filename, source string) (string, error),
) (BakedPCMBank, error) {
	raw, err := os.ReadFile(specPath)
	if err != nil {
		return BakedPCMBank{}, fmt.Errorf("bake discpack: read PCM bank %q: %w", specPath, err)
	}
	var spec PCMBankAuthoringSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return BakedPCMBank{}, fmt.Errorf("bake discpack: parse PCM bank %q: %w", specPath, err)
	}
	if spec.Schema != SchemaPCMV1 {
		return BakedPCMBank{}, fmt.Errorf("bake discpack: PCM bank %q has schema %q, want %q", specPath, spec.Schema, SchemaPCMV1)
	}
	if strings.TrimSpace(spec.BankName) == "" {
		return BakedPCMBank{}, fmt.Errorf("bake discpack: PCM bank %q missing required bank_name (ISO-9660 8.3 uppercase, e.g. SFX01.PCM)", specPath)
	}
	outPath, err := claimOutput(spec.BankName, specPath)
	if err != nil {
		return BakedPCMBank{}, err
	}

	sampleRate := spec.SampleRate
	if sampleRate == 0 {
		sampleRate = DefaultRF5C164SampleRateHz
	}
	if sampleRate < 1000 || sampleRate > 48000 {
		return BakedPCMBank{}, fmt.Errorf("bake discpack: PCM bank %q sample_rate %d Hz out of supported range 1000..48000 Hz", specPath, sampleRate)
	}
	if len(spec.Slots) == 0 || len(spec.Slots) > pcm.MaxSlots {
		return BakedPCMBank{}, fmt.Errorf("bake discpack: PCM bank %q has %d slots (must be 1..%d)", specPath, len(spec.Slots), pcm.MaxSlots)
	}

	dir := filepath.Dir(specPath)
	slotInputs := make([]pcm.SlotInput, len(spec.Slots))
	slotNames := make([]string, len(spec.Slots))
	for i, s := range spec.Slots {
		if strings.TrimSpace(s.WAV) == "" {
			return BakedPCMBank{}, fmt.Errorf("bake discpack: PCM bank %q slot[%d] missing wav path", specPath, i)
		}
		wavPath := resolveRelPath(dir, s.WAV)
		wavBytes, rerr := os.ReadFile(wavPath)
		if rerr != nil {
			return BakedPCMBank{}, fmt.Errorf("bake discpack: PCM bank %q slot[%d] read WAV %q: %w", specPath, i, wavPath, rerr)
		}
		mono, srcRate, derr := bake.DecodeWAVToMonoFloat(wavBytes, wavPath)
		if derr != nil {
			return BakedPCMBank{}, fmt.Errorf("bake discpack: PCM bank %q slot[%d]: %w", specPath, i, derr)
		}
		samples := resampleMonoFloatToInt16(mono, srcRate, sampleRate)
		slotInputs[i] = pcm.SlotInput{Samples: samples}
		name := strings.TrimSpace(s.Name)
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(wavPath), filepath.Ext(wavPath))
		}
		slotNames[i] = name
	}

	bankBytes, err := pcm.BuildBank(sampleRate, slotInputs)
	if err != nil {
		return BakedPCMBank{}, fmt.Errorf("bake discpack: build RF5C164 CPCM bank %q (<= %d B / 64 KB Wave RAM): %w",
			spec.BankName, pcm.MaxBankBytes, err)
	}
	if err := os.WriteFile(outPath, bankBytes, 0o644); err != nil {
		return BakedPCMBank{}, fmt.Errorf("bake discpack: write %q: %w", outPath, err)
	}

	return BakedPCMBank{
		BankName:   spec.BankName,
		OutputPath: outPath,
		Bytes:      len(bankBytes),
		SampleRate: sampleRate,
		SlotCount:  len(spec.Slots),
		SlotNames:  slotNames,
	}, nil
}

func resampleMonoFloatToInt16(mono []float64, srcRate, dstRate uint32) []int16 {
	inFrames := len(mono)
	if inFrames == 0 {
		return nil
	}
	if srcRate == dstRate {
		out := make([]int16, inFrames)
		for i, s := range mono {
			out[i] = floatToPCM16(s)
		}
		return out
	}
	outFrames := int(math.Round(float64(inFrames) * float64(dstRate) / float64(srcRate)))
	if outFrames < 1 {
		outFrames = 1
	}
	out := make([]int16, outFrames)
	ratio := float64(srcRate) / float64(dstRate)
	for i := 0; i < outFrames; i++ {
		srcPos := float64(i) * ratio
		idx0 := int(srcPos)
		if idx0 >= inFrames-1 {
			out[i] = floatToPCM16(mono[inFrames-1])
			continue
		}
		frac := srcPos - float64(idx0)
		interp := mono[idx0]*(1.0-frac) + mono[idx0+1]*frac
		out[i] = floatToPCM16(interp)
	}
	return out
}

func floatToPCM16(s float64) int16 {
	v := math.Round(s * 32767.0)
	if v < -32768.0 {
		return -32768
	}
	if v > 32767.0 {
		return 32767
	}
	return int16(v)
}
