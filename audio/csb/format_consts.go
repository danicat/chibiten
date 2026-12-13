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

package csb

// Bank header layout constants (32-byte little-endian CSB1 header).
const (
	Magic0 byte = 'C'
	Magic1 byte = 'S'
	Magic2 byte = 'B'
	Magic3 byte = '1'

	HeaderSize     = 32
	FMPatchSize    = 32
	PSGPatchSize   = 8
	SongEntrySize  = 4
	SfxEntrySize   = 8
	SampleDescSize = 12

	FlagHasPCM  uint8 = 1 << 0
	FlagPAL     uint8 = 1 << 1
	FlagOPN8MHz uint8 = 1 << 2 // 8 MHz OPN pitch table (1:1 note numbering 0..95)

	ClockTimerB uint8 = 0
	Clock60Hz   uint8 = 1

	CodecPCM8  uint8 = 0
	CodecDPCM4 uint8 = 1

	ChannelCount = 10 // 0..5 FM1..6, 6..8 PSG1..3, 9 Noise/DAC
	FMChanCount  = 6
	PSGChanCount = 4

	MaxCallDepth = 2
	MaxPatterns  = 255

	// MinBPM and MaxBPM define the supported musical tempo range across desktop and Mega Drive hardware.
	// Tempos below bare YM2612 Timer B (~33 BPM at 24 PPQN) automatically use TickDiv prescaling.
	MinBPM = 20
	MaxBPM = 320
)

// Unified .csb bytecode opcodes shared across BGM and SFX tracks.
const (
	// 0x00..0x5F: Note 0..95 (C0..B7). Next tick waits sticky duration.
	OpNoteMax uint8 = 0x5F

	// 0x60..0x7F: Fast 1-byte rest (1..32 ticks).
	OpRestMin uint8 = 0x60
	OpRestMax uint8 = 0x7F

	// 0x80..0x8F: Fast 1-byte sticky duration (1..16 ticks).
	OpDurMin uint8 = 0x80
	OpDurMax uint8 = 0x8F

	OpDurExt      uint8 = 0x90 // + dur8 (1..255 ticks sticky duration)
	OpRestExt     uint8 = 0x91 // + dur8 (1..255 ticks rest)
	OpTieExt      uint8 = 0x92 // + dur8 (1..255 ticks sustain without re-key)
	OpKeyOff      uint8 = 0x93 // explicit key-off (0 ticks)
	OpSetPatch    uint8 = 0x94 // + patchID (uint8)
	OpSetVol      uint8 = 0x95 // + vol (0..127)
	OpSetPan      uint8 = 0x96 // + panByte (YM 0xB4 format: bits 7..6 LR, 5..4 AMS, 2..0 PMS)
	OpSlide       uint8 = 0x97 // + targetNote (0..95), dur (uint8), curve (0=lin, 1=exp, 2=hyper)
	OpDetune      uint8 = 0x98 // + detune (int8, 1/64-semitone units)
	OpVibrato     uint8 = 0x99 // + delay (uint8), rate (uint8), depth (int8)
	OpMacro       uint8 = 0x9A // + macroID (uint8; 0xFF = detach)
	OpOpWrite     uint8 = 0x9B // + opMask (bits 0..3), regBase (0x30..0x90), val (uint8)
	OpLFO         uint8 = 0x9C // + lfoVal (YM 0x22 byte)
	OpCh3Chord    uint8 = 0x9D // + n1, n2, n3, n4 (0..95; 0xFF = unused op)
	OpPlayPCM     uint8 = 0x9E // + sampleID (uint8), rateDiv (uint8; 0 = sample default)
	OpDACMode     uint8 = 0x9F // + mode (0=FM6 melodic, 1=DAC)
	OpTempo       uint8 = 0xA0 // + timerB (uint8, YM2612 0x26 latch)
	OpCall        uint8 = 0xA1 // + relOff (int16 LE), transpose (int8), volOff (int8)
	OpRet         uint8 = 0xA2 // return from pattern subroutine
	OpGate        uint8 = 0xA3 // + gatePct (uint8; 1..100, 100 = legato/full)
	OpNoteTie     uint8 = 0xA4 // + note (0..95) that stays tied across next OpTieExt/OpNoteTie
	OpSweepHz     uint8 = 0xA5 // + startReg (uint16 LE: YM blk|fnum or PSG period), step (int16 LE), dur (uint8), curve (uint8)
	OpGateTicks   uint8 = 0xA6 // + gate8 (1..254 exact gate ticks; 0/0xFF reverts to OpGate %)
	OpPitchBend   uint8 = 0xA7 // + bend16 (int16 LE, 1/64-semitone units; updates active freq immediately)
	OpVibratoEx   uint8 = 0xA8 // + delay (u8), rate (u8), half (u8; 0xFF=monotonic), delta (int8 raw F-num/period step)
	OpCh3SweepSFX uint8 = 0xA9 // + dur (u8), f0..f3 (4x u16 LE), d0..d3 (4x int8) for YM Ch3 Special Mode SFX
	OpPSGSweepSFX uint8 = 0xAA // + dur (u8), noiseMode (u8), tone (u16 LE), toneDelta (int16 LE), v2, v3, v2d, v3d
	OpLoop        uint8 = 0xFE // + relOff (int16 LE) seamless loop jump
	OpEnd         uint8 = 0xFF // end of track
)

// Sweep curve modes and continuation flag.
const (
	CurveLinear   uint8 = 0
	CurveExp      uint8 = 1
	CurveHyper    uint8 = 2
	SweepContFlag uint8 = 0x80 // bit 7 of OpSweepHz flags: continue sweep without re-keying on
)

// Macro target types.
const (
	MacroNone    uint8 = 0
	MacroPSGVol  uint8 = 1 // 4-bit PSG volume envelope (0..15, 15=loudest)
	MacroArp     uint8 = 2 // signed semitone offsets
	MacroPitch   uint8 = 3 // signed pitch offsets (F-num or period units)
	MacroOp1TL   uint8 = 4
	MacroOp2TL   uint8 = 5
	MacroOp3TL   uint8 = 6
	MacroOp4TL   uint8 = 7
	MacroModTL   uint8 = 8 // applies to all non-carrier operators
	MacroCarrier uint8 = 9 // applies relative attenuation to carriers
)

// SFX lane channel class flags.
const (
	LaneClassFM       uint8 = 0
	LaneClassPSG      uint8 = 1
	LaneClassPCM      uint8 = 2
	LaneClassFMCh3    uint8 = 3 // Dedicated FM Ch3 (Special Mode sweeping SFX)
	LaneClassPSGNoise uint8 = 4 // Dedicated PSG Ch2 + Noise (multi-segment sweeping SFX)
)

// Mailbox layout constants inside shared 68K<->Z80 RAM (0x1F00..0x1FFF).
const (
	MBHead      uint8 = 0x00 // 68K write, Z80 read (0..7)
	MBTail      uint8 = 0x01 // Z80 write, 68K read (0..7)
	MBDMAActive uint8 = 0x02 // 68K sets 1 during VDP DMA bursts
	MBStatus    uint8 = 0x03 // bit0=ready, bit1=bgmPlaying, bit2=paused, bit3=pcmActive, bit7=underrun
	MBBaseLo    uint8 = 0x04
	MBBaseMid   uint8 = 0x05
	MBBaseHi    uint8 = 0x06
	MBFlags     uint8 = 0x07
	MBQueueBase uint8 = 0x10 // 8 x 4-byte command slots (0x10..0x2F)
	MBQueueSize uint8 = 8
)

// Mailbox status bitmasks published in MBStatus (0x1F03).
const (
	StatusReady      uint8 = 1 << 0
	StatusBGMPlaying uint8 = 1 << 1
	StatusPaused     uint8 = 1 << 2
	StatusPCMActive  uint8 = 1 << 3
	StatusUnderrun   uint8 = 1 << 7
)

// Lock-free 68K<->Z80 mailbox command IDs (slot byte 0).
const (
	CmdIdle         uint8 = 0
	CmdInit         uint8 = 1  // initialize driver from bound CSB1 bank
	CmdPlayBGM      uint8 = 2  // arg0 = songID
	CmdStopBGM      uint8 = 3  // silence BGM channels only (preserves active SFX)
	CmdFadeBGM      uint8 = 4  // arg0 = speed (0 = default divider 2; non-zero = custom Timer A divider)
	CmdPauseBGM     uint8 = 5  // silence BGM preserving position
	CmdResumeBGM    uint8 = 6  // restore voices and resume paused BGM
	CmdSetBGMVolume uint8 = 7  // arg0 = global BGM attenuation (0..127)
	CmdPlayPCM      uint8 = 8  // arg0 = sampleID, arg1 = rateDiv (Step 3 PCM hook)
	CmdPlaySFX      uint8 = 9  // arg0 = sfxID
	CmdStopAll      uint8 = 10 // silence both BGM and active SFX channels
)
