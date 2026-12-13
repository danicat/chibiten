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

package directcolor

// Surface is a 160-column visible (198-word YM7101 H40 DMA stride) 9-bit RGB333
// Direct Color framebuffer.
//
// Each scanline occupies StrideWords (198) words / StrideBytes (396) bytes:
//   - [0 .. VisibleOffsetWords-1]: leading HBlank / left-border padding (16 words)
//   - [VisibleOffsetWords .. VisibleOffsetWords+Width-1]: visible active columns 0..159 (160 words)
//   - [VisibleOffsetWords+Width .. StrideWords-1]: trailing right-border / HBlank padding (22 words)
//
// On Mega Drive / Sega CD builds (chibiten_md), a Surface created with NewWordRAMSurface
// or NewWordRAM1MSurface writes big-endian uint16 words directly into BaseAddr (such as
// Sega CD Word RAM at $200000+) with zero Main WRAM buffer allocation. On Desktop/Headless
// builds, Surface is backed by an in-memory []uint16 buffer of StrideWords * Lines words.
type Surface struct {
	BaseAddr uint32
	Lines    uint8
	buf      []uint16
}

// rowOffset computes uint32(y) * StrideWords (198 = 128 + 64 + 4 + 2) using shifts and adds only (zero MULU).
func rowOffset(y uint8) uint32 {
	u := uint32(y)
	return (u << 7) + (u << 6) + (u << 2) + (u << 1)
}

// SurfaceBytes returns the exact byte footprint of a Direct Color Surface with lines
// scanlines at full YM7101 H40 forced-blank DMA stride (uint32(lines) * StrideBytes).
func SurfaceBytes(lines uint8) uint32 {
	return rowOffset(lines) << 1
}

// NewWordRAMSurface creates a Direct Color Surface mapped to Sega CD Word RAM at
// WordRAMBase + wordRAMOffset ($200000 + wordRAMOffset) on chibiten_md builds, or
// backed by a StrideWords*lines []uint16 slice on Desktop/Headless builds.
//
// wordRAMOffset must be even-aligned (68000 word/DMA alignment), lines must be <= MaxLines,
// and wordRAMOffset + SurfaceBytes(lines) must fit within WordRAM2MSize (256 KB).
func NewWordRAMSurface(wordRAMOffset uint32, lines uint8) Surface {
	if (wordRAMOffset & 1) != 0 {
		panic("directcolor: Word RAM offset must be even-aligned")
	}
	if lines > MaxLines {
		panic("directcolor: surface lines must be <= 224")
	}
	if wordRAMOffset > WordRAM2MSize || SurfaceBytes(lines) > WordRAM2MSize-wordRAMOffset {
		panic("directcolor: surface exceeds 256 KB 2M Word RAM bounds")
	}
	return newWordRAMSurfacePlatform(WordRAMBase, wordRAMOffset, lines)
}

// NewWordRAM1MSurface creates a Direct Color Surface mapped to the Main-68K 128 KB 1M
// Word RAM bank at WordRAM1MMainBase + offset ($200000 + offset) on chibiten_md builds,
// or backed by a StrideWords*lines []uint16 slice on Desktop/Headless builds.
//
// offset must be even-aligned, lines must be <= MaxLines, and
// offset + StrideWords*2*lines must fit cleanly inside WordRAM1MSize (128 KB) so the
// entire surface transfers in a single uninterrupted DMA burst while the Sub-68K renders
// the opposite 1M bank at WordRAM1MSubBase ($0C0000).
func NewWordRAM1MSurface(offset uint32, lines uint8) Surface {
	if (offset & 1) != 0 {
		panic("directcolor: 1M Word RAM offset must be even-aligned")
	}
	if lines > MaxLines {
		panic("directcolor: surface lines must be <= 224")
	}
	if offset > WordRAM1MSize || SurfaceBytes(lines) > WordRAM1MSize-offset {
		panic("directcolor: surface exceeds 128 KB 1M Word RAM bank")
	}
	return newWordRAMSurfacePlatform(WordRAM1MMainBase, offset, lines)
}

// NewSliceSurface wraps an existing []uint16 pixel buffer of at least StrideWords*lines
// words (198 words/scanline) as a Direct Color Surface without allocating.
func NewSliceSurface(buf []uint16, lines uint8) Surface {
	if lines > MaxLines {
		panic("directcolor: surface lines must be <= 224")
	}
	need := StrideWords * int(lines)
	if len(buf) < need {
		panic("directcolor: slice shorter than StrideWords*lines")
	}
	if need == 0 {
		return Surface{Lines: 0}
	}
	return Surface{
		Lines: lines,
		buf:   buf[:need],
	}
}

// SetPixel writes one 9-bit RGB333 word at visible column x (0..159) on scanline y.
// Out-of-bounds coordinates are ignored.
func (s *Surface) SetPixel(x, y uint8, rgb333 uint16) {
	if x >= Width || y >= s.Lines {
		return
	}
	surfaceWriteWord(s, rowOffset(y)+VisibleOffsetWords+uint32(x), rgb333&0x0EEE)
}

// Pixel reads the 9-bit RGB333 word at visible column x (0..159) on scanline y.
// Out-of-bounds coordinates return 0.
func (s *Surface) Pixel(x, y uint8) uint16 {
	if x >= Width || y >= s.Lines {
		return 0
	}
	return surfaceReadWord(s, rowOffset(y)+VisibleOffsetWords+uint32(x)) & 0x0EEE
}

// Fill sets every word in s (including leading and trailing HBlank/border padding) to rgb333.
func (s *Surface) Fill(rgb333 uint16) {
	if s.Lines == 0 {
		return
	}
	surfaceFillAll(s, rgb333&0x0EEE)
}

// FillHBlank pads the leading [0..VisibleOffsetWords) and trailing
// [VisibleOffsetWords+Width..StrideWords) HBlank/border words of every scanline in s
// with backdropRGB333 without modifying the Width (160) visible active pixels.
func (s *Surface) FillHBlank(backdropRGB333 uint16) {
	if s.Lines == 0 {
		return
	}
	c := backdropRGB333 & 0x0EEE
	rowBase := uint32(0)
	for y := uint8(0); y < s.Lines; y++ {
		for col := uint32(0); col < VisibleOffsetWords; col++ {
			surfaceWriteWord(s, rowBase+col, c)
		}
		for col := uint32(VisibleOffsetWords + Width); col < StrideWords; col++ {
			surfaceWriteWord(s, rowBase+col, c)
		}
		rowBase += StrideWords
	}
}

// FillRect fills the clipped visible rectangle [x, x+w) x [y, y+h) with rgb333.
func (s *Surface) FillRect(x, y, w, h uint8, rgb333 uint16) {
	if x >= Width || y >= s.Lines || w == 0 || h == 0 {
		return
	}
	endX := uint16(x) + uint16(w)
	if endX > Width {
		endX = Width
	}
	endY := uint16(y) + uint16(h)
	if endY > uint16(s.Lines) {
		endY = uint16(s.Lines)
	}
	c := rgb333 & 0x0EEE
	rowBase := rowOffset(y) + VisibleOffsetWords
	for row := uint16(y); row < endY; row++ {
		for col := uint16(x); col < endX; col++ {
			surfaceWriteWord(s, rowBase+uint32(col), c)
		}
		rowBase += StrideWords
	}
}

// BlitRGB333 copies a w x h row-major RGB333 pixel slice into s at visible (dstX, dstY),
// clipping cleanly to surface bounds and src length.
func (s *Surface) BlitRGB333(dstX, dstY, w, h uint8, src []uint16) {
	if dstX >= Width || dstY >= s.Lines || w == 0 || h == 0 || len(src) == 0 {
		return
	}
	copyW := uint16(w)
	if uint16(dstX)+copyW > Width {
		copyW = Width - uint16(dstX)
	}
	copyH := uint16(h)
	if uint16(dstY)+copyH > uint16(s.Lines) {
		copyH = uint16(s.Lines) - uint16(dstY)
	}
	srcLen := uint32(len(src))
	srcStride := uint32(w)
	dstRow := rowOffset(dstY) + VisibleOffsetWords + uint32(dstX)
	srcRow := uint32(0)
	for row := uint16(0); row < copyH; row++ {
		if srcRow >= srcLen {
			return
		}
		for col := uint16(0); col < copyW; col++ {
			si := srcRow + uint32(col)
			if si >= srcLen {
				break
			}
			surfaceWriteWord(s, dstRow+uint32(col), src[si]&0x0EEE)
		}
		dstRow += StrideWords
		srcRow += srcStride
	}
}

// BlitRGB333Bytes copies w x h big-endian 16-bit RGB333 words from srcBE (such as
// ROM-embedded or ZX0-unpacked art) into s at visible (dstX, dstY), clipping cleanly to
// surface bounds and srcBE length.
func (s *Surface) BlitRGB333Bytes(dstX, dstY, w, h uint8, srcBE string) {
	if dstX >= Width || dstY >= s.Lines || w == 0 || h == 0 || len(srcBE) < 2 {
		return
	}
	copyW := uint16(w)
	if uint16(dstX)+copyW > Width {
		copyW = Width - uint16(dstX)
	}
	copyH := uint16(h)
	if uint16(dstY)+copyH > uint16(s.Lines) {
		copyH = uint16(s.Lines) - uint16(dstY)
	}
	srcBytes := uint32(len(srcBE))
	srcRowStride := uint32(w) << 1
	dstRow := rowOffset(dstY) + VisibleOffsetWords + uint32(dstX)
	srcRowByte := uint32(0)
	for row := uint16(0); row < copyH; row++ {
		if srcRowByte+1 >= srcBytes {
			return
		}
		off := srcRowByte
		for col := uint16(0); col < copyW; col++ {
			if off+1 >= srcBytes {
				break
			}
			c := ((uint16(srcBE[off]) << 8) | uint16(srcBE[off+1])) & 0x0EEE
			surfaceWriteWord(s, dstRow+uint32(col), c)
			off += 2
		}
		dstRow += StrideWords
		srcRowByte += srcRowStride
	}
}

// CompensateRefresh remaps every visible scanline in s in-place for YM7101 H40 DRAM
// refresh slots (25, 57, 89, 121, 153) with zero temporary buffer allocation while
// leaving leading and trailing HBlank/border padding untouched.
// Call once after rendering a frame into s before presenting with Config.CompensateRefresh = true.
func (s *Surface) CompensateRefresh() {
	if s.Lines == 0 {
		return
	}
	rowBase := uint32(VisibleOffsetWords)
	for y := uint8(0); y < s.Lines; y++ {
		// Columns 0..24 have MapX(x) == x, so compaction starts at RefreshSlot0 (25).
		out := uint32(RefreshSlot0)
		for x := uint8(RefreshSlot0 + 1); x < Width; x++ {
			if IsRefreshSlot(x) {
				continue
			}
			c := surfaceReadWord(s, rowBase+uint32(x)) & 0x0EEE
			surfaceWriteWord(s, rowBase+out, c)
			out++
		}
		for ; out < Width; out++ {
			surfaceWriteWord(s, rowBase+out, 0)
		}
		rowBase += StrideWords
	}
}
