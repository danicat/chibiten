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

//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_m68k

package main

import (
	"github.com/danicat/chibiten/examples/s32x_showcase/render"
	"github.com/danicat/chibiten/hw/md"
	"github.com/danicat/chibiten/s32x"
)

var (
	tileStar [32]byte
	tileHUD  [32]byte
	tileGrid [32]byte
)

type main68kApp struct {
	tick    uint32
	scrollB int16
	seq     render.FMPSGSequencer
}

func (a *main68kApp) Init(ctx *s32x.MainContext) error {
	_ = ctx
	_ = md.ReadVDPStatus()
	md.VDPRegWrite(0, 0x04)
	md.VDPRegWrite(1, 0x14) // Display OFF during initial VRAM load
	md.VDPRegWrite(2, 0x30) // Plane A = 0xC000
	md.VDPRegWrite(3, 0x34) // Window  = 0xD000
	md.VDPRegWrite(4, 0x07) // Plane B = 0xE000
	md.VDPRegWrite(5, 0x78) // SAT     = 0xF000
	md.VDPRegWrite(7, 0x00) // Backdrop = pal 0 idx 0
	md.VDPRegWrite(11, 0x00)
	md.VDPRegWrite(12, 0x81) // H40 (320px)
	md.VDPRegWrite(13, 0x3F) // HScroll = 0xFC00
	md.VDPRegWrite(15, 0x02) // Auto-inc = 2
	md.VDPRegWrite(16, 0x01) // 64x32 cells
	md.VDPRegWrite(17, 0x00)
	md.VDPRegWrite(18, 0x00)

	// Genesis BGR333 palette 0:
	//   0: deep midnight blue backdrop
	//   1: slate blue grid line
	//   2: bright cyan HUD trim
	//   3: warm gold star / emblem
	//   4: dark teal HUD bar fill
	md.SetCRAMColor(0, 0, 0x0400) // dark blue backdrop
	md.SetCRAMColor(0, 1, 0x0A42) // slate blue grid
	md.SetCRAMColor(0, 2, 0x0EE2) // bright cyan
	md.SetCRAMColor(0, 3, 0x02EE) // warm gold
	md.SetCRAMColor(0, 4, 0x0640) // dark teal

	// Tile 1: subtle scrolling starfield + grid cell for Plane B.
	for row := 0; row < 8; row++ {
		off := row * 4
		if row == 0 {
			tileStar[off+0] = 0x11
			tileStar[off+1] = 0x11
			tileStar[off+2] = 0x11
			tileStar[off+3] = 0x11
		} else {
			tileStar[off+0] = 0x10
			tileStar[off+1] = 0x00
			tileStar[off+2] = 0x00
			tileStar[off+3] = 0x00
		}
	}
	tileStar[3*4+2] = 0x03 // gold star dot

	// Tile 2: crisp cyan/teal HUD frame block for Plane A top & bottom bars.
	for row := 0; row < 8; row++ {
		off := row * 4
		if row == 0 || row == 7 {
			tileHUD[off+0] = 0x22
			tileHUD[off+1] = 0x22
			tileHUD[off+2] = 0x22
			tileHUD[off+3] = 0x22
		} else {
			tileHUD[off+0] = 0x24
			tileHUD[off+1] = 0x44
			tileHUD[off+2] = 0x44
			tileHUD[off+3] = 0x42
		}
	}

	// Tile 3: vertical side pillar pattern for Plane A to show PRI=0 vs PRI=1 compositing.
	for row := 0; row < 8; row++ {
		off := row * 4
		if (row & 1) == 0 {
			tileGrid[off+0] = 0x23
			tileGrid[off+1] = 0x44
			tileGrid[off+2] = 0x44
			tileGrid[off+3] = 0x32
		} else {
			tileGrid[off+0] = 0x42
			tileGrid[off+1] = 0x34
			tileGrid[off+2] = 0x43
			tileGrid[off+3] = 0x24
		}
	}

	md.UploadTile(1, &tileStar)
	md.UploadTile(2, &tileHUD)
	md.UploadTile(3, &tileGrid)

	// Plane B (0xE000): full-screen scrolling starfield grid.
	for y := uint8(0); y < 32; y++ {
		for x := uint8(0); x < 64; x++ {
			md.SetPlaneCell(0xE000, x, y, 1)
		}
	}

	// Plane A (0xC000): top & bottom HUD bars (rows 0..1 and 26..27) plus side pillars
	// (columns 2..3 and 36..37) so SuperVDP PRI/Through compositing is immediately visible.
	for x := uint8(0); x < 40; x++ {
		md.SetPlaneCell(0xC000, x, 0, 2)
		md.SetPlaneCell(0xC000, x, 1, 2)
		md.SetPlaneCell(0xC000, x, 26, 2)
		md.SetPlaneCell(0xC000, x, 27, 2)
	}
	for y := uint8(2); y < 26; y++ {
		md.SetPlaneCell(0xC000, 2, y, 3)
		md.SetPlaneCell(0xC000, 3, y, 3)
		md.SetPlaneCell(0xC000, 36, y, 3)
		md.SetPlaneCell(0xC000, 37, y, 3)
	}

	// Enable Genesis display (H40, VInt masked).
	md.VDPRegWrite(1, 0x54)
	return nil
}

func (a *main68kApp) Update(ctx *s32x.MainContext, in s32x.InputSnapshot, out *render.FrameState) error {
	_ = in
	act, localT := render.ActForTick(a.tick)
	words := render.MakeDREQWords(a.tick)
	raw := render.PackDREQBytes(words)
	sum, err := ctx.StreamDREQ(raw[:])
	if err != nil {
		return err
	}
	ctx.WritePayload(0, uint16(a.tick))
	ctx.WritePayload(1, uint16((act<<8)|(localT&0xFF)))
	ctx.WritePayload(2, sum)

	*out = render.FrameState{
		Tick:     a.tick,
		Act:      uint16(act),
		LocalT:   uint16(localT),
		DREQWord: words,
		DREQSum:  sum,
		DREQOK:   1,
	}
	a.seq.Step(a.tick, uint16(act))
	a.tick++
	return nil
}

func (a *main68kApp) Draw(ctx *s32x.MainContext, frame *render.FrameState) {
	_, _ = ctx, frame
	// Drive Genesis Plane B parallax while Master & Slave SH-2 render in parallel.
	a.scrollB++
	md.SetHScrollFull(0, a.scrollB)
}

var app main68kApp

func main() {
	if err := s32x.RunMain[render.FrameState](s32x.Config{
		Plan: render.ShowcasePlan,
	}, &app); err != nil {
		for {
		}
	}
}
