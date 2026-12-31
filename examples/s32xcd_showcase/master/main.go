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

//go:build chibiten_console && chibiten_target_32xcd && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

import (
	"github.com/danicat/chibiten/examples/s32xcd_showcase/game"
	"github.com/danicat/chibiten/s32x"
)

type masterSH2App struct {
	renderer game.Renderer
}

func (a *masterSH2App) Init(ctx *s32x.MasterContext) error {
	_ = ctx
	return nil
}

func (a *masterSH2App) Render(ctx *s32x.MasterContext, frame *game.FrameState) error {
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
	// Dispatch Slave SH-2 for parallel lower-band rendering and stereo PWM audio.
	ctx.DispatchSlave()
	a.renderer.RenderMaster(surf, frame)
	return nil
}

var masterAppVar masterSH2App

func main() {
	if err := s32x.RunMaster[game.FrameState](s32x.Config{
		Plan: game.ShowcasePlan,
		Surface: s32x.SurfaceConfig{
			Mode:     s32x.ModePacked8,
			Width:    game.ScreenW,
			Height:   game.ScreenH,
			Priority: true,
		},
	}, &masterAppVar); err != nil {
		for {
		}
	}
}
