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

package view

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/examples/aethervanguard/shared"
	"github.com/danicat/chibiten/segacd"
)

func (v *View) applyPlaneRows(scr *chibiten.Screen, frame *shared.FramePacket) (uint8, bool) {
	n := frame.PlaneRowCount
	if n > shared.MaxPlaneRowCmds {
		n = shared.MaxPlaneRowCmds
	}
	ops := uint8(0)
	earthCovered := false
	for i := uint8(0); i < n; i++ {
		cmd := &frame.PlaneRows[i]
		if cmd.Count == 0 || cmd.Count > 64 || cmd.Row >= 32 {
			continue
		}
		plane := chibiten.PlaneA
		if cmd.Plane == shared.PlaneIDPlaneB {
			plane = chibiten.PlaneB
			if v.earthBound && cmd.Count == 64 && cmd.Row >= v.earthRow && cmd.Row <= v.earthRow+7 {
				v.earthBound = false
				earthCovered = true
			}
		}
		scr.MapHLine(plane, cmd.Cells[:cmd.Count], uint16(cmd.Col), uint16(cmd.Row), uint16(cmd.Count))
		ops++
	}
	return ops, earthCovered
}

// stepEarthASIC DMAs the 64x64 Sub-68K ASIC Planet Earth image from 2M Word RAM into VRAM 1456
// (2,048 B = 1 VBlank, 0 spills!) and binds the 8x8 column-major tile window onto Plane B.
func (v *View) stepEarthASIC(ctx *segacd.MainContext, scr *chibiten.Screen, frame *shared.FramePacket, mapOps uint8, earthCovered bool) bool {
	if !frame.EarthActive || earthCovered {
		v.earthBound = false
		return false
	}

	eCol := frame.EarthCol
	if eCol == 0 || eCol > 56 {
		eCol = shared.EarthVPCol
	}
	eRow := frame.EarthRow
	if eRow < 2 || eRow > 20 {
		eRow = shared.EarthVPRow
	}

	busy := false
	if frame.EarthFrameRev != v.prevEarthRev {
		if img := ctx.ASICImage(); len(img) >= 64*32 {
			scr.QueueTileDMA32(shared.TileASICBase, img, 0, 64)
			v.prevEarthRev = frame.EarthFrameRev
			busy = true
		}
	}

	if v.prevEarthRev != 0 && (!v.earthBound || v.earthCol != eCol || v.earthRow != eRow) && mapOps <= 8 {
		v.earthCol = eCol
		v.earthRow = eRow
		// Column-major ASIC tiles 1456..1519 bound onto Plane B via 8 MapHLine ops (pal 0, low prio).
		for row := uint16(0); row < 8; row++ {
			for col := uint16(0); col < 8; col++ {
				v.rowBuf[col] = shared.TileASICBase + col*8 + row
			}
			scr.MapHLine(chibiten.PlaneB, v.rowBuf[0:8], uint16(eCol), uint16(eRow)+row, 8)
		}
		v.earthBound = true
		busy = true
	}
	return busy
}

func (v *View) stepBlackHolePlane(scr *chibiten.Screen, frame *shared.FramePacket) {
	if frame.BHDrawRev == v.prevBHDrawRev {
		return
	}
	v.prevBHDrawRev = frame.BHDrawRev
	base := shared.TileBHBase + uint16(frame.BHAnimFrame&3)*64
	for r := uint16(0); r < 8; r++ {
		rowStart := base + r*8
		for c := uint16(0); c < 8; c++ {
			v.rowBuf[c] = rowStart + c
		}
		scr.MapHLine(chibiten.PlaneB, v.rowBuf[0:8], 26, 9+r, 8)
	}
}

func (v *View) applyParallax(scr *chibiten.Screen, frame *shared.FramePacket) {
	scr.SetDualScroll(frame.PlaneAX, frame.PlaneAY, 0, frame.PlaneBY)
	n := frame.ParallaxCount
	if n == 0 {
		return
	}
	if n > shared.MaxParallaxBands {
		n = shared.MaxParallaxBands
	}
	b := &v.bands
	b.Reset()
	for i := uint8(0); i < n; i++ {
		p := &frame.Parallax[i]
		b.Add(p.StartRow, p.EndRow, p.Scroll)
	}
	scr.ApplyParallaxBands(chibiten.PlaneB, b)
}
