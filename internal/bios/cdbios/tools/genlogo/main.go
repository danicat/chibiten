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

// Command genlogo bakes docs/assets/chibiten_logo.png into a 3-palette (up to
// 46-color) Mega Drive RGB333 tile bank + nametable compressed with ZX0.
package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"

	"github.com/danicat/chibiten/internal/bake"
)

const (
	targetCols = 38 // 304 px wide (centered on 320 px H40 display -> 8 px margins)
	targetRows = 16 // 128 px tall (leaves 96 px / 12 rows for header + menu)
	targetW    = targetCols * 8
	targetH    = targetRows * 8
	numPals    = 3 // VDP palettes 0, 1, 2 (palette 3 reserved for BIOS UI chrome)
	colorsPerP = 15
)

type rgb3 struct {
	r, g, b uint8 // 0..7 Mega Drive RGB333
}

type rgb8 struct {
	r, g, b uint8
}

func (c rgb3) to8() rgb8 {
	// Mega Drive VDP 3-bit DAC levels (0..7 -> 0, 36, 73, 109, 146, 182, 219, 255).
	lut := [8]uint8{0, 36, 73, 109, 146, 182, 219, 255}
	return rgb8{lut[c.r], lut[c.g], lut[c.b]}
}

func quant3(v uint8) uint8 {
	q := (int(v)*7 + 127) / 255
	if q < 0 {
		return 0
	}
	if q > 7 {
		return 7
	}
	return uint8(q)
}

func dist2(a, b rgb8) int {
	dr := int(a.r) - int(b.r)
	dg := int(a.g) - int(b.g)
	db := int(a.b) - int(b.b)
	// Perceptual weighting (2*R^2 + 4*G^2 + 3*B^2) keeps skin, sky, and gold crisp.
	return 2*dr*dr + 4*dg*dg + 3*db*db
}

func main() {
	repoRoot := findRepoRoot()
	srcPath := filepath.Join(repoRoot, "docs", "assets", "chibiten_logo.png")
	outPath := filepath.Join(repoRoot, "internal", "bios", "cdbios", "logo_gen.go")

	f, err := os.Open(srcPath)
	if err != nil {
		fatalf("open %s: %v", srcPath, err)
	}
	defer func() { _ = f.Close() }()

	img, _, err := image.Decode(f)
	if err != nil {
		fatalf("decode %s: %v", srcPath, err)
	}

	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	// Flood-fill exterior near-white background from the image edges so interior
	// whites (cloud, wings, robe, eye highlights) remain opaque.
	bgMask := make([]bool, w*h)
	isNearWhite := func(x, y int) bool {
		r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
		if a>>8 < 128 {
			return true
		}
		return (r>>8) >= 244 && (g>>8) >= 244 && (bl>>8) >= 244
	}
	type pt struct{ x, y int }
	queue := make([]pt, 0, w*2+h*2)
	push := func(x, y int) {
		if x < 0 || y < 0 || x >= w || y >= h {
			return
		}
		idx := y*w + x
		if bgMask[idx] || !isNearWhite(x, y) {
			return
		}
		bgMask[idx] = true
		queue = append(queue, pt{x, y})
	}
	for x := 0; x < w; x++ {
		push(x, 0)
		push(x, h-1)
	}
	for y := 0; y < h; y++ {
		push(0, y)
		push(w-1, y)
	}
	for head := 0; head < len(queue); head++ {
		p := queue[head]
		push(p.x-1, p.y)
		push(p.x+1, p.y)
		push(p.x, p.y-1)
		push(p.x, p.y+1)
	}

	// Find tight bounding box of non-background pixels.
	minX, minY := w, h
	maxX, maxY := 0, 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !bgMask[y*w+x] {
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
	if minX > maxX || minY > maxY {
		fatalf("input image has no foreground pixels after background removal")
	}
	cropW := maxX - minX + 1
	cropH := maxY - minY + 1

	// Scale to fit targetW x targetH preserving aspect ratio, centered.
	scaleX := float64(targetW) / float64(cropW)
	scaleY := float64(targetH) / float64(cropH)
	scale := math.Min(scaleX, scaleY)
	scaledW := int(math.Round(float64(cropW) * scale))
	scaledH := int(math.Round(float64(cropH) * scale))
	offX := (targetW - scaledW) / 2
	offY := (targetH - scaledH) / 2

	// Box-filter downsample into targetW x targetH RGBA grid (opaque flag + rgb8).
	type pix struct {
		opaque bool
		c      rgb8
	}
	grid := make([]pix, targetW*targetH)
	for dy := 0; dy < targetH; dy++ {
		for dx := 0; dx < targetW; dx++ {
			sx0 := float64(dx-offX) / scale
			sx1 := float64(dx-offX+1) / scale
			sy0 := float64(dy-offY) / scale
			sy1 := float64(dy-offY+1) / scale
			if sx1 <= 0 || sy1 <= 0 || sx0 >= float64(cropW) || sy0 >= float64(cropH) {
				continue
			}
			ix0 := max(0, int(math.Floor(sx0)))
			ix1 := min(cropW-1, int(math.Floor(sx1)))
			iy0 := max(0, int(math.Floor(sy0)))
			iy1 := min(cropH-1, int(math.Floor(sy1)))

			var sumR, sumG, sumB, opCount, total int
			for sy := iy0; sy <= iy1; sy++ {
				for sx := ix0; sx <= ix1; sx++ {
					ox := minX + sx
					oy := minY + sy
					total++
					if bgMask[oy*w+ox] {
						continue
					}
					r, g, bl, _ := img.At(b.Min.X+ox, b.Min.Y+oy).RGBA()
					sumR += int(r >> 8)
					sumG += int(g >> 8)
					sumB += int(bl >> 8)
					opCount++
				}
			}
			if opCount*2 >= total && opCount > 0 {
				grid[dy*targetW+dx] = pix{
					opaque: true,
					c: rgb8{
						r: uint8(sumR / opCount),
						g: uint8(sumG / opCount),
						b: uint8(sumB / opCount),
					},
				}
			}
		}
	}

	// Build tile list (each tile has 64 pixels).
	numTiles := targetCols * targetRows
	tilePal := make([]int, numTiles)

	// Initial heuristic split by column so the 3 palettes start well-separated:
	// Pal 0: left half (mascot upper/hair/skin/eyes/robe)
	// Pal 1: mascot lower/cloud/wings
	// Pal 2: right half (CHIBITEN chrome-blue-to-gold wordmark)
	for ty := 0; ty < targetRows; ty++ {
		for tx := 0; tx < targetCols; tx++ {
			tIdx := ty*targetCols + tx
			switch {
			case tx >= 15:
				tilePal[tIdx] = 2
			case ty >= 9:
				tilePal[tIdx] = 1
			default:
				tilePal[tIdx] = 0
			}
		}
	}

	// Iterative optimization:
	// 1. Given tile->palette assignments, build optimal 15-color RGB333 palette per group.
	// 2. Reassign each tile to the palette with lowest total perceptual error.
	var palettes [numPals][16]rgb3
	for iter := 0; iter < 12; iter++ {
		for p := 0; p < numPals; p++ {
			hist := make(map[rgb3]int)
			for ty := 0; ty < targetRows; ty++ {
				for tx := 0; tx < targetCols; tx++ {
					if tilePal[ty*targetCols+tx] != p {
						continue
					}
					for py := 0; py < 8; py++ {
						for px := 0; px < 8; px++ {
							pxVal := grid[(ty*8+py)*targetW+(tx*8+px)]
							if !pxVal.opaque {
								continue
							}
							c3 := rgb3{quant3(pxVal.c.r), quant3(pxVal.c.g), quant3(pxVal.c.b)}
							hist[c3]++
						}
					}
				}
			}
			palettes[p] = buildPalette15(hist)
		}

		changed := 0
		for ty := 0; ty < targetRows; ty++ {
			for tx := 0; tx < targetCols; tx++ {
				bestP := 0
				bestErr := math.MaxInt
				for p := 0; p < numPals; p++ {
					errSum := 0
					for py := 0; py < 8; py++ {
						for px := 0; px < 8; px++ {
							pxVal := grid[(ty*8+py)*targetW+(tx*8+px)]
							if !pxVal.opaque {
								continue
							}
							_, d := nearestColor(pxVal.c, palettes[p])
							errSum += d
						}
					}
					if errSum < bestErr {
						bestErr = errSum
						bestP = p
					}
				}
				tIdx := ty*targetCols + tx
				if tilePal[tIdx] != bestP {
					tilePal[tIdx] = bestP
					changed++
				}
			}
		}
		if changed == 0 {
			break
		}
	}

	// Encode 4bpp tiles and deduplicate (including HFlip/VFlip matches!).
	type tileKey [32]byte
	uniqueTiles := make([]tileKey, 0, 300)
	tileIndex := make(map[tileKey]uint16, 300)

	// Nametable entry: bits 15=prio(0), 14-13=pal, 12=vflip, 11=hflip, 10-0=local tile idx+1 (0=empty).
	// We store 0 for completely transparent tiles.
	nameTable := make([]uint16, numTiles)
	nonEmptyCells := 0

	for ty := 0; ty < targetRows; ty++ {
		for tx := 0; tx < targetCols; tx++ {
			tIdx := ty*targetCols + tx
			p := tilePal[tIdx]
			var raw [32]byte
			empty := true
			for py := 0; py < 8; py++ {
				for px := 0; px < 8; px++ {
					pxVal := grid[(ty*8+py)*targetW+(tx*8+px)]
					var col uint8
					if pxVal.opaque {
						col, _ = nearestColor(pxVal.c, palettes[p])
						empty = false
					}
					idx := py*4 + px/2
					if px&1 == 0 {
						raw[idx] |= col << 4
					} else {
						raw[idx] |= col
					}
				}
			}
			if empty {
				nameTable[tIdx] = 0
				continue
			}
			nonEmptyCells++

			// Check exact, HFlip, VFlip, HVFlip against existing unique tiles.
			found := false
			var localIdx uint16
			var hFlip, vFlip bool
			candidates := [4]struct {
				t      tileKey
				hf, vf bool
			}{
				{raw, false, false},
				{flipTileH(raw), true, false},
				{flipTileV(raw), false, true},
				{flipTileV(flipTileH(raw)), true, true},
			}
			for _, cand := range candidates {
				if idx, ok := tileIndex[cand.t]; ok {
					localIdx = idx
					hFlip = cand.hf
					vFlip = cand.vf
					found = true
					break
				}
			}
			if !found {
				localIdx = uint16(len(uniqueTiles)) + 1 // 1-based offset from tileLogoBase
				uniqueTiles = append(uniqueTiles, raw)
				tileIndex[raw] = localIdx
			}

			var cell uint16 = localIdx | (uint16(p&3) << 13)
			if hFlip {
				cell |= 1 << 11
			}
			if vFlip {
				cell |= 1 << 12
			}
			nameTable[tIdx] = cell
		}
	}

	// Flatten unique tiles and compress with ZX0.
	rawTileBytes := make([]byte, len(uniqueTiles)*32)
	for i, t := range uniqueTiles {
		copy(rawTileBytes[i*32:], t[:])
	}
	zx0Bytes, err := bake.CompressZX0(rawTileBytes)
	if err != nil {
		fatalf("CompressZX0: %v", err)
	}

	// Count total unique RGB333 colors across all 3 palettes.
	uniqColors := make(map[rgb3]struct{})
	for p := 0; p < numPals; p++ {
		for i := 1; i < 16; i++ {
			uniqColors[palettes[p][i]] = struct{}{}
		}
	}

	// Emit Strict Hardware Go source file.
	var out bytes.Buffer
	out.WriteString(`// Copyright 2026 Daniela Petruzalek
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

// Code generated by internal/bios/cdbios/tools/genlogo from docs/assets/chibiten_logo.png. DO NOT EDIT.

package main

const (
`)
	fmt.Fprintf(&out, "\tlogoCols          = %d\n", targetCols)
	fmt.Fprintf(&out, "\tlogoRows          = %d\n", targetRows)
	fmt.Fprintf(&out, "\tlogoUniqueTiles   = %d\n", len(uniqueTiles))
	fmt.Fprintf(&out, "\tlogoRawTileBytes  = %d\n", len(rawTileBytes))
	fmt.Fprintf(&out, "\tlogoNametableBytes = %d\n", len(nameTable)*2)
	fmt.Fprintf(&out, "\tlogoZX0Bytes      = %d\n", len(zx0Bytes))
	fmt.Fprintf(&out, "\tlogoUniqueColors  = %d\n", len(uniqColors)+1) // +1 transparent
	out.WriteString(")\n\n")

	// Emit 3 VDP palettes (RGB333, 0..7 per channel).
	out.WriteString("// logoPalettes holds VDP Palettes 0..2 (up to 46 simultaneous RGB333 colors).\n")
	out.WriteString("var logoPalettes = [3][16][3]uint8{\n")
	for p := 0; p < numPals; p++ {
		out.WriteString("\t{\n")
		for i := 0; i < 16; i++ {
			c := palettes[p][i]
			fmt.Fprintf(&out, "\t\t{%d, %d, %d},\n", c.r, c.g, c.b)
		}
		out.WriteString("\t},\n")
	}
	out.WriteString("}\n\n")

	// Emit ZX0-compressed nametable (logoCols * logoRows big-endian uint16 entries, 1-based tile indices).
	rawNT := make([]byte, len(nameTable)*2)
	for i, cell := range nameTable {
		rawNT[i*2] = byte(cell >> 8)
		rawNT[i*2+1] = byte(cell)
	}
	ntZX0, err := bake.CompressZX0(rawNT)
	if err != nil {
		fatalf("CompressZX0 nametable: %v", err)
	}
	fmt.Fprintf(&out, "// logoNametableZX0 is ZX0-compressed big-endian VDP cell attributes (%d B -> %d B).\n", len(rawNT), len(ntZX0))
	out.WriteString("const logoNametableZX0 = \"\" +\n")
	for i := 0; i < len(ntZX0); i += 16 {
		end := min(i+16, len(ntZX0))
		out.WriteString("\t\"")
		for j := i; j < end; j++ {
			fmt.Fprintf(&out, "\\x%02x", ntZX0[j])
		}
		if end < len(ntZX0) {
			out.WriteString("\" +\n")
		} else {
			out.WriteString("\"\n")
		}
	}
	out.WriteString("\n")

	// Emit ZX0-compressed tile bank as a ROM-resident string constant.
	out.WriteString("// logoTilesZX0 is the ZX0-compressed 4bpp Mega Drive tile bank for docs/assets/chibiten_logo.png.\n")
	out.WriteString("const logoTilesZX0 = \"\" +\n")
	for i := 0; i < len(zx0Bytes); i += 16 {
		end := min(i+16, len(zx0Bytes))
		out.WriteString("\t\"")
		for j := i; j < end; j++ {
			fmt.Fprintf(&out, "\\x%02x", zx0Bytes[j])
		}
		if end < len(zx0Bytes) {
			out.WriteString("\" +\n")
		} else {
			out.WriteString("\"\n")
		}
	}

	if err := os.WriteFile(outPath, out.Bytes(), 0o644); err != nil {
		fatalf("write %s: %v", outPath, err)
	}

	fmt.Printf("Baked %s -> %s\n", srcPath, outPath)
	fmt.Printf("  Grid: %dx%d tiles (%dx%d px), non-empty cells: %d\n", targetCols, targetRows, targetW, targetH, nonEmptyCells)
	fmt.Printf("  Unique tiles: %d (raw %d B -> ZX0 %d B, %.1f%%)\n",
		len(uniqueTiles), len(rawTileBytes), len(zx0Bytes), 100.0*float64(len(zx0Bytes))/float64(len(rawTileBytes)))
	fmt.Printf("  Simultaneous RGB333 colors: %d (3 palettes x 15 + transparent)\n", len(uniqColors)+1)
}

func nearestColor(c rgb8, pal [16]rgb3) (uint8, int) {
	bestIdx := uint8(1)
	bestD := math.MaxInt
	for i := 1; i < 16; i++ {
		d := dist2(c, pal[i].to8())
		if d < bestD {
			bestD = d
			bestIdx = uint8(i)
		}
	}
	return bestIdx, bestD
}

// buildPalette15 selects up to 15 representative RGB333 colors from hist using
// frequency-seeded farthest-point / weighted k-means refinement.
func buildPalette15(hist map[rgb3]int) [16]rgb3 {
	var pal [16]rgb3
	if len(hist) == 0 {
		return pal
	}
	type entry struct {
		c rgb3
		n int
	}
	entries := make([]entry, 0, len(hist))
	for c, n := range hist {
		entries = append(entries, entry{c, n})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].n != entries[j].n {
			return entries[i].n > entries[j].n
		}
		if entries[i].c.r != entries[j].c.r {
			return entries[i].c.r < entries[j].c.r
		}
		if entries[i].c.g != entries[j].c.g {
			return entries[i].c.g < entries[j].c.g
		}
		return entries[i].c.b < entries[j].c.b
	})

	if len(entries) <= colorsPerP {
		for i, e := range entries {
			pal[i+1] = e.c
		}
		return pal
	}

	// Greedy weighted farthest-point initialization (k-means++ deterministic).
	chosen := make([]rgb3, 0, colorsPerP)
	chosen = append(chosen, entries[0].c)
	for len(chosen) < colorsPerP {
		bestC := entries[0].c
		bestScore := -1.0
		for _, e := range entries {
			minD := math.MaxInt
			e8 := e.c.to8()
			for _, ch := range chosen {
				d := dist2(e8, ch.to8())
				if d < minD {
					minD = d
				}
			}
			// Weight by sqrt(freq) * minD so both high-area tones and bright accents are kept.
			score := math.Sqrt(float64(e.n)) * float64(minD)
			if score > bestScore {
				bestScore = score
				bestC = e.c
			}
		}
		chosen = append(chosen, bestC)
	}

	// Refine with weighted k-means snapped to RGB333.
	for iter := 0; iter < 10; iter++ {
		var sumR, sumG, sumB, sumW [colorsPerP]int
		for _, e := range entries {
			e8 := e.c.to8()
			bestK := 0
			bestD := math.MaxInt
			for k, ch := range chosen {
				d := dist2(e8, ch.to8())
				if d < bestD {
					bestD = d
					bestK = k
				}
			}
			sumR[bestK] += int(e8.r) * e.n
			sumG[bestK] += int(e8.g) * e.n
			sumB[bestK] += int(e8.b) * e.n
			sumW[bestK] += e.n
		}
		for k := 0; k < colorsPerP; k++ {
			if sumW[k] > 0 {
				chosen[k] = rgb3{
					r: quant3(uint8(sumR[k] / sumW[k])),
					g: quant3(uint8(sumG[k] / sumW[k])),
					b: quant3(uint8(sumB[k] / sumW[k])),
				}
			}
		}
	}

	for i := 0; i < colorsPerP; i++ {
		pal[i+1] = chosen[i]
	}
	return pal
}

func flipTileH(t [32]byte) [32]byte {
	var out [32]byte
	for y := 0; y < 8; y++ {
		for x := 0; x < 4; x++ {
			b := t[y*4+(3-x)]
			// Swap nibbles inside the byte.
			out[y*4+x] = (b << 4) | (b >> 4)
		}
	}
	return out
}

func flipTileV(t [32]byte) [32]byte {
	var out [32]byte
	for y := 0; y < 8; y++ {
		copy(out[y*4:(y+1)*4], t[(7-y)*4:(8-y)*4])
	}
	return out
}

func findRepoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			fatalf("could not locate go.mod")
		}
		dir = parent
	}
}

func fatalf(format string, args ...any) {
	_, _ = fmt.Fprintf(os.Stderr, "genlogo: "+format+"\n", args...)
	os.Exit(1)
}
