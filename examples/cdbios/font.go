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

package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/x/palette"
)

const (
	tileStarDim    uint16 = 1
	tileStarBright uint16 = 2
	tileRuleH      uint16 = 5
	tileBarEmpty   uint16 = 6
	tileBarFull    uint16 = 7
	tileEqBase     uint16 = 8 // 8 tiles: equalizer heights 1..8 (8..15)

	tileFontWhite uint16 = 16  // 48 glyphs (16..63)
	tileFontGold  uint16 = 64  // 48 glyphs (64..111)
	tileFontCyan  uint16 = 112 // 48 glyphs (112..159)

	tileLogoBase uint16 = 160 // 218 unique tiles (160..377)

	tileSHHighlight uint16 = 378 // 4 tiles (378..381): Palette 3 Highlight operator (index 14)
	tileSHShadow    uint16 = 382 // 4 tiles (382..385): Palette 3 Shadow operator (index 15)
	tileRainbowBase uint16 = 394 // 6 tiles (394..399): 6-color Nyan-Cat rainbow ribbon bands

	fontGlyphCount = 48
)

// Palette 3 indices reserved for BIOS UI chrome, bitmap font, cursor, and bars.
const (
	uiColDarkPanel uint8 = 1
	uiColBorder    uint8 = 2
	uiColWhite     uint8 = 3
	uiColGold      uint8 = 4
	uiColCyan      uint8 = 5
	uiColLavender  uint8 = 6
	uiColGreen     uint8 = 7
	uiColAmber     uint8 = 8
	uiColRed       uint8 = 9
	uiColStarDim   uint8 = 10
	uiColStarHi    uint8 = 11
	uiColSkyLow    uint8 = 12
	uiColSkyMid    uint8 = 13
	uiColCloud     uint8 = 14
	uiColShadow    uint8 = 15
)

// Palette 3 RGB333 entries (48 B .rodata) for BIOS UI chrome, font, cursor, bars, and Nyan rainbow.
var uiPalette3 = [16][3]uint8{
	{0, 1, 3}, {0, 1, 2}, {2, 3, 5}, {7, 7, 7},
	{7, 7, 1}, {1, 5, 7}, {4, 2, 7}, {1, 7, 2},
	{7, 4, 0}, {7, 1, 1}, {3, 4, 6}, {6, 7, 7},
	{1, 2, 4}, {1, 3, 5}, {4, 5, 6}, {0, 0, 1},
}

// 5x7 bitmap font rows (bits 4..0) for:
// 0..9 (0..9), A..Z (10..35), ':' (36), '-' (37), '/' (38), '.' (39),
// '>' (40), '?' (41), '!' (42), '[' (43), ']' (44), '_' (45), '+' (46), '*' (47).
var biosFontGlyphs = [fontGlyphCount][7]uint8{
	// 0..9
	{0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	{0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	{0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F},
	{0x1E, 0x01, 0x01, 0x0E, 0x01, 0x01, 0x1E},
	{0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	{0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	{0x0E, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x0E},
	{0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	{0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	{0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	// A..Z
	{0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11}, // A
	{0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E}, // B
	{0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E}, // C
	{0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C}, // D
	{0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F}, // E
	{0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10}, // F
	{0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F}, // G
	{0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11}, // H
	{0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E}, // I
	{0x07, 0x02, 0x02, 0x02, 0x12, 0x12, 0x0C}, // J
	{0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11}, // K
	{0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F}, // L
	{0x11, 0x1B, 0x15, 0x11, 0x11, 0x11, 0x11}, // M
	{0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11}, // N
	{0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E}, // O
	{0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10}, // P
	{0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D}, // Q
	{0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11}, // R
	{0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E}, // S
	{0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04}, // T
	{0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E}, // U
	{0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04}, // V
	{0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11}, // W
	{0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11}, // X
	{0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04}, // Y
	{0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F}, // Z
	// Punctuation
	{0x00, 0x04, 0x04, 0x00, 0x04, 0x04, 0x00}, // : (36)
	{0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00}, // - (37)
	{0x01, 0x01, 0x02, 0x04, 0x08, 0x10, 0x10}, // / (38)
	{0x00, 0x00, 0x00, 0x00, 0x00, 0x06, 0x06}, // . (39)
	{0x10, 0x18, 0x1C, 0x1E, 0x1C, 0x18, 0x10}, // > (40)
	{0x0E, 0x11, 0x01, 0x06, 0x04, 0x00, 0x04}, // ? (41)
	{0x04, 0x04, 0x04, 0x04, 0x04, 0x00, 0x04}, // ! (42)
	{0x0E, 0x08, 0x08, 0x08, 0x08, 0x08, 0x0E}, // [ (43)
	{0x0E, 0x02, 0x02, 0x02, 0x02, 0x02, 0x0E}, // ] (44)
	{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x1F}, // _ (45)
	{0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00}, // + (46)
	{0x00, 0x0A, 0x04, 0x1F, 0x04, 0x0A, 0x00}, // * (47)
}

const fontPunct = ":-/.>?![]_+*"

func glyphIndex(ch byte) int {
	if ch >= 'a' && ch <= 'z' {
		ch -= 'a' - 'A'
	}
	if ch >= '0' && ch <= '9' {
		return int(ch - '0')
	}
	if ch >= 'A' && ch <= 'Z' {
		return 10 + int(ch-'A')
	}
	for i := 0; i < len(fontPunct); i++ {
		if ch == fontPunct[i] {
			return 36 + i
		}
	}
	return -1
}

//go:noinline
func putTile(screen *chibiten.Screen, idx uint16, tile *[32]byte) {
	screen.LoadTile(idx, *tile)
}

func loadUIAndFontTiles(screen *chibiten.Screen) {
	// Star tiles (dim and bright twinkle).
	var tile [32]byte
	tile[3*4+2] = uiColStarDim << 4
	putTile(screen, tileStarDim, &tile)

	clearTile(&tile)
	tile[2*4+2] = uiColStarDim << 4
	tile[3*4+1] = uiColStarDim
	tile[3*4+2] = (uiColStarHi << 4) | uiColStarDim
	tile[4*4+2] = uiColStarDim << 4
	putTile(screen, tileStarBright, &tile)

	// Horizontal divider rule.
	clearTile(&tile)
	for x := 0; x < 4; x++ {
		tile[3*4+x] = (uiColBorder << 4) | uiColBorder
		tile[4*4+x] = (uiColShadow << 4) | uiColShadow
	}
	putTile(screen, tileRuleH, &tile)

	// Usage bar empty (tileBarEmpty) & full (tileBarFull) tiles.
	for full := uint16(0); full < 2; full++ {
		clearTile(&tile)
		for row := 1; row < 7; row++ {
			col := uiColDarkPanel
			if full != 0 {
				col = uiColCyan
				if row == 1 {
					col = uiColWhite
				}
			}
			v := (col << 4) | col
			for x := 0; x < 4; x++ {
				tile[row*4+x] = v
			}
		}
		border := (uiColBorder << 4) | uiColBorder
		for x := 0; x < 4; x++ {
			tile[x] = border
			tile[7*4+x] = border
		}
		putTile(screen, tileBarEmpty+full, &tile)
	}

	// Equalizer bar tiles: levels 1..8 (colored green -> amber -> red).
	for lvl := uint16(0); lvl < 8; lvl++ {
		clearTile(&tile)
		for row := int(7 - lvl); row < 8; row++ {
			col := uiColGreen
			if row <= 1 {
				col = uiColRed
			} else if row <= 3 {
				col = uiColAmber
			}
			tile[row*4+0] = col
			tile[row*4+1] = (col << 4) | col
			tile[row*4+2] = (col << 4) | col
			tile[row*4+3] = col << 4
		}
		putTile(screen, tileEqBase+lvl, &tile)
	}

	// Load 3 color variants of the 5x7 font (white, gold, cyan) with drop shadow.
	fontCols := [3]uint8{uiColWhite, uiColGold, uiColCyan}
	for f := uint16(0); f < 3; f++ {
		loadFontBank(screen, tileFontWhite+f*fontGlyphCount, fontCols[f])
	}

	// Load 4-tile strips for Palette 3 Shadow/Highlight sprite operators (1x1..4x1 strips).
	opCols := [2]uint8{palette.SpriteHighlightIndex, palette.SpriteShadowIndex}
	for k := uint16(0); k < 2; k++ {
		fillTileSolid(&tile, opCols[k])
		for i := uint16(0); i < 4; i++ {
			putTile(screen, tileSHHighlight+k*4+i, &tile)
		}
	}

	// Load 6 solid Nyan-Cat rainbow ribbon tiles (Red, Orange, Yellow, Green, Cyan, Violet).
	for i := uint16(0); i < 6; i++ {
		fillTileSolid(&tile, rainbowCols[i])
		putTile(screen, tileRainbowBase+i, &tile)
	}
}

var rainbowCols = [6]uint8{uiColRed, uiColAmber, uiColGold, uiColGreen, uiColCyan, uiColLavender}

func loadFontBank(screen *chibiten.Screen, baseTile uint16, fgCol uint8) {
	for g := 0; g < fontGlyphCount; g++ {
		var tile [32]byte
		for row := 0; row < 7; row++ {
			bits := biosFontGlyphs[g][row]
			for col := 0; col < 5; col++ {
				if bits&(1<<uint(4-col)) != 0 {
					// Subtle 1px drop shadow down-right.
					setTilePixel(&tile, col+2, row+1, uiColShadow)
				}
			}
		}
		for row := 0; row < 7; row++ {
			bits := biosFontGlyphs[g][row]
			for col := 0; col < 5; col++ {
				if bits&(1<<uint(4-col)) != 0 {
					setTilePixel(&tile, col+1, row, fgCol)
				}
			}
		}
		putTile(screen, baseTile+uint16(g), &tile)
	}
}

func setTilePixel(tile *[32]byte, px, py int, col uint8) {
	if px < 0 || px >= 8 || py < 0 || py >= 8 {
		return
	}
	idx := py*4 + (px >> 1)
	if px&1 == 0 {
		tile[idx] = (tile[idx] & 0x0F) | (col << 4)
	} else {
		tile[idx] = (tile[idx] & 0xF0) | (col & 0x0F)
	}
}

func clearTile(tile *[32]byte) {
	for i := range tile {
		tile[i] = 0
	}
}

func fillTileSolid(tile *[32]byte, col uint8) {
	v := (col << 4) | (col & 0x0F)
	for i := range tile {
		tile[i] = v
	}
}

type uiLabel struct {
	x    uint8
	y    uint8
	font uint16
	text string
}

//go:noinline
func drawLabelsOn(screen *chibiten.Screen, plane chibiten.Plane, labels []uiLabel) {
	for i := 0; i < len(labels); i++ {
		l := labels[i]
		drawTextOn(screen, plane, l.x, l.y, l.text, l.font)
	}
}

func drawText(screen *chibiten.Screen, x, y uint8, text string, fontBase uint16) {
	drawTextOn(screen, chibiten.PlaneA, x, y, text, fontBase)
}

//go:noinline
func setUITile(screen *chibiten.Screen, plane chibiten.Plane, x, y uint8, tile uint16) {
	screen.SetTile(plane, x, y, tile, 3, false, false, true)
}

//go:noinline
func drawGlyphAt(screen *chibiten.Screen, plane chibiten.Plane, x, y uint8, ch byte, fontBase uint16) {
	idx := glyphIndex(ch)
	var tile uint16
	if idx >= 0 {
		tile = fontBase + uint16(idx)
	}
	setUITile(screen, plane, x, y, tile)
}

//go:noinline
func drawTextOn(screen *chibiten.Screen, plane chibiten.Plane, x, y uint8, text string, fontBase uint16) {
	for i := 0; i < len(text); i++ {
		drawGlyphAt(screen, plane, x+uint8(i), y, text[i], fontBase)
	}
}

func drawTextBytes(screen *chibiten.Screen, x, y uint8, text []byte, fontBase uint16) {
	for i := 0; i < len(text); i++ {
		drawGlyphAt(screen, chibiten.PlaneA, x+uint8(i), y, text[i], fontBase)
	}
}

func drawRules(screen *chibiten.Screen, x, width uint8, rows []uint8) {
	for i := 0; i < len(rows); i++ {
		drawRuleOn(screen, chibiten.PlaneA, x, rows[i], width)
	}
}

//go:noinline
func drawRuleOn(screen *chibiten.Screen, plane chibiten.Plane, x, y, width uint8) {
	for i := uint8(0); i < width; i++ {
		setUITile(screen, plane, x+i, y, tileRuleH)
	}
}

func clearRow(screen *chibiten.Screen, x, y, width uint8) {
	clearRowOn(screen, chibiten.PlaneA, x, y, width)
}

//go:noinline
func clearRowOn(screen *chibiten.Screen, plane chibiten.Plane, x, y, width uint8) {
	for i := uint8(0); i < width; i++ {
		setUITile(screen, plane, x+i, y, 0)
	}
}

// drawUint renders an unsigned integer as 2 or 3 decimal digits with zero hardware division.
//
//go:noinline
func drawUint(screen *chibiten.Screen, x, y uint8, v uint16, digits uint8, fontBase uint16) {
	var buf [3]byte
	pos := uint8(0)
	if digits >= 3 {
		if v > 999 {
			v = 999
		}
		var h byte
		for v >= 100 {
			v -= 100
			h++
		}
		buf[pos] = '0' + h
		pos++
	} else if v > 99 {
		v = 99
	}
	var t byte
	for v >= 10 {
		v -= 10
		t++
	}
	buf[pos] = '0' + t
	buf[pos+1] = byte('0' + v)
	drawTextBytes(screen, x, y, buf[:pos+2], fontBase)
}
