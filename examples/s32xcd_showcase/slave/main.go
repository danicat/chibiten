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

//go:build chibiten_console && chibiten_target_32xcd && chibiten_cpu_sh2 && chibiten_cpu_sh2_slave

package main

import (
	"github.com/danicat/chibiten/audio/pwm"
	"github.com/danicat/chibiten/examples/s32xcd_showcase/game"
	"github.com/danicat/chibiten/s32x"
)

type slaveSH2App struct {
	renderer game.Renderer
	pwmSynth game.PWMSynthState
	pwmBuf   [game.PWMFrameSamples]int16
}

func (a *slaveSH2App) Init(ctx *s32x.SlaveContext) error {
	_ = ctx
	if err := pwm.Init(game.PWMSampleRateHz); err != nil {
		return err
	}
	pwm.Volume(220)
	return nil
}

func (a *slaveSH2App) Render(ctx *s32x.SlaveContext, frame *game.FrameState) error {
	surf := ctx.Surface()
	if surf != nil {
		a.renderer.RenderSlave(surf, frame)
	}
	if pwm.Queued() < game.PWMFramePairs*4 {
		a.pwmSynth.SynthesizePWMFrame(frame.Tick, frame.Wave, frame.FireFlash, &a.pwmBuf)
		pwm.Submit(a.pwmBuf[:])
		if pwm.Queued() < game.PWMFramePairs*3 {
			a.pwmSynth.SynthesizePWMFrame(frame.Tick, frame.Wave, frame.FireFlash, &a.pwmBuf)
			pwm.Submit(a.pwmBuf[:])
		}
	}
	return nil
}

var slaveAppVar slaveSH2App

func main() {
	if err := s32x.RunSlave[game.FrameState](s32x.Config{
		Plan: game.ShowcasePlan,
		Surface: s32x.SurfaceConfig{
			Mode:     s32x.ModePacked8,
			Width:    game.ScreenW,
			Height:   game.ScreenH,
			Priority: true,
		},
	}, &slaveAppVar); err != nil {
		for {
		}
	}
}
