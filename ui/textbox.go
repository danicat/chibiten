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

const (
	// TextBoxRows is the number of buffered text lines inside a TextBox.
	TextBoxRows = 3
	// TextBoxCols is the maximum buffered columns per line inside a TextBox.
	TextBoxCols = 36
)

// TextBox renders bordered scrolling typewriter dialog directly onto a VDP nametable plane
// with zero heap allocations and no secondary mirror command queue.
type TextBox struct {
	Plane        chibiten.Plane
	Box          Box9
	Font         Font
	ExtTileBase  uint16 // base tile index for >= 0x80 double-wide/extended glyphs (0 disables)
	X, Y, W, H   uint8
	TextX, TextY uint8
	MaxCols      uint8
	ClearCols    uint8
	RowSpacing   uint8 // tile rows between text lines (defaults to 2 when 0)

	Lines        [TextBoxRows][TextBoxCols]byte
	Row          uint8
	Col          uint8
	SpaceCounter uint8
	SpaceOffset  uint8
	TickCounter  uint8
	TicksPerChar uint8 // normal frames before emitting next char (e.g. 2)
	FastTicks    uint8 // fast-forward frames before emitting next char (e.g. 1)
	BlinkTimer   uint8
	Open         bool
	Turbo        bool
}

func (tb *TextBox) spacing() uint8 {
	if tb.RowSpacing == 0 {
		return 2
	}
	return tb.RowSpacing
}

func (tb *TextBox) activeBounds() (tx, ty, maxCols, clearCols uint8) {
	tx = tb.TextX
	ty = tb.TextY
	maxCols = tb.MaxCols
	clearCols = tb.ClearCols
	if maxCols == 0 && tb.W > 2 {
		tx = tb.X + 1
		ty = tb.Y + 1
		maxCols = tb.W - 2
		clearCols = maxCols
	}
	if maxCols > TextBoxCols {
		maxCols = TextBoxCols
	}
	if clearCols == 0 {
		clearCols = maxCols
	}
	if clearCols > TextBoxCols {
		clearCols = TextBoxCols
	}
	return tx, ty, maxCols, clearCols
}

// OpenBox draws the 9-slice window frame at (x, y, w, h) and clears the interior text area.
func (tb *TextBox) OpenBox(scr *chibiten.Screen, x, y, w, h uint8) {
	tb.X = x
	tb.Y = y
	tb.W = w
	tb.H = h
	if tb.MaxCols == 0 && w > 2 {
		tb.TextX = x + 1
		tb.TextY = y + 1
		tb.MaxCols = w - 2
		tb.ClearCols = tb.MaxCols
	}
	tb.Row = 0
	tb.Col = 0
	if scr != nil {
		tb.Box.Draw(scr, tb.Plane, x, y, w, h, false)
	}
	tb.Open = true
}

// SetTextBounds configures text origin and line width limits (e.g. narrowing for a face portrait).
func (tb *TextBox) SetTextBounds(textX, textY, maxCols, clearCols uint8) {
	if maxCols > TextBoxCols {
		maxCols = TextBoxCols
	}
	if clearCols > TextBoxCols {
		clearCols = TextBoxCols
	}
	tb.TextX = textX
	tb.TextY = textY
	tb.MaxCols = maxCols
	tb.ClearCols = clearCols
}

// ClearText zeroes cursor state and fills Lines with ASCII spaces without touching VRAM.
func (tb *TextBox) ClearText() {
	tb.Row = 0
	tb.Col = 0
	tb.SpaceCounter = 0
	tb.SpaceOffset = 0
	for r := 0; r < TextBoxRows; r++ {
		for c := 0; c < TextBoxCols; c++ {
			tb.Lines[r][c] = ' '
		}
	}
}

// Clear fills the interior rectangle using Box.CenterCell and resets buffered text.
func (tb *TextBox) Clear(scr *chibiten.Screen) {
	tx, ty, _, clearCols := tb.activeBounds()
	rows := uint16(TextBoxRows * tb.spacing())
	if tb.H > 2 {
		rows = uint16(tb.H - 2)
	}
	if scr != nil && clearCols > 0 && rows > 0 {
		scr.MapFillRect(tb.Plane, tb.Box.CenterCell(), uint16(tx), uint16(ty), uint16(clearCols), rows, 0)
	}
	tb.ClearText()
}

// Close marks the text box closed.
func (tb *TextBox) Close() {
	tb.Open = false
}

// Line returns row's fixed 36-byte character buffer.
func (tb *TextBox) Line(row uint8) []byte {
	if row >= TextBoxRows {
		return nil
	}
	return tb.Lines[row][:]
}

func (tb *TextBox) cellForChar(c byte) uint16 {
	var tile uint16
	if c >= 0x80 && tb.ExtTileBase > 0 {
		tile = tb.ExtTileBase + (uint16(c-0x80) << 2)
	} else {
		tile = tb.Font.Tile(c)
	}
	return tilemap.PackCell(tile, tb.Font.Pal, false, false, tb.Font.Prio)
}

// FlushText writes all three buffered text lines directly to VRAM in row order.
func (tb *TextBox) FlushText(scr *chibiten.Screen) {
	if scr == nil {
		return
	}
	tx, ty, maxCols, clearCols := tb.activeBounds()
	if clearCols == 0 {
		return
	}
	sp := tb.spacing()
	center := tb.Box.CenterCell()
	var rowBuf [TextBoxCols]uint16
	for row := uint8(0); row < TextBoxRows; row++ {
		msgY := ty + row*sp
		if msgY >= 32 {
			continue
		}
		for col := uint8(0); col < maxCols; col++ {
			c := tb.Lines[row][col]
			if row == TextBoxRows-1 && c == ' ' {
				rowBuf[col] = center
			} else {
				rowBuf[col] = tb.cellForChar(c)
			}
		}
		for col := maxCols; col < clearCols; col++ {
			rowBuf[col] = center
		}
		scr.MapHLine(tb.Plane, rowBuf[:clearCols], uint16(tx), uint16(msgY), uint16(clearCols))
	}
}

// ScrollUp shifts text lines up by one row and flushes the updated text rows to VRAM.
func (tb *TextBox) ScrollUp(scr *chibiten.Screen) {
	_, _, maxCols, _ := tb.activeBounds()
	for row := uint8(0); row < TextBoxRows-1; row++ {
		for col := uint8(0); col < maxCols; col++ {
			tb.Lines[row][col] = tb.Lines[row+1][col]
		}
	}
	for col := 0; col < TextBoxCols; col++ {
		tb.Lines[TextBoxRows-1][col] = ' '
	}
	tb.Row = TextBoxRows - 1
	tb.Col = 0
	tb.SpaceCounter = 0
	tb.SpaceOffset = 0
	tb.FlushText(scr)
}

// DrawChar advances text output by one character (handling newlines and scrolling).
func (tb *TextBox) DrawChar(scr *chibiten.Screen, c byte) {
	if c == '\n' {
		tb.Row++
		tb.Col = 0
		tb.SpaceCounter = 0
		tb.SpaceOffset = 0
		if tb.Row >= TextBoxRows {
			tb.ScrollUp(scr)
		}
		return
	}
	if tb.Col == tb.SpaceCounter && c == ' ' {
		tb.SpaceCounter++
	} else {
		tb.SpaceCounter = 0
	}
	var colIdx uint8
	if tb.Col >= tb.SpaceOffset {
		colIdx = tb.Col - tb.SpaceOffset
	}
	if tb.Row < TextBoxRows && colIdx < TextBoxCols {
		tb.Lines[tb.Row][colIdx] = c
	}
	if scr != nil {
		tx, ty, _, _ := tb.activeBounds()
		msgX := tx + colIdx
		msgY := ty + tb.Row*tb.spacing()
		if msgX < 64 && msgY < 32 {
			cell := tb.cellForChar(c)
			scr.SetTile(tb.Plane, msgX, msgY, cell&0x07FF, uint8((cell>>13)&3), false, false, (cell&(1<<15)) != 0)
		}
	}
	tb.Col++
	if tb.SpaceCounter%5 == 1 || tb.SpaceCounter == 2 {
		tb.SpaceOffset++
	}
}

// Tick advances the typewriter timer and returns true when another character should be emitted.
func (tb *TextBox) Tick(fastHeld bool) bool {
	if tb.Turbo {
		return true
	}
	tb.TickCounter++
	if tb.TickCounter > tb.TicksPerChar || (fastHeld && tb.TickCounter > tb.FastTicks) {
		tb.TickCounter = 0
		return true
	}
	return false
}

// UpdateBlink toggles a blinking input prompt glyph at the current cursor cell.
func (tb *TextBox) UpdateBlink(scr *chibiten.Screen, cursorChar byte, halfPeriod uint8) {
	if scr == nil || tb.Turbo || halfPeriod == 0 {
		return
	}
	tx, ty, _, _ := tb.activeBounds()
	x := tx + tb.Col - tb.SpaceOffset
	y := ty + tb.Row*tb.spacing()
	if x >= 64 || y >= 32 {
		return
	}
	tb.BlinkTimer++
	if tb.BlinkTimer == halfPeriod {
		scr.SetTile(tb.Plane, x, y, tb.Font.Tile(cursorChar), tb.Font.Pal, false, false, tb.Font.Prio)
	} else if tb.BlinkTimer >= halfPeriod*2 {
		center := tb.Box.CenterCell()
		scr.SetTile(tb.Plane, x, y, center&0x07FF, uint8((center>>13)&3), false, false, (center&(1<<15)) != 0)
		tb.BlinkTimer = 0
	}
}
