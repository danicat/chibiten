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

import "sort"

// Canvas is a 4bpp indexed pixel buffer (values 0..15, where 0 is transparent).
type Canvas struct {
	W, H int
	Pix  []uint8
}

// SpriteAudit holds automated sprite hygiene and baseline metrics for a Canvas.
type SpriteAudit struct {
	InteriorHoleCount  int
	InteriorHoleCoords [][2]int
	StrayPixelCount    int
	StrayPixelCoords   [][2]int
	MinX, MaxX         int
	MinY, MaxY         int
	NonZeroPixels      int
}

// NewCanvas allocates a zero-filled indexed Canvas of size w x h.
func NewCanvas(w, h int) *Canvas {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return &Canvas{
		W:   w,
		H:   h,
		Pix: make([]uint8, w*h),
	}
}

// Clone returns a deep copy of the Canvas.
func (c *Canvas) Clone() *Canvas {
	cp := make([]uint8, len(c.Pix))
	copy(cp, c.Pix)
	return &Canvas{W: c.W, H: c.H, Pix: cp}
}

// Set sets pixel (x, y) to col (0..15). Out-of-bounds writes are ignored.
func (c *Canvas) Set(x, y int, col uint8) {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return
	}
	c.Pix[y*c.W+x] = col & 0x0F
}

// Get reads pixel (x, y). Out-of-bounds reads return 0.
func (c *Canvas) Get(x, y int) uint8 {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return 0
	}
	return c.Pix[y*c.W+x]
}

// Fill sets every pixel in the Canvas to col (0..15).
func (c *Canvas) Fill(col uint8) {
	v := col & 0x0F
	for i := range c.Pix {
		c.Pix[i] = v
	}
}

// FillRect fills the rectangle [x, x+w) x [y, y+h) with col.
func (c *Canvas) FillRect(x, y, w, h int, col uint8) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			c.Set(xx, yy, col)
		}
	}
}

// StrokeRect draws a 1px outline around rectangle [x, x+w) x [y, y+h).
func (c *Canvas) StrokeRect(x, y, w, h int, col uint8) {
	if w <= 0 || h <= 0 {
		return
	}
	for xx := x; xx < x+w; xx++ {
		c.Set(xx, y, col)
		c.Set(xx, y+h-1, col)
	}
	for yy := y; yy < y+h; yy++ {
		c.Set(x, yy, col)
		c.Set(x+w-1, yy, col)
	}
}

// FillCircle draws a filled pixel circle centered at (cx, cy) with radius r.
func (c *Canvas) FillCircle(cx, cy, r int, col uint8) {
	if r < 0 {
		return
	}
	r2 := r * r
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dy*dy <= r2 {
				c.Set(cx+dx, cy+dy, col)
			}
		}
	}
}

// FillEllipse draws a filled pixel ellipse centered at (cx, cy) with semi-axes (rx, ry).
func (c *Canvas) FillEllipse(cx, cy, rx, ry int, col uint8) {
	if rx < 0 || ry < 0 {
		return
	}
	if rx == 0 && ry == 0 {
		c.Set(cx, cy, col)
		return
	}
	if rx == 0 {
		c.FillRect(cx, cy-ry, 1, 2*ry+1, col)
		return
	}
	if ry == 0 {
		c.FillRect(cx-rx, cy, 2*rx+1, 1, col)
		return
	}
	rx2 := int64(rx) * int64(rx)
	ry2 := int64(ry) * int64(ry)
	lhsLimit := rx2 * ry2
	for dy := -ry; dy <= ry; dy++ {
		dy2 := int64(dy) * int64(dy)
		for dx := -rx; dx <= rx; dx++ {
			dx2 := int64(dx) * int64(dx)
			if dx2*ry2+dy2*rx2 <= lhsLimit {
				c.Set(cx+dx, cy+dy, col)
			}
		}
	}
}

// DrawLine draws a 1px Bresenham line from (x0, y0) to (x1, y1).
func (c *Canvas) DrawLine(x0, y0, x1, y1 int, col uint8) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx := -1
	if x0 < x1 {
		sx = 1
	}
	sy := -1
	if y0 < y1 {
		sy = 1
	}
	err := dx - dy
	for {
		c.Set(x0, y0, col)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

// FillTriangle rasterizes a filled triangle with vertices (x0,y0), (x1,y1), (x2,y2).
func (c *Canvas) FillTriangle(x0, y0, x1, y1, x2, y2 int, col uint8) {
	minX := min(x0, min(x1, x2))
	maxX := max(x0, max(x1, x2))
	minY := min(y0, min(y1, y2))
	maxY := max(y0, max(y1, y2))

	edge := func(ax, ay, bx, by, px, py int) int {
		return (px-ax)*(by-ay) - (py-ay)*(bx-ax)
	}
	area := edge(x0, y0, x1, y1, x2, y2)
	if area == 0 {
		c.DrawLine(x0, y0, x1, y1, col)
		c.DrawLine(x1, y1, x2, y2, col)
		return
	}
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			w0 := edge(x1, y1, x2, y2, x, y)
			w1 := edge(x2, y2, x0, y0, x, y)
			w2 := edge(x0, y0, x1, y1, x, y)
			if area > 0 {
				if w0 >= 0 && w1 >= 0 && w2 >= 0 {
					c.Set(x, y, col)
				}
			} else {
				if w0 <= 0 && w1 <= 0 && w2 <= 0 {
					c.Set(x, y, col)
				}
			}
		}
	}
}

// Blit copies all non-zero pixels from src onto c at offset (dx, dy).
func (c *Canvas) Blit(src *Canvas, dx, dy int) {
	if src == nil {
		return
	}
	for sy := 0; sy < src.H; sy++ {
		for sx := 0; sx < src.W; sx++ {
			if col := src.Get(sx, sy); col != 0 {
				c.Set(dx+sx, dy+sy, col)
			}
		}
	}
}

// BlitOpaque copies all pixels (including 0) from src onto c at offset (dx, dy).
func (c *Canvas) BlitOpaque(src *Canvas, dx, dy int) {
	if src == nil {
		return
	}
	for sy := 0; sy < src.H; sy++ {
		for sx := 0; sx < src.W; sx++ {
			c.Set(dx+sx, dy+sy, src.Get(sx, sy))
		}
	}
}

// Crop extracts a sub-rectangle [x, x+w) x [y, y+h) as a new Canvas.
func (c *Canvas) Crop(x, y, w, h int) *Canvas {
	out := NewCanvas(w, h)
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			out.Set(dx, dy, c.Get(x+dx, y+dy))
		}
	}
	return out
}

// FlipH returns a new horizontally mirrored copy of c.
func (c *Canvas) FlipH() *Canvas {
	out := NewCanvas(c.W, c.H)
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			out.Set(c.W-1-x, y, c.Get(x, y))
		}
	}
	return out
}

// Shift returns a new Canvas with pixels shifted by (dx, dy) and vacated pixels set to 0.
func (c *Canvas) Shift(dx, dy int) *Canvas {
	out := NewCanvas(c.W, c.H)
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			out.Set(x+dx, y+dy, c.Get(x, y))
		}
	}
	return out
}

// AutoOutline adds a crisp 1px 4-connected outline of outlineIdx around all non-zero pixels
// without overwriting any existing non-zero pixels.
func (c *Canvas) AutoOutline(outlineIdx uint8) {
	orig := make([]uint8, len(c.Pix))
	copy(orig, c.Pix)
	atOrig := func(x, y int) uint8 {
		if x < 0 || y < 0 || x >= c.W || y >= c.H {
			return 0
		}
		return orig[y*c.W+x]
	}
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			if orig[y*c.W+x] != 0 {
				continue
			}
			if atOrig(x-1, y) != 0 || atOrig(x+1, y) != 0 || atOrig(x, y-1) != 0 || atOrig(x, y+1) != 0 {
				c.Set(x, y, outlineIdx)
			}
		}
	}
}

// interiorHoleCoords returns all 4-connected 0-index pixels NOT reachable from the canvas border.
func (c *Canvas) interiorHoleCoords() [][2]int {
	if c.W == 0 || c.H == 0 {
		return nil
	}
	visited := make([]bool, c.W*c.H)
	queue := make([][2]int, 0, c.W*2+c.H*2)

	enqueue := func(x, y int) {
		if x < 0 || y < 0 || x >= c.W || y >= c.H {
			return
		}
		idx := y*c.W + x
		if visited[idx] || c.Pix[idx] != 0 {
			return
		}
		visited[idx] = true
		queue = append(queue, [2]int{x, y})
	}

	for x := 0; x < c.W; x++ {
		enqueue(x, 0)
		enqueue(x, c.H-1)
	}
	for y := 0; y < c.H; y++ {
		enqueue(0, y)
		enqueue(c.W-1, y)
	}

	for head := 0; head < len(queue); head++ {
		p := queue[head]
		enqueue(p[0]-1, p[1])
		enqueue(p[0]+1, p[1])
		enqueue(p[0], p[1]-1)
		enqueue(p[0], p[1]+1)
	}

	var holes [][2]int
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			idx := y*c.W + x
			if c.Pix[idx] == 0 && !visited[idx] {
				holes = append(holes, [2]int{x, y})
			}
		}
	}
	return holes
}

// FillInteriorHoles finds all 4-connected 0-index pixels not reachable from the outer canvas border.
// If fillIdx != 0, fills them with fillIdx. Returns the number of interior hole pixels found.
func (c *Canvas) FillInteriorHoles(fillIdx uint8) int {
	holes := c.interiorHoleCoords()
	if fillIdx != 0 {
		for _, p := range holes {
			c.Set(p[0], p[1], fillIdx)
		}
	}
	return len(holes)
}

type compInfo struct {
	pixels [][2]int
}

// nonZeroComponents8 returns 8-connected components of non-zero pixels.
func (c *Canvas) nonZeroComponents8() []compInfo {
	if c.W == 0 || c.H == 0 {
		return nil
	}
	visited := make([]bool, c.W*c.H)
	var comps []compInfo
	var queue [][2]int

	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			idx := y*c.W + x
			if c.Pix[idx] == 0 || visited[idx] {
				continue
			}
			visited[idx] = true
			queue = queue[:0]
			queue = append(queue, [2]int{x, y})
			var comp compInfo

			for head := 0; head < len(queue); head++ {
				p := queue[head]
				comp.pixels = append(comp.pixels, p)
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						if dx == 0 && dy == 0 {
							continue
						}
						nx, ny := p[0]+dx, p[1]+dy
						if nx < 0 || ny < 0 || nx >= c.W || ny >= c.H {
							continue
						}
						nidx := ny*c.W + nx
						if !visited[nidx] && c.Pix[nidx] != 0 {
							visited[nidx] = true
							queue = append(queue, [2]int{nx, ny})
						}
					}
				}
			}
			comps = append(comps, comp)
		}
	}
	return comps
}

// RemoveStrayPixels removes isolated 1px non-zero pixels (with zero 8-connected non-zero neighbors)
// and tiny disconnected 1..2px components when a larger sprite body (> 4px) is present.
// Returns the number of pixels cleared.
func (c *Canvas) RemoveStrayPixels() int {
	comps := c.nonZeroComponents8()
	maxSize := 0
	for _, comp := range comps {
		if len(comp.pixels) > maxSize {
			maxSize = len(comp.pixels)
		}
	}
	removed := 0
	for _, comp := range comps {
		sz := len(comp.pixels)
		if sz == 1 && maxSize > 1 || (sz <= 2 && maxSize > 4) {
			for _, p := range comp.pixels {
				c.Set(p[0], p[1], 0)
				removed++
			}
		}
	}
	return removed
}

// AuditSprite computes tight bounds, bottom baseline MaxY, interior transparency holes,
// and isolated/tiny stray pixels for a sprite Canvas.
func (c *Canvas) AuditSprite() SpriteAudit {
	audit := SpriteAudit{
		MinX: -1, MaxX: -1,
		MinY: -1, MaxY: -1,
	}
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			if c.Pix[y*c.W+x] != 0 {
				if audit.NonZeroPixels == 0 {
					audit.MinX, audit.MaxX = x, x
					audit.MinY, audit.MaxY = y, y
				} else {
					if x < audit.MinX {
						audit.MinX = x
					}
					if x > audit.MaxX {
						audit.MaxX = x
					}
					if y < audit.MinY {
						audit.MinY = y
					}
					if y > audit.MaxY {
						audit.MaxY = y
					}
				}
				audit.NonZeroPixels++
			}
		}
	}

	holes := c.interiorHoleCoords()
	audit.InteriorHoleCount = len(holes)
	audit.InteriorHoleCoords = holes

	comps := c.nonZeroComponents8()
	maxSize := 0
	for _, comp := range comps {
		if len(comp.pixels) > maxSize {
			maxSize = len(comp.pixels)
		}
	}
	for _, comp := range comps {
		sz := len(comp.pixels)
		if (sz == 1 && maxSize > 1) || (sz <= 2 && maxSize > 4) {
			audit.StrayPixelCoords = append(audit.StrayPixelCoords, comp.pixels...)
		}
	}
	sort.Slice(audit.StrayPixelCoords, func(i, j int) bool {
		if audit.StrayPixelCoords[i][1] != audit.StrayPixelCoords[j][1] {
			return audit.StrayPixelCoords[i][1] < audit.StrayPixelCoords[j][1]
		}
		return audit.StrayPixelCoords[i][0] < audit.StrayPixelCoords[j][0]
	})
	audit.StrayPixelCount = len(audit.StrayPixelCoords)
	return audit
}
