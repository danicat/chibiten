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
	"github.com/danicat/chibiten/internal/engine"
	"github.com/danicat/chibiten/internal/hal/m32x"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
)

const (
	mainFrameBufCap = 1024
	mainDREQBufCap  = 2048
)

var (
	mainFrameBuf [mainFrameBufCap]byte
	mainDREQBuf  [mainDREQBufCap]byte
)

type mainContextHost struct {
	dreqLen      uint32
	dreqChecksum uint16
}
type masterContextHost struct{}
type slaveContextHost struct{}

func (c *MainContext) platformWritePayload(slot uint8, val uint16) {
	m32x.WriteCOMM68k(m32x.COMMPayload0+m32x.COMMIndex(slot&3), val)
}

func (c *MainContext) platformReadPayload(slot uint8) uint16 {
	return m32x.ReadCOMM68k(m32x.COMMPayload0 + m32x.COMMIndex(slot&3))
}

func (c *MainContext) platformStreamDREQ(data []byte) (uint16, error) {
	if len(data) > mainDREQBufCap {
		return 0, ErrDREQStreamOverflow
	}
	var sum uint16
	for i := 0; i < len(data); i++ {
		mainDREQBuf[i] = data[i]
	}
	for i := 0; i < len(data); i += 2 {
		hi := uint16(data[i]) << 8
		var lo uint16
		if i+1 < len(data) {
			lo = uint16(data[i+1])
		}
		sum += hi | lo
	}
	c.host.dreqLen = uint32(len(data))
	c.host.dreqChecksum = sum
	return sum, nil
}

func (c *MasterContext) platformReadPayload(slot uint8) uint16 {
	_ = slot
	return 0
}

func (c *MasterContext) platformWritePayload(slot uint8, val uint16) {
	_, _ = slot, val
}

func (c *MasterContext) platformDREQData() []byte     { return nil }
func (c *MasterContext) platformDREQChecksum() uint16 { return 0 }
func (c *MasterContext) platformDispatchSlave()       {}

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

func readMainStreamWord(idx, frameWords, totalWords uint16, dreqLen uint32, dreqChecksum uint16, frameSize uint32) uint16 {
	if idx == 0 {
		return uint16(dreqLen)
	}
	if idx == 1 {
		return dreqChecksum
	}
	if idx < 2+frameWords {
		off := uint32(idx-2) << 1
		hi := uint16(0)
		lo := uint16(0)
		if off < frameSize {
			hi = uint16(mainFrameBuf[off]) << 8
		}
		if off+1 < frameSize {
			lo = uint16(mainFrameBuf[off+1])
		}
		return hi | lo
	}
	if idx < totalWords {
		off := uint32(idx-2-frameWords) << 1
		hi := uint16(0)
		lo := uint16(0)
		if off < dreqLen {
			hi = uint16(mainDREQBuf[off]) << 8
		}
		if off+1 < dreqLen {
			lo = uint16(mainDREQBuf[off+1])
		}
		return hi | lo
	}
	return 0
}

func runMainHW(
	cfg Config,
	frameSize uint32,
	appPtr *uint8,
	initFn func(*uint8, *MainContext) error,
	updateFn func(*uint8, *MainContext, InputSnapshot, uint32) error,
	drawFn func(*uint8, *MainContext, uint32),
) error {
	if frameSize > mainFrameBufCap {
		return ErrFrameStateTooLarge
	}
	plan, err := cfg.Plan.Resolve(frameSize)
	if err != nil {
		return err
	}
	md.InitPads()
	ctx := MainContext{plan: plan}
	if initFn != nil {
		if err := initFn(appPtr, &ctx); err != nil {
			return ErrMainInitFailed
		}
	}

	var frameBufAddr uint32
	if frameSize > 0 {
		frameBufAddr = reg.BytesDataAddr(mainFrameBuf[:frameSize])
	}
	hasStream := frameSize > 0 || plan.DMARingSize > 0
	frameWords := uint16((frameSize + 1) >> 1)

	var prevPad0, prevPad1 Button
	var token uint16
	var burst [4]uint16
	for {
		waitVBlankEdge68k()
		ctx.frameSeq++
		ctx.host.dreqLen = 0
		ctx.host.dreqChecksum = 0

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

		for i := uint32(0); i < frameSize; i++ {
			mainFrameBuf[i] = 0
		}
		if updateFn != nil {
			if err := updateFn(appPtr, &ctx, in, frameBufAddr); err != nil {
				return ErrMainUpdateFailed
			}
		}

		if !hasStream {
			token = nextCOMMToken(token)
			m32x.SendMainToMaster(token)
			if drawFn != nil {
				drawFn(appPtr, &ctx, frameBufAddr)
			}
			engine.FlushAudioMD()
			if err := m32x.WaitMainAck(token, 0); err != nil {
				return err
			}
			continue
		}

		dreqWords := uint16((ctx.host.dreqLen + 1) >> 1)
		totalWords := uint16(2) + frameWords + dreqWords
		for pos := uint16(0); pos < totalWords; pos += 4 {
			for k := uint16(0); k < 4; k++ {
				burst[k] = readMainStreamWord(pos+k, frameWords, totalWords, ctx.host.dreqLen, ctx.host.dreqChecksum, frameSize)
			}
			_, _ = m32x.DREQStream68kWords(burst[:], 4096)
			token = nextCOMMToken(token)
			m32x.SendMainToMaster(token)
			if pos+4 < totalWords {
				if err := m32x.WaitMainAck(token, 0); err != nil {
					return err
				}
			} else {
				// Final burst sent: Master & Slave SH-2 now render in parallel with Main-68K Draw.
				if drawFn != nil {
					drawFn(appPtr, &ctx, frameBufAddr)
				}
				engine.FlushAudioMD()
				if err := m32x.WaitMainAck(token, 0); err != nil {
					return err
				}
			}
		}
	}
}

// RunMain executes MainApp[F] on the Sega 32X Main-68K CPU.
// Validates the 256 KB SDRAM MemoryPlan before entering the VBlank frame loop,
// polling Mega Drive joypads, streaming FrameState F and optional DREQ payloads
// over the 68K-to-SH2 DREQ FIFO (RV=0), and coordinating with Master SH-2 over
// COMM0/COMM1 and INTM doorbells.
// Lowered directly by chibitenc into runMainHW with exact cross-CPU sizeof(F).
//
//go:noinline
func RunMain[F any](cfg Config, app MainApp[F]) error {
	_, _ = cfg, app
	_ = runMainHW
	panic("s32x.RunMain must be lowered by chibitenc")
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
