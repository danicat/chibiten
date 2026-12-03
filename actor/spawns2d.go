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

package actor

// MaxCollectedFlags is the total number of persistent one-time item flags stored in CollectedMask.
const MaxCollectedFlags = 256

// CollectedMask is a zero-heap 256-bit (32-byte) bitset for tracking persistent one-time
// pickups, switches, or boss triggers across vertical and multi-room stages.
// Backed by [8]uint32 (same 32-byte footprint as [4]uint64) for Strict Hardware Go / 68K compliance.
type CollectedMask struct {
	words [8]uint32
}

// MarkCollected marks persistent flag id (0..255) as collected.
func (m *CollectedMask) MarkCollected(id uint8) {
	m.words[id>>5] |= uint32(1) << (id & 31)
}

// IsCollected reports whether persistent flag id (0..255) has been marked collected.
func (m *CollectedMask) IsCollected(id uint8) bool {
	return (m.words[id>>5] & (uint32(1) << (id & 31))) != 0
}

// ClearCollected clears a single persistent flag id (0..255).
func (m *CollectedMask) ClearCollected(id uint8) {
	m.words[id>>5] &^= uint32(1) << (id & 31)
}

// ResetCollected clears all 256 collected flags.
func (m *CollectedMask) ResetCollected() {
	for i := 0; i < len(m.words); i++ {
		m.words[i] = 0
	}
}

// SyncSpawns2D activates ROM SpawnPoints whose (WorldX, WorldY) enters the 2D camera rectangle
// [camX-margin, camX+viewW+margin] x [camY-margin, camY+viewH+margin].
// Each entry spawns at most once until ResetSpawns or Clear is called.
func (p *Pool) SyncSpawns2D(spawns []SpawnPoint, camX, camY, viewW, viewH, margin int16) {
	p.SyncSpawns2DWithMask(spawns, nil, camX, camY, viewW, viewH, margin)
}

// SyncSpawns2DWithMask activates ROM SpawnPoints entering the 2D camera rectangle,
// skipping any spawn index already marked collected in collected (when non-nil).
func (p *Pool) SyncSpawns2DWithMask(spawns []SpawnPoint, collected *CollectedMask, camX, camY, viewW, viewH, margin int16) {
	if len(spawns) == 0 {
		return
	}
	minX := int32(camX) - int32(margin)
	maxX := int32(camX) + int32(viewW) + int32(margin)
	minY := int32(camY) - int32(margin)
	maxY := int32(camY) + int32(viewH) + int32(margin)
	limit := len(spawns)
	if limit > int(MaxSpawns) {
		limit = int(MaxSpawns)
	}
	for i := 0; i < limit; i++ {
		if p.spawned[i] {
			continue
		}
		if collected != nil && collected.IsCollected(uint8(i)) {
			continue
		}
		sp := &spawns[i]
		wx := int32(sp.WorldX)
		wy := int32(sp.WorldY)
		if wx < minX || wx > maxX || wy < minY || wy > maxY {
			continue
		}
		slot := p.Spawn(sp.TypeID, sp.WorldX, sp.WorldY, sp.Flags)
		if slot < 0 {
			continue
		}
		p.spawned[i] = true
		a := &p.Actors[slot]
		a.SpawnIdx = uint8(i)
		a.State = sp.Param
		a.User = sp.User
	}
}
