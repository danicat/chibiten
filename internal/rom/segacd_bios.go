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

package rom

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/danicat/chibiten/internal/arch/m68k"
)

// Clean-Room Universal Sega CD BIOS memory layout and hardware register constants.
const (
	scdBIOSMainSubImageOff = 0x010000 // Embedded 24 KB Sub-CPU BIOS offset in 128 KB Main BIOS ROM
	scdBIOSSubImageSize    = 0x006000 // Sub-CPU BIOS occupies PRG-RAM $000000-$005FFF

	scdBIOSBootMagic byte = 0xA5 // Main/Sub Gate Array COMM boot handshake sentinel

	// Main/Sub BIOS UI command flags (used when embedded Main UI boots Sub-CPU).
	scdBIOSUIModeReady       byte = 0xB0 // Main sets $B0 before releasing Sub; Sub sets $B0 when ready
	scdBIOSUICmdPlay         byte = 0xB1 // COMCMD1=track (2..99), COMCMD2=loop (0/1)
	scdBIOSUICmdStop         byte = 0xB2 // Stop CD-DA
	scdBIOSUICmdPause        byte = 0xB3 // COMCMD1=1 pause, 0 resume
	scdBIOSUICmdBoot         byte = 0xB4 // Exit UI loop and boot IP/SP from disc
	scdBIOSUICmdBURAMDir     byte = 0xB5 // Copy 176-byte _BURAM superblock+directory into Word RAM ($080000) and set RET=1
	scdBIOSUICmdBURAMDel     byte = 0xB6 // COMCMD1..6=11-byte name + pad; delete file via _BURAM(BRMDELETE)
	scdBIOSUICmdBURAMFmt     byte = 0xB7 // Format internal Backup RAM via _BURAM(BRMFORMAT)
	scdBIOSUICmdIntro1MStart byte = 0xB8 // COMCMD1=0: enter 1M/1M; COMCMD1=1: cache master frame, build LUTs & fill both 1M banks
	scdBIOSUICmdIntro1MStep  byte = 0xB9 // Async 1M/1M step: flip RET, ack to $BB (busy), render COMCMD1 frame into Sub bank, restore $B0
	scdBIOSUICmdIntro1MEnd   byte = 0xBA // Restore 2M Word RAM (MODE=0, RET=1) cleanly when leaving intro
	scdBIOSUIIntroBusy       byte = 0xBB // SubFlag while async $B9 render runs in parallel with Main-68K CRAM DMA

	// Sub-CPU PRG-RAM scratch map for 1M/1M 60 FPS intro driver ($010000..$01E1FF — free PRG-RAM during UI mode).
	scdSubWordRAM1MBase    uint32 = 0x000C0000 // Sub-CPU 128 KB 1M Word RAM bank window
	scdBIOSIntroStrideW    uint32 = 0x00010000 // uint16: StrideWords per scanline
	scdBIOSIntroVisOffW    uint32 = 0x00010002 // uint16: VisibleOffsetWords per scanline
	scdBIOSIntroStrideB    uint32 = 0x00010004 // uint16: StrideWords * 2
	scdBIOSIntroVisOffB    uint32 = 0x00010006 // uint16: VisibleOffsetWords * 2
	scdBIOSIntroBackdrop   uint32 = 0x00010008 // uint16: BackdropRGB333 (0x0200)
	scdBIOSIntroActiveW    uint32 = 0x0001000A // uint16: active visible words per scanline (155 or 160)
	scdBIOSIntroRowBytes   uint32 = 0x0001000C // uint16: ActiveWords * 2
	scdBIOSIntroInitFlag   uint32 = 0x0001000E // uint16: 1 after $B8 phase 1 completes
	scdBIOSIntroPrevSweep0 uint32 = 0x00010010 // int16:  last sweepPos drawn into Sub bank slot 0 (RET=0)
	scdBIOSIntroPrevSweep1 uint32 = 0x00010012 // int16:  last sweepPos drawn into Sub bank slot 1 (RET=1)
	scdBIOSIntroPrevWave0  uint32 = 0x00010014 // uint16: last aurora waveY (0..127) in Sub bank slot 0
	scdBIOSIntroPrevWave1  uint32 = 0x00010016 // uint16: last aurora waveY (0..127) in Sub bank slot 1
	scdBIOSIntroMaster     uint32 = 0x00010100 // 64 rows * up to 160 tagged RGB333 words (20,480 B)
	scdBIOSIntroLUTCyan    uint32 = 0x00018000 // 4 KB RGB333 LUT: +1R, +7G, +7B (mint-cyan specular fringe)
	scdBIOSIntroLUTRose    uint32 = 0x00019000 // 4 KB RGB333 LUT: +7R, +2G, +1B (rose-lemon specular fringe)
	scdBIOSIntroLUTSoft    uint32 = 0x0001A000 // 4 KB RGB333 LUT: +1R, +1G, +1B (soft specular sheen)
	scdBIOSIntroLUTAurCool uint32 = 0x0001B000 // 4 KB RGB333 LUT: +0R, +1G, +1B (cool aurora curtain)
	scdBIOSIntroLUTAurPeak uint32 = 0x0001C000 // 4 KB RGB333 LUT: +1R, +1G, +1B (luminous aurora crest)
	scdBIOSIntroLUTAurWarm uint32 = 0x0001D000 // 4 KB RGB333 LUT: +1R, +0G, +1B (warm rose-violet aurora curtain)
	scdBIOSIntroLUTLxToDx  uint32 = 0x0001E000 // 161 bytes: logical X (0..160) -> compacted active column dx (0..activeW)
	scdBIOSIntroBandCat    uint32 = 0x0001E100 // 384 B pre-clamped lx[-128..+255] -> dx for cat crest [60..100] (origin +$80)
	scdBIOSIntroBandWord   uint32 = 0x0001E300 // 384 B pre-clamped lx[-128..+255] -> dx for CHIBITEN [18..142] (origin +$80)
	scdBIOSIntroBandAccent uint32 = 0x0001E500 // 384 B pre-clamped lx[-128..+255] -> dx for accent bar [24..136] (origin +$80)

	// Fixed ROM offsets in 128 KB BIOS ($016000-$01FFFF, after 24 KB Sub BIOS) for Main UI helpers.
	scdBIOSUIHelperInitOff = 0x016000 // JSR $00016000: copy Sub BIOS to PRG-RAM & release Sub-CPU in UI mode
	scdBIOSUIHelperBootOff = 0x016080 // JMP $00016080: load IP/SP from disc, copy IP to $FF0000 & jump to IP
	scdBIOSUIEntryTrampOff = 0x016300 // Reset entry trampoline installing $FFFD06/$FFFD0C before jumping to UI
	scdBIOSMainSetVIntOff  = 0x016380 // Standard Main-CPU BIOS _SETVINT ($0368): install A1 at $FFFD06
	scdBIOSMainRAMCartOff  = 0x0163A0 // Standard Main-CPU BIOS external RAM Cart _BURAM stub ($FFFDAE)

	// Standard Mega-CD Main-CPU BIOS RAM interrupt/TRAP/RAM-Cart jump table ($00FFFD00..$00FFFDB3).
	scdBIOSExtJump     uint32 = 0x00FFFD00 // Level 2 External interrupt
	scdBIOSTrap0Jump   uint32 = 0x00FFFD18 // TRAP #0..#15 ($FFFD18 + trap*6)
	scdBIOSTrapCount          = 16
	scdBIOSRAMCartJump uint32 = 0x00FFFDAE // External Backup RAM Cartridge _BURAM entry (6-byte JMP)

	// Standard Mega-CD Main-CPU BIOS compatibility entry vectors ($000280-$00036E).
	scdBIOSCompatRTE1Vec    = 0x000280 // RTE (referenced by JP IPs)
	scdBIOSCompatRTE2Vec    = 0x00028C // RTE (referenced by commercial Main programs e.g. AT.BIN)
	scdBIOSCompatNoopVec    = 0x000364 // RTS no-op
	scdBIOSCompatSetVIntVec = 0x000368 // JMP $00016380 (_SETVINT: install A1 as Level-6 VBlank handler)
	scdBIOSMainCodeBase     = 0x000400 // Main bootloader / UI boot stub base (leaves $0200-$03FF free)

	// Main-CPU hardware registers used during BIOS boot.
	scdBIOSMainVerReg   uint32 = 0x00A10001
	scdBIOSMainTMSS     uint32 = 0x00A14000
	scdBIOSMainZ80Bus   uint32 = 0x00A11100
	scdBIOSMainZ80Reset uint32 = 0x00A11200
	scdBIOSMainVDPData  uint32 = 0x00C00000
	scdBIOSMainVDPCtrl  uint32 = 0x00C00004
	scdBIOSMainPSG      uint32 = 0x00C00011
	scdBIOSMainSubCtrl  uint32 = 0x00A12001 // SRES (bit 0), SBRQ (bit 1)
	scdBIOSMainWP       uint32 = 0x00A12002 // PRG-RAM write protect
	scdBIOSMainPRGWin   uint32 = 0x00020000 // 128 KB PRG-RAM window on Main-CPU

	// Sub-CPU hardware registers (Gate Array, LC89510 CDC, CDD, Fader, Backup RAM).
	scdBIOSSubReset     uint32 = 0x00FF8001 // RES0 (bit 0): peripheral reset (1=run)
	scdBIOSSubCDCMode   uint32 = 0x00FF8004 // EDT (7), DSR (6), DD2..0 (2..0)
	scdBIOSSubCDCRS0    uint32 = 0x00FF8005 // LC89510 register select (auto-inc)
	scdBIOSSubCDCRS1    uint32 = 0x00FF8007 // LC89510 register data
	scdBIOSSubCDCHost   uint32 = 0x00FF8008 // LC89510 16-bit host data read port
	scdBIOSSubIntMask   uint32 = 0x00FF8033 // IEN6..IEN1 interrupt mask
	scdBIOSSubFader     uint32 = 0x00FF8034 // 16-bit CD-DA Fader volume/control register
	scdBIOSSubCDDCtrl   uint32 = 0x00FF8037 // HOCK (bit 2), DTS (bit 1), DRS (bit 0)
	scdBIOSSubCDDStat0  uint32 = 0x00FF8038 // RS0..RS9 ($FF8038..$FF8041)
	scdBIOSSubCDDCmd0   uint32 = 0x00FF8042 // CMD0..CMD9 ($FF8042..$FF804B)
	scdBIOSSubBURAMBase uint32 = 0x00FE0001 // Internal 8 KB Backup RAM (odd bytes, stride 2)

	// Standard Sub-CPU BIOS jump table addresses ($005F00-$005F2D).
	scdSubBIOSReset  uint32 = 0x00005F00
	scdSubSetJmpTbl  uint32 = 0x00005F0A
	scdSubWaitVSync  uint32 = 0x00005F10
	scdSubCDStatJmp  uint32 = 0x00005F1C
	scdSubCDBIOSBoot uint32 = 0x00005F28
	scdSubUserCall2  uint32 = 0x00005F34 // _USERCALL2: Level 2 INT2 JMP slot (patched by BIOS or SP)

	// Sub-CPU BIOS internal RAM map ($005000-$005EFF, below $005F00 jump table).
	// State variables live at $5A00..$5AFF (256 B) so the Sub-CPU stack ($5F00 down to $5B00)
	// has 1024 bytes of headroom above the CDC FIFO ($5AA0..$5ABF) for nested ISRs + _BURAM.
	scdBIOSSubSectorBuf   uint32 = 0x00005000 // 2048-byte LBA 0 boot sector buffer ($5000..$57FF)
	scdBIOSSubBootParams  uint32 = 0x00005800 // 16-byte ROMREADN param block for boot
	scdBIOSSubBootHdr     uint32 = 0x00005810 // 4-byte CDC header scratch for boot
	scdBIOSSubTOCTable    uint32 = 0x00005820 // 400-byte TOC table: 100 entries x 4 bytes ($5820..$59AF)
	scdBIOSSubVarsBase    uint32 = 0x00005A00 // 256-byte BIOS state block ($5A00..$5AFF)
	scdBIOSSubCDDStatus   uint32 = 0x00005A00 // [10]byte last CDD RS0..RS9
	scdBIOSSubCDDCmd      uint32 = 0x00005A0A // [10]byte queued CDD CMD0..CMD9
	scdBIOSSubCDDPending  uint32 = 0x00005A14 // byte: 1 if CDDCmd queued
	scdBIOSSubCDDState    uint32 = 0x00005A15 // byte: 0=idle, 1=data, 2=waitTOC-play, 3=audio, 4=waitTOC-seek, 5=paused, 6=waitTOC-next-play
	scdBIOSSubCDDReqTrack uint32 = 0x00005A16 // byte: requested audio track (1..99)
	scdBIOSSubCDDAudioLp  uint32 = 0x00005A17 // byte: 0=continuous (MSCPLAY), 1=single-stop (MSCPLAY1), 2=single-loop (MSCPLAYR)
	scdBIOSSubCDCTargLBA  uint32 = 0x00005A18 // uint32: target LBA
	scdBIOSSubCDCRemSec   uint32 = 0x00005A1C // uint32: remaining sectors in ROMREADN
	scdBIOSSubCDCTargMSF  uint32 = 0x00005A20 // uint32: (M_bcd<<24)|(S_bcd<<16)|(F_bcd<<8)
	scdBIOSSubCDCLastHdr  uint32 = 0x00005A24 // uint32: HEAD0..HEAD3 of decoded sector
	scdBIOSSubCDCLastPT   uint32 = 0x00005A28 // uint16: LC89510 PT pointer of decoded sector
	scdBIOSSubCDCSecReady uint32 = 0x00005A2A // byte: 1 if matching sector ready
	scdBIOSSubCDCReading  uint32 = 0x00005A2B // byte: 1 if ROMREAD/ROMREADN active
	scdBIOSSubSPInt2Addr  uint32 = 0x00005A2C // uint32: SP_INT2 handler address (0 if unset)
	scdBIOSSubCDDTicks    uint32 = 0x00005A30 // uint32: Level 4 CDD IRQ counter
	scdBIOSSubCDCTicks    uint32 = 0x00005A34 // uint32: Level 5 CDC IRQ counter
	scdBIOSSubBootIPOff   uint32 = 0x00005A38 // uint32: IP disc offset from LBA 0
	scdBIOSSubBootIPSize  uint32 = 0x00005A3C // uint32: IP size in bytes
	scdBIOSSubBootSPOff   uint32 = 0x00005A40 // uint32: SP disc offset from LBA 0
	scdBIOSSubBootSPSize  uint32 = 0x00005A44 // uint32: SP size in bytes
	scdBIOSSubUserTbl     uint32 = 0x00005A48 // uint32: user jump table pointer from _SETJMPTBL
	scdBIOSSubInt2Ticks   uint32 = 0x00005A4C // uint32: Level 2 INT2 counter for _WAITVSYNC
	scdBIOSSubPauseDelay  uint32 = 0x00005A50 // uint16: pause-to-standby delay from CDBPAUSE
	scdBIOSSubFaderVol    uint32 = 0x00005A52 // uint16: shadow of $FF8034 Fader register
	scdBIOSSubTOCWorkPtr  uint32 = 0x00005A54 // uint32: user TOC work pointer from CDBTOCWRITE
	scdBIOSSubTOCFirst    uint32 = 0x00005A58 // byte: first track number (1..99)
	scdBIOSSubTOCLast     uint32 = 0x00005A59 // byte: last track number (1..99)
	scdBIOSSubTOCValid    uint32 = 0x00005A5A // byte: 1 if TOC populated
	scdBIOSSubScanMode    uint32 = 0x00005A5B // byte: 0=normal, 1=FF, 2=FR
	scdBIOSSubLEDMode     uint32 = 0x00005A5C // uint16: LED mode from LEDSET ($0095)
	scdBIOSSubTOCScanNext uint32 = 0x00005A5E // byte: next track# for TOC scan (0=done, $FF=query lead-out)
	scdBIOSSubCDCFIFOHead uint32 = 0x00005A5F // byte: CDC 4-sector FIFO read index (0..3)
	scdBIOSSubCDCFIFOTail uint32 = 0x00005A60 // byte: CDC 4-sector FIFO write index (0..3)
	scdBIOSSubCDCFIFOCnt  uint32 = 0x00005A61 // byte: CDC 4-sector FIFO count (0..4)
	scdBIOSSubAbsTime     uint32 = 0x00005A64 // uint32: last CDD absolute time (BCD mm:ss:ff:flag)
	scdBIOSSubRelTime     uint32 = 0x00005A68 // uint32: last CDD relative time (BCD mm:ss:ff:flag)
	scdBIOSSubLeadOut     uint32 = 0x00005A6C // uint32: disc lead-out start time (BCD mm:ss:ff:00)
	scdBIOSSubFaderTarg   uint32 = 0x00005A70 // uint16: target volume ($0000..$0400) for stepped FDRCHG
	scdBIOSSubFaderStep   uint32 = 0x00005A72 // uint16: per-75Hz-tick fader step rate (0=idle)
	scdBIOSSubAudioStart  uint32 = 0x00005A74 // uint32: active CD-DA track start MSF (M_bcd<<24|S_bcd<<16|F_bcd<<8)
	scdBIOSSubAudioEnd    uint32 = 0x00005A78 // uint32: active CD-DA track end MSF (next track start, or 0 for lead-out)
	scdBIOSSubAudioActive uint32 = 0x00005A7C // byte: 1 once active playback inside track bounds observed
	scdBIOSSubCDBStatBuf  uint32 = 0x00005A80 // 32-byte status struct returned by CDBSTAT ($5A80..$5A9F)
	scdBIOSSubCDCFIFOBuf  uint32 = 0x00005AA0 // 32-byte 4-entry CDC sector FIFO ($5AA0..$5ABF: 4x[hdr.L, pt.W, 0.W])
	scdBIOSSubInitialSSP  uint32 = 0x00005F00 // Sub-CPU BIOS stack top (pre-decrements below $5F00 jump table; 1024 B headroom above $5AFF)

	// Red Book CD-DA playback modes stored in scdBIOSSubCDDAudioLp.
	scdAudioModeContinuous = 0 // MSCPLAY ($0011): play continuously until disc lead-out
	scdAudioModeSingleStop = 1 // MSCPLAY1 ($0012): play single track and stop
	scdAudioModeSingleLoop = 2 // MSCPLAYR ($0013): play single track and loop

	// Full _CDBIOS function codes supported by the clean-room BIOS
	// (complementing constants in segacd_boot.go).
	cdBIOSMSCScanFF   = 0x0005
	cdBIOSMSCScanFR   = 0x0006
	cdBIOSMSCScanOff  = 0x0007
	cdBIOSROMPauseOn  = 0x0008
	cdBIOSROMPauseOff = 0x0009
	cdBIOSDRVOpen     = 0x000F
	cdBIOSDRVInit     = 0x0010
	cdBIOSMSCPlay     = 0x0011
	cdBIOSMSCPlayT    = 0x0014
	cdBIOSMSCSeek     = 0x0015
	cdBIOSMSCSeekT    = 0x0016
	cdBIOSROMRead     = 0x0017
	cdBIOSROMSeek     = 0x0018
	cdBIOSMSCSeek1    = 0x0019
	cdBIOSROMReadE    = 0x0021
	cdBIOSCDBChk      = 0x0080
	cdBIOSCDBStat     = 0x0081
	cdBIOSCDBTOCWrite = 0x0082
	cdBIOSCDBTOCRead  = 0x0083
	cdBIOSCDBPause    = 0x0084
	scdBIOSFDRSet     = 0x0085
	scdBIOSFDRChg     = 0x0086
	cdBIOSCDCStart    = 0x0087
	cdBIOSCDCStartP   = 0x0088
	cdBIOSCDCStop     = 0x0089
	cdBIOSSCDInit     = 0x008E
	cdBIOSSCDStart    = 0x008F
	cdBIOSSCDStop     = 0x0090
	cdBIOSSCDStat     = 0x0091
	cdBIOSSCDRead     = 0x0092
	cdBIOSSCDPQ       = 0x0093
	cdBIOSSCDPQL      = 0x0094
	cdBIOSLEDSet      = 0x0095

	// Full _BURAM function codes and clean-room 8 KB Backup RAM filesystem constants.
	buramInit          = 0x0000
	buramStat          = 0x0001
	buramSearch        = 0x0002
	buramDelete        = 0x0005
	buramFormat        = 0x0006
	buramDir           = 0x0007
	buramVerify        = 0x0008
	buramTotalBlocks   = 125 // 125 x 64 = 8000 data bytes (blocks 3..127)
	buramMaxFiles      = 10  // 10 directory entries x 16 bytes = 160 bytes
	buramSuperBytes    = 16  // bytes 0..15: "CBUR" + metadata
	buramDirEntryBytes = 16  // [0..10] name, [11] flag, [12..13] blocks, [14..15] startBlock
	buramDataOffset    = 192 // 3 x 64-byte header+directory blocks
)

// BuildCleanRoomSegaCDBIOS generates a 100% clean-room, 128 KB (0x20000 bytes)
// universal Sega CD BIOS ROM containing zero copyrighted Sega bytes.
//
// It boots any Sega CD ISO-9660 disc image across US/EU/JP regions without a
// proprietary region security check, drives real Gate Array / CDD / LC89510 CDC
// / Backup RAM hardware on emulators such as BlastEm, and implements the
// standard _CDBIOS ($005F22) and _BURAM ($005F16) Sub-CPU BIOS entry points.
func BuildCleanRoomSegaCDBIOS() ([]byte, error) {
	mainCode, mainRTEAddr, err := buildCleanRoomMainBIOS()
	if err != nil {
		return nil, err
	}
	if int(scdBIOSMainCodeBase)+len(mainCode) > scdBIOSMainSubImageOff {
		return nil, fmt.Errorf("rom: clean-room Main BIOS code (%d B) overlaps embedded Sub BIOS at $%X", len(mainCode), scdBIOSMainSubImageOff)
	}

	subImage, err := buildCleanRoomSubBIOS()
	if err != nil {
		return nil, err
	}
	if len(subImage) != scdBIOSSubImageSize {
		return nil, fmt.Errorf("rom: clean-room Sub BIOS size %d != %d", len(subImage), scdBIOSSubImageSize)
	}

	bios := make([]byte, SegaCDBIOSExpectedSize)

	// 1. Main-CPU 68000 vector table ($000000-$0000FF):
	//    Route Level 2 Ext ($FFFD00), Level 6 V-Int ($FFFD06), Level 4 H-Int ($FFFD0C),
	//    and TRAP #0..#15 ($FFFD18 + n*6) through the standard Sega CD RAM jump table.
	binary.BigEndian.PutUint32(bios[0:4], SegaCDInitialSSP)
	binary.BigEndian.PutUint32(bios[4:8], scdBIOSMainCodeBase)
	for i := 2; i < mdVectorCount; i++ {
		vec := mainRTEAddr
		switch {
		case i == 26: // Level 2 External Interrupt
			vec = scdBIOSExtJump // $00FFFD00
		case i == mdVecHBlankIndex:
			vec = scdBIOSHintJump // $00FFFD0C
		case i == mdVecVBlankIndex:
			vec = scdBIOSVintJump // $00FFFD06
		case i >= 32 && i < 32+scdBIOSTrapCount: // TRAP #0..#15
			vec = scdBIOSTrap0Jump + uint32(i-32)*6
		}
		binary.BigEndian.PutUint32(bios[i*4:i*4+4], vec)
	}

	// 2. Standard Mega Drive ROM header ($000100-$0001FF).
	hdrCfg := MegaDriveConfig{
		Copyright:     mdHeaderDefaultCopy,
		DomesticTitle: "CHIBITEN UNIVERSAL CD BIOS",
		OverseasTitle: "CHIBITEN UNIVERSAL CD BIOS",
		Serial:        "BR 00000000-00",
		Region:        "JUE",
	}
	if err := writeSegaHeader(bios[MDHeaderOffset:MDHeaderOffset+MDHeaderSize], hdrCfg, uint32(SegaCDBIOSExpectedSize-1), false); err != nil {
		return nil, err
	}

	// 3. Main-CPU bootloader at $000400 and embedded Sub-CPU BIOS at $010000.
	copy(bios[scdBIOSMainCodeBase:], mainCode)
	copy(bios[scdBIOSMainSubImageOff:], subImage)
	if err := installMainBIOSCompatStubs(bios); err != nil {
		return nil, err
	}

	// 4. Patch valid 16-bit big-endian ROM checksum at $00018E.
	checksum := ComputeChecksum(bios)
	binary.BigEndian.PutUint16(bios[0x018E:0x0190], checksum)
	return bios, nil
}

// BuildCleanRoomSegaCDBIOSWithUI links a compiled Main-CPU UI unit (such as
// internal/bios/cdbios) directly into a 128 KB (0x20000 bytes) clean-room universal
// Sega CD BIOS ROM at $000500-$00FFFF, alongside the boot stub ($000400),
// Main-CPU compatibility vectors ($000280/$00028C/$000364/$000368), 24 KB
// clean-room Sub-CPU BIOS ($010000-$015FFF), and Main UI boot helpers ($016000+).
func BuildCleanRoomSegaCDBIOSWithUI(unit *m68k.CompiledUnit) ([]byte, error) {
	if unit == nil {
		return nil, errors.New("rom: Main UI CompiledUnit is nil")
	}

	const uiCodeBase uint32 = 0x00000500 // Reserves $0200..$03FF for Main BIOS vectors and $0400..$04FF for boot stub
	hasHBlank := unit.HBlankSymbol != ""
	stub, err := emitBootStubHeaderWithSSP(len(unit.Data) > 0, unit.BSSSize > 0, hasHBlank, SegaCDInitialSSP)
	if err != nil {
		return nil, err
	}
	if scdBIOSMainCodeBase+uint32(len(stub.bytes)) > uiCodeBase {
		return nil, fmt.Errorf("rom: BIOS UI boot stub (%d B) overlaps UI code at $%X", len(stub.bytes), uiCodeBase)
	}

	linked, err := m68k.LinkWithConfig(unit, m68k.LinkConfig{
		CodeBase:   uiCodeBase,
		WRAMBase:   MDWRAMDataStart,
		CodeMaxEnd: scdBIOSMainSubImageOff,
		WRAMMaxEnd: scdBIOSExtJump,
	})
	if err != nil {
		return nil, fmt.Errorf("rom: link BIOS Main UI: %w", err)
	}
	payloadEnd := int(linked.ROMDataBase) + len(linked.Data)
	if payloadEnd > scdBIOSMainSubImageOff {
		return nil, fmt.Errorf("rom: linked BIOS Main UI (%d B) exceeds 64 KB limit before embedded Sub BIOS at $%X", payloadEnd, scdBIOSMainSubImageOff)
	}

	if len(linked.Data) > 0 {
		binary.BigEndian.PutUint32(stub.bytes[stub.romDataOff:stub.romDataOff+4], linked.ROMDataBase)
		binary.BigEndian.PutUint32(stub.bytes[stub.wramDataOff:stub.wramDataOff+4], linked.WRAMDataBase)
		binary.BigEndian.PutUint16(stub.bytes[stub.dataCountOff:stub.dataCountOff+2], uint16(len(linked.Data)/2-1))
	}
	if linked.BSSSize > 0 {
		binary.BigEndian.PutUint32(stub.bytes[stub.wramBSSOff:stub.wramBSSOff+4], linked.WRAMBSSBase)
		binary.BigEndian.PutUint16(stub.bytes[stub.bssCountOff:stub.bssCountOff+2], uint16(linked.BSSSize/2-1))
	}
	binary.BigEndian.PutUint32(stub.bytes[stub.entryOff:stub.entryOff+4], linked.EntryAddr)
	if hasHBlank {
		binary.BigEndian.PutUint32(stub.bytes[stub.hblankCallOff:stub.hblankCallOff+4], linked.HBlankAddr)
	}

	subImage, err := buildCleanRoomSubBIOS()
	if err != nil {
		return nil, err
	}
	if len(subImage) != scdBIOSSubImageSize {
		return nil, fmt.Errorf("rom: clean-room Sub BIOS size %d != %d", len(subImage), scdBIOSSubImageSize)
	}

	bios := make([]byte, SegaCDBIOSExpectedSize)

	// 1. Main-CPU 68000 vector table ($000000-$0000FF):
	//    Reset PC routes through entryTramp ($016300) which installs the UI's
	//    H-Int/V-Int ISRs into the standard Sega CD RAM jump table ($FFFD06/$FFFD0C).
	defaultISR := scdBIOSMainCodeBase + uint32(stub.rteOff)
	uiHInt := defaultISR
	if hasHBlank {
		uiHInt = scdBIOSMainCodeBase + uint32(stub.hblankISROff)
	}
	uiVInt := scdBIOSMainCodeBase + uint32(stub.vblankISROff)

	binary.BigEndian.PutUint32(bios[0:4], SegaCDInitialSSP)
	binary.BigEndian.PutUint32(bios[4:8], scdBIOSUIEntryTrampOff)
	for i := 2; i < mdVectorCount; i++ {
		vec := defaultISR
		switch {
		case i == 26: // Level 2 External Interrupt
			vec = scdBIOSExtJump // $00FFFD00
		case i == mdVecHBlankIndex:
			vec = scdBIOSHintJump // $00FFFD0C
		case i == mdVecVBlankIndex:
			vec = scdBIOSVintJump // $00FFFD06
		case i >= 32 && i < 32+scdBIOSTrapCount: // TRAP #0..#15
			vec = scdBIOSTrap0Jump + uint32(i-32)*6
		}
		binary.BigEndian.PutUint32(bios[i*4:i*4+4], vec)
	}

	// 2. Clean-room BIOS header ($000100-$0001FF) covering full 128 KB.
	hdrCfg := MegaDriveConfig{
		Copyright:     mdHeaderDefaultCopy,
		DomesticTitle: "CHIBITEN UNIVERSAL CD BIOS",
		OverseasTitle: "CHIBITEN UNIVERSAL CD BIOS",
		Serial:        "BR 00000000-00",
		Region:        "JUE",
	}
	if err := writeSegaHeader(bios[MDHeaderOffset:MDHeaderOffset+MDHeaderSize], hdrCfg, uint32(SegaCDBIOSExpectedSize-1), false); err != nil {
		return nil, err
	}

	// 3. Emit boot stub ($000400), linked UI sections ($000500+), Sub-CPU BIOS ($010000),
	//    UI helpers ($016000+), and Main-CPU compatibility vectors ($0280/$028C/$0364/$0368).
	copy(bios[scdBIOSMainCodeBase:], stub.bytes)
	copy(bios[linked.CodeBase:], linked.Code)
	copy(bios[linked.RodataBase:], linked.Rodata)
	copy(bios[linked.ROMDataBase:], linked.Data)
	copy(bios[scdBIOSMainSubImageOff:], subImage)

	initHelper, bootHelper, entryTramp, err := buildBIOSUIHelpers(scdBIOSMainCodeBase, defaultISR, uiHInt, uiVInt)
	if err != nil {
		return nil, err
	}
	if len(initHelper) > scdBIOSUIHelperBootOff-scdBIOSUIHelperInitOff {
		return nil, fmt.Errorf("rom: BIOS UI init helper (%d B) exceeds slot", len(initHelper))
	}
	if len(bootHelper) > scdBIOSUIEntryTrampOff-scdBIOSUIHelperBootOff {
		return nil, fmt.Errorf("rom: BIOS UI boot helper (%d B) exceeds slot", len(bootHelper))
	}
	if len(entryTramp) > scdBIOSMainSetVIntOff-scdBIOSUIEntryTrampOff {
		return nil, fmt.Errorf("rom: BIOS UI entry trampoline (%d B) exceeds slot", len(entryTramp))
	}
	copy(bios[scdBIOSUIHelperInitOff:], initHelper)
	copy(bios[scdBIOSUIHelperBootOff:], bootHelper)
	copy(bios[scdBIOSUIEntryTrampOff:], entryTramp)
	if err := installMainBIOSCompatStubs(bios); err != nil {
		return nil, err
	}

	// 4. Patch valid 16-bit big-endian ROM checksum at $00018E.
	checksum := ComputeChecksum(bios)
	binary.BigEndian.PutUint16(bios[0x018E:0x0190], checksum)
	return bios, nil
}

// subBIOSBuilder coordinates clean-room 68000 code emission for the 24 KB
// Sub-CPU BIOS ($000000-$005FFF) across modular emitter files.
type subBIOSBuilder struct {
	e *m68k.Emitter

	lblSubBoot         m68k.Label
	lblSubDefaultRTE   m68k.Label
	lblSubInt2ISR      m68k.Label
	lblSubCDDISR       m68k.Label
	lblSubCDCISR       m68k.Label
	lblLbaToBCD        m68k.Label
	lblQueuePlayMSF    m68k.Label
	lblQueueSeekMSF    m68k.Label
	lblQueueCDDMSFCmd  m68k.Label
	lblQueueTrackReq   m68k.Label
	lblInitDefaultTOC  m68k.Label
	lblBootReadSectors m68k.Label
	lblSetJmpTbl       m68k.Label
	lblWaitVSync       m68k.Label
	lblCDBIOSBoot      m68k.Label
	lblCDBootStub      m68k.Label
	lblCDBIOSDispatch  m68k.Label
	lblBURAMDispatch   m68k.Label
	lblIntro1MStart    m68k.Label
	lblIntro1MStep     m68k.Label
}

func newSubBIOSBuilder() *subBIOSBuilder {
	e := m68k.NewEmitter()
	return &subBIOSBuilder{
		e:                  e,
		lblSubBoot:         e.NewLabel(),
		lblSubDefaultRTE:   e.NewLabel(),
		lblSubInt2ISR:      e.NewLabel(),
		lblSubCDDISR:       e.NewLabel(),
		lblSubCDCISR:       e.NewLabel(),
		lblLbaToBCD:        e.NewLabel(),
		lblQueuePlayMSF:    e.NewLabel(),
		lblQueueSeekMSF:    e.NewLabel(),
		lblQueueCDDMSFCmd:  e.NewLabel(),
		lblQueueTrackReq:   e.NewLabel(),
		lblInitDefaultTOC:  e.NewLabel(),
		lblBootReadSectors: e.NewLabel(),
		lblSetJmpTbl:       e.NewLabel(),
		lblWaitVSync:       e.NewLabel(),
		lblCDBIOSBoot:      e.NewLabel(),
		lblCDBootStub:      e.NewLabel(),
		lblCDBIOSDispatch:  e.NewLabel(),
		lblBURAMDispatch:   e.NewLabel(),
		lblIntro1MStart:    e.NewLabel(),
		lblIntro1MStep:     e.NewLabel(),
	}
}

// buildCleanRoomSubBIOS builds the 24 KB ($000000-$005FFF) Sub-CPU BIOS binary
// copied into PRG-RAM at boot.
func buildCleanRoomSubBIOS() ([]byte, error) {
	b := newSubBIOSBuilder()
	b.emitBootAndUILoop()
	b.emitISRsAndCDHelpers()
	b.emitSystemCalls()
	b.emitCDBIOS()
	b.emitBURAM()
	b.emitIntro1MHelpers()
	return b.assemble()
}

func (b *subBIOSBuilder) assemble() ([]byte, error) {
	e := b.e
	code, err := e.Bytes()
	if err != nil {
		return nil, fmt.Errorf("rom: clean-room Sub BIOS encode error: %w", err)
	}
	if int(MDBootPC)+len(code) > int(scdBIOSSubSectorBuf) {
		return nil, fmt.Errorf("rom: clean-room Sub BIOS code (%d B) exceeds $0200..$4FFF budget", len(code))
	}

	resolve := func(name string, lbl m68k.Label) (uint32, error) {
		off, err := e.LabelOffset(lbl)
		if err != nil {
			return 0, fmt.Errorf("rom: clean-room Sub BIOS label %s: %w", name, err)
		}
		return MDBootPC + uint32(off), nil
	}

	bootAddr, err := resolve("boot", b.lblSubBoot)
	if err != nil {
		return nil, err
	}
	rteAddr, err := resolve("defaultRTE", b.lblSubDefaultRTE)
	if err != nil {
		return nil, err
	}
	int2Addr, err := resolve("int2ISR", b.lblSubInt2ISR)
	if err != nil {
		return nil, err
	}
	cddAddr, err := resolve("cddISR", b.lblSubCDDISR)
	if err != nil {
		return nil, err
	}
	cdcAddr, err := resolve("cdcISR", b.lblSubCDCISR)
	if err != nil {
		return nil, err
	}
	setJmpTblAddr, err := resolve("setJmpTbl", b.lblSetJmpTbl)
	if err != nil {
		return nil, err
	}
	waitVSyncAddr, err := resolve("waitVSync", b.lblWaitVSync)
	if err != nil {
		return nil, err
	}
	cdBootAddr, err := resolve("cdBootStub", b.lblCDBootStub)
	if err != nil {
		return nil, err
	}
	cdBIOSAddr, err := resolve("cdBIOSDispatch", b.lblCDBIOSDispatch)
	if err != nil {
		return nil, err
	}
	cdBIOSBootAddr, err := resolve("cdBIOSBoot", b.lblCDBIOSBoot)
	if err != nil {
		return nil, err
	}
	buramAddr, err := resolve("buramDispatch", b.lblBURAMDispatch)
	if err != nil {
		return nil, err
	}

	img := make([]byte, scdBIOSSubImageSize)

	// 1. Sub-CPU 68000 Vector Table ($000000-$0000FF).
	binary.BigEndian.PutUint32(img[0:4], scdBIOSSubInitialSSP)
	binary.BigEndian.PutUint32(img[4:8], bootAddr)
	for i := 2; i < mdVectorCount; i++ {
		vec := rteAddr
		switch i {
		case 26: // Level 2 INT2 from Main-CPU
			vec = int2Addr
		case 28: // Level 4 CDD Interrupt
			vec = cddAddr
		case 29: // Level 5 CDC Interrupt
			vec = cdcAddr
		}
		binary.BigEndian.PutUint32(img[i*4:i*4+4], vec)
	}

	// 2. Sub-CPU BIOS code at $000200.
	copy(img[MDBootPC:], code)

	// 3. Complete standard Sub-CPU BIOS jump table ($005F00-$005F2D).
	for _, jmp := range []struct {
		slot   uint32
		target uint32
	}{
		{scdSubBIOSReset, bootAddr},        // $005F00 _BIOSRESET
		{scdSubSetJmpTbl, setJmpTblAddr},   // $005F0A _SETJMPTBL
		{scdSubWaitVSync, waitVSyncAddr},   // $005F10 _WAITVSYNC
		{scdSubBURAM, buramAddr},           // $005F16 _BURAM
		{scdSubCDStatJmp, cdBootAddr},      // $005F1C _CDBOOT
		{scdSubCDBIOS, cdBIOSAddr},         // $005F22 _CDBIOS
		{scdSubCDBIOSBoot, cdBIOSBootAddr}, // $005F28 _CDBIOSBOOT
	} {
		binary.BigEndian.PutUint16(img[jmp.slot:jmp.slot+2], 0x4EF9) // JMP abs.l
		binary.BigEndian.PutUint32(img[jmp.slot+2:jmp.slot+6], jmp.target)
	}

	// Default $005F34 (_USERCALL2) to RTS ($4E75) until SP_INT2 or game patches it.
	binary.BigEndian.PutUint16(img[scdSubUserCall2:scdSubUserCall2+2], 0x4E75)

	return img, nil
}

func emitCDCRegWrite(e *m68k.Emitter, reg, val uint8) {
	_ = e.Move(m68k.SizeB, m68k.Imm(uint32(reg)), m68k.AbsL(scdBIOSSubCDCRS0))
	_ = e.Move(m68k.SizeB, m68k.Imm(uint32(val)), m68k.AbsL(scdBIOSSubCDCRS1))
}

func emitBinToBCDByte(e *m68k.Emitter, reg, tmp m68k.DReg) {
	_ = e.DivU(m68k.Imm(10), reg) // reg.W = tens, high word = ones
	_ = e.Move(m68k.SizeL, m68k.Dn(reg), m68k.Dn(tmp))
	_ = e.Swap(tmp)
	_ = e.LslImm(m68k.SizeW, 4, reg)
	_ = e.Or(m68k.SizeB, m68k.Dn(tmp), m68k.Dn(reg))
	_ = e.AndI(m68k.SizeL, 0xFF, m68k.Dn(reg))
}

func emitClearAudioTrackState(e *m68k.Emitter) {
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDAudioLp))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubAudioActive))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdBIOSSubAudioEnd))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubScanMode))
}

func emitQueueSimpleCDDCmd(e *m68k.Emitter, cmd uint8, clearState bool) {
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Move(m68k.SizeB, m68k.Imm(uint32(cmd)), m68k.AbsL(scdBIOSSubCDDCmd+0))
	for i := 1; i <= 8; i++ {
		_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+uint32(i)))
	}
	if clearState {
		emitResetCDCFIFO(e)
		emitClearAudioTrackState(e)
		_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDState))
	}
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
}
