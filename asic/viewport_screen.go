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

//go:build !chibiten_scd_sub

package asic

import "github.com/danicat/chibiten"

// BindPlane writes the column-major VDP nametable tile indices for this viewport
// onto plane starting at (startCol, startRow).
func (v *Viewport) BindPlane(screen *chibiten.Screen, plane chibiten.Plane, startCol, startRow, pal uint8, prio bool) {
	for row := uint16(0); row < v.rows; row++ {
		y := startRow + uint8(row)
		for col := uint16(0); col < v.cols; col++ {
			tile := v.baseTile + col*v.rows + row
			screen.SetTile(plane, startCol+uint8(col), y, tile, pal, false, false, prio)
		}
	}
}

// RenderPerspective advances the viewport by one frame using a live 3D perspective
// floor trace. Call from Draw(screen) after any bulk plane/tile setup.
func (v *Viewport) RenderPerspective(screen *chibiten.Screen, p Perspective) {
	if !v.sceneLoaded {
		return
	}
	v.platformRenderPerspective(screen, p)
}

// RenderAffine advances the viewport by one frame using a live 2D hardware
// rotation and scaling trace. Call from Draw(screen) after any bulk plane/tile setup.
func (v *Viewport) RenderAffine(screen *chibiten.Screen, a Affine) {
	if !v.sceneLoaded {
		return
	}
	v.platformRenderAffine(screen, a)
}
