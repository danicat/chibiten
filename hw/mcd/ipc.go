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

package mcd

import halmcd "github.com/danicat/chibiten/internal/hal/mcd"

// Canonical Gate Array COMM IPC protocol constants.
const (
	IPCFlagIdle    = halmcd.IPCFlagIdle
	IPCFlagBusy    = halmcd.IPCFlagBusy
	IPCSeqMin      = halmcd.IPCSeqMin
	IPCSeqMax      = halmcd.IPCSeqMax
	IPCAsyncSeqMin = halmcd.IPCAsyncSeqMin

	CmdPing             = halmcd.CmdPing
	CmdWordRAMMode      = halmcd.CmdWordRAMMode
	CmdWordRAMSwap      = halmcd.CmdWordRAMSwap
	CmdCDPlay           = halmcd.CmdCDPlay
	CmdCDStop           = halmcd.CmdCDStop
	CmdCDPause          = halmcd.CmdCDPause
	CmdCDFade           = halmcd.CmdCDFade
	CmdReadSectors      = halmcd.CmdReadSectors
	CmdFindFile         = halmcd.CmdFindFile
	CmdStreamPRGStart   = halmcd.CmdStreamPRGStart
	CmdStreamPRGPoll    = halmcd.CmdStreamPRGPoll
	CmdCopyPRGToWordRAM = halmcd.CmdCopyPRGToWordRAM
	CmdBURAMRead        = halmcd.CmdBURAMRead
	CmdBURAMWrite       = halmcd.CmdBURAMWrite
	CmdPCMUpload        = halmcd.CmdPCMUpload
	CmdPCMPlay          = halmcd.CmdPCMPlay
	CmdPCMStop          = halmcd.CmdPCMStop
	CmdPCMLoadDisc      = halmcd.CmdPCMLoadDisc
	CmdASICRender       = halmcd.CmdASICRender

	IPCStatusOK       = halmcd.IPCStatusOK
	IPCStatusNotFound = halmcd.IPCStatusNotFound
	IPCStatusErr      = halmcd.IPCStatusErr
	IPCPingMagic      = halmcd.IPCPingMagic
)

// IPC and disc transfer packet types.
type (
	IPCCommand      = halmcd.IPCCommand
	IPCResponse     = halmcd.IPCResponse
	ISOFileInfo     = halmcd.ISOFileInfo
	CDSectorRequest = halmcd.CDSectorRequest
	StreamStatus    = halmcd.StreamStatus
)

// Background PRG-RAM CD stream status values.
const (
	StreamIdle   = halmcd.StreamIdle
	StreamActive = halmcd.StreamActive
	StreamDone   = halmcd.StreamDone
)

// SendIPCCommand executes one lockstep Main->Sub Gate Array COMM command.
func SendIPCCommand(cmd IPCCommand) (IPCResponse, error) { return halmcd.SendIPCCommand(cmd) }

// SendIPCWithWordRAM hands Word RAM to Sub-CPU, executes cmd, and waits for Word RAM return.
func SendIPCWithWordRAM(cmd IPCCommand) (IPCResponse, error) { return halmcd.SendIPCWithWordRAM(cmd) }

// Ping verifies the Sub-CPU SP driver is alive (returns IPCPingMagic = 0x4344).
func Ping() (uint16, error) { return halmcd.Ping() }

// PlayCDDATrack starts CD-DA playback of track (1..99), optionally looping.
func PlayCDDATrack(track uint8, loop bool) error { return halmcd.PlayCDDATrack(track, loop) }

// StopCDDA stops active CD-DA audio playback.
func StopCDDA() error { return halmcd.StopCDDA() }

// PauseCDDA pauses (paused=true) or resumes (paused=false) CD-DA audio playback.
func PauseCDDA(paused bool) error { return halmcd.PauseCDDA(paused) }

// FadeCDDA sets or fades CD-DA audio volume via Sub-CPU _CDBIOS (FDRSET when rate==0, FDRCHG when rate>0).
func FadeCDDA(level, rate uint16) error { return halmcd.FadeCDDA(level, rate) }

// FindISOFile looks up an ISO-9660 8.3 filename in the disc root directory.
func FindISOFile(name string) (ISOFileInfo, error) { return halmcd.FindISOFile(name) }

// ReadCDSector reads ISO-9660 sectors into Word RAM and optionally copies bytes into dst.
func ReadCDSector(req CDSectorRequest, dst []byte) error { return halmcd.ReadCDSector(req, dst) }

// StartStreamPRG starts a non-blocking background CD-ROM stream into Sub-CPU PRG-RAM ($010000..$07FFFF).
func StartStreamPRG(lba uint32, sectors uint16, prgDestAddr uint32) error {
	return halmcd.StartStreamPRG(lba, sectors, prgDestAddr)
}

// PollStreamPRG queries the Sub-CPU background PRG-RAM CD stream status and remaining sectors.
func PollStreamPRG() (StreamStatus, uint16, error) {
	return halmcd.PollStreamPRG()
}

// CopyPRGToWordRAM copies byteLen bytes from Sub-CPU PRG-RAM into 2M Word RAM at wordRAMOff.
func CopyPRGToWordRAM(prgSrc uint32, wordRAMOff uint32, byteLen uint32) error {
	return halmcd.CopyPRGToWordRAM(prgSrc, wordRAMOff, byteLen)
}

// ReadBURAM reads bytes from Sega CD internal 8 KB Backup RAM via Sub-CPU _BURAM.
func ReadBURAM(offset, length uint16, wordRAMOffset uint32, dst []byte) error {
	return halmcd.ReadBURAM(offset, length, wordRAMOffset, dst)
}

// WriteBURAM writes bytes into Sega CD internal 8 KB Backup RAM via Sub-CPU _BURAM.
func WriteBURAM(offset uint16, wordRAMOffset uint32, src []byte) error {
	return halmcd.WriteBURAM(offset, wordRAMOffset, src)
}

// PackFilename12 encodes up to 12 uppercase ASCII bytes into six COMCMD words.
func PackFilename12(name string) [6]uint16 { return halmcd.PackFilename12(name) }

// UnpackFilename12 decodes six COMCMD words into a 12-byte filename buffer.
func UnpackFilename12(words [6]uint16) [12]byte { return halmcd.UnpackFilename12(words) }
