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

//go:build chibiten_console && chibiten_cpu_sh2

package s32x

import "github.com/danicat/chibiten/internal/hal/m32x"

// FrameSurface manages the Sega 32X VDP framebuffer directly from an SH-2 CPU.
type FrameSurface struct {
	mode       SurfaceMode
	width      int
	height     int
	priority   bool
	shift      bool
	cramDirty  bool
	cramShadow [PaletteColors]uint16
}

var defaultSurface FrameSurface

// NewFrameSurface initializes the singleton SH-2 FrameSurface without heap allocation.
func NewFrameSurface(cfg SurfaceConfig) (*FrameSurface, error) {
	if err := defaultSurface.Init(cfg); err != nil {
		return nil, err
	}
	return &defaultSurface, nil
}

// Init validates the 128 KB framebuffer budget, programs 32X VDP mode registers,
// and initializes the linear Line Table for Packed 8-bit / Direct Color modes.
func (s *FrameSurface) Init(cfg SurfaceConfig) error {
	if cfg.Mode > ModeRLE {
		return ErrInvalidMode
	}
	if cfg.Mode != ModeBlank {
		if cfg.Width == 0 {
			cfg.Width = MaxWidth
		}
		if cfg.Height == 0 {
			if cfg.Mode == ModeDirect15 {
				cfg.Height = DirectMaxHeight
			} else {
				cfg.Height = MaxHeight
			}
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxWidth || cfg.Height > MaxHeight {
			return ErrInvalidDimensions
		}
		if cfg.Mode == ModePacked8 {
			if LineTableBytes+uint32(cfg.Width)*uint32(cfg.Height) > FramebufferSize {
				return ErrFramebufferOverflow
			}
		} else if cfg.Mode == ModeDirect15 {
			if LineTableBytes+uint32(cfg.Width)*uint32(cfg.Height)*2 > FramebufferSize {
				return ErrDirectColorTooLarge
			}
		}
	}
	s.mode = cfg.Mode
	s.width = cfg.Width
	s.height = cfg.Height
	s.priority = cfg.Priority
	s.shift = cfg.Shift
	s.cramDirty = false

	m32x.SetVDPMode(m32x.BitmapMode(cfg.Mode), cfg.Priority)
	m32x.SetScreenShift(cfg.Shift)
	if s.mode == ModePacked8 || s.mode == ModeDirect15 {
		s.ResetLineTable()
	}
	return nil
}

// Detach is a no-op on SH-2 hardware.
func (s *FrameSurface) Detach() {}

// SetPriority updates the PRI mixing bit in SH2VDPMode (0x20004100).
func (s *FrameSurface) SetPriority(prio bool) {
	s.priority = prio
	m32x.SetVDPMode(m32x.BitmapMode(s.mode), prio)
}

// SetShift updates the 1-pixel horizontal shift bit in SH2VDPScreen (0x20004102).
func (s *FrameSurface) SetShift(shift bool) {
	s.shift = shift
	m32x.SetScreenShift(shift)
}

// SetPaletteColor buffers a 15-bit color into the SDRAM shadow palette.
// Call FlushPalette or Flip to commit safely during VBlank.
func (s *FrameSurface) SetPaletteColor(index uint8, color uint16) {
	s.cramShadow[index] = color
	s.cramDirty = true
}

// SetPalette buffers a slice of 15-bit colors into the SDRAM shadow palette.
func (s *FrameSurface) SetPalette(startIndex uint8, colors []uint16) {
	idx := int(startIndex)
	for i := 0; i < len(colors) && idx < PaletteColors; i++ {
		s.cramShadow[idx] = colors[i]
		idx++
	}
	s.cramDirty = true
}

// FlushPalette waits for VBlank and writes the shadow palette to 32X CRAM
// (0x20004200) so active display never shows CRAM contention snow.
func (s *FrameSurface) FlushPalette() {
	if !s.cramDirty {
		return
	}
	m32x.WaitVBlank()
	for i := 0; i < PaletteColors; i++ {
		m32x.SetCRAMEntry(uint8(i), s.cramShadow[i])
	}
	s.cramDirty = false
}

// SetLineOffset programs Line Table entry y (0..255) in the active draw buffer.
func (s *FrameSurface) SetLineOffset(y int, wordOffset uint16) {
	if y < 0 || y >= m32x.SH2LineTableEntries {
		return
	}
	m32x.SetLineTableEntry(uint8(y), wordOffset)
}

// SetLineScroll shifts scanline y horizontally by xPixels via the Line Table.
func (s *FrameSurface) SetLineScroll(y int, xPixels int) {
	if y < 0 || y >= s.height {
		return
	}
	stride := s.lineStrideWords()
	base := LineTableWords + uint16(y)*stride
	var delta int
	if s.mode == ModeDirect15 {
		delta = xPixels
	} else {
		delta = xPixels / 2
	}
	m32x.SetLineTableEntry(uint8(y), uint16(int(base)+delta))
}

// ResetLineTable populates linear scanline offsets in the active draw buffer.
func (s *FrameSurface) ResetLineTable() {
	if s.mode != ModePacked8 && s.mode != ModeDirect15 {
		return
	}
	m32x.SetLinearLineTable(s.height, LineTableWords, s.lineStrideWords())
}

// Clear clears the pixel region of the active draw framebuffer using 32X
// hardware Auto-Fill (0x20004104-0x20004108).
func (s *FrameSurface) Clear(fillWord uint16) {
	var words uint32
	switch s.mode {
	case ModePacked8:
		words = uint32(s.lineStrideWords()) * uint32(s.height)
	case ModeDirect15:
		words = uint32(s.width) * uint32(s.height)
	default:
		words = (FramebufferSize - LineTableBytes) / 2
	}
	m32x.AutoFill(LineTableWords, words, fillWord)
	if s.mode == ModePacked8 || s.mode == ModeDirect15 {
		s.ResetLineTable()
	}
}

// SetPixel8 writes one 8-bit palette index at (x, y) in ModePacked8.
func (s *FrameSurface) SetPixel8(x, y int, index uint8) {
	if s.mode != ModePacked8 || x < 0 || y < 0 || x >= s.width || y >= s.height {
		return
	}
	m32x.WriteFB8(s.pixelDataByteOffset(x, y), index)
}

// SetPixel15 writes one 15-bit color word at (x, y) in ModeDirect15.
func (s *FrameSurface) SetPixel15(x, y int, color uint16) {
	if s.mode != ModeDirect15 || x < 0 || y < 0 || x >= s.width || y >= s.height {
		return
	}
	m32x.WriteFB16(s.pixelDataByteOffset(x, y), color)
}

// WriteRLEScanline writes per-scanline RLE (count-1, colorIdx) pairs to the
// draw framebuffer at wordOffset and updates Line Table entry y.
func (s *FrameSurface) WriteRLEScanline(y int, wordOffset uint16, runs []byte) {
	if y < 0 || y >= m32x.SH2LineTableEntries {
		return
	}
	m32x.SetLineTableEntry(uint8(y), wordOffset)
	base := uint32(wordOffset) * 2
	for i := 0; i+1 < len(runs); i += 2 {
		w := (uint16(runs[i]) << 8) | uint16(runs[i+1])
		m32x.WriteFB16(base+uint32(i), w)
	}
}

// LoadRLEFrame writes a baked scanline RLE payload after the Line Table and
// programs all Line Table entries.
func (s *FrameSurface) LoadRLEFrame(rleBytes []byte, lineOffsets []uint16) error {
	if uint32(len(rleBytes)) > FramebufferSize-LineTableBytes {
		return ErrFramebufferOverflow
	}
	for y := 0; y < len(lineOffsets) && y < m32x.SH2LineTableEntries; y++ {
		m32x.SetLineTableEntry(uint8(y), LineTableWords+lineOffsets[y])
	}
	for i := 0; i+1 < len(rleBytes); i += 2 {
		w := (uint16(rleBytes[i]) << 8) | uint16(rleBytes[i+1])
		m32x.WriteFB16(LineTableBytes+uint32(i), w)
	}
	return nil
}

// BlitOpaque copies pixels to the active draw framebuffer (0x24000000) using
// 16-bit word writes wherever aligned.
func (s *FrameSurface) BlitOpaque(dstX, dstY, srcW, srcH int, pixels []byte) {
	if srcW <= 0 || srcH <= 0 {
		return
	}
	switch s.mode {
	case ModePacked8:
		if len(pixels) < srcW*srcH {
			return
		}
		for sy := 0; sy < srcH; sy++ {
			dy := dstY + sy
			if dy < 0 || dy >= s.height {
				continue
			}
			srcRow := sy * srcW
			sx := 0
			if dstX < 0 {
				sx = -dstX
			}
			endX := srcW
			if dstX+endX > s.width {
				endX = s.width - dstX
			}
			for sx < endX {
				dx := dstX + sx
				off := s.pixelDataByteOffset(dx, dy)
				if (off&1) == 0 && sx+1 < endX {
					w := (uint16(pixels[srcRow+sx]) << 8) | uint16(pixels[srcRow+sx+1])
					m32x.WriteFB16(off, w)
					sx += 2
				} else {
					m32x.WriteFB8(off, pixels[srcRow+sx])
					sx++
				}
			}
		}
	case ModeDirect15:
		if len(pixels) < srcW*srcH*2 {
			return
		}
		for sy := 0; sy < srcH; sy++ {
			dy := dstY + sy
			if dy < 0 || dy >= s.height {
				continue
			}
			for sx := 0; sx < srcW; sx++ {
				dx := dstX + sx
				if dx < 0 || dx >= s.width {
					continue
				}
				si := (sy*srcW + sx) * 2
				w := (uint16(pixels[si]) << 8) | uint16(pixels[si+1])
				m32x.WriteFB16(s.pixelDataByteOffset(dx, dy), w)
			}
		}
	}
}

// BlitTransparent copies pixels through the Overwrite Image window (0x24020000)
// so zero pixels leave existing framebuffer contents intact.
func (s *FrameSurface) BlitTransparent(dstX, dstY, srcW, srcH int, pixels []byte) {
	if srcW <= 0 || srcH <= 0 {
		return
	}
	switch s.mode {
	case ModePacked8:
		if len(pixels) < srcW*srcH {
			return
		}
		for sy := 0; sy < srcH; sy++ {
			dy := dstY + sy
			if dy < 0 || dy >= s.height {
				continue
			}
			srcRow := sy * srcW
			sx := 0
			if dstX < 0 {
				sx = -dstX
			}
			endX := srcW
			if dstX+endX > s.width {
				endX = s.width - dstX
			}
			for sx < endX {
				dx := dstX + sx
				off := s.pixelDataByteOffset(dx, dy)
				if (off&1) == 0 && sx+1 < endX {
					w := (uint16(pixels[srcRow+sx]) << 8) | uint16(pixels[srcRow+sx+1])
					m32x.WriteOverwrite16(off, w)
					sx += 2
				} else {
					m32x.WriteOverwrite8(off, pixels[srcRow+sx])
					sx++
				}
			}
		}
	case ModeDirect15:
		if len(pixels) < srcW*srcH*2 {
			return
		}
		for sy := 0; sy < srcH; sy++ {
			dy := dstY + sy
			if dy < 0 || dy >= s.height {
				continue
			}
			for sx := 0; sx < srcW; sx++ {
				dx := dstX + sx
				if dx < 0 || dx >= s.width {
					continue
				}
				si := (sy*srcW + sx) * 2
				w := (uint16(pixels[si]) << 8) | uint16(pixels[si+1])
				if w == 0 {
					continue
				}
				m32x.WriteFB16(s.pixelDataByteOffset(dx, dy), w)
			}
		}
	}
}

// Flip flushes any buffered CRAM updates inside VBlank, toggles FS, and waits
// for the 32X VDP to latch the swapped framebuffer.
func (s *FrameSurface) Flip() error {
	if s.cramDirty {
		s.FlushPalette()
	}
	return m32x.FlipFramebuffer()
}
