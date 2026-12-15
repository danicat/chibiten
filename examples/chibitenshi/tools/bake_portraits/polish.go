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

import "github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"

// replaceIdxOutside replaces every pixel equal to fromIdx outside keepBox with toIdx.
func replaceIdxOutside(c *bakeart.Canvas, fromIdx, toIdx uint8, keepBox rectBox) {
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			if !keepBox.contains(x, y) && c.Get(x, y) == fromIdx {
				c.Set(x, y, toIdx)
			}
		}
	}
}

// polishPortraitEyes applies targeted 48x64 pixel-art hygiene verified by 4x visual QA:
//   - Restores thin 1px closed-mouth smiles swallowed during bucket downsampling (Paprika, Honeybell F0).
//   - Cleans warm-cream pixels that quantized to Pal2 pastel pink (11) on white feathers/collars (Ticktock, Nemu, Honeybell).
func polishPortraitEyes(slug string, c *bakeart.Canvas, isTalk bool) {
	switch slug {
	case "paprika":
		if !isTalk {
			// Restore Paprika's warm, cheerful closed-mouth anime smile (Pal 1: 6=warm shadow, 7=rosy coral).
			c.Set(25, 43, 6)
			c.Set(26, 44, 7)
			c.Set(27, 44, 7)
			c.Set(28, 44, 7)
			c.Set(29, 44, 7)
			c.Set(30, 43, 6)
		}
	case "ticktock":
		// Ticktock's face feathers, plume, and cravat are crisp white/cream, never pastel pink (11).
		replaceIdxOutside(c, 11, 4, rectBox{-1, -1, -1, -1})
	case "nemu":
		// Nemu's owl facial disc, pom-pom, and chest feathers are crisp white, never pastel pink (11).
		replaceIdxOutside(c, 11, 4, rectBox{29, 32, 38, 43})
	case "honeybell":
		// Honeybell's fluffy collar and wings are crisp white, never pastel pink (11).
		replaceIdxOutside(c, 11, 4, rectBox{22, 43, 35, 53})
		if !isTalk {
			// Restore Honeybell's warm regal closed-mouth smile (Pal 2: 8=deep brown).
			c.Set(26, 47, 8)
			c.Set(27, 48, 8)
			c.Set(28, 48, 8)
			c.Set(29, 48, 8)
			c.Set(30, 48, 8)
			c.Set(31, 47, 8)
		}
	}
}
