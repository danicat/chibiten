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
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/arch/sh2"
	"github.com/danicat/chibiten/internal/ir"
)

func TestBuild32XCDSH2BinaryAndOverflow(t *testing.T) {
	res, err := Build32XCDSH2Binary(S32XCDSH2Config{
		SharedSize: 4 * 1024,
	})
	if err != nil {
		t.Fatalf("Build32XCDSH2Binary: %v", err)
	}
	masterPC, slavePC, masterVBR, slaveVBR, payloadLen, err := Parse32XCDSH2Header(res.SH2Bin)
	if err != nil {
		t.Fatalf("Parse32XCDSH2Header: %v", err)
	}
	if masterPC != res.MasterPC || slavePC != res.SlavePC || masterVBR != res.MasterVBR || slaveVBR != res.SlaveVBR {
		t.Fatalf("header PC/VBR mismatch: got (%X,%X,%X,%X) want (%X,%X,%X,%X)",
			masterPC, slavePC, masterVBR, slaveVBR, res.MasterPC, res.SlavePC, res.MasterVBR, res.SlaveVBR)
	}
	if payloadLen != uint32(len(res.SH2Bin)) {
		t.Fatalf("payloadLen = %d, want %d", payloadLen, len(res.SH2Bin))
	}
	if payloadLen > S32XCDStage1SDRAMOff {
		t.Fatalf("payloadLen = 0x%X > Stage-1 boundary 0x%X", payloadLen, S32XCDStage1SDRAMOff)
	}
	if sharedPhysOff := res.SH2.SharedBase - sh2.UncachedSDRAMBase; payloadLen > sharedPhysOff {
		t.Fatalf("payloadLen = 0x%X overlaps SharedBase offset 0x%X", payloadLen, sharedPhysOff)
	}
	if res.TotalSDRAMBytes > sh2.SDRAMSize {
		t.Fatalf("TotalSDRAMBytes = %d > 256 KB", res.TotalSDRAMBytes)
	}

	// Regression 1: payloadEndOff > 0x3FC00 must fail so Stage-1 at 0x2603FC00
	// cannot overwrite itself during DREQ boot.
	_, err = Build32XCDSH2Binary(S32XCDSH2Config{
		MasterSH2Unit: &sh2.CompiledUnit{
			Core:   ir.ArchSH2Master,
			Code:   []byte{0x00, 0x0B, 0x00, 0x09},
			BSSLen: 247 * 1024, // LinkDual succeeds (< 256 KB), but payloadEndOff exceeds 0x3FC00
		},
	})
	if err == nil || !strings.Contains(err.Error(), "Stage-1 DREQ loader boundary") {
		t.Fatalf("expected Stage-1 boundary error for payload > 0x3FC00, got: %v", err)
	}

	// Regression 2: stubs/VBRs must never overlap sh2Linked.SharedBase when SharedSize > 0.
	// With SharedSize = 8 KB (sharedPhysOff = 0x3E000), Master+Slave fit below 0x3E000
	// with only ~512 B to spare, so stubs + 2x512 B VBR tables would overlap SharedBase.
	_, err = Build32XCDSH2Binary(S32XCDSH2Config{
		MasterSH2Unit: &sh2.CompiledUnit{
			Core:   ir.ArchSH2Master,
			Code:   []byte{0x00, 0x0B, 0x00, 0x09},
			BSSLen: 239 * 1024,
		},
		SharedSize: 8 * 1024,
	})
	if err == nil || !strings.Contains(err.Error(), "overlapping shared SDRAM") {
		t.Fatalf("expected shared SDRAM overlap error, got: %v", err)
	}

	// Regression 3: SH2.BIN >= 128 KB builds cleanly while staying below 0x3FC00.
	bigRes, err := Build32XCDSH2Binary(S32XCDSH2Config{
		MasterSH2Unit: &sh2.CompiledUnit{
			Core:   ir.ArchSH2Master,
			Code:   []byte{0x00, 0x0B, 0x00, 0x09},
			BSSLen: 140 * 1024,
		},
	})
	if err != nil {
		t.Fatalf("Build32XCDSH2Binary (>=128 KB): %v", err)
	}
	if uint32(len(bigRes.SH2Bin)) < 128*1024 || uint32(len(bigRes.SH2Bin)) > S32XCDStage1SDRAMOff {
		t.Fatalf("big SH2.BIN len = %d, want in [131072, %d]", len(bigRes.SH2Bin), S32XCDStage1SDRAMOff)
	}
}

func TestBuildSegaCDISOWithSH2Bin(t *testing.T) {
	sh2Res, err := Build32XCDSH2Binary(S32XCDSH2Config{})
	if err != nil {
		t.Fatalf("Build32XCDSH2Binary: %v", err)
	}
	iso, err := BuildSegaCDISO(SegaCDConfig{
		Title:       "CHIBITEN 32XCD",
		Region:      "U",
		MainProgram: []byte{0x4E, 0x71, 0x4E, 0x75},
		SH2Bin:      sh2Res.SH2Bin,
		Is32XCD:     true,
	})
	if err != nil {
		t.Fatalf("BuildSegaCDISO(32xcd): %v", err)
	}
	// Verify LBA 0 disc magic and "SEGA 32X        " console header.
	if got := string(iso[0x0000:0x0010]); got != SegaCDHeaderMagic {
		t.Fatalf("disc magic = %q, want %q", got, SegaCDHeaderMagic)
	}
	if got := string(iso[0x0100:0x0110]); got != s32xHeaderConsoleName {
		t.Fatalf("console name = %q, want %q", got, s32xHeaderConsoleName)
	}
	// Verify SH2.BIN and MAIN.BIN are present in ISO-9660 directory.
	if !bytes.Contains(iso, []byte("SH2.BIN;1")) {
		t.Fatal("ISO-9660 missing SH2.BIN;1")
	}
	if !bytes.Contains(iso, []byte("MAIN.BIN;1")) {
		t.Fatal("ISO-9660 missing MAIN.BIN;1")
	}
	// Verify fallback text glyphs/code fit cleanly in IP.
	ip, err := Build32XCDIP()
	if err != nil {
		t.Fatalf("Build32XCDIP: %v", err)
	}
	if len(ip) > 8*ISOSectorSize {
		t.Fatalf("32X CD IP unexpectedly large: %d bytes", len(ip))
	}
	if !strings.Contains(string(sh2Res.SH2Bin[0:16]), "CHIBITEN 32XCD") {
		t.Fatalf("unexpected SH2.BIN module name %q", string(sh2Res.SH2Bin[0:16]))
	}
}
