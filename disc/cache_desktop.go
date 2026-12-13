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

import (
	"io/fs"
	"strings"
	"unsafe"

	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
)

type cachePlatform struct {
	slab    []byte
	wordRAM []byte
}

func platformCacheDefaults() (uint32, uint32) {
	return DefaultPRGCacheBase, DefaultPRGCacheCapacity
}

func platformCacheLoad(c *Cache, name string) (string, error) {
	desktopMu.RLock()
	fsys := desktopFS
	desktopMu.RUnlock()
	if fsys == nil {
		return "", ErrNotConfigured
	}

	trimmed := strings.TrimSpace(name)
	if !isDesktopUnrestricted() && !IsValidISO83Name(trimmed) {
		return "", ErrInvalidName
	}

	key := normalizeCacheKey(trimmed)
	if key[0] != 0 {
		if off, size, ok := c.lookupEntry(key); ok {
			if size == 0 {
				return "", nil
			}
			return unsafe.String(&c.platform.slab[off], int(size)), nil
		}
	}

	resolved, fi, err := resolveDesktopEntry(fsys, trimmed)
	if err != nil {
		return "", err
	}
	notifyDesktopAccess()

	rawSize := fi.Size()
	if rawSize < 0 || rawSize > int64(c.capacity) {
		return "", ErrCacheFull
	}
	size := uint32(rawSize)
	if size == 0 {
		if key[0] != 0 {
			c.recordEntry(key, c.used, 0)
		}
		return "", nil
	}

	const sectorSize uint32 = halmcd.CDSectorBytes
	if c.used > c.capacity || size > c.capacity-c.used || size > ^uint32(0)-(sectorSize-1) {
		return "", ErrCacheFull
	}
	allocBytes := ((size + sectorSize - 1) / sectorSize) * sectorSize
	if allocBytes > c.capacity || c.used > c.capacity-allocBytes {
		return "", ErrCacheFull
	}

	data, err := fs.ReadFile(fsys, resolved)
	if err != nil {
		return "", ErrReadFailed
	}
	if uint32(len(data)) > c.capacity-c.used {
		return "", ErrCacheFull
	}
	if uint32(len(c.platform.slab)) < c.capacity {
		c.platform.slab = make([]byte, c.capacity)
	}

	start := c.used
	copy(c.platform.slab[start:start+uint32(len(data))], data)
	c.used += allocBytes
	if key[0] != 0 {
		c.recordEntry(key, start, uint32(len(data)))
	}
	return unsafe.String(&c.platform.slab[start], len(data)), nil
}

func platformCacheReset(c *Cache) {
	if c.used > 0 && len(c.platform.slab) > 0 {
		limit := c.used
		if limit > uint32(len(c.platform.slab)) {
			limit = uint32(len(c.platform.slab))
		}
		for i := uint32(0); i < limit; i++ {
			c.platform.slab[i] = desktopArenaPoisonByte
		}
	}
	for i := uint8(0); i < c.entryCount; i++ {
		c.entries[i] = cacheEntry{}
	}
	c.entryCount = 0
	c.used = 0
	c.epoch++
}

func resolveDesktopWordRAMOffset(wordRAMDst, limit uint32) (uint32, bool) {
	if wordRAMDst >= halmcd.SubWordRAM1MBase && wordRAMDst < halmcd.SubWordRAM1MBase+halmcd.WordRAM1MBankSize {
		off := wordRAMDst - halmcd.SubWordRAM1MBase
		return off, off <= limit
	}
	if wordRAMDst >= halmcd.SubWordRAM2MBase && wordRAMDst < halmcd.SubWordRAM2MBase+halmcd.WordRAM2MSize {
		off := wordRAMDst - halmcd.SubWordRAM2MBase
		return off, off <= limit
	}
	if wordRAMDst <= limit {
		return wordRAMDst, true
	}
	return 0, false
}

func platformCacheCopyToWordRAM(c *Cache, data string, wordRAMDst uint32) error {
	if len(c.platform.wordRAM) == 0 {
		c.platform.wordRAM = make([]byte, halmcd.WordRAM2MSize)
	}
	limit := uint32(len(c.platform.wordRAM))
	off, ok := resolveDesktopWordRAMOffset(wordRAMDst, limit)
	if !ok {
		return ErrInvalidWordRAM
	}
	n := uint32(len(data))
	if n > limit-off {
		return ErrInvalidWordRAM
	}
	if n == 0 {
		return nil
	}
	copy(c.platform.wordRAM[off:off+n], data)
	return nil
}

// SetStageBuffer binds a desktop backing buffer for CopyToWordRAM (for
// example, a 128 KB 1M bank or 256 KB 2M staging slice).
func (c *Cache) SetStageBuffer(buf []byte) {
	c.platform.wordRAM = buf
}

// StagedBytes returns a slice view into the desktop staging buffer written by
// CopyToWordRAM, or nil if out of range.
func (c *Cache) StagedBytes(offset, length uint32) []byte {
	if len(c.platform.wordRAM) == 0 {
		return nil
	}
	limit := uint32(len(c.platform.wordRAM))
	off, ok := resolveDesktopWordRAMOffset(offset, limit)
	if !ok || length > limit-off {
		return nil
	}
	return c.platform.wordRAM[off : off+length]
}
