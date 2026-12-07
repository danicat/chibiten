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

// Command bakeart downsamples, chroma-keys, RGB333-quantizes, and deduplicates
// high-res 16-bit source art for Aether Vanguard into compact 4bpp ISO-9660
// disc assets (data/SKY.DAT, LOGO.DAT, HERO.DAT, ENEMY.DAT, BOSS.DAT) and
// writes palette constants to art_palettes.go.
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type rgb3 struct {
	r, g, b uint8 // 0..7
}

func (c rgb3) to8() (uint8, uint8, uint8) {
	return c.r * 36, c.g * 36, c.b * 36
}

func toRGB3(r8, g8, b8 uint8) rgb3 {
	q := func(v uint8) uint8 {
		n := (int(v)*7 + 127) / 255
		if n < 0 {
			n = 0
		}
		if n > 7 {
			n = 7
		}
		return uint8(n)
	}
	return rgb3{r: q(r8), g: q(g8), b: q(b8)}
}

func distSq3(a, b rgb3) int {
	dr := int(a.r) - int(b.r)
	dg := int(a.g) - int(b.g)
	db := int(a.b) - int(b.b)
	return dr*dr*2 + dg*dg*3 + db*db*2
}

func loadPNG(path string) image.Image {
	f, err := os.Open(path)
	if err != nil {
		fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	img, _, err := image.Decode(f)
	if err != nil {
		fatalf("decode %s: %v", path, err)
	}
	return img
}

// isMagentaChroma detects exterior pure/near-magenta chroma-key pixels.
func isMagentaChroma(r, g, b, a uint8) bool {
	if a < 128 {
		return true
	}
	// Pure magenta has high R, low G, high B.
	return int(r) >= 150 && int(b) >= 130 && int(g) <= 95 && (int(r)-int(g)) >= 80 && (int(b)-int(g)) >= 60
}

// floodExteriorChroma marks pixels reachable from the image border that match magenta chroma.
func floodExteriorChroma(img image.Image) []bool {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	bg := make([]bool, w*h)

	isBG := func(x, y int) bool {
		r16, g16, b16, a16 := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
		return isMagentaChroma(uint8(r16>>8), uint8(g16>>8), uint8(b16>>8), uint8(a16>>8))
	}

	type pt struct{ x, y int }
	queue := make([]pt, 0, (w+h)*2)
	push := func(x, y int) {
		idx := y*w + x
		if !bg[idx] && isBG(x, y) {
			bg[idx] = true
			queue = append(queue, pt{x, y})
		}
	}
	for x := 0; x < w; x++ {
		push(x, 0)
		push(x, h-1)
	}
	for y := 0; y < h; y++ {
		push(0, y)
		push(w-1, y)
	}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if p.x > 0 {
			push(p.x-1, p.y)
		}
		if p.x+1 < w {
			push(p.x+1, p.y)
		}
		if p.y > 0 {
			push(p.x, p.y-1)
		}
		if p.y+1 < h {
			push(p.x, p.y+1)
		}
	}
	// Also strip isolated interior magenta pockets that are strictly saturated magenta.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			if bg[idx] {
				continue
			}
			r16, g16, b16, a16 := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			r, g, bl, a := uint8(r16>>8), uint8(g16>>8), uint8(b16>>8), uint8(a16>>8)
			if a < 128 || (int(r) >= 210 && int(bl) >= 180 && int(g) <= 55) {
				bg[idx] = true
			}
		}
	}
	return bg
}

type rgbaPixel struct {
	opaque  bool
	r, g, b uint8
}

// downsampleCropped crops foreground pixels and box-filter downsamples into targetW x targetH.
func downsampleCropped(img image.Image, useChroma bool, targetW, targetH int, fillStretch bool) []rgbaPixel {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var bg []bool
	minX, minY, maxX, maxY := 0, 0, w-1, h-1
	if useChroma {
		bg = floodExteriorChroma(img)
		minX, minY = w, h
		maxX, maxY = 0, 0
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if !bg[y*w+x] {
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
			fatalf("no foreground pixels found after chroma-key removal")
		}
	}

	cropW := maxX - minX + 1
	cropH := maxY - minY + 1

	var offX, offY, scaledW, scaledH int
	if fillStretch {
		scaledW, scaledH = targetW, targetH
	} else {
		scale := math.Min(float64(targetW)/float64(cropW), float64(targetH)/float64(cropH))
		scaledW = max(1, int(math.Round(float64(cropW)*scale)))
		scaledH = max(1, int(math.Round(float64(cropH)*scale)))
		offX = (targetW - scaledW) / 2
		offY = (targetH - scaledH) / 2
	}

	out := make([]rgbaPixel, targetW*targetH)
	for dy := 0; dy < scaledH; dy++ {
		sy0 := minY + (dy * cropH / scaledH)
		sy1 := minY + ((dy + 1) * cropH / scaledH)
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		if sy1 > maxY+1 {
			sy1 = maxY + 1
		}
		for dx := 0; dx < scaledW; dx++ {
			sx0 := minX + (dx * cropW / scaledW)
			sx1 := minX + ((dx + 1) * cropW / scaledW)
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			if sx1 > maxX+1 {
				sx1 = maxX + 1
			}
			var sumR, sumG, sumB, opaqueCnt, totalCnt int
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					totalCnt++
					if useChroma && bg[sy*w+sx] {
						continue
					}
					r16, g16, b16, _ := img.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r8, g8, b8 := uint8(r16>>8), uint8(g16>>8), uint8(b16>>8)
					// Exclude magenta fringe pixels from RGB average so outlines stay crisp.
					if useChroma && isMagentaChroma(r8, g8, b8, 255) {
						continue
					}
					sumR += int(r8)
					sumG += int(g8)
					sumB += int(b8)
					opaqueCnt++
				}
			}
			if opaqueCnt*10 >= totalCnt*4 && opaqueCnt > 0 {
				tx := offX + dx
				ty := offY + dy
				if tx >= 0 && tx < targetW && ty >= 0 && ty < targetH {
					out[ty*targetW+tx] = rgbaPixel{
						opaque: true,
						r:      uint8(sumR / opaqueCnt),
						g:      uint8(sumG / opaqueCnt),
						b:      uint8(sumB / opaqueCnt),
					}
				}
			}
		}
	}
	return out
}

// buildPalette15 selects up to 15 RGB333 colors (index 1..15, index 0 reserved transparent)
// using weighted frequency + greedy farthest-point diversity.
func buildPalette15(grids ...[]rgbaPixel) [16]rgb3 {
	counts := make(map[rgb3]int)
	for _, g := range grids {
		for _, p := range g {
			if !p.opaque {
				continue
			}
			c := toRGB3(p.r, p.g, p.b)
			counts[c]++
		}
	}
	type entry struct {
		c rgb3
		n int
	}
	all := make([]entry, 0, len(counts))
	for c, n := range counts {
		all = append(all, entry{c: c, n: n})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].n != all[j].n {
			return all[i].n > all[j].n
		}
		if all[i].c.r != all[j].c.r {
			return all[i].c.r < all[j].c.r
		}
		if all[i].c.g != all[j].c.g {
			return all[i].c.g < all[j].c.g
		}
		return all[i].c.b < all[j].c.b
	})

	var pal [16]rgb3
	chosen := make([]rgb3, 0, 15)
	if len(all) > 0 {
		chosen = append(chosen, all[0].c)
	}
	for len(chosen) < 15 && len(chosen) < len(all) {
		bestIdx := -1
		bestScore := -1.0
		for i, e := range all {
			minD := 1 << 30
			for _, ch := range chosen {
				d := distSq3(e.c, ch)
				if d < minD {
					minD = d
				}
			}
			if minD == 0 {
				continue
			}
			// Balance color frequency with perceptual spread so highlights & outlines survive.
			score := float64(minD) * math.Pow(float64(e.n), 0.38)
			if score > bestScore {
				bestScore = score
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}
		chosen = append(chosen, all[bestIdx].c)
	}
	// Sort chosen colors by luminance for clean palette ramps.
	sort.Slice(chosen, func(i, j int) bool {
		li := int(chosen[i].r)*3 + int(chosen[i].g)*6 + int(chosen[i].b)*1
		lj := int(chosen[j].r)*3 + int(chosen[j].g)*6 + int(chosen[j].b)*1
		return li < lj
	})
	for i, c := range chosen {
		pal[i+1] = c
	}
	return pal
}

func quantizeGrid(grid []rgbaPixel, pal [16]rgb3, opaqueZeroOK bool) []uint8 {
	out := make([]uint8, len(grid))
	startIdx := 1
	if opaqueZeroOK {
		startIdx = 1
	}
	for i, p := range grid {
		if !p.opaque {
			out[i] = 0
			continue
		}
		c := toRGB3(p.r, p.g, p.b)
		best := uint8(startIdx)
		bestD := 1 << 30
		for idx := startIdx; idx < 16; idx++ {
			d := distSq3(c, pal[idx])
			if d < bestD {
				bestD = d
				best = uint8(idx)
			}
		}
		out[i] = best
	}
	return out
}

// packSpriteTiles4bpp packs a W x H indexed image into Mega Drive hardware sprite
// column-major 8x8 4bpp tiles (32 bytes per tile) for a W/8 x H/8 grid.
func packSpriteTiles4bpp(pix []uint8, w, h int) []byte {
	cols := w / 8
	rows := h / 8
	out := make([]byte, cols*rows*32)
	tIdx := 0
	for cx := 0; cx < cols; cx++ {
		for cy := 0; cy < rows; cy++ {
			dst := out[tIdx*32 : (tIdx+1)*32]
			for py := 0; py < 8; py++ {
				for px := 0; px < 8; px += 2 {
					p0 := pix[(cy*8+py)*w+(cx*8+px)] & 0x0F
					p1 := pix[(cy*8+py)*w+(cx*8+px+1)] & 0x0F
					dst[py*4+px/2] = (p0 << 4) | p1
				}
			}
			tIdx++
		}
	}
	return out
}

// packPlaneDedup packs a W x H indexed image into a compact binary format:
//   [0..1]   uint16 BE cols
//   [2..3]   uint16 BE rows
//   [4..5]   uint16 BE uniqueTileCount (excluding blank tile 0)
//   [6..7]   uint16 BE reserved (0)
//   [8 .. 8+cols*rows*2] uint16 BE map entries (0 = blank, 1..N = 1-based tile index)
//   [remaining] uniqueTileCount * 32 bytes of 4bpp tile data
func packPlaneDedup(pix []uint8, w, h int, maxTiles int) ([]byte, int) {
	cols := w / 8
	rows := h / 8
	var tileList [][32]byte
	tileMap := make(map[[32]byte]uint16)
	entries := make([]uint16, cols*rows)
	var zeroTile [32]byte

	for ry := 0; ry < rows; ry++ {
		for cx := 0; cx < cols; cx++ {
			var t [32]byte
			for py := 0; py < 8; py++ {
				for px := 0; px < 8; px += 2 {
					p0 := pix[(ry*8+py)*w+(cx*8+px)] & 0x0F
					p1 := pix[(ry*8+py)*w+(cx*8+px+1)] & 0x0F
					t[py*4+px/2] = (p0 << 4) | p1
				}
			}
			if t == zeroTile {
				entries[ry*cols+cx] = 0
				continue
			}
			if id, ok := tileMap[t]; ok {
				entries[ry*cols+cx] = id
				continue
			}
			if len(tileList) >= maxTiles {
				// Find closest existing tile by nibble hamming distance.
				bestID := uint16(1)
				bestDiff := 1 << 30
				for i, cand := range tileList {
					diff := 0
					for k := 0; k < 32; k++ {
						if (cand[k] >> 4) != (t[k] >> 4) {
							diff++
						}
						if (cand[k] & 0x0F) != (t[k] & 0x0F) {
							diff++
						}
					}
					if diff < bestDiff {
						bestDiff = diff
						bestID = uint16(i + 1)
					}
				}
				entries[ry*cols+cx] = bestID
				continue
			}
			id := uint16(len(tileList) + 1)
			tileList = append(tileList, t)
			tileMap[t] = id
			entries[ry*cols+cx] = id
		}
	}

	out := make([]byte, 8+len(entries)*2+len(tileList)*32)
	binary.BigEndian.PutUint16(out[0:2], uint16(cols))
	binary.BigEndian.PutUint16(out[2:4], uint16(rows))
	binary.BigEndian.PutUint16(out[4:6], uint16(len(tileList)))
	off := 8
	for _, e := range entries {
		binary.BigEndian.PutUint16(out[off:off+2], e)
		off += 2
	}
	for _, t := range tileList {
		copy(out[off:off+32], t[:])
		off += 32
	}
	return out, len(tileList)
}

func saveQAPNG(path string, pix []uint8, w, h int, pal [16]rgb3) {
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := pix[y*w+x] & 0x0F
			if idx == 0 {
				im.SetRGBA(x, y, color.RGBA{R: 12, G: 12, B: 28, A: 255})
			} else {
				r, g, b := pal[idx].to8()
				im.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		fatalf("create QA png %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, im); err != nil {
		fatalf("encode QA png %s: %v", path, err)
	}
}

func main() {
	logoPath := flag.String("logo", "", "source PNG for title logo")
	nebulaPath := flag.String("nebula", "", "source PNG for space nebula backdrop")
	heroPath := flag.String("hero", "", "source PNG for hero starfighter")
	enemyPath := flag.String("enemy", "", "source PNG for enemy fighter")
	bossPath := flag.String("boss", "", "source PNG for Dreadnought boss")
	outDir := flag.String("out", "examples/aethervanguard", "output example directory")
	qaDir := flag.String("qa", "", "optional directory to write quantized QA PNGs")
	flag.Parse()

	if *logoPath == "" || *nebulaPath == "" || *heroPath == "" || *enemyPath == "" || *bossPath == "" {
		fatalf("all 5 flags (-logo, -nebula, -hero, -enemy, -boss) are required")
	}

	dataDir := filepath.Join(*outDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		fatalf("mkdir %s: %v", dataDir, err)
	}

	// 1. Sky Nebula Backdrop (256x128 = 32x16 tiles, deduplicated to <= 260 unique tiles).
	nebImg := loadPNG(*nebulaPath)
	nebGrid := downsampleCropped(nebImg, false, 256, 128, true)
	pal0 := buildPalette15(nebGrid)
	pal0[0] = rgb3{0, 0, 1} // Deep midnight space backdrop
	nebPix := quantizeGrid(nebGrid, pal0, true)
	skyDat, skyTiles := packPlaneDedup(nebPix, 256, 128, 260)

	// 2. Hero Starfighter (48x32 = 6x4 = 24 tiles, two hardware sprites: 32x32 + 16x32).
	heroImg := loadPNG(*heroPath)
	heroGrid := downsampleCropped(heroImg, true, 48, 32, false)
	pal1 := buildPalette15(heroGrid)
	heroPix := quantizeGrid(heroGrid, pal1, false)
	heroDat := packSpriteTiles4bpp(heroPix, 48, 32)

	// 3. Enemy Fighter (48x32) + Massive Dreadnought Boss (128x96 = 16x12 tiles) sharing Palette 2.
	enemyImg := loadPNG(*enemyPath)
	bossImg := loadPNG(*bossPath)
	enemyGrid := downsampleCropped(enemyImg, true, 48, 32, false)
	bossGrid := downsampleCropped(bossImg, true, 128, 96, false)
	pal2 := buildPalette15(bossGrid, enemyGrid)
	enemyPix := quantizeGrid(enemyGrid, pal2, false)
	bossPix := quantizeGrid(bossGrid, pal2, false)
	enemyDat := packSpriteTiles4bpp(enemyPix, 48, 32)
	// Pack 128x96 Dreadnought Boss as 4x3 = 12 hardware sprites of 32x32 (16 tiles each = 192 tiles = 6144 B).
	bossDat := packMultiSprite32x32(bossPix, 128, 96)
	bossTiles := len(bossDat) / 32

	// 4. Title Logo (288x72 = 36x9 tiles, deduplicated to <= 210 unique tiles) on Palette 3.
	logoImg := loadPNG(*logoPath)
	logoGrid := downsampleCropped(logoImg, true, 288, 72, false)
	pal3 := buildPalette15(logoGrid)
	logoPix := quantizeGrid(logoGrid, pal3, false)
	logoDat, logoTiles := packPlaneDedup(logoPix, 288, 72, 210)

	writeFile(filepath.Join(dataDir, "SKY.DAT"), skyDat)
	writeFile(filepath.Join(dataDir, "LOGO.DAT"), logoDat)
	writeFile(filepath.Join(dataDir, "HERO.DAT"), heroDat)
	writeFile(filepath.Join(dataDir, "ENEMY.DAT"), enemyDat)
	writeFile(filepath.Join(dataDir, "BOSS.DAT"), bossDat)

	// 5. Pre-baked 8-frame 60 FPS Silpheed 3D perspective trench (TRENCH.DAT, 8 x 120 tiles = 30,720 B)
	//    and 8-frame 360-degree rotating+zooming Sega CD ASIC Boss vortex (VORTEX.DAT, 30,720 B).
	//    Streamed directly from Word RAM -> VRAM via QueueTileDMA32 at 0% Main-68K CPU cost!
	trenchDat := bakePerspectiveTrenchFrames(8)
	vortexDat := bakeASICVortexFrames(8)
	writeFile(filepath.Join(dataDir, "TRENCH.DAT"), trenchDat)
	writeFile(filepath.Join(dataDir, "VORTEX.DAT"), vortexDat)

	// Emit art_palettes.go with exact 4x16 RGB333 palettes.
	var sb strings.Builder
	sb.WriteString("// Code generated by examples/aethervanguard/tools/bakeart; DO NOT EDIT.\n\n")
	sb.WriteString("package main\n\n")
	sb.WriteString("// artPalettes stores the 4x16 RGB333 palettes (r,g,b in 0..7) baked from 16-bit source art.\n")
	sb.WriteString("// Kept immutable so the 68K compiler places it in .rodata.\n")
	sb.WriteString("var artPalettes = [4][16][3]uint8{\n")
	pals := [4][16]rgb3{pal0, pal1, pal2, pal3}
	for p := 0; p < 4; p++ {
		sb.WriteString("\t{\n")
		for c := 0; c < 16; c++ {
			fmt.Fprintf(&sb, "\t\t{%d, %d, %d},\n", pals[p][c].r, pals[p][c].g, pals[p][c].b)
		}
		sb.WriteString("\t},\n")
	}
	sb.WriteString("}\n")
	writeFile(filepath.Join(*outDir, "art_palettes.go"), []byte(sb.String()))

	if *qaDir != "" {
		_ = os.MkdirAll(*qaDir, 0o755)
		saveQAPNG(filepath.Join(*qaDir, "qa_sky.png"), nebPix, 256, 128, pal0)
		saveQAPNG(filepath.Join(*qaDir, "qa_logo.png"), logoPix, 288, 72, pal3)
		saveQAPNG(filepath.Join(*qaDir, "qa_hero.png"), heroPix, 48, 32, pal1)
		saveQAPNG(filepath.Join(*qaDir, "qa_enemy.png"), enemyPix, 48, 32, pal2)
		saveQAPNG(filepath.Join(*qaDir, "qa_boss.png"), bossPix, 128, 96, pal2)
	}

	fmt.Printf("Baked Aether Vanguard 16-bit RGB333 4bpp disc assets:\n")
	fmt.Printf("  SKY.DAT   : %d B (%d unique tiles, 256x128)\n", len(skyDat), skyTiles)
	fmt.Printf("  LOGO.DAT  : %d B (%d unique tiles, 288x72)\n", len(logoDat), logoTiles)
	fmt.Printf("  HERO.DAT  : %d B (24 tiles, 48x32)\n", len(heroDat))
	fmt.Printf("  ENEMY.DAT : %d B (24 tiles, 48x32)\n", len(enemyDat))
	fmt.Printf("  BOSS.DAT  : %d B (%d tiles, 128x96 = 4x3 32x32 sprites)\n", len(bossDat), bossTiles)
	fmt.Printf("  TRENCH.DAT: %d B (8 frames x 120 tiles, 60 FPS 3D perspective)\n", len(trenchDat))
	fmt.Printf("  VORTEX.DAT: %d B (8 frames x 120 tiles, 60 FPS ASIC rotate/zoom)\n", len(vortexDat))
}

func bakePerspectiveTrenchFrames(numFrames int) []byte {
	const (
		cols   = 20
		rows   = 6
		tiles  = cols * rows
		frameB = tiles * 32
		hPx    = rows * 8
	)
	perspInvZ := [hPx]int32{
		512, 465, 426, 393, 365, 341, 320, 301,
		284, 269, 256, 243, 232, 222, 213, 204,
		196, 189, 182, 176, 170, 165, 160, 155,
		150, 146, 142, 138, 134, 131, 128, 124,
		121, 118, 116, 113, 111, 108, 106, 104,
		102, 100, 98, 96, 94, 93, 91, 89,
	}
	out := make([]byte, numFrames*frameB)
	for f := 0; f < numFrames; f++ {
		dst := out[f*frameB : (f+1)*frameB]
		zScroll := int32(f) * 8 // 8 frames * 8 = 64 -> exact seamless rib loop!
		for py := 0; py < hPx; py++ {
			z := perspInvZ[py]
			worldZ := (z * 3) + zScroll
			ribPhase := worldZ & 0x3F
			isRib := ribPhase < 6
			isSubRib := ribPhase >= 30 && ribPhase < 33

			var deckCol, ribCol, railCol, glowCol uint8
			switch {
			case py < 10:
				deckCol, ribCol, railCol, glowCol = 1, 4, 9, 12
			case py < 22:
				deckCol, ribCol, railCol, glowCol = 2, 6, 11, 14
			case py < 36:
				deckCol, ribCol, railCol, glowCol = 3, 7, 13, 15
			default:
				deckCol, ribCol, railCol, glowCol = 4, 8, 14, 15
			}

			tileRow := py >> 3
			inTileY := py & 7
			for tx := 0; tx < cols; tx++ {
				tileIdx := tileRow*cols + tx
				rowOff := tileIdx*32 + inTileY*4
				basePx := tx << 3
				for pair := 0; pair < 4; pair++ {
					c0 := sampleTrenchBake(basePx+pair*2, z, isRib, isSubRib, deckCol, ribCol, railCol, glowCol)
					c1 := sampleTrenchBake(basePx+pair*2+1, z, isRib, isSubRib, deckCol, ribCol, railCol, glowCol)
					dst[rowOff+pair] = (c0 << 4) | c1
				}
			}
		}
	}
	return out
}

func sampleTrenchBake(px int, z int32, isRib, isSubRib bool, deckCol, ribCol, railCol, glowCol uint8) uint8 {
	worldU := (int32(px) * z) >> 6
	uMod := worldU & 0x3F
	if (px < 2 && z > 200) || uMod <= 2 || uMod >= 62 {
		return glowCol
	}
	if uMod <= 5 || uMod >= 59 {
		return railCol
	}
	if uMod == 31 || uMod == 32 {
		return railCol
	}
	if isRib {
		return glowCol
	}
	if isSubRib {
		return ribCol
	}
	if uMod >= 15 && uMod <= 17 {
		return ribCol
	}
	return deckCol
}

func bakeASICVortexFrames(numFrames int) []byte {
	const (
		cols   = 20
		rows   = 6
		tiles  = cols * rows
		frameB = tiles * 32
		hPx    = rows * 8
	)
	out := make([]byte, numFrames*frameB)
	for f := 0; f < numFrames; f++ {
		dst := out[f*frameB : (f+1)*frameB]
		// 90-degree symmetric rotation over 8 frames -> seamless 360-degree spin + zoom!
		angle := float64(f) * (math.Pi / 2.0) / float64(numFrames)
		scale := 1.0 + 0.35*math.Sin(float64(f)*2.0*math.Pi/float64(numFrames))
		cosA := math.Cos(angle) * scale
		sinA := math.Sin(angle) * scale

		for py := 0; py < hPx; py++ {
			dy := float64(py - hPx/2)
			tileRow := py >> 3
			inTileY := py & 7
			for tx := 0; tx < cols; tx++ {
				tileIdx := tileRow*cols + tx
				rowOff := tileIdx*32 + inTileY*4
				basePx := tx << 3
				for pair := 0; pair < 4; pair++ {
					dx0 := float64(basePx + pair*2)
					dx1 := dx0 + 1
					c0 := sampleVortexBake(int(math.Floor(dx0*cosA-dy*sinA)), int(math.Floor(dx0*sinA+dy*cosA)))
					c1 := sampleVortexBake(int(math.Floor(dx1*cosA-dy*sinA)), int(math.Floor(dx1*sinA+dy*cosA)))
					dst[rowOff+pair] = (c0 << 4) | c1
				}
			}
		}
	}
	return out
}

func sampleVortexBake(u, v int) uint8 {
	um := u & 31
	vm := v & 31
	if um <= 1 || vm <= 1 || um >= 30 || vm >= 30 {
		return 15
	}
	if um <= 3 || vm <= 3 || um >= 28 || vm >= 28 {
		return 12
	}
	if (um+vm) == 31 || (um-vm) == 0 {
		return 10
	}
	if um >= 12 && um <= 19 && vm >= 12 && vm <= 19 {
		if um == 15 || um == 16 || vm == 15 || vm == 16 {
			return 14
		}
		return 7
	}
	return 2
}

// packMultiSprite32x32 packs a (32*N) x (32*M) image as N*M contiguous 32x32
// Mega Drive hardware sprites (each 16 column-major 8x8 4bpp tiles = 512 bytes).
func packMultiSprite32x32(pix []uint8, w, h int) []byte {
	sxCount := w / 32
	syCount := h / 32
	out := make([]byte, 0, (w/8)*(h/8)*32)
	for sy := 0; sy < syCount; sy++ {
		for sx := 0; sx < sxCount; sx++ {
			sub := make([]uint8, 32*32)
			for py := 0; py < 32; py++ {
				copy(sub[py*32:(py+1)*32], pix[(sy*32+py)*w+sx*32:(sy*32+py)*w+sx*32+32])
			}
			out = append(out, packSpriteTiles4bpp(sub, 32, 32)...)
		}
	}
	return out
}

func writeFile(path string, data []byte) {
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fatalf("write %s: %v", path, err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "bakeart: "+format+"\n", args...)
	os.Exit(1)
}
