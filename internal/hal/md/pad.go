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

// Controller button bitmask values returned by ReadPad.
const (
	PadUp    uint16 = 1 << 0
	PadDown  uint16 = 1 << 1
	PadLeft  uint16 = 1 << 2
	PadRight uint16 = 1 << 3
	PadA     uint16 = 1 << 4
	PadB     uint16 = 1 << 5
	PadC     uint16 = 1 << 6
	PadStart uint16 = 1 << 7
	PadX     uint16 = 1 << 8
	PadY     uint16 = 1 << 9
	PadZ     uint16 = 1 << 10
	PadMode  uint16 = 1 << 11
)

// InitPads configures Port 1 (0xA10009) and Port 2 (0xA1000B) TH pins as outputs and sets TH high.
func InitPads() {
	reg.Write8(Pad1Ctrl, 0x40)
	reg.Write8(Pad2Ctrl, 0x40)
	reg.Write8(Pad1Data, 0x40)
	reg.Write8(Pad2Data, 0x40)
}

func padDataAddr(port uint8) uint32 {
	if port == 0 {
		return Pad1Data
	}
	if port == 1 {
		return Pad2Data
	}
	panic("internal/hal/md: joypad port must be 0 or 1")
}

// ReadPad executes the 8-edge TH polling sequence for 3-button and 6-button Mega Drive controllers.
// Returns active-high button mask, whether a 6-button pad was confirmed, and whether a Sega pad responded.
func ReadPad(port uint8) (uint16, bool, bool) {
	dataAddr := padDataAddr(port)

	// Edge 1: TH = 0 -> Start, A, 0, 0, Down, Up (active-low).
	reg.Write8(dataAddr, 0x00)
	reg.Nop()
	reg.Nop()
	e1 := reg.Read8(dataAddr)
	if (e1 & 0x0C) != 0 {
		reg.Write8(dataAddr, 0x40)
		return 0, false, false
	}

	// Edge 2: TH = 1 -> C, B, Right, Left, Down, Up (active-low).
	reg.Write8(dataAddr, 0x40)
	reg.Nop()
	reg.Nop()
	e2 := reg.Read8(dataAddr)

	// Edge 3: TH = 0 (ignore).
	reg.Write8(dataAddr, 0x00)
	reg.Nop()
	reg.Nop()
	_ = reg.Read8(dataAddr)

	// Edge 4: TH = 1 (ignore).
	reg.Write8(dataAddr, 0x40)
	reg.Nop()
	reg.Nop()
	_ = reg.Read8(dataAddr)

	// Edge 5: TH = 0 -> lower nibble 0x0 signals possible 6-button pad.
	reg.Write8(dataAddr, 0x00)
	reg.Nop()
	reg.Nop()
	e5 := reg.Read8(dataAddr)

	// Edge 6: TH = 1 -> Mode, X, Y, Z in bits 3..0 (active-low).
	reg.Write8(dataAddr, 0x40)
	reg.Nop()
	reg.Nop()
	e6 := reg.Read8(dataAddr)

	// Edge 7: TH = 0 -> lower nibble 0xF confirms 6-button pad.
	reg.Write8(dataAddr, 0x00)
	reg.Nop()
	reg.Nop()
	e7 := reg.Read8(dataAddr)

	// Edge 8: TH = 1 -> restore idle state before next frame.
	reg.Write8(dataAddr, 0x40)

	var mask uint16
	if (e2 & 0x01) == 0 {
		mask |= PadUp
	}
	if (e2 & 0x02) == 0 {
		mask |= PadDown
	}
	if (e2 & 0x04) == 0 {
		mask |= PadLeft
	}
	if (e2 & 0x08) == 0 {
		mask |= PadRight
	}
	if (e1 & 0x10) == 0 {
		mask |= PadA
	}
	if (e2 & 0x10) == 0 {
		mask |= PadB
	}
	if (e2 & 0x20) == 0 {
		mask |= PadC
	}
	if (e1 & 0x20) == 0 {
		mask |= PadStart
	}

	isSixButton := (e5&0x0F) == 0x00 && (e7&0x0F) == 0x0F
	if isSixButton {
		if (e6 & 0x08) == 0 {
			mask |= PadMode
		}
		if (e6 & 0x04) == 0 {
			mask |= PadX
		}
		if (e6 & 0x02) == 0 {
			mask |= PadY
		}
		if (e6 & 0x01) == 0 {
			mask |= PadZ
		}
	}

	return mask, isSixButton, true
}
