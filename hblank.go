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

package chibiten

import "github.com/danicat/chibiten/internal/engine"

// HBlankContext provides portable VDP mutation methods usable inside HBlank callbacks.
type HBlankContext = engine.HBlankContext

// ClearHBlankEffects removes all scheduled HBlank splits and callbacks.
func (s *Screen) ClearHBlankEffects() {
	engine.ClearHBlankEffects()
}

// SetHBlankPaletteSplit schedules a 16-color palette replacement starting at visible scanline line (0..223).
// Up to 4 distinct palette splits may be scheduled per frame.
func (s *Screen) SetHBlankPaletteSplit(line uint8, pal uint8, colors [16]Color) {
	var raw [16]uint16
	for i := 0; i < 16; i++ {
		raw[i] = colors[i].Raw()
	}
	engine.SetHBlankPaletteSplit(line, pal, raw)
}

// SetHBlankBackdropSplit schedules a backdrop palette/index change starting at visible scanline line (0..223).
func (s *Screen) SetHBlankBackdropSplit(line uint8, pal, idx uint8) {
	engine.SetHBlankBackdropSplit(line, pal, idx)
}

// SetHBlankScrollSplit schedules an active HScroll override starting at visible scanline line (0..223).
func (s *Screen) SetHBlankScrollSplit(line uint8, hA, hB int16) {
	engine.SetHBlankScrollSplit(line, hA, hB)
}

// SetHBlankCallback registers a portable HBlank callback invoked every everyNLines scanlines.
// Passing fn == nil clears the callback.
func (s *Screen) SetHBlankCallback(everyNLines uint8, fn func(line uint8, ctx *HBlankContext)) {
	engine.SetHBlankCallback(everyNLines, fn)
}
