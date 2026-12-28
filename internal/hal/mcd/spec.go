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

// StaticError is a zero-allocation compile-time error string compatible with Strict Hardware Go v1.
type StaticError string

// Error returns the error message.
func (e StaticError) Error() string {
	return string(e)
}

// Sentinel errors returned by Sega CD HAL operations.
const (
	ErrHardwareRequired StaticError = "internal/hal/mcd: Sega CD MMIO requires chibiten_md or chibiten_scd_sub target"
	ErrMainCPUOnly      StaticError = "internal/hal/mcd: operation is only valid on Sega CD Main-CPU"
	ErrSubCPUOnly       StaticError = "internal/hal/mcd: operation is only valid on Sega CD Sub-CPU"
	ErrIPCTimeout       StaticError = "internal/hal/mcd: Sub-CPU COMM IPC timeout"
	ErrIPCBusy          StaticError = "internal/hal/mcd: Sub-CPU COMM IPC mailbox busy"
	ErrIPCCommandFailed StaticError = "internal/hal/mcd: Sub-CPU COMM IPC command failed"
	ErrWordRAMTimeout   StaticError = "internal/hal/mcd: Word RAM ownership handoff timeout"
	ErrASICTimeout      StaticError = "internal/hal/mcd: Graphics ASIC operation timeout"
	ErrInvalidArg       StaticError = "internal/hal/mcd: invalid argument"
	ErrFileNotFound     StaticError = "internal/hal/mcd: ISO-9660 file not found"
)

// Main-CPU Gate Array and communication register addresses (0xA12000-0xA1202F).
const (
	RegResetBusReq  uint32 = 0xA12000 // Word: bit 8=IFL2, bit 1=SBRQ, bit 0=SRES
	RegResetCtrl    uint32 = 0xA12001 // Low byte of RegResetBusReq: bit 1=SBRQ, bit 0=SRES
	RegMemMode      uint32 = 0xA12002 // Word: high byte=WP0..7, low byte=BK1..0/MODE/DMNA/RET
	RegMemModeByte  uint32 = 0xA12003 // Low byte of RegMemMode: BK1..0 (bits 7..6), MODE (2, RO), DMNA (1), RET (0, RO)
	RegCDCMode      uint32 = 0xA12004
	RegHIntVector   uint32 = 0xA12006 // 16-bit Level 4 H-Int vector mirror in CD boot mode
	RegCDCData      uint32 = 0xA12008
	RegStopwatch    uint32 = 0xA1200C
	RegCommMainFlag uint32 = 0xA1200E // Byte: R/W Main-CPU, RO Sub-CPU
	RegCommSubFlag  uint32 = 0xA1200F // Byte: RO Main-CPU, R/W Sub-CPU
	RegCOMCMDBase   uint32 = 0xA12010 // 8x 16-bit words (COMCMD0..7), Main -> Sub
	RegCOMSTATBase  uint32 = 0xA12020 // 8x 16-bit words (COMSTAT0..7), Sub -> Main
)

// Main-CPU reset/bus control bits in RegResetBusReq (0xA12000).
const (
	ResetBitSRES uint16 = 1 << 0 // 1=run Sub-CPU, 0=hold Sub-CPU in reset
	ResetBitSBRQ uint16 = 1 << 1 // 1=request Sub-CPU bus, 0=release bus
	ResetBitIFL2 uint16 = 1 << 8 // 1=trigger Sub-CPU Level 2 interrupt (INT2)
)

// Memory-mode control bits in RegMemMode (0xA12002) / RegMemModeByte (0xA12003).
const (
	MemModeRET      uint16 = 1 << 0 // 2M: 1=Main owns Word RAM, 0=Sub owns; 1M: 0=Bank0->Main, 1=Bank1->Main
	MemModeDMNA     uint16 = 1 << 1 // Main writes 1 to hand Word RAM to Sub (2M) or request swap (1M)
	MemMode1M       uint16 = 1 << 2 // 0=2M mode, 1=1M mode (RO on Main-CPU, R/W on Sub-CPU)
	MemModeBankMask uint16 = 0x00C0 // Bits 7..6: PRG-RAM 128 KB bank select (0..3) at 0x020000
)

// Sub-CPU BIOS entry points in PRG-RAM ($000000-$005FFF BIOS work area).
const (
	SubBIOSBURAM    uint32 = 0x005F16 // _BURAM Backup RAM BIOS entry
	SubBIOSBootStat uint32 = 0x005F1C // _BOOTSTAT entry
	SubBIOSCDBIOS   uint32 = 0x005F22 // _CDBIOS CD-ROM / CD-DA BIOS entry
)

// Sub-CPU Gate Array, ASIC, and RF5C164 PCM register addresses (24-bit 68000 bus).
const (
	SubRegBase         uint32 = 0xFF8000 // Word: high byte=LEDs (bit 9=red, bit 8=green), low byte=reset/ver
	SubRegLED          uint32 = 0xFF8000 // Byte: bit 1=Red LED, bit 0=Green LED
	SubRegMemMode      uint32 = 0xFF8002 // Word: low byte 0xFF8003 has PM1..0, MODE, DMNA, RET
	SubRegMemModeByte  uint32 = 0xFF8003
	SubRegCDCMode      uint32 = 0xFF8004
	SubRegCDCRS0       uint32 = 0xFF8006
	SubRegCDCData      uint32 = 0xFF8008
	SubRegCDCDMAAddr   uint32 = 0xFF800A
	SubRegStopwatch    uint32 = 0xFF800C
	SubRegCommMainFlag uint32 = 0xFF800E // Byte: RO on Sub-CPU
	SubRegCommSubFlag  uint32 = 0xFF800F // Byte: R/W on Sub-CPU
	SubRegCOMCMDBase   uint32 = 0xFF8010 // 8x 16-bit words (RO on Sub-CPU)
	SubRegCOMSTATBase  uint32 = 0xFF8020 // 8x 16-bit words (R/W on Sub-CPU)
	SubRegInt3Timer    uint32 = 0xFF8030
	SubRegIntMask      uint32 = 0xFF8032
	SubRegCDDControl   uint32 = 0xFF8036

	// Graphics ASIC stamp/rotation/scaling registers (Sub-CPU $FF8058-$FF8066).
	SubRegASICStamp   uint32 = 0xFF8058 // Bit 15=GRON (busy), bit 2=SMS, bit 1=STS, bit 0=RPT
	SubRegASICMapBase uint32 = 0xFF805A // Stamp map Word RAM offset / 4
	SubRegASICVCell   uint32 = 0xFF805C // Image buffer V-cell height - 1 (0..31)
	SubRegASICImgBase uint32 = 0xFF805E // Image buffer Word RAM offset / 4
	SubRegASICOffset  uint32 = 0xFF8060 // Image buffer start Y pixel offset (0..7)
	SubRegASICHDot    uint32 = 0xFF8062 // Horizontal output dot width (1..512)
	SubRegASICVDot    uint32 = 0xFF8064 // Vertical output dot height (1..256)
	SubRegASICTrace   uint32 = 0xFF8066 // Trace table Word RAM offset / 4 (writing starts ASIC)

	// RF5C164 8-channel PCM sound chip (Sub-CPU $FF0000-$FF3FFF).
	// Registers and Wave RAM are mapped on odd addresses (stride 2 on 68000 bus).
	SubPCMRegBase       uint32 = 0xFF0000
	SubPCMRegEnd        uint32 = 0xFF001F
	SubPCMRegEnv        uint32 = 0xFF0001 // Channel volume envelope (0..255)
	SubPCMRegPan        uint32 = 0xFF0003 // Channel stereo pan (high nibble=R, low nibble=L)
	SubPCMRegFDL        uint32 = 0xFF0005 // Frequency step low byte
	SubPCMRegFDH        uint32 = 0xFF0007 // Frequency step high byte
	SubPCMRegLSL        uint32 = 0xFF0009 // Loop start address low byte
	SubPCMRegLSH        uint32 = 0xFF000B // Loop start address high byte
	SubPCMRegST         uint32 = 0xFF000D // Sample start address high byte (256B page)
	SubPCMRegCtrl       uint32 = 0xFF000F // Bit 7=ON, bit 6=MOD (0=Wave bank 0..15, 1=Channel 0..7)
	SubPCMRegChOnOff    uint32 = 0xFF0011 // Active-LOW channel mask (bit i=0 enables ch i, 0xFF=all off)
	SubPCMWaveRAMBase   uint32 = 0xFF2000 // 4 KB Wave RAM bank mapped at odd bytes 0xFF2001..0xFF3FFF
	SubPCMWaveRAMWindow uint32 = 0x2000   // 68000 address span (8 KB) covering 4 KB of odd-byte Wave RAM
	PCMWaveRAMBankBytes uint32 = 0x1000   // 4096 sample bytes per RF5C164 Wave RAM bank
	PCMWaveRAMBankCount uint8  = 16       // 16 banks x 4 KB = 64 KB total Wave RAM
	PCMWaveRAMTotalSize uint32 = 0x10000
	PCMChannelCount     uint8  = 8
	PCMSampleRateHz     uint32 = 32552 // 12.5 MHz / 384 = 32552.083 Hz
)

// Graphics ASIC control bits in SubRegASICStamp (0xFF8058).
const (
	ASICFlagBusy     uint16 = 1 << 15 // GRON: 1 while ASIC is rendering
	ASICFlagMapLarge uint16 = 1 << 2  // SMS: 0=256x256 px map, 1=4096x4096 px map
	ASICFlagStamp32  uint16 = 1 << 1  // STS: 0=16x16 px stamps, 1=32x32 px stamps
	ASICFlagRepeat   uint16 = 1 << 0  // RPT: 1=wrap stamp map outside bounds
)

// Sega CD memory map constants.
const (
	SubCPUClockHz          uint32 = 12500000
	PRGRAMBase             uint32 = 0x000000
	PRGRAMSize             uint32 = 0x80000
	BIOSWorkAreaEnd        uint32 = 0x005FFF
	SPBaseAddr             uint32 = 0x006000
	MainPRGWindowCDBoot    uint32 = 0x020000
	MainPRGWindowCartMode1 uint32 = 0x420000
	PRGBankSize            uint32 = 0x20000

	MainWordRAM2MCDBoot        uint32 = 0x200000
	MainWordRAM2MCartMode1     uint32 = 0x600000
	MainWordRAM1MBankBase      uint32 = 0x200000
	MainWordRAM1MCellImageBase uint32 = 0x220000
	SubWordRAM2MBase           uint32 = 0x080000
	WordRAM2MSize              uint32 = 0x40000
	SubWordRAM1MBase           uint32 = 0x0C0000
	WordRAM1MBankSize          uint32 = 0x20000

	// Reserved 32 KB Sega CD 2M Word RAM Graphics ASIC window ($28000..$2FFFF),
	// disjoint from MAIN.BIN ($00000..$1FFFF), disc.Arena ($20000..$27FFF),
	// disc.Prefetcher stage ($30000..$37FFF) & persistent music ($38000..$3DFFF),
	// and _BURAM/sector scratch ($3E000..$3FFFF).
	ASIC2MWordRAMBase   uint32 = 0x28000
	ASIC2MWindowSize    uint32 = 0x08000 // 32 KB total window
	ASICStampMapRelOff  uint32 = 0x04000 // +16 KB: 512 B 16x16 BE uint16 stamp map
	ASICTraceRelOff     uint32 = 0x04800 // +18 KB: 2 KB trace table (up to 256 lines x 8 B)
	ASICImgRelOff       uint32 = 0x05000 // +20 KB: 12 KB column-major image output (up to 384 tiles)
	ASICLegacyImgRelOff uint32 = 0x08000 // Legacy WRAM-layout ($00000) image output offset

	CDSectorBytes       uint32 = 2048
	BackupRAMSize       uint32 = 8192 // 8 KB internal Backup RAM hardware window (Word RAM staging slot)
	BackupRAMUsableSize uint32 = 8000 // 125 * 64-byte _BURAM file blocks (blocks 125..127 hold directory/format header)
	PRGStreamBase uint32 = 0x010000 // Safe start of Sub-CPU PRG-RAM streaming cache ($010000..$07FFFF)
	PRGStreamEnd  uint32 = 0x080000 // End of 512 KB Sub-CPU PRG-RAM

	// Dual-CPU Sub-CPU PRG-RAM layout ($006000..$07FFFF):
	//   $006000..$006FFF: Dual-CPU Boot SP (4 KB max)
	//   $007000..$0077FF: 2 KB sector scratch buffer
	//   $007800..$00783F: Boot SP ISO-9660 directory cache metadata
	//   $007840..$00803F: 2 KB cached ISO-9660 root directory sector 0
	//   $008040..$00807F: 64-byte Dual-CPU runtime header & BIOS call block
	//   $008080..$07DFFF: Linked SUB.BIN + dynamic disc.Cache (483,200 B usable)
	//   $07E000..$07FFFF: 8 KB Sub-CPU stack (SP initialized to $080000)
	SubScratchSectorAddr   uint32 = 0x00007000
	SubScratchParamsAddr   uint32 = 0x00007800
	SubScratchHeaderAddr   uint32 = 0x00007810
	SubDirCacheStateAddr   uint32 = 0x00007827
	SubDirCacheLBAAddr     uint32 = 0x00007828
	SubDirCacheSecsAddr    uint32 = 0x0000782C
	SubDirCacheBufAddr     uint32 = 0x00007840
	SubHeaderCacheBase     uint32 = 0x00008040 // uint32: 8B-aligned start of free PRG-RAM disc.Cache
	SubHeaderCacheEnd      uint32 = 0x00008044 // uint32: end of free PRG-RAM disc.Cache below stack
	SubHeaderMagicAddr     uint32 = 0x00008048 // uint32: SubHeaderMagic ("CDS2") when populated by SUB.BIN stub
	SubINT2CountAddr       uint32 = 0x0000804C // uint32: incremented by Dual-CPU Boot SP INT2 vector
	SubBIOSCallBlockAddr   uint32 = 0x00008050 // 32B fixed mailbox for _CDBIOS / _BURAM asm trampolines
	SubHeaderMagic         uint32 = 0x43445332 // "CDS2"
	DualSubBaseAddr        uint32 = 0x00008080
	DualSubDefaultCacheEnd uint32 = 0x0007E000

	// Main-CPU WRAM trampoline addresses installed at boot by rom.BuildSegaCDMainBinary.
	WordRAMTrampolineSeqAddr uint32 = 0x00FF0004 // 1-byte IPC sequence number passed to trampoline
	WordRAMTrampolineAddr    uint32 = 0x00FF0014 // WRAM-resident DMNA + COMM IPC + RET trampoline
)

// Canonical Chibiten lockstep Gate Array COMM IPC protocol constants.
//
// Handshake (shared between Main-CPU HAL and Sub-CPU SP driver):
//  1. Idle: SubFlag == IPCFlagIdle (0x00).
//  2. Main waits for SubFlag == 0x00, writes COMCMD0 (command ID) and COMCMD1..7 (args),
//     then writes MainFlag = seq (in range IPCSeqMin..0xFF, i.e., 2..255 so seq never
//     collides with IPCFlagIdle=0 or IPCFlagBusy=1).
//  3. Sub detects MainFlag != 0, sets SubFlag = IPCFlagBusy (0x01), executes command,
//     writes COMSTAT0 (status) and COMSTAT1..7 (results), then sets SubFlag = MainFlag.
//  4. Main waits for SubFlag == seq, reads COMSTAT0..7, and clears MainFlag = 0x00.
//  5. Sub waits for MainFlag == 0x00, then clears SubFlag = 0x00.
const (
	IPCFlagIdle    uint8 = 0x00
	IPCFlagBusy    uint8 = 0x01
	IPCSeqMin      uint8 = 0x02
	IPCSeqMax      uint8 = 0x7F
	IPCAsyncSeqMin uint8 = 0x80

	CmdPing             uint16 = 0x0001 // -> STAT1 = IPCPingMagic (0x4344)
	CmdWordRAMMode      uint16 = 0x0002 // CMD1=0 (2M) or 1 (1M/1M)
	CmdWordRAMSwap      uint16 = 0x0003 // 1M/1M bank swap -> STAT1=new RET bit (0 or 1)
	CmdBootSub          uint16 = 0x0004 // Dual-CPU Boot SP: CMD1=initial WordRAMMode (0=2M,1=1M), loads SUB.BIN to $008080 & jumps
	CmdCDPlay           uint16 = 0x0010 // CMD1=track (1..99), CMD2=loop (0/1)
	CmdCDStop           uint16 = 0x0011 // stop CD-DA playback
	CmdCDPause          uint16 = 0x0012 // CMD1=1 pause, 0 resume
	CmdCDFade           uint16 = 0x0013 // CMD1=level (0..1024), CMD2=rate (0=FDRSET, >0=FDRCHG)
	CmdReadSectors      uint16 = 0x0020 // CMD1..2=LBA (u32), CMD3=count (u16), CMD4..5=Word RAM dst offset (u32)
	CmdFindFile         uint16 = 0x0021 // CMD1..6=12-byte 8.3 name -> STAT1..2=LBA (u32), STAT3..4=size (u32)
	CmdStreamPRGStart   uint16 = 0x0022 // CMD1..2=LBA (u32), CMD3=sectors (u16), CMD4..5=PRG-RAM dst addr (u32)
	CmdStreamPRGPoll    uint16 = 0x0023 // -> STAT1=StreamStatus (0=idle,1=active,2=done), STAT2=sectorsRemaining
	CmdCopyPRGToWordRAM uint16 = 0x0024 // CMD1..2=prgSrc (u32), CMD3..4=wordRAMOff (u32), CMD5..6=byteLen (u32)
	CmdBURAMRead        uint16 = 0x0030 // CMD1=offset, CMD2=len, CMD3..4=Word RAM dst offset
	CmdBURAMWrite       uint16 = 0x0031 // CMD1=offset, CMD2=len, CMD3..4=Word RAM src offset
	CmdPCMUpload        uint16 = 0x0040 // CMD1=PCM Wave RAM dst addr, CMD2=len, CMD3..4=Word RAM src offset
	CmdPCMPlay          uint16 = 0x0041 // CMD1=(ch<<8)|env, CMD2=(pan<<8)|startMSB, CMD3=freqStep, CMD4=loopAddr
	CmdPCMStop          uint16 = 0x0042 // CMD1=channel stop mask (bit i=1 stops ch i)
	CmdPCMLoadDisc      uint16 = 0x0043 // CMD1..2=LBA (u32), CMD3=PCM Wave RAM dst addr, CMD4=len (u16)
	CmdASICRender       uint16 = 0x0050 // CMD1=stampFlags, CMD2=mapBase/4, CMD3=imgBase/4, CMD4=traceBase/4, CMD5=hDot, CMD6=vDot, CMD7=(vCell<<8)|imgOffset
	CmdASICPerspective  uint16 = 0x0051 // CMD1=camX, CMD2=camY, CMD3=camZ, CMD4=scrollY, CMD5=hDot, CMD6=vDot, CMD7=(noRepeat<<15)|((base>>8)&0x03FF)
	CmdASICAffine       uint16 = 0x0052 // CMD1=centerX, CMD2=centerY, CMD3=scaleX, CMD4=scaleY, CMD5=(angle<<8)|vDot, CMD6=hDot, CMD7=(noRepeat<<15)|((base>>8)&0x03FF)

	IPCStatusOK       uint16 = 0x0000
	IPCStatusNotFound uint16 = 0x0002
	IPCStatusErr      uint16 = 0xFFFF
	IPCPingMagic      uint16 = 0x4344 // "CD"
)

// WordRAMMode selects 2M shared or 1M dual-bank Word RAM mode.
type WordRAMMode uint8

const (
	WordRAM2M WordRAMMode = 0
	WordRAM1M WordRAMMode = 1
)

// GateArrayControl models Main-CPU to Sub-CPU Gate Array handshake state.
type GateArrayControl struct {
	SubResetReleased bool
	SubBusRequested  bool
	TriggerIFL2      bool
	PRGBank          uint8
	WordMode         WordRAMMode
}

// IPCCommand is a single Main->Sub Gate Array COMM command packet (COMCMD0..7).
type IPCCommand struct {
	Cmd  uint16
	Args [7]uint16
}

// IPCResponse is a single Sub->Main Gate Array COMM status packet (COMSTAT0..7).
type IPCResponse struct {
	Status uint16
	Data   [7]uint16
}

// ISOFileInfo describes the disc location and byte size of an ISO-9660 file.
type ISOFileInfo struct {
	LBA  uint32
	Size uint32
}

// ASICParams configures the Sega CD graphics rotation and scaling ASIC.
type ASICParams struct {
	StampMapAddr    uint32
	ImageBufferAddr uint32
	TraceTableAddr  uint32
	MapLarge        bool
	StampSize32     bool
	RepeatMap       bool
	HDotSize        uint16
	VDotSize        uint16
	VCellSize       uint16
	ImageOffset     uint16
}

// ASICTraceEntry is one 8-byte scanline entry in a Sega CD ASIC trace table.
// StartX/StartY use 13.3 fixed-point coordinates; DeltaX/DeltaY use 5.11 fixed-point steps.
type ASICTraceEntry struct {
	StartX int16
	StartY int16
	DeltaX int16
	DeltaY int16
}

// PCMChannel describes one RF5C164 8-channel PCM voice configuration.
type PCMChannel struct {
	Channel  uint8
	Env      uint8
	Pan      uint8
	FreqStep uint16
	LoopAddr uint16
	StartMSB uint8
}

// CDSectorRequest describes a streaming ISO-9660 sector read into Word RAM.
type CDSectorRequest struct {
	LBA      uint32
	Count    uint16
	DestAddr uint32
}

// StreamStatus describes the state of a Sub-CPU background PRG-RAM CD stream.
type StreamStatus uint8

const (
	StreamIdle   StreamStatus = 0
	StreamActive StreamStatus = 1
	StreamDone   StreamStatus = 2
)

// Native Dual-CPU Sega CD Gate Array frame transport constants (1M/1M VBlank flip
// and WRAM-safe async 2M handoff over RegCommMainFlag/SubFlag + COMCMD/COMSTAT).
const (
	DualFlagIdle    uint8 = 0x00
	DualSeqMin      uint8 = 0x01
	DualSeqMax      uint8 = 0xFD
	DualFlagBooting uint8 = 0xFE // Boot SP loaded SUB.BIN and jumped to $008080
	DualFlagReady   uint8 = 0xFF // SUB.BIN finished SubApp.Init and is ready for Frame 0

	// Low byte of COMCMD0: Dual-CPU per-frame transport command.
	DualCmdStep         uint8 = 0x01 // Simulate next frame into Sub's current 1M bank (no pre-swap)
	DualCmdSwapAndStep  uint8 = 0x02 // Toggle 1M RET bit immediately, then simulate next frame into Sub's new bank
	DualCmdMode2MStep   uint8 = 0x03 // Enter/stay in 2M mode, wait RET==0, simulate + ASIC, return RET=1
	DualCmdReturn1MStep uint8 = 0x04 // Switch 2M -> 1M/1M, re-mirror CSB if active, simulate next frame
	DualCmdFlip1M       uint8 = 0x05 // Toggle 1M RET bit only (deferred Lockstep flip after Main stops/pins Z80)

	// High byte of COMCMD0: Main-to-Sub mode flags.
	DualMainFlagLockstep uint8 = 1 << 0 // Sub toggles 1M RET bit AFTER Update() for 0-frame latency

	// COMSTAT1: Sub-to-Main status flags.
	DualSubFlagWant2M   uint16 = 1 << 0 // Sub requests dynamic 1M -> 2M switch on next frame
	DualSubFlagWant1M   uint16 = 1 << 1 // Sub requests dynamic 2M -> 1M return on next frame
	DualSubFlagCSBDirty uint16 = 1 << 2 // Sub updated mirrored .CSB in its bank (mirror second bank next swap)
	DualSubFlagAudioCue uint16 = 1 << 3 // Sub queued a Z80 audio cue in COMSTAT4/COMSTAT5
	DualSubFlagIn2M     uint16 = 1 << 4 // Hardware Word RAM is currently in 2M mode (MODE == 0)
	DualSubFlagBank1    uint16 = 1 << 5 // Current Main 1M Word RAM bank index (RET == 1)

	DualStatusOK  uint16 = 0x0000
	DualStatusErr uint16 = 0xFFFF
)

// DualCommand is one Main-68K -> Sub-68K per-frame transport packet carried in COMCMD0..7.
type DualCommand struct {
	Cmd       uint8  // DualCmdStep..DualCmdReturn1MStep
	Flags     uint8  // DualMainFlag*
	Pad0      uint16 // Player 1 held button bitmask (2-byte InputSnapshot wire word)
	Pad1      uint16 // Player 2 held button bitmask
	FrameSeq  uint16 // Monotonic frame sequence counter mod 65536
	FrameSize uint32 // Expected FrameState byte size (lo16 in COMCMD4, hi16 in COMCMD5)
}

// DualStatus is one Sub-68K -> Main-68K per-frame completion packet carried in COMSTAT0..7.
type DualStatus struct {
	Status         uint16 // DualStatusOK or error code
	Flags          uint16 // DualSubFlag*
	TileStageUsed  uint32 // Bytes written to active bank tile-stage this frame (lo16 in COMSTAT2, hi8 in COMSTAT7 low byte)
	MirroredCSBLen uint32 // Active mirrored .CSB byte length (lo16 in COMSTAT3, hi8 in COMSTAT7 high byte)
	AudioCueCmd    uint16 // Optional Z80 audio cue command ID forwarded to Main
	AudioCueArg    uint16 // Optional Z80 audio cue argument forwarded to Main
	FrameSeqAck    uint16 // Echoed FrameSeq
}
