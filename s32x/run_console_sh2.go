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

//go:build chibiten_console && chibiten_cpu_sh2

package s32x

import (
	"unsafe"

	"github.com/danicat/chibiten/internal/hal/m32x"
)

type mainContextHost struct{}
type masterContextHost struct{}
type slaveContextHost struct{}

func (c *MainContext) platformWritePayload(slot uint8, val uint16) { _, _ = slot, val }
func (c *MainContext) platformReadPayload(slot uint8) uint16        { _ = slot; return 0 }
func (c *MainContext) platformStreamDREQ(data []byte) (uint16, error) {
	_ = data
	return 0, ErrNotSupported
}

func (c *MasterContext) platformReadPayload(slot uint8) uint16 {
	return m32x.ReadCOMMSH2(m32x.COMMPayload0 + m32x.COMMIndex(slot&3))
}

func (c *MasterContext) platformWritePayload(slot uint8, val uint16) {
	m32x.WriteCOMMSH2(m32x.COMMPayload0+m32x.COMMIndex(slot&3), val)
}

func (c *MasterContext) platformDREQData() []byte     { return nil }
func (c *MasterContext) platformDREQChecksum() uint16 { return 0 }

func (c *SlaveContext) platformReadPayload(slot uint8) uint16 {
	return m32x.ReadCOMMSH2(m32x.COMMPayload0 + m32x.COMMIndex(slot&3))
}

// RunMain is not supported on SH-2 builds.
func RunMain[F any](cfg Config, app MainApp[F]) error {
	_, _ = cfg, app
	return ErrNotSupported
}

// RunMaster executes MasterApp[F] on the Master SH-2 CPU.
// Validates the 256 KB SDRAM MemoryPlan, initializes the optional 32X FrameSurface,
// waits for Main-68K COMM0 frame triggers, dispatches Slave SH-2 via COMM2+INTS,
// renders Master's pass, waits for Slave ack on COMM3, and acks Main-68K on COMM1.
//
// Console builds currently require a zero-sized FrameState (struct{}) and
// DMARingBytes == 0; use COMM4..7 payloads, uncached 0x26xxxxxx mailboxes, and
// hw/32x DREQ helpers for explicit hardware cross-CPU transfers.
func RunMaster[F any](cfg Config, app MasterApp[F]) error {
	var frame F
	if unsafe.Sizeof(frame) > 0 || cfg.Plan.FrameStateBytes > 0 || cfg.Plan.DMARingBytes > 0 {
		return ErrNotSupported
	}
	plan, err := cfg.Plan.Resolve(0)
	if err != nil {
		return err
	}
	var surf *FrameSurface
	if cfg.Surface.Mode != ModeBlank {
		s, err := NewFrameSurface(cfg.Surface)
		if err != nil {
			return err
		}
		surf = s
	}
	ctx := MasterContext{plan: plan, surf: surf}
	if err := app.Init(&ctx); err != nil {
		return ErrMasterInitFailed
	}

	var lastCmd uint16
	for {
		cmd, err := m32x.WaitMasterCommand(lastCmd, 0)
		if err != nil {
			return err
		}
		lastCmd = cmd
		ctx.frameSeq++
		m32x.DispatchMasterToSlave(cmd)
		if err := app.Render(&ctx, &frame); err != nil {
			return ErrMasterRenderFailed
		}
		if err := m32x.WaitSlaveAck(cmd, 0); err != nil {
			return err
		}
		if surf != nil {
			surf.FlushPalette()
			_ = surf.Flip()
		}
		m32x.AckMasterToMain(cmd)
	}
}

// RunSlave executes SlaveApp[F] on the Slave SH-2 CPU.
// Validates the 256 KB SDRAM MemoryPlan, attaches the optional 32X FrameSurface,
// waits for Master SH-2 COMM2 job tokens, renders Slave's pass, and acknowledges
// completion on COMM3.
func RunSlave[F any](cfg Config, app SlaveApp[F]) error {
	var frame F
	if unsafe.Sizeof(frame) > 0 || cfg.Plan.FrameStateBytes > 0 || cfg.Plan.DMARingBytes > 0 {
		return ErrNotSupported
	}
	plan, err := cfg.Plan.Resolve(0)
	if err != nil {
		return err
	}
	var surf *FrameSurface
	if cfg.Surface.Mode != ModeBlank {
		s, err := attachSlaveFrameSurface(cfg.Surface)
		if err != nil {
			return err
		}
		surf = s
	}
	ctx := SlaveContext{plan: plan, surf: surf}
	if err := app.Init(&ctx); err != nil {
		return ErrSlaveInitFailed
	}

	var lastJob uint16
	for {
		job, err := m32x.WaitSlaveJob(lastJob, 0)
		if err != nil {
			return err
		}
		lastJob = job
		ctx.frameSeq++
		ctx.jobToken = job
		if err := app.Render(&ctx, &frame); err != nil {
			return ErrSlaveRenderFailed
		}
		m32x.AckSlaveToMaster(job)
	}
}
