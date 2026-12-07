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
	_ "image/png"
	"math"
	"os"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

type slicedCell struct {
	img          *image.NRGBA
	minX, minY   int
	maxX, maxY   int
	cellH        int
	rowMaxBottom int
	airborne     bool
	empty        bool
	bank         string
	frameIdx     int
	sheetScale   float64 // relative scale multiplier to normalize different sheet resolutions/row counts
	useEyeAnchor bool    // when true, sample directly anchored so (anchorSrcX, anchorSrcY) lands on (anchorDstX, anchorDstY)
	anchorSrcX   float64
	anchorSrcY   float64
	anchorDstX   float64
	anchorDstY   float64
}

type sheetSpec struct {
	path     string
	cols     int
	rows     int
	bank     string
	airborne bool
	isPal2   bool
}

type downsampleOpts struct {
	eyeColors   []uint8
	isPal2      bool
	targetScale float64 // base uniform scale; if <= 0 computed from reference cells
}

func loadPNGNRGBA(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(x, y, color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)))
		}
	}
	return dst, nil
}

// isMagentaChroma detects the solid #FF00FF chroma-key background (allowing slight compression/AA tolerance).
func isMagentaChroma(c color.NRGBA) bool {
	if c.A < 32 {
		return true
	}
	r, g, b := int(c.R), int(c.G), int(c.B)
	return r >= 165 && b >= 165 && g <= 105 && (r-g) >= 85 && (b-g) >= 85
}

// isMagentaFringe detects 1-2px anti-aliased pinkish/purple chroma halo pixels along the sprite boundary.
func isMagentaFringe(c color.NRGBA, isPal2 bool) bool {
	if c.A < 128 {
		return true
	}
	r, g, b := int(c.R), int(c.G), int(c.B)
	if isPal2 {
		// Sophie's pink bow has R > B > G with R-B >= 45; pure magenta fringe has R ~= B >> G.
		diffRB := r - b
		if diffRB < 0 {
			diffRB = -diffRB
		}
		return r > g+45 && b > g+45 && diffRB <= 45
	}
	// Pal1Paprika has zero magenta/violet anywhere (blush/peach always has R >= G >= B).
	return r > g+22 && b > g+22 && (r+b)/2-g >= 30
}

// findValley locates the center of the widest zero-opaque run (or lowest-count pixel) in [lo, hi].
func findValley(counts []int, lo, hi int) (pos int, minVal int) {
	if lo < 0 {
		lo = 0
	}
	if hi >= len(counts) {
		hi = len(counts) - 1
	}
	if lo > hi {
		return lo, 0
	}

	minVal = counts[lo]
	for i := lo; i <= hi; i++ {
		if counts[i] < minVal {
			minVal = counts[i]
		}
	}

	bestStart, bestLen := lo, 0
	curStart, curLen := -1, 0
	for i := lo; i <= hi; i++ {
		if counts[i] == minVal {
			if curStart < 0 {
				curStart = i
				curLen = 1
			} else {
				curLen++
			}
			if curLen > bestLen {
				bestStart = curStart
				bestLen = curLen
			}
		} else {
			curStart = -1
			curLen = 0
		}
	}
	return bestStart + bestLen/2, minVal
}

// sliceSpriteSheet extracts cols*rows frames from a 2K magenta-chroma sheet using adaptive
// projection-valley slicing so hair spikes, wings, and tails are NEVER clipped by fixed grid walls.
func sliceSpriteSheet(spec sheetSpec) ([]slicedCell, error) {
	img, err := loadPNGNRGBA(spec.path)
	if err != nil {
		return nil, err
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()

	// 1. Find adaptive horizontal row split valleys.
	rowOpaque := make([]int, h)
	for y := 0; y < h; y++ {
		cnt := 0
		for x := 0; x < w; x++ {
			if !isMagentaChroma(img.NRGBAAt(x, y)) {
				cnt++
			}
		}
		rowOpaque[y] = cnt
	}

	ySplits := make([]int, spec.rows+1)
	ySplits[0] = 0
	ySplits[spec.rows] = h
	for r := 1; r < spec.rows; r++ {
		nom := (r * h) / spec.rows
		win := (h / spec.rows) / 5
		pos, mv := findValley(rowOpaque, nom-win, nom+win)
		if mv > 0 {
			return nil, fmt.Errorf("%s: horizontal split %d hit %d opaque px at y=%d", spec.path, r, mv, pos)
		}
		ySplits[r] = pos
	}

	cells := make([]slicedCell, 0, spec.cols*spec.rows)

	// 2. Within each row band, find adaptive vertical column split valleys.
	for r := 0; r < spec.rows; r++ {
		y0, y1 := ySplits[r], ySplits[r+1]
		colOpaque := make([]int, w)
		for x := 0; x < w; x++ {
			cnt := 0
			for y := y0; y < y1; y++ {
				if !isMagentaChroma(img.NRGBAAt(x, y)) {
					cnt++
				}
			}
			colOpaque[x] = cnt
		}

		xSplits := make([]int, spec.cols+1)
		xSplits[0] = 0
		xSplits[spec.cols] = w
		for c := 1; c < spec.cols; c++ {
			nom := (c * w) / spec.cols
			win := (w / spec.cols) / 4
			pos, mv := findValley(colOpaque, nom-win, nom+win)
			if mv > 0 {
				return nil, fmt.Errorf("%s: row %d vertical split %d hit %d opaque px at x=%d", spec.path, r, c, mv, pos)
			}
			xSplits[c] = pos
		}

		rowStartIdx := len(cells)
		rowMaxBot := 0

		for c := 0; c < spec.cols; c++ {
			x0, x1 := xSplits[c], xSplits[c+1]
			cw, ch := x1-x0, y1-y0
			sub := image.NewNRGBA(image.Rect(0, 0, cw, ch))
			for y := 0; y < ch; y++ {
				for x := 0; x < cw; x++ {
					sub.SetNRGBA(x, y, img.NRGBAAt(x0+x, y0+y))
				}
			}

			floodRemoveMagenta(sub)
			despillExteriorFringe(sub, spec.isPal2, 2)
			minArea := (cw * ch) / 1500
			if minArea < 40 {
				minArea = 40
			}
			if minArea > 350 {
				minArea = 350
			}
			filterSmall2KComponents(sub, minArea)

			minX, minY, maxX, maxY := cw, ch, -1, -1
			for y := 0; y < ch; y++ {
				for x := 0; x < cw; x++ {
					if sub.NRGBAAt(x, y).A >= 128 {
						if x < minX {
							minX = x
						}
						if x > maxX {
							maxX = x
						}
						if y < minY {
							minY = y
						}
						if y > maxY {
							maxY = y
						}
					}
				}
			}

			if maxX >= minX && maxY > rowMaxBot {
				rowMaxBot = maxY
			}

			cells = append(cells, slicedCell{
				img:        sub,
				minX:       minX,
				minY:       minY,
				maxX:       maxX,
				maxY:       maxY,
				cellH:      ch,
				airborne:   spec.airborne,
				empty:      maxX < minX,
				bank:       spec.bank,
				frameIdx:   len(cells),
				sheetScale: 1.0,
			})
		}

		for i := rowStartIdx; i < len(cells); i++ {
			cells[i].rowMaxBottom = rowMaxBot
		}
	}

	return cells, nil
}

// normalizeSheetScale scales a sheet's relative sheetScale so its reference frames match
// targetRefH (e.g. aligning a 1-row sheet or higher-res sheet to the canonical idle height).
func normalizeSheetScale(cells []slicedCell, refIndices []int, targetRefH float64) {
	if len(refIndices) == 0 || targetRefH <= 0 {
		return
	}
	sumH := 0.0
	cnt := 0
	for _, idx := range refIndices {
		if idx >= 0 && idx < len(cells) && !cells[idx].empty {
			sumH += float64(cells[idx].maxY - cells[idx].minY + 1)
			cnt++
		}
	}
	if cnt == 0 {
		return
	}
	avgH := sumH / float64(cnt)
	mult := targetRefH / avgH
	for i := range cells {
		cells[i].sheetScale = mult
	}
}

func avgCellHeight(cells []slicedCell, indices []int) float64 {
	sum := 0.0
	cnt := 0
	for _, idx := range indices {
		if idx >= 0 && idx < len(cells) && !cells[idx].empty {
			sum += float64(cells[idx].maxY - cells[idx].minY + 1)
			cnt++
		}
	}
	if cnt == 0 {
		return 0
	}
	return sum / float64(cnt)
}

func floodRemoveMagenta(img *image.NRGBA) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	visited := make([]bool, w*h)
	queue := make([][2]int, 0, w*2+h*2)

	tryEnq := func(x, y int) {
		if x < 0 || y < 0 || x >= w || y >= h {
			return
		}
		idx := y*w + x
		if visited[idx] {
			return
		}
		if !isMagentaChroma(img.NRGBAAt(x, y)) {
			return
		}
		visited[idx] = true
		queue = append(queue, [2]int{x, y})
	}

	for x := 0; x < w; x++ {
		tryEnq(x, 0)
		tryEnq(x, h-1)
	}
	for y := 0; y < h; y++ {
		tryEnq(0, y)
		tryEnq(w-1, y)
	}

	for head := 0; head < len(queue); head++ {
		p := queue[head]
		img.SetNRGBA(p[0], p[1], color.NRGBA{0, 0, 0, 0})
		tryEnq(p[0]-1, p[1])
		tryEnq(p[0]+1, p[1])
		tryEnq(p[0], p[1]-1)
		tryEnq(p[0], p[1]+1)
	}

	// Remove enclosed interior magenta pockets (halo interior, between legs, under curved tail).
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			if c.A >= 128 && isMagentaChroma(c) {
				img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 0})
			}
		}
	}
}

func despillExteriorFringe(img *image.NRGBA, isPal2 bool, passes int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	dirs := [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	for pass := 0; pass < passes; pass++ {
		var toClear [][2]int
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c := img.NRGBAAt(x, y)
				if c.A < 128 {
					continue
				}
				touchesTrans := false
				for _, d := range dirs {
					nx, ny := x+d[0], y+d[1]
					if nx < 0 || ny < 0 || nx >= w || ny >= h || img.NRGBAAt(nx, ny).A < 128 {
						touchesTrans = true
						break
					}
				}
				if touchesTrans && isMagentaFringe(c, isPal2) {
					toClear = append(toClear, [2]int{x, y})
				}
			}
		}
		for _, p := range toClear {
			img.SetNRGBA(p[0], p[1], color.NRGBA{0, 0, 0, 0})
		}
		if len(toClear) == 0 {
			break
		}
	}
}

func filterSmall2KComponents(img *image.NRGBA, minArea int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	visited := make([]bool, w*h)
	var queue [][2]int
	dirs := [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			if visited[idx] || img.NRGBAAt(x, y).A < 128 {
				continue
			}
			visited[idx] = true
			queue = queue[:0]
			queue = append(queue, [2]int{x, y})
			for head := 0; head < len(queue); head++ {
				p := queue[head]
				for _, d := range dirs {
					nx, ny := p[0]+d[0], p[1]+d[1]
					if nx < 0 || ny < 0 || nx >= w || ny >= h {
						continue
					}
					nidx := ny*w + nx
					if !visited[nidx] && img.NRGBAAt(nx, ny).A >= 128 {
						visited[nidx] = true
						queue = append(queue, [2]int{nx, ny})
					}
				}
			}
			if len(queue) < minArea {
				for _, p := range queue {
					img.SetNRGBA(p[0], p[1], color.NRGBA{0, 0, 0, 0})
				}
			}
		}
	}
}

// quantizePixel maps a 2K NRGBA pixel to the best Mega Drive palette index (1..15).
// Carefully separates warm golden halo (14/15) from yellow-green emerald eyes (8/9)
// and peach skin shadows (5/6/7), plus Shoyu amber eyes (6/7) from pink (11).
func quantizePixel(c color.NRGBA, pal [16][3]uint8, isPal2 bool) uint8 {
	r, g, b := int(c.R), int(c.G), int(c.B)
	maxCh := max(r, max(g, b))
	minCh := min(r, min(g, b))
	chroma := maxCh - minCh

	if !isPal2 {
		// 1. Crisp dark ink lineart -> index 1 ({0,0,1})
		if maxCh <= 42 && chroma <= 20 {
			return 1
		}
		// 2. Deep charcoal-indigo hair/fur -> index 2 ({1,1,2}) / 3 ({2,2,3})
		if maxCh <= 72 && chroma <= 26 {
			return 2
		}
		if maxCh <= 104 && chroma <= 32 {
			return 3
		}
		// 3. Bright golden halo (warm saturated yellow: R >= G, high R-B, low B) -> 14 / 15
		if r >= 195 && g >= 145 && b <= 155 && r >= g-2 && r-b >= 70 && g-b >= 45 {
			if r >= 230 && g >= 195 {
				return 14
			}
			return 15
		}
		// 4. Warm peach skin & skin shadow/blush (R > G >= B-12, moderate B >= 75) -> 5 / 6 / 7
		// Prevents chin/neck/wrist peach shadows from mis-mapping to gold-amber 15 ({6,4,0}).
		if r >= 140 && g >= 90 && b >= 65 && r > g+6 && r-b <= 115 && g-b <= 60 {
			if r >= 235 && g >= 190 && b >= 150 {
				return 5
			}
			if r >= 200 && g >= 145 && b >= 115 {
				return 6
			}
			return 7
		}
		// 5. Paprika's luminous yellow-green anime eyes (G clearly >= R-2 and G > B+35) -> 8 / 9
		if g >= 120 && g > b+35 && g >= r-2 {
			if g >= 195 {
				return 8
			}
			return 9
		}
	} else {
		// Pal2Universal (Shoyu & Sophie):
		if maxCh <= 42 && chroma <= 20 {
			return 1
		}
		if maxCh <= 76 && chroma <= 26 {
			return 2
		}
		if maxCh <= 114 && chroma <= 30 {
			return 3
		}
		// Warm bright cream/gold highlights on Shoyu's eyes & bell -> 6 (gold) or 4 (white), never 11 (pink).
		if r >= 210 && g >= 170 && r-b >= 35 && g-b >= 18 {
			if b >= 165 {
				return 4
			}
			return 6
		}
		// Shoyu's bright amber eyes & gold bell
		if r >= 170 && g >= 100 && b <= 110 && r-b >= 75 && g-b >= 20 {
			if g >= 185 {
				return 6
			}
			return 7
		}
		// Shoyu's vivid red collar (R >> G, R >> B, low B)
		if r >= 135 && r > g+45 && r > b+40 && b <= 120 {
			if r >= 180 {
				return 9
			}
			return 10
		}
		// Sophie's pink bow (R > B > G with bright pastel/mid/shade 3-tone ramp B/9/A)
		if r >= 165 && b >= 95 && r > g+25 && b > g+5 && r >= b {
			if r >= 232 && g >= 145 {
				return 11
			}
			if r >= 198 && g >= 95 {
				return 9
			}
			return 10
		}
		// Sophie's vivid emerald eyes
		if g >= 110 && g > r+25 && g > b+15 {
			if g >= 180 {
				return 12
			}
			return 13
		}
	}

	return bakeart.NearestPalIndex(c, pal, 1)
}

// downsampleFormUniform downsamples all sliced cells of one character form using ONE shared
// uniform scale factor (normalized by per-sheet resolution/row multiplier), bottom baseline
// anchoring for grounded frames, and relative vertical lift preservation for airborne frames.
func downsampleFormUniform(cells []slicedCell, dstW, dstH int, pal [16][3]uint8, opts downsampleOpts) ([]*bakeart.Canvas, float64) {
	isEye := [16]bool{}
	for _, idx := range opts.eyeColors {
		if idx > 0 && idx < 16 {
			isEye[idx] = true
		}
	}

	maxNormW, maxNormH := 0.0, 0.0
	for _, cell := range cells {
		if cell.empty {
			continue
		}
		m := cell.sheetScale
		if m <= 0 {
			m = 1.0
		}
		nw := float64(cell.maxX-cell.minX+1) * m
		nh := float64(cell.maxY-cell.minY+1) * m
		if nw > maxNormW {
			maxNormW = nw
		}
		if nh > maxNormH {
			maxNormH = nh
		}
	}
	if maxNormW == 0 || maxNormH == 0 {
		out := make([]*bakeart.Canvas, len(cells))
		for i := range out {
			out[i] = bakeart.NewCanvas(dstW, dstH)
		}
		return out, 0
	}

	baseScale := opts.targetScale
	if baseScale <= 0 {
		scaleX := float64(dstW) / maxNormW
		scaleY := float64(dstH) / maxNormH
		baseScale = scaleX
		if scaleY < baseScale {
			baseScale = scaleY
		}
	}

	out := make([]*bakeart.Canvas, len(cells))
	for i, cell := range cells {
		c := bakeart.NewCanvas(dstW, dstH)
		if cell.empty {
			out[i] = c
			continue
		}
		bw := cell.maxX - cell.minX + 1
		bh := cell.maxY - cell.minY + 1
		m := cell.sheetScale
		if m <= 0 {
			m = 1.0
		}

		frameScale := baseScale * m
		if float64(bw)*frameScale > float64(dstW) {
			frameScale = float64(dstW) / float64(bw)
		}
		if float64(bh)*frameScale > float64(dstH) {
			frameScale = float64(dstH) / float64(bh)
		}

		scaledW := int(math.Round(float64(bw) * frameScale))
		scaledH := int(math.Round(float64(bh) * frameScale))
		if scaledW < 1 {
			scaledW = 1
		}
		if scaledH < 1 {
			scaledH = 1
		}
		if scaledW > dstW {
			scaledW = dstW
		}
		if scaledH > dstH {
			scaledH = dstH
		}

		offX := (dstW - scaledW) / 2
		offY := dstH - scaledH
		if cell.airborne && cell.rowMaxBottom > cell.maxY {
			lift := int(math.Round(float64(cell.rowMaxBottom-cell.maxY) * frameScale))
			if lift > 8 {
				lift = 8
			}
			if offY-lift >= 0 {
				offY -= lift
			} else {
				offY = 0
			}
		}

		if cell.useEyeAnchor {
			// Anchor sub-pixel sampling so (anchorSrcX, anchorSrcY) maps to exact canvas (anchorDstX, anchorDstY).
			originX := cell.anchorSrcX - cell.anchorDstX/frameScale
			originY := cell.anchorSrcY - cell.anchorDstY/frameScale
			srcW := cell.img.Bounds().Dx()
			srcH := cell.img.Bounds().Dy()
			for dy := 0; dy < dstH; dy++ {
				sy0 := int(math.Floor(originY + float64(dy)/frameScale))
				sy1 := int(math.Ceil(originY + float64(dy+1)/frameScale))
				if sy1 <= sy0 {
					sy1 = sy0 + 1
				}
				if sy1 <= 0 || sy0 >= srcH {
					continue
				}
				if sy0 < 0 {
					sy0 = 0
				}
				if sy1 > srcH {
					sy1 = srcH
				}
				for dx := 0; dx < dstW; dx++ {
					sx0 := int(math.Floor(originX + float64(dx)/frameScale))
					sx1 := int(math.Ceil(originX + float64(dx+1)/frameScale))
					if sx1 <= sx0 {
						sx1 = sx0 + 1
					}
					if sx1 <= 0 || sx0 >= srcW {
						continue
					}
					if sx0 < 0 {
						sx0 = 0
					}
					if sx1 > srcW {
						sx1 = srcW
					}

					var votes [16]int
					totalPix := 0
					opaquePix := 0
					for sy := sy0; sy < sy1; sy++ {
						for sx := sx0; sx < sx1; sx++ {
							totalPix++
							px := cell.img.NRGBAAt(sx, sy)
							if px.A < 128 {
								continue
							}
							opaquePix++
							idx := quantizePixel(px, pal, opts.isPal2)
							weight := 10
							if isEye[idx] {
								weight = 36
							} else if idx == 1 {
								weight = 8
							} else if !opts.isPal2 && (idx == 14 || idx == 15) {
								weight = 20
							} else if opts.isPal2 && (idx == 6 || idx == 9 || idx == 11) {
								weight = 16
							}
							votes[idx] += weight
						}
					}

					hasEye := false
					for idx := 1; idx < 16; idx++ {
						if isEye[idx] && votes[idx] > 0 {
							hasEye = true
							break
						}
					}
					if totalPix == 0 || (!hasEye && opaquePix*100 < totalPix*42) {
						continue
					}

					bestIdx := uint8(0)
					bestVote := -1
					for idx := 1; idx < 16; idx++ {
						if votes[idx] > bestVote {
							bestVote = votes[idx]
							bestIdx = uint8(idx)
						}
					}
					c.Set(dx, dy, bestIdx)
				}
			}
			out[i] = c
			continue
		}

		for dy := 0; dy < scaledH; dy++ {
			sy0 := cell.minY + int(math.Floor(float64(dy)/frameScale))
			sy1 := cell.minY + int(math.Ceil(float64(dy+1)/frameScale))
			if sy1 <= sy0 {
				sy1 = sy0 + 1
			}
			if sy1 > cell.maxY+1 {
				sy1 = cell.maxY + 1
			}
			for dx := 0; dx < scaledW; dx++ {
				sx0 := cell.minX + int(math.Floor(float64(dx)/frameScale))
				sx1 := cell.minX + int(math.Ceil(float64(dx+1)/frameScale))
				if sx1 <= sx0 {
					sx1 = sx0 + 1
				}
				if sx1 > cell.maxX+1 {
					sx1 = cell.maxX + 1
				}

				var votes [16]int
				totalPix := 0
				opaquePix := 0
				for sy := sy0; sy < sy1; sy++ {
					for sx := sx0; sx < sx1; sx++ {
						totalPix++
						px := cell.img.NRGBAAt(sx, sy)
						if px.A < 128 {
							continue
						}
						opaquePix++
						idx := quantizePixel(px, pal, opts.isPal2)
						weight := 10
						if isEye[idx] {
							weight = 36
						} else if idx == 1 {
							weight = 8
						} else if !opts.isPal2 && (idx == 14 || idx == 15) {
							// Keep floating golden halo crisp and golden.
							weight = 20
						} else if opts.isPal2 && (idx == 6 || idx == 9 || idx == 11) {
							// Keep Shoyu's gold bell/red collar and Sophie's pink bow crisp.
							weight = 16
						}
						votes[idx] += weight
					}
				}

				hasEye := false
				for idx := 1; idx < 16; idx++ {
					if isEye[idx] && votes[idx] > 0 {
						hasEye = true
						break
					}
				}
				if totalPix == 0 || (!hasEye && opaquePix*100 < totalPix*42) {
					continue
				}

				bestIdx := uint8(0)
				bestVote := -1
				for idx := 1; idx < 16; idx++ {
					if votes[idx] > bestVote {
						bestVote = votes[idx]
						bestIdx = uint8(idx)
					}
				}
				c.Set(offX+dx, offY+dy, bestIdx)
			}
		}
		out[i] = c
	}

	return out, baseScale
}
