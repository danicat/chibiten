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

//go:build chibiten_md

package engine

import "github.com/danicat/chibiten/internal/hal/md"

// HBlankContext provides portable VDP mutation methods usable inside HBlank callbacks.
type HBlankContext struct {
	unused uint8
}

var (
	mdHBlankUserFn func(line uint8, ctx *HBlankContext)
	mdHBlankCtx    HBlankContext
)

func resetHBlankPlatform() {
	mdHBlankUserFn = nil
	if hblankSplitsUsed {
		md.ClearHBlankSplits()
	}
	md.SetHBlankCallback(0, nil)
}

func mdHBlankTrampoline(line uint8) {
	if mdHBlankUserFn != nil {
		mdHBlankUserFn(line, &mdHBlankCtx)
	}
}

// FlushHBlankMD flushes dirty HBlank splits and callback registration to Mega Drive hardware.
func FlushHBlankMD() {
	if !hblankUsed || !hblank.dirty {
		return
	}
	if hblankSplitsUsed {
		if hblank.entryCount == 0 {
			md.ClearHBlankSplits()
		} else {
			md.SetHBlankSplits(hblank.entries[:hblank.entryCount], hblank.palettes[:hblank.palCount])
		}
	}
	if hblank.callback != nil {
		mdHBlankUserFn = hblank.callback
		md.SetHBlankCallback(hblank.interval, mdHBlankTrampoline)
	} else {
		mdHBlankUserFn = nil
		md.SetHBlankCallback(0, nil)
	}
	hblank.dirty = false
}

// FinishHBlankFrameMD flushes pending HBlank configuration, arms the hardware H-Interrupt for the next frame,
// and returns the active restore mask for the following VBlank.
func FinishHBlankFrameMD(prevMask uint8) uint8 {
	if !hblankUsed {
		return 0
	}
	if hblank.dirty || prevMask != 0 || hblank.entryCount > 0 || hblank.callback != nil {
		FlushHBlankMD()
		md.ArmHBlankFrame()
		return ActiveHBlankRestoreMask()
	}
	return prevMask
}

// ApplyLine0HBlankSplitsMD re-applies any Line-0 HBlank splits after base VDP flushes,
// gated directly by hblankUsed so unused HBlank tables remain trimmable from WRAM.
func ApplyLine0HBlankSplitsMD() {
	if !hblankSplitsUsed {
		return
	}
	md.ApplyLine0HBlankSplits()
}

// SetPaletteRaw immediately writes a BGR333 color to CRAM palette pal (0..3), index idx (0..15).
func (c *HBlankContext) SetPaletteRaw(pal, idx uint8, bgr333 uint16) {
	md.SetCRAMColor(pal, idx, bgr333)
}

// SetBackdrop immediately updates the VDP backdrop palette and color index (Reg 7).
func (c *HBlankContext) SetBackdrop(pal, idx uint8) {
	md.SetBackdrop(pal, idx)
}

// SetScroll immediately updates Plane A and Plane B horizontal scroll offsets for subsequent scanlines.
func (c *HBlankContext) SetScroll(hA, hB int16) {
	md.SetHScrollFull(hA, hB)
}
