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

package disc

// MaxPrefetchSlots caps simultaneously queued background-streamed disc files (zero heap).
const MaxPrefetchSlots = 8

// Disjoint 2M staging windows used by Prefetcher on Sega CD (mirrored as budget
// caps on desktop so oversized packs or music banks fail fast everywhere):
//   - $30000..$37FFF (32 KB): transient stage pack staging (Take / OpenPack)
//   - $38000..$3DFFF (24 KB): persistent resident staging (TakeResident, e.g. .CSB music bank)
const (
	PrefetchStageOffset      uint32 = 0x30000
	PrefetchStageCapacity    uint32 = 0x08000
	PrefetchResidentOffset   uint32 = 0x38000
	PrefetchResidentCapacity uint32 = 0x06000
)

const (
	prefetchEmpty     uint8 = 0
	prefetchQueued    uint8 = 1
	prefetchStreaming uint8 = 2
	prefetchReady     uint8 = 3
	prefetchFailed    uint8 = 4
)

// Prefetcher streams ISO-9660 files silently in the background into the Sega CD's
// 512 KB Sub-CPU PRG-RAM ($010000..$07FFFF) via Hardware CDC DMA while gameplay runs
// at 60 FPS, with identical desktop/headless behavior.
//
// Game code never manages PRG-RAM addresses, sector counts, or DMNA/RET Word RAM
// synchronization — simply Queue(name), call Step() once per frame, and call
// OpenPack(name) or Take(name) when Ready(name) returns true.
type Prefetcher struct {
	entries   [MaxPrefetchSlots]prefetchEntry
	count     uint8
	activeIdx int8
	prgCursor uint32
	prgEnd    uint32
	pollTick  uint8
}

// Reset clears all queued and cached prefetch entries and rewinds the PRG-RAM allocator.
func (p *Prefetcher) Reset() {
	for i := uint8(0); i < MaxPrefetchSlots; i++ {
		p.entries[i] = prefetchEntry{}
	}
	p.count = 0
	p.activeIdx = -1
	p.prgCursor = 0
	p.prgEnd = 0
	p.pollTick = 0
}

// Queue schedules name for background CD-ROM prefetching into Sub-CPU PRG-RAM.
// On Sega CD, call when the CD laser is free (not playing Red Book CD-DA).
// Duplicate names are ignored cleanly.
func (p *Prefetcher) Queue(name string) error {
	if name == "" {
		return ErrNotFound
	}
	if idx := p.findEntry(name); idx >= 0 {
		return nil
	}
	if p.count >= MaxPrefetchSlots {
		return ErrArenaFull
	}
	return p.platformQueue(name)
}

// Step advances background CD-ROM streaming by one frame without blocking Main-CPU.
// Safe to call every frame in Update().
func (p *Prefetcher) Step() {
	p.platformStep()
}

// Ready reports whether name has finished streaming and can be opened immediately
// with zero CD-ROM seek latency.
func (p *Prefetcher) Ready(name string) bool {
	idx := p.findEntry(name)
	return idx >= 0 && p.entries[idx].state == prefetchReady
}

// Take stages a prefetched file into the transient staging window (up to
// PrefetchStageCapacity / 32 KB) and returns an immutable string view backed by
// zero WRAM. Returns ("", false) if name is not yet Ready or exceeds budget.
func (p *Prefetcher) Take(name string) (string, bool) {
	idx := p.findEntry(name)
	if idx < 0 || p.entries[idx].state != prefetchReady {
		return "", false
	}
	return p.platformTake(idx)
}

// TakeResident stages a prefetched file (such as a CD-streamed .CSB music bank
// up to PrefetchResidentCapacity / 24 KB) into the dedicated resident staging
// window ($38000..$3DFFF) that is never overwritten by Take or OpenPack.
// Returns ("", false) if name is not yet Ready or exceeds PrefetchResidentCapacity.
func (p *Prefetcher) TakeResident(name string) (string, bool) {
	idx := p.findEntry(name)
	if idx < 0 || p.entries[idx].state != prefetchReady {
		return "", false
	}
	return p.platformTakeResident(idx)
}

// TakeAt stages a prefetched file at an explicit staging byte offset (ignored
// on desktop beyond bounds validation) and returns an immutable zero-WRAM string
// view. Returns ("", false) if name is not yet Ready or out of bounds.
func (p *Prefetcher) TakeAt(name string, offset uint32) (string, bool) {
	idx := p.findEntry(name)
	if idx < 0 || p.entries[idx].state != prefetchReady {
		return "", false
	}
	return p.platformTakeAt(idx, offset)
}

// OpenPack stages a prefetched CPAK bundle and opens it as a zero-copy PackView.
func (p *Prefetcher) OpenPack(name string) (PackView, bool) {
	raw, ok := p.Take(name)
	if !ok {
		return PackView{}, false
	}
	pack, err := OpenPack(raw)
	if err != nil {
		return PackView{}, false
	}
	return pack, true
}

func (p *Prefetcher) findEntry(name string) int {
	for i := 0; i < int(p.count); i++ {
		if p.entries[i].name == name {
			return i
		}
	}
	return -1
}
