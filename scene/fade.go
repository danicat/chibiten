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

// Fader tracks the active 64-color palette and manages fade-in / fade-out transitions.
type Fader struct {
	ActivePal [chibiten.PaletteColors]chibiten.Color
	src       [chibiten.PaletteColors]chibiten.Color
	dst       [chibiten.PaletteColors]chibiten.Color
	active    bool
	fadingOut bool
}

// Reset clears active fade transition flags without altering ActivePal.
func (f *Fader) Reset() {
	f.active = false
	f.fadingOut = false
}

// Active reports whether a hardware fade step is currently running.
func (f *Fader) Active() bool {
	return f.active
}

// FadingOut reports whether a fade-to-black transition is in progress.
func (f *Fader) FadingOut() bool {
	return f.fadingOut
}

// Busy reports whether either a fade-in or fade-out transition is active.
func (f *Fader) Busy() bool {
	return f.active || f.fadingOut
}

// SetPalette copies a full 64-color palette snapshot into ActivePal.
func (f *Fader) SetPalette(pal *[chibiten.PaletteColors]chibiten.Color) {
	for i := 0; i < chibiten.PaletteColors; i++ {
		f.ActivePal[i] = pal[i]
	}
}

// SetPaletteRange updates a contiguous sub-range of ActivePal starting at start.
func (f *Fader) SetPaletteRange(start int, colors []chibiten.Color) {
	if start < 0 || start >= chibiten.PaletteColors {
		return
	}
	for i := 0; i < len(colors) && start+i < chibiten.PaletteColors; i++ {
		f.ActivePal[start+i] = colors[i]
	}
}

// Apply immediately writes ActivePal to hardware palette RAM.
func (f *Fader) Apply(scr *chibiten.Screen) {
	if scr != nil {
		scr.SetPaletteColors(0, f.ActivePal[:])
	}
}

// StartTransition begins fading between arbitrary source and destination palettes and stores dst in ActivePal.
func (f *Fader) StartTransition(scr *chibiten.Screen, src, dst *[chibiten.PaletteColors]chibiten.Color, speed uint8) {
	for i := 0; i < chibiten.PaletteColors; i++ {
		f.src[i] = src[i]
		f.dst[i] = dst[i]
		f.ActivePal[i] = dst[i]
	}
	scr.FadeStart(&f.src, &f.dst, speed)
	f.active = true
	f.fadingOut = false
}

// StartIn begins fading from black into target and records target as ActivePal.
func (f *Fader) StartIn(scr *chibiten.Screen, target *[chibiten.PaletteColors]chibiten.Color, speed uint8) {
	for i := 0; i < chibiten.PaletteColors; i++ {
		f.src[i] = 0
		f.dst[i] = target[i]
		f.ActivePal[i] = target[i]
	}
	scr.FadeStart(&f.src, &f.dst, speed)
	f.active = true
	f.fadingOut = false
}

// StartOut begins fading ActivePal down to black. Calling while already fading out is a no-op.
func (f *Fader) StartOut(scr *chibiten.Screen, speed uint8) {
	if f.fadingOut {
		return
	}
	for i := 0; i < chibiten.PaletteColors; i++ {
		f.src[i] = f.ActivePal[i]
		f.dst[i] = 0
	}
	scr.FadeStart(&f.src, &f.dst, speed)
	f.active = true
	f.fadingOut = true
}

// Step advances the active fade unless hold is true.
// It returns true on the exact frame a fade-out finishes.
func (f *Fader) Step(scr *chibiten.Screen, hold bool) bool {
	if !f.active || hold {
		return false
	}
	res := scr.FadeStep()
	if res == chibiten.FadeNone || res == chibiten.FadeLastFrame {
		f.active = false
		if f.fadingOut {
			f.fadingOut = false
			return true
		}
	}
	return false
}
