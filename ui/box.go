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

package ui

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/tilemap"
)

// Box9 draws bordered dialog frames using 9 consecutive VRAM tiles (TL, T, TR, L, C, R, BL, B, BR).
type Box9 struct {
	BaseTile uint16
	Pal      uint8
	Prio     bool
}

// CenterCell returns the packed interior fill cell (BaseTile + 4).
func (b *Box9) CenterCell() uint16 {
	return tilemap.PackCell(b.BaseTile+4, b.Pal, false, false, b.Prio)
}

// Draw emits a w x h 9-slice bordered box onto plane at (x, y).
func (b *Box9) Draw(scr *chibiten.Screen, plane chibiten.Plane, x, y, w, h uint8, fillInterior bool) {
	if scr == nil {
		return
	}
	tilemap.DrawBox9(scr, plane, x, y, w, h, b.BaseTile, b.Pal, b.Prio, fillInterior)
}
