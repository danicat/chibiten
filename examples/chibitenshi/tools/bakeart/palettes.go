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
	"fmt"
	"image/color"
)

// Locked palettes (universal across every scene and stage, verbatim from GDD-04).
var (
	// Pal1Paprika is Palette 1 (locked for Paprika Cat-Girl and Pure Cat forms).
	Pal1Paprika = [16][3]uint8{
		{0, 0, 0},
		{0, 0, 1},
		{1, 1, 2},
		{2, 2, 3},
		{3, 3, 4},
		{7, 6, 5},
		{7, 5, 4},
		{7, 4, 4},
		{5, 7, 2},
		{4, 6, 1},
		{3, 6, 7},
		{1, 4, 6},
		{7, 7, 7},
		{5, 6, 7},
		{7, 6, 1},
		{6, 4, 0},
	}

	// Pal2Universal is Palette 2 (locked for Companions, Pickups, FX, Gizmos, Enemies, and Bosses).
	Pal2Universal = [16][3]uint8{
		{0, 0, 0},
		{0, 0, 1},
		{1, 1, 2},
		{2, 2, 3},
		{7, 7, 7},
		{5, 6, 7},
		{7, 7, 1},
		{7, 4, 1},
		{4, 2, 0},
		{7, 2, 4},
		{6, 1, 2},
		{7, 5, 6},
		{1, 7, 3},
		{0, 4, 3},
		{2, 6, 7},
		{1, 3, 6},
	}
)

// Per-biome swappable palettes (Pal 0 Plane B parallax, Pal 3 Plane A foreground + locked HUD).
var (
	// Stage1Pal0 is Stage 1 (Sunlit Sky Meadow) Plane B parallax palette.
	Stage1Pal0 = [16][3]uint8{
		{2, 4, 7},
		{2, 4, 7},
		{3, 5, 7},
		{5, 6, 7},
		{7, 7, 7},
		{4, 5, 7},
		{3, 4, 6},
		{2, 2, 5},
		{3, 6, 2},
		{1, 5, 1},
		{0, 3, 1},
		{7, 3, 2},
		{7, 6, 5},
		{3, 3, 5},
		{1, 3, 7},
		{0, 0, 1},
	}

	// Stage1Pal3 is Stage 1 (Sunlit Sky Meadow) Plane A terrain + HUD palette.
	Stage1Pal3 = [16][3]uint8{
		{0, 0, 0},
		{0, 0, 1},
		{3, 7, 1},
		{1, 5, 1},
		{0, 3, 1},
		{7, 5, 4},
		{6, 3, 2},
		{4, 2, 1},
		{7, 5, 2},
		{5, 3, 0},
		{7, 7, 7},
		{5, 6, 7},
		{2, 4, 6},
		{7, 3, 5},
		{7, 7, 2},
		{2, 6, 7},
	}

	// Biome2Pal0 is Stage 2 (Honeycomb Windmills) Plane B parallax palette.
	Biome2Pal0 = [16][3]uint8{
		{7, 4, 2},
		{7, 4, 2},
		{7, 5, 3},
		{7, 6, 4},
		{7, 7, 6},
		{7, 5, 5},
		{6, 3, 4},
		{4, 2, 3},
		{6, 4, 1},
		{5, 3, 1},
		{3, 2, 1},
		{7, 6, 2},
		{6, 3, 2},
		{5, 4, 5},
		{6, 5, 2},
		{2, 1, 1},
	}

	// Biome2Pal3 is Stage 2 (Honeycomb Windmills) Plane A terrain + HUD palette.
	Biome2Pal3 = [16][3]uint8{
		{0, 0, 0},
		{0, 0, 1},
		{7, 6, 2},
		{6, 4, 1},
		{4, 2, 0},
		{7, 4, 2},
		{6, 2, 1},
		{4, 1, 1},
		{7, 7, 4},
		{5, 5, 2},
		{7, 7, 7},
		{5, 6, 7},
		{2, 4, 6},
		{2, 6, 2},
		{7, 7, 1},
		{3, 5, 6},
	}

	// Biome3Pal0 is Stage 3 (Lantern Cloud Harbor) Plane B parallax palette.
	Biome3Pal0 = [16][3]uint8{
		{1, 1, 4},
		{1, 1, 4},
		{2, 1, 5},
		{3, 2, 5},
		{5, 4, 6},
		{3, 3, 5},
		{2, 2, 4},
		{1, 2, 3},
		{1, 4, 4},
		{0, 3, 4},
		{0, 2, 3},
		{7, 6, 3},
		{7, 4, 1},
		{6, 2, 2},
		{3, 5, 5},
		{0, 0, 2},
	}

	// Biome3Pal3 is Stage 3 (Lantern Cloud Harbor) Plane A terrain + HUD palette.
	Biome3Pal3 = [16][3]uint8{
		{0, 0, 0},
		{0, 0, 1},
		{5, 4, 3},
		{4, 3, 2},
		{2, 1, 1},
		{2, 6, 5},
		{1, 4, 4},
		{0, 2, 3},
		{7, 6, 2},
		{7, 4, 1},
		{7, 7, 7},
		{5, 6, 7},
		{2, 4, 6},
		{7, 2, 2},
		{7, 7, 4},
		{4, 3, 5},
	}

	// Biome4Pal0 is Stage 4 (Crystal Aurora Caverns) Plane B parallax palette.
	Biome4Pal0 = [16][3]uint8{
		{0, 0, 3},
		{0, 0, 3},
		{0, 1, 4},
		{1, 2, 5},
		{3, 7, 6},
		{1, 5, 5},
		{5, 3, 7},
		{3, 1, 5},
		{4, 5, 7},
		{2, 3, 6},
		{1, 1, 4},
		{7, 6, 7},
		{6, 4, 7},
		{2, 4, 6},
		{4, 7, 7},
		{0, 0, 1},
	}

	// Biome4Pal3 is Stage 4 (Crystal Aurora Caverns) Plane A terrain + HUD palette.
	Biome4Pal3 = [16][3]uint8{
		{0, 0, 0},
		{0, 0, 1},
		{4, 7, 7},
		{2, 5, 6},
		{1, 3, 5},
		{6, 4, 7},
		{4, 2, 6},
		{2, 1, 4},
		{3, 4, 6},
		{2, 2, 4},
		{7, 7, 7},
		{5, 6, 7},
		{2, 4, 6},
		{7, 4, 6},
		{3, 7, 4},
		{7, 7, 5},
	}

	// Biome5Pal0 is Stage 5 (Starlit Clocktower) Plane B parallax palette.
	Biome5Pal0 = [16][3]uint8{
		{1, 0, 3},
		{1, 0, 3},
		{2, 0, 4},
		{3, 1, 5},
		{7, 7, 5},
		{7, 6, 3},
		{6, 4, 1},
		{4, 3, 1},
		{3, 2, 1},
		{4, 3, 6},
		{2, 2, 4},
		{1, 1, 3},
		{5, 4, 7},
		{7, 5, 2},
		{3, 2, 5},
		{0, 0, 1},
	}

	// Biome5Pal3 is Stage 5 (Starlit Clocktower) Plane A terrain + HUD palette.
	Biome5Pal3 = [16][3]uint8{
		{0, 0, 0},
		{0, 0, 1},
		{7, 6, 7},
		{5, 5, 6},
		{3, 3, 5},
		{7, 6, 1},
		{6, 4, 0},
		{4, 2, 0},
		{4, 2, 6},
		{2, 1, 4},
		{7, 7, 7},
		{5, 6, 7},
		{2, 4, 6},
		{7, 2, 4},
		{7, 7, 3},
		{2, 5, 7},
	}
)

// RGB333ToNRGBA converts a 9-bit Mega Drive RGB333 triple (0..7 per channel) to 8-bit NRGBA.
func RGB333ToNRGBA(rgb [3]uint8) color.NRGBA {
	return color.NRGBA{
		R: uint8(uint16(rgb[0]) * 255 / 7),
		G: uint8(uint16(rgb[1]) * 255 / 7),
		B: uint8(uint16(rgb[2]) * 255 / 7),
		A: 255,
	}
}

// PalToNRGBA converts a 16-entry RGB333 palette into 8-bit NRGBA colors with index 0 transparent.
func PalToNRGBA(pal [16][3]uint8) [16]color.NRGBA {
	var out [16]color.NRGBA
	out[0] = color.NRGBA{R: 0, G: 0, B: 0, A: 0}
	for i := 1; i < 16; i++ {
		out[i] = RGB333ToNRGBA(pal[i])
	}
	return out
}

// VerifyPal3HUDLock validates that Palette 3 preserves the locked Window HUD and dialogue indices:
// index 1={0,0,1}, index 10={7,7,7}, index 11={5,6,7}, index 12={2,4,6}.
func VerifyPal3HUDLock(pal [16][3]uint8) error {
	checks := []struct {
		idx  int
		want [3]uint8
		role string
	}{
		{1, [3]uint8{0, 0, 1}, "ink outline"},
		{10, [3]uint8{7, 7, 7}, "HUD/font white"},
		{11, [3]uint8{5, 6, 7}, "HUD pastel fill"},
		{12, [3]uint8{2, 4, 6}, "HUD border"},
	}
	for _, ck := range checks {
		if pal[ck.idx] != ck.want {
			return fmt.Errorf("pal3 HUD lock violated at index %d (%s): got %v, want %v",
				ck.idx, ck.role, pal[ck.idx], ck.want)
		}
	}
	return nil
}

// NearestPalIndex returns the closest palette index in [startIdx..15] to c using perceptual RGB distance.
func NearestPalIndex(c color.NRGBA, pal [16][3]uint8, startIdx int) uint8 {
	if startIdx < 0 {
		startIdx = 0
	}
	if startIdx > 15 {
		startIdx = 15
	}
	bestIdx := uint8(startIdx)
	bestDist := int64(1 << 60)
	cr, cg, cb := int64(c.R), int64(c.G), int64(c.B)
	for i := startIdx; i < 16; i++ {
		p := RGB333ToNRGBA(pal[i])
		dr := cr - int64(p.R)
		dg := cg - int64(p.G)
		db := cb - int64(p.B)
		// Redmean-inspired perceptual weights (2:4:3)
		dist := 2*dr*dr + 4*dg*dg + 3*db*db
		if dist < bestDist {
			bestDist = dist
			bestIdx = uint8(i)
		}
	}
	return bestIdx
}
