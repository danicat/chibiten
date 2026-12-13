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

import (
	"errors"
	"testing"
)

func TestMCDConstants(t *testing.T) {
	if RegResetBusReq != 0xA12000 || RegMemMode != 0xA12002 || RegMemModeByte != 0xA12003 {
		t.Fatalf("unexpected Main Gate Array base constants")
	}
	if RegHIntVector != 0xA12006 || RegCommMainFlag != 0xA1200E || RegCommSubFlag != 0xA1200F {
		t.Fatalf("unexpected Main Gate Array HInt/COMM constants")
	}
	if SubBIOSCDBIOS != 0x005F22 || SubBIOSBURAM != 0x005F16 {
		t.Fatalf("unexpected Sub-CPU BIOS vectors: CDBIOS=0x%X BURAM=0x%X", SubBIOSCDBIOS, SubBIOSBURAM)
	}
	if SubRegBase != 0xFF8000 || SubRegASICStamp != 0xFF8058 || SubRegASICTrace != 0xFF8066 {
		t.Fatalf("unexpected Sub Gate Array / ASIC constants")
	}
	if SubPCMRegBase != 0xFF0000 || SubPCMRegChOnOff != 0xFF0011 || SubPCMWaveRAMBase != 0xFF2000 {
		t.Fatalf("unexpected RF5C164 PCM constants")
	}
	if PRGRAMSize != 512*1024 || WordRAM2MSize != 256*1024 || WordRAM1MBankSize != 128*1024 {
		t.Fatalf("unexpected Sega CD memory sizes")
	}
	if PCMWaveRAMBankBytes*uint32(PCMWaveRAMBankCount) != PCMWaveRAMTotalSize {
		t.Fatalf("PCM Wave RAM bank geometry mismatch")
	}
	if CmdPing != 0x0001 || CmdCDPlay != 0x0010 || CmdReadSectors != 0x0020 ||
		CmdFindFile != 0x0021 || CmdStreamPRGStart != 0x0022 || CmdStreamPRGPoll != 0x0023 ||
		CmdCopyPRGToWordRAM != 0x0024 || CmdBURAMRead != 0x0030 || CmdPCMUpload != 0x0040 || CmdASICRender != 0x0050 {
		t.Fatalf("unexpected canonical IPC command IDs")
	}
	if IPCSeqMax != 0x7F || IPCAsyncSeqMin != 0x80 {
		t.Fatalf("unexpected IPC seq bounds: max=0x%02X asyncMin=0x%02X", IPCSeqMax, IPCAsyncSeqMin)
	}
	if PRGStreamBase != 0x010000 || PRGStreamEnd != 0x080000 {
		t.Fatalf("unexpected PRG stream bounds: base=0x%X end=0x%X", PRGStreamBase, PRGStreamEnd)
	}
	if StreamIdle != 0 || StreamActive != 1 || StreamDone != 2 {
		t.Fatalf("unexpected StreamStatus enum values")
	}
	if IPCStatusOK != 0x0000 || IPCStatusNotFound != 0x0002 {
		t.Fatalf("unexpected IPC status codes: OK=0x%04X NotFound=0x%04X", IPCStatusOK, IPCStatusNotFound)
	}
	if WordRAMTrampolineSeqAddr != 0x00FF0004 || WordRAMTrampolineAddr != 0x00FF0014 {
		t.Fatalf("unexpected WRAM trampoline addresses: seq=0x%08X entry=0x%08X", WordRAMTrampolineSeqAddr, WordRAMTrampolineAddr)
	}
	if ASIC2MWordRAMBase != 0x28000 || ASIC2MWindowSize != 0x08000 ||
		ASICStampMapRelOff != 0x04000 || ASICTraceRelOff != 0x04800 || ASICImgRelOff != 0x05000 {
		t.Fatalf("unexpected ASIC 2M Word RAM constants")
	}
}

func TestMCDHostFailFast(t *testing.T) {
	checks := []struct {
		name string
		err  error
	}{
		{"InitGateArray", InitGateArray(GateArrayControl{})},
		{"RequestWordRAMSub", RequestWordRAMSub()},
		{"HandWordRAMToSubAsync", HandWordRAMToSubAsync()},
		{"WaitWordRAMMain", WaitWordRAMMain()},
		{"SetWordRAMMode", SetWordRAMMode(WordRAM2M)},
		{"SwapWordRAM", SwapWordRAM()},
		{"PlayCDDATrack", PlayCDDATrack(2, true)},
		{"StopCDDA", StopCDDA()},
		{"PauseCDDA", PauseCDDA(true)},
		{"ReadCDSector", ReadCDSector(CDSectorRequest{Count: 1}, nil)},
		{"StartStreamPRG", StartStreamPRG(20, 1, PRGStreamBase)},
		{"CopyPRGToWordRAM", CopyPRGToWordRAM(PRGStreamBase, 0, 2048)},
		{"ReadBURAM", ReadBURAM(0, 16, 0, make([]byte, 16))},
		{"WriteBURAM", WriteBURAM(0, 0, []byte{1, 2})},
		{"UploadPCM", UploadPCM(0, 0, []byte{0x80})},
		{"PlayPCM", PlayPCM(PCMChannel{Channel: 0})},
		{"PlayPCMAsync", PlayPCMAsync(PCMChannel{Channel: 0})},
		{"StopPCM", StopPCM(0xFF)},
		{"RunASIC", RunASIC(ASICParams{HDotSize: 256, VDotSize: 224})},
		{"RunASICPerspective2M", RunASICPerspective2M(ASIC2MWordRAMBase, 128, 128, 48, 0, 64, 64)},
		{"RunASICAffine2M", RunASICAffine2M(ASIC2MWordRAMBase, 128, 128, 0x0100, 0x0100, 0, 64, 64, false)},
		{"KickASICAsync", KickASICAsync(0x8001, 1, 2)},
		{"SubSetLEDs", SubSetLEDs(true, false)},
		{"SubReturnWordRAM", SubReturnWordRAM()},
		{"SubSetWordRAMMode", SubSetWordRAMMode(WordRAM2M)},
		{"SubPCMInit", SubPCMInit()},
		{"SubPCMWriteWaveRAM", SubPCMWriteWaveRAM(0, []byte{1})},
		{"SubPCMConfigureChannel", SubPCMConfigureChannel(PCMChannel{})},
		{"SubPCMSetChannelMask", SubPCMSetChannelMask(0xFF)},
		{"SubASICStart", SubASICStart(ASICParams{HDotSize: 64, VDotSize: 64})},
		{"SubASICWait", SubASICWait()},
	}
	for _, tc := range checks {
		if !errors.Is(tc.err, ErrHardwareRequired) {
			t.Errorf("%s got %v, want ErrHardwareRequired", tc.name, tc.err)
		}
	}
	if _, err := SendIPCCommand(IPCCommand{Cmd: CmdPing}); !errors.Is(err, ErrHardwareRequired) {
		t.Errorf("SendIPCCommand got %v, want ErrHardwareRequired", err)
	}
	if _, err := SendIPCWithWordRAM(IPCCommand{Cmd: CmdReadSectors}); !errors.Is(err, ErrHardwareRequired) {
		t.Errorf("SendIPCWithWordRAM got %v, want ErrHardwareRequired", err)
	}
	if _, err := Ping(); !errors.Is(err, ErrHardwareRequired) {
		t.Errorf("Ping got %v, want ErrHardwareRequired", err)
	}
	if _, err := FindISOFile("MAIN.BIN"); !errors.Is(err, ErrHardwareRequired) {
		t.Errorf("FindISOFile got %v, want ErrHardwareRequired", err)
	}
	if _, _, err := PollStreamPRG(); !errors.Is(err, ErrHardwareRequired) {
		t.Errorf("PollStreamPRG got %v, want ErrHardwareRequired", err)
	}
	if IsWordRAMMainReady() {
		t.Errorf("IsWordRAMMainReady() = true on host, want false")
	}
}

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
