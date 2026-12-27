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

//go:build !chibiten_md && !chibiten_scd_sub

package dma

import (
	"errors"
	"github.com/danicat/chibiten/internal/hal/reg"
	"testing"
)

type purgeRecorder struct {
	writes []uint32
}

func (p *purgeRecorder) Read8(addr uint32) uint8       { return 0 }
func (p *purgeRecorder) Write8(addr uint32, v uint8)   {}
func (p *purgeRecorder) Read16(addr uint32) uint16     { return 0 }
func (p *purgeRecorder) Write16(addr uint32, v uint16) {}
func (p *purgeRecorder) Read32(addr uint32) uint32     { return 0 }
func (p *purgeRecorder) Write32(addr uint32, v uint32) { p.writes = append(p.writes, addr) }
func (p *purgeRecorder) Nop()                          {}
func (p *purgeRecorder) DisableInterrupts()            {}
func (p *purgeRecorder) EnableInterrupts()             {}
func (p *purgeRecorder) WaitVBlank()                   {}

func TestRegionAllocAndBankGuard(t *testing.T) {
	r := NewRegion(0xFF1000, 4096, 16, TargetMDVRAM, false)
	a1, err := r.Alloc(640)
	if err != nil {
		t.Fatalf("Alloc 640 failed: %v", err)
	}
	if a1 != 0xFF1000 {
		t.Fatalf("first alloc got 0x%x, want 0xFF1000", a1)
	}
	a2, err := r.Alloc(100)
	if err != nil {
		t.Fatalf("Alloc 100 failed: %v", err)
	}
	if a2 != 0xFF1280 {
		t.Fatalf("second alloc got 0x%x, want 0xFF1280", a2)
	}
	if !r.Contains(a1, 640) || r.Contains(0xFF0000, 16) {
		t.Fatalf("Contains returned unexpected result")
	}

	// Crossing 128 KB bank boundary at 0x020000 must fail fast on MD DMA targets.
	crossing := NewRegion(0x01FF00, 512, 2, TargetMDVRAM, false)
	if _, err := crossing.Alloc(512); !errors.Is(err, ErrBankBoundary) {
		t.Fatalf("expected ErrBankBoundary, got %v", err)
	}

	r.Reset()
	if r.Remaining() != 4096 {
		t.Fatalf("Remaining after Reset got %d, want 4096", r.Remaining())
	}
	if _, err := r.Alloc(8192); !errors.Is(err, ErrOutOfSpace) {
		t.Fatalf("expected ErrOutOfSpace, got %v", err)
	}
}

func TestTransferValidate(t *testing.T) {
	valid := Transfer{
		SrcAddr:   0xFF0010,
		DstAddr:   0xF000,
		WordCount: 320,
		Stride:    2,
		Target:    TargetMDVRAM,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid transfer rejected: %v", err)
	}

	odd := valid
	odd.SrcAddr = 0xFF0011
	if err := odd.Validate(); !errors.Is(err, ErrUnaligned) {
		t.Fatalf("expected ErrUnaligned, got %v", err)
	}

	cross := valid
	cross.SrcAddr = 0x01FFE0
	cross.WordCount = 32
	if err := cross.Validate(); !errors.Is(err, ErrBankBoundary) {
		t.Fatalf("expected ErrBankBoundary, got %v", err)
	}

	zero := valid
	zero.WordCount = 0
	if err := zero.Validate(); !errors.Is(err, ErrInvalidSize) {
		t.Fatalf("expected ErrInvalidSize, got %v", err)
	}

	// Sega 32X SDRAM transfers require BOTH SrcAddr and DstAddr to be 4-byte aligned.
	sdramOK := Transfer{
		SrcAddr:   0x06000100,
		DstAddr:   0x26000200,
		WordCount: 16,
		Stride:    4,
		Target:    TargetM32XSDRAM,
	}
	if err := sdramOK.Validate(); err != nil {
		t.Fatalf("aligned 32X SDRAM transfer rejected: %v", err)
	}
	badSrc := sdramOK
	badSrc.SrcAddr = 0x06000102
	if err := badSrc.Validate(); !errors.Is(err, ErrUnaligned) {
		t.Fatalf("unaligned 32X SDRAM SrcAddr got %v, want ErrUnaligned", err)
	}
	badDst := sdramOK
	badDst.DstAddr = 0x26000202
	if err := badDst.Validate(); !errors.Is(err, ErrUnaligned) {
		t.Fatalf("unaligned 32X SDRAM DstAddr got %v, want ErrUnaligned", err)
	}
	badBoth := sdramOK
	badBoth.SrcAddr = 0x06000101
	badBoth.DstAddr = 0x26000203
	if err := badBoth.Validate(); !errors.Is(err, ErrUnaligned) {
		t.Fatalf("unaligned 32X SDRAM both addrs got %v, want ErrUnaligned", err)
	}
}

func TestCacheOps(t *testing.T) {
	var m68k CacheOps = M68kCacheOps{}
	m68k.Clean(0xFF0000, 640)
	m68k.Invalidate(0xFF0000, 640)

	rec := &purgeRecorder{}
	prev := reg.SetTestBus(rec)
	defer reg.SetTestBus(prev)

	var sh2 CacheOps = SH2CacheOps{EmitPurgeMMIO: true}
	// Uncached address should not issue purge writes.
	sh2.Invalidate(UncachedSDRAMAddr(0x06000100), 32)
	if len(rec.writes) != 0 {
		t.Fatalf("uncached invalidate emitted %d purge writes, want 0", len(rec.writes))
	}

	// Cached 32-byte region across 2 16-byte cache lines should issue 2 associative purge writes.
	sh2.Invalidate(0x06000104, 32)
	if len(rec.writes) != 3 {
		// 0x06000104..0x06000123 spans lines 0x06000100, 0x06000110, 0x06000120.
		t.Fatalf("cached invalidate emitted %d purge writes, want 3", len(rec.writes))
	}
	if rec.writes[0] != 0x46000100 || rec.writes[1] != 0x46000110 || rec.writes[2] != 0x46000120 {
		t.Fatalf("unexpected purge addresses: %#x", rec.writes)
	}

	if CachedSDRAMAddr(0x26001234) != 0x06001234 {
		t.Fatalf("CachedSDRAMAddr mismatch")
	}
}
