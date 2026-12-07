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
	"image"
	"image/color"
)

// removeEdgeSlivers removes small 4-connected opaque components (area <= maxSliverArea)
// touching any of the four borders of alphaMask (indexed [y][x]).
// Returns the total number of masked pixels removed.
func removeEdgeSlivers(alphaMask [][]bool, maxSliverArea int) int {
	h := len(alphaMask)
	if h == 0 {
		return 0
	}
	w := len(alphaMask[0])
	if w == 0 {
		return 0
	}

	visited := make([]bool, w*h)
	var queue [][2]int
	removed := 0
	dirs := [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !alphaMask[y][x] || visited[y*w+x] {
				continue
			}
			visited[y*w+x] = true
			queue = queue[:0]
			queue = append(queue, [2]int{x, y})
			touchEdge := false

			for head := 0; head < len(queue); head++ {
				p := queue[head]
				if p[0] == 0 || p[0] == w-1 || p[1] == 0 || p[1] == h-1 {
					touchEdge = true
				}
				for _, d := range dirs {
					nx, ny := p[0]+d[0], p[1]+d[1]
					if nx < 0 || ny < 0 || nx >= w || ny >= h {
						continue
					}
					nidx := ny*w + nx
					if !visited[nidx] && alphaMask[ny][nx] {
						visited[nidx] = true
						queue = append(queue, [2]int{nx, ny})
					}
				}
			}

			if touchEdge && len(queue) <= maxSliverArea {
				for _, p := range queue {
					alphaMask[p[1]][p[0]] = false
					removed++
				}
			}
		}
	}
	return removed
}

// RemoveEdgeSliversNRGBA strips small edge-touching alpha slivers directly on an *image.NRGBA.
func RemoveEdgeSliversNRGBA(img *image.NRGBA, maxSliverArea int) int {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	mask := make([][]bool, h)
	for y := 0; y < h; y++ {
		mask[y] = make([]bool, w)
		for x := 0; x < w; x++ {
			mask[y][x] = img.NRGBAAt(b.Min.X+x, b.Min.Y+y).A >= 128
		}
	}
	removed := removeEdgeSlivers(mask, maxSliverArea)
	if removed > 0 {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if !mask[y][x] {
					img.SetNRGBA(b.Min.X+x, b.Min.Y+y, color.NRGBA{0, 0, 0, 0})
				}
			}
		}
	}
	return removed
}
