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

package md

import (
	"github.com/danicat/chibiten/internal/hal/reg"
	"testing"
)

func resetHintStateForTest() {
	ClearHBlankSplits()
	SetHBlankCallback(0, nil)
	hintLine = 0
	hintNextCbLine = 0
}

func TestHIntPrimitivesReg0AndReg10(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer resetHintStateForTest()

	SetHIntCounter(42)
	if bus.regs[10] != 42 {
		t.Fatalf("Reg 10 = 0x%02X, want 42", bus.regs[10])
	}

	EnableHInt(7)
	if bus.regs[10] != 7 {
		t.Fatalf("EnableHInt Reg 10 = 0x%02X, want 7", bus.regs[10])
	}
	if bus.regs[0] != (VDPReg0Default | VDPReg0HIntEnable) {
		t.Fatalf("EnableHInt Reg 0 = 0x%02X, want 0x%02X", bus.regs[0], VDPReg0Default|VDPReg0HIntEnable)
	}

	DisableHInt()
	if bus.regs[0] != VDPReg0Default {
		t.Fatalf("DisableHInt Reg 0 = 0x%02X, want 0x%02X", bus.regs[0], VDPReg0Default)
	}
}

func TestHBlankISRSplitsAndDeltaChaining(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer resetHintStateForTest()

	ResetVRAMLayout()

	var pal1 [16]uint16
	for i := 0; i < 16; i++ {
		pal1[i] = PackBGR333(uint8(i&7), 2, 5)
	}

	// Provide splits out of order to verify insertion sort by Line.
	splits := []HBlankSplit{
		{Line: 180, Kind: HBlankSplitScroll, HScrollA: -24, HScrollB: 12},
		{Line: 40, Kind: HBlankSplitPalette, Pal: 2, PaletteIdx: 0},
		{Line: 100, Kind: HBlankSplitBackdrop, Pal: 1, Idx: 9},
	}
	SetHBlankSplits(splits, [][16]uint16{pal1})

	ArmHBlankFrame()
	if bus.regs[0] != VDPReg0HIntEnable || bus.regs[10] != 39 {
		t.Fatalf("after ArmHBlankFrame: Reg0=0x%02X Reg10=%d, want Reg0=0x%02X Reg10=39",
			bus.regs[0], bus.regs[10], VDPReg0HIntEnable)
	}

	// ISR 1 at line 40: writes CRAM pal 2 (byte offset 64) and programs delta = 100-40-1 = 59.
	HBlankISR()
	for i := 0; i < 16; i++ {
		off := 2*32 + i*2
		got := (uint16(bus.cram[off]) << 8) | uint16(bus.cram[off+1])
		if got != (pal1[i] & 0x0EEE) {
			t.Fatalf("CRAM pal 2 idx %d = 0x%04X, want 0x%04X", i, got, pal1[i]&0x0EEE)
		}
	}
	if bus.regs[10] != 59 || bus.regs[0] != VDPReg0HIntEnable {
		t.Fatalf("after ISR 1: Reg0=0x%02X Reg10=%d, want Reg0=0x%02X Reg10=59",
			bus.regs[0], bus.regs[10], VDPReg0HIntEnable)
	}

	// ISR 2 at line 100: writes Reg 7 backdrop and programs delta = 180-100-1 = 79.
	HBlankISR()
	if bus.regs[7] != ((1 << 4) | 9) {
		t.Fatalf("Reg 7 backdrop = 0x%02X, want 0x%02X", bus.regs[7], (1<<4)|9)
	}
	if bus.regs[10] != 79 || bus.regs[0] != VDPReg0HIntEnable {
		t.Fatalf("after ISR 2: Reg0=0x%02X Reg10=%d, want Reg0=0x%02X Reg10=79",
			bus.regs[0], bus.regs[10], VDPReg0HIntEnable)
	}

	// ISR 3 at line 180: writes VRAMHScrollBase A/B and disables HInt.
	HBlankISR()
	gotHA := int16((uint16(bus.vram[VRAMHScrollBase]) << 8) | uint16(bus.vram[VRAMHScrollBase+1]))
	gotHB := int16((uint16(bus.vram[VRAMHScrollBase+2]) << 8) | uint16(bus.vram[VRAMHScrollBase+3]))
	if gotHA != -24 || gotHB != 12 {
		t.Fatalf("VRAM HScroll = (%d,%d), want (-24,12)", gotHA, gotHB)
	}
	if bus.regs[0] != VDPReg0Default {
		t.Fatalf("after final ISR: Reg0=0x%02X, want 0x%02X (HInt disabled)", bus.regs[0], VDPReg0Default)
	}
}

func TestHBlankISRSameLineAndLineZero(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer resetHintStateForTest()

	SetHBlankSplits([]HBlankSplit{
		{Line: 0, Kind: HBlankSplitBackdrop, Pal: 3, Idx: 2},
		{Line: 50, Kind: HBlankSplitBackdrop, Pal: 2, Idx: 4},
		{Line: 50, Kind: HBlankSplitScroll, HScrollA: -8, HScrollB: 4},
	}, nil)

	// Line 0 applies immediately in ArmHBlankFrame, then arms for line 50 (counter 49).
	ArmHBlankFrame()
	if bus.regs[7] != ((3 << 4) | 2) {
		t.Fatalf("Line 0 backdrop not applied during ArmHBlankFrame: Reg7=0x%02X", bus.regs[7])
	}
	if bus.regs[10] != 49 || bus.regs[0] != VDPReg0HIntEnable {
		t.Fatalf("after ArmHBlankFrame: Reg0=0x%02X Reg10=%d, want Reg0=0x%02X Reg10=49",
			bus.regs[0], bus.regs[10], VDPReg0HIntEnable)
	}

	HBlankISR()
	if bus.regs[7] != ((2 << 4) | 4) {
		t.Fatalf("Line 50 backdrop Reg7=0x%02X, want 0x%02X", bus.regs[7], (2<<4)|4)
	}
	gotHA := int16((uint16(bus.vram[VRAMHScrollBase]) << 8) | uint16(bus.vram[VRAMHScrollBase+1]))
	gotHB := int16((uint16(bus.vram[VRAMHScrollBase+2]) << 8) | uint16(bus.vram[VRAMHScrollBase+3]))
	if gotHA != -8 || gotHB != 4 {
		t.Fatalf("Line 50 HScroll = (%d,%d), want (-8,4)", gotHA, gotHB)
	}
	if bus.regs[0] != VDPReg0Default {
		t.Fatalf("after Line 50 ISR: Reg0=0x%02X, want 0x%02X", bus.regs[0], VDPReg0Default)
	}
}

var testCallbackLines [8]uint8
var testCallbackCount int

func testHBlankCb(line uint8) {
	if testCallbackCount < len(testCallbackLines) {
		testCallbackLines[testCallbackCount] = line
	}
	testCallbackCount++
	SetBackdrop(1, line&0x0F)
}

func TestHBlankCallbackInterval(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer resetHintStateForTest()

	testCallbackCount = 0
	testCallbackLines = [8]uint8{}

	SetHBlankCallback(32, testHBlankCb)
	ArmHBlankFrame()

	if bus.regs[0] != VDPReg0HIntEnable || bus.regs[10] != 31 {
		t.Fatalf("ArmHBlankFrame callback: Reg0=0x%02X Reg10=%d, want Reg0=0x%02X Reg10=31",
			bus.regs[0], bus.regs[10], VDPReg0HIntEnable)
	}

	// Lines: 32, 64, 96, 128, 160, 192 -> 6 triggers before 224.
	for i := 0; i < 6; i++ {
		HBlankISR()
	}

	if testCallbackCount != 6 {
		t.Fatalf("callback count = %d, want 6", testCallbackCount)
	}
	want := [6]uint8{32, 64, 96, 128, 160, 192}
	for i := 0; i < 6; i++ {
		if testCallbackLines[i] != want[i] {
			t.Fatalf("callback line[%d] = %d, want %d", i, testCallbackLines[i], want[i])
		}
	}
	if bus.regs[0] != VDPReg0Default {
		t.Fatalf("after last visible line callback: Reg0=0x%02X, want 0x%02X", bus.regs[0], VDPReg0Default)
	}
	if bus.regs[7] != ((1 << 4) | (192 & 0x0F)) {
		t.Fatalf("last callback backdrop Reg7=0x%02X, want 0x%02X", bus.regs[7], (1<<4)|(192&0x0F))
	}

	// Clearing callback and re-arming disables HInt.
	SetHBlankCallback(0, nil)
	ArmHBlankFrame()
	if bus.regs[0] != VDPReg0Default {
		t.Fatalf("after clearing callback: Reg0=0x%02X, want 0x%02X", bus.regs[0], VDPReg0Default)
	}
	if bus.regs[10] != 0xFF {
		t.Fatalf("DisableHInt Reg10=0x%02X, want 0xFF", bus.regs[10])
	}
}

func TestHBlankISRIgnoresStaleVBlankInterrupt(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer resetHintStateForTest()

	testCallbackCount = 0
	testCallbackLines = [8]uint8{}

	SetHBlankCallback(128, testHBlankCb)
	ArmHBlankFrame()

	// Simulate a stale pending Level 4 H-Int firing during VBlank right after ArmHBlankFrame.
	bus.vdpStatus = VDPStatusVBlank
	HBlankISR()
	if testCallbackCount != 0 {
		t.Fatalf("HBlankISR invoked callback during VBlank: count=%d, want 0", testCallbackCount)
	}
	if bus.regs[0] != VDPReg0HIntEnable {
		t.Fatalf("HBlankISR disabled HInt during VBlank: Reg0=0x%02X, want 0x%02X", bus.regs[0], VDPReg0HIntEnable)
	}

	// Active display begins: first real HBlank at line 128 must execute normally.
	bus.vdpStatus = 0
	HBlankISR()
	if testCallbackCount != 1 || testCallbackLines[0] != 128 {
		t.Fatalf("active display HBlankISR got count=%d line=%d, want count=1 line=128", testCallbackCount, testCallbackLines[0])
	}
	if bus.regs[0] != VDPReg0Default || bus.regs[10] != 0xFF {
		t.Fatalf("after final active split: Reg0=0x%02X Reg10=0x%02X, want Reg0=0x%02X Reg10=0xFF",
			bus.regs[0], bus.regs[10], VDPReg0Default)
	}
}
