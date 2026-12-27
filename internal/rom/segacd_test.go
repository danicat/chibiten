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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/arch/m68k"
)

func TestBuildSegaCDMainBinary(t *testing.T) {
	em := m68k.NewEmitter()
	_ = em.Rts()
	code, err := em.Bytes()
	if err != nil {
		t.Fatalf("emit code: %v", err)
	}

	cu := &m68k.CompiledUnit{
		Code:         code,
		Rodata:       []byte{0x11, 0x22, 0x33, 0x44},
		Data:         []byte{0xDE, 0xAD, 0xBE, 0xEF},
		BSSSize:      32,
		EntrySymbol:  "main",
		HBlankSymbol: "hblank",
		Symbols: map[string]m68k.SymbolDef{
			"main":   {Name: "main", Section: m68k.SecCode, Offset: 0},
			"hblank": {Name: "hblank", Section: m68k.SecCode, Offset: 0},
		},
	}

	bin, err := BuildSegaCDMainBinary(SegaCDMainConfig{Unit: cu, StackBytes: 1024})
	if err != nil {
		t.Fatalf("BuildSegaCDMainBinary failed: %v", err)
	}
	if uint32(len(bin)) > SegaCDWordRAM2MSize {
		t.Fatalf("MAIN.BIN len %d exceeds Word RAM 2M", len(bin))
	}

	// Verify VBlank ISR installs JMP ($4EF9) at $00FFFD06 and H-Int vector writes $FD0C to $00A12006.
	if !bytes.Contains(bin, []byte{0x00, 0xFF, 0xFD, 0x06}) {
		t.Fatalf("boot stub missing BIOS VBlank jump table address $00FFFD06")
	}
	if !bytes.Contains(bin, []byte{0x00, 0xA1, 0x20, 0x06}) {
		t.Fatalf("boot stub missing Gate Array H-Int vector register $00A12006")
	}
	// Verify VBlank ISR body (ADDQ.L #1, $00FF0000; RTE).
	wantVBlank := []byte{0x52, 0xB9, 0x00, 0xFF, 0x00, 0x00, 0x4E, 0x73}
	if !bytes.Contains(bin, wantVBlank) {
		t.Fatalf("boot stub missing VBlank ISR sequence")
	}
	// Verify .rodata and .data payloads embedded in MAIN.BIN.
	if !bytes.Contains(bin, []byte{0x11, 0x22, 0x33, 0x44}) {
		t.Fatalf("MAIN.BIN missing .rodata payload")
	}
	if !bytes.Contains(bin, []byte{0xDE, 0xAD, 0xBE, 0xEF}) {
		t.Fatalf("MAIN.BIN missing .data payload")
	}

	// Verify oversized Word RAM fails fast.
	if _, err := BuildSegaCDMainBinary(SegaCDMainConfig{
		Code:   code,
		Rodata: make([]byte, SegaCDWordRAM2MSize),
	}); err == nil {
		t.Fatalf("expected error when MAIN.BIN exceeds 256 KB Word RAM")
	}

	// Verify oversized WRAM stack fails fast below $FFFC00.
	if _, err := BuildSegaCDMainBinary(SegaCDMainConfig{
		Code:       code,
		BSSSize:    60 * 1024,
		StackBytes: 8 * 1024,
	}); err == nil {
		t.Fatalf("expected error when WRAM static + stack exceeds $FFFC00")
	}
}

func TestBuildSegaCDISOEndToEnd(t *testing.T) {
	em := m68k.NewEmitter()
	_ = em.Rts()
	code, err := em.Bytes()
	if err != nil {
		t.Fatalf("emit code: %v", err)
	}
	mainBin, err := BuildSegaCDMainBinary(SegaCDMainConfig{Code: code})
	if err != nil {
		t.Fatalf("BuildSegaCDMainBinary: %v", err)
	}

	iso, err := BuildSegaCDISO(SegaCDConfig{
		Title:       "CHIBI CD DEMO",
		Serial:      "GM CHIBI002-00",
		Region:      "US",
		MainProgram: mainBin,
		Files: []ISOFile{
			{Name: "STAGE1.DAT", Data: []byte("STAGE1_TILES")},
		},
	})
	if err != nil {
		t.Fatalf("BuildSegaCDISO failed: %v", err)
	}

	// 1. Disc header at LBA 0 $0000-$00FF.
	if got := string(iso[0x00:0x10]); got != SegaCDHeaderMagic {
		t.Fatalf("disc header magic = %q, want %q", got, SegaCDHeaderMagic)
	}
	ipOff := binary.BigEndian.Uint32(iso[0x30:0x34])
	ipSize := binary.BigEndian.Uint32(iso[0x34:0x38])
	spOff := binary.BigEndian.Uint32(iso[0x40:0x44])
	spSize := binary.BigEndian.Uint32(iso[0x44:0x48])
	if ipOff != SegaCDSecurityBlockOffset {
		t.Fatalf("IP offset = 0x%X, want 0x%X", ipOff, SegaCDSecurityBlockOffset)
	}
	if ipSize <= SegaCDSecurityBlockSize {
		t.Fatalf("IP size = 0x%X, expected > 0x%X", ipSize, SegaCDSecurityBlockSize)
	}
	if spOff%ISOSectorSize != 0 || spOff < SegaCDIPDiscOffset+ISOSectorSize {
		t.Fatalf("unexpected SP offset 0x%X", spOff)
	}
	if spSize == 0 || spSize%ISOSectorSize != 0 {
		t.Fatalf("unexpected SP size 0x%X", spSize)
	}

	// 2. Standard Mega Drive header at LBA 0 $0100-$01FF.
	if got := string(iso[0x100:0x110]); got != "SEGA MEGA DRIVE " {
		t.Fatalf("MD header console = %q", got)
	}
	if got := strings.TrimSpace(string(iso[0x120:0x150])); got != "CHIBI CD DEMO" {
		t.Fatalf("MD header title = %q", got)
	}
	if got := strings.TrimSpace(string(iso[0x1F0:0x200])); got != "U" {
		t.Fatalf("MD header region = %q, want U", got)
	}

	// 3. Clean-room security stub at $0200 (BRA.W +0x5FE = 60 00 05 FE).
	wantStub := []byte{0x60, 0x00, 0x05, 0xFE}
	if !bytes.Equal(iso[0x200:0x204], wantStub) {
		t.Fatalf("clean-room security stub = % X, want % X", iso[0x200:0x204], wantStub)
	}

	// 4. Built-in IP at $0800 references MAIN.BIN jump target $00200000 and Gate Array $00A1200E.
	ipSlice := iso[SegaCDIPDiscOffset : SegaCDIPDiscOffset+ISOSectorSize]
	if !bytes.Contains(ipSlice, []byte{0x00, 0x20, 0x00, 0x00}) {
		t.Fatalf("IP missing jump target $00200000")
	}
	if !bytes.Contains(ipSlice, []byte{0x00, 0xA1, 0x20, 0x0E}) {
		t.Fatalf("IP missing MainFlag register $00A1200E")
	}

	// 5. Built-in SP at spOff has standard "MAIN" module header, valid call table, _CDBIOS, _BURAM, PCM, ASIC.
	spSlice := iso[spOff : spOff+spSize]
	if got := string(spSlice[0:12]); got != "MAIN       \x00" {
		t.Fatalf("SP module header = %q", got)
	}
	spInitRel := binary.BigEndian.Uint16(spSlice[0x20:0x22])
	spMainRel := binary.BigEndian.Uint16(spSlice[0x22:0x24])
	spInt2Rel := binary.BigEndian.Uint16(spSlice[0x24:0x26])
	spUserRel := binary.BigEndian.Uint16(spSlice[0x26:0x28])
	if spInitRel == 0 || spMainRel <= spInitRel || spInt2Rel == 0 || spUserRel == 0 {
		t.Fatalf("invalid SP user call table: init=%d main=%d int2=%d user=%d", spInitRel, spMainRel, spInt2Rel, spUserRel)
	}
	for name, sig := range map[string][]byte{
		"_CDBIOS":    {0x00, 0x00, 0x5F, 0x22},
		"_BURAM":     {0x00, 0x00, 0x5F, 0x16},
		"PCM CTRL":   {0x00, 0xFF, 0x00, 0x0F},
		"ASIC BASE":  {0x00, 0xFF, 0x80, 0x58},
		"PING REPLY": {0x43, 0x44},
	} {
		if !bytes.Contains(spSlice, sig) {
			t.Fatalf("SP missing %s signature % X", name, sig)
		}
	}

	// 6. Parse ISO-9660 and verify MAIN.BIN + STAGE1.DAT round-trip.
	parsed, err := ParseISO9660(iso)
	if err != nil {
		t.Fatalf("ParseISO9660 on Sega CD ISO failed: %v", err)
	}
	gotMain, err := parsed.ReadFile("MAIN.BIN")
	if err != nil {
		t.Fatalf("ReadFile(MAIN.BIN): %v", err)
	}
	if !bytes.Equal(gotMain, mainBin) {
		t.Fatalf("MAIN.BIN in ISO does not match BuildSegaCDMainBinary output")
	}
	gotStage, err := parsed.ReadFile("STAGE1.DAT")
	if err != nil {
		t.Fatalf("ReadFile(STAGE1.DAT): %v", err)
	}
	if string(gotStage) != "STAGE1_TILES" {
		t.Fatalf("STAGE1.DAT = %q, want STAGE1_TILES", gotStage)
	}
}

func TestSegaCDSecurityBlockAndBIOSExtraction(t *testing.T) {
	// 1. Caller-supplied SecurityBlock.
	customSec := []byte{0x4E, 0x71, 0x60, 0x00, 0x05, 0xFC}
	iso, err := BuildSegaCDISO(SegaCDConfig{
		Region:        "E",
		SecurityBlock: customSec,
	})
	if err != nil {
		t.Fatalf("BuildSegaCDISO with SecurityBlock failed: %v", err)
	}
	if !bytes.Equal(iso[0x200:0x200+len(customSec)], customSec) {
		t.Fatalf("custom SecurityBlock not placed at $0200")
	}

	// 2. BIOS extraction from a synthetic 128 KB BIOS file (clean-room test fixture).
	tmpDir := t.TempDir()
	biosPath := filepath.Join(tmpDir, "test_bios_us.bin")
	bios := make([]byte, SegaCDBIOSExpectedSize)
	copy(bios[0x0100:], "SEGA MEGA-CD    ")
	copy(bios[0x01F0:], "U               ")
	copy(bios[0x1200:], "CHIBISEC_US_BLOCK")
	if err := os.WriteFile(biosPath, bios, 0o600); err != nil {
		t.Fatalf("write synthetic BIOS: %v", err)
	}

	isoBIOS, err := BuildSegaCDISO(SegaCDConfig{
		Region:   "US",
		BIOSPath: biosPath,
	})
	if err != nil {
		t.Fatalf("BuildSegaCDISO with BIOSPath failed: %v", err)
	}
	if !bytes.HasPrefix(isoBIOS[0x200:], []byte("CHIBISEC_US_BLOCK")) {
		t.Fatalf("extracted BIOS security block not found at $0200")
	}

	// 3. Region mismatch against BIOS must fail fast.
	if _, err := BuildSegaCDISO(SegaCDConfig{
		Region:   "JP",
		BIOSPath: biosPath,
	}); err == nil {
		t.Fatalf("expected region mismatch error for JP on US BIOS")
	}

	// 4. Invalid BIOS size must fail fast.
	if _, err := ExtractSegaCDSecurityBlock(make([]byte, 1024), "U"); err == nil {
		t.Fatalf("expected error for invalid BIOS size")
	}

	// 5. Specifying both SecurityBlock and BIOSPath must fail fast.
	if _, err := BuildSegaCDISO(SegaCDConfig{
		SecurityBlock: customSec,
		BIOSPath:      biosPath,
	}); err == nil {
		t.Fatalf("expected error when both SecurityBlock and BIOSPath are set")
	}
}

func TestSegaCDCustomOverridesAndOverflow(t *testing.T) {
	customIP := []byte{0x4E, 0x71, 0x4E, 0x75}
	customSP := []byte("MAIN       \x00\x01\x00\x00\x00")
	iso, err := BuildSegaCDISO(SegaCDConfig{
		IPBinary: customIP,
		SPBinary: customSP,
	})
	if err != nil {
		t.Fatalf("BuildSegaCDISO custom IP/SP failed: %v", err)
	}
	if !bytes.Equal(iso[SegaCDIPDiscOffset:SegaCDIPDiscOffset+len(customIP)], customIP) {
		t.Fatalf("custom IP not placed at $0800")
	}
	spOff := binary.BigEndian.Uint32(iso[0x40:0x44])
	if !bytes.Equal(iso[spOff:spOff+uint32(len(customSP))], customSP) {
		t.Fatalf("custom SP not placed at 0x%X", spOff)
	}

	// Overflowing 30 KB system area (LBA 1..15) must fail fast.
	if _, err := BuildSegaCDISO(SegaCDConfig{
		IPBinary: make([]byte, 16*1024),
		SPBinary: make([]byte, 16*1024),
	}); err == nil {
		t.Fatalf("expected error when IP+SP exceeds 30 KB system area")
	}
}

func TestGenerateCUE(t *testing.T) {
	cueDataOnly := GenerateCUE("game.iso", nil)
	wantDataOnly := "FILE \"game.iso\" BINARY\n  TRACK 01 MODE1/2048\n    INDEX 01 00:00:00\n"
	if cueDataOnly != wantDataOnly {
		t.Fatalf("data-only CUE mismatch:\ngot:\n%s\nwant:\n%s", cueDataOnly, wantDataOnly)
	}

	cueAudio := GenerateCUE("game.iso", []string{"bgm01.wav", "bgm02.bin"})
	for _, want := range []string{
		`FILE "game.iso" BINARY`,
		"TRACK 01 MODE1/2048",
		`FILE "bgm01.wav" WAVE`,
		"TRACK 02 AUDIO",
		"PREGAP 00:02:00",
		`FILE "bgm02.bin" BINARY`,
		"TRACK 03 AUDIO",
	} {
		if !strings.Contains(cueAudio, want) {
			t.Fatalf("CUE missing %q:\n%s", want, cueAudio)
		}
	}
	if strings.Count(cueAudio, "PREGAP 00:02:00") != 1 {
		t.Fatalf("PREGAP should appear only on Track 02:\n%s", cueAudio)
	}
}

func TestSegaCDMainWRAMTrampolineAndISRs(t *testing.T) {
	em := m68k.NewEmitter()
	_ = em.Rts()
	code, err := em.Bytes()
	if err != nil {
		t.Fatalf("emit code: %v", err)
	}

	// Verify WRAM trampoline blob layout and exact 68000 safety sequence.
	blob, err := emitSegaCDWRAMTrampolineBlob()
	if err != nil {
		t.Fatalf("emitSegaCDWRAMTrampolineBlob: %v", err)
	}
	if SegaCDWRAMVBlankISRAddr+uint32(len(blob)) > SegaCDWRAMDataStart {
		t.Fatalf("WRAM trampoline blob (%d B) overflows reserved region before $%08X", len(blob), SegaCDWRAMDataStart)
	}
	// Offset 0 ($FF0008): ADDQ.L #1,$00FF0000; RTE
	wantVBlank := []byte{0x52, 0xB9, 0x00, 0xFF, 0x00, 0x00, 0x4E, 0x73}
	if !bytes.Equal(blob[0:8], wantVBlank) {
		t.Fatalf("WRAM VBlank ISR = % X, want % X", blob[0:8], wantVBlank)
	}
	// Offset 8 ($FF0010): RTE; NOP
	wantHBlank := []byte{0x4E, 0x73, 0x4E, 0x71}
	if !bytes.Equal(blob[8:12], wantHBlank) {
		t.Fatalf("WRAM HBlank RTE = % X, want % X", blob[8:12], wantHBlank)
	}
	// Offset 12 ($FF0014): Word RAM handoff + IPC lockstep trampoline.
	tramp := blob[12:]
	for name, seq := range map[string][]byte{
		"MOVE SR,-(SP)":       {0x40, 0xE7},
		"ORI #$0700,SR":       {0x00, 0x7C, 0x07, 0x00},
		"BSET #1,$00A12003":   {0x08, 0xF9, 0x00, 0x01, 0x00, 0xA1, 0x20, 0x03},
		"WRAM seq addr":       {0x00, 0xFF, 0x00, 0x04},
		"MainFlag $00A1200E":  {0x00, 0xA1, 0x20, 0x0E},
		"SubFlag $00A1200F":   {0x00, 0xA1, 0x20, 0x0F},
		"BTST #0,$00A12003":   {0x08, 0x39, 0x00, 0x00, 0x00, 0xA1, 0x20, 0x03},
		"MOVE (SP)+,SR + RTS": {0x46, 0xDF, 0x4E, 0x75},
	} {
		if !bytes.Contains(tramp, seq) {
			t.Fatalf("WRAM trampoline missing %s (% X)", name, seq)
		}
	}

	// Verify BuildSegaCDMainBinary installs VBlank ($FF0008) and default HBlank ($FF0010)
	// pointing into WRAM, and links .data at SegaCDWRAMDataStart ($FF0080).
	bin, err := BuildSegaCDMainBinary(SegaCDMainConfig{
		Code:    code,
		Data:    []byte{0x12, 0x34},
		BSSSize: 16,
	})
	if err != nil {
		t.Fatalf("BuildSegaCDMainBinary: %v", err)
	}
	if !bytes.Contains(bin, []byte{0x00, 0xFF, 0x00, 0x08}) {
		t.Fatalf("MAIN.BIN boot stub missing WRAM VBlank ISR target $00FF0008")
	}
	if !bytes.Contains(bin, []byte{0x00, 0xFF, 0x00, 0x10}) {
		t.Fatalf("MAIN.BIN boot stub missing WRAM HBlank RTE target $00FF0010")
	}
	if !bytes.Contains(bin, []byte{0x00, 0xFF, 0x00, 0x80}) {
		t.Fatalf("MAIN.BIN boot stub missing SegaCDWRAMDataStart $00FF0080 for .data")
	}
}

func TestSegaCDIPHandshakeFlagsAndReadOffset(t *testing.T) {
	ip, err := BuildDefaultSegaCDIP()
	if err != nil {
		t.Fatalf("BuildDefaultSegaCDIP: %v", err)
	}

	// #2: MainFlag must use 0x02 and 0x03 (never 0x01 which collides with SP busy flag).
	// MOVE.B #imm, $00A1200E = 13 FC 00 <imm> 00 A1 20 0E
	// CMPI.B #imm, $00A1200F = 0C 39 00 <imm> 00 A1 20 0F
	badMainFlag01 := []byte{0x13, 0xFC, 0x00, 0x01, 0x00, 0xA1, 0x20, 0x0E}
	if bytes.Contains(ip, badMainFlag01) {
		t.Fatalf("IP still writes colliding MainFlag=0x01")
	}
	for name, seq := range map[string][]byte{
		"MainFlag=0x02":        {0x13, 0xFC, 0x00, 0x02, 0x00, 0xA1, 0x20, 0x0E},
		"SubFlag==0x02":        {0x0C, 0x39, 0x00, 0x02, 0x00, 0xA1, 0x20, 0x0F},
		"MainFlag=0x03":        {0x13, 0xFC, 0x00, 0x03, 0x00, 0xA1, 0x20, 0x0E},
		"SubFlag==0x03":        {0x0C, 0x39, 0x00, 0x03, 0x00, 0xA1, 0x20, 0x0F},
		"ReadSec dst offset 0": {0x42, 0xB9, 0x00, 0xA1, 0x20, 0x18}, // CLR.L $00A12018
	} {
		if !bytes.Contains(ip, seq) {
			t.Fatalf("IP missing %s (% X)", name, seq)
		}
	}
}

func TestSegaCDSPIPCHandlers(t *testing.T) {
	sp, err := BuildDefaultSegaCDSP()
	if err != nil {
		t.Fatalf("BuildDefaultSegaCDSP: %v", err)
	}

	// #5: Status code alignment with mcd.IPCStatusNotFound (0x0002).
	if SCDStatusErrNotFound != 0x0002 {
		t.Fatalf("SCDStatusErrNotFound = 0x%04X, want 0x0002", SCDStatusErrNotFound)
	}

	// #7: SP must NEVER read write-only RF5C164 CDIS ($00FF0011) via MOVE.B $00FF0011, D0 (10 39 00 FF 00 11).
	if bytes.Contains(sp, []byte{0x10, 0x39, 0x00, 0xFF, 0x00, 0x11}) {
		t.Fatalf("SP reads write-only RF5C164 CDIS register $00FF0011")
	}

	for name, seq := range map[string][]byte{
		// #4 Ping: CLR.W $00FF8020; MOVE.W #$4344, $00FF8022
		"Ping COMSTAT0=0 + COMSTAT1=0x4344": {0x42, 0x79, 0x00, 0xFF, 0x80, 0x20, 0x33, 0xFC, 0x43, 0x44, 0x00, 0xFF, 0x80, 0x22},
		// #5 FindFile: NUL-to-space normalization (MOVEQ #' ', D6 = 7C 20)
		"FindFile NUL->space pad": {0x7C, 0x20},
		// #6 ReadSectors: mask $3FFFF + add $080000 + BSET #0,$00FF8003 (RET=1)
		"WordRAM 2M mask $3FFFF":  {0x00, 0x03, 0xFF, 0xFF},
		"WordRAM 2M base $080000": {0x00, 0x08, 0x00, 0x00},
		"RET=1 ($00FF8003 bit 0)": {0x08, 0xF9, 0x00, 0x00, 0x00, 0xFF, 0x80, 0x03},
		// #7 PCM: CDIS shadow at $00007826
		"PCM CDIS shadow $00007826": {0x00, 0x00, 0x78, 0x26},
		// #8 ASIC: writes ImageOffset ($00FF8060) and TraceTableBase ($00FF8066) from COMCMD4 ($00FF8018)
		"ASIC ImageOffset $00FF8060":  {0x00, 0xFF, 0x80, 0x60},
		"ASIC TraceBase from COMCMD4": {0x33, 0xF9, 0x00, 0xFF, 0x80, 0x18, 0x00, 0xFF, 0x80, 0x66},
		// #8 BURAM: fixed filename "CHIBISAV" in scratch params
		"BURAM filename CHIB": {0x43, 0x48, 0x49, 0x42},
		"BURAM filename ISAV": {0x49, 0x53, 0x41, 0x56},
		// #10 FindFile multi-sector root dir: reads PVD+170 ($000070AA), tracks LBA ($00007820) & count ($00007824)
		"FindFile PVD+170 RootDirSize": {0x00, 0x00, 0x70, 0xAA},
		"FindFile DirLBA $00007820":    {0x00, 0x00, 0x78, 0x20},
		"FindFile DirRem $00007824":    {0x00, 0x00, 0x78, 0x24},
	} {
		if !bytes.Contains(sp, seq) {
			t.Fatalf("SP missing %s (% X)", name, seq)
		}
	}

	// Verify RET=1 (BSET #0,$00FF8003) appears in all 6 Word-RAM-handoff SP commands
	// (ReadSectors, CopyPRGToWordRAM, BURAMRead, BURAMWrite, PCMUpload, ASICRender).
	retSeq := []byte{0x08, 0xF9, 0x00, 0x00, 0x00, 0xFF, 0x80, 0x03}
	if got := bytes.Count(sp, retSeq); got != 6 {
		t.Fatalf("SP RET=1 (BSET #0,$00FF8003) count = %d, want 6 (ReadSectors, CopyPRGToWordRAM, BURAMRead, BURAMWrite, PCMUpload, ASICRender)", got)
	}

	// Verify new IPC commands: WordRAMMode (0x0002), WordRAMSwap (0x0003), CDFade (0x0013), PCMLoadDisc (0x0043).
	for name, seq := range map[string][]byte{
		"CMPI.W #$0002, D0 (WordRAMMode)": {0x0C, 0x40, 0x00, 0x02},
		"CMPI.W #$0003, D0 (WordRAMSwap)": {0x0C, 0x40, 0x00, 0x03},
		"CMPI.W #$0013, D0 (CDFade)":      {0x0C, 0x40, 0x00, 0x13},
		"CMPI.W #$0043, D0 (PCMLoadDisc)": {0x0C, 0x40, 0x00, 0x43},
		"FDRSET (0x0085)":                 {0x30, 0x3C, 0x00, 0x85},
		"FDRCHG (0x0086)":                 {0x30, 0x3C, 0x00, 0x86},
		"BRMFORMAT (0x0006)":              {0x30, 0x3C, 0x00, 0x06},
		"1M->2M MODE=0+RET=1":             {0x02, 0x00, 0x00, 0xFB, 0x00, 0x00, 0x00, 0x01},
		"BCHG #0, $00FF8003 (1M swap)":    {0x08, 0x79, 0x00, 0x00, 0x00, 0xFF, 0x80, 0x03},
	} {
		if !bytes.Contains(sp, seq) {
			t.Fatalf("SP missing %s (% X)", name, seq)
		}
	}
	// Regression P0-S1 / P0-A1: SP must NEVER emit ROMPAUSEON (0x0008) or ROMPAUSEOFF (0x0009) as FDRSET/FDRCHG.
	for name, bad := range map[string][]byte{
		"wrong FDRSET 0x0008": {0x30, 0x3C, 0x00, 0x08},
		"wrong FDRCHG 0x0009": {0x30, 0x3C, 0x00, 0x09},
	} {
		if bytes.Contains(sp, bad) {
			t.Fatalf("SP still contains %s (% X)", name, bad)
		}
	}
	// Regression P0-S3: SP must NEVER clear MODE bit 2 via bare BCLR #2,$00FF8003 without setting RET=1.
	if bytes.Contains(sp, []byte{0x08, 0xB9, 0x00, 0x02, 0x00, 0xFF, 0x80, 0x03}) {
		t.Fatalf("SP still uses bare BCLR #2,$00FF8003 in WordRAMMode (can deadlock with RET=0)")
	}
}

func TestSegaCDWRAMTrampolineZ80BusReqSafety(t *testing.T) {
	blob, err := emitSegaCDWRAMTrampolineBlob()
	if err != nil {
		t.Fatalf("emitSegaCDWRAMTrampolineBlob: %v", err)
	}
	// MOVE.W #$0100, $00A11100 (assert Z80 BUSREQ)
	assertSeq := []byte{0x33, 0xFC, 0x01, 0x00, 0x00, 0xA1, 0x11, 0x00}
	// BTST #0, $00A11100 (wait Z80 bus grant)
	waitSeq := []byte{0x08, 0x39, 0x00, 0x00, 0x00, 0xA1, 0x11, 0x00}
	// BSET #1, $00A12003 (DMNA=1)
	dmnaSeq := []byte{0x08, 0xF9, 0x00, 0x01, 0x00, 0xA1, 0x20, 0x03}
	// MOVE.W #$0000, $00A11100 (release Z80 BUSREQ)
	releaseSeq := []byte{0x33, 0xFC, 0x00, 0x00, 0x00, 0xA1, 0x11, 0x00}

	assertIdx := bytes.Index(blob, assertSeq)
	waitIdx := bytes.Index(blob, waitSeq)
	dmnaIdx := bytes.Index(blob, dmnaSeq)
	releaseIdx := bytes.Index(blob, releaseSeq)
	if assertIdx < 0 || waitIdx < 0 || dmnaIdx < 0 || releaseIdx < 0 {
		t.Fatalf("trampoline missing Z80 BUSREQ/DMNA sequence: assert=%d wait=%d dmna=%d release=%d",
			assertIdx, waitIdx, dmnaIdx, releaseIdx)
	}
	if !(assertIdx < waitIdx && waitIdx < dmnaIdx && dmnaIdx < releaseIdx) {
		t.Fatalf("invalid Z80 BUSREQ ordering: assert=%d wait=%d dmna=%d release=%d",
			assertIdx, waitIdx, dmnaIdx, releaseIdx)
	}
}

func TestBuildSegaCDMainWRAMBinaryAndBounds(t *testing.T) {
	// Minimal valid 68K code: RTS (0x4E75).
	bin, err := BuildSegaCDMainWRAMBinary(SegaCDMainConfig{
		Code:       []byte{0x4E, 0x75},
		Data:       []byte{0xDE, 0xAD},
		BSSSize:    16,
		StackBytes: 256,
	})
	if err != nil {
		t.Fatalf("BuildSegaCDMainWRAMBinary: %v", err)
	}
	// Must contain JMP $00FF0080 (4E F9 00 FF 00 80) to jump into WRAM-resident code.
	jmpWRAM := []byte{0x4E, 0xF9, 0x00, 0xFF, 0x00, 0x80}
	if !bytes.Contains(bin, jmpWRAM) {
		t.Fatalf("WRAM MAIN.BIN missing JMP $00FF0080 (% X)", jmpWRAM)
	}

	// Overflowing ~63 KB WRAM budget must fail fast.
	tooBig := make([]byte, 64*1024)
	tooBig[0], tooBig[1] = 0x4E, 0x75
	if _, err := BuildSegaCDMainWRAMBinary(SegaCDMainConfig{Code: tooBig}); err == nil {
		t.Fatalf("expected error for 64 KB code in WRAM layout")
	}

	// 2M layout reserves top 2 KB staging slot ($3F800..$3FFFF).
	almost256K := make([]byte, SegaCDWordRAM2MSize-1024)
	almost256K[0], almost256K[1] = 0x4E, 0x75
	if _, err := BuildSegaCDMainBinary(SegaCDMainConfig{Code: almost256K}); err == nil {
		t.Fatalf("expected error when 2M MAIN.BIN intrudes into top 2 KB staging slot")
	}
}

func TestBuildDefaultSegaCDSPWithHooks(t *testing.T) {
	sp, err := BuildDefaultSegaCDSPWithHooks(SegaCDSPHooks{
		InitAddr: 0x00008000,
		CmdAddr:  0x00008100,
		TickAddr: 0x00008200,
		BSSBase:  0x00009000,
		BSSSize:  64,
	})
	if err != nil {
		t.Fatalf("BuildDefaultSegaCDSPWithHooks: %v", err)
	}
	for name, seq := range map[string][]byte{
		"JSR InitAddr": {0x4E, 0xB9, 0x00, 0x00, 0x80, 0x00},
		"JSR CmdAddr":  {0x4E, 0xB9, 0x00, 0x00, 0x81, 0x00},
		"JSR TickAddr": {0x4E, 0xB9, 0x00, 0x00, 0x82, 0x00},
	} {
		if !bytes.Contains(sp, seq) {
			t.Fatalf("hooked SP missing %s (% X)", name, seq)
		}
	}
}

func TestBuildDefaultSegaCDSPCDCDMAAndPRGStreaming(t *testing.T) {
	sp, err := BuildDefaultSegaCDSP()
	if err != nil {
		t.Fatalf("BuildDefaultSegaCDSP: %v", err)
	}
	if len(sp) > int(scdSubScratchSector-SegaCDSPBase) {
		t.Fatalf("SP size %d exceeds $6000..$6FFF budget", len(sp))
	}
	for name, sig := range map[string][]byte{
		"CDC Mode ($FF8004)":         {0x00, 0xFF, 0x80, 0x04},
		"CDC DMA Addr ($FF800A)":     {0x00, 0xFF, 0x80, 0x0A},
		"PRG Stream State ($782E)":   {0x00, 0x00, 0x78, 0x2E},
		"Async Seq Shadow ($782F)":   {0x00, 0x00, 0x78, 0x2F},
		"PRG Stream RemSecs ($7830)": {0x00, 0x00, 0x78, 0x30},
		"PRG Stream Dest ($7832)":    {0x00, 0x00, 0x78, 0x32},
		"CmdStreamPRGStart (0022)":   {0x0C, 0x40, 0x00, 0x22},
		"CmdStreamPRGPoll (0023)":    {0x0C, 0x40, 0x00, 0x23},
		"CmdCopyPRGToWordRAM (0024)": {0x0C, 0x40, 0x00, 0x24},
	} {
		if !bytes.Contains(sp, sig) {
			t.Fatalf("SP binary missing %s signature % X", name, sig)
		}
	}
}

func emitSeq(t *testing.T, fn func(e *m68k.Emitter)) []byte {
	t.Helper()
	e := m68k.NewEmitter()
	fn(e)
	b, err := e.Bytes()
	if err != nil {
		t.Fatalf("emitSeq: %v", err)
	}
	return b
}

func TestSegaCDSPPcmPlayKeyOffBeforeKeyOn(t *testing.T) {
	sp, err := BuildDefaultSegaCDSP()
	if err != nil {
		t.Fatalf("BuildDefaultSegaCDSP: %v", err)
	}

	// Build exact 68000 machine code sequences for key-off, channel register programming, and key-on.
	keyOffSeq := emitSeq(t, func(e *m68k.Emitter) {
		_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubPCMCDISShadow), m68k.Dn(m68k.D2))
		_ = e.BsetReg(m68k.D1, m68k.Dn(m68k.D2))
		_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D2), m68k.AbsL(scdSubPCMCDISShadow))
		_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D2), m68k.AbsL(scdSubPCMCDIS))
	})
	keyOnSeq := emitSeq(t, func(e *m68k.Emitter) {
		_ = e.Move(m68k.SizeB, m68k.AbsL(scdSubPCMCDISShadow), m68k.Dn(m68k.D0))
		_ = e.BclrReg(m68k.D1, m68k.Dn(m68k.D0))
		_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMCDISShadow))
		_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdSubPCMCDIS))
	})

	keyOffIdx := bytes.Index(sp, keyOffSeq)
	if keyOffIdx < 0 {
		t.Fatalf("SP lblCmdPCMPlay missing CDIS key-off sequence (% X)", keyOffSeq)
	}
	keyOnIdx := bytes.Index(sp, keyOnSeq)
	if keyOnIdx < 0 {
		t.Fatalf("SP lblCmdPCMPlay missing CDIS key-on sequence (% X)", keyOnSeq)
	}
	if keyOffIdx >= keyOnIdx {
		t.Fatalf("CDIS key-off (off=%d) must precede key-on (off=%d)", keyOffIdx, keyOnIdx)
	}

	// Every channel register write must happen strictly between key-off and key-on.
	between := sp[keyOffIdx+len(keyOffSeq) : keyOnIdx]
	for name, addr := range map[string]uint32{
		"CTRL": scdSubPCMCTRL,
		"ENV":  scdSubPCMENV,
		"ST":   scdSubPCMST,
		"PAN":  scdSubPCMPAN,
		"FDL":  scdSubPCMFDL,
		"FDH":  scdSubPCMFDH,
		"LSL":  scdSubPCMLSL,
		"LSH":  scdSubPCMLSH,
	} {
		var sig [4]byte
		binary.BigEndian.PutUint32(sig[:], addr)
		if !bytes.Contains(between, sig[:]) {
			t.Fatalf("RF5C164 register %s ($%08X) write not found between CDIS key-off and key-on", name, addr)
		}
	}
}

func TestSegaCDSPASIC2MBaseAndRepeatSupport(t *testing.T) {
	sp, err := BuildDefaultSegaCDSP()
	if err != nil {
		t.Fatalf("BuildDefaultSegaCDSP: %v", err)
	}

	// Verify COMCMD7 ($00FF801E) base + noRepeat decoding and compact 2M ImageBufferBase (+0x1400).
	cmd7Read := emitSeq(t, func(e *m68k.Emitter) {
		_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+14), m68k.Dn(m68k.D2))
	})
	compactImgAdd := emitSeq(t, func(e *m68k.Emitter) {
		_ = e.AddI(m68k.SizeW, 0x1400, m68k.Dn(m68k.D0))
	})
	legacyImgImm := emitSeq(t, func(e *m68k.Emitter) {
		_ = e.Move(m68k.SizeW, m68k.Imm(0x2000), m68k.Dn(m68k.D0))
	})
	halfXRead := emitSeq(t, func(e *m68k.Emitter) {
		_ = e.Move(m68k.SizeW, m68k.AbsL(scdSubCOMCMD0+12), m68k.Dn(m68k.D5))
		_ = e.LsrImm(m68k.SizeW, 1, m68k.D5)
	})

	for name, seq := range map[string][]byte{
		"COMCMD7 read in lblRunStdASIC": cmd7Read,
		"compact 2M img +0x1400":        compactImgAdd,
		"legacy WRAM img 0x2000":        legacyImgImm,
		"affine halfX = HDotSize>>1":    halfXRead,
	} {
		if !bytes.Contains(sp, seq) {
			t.Fatalf("SP missing %s (% X)", name, seq)
		}
	}
}

func TestBuildDualCPUSegaCDSPAndSubBinary(t *testing.T) {
	sp, err := BuildDualCPUSegaCDSP()
	if err != nil {
		t.Fatalf("BuildDualCPUSegaCDSP: %v", err)
	}
	if len(sp) > int(scdSubScratchSector-SegaCDSPBase) {
		t.Fatalf("dual-CPU Boot SP size %d exceeds 4 KB budget", len(sp))
	}
	if string(sp[0:4]) != "MAIN" {
		t.Fatalf("SP header magic = %q, want MAIN", string(sp[0:4]))
	}
	// Verify SP_INT2 increments SegaCDSubINT2CountAddr ($00804C) and BootSub jumps to $008080.
	int2Seq := emitSeq(t, func(e *m68k.Emitter) {
		_ = e.AddQ(m68k.SizeL, 1, m68k.AbsL(SegaCDSubINT2CountAddr))
		_ = e.Rts()
	})
	if !bytes.Contains(sp, int2Seq) {
		t.Fatalf("dual-CPU Boot SP missing SP_INT2 counter increment")
	}
	jmpSubSeq := emitSeq(t, func(e *m68k.Emitter) {
		_ = e.Move(m68k.SizeB, m68k.Imm(0xFE), m68k.AbsL(scdSubCommSubFlag))
		_ = e.Jmp(m68k.AbsL(SegaCDDualSubBase))
	})
	if !bytes.Contains(sp, jmpSubSeq) {
		t.Fatalf("dual-CPU Boot SP missing DualFlagBooting + JMP $008080 handoff")
	}

	// Build a >30 KB SUB.BIN (64 KB code + 16 KB BSS) to verify PRG-RAM packaging breaks past LBA 1..15 30 KB limit.
	code := make([]byte, 64*1024)
	// Emit RTS at entry offset 0.
	code[0] = 0x4E
	code[1] = 0x75
	subBin, stats, err := BuildSegaCDSubBinary(SegaCDSubConfig{
		Code:    code,
		BSSSize: 16 * 1024,
	})
	if err != nil {
		t.Fatalf("BuildSegaCDSubBinary: %v", err)
	}
	if stats.CodeBytes != 64*1024 || stats.BSSBytes != 16*1024 {
		t.Fatalf("unexpected sub stats: %+v", stats)
	}
	if stats.StackBytes != SegaCDDualSubMinStack {
		t.Fatalf("StackBytes = %d, want %d", stats.StackBytes, SegaCDDualSubMinStack)
	}
	if (stats.CacheBase & 7) != 0 {
		t.Fatalf("CacheBase 0x%X is not 8-byte aligned for CDC DMA DD=5", stats.CacheBase)
	}
	if stats.CacheCapacity < 350*1024 {
		t.Fatalf("CacheCapacity = %d B, expected > 350 KB free PRG-RAM", stats.CacheCapacity)
	}

	// Package a full Dual-CPU ISO with WRAM MAIN.BIN + 64 KB SUB.BIN and verify both exist in ISO-9660.
	mainCode := []byte{0x4E, 0x75}
	mainBin, err := BuildSegaCDMainWRAMBinary(SegaCDMainConfig{Code: mainCode})
	if err != nil {
		t.Fatalf("BuildSegaCDMainWRAMBinary: %v", err)
	}
	iso, err := BuildSegaCDISO(SegaCDConfig{
		Title:       "DUAL TEST",
		MainProgram: mainBin,
		SubBin:      subBin,
	})
	if err != nil {
		t.Fatalf("BuildSegaCDISO with >30 KB SUB.BIN failed: %v", err)
	}
	if !bytes.Contains(iso, []byte("MAIN.BIN;1")) {
		t.Fatal("ISO missing MAIN.BIN;1 entry")
	}
	if !bytes.Contains(iso, []byte("SUB.BIN;1")) {
		t.Fatal("ISO missing SUB.BIN;1 entry")
	}

	// Oversized SUB.BIN must fail fast.
	tooBig := make([]byte, 500*1024)
	tooBig[0] = 0x4E
	tooBig[1] = 0x75
	if _, _, err := BuildSegaCDSubBinary(SegaCDSubConfig{Code: tooBig}); err == nil {
		t.Fatal("expected PRG-RAM overflow error for 500 KB SUB.BIN")
	}
}

func TestSegaCDWRAMTrampolineResetReleaseAndPriorBusReqPreservation(t *testing.T) {
	// Regression P0-A3: WRAM trampoline must release Z80 RESET ($A11200=$0100) before
	// polling BUSREQ, preserve prior BUSREQ state across the handoff, and fit in <= 120 bytes.
	blob, err := emitSegaCDWRAMTrampolineBlob()
	if err != nil {
		t.Fatalf("emitSegaCDWRAMTrampolineBlob: %v", err)
	}
	if len(blob) > int(SegaCDWRAMDataStart-SegaCDWRAMVBlankISRAddr) {
		t.Fatalf("WRAM trampoline len = %d, exceeds %d-byte slot", len(blob), SegaCDWRAMDataStart-SegaCDWRAMVBlankISRAddr)
	}
	tramp := blob[12:]
	// Base A0 = $00A1200F; -$0F0F(A0) = $A11100 (read prior BUSREQ), -$0E0F(A0) = $A11200 (release Z80 RESET).
	readPrior := []byte{0x10, 0x28, 0xF0, 0xF1}              // MOVE.B -$0F0F(A0), D0
	rorBit := []byte{0xE2, 0x58}                             // ROR.W #1, D0
	relReset := []byte{0x31, 0x7C, 0x01, 0x00, 0xF1, 0xF1}   // MOVE.W #$0100, -$0E0F(A0)
	waitBus := []byte{0x08, 0x39, 0x00, 0x00, 0x00, 0xA1, 0x11, 0x00}
	tstSkip := []byte{0x4A, 0x40, 0x6A}                      // TST.W D0; BPL.S skipRelease
	for name, seq := range map[string][]byte{
		"read prior BUSREQ": readPrior,
		"ROR.W #1, D0":      rorBit,
		"release Z80 RESET": relReset,
		"TST.W D0; BPL.S":   tstSkip,
	} {
		if !bytes.Contains(tramp, seq) {
			t.Fatalf("trampoline missing %s (% X)", name, seq)
		}
	}
	if bytes.Index(tramp, relReset) >= bytes.Index(tramp, waitBus) {
		t.Fatal("Z80 RESET release must precede BUSREQ poll loop")
	}
}

func TestSegaCDSPBURAMAutoFormatAndOffsetZeroRMW(t *testing.T) {
	// Regression P0-S2: SP must auto-format unformatted BRAM (BRMINIT -> BRMFORMAT $0006)
	// and use RMW for offset==0 writes smaller than 8000 bytes (fast path only for CMPI.W #8000, D5).
	sp, err := BuildDefaultSegaCDSP()
	if err != nil {
		t.Fatalf("BuildDefaultSegaCDSP: %v", err)
	}
	// CMPI.W #8000, D5 = 0C 45 1F 40 (only full 8000-byte clear takes the direct overwrite fast path).
	if !bytes.Contains(sp, []byte{0x0C, 0x45, 0x1F, 0x40}) {
		t.Fatal("SP BURAMWrite missing CMPI.W #8000, D5 guard for offset==0 RMW preservation")
	}
	// scdSubBURAMInited flag address $00007836 must be cleared in SP_INIT and set by lblEnsureBURAMInit.
	if !bytes.Contains(sp, []byte{0x00, 0x00, 0x78, 0x36}) {
		t.Fatal("SP missing scdSubBURAMInited ($00007836) BRMINIT/BRMFORMAT auto-init state")
	}
}
