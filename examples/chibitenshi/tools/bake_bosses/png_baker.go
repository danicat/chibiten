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
	"image/png"
	"math"
	"os"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

// chromaKind selects the chroma-key background color of a 2K anime source sheet.
type chromaKind uint8

const (
	chromaGreen   chromaKind = iota // #00FF00 pure green (King Grumblepuff, Count Nemu)
	chromaMagenta                   // #FF00FF pure magenta (Captain Ticktock)
)

// sheetSpec describes one 2K PNG sprite sheet grid slice.
type sheetSpec struct {
	Path string
	Rows int
	Cols int
}

// bossBakeConfig configures programmatic baking of one boss's frames from 2K anime PNGs.
type bossBakeConfig struct {
	Name          string
	Sheets        []sheetSpec
	Chroma        chromaKind
	DstW, DstH    int
	AllowedMask   [16]bool    // allowed Pal2Universal indices (1..15)
	Salience      [16]float64 // extra voting multiplier per palette index (default 1.0)
	ScaleFrames   []int       // frame indices used to compute the shared uniform scale (empty = all)
	ScaleOverride float64     // if > 0, forces exact uniform scale
	PadX, PadY    int         // horizontal / vertical padding margin inside DstW x DstH
	GroundFrames  map[int]bool
	GroundY       int         // target MaxY for GroundFrames (typically DstH-1)
	HoverFrames   map[int]int // optional per-frame Y shift (in dst pixels, negative = up) relative to centered/base anchor
	CenterY       bool        // if true, vertically center non-grounded frames around shared baseline
	KeepFloatRel  bool        // if true, preserve relative vertical position from source cell (scaled)
	MaxExtBlack   int         // target max exterior black percentage (default 32)
}

// labColor stores CIE L*a*b* coordinates for perceptual RGB333 matching.
type labColor struct {
	L, A, B float64
}

func srgbToLinear(u uint8) float64 {
	v := float64(u) / 255.0
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func rgbToLab(r, g, b uint8) labColor {
	rl := srgbToLinear(r)
	gl := srgbToLinear(g)
	bl := srgbToLinear(b)

	// D65 sRGB -> XYZ
	x := (0.4124564*rl + 0.3575761*gl + 0.1804375*bl) / 0.95047
	y := (0.2126729*rl + 0.7151522*gl + 0.0721750*bl) / 1.00000
	z := (0.0193339*rl + 0.1191920*gl + 0.9503041*bl) / 1.08883

	f := func(t float64) float64 {
		const delta = 6.0 / 29.0
		if t > delta*delta*delta {
			return math.Cbrt(t)
		}
		return t/(3*delta*delta) + 4.0/29.0
	}
	fx, fy, fz := f(x), f(y), f(z)
	return labColor{
		L: 116.0*fy - 16.0,
		A: 500.0 * (fx - fy),
		B: 200.0 * (fy - fz),
	}
}

var pal2Lab [16]labColor

func init() {
	for i := 1; i < 16; i++ {
		c := bakeart.RGB333ToNRGBA(bakeart.Pal2Universal[i])
		pal2Lab[i] = rgbToLab(c.R, c.G, c.B)
	}
}

// nearestPal2Lab finds the perceptually closest allowed Pal2Universal index in CIE Lab space.
// Slight hue/chroma emphasis prevents saturated crimson/teal/cobalt/gold from collapsing to gray/bronze.
func nearestPal2Lab(c color.NRGBA, allowed [16]bool) uint8 {
	lab := rgbToLab(c.R, c.G, c.B)
	// Very dark near-black anime lineart maps cleanly to cInk (1).
	if lab.L < 18 && math.Hypot(lab.A, lab.B) < 20 {
		if allowed[cInk] {
			return cInk
		}
	}
	// Boost blue chroma slightly so royal indigo/blue cloaks & storm clouds lock cleanly onto
	// cCobalt (15) instead of collapsing into neutral cSlate (3).
	if lab.B < -22 && lab.L >= 20 && lab.L <= 60 && allowed[cCobalt] {
		lab.B *= 1.32
	}
	bestIdx := uint8(cInk)
	bestDist := math.MaxFloat64
	for i := 1; i < 16; i++ {
		if !allowed[i] {
			continue
		}
		dL := lab.L - pal2Lab[i].L
		dA := lab.A - pal2Lab[i].A
		dB := lab.B - pal2Lab[i].B
		// Slight weight favoring chromatic accuracy (a*, b*) over pure lightness so
		// dark crimson capes stay cDarkRed/cCrimson, teal coats stay cTeal, and cloaks stay cCobalt.
		dist := 0.85*dL*dL + 1.30*dA*dA + 1.30*dB*dB
		if dist < bestDist {
			bestDist = dist
			bestIdx = uint8(i)
		}
	}
	return bestIdx
}

func loadPNGFile(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	raw, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	b := raw.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dst.Set(x, y, color.NRGBAModel.Convert(raw.At(b.Min.X+x, b.Min.Y+y)))
		}
	}
	return dst, nil
}

// isChromaPixel returns true for pixels matching the chroma key or strong chroma anti-aliasing halo.
func isChromaPixel(c color.NRGBA, kind chromaKind, strict bool) bool {
	if c.A < 32 {
		return true
	}
	r, g, b := int(c.R), int(c.G), int(c.B)
	switch kind {
	case chromaGreen:
		maxRB := r
		if b > maxRB {
			maxRB = b
		}
		if strict {
			return g >= 185 && g-maxRB >= 95
		}
		return (g >= 120 && g-maxRB >= 45) || (g >= 90 && r < 45 && b < 45 && g-maxRB >= 38)
	case chromaMagenta:
		minRB := r
		if b < minRB {
			minRB = b
		}
		if strict {
			return minRB >= 175 && minRB-g >= 95
		}
		return (minRB >= 115 && minRB-g >= 42) || (minRB >= 85 && g < 45 && minRB-g >= 35)
	}
	return false
}

// despillChroma removes subtle residual green/magenta border tint from opaque pixels adjacent to transparent.
func despillChroma(img *image.NRGBA, kind chromaKind) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	adjTrans := make([]bool, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if img.NRGBAAt(x, y).A < 128 {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= w || ny >= h || img.NRGBAAt(nx, ny).A < 128 {
						adjTrans[y*w+x] = true
						break
					}
				}
				if adjTrans[y*w+x] {
					break
				}
			}
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !adjTrans[y*w+x] {
				continue
			}
			c := img.NRGBAAt(x, y)
			r, g, b := int(c.R), int(c.G), int(c.B)
			switch kind {
			case chromaGreen:
				maxRB := r
				if b > maxRB {
					maxRB = b
				}
				if g-maxRB >= 24 {
					// If it's a very faint bright green fringe pixel, drop it; otherwise clamp G.
					if g > 130 && maxRB < 90 {
						img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 0})
					} else {
						c.G = uint8(maxRB)
						img.SetNRGBA(x, y, c)
					}
				}
			case chromaMagenta:
				minRB := r
				if b < minRB {
					minRB = b
				}
				if minRB-g >= 24 {
					if minRB > 130 && g < 90 {
						img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 0})
					} else {
						if r > g+12 {
							c.R = uint8((r + g) / 2)
						}
						if b > g+12 {
							c.B = uint8((b + g) / 2)
						}
						img.SetNRGBA(x, y, c)
					}
				}
			}
		}
	}
}

// cleanCellChroma extracts cell (r,c) from sheet, runs exterior BFS chroma flood-fill,
// removes enclosed pure-chroma background pockets (e.g. inside key loops or ribbons),
// despills 2px border fringes, and removes tiny edge slivers.
func cleanCellChroma(sheet *image.NRGBA, x0, y0, cw, ch int, kind chromaKind) *image.NRGBA {
	cell := image.NewNRGBA(image.Rect(0, 0, cw, ch))
	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			cell.SetNRGBA(x, y, sheet.NRGBAAt(x0+x, y0+y))
		}
	}

	// 1. Exterior 4-connected BFS flood-fill from all 4 borders.
	visited := make([]bool, cw*ch)
	queue := make([][2]int, 0, cw*2+ch*2)
	tryEnqueue := func(x, y int) {
		if x < 0 || y < 0 || x >= cw || y >= ch {
			return
		}
		idx := y*cw + x
		if visited[idx] {
			return
		}
		if !isChromaPixel(cell.NRGBAAt(x, y), kind, false) {
			return
		}
		visited[idx] = true
		queue = append(queue, [2]int{x, y})
	}
	for x := 0; x < cw; x++ {
		tryEnqueue(x, 0)
		tryEnqueue(x, ch-1)
	}
	for y := 0; y < ch; y++ {
		tryEnqueue(0, y)
		tryEnqueue(cw-1, y)
	}
	for head := 0; head < len(queue); head++ {
		p := queue[head]
		cell.SetNRGBA(p[0], p[1], color.NRGBA{0, 0, 0, 0})
		tryEnqueue(p[0]-1, p[1])
		tryEnqueue(p[0]+1, p[1])
		tryEnqueue(p[0], p[1]-1)
		tryEnqueue(p[0], p[1]+1)
	}

	// 2. Interior enclosed pure-chroma background pockets (strict seed -> soft flood).
	// Safe because all 3 approved v5 boss sheets have ZERO interior chroma-colored art pixels.
	queue = queue[:0]
	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			idx := y*cw + x
			if visited[idx] {
				continue
			}
			if isChromaPixel(cell.NRGBAAt(x, y), kind, true) {
				visited[idx] = true
				queue = append(queue, [2]int{x, y})
			}
		}
	}
	for head := 0; head < len(queue); head++ {
		p := queue[head]
		cell.SetNRGBA(p[0], p[1], color.NRGBA{0, 0, 0, 0})
		tryEnqueue(p[0]-1, p[1])
		tryEnqueue(p[0]+1, p[1])
		tryEnqueue(p[0], p[1]-1)
		tryEnqueue(p[0], p[1]+1)
	}

	// 3. Despill 2px anti-aliased fringe along sprite silhouette.
	despillChroma(cell, kind)

	// 4. Strip any tiny edge-touching slivers from neighboring cells.
	bakeart.RemoveEdgeSliversNRGBA(cell, 250)

	return cell
}

type srcFrameBox struct {
	img        *image.NRGBA
	minX, minY int
	maxX, maxY int
	w, h       int
	cellH      int
	empty      bool
}

func computeOpaqueBox(img *image.NRGBA) srcFrameBox {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	fb := srcFrameBox{img: img, minX: w, minY: h, maxX: -1, maxY: -1, cellH: h, empty: true}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if img.NRGBAAt(x, y).A >= 128 {
				fb.empty = false
				if x < fb.minX {
					fb.minX = x
				}
				if x > fb.maxX {
					fb.maxX = x
				}
				if y < fb.minY {
					fb.minY = y
				}
				if y > fb.maxY {
					fb.maxY = y
				}
			}
		}
	}
	if !fb.empty {
		fb.w = fb.maxX - fb.minX + 1
		fb.h = fb.maxY - fb.minY + 1
	}
	return fb
}

// fillHolesByMajority fills all enclosed interior 0-pixels using surrounding non-zero neighbor colors
// (peeling inward from hole boundaries) so key loops become warm bronze and body crevices stay dark navy.
func fillHolesByMajority(c *bakeart.Canvas) {
	for iter := 0; iter < 64; iter++ {
		audit := c.AuditSprite()
		if audit.InteriorHoleCount == 0 {
			return
		}
		type patch struct {
			x, y int
			col  uint8
		}
		var patches []patch
		for _, p := range audit.InteriorHoleCoords {
			var cnt [16]int
			bestCol := uint8(0)
			bestCnt := 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					v := c.Get(p[0]+dx, p[1]+dy)
					if v != 0 {
						w := 1
						if dx == 0 || dy == 0 {
							w = 2
						}
						cnt[v] += w
						if cnt[v] > bestCnt {
							bestCnt = cnt[v]
							bestCol = v
						}
					}
				}
			}
			if bestCol != 0 {
				// Prefer darker shade when filling enclosed gaps (e.g., key bow hole -> bronze/navy, not white).
				if bestCol == cGold || bestCol == cAmber {
					bestCol = cBronze
				} else if bestCol == cWhite || bestCol == cIce {
					bestCol = cSlate
				}
				patches = append(patches, patch{p[0], p[1], bestCol})
			}
		}
		if len(patches) == 0 {
			c.FillInteriorHoles(cNavy)
			return
		}
		for _, pt := range patches {
			c.Set(pt.x, pt.y, pt.col)
		}
	}
	c.FillInteriorHoles(cNavy)
}

// selOutMapAnimeExt maps Pal2Universal surface indices to crisp high-contrast hue-shifted exterior
// outline shades so light clouds/pillows/plumes pop clearly against bright stage skies.
var selOutMapAnimeExt = [16]uint8{
	cTrans:   cTrans,
	cInk:     cNavy,
	cNavy:    cNavy,
	cSlate:   cNavy,
	cWhite:   cSlate,   // snow-white clouds/pillows/plumes -> crisp slate-indigo sel-out
	cIce:     cSlate,   // periwinkle clouds -> crisp slate-indigo sel-out
	cGold:    cBronze,  // bright gold -> warm bronze
	cAmber:   cBronze,  // warm amber -> warm bronze
	cBronze:  cBronze,  // bronze -> warm bronze
	cCrimson: cDarkRed, // rose-crimson -> deep crimson
	cDarkRed: cNavy,    // deep crimson -> deep navy
	cBlush:   cDarkRed, // blush-pink -> deep crimson
	cEmerald: cTeal,    // bright emerald -> sea-teal
	cTeal:    cNavy,    // sea-teal -> deep navy
	cCyan:    cCobalt,  // luminous cyan -> royal cobalt
	cCobalt:  cNavy,    // royal cobalt -> deep navy
}

// softenBossOutlineAndPrune converts harsh exterior pure-black cInk (1) on lit top/side edges
// into crisp hue-shifted Pal2Universal shades, prunes all 2x2 exterior black doubles (D:0),
// and ensures BlackExteriorPct <= maxPct while preserving deep shadowed underside ink.
func softenBossOutlineAndPrune(c *bakeart.Canvas, maxPct int) {
	if maxPct <= 0 {
		maxPct = 32
	}
	// 1. Standard lit top/side outline softening (preserves bottom underside ink).
	bakeart.SoftenBlackOutline(c, selOutMapAnimeExt, cInk)

	// 2. Prune all 2x2 exterior cInk doubles cleanly to cNavy (or local sel-out shade).
	bakeart.PruneExtBlackDoubles(c, cInk, func(x, y int) uint8 {
		dirs := [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}
		for _, d := range dirs {
			v := c.Get(x+d[0], y+d[1])
			if v != 0 && v != cInk {
				s := selOutMapAnimeExt[v&0x0F]
				if s != 0 && s != cInk {
					return s
				}
			}
		}
		return cNavy
	})

	// 3. If exterior black is STILL above maxPct, progressively soften exterior cInk from top down.
	sel := bakeart.AuditSelOut(c, bakeart.SelOutOpts{MaxBlackExtPct: maxPct})
	if sel.BlackExteriorPct > maxPct {
		for y := 0; y < c.H && sel.BlackExteriorPct > maxPct; y++ {
			for x := 0; x < c.W; x++ {
				if c.Get(x, y) != cInk {
					continue
				}
				if c.Get(x-1, y) != 0 && c.Get(x+1, y) != 0 && c.Get(x, y-1) != 0 && c.Get(x, y+1) != 0 {
					continue
				}
				rep := cNavy
				for _, d := range [4][2]int{{0, 1}, {-1, 0}, {1, 0}, {0, -1}} {
					v := c.Get(x+d[0], y+d[1])
					if v != 0 && v != cInk {
						if s := selOutMapAnimeExt[v&0x0F]; s != 0 && s != cInk {
							rep = s
							break
						}
					}
				}
				c.Set(x, y, rep)
			}
			sel = bakeart.AuditSelOut(c, bakeart.SelOutOpts{MaxBlackExtPct: maxPct})
		}
		bakeart.PruneExtBlackDoubles(c, cInk, func(x, y int) uint8 { return cNavy })
	}
}

// bakeBossFromSheets slices, chroma-cleans, uniformly downsamples, quantizes, and polishes all frames
// of one boss directly from approved 2K Nano Banana anime sprite sheets.
func bakeBossFromSheets(cfg bossBakeConfig) []*bakeart.Canvas {
	var boxes []srcFrameBox

	for _, sp := range cfg.Sheets {
		sheet, err := loadPNGFile(sp.Path)
		if err != nil {
			panic(fmt.Sprintf("%s: %v", cfg.Name, err))
		}
		sw, sh := sheet.Bounds().Dx(), sheet.Bounds().Dy()
		if sw%sp.Cols != 0 || sh%sp.Rows != 0 {
			panic(fmt.Sprintf("%s: %s (%dx%d) not divisible by %dx%d", cfg.Name, sp.Path, sw, sh, sp.Cols, sp.Rows))
		}
		cw, ch := sw/sp.Cols, sh/sp.Rows
		for r := 0; r < sp.Rows; r++ {
			for c := 0; c < sp.Cols; c++ {
				cell := cleanCellChroma(sheet, c*cw, r*ch, cw, ch, cfg.Chroma)
				boxes = append(boxes, computeOpaqueBox(cell))
			}
		}
	}

	// Determine shared uniform scale factor from ScaleFrames (or all frames).
	scaleIndices := cfg.ScaleFrames
	if len(scaleIndices) == 0 {
		for i := range boxes {
			scaleIndices = append(scaleIndices, i)
		}
	}
	maxW, maxH := 0, 0
	for _, idx := range scaleIndices {
		fb := boxes[idx]
		if fb.empty {
			continue
		}
		if fb.w > maxW {
			maxW = fb.w
		}
		if fb.h > maxH {
			maxH = fb.h
		}
	}
	availW := cfg.DstW - cfg.PadX*2
	availH := cfg.DstH - cfg.PadY*2
	scale := math.Min(float64(availW)/float64(maxW), float64(availH)/float64(maxH))
	if cfg.ScaleOverride > 0 {
		scale = cfg.ScaleOverride
	}

	// Compute median/average source bottom maxY across idle frames (0..3) when preserving float rhythm.
	refMaxY := 0.0
	refCount := 0
	for i := 0; i < 4 && i < len(boxes); i++ {
		if !boxes[i].empty {
			refMaxY += float64(boxes[i].maxY)
			refCount++
		}
	}
	if refCount > 0 {
		refMaxY /= float64(refCount)
	}

	fmt.Printf("=== %s (%dx%d, %d frames, uniform scale=%.5f) ===\n", cfg.Name, cfg.DstW, cfg.DstH, len(boxes), scale)
	for i, fb := range boxes {
		fmt.Printf("  F%02d src: x=[%3d..%3d] w=%3d  y=[%3d..%3d] h=%3d -> scaled %4.1fx%4.1f\n",
			i, fb.minX, fb.maxX, fb.w, fb.minY, fb.maxY, fb.h, float64(fb.w)*scale, float64(fb.h)*scale)
	}

	out := make([]*bakeart.Canvas, len(boxes))
	for i, fb := range boxes {
		c := bakeart.NewCanvas(cfg.DstW, cfg.DstH)
		if fb.empty {
			out[i] = c
			continue
		}

		// Use the shared uniform scale; only gently clamp an extreme prop frame if it would
		// overflow DstW or DstH by more than 0 pixels, preserving core proportions!
		frameScale := scale
		if float64(fb.w)*frameScale > float64(cfg.DstW) {
			frameScale = float64(cfg.DstW) / float64(fb.w)
		}
		if float64(fb.h)*frameScale > float64(cfg.DstH) {
			frameScale = float64(cfg.DstH) / float64(fb.h)
		}

		scaledW := int(math.Round(float64(fb.w) * frameScale))
		scaledH := int(math.Round(float64(fb.h) * frameScale))
		if scaledW > cfg.DstW {
			scaledW = cfg.DstW
		}
		if scaledH > cfg.DstH {
			scaledH = cfg.DstH
		}
		if scaledW < 1 {
			scaledW = 1
		}
		if scaledH < 1 {
			scaledH = 1
		}

		offX := (cfg.DstW - scaledW) / 2
		var offY int
		if cfg.GroundFrames[i] {
			offY = cfg.GroundY + 1 - scaledH
		} else if cfg.GroundY > 0 && !cfg.CenterY && !cfg.KeepFloatRel {
			// Anchor non-grounded floating frames consistently to GroundY (e.g., Count Nemu's pillow).
			offY = cfg.GroundY + 1 - scaledH
		} else if cfg.KeepFloatRel && refCount > 0 {
			// Anchor around (DstH - 3) with subtle source vertical displacement preserved!
			baseBot := cfg.DstH - 3
			relDY := int(math.Round((float64(fb.maxY) - refMaxY) * frameScale))
			offY = baseBot - scaledH + relDY
		} else if cfg.CenterY {
			offY = (cfg.DstH - scaledH) / 2
		} else {
			offY = cfg.DstH - scaledH
		}
		if dy, ok := cfg.HoverFrames[i]; ok {
			offY += dy
		}
		if offY < 0 {
			offY = 0
		}
		if offY+scaledH > cfg.DstH {
			offY = cfg.DstH - scaledH
		}

		// Area-downsample with center-weighted Gaussian kernel + CIE Lab quantization +
		// core-darkness anime line preservation (keeps eyebrows, pupils, dizzy spirals, and monocles razor sharp!).
		for dy := 0; dy < scaledH; dy++ {
			fSy0 := float64(fb.minY) + float64(dy)/frameScale
			fSy1 := float64(fb.minY) + float64(dy+1)/frameScale
			sy0 := int(math.Floor(fSy0))
			sy1 := int(math.Ceil(fSy1))
			if sy1 <= sy0 {
				sy1 = sy0 + 1
			}
			if sy1 > fb.maxY+1 {
				sy1 = fb.maxY + 1
			}
			cy := 0.5 * (fSy0 + fSy1)
			halfH := math.Max(0.5*(fSy1-fSy0), 0.5)

			for dx := 0; dx < scaledW; dx++ {
				fSx0 := float64(fb.minX) + float64(dx)/frameScale
				fSx1 := float64(fb.minX) + float64(dx+1)/frameScale
				sx0 := int(math.Floor(fSx0))
				sx1 := int(math.Ceil(fSx1))
				if sx1 <= sx0 {
					sx1 = sx0 + 1
				}
				if sx1 > fb.maxX+1 {
					sx1 = fb.maxX + 1
				}
				cx := 0.5 * (fSx0 + fSx1)
				halfW := math.Max(0.5*(fSx1-fSx0), 0.5)

				var votes [16]float64
				totalW := 0.0
				opaqueW := 0.0
				highSalienceW := 0.0
				coreTotal := 0
				coreInk := 0

				for sy := sy0; sy < sy1; sy++ {
					ny := (float64(sy) + 0.5 - cy) / halfH
					for sx := sx0; sx < sx1; sx++ {
						nx := (float64(sx) + 0.5 - cx) / halfW
						// Center-peaked kernel preserves thin crisp eye rims, monocles, and highlights.
						kw := math.Exp(-1.15 * (nx*nx + ny*ny))
						totalW += kw

						px := fb.img.NRGBAAt(sx, sy)
						if px.A < 128 {
							continue
						}
						opaqueW += kw
						idx := nearestPal2Lab(px, cfg.AllowedMask)
						if math.Abs(nx) <= 0.50 && math.Abs(ny) <= 0.50 {
							coreTotal++
							if idx == cInk || (idx == cNavy && int(px.R)+int(px.G)+int(px.B) < 125) {
								coreInk++
							}
						}
						sal := cfg.Salience[idx]
						if sal <= 0 {
							sal = 1.0
						}
						if sal >= 1.7 {
							highSalienceW += kw
						}
						votes[idx] += kw * sal
					}
				}

				// Require >= 44% weighted opaque coverage (or >= 20% high-salience feature like a sparkle/monocle rim).
				if totalW == 0 || (opaqueW < totalW*0.44 && highSalienceW < totalW*0.20) {
					continue
				}

				// Interior dark anime lineart preservation: if the dead-center core of this pixel
				// sits right on a crisp dark eyebrow, pupil, spiral eye, or mustache stroke, let
				// dark ink/navy win cleanly instead of getting washed out by neighboring white sclera!
				if coreTotal > 0 && coreInk*100 >= coreTotal*42 && opaqueW >= totalW*0.80 {
					// Keep bright gold/amber eye iris alive if strongly present alongside lineart!
					eyeGold := votes[cGold] + votes[cAmber]
					if eyeGold < votes[cInk]+votes[cNavy]*0.8+0.4*opaqueW {
						if votes[cInk] >= votes[cNavy]*0.6 {
							votes[cInk] *= 2.35
						} else {
							votes[cNavy] *= 1.85
						}
					}
				}

				bestIdx := uint8(0)
				bestVote := -1.0
				for idx := 1; idx < 16; idx++ {
					if votes[idx] > bestVote {
						bestVote = votes[idx]
						bestIdx = uint8(idx)
					}
				}
				c.Set(offX+dx, offY+dy, bestIdx)
			}
		}

		// Hygiene: remove 1..2px disconnected strays (S:0), fill enclosed interior pinholes (H:0).
		c.RemoveStrayPixels()
		fillHolesByMajority(c)
		c.RemoveStrayPixels()

		// Gentle 16-bit selective outlining + anti-jaggy 2x2 black double pruning (D:0, ExtB <= MaxExtBlack).
		softenBossOutlineAndPrune(c, cfg.MaxExtBlack)

		// Final exact baseline snap for grounded frames (after stray removal & outline softening).
		if cfg.GroundFrames[i] {
			a := c.AuditSprite()
			if a.NonZeroPixels > 0 && a.MaxY != cfg.GroundY {
				c = c.Shift(0, cfg.GroundY-a.MaxY)
			}
		}

		out[i] = c
	}

	return out
}
