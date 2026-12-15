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

package bakeart

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"
)

// ApacheHeader is the exact 13-line Apache-2.0 copyright header required at the top of every generated .go file.
const ApacheHeader = `// Copyright 2026 Daniela Petruzalek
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
`

// SpritePiece describes one Mega Drive hardware sprite sub-block (<= 4x4 tiles) inside a multi-sprite frame.
type SpritePiece struct {
	X, Y           int
	WTiles, HTiles int
}

// Canonical multi-sprite piece layouts for Chibi Tenshi actors and bosses.
var (
	// PiecesCatGirl48x48 packs 48x48 Paprika Cat-Girl into 4 hardware sprites (36 tiles = 1152 bytes).
	PiecesCatGirl48x48 = []SpritePiece{
		{X: 0, Y: 0, WTiles: 4, HTiles: 4},
		{X: 32, Y: 0, WTiles: 2, HTiles: 4},
		{X: 0, Y: 32, WTiles: 4, HTiles: 2},
		{X: 32, Y: 32, WTiles: 2, HTiles: 2},
	}

	// PiecesCatGirl56x56 packs 56x56 Paprika Cat-Girl into 4 hardware sprites (49 tiles).
	PiecesCatGirl56x56 = []SpritePiece{
		{X: 0, Y: 0, WTiles: 4, HTiles: 4},
		{X: 32, Y: 0, WTiles: 3, HTiles: 4},
		{X: 0, Y: 32, WTiles: 4, HTiles: 3},
		{X: 32, Y: 32, WTiles: 3, HTiles: 3},
	}

	// PiecesCatGirl64x64 packs v2 64x64 Paprika Cat-Girl into 4 hardware 4x4 sprites (64 tiles = 2048 bytes).
	PiecesCatGirl64x64 = []SpritePiece{
		{X: 0, Y: 0, WTiles: 4, HTiles: 4},
		{X: 32, Y: 0, WTiles: 4, HTiles: 4},
		{X: 0, Y: 32, WTiles: 4, HTiles: 4},
		{X: 32, Y: 32, WTiles: 4, HTiles: 4},
	}

	// PiecesPureCat56x40 packs 56x40 Paprika Pure Cat into 4 hardware sprites (35 tiles).
	PiecesPureCat56x40 = []SpritePiece{
		{X: 0, Y: 0, WTiles: 4, HTiles: 4},
		{X: 32, Y: 0, WTiles: 3, HTiles: 4},
		{X: 0, Y: 32, WTiles: 4, HTiles: 1},
		{X: 32, Y: 32, WTiles: 3, HTiles: 1},
	}

	// PiecesPureCat56x48 packs v2 56x48 Paprika Pure Cat into 4 hardware sprites (42 tiles = 1344 bytes).
	PiecesPureCat56x48 = []SpritePiece{
		{X: 0, Y: 0, WTiles: 4, HTiles: 4},
		{X: 32, Y: 0, WTiles: 3, HTiles: 4},
		{X: 0, Y: 32, WTiles: 4, HTiles: 2},
		{X: 32, Y: 32, WTiles: 3, HTiles: 2},
	}

	// PiecesCompanion40x32 packs 40x32 Shoyu / Sophie into 2 hardware sprites (20 tiles).
	PiecesCompanion40x32 = []SpritePiece{
		{X: 0, Y: 0, WTiles: 4, HTiles: 4},
		{X: 32, Y: 0, WTiles: 1, HTiles: 4},
	}

	// PiecesBossKing48x40 packs 48x40 King Grumblepuff into 4 hardware sprites (30 tiles).
	PiecesBossKing48x40 = []SpritePiece{
		{X: 0, Y: 0, WTiles: 4, HTiles: 4},
		{X: 32, Y: 0, WTiles: 2, HTiles: 4},
		{X: 0, Y: 32, WTiles: 4, HTiles: 1},
		{X: 32, Y: 32, WTiles: 2, HTiles: 1},
	}

	// PiecesBossTick48x48 packs 48x48 Captain Ticktock into 4 hardware sprites (36 tiles).
	PiecesBossTick48x48 = []SpritePiece{
		{X: 0, Y: 0, WTiles: 4, HTiles: 4},
		{X: 32, Y: 0, WTiles: 2, HTiles: 4},
		{X: 0, Y: 32, WTiles: 4, HTiles: 2},
		{X: 32, Y: 32, WTiles: 2, HTiles: 2},
	}

	// PiecesBossNemu64x56 packs 64x56 Count Nemu into 4 hardware sprites (56 tiles).
	PiecesBossNemu64x56 = []SpritePiece{
		{X: 0, Y: 0, WTiles: 4, HTiles: 4},
		{X: 32, Y: 0, WTiles: 4, HTiles: 4},
		{X: 0, Y: 32, WTiles: 4, HTiles: 3},
		{X: 32, Y: 32, WTiles: 4, HTiles: 3},
	}
)

// EncodeTile4bpp encodes the 8x8 tile at tile coordinates (tx, ty) into 32 Mega Drive 4bpp bytes.
// High nibble is the left pixel (x), low nibble is the right pixel (x+1).
func EncodeTile4bpp(c *Canvas, tx, ty int) [32]byte {
	var tile [32]byte
	px := tx * 8
	py := ty * 8
	idx := 0
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x += 2 {
			hi := c.Get(px+x, py+y) & 0x0F
			lo := c.Get(px+x+1, py+y) & 0x0F
			tile[idx] = (hi << 4) | lo
			idx++
		}
	}
	return tile
}

// DecodeTile4bpp decodes 32 bytes of Mega Drive 4bpp tile data into an 8x8 Canvas.
func DecodeTile4bpp(tile []byte) *Canvas {
	c := NewCanvas(8, 8)
	if len(tile) < 32 {
		return c
	}
	idx := 0
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x += 2 {
			b := tile[idx]
			c.Set(x, y, (b>>4)&0x0F)
			c.Set(x+1, y, b&0x0F)
			idx++
		}
	}
	return c
}

// EncodePlaneRowMajor encodes a Canvas into 4bpp tiles in row-major order (for Plane A / Plane B).
func EncodePlaneRowMajor(c *Canvas) []byte {
	wTiles := c.W / 8
	hTiles := c.H / 8
	out := make([]byte, 0, wTiles*hTiles*32)
	for ty := 0; ty < hTiles; ty++ {
		for tx := 0; tx < wTiles; tx++ {
			t := EncodeTile4bpp(c, tx, ty)
			out = append(out, t[:]...)
		}
	}
	return out
}

// DecodePlaneRowMajor decodes row-major 4bpp tile data into a (wTiles*8) x (hTiles*8) Canvas.
func DecodePlaneRowMajor(data []byte, wTiles, hTiles int) *Canvas {
	c := NewCanvas(wTiles*8, hTiles*8)
	off := 0
	for ty := 0; ty < hTiles; ty++ {
		for tx := 0; tx < wTiles; tx++ {
			if off+32 > len(data) {
				return c
			}
			tile := DecodeTile4bpp(data[off : off+32])
			c.BlitOpaque(tile, tx*8, ty*8)
			off += 32
		}
	}
	return c
}

// EncodeSpriteColMajor encodes a single hardware sprite Canvas (<= 4x4 tiles) in column-major order.
func EncodeSpriteColMajor(c *Canvas) []byte {
	wTiles := c.W / 8
	hTiles := c.H / 8
	out := make([]byte, 0, wTiles*hTiles*32)
	for tx := 0; tx < wTiles; tx++ {
		for ty := 0; ty < hTiles; ty++ {
			t := EncodeTile4bpp(c, tx, ty)
			out = append(out, t[:]...)
		}
	}
	return out
}

// DecodeSpriteColMajor decodes column-major 4bpp sprite tile data into a (wTiles*8) x (hTiles*8) Canvas.
func DecodeSpriteColMajor(data []byte, wTiles, hTiles int) *Canvas {
	c := NewCanvas(wTiles*8, hTiles*8)
	off := 0
	for tx := 0; tx < wTiles; tx++ {
		for ty := 0; ty < hTiles; ty++ {
			if off+32 > len(data) {
				return c
			}
			tile := DecodeTile4bpp(data[off : off+32])
			c.BlitOpaque(tile, tx*8, ty*8)
			off += 32
		}
	}
	return c
}

// EncodeMultiSprite encodes a multi-hardware-sprite frame piece by piece, column-major within each piece.
func EncodeMultiSprite(c *Canvas, pieces []SpritePiece) []byte {
	totalTiles := 0
	for _, p := range pieces {
		totalTiles += p.WTiles * p.HTiles
	}
	out := make([]byte, 0, totalTiles*32)
	for _, p := range pieces {
		sub := c.Crop(p.X, p.Y, p.WTiles*8, p.HTiles*8)
		out = append(out, EncodeSpriteColMajor(sub)...)
	}
	return out
}

// DecodeMultiSprite decodes piece-sequential, column-major multi-sprite data into a w x h Canvas.
func DecodeMultiSprite(data []byte, w, h int, pieces []SpritePiece) *Canvas {
	c := NewCanvas(w, h)
	off := 0
	for _, p := range pieces {
		nBytes := p.WTiles * p.HTiles * 32
		if off+nBytes > len(data) {
			return c
		}
		sub := DecodeSpriteColMajor(data[off:off+nBytes], p.WTiles, p.HTiles)
		c.BlitOpaque(sub, p.X, p.Y)
		off += nBytes
	}
	return c
}

// DeduplicatePanorama deduplicates a 256x160 (32x20 tile) Plane B panorama canvas into 1-based tile indices
// (1..uniqueCount, with tile 1 stored at offset 0 in tileBytes). Fails fast if uniqueCount > maxTiles.
func DeduplicatePanorama(c *Canvas, maxTiles int) (tileMap [20][32]uint16, tileBytes []byte, uniqueCount int, err error) {
	if c == nil || c.W != 256 || c.H != 160 {
		var w, h int
		if c != nil {
			w, h = c.W, c.H
		}
		return tileMap, nil, 0, fmt.Errorf("panorama must be 256x160 (32x20 tiles), got %dx%d", w, h)
	}
	seen := make(map[[32]byte]uint16, 320)
	tiles := make([][32]byte, 0, 320)

	for ty := 0; ty < 20; ty++ {
		for tx := 0; tx < 32; tx++ {
			t := EncodeTile4bpp(c, tx, ty)
			idx, ok := seen[t]
			if !ok {
				idx = uint16(len(tiles) + 1)
				seen[t] = idx
				tiles = append(tiles, t)
			}
			tileMap[ty][tx] = idx
		}
	}

	uniqueCount = len(tiles)
	tileBytes = make([]byte, 0, uniqueCount*32)
	for _, t := range tiles {
		tileBytes = append(tileBytes, t[:]...)
	}
	if maxTiles > 0 && uniqueCount > maxTiles {
		return tileMap, tileBytes, uniqueCount, fmt.Errorf(
			"panorama deduplicated to %d unique tiles, exceeding budget of %d", uniqueCount, maxTiles)
	}
	return tileMap, tileBytes, uniqueCount, nil
}

// WriteFormattedGo formats Go source bytes with go/format, creates parent directories,
// and writes the resulting file to path.
func WriteFormattedGo(path string, src []byte) error {
	formatted, err := format.Source(src)
	if err != nil {
		return fmt.Errorf("format %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", path, err)
	}
	if err := os.WriteFile(path, formatted, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// FormatGoStringConst formats binary tile data as a gofmt-ready Go string constant (32 bytes / 1 tile per line).
func FormatGoStringConst(name string, data []byte) string {
	var sb strings.Builder
	if len(data) == 0 {
		fmt.Fprintf(&sb, "const %s = \"\"\n", name)
		return sb.String()
	}
	const bytesPerLine = 32
	for off := 0; off < len(data); off += bytesPerLine {
		end := off + bytesPerLine
		if end > len(data) {
			end = len(data)
		}
		if off == 0 {
			fmt.Fprintf(&sb, "const %s = \"", name)
		} else {
			sb.WriteString("\t\"")
		}
		for i := off; i < end; i++ {
			fmt.Fprintf(&sb, "\\x%02x", data[i])
		}
		if end < len(data) {
			sb.WriteString("\" +\n")
		} else {
			sb.WriteString("\"\n")
		}
	}
	return sb.String()
}

// FormatGoPalette formats a 16-entry RGB333 palette as a //chibiten:rodata Go variable declaration.
func FormatGoPalette(name string, pal [16][3]uint8) string {
	var sb strings.Builder
	sb.WriteString("//chibiten:rodata\n")
	fmt.Fprintf(&sb, "var %s = [16][3]uint8{\n", name)
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&sb, "\t{%d, %d, %d},\n", pal[i][0], pal[i][1], pal[i][2])
	}
	sb.WriteString("}\n")
	return sb.String()
}

// FormatGoBgMap formats a 20x32 Plane B nametable as a //chibiten:rodata Go variable declaration.
func FormatGoBgMap(name string, m [20][32]uint16) string {
	var sb strings.Builder
	sb.WriteString("//chibiten:rodata\n")
	fmt.Fprintf(&sb, "var %s = [20][32]uint16{\n", name)
	for r := 0; r < 20; r++ {
		sb.WriteString("\t{")
		for c := 0; c < 32; c++ {
			if c > 0 {
				sb.WriteString(", ")
			}
			fmt.Fprintf(&sb, "%d", m[r][c])
		}
		sb.WriteString("},\n")
	}
	sb.WriteString("}\n")
	return sb.String()
}
