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

// SetScrollMode configures horizontal (HScrollFull/HScrollCell/HScrollLine)
// and vertical (VScrollFull/VScroll2Tile) scroll granularity.
func (s *Screen) SetScrollMode(hmode, vmode uint8) {
	if (hmode != HScrollFull && hmode != HScrollCell && hmode != HScrollLine) ||
		(vmode != VScrollFull && vmode != VScroll2Tile) {
		panic("chibiten: invalid scroll mode")
	}
	s.hScrollMode = hmode
	s.vScrollMode = vmode
	s.scrollModeExplicit = true
	s.scrollDirty = true
	s.hScrollFullDirty = true
	s.hScrollADirty = true
	s.hScrollBDirty = true
	s.vScrollDirty = true
}

// SetScroll sets the horizontal and vertical scroll offsets for PlaneA or PlaneB.
func (s *Screen) SetScroll(plane Plane, hScroll, vScroll int16) {
	switch plane {
	case PlaneA:
		if !s.scrollApplied || s.hScrollA != hScroll {
			s.hScrollA = hScroll
			s.hScrollADirty = true
			s.scrollDirty = true
		}
		if !s.scrollApplied || s.vScrollA != vScroll || s.vScrollA != s.appliedVScrollA {
			s.vScrollA = vScroll
			s.vScrollDirty = true
			s.scrollDirty = true
		}
	case PlaneB:
		if !s.scrollApplied || s.hScrollB != hScroll {
			s.hScrollB = hScroll
			s.hScrollBDirty = true
			s.scrollDirty = true
		}
		if !s.scrollApplied || s.vScrollB != vScroll || s.vScrollB != s.appliedVScrollB {
			s.vScrollB = vScroll
			s.vScrollDirty = true
			s.scrollDirty = true
		}
	case PlaneWindow:
		panic("chibiten: PlaneWindow does not support scrolling")
	default:
		panic("chibiten: invalid plane")
	}
}

// SetHScrollStrips enables 8-pixel cell-row parallax HScroll mode (VDP Reg 11 = 0x02)
// and sets all 28 cell-row horizontal scroll offsets for PlaneA or PlaneB.
func (s *Screen) SetHScrollStrips(plane Plane, strips [28]int16) {
	switch plane {
	case PlaneA:
		s.hStripsA = strips
		s.hStripActiveA = true
		s.hLineActiveA = false
		s.hScrollADirty = true
		if s.appliedHScrollMode != HScrollCell {
			s.hScrollFullDirty = true
		}
		s.scrollDirty = true
	case PlaneB:
		s.hStripsB = strips
		s.hStripActiveB = true
		s.hLineActiveB = false
		s.hScrollBDirty = true
		s.hStripBMinDirty = 0
		s.hStripBMaxDirty = md.ScreenCellRows
		if s.appliedHScrollMode != HScrollCell {
			s.hScrollFullDirty = true
		}
		s.scrollDirty = true
	case PlaneWindow:
		panic("chibiten: PlaneWindow does not support scrolling")
	default:
		panic("chibiten: invalid plane")
	}
}

// SetHScrollStripRange sets PlaneA or PlaneB cell-row horizontal scroll offsets for rows [startRow, endRow)
// in place without copying the full 28-row strip array, enabling HScrollCell mode.
func (s *Screen) SetHScrollStripRange(plane Plane, startRow, endRow uint8, offset int16) {
	if endRow > md.ScreenCellRows {
		endRow = md.ScreenCellRows
	}
	if startRow >= endRow {
		return
	}
	switch plane {
	case PlaneA:
		for r := startRow; r < endRow; r++ {
			s.hStripsA[r] = offset
		}
		if !s.hStripActiveA || s.hLineActiveA || s.appliedHScrollMode != HScrollCell {
			s.hScrollFullDirty = true
		}
		s.hStripActiveA = true
		s.hLineActiveA = false
		s.hScrollADirty = true
		s.scrollDirty = true
	case PlaneB:
		for r := startRow; r < endRow; r++ {
			s.hStripsB[r] = offset
		}
		if !s.hStripActiveB || s.hLineActiveB || s.appliedHScrollMode != HScrollCell {
			s.hScrollFullDirty = true
		} else if s.hStripBMaxDirty == 0 {
			s.hStripBMinDirty = startRow
			s.hStripBMaxDirty = endRow
		} else {
			if startRow < s.hStripBMinDirty {
				s.hStripBMinDirty = startRow
			}
			if endRow > s.hStripBMaxDirty {
				s.hStripBMaxDirty = endRow
			}
		}
		s.hStripActiveB = true
		s.hLineActiveB = false
		s.hScrollBDirty = true
		s.scrollDirty = true
	case PlaneWindow:
		panic("chibiten: PlaneWindow does not support scrolling")
	default:
		panic("chibiten: invalid plane")
	}
}

// ClearHScrollStrips disables cell-row parallax strips for plane, reverting that plane
// to its SetScroll offset and restoring VDP Reg 11 full-screen mode (0x00) when neither
// plane uses strips or scanline HScroll.
func (s *Screen) ClearHScrollStrips(plane Plane) {
	switch plane {
	case PlaneA:
		s.hStripsA = [md.ScreenCellRows]int16{}
		s.hStripActiveA = false
		s.hScrollADirty = true
		s.hScrollFullDirty = true
		s.scrollDirty = true
	case PlaneB:
		s.hStripsB = [md.ScreenCellRows]int16{}
		s.hStripActiveB = false
		s.hScrollBDirty = true
		s.hScrollFullDirty = true
		s.scrollDirty = true
	case PlaneWindow:
		panic("chibiten: PlaneWindow does not support scrolling")
	default:
		panic("chibiten: invalid plane")
	}
}

// SetHScrollLines enables per-scanline HScroll mode and sets all MaxScanlines line offsets for plane.
func (s *Screen) SetHScrollLines(plane Plane, lines [MaxScanlines]int16) {
	switch plane {
	case PlaneA:
		hLinesUsed = true
		for y := 0; y < MaxScanlines; y++ {
			hLines[y][0] = lines[y]
		}
		s.hLineActiveA = true
		s.hScrollADirty = true
		s.hScrollFullDirty = true
		s.scrollDirty = true
	case PlaneB:
		hLinesUsed = true
		for y := 0; y < MaxScanlines; y++ {
			hLines[y][1] = lines[y]
		}
		s.hLineActiveB = true
		s.hScrollBDirty = true
		s.hScrollFullDirty = true
		s.scrollDirty = true
	case PlaneWindow:
		panic("chibiten: PlaneWindow does not support scrolling")
	default:
		panic("chibiten: invalid plane")
	}
}

// SetHScrollLine sets one scanline horizontal scroll offset (line 0..223) and enables line HScroll mode.
func (s *Screen) SetHScrollLine(plane Plane, line uint8, offset int16) {
	if int(line) >= MaxScanlines {
		panic("chibiten: HScroll scanline out of range")
	}
	switch plane {
	case PlaneA:
		hLinesUsed = true
		hLines[line][0] = offset
		s.hLineActiveA = true
		s.hScrollADirty = true
		s.hScrollFullDirty = true
		s.scrollDirty = true
	case PlaneB:
		hLinesUsed = true
		hLines[line][1] = offset
		s.hLineActiveB = true
		s.hScrollBDirty = true
		s.hScrollFullDirty = true
		s.scrollDirty = true
	case PlaneWindow:
		panic("chibiten: PlaneWindow does not support scrolling")
	default:
		panic("chibiten: invalid plane")
	}
}

// SetVScrollColumns enables 2-tile-column VScroll mode and sets all MaxScrollColumns column offsets for plane.
func (s *Screen) SetVScrollColumns(plane Plane, cols [MaxScrollColumns]int16) {
	switch plane {
	case PlaneA:
		vColsUsed = true
		for c := 0; c < MaxScrollColumns; c++ {
			vCols[c][0] = cols[c]
		}
		s.vColActiveA = true
		s.vScrollDirty = true
		s.scrollDirty = true
	case PlaneB:
		vColsUsed = true
		for c := 0; c < MaxScrollColumns; c++ {
			vCols[c][1] = cols[c]
		}
		s.vColActiveB = true
		s.vScrollDirty = true
		s.scrollDirty = true
	case PlaneWindow:
		panic("chibiten: PlaneWindow does not support scrolling")
	default:
		panic("chibiten: invalid plane")
	}
}

// SetVScrollColumn sets one 2-tile-column vertical scroll offset (col 0..19) and enables 2-tile VScroll mode.
func (s *Screen) SetVScrollColumn(plane Plane, col uint8, offset int16) {
	if col >= MaxScrollColumns {
		panic("chibiten: VScroll column out of range")
	}
	switch plane {
	case PlaneA:
		vColsUsed = true
		vCols[col][0] = offset
		s.vColActiveA = true
		s.vScrollDirty = true
		s.scrollDirty = true
	case PlaneB:
		vColsUsed = true
		vCols[col][1] = offset
		s.vColActiveB = true
		s.vScrollDirty = true
		s.scrollDirty = true
	case PlaneWindow:
		panic("chibiten: PlaneWindow does not support scrolling")
	default:
		panic("chibiten: invalid plane")
	}
}

func (s *Screen) effectiveScrollModes() (uint8, uint8) {
	if s.scrollModeExplicit {
		return s.hScrollMode, s.vScrollMode
	}
	hMode := HScrollFull
	if s.hLineActiveA || s.hLineActiveB {
		hMode = HScrollLine
	} else if s.hStripActiveA || s.hStripActiveB {
		hMode = HScrollCell
	}
	vMode := VScrollFull
	if s.vColActiveA || s.vColActiveB {
		vMode = VScroll2Tile
	}
	return hMode, vMode
}

func (s *Screen) cellRowHScroll(row uint8) (int16, int16) {
	hA := s.hScrollA
	if s.hStripActiveA {
		hA = s.hStripsA[row]
	}
	hB := s.hScrollB
	if s.hStripActiveB {
		hB = s.hStripsB[row]
	}
	return hA, hB
}

func (s *Screen) lineHScroll(line int) (int16, int16) {
	hA := s.hScrollA
	if s.hLineActiveA && hLinesUsed {
		hA = hLines[line][0]
	} else if s.hStripActiveA {
		hA = s.hStripsA[line>>3]
	}
	hB := s.hScrollB
	if s.hLineActiveB && hLinesUsed {
		hB = hLines[line][1]
	} else if s.hStripActiveB {
		hB = s.hStripsB[line>>3]
	}
	return hA, hB
}

func (s *Screen) colVScroll(col int) (int16, int16) {
	vA := s.vScrollA
	if s.vColActiveA && vColsUsed {
		vA = vCols[col][0]
	}
	vB := s.vScrollB
	if s.vColActiveB && vColsUsed {
		vB = vCols[col][1]
	}
	return vA, vB
}

// SetWindow configures the non-scrolling Window plane clip region (VDP Reg 17 and Reg 18).
func (s *Screen) SetWindow(right bool, xCells uint8, down bool, yCells uint8) {
	maxX := uint8(20)
	if s.h32Mode {
		maxX = 16
	}
	if xCells > maxX {
		xCells = maxX
	}
	if yCells > 28 {
		yCells = 28
	}
	s.winRight = right
	s.winXCells = xCells
	s.winDown = down
	s.winYCells = yCells
	s.winDirty = true
}

// HideWindow disables the non-scrolling Window overlay across the entire screen.
func (s *Screen) HideWindow() {
	s.SetWindow(false, 0, false, 0)
}

// DockWindowTop pins the top rows (0..28, in 8px tile rows) to the non-scrolling Window plane.
// Passing rows == 0 hides the Window plane.
func (s *Screen) DockWindowTop(rows uint8) {
	if rows == 0 {
		s.HideWindow()
		return
	}
	if rows > 28 {
		rows = 28
	}
	s.SetWindow(false, 0, false, rows)
}

// DockWindowBottom pins the bottom rows (0..28, in 8px tile rows) to the non-scrolling Window plane.
// Passing rows == 0 hides the Window plane.
func (s *Screen) DockWindowBottom(rows uint8) {
	if rows == 0 {
		s.HideWindow()
		return
	}
	if rows >= 28 {
		s.SetWindow(false, 0, true, 0)
		return
	}
	s.SetWindow(false, 0, true, 28-rows)
}

// DockWindowLeft pins the leftmost tileCols (even 8px tile count) to the non-scrolling Window plane.
// Passing tileCols == 0 hides the Window plane.
func (s *Screen) DockWindowLeft(tileCols uint8) {
	if tileCols == 0 {
		s.HideWindow()
		return
	}
	if (tileCols & 1) != 0 {
		panic("chibiten: DockWindowLeft tileCols must be an even number of 8px tiles")
	}
	s.SetWindow(false, tileCols>>1, false, 0)
}

// DockWindowRight pins the rightmost tileCols (even 8px tile count) to the non-scrolling Window plane.
// Passing tileCols == 0 hides the Window plane.
func (s *Screen) DockWindowRight(tileCols uint8) {
	if tileCols == 0 {
		s.HideWindow()
		return
	}
	if (tileCols & 1) != 0 {
		panic("chibiten: DockWindowRight tileCols must be an even number of 8px tiles")
	}
	maxCols := uint8(40)
	if s.h32Mode {
		maxCols = 32
	}
	if tileCols >= maxCols {
		s.SetWindow(true, 0, false, 0)
		return
	}
	s.SetWindow(true, (maxCols-tileCols)>>1, false, 0)
}
