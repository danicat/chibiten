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

//go:build chibiten_md && chibiten_scd

package pcm

import (
	"github.com/danicat/chibiten/audio"
	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
	"github.com/danicat/chibiten/internal/hal/reg"
)

const scdPCMHeaderStageOffset uint32 = halmcd.WordRAM2MSize - halmcd.CDSectorBytes

func (b *Bank) platformLoad(discFilename string) error {
	audio.NotifyDiscAccess()
	if err := halmcd.WaitWordRAMMain(); err != nil {
		return ErrLoadFailed
	}

	info, err := halmcd.FindISOFile(discFilename)
	if err != nil {
		return ErrLoadFailed
	}
	if info.Size < HeaderPageBytes {
		return ErrInvalidBank
	}
	if info.Size > MaxBankBytes {
		return ErrBankTooLarge
	}

	req := halmcd.CDSectorRequest{
		LBA:      info.LBA,
		Count:    1,
		DestAddr: scdPCMHeaderStageOffset,
	}
	if err := halmcd.ReadCDSector(req, nil); err != nil {
		return ErrLoadFailed
	}
	hdr := reg.MakeString(halmcd.WordRAM2MAddrMain(scdPCMHeaderStageOffset), HeaderPageBytes)
	if err := b.parseHeader(hdr); err != nil {
		return err
	}
	if err := halmcd.StopPCM(0xFF); err != nil {
		b.loaded = false
		return ErrLoadFailed
	}
	if err := halmcd.LoadPCMFromDisc(info.LBA, 0, uint16(info.Size)); err != nil {
		b.loaded = false
		return ErrLoadFailed
	}
	return nil
}

func (b *Bank) platformPlay(ch, vol, pan uint8, freqStep, loopAddr uint16, startPage uint8) bool {
	err := halmcd.PlayPCMAsync(halmcd.PCMChannel{
		Channel:  ch,
		Env:      vol,
		Pan:      pan,
		FreqStep: freqStep,
		LoopAddr: loopAddr,
		StartMSB: startPage,
	})
	return err != halmcd.ErrIPCBusy
}

func (b *Bank) platformStop(channelMask uint8) {
	_ = halmcd.StopPCM(channelMask)
}
