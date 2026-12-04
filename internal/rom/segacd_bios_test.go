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
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/arch/m68k"
)

func TestBuildCleanRoomSegaCDBIOS(t *testing.T) {
	bios, err := BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOS() failed: %v", err)
	}
	if len(bios) != SegaCDBIOSExpectedSize {
		t.Fatalf("BIOS size = %d, want %d (128 KB)", len(bios), SegaCDBIOSExpectedSize)
	}

	// Main-CPU 68000 vectors.
	if got := binary.BigEndian.Uint32(bios[0x00:0x04]); got != MDInitialSSP {
		t.Errorf("Main SSP = 0x%08X, want 0x%08X", got, MDInitialSSP)
	}
	if got := binary.BigEndian.Uint32(bios[0x04:0x08]); got != scdBIOSMainCodeBase {
		t.Errorf("Main PC = 0x%08X, want 0x%08X", got, scdBIOSMainCodeBase)
	}
	if got := binary.BigEndian.Uint32(bios[0x68:0x6C]); got != scdBIOSExtJump {
		t.Errorf("Main Level 2 Ext vector = 0x%08X, want 0x%08X", got, scdBIOSExtJump)
	}
	if got := binary.BigEndian.Uint32(bios[0x70:0x74]); got != scdBIOSHintJump {
		t.Errorf("Main Level 4 H-Int vector = 0x%08X, want 0x%08X", got, scdBIOSHintJump)
	}
	if got := binary.BigEndian.Uint32(bios[0x78:0x7C]); got != scdBIOSVintJump {
		t.Errorf("Main Level 6 V-Int vector = 0x%08X, want 0x%08X", got, scdBIOSVintJump)
	}
	for i := 0; i < scdBIOSTrapCount; i++ {
		off := (32 + i) * 4
		want := scdBIOSTrap0Jump + uint32(i)*6
		if got := binary.BigEndian.Uint32(bios[off : off+4]); got != want {
			t.Errorf("Main TRAP #%d vector = 0x%08X, want 0x%08X", i, got, want)
		}
	}
	// Main bootloader must enable VDP V-Int ($8124) so commercial IPs can drive Sub-CPU INT2.
	if !bytes.Contains(bios[scdBIOSMainCodeBase:0x0600], []byte{0x81, 0x24}) {
		t.Error("Main BIOS bootloader missing VDP reg 1 = $8124 (V-Int enabled)")
	}
	if got := binary.BigEndian.Uint16(bios[scdBIOSCompatRTE1Vec : scdBIOSCompatRTE1Vec+2]); got != 0x4E73 {
		t.Errorf("$0280 compat RTE = 0x%04X, want 0x4E73 (RTE)", got)
	}
	if got := binary.BigEndian.Uint16(bios[scdBIOSCompatRTE2Vec : scdBIOSCompatRTE2Vec+2]); got != 0x4E73 {
		t.Errorf("$028C compat RTE = 0x%04X, want 0x4E73 (RTE)", got)
	}
	if !bytes.Contains(bios[scdBIOSMainCodeBase:0x0600], []byte{0x00, 0xFF, 0xFD, 0xAE}) {
		t.Error("Main BIOS bootloader does not initialize external RAM Cart _BURAM vector $00FFFDAE")
	}

	// Standard Mega Drive header & checksum.
	if got := string(bios[0x0100:0x0110]); got != "SEGA MEGA DRIVE " {
		t.Errorf("console name = %q, want %q", got, "SEGA MEGA DRIVE ")
	}
	if got := strings.TrimSpace(string(bios[0x0120:0x0150])); got != "CHIBITEN UNIVERSAL CD BIOS" {
		t.Errorf("domestic title = %q, want %q", got, "CHIBITEN UNIVERSAL CD BIOS")
	}
	if got := strings.TrimSpace(string(bios[0x01F0:0x0200])); got != "JUE" {
		t.Errorf("region = %q, want %q", got, "JUE")
	}
	wantSum := ComputeChecksum(bios)
	gotSum := binary.BigEndian.Uint16(bios[0x018E:0x0190])
	if gotSum != wantSum {
		t.Errorf("header checksum = 0x%04X, want 0x%04X", gotSum, wantSum)
	}

	// Zero copyrighted Sega strings.
	if bytes.Contains(bios, []byte("PRODUCED BY OR UNDER LICENSE")) {
		t.Fatal("BIOS must not contain copyrighted Sega license string")
	}

	// Embedded Sub-CPU BIOS at $010000..$015FFF.
	sub := bios[scdBIOSMainSubImageOff : scdBIOSMainSubImageOff+scdBIOSSubImageSize]
	if got := binary.BigEndian.Uint32(sub[0x00:0x04]); got != scdBIOSSubInitialSSP {
		t.Errorf("Sub SSP = 0x%08X, want 0x%08X", got, scdBIOSSubInitialSSP)
	}
	if got := binary.BigEndian.Uint32(sub[0x04:0x08]); got != MDBootPC {
		t.Errorf("Sub PC = 0x%08X, want 0x%08X", got, MDBootPC)
	}
	for _, tc := range []struct {
		name string
		off  int
	}{
		{"Level 2 INT2", 26 * 4},
		{"Level 4 CDD", 28 * 4},
		{"Level 5 CDC", 29 * 4},
	} {
		vec := binary.BigEndian.Uint32(sub[tc.off : tc.off+4])
		if vec < MDBootPC || vec >= scdBIOSSubSectorBuf {
			t.Errorf("Sub %s vector = 0x%08X outside $000200..$004FFF", tc.name, vec)
		}
	}

	// Standard _BURAM ($005F16) and _CDBIOS ($005F22) jump entries.
	for _, tc := range []struct {
		name string
		addr uint32
	}{
		{"_BURAM", scdSubBURAM},
		{"_CDBIOS", scdSubCDBIOS},
	} {
		op := binary.BigEndian.Uint16(sub[tc.addr : tc.addr+2])
		dst := binary.BigEndian.Uint32(sub[tc.addr+2 : tc.addr+6])
		if op != 0x4EF9 {
			t.Errorf("%s ($%04X) opcode = 0x%04X, want 0x4EF9 (JMP abs.l)", tc.name, tc.addr, op)
		}
		if dst < MDBootPC || dst >= scdBIOSSubSectorBuf {
			t.Errorf("%s ($%04X) target = 0x%08X outside $000200..$004FFF", tc.name, tc.addr, dst)
		}
	}

	// Determinism check.
	bios2, err := BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("second BuildCleanRoomSegaCDBIOS() failed: %v", err)
	}
	if !bytes.Equal(bios, bios2) {
		t.Fatal("BuildCleanRoomSegaCDBIOS() output is not deterministic")
	}
}

func TestCleanRoomSegaCDBIOSJumpTable(t *testing.T) {
	bios, err := BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOS() failed: %v", err)
	}
	sub := bios[scdBIOSMainSubImageOff : scdBIOSMainSubImageOff+scdBIOSSubImageSize]

	entries := []struct {
		name string
		addr uint32
	}{
		{"_BIOSRESET", scdSubBIOSReset},
		{"_SETJMPTBL", scdSubSetJmpTbl},
		{"_WAITVSYNC", scdSubWaitVSync},
		{"_BURAM", scdSubBURAM},
		{"_CDSTAT", scdSubCDStatJmp},
		{"_CDBIOS", scdSubCDBIOS},
		{"_CDBIOSBOOT", scdSubCDBIOSBoot},
	}

	targets := make(map[string]uint32, len(entries))
	for _, tc := range entries {
		op := binary.BigEndian.Uint16(sub[tc.addr : tc.addr+2])
		dst := binary.BigEndian.Uint32(sub[tc.addr+2 : tc.addr+6])
		if op != 0x4EF9 {
			t.Errorf("%s ($%04X) opcode = 0x%04X, want 0x4EF9 (JMP abs.l)", tc.name, tc.addr, op)
		}
		if dst < MDBootPC || dst >= scdBIOSSubSectorBuf {
			t.Errorf("%s ($%04X) target = 0x%08X outside $000200..$004FFF", tc.name, tc.addr, dst)
		}
		targets[tc.name] = dst
	}

	// Core entry points must each target distinct handlers.
	distinct := []string{"_BIOSRESET", "_SETJMPTBL", "_WAITVSYNC", "_BURAM", "_CDBIOS", "_CDBIOSBOOT"}
	seen := make(map[uint32]string, len(distinct))
	for _, name := range distinct {
		addr := targets[name]
		if prev, ok := seen[addr]; ok {
			t.Errorf("%s and %s share identical target 0x%08X", prev, name, addr)
		}
		seen[addr] = name
	}
}

// parseDispatchTable walks consecutive `CMPI.W #imm, D0` (0x0C40, imm) +
// `BEQ.W disp16` (0x6700, disp) pairs starting at dispatchAddr inside sub.
func parseDispatchTable(sub []byte, dispatchAddr uint32) map[uint16]uint32 {
	out := make(map[uint16]uint32)
	pc := dispatchAddr
	for int(pc)+8 <= len(sub) {
		op1 := binary.BigEndian.Uint16(sub[pc : pc+2])
		if op1 != 0x0C40 { // CMPI.W #imm, D0
			break
		}
		code := binary.BigEndian.Uint16(sub[pc+2 : pc+4])
		op2 := binary.BigEndian.Uint16(sub[pc+4 : pc+6])
		if op2 != 0x6700 { // BEQ.W disp16
			break
		}
		disp := int16(binary.BigEndian.Uint16(sub[pc+6 : pc+8]))
		target := uint32(int64(pc+6) + int64(disp))
		out[code] = target
		pc += 8
	}
	return out
}

func TestCleanRoomSegaCDBIOSDispatchTables(t *testing.T) {
	bios, err := BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOS() failed: %v", err)
	}
	sub := bios[scdBIOSMainSubImageOff : scdBIOSMainSubImageOff+scdBIOSSubImageSize]

	// 1. Verify every required _CDBIOS function code is dispatched cleanly.
	cdBIOSAddr := binary.BigEndian.Uint32(sub[scdSubCDBIOS+2 : scdSubCDBIOS+6])
	cdTable := parseDispatchTable(sub, cdBIOSAddr)

	wantCDBIOS := []uint16{
		cdBIOSMSCStop, cdBIOSMSCPauseOn, cdBIOSMSCPauseOff,
		cdBIOSMSCScanFF, cdBIOSMSCScanFR, cdBIOSMSCScanOff,
		cdBIOSROMPauseOn, cdBIOSROMPauseOff,
		cdBIOSDRVOpen, cdBIOSDRVInit,
		cdBIOSMSCPlay, cdBIOSMSCPlay1, cdBIOSMSCPlayR, cdBIOSMSCPlayT,
		cdBIOSMSCSeek, cdBIOSMSCSeekT, cdBIOSROMRead, cdBIOSROMSeek, cdBIOSMSCSeek1,
		cdBIOSROMReadN, cdBIOSROMReadE,
		cdBIOSCDBChk, cdBIOSCDBStat, cdBIOSCDBTOCWrite, cdBIOSCDBTOCRead, cdBIOSCDBPause,
		scdBIOSFDRSet, scdBIOSFDRChg,
		cdBIOSCDCStart, cdBIOSCDCStartP, cdBIOSCDCStop, cdBIOSCDCStat,
		cdBIOSCDCRead, cdBIOSCDCTrn, cdBIOSCDCAck,
		cdBIOSSCDInit, cdBIOSSCDStart, cdBIOSSCDStop, cdBIOSSCDStat,
		cdBIOSSCDRead, cdBIOSSCDPQ, cdBIOSSCDPQL,
		cdBIOSLEDSet,
	}
	for _, code := range wantCDBIOS {
		target, ok := cdTable[code]
		if !ok {
			t.Errorf("_CDBIOS dispatch missing function code 0x%04X", code)
			continue
		}
		if target < MDBootPC || target >= scdBIOSSubSectorBuf {
			t.Errorf("_CDBIOS code 0x%04X target 0x%08X outside $000200..$004FFF", code, target)
		}
	}

	// Verify Sega CD Fader register ($00FF8034) and TOC table ($00005820) are referenced.
	var faderBytes [4]byte
	binary.BigEndian.PutUint32(faderBytes[:], scdBIOSSubFader)
	if !bytes.Contains(sub[MDBootPC:scdBIOSSubSectorBuf], faderBytes[:]) {
		t.Error("Sub-CPU BIOS does not reference Sega CD Fader register $00FF8034")
	}
	var tocBytes [4]byte
	binary.BigEndian.PutUint32(tocBytes[:], scdBIOSSubTOCTable)
	if !bytes.Contains(sub[MDBootPC:scdBIOSSubSectorBuf], tocBytes[:]) {
		t.Error("Sub-CPU BIOS does not reference TOC table $00005820")
	}
	var fifoBytes [4]byte
	binary.BigEndian.PutUint32(fifoBytes[:], scdBIOSSubCDCFIFOBuf)
	if !bytes.Contains(sub[MDBootPC:scdBIOSSubSectorBuf], fifoBytes[:]) {
		t.Error("Sub-CPU BIOS does not reference 4-sector CDC FIFO buffer $00005DA0")
	}

	// 2. Verify every required _BURAM function code ($0000..$0008) is dispatched to distinct handlers.
	buramAddr := binary.BigEndian.Uint32(sub[scdSubBURAM+2 : scdSubBURAM+6])
	buramTable := parseDispatchTable(sub, buramAddr)

	wantBURAM := []uint16{
		buramInit, buramStat, buramSearch, buramRead, buramWrite,
		buramDelete, buramFormat, buramDir, buramVerify,
	}
	seenBURAM := make(map[uint32]uint16, len(wantBURAM))
	for _, code := range wantBURAM {
		target, ok := buramTable[code]
		if !ok {
			t.Errorf("_BURAM dispatch missing function code 0x%04X", code)
			continue
		}
		if target < MDBootPC || target >= scdBIOSSubSectorBuf {
			t.Errorf("_BURAM code 0x%04X target 0x%08X outside $000200..$004FFF", code, target)
		}
		if prev, dup := seenBURAM[target]; dup {
			t.Errorf("_BURAM codes 0x%04X and 0x%04X share identical handler 0x%08X", prev, code, target)
		}
		seenBURAM[target] = code
	}
}

func TestBuildCleanRoomSegaCDBIOSWithUI(t *testing.T) {
	// Reject nil unit (fail fast).
	if _, err := BuildCleanRoomSegaCDBIOSWithUI(nil); err == nil {
		t.Fatal("BuildCleanRoomSegaCDBIOSWithUI(nil) succeeded, want error")
	}

	// Build a synthetic CompiledUnit with entry code and a sentinel rodata payload.
	unit := &m68k.CompiledUnit{
		Code:        []byte{0x4E, 0x71, 0x60, 0xFE}, // NOP; BRA.S -2
		Rodata:      []byte("CHIBITEN-UI-SENTINEL"),
		EntrySymbol: "main.main",
		Symbols:     map[string]m68k.SymbolDef{"main.main": {Name: "main.main", Section: m68k.SecCode, Offset: 0}},
	}

	bios, err := BuildCleanRoomSegaCDBIOSWithUI(unit)
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOSWithUI() failed: %v", err)
	}
	if len(bios) != SegaCDBIOSExpectedSize {
		t.Fatalf("BIOS size = %d, want %d", len(bios), SegaCDBIOSExpectedSize)
	}

	// Reset PC routes through entry trampoline ($016300) and V-Int through BIOS RAM ($FFFD0C).
	if got := binary.BigEndian.Uint32(bios[0x04:0x08]); got != scdBIOSUIEntryTrampOff {
		t.Errorf("Reset PC = 0x%08X, want 0x%08X", got, scdBIOSUIEntryTrampOff)
	}
	if got := binary.BigEndian.Uint32(bios[0x78:0x7C]); got != scdBIOSVintJump {
		t.Errorf("Main UI V-Int vector = 0x%08X, want 0x%08X", got, scdBIOSVintJump)
	}
	// Linked UI code lives directly at $000500 with compat vectors at $0280/$028C/$0364/$0368.
	if !bytes.Equal(bios[0x0500:0x0504], []byte{0x4E, 0x71, 0x60, 0xFE}) {
		t.Errorf("Main UI code not linked at $000500")
	}
	if !bytes.Contains(bios[0x0504:0x0540], []byte("CHIBITEN-UI-SENTINEL")) {
		t.Errorf("Main UI rodata sentinel not linked after code at $000504")
	}
	if got := binary.BigEndian.Uint16(bios[scdBIOSCompatRTE1Vec : scdBIOSCompatRTE1Vec+2]); got != 0x4E73 {
		t.Errorf("$0280 compat RTE = 0x%04X, want 0x4E73 (RTE)", got)
	}
	if got := binary.BigEndian.Uint16(bios[scdBIOSCompatRTE2Vec : scdBIOSCompatRTE2Vec+2]); got != 0x4E73 {
		t.Errorf("$028C compat RTE = 0x%04X, want 0x4E73 (RTE)", got)
	}
	if !bytes.Contains(bios[scdBIOSUIHelperBootOff:scdBIOSUIEntryTrampOff], []byte{0x00, 0xFF, 0xFD, 0xAE}) {
		t.Error("UI bootHelper does not initialize external RAM Cart _BURAM vector $00FFFDAE")
	}
	if got := binary.BigEndian.Uint16(bios[scdBIOSCompatNoopVec : scdBIOSCompatNoopVec+2]); got != 0x4E75 {
		t.Errorf("$0364 compat noop = 0x%04X, want 0x4E75 (RTS)", got)
	}
	if got := binary.BigEndian.Uint16(bios[scdBIOSCompatSetVIntVec : scdBIOSCompatSetVIntVec+2]); got != 0x4EF9 {
		t.Errorf("$0368 compat _SETVINT = 0x%04X, want 0x4EF9 (JMP)", got)
	}
	if !bytes.Contains(bios[scdBIOSUIHelperBootOff:scdBIOSUIEntryTrampOff], []byte{0x81, 0x24}) {
		t.Error("UI bootHelper missing VDP reg 1 = $8124 (V-Int enabled)")
	}

	// Clean-room BIOS header and checksum patched across full 128 KB.
	if got := strings.TrimSpace(string(bios[0x0120:0x0150])); got != "CHIBITEN UNIVERSAL CD BIOS" {
		t.Errorf("domestic title = %q, want %q", got, "CHIBITEN UNIVERSAL CD BIOS")
	}
	if got := binary.BigEndian.Uint32(bios[0x01A4:0x01A8]); got != uint32(SegaCDBIOSExpectedSize-1) {
		t.Errorf("ROM end = 0x%08X, want 0x%08X", got, uint32(SegaCDBIOSExpectedSize-1))
	}
	wantSum := ComputeChecksum(bios)
	if gotSum := binary.BigEndian.Uint16(bios[0x018E:0x0190]); gotSum != wantSum {
		t.Errorf("header checksum = 0x%04X, want 0x%04X", gotSum, wantSum)
	}

	// Embedded Sub-CPU BIOS at $010000..$015FFF matches BuildCleanRoomSegaCDBIOS().
	baseBIOS, err := BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOS() failed: %v", err)
	}
	if !bytes.Equal(
		bios[scdBIOSMainSubImageOff:scdBIOSMainSubImageOff+scdBIOSSubImageSize],
		baseBIOS[scdBIOSMainSubImageOff:scdBIOSMainSubImageOff+scdBIOSSubImageSize],
	) {
		t.Error("embedded Sub-CPU BIOS differs from BuildCleanRoomSegaCDBIOS()")
	}

	// Zero copyrighted Sega bytes.
	if bytes.Contains(bios, []byte("PRODUCED BY OR UNDER LICENSE")) {
		t.Fatal("BIOS must not contain copyrighted Sega license string")
	}
}
