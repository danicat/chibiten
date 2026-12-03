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

package input

// MaxActions is the maximum number of remappable logical actions in a Bindings table.
const MaxActions = 16

// Repeater implements initial-delay + periodic key repeat for menus and selectors.
type Repeater struct {
	InitialDelay uint8 // frames before first repeat (0 defaults to 18)
	Period       uint8 // frames between repeats (0 defaults to 4)
	timer        uint8
	repeating    bool
}

// Update returns true on the initial press edge and on each subsequent repeat interval while held.
func (r *Repeater) Update(held, justPressed bool) bool {
	if justPressed {
		delay := r.InitialDelay
		if delay == 0 {
			delay = 18
		}
		r.timer = delay
		r.repeating = false
		return true
	}
	if !held {
		r.timer = 0
		r.repeating = false
		return false
	}
	if r.timer > 0 {
		r.timer--
		return false
	}
	period := r.Period
	if period == 0 {
		period = 4
	}
	r.timer = period
	r.repeating = true
	return true
}

// Buffer tracks a short input buffer window (for example, jump or attack buffering).
type Buffer struct {
	frames uint8
}

// Trigger arms the buffer for frames ticks.
func (b *Buffer) Trigger(frames uint8) {
	b.frames = frames
}

// Step decrements the remaining buffer window by one frame.
func (b *Buffer) Step() {
	if b.frames > 0 {
		b.frames--
	}
}

// Active reports whether a buffered input is currently pending.
func (b *Buffer) Active() bool {
	return b.frames > 0
}

// Consume reports whether a buffered input was pending and clears it if so.
func (b *Buffer) Consume() bool {
	if b.frames == 0 {
		return false
	}
	b.frames = 0
	return true
}

// Coyote tracks a post-ledge grace window allowing late jumps after leaving solid ground.
type Coyote struct {
	frames uint8
}

// Update refreshes the grace timer while grounded, or ticks it down while airborne.
func (c *Coyote) Update(grounded bool, graceFrames uint8) {
	if grounded {
		c.frames = graceFrames
		return
	}
	if c.frames > 0 {
		c.frames--
	}
}

// Active reports whether the player is within the coyote-time grace window.
func (c *Coyote) Active() bool {
	return c.frames > 0
}

// Consume clears the coyote-time window (call when jumping to prevent double-jumps).
func (c *Coyote) Consume() {
	c.frames = 0
}

// Bindings maps logical game action IDs (0..MaxActions-1) to Mega Drive Button bitmasks.
type Bindings struct {
	Map [MaxActions]Button
}

// Bind associates actionID with button mask b.
func (b *Bindings) Bind(actionID uint8, btn Button) {
	if actionID < MaxActions {
		b.Map[actionID] = btn
	}
}

// Held reports whether any button bound to actionID is currently held by player.
func (b *Bindings) Held(player, actionID uint8) bool {
	if actionID >= MaxActions || b.Map[actionID] == 0 {
		return false
	}
	return (PadState(player) & b.Map[actionID]) != 0
}

// JustPressed reports whether the button bound to actionID transitioned to pressed this frame.
func (b *Bindings) JustPressed(player, actionID uint8) bool {
	if actionID >= MaxActions || b.Map[actionID] == 0 {
		return false
	}
	return JustPressed(player, b.Map[actionID])
}

// JustReleased reports whether the button bound to actionID transitioned to released this frame.
func (b *Bindings) JustReleased(player, actionID uint8) bool {
	if actionID >= MaxActions || b.Map[actionID] == 0 {
		return false
	}
	return JustReleased(player, b.Map[actionID])
}
