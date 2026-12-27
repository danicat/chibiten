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

import "github.com/danicat/chibiten/internal/hal/md"

type hblankState struct {
	entries    [md.MaxHBlankSplits]md.HBlankSplit
	palettes   [md.MaxHBlankPalettes][md.ColorsPerPalette]uint16
	entryCount uint8
	palCount   uint8
	interval   uint8
	dirty      bool
	callback   func(line uint8, ctx *HBlankContext)
}

var (
	hblank           hblankState
	hblankUsed       bool
	hblankSplitsUsed bool
)

// ResetHBlankState clears all staged HBlank splits, callbacks, and platform ISR hooks.
func ResetHBlankState() {
	if !hblankUsed {
		return
	}
	hblank = hblankState{}
	resetHBlankPlatform()
	hblankUsed = false
	hblankSplitsUsed = false
}

// HasHBlankDirty reports whether HBlank effects have pending changes to flush.
func HasHBlankDirty() bool {
	if !hblankUsed {
		return false
	}
	return hblank.dirty
}

// HBlankUsed reports whether any HBlank effect has been configured in this run.
func HBlankUsed() bool {
	return hblankUsed
}

// HBlankSplitsUsed reports whether any scanline HBlank split has been configured in this run.
func HBlankSplitsUsed() bool {
	return hblankSplitsUsed
}

// ActiveHBlankRestoreMask returns a bitmask of CRAM palettes, backdrop, and scroll modified by HBlank.
func ActiveHBlankRestoreMask() uint8 {
	if !hblankUsed {
		return 0
	}
	if hblank.callback != nil {
		return 0x3F
	}
	var mask uint8
	for i := uint8(0); i < hblank.entryCount; i++ {
		switch hblank.entries[i].Kind {
		case md.HBlankSplitPalette:
			mask |= uint8(1) << hblank.entries[i].Pal
		case md.HBlankSplitBackdrop:
			mask |= 1 << 4
		case md.HBlankSplitScroll:
			mask |= 1 << 5
		}
	}
	return mask
}

// ClearHBlankEffects removes all scheduled HBlank splits and callbacks.
func ClearHBlankEffects() {
	if !hblankUsed {
		return
	}
	hblank = hblankState{dirty: true}
}

// SetHBlankPaletteSplit schedules a 16-color CRAM palette replacement starting at visible scanline line (0..223).
func SetHBlankPaletteSplit(line uint8, pal uint8, colors [16]uint16) {
	hblankUsed = true
	hblankSplitsUsed = true
	if int(line) >= md.ScreenHeight {
		panic("chibiten: HBlank split line out of range")
	}
	if pal >= md.CRAMPalettes {
		panic("chibiten: HBlank palette index must be 0..3")
	}
	if hblank.entryCount >= md.MaxHBlankSplits {
		panic("chibiten: HBlank split limit exceeded")
	}
	if hblank.palCount >= md.MaxHBlankPalettes {
		panic("chibiten: HBlank palette split limit exceeded")
	}
	pIdx := hblank.palCount
	for i := 0; i < md.ColorsPerPalette; i++ {
		hblank.palettes[pIdx][i] = colors[i] & 0x0EEE
	}
	hblank.palCount++
	hblank.entries[hblank.entryCount] = md.HBlankSplit{
		Line:       line,
		Kind:       md.HBlankSplitPalette,
		Pal:        pal,
		PaletteIdx: pIdx,
	}
	hblank.entryCount++
	hblank.dirty = true
}

// SetHBlankBackdropSplit schedules a backdrop palette/index change starting at visible scanline line (0..223).
func SetHBlankBackdropSplit(line uint8, pal, idx uint8) {
	hblankUsed = true
	hblankSplitsUsed = true
	if int(line) >= md.ScreenHeight {
		panic("chibiten: HBlank split line out of range")
	}
	if pal >= md.CRAMPalettes || idx >= md.ColorsPerPalette {
		panic("chibiten: HBlank backdrop palette or color index out of range")
	}
	if hblank.entryCount >= md.MaxHBlankSplits {
		panic("chibiten: HBlank split limit exceeded")
	}
	hblank.entries[hblank.entryCount] = md.HBlankSplit{
		Line: line,
		Kind: md.HBlankSplitBackdrop,
		Pal:  pal,
		Idx:  idx,
	}
	hblank.entryCount++
	hblank.dirty = true
}

// SetHBlankScrollSplit schedules an active HScroll override starting at visible scanline line (0..223).
func SetHBlankScrollSplit(line uint8, hA, hB int16) {
	hblankUsed = true
	hblankSplitsUsed = true
	if int(line) >= md.ScreenHeight {
		panic("chibiten: HBlank split line out of range")
	}
	if hblank.entryCount >= md.MaxHBlankSplits {
		panic("chibiten: HBlank split limit exceeded")
	}
	hblank.entries[hblank.entryCount] = md.HBlankSplit{
		Line:     line,
		Kind:     md.HBlankSplitScroll,
		HScrollA: hA,
		HScrollB: hB,
	}
	hblank.entryCount++
	hblank.dirty = true
}

// SetHBlankCallback registers a portable HBlank callback invoked every everyNLines scanlines.
func SetHBlankCallback(everyNLines uint8, fn func(line uint8, ctx *HBlankContext)) {
	hblankUsed = true
	if fn == nil {
		hblank.interval = 0
		hblank.callback = nil
		hblank.dirty = true
		return
	}
	if everyNLines == 0 {
		panic("chibiten: HBlank callback interval must be >= 1")
	}
	hblank.interval = everyNLines
	hblank.callback = fn
	hblank.dirty = true
}
