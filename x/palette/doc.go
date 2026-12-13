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

// Package palette provides opt-in experimental Mega Drive / Sega CD palette
// extensions with Desktop/Headless parity and zero cost when unused:
//
//   - Shadow/Highlight mode (~183 effective shades via VDP Register 12 bit 3
//     and Palette 3 sprite operator indices 14/15).
//   - HBlank raster palette splits capped at MaxColorsPerLine (8) contiguous
//     CRAM entries per scanline (paired into 32-bit VDP writes). On real YM7101
//     hardware, 1 to 4 entries per line avoid visible CRAM dots; 5 to 8 entries
//     may spill into the left border or early active pixels. Align split lines
//     to a common multiple (such as 4, 8, or 16) to keep the H-Int GCD interval
//     large and minimize 68000 interrupt overhead.
package palette

// Error is a zero-allocation compile-time sentinel error compatible with Strict Hardware Go.
type Error string

// Error returns the error message.
func (e Error) Error() string {
	return string(e)
}

// Sentinel errors returned by x/palette validation and hardware registration helpers.
const (
	ErrNilScreen       Error = "x/palette: screen must not be nil"
	ErrNilTable        Error = "x/palette: raster table must not be nil"
	ErrLineOutOfRange  Error = "x/palette: scanline must be in 0..223"
	ErrColorCount      Error = "x/palette: color count must be in 1..MaxColorsPerLine"
	ErrCRAMOutOfRange  Error = "x/palette: CRAM index range exceeds 64 entries"
	ErrTableFull       Error = "x/palette: raster table capacity (64 splits) exceeded"
	ErrDuplicateLine   Error = "x/palette: duplicate raster split on the same scanline"
	ErrUnsortedSplits  Error = "x/palette: raster splits must be strictly sorted by scanline"
	ErrInvalidGradient Error = "x/palette: invalid gradient line range or step"
)
