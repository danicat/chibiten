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
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/ir"
)

func TestBuildMegaDriveROMHeaderAndVectors(t *testing.T) {
	em := m68k.NewEmitter()
	_ = em.Rts()
	code, err := em.Bytes()
	if err != nil {
		t.Fatalf("emit failed: %v", err)
	}

	rom, err := BuildMegaDriveROM(MegaDriveConfig{
		DomesticTitle: "CHIBITEN TEST",
		OverseasTitle: "CHIBITEN OVERSEAS",
		Serial:        "GM CHIBI001-00",
		EnableSRAM:    true,
		Code:          code,
		Rodata:        []byte{0x12, 0x34, 0x56},
		Data:          []byte{0xDE, 0xAD, 0xBE, 0xEF},
		BSSSize:       16,
	})
	if err != nil {
		t.Fatalf("BuildMegaDriveROM failed: %v", err)
	}

	if len(rom) != MDROMAlign {
		t.Fatalf("expected padded ROM size %d, got %d", MDROMAlign, len(rom))
	}

	// Verify vector table.
	if got := binary.BigEndian.Uint32(rom[0x00:0x04]); got != MDInitialSSP {
		t.Fatalf("SSP = 0x%08X, want 0x%08X", got, MDInitialSSP)
	}
	if got := binary.BigEndian.Uint32(rom[0x04:0x08]); got != MDBootPC {
		t.Fatalf("Reset PC = 0x%08X, want 0x%08X", got, MDBootPC)
	}
	hblankVec := binary.BigEndian.Uint32(rom[0x70:0x74])
	vblankVec := binary.BigEndian.Uint32(rom[0x78:0x7C])
	if hblankVec == vblankVec {
		t.Fatalf("HBlank vector (0x%X) and VBlank vector (0x%X) must be distinct", hblankVec, vblankVec)
	}
	if hblankVec < MDBootPC || vblankVec < MDBootPC {
		t.Fatalf("interrupt vectors out of ROM code range: H=0x%X V=0x%X", hblankVec, vblankVec)
	}
	// Level 4 HBlank handler must execute RTE (0x4E73).
	if got := binary.BigEndian.Uint16(rom[hblankVec : hblankVec+2]); got != 0x4E73 {
		t.Fatalf("HBlank vector opcode = 0x%04X, want 0x4E73 (RTE)", got)
	}
	// Level 6 VBlank ISR must increment 0x00FF0000 (ADDQ.L #1, $00FF0000.L) + RTE.
	wantVBlank := []byte{0x52, 0xB9, 0x00, 0xFF, 0x00, 0x00, 0x4E, 0x73}
	if !bytes.Equal(rom[vblankVec:vblankVec+8], wantVBlank) {
		t.Fatalf("VBlank ISR bytes = % X, want % X", rom[vblankVec:vblankVec+8], wantVBlank)
	}
	// All other vectors (2..63 except 30) point safely to RTE handler.
	for i := 2; i < mdVectorCount; i++ {
		if i == mdVecVBlankIndex {
			continue
		}
		if got := binary.BigEndian.Uint32(rom[i*4 : i*4+4]); got != hblankVec {
			t.Fatalf("vector %d = 0x%08X, want RTE handler 0x%08X", i, got, hblankVec)
		}
	}

	// Verify SEGA header strings and bounds.
	if got := string(rom[0x100:0x110]); got != "SEGA MEGA DRIVE " {
		t.Fatalf("console name = %q", got)
	}
	if got := string(rom[0x120:0x150]); !strings.HasPrefix(got, "CHIBITEN TEST") || len(got) != 48 {
		t.Fatalf("domestic title = %q", got)
	}
	if got := string(rom[0x190:0x1A0]); got != "J6              " {
		t.Fatalf("IO support = %q", got)
	}
	if got := binary.BigEndian.Uint32(rom[0x1A0:0x1A4]); got != 0 {
		t.Fatalf("ROM start = 0x%08X", got)
	}
	if got := binary.BigEndian.Uint32(rom[0x1A4:0x1A8]); got != uint32(len(rom)-1) {
		t.Fatalf("ROM end = 0x%08X, want 0x%08X", got, len(rom)-1)
	}
	if got := binary.BigEndian.Uint32(rom[0x1A8:0x1AC]); got != 0x00FF0000 {
		t.Fatalf("RAM start = 0x%08X", got)
	}
	if got := binary.BigEndian.Uint32(rom[0x1AC:0x1B0]); got != 0x00FFFFFF {
		t.Fatalf("RAM end = 0x%08X", got)
	}
	if got := string(rom[0x1B0:0x1B2]); got != "RA" {
		t.Fatalf("SRAM marker = %q", got)
	}
	if got := string(rom[0x1F0:0x200]); got != "JUE             " {
		t.Fatalf("region = %q", got)
	}

	// Verify final checksum matches 0x000200..end.
	hdrSum := binary.BigEndian.Uint16(rom[0x18E:0x190])
	calcSum := ComputeChecksum(rom)
	if hdrSum != calcSum {
		t.Fatalf("checksum mismatch: header=0x%04X computed=0x%04X", hdrSum, calcSum)
	}
}

func TestBuildMegaDriveROMLinkedRelocationsAndPadding(t *testing.T) {
	// Code references a .rodata symbol, a .data symbol, and a .bss symbol.
	em := m68k.NewEmitter()
	_ = em.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A0) // reloc at off 2 -> rodata
	_ = em.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A1) // reloc at off 8 -> data
	_ = em.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A2) // reloc at off 14 -> bss
	_ = em.Rts()
	code, err := em.Bytes()
	if err != nil {
		t.Fatalf("emit error: %v", err)
	}

	cu := &m68k.CompiledUnit{
		Code:        code,
		Rodata:      []byte{0xAA, 0xBB, 0xCC, 0xDD},
		Data:        []byte{0x11, 0x22, 0x33, 0x44},
		BSSSize:     32,
		EntrySymbol: "_entry",
		Symbols: map[string]m68k.SymbolDef{
			"_entry":  {Name: "_entry", Section: m68k.SecCode, Offset: 0},
			"ro_tbl":  {Name: "ro_tbl", Section: m68k.SecRodata, Offset: 0},
			"rw_data": {Name: "rw_data", Section: m68k.SecData, Offset: 0},
			"rw_bss":  {Name: "rw_bss", Section: m68k.SecBSS, Offset: 8},
		},
		Relocs: []m68k.Reloc{
			{Section: m68k.SecCode, Offset: 2, Target: "ro_tbl"},
			{Section: m68k.SecCode, Offset: 8, Target: "rw_data"},
			{Section: m68k.SecCode, Offset: 14, Target: "rw_bss"},
		},
	}

	rom, err := BuildMegaDriveROM(MegaDriveConfig{
		Unit: cu,
	})
	if err != nil {
		t.Fatalf("BuildMegaDriveROM linked failed: %v", err)
	}

	// Locate entry address via the boot stub's JSR abs.L immediately before
	// MOVE.W #$2700, SR; STOP #$2700.
	haltSeq := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00}
	haltIdx := bytes.Index(rom[0x200:], haltSeq)
	if haltIdx < 6 {
		t.Fatalf("could not locate halt sequence in boot stub")
	}
	jsrIdx := 0x200 + haltIdx - 6
	if rom[jsrIdx] != 0x4E || rom[jsrIdx+1] != 0xB9 {
		t.Fatalf("expected JSR abs.L (4E B9) before halt loop, got % X", rom[jsrIdx:jsrIdx+2])
	}
	codeOff := int(binary.BigEndian.Uint32(rom[jsrIdx+2 : jsrIdx+6]))
	gotRodata := binary.BigEndian.Uint32(rom[codeOff+2 : codeOff+6])
	gotData := binary.BigEndian.Uint32(rom[codeOff+8 : codeOff+12])
	gotBSS := binary.BigEndian.Uint32(rom[codeOff+14 : codeOff+18])

	if gotData != MDWRAMDataStart {
		t.Fatalf(".data WRAM addr = 0x%08X, want 0x%08X (after vblank_count)", gotData, MDWRAMDataStart)
	}
	if gotBSS != MDWRAMDataStart+4+8 {
		t.Fatalf(".bss+8 WRAM addr = 0x%08X, want 0x%08X", gotBSS, MDWRAMDataStart+12)
	}
	if got := rom[gotRodata : gotRodata+4]; !bytes.Equal(got, []byte{0xAA, 0xBB, 0xCC, 0xDD}) {
		t.Fatalf("rodata at 0x%08X = % X, want AA BB CC DD", gotRodata, got)
	}

	// Verify multi-64KB padding when code exceeds 64 KB.
	bigCode := make([]byte, 70*1024)
	bigCode[0] = 0x4E
	bigCode[1] = 0x75
	bigROM, err := BuildMegaDriveROM(MegaDriveConfig{Code: bigCode})
	if err != nil {
		t.Fatalf("big ROM failed: %v", err)
	}
	if len(bigROM) != 2*MDROMAlign {
		t.Fatalf("big ROM size = %d, want %d", len(bigROM), 2*MDROMAlign)
	}
}

func TestMegaDriveBootInBlastEmHeadless(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping BlastEm emulator verification in -short mode")
	}
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		t.Fatalf("blastem is required on PATH for Wave 1 ROM verification: %v", err)
	}

	// Tiny Mega Drive program:
	// 1. Initialize VDP Reg 1 = 0x74 (display on, VBlank IRQ enabled) and Reg 12 = 0x81 (H40)
	// 2. Wait until vblank_count at 0x00FF0000 >= 3
	// 3. Copy initialized .data word at 0x00FF0004 to 0x00FF0100 (in .bss) as proof of boot+VBlank!
	// 4. Return to boot stub halt loop.
	em := m68k.NewEmitter()
	_ = em.Move(m68k.SizeW, m68k.Imm(0x8004), m68k.AbsL(0x00C00004)) // Reg 0 = 0x04
	_ = em.Move(m68k.SizeW, m68k.Imm(0x8174), m68k.AbsL(0x00C00004)) // Reg 1 = 0x74 (VInt enabled)
	_ = em.Move(m68k.SizeW, m68k.Imm(0x8C81), m68k.AbsL(0x00C00004)) // Reg 12 = 0x81 (H40)
	wait := em.NewLabel()
	_ = em.Bind(wait)
	_ = em.CmpI(m68k.SizeL, 3, m68k.AbsL(0x00FF0000))
	_ = em.BccS(m68k.CondLT, wait)
	_ = em.Move(m68k.SizeL, m68k.AbsL(0x00FF0004), m68k.AbsL(0x00FF0100))
	_ = em.Rts()

	code, err := em.Bytes()
	if err != nil {
		t.Fatalf("emit failed: %v", err)
	}
	romBytes, err := BuildMegaDriveROM(MegaDriveConfig{
		DomesticTitle: "BLASTEM SMOKE",
		Code:          code,
		Data:          []byte{0xCA, 0xFE, 0xBA, 0xBE},
		BSSSize:       512,
	})
	if err != nil {
		t.Fatalf("BuildMegaDriveROM failed: %v", err)
	}

	romPath := filepath.Join(t.TempDir(), "boot_smoke.md")
	if err := os.WriteFile(romPath, romBytes, 0o644); err != nil {
		t.Fatalf("write temp ROM failed: %v", err)
	}

	haltSeq := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00}
	haltOff := bytes.Index(romBytes[0x200:], haltSeq)
	if haltOff < 0 {
		t.Fatalf("could not locate halt sequence in boot stub")
	}
	haltPC := 0x200 + haltOff

	cmd := exec.Command(blastemPath, "-b", "10", "-D", romPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe failed: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe failed: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start blastem failed: %v", err)
	}

	rd := bufio.NewReader(stdout)
	sendAndWait := func(pkt string) string {
		t.Helper()
		if _, err := io.WriteString(stdin, rspPacket(pkt)); err != nil {
			t.Fatalf("write %q failed: %v", pkt, err)
		}
		reply, err := readRSPPacket(rd, 5*time.Second)
		if err != nil {
			t.Fatalf("read reply for %q failed: %v (stderr: %s)", pkt, err, stderr.String())
		}
		return reply
	}

	if rep := sendAndWait(fmt.Sprintf("Z0,%x,2", haltPC)); rep != "OK" {
		t.Fatalf("Z0 breakpoint reply = %q, want OK", rep)
	}
	if rep := sendAndWait("c"); !strings.HasPrefix(rep, "S") && !strings.HasPrefix(rep, "T") {
		t.Fatalf("continue reply = %q, want S/T stop", rep)
	}
	vblankHex := sendAndWait("mff0000,4")
	wramDataHex := sendAndWait("mff0100,4")
	wramZeroHex := sendAndWait("mff0104,4")
	_, _ = io.WriteString(stdin, rspPacket("k"))
	_ = stdin.Close()
	_ = cmd.Wait()

	if strings.ToLower(wramDataHex) != "cafebabe" {
		t.Fatalf("WRAM 0xFF0100 = %q, want cafebabe (proving .data copy + VBlank IRQ)", wramDataHex)
	}
	if wramZeroHex != "00000000" {
		t.Fatalf("WRAM 0xFF0104 (.bss) = %q, want 00000000", wramZeroHex)
	}
	if vblankHex == "00000000" || len(vblankHex) != 8 {
		t.Fatalf("vblank_count at 0xFF0000 = %q, want >= 3", vblankHex)
	}
}

func readRSPPacket(r *bufio.Reader, timeout time.Duration) (string, error) {
	type res struct {
		pkt string
		err error
	}
	ch := make(chan res, 1)
	go func() {
		for {
			b, err := r.ReadByte()
			if err != nil {
				ch <- res{"", err}
				return
			}
			if b == '+' || b == '-' {
				continue
			}
			if b == '$' {
				body, err := r.ReadString('#')
				if err != nil {
					ch <- res{"", err}
					return
				}
				var csum [2]byte
				if _, err := io.ReadFull(r, csum[:]); err != nil {
					ch <- res{"", err}
					return
				}
				ch <- res{strings.TrimSuffix(body, "#"), nil}
				return
			}
		}
	}()
	select {
	case out := <-ch:
		return out.pkt, out.err
	case <-time.After(timeout):
		return "", fmt.Errorf("timeout waiting for BlastEm RSP packet")
	}
}

func rspPacket(payload string) string {
	var sum byte
	for i := 0; i < len(payload); i++ {
		sum += payload[i]
	}
	return "$" + payload + "#" + string([]byte{hexChar(sum >> 4), hexChar(sum & 0xF)})
}

func hexChar(b byte) byte {
	if b < 10 {
		return '0' + b
	}
	return 'a' + (b - 10)
}

func TestMegaDriveErrorsAndExpansionStubs(t *testing.T) {
	if _, err := BuildMegaDriveROM(MegaDriveConfig{}); err == nil {
		t.Fatalf("expected error for empty ROM config")
	}
	if _, err := BuildMegaDriveROM(MegaDriveConfig{Code: []byte{0x4E, 0x75}, EntryOffset: 1}); err == nil {
		t.Fatalf("expected error for odd EntryOffset")
	}
	if _, err := BuildMegaDriveROM(MegaDriveConfig{Code: []byte{0x4E, 0x75}, BSSSize: 70000}); err == nil {
		t.Fatalf("expected error for WRAM overflow")
	}
	if _, err := BuildMegaDriveROM(MegaDriveConfig{
		Code:       []byte{0x4E, 0x75},
		EnableSRAM: true,
		SRAMStart:  0x20FFFF,
		SRAMEnd:    0x200001,
	}); err == nil {
		t.Fatalf("expected error for invalid SRAM bounds")
	}

	if iso, err := BuildSegaCDISO(SegaCDConfig{Title: "TEST"}); err != nil || len(iso) == 0 || len(iso)%ISOSectorSize != 0 {
		t.Fatalf("expected valid Sega CD ISO from BuildSegaCDISO, got len=%d err=%v", len(iso), err)
	}
	if _, err := Build32XROM(S32XConfig{Title: "TEST"}); !errors.Is(err, ErrTargetNotImplemented) {
		t.Fatalf("expected ErrTargetNotImplemented from Build32XROM, got %v", err)
	}
}

func TestCompiledIRUnitBootsInBlastEm(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping BlastEm emulator verification in -short mode")
	}
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		t.Fatalf("blastem is required on PATH: %v", err)
	}

	// Build a real ir.CPUUnit computing (rodata[0] * dataVal) / 3 + bssZeroCheck,
	// initializing VDP VBlank IRQ, waiting 2 VBlanks via OpWaitVBlank, and storing result to WRAM 0x00FF0200.
	helper := &ir.Func{
		Name:    "calc",
		Params:  []ir.Param{{Name: "a", Type: ir.I32Type}, {Name: "b", Type: ir.I32Type}},
		Results: []*ir.Type{ir.I32Type},
	}
	hb := helper.NewBlock("entry")
	pa := hb.NewValue(ir.OpParam, ir.I32Type)
	pa.AuxInt = 0
	pb := hb.NewValue(ir.OpParam, ir.I32Type)
	pb.AuxInt = 1
	prod := hb.NewValue(ir.OpMul, ir.I32Type, pa, pb)
	quot := hb.NewValue(ir.OpDiv, ir.I32Type, prod, hb.ConstInt(ir.I32Type, 3))
	hb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{quot}}

	entry := &ir.Func{Name: "_entry", Results: []*ir.Type{ir.I32Type}}
	eb := entry.NewBlock("entry")
	roAddr := eb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.I32Type))
	roAddr.AuxSymbol = "ro_k"
	roVal := eb.NewValue(ir.OpLoad, ir.I32Type, roAddr)

	rwAddr := eb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.I32Type))
	rwAddr.AuxSymbol = "rw_mul"
	rwVal := eb.NewValue(ir.OpLoad, ir.I32Type, rwAddr)

	bssAddr := eb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.I32Type))
	bssAddr.AuxSymbol = "bss_out"
	bssVal := eb.NewValue(ir.OpLoad, ir.I32Type, bssAddr)

	calcRes := eb.NewValue(ir.OpCall, ir.I32Type, roVal, rwVal)
	calcRes.AuxSymbol = "calc"
	total := eb.NewValue(ir.OpAdd, ir.I32Type, calcRes, bssVal)

	// Enable VDP display + VInt (Reg 0=0x04, Reg 1=0x74, Reg 12=0x81) via OpMMIOStore.
	vdpCtrl := eb.ConstInt(ir.U32Type, 0x00C00004)
	eb.NewValue(ir.OpMMIOStore, ir.VoidType, vdpCtrl, eb.ConstInt(ir.U16Type, 0x8004))
	eb.NewValue(ir.OpMMIOStore, ir.VoidType, vdpCtrl, eb.ConstInt(ir.U16Type, 0x8174))
	eb.NewValue(ir.OpMMIOStore, ir.VoidType, vdpCtrl, eb.ConstInt(ir.U16Type, 0x8C81))

	// Wait 2 VBlanks via OpWaitVBlank, then write result to bss_out and 0x00FF0200.
	eb.NewValue(ir.OpWaitVBlank, ir.VoidType)
	eb.NewValue(ir.OpWaitVBlank, ir.VoidType)
	eb.NewValue(ir.OpStore, ir.VoidType, bssAddr, total)
	outAddr := eb.ConstInt(ir.PtrType(ir.I32Type), 0x00FF0200)
	eb.NewValue(ir.OpStore, ir.VoidType, outAddr, total)
	eb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{total}}

	// (30000 * 9) / 3 + 0 = 90000 = 0x00015F90.
	roInit := make([]byte, 4)
	binary.BigEndian.PutUint32(roInit, 30000)
	rwInit := make([]byte, 4)
	binary.BigEndian.PutUint32(rwInit, 9)

	unit := &ir.CPUUnit{
		Name:  "main68k",
		Arch:  ir.ArchM68k,
		Entry: entry,
		Funcs: []*ir.Func{entry, helper},
		Rodata: []*ir.Global{
			{Name: "ro_k", Type: ir.I32Type, ReadOnly: true, InitData: roInit},
		},
		Globals: []*ir.Global{
			{Name: "rw_mul", Type: ir.I32Type, InitData: rwInit},
			{Name: "bss_out", Type: ir.I32Type, InitData: make([]byte, 4)},
		},
	}

	cu, err := m68k.CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}
	romBytes, err := BuildMegaDriveROM(MegaDriveConfig{
		DomesticTitle: "CHIBITEN IR BOOT",
		Unit:          cu,
	})
	if err != nil {
		t.Fatalf("BuildMegaDriveROM failed: %v", err)
	}

	romPath := filepath.Join(t.TempDir(), "ir_boot.md")
	if err := os.WriteFile(romPath, romBytes, 0o644); err != nil {
		t.Fatalf("write temp ROM failed: %v", err)
	}
	haltSeq := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00}
	haltOff := bytes.Index(romBytes[0x200:], haltSeq)
	if haltOff < 0 {
		t.Fatalf("could not locate halt sequence in boot stub")
	}
	haltPC := 0x200 + haltOff

	cmd := exec.Command(blastemPath, "-b", "10", "-D", romPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe failed: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe failed: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start blastem failed: %v", err)
	}

	rd := bufio.NewReader(stdout)
	sendAndWait := func(pkt string) string {
		t.Helper()
		if _, err := io.WriteString(stdin, rspPacket(pkt)); err != nil {
			t.Fatalf("write %q failed: %v", pkt, err)
		}
		reply, err := readRSPPacket(rd, 5*time.Second)
		if err != nil {
			t.Fatalf("read reply for %q failed: %v (stderr: %s)", pkt, err, stderr.String())
		}
		return reply
	}

	if rep := sendAndWait(fmt.Sprintf("Z0,%x,2", haltPC)); rep != "OK" {
		t.Fatalf("Z0 reply = %q, want OK", rep)
	}
	if rep := sendAndWait("c"); !strings.HasPrefix(rep, "S") && !strings.HasPrefix(rep, "T") {
		t.Fatalf("continue reply = %q, want S/T stop", rep)
	}
	vblankHex := sendAndWait("mff0000,4")
	outHex := sendAndWait("mff0200,4")
	_, _ = io.WriteString(stdin, rspPacket("k"))
	_ = stdin.Close()
	_ = cmd.Wait()

	if strings.ToLower(outHex) != "00015f90" {
		t.Fatalf("WRAM 0xFF0200 = %q, want 00015f90 (90000)", outHex)
	}
	if vblankHex < "00000002" {
		t.Fatalf("vblank_count = %q, want >= 00000002", vblankHex)
	}
}

func TestMegaDriveZ80YM2612AndDMAInBlastEm(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping BlastEm emulator verification in -short mode")
	}
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		t.Fatalf("blastem binary not found on PATH: %v", err)
	}

	// Build raw 68000 machine program testing Z80 bus request + YM2612 write at 0xA04000..0xA04003
	// AND 68k->VRAM DMA copy from ROM .rodata into VRAM, reading VRAM back to WRAM 0x00FF0200..0x00FF0204
	// and waiting 2 VBlanks cleanly.
	em := m68k.NewEmitter()
	// 1. Minimal VDP setup: Reg 1 = 0x74 (display+VBlank+DMA+Mode5), Reg 15 = 2 (auto-inc 2).
	_ = em.Move(m68k.SizeW, m68k.Imm(0x8174), m68k.AbsL(0x00C00004))
	_ = em.Move(m68k.SizeW, m68k.Imm(0x8F02), m68k.AbsL(0x00C00004))

	// 2. Z80 bus request and bounded wait for bus grant, then write YM2612 reg 0x22 = 0x00 & 0xB4 = 0xC0.
	_ = em.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.AbsL(0x00A11100))
	_ = em.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.AbsL(0x00A11200))
	z80Wait := em.NewLabel()
	z80Ready := em.NewLabel()
	_ = em.Move(m68k.SizeW, m68k.Imm(4095), m68k.Dn(m68k.D1))
	_ = em.Bind(z80Wait)
	_ = em.Move(m68k.SizeW, m68k.AbsL(0x00A11100), m68k.Dn(m68k.D0))
	_ = em.AndI(m68k.SizeW, 0x0100, m68k.Dn(m68k.D0))
	_ = em.BccS(m68k.CondEQ, z80Ready)
	_ = em.DBcc(m68k.CondRA, m68k.D1, z80Wait)
	// Timeout marker in D7 = 0xDEAD
	_ = em.Move(m68k.SizeL, m68k.Imm(0x0000DEAD), m68k.AbsL(0x00FF0208))
	doneFail := em.NewLabel()
	_ = em.BraW(doneFail)

	_ = em.Bind(z80Ready)
	ymWait1 := em.NewLabel()
	_ = em.Bind(ymWait1)
	_ = em.BtstImm(7, m68k.AbsL(0x00A04000))
	_ = em.BccS(m68k.CondNE, ymWait1)
	_ = em.Move(m68k.SizeB, m68k.Imm(0x22), m68k.AbsL(0x00A04000))
	_ = em.Nop()
	ymWait2 := em.NewLabel()
	_ = em.Bind(ymWait2)
	_ = em.BtstImm(7, m68k.AbsL(0x00A04000))
	_ = em.BccS(m68k.CondNE, ymWait2)
	_ = em.Move(m68k.SizeB, m68k.Imm(0x00), m68k.AbsL(0x00A04001))
	_ = em.Move(m68k.SizeW, m68k.Imm(0x0000), m68k.AbsL(0x00A11100))

	// 3. 68k -> VRAM DMA transfer of 2 words (4 bytes) from pc-rel rodata pattern to VRAM addr 0x0020.
	// Note: 68k DMA src address is shifted right by 1 word, placed at rodata pattern after RTS via LEA (label, PC).
	roLbl := em.NewLabel()
	_ = em.LeaPC(roLbl, m68k.A0)
	_ = em.Move(m68k.SizeL, m68k.An(m68k.A0), m68k.Dn(m68k.D0))
	_ = em.LsrImm(m68k.SizeL, 1, m68k.D0)
	// Length = 2 words: Reg 19 = 0x02, Reg 20 = 0x00.
	_ = em.Move(m68k.SizeW, m68k.Imm(0x9302), m68k.AbsL(0x00C00004))
	_ = em.Move(m68k.SizeW, m68k.Imm(0x9400), m68k.AbsL(0x00C00004))
	// Source low/mid/high: Reg 21, 22, 23
	_ = em.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = em.AndI(m68k.SizeW, 0x00FF, m68k.Dn(m68k.D1))
	_ = em.OrI(m68k.SizeW, 0x9500, m68k.Dn(m68k.D1))
	_ = em.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(0x00C00004))
	_ = em.LsrImm(m68k.SizeL, 8, m68k.D0)
	_ = em.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1))
	_ = em.AndI(m68k.SizeW, 0x00FF, m68k.Dn(m68k.D1))
	_ = em.OrI(m68k.SizeW, 0x9600, m68k.Dn(m68k.D1))
	_ = em.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(0x00C00004))
	_ = em.LsrImm(m68k.SizeL, 8, m68k.D0)
	_ = em.AndI(m68k.SizeW, 0x007F, m68k.Dn(m68k.D0))
	_ = em.OrI(m68k.SizeW, 0x9700, m68k.Dn(m68k.D0))
	_ = em.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(0x00C00004))
	// Trigger DMA to VRAM 0x0020 via RAM long trigger (first word 0x4020, second word 0x0080).
	_ = em.Move(m68k.SizeW, m68k.Imm(0x4020), m68k.AbsL(0x00C00004))
	_ = em.Move(m68k.SizeW, m68k.Imm(0x0080), m68k.AbsL(0x00FF0210))
	_ = em.Move(m68k.SizeW, m68k.AbsL(0x00FF0210), m68k.AbsL(0x00C00004))

	dmaWait := em.NewLabel()
	_ = em.Bind(dmaWait)
	_ = em.Move(m68k.SizeW, m68k.AbsL(0x00C00004), m68k.Dn(m68k.D0))
	_ = em.AndI(m68k.SizeW, 0x0002, m68k.Dn(m68k.D0))
	_ = em.BccS(m68k.CondNE, dmaWait)

	// 4. Read back VRAM 0x0020 into WRAM 0x00FF0200 (VRAM read command = 0x00200000).
	_ = em.Move(m68k.SizeL, m68k.Imm(0x00200000), m68k.AbsL(0x00C00004))
	_ = em.Move(m68k.SizeW, m68k.AbsL(0x00C00000), m68k.AbsL(0x00FF0200))
	_ = em.Move(m68k.SizeW, m68k.AbsL(0x00C00000), m68k.AbsL(0x00FF0202))
	_ = em.Move(m68k.SizeL, m68k.Imm(0xCAFEBABE), m68k.AbsL(0x00FF0208))

	// 5. Wait until vblank_count >= 2 then return to bootStub haltLoop.
	vblWait := em.NewLabel()
	_ = em.Bind(vblWait)
	_ = em.CmpI(m68k.SizeL, 2, m68k.AbsL(MDVBlankCountAddr))
	_ = em.BccS(m68k.CondLT, vblWait)
	_ = em.Bind(doneFail)
	_ = em.Rts()
	_ = em.Bind(roLbl)
	_ = em.EmitLong(0x13579BDF)

	code, err := em.Bytes()
	if err != nil {
		t.Fatalf("emit test ROM: %v", err)
	}
	romBytes, err := BuildMegaDriveROM(MegaDriveConfig{
		DomesticTitle: "Z80 YM2612 DMA",
		Code:          code,
	})
	if err != nil {
		t.Fatalf("BuildMegaDriveROM: %v", err)
	}

	romPath := filepath.Join(t.TempDir(), "z80_ym_dma.bin")
	if err := os.WriteFile(romPath, romBytes, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	stopOffset := bytes.Index(romBytes[MDBootPC:0x400], []byte{0x4E, 0x72, 0x27, 0x00})
	if stopOffset < 0 {
		t.Fatalf("STOP #$2700 missing in bootStub")
	}
	haltPC := uint32(MDBootPC) + uint32(stopOffset)

	cmd := exec.Command(blastemPath, "-b", "40", "-D", romPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start blastem: %v", err)
	}
	rd := bufio.NewReader(stdout)
	sendAndWait := func(pkt string) string {
		t.Helper()
		if _, err := io.WriteString(stdin, rspPacket(pkt)); err != nil {
			t.Fatalf("write %q: %v", pkt, err)
		}
		rep, err := readRSPPacket(rd, 5*time.Second)
		if err != nil {
			t.Fatalf("read %q: %v", pkt, err)
		}
		return rep
	}

	if rep := sendAndWait(fmt.Sprintf("Z0,%x,2", haltPC)); rep != "OK" {
		t.Fatalf("Z0 reply = %q, want OK", rep)
	}
	if rep := sendAndWait("c"); !strings.HasPrefix(rep, "S") && !strings.HasPrefix(rep, "T") {
		t.Fatalf("continue reply = %q", rep)
	}
	vblHex := sendAndWait("mff0000,4")
	vramHex := sendAndWait("mff0200,4")
	sentinelHex := sendAndWait("mff0208,4")
	_, _ = io.WriteString(stdin, rspPacket("k"))
	_ = stdin.Close()
	_ = cmd.Wait()

	if strings.ToLower(sentinelHex) != "cafebabe" {
		t.Fatalf("Z80/YM2612 sentinel 0xFF0208 = %q, want cafebabe", sentinelHex)
	}
	if strings.ToLower(vramHex) != "13579bdf" {
		t.Fatalf("DMA VRAM readback 0xFF0200 = %q, want 13579bdf", vramHex)
	}
	if vblHex < "00000002" {
		t.Fatalf("vblank_count = %q, want >= 00000002", vblHex)
	}
}

func TestBuildMegaDriveROM4MBAnd256ByteAlignment(t *testing.T) {
	// 1. Verify 256-byte aligned .rodata placement inside linked Mega Drive ROM.
	em := m68k.NewEmitter()
	_ = em.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A0)
	_ = em.Rts()
	code, err := em.Bytes()
	if err != nil {
		t.Fatalf("emit error: %v", err)
	}
	cuAlign := &m68k.CompiledUnit{
		Code:        code,
		Rodata:      []byte{0xDE, 0xAD, 0xCA, 0xFE},
		RodataAlign: 256,
		EntrySymbol: "_entry",
		Symbols: map[string]m68k.SymbolDef{
			"_entry": {Name: "_entry", Section: m68k.SecCode, Offset: 0},
			"xgm":    {Name: "xgm", Section: m68k.SecRodata, Offset: 0},
		},
		Relocs: []m68k.Reloc{
			{Section: m68k.SecCode, Offset: 2, Target: "xgm"},
		},
	}
	romAligned, err := BuildMegaDriveROM(MegaDriveConfig{Unit: cuAlign})
	if err != nil {
		t.Fatalf("BuildMegaDriveROM aligned failed: %v", err)
	}
	haltSeq := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00}
	haltIdx := bytes.Index(romAligned[0x200:], haltSeq)
	jsrIdx := 0x200 + haltIdx - 6
	codeOff := int(binary.BigEndian.Uint32(romAligned[jsrIdx+2 : jsrIdx+6]))
	xgmAddr := binary.BigEndian.Uint32(romAligned[codeOff+2 : codeOff+6])
	if xgmAddr%256 != 0 {
		t.Fatalf("expected xgmAddr 0x%08X to be 256-byte aligned", xgmAddr)
	}
	if !bytes.Equal(romAligned[xgmAddr:xgmAddr+4], []byte{0xDE, 0xAD, 0xCA, 0xFE}) {
		t.Fatalf("aligned .rodata payload mismatch at 0x%08X: % X", xgmAddr, romAligned[xgmAddr:xgmAddr+4])
	}

	// 2. Verify full 4 MB cartridge build succeeds cleanly and rejects > 4 MB.
	bigRodata := make([]byte, 4*1024*1024-64*1024)
	bigRodata[len(bigRodata)-1] = 0x5A
	rom4MB, err := BuildMegaDriveROM(MegaDriveConfig{
		DomesticTitle: "4MB CARTRIDGE",
		Code:          []byte{0x4E, 0x75},
		Rodata:        bigRodata,
	})
	if err != nil {
		t.Fatalf("4 MB BuildMegaDriveROM failed: %v", err)
	}
	if len(rom4MB) != MDROMMaxBytes {
		t.Fatalf("4 MB ROM len = %d, want %d", len(rom4MB), MDROMMaxBytes)
	}
	if gotEnd := binary.BigEndian.Uint32(rom4MB[0x1A4:0x1A8]); gotEnd != uint32(MDROMMaxBytes-1) {
		t.Fatalf("ROM end header = 0x%08X, want 0x%08X", gotEnd, MDROMMaxBytes-1)
	}
	if hdrSum, calcSum := binary.BigEndian.Uint16(rom4MB[0x18E:0x190]), ComputeChecksum(rom4MB); hdrSum != calcSum {
		t.Fatalf("4 MB checksum mismatch: header=0x%04X calc=0x%04X", hdrSum, calcSum)
	}

	tooBig := make([]byte, MDROMMaxBytes)
	if _, err := BuildMegaDriveROM(MegaDriveConfig{Code: []byte{0x4E, 0x75}, Rodata: tooBig}); err == nil {
		t.Fatal("expected error when ROM exceeds 4 MB")
	}
}

func TestBuildMegaDriveROMSSF2(t *testing.T) {
	// 1. Standard <= 4 MB build without SSF2 flags stays "SEGA MEGA DRIVE " and 64 KB aligned.
	stdROM, err := BuildMegaDriveROM(MegaDriveConfig{
		DomesticTitle: "STD 64K",
		Code:          []byte{0x4E, 0x75},
	})
	if err != nil {
		t.Fatalf("standard ROM failed: %v", err)
	}
	if len(stdROM) != MDROMAlign {
		t.Fatalf("standard ROM len = %d, want %d", len(stdROM), MDROMAlign)
	}
	if got := string(stdROM[0x100:0x110]); got != "SEGA MEGA DRIVE " {
		t.Fatalf("standard console name = %q", got)
	}

	// 2. EnableSSF2 with small payload pads to 512 KB bank boundary and sets SSF header.
	ssfEmptyROM, err := BuildMegaDriveROM(MegaDriveConfig{
		DomesticTitle: "SSF2 EMPTY",
		EnableSSF2:    true,
		Code:          []byte{0x4E, 0x75},
	})
	if err != nil {
		t.Fatalf("EnableSSF2 ROM failed: %v", err)
	}
	if len(ssfEmptyROM) != MDSSF2BankSize {
		t.Fatalf("EnableSSF2 ROM len = %d, want %d", len(ssfEmptyROM), MDSSF2BankSize)
	}
	if got := string(ssfEmptyROM[0x100:0x110]); got != "SEGA SSF        " {
		t.Fatalf("EnableSSF2 console name = %q", got)
	}
	if hdrSum, calcSum := binary.BigEndian.Uint16(ssfEmptyROM[0x18E:0x190]), ComputeChecksum(ssfEmptyROM); hdrSum != calcSum {
		t.Fatalf("EnableSSF2 checksum mismatch: header=0x%04X calc=0x%04X", hdrSum, calcSum)
	}

	// 3. BankedData is placed at 512 KB bank boundary and total ROM is padded to 512 KB.
	banked := make([]byte, 600*1024)
	banked[0] = 0xAA
	banked[1] = 0x55
	banked[len(banked)-1] = 0xEF
	ssfBankedROM, err := BuildMegaDriveROM(MegaDriveConfig{
		DomesticTitle: "SSF2 BANKED",
		Code:          []byte{0x4E, 0x75},
		BankedData:    banked,
	})
	if err != nil {
		t.Fatalf("BankedData ROM failed: %v", err)
	}
	wantLen := 3 * MDSSF2BankSize // 512 KB base + 600 KB banked -> 1536 KB
	if len(ssfBankedROM) != wantLen {
		t.Fatalf("BankedData ROM len = %d, want %d", len(ssfBankedROM), wantLen)
	}
	if got := string(ssfBankedROM[0x100:0x110]); got != "SEGA SSF        " {
		t.Fatalf("BankedData console name = %q", got)
	}
	if ssfBankedROM[MDSSF2BankSize] != 0xAA || ssfBankedROM[MDSSF2BankSize+1] != 0x55 ||
		ssfBankedROM[MDSSF2BankSize+len(banked)-1] != 0xEF {
		t.Fatalf("BankedData payload mismatch at 512 KB boundary")
	}
	if gotEnd := binary.BigEndian.Uint32(ssfBankedROM[0x1A4:0x1A8]); gotEnd != uint32(wantLen-1) {
		t.Fatalf("SSF2 ROM end header = 0x%08X, want 0x%08X", gotEnd, wantLen-1)
	}
	if hdrSum, calcSum := binary.BigEndian.Uint16(ssfBankedROM[0x18E:0x190]), ComputeChecksum(ssfBankedROM); hdrSum != calcSum {
		t.Fatalf("SSF2 banked checksum mismatch: header=0x%04X calc=0x%04X", hdrSum, calcSum)
	}

	// 4. Base + BankedData exceeding 32 MB must fail fast.
	tooBigBanked := make([]byte, MDSSF2MaxBytes)
	if _, err := BuildMegaDriveROM(MegaDriveConfig{Code: []byte{0x4E, 0x75}, BankedData: tooBigBanked}); err == nil {
		t.Fatal("expected error when SSF2 BankedData pushes ROM over 32 MB")
	}
}

func TestMegaDriveHBlankSplitInBlastEm(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping BlastEm emulator verification in -short mode")
	}
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		t.Fatalf("blastem is required on PATH: %v", err)
	}

	// Build a real ir.CPUUnit with HBlankSymbol set to "hblank_isr":
	// - hblank_isr increments WRAM 0x00FF0200 and writes alternating CRAM color 0
	//   (0x00E0 green / 0x0E00 blue) via VDP control/data ports.
	// - _entry configures VDP Reg 0 = 0x14 (HInt enable), Reg 1 = 0x74 (Display+VInt),
	//   Reg 10 = 0x0F (HInt every 16 lines), Reg 12 = 0x81 (H40), waits 2 VBlanks,
	//   disables HInt (Reg 0 = 0x04), records sentinel 0xCAFEBABE at 0x00FF0204, and returns.
	hblankFn := &ir.Func{Name: "hblank_isr"}
	hb := hblankFn.NewBlock("entry")
	cntPtr := hb.ConstInt(ir.PtrType(ir.U32Type), 0x00FF0200)
	curCnt := hb.NewValue(ir.OpLoad, ir.U32Type, cntPtr)
	nextCnt := hb.NewValue(ir.OpAdd, ir.U32Type, curCnt, hb.ConstInt(ir.U32Type, 1))
	hb.NewValue(ir.OpStore, ir.VoidType, cntPtr, nextCnt)
	// Toggle CRAM color 0 on every HBlank: (nextCnt & 1) == 0 ? 0x00E0 : 0x0E00.
	bit0 := hb.NewValue(ir.OpAnd, ir.U32Type, nextCnt, hb.ConstInt(ir.U32Type, 1))
	isEven := hb.NewValue(ir.OpCmp, ir.BoolType, bit0, hb.ConstInt(ir.U32Type, 0))
	isEven.AuxCond = ir.CondEQ
	evenB := hblankFn.NewBlock("even")
	oddB := hblankFn.NewBlock("odd")
	doneB := hblankFn.NewBlock("done")
	hb.Term = ir.Terminator{Kind: ir.TermIf, Cond: isEven, Then: evenB, Else: oddB}

	vdpCtrlAddr := evenB.ConstInt(ir.U32Type, 0x00C00004)
	vdpDataAddr := evenB.ConstInt(ir.U32Type, 0x00C00000)
	evenB.NewValue(ir.OpMMIOStore, ir.VoidType, vdpCtrlAddr, evenB.ConstInt(ir.U32Type, 0xC0000000))
	evenB.NewValue(ir.OpMMIOStore, ir.VoidType, vdpDataAddr, evenB.ConstInt(ir.U16Type, 0x00E0))
	evenB.Term = ir.Terminator{Kind: ir.TermJump, Target: doneB}

	vdpCtrlOdd := oddB.ConstInt(ir.U32Type, 0x00C00004)
	vdpDataOdd := oddB.ConstInt(ir.U32Type, 0x00C00000)
	oddB.NewValue(ir.OpMMIOStore, ir.VoidType, vdpCtrlOdd, oddB.ConstInt(ir.U32Type, 0xC0000000))
	oddB.NewValue(ir.OpMMIOStore, ir.VoidType, vdpDataOdd, oddB.ConstInt(ir.U16Type, 0x0E00))
	oddB.Term = ir.Terminator{Kind: ir.TermJump, Target: doneB}

	doneB.Term = ir.Terminator{Kind: ir.TermRet}

	entry := &ir.Func{Name: "_entry"}
	eb := entry.NewBlock("entry")
	vdpCtrl := eb.ConstInt(ir.U32Type, 0x00C00004)
	eb.NewValue(ir.OpMMIOStore, ir.VoidType, vdpCtrl, eb.ConstInt(ir.U16Type, 0x8014)) // Reg 0 = 0x14 (HInt on)
	eb.NewValue(ir.OpMMIOStore, ir.VoidType, vdpCtrl, eb.ConstInt(ir.U16Type, 0x8174)) // Reg 1 = 0x74 (Display+VInt)
	eb.NewValue(ir.OpMMIOStore, ir.VoidType, vdpCtrl, eb.ConstInt(ir.U16Type, 0x8A0F)) // Reg 10 = 15 (HInt every 16 lines)
	eb.NewValue(ir.OpMMIOStore, ir.VoidType, vdpCtrl, eb.ConstInt(ir.U16Type, 0x8C81)) // Reg 12 = 0x81 (H40)
	eb.NewValue(ir.OpWaitVBlank, ir.VoidType)
	eb.NewValue(ir.OpWaitVBlank, ir.VoidType)
	eb.NewValue(ir.OpMMIOStore, ir.VoidType, vdpCtrl, eb.ConstInt(ir.U16Type, 0x8004)) // Reg 0 = 0x04 (HInt off)
	eb.NewValue(ir.OpStore, ir.VoidType, eb.ConstInt(ir.PtrType(ir.U32Type), 0x00FF0204), eb.ConstInt(ir.U32Type, 0xCAFEBABE))
	eb.Term = ir.Terminator{Kind: ir.TermRet}

	cu, err := m68k.CompileUnit(&ir.CPUUnit{
		Name:         "main68k",
		Arch:         ir.ArchM68k,
		Entry:        entry,
		Funcs:        []*ir.Func{entry, hblankFn},
		HBlankSymbol: "hblank_isr",
	})
	if err != nil {
		t.Fatalf("CompileUnit failed: %v", err)
	}
	romBytes, err := BuildMegaDriveROM(MegaDriveConfig{
		DomesticTitle: "HBLANK SPLIT TEST",
		Unit:          cu,
	})
	if err != nil {
		t.Fatalf("BuildMegaDriveROM failed: %v", err)
	}

	// Verify vector 0x70 points to trampoline (MOVEM.L D0-D1/A0-A1,-(SP) = 0x48E7 0xC0C0; JSR = 0x4EB9 ...).
	hblankVec := binary.BigEndian.Uint32(romBytes[0x70:0x74])
	if got := binary.BigEndian.Uint16(romBytes[hblankVec : hblankVec+2]); got != 0x48E7 {
		t.Fatalf("HBlank trampoline opcode = 0x%04X, want 0x48E7 (MOVEM.L)", got)
	}

	romPath := filepath.Join(t.TempDir(), "hblank_split.md")
	if err := os.WriteFile(romPath, romBytes, 0o644); err != nil {
		t.Fatalf("write temp ROM: %v", err)
	}
	haltSeq := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00}
	haltOff := bytes.Index(romBytes[0x200:], haltSeq)
	if haltOff < 0 {
		t.Fatalf("could not locate halt sequence in boot stub")
	}
	haltPC := 0x200 + haltOff

	cmd := exec.Command(blastemPath, "-b", "20", "-D", romPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start blastem: %v", err)
	}

	rd := bufio.NewReader(stdout)
	sendAndWait := func(pkt string) string {
		t.Helper()
		if _, err := io.WriteString(stdin, rspPacket(pkt)); err != nil {
			t.Fatalf("write %q: %v", pkt, err)
		}
		rep, err := readRSPPacket(rd, 5*time.Second)
		if err != nil {
			t.Fatalf("read %q: %v (stderr: %s)", pkt, err, stderr.String())
		}
		return rep
	}

	if rep := sendAndWait(fmt.Sprintf("Z0,%x,2", haltPC)); rep != "OK" {
		t.Fatalf("Z0 reply = %q, want OK", rep)
	}
	if rep := sendAndWait("c"); !strings.HasPrefix(rep, "S") && !strings.HasPrefix(rep, "T") {
		t.Fatalf("continue reply = %q", rep)
	}
	vblankHex := sendAndWait("mff0000,4")
	hblankHex := sendAndWait("mff0200,4")
	sentinelHex := sendAndWait("mff0204,4")
	_, _ = io.WriteString(stdin, rspPacket("k"))
	_ = stdin.Close()
	_ = cmd.Wait()

	if strings.ToLower(sentinelHex) != "cafebabe" {
		t.Fatalf("WRAM 0xFF0204 = %q, want cafebabe", sentinelHex)
	}
	var hbCount uint32
	if _, err := fmt.Sscanf(hblankHex, "%x", &hbCount); err != nil || hbCount < 10 {
		t.Fatalf("HBlank count at 0xFF0200 = %q (%d), want >= 10", hblankHex, hbCount)
	}
	t.Logf("BlastEm HBlank split verified: vblank_count=0x%s hblank_count=%d (0x%s) sentinel=%s", vblankHex, hbCount, hblankHex, sentinelHex)
}
