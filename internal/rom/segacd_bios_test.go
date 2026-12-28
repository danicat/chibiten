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
	if got := binary.BigEndian.Uint32(bios[0x00:0x04]); got != SegaCDInitialSSP {
		t.Errorf("Main SSP = 0x%08X, want 0x%08X", got, SegaCDInitialSSP)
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

func TestCleanRoomSegaCDBIOSIntro1MCommands(t *testing.T) {
	bios, err := BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOS() failed: %v", err)
	}
	subCode := bios[scdBIOSMainSubImageOff+MDBootPC : scdBIOSMainSubImageOff+scdBIOSSubSectorBuf]

	// 1. Preserve all existing $B1..$B7 commands alongside new $B8..$BA 1M/1M intro commands.
	for _, cmd := range []byte{
		scdBIOSUICmdPlay,
		scdBIOSUICmdStop,
		scdBIOSUICmdPause,
		scdBIOSUICmdBoot,
		scdBIOSUICmdBURAMDir,
		scdBIOSUICmdBURAMDel,
		scdBIOSUICmdBURAMFmt,
		scdBIOSUICmdIntro1MStart,
		scdBIOSUICmdIntro1MStep,
		scdBIOSUICmdIntro1MEnd,
	} {
		// CMPI.B #cmd, D7 => 0x0C07 0x00<cmd>
		pat := []byte{0x0C, 0x07, 0x00, cmd}
		if !bytes.Contains(subCode, pat) {
			t.Errorf("Sub-CPU BIOS UI loop missing dispatch for command 0x%02X", cmd)
		}
	}

	// 2. Verify async $B9 busy flag ($BB) write to SubFlag ($00FF800F).
	busyWrite := []byte{0x13, 0xFC, 0x00, scdBIOSUIIntroBusy, 0x00, 0xFF, 0x80, 0x0F}
	if !bytes.Contains(subCode, busyWrite) {
		t.Error("Sub-CPU BIOS missing async $B9 busy status write ($BB -> $00FF800F)")
	}

	// 3. Verify 1M/1M Word RAM mode entry (0x04 -> $00FF8003), RET bank flip (BCHG #0, $00FF8003),
	//    and clean 2M restore (0x01 -> $00FF8003).
	enter1M := []byte{0x13, 0xFC, 0x00, 0x04, 0x00, 0xFF, 0x80, 0x03}
	if !bytes.Contains(subCode, enter1M) {
		t.Error("Sub-CPU BIOS missing 1M/1M mode entry write (0x04 -> $00FF8003)")
	}
	flipRET := []byte{0x08, 0x79, 0x00, 0x00, 0x00, 0xFF, 0x80, 0x03}
	if !bytes.Contains(subCode, flipRET) {
		t.Error("Sub-CPU BIOS missing 1M/1M RET bank flip (BCHG #0, $00FF8003)")
	}
	restore2M := []byte{0x13, 0xFC, 0x00, 0x01, 0x00, 0xFF, 0x80, 0x03}
	if !bytes.Contains(subCode, restore2M) {
		t.Error("Sub-CPU BIOS missing 2M restore write (0x01 -> $00FF8003)")
	}

	// 4. Verify Sub-CPU 1M Word RAM ($000C0000) and PRG-RAM master/LUT addresses are referenced.
	for _, tc := range []struct {
		name string
		addr uint32
	}{
		{"SubWordRAM1MBase", scdSubWordRAM1MBase},
		{"IntroMaster", scdBIOSIntroMaster},
		{"IntroLUTCyan", scdBIOSIntroLUTCyan},
		{"IntroLUTRose", scdBIOSIntroLUTRose},
		{"IntroLUTSoft", scdBIOSIntroLUTSoft},
		{"IntroLUTAurCool", scdBIOSIntroLUTAurCool},
		{"IntroLUTAurPeak", scdBIOSIntroLUTAurPeak},
		{"IntroLUTAurWarm", scdBIOSIntroLUTAurWarm},
		{"IntroLUTLxToDx", scdBIOSIntroLUTLxToDx},
	} {
		var buf [4]byte
		binary.BigEndian.PutUint32(buf[:], tc.addr)
		if !bytes.Contains(subCode, buf[:]) {
			t.Errorf("Sub-CPU BIOS does not reference %s ($%08X)", tc.name, tc.addr)
		}
	}
}

// subIntroM68kSim is a focused big-endian M68000 simulator for verifying the
// Sub-68K $B8/$B9 1M/1M Word RAM intro routines bit-for-bit against a Go oracle.
type subIntroM68kSim struct {
	d  [8]uint32
	a  [8]uint32
	pc uint32
	// CCR flags
	n, z, v, c bool
	sr         uint16 // upper SR bits (supervisor + interrupt mask)

	prgRAM  [512 * 1024]byte // $000000..$07FFFF
	bank0   [128 * 1024]byte // 1M Word RAM Bank 0
	bank1   [128 * 1024]byte // 1M Word RAM Bank 1
	memMode uint8            // $FF8003 (bit2=MODE, bit0=RET: 0->Sub=Bank1, 1->Sub=Bank0)
	comcmd  [8]uint16        // $FF8010..$FF801F

	faderReg    uint16     // $FF8034 last written 16-bit Fader value
	faderWrites []uint16   // log of every 16-bit write to $FF8034
	cddStat     [10]byte   // $FF8038..$FF8041 RS0..RS9
	cddCmd      [10]byte   // $FF8042..$FF804B CMD0..CMD9
	cddCmdLog   [][10]byte // committed CDD commands (on write to $FF804B)

	insns  int
	cycles int
}

func (s *subIntroM68kSim) subBank() []byte {
	if (s.memMode & 1) == 0 {
		return s.bank1[:]
	}
	return s.bank0[:]
}

func (s *subIntroM68kSim) read8(t *testing.T, addr uint32) uint8 {
	addr &= 0xFFFFFF
	switch {
	case addr < uint32(len(s.prgRAM)):
		return s.prgRAM[addr]
	case addr >= scdSubWordRAM1MBase && addr < scdSubWordRAM1MBase+uint32(len(s.bank0)):
		return s.subBank()[addr-scdSubWordRAM1MBase]
	case addr == scdSubMemModeByte:
		return s.memMode
	case addr >= scdSubCOMCMD0 && addr < scdSubCOMCMD0+16:
		off := addr - scdSubCOMCMD0
		w := s.comcmd[off>>1]
		if (off & 1) == 0 {
			return uint8(w >> 8)
		}
		return uint8(w)
	case addr >= scdBIOSSubCDDStat0 && addr < scdBIOSSubCDDStat0+10:
		return s.cddStat[addr-scdBIOSSubCDDStat0]
	case addr == scdBIOSSubFader:
		return uint8(s.faderReg >> 8)
	case addr == scdBIOSSubFader+1:
		return uint8(s.faderReg)
	default:
		t.Fatalf("sim read8 out of bounds: $%06X at PC=$%06X", addr, s.pc)
		return 0
	}
}

func (s *subIntroM68kSim) write8(t *testing.T, addr uint32, v uint8) {
	addr &= 0xFFFFFF
	switch {
	case addr < uint32(len(s.prgRAM)):
		s.prgRAM[addr] = v
	case addr >= scdSubWordRAM1MBase && addr < scdSubWordRAM1MBase+uint32(len(s.bank0)):
		s.subBank()[addr-scdSubWordRAM1MBase] = v
	case addr == scdSubMemModeByte:
		s.memMode = v
	case addr == scdBIOSSubCDDCtrl, addr == scdBIOSSubCDCRS0, addr == scdBIOSSubCDCRS1:
		// HOCK / CDD control and LC89510 CDC register writes.
	case addr == scdBIOSSubFader:
		s.faderReg = (s.faderReg & 0x00FF) | (uint16(v) << 8)
	case addr == scdBIOSSubFader+1:
		s.faderReg = (s.faderReg & 0xFF00) | uint16(v)
		s.faderWrites = append(s.faderWrites, s.faderReg)
	case addr >= scdBIOSSubCDDCmd0 && addr < scdBIOSSubCDDCmd0+10:
		idx := addr - scdBIOSSubCDDCmd0
		s.cddCmd[idx] = v & 0x0F
		if idx == 9 {
			s.cddCmdLog = append(s.cddCmdLog, s.cddCmd)
		}
	default:
		t.Fatalf("sim write8 out of bounds: $%06X=$%02X at PC=$%06X", addr, v, s.pc)
	}
}

func (s *subIntroM68kSim) read16(t *testing.T, addr uint32) uint16 {
	return uint16(s.read8(t, addr))<<8 | uint16(s.read8(t, addr+1))
}

func (s *subIntroM68kSim) write16(t *testing.T, addr uint32, v uint16) {
	s.write8(t, addr, uint8(v>>8))
	s.write8(t, addr+1, uint8(v))
}

func (s *subIntroM68kSim) read32(t *testing.T, addr uint32) uint32 {
	return uint32(s.read16(t, addr))<<16 | uint32(s.read16(t, addr+2))
}

func (s *subIntroM68kSim) write32(t *testing.T, addr uint32, v uint32) {
	s.write16(t, addr, uint16(v>>16))
	s.write16(t, addr+2, uint16(v))
}

func (s *subIntroM68kSim) fetch16(t *testing.T) uint16 {
	w := s.read16(t, s.pc)
	s.pc += 2
	return w
}

func (s *subIntroM68kSim) fetch32(t *testing.T) uint32 {
	v := s.read32(t, s.pc)
	s.pc += 4
	return v
}

func (s *subIntroM68kSim) setNZ(v uint32, sz int) {
	switch sz {
	case 1:
		s.n = (v & 0x80) != 0
		s.z = (v & 0xFF) == 0
	case 2:
		s.n = (v & 0x8000) != 0
		s.z = (v & 0xFFFF) == 0
	case 4:
		s.n = (v & 0x80000000) != 0
		s.z = v == 0
	}
	s.v, s.c = false, false
}

func (s *subIntroM68kSim) setSubFlags(dst, src uint32, sz int) uint32 {
	var mask, sign uint32
	switch sz {
	case 1:
		mask, sign = 0xFF, 0x80
	case 2:
		mask, sign = 0xFFFF, 0x8000
	case 4:
		mask, sign = 0xFFFFFFFF, 0x80000000
	}
	d := dst & mask
	sr := src & mask
	res := (d - sr) & mask
	s.n = (res & sign) != 0
	s.z = res == 0
	s.c = sr > d
	s.v = ((d ^ sr) & (d ^ res) & sign) != 0
	return res
}

func (s *subIntroM68kSim) setAddFlags(dst, src uint32, sz int) uint32 {
	var mask, sign uint32
	switch sz {
	case 1:
		mask, sign = 0xFF, 0x80
	case 2:
		mask, sign = 0xFFFF, 0x8000
	case 4:
		mask, sign = 0xFFFFFFFF, 0x80000000
	}
	d := dst & mask
	sr := src & mask
	sum := uint64(d) + uint64(sr)
	res := uint32(sum) & mask
	s.n = (res & sign) != 0
	s.z = res == 0
	s.c = sum > uint64(mask)
	s.v = ((^(d ^ sr)) & (d ^ res) & sign) != 0
	return res
}

func (s *subIntroM68kSim) condTrue(cc uint16) bool {
	switch cc {
	case 0x0:
		return true
	case 0x1:
		return false
	case 0x2:
		return !s.c && !s.z // HI
	case 0x3:
		return s.c || s.z // LS
	case 0x4:
		return !s.c // CC/HS
	case 0x5:
		return s.c // CS/LO
	case 0x6:
		return !s.z // NE
	case 0x7:
		return s.z // EQ
	case 0xA:
		return !s.n // PL
	case 0xB:
		return s.n // MI
	case 0xC:
		return s.n == s.v // GE
	case 0xD:
		return s.n != s.v // LT
	case 0xE:
		return !s.z && (s.n == s.v) // GT
	case 0xF:
		return s.z || (s.n != s.v) // LE
	default:
		panic("unsupported cc")
	}
}

func (s *subIntroM68kSim) readEA(t *testing.T, mode, reg uint16, sz int) (uint32, uint32, bool) {
	// Returns (value, addrIfMem, isMem)
	switch mode {
	case 0: // Dn
		return s.d[reg], 0, false
	case 1: // An
		return s.a[reg], 0, false
	case 2: // (An)
		addr := s.a[reg]
		return s.readSized(t, addr, sz), addr, true
	case 3: // (An)+
		addr := s.a[reg]
		v := s.readSized(t, addr, sz)
		inc := uint32(sz)
		if reg == 7 && inc == 1 {
			inc = 2
		}
		s.a[reg] += inc
		return v, addr, true
	case 4: // -(An)
		dec := uint32(sz)
		if reg == 7 && dec == 1 {
			dec = 2
		}
		s.a[reg] -= dec
		addr := s.a[reg]
		return s.readSized(t, addr, sz), addr, true
	case 5: // d16(An)
		disp := int32(int16(s.fetch16(t)))
		addr := uint32(int32(s.a[reg]) + disp)
		return s.readSized(t, addr, sz), addr, true
	case 6: // d8(An, Xn)
		ext := s.fetch16(t)
		disp := int32(int8(ext & 0xFF))
		xreg := (ext >> 12) & 7
		var idx int32
		if (ext & 0x8000) != 0 {
			idx = int32(s.a[xreg])
		} else {
			idx = int32(s.d[xreg])
		}
		if (ext & 0x0800) == 0 {
			idx = int32(int16(idx))
		}
		addr := uint32(int32(s.a[reg]) + idx + disp)
		return s.readSized(t, addr, sz), addr, true
	case 7:
		switch reg {
		case 1: // abs.L
			addr := s.fetch32(t)
			return s.readSized(t, addr, sz), addr, true
		case 4: // #imm
			if sz == 4 {
				return s.fetch32(t), 0, false
			}
			v := uint32(s.fetch16(t))
			if sz == 1 {
				v &= 0xFF
			}
			return v, 0, false
		}
	}
	t.Fatalf("sim unsupported readEA mode=%d reg=%d sz=%d at PC=$%06X", mode, reg, sz, s.pc)
	return 0, 0, false
}

func (s *subIntroM68kSim) resolveAddr(t *testing.T, mode, reg uint16, sz int) uint32 {
	switch mode {
	case 2:
		return s.a[reg]
	case 3:
		addr := s.a[reg]
		inc := uint32(sz)
		if reg == 7 && inc == 1 {
			inc = 2
		}
		s.a[reg] += inc
		return addr
	case 4:
		dec := uint32(sz)
		if reg == 7 && dec == 1 {
			dec = 2
		}
		s.a[reg] -= dec
		return s.a[reg]
	case 5:
		disp := int32(int16(s.fetch16(t)))
		return uint32(int32(s.a[reg]) + disp)
	case 6:
		ext := s.fetch16(t)
		disp := int32(int8(ext & 0xFF))
		xreg := (ext >> 12) & 7
		var idx int32
		if (ext & 0x8000) != 0 {
			idx = int32(s.a[xreg])
		} else {
			idx = int32(s.d[xreg])
		}
		if (ext & 0x0800) == 0 {
			idx = int32(int16(idx))
		}
		return uint32(int32(s.a[reg]) + idx + disp)
	case 7:
		if reg == 1 {
			return s.fetch32(t)
		}
	}
	t.Fatalf("sim unsupported resolveAddr mode=%d reg=%d at PC=$%06X", mode, reg, s.pc)
	return 0
}

func (s *subIntroM68kSim) readSized(t *testing.T, addr uint32, sz int) uint32 {
	switch sz {
	case 1:
		return uint32(s.read8(t, addr))
	case 2:
		return uint32(s.read16(t, addr))
	case 4:
		return s.read32(t, addr)
	}
	t.Fatalf("bad read size %d", sz)
	return 0
}

func (s *subIntroM68kSim) writeSized(t *testing.T, addr uint32, v uint32, sz int) {
	switch sz {
	case 1:
		s.write8(t, addr, uint8(v))
	case 2:
		s.write16(t, addr, uint16(v))
	case 4:
		s.write32(t, addr, v)
	}
}

func (s *subIntroM68kSim) writeD(reg uint16, v uint32, sz int) {
	switch sz {
	case 1:
		s.d[reg] = (s.d[reg] & 0xFFFFFF00) | (v & 0xFF)
	case 2:
		s.d[reg] = (s.d[reg] & 0xFFFF0000) | (v & 0xFFFF)
	case 4:
		s.d[reg] = v
	}
}

func (s *subIntroM68kSim) callSub(t *testing.T, entry uint32, maxInsns int) int {
	const sentinelPC = uint32(0x00DEAD00)
	s.a[7] -= 4
	s.write32(t, s.a[7], sentinelPC)
	s.pc = entry
	return s.runLoop(t, sentinelPC, maxInsns)
}

func (s *subIntroM68kSim) callIRQ(t *testing.T, entry uint32, maxInsns int) int {
	const sentinelPC = uint32(0x00DEAD00)
	s.a[7] -= 4
	s.write32(t, s.a[7], sentinelPC)
	s.a[7] -= 2
	s.write16(t, s.a[7], s.getSR())
	s.pc = entry
	return s.runLoop(t, sentinelPC, maxInsns)
}

func (s *subIntroM68kSim) runLoop(t *testing.T, sentinelPC uint32, maxInsns int) int {
	start := s.insns
	startCyc := s.cycles
	for s.pc != sentinelPC {
		if s.insns-start > maxInsns {
			t.Fatalf("sim exceeded %d instructions at PC=$%06X", maxInsns, s.pc)
		}
		opPC := s.pc
		op := s.fetch16(t)
		s.insns++
		top := op >> 12

		switch {
		case op == 0x4E71: // NOP
			s.cycles += 4
		case op == 0x4E73: // RTE
			s.cycles += 20
			sr := s.read16(t, s.a[7])
			s.a[7] += 2
			s.pc = s.read32(t, s.a[7])
			s.a[7] += 4
			s.setSR(sr)
		case op == 0x4E75: // RTS
			s.cycles += 16
			s.pc = s.read32(t, s.a[7])
			s.a[7] += 4
		case op == 0x007C: // ORI #imm, SR
			s.cycles += 20
			imm := s.fetch16(t)
			s.setSR(s.getSR() | imm)
		case op == 0x023C: // ANDI #imm, CCR
			s.cycles += 20
			imm := s.fetch16(t) & 0x1F
			s.setSR((s.getSR() & 0xFFE0) | (s.getSR() & imm))
		case op == 0x003C: // ORI #imm, CCR
			s.cycles += 20
			imm := s.fetch16(t) & 0x1F
			s.setSR(s.getSR() | imm)
		case (op & 0xFFC0) == 0x40C0: // MOVE SR, <ea>
			s.cycles += 8
			mode, reg := (op>>3)&7, op&7
			if mode == 0 {
				s.writeD(reg, uint32(s.getSR()), 2)
			} else {
				addr := s.resolveAddr(t, mode, reg, 2)
				s.write16(t, addr, s.getSR())
			}
		case (op & 0xFFC0) == 0x46C0: // MOVE <ea>, SR
			s.cycles += 12
			mode, reg := (op>>3)&7, op&7
			v, _, _ := s.readEA(t, mode, reg, 2)
			s.setSR(uint16(v))
		case (op & 0xFFF8) == 0x4840: // SWAP Dn
			s.cycles += 4
			reg := op & 7
			v := s.d[reg]
			s.d[reg] = (v >> 16) | (v << 16)
			s.setNZ(s.d[reg], 4)
		case (op & 0xFF00) == 0x4600 && ((op>>6)&3) != 3: // NOT
			s.cycles += 4
			sz := 1 << ((op >> 6) & 3)
			mode, reg := (op>>3)&7, op&7
			if mode != 0 {
				t.Fatalf("sim unsupported NOT ea at PC=$%06X", opPC)
			}
			res := ^s.d[reg]
			s.writeD(reg, res, sz)
			s.setNZ(res, sz)
		case top == 0x8 && ((op>>6)&7) == 3: // DIVU.W <ea>, Dn
			s.cycles += 140
			reg := (op >> 9) & 7
			srcMode, srcReg := (op>>3)&7, op&7
			v, _, _ := s.readEA(t, srcMode, srcReg, 2)
			div := v & 0xFFFF
			if div == 0 {
				t.Fatalf("sim DIVU by zero at PC=$%06X", opPC)
			}
			q := s.d[reg] / div
			r := s.d[reg] % div
			s.d[reg] = (r << 16) | (q & 0xFFFF)
			s.setNZ(q, 2)
		case top == 0x8 && ((op>>6)&3) != 3: // OR
			reg := (op >> 9) & 7
			opmode := (op >> 6) & 7
			sz := 1 << (opmode & 3)
			srcMode, srcReg := (op>>3)&7, op&7
			s.cycles += 4 + m68kEACycles(srcMode, srcReg, sz)
			if (opmode & 4) == 0 {
				v, _, _ := s.readEA(t, srcMode, srcReg, sz)
				res := s.d[reg] | v
				s.writeD(reg, res, sz)
				s.setNZ(res, sz)
			} else {
				addr := s.resolveAddr(t, srcMode, srcReg, sz)
				cur := s.readSized(t, addr, sz)
				res := cur | s.d[reg]
				s.writeSized(t, addr, res, sz)
				s.setNZ(res, sz)
			}
		case top == 0x1 || top == 0x2 || top == 0x3: // MOVE / MOVEA
			sz := 1
			if top == 0x3 {
				sz = 2
			} else if top == 0x2 {
				sz = 4
			}
			srcMode, srcReg := (op>>3)&7, op&7
			dstMode, dstReg := (op>>6)&7, (op>>9)&7
			s.cycles += 4 + m68kEACycles(srcMode, srcReg, sz) + m68kEACycles(dstMode, dstReg, sz)
			val, _, _ := s.readEA(t, srcMode, srcReg, sz)
			if dstMode == 1 { // MOVEA
				if sz == 2 {
					s.a[dstReg] = uint32(int32(int16(val)))
				} else {
					s.a[dstReg] = val
				}
			} else {
				if dstMode == 0 {
					s.writeD(dstReg, val, sz)
				} else {
					addr := s.resolveAddr(t, dstMode, dstReg, sz)
					s.writeSized(t, addr, val, sz)
				}
				s.setNZ(val, sz)
			}
		case top == 0x7 && (op&0x0100) == 0: // MOVEQ
			s.cycles += 4
			reg := (op >> 9) & 7
			val := uint32(int32(int8(op & 0xFF)))
			s.d[reg] = val
			s.setNZ(val, 4)
		case top == 0x6: // Bcc / BRA / BSR
			cc := (op >> 8) & 0xF
			disp := int32(int8(op & 0xFF))
			base := s.pc
			isWord := disp == 0
			if isWord {
				disp = int32(int16(s.fetch16(t)))
			}
			if cc == 0x1 { // BSR
				s.cycles += 18
				s.a[7] -= 4
				s.write32(t, s.a[7], s.pc)
				s.pc = uint32(int32(base) + disp)
			} else if s.condTrue(cc) {
				s.cycles += 10
				s.pc = uint32(int32(base) + disp)
			} else if isWord {
				s.cycles += 12
			} else {
				s.cycles += 8
			}
		case (op & 0xF0F8) == 0x50C8: // DBcc
			cc := (op >> 8) & 0xF
			reg := op & 7
			base := s.pc
			disp := int32(int16(s.fetch16(t)))
			if !s.condTrue(cc) {
				cnt := uint16(s.d[reg]) - 1
				s.writeD(reg, uint32(cnt), 2)
				if cnt != 0xFFFF {
					s.cycles += 10
					s.pc = uint32(int32(base) + disp)
				} else {
					s.cycles += 14
				}
			} else {
				s.cycles += 12
			}
		case (op&0xF000) == 0x5000 && ((op>>6)&3) != 3: // ADDQ / SUBQ
			isSub := (op & 0x0100) != 0
			imm := uint32((op >> 9) & 7)
			if imm == 0 {
				imm = 8
			}
			sz := 1 << ((op >> 6) & 3)
			mode, reg := (op>>3)&7, op&7
			if mode == 1 { // An
				s.cycles += 8
				if isSub {
					s.a[reg] -= imm
				} else {
					s.a[reg] += imm
				}
			} else if mode == 0 {
				if sz == 4 {
					s.cycles += 8
				} else {
					s.cycles += 4
				}
				var res uint32
				if isSub {
					res = s.setSubFlags(s.d[reg], imm, sz)
				} else {
					res = s.setAddFlags(s.d[reg], imm, sz)
				}
				s.writeD(reg, res, sz)
			} else {
				s.cycles += 8 + m68kEACycles(mode, reg, sz)
				addr := s.resolveAddr(t, mode, reg, sz)
				cur := s.readSized(t, addr, sz)
				var res uint32
				if isSub {
					res = s.setSubFlags(cur, imm, sz)
				} else {
					res = s.setAddFlags(cur, imm, sz)
				}
				s.writeSized(t, addr, res, sz)
			}
		case top == 0x0 && ((op&0xFF00) == 0x0200 || (op&0xFF00) == 0x0400 || (op&0xFF00) == 0x0600 || (op&0xFF00) == 0x0C00):
			// ANDI / SUBI / ADDI / CMPI
			sz := 1 << ((op >> 6) & 3)
			var imm uint32
			if sz == 4 {
				imm = s.fetch32(t)
				s.cycles += 16
			} else {
				imm = uint32(s.fetch16(t))
				s.cycles += 8
				if sz == 1 {
					imm &= 0xFF
				}
			}
			mode, reg := (op>>3)&7, op&7
			var cur, addr uint32
			if mode == 0 {
				cur = s.d[reg]
			} else {
				s.cycles += 4 + m68kEACycles(mode, reg, sz)
				addr = s.resolveAddr(t, mode, reg, sz)
				cur = s.readSized(t, addr, sz)
			}
			var res uint32
			writeBack := true
			switch op & 0xFF00 {
			case 0x0200: // ANDI
				res = cur & imm
				s.setNZ(res, sz)
			case 0x0400: // SUBI
				res = s.setSubFlags(cur, imm, sz)
			case 0x0600: // ADDI
				res = s.setAddFlags(cur, imm, sz)
			case 0x0C00: // CMPI
				_ = s.setSubFlags(cur, imm, sz)
				writeBack = false
			}
			if writeBack {
				if mode == 0 {
					s.writeD(reg, res, sz)
				} else {
					s.writeSized(t, addr, res, sz)
				}
			}
		case (op & 0xFFC0) == 0x0800: // BTST #imm, ea
			bit := s.fetch16(t) & 0x1F
			mode, reg := (op>>3)&7, op&7
			if mode == 0 {
				s.cycles += 10
				s.z = (s.d[reg] & (1 << (bit & 31))) == 0
			} else {
				s.cycles += 8 + m68kEACycles(mode, reg, 1)
				v, _, _ := s.readEA(t, mode, reg, 1)
				s.z = (v & (1 << (bit & 7))) == 0
			}
		case (op & 0xFFC0) == 0x0840: // BCHG #imm, ea
			bit := s.fetch16(t) & 0x1F
			mode, reg := (op>>3)&7, op&7
			if mode == 0 {
				s.cycles += 12
				m := uint32(1) << (bit & 31)
				s.z = (s.d[reg] & m) == 0
				s.d[reg] ^= m
			} else {
				s.cycles += 12 + m68kEACycles(mode, reg, 1)
				addr := s.resolveAddr(t, mode, reg, 1)
				v := s.read8(t, addr)
				m := uint8(1) << (bit & 7)
				s.z = (v & m) == 0
				s.write8(t, addr, v^m)
			}
		case (op & 0xFB80) == 0x4880: // MOVEM.L
			toReg := (op & 0x0400) != 0
			mask := s.fetch16(t)
			mode, reg := (op>>3)&7, op&7
			s.cycles += 12
			if !toReg && mode == 4 { // predec -(SP)
				for i := 0; i < 16; i++ {
					if (mask & (1 << uint(i))) != 0 {
						s.cycles += 8
						r := 15 - i
						var v uint32
						if r < 8 {
							v = s.d[r]
						} else {
							v = s.a[r-8]
						}
						s.a[reg] -= 4
						s.write32(t, s.a[reg], v)
					}
				}
			} else if toReg && mode == 3 { // postinc (SP)+
				for r := 0; r < 16; r++ {
					if (mask & (1 << uint(r))) != 0 {
						s.cycles += 8
						v := s.read32(t, s.a[reg])
						s.a[reg] += 4
						if r < 8 {
							s.d[r] = v
						} else {
							s.a[r-8] = v
						}
					}
				}
			} else {
				t.Fatalf("sim unsupported MOVEM op=$%04X at PC=$%06X", op, opPC)
			}
		case (op & 0xFF00) == 0x4200: // CLR
			sz := 1 << ((op >> 6) & 3)
			mode, reg := (op>>3)&7, op&7
			if mode == 0 {
				s.cycles += 4
				s.writeD(reg, 0, sz)
			} else {
				s.cycles += 8 + m68kEACycles(mode, reg, sz)
				addr := s.resolveAddr(t, mode, reg, sz)
				s.writeSized(t, addr, 0, sz)
			}
			s.setNZ(0, sz)
		case (op & 0xFF00) == 0x4400: // NEG
			s.cycles += 4
			sz := 1 << ((op >> 6) & 3)
			mode, reg := (op>>3)&7, op&7
			if mode != 0 {
				t.Fatalf("sim unsupported NEG ea at PC=$%06X", opPC)
			}
			res := s.setSubFlags(0, s.d[reg], sz)
			s.writeD(reg, res, sz)
		case (op & 0xFF00) == 0x4A00: // TST
			sz := 1 << ((op >> 6) & 3)
			mode, reg := (op>>3)&7, op&7
			s.cycles += 4 + m68kEACycles(mode, reg, sz)
			v, _, _ := s.readEA(t, mode, reg, sz)
			s.setNZ(v, sz)
		case top == 0xD || top == 0x9: // ADD / ADDA / SUB / SUBA
			isSub := top == 0x9
			reg := (op >> 9) & 7
			opmode := (op >> 6) & 7
			srcMode, srcReg := (op>>3)&7, op&7
			if opmode == 3 || opmode == 7 { // ADDA / SUBA
				sz := 2
				if opmode == 7 {
					sz = 4
				}
				s.cycles += 8 + m68kEACycles(srcMode, srcReg, sz)
				v, _, _ := s.readEA(t, srcMode, srcReg, sz)
				if sz == 2 {
					v = uint32(int32(int16(v)))
				}
				if isSub {
					s.a[reg] -= v
				} else {
					s.a[reg] += v
				}
			} else {
				sz := 1 << (opmode & 3)
				s.cycles += 4 + m68kEACycles(srcMode, srcReg, sz)
				if sz == 4 && srcMode <= 1 {
					s.cycles += 4
				}
				if (opmode & 4) == 0 { // <ea> op Dn -> Dn
					v, _, _ := s.readEA(t, srcMode, srcReg, sz)
					var res uint32
					if isSub {
						res = s.setSubFlags(s.d[reg], v, sz)
					} else {
						res = s.setAddFlags(s.d[reg], v, sz)
					}
					s.writeD(reg, res, sz)
				} else { // Dn op <ea> -> <ea>
					s.cycles += 4
					addr := s.resolveAddr(t, srcMode, srcReg, sz)
					cur := s.readSized(t, addr, sz)
					var res uint32
					if isSub {
						res = s.setSubFlags(cur, s.d[reg], sz)
					} else {
						res = s.setAddFlags(cur, s.d[reg], sz)
					}
					s.writeSized(t, addr, res, sz)
				}
			}
		case top == 0xB && (op&0x0100) == 0: // CMP
			reg := (op >> 9) & 7
			sz := 1 << ((op >> 6) & 3)
			srcMode, srcReg := (op>>3)&7, op&7
			s.cycles += 4 + m68kEACycles(srcMode, srcReg, sz)
			v, _, _ := s.readEA(t, srcMode, srcReg, sz)
			_ = s.setSubFlags(s.d[reg], v, sz)
		case top == 0xC && ((op>>6)&7) == 3: // MULU.W <ea>, Dn
			reg := (op >> 9) & 7
			srcMode, srcReg := (op>>3)&7, op&7
			s.cycles += 54 + m68kEACycles(srcMode, srcReg, 2)
			v, _, _ := s.readEA(t, srcMode, srcReg, 2)
			res := (s.d[reg] & 0xFFFF) * (v & 0xFFFF)
			s.d[reg] = res
			s.setNZ(res, 4)
		case top == 0xE && ((op>>6)&3) != 3: // ASL / ASR / LSL / LSR / ROL / ROR immediate on Dn
			cnt := uint((op >> 9) & 7)
			if cnt == 0 {
				cnt = 8
			}
			s.cycles += 6 + 2*int(cnt)
			isLeft := (op & 0x0100) != 0
			sz := 1 << ((op >> 6) & 3)
			kind := (op >> 3) & 3 // 0=AS, 1=LS, 3=RO
			reg := op & 7
			var res uint32
			switch sz {
			case 1:
				v := uint8(s.d[reg])
				if kind == 3 {
					if isLeft {
						res = uint32((v << (cnt & 7)) | (v >> ((8 - cnt) & 7)))
					} else {
						res = uint32((v >> (cnt & 7)) | (v << ((8 - cnt) & 7)))
					}
				} else if isLeft {
					res = uint32(v << cnt)
				} else if kind == 0 {
					res = uint32(uint8(int8(v) >> cnt))
				} else {
					res = uint32(v >> cnt)
				}
			case 2:
				v := uint16(s.d[reg])
				if kind == 3 {
					if isLeft {
						res = uint32((v << (cnt & 15)) | (v >> ((16 - cnt) & 15)))
					} else {
						res = uint32((v >> (cnt & 15)) | (v << ((16 - cnt) & 15)))
					}
				} else if isLeft {
					res = uint32(v << cnt)
				} else if kind == 0 {
					res = uint32(uint16(int16(v) >> cnt))
				} else {
					res = uint32(v >> cnt)
				}
			case 4:
				v := s.d[reg]
				if kind == 3 {
					if isLeft {
						res = (v << (cnt & 31)) | (v >> ((32 - cnt) & 31))
					} else {
						res = (v >> (cnt & 31)) | (v << ((32 - cnt) & 31))
					}
				} else if isLeft {
					res = v << cnt
				} else if kind == 0 {
					res = uint32(int32(v) >> cnt)
				} else {
					res = v >> cnt
				}
			default:
				t.Fatalf("sim unsupported shift size %d op=$%04X at PC=$%06X", sz, op, opPC)
			}
			s.writeD(reg, res, sz)
			s.setNZ(res, sz)
		default:
			t.Fatalf("sim unimplemented opcode $%04X at PC=$%06X", op, opPC)
		}
	}
	return s.cycles - startCyc
}

func m68kEACycles(mode, reg uint16, sz int) int {
	longAdd := 0
	if sz == 4 {
		longAdd = 4
	}
	switch mode {
	case 0, 1:
		return 0
	case 2, 3:
		return 4 + longAdd
	case 4:
		return 6 + longAdd
	case 5:
		return 8 + longAdd
	case 6:
		return 10 + longAdd
	case 7:
		switch reg {
		case 1:
			return 12 + longAdd
		case 4:
			return 4 + longAdd
		}
	}
	return 4
}

func TestSubBIOSIntro1MSimulation(t *testing.T) {
	b := newSubBIOSBuilder()
	b.emitBootAndUILoop()
	b.emitISRsAndCDHelpers()
	b.emitSystemCalls()
	b.emitCDBIOS()
	b.emitBURAM()
	b.emitIntro1MHelpers()
	subImg, err := b.assemble()
	if err != nil {
		t.Fatalf("assemble Sub BIOS: %v", err)
	}
	startOff, err := b.e.LabelOffset(b.lblIntro1MStart)
	if err != nil {
		t.Fatalf("lblIntro1MStart: %v", err)
	}
	stepOff, err := b.e.LabelOffset(b.lblIntro1MStep)
	if err != nil {
		t.Fatalf("lblIntro1MStep: %v", err)
	}
	startAddr := MDBootPC + uint32(startOff)
	stepAddr := MDBootPC + uint32(stepOff)

	sim := &subIntroM68kSim{}
	copy(sim.prgRAM[:], subImg)
	sim.a[7] = scdBIOSSubInitialSSP

	const (
		strideW   = 198
		visOffW   = 16
		activeW   = 155
		backdropW = uint16(0x0200)
	)

	// 1. $B8 Phase 0: switch to 1M/1M mode (MODE=1, PM=00, RET=0).
	sim.comcmd[1] = 0
	sim.callSub(t, startAddr, 50000)
	if sim.memMode != 0x04 {
		t.Fatalf("after $B8 phase 0: memMode = 0x%02X, want 0x04 (MODE=1, RET=0)", sim.memMode)
	}

	// 2. Populate Main-owned Bank 0 with a realistic 64x155 tagged master pattern:
	//    aurora pixels (bit 15), emblem pixels (bit 14), and dark ink (untagged).
	//    Emblem pixels sit inside the exact cat (60..99), CHIBITEN (18..141), accent (24..135) logical boxes.
	var dx2lxInit [activeW]int
	{
		di := 0
		for lx := 0; lx < 160; lx++ {
			if (lx & 31) == 25 {
				continue
			}
			dx2lxInit[di] = lx
			di++
		}
	}
	var master [64 * activeW]uint16
	for r := 0; r < 64; r++ {
		y := r * 2
		for dx := 0; dx < activeW; dx++ {
			lx := dx2lxInit[dx]
			rgb := uint16(((r&7)<<9)|(((dx>>2)&7)<<5)|(((r+dx)&7)<<1)) & 0x0EEE
			var tag uint16
			switch {
			case (y >= 10 && y < 54 && lx >= 60 && lx < 100) ||
				(y >= 64 && y < 96 && lx >= 18 && lx < 142) ||
				(y >= 102 && y < 106 && lx >= 24 && lx < 136):
				if (dx & 7) == 0 {
					tag = 0x0000 // non-sweepable dark ink outline/shadow
				} else {
					tag = 0x8000 // bit 15: sweepable emblem
				}
			default:
				tag = 0x4000 // bit 14: shimmerable aurora
			}
			w := rgb | tag
			master[r*activeW+dx] = w
			off := (r*activeW + dx) * 2
			binary.BigEndian.PutUint16(sim.bank0[off:off+2], w)
		}
	}

	// 3. $B8 Phase 1: cache master, build LUTs, fill BOTH 1M banks cleanly.
	sim.comcmd[1] = 1
	sim.comcmd[2] = strideW
	sim.comcmd[3] = visOffW
	sim.comcmd[4] = backdropW
	sim.comcmd[5] = activeW
	initCyc := sim.callSub(t, startAddr, 2000000)
	t.Logf("Sub-68K $B8 phase 1: %d cycles (%.2f ms at 12.5 MHz one-time init)", initCyc, float64(initCyc)/12500.0)
	if sim.memMode != 0x04 {
		t.Fatalf("after $B8 phase 1: memMode = 0x%02X, want 0x04 (Bank 0 -> Main)", sim.memMode)
	}

	// Reference oracle helpers matching exact Sub-68K math.
	boost := func(base uint16, dr, dg, db int) uint16 {
		r := int((base>>1)&7) + dr
		g := int((base>>5)&7) + dg
		bl := int((base>>9)&7) + db
		if r > 7 {
			r = 7
		}
		if g > 7 {
			g = 7
		}
		if bl > 7 {
			bl = 7
		}
		return uint16((bl << 9) | (g << 5) | (r << 1))
	}
	var dx2lx [activeW]int
	{
		di := 0
		for lx := 0; lx < 160; lx++ {
			if (lx & 31) == 25 {
				continue
			}
			dx2lx[di] = lx << 1
			di++
		}
	}
	verifyBank := func(bank []byte, frame int, hasSweep bool) {
		t.Helper()
		waveY := (frame >> 1) & 127
		sweepPos := ((frame & 127) << 2) - 40
		for y := 0; y < 128; y++ {
			rowOff := y * strideW * 2
			for x := 0; x < visOffW; x++ {
				if got := binary.BigEndian.Uint16(bank[rowOff+x*2:]); got != backdropW {
					t.Fatalf("frame %d y=%d lead x=%d: got 0x%04X, want 0x%04X", frame, y, x, got, backdropW)
				}
			}
			for x := visOffW + activeW; x < strideW; x++ {
				if got := binary.BigEndian.Uint16(bank[rowOff+x*2:]); got != backdropW {
					t.Fatalf("frame %d y=%d trail x=%d: got 0x%04X, want 0x%04X", frame, y, x, got, backdropW)
				}
			}
			rel := (y - waveY) & 127
			for dx := 0; dx < activeW; dx++ {
				w := master[(y>>1)*activeW+dx]
				want := w & 0x0EEE
				if (w & 0x4000) != 0 {
					switch {
					case rel < 12:
						want = boost(want, 0, 1, 1)
					case rel < 20:
						want = boost(want, 1, 1, 1)
					case rel < 32:
						want = boost(want, 1, 0, 1)
					}
				} else if hasSweep && (w&0x8000) != 0 {
					diag := dx2lx[dx] + (y &^ 1) - sweepPos
					ad := diag
					if ad < 0 {
						ad = -ad
					}
					if ad < 18 {
						if ad <= 4 {
							want = 0x0EEE
						} else if ad <= 11 {
							if diag < 0 {
								want = boost(want, 1, 7, 7)
							} else {
								want = boost(want, 7, 2, 1)
							}
						} else {
							want = boost(want, 1, 1, 1)
						}
					}
				}
				got := binary.BigEndian.Uint16(bank[rowOff+(visOffW+dx)*2:])
				if got != want {
					t.Fatalf("frame %d y=%d dx=%d: got 0x%04X, want 0x%04X (master=0x%04X waveY=%d sweep=%d)",
						frame, y, dx, got, want, w, waveY, sweepPos)
				}
			}
		}
	}

	// Verify BOTH initial banks immediately after $B8 phase 1 (clean base + waveY=0, no sweep yet).
	verifyBank(sim.bank0[:], 0, false)
	verifyBank(sim.bank1[:], 0, false)

	// 4. Simulate full 130 consecutive 60 FPS frames (including wrap at 128!) of $B9:
	//    flip RET, render nextFrame into Sub bank, verify ALL 128x198 words bit-for-bit!
	maxStepCyc := 0
	peakFrame := 0
	totalStepCyc := 0
	const totalFrames = 130
	for nextFrame := 1; nextFrame <= totalFrames; nextFrame++ {
		sim.memMode ^= 1 // mirrors BCHG #0, $FF8003 in $B9 dispatch
		sim.d[6] = uint32(nextFrame)
		cyc := sim.callSub(t, stepAddr, 200000)
		if cyc > maxStepCyc {
			maxStepCyc = cyc
			peakFrame = nextFrame
		}
		totalStepCyc += cyc
		verifyBank(sim.subBank(), nextFrame, true)
	}
	avgCyc := totalStepCyc / totalFrames
	// 12.5 MHz Sub-68K 60 FPS budget = 208,333 cycles/frame (16.67 ms).
	t.Logf("Sub-68K $B9 %d-frame 1M/1M sim (incl. wrap): avg=%d cyc (%.2f ms), peak=%d cyc (%.2f ms @ frame %d) — 100%% bit-exact across 25,344 words/frame!",
		totalFrames, avgCyc, float64(avgCyc)/12500.0, maxStepCyc, float64(maxStepCyc)/12500.0, peakFrame)
	if maxStepCyc > 130000 {
		t.Fatalf("Sub-68K $B9 peak %d cycles (%.2f ms) exceeds 10.4 ms safety target (60 FPS budget = 16.67 ms)", maxStepCyc, float64(maxStepCyc)/12500.0)
	}
}

func TestCleanRoomMainBIOSInitializesZ80RAMIdleLoop(t *testing.T) {
	// Regression P1-S12: Clean-room Main BIOS must initialize Z80 RAM ($00A00000..$00A00002)
	// with DI; JR -2 (0xF3, 0x18, 0xFE) after bus grant so Z80 never executes garbage if released.
	bios, err := BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOS: %v", err)
	}
	// MOVE.B #$F3,$00A00000; MOVE.B #$18,$00A00001; MOVE.B #$FE,$00A00002
	idleSeq := []byte{
		0x13, 0xFC, 0x00, 0xF3, 0x00, 0xA0, 0x00, 0x00,
		0x13, 0xFC, 0x00, 0x18, 0x00, 0xA0, 0x00, 0x01,
		0x13, 0xFC, 0x00, 0xFE, 0x00, 0xA0, 0x00, 0x02,
	}
	if !bytes.Contains(bios, idleSeq) {
		t.Fatal("Main BIOS missing Z80 RAM DI;JR-2 init sequence at $00A00000..$00A00002")
	}
	// Also verify UI bootHelper includes the same Z80 RAM idle loop init.
	uiUnit := &m68k.CompiledUnit{Code: []byte{0x4E, 0x75}}
	biosUI, err := BuildCleanRoomSegaCDBIOSWithUI(uiUnit)
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOSWithUI: %v", err)
	}
	if !bytes.Contains(biosUI[scdBIOSUIHelperBootOff:scdBIOSUIEntryTrampOff], idleSeq) {
		t.Fatal("UI BIOS bootHelper missing Z80 RAM DI;JR-2 init sequence at $00A00000..$00A00002")
	}
}

func TestCleanRoomSubBIOSStackHeadroom(t *testing.T) {
	// Regression P1-S13: Sub-CPU BIOS stack must have >= 1024 bytes of headroom above
	// BIOS vars / CDC FIFO ($5A00..$5AFF) and stay at or below the $5F00 jump table.
	if scdBIOSSubInitialSSP > scdSubBIOSReset {
		t.Fatalf("scdBIOSSubInitialSSP 0x%08X overlaps $5F00 jump table", scdBIOSSubInitialSSP)
	}
	varsEnd := scdBIOSSubVarsBase + 256
	fifoEnd := scdBIOSSubCDCFIFOBuf + 32
	if fifoEnd > varsEnd {
		t.Fatalf("CDC FIFO end 0x%08X exceeds 256B BIOS vars end 0x%08X", fifoEnd, varsEnd)
	}
	headroom := scdBIOSSubInitialSSP - varsEnd
	if headroom < 1024 {
		t.Fatalf("Sub-CPU BIOS stack headroom = %d bytes, want >= 1024 bytes", headroom)
	}
}

func (s *subIntroM68kSim) getSR() uint16 {
	sr := s.sr & 0xFFE0
	if s.n {
		sr |= 0x0008
	}
	if s.z {
		sr |= 0x0004
	}
	if s.v {
		sr |= 0x0002
	}
	if s.c {
		sr |= 0x0001
	}
	return sr
}

func (s *subIntroM68kSim) setSR(sr uint16) {
	s.sr = sr & 0xFFE0
	s.n = (sr & 0x0008) != 0
	s.z = (sr & 0x0004) != 0
	s.v = (sr & 0x0002) != 0
	s.c = (sr & 0x0001) != 0
}

func newSubBIOSSim(t *testing.T) (sim *subIntroM68kSim, cdBIOSAddr, cddISRAddr uint32) {
	t.Helper()
	bios, err := BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOS: %v", err)
	}
	sub := bios[scdBIOSMainSubImageOff : scdBIOSMainSubImageOff+scdBIOSSubImageSize]
	sim = &subIntroM68kSim{sr: 0x2000}
	copy(sim.prgRAM[:len(sub)], sub)
	sim.a[7] = scdBIOSSubInitialSSP
	// Mirror boot init of fader shadow/target = $0400.
	sim.write16(t, scdBIOSSubFaderVol, 0x0400)
	sim.write16(t, scdBIOSSubFaderTarg, 0x0400)
	sim.faderReg = 0x4000

	cdBIOSAddr = binary.BigEndian.Uint32(sub[scdSubCDBIOS+2 : scdSubCDBIOS+6])
	cddISRAddr = binary.BigEndian.Uint32(sub[28*4 : 28*4+4])
	return sim, cdBIOSAddr, cddISRAddr
}

func TestSubBIOSFDRSetAndSteppedFDRChg(t *testing.T) {
	sim, cdBIOSAddr, cddISRAddr := newSubBIOSSim(t)

	callCDBIOS := func(fn uint16, d1 uint32) {
		t.Helper()
		sim.d[0] = uint32(fn)
		sim.d[1] = d1
		sim.callSub(t, cdBIOSAddr, 10000)
		if sim.c {
			t.Fatalf("_CDBIOS(0x%04X) returned Carry=1", fn)
		}
	}
	tickCDD := func() {
		t.Helper()
		sim.cddStat = [10]byte{0x04, 0x00}
		sim.callIRQ(t, cddISRAddr, 10000)
	}

	// 1. FDRSET ($0085) snaps volume immediately and cancels any ramp.
	sim.faderWrites = nil
	callCDBIOS(scdBIOSFDRSet, 0x0400)
	if got := sim.read16(t, scdBIOSSubFaderVol); got != 0x0400 {
		t.Fatalf("after FDRSET($0400): FaderVol = 0x%04X, want 0x0400", got)
	}
	if sim.faderReg != 0x4000 || len(sim.faderWrites) != 1 {
		t.Fatalf("after FDRSET($0400): faderReg=0x%04X writes=%d, want (0x4000, 1)", sim.faderReg, len(sim.faderWrites))
	}

	// 2. FDRCHG ($0086) fade DOWN from $0400 -> $0000 at step $0100/tick must NOT snap immediately.
	sim.faderWrites = nil
	callCDBIOS(scdBIOSFDRChg, (0x0000<<16)|0x0100)
	if len(sim.faderWrites) != 0 || sim.read16(t, scdBIOSSubFaderVol) != 0x0400 {
		t.Fatalf("FDRCHG snapped immediately: writes=%d FaderVol=0x%04X", len(sim.faderWrites), sim.read16(t, scdBIOSSubFaderVol))
	}
	wantDown := []uint16{0x0300, 0x0200, 0x0100, 0x0000}
	for i, wantVol := range wantDown {
		tickCDD()
		gotVol := sim.read16(t, scdBIOSSubFaderVol)
		if gotVol != wantVol {
			t.Fatalf("fade-down tick %d: FaderVol = 0x%04X, want 0x%04X", i+1, gotVol, wantVol)
		}
		if sim.faderReg != wantVol<<4 {
			t.Fatalf("fade-down tick %d: $FF8034 = 0x%04X, want 0x%04X", i+1, sim.faderReg, wantVol<<4)
		}
	}
	if step := sim.read16(t, scdBIOSSubFaderStep); step != 0 {
		t.Fatalf("after fade-down completion: FaderStep = 0x%04X, want 0", step)
	}
	// Extra tick must not write to $FF8034 again.
	writesBefore := len(sim.faderWrites)
	tickCDD()
	if len(sim.faderWrites) != writesBefore {
		t.Fatalf("idle tick wrote $FF8034 unexpectedly (%d -> %d)", writesBefore, len(sim.faderWrites))
	}

	// 3. FDRCHG fade UP with non-divisible step ($0000 -> $0300 at $0150/tick) clamps cleanly at target.
	callCDBIOS(scdBIOSFDRChg, (0x0300<<16)|0x0150)
	wantUp := []uint16{0x0150, 0x02A0, 0x0300}
	for i, wantVol := range wantUp {
		tickCDD()
		if got := sim.read16(t, scdBIOSSubFaderVol); got != wantVol {
			t.Fatalf("fade-up tick %d: FaderVol = 0x%04X, want 0x%04X", i+1, got, wantVol)
		}
	}
	if step := sim.read16(t, scdBIOSSubFaderStep); step != 0 {
		t.Fatalf("after fade-up completion: FaderStep = 0x%04X, want 0", step)
	}

	// 4. Fade DOWN underflow guard ($0010 -> $0000 at step $0030) must clamp to $0000, never wrap.
	callCDBIOS(scdBIOSFDRSet, 0x0010)
	callCDBIOS(scdBIOSFDRChg, (0x0000<<16)|0x0030)
	tickCDD()
	if got := sim.read16(t, scdBIOSSubFaderVol); got != 0x0000 {
		t.Fatalf("fade-down underflow check: FaderVol = 0x%04X, want 0x0000", got)
	}

	// 5. FDRSET mid-fade cancels active FDRCHG immediately.
	callCDBIOS(scdBIOSFDRChg, (0x0400<<16)|0x0020)
	tickCDD() // -> 0x0020
	callCDBIOS(scdBIOSFDRSet, 0x0200)
	if step := sim.read16(t, scdBIOSSubFaderStep); step != 0 {
		t.Fatalf("FDRSET did not clear FaderStep: got 0x%04X", step)
	}
	tickCDD()
	if got := sim.read16(t, scdBIOSSubFaderVol); got != 0x0200 {
		t.Fatalf("after FDRSET mid-fade + tick: FaderVol = 0x%04X, want 0x0200", got)
	}

	// 6. FDRCHG with stepRate == 0 or >= $0400 snaps immediately.
	callCDBIOS(scdBIOSFDRChg, 0x0380<<16)
	if got := sim.read16(t, scdBIOSSubFaderVol); got != 0x0380 {
		t.Fatalf("FDRCHG(rate=0) FaderVol = 0x%04X, want 0x0380", got)
	}
	callCDBIOS(scdBIOSFDRChg, (0x0100<<16)|0x0400)
	if got := sim.read16(t, scdBIOSSubFaderVol); got != 0x0100 {
		t.Fatalf("FDRCHG(rate=$0400) FaderVol = 0x%04X, want 0x0100", got)
	}
}

func TestSubBIOSCDDALoopAndStop(t *testing.T) {
	sim, cdBIOSAddr, cddISRAddr := newSubBIOSSim(t)

	const paramAddr = uint32(0x00005800)
	callTrackCmd := func(fn, track uint16) {
		t.Helper()
		sim.write16(t, paramAddr, track)
		sim.d[0] = uint32(fn)
		sim.a[0] = paramAddr
		sim.callSub(t, cdBIOSAddr, 10000)
		if sim.c {
			t.Fatalf("_CDBIOS(0x%04X, track=%d) returned Carry=1", fn, track)
		}
	}
	tickCDD := func(rs [10]byte) [10]byte {
		t.Helper()
		sim.cddStat = rs
		before := len(sim.cddCmdLog)
		sim.callIRQ(t, cddISRAddr, 10000)
		if len(sim.cddCmdLog) != before+1 {
			t.Fatalf("CDD ISR committed %d commands, want 1", len(sim.cddCmdLog)-before)
		}
		return sim.cddCmdLog[len(sim.cddCmdLog)-1]
	}

	// --- Case A: Last-track disc (Track 1 data, Track 2 audio @ 00:04:00) ---
	sim.write8(t, scdBIOSSubTOCFirst, 1)
	sim.write8(t, scdBIOSSubTOCLast, 2)
	sim.write8(t, scdBIOSSubTOCValid, 1)

	// MSCPLAYR on Track 2: queues REQUEST(5, 02).
	callTrackCmd(cdBIOSMSCPlayR, 2)
	cmd := tickCDD([10]byte{0x04, 0x00})
	if cmd[0] != 0x02 || cmd[3] != 0x05 || cmd[4] != 0x00 || cmd[5] != 0x02 {
		t.Fatalf("MSCPLAYR(2) tick 1 cmd = %X, want REQUEST(5, 02)", cmd)
	}
	// Feed RS1=5 (Track 2 start 00:04:00 audio): BIOS queues PLAY(00:04:00).
	cmd = tickCDD([10]byte{0x04, 0x05, 0, 0, 0, 4, 0, 0, 0, 0})
	if cmd[0] != 0x03 || cmd[2] != 0 || cmd[3] != 0 || cmd[4] != 0 || cmd[5] != 4 || cmd[6] != 0 || cmd[7] != 0 {
		t.Fatalf("MSCPLAYR(2) tick 2 cmd = %X, want PLAY(00:04:00)", cmd)
	}
	// Before RS0==1 (Playing) is observed, RS0=4 (Paused) must NOT trigger premature restart.
	cmd = tickCDD([10]byte{0x04, 0x00})
	if cmd[0] != 0x00 {
		t.Fatalf("before Playing observed, expected NOP, got cmd=%X", cmd)
	}
	// Playing (RS0=1, RS1=0, 00:04:15).
	cmd = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 4, 1, 5, 0, 0})
	if cmd[0] != 0x00 {
		t.Fatalf("during Playing, expected NOP, got cmd=%X", cmd)
	}
	// Track hits Lead-Out (RS0=0 Stopped/End): MSCPLAYR must automatically restart PLAY(00:04:00)!
	cmd = tickCDD([10]byte{0x00, 0x00})
	if cmd[0] != 0x03 || cmd[5] != 4 {
		t.Fatalf("MSCPLAYR(2) at RS0=0 lead-out: got cmd=%X, want PLAY(00:04:00)", cmd)
	}
	if st := sim.read8(t, scdBIOSSubCDDState); st != 3 {
		t.Fatalf("MSCPLAYR(2) after loop restart: CDDState=%d, want 3", st)
	}
	// Play again and test RS0=0x0C (CD_END Lead-Out, real Sega CD / Genesis Plus GX) and RS0=4 restart too.
	_ = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 4, 2, 0, 0, 0})
	cmd = tickCDD([10]byte{0x0C, 0x00})
	if cmd[0] != 0x03 || cmd[5] != 4 {
		t.Fatalf("MSCPLAYR(2) at RS0=0x0C lead-out: got cmd=%X, want PLAY(00:04:00)", cmd)
	}
	_ = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 4, 2, 0, 0, 0})
	cmd = tickCDD([10]byte{0x04, 0x00})
	if cmd[0] != 0x03 || cmd[5] != 4 {
		t.Fatalf("MSCPLAYR(2) at RS0=4 lead-out: got cmd=%X, want PLAY(00:04:00)", cmd)
	}

	// MSCPLAY1 on Track 2 (non-looping): stops cleanly at Lead-Out.
	callTrackCmd(cdBIOSMSCPlay1, 2)
	_ = tickCDD([10]byte{0x04, 0x00})                                // sends REQUEST(5, 02)
	cmd = tickCDD([10]byte{0x04, 0x05, 0, 0, 0, 4, 0, 0, 0, 0})      // sends PLAY(00:04:00)
	if cmd[0] != 0x03 {
		t.Fatalf("MSCPLAY1(2) expected PLAY, got %X", cmd)
	}
	_ = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 4, 1, 0, 0, 0})        // Playing
	cmd = tickCDD([10]byte{0x00, 0x00})                               // Lead-Out
	if cmd[0] != 0x01 {
		t.Fatalf("MSCPLAY1(2) at track end: got cmd=%X, want STOP (0x01)", cmd)
	}
	if st := sim.read8(t, scdBIOSSubCDDState); st != 0 {
		t.Fatalf("MSCPLAY1(2) after stop: CDDState=%d, want 0", st)
	}

	// --- Case B: Mid-disc Track 2 followed by Track 3 @ 00:06:00 (not yet cached in TOC) ---
	sim.write8(t, scdBIOSSubTOCLast, 3)
	sim.write32(t, scdBIOSSubTOCTable+3*4, 0) // Track 3 uncached

	callTrackCmd(cdBIOSMSCPlayR, 2)
	_ = tickCDD([10]byte{0x04, 0x00}) // sends REQUEST(5, 02)
	// RS1=5 for Track 2: BIOS sees Track 3 uncached -> enters State 6 and queries REQUEST(5, 03).
	cmd = tickCDD([10]byte{0x04, 0x05, 0, 0, 0, 4, 0, 0, 0, 0})
	if cmd[0] != 0x02 || cmd[3] != 0x05 || cmd[4] != 0 || cmd[5] != 3 {
		t.Fatalf("MSCPLAYR(2) mid-disc uncached Track 3: got cmd=%X, want REQUEST(5, 03)", cmd)
	}
	// RS1=5 for Track 3 (00:06:00): BIOS records AudioEnd=00:06:00, restores ReqTrack=2, sends PLAY(00:04:00).
	cmd = tickCDD([10]byte{0x04, 0x05, 0, 0, 0, 6, 0, 0, 0, 0})
	if cmd[0] != 0x03 || cmd[5] != 4 {
		t.Fatalf("MSCPLAYR(2) State 6 finish: got cmd=%X, want PLAY(00:04:00)", cmd)
	}
	if req := sim.read8(t, scdBIOSSubCDDReqTrack); req != 2 {
		t.Fatalf("ReqTrack after State 6 = %d, want 2", req)
	}
	// Still inside Track 2 (00:05:74) -> NOP.
	cmd = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 5, 7, 4, 0, 0})
	if cmd[0] != 0x00 {
		t.Fatalf("inside Track 2 (00:05:74): got cmd=%X, want NOP", cmd)
	}
	// Reaches Track 3 boundary (00:06:00) -> MSCPLAYR loops back to PLAY(00:04:00)!
	cmd = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 6, 0, 0, 0, 0})
	if cmd[0] != 0x03 || cmd[5] != 4 {
		t.Fatalf("MSCPLAYR(2) at Track 3 boundary 00:06:00: got cmd=%X, want PLAY(00:04:00)", cmd)
	}

	// MSCPLAY1 on mid-disc Track 2 (Track 3 now cached -> 0 extra ticks) stops at 00:06:00 instead of rolling into Track 3.
	callTrackCmd(cdBIOSMSCPlay1, 2)
	_ = tickCDD([10]byte{0x04, 0x00})                           // REQUEST(5, 02)
	cmd = tickCDD([10]byte{0x04, 0x05, 0, 0, 0, 4, 0, 0, 0, 0}) // immediately PLAY(00:04:00)
	if cmd[0] != 0x03 || cmd[5] != 4 {
		t.Fatalf("MSCPLAY1(2) with cached Track 3: got cmd=%X, want immediate PLAY(00:04:00)", cmd)
	}
	_ = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 5, 7, 4, 0, 0}) // Playing
	cmd = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 6, 0, 0, 0, 0})
	if cmd[0] != 0x01 {
		t.Fatalf("MSCPLAY1(2) at Track 3 boundary 00:06:00: got cmd=%X, want STOP (0x01)", cmd)
	}
	if st := sim.read8(t, scdBIOSSubCDDState); st != 0 {
		t.Fatalf("MSCPLAY1(2) after Track 3 stop: CDDState=%d, want 0", st)
	}

	// --- Case C: MSCPLAY ($0011) continuous playback crosses Track 2 -> Track 3 without stopping ---
	callTrackCmd(cdBIOSMSCPlay, 2)
	_ = tickCDD([10]byte{0x04, 0x00})                           // REQUEST(5, 02)
	cmd = tickCDD([10]byte{0x04, 0x05, 0, 0, 0, 4, 0, 0, 0, 0}) // PLAY(00:04:00), AudioEnd=0
	if cmd[0] != 0x03 || cmd[5] != 4 {
		t.Fatalf("MSCPLAY(2) expected PLAY(00:04:00), got %X", cmd)
	}
	if end := sim.read32(t, scdBIOSSubAudioEnd); end != 0 {
		t.Fatalf("MSCPLAY(2) continuous mode AudioEnd = 0x%08X, want 0", end)
	}
	// Crossing Track 3 boundary (00:06:00 and 00:06:30) must keep playing continuously (NOP).
	cmd = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 6, 0, 0, 0, 0})
	if cmd[0] != 0x00 || sim.read8(t, scdBIOSSubCDDState) != 3 {
		t.Fatalf("MSCPLAY(2) stopped at Track 3 boundary: cmd=%X state=%d", cmd, sim.read8(t, scdBIOSSubCDDState))
	}
	cmd = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 6, 3, 0, 0, 0})
	if cmd[0] != 0x00 || sim.read8(t, scdBIOSSubCDDState) != 3 {
		t.Fatalf("MSCPLAY(2) did not continue into Track 3: cmd=%X state=%d", cmd, sim.read8(t, scdBIOSSubCDDState))
	}
	// Only stops at disc Lead-Out (RS0=0x0C).
	cmd = tickCDD([10]byte{0x0C, 0x00})
	if cmd[0] != 0x01 || sim.read8(t, scdBIOSSubCDDState) != 0 {
		t.Fatalf("MSCPLAY(2) at lead-out: got cmd=%X state=%d, want STOP / 0", cmd, sim.read8(t, scdBIOSSubCDDState))
	}

	// --- Case D: Stale RS1==5 arriving while CDDPending==1 must NOT corrupt TOCTable[newTrack] or clobber REQUEST ---
	sim.write32(t, scdBIOSSubTOCTable+3*4, 0x00060000) // known Track 3 = 00:06:00
	callTrackCmd(cdBIOSMSCPlay1, 3)                    // sets CDDReqTrack=3, CDDState=2, CDDPending=1
	// Stale in-flight RS1==5 response from an earlier Track 1 query (00:02:00 data) arrives on the tick REQUEST(5,03) is sent!
	cmd = tickCDD([10]byte{0x04, 0x05, 0, 0, 0, 2, 0, 0, 0x04, 0})
	if cmd[0] != 0x02 || cmd[3] != 0x05 || cmd[4] != 0 || cmd[5] != 3 {
		t.Fatalf("stale RS1==5 while CDDPending==1 clobbered queued REQUEST(5,03): got cmd=%X", cmd)
	}
	if got := sim.read32(t, scdBIOSSubTOCTable+3*4); got != 0x00060000 {
		t.Fatalf("stale RS1==5 corrupted TOCTable[3]: got 0x%08X, want 0x00060000", got)
	}
	if st := sim.read8(t, scdBIOSSubCDDState); st != 2 {
		t.Fatalf("stale RS1==5 prematurely advanced CDDState to %d, want 2", st)
	}
	// Now the real RS1==5 for Track 3 (00:06:00 audio) arrives cleanly.
	cmd = tickCDD([10]byte{0x04, 0x05, 0, 0, 0, 6, 0, 0, 0, 0})
	if cmd[0] != 0x03 || cmd[5] != 6 {
		t.Fatalf("real RS1==5 for Track 3: got cmd=%X, want PLAY(00:06:00)", cmd)
	}

	// --- Case E: Track switch from higher MSF (00:08:01) to MSCPLAY1(2) (00:04:00..00:06:00) ---
	// A stale pipelined RS0=1, RS1=0 packet from 00:08:01 arriving before seek lands must NOT stop Track 2!
	callTrackCmd(cdBIOSMSCPlay1, 2)
	_ = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 8, 0, 0, 0, 0})   // sends REQUEST(5, 02)
	cmd = tickCDD([10]byte{0x01, 0x05, 0, 0, 0, 4, 0, 0, 0, 0}) // sends PLAY(00:04:00), AudioEnd=00:06:00, AudioActive=0
	if cmd[0] != 0x03 || cmd[5] != 4 {
		t.Fatalf("MSCPLAY1(2) switch expected PLAY(00:04:00), got %X", cmd)
	}
	// Stale pipelined AbsTime=00:08:01 (>= 00:06:00) before seek lands -> must be ignored (NOP, stay State 3)!
	cmd = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 8, 0, 1, 0, 0})
	if cmd[0] != 0x00 || sim.read8(t, scdBIOSSubCDDState) != 3 {
		t.Fatalf("stale pipelined AbsTime=00:08:01 prematurely stopped Track 2: cmd=%X state=%d", cmd, sim.read8(t, scdBIOSSubCDDState))
	}
	// Seek lands at 00:04:00 (< 00:06:00) -> latches AudioActive=1!
	cmd = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 4, 0, 0, 0, 0})
	if cmd[0] != 0x00 || sim.read8(t, scdBIOSSubAudioActive) != 1 {
		t.Fatalf("after seek landed at 00:04:00: cmd=%X AudioActive=%d, want NOP / 1", cmd, sim.read8(t, scdBIOSSubAudioActive))
	}
	// Track 2 reaches 00:06:00 -> now stops cleanly!
	cmd = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 6, 0, 0, 0, 0})
	if cmd[0] != 0x01 || sim.read8(t, scdBIOSSubCDDState) != 0 {
		t.Fatalf("MSCPLAY1(2) after reaching 00:06:00: cmd=%X state=%d, want STOP / 0", cmd, sim.read8(t, scdBIOSSubCDDState))
	}

	// --- Case F: MSCPAUSEON / MSCPAUSEOFF preserves MSCPLAYR loop mode ---
	callSimpleCmd := func(fn uint16) {
		t.Helper()
		sim.d[0] = uint32(fn)
		sim.callSub(t, cdBIOSAddr, 10000)
		if sim.c {
			t.Fatalf("_CDBIOS(0x%04X) returned Carry=1", fn)
		}
	}
	callTrackCmd(cdBIOSMSCPlayR, 3)
	_ = tickCDD([10]byte{0x04, 0x00})                           // REQUEST(5, 03)
	_ = tickCDD([10]byte{0x04, 0x05, 0, 0, 0, 6, 0, 0, 0, 0})   // PLAY(00:06:00)
	_ = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 6, 1, 0, 0, 0})   // Playing (AudioActive=1)
	callSimpleCmd(cdBIOSMSCPauseOn)
	cmd = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 6, 1, 1, 0, 0}) // sends PAUSE (0x06)
	if cmd[0] != 0x06 || sim.read8(t, scdBIOSSubCDDState) != 5 {
		t.Fatalf("MSCPAUSEON: got cmd=%X state=%d, want PAUSE / 5", cmd, sim.read8(t, scdBIOSSubCDDState))
	}
	// While paused, RS0=4 must NOT trigger track-end or clear loop mode.
	cmd = tickCDD([10]byte{0x04, 0x00})
	if cmd[0] != 0x00 || sim.read8(t, scdBIOSSubCDDAudioLp) != scdAudioModeSingleLoop {
		t.Fatalf("while paused: cmd=%X AudioLp=%d", cmd, sim.read8(t, scdBIOSSubCDDAudioLp))
	}
	// Resume via MSCPAUSEOFF: atomic state restore + RESUME (0x07), ignores initial RS0=4 before RS0=1 returns.
	callSimpleCmd(cdBIOSMSCPauseOff)
	cmd = tickCDD([10]byte{0x04, 0x00}) // sends RESUME (0x07)
	if cmd[0] != 0x07 || sim.read8(t, scdBIOSSubCDDState) != 3 {
		t.Fatalf("MSCPAUSEOFF: got cmd=%X state=%d, want RESUME / 3", cmd, sim.read8(t, scdBIOSSubCDDState))
	}
	cmd = tickCDD([10]byte{0x04, 0x00}) // still paused 1 tick before drive resumes -> must NOT fire track-end
	if cmd[0] != 0x00 {
		t.Fatalf("RS0=4 right after MSCPAUSEOFF triggered premature cmd=%X, want NOP", cmd)
	}
	_ = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 6, 2, 0, 0, 0}) // Resumed playing
	cmd = tickCDD([10]byte{0x0C, 0x00})                       // Lead-Out -> still loops back to PLAY(00:06:00)!
	if cmd[0] != 0x03 || cmd[5] != 6 {
		t.Fatalf("MSCPLAYR(3) after pause/resume + lead-out: got cmd=%X, want PLAY(00:06:00)", cmd)
	}

	// --- Case G: Out-of-range track numbers return Carry=1 without corrupting CDDState, and valid track clears ScanMode ---
	sim.write8(t, scdBIOSSubScanMode, 1)
	sim.write8(t, scdBIOSSubTOCValid, 1)
	sim.write8(t, scdBIOSSubTOCLast, 3)
	prevState := sim.read8(t, scdBIOSSubCDDState)
	for _, badTrack := range []uint16{0, 4, 100} {
		sim.write16(t, paramAddr, badTrack)
		sim.a[0] = paramAddr
		sim.d[0] = cdBIOSMSCPlay1
		sim.callSub(t, cdBIOSAddr, 10000)
		if !sim.c {
			t.Fatalf("MSCPLAY1(%d) expected Carry=1 error, got Carry=0", badTrack)
		}
		if got := sim.read8(t, scdBIOSSubCDDState); got != prevState {
			t.Fatalf("MSCPLAY1(%d) mutated CDDState from %d to %d on invalid track", badTrack, prevState, got)
		}
	}

	// --- Case H: MSCSEEK1 resolves AudioEnd and stops at single-track boundary after MSCPAUSEOFF ---
	callTrackCmd(cdBIOSMSCSeek1, 2)
	if sm := sim.read8(t, scdBIOSSubScanMode); sm != 0 {
		t.Fatalf("MSCSEEK1(2) did not clear ScanMode: got %d", sm)
	}
	_ = tickCDD([10]byte{0x04, 0x00})                           // REQUEST(5, 02)
	cmd = tickCDD([10]byte{0x04, 0x05, 0, 0, 0, 4, 0, 0, 0, 0}) // SEEK(00:04:00), AudioEnd=00:06:00, CDDState=5
	if cmd[0] != 0x04 || cmd[5] != 4 {
		t.Fatalf("MSCSEEK1(2) expected SEEK(00:04:00), got %X", cmd)
	}
	if end := sim.read32(t, scdBIOSSubAudioEnd); end != 0x00060000 {
		t.Fatalf("MSCSEEK1(2) AudioEnd = 0x%08X, want 0x00060000", end)
	}
	callSimpleCmd(cdBIOSMSCPauseOff)
	_ = tickCDD([10]byte{0x04, 0x00})                           // RESUME (0x07)
	_ = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 5, 7, 4, 0, 0})   // Playing inside Track 2
	cmd = tickCDD([10]byte{0x01, 0x00, 0, 0, 0, 6, 0, 0, 0, 0}) // Reaches Track 3 boundary -> must STOP!
	if cmd[0] != 0x01 || sim.read8(t, scdBIOSSubCDDState) != 0 {
		t.Fatalf("MSCSEEK1(2) + MSCPAUSEOFF at Track 3 boundary: got cmd=%X state=%d, want STOP / 0",
			cmd, sim.read8(t, scdBIOSSubCDDState))
	}

	// --- Case I: DRVINIT clears stale CDDState and TOCValid so background TOC scan can run ---
	sim.write8(t, scdBIOSSubCDDState, 5)
	sim.write8(t, scdBIOSSubTOCValid, 1)
	callSimpleCmd(cdBIOSDRVInit)
	if st := sim.read8(t, scdBIOSSubCDDState); st != 0 {
		t.Fatalf("DRVINIT left stale CDDState=%d, want 0", st)
	}
	if tv := sim.read8(t, scdBIOSSubTOCValid); tv != 0 {
		t.Fatalf("DRVINIT left stale TOCValid=%d, want 0", tv)
	}

	// --- Case J: MSCSEEKT, ROMSEEK, and ROMREAD clear sticky ScanMode after MSCSCANFF/MSCSCANFR ---
	callSimpleCmd(cdBIOSMSCScanFF)
	if sm := sim.read8(t, scdBIOSSubScanMode); sm != 1 {
		t.Fatalf("MSCSCANFF did not set ScanMode=1: got %d", sm)
	}
	sim.write32(t, paramAddr, 0x00040000) // BCD 00:04:00
	sim.a[0] = paramAddr
	sim.d[0] = cdBIOSMSCSeekT
	sim.callSub(t, cdBIOSAddr, 10000)
	if sim.c {
		t.Fatal("MSCSEEKT returned Carry=1")
	}
	if sm := sim.read8(t, scdBIOSSubScanMode); sm != 0 {
		t.Fatalf("MSCSEEKT left sticky ScanMode=%d, want 0", sm)
	}
	callSimpleCmd(cdBIOSMSCPauseOff)
	callSimpleCmd(cdBIOSCDBStat)
	if status := sim.read16(t, sim.a[0]); status != 0x0100 {
		t.Fatalf("CDBSTAT after MSCSCANFF -> MSCSEEKT -> MSCPAUSEOFF = 0x%04X, want 0x0100 (playing music)", status)
	}

	callSimpleCmd(cdBIOSMSCScanFR)
	if sm := sim.read8(t, scdBIOSSubScanMode); sm != 2 {
		t.Fatalf("MSCSCANFR did not set ScanMode=2: got %d", sm)
	}
	sim.write32(t, paramAddr, 16) // LBA 16
	sim.a[0] = paramAddr
	sim.d[0] = cdBIOSROMSeek
	sim.callSub(t, cdBIOSAddr, 10000)
	if sim.c {
		t.Fatal("ROMSEEK returned Carry=1")
	}
	if sm := sim.read8(t, scdBIOSSubScanMode); sm != 0 {
		t.Fatalf("ROMSEEK left sticky ScanMode=%d, want 0", sm)
	}

	callSimpleCmd(cdBIOSMSCScanFF)
	sim.write32(t, paramAddr, 16) // LBA 16
	sim.a[0] = paramAddr
	sim.d[0] = cdBIOSROMRead
	sim.callSub(t, cdBIOSAddr, 10000)
	if sim.c {
		t.Fatal("ROMREAD returned Carry=1")
	}
	if sm := sim.read8(t, scdBIOSSubScanMode); sm != 0 {
		t.Fatalf("ROMREAD left sticky ScanMode=%d, want 0", sm)
	}
}
