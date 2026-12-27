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

//go:build chibiten_scd_sub

package mcd

import (
	"unsafe"

	"github.com/danicat/chibiten/internal/hal/reg"
)

const (
	asicWaitLimit   uint32 = 0x00100000
	subWaitLimit    uint32 = 0x00400000
	isoPVDSectorLBA uint32 = 16

	// _CDBIOS function codes ($005F22).
	cdBIOSMSCStop     uint16 = 0x0002
	cdBIOSMSCPauseOn  uint16 = 0x0003
	cdBIOSMSCPauseOff uint16 = 0x0004
	cdBIOSFDRSet      uint16 = 0x0085
	cdBIOSFDRChg      uint16 = 0x0086
	cdBIOSMSCPlay1    uint16 = 0x0012
	cdBIOSMSCPlayR    uint16 = 0x0013
	cdBIOSROMReadN    uint16 = 0x0020
	cdBIOSCDCStat     uint16 = 0x008A
	cdBIOSCDCRead     uint16 = 0x008B
	cdBIOSCDCTrn      uint16 = 0x008C
	cdBIOSCDCAck      uint16 = 0x008D

	// _BURAM function codes ($005F16).
	buramInitFn   uint16 = 0x0000
	buramReadFn   uint16 = 0x0003
	buramWriteFn  uint16 = 0x0004
	buramFormatFn uint16 = 0x0006
)

var (
	// Shadow of write-only RF5C164 CDIS register ($FF0011); 0xFF = all 8 channels off.
	subPCMCDISShadow uint8 = 0xFF
	// Sub-RAM staging and BIOS work buffers for _BURAM (zero Word RAM footprint;
	// dead-code eliminated when SubReadBURAM / SubWriteBURAM are unused).
	subBURAMInited  bool
	subBURAMWorkBuf [0x640]byte
	subBURAMBuf     [BackupRAMUsableSize]byte
)

// callSubCDBIOSAsm invokes _CDBIOS ($005F22) using arguments stored in SubBIOSCallBlockAddr ($008050).
// Saves/restores D0-D7/A0-A6 so Go compiler register allocation is never clobbered.
//
//go:noinline
//chibiten:asm
func callSubCDBIOSAsm() {
	reg.EmitM68k(
		0x48E7, 0xFFFE, // MOVEM.L D0-D7/A0-A6, -(SP)
		0x3039, 0x0000, 0x8050, // MOVE.W ($00008050).L, D0
		0x2239, 0x0000, 0x8054, // MOVE.L ($00008054).L, D1
		0x2079, 0x0000, 0x8058, // MOVEA.L ($00008058).L, A0
		0x2279, 0x0000, 0x805C, // MOVEA.L ($0000805C).L, A1
		0x4EB9, 0x0000, 0x5F22, // JSR ($00005F22).L (_CDBIOS)
		0x55C2,         // SCS D2
		0x0242, 0x0001, // ANDI.W #$0001, D2
		0x33C2, 0x0000, 0x8052, // MOVE.W D2, ($00008052).L
		0x23C0, 0x0000, 0x8060, // MOVE.L D0, ($00008060).L
		0x23C1, 0x0000, 0x8064, // MOVE.L D1, ($00008064).L
		0x4CDF, 0x7FFF, // MOVEM.L (SP)+, D0-D7/A0-A6
	)
}

// callSubBURAMAsm invokes _BURAM ($005F16) using arguments stored in SubBIOSCallBlockAddr ($008050).
//
//go:noinline
//chibiten:asm
func callSubBURAMAsm() {
	reg.EmitM68k(
		0x48E7, 0xFFFE, // MOVEM.L D0-D7/A0-A6, -(SP)
		0x3039, 0x0000, 0x8050, // MOVE.W ($00008050).L, D0
		0x2239, 0x0000, 0x8054, // MOVE.L ($00008054).L, D1
		0x2079, 0x0000, 0x8058, // MOVEA.L ($00008058).L, A0
		0x2279, 0x0000, 0x805C, // MOVEA.L ($0000805C).L, A1
		0x4EB9, 0x0000, 0x5F16, // JSR ($00005F16).L (_BURAM)
		0x55C2,         // SCS D2
		0x0242, 0x0001, // ANDI.W #$0001, D2
		0x33C2, 0x0000, 0x8052, // MOVE.W D2, ($00008052).L
		0x23C0, 0x0000, 0x8060, // MOVE.L D0, ($00008060).L
		0x23C1, 0x0000, 0x8064, // MOVE.L D1, ($00008064).L
		0x4CDF, 0x7FFF, // MOVEM.L (SP)+, D0-D7/A0-A6
	)
}

func subCallCDBIOS(fn uint16, d1, a0, a1 uint32) (outD0, outD1 uint32, carry bool) {
	reg.Write16(SubBIOSCallBlockAddr+0, fn)
	reg.Write16(SubBIOSCallBlockAddr+2, 0)
	reg.Write32(SubBIOSCallBlockAddr+4, d1)
	reg.Write32(SubBIOSCallBlockAddr+8, a0)
	reg.Write32(SubBIOSCallBlockAddr+12, a1)
	callSubCDBIOSAsm()
	return reg.Read32(SubBIOSCallBlockAddr + 16), reg.Read32(SubBIOSCallBlockAddr + 20), reg.Read16(SubBIOSCallBlockAddr+2) != 0
}

func subCallBURAM(fn uint16, a0, a1 uint32) (outD0, outD1 uint32, carry bool) {
	reg.Write16(SubBIOSCallBlockAddr+0, fn)
	reg.Write16(SubBIOSCallBlockAddr+2, 0)
	reg.Write32(SubBIOSCallBlockAddr+4, 0)
	reg.Write32(SubBIOSCallBlockAddr+8, a0)
	reg.Write32(SubBIOSCallBlockAddr+12, a1)
	callSubBURAMAsm()
	return reg.Read32(SubBIOSCallBlockAddr + 16), reg.Read32(SubBIOSCallBlockAddr + 20), reg.Read16(SubBIOSCallBlockAddr+2) != 0
}

// SubSetLEDs sets the Mega-CD front-panel Red and Green status LEDs via $FF8000.
func SubSetLEDs(red, green bool) error {
	var v uint8
	if green {
		v |= 1 << 0
	}
	if red {
		v |= 1 << 1
	}
	reg.Write8(SubRegLED, v)
	return nil
}

// SubReturnWordRAM returns Word RAM to Main-CPU (setting RET=1 in 2M mode)
// or swaps the active 1M banks (toggling RET in 1M/1M mode).
func SubReturnWordRAM() error {
	cur := reg.Read8(SubRegMemModeByte)
	if (cur & uint8(MemMode1M)) != 0 {
		reg.Write8(SubRegMemModeByte, cur^uint8(MemModeRET))
	} else {
		reg.Write8(SubRegMemModeByte, cur|uint8(MemModeRET))
	}
	return nil
}

// SubHasWordRAM reports whether Sub-CPU currently owns Word RAM in 2M mode (RET == 0).
func SubHasWordRAM() bool {
	return (reg.Read8(SubRegMemModeByte) & uint8(MemModeRET)) == 0
}

// SubWordRAMMode returns the active hardware Word RAM mode from bit 2 of $FF8003.
func SubWordRAMMode() WordRAMMode {
	if (reg.Read8(SubRegMemModeByte) & uint8(MemMode1M)) != 0 {
		return WordRAM1M
	}
	return WordRAM2M
}

// SubWordRAMBank returns bit 0 (RET) of $FF8003 (0 or 1).
func SubWordRAMBank() uint8 {
	return reg.Read8(SubRegMemModeByte) & uint8(MemModeRET)
}

// SubWordRAMBase returns the active Sub-CPU Word RAM base address ($0C0000 in 1M, $080000 in 2M).
func SubWordRAMBase() uint32 {
	if SubWordRAMMode() == WordRAM1M {
		return SubWordRAM1MBase
	}
	return SubWordRAM2MBase
}

// SubSetWordRAMMode sets Word RAM to 2M (0) or 1M (1) mode via MODE bit 2 of $FF8003.
// If hardware is already in the requested mode, returns immediately without touching
// $FF8003 so concurrent Main DMNA=1 (RET=0) handoffs are never clobbered.
// When transitioning from 1M -> 2M, RET is set to 1 so hardware settles deterministically
// in Main-owned 2M mode before Main asserts DMNA=1.
func SubSetWordRAMMode(mode WordRAMMode) error {
	cur := reg.Read8(SubRegMemModeByte)
	if mode == WordRAM1M {
		if (cur & uint8(MemMode1M)) != 0 {
			return nil
		}
		cur |= uint8(MemMode1M)
	} else if mode == WordRAM2M {
		if (cur & uint8(MemMode1M)) == 0 {
			return nil
		}
		cur = (cur &^ uint8(MemMode1M)) | uint8(MemModeRET)
	} else {
		return ErrInvalidArg
	}
	reg.Write8(SubRegMemModeByte, cur)
	return nil
}

// SubPRGCacheRange returns the free Sub-CPU PRG-RAM asset cache window (baseAddr, capacity)
// published by the SUB.BIN boot stub at $008040/$008044, or (0, 0) if the header is invalid.
func SubPRGCacheRange() (baseAddr, capacity uint32) {
	if reg.Read32(SubHeaderMagicAddr) == SubHeaderMagic {
		base := reg.Read32(SubHeaderCacheBase)
		end := reg.Read32(SubHeaderCacheEnd)
		if base >= DualSubBaseAddr && end >= base && end <= PRGStreamEnd {
			return base, end - base
		}
	}
	return 0, 0
}

// SubReadSectors reads count 2048-byte ISO-9660 sectors starting at lba directly
// into Sub-CPU memory at dstAddr using native LC89510 Hardware CDC DMA:
//   - DD=5 for 8-byte-aligned PRG-RAM ($006000..$07DFFF)
//   - DD=7 for 8-byte-aligned 2M ($080000..$0BFFFF) or 1M ($0C0000..$0DFFFF) Word RAM
//   - DD=3 + _CDBIOS CDCTRN fallback for even non-8-byte-aligned destinations
func SubReadSectors(lba uint32, count uint16, dstAddr uint32) error {
	if count == 0 {
		return nil
	}
	byteLen := uint32(count) * CDSectorBytes
	var dd uint8
	var dmaBase uint32
	var regionEnd uint32
	switch {
	case dstAddr >= SPBaseAddr && dstAddr < DualSubDefaultCacheEnd:
		dd = 0x05
		dmaBase = 0
		regionEnd = DualSubDefaultCacheEnd
	case dstAddr >= SubWordRAM2MBase && dstAddr < SubWordRAM2MBase+WordRAM2MSize:
		dd = 0x07
		dmaBase = SubWordRAM2MBase
		regionEnd = SubWordRAM2MBase + WordRAM2MSize
	case dstAddr >= SubWordRAM1MBase && dstAddr < SubWordRAM1MBase+WordRAM1MBankSize:
		dd = 0x07
		dmaBase = SubWordRAM1MBase
		regionEnd = SubWordRAM1MBase + WordRAM1MBankSize
	default:
		return ErrInvalidArg
	}
	if byteLen > regionEnd-dstAddr {
		return ErrInvalidArg
	}
	if (dstAddr & 7) != 0 {
		if (dstAddr & 1) != 0 {
			return ErrInvalidArg
		}
		dd = 0x03
	}

	reg.Write32(SubScratchParamsAddr+0, lba)
	reg.Write32(SubScratchParamsAddr+4, uint32(count))
	if _, _, carry := subCallCDBIOS(cdBIOSROMReadN, 0, SubScratchParamsAddr, 0); carry {
		return ErrIPCCommandFailed
	}

	curDst := dstAddr
	for s := uint16(0); s < count; s++ {
		ready := false
		for i := uint32(0); i < subWaitLimit; i++ {
			_, _, carry := subCallCDBIOS(cdBIOSCDCStat, 0, 0, 0)
			if !carry {
				ready = true
				break
			}
			reg.Nop()
		}
		if !ready {
			return ErrIPCTimeout
		}

		if dd != 0x03 {
			reg.Write8(SubRegCDCMode, dd)
			reg.Write16(SubRegCDCDMAAddr, uint16((curDst-dmaBase)>>3))
			readOK := false
			for i := uint32(0); i < subWaitLimit; i++ {
				_, _, carry := subCallCDBIOS(cdBIOSCDCRead, 0, 0, 0)
				if !carry {
					readOK = true
					break
				}
				reg.Nop()
			}
			if !readOK {
				return ErrIPCTimeout
			}
			edtOK := false
			for i := uint32(0); i < subWaitLimit; i++ {
				if (reg.Read8(SubRegCDCMode) & 0x80) != 0 {
					edtOK = true
					break
				}
				reg.Nop()
			}
			if !edtOK {
				return ErrIPCTimeout
			}
		} else {
			reg.Write8(SubRegCDCMode, 0x03)
			readOK := false
			for i := uint32(0); i < subWaitLimit; i++ {
				_, _, carry := subCallCDBIOS(cdBIOSCDCRead, 0, 0, 0)
				if !carry {
					readOK = true
					break
				}
				reg.Nop()
			}
			if !readOK {
				return ErrIPCTimeout
			}
			if _, _, carry := subCallCDBIOS(cdBIOSCDCTrn, 0, curDst, SubScratchHeaderAddr); carry {
				return ErrIPCCommandFailed
			}
		}

		_, _, _ = subCallCDBIOS(cdBIOSCDCAck, 0, 0, 0)
		curDst += CDSectorBytes
	}
	return nil
}

func subScanISODirSector(bufAddr uint32, target [12]byte) (ISOFileInfo, bool) {
	var info ISOFileInfo
	pos := uint32(0)
	for pos < CDSectorBytes {
		recLen := uint32(reg.Read8(bufAddr + pos))
		if recLen == 0 {
			break
		}
		if recLen < 33 || pos+recLen > CDSectorBytes {
			break
		}
		flags := reg.Read8(bufAddr + pos + 25)
		if (flags & 0x02) == 0 { // skip directory entries
			idLen := uint32(reg.Read8(bufAddr + pos + 32))
			if 33+idLen > recLen {
				pos += recLen
				continue
			}
			matched := true
			hitSemi := false
			for i := uint32(0); i < 12; i++ {
				var rc byte = ' '
				if !hitSemi && i < idLen {
					c := reg.Read8(bufAddr + pos + 33 + i)
					if c == ';' {
						hitSemi = true
					} else {
						rc = c
					}
				}
				tc := target[i]
				if tc == 0 {
					tc = ' '
				}
				if rc != tc {
					matched = false
					break
				}
			}
			if matched {
				info.LBA = reg.Read32(bufAddr + pos + 6)
				info.Size = reg.Read32(bufAddr + pos + 14)
				return info, true
			}
		}
		pos += recLen
	}
	return info, false
}

// SubFindISOFile locates an ISO-9660 8.3 root directory entry directly on Sub-CPU.
// Reuses the Boot SP cached root directory sector ($007840) when warm (0 CD seeks).
func SubFindISOFile(name string) (ISOFileInfo, error) {
	var info ISOFileInfo
	if len(name) == 0 {
		return info, ErrInvalidArg
	}
	target := UnpackFilename12(PackFilename12(name))

	state := reg.Read8(SubDirCacheStateAddr)
	if state == 1 {
		if found, ok := subScanISODirSector(SubDirCacheBufAddr, target); ok {
			return found, nil
		}
		return info, ErrFileNotFound
	}

	var dirLBA uint32
	var dirSecs uint16
	if state == 2 {
		dirLBA = reg.Read32(SubDirCacheLBAAddr)
		dirSecs = reg.Read16(SubDirCacheSecsAddr)
	} else {
		// Cold path: read Primary Volume Descriptor at LBA 16 once.
		if err := SubReadSectors(isoPVDSectorLBA, 1, SubScratchSectorAddr); err != nil {
			return info, err
		}
		dirLBA = reg.Read32(SubScratchSectorAddr + 162)
		dirSize := reg.Read32(SubScratchSectorAddr + 170)
		if dirSize == 0 {
			return info, ErrFileNotFound
		}
		dirSecs = uint16((dirSize + CDSectorBytes - 1) >> 11)
		reg.Write32(SubDirCacheLBAAddr, dirLBA)
		reg.Write16(SubDirCacheSecsAddr, dirSecs)
		if dirSecs == 1 {
			if err := SubReadSectors(dirLBA, 1, SubDirCacheBufAddr); err != nil {
				return info, err
			}
			reg.Write8(SubDirCacheStateAddr, 1)
			if found, ok := subScanISODirSector(SubDirCacheBufAddr, target); ok {
				return found, nil
			}
			return info, ErrFileNotFound
		}
		reg.Write8(SubDirCacheStateAddr, 2)
	}

	for s := uint16(0); s < dirSecs; s++ {
		if err := SubReadSectors(dirLBA+uint32(s), 1, SubScratchSectorAddr); err != nil {
			return info, err
		}
		if found, ok := subScanISODirSector(SubScratchSectorAddr, target); ok {
			return found, nil
		}
	}
	return info, ErrFileNotFound
}

// SubCopyToWordRAM copies byteLen bytes from Sub-CPU memory (srcAddr) into
// Sub-CPU Word RAM. wordRAMDstAddr may be either a relative Word RAM byte offset
// (auto-mapped to $0C0000+ in 1M mode or $080000+ in 2M mode) or an absolute
// Sub-68K Word RAM address ($080000..$0BFFFF or $0C0000..$0DFFFF).
func SubCopyToWordRAM(srcAddr, wordRAMDstAddr, byteLen uint32) error {
	dst, err := ResolveSubWordRAMDst(SubWordRAMMode(), wordRAMDstAddr, byteLen)
	if err != nil {
		return err
	}
	if ((srcAddr | dst) & 1) == 0 {
		nLong := byteLen >> 2
		for i := uint32(0); i < nLong; i++ {
			off := i << 2
			reg.Write32(dst+off, reg.Read32(srcAddr+off))
		}
		tail := nLong << 2
		for tail < byteLen {
			reg.Write8(dst+tail, reg.Read8(srcAddr+tail))
			tail++
		}
		return nil
	}
	for i := uint32(0); i < byteLen; i++ {
		reg.Write8(dst+i, reg.Read8(srcAddr+i))
	}
	return nil
}

// SubWriteWordRAM2M writes src directly into Sub-CPU 2M Word RAM at offset ($080000+offset).
func SubWriteWordRAM2M(offset uint32, src string) {
	base := WordRAM2MAddrSub(offset)
	n := uint32(len(src))
	if (base & 1) == 0 {
		i := uint32(0)
		for ; i+1 < n; i += 2 {
			w := (uint16(src[i]) << 8) | uint16(src[i+1])
			reg.Write16(base+i, w)
		}
		if i < n {
			reg.Write8(base+i, src[i])
		}
		return
	}
	for i := uint32(0); i < n; i++ {
		reg.Write8(base+i, src[i])
	}
}

func writeSubBURAMFileName(blocks uint16) {
	reg.Write32(SubScratchParamsAddr+0, 0x43484942) // "CHIB"
	reg.Write32(SubScratchParamsAddr+4, 0x49534156) // "ISAV"
	reg.Write32(SubScratchParamsAddr+8, 0x20202000) // "   \0" (flag=0 -> 64B/block)
	reg.Write16(SubScratchParamsAddr+12, blocks)
}

func ensureSubBURAMInit() error {
	if subBURAMInited {
		return nil
	}
	workAddr := uint32(uintptr(unsafe.Pointer(&subBURAMWorkBuf[0])))
	_, d1, carry := subCallBURAM(buramInitFn, workAddr, SubScratchParamsAddr)
	if carry {
		// D1.W == 0 means no Backup RAM hardware present; non-zero means unformatted.
		if (d1 & 0xFFFF) == 0 {
			return ErrIPCCommandFailed
		}
		if _, _, fcarry := subCallBURAM(buramFormatFn, 0, 0); fcarry {
			return ErrIPCCommandFailed
		}
		if _, _, rcarry := subCallBURAM(buramInitFn, workAddr, SubScratchParamsAddr); rcarry {
			return ErrIPCCommandFailed
		}
	}
	subBURAMInited = true
	return nil
}

// SubReadBURAM reads len(dst) bytes from Sega CD internal Backup RAM at offset
// directly into Sub-CPU PRG-RAM via _BURAM ($005F16) with zero Word RAM staging.
func SubReadBURAM(offset uint16, dst []byte) error {
	n := uint32(len(dst))
	if n == 0 {
		return nil
	}
	if uint32(offset)+n > BackupRAMUsableSize {
		return ErrInvalidArg
	}
	if err := ensureSubBURAMInit(); err != nil {
		return err
	}
	writeSubBURAMFileName(0)
	bufAddr := uint32(uintptr(unsafe.Pointer(&subBURAMBuf[0])))
	d0, d1, carry := subCallBURAM(buramReadFn, SubScratchParamsAddr, bufAddr)
	if carry {
		// Formatted BRAM with no "CHIBISAV   " record yet: return zeroed bytes cleanly.
		for i := uint32(0); i < n; i++ {
			dst[i] = 0
		}
		return nil
	}
	blkSize := uint32(64)
	if (d1 & 0xFF) != 0 {
		blkSize = 32
	}
	readBytes := (d0 & 0xFFFF) * blkSize
	if readBytes > BackupRAMUsableSize {
		readBytes = BackupRAMUsableSize
	}
	for i := readBytes; i < BackupRAMUsableSize; i++ {
		subBURAMBuf[i] = 0
	}
	for i := uint32(0); i < n; i++ {
		dst[i] = subBURAMBuf[uint32(offset)+i]
	}
	return nil
}

// SubWriteBURAM writes src into Sega CD internal Backup RAM at offset via _BURAM ($005F16)
// directly from Sub-CPU PRG-RAM, preserving bytes outside [offset, offset+len(src)).
func SubWriteBURAM(offset uint16, src []byte) error {
	n := uint32(len(src))
	if n == 0 {
		return nil
	}
	endOff := uint32(offset) + n
	if endOff > BackupRAMUsableSize {
		return ErrInvalidArg
	}
	if err := ensureSubBURAMInit(); err != nil {
		return err
	}
	bufAddr := uint32(uintptr(unsafe.Pointer(&subBURAMBuf[0])))
	writeSubBURAMFileName(0)
	d0, d1, carry := subCallBURAM(buramReadFn, SubScratchParamsAddr, bufAddr)
	var existingBytes uint32
	if carry {
		for i := uint32(0); i < BackupRAMUsableSize; i++ {
			subBURAMBuf[i] = 0
		}
	} else {
		blkSize := uint32(64)
		if (d1 & 0xFF) != 0 {
			blkSize = 32
		}
		existingBytes = (d0 & 0xFFFF) * blkSize
		if existingBytes > BackupRAMUsableSize {
			existingBytes = BackupRAMUsableSize
		}
		for i := existingBytes; i < BackupRAMUsableSize; i++ {
			subBURAMBuf[i] = 0
		}
	}
	for i := uint32(0); i < n; i++ {
		subBURAMBuf[uint32(offset)+i] = src[i]
	}
	totalBytes := existingBytes
	if endOff > totalBytes {
		totalBytes = endOff
	}
	blocks := uint16((totalBytes + 63) >> 6)
	if blocks == 0 {
		blocks = 1
	}
	writeSubBURAMFileName(blocks)
	_, _, wcarry := subCallBURAM(buramWriteFn, SubScratchParamsAddr, bufAddr)
	if wcarry {
		return ErrIPCCommandFailed
	}
	return nil
}

// SubPlayCDDATrack starts Red Book CD-DA playback directly via Sub-CPU _CDBIOS ($005F22).
func SubPlayCDDATrack(track uint8, loop bool) error {
	if track == 0 || track > 99 {
		return ErrInvalidArg
	}
	reg.Write16(SubScratchParamsAddr, uint16(track))
	fn := cdBIOSMSCPlay1
	if loop {
		fn = cdBIOSMSCPlayR
	}
	_, _, carry := subCallCDBIOS(fn, 0, SubScratchParamsAddr, 0)
	if carry {
		return ErrIPCCommandFailed
	}
	return nil
}

// SubStopCDDA stops Red Book CD-DA playback directly via Sub-CPU _CDBIOS ($005F22).
func SubStopCDDA() error {
	_, _, _ = subCallCDBIOS(cdBIOSMSCStop, 0, 0, 0)
	return nil
}

// SubPauseCDDA pauses or resumes Red Book CD-DA playback directly via Sub-CPU _CDBIOS ($005F22).
func SubPauseCDDA(paused bool) error {
	fn := cdBIOSMSCPauseOff
	if paused {
		fn = cdBIOSMSCPauseOn
	}
	_, _, _ = subCallCDBIOS(fn, 0, 0, 0)
	return nil
}

// SubFadeCDDA sets or fades CD-DA audio volume (level 0..1024; rate 0=FDRSET, >0=FDRCHG)
// directly via Sub-CPU _CDBIOS ($005F22).
func SubFadeCDDA(level, rate uint16) error {
	if level > 0x0400 {
		level = 0x0400
	}
	if rate == 0 {
		_, _, _ = subCallCDBIOS(cdBIOSFDRSet, uint32(level), 0, 0)
	} else {
		_, _, _ = subCallCDBIOS(cdBIOSFDRChg, (uint32(level)<<16)|uint32(rate), 0, 0)
	}
	return nil
}

// SubPCMInit enables the RF5C164 PCM sound chip ($FF000F) and silences all 8 channels ($FF0011).
func SubPCMInit() error {
	subPCMCDISShadow = 0xFF
	reg.Write8(SubPCMRegCtrl, 0x80)    // ON=1, MOD=0 (Wave bank 0)
	reg.Write8(SubPCMRegChOnOff, 0xFF) // All 8 channels off (active low)
	return nil
}

// SubPCMWriteWaveRAM writes sample bytes into RF5C164 64 KB Wave RAM starting at addr,
// automatically switching 4 KB Wave RAM banks ($FF000F) and writing odd-byte addresses ($FF2001..$FF3FFF).
func SubPCMWriteWaveRAM(addr uint16, data []byte) error {
	n := uint32(len(data))
	if n == 0 || uint32(addr)+n > PCMWaveRAMTotalSize {
		return ErrInvalidArg
	}
	curBank := uint8(0xFF)
	for i := uint32(0); i < n; i++ {
		dst := uint32(addr) + i
		bank := uint8(dst >> 12)
		if bank != curBank {
			curBank = bank
			reg.Write8(SubPCMRegCtrl, 0x80|(bank&0x0F))
		}
		off := dst & 0x0FFF
		reg.Write8(SubPCMWaveRAMBase+1+(off<<1), data[i])
	}
	return nil
}

// SubPCMWriteWaveRAMString writes sample bytes from a string (such as a PRG-RAM disc.Cache entry)
// directly into RF5C164 64 KB Wave RAM with zero heap copy or Word RAM staging.
func SubPCMWriteWaveRAMString(addr uint16, data string) error {
	n := uint32(len(data))
	if n == 0 || uint32(addr)+n > PCMWaveRAMTotalSize {
		return ErrInvalidArg
	}
	curBank := uint8(0xFF)
	for i := uint32(0); i < n; i++ {
		dst := uint32(addr) + i
		bank := uint8(dst >> 12)
		if bank != curBank {
			curBank = bank
			reg.Write8(SubPCMRegCtrl, 0x80|(bank&0x0F))
		}
		off := dst & 0x0FFF
		reg.Write8(SubPCMWaveRAMBase+1+(off<<1), data[i])
	}
	return nil
}

// SubPCMConfigureChannel selects ch.Channel (0..7) in $FF000F and programs ENV, PAN, FD, LS, and ST.
func SubPCMConfigureChannel(ch PCMChannel) error {
	if ch.Channel >= PCMChannelCount {
		return ErrInvalidArg
	}
	reg.Write8(SubPCMRegCtrl, 0xC0|(ch.Channel&0x07)) // ON=1, MOD=1 (channel select)
	reg.Write8(SubPCMRegEnv, ch.Env)
	reg.Write8(SubPCMRegPan, ch.Pan)
	reg.Write8(SubPCMRegFDL, uint8(ch.FreqStep))
	reg.Write8(SubPCMRegFDH, uint8(ch.FreqStep>>8))
	reg.Write8(SubPCMRegLSL, uint8(ch.LoopAddr))
	reg.Write8(SubPCMRegLSH, uint8(ch.LoopAddr>>8))
	reg.Write8(SubPCMRegST, ch.StartMSB)
	return nil
}

// SubPCMSetChannelMask writes the active-low RF5C164 channel enable register ($FF0011)
// and updates the Sub-RAM shadow byte. Bit i == 0 enables channel i; bit i == 1 disables channel i.
func SubPCMSetChannelMask(activeLowMask uint8) error {
	subPCMCDISShadow = activeLowMask
	reg.Write8(SubPCMRegChOnOff, activeLowMask)
	return nil
}

// SubPCMPlay triggers one RF5C164 PCM voice directly on Sub-CPU with the mandatory
// real-silicon key-off -> configure -> key-on sequence using the Sub-RAM CDIS shadow byte.
func SubPCMPlay(ch PCMChannel) error {
	if ch.Channel >= PCMChannelCount {
		return ErrInvalidArg
	}
	bit := uint8(1) << ch.Channel
	// 1. Key-off channel so hardware observes a 1 -> 0 edge and reloads ST wave pointer.
	subPCMCDISShadow |= bit
	reg.Write8(SubPCMRegChOnOff, subPCMCDISShadow)
	// 2. Configure channel registers.
	if err := SubPCMConfigureChannel(ch); err != nil {
		return err
	}
	// 3. Key-on channel (active low).
	subPCMCDISShadow &^= bit
	reg.Write8(SubPCMRegChOnOff, subPCMCDISShadow)
	return nil
}

// SubPCMStop silences every RF5C164 channel whose bit is set in channelMask (bit i=1 stops ch i).
func SubPCMStop(channelMask uint8) error {
	subPCMCDISShadow |= channelMask
	reg.Write8(SubPCMRegChOnOff, subPCMCDISShadow)
	return nil
}

// SubPCMLoadDisc streams length bytes from ISO-9660 LBA directly into RF5C164 Wave RAM
// at pcmDestAddr via Sub-CPU PRG-RAM scratch ($007000) without touching Word RAM.
func SubPCMLoadDisc(lba uint32, pcmDestAddr, length uint16) error {
	if length == 0 || uint32(pcmDestAddr)+uint32(length) > PCMWaveRAMTotalSize {
		return ErrInvalidArg
	}
	rem := uint32(length)
	curLBA := lba
	curDst := uint32(pcmDestAddr)
	curBank := uint8(0xFF)
	for rem > 0 {
		if err := SubReadSectors(curLBA, 1, SubScratchSectorAddr); err != nil {
			return err
		}
		chunk := rem
		if chunk > CDSectorBytes {
			chunk = CDSectorBytes
		}
		for i := uint32(0); i < chunk; i++ {
			dst := curDst + i
			bank := uint8(dst >> 12)
			if bank != curBank {
				curBank = bank
				reg.Write8(SubPCMRegCtrl, 0x80|(bank&0x0F))
			}
			off := dst & 0x0FFF
			reg.Write8(SubPCMWaveRAMBase+1+(off<<1), reg.Read8(SubScratchSectorAddr+i))
		}
		curDst += chunk
		rem -= chunk
		curLBA++
	}
	return nil
}

// SubASICStart programs the Sub-CPU Graphics ASIC ($FF8058-$FF8066) and starts rendering.
// Writing SubRegASICTrace ($FF8066) last triggers the hardware operation.
func SubASICStart(params ASICParams) error {
	if params.HDotSize == 0 || params.VDotSize == 0 {
		return ErrInvalidArg
	}
	reg.Write16(SubRegASICStamp, EncodeASICStampReg(params))
	reg.Write16(SubRegASICMapBase, ASICAddrToReg(params.StampMapAddr))
	reg.Write16(SubRegASICVCell, params.VCellSize&0x001F)
	reg.Write16(SubRegASICImgBase, ASICAddrToReg(params.ImageBufferAddr))
	reg.Write16(SubRegASICOffset, params.ImageOffset&0x0007)
	reg.Write16(SubRegASICHDot, params.HDotSize)
	reg.Write16(SubRegASICVDot, params.VDotSize)
	reg.Write16(SubRegASICTrace, ASICAddrToReg(params.TraceTableAddr))
	return nil
}

// SubASICBusy reports whether the Graphics ASIC GRON flag (bit 15 of $FF8058) is set.
func SubASICBusy() bool {
	return (reg.Read16(SubRegASICStamp) & ASICFlagBusy) != 0
}

// SubASICWait polls $FF8058 until the Graphics ASIC finishes rendering.
func SubASICWait() error {
	for i := uint32(0); i < asicWaitLimit; i++ {
		if !SubASICBusy() {
			return nil
		}
		reg.Nop()
	}
	return ErrASICTimeout
}

// Dual-CPU Sub-68K Gate Array transport primitives.

func writeSubDualStatus(st DualStatus) {
	reg.Write16(SubRegCOMSTATBase+0, st.Status)
	reg.Write16(SubRegCOMSTATBase+2, st.Flags)
	reg.Write16(SubRegCOMSTATBase+4, uint16(st.TileStageUsed))
	reg.Write16(SubRegCOMSTATBase+6, uint16(st.MirroredCSBLen))
	reg.Write16(SubRegCOMSTATBase+8, st.AudioCueCmd)
	reg.Write16(SubRegCOMSTATBase+10, st.AudioCueArg)
	reg.Write16(SubRegCOMSTATBase+12, st.FrameSeqAck)
	reg.Write16(SubRegCOMSTATBase+14, PackDualStatusHi(st.TileStageUsed, st.MirroredCSBLen))
}

// DualSubSignalReady publishes initial boot status in COMSTAT0..7 and sets SubFlag = DualFlagReady (0xFF).
func DualSubSignalReady(st DualStatus) {
	writeSubDualStatus(st)
	reg.Write8(SubRegCommSubFlag, DualFlagReady)
}

// DualSubWaitCommand blocks until Main-68K writes a new Dual-CPU sequence byte (!= 0 && != lastSeq)
// to RegCommMainFlag ($FF800E), then reads COMCMD0..5 into DualCommand.
func DualSubWaitCommand(lastSeq uint8) (uint8, DualCommand) {
	var seq uint8
	for {
		mf := reg.Read8(SubRegCommMainFlag)
		if mf != DualFlagIdle && mf != lastSeq && mf <= DualSeqMax {
			seq = mf
			break
		}
		reg.Nop()
	}
	var cmd DualCommand
	cmd.Cmd, cmd.Flags = UnpackDualCmdWord(reg.Read16(SubRegCOMCMDBase + 0))
	cmd.Pad0 = reg.Read16(SubRegCOMCMDBase + 2)
	cmd.Pad1 = reg.Read16(SubRegCOMCMDBase + 4)
	cmd.FrameSeq = reg.Read16(SubRegCOMCMDBase + 6)
	cmd.FrameSize = UnpackDualFrameSize(reg.Read16(SubRegCOMCMDBase+8), reg.Read16(SubRegCOMCMDBase+10))
	return seq, cmd
}

// DualSubSignalDone writes st to COMSTAT0..6 and acknowledges seq via SubFlag ($FF800F).
func DualSubSignalDone(seq uint8, st DualStatus) {
	writeSubDualStatus(st)
	reg.Write8(SubRegCommSubFlag, seq)
}

// DualSubWait2M waits until Sub-CPU owns 2M Word RAM (RET bit 0 == 0).
func DualSubWait2M() error {
	for i := uint32(0); i < subWaitLimit; i++ {
		if SubHasWordRAM() {
			return nil
		}
		reg.Nop()
	}
	return ErrWordRAMTimeout
}

// DualSubINT2Count returns the monotonic count of Main->Sub Level 2 interrupts received.
func DualSubINT2Count() uint32 {
	return reg.Read32(SubINT2CountAddr)
}

// Main-CPU direct MMIO entry points fail fast when compiled for Sub-CPU.

// InitGateArray is only valid on Main-CPU.
func InitGateArray(cfg GateArrayControl) error {
	_ = cfg
	return ErrMainCPUOnly
}

// SetPRGBank is only valid on Main-CPU.
func SetPRGBank(bank uint8) {
	_ = bank
	panic("internal/hal/mcd: SetPRGBank is only valid on Sega CD Main-CPU")
}

// SetHintVector is only valid on Main-CPU.
func SetHintVector(addr uint32) {
	_ = addr
	panic("internal/hal/mcd: SetHintVector is only valid on Sega CD Main-CPU")
}

// TriggerSubINT2 is only valid on Main-CPU.
func TriggerSubINT2() {
	panic("internal/hal/mcd: TriggerSubINT2 is only valid on Sega CD Main-CPU")
}

// HasWordRAMMain is only valid on Main-CPU.
func HasWordRAMMain() bool { return false }

// IsWordRAMMainReady is only valid on Main-CPU.
func IsWordRAMMainReady() bool { return false }

// MainWordRAMMode is only valid on Main-CPU.
func MainWordRAMMode() WordRAMMode { return WordRAM2M }

// MainWordRAMBank is only valid on Main-CPU.
func MainWordRAMBank() uint8 { return 0 }

// DualBootSub is only valid on Main-CPU.
func DualBootSub(initialMode WordRAMMode) (DualStatus, error) {
	_ = initialMode
	return DualStatus{}, ErrMainCPUOnly
}

// DualMainSubFlag is only valid on Main-CPU.
func DualMainSubFlag() uint8 { return 0 }

// DualMainSendCommand is only valid on Main-CPU.
func DualMainSendCommand(seq uint8, cmd DualCommand) {
	_, _ = seq, cmd
}

// DualMainWaitAck is only valid on Main-CPU.
func DualMainWaitAck(seq uint8) (DualStatus, error) {
	_ = seq
	return DualStatus{}, ErrMainCPUOnly
}

// DualMainWaitBankFlip is only valid on Main-CPU.
func DualMainWaitBankFlip(oldBank uint8) (uint8, error) {
	_ = oldBank
	return 0, ErrMainCPUOnly
}

// DualMainWaitWordRAMMode is only valid on Main-CPU.
func DualMainWaitWordRAMMode(want WordRAMMode) error {
	_ = want
	return ErrMainCPUOnly
}

// DualMainReadStatus is only valid on Main-CPU.
func DualMainReadStatus() DualStatus { return DualStatus{} }

// HandWordRAMToSubAsync is only valid on Main-CPU.
func HandWordRAMToSubAsync() error { return ErrMainCPUOnly }

// RequestWordRAMSub is only valid on Main-CPU.
func RequestWordRAMSub() error { return ErrMainCPUOnly }

// WaitWordRAMMain is only valid on Main-CPU.
func WaitWordRAMMain() error { return ErrMainCPUOnly }

// SetWordRAMMode is only valid on Main-CPU (use SubSetWordRAMMode on Sub-CPU).
func SetWordRAMMode(mode WordRAMMode) error {
	_ = mode
	return ErrMainCPUOnly
}

// SwapWordRAM is only valid on Main-CPU (use SubReturnWordRAM on Sub-CPU).
func SwapWordRAM() error { return ErrMainCPUOnly }

// SetWordRAM1M is only valid on Main-CPU (use SubSetWordRAMMode on Sub-CPU).
func SetWordRAM1M() error { return ErrMainCPUOnly }

// SwapWordRAM1M is only valid on Main-CPU (use SubReturnWordRAM on Sub-CPU).
func SwapWordRAM1M() (uint8, error) { return 0, ErrMainCPUOnly }

// SendIPCCommand is only valid on Main-CPU.
func SendIPCCommand(cmd IPCCommand) (IPCResponse, error) {
	_ = cmd
	return IPCResponse{}, ErrMainCPUOnly
}

// SendIPCWithWordRAM is only valid on Main-CPU.
func SendIPCWithWordRAM(cmd IPCCommand) (IPCResponse, error) {
	_ = cmd
	return IPCResponse{}, ErrMainCPUOnly
}

// Ping is only valid on Main-CPU.
func Ping() (uint16, error) { return 0, ErrMainCPUOnly }

// PlayCDDATrack is only valid on Main-CPU.
func PlayCDDATrack(track uint8, loop bool) error {
	_, _ = track, loop
	return ErrMainCPUOnly
}

// StopCDDA is only valid on Main-CPU.
func StopCDDA() error { return ErrMainCPUOnly }

// PauseCDDA is only valid on Main-CPU.
func PauseCDDA(paused bool) error {
	_ = paused
	return ErrMainCPUOnly
}

// FadeCDDA is only valid on Main-CPU.
func FadeCDDA(level, rate uint16) error {
	_, _ = level, rate
	return ErrMainCPUOnly
}

// FindISOFile is only valid on Main-CPU.
func FindISOFile(name string) (ISOFileInfo, error) {
	_ = name
	return ISOFileInfo{}, ErrMainCPUOnly
}

// ReadCDSector is only valid on Main-CPU.
func ReadCDSector(req CDSectorRequest, dst []byte) error {
	_, _ = req, dst
	return ErrMainCPUOnly
}

// StartStreamPRG is only valid on Main-CPU.
func StartStreamPRG(lba uint32, sectors uint16, prgDestAddr uint32) error {
	_, _, _ = lba, sectors, prgDestAddr
	return ErrMainCPUOnly
}

// PollStreamPRG is only valid on Main-CPU.
func PollStreamPRG() (StreamStatus, uint16, error) {
	return StreamIdle, 0, ErrMainCPUOnly
}

// CopyPRGToWordRAM is only valid on Main-CPU.
func CopyPRGToWordRAM(prgSrc uint32, wordRAMOff uint32, byteLen uint32) error {
	_, _, _ = prgSrc, wordRAMOff, byteLen
	return ErrMainCPUOnly
}

// ReadBURAM is only valid on Main-CPU.
func ReadBURAM(offset, length uint16, wordRAMOffset uint32, dst []byte) error {
	_, _, _, _ = offset, length, wordRAMOffset, dst
	return ErrMainCPUOnly
}

// WriteBURAM is only valid on Main-CPU.
func WriteBURAM(offset uint16, wordRAMOffset uint32, src []byte) error {
	_, _, _ = offset, wordRAMOffset, src
	return ErrMainCPUOnly
}

// UploadPCM is only valid on Main-CPU.
func UploadPCM(pcmDestAddr uint16, wordRAMOffset uint32, src []byte) error {
	_, _, _ = pcmDestAddr, wordRAMOffset, src
	return ErrMainCPUOnly
}

// PlayPCM is only valid on Main-CPU.
func PlayPCM(ch PCMChannel) error {
	_ = ch
	return ErrMainCPUOnly
}

// PlayPCMAsync is only valid on Main-CPU.
func PlayPCMAsync(ch PCMChannel) error {
	_ = ch
	return ErrMainCPUOnly
}

// StopPCM is only valid on Main-CPU.
func StopPCM(channelMask uint8) error {
	_ = channelMask
	return ErrMainCPUOnly
}

// LoadPCMFromDisc is only valid on Main-CPU.
func LoadPCMFromDisc(lba uint32, pcmDestAddr, length uint16) error {
	_, _, _ = lba, pcmDestAddr, length
	return ErrMainCPUOnly
}

// RunASIC is only valid on Main-CPU (use SubASICStart/SubASICWait on Sub-CPU).
func RunASIC(params ASICParams) error {
	_ = params
	return ErrMainCPUOnly
}

// RunASICAsync is only valid on Main-CPU.
func RunASICAsync(params ASICParams) error {
	_ = params
	return ErrMainCPUOnly
}

// RunASICPerspectiveAsync is only valid on Main-CPU.
func RunASICPerspectiveAsync(camX, camY int16, camZ, scrollY, hDot, vDot uint16) error {
	_, _, _, _, _, _ = camX, camY, camZ, scrollY, hDot, vDot
	return ErrMainCPUOnly
}

// RunASICAffineAsync is only valid on Main-CPU.
func RunASICAffineAsync(centerX, centerY int16, scaleX, scaleY uint16, angle uint8, hDot, vDot uint16) error {
	_, _, _, _, _, _, _ = centerX, centerY, scaleX, scaleY, angle, hDot, vDot
	return ErrMainCPUOnly
}

// RunASICPerspective2M is only valid on Main-CPU.
func RunASICPerspective2M(wordRAMBase uint32, camX, camY int16, camZ, scrollY, hDot, vDot uint16) error {
	_, _, _, _, _, _, _ = wordRAMBase, camX, camY, camZ, scrollY, hDot, vDot
	return ErrMainCPUOnly
}

// RunASICAffine2M is only valid on Main-CPU.
func RunASICAffine2M(wordRAMBase uint32, centerX, centerY int16, scaleX, scaleY uint16, angle uint8, hDot, vDot uint16, repeat bool) error {
	_, _, _, _, _, _, _, _, _ = wordRAMBase, centerX, centerY, scaleX, scaleY, angle, hDot, vDot, repeat
	return ErrMainCPUOnly
}

// KickASICAsync is only valid on Main-CPU.
func KickASICAsync(cmd, arg1, arg2 uint16) error {
	_, _, _ = cmd, arg1, arg2
	return ErrMainCPUOnly
}

// BIOSInitSubCPU is only valid on Main-CPU.
func BIOSInitSubCPU() {}

// BIOSSubReady is only valid on Main-CPU.
func BIOSSubReady() bool { return false }

// BIOSSubFlag is only valid on Main-CPU.
func BIOSSubFlag() uint8 { return 0 }

// BIOSCDDStatus is only valid on Main-CPU.
func BIOSCDDStatus() uint8 { return 0 }

// BIOSPlayTrack is only valid on Main-CPU.
func BIOSPlayTrack(track uint16, loop bool) bool {
	_, _ = track, loop
	return false
}

// BIOSStopTrack is only valid on Main-CPU.
func BIOSStopTrack() bool { return false }

// BIOSPauseTrack is only valid on Main-CPU.
func BIOSPauseTrack(paused bool) bool {
	_ = paused
	return false
}

// BIOSBootDisc is only valid on Main-CPU.
func BIOSBootDisc() {}

// BIOSReadBURAMDir is only valid on Main-CPU.
func BIOSReadBURAMDir(dst []byte) bool {
	_ = dst
	return false
}

// BIOSDeleteBURAM is only valid on Main-CPU.
func BIOSDeleteBURAM(name [11]byte) bool {
	_ = name
	return false
}

// BIOSFormatBURAM is only valid on Main-CPU.
func BIOSFormatBURAM() bool { return false }
