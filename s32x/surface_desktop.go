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

//go:build !chibiten_console

package s32x

import (
	"github.com/danicat/chibiten/internal/hal/m32x"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

// FrameSurface manages a Sega 32X double-buffered framebuffer surface.
// On Desktop builds it drives the Ebitengine SuperVDP compositor with honest
// 128 KB DRAM capacity and VBlank-only flip enforcement by default.
type FrameSurface struct {
	mode     SurfaceMode
	width    int
	height   int
	priority bool
	shift    bool

	sv           ebitenhost.SuperVDP
	unrestricted bool
}

// NewFrameSurface allocates and initializes a portable 32X FrameSurface.
func NewFrameSurface(cfg SurfaceConfig) (*FrameSurface, error) {
	s := &FrameSurface{}
	if err := s.Init(cfg); err != nil {
		return nil, err
	}
	return s, nil
}

// Init configures the FrameSurface and registers it with the Desktop SuperVDP
// compositor. Rejects 320x224 Direct Color by default unless -unrestricted is set.
func (s *FrameSurface) Init(cfg SurfaceConfig) error {
	normalizeConfig(&cfg)
	unrestricted := ebitenhost.UnrestrictedDesktop()
	if err := m32x.ValidateFramebufferBudget(m32x.BitmapMode(cfg.Mode), cfg.Width, cfg.Height, unrestricted); err != nil {
		return err
	}
	s.sv.Reset()
	if err := s.sv.Configure(uint8(cfg.Mode), cfg.Width, cfg.Height, cfg.Priority, cfg.Shift); err != nil {
		return err
	}
	s.mode = cfg.Mode
	s.width = cfg.Width
	s.height = cfg.Height
	s.priority = cfg.Priority
	s.shift = cfg.Shift
	s.unrestricted = len(s.sv.UnrestrictedDirectFB[0]) > 0

	if s.mode == ModePacked8 || s.mode == ModeDirect15 {
		s.ResetLineTable()
	}
	ebitenhost.SetDesktopSuperVDP(&s.sv)
	return nil
}

// Detach unregisters this FrameSurface from the Desktop SuperVDP compositor.
func (s *FrameSurface) Detach() {
	ebitenhost.ClearDesktopSuperVDP()
}

// SetPriority sets the PRI mixing bit (false=Genesis front, true=32X front).
func (s *FrameSurface) SetPriority(prio bool) {
	s.priority = prio
	s.sv.Priority = prio
}

// SetShift sets the 1-pixel horizontal shift bit (SFT) for Packed 8-bit mode.
func (s *FrameSurface) SetShift(shift bool) {
	s.shift = shift
	s.sv.Shift = shift
}

// SetPaletteColor buffers a 15-bit color (plus bit-15 Through) into the shadow
// palette for flushing during VBlank.
func (s *FrameSurface) SetPaletteColor(index uint8, color uint16) {
	s.sv.SetCRAMEntry(index, color)
}

// SetPalette buffers a contiguous slice of 15-bit colors into the shadow palette.
func (s *FrameSurface) SetPalette(startIndex uint8, colors []uint16) {
	s.sv.SetCRAM(startIndex, colors)
}

// FlushPalette commits buffered palette writes into active CRAM if in VBlank
// (or immediately when -unrestricted is enabled).
func (s *FrameSurface) FlushPalette() {
	s.sv.FlushCRAM()
}

// SetLineOffset programs Line Table entry y (0..255) in the active draw buffer.
func (s *FrameSurface) SetLineOffset(y int, wordOffset uint16) {
	if y < 0 || y >= m32x.SH2LineTableEntries {
		return
	}
	s.sv.SetLineTableEntry(uint8(y), wordOffset)
}

// SetLineScroll shifts scanline y horizontally by xPixels using the Line Table
// (in Packed 8-bit, word granularity is 2 pixels; odd pixel scroll uses SetShift).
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
	s.sv.SetLineTableEntry(uint8(y), uint16(int(base)+delta))
}

// ResetLineTable restores linear scanline offsets for the active draw buffer.
func (s *FrameSurface) ResetLineTable() {
	if s.mode != ModePacked8 && s.mode != ModeDirect15 {
		return
	}
	s.sv.SetLinearLineTable(s.height, LineTableWords, s.lineStrideWords())
}

// Clear fills the pixel area of the active draw framebuffer with fillWord using
// Auto-Fill semantics and resets the linear Line Table for Packed8/Direct15 modes.
func (s *FrameSurface) Clear(fillWord uint16) {
	if s.mode == ModeDirect15 && s.unrestricted {
		s.sv.AutoFill(LineTableWords, 0, fillWord)
		return
	}
	var words uint32
	switch s.mode {
	case ModePacked8:
		words = uint32(s.lineStrideWords()) * uint32(s.height)
	case ModeDirect15:
		words = uint32(s.width) * uint32(s.height)
	default:
		words = (FramebufferSize - LineTableBytes) / 2
	}
	s.sv.AutoFill(LineTableWords, words, fillWord)
	if s.mode == ModePacked8 || s.mode == ModeDirect15 {
		s.ResetLineTable()
	}
}

// SetPixel8 writes a single 8-bit palette index at (x, y) in ModePacked8.
func (s *FrameSurface) SetPixel8(x, y int, index uint8) {
	if s.mode != ModePacked8 || x < 0 || y < 0 || x >= s.width || y >= s.height {
		return
	}
	s.sv.WriteFB8(s.pixelDataByteOffset(x, y), index)
}

// SetPixel15 writes a single 15-bit color word (plus bit-15 Through) at (x, y)
// in ModeDirect15.
func (s *FrameSurface) SetPixel15(x, y int, color uint16) {
	if s.mode != ModeDirect15 || x < 0 || y < 0 || x >= s.width || y >= s.height {
		return
	}
	if s.unrestricted {
		s.sv.WriteUnrestrictedDirectPixel(x, y, color)
		return
	}
	s.sv.WriteFB16(s.pixelDataByteOffset(x, y), color)
}

// WriteRLEScanline writes per-scanline RLE (count-1, colorIdx) byte pairs into
// the active draw framebuffer at wordOffset and binds Line Table entry y.
func (s *FrameSurface) WriteRLEScanline(y int, wordOffset uint16, runs []byte) {
	if y < 0 || y >= m32x.SH2LineTableEntries {
		return
	}
	s.sv.SetLineTableEntry(uint8(y), wordOffset)
	base := uint32(wordOffset) * 2
	for i := 0; i+1 < len(runs); i += 2 {
		w := (uint16(runs[i]) << 8) | uint16(runs[i+1])
		s.sv.WriteFB16(base+uint32(i), w)
	}
}

// LoadRLEFrame writes a baked scanline RLE payload starting immediately after
// the Line Table (word offset 0x0100) and populates Line Table entries from
// lineOffsets (each offset is relative to word offset 0x0100).
func (s *FrameSurface) LoadRLEFrame(rleBytes []byte, lineOffsets []uint16) error {
	if uint32(len(rleBytes)) > FramebufferSize-LineTableBytes {
		return ErrFramebufferOverflow
	}
	for y := 0; y < len(lineOffsets) && y < m32x.SH2LineTableEntries; y++ {
		s.sv.SetLineTableEntry(uint8(y), LineTableWords+lineOffsets[y])
	}
	for i := 0; i+1 < len(rleBytes); i += 2 {
		w := (uint16(rleBytes[i]) << 8) | uint16(rleBytes[i+1])
		s.sv.WriteFB16(LineTableBytes+uint32(i), w)
	}
	return nil
}

// BlitOpaque copies a rectangular pixel buffer onto the active draw framebuffer
// using 16-bit word writes to the normal framebuffer window (writing zero
// pixels verbatim). For ModePacked8, pixels holds srcW*srcH bytes; for
// ModeDirect15, pixels holds srcW*srcH*2 big-endian bytes.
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
			// Clip left.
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
					s.sv.WriteFB16(off, w)
					sx += 2
				} else {
					s.sv.WriteFB8(off, pixels[srcRow+sx])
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
				if s.unrestricted {
					s.sv.WriteUnrestrictedDirectPixel(dx, dy, w)
				} else {
					s.sv.WriteFB16(s.pixelDataByteOffset(dx, dy), w)
				}
			}
		}
	}
}

// BlitTransparent copies a rectangular pixel buffer onto the active draw
// framebuffer through the Overwrite Image window so transparent zero pixels
// (0x00 in ModePacked8, 0x0000 in ModeDirect15) leave existing pixels untouched.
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
					s.sv.WriteOverwrite16(off, w)
					sx += 2
				} else {
					s.sv.WriteOverwrite8(off, pixels[srcRow+sx])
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
				if s.unrestricted {
					s.sv.WriteUnrestrictedDirectPixel(dx, dy, w)
				} else {
					s.sv.WriteFB16(s.pixelDataByteOffset(dx, dy), w)
				}
			}
		}
	}
}

// Flip flushes staged palette writes and swaps the active draw and display
// framebuffers. Returns ErrFlipOutsideVBlank if called during active scanout
// while honest hardware limits are active (the flip is still queued to latch at
// the next VBlank).
func (s *FrameSurface) Flip() error {
	if !s.sv.Flip() {
		return ErrFlipOutsideVBlank
	}
	return nil
}

// SetVBlankForTest toggles the desktop SuperVDP VBlank state for unit testing
// VBlank-only flip and CRAM flush enforcement.
func (s *FrameSurface) SetVBlankForTest(inVBlank bool) {
	s.sv.SetInVBlank(inVBlank)
}
