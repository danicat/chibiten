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

package chibiten

import "github.com/danicat/chibiten/internal/hal/md"

// Mega Drive H40 display, VDP tile, nametable, CRAM, and sprite constants.
const (
	ScreenWidth      = md.ScreenWidth
	ScreenHeight     = md.ScreenHeight
	MaxSprites       = md.MaxSprites
	MaxTiles         = md.MaxTiles
	MaxVRAMTiles     = md.MaxVRAMTiles
	CRAMPalettes     = md.CRAMPalettes
	ColorsPerPalette = md.ColorsPerPalette
	CRAMColors       = md.CRAMColors
	PlaneWidthCells  = md.PlaneWidthCells
	PlaneHeightCells = md.PlaneHeightCells

	PlaneSize32x32  uint8 = md.VDPReg16Plane32x32
	PlaneSize64x32  uint8 = md.VDPReg16Plane64x32
	PlaneSize128x32 uint8 = md.VDPReg16Plane128x32
	PlaneSize32x64  uint8 = md.VDPReg16Plane32x64
	PlaneSize64x64  uint8 = md.VDPReg16Plane64x64
)

// StaticError is a zero-allocation compile-time error string compatible with Strict Hardware Go v1.
type StaticError string

// Error returns the error message string.
func (e StaticError) Error() string {
	return string(e)
}

// Game defines the frame-driven interface implemented by Chibiten games.
// Under chibiten_md builds, Game interface calls devirtualize statically at compile time.
type Game interface {
	Update() error
	Draw(screen *Screen)
	Layout(outsideWidth, outsideHeight int) (screenWidth, screenHeight int)
}

// FrameGame defines the unified single-pass frame interface where game logic
// and VDP staging run together in Step(screen) without split Update/Draw flags.
type FrameGame interface {
	Step(screen *Screen) error
	Layout(outsideWidth, outsideHeight int) (screenWidth, screenHeight int)
}
