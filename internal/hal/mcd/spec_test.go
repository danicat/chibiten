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

import "testing"

func TestMCDPureGoHelpers(t *testing.T) {
	packed := PackFilename12("level1.dat")
	unpacked := UnpackFilename12(packed)
	if n := Filename12Len(unpacked); n != 10 {
		t.Fatalf("Filename12Len = %d, want 10", n)
	}
	if got := string(unpacked[:10]); got != "LEVEL1.DAT" {
		t.Fatalf("UnpackFilename12 = %q, want %q", got, "LEVEL1.DAT")
	}

	// Native 32552 Hz -> FD = 2048 (0x0800).
	if fd := CalcPCMFreqStep(PCMSampleRateHz); fd != 0x0800 {
		t.Fatalf("CalcPCMFreqStep(32552) = 0x%04X, want 0x0800", fd)
	}
	// Half rate 16276 Hz -> FD = 1024 (0x0400).
	if fd := CalcPCMFreqStep(16276); fd != 0x0400 {
		t.Fatalf("CalcPCMFreqStep(16276) = 0x%04X, want 0x0400", fd)
	}
	if pan := PackPCMPan(0x0F, 0x08); pan != 0x8F {
		t.Fatalf("PackPCMPan(0xF, 0x8) = 0x%02X, want 0x8F", pan)
	}

	p := ASICParams{
		StampMapAddr:    0x00400,
		ImageBufferAddr: 0x10000,
		TraceTableAddr:  0x20000,
		MapLarge:        true,
		StampSize32:     true,
		RepeatMap:       true,
		HDotSize:        256,
		VDotSize:        224,
		VCellSize:       27,
		ImageOffset:     3,
	}
	if reg := EncodeASICStampReg(p); reg != (ASICFlagMapLarge | ASICFlagStamp32 | ASICFlagRepeat) {
		t.Fatalf("EncodeASICStampReg = 0x%04X", reg)
	}
	if got := ASICAddrToReg(p.ImageBufferAddr); got != 0x4000 {
		t.Fatalf("ASICAddrToReg(0x10000) = 0x%04X, want 0x4000", got)
	}
	cmd := BuildASICIPCCommand(p)
	if cmd.Cmd != CmdASICRender || cmd.Args[4] != 256 || cmd.Args[5] != 224 || cmd.Args[6] != ((27<<8)|3) {
		t.Fatalf("unexpected BuildASICIPCCommand: %+v", cmd)
	}

	var trace [16]byte
	if err := EncodeASICTraceIdentity(trace[:], 0, 2, 8, 16); err != nil {
		t.Fatalf("EncodeASICTraceIdentity: %v", err)
	}
	// Line 0: StartX=8 (0x0008), StartY=16 (0x0010), DeltaX=2048 (0x0800), DeltaY=0 (0x0000)
	// Line 1: StartX=8 (0x0008), StartY=24 (0x0018), DeltaX=2048 (0x0800), DeltaY=0 (0x0000)
	if trace[1] != 8 || trace[3] != 16 || trace[4] != 0x08 || trace[11] != 24 {
		t.Fatalf("unexpected identity trace bytes: %x", trace)
	}

	if a := WordRAM2MAddrMain(0x1234); a != 0x201234 {
		t.Fatalf("WordRAM2MAddrMain = 0x%X, want 0x201234", a)
	}
	if a := WordRAM2MAddrSub(0x1234); a != 0x081234 {
		t.Fatalf("WordRAM2MAddrSub = 0x%X, want 0x081234", a)
	}
	if got := EncodeASIC2MCmd7(0, true); got != 0x0000 {
		t.Fatalf("EncodeASIC2MCmd7(0, true) = 0x%04X, want 0x0000", got)
	}
	if got := EncodeASIC2MCmd7(0, false); got != 0x8000 {
		t.Fatalf("EncodeASIC2MCmd7(0, false) = 0x%04X, want 0x8000", got)
	}
	if got := EncodeASIC2MCmd7(ASIC2MWordRAMBase, true); got != 0x0280 {
		t.Fatalf("EncodeASIC2MCmd7(0x28000, true) = 0x%04X, want 0x0280", got)
	}
	if got := EncodeASIC2MCmd7(ASIC2MWordRAMBase, false); got != 0x8280 {
		t.Fatalf("EncodeASIC2MCmd7(0x28000, false) = 0x%04X, want 0x8280", got)
	}
}

func TestDualTransport32BitPackingNoWrap(t *testing.T) {
	// Regression P0-S5: FrameSize, TileStageUsed, and MirroredCSBLen >= 64 KB must never wrap uint16.
	for _, fs := range []uint32{0, 64, 65535, 65536, 131072, 262144} {
		lo, hi := PackDualFrameSize(fs)
		if got := UnpackDualFrameSize(lo, hi); got != fs {
			t.Fatalf("FrameSize roundtrip(%d) = %d", fs, got)
		}
	}
	cases := [][2]uint32{
		{0, 0},
		{65535, 32768},
		{65536, 65536},
		{131072, 98304},
		{262144, 131072},
	}
	for _, tc := range cases {
		hi := PackDualStatusHi(tc[0], tc[1])
		gotTile, gotCSB := UnpackDualStatusHi(hi, uint16(tc[0]), uint16(tc[1]))
		if gotTile != tc[0] || gotCSB != tc[1] {
			t.Fatalf("DualStatusHi roundtrip(%d, %d) = (%d, %d)", tc[0], tc[1], gotTile, gotCSB)
		}
	}
}

func TestPackFilename12NormalizationParity(t *testing.T) {
	// Regression P1-S9: leading '/' and trailing ';1' must normalize identically on hardware and desktop.
	want := PackFilename12("LEVEL1.DAT")
	for _, in := range []string{"level1.dat", "/LEVEL1.DAT", "LEVEL1.DAT;1", "/level1.dat;1"} {
		if got := PackFilename12(in); got != want {
			t.Fatalf("PackFilename12(%q) = %x, want %x", in, got, want)
		}
	}
}

func TestReadWriteBURAMRejectsInsufficientStagingWindow(t *testing.T) {
	// Sub-CPU _BURAM reads/writes the full 8,000-byte BackupRAMUsableSize record into
	// Word RAM at wordRAMOffset, so wordRAMOffset must leave at least 8,000 bytes before 256 KB.
	maxValid := WordRAM2MSize - BackupRAMUsableSize
	if err := ValidateBURAMStagingWindow(0, 16, maxValid); err != nil {
		t.Fatalf("ValidateBURAMStagingWindow(maxValid=0x%X) = %v, want nil", maxValid, err)
	}
	tooHigh := maxValid + 1
	if err := ValidateBURAMStagingWindow(0, 16, tooHigh); err != ErrInvalidArg {
		t.Fatalf("ValidateBURAMStagingWindow(tooHigh=0x%X) = %v, want ErrInvalidArg", tooHigh, err)
	}
	if err := ValidateBURAMStagingWindow(0, 0, 0); err != ErrInvalidArg {
		t.Fatalf("ValidateBURAMStagingWindow(len=0) = %v, want ErrInvalidArg", err)
	}
	if err := ValidateBURAMStagingWindow(uint16(BackupRAMUsableSize-8), 16, 0); err != ErrInvalidArg {
		t.Fatalf("ValidateBURAMStagingWindow(overflow) = %v, want ErrInvalidArg", err)
	}
}
