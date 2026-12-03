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

package scene

// State tracks an entity/cutscene state machine ID and elapsed frame timer.
type State struct {
	ID    uint16
	Timer uint16
}

// Reset sets ID to id and zeroes Timer.
func (s *State) Reset(id uint16) {
	s.ID = id
	s.Timer = 0
}

// Enter transitions to next if it differs from ID (or always resets Timer).
func (s *State) Enter(next uint16) {
	s.ID = next
	s.Timer = 0
}

// Tick increments Timer and returns the updated value.
func (s *State) Tick() uint16 {
	s.Timer++
	return s.Timer
}

// After increments Timer and transitions to next once Timer reaches frames, returning true on transition.
func (s *State) After(frames, next uint16) bool {
	s.Timer++
	if s.Timer >= frames {
		s.ID = next
		s.Timer = 0
		return true
	}
	return false
}
