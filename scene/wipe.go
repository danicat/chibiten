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

// WipeDirection selects the sweep direction of a Window-plane + sprite curtain wipe.
type WipeDirection uint8

const (
	WipeRight WipeDirection = iota // horizontal sweep left-to-right
	WipeLeft                       // horizontal sweep right-to-left
	WipeDown                       // vertical sweep top-to-bottom
	WipeUp                         // vertical sweep bottom-to-top
)

// WipeConfig configures the display dimensions and optional 3-band 4x4 sprite tiles for a Wipe.
// When Tile0, Tile1, and Tile2 are all zero, Wipe operates in pure Window-plane mode.
type WipeConfig struct {
	ScreenW     int16  // active display width in pixels (0 defaults to 320)
	ScreenH     int16  // active display height in pixels (0 defaults to 224)
	Tile0       uint16 // leading 4x4 sprite tile base (0 = no sprites)
	Tile1       uint16 // middle 4x4 sprite tile base
	Tile2       uint16 // trailing 4x4 sprite tile base
	Pal         uint8  // sprite palette index (0..3)
	HighPrio    bool   // default sprite priority bit
	LowPrioRows uint8  // optional leading 32px sprite rows drawn low priority
	VertStartX  int16  // starting X pixel for vertical wipe columns
	VertCols    uint8  // number of 32px columns for vertical wipe (0 defaults to ScreenW/32)
}

func (c *WipeConfig) dims() (w, h int16) {
	w = c.ScreenW
	if w <= 0 {
		w = 320
	}
	h = c.ScreenH
	if h <= 0 {
		h = 224
	}
	return w, h
}

// Wipe manages a Mega Drive Window-plane + optional 3-band 4x4 sprite curtain transition
// (fade-in or fade-out) with zero heap allocations.
type Wipe struct {
	Active  bool
	FadeIn  bool
	Dir     WipeDirection
	StepIdx int16 // current step (0..MaxStep)
	MaxStep int16 // total steps (ScreenW/16 + 6 for horizontal, ScreenH/16 + 6 for vertical)
	Cfg     WipeConfig
}

// Reset cancels any active wipe without modifying VDP registers.
func (w *Wipe) Reset() {
	w.Active = false
	w.StepIdx = 0
}

// StartIn starts a curtain fade-in sweep in dir.
func (w *Wipe) StartIn(dir WipeDirection, cfg WipeConfig) {
	w.start(true, dir, cfg)
}

// StartOut starts a curtain fade-out sweep in dir.
func (w *Wipe) StartOut(dir WipeDirection, cfg WipeConfig) {
	w.start(false, dir, cfg)
}

func (w *Wipe) start(fadeIn bool, dir WipeDirection, cfg WipeConfig) {
	sw, sh := cfg.dims()
	maxStep := sw/16 + 6
	if dir == WipeDown || dir == WipeUp {
		maxStep = sh/16 + 6
	}
	w.Active = true
	w.FadeIn = fadeIn
	w.Dir = dir
	w.StepIdx = 0
	w.MaxStep = maxStep
	w.Cfg = cfg
}

// Step advances an active wipe by one frame and returns true on the frame it finishes.
func (w *Wipe) Step() bool {
	if !w.Active {
		return false
	}
	w.StepIdx++
	if w.StepIdx > w.MaxStep {
		w.Active = false
		return true
	}
	return false
}

// Remaining returns the number of steps left until completion (MaxStep - StepIdx).
func (w *Wipe) Remaining() int16 {
	rem := w.MaxStep - w.StepIdx
	if rem < 0 {
		return 0
	}
	return rem
}

// Draw updates the Window plane clip region and emits curtain sprites via scr.AddSprite
// for the current wipe step. No-op when inactive or scr == nil.
func (w *Wipe) Draw(scr *chibiten.Screen) {
	if !w.Active || scr == nil {
		return
	}
	DrawWipeStep(scr, w.Cfg, w.FadeIn, w.Dir, w.StepIdx)
}

// DrawWipeStep applies the Window plane mask and emits 3-band 4x4 curtain sprites
// for a single animation step (0 .. ScreenDim/16+6) using scr.AddSprite.
func DrawWipeStep(scr *chibiten.Screen, cfg WipeConfig, fadeIn bool, dir WipeDirection, step int16) {
	if scr == nil {
		return
	}
	sw, sh := cfg.dims()
	hasSprites := cfg.Tile0 != 0 || cfg.Tile1 != 0 || cfg.Tile2 != 0

	if dir == WipeDown || dir == WipeUp {
		maxUnits := sh / 16
		rem := maxUnits + 6 - step
		var y0, y1, y2 int16
		if fadeIn {
			if dir == WipeUp {
				y0 = sh + 64 - step*16
				y1 = sh + 32 - step*16
				y2 = sh - step*16
			} else {
				y0 = -96 + step*16
				y1 = -64 + step*16
				y2 = -32 + step*16
			}
			if rem > 5 {
				rows := uint8((rem - 5) * 2)
				if dir == WipeUp {
					scr.DockWindowTop(rows)
				} else {
					scr.DockWindowBottom(rows)
				}
			} else {
				scr.HideWindow()
			}
		} else {
			if dir == WipeUp {
				y0 = sh - step*16
				y1 = sh + 32 - step*16
				y2 = sh + 64 - step*16
				if rem <= maxUnits {
					if rem < 0 {
						rem = 0
					}
					scr.SetWindow(false, 0, true, uint8(rem*2))
				}
			} else {
				y0 = -32 + step*16
				y1 = -64 + step*16
				y2 = -96 + step*16
				if step > 5 {
					rows := uint8((step - 5) * 2)
					maxRows := uint8(sh / 8)
					if rows > maxRows {
						rows = maxRows
					}
					scr.DockWindowTop(rows)
				}
			}
		}
		if !hasSprites {
			return
		}
		cols := cfg.VertCols
		if cols == 0 {
			cols = uint8(sw / 32)
		}
		vFlip := fadeIn && dir == WipeUp
		for col := uint8(0); col < cols; col++ {
			sx := cfg.VertStartX + int16(col)*32
			if !scr.AddSprite(sx, y0, cfg.Tile0, 4, 4, cfg.Pal, false, vFlip, cfg.HighPrio) {
				break
			}
			if !scr.AddSprite(sx, y1, cfg.Tile1, 4, 4, cfg.Pal, false, vFlip, cfg.HighPrio) {
				break
			}
			if !scr.AddSprite(sx, y2, cfg.Tile2, 4, 4, cfg.Pal, false, vFlip, cfg.HighPrio) {
				break
			}
		}
		return
	}

	// Horizontal wipe (WipeRight / WipeLeft).
	maxUnits := uint8(sw / 16)
	rem := int16(maxUnits) + 6 - step
	var x0, x1, x2 int16
	if fadeIn {
		if dir == WipeLeft {
			x0 = sw + 64 - step*16
			x1 = sw + 32 - step*16
			x2 = sw - step*16
		} else {
			x0 = -96 + step*16
			x1 = -64 + step*16
			x2 = -32 + step*16
		}
		if rem > 5 {
			u := uint8(rem - 5)
			if u > maxUnits {
				u = maxUnits
			}
			if dir == WipeLeft {
				scr.SetWindow(false, u, false, 0)
			} else {
				scr.SetWindow(true, maxUnits-u, false, 0)
			}
		} else {
			scr.HideWindow()
		}
	} else {
		if dir == WipeLeft {
			x0 = sw - step*16
			x1 = sw + 32 - step*16
			x2 = sw + 64 - step*16
		} else {
			x0 = -32 + step*16
			x1 = -64 + step*16
			x2 = -96 + step*16
		}
		if step > 5 {
			u := uint8(step - 5)
			if u > maxUnits {
				u = maxUnits
			}
			if dir == WipeLeft {
				scr.SetWindow(true, maxUnits-u, false, 0)
			} else {
				scr.SetWindow(false, u, false, 0)
			}
		}
	}
	if !hasSprites {
		return
	}
	hFlip := (!fadeIn && dir == WipeRight) || (fadeIn && dir == WipeLeft)
	rows := uint8(sh / 32)
	for row := uint8(0); row < rows; row++ {
		prio := cfg.HighPrio
		if row < cfg.LowPrioRows {
			prio = false
		}
		sy := int16(row) * 32
		if !scr.AddSprite(x0, sy, cfg.Tile0, 4, 4, cfg.Pal, hFlip, false, prio) {
			break
		}
		if !scr.AddSprite(x1, sy, cfg.Tile1, 4, 4, cfg.Pal, hFlip, false, prio) {
			break
		}
		if !scr.AddSprite(x2, sy, cfg.Tile2, 4, 4, cfg.Pal, hFlip, false, prio) {
			break
		}
	}
}
