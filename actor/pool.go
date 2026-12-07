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

// Pool manages a fixed-capacity array of actors, ROM spawn-table activation,
// fixed-point kinematics, handler dispatch, off-screen culling, and AABB overlap checks.
type Pool struct {
	Actors      [MaxActors]Actor
	ActiveCount uint8
	HighWater   uint8
	CullMargin  int16
	CamX        int16
	CamY        int16
	ViewW       int16
	ViewH       int16
	Tick        uint16
	spawned     [MaxSpawns]bool
}

// Init resets the pool and configures the off-screen cull margin (defaults to 64 if <= 0).
func (p *Pool) Init(cullMargin int16) {
	p.Clear()
	if cullMargin <= 0 {
		cullMargin = 64
	}
	p.CullMargin = cullMargin
}

// Clear despawns every actor and resets spawn deduplication state.
func (p *Pool) Clear() {
	for i := uint8(0); i < MaxActors; i++ {
		p.Actors[i] = Actor{}
	}
	for i := uint8(0); i < MaxSpawns; i++ {
		p.spawned[i] = false
	}
	p.ActiveCount = 0
	p.HighWater = 0
	p.Tick = 0
}

// ResetSpawns clears only the spawn-table deduplication state.
func (p *Pool) ResetSpawns() {
	for i := uint8(0); i < MaxSpawns; i++ {
		p.spawned[i] = false
	}
}

// Spawn allocates a free actor slot at (wx, wy) and returns its index, or -1 if full.
func (p *Pool) Spawn(typeID uint8, wx, wy int16, flags uint8) int8 {
	for i := uint8(0); i < MaxActors; i++ {
		if !p.Actors[i].Active {
			a := &p.Actors[i]
			*a = Actor{
				Active:   true,
				TypeID:   typeID,
				Flags:    flags | FlagActive,
				SpawnIdx: 0xFF,
			}
			a.SetPos(wx, wy)
			p.ActiveCount++
			if i+1 > p.HighWater {
				p.HighWater = i + 1
			}
			return int8(i)
		}
	}
	return -1
}

// Despawn deactivates slot idx and shrinks HighWater when trailing slots become free.
func (p *Pool) Despawn(idx uint8) {
	if idx >= MaxActors || !p.Actors[idx].Active {
		return
	}
	p.Actors[idx].Active = false
	p.Actors[idx].Flags = 0
	if p.ActiveCount > 0 {
		p.ActiveCount--
	}
	for p.HighWater > 0 && !p.Actors[p.HighWater-1].Active {
		p.HighWater--
	}
}

// SyncSpawns activates ROM SpawnPoints that enter [camX-lookahead, camX+viewW+lookahead].
// Each entry spawns at most once until ResetSpawns or Clear is called.
func (p *Pool) SyncSpawns(spawns []SpawnPoint, camX, viewW, lookahead int16) {
	if len(spawns) == 0 {
		return
	}
	minX := int32(camX) - int32(lookahead)
	maxX := int32(camX) + int32(viewW) + int32(lookahead)
	limit := len(spawns)
	if limit > int(MaxSpawns) {
		limit = int(MaxSpawns)
	}
	for i := 0; i < limit; i++ {
		if p.spawned[i] {
			continue
		}
		sp := &spawns[i]
		if int32(sp.WorldX) < minX || int32(sp.WorldX) > maxX {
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

// Update integrates velocities, advances timers, dispatches ROM handlers, and culls off-screen actors.
func (p *Pool) Update(handlers []HandlerFunc, camX, camY, viewW, viewH int16) {
	p.CamX = camX
	p.CamY = camY
	p.ViewW = viewW
	p.ViewH = viewH
	p.Tick++

	margin := p.CullMargin
	if margin <= 0 {
		margin = 64
	}
	minX := int32(camX) - int32(margin)
	maxX := int32(camX) + int32(viewW) + int32(margin)
	minY := int32(camY) - int32(margin)
	maxY := int32(camY) + int32(viewH) + int32(margin)

	limit := p.HighWater
	for i := uint8(0); i < limit; i++ {
		a := &p.Actors[i]
		if !a.Active {
			continue
		}
		if (a.Flags & FlagNoIntegrate) == 0 {
			a.X = a.X.Add(a.VX)
			a.Y = a.Y.Add(a.VY)
		}
		a.StateTick++
		if a.Timer > 0 {
			a.Timer--
		}
		if handlers != nil && int(a.TypeID) < len(handlers) {
			fn := handlers[a.TypeID]
			if fn != nil {
				fn(p, i)
			}
		}
		if !a.Active {
			continue
		}
		if (a.Flags & FlagPersistent) == 0 {
			wx := a.X.Int()
			wy := a.Y.Int()
			if wx < minX || wx > maxX || wy < minY || wy > maxY {
				p.Despawn(i)
			}
		}
	}
}

// WorldRect computes the world-space AABB for actor slot idx.
func (p *Pool) WorldRect(idx uint8) (x1, y1, x2, y2 int16) {
	if idx >= MaxActors || !p.Actors[idx].Active {
		return 0, 0, 0, 0
	}
	a := &p.Actors[idx]
	x1 = int16(a.X.Int()) + int16(a.Box.OffX)
	y1 = int16(a.Y.Int()) + int16(a.Box.OffY)
	x2 = x1 + int16(a.Box.W)
	y2 = y1 + int16(a.Box.H)
	return x1, y1, x2, y2
}

// OverlapsRect reports whether active actor idx overlaps the given world-space rectangle.
func (p *Pool) OverlapsRect(idx uint8, x1, y1, x2, y2 int16) bool {
	if idx >= MaxActors || !p.Actors[idx].Active {
		return false
	}
	ax1, ay1, ax2, ay2 := p.WorldRect(idx)
	return ax1 < x2 && ax2 > x1 && ay1 < y2 && ay2 > y1
}

// Overlaps reports whether active actor slots i and j overlap in world space.
func (p *Pool) Overlaps(i, j uint8) bool {
	if i == j || i >= MaxActors || j >= MaxActors || !p.Actors[i].Active || !p.Actors[j].Active {
		return false
	}
	ax1, ay1, ax2, ay2 := p.WorldRect(i)
	bx1, by1, bx2, by2 := p.WorldRect(j)
	return ax1 < bx2 && ax2 > bx1 && ay1 < by2 && ay2 > by1
}
