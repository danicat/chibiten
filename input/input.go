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

import (
	"github.com/danicat/chibiten/internal/engine"
	"github.com/danicat/chibiten/internal/hal/md"
)

// Button represents a Mega Drive 3-button or 6-button controller bitmask.
type Button uint16

const (
	BtnUp    Button = Button(md.PadUp)
	BtnDown  Button = Button(md.PadDown)
	BtnLeft  Button = Button(md.PadLeft)
	BtnRight Button = Button(md.PadRight)
	BtnA     Button = Button(md.PadA)
	BtnB     Button = Button(md.PadB)
	BtnC     Button = Button(md.PadC)
	BtnStart Button = Button(md.PadStart)
	BtnX     Button = Button(md.PadX)
	BtnY     Button = Button(md.PadY)
	BtnZ     Button = Button(md.PadZ)
	BtnMode  Button = Button(md.PadMode)
)

// PadState returns the currently held buttons bitmask for player (0 or 1).
func PadState(player uint8) Button {
	return Button(engine.PadState(player))
}

// IsHeld reports whether all bits in b are currently pressed for player (0 or 1).
func IsHeld(player uint8, b Button) bool {
	if b == 0 {
		return false
	}
	return (PadState(player) & b) == b
}

// JustPressed reports whether all bits in b transitioned from released to pressed this frame.
func JustPressed(player uint8, b Button) bool {
	return engine.JustPressed(player, uint16(b))
}

// JustReleased reports whether all bits in b transitioned from pressed to released this frame.
func JustReleased(player uint8, b Button) bool {
	return engine.JustReleased(player, uint16(b))
}

// IsSixButton reports whether player's controller is confirmed as a 6-button pad.
func IsSixButton(player uint8) bool {
	return engine.IsSixButton(player)
}

// IsConnected reports whether a controller is detected on player's port.
func IsConnected(player uint8) bool {
	return engine.IsConnected(player)
}
