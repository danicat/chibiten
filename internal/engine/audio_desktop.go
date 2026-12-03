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

//go:build !chibiten_md

package engine

import (
	"sync"

	"github.com/danicat/chibiten/internal/hal/md"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

// SyncAudioDesktop flushes staged PSG state into the desktop Ebitengine PSG synth.
func SyncAudioDesktop(psg *ebitenhost.PSGSynth) {
	if psg == nil {
		return
	}
	if audioState.silenceReq {
		psg.Silence()
		audioState.silenceReq = false
	}
	for ch := uint8(0); ch < 3; ch++ {
		if audioState.toneDirty[ch] {
			psg.SetTone(ch, audioState.tonePeriod[ch], audioState.toneAtten[ch])
			audioState.toneDirty[ch] = false
		}
	}
	if audioState.noiseModeDirty {
		psg.SetNoise(audioState.noiseMode, audioState.noiseAtten)
		markNoiseModeFlushed()
	} else if audioState.noiseAttenDirty {
		psg.SetNoiseAttenuation(audioState.noiseAtten)
		markNoiseAttenFlushed()
	}
}

func mdPatchToHost(p md.FMPatch) ebitenhost.YMPatch {
	var out ebitenhost.YMPatch
	out.ALG = p.ALG
	out.FB = p.FB
	out.PAN = p.PAN
	for i := 0; i < md.YM2612Operators; i++ {
		o := p.Ops[i]
		out.Ops[i] = ebitenhost.YMOperator{
			DT:  o.DT,
			MUL: o.MUL,
			TL:  o.TL,
			RS:  o.RS,
			AR:  o.AR,
			AM:  o.AM,
			D1R: o.D1R,
			D2R: o.D2R,
			D1L: o.D1L,
			RR:  o.RR,
			SSG: o.SSG,
		}
	}
	return out
}

var (
	desktopCoprocMu        sync.RWMutex
	desktopCoprocTick      func()
	desktopCoprocNextEvent func(maxCycles uint32) uint32
	desktopCoprocStep      func(cycles uint32)

	desktopRawAudioMu sync.Mutex
)

// RegisterDesktopCoprocTick installs the 60 Hz frame clock hook for desktop/WASM coprocessor routines.
func RegisterDesktopCoprocTick(fn func()) {
	desktopCoprocMu.Lock()
	desktopCoprocTick = fn
	desktopCoprocNextEvent = nil
	desktopCoprocStep = nil
	desktopCoprocMu.Unlock()
}

// RegisterDesktopCoprocSubFrame installs sample-accurate sub-frame YM2612 clock hooks for
// desktop/WASM coprocessor routines so AudioMixer interleaves timer overflows with synthesis.
func RegisterDesktopCoprocSubFrame(nextEventFn func(maxCycles uint32) uint32, stepCyclesFn func(cycles uint32)) {
	desktopCoprocMu.Lock()
	desktopCoprocNextEvent = nextEventFn
	desktopCoprocStep = stepCyclesFn
	desktopCoprocMu.Unlock()
}

// DesktopWriteYM2612Reg safely queues a raw YM2612 register write from the desktop/WASM
// coprocessor goroutine without racing against AudioMixer flushes.
func DesktopWriteYM2612Reg(part, regAddr, val uint8) {
	desktopRawAudioMu.Lock()
	WriteYM2612Reg(part, regAddr, val)
	desktopRawAudioMu.Unlock()
}

// DesktopWritePSGRaw safely queues a raw PSG port write from the desktop/WASM
// coprocessor goroutine without racing against AudioMixer flushes.
func DesktopWritePSGRaw(val uint8) {
	desktopRawAudioMu.Lock()
	WritePSGRaw(val)
	desktopRawAudioMu.Unlock()
}

func flushRawAudioDesktop(psg *ebitenhost.PSGSynth, ym *ebitenhost.YM2612Synth) {
	desktopRawAudioMu.Lock()
	syncRawAudioDesktop(psg, ym)
	desktopRawAudioMu.Unlock()
}

// SyncYM2612Desktop flushes staged FM and raw audio updates into the desktop synths.
// When ym is bound to an AudioMixer and a sub-frame coprocessor is registered, coprocessor
// timer stepping is armed on the mixer so YM2612 Timer A/B overflows interleave at exact
// sample boundaries during AudioMixer.StepFrame / RenderPCM16 instead of batching at frame start.
func SyncYM2612Desktop(ym *ebitenhost.YM2612Synth, psg *ebitenhost.PSGSynth) {
	desktopCoprocMu.RLock()
	frameTick := desktopCoprocTick
	nextEvent := desktopCoprocNextEvent
	stepCycles := desktopCoprocStep
	desktopCoprocMu.RUnlock()

	var mixer *ebitenhost.AudioMixer
	if ym != nil {
		mixer = ym.AttachedMixer()
	}

	if ym != nil && fmState.dirty {
		if fmState.silenceReq {
			ym.Silence()
			fmState.silenceReq = false
		}
		if fmState.lfoDirty {
			ym.SetLFO(fmState.lfoEnabled, fmState.lfoFreq)
			fmState.lfoDirty = false
		}
		if fmState.ch3SpecialDirty {
			ym.SetCh3Mode(fmState.ch3Special)
			fmState.ch3SpecialDirty = false
		}
		for ch := uint8(0); ch < md.YM2612Channels; ch++ {
			c := &fmState.ch[ch]
			if c.patchDirty {
				ym.SetPatch(ch, mdPatchToHost(c.patch))
				c.patchDirty = false
				c.panDirty = false
			} else if c.panDirty {
				ym.SetPan(ch, c.patch.PAN)
				c.panDirty = false
			}
			if c.keyOffReq {
				ym.KeyOff(ch)
				c.keyOffReq = false
			}
			if c.freqDirty {
				ym.SetFreq(ch, c.block, c.fnum)
				c.freqDirty = false
			}
			if ch == 2 && fmState.ch3OpFreqDirtyMask != 0 {
				mask := fmState.ch3OpFreqDirtyMask
				for op := uint8(0); op < md.YM2612Operators && mask != 0; op++ {
					if (mask & 1) != 0 {
						ym.SetCh3OpFreq(op, fmState.ch3OpBlock[op], fmState.ch3OpFnum[op])
					}
					mask >>= 1
				}
				fmState.ch3OpFreqDirtyMask = 0
			}
			if c.tlDirtyMask != 0 {
				for op := uint8(0); op < md.YM2612Operators; op++ {
					if (c.tlDirtyMask & (1 << op)) != 0 {
						ym.SetOpTL(ch, op, c.carrierTL[op])
					}
				}
				c.tlDirtyMask = 0
			}
			if c.keyOnReq {
				ym.KeyOn(ch)
				c.keyOnReq = false
				c.keyMaskDirty = false
			} else if c.keyMaskDirty {
				ym.KeyMask(ch, c.keyMask)
				c.keyMaskDirty = false
			}
		}
		fmState.dirty = false
	}

	if mixer != nil && stepCycles != nil {
		// Flush immediate raw writes staged during Update() (e.g. z80.Send / PutByte doorbell)
		// before sub-frame synthesis begins at sample 0.
		flushRawAudioDesktop(psg, ym)
		mixer.ArmSubFrameCoproc(ebitenhost.SubFrameCoproc{
			NextEventCycles: nextEvent,
			StepCycles: func(cycles uint32, sym *ebitenhost.YM2612Synth, spsg *ebitenhost.PSGSynth) {
				stepCycles(cycles)
				flushRawAudioDesktop(spsg, sym)
			},
		})
		return
	}

	if frameTick != nil {
		frameTick()
	}
	flushRawAudioDesktop(psg, ym)
}
