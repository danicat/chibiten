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

// 68000 physical memory map constants for the Sega Mega Drive.
const (
	ROMStart uint32 = 0x000000
	ROMEnd   uint32 = 0x3FFFFF

	SRAMBase     uint32 = 0x200001
	SRAMReg      uint32 = 0xA130F1
	SRAMSize     uint32 = 0x8000
	MaxSRAMBytes uint32 = 0x10000

	Z80RAMBase uint32 = 0xA00000
	Z80RAMSize uint32 = 0x2000

	YM2612Addr0 uint32 = 0xA04000
	YM2612Data0 uint32 = 0xA04001
	YM2612Addr1 uint32 = 0xA04002
	YM2612Data1 uint32 = 0xA04003

	IOVersion uint32 = 0xA10001
	Pad1Data  uint32 = 0xA10003
	Pad2Data  uint32 = 0xA10005
	ExtData   uint32 = 0xA10007
	Pad1Ctrl  uint32 = 0xA10009
	Pad2Ctrl  uint32 = 0xA1000B
	ExtCtrl   uint32 = 0xA1000D

	Z80BusReq uint32 = 0xA11100
	Z80Reset  uint32 = 0xA11200

	TMSSReg   uint32 = 0xA14000
	TMSSMagic uint32 = 0x53454741

	VDPData          uint32 = 0xC00000
	VDPDataMirror    uint32 = 0xC00002
	VDPControl       uint32 = 0xC00004
	VDPControlMirror uint32 = 0xC00006
	VDPHVCounter     uint32 = 0xC00008
	PSGPort          uint32 = 0xC00011

	WRAMStart uint32 = 0xFF0000
	WRAMEnd   uint32 = 0xFFFFFF
	WRAMSize  uint32 = 0x10000
)

// Exact non-overlapping H40 (320x224) 64 KB VRAM layout from Specification 02.
const (
	VRAMSize uint32 = 0x10000

	VRAMTilesBase uint16 = 0x0000
	VRAMTilesEnd  uint16 = 0xBFFF
	VRAMTilesSize uint32 = 0xC000
	MaxTiles      uint16 = 1536
	TileBytes     uint16 = 32

	VRAMPlaneABase uint16 = 0xC000
	VRAMPlaneASize uint16 = 0x1000

	VRAMWindowBase uint16 = 0xD000
	VRAMWindowSize uint16 = 0x1000

	VRAMPlaneBBase uint16 = 0xE000
	VRAMPlaneBSize uint16 = 0x1000

	VRAMSATBase    uint16 = 0xF000
	VRAMSATSize    uint16 = 0x0400
	SATActiveBytes uint16 = 640
	MaxSprites     uint8  = 80

	VRAMReservedGapBase uint16 = 0xF400
	VRAMReservedGapSize uint16 = 0x0800

	VRAMHScrollBase    uint16 = 0xFC00
	VRAMHScrollSize    uint16 = 0x0400
	HScrollActiveBytes uint16 = 896
)

// Screen, plane, CRAM, and VSRAM geometry constants.
const (
	ScreenWidth      = 320
	ScreenHeight     = 224
	ScreenCellRows   = 28
	PlaneWidthCells  = 64
	PlaneHeightCells = 32

	CRAMPalettes     = 4
	ColorsPerPalette = 16
	CRAMColors       = 64
	CRAMBytes        = 128

	VSRAMWords = 40
	VSRAMBytes = 80
)

// Baseline H40 VDP register values from Specification 02.
const (
	VDPReg0Default     uint8 = 0x04
	VDPReg0HIntEnable  uint8 = 0x14
	VDPReg1Blank       uint8 = 0x34
	VDPReg1Default     uint8 = 0x74
	VDPReg2PlaneA      uint8 = 0x30
	VDPReg3Window      uint8 = 0x34
	VDPReg4PlaneB      uint8 = 0x07
	VDPReg5SAT         uint8 = 0x78
	VDPReg7Backdrop    uint8 = 0x00
	VDPReg10HIntCount  uint8 = 0xFF
	VDPReg11FullScroll uint8 = 0x00
	VDPReg11CellH      uint8 = 0x02
	VDPReg11LineH      uint8 = 0x03
	VDPReg12H32             uint8 = 0x00
	VDPReg12H40             uint8 = 0x81
	VDPReg12Interlace2      uint8 = 0x06
	VDPReg12HighlightShadow uint8 = 0x08
	VDPReg13HScroll         uint8 = 0x3F
	VDPReg15AutoInc2        uint8 = 0x02
	VDPReg16Plane32x32      uint8 = 0x00
	VDPReg16Plane64x32      uint8 = 0x01
	VDPReg16Plane128x32     uint8 = 0x03
	VDPReg16Plane32x64      uint8 = 0x10
	VDPReg16Plane64x64      uint8 = 0x11
	VDPReg17WindowH         uint8 = 0x00
	VDPReg18WindowV         uint8 = 0x00
)

// VDP 6-bit command codes (CD5..CD0).
const (
	CDVRAMRead   uint8 = 0x00
	CDVRAMWrite  uint8 = 0x01
	CDCRAMWrite  uint8 = 0x03
	CDVSRAMRead  uint8 = 0x04
	CDVSRAMWrite uint8 = 0x05
	CDCRAMRead   uint8 = 0x08
	CDDMAVRAM    uint8 = 0x21
	CDDMACRAM    uint8 = 0x23
	CDDMAVSRAM   uint8 = 0x25
	CDDMACopy    uint8 = 0x30
)

// VDP status register bit flags read from VDPControl (0xC00004).
const (
	VDPStatusPAL             uint16 = 1 << 0
	VDPStatusDMABusy         uint16 = 1 << 1
	VDPStatusHBlank          uint16 = 1 << 2
	VDPStatusVBlank          uint16 = 1 << 3
	VDPStatusOddFrame        uint16 = 1 << 4
	VDPStatusSpriteCollision uint16 = 1 << 5
	VDPStatusSpriteOverflow  uint16 = 1 << 6
	VDPStatusVIntPending     uint16 = 1 << 7
	VDPStatusFIFOFull        uint16 = 1 << 8
	VDPStatusFIFOEmpty       uint16 = 1 << 9
)
