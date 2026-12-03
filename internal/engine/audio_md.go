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

//go:build chibiten_md

package engine

import "github.com/danicat/chibiten/internal/hal/md"

// FlushAudioMD flushes staged PSG, YM2612 FM, raw audio, and XGM updates to Mega Drive hardware.
func FlushAudioMD() {
	if psgUsed {
		if audioState.silenceReq {
			md.SilencePSG()
			audioState.silenceReq = false
		}
		for ch := uint8(0); ch < 3; ch++ {
			if audioState.toneDirty[ch] {
				md.SetPSGTone(ch, audioState.tonePeriod[ch], audioState.toneAtten[ch])
				audioState.toneDirty[ch] = false
			}
		}
		if audioState.noiseModeDirty {
			md.SetPSGNoise(audioState.noiseMode, audioState.noiseAtten)
			markNoiseModeFlushed()
		} else if audioState.noiseAttenDirty {
			md.SetPSGAttenuation(3, audioState.noiseAtten)
			markNoiseAttenFlushed()
		}
	}

	if fmUsed && fmState.dirty {
		md.YM2612LockBus()
		if fmState.silenceReq {
			md.YM2612SilenceAll()
			fmState.silenceReq = false
		}
		if fmState.lfoDirty {
			md.YM2612SetLFO(fmState.lfoEnabled, fmState.lfoFreq)
			fmState.lfoDirty = false
		}
		if fmState.ch3SpecialDirty {
			md.YM2612SetCh3Mode(fmState.ch3Special)
			fmState.ch3SpecialDirty = false
		}
		for ch := uint8(0); ch < md.YM2612Channels; ch++ {
			c := &fmState.ch[ch]
			if c.patchDirty {
				md.YM2612LoadPatch(ch, &c.patch)
				c.patchDirty = false
				c.panDirty = false
			} else if c.panDirty {
				md.YM2612SetPan(ch, c.patch.PAN)
				c.panDirty = false
			}
			if c.keyOffReq {
				md.YM2612KeyOff(ch)
				c.keyOffReq = false
			}
			if c.freqDirty {
				md.YM2612SetFreq(ch, c.block, c.fnum)
				c.freqDirty = false
			}
			if ch == 2 && fmState.ch3OpFreqDirtyMask != 0 {
				mask := fmState.ch3OpFreqDirtyMask
				for op := uint8(0); op < md.YM2612Operators && mask != 0; op++ {
					if (mask & 1) != 0 {
						md.YM2612SetCh3OpFreq(op, fmState.ch3OpBlock[op], fmState.ch3OpFnum[op])
					}
					mask >>= 1
				}
				fmState.ch3OpFreqDirtyMask = 0
			}
			if c.tlDirtyMask != 0 {
				tlMask := c.tlDirtyMask
				for op := uint8(0); op < md.YM2612Operators && tlMask != 0; op++ {
					if (tlMask & 1) != 0 {
						md.YM2612SetOpTL(ch, op, c.carrierTL[op])
					}
					tlMask >>= 1
				}
				c.tlDirtyMask = 0
			}
			if c.keyOnReq {
				md.YM2612KeyOn(ch)
				c.keyOnReq = false
				c.keyMaskDirty = false
			} else if c.keyMaskDirty {
				md.YM2612KeyMask(ch, c.keyMask)
				c.keyMaskDirty = false
			}
		}
		md.YM2612UnlockBus()
		fmState.dirty = false
	}

	if rawAudioUsed {
		flushRawAudioMD()
	}

	if xgmActive {
		md.XGMVIntProcess()
	}
}
