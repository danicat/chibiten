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
	"encoding/binary"
	"errors"
	"testing"

	"github.com/danicat/chibiten/internal/hal/reg"
)

type mockPWMBus struct {
	intMask  uint16
	pwmCtrl  uint16
	pwmCycle uint16
	pwmClear int

	fifoL []uint16
	fifoR []uint16

	drcr1   uint8
	dmaor   uint32
	sar1    uint32
	dar1    uint32
	tcr1    uint32
	chcr1   uint32
	vcrdma1 uint32

	sdram [SH2SDRAMSize]byte
}

func (b *mockPWMBus) sdramOff(addr uint32) (uint32, bool) {
	if addr >= SH2SDRAMCachedBase && addr < SH2SDRAMCachedBase+SH2SDRAMSize {
		return addr - SH2SDRAMCachedBase, true
	}
	if addr >= SH2SDRAMUncachedBase && addr < SH2SDRAMUncachedBase+SH2SDRAMSize {
		return addr - SH2SDRAMUncachedBase, true
	}
	return 0, false
}

func (b *mockPWMBus) Read8(addr uint32) uint8 {
	if addr == SH2DMACDRCR1 {
		return b.drcr1
	}
	if off, ok := b.sdramOff(addr); ok {
		return b.sdram[off]
	}
	return 0
}

func (b *mockPWMBus) Write8(addr uint32, v uint8) {
	if addr == SH2DMACDRCR1 {
		b.drcr1 = v
		return
	}
	if off, ok := b.sdramOff(addr); ok {
		b.sdram[off] = v
	}
}

func (b *mockPWMBus) Read16(addr uint32) uint16 {
	switch addr {
	case SH2IntMask:
		return b.intMask
	case SH2PWMCtrl:
		return b.pwmCtrl
	case SH2PWMCycle:
		return b.pwmCycle
	case SH2PWML:
		return b.fifoFlags(len(b.fifoL))
	case SH2PWMR:
		return b.fifoFlags(len(b.fifoR))
	case SH2PWMMono:
		var flags uint16
		if len(b.fifoL) >= PWMFIFODepth || len(b.fifoR) >= PWMFIFODepth {
			flags |= PWMFIFOFullFlag
		}
		if len(b.fifoL) == 0 && len(b.fifoR) == 0 {
			flags |= PWMFIFOEmptyFlag
		}
		return flags
	}
	if off, ok := b.sdramOff(addr); ok && off+2 <= SH2SDRAMSize {
		return binary.BigEndian.Uint16(b.sdram[off : off+2])
	}
	return 0
}

func (b *mockPWMBus) fifoFlags(n int) uint16 {
	var flags uint16
	if n >= PWMFIFODepth {
		flags |= PWMFIFOFullFlag
	}
	if n == 0 {
		flags |= PWMFIFOEmptyFlag
	}
	return flags
}

func (b *mockPWMBus) Write16(addr uint32, v uint16) {
	switch addr {
	case SH2IntMask:
		b.intMask = v
		return
	case SH2PWMClear:
		b.pwmClear++
		return
	case SH2PWMCtrl:
		b.pwmCtrl = v
		return
	case SH2PWMCycle:
		b.pwmCycle = v & PWMCycleMask
		return
	case SH2PWML:
		if len(b.fifoL) < PWMFIFODepth {
			b.fifoL = append(b.fifoL, v&PWMCycleMask)
		}
		return
	case SH2PWMR:
		if len(b.fifoR) < PWMFIFODepth {
			b.fifoR = append(b.fifoR, v&PWMCycleMask)
		}
		return
	case SH2PWMMono:
		if len(b.fifoL) < PWMFIFODepth {
			b.fifoL = append(b.fifoL, v&PWMCycleMask)
		}
		if len(b.fifoR) < PWMFIFODepth {
			b.fifoR = append(b.fifoR, v&PWMCycleMask)
		}
		return
	}
	if off, ok := b.sdramOff(addr); ok && off+2 <= SH2SDRAMSize {
		binary.BigEndian.PutUint16(b.sdram[off:off+2], v)
	}
}

func (b *mockPWMBus) Read32(addr uint32) uint32 {
	switch addr {
	case SH2DMACDMAOR:
		return b.dmaor
	case SH2DMACSAR1:
		return b.sar1
	case SH2DMACDAR1:
		return b.dar1
	case SH2DMACTCR1:
		return b.tcr1
	case SH2DMACCHCR1:
		return b.chcr1
	case SH2DMACVCRDMA1:
		return b.vcrdma1
	}
	if off, ok := b.sdramOff(addr); ok && off+4 <= SH2SDRAMSize {
		return binary.BigEndian.Uint32(b.sdram[off : off+4])
	}
	return 0
}

func (b *mockPWMBus) Write32(addr uint32, v uint32) {
	switch addr {
	case SH2DMACDMAOR:
		b.dmaor = v
		return
	case SH2DMACSAR1:
		b.sar1 = v
		return
	case SH2DMACDAR1:
		b.dar1 = v
		return
	case SH2DMACTCR1:
		b.tcr1 = v
		return
	case SH2DMACCHCR1:
		b.chcr1 = v
		return
	case SH2DMACVCRDMA1:
		b.vcrdma1 = v
		return
	}
	if off, ok := b.sdramOff(addr); ok && off+4 <= SH2SDRAMSize {
		binary.BigEndian.PutUint32(b.sdram[off:off+4], v)
	}
}

func (b *mockPWMBus) Nop()               {}
func (b *mockPWMBus) DisableInterrupts() {}
func (b *mockPWMBus) EnableInterrupts()  {}
func (b *mockPWMBus) WaitVBlank()        {}

// runDMACTransfer simulates SH-2 DMAC Channel 1 draining all TCR1 stereo pairs
// from SAR1 into DAR1 (SH2PWML/SH2PWMR) and latching TE=1.
func (b *mockPWMBus) runDMACTransfer() [][2]uint16 {
	var out [][2]uint16
	if (b.dmaor&DMACDMAORDME) == 0 || (b.chcr1&DMACCHCRDE) == 0 {
		return out
	}
	for b.tcr1 > 0 {
		w := b.Read32(b.sar1)
		l := uint16(w >> 16)
		r := uint16(w & 0xFFFF)
		out = append(out, [2]uint16{l, r})
		b.sar1 += 4
		b.tcr1--
	}
	b.chcr1 |= DMACCHCRTE
	return out
}

func TestPWMCycleAndEncoding(t *testing.T) {
	c22 := PWMCycleForRate(22050)
	if c22 != 1045 {
		t.Fatalf("PWMCycleForRate(22050) = %d, want 1045", c22)
	}
	rate22 := PWMSampleRateForCycle(c22)
	if rate22 < 22000 || rate22 > 22100 {
		t.Fatalf("PWMSampleRateForCycle(%d) = %d, want ~22041", c22, rate22)
	}

	c11 := PWMCycleForRate(11025)
	rate11 := PWMSampleRateForCycle(c11)
	if rate11 < 11000 || rate11 > 11060 {
		t.Fatalf("PWMSampleRateForCycle(%d) = %d, want ~11025", c11, rate11)
	}

	center := PWMCenterValue(c22)
	if got := EncodePWMSample(0, c22); got != center {
		t.Fatalf("EncodePWMSample(0) = %d, want center %d", got, center)
	}
	lo := EncodePWMSample(-32768, c22)
	hi := EncodePWMSample(32767, c22)
	if lo < 1 || lo >= center {
		t.Fatalf("EncodePWMSample(-32768) = %d, want [1..%d)", lo, center)
	}
	if hi <= center || hi >= c22 {
		t.Fatalf("EncodePWMSample(32767) = %d, want (%d..%d)", hi, center, c22)
	}

	if ScalePWMSample(10000, 0) != 0 {
		t.Fatal("ScalePWMSample(vol=0) must be 0")
	}
	if ScalePWMSample(10000, 255) != 10000 {
		t.Fatal("ScalePWMSample(vol=255) must preserve sample")
	}
	if half := ScalePWMSample(10000, 128); half != 5000 {
		t.Fatalf("ScalePWMSample(10000, 128) = %d, want 5000", half)
	}
}

func TestSubmitPWMDirectFIFO(t *testing.T) {
	bus := &mockPWMBus{}
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	if !PWMFIFOEmpty() || PWMFIFOFull() {
		t.Fatal("expected initially empty PWM FIFO")
	}
	samples := []uint16{100, 200, 300, 400, 500, 600, 700, 800, 900, 1000}
	n, err := SubmitPWM(samples)
	if err != nil {
		t.Fatalf("SubmitPWM: %v", err)
	}
	if n != PWMFIFODepth {
		t.Fatalf("SubmitPWM wrote %d pairs, want %d (FIFO cap)", n, PWMFIFODepth)
	}
	if !PWMFIFOFull() {
		t.Fatal("expected PWM FIFO to report full after 4 pairs")
	}
	if len(bus.fifoL) != 4 || bus.fifoL[0] != 100 || bus.fifoR[3] != 800 {
		t.Fatalf("unexpected FIFO contents: L=%v R=%v", bus.fifoL, bus.fifoR)
	}
}

func TestPWMDMACFeederDoubleBuffer(t *testing.T) {
	bus := &mockPWMBus{}
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	var f PWMDMACFeeder
	buf0 := SH2SDRAMUncachedBase + 0x1000
	buf1 := SH2SDRAMUncachedBase + 0x2000

	if err := f.Init(100, buf0, buf1, 8); !errors.Is(err, ErrInvalidPWMRate) {
		t.Fatalf("expected ErrInvalidPWMRate, got %v", err)
	}
	if err := f.Init(22050, 0x02000000, buf1, 8); !errors.Is(err, ErrInvalidPWMBuf) {
		t.Fatalf("expected ErrInvalidPWMBuf for ROM addr, got %v", err)
	}
	if err := f.Init(22050, buf0, buf1, 0); !errors.Is(err, ErrInvalidPWMFrames) {
		t.Fatalf("expected ErrInvalidPWMFrames, got %v", err)
	}

	if err := f.Init(22050, buf0, buf1, 4); err != nil {
		t.Fatalf("PWMDMACFeeder.Init: %v", err)
	}
	if bus.pwmCtrl != (PWMCtrlStereo | PWMCtrlRTP | (1 << PWMCtrlTMShift)) {
		t.Fatalf("SH2PWMCtrl = 0x%04X, want stereo+RTP+TM=1", bus.pwmCtrl)
	}
	if bus.dar1 != SH2PWML || bus.sar1 != buf0 || bus.tcr1 != 4 {
		t.Fatalf("unexpected initial DMAC1 state: SAR=0x%X DAR=0x%X TCR=%d", bus.sar1, bus.dar1, bus.tcr1)
	}

	// Fill back buffer (buf1) with distinct stereo samples before buf0 finishes.
	stereo := []int16{16000, -16000, 8000, -8000, 4000, -4000, 0, 0}
	if written := f.WriteBackBuffer(stereo, 255); written != 4 {
		t.Fatalf("WriteBackBuffer = %d, want 4", written)
	}

	// Complete DMAC transfer of buf0 (initial silence) and service IRQ -> swaps to buf1.
	_ = bus.runDMACTransfer()
	if !f.HandleIRQ() {
		t.Fatal("expected HandleIRQ to swap to buf1")
	}
	if f.ActiveBuffer() != 1 || f.Swaps() != 1 || f.Underruns() != 0 || f.Overruns() != 0 {
		t.Fatalf("unexpected feeder state after swap 1: active=%d swaps=%d under=%d over=%d",
			f.ActiveBuffer(), f.Swaps(), f.Underruns(), f.Overruns())
	}
	if bus.sar1 != buf1 {
		t.Fatalf("SAR1 = 0x%X, want buf1 0x%X", bus.sar1, buf1)
	}

	// Complete DMAC transfer of buf1 and check transferred stereo pairs!
	transferred := bus.runDMACTransfer()
	if len(transferred) != 4 {
		t.Fatalf("transferred %d pairs, want 4", len(transferred))
	}
	wantL0 := EncodePWMSample(16000, f.Cycle())
	wantR0 := EncodePWMSample(-16000, f.Cycle())
	if transferred[0][0] != wantL0 || transferred[0][1] != wantR0 {
		t.Fatalf("pair[0] = (%d,%d), want (%d,%d)", transferred[0][0], transferred[0][1], wantL0, wantR0)
	}

	// Service without refilling back buffer -> records 1 underrun and stays silent.
	if !f.HandleIRQ() {
		t.Fatal("expected HandleIRQ to re-arm on TE even on underrun")
	}
	if f.Underruns() != 1 {
		t.Fatalf("Underruns = %d, want 1", f.Underruns())
	}

	f.Stop()
	if bus.chcr1 != 0 || bus.pwmCtrl != 0 {
		t.Fatalf("Stop did not disable DMAC1/PWM: CHCR1=0x%X PWMCtrl=0x%X", bus.chcr1, bus.pwmCtrl)
	}
}

func TestPWMDMACFeederFillBackBufferFromRing(t *testing.T) {
	bus := &mockPWMBus{}
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	var f PWMDMACFeeder
	buf0 := SH2SDRAMUncachedBase + 0x1000
	buf1 := SH2SDRAMUncachedBase + 0x2000
	if err := f.Init(22050, buf0, buf1, 4); err != nil {
		t.Fatalf("Init: %v", err)
	}

	var ring [8]uint32
	ring[0] = PackPWMStereoWord(100, 900)
	ring[1] = PackPWMStereoWord(200, 800)
	head := f.FillBackBufferFromRing(ring[:], 0, 2, 7)
	if head != 2 || !f.BackBufferReady() {
		t.Fatalf("FillBackBufferFromRing head=%d ready=%v, want 2/true", head, f.BackBufferReady())
	}

	_ = bus.runDMACTransfer()
	if !f.Service() {
		t.Fatal("expected Service to swap to buf1")
	}
	got := bus.runDMACTransfer()
	center := PWMCenterValue(f.Cycle())
	if len(got) != 4 || got[0] != [2]uint16{100, 900} || got[1] != [2]uint16{200, 800} ||
		got[2] != [2]uint16{center, center} || got[3] != [2]uint16{center, center} {
		t.Fatalf("unexpected ring-fed pairs: %v (center=%d)", got, center)
	}
}
