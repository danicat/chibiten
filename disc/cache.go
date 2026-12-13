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

// DefaultPRGCacheBase and DefaultPRGCacheCapacity define the default Sub-CPU
// PRG-RAM dynamic asset cache window ($028000..$07DFFF = 344 KB), safely above
// Sub-68K game code and below the 8 KB Sub-CPU stack ($07E000..$07FFFF).
// On chibiten_scd_sub, a zero-value Cache or NewCache(0, 0) automatically
// queries the live SUB.BIN boot-stub bounds via internal/hal/mcd.SubPRGCacheRange.
const (
	DefaultPRGCacheBase     uint32 = 0x028000
	DefaultPRGCacheCapacity uint32 = 0x056000

	// MaxCacheEntries caps the zero-heap hot-entry deduplication directory.
	MaxCacheEntries = 32
)

// Sentinel errors returned by dynamic PRG-RAM Cache operations.
const (
	ErrCacheFull      StaticError = "disc: PRG-RAM cache capacity exceeded"
	ErrStaleCacheView StaticError = "disc: cache view invalidated by Reset"
	ErrInvalidWordRAM StaticError = "disc: Word RAM destination out of bounds"
)

type cacheEntry struct {
	key  [12]byte
	off  uint32
	size uint32
}

// Cache is a dynamic, zero-heap Sub-CPU PRG-RAM asset cache fed directly by
// Hardware CDC DMA (DD=5) on Sega CD Sub-68K, with matching Desktop/Headless
// capacity enforcement and Reset() view poisoning.
//
// Stage .PAK bundles, .CSB music banks, and 64 KB RF5C164 PCM banks stay hot
// in Sub-68K PRG-RAM with zero Word RAM footprint and zero Main-CPU stalls.
type Cache struct {
	baseAddr   uint32
	capacity   uint32
	used       uint32
	epoch      uint32
	entryCount uint8
	entries    [MaxCacheEntries]cacheEntry
	configured bool
	platform   cachePlatform
}

// NewCache creates a Cache with an explicit Sub-CPU PRG-RAM base address and
// byte capacity. Passing (0, 0) uses the platform default (live SUB.BIN free
// PRG-RAM bounds on chibiten_scd_sub, DefaultPRGCacheBase/Capacity elsewhere).
func NewCache(baseAddr, capacity uint32) Cache {
	if baseAddr == 0 && capacity == 0 {
		return Cache{}
	}
	return Cache{
		baseAddr:   baseAddr,
		capacity:   capacity,
		configured: true,
	}
}

func (c *Cache) ensureInit() {
	if !c.configured {
		c.baseAddr, c.capacity = platformCacheDefaults()
		c.configured = true
	}
}

func normalizeCacheKey(name string) [12]byte {
	var key [12]byte
	start := 0
	for start < len(name) && (name[start] == ' ' || name[start] == '\t') {
		start++
	}
	if start < len(name) && name[start] == '/' {
		start++
	}
	out := 0
	for i := start; i < len(name) && out < len(key); i++ {
		ch := name[i]
		if ch == ';' || ch == ' ' || ch == '\t' {
			break
		}
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		key[out] = ch
		out++
	}
	return key
}

func (c *Cache) lookupEntry(key [12]byte) (off, size uint32, ok bool) {
	for i := uint8(0); i < c.entryCount; i++ {
		matched := true
		for j := 0; j < len(key); j++ {
			if c.entries[i].key[j] != key[j] {
				matched = false
				break
			}
		}
		if matched {
			return c.entries[i].off, c.entries[i].size, true
		}
	}
	return 0, 0, false
}

func (c *Cache) recordEntry(key [12]byte, off, size uint32) {
	if c.entryCount >= MaxCacheEntries {
		return
	}
	c.entries[c.entryCount] = cacheEntry{
		key:  key,
		off:  off,
		size: size,
	}
	c.entryCount++
}

// Load streams name from disc into the PRG-RAM cache and returns an immutable
// string view valid until Reset is called. Repeated calls for the same file
// before Reset return the hot cached view with zero CD seeks and zero extra
// capacity consumed.
func (c *Cache) Load(name string) (string, error) {
	c.ensureInit()
	return platformCacheLoad(c, name)
}

// OpenPack loads a CPAK bundle into the cache and opens a zero-copy PackView.
func (c *Cache) OpenPack(name string) (PackView, error) {
	raw, err := c.Load(name)
	if err != nil {
		return PackView{}, err
	}
	return OpenPack(raw)
}

// Reset rewinds the cache to empty, invalidating all previously returned string
// views and advancing Epoch. On desktop/headless builds, previously occupied
// bytes are poisoned with 0xDE to catch stale views deterministically.
func (c *Cache) Reset() {
	c.ensureInit()
	platformCacheReset(c)
}

// Used returns the number of sector-aligned bytes currently occupied in the cache.
func (c *Cache) Used() uint32 {
	return c.used
}

// Capacity returns the total byte capacity of the cache.
func (c *Cache) Capacity() uint32 {
	c.ensureInit()
	return c.capacity
}

// BaseAddr returns the Sub-CPU PRG-RAM base address configured for the cache.
func (c *Cache) BaseAddr() uint32 {
	c.ensureInit()
	return c.baseAddr
}

// Remaining returns the remaining free bytes available in the cache.
func (c *Cache) Remaining() uint32 {
	c.ensureInit()
	if c.used >= c.capacity {
		return 0
	}
	return c.capacity - c.used
}

// Epoch returns the generation counter incremented on every Reset.
func (c *Cache) Epoch() uint32 {
	return c.epoch
}

// CheckEpoch returns ErrStaleCacheView if epoch does not match the cache's
// current generation.
func (c *Cache) CheckEpoch(epoch uint32) error {
	if epoch != c.epoch {
		return ErrStaleCacheView
	}
	return nil
}

// CopyToWordRAM copies data (typically a hot PRG-RAM Cache view or PackView
// entry) into Word RAM at wordRAMDst (a Word RAM byte offset, or an absolute
// Sub-68K Word RAM address $080000+ / $0C0000+).
func (c *Cache) CopyToWordRAM(data string, wordRAMDst uint32) error {
	c.ensureInit()
	return platformCacheCopyToWordRAM(c, data, wordRAMDst)
}
