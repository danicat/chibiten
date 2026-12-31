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

//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

import (
	"github.com/danicat/chibiten/examples/s32x_showcase/render"
	"github.com/danicat/chibiten/s32x"
)

type masterSH2App struct {
	showcase render.Showcase
}

func (a *masterSH2App) Init(ctx *s32x.MasterContext) error {
	_ = ctx
	return nil
}

func (a *masterSH2App) Render(ctx *s32x.MasterContext, frame *render.FrameState) error {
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
	// Wake Slave SH-2 after VDP mode/palette/Auto-Fill setup for parallel split-band rendering.
	ctx.DispatchSlave()
	a.showcase.RenderMaster(surf, frame, ctx.Plan())
	return nil
}

var app masterSH2App

func main() {
	if err := s32x.RunMaster[render.FrameState](s32x.Config{
		Plan: render.ShowcasePlan,
		Surface: s32x.SurfaceConfig{
			Mode:     s32x.ModePacked8,
			Width:    320,
			Height:   224,
			Priority: true,
		},
	}, &app); err != nil {
		for {
		}
	}
}
