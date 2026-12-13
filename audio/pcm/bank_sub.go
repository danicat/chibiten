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

//go:build chibiten_scd_sub

package pcm

import (
	"github.com/danicat/chibiten/audio"
	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
	"github.com/danicat/chibiten/internal/hal/reg"
)

func (b *Bank) platformLoad(discFilename string) error {
	audio.NotifyDiscAccess()

	info, err := halmcd.SubFindISOFile(discFilename)
	if err != nil {
		return ErrLoadFailed
	}
	if info.Size < HeaderPageBytes {
		return ErrInvalidBank
	}
	if info.Size > MaxBankBytes {
		return ErrBankTooLarge
	}

	if err := halmcd.SubReadSectors(info.LBA, 1, halmcd.SubScratchSectorAddr); err != nil {
		return ErrLoadFailed
	}
	hdr := reg.MakeString(halmcd.SubScratchSectorAddr, HeaderPageBytes)
	if err := b.parseHeader(hdr); err != nil {
		return err
	}
	if err := halmcd.SubPCMInit(); err != nil {
		b.loaded = false
		return ErrLoadFailed
	}
	if err := halmcd.SubPCMLoadDisc(info.LBA, 0, uint16(info.Size)); err != nil {
		b.loaded = false
		return ErrLoadFailed
	}
	return nil
}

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
	if err := halmcd.SubPCMInit(); err != nil {
		b.loaded = false
		return ErrLoadFailed
	}
	if err := halmcd.SubPCMWriteWaveRAMString(0, data); err != nil {
		b.loaded = false
		return ErrLoadFailed
	}
	return nil
}

func (b *Bank) platformPlay(ch, vol, pan uint8, freqStep, loopAddr uint16, startPage uint8) bool {
	_ = halmcd.SubPCMPlay(halmcd.PCMChannel{
		Channel:  ch,
		Env:      vol,
		Pan:      pan,
		FreqStep: freqStep,
		LoopAddr: loopAddr,
		StartMSB: startPage,
	})
	// Sub-68K writes RF5C164 MMIO directly with zero COMM IPC latency, so the
	// FIFO queue always stays empty and Step() is a zero-cost no-op.
	return true
}

func (b *Bank) platformStop(channelMask uint8) {
	_ = halmcd.SubPCMStop(channelMask)
}
