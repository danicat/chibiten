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

import "github.com/danicat/chibiten"

// MaxTileStripTiles is the maximum tile capacity of a zero-heap 4bpp TileStrip canvas (16 tiles = 512 B).
const MaxTileStripTiles = 16

// TileStrip is a compact 4bpp RAM pixel canvas packed in Mega Drive column-major sprite tile order
// (wTiles x hTiles, wTiles*hTiles <= MaxTileStripTiles). Useful for pixel-accurate sprite HUD gauges
// when PlaneWindow is reserved for dialog boxes or screen wipes.
type TileStrip struct {
	WTiles uint8
	HTiles uint8
	Data   [MaxTileStripTiles * 32]byte
}

// Init configures dimensions (wTiles, hTiles) and clears all pixels to 0.
func (t *TileStrip) Init(wTiles, hTiles uint8) {
	if uint16(wTiles)*uint16(hTiles) > MaxTileStripTiles {
		panic("github.com/danicat/chibiten/ui: TileStrip exceeds MaxTileStripTiles")
	}
	t.WTiles = wTiles
	t.HTiles = hTiles
	t.Clear(0)
}

// Clear fills every pixel in the active tile strip with 4-bit palette index colorIdx (0..15).
func (t *TileStrip) Clear(colorIdx uint8) {
	c := colorIdx & 0x0F
	packed := (c << 4) | c
	n := int(t.WTiles) * int(t.HTiles) * 32
	for i := 0; i < n; i++ {
		t.Data[i] = packed
	}
}

// SetPixel writes 4-bit colorIdx at pixel (x, y) inside the column-major sprite tile grid.
func (t *TileStrip) SetPixel(x, y, colorIdx uint8) {
	tx := x >> 3
	ty := y >> 3
	if tx >= t.WTiles || ty >= t.HTiles {
		return
	}
	// Mega Drive hardware sprites store tiles in column-major order: tile = tx*hTiles + ty.
	tileIdx := int(tx)*int(t.HTiles) + int(ty)
	row := int(y & 7)
	col := int(x & 7)
	off := tileIdx*32 + row*4 + (col >> 1)
	c := colorIdx & 0x0F
	if (col & 1) == 0 {
		t.Data[off] = (t.Data[off] & 0x0F) | (c << 4)
	} else {
		t.Data[off] = (t.Data[off] & 0xF0) | c
	}
}

// FillRect fills rectangle [x, x+w) x [y, y+h) with 4-bit colorIdx.
func (t *TileStrip) FillRect(x, y, w, h, colorIdx uint8) {
	for dy := uint8(0); dy < h; dy++ {
		for dx := uint8(0); dx < w; dx++ {
			t.SetPixel(x+dx, y+dy, colorIdx)
		}
	}
}

// DrawBar renders a pixel-accurate horizontal gauge inside [x, x+w) x [y, y+h).
func (t *TileStrip) DrawBar(x, y, w, h uint8, val, maxVal uint16, fillIdx, bgIdx uint8) {
	var fillW uint8
	if maxVal > 0 && val > 0 {
		if val >= maxVal {
			fillW = w
		} else {
			fillW = uint8((uint32(val) * uint32(w)) / uint32(maxVal))
		}
	}
	if fillW > 0 {
		t.FillRect(x, y, fillW, h, fillIdx)
	}
	if fillW < w {
		t.FillRect(x+fillW, y, w-fillW, h, bgIdx)
	}
}

// Upload queues the active tile strip bytes into VRAM starting at dstTile via QueueTileBytesDMA.
func (t *TileStrip) Upload(scr *chibiten.Screen, dstTile uint16) {
	if scr == nil {
		return
	}
	n := int(t.WTiles) * int(t.HTiles) * 32
	if n == 0 {
		return
	}
	scr.QueueTileBytesDMA(dstTile, t.Data[:n])
}
