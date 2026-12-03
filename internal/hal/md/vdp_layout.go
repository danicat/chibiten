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

// Extended VRAM tile budget when configurable layout is enabled.
const MaxVRAMTiles uint16 = 2048

type vdpLayoutState struct {
	planeAXor       uint16
	planeBXor       uint16
	planeWXor       uint16
	satXor          uint16
	hscrollXor      uint16
	extraTiles      uint16
	planeSizeXor    uint8
	h32             bool
	interlace2      bool
	highlightShadow bool
}

// Keep vdpLayout zero-initialized so it resides in .bss with 0 mutable .data bytes.
var vdpLayout vdpLayoutState

func regionsOverlap32(aStart, aSize, bStart, bSize uint32) bool {
	return aStart < bStart+bSize && bStart < aStart+aSize
}

func planeDimensionsForReg16(reg16 uint8) (uint16, uint16) {
	switch reg16 {
	case VDPReg16Plane32x32:
		return 32, 32
	case VDPReg16Plane64x32:
		return 64, 32
	case VDPReg16Plane128x32:
		return 128, 32
	case VDPReg16Plane32x64:
		return 32, 64
	case VDPReg16Plane64x64:
		return 64, 64
	default:
		panic("internal/hal/md: unsupported VDP Reg 16 plane size")
	}
}

// ValidateVRAMLayoutForSize verifies Mega Drive alignment and non-overlap of the 5 VDP tables
// for the specified Reg 16 plane size and H32/H40 mode.
func ValidateVRAMLayoutForSize(planeA, planeB, planeW, sat, hscroll uint16, reg16 uint8, h32 bool) {
	wCells, hCells := planeDimensionsForReg16(reg16)
	if (planeA & 0x1FFF) != 0 {
		panic("internal/hal/md: Plane A VRAM base must be 8 KB aligned")
	}
	if (planeB & 0x1FFF) != 0 {
		panic("internal/hal/md: Plane B VRAM base must be 8 KB aligned")
	}
	windowSize := uint32(0x1000)
	satSize := uint32(0x0400)
	if h32 {
		if (planeW & 0x07FF) != 0 {
			panic("internal/hal/md: Window VRAM base must be 2 KB aligned in H32 mode")
		}
		if (sat & 0x01FF) != 0 {
			panic("internal/hal/md: SAT VRAM base must be 512 B aligned in H32 mode")
		}
		windowSize = 0x0800
		satSize = 0x0200
	} else {
		if (planeW & 0x0FFF) != 0 {
			panic("internal/hal/md: Window VRAM base must be 4 KB aligned")
		}
		if (sat & 0x03FF) != 0 {
			panic("internal/hal/md: SAT VRAM base must be 1 KB aligned")
		}
	}
	if (hscroll & 0x03FF) != 0 {
		panic("internal/hal/md: HScroll VRAM base must be 1 KB aligned")
	}

	planeBytes := uint32(wCells) * uint32(hCells) * 2
	starts := [5]uint32{uint32(planeA), uint32(planeB), uint32(planeW), uint32(sat), uint32(hscroll)}
	sizes := [5]uint32{planeBytes, planeBytes, windowSize, satSize, 0x0400}
	for i := 0; i < 5; i++ {
		if starts[i]+sizes[i] > VRAMSize {
			panic("internal/hal/md: VRAM table exceeds 64 KB VRAM")
		}
		for j := i + 1; j < 5; j++ {
			if regionsOverlap32(starts[i], sizes[i], starts[j], sizes[j]) {
				panic("internal/hal/md: VRAM layout tables overlap")
			}
		}
	}
}

// ValidateVRAMLayout verifies Mega Drive H40 alignment and non-overlap of the 5 VDP tables.
func ValidateVRAMLayout(planeA, planeB, planeW, sat, hscroll uint16) {
	ValidateVRAMLayoutForSize(planeA, planeB, planeW, sat, hscroll, VDPReg16Plane64x32, false)
}

// ResetVRAMLayout restores the default Chibiten H40 VRAM layout and 1536-tile budget.
func ResetVRAMLayout() {
	vdpLayout = vdpLayoutState{}
}

// SetVRAMLayout configures custom VRAM table addresses, unlocks full 0..2047
// tile indices (MaxVRAMTiles = 2048), and writes VDP registers 2, 3, 4, 5, and 13.
func SetVRAMLayout(planeA, planeB, planeW, sat, hscroll uint16) {
	ValidateVRAMLayoutForSize(planeA, planeB, planeW, sat, hscroll, ActivePlaneSizeReg(), vdpLayout.h32)
	vdpLayout.planeAXor = VRAMPlaneABase ^ planeA
	vdpLayout.planeBXor = VRAMPlaneBBase ^ planeB
	vdpLayout.planeWXor = VRAMWindowBase ^ planeW
	vdpLayout.satXor = VRAMSATBase ^ sat
	vdpLayout.hscrollXor = VRAMHScrollBase ^ hscroll
	vdpLayout.extraTiles = MaxVRAMTiles - MaxTiles

	VDPRegWrite(2, uint8(planeA>>10))
	VDPRegWrite(3, uint8(planeW>>10))
	VDPRegWrite(4, uint8(planeB>>13))
	VDPRegWrite(5, uint8(sat>>9))
	VDPRegWrite(13, uint8(hscroll>>10))
	_ = reg.Read16(VDPControl)
}

// SetPlaneSize configures VDP Register 16 plane dimensions after verifying active VRAM tables do not overlap.
func SetPlaneSize(reg16 uint8) {
	ValidateVRAMLayoutForSize(
		ActivePlaneABase(),
		ActivePlaneBBase(),
		ActiveWindowBase(),
		ActiveSATBase(),
		ActiveHScrollBase(),
		reg16,
		vdpLayout.h32,
	)
	vdpLayout.planeSizeXor = VDPReg16Plane64x32 ^ reg16
	VDPRegWrite(16, reg16)
}

// SetDisplayMode configures H32/H40 width and Interlace Mode 2 in VDP Register 12.
func SetDisplayMode(h32, interlace2 bool) {
	vdpLayout.h32 = h32
	vdpLayout.interlace2 = interlace2
	VDPRegWrite(12, ActiveVDPReg12())
}

// SetVRAMConfig atomically validates and applies custom VRAM table bases, Reg 16 plane size,
// and Reg 12 display mode (H32/Interlace2) in one transition.
func SetVRAMConfig(planeA, planeB, planeW, sat, hscroll uint16, reg16 uint8, h32, interlace2 bool) {
	ValidateVRAMLayoutForSize(planeA, planeB, planeW, sat, hscroll, reg16, h32)
	vdpLayout.planeAXor = VRAMPlaneABase ^ planeA
	vdpLayout.planeBXor = VRAMPlaneBBase ^ planeB
	vdpLayout.planeWXor = VRAMWindowBase ^ planeW
	vdpLayout.satXor = VRAMSATBase ^ sat
	vdpLayout.hscrollXor = VRAMHScrollBase ^ hscroll
	vdpLayout.extraTiles = MaxVRAMTiles - MaxTiles
	vdpLayout.planeSizeXor = VDPReg16Plane64x32 ^ reg16
	vdpLayout.h32 = h32
	vdpLayout.interlace2 = interlace2

	VDPRegWrite(12, ActiveVDPReg12())
	VDPRegWrite(16, reg16)
	VDPRegWrite(2, uint8(planeA>>10))
	VDPRegWrite(3, uint8(planeW>>10))
	VDPRegWrite(4, uint8(planeB>>13))
	VDPRegWrite(5, uint8(sat>>9))
	VDPRegWrite(13, uint8(hscroll>>10))
	_ = reg.Read16(VDPControl)
}

// ActivePlaneSizeReg returns the currently active VDP Register 16 plane size value.
func ActivePlaneSizeReg() uint8 { return VDPReg16Plane64x32 ^ vdpLayout.planeSizeXor }

// ActivePlaneWidthCells returns the active scroll plane width in 8x8 tile cells (32, 64, or 128).
func ActivePlaneWidthCells() uint16 {
	w, _ := planeDimensionsForReg16(ActivePlaneSizeReg())
	return w
}

// ActivePlaneHeightCells returns the active scroll plane height in 8x8 tile cells (32 or 64).
func ActivePlaneHeightCells() uint16 {
	_, h := planeDimensionsForReg16(ActivePlaneSizeReg())
	return h
}

// ActivePlaneBytes returns the active scroll plane nametable size in bytes.
func ActivePlaneBytes() uint32 {
	w, h := planeDimensionsForReg16(ActivePlaneSizeReg())
	return uint32(w) * uint32(h) * 2
}

// ActiveScreenWidth returns the active display width in pixels (256 in H32 mode, 320 in H40 mode).
func ActiveScreenWidth() uint16 {
	if vdpLayout.h32 {
		return 256
	}
	return ScreenWidth
}

// ActiveScreenHeight returns the active display height in pixels (448 in Interlace Mode 2, 224 otherwise).
func ActiveScreenHeight() uint16 {
	if vdpLayout.interlace2 {
		return 448
	}
	return ScreenHeight
}

// ActiveMaxSprites returns the active sprite table limit (64 in H32 mode, 80 in H40 mode).
func ActiveMaxSprites() uint8 {
	if vdpLayout.h32 {
		return 64
	}
	return MaxSprites
}

// ActiveVDPReg12 returns the active VDP Register 12 value combining H32/H40, Interlace Mode 2, and Highlight/Shadow.
func ActiveVDPReg12() uint8 {
	val := VDPReg12H40
	if vdpLayout.h32 {
		val = VDPReg12H32
	}
	if vdpLayout.interlace2 {
		val |= VDPReg12Interlace2
	}
	if vdpLayout.highlightShadow {
		val |= VDPReg12HighlightShadow
	}
	return val
}

// ActivePlaneABase returns the currently configured Plane A VRAM address.
func ActivePlaneABase() uint16 { return VRAMPlaneABase ^ vdpLayout.planeAXor }

// ActivePlaneBBase returns the currently configured Plane B VRAM address.
func ActivePlaneBBase() uint16 { return VRAMPlaneBBase ^ vdpLayout.planeBXor }

// ActiveWindowBase returns the currently configured Window VRAM address.
func ActiveWindowBase() uint16 { return VRAMWindowBase ^ vdpLayout.planeWXor }

// ActiveSATBase returns the currently configured SAT VRAM address.
func ActiveSATBase() uint16 { return VRAMSATBase ^ vdpLayout.satXor }

// ActiveHScrollBase returns the currently configured HScroll table VRAM address.
func ActiveHScrollBase() uint16 { return VRAMHScrollBase ^ vdpLayout.hscrollXor }

// ActiveMaxTiles returns the currently active tile budget (1536 default, 2048 when configured).
func ActiveMaxTiles() uint16 { return MaxTiles + vdpLayout.extraTiles }
