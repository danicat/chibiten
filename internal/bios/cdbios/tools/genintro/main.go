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

// Command genintro bakes the Option A Cyber-Pastel Aurora + =^.^= Cream angel
// cat + chrome "CHIBITEN" 512-color Direct Color base frame into two compact
// ZX0-compressed 32x155 strips (4,960 B raw each, unpacking directly into the
// existing 6,976 B logoTileBuf WRAM buffer with zero extra WRAM).
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/danicat/chibiten/compress"
	"github.com/danicat/chibiten/internal/bake"
)

const (
	artHalfRows   = 64
	artStripRows  = 32
	artCols       = 155 // 160 H40 columns minus 5 YM7101 DRAM refresh slots (25, 57, 89, 121, 153)
	artStripBytes = artStripRows * artCols

	tagEmblem uint16 = 0x8000 // bit 15: sweep-reactive emblem (swept by Sub-68K via free N flag)
	tagAurora uint16 = 0x4000 // bit 14: aurora background / glow (shimmered by Sub-68K)

	catCrestW    uint8 = 40
	catCrestHalf uint8 = 20
	catCrestH    uint8 = 22
	catCrestX    uint8 = 60
	catCrestY    uint8 = 10
	catCrestEndY uint8 = catCrestY + catCrestH*2

	wordX      uint8 = 18
	wordEndX   uint8 = 142
	wordY      uint8 = 64
	wordEndY   uint8 = 96
	wordShadow uint8 = 98

	accentBarX    uint8 = 24
	accentBarEndX uint8 = 136
	accentBarY    uint8 = 102 // 4 rows (102..105) aligned to 2-row master grid
	accentBarEndY uint8 = 106
)

var biosSin64 = [64]int8{
	0, 6, 12, 19, 24, 30, 36, 41,
	45, 49, 53, 56, 59, 61, 63, 64,
	64, 64, 63, 61, 59, 56, 53, 49,
	45, 41, 36, 30, 24, 19, 12, 6,
	0, -6, -12, -19, -24, -30, -36, -41,
	-45, -49, -53, -56, -59, -61, -63, -64,
	-64, -64, -63, -61, -59, -56, -53, -49,
	-45, -41, -36, -30, -24, -19, -12, -6,
}

var introCatCrestHalf = [220]uint8{
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x66, 0x66,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x66, 0x44, 0x44,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x06, 0x44, 0x66, 0x66,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x66, 0x44, 0x44,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x06, 0x66, 0x66, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x61, 0x11, 0x60, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x06, 0x13, 0x33, 0x16, 0x60, 0x00,
	0x00, 0x66, 0x66, 0x00, 0x06, 0x13, 0x33, 0x31, 0x16, 0x66,
	0x06, 0x11, 0x11, 0x66, 0x06, 0x12, 0x33, 0x31, 0x11, 0x11,
	0x61, 0x55, 0x55, 0x55, 0x11, 0x22, 0x22, 0x22, 0x22, 0x22,
	0x61, 0x55, 0x55, 0x55, 0x51, 0x22, 0x22, 0x22, 0x22, 0x22,
	0x06, 0x11, 0x11, 0x55, 0x51, 0x22, 0x22, 0x12, 0x22, 0x22,
	0x61, 0x55, 0x55, 0x55, 0x11, 0x22, 0x21, 0x21, 0x22, 0x22,
	0x61, 0x55, 0x55, 0x55, 0x12, 0x22, 0x22, 0x22, 0x22, 0x22,
	0x06, 0x11, 0x11, 0x55, 0x11, 0x12, 0x22, 0x77, 0x22, 0x33,
	0x00, 0x61, 0x55, 0x55, 0x12, 0x22, 0x22, 0x22, 0x22, 0x23,
	0x00, 0x06, 0x11, 0x11, 0x51, 0x11, 0x22, 0x22, 0x22, 0x22,
	0x00, 0x00, 0x66, 0x66, 0x11, 0x22, 0x22, 0x22, 0x22, 0x22,
	0x00, 0x00, 0x00, 0x00, 0x61, 0x12, 0x22, 0x22, 0x22, 0x22,
	0x00, 0x00, 0x00, 0x00, 0x06, 0x61, 0x11, 0x22, 0x22, 0x22,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x06, 0x66, 0x11, 0x11, 0x11,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x66, 0x66, 0x66,
}

var introCatColors = [8]uint16{
	0x0000, // 0: transparent
	0x0624, // 1: Warm Plum Ink
	0x0CEE, // 2: Cream face
	0x0A8E, // 3: Strawberry pink
	0x06EE, // 4: Lemon-Gold halo
	0x0ECC, // 5: Pearlescent angel wing
	0x0EEE, // 6: Sticker halo glow
	0x0CAE, // 7: Rosy pastel cheek blush
}

var introAccentColors = [2]uint16{0x0EE8, 0x0CAE} // mint-cyan top, rose-pastel bottom

var introWordGlyphs = [7][8]uint8{
	{0x1E, 0x3F, 0x30, 0x30, 0x30, 0x30, 0x3F, 0x1E}, // C
	{0x33, 0x33, 0x33, 0x3F, 0x3F, 0x33, 0x33, 0x33}, // H
	{0x3F, 0x3F, 0x0C, 0x0C, 0x0C, 0x0C, 0x3F, 0x3F}, // I
	{0x3E, 0x3F, 0x33, 0x3E, 0x3E, 0x33, 0x3F, 0x3E}, // B
	{0x3F, 0x3F, 0x0C, 0x0C, 0x0C, 0x0C, 0x0C, 0x0C}, // T
	{0x3F, 0x3F, 0x30, 0x3E, 0x3E, 0x30, 0x3F, 0x3F}, // E
	{0x33, 0x3B, 0x3F, 0x3F, 0x37, 0x33, 0x33, 0x33}, // N
}

var introWordLetters = [8]uint8{0, 1, 2, 3, 2, 4, 5, 6}
var introHaloDX = [4]int8{-1, 1, 0, 0}
var introHaloDY = [4]int8{0, 0, -2, 2}

var introChromeRamp = [32]uint16{
	0x0EEE, 0x0EEE, 0x0EEC, 0x0EEA,
	0x0EC8, 0x0ECA, 0x0EA8, 0x0EAA,
	0x0E8A, 0x0E8C, 0x0E6C, 0x0C6C,
	0x0C4A, 0x0A28, 0x0826, 0x0624,
	0x0828, 0x0A4C, 0x0A6E, 0x0A8E,
	0x088E, 0x08AE, 0x06AE, 0x06CE,
	0x06EE, 0x08EE, 0x0AEE, 0x0CEE,
	0x0EEE, 0x0CEE, 0x0ACE, 0x08AC,
}

func packRGB(r, g, b int16) uint16 {
	if r < 0 {
		r = 0
	} else if r > 7 {
		r = 7
	}
	if g < 0 {
		g = 0
	} else if g > 7 {
		g = 7
	}
	if b < 0 {
		b = 0
	} else if b > 7 {
		b = 7
	}
	return (uint16(b) << 9) | (uint16(g) << 5) | (uint16(r) << 1)
}

func boostRGB(base uint16, dr, dg, db int16) uint16 {
	return packRGB(int16((base>>1)&7)+dr, int16((base>>5)&7)+dg, int16((base>>9)&7)+db)
}

func auroraWord(lx, y uint8) uint16 {
	w1 := int16(biosSin64[(lx>>1)&63])
	w2 := int16(biosSin64[(y>>1)&63])
	w3 := int16(biosSin64[((lx>>2)+(y>>1))&63])
	w4 := int16(biosSin64[(((lx+lx+lx)>>2)-(y>>2))&63])

	ribbon := (w1 + w3) >> 1
	curtain := (w2 + w4) >> 1
	twist := int16(biosSin64[uint8((int16(lx+y)>>2)+(ribbon>>3))&63])

	dx := int16(lx) - 80
	if dx < 0 {
		dx = -dx
	}
	dy := int16(y) - 56
	if dy < 0 {
		dy = -dy
	}
	dist := (dx << 1) + dy
	var halo int16
	if dist < 112 {
		halo = (112 - dist) >> 2
	}

	var edge int16
	if y < 14 {
		edge = int16(14-y) << 1
	} else if y > 113 {
		edge = int16(y-113) << 1
	}

	r := (23 + ((ribbon + twist) >> 2) + (curtain >> 3) + halo - edge) >> 3
	g := (19 + ((curtain - (ribbon >> 1) + (twist >> 1)) >> 2) + ((halo + (halo << 1)) >> 2) - edge) >> 3
	b := (38 + (((w2 >> 1) - (w1 >> 2) + (twist >> 1)) >> 1) + (halo >> 1) - (edge >> 1)) >> 3
	if b < 1 {
		b = 1
	}
	return packRGB(r, g, b)
}

func catCrestPixel(lx, y uint8) uint8 {
	if lx < catCrestX || lx >= catCrestX+catCrestW || y < catCrestY || y >= catCrestEndY {
		return 0
	}
	cx := lx - catCrestX
	if cx >= catCrestHalf {
		cx = (catCrestW - 1) - cx
	}
	cy := (y - catCrestY) >> 1
	b := introCatCrestHalf[(uint16(cy)<<3)+(uint16(cy)<<1)+uint16(cx>>1)]
	if (cx & 1) == 0 {
		return b >> 4
	}
	return b & 0x0F
}

func wordBit(lx, y uint8) bool {
	if lx < wordX || lx >= wordEndX || y < wordY || y >= wordEndY {
		return false
	}
	relX := lx - wordX
	inX := relX & 15
	if inX >= 12 {
		return false
	}
	rowBits := introWordGlyphs[introWordLetters[relX>>4]][(y-wordY)>>2]
	return (rowBits & (1 << (uint8(5) - (inX >> 1)))) != 0
}

func wordGlow(lx, y uint8) bool {
	if y+2 < wordY || y >= wordShadow+2 || lx+1 < wordX || lx > wordEndX+1 {
		return false
	}
	for k := 0; k < 4; k++ {
		nx := int16(lx) + int16(introHaloDX[k])
		ny := int16(y) + int16(introHaloDY[k])
		if nx >= 0 && ny >= 0 && wordBit(uint8(nx), uint8(ny)) {
			return true
		}
	}
	return false
}

func evalBasePixel(lx, y uint8) uint16 {
	if y >= catCrestY && y < catCrestEndY {
		mat := catCrestPixel(lx, y)
		if mat != 0 && mat != 6 {
			c := introCatColors[mat]
			if mat == 2 && y < catCrestY+22 {
				c = 0x0EEE
			} else if mat == 5 && lx < 80 {
				c = 0x0EEC
			}
			if mat != 1 {
				return c | tagEmblem
			}
			return c
		}
	} else if y >= wordY && y < wordShadow && lx >= wordX && lx <= wordEndX {
		if wordBit(lx, y) {
			return introChromeRamp[y-wordY] | tagEmblem
		}
		if lx > wordX && y >= wordY+2 && wordBit(lx-1, y-2) {
			return 0x0624 // Warm Plum Ink 3D drop shadow (untagged)
		}
	} else if y >= accentBarY && y < accentBarEndY && lx >= accentBarX && lx < accentBarEndX {
		return introAccentColors[(y-accentBarY)>>1] | tagEmblem
	}

	c := auroraWord(lx&^1, y)
	var glowG int16
	if catCrestPixel(lx, y) == 6 {
		glowG = 2
	} else if wordGlow(lx, y) {
		glowG = 1
	}
	if glowG > 0 {
		c = boostRGB(c, 2, glowG, 2)
	}
	return c | tagAurora
}

func formatGoString(b []byte) string {
	var out bytes.Buffer
	out.WriteString(`"" +` + "\n")
	const perLine = 16
	for i := 0; i < len(b); i += perLine {
		end := i + perLine
		if end > len(b) {
			end = len(b)
		}
		out.WriteString("\t\"")
		for _, v := range b[i:end] {
			_, _ = fmt.Fprintf(&out, "\\x%02x", v)
		}
		if end < len(b) {
			out.WriteString("\" +\n")
		} else {
			out.WriteString("\"\n")
		}
	}
	return out.String()
}

func main() {
	repoRoot := findRepoRoot()
	outPath := filepath.Join(repoRoot, "internal", "bios", "cdbios", "intro_art.go")

	palMap := make(map[uint16]uint8, 256)
	var palette []uint16
	uniqRGB := make(map[uint16]struct{}, 256)

	rawIdx := make([]byte, 0, artHalfRows*artCols)
	for r := uint8(0); r < artHalfRows; r++ {
		y := r << 1 // even scanline 0, 2, ..., 126 (each row doubles to 2 scanlines)
		for lx := uint8(0); lx < 160; lx++ {
			if (lx & 31) == 25 {
				continue
			}
			tagged := evalBasePixel(lx, y)
			if (tagged&tagAurora) != 0 && (tagged&tagEmblem) != 0 {
				fatalf("pixel (%d,%d) has both aurora and emblem tags set", lx, y)
			}
			uniqRGB[tagged&0x0EEE] = struct{}{}
			idx, ok := palMap[tagged]
			if !ok {
				if len(palette) >= 256 {
					fatalf("base frame exceeded 256 unique tagged colors")
				}
				idx = uint8(len(palette))
				palMap[tagged] = idx
				palette = append(palette, tagged)
			}
			rawIdx = append(rawIdx, idx)
		}
	}
	if len(rawIdx) != artHalfRows*artCols {
		fatalf("generated %d pixels, want %d", len(rawIdx), artHalfRows*artCols)
	}

	topRaw := rawIdx[:artStripBytes]
	botRaw := rawIdx[artStripBytes:]

	topZX0, err := bake.CompressZX0(topRaw)
	if err != nil {
		fatalf("compress top strip: %v", err)
	}
	botZX0, err := bake.CompressZX0(botRaw)
	if err != nil {
		fatalf("compress bottom strip: %v", err)
	}

	// Verify exact round-trip decompression before emitting code.
	verifyBuf := make([]byte, artStripBytes)
	if n := compress.ZX0UnpackString(string(topZX0), verifyBuf); n != artStripBytes || !bytes.Equal(verifyBuf, topRaw) {
		fatalf("top strip ZX0 round-trip mismatch (got %d bytes)", n)
	}
	if n := compress.ZX0UnpackString(string(botZX0), verifyBuf); n != artStripBytes || !bytes.Equal(verifyBuf, botRaw) {
		fatalf("bottom strip ZX0 round-trip mismatch (got %d bytes)", n)
	}

	var src bytes.Buffer
	src.WriteString(`// Copyright 2026 Daniela Petruzalek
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

//go:build cdbios_directcolor

// Code generated by internal/bios/cdbios/tools/genintro; DO NOT EDIT.

package main

const (
	introArtHalfRows   = 64
	introArtStripRows  = 32
	introArtCols       = 155
	introArtStripBytes = introArtStripRows * introArtCols // 4960 B (unpacks into logoTileBuf)

	introTagEmblem uint16 = 0x8000 // bit 15: sweep-reactive emblem (cat crest, CHIBITEN, accent bar)
	introTagAurora uint16 = 0x4000 // bit 14: shimmerable cyber-pastel aurora background
)

// introArtPalette maps 8-bit indices to tagged 9-bit Mega Drive BGR333 words.
`)
	_, _ = fmt.Fprintf(&src, "var introArtPalette = [%d]uint16{\n", len(palette))
	for i := 0; i < len(palette); i += 8 {
		end := i + 8
		if end > len(palette) {
			end = len(palette)
		}
		src.WriteString("\t")
		for j := i; j < end; j++ {
			if j > i {
				src.WriteString(" ")
			}
			_, _ = fmt.Fprintf(&src, "0x%04X,", palette[j])
		}
		src.WriteString("\n")
	}
	src.WriteString("}\n\n")
	_, _ = fmt.Fprintf(&src, "// introArtTopZX0 is ZX0-compressed rows 0..31 (scanlines 0..63): %d B -> %d B.\n", len(topZX0), artStripBytes)
	src.WriteString("const introArtTopZX0 = " + formatGoString(topZX0) + "\n")
	_, _ = fmt.Fprintf(&src, "// introArtBotZX0 is ZX0-compressed rows 32..63 (scanlines 64..127): %d B -> %d B.\n", len(botZX0), artStripBytes)
	src.WriteString("const introArtBotZX0 = " + formatGoString(botZX0))

	if err := os.WriteFile(outPath, src.Bytes(), 0o644); err != nil {
		fatalf("write %s: %v", outPath, err)
	}
	fmt.Printf("Wrote %s: %d unique RGB333 colors, %d tagged palette entries (%d B), topZX0=%d B, botZX0=%d B (total=%d B)\n",
		outPath, len(uniqRGB), len(palette), len(palette)*2, len(topZX0), len(botZX0), len(palette)*2+len(topZX0)+len(botZX0))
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
	_, _ = fmt.Fprintf(os.Stderr, "genintro: "+format+"\n", args...)
	os.Exit(1)
}
