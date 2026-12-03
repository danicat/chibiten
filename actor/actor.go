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

import (
	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/sprite"
)

const (
	// MaxActors is the fixed per-pool actor slot capacity (zero heap allocation).
	MaxActors uint8 = 24
	// MaxSpawns is the maximum per-zone spawn table entries tracked for deduplication.
	MaxSpawns uint8 = 64
)

const (
	// FlagActive marks an allocated slot.
	FlagActive uint8 = 1 << 0
	// FlagPersistent prevents off-screen camera culling for key items or bosses.
	FlagPersistent uint8 = 1 << 1
	// FlagFlipH flips the actor facing/sprite horizontally.
	FlagFlipH uint8 = 1 << 2
	// FlagFlipV flips the actor sprite vertically.
	FlagFlipV uint8 = 1 << 3
	// FlagNoIntegrate disables automatic X += VX, Y += VY velocity integration.
	FlagNoIntegrate uint8 = 1 << 4
	// FlagSolid marks an actor that participates in solid blocking checks.
	FlagSolid uint8 = 1 << 5
)

// Box defines an axis-aligned bounding box relative to an actor's world origin.
type Box struct {
	OffX int8
	OffY int8
	W    uint8
	H    uint8
}

// Actor holds compact per-entity state inside a fixed Pool without heap allocations.
type Actor struct {
	Active    bool
	TypeID    uint8
	State     uint8
	Flags     uint8
	HP        uint8
	MaxHP     uint8
	Damage    uint8
	SpawnIdx  uint8
	X         fixed.Q16_16
	Y         fixed.Q16_16
	VX        fixed.Q16_16
	VY        fixed.Q16_16
	Timer     uint16
	StateTick uint16
	Anim      sprite.Animator
	Box       Box
	User      [4]int16
}

// SpawnPoint describes a static ROM-resident level spawn entry triggered by camera proximity.
type SpawnPoint struct {
	WorldX int16
	WorldY int16
	TypeID uint8
	Param  uint8
	Flags  uint8
	User   [4]int16
}

// HandlerFunc updates one active actor slot inside Pool.
// Games store [N]HandlerFunc tables in ROM (zero WRAM cost).
type HandlerFunc func(p *Pool, idx uint8)

// WorldX returns the truncated integer world X coordinate.
func (a *Actor) WorldX() int16 {
	return int16(a.X.Int())
}

// WorldY returns the truncated integer world Y coordinate.
func (a *Actor) WorldY() int16 {
	return int16(a.Y.Int())
}

// SetPos sets world X and Y coordinates from integer pixels.
func (a *Actor) SetPos(x, y int16) {
	a.X = fixed.FromInt(int32(x))
	a.Y = fixed.FromInt(int32(y))
}

// SetVel sets fixed-point velocity components.
func (a *Actor) SetVel(vx, vy fixed.Q16_16) {
	a.VX = vx
	a.VY = vy
}

// FlipH reports whether FlagFlipH is set.
func (a *Actor) FlipH() bool {
	return (a.Flags & FlagFlipH) != 0
}

// SetFlipH sets or clears FlagFlipH.
func (a *Actor) SetFlipH(v bool) {
	if v {
		a.Flags |= FlagFlipH
	} else {
		a.Flags &^= FlagFlipH
	}
}

// FlipV reports whether FlagFlipV is set.
func (a *Actor) FlipV() bool {
	return (a.Flags & FlagFlipV) != 0
}

// SetFlipV sets or clears FlagFlipV.
func (a *Actor) SetFlipV(v bool) {
	if v {
		a.Flags |= FlagFlipV
	} else {
		a.Flags &^= FlagFlipV
	}
}
