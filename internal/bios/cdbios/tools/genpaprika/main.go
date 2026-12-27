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
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strings"

	"github.com/danicat/chibiten/internal/bake"
)

// Exact logoPalettes[2] from internal/bios/cdbios/logo_gen.go.
var pal2 = [16][3]uint8{
	{0, 0, 0},
	{0, 0, 0},
	{7, 7, 7},
	{6, 5, 2},
	{3, 2, 1},
	{6, 6, 5},
	{4, 4, 4},
	{1, 1, 1},
	{7, 6, 3},
	{3, 5, 6},
	{5, 4, 1},
	{3, 3, 3},
	{5, 4, 3},
	{4, 3, 1},
	{5, 5, 4},
	{2, 2, 2},
}

func isChroma(r, g, b uint8) bool {
	// Strong magenta (#FF00FF) or magenta fringe around sprite edges.
	if r > 170 && b > 170 && g < 110 {
		return true
	}
	if int(r)-int(g) > 90 && int(b)-int(g) > 90 {
		return true
	}
	return false
}

func nearestPal2(r, g, b uint8) uint8 {
	// Boost yellow-green eyes onto bright gold (index 8: {7,6,3} or index 3: {6,5,2}).
	if g > 140 && r > 120 && b < 110 {
		return 8
	}
	bestIdx := uint8(1)
	bestDist := math.MaxFloat64
	for i := 1; i < 16; i++ {
		pr := float64(pal2[i][0]) * 255.0 / 7.0
		pg := float64(pal2[i][1]) * 255.0 / 7.0
		pb := float64(pal2[i][2]) * 255.0 / 7.0
		dr := float64(r) - pr
		dg := float64(g) - pg
		db := float64(b) - pb
		d := dr*dr*2.0 + dg*dg*4.0 + db*db*1.0
		if d < bestDist {
			bestDist = d
			bestIdx = uint8(i)
		}
	}
	return bestIdx
}

func findBBox(img image.Image, x0, x1 int) image.Rectangle {
	b := img.Bounds()
	minX, minY, maxX, maxY := x1, b.Max.Y, x0, b.Min.Y
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := x0; x < x1; x++ {
			cr, cg, cb, ca := img.At(x, y).RGBA()
			r, g, bl, a := uint8(cr>>8), uint8(cg>>8), uint8(cb>>8), uint8(ca>>8)
			if a < 128 || isChroma(r, g, bl) {
				continue
			}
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
	return image.Rect(minX, minY, maxX+1, maxY+1)
}

func downsampleFrame(img image.Image, box image.Rectangle, dstW, dstH int, scale float64) [][]uint8 {
	out := make([][]uint8, dstH)
	for y := range out {
		out[y] = make([]uint8, dstW)
	}
	cx := float64(box.Min.X+box.Max.X) * 0.5
	cy := float64(box.Min.Y+box.Max.Y) * 0.5
	for dy := 0; dy < dstH; dy++ {
		for dx := 0; dx < dstW; dx++ {
			// Sample a 3x3 subgrid inside the source pixel footprint for clean coverage.
			var sumR, sumG, sumB float64
			opaque := 0
			eyeHit := false
			for sy := -1; sy <= 1; sy++ {
				for sx := -1; sx <= 1; sx++ {
					fx := cx + (float64(dx)+0.5+float64(sx)*0.28-float64(dstW)*0.5)/scale
					fy := cy + (float64(dy)+0.5+float64(sy)*0.28-float64(dstH)*0.5)/scale
					ix, iy := int(math.Round(fx)), int(math.Round(fy))
					if !image.Pt(ix, iy).In(img.Bounds()) {
						continue
					}
					cr, cg, cb, ca := img.At(ix, iy).RGBA()
					r, g, bl, a := uint8(cr>>8), uint8(cg>>8), uint8(cb>>8), uint8(ca>>8)
					if a < 128 || isChroma(r, g, bl) {
						continue
					}
					if g > 140 && r > 120 && bl < 110 {
						eyeHit = true
					}
					sumR += float64(r)
					sumG += float64(g)
					sumB += float64(bl)
					opaque++
				}
			}
			if opaque >= 5 {
				if eyeHit {
					out[dy][dx] = 8
				} else {
					out[dy][dx] = nearestPal2(uint8(sumR/float64(opaque)), uint8(sumG/float64(opaque)), uint8(sumB/float64(opaque)))
				}
			}
		}
	}
	return out
}

func encodeColumnMajorTiles(grid [][]uint8) []byte {
	h := len(grid)
	w := len(grid[0])
	txCount := w / 8
	tyCount := h / 8
	var buf []byte
	for tx := 0; tx < txCount; tx++ {
		for ty := 0; ty < tyCount; ty++ {
			for py := 0; py < 8; py++ {
				for px := 0; px < 8; px += 2 {
					p0 := grid[ty*8+py][tx*8+px]
					p1 := grid[ty*8+py][tx*8+px+1]
					buf = append(buf, (p0<<4)|p1)
				}
			}
		}
	}
	return buf
}

func main() {
	inPath := flag.String("in", "paprika_fly_sheet.png", "input 2-frame sprite sheet PNG")
	outPath := flag.String("out", "internal/bios/cdbios/paprika_fly_gen.go", "output generated Go file")
	previewPath := flag.String("preview", "", "optional 4x preview PNG output path")
	flag.Parse()

	f, err := os.Open(*inPath)
	if err != nil {
		panic(err)
	}
	img, err := png.Decode(f)
	if cerr := f.Close(); cerr != nil && err == nil {
		err = cerr
	}
	if err != nil {
		panic(err)
	}
	b := img.Bounds()
	mid := (b.Min.X + b.Max.X) / 2
	box0 := findBBox(img, b.Min.X, mid)
	box1 := findBBox(img, mid, b.Max.X)
	fmt.Printf("box0=%v (%dx%d), box1=%v (%dx%d)\n", box0, box0.Dx(), box0.Dy(), box1, box1.Dx(), box1.Dy())

	const dstW, dstH = 32, 24 // 4x3 hardware sprite (12 tiles/frame, 24 tiles total)
	maxW := math.Max(float64(box0.Dx()), float64(box1.Dx()))
	maxH := math.Max(float64(box0.Dy()), float64(box1.Dy()))
	scale := math.Min(float64(dstW-1)/maxW, float64(dstH-1)/maxH)

	g0 := downsampleFrame(img, box0, dstW, dstH, scale)
	g1 := downsampleFrame(img, box1, dstW, dstH, scale)

	raw := append(encodeColumnMajorTiles(g0), encodeColumnMajorTiles(g1)...)
	packed, err := bake.CompressZX0(raw)
	if err != nil {
		panic(err)
	}
	fmt.Printf("raw=%d B (%d tiles), zx0=%d B\n", len(raw), len(raw)/32, len(packed))

	if *previewPath != "" {
		// Save 4x preview PNG on dark cosmic background.
		prev := image.NewRGBA(image.Rect(0, 0, (dstW*2+8)*4, (dstH+4)*4))
		bg := color.RGBA{12, 10, 40, 255}
		for y := 0; y < prev.Bounds().Dy(); y++ {
			for x := 0; x < prev.Bounds().Dx(); x++ {
				prev.SetRGBA(x, y, bg)
			}
		}
		for fi, g := range [][][]uint8{g0, g1} {
			ox := 2 + fi*(dstW+4)
			for y := 0; y < dstH; y++ {
				for x := 0; x < dstW; x++ {
					idx := g[y][x]
					if idx == 0 {
						continue
					}
					c := color.RGBA{
						uint8(int(pal2[idx][0]) * 255 / 7),
						uint8(int(pal2[idx][1]) * 255 / 7),
						uint8(int(pal2[idx][2]) * 255 / 7),
						255,
					}
					for dy := 0; dy < 4; dy++ {
						for dx := 0; dx < 4; dx++ {
							prev.SetRGBA((ox+x)*4+dx, (2+y)*4+dy, c)
						}
					}
				}
			}
		}
		pf, err := os.Create(*previewPath)
		if err != nil {
			panic(err)
		}
		encErr := png.Encode(pf, prev)
		if cerr := pf.Close(); cerr != nil && encErr == nil {
			encErr = cerr
		}
		if encErr != nil {
			panic(encErr)
		}
	}

	// Emit internal/bios/cdbios/paprika_fly_gen.go.
	var sb strings.Builder
	sb.WriteString("// Copyright 2026 Daniela Petruzalek\n//\n")
	sb.WriteString("// Licensed under the Apache License, Version 2.0 (the \"License\");\n")
	sb.WriteString("// you may not use this file except in compliance with the License.\n")
	sb.WriteString("// You may obtain a copy of the License at\n//\n")
	sb.WriteString("//     http://www.apache.org/licenses/LICENSE-2.0\n//\n")
	sb.WriteString("// Unless required by applicable law or agreed to in writing, software\n")
	sb.WriteString("// distributed under the License is distributed on an \"AS IS\" BASIS,\n")
	sb.WriteString("// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.\n")
	sb.WriteString("// See the License for the specific language governing permissions and\n")
	sb.WriteString("// limitations under the License.\n\n")
	sb.WriteString("//go:build !cdbios_directcolor\n\n")
	sb.WriteString("// Code generated by internal/bios/cdbios/tools/genpaprika; DO NOT EDIT.\n\n")
	sb.WriteString("package main\n\n")
	sb.WriteString("const (\n")
	sb.WriteString("\tpaprikaFlyTiles    = 24 // 2 frames x 4x3 (32x24 px) column-major hardware sprite\n")
	sb.WriteString("\tpaprikaFlyRawBytes = 768\n")
	sb.WriteString(")\n\n")
	sb.WriteString("const paprikaFlyTilesZX0 = ")
	for i := 0; i < len(packed); i += 32 {
		if i > 0 {
			sb.WriteString(" +\n\t")
		}
		end := i + 32
		if end > len(packed) {
			end = len(packed)
		}
		sb.WriteByte('"')
		for _, bt := range packed[i:end] {
			fmt.Fprintf(&sb, "\\x%02x", bt)
		}
		sb.WriteByte('"')
	}
	sb.WriteString("\n")
	if err := os.WriteFile(*outPath, []byte(sb.String()), 0o644); err != nil {
		panic(err)
	}
	fmt.Printf("Wrote %s\n", *outPath)
}
