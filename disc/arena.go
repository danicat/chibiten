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

// DefaultStageArenaOffset is the default Word RAM byte offset (128 KB) for the
// Sega CD upper Word RAM Stage Arena in 2M layout.
const DefaultStageArenaOffset uint32 = 0x20000

// DefaultStageArenaCapacity is the default Stage Arena byte capacity (120 KB),
// leaving the top 8 KB of 2M Word RAM ($3E000..$3FFFF) reserved for Sega CD
// Backup RAM (_BURAM) and single-sector ReadFile staging.
const DefaultStageArenaCapacity uint32 = 0x1E000

// Arena is a bump-allocated, zero-WRAM disc staging arena.
//
// On Sega CD, Load streams ISO-9660 files directly into Word RAM and returns
// immutable string views backed by Word RAM (0 bytes of Main WRAM used).
// On Desktop, Load reads from the configured fs.FS into a slab with epoch
// tracking and poisons freed views on Reset to catch stale reads immediately.
type Arena struct {
	baseOffset uint32
	capacity   uint32
	used       uint32
	epoch      uint32
	slab       []byte
	configured bool
}

// NewArena creates an Arena with an explicit Word RAM byte offset (ignored on
// desktop) and byte capacity. A zero-value Arena uses DefaultStageArenaOffset
// and DefaultStageArenaCapacity automatically.
func NewArena(baseOffset, capacity uint32) Arena {
	return Arena{
		baseOffset: baseOffset,
		capacity:   capacity,
		configured: true,
	}
}

func (a *Arena) ensureInit() {
	if !a.configured {
		a.baseOffset = DefaultStageArenaOffset
		a.capacity = DefaultStageArenaCapacity
		a.configured = true
	}
}

// Load reads name from the disc into the arena and returns an immutable string
// view backed by the arena's storage. Views remain valid until Reset is called.
func (a *Arena) Load(name string) (string, error) {
	a.ensureInit()
	return platformArenaLoad(a, name)
}

// Reset rewinds the arena to empty, invalidating all previously returned string
// views and advancing Epoch.
func (a *Arena) Reset() {
	a.ensureInit()
	platformArenaReset(a)
}

// Used returns the number of bytes currently occupied in the arena.
func (a *Arena) Used() uint32 {
	return a.used
}

// Capacity returns the total byte capacity of the arena.
func (a *Arena) Capacity() uint32 {
	a.ensureInit()
	return a.capacity
}

// Epoch returns the current generation counter, incremented on every Reset.
func (a *Arena) Epoch() uint32 {
	return a.epoch
}

// CheckEpoch returns ErrStaleArenaView if epoch does not match the arena's
// current generation.
func (a *Arena) CheckEpoch(epoch uint32) error {
	if epoch != a.epoch {
		return ErrStaleArenaView
	}
	return nil
}
