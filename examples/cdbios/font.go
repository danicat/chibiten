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

import "github.com/danicat/chibiten"

const (
	tileStarDim    uint16 = 1
	tileStarBright uint16 = 2
	tileHorizon1   uint16 = 3
	tileHorizon2   uint16 = 4
	tileRuleH      uint16 = 5
	tileBarEmpty   uint16 = 6
	tileBarFull    uint16 = 7
	tileEqBase     uint16 = 8 // 8 tiles: equalizer heights 1..8 (8..15)

	tileFontWhite uint16 = 16  // 48 glyphs (16..63)
	tileFontGold  uint16 = 64  // 48 glyphs (64..111)
	tileFontCyan  uint16 = 112 // 48 glyphs (112..159)

	tileLogoBase uint16 = 160 // 218 unique tiles (160..377)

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
	switch ch {
	case ':':
		return 36
	case '-':
		return 37
	case '/':
		return 38
	case '.':
		return 39
	case '>':
		return 40
	case '?':
		return 41
	case '!':
		return 42
	case '[':
		return 43
	case ']':
		return 44
	case '_':
		return 45
	case '+':
		return 46
	case '*':
		return 47
	default:
		return -1
	}
}

func loadUIAndFontTiles(screen *chibiten.Screen) {
	// Star tiles (dim and bright twinkle).
	var tile [32]byte
	tile[3*4+2] = uiColStarDim << 4
	screen.LoadTile(tileStarDim, tile)

	clearTile(&tile)
	tile[2*4+2] = uiColStarDim << 4
	tile[3*4+1] = uiColStarDim
	tile[3*4+2] = (uiColStarHi << 4) | uiColStarDim
	tile[4*4+2] = uiColStarDim << 4
	screen.LoadTile(tileStarBright, tile)

	// Horizon sky bands.
	fillTileSolid(&tile, uiColSkyLow)
	screen.LoadTile(tileHorizon1, tile)

	fillTileSolid(&tile, uiColSkyMid)
	for x := 0; x < 4; x++ {
		tile[x] = (uiColSkyLow << 4) | uiColSkyLow
	}
	screen.LoadTile(tileHorizon2, tile)

	// Horizontal divider rule.
	clearTile(&tile)
	for x := 0; x < 4; x++ {
		tile[3*4+x] = (uiColBorder << 4) | uiColBorder
		tile[4*4+x] = (uiColShadow << 4) | uiColShadow
	}
	screen.LoadTile(tileRuleH, tile)

	// Usage bar empty / full tiles.
	clearTile(&tile)
	for row := 1; row < 7; row++ {
		for x := 0; x < 4; x++ {
			tile[row*4+x] = (uiColDarkPanel << 4) | uiColDarkPanel
		}
	}
	for x := 0; x < 4; x++ {
		tile[x] = (uiColBorder << 4) | uiColBorder
		tile[7*4+x] = (uiColBorder << 4) | uiColBorder
	}
	screen.LoadTile(tileBarEmpty, tile)

	clearTile(&tile)
	for row := 1; row < 7; row++ {
		col := uiColCyan
		if row == 1 {
			col = uiColWhite
		}
		for x := 0; x < 4; x++ {
			tile[row*4+x] = (col << 4) | col
		}
	}
	for x := 0; x < 4; x++ {
		tile[x] = (uiColBorder << 4) | uiColBorder
		tile[7*4+x] = (uiColBorder << 4) | uiColBorder
	}
	screen.LoadTile(tileBarFull, tile)

	// Equalizer bar tiles: levels 1..8 (colored green -> amber -> red).
	for lvl := uint16(0); lvl < 8; lvl++ {
		clearTile(&tile)
		startRow := int(7 - lvl)
		for row := startRow; row < 8; row++ {
			col := uiColGreen
			if row <= 1 {
				col = uiColRed
			} else if row <= 3 {
				col = uiColAmber
			}
			// Leave 1px margin on left and right for crisp bar separation.
			tile[row*4+0] = col
			tile[row*4+1] = (col << 4) | col
			tile[row*4+2] = (col << 4) | col
			tile[row*4+3] = col << 4
		}
		screen.LoadTile(tileEqBase+lvl, tile)
	}

	// Load 3 color variants of the 5x7 font (white, gold, cyan) with drop shadow.
	loadFontBank(screen, tileFontWhite, uiColWhite)
	loadFontBank(screen, tileFontGold, uiColGold)
	loadFontBank(screen, tileFontCyan, uiColCyan)
}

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
		screen.LoadTile(baseTile+uint16(g), tile)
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

func drawText(screen *chibiten.Screen, x, y uint8, text string, fontBase uint16) {
	drawTextOn(screen, chibiten.PlaneA, x, y, text, fontBase)
}

func drawTextOn(screen *chibiten.Screen, plane chibiten.Plane, x, y uint8, text string, fontBase uint16) {
	for i := 0; i < len(text); i++ {
		idx := glyphIndex(text[i])
		var tile uint16
		if idx >= 0 {
			tile = fontBase + uint16(idx)
		}
		screen.SetTile(plane, x+uint8(i), y, tile, 3, false, false, true)
	}
}

func drawTextBytes(screen *chibiten.Screen, x, y uint8, text []byte, fontBase uint16) {
	for i := 0; i < len(text); i++ {
		idx := glyphIndex(text[i])
		var tile uint16
		if idx >= 0 {
			tile = fontBase + uint16(idx)
		}
		screen.SetTile(chibiten.PlaneA, x+uint8(i), y, tile, 3, false, false, true)
	}
}

func drawRule(screen *chibiten.Screen, x, y, width uint8) {
	drawRuleOn(screen, chibiten.PlaneA, x, y, width)
}

func drawRuleOn(screen *chibiten.Screen, plane chibiten.Plane, x, y, width uint8) {
	for i := uint8(0); i < width; i++ {
		screen.SetTile(plane, x+i, y, tileRuleH, 3, false, false, true)
	}
}

func clearRow(screen *chibiten.Screen, x, y, width uint8) {
	clearRowOn(screen, chibiten.PlaneA, x, y, width)
}

func clearRowOn(screen *chibiten.Screen, plane chibiten.Plane, x, y, width uint8) {
	for i := uint8(0); i < width; i++ {
		screen.SetTile(plane, x+i, y, 0, 3, false, false, false)
	}
}

func drawUint2(screen *chibiten.Screen, x, y uint8, v uint16, fontBase uint16) {
	var buf [2]byte
	if v > 99 {
		v = 99
	}
	tens := v / 10
	ones := v - tens*10
	buf[0] = byte('0' + tens)
	buf[1] = byte('0' + ones)
	drawTextBytes(screen, x, y, buf[:], fontBase)
}

func drawUint3(screen *chibiten.Screen, x, y uint8, v uint16, fontBase uint16) {
	var buf [3]byte
	if v > 999 {
		v = 999
	}
	h := v / 100
	rem := v - h*100
	t := rem / 10
	o := rem - t*10
	buf[0] = byte('0' + h)
	buf[1] = byte('0' + t)
	buf[2] = byte('0' + o)
	drawTextBytes(screen, x, y, buf[:], fontBase)
}
