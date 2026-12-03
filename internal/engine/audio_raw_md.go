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

const rawAudioQueueCap = 320

func flushRawAudioMD() {
	n := rawAudioQueueLen
	if n == 0 {
		return
	}
	ymLocked := false
	for i := uint16(0); i < n; i++ {
		op := &rawAudioQueue[i]
		switch op.kind {
		case rawAudioOpYM2612:
			if !ymLocked {
				md.YM2612LockBus()
				ymLocked = true
			}
			md.YM2612WritePart(op.part, op.regAddr, op.val)
		case rawAudioOpPSGRaw:
			md.PSGWriteRaw(op.val)
		case rawAudioOpDACEnable:
			if !ymLocked {
				md.YM2612LockBus()
				ymLocked = true
			}
			md.YM2612SetDACEnable(op.val != 0)
		case rawAudioOpDACSample:
			if !ymLocked {
				md.YM2612LockBus()
				ymLocked = true
			}
			md.YM2612WriteDAC(op.val)
		}
	}
	if ymLocked {
		md.YM2612UnlockBus()
	}
	rawAudioQueueLen = 0
}

func z80LoadDriverPlatform(program string) {
	md.Z80LoadDriverString(program)
}

func z80WriteRAMPlatform(offset uint16, val uint8) {
	md.Z80WriteRAM(offset, val)
}

func z80ReadRAMPlatform(offset uint16) uint8 {
	return md.Z80ReadRAM(offset)
}

func resetRawAudioPlatform() {}
