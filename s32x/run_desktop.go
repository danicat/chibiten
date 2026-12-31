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

//go:build !chibiten_console

package s32x

import (
	"fmt"
	"reflect"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
)

type desktopCommBus struct {
	comm         [8]uint16
	intmCount    uint32
	intsCount    uint32
	dreqBuf      []byte
	dreqLen      int
	dreqChecksum uint16
	dreqCount    uint32
}

type mainContextHost struct {
	bus *desktopCommBus
}

type masterContextHost struct {
	bus             *desktopCommBus
	slaveDispatched bool
}

type slaveContextHost struct {
	bus *desktopCommBus
}

func (c *MainContext) platformWritePayload(slot uint8, val uint16) {
	if c.host.bus != nil {
		c.host.bus.comm[4+(slot&3)] = val
	}
}

func (c *MainContext) platformReadPayload(slot uint8) uint16 {
	if c.host.bus != nil {
		return c.host.bus.comm[4+(slot&3)]
	}
	return 0
}

func (c *MainContext) platformStreamDREQ(data []byte) (uint16, error) {
	if c.host.bus == nil {
		return 0, ErrDREQStreamOverflow
	}
	if len(data) > len(c.host.bus.dreqBuf) {
		return 0, ErrDREQStreamOverflow
	}
	copy(c.host.bus.dreqBuf, data)
	c.host.bus.dreqLen = len(data)
	var sum uint16
	for i := 0; i < len(data); i += 2 {
		hi := uint16(data[i]) << 8
		var lo uint16
		if i+1 < len(data) {
			lo = uint16(data[i+1])
		}
		sum += hi | lo
	}
	c.host.bus.dreqChecksum = sum
	c.host.bus.dreqCount++
	return sum, nil
}

func (c *MasterContext) platformReadPayload(slot uint8) uint16 {
	if c.host.bus != nil {
		return c.host.bus.comm[4+(slot&3)]
	}
	return 0
}

func (c *MasterContext) platformWritePayload(slot uint8, val uint16) {
	if c.host.bus != nil {
		c.host.bus.comm[4+(slot&3)] = val
	}
}

func (c *MasterContext) platformDREQData() []byte {
	if c.host.bus == nil || c.host.bus.dreqLen == 0 {
		return nil
	}
	// Return an isolated copy so Master mutations cannot alias Main-68K's buffer.
	out := make([]byte, c.host.bus.dreqLen)
	copy(out, c.host.bus.dreqBuf[:c.host.bus.dreqLen])
	return out
}

func (c *MasterContext) platformDREQChecksum() uint16 {
	if c.host.bus == nil {
		return 0
	}
	return c.host.bus.dreqChecksum
}

func (c *MasterContext) platformDispatchSlave() {
	c.host.slaveDispatched = true
}

func (c *SlaveContext) platformReadPayload(slot uint8) uint16 {
	if c.host.bus != nil {
		return c.host.bus.comm[4+(slot&3)]
	}
	return 0
}

// sh2SizeOfReflect computes the exact SH-2 byte size and alignment of a
// FrameState type and rejects non-flat cross-CPU types (pointers, slices, maps,
// strings, interfaces, funcs, channels, floats, 64-bit ints).
func sh2SizeOfReflect(rt reflect.Type) (uint32, uint32, error) {
	if rt == nil {
		return 0, 1, fmt.Errorf("s32x: FrameState type must not be nil")
	}
	switch rt.Kind() {
	case reflect.Bool, reflect.Int8, reflect.Uint8:
		return 1, 1, nil
	case reflect.Int16, reflect.Uint16:
		return 2, 2, nil
	case reflect.Int, reflect.Uint, reflect.Int32, reflect.Uint32:
		return 4, 4, nil
	case reflect.Array:
		es, ea, err := sh2SizeOfReflect(rt.Elem())
		if err != nil {
			return 0, 0, err
		}
		stride := alignUpU32(es, ea)
		return uint32(rt.Len()) * stride, ea, nil
	case reflect.Struct:
		var off uint32
		maxAlign := uint32(1)
		for i := 0; i < rt.NumField(); i++ {
			fs, fa, err := sh2SizeOfReflect(rt.Field(i).Type)
			if err != nil {
				return 0, 0, fmt.Errorf("field %s: %w", rt.Field(i).Name, err)
			}
			off = alignUpU32(off, fa)
			off += fs
			if fa > maxAlign {
				maxAlign = fa
			}
		}
		return alignUpU32(off, maxAlign), maxAlign, nil
	default:
		return 0, 0, fmt.Errorf("s32x: FrameState contains non-flat type %s (kind %s)", rt.String(), rt.Kind())
	}
}

// HeadlessRunner executes MainApp, MasterApp, and SlaveApp in deterministic
// lockstep on Desktop without opening a window. Each frame copies FrameState by
// value to Master, Slave, and Main.Draw so shared-memory aliasing bugs fail fast.
type HeadlessRunner[F any] struct {
	cfg    Config
	plan   ResolvedMemoryPlan
	main   MainApp[F]
	master MasterApp[F]
	slave  SlaveApp[F]

	surf *FrameSurface
	bus  desktopCommBus

	mainCtx   MainContext
	masterCtx MasterContext
	slaveCtx  SlaveContext

	prevPad0  Button
	prevPad1  Button
	frameSeq  uint32
	commToken uint16
	lastFrame F
}

// NewHeadlessRunner validates the FrameState type and 256 KB SDRAM MemoryPlan,
// initializes the optional FrameSurface and all three CPU apps, and returns a
// deterministic lockstep runner.
func NewHeadlessRunner[F any](cfg Config, mainApp MainApp[F], masterApp MasterApp[F], slaveApp SlaveApp[F]) (*HeadlessRunner[F], error) {
	if mainApp == nil || masterApp == nil || slaveApp == nil {
		return nil, fmt.Errorf("%w: MainApp, MasterApp, and SlaveApp must all be non-nil", ErrInvalidConfig)
	}
	var zeroF F
	frameSize, _, err := sh2SizeOfReflect(reflect.TypeOf(zeroF))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	plan, err := cfg.Plan.Resolve(frameSize)
	if err != nil {
		return nil, err
	}

	r := &HeadlessRunner[F]{
		cfg:    cfg,
		plan:   plan,
		main:   mainApp,
		master: masterApp,
		slave:  slaveApp,
	}
	if plan.DMARingSize > 0 {
		r.bus.dreqBuf = make([]byte, plan.DMARingSize)
	}
	if cfg.Surface.Mode != ModeBlank {
		surf, err := NewFrameSurface(cfg.Surface)
		if err != nil {
			return nil, err
		}
		r.surf = surf
	}

	r.mainCtx = MainContext{plan: plan, host: mainContextHost{bus: &r.bus}}
	r.masterCtx = MasterContext{plan: plan, surf: r.surf, host: masterContextHost{bus: &r.bus}}
	r.slaveCtx = SlaveContext{plan: plan, surf: r.surf, host: slaveContextHost{bus: &r.bus}}

	if err := r.main.Init(&r.mainCtx); err != nil {
		r.Close()
		return nil, fmt.Errorf("%w: %v", ErrMainInitFailed, err)
	}
	if err := r.master.Init(&r.masterCtx); err != nil {
		r.Close()
		return nil, fmt.Errorf("%w: %v", ErrMasterInitFailed, err)
	}
	if err := r.slave.Init(&r.slaveCtx); err != nil {
		r.Close()
		return nil, fmt.Errorf("%w: %v", ErrSlaveInitFailed, err)
	}
	return r, nil
}

// Plan returns the validated 256 KB SDRAM ResolvedMemoryPlan.
func (r *HeadlessRunner[F]) Plan() ResolvedMemoryPlan { return r.plan }

// Surface returns the 32X FrameSurface managed by this runner (may be nil).
func (r *HeadlessRunner[F]) Surface() *FrameSurface { return r.surf }

// LastFrame returns a value copy of the most recent FrameState produced by MainApp.
func (r *HeadlessRunner[F]) LastFrame() F { return r.lastFrame }

// FrameSeq returns the number of completed lockstep frames.
func (r *HeadlessRunner[F]) FrameSeq() uint32 { return r.frameSeq }

// COMMSnapshot returns a snapshot of the simulated COMM0..COMM7 registers.
func (r *HeadlessRunner[F]) COMMSnapshot() [8]uint16 { return r.bus.comm }

// DoorbellCounts returns the cumulative INTM (Master) and INTS (Slave) doorbell counts.
func (r *HeadlessRunner[F]) DoorbellCounts() (intm, ints uint32) {
	return r.bus.intmCount, r.bus.intsCount
}

// DREQTransferCount returns the cumulative number of DREQ streams issued by MainApp.
func (r *HeadlessRunner[F]) DREQTransferCount() uint32 { return r.bus.dreqCount }

// Close detaches any Desktop SuperVDP surface registered by this runner.
func (r *HeadlessRunner[F]) Close() {
	if r.surf != nil {
		r.surf.Detach()
	}
}

// Step advances the 3-CPU system by one deterministic lockstep frame:
//  1. MainApp.Update produces FrameState F (and optional DREQ stream / COMM4..7 payloads).
//  2. FrameState is copied by value into isolated snapshots for Master, Slave, and Main.Draw.
//  3. COMM0 + INTM wakes MasterApp.Render.
//  4. COMM2 + INTS wakes SlaveApp.Render; Slave acks on COMM3.
//  5. Master acks Main-68K on COMM1; MainApp.Draw renders the Mega Drive VDP layer.
func (r *HeadlessRunner[F]) Step(pad0, pad1 Button) error {
	seq := r.frameSeq + 1
	r.mainCtx.frameSeq = seq
	r.masterCtx.frameSeq = seq
	r.slaveCtx.frameSeq = seq
	r.bus.dreqLen = 0
	r.bus.dreqChecksum = 0

	in := InputSnapshot{
		Pad0:     pad0,
		Pad1:     pad1,
		PrevPad0: r.prevPad0,
		PrevPad1: r.prevPad1,
	}
	r.prevPad0 = pad0
	r.prevPad1 = pad1

	var produced F
	if err := r.main.Update(&r.mainCtx, in, &produced); err != nil {
		return fmt.Errorf("%w: %v", ErrMainUpdateFailed, err)
	}

	// Copy FrameState by value so no CPU can silently alias or mutate another CPU's view.
	r.lastFrame = produced
	masterCopy := produced
	slaveCopy := produced
	mainDrawCopy := produced

	// COMM0 trigger + INTM doorbell to Master SH-2.
	cmdToken := nextCOMMToken(r.commToken)
	r.commToken = cmdToken
	r.bus.comm[0] = cmdToken
	r.bus.intmCount++

	r.masterCtx.host.slaveDispatched = false
	if err := r.master.Render(&r.masterCtx, &masterCopy); err != nil {
		return fmt.Errorf("%w: %v", ErrMasterRenderFailed, err)
	}

	// COMM2 job dispatch + INTS doorbell to Slave SH-2.
	r.bus.comm[2] = cmdToken
	r.bus.intsCount++
	r.slaveCtx.jobToken = cmdToken

	if err := r.slave.Render(&r.slaveCtx, &slaveCopy); err != nil {
		return fmt.Errorf("%w: %v", ErrSlaveRenderFailed, err)
	}
	// Slave ack on COMM3, Master ack to Main-68K on COMM1.
	r.bus.comm[3] = cmdToken
	r.bus.comm[1] = cmdToken

	// Main-68K Mega Drive VDP presentation pass.
	r.main.Draw(&r.mainCtx, &mainDrawCopy)

	r.frameSeq = seq
	return nil
}

type desktopGame[F any] struct {
	runner *HeadlessRunner[F]
}

func (g *desktopGame[F]) Update() error {
	return g.runner.Step(Button(input.PadState(0)), Button(input.PadState(1)))
}

func (g *desktopGame[F]) Draw(screen *chibiten.Screen) {
	_ = screen
	if g.runner.surf != nil {
		_ = g.runner.surf.Flip()
	}
}

func (g *desktopGame[F]) Layout(outsideWidth, outsideHeight int) (int, int) {
	_, _ = outsideWidth, outsideHeight
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

// Run executes MainApp, MasterApp, and SlaveApp in deterministic lockstep inside
// the Desktop Ebitengine host, validating the 256 KB SDRAM MemoryPlan up front.
func Run[F any](cfg Config, mainApp MainApp[F], masterApp MasterApp[F], slaveApp SlaveApp[F]) error {
	runner, err := NewHeadlessRunner(cfg, mainApp, masterApp, slaveApp)
	if err != nil {
		return err
	}
	defer runner.Close()
	return chibiten.Run(&desktopGame[F]{runner: runner})
}

// RunMain is the console Main-68K entrypoint; on Desktop use Run or NewHeadlessRunner.
func RunMain[F any](cfg Config, app MainApp[F]) error {
	_, _ = cfg, app
	return ErrNotSupported
}

// RunMaster is the console Master SH-2 entrypoint; on Desktop use Run or NewHeadlessRunner.
func RunMaster[F any](cfg Config, app MasterApp[F]) error {
	_, _ = cfg, app
	return ErrNotSupported
}

// RunSlave is the console Slave SH-2 entrypoint; on Desktop use Run or NewHeadlessRunner.
func RunSlave[F any](cfg Config, app SlaveApp[F]) error {
	_, _ = cfg, app
	return ErrNotSupported
}
