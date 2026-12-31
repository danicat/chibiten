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
	"unsafe"

	"github.com/danicat/chibiten/internal/hal/m32x"
	"github.com/danicat/chibiten/internal/hal/md"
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
	_ = data
	return 0, ErrNotSupported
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
// polling Mega Drive joypads and coordinating with Master SH-2 over COMM0/COMM1
// and INTM doorbells.
//
// Console builds currently require a zero-sized FrameState (struct{}) and
// DMARingBytes == 0; use COMM4..7 payloads and hw/32x DREQ helpers for explicit
// hardware cross-CPU transfers.
func RunMain[F any](cfg Config, app MainApp[F]) error {
	var frame F
	if unsafe.Sizeof(frame) > 0 || cfg.Plan.FrameStateBytes > 0 || cfg.Plan.DMARingBytes > 0 {
		return ErrNotSupported
	}
	plan, err := cfg.Plan.Resolve(0)
	if err != nil {
		return err
	}
	md.InitPads()
	ctx := MainContext{plan: plan}
	if err := app.Init(&ctx); err != nil {
		return ErrMainInitFailed
	}

	var prevPad0, prevPad1 Button
	for {
		waitVBlankEdge68k()
		ctx.frameSeq++
		p0, _, _ := md.ReadPad(0)
		p1, _, _ := md.ReadPad(1)
		pad0 := Button(p0)
		pad1 := Button(p1)
		in := InputSnapshot{
			Pad0:     pad0,
			Pad1:     pad1,
			PrevPad0: prevPad0,
			PrevPad1: prevPad1,
		}
		prevPad0 = pad0
		prevPad1 = pad1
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
