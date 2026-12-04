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
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/sram"
)

const (
	tileStarBg   uint16 = 1
	tileGridBg   uint16 = 2
	tileDiscBase uint16 = 4 // 4 tiles for 2x2 CD disc sprite (4..7)
	tileFontBase uint16 = 16

	fontGlyphCount = 38 // 0..9 (0..9), A..Z (10..35), ':' (36), '-' (37)

	sramSaveOffset = 0
	sramRecordLen  = 8
)

// Minimal 5x7 bitmap font rows (bits 4..0) for 0..9, A..Z, ':', '-'.
var fontGlyphs = [fontGlyphCount][7]uint8{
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
	// ':', '-'
	{0x00, 0x04, 0x04, 0x00, 0x04, 0x04, 0x00}, // :
	{0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00}, // -
}

var (
	labelTrack = [6]byte{'T', 'R', 'A', 'C', 'K', ':'}
	labelState = [6]byte{'S', 'T', 'A', 'T', 'E', ':'}
	labelSaves = [6]byte{'S', 'A', 'V', 'E', 'S', ':'}
	labelPlay  = [4]byte{'P', 'L', 'A', 'Y'}
	labelPause = [4]byte{'P', 'A', 'U', 'S'}
	labelStop  = [4]byte{'S', 'T', 'O', 'P'}
	labelHint1 = [24]byte{'A', '-', 'P', 'L', 'A', 'Y', ' ', ' ', 'B', '-', 'P', 'A', 'U', 'S', 'E', ' ', ' ', 'C', '-', 'S', 'T', 'O', 'P', ' '}
	labelHint2 = [24]byte{'S', 'T', 'A', 'R', 'T', '-', 'S', 'A', 'V', 'E', ' ', ' ', 'D', 'P', 'A', 'D', '-', 'M', 'O', 'V', 'E', ' ', ' ', ' '}
)

type cdDemoGame struct {
	initialized  bool
	vdpInit      bool
	frame        uint32
	prevBtns     input.Button
	discX        int16
	discY        int16
	scrollX      int16
	bannerBuf    [64]byte
	bannerLen    int
	bannerLoaded bool
	saveCount    uint32
	hudDirty     bool
}

func (g *cdDemoGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *cdDemoGame) initIfNeeded() {
	if g.initialized {
		return
	}
	g.initialized = true
	g.discX = 152
	g.discY = 128
	g.hudDirty = true

	n, err := disc.ReadFile("BANNER.TXT", g.bannerBuf[:])
	if err == nil && n > 0 {
		// Trim trailing CR/LF from banner text.
		for n > 0 && (g.bannerBuf[n-1] == '\n' || g.bannerBuf[n-1] == '\r') {
			n--
		}
		g.bannerLen = n
		g.bannerLoaded = true
	}

	g.loadState()
	_ = audio.PlayTrack(2, true)
}

func (g *cdDemoGame) loadState() {
	var raw [sramRecordLen]byte
	if err := sram.Read(sramSaveOffset, raw[:]); err != nil {
		return
	}
	if raw[0] != 'C' || raw[1] != 'D' || raw[2] != 'D' || raw[3] != '1' {
		return
	}
	g.saveCount = uint32(raw[4])<<24 | uint32(raw[5])<<16 | uint32(raw[6])<<8 | uint32(raw[7])
}

func (g *cdDemoGame) saveState(nextCount uint32) bool {
	var raw [sramRecordLen]byte
	raw[0] = 'C'
	raw[1] = 'D'
	raw[2] = 'D'
	raw[3] = '1'
	raw[4] = byte(nextCount >> 24)
	raw[5] = byte(nextCount >> 16)
	raw[6] = byte(nextCount >> 8)
	raw[7] = byte(nextCount)
	if err := sram.Write(sramSaveOffset, raw[:]); err != nil {
		return false
	}
	if err := sram.Commit(); err != nil {
		return false
	}
	return true
}

func (g *cdDemoGame) Update() error {
	g.initIfNeeded()
	g.frame++
	g.scrollX--

	btns := input.PadState(0)
	pressed := btns &^ g.prevBtns
	g.prevBtns = btns

	if btns&input.BtnLeft != 0 && g.discX > 16 {
		g.discX -= 2
	}
	if btns&input.BtnRight != 0 && g.discX < 288 {
		g.discX += 2
	}
	if btns&input.BtnUp != 0 && g.discY > 40 {
		g.discY -= 2
	}
	if btns&input.BtnDown != 0 && g.discY < 192 {
		g.discY += 2
	}

	if pressed&input.BtnA != 0 {
		_ = audio.PlayTrack(2, true)
		g.hudDirty = true
	}
	if pressed&input.BtnB != 0 {
		if audio.GetTrackState() == audio.TrackPaused {
			_ = audio.ResumeTrack()
		} else {
			_ = audio.PauseTrack()
		}
		g.hudDirty = true
	}
	if pressed&input.BtnC != 0 {
		_ = audio.StopTrack()
		g.hudDirty = true
	}
	if pressed&input.BtnStart != 0 {
		next := g.saveCount + 1
		if g.saveState(next) {
			g.saveCount = next
		}
		g.hudDirty = true
	}

	return nil
}

func (g *cdDemoGame) initVDP(screen *chibiten.Screen) {
	if g.vdpInit {
		return
	}
	g.vdpInit = true

	// Palette 0: midnight blue backdrop, subtle grid, cyan stars, white text.
	screen.SetPaletteColor(0, 0, 0, 0, 2)
	screen.SetPaletteColor(0, 1, 1, 1, 4)
	screen.SetPaletteColor(0, 2, 3, 5, 7)
	screen.SetPaletteColor(0, 3, 7, 7, 7)
	screen.SetPaletteColor(0, 4, 7, 6, 1)

	// Palette 1: iridescent CD disc sprite.
	screen.SetPaletteColor(1, 0, 0, 0, 0)
	screen.SetPaletteColor(1, 1, 4, 4, 5)
	screen.SetPaletteColor(1, 2, 6, 7, 7)
	screen.SetPaletteColor(1, 3, 2, 6, 7)
	screen.SetPaletteColor(1, 4, 7, 4, 6)
	screen.SetBackdrop(0, 0)

	loadDemoTiles(screen)

	// Populate Plane B with a scrolling starfield and horizon grid (well within cell queue budget).
	for y := uint8(0); y < 22; y++ {
		for x := uint8(0); x < 64; x++ {
			if (x*7+y*13)&15 == 0 {
				screen.SetTile(chibiten.PlaneB, x, y, tileStarBg, 0, false, false, false)
			}
		}
	}
	for y := uint8(24); y < 28; y++ {
		for x := uint8(0); x < 64; x += 2 {
			screen.SetTile(chibiten.PlaneB, x, y, tileGridBg, 0, false, false, false)
		}
	}
}

func (g *cdDemoGame) Draw(screen *chibiten.Screen) {
	g.initIfNeeded()
	g.initVDP(screen)

	if g.hudDirty {
		g.hudDirty = false
		g.drawHUD(screen)
	}

	screen.SetScroll(chibiten.PlaneB, g.scrollX, 0)

	// Draw controllable 16x16 (2x2 tile) CD disc sprite with gentle vertical bob.
	bob := int16((g.frame >> 4) & 3)
	if bob == 3 {
		bob = 1
	}
	screen.SetSprite(0, g.discX, g.discY+bob, tileDiscBase, 2, 2, 1, false, false, true)
	screen.Commit()
}

func (g *cdDemoGame) drawHUD(screen *chibiten.Screen) {
	// Row 3: Banner loaded from BANNER.TXT on disc.
	if g.bannerLoaded {
		drawBytes(screen, 4, 3, g.bannerBuf[:g.bannerLen], 0)
	}

	// Row 7: Track number.
	drawBytes(screen, 4, 7, labelTrack[:], 0)
	drawUint(screen, 11, 7, uint32(audio.CurrentTrack()), 0)

	// Row 9: Track playback state.
	drawBytes(screen, 4, 9, labelState[:], 0)
	switch audio.GetTrackState() {
	case audio.TrackPlaying:
		drawBytes(screen, 11, 9, labelPlay[:], 0)
	case audio.TrackPaused:
		drawBytes(screen, 11, 9, labelPause[:], 0)
	default:
		drawBytes(screen, 11, 9, labelStop[:], 0)
	}

	// Row 11: Backup RAM / SRAM save counter.
	drawBytes(screen, 4, 11, labelSaves[:], 0)
	drawUint(screen, 11, 11, g.saveCount, 0)

	// Rows 23-24: Control hints.
	drawBytes(screen, 4, 23, labelHint1[:], 0)
	drawBytes(screen, 4, 24, labelHint2[:], 0)
}

func drawBytes(screen *chibiten.Screen, x, y uint8, text []byte, pal uint8) {
	for i := 0; i < len(text); i++ {
		ch := text[i]
		tile := glyphTileForChar(ch)
		screen.SetTile(chibiten.PlaneA, x+uint8(i), y, tile, pal, false, false, true)
	}
}

func drawUint(screen *chibiten.Screen, x, y uint8, v uint32, pal uint8) {
	var digits [6]byte
	for i := 5; i >= 0; i-- {
		digits[i] = byte('0' + (v % 10))
		v /= 10
	}
	drawBytes(screen, x, y, digits[:], pal)
}

func glyphTileForChar(ch byte) uint16 {
	if ch >= 'a' && ch <= 'z' {
		ch -= 'a' - 'A'
	}
	if ch >= '0' && ch <= '9' {
		return tileFontBase + uint16(ch-'0')
	}
	if ch >= 'A' && ch <= 'Z' {
		return tileFontBase + 10 + uint16(ch-'A')
	}
	if ch == ':' {
		return tileFontBase + 36
	}
	if ch == '-' {
		return tileFontBase + 37
	}
	return 0
}

func loadDemoTiles(screen *chibiten.Screen) {
	// Star tile (single bright pixel in center).
	var star [32]byte
	star[3*4+2] = 0x20
	screen.LoadTile(tileStarBg, star)

	// Grid tile (subtle horizontal + vertical line).
	var grid [32]byte
	for i := 0; i < 4; i++ {
		grid[i] = 0x11
	}
	for row := 0; row < 8; row++ {
		grid[row*4] |= 0x10
	}
	screen.LoadTile(tileGridBg, grid)

	// 2x2 CD disc sprite (4 tiles: column-major order for Mega Drive sprites).
	// Tile 0 (top-left), Tile 1 (bottom-left), Tile 2 (top-right), Tile 3 (bottom-right).
	for q := uint16(0); q < 4; q++ {
		var tile [32]byte
		ox := int((q / 2) * 8)
		oy := int((q % 2) * 8)
		for py := 0; py < 8; py++ {
			for px := 0; px < 8; px++ {
				dx := (ox + px) - 8
				dy := (oy + py) - 8
				d2 := dx*dx + dy*dy
				var col byte
				if d2 >= 6 && d2 <= 56 {
					if d2 >= 45 {
						col = 1
					} else if (dx+dy)&4 == 0 {
						col = 3
					} else {
						col = 2
					}
				}
				if col != 0 {
					idx := py*4 + (px / 2)
					if px&1 == 0 {
						tile[idx] |= col << 4
					} else {
						tile[idx] |= col
					}
				}
			}
		}
		screen.LoadTile(tileDiscBase+q, tile)
	}

	// 5x7 bitmap font tiles.
	for g := 0; g < fontGlyphCount; g++ {
		var tile [32]byte
		for row := 0; row < 7; row++ {
			bits := fontGlyphs[g][row]
			for col := 0; col < 5; col++ {
				if bits&(1<<uint(4-col)) != 0 {
					px := col + 1
					idx := row*4 + (px / 2)
					if px&1 == 0 {
						tile[idx] |= 0x30
					} else {
						tile[idx] |= 0x03
					}
				}
			}
		}
		screen.LoadTile(tileFontBase+uint16(g), tile)
	}
}
