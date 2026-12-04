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

package m68k

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/ir"
)

func makeSampleUnit(rodataAlign uint32) *CompiledUnit {
	return &CompiledUnit{
		Code:         []byte{0x4E, 0x71, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x4E, 0x75},
		Rodata:       []byte{0x11, 0x22, 0x33, 0x44},
		RodataAlign:  rodataAlign,
		Data:         []byte{0xAA, 0xBB, 0x00, 0x00, 0x00, 0x00},
		BSSSize:      10,
		EntrySymbol:  "_entry",
		HBlankSymbol: "_hblank",
		Symbols: map[string]SymbolDef{
			"_entry":  {Name: "_entry", Section: SecCode, Offset: 0},
			"_hblank": {Name: "_hblank", Section: SecCode, Offset: 10},
			"ro_sym":  {Name: "ro_sym", Section: SecRodata, Offset: 2},
			"rw_sym":  {Name: "rw_sym", Section: SecData, Offset: 0},
			"bss_sym": {Name: "bss_sym", Section: SecBSS, Offset: 4},
		},
		Relocs: []Reloc{
			{Section: SecCode, Offset: 2, Target: "rw_sym", Addend: 0, Kind: RelocAbs32},
			{Section: SecCode, Offset: 6, Target: "bss_sym", Addend: 2, Kind: RelocAbs32},
			{Section: SecData, Offset: 2, Target: "ro_sym", Addend: 0, Kind: RelocAbs32},
		},
	}
}

func TestLinkWithConfigSegaCDWordRAM(t *testing.T) {
	cu := makeSampleUnit(16)
	img, err := LinkWithConfig(cu, LinkConfig{
		CodeBase:   0x00200000,
		CodeMaxEnd: 0x00240000,
		WRAMBase:   0x00FF0004,
		WRAMMaxEnd: 0x01000000,
	})
	if err != nil {
		t.Fatalf("LinkWithConfig(Word RAM) failed: %v", err)
	}

	if img.SingleRegionRAM {
		t.Fatalf("expected SingleRegionRAM=false")
	}
	if img.CodeBase != 0x00200000 {
		t.Fatalf("CodeBase = 0x%X, want 0x00200000", img.CodeBase)
	}
	// Code len is 12 -> aligned to 16 => RodataBase = 0x00200010.
	if img.RodataBase != 0x00200010 {
		t.Fatalf("RodataBase = 0x%X, want 0x00200010", img.RodataBase)
	}
	if img.ROMDataBase != 0x00200014 {
		t.Fatalf("ROMDataBase = 0x%X, want 0x00200014", img.ROMDataBase)
	}
	if img.WRAMDataBase != 0x00FF0004 {
		t.Fatalf("WRAMDataBase = 0x%X, want 0x00FF0004", img.WRAMDataBase)
	}
	if img.DataSize != 6 {
		t.Fatalf("DataSize = %d, want 6", img.DataSize)
	}
	if img.WRAMBSSBase != 0x00FF000A {
		t.Fatalf("WRAMBSSBase = 0x%X, want 0x00FF000A", img.WRAMBSSBase)
	}
	if img.ImageEnd != 0x0020001A {
		t.Fatalf("ImageEnd = 0x%X, want 0x0020001A", img.ImageEnd)
	}
	if img.EntryAddr != 0x00200000 {
		t.Fatalf("EntryAddr = 0x%X, want 0x00200000", img.EntryAddr)
	}
	if img.HBlankAddr != 0x0020000A {
		t.Fatalf("HBlankAddr = 0x%X, want 0x0020000A", img.HBlankAddr)
	}

	// Verify relocations resolved to WRAM and Word RAM addresses.
	if got := binary.BigEndian.Uint32(img.Code[2:6]); got != 0x00FF0004 {
		t.Fatalf("code reloc[rw_sym] = 0x%X, want 0x00FF0004", got)
	}
	if got := binary.BigEndian.Uint32(img.Code[6:10]); got != 0x00FF000A+4+2 {
		t.Fatalf("code reloc[bss_sym+2] = 0x%X, want 0x%X", got, uint32(0x00FF000A+6))
	}
	if got := binary.BigEndian.Uint32(img.Data[2:6]); got != 0x00200012 {
		t.Fatalf("data reloc[ro_sym] = 0x%X, want 0x00200012", got)
	}
}

func TestLinkWithConfigSegaCDSubPRGRAMSingleRegion(t *testing.T) {
	cu := makeSampleUnit(4)
	img, err := LinkWithConfig(cu, LinkConfig{
		CodeBase:        0x00006000,
		CodeMaxEnd:      0x00080000,
		SingleRegionRAM: true,
	})
	if err != nil {
		t.Fatalf("LinkWithConfig(Sub PRG RAM) failed: %v", err)
	}

	if !img.SingleRegionRAM {
		t.Fatalf("expected SingleRegionRAM=true")
	}
	if img.CodeBase != 0x00006000 {
		t.Fatalf("CodeBase = 0x%X, want 0x00006000", img.CodeBase)
	}
	// Code len 12 is already 4-byte aligned -> RodataBase = 0x600C.
	if img.RodataBase != 0x0000600C {
		t.Fatalf("RodataBase = 0x%X, want 0x0000600C", img.RodataBase)
	}
	// Data lives in-place immediately after .rodata (len 4) -> 0x6010.
	if img.ROMDataBase != 0x00006010 || img.WRAMDataBase != 0x00006010 {
		t.Fatalf("ROMDataBase=0x%X WRAMDataBase=0x%X, want both 0x00006010", img.ROMDataBase, img.WRAMDataBase)
	}
	if img.DataSize != 6 {
		t.Fatalf("DataSize = %d, want 6", img.DataSize)
	}
	// BSS immediately follows .data (len 6) -> 0x6016, end = 0x6020.
	if img.WRAMBSSBase != 0x00006016 {
		t.Fatalf("WRAMBSSBase = 0x%X, want 0x00006016", img.WRAMBSSBase)
	}
	if img.ImageEnd != 0x00006020 {
		t.Fatalf("ImageEnd = 0x%X, want 0x00006020", img.ImageEnd)
	}

	// Relocations must point into contiguous PRG RAM addresses.
	if got := binary.BigEndian.Uint32(img.Code[2:6]); got != 0x00006010 {
		t.Fatalf("code reloc[rw_sym] = 0x%X, want 0x00006010", got)
	}
	if got := binary.BigEndian.Uint32(img.Code[6:10]); got != 0x00006016+4+2 {
		t.Fatalf("code reloc[bss_sym+2] = 0x%X, want 0x%X", got, uint32(0x0000601C))
	}
	if got := binary.BigEndian.Uint32(img.Data[2:6]); got != 0x0000600E {
		t.Fatalf("data reloc[ro_sym] = 0x%X, want 0x0000600E", got)
	}
}

func TestLinkWithConfigMainIPInWRAMSingleRegion(t *testing.T) {
	cu := makeSampleUnit(2)
	img, err := LinkWithConfig(cu, LinkConfig{
		CodeBase:        0x00FF0000,
		CodeMaxEnd:      0x00FFFF00,
		SingleRegionRAM: true,
	})
	if err != nil {
		t.Fatalf("LinkWithConfig(Main IP in WRAM) failed: %v", err)
	}
	if img.ROMDataBase != img.WRAMDataBase {
		t.Fatalf("expected ROMDataBase == WRAMDataBase, got 0x%X vs 0x%X", img.ROMDataBase, img.WRAMDataBase)
	}
	if img.WRAMBSSBase != img.WRAMDataBase+img.DataSize {
		t.Fatalf("expected contiguous .bss after .data")
	}
}

func TestLinkWithConfigBoundsEnforcement(t *testing.T) {
	t.Run("word ram code overflow", func(t *testing.T) {
		cu := &CompiledUnit{
			Code: make([]byte, 256*1024+2),
		}
		_, err := LinkWithConfig(cu, LinkConfig{
			CodeBase:   0x00200000,
			CodeMaxEnd: 0x00240000,
			WRAMBase:   0x00FF0004,
			WRAMMaxEnd: 0x01000000,
		})
		if err == nil || !strings.Contains(err.Error(), "exceeds region limit") {
			t.Fatalf("expected Word RAM limit error, got %v", err)
		}
	})

	t.Run("wram overflow in dual region", func(t *testing.T) {
		cu := &CompiledUnit{
			Code:    []byte{0x4E, 0x75},
			Data:    make([]byte, 32*1024),
			BSSSize: 32 * 1024,
		}
		_, err := LinkWithConfig(cu, LinkConfig{
			CodeBase:   0x00200000,
			CodeMaxEnd: 0x00240000,
			WRAMBase:   0x00FF0004,
			WRAMMaxEnd: 0x01000000,
		})
		if err == nil || !strings.Contains(err.Error(), "exceeds WRAM limit") {
			t.Fatalf("expected WRAM limit error, got %v", err)
		}
	})

	t.Run("single region PRG RAM overflow via BSS", func(t *testing.T) {
		cu := &CompiledUnit{
			Code:    make([]byte, 16),
			Data:    make([]byte, 16),
			BSSSize: 0x080000 - 0x006000, // pushes past 0x080000
		}
		_, err := LinkWithConfig(cu, LinkConfig{
			CodeBase:        0x00006000,
			CodeMaxEnd:      0x00080000,
			SingleRegionRAM: true,
		})
		if err == nil || !strings.Contains(err.Error(), "single-region RAM") {
			t.Fatalf("expected single-region RAM limit error, got %v", err)
		}
	})

	t.Run("unaligned bases rejected", func(t *testing.T) {
		cu := &CompiledUnit{Code: []byte{0x4E, 0x75}}
		if _, err := LinkWithConfig(cu, LinkConfig{CodeBase: 0x6001, SingleRegionRAM: true}); err == nil {
			t.Fatalf("expected unaligned CodeBase error")
		}
		if _, err := LinkWithConfig(cu, LinkConfig{CodeBase: 0x200000, WRAMBase: 0xFF0005}); err == nil {
			t.Fatalf("expected unaligned WRAMBase error")
		}
	})

	t.Run("legacy Link preserves 4MB ROM and 64KB WRAM limits", func(t *testing.T) {
		cuROM := &CompiledUnit{Code: make([]byte, 4*1024*1024)}
		if _, err := Link(cuROM, 0x00000200, 0x00FF0004); err == nil {
			t.Fatalf("expected legacy Link to reject >4MB ROM")
		}
		cuWRAM := &CompiledUnit{Code: []byte{0x4E, 0x75}, BSSSize: 65536}
		if _, err := Link(cuWRAM, 0x00000200, 0x00FF0004); err == nil {
			t.Fatalf("expected legacy Link to reject >64KB WRAM")
		}
	})
}

func TestCompileUnitSub68kRejectsOpWaitVBlank(t *testing.T) {
	fn := &ir.Func{Name: "_sub_entry"}
	b := fn.NewBlock("entry")
	b.NewValue(ir.OpWaitVBlank, ir.VoidType)
	b.Term = ir.Terminator{Kind: ir.TermRet}

	unit := &ir.CPUUnit{
		Name:  "sub68k",
		Arch:  ir.ArchSub68k,
		Entry: fn,
		Funcs: []*ir.Func{fn},
	}

	_, err := CompileUnit(unit)
	if err == nil {
		t.Fatalf("expected CompileUnit(ArchSub68k) with OpWaitVBlank to fail")
	}
	if !strings.Contains(err.Error(), "OpWaitVBlank") || !strings.Contains(err.Error(), "RF5C164") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

func TestCompileUnitSub68kLinksInPRGRAM(t *testing.T) {
	fn := &ir.Func{Name: "_sub_entry"}
	b := fn.NewBlock("entry")
	// Write 0x4344 ("CD") to Sub-CPU Gate Array COMSTAT0 at 0xFF8020.
	addr := b.ConstInt(ir.U32Type, 0x00FF8020)
	val := b.ConstInt(ir.U16Type, 0x4344)
	b.NewValue(ir.OpMMIOStore, ir.VoidType, addr, val)
	b.Term = ir.Terminator{Kind: ir.TermRet}

	unit := &ir.CPUUnit{
		Name:  "sub68k",
		Arch:  ir.ArchSub68k,
		Entry: fn,
		Funcs: []*ir.Func{fn},
		Globals: []*ir.Global{
			{
				Name:     "sub_state",
				Type:     ir.U32Type,
				InitData: []byte{0x00, 0x00, 0x00, 0x01},
			},
		},
	}

	cu, err := CompileUnit(unit)
	if err != nil {
		t.Fatalf("CompileUnit(ArchSub68k) failed: %v", err)
	}
	img, err := LinkWithConfig(cu, LinkConfig{
		CodeBase:        0x00006000,
		CodeMaxEnd:      0x00080000,
		SingleRegionRAM: true,
	})
	if err != nil {
		t.Fatalf("LinkWithConfig(PRG RAM) failed: %v", err)
	}
	if img.EntryAddr < 0x00006000 || img.ImageEnd > 0x00080000 {
		t.Fatalf("Sub-CPU image out of PRG RAM range: entry=0x%X end=0x%X", img.EntryAddr, img.ImageEnd)
	}
	if img.ROMDataBase != img.WRAMDataBase || img.DataSize != 4 {
		t.Fatalf("expected in-place 4-byte .data, got rom=0x%X wram=0x%X size=%d", img.ROMDataBase, img.WRAMDataBase, img.DataSize)
	}
}
