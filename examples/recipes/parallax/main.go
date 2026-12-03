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

// Recipe: H40 multi-band cell-row parallax scrolling with ConfigureMode and BeginBulkLoad.
// Run on desktop: go run ./examples/recipes/parallax
// Build ROM:      go run ./cmd/chibiten build -o build/parallax.md ./examples/recipes/parallax
package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
)

type parallaxGame struct {
	initialized bool
	camX        int16
}

var (
	skyTile   = [32]byte{0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22, 0x22}
	hillTile  = [32]byte{0x00, 0x03, 0x30, 0x00, 0x03, 0x33, 0x33, 0x00, 0x33, 0x33, 0x33, 0x30, 0x33, 0x33, 0x33, 0x33, 0x34, 0x44, 0x44, 0x43, 0x44, 0x44, 0x44, 0x44, 0x44, 0x44, 0x44, 0x44, 0x44, 0x44, 0x44, 0x44}
	floorTile = [32]byte{0x55, 0x55, 0x55, 0x55, 0x56, 0x56, 0x56, 0x56, 0x65, 0x65, 0x65, 0x65, 0x55, 0x55, 0x55, 0x55, 0x55, 0x55, 0x55, 0x55, 0x56, 0x56, 0x56, 0x56, 0x65, 0x65, 0x65, 0x65, 0x55, 0x55, 0x55, 0x55}
)

func (g *parallaxGame) Update() error {
	if input.IsHeld(0, input.BtnRight) {
		g.camX += 2
	} else if input.IsHeld(0, input.BtnLeft) {
		g.camX -= 2
	} else {
		g.camX++
	}
	return nil
}

func (g *parallaxGame) Draw(screen *chibiten.Screen) {
	if !g.initialized {
		g.initialized = true
		screen.ConfigureMode(chibiten.Mode320x224, chibiten.PlaneSize64x32)
		screen.BeginBulkLoad()
		screen.SetPaletteColor(0, 0, 0, 1, 3)
		screen.SetPaletteColor(0, 1, 1, 2, 5)
		screen.SetPaletteColor(0, 2, 1, 3, 6)
		screen.SetPaletteColor(0, 3, 1, 5, 2)
		screen.SetPaletteColor(0, 4, 0, 3, 1)
		screen.SetPaletteColor(0, 5, 5, 3, 1)
		screen.SetPaletteColor(0, 6, 3, 2, 0)
		screen.LoadTile(1, skyTile)
		screen.LoadTile(2, hillTile)
		screen.LoadTile(3, floorTile)

		// Plane B: sky bands + distant hills.
		for y := uint8(0); y < 12; y++ {
			for x := uint8(0); x < 64; x++ {
				screen.SetTile(chibiten.PlaneB, x, y, 1, 0, false, false, false)
			}
		}
		for y := uint8(12); y < 22; y++ {
			for x := uint8(0); x < 64; x++ {
				screen.SetTile(chibiten.PlaneB, x, y, 2, 0, false, false, false)
			}
		}
		// Plane A: foreground ground strip.
		for y := uint8(22); y < 28; y++ {
			for x := uint8(0); x < 64; x++ {
				screen.SetTile(chibiten.PlaneA, x, y, 3, 0, false, false, true)
			}
		}
		screen.EndBulkLoad()
	}

	// Cell-row parallax: clouds (0.25x), hills (0.5x), foreground (1x).
	screen.SetHScrollStripRange(chibiten.PlaneB, 0, 12, -(g.camX >> 2))
	screen.SetHScrollStripRange(chibiten.PlaneB, 12, 28, -(g.camX >> 1))
	screen.SetHScrollStripRange(chibiten.PlaneA, 0, 28, -g.camX)
}

func (g *parallaxGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func main() {
	var g parallaxGame
	if err := chibiten.Run(&g); err != nil {
		panic(err)
	}
}
