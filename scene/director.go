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

import "github.com/danicat/chibiten"

const (
	// TransitionNone switches modes immediately without a palette fade.
	TransitionNone uint8 = 0
	// TransitionFade fades CRAM out to black, switches modes, and lets Enter configure fade-in.
	TransitionFade uint8 = 1
)

// Transition describes how Director moves from ActiveMode to NextMode.
type Transition struct {
	Kind      uint8
	FadeSpeed uint8
}

// Immediate constructs a zero-delay TransitionNone descriptor.
func Immediate() Transition {
	return Transition{Kind: TransitionNone}
}

// FadeOut constructs a TransitionFade descriptor with speed frames per CRAM step.
func FadeOut(speed uint8) Transition {
	return Transition{Kind: TransitionFade, FadeSpeed: speed}
}

// DirectorStep reports which lifecycle hooks the caller should invoke on the current frame.
type DirectorStep struct {
	ExitMode  uint8
	EnterMode uint8
	Mode      uint8
	DoExit    bool
	DoEnter   bool
	DoStep    bool
}

// Director manages mode transitions (Exit -> Enter -> Step), frame counters, and optional Fader transitions.
type Director struct {
	ActiveMode uint8
	NextMode   uint8
	PrevMode   uint8
	Frame      uint16
	Fader      Fader

	started      bool
	needEnter    bool
	hasImmediate bool
	pendingFade  bool
	fadingOut    bool
	fadeSpeed    uint8
}

// Start resets Director state and enters initialMode on the next Advance call.
func (d *Director) Start(initialMode uint8) {
	d.ActiveMode = initialMode
	d.NextMode = initialMode
	d.PrevMode = initialMode
	d.Frame = 0
	d.Fader.Reset()
	d.started = true
	d.needEnter = true
	d.hasImmediate = false
	d.pendingFade = false
	d.fadingOut = false
	d.fadeSpeed = 0
}

// Go schedules a transition to nextMode using tr.
func (d *Director) Go(nextMode uint8, tr Transition) {
	if tr.Kind == TransitionFade {
		d.NextMode = nextMode
		d.pendingFade = true
		d.fadingOut = false
		d.fadeSpeed = tr.FadeSpeed
		return
	}
	d.GoImmediate(nextMode)
}

// GoImmediate switches ActiveMode to nextMode immediately; FlushImmediate (or next Advance) runs Exit/Enter.
func (d *Director) GoImmediate(nextMode uint8) {
	if !d.started {
		d.Start(nextMode)
		return
	}
	if d.needEnter && !d.hasImmediate {
		d.ActiveMode = nextMode
		d.NextMode = nextMode
		return
	}
	d.PrevMode = d.ActiveMode
	d.ActiveMode = nextMode
	d.NextMode = nextMode
	d.Frame = 0
	d.pendingFade = false
	d.fadingOut = false
	d.hasImmediate = true
}

// Transitioning reports whether a fade-out transition is currently active.
func (d *Director) Transitioning() bool {
	return d.pendingFade || d.hasImmediate
}

// Advance progresses active mode transitions and returns Exit/Enter/Step actions for the current frame.
func (d *Director) Advance(scr *chibiten.Screen, holdFade bool) DirectorStep {
	if d.needEnter {
		d.needEnter = false
		return DirectorStep{
			EnterMode: d.ActiveMode,
			Mode:      d.ActiveMode,
			DoEnter:   true,
			DoStep:    true,
		}
	}
	if d.hasImmediate {
		d.hasImmediate = false
		return DirectorStep{
			ExitMode:  d.PrevMode,
			EnterMode: d.ActiveMode,
			Mode:      d.ActiveMode,
			DoExit:    true,
			DoEnter:   true,
			DoStep:    true,
		}
	}
	if d.pendingFade {
		if !d.fadingOut {
			d.fadingOut = true
			if scr != nil {
				d.Fader.StartOut(scr, d.fadeSpeed)
			}
			return DirectorStep{Mode: d.ActiveMode}
		}
		if scr == nil || d.Fader.Step(scr, holdFade) {
			if scr != nil {
				scr.SetDisplayEnabled(false)
			}
			d.pendingFade = false
			d.fadingOut = false
			d.PrevMode = d.ActiveMode
			d.ActiveMode = d.NextMode
			d.Frame = 0
			return DirectorStep{
				ExitMode:  d.PrevMode,
				EnterMode: d.ActiveMode,
				Mode:      d.ActiveMode,
				DoExit:    true,
				DoEnter:   true,
				DoStep:    true,
			}
		}
		return DirectorStep{Mode: d.ActiveMode}
	}
	d.Frame++
	return DirectorStep{
		Mode:   d.ActiveMode,
		DoStep: true,
	}
}

// FlushImmediate promotes any GoImmediate called during DoStep so callers can run Exit/Enter in the same frame.
func (d *Director) FlushImmediate() DirectorStep {
	if !d.hasImmediate {
		return DirectorStep{Mode: d.ActiveMode}
	}
	d.hasImmediate = false
	return DirectorStep{
		ExitMode:  d.PrevMode,
		EnterMode: d.ActiveMode,
		Mode:      d.ActiveMode,
		DoExit:    true,
		DoEnter:   true,
	}
}
