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
	"github.com/danicat/chibiten/examples/s32x_showcase/render"
	hw32x "github.com/danicat/chibiten/hw/32x"
	"github.com/danicat/chibiten/s32x"
)

var showcase render.Showcase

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

func main() {
	plan, err := render.ShowcasePlan.Resolve(0)
	if err != nil {
		for {
		}
	}

	mb, err := hw32x.NewSharedMailbox(plan.ExtraMailboxAddr, 64)
	if err != nil {
		for {
		}
	}

	cachedMirror := uint32(0x06000000) | (plan.ExtraMailboxAddr & 0x0003FFFF)
	activeAct := uint16(0xFFFF)
	var surf *s32x.FrameSurface

	var lastJob uint16
	for {
		job, err := hw32x.WaitSlaveJob(lastJob, 0)
		if err != nil {
			continue
		}
		lastJob = job

		// Purge associative cache lines on the cached SDRAM mirror and read
		// Master's published FrameState from the uncached 0x26xxxxxx mailbox.
		hw32x.InvalidateCache(cachedMirror, 64)
		frame := render.FrameState{
			Act:     mb.Read16(2),
			LocalT:  mb.Read16(4),
			DREQSum: mb.Read16(6),
			DREQOK:  mb.Read16(8),
		}
		for i := 0; i < 4; i++ {
			frame.DREQWord[i] = mb.Read16(uint32(16 + i*2))
		}

		if surf == nil || frame.Act != activeAct {
			if s, err := s32x.AttachSlaveSurface(surfaceCfgForAct(frame.Act)); err == nil {
				surf = s
				activeAct = frame.Act
			}
		}

		if surf != nil {
			showcase.RenderSlave(surf, &frame)
		}

		hw32x.AckSlaveToMaster(job)
	}
}
