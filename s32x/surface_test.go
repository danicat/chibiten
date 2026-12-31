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

import (
	"errors"
	"strings"
	"testing"

	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
	"github.com/danicat/chibiten/target"
)

func TestFrameSurfaceDirectColor320x224RejectedUnlessUnrestricted(t *testing.T) {
	target.SetUnrestricted(false)
	t.Cleanup(func() {
		target.SetUnrestricted(false)
		ebitenhost.ResetDesktopHooks()
	})

	_, err := NewFrameSurface(SurfaceConfig{
		Mode:   ModeDirect15,
		Width:  320,
		Height: 224,
	})
	if !errors.Is(err, ErrDirectColorTooLarge) {
		t.Fatalf("NewFrameSurface(Direct15, 320x224) err = %v, want ErrDirectColorTooLarge", err)
	}
	if !strings.Contains(err.Error(), "128 KB") || !strings.Contains(err.Error(), "-unrestricted") {
		t.Fatalf("expected clear error mentioning 128 KB and -unrestricted, got: %q", err.Error())
	}

	// 320x200 and 256x224 are accepted by default.
	s200, err := NewFrameSurface(SurfaceConfig{Mode: ModeDirect15, Width: 320, Height: 200, Priority: true})
	if err != nil {
		t.Fatalf("NewFrameSurface(Direct15, 320x200): %v", err)
	}
	s200.Detach()

	s256, err := NewFrameSurface(SurfaceConfig{Mode: ModeDirect15, Width: 256, Height: 224, Priority: true})
	if err != nil {
		t.Fatalf("NewFrameSurface(Direct15, 256x224): %v", err)
	}
	s256.Detach()

	// Enabling -unrestricted allows 320x224 Direct Color.
	target.SetUnrestricted(true)
	sFull, err := NewFrameSurface(SurfaceConfig{Mode: ModeDirect15, Width: 320, Height: 224, Priority: true})
	if err != nil {
		t.Fatalf("NewFrameSurface(Direct15, 320x224) unrestricted: %v", err)
	}
	sFull.SetPixel15(319, 223, PackColor(31, 0, 31, false))
	if err := sFull.Flip(); err != nil {
		t.Fatalf("Flip unrestricted: %v", err)
	}
	sFull.Detach()
}

func TestFrameSurfacePacked8BlitOpaqueTransparentAndVBlankFlip(t *testing.T) {
	target.SetUnrestricted(false)
	t.Cleanup(func() {
		target.SetUnrestricted(false)
		ebitenhost.ResetDesktopHooks()
	})

	surf, err := NewFrameSurface(SurfaceConfig{
		Mode:     ModePacked8,
		Width:    320,
		Height:   224,
		Priority: true,
	})
	if err != nil {
		t.Fatalf("NewFrameSurface(Packed8): %v", err)
	}
	defer surf.Detach()

	surf.SetPaletteColor(1, PackColor(31, 0, 0, false))  // red
	surf.SetPaletteColor(2, PackColor(0, 31, 0, false))  // green
	surf.SetPaletteColor(3, PackColor(0, 0, 31, false))  // blue
	surf.Clear(0x0101)                                   // fill with index 1 (red)

	// BlitOpaque writes 0x00 and 0x02 verbatim at (10, 10) 2x1.
	surf.BlitOpaque(10, 10, 2, 1, []byte{0, 2})
	// BlitTransparent skips 0x00 and writes 0x03 at (20, 10) 2x1.
	surf.BlitTransparent(20, 10, 2, 1, []byte{0, 3})

	// Flip outside VBlank returns ErrFlipOutsideVBlank and defers latch.
	surf.SetVBlankForTest(false)
	if err := surf.Flip(); !errors.Is(err, ErrFlipOutsideVBlank) {
		t.Fatalf("Flip outside VBlank = %v, want ErrFlipOutsideVBlank", err)
	}

	// RenderFrame runs active scanout and commits VBlank at frame end.
	vdp := ebitenhost.NewVDPRenderer()
	vdp.RenderFrame() // commits pending CRAM + pending Flip at end of frame!
	vdp.RenderFrame() // renders the newly flipped display buffer!

	pxAt := func(x, y int) (uint8, uint8, uint8) {
		off := (y*ebitenhost.ScreenWidth + x) * 4
		return vdp.FrameRGBA[off], vdp.FrameRGBA[off+1], vdp.FrameRGBA[off+2]
	}
	// (10,10) was overwritten with 0 (black), (11,10) with 2 (green).
	if r, g, b := pxAt(10, 10); r != 0 || g != 0 || b != 0 {
		t.Fatalf("BlitOpaque (10,10) = (%d,%d,%d), want (0,0,0)", r, g, b)
	}
	if r, g, b := pxAt(11, 10); r != 0 || g != 255 || b != 0 {
		t.Fatalf("BlitOpaque (11,10) = (%d,%d,%d), want (0,255,0)", r, g, b)
	}
	// (20,10) was skipped (remains red index 1), (21,10) overwritten with 3 (blue).
	if r, g, b := pxAt(20, 10); r != 255 || g != 0 || b != 0 {
		t.Fatalf("BlitTransparent (20,10) = (%d,%d,%d), want (255,0,0)", r, g, b)
	}
	if r, g, b := pxAt(21, 10); r != 0 || g != 0 || b != 255 {
		t.Fatalf("BlitTransparent (21,10) = (%d,%d,%d), want (0,0,255)", r, g, b)
	}
}
