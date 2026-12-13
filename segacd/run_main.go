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

const mode2MShadowCap = 1280

// mode2MShadow lives in .bss outside dualMainFrameGame so runMainHW's struct
// literal does not allocate a 1.25 KB temporary on the 68000 stack.
var mode2MShadow [mode2MShadowCap]byte

type dualMainFrameGame struct {
	cfg                     Config
	plan                    ResolvedPlan
	frameSize               uint32
	appPtr                  *uint8
	initFn                  func(*uint8, *MainContext) error
	drawFn                  func(*uint8, *MainContext, uint32)
	ctx                     MainContext
	mode                    WordRAMMode
	lastSeq                 uint8
	inFlight                bool
	hasNextFrame            bool
	wantMode2M              bool
	wantMode1M              bool
	initDone                bool
	mode2MHasShadow         bool
	mode2MLastTileStageUsed uint32
	frameSeq                uint32
}

func copyWordRAMToShadow(dst []byte, srcAddr, length uint32) {
	if length == 0 {
		return
	}
	i := uint32(0)
	for ; i+1 < length; i += 2 {
		w := reg.Read16(srcAddr + i)
		dst[i] = byte(w >> 8)
		dst[i+1] = byte(w)
	}
	if i < length {
		dst[i] = reg.Read8(srcAddr + i)
	}
}

var activeDualMain dualMainFrameGame

func (g *dualMainFrameGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	_, _ = outsideWidth, outsideHeight
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *dualMainFrameGame) applySubStatus(st mcd.DualStatus) {
	g.ctx.tileStageUsed = uint32(st.TileStageUsed)
	g.ctx.mirroredCSBLen = uint32(st.MirroredCSBLen)
	g.ctx.hasAudioCue = (st.Flags & mcd.DualSubFlagAudioCue) != 0
	if g.ctx.hasAudioCue {
		g.ctx.audioCue = AudioCue{Cmd: st.AudioCueCmd, Arg: st.AudioCueArg}
	} else {
		g.ctx.audioCue = AudioCue{}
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
		g.mode2MHasShadow = false
		g.mode2MLastTileStageUsed = 0
	} else if g.mode == Mode2M && g.wantMode1M {
		g.mode = Mode1M
		g.wantMode1M = false
		g.mode2MHasShadow = false
		g.mode2MLastTileStageUsed = 0
		returning1M = true
	}

	seq := mcd.NextDualSeq(g.lastSeq)
	g.lastSeq = seq

	if g.mode == Mode2M {
		// WRAM-resident Main-68K keeps VBlank/HBlank interrupts live while Sub-68K owns 2M Word RAM.
		// Assert Z80 BUSREQ ONLY when a mirrored .CSB bank resides in Word RAM, for the Sub window.
		needZ80Pause := g.plan.MirroredCSBSize > 0
		canPipeline2M := !g.cfg.Lockstep && g.frameSize <= mode2MShadowCap
		in2MAlready := mcd.MainWordRAMMode() == mcd.WordRAM2M

		// If the previous 2M frame staged tiles in 2M Word RAM, draw it BEFORE handing 2M to Sub
		// so Main reads TileStage cleanly before Sub overwrites it.
		drewBeforeSub := false
		if canPipeline2M && g.mode2MHasShadow && in2MAlready && g.mode2MLastTileStageUsed > 0 {
			g.ctx.mode = Mode2M
			g.ctx.bank = 0
			g.ctx.wordRAMBase = mcd.MainWordRAM2MCDBoot
			g.ctx.frameSeq = g.frameSeq
			if g.drawFn != nil {
				g.drawFn(g.appPtr, &g.ctx, mcd.MainWordRAM2MCDBoot)
			}
			drewBeforeSub = true
		}

		if needZ80Pause {
			md.Z80BusPin()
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
				FrameSize: uint16(g.frameSize),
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
				FrameSize: uint16(g.frameSize),
			})
		}

		// Pipelined 2M: draw Frame N-1 from Main WRAM shadow IN PARALLEL while Sub runs Frame N + ASIC!
		drewInParallel := false
		if err == nil && canPipeline2M && g.mode2MHasShadow && in2MAlready && !drewBeforeSub {
			g.ctx.mode = Mode2M
			g.ctx.bank = 0
			g.ctx.wordRAMBase = mcd.MainWordRAM2MCDBoot
			g.ctx.frameSeq = g.frameSeq
			if g.drawFn != nil {
				g.drawFn(g.appPtr, &g.ctx, reg.BytesDataAddr(mode2MShadow[:]))
			}
			drewInParallel = true
		}

		var st mcd.DualStatus
		if err == nil {
			st, err = mcd.DualMainWaitAck(seq)
		}
		if err == nil {
			err = mcd.WaitWordRAMMain()
		}
		if needZ80Pause {
			md.Z80BusUnpin()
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

		if canPipeline2M {
			copyWordRAMToShadow(mode2MShadow[:], mcd.MainWordRAM2MCDBoot, g.frameSize)
			g.mode2MHasShadow = true
			g.mode2MLastTileStageUsed = uint32(st.TileStageUsed)
			g.frameSeq++
			return nil
		}

		if !drewBeforeSub && !drewInParallel && g.drawFn != nil {
			g.drawFn(g.appPtr, &g.ctx, mcd.MainWordRAM2MCDBoot)
		}
		g.frameSeq++
		return nil
	}

	if returning1M {
		// Switch 2M -> 1M/1M and let Sub-68K re-mirror .CSB into both 1M banks cleanly.
		needZ80Pause := g.plan.MirroredCSBSize > 0
		if needZ80Pause {
			md.Z80BusPin()
			g.ctx.z80BusPauseCount++
		}
		mcd.DualMainSendCommand(seq, mcd.DualCommand{
			Cmd:       mcd.DualCmdReturn1MStep,
			Flags:     mcd.DualMainFlagLockstep,
			Pad0:      p0,
			Pad1:      p1,
			FrameSeq:  uint16(g.frameSeq),
			FrameSize: uint16(g.frameSize),
		})
		st, err := mcd.DualMainWaitAck(seq)
		if needZ80Pause {
			md.Z80BusUnpin()
		}
		if err != nil {
			return ErrWordRAMTimeout
		}
		if st.Status != mcd.DualStatusOK {
			return ErrSubUpdateFailed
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
		g.frameSeq++
		return nil
	}

	if g.cfg.Lockstep {
		// Opt-in 1M/1M Lockstep (0-frame latency, zero Z80 BUSREQ).
		mcd.DualMainSendCommand(seq, mcd.DualCommand{
			Cmd:       mcd.DualCmdStep,
			Flags:     mcd.DualMainFlagLockstep,
			Pad0:      p0,
			Pad1:      p1,
			FrameSeq:  uint16(g.frameSeq),
			FrameSize: uint16(g.frameSize),
		})
		st, err := mcd.DualMainWaitAck(seq)
		if err != nil {
			return ErrWordRAMTimeout
		}
		if st.Status != mcd.DualStatusOK {
			return ErrSubUpdateFailed
		}
		g.applySubStatus(st)
		g.ctx.mode = Mode1M
		g.ctx.bank = mcd.MainWordRAMBank()
		g.ctx.wordRAMBase = mcd.MainWordRAM1MBankBase
		g.ctx.frameSeq = g.frameSeq
		if g.drawFn != nil {
			g.drawFn(g.appPtr, &g.ctx, mcd.MainWordRAM1MBankBase)
		}
		g.frameSeq++
		return nil
	}

	// Default pipelined 1M/1M (+1 frame latency, full ~20 MHz parallelism, zero Z80 BUSREQ).
	if !g.hasNextFrame {
		mcd.DualMainSendCommand(seq, mcd.DualCommand{
			Cmd:       mcd.DualCmdStep,
			Pad0:      p0,
			Pad1:      p1,
			FrameSeq:  uint16(g.frameSeq),
			FrameSize: uint16(g.frameSize),
		})
	} else {
		oldBank := mcd.MainWordRAMBank()
		mcd.DualMainSendCommand(seq, mcd.DualCommand{
			Cmd:       mcd.DualCmdSwapAndStep,
			Pad0:      p0,
			Pad1:      p1,
			FrameSeq:  uint16(g.frameSeq),
			FrameSize: uint16(g.frameSize),
		})
		if _, err := mcd.DualMainWaitBankFlip(oldBank); err != nil {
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
	g.frameSeq++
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
			mirroredCSBLen: uint32(bootStatus.MirroredCSBLen),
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
