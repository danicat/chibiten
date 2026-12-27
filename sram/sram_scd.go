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

//go:build chibiten_md && chibiten_scd && !chibiten_scd_sub

package sram

import (
	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
	"github.com/danicat/chibiten/internal/hal/reg"
)

// Staging offset near the top of 2M Word RAM for _BURAM transfers so they never
// overwrite the Main-CPU game binary loaded at Word RAM offset 0.
const scdBURAMStageOffset uint32 = halmcd.WordRAM2MSize - halmcd.BackupRAMSize

type sramError string

func (e sramError) Error() string { return string(e) }

const errOutOfBounds sramError = "sram: offset and length out of bounds"

// Size returns the Sega CD internal Backup RAM usable capacity in bytes (8000 = 125 * 64B _BURAM blocks).
func Size() uint32 {
	return halmcd.BackupRAMUsableSize
}

// Read copies len(dst) bytes from Sega CD internal Backup RAM starting at offset.
func Read(offset uint32, dst []byte) error {
	n := uint32(len(dst))
	if n == 0 {
		return nil
	}
	if offset > halmcd.BackupRAMUsableSize || n > halmcd.BackupRAMUsableSize-offset {
		return errOutOfBounds
	}
	return halmcd.ReadBURAM(uint16(offset), uint16(n), scdBURAMStageOffset, dst)
}

// Write copies src into Sega CD internal Backup RAM starting at offset.
func Write(offset uint32, src []byte) error {
	n := uint32(len(src))
	if n == 0 {
		return nil
	}
	if offset > halmcd.BackupRAMUsableSize || n > halmcd.BackupRAMUsableSize-offset {
		return errOutOfBounds
	}
	return halmcd.WriteBURAM(uint16(offset), scdBURAMStageOffset, src)
}

// Clear zeroes all 8000 usable bytes (125 _BURAM blocks) of Sega CD internal Backup RAM
// in a single _BURAM write via the 8 KB Word RAM staging window (0 bytes of Main WRAM).
func Clear() error {
	if err := halmcd.WaitWordRAMMain(); err != nil {
		return err
	}
	base := halmcd.WordRAM2MAddrMain(scdBURAMStageOffset)
	for i := uint32(0); i < halmcd.BackupRAMUsableSize; i += 4 {
		reg.Write32(base+i, 0)
	}
	var cmd halmcd.IPCCommand
	cmd.Cmd = halmcd.CmdBURAMWrite
	cmd.Args[0] = 0
	cmd.Args[1] = uint16(halmcd.BackupRAMUsableSize)
	cmd.Args[2] = uint16(scdBURAMStageOffset >> 16)
	cmd.Args[3] = uint16(scdBURAMStageOffset & 0xFFFF)

	resp, err := halmcd.SendIPCWithWordRAM(cmd)
	if err != nil {
		return err
	}
	if resp.Status != halmcd.IPCStatusOK {
		return halmcd.ErrIPCCommandFailed
	}
	return nil
}

// Commit is a no-op on Sega CD hardware because Write commits directly via _BURAM.
func Commit() error {
	return nil
}
