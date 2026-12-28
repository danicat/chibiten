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

package md

import "github.com/danicat/chibiten/internal/hal/reg"

// HBlank / Level 4 H-Interrupt constants and split kinds.
const (
	// VDPReg0HIntBit is the VDP Register 0 IE1 bit (bit 4) enabling Level 4 H-Interrupts.
	// VDPReg0HIntEnable (0x14 = VDPReg0Default | VDPReg0HIntBit) is defined in memmap.go.
	VDPReg0HIntBit uint8 = 0x10

	MaxHBlankSplits   = 8
	MaxHBlankPalettes = 4

	HBlankSplitNone       uint8 = 0
	HBlankSplitPalette    uint8 = 1
	HBlankSplitBackdrop   uint8 = 2
	HBlankSplitScroll     uint8 = 3
	HBlankSplitDisplayOff uint8 = 4
)

// HBlankSplit describes a single scanline-triggered VDP split operation.
// Line is the first visible scanline (0..223) where the change takes effect.
type HBlankSplit struct {
	Line       uint8
	Kind       uint8
	Pal        uint8
	Idx        uint8
	PaletteIdx uint8
	HScrollA   int16
	HScrollB   int16
}

var (
	hintSplits           [MaxHBlankSplits]HBlankSplit
	hintPalettes         [MaxHBlankPalettes][ColorsPerPalette]uint16
	hintSplitCount       uint8
	hintSplitIdx         uint8
	hintCallbackInterval uint8
	hintCallback         func(line uint8)
	hintLine             uint8
	hintNextLine         uint16
	hintReg10            uint8
	hintNextCbLine       uint16
	hintExtVBlankLines uint8
	// HintFrameSeq is a monotonically wrapping frame sequence number incremented on every ArmHBlankFrame call.
	HintFrameSeq uint16
)

// SetHIntCounter programs VDP Register 10 with the H-Interrupt scanline counter.
func SetHIntCounter(lines uint8) {
	VDPRegWrite(10, lines)
}

// EnableHInt sets VDP Register 10 to everyNLines and enables Level 4 H-Interrupts in Register 0.
func EnableHInt(everyNLines uint8) {
	SetHIntCounter(everyNLines)
	VDPRegWrite(0, VDPReg0Default|VDPReg0HIntEnable)
}

// DisableHInt clears the Level 4 H-Interrupt enable bit in VDP Register 0
// and parks the H-Int scanline counter at 0xFF so it cannot underflow during active display.
func DisableHInt() {
	VDPRegWrite(0, VDPReg0Default)
	hintReg10 = 0xFF
	VDPRegWrite(10, 0xFF)
}

// HBlankFrameSeq returns a monotonically wrapping frame sequence number incremented
// on every ArmHBlankFrame call at VBlank.
func HBlankFrameSeq() uint16 {
	return HintFrameSeq
}

// ApplyLine0HBlankSplits applies all staged HBlank splits scheduled for visible scanline 0.
// Call after VBlank base CRAM/backdrop/HScroll flushes so Line-0 splits are not overwritten.
func ApplyLine0HBlankSplits() {
	for i := uint8(0); i < hintSplitCount && hintSplits[i].Line == 0; i++ {
		applyHBlankSplit(&hintSplits[i])
	}
}

// ClearHBlankSplits clears all staged HBlank split entries and palettes without performing VDP MMIO.
func ClearHBlankSplits() {
	hintSplits = [MaxHBlankSplits]HBlankSplit{}
	hintPalettes = [MaxHBlankPalettes][ColorsPerPalette]uint16{}
	hintSplitCount = 0
	hintSplitIdx = 0
}

// SetHBlankSplits copies splits and palettes into fixed static tables sorted ascending by Line.
func SetHBlankSplits(splits []HBlankSplit, palettes [][16]uint16) {
	if len(splits) > MaxHBlankSplits {
		panic("internal/hal/md: HBlank split count exceeds MaxHBlankSplits")
	}
	if len(palettes) > MaxHBlankPalettes {
		panic("internal/hal/md: HBlank palette count exceeds MaxHBlankPalettes")
	}

	ClearHBlankSplits()

	for p := 0; p < len(palettes); p++ {
		for c := 0; c < ColorsPerPalette; c++ {
			hintPalettes[p][c] = palettes[p][c] & 0x0EEE
		}
	}

	var n uint8
	for i := 0; i < len(splits); i++ {
		s := splits[i]
		if s.Kind == HBlankSplitNone {
			continue
		}
		if int(s.Line) >= ScreenHeight {
			panic("internal/hal/md: HBlank split line out of range")
		}
		switch s.Kind {
		case HBlankSplitPalette:
			if s.Pal >= CRAMPalettes {
				panic("internal/hal/md: HBlank palette index out of range")
			}
			if int(s.PaletteIdx) >= len(palettes) {
				panic("internal/hal/md: HBlank palette slot out of range")
			}
		case HBlankSplitBackdrop:
			if s.Pal >= CRAMPalettes || s.Idx >= ColorsPerPalette {
				panic("internal/hal/md: HBlank backdrop palette or color out of range")
			}
		case HBlankSplitScroll:
			// HScrollA and HScrollB accept any signed 16-bit offset.
		case HBlankSplitDisplayOff:
			// Turns display off via VDPRegWrite(1, VDPReg1Blank).
		default:
			panic("internal/hal/md: unknown HBlank split kind")
		}
		hintSplits[n] = s
		n++
	}
	hintSplitCount = n

	for i := uint8(1); i < hintSplitCount; i++ {
		key := hintSplits[i]
		j := i
		for j > 0 && hintSplits[j-1].Line > key.Line {
			hintSplits[j] = hintSplits[j-1]
			j--
		}
		hintSplits[j] = key
	}
}

// SetHBlankCallback registers an interval HBlank callback invoked every everyNLines scanlines.
// Passing fn == nil clears the callback.
func SetHBlankCallback(everyNLines uint8, fn func(line uint8)) {
	if fn == nil {
		hintCallbackInterval = 0
		hintCallback = nil
		return
	}
	if everyNLines == 0 {
		panic("internal/hal/md: HBlank callback interval must be >= 1")
	}
	hintCallbackInterval = everyNLines
	hintCallback = fn
}

// SetExtendedVBlank configures early display-off lines (0..64) before VBlank at scanline ScreenHeight - lines.
func SetExtendedVBlank(lines uint8) {
	if lines > 64 {
		panic("internal/hal/md: extended VBlank lines must be <= 64")
	}
	hintExtVBlankLines = lines
}

// ExtendedVBlankLines returns the configured extended VBlank scanline count (0..64).
func ExtendedVBlankLines() uint8 {
	return hintExtVBlankLines
}

func nextHBlankEventAfter(afterLine uint16) uint16 {
	next := uint16(ScreenHeight)
	for i := hintSplitIdx; i < hintSplitCount; i++ {
		sl := uint16(hintSplits[i].Line)
		if sl > afterLine {
			if sl < next {
				next = sl
			}
			break
		}
	}
	if hintCallback != nil && hintCallbackInterval > 0 {
		cb := hintNextCbLine
		for cb <= afterLine {
			cb += uint16(hintCallbackInterval)
		}
		if cb < next {
			next = cb
		}
	}
	if hintExtVBlankLines > 0 && (DisplayBlankMask&4) == 0 {
		extLine := uint16(ScreenHeight) - uint16(hintExtVBlankLines)
		if extLine > afterLine && extLine < next {
			next = extLine
		}
	}
	return next
}

// WaitHBlank spins briefly until VDP status reports HBlank so CRAM writes land
// outside active display and avoid visible CRAM dots on H40 YM7101 silicon.
func WaitHBlank() {
	for spin := 0; spin < 64 && (reg.Read16(VDPControl)&VDPStatusHBlank) == 0; spin++ {
	}
}

func applyHBlankSplit(s *HBlankSplit) {
	switch s.Kind {
	case HBlankSplitPalette:
		// 16 CRAM words (8 longwords) exceed the ~122-cycle H40 HBlank window;
		// wait for HBlank and blank display around the burst to prevent CRAM dots,
		// without re-enabling a display that is already intentionally blanked.
		VDPRegWrite(15, VDPReg15AutoInc2)
		blank := DisplayBlankMask == 0
		if blank {
			WaitHBlank()
			VDPRegWrite(1, VDPReg1Blank)
		}
		reg.Write32(VDPControl, CRAMWriteCmd(uint16(s.Pal&0x03)*32))
		p := &hintPalettes[s.PaletteIdx]
		for i := 0; i < ColorsPerPalette; i += 2 {
			reg.Write32(VDPData, (uint32(p[i])<<16)|uint32(p[i+1]))
		}
		if blank {
			VDPRegWrite(1, VDPReg1Default)
		}
	case HBlankSplitBackdrop:
		VDPRegWrite(7, ((s.Pal&0x03)<<4)|(s.Idx&0x0F))
	case HBlankSplitScroll:
		VDPRegWrite(15, VDPReg15AutoInc2)
		reg.Write32(VDPControl, VRAMWriteCmd(ActiveHScrollBase()))
		reg.Write16(VDPData, uint16(s.HScrollA))
		reg.Write16(VDPData, uint16(s.HScrollB))
	case HBlankSplitDisplayOff:
		VDPRegWrite(1, VDPReg1Blank)
		DisplayBlankMask |= 2
	}
}

// ArmHBlankFrame resets HBlank split tracking at VBlank and programs VDP Reg 10 and Reg 0
// for the first scanline split or callback interval, or disables HInt if nothing is active.
//
// On real YM7101 silicon, Reg 10 is latched into the internal scanline counter at the exact
// moment the counter underflows (before HBlankISR runs), so writing Reg 10 inside an ISR
// takes effect on the subsequent underflow. When two events exist and 2*ev1 > ev2, this
// schedules an intermediate prep interrupt at ev1/2 so Reg 10 is armed before ev1 fires.
func ArmHBlankFrame() {
	HintFrameSeq++
	hintSplitIdx = 0
	hintLine = 0
	hintNextLine = 0
	DisplayBlankMask &= 1

	ApplyLine0HBlankSplits()
	for hintSplitIdx < hintSplitCount && hintSplits[hintSplitIdx].Line == 0 {
		hintSplitIdx++
	}

	if hintCallback != nil && hintCallbackInterval > 0 {
		hintNextCbLine = uint16(hintCallbackInterval)
	} else {
		hintNextCbLine = uint16(ScreenHeight)
	}

	ev1 := nextHBlankEventAfter(0)
	if ev1 >= ScreenHeight {
		DisableHInt()
		return
	}
	ev2 := nextHBlankEventAfter(ev1)
	firstStep := ev1
	if ev2 < ScreenHeight && ev1*2 > ev2 {
		firstStep = ev1 >> 1
	}
	hintLine = uint8(firstStep)
	hintNextLine = firstStep * 2
	hintReg10 = uint8(firstStep - 1)
	EnableHInt(hintReg10)
}

// HBlankISR services a Level 4 H-Interrupt by executing splits/callbacks scheduled for the
// current scanline and pre-programming VDP Reg 10 for the underflow after the already-committed
// next interrupt (matching YM7101 hardware reload timing).
func HBlankISR() {
	if (reg.Read16(VDPControl) & VDPStatusVBlank) != 0 {
		return
	}
	if hintLine == 0 {
		DisableHInt()
		return
	}
	if hintSplitCount == 0 && hintExtVBlankLines == 0 && hintCallback != nil {
		curLine := hintLine
		next := uint16(curLine) + uint16(hintCallbackInterval)
		if next >= ScreenHeight {
			hintLine = 0
			DisableHInt()
		} else {
			hintLine = uint8(next)
		}
		hintCallback(curLine)
		return
	}
	hblankISRSlow()
}

func hblankISRSlow() {
	curLine := hintLine
	nextISR := hintNextLine

	if hintExtVBlankLines > 0 && (DisplayBlankMask&4) == 0 && uint16(curLine) == uint16(ScreenHeight)-uint16(hintExtVBlankLines) {
		VDPRegWrite(1, VDPReg1Blank)
		DisplayBlankMask |= 4
	}

	for hintSplitIdx < hintSplitCount && hintSplits[hintSplitIdx].Line == curLine {
		applyHBlankSplit(&hintSplits[hintSplitIdx])
		hintSplitIdx++
	}

	if hintCallback != nil && uint16(curLine) == hintNextCbLine {
		hintCallback(curLine)
		hintNextCbLine += uint16(hintCallbackInterval)
	}

	nextEvent := nextHBlankEventAfter(uint16(curLine))
	if nextEvent >= ScreenHeight {
		hintLine = 0
		hintNextLine = 0
		DisableHInt()
		return
	}

	afterNext := nextHBlankEventAfter(nextISR)
	var newReg10 uint8
	if afterNext >= ScreenHeight {
		newReg10 = 0xFF
	} else {
		newReg10 = uint8(afterNext - nextISR - 1)
	}
	if newReg10 != hintReg10 {
		hintReg10 = newReg10
		SetHIntCounter(newReg10)
	}
	hintLine = uint8(nextISR)
	hintNextLine = nextISR + uint16(newReg10) + 1
}
