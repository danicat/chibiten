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

package disc

import (
	"github.com/danicat/chibiten/audio"
	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
	"github.com/danicat/chibiten/internal/hal/reg"
)

type cachePlatform struct{}

func platformCacheDefaults() (uint32, uint32) {
	base, capBytes := halmcd.SubPRGCacheRange()
	if capBytes == 0 {
		base = DefaultPRGCacheBase
		capBytes = DefaultPRGCacheCapacity
	}
	// Hardware CDC DMA (DD=5) requires 8-byte-aligned PRG-RAM destinations.
	if rem := base & 7; rem != 0 {
		pad := 8 - rem
		if pad >= capBytes {
			return base, 0
		}
		base += pad
		capBytes -= pad
	}
	if base < halmcd.DualSubBaseAddr || base >= halmcd.DualSubDefaultCacheEnd {
		return base, 0
	}
	if capBytes > halmcd.DualSubDefaultCacheEnd-base {
		capBytes = halmcd.DualSubDefaultCacheEnd - base
	}
	return base, capBytes
}

func platformCacheLoad(c *Cache, name string) (string, error) {
	if !IsValidISO83Name(name) {
		return "", ErrInvalidName
	}

	key := normalizeCacheKey(name)
	if key[0] != 0 {
		if off, size, ok := c.lookupEntry(key); ok {
			if size == 0 {
				return "", nil
			}
			return reg.MakeString(c.baseAddr+off, size), nil
		}
	}

	audio.NotifyDiscAccess()
	info, err := halmcd.SubFindISOFile(name)
	if err != nil {
		if err == halmcd.ErrFileNotFound {
			return "", ErrNotFound
		}
		return "", ErrReadFailed
	}
	if info.Size == 0 {
		if key[0] != 0 {
			c.recordEntry(key, c.used, 0)
		}
		return "", nil
	}

	// Ensure Hardware CDC DMA (DD=5) 8-byte alignment and PRG-RAM bounds.
	base := c.baseAddr
	if rem := base & 7; rem != 0 {
		pad := 8 - rem
		if pad >= c.capacity {
			return "", ErrCacheFull
		}
		base += pad
		c.baseAddr = base
		c.capacity -= pad
	}
	if base < halmcd.DualSubBaseAddr || base >= halmcd.DualSubDefaultCacheEnd {
		return "", ErrCacheFull
	}
	maxCap := halmcd.DualSubDefaultCacheEnd - base
	if c.capacity > maxCap {
		c.capacity = maxCap
	}

	if c.used > c.capacity || info.Size > c.capacity-c.used {
		return "", ErrCacheFull
	}
	sectors := (info.Size + halmcd.CDSectorBytes - 1) / halmcd.CDSectorBytes
	allocBytes := sectors * halmcd.CDSectorBytes
	if allocBytes > c.capacity || c.used > c.capacity-allocBytes {
		return "", ErrCacheFull
	}

	dstAddr := base + c.used
	if err := halmcd.SubReadSectors(info.LBA, uint16(sectors), dstAddr); err != nil {
		return "", ErrReadFailed
	}

	startOff := c.used
	c.used += allocBytes
	if key[0] != 0 {
		c.recordEntry(key, startOff, info.Size)
	}
	return reg.MakeString(dstAddr, info.Size), nil
}

func platformCacheReset(c *Cache) {
	for i := uint8(0); i < c.entryCount; i++ {
		c.entries[i] = cacheEntry{}
	}
	c.entryCount = 0
	c.used = 0
	c.epoch++
}

func platformCacheCopyToWordRAM(c *Cache, data string, wordRAMDst uint32) error {
	_ = c
	n := uint32(len(data))
	if n == 0 {
		return nil
	}
	if err := halmcd.SubCopyToWordRAM(reg.StringDataAddr(data), wordRAMDst, n); err != nil {
		return ErrInvalidWordRAM
	}
	return nil
}

// Direct Sub-CPU implementations of disc.FileSize, disc.ReadFile, disc.Arena,
// and disc.Prefetcher so package disc compiles cleanly on chibiten_scd_sub
// with zero COMM IPC and zero desktop/ebiten imports.

func platformFileSize(name string) (uint32, bool) {
	audio.NotifyDiscAccess()
	info, err := halmcd.SubFindISOFile(name)
	if err != nil {
		return 0, false
	}
	return info.Size, true
}

func platformReadFile(name string, dst []byte) (int, error) {
	audio.NotifyDiscAccess()
	info, err := halmcd.SubFindISOFile(name)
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
		if err := halmcd.SubReadSectors(lba, 1, halmcd.SubScratchSectorAddr); err != nil {
			return int(written), ErrReadFailed
		}
		for i := uint32(0); i < chunk; i++ {
			dst[written+i] = reg.Read8(halmcd.SubScratchSectorAddr + i)
		}
		written += chunk
		remaining -= chunk
		lba++
	}
	return int(written), nil
}

func platformArenaLoad(a *Arena, name string) (string, error) {
	if halmcd.SubWordRAMMode() != halmcd.WordRAM2M || !halmcd.SubHasWordRAM() {
		return "", ErrInvalidWordRAM
	}
	audio.NotifyDiscAccess()
	info, err := halmcd.SubFindISOFile(name)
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
	dstAddr := halmcd.WordRAM2MAddrSub(a.baseOffset + a.used)
	if err := halmcd.SubReadSectors(info.LBA, uint16(sectors), dstAddr); err != nil {
		return "", ErrReadFailed
	}
	a.used += allocBytes
	return reg.MakeString(dstAddr, info.Size), nil
}

func platformArenaReset(a *Arena) {
	a.used = 0
	a.epoch++
}

type prefetchEntry struct {
	name    string
	size    uint32
	state   uint8
	prgAddr uint32
}

func (p *Prefetcher) ensureSubCursor() {
	if p.prgCursor == 0 {
		base, capBytes := platformCacheDefaults()
		end := base + capBytes
		if end < base || end > halmcd.DualSubDefaultCacheEnd {
			end = halmcd.DualSubDefaultCacheEnd
		}
		p.prgCursor = base
		p.prgEnd = end
		p.activeIdx = -1
	}
}

func (p *Prefetcher) platformQueue(name string) error {
	p.ensureSubCursor()
	audio.NotifyDiscAccess()
	info, err := halmcd.SubFindISOFile(name)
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
	if p.prgCursor >= p.prgEnd {
		return ErrArenaFull
	}
	avail := p.prgEnd - p.prgCursor
	if info.Size > avail {
		return ErrArenaFull
	}
	sectors := (info.Size + halmcd.CDSectorBytes - 1) / halmcd.CDSectorBytes
	allocBytes := sectors * halmcd.CDSectorBytes
	if allocBytes > avail {
		return ErrArenaFull
	}
	if err := halmcd.SubReadSectors(info.LBA, uint16(sectors), p.prgCursor); err != nil {
		return ErrReadFailed
	}
	p.entries[p.count] = prefetchEntry{
		name:    name,
		size:    info.Size,
		state:   prefetchReady,
		prgAddr: p.prgCursor,
	}
	p.prgCursor += allocBytes
	p.count++
	return nil
}

func (p *Prefetcher) platformStep() {}

func (p *Prefetcher) platformTake(idx int) (string, bool) {
	e := &p.entries[idx]
	if e.size == 0 {
		return "", true
	}
	if e.size > PrefetchStageCapacity {
		return "", false
	}
	return reg.MakeString(e.prgAddr, e.size), true
}

func (p *Prefetcher) platformTakeResident(idx int) (string, bool) {
	e := &p.entries[idx]
	if e.size == 0 {
		return "", true
	}
	if e.size > PrefetchResidentCapacity {
		return "", false
	}
	return reg.MakeString(e.prgAddr, e.size), true
}

func (p *Prefetcher) platformTakeAt(idx int, offset uint32) (string, bool) {
	e := &p.entries[idx]
	if e.size == 0 {
		return "", true
	}
	mode := halmcd.SubWordRAMMode()
	limit := halmcd.WordRAM2MSize
	if mode == halmcd.WordRAM1M {
		limit = halmcd.WordRAM1MBankSize
	}
	if offset > limit || e.size > limit-offset {
		return "", false
	}
	if err := halmcd.SubCopyToWordRAM(e.prgAddr, offset, e.size); err != nil {
		return "", false
	}
	dstAddr := halmcd.WordRAM2MAddrSub(offset)
	if mode == halmcd.WordRAM1M {
		dstAddr = halmcd.SubWordRAM1MBase + offset
	}
	return reg.MakeString(dstAddr, e.size), true
}
