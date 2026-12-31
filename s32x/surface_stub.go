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

//go:build chibiten_console && !chibiten_cpu_sh2

package s32x

import "github.com/danicat/chibiten/internal/hal/m32x"

// FrameSurface is owned by the SH-2 processors on Sega 32X hardware.
// On 68000 console builds, Init returns m32x.ErrNotImplemented.
type FrameSurface struct {
	mode     SurfaceMode
	width    int
	height   int
	priority bool
	shift    bool
}

var defaultSurface FrameSurface

// NewFrameSurface returns m32x.ErrNotImplemented on non-SH-2 console builds.
func NewFrameSurface(cfg SurfaceConfig) (*FrameSurface, error) {
	if err := defaultSurface.Init(cfg); err != nil {
		return nil, err
	}
	return &defaultSurface, nil
}

// AttachSlaveSurface returns m32x.ErrNotImplemented on non-SH-2 console builds.
func AttachSlaveSurface(cfg SurfaceConfig) (*FrameSurface, error) {
	_ = cfg
	return nil, m32x.ErrNotImplemented
}

// Init returns m32x.ErrNotImplemented on non-SH-2 console builds.
func (s *FrameSurface) Init(cfg SurfaceConfig) error {
	_ = cfg
	return m32x.ErrNotImplemented
}

// Detach is a no-op on non-SH-2 console builds.
func (s *FrameSurface) Detach() {}

// SetPriority is a no-op on non-SH-2 console builds.
func (s *FrameSurface) SetPriority(prio bool) { s.priority = prio }

// SetShift is a no-op on non-SH-2 console builds.
func (s *FrameSurface) SetShift(shift bool) { s.shift = shift }

// SetPaletteColor is a no-op on non-SH-2 console builds.
func (s *FrameSurface) SetPaletteColor(index uint8, color uint16) {}

// SetPalette is a no-op on non-SH-2 console builds.
func (s *FrameSurface) SetPalette(startIndex uint8, colors []uint16) {}

// FlushPalette is a no-op on non-SH-2 console builds.
func (s *FrameSurface) FlushPalette() {}

// SetLineOffset is a no-op on non-SH-2 console builds.
func (s *FrameSurface) SetLineOffset(y int, wordOffset uint16) {}

// SetLineScroll is a no-op on non-SH-2 console builds.
func (s *FrameSurface) SetLineScroll(y int, xPixels int) {}

// ResetLineTable is a no-op on non-SH-2 console builds.
func (s *FrameSurface) ResetLineTable() {}

// Clear is a no-op on non-SH-2 console builds.
func (s *FrameSurface) Clear(fillWord uint16) {}

// SetPixel8 is a no-op on non-SH-2 console builds.
func (s *FrameSurface) SetPixel8(x, y int, index uint8) {}

// SetPixel15 is a no-op on non-SH-2 console builds.
func (s *FrameSurface) SetPixel15(x, y int, color uint16) {}

// WriteRLEScanline is a no-op on non-SH-2 console builds.
func (s *FrameSurface) WriteRLEScanline(y int, wordOffset uint16, runs []byte) {}

// LoadRLEFrame returns m32x.ErrNotImplemented on non-SH-2 console builds.
func (s *FrameSurface) LoadRLEFrame(rleBytes []byte, lineOffsets []uint16) error {
	return m32x.ErrNotImplemented
}

func (s *FrameSurface) writeFB8(off uint32, v uint8)                {}
func (s *FrameSurface) writeFB16(off uint32, v uint16)              {}
func (s *FrameSurface) writeOverwrite8(off uint32, v uint8)         {}
func (s *FrameSurface) writeOverwrite16(off uint32, v uint16)       {}
func (s *FrameSurface) writeDirectPixel(x, y int, color uint16)     {}

// Flip returns m32x.ErrNotImplemented on non-SH-2 console builds.
func (s *FrameSurface) Flip() error { return m32x.ErrNotImplemented }
