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

// asicSinLUT is a 256-entry read-only sine lookup table in 5.11 fixed-point
// (1.0 = 2048, -1.0 = -2048) for angles 0..255 (0..360 degrees).
// Because it is never mutated, the Chibiten compiler places it in ROM (.rodata).
var asicSinLUT = [256]int16{
	0, 50, 100, 151, 201, 251, 301, 350,
	400, 449, 498, 546, 595, 642, 690, 737,
	784, 830, 876, 921, 965, 1009, 1053, 1096,
	1138, 1179, 1220, 1260, 1299, 1338, 1375, 1412,
	1448, 1483, 1517, 1551, 1583, 1615, 1645, 1674,
	1703, 1730, 1757, 1782, 1806, 1829, 1851, 1872,
	1892, 1911, 1928, 1945, 1960, 1974, 1987, 1998,
	2009, 2018, 2026, 2033, 2038, 2042, 2046, 2047,
	2048, 2047, 2046, 2042, 2038, 2033, 2026, 2018,
	2009, 1998, 1987, 1974, 1960, 1945, 1928, 1911,
	1892, 1872, 1851, 1829, 1806, 1782, 1757, 1730,
	1703, 1674, 1645, 1615, 1583, 1551, 1517, 1483,
	1448, 1412, 1375, 1338, 1299, 1260, 1220, 1179,
	1138, 1096, 1053, 1009, 965, 921, 876, 830,
	784, 737, 690, 642, 595, 546, 498, 449,
	400, 350, 301, 251, 201, 151, 100, 50,
	0, -50, -100, -151, -201, -251, -301, -350,
	-400, -449, -498, -546, -595, -642, -690, -737,
	-784, -830, -876, -921, -965, -1009, -1053, -1096,
	-1138, -1179, -1220, -1260, -1299, -1338, -1375, -1412,
	-1448, -1483, -1517, -1551, -1583, -1615, -1645, -1674,
	-1703, -1730, -1757, -1782, -1806, -1829, -1851, -1872,
	-1892, -1911, -1928, -1945, -1960, -1974, -1987, -1998,
	-2009, -2018, -2026, -2033, -2038, -2042, -2046, -2047,
	-2048, -2047, -2046, -2042, -2038, -2033, -2026, -2018,
	-2009, -1998, -1987, -1974, -1960, -1945, -1928, -1911,
	-1892, -1872, -1851, -1829, -1806, -1782, -1757, -1730,
	-1703, -1674, -1645, -1615, -1583, -1551, -1517, -1483,
	-1448, -1412, -1375, -1338, -1299, -1260, -1220, -1179,
	-1138, -1096, -1053, -1009, -965, -921, -876, -830,
	-784, -737, -690, -642, -595, -546, -498, -449,
	-400, -350, -301, -251, -201, -151, -100, -50,
}

func clampInt16(v int32) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}

// EncodeASICTraceAffine writes lines 8-byte big-endian ASIC trace entries for
// 2D affine rotation and scaling around (centerX, centerY) in stamp-map pixel
// coordinates for a square lines x lines viewport. angle maps 0..255 to 0..360
// degrees; scaleX and scaleY are 8.8 fixed-point texture step scales (0x0100 = 1.0x).
// Output entries use 13.3 fixed-point StartX/StartY and 5.11 fixed-point DeltaX/DeltaY.
func EncodeASICTraceAffine(dst []byte, offset uint32, lines uint16, centerX, centerY int16, scaleX, scaleY uint16, angle uint8) error {
	return EncodeASICTraceAffineRect(dst, offset, lines, lines, centerX, centerY, scaleX, scaleY, angle)
}

// EncodeASICTraceAffineRect writes height 8-byte big-endian ASIC trace entries for
// 2D affine rotation and scaling of a width x height viewport, mapping viewport
// center (width/2, height/2) to (centerX, centerY) in stamp-map pixel coordinates.
// Matches Sub-CPU CmdASICAffine bit-for-bit.
func EncodeASICTraceAffineRect(dst []byte, offset uint32, width, height uint16, centerX, centerY int16, scaleX, scaleY uint16, angle uint8) error {
	need := uint32(height) * 8
	if offset > uint32(len(dst)) || need > uint32(len(dst))-offset {
		return ErrInvalidArg
	}
	if height == 0 {
		return nil
	}

	sinA := int32(asicSinLUT[angle])
	cosA := int32(asicSinLUT[uint8(angle+64)])

	// 5.11 step vectors per screen pixel along X (dxdx, dydx) and Y (dxdy, dydy).
	dxdx := (cosA * int32(scaleX)) >> 8
	dydx := (sinA * int32(scaleX)) >> 8
	dxdy := (-sinA * int32(scaleY)) >> 8
	dydy := (cosA * int32(scaleY)) >> 8

	deltaX := clampInt16(dxdx)
	deltaY := clampInt16(dydx)

	halfX := int32(width) >> 1
	halfY := int32(height) >> 1
	// Top-left (x=0, y=0) texture coordinates in 5.11 fixed-point so (halfX, halfY) maps to (centerX, centerY).
	curX := (int32(centerX) << 11) - halfX*dxdx - halfY*dxdy
	curY := (int32(centerY) << 11) - halfX*dydx - halfY*dydy

	pos := offset
	for i := uint16(0); i < height; i++ {
		e := ASICTraceEntry{
			StartX: int16(curX >> 8),
			StartY: int16(curY >> 8),
			DeltaX: deltaX,
			DeltaY: deltaY,
		}
		if err := EncodeASICTraceEntry(dst, pos, e); err != nil {
			return err
		}
		curX += dxdy
		curY += dydy
		pos += 8
	}
	return nil
}

// EncodeASICTracePerspective writes height 8-byte big-endian ASIC trace entries
// for a Silpheed/Mode-7 perspective floor across a width x height viewport.
// Scanline 0 is the far horizon and scanline height-1 is the near foreground,
// with monotonically decreasing Z scale (DeltaX) and horizontal vanishing point
// centered at width/2 mapping to camX (matching Sub-CPU CmdASICPerspective).
// camZ must be non-zero when height > 0.
func EncodeASICTracePerspective(dst []byte, offset uint32, width, height uint16, camX, camY int16, camZ, scrollY uint16) error {
	need := uint32(height) * 8
	if offset > uint32(len(dst)) || need > uint32(len(dst))-offset {
		return ErrInvalidArg
	}
	if height == 0 {
		return nil
	}
	if camZ == 0 {
		return ErrInvalidArg
	}

	const horizonOffset uint32 = 16
	num := uint32(camZ) << 8
	halfW := int32(width) >> 1
	baseX := int32(camX) << 3
	baseY := (int32(camY) << 3) + (int32(scrollY) << 3)

	pos := offset
	for i := uint16(0); i < height; i++ {
		denom := uint32(i) + horizonOffset
		step511 := num / denom
		if step511 > 0x7FFF {
			step511 = 0x7FFF
		}
		halfSpan := (halfW * int32(step511)) >> 8
		z133 := int32(step511 >> 1)

		e := ASICTraceEntry{
			StartX: int16(baseX - halfSpan),
			StartY: int16(baseY + z133),
			DeltaX: int16(step511),
			DeltaY: 0,
		}
		if err := EncodeASICTraceEntry(dst, pos, e); err != nil {
			return err
		}
		pos += 8
	}
	return nil
}

// BuildASICColumnNametable populates a row-major VDP nametable slice of
// cols*rows entries so each tile index maps to the Sega CD ASIC's column-major
// dot-to-cell output order (baseTile + col*rows + row), encoding palette (0..3)
// and the VDP priority bit.
func BuildASICColumnNametable(dst []uint16, cols, rows uint16, baseTile uint16, palette uint8, priority bool) error {
	if palette > 3 {
		return ErrInvalidArg
	}
	total := uint32(cols) * uint32(rows)
	if total > uint32(len(dst)) {
		return ErrInvalidArg
	}
	if total == 0 {
		return nil
	}
	if uint32(baseTile)+total > 2048 {
		return ErrInvalidArg
	}

	attr := uint16(palette&0x03) << 13
	if priority {
		attr |= 0x8000
	}

	for row := uint16(0); row < rows; row++ {
		rowBase := uint32(row) * uint32(cols)
		tile := baseTile + row
		for col := uint16(0); col < cols; col++ {
			dst[rowBase+uint32(col)] = attr | (tile & 0x07FF)
			tile += rows
		}
	}
	return nil
}
