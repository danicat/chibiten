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

package ui

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/tilemap"
)

// Font renders fixed-width ASCII tiles and numeric values directly to a VDP plane.
type Font struct {
	BaseTile  uint16
	ASCIIBase uint8
	Pal       uint8
	Prio      bool
}

// Tile returns the VRAM tile index corresponding to character c.
func (f *Font) Tile(c byte) uint16 {
	if c < f.ASCIIBase {
		return f.BaseTile
	}
	return f.BaseTile + uint16(c-f.ASCIIBase)
}

// Cell returns the packed VDP nametable word for character c.
func (f *Font) Cell(c byte) uint16 {
	return tilemap.PackCell(f.Tile(c), f.Pal, false, false, f.Prio)
}

// DrawText draws s horizontally starting at tile coordinates (x, y), stopping on a NUL byte.
func (f *Font) DrawText(scr *chibiten.Screen, plane chibiten.Plane, x, y uint8, s string) {
	if scr == nil {
		return
	}
	row := y & 31
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == 0 {
			break
		}
		scr.SetTile(plane, (x+uint8(i))&63, row, f.Tile(c), f.Pal, false, false, f.Prio)
	}
}

// DrawHex8 draws val as two uppercase hexadecimal characters at tile coordinates (x, y).
func (f *Font) DrawHex8(scr *chibiten.Screen, plane chibiten.Plane, x, y uint8, val uint8) {
	if scr == nil {
		return
	}
	const hexDigits string = "0123456789ABCDEF"
	hi := hexDigits[(val>>4)&0x0F]
	lo := hexDigits[val&0x0F]
	row := y & 31
	scr.SetTile(plane, x&63, row, f.Tile(hi), f.Pal, false, false, f.Prio)
	scr.SetTile(plane, (x+1)&63, row, f.Tile(lo), f.Pal, false, false, f.Prio)
}

// DrawUint draws an unsigned integer at (x, y) using zero-allocation decimal conversion.
func (f *Font) DrawUint(scr *chibiten.Screen, plane chibiten.Plane, x, y uint8, val uint32, width uint8, zeroPad bool) {
	if scr == nil {
		return
	}
	var digits [10]byte
	n := uint8(0)
	if val == 0 {
		digits[0] = '0'
		n = 1
	} else {
		for val > 0 && int(n) < len(digits) {
			digits[n] = '0' + byte(val%10)
			val /= 10
			n++
		}
	}
	padChar := byte(' ')
	if zeroPad {
		padChar = '0'
	}
	row := y & 31
	col := x
	if width > n {
		for i := uint8(0); i < width-n; i++ {
			scr.SetTile(plane, col&63, row, f.Tile(padChar), f.Pal, false, false, f.Prio)
			col++
		}
	}
	for i := n; i > 0; i-- {
		scr.SetTile(plane, col&63, row, f.Tile(digits[i-1]), f.Pal, false, false, f.Prio)
		col++
	}
}

// ClearTiles clears length consecutive horizontal tiles at (x, y) using fillTile, pal, and priority.
func ClearTiles(scr *chibiten.Screen, plane chibiten.Plane, x, y, length uint8, fillTile uint16, pal uint8, prio bool) {
	if scr == nil {
		return
	}
	row := y & 31
	for i := uint8(0); i < length; i++ {
		scr.SetTile(plane, (x+i)&63, row, fillTile, pal, false, false, prio)
	}
}
