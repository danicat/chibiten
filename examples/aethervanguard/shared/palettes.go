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

package shared

// Read-only pre-flattened 48-byte RGB333 palettes (0..7 per channel, 16 colors each).
// Kept strictly immutable so chibitenc places them in .rodata (0 bytes Main-68K WRAM .bss/.data).
var (
	// InitPalettes holds the 4 initial CRAM palettes (Pal 0 Space BG, Pal 1 Hero/HUD, Pal 2 Enemies/Boss, Pal 3 FX/Bullets).
	InitPalettes = [4][48]byte{
		{
			0, 0, 1, 0, 0, 2, 0, 1, 3, 1, 1, 4,
			1, 2, 5, 1, 3, 6, 2, 4, 6, 3, 5, 7,
			5, 6, 7, 7, 7, 7, 3, 2, 1, 5, 3, 2,
			6, 5, 3, 2, 2, 3, 4, 4, 5, 2, 7, 7,
		},
		{
			0, 0, 0, 0, 0, 1, 1, 2, 3, 2, 3, 5,
			4, 5, 6, 6, 6, 7, 7, 7, 7, 0, 4, 6,
			2, 6, 7, 5, 7, 7, 6, 2, 0, 7, 4, 0,
			7, 7, 2, 0, 5, 2, 2, 7, 4, 7, 2, 2,
		},
		{
			0, 0, 0, 1, 0, 1, 2, 1, 2, 3, 2, 3,
			4, 4, 5, 6, 6, 6, 4, 0, 1, 6, 1, 1,
			7, 2, 2, 6, 3, 0, 7, 5, 0, 7, 7, 3,
			1, 4, 6, 3, 7, 7, 5, 4, 3, 7, 7, 7,
		},
		{
			0, 0, 0, 1, 0, 1, 7, 1, 1, 7, 3, 2,
			7, 7, 6, 0, 4, 7, 2, 6, 7, 6, 7, 7,
			7, 7, 7, 4, 1, 0, 6, 2, 0, 7, 4, 0,
			7, 6, 1, 7, 7, 4, 4, 2, 7, 1, 7, 4,
		},
	}

	// PalStation is the Stage 1A Exploding Colony Station Palette 0.
	PalStation = [48]byte{
		0, 0, 1, 1, 0, 1, 1, 1, 2, 2, 2, 3,
		3, 3, 4, 4, 4, 5, 5, 5, 6, 6, 6, 7,
		6, 4, 0, 7, 7, 7, 4, 0, 0, 6, 1, 0,
		7, 3, 0, 7, 6, 1, 1, 3, 5, 2, 7, 7,
	}

	// PalSpace is the Stage 1B Deep Cobalt Space Palette 0.
	PalSpace = [48]byte{
		0, 0, 1, 0, 0, 2, 0, 1, 3, 1, 1, 4,
		1, 2, 5, 1, 3, 6, 2, 4, 6, 3, 5, 7,
		5, 6, 7, 7, 7, 7, 3, 2, 1, 5, 3, 2,
		6, 5, 3, 2, 2, 3, 4, 4, 5, 2, 7, 7,
	}

	// PalSpaceBelt is the Stage 1C Asteroid Belt Palette 0 (warm rocky boulder tint on indices 13..14).
	PalSpaceBelt = [48]byte{
		0, 0, 1, 0, 0, 2, 0, 1, 3, 1, 1, 4,
		1, 2, 5, 1, 3, 6, 2, 4, 6, 3, 5, 7,
		5, 6, 7, 7, 7, 7, 3, 2, 1, 5, 3, 2,
		6, 5, 3, 3, 2, 2, 5, 4, 4, 2, 7, 7,
	}

	// PalEarthOrbit is the Stage 2A Earth Orbital Blue-and-Green Palette 0.
	PalEarthOrbit = [48]byte{
		0, 0, 1, 0, 1, 3, 0, 2, 5, 0, 4, 7,
		1, 5, 7, 3, 6, 7, 5, 6, 7, 7, 7, 7,
		1, 3, 1, 2, 5, 1, 4, 6, 2, 5, 4, 2,
		6, 5, 3, 2, 2, 3, 3, 4, 5, 5, 7, 7,
	}

	// PalReentry is the Stage 2B Atmospheric Re-Entry Firestorm Palette 0.
	PalReentry = [48]byte{
		2, 0, 0, 0, 1, 4, 0, 3, 6, 1, 5, 7,
		5, 1, 0, 7, 3, 0, 7, 5, 2, 7, 7, 6,
		1, 4, 1, 2, 5, 2, 4, 6, 2, 6, 4, 2,
		7, 6, 3, 4, 1, 0, 7, 3, 0, 7, 7, 3,
	}

	// PalSingularity is the Stage 3 & Boss Singularity Violet Palette 0.
	PalSingularity = [48]byte{
		0, 0, 1, 1, 0, 2, 2, 0, 4, 3, 1, 5,
		4, 1, 6, 5, 2, 7, 2, 5, 7, 4, 7, 7,
		7, 5, 1, 7, 7, 7, 0, 0, 0, 5, 2, 0,
		7, 3, 0, 1, 0, 3, 3, 2, 6, 7, 7, 5,
	}

	// PalDawn is the Earth Dawn Ending Palette 0.
	PalDawn = [48]byte{
		0, 1, 3, 0, 2, 4, 1, 3, 5, 2, 4, 6,
		3, 5, 7, 5, 6, 7, 7, 7, 7, 7, 6, 4,
		7, 5, 2, 7, 7, 6, 1, 4, 2, 4, 5, 6,
		6, 7, 7, 1, 2, 4, 3, 4, 5, 7, 6, 3,
	}
)
