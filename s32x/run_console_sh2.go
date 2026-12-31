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
	"github.com/danicat/chibiten/internal/hal/m32x"
	"github.com/danicat/chibiten/internal/hal/reg"
)

type mainContextHost struct{}

type masterContextHost struct {
	cmdToken        uint16
	slaveDispatched bool
	dreqLen         uint32
	dreqChecksum    uint16
}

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

func (c *MasterContext) platformDREQData() []byte {
	if c.host.dreqLen == 0 || c.plan.DMARingAddr == 0 {
		return nil
	}
	return reg.MakeBytes(c.plan.DMARingAddr, c.host.dreqLen)
}

func (c *MasterContext) platformDREQChecksum() uint16 {
	return c.host.dreqChecksum
}

func (c *MasterContext) platformDispatchSlave() {
	if c.host.slaveDispatched || c.host.cmdToken == 0 {
		return
	}
	c.host.slaveDispatched = true
	m32x.DispatchMasterToSlave(c.host.cmdToken)
}

func (c *SlaveContext) platformReadPayload(slot uint8) uint16 {
	return m32x.ReadCOMMSH2(m32x.COMMPayload0 + m32x.COMMIndex(slot&3))
}

func storeMasterStreamWord(plan ResolvedMemoryPlan, idx, frameWords, totalWords uint16, w uint16, dreqSum *uint16) {
	if idx < 2 || idx >= totalWords {
		return
	}
	if idx < 2+frameWords {
		if plan.FrameStateAddr != 0 {
			reg.Write16(plan.FrameStateAddr+(uint32(idx-2)<<1), w)
		}
		return
	}
	if plan.DMARingAddr != 0 {
		reg.Write16(plan.DMARingAddr+(uint32(idx-2-frameWords)<<1), w)
		*dreqSum += w
	}
}

func runMasterHW(
	cfg Config,
	frameSize uint32,
	appPtr *uint8,
	initFn func(*uint8, *MasterContext) error,
	renderFn func(*uint8, *MasterContext, uint32) error,
) error {
	plan, err := cfg.Plan.Resolve(frameSize)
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
	if initFn != nil {
		if err := initFn(appPtr, &ctx); err != nil {
			return ErrMasterInitFailed
		}
	}

	hasStream := frameSize > 0 || plan.DMARingSize > 0
	frameWords := uint16((frameSize + 1) >> 1)

	var lastCmd uint16
	var burst [4]uint16
	for {
		cmd, err := m32x.WaitMasterCommand(lastCmd, 0)
		if err != nil {
			return err
		}
		lastCmd = cmd

		ctx.host.dreqLen = 0
		ctx.host.dreqChecksum = 0
		if hasStream {
			m32x.DREQRecvSH2Burst(&burst, 4, 8)
			dreqLen := uint32(burst[0])
			if dreqLen > plan.DMARingSize {
				dreqLen = plan.DMARingSize
			}
			dreqWords := uint16((dreqLen + 1) >> 1)
			totalWords := uint16(2) + frameWords + dreqWords
			var gotDREQSum uint16
			storeMasterStreamWord(plan, 2, frameWords, totalWords, burst[2], &gotDREQSum)
			storeMasterStreamWord(plan, 3, frameWords, totalWords, burst[3], &gotDREQSum)

			for pos := uint16(4); pos < totalWords; pos += 4 {
				m32x.AckMasterToMain(cmd)
				cmd, err = m32x.WaitMasterCommand(lastCmd, 0)
				if err != nil {
					return err
				}
				lastCmd = cmd
				m32x.DREQRecvSH2Burst(&burst, 4, 8)
				for k := uint16(0); k < 4; k++ {
					storeMasterStreamWord(plan, pos+k, frameWords, totalWords, burst[k], &gotDREQSum)
				}
			}
			ctx.host.dreqLen = dreqLen
			ctx.host.dreqChecksum = gotDREQSum
		}

		ctx.frameSeq++
		ctx.host.cmdToken = cmd
		ctx.host.slaveDispatched = false
		if renderFn != nil {
			if err := renderFn(appPtr, &ctx, plan.FrameStateAddr); err != nil {
				return ErrMasterRenderFailed
			}
		}
		if !ctx.host.slaveDispatched {
			ctx.DispatchSlave()
		}
		if err := m32x.WaitSlaveAck(cmd, 0); err != nil {
			return err
		}
		if surf != nil {
			_ = surf.Flip()
		}
		m32x.AckMasterToMain(cmd)
	}
}

func runSlaveHW(
	cfg Config,
	frameSize uint32,
	appPtr *uint8,
	initFn func(*uint8, *SlaveContext) error,
	renderFn func(*uint8, *SlaveContext, uint32) error,
) error {
	plan, err := cfg.Plan.Resolve(frameSize)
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
	if initFn != nil {
		if err := initFn(appPtr, &ctx); err != nil {
			return ErrSlaveInitFailed
		}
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
		if renderFn != nil {
			if err := renderFn(appPtr, &ctx, plan.FrameStateAddr); err != nil {
				return ErrSlaveRenderFailed
			}
		}
		m32x.AckSlaveToMaster(job)
	}
}

// RunMain is not supported on SH-2 builds.
func RunMain[F any](cfg Config, app MainApp[F]) error {
	_, _ = cfg, app
	return ErrNotSupported
}

// RunMaster executes MasterApp[F] on the Master SH-2 CPU.
// Validates the 256 KB SDRAM MemoryPlan, initializes the optional 32X FrameSurface,
// receives FrameState F and optional DREQ payloads from Main-68K into uncached
// 0x26xxxxxx SDRAM (plan.FrameStateAddr / plan.DMARingAddr), invokes Render
// (allowing explicit ctx.DispatchSlave() after Auto-Fill clear), waits for Slave
// ack on COMM3, flips the framebuffer, and acks Main-68K on COMM1.
// Lowered directly by chibitenc into runMasterHW with exact cross-CPU sizeof(F).
//
//go:noinline
func RunMaster[F any](cfg Config, app MasterApp[F]) error {
	_, _ = cfg, app
	_ = runMasterHW
	panic("s32x.RunMaster must be lowered by chibitenc")
}

// RunSlave executes SlaveApp[F] on the Slave SH-2 CPU.
// Validates the 256 KB SDRAM MemoryPlan, attaches the optional 32X FrameSurface,
// waits for Master SH-2 COMM2 job tokens, renders Slave's pass reading coherent
// FrameState F from uncached 0x26xxxxxx SDRAM (plan.FrameStateAddr), and
// acknowledges completion on COMM3.
// Lowered directly by chibitenc into runSlaveHW with exact cross-CPU sizeof(F).
//
//go:noinline
func RunSlave[F any](cfg Config, app SlaveApp[F]) error {
	_, _ = cfg, app
	_ = runSlaveHW
	panic("s32x.RunSlave must be lowered by chibitenc")
}
