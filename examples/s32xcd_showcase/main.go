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

//go:build !chibiten_console

// Command s32xcd_showcase runs the playable Starbreaker 32X CD demonstration
// on Desktop via s32x.HeadlessRunner composited with Ebitengine's SuperVDP.
// To build the matching 4-CPU (+Z80) bare-metal .iso/.cue:
//
//	chibiten build -target 32xcd -o build/s32xcd_showcase.iso ./examples/s32xcd_showcase
package main

import (
	_ "embed"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio/pwm"
	"github.com/danicat/chibiten/examples/s32xcd_showcase/game"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/s32x"
)

//go:embed discdata/STAGE1.BIN
var embeddedStage1 []byte

type desktopMainApp struct {
	sim game.Sim
	seq game.FMPSGSequencer
}

func (a *desktopMainApp) Init(ctx *s32x.MainContext) error {
	_ = ctx
	a.sim.Init(game.ParseStageSector(embeddedStage1))
	return nil
}

func (a *desktopMainApp) Update(ctx *s32x.MainContext, in s32x.InputSnapshot, out *game.FrameState) error {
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

func (a *desktopMainApp) Draw(ctx *s32x.MainContext, frame *game.FrameState) {
	_, _ = ctx, frame
}

type desktopMasterApp struct {
	renderer game.Renderer
}

func (a *desktopMasterApp) Init(ctx *s32x.MasterContext) error { return nil }

func (a *desktopMasterApp) Render(ctx *s32x.MasterContext, frame *game.FrameState) error {
	surf := ctx.Surface()
	if surf == nil {
		return nil
	}
	_, sum := game.UnpackDREQPacket(ctx.DREQData())
	frame.DREQSum = sum
	if sum == ctx.ReadPayload(2) && sum == ctx.DREQChecksum() {
		frame.DREQOK = 1
	} else {
		frame.DREQOK = 0
	}
	if err := a.renderer.PrepareMasterFrame(surf, frame); err != nil {
		return err
	}
	ctx.DispatchSlave()
	a.renderer.RenderMaster(surf, frame)
	return nil
}

type desktopSlaveApp struct {
	renderer game.Renderer
	pwmSynth game.PWMSynthState
	pwmBuf   [game.PWMFrameSamples]int16
}

func (a *desktopSlaveApp) Init(ctx *s32x.SlaveContext) error {
	_ = ctx
	if err := pwm.Init(game.PWMSampleRateHz); err != nil {
		return err
	}
	pwm.Volume(220)
	return nil
}

func (a *desktopSlaveApp) Render(ctx *s32x.SlaveContext, frame *game.FrameState) error {
	surf := ctx.Surface()
	if surf != nil {
		a.renderer.RenderSlave(surf, frame)
	}
	a.pwmSynth.SynthesizePWMFrame(frame.Tick, frame.Wave, frame.FireFlash, &a.pwmBuf)
	pwm.Submit(a.pwmBuf[:])
	return nil
}

type showcaseApp struct {
	inited  bool
	scrollB int16
	runner  *s32x.HeadlessRunner[game.FrameState]
}

func (a *showcaseApp) Layout(outsideW, outsideH int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (a *showcaseApp) initGenesis(scr *chibiten.Screen) {
	scr.BeginBulkLoad()
	scr.ConfigureMode(chibiten.Mode320x224, chibiten.PlaneSize64x32)
	scr.SetPaletteEntry(0, 0, chibiten.RGB(0, 0, 68))
	scr.SetPaletteEntry(0, 1, chibiten.RGB(34, 34, 136))
	scr.SetPaletteEntry(0, 2, chibiten.RGB(34, 238, 238))
	scr.SetPaletteEntry(0, 3, chibiten.RGB(238, 238, 34))
	scr.SetPaletteEntry(0, 4, chibiten.RGB(0, 34, 102))

	var tileStar, tileHUD [32]byte
	for row := 0; row < 8; row++ {
		off := row * 4
		if row == 0 {
			tileStar[off+0] = 0x10
		}
		if row == 0 || row == 7 {
			tileHUD[off+0], tileHUD[off+1], tileHUD[off+2], tileHUD[off+3] = 0x22, 0x22, 0x22, 0x22
		} else {
			tileHUD[off+0], tileHUD[off+1], tileHUD[off+2], tileHUD[off+3] = 0x24, 0x44, 0x44, 0x42
		}
	}
	tileStar[2*4+1] = 0x03
	tileStar[6*4+3] = 0x02

	scr.LoadTile(1, tileStar)
	scr.LoadTile(2, tileHUD)
	scr.ClearPlane(chibiten.PlaneA)
	scr.ClearPlane(chibiten.PlaneB)

	starCell := scr.PackCell(1, 0, false, false, false)
	hudCell := scr.PackCell(2, 0, false, false, false)
	scr.MapFillRect(chibiten.PlaneB, starCell, 0, 0, 64, 32, 0)
	scr.MapFillRect(chibiten.PlaneA, hudCell, 0, 0, 40, 2, 0)
	scr.MapFillRect(chibiten.PlaneA, hudCell, 0, 26, 40, 2, 0)
	scr.EndBulkLoad()
}

func readPad0() s32x.Button {
	return s32x.Button(input.PadState(0))
}

func (a *showcaseApp) Step(scr *chibiten.Screen) error {
	if !a.inited {
		a.inited = true
		a.initGenesis(scr)
		runner, err := s32x.NewHeadlessRunner[game.FrameState](
			s32x.Config{
				Plan: game.ShowcasePlan,
				Surface: s32x.SurfaceConfig{
					Mode:     s32x.ModePacked8,
					Width:    game.ScreenW,
					Height:   game.ScreenH,
					Priority: true,
				},
			},
			&desktopMainApp{},
			&desktopMasterApp{},
			&desktopSlaveApp{},
		)
		if err != nil {
			return err
		}
		a.runner = runner
	}

	a.scrollB++
	scr.SetScroll(chibiten.PlaneA, 0, 0)
	scr.SetScroll(chibiten.PlaneB, a.scrollB, a.scrollB>>1)
	if err := a.runner.Step(readPad0(), 0); err != nil {
		return err
	}
	if surf := a.runner.Surface(); surf != nil {
		if err := surf.Flip(); err != nil {
			return err
		}
	}
	scr.Commit()
	return nil
}

func (a *showcaseApp) Close() {
	if a.runner != nil {
		a.runner.Close()
	}
}

func main() {
	var app showcaseApp
	defer app.Close()
	if err := chibiten.RunFrame(&app); err != nil {
		panic(err)
	}
}
