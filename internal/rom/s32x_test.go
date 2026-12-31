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
	"github.com/danicat/chibiten/internal/arch/sh2"
	"github.com/danicat/chibiten/internal/ir"
)

func TestBuild32XROMMinimal(t *testing.T) {
	res, err := Build32XROMDetailed(S32XConfig{
		Title:  "CHIBITEN 32X TEST",
		Serial: "GM 00003200-01",
		Region: "JUE",
	})
	if err != nil {
		t.Fatalf("Build32XROMDetailed: %v", err)
	}
	romBytes := res.ROM

	if len(romBytes) < MDROMAlign || len(romBytes)%MDROMAlign != 0 {
		t.Fatalf("ROM length %d is not 64 KB aligned", len(romBytes))
	}

	// 1. 68000 vector table at 0x000000..0x0000FF routed through $880000.
	if got := binary.BigEndian.Uint32(romBytes[0:4]); got != MDInitialSSP {
		t.Fatalf("initial SSP = 0x%08X, want 0x%08X", got, MDInitialSSP)
	}
	if got := binary.BigEndian.Uint32(romBytes[4:8]); got != S32XBootStubOffset {
		t.Fatalf("initial PC = 0x%08X, want 0x%08X", got, S32XBootStubOffset)
	}
	vblankVec := binary.BigEndian.Uint32(romBytes[mdVecVBlankIndex*4 : mdVecVBlankIndex*4+4])
	if vblankVec < S32XROMWindow68k+S32XBootStubOffset || vblankVec >= S32XROMWindow68k+S32XMarsHeaderOffset {
		t.Fatalf("VBlank vector = 0x%08X, want within $880200..$8803BF", vblankVec)
	}

	// 2. Standard SEGA 32X header at 0x000100..0x0001FF.
	if got := string(romBytes[0x0100:0x0110]); got != "SEGA 32X        " {
		t.Fatalf("console name = %q, want %q", got, "SEGA 32X        ")
	}
	if got := strings.TrimRight(string(romBytes[0x0120:0x0150]), " "); got != "CHIBITEN 32X TEST" {
		t.Fatalf("domestic title = %q, want %q", got, "CHIBITEN 32X TEST")
	}
	if got := binary.BigEndian.Uint32(romBytes[0x01A4:0x01A8]); got != uint32(len(romBytes)-1) {
		t.Fatalf("header ROM end = 0x%08X, want 0x%08X", got, len(romBytes)-1)
	}

	// 3. 16-bit ROM checksum at 0x00018E matches ComputeChecksum.
	gotSum := binary.BigEndian.Uint16(romBytes[0x018E:0x0190])
	wantSum := ComputeChecksum(romBytes)
	if gotSum != wantSum || gotSum != res.Checksum {
		t.Fatalf("checksum at 0x018E = 0x%04X (res 0x%04X), computed = 0x%04X", gotSum, res.Checksum, wantSum)
	}

	// 4. MARS Boot Header at 0x0003C0..0x0003FF.
	mars := romBytes[S32XMarsHeaderOffset : S32XMarsHeaderOffset+S32XMarsHeaderSize]
	if got := strings.TrimRight(string(mars[0x00:0x10]), " "); got != "CHIBITEN 32X TES" {
		t.Fatalf("MARS module name = %q, want %q", got, "CHIBITEN 32X TES")
	}
	masterPC := binary.BigEndian.Uint32(mars[0x20:0x24])
	slavePC := binary.BigEndian.Uint32(mars[0x24:0x28])
	masterVBR := binary.BigEndian.Uint32(mars[0x28:0x2C])
	slaveVBR := binary.BigEndian.Uint32(mars[0x2C:0x30])

	if masterPC != res.MasterPC || masterPC < sh2.UncachedROMBase+S32XPayloadOffset || masterPC&0xFF000000 != sh2.UncachedROMBase {
		t.Fatalf("MARS Master PC = 0x%08X (res 0x%08X), want uncached 0x22xxxxxx >= 0x%08X", masterPC, res.MasterPC, sh2.UncachedROMBase+S32XPayloadOffset)
	}
	if slavePC != res.SlavePC || slavePC <= masterPC || slavePC&0xFF000000 != sh2.UncachedROMBase {
		t.Fatalf("MARS Slave PC = 0x%08X (res 0x%08X), want uncached 0x22xxxxxx > Master PC 0x%08X", slavePC, res.SlavePC, masterPC)
	}
	if masterVBR != res.MasterVBR || slaveVBR != res.SlaveVBR || masterVBR == slaveVBR {
		t.Fatalf("unexpected VBRs: master=0x%08X slave=0x%08X", masterVBR, slaveVBR)
	}

	// 4b. Verify 68000 boot stub asserts FM=1 (0x8003 -> 0x00A15100) before
	// clearing COMM0..3 (0x00A15120).
	bootStub := romBytes[S32XBootStubOffset:S32XMarsHeaderOffset]
	setFMInsn := []byte{0x33, 0xFC, 0x80, 0x03, 0x00, 0xA1, 0x51, 0x00}
	clrComm0Insn := []byte{0x42, 0xB9, 0x00, 0xA1, 0x51, 0x20}
	fmIdx := bytes.Index(bootStub, setFMInsn)
	clrIdx := bytes.Index(bootStub, clrComm0Insn)
	if fmIdx < 0 || clrIdx < 0 || fmIdx >= clrIdx {
		t.Fatalf("expected 68K boot stub to write FM=1 (0x8003) before clearing COMM0..3 (fmIdx=%d, clrIdx=%d)", fmIdx, clrIdx)
	}

	// 5. Verify Master/Slave SH-2 vector tables point to their boot stubs and disjoint stacks.
	mVBROff := masterVBR - sh2.CachedROMBase
	sVBROff := slaveVBR - sh2.CachedROMBase
	if got := binary.BigEndian.Uint32(romBytes[mVBROff : mVBROff+4]); got != masterPC {
		t.Fatalf("Master VBR[0] PC = 0x%08X, want 0x%08X", got, masterPC)
	}
	if got := binary.BigEndian.Uint32(romBytes[sVBROff : sVBROff+4]); got != slavePC {
		t.Fatalf("Slave VBR[0] PC = 0x%08X, want 0x%08X", got, slavePC)
	}
	mSP := binary.BigEndian.Uint32(romBytes[mVBROff+4 : mVBROff+8])
	sSP := binary.BigEndian.Uint32(romBytes[sVBROff+4 : sVBROff+8])
	if mSP == sSP || mSP < sh2.CachedSDRAMBase || sSP > sh2.CachedSDRAMBase+sh2.SDRAMSize {
		t.Fatalf("invalid SH-2 stacks: master=0x%08X slave=0x%08X", mSP, sSP)
	}
}

func TestBuild32XROMWithDataBSSAndUnits(t *testing.T) {
	// Main-68K unit with .data and .bss.
	e68 := m68k.NewEmitter()
	if err := e68.Rts(); err != nil {
		t.Fatalf("emit 68k rts: %v", err)
	}
	code68, err := e68.Bytes()
	if err != nil {
		t.Fatalf("encode 68k: %v", err)
	}
	mainCU := &m68k.CompiledUnit{
		Code:    code68,
		Data:    []byte{0x12, 0x34, 0x56, 0x78},
		BSSSize: 16,
	}

	// Master and Slave SH-2 units with .data and .bss.
	makeSH2 := func(core ir.Arch, data []byte, bss uint32) *sh2.CompiledUnit {
		e := sh2.NewEmitter()
		e.EmitRTS()
		code, _, _, err := e.Finalize(sh2.SecCode)
		if err != nil {
			t.Fatalf("finalize %s: %v", core, err)
		}
		return &sh2.CompiledUnit{
			Core:   core,
			Code:   code,
			Data:   data,
			BSSLen: bss,
		}
	}

	res, err := Build32XROMDetailed(S32XConfig{
		Title:         "DUAL SH2 DATA",
		Main68kUnit:   mainCU,
		MasterSH2Unit: makeSH2(ir.ArchSH2Master, []byte{0xAA, 0xBB, 0xCC, 0xDD}, 32),
		SlaveSH2Unit:  makeSH2(ir.ArchSH2Slave, []byte{0x11, 0x22, 0x33, 0x44}, 64),
		SharedSize:    64,
		SharedSymbols: map[string]uint32{"mailbox": 0},
	})
	if err != nil {
		t.Fatalf("Build32XROMDetailed: %v", err)
	}

	if res.SH2.SharedBase&0xFF000000 != sh2.UncachedSDRAMBase {
		t.Fatalf("SharedBase = 0x%08X, want uncached 0x26xxxxxx", res.SH2.SharedBase)
	}
	if res.SH2.Master.SDRAMDataBase == res.SH2.Slave.SDRAMDataBase {
		t.Fatalf("Master and Slave SDRAM .data bases collide at 0x%08X", res.SH2.Master.SDRAMDataBase)
	}
	if got := binary.BigEndian.Uint16(res.ROM[0x018E:0x0190]); got != ComputeChecksum(res.ROM) {
		t.Fatalf("checksum mismatch: header 0x%04X != computed 0x%04X", got, ComputeChecksum(res.ROM))
	}
}
