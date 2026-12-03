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

package engine

import "github.com/danicat/chibiten/internal/hal/md"

const (
	rawAudioOpYM2612    uint8 = 1
	rawAudioOpPSGRaw    uint8 = 2
	rawAudioOpDACEnable uint8 = 3
	rawAudioOpDACSample uint8 = 4
)

type rawAudioOp struct {
	kind    uint8
	part    uint8
	regAddr uint8
	val     uint8
}

var (
	rawAudioQueue    [rawAudioQueueCap]rawAudioOp
	rawAudioQueueLen uint16
	rawAudioUsed     bool
)

func pushRawAudioOp(op rawAudioOp) {
	if rawAudioQueueLen >= rawAudioQueueCap {
		panic("github.com/danicat/chibiten/audio: raw audio queue overflow")
	}
	rawAudioQueue[rawAudioQueueLen] = op
	rawAudioQueueLen++
}

// WriteYM2612Reg queues a raw register write to YM2612 Part 1 (part=0) or Part 2 (part=1).
func WriteYM2612Reg(part uint8, regAddr uint8, val uint8) {
	rawAudioUsed = true
	if part > 1 {
		panic("github.com/danicat/chibiten/audio: YM2612 part must be 0 or 1")
	}
	pushRawAudioOp(rawAudioOp{
		kind:    rawAudioOpYM2612,
		part:    part,
		regAddr: regAddr,
		val:     val,
	})
}

// WritePSGRaw queues a raw control or data byte write to the SN76489 PSG port.
func WritePSGRaw(b uint8) {
	rawAudioUsed = true
	pushRawAudioOp(rawAudioOp{
		kind: rawAudioOpPSGRaw,
		val:  b,
	})
}

// SetYM2612DAC enables or disables YM2612 Channel 6 DAC mode (register 0x2B).
func SetYM2612DAC(enabled bool) {
	rawAudioUsed = true
	var val uint8
	if enabled {
		val = 0x80
	}
	pushRawAudioOp(rawAudioOp{
		kind:    rawAudioOpDACEnable,
		regAddr: 0x2B,
		val:     val,
	})
}

// WriteYM2612DAC queues an unsigned 8-bit PCM sample write to YM2612 Channel 6 DAC (register 0x2A).
func WriteYM2612DAC(sample uint8) {
	rawAudioUsed = true
	pushRawAudioOp(rawAudioOp{
		kind:    rawAudioOpDACSample,
		regAddr: 0x2A,
		val:     sample,
	})
}

// LoadZ80Driver uploads a custom Z80 sound driver image (1..8192 bytes) to Z80 RAM.
func LoadZ80Driver(program string) {
	rawAudioUsed = true
	n := uint32(len(program))
	if n == 0 || n > md.Z80RAMSize {
		panic("github.com/danicat/chibiten/audio: Z80 driver length must be 1..8192")
	}
	z80LoadDriverPlatform(program)
}

// Z80WriteRAM writes one byte to Z80 RAM at offset (0..8191).
func Z80WriteRAM(offset uint16, val uint8) {
	rawAudioUsed = true
	if uint32(offset) >= md.Z80RAMSize {
		panic("github.com/danicat/chibiten/audio: Z80 RAM offset out of range")
	}
	z80WriteRAMPlatform(offset, val)
}

// Z80ReadRAM reads one byte from Z80 RAM at offset (0..8191).
func Z80ReadRAM(offset uint16) uint8 {
	rawAudioUsed = true
	if uint32(offset) >= md.Z80RAMSize {
		panic("github.com/danicat/chibiten/audio: Z80 RAM offset out of range")
	}
	return z80ReadRAMPlatform(offset)
}

// RawAudioQueueLen returns the number of queued raw audio operations pending flush.
func RawAudioQueueLen() uint16 {
	return rawAudioQueueLen
}

// ResetRawAudioState clears pending raw audio operations and platform Z80 state.
func ResetRawAudioState() {
	if !rawAudioUsed {
		return
	}
	rawAudioQueue = [rawAudioQueueCap]rawAudioOp{}
	rawAudioQueueLen = 0
	resetRawAudioPlatform()
	rawAudioUsed = false
}
