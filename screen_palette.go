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

// Color represents a hardware-packed palette color value (zero overhead in Strict Hardware Go).
type Color uint16

var bitMask16 = [16]uint16{
	1 << 0, 1 << 1, 1 << 2, 1 << 3,
	1 << 4, 1 << 5, 1 << 6, 1 << 7,
	1 << 8, 1 << 9, 1 << 10, 1 << 11,
	1 << 12, 1 << 13, 1 << 14, 1 << 15,
}

// RGB converts standard 8-bit RGB channels (0..255) into a Color.
func RGB(r, g, b uint8) Color {
	return Color((uint16(b>>5) << 9) | (uint16(g>>5) << 5) | (uint16(r>>5) << 1))
}

// RGB3 converts 3-bit RGB channels (0..7, clamped) into a Color.
func RGB3(r, g, b uint8) Color {
	if r > 7 {
		r = 7
	}
	if g > 7 {
		g = 7
	}
	if b > 7 {
		b = 7
	}
	return Color((uint16(b) << 9) | (uint16(g) << 5) | (uint16(r) << 1))
}

// ColorFromRaw wraps a pre-packed 16-bit hardware color word as a Color.
func ColorFromRaw(raw uint16) Color {
	return Color(raw)
}

// Raw returns the underlying packed 16-bit hardware color word.
func (c Color) Raw() uint16 {
	return uint16(c)
}

// PaletteColor returns the staged Color at palette pal (0..3), index idx (0..15).
func (s *Screen) PaletteColor(pal uint8, idx uint8) Color {
	if pal >= md.CRAMPalettes {
		panic("chibiten: palette index must be 0..3")
	}
	if idx >= md.ColorsPerPalette {
		panic("chibiten: color index must be 0..15")
	}
	return Color(s.cram[pal][idx])
}

// CyclePalette rotates palette colors [startIdx..endIdx] in palette pal by step positions
// (positive rotates toward higher indices, negative toward lower indices) and marks only those slots dirty.
func (s *Screen) CyclePalette(pal, startIdx, endIdx uint8, step int8) {
	if pal >= md.CRAMPalettes {
		panic("chibiten: palette index must be 0..3")
	}
	if endIdx >= md.ColorsPerPalette || startIdx > endIdx {
		panic("chibiten: CyclePalette index range out of bounds")
	}
	if startIdx == endIdx || step == 0 {
		return
	}
	n := int(endIdx-startIdx) + 1
	shift := int(step) % n
	if shift < 0 {
		shift += n
	}
	if shift == 0 {
		return
	}
	p := &s.cram[pal]
	var tmp [md.ColorsPerPalette]uint16
	for i := 0; i < n; i++ {
		tmp[i] = p[int(startIdx)+i]
	}
	var dirty uint16
	for i := 0; i < n; i++ {
		dst := i + shift
		if dst >= n {
			dst -= n
		}
		idx := uint8(int(startIdx) + dst)
		p[idx] = tmp[i]
		dirty |= bitMask16[idx]
	}
	s.cramDirtyMask[pal] |= dirty
	s.cramAnyDirty = true
}

// SetPaletteColor converts 3-bit RGB channels (0..7) and stages a palette update at pal (0..3), idx (0..15).
func (s *Screen) SetPaletteColor(pal uint8, idx uint8, r, g, b uint8) {
	s.SetPaletteEntry(pal, idx, RGB3(r, g, b))
}

// SetPaletteEntry stages Color c in palette pal (0..3), index idx (0..15).
func (s *Screen) SetPaletteEntry(pal uint8, idx uint8, c Color) {
	if pal >= md.CRAMPalettes {
		panic("chibiten: palette index must be 0..3")
	}
	if idx >= md.ColorsPerPalette {
		panic("chibiten: color index must be 0..15")
	}
	s.cram[pal][idx] = c.Raw() & 0x0EEE
	s.cramDirtyMask[pal] |= bitMask16[idx]
	s.cramAnyDirty = true
}

// SetPaletteColors stages a slice of Colors starting at flat palette index startIdx (0..63).
func (s *Screen) SetPaletteColors(startIdx uint8, colors []Color) {
	if uint16(startIdx)+uint16(len(colors)) > PaletteColors {
		panic("chibiten: SetPaletteColors exceeds 64-color palette")
	}
	for i := 0; i < len(colors); i++ {
		flat := startIdx + uint8(i)
		pal := flat >> 4
		idx := flat & 0x0F
		s.cram[pal][idx] = colors[i].Raw() & 0x0EEE
		s.cramDirtyMask[pal] |= bitMask16[idx]
	}
	if len(colors) > 0 {
		s.cramAnyDirty = true
	}
}

// FadeStart initiates an asynchronous 64-color palette fade from src (or current palette if nil)
// to dst at frame divider speed.
func (s *Screen) FadeStart(src, dst *[PaletteColors]Color, speed uint8) {
	if src != nil {
		for i := 0; i < PaletteColors; i++ {
			pal := i >> 4
			idx := i & 0x0F
			s.cram[pal][idx] = src[i].Raw() & 0x0EEE
			s.cramDirtyMask[pal] = 0xFFFF
		}
		s.cramAnyDirty = true
	} else {
		for pal := uint8(0); pal < md.CRAMPalettes; pal++ {
			for idx := uint8(0); idx < md.ColorsPerPalette; idx++ {
				s.cram[pal][idx] &= 0x0EEE
			}
		}
	}
	if dst != nil {
		for i := 0; i < PaletteColors; i++ {
			s.fadeTarget[i] = dst[i].Raw() & 0x0EEE
		}
	}
	s.fadeStatus = FadeInProgress
	s.fadeSpeed = speed
	s.fadeCount = 0
}

// FadeStep advances an active palette fade by one frame using hardware channel steps,
// staging changed colors and returning FadeNone, FadeInProgress, or FadeLastFrame.
func (s *Screen) FadeStep() uint8 {
	if s.fadeStatus != FadeInProgress {
		return FadeNone
	}
	s.fadeCount++
	if s.fadeCount >= s.fadeSpeed {
		s.fadeCount = 0
		anyChanged := false
		for pal := uint8(0); pal < md.CRAMPalettes; pal++ {
			p := &s.cram[pal]
			ti := pal << 4
			palChanged := false
			for idx := uint8(0); idx < md.ColorsPerPalette; idx++ {
				cur := p[idx]
				tgt := s.fadeTarget[ti]
				ti++
				if cur == tgt {
					continue
				}
				dec := ((((0x1110 | tgt) - cur) & 0x1110) ^ 0x1110) >> 3
				inc := ((((0x1110 | cur) - tgt) & 0x1110) ^ 0x1110) >> 3
				p[idx] = cur + inc - dec
				palChanged = true
			}
			if palChanged {
				s.cramDirtyMask[pal] = 0xFFFF
				s.cramAnyDirty = true
				anyChanged = true
			}
		}
		if !anyChanged {
			s.fadeStatus = FadeNone
			return FadeLastFrame
		}
	}
	return FadeInProgress
}

// SetBackdrop selects the palette and color index used for screen backdrop pixels.
func (s *Screen) SetBackdrop(pal uint8, idx uint8) {
	if pal >= md.CRAMPalettes || idx >= md.ColorsPerPalette {
		panic("chibiten: backdrop palette or color index out of range")
	}
	s.backdropPal = pal
	s.backdropIdx = idx
	s.backdropDirty = true
}

// SetHighlightShadow enables or disables hardware Shadow/Highlight blending mode.
func (s *Screen) SetHighlightShadow(enabled bool) {
	s.highlightShadow = enabled
	s.highlightShadowDirty = true
}
