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

package palette

import "github.com/danicat/chibiten"

// Hardware-safe HBlank raster palette split limits.
const (
	// MaxRasterSplits is the fixed scanline split capacity of RasterTable (zero heap).
	MaxRasterSplits = 64

	// MaxColorsPerLine is the per-scanline HBlank CRAM write cap.
	// On real YM7101 hardware, writing 1 to 4 contiguous CRAM entries (1 to 2
	// longword writes) fits cleanly inside H40 horizontal blanking without
	// visible CRAM dots. Larger bursts (up to 8 entries / 4 longword writes)
	// may spill into the left border or first active pixels and show CRAM dots.
	// Align split scanlines to a shared step (e.g. multiples of 4, 8, or 16) so
	// the VDP Reg 10 H-Int GCD interval stays large and keeps ISR overhead low.
	MaxColorsPerLine = 8

	screenHeight = 224
	cramEntries  = 64
	cramMask     = 0x0EEE
)

// gradRecipQ12 stores rounded Q12 reciprocals ((4096 + d/2) / d) for d = 1..63
// in read-only ROM (.rodata, zero WRAM) so AddGradient runs with zero divisions
// and zero multiplies on Motorola 68000.
var gradRecipQ12 = [MaxRasterSplits]uint16{
	0, 4096, 2048, 1365, 1024, 819, 683, 585,
	512, 455, 410, 372, 341, 315, 293, 273,
	256, 241, 228, 216, 205, 195, 186, 178,
	171, 164, 158, 152, 146, 141, 137, 132,
	128, 124, 120, 117, 114, 111, 108, 105,
	102, 100, 98, 95, 93, 91, 89, 87,
	85, 84, 82, 80, 79, 77, 76, 74,
	73, 72, 71, 69, 68, 67, 66, 65,
}

// PackRGB333 packs 3-bit RGB channels (0..7, clamped) into a Mega Drive CRAM
// word (0000 BBB0 GGG0 RRR0).
func PackRGB333(r, g, b uint8) uint16 {
	if r > 7 {
		r = 7
	}
	if g > 7 {
		g = 7
	}
	if b > 7 {
		b = 7
	}
	return (uint16(b) << 9) | (uint16(g) << 5) | (uint16(r) << 1)
}

// UnpackRGB333 extracts 3-bit RGB channels (0..7) from a Mega Drive CRAM word.
func UnpackRGB333(c uint16) (r, g, b uint8) {
	return uint8((c >> 1) & 0x07), uint8((c >> 5) & 0x07), uint8((c >> 9) & 0x07)
}

// RasterSplit describes a contiguous CRAM write scheduled for one visible scanline.
type RasterSplit struct {
	Line       uint8
	StartIndex uint8
	Count      uint8
	Colors     [MaxColorsPerLine]uint16
}

// RasterTable holds up to MaxRasterSplits scanline palette splits sorted strictly
// ascending by Line in a fixed-size value struct (zero heap allocation).
type RasterTable struct {
	Splits [MaxRasterSplits]RasterSplit
	Count  uint8
}

// Reset clears all scheduled raster splits so t can be reused cleanly across frames.
func (t *RasterTable) Reset() {
	t.Count = 0
}

// Add inserts an HBlank palette split on visible scanline line (0..223),
// updating len(colors) (1..MaxColorsPerLine) contiguous CRAM entries starting at
// startIndex (0..63). Entries are kept sorted strictly ascending by Line, and
// duplicate scanlines are rejected with ErrDuplicateLine. Keep bursts to 1..4
// entries per line to avoid visible CRAM dots on real hardware, and align split
// lines to a common multiple (such as 4, 8, or 16) to maximize the H-Int GCD interval.
//
// On 68000 hardware builds, pass a slice with "..." (e.g. tbl.Add(line, idx, buf[:n]...))
// or call AddColor / AddSlice to avoid variadic slice packing.
func (t *RasterTable) Add(line, startIndex uint8, colors ...uint16) error {
	return t.AddSlice(line, startIndex, colors)
}

// AddColor inserts a single-color CRAM split on scanline line at flat CRAM index cramIndex (0..63).
func (t *RasterTable) AddColor(line, cramIndex uint8, rgb333 uint16) error {
	if line >= screenHeight {
		return ErrLineOutOfRange
	}
	if cramIndex >= cramEntries {
		return ErrCRAMOutOfRange
	}
	pos, err := t.findInsertPos(line)
	if err != nil {
		return err
	}
	if t.Count >= MaxRasterSplits {
		return ErrTableFull
	}
	for i := t.Count; i > pos; i-- {
		t.Splits[i] = t.Splits[i-1]
	}
	t.Splits[pos] = RasterSplit{
		Line:       line,
		StartIndex: cramIndex,
		Count:      1,
	}
	t.Splits[pos].Colors[0] = rgb333 & cramMask
	t.Count++
	return nil
}

// AddSlice inserts a contiguous CRAM split on scanline line starting at startIndex
// for all entries in colors (1..MaxColorsPerLine, startIndex+len(colors) <= 64).
func (t *RasterTable) AddSlice(line, startIndex uint8, colors []uint16) error {
	if line >= screenHeight {
		return ErrLineOutOfRange
	}
	n := len(colors)
	if n < 1 || n > MaxColorsPerLine {
		return ErrColorCount
	}
	if int(startIndex)+n > cramEntries {
		return ErrCRAMOutOfRange
	}
	pos, err := t.findInsertPos(line)
	if err != nil {
		return err
	}
	if t.Count >= MaxRasterSplits {
		return ErrTableFull
	}
	for i := t.Count; i > pos; i-- {
		t.Splits[i] = t.Splits[i-1]
	}
	sp := &t.Splits[pos]
	sp.Line = line
	sp.StartIndex = startIndex
	sp.Count = uint8(n)
	for i := 0; i < n; i++ {
		sp.Colors[i] = colors[i] & cramMask
	}
	for i := n; i < MaxColorsPerLine; i++ {
		sp.Colors[i] = 0
	}
	t.Count++
	return nil
}

func (t *RasterTable) findInsertPos(line uint8) (uint8, error) {
	pos := uint8(0)
	for pos < t.Count {
		cur := t.Splits[pos].Line
		if cur == line {
			return 0, ErrDuplicateLine
		}
		if cur > line {
			break
		}
		pos++
	}
	return pos, nil
}

func scaleDeltaQ12(unit int32, delta int8) int32 {
	neg := false
	d := delta
	if d < 0 {
		neg = true
		d = -d
	}
	var res int32
	if (d & 1) != 0 {
		res += unit
	}
	if (d & 2) != 0 {
		res += unit << 1
	}
	if (d & 4) != 0 {
		res += unit << 2
	}
	if neg {
		return -res
	}
	return res
}

// AddGradient generates a smooth RGB333 scanline gradient across startLine..endLine
// every step scanlines for CRAM entry cramIndex (0..63), interpolating from
// fromRGB333 to toRGB333 using pure integer shift-and-add arithmetic (zero divisions
// and zero multiplies). If validation fails, t is left unmodified.
func (t *RasterTable) AddGradient(startLine, endLine, step, cramIndex uint8, fromRGB333, toRGB333 uint16) error {
	if startLine >= screenHeight || endLine >= screenHeight {
		return ErrLineOutOfRange
	}
	if startLine > endLine || step == 0 {
		return ErrInvalidGradient
	}
	if cramIndex >= cramEntries {
		return ErrCRAMOutOfRange
	}

	// Pre-validate total entry count and duplicate scanlines so AddGradient is atomic.
	var steps uint8
	for l := uint16(startLine); l <= uint16(endLine); l += uint16(step) {
		if uint16(t.Count)+uint16(steps) >= MaxRasterSplits {
			return ErrTableFull
		}
		if _, err := t.findInsertPos(uint8(l)); err != nil {
			return err
		}
		steps++
	}
	if steps == 0 {
		return ErrInvalidGradient
	}

	fromMasked := fromRGB333 & cramMask
	toMasked := toRGB333 & cramMask
	if steps == 1 {
		return t.AddColor(startLine, cramIndex, fromMasked)
	}

	fr, fg, fb := UnpackRGB333(fromMasked)
	tr, tg, tb := UnpackRGB333(toMasked)
	unit := int32(gradRecipQ12[steps-1])

	incR := scaleDeltaQ12(unit, int8(tr)-int8(fr))
	incG := scaleDeltaQ12(unit, int8(tg)-int8(fg))
	incB := scaleDeltaQ12(unit, int8(tb)-int8(fb))

	accR := (int32(fr) << 12) + 2048
	accG := (int32(fg) << 12) + 2048
	accB := (int32(fb) << 12) + 2048

	line := startLine
	for i := uint8(0); i < steps; i++ {
		var c uint16
		switch {
		case i == 0:
			c = fromMasked
		case i == steps-1:
			c = toMasked
		default:
			accR += incR
			accG += incG
			accB += incB
			r := uint8(accR >> 12)
			g := uint8(accG >> 12)
			b := uint8(accB >> 12)
			c = PackRGB333(r, g, b)
		}
		if err := t.AddColor(line, cramIndex, c); err != nil {
			return err
		}
		if i+1 < steps {
			line += step
		}
	}
	return nil
}

func validateRasterTable(tbl *RasterTable) error {
	if tbl == nil {
		return ErrNilTable
	}
	if tbl.Count > MaxRasterSplits {
		return ErrTableFull
	}
	for i := uint8(0); i < tbl.Count; i++ {
		sp := &tbl.Splits[i]
		if sp.Line >= screenHeight {
			return ErrLineOutOfRange
		}
		if sp.Count < 1 || sp.Count > MaxColorsPerLine {
			return ErrColorCount
		}
		if uint16(sp.StartIndex)+uint16(sp.Count) > cramEntries {
			return ErrCRAMOutOfRange
		}
		if i > 0 {
			prev := tbl.Splits[i-1].Line
			if sp.Line == prev {
				return ErrDuplicateLine
			}
			if sp.Line < prev {
				return ErrUnsortedSplits
			}
		}
	}
	return nil
}

// ApplyRasterTable validates tbl and activates its HBlank scanline palette splits
// on screen. Passing an empty table (tbl.Count == 0) clears any active raster splits.
func ApplyRasterTable(screen *chibiten.Screen, tbl *RasterTable) error {
	if screen == nil {
		return ErrNilScreen
	}
	if err := validateRasterTable(tbl); err != nil {
		return err
	}
	return applyRasterPlatform(screen, tbl)
}

// ClearRasterTable removes any active HBlank raster palette splits registered via ApplyRasterTable.
func ClearRasterTable(screen *chibiten.Screen) {
	clearRasterPlatform(screen)
}
