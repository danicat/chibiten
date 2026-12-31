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

package s32x

import "github.com/danicat/chibiten/internal/hal/m32x"

// SurfaceMode selects the Sega 32X framebuffer pixel encoding.
type SurfaceMode uint8

const (
	// ModeBlank disables 32X bitmap scanout so only the Genesis VDP is visible.
	ModeBlank SurfaceMode = SurfaceMode(m32x.BitmapBlank)
	// ModePacked8 selects 8-bit indexed pixels (320x224) referencing 256 palette entries.
	ModePacked8 SurfaceMode = SurfaceMode(m32x.BitmapPacked8)
	// ModeDirect15 selects 15-bit direct-color pixels (capped at 320x200 or 256x224 unless -unrestricted).
	ModeDirect15 SurfaceMode = SurfaceMode(m32x.BitmapDirect15)
	// ModeRLE selects per-scanline run-length encoded (count-1, colorIdx) pairs.
	ModeRLE SurfaceMode = SurfaceMode(m32x.BitmapRLE)
)

// Hardware dimension and color flag constants for FrameSurface.
const (
	MaxWidth        = 320
	MaxHeight       = 224
	DirectMaxHeight = 200
	PaletteColors   = 256
	LineTableWords  = uint16(m32x.SH2LineTableWords)
	LineTableBytes  = uint32(m32x.SH2LineTableBytes)
	FramebufferSize = uint32(m32x.SH2FBSize)
	ThroughBit      = uint16(m32x.BGR555ThroughBit)
)

// Sentinel errors returned by FrameSurface configuration and presentation calls.
var (
	ErrInvalidMode         = m32x.ErrInvalidBitmapMode
	ErrInvalidDimensions   = m32x.ErrInvalidDimensions
	ErrDirectColorTooLarge = m32x.ErrDirectColorFBOverflow
	ErrFramebufferOverflow = m32x.ErrFramebufferOverflow
	ErrFlipOutsideVBlank   = m32x.ErrFlipOutsideVBlank
)

// SurfaceConfig describes the mode, dimensions, and mixing flags for a FrameSurface.
type SurfaceConfig struct {
	Mode     SurfaceMode
	Width    int
	Height   int
	Priority bool // PRI bit: false = Genesis in front, true = 32X in front
	Shift    bool // SFT bit: 1-pixel horizontal shift in ModePacked8
}

// PackColor packs 5-bit RGB channels (0..31) and the bit-15 Through flag into
// a 16-bit 32X color word.
func PackColor(r5, g5, b5 uint8, through bool) uint16 {
	return m32x.PackBGR555(r5, g5, b5, through)
}

// PackRGB quantizes 8-bit RGB channels (0..255) and a Through flag into a
// 16-bit 32X color word.
func PackRGB(r, g, b uint8, through bool) uint16 {
	return m32x.PackRGB888ToBGR555(r, g, b, through)
}

// UnpackColor extracts 5-bit RGB channels (0..31) and the bit-15 Through flag.
func UnpackColor(c uint16) (r5, g5, b5 uint8, through bool) {
	return m32x.UnpackBGR555(c)
}

func normalizeConfig(cfg *SurfaceConfig) {
	if cfg.Mode == ModeBlank {
		return
	}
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
}

// Mode returns the active SurfaceMode.
func (s *FrameSurface) Mode() SurfaceMode { return s.mode }

// Width returns the configured surface width in pixels.
func (s *FrameSurface) Width() int { return s.width }

// Height returns the configured surface height in pixels.
func (s *FrameSurface) Height() int { return s.height }

// Priority reports whether the 32X layer is in front of Genesis (PRI=1).
func (s *FrameSurface) Priority() bool { return s.priority }

// Shift reports whether 1-pixel horizontal shift (SFT) is enabled.
func (s *FrameSurface) Shift() bool { return s.shift }

// lineStrideWords returns the 16-bit word stride per scanline for linear modes.
func (s *FrameSurface) lineStrideWords() uint16 {
	if s.mode == ModeDirect15 {
		return uint16(s.width)
	}
	// Packed 8-bit stores 2 pixels per 16-bit word (round up for odd widths).
	return uint16((s.width + 1) >> 1)
}

// pixelDataByteOffset returns the byte offset inside the 128 KB framebuffer
// for pixel (x, y) in linear Packed 8-bit or Direct Color 15-bit modes.
func (s *FrameSurface) pixelDataByteOffset(x, y int) uint32 {
	strideBytes := uint32(s.lineStrideWords()) * 2
	if s.mode == ModeDirect15 {
		return LineTableBytes + uint32(y)*strideBytes + uint32(x)*2
	}
	return LineTableBytes + uint32(y)*strideBytes + uint32(x)
}

// BlitOpaque copies a rectangular pixel buffer onto the active draw framebuffer
// using 16-bit word writes to the normal framebuffer window (writing zero
// pixels verbatim). For ModePacked8, pixels holds srcW*srcH bytes; for
// ModeDirect15, pixels holds srcW*srcH*2 big-endian bytes.
func (s *FrameSurface) BlitOpaque(dstX, dstY, srcW, srcH int, pixels []byte) {
	s.blit(dstX, dstY, srcW, srcH, pixels, false)
}

// BlitTransparent copies a rectangular pixel buffer onto the active draw
// framebuffer through the Overwrite Image window so transparent zero pixels
// (0x00 in ModePacked8, 0x0000 in ModeDirect15) leave existing pixels untouched.
func (s *FrameSurface) BlitTransparent(dstX, dstY, srcW, srcH int, pixels []byte) {
	s.blit(dstX, dstY, srcW, srcH, pixels, true)
}

func (s *FrameSurface) blit(dstX, dstY, srcW, srcH int, pixels []byte, transparent bool) {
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
					if transparent {
						s.writeOverwrite16(off, w)
					} else {
						s.writeFB16(off, w)
					}
					sx += 2
				} else {
					b := pixels[srcRow+sx]
					if transparent {
						s.writeOverwrite8(off, b)
					} else {
						s.writeFB8(off, b)
					}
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
				if transparent && w == 0 {
					continue
				}
				s.writeDirectPixel(dx, dy, w)
			}
		}
	}
}
