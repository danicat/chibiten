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

//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_slave

package main

import (
	"github.com/danicat/chibiten/audio/pwm"
	"github.com/danicat/chibiten/examples/s32x_showcase/render"
	"github.com/danicat/chibiten/s32x"
)

func surfaceCfgForAct(act uint16) s32x.SurfaceConfig {
	switch int(act) {
	case render.ActDirect15:
		return s32x.SurfaceConfig{
			Mode:     s32x.ModeDirect15,
			Width:    320,
			Height:   200,
			Priority: true,
		}
	case render.ActRLE:
		return s32x.SurfaceConfig{
			Mode:     s32x.ModeRLE,
			Width:    320,
			Height:   224,
			Priority: false,
		}
	default:
		return s32x.SurfaceConfig{
			Mode:     s32x.ModePacked8,
			Width:    320,
			Height:   224,
			Priority: true,
		}
	}
}

type slaveSH2App struct {
	showcase  render.Showcase
	pwmSynth  render.PWMSynthState
	pwmBuf    [render.PWMFrameSamples]int16
	activeAct uint16
}

func (a *slaveSH2App) Init(ctx *s32x.SlaveContext) error {
	_ = ctx
	a.activeAct = 0xFFFF
	if err := pwm.Init(render.PWMSampleRateHz); err != nil {
		return err
	}
	pwm.Volume(220)
	return nil
}

func (a *slaveSH2App) Render(ctx *s32x.SlaveContext, frame *render.FrameState) error {
	surf := ctx.Surface()
	if surf == nil || frame.Act != a.activeAct {
		if s, err := s32x.AttachSlaveSurface(surfaceCfgForAct(frame.Act)); err == nil {
			surf = s
			a.activeAct = frame.Act
		}
	}
	if surf != nil {
		a.showcase.RenderSlave(surf, frame)
	}
	// Keep the SH-2 DMAC double-buffered PWM ring fed with 11.025 kHz stereo audio
	// across multi-VBlank procedural rendering frames for zero dropout frames.
	if pwm.Queued() < render.PWMFramePairs*4 {
		a.pwmSynth.SynthesizePWMFrame(frame.Tick, frame.Act, &a.pwmBuf)
		pwm.Submit(a.pwmBuf[:])
		if pwm.Queued() < render.PWMFramePairs*3 {
			a.pwmSynth.SynthesizePWMFrame(frame.Tick, frame.Act, &a.pwmBuf)
			pwm.Submit(a.pwmBuf[:])
		}
	}
	return nil
}

var app slaveSH2App

func main() {
	if err := s32x.RunSlave[render.FrameState](s32x.Config{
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
