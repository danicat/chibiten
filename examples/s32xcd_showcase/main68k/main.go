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

//go:build chibiten_console && chibiten_target_32xcd && chibiten_cpu_m68k

package main

import (
	"github.com/danicat/chibiten/examples/s32xcd_showcase/game"
	"github.com/danicat/chibiten/hw/mcd"
	"github.com/danicat/chibiten/hw/md"
	"github.com/danicat/chibiten/s32x"
	"github.com/danicat/chibiten/target"
)

var (
	tileStar   [32]byte
	tileHUD    [32]byte
	stageBuf   [2048]byte
	mainAppVar main68kApp
)

type main68kApp struct {
	sim     game.Sim
	seq     game.FMPSGSequencer
	scrollB int16
}

func (a *main68kApp) Init(ctx *s32x.MainContext) error {
	_ = ctx
	// 1. Stream STAGE1.BIN from ISO-9660 via Sub-68K CDC DMA -> Word RAM -> Main-68K.
	var stage game.StageTable
	if target.Is32XCD {
		if info, err := mcd.FindISOFile("STAGE1.BIN"); err == nil && info.Size > 0 {
			if err := mcd.ReadCDSector(mcd.CDSectorRequest{
				LBA:      info.LBA,
				Count:    1,
				DestAddr: 0,
			}, stageBuf[:]); err == nil {
				stage = game.ParseStageSector(stageBuf[:])
			}
		}
		// 2. Launch compiled SUB.BIN on Sub-68K PRG-RAM (1M/1M Word RAM mode).
		_, _ = mcd.SendIPCCommand(mcd.IPCCommand{Cmd: 0x0004, Args: [7]uint16{1}})
	}
	a.sim.Init(stage)

	// 3. Configure Mega Drive VDP (Plane B scrolling starfield + Plane A HUD frame).
	_ = md.ReadVDPStatus()
	md.VDPRegWrite(0, 0x04)
	md.VDPRegWrite(1, 0x14) // Display OFF during VRAM load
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

	md.SetCRAMColor(0, 0, 0x0400) // deep space navy
	md.SetCRAMColor(0, 1, 0x0822) // subtle grid blue
	md.SetCRAMColor(0, 2, 0x0EE2) // bright cyan HUD trim
	md.SetCRAMColor(0, 3, 0x02EE) // warm gold star
	md.SetCRAMColor(0, 4, 0x0620) // dark HUD fill

	for row := 0; row < 8; row++ {
		off := row * 4
		if row == 0 {
			tileStar[off+0] = 0x10
		}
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
	tileStar[2*4+1] = 0x03 // gold star
	tileStar[6*4+3] = 0x02 // cyan star

	md.UploadTile(1, &tileStar)
	md.UploadTile(2, &tileHUD)

	for y := uint8(0); y < 32; y++ {
		for x := uint8(0); x < 64; x++ {
			md.SetPlaneCell(0xE000, x, y, 1)
		}
	}
	for x := uint8(0); x < 40; x++ {
		md.SetPlaneCell(0xC000, x, 0, 2)
		md.SetPlaneCell(0xC000, x, 1, 2)
		md.SetPlaneCell(0xC000, x, 26, 2)
		md.SetPlaneCell(0xC000, x, 27, 2)
	}

	md.VDPRegWrite(1, 0x54) // Display ON
	return nil
}

func (a *main68kApp) Update(ctx *s32x.MainContext, in s32x.InputSnapshot, out *game.FrameState) error {
	a.sim.Step(in, out)
	raw := game.PackDREQPacket(out)
	sum, err := ctx.StreamDREQ(raw[:])
	if err != nil {
		return err
	}
	out.DREQSum = sum
	ctx.WritePayload(0, uint16(out.Tick))
	ctx.WritePayload(1, out.Wave)
	ctx.WritePayload(2, sum)
	a.seq.Step(out.Tick, out.Wave)
	return nil
}

func (a *main68kApp) Draw(ctx *s32x.MainContext, frame *game.FrameState) {
	_, _ = ctx, frame
	a.scrollB++
	md.SetHScrollFull(0, a.scrollB)
}

func main() {
	if err := s32x.RunMain[game.FrameState](s32x.Config{
		Plan: game.ShowcasePlan,
		Surface: s32x.SurfaceConfig{
			Mode:     s32x.ModePacked8,
			Width:    game.ScreenW,
			Height:   game.ScreenH,
			Priority: true,
		},
	}, &mainAppVar); err != nil {
		for {
		}
	}
}
