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
	hw32x "github.com/danicat/chibiten/hw/32x"
	"github.com/danicat/chibiten/s32x"
)

var showcase render.Showcase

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

	surf, err := s32x.NewFrameSurface(s32x.SurfaceConfig{
		Mode:     s32x.ModePacked8,
		Width:    320,
		Height:   224,
		Priority: true,
	})
	if err != nil {
		for {
		}
	}

	var lastCmd uint16
	for {
		cmd, err := hw32x.WaitMasterCommand(lastCmd, 0)
		if err != nil {
			continue
		}
		lastCmd = cmd

		tick := uint32(hw32x.ReadCOMMSH2(hw32x.COMMPayload0))
		packed := hw32x.ReadCOMMSH2(hw32x.COMMPayload1)
		wantSum := hw32x.ReadCOMMSH2(hw32x.COMMPayload2)

		// Drain the 4-word DREQ FIFO packet into uncached SDRAM (0x26xxxxxx)
		// and verify the 16-bit additive word checksum against COMM6.
		gotSum, dreqErr := hw32x.DREQRecvSH2Words(plan.ExtraMailboxAddr+16, 4, 64)
		if dreqErr == hw32x.ErrDREQTimeout {
			// PicoDrive leaves SH2DREQCtrl bit 14 (EMPTY) set in CPU-write FIFO
			// mode even when the 4-word burst is buffered; drain and verify CRC.
			gotSum, dreqErr = hw32x.DREQDrainSH2Words(plan.ExtraMailboxAddr+16, 4)
		}
		var dreqOK uint16
		if dreqErr == nil && gotSum == wantSum {
			dreqOK = 1
		}

		frame := render.FrameState{
			Tick:    tick,
			Act:     packed >> 8,
			LocalT:  packed & 0xFF,
			DREQSum: gotSum,
			DREQOK:  dreqOK,
		}
		for i := 0; i < 4; i++ {
			frame.DREQWord[i] = mb.Read16(uint32(16 + i*2))
		}

		// Publish frame state to the 16-byte-aligned uncached 0x26xxxxxx mailbox
		// BEFORE ringing INTS so Slave SH-2 sees coherent state with zero cache skew.
		mb.Write16(0, cmd)
		mb.Write16(2, frame.Act)
		mb.Write16(4, frame.LocalT)
		mb.Write16(6, frame.DREQSum)
		mb.Write16(8, frame.DREQOK)

		// Configure VDP mode, palette, and Auto-Fill clear before waking Slave SH-2.
		_ = showcase.PrepareMasterFrame(surf, &frame)

		// Dispatch Slave SH-2 over COMM2 + INTS doorbell to render the lower half in parallel.
		hw32x.DispatchMasterToSlave(cmd)

		// Master SH-2 renders the upper half (y = 0..111).
		showcase.RenderMaster(surf, &frame, plan)

		// Wait for Slave SH-2 completion ack on COMM3 before flipping the framebuffer.
		_ = hw32x.WaitSlaveAck(cmd, 0)
		_ = surf.Flip()

		// Acknowledge Main-68K on COMM1.
		hw32x.AckMasterToMain(cmd)
	}
}
