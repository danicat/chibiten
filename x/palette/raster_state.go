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

package palette

import "github.com/danicat/chibiten"

// mdRasterState holds the zero-initialized double-buffered hardware raster split
// state machine used on Mega Drive / Sega CD builds (instantiated in .bss in raster_md.go).
type mdRasterState struct {
	front        uint8
	pendingFront uint8
	pendingSwap  bool
	pendingSeq   uint16
	cursor       uint8
	lastLine     uint8
	lastSeq      uint16
	interval     uint8

	line0Saved   bool
	line0Start   uint8
	line0Count   uint8
	line0Orig    [MaxColorsPerLine]uint16
	line0Applied [MaxColorsPerLine]uint16

	table0 RasterTable
	table1 RasterTable
}

func (s *mdRasterState) buf(idx uint8) *RasterTable {
	if idx == 0 {
		return &s.table0
	}
	return &s.table1
}

func gcdU8(a, b uint8) uint8 {
	if a == 0 {
		return b
	}
	if b == 0 {
		return a
	}
	for a != b {
		if a > b {
			a -= b
		} else {
			b -= a
		}
	}
	return a
}

func (s *mdRasterState) restoreLine0(screen *chibiten.Screen) {
	if !s.line0Saved {
		return
	}
	if screen != nil {
		for i := uint8(0); i < s.line0Count; i++ {
			flat := s.line0Start + i
			pal := flat >> 4
			idx := flat & 0x0F
			// Only restore the saved base color if the caller has not overwritten
			// this CRAM entry with a newer base palette color since ApplyRasterTable.
			if screen.PaletteColor(pal, idx).Raw() == s.line0Applied[i] {
				screen.SetPaletteEntry(pal, idx, chibiten.ColorFromRaw(s.line0Orig[i]))
			}
		}
	}
	s.line0Saved = false
	s.line0Start = 0
	s.line0Count = 0
}

func (s *mdRasterState) nextSplitForLine(line uint8, frameSeq uint16) *RasterSplit {
	if s.interval == 0 {
		return nil
	}
	tbl := s.buf(s.front)
	if frameSeq != s.lastSeq || line <= s.lastLine {
		if s.pendingSwap && frameSeq != s.pendingSeq {
			s.front = s.pendingFront
			s.pendingSwap = false
			tbl = s.buf(s.front)
		}
		s.cursor = 0
		if tbl.Count > 0 && tbl.Splits[0].Line == 0 {
			s.cursor = 1
		}
		s.lastSeq = frameSeq
	}
	s.lastLine = line
	for s.cursor < tbl.Count && tbl.Splits[s.cursor].Line < line {
		s.cursor++
	}
	if s.cursor >= tbl.Count {
		return nil
	}
	sp := &tbl.Splits[s.cursor]
	if sp.Line != line {
		return nil
	}
	s.cursor++
	return sp
}

// apply stages tbl into the double-buffered hardware state and returns
// (newInterval, shouldUpdateCallback) for the caller to register/clear on screen.
func (s *mdRasterState) apply(screen *chibiten.Screen, tbl *RasterTable, frameSeq uint16) (uint8, bool) {
	count := tbl.Count
	if count == 0 {
		s.clear(screen)
		return 0, true
	}

	// Cancel any unconsumed pending swap before writing to the inactive back buffer
	// so a frame-wrap HBlank ISR cannot switch to a partially populated table.
	s.pendingSwap = false
	back := s.front ^ 1
	dstTbl := s.buf(back)
	dstTbl.Count = count
	var firstIdx, interval uint8
	for i := uint8(0); i < count; i++ {
		src := &tbl.Splits[i]
		dst := &dstTbl.Splits[i]
		line := src.Line
		dst.Line = line
		dst.StartIndex = src.StartIndex
		dst.Count = src.Count
		for c := uint8(0); c < src.Count; c++ {
			dst.Colors[c] = src.Colors[c] & cramMask
		}
		if i == 0 && line == 0 {
			firstIdx = 1
		} else {
			interval = gcdU8(interval, line)
		}
	}

	if firstIdx == 1 {
		sp0 := &dstTbl.Splits[0]
		saveOrig := !s.line0Saved || s.line0Start != sp0.StartIndex || s.line0Count != sp0.Count
		if saveOrig {
			s.restoreLine0(screen)
			s.line0Start = sp0.StartIndex
			s.line0Count = sp0.Count
			s.line0Saved = true
		}
		for i := uint8(0); i < sp0.Count; i++ {
			flat := sp0.StartIndex + i
			pal := flat >> 4
			idx := flat & 0x0F
			cur := screen.PaletteColor(pal, idx).Raw()
			if saveOrig || cur != s.line0Applied[i] {
				s.line0Orig[i] = cur
			}
			screen.SetPaletteEntry(pal, idx, chibiten.ColorFromRaw(sp0.Colors[i]))
			s.line0Applied[i] = sp0.Colors[i]
		}
	} else {
		s.restoreLine0(screen)
	}

	prevInterval := s.interval
	if firstIdx >= count {
		interval = 0
	} else if interval == 0 {
		interval = 1
	}
	if interval == 0 {
		s.interval = 0
		s.pendingSwap = false
		s.front = back
		return 0, prevInterval != 0
	}
	if prevInterval == 0 {
		s.front = back
		s.pendingSwap = false
		s.cursor = firstIdx
		s.lastLine = 0xFF
		s.lastSeq = frameSeq
		s.interval = interval
		return interval, true
	}
	// Stage the back buffer for an atomic next-frame swap inside mdRasterHBlankCallback
	// once VBlank advances HBlankFrameSeq past pendingSeq, so mid-frame updates never tear
	// and downward-moving first split lines always reset cleanly on the next frame.
	s.pendingFront = back
	s.pendingSeq = frameSeq
	s.pendingSwap = true
	if prevInterval != interval {
		s.interval = interval
		return interval, true
	}
	return interval, false
}

func (s *mdRasterState) clear(screen *chibiten.Screen) {
	s.interval = 0
	s.pendingSwap = false
	s.lastLine = 0xFF
	s.restoreLine0(screen)
}
