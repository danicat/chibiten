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
	SetExtendedVBlank(0)
	hintLine = 0
	hintNextLine = 0
	hintReg10 = 0
	hintNextCbLine = 0
	DisplayBlankMask = 0
}

// simulateYM7101Frame faithfully emulates real YM7101 VDP H-Int Reg 10 reload timing across
// active scanlines 0..223: during VBlank the internal counter loads Reg 10; at the end of
// each active scanline y (HBlank entering visible scanline y+1), counter decrements; when
// counter == 0 it IMMEDIATELY reloads from the current Reg 10 BEFORE invoking HBlankISR,
// so any Reg 10 write inside HBlankISR takes effect on the NEXT underflow, not the current one.
// onLine (optional) runs right before each visible scanline (0..223) renders so tests can
// observe the exact scanline on which CRAM, backdrop, HScroll, or Display-Off changes appear.
func simulateYM7101Frame(bus *mdTestBus, onLine func(visLine int)) (isrLines []int) {
	bus.vdpStatus = 0
	counter := int(bus.regs[10])
	for y := 0; y < ScreenHeight; y++ {
		if onLine != nil {
			onLine(y)
		}
		if counter == 0 {
			counter = int(bus.regs[10])
			if (bus.regs[0] & VDPReg0HIntBit) != 0 {
				isrLines = append(isrLines, y+1)
				HBlankISR()
			}
		} else {
			counter--
		}
	}
	return isrLines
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

	// Provide splits out of order to verify insertion sort by Line AND real YM7101 Reg 10
	// reload timing across [40, 100, 180].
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

	palSeenLine, backdropSeenLine, scrollSeenLine := -1, -1, -1
	simulateYM7101Frame(bus, func(visLine int) {
		if palSeenLine < 0 {
			off := 2 * 32
			got := (uint16(bus.cram[off]) << 8) | uint16(bus.cram[off+1])
			if got == (pal1[0] & 0x0EEE) {
				palSeenLine = visLine
			}
		}
		if backdropSeenLine < 0 && bus.regs[7] == ((1<<4)|9) {
			backdropSeenLine = visLine
		}
		if scrollSeenLine < 0 {
			gotHA := int16((uint16(bus.vram[VRAMHScrollBase]) << 8) | uint16(bus.vram[VRAMHScrollBase+1]))
			gotHB := int16((uint16(bus.vram[VRAMHScrollBase+2]) << 8) | uint16(bus.vram[VRAMHScrollBase+3]))
			if gotHA == -24 && gotHB == 12 {
				scrollSeenLine = visLine
			}
		}
	})

	if palSeenLine != 40 {
		t.Fatalf("palette split took effect on line %d, want 40", palSeenLine)
	}
	if backdropSeenLine != 100 {
		t.Fatalf("backdrop split took effect on line %d, want 100", backdropSeenLine)
	}
	if scrollSeenLine != 180 {
		t.Fatalf("scroll split took effect on line %d, want 180", scrollSeenLine)
	}
	for i := 0; i < 16; i++ {
		off := 2*32 + i*2
		got := (uint16(bus.cram[off]) << 8) | uint16(bus.cram[off+1])
		if got != (pal1[i] & 0x0EEE) {
			t.Fatalf("CRAM pal 2 idx %d = 0x%04X, want 0x%04X", i, got, pal1[i]&0x0EEE)
		}
	}
	if bus.regs[0] != VDPReg0Default || bus.regs[10] != 0xFF {
		t.Fatalf("after final ISR: Reg0=0x%02X Reg10=0x%02X, want Reg0=0x%02X Reg10=0xFF",
			bus.regs[0], bus.regs[10], VDPReg0Default)
	}
}

func TestHBlankYM7101ReloadEdgeSchedules(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer resetHintStateForTest()

	// Case 1: [160, 180] where 2*160 > 180 (would completely drop line 180 under naive Reg 10 reload).
	SetHBlankSplits([]HBlankSplit{
		{Line: 160, Kind: HBlankSplitBackdrop, Pal: 1, Idx: 3},
		{Line: 180, Kind: HBlankSplitBackdrop, Pal: 2, Idx: 7},
	}, nil)
	ArmHBlankFrame()
	line160At, line180At := -1, -1
	simulateYM7101Frame(bus, func(visLine int) {
		if line160At < 0 && bus.regs[7] == ((1<<4)|3) {
			line160At = visLine
		}
		if line180At < 0 && bus.regs[7] == ((2<<4)|7) {
			line180At = visLine
		}
	})
	if line160At != 160 || line180At != 180 {
		t.Fatalf("[160, 180] splits fired at (%d, %d), want (160, 180)", line160At, line180At)
	}

	// Case 2: Odd coprime schedule [161, 180, 181] + SetExtendedVBlank(32) (line 192).
	bus.regs[1] = VDPReg1Default
	bus.regs[7] = 0
	SetHBlankSplits([]HBlankSplit{
		{Line: 161, Kind: HBlankSplitBackdrop, Pal: 1, Idx: 1},
		{Line: 180, Kind: HBlankSplitBackdrop, Pal: 1, Idx: 2},
		{Line: 181, Kind: HBlankSplitBackdrop, Pal: 1, Idx: 3},
	}, nil)
	SetExtendedVBlank(32) // display off at line 192
	ArmHBlankFrame()
	at161, at180, at181, atExt := -1, -1, -1, -1
	simulateYM7101Frame(bus, func(visLine int) {
		if at161 < 0 && bus.regs[7] == ((1<<4)|1) {
			at161 = visLine
		}
		if at180 < 0 && bus.regs[7] == ((1<<4)|2) {
			at180 = visLine
		}
		if at181 < 0 && bus.regs[7] == ((1<<4)|3) {
			at181 = visLine
		}
		if atExt < 0 && bus.regs[1] == VDPReg1Blank {
			atExt = visLine
		}
	})
	if at161 != 161 || at180 != 180 || at181 != 181 || atExt != 192 {
		t.Fatalf("[161, 180, 181] + extVBlank(192) fired at (%d, %d, %d, %d), want (161, 180, 181, 192)",
			at161, at180, at181, atExt)
	}

	// Case 3: Combined interval callback (every 32 lines) + split at line 40 + extVBlank at 192.
	resetHintStateForTest()
	bus.regs[1] = VDPReg1Default
	bus.regs[7] = 0
	testCallbackCount = 0
	testCallbackLines = [8]uint8{}
	SetHBlankCallback(32, testHBlankCb)
	SetHBlankSplits([]HBlankSplit{
		{Line: 40, Kind: HBlankSplitScroll, HScrollA: 77, HScrollB: -33},
	}, nil)
	SetExtendedVBlank(32) // line 192
	ArmHBlankFrame()
	scrollAt, extAt := -1, -1
	simulateYM7101Frame(bus, func(visLine int) {
		if scrollAt < 0 {
			gotHA := int16((uint16(bus.vram[VRAMHScrollBase]) << 8) | uint16(bus.vram[VRAMHScrollBase+1]))
			if gotHA == 77 {
				scrollAt = visLine
			}
		}
		if extAt < 0 && bus.regs[1] == VDPReg1Blank {
			extAt = visLine
		}
	})
	if scrollAt != 40 || extAt != 192 {
		t.Fatalf("combined cb+split+extVBlank got scroll=%d ext=%d, want 40 and 192", scrollAt, extAt)
	}
	wantCb := []uint8{32, 64, 96, 128, 160, 192}
	if testCallbackCount != len(wantCb) {
		t.Fatalf("combined callback count = %d, want %d", testCallbackCount, len(wantCb))
	}
	for i, wl := range wantCb {
		if testCallbackLines[i] != wl {
			t.Fatalf("combined callback[%d] = %d, want %d", i, testCallbackLines[i], wl)
		}
	}

	// Case 4: Boundary lines [1, 2, 223].
	resetHintStateForTest()
	bus.regs[7] = 0
	SetHBlankSplits([]HBlankSplit{
		{Line: 1, Kind: HBlankSplitBackdrop, Pal: 0, Idx: 1},
		{Line: 2, Kind: HBlankSplitBackdrop, Pal: 0, Idx: 2},
		{Line: 223, Kind: HBlankSplitBackdrop, Pal: 0, Idx: 3},
	}, nil)
	ArmHBlankFrame()
	at1, at2, at223 := -1, -1, -1
	simulateYM7101Frame(bus, func(visLine int) {
		if at1 < 0 && bus.regs[7] == 1 {
			at1 = visLine
		}
		if at2 < 0 && bus.regs[7] == 2 {
			at2 = visLine
		}
		if at223 < 0 && bus.regs[7] == 3 {
			at223 = visLine
		}
	})
	if at1 != 1 || at2 != 2 || at223 != 223 {
		t.Fatalf("boundary splits [1, 2, 223] fired at (%d, %d, %d), want (1, 2, 223)", at1, at2, at223)
	}
}

func TestApplyLine0HBlankSplitsAfterBaseFlush(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer resetHintStateForTest()

	SetHBlankSplits([]HBlankSplit{
		{Line: 0, Kind: HBlankSplitBackdrop, Pal: 3, Idx: 5},
		{Line: 60, Kind: HBlankSplitBackdrop, Pal: 1, Idx: 2},
	}, nil)

	seqBefore := HBlankFrameSeq()
	ArmHBlankFrame()
	if HBlankFrameSeq() == seqBefore {
		t.Fatalf("ArmHBlankFrame did not advance HBlankFrameSeq")
	}

	// Simulate flushScreenWithSAT overwriting base backdrop during VBlank.
	SetBackdrop(0, 0)
	if bus.regs[7] != 0 {
		t.Fatalf("expected base backdrop 0, got 0x%02X", bus.regs[7])
	}

	// Re-applying Line-0 splits restores the Line-0 split without firing Line-60 or changing Reg 10.
	reg10Before := bus.regs[10]
	ApplyLine0HBlankSplits()
	if bus.regs[7] != ((3 << 4) | 5) {
		t.Fatalf("after ApplyLine0HBlankSplits Reg7=0x%02X, want 0x%02X", bus.regs[7], (3<<4)|5)
	}
	if bus.regs[10] != reg10Before {
		t.Fatalf("ApplyLine0HBlankSplits clobbered Reg10: got %d, want %d", bus.regs[10], reg10Before)
	}

	// Line 60 split still fires on exact scanline 60 under YM7101 reload timing.
	at60 := -1
	simulateYM7101Frame(bus, func(visLine int) {
		if at60 < 0 && bus.regs[7] == ((1<<4)|2) {
			at60 = visLine
		}
	})
	if at60 != 60 {
		t.Fatalf("line 60 split fired at %d, want 60", at60)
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

	// Lines: 32, 64, 96, 128, 160, 192 -> 6 triggers before 224 under real YM7101 reload timing.
	isrLines := simulateYM7101Frame(bus, nil)
	if len(isrLines) != 6 {
		t.Fatalf("YM7101 ISR count = %d (%v), want 6 (zero wasted ISRs)", len(isrLines), isrLines)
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

func TestHBlankSplitPaletteRespectsDisplayBlanking(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer resetHintStateForTest()

	var pal [16]uint16
	pal[0] = PackBGR333(7, 0, 0)

	// 1. Active display: palette burst re-enables display (VDPReg1Default) after CRAM writes.
	SetDisplayEnabled(true)
	SetHBlankSplits([]HBlankSplit{{Line: 40, Kind: HBlankSplitPalette, Pal: 1, PaletteIdx: 0}}, [][16]uint16{pal})
	ArmHBlankFrame()
	applyHBlankSplit(&hintSplits[0])
	if bus.regs[1] != VDPReg1Default {
		t.Fatalf("active display HBlankSplitPalette: Reg1=0x%02X, want 0x%02X", bus.regs[1], VDPReg1Default)
	}

	// 2. Intentional display blanking via SetDisplayEnabled(false): must stay blanked.
	SetDisplayEnabled(false)
	ArmHBlankFrame()
	applyHBlankSplit(&hintSplits[0])
	if bus.regs[1] != VDPReg1Blank {
		t.Fatalf("HBlankSplitPalette re-enabled intentionally blanked display: Reg1=0x%02X, want 0x%02X", bus.regs[1], VDPReg1Blank)
	}

	// 3. Earlier HBlankSplitDisplayOff on the same frame: subsequent palette split must stay blanked.
	SetDisplayEnabled(true)
	SetHBlankSplits([]HBlankSplit{
		{Line: 80, Kind: HBlankSplitDisplayOff},
		{Line: 120, Kind: HBlankSplitPalette, Pal: 1, PaletteIdx: 0},
	}, [][16]uint16{pal})
	ArmHBlankFrame()
	simulateYM7101Frame(bus, nil)
	if bus.regs[1] != VDPReg1Blank {
		t.Fatalf("HBlankSplitPalette re-enabled display after HBlankSplitDisplayOff: Reg1=0x%02X, want 0x%02X", bus.regs[1], VDPReg1Blank)
	}

	// 4. Extended VBlank already turned display off: palette split must stay blanked.
	SetDisplayEnabled(true)
	SetHBlankSplits([]HBlankSplit{{Line: 200, Kind: HBlankSplitPalette, Pal: 1, PaletteIdx: 0}}, [][16]uint16{pal})
	ArmHBlankFrame()
	bus.regs[1] = VDPReg1Blank
	DisplayBlankMask |= 4
	applyHBlankSplit(&hintSplits[0])
	if bus.regs[1] != VDPReg1Blank {
		t.Fatalf("HBlankSplitPalette re-enabled display after extVBlank: Reg1=0x%02X, want 0x%02X", bus.regs[1], VDPReg1Blank)
	}
}

func TestExtendedVBlankAloneArmsAndDisablesHInt(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer resetHintStateForTest()

	SetDisplayEnabled(true)
	SetExtendedVBlank(32) // blank at line 192 with no other HBlank splits or callbacks
	ArmHBlankFrame()
	if bus.regs[0] != VDPReg0HIntEnable || bus.regs[10] != 191 {
		t.Fatalf("extVBlank-only ArmHBlankFrame: Reg0=0x%02X Reg10=%d, want Reg0=0x%02X Reg10=191",
			bus.regs[0], bus.regs[10], VDPReg0HIntEnable)
	}
	blankAt := -1
	simulateYM7101Frame(bus, func(visLine int) {
		if blankAt < 0 && bus.regs[1] == VDPReg1Blank {
			blankAt = visLine
		}
	})
	if blankAt != 192 {
		t.Fatalf("extVBlank-only blanked at line %d, want 192", blankAt)
	}

	// Clearing extended VBlank disables H-Interrupt on the next ArmHBlankFrame.
	SetExtendedVBlank(0)
	ArmHBlankFrame()
	if bus.regs[0] != VDPReg0Default || bus.regs[10] != 0xFF {
		t.Fatalf("after clearing extVBlank: Reg0=0x%02X Reg10=0x%02X, want Reg0=0x%02X Reg10=0xFF",
			bus.regs[0], bus.regs[10], VDPReg0Default)
	}
}
