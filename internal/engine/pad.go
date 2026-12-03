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

package engine

var (
	padCurr      [2]uint16
	padPrev      [2]uint16
	padSixButton [2]bool
	padConnected [2]bool
)

func checkPlayer(player uint8) {
	if player > 1 {
		panic("github.com/danicat/chibiten/input: player index must be 0 or 1")
	}
}

// UpdatePadFrame advances the button edge-detection history for player (0 or 1).
func UpdatePadFrame(player uint8, curr uint16, sixButton, connected bool) {
	checkPlayer(player)
	padPrev[player] = padCurr[player]
	padCurr[player] = curr
	padSixButton[player] = sixButton
	padConnected[player] = connected
}

// ResetPadsState clears all controller state across both ports.
func ResetPadsState() {
	padCurr = [2]uint16{}
	padPrev = [2]uint16{}
	padSixButton = [2]bool{}
	padConnected = [2]bool{}
}

// PadState returns the currently held buttons bitmask for player (0 or 1).
func PadState(player uint8) uint16 {
	checkPlayer(player)
	return padCurr[player]
}

// JustPressed reports whether all bits in mask transitioned from released to pressed this frame.
func JustPressed(player uint8, mask uint16) bool {
	checkPlayer(player)
	if mask == 0 {
		return false
	}
	return (padCurr[player]&mask) == mask && (padPrev[player]&mask) == 0
}

// JustReleased reports whether all bits in mask transitioned from pressed to released this frame.
func JustReleased(player uint8, mask uint16) bool {
	checkPlayer(player)
	if mask == 0 {
		return false
	}
	return (padCurr[player]&mask) == 0 && (padPrev[player]&mask) == mask
}

// IsSixButton reports whether player's controller is confirmed as a 6-button pad.
func IsSixButton(player uint8) bool {
	checkPlayer(player)
	return padSixButton[player]
}

// IsConnected reports whether a controller is detected on player's port.
func IsConnected(player uint8) bool {
	checkPlayer(player)
	return padConnected[player]
}
