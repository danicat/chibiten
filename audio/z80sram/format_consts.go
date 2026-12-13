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

package z80sram

// Z80 private 8 KB SRAM layout ($0000..$1FFF):
//
//	$0000..$003F  Reset / RST / IM1 vectors (64 B)
//	$0040..$0BFF  Z80 driver code + rodata + data + BSS (<= 3,008 B, target ~2.0-2.5 KB)
//	$0C00..$1DFF  Resident song/patch/SFX bank SRAM (4,608 B = 4.5 KB)
//	$1E00..$1EFF  Z80 stack (256 B, grows down from $1F00)
//	$1F00..$1FFF  68K <-> Z80 shared mailbox (256 B)
//
// NOTE: BankBase may be lowered (e.g. $0B00 = 4,864 B or $0A00 = 5,120 B) as long as
// linked driver bssEnd <= BankBase. We verify bssEnd <= BankBase in unit tests.
const (
	BankBase    uint16 = 0x0C00
	BankEnd     uint16 = 0x1E00
	MaxBankSize uint16 = BankEnd - BankBase // 4,608 bytes (4.5 KB)

	BankHeaderSize uint16 = 16
	FMPatchSize    uint16 = 32
	SongHeaderSize uint16 = 22
	SFXHeaderSize  uint16 = 6
	MaxSongs       uint8  = 32
	MaxSFX         uint8  = 32
	MaxPatches     uint8  = 64

	// Bank magic bytes ("Z8SR", version 1).
	BankMagic0  uint8 = 'Z'
	BankMagic1  uint8 = '8'
	BankMagic2  uint8 = 'S'
	BankMagic3  uint8 = 'R'
	BankVersion uint8 = 1
)

// Lock-free 68K <-> Z80 mailbox layout in hw/z80 shared window ($1F00..$1FFF).
const (
	MBHead      uint8 = 0x00 // 68K write index (0..7); writing wakes desktop worker
	MBTail      uint8 = 0x01 // Z80 read index (0..7)
	MBStatus    uint8 = 0x02 // Status bitmask published by Z80
	MBQueueBase uint8 = 0x10 // 8 slots x 2 bytes ($1F10..$1F1F): [cmd, arg]

	CmdInit     uint8 = 1
	CmdPlaySong uint8 = 2
	CmdStopSong uint8 = 3
	CmdPlaySFX  uint8 = 4
	CmdStopAll  uint8 = 5

	StatusReady       uint8 = 1 << 0
	StatusSongPlaying uint8 = 1 << 1
	StatusSFXPlaying  uint8 = 1 << 2
)

// Compact Z80-SRAM track bytecode opcodes.
const (
	// 0x00..0x5F: Note On (0..95 = C0..B7; on PSG Noise, bits 2..0 = noise mode).
	// 0x60..0x7F: Set sticky duration to (op - 0x60) + 1 ticks (1..32).
	OpDurShortBase uint8 = 0x60

	OpRest     uint8 = 0x80 // Key off, wait sticky duration
	OpTie      uint8 = 0x81 // Sustain active note, wait sticky duration
	OpDurLong  uint8 = 0x82 // <dur:u8> set sticky duration (1..255 ticks)
	OpPatch    uint8 = 0x83 // <patchID:u8> load 32-byte FM patch
	OpVol      uint8 = 0x84 // <atten:u8> FM 0..127, PSG 0..15
	OpPan      uint8 = 0x85 // <regB4:u8> FM stereo pan / AMS / PMS (0xC0=LR, 0x80=L, 0x40=R)
	OpDetune   uint8 = 0x86 // <delta:i8> fine pitch detune
	OpJump     uint8 = 0x87 // <off:u16 LE> jump / loop to BankBase+off
	OpCall     uint8 = 0x88 // <off:u16 LE> 1-level pattern subroutine call
	OpRet      uint8 = 0x89 // return from pattern subroutine
	OpPSGEnv   uint8 = 0x8A // <decay:u8> PSG auto-decay rate (0=off, 1..15 ticks/step)
	OpSweep    uint8 = 0x8B // <delta:i8> per-tick pitch sweep delta
	OpEndTrack uint8 = 0xFF // End track (key off; SFX restores stolen BGM channel)
)

// SFX header flag bits.
const (
	SFXFlagFM       uint8 = 1 << 0 // SFX has FM track (steals FM6 / slot 5)
	SFXFlagPSG      uint8 = 1 << 1 // SFX has PSG track (steals PSG2 / slot 8)
	SFXFlagPSGNoise uint8 = 1 << 2 // PSG SFX targets Noise (slot 9) instead of Tone 2 (slot 8)
)

// Channel slot indices (0..5 FM BGM, 6..9 PSG BGM, 10 FM SFX, 11 PSG SFX).
const (
	SlotFMCount  uint8 = 6
	SlotPSGBase  uint8 = 6
	SlotBGMCount uint8 = 10
	SlotSFXFM    uint8 = 10
	SlotSFXPSG   uint8 = 11
	SlotCount    uint8 = 12
)

// DefaultTimerBReload is the YM2612 Timer B reload value for ~60.0 Hz ticks
// on NTSC Mega Drive (7.670454 MHz / 2304 / (256 - 201) = 60.53 Hz).
const DefaultTimerBReload uint8 = 201
