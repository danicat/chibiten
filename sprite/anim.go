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

package sprite

// AnimStep selects one FrameID and its hold duration in ticks.
type AnimStep struct {
	FrameID  uint16
	Duration uint8
}

// AnimClip defines a contiguous sequence of AnimSteps.
type AnimClip struct {
	StepOff uint16
	StepCnt uint8
	Loop    bool
}

// Animator tracks playback state for a data-driven AnimClip without allocations.
type Animator struct {
	ClipID   uint16
	StepIdx  uint8
	Tick     uint8
	Finished bool
}

// Play switches to clipID and resets playback state unless clipID is already active.
func (a *Animator) Play(clipID uint16) {
	if a.ClipID != clipID {
		a.ClipID = clipID
		a.StepIdx = 0
		a.Tick = 0
		a.Finished = false
	}
}

// Reset unconditionally restarts playback from step 0 of clipID.
func (a *Animator) Reset(clipID uint16) {
	a.ClipID = clipID
	a.StepIdx = 0
	a.Tick = 0
	a.Finished = false
}

// FrameID returns the active frame ID for the current clip and step, or 0 if out of bounds.
func (a *Animator) FrameID(clips []AnimClip, steps []AnimStep) uint16 {
	if int(a.ClipID) >= len(clips) {
		return 0
	}
	clip := &clips[a.ClipID]
	if clip.StepCnt == 0 {
		return 0
	}
	idx := a.StepIdx
	if idx >= clip.StepCnt {
		idx = clip.StepCnt - 1
	}
	sIdx := int(clip.StepOff) + int(idx)
	if sIdx < 0 || sIdx >= len(steps) {
		return 0
	}
	return steps[sIdx].FrameID
}

// Update advances playback by 1 tick and returns the active frame ID.
func (a *Animator) Update(clips []AnimClip, steps []AnimStep) uint16 {
	if int(a.ClipID) >= len(clips) {
		return 0
	}
	clip := &clips[a.ClipID]
	if clip.StepCnt == 0 {
		return 0
	}
	if a.StepIdx >= clip.StepCnt {
		a.StepIdx = clip.StepCnt - 1
	}
	sIdx := int(clip.StepOff) + int(a.StepIdx)
	if sIdx < 0 || sIdx >= len(steps) {
		return 0
	}
	if !a.Finished {
		dur := steps[sIdx].Duration
		if dur == 0 {
			dur = 1
		}
		a.Tick++
		if a.Tick >= dur {
			a.Tick = 0
			next := a.StepIdx + 1
			if next >= clip.StepCnt {
				if clip.Loop {
					a.StepIdx = 0
				} else {
					a.StepIdx = clip.StepCnt - 1
					a.Finished = true
				}
			} else {
				a.StepIdx = next
			}
		}
	}
	sIdx = int(clip.StepOff) + int(a.StepIdx)
	if sIdx < 0 || sIdx >= len(steps) {
		return 0
	}
	return steps[sIdx].FrameID
}
