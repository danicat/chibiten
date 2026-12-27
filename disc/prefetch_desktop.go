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

import "io/fs"

const desktopWordRAM2MSize uint32 = 0x40000

type prefetchEntry struct {
	name  string
	size  uint32
	state uint8
	data  []byte
}

func (p *Prefetcher) platformQueue(name string) error {
	desktopMu.RLock()
	fsys := desktopFS
	desktopMu.RUnlock()
	if fsys == nil {
		return ErrNotFound
	}
	resolved, fi, err := resolveDesktopEntry(fsys, name)
	if err != nil {
		if err == ErrInvalidName {
			return ErrInvalidName
		}
		return ErrNotFound
	}
	sz := uint32(fi.Size())
	if sz > desktopWordRAM2MSize {
		return ErrArenaFull
	}
	notifyDesktopAccess()
	var data []byte
	if sz > 0 {
		raw, rerr := fs.ReadFile(fsys, resolved)
		if rerr != nil {
			return ErrReadFailed
		}
		data = raw
	}
	p.entries[p.count] = prefetchEntry{
		name:  name,
		size:  uint32(len(data)),
		state: prefetchReady,
		data:  data,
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
	return string(e.data), true
}
