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

import "github.com/danicat/chibiten/internal/hal/md"

// MaxParallaxBands is the fixed band capacity of ParallaxBands (zero heap allocation).
const MaxParallaxBands = 8

// ParallaxBand defines one contiguous group of 8-pixel tile rows [StartRow, EndRow)
// that scroll together at the same horizontal offset so multi-row landmarks
// (planets, stations, horizons, cloud decks) never tear across strip boundaries.
type ParallaxBand struct {
	StartRow uint8 // First 8px tile row (0..27, inclusive)
	EndRow   uint8 // Last 8px tile row (1..28, exclusive)
	Offset   int16 // Horizontal scroll offset in pixels
}

// ParallaxBands stores up to MaxParallaxBands coherent multi-row horizontal parallax
// bands in a fixed-size value struct (zero heap allocation in Strict Hardware Go).
type ParallaxBands struct {
	Bands [MaxParallaxBands]ParallaxBand
	Count uint8
}

// Reset clears all configured bands so b can be reused cleanly on the next frame or stage.
func (b *ParallaxBands) Reset() {
	b.Count = 0
}

// Add appends a coherent horizontal parallax band covering rows [startRow, endRow) at offset.
// Invalid/empty row ranges and writes beyond MaxParallaxBands are ignored safely.
func (b *ParallaxBands) Add(startRow, endRow uint8, offset int16) {
	if b.Count >= MaxParallaxBands {
		return
	}
	if endRow > md.ScreenCellRows {
		endRow = md.ScreenCellRows
	}
	if startRow >= endRow {
		return
	}
	b.Bands[b.Count] = ParallaxBand{
		StartRow: startRow,
		EndRow:   endRow,
		Offset:   offset,
	}
	b.Count++
}

// AddScaled appends a coherent horizontal parallax band covering rows [startRow, endRow)
// with offset derived via pure bit-shift division: int16(-(cameraX >> shift)).
// shift=0 scrolls at 1x speed, shift=1 at 1/2x, shift=2 at 1/4x, shift=3 at 1/8x (zero DIVU).
func (b *ParallaxBands) AddScaled(startRow, endRow uint8, cameraX int32, shift uint8) {
	b.Add(startRow, endRow, int16(-(cameraX >> shift)))
}

// SetOffset updates the horizontal offset of band idx in place.
func (b *ParallaxBands) SetOffset(idx uint8, offset int16) {
	if idx < b.Count {
		b.Bands[idx].Offset = offset
	}
}

// Apply writes all configured bands onto screen's plane using hardware HScrollCell mode.
func (b *ParallaxBands) Apply(screen *Screen, plane Plane) {
	if b.Count == 0 {
		return
	}
	screen.ApplyHScrollBands(plane, b.Bands[:b.Count])
}

// SetHUDWindow locks the top tile rows (0..topRows-1, clamped to 28) to the non-scrolling
// hardware Window Plane (VDP Reg 17 = 0, Reg 18 = topRows), freeing PlaneA to scroll
// independently as a foreground depth layer with zero PlaneA bleed into the HUD.
// Passing topRows == 0 hides the Window Plane. Redundant calls matching the already-applied
// window state are zero-overhead no-ops.
func (s *Screen) SetHUDWindow(topRows uint8) {
	if topRows > md.ScreenCellRows {
		topRows = md.ScreenCellRows
	}
	if s.winApplied && !s.winRight && s.winXCells == 0 && !s.winDown && s.winYCells == topRows {
		return
	}
	s.SetWindow(false, 0, false, topRows)
}

// SetDualScroll configures horizontal and vertical hardware scroll offsets for both PlaneA
// (foreground depth layer) and PlaneB (background layer) in one call, enabling smooth
// hardware diagonal scrolling (such as TL -> BR planetary entry) with minimal VBlank writes.
func (s *Screen) SetDualScroll(planeAX, planeAY, planeBX, planeBY int16) {
	if !s.scrollApplied || s.hScrollA != planeAX {
		s.hScrollA = planeAX
		s.hScrollADirty = true
		s.scrollDirty = true
	}
	if !s.scrollApplied || s.vScrollA != planeAY || s.vScrollA != s.appliedVScrollA {
		s.vScrollA = planeAY
		s.vScrollDirty = true
		s.scrollDirty = true
	}
	if !s.scrollApplied || s.hScrollB != planeBX {
		s.hScrollB = planeBX
		s.hScrollBDirty = true
		s.scrollDirty = true
	}
	if !s.scrollApplied || s.vScrollB != planeBY || s.vScrollB != s.appliedVScrollB {
		s.vScrollB = planeBY
		s.vScrollDirty = true
		s.scrollDirty = true
	}
}

// ClearHScrollLines disables per-scanline HScroll mode on plane so subsequent cell-strip
// or full-plane updates return to fast HScrollCell (<= 112 B) or HScrollFull (4 B) mode
// instead of looping over all 224 scanlines.
func (s *Screen) ClearHScrollLines(plane Plane) {
	switch plane {
	case PlaneA:
		if s.hLineActiveA {
			s.hLineActiveA = false
			s.hScrollADirty = true
			s.hScrollFullDirty = true
			s.scrollDirty = true
		}
	case PlaneB:
		if s.hLineActiveB {
			s.hLineActiveB = false
			s.hScrollBDirty = true
			s.hScrollFullDirty = true
			s.scrollDirty = true
		}
	case PlaneWindow:
		panic("chibiten: PlaneWindow does not support scrolling")
	default:
		panic("chibiten: invalid plane")
	}
}

// ApplyHScrollBands writes coherent multi-row horizontal scroll bands onto PlaneA or PlaneB
// in hardware HScrollCell mode (<= 112 B VBlank DMA), clearing any prior per-scanline mode
// on plane so the 224-line HScroll path is never entered accidentally.
func (s *Screen) ApplyHScrollBands(plane Plane, bands []ParallaxBand) {
	switch plane {
	case PlaneA, PlaneB:
	case PlaneWindow:
		panic("chibiten: PlaneWindow does not support scrolling")
	default:
		panic("chibiten: invalid plane")
	}
	if len(bands) == 0 {
		return
	}

	minRow := uint8(md.ScreenCellRows)
	maxRow := uint8(0)
	if plane == PlaneA {
		for i := 0; i < len(bands); i++ {
			b := bands[i]
			end := b.EndRow
			if end > md.ScreenCellRows {
				end = md.ScreenCellRows
			}
			if b.StartRow >= end {
				continue
			}
			for r := b.StartRow; r < end; r++ {
				s.hStripsA[r] = b.Offset
			}
			if b.StartRow < minRow {
				minRow = b.StartRow
			}
			if end > maxRow {
				maxRow = end
			}
		}
		if minRow >= maxRow {
			return
		}
		if !s.hStripActiveA || s.hLineActiveA || s.appliedHScrollMode != HScrollCell {
			s.hScrollFullDirty = true
		}
		s.hStripActiveA = true
		s.hLineActiveA = false
		s.hScrollADirty = true
		s.scrollDirty = true
		return
	}

	for i := 0; i < len(bands); i++ {
		b := bands[i]
		end := b.EndRow
		if end > md.ScreenCellRows {
			end = md.ScreenCellRows
		}
		if b.StartRow >= end {
			continue
		}
		for r := b.StartRow; r < end; r++ {
			s.hStripsB[r] = b.Offset
		}
		if b.StartRow < minRow {
			minRow = b.StartRow
		}
		if end > maxRow {
			maxRow = end
		}
	}
	if minRow >= maxRow {
		return
	}
	if !s.hStripActiveB || s.hLineActiveB || s.appliedHScrollMode != HScrollCell {
		s.hScrollFullDirty = true
	} else if s.hStripBMaxDirty == 0 {
		s.hStripBMinDirty = minRow
		s.hStripBMaxDirty = maxRow
	} else {
		if minRow < s.hStripBMinDirty {
			s.hStripBMinDirty = minRow
		}
		if maxRow > s.hStripBMaxDirty {
			s.hStripBMaxDirty = maxRow
		}
	}
	s.hStripActiveB = true
	s.hLineActiveB = false
	s.hScrollBDirty = true
	s.scrollDirty = true
}

// ApplyParallaxBands applies all bands stored in bands onto plane in hardware HScrollCell mode.
func (s *Screen) ApplyParallaxBands(plane Plane, bands *ParallaxBands) {
	if bands == nil || bands.Count == 0 {
		return
	}
	s.ApplyHScrollBands(plane, bands.Bands[:bands.Count])
}

// rgb3LerpLUT is a read-only 896-byte ROM lookup table (promoted to .rodata, zero WRAM)
// storing symmetric 3-bit RGB333 channel crossfades for quantized alpha steps q = 1..14
// (q = alpha >> 4; q = 0 is identically `from`, q = 15 is identically `to`).
// Entry [q-1][(a<<3)|b] = (a*(31-2*q) + b*(2*q+1) + 16) >> 5, which satisfies exact
// endpoints, strict monotonicity, and exact mirror symmetry f(a, b, alpha) == f(b, a, 255-alpha)
// across all 8x8x256 inputs with zero MULS.W.
var rgb3LerpLUT = [14][64]byte{
	{0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 3, 3, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 4, 4, 5, 5, 5, 5, 5, 5, 5, 5, 5, 6, 6, 6, 6, 6, 6, 6, 6, 6, 7, 7, 7, 7, 7, 7}, // q=1
	{0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 3, 3, 3, 3, 3, 3, 3, 3, 3, 4, 3, 4, 4, 4, 4, 4, 4, 4, 4, 4, 5, 5, 5, 5, 5, 5, 5, 5, 5, 6, 6, 6, 6, 6, 6, 6, 6, 6, 7, 7, 7, 7}, // q=2
	{0, 0, 0, 1, 1, 1, 1, 2, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 3, 3, 3, 2, 3, 3, 3, 3, 3, 4, 4, 3, 3, 4, 4, 4, 4, 4, 5, 4, 4, 4, 5, 5, 5, 5, 5, 5, 5, 5, 5, 6, 6, 6, 6, 5, 6, 6, 6, 6, 7, 7, 7}, // q=3
	{0, 0, 1, 1, 1, 1, 2, 2, 1, 1, 1, 2, 2, 2, 2, 3, 1, 2, 2, 2, 3, 3, 3, 3, 2, 2, 3, 3, 3, 4, 4, 4, 3, 3, 3, 4, 4, 4, 5, 5, 4, 4, 4, 4, 5, 5, 5, 6, 4, 5, 5, 5, 5, 6, 6, 6, 5, 5, 6, 6, 6, 6, 7, 7}, // q=4
	{0, 0, 1, 1, 1, 2, 2, 2, 1, 1, 1, 2, 2, 2, 3, 3, 1, 2, 2, 2, 3, 3, 3, 4, 2, 2, 3, 3, 3, 4, 4, 4, 3, 3, 3, 4, 4, 4, 5, 5, 3, 4, 4, 4, 5, 5, 5, 6, 4, 4, 5, 5, 5, 6, 6, 6, 5, 5, 5, 6, 6, 6, 7, 7}, // q=5
	{0, 0, 1, 1, 2, 2, 2, 3, 1, 1, 1, 2, 2, 3, 3, 3, 1, 2, 2, 2, 3, 3, 4, 4, 2, 2, 3, 3, 3, 4, 4, 5, 2, 3, 3, 4, 4, 4, 5, 5, 3, 3, 4, 4, 5, 5, 5, 6, 4, 4, 4, 5, 5, 6, 6, 6, 4, 5, 5, 5, 6, 6, 7, 7}, // q=6
	{0, 0, 1, 1, 2, 2, 3, 3, 1, 1, 1, 2, 2, 3, 3, 4, 1, 2, 2, 2, 3, 3, 4, 4, 2, 2, 3, 3, 3, 4, 4, 5, 2, 3, 3, 4, 4, 4, 5, 5, 3, 3, 4, 4, 5, 5, 5, 6, 3, 4, 4, 5, 5, 6, 6, 6, 4, 4, 5, 5, 6, 6, 7, 7}, // q=7
	{0, 1, 1, 2, 2, 3, 3, 4, 0, 1, 2, 2, 3, 3, 4, 4, 1, 1, 2, 3, 3, 4, 4, 5, 1, 2, 2, 3, 4, 4, 5, 5, 2, 2, 3, 3, 4, 5, 5, 6, 2, 3, 3, 4, 4, 5, 6, 6, 3, 3, 4, 4, 5, 5, 6, 7, 3, 4, 4, 5, 5, 6, 6, 7}, // q=8
	{0, 1, 1, 2, 2, 3, 4, 4, 0, 1, 2, 2, 3, 3, 4, 5, 1, 1, 2, 3, 3, 4, 4, 5, 1, 2, 2, 3, 4, 4, 5, 5, 2, 2, 3, 3, 4, 5, 5, 6, 2, 3, 3, 4, 4, 5, 6, 6, 2, 3, 4, 4, 5, 5, 6, 7, 3, 3, 4, 5, 5, 6, 6, 7}, // q=9
	{0, 1, 1, 2, 3, 3, 4, 5, 0, 1, 2, 2, 3, 4, 4, 5, 1, 1, 2, 3, 3, 4, 5, 5, 1, 2, 2, 3, 4, 4, 5, 6, 1, 2, 3, 3, 4, 5, 5, 6, 2, 2, 3, 4, 4, 5, 6, 6, 2, 3, 3, 4, 5, 5, 6, 7, 2, 3, 4, 4, 5, 6, 6, 7}, // q=10
	{0, 1, 1, 2, 3, 4, 4, 5, 0, 1, 2, 2, 3, 4, 5, 5, 1, 1, 2, 3, 3, 4, 5, 6, 1, 2, 2, 3, 4, 4, 5, 6, 1, 2, 3, 3, 4, 5, 5, 6, 1, 2, 3, 4, 4, 5, 6, 6, 2, 2, 3, 4, 5, 5, 6, 7, 2, 3, 3, 4, 5, 6, 6, 7}, // q=11
	{0, 1, 2, 2, 3, 4, 5, 5, 0, 1, 2, 3, 3, 4, 5, 6, 0, 1, 2, 3, 4, 4, 5, 6, 1, 1, 2, 3, 4, 5, 5, 6, 1, 2, 2, 3, 4, 5, 6, 6, 1, 2, 3, 3, 4, 5, 6, 7, 1, 2, 3, 4, 4, 5, 6, 7, 2, 2, 3, 4, 5, 5, 6, 7}, // q=12
	{0, 1, 2, 3, 3, 4, 5, 6, 0, 1, 2, 3, 4, 4, 5, 6, 0, 1, 2, 3, 4, 5, 5, 6, 0, 1, 2, 3, 4, 5, 6, 6, 1, 1, 2, 3, 4, 5, 6, 7, 1, 2, 2, 3, 4, 5, 6, 7, 1, 2, 3, 3, 4, 5, 6, 7, 1, 2, 3, 4, 4, 5, 6, 7}, // q=13
	{0, 1, 2, 3, 4, 5, 5, 6, 0, 1, 2, 3, 4, 5, 6, 6, 0, 1, 2, 3, 4, 5, 6, 7, 0, 1, 2, 3, 4, 5, 6, 7, 0, 1, 2, 3, 4, 5, 6, 7, 0, 1, 2, 3, 4, 5, 6, 7, 1, 1, 2, 3, 4, 5, 6, 7, 1, 2, 2, 3, 4, 5, 6, 7}, // q=14
}

// LerpPaletteRGB333 blends two 16-color RGB333 palettes (48 bytes = 16 x [R,G,B] in 0..7)
// into dst using alpha (0 = 100% from, 255 = 100% to) with zero 68000 multiplies or divisions.
func LerpPaletteRGB333(dst, from, to *[48]byte, alpha uint8) {
	if dst == nil {
		panic("chibiten: LerpPaletteRGB333 nil palette pointer")
	}
	if from == nil {
		panic("chibiten: LerpPaletteRGB333 nil palette pointer")
	}
	if to == nil {
		panic("chibiten: LerpPaletteRGB333 nil palette pointer")
	}
	if alpha < 16 {
		for i, v := range from {
			if v > 7 {
				v = 7
			}
			dst[i] = v
		}
		return
	}
	if alpha >= 240 {
		for i, v := range to {
			if v > 7 {
				v = 7
			}
			dst[i] = v
		}
		return
	}
	if from == to {
		for i, v := range from {
			if v > 7 {
				v = 7
			}
			dst[i] = v
		}
		return
	}
	row := &rgb3LerpLUT[(alpha>>4)-1]
	for i, a := range from {
		b := to[i]
		if (a | b) <= 7 {
			dst[i] = row[(a<<3)|b]
			continue
		}
		if a > 7 {
			a = 7
		}
		if b > 7 {
			b = 7
		}
		dst[i] = row[(a<<3)|b]
	}
}

// LoadPaletteRGB333 stages a 16-color RGB333 palette (48 bytes = 16 x [R,G,B] in 0..7)
// directly into hardware palette pal (0..3), marking only changed CRAM slots dirty.
func (s *Screen) LoadPaletteRGB333(pal uint8, rgb *[48]byte) {
	if pal >= md.CRAMPalettes {
		panic("chibiten: palette index must be 0..3")
	}
	if rgb == nil {
		panic("chibiten: LoadPaletteRGB333 nil palette pointer")
	}
	p := &s.cram[pal]
	var dirty uint16
	off := 45
	for idx := int16(md.ColorsPerPalette - 1); idx >= 0; idx-- {
		c := rgb[off+2]
		if c > 7 {
			c = 7
		}
		packed := uint16(c)

		c = rgb[off+1]
		if c > 7 {
			c = 7
		}
		packed = (packed << 4) | uint16(c)

		c = rgb[off]
		if c > 7 {
			c = 7
		}
		packed = ((packed << 4) | uint16(c)) << 1
		off -= 3

		dirty += dirty
		slot := &p[idx]
		if *slot != packed {
			*slot = packed
			dirty++
		}
	}
	if dirty != 0 {
		s.cramDirtyMask[pal] |= dirty
		s.cramAnyDirty = true
	}
}

func lerpRGB3ClampSlow(row *[64]byte, a, b uint8) uint8 {
	if a > 7 {
		a = 7
	}
	if b > 7 {
		b = 7
	}
	return row[(a<<3)|b]
}

// FadePaletteRGB333 crossfades hardware palette pal (0..3) between two 16-color RGB333
// palettes (48 bytes = 16 x [R,G,B] in 0..7) at alpha (0 = 100% from, 255 = 100% to)
// with zero 68000 multiplies or divisions, marking only changed CRAM entries dirty.
func (s *Screen) FadePaletteRGB333(pal uint8, from, to *[48]byte, alpha uint8) {
	if pal >= md.CRAMPalettes {
		panic("chibiten: palette index must be 0..3")
	}
	if from == nil {
		panic("chibiten: FadePaletteRGB333 nil palette pointer")
	}
	if to == nil {
		panic("chibiten: FadePaletteRGB333 nil palette pointer")
	}
	if alpha < 16 {
		s.LoadPaletteRGB333(pal, from)
		return
	}
	if alpha >= 240 {
		s.LoadPaletteRGB333(pal, to)
		return
	}
	if from == to {
		s.LoadPaletteRGB333(pal, from)
		return
	}
	row := &rgb3LerpLUT[(alpha>>4)-1]
	p := &s.cram[pal]
	var dirty uint16
	off := 45
	for idx := int16(md.ColorsPerPalette - 1); idx >= 0; idx-- {
		var ch uint8
		a := from[off+2]
		b := to[off+2]
		if (a | b) <= 7 {
			ch = row[(a<<3)|b]
		} else {
			ch = lerpRGB3ClampSlow(row, a, b)
		}
		packed := uint16(ch)

		a = from[off+1]
		b = to[off+1]
		if (a | b) <= 7 {
			ch = row[(a<<3)|b]
		} else {
			ch = lerpRGB3ClampSlow(row, a, b)
		}
		packed = (packed << 4) | uint16(ch)

		a = from[off]
		b = to[off]
		if (a | b) <= 7 {
			ch = row[(a<<3)|b]
		} else {
			ch = lerpRGB3ClampSlow(row, a, b)
		}
		packed = ((packed << 4) | uint16(ch)) << 1
		off -= 3

		dirty += dirty
		slot := &p[idx]
		if *slot != packed {
			*slot = packed
			dirty++
		}
	}
	if dirty != 0 {
		s.cramDirtyMask[pal] |= dirty
		s.cramAnyDirty = true
	}
}
