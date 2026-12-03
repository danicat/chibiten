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

package ui

// Menu tracks discrete cursor selection, wrap-around, disabled slot skipping, and cursor frame animation.
type Menu struct {
	Cursor     uint8
	Count      uint8
	AnimFrame  uint8
	AnimTimer  uint8
	AnimPeriod uint8
	AnimFrames uint8
	Wrap       bool
	SkipMask   uint32 // bitmask of slot indices (0..31) skipped during navigation
}

// Init resets cursor state and animation timing.
func (m *Menu) Init(count, animFrames, animPeriod uint8, wrap bool) {
	m.Cursor = 0
	m.Count = count
	m.AnimFrame = 0
	m.AnimFrames = animFrames
	m.AnimPeriod = animPeriod
	m.AnimTimer = animPeriod
	m.Wrap = wrap
	m.SkipMask = 0
}

func (m *Menu) isSkipped(idx uint8) bool {
	return idx < 32 && (m.SkipMask&(uint32(1)<<idx)) != 0
}

// MovePrev moves Cursor backward by one valid slot and returns true if Cursor changed.
func (m *Menu) MovePrev() bool {
	if m.Count <= 1 {
		return false
	}
	cur := m.Cursor
	for step := uint8(0); step < m.Count; step++ {
		if cur == 0 {
			if !m.Wrap {
				return false
			}
			cur = m.Count - 1
		} else {
			cur--
		}
		if !m.isSkipped(cur) {
			changed := cur != m.Cursor
			m.Cursor = cur
			return changed
		}
	}
	return false
}

// MoveNext moves Cursor forward by one valid slot and returns true if Cursor changed.
func (m *Menu) MoveNext() bool {
	if m.Count <= 1 {
		return false
	}
	cur := m.Cursor
	for step := uint8(0); step < m.Count; step++ {
		if cur+1 >= m.Count {
			if !m.Wrap {
				return false
			}
			cur = 0
		} else {
			cur++
		}
		if !m.isSkipped(cur) {
			changed := cur != m.Cursor
			m.Cursor = cur
			return changed
		}
	}
	return false
}

// UpdateVertical applies up/down navigation edges and returns true if Cursor changed.
func (m *Menu) UpdateVertical(up, down bool) bool {
	if up {
		return m.MovePrev()
	}
	if down {
		return m.MoveNext()
	}
	return false
}

// UpdateHorizontal applies left/right navigation edges and returns true if Cursor changed.
func (m *Menu) UpdateHorizontal(left, right bool) bool {
	if left {
		return m.MovePrev()
	}
	if right {
		return m.MoveNext()
	}
	return false
}

// TickAnim advances the cursor sprite animation frame and returns the current AnimFrame.
func (m *Menu) TickAnim() uint8 {
	if m.AnimFrames <= 1 || m.AnimPeriod == 0 {
		return m.AnimFrame
	}
	if m.AnimTimer > 0 {
		m.AnimTimer--
	}
	if m.AnimTimer == 0 {
		m.AnimTimer = m.AnimPeriod
		m.AnimFrame++
		if m.AnimFrame >= m.AnimFrames {
			m.AnimFrame = 0
		}
	}
	return m.AnimFrame
}
