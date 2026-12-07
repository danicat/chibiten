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
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

type frameScaleMetrics struct {
	minX, maxX int
	minY, maxY int
	totalW     int
	totalH     int
	bodyTopY   int
	bodyH      int // Cat-Girl: excluding halo; Pure Cat: fur/head/paws excluding halo & wings
	headTopY   int
	headBotY   int
	headH      int // Cat-Girl: hair crown (at face center) to chin; Pure Cat/Comp: ear-tip to eye/head base
	faceH      int
	eyeCX      float64
	eyeCY      float64
	hasEyes    bool
}

type bankAuditSummary struct {
	bankName      string
	minExtB       int
	maxExtB       int
	minOpaqueKeep float64
	avgOpaqueKeep float64
	minCanvasKeep float64
	metrics       []frameScaleMetrics
}

// measureCellFaceCentroid computes the exact source-space face centroid (cx, cy) from
// peach skin + chartreuse eye pixels (quantized indices 5..9, strictly excluding halo/wings)
// inside the upper-middle head band of a sliced Paprika Cat-Girl cell. Using the full ~2,000px
// face area makes sub-pixel anchoring immune to 1px iris/eyelash rasterization variance.
func measureCellFaceCentroid(cell slicedCell) (cx, cy float64, ok bool) {
	if cell.empty || cell.img == nil {
		return 0, 0, false
	}
	bh := cell.maxY - cell.minY + 1
	yStart := cell.minY + (bh*18)/100
	yEnd := cell.minY + (bh*54)/100
	sumX, sumY, cnt := 0.0, 0.0, 0
	for y := yStart; y <= yEnd; y++ {
		for x := cell.minX; x <= cell.maxX; x++ {
			px := cell.img.NRGBAAt(x, y)
			if px.A < 128 {
				continue
			}
			idx := quantizePixel(px, bakeart.Pal1Paprika, false)
			if idx >= 5 && idx <= 9 {
				sumX += float64(x)
				sumY += float64(y)
				cnt++
			}
		}
	}
	if cnt < 20 {
		return 0, 0, false
	}
	return sumX / float64(cnt), sumY / float64(cnt), true
}

// measureFrameMetrics measures exact pixel height, body height, head height, and eye centroid.
func measureFrameMetrics(c *bakeart.Canvas, bank string) frameScaleMetrics {
	m := frameScaleMetrics{
		minX: c.W, maxX: -1,
		minY: c.H, maxY: -1,
		bodyTopY: c.H,
		headTopY: c.H,
		headBotY: -1,
	}

	isGirl := strings.HasPrefix(bank, "GIRL")
	isCat := strings.HasPrefix(bank, "CAT") || strings.HasPrefix(bank, "CARRY")
	isShoyu := bank == "SHOYU"
	isSophie := bank == "SOPHIE"

	bodyMaxY := -1
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			v := c.Get(x, y)
			if v == 0 {
				continue
			}
			if x < m.minX {
				m.minX = x
			}
			if x > m.maxX {
				m.maxX = x
			}
			if y < m.minY {
				m.minY = y
			}
			if y > m.maxY {
				m.maxY = y
			}

			isBody := true
			if isGirl && (v == 14 || v == 15) {
				isBody = false
			}
			if isCat && (v == 14 || v == 15 || v == 10 || v == 11 || v == 12 || v == 13) {
				// Exclude golden halo (14/15) and white/sky wings & paper ball (10..13) for true cat fur height.
				isBody = false
			}
			if isBody {
				if y < m.bodyTopY {
					m.bodyTopY = y
				}
				if y > bodyMaxY {
					bodyMaxY = y
				}
			}
		}
	}
	if m.maxX >= m.minX {
		m.totalW = m.maxX - m.minX + 1
		m.totalH = m.maxY - m.minY + 1
	}
	if bodyMaxY >= m.bodyTopY {
		m.bodyH = bodyMaxY - m.bodyTopY + 1
	}

	if isGirl {
		face, ok := findGirlFaceBox(c)
		if ok {
			m.faceH = face.h()
			m.headBotY = face.maxY
			// Measure hair crown top directly above the central columns of the face (between the two ears).
			faceCX := (face.minX + face.maxX) / 2
			crownY := face.minY
			for y := 0; y < face.minY; y++ {
				hasHair := false
				for x := faceCX - 2; x <= faceCX+2; x++ {
					v := c.Get(x, y)
					if v == 1 || v == 2 || v == 3 || v == 4 {
						hasHair = true
						break
					}
				}
				if hasHair {
					crownY = y
					break
				}
			}
			m.headTopY = crownY
			m.headH = m.headBotY - m.headTopY + 1

			// Eye centroid inside face box (chartreuse 8/9).
			sumX, sumY, cnt := 0.0, 0.0, 0
			for y := face.minY; y <= face.maxY; y++ {
				for x := face.minX; x <= face.maxX; x++ {
					v := c.Get(x, y)
					if v == 8 || v == 9 {
						sumX += float64(x)
						sumY += float64(y)
						cnt++
					}
				}
			}
			if cnt > 0 {
				m.eyeCX = sumX / float64(cnt)
				m.eyeCY = sumY / float64(cnt)
				m.hasEyes = true
			} else {
				m.eyeCX = float64(face.minX+face.maxX) / 2.0
				m.eyeCY = float64(face.minY) + float64(face.h())*0.45
			}
		}
		return m
	}

	// Pure Cat / Shoyu / Sophie eye centroid and head height (ear-tip to lower cheek/eye).
	isEyePx := func(v uint8) bool {
		if isCat {
			return v == 8 || v == 9
		}
		if isShoyu {
			return v == 6 || v == 7
		}
		if isSophie {
			return v == 12 || v == 13
		}
		return false
	}

	sumX, sumY, cnt := 0.0, 0.0, 0
	eyeMinY, eyeMaxY := c.H, -1
	eyeMinX, eyeMaxX := c.W, -1
	for y := 0; y < c.H; y++ {
		// For Shoyu, avoid counting gold bell below head (bell is lower than y=14).
		if isShoyu && y > 15 {
			continue
		}
		for x := 0; x < c.W; x++ {
			if isEyePx(c.Get(x, y)) {
				sumX += float64(x)
				sumY += float64(y)
				cnt++
				if y < eyeMinY {
					eyeMinY = y
				}
				if y > eyeMaxY {
					eyeMaxY = y
				}
				if x < eyeMinX {
					eyeMinX = x
				}
				if x > eyeMaxX {
					eyeMaxX = x
				}
			}
		}
	}
	if cnt > 0 {
		m.eyeCX = sumX / float64(cnt)
		m.eyeCY = sumY / float64(cnt)
		m.hasEyes = true
		// Head top = highest fur/ear pixel in head horizontal span [eyeMinX-5 .. eyeMaxX+5].
		hx0 := max(0, eyeMinX-5)
		hx1 := min(c.W-1, eyeMaxX+5)
		topY := eyeMinY
		for y := 0; y < eyeMinY; y++ {
			found := false
			for x := hx0; x <= hx1; x++ {
				v := c.Get(x, y)
				if v == 1 || v == 2 || v == 3 || v == 4 {
					found = true
					break
				}
			}
			if found {
				topY = y
				break
			}
		}
		m.headTopY = topY
		m.headBotY = eyeMaxY + 3
		m.headH = m.headBotY - m.headTopY + 1
	} else {
		m.headTopY = m.bodyTopY
		m.headBotY = m.bodyTopY + m.bodyH/2
		m.headH = m.headBotY - m.headTopY + 1
	}

	return m
}

// printBankScaleTable prints a clean summary table of rendered height, body height, head height,
// eye centroid, ExtB%, and OpqKeep% across all 16 cast banks, plus exact GIRL JUMP F0..F7 head locks.
func printBankScaleTable(summaries []bankAuditSummary) {
	fmt.Println("\n==================== V6 PER-BANK SCALE & CONTINUITY AUDIT ====================")
	fmt.Printf("%-10s | %-9s | %-9s | %-9s | %-15s | %-7s | %-8s\n",
		"BANK", "TOT H(px)", "FUR/BD H", "HEAD H", "F0 EYE (cx,cy)", "ExtB%", "OpqKeep")
	fmt.Println("-----------+-----------+-----------+-----------+-----------------+---------+---------")
	for _, s := range summaries {
		minH, maxH := 999, 0
		minBH, maxBH := 999, 0
		minHH, maxHH := 999, 0
		for _, m := range s.metrics {
			if m.totalH < minH {
				minH = m.totalH
			}
			if m.totalH > maxH {
				maxH = m.totalH
			}
			if m.bodyH < minBH {
				minBH = m.bodyH
			}
			if m.bodyH > maxBH {
				maxBH = m.bodyH
			}
			if m.headH < minHH {
				minHH = m.headH
			}
			if m.headH > maxHH {
				maxHH = m.headH
			}
		}
		f0 := s.metrics[0]
		fmt.Printf("%-10s | %2d..%2d(%2d) | %2d..%2d(%2d) | %2d..%2d(%2d) | (%5.1f, %5.1f)  | %2d..%2d%% | %5.1f%%\n",
			s.bankName,
			minH, maxH, f0.totalH,
			minBH, maxBH, f0.bodyH,
			minHH, maxHH, f0.headH,
			f0.eyeCX, f0.eyeCY,
			s.minExtB, s.maxExtB, s.minOpaqueKeep)
	}

	// Detailed GIRL JUMP F0..F7 eye-anchor verification
	for _, s := range summaries {
		if s.bankName != "GIRL JUMP" {
			continue
		}
		fmt.Println("\n--- GIRL JUMP F0..F7 HEAD/EYE ANCHOR CHECK ---")
		minCX, maxCX := 999.0, -999.0
		minCY, maxCY := 999.0, -999.0
		for i, m := range s.metrics {
			tag := "ARC"
			if i >= 4 {
				tag = "FLY"
				if m.eyeCX < minCX {
					minCX = m.eyeCX
				}
				if m.eyeCX > maxCX {
					maxCX = m.eyeCX
				}
				if m.eyeCY < minCY {
					minCY = m.eyeCY
				}
				if m.eyeCY > maxCY {
					maxCY = m.eyeCY
				}
			}
			fmt.Printf("  GIRL JUMP F%d [%s] | W:%2d H:%2d BodyH:%2d HeadH:%2d FaceH:%2d | Y:%2d..%2d | Eye:(%5.2f, %5.2f)\n",
				i, tag, m.totalW, m.totalH, m.bodyH, m.headH, m.faceH, m.minY, m.maxY, m.eyeCX, m.eyeCY)
		}
		fmt.Printf("  ==> FLUTTER F4..F7 SPREAD: dX=%.2f px, dY=%.2f px (int X: %d..%d, int Y: %d..%d)\n",
			maxCX-minCX, maxCY-minCY,
			int(math.Round(minCX)), int(math.Round(maxCX)),
			int(math.Round(minCY)), int(math.Round(maxCY)))
	}
	fmt.Println("==============================================================================")
	fmt.Println()
}

// Local compact 3x5 bitmap pixel font for v6_consistency_audit.png labels.
var auditFont3x5 = map[rune][5]uint8{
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
	'(': {0b010, 0b100, 0b100, 0b100, 0b010},
	')': {0b010, 0b001, 0b001, 0b001, 0b010},
	'+': {0b000, 0b010, 0b111, 0b010, 0b000},
	',': {0b000, 0b000, 0b000, 0b010, 0b100},
	'=': {0b000, 0b111, 0b000, 0b111, 0b000},
	'&': {0b010, 0b101, 0b010, 0b101, 0b011},
	'%': {0b101, 0b001, 0b010, 0b100, 0b101},
}

func auditFillRect(img *image.NRGBA, x, y, w, h int, col color.NRGBA) {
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

func auditBlendRect(img *image.NRGBA, x, y, w, h int, col color.NRGBA) {
	b := img.Bounds()
	x0 := max(x, b.Min.X)
	y0 := max(y, b.Min.Y)
	x1 := min(x+w, b.Max.X)
	y1 := min(y+h, b.Max.Y)
	a := int(col.A)
	inv := 255 - a
	for yy := y0; yy < y1; yy++ {
		for xx := x0; xx < x1; xx++ {
			dst := img.NRGBAAt(xx, yy)
			r := uint8((int(col.R)*a + int(dst.R)*inv) / 255)
			g := uint8((int(col.G)*a + int(dst.G)*inv) / 255)
			bl := uint8((int(col.B)*a + int(dst.B)*inv) / 255)
			img.SetNRGBA(xx, yy, color.NRGBA{R: r, G: g, B: bl, A: 255})
		}
	}
}

func auditDrawText(img *image.NRGBA, x, y int, text string, col color.NRGBA, scale int) {
	upper := strings.ToUpper(text)
	cx := x
	for _, r := range upper {
		g, ok := auditFont3x5[r]
		if !ok {
			g = auditFont3x5[' ']
		}
		for row := 0; row < 5; row++ {
			bits := g[row]
			for c := 0; c < 3; c++ {
				if (bits>>(2-c))&1 != 0 {
					auditFillRect(img, cx+c*scale, y+row*scale, scale, scale, col)
				}
			}
		}
		cx += 4 * scale
	}
}

type auditStripItem struct {
	label  string
	bank   string
	canvas *bakeart.Canvas
	pal    [16][3]uint8
	metric frameScaleMetrics
	isFly  bool
}

// renderConsistencyAuditSheet renders a crystal-clear 4x side-by-side scale & head-stability
// audit strip on dark checkerboard background with Stage-1 grass baseline and pixel guide lines.
func renderConsistencyAuditSheet(banks []bankSpec, grassCanvas *bakeart.Canvas) *image.NRGBA {
	bankByLabel := make(map[string]*bankSpec, len(banks))
	for i := range banks {
		bankByLabel[banks[i].labelPref] = &banks[i]
	}

	makeItem := func(displayLabel, bankLabel string, fIdx int, isFly bool) auditStripItem {
		b := bankByLabel[bankLabel]
		c := b.frames[fIdx]
		return auditStripItem{
			label:  displayLabel,
			bank:   bankLabel,
			canvas: c,
			pal:    b.pal,
			metric: measureFrameMetrics(c, bankLabel),
			isFly:  isFly,
		}
	}

	// Row 1: Pure Cat + Companions on ONE shared grass ground line
	row1 := []auditStripItem{
		makeItem("CAT IDLE F0", "CAT IDLE", 0, false),
		makeItem("CAT IDLE F4", "CAT IDLE", 4, false),
		makeItem("CAT RUN F0", "CAT RUN", 0, false),
		makeItem("CAT RUN F4", "CAT RUN", 4, false),
		makeItem("CARRY IDL F0", "CARRY IDL", 0, false),
		makeItem("CARRY RUN F0", "CARRY RUN", 0, false),
		makeItem("CAT JUMP F1", "CAT JUMP", 1, false),
		makeItem("CAT ATK F2", "CAT ATK", 2, false),
		makeItem("SHOYU F0", "SHOYU", 0, false),
		makeItem("SOPHIE F0", "SOPHIE", 0, false),
	}

	// Row 2: All 7 Cat-Girl banks + Jump Arc F0..F2 + Flutter-Glide Loop F4..F7
	row2 := []auditStripItem{
		makeItem("GIRL IDLE F0", "GIRL IDLE", 0, false),
		makeItem("GIRL RUN F0", "GIRL RUN", 0, false),
		makeItem("GIRL ATK F2", "GIRL ATK", 2, false),
		makeItem("GIRL HPY F0", "GIRL HPY", 0, false),
		makeItem("GIRL WOAH F0", "GIRL WOAH", 0, false),
		makeItem("GIRL HURT F0", "GIRL HURT", 0, false),
		makeItem("GIRL JMP F0", "GIRL JUMP", 0, false),
		makeItem("GIRL JMP F1", "GIRL JUMP", 1, false),
		makeItem("GIRL JMP F2", "GIRL JUMP", 2, false),
		makeItem("GIRL FLY F4", "GIRL JUMP", 4, true),
		makeItem("GIRL FLY F5", "GIRL JUMP", 5, true),
		makeItem("GIRL FLY F6", "GIRL JUMP", 6, true),
		makeItem("GIRL FLY F7", "GIRL JUMP", 7, true),
	}

	const (
		scale     = 4
		marginX   = 24
		marginY   = 20
		slotGap   = 10
		grassNatH = 8
		titleH    = 34
		subTitleH = 22
		labelH    = 16
		footerH   = 30
		rowGap    = 34
		row1NatH  = 48
		row2NatH  = 64
	)

	calcRowWidth := func(items []auditStripItem) int {
		w := marginX * 2
		for i, it := range items {
			w += it.canvas.W * scale
			if i+1 < len(items) {
				w += slotGap
			}
		}
		return w
	}

	totalW := max(calcRowWidth(row1), calcRowWidth(row2))
	row1BoxH := (row1NatH + grassNatH) * scale
	row2BoxH := (row2NatH + grassNatH) * scale
	totalH := marginY*2 + titleH +
		subTitleH + labelH + row1BoxH + footerH + rowGap +
		subTitleH + labelH + row2BoxH + footerH

	img := image.NewNRGBA(image.Rect(0, 0, totalW, totalH))
	bgCol := color.NRGBA{R: 0x16, G: 0x18, B: 0x22, A: 0xFF}
	auditFillRect(img, 0, 0, totalW, totalH, bgCol)

	// Title
	auditDrawText(img, marginX, marginY, "CHIBI TENSHI V6 - CROSS-BANK SCALE & 0PX FLUTTER CONSISTENCY AUDIT (4X)", color.NRGBA{R: 0xFF, G: 0xF0, B: 0x90, A: 0xFF}, 3)

	// Helper to render one horizontal comparison row on shared grass ground
	drawRow := func(startY int, subtitle string, items []auditStripItem, natH int, refHeadTopY, refEyeY, refChinY int, drawFlyGuides bool) {
		auditDrawText(img, marginX, startY, subtitle, color.NRGBA{R: 0x90, G: 0xE0, B: 0xFF, A: 0xFF}, 2)
		lblY := startY + subTitleH
		stripY := lblY + labelH
		groundY := stripY + natH*scale

		// Draw dark subtle checkerboard backdrop across the entire row strip
		stripX0 := marginX
		stripX1 := calcRowWidth(items) - marginX
		chkA := color.NRGBA{R: 0x23, G: 0x26, B: 0x34, A: 0xFF}
		chkB := color.NRGBA{R: 0x1B, G: 0x1E, B: 0x2A, A: 0xFF}
		for ny := 0; ny < natH; ny++ {
			for nx := 0; nx < (stripX1-stripX0)/scale+1; nx++ {
				col := chkA
				if (nx+ny)&1 == 1 {
					col = chkB
				}
				x0 := stripX0 + nx*scale
				w := min(scale, stripX1-x0)
				if w > 0 {
					auditFillRect(img, x0, stripY+ny*scale, w, scale, col)
				}
			}
		}

		// Render Stage-1 organic meadow grass strip directly below the shared ground baseline!
		grassPal := bakeart.PalToNRGBA(bakeart.Stage1Pal3)
		grassFallbackTop := color.NRGBA{R: 0x48, G: 0xC8, B: 0x48, A: 0xFF}
		grassFallbackBot := color.NRGBA{R: 0x28, G: 0x88, B: 0x38, A: 0xFF}
		for gy := 0; gy < grassNatH; gy++ {
			for gx := 0; gx < (stripX1-stripX0)/scale+1; gx++ {
				var col color.NRGBA
				if grassCanvas != nil {
					idx := grassCanvas.Get(gx%grassCanvas.W, gy%grassCanvas.H)
					if idx != 0 {
						col = grassPal[idx]
					} else if gy < 3 {
						col = grassFallbackTop
					} else {
						col = grassFallbackBot
					}
				} else if gy < 3 {
					col = grassFallbackTop
				} else {
					col = grassFallbackBot
				}
				x0 := stripX0 + gx*scale
				w := min(scale, stripX1-x0)
				if w > 0 {
					auditFillRect(img, x0, groundY+gy*scale, w, scale, col)
				}
			}
		}

		// Draw each sprite bottom-aligned to groundY!
		curX := stripX0
		flyStartX := -1
		flyEndX := -1
		flyEyeY := -1
		for idx, it := range items {
			slotW := it.canvas.W * scale
			// Align bottom of sprite canvas (y = it.canvas.H - 1) directly on top of grass (groundY).
			spY := groundY - it.canvas.H*scale
			palRGBA := bakeart.PalToNRGBA(it.pal)

			// Subtle vertical cell divider
			if idx > 0 {
				auditBlendRect(img, curX-slotGap/2, stripY, 2, (natH+grassNatH)*scale, color.NRGBA{R: 0x80, G: 0x90, B: 0xB0, A: 0x44})
			}

			// Highlight flutter-glide cells slightly
			if it.isFly {
				if flyStartX < 0 {
					flyStartX = curX
					flyEyeY = int(math.Round(it.metric.eyeCY))
				}
				flyEndX = curX + slotW
				auditBlendRect(img, curX, stripY, slotW, natH*scale, color.NRGBA{R: 0x50, G: 0xC0, B: 0xFF, A: 0x18})
			}

			// Blit sprite pixels at 4x
			for y := 0; y < it.canvas.H; y++ {
				for x := 0; x < it.canvas.W; x++ {
					v := it.canvas.Get(x, y)
					if v != 0 {
						auditFillRect(img, curX+x*scale, spY+y*scale, scale, scale, palRGBA[v])
					}
				}
			}

			// For flutter frames, draw a crisp vertical hairline at eyeCX so 0px X jitter is obvious!
			if drawFlyGuides && it.isFly {
				exPx := curX + int(math.Round(it.metric.eyeCX))*scale + scale/2
				auditBlendRect(img, exPx, stripY, 2, natH*scale, color.NRGBA{R: 0xFF, G: 0xFF, B: 0x40, A: 0x88})
			}

			// Label above cell
			lblCol := color.NRGBA{R: 0xE8, G: 0xEE, B: 0xFF, A: 0xFF}
			if it.isFly {
				lblCol = color.NRGBA{R: 0x88, G: 0xFF, B: 0xA0, A: 0xFF}
			}
			auditDrawText(img, curX+4, lblY, it.label, lblCol, 2)

			// Metrics footer below grass
			fy := groundY + grassNatH*scale + 6
			line1 := fmt.Sprintf("H:%d BD:%d HD:%d", it.metric.totalH, it.metric.bodyH, it.metric.headH)
			line2 := fmt.Sprintf("EYE:%.1f,%.1f", it.metric.eyeCX, it.metric.eyeCY)
			auditDrawText(img, curX+2, fy, line1, color.NRGBA{R: 0xB8, G: 0xC8, B: 0xE0, A: 0xFF}, 2)
			auditDrawText(img, curX+2, fy+13, line2, color.NRGBA{R: 0x90, G: 0xE8, B: 0x90, A: 0xFF}, 2)

			curX += slotW + slotGap
		}

		// Shared horizontal reference guide lines spanning the entire strip!
		if refHeadTopY >= 0 {
			gy := stripY + refHeadTopY*scale
			auditBlendRect(img, stripX0, gy, stripX1-stripX0, 2, color.NRGBA{R: 0x00, G: 0xF0, B: 0xFF, A: 0xCC})
		}
		if refEyeY >= 0 {
			gy := stripY + refEyeY*scale + scale/2
			auditBlendRect(img, stripX0, gy, stripX1-stripX0, 2, color.NRGBA{R: 0xFF, G: 0xE0, B: 0x30, A: 0xAA})
		}
		if refChinY >= 0 {
			gy := stripY + refChinY*scale + scale - 1
			auditBlendRect(img, stripX0, gy, stripX1-stripX0, 2, color.NRGBA{R: 0xFF, G: 0x70, B: 0xB0, A: 0x99})
		}
		if drawFlyGuides && flyStartX >= 0 && flyEyeY >= 0 {
			gy := stripY + flyEyeY*scale + scale/2
			auditBlendRect(img, flyStartX, gy, flyEndX-flyStartX, 2, color.NRGBA{R: 0x60, G: 0xFF, B: 0x60, A: 0xDD})
		}
		// Crisp white-green ground contact line right at groundY
		auditBlendRect(img, stripX0, groundY-1, stripX1-stripX0, 2, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xAA})
	}

	// Row 1 reference: CAT RUN F0 ear/head top and eye Y (in 48px coordinate space)
	catRunRef := row1[2].metric
	row1StartY := marginY + titleH
	drawRow(row1StartY,
		"ROW 1: PURE CAT (ALL 7 BANKS LOCKED TO CAT RUN KITTEN SCALE) + SHOYU & SOPHIE ON SHARED GRASS GROUND | CYAN=CAT RUN EAR TOP, YELLOW=EYE Y",
		row1, row1NatH, catRunRef.headTopY, int(math.Round(catRunRef.eyeCY)), -1, false)

	// Row 2 reference: GIRL IDLE F0 hair crown top, eye Y, chin Y (in 64px coordinate space)
	girlIdleRef := row2[0].metric
	row2StartY := row1StartY + subTitleH + labelH + row1BoxH + footerH + rowGap
	drawRow(row2StartY,
		"ROW 2: CAT-GIRL (ALL 7 BANKS LOCKED TO GIRL IDLE HEAD SCALE) + FLUTTER F4..F7 0PX HEAD LOCK | CYAN=CROWN, YELLOW=EYE, PINK=CHIN, LIME=FLY LOCK",
		row2, row2NatH, girlIdleRef.headTopY, int(math.Round(girlIdleRef.eyeCY)), girlIdleRef.headBotY, true)

	return img
}
