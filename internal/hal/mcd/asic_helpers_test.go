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

package mcd

import (
	"errors"
	"testing"
)

func decodeASICTraceEntry(buf []byte, line uint16) ASICTraceEntry {
	off := uint32(line) * 8
	return ASICTraceEntry{
		StartX: int16(uint16(buf[off+0])<<8 | uint16(buf[off+1])),
		StartY: int16(uint16(buf[off+2])<<8 | uint16(buf[off+3])),
		DeltaX: int16(uint16(buf[off+4])<<8 | uint16(buf[off+5])),
		DeltaY: int16(uint16(buf[off+6])<<8 | uint16(buf[off+7])),
	}
}

func TestEncodeASICTraceAffineIdentity(t *testing.T) {
	const lines = 64
	const centerX, centerY int16 = 128, 96
	var buf [lines * 8]byte

	if err := EncodeASICTraceAffine(buf[:], 0, lines, centerX, centerY, 0x0100, 0x0100, 0); err != nil {
		t.Fatalf("EncodeASICTraceAffine identity failed: %v", err)
	}

	const half = lines / 2
	for y := uint16(0); y < lines; y++ {
		e := decodeASICTraceEntry(buf[:], y)
		wantStartX := (centerX - half) << 3
		wantStartY := (centerY - half + int16(y)) << 3
		if e.StartX != wantStartX || e.StartY != wantStartY || e.DeltaX != 0x0800 || e.DeltaY != 0 {
			t.Fatalf("line %d: got %+v, want Start=(%d,%d) Delta=(2048,0)", y, e, wantStartX, wantStartY)
		}
	}

	// Verify viewport center (x=half, y=half) maps exactly to (centerX, centerY).
	mid := decodeASICTraceEntry(buf[:], half)
	uCenter := int32(mid.StartX) + (int32(half)*int32(mid.DeltaX))>>8
	vCenter := int32(mid.StartY) + (int32(half)*int32(mid.DeltaY))>>8
	if uCenter != int32(centerX)<<3 || vCenter != int32(centerY)<<3 {
		t.Fatalf("center map = (%d,%d), want (%d,%d)", uCenter, vCenter, int32(centerX)<<3, int32(centerY)<<3)
	}
}

func TestEncodeASICTraceAffineRotations(t *testing.T) {
	const lines = 64
	const half = lines / 2
	const centerX, centerY int16 = 128, 128

	cases := []struct {
		name       string
		angle      uint8
		wantDeltaX int16
		wantDeltaY int16
		wantL0X    int16
		wantL0Y    int16
	}{
		{
			name:       "90deg",
			angle:      64,
			wantDeltaX: 0,
			wantDeltaY: 0x0800,
			wantL0X:    (centerX + half) << 3,
			wantL0Y:    (centerY - half) << 3,
		},
		{
			name:       "180deg",
			angle:      128,
			wantDeltaX: -0x0800,
			wantDeltaY: 0,
			wantL0X:    (centerX + half) << 3,
			wantL0Y:    (centerY + half) << 3,
		},
		{
			name:       "270deg",
			angle:      192,
			wantDeltaX: 0,
			wantDeltaY: -0x0800,
			wantL0X:    (centerX - half) << 3,
			wantL0Y:    (centerY + half) << 3,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf [lines * 8]byte
			if err := EncodeASICTraceAffine(buf[:], 0, lines, centerX, centerY, 0x0100, 0x0100, tc.angle); err != nil {
				t.Fatalf("EncodeASICTraceAffine(%s): %v", tc.name, err)
			}
			l0 := decodeASICTraceEntry(buf[:], 0)
			if l0.DeltaX != tc.wantDeltaX || l0.DeltaY != tc.wantDeltaY {
				t.Fatalf("line 0 delta = (%d,%d), want (%d,%d)", l0.DeltaX, l0.DeltaY, tc.wantDeltaX, tc.wantDeltaY)
			}
			if l0.StartX != tc.wantL0X || l0.StartY != tc.wantL0Y {
				t.Fatalf("line 0 start = (%d,%d), want (%d,%d)", l0.StartX, l0.StartY, tc.wantL0X, tc.wantL0Y)
			}

			// Pivot at (half, half) must map back to (centerX, centerY).
			mid := decodeASICTraceEntry(buf[:], half)
			uCenter := int32(mid.StartX) + (int32(half)*int32(mid.DeltaX))>>8
			vCenter := int32(mid.StartY) + (int32(half)*int32(mid.DeltaY))>>8
			if uCenter != int32(centerX)<<3 || vCenter != int32(centerY)<<3 {
				t.Fatalf("pivot map = (%d,%d), want (%d,%d)", uCenter, vCenter, int32(centerX)<<3, int32(centerY)<<3)
			}
		})
	}
}

func TestEncodeASICTraceAffineZoom(t *testing.T) {
	const lines = 32
	var buf [lines * 8]byte

	// Zoom in 2x (step = 0.5x -> scale = 0x0080): DeltaX = 1024 (0x0400), StartY advances by 4 per line.
	if err := EncodeASICTraceAffine(buf[:], 0, lines, 128, 128, 0x0080, 0x0080, 0); err != nil {
		t.Fatalf("zoom in failed: %v", err)
	}
	e0 := decodeASICTraceEntry(buf[:], 0)
	e1 := decodeASICTraceEntry(buf[:], 1)
	if e0.DeltaX != 0x0400 || e0.DeltaY != 0 {
		t.Fatalf("zoom in delta = (%d,%d), want (1024,0)", e0.DeltaX, e0.DeltaY)
	}
	if e1.StartY-e0.StartY != 4 {
		t.Fatalf("zoom in StartY step = %d, want 4", e1.StartY-e0.StartY)
	}

	// Zoom out 2x (step = 2.0x -> scale = 0x0200): DeltaX = 4096 (0x1000), StartY advances by 16 per line.
	if err := EncodeASICTraceAffine(buf[:], 0, lines, 128, 128, 0x0200, 0x0200, 0); err != nil {
		t.Fatalf("zoom out failed: %v", err)
	}
	e0 = decodeASICTraceEntry(buf[:], 0)
	e1 = decodeASICTraceEntry(buf[:], 1)
	if e0.DeltaX != 0x1000 || e0.DeltaY != 0 {
		t.Fatalf("zoom out delta = (%d,%d), want (4096,0)", e0.DeltaX, e0.DeltaY)
	}
	if e1.StartY-e0.StartY != 16 {
		t.Fatalf("zoom out StartY step = %d, want 16", e1.StartY-e0.StartY)
	}

	// Non-uniform scaling: scaleX=0x0200, scaleY=0x0080 at angle=0.
	if err := EncodeASICTraceAffine(buf[:], 0, lines, 128, 128, 0x0200, 0x0080, 0); err != nil {
		t.Fatalf("non-uniform zoom failed: %v", err)
	}
	e0 = decodeASICTraceEntry(buf[:], 0)
	e1 = decodeASICTraceEntry(buf[:], 1)
	if e0.DeltaX != 0x1000 || e1.StartY-e0.StartY != 4 {
		t.Fatalf("non-uniform zoom got DeltaX=%d, StartY step=%d, want 4096 and 4", e0.DeltaX, e1.StartY-e0.StartY)
	}

	// Extreme scale clamps DeltaX cleanly to int16 max without sign wrap.
	if err := EncodeASICTraceAffine(buf[:], 0, 4, 128, 128, 0xFFFF, 0x0100, 0); err != nil {
		t.Fatalf("extreme scale failed: %v", err)
	}
	e0 = decodeASICTraceEntry(buf[:], 0)
	if e0.DeltaX != 32767 {
		t.Fatalf("extreme scale DeltaX = %d, want 32767", e0.DeltaX)
	}
}

func TestEncodeASICTracePerspectiveMonotonicity(t *testing.T) {
	const width, lines = 192, 96
	var bufA [lines * 8]byte
	var bufB [lines * 8]byte

	const camX, camY int16 = 128, 32
	const camZ uint16 = 256

	if err := EncodeASICTracePerspective(bufA[:], 0, width, lines, camX, camY, camZ, 0); err != nil {
		t.Fatalf("EncodeASICTracePerspective failed: %v", err)
	}
	if err := EncodeASICTracePerspective(bufB[:], 0, width, lines, camX, camY, camZ, 20); err != nil {
		t.Fatalf("EncodeASICTracePerspective scrolled failed: %v", err)
	}

	prev := decodeASICTraceEntry(bufA[:], 0)
	if prev.DeltaX <= 0 || prev.DeltaY != 0 {
		t.Fatalf("line 0 unexpected delta: (%d,%d)", prev.DeltaX, prev.DeltaY)
	}
	for y := uint16(1); y < lines; y++ {
		cur := decodeASICTraceEntry(bufA[:], y)
		if cur.DeltaY != 0 {
			t.Fatalf("line %d DeltaY = %d, want 0", y, cur.DeltaY)
		}
		if cur.DeltaX <= 0 || cur.DeltaX > prev.DeltaX {
			t.Fatalf("line %d DeltaX not monotonically decreasing: prev=%d cur=%d", y, prev.DeltaX, cur.DeltaX)
		}
		if cur.StartX < prev.StartX {
			t.Fatalf("line %d StartX not monotonically non-decreasing: prev=%d cur=%d", y, prev.StartX, cur.StartX)
		}
		if cur.StartY > prev.StartY {
			t.Fatalf("line %d StartY not monotonically non-increasing: prev=%d cur=%d", y, prev.StartY, cur.StartY)
		}

		// ScrollY must offset StartY by scrollY<<3 without changing DeltaX or StartX.
		curScrolled := decodeASICTraceEntry(bufB[:], y)
		if curScrolled.StartX != cur.StartX || curScrolled.DeltaX != cur.DeltaX || curScrolled.StartY-cur.StartY != 20<<3 {
			t.Fatalf("line %d scroll mismatch: base=%+v scrolled=%+v", y, cur, curScrolled)
		}
		prev = cur
	}

	first := decodeASICTraceEntry(bufA[:], 0)
	last := decodeASICTraceEntry(bufA[:], lines-1)
	if !(first.DeltaX > last.DeltaX) {
		t.Fatalf("expected strictly smaller DeltaX at foreground: first=%d last=%d", first.DeltaX, last.DeltaX)
	}
	if !(first.StartY > last.StartY) {
		t.Fatalf("expected strictly smaller StartY at foreground: first=%d last=%d", first.StartY, last.StartY)
	}
}

func TestBuildASICColumnNametable(t *testing.T) {
	const cols, rows uint16 = 4, 3
	const baseTile uint16 = 16
	const palette uint8 = 2

	var nt [cols * rows]uint16
	if err := BuildASICColumnNametable(nt[:], cols, rows, baseTile, palette, true); err != nil {
		t.Fatalf("BuildASICColumnNametable failed: %v", err)
	}

	wantAttr := uint16(0x8000) | (uint16(palette) << 13)
	for row := uint16(0); row < rows; row++ {
		for col := uint16(0); col < cols; col++ {
			got := nt[row*cols+col]
			wantTile := baseTile + col*rows + row
			want := wantAttr | wantTile
			if got != want {
				t.Fatalf("nt[row=%d,col=%d] = 0x%04X, want 0x%04X", row, col, got, want)
			}
		}
	}

	// Priority false, palette 0.
	if err := BuildASICColumnNametable(nt[:], cols, rows, 0, 0, false); err != nil {
		t.Fatalf("BuildASICColumnNametable pal0 failed: %v", err)
	}
	if nt[0] != 0 || nt[1] != 3 || nt[4] != 1 {
		t.Fatalf("unexpected pal0 column-major layout: %v", nt)
	}
}

func TestASICHelpersBoundsAndErrors(t *testing.T) {
	var small [15]byte

	// Offset + lines*8 exceeds len(dst).
	if err := EncodeASICTraceAffine(small[:], 0, 2, 0, 0, 0x0100, 0x0100, 0); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("affine small dst got %v, want ErrInvalidArg", err)
	}
	if err := EncodeASICTracePerspective(small[:], 0, 16, 2, 0, 0, 128, 0); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("perspective small dst got %v, want ErrInvalidArg", err)
	}
	// Overflow-safe offset check (offset near uint32 max).
	if err := EncodeASICTraceAffine(small[:], 0xFFFFFFFF, 1, 0, 0, 0x0100, 0x0100, 0); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("affine huge offset got %v, want ErrInvalidArg", err)
	}
	if err := EncodeASICTracePerspective(small[:], 0xFFFFFFFF, 16, 1, 0, 0, 128, 0); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("perspective huge offset got %v, want ErrInvalidArg", err)
	}
	// Offset past len(dst) even with lines == 0.
	if err := EncodeASICTraceAffine(small[:], 16, 0, 0, 0, 0x0100, 0x0100, 0); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("affine offset>len got %v, want ErrInvalidArg", err)
	}
	// Zero lines with valid offset succeeds.
	if err := EncodeASICTraceAffine(small[:], 15, 0, 0, 0, 0x0100, 0x0100, 0); err != nil {
		t.Fatalf("affine zero lines got %v, want nil", err)
	}
	if err := EncodeASICTracePerspective(small[:], 15, 16, 0, 0, 0, 0, 0); err != nil {
		t.Fatalf("perspective zero lines got %v, want nil", err)
	}
	// camZ == 0 with lines > 0 fails fast.
	var okBuf [16]byte
	if err := EncodeASICTracePerspective(okBuf[:], 0, 16, 2, 0, 0, 0, 0); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("perspective camZ==0 got %v, want ErrInvalidArg", err)
	}

	// Non-zero offset writes at the exact byte offset without touching prefix bytes.
	var offBuf [24]byte
	offBuf[0] = 0xAA
	offBuf[7] = 0x55
	if err := EncodeASICTraceAffine(offBuf[:], 8, 2, 16, 16, 0x0100, 0x0100, 0); err != nil {
		t.Fatalf("affine offset=8 failed: %v", err)
	}
	if offBuf[0] != 0xAA || offBuf[7] != 0x55 {
		t.Fatalf("affine offset=8 clobbered prefix bytes")
	}

	// Nametable bounds and argument checks.
	var nt [11]uint16
	if err := BuildASICColumnNametable(nt[:], 4, 3, 0, 0, false); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("nametable small dst got %v, want ErrInvalidArg", err)
	}
	var ntBig [16]uint16
	if err := BuildASICColumnNametable(ntBig[:], 4, 3, 0, 4, false); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("nametable palette=4 got %v, want ErrInvalidArg", err)
	}
	if err := BuildASICColumnNametable(ntBig[:], 4, 3, 2040, 0, false); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("nametable tile overflow got %v, want ErrInvalidArg", err)
	}
	if err := BuildASICColumnNametable(ntBig[:], 0, 3, 0, 0, false); err != nil {
		t.Fatalf("nametable zero cols got %v, want nil", err)
	}
}

func TestASICHelpersZeroAllocs(t *testing.T) {
	var traceBuf [64 * 8]byte
	var ntBuf [32 * 28]uint16

	if allocs := testing.AllocsPerRun(20, func() {
		_ = EncodeASICTraceAffine(traceBuf[:], 0, 64, 128, 128, 0x0100, 0x0100, 32)
	}); allocs != 0 {
		t.Fatalf("EncodeASICTraceAffine allocated %v times, want 0", allocs)
	}
	if allocs := testing.AllocsPerRun(20, func() {
		_ = EncodeASICTracePerspective(traceBuf[:], 0, 128, 64, 128, 0, 256, 10)
	}); allocs != 0 {
		t.Fatalf("EncodeASICTracePerspective allocated %v times, want 0", allocs)
	}
	if allocs := testing.AllocsPerRun(20, func() {
		_ = EncodeASICTraceAffineRect(traceBuf[:], 0, 80, 64, 128, 128, 0x0100, 0x0100, 32)
	}); allocs != 0 {
		t.Fatalf("EncodeASICTraceAffineRect allocated %v times, want 0", allocs)
	}
	if allocs := testing.AllocsPerRun(20, func() {
		_ = BuildASICColumnNametable(ntBuf[:], 32, 28, 1, 1, false)
	}); allocs != 0 {
		t.Fatalf("BuildASICColumnNametable allocated %v times, want 0", allocs)
	}
}

func TestEncodeASICTraceAffineRectCentering(t *testing.T) {
	const width, height = 80, 64
	const centerX, centerY int16 = 128, 128
	var buf [height * 8]byte

	for _, angle := range []uint8{0, 64, 128, 192} {
		if err := EncodeASICTraceAffineRect(buf[:], 0, width, height, centerX, centerY, 0x0100, 0x0100, angle); err != nil {
			t.Fatalf("EncodeASICTraceAffineRect(angle=%d): %v", angle, err)
		}
		mid := decodeASICTraceEntry(buf[:], height/2)
		uCenter := int32(mid.StartX) + (int32(width/2)*int32(mid.DeltaX))>>8
		vCenter := int32(mid.StartY) + (int32(width/2)*int32(mid.DeltaY))>>8
		if uCenter != int32(centerX)<<3 || vCenter != int32(centerY)<<3 {
			t.Fatalf("angle=%d: center (40,32) mapped to (%d,%d), want (%d,%d)", angle, uCenter, vCenter, int32(centerX)<<3, int32(centerY)<<3)
		}
	}
}

func TestEncodeASICTracePerspectiveRectangularWidth(t *testing.T) {
	// Regression P1-S8: perspective vanishing point must center at width/2, not height.
	const width, height = 256, 96
	const camX, camY int16 = 128, 32
	const camZ uint16 = 256
	var buf [height * 8]byte

	if err := EncodeASICTracePerspective(buf[:], 0, width, height, camX, camY, camZ, 0); err != nil {
		t.Fatalf("EncodeASICTracePerspective: %v", err)
	}
	const halfW = width / 2 // 128 != height (96)
	for y := uint16(0); y < height; y++ {
		e := decodeASICTraceEntry(buf[:], y)
		uCenter := int32(e.StartX) + (int32(halfW)*int32(e.DeltaX))>>8
		if uCenter != int32(camX)<<3 {
			t.Fatalf("line %d: center x=%d mapped to u=%d, want %d (camX<<3)", y, halfW, uCenter, int32(camX)<<3)
		}
	}
}
