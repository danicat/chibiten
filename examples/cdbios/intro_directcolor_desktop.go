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

//go:build !chibiten_md && cdbios_directcolor

package main

import (
	"github.com/danicat/chibiten/compress"
	"github.com/danicat/chibiten/x/directcolor"
)

// Sweep band half-width in visual diagonal units (x*2 + y).
const introSweepHalfW int16 = 18

var (
	desktopIntroMaster [introArtHalfRows * introArtCols]uint16
	desktopIntroDx2Lx  [introArtCols]int16
	desktopIntroLoaded bool
)

func introPackRGB(r, g, b int16) uint16 {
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

func introBoostRGB(base uint16, dr, dg, db int16) uint16 {
	return introPackRGB(int16((base>>1)&7)+dr, int16((base>>5)&7)+dg, int16((base>>9)&7)+db)
}

func loadDesktopIntroMaster() {
	if desktopIntroLoaded {
		return
	}
	desktopIntroLoaded = true

	var strip [introArtStripBytes]byte
	compress.ZX0UnpackString(introArtTopZX0, strip[:])
	for i := 0; i < introArtStripBytes; i++ {
		desktopIntroMaster[i] = introArtPalette[strip[i]]
	}
	compress.ZX0UnpackString(introArtBotZX0, strip[:])
	for i := 0; i < introArtStripBytes; i++ {
		desktopIntroMaster[introArtStripBytes+i] = introArtPalette[strip[i]]
	}

	dx := 0
	for lx := uint8(0); lx < directcolor.Width; lx++ {
		if (lx & 31) == 25 {
			continue
		}
		desktopIntroDx2Lx[dx] = int16(lx) << 1
		dx++
	}
}

// renderDesktopIntroFrame reproduces the exact 12.5 MHz Sub-68K 1M/1M intro
// renderer (32-row 3-tier cyber-pastel aurora curtain + diagonal prismatic
// specular light sweep over the pre-baked ZX0 base frame) for Desktop/Headless parity.
func renderDesktopIntroFrame(surf *directcolor.Surface, introFrame uint16) {
	loadDesktopIntroMaster()

	waveY := int(introFrame>>1) & 127
	sweepPos := int16((introFrame&127)<<2) - 40

	for y := uint8(0); y < introLineCount; y++ {
		rowOff := int(y>>1) * introArtCols
		rel := (int(y) - waveY) & 127
		var aurDR, aurDG, aurDB int16
		aurShimmer := false
		if rel < 12 {
			aurDR, aurDG, aurDB = 0, 1, 1 // cool mint-cyan aurora curtain
			aurShimmer = true
		} else if rel < 20 {
			aurDR, aurDG, aurDB = 1, 1, 1 // luminous aurora crest
			aurShimmer = true
		} else if rel < 32 {
			aurDR, aurDG, aurDB = 1, 0, 1 // warm rose-violet aurora curtain
			aurShimmer = true
		}

		for dx := 0; dx < introArtCols; dx++ {
			w := desktopIntroMaster[rowOff+dx]
			c := w & 0x0EEE
			if (w & introTagAurora) != 0 {
				if aurShimmer {
					c = introBoostRGB(c, aurDR, aurDG, aurDB)
				}
			} else if (w & introTagEmblem) != 0 {
				diag := desktopIntroDx2Lx[dx] + int16(y&^1) - sweepPos
				ad := diag
				if ad < 0 {
					ad = -ad
				}
				if ad < introSweepHalfW {
					if ad <= 4 {
						c = 0x0EEE
					} else if ad <= 11 {
						if diag < 0 {
							c = introBoostRGB(c, 1, 7, 7)
						} else {
							c = introBoostRGB(c, 7, 2, 1)
						}
					} else {
						c = introBoostRGB(c, 1, 1, 1)
					}
				}
			}
			surf.SetPixel(uint8(dx), y, c)
		}
	}
}

func biosNewIntroSurface() directcolor.Surface {
	return directcolor.NewWordRAM1MSurface(0, introLineCount)
}

func biosIntroStart(surf *directcolor.Surface) bool {
	renderDesktopIntroFrame(surf, 0)
	return true
}

func biosIntroStepAsync(surf *directcolor.Surface, nextFrame uint16) {
	// On Desktop/Headless there is no 1-frame pipeline delay, so render the current frame.
	f := nextFrame
	if f > 0 {
		f--
	}
	renderDesktopIntroFrame(surf, f)
}

func biosIntroEnd() {}
