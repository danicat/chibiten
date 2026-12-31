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

// Package render implements the portable 3-act Sega 32X VDP showcase renderer.
// The same Strict Hardware Go code runs on Desktop Ebitengine (SuperVDP) and
// bare-metal Master SH-2 hardware via s32x.FrameSurface.
package render

import "github.com/danicat/chibiten/s32x"

const (
	// Act0Frames, Act1Frames, Act2Frames balance wall-clock time across all 3 acts
	// (~3 seconds each on SH-2 hardware, ~10 seconds total at 60 FPS).
	Act0Frames = 36
	Act1Frames = 30
	Act2Frames = 60
	// ActFrames is the default per-act frame step used by tests.
	ActFrames = Act0Frames
	// TotalCycleFrames is one full 3-act showcase cycle.
	TotalCycleFrames = Act0Frames + Act1Frames + Act2Frames
)

// Small 64-entry sine LUT in [-16, 16] for zero-float Strict Hardware Go animation.
var sin16 = [64]int16{
	0, 2, 3, 5, 6, 8, 9, 10,
	11, 12, 13, 14, 15, 15, 16, 16,
	16, 16, 16, 15, 15, 14, 13, 12,
	11, 10, 9, 8, 6, 5, 3, 2,
	0, -2, -3, -5, -6, -8, -9, -10,
	-11, -12, -13, -14, -15, -15, -16, -16,
	-16, -16, -16, -15, -15, -14, -13, -12,
	-11, -10, -9, -8, 6, 5, 3, 2,
}

// Showcase holds zero-allocation state for the 3-act 32X VDP showcase.
type Showcase struct {
	activeAct  int
	inited     bool
	ribbonBuf  [160 * 56]byte
	opaqueTile [24 * 24]byte
	transTile  [24 * 24]byte
	rleLine    [16]byte
}

// Init prepares static packed-pixel patterns once so per-frame rendering uses
// fast 16-bit word blits with zero divisions.
func (sc *Showcase) Init() {
	if sc.inited {
		return
	}
	sc.inited = true

	// Fix last 4 LUT entries to stay negative.
	sin16[60] = -6
	sin16[61] = -5
	sin16[62] = -3
	sin16[63] = -2

	// Precompute the 160x56 diagonal rainbow index ramp (indices 1..96).
	for y := 0; y < 56; y++ {
		rowBase := y * 160
		for x := 0; x < 160; x++ {
			v := y + (x >> 2)
			for v >= 96 {
				v -= 96
			}
			sc.ribbonBuf[rowBase+x] = uint8(1 + v)
		}
	}

	// Build a 24x24 opaque emblem (index-0 outer border punches through when blitted
	// with BlitOpaque) and a 24x24 transparent ring/star emblem (BlitTransparent).
	for y := 0; y < 24; y++ {
		dy := y - 12
		if dy < 0 {
			dy = -dy
		}
		for x := 0; x < 24; x++ {
			dx := x - 12
			if dx < 0 {
				dx = -dx
			}
			dist := dx + dy
			idx := y*24 + x

			if x < 2 || x >= 22 || y < 2 || y >= 22 {
				sc.opaqueTile[idx] = 0
			} else if x < 4 || x >= 20 || y < 4 || y >= 20 {
				sc.opaqueTile[idx] = 100
			} else if dist < 9 {
				sc.opaqueTile[idx] = uint8(1 + ((dist * 6) & 63))
			} else {
				sc.opaqueTile[idx] = 101
			}

			if dist >= 5 && dist <= 10 {
				sc.transTile[idx] = uint8(33 + ((dist * 5) & 63))
			} else if dist < 3 {
				sc.transTile[idx] = 102
			} else {
				sc.transTile[idx] = 0
			}
		}
	}
	sc.activeAct = -1
}

// Step renders one frame of the 3-act 32X VDP showcase into surf and flips.
// Act 0: Packed 8-bit (320x224, PRI=1, CRAM cycling, Line Table wave, BlitOpaque/Transparent)
// Act 1: Direct Color 15-bit (320x200, PRI=1, 15-bit BGR555 spectrum + Through cutout window)
// Act 2: Scanline RLE (320x224, PRI=0, animated RLE prism with Through=1 priority override)
func (sc *Showcase) Step(surf *s32x.FrameSurface, tick uint32) error {
	sc.Init()
	cycle := int(tick)
	for cycle >= TotalCycleFrames {
		cycle -= TotalCycleFrames
	}
	act := 0
	localTick := cycle
	if localTick >= Act0Frames+Act1Frames {
		act = 2
		localTick -= Act0Frames + Act1Frames
	} else if localTick >= Act0Frames {
		act = 1
		localTick -= Act0Frames
	}

	switch act {
	case 0:
		if sc.activeAct != 0 {
			if err := surf.Init(s32x.SurfaceConfig{
				Mode:     s32x.ModePacked8,
				Width:    320,
				Height:   224,
				Priority: true,
			}); err != nil {
				return err
			}
			sc.activeAct = 0
		}
		sc.renderPacked8(surf, localTick)
	case 1:
		if sc.activeAct != 1 {
			if err := surf.Init(s32x.SurfaceConfig{
				Mode:     s32x.ModeDirect15,
				Width:    320,
				Height:   200,
				Priority: true,
			}); err != nil {
				return err
			}
			sc.activeAct = 1
		}
		sc.renderDirect15(surf, localTick)
	default:
		if sc.activeAct != 2 {
			if err := surf.Init(s32x.SurfaceConfig{
				Mode:     s32x.ModeRLE,
				Width:    320,
				Height:   224,
				Priority: false,
			}); err != nil {
				return err
			}
			sc.activeAct = 2
		}
		sc.renderRLE(surf, localTick)
	}

	return surf.Flip()
}

func (sc *Showcase) renderPacked8(surf *s32x.FrameSurface, t int) {
	// Entry 0 is Through=1 so Genesis Plane A/B shines through untouched pixels.
	surf.SetPaletteColor(0, s32x.PackColor(0, 0, 0, true))

	// Entries 1..96: smooth BGR555 rainbow copper cycle (flushed in VBlank).
	phase := t * 2
	for phase >= 96 {
		phase -= 96
	}
	for i := 1; i <= 96; i++ {
		h := i + phase
		if h >= 96 {
			h -= 96
		}
		var r, g, b uint8
		if h < 32 {
			r = uint8(31 - h)
			g = uint8(h)
			b = 4
		} else if h < 64 {
			k := h - 32
			r = 4
			g = uint8(31 - k)
			b = uint8(k)
		} else {
			k := h - 64
			r = uint8(k)
			g = 4
			b = uint8(31 - k)
		}
		surf.SetPaletteColor(uint8(i), s32x.PackColor(r, g, b, false))
	}
	surf.SetPaletteColor(100, s32x.PackColor(31, 31, 31, false))
	surf.SetPaletteColor(101, s32x.PackColor(6, 10, 22, false))
	surf.SetPaletteColor(102, s32x.PackColor(31, 28, 8, false))

	// Hardware Auto-Fill clears to transparent index 0.
	surf.Clear(0x0000)

	// Blit the precomputed 160x56 rainbow ribbon using 16-bit word writes.
	surf.BlitOpaque(80, 84, 160, 56, sc.ribbonBuf[:])

	// BlitOpaque punches its 0-index corners over the ribbon; BlitTransparent preserves the ribbon underneath.
	ox := 104 + int(sin16[(t*3)&63])*2
	oy := 100 + int(sin16[(t*4+16)&63])
	surf.BlitOpaque(ox, oy, 24, 24, sc.opaqueTile[:])

	tx := 192 - int(sin16[(t*3)&63])*2
	ty := 100 - int(sin16[(t*4+16)&63])
	surf.BlitTransparent(tx, ty, 24, 24, sc.transTile[:])

	// Per-scanline Line Table horizontal wave across the ribbon band.
	for y := 84; y < 140; y++ {
		shift := int(sin16[(y+t*3)&63])
		surf.SetLineScroll(y, shift&^1)
	}
}

func (sc *Showcase) renderDirect15(surf *s32x.FrameSurface, t int) {
	// Auto-Fill all 320x200 pixels with Through=1 so Genesis Plane A/B shows around the canvas.
	surf.Clear(s32x.ThroughBit)
	// Map scanlines 200..223 (outside the 128 KB Direct Color cap) to scanline 0 (Through=1).
	for y := 200; y < 224; y++ {
		surf.SetLineOffset(y, s32x.LineTableWords)
	}

	// Render 32 unique scanlines (y=64..95) and use the 32X hardware Line Table
	// to triple them vertically across screen rows 64..159 (3x vertical throughput!).
	// Each scanline spans 192 pixels (x=64..255) -> >1,000 simultaneous 15-bit BGR555 colors.
	cutX := 136 + int(sin16[(t*3)&63])*2
	cutY := 72 + (int(sin16[(t*4+16)&63]) >> 2)
	bWave := t

	for row := 0; row < 32; row++ {
		y := 64 + row
		g5 := uint8(row)
		isBorderY := (row == 0 || row == 31)
		for x := 64; x < 256; x += 2 {
			if x >= cutX && x < cutX+48 && y >= cutY && y < cutY+12 {
				continue
			}
			r5 := uint8((x - 64) >> 3)
			if r5 > 31 {
				r5 = 31
			}
			b5 := uint8((bWave + ((x + row*4) >> 3)) & 31)
			col := s32x.PackColor(r5, g5, b5, false)
			if isBorderY || x == 64 || x == 254 {
				col = s32x.PackColor(31, 31, 31, false)
			}
			surf.SetPixel15(x, y, col)
			surf.SetPixel15(x+1, y, col)
		}
	}

	// Program Line Table so rows 64..159 display the 32 Direct15 lines tripled vertically,
	// while rows 0..63 and 160..223 point to transparent Through=1 scanline 0.
	for sy := 0; sy < 64; sy++ {
		surf.SetLineOffset(sy, s32x.LineTableWords)
	}
	for row := 0; row < 32; row++ {
		off := s32x.LineTableWords + uint16(64+row)*320
		surf.SetLineOffset(64+row*3, off)
		surf.SetLineOffset(64+row*3+1, off)
		surf.SetLineOffset(64+row*3+2, off)
	}
	for sy := 160; sy < 224; sy++ {
		surf.SetLineOffset(sy, s32x.LineTableWords)
	}
}

func (sc *Showcase) renderRLE(surf *s32x.FrameSurface, t int) {
	// PRI=0: Genesis planes are in front by default.
	// Index 0 (Through=0): deep purple RLE fill appears BEHIND Genesis planes, OVER Genesis backdrop.
	// Index 1 (Through=0): indigo RLE stripe appears BEHIND Genesis planes.
	// Index 2 (Through=1): bright gold RLE prism punches IN FRONT of Genesis planes!
	// Index 3 (Through=1): hot magenta RLE core punches IN FRONT of Genesis planes!
	surf.SetPaletteColor(0, s32x.PackColor(6, 2, 14, false))
	surf.SetPaletteColor(1, s32x.PackColor(12, 4, 24, false))
	surf.SetPaletteColor(2, s32x.PackColor(31, 24, 4, true))
	surf.SetPaletteColor(3, s32x.PackColor(31, 6, 22, true))

	wordOff := s32x.LineTableWords
	pulse := 28 + int(sin16[(t*4)&63]) // 12..44
	cxBase := 160 + int(sin16[(t*3)&63])*4

	for y := 0; y < 224; y++ {
		dy := y - 112
		if dy < 0 {
			dy = -dy
		}
		bgIdx := uint8(0)
		if ((y + t*2) & 16) != 0 {
			bgIdx = 1
		}

		half := (76 - dy) + (pulse >> 1)
		n := 0
		if half <= 4 {
			sc.rleLine[0] = 255
			sc.rleLine[1] = bgIdx
			sc.rleLine[2] = 63
			sc.rleLine[3] = bgIdx
			n = 4
		} else {
			left := cxBase - half
			if left < 8 {
				left = 8
			}
			right := cxBase + half
			if right > 312 {
				right = 312
			}
			midHalf := half >> 1
			midLeft := cxBase - midHalf
			midRight := cxBase + midHalf
			if midLeft < left+4 {
				midLeft = left + 4
			}
			if midRight > right-4 {
				midRight = right - 4
			}
			if midRight <= midLeft {
				midLeft = (left + right) >> 1
				midRight = midLeft + 2
			}

			n = appendRLE(sc.rleLine[:], n, left, bgIdx)
			n = appendRLE(sc.rleLine[:], n, midLeft-left, 2)
			n = appendRLE(sc.rleLine[:], n, midRight-midLeft, 3)
			n = appendRLE(sc.rleLine[:], n, right-midRight, 2)
			n = appendRLE(sc.rleLine[:], n, 320-right, bgIdx)
		}

		surf.WriteRLEScanline(y, wordOff, sc.rleLine[:n])
		wordOff += uint16(n >> 1)
	}
}

func appendRLE(dst []byte, pos, count int, colorIdx uint8) int {
	for count > 0 {
		chunk := count
		if chunk > 256 {
			chunk = 256
		}
		dst[pos] = byte(chunk - 1)
		dst[pos+1] = colorIdx
		pos += 2
		count -= chunk
	}
	return pos
}
