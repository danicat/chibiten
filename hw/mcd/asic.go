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

// Graphics ASIC register addresses and control flags.
const (
	SubRegASICStamp   = halmcd.SubRegASICStamp
	SubRegASICMapBase = halmcd.SubRegASICMapBase
	SubRegASICVCell   = halmcd.SubRegASICVCell
	SubRegASICImgBase = halmcd.SubRegASICImgBase
	SubRegASICOffset  = halmcd.SubRegASICOffset
	SubRegASICHDot    = halmcd.SubRegASICHDot
	SubRegASICVDot    = halmcd.SubRegASICVDot
	SubRegASICTrace   = halmcd.SubRegASICTrace

	ASICFlagBusy     = halmcd.ASICFlagBusy
	ASICFlagMapLarge = halmcd.ASICFlagMapLarge
	ASICFlagStamp32  = halmcd.ASICFlagStamp32
	ASICFlagRepeat   = halmcd.ASICFlagRepeat
)

// ASICParams and ASICTraceEntry configure Sega CD stamp/rotation/scaling renders.
type (
	ASICParams     = halmcd.ASICParams
	ASICTraceEntry = halmcd.ASICTraceEntry
)

// EncodeASICStampReg builds the SubRegASICStamp control word from params.
func EncodeASICStampReg(p ASICParams) uint16 { return halmcd.EncodeASICStampReg(p) }

// ASICAddrToReg converts a Word RAM byte offset into the ASIC register address format (offset / 4).
func ASICAddrToReg(wordRAMOffset uint32) uint16 { return halmcd.ASICAddrToReg(wordRAMOffset) }

// EncodeASICTraceEntry encodes one 8-byte big-endian ASIC trace table entry into dst at offset.
func EncodeASICTraceEntry(dst []byte, offset uint32, e ASICTraceEntry) error {
	return halmcd.EncodeASICTraceEntry(dst, offset, e)
}

// EncodeASICTraceIdentity fills an identity (1:1 scale, 0 rotation) ASIC trace table in dst.
func EncodeASICTraceIdentity(dst []byte, offset uint32, lines uint16, startX, startY int16) error {
	return halmcd.EncodeASICTraceIdentity(dst, offset, lines, startX, startY)
}

// BuildASICIPCCommand packs params into a CmdASICRender IPCCommand packet.
func BuildASICIPCCommand(params ASICParams) IPCCommand { return halmcd.BuildASICIPCCommand(params) }

// RunASIC hands Word RAM to Sub-CPU, runs the Graphics ASIC render, and waits for Word RAM return.
func RunASIC(params ASICParams) error { return halmcd.RunASIC(params) }

// SubASICStart programs the Graphics ASIC registers and starts rendering (Sub-CPU only).
func SubASICStart(params ASICParams) error { return halmcd.SubASICStart(params) }

// SubASICBusy reports whether the Graphics ASIC is currently rendering (Sub-CPU only).
func SubASICBusy() bool { return halmcd.SubASICBusy() }

// SubASICWait blocks until the Graphics ASIC completes rendering (Sub-CPU only).
func SubASICWait() error { return halmcd.SubASICWait() }
