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

//go:build !chibiten_md

package md

import (
	"testing"

	"github.com/danicat/chibiten/internal/hal/reg"
)

// scdPipelineTestBus wraps mdTestBus to simulate real Sega CD gate array Word RAM
// VDP DMA behavior: cycle 0 writes a latched garbage word (0xDEAD) and each
// subsequent word is delayed by 1 cycle, while direct CPU reads via Read16 return
// the true Word RAM contents.
type scdPipelineTestBus struct {
	*mdTestBus
}

func newSCDPipelineTestBus() *scdPipelineTestBus {
	return &scdPipelineTestBus{mdTestBus: newMDTestBus()}
}

func (b *scdPipelineTestBus) Read16(addr uint32) uint16 {
	if addr >= scdWordRAMStart && addr < scdWordRAMEnd {
		return (uint16(b.romMem[addr]) << 8) | uint16(b.romMem[addr+1])
	}
	return b.mdTestBus.Read16(addr)
}

func (b *scdPipelineTestBus) Write16(addr uint32, v uint16) {
	if addr == VDPControl && b.ctrlLatch {
		lo := v
		hi := b.ctrlHi
		cd := uint8(((hi >> 14) & 0x03) | ((lo >> 2) & 0x3C))
		if (cd & 0x20) != 0 {
			wordLen := uint16(b.regs[19]) | (uint16(b.regs[20]) << 8)
			srcWord := uint32(b.regs[21]) | (uint32(b.regs[22]) << 8) | (uint32(b.regs[23]&0x7F) << 16)
			srcAddr := srcWord << 1
			if srcAddr >= scdWordRAMStart && srcAddr < scdWordRAMEnd {
				b.ctrlLatch = false
				targetAddr := (hi & 0x3FFF) | ((lo & 0x03) << 14)
				b.dmaOps = append(b.dmaOps, dmaRecord{
					cd:        cd,
					srcAddr:   srcAddr,
					dstAddr:   targetAddr,
					wordCount: wordLen,
					lowWord:   lo,
				})
				inc := uint16(b.regs[15])
				if inc == 0 {
					inc = 2
				}
				// Simulate the 1-word gate array pipeline shift:
				// cycle 0 writes garbage (0xDEAD); cycle i >= 1 writes word at srcAddr+(i-1)*2
				// (with 128 KB bank wrapping on the VDP address counter).
				bankBase := srcAddr &^ dmaBankMask
				bankOff := srcAddr & dmaBankMask
				for i := uint32(0); i < uint32(wordLen); i++ {
					var hiByte, loByte byte
					if i == 0 {
						hiByte, loByte = 0xDE, 0xAD
					} else {
						readAddr := bankBase | ((bankOff + (i-1)*2) & dmaBankMask)
						hiByte = b.romMem[readAddr]
						loByte = b.romMem[readAddr+1]
					}
					switch cd {
					case CDDMAVRAM:
						a := uint32(targetAddr) & 0xFFFE
						b.vram[a] = hiByte
						b.vram[a+1] = loByte
					case CDDMACRAM:
						a := uint32(targetAddr) & 0x7E
						b.cram[a] = hiByte
						b.cram[a+1] = loByte
					case CDDMAVSRAM:
						a := uint32(targetAddr) % VSRAMBytes
						b.vsram[a] = hiByte
						b.vsram[a+1] = loByte
					}
					targetAddr += inc
				}
				return
			}
		}
	}
	b.mdTestBus.Write16(addr, v)
}

func seedWords(bus *mdTestBus, base uint32, words []uint16) {
	for i, w := range words {
		addr := base + uint32(i)*2
		bus.romMem[addr] = byte(w >> 8)
		bus.romMem[addr+1] = byte(w)
	}
}

func readVRAMWord(bus *mdTestBus, addr uint16) uint16 {
	return (uint16(bus.vram[addr]) << 8) | uint16(bus.vram[addr+1])
}

func TestSCDWordRAMDMAPipelineShiftFixup(t *testing.T) {
	bus := newSCDPipelineTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	VDPRegWrite(15, VDPReg15AutoInc2)

	words := []uint16{0x1122, 0x3344, 0x5566, 0x7788, 0x99AA, 0xBBCC}
	srcAddr := uint32(0x201000)
	dstVRAM := uint16(0x0400)
	seedWords(bus.mdTestBus, srcAddr, words)

	dmaCopySingleBankSCD(CDDMAVRAM, srcAddr, dstVRAM, uint16(len(words)))

	if len(bus.dmaOps) != 1 {
		t.Fatalf("expected 1 DMA op, got %d", len(bus.dmaOps))
	}
	if bus.dmaOps[0].srcAddr != srcAddr+2 {
		t.Fatalf("DMA srcAddr = 0x%06X, want 0x%06X (srcAddr+2)", bus.dmaOps[0].srcAddr, srcAddr+2)
	}
	if bus.dmaOps[0].wordCount != uint16(len(words)) {
		t.Fatalf("DMA wordCount = %d, want %d", bus.dmaOps[0].wordCount, len(words))
	}
	for i, want := range words {
		got := readVRAMWord(bus.mdTestBus, dstVRAM+uint16(i*2))
		if got != want {
			t.Fatalf("VRAM word[%d] = 0x%04X, want 0x%04X", i, got, want)
		}
	}
}

func TestSCDWordRAMDMASingleWordAndBankSplit(t *testing.T) {
	bus := newSCDPipelineTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	VDPRegWrite(15, VDPReg15AutoInc2)

	// Cross the $220000 128 KB bank boundary with 1 word remaining in bank 0
	// ($21FFFE) and 3 words in bank 1 ($220000..$220004).
	words := []uint16{0xCAFE, 0xBABE, 0x1234, 0x5678}
	srcAddr := uint32(0x21FFFE)
	dstVRAM := uint16(0x0800)
	seedWords(bus.mdTestBus, srcAddr, words)

	// Run the same bank-splitting loop as dmaCopySplitStride using dmaCopySingleBankSCD.
	remaining := uint16(len(words))
	curSrc := srcAddr
	curDst := dstVRAM
	for remaining > 0 {
		bytesToBoundary := dmaBankSize - (curSrc & dmaBankMask)
		wordsToBoundary := bytesToBoundary >> 1
		chunk := uint32(remaining)
		if chunk > wordsToBoundary {
			chunk = wordsToBoundary
		}
		dmaCopySingleBankSCD(CDDMAVRAM, curSrc, curDst, uint16(chunk))
		curSrc += chunk << 1
		curDst += uint16(chunk) * 2
		remaining -= uint16(chunk)
	}

	// Bank 0 had chunk == 1, so it should skip DMA and write manually; bank 1 had chunk == 3.
	if len(bus.dmaOps) != 1 {
		t.Fatalf("expected 1 DMA op (bank 1 only), got %d", len(bus.dmaOps))
	}
	if bus.dmaOps[0].srcAddr != 0x220002 || bus.dmaOps[0].wordCount != 3 {
		t.Fatalf("bank 1 DMA = (src=0x%06X, words=%d), want (0x220002, 3)", bus.dmaOps[0].srcAddr, bus.dmaOps[0].wordCount)
	}
	for i, want := range words {
		got := readVRAMWord(bus.mdTestBus, dstVRAM+uint16(i*2))
		if got != want {
			t.Fatalf("VRAM word[%d] = 0x%04X, want 0x%04X", i, got, want)
		}
	}
}

func TestSCDNonWordRAMDMABypassesShift(t *testing.T) {
	bus := newSCDPipelineTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	VDPRegWrite(15, VDPReg15AutoInc2)

	words := []uint16{0x1001, 0x2002, 0x3003}
	srcAddr := uint32(0xFF2000) // WRAM, not Word RAM
	dstVRAM := uint16(0x0200)
	seedWords(bus.mdTestBus, srcAddr, words)

	dmaCopySingleBankSCD(CDDMAVRAM, srcAddr, dstVRAM, uint16(len(words)))

	if len(bus.dmaOps) != 1 {
		t.Fatalf("expected 1 DMA op, got %d", len(bus.dmaOps))
	}
	if bus.dmaOps[0].srcAddr != srcAddr {
		t.Fatalf("WRAM DMA srcAddr = 0x%06X, want 0x%06X (unshifted)", bus.dmaOps[0].srcAddr, srcAddr)
	}
	for i, want := range words {
		got := readVRAMWord(bus.mdTestBus, dstVRAM+uint16(i*2))
		if got != want {
			t.Fatalf("VRAM word[%d] = 0x%04X, want 0x%04X", i, got, want)
		}
	}
}

func TestSCDWordRAMDMABankBoundaryNeverWraps(t *testing.T) {
	bus := newSCDPipelineTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	VDPRegWrite(15, VDPReg15AutoInc2)

	// 1. Direct call ending right on the $220000 128 KB bank boundary ($21FFFA..$21FFFE).
	// Without bank-boundary protection, srcAddr+2=$21FFFC with wordCount=3 would read
	// past $220000 on the final DMA cycle.
	words := []uint16{0xA101, 0xB202, 0xC303}
	srcAddr := uint32(0x21FFFA)
	dstVRAM := uint16(0x0A00)
	seedWords(bus.mdTestBus, srcAddr, words)

	dmaCopySingleBankSCD(CDDMAVRAM, srcAddr, dstVRAM, uint16(len(words)))

	for i, op := range bus.dmaOps {
		bankOff := op.srcAddr & dmaBankMask
		if bankOff+uint32(op.wordCount)*2 > dmaBankSize {
			t.Fatalf("direct DMA op[%d] crossed 128 KB bank boundary: src=0x%06X words=%d", i, op.srcAddr, op.wordCount)
		}
	}
	for i, want := range words {
		got := readVRAMWord(bus.mdTestBus, dstVRAM+uint16(i*2))
		if got != want {
			t.Fatalf("direct VRAM word[%d] = 0x%04X, want 0x%04X", i, got, want)
		}
	}

	// 2. Multi-bank split crossing $220000 starting 3 words before the boundary ($21FFFA..$220004).
	bus.dmaOps = nil
	crossWords := []uint16{0x1111, 0x2222, 0x3333, 0x4444, 0x5555, 0x6666}
	crossSrc := uint32(0x21FFFA)
	crossDst := uint16(0x0C00)
	seedWords(bus.mdTestBus, crossSrc, crossWords)

	remaining := uint16(len(crossWords))
	curSrc := crossSrc
	curDst := crossDst
	for remaining > 0 {
		bytesToBoundary := dmaBankSize - (curSrc & dmaBankMask)
		wordsToBoundary := bytesToBoundary >> 1
		chunk := uint32(remaining)
		if chunk > wordsToBoundary {
			chunk = wordsToBoundary
		}
		if curSrc >= scdWordRAMStart && curSrc < scdWordRAMEnd && chunk == wordsToBoundary && chunk > 1 {
			chunk--
		}
		dmaCopySingleBankSCD(CDDMAVRAM, curSrc, curDst, uint16(chunk))
		curSrc += chunk << 1
		curDst += uint16(chunk) * 2
		remaining -= uint16(chunk)
	}

	for i, op := range bus.dmaOps {
		bankOff := op.srcAddr & dmaBankMask
		if bankOff+uint32(op.wordCount)*2 > dmaBankSize {
			t.Fatalf("split DMA op[%d] crossed 128 KB bank boundary: src=0x%06X words=%d", i, op.srcAddr, op.wordCount)
		}
	}
	for i, want := range crossWords {
		got := readVRAMWord(bus.mdTestBus, crossDst+uint16(i*2))
		if got != want {
			t.Fatalf("split VRAM word[%d] = 0x%04X, want 0x%04X", i, got, want)
		}
	}
}
