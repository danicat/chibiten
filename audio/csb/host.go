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

//go:build !chibiten_z80

package csb

import "github.com/danicat/chibiten/hw/z80"

// sendCmd pushes a 4-byte command tuple into the 8-entry lock-free 68K<->Z80
// mailbox ring queue (0x1F10..0x1F2F) and bumps MBHead (0x1F00).
// It never spins waiting for Z80 ack; it only performs a bounded wait if all 7
// queue slots are currently full.
func sendCmd(cmd, arg0, arg1, arg2 uint8) {
	head := z80.GetByte(MBHead) & 7
	next := (head + 1) & 7
	ready := false
	for w := uint16(0); w < 4096; w++ {
		if next != (z80.GetByte(MBTail) & 7) {
			ready = true
			break
		}
	}
	if !ready {
		// Drop the new command rather than wrapping MBHead == MBTail and discarding
		// all 7 queued commands while overwriting an unread slot.
		return
	}
	slot := MBQueueBase + (head << 2)
	z80.PutByte(slot+0, cmd)
	z80.PutByte(slot+1, arg0)
	z80.PutByte(slot+2, arg1)
	z80.PutByte(slot+3, arg2)
	z80.PutByte(MBHead, next)
}

func waitMailboxDrained() {
	head := z80.GetByte(MBHead) & 7
	for w := uint16(0); w < 4096; w++ {
		if (z80.GetByte(MBTail) & 7) == head {
			return
		}
	}
}

func validateBankHeader(bank string) {
	if len(bank) < HeaderSize {
		panic("audio/csb: bank shorter than 32-byte CSB1 header")
	}
	if bank[0] != Magic0 || bank[1] != Magic1 || bank[2] != Magic2 || bank[3] != Magic3 {
		panic("audio/csb: invalid CSB1 bank magic")
	}
}

// Start boots the CSB Z80 sound driver on the audio coprocessor and binds bank.
func Start(bank string) {
	z80.Launch(MainLoop)
	z80.BindData(bank)
	sendCmd(CmdInit, 0, 0, 0)
}

// SwapBank cleanly stops active BGM and SFX, binds a new CSB sound bank (such as a
// CD-streamed multi-act soundtrack staged in Word RAM), and re-initializes
// the running sound driver without restarting the Z80 coprocessor.
func SwapBank(bank string) {
	validateBankHeader(bank)
	StopAll()
	waitMailboxDrained()
	z80.BindData(bank)
	sendCmd(CmdInit, 0, 0, 0)
	waitMailboxDrained()
}

// Stop halts the CSB sound driver cleanly.
func Stop() {
	z80.Stop()
}

// PlayBGM starts or restarts BGM song id.
func PlayBGM(id uint8) {
	sendCmd(CmdPlayBGM, id, 0, 0)
}

// StopBGM silences active BGM channels while preserving in-flight SFX.
func StopBGM() {
	sendCmd(CmdStopBGM, 0, 0, 0)
}

// StopAll silences both active BGM and in-flight SFX channels.
func StopAll() {
	sendCmd(CmdStopBGM, 1, 0, 0)
}

// StopAllSync silences active BGM and SFX channels and waits for the Z80 sound
// driver to drain the command mailbox if it is initialized and ready.
// If the CSB driver has not been started, StopAllSync returns immediately.
func StopAllSync() {
	if (z80.GetByte(MBStatus) & StatusReady) == 0 {
		return
	}
	StopAll()
	waitMailboxDrained()
}

// FadeBGM smoothly attenuates active BGM channels to silence.
// speed=0 selects the default step divider (2 Timer A ticks per step);
// non-zero sets a custom Timer A divider.
func FadeBGM(speed uint8) {
	sendCmd(CmdFadeBGM, speed, 0, 0)
}

// PauseBGM silences BGM output while preserving the current playback position.
func PauseBGM() {
	sendCmd(CmdPauseBGM, 0, 0, 0)
}

// ResumeBGM restores FM/PSG voices and resumes paused BGM playback.
func ResumeBGM() {
	sendCmd(CmdResumeBGM, 0, 0, 0)
}

// SetBGMVolume sets global BGM attenuation (0 = full volume, 127 = silent).
func SetBGMVolume(atten uint8) {
	sendCmd(CmdSetBGMVolume, atten, 0, 0)
}

// PlaySFX triggers an atomic multi-channel SFX cue id with dynamic priority stealing.
func PlaySFX(id uint8) {
	sendCmd(CmdPlaySFX, id, 0, 0)
}

// PlayingBGM reports whether a BGM track is currently active in the sound driver.
func PlayingBGM() bool {
	return (z80.GetByte(MBStatus) & StatusBGMPlaying) != 0
}
