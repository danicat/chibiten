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

//go:build chibiten_md && !chibiten_scd_sub

package disc

type cachePlatform struct{}

func platformCacheDefaults() (uint32, uint32) {
	return DefaultPRGCacheBase, DefaultPRGCacheCapacity
}

func platformCacheLoad(c *Cache, name string) (string, error) {
	_, _ = c, name
	return "", ErrNotSupported
}

func platformCacheReset(c *Cache) {
	c.entryCount = 0
	c.used = 0
	c.epoch++
}

func platformCacheCopyToWordRAM(c *Cache, data string, wordRAMDst uint32) error {
	_, _, _ = c, data, wordRAMDst
	return ErrNotSupported
}
