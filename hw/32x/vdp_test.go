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

package hw32x

import (
	"testing"

	"github.com/danicat/chibiten/internal/hal/reg"
)

type mock32XBus struct {
	vdpMode   uint16
	vdpScreen uint16
	fillLen   uint16
	fillAddr  uint16
	fillData  uint16
	fbSelect  uint16
	cram      [256]uint16
	fb        [SH2FBSize]byte
	autoFills int
}

func (b *mock32XBus) Read8(addr uint32) uint8 {
	if addr >= SH2FBUncachedBase && addr < SH2FBUncachedBase+SH2FBSize {
		return b.fb[addr-SH2FBUncachedBase]
	}
	return 0
}

func (b *mock32XBus) Write8(addr uint32, v uint8) {
	if addr >= SH2FBUncachedBase && addr < SH2FBUncachedBase+SH2FBSize {
		b.fb[addr-SH2FBUncachedBase] = v
		return
	}
	if addr >= SH2FBOverwriteBase && addr < SH2FBOverwriteBase+SH2FBSize {
		if v != 0 {
			b.fb[addr-SH2FBOverwriteBase] = v
		}
	}
}

func (b *mock32XBus) Read16(addr uint32) uint16 {
	switch addr {
	case SH2VDPMode:
		return b.vdpMode
	case SH2VDPScreen:
		return b.vdpScreen
	case SH2VDPFBSelect:
		return b.fbSelect
	}
	if addr >= SH2CRAMBase && addr < SH2CRAMBase+SH2CRAMSize {
		return b.cram[(addr-SH2CRAMBase)/2]
	}
	if addr >= SH2FBUncachedBase && addr+1 < SH2FBUncachedBase+SH2FBSize {
		off := addr - SH2FBUncachedBase
		return (uint16(b.fb[off]) << 8) | uint16(b.fb[off+1])
	}
	return 0
}

func (b *mock32XBus) Write16(addr uint32, v uint16) {
	switch addr {
	case SH2VDPMode:
		b.vdpMode = v
		return
	case SH2VDPScreen:
		b.vdpScreen = v
		return
	case SH2VDPFillLen:
		b.fillLen = v & 0xFF
		return
	case SH2VDPFillAddr:
		b.fillAddr = v
		return
	case SH2VDPFillData:
		b.fillData = v
		b.autoFills++
		// Simulate real 32X Auto-Fill: wraps within 256-word DRAM row.
		rowBase := b.fillAddr & 0xFF00
		low := b.fillAddr & 0x00FF
		count := int(b.fillLen&0xFF) + 1
		for i := 0; i < count; i++ {
			wAddr := rowBase | ((low + uint16(i)) & 0x00FF)
			off := uint32(wAddr) * 2
			b.fb[off] = byte(v >> 8)
			b.fb[off+1] = byte(v)
		}
		return
	case SH2VDPFBSelect:
		b.fbSelect = (b.fbSelect &^ VDPStatusFS) | (v & VDPStatusFS)
		return
	}
	if addr >= SH2CRAMBase && addr < SH2CRAMBase+SH2CRAMSize {
		b.cram[(addr-SH2CRAMBase)/2] = v
		return
	}
	if addr >= SH2FBUncachedBase && addr+1 < SH2FBUncachedBase+SH2FBSize {
		off := addr - SH2FBUncachedBase
		b.fb[off] = byte(v >> 8)
		b.fb[off+1] = byte(v)
		return
	}
	if addr >= SH2FBOverwriteBase && addr+1 < SH2FBOverwriteBase+SH2FBSize {
		off := addr - SH2FBOverwriteBase
		if hi := byte(v >> 8); hi != 0 {
			b.fb[off] = hi
		}
		if lo := byte(v); lo != 0 {
			b.fb[off+1] = lo
		}
	}
}

func (b *mock32XBus) Read32(addr uint32) uint32 {
	return (uint32(b.Read16(addr)) << 16) | uint32(b.Read16(addr+2))
}

func (b *mock32XBus) Write32(addr uint32, v uint32) {
	b.Write16(addr, uint16(v>>16))
	b.Write16(addr+2, uint16(v))
}

func (b *mock32XBus) Nop()               {}
func (b *mock32XBus) DisableInterrupts() {}
func (b *mock32XBus) EnableInterrupts()  {}
func (b *mock32XBus) WaitVBlank()        {}

func TestVDPCRAMAutoFillLineTableAndOverwrite(t *testing.T) {
	bus := &mock32XBus{fbSelect: VDPStatusVBlank | VDPStatusPEN}
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	SetVDPMode(BitmapPacked8, true)
	if bus.vdpMode != (uint16(BitmapPacked8) | VDPModePriority) {
		t.Fatalf("vdpMode = 0x%04X, want 0x%04X", bus.vdpMode, uint16(BitmapPacked8)|VDPModePriority)
	}

	SetScreenShift(true)
	if bus.vdpScreen != VDPScreenShift {
		t.Fatalf("vdpScreen = 0x%04X, want 0x0001", bus.vdpScreen)
	}

	// CRAM writes at 0x20004200.
	c := PackBGR555(31, 15, 7, true)
	SetCRAMEntry(5, c)
	if got := ReadCRAMEntry(5); got != c {
		t.Fatalf("ReadCRAMEntry(5) = 0x%04X, want 0x%04X", got, c)
	}
	WriteCRAM(10, []uint16{0x001F, 0x03E0, 0x7C00})
	if bus.cram[10] != 0x001F || bus.cram[11] != 0x03E0 || bus.cram[12] != 0x7C00 {
		t.Fatalf("WriteCRAM mismatch: %04X %04X %04X", bus.cram[10], bus.cram[11], bus.cram[12])
	}

	// Line Table at 0x24000000.
	SetLinearLineTable(224, SH2LineTableWords, 160)
	if got := ReadFB16(0); got != 0x0100 {
		t.Fatalf("line 0 offset = 0x%04X, want 0x0100", got)
	}
	if got := ReadFB16(10 * 2); got != 0x0100+10*160 {
		t.Fatalf("line 10 offset = 0x%04X, want 0x%04X", got, 0x0100+10*160)
	}

	// Auto-Fill crossing a 256-word DRAM row boundary (0x01F0..0x030F = 288 words).
	AutoFill(0x01F0, 288, 0x55AA)
	if bus.autoFills < 2 {
		t.Fatalf("expected AutoFill to split across 256-word row boundary, got %d fills", bus.autoFills)
	}
	for w := uint32(0x01F0); w < 0x01F0+288; w++ {
		if got := ReadFB16(w * 2); got != 0x55AA {
			t.Fatalf("word 0x%04X = 0x%04X, want 0x55AA", w, got)
		}
	}

	// Overwrite Image skips 0x00 bytes while preserving existing DRAM bytes.
	WriteFB16(0x0400, 0x1234)
	WriteOverwrite16(0x0400, 0x0056) // hi=0x00 skipped, lo=0x56 written
	if got := ReadFB16(0x0400); got != 0x1256 {
		t.Fatalf("Overwrite16 result = 0x%04X, want 0x1256", got)
	}
	WriteOverwrite16(0x0400, 0x7800) // hi=0x78 written, lo=0x00 skipped
	if got := ReadFB16(0x0400); got != 0x7856 {
		t.Fatalf("Overwrite16 result = 0x%04X, want 0x7856", got)
	}

	// Flip toggles FS bit 0.
	if FrameSelect() != 0 {
		t.Fatalf("initial FrameSelect = %d, want 0", FrameSelect())
	}
	if err := FlipFramebuffer(); err != nil {
		t.Fatalf("FlipFramebuffer: %v", err)
	}
	if FrameSelect() != 1 {
		t.Fatalf("post-flip FrameSelect = %d, want 1", FrameSelect())
	}
}
