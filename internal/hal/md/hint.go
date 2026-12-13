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
	hintNextCbLine       uint16
	hintExtVBlankLines   uint8
	hintExtVBlankFired   bool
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
	VDPRegWrite(10, 0xFF)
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

func nextHBlankEventLine() uint16 {
	next := uint16(ScreenHeight)
	if hintSplitIdx < hintSplitCount {
		sl := uint16(hintSplits[hintSplitIdx].Line)
		if sl < next {
			next = sl
		}
	}
	if hintCallback != nil && hintNextCbLine < next {
		next = hintNextCbLine
	}
	if hintExtVBlankLines > 0 && !hintExtVBlankFired {
		extLine := uint16(ScreenHeight) - uint16(hintExtVBlankLines)
		if extLine < next {
			next = extLine
		}
	}
	return next
}

func applyHBlankSplit(s *HBlankSplit) {
	switch s.Kind {
	case HBlankSplitPalette:
		VDPRegWrite(15, VDPReg15AutoInc2)
		reg.Write32(VDPControl, CRAMWriteCmd(uint16(s.Pal&0x03)*32))
		p := &hintPalettes[s.PaletteIdx]
		for i := 0; i < ColorsPerPalette; i += 2 {
			reg.Write32(VDPData, (uint32(p[i])<<16)|uint32(p[i+1]))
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
	}
}

// ArmHBlankFrame resets HBlank split tracking at VBlank and programs VDP Reg 10 and Reg 0
// for the first scanline split or callback interval, or disables HInt if nothing is active.
func ArmHBlankFrame() {
	hintSplitIdx = 0
	hintLine = 0
	hintExtVBlankFired = false

	for hintSplitIdx < hintSplitCount && hintSplits[hintSplitIdx].Line == 0 {
		applyHBlankSplit(&hintSplits[hintSplitIdx])
		hintSplitIdx++
	}

	if hintCallback != nil && hintCallbackInterval > 0 {
		hintNextCbLine = uint16(hintCallbackInterval)
	} else {
		hintNextCbLine = uint16(ScreenHeight)
	}

	firstLine := nextHBlankEventLine()
	if firstLine >= ScreenHeight {
		DisableHInt()
		return
	}
	hintLine = uint8(firstLine)
	EnableHInt(hintLine - 1)
}

// HBlankISR services a Level 4 H-Interrupt by executing splits/callbacks scheduled for the
// current scanline and programming VDP Reg 10 for the delta to the next event (or disabling HInt).
func HBlankISR() {
	if (reg.Read16(VDPControl) & VDPStatusVBlank) != 0 {
		return
	}
	if hintLine == 0 {
		DisableHInt()
		return
	}
	curLine := hintLine

	for hintSplitIdx < hintSplitCount && hintSplits[hintSplitIdx].Line == curLine {
		applyHBlankSplit(&hintSplits[hintSplitIdx])
		hintSplitIdx++
	}

	if hintCallback != nil && uint16(curLine) == hintNextCbLine {
		hintCallback(curLine)
		hintNextCbLine += uint16(hintCallbackInterval)
	}

	if hintExtVBlankLines > 0 && !hintExtVBlankFired && uint16(curLine) == uint16(ScreenHeight)-uint16(hintExtVBlankLines) {
		VDPRegWrite(1, VDPReg1Blank)
		hintExtVBlankFired = true
	}

	nextLine := nextHBlankEventLine()
	if nextLine >= ScreenHeight {
		hintLine = 0
		DisableHInt()
		return
	}
	delta := uint8(nextLine - uint16(curLine))
	hintLine = uint8(nextLine)
	SetHIntCounter(delta - 1)
}
