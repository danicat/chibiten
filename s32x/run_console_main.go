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

//go:build chibiten_console && !chibiten_cpu_sh2

package s32x

import (
	"github.com/danicat/chibiten/internal/hal/m32x"
	"github.com/danicat/chibiten/internal/hal/reg"
)

type mainContextHost struct{}
type masterContextHost struct{}
type slaveContextHost struct{}

func (c *MainContext) platformWritePayload(slot uint8, val uint16) {
	m32x.WriteCOMM68k(m32x.COMMPayload0+m32x.COMMIndex(slot&3), val)
}

func (c *MainContext) platformReadPayload(slot uint8) uint16 {
	return m32x.ReadCOMM68k(m32x.COMMPayload0 + m32x.COMMIndex(slot&3))
}

func (c *MainContext) platformStreamDREQ(data []byte) (uint16, error) {
	return m32x.DREQStream68kBytes(data, 0)
}

func (c *MasterContext) platformReadPayload(slot uint8) uint16 {
	_ = slot
	return 0
}

func (c *MasterContext) platformWritePayload(slot uint8, val uint16) {
	_, _ = slot, val
}

func (c *MasterContext) platformDREQData() []byte   { return nil }
func (c *MasterContext) platformDREQChecksum() uint16 { return 0 }

func (c *SlaveContext) platformReadPayload(slot uint8) uint16 {
	_ = slot
	return 0
}

func waitVBlankEdge68k() {
	const vdpStatusAddr = uint32(0x00C00004)
	for (reg.Read16(vdpStatusAddr) & 0x0008) != 0 {
	}
	for (reg.Read16(vdpStatusAddr) & 0x0008) == 0 {
	}
}

// RunMain executes MainApp[F] on the Sega 32X Main-68K CPU.
// Validates the 256 KB SDRAM MemoryPlan before entering the VBlank frame loop,
// coordinating with Master SH-2 over COMM0/COMM1 and INTM doorbells.
func RunMain[F any](cfg Config, app MainApp[F]) error {
	plan, err := cfg.Plan.Resolve(cfg.Plan.FrameStateBytes)
	if err != nil {
		return err
	}
	ctx := MainContext{plan: plan}
	if err := app.Init(&ctx); err != nil {
		return ErrMainInitFailed
	}

	var prevPad0, prevPad1 Button
	var frame F
	for {
		waitVBlankEdge68k()
		ctx.frameSeq++
		in := InputSnapshot{
			PrevPad0: prevPad0,
			PrevPad1: prevPad1,
		}
		if err := app.Update(&ctx, in, &frame); err != nil {
			return ErrMainUpdateFailed
		}
		token := uint16(ctx.frameSeq)
		if token == 0 {
			token = 1
		}
		m32x.SendMainToMaster(token)
		app.Draw(&ctx, &frame)
		if err := m32x.WaitMainAck(token, 0); err != nil {
			return err
		}
	}
}

// RunMaster is not supported on Main-68K builds.
func RunMaster[F any](cfg Config, app MasterApp[F]) error {
	_, _ = cfg, app
	return ErrNotSupported
}

// RunSlave is not supported on Main-68K builds.
func RunSlave[F any](cfg Config, app SlaveApp[F]) error {
	_, _ = cfg, app
	return ErrNotSupported
}
