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

// ValidateBURAMStagingWindow verifies that a Backup RAM slice (offset, length)
// and Word RAM staging offset fit within BackupRAMUsableSize and leave room for
// the full 8,000-byte _BURAM staging record in 2M Word RAM.
func ValidateBURAMStagingWindow(offset, length uint16, wordRAMOffset uint32) error {
	if length == 0 || uint32(offset)+uint32(length) > BackupRAMUsableSize {
		return ErrInvalidArg
	}
	if wordRAMOffset > WordRAM2MSize-BackupRAMUsableSize {
		return ErrInvalidArg
	}
	return nil
}

// PackFilename12 encodes up to 12 ASCII characters of an ISO-9660 8.3 filename
// into six big-endian 16-bit words for Gate Array COMCMD1..6.
// A leading '/' and any trailing ';1' version suffix are stripped, lowercase
// ASCII letters are normalized to uppercase, and unused trailing bytes are zero-padded.
func PackFilename12(name string) [6]uint16 {
	var buf [12]byte
	start := 0
	if len(name) > 0 && name[0] == '/' {
		start = 1
	}
	w := 0
	for i := start; i < len(name) && w < 12; i++ {
		c := name[i]
		if c == ';' {
			break
		}
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		buf[w] = c
		w++
	}
	var out [6]uint16
	for i := 0; i < 6; i++ {
		out[i] = uint16(buf[i*2])<<8 | uint16(buf[i*2+1])
	}
	return out
}

// UnpackFilename12 decodes six big-endian 16-bit words from COMCMD1..6 into a 12-byte buffer.
func UnpackFilename12(words [6]uint16) [12]byte {
	var out [12]byte
	for i := 0; i < 6; i++ {
		out[i*2] = byte(words[i] >> 8)
		out[i*2+1] = byte(words[i])
	}
	return out
}

// Filename12Len returns the active byte length of a 12-byte NUL/space-padded filename buffer.
func Filename12Len(buf [12]byte) uint8 {
	n := uint8(0)
	for i := 0; i < 12; i++ {
		if buf[i] == 0 || buf[i] == ' ' {
			break
		}
		n++
	}
	return n
}

// CalcPCMFreqStep computes the RF5C164 16-bit frequency step register value (FD)
// for a given PCM sample rate in Hz: FD = round(sampleRateHz * 2048 / 32552).
// Uses pure 32-bit integer math compatible with Strict Hardware Go v1.
func CalcPCMFreqStep(sampleRateHz uint32) uint16 {
	if sampleRateHz == 0 {
		return 0
	}
	if sampleRateHz > 1041664 {
		return 0xFFFF
	}
	num := sampleRateHz*2048 + (PCMSampleRateHz / 2)
	fd := num / PCMSampleRateHz
	if fd > 0xFFFF {
		return 0xFFFF
	}
	return uint16(fd)
}

// PackPCMPan encodes left (0..15) and right (0..15) RF5C164 stereo pan nibbles.
func PackPCMPan(left, right uint8) uint8 {
	return ((right & 0x0F) << 4) | (left & 0x0F)
}

// EncodeASICStampReg builds the SubRegASICStamp (0xFF8058) control word from ASICParams.
func EncodeASICStampReg(p ASICParams) uint16 {
	var v uint16
	if p.MapLarge {
		v |= ASICFlagMapLarge
	}
	if p.StampSize32 {
		v |= ASICFlagStamp32
	}
	if p.RepeatMap {
		v |= ASICFlagRepeat
	}
	return v
}

// ASICAddrToReg converts a Word RAM byte offset (0..0x3FFFC) into the
// 4-byte-shifted address format expected by Sega CD ASIC base registers.
func ASICAddrToReg(wordRAMOffset uint32) uint16 {
	return uint16((wordRAMOffset & 0x3FFFC) >> 2)
}

// EncodeASICTraceEntry writes one 8-byte big-endian ASIC trace table line into dst at byte offset.
func EncodeASICTraceEntry(dst []byte, offset uint32, e ASICTraceEntry) error {
	if offset > uint32(len(dst)) || uint32(len(dst))-offset < 8 {
		return ErrInvalidArg
	}
	sx := uint16(e.StartX)
	sy := uint16(e.StartY)
	dx := uint16(e.DeltaX)
	dy := uint16(e.DeltaY)
	dst[offset+0] = byte(sx >> 8)
	dst[offset+1] = byte(sx)
	dst[offset+2] = byte(sy >> 8)
	dst[offset+3] = byte(sy)
	dst[offset+4] = byte(dx >> 8)
	dst[offset+5] = byte(dx)
	dst[offset+6] = byte(dy >> 8)
	dst[offset+7] = byte(dy)
	return nil
}

// EncodeASICTraceIdentity fills lines entries of an identity (1:1 scale, 0 rotation)
// ASIC trace table starting at (startX, startY) in 13.3 fixed-point coordinates.
func EncodeASICTraceIdentity(dst []byte, offset uint32, lines uint16, startX, startY int16) error {
	need := uint32(lines) * 8
	if offset > uint32(len(dst)) || need > uint32(len(dst))-offset {
		return ErrInvalidArg
	}
	const unitStep int16 = 1 << 11 // 1.0 in 5.11 fixed-point
	for i := uint16(0); i < lines; i++ {
		e := ASICTraceEntry{
			StartX: startX,
			StartY: startY + int16(i<<3),
			DeltaX: unitStep,
			DeltaY: 0,
		}
		if err := EncodeASICTraceEntry(dst, offset+uint32(i)*8, e); err != nil {
			return err
		}
	}
	return nil
}

// WordRAM2MAddrMain converts a 2M Word RAM byte offset into a Main-CPU 68000 address ($200000+).
func WordRAM2MAddrMain(offset uint32) uint32 {
	return MainWordRAM2MCDBoot + (offset & (WordRAM2MSize - 1))
}

// WordRAM2MAddrSub converts a 2M Word RAM byte offset into a Sub-CPU 68000 address ($080000+).
func WordRAM2MAddrSub(offset uint32) uint32 {
	return SubWordRAM2MBase + (offset & (WordRAM2MSize - 1))
}

// WordRAM1MCellImageAddr converts a 1M Word RAM byte offset into the Main-CPU
// hardware Cell Image address ($220000..$23FFFF) used for VDP DMA in 1M/1M mode.
func WordRAM1MCellImageAddr(offset uint32) uint32 {
	return MainWordRAM1MCellImageBase + (offset & (WordRAM1MBankSize - 1))
}

// WordRAM1MAddrMain converts a 1M Word RAM byte offset (0..$1FFFF) into a
// Main-CPU 68000 active 1M bank address ($200000..$21FFFF).
func WordRAM1MAddrMain(offset uint32) uint32 {
	return MainWordRAM1MBankBase + (offset & (WordRAM1MBankSize - 1))
}

// WordRAM1MAddrSub converts a 1M Word RAM byte offset (0..$1FFFF) into a
// Sub-CPU 68000 active 1M bank address ($0C0000..$0DFFFF).
func WordRAM1MAddrSub(offset uint32) uint32 {
	return SubWordRAM1MBase + (offset & (WordRAM1MBankSize - 1))
}

// PackDualCmdWord packs DualCommand.Flags (high byte) and Cmd (low byte) into COMCMD0.
func PackDualCmdWord(cmd, flags uint8) uint16 {
	return (uint16(flags) << 8) | uint16(cmd)
}

// UnpackDualCmdWord unpacks COMCMD0 into (cmd, flags).
func UnpackDualCmdWord(w uint16) (cmd, flags uint8) {
	return uint8(w & 0xFF), uint8(w >> 8)
}

// NextDualSeq advances a Dual-CPU Gate Array handshake sequence byte within DualSeqMin..DualSeqMax.
func NextDualSeq(cur uint8) uint8 {
	if cur < DualSeqMin || cur >= DualSeqMax {
		return DualSeqMin
	}
	return cur + 1
}

// ResolveSubWordRAMDst normalizes a Sub-CPU Word RAM destination (either a relative
// byte offset < 256 KB or an absolute Sub-68K address in $080000..$0BFFFF or $0C0000..$0DFFFF)
// against the active Word RAM mode and validates that [dst, dst+byteLen) stays in bounds.
func ResolveSubWordRAMDst(mode WordRAMMode, dst, byteLen uint32) (uint32, error) {
	if byteLen == 0 {
		return 0, ErrInvalidArg
	}
	// Absolute 1M Word RAM address ($0C0000..$0DFFFF).
	if dst >= SubWordRAM1MBase && dst < SubWordRAM1MBase+WordRAM1MBankSize {
		if mode != WordRAM1M {
			return 0, ErrInvalidArg
		}
		off := dst - SubWordRAM1MBase
		if byteLen > WordRAM1MBankSize-off {
			return 0, ErrInvalidArg
		}
		return dst, nil
	}
	// Absolute 2M Word RAM address ($080000..$0BFFFF).
	if dst >= SubWordRAM2MBase && dst < SubWordRAM2MBase+WordRAM2MSize {
		if mode != WordRAM2M {
			return 0, ErrInvalidArg
		}
		off := dst - SubWordRAM2MBase
		if byteLen > WordRAM2MSize-off {
			return 0, ErrInvalidArg
		}
		return dst, nil
	}
	// Relative Word RAM offset.
	if mode == WordRAM1M {
		if dst > WordRAM1MBankSize || byteLen > WordRAM1MBankSize-dst {
			return 0, ErrInvalidArg
		}
		return SubWordRAM1MBase + dst, nil
	}
	if mode == WordRAM2M {
		if dst > WordRAM2MSize || byteLen > WordRAM2MSize-dst {
			return 0, ErrInvalidArg
		}
		return SubWordRAM2MBase + dst, nil
	}
	return 0, ErrInvalidArg
}

// BuildASICIPCCommand packs ASICParams into a CmdASICRender IPCCommand packet.
func BuildASICIPCCommand(params ASICParams) IPCCommand {
	var cmd IPCCommand
	cmd.Cmd = CmdASICRender
	cmd.Args[0] = EncodeASICStampReg(params)
	cmd.Args[1] = ASICAddrToReg(params.StampMapAddr)
	cmd.Args[2] = ASICAddrToReg(params.ImageBufferAddr)
	cmd.Args[3] = ASICAddrToReg(params.TraceTableAddr)
	cmd.Args[4] = params.HDotSize
	cmd.Args[5] = params.VDotSize
	cmd.Args[6] = ((params.VCellSize & 0x00FF) << 8) | (params.ImageOffset & 0x0007)
	return cmd
}

// EncodeASIC2MCmd7 packs a 256-byte-aligned 2M Word RAM base offset (0..0x3FF00)
// and repeat-map flag into COMCMD7 for CmdASICAffine and CmdASICPerspective.
// Bit 15 = 1 disables stamp-map wrapping (RPT=0); bits 0..9 = (wordRAMBase >> 8).
func EncodeASIC2MCmd7(wordRAMBase uint32, repeat bool) uint16 {
	v := uint16((wordRAMBase >> 8) & 0x03FF)
	if !repeat {
		v |= 0x8000
	}
	return v
}

// PackDualFrameSize splits a 32-bit FrameState byte size into COMCMD4 (lo16) and COMCMD5 (hi16).
func PackDualFrameSize(frameSize uint32) (lo, hi uint16) {
	return uint16(frameSize), uint16(frameSize >> 16)
}

// UnpackDualFrameSize reconstructs a 32-bit FrameState byte size from COMCMD4 (lo16) and COMCMD5 (hi16).
func UnpackDualFrameSize(lo, hi uint16) uint32 {
	return (uint32(hi) << 16) | uint32(lo)
}

// PackDualStatusHi packs the upper 8 bits of 24-bit TileStageUsed and MirroredCSBLen
// into COMSTAT7 (bits 0..7 = TileStageUsed>>16, bits 8..15 = MirroredCSBLen>>16)
// so 2M Word RAM regions >= 64 KB (up to 256 KB) never silently wrap uint16.
func PackDualStatusHi(tileStageUsed, mirroredCSBLen uint32) uint16 {
	return uint16((tileStageUsed>>16)&0xFF) | (uint16((mirroredCSBLen>>16)&0xFF) << 8)
}

// UnpackDualStatusHi reconstructs 24-bit TileStageUsed and MirroredCSBLen from
// COMSTAT7 (hi), COMSTAT2 (tileLo), and COMSTAT3 (csbLo).
func UnpackDualStatusHi(hi, tileLo, csbLo uint16) (tileStageUsed, mirroredCSBLen uint32) {
	tileStageUsed = (uint32(hi&0xFF) << 16) | uint32(tileLo)
	mirroredCSBLen = (uint32((hi>>8)&0xFF) << 16) | uint32(csbLo)
	return tileStageUsed, mirroredCSBLen
}
