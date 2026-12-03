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

package sprite

const (
	// MaxCachedSprites is the maximum number of tile descriptors with O(1) VRAM attribute lookup.
	MaxCachedSprites = 160
	// MaxVRAMSlots is the maximum number of LRU sprite slots managed by a Renderer.
	MaxVRAMSlots = 64
	// MaxBanks is the maximum number of embedded sprite data banks per Sheet.
	MaxBanks = 4
)

// TileDef describes one contiguous tile block inside a sprite data bank.
type TileDef struct {
	WTiles  uint8
	HTiles  uint8
	Pal     uint8
	Prio    bool
	Bank    uint8
	ByteOff uint16
	TileCnt uint16
}

// Part describes one hardware sprite piece within a composite Frame.
type Part struct {
	TileID uint16
	DX     int8
	DY     int8
	HFlip  bool
	VFlip  bool
}

// Frame describes a composite metasprite spanning [PartOff, PartOff+PartCnt).
type Frame struct {
	PartOff  uint16
	PartCnt  uint8
	WidthPx  uint8
	HeightPx uint8
}

// Sheet binds ROM-resident sprite tile descriptors, parts, frames, and tile data banks.
type Sheet struct {
	Tiles  []TileDef
	Parts  []Part
	Frames []Frame
	Banks  [MaxBanks]string
}
