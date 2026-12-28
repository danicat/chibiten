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
	"github.com/danicat/chibiten/disc"
	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
)

func (b *Bank) platformLoadFromBytes(data string) error {
	n := len(data)
	if n < HeaderPageBytes {
		return ErrInvalidBank
	}
	if n > MaxBankBytes {
		return ErrBankTooLarge
	}
	if err := b.parseHeader(data[:HeaderPageBytes]); err != nil {
		return err
	}
	// Silence all active RF5C164 voices before overwriting Wave RAM,
	// matching Sub-CPU SubPCMInit() hardware behavior across bank reloads.
	if err := halmcd.StopPCM(0xFF); err != nil {
		b.loaded = false
		return ErrLoadFailed
	}

	// Upload entire CPCM image to desktop software RF5C164 Wave RAM at addr 0.
	const chunkSize = 1024
	raw := []byte(data)
	for off := 0; off < n; off += chunkSize {
		end := off + chunkSize
		if end > n {
			end = n
		}
		if err := halmcd.UploadPCM(uint16(off), 0, raw[off:end]); err != nil {
			b.loaded = false
			return ErrLoadFailed
		}
	}
	return nil
}

func (b *Bank) platformLoad(discFilename string) error {
	size, ok := disc.FileSize(discFilename)
	if !ok {
		return ErrLoadFailed
	}
	if size < HeaderPageBytes {
		return ErrInvalidBank
	}
	if size > MaxBankBytes {
		return ErrBankTooLarge
	}

	raw := make([]byte, size)
	n, err := disc.ReadFile(discFilename, raw)
	if err != nil || n != int(size) {
		return ErrLoadFailed
	}
	return b.platformLoadFromBytes(string(raw))
}

var testPlayPCM func(halmcd.PCMChannel) error

func (b *Bank) platformPlay(ch, vol, pan uint8, freqStep, loopAddr uint16, startPage uint8) bool {
	req := halmcd.PCMChannel{
		Channel:  ch,
		Env:      vol,
		Pan:      pan,
		FreqStep: freqStep,
		LoopAddr: loopAddr,
		StartMSB: startPage,
	}
	var err error
	if testPlayPCM != nil {
		err = testPlayPCM(req)
	} else {
		err = halmcd.PlayPCMAsync(req)
	}
	return err != halmcd.ErrIPCBusy
}

func (b *Bank) platformStop(channelMask uint8) {
	_ = halmcd.StopPCM(channelMask)
}
