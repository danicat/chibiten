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

type prefetchEntry struct {
	name    string
	size    uint32
	state   uint8
	lba     uint32
	sectors uint16
	prgAddr uint32
}

// Disjoint 2M Word RAM staging layout:
//   - $00000..$1FFFF (128 KB): MAIN.BIN
//   - $20000..$27FFF ( 32 KB): disc.Arena (BOOT.PAK)
//   - $28000..$2FFFF ( 32 KB): asic.Viewport 2M scratch
//   - $30000..$37FFF ( 32 KB): PrefetchStageOffset (Take / OpenPack)
//   - $38000..$3DFFF ( 24 KB): PrefetchResidentOffset (TakeResident, e.g. .CSB music bank)
//   - $3E000..$3FFFF (  8 KB): _BURAM and single-sector ReadFile staging

func (p *Prefetcher) ensureCursor() {
	if p.prgCursor < halmcd.PRGStreamBase {
		p.prgCursor = halmcd.PRGStreamBase
		p.activeIdx = -1
	}
}

func (p *Prefetcher) platformQueue(name string) error {
	p.ensureCursor()
	audio.NotifyDiscAccess()
	if err := halmcd.WaitWordRAMMain(); err != nil {
		return ErrReadFailed
	}

	info, err := halmcd.FindISOFile(name)
	if err != nil {
		if err == halmcd.ErrFileNotFound {
			return ErrNotFound
		}
		return ErrReadFailed
	}
	if info.Size == 0 {
		p.entries[p.count] = prefetchEntry{name: name, state: prefetchReady}
		p.count++
		return nil
	}
	if info.Size > halmcd.WordRAM2MSize {
		return ErrArenaFull
	}

	sectors := uint16((info.Size + halmcd.CDSectorBytes - 1) >> 11)
	allocBytes := uint32(sectors) << 11
	if p.prgCursor >= halmcd.PRGStreamEnd || allocBytes > halmcd.PRGStreamEnd-p.prgCursor {
		return ErrArenaFull
	}

	idx := p.count
	state := prefetchQueued
	if p.activeIdx < 0 {
		if err := halmcd.StartStreamPRG(info.LBA, sectors, p.prgCursor); err != nil {
			return ErrReadFailed
		}
		state = prefetchStreaming
		p.activeIdx = int8(idx)
	}
	p.entries[idx] = prefetchEntry{
		name:    name,
		size:    info.Size,
		state:   state,
		lba:     info.LBA,
		sectors: sectors,
		prgAddr: p.prgCursor,
	}
	p.prgCursor += allocBytes
	p.count++
	return nil
}

func (p *Prefetcher) startNextStream() {
	for i := 0; i < int(p.count); i++ {
		e := &p.entries[i]
		if e.state == prefetchQueued {
			audio.NotifyDiscAccess()
			if err := halmcd.StartStreamPRG(e.lba, e.sectors, e.prgAddr); err == nil {
				e.state = prefetchStreaming
				p.activeIdx = int8(i)
				return
			}
			e.state = prefetchFailed
		}
	}
	p.activeIdx = -1
}

func (p *Prefetcher) platformStep() {
	if p.activeIdx < 0 {
		return
	}
	p.pollTick++
	// Poll every 16 frames and only when Main-CPU owns Word RAM (never races async ASIC).
	if (p.pollTick&15) != 0 || !halmcd.IsWordRAMMainReady() {
		return
	}
	st, _, err := halmcd.PollStreamPRG()
	if err == nil && st == halmcd.StreamActive {
		return
	}
	if int(p.activeIdx) < int(p.count) {
		if err == nil && st == halmcd.StreamDone {
			p.entries[p.activeIdx].state = prefetchReady
		} else {
			// StreamError, StreamIdle, or IPC failure: fail this slot and advance
			// so activeIdx never wedges subsequent queued entries.
			p.entries[p.activeIdx].state = prefetchFailed
		}
	}
	p.activeIdx = -1
	p.startNextStream()
}

func (p *Prefetcher) platformTake(idx int) (string, bool) {
	if p.entries[idx].size > PrefetchStageCapacity {
		return "", false
	}
	return p.platformTakeAt(idx, PrefetchStageOffset)
}

func (p *Prefetcher) platformTakeResident(idx int) (string, bool) {
	if p.entries[idx].size > PrefetchResidentCapacity {
		return "", false
	}
	return p.platformTakeAt(idx, PrefetchResidentOffset)
}

func (p *Prefetcher) platformTakeAt(idx int, offset uint32) (string, bool) {
	e := &p.entries[idx]
	if e.size == 0 {
		return "", true
	}
	if offset > halmcd.WordRAM2MSize || e.size > halmcd.WordRAM2MSize-offset {
		return "", false
	}
	// Guarantee Main-CPU owns 2M Word RAM before Sub-CPU copies PRG-RAM -> Word RAM.
	if err := halmcd.WaitWordRAMMain(); err != nil {
		return "", false
	}
	if err := halmcd.CopyPRGToWordRAM(e.prgAddr, offset, e.size); err != nil {
		return "", false
	}
	return reg.MakeString(halmcd.WordRAM2MAddrMain(offset), e.size), true
}
