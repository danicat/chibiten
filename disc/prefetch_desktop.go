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

package disc

const desktopWordRAM2MSize uint32 = 0x40000

type prefetchEntry struct {
	name  string
	size  uint32
	state uint8
}

func (p *Prefetcher) platformQueue(name string) error {
	sz, ok := FileSize(name)
	if !ok {
		return ErrNotFound
	}
	if sz > desktopWordRAM2MSize {
		return ErrArenaFull
	}
	p.entries[p.count] = prefetchEntry{
		name:  name,
		size:  sz,
		state: prefetchReady,
	}
	p.count++
	return nil
}

func (p *Prefetcher) platformStep() {}

func (p *Prefetcher) platformTake(idx int) (string, bool) {
	e := &p.entries[idx]
	if e.size > PrefetchStageCapacity {
		return "", false
	}
	return p.platformTakeAt(idx, PrefetchStageOffset)
}

func (p *Prefetcher) platformTakeResident(idx int) (string, bool) {
	e := &p.entries[idx]
	if e.size > PrefetchResidentCapacity {
		return "", false
	}
	return p.platformTakeAt(idx, PrefetchResidentOffset)
}

func (p *Prefetcher) platformTakeAt(idx int, offset uint32) (string, bool) {
	e := &p.entries[idx]
	if e.size == 0 {
		return "", true
	}
	if offset > desktopWordRAM2MSize || e.size > desktopWordRAM2MSize-offset {
		return "", false
	}
	buf := make([]byte, e.size)
	n, err := ReadFile(e.name, buf)
	if err != nil {
		return "", false
	}
	return string(buf[:n]), true
}
