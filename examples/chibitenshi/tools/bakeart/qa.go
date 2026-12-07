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
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// High-contrast checkerboard colors for 4x QA contact sheets.
var (
	qaCheckerA = color.NRGBA{R: 0xFF, G: 0x00, B: 0xFF, A: 0xFF} // #FF00FF
	qaCheckerB = color.NRGBA{R: 0x18, G: 0x18, B: 0x18, A: 0xFF} // #181818
	qaSheetBG  = color.NRGBA{R: 0x12, G: 0x12, B: 0x1A, A: 0xFF}
)

// QACell represents one sprite or tile panel inside a QA contact sheet.
type QACell struct {
	Label        string
	Canvas       *Canvas
	Pal          [16][3]uint8
	ShowBaseline bool
	Opaque       bool
	ShowSelOut   bool
	SelOutOpts   SelOutOpts
}

// Built-in crisp 3x5 bitmap pixel font (3 bits per row, MSB = left column).
var font3x5 = map[rune][5]uint8{
	' ': {0b000, 0b000, 0b000, 0b000, 0b000},
	'0': {0b111, 0b101, 0b101, 0b101, 0b111},
	'1': {0b010, 0b110, 0b010, 0b010, 0b111},
	'2': {0b111, 0b001, 0b111, 0b100, 0b111},
	'3': {0b111, 0b001, 0b111, 0b001, 0b111},
	'4': {0b101, 0b101, 0b111, 0b001, 0b001},
	'5': {0b111, 0b100, 0b111, 0b001, 0b111},
	'6': {0b111, 0b100, 0b111, 0b101, 0b111},
	'7': {0b111, 0b001, 0b010, 0b010, 0b010},
	'8': {0b111, 0b101, 0b111, 0b101, 0b111},
	'9': {0b111, 0b101, 0b111, 0b001, 0b111},
	'A': {0b010, 0b101, 0b111, 0b101, 0b101},
	'B': {0b110, 0b101, 0b110, 0b101, 0b110},
	'C': {0b011, 0b100, 0b100, 0b100, 0b011},
	'D': {0b110, 0b101, 0b101, 0b101, 0b110},
	'E': {0b111, 0b100, 0b110, 0b100, 0b111},
	'F': {0b111, 0b100, 0b110, 0b100, 0b100},
	'G': {0b011, 0b100, 0b101, 0b101, 0b011},
	'H': {0b101, 0b101, 0b111, 0b101, 0b101},
	'I': {0b111, 0b010, 0b010, 0b010, 0b111},
	'J': {0b001, 0b001, 0b001, 0b101, 0b010},
	'K': {0b101, 0b101, 0b110, 0b101, 0b101},
	'L': {0b100, 0b100, 0b100, 0b100, 0b111},
	'M': {0b101, 0b111, 0b111, 0b101, 0b101},
	'N': {0b110, 0b101, 0b101, 0b101, 0b101},
	'O': {0b010, 0b101, 0b101, 0b101, 0b010},
	'P': {0b110, 0b101, 0b110, 0b100, 0b100},
	'Q': {0b010, 0b101, 0b101, 0b111, 0b011},
	'R': {0b110, 0b101, 0b110, 0b101, 0b101},
	'S': {0b011, 0b100, 0b010, 0b001, 0b110},
	'T': {0b111, 0b010, 0b010, 0b010, 0b010},
	'U': {0b101, 0b101, 0b101, 0b101, 0b111},
	'V': {0b101, 0b101, 0b101, 0b101, 0b010},
	'W': {0b101, 0b101, 0b111, 0b111, 0b101},
	'X': {0b101, 0b101, 0b010, 0b101, 0b101},
	'Y': {0b101, 0b101, 0b010, 0b010, 0b010},
	'Z': {0b111, 0b001, 0b010, 0b100, 0b111},
	':': {0b000, 0b010, 0b000, 0b010, 0b000},
	'-': {0b000, 0b000, 0b111, 0b000, 0b000},
	'/': {0b001, 0b001, 0b010, 0b100, 0b100},
	'.': {0b000, 0b000, 0b000, 0b000, 0b010},
	'|': {0b010, 0b010, 0b010, 0b010, 0b010},
	'%': {0b101, 0b001, 0b010, 0b100, 0b101},
	'(': {0b010, 0b100, 0b100, 0b100, 0b010},
	')': {0b010, 0b001, 0b001, 0b001, 0b010},
	'!': {0b010, 0b010, 0b010, 0b000, 0b010},
	'+': {0b000, 0b010, 0b111, 0b010, 0b000},
	'_': {0b000, 0b000, 0b000, 0b000, 0b111},
	'#': {0b101, 0b111, 0b101, 0b111, 0b101},
	',': {0b000, 0b000, 0b000, 0b010, 0b100},
}

func fillNRGBARect(img *image.NRGBA, x, y, w, h int, col color.NRGBA) {
	b := img.Bounds()
	x0 := max(x, b.Min.X)
	y0 := max(y, b.Min.Y)
	x1 := min(x+w, b.Max.X)
	y1 := min(y+h, b.Max.Y)
	for yy := y0; yy < y1; yy++ {
		for xx := x0; xx < x1; xx++ {
			img.SetNRGBA(xx, yy, col)
		}
	}
}

func strokeNRGBARect(img *image.NRGBA, x, y, w, h, thick int, col color.NRGBA) {
	fillNRGBARect(img, x, y, w, thick, col)
	fillNRGBARect(img, x, y+h-thick, w, thick, col)
	fillNRGBARect(img, x, y, thick, h, col)
	fillNRGBARect(img, x+w-thick, y, thick, h, col)
}

func measureTextWidth(text string, scale int) int {
	n := utf8.RuneCountInString(text)
	if n == 0 {
		return 0
	}
	return n*4*scale - scale
}

func drawPixelText(img *image.NRGBA, x, y int, text string, col color.NRGBA, scale int) {
	if scale < 1 {
		scale = 1
	}
	upper := strings.ToUpper(text)
	cx := x
	for _, r := range upper {
		g, ok := font3x5[r]
		if !ok {
			g = font3x5[' ']
		}
		for row := 0; row < 5; row++ {
			bits := g[row]
			for c := 0; c < 3; c++ {
				if (bits>>(2-c))&1 != 0 {
					fillNRGBARect(img, cx+c*scale, y+row*scale, scale, scale, col)
				}
			}
		}
		cx += 4 * scale
	}
}

func drawOutlinedPixelText(img *image.NRGBA, x, y int, text string, fg, outline color.NRGBA, scale int) {
	offsets := [4][2]int{{-scale, 0}, {scale, 0}, {0, -scale}, {0, scale}}
	for _, o := range offsets {
		drawPixelText(img, x+o[0], y+o[1], text, outline, scale)
	}
	drawPixelText(img, x, y, text, fg, scale)
}

// renderCanvasScaled draws c onto img at (dx, dy) with nearest-neighbor pixel scale.
// When opaque is false, transparent pixels show the #FF00FF / #181818 checkerboard
// at 1 native pixel per checker square (4x4 output pixels at scale=4).
func renderCanvasScaled(img *image.NRGBA, c *Canvas, pal [16][3]uint8, dx, dy, scale int, opaque bool) {
	if c == nil {
		return
	}
	palRGBA := PalToNRGBA(pal)
	bgFallback := RGB333ToNRGBA(pal[1])
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			idx := c.Get(x, y)
			var col color.NRGBA
			if idx == 0 {
				if opaque {
					col = bgFallback
				} else if (x+y)&1 == 0 {
					col = qaCheckerA
				} else {
					col = qaCheckerB
				}
			} else {
				col = palRGBA[idx]
			}
			fillNRGBARect(img, dx+x*scale, dy+y*scale, scale, scale, col)
		}
	}
}

// RenderSpriteContactSheet renders a 4x (or custom scale) checkerboard QA contact sheet
// with crisp cell borders, frame labels, bottom baseline ticks, and H/S/Y hygiene annotations.
func RenderSpriteContactSheet(title string, rows [][]QACell, scale int) *image.NRGBA {
	if scale <= 0 {
		scale = 4
	}
	const (
		marginX    = 20
		marginY    = 18
		cellPadX   = 18
		rowGapY    = 22
		borderPx   = 2
		fontScale  = 2
		titleScale = 3
	)

	labelH := 5*fontScale + 6
	footerH := 5*fontScale + 6
	titleH := 5*titleScale + 18

	type cellMetrics struct {
		audit       SpriteAudit
		selOut      SelOutAudit
		selOutFail  bool
		footer      string
		boxW, boxH  int
		slotW       int
		baselineDev bool
	}

	rowMetrics := make([][]cellMetrics, len(rows))
	rowWidths := make([]int, len(rows))
	rowHeights := make([]int, len(rows))

	maxRowW := measureTextWidth(title, titleScale) + marginX*2

	for rIdx, row := range rows {
		rm := make([]cellMetrics, len(row))
		// Find mode MaxY across cells in this row with ShowBaseline enabled.
		yFreq := map[int]int{}
		for _, cell := range row {
			if cell.Canvas == nil {
				continue
			}
			a := cell.Canvas.AuditSprite()
			if cell.ShowBaseline && a.NonZeroPixels > 0 {
				yFreq[a.MaxY]++
			}
		}
		modeY := -1
		modeCount := 0
		for yVal, cnt := range yFreq {
			if cnt > modeCount || (cnt == modeCount && yVal > modeY) {
				modeCount = cnt
				modeY = yVal
			}
		}

		curW := marginX * 2
		maxCellH := 0
		for cIdx, cell := range row {
			var a SpriteAudit
			cw, ch := 8, 8
			if cell.Canvas != nil {
				a = cell.Canvas.AuditSprite()
				cw, ch = cell.Canvas.W, cell.Canvas.H
			}
			boxW := cw * scale
			boxH := ch * scale
			var sel SelOutAudit
			selFail := false
			footer := fmt.Sprintf("H:%d S:%d Y:%d", a.InteriorHoleCount, a.StrayPixelCount, a.MaxY)
			if cell.ShowSelOut && cell.Canvas != nil {
				sel = AuditSelOut(cell.Canvas, cell.SelOutOpts)
				selFail = !sel.Pass
				footer = fmt.Sprintf("H:%d S:%d Y:%d B:%d%% D:%d",
					a.InteriorHoleCount, a.StrayPixelCount, a.MaxY,
					sel.BlackExteriorPct, sel.ExtBlackDoubleCount)
			}
			lblW := measureTextWidth(cell.Label, fontScale)
			ftrW := measureTextWidth(footer, fontScale)
			slotW := max(boxW+borderPx*2+12, max(lblW, ftrW))
			dev := cell.ShowBaseline && a.NonZeroPixels > 0 && modeY >= 0 && a.MaxY != modeY

			rm[cIdx] = cellMetrics{
				audit:       a,
				selOut:      sel,
				selOutFail:  selFail,
				footer:      footer,
				boxW:        boxW,
				boxH:        boxH,
				slotW:       slotW,
				baselineDev: dev,
			}
			curW += slotW
			if cIdx > 0 {
				curW += cellPadX
			}
			cellTotalH := labelH + boxH + borderPx*2 + 4 + footerH
			if cellTotalH > maxCellH {
				maxCellH = cellTotalH
			}
		}
		rowMetrics[rIdx] = rm
		rowWidths[rIdx] = curW
		rowHeights[rIdx] = maxCellH
		if curW > maxRowW {
			maxRowW = curW
		}
	}

	totalH := marginY + titleH
	for rIdx, rh := range rowHeights {
		totalH += rh
		if rIdx < len(rowHeights)-1 {
			totalH += rowGapY
		}
	}
	totalH += marginY

	img := image.NewNRGBA(image.Rect(0, 0, maxRowW, totalH))
	fillNRGBARect(img, 0, 0, maxRowW, totalH, qaSheetBG)

	// Title banner.
	drawPixelText(img, marginX, marginY, title, color.NRGBA{255, 255, 255, 255}, titleScale)
	fillNRGBARect(img, marginX, marginY+5*titleScale+6, maxRowW-marginX*2, 2, color.NRGBA{80, 96, 130, 255})

	curY := marginY + titleH
	for rIdx, row := range rows {
		curX := marginX
		for cIdx, cell := range row {
			cm := rowMetrics[rIdx][cIdx]
			// Header label.
			drawPixelText(img, curX, curY, cell.Label, color.NRGBA{235, 240, 255, 255}, fontScale)

			boxX := curX + 6 + borderPx
			boxY := curY + labelH + borderPx

			// Border: yellow if hygiene defects exist, orange if sel-out defects exist, white/silver if clean.
			bCol := color.NRGBA{220, 224, 232, 255}
			if cm.audit.InteriorHoleCount > 0 || cm.audit.StrayPixelCount > 0 {
				bCol = color.NRGBA{255, 224, 48, 255}
			} else if cm.selOutFail {
				bCol = color.NRGBA{255, 148, 32, 255}
			}
			strokeNRGBARect(img, boxX-borderPx, boxY-borderPx, cm.boxW+borderPx*2, cm.boxH+borderPx*2, borderPx, bCol)

			// Pure unmodified pixels on checkerboard.
			renderCanvasScaled(img, cell.Canvas, cell.Pal, boxX, boxY, scale, cell.Opaque)

			// Subtle left/right baseline ruler ticks outside border at MaxY.
			if cell.ShowBaseline && cm.audit.NonZeroPixels > 0 {
				tickY := boxY + (cm.audit.MaxY+1)*scale - 1
				tickCol := color.NRGBA{0, 255, 102, 255} // green = matches row baseline
				if cm.baselineDev {
					tickCol = color.NRGBA{255, 56, 56, 255} // red = baseline jitter!
				}
				fillNRGBARect(img, boxX-borderPx-6, tickY-1, 6, 3, tickCol)
				fillNRGBARect(img, boxX+cm.boxW+borderPx, tickY-1, 6, 3, tickCol)
			}

			// Footer metrics caption.
			ftrCol := color.NRGBA{150, 230, 200, 255}
			if cm.audit.InteriorHoleCount > 0 || cm.audit.StrayPixelCount > 0 {
				ftrCol = color.NRGBA{255, 128, 96, 255}
			} else if cm.selOutFail {
				ftrCol = color.NRGBA{255, 168, 72, 255}
			}
			drawPixelText(img, curX, boxY+cm.boxH+borderPx+6, cm.footer, ftrCol, fontScale)

			curX += cm.slotW + cellPadX
		}
		curY += rowHeights[rIdx] + rowGapY
	}
	return img
}

// RenderBiomeQASheet renders the mandatory 4-section biome QA sheet:
//  1. 2x-wrapped Plane B panorama (512x224 at 2x = 1024x448) including rows 20..21 horizon & 22..27 animated strip + seam marker at col 31|0
//  2. All 4 frames of the 4x3 animated backdrop tiled 2x2 at 2x
//  3. Plane A 16x6 ground wrapped 2x horizontally (seam at col 15|0) + all props/structures/extra tiles at 4x on checkerboard
//  4. HUD contrast test bar over the biome's actual Pal 0 sky + Pal 3 terrain
func RenderBiomeQASheet(biomeTitle string, pal0, pal3 [16][3]uint8, bgMap [20][32]uint16, bgTiles, waterAnim, fgTiles, extraTiles []byte) *image.NRGBA {
	const (
		marginX    = 20
		marginY    = 18
		fontScale  = 2
		titleScale = 3
	)

	// Reconstruct single 32x28 (256x224) Plane B view.
	planeB := NewCanvas(256, 224)
	stampBgTile := func(tileIdx uint16, tx, ty int) {
		if tileIdx == 0 {
			return
		}
		off := int(tileIdx-1) * 32
		if off < 0 || off+32 > len(bgTiles) {
			return
		}
		t := DecodeTile4bpp(bgTiles[off : off+32])
		planeB.BlitOpaque(t, tx*8, ty*8)
	}
	for ty := 0; ty < 20; ty++ {
		for tx := 0; tx < 32; tx++ {
			stampBgTile(bgMap[ty][tx], tx, ty)
		}
	}
	// Rows 20..21 repeatable horizon fill from bgMap[19][0].
	horizonTile := bgMap[19][0]
	for ty := 20; ty < 22; ty++ {
		for tx := 0; tx < 32; tx++ {
			stampBgTile(horizonTile, tx, ty)
		}
	}
	// Rows 22..27 tiled from frame 0 of 4x3 animated water/backdrop strip.
	waterFrames := make([]*Canvas, 4)
	for f := 0; f < 4; f++ {
		off := f * 12 * 32
		if off+12*32 <= len(waterAnim) {
			waterFrames[f] = DecodePlaneRowMajor(waterAnim[off:off+12*32], 4, 3)
		} else {
			waterFrames[f] = NewCanvas(32, 24)
		}
	}
	for by := 22; by < 28; by += 3 {
		for bx := 0; bx < 32; bx += 4 {
			planeB.BlitOpaque(waterFrames[0], bx*8, by*8)
		}
	}

	// Wrap Plane B 2x horizontally (512x224).
	planeB2x := NewCanvas(512, 224)
	planeB2x.BlitOpaque(planeB, 0, 0)
	planeB2x.BlitOpaque(planeB, 256, 0)

	// Decode Plane A fgTiles pieces (130 tiles total).
	decodeFgSlice := func(buf []byte, startTile, wTiles, hTiles int) *Canvas {
		off := startTile * 32
		end := off + wTiles*hTiles*32
		if off < 0 || end > len(buf) {
			return NewCanvas(wTiles*8, hTiles*8)
		}
		return DecodePlaneRowMajor(buf[off:end], wTiles, hTiles)
	}
	ground16x6 := decodeFgSlice(fgTiles, 0, 16, 6)
	ground2x := NewCanvas(256, 48)
	ground2x.BlitOpaque(ground16x6, 0, 0)
	ground2x.BlitOpaque(ground16x6, 128, 0)

	type pieceItem struct {
		label string
		c     *Canvas
	}
	propsRow1 := []pieceItem{
		{"BRIDGE 2X2", decodeFgSlice(fgTiles, 96, 2, 2)},
		{"LEDGE 3X2", decodeFgSlice(fgTiles, 100, 3, 2)},
		{"DECORA 2X1", decodeFgSlice(fgTiles, 106, 2, 1)},
		{"DECORB 2X2", decodeFgSlice(fgTiles, 108, 2, 2)},
		{"DECORC 2X1", decodeFgSlice(fgTiles, 112, 2, 1)},
		{"SHRINE 4X4", decodeFgSlice(fgTiles, 114, 4, 4)},
	}
	propsRow2 := []pieceItem{
		{"TUNNEL 4X3", decodeFgSlice(extraTiles, 0, 4, 3)},
		{"PILLAR 4X4", decodeFgSlice(extraTiles, 12, 4, 4)},
		{"HAZARD 2X2", decodeFgSlice(extraTiles, 28, 2, 2)},
	}

	// Compute overall layout dimensions.
	sheetW := 1160
	sec1H := 26 + 448 + 26     // header + 1024x448 pano + bottom seam label
	sec2H := 26 + 18 + 96 + 18 // 4 water frames (each 64x48 @2x = 128x96)
	sec3GroundH := 26 + 18 + 96 + 24
	sec3Props1H := 18 + 32*4 + 14
	sec3Props2H := 18 + 32*4 + 14
	sec4H := 26 + 96 + 24
	paletteStripH := 42
	titleH := 5*titleScale + 14

	sheetH := marginY + titleH + paletteStripH + sec1H + sec2H + sec3GroundH + sec3Props1H + sec3Props2H + sec4H + marginY

	img := image.NewNRGBA(image.Rect(0, 0, sheetW, sheetH))
	fillNRGBARect(img, 0, 0, sheetW, sheetH, qaSheetBG)

	y := marginY
	drawPixelText(img, marginX, y, biomeTitle, color.NRGBA{255, 255, 255, 255}, titleScale)
	y += titleH

	// Palette swatch bar: Pal 0 + Pal 3 (with HUD lock status).
	drawPalSwatches := func(x0, y0 int, label string, pal [16][3]uint8, markHUD bool) {
		drawPixelText(img, x0, y0+4, label, color.NRGBA{210, 220, 240, 255}, fontScale)
		sx := x0 + measureTextWidth(label, fontScale) + 10
		for i := 0; i < 16; i++ {
			col := RGB333ToNRGBA(pal[i])
			fillNRGBARect(img, sx+i*22, y0, 18, 18, col)
			bCol := color.NRGBA{100, 105, 120, 255}
			if markHUD && (i == 1 || i == 10 || i == 11 || i == 12) {
				bCol = color.NRGBA{0, 255, 128, 255}
			}
			strokeNRGBARect(img, sx+i*22, y0, 18, 18, 1, bCol)
		}
	}
	drawPalSwatches(marginX, y, "PAL0", pal0, false)
	drawPalSwatches(marginX+440, y, "PAL3", pal3, true)
	hudErr := VerifyPal3HUDLock(pal3)
	if hudErr == nil {
		drawPixelText(img, marginX+880, y+4, "HUD LOCK: OK", color.NRGBA{80, 255, 130, 255}, fontScale)
	} else {
		drawPixelText(img, marginX+880, y+4, "HUD LOCK: FAIL", color.NRGBA{255, 70, 70, 255}, fontScale)
	}
	y += paletteStripH

	// --- Section 1: 2x-Wrapped Plane B Panorama (512x224 @ 2x = 1024x448) ---
	drawPixelText(img, marginX, y, "1. PLANE B PANORAMA 2X WRAPPED (512X224 @2X) + STRIPS 0..5", color.NRGBA{160, 225, 255, 255}, fontScale)
	y += 18
	panoX, panoY := marginX, y+8
	strokeNRGBARect(img, panoX-2, panoY-2, 1024+4, 448+4, 2, color.NRGBA{180, 190, 210, 255})
	renderCanvasScaled(img, planeB2x, pal0, panoX, panoY, 2, true)

	// Seam arrow at col 31|0 (x = panoX + 512).
	seamX := panoX + 512
	seamCol := color.NRGBA{255, 255, 0, 255}
	fillNRGBARect(img, seamX-1, panoY-10, 2, 10, seamCol)
	fillNRGBARect(img, seamX-1, panoY+448, 2, 10, seamCol)
	for dy := 0; dy < 448; dy += 16 {
		fillNRGBARect(img, seamX-1, panoY+dy, 2, 4, color.NRGBA{0, 255, 255, 180})
	}
	drawPixelText(img, seamX-measureTextWidth("SEAM COL 31|0", fontScale)/2, panoY+448+12, "SEAM COL 31|0", seamCol, fontScale)

	// Strip markers along right edge.
	stripDefs := []struct {
		row   int
		label string
	}{
		{0, "S0 R0-5"},
		{6, "S1 R6-9"},
		{10, "S2 R10-13"},
		{14, "S3 R14-17"},
		{18, "S4 R18-21"},
		{22, "S5 R22-27"},
	}
	for _, sd := range stripDefs {
		sy := panoY + sd.row*8*2
		fillNRGBARect(img, panoX+1024+2, sy, 8, 2, color.NRGBA{0, 220, 255, 255})
		drawPixelText(img, panoX+1024+14, sy+2, sd.label, color.NRGBA{190, 230, 255, 255}, fontScale)
	}
	y = panoY + 448 + 30

	// --- Section 2: 4x3 Animated Backdrop (4 frames, tiled 2x2 @ 2x) ---
	drawPixelText(img, marginX, y, "2. ANIMATED BACKDROP 4X3 (4 FRAMES TILED 2X2 @2X)", color.NRGBA{160, 225, 255, 255}, fontScale)
	y += 18
	wx := marginX
	for f := 0; f < 4; f++ {
		drawPixelText(img, wx, y, fmt.Sprintf("FRAME %d", f), color.NRGBA{235, 240, 255, 255}, fontScale)
		tiled := NewCanvas(64, 48)
		tiled.BlitOpaque(waterFrames[f], 0, 0)
		tiled.BlitOpaque(waterFrames[f], 32, 0)
		tiled.BlitOpaque(waterFrames[f], 0, 24)
		tiled.BlitOpaque(waterFrames[f], 32, 24)
		strokeNRGBARect(img, wx-2, y+14, 128+4, 96+4, 2, color.NRGBA{180, 190, 210, 255})
		renderCanvasScaled(img, tiled, pal0, wx, y+16, 2, true)
		// Subtle margin ticks at 32px H / 24px V tile boundary.
		fillNRGBARect(img, wx+64-1, y+10, 2, 6, seamCol)
		fillNRGBARect(img, wx-6, y+16+48-1, 6, 2, seamCol)
		wx += 128 + 24
	}
	y += 16 + 96 + 22

	// --- Section 3: Plane A 16x6 Ground (2x Wrapped @ 2x) + Props/Extra (@ 4x) ---
	drawPixelText(img, marginX, y, "3. PLANE A 16X6 GROUND 2X WRAPPED (@2X) + PROPS & EXTRA TILES (@4X)", color.NRGBA{160, 225, 255, 255}, fontScale)
	y += 18
	gx, gy := marginX, y+4
	strokeNRGBARect(img, gx-2, gy-2, 512+4, 96+4, 2, color.NRGBA{210, 215, 225, 255})
	renderCanvasScaled(img, ground2x, pal3, gx, gy, 2, false)
	gSeamX := gx + 256
	fillNRGBARect(img, gSeamX-1, gy-8, 2, 8, seamCol)
	fillNRGBARect(img, gSeamX-1, gy+96, 2, 8, seamCol)
	drawPixelText(img, gSeamX-measureTextWidth("SEAM COL 15|0", fontScale)/2, gy+96+10, "SEAM COL 15|0", seamCol, fontScale)
	y = gy + 96 + 28

	drawPropsRow := func(items []pieceItem, rowY int) int {
		px := marginX
		maxH := 0
		for _, it := range items {
			drawPixelText(img, px, rowY, it.label, color.NRGBA{235, 240, 255, 255}, fontScale)
			bw := it.c.W * 4
			bh := it.c.H * 4
			strokeNRGBARect(img, px-2, rowY+14, bw+4, bh+4, 2, color.NRGBA{210, 215, 225, 255})
			renderCanvasScaled(img, it.c, pal3, px, rowY+16, 4, false)
			stepW := max(bw+6, measureTextWidth(it.label, fontScale))
			px += stepW + 22
			if bh+18 > maxH {
				maxH = bh + 18
			}
		}
		return rowY + maxH + 14
	}
	y = drawPropsRow(propsRow1, y)
	y = drawPropsRow(propsRow2, y)

	// --- Section 4: HUD Contrast Test Bar (320x48 @ 2x = 640x96) ---
	drawPixelText(img, marginX, y, "4. WINDOW HUD CONTRAST TEST OVER BIOME SKY (PAL0) & TERRAIN (PAL3)", color.NRGBA{160, 225, 255, 255}, fontScale)
	y += 18
	hx, hy := marginX, y
	strokeNRGBARect(img, hx-2, hy-2, 640+4, 96+4, 2, color.NRGBA{210, 215, 225, 255})

	// Upper 24 native px (48 output px): 3-row Window HUD bar using Pal 3 locked indices 11, 12, 1, 10.
	cInk := RGB333ToNRGBA(pal3[1])
	cWhite := RGB333ToNRGBA(pal3[10])
	cPastel := RGB333ToNRGBA(pal3[11])
	cBorder := RGB333ToNRGBA(pal3[12])

	fillNRGBARect(img, hx, hy, 640, 32, cPastel)
	fillNRGBARect(img, hx, hy+32, 640, 16, cBorder)
	fillNRGBARect(img, hx, hy+32, 640, 2, cWhite)
	fillNRGBARect(img, hx, hy+46, 640, 2, cInk)

	// Sample Pal 2 HUD Hearts (3), Star, and Chime icons on Pal 2 [5] pastel backing.
	p2 := PalToNRGBA(Pal2Universal)
	drawMiniHeart := func(ox, oy int) {
		fillNRGBARect(img, ox, oy, 16, 16, p2[5])
		// Crisp 8x8 heart silhouette scaled 2x.
		rows := [8]string{
			"........",
			".11..11.",
			"1B911991",
			"199999A1",
			"19999AA1",
			".199AA1.",
			"..1AA1..",
			"...11...",
		}
		for ry, rs := range rows {
			for rx, ch := range rs {
				var col color.NRGBA
				switch ch {
				case '1':
					col = p2[1]
				case '9':
					col = p2[9]
				case 'A':
					col = p2[10]
				case 'B':
					col = p2[11]
				default:
					continue
				}
				fillNRGBARect(img, ox+rx*2, oy+ry*2, 2, 2, col)
			}
		}
	}
	drawMiniHeart(hx+16, hy+8)
	drawMiniHeart(hx+36, hy+8)
	drawMiniHeart(hx+56, hy+8)

	// Sample Pal 2 Star icon.
	drawMiniStar := func(ox, oy int) {
		fillNRGBARect(img, ox, oy, 16, 16, p2[5])
		rows := [8]string{
			"...11...",
			"..1661..",
			"11646611",
			"16666761",
			".166771.",
			".167171.",
			"161..171",
			"11....11",
		}
		for ry, rs := range rows {
			for rx, ch := range rs {
				var col color.NRGBA
				switch ch {
				case '1':
					col = p2[1]
				case '4':
					col = p2[4]
				case '6':
					col = p2[6]
				case '7':
					col = p2[7]
				default:
					continue
				}
				fillNRGBARect(img, ox+rx*2, oy+ry*2, 2, 2, col)
			}
		}
	}
	drawMiniStar(hx+96, hy+8)

	// Sample Pal 2 Star Chime icon.
	drawMiniStar(hx+576, hy+8)
	fillNRGBARect(img, hx+580, hy+12, 8, 8, p2[14])

	// Outlined HUD text: "ST N  GIRL  00/25"
	drawOutlinedPixelText(img, hx+124, hy+10, "00/25   ST N   GIRL   CHIME", cWhite, cInk, 2)

	// Lower 24 native px (48 output px): left 160px = biome Pal 0 sky, right 160px = biome Pal 3 terrain over sky.
	skySlice := planeB.Crop(0, 0, 160, 24)
	renderCanvasScaled(img, skySlice, pal0, hx, hy+48, 2, true)
	terrainSlice := NewCanvas(160, 24)
	terrainSlice.BlitOpaque(ground2x.Crop(0, 0, 160, 24), 0, 0)
	// Fill transparent pixels of terrainSlice with pal0 sky beneath.
	renderCanvasScaled(img, planeB.Crop(0, 0, 160, 24), pal0, hx+320, hy+48, 2, true)
	pal3RGBA := PalToNRGBA(pal3)
	for ty := 0; ty < 24; ty++ {
		for tx := 0; tx < 160; tx++ {
			if idx := terrainSlice.Get(tx, ty); idx != 0 {
				fillNRGBARect(img, hx+320+tx*2, hy+48+ty*2, 2, 2, pal3RGBA[idx])
			}
		}
	}

	return img
}

// SavePNG writes img as a PNG file, creating parent directories if needed.
func SavePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create output directory for %s: %w", path, err)
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		return errors.Join(fmt.Errorf("encode png %s: %w", path, err), f.Close())
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}
