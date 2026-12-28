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

//go:build !chibiten_scd_sub

package tilemap

import "github.com/danicat/chibiten"

// MaxParallaxBands is the maximum number of declarative cell-row parallax bands in a ParallaxConfig.
const MaxParallaxBands = 8

// ParallaxBand defines the horizontal scroll rule for Plane B cell rows [StartRow, EndRow).
type ParallaxBand struct {
	StartRow  uint8  // inclusive VDP cell row (0..27)
	EndRow    uint8  // exclusive VDP cell row (1..28)
	UseCam    bool   // subtract (camX >> CamShift)
	CamShift  uint8  // camera divisor shift (0=1x, 1=1/2x, 2=1/4x, 3=1/8x)
	AutoRight bool   // add (tick >> AutoShift) & AutoMask
	AutoLeft  bool   // subtract (tick >> AutoShift) & AutoMask
	AutoShift uint8  // tick right-shift divisor (1 = 0.5 px/frame)
	AutoMask  uint16 // optional wrap mask applied before adding/subtracting (0 = unmasked)
}

// ParallaxConfig describes a stage's Plane B horizontal parallax bands.
// Count == 0 selects HScrollFull (no per-row strips).
type ParallaxConfig struct {
	Bands [MaxParallaxBands]ParallaxBand
	Count uint8
}

// Scroller manages Plane A/B scrolling, incremental 68K-safe Plane A column streaming,
// and declarative Plane B cell-row parallax strips with zero heap allocations.
type Scroller struct {
	CamX         int16
	MaxCamX      int16
	ScrollYA     int16
	ScrollYB     int16
	StartRow     uint8 // starting plane/map row for streamed columns (default 0; e.g. 3 for top HUD)
	RowsPerFrame uint8 // rows streamed per Sync frame (0 => auto: 16 rows/frame at <=3px/f, full columns at >=4px/f)
	prevCamX     int16
	prevScrollYA int16
	prevScrollYB int16
	prevPlaneBX  int16
	inited       bool
	colClean     bool
	streamedCol  [128]int16
	streamColWC  int16
	streamRow    uint8
	colBuf       [32]uint16
	parallax     ParallaxConfig
	stripsB      [28]int16
	prevBandVal  [MaxParallaxBands]int16
}

// Reset reinitializes scrolling, parallax, and Plane A column streaming state for a new zone or map.
func (s *Scroller) Reset(scr *chibiten.Screen, maxCamX, scrollYA, scrollYB int16, parallax ParallaxConfig) {
	if parallax.Count > MaxParallaxBands {
		parallax.Count = MaxParallaxBands
	}
	for i := 0; i < len(s.streamedCol); i++ {
		s.streamedCol[i] = -1
	}
	s.CamX = 0
	s.MaxCamX = maxCamX
	s.ScrollYA = scrollYA
	s.ScrollYB = scrollYB
	s.prevCamX = 0
	s.prevScrollYA = 0
	s.prevScrollYB = 0
	s.prevPlaneBX = 0
	s.inited = false
	s.colClean = false
	s.streamColWC = -1
	s.streamRow = 0
	s.parallax = parallax
	s.stripsB = [28]int16{}
	s.prevBandVal = [MaxParallaxBands]int16{}
	if scr != nil {
		if parallax.Count == 0 {
			scr.ClearHScrollStrips(chibiten.PlaneB)
			scr.SetScrollMode(chibiten.HScrollFull, chibiten.VScrollFull)
		} else {
			scr.SetScrollMode(chibiten.HScrollCell, chibiten.VScrollFull)
		}
	}
}

// SetCamX sets CamX clamped into [0, MaxCamX].
func (s *Scroller) SetCamX(x int16) {
	if x < 0 {
		x = 0
	}
	if x > s.MaxCamX {
		x = s.MaxCamX
	}
	s.CamX = x
}

// StripsB returns the most recently computed 28-row Plane B cell HScroll table.
func (s *Scroller) StripsB() [28]int16 {
	return s.stripsB
}

func (s *Scroller) planeDimsA(scr *chibiten.Screen) (pw, ph uint16) {
	pw, ph = scr.PlaneDims(chibiten.PlaneA)
	if pw == 0 {
		pw = 64
	}
	if ph == 0 {
		ph = 32
	}
	return pw, ph
}

func (s *Scroller) streamRowsPerFrame(absDX int16) uint16 {
	if s.RowsPerFrame == 0 {
		if absDX >= 4 {
			return 32
		}
		return 16
	}
	if s.RowsPerFrame > 32 {
		return 32
	}
	return uint16(s.RowsPerFrame)
}

func (s *Scroller) streamColumnRows(scr *chibiten.Screen, m *Map, wc int, startRow, rows, pw, ph uint16) {
	wrapMask := int(pw - 1)
	colX := uint16(wc & wrapMask)
	if !m.IsChunked && m.HeightTiles == 32 {
		tiles := m.Tiles
		off := (wc << 6) + (int(startRow) << 1)
		if off >= 0 && off+int(rows)*2 <= len(tiles) {
			for r := uint16(0); r < rows; r++ {
				s.colBuf[r] = (uint16(tiles[off]) << 8) | uint16(tiles[off+1])
				off += 2
			}
			s.writeWrappedVLine(scr, colX, startRow, rows, ph)
			return
		}
	}
	for r := uint16(0); r < rows; r++ {
		s.colBuf[r] = m.TileAt(int16(wc), int16(startRow+r))
	}
	s.writeWrappedVLine(scr, colX, startRow, rows, ph)
}

func (s *Scroller) writeWrappedVLine(scr *chibiten.Screen, colX, startRow, rows, ph uint16) {
	if rows == 0 {
		return
	}
	dstY := startRow & (ph - 1)
	if dstY+rows <= ph {
		scr.MapVLine(chibiten.PlaneA, s.colBuf[:rows], colX, dstY, rows)
		return
	}
	first := ph - dstY
	scr.MapVLine(chibiten.PlaneA, s.colBuf[:first], colX, dstY, first)
	scr.MapVLine(chibiten.PlaneA, s.colBuf[first:rows], colX, 0, rows-first)
}

func (s *Scroller) visibleColumnBounds(m *Map, pw uint16) (left, right int) {
	wTiles := int(m.WorldWidthTiles())
	camCol := int(s.CamX) >> 3
	if pw == 32 {
		left = camCol
		if left < 0 {
			left = 0
		}
		right = left + 31
	} else {
		left = camCol - 2
		if left < 0 {
			left = 0
		}
		right = camCol + 42
	}
	if right >= wTiles {
		right = wTiles - 1
	}
	return left, right
}

// StreamInitial synchronously fills all visible Plane A columns when m exceeds the active Plane A VRAM wrap width.
func (s *Scroller) StreamInitial(scr *chibiten.Screen, m *Map) {
	if scr == nil || m == nil {
		return
	}
	pw, ph := s.planeDimsA(scr)
	if m.WorldWidthTiles() <= int16(pw) {
		return
	}
	wrapMask := int(pw - 1)
	baseRow := uint16(s.StartRow)
	totalRows := m.streamRows()
	if baseRow >= ph {
		return
	}
	if totalRows > ph {
		totalRows = ph
	}
	left, right := s.visibleColumnBounds(m, pw)
	for wc := left; wc <= right; wc++ {
		if s.streamedCol[wc&wrapMask] != int16(wc) {
			s.streamedCol[wc&wrapMask] = int16(wc)
			s.streamColumnRows(scr, m, wc, baseRow, totalRows, pw, ph)
		}
	}
	s.colClean = true
	s.streamColWC = -1
	s.streamRow = 0
}

// Sync incrementally streams offscreen Plane A columns as CamX advances and updates Plane A/B scroll registers
// and Plane B cell-row parallax strips. It returns true when a column slice was queued for VBlank DMA.
func (s *Scroller) Sync(scr *chibiten.Screen, m *Map, animTick uint16) bool {
	if scr == nil {
		return false
	}
	dx := s.CamX - s.prevCamX
	absDX := dx
	if absDX < 0 {
		absDX = -absDX
	}
	if !s.inited || (s.CamX>>3) != (s.prevCamX>>3) {
		s.colClean = false
	}

	streamed := false
	if m != nil {
		pw, ph := s.planeDimsA(scr)
		if m.WorldWidthTiles() > int16(pw) && uint16(s.StartRow) < ph {
			wrapMask := int(pw - 1)
			baseRow := uint16(s.StartRow)
			totalRows := m.streamRows()
			if totalRows > ph {
				totalRows = ph
			}
			rpf := s.streamRowsPerFrame(absDX)
			if s.streamRow > 0 {
				streamed = true
				rows := rpf
				if uint16(s.streamRow)+rows > totalRows {
					rows = totalRows - uint16(s.streamRow)
				}
				s.streamColumnRows(scr, m, int(s.streamColWC), baseRow+uint16(s.streamRow), rows, pw, ph)
				s.streamRow += uint8(rows)
				if uint16(s.streamRow) >= totalRows {
					s.streamedCol[int(s.streamColWC)&wrapMask] = s.streamColWC
					s.streamColWC = -1
					s.streamRow = 0
				}
			} else if !s.colClean {
				left, right := s.visibleColumnBounds(m, pw)
				const maxColsPerFrame = 4
				if rpf >= totalRows {
					colsStreamed := 0
					allClean := true
					if dx >= 0 {
						for wc := left; wc <= right; wc++ {
							if s.streamedCol[wc&wrapMask] != int16(wc) {
								if colsStreamed >= maxColsPerFrame {
									allClean = false
									break
								}
								s.streamColumnRows(scr, m, wc, baseRow, totalRows, pw, ph)
								s.streamedCol[wc&wrapMask] = int16(wc)
								colsStreamed++
								streamed = true
							}
						}
					} else {
						for wc := right; wc >= left; wc-- {
							if s.streamedCol[wc&wrapMask] != int16(wc) {
								if colsStreamed >= maxColsPerFrame {
									allClean = false
									break
								}
								s.streamColumnRows(scr, m, wc, baseRow, totalRows, pw, ph)
								s.streamedCol[wc&wrapMask] = int16(wc)
								colsStreamed++
								streamed = true
							}
						}
					}
					if allClean {
						s.colClean = true
					}
				} else {
					targetWC := -1
					if dx >= 0 {
						for wc := left; wc <= right; wc++ {
							if s.streamedCol[wc&wrapMask] != int16(wc) {
								targetWC = wc
								break
							}
						}
					} else {
						for wc := right; wc >= left; wc-- {
							if s.streamedCol[wc&wrapMask] != int16(wc) {
								targetWC = wc
								break
							}
						}
					}
					if targetWC >= 0 {
						s.streamColumnRows(scr, m, targetWC, baseRow, rpf, pw, ph)
						s.streamColWC = int16(targetWC)
						s.streamRow = uint8(rpf)
						streamed = true
					} else {
						s.colClean = true
					}
				}
			}
		}
	}

	wasInited := s.inited
	bandsChanged := !wasInited
	var bandDirty uint8
	var planeBX int16
	cnt := int(s.parallax.Count)
	if cnt > MaxParallaxBands {
		cnt = MaxParallaxBands
	}
	bandBit := uint8(1)
	for i := 0; i < cnt; i++ {
		b := &s.parallax.Bands[i]
		var v int16
		if b.UseCam {
			v -= s.CamX >> b.CamShift
		}
		if b.AutoRight || b.AutoLeft {
			d := animTick >> b.AutoShift
			if b.AutoMask != 0 {
				d &= b.AutoMask
			}
			if b.AutoRight {
				v += int16(d)
			} else {
				v -= int16(d)
			}
		}
		if !wasInited || v != s.prevBandVal[i] {
			bandsChanged = true
			bandDirty |= bandBit
			s.prevBandVal[i] = v
		}
		planeBX = v
		bandBit <<= 1
	}

	if !wasInited || s.CamX != s.prevCamX || s.ScrollYA != s.prevScrollYA || s.ScrollYB != s.prevScrollYB || bandsChanged {
		aDirty := !wasInited || s.CamX != s.prevCamX || s.ScrollYA != s.prevScrollYA
		bDirty := !wasInited || s.ScrollYB != s.prevScrollYB || (cnt == 0 && planeBX != s.prevPlaneBX)
		s.inited = true
		s.prevCamX = s.CamX
		s.prevScrollYA = s.ScrollYA
		s.prevScrollYB = s.ScrollYB
		s.prevPlaneBX = planeBX
		if aDirty {
			scr.SetScroll(chibiten.PlaneA, -s.CamX, s.ScrollYA)
		}
		if bDirty {
			scr.SetScroll(chibiten.PlaneB, planeBX, s.ScrollYB)
		}
		if cnt > 0 && bandsChanged {
			if !wasInited {
				for i := 0; i < 28; i++ {
					s.stripsB[i] = 0
				}
				scr.SetHScrollStripRange(chibiten.PlaneB, 0, 28, 0)
			}
			bandBit = uint8(1)
			for i := 0; i < cnt; i++ {
				if wasInited && (bandDirty&bandBit) == 0 {
					bandBit <<= 1
					continue
				}
				bandBit <<= 1
				b := &s.parallax.Bands[i]
				val := s.prevBandVal[i]
				sr := int(b.StartRow)
				er := int(b.EndRow)
				if sr < 0 {
					sr = 0
				}
				if er > 28 {
					er = 28
				}
				if sr < er {
					for r := sr; r < er; r++ {
						s.stripsB[r] = val
					}
					scr.SetHScrollStripRange(chibiten.PlaneB, uint8(sr), uint8(er), val)
				}
			}
		}
	}

	return streamed
}
