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
	"sort"
	"strings"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

type preservationStats struct {
	changedPx     int
	opaqueUnionPx int
	totalCanvasPx int
	opaqueKeepPct float64
	canvasKeepPct float64
}

func computePreservation(raw, final *bakeart.Canvas) preservationStats {
	st := preservationStats{
		totalCanvasPx: len(raw.Pix),
	}
	for i := range raw.Pix {
		r, f := raw.Pix[i], final.Pix[i]
		if r != 0 || f != 0 {
			st.opaqueUnionPx++
		}
		if r != f {
			st.changedPx++
		}
	}
	if st.opaqueUnionPx > 0 {
		st.opaqueKeepPct = float64(st.opaqueUnionPx-st.changedPx) * 100.0 / float64(st.opaqueUnionPx)
	} else {
		st.opaqueKeepPct = 100.0
	}
	if st.totalCanvasPx > 0 {
		st.canvasKeepPct = float64(st.totalCanvasPx-st.changedPx) * 100.0 / float64(st.totalCanvasPx)
	} else {
		st.canvasKeepPct = 100.0
	}
	return st
}

// applySurgicalRetouch applies strictly surgical pixel-only polish on top of a real downsampled
// 2K anime frame while preserving >= 92% of non-transparent pixels byte-identical.
func applySurgicalRetouch(c *bakeart.Canvas, bank string, frameIdx int, isPal2 bool, grounded bool) {
	selMap := bakeart.SelOutMapPal1
	if isPal2 {
		selMap = bakeart.SelOutMapPal2
	}

	// 1. Remove isolated 1-2px stray pixels and resolve interior holes cleanly
	// (fills 1-4px pinholes; opens a 1px pinch for >=5px open tail/leg loops).
	c.RemoveStrayPixels()
	resolveInteriorHoles(c)

	// 2. Character-specific surgical micro-retouches (~10-22 px/frame).
	switch {
	case strings.HasPrefix(bank, "GIRL"):
		cleanSkinTunicBorders(c)
		retouchCatGirlEyes(c, bank, frameIdx)
	case strings.HasPrefix(bank, "CAT") || strings.HasPrefix(bank, "CARRY"):
		retouchPureCatEyes(c, bank, frameIdx)
	case bank == "SHOYU":
		retouchShoyu(c, frameIdx)
	case bank == "SOPHIE":
		retouchSophie(c, frameIdx)
	}

	// 3. Multi-pixel flat foot contact on grounded baseline (never balancing on 1 single pixel).
	if grounded {
		ensureFlatFootContact(c, bank)
	}

	// 4. Gentle hue-shifted sel-out on lit outer edges + remove protruding 1px black spurs
	// + prune exterior 2x2 black doubles so AuditSpriteV2 passes cleanly.
	removeProtrudingBlackSpurs(c)
	bakeart.SoftenBlackOutline(c, selMap, 1)
	bakeart.PruneExtBlackDoubles(c, 1, func(x, y int) uint8 {
		return 2
	})

	// 5. Final hygiene guard (ensure zero strays or interior holes introduced by retouches).
	c.RemoveStrayPixels()
	resolveInteriorHoles(c)
}

// resolveInteriorHoles fills genuine 1..4px pinholes with majority neighbor color,
// and opens a 1px pinch on large (>=5px) enclosed negative-space loops (e.g. curled tail)
// so negative space is preserved rather than filled solid.
func resolveInteriorHoles(c *bakeart.Canvas) {
	dirs := [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	for pass := 0; pass < 6; pass++ {
		aud := c.AuditSprite()
		if aud.InteriorHoleCount == 0 {
			return
		}

		// Mark exterior-reachable transparent pixels via BFS from borders.
		ext := make([]bool, c.W*c.H)
		q := make([][2]int, 0, c.W*2+c.H*2)
		enqExt := func(x, y int) {
			if x < 0 || y < 0 || x >= c.W || y >= c.H {
				return
			}
			idx := y*c.W + x
			if ext[idx] || c.Pix[idx] != 0 {
				return
			}
			ext[idx] = true
			q = append(q, [2]int{x, y})
		}
		for x := 0; x < c.W; x++ {
			enqExt(x, 0)
			enqExt(x, c.H-1)
		}
		for y := 0; y < c.H; y++ {
			enqExt(0, y)
			enqExt(c.W-1, y)
		}
		for head := 0; head < len(q); head++ {
			p := q[head]
			for _, d := range dirs {
				enqExt(p[0]+d[0], p[1]+d[1])
			}
		}

		// Split holes into 4-connected components.
		holeMap := make([]bool, c.W*c.H)
		for _, p := range aud.InteriorHoleCoords {
			holeMap[p[1]*c.W+p[0]] = true
		}
		visited := make([]bool, c.W*c.H)
		changed := false

		for _, start := range aud.InteriorHoleCoords {
			sIdx := start[1]*c.W + start[0]
			if visited[sIdx] {
				continue
			}
			visited[sIdx] = true
			comp := [][2]int{start}
			for head := 0; head < len(comp); head++ {
				p := comp[head]
				for _, d := range dirs {
					nx, ny := p[0]+d[0], p[1]+d[1]
					if nx < 0 || ny < 0 || nx >= c.W || ny >= c.H {
						continue
					}
					nIdx := ny*c.W + nx
					if holeMap[nIdx] && !visited[nIdx] {
						visited[nIdx] = true
						comp = append(comp, [2]int{nx, ny})
					}
				}
			}

			if len(comp) >= 5 {
				// Large enclosed gap (tail loop, under arm, etc.): try opening a single 1px wall pinch.
				opened := false
				bestX, bestY := -1, -1
				bestBodyN := 99
				for _, p := range comp {
					for _, d := range dirs {
						wx, wy := p[0]+d[0], p[1]+d[1]
						if wx < 0 || wy < 0 || wx >= c.W || wy >= c.H {
							continue
						}
						if c.Get(wx, wy) == 0 {
							continue
						}
						touchesExt := false
						bodyN := 0
						for _, d2 := range dirs {
							nx, ny := wx+d2[0], wy+d2[1]
							if nx < 0 || ny < 0 || nx >= c.W || ny >= c.H || ext[ny*c.W+nx] {
								touchesExt = true
							} else if c.Get(nx, ny) != 0 {
								bodyN++
							}
						}
						if touchesExt && bodyN < bestBodyN {
							bestBodyN = bodyN
							bestX, bestY = wx, wy
						}
					}
				}
				if bestX >= 0 {
					c.Set(bestX, bestY, 0)
					opened = true
					changed = true
				}
				if opened {
					continue
				}
			}

			// Small pinhole (<=4px) or thick-walled pocket: fill with majority 4-neighbor body color.
			orig := make([]uint8, len(c.Pix))
			copy(orig, c.Pix)
			for _, p := range comp {
				var votes [16]int
				for _, d := range dirs {
					nx, ny := p[0]+d[0], p[1]+d[1]
					if nx >= 0 && ny >= 0 && nx < c.W && ny < c.H {
						v := orig[ny*c.W+nx]
						if v != 0 {
							votes[v]++
						}
					}
				}
				bestCol := uint8(2)
				bestVotes := 0
				for col := uint8(1); col < 16; col++ {
					if votes[col] > bestVotes {
						bestVotes = votes[col]
						bestCol = col
					}
				}
				c.Set(p[0], p[1], bestCol)
				changed = true
			}
		}
		if !changed {
			break
		}
	}
}

// cleanSkinTunicBorders replaces harsh dark-indigo (1) pixels sitting on skin-to-tunic borders
// with warm rose-tan (7) or deep sky-blue (11).
func cleanSkinTunicBorders(c *bakeart.Canvas) {
	isSkin := func(v uint8) bool { return v == 5 || v == 6 || v == 7 }
	isTunic := func(v uint8) bool { return v == 10 || v == 11 || v == 12 || v == 13 }
	dirs := [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}

	orig := make([]uint8, len(c.Pix))
	copy(orig, c.Pix)
	startY := c.H * 40 / 100
	if face, ok := findGirlFaceBox(c); ok && face.maxY-1 > 8 {
		startY = face.maxY - 1
	}
	for y := startY; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			if orig[y*c.W+x] != 1 {
				continue
			}
			skinCnt, tunicCnt := 0, 0
			for _, d := range dirs {
				nx, ny := x+d[0], y+d[1]
				if nx >= 0 && ny >= 0 && nx < c.W && ny < c.H {
					v := orig[ny*c.W+nx]
					if isSkin(v) {
						skinCnt++
					}
					if isTunic(v) {
						tunicCnt++
					}
				}
			}
			if skinCnt > 0 && tunicCnt > 0 {
				if skinCnt >= tunicCnt {
					c.Set(x, y, 7)
				} else {
					c.Set(x, y, 11)
				}
			}
		}
	}
}

// removeProtrudingBlackSpurs cleans isolated 1px protruding exterior dark-indigo (1) spurs
// on legs/knees/wings/hair edges.
func removeProtrudingBlackSpurs(c *bakeart.Canvas) {
	dirs := [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			if c.Get(x, y) != 1 {
				continue
			}
			nCnt := 0
			for _, d := range dirs {
				if c.Get(x+d[0], y+d[1]) != 0 {
					nCnt++
				}
			}
			if nCnt <= 1 {
				c.Set(x, y, 0)
			}
		}
	}
}

type pxCluster struct {
	minX, minY int
	maxX, maxY int
	count      int
}

func (cl pxCluster) w() int { return cl.maxX - cl.minX + 1 }
func (cl pxCluster) h() int { return cl.maxY - cl.minY + 1 }

// findColorClusters returns 8-connected components matching pred inside [x0..x1] x [y0..y1],
// sorted left-to-right by minX.
func findColorClusters(c *bakeart.Canvas, x0, y0, x1, y1 int, pred func(uint8) bool) []pxCluster {
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= c.W {
		x1 = c.W - 1
	}
	if y1 >= c.H {
		y1 = c.H - 1
	}
	visited := make([]bool, c.W*c.H)
	var clusters []pxCluster
	var q [][2]int

	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			idx := y*c.W + x
			if visited[idx] || !pred(c.Pix[idx]) {
				continue
			}
			visited[idx] = true
			q = q[:0]
			q = append(q, [2]int{x, y})
			cl := pxCluster{minX: x, maxX: x, minY: y, maxY: y}
			for head := 0; head < len(q); head++ {
				p := q[head]
				cl.count++
				if p[0] < cl.minX {
					cl.minX = p[0]
				}
				if p[0] > cl.maxX {
					cl.maxX = p[0]
				}
				if p[1] < cl.minY {
					cl.minY = p[1]
				}
				if p[1] > cl.maxY {
					cl.maxY = p[1]
				}
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						if dx == 0 && dy == 0 {
							continue
						}
						nx, ny := p[0]+dx, p[1]+dy
						if nx < x0 || ny < y0 || nx > x1 || ny > y1 {
							continue
						}
						nIdx := ny*c.W + nx
						if !visited[nIdx] && pred(c.Pix[nIdx]) {
							visited[nIdx] = true
							q = append(q, [2]int{nx, ny})
						}
					}
				}
			}
			clusters = append(clusters, cl)
		}
	}
	sort.Slice(clusters, func(i, j int) bool {
		return clusters[i].minX < clusters[j].minX
	})
	return clusters
}

// findGirlFaceBox locates Paprika Cat-Girl's peach face region in the upper half of the canvas (48x48 or 64x64).
func findGirlFaceBox(c *bakeart.Canvas) (pxCluster, bool) {
	isFace := func(v uint8) bool {
		return v == 5 || v == 6 || v == 7 || v == 8 || v == 9
	}
	x0 := c.W * 16 / 100
	y0 := c.H * 8 / 100
	x1 := c.W - 3
	// Restrict search to upper 56% of canvas so tucked knees in jump/apex poses never masquerade as the face.
	y1 := c.H * 56 / 100
	minArea := 14
	if c.W >= 64 {
		minArea = 24
	}
	clusters := findColorClusters(c, x0, y0, x1, y1, isFace)
	bestIdx := -1
	bestArea := 0
	for i, cl := range clusters {
		if cl.count > bestArea {
			bestArea = cl.count
			bestIdx = i
		}
	}
	if bestIdx < 0 || bestArea < minArea {
		return pxCluster{}, false
	}
	return clusters[bestIdx], true
}

// stampOpenGirlEye draws a crisp 16-bit anime eye (width 2, 3, or 4; height 3):
//   - Row ey-1: crisp 1px dark-indigo (1) curved upper eyelash
//   - Row ey:   white sclera (12) + emerald iris (9) + crisp 1px dark pupil (1) + catchlight
//   - Row ey+1: luminous lime (8) + emerald (9) lower iris
func stampOpenGirlEye(c *bakeart.Canvas, x0, ey, width int, wideShock bool) {
	if width >= 4 {
		// Upper curved dark-indigo eyelash (4px)
		c.Set(x0, ey-1, 1)
		c.Set(x0+1, ey-1, 1)
		c.Set(x0+2, ey-1, 1)
		c.Set(x0+3, ey-1, 1)
		if wideShock {
			// Wide-open startled sclera with centered iris + dark pupil
			c.Set(x0, ey, 12)
			c.Set(x0+1, ey, 9)
			c.Set(x0+2, ey, 1)
			c.Set(x0+3, ey, 12)
			c.Set(x0, ey+1, 12)
			c.Set(x0+1, ey+1, 8)
			c.Set(x0+2, ey+1, 9)
			c.Set(x0+3, ey+1, 12)
		} else {
			// Grumpy-cute anime eye facing right: sclera, emerald iris, crisp 1px pupil, catchlight
			c.Set(x0, ey, 12)
			c.Set(x0+1, ey, 9)
			c.Set(x0+2, ey, 1)
			c.Set(x0+3, ey, 12)
			c.Set(x0, ey+1, 12)
			c.Set(x0+1, ey+1, 8)
			c.Set(x0+2, ey+1, 9)
			c.Set(x0+3, ey+1, 8)
		}
		return
	}
	if width == 3 {
		// 3px wide anime eye (left eye at 48x48 or 3/4 right eye at 64x64):
		c.Set(x0, ey-1, 1)
		c.Set(x0+1, ey-1, 1)
		c.Set(x0+2, ey-1, 1)
		if wideShock {
			c.Set(x0, ey, 12)
			c.Set(x0+1, ey, 1)
			c.Set(x0+2, ey, 12)
			c.Set(x0, ey+1, 12)
			c.Set(x0+1, ey+1, 8)
			c.Set(x0+2, ey+1, 12)
		} else {
			c.Set(x0, ey, 12)
			c.Set(x0+1, ey, 1)
			c.Set(x0+2, ey, 9)
			c.Set(x0, ey+1, 12)
			c.Set(x0+1, ey+1, 8)
			c.Set(x0+2, ey+1, 9)
		}
		return
	}
	// 2px wide right eye (3/4 perspective near cheek edge at 48x48):
	c.Set(x0, ey-1, 1)
	c.Set(x0+1, ey-1, 1)
	if wideShock {
		c.Set(x0, ey, 12)
		c.Set(x0+1, ey, 1)
		c.Set(x0, ey+1, 8)
		c.Set(x0+1, ey+1, 12)
	} else {
		c.Set(x0, ey, 12)
		c.Set(x0+1, ey, 1)
		c.Set(x0, ey+1, 8)
		c.Set(x0+1, ey+1, 9)
	}
}

func retouchCatGirlEyes(c *bakeart.Canvas, bank string, fIdx int) {
	face, ok := findGirlFaceBox(c)
	if !ok {
		return
	}
	is48 := c.W <= 48

	// Special expression frames first:
	switch {
	case bank == "GIRL IDLE" && fIdx == 5:
		// Half-blink grumpy eyes: symmetric dark upper lash + 1px luminous emerald/lime glint below.
		eyeCl := findColorClusters(c, face.minX, face.minY, face.maxX, face.maxY, func(v uint8) bool { return v == 8 || v == 9 })
		ey := face.minY + (face.h()*46)/100
		lw, rw := 4, 3
		if is48 {
			lw, rw = 3, 2
		}
		lx := face.minX + 1
		rx := face.maxX - rw
		if len(eyeCl) >= 2 {
			ey = (eyeCl[0].minY + eyeCl[len(eyeCl)-1].minY) / 2
			lx = eyeCl[0].minX
			rx = eyeCl[len(eyeCl)-1].minX
		}
		if lx < face.minX+1 {
			lx = face.minX + 1
		}
		if rx+rw-1 > face.maxX {
			rx = face.maxX - rw + 1
		}
		// Clear stray green above lash row to peach 5 so blink reads crisply.
		for x := face.minX; x <= face.maxX; x++ {
			for y := ey - 2; y <= ey+1; y++ {
				if v := c.Get(x, y); v == 8 || v == 9 || v == 12 {
					c.Set(x, y, 5)
				}
			}
		}
		for dx := 0; dx < lw; dx++ {
			c.Set(lx+dx, ey-1, 1)
		}
		c.Set(lx, ey, 12)
		c.Set(lx+1, ey, 8)
		if lw >= 3 {
			c.Set(lx+2, ey, 1)
		}
		if lw >= 4 {
			c.Set(lx+3, ey, 9)
		}
		for dx := 0; dx < rw; dx++ {
			c.Set(rx+dx, ey-1, 1)
		}
		c.Set(rx, ey, 12)
		c.Set(rx+1, ey, 1)
		if rw >= 3 {
			c.Set(rx+2, ey, 8)
		}
		return

	case bank == "GIRL IDLE" && fIdx == 6:
		// Full blink: crisp symmetric dark-indigo curved lash arcs + subtle rose blush.
		ey := face.minY + (face.h()*46)/100
		lx := face.minX + 1
		if is48 {
			rx := face.maxX - 2
			c.Set(lx, ey, 1)
			c.Set(lx+1, ey+1, 1)
			c.Set(lx+2, ey, 1)
			c.Set(rx, ey, 1)
			c.Set(rx+1, ey+1, 1)
			c.Set(rx+2, ey, 1)
			c.Set(lx, ey+2, 7)
			c.Set(rx+1, ey+2, 7)
			return
		}
		rx := face.maxX - 3
		// Left curved blink lash (3px)
		c.Set(lx, ey, 1)
		c.Set(lx+1, ey+1, 1)
		c.Set(lx+2, ey+1, 1)
		c.Set(lx+3, ey, 1)
		// Right curved blink lash (3px)
		c.Set(rx, ey, 1)
		c.Set(rx+1, ey+1, 1)
		c.Set(rx+2, ey, 1)
		// Subtle warm rose blush beneath outer corners
		c.Set(lx, ey+2, 7)
		c.Set(rx+2, ey+2, 7)
		return

	case bank == "GIRL HPY":
		// Joyful happy curved '^ ^' anime eyes + warm blush!
		ey := face.minY + (face.h()*42)/100
		lx := face.minX + 1
		rx := face.maxX - 2
		if !is48 {
			rx = face.maxX - 3
		}
		// Clear any muddy dark dots around eye band before stamping crisp happy arcs
		for y := ey - 1; y <= ey+2; y++ {
			for x := lx; x <= rx+2 && x <= face.maxX; x++ {
				if v := c.Get(x, y); v == 1 || v == 8 || v == 9 {
					c.Set(x, y, 5)
				}
			}
		}
		if is48 {
			c.Set(lx, ey+1, 1)
			c.Set(lx+1, ey, 1)
			c.Set(lx+2, ey+1, 1)
			c.Set(rx, ey+1, 1)
			c.Set(rx+1, ey, 1)
			c.Set(rx+2, ey+1, 1)
			c.Set(lx, ey+2, 7)
			c.Set(rx+1, ey+2, 7)
			return
		}
		// Left happy '^' arc
		c.Set(lx, ey+1, 1)
		c.Set(lx+1, ey, 1)
		c.Set(lx+2, ey, 1)
		c.Set(lx+3, ey+1, 1)
		// Right happy '^' arc
		c.Set(rx, ey+1, 1)
		c.Set(rx+1, ey, 1)
		c.Set(rx+2, ey+1, 1)
		// Rosy cheeks
		c.Set(lx, ey+2, 7)
		c.Set(rx+2, ey+2, 7)
		return

	case bank == "GIRL HURT":
		// Crisp symmetric '> <' anime wince eyes!
		ey := face.minY + (face.h()*42)/100
		lx := face.minX + 1
		rx := face.maxX - 2
		if !is48 {
			rx = face.maxX - 3
		}
		for y := ey - 1; y <= ey+2; y++ {
			for x := lx; x <= rx+2 && x <= face.maxX; x++ {
				if v := c.Get(x, y); v == 1 || v == 8 || v == 9 {
					c.Set(x, y, 5)
				}
			}
		}
		// Left '>'
		c.Set(lx, ey-1, 1)
		c.Set(lx+1, ey, 1)
		if !is48 {
			c.Set(lx+2, ey, 1)
		}
		c.Set(lx, ey+1, 1)
		// Right '<'
		if is48 {
			c.Set(rx+1, ey-1, 1)
			c.Set(rx, ey, 1)
			c.Set(rx+1, ey+1, 1)
		} else {
			c.Set(rx+2, ey-1, 1)
			c.Set(rx, ey, 1)
			c.Set(rx+1, ey, 1)
			c.Set(rx+2, ey+1, 1)
		}
		return
	case bank == "GIRL JUMP" && fIdx >= 2:
		// Calm airborne glide (F2..F3) and Horizontal Flutter-Glide loop (F4..F7):
		// Lock both eyes to the EXACT SAME canonical coordinates matching the sub-pixel
		// face anchor (30.0, 19.0) for 0.00px X/Y head & eye jitter!
		const (
			lx = 27
			rx = 32
			ey = 18
		)
		for y := ey - 2; y <= ey+2; y++ {
			for x := face.minX; x <= face.maxX; x++ {
				if v := c.Get(x, y); v == 8 || v == 9 || v == 12 {
					c.Set(x, y, 5)
				}
			}
		}
		stampOpenGirlEye(c, lx, ey, 3, false)
		stampOpenGirlEye(c, rx, ey, 2, false)
		return
	}
	eyeCl := findColorClusters(c, face.minX-1, face.minY, face.maxX+1, face.maxY, func(v uint8) bool { return v == 8 || v == 9 })
	wideShock := bank == "GIRL WOAH"
	leftW, rightW := 4, 3
	minBridge := 6
	if is48 {
		leftW, rightW = 3, 2
		minBridge = 4
	}

	if len(eyeCl) == 0 {
		// Fallback from face box (rare if 2K eye got slightly covered by bangs)
		ey := face.minY + (face.h()*45)/100
		stampOpenGirlEye(c, face.minX+1, ey, leftW, wideShock)
		stampOpenGirlEye(c, face.maxX-rightW, ey, rightW, wideShock)
		return
	}

	// Single-eye full side profile frame (e.g. GIRL ATK F4)
	if len(eyeCl) == 1 && eyeCl[0].w() <= 5 {
		cl := eyeCl[0]
		ey := cl.minY + 1
		if cl.h() <= 2 {
			ey = cl.minY
		}
		x0 := cl.minX
		if x0+leftW-1 > face.maxX {
			x0 = face.maxX - leftW + 1
		}
		minFaceW := 11
		minGap := 5
		if is48 {
			minFaceW = 8
			minGap = 3
		}
		// Check if there's enough face width to the left or right for a second eye
		if face.w() >= minFaceW && cl.minX-face.minX >= minGap {
			// Right eye was detected; place left eye symmetrically
			stampOpenGirlEye(c, face.minX+1, ey, leftW, wideShock)
			stampOpenGirlEye(c, cl.minX, ey, rightW, wideShock)
			return
		}
		if face.w() >= minFaceW && face.maxX-cl.maxX >= minGap {
			// Left eye was detected; place right eye symmetrically
			stampOpenGirlEye(c, cl.minX, ey, leftW, wideShock)
			stampOpenGirlEye(c, face.maxX-rightW, ey, rightW, wideShock)
			return
		}
		stampOpenGirlEye(c, x0, ey, leftW, wideShock)
		return
	}

	// Two-eye 3/4 view (standard across nearly all frames):
	leftCl := eyeCl[0]
	rightCl := eyeCl[len(eyeCl)-1]
	// Align both eyes to the exact same horizontal eye row for crisp symmetry!
	eyL := leftCl.minY + 1
	if leftCl.h() <= 2 {
		eyL = leftCl.minY
	}
	eyR := rightCl.minY + 1
	if rightCl.h() <= 2 {
		eyR = rightCl.minY
	}
	ey := (eyL + eyR) / 2

	lx := leftCl.minX
	if !is48 && lx > face.minX+3 {
		lx--
	}
	rx := rightCl.minX
	// Ensure clean peach nose bridge between left and right eye
	if rx < lx+minBridge {
		rx = lx + minBridge
	}
	rw := rightW
	if !is48 && rx+3 <= face.maxX && rightCl.w() >= 3 {
		rw = 4
	} else if is48 && rx+2 <= face.maxX && rightCl.w() >= 3 {
		rw = 3
	}
	if rx+rw-1 > face.maxX {
		rw = rightW
		if rx+rw-1 > face.maxX {
			rx = face.maxX - rw + 1
		}
	}

	// Clear any stray green halo pixel right on the lash row (ey-1) inside the eye span
	// so the crisp 1px dark eyelash cleanly caps each eye.
	for x := lx; x < lx+leftW; x++ {
		if v := c.Get(x, ey-2); v == 8 || v == 9 {
			c.Set(x, ey-2, 5)
		}
	}
	for x := rx; x < rx+rw; x++ {
		if v := c.Get(x, ey-2); v == 8 || v == 9 {
			c.Set(x, ey-2, 5)
		}
	}

	stampOpenGirlEye(c, lx, ey, leftW, wideShock)
	stampOpenGirlEye(c, rx, ey, rw, wideShock)
}

// retouchPureCatEyes surgically sharpens Pure Cat's yellow-green eyes with crisp pupils/catchlights
// and adds readable blink/happy curves on closed-eye frames (CAT IDLE F6, CARRY IDL F3/F6).
func retouchPureCatEyes(c *bakeart.Canvas, bank string, fIdx int) {
	// Closed-eye blink/happy frames on Pure Cat:
	if (bank == "CAT IDLE" && fIdx == 6) || (bank == "CARRY IDL" && (fIdx == 3 || fIdx == 6)) {
		// Dynamically find the cat's dark fur vertical span (excluding golden halo & white wings)
		// so blink arcs sit accurately regardless of cute-kitten scale height inside 56x48.
		furMinY, furMaxY := c.H, -1
		for y := 0; y < c.H; y++ {
			for x := 22; x < c.W; x++ {
				v := c.Get(x, y)
				if v == 2 || v == 3 {
					if y < furMinY {
						furMinY = y
					}
					if y > furMaxY {
						furMaxY = y
					}
				}
			}
		}
		if furMaxY < furMinY {
			return
		}
		furH := furMaxY - furMinY + 1
		headY1 := furMinY + (furH*55)/100
		head := findColorClusters(c, 24, furMinY, 53, headY1, func(v uint8) bool { return v == 2 || v == 3 })
		if len(head) == 0 {
			return
		}
		h := head[0]
		for _, cl := range head[1:] {
			if cl.count > h.count {
				h = cl
			}
		}
		ey := h.minY + (h.h()*48)/100
		cx := (h.minX + h.maxX) / 2
		lx := cx - 2
		rx := cx + 2
		if bank == "CARRY IDL" {
			ey = h.minY + (h.h()*48)/100
			lx = cx - 1
			rx = cx + 3
		}
		if rx+2 > h.maxX {
			rx = h.maxX - 2
		}
		if lx < h.minX+1 {
			lx = h.minX + 1
		}
		// Crisp readable dark-indigo blink arc with subtle slate-indigo (4) highlight directly above
		// and tiny rose blush (7) beneath outer corners so closed eyes read clearly on dark void fur!
		if bank == "CARRY IDL" {
			// Joyful curved '^ ^' happy eyes while carrying paper ball
			c.Set(lx, ey+1, 4)
			c.Set(lx+1, ey, 4)
			c.Set(lx+2, ey+1, 4)
			c.Set(lx+1, ey+1, 1)

			c.Set(rx, ey+1, 4)
			c.Set(rx+1, ey, 4)
			c.Set(rx+2, ey+1, 4)
			c.Set(rx+1, ey+1, 1)
		} else {
			// Peaceful horizontal blink arc
			c.Set(lx, ey, 4)
			c.Set(lx+1, ey, 4)
			c.Set(lx+2, ey, 4)
			c.Set(lx, ey+1, 1)
			c.Set(lx+1, ey+1, 1)
			c.Set(lx+2, ey+1, 1)

			c.Set(rx, ey, 4)
			c.Set(rx+1, ey, 4)
			c.Set(rx+2, ey, 4)
			c.Set(rx, ey+1, 1)
			c.Set(rx+1, ey+1, 1)
			c.Set(rx+2, ey+1, 1)
		}
		c.Set(lx, ey+2, 7)
		c.Set(rx+2, ey+2, 7)
		return
	}

	// Open-eye frames: sharpen existing lime/emerald eye clusters with 1px dark pupil + 1px white catchlight,
	// keeping the lower iris row luminous lime/emerald (8/9) so eyes never split in half.
	eyeCl := findColorClusters(c, 16, 8, 54, 42, func(v uint8) bool { return v == 8 || v == 9 })
	for _, cl := range eyeCl {
		if cl.count < 2 {
			continue
		}
		px := cl.minX + cl.w()/2
		py := cl.minY
		if cl.h() >= 2 {
			c.Set(px, py, 1) // crisp 1px dark pupil on upper iris row
			if px-1 >= cl.minX {
				c.Set(px-1, py, 12) // bright white catchlight
				if c.Get(px-1, py+1) != 8 && c.Get(px-1, py+1) != 9 {
					c.Set(px-1, py+1, 8)
				}
			}
			// Keep lower iris luminous lime (8) directly under pupil so eye stays cohesive
			c.Set(px, py+1, 8)
		} else if cl.w() >= 3 {
			c.Set(px, py, 1)
			c.Set(cl.minX, py, 12)
		}
	}
}

// enhanceCompanionEars adds subtle inner-ear triangle pixels (slate 3 + soft pink B)
// inside the two pointed ears of Shoyu and Sophie so ears read crisply against dark fur.
func enhanceCompanionEars(c *bakeart.Canvas, isSophie bool) {
	type earTip struct{ x, y int }
	var peaks []earTip
	for x := 8; x < c.W-2; x++ {
		for y := 0; y <= 8; y++ {
			v := c.Get(x, y)
			if v == 2 || v == 3 || v == 1 {
				if c.Get(x, y-1) == 0 {
					peaks = append(peaks, earTip{x, y})
				}
				break
			}
		}
	}
	if len(peaks) < 2 {
		return
	}
	bestLeft := peaks[0]
	bestRight := peaks[len(peaks)-1]
	midX := (bestLeft.x + bestRight.x) / 2
	for _, p := range peaks {
		if p.x <= midX && p.y < bestLeft.y {
			bestLeft = p
		}
		if p.x > midX && p.y < bestRight.y {
			bestRight = p
		}
	}
	if bestRight.x-bestLeft.x < 4 {
		return
	}

	stampEar := func(tip earTip, rightSide bool) {
		if isSophie {
			// Ensure pointed dark ear tip clearly shows above/beside pink bow
			c.Set(tip.x, tip.y, 2)
			if c.Get(tip.x, tip.y+1) == 2 || c.Get(tip.x, tip.y+1) == 3 {
				c.Set(tip.x, tip.y+1, 3)
			}
			inX := tip.x + 1
			if rightSide {
				inX = tip.x - 1
			}
			if v := c.Get(inX, tip.y+2); v == 2 || v == 3 {
				c.Set(inX, tip.y+2, 11)
			}
		} else {
			// Shoyu: crisp slate (3) + tiny soft pink (11) inner-ear triangle
			c.Set(tip.x, tip.y+1, 3)
			inX := tip.x + 1
			if rightSide {
				inX = tip.x - 1
			}
			if v := c.Get(inX, tip.y+2); v == 2 || v == 3 {
				c.Set(inX, tip.y+2, 11)
			}
			if v := c.Get(tip.x, tip.y+2); v == 2 {
				c.Set(tip.x, tip.y+2, 3)
			}
		}
	}
	stampEar(bestLeft, false)
	stampEar(bestRight, true)
}

func retouchShoyu(c *bakeart.Canvas, fIdx int) {
	// 1. Clean any stray gray (3) smudge right between Shoyu's eyes on F7 back to dark fur (2).
	if fIdx == 7 {
		for y := 7; y <= 10; y++ {
			for x := 22; x <= 29; x++ {
				if c.Get(x, y) == 3 {
					c.Set(x, y, 2)
				}
			}
		}
	}

	// 2. Crisp inner-ear triangles so ears stand out against dark fur.
	enhanceCompanionEars(c, false)

	// 3. Eyes:
	if fIdx == 1 || fIdx == 6 || fIdx == 7 {
		// Blink (F1) and Happy Sit (F6, F7): crisp curved arcs matching Pure Cat's style (no beady bright dots!).
		headCl := findColorClusters(c, 14, 3, 36, 15, func(v uint8) bool { return v == 2 || v == 3 })
		if len(headCl) == 0 {
			return
		}
		h := headCl[0]
		for _, cl := range headCl[1:] {
			if cl.count > h.count {
				h = cl
			}
		}
		ey := 8
		if fIdx == 1 {
			ey = 9
		}
		cx := (h.minX + h.maxX) / 2
		lx := cx - 3
		rx := cx + 2
		if rx+2 > h.maxX-1 {
			rx = h.maxX - 3
		}
		if lx < h.minX+2 {
			lx = h.minX + 2
		}

		if fIdx == 1 {
			// Peaceful blink: soft slate-indigo (3) upper lid over crisp dark (1) curved lash + rosy blush
			c.Set(lx, ey, 3)
			c.Set(lx+1, ey, 3)
			c.Set(lx+2, ey, 3)
			c.Set(lx, ey+1, 1)
			c.Set(lx+1, ey+1, 1)
			c.Set(lx+2, ey+1, 1)

			c.Set(rx, ey, 3)
			c.Set(rx+1, ey, 3)
			c.Set(rx+2, ey, 3)
			c.Set(rx, ey+1, 1)
			c.Set(rx+1, ey+1, 1)
			c.Set(rx+2, ey+1, 1)

			c.Set(lx, ey+2, 9)
			c.Set(rx+2, ey+2, 9)
		} else {
			// Joyful happy curved '^ ^' eyes: clean slate-indigo (3) arc over dark (1) + rosy cheeks + smile
			c.Set(lx, ey+1, 3)
			c.Set(lx+1, ey, 3)
			c.Set(lx+2, ey+1, 3)
			c.Set(lx+1, ey+1, 1)

			c.Set(rx, ey+1, 3)
			c.Set(rx+1, ey, 3)
			c.Set(rx+2, ey+1, 3)
			c.Set(rx+1, ey+1, 1)

			// Warm rosy cheeks
			c.Set(lx, ey+2, 9)
			c.Set(rx+2, ey+2, 9)
			// Cute happy pink mouth centered below eyes
			mx := (lx + rx + 2) / 2
			c.Set(mx, ey+2, 11)
			c.Set(mx, ey+3, 9)
		}
		return
	}

	// Open-eye frames (F0, F2..F5): cohesive glowing amber (6/7) cat eye with 1px dark (1) pupil + 1px white (4) catchlight!
	eyeCl := findColorClusters(c, 16, 5, 38, 15, func(v uint8) bool { return v == 6 || v == 7 || v == 8 })
	for _, cl := range eyeCl {
		if cl.count < 2 {
			continue
		}
		px := cl.minX + cl.w()/2
		py := cl.minY
		for y := cl.minY; y <= cl.maxY; y++ {
			for x := cl.minX; x <= cl.maxX; x++ {
				if c.Get(x, y) == 8 {
					c.Set(x, y, 7)
				}
			}
		}
		// Trim stray 4th horizontal fringe pixel on wide clusters so eyes stay crisp 3x2 anime ovals.
		if cl.w() >= 4 {
			for y := cl.minY; y <= cl.maxY; y++ {
				if v := c.Get(cl.minX, y); v == 6 || v == 7 {
					c.Set(cl.minX, y, 2)
				}
			}
			cl.minX++
			px = cl.minX + cl.w()/2
		}
		// Upper row: white catchlight + crisp dark pupil + amber iris
		c.Set(px, py, 1)
		if px-1 >= cl.minX {
			c.Set(px-1, py, 4)
		}
		if px+1 <= cl.maxX {
			c.Set(px+1, py, 7)
		}
		// Lower row: solid glowing gold/amber iris (keeps eye cohesive, never split into two bars!)
		if cl.h() >= 2 {
			c.Set(px, py+1, 6)
			if px-1 >= cl.minX {
				c.Set(px-1, py+1, 7)
			}
			if px+1 <= cl.maxX {
				c.Set(px+1, py+1, 6)
			}
		}
	}
}

func retouchSophie(c *bakeart.Canvas, fIdx int) {
	// 1. Surgical 3-tone touchup on Sophie's pink bow (center knot crimson 10 + crisp top highlight 11)
	// without recoloring the whole bow so >= 94% of real 2K pixels stay untouched.
	bowCl := findColorClusters(c, 12, 0, 38, 12, func(v uint8) bool { return v == 9 || v == 10 || v == 11 })
	if len(bowCl) > 0 {
		bMinX, bMaxX, bMinY, bMaxY := 99, -1, 99, -1
		for _, cl := range bowCl {
			if cl.minX < bMinX {
				bMinX = cl.minX
			}
			if cl.maxX > bMaxX {
				bMaxX = cl.maxX
			}
			if cl.minY < bMinY {
				bMinY = cl.minY
			}
			if cl.maxY > bMaxY {
				bMaxY = cl.maxY
			}
		}
		cx := (bMinX + bMaxX) / 2
		cy := (bMinY + bMaxY) / 2
		// Sculpted 2px center bow knot (10 = crimson) + 2px top highlight lobes (11 = pastel pink)
		if v := c.Get(cx, cy); v == 9 || v == 11 {
			c.Set(cx, cy, 10)
		}
		if v := c.Get(cx, cy+1); v == 9 || v == 11 {
			c.Set(cx, cy+1, 10)
		}
		if bMinX+1 < cx && (c.Get(bMinX+1, bMinY) == 9 || c.Get(bMinX+1, bMinY) == 10) {
			c.Set(bMinX+1, bMinY, 11)
		}
		if bMaxX-1 > cx && (c.Get(bMaxX-1, bMinY) == 9 || c.Get(bMaxX-1, bMinY) == 10) {
			c.Set(bMaxX-1, bMinY, 11)
		}
		// Ensure BOTH dark pointed ear tips peek cleanly above/beside the bow!
		if bMinY > 0 {
			// Left ear tip above left-upper edge of bow
			lx := bMinX + 1
			if c.Get(lx, bMinY-1) == 0 && c.Get(lx-1, bMinY-1) == 0 {
				c.Set(lx, bMinY-1, 2)
			}
			// Right ear tip above right-upper edge of bow
			rx := bMaxX - 1
			if c.Get(rx, bMinY-1) == 0 && c.Get(rx+1, bMinY-1) == 0 {
				c.Set(rx, bMinY-1, 2)
			}
		}
	}

	// 2. Crisp pointed ear tips & inner-ear accents clearly visible above/beside bow.
	enhanceCompanionEars(c, true)

	// 3. Eyes:
	if fIdx == 1 || fIdx == 6 || fIdx == 7 {
		// Blink (F1) and Happy Sit (F6, F7): centered readable curves + rosy blush (NEVER dark-on-dark!).
		headCl := findColorClusters(c, 12, 4, 36, 16, func(v uint8) bool { return v == 2 || v == 3 })
		if len(headCl) == 0 {
			return
		}
		h := headCl[0]
		for _, cl := range headCl[1:] {
			if cl.count > h.count {
				h = cl
			}
		}
		ey := 9
		cx := (h.minX + h.maxX) / 2
		lx := cx - 3
		rx := cx + 1
		if lx < h.minX+2 {
			lx = h.minX + 2
		}
		if rx+2 > h.maxX-1 {
			rx = h.maxX - 3
		}

		if fIdx == 1 {
			// Peaceful blink: soft slate-indigo (3) upper lid over crisp dark (1) lash + rosy blush (no beady white dots!)
			c.Set(lx, ey, 3)
			c.Set(lx+1, ey, 3)
			c.Set(lx+2, ey, 3)
			c.Set(lx, ey+1, 1)
			c.Set(lx+1, ey+1, 1)
			c.Set(lx+2, ey+1, 1)

			c.Set(rx, ey, 3)
			c.Set(rx+1, ey, 3)
			c.Set(rx+2, ey, 3)
			c.Set(rx, ey+1, 1)
			c.Set(rx+1, ey+1, 1)
			c.Set(rx+2, ey+1, 1)

			c.Set(lx, ey+2, 9)
			c.Set(rx+2, ey+2, 9)
		} else {
			// Joyful happy curved '^ ^' eyes: clean slate-indigo (3) arc over dark (1) + rosy pink cheeks (+ cute smile on F7)
			c.Set(lx, ey+1, 3)
			c.Set(lx+1, ey, 3)
			c.Set(lx+2, ey+1, 3)
			c.Set(lx+1, ey+1, 1)

			c.Set(rx, ey+1, 3)
			c.Set(rx+1, ey, 3)
			c.Set(rx+2, ey+1, 3)
			c.Set(rx+1, ey+1, 1)

			c.Set(lx, ey+2, 9)
			c.Set(rx+2, ey+2, 9)
			if fIdx == 7 {
				mx := (lx + rx + 2) / 2
				c.Set(mx, ey+2, 11)
				c.Set(mx, ey+3, 9)
			}
		}
		return
	}

	// Open-eye frames (F0, F2..F5): cohesive glowing emerald (12/13) eyes with crisp dark (1) pupil + white (4) catchlight!
	// ZERO flat green '+' crosses!
	eyeCl := findColorClusters(c, 14, 5, 38, 16, func(v uint8) bool { return v == 12 || v == 13 })
	for _, cl := range eyeCl {
		if cl.count < 2 {
			continue
		}
		topY := cl.minY
		if cl.h() >= 3 {
			// Trim stray single top '+' spike back to dark fur 2
			topCnt := 0
			for xx := cl.minX; xx <= cl.maxX; xx++ {
				if v := c.Get(xx, cl.minY); v == 12 || v == 13 {
					topCnt++
				}
			}
			if topCnt == 1 {
				for xx := cl.minX; xx <= cl.maxX; xx++ {
					if v := c.Get(xx, cl.minY); v == 12 || v == 13 {
						c.Set(xx, cl.minY, 2)
					}
				}
				topY = cl.minY + 1
			}
		}
		px := cl.minX + cl.w()/2
		// Upper row: bright white catchlight (4) + crisp 1px dark pupil (1) + deep emerald (13)
		c.Set(px, topY, 1)
		if px-1 >= cl.minX {
			c.Set(px-1, topY, 4)
		}
		if px+1 <= cl.maxX {
			c.Set(px+1, topY, 13)
		}
		// Lower row: solid luminous emerald iris (12/13) so eye is cohesive and gleaming!
		c.Set(px, topY+1, 12)
		if px-1 >= cl.minX {
			c.Set(px-1, topY+1, 12)
		}
		if px+1 <= cl.maxX {
			c.Set(px+1, topY+1, 13)
		}
	}
}

// ensureFlatFootContact ensures grounded frames never balance on a single 1px pixel on bottom row (y = H-1).
func ensureFlatFootContact(c *bakeart.Canvas, bank string) {
	yBot := c.H - 1
	yAbove := c.H - 2
	if yAbove < 0 {
		return
	}

	// Scan horizontal non-zero runs on bottom row yBot.
	x := 0
	for x < c.W {
		if c.Get(x, yBot) == 0 {
			x++
			continue
		}
		start := x
		for x < c.W && c.Get(x, yBot) != 0 {
			x++
		}
		end := x - 1
		runLen := end - start + 1

		// If a grounded foot touches yBot with only 1 pixel, widen to a clean 2-3px flat sole
		// matching the real foot pixels directly above it.
		if runLen < 2 {
			col := c.Get(start, yBot)
			if strings.HasPrefix(bank, "GIRL") && (col == 1 || col == 2) {
				col = 6 // warm bare-foot peach tone
				c.Set(start, yBot, col)
			}
			// Prefer expanding toward the side that has opaque foot pixels at yAbove.
			if start+1 < c.W && c.Get(start+1, yAbove) != 0 {
				c.Set(start+1, yBot, col)
				if start+2 < c.W && c.Get(start+2, yAbove) != 0 {
					c.Set(start+2, yBot, col)
				}
			} else if start-1 >= 0 && c.Get(start-1, yAbove) != 0 {
				c.Set(start-1, yBot, col)
				if start-2 >= 0 && c.Get(start-2, yAbove) != 0 {
					c.Set(start-2, yBot, col)
				}
			} else if start+1 < c.W {
				c.Set(start+1, yBot, col)
			} else if start-1 >= 0 {
				c.Set(start-1, yBot, col)
			}
		}
	}
}
