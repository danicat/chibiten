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

//go:build !chibiten_md

package engine

import (
	"github.com/danicat/chibiten/internal/hal/md"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

// HBlankContext provides portable VDP mutation methods usable inside HBlank callbacks.
type HBlankContext struct {
	vdp *ebitenhost.VDPRenderer
}

var (
	desktopHBlankUserFn func(line uint8, ctx *HBlankContext)
	desktopHBlankCtx    HBlankContext
)

func resetHBlankPlatform() {
	desktopHBlankUserFn = nil
	desktopHBlankCtx.vdp = nil
}

func desktopHBlankTrampoline(line uint8, vdp *ebitenhost.VDPRenderer) {
	if desktopHBlankUserFn != nil {
		desktopHBlankCtx.vdp = vdp
		desktopHBlankUserFn(line, &desktopHBlankCtx)
		desktopHBlankCtx.vdp = nil
	}
}

// SyncHBlankDesktop flushes staged HBlank splits and callbacks into the desktop VDP renderer.
func SyncHBlankDesktop(vdp *ebitenhost.VDPRenderer) {
	if !hblankUsed || !hblank.dirty {
		return
	}
	if vdp != nil {
		vdp.ClearHBlank()
		for i := uint8(0); i < hblank.entryCount; i++ {
			e := hblank.entries[i]
			switch e.Kind {
			case md.HBlankSplitPalette:
				vdp.AddHBlankPaletteSplit(e.Line, e.Pal, hblank.palettes[e.PaletteIdx])
			case md.HBlankSplitBackdrop:
				vdp.AddHBlankBackdropSplit(e.Line, e.Pal, e.Idx)
			case md.HBlankSplitScroll:
				vdp.AddHBlankScrollSplit(e.Line, e.HScrollA, e.HScrollB)
			}
		}
		if hblank.callback != nil {
			desktopHBlankUserFn = hblank.callback
			vdp.SetHBlankCallback(hblank.interval, desktopHBlankTrampoline)
		} else {
			desktopHBlankUserFn = nil
		}
	}
	hblank.dirty = false
}

// SetPaletteRaw updates CRAM palette pal (0..3), index idx (0..15) for the current and subsequent scanlines.
func (c *HBlankContext) SetPaletteRaw(pal, idx uint8, bgr333 uint16) {
	c.vdp.SetCRAMRaw(pal, idx, bgr333)
}

// SetBackdrop updates the backdrop palette and color index for the current and subsequent scanlines.
func (c *HBlankContext) SetBackdrop(pal, idx uint8) {
	c.vdp.SetBackdrop(pal, idx)
}

// SetScroll overrides Plane A and Plane B horizontal scroll offsets for the current and subsequent scanlines.
func (c *HBlankContext) SetScroll(hA, hB int16) {
	c.vdp.SetHBlankActiveScroll(true, hA, hB)
}
