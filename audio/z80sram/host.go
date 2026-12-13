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

package z80sram

import "github.com/danicat/chibiten/hw/z80"

func validateBankHeader(songBank string) {
	n := len(songBank)
	if n < int(BankHeaderSize) || n > int(MaxBankSize) {
		panic("audio/z80sram: song bank size out of Z80 SRAM budget")
	}
	if songBank[0] != BankMagic0 || songBank[1] != BankMagic1 ||
		songBank[2] != BankMagic2 || songBank[3] != BankMagic3 {
		panic("audio/z80sram: invalid Z8SR song bank magic")
	}
	if songBank[4] != BankVersion {
		panic("audio/z80sram: unsupported Z8SR song bank version")
	}
}

func sendCmd(cmd, arg uint8) bool {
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
		return false
	}
	slot := MBQueueBase + (head << 1)
	z80.PutByte(slot+0, cmd)
	z80.PutByte(slot+1, arg)
	z80.PutByte(MBHead, next)
	return true
}

func waitIdle() bool {
	for w := uint16(0); w < 8192; w++ {
		st := z80.GetByte(MBStatus)
		if (st & (StatusSongPlaying | StatusSFXPlaying)) == 0 {
			return true
		}
	}
	return false
}

// Start launches the Z80-SRAM-resident YM2612+PSG driver on the Z80 coprocessor,
// copies songBank into Z80 private SRAM ($0C00..$1DFF), and initializes the bank.
// It uses zero 68K bank window reads, zero Word RAM contention, and zero CD laser.
func Start(songBank string) {
	validateBankHeader(songBank)
	z80.Launch(MainLoop)
	uploadBank(songBank)
	if !sendCmd(CmdInit, 0) {
		panic("audio/z80sram: Start failed to enqueue CmdInit (Z80 mailbox full)")
	}
}

// LoadBank stops active playback, replaces the Z80-SRAM-resident song bank with
// songBank, and re-initializes the bank directory.
func LoadBank(songBank string) {
	validateBankHeader(songBank)
	if !sendCmd(CmdStopAll, 0) {
		panic("audio/z80sram: LoadBank failed to enqueue CmdStopAll (Z80 mailbox full)")
	}
	if !waitIdle() {
		panic("audio/z80sram: LoadBank timed out waiting for Z80 driver idle")
	}
	uploadBank(songBank)
	if !sendCmd(CmdInit, 0) {
		panic("audio/z80sram: LoadBank failed to enqueue CmdInit (Z80 mailbox full)")
	}
}

// PlaySong starts or restarts BGM song songID from the loaded Z80 SRAM bank.
func PlaySong(songID uint8) {
	sendCmd(CmdPlaySong, songID)
}

// StopSong silences active BGM channels while letting in-flight SFX finish.
func StopSong() {
	sendCmd(CmdStopSong, 0)
}

// PlaySFX triggers an SFX cue from the loaded Z80 SRAM bank with priority stealing.
func PlaySFX(sfxID uint8) {
	sendCmd(CmdPlaySFX, sfxID)
}

// Stop halts the Z80 coprocessor cleanly.
func Stop() {
	z80.Stop()
}

// PlayingSong reports whether a BGM song is currently active in the driver.
func PlayingSong() bool {
	return (z80.GetByte(MBStatus) & StatusSongPlaying) != 0
}
