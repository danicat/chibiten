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

package disc

import (
	"github.com/danicat/chibiten/audio"
	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
	"github.com/danicat/chibiten/internal/hal/reg"
)

// Staging offset at the top of 2M Word RAM used for streaming single-sector chunks
// without overwriting the Main-CPU program loaded at Word RAM offset 0.
const scdDiscStageOffset uint32 = halmcd.WordRAM2MSize - halmcd.CDSectorBytes

func platformFileSize(name string) (uint32, bool) {
	audio.NotifyDiscAccess()
	info, err := halmcd.FindISOFile(name)
	if err != nil {
		return 0, false
	}
	return info.Size, true
}

func platformReadFile(name string, dst []byte) (int, error) {
	audio.NotifyDiscAccess()
	info, err := halmcd.FindISOFile(name)
	if err != nil {
		if err == halmcd.ErrFileNotFound {
			return 0, ErrNotFound
		}
		return 0, ErrReadFailed
	}
	if info.Size > uint32(len(dst)) {
		return 0, ErrBufferTooSmall
	}
	if info.Size == 0 {
		return 0, nil
	}

	remaining := info.Size
	lba := info.LBA
	var written uint32
	for remaining > 0 {
		chunk := remaining
		if chunk > halmcd.CDSectorBytes {
			chunk = halmcd.CDSectorBytes
		}
		req := halmcd.CDSectorRequest{
			LBA:      lba,
			Count:    1,
			DestAddr: scdDiscStageOffset,
		}
		if err := halmcd.ReadCDSector(req, dst[written:written+chunk]); err != nil {
			return int(written), ErrReadFailed
		}
		written += chunk
		remaining -= chunk
		lba++
	}
	return int(written), nil
}

func platformArenaLoad(a *Arena, name string) (string, error) {
	audio.NotifyDiscAccess()
	info, err := halmcd.FindISOFile(name)
	if err != nil {
		if err == halmcd.ErrFileNotFound {
			return "", ErrNotFound
		}
		return "", ErrReadFailed
	}
	if info.Size == 0 {
		return "", nil
	}
	if a.used > a.capacity || info.Size > a.capacity-a.used || info.Size > ^uint32(0)-(halmcd.CDSectorBytes-1) {
		return "", ErrArenaFull
	}
	sectors := (info.Size + halmcd.CDSectorBytes - 1) / halmcd.CDSectorBytes
	allocBytes := sectors * halmcd.CDSectorBytes
	if allocBytes > a.capacity || a.used > a.capacity-allocBytes {
		return "", ErrArenaFull
	}
	dstOffset := a.baseOffset + a.used
	req := halmcd.CDSectorRequest{
		LBA:      info.LBA,
		Count:    uint16(sectors),
		DestAddr: dstOffset,
	}
	if err := halmcd.ReadCDSector(req, nil); err != nil {
		return "", ErrReadFailed
	}
	a.used += allocBytes
	return reg.MakeString(halmcd.WordRAM2MAddrMain(dstOffset), info.Size), nil
}

func platformArenaReset(a *Arena) {
	a.used = 0
	a.epoch++
}
