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

package ebiten

import "testing"

func TestDesktopHooksDirectColorRasterAndShadowHighlight(t *testing.T) {
	t.Cleanup(ResetDesktopHooks)

	vdp := NewVDPRenderer()
	baseBackdrop := PackBGR333(0, 0, 7)
	vdp.SetCRAMRaw(0, 0, baseBackdrop)

	// 1. Raster scanline hook updates CRAM[0] at line 0 and line 100, then restores CRAM after frame.
	line0Color := PackBGR333(7, 0, 0)
	line100Color := PackBGR333(0, 7, 0)
	SetRasterScanlineHook(func(visLine uint8, r *VDPRenderer) {
		switch visLine {
		case 0:
			r.SetCRAMIndexRaw(0, line0Color)
		case 100:
			r.SetCRAMIndexRaw(0, line100Color)
		}
	})

	// 2. DirectColor post-frame hook overwrites scanline 50 with cyan.
	SetDirectColorHook(func(r *VDPRenderer) {
		cr, cg, cb, ca := BGR333ToRGBA(PackBGR333(0, 7, 7))
		fillRGBASpan(r.FrameRGBA[:], 50*ScreenWidth*4, ScreenWidth, cr, cg, cb, ca)
	})

	vdp.RenderFrame()

	// Verify CRAM was restored after RenderFrame.
	if got := vdp.CRAM[0][0]; got != baseBackdrop {
		t.Fatalf("CRAM[0][0] not restored: got 0x%04X want 0x%04X", got, baseBackdrop)
	}

	assertPixel := func(x, y int, want uint16) {
		t.Helper()
		wr, wg, wb, wa := BGR333ToRGBA(want)
		p := (y*ScreenWidth + x) * 4
		if vdp.FrameRGBA[p] != wr || vdp.FrameRGBA[p+1] != wg || vdp.FrameRGBA[p+2] != wb || vdp.FrameRGBA[p+3] != wa {
			t.Fatalf("pixel (%d,%d) = (%d,%d,%d,%d), want (%d,%d,%d,%d)",
				x, y,
				vdp.FrameRGBA[p], vdp.FrameRGBA[p+1], vdp.FrameRGBA[p+2], vdp.FrameRGBA[p+3],
				wr, wg, wb, wa)
		}
	}

	assertPixel(10, 0, line0Color)
	assertPixel(10, 50, PackBGR333(0, 7, 7))
	assertPixel(10, 100, line100Color)

	// 3. Shadow/Highlight override darkens low-priority backdrop (~50% luminance) even when vdp.HighlightShadow is false.
	ClearDirectColorHook()
	ClearRasterScanlineHook()
	vdp.SetCRAMRaw(0, 0, PackBGR333(7, 7, 7))
	vdp.HighlightShadow = false
	SetShadowHighlightOverride(true)
	if enabled, active := ShadowHighlightOverride(); !enabled || !active {
		t.Fatalf("ShadowHighlightOverride() = (%v, %v), want (true, true)", enabled, active)
	}
	vdp.RenderFrame()
	if vdp.FrameRGBA[0] != 127 || vdp.FrameRGBA[1] != 127 || vdp.FrameRGBA[2] != 127 {
		t.Fatalf("shadow backdrop pixel = (%d,%d,%d), want (127,127,127)", vdp.FrameRGBA[0], vdp.FrameRGBA[1], vdp.FrameRGBA[2])
	}

	// Clearing override restores full normal brightness.
	ClearShadowHighlightOverride()
	if enabled, active := ShadowHighlightOverride(); enabled || active {
		t.Fatalf("after clear ShadowHighlightOverride() = (%v, %v), want (false, false)", enabled, active)
	}
	vdp.RenderFrame()
	if vdp.FrameRGBA[0] != 255 || vdp.FrameRGBA[1] != 255 || vdp.FrameRGBA[2] != 255 {
		t.Fatalf("normal backdrop pixel = (%d,%d,%d), want (255,255,255)", vdp.FrameRGBA[0], vdp.FrameRGBA[1], vdp.FrameRGBA[2])
	}
}
