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

package palette

import "github.com/danicat/chibiten"

// Shadow/Highlight sprite operator constants for Palette 3.
// When Shadow/Highlight mode is enabled, sprites using Palette 3 render
// color index 14 as a highlight operator and color index 15 as a shadow
// operator over the underlying plane or backdrop pixel.
const (
	SpriteOperatorPalette uint8 = 3
	SpriteHighlightIndex  uint8 = 14
	SpriteShadowIndex     uint8 = 15
)

// SetShadowHighlight enables or disables Mega Drive VDP Shadow/Highlight mode
// (VDP Register 12 bit 3, ~183 effective shades). On Mega Drive / Sega CD
// hardware it updates Register 12 while preserving active H40/H32 and interlace
// bits. On Desktop/Headless hosts it toggles Shadow/Highlight visual compositing.
func SetShadowHighlight(screen *chibiten.Screen, enabled bool) {
	setShadowHighlightPlatform(screen, enabled)
}

// IsShadowHighlightEnabled reports whether Shadow/Highlight mode is currently
// enabled via SetShadowHighlight.
func IsShadowHighlightEnabled() bool {
	return isShadowHighlightEnabledPlatform()
}

// OperatorSpriteAttr packs a 16-bit VDP Sprite Attribute Table attribute word
// bound to Palette 3 for Shadow/Highlight operator sprites (color index 14 =
// highlight, color index 15 = shadow). The returned value can be passed directly
// to (*chibiten.Screen).SetSpriteRaw.
func OperatorSpriteAttr(tile uint16, hFlip, vFlip, highPrio bool) uint16 {
	w := (tile & 0x07FF) | (uint16(SpriteOperatorPalette) << 13)
	if hFlip {
		w |= 1 << 11
	}
	if vFlip {
		w |= 1 << 12
	}
	if highPrio {
		w |= 1 << 15
	}
	return w
}
