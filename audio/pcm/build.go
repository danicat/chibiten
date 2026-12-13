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

//go:build !chibiten_md && !chibiten_scd_sub

package pcm

import (
	"encoding/binary"
	"fmt"

	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
)

// SlotInput describes one waveform slot to pack into a self-describing CPCM bank.
// Provide either signed 16-bit PCM in Samples or pre-encoded RF5C164 sign-magnitude bytes in Raw.
type SlotInput struct {
	Samples []int16
	Raw     []byte
}

// BuildBank encodes slots into a self-describing "CPCM" v1 binary bank ready
// for direct loading into Sega CD RF5C164 64 KB Wave RAM at address 0x0000.
// Page 0 (0x0000..0x00FF) stores the header + slot directory; each slot starts
// on a 256-byte page boundary with a 32-byte 0xFF loop-stop pad.
func BuildBank(sampleRateHz uint32, slots []SlotInput) ([]byte, error) {
	if sampleRateHz == 0 {
		return nil, fmt.Errorf("audio/pcm: sampleRateHz must be > 0")
	}
	if len(slots) == 0 || len(slots) > MaxSlots {
		return nil, fmt.Errorf("audio/pcm: slot count %d out of range 1..%d", len(slots), MaxSlots)
	}

	freqStep := halmcd.CalcPCMFreqStep(sampleRateHz)
	out := make([]byte, HeaderPageBytes)
	for i := range out {
		out[i] = 0xFF
	}
	copy(out[0:4], "CPCM")
	out[4] = FormatVersion
	out[5] = uint8(len(slots))
	binary.BigEndian.PutUint16(out[6:8], freqStep)

	const stopPadBytes = 32
	for i, s := range slots {
		var encoded []byte
		if len(s.Raw) > 0 {
			encoded = make([]byte, len(s.Raw))
			copy(encoded, s.Raw)
		} else if len(s.Samples) > 0 {
			encoded = make([]byte, len(s.Samples))
			halmcd.EncodePCM16ToRF5C164(s.Samples, encoded)
		} else {
			return nil, fmt.Errorf("audio/pcm: slot %d has empty waveform", i)
		}

		// Align slot start to a 256-byte Wave RAM page boundary.
		for (len(out) & 0xFF) != 0 {
			out = append(out, 0xFF)
		}
		startAddr := len(out)
		if startAddr>>8 > 0xFF {
			return nil, ErrBankTooLarge
		}
		startPage := uint8(startAddr >> 8)
		out = append(out, encoded...)
		loopAddr := len(out)
		if loopAddr+stopPadBytes > MaxBankBytes {
			return nil, ErrBankTooLarge
		}
		for p := 0; p < stopPadBytes; p++ {
			out = append(out, 0xFF)
		}

		dirOff := 8 + i*4
		out[dirOff+0] = startPage
		out[dirOff+1] = 0
		binary.BigEndian.PutUint16(out[dirOff+2:dirOff+4], uint16(loopAddr))
	}

	// Pad final bank length to 256-byte boundary (clean sector/bank transfers).
	for (len(out) & 0xFF) != 0 {
		out = append(out, 0xFF)
	}
	if len(out) > MaxBankBytes {
		return nil, ErrBankTooLarge
	}
	return out, nil
}
