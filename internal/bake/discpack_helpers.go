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

package bake

import (
	"fmt"

	"github.com/danicat/chibiten/internal/hal/md"
)

// ParseManifestColor parses a Mega Drive RGB333 color string (#RRGGBB, #RGB, rgb333:r,g,b, or 0xBGR).
func ParseManifestColor(s string) (uint16, error) {
	return parseManifestColor(s)
}

// IsBlankTile reports whether an 8x8 4bpp tile is completely transparent (all zeroes).
func IsBlankTile(tile [md.TileBytes]byte) bool {
	return isBlankTile(tile)
}

// FlipTile returns tile flipped horizontally and/or vertically.
func FlipTile(tile [md.TileBytes]byte, hFlip, vFlip bool) [md.TileBytes]byte {
	return flipTile(tile, hFlip, vFlip)
}

// NewBakedPalette initializes an empty BakedPalette ready for explicit or auto RGB333 population.
func NewBakedPalette(name string, slot uint8, explicit bool) *BakedPalette {
	return &BakedPalette{
		Name:       name,
		Slot:       slot,
		Explicit:   explicit,
		colorToIdx: make(map[uint16]uint8, MaxOpaqueColorsPerPalette),
	}
}

// SetPaletteColor records color bgr333 at CRAM index idx (0..15) and updates the opaque lookup table.
func SetPaletteColor(pal *BakedPalette, idx uint8, bgr333 uint16) {
	pal.Colors[idx] = bgr333
	if idx > 0 {
		if _, exists := pal.colorToIdx[bgr333]; !exists {
			pal.colorToIdx[bgr333] = idx
		}
		if int(idx) > pal.ColorCount {
			pal.ColorCount = int(idx)
		}
	}
}

// EncodePNGToTiles decodes pngPath and encodes every 8x8 tile against pal using
// Chibiten's RGB333 quantizer, chroma-key, and strict 15-opaque-color palette gate.
func EncodePNGToTiles(pngPath string, pal *BakedPalette, quantizeStr string, autoPalette bool, chromaKey string, chromaTol int) (tiles [][md.TileBytes]byte, tilesX, tilesY int, err error) {
	qMode, err := parseQuantizeMode(quantizeStr)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("bake: %q: %w", pngPath, err)
	}
	chroma, err := parseChromaKeySpec(chromaKey, chromaTol)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("bake: %q: %w", pngPath, err)
	}

	img, err := decodePNGFile(pngPath)
	if err != nil {
		return nil, 0, 0, err
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 || w%8 != 0 || h%8 != 0 {
		return nil, 0, 0, fmt.Errorf("bake: PNG %q has dimensions %dx%d (must be positive multiples of 8)", pngPath, w, h)
	}

	tilesX = w / 8
	tilesY = h / 8
	if qMode == quantNone && !autoPalette && !chroma.enabled {
		rawTiles := make([][md.TileBytes]byte, tilesX*tilesY)
		for ty := 0; ty < tilesY; ty++ {
			for tx := 0; tx < tilesX; tx++ {
				tile, terr := encodeTileFromImage(img, bounds.Min.X+tx*8, bounds.Min.Y+ty*8, pal, pngPath, tx, ty)
				if terr != nil {
					return nil, 0, 0, terr
				}
				rawTiles[ty*tilesX+tx] = tile
			}
		}
		return rawTiles, tilesX, tilesY, nil
	}

	grid := extractNRGBAGrid(img, chroma)
	normalizeGridAlpha(&grid)
	rawTiles, err := quantizeAndEncodeGrid(grid, pal, qMode, autoPalette, pngPath)
	if err != nil {
		return nil, 0, 0, err
	}
	return rawTiles, tilesX, tilesY, nil
}

// DecodeWAVToMonoFloat parses a RIFF/WAVE payload into normalized mono [-1, 1] float samples and sample rate.
func DecodeWAVToMonoFloat(raw []byte, filename string) ([]float64, uint32, error) {
	return decodeWAVToMonoFloat(raw, filename)
}

// Tiled 1.10 GID bit flags exported for sibling baker packages.
const (
	TiledFlipH   = tiledFlipH
	TiledFlipV   = tiledFlipV
	TiledFlipD   = tiledFlipD
	TiledGIDMask = tiledGIDMask
)

// Tiled 1.10 JSON map types exported for sibling baker packages.
type (
	TMJMap      = tmjMap
	TMJTileset  = tmjTileset
	TMJTile     = tmjTile
	TMJLayer    = tmjLayer
	TMJObject   = tmjObject
	TMJProperty = tmjProperty
)

// TMJObjectToSpawn converts a Tiled object into a BakedSpawn.
func TMJObjectToSpawn(obj TMJObject) BakedSpawn {
	return tmjObjectToSpawn(obj)
}
