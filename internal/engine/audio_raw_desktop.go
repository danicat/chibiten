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
	"github.com/danicat/chibiten/internal/hal/md"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

const rawAudioQueueCap = 2048

var desktopZ80RAM [md.Z80RAMSize]byte

func syncRawAudioDesktop(psg *ebitenhost.PSGSynth, ym *ebitenhost.YM2612Synth) {
	n := rawAudioQueueLen
	if n == 0 {
		return
	}
	for i := uint16(0); i < n; i++ {
		op := &rawAudioQueue[i]
		switch op.kind {
		case rawAudioOpYM2612:
			if ym != nil {
				ym.WriteReg(op.part, op.regAddr, op.val)
			}
		case rawAudioOpPSGRaw:
			if psg != nil {
				if err := psg.WriteByte(op.val); err != nil {
					panic(err)
				}
			}
		case rawAudioOpDACEnable:
			if ym != nil {
				ym.WriteReg(0, 0x2B, op.val)
			}
		case rawAudioOpDACSample:
			if ym != nil {
				ym.WriteReg(0, 0x2A, op.val)
			}
		}
	}
	rawAudioQueueLen = 0
}

func z80LoadDriverPlatform(program string) {
	desktopZ80RAM = [md.Z80RAMSize]byte{}
	copy(desktopZ80RAM[:], program)
}

func z80WriteRAMPlatform(offset uint16, val uint8) {
	desktopZ80RAM[offset] = val
}

func z80ReadRAMPlatform(offset uint16) uint8 {
	return desktopZ80RAM[offset]
}

func resetRawAudioPlatform() {
	desktopZ80RAM = [md.Z80RAMSize]byte{}
}
