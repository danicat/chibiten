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

// Command s32x_showcase runs the 4-act Sega 32X dual-SH-2 showcase on Desktop
// via s32x.HeadlessRunner (deterministic lockstep MainApp/MasterApp/SlaveApp
// with 256 KB SDRAM MemoryPlan validation and DREQ streaming) composited with
// Ebitengine's SuperVDP. To build and run the matching .32x ROM:
//
//	chibiten build -target 32x -32x-mode=multi-cpu \
//	  -32x-main ./examples/s32x_showcase/main68k \
//	  -32x-master ./examples/s32x_showcase/master \
//	  -32x-slave ./examples/s32x_showcase/slave \
//	  -o build/s32x_showcase.32x
package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio/pwm"
	"github.com/danicat/chibiten/examples/s32x_showcase/render"
	"github.com/danicat/chibiten/s32x"
)

type desktopMainApp struct {
	tick uint32
	seq  render.FMPSGSequencer
}

func (a *desktopMainApp) Init(ctx *s32x.MainContext) error { return nil }

func (a *desktopMainApp) Update(ctx *s32x.MainContext, in s32x.InputSnapshot, out *render.FrameState) error {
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

func (a *desktopMainApp) Draw(ctx *s32x.MainContext, frame *render.FrameState) {
	_, _ = ctx, frame
}

type desktopMasterApp struct {
	showcase render.Showcase
}

func (a *desktopMasterApp) Init(ctx *s32x.MasterContext) error { return nil }

func (a *desktopMasterApp) Render(ctx *s32x.MasterContext, frame *render.FrameState) error {
	surf := ctx.Surface()
	if surf == nil {
		return nil
	}
	words, sum := render.UnpackDREQBytes(ctx.DREQData())
	frame.DREQWord = words
	frame.DREQSum = sum
	if sum == ctx.ReadPayload(2) && sum == ctx.DREQChecksum() {
		frame.DREQOK = 1
	} else {
		frame.DREQOK = 0
	}
	if err := a.showcase.PrepareMasterFrame(surf, frame); err != nil {
		return err
	}
	ctx.DispatchSlave()
	a.showcase.RenderMaster(surf, frame, ctx.Plan())
	return nil
}

type desktopSlaveApp struct {
	showcase render.Showcase
	pwmSynth render.PWMSynthState
	pwmBuf   [render.PWMFrameSamples]int16
}

func (a *desktopSlaveApp) Init(ctx *s32x.SlaveContext) error {
	_ = ctx
	if err := pwm.Init(render.PWMSampleRateHz); err != nil {
		return err
	}
	pwm.Volume(220)
	return nil
}

func (a *desktopSlaveApp) Render(ctx *s32x.SlaveContext, frame *render.FrameState) error {
	surf := ctx.Surface()
	if surf == nil {
		return nil
	}
	a.showcase.RenderSlave(surf, frame)
	a.pwmSynth.SynthesizePWMFrame(frame.Tick, frame.Act, &a.pwmBuf)
	pwm.Submit(a.pwmBuf[:])
	return nil
}

type showcaseApp struct {
	inited  bool
	tick    uint32
	scrollB int16
	runner  *s32x.HeadlessRunner[render.FrameState]
}

func (a *showcaseApp) Layout(outsideW, outsideH int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (a *showcaseApp) initGenesis(scr *chibiten.Screen) {
	scr.BeginBulkLoad()
	scr.ConfigureMode(chibiten.Mode320x224, chibiten.PlaneSize64x32)
	// Match main68k/main.go BGR333 palette 0 entries.
	scr.SetPaletteEntry(0, 0, chibiten.RGB(0, 0, 68))
	scr.SetPaletteEntry(0, 1, chibiten.RGB(34, 68, 170))
	scr.SetPaletteEntry(0, 2, chibiten.RGB(34, 238, 238))
	scr.SetPaletteEntry(0, 3, chibiten.RGB(238, 238, 34))
	scr.SetPaletteEntry(0, 4, chibiten.RGB(0, 68, 102))

	var tileStar, tileHUD, tileGrid [32]byte
	for row := 0; row < 8; row++ {
		off := row * 4
		if row == 0 {
			tileStar[off+0], tileStar[off+1], tileStar[off+2], tileStar[off+3] = 0x11, 0x11, 0x11, 0x11
		} else {
			tileStar[off+0] = 0x10
		}
		if row == 0 || row == 7 {
			tileHUD[off+0], tileHUD[off+1], tileHUD[off+2], tileHUD[off+3] = 0x22, 0x22, 0x22, 0x22
		} else {
			tileHUD[off+0], tileHUD[off+1], tileHUD[off+2], tileHUD[off+3] = 0x24, 0x44, 0x44, 0x42
		}
		if (row & 1) == 0 {
			tileGrid[off+0], tileGrid[off+1], tileGrid[off+2], tileGrid[off+3] = 0x23, 0x44, 0x44, 0x32
		} else {
			tileGrid[off+0], tileGrid[off+1], tileGrid[off+2], tileGrid[off+3] = 0x42, 0x34, 0x43, 0x24
		}
	}
	tileStar[3*4+2] = 0x03

	scr.LoadTile(1, tileStar)
	scr.LoadTile(2, tileHUD)
	scr.LoadTile(3, tileGrid)

	scr.ClearPlane(chibiten.PlaneA)
	scr.ClearPlane(chibiten.PlaneB)

	starCell := scr.PackCell(1, 0, false, false, false)
	hudCell := scr.PackCell(2, 0, false, false, false)
	pillarCell := scr.PackCell(3, 0, false, false, false)

	scr.MapFillRect(chibiten.PlaneB, starCell, 0, 0, 64, 32, 0)
	scr.MapFillRect(chibiten.PlaneA, hudCell, 0, 0, 40, 2, 0)
	scr.MapFillRect(chibiten.PlaneA, hudCell, 0, 26, 40, 2, 0)
	scr.MapFillRect(chibiten.PlaneA, pillarCell, 2, 2, 2, 24, 0)
	scr.MapFillRect(chibiten.PlaneA, pillarCell, 36, 2, 2, 24, 0)
	scr.EndBulkLoad()
}

func (a *showcaseApp) Step(scr *chibiten.Screen) error {
	if !a.inited {
		a.inited = true
		a.initGenesis(scr)
		runner, err := s32x.NewHeadlessRunner[render.FrameState](
			s32x.Config{
				Plan: render.ShowcasePlan,
				Surface: s32x.SurfaceConfig{
					Mode:     s32x.ModePacked8,
					Width:    320,
					Height:   224,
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
	scr.SetScroll(chibiten.PlaneB, a.scrollB, 0)
	if err := a.runner.Step(0, 0); err != nil {
		return err
	}
	if surf := a.runner.Surface(); surf != nil {
		if err := surf.Flip(); err != nil {
			return err
		}
	}
	a.tick++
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
