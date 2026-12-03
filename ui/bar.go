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

// Bar renders a horizontal tile-based progress gauge using empty, 1..7 partial, and full tiles.
type Bar struct {
	EmptyTile   uint16
	FullTile    uint16
	PartialBase uint16 // base tile for 1..7 pixel fills (PartialBase+px-1); 0 falls back to EmptyTile/FullTile
	Pal         uint8
	Prio        bool
}

// Draw writes widthTiles horizontal gauge cells onto plane at (x, y) representing current/max.
func (b *Bar) Draw(scr *chibiten.Screen, plane chibiten.Plane, x, y, widthTiles uint8, current, max uint16) {
	if scr == nil || widthTiles == 0 {
		return
	}
	var filledPx uint16
	totalPx := uint16(widthTiles) << 3
	if max > 0 {
		if current >= max {
			filledPx = totalPx
		} else if widthTiles <= 32 && current <= 255 {
			filledPx = (current * totalPx) / max
		} else {
			filledPx = uint16((uint32(current) * uint32(totalPx)) / uint32(max))
		}
	}
	row := uint16(y & 31)
	if widthTiles <= 32 {
		var cells [32]uint16
		rem := int16(filledPx)
		for i := uint8(0); i < widthTiles; i++ {
			var tile uint16
			if rem >= 8 {
				tile = b.FullTile
			} else if rem > 0 {
				if b.PartialBase != 0 {
					tile = b.PartialBase + uint16(rem-1)
				} else {
					tile = b.FullTile
				}
			} else {
				tile = b.EmptyTile
			}
			cells[i] = tilemap.PackCell(tile, b.Pal, false, false, b.Prio)
			rem -= 8
		}
		scr.MapHLine(plane, cells[:widthTiles], uint16(x&63), row, uint16(widthTiles))
		return
	}
	for i := uint8(0); i < widthTiles; i++ {
		var tile uint16
		rem := int32(filledPx) - int32(i)*8
		if rem >= 8 {
			tile = b.FullTile
		} else if rem > 0 {
			if b.PartialBase != 0 {
				tile = b.PartialBase + uint16(rem-1)
			} else {
				tile = b.FullTile
			}
		} else {
			tile = b.EmptyTile
		}
		scr.SetTile(plane, (x+i)&63, uint8(row), tile, b.Pal, false, false, b.Prio)
	}
}
