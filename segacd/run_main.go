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

//go:build chibiten_md && !chibiten_scd_sub

package segacd

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/hal/mcd"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
	"github.com/danicat/chibiten/target"
)

type subContextHost struct{}
type mainContextHost struct{}

func (c *SubContext) platformWriteTileStage(offset uint32, data []byte) error {
	_, _ = offset, data
	return ErrNotSupported
}

func (c *SubContext) platformWriteTileStageString(offset uint32, data string) error {
	_, _ = offset, data
	return ErrNotSupported
}

func (c *SubContext) platformWriteMirroredCSB(data []byte) error {
	_ = data
	return ErrNotSupported
}

func (c *SubContext) platformWriteMirroredCSBString(data string) error {
	_ = data
	return ErrNotSupported
}

func (c *SubContext) platformWriteASICImage(data []byte) {
	_ = data
}

func (c *SubContext) platformWriteASICImageString(data string) {
	_ = data
}

func (c *MainContext) platformTileStage() string {
	return reg.MakeString(c.wordRAMBase+c.plan.TileStageOffset, c.tileStageUsed)
}

func (c *MainContext) platformMirroredCSB() string {
	off := c.plan.MirroredCSBOffset
	if c.mode == Mode2M {
		off = c.plan.MirroredCSB2MOffset
	}
	return reg.MakeString(c.wordRAMBase+off, c.mirroredCSBLen)
}

func (c *MainContext) platformASICImage() string {
	return reg.MakeString(c.wordRAMBase+c.plan.ASICImageOffset, c.plan.ASICImageSize)
}

type dualMainFrameGame struct {
	cfg            Config
	plan           ResolvedPlan
	frameSize      uint32
	appPtr         *uint8
	initFn         func(*uint8, *MainContext) error
	drawFn         func(*uint8, *MainContext, uint32)
	ctx            MainContext
	mode           WordRAMMode
	lastSeq        uint8
	inFlight       bool
	hasNextFrame   bool
	wantMode2M     bool
	wantMode1M     bool
	csbSwapPending bool
	initDone       bool
	frameSeq       uint32
}

var activeDualMain dualMainFrameGame

func (g *dualMainFrameGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	_, _ = outsideWidth, outsideHeight
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *dualMainFrameGame) applySubStatus(st mcd.DualStatus) {
	g.ctx.tileStageUsed = st.TileStageUsed
	g.ctx.mirroredCSBLen = st.MirroredCSBLen
	g.ctx.hasAudioCue = (st.Flags & mcd.DualSubFlagAudioCue) != 0
	if g.ctx.hasAudioCue {
		g.ctx.audioCue = AudioCue{Cmd: st.AudioCueCmd, Arg: st.AudioCueArg}
	} else {
		g.ctx.audioCue = AudioCue{}
	}
	if (st.Flags & mcd.DualSubFlagCSBDirty) != 0 {
		g.csbSwapPending = true
	}
	if (st.Flags & mcd.DualSubFlagWant2M) != 0 {
		g.wantMode2M = true
	}
	if (st.Flags & mcd.DualSubFlagWant1M) != 0 {
		g.wantMode1M = true
	}
}

func (g *dualMainFrameGame) Step(screen *chibiten.Screen) error {
	g.ctx.Screen = screen
	if !g.initDone {
		if g.initFn != nil {
			if err := g.initFn(g.appPtr, &g.ctx); err != nil {
				return err
			}
		}
		g.initDone = true
	}

	p0 := uint16(input.PadState(0))
	p1 := uint16(input.PadState(1))

	// Wait for any previous pipelined Sub-68K frame before deciding bank flip / mode switch.
	if g.inFlight {
		st, err := mcd.DualMainWaitAck(g.lastSeq)
		if err != nil {
			return ErrWordRAMTimeout
		}
		if st.Status != mcd.DualStatusOK {
			return ErrSubUpdateFailed
		}
		g.applySubStatus(st)
		g.inFlight = false
	}

	// Dynamic 1M -> 2M or 2M -> 1M transitions requested by Sub-68K.
	returning1M := false
	if g.mode == Mode1M && g.wantMode2M {
		g.mode = Mode2M
		g.wantMode2M = false
	} else if g.mode == Mode2M && g.wantMode1M {
		g.mode = Mode1M
		g.wantMode1M = false
		returning1M = true
	}

	seq := mcd.NextDualSeq(g.lastSeq)
	g.lastSeq = seq

	var z80Pinned bool
	err := g.stepDualHardware(seq, p0, p1, returning1M, &z80Pinned)
	if z80Pinned {
		md.Z80BusUnpin()
	}
	if err != nil {
		return err
	}
	g.frameSeq++
	return nil
}

func (g *dualMainFrameGame) stepDualHardware(seq uint8, p0, p1 uint16, returning1M bool, z80Pinned *bool) error {
	if g.mode == Mode2M {
		// Lockstep 2M Word RAM frame (100% parity with Desktop Mode2M):
		// Main stays live in WRAM (VBlank/HBlank active), pauses Z80 BUSREQ ONLY when
		// MirroredCSBSize > 0, waits for Sub-68K + ASIC to finish and return RET=1,
		// then draws Frame N directly from Main-owned 2M Word RAM (FrameState, TileStage,
		// and ASICImage are all guaranteed fresh and never dropped or overwritten).
		needZ80Pause := g.plan.MirroredCSBSize > 0
		in2MAlready := mcd.MainWordRAMMode() == mcd.WordRAM2M
		csbChanged := g.csbSwapPending
		g.csbSwapPending = false

		if needZ80Pause {
			if !in2MAlready && (csbChanged || g.plan.MirroredCSB2MOffset != g.plan.MirroredCSBOffset) {
				csb.StopAllSync()
			}
			md.Z80BusPin()
			*z80Pinned = true
			g.ctx.z80BusPauseCount++
		}
		var err error
		if !in2MAlready {
			// Dynamic 1M -> 2M frame: ask Sub to clear MODE=0 (RET=1) FIRST, then write DMNA=1 in 2M mode.
			mcd.DualMainSendCommand(seq, mcd.DualCommand{
				Cmd:       mcd.DualCmdMode2MStep,
				Pad0:      p0,
				Pad1:      p1,
				FrameSeq:  uint16(g.frameSeq),
				FrameSize: g.frameSize,
			})
			err = mcd.DualMainWaitWordRAMMode(mcd.WordRAM2M)
			if err == nil && mcd.HasWordRAMMain() {
				_ = mcd.HandWordRAMToSubAsync()
			}
		} else {
			_ = mcd.HandWordRAMToSubAsync()
			mcd.DualMainSendCommand(seq, mcd.DualCommand{
				Cmd:       mcd.DualCmdMode2MStep,
				Pad0:      p0,
				Pad1:      p1,
				FrameSeq:  uint16(g.frameSeq),
				FrameSize: g.frameSize,
			})
		}

		var st mcd.DualStatus
		if err == nil {
			st, err = mcd.DualMainWaitAck(seq)
		}
		if err == nil {
			err = mcd.WaitWordRAMMain()
		}
		if err != nil {
			return ErrWordRAMTimeout
		}
		if st.Status != mcd.DualStatusOK {
			return ErrSubUpdateFailed
		}
		g.hasNextFrame = false
		g.applySubStatus(st)
		g.ctx.mode = Mode2M
		g.ctx.bank = 0
		g.ctx.wordRAMBase = mcd.MainWordRAM2MCDBoot
		g.ctx.frameSeq = g.frameSeq
		// Always release Z80 before drawFn so callers like csb.SwapBank can
		// communicate with the running Z80 mailbox without stalling.
		if *z80Pinned {
			md.Z80BusUnpin()
			*z80Pinned = false
		}
		if g.drawFn != nil {
			g.drawFn(g.appPtr, &g.ctx, mcd.MainWordRAM2MCDBoot)
		}
		return nil
	}

	if returning1M {
		// Switch 2M -> 1M/1M and let Sub-68K re-mirror .CSB into both 1M banks cleanly.
		csbChanged := g.csbSwapPending
		g.csbSwapPending = false
		if g.plan.MirroredCSBSize > 0 {
			if csbChanged || g.plan.MirroredCSB2MOffset != g.plan.MirroredCSBOffset {
				csb.StopAllSync()
			}
			md.Z80BusPin()
			*z80Pinned = true
			g.ctx.z80BusPauseCount++
		}
		mcd.DualMainSendCommand(seq, mcd.DualCommand{
			Cmd:       mcd.DualCmdReturn1MStep,
			Flags:     mcd.DualMainFlagLockstep,
			Pad0:      p0,
			Pad1:      p1,
			FrameSeq:  uint16(g.frameSeq),
			FrameSize: g.frameSize,
		})
		st, err := mcd.DualMainWaitAck(seq)
		if err != nil {
			return ErrWordRAMTimeout
		}
		if st.Status != mcd.DualStatusOK {
			return ErrSubUpdateFailed
		}
		if *z80Pinned {
			md.Z80BusUnpin()
			*z80Pinned = false
		}
		g.hasNextFrame = false
		g.applySubStatus(st)
		g.ctx.mode = Mode1M
		g.ctx.bank = mcd.MainWordRAMBank()
		g.ctx.wordRAMBase = mcd.MainWordRAM1MBankBase
		g.ctx.frameSeq = g.frameSeq
		if g.drawFn != nil {
			g.drawFn(g.appPtr, &g.ctx, mcd.MainWordRAM1MBankBase)
		}
		return nil
	}

	if g.cfg.Lockstep {
		// Opt-in 1M/1M Lockstep (0-frame latency; zero Z80 BUSREQ unless Sub updated MirroredCSB).
		mcd.DualMainSendCommand(seq, mcd.DualCommand{
			Cmd:       mcd.DualCmdStep,
			Flags:     mcd.DualMainFlagLockstep,
			Pad0:      p0,
			Pad1:      p1,
			FrameSeq:  uint16(g.frameSeq),
			FrameSize: g.frameSize,
		})
		st, err := mcd.DualMainWaitAck(seq)
		if err != nil {
			return ErrWordRAMTimeout
		}
		if st.Status != mcd.DualStatusOK {
			return ErrSubUpdateFailed
		}
		g.applySubStatus(st)
		if g.csbSwapPending {
			g.csbSwapPending = false
			if g.plan.MirroredCSBSize > 0 {
				// Sub deferred the 1M bank flip so Main can stop Z80 audio while
				// Main still owns the old bank, then pin Z80 across the ~1 us flip.
				csb.StopAllSync()
				md.Z80BusPin()
				*z80Pinned = true
				flipSeq := mcd.NextDualSeq(g.lastSeq)
				g.lastSeq = flipSeq
				mcd.DualMainSendCommand(flipSeq, mcd.DualCommand{
					Cmd:       mcd.DualCmdFlip1M,
					Pad0:      p0,
					Pad1:      p1,
					FrameSeq:  uint16(g.frameSeq),
					FrameSize: g.frameSize,
				})
				flipSt, flipErr := mcd.DualMainWaitAck(flipSeq)
				md.Z80BusUnpin()
				*z80Pinned = false
				if flipErr != nil {
					return ErrWordRAMTimeout
				}
				if flipSt.Status != mcd.DualStatusOK {
					return ErrSubUpdateFailed
				}
			}
		}
		g.ctx.mode = Mode1M
		g.ctx.bank = mcd.MainWordRAMBank()
		g.ctx.wordRAMBase = mcd.MainWordRAM1MBankBase
		g.ctx.frameSeq = g.frameSeq
		if g.drawFn != nil {
			g.drawFn(g.appPtr, &g.ctx, mcd.MainWordRAM1MBankBase)
		}
		return nil
	}

	// Default pipelined 1M/1M (+1 frame latency, full ~20 MHz parallelism, zero Z80 BUSREQ).
	if !g.hasNextFrame {
		mcd.DualMainSendCommand(seq, mcd.DualCommand{
			Cmd:       mcd.DualCmdStep,
			Pad0:      p0,
			Pad1:      p1,
			FrameSeq:  uint16(g.frameSeq),
			FrameSize: g.frameSize,
		})
	} else {
		oldBank := mcd.MainWordRAMBank()
		// If Sub updated MirroredCSB in its bank on the previous frame, stop active Z80
		// audio while Main still owns the old bank, then pin Z80 across the ~1 us bank flip.
		if g.csbSwapPending {
			g.csbSwapPending = false
			if g.plan.MirroredCSBSize > 0 {
				csb.StopAllSync()
				md.Z80BusPin()
				*z80Pinned = true
			}
		}
		mcd.DualMainSendCommand(seq, mcd.DualCommand{
			Cmd:       mcd.DualCmdSwapAndStep,
			Pad0:      p0,
			Pad1:      p1,
			FrameSeq:  uint16(g.frameSeq),
			FrameSize: g.frameSize,
		})
		_, flipErr := mcd.DualMainWaitBankFlip(oldBank)
		if *z80Pinned {
			md.Z80BusUnpin()
			*z80Pinned = false
		}
		if flipErr != nil {
			return ErrWordRAMTimeout
		}
	}
	g.inFlight = true
	g.hasNextFrame = true
	g.ctx.mode = Mode1M
	g.ctx.bank = mcd.MainWordRAMBank()
	g.ctx.wordRAMBase = mcd.MainWordRAM1MBankBase
	g.ctx.frameSeq = g.frameSeq
	if g.drawFn != nil {
		g.drawFn(g.appPtr, &g.ctx, mcd.MainWordRAM1MBankBase)
	}
	return nil
}

// runMainHW is the non-generic Main-68K WRAM runtime entry lowered directly from segacd.RunMain[F].
func runMainHW(
	cfg Config,
	frameSize uint32,
	appPtr *uint8,
	initFn func(*uint8, *MainContext) error,
	drawFn func(*uint8, *MainContext, uint32),
) error {
	if !target.IsSegaCD {
		return ErrNotSupported
	}
	plan, err := cfg.Plan.ResolveForMode(cfg.Mode, frameSize)
	if err != nil {
		return err
	}

	hwMode := mcd.WordRAM1M
	wordBase := mcd.MainWordRAM1MBankBase
	if cfg.Mode == Mode2M {
		hwMode = mcd.WordRAM2M
		wordBase = mcd.MainWordRAM2MCDBoot
	}

	bootStatus, err := mcd.DualBootSub(hwMode)
	if err != nil {
		return ErrSubBootFailed
	}
	if bootStatus.Status != mcd.DualStatusOK {
		return ErrSubInitFailed
	}

	activeDualMain = dualMainFrameGame{
		cfg:       cfg,
		plan:      plan,
		frameSize: frameSize,
		appPtr:    appPtr,
		initFn:    initFn,
		drawFn:    drawFn,
		mode:      cfg.Mode,
		ctx: MainContext{
			plan:           plan,
			mode:           cfg.Mode,
			bank:           mcd.MainWordRAMBank(),
			wordRAMBase:    wordBase,
			mirroredCSBLen: bootStatus.MirroredCSBLen,
		},
	}
	return chibiten.RunFrame(&activeDualMain)
}

// RunMain executes app on the Sega CD Main-68K in 64 KB WRAM, reading FrameState F
// directly from Word RAM ($200000+) with zero WRAM frame copies in 1M/1M mode.
// Lowered directly by chibitenc into runMainHW with exact 68000 sizeof(F).
//
//go:noinline
func RunMain[F any](app MainApp[F], cfg Config) error {
	_, _ = app, cfg
	_ = runMainHW
	panic("segacd.RunMain must be lowered by chibitenc")
}

// Run is only valid on desktop/headless targets (use RunMain on Sega CD Main-68K).
func Run[F any](sub SubApp[F], main MainApp[F], cfg Config) error {
	_, _, _ = sub, main, cfg
	return ErrNotSupported
}

// RunSub is only valid on Sega CD Sub-68K targets (use RunMain on Sega CD Main-68K).
func RunSub[F any](sub SubApp[F], cfg Config) error {
	_, _ = sub, cfg
	return ErrNotSupported
}
