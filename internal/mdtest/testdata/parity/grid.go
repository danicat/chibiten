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

package parity

import "github.com/danicat/chibiten"

var tileBuf [16 * 32]byte

// InitGrid loads a deterministic multi-color tile grid onto Plane A for
// hardware-parity visual checks (8 colors with one palette, 28+ with two).
func InitGrid(s *chibiten.Screen, twoPalettes bool) {
	count := uint8(8)
	if twoPalettes {
		count = 16
	}
	for i := uint8(0); i < count; i++ {
		if twoPalettes {
			s.SetPaletteColor(0, i, (i>>1)&7, (i>>2)&7, i&7)
			s.SetPaletteColor(1, i, i&7, (i>>1)&7, 7-(i&7))
		} else {
			s.SetPaletteColor(0, i, i, (i>>1)&7, 7-i)
		}
	}
	for t := 0; t < int(count); t++ {
		c := byte(t & 0x0F)
		packed := (c << 4) | c
		base := t * 32
		for b := 0; b < 32; b++ {
			tileBuf[base+b] = packed
		}
	}
	s.LoadRawTiles(1, tileBuf[:int(count)*32], uint16(count))
	s.SetBackdrop(0, 1)
	mask := uint16(count - 1)
	for row := uint8(0); row < 28; row++ {
		pal := uint8(0)
		if twoPalettes && row >= 14 {
			pal = 1
		}
		for col := uint8(0); col < 40; col++ {
			tile := uint16(1 + ((uint16(col) + uint16(row)) & mask))
			s.SetTile(chibiten.PlaneA, col, row, tile, pal, false, false, false)
		}
	}
}
