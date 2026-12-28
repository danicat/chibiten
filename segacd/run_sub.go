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

//go:build chibiten_scd_sub

package segacd

import (
	"github.com/danicat/chibiten/internal/hal/mcd"
	"github.com/danicat/chibiten/internal/hal/reg"
)

// MainContext is an opaque placeholder on Sub-68K builds so MainApp[F] compiles
// without importing root package chibiten (which owns the Main-68K VDP Screen).
type MainContext struct{}

const subCSBPendingCap = 32 * 1024

// subCSBPendingBuf lives in Sub-68K PRG-RAM .bss so WriteMirroredCSB copies
// mutable caller []byte slices safely without heap allocation or stack bloat.
// Banks larger than subCSBPendingCap should use WriteMirroredCSBString from
// persistent ROM/PRG-RAM storage (such as disc.Cache).
var subCSBPendingBuf [subCSBPendingCap]byte

type subContextHost struct{}

func subWriteBytesToAddr(dstAddr uint32, data []byte) {
	n := uint32(len(data))
	if n == 0 {
		return
	}
	if (dstAddr & 1) == 0 {
		i := uint32(0)
		for ; i+1 < n; i += 2 {
			w := (uint16(data[i]) << 8) | uint16(data[i+1])
			reg.Write16(dstAddr+i, w)
		}
		if i < n {
			reg.Write8(dstAddr+i, data[i])
		}
		return
	}
	for i := uint32(0); i < n; i++ {
		reg.Write8(dstAddr+i, data[i])
	}
}

func subWriteStringToAddr(dstAddr uint32, data string) {
	n := uint32(len(data))
	if n == 0 {
		return
	}
	if (dstAddr & 1) == 0 {
		i := uint32(0)
		for ; i+1 < n; i += 2 {
			w := (uint16(data[i]) << 8) | uint16(data[i+1])
			reg.Write16(dstAddr+i, w)
		}
		if i < n {
			reg.Write8(dstAddr+i, data[i])
		}
		return
	}
	for i := uint32(0); i < n; i++ {
		reg.Write8(dstAddr+i, data[i])
	}
}

func subZeroWordRAM(baseAddr, size uint32) {
	nWords := size >> 1
	for i := uint32(0); i < nWords; i++ {
		reg.Write16(baseAddr+(i<<1), 0)
	}
	if (size & 1) != 0 {
		reg.Write8(baseAddr+size-1, 0)
	}
}

func (c *SubContext) platformWriteTileStage(offset uint32, data []byte) error {
	subWriteBytesToAddr(c.wordRAMBase+c.plan.TileStageOffset+offset, data)
	return nil
}

func (c *SubContext) platformWriteTileStageString(offset uint32, data string) error {
	subWriteStringToAddr(c.wordRAMBase+c.plan.TileStageOffset+offset, data)
	return nil
}

func (c *SubContext) mirroredCSBActiveOffset() uint32 {
	if c.mode == Mode2M {
		return c.plan.MirroredCSB2MOffset
	}
	return c.plan.MirroredCSBOffset
}

func (c *SubContext) writeMirroredCSBFromAddr(srcAddr, length uint32) error {
	off := c.mirroredCSBActiveOffset()
	if err := mcd.SubCopyToWordRAM(srcAddr, c.wordRAMBase+off, length); err != nil {
		return ErrCSBOverflow
	}
	c.csbPendingSrcAddr = srcAddr
	c.csbPendingLen = length
	if c.mode == Mode1M && c.inInit {
		// During Init (Main waiting for DualFlagReady), immediately mirror the second 1M bank too.
		_ = mcd.SubReturnWordRAM()
		err := mcd.SubCopyToWordRAM(srcAddr, mcd.SubWordRAM1MBase+off, length)
		_ = mcd.SubReturnWordRAM()
		if err != nil {
			return ErrCSBOverflow
		}
		c.csbDirty = false
		return nil
	}
	c.csbDirty = c.mode == Mode1M
	return nil
}

func (c *SubContext) platformWriteMirroredCSB(data []byte) error {
	n := uint32(len(data))
	if n == 0 {
		c.csbPendingSrcAddr = 0
		c.csbPendingLen = 0
		c.csbDirty = c.mode == Mode1M && !c.inInit
		return nil
	}
	if n > subCSBPendingCap {
		return ErrCSBOverflow
	}
	for i := uint32(0); i < n; i++ {
		subCSBPendingBuf[i] = data[i]
	}
	return c.writeMirroredCSBFromAddr(reg.BytesDataAddr(subCSBPendingBuf[:n]), n)
}

func (c *SubContext) platformWriteMirroredCSBString(data string) error {
	if len(data) == 0 {
		c.csbPendingSrcAddr = 0
		c.csbPendingLen = 0
		c.csbDirty = c.mode == Mode1M && !c.inInit
		return nil
	}
	srcAddr := reg.StringDataAddr(data)
	return c.writeMirroredCSBFromAddr(srcAddr, uint32(len(data)))
}

func (c *SubContext) platformWriteASICImage(data []byte) {
	_ = data
}

func (c *SubContext) platformWriteASICImageString(data string) {
	_ = data
}

func (c *SubContext) mirrorPendingCSBToActive1MBank() error {
	if c.plan.MirroredCSBSize == 0 || c.csbPendingLen == 0 || c.csbPendingSrcAddr == 0 {
		return nil
	}
	dst := mcd.SubWordRAM1MBase + c.plan.MirroredCSBOffset
	if err := mcd.SubCopyToWordRAM(c.csbPendingSrcAddr, dst, c.csbPendingLen); err != nil {
		return ErrCSBOverflow
	}
	return nil
}

func (c *SubContext) mirrorPendingCSBTo2M() error {
	if c.plan.MirroredCSBSize == 0 || c.csbPendingLen == 0 || c.csbPendingSrcAddr == 0 {
		return nil
	}
	dst := mcd.SubWordRAM2MBase + c.plan.MirroredCSB2MOffset
	if err := mcd.SubCopyToWordRAM(c.csbPendingSrcAddr, dst, c.csbPendingLen); err != nil {
		return ErrCSBOverflow
	}
	return nil
}

func (c *SubContext) reMirrorBoth1MBanks() error {
	if c.plan.MirroredCSBSize == 0 || c.csbPendingLen == 0 || c.csbPendingSrcAddr == 0 {
		return nil
	}
	err1 := c.mirrorPendingCSBToActive1MBank()
	_ = mcd.SubReturnWordRAM()
	err2 := c.mirrorPendingCSBToActive1MBank()
	_ = mcd.SubReturnWordRAM()
	if err1 != nil {
		return err1
	}
	if err2 != nil {
		return err2
	}
	c.csbDirty = false
	return nil
}

// runSubHW is the non-generic Sub-68K PRG-RAM runtime entry lowered directly from segacd.RunSub[F].
func runSubHW(
	cfg Config,
	frameSize uint32,
	appPtr *uint8,
	initFn func(*uint8, *SubContext) error,
	updateFn func(*uint8, *SubContext, InputSnapshot, uint32) error,
) error {
	plan, err := cfg.Plan.ResolveForMode(cfg.Mode, frameSize)
	if err != nil {
		if cfg.Mode == Mode2M && mcd.SubHasWordRAM() {
			_ = mcd.SubReturnWordRAM()
		}
		mcd.DualSubSignalReady(mcd.DualStatus{Status: mcd.DualStatusErr})
		return err
	}

	cacheBase, cacheCap := mcd.SubPRGCacheRange()
	hwMode := mcd.WordRAM1M
	wordBase := mcd.SubWordRAM1MBase
	if cfg.Mode == Mode2M {
		hwMode = mcd.WordRAM2M
		wordBase = mcd.SubWordRAM2MBase
	}
	if mcd.SubWordRAMMode() != hwMode {
		_ = mcd.SubSetWordRAMMode(hwMode)
	}

	// Zero initial FrameState in both 1M banks (or 2M Word RAM after Main hands DMNA=1) before Init.
	if cfg.Mode == Mode1M {
		subZeroWordRAM(mcd.SubWordRAM1MBase, plan.FrameStateSize)
		_ = mcd.SubReturnWordRAM()
		subZeroWordRAM(mcd.SubWordRAM1MBase, plan.FrameStateSize)
		_ = mcd.SubReturnWordRAM()
	} else {
		if err := mcd.DualSubWait2M(); err != nil {
			mcd.DualSubSignalReady(mcd.DualStatus{Status: mcd.DualStatusErr})
			return ErrWordRAMTimeout
		}
		subZeroWordRAM(mcd.SubWordRAM2MBase, plan.FrameStateSize)
	}

	var ctx SubContext
	ctx.plan = plan
	ctx.mode = cfg.Mode
	ctx.bank = mcd.SubWordRAMBank()
	ctx.wordRAMBase = wordBase
	ctx.prgCacheBase = cacheBase
	ctx.prgCacheCap = cacheCap
	ctx.inInit = true

	if initFn != nil {
		if err := initFn(appPtr, &ctx); err != nil {
			if cfg.Mode == Mode2M && mcd.SubHasWordRAM() {
				_ = mcd.SubReturnWordRAM()
			}
			mcd.DualSubSignalReady(mcd.DualStatus{Status: mcd.DualStatusErr})
			return err
		}
	}
	ctx.inInit = false

	// Ensure Main owns 2M Word RAM before Frame 0 handoff when starting in Mode2M.
	if cfg.Mode == Mode2M && mcd.SubHasWordRAM() {
		_ = mcd.SubReturnWordRAM()
	}

	var bootFlags uint16
	if cfg.Mode == Mode2M {
		bootFlags |= mcd.DualSubFlagIn2M
	}
	if mcd.SubWordRAMBank() != 0 {
		bootFlags |= mcd.DualSubFlagBank1
	}
	mcd.DualSubSignalReady(mcd.DualStatus{
		Status:         mcd.DualStatusOK,
		Flags:          bootFlags,
		MirroredCSBLen: ctx.mirroredCSBLen,
	})

	var lastSeq uint8
	var prevPad0, prevPad1 Button

	for {
		seq, cmd := mcd.DualSubWaitCommand(lastSeq)
		lastSeq = seq

		var mirrorErr error
		switch cmd.Cmd {
		case mcd.DualCmdSwapAndStep:
			// Flip 1M banks FIRST (~1 us) so Main unblocks immediately in parallel!
			_ = mcd.SubReturnWordRAM()
			ctx.mode = Mode1M
			ctx.wordRAMBase = mcd.SubWordRAM1MBase
			ctx.bank = mcd.SubWordRAMBank()
			// Mirror pending .CSB update into the newly-acquired second 1M bank.
			if ctx.csbDirty {
				if err := ctx.mirrorPendingCSBToActive1MBank(); err != nil {
					mirrorErr = err
				} else {
					ctx.csbDirty = false
				}
			}

		case mcd.DualCmdMode2MStep:
			entering2M := mcd.SubWordRAMMode() != mcd.WordRAM2M
			if entering2M {
				_ = mcd.SubSetWordRAMMode(mcd.WordRAM2M)
			}
			if err := mcd.DualSubWait2M(); err != nil {
				mcd.DualSubSignalDone(seq, mcd.DualStatus{Status: mcd.DualStatusErr, FrameSeqAck: cmd.FrameSeq})
				continue
			}
			ctx.mode = Mode2M
			ctx.wordRAMBase = mcd.SubWordRAM2MBase
			ctx.bank = 0
			// Re-copy .CSB into linear 2M Word RAM on 1M -> 2M entry (1M interleaves even/odd words).
			if entering2M || ctx.csbDirty {
				if err := ctx.mirrorPendingCSBTo2M(); err != nil {
					mirrorErr = err
				} else {
					ctx.csbDirty = false
				}
			}

		case mcd.DualCmdFlip1M:
			_ = mcd.SubReturnWordRAM()
			ctx.mode = Mode1M
			ctx.wordRAMBase = mcd.SubWordRAM1MBase
			ctx.bank = mcd.SubWordRAMBank()
			var st mcd.DualStatus
			st.Status = mcd.DualStatusOK
			if mcd.SubWordRAMBank() != 0 {
				st.Flags |= mcd.DualSubFlagBank1
			}
			st.TileStageUsed = ctx.tileStageUsed
			st.MirroredCSBLen = ctx.mirroredCSBLen
			st.FrameSeqAck = cmd.FrameSeq
			mcd.DualSubSignalDone(seq, st)
			continue

		case mcd.DualCmdReturn1MStep:
			_ = mcd.SubSetWordRAMMode(mcd.WordRAM1M)
			ctx.mode = Mode1M
			ctx.wordRAMBase = mcd.SubWordRAM1MBase
			ctx.bank = mcd.SubWordRAMBank()
			if err := ctx.reMirrorBoth1MBanks(); err != nil {
				mirrorErr = err
			}

		default:
			ctx.mode = Mode1M
			ctx.wordRAMBase = mcd.SubWordRAM1MBase
			ctx.bank = mcd.SubWordRAMBank()
			if ctx.csbDirty {
				if err := ctx.mirrorPendingCSBToActive1MBank(); err != nil {
					mirrorErr = err
				} else {
					ctx.csbDirty = false
				}
			}
		}

		p0 := Button(cmd.Pad0)
		p1 := Button(cmd.Pad1)
		snap := InputSnapshot{
			Pad0:     p0,
			Pad1:     p1,
			PrevPad0: prevPad0,
			PrevPad1: prevPad1,
		}
		prevPad0 = p0
		prevPad1 = p1

		ctx.frameSeq = uint32(cmd.FrameSeq)
		ctx.tileStageUsed = 0
		ctx.hasAudioCue = false
		ctx.wantModeChange = false

		updateErr := mirrorErr
		if updateErr == nil && updateFn != nil {
			updateErr = updateFn(appPtr, &ctx, snap, ctx.wordRAMBase)
		}

		// Return 2M Word RAM (RET=1) or flip 1M bank for Lockstep (0-frame latency).
		// On DualCmdReturn1MStep, Main already has the Z80 bus pinned across the 2M->1M
		// transition, so flip immediately and mirror any newly-written CSB into the
		// newly-acquired second 1M bank right away (clearing csbDirty so Main never
		// schedules a redundant flip or stop on a later frame).
		// On steady-state Lockstep 1M/1M frames where MirroredCSB was updated, defer
		// the 1M bank flip until Main stops active Z80 audio and pins Z80 BUSREQ via
		// DualCmdFlip1M.
		if ctx.mode == Mode2M {
			_ = mcd.SubReturnWordRAM()
		} else if (cmd.Flags & mcd.DualMainFlagLockstep) != 0 {
			if cmd.Cmd == mcd.DualCmdReturn1MStep {
				_ = mcd.SubReturnWordRAM()
				ctx.bank = mcd.SubWordRAMBank()
				if ctx.csbDirty {
					if updateErr == nil {
						if err := ctx.mirrorPendingCSBToActive1MBank(); err != nil {
							updateErr = err
						}
					}
					ctx.csbDirty = false
				}
			} else if !ctx.csbDirty || ctx.plan.MirroredCSBSize == 0 {
				_ = mcd.SubReturnWordRAM()
				ctx.bank = mcd.SubWordRAMBank()
			}
		}

		var st mcd.DualStatus
		if updateErr != nil {
			st.Status = mcd.DualStatusErr
		} else {
			st.Status = mcd.DualStatusOK
		}
		if ctx.wantModeChange {
			if ctx.requestedMode == Mode2M {
				st.Flags |= mcd.DualSubFlagWant2M
			} else {
				st.Flags |= mcd.DualSubFlagWant1M
			}
		}
		if ctx.csbDirty {
			st.Flags |= mcd.DualSubFlagCSBDirty
		}
		if ctx.hasAudioCue {
			st.Flags |= mcd.DualSubFlagAudioCue
			st.AudioCueCmd = ctx.audioCue.Cmd
			st.AudioCueArg = ctx.audioCue.Arg
		}
		if ctx.mode == Mode2M {
			st.Flags |= mcd.DualSubFlagIn2M
		}
		if mcd.SubWordRAMBank() != 0 {
			st.Flags |= mcd.DualSubFlagBank1
		}
		st.TileStageUsed = ctx.tileStageUsed
		st.MirroredCSBLen = ctx.mirroredCSBLen
		st.FrameSeqAck = cmd.FrameSeq

		mcd.DualSubSignalDone(seq, st)
	}
}

// RunSub executes app on the 12.5 MHz Sega CD Sub-68K in 512 KB PRG-RAM,
// writing FrameState F directly into the active Sub Word RAM bank ($0C0000 in 1M, $080000 in 2M).
// Lowered directly by chibitenc into runSubHW with exact 68000 sizeof(F).
//
//go:noinline
func RunSub[F any](app SubApp[F], cfg Config) error {
	_, _ = app, cfg
	_ = runSubHW
	panic("segacd.RunSub must be lowered by chibitenc")
}

// Run is only valid on desktop/headless targets (use RunSub on Sega CD Sub-68K).
func Run[F any](sub SubApp[F], main MainApp[F], cfg Config) error {
	_, _, _ = sub, main, cfg
	return ErrNotSupported
}

// RunMain is only valid on Sega CD Main-68K targets (use RunSub on Sega CD Sub-68K).
func RunMain[F any](main MainApp[F], cfg Config) error {
	_, _ = main, cfg
	return ErrNotSupported
}
