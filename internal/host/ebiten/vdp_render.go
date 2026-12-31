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

package ebiten

import (
	"errors"
	"os"
	"strings"
	"sync/atomic"
)

// unrestrictedOverride stores tri-state desktop limit mode:
// 0 = inspect CHIBITEN_UNRESTRICTED env var (default honest hardware limits),
// 1 = forced honest hardware limits (false),
// 2 = forced unrestricted Steam/desktop bypass (true).
var unrestrictedOverride atomic.Int32

// UnrestrictedDesktop reports whether the opt-in commercial Steam/desktop bypass
// (CHIBITEN_UNRESTRICTED=1 or SetUnrestrictedDesktop(true)) is active.
// Defaults to false so desktop/WASM runs enforce authentic Mega Drive / Sega CD limits.
func UnrestrictedDesktop() bool {
	switch unrestrictedOverride.Load() {
	case 1:
		return false
	case 2:
		return true
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CHIBITEN_UNRESTRICTED"))) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// SetUnrestrictedDesktop explicitly enables or disables the desktop hardware-limit bypass
// (overriding CHIBITEN_UNRESTRICTED). Default is false (honest hardware limits).
func SetUnrestrictedDesktop(enabled bool) {
	if enabled {
		unrestrictedOverride.Store(2)
	} else {
		unrestrictedOverride.Store(1)
	}
}

// ResetUnrestrictedDesktop clears any explicit SetUnrestrictedDesktop override and
// restores CHIBITEN_UNRESTRICTED environment-variable detection.
func ResetUnrestrictedDesktop() {
	unrestrictedOverride.Store(0)
}

// Hardware-authentic Mega Drive H40 VDP dimensions and memory layout constants.
const (
	ScreenWidth               = 320
	ScreenWidthH32            = 256
	ScreenHeight              = 224
	ScreenHeightInterlaced    = 448
	ScreenCellRows            = 28
	VRAMSize                  = 65536
	MaxTiles                  = 1536
	MaxVRAMTiles              = 2048
	TileBytes                 = 32
	TileBytesInterlaced       = 64
	PlaneWidthCells           = 64
	PlaneHeightCells          = 32
	MaxSprites                = 80
	MaxSpritesH32             = 64
	MaxSpritesPerScanline     = 20
	MaxSpritesPerScanlineH32  = 16
	MaxSpritePixelsPerLine    = 320
	MaxSpritePixelsPerLineH32 = 256
	MaxExtendedVBlankLines    = 64

	VDPStatusVBlank          uint16 = 0x0008
	VDPStatusSpriteCollision uint16 = 0x0020
	VDPStatusSpriteOverflow  uint16 = 0x0040
	VDPStatusFIFOEmpty       uint16 = 0x0200

	VRAMTilesBase   uint16 = 0x0000
	VRAMPlaneABase  uint16 = 0xC000
	VRAMWindowBase  uint16 = 0xD000
	VRAMPlaneBBase  uint16 = 0xE000
	VRAMSATBase     uint16 = 0xF000
	VRAMHScrollBase uint16 = 0xFC00
)

// HScrollMode selects Mega Drive VDP Register 11 horizontal scroll granularity.
type HScrollMode uint8

const (
	HScrollFull HScrollMode = 0x00
	HScrollCell HScrollMode = 0x02
	HScrollLine HScrollMode = 0x03
)

// VScrollMode selects Mega Drive VDP Register 11 vertical scroll granularity.
type VScrollMode uint8

const (
	VScrollFull  VScrollMode = 0x00
	VScroll2Tile VScrollMode = 0x01
)

type vdpHBlankKind uint8

const (
	vdpHBlankPalette vdpHBlankKind = iota + 1
	vdpHBlankBackdrop
	vdpHBlankScroll
)

type vdpHBlankSplit struct {
	line     uint8
	kind     vdpHBlankKind
	pal      uint8
	idx      uint8
	hScrollA int16
	hScrollB int16
	colors   [16]uint16
}

// VDPRenderer faithfully simulates the Sega Mega Drive H40 (320x224) VDP in pure Go.
// It enforces the 64 KB VRAM layout, locked blank Tile 0, BGR333 quantization, layer
// priorities, Plane/Window clipping, Shadow/Highlight mode, and the strict 20-sprites/scanline limit.
type VDPRenderer struct {
	VRAM  [VRAMSize]byte
	CRAM  [4][16]uint16
	VSRAM [40]uint16

	planeABase  uint16
	planeBBase  uint16
	planeWBase  uint16
	satBase     uint16
	hscrollBase uint16
	maxTiles    uint16

	PlaneWidth          int
	PlaneHeight         int
	H32Mode             bool
	Interlace2          bool
	ExtendedVBlankLines uint8

	BackdropPal uint8
	BackdropIdx uint8

	HScrollMode     HScrollMode
	PerLineHScroll  bool
	PerColVScroll   bool
	HighlightShadow bool

	WinRight  bool
	WinXCells uint8
	WinDown   bool
	WinYCells uint8

	DisplayEnabled bool

	hblankSplits           [16]vdpHBlankSplit
	hblankSplitCount       int
	hblankCallback         func(line uint8, vdp *VDPRenderer)
	hblankCallbackInterval uint8
	hblankScrollOverride   bool
	hblankOverrideHA       int16
	hblankOverrideHB       int16

	ScanlineOverflowCount  uint32
	LastFrameOverflowLines [ScreenHeight]bool
	SpriteCollision        bool
	SpriteOverflow         bool
	CurrentScanline        uint8
	inVBlank               bool

	FrameRGBA           [ScreenWidth * ScreenHeight * 4]byte
	FrameRGBAInterlaced []byte

	// SuperVDP holds the Sega 32X SuperVDP framebuffer, CRAM, and mixing state.
	// Disabled (SuperVDPModeBlank) by default so Mega Drive / Sega CD rendering is unchanged.
	SuperVDP       SuperVDP
	activeSuperVDP *SuperVDP
}

// NewVDPRenderer creates and resets a Mega Drive H40 VDP software renderer.
func NewVDPRenderer() *VDPRenderer {
	r := &VDPRenderer{}
	r.Reset()
	return r
}

// Reset clears VRAM, CRAM, VSRAM, layout, scroll, highlight/shadow, window state, HBlank state, and overflow counters.
func (r *VDPRenderer) Reset() {
	r.VRAM = [VRAMSize]byte{}
	r.CRAM = [4][16]uint16{}
	r.VSRAM = [40]uint16{}
	r.planeABase = VRAMPlaneABase
	r.planeBBase = VRAMPlaneBBase
	r.planeWBase = VRAMWindowBase
	r.satBase = VRAMSATBase
	r.hscrollBase = VRAMHScrollBase
	r.maxTiles = MaxTiles
	r.PlaneWidth = PlaneWidthCells
	r.PlaneHeight = PlaneHeightCells
	r.H32Mode = false
	r.Interlace2 = false
	r.ExtendedVBlankLines = 0
	r.BackdropPal = 0
	r.BackdropIdx = 0
	r.HScrollMode = HScrollFull
	r.PerLineHScroll = false
	r.PerColVScroll = false
	r.HighlightShadow = false
	r.WinRight = false
	r.WinXCells = 0
	r.WinDown = false
	r.WinYCells = 0
	r.DisplayEnabled = true
	r.ClearHBlank()
	r.ScanlineOverflowCount = 0
	r.LastFrameOverflowLines = [ScreenHeight]bool{}
	r.SpriteCollision = false
	r.SpriteOverflow = false
	r.CurrentScanline = 0
	r.inVBlank = false
	r.FrameRGBA = [ScreenWidth * ScreenHeight * 4]byte{}
	r.FrameRGBAInterlaced = nil
	r.SuperVDP.Reset()
	r.activeSuperVDP = nil
}

// ClearHBlank removes all registered scanline HBlank splits, callbacks, and per-line scroll overrides.
func (r *VDPRenderer) ClearHBlank() {
	r.hblankSplitCount = 0
	r.hblankCallback = nil
	r.hblankCallbackInterval = 0
	r.hblankScrollOverride = false
	r.hblankOverrideHA = 0
	r.hblankOverrideHB = 0
}

// AddHBlankPaletteSplit schedules a 16-color CRAM palette replacement starting at visible scanline line (0..223).
func (r *VDPRenderer) AddHBlankPaletteSplit(line, pal uint8, colors [16]uint16) {
	if int(line) >= ScreenHeight {
		panic("vdp: HBlank split line out of range")
	}
	if pal >= 4 {
		panic("vdp: HBlank palette index out of range")
	}
	if r.hblankSplitCount >= len(r.hblankSplits) {
		panic("vdp: HBlank split limit exceeded")
	}
	var masked [16]uint16
	for i := 0; i < 16; i++ {
		masked[i] = colors[i] & 0x0EEE
	}
	r.hblankSplits[r.hblankSplitCount] = vdpHBlankSplit{
		line:   line,
		kind:   vdpHBlankPalette,
		pal:    pal,
		colors: masked,
	}
	r.hblankSplitCount++
}

// AddHBlankBackdropSplit schedules a backdrop color change starting at visible scanline line (0..223).
func (r *VDPRenderer) AddHBlankBackdropSplit(line, pal, idx uint8) {
	if int(line) >= ScreenHeight {
		panic("vdp: HBlank split line out of range")
	}
	if pal >= 4 || idx >= 16 {
		panic("vdp: HBlank backdrop palette or index out of range")
	}
	if r.hblankSplitCount >= len(r.hblankSplits) {
		panic("vdp: HBlank split limit exceeded")
	}
	r.hblankSplits[r.hblankSplitCount] = vdpHBlankSplit{
		line: line,
		kind: vdpHBlankBackdrop,
		pal:  pal,
		idx:  idx,
	}
	r.hblankSplitCount++
}

// AddHBlankScrollSplit schedules an active HScroll override starting at visible scanline line (0..223).
func (r *VDPRenderer) AddHBlankScrollSplit(line uint8, hA, hB int16) {
	if int(line) >= ScreenHeight {
		panic("vdp: HBlank split line out of range")
	}
	if r.hblankSplitCount >= len(r.hblankSplits) {
		panic("vdp: HBlank split limit exceeded")
	}
	r.hblankSplits[r.hblankSplitCount] = vdpHBlankSplit{
		line:     line,
		kind:     vdpHBlankScroll,
		hScrollA: hA,
		hScrollB: hB,
	}
	r.hblankSplitCount++
}

// SetHBlankCallback registers an HBlank callback invoked every everyNLines active scanlines
// (with line = first visible scanline 0..223 where changes take effect). Passing fn == nil clears it.
func (r *VDPRenderer) SetHBlankCallback(everyNLines uint8, fn func(line uint8, vdp *VDPRenderer)) {
	if fn == nil {
		r.hblankCallback = nil
		r.hblankCallbackInterval = 0
		return
	}
	if everyNLines == 0 {
		panic("vdp: HBlank callback interval must be >= 1")
	}
	r.hblankCallbackInterval = everyNLines
	r.hblankCallback = fn
}

// SetHBlankActiveScroll overrides or clears the active scanline HScroll for subsequent lines in the current frame.
func (r *VDPRenderer) SetHBlankActiveScroll(hasOverride bool, hA, hB int16) {
	r.hblankScrollOverride = hasOverride
	r.hblankOverrideHA = hA
	r.hblankOverrideHB = hB
}

func (r *VDPRenderer) activePlaneA() uint16 {
	if r.maxTiles == 0 {
		return VRAMPlaneABase
	}
	return r.planeABase
}

func (r *VDPRenderer) activePlaneB() uint16 {
	if r.maxTiles == 0 {
		return VRAMPlaneBBase
	}
	return r.planeBBase
}

func (r *VDPRenderer) activeWindow() uint16 {
	if r.maxTiles == 0 {
		return VRAMWindowBase
	}
	return r.planeWBase
}

func (r *VDPRenderer) activeSAT() uint16 {
	if r.maxTiles == 0 {
		return VRAMSATBase
	}
	return r.satBase
}

func (r *VDPRenderer) activeHScroll() uint16 {
	if r.maxTiles == 0 {
		return VRAMHScrollBase
	}
	return r.hscrollBase
}

// ActiveMaxTiles returns the active tile index budget (1536 default, 2048 when configured).
func (r *VDPRenderer) ActiveMaxTiles() uint16 {
	if r.maxTiles == 0 {
		return MaxTiles
	}
	return r.maxTiles
}

func (r *VDPRenderer) activePlaneWidth() int {
	if r.PlaneWidth == 0 {
		return PlaneWidthCells
	}
	return r.PlaneWidth
}

func (r *VDPRenderer) activePlaneHeight() int {
	if r.PlaneHeight == 0 {
		return PlaneHeightCells
	}
	return r.PlaneHeight
}

func (r *VDPRenderer) planeDims(planeBase uint16) (int, int) {
	if planeBase == r.activeWindow() {
		if r.H32Mode {
			return 32, 32
		}
		return 64, 32
	}
	return r.activePlaneWidth(), r.activePlaneHeight()
}

// ActiveScreenWidth returns the active horizontal pixel resolution (256 in H32, 320 in H40).
func (r *VDPRenderer) ActiveScreenWidth() int {
	if r.H32Mode {
		return ScreenWidthH32
	}
	return ScreenWidth
}

// ActiveScreenHeight returns the active vertical pixel resolution (448 in Interlace2, 224 otherwise).
func (r *VDPRenderer) ActiveScreenHeight() int {
	if r.Interlace2 {
		return ScreenHeightInterlaced
	}
	return ScreenHeight
}

func (r *VDPRenderer) activeMaxSprites() uint8 {
	if r.H32Mode {
		return MaxSpritesH32
	}
	return MaxSprites
}

func regionsOverlap(aStart, aSize, bStart, bSize int) bool {
	return aStart < bStart+bSize && bStart < aStart+aSize
}

func validateVRAMLayout(planeA, planeB, planeW, sat, hscroll uint16, wCells, hCells int, h32 bool) {
	if (planeA & 0x1FFF) != 0 {
		panic("vdp: Plane A VRAM base must be 8 KB aligned")
	}
	if (planeB & 0x1FFF) != 0 {
		panic("vdp: Plane B VRAM base must be 8 KB aligned")
	}
	winSize := 0x1000
	satSize := 0x0400
	if h32 {
		if (planeW & 0x07FF) != 0 {
			panic("vdp: Window VRAM base must be 2 KB aligned in H32 mode")
		}
		if (sat & 0x01FF) != 0 {
			panic("vdp: SAT VRAM base must be 512 B aligned in H32 mode")
		}
		winSize = 0x0800
		satSize = 0x0200
	} else {
		if (planeW & 0x0FFF) != 0 {
			panic("vdp: Window VRAM base must be 4 KB aligned")
		}
		if (sat & 0x03FF) != 0 {
			panic("vdp: SAT VRAM base must be 1 KB aligned")
		}
	}
	if (hscroll & 0x03FF) != 0 {
		panic("vdp: HScroll VRAM base must be 1 KB aligned")
	}
	planeSize := wCells * hCells * 2
	starts := [5]int{int(planeA), int(planeB), int(planeW), int(sat), int(hscroll)}
	sizes := [5]int{planeSize, planeSize, winSize, satSize, 0x0400}
	for i := 0; i < 5; i++ {
		if starts[i]+sizes[i] > VRAMSize {
			panic("vdp: VRAM table exceeds 64 KB VRAM")
		}
		for j := i + 1; j < 5; j++ {
			if regionsOverlap(starts[i], sizes[i], starts[j], sizes[j]) {
				panic("vdp: VRAM layout tables overlap")
			}
		}
	}
}

// SetVRAMLayout configures custom VRAM table addresses and unlocks full 0..2047 tile indices.
func (r *VDPRenderer) SetVRAMLayout(planeA, planeB, planeW, sat, hscroll uint16) {
	validateVRAMLayout(planeA, planeB, planeW, sat, hscroll, r.activePlaneWidth(), r.activePlaneHeight(), r.H32Mode)
	r.planeABase = planeA
	r.planeBBase = planeB
	r.planeWBase = planeW
	r.satBase = sat
	r.hscrollBase = hscroll
	r.maxTiles = MaxVRAMTiles
}

// SetPlaneSize configures the tile nametable dimensions (32x32, 64x32, 128x32, 32x64, or 64x64).
func (r *VDPRenderer) SetPlaneSize(wCells, hCells int) {
	if (wCells != 32 && wCells != 64 && wCells != 128) || (hCells != 32 && hCells != 64) || (wCells == 128 && hCells == 64) {
		panic("vdp: illegal Mega Drive plane size")
	}
	validateVRAMLayout(r.activePlaneA(), r.activePlaneB(), r.activeWindow(), r.activeSAT(), r.activeHScroll(), wCells, hCells, r.H32Mode)
	r.PlaneWidth = wCells
	r.PlaneHeight = hCells
}

// SetDisplayMode selects H32 (256px wide) vs H40 (320px wide) and Interlace Mode 2 (448 lines).
func (r *VDPRenderer) SetDisplayMode(h32, interlace2 bool) {
	validateVRAMLayout(r.activePlaneA(), r.activePlaneB(), r.activeWindow(), r.activeSAT(), r.activeHScroll(), r.activePlaneWidth(), r.activePlaneHeight(), h32)
	r.H32Mode = h32
	r.Interlace2 = interlace2
	if h32 && r.WinXCells > 16 {
		r.WinXCells = 16
	}
}

// SetVRAMConfig atomically validates and applies custom VRAM table bases, plane size, and display mode.
func (r *VDPRenderer) SetVRAMConfig(planeA, planeB, planeW, sat, hscroll uint16, wCells, hCells int, h32, interlace2 bool) {
	if (wCells != 32 && wCells != 64 && wCells != 128) || (hCells != 32 && hCells != 64) || (wCells == 128 && hCells == 64) {
		panic("vdp: illegal Mega Drive plane size")
	}
	validateVRAMLayout(planeA, planeB, planeW, sat, hscroll, wCells, hCells, h32)
	r.planeABase = planeA
	r.planeBBase = planeB
	r.planeWBase = planeW
	r.satBase = sat
	r.hscrollBase = hscroll
	r.maxTiles = MaxVRAMTiles
	r.PlaneWidth = wCells
	r.PlaneHeight = hCells
	r.H32Mode = h32
	r.Interlace2 = interlace2
	if h32 && r.WinXCells > 16 {
		r.WinXCells = 16
	}
}

// SetExtendedVBlankLines configures top/bottom extended VBlank letterboxing (0..64 scanlines).
func (r *VDPRenderer) SetExtendedVBlankLines(lines uint8) {
	if lines > MaxExtendedVBlankLines {
		panic("vdp: ExtendedVBlankLines must be <= 64")
	}
	r.ExtendedVBlankLines = lines
}

// StatusFlags returns Mega Drive VDP status register bits (VBlank, SpriteCollision, SpriteOverflow, FIFOEmpty).
func (r *VDPRenderer) StatusFlags() uint16 {
	flags := VDPStatusFIFOEmpty
	if r.inVBlank {
		flags |= VDPStatusVBlank
	}
	if r.SpriteCollision {
		flags |= VDPStatusSpriteCollision
	}
	if r.SpriteOverflow {
		flags |= VDPStatusSpriteOverflow
	}
	return flags
}

// HVCounter returns the packed 16-bit (V<<8 | H) counter for the current scanline.
func (r *VDPRenderer) HVCounter() uint16 {
	return uint16(r.CurrentScanline) << 8
}

// CopyVRAMToVRAM performs hardware-faithful sequential byte copy inside 64 KB VRAM.
func (r *VDPRenderer) CopyVRAMToVRAM(srcVRAM, dstVRAM, byteCount uint16) {
	if byteCount == 0 {
		return
	}
	if uint32(srcVRAM)+uint32(byteCount) > VRAMSize {
		panic("vdp: CopyVRAMToVRAM source range exceeds 64 KB VRAM")
	}
	if uint32(dstVRAM)+uint32(byteCount) > VRAMSize {
		panic("vdp: CopyVRAMToVRAM destination range exceeds 64 KB VRAM")
	}
	for i := uint16(0); i < byteCount; i++ {
		r.VRAM[dstVRAM+i] = r.VRAM[srcVRAM+i]
	}
}

// FillVRAM fills byteCount bytes of 64 KB VRAM starting at dstVRAM with fillByte.
func (r *VDPRenderer) FillVRAM(dstVRAM uint16, fillByte uint8, byteCount uint16) {
	if byteCount == 0 {
		return
	}
	if uint32(dstVRAM)+uint32(byteCount) > VRAMSize {
		panic("vdp: FillVRAM exceeds 64 KB VRAM bounds")
	}
	for i := uint16(0); i < byteCount; i++ {
		r.VRAM[dstVRAM+i] = fillByte
	}
}

// SetDisplayEnabled toggles active display output (VDP Reg 1 bit 6).
// When disabled, RenderFrame outputs solid backdrop color across the screen.
func (r *VDPRenderer) SetDisplayEnabled(enabled bool) {
	r.DisplayEnabled = enabled
}

// VDPSetHighlightShadow enables or disables Mega Drive VDP Shadow/Highlight mode (Reg 12 bit 3).
func (r *VDPRenderer) VDPSetHighlightShadow(enabled bool) {
	r.HighlightShadow = enabled
}

// PackBGR333 quantizes 3-bit RGB channels (0..7) into Mega Drive CRAM BGR333 format.
func PackBGR333(red, green, blue uint8) uint16 {
	if red > 7 {
		red = 7
	}
	if green > 7 {
		green = 7
	}
	if blue > 7 {
		blue = 7
	}
	return (uint16(blue) << 9) | (uint16(green) << 5) | (uint16(red) << 1)
}

// BGR333ToRGBA expands a 9-bit CRAM BGR333 color word to 8-bit RGBA using (c<<5)|(c<<2)|(c>>1).
func BGR333ToRGBA(c uint16) (red, green, blue, alpha uint8) {
	r3 := uint8((c >> 1) & 0x07)
	g3 := uint8((c >> 5) & 0x07)
	b3 := uint8((c >> 9) & 0x07)
	return (r3 << 5) | (r3 << 2) | (r3 >> 1),
		(g3 << 5) | (g3 << 2) | (g3 >> 1),
		(b3 << 5) | (b3 << 2) | (b3 >> 1),
		255
}

// SetPaletteColor sets a CRAM entry using 3-bit RGB channels (0..7).
func (r *VDPRenderer) SetPaletteColor(pal, idx, red, green, blue uint8) {
	r.SetCRAMRaw(pal, idx, PackBGR333(red, green, blue))
}

// SetCRAMRaw sets a raw 9-bit BGR333 color word in CRAM.
func (r *VDPRenderer) SetCRAMRaw(pal, idx uint8, bgr333 uint16) {
	if pal >= 4 || idx >= 16 {
		panic("vdp: CRAM palette or index out of range")
	}
	r.CRAM[pal][idx] = bgr333 & 0x0EEE
}

// SetBackdrop sets the backdrop palette and color index (VDP Reg 7).
func (r *VDPRenderer) SetBackdrop(pal, idx uint8) {
	if pal >= 4 || idx >= 16 {
		panic("vdp: backdrop palette or index out of range")
	}
	r.BackdropPal = pal
	r.BackdropIdx = idx
}

// LoadTile writes a 32-byte 8x8 4bpp tile into VRAM. Tile 0 is locked blank.
func (r *VDPRenderer) LoadTile(tileIdx uint16, data [32]byte) {
	maxTiles := r.ActiveMaxTiles()
	if tileIdx == 0 || tileIdx >= maxTiles {
		panic("vdp: tile index out of active VRAM budget")
	}
	off := int(tileIdx) * TileBytes
	copy(r.VRAM[off:off+TileBytes], data[:])
}

// LoadTilesBulk copies packed 8x8 4bpp tile data from a string into VRAM starting at startTile.
func (r *VDPRenderer) LoadTilesBulk(startTile uint16, tileBytes string) {
	if len(tileBytes) == 0 {
		return
	}
	if (len(tileBytes) % TileBytes) != 0 {
		panic("vdp: LoadTilesBulk byte length must be a multiple of 32")
	}
	maxTiles := r.ActiveMaxTiles()
	if startTile == 0 || startTile >= maxTiles {
		panic("vdp: LoadTilesBulk startTile out of active VRAM budget")
	}
	tileCount := len(tileBytes) / TileBytes
	if int(startTile)+tileCount > int(maxTiles) {
		panic("vdp: LoadTilesBulk exceeds active VRAM tile budget")
	}
	off := int(startTile) * TileBytes
	copy(r.VRAM[off:off+len(tileBytes)], tileBytes)
}

// LoadTilesBytes copies packed 8x8 4bpp tile data from a byte slice into VRAM starting at startTile.
func (r *VDPRenderer) LoadTilesBytes(startTile uint16, tileBytes []byte) {
	if len(tileBytes) == 0 {
		return
	}
	if (len(tileBytes) % TileBytes) != 0 {
		panic("vdp: LoadTilesBytes byte length must be a multiple of 32")
	}
	maxTiles := r.ActiveMaxTiles()
	if startTile == 0 || startTile >= maxTiles {
		panic("vdp: LoadTilesBytes startTile out of active VRAM budget")
	}
	tileCount := len(tileBytes) / TileBytes
	if int(startTile)+tileCount > int(maxTiles) {
		panic("vdp: LoadTilesBytes exceeds active VRAM tile budget")
	}
	off := int(startTile) * TileBytes
	copy(r.VRAM[off:off+len(tileBytes)], tileBytes)
}

// LoadRawTiles writes tileCount 8x8 4bpp tiles from data into VRAM starting at dstTile.
func (r *VDPRenderer) LoadRawTiles(dstTile uint16, data []byte, tileCount uint16) {
	if tileCount == 0 {
		return
	}
	need := int(tileCount) * TileBytes
	if len(data) < need {
		panic("vdp: LoadRawTiles data slice shorter than tileCount*32")
	}
	r.LoadTilesBytes(dstTile, data[:need])
}

func (r *VDPRenderer) requirePlaneBase(planeBase uint16) {
	if planeBase != r.activePlaneA() && planeBase != r.activeWindow() && planeBase != r.activePlaneB() {
		panic("vdp: invalid plane VRAM base address")
	}
}

// LoadPlaneBulk copies big-endian 16-bit nametable words directly into Plane A, Window, or Plane B VRAM.
func (r *VDPRenderer) LoadPlaneBulk(planeBase uint16, planeBytes string) {
	r.requirePlaneBase(planeBase)
	if len(planeBytes) == 0 {
		return
	}
	if (len(planeBytes) & 1) != 0 {
		panic("vdp: LoadPlaneBulk byte length must be even")
	}
	pw, ph := r.planeDims(planeBase)
	maxBytes := pw * ph * 2
	if len(planeBytes) > maxBytes {
		panic("vdp: LoadPlaneBulk exceeds active plane VRAM size")
	}
	copy(r.VRAM[planeBase:int(planeBase)+len(planeBytes)], planeBytes)
}

// PackCell builds a 16-bit VDP nametable or sprite attribute cell word using the default 1536-tile budget.
func PackCell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) uint16 {
	if tileIdx >= MaxTiles {
		panic("vdp: tile index out of 48 KB VRAM budget")
	}
	return encodeCell(tileIdx, pal, hFlip, vFlip, prio)
}

// PackCell builds a 16-bit VDP nametable or sprite attribute cell word using this renderer's active tile budget.
func (r *VDPRenderer) PackCell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) uint16 {
	if tileIdx >= r.ActiveMaxTiles() {
		panic("vdp: tile index out of active VRAM budget")
	}
	return encodeCell(tileIdx, pal, hFlip, vFlip, prio)
}

func encodeCell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) uint16 {
	w := tileIdx & 0x07FF
	w |= (uint16(pal) & 0x03) << 13
	if hFlip {
		w |= 1 << 11
	}
	if vFlip {
		w |= 1 << 12
	}
	if prio {
		w |= 1 << 15
	}
	return w
}

// SetTileCell writes a nametable cell word into the active Plane A, Window, or Plane B region.
func (r *VDPRenderer) SetTileCell(planeBase uint16, x, y uint8, cell uint16) {
	r.requirePlaneBase(planeBase)
	pw, ph := r.planeDims(planeBase)
	if int(x) >= pw || int(y) >= ph {
		panic("vdp: plane cell coordinates out of bounds")
	}
	addr := planeBase + (uint16(y)*uint16(pw)+uint16(x))*2
	r.VRAM[addr] = uint8(cell >> 8)
	r.VRAM[addr+1] = uint8(cell)
}

// SetPlaneCell writes a nametable cell word into the active Plane A, Window, or Plane B region.
func (r *VDPRenderer) SetPlaneCell(planeBase uint16, x, y uint8, cell uint16) {
	r.SetTileCell(planeBase, x, y, cell)
}

// WritePlaneCellAddr writes a nametable cell word to an exact VRAM address inside active Plane A, Window, or Plane B.
func (r *VDPRenderer) WritePlaneCellAddr(vramAddr uint16, cell uint16) {
	if (vramAddr & 1) != 0 {
		panic("vdp: unaligned plane cell VRAM address")
	}
	pa := uint32(r.activePlaneA())
	pw := uint32(r.activeWindow())
	pb := uint32(r.activePlaneB())
	planeBytes := uint32(r.activePlaneWidth() * r.activePlaneHeight() * 2)
	winBytes := uint32(0x1000)
	if r.H32Mode {
		winBytes = 0x0800
	}
	addr := uint32(vramAddr)
	inA := addr >= pa && addr < pa+planeBytes
	inW := addr >= pw && addr < pw+winBytes
	inB := addr >= pb && addr < pb+planeBytes
	if !inA && !inW && !inB {
		panic("vdp: VRAM address outside Plane A, Window, or Plane B regions")
	}
	r.VRAM[vramAddr] = uint8(cell >> 8)
	r.VRAM[vramAddr+1] = uint8(cell)
}

// VDPMapHLine writes count nametable words horizontally from tiles starting at (x, y) on planeBase.
func (r *VDPRenderer) VDPMapHLine(planeBase uint16, tiles []uint16, x, y, count uint16) {
	r.requirePlaneBase(planeBase)
	if count == 0 {
		return
	}
	pw, ph := r.planeDims(planeBase)
	if int(y) >= ph || int(x)+int(count) > pw {
		panic("vdp: VDPMapHLine coordinates out of bounds")
	}
	if int(count) > len(tiles) {
		panic("vdp: VDPMapHLine count exceeds tiles slice")
	}
	for i := uint16(0); i < count; i++ {
		addr := planeBase + ((y*uint16(pw) + x + i) * 2)
		r.VRAM[addr] = uint8(tiles[i] >> 8)
		r.VRAM[addr+1] = uint8(tiles[i])
	}
}

// VDPMapVLine writes count nametable words vertically from tiles starting at (x, y) on planeBase.
func (r *VDPRenderer) VDPMapVLine(planeBase uint16, tiles []uint16, x, y, count uint16) {
	r.requirePlaneBase(planeBase)
	if count == 0 {
		return
	}
	pw, ph := r.planeDims(planeBase)
	if int(x) >= pw || int(y)+int(count) > ph {
		panic("vdp: VDPMapVLine coordinates out of bounds")
	}
	if int(count) > len(tiles) {
		panic("vdp: VDPMapVLine count exceeds tiles slice")
	}
	for i := uint16(0); i < count; i++ {
		addr := planeBase + (((y+i)*uint16(pw) + x) * 2)
		r.VRAM[addr] = uint8(tiles[i] >> 8)
		r.VRAM[addr+1] = uint8(tiles[i])
	}
}

// VDPMapFillRect fills a w x h tile rectangle at (x, y) on planeBase starting from attr
// and incrementing the cell word by inc after each cell left-to-right, top-to-bottom.
func (r *VDPRenderer) VDPMapFillRect(planeBase uint16, attr uint16, x, y, w, h, inc uint16) {
	r.requirePlaneBase(planeBase)
	if w == 0 || h == 0 {
		return
	}
	pw, ph := r.planeDims(planeBase)
	if int(x)+int(w) > pw || int(y)+int(h) > ph {
		panic("vdp: VDPMapFillRect bounds out of range")
	}
	cur := attr
	for yy := uint16(0); yy < h; yy++ {
		for xx := uint16(0); xx < w; xx++ {
			addr := planeBase + (((y+yy)*uint16(pw) + x + xx) * 2)
			r.VRAM[addr] = uint8(cur >> 8)
			r.VRAM[addr+1] = uint8(cur)
			cur += inc
		}
	}
}

func (r *VDPRenderer) writeHScrollEntry(off int, planeA, planeB int16) {
	r.VRAM[off] = uint8(uint16(planeA) >> 8)
	r.VRAM[off+1] = uint8(uint16(planeA))
	r.VRAM[off+2] = uint8(uint16(planeB) >> 8)
	r.VRAM[off+3] = uint8(uint16(planeB))
}

// SetHScrollMode selects full-screen (0x00), 8-pixel cell-row (0x02), or per-line (0x03) HScroll mode.
func (r *VDPRenderer) SetHScrollMode(mode HScrollMode) {
	if mode != HScrollFull && mode != HScrollCell && mode != HScrollLine {
		panic("vdp: invalid HScroll mode")
	}
	r.HScrollMode = mode
	r.PerLineHScroll = mode == HScrollLine
}

// VDPSetScrollMode configures both horizontal (0=Full, 2=Cell, 3=Line) and vertical (0=Full, 1=2-tile) scroll modes.
func (r *VDPRenderer) VDPSetScrollMode(hmode, vmode uint8) {
	r.SetHScrollMode(HScrollMode(hmode))
	if vmode != uint8(VScrollFull) && vmode != uint8(VScroll2Tile) {
		panic("vdp: invalid VScroll mode")
	}
	r.PerColVScroll = vmode == uint8(VScroll2Tile)
}

// SetScrollFull sets full-screen horizontal and vertical scroll offsets for Plane A (isPlaneB=false) or Plane B.
func (r *VDPRenderer) SetScrollFull(isPlaneB bool, hScroll, vScroll int16) {
	hs := r.activeHScroll()
	if isPlaneB {
		r.VRAM[hs+2] = uint8(uint16(hScroll) >> 8)
		r.VRAM[hs+3] = uint8(uint16(hScroll))
		r.VSRAM[1] = uint16(vScroll)
	} else {
		r.VRAM[hs] = uint8(uint16(hScroll) >> 8)
		r.VRAM[hs+1] = uint8(uint16(hScroll))
		r.VSRAM[0] = uint16(vScroll)
	}
}

// SetVScrollFull writes full-screen vertical scroll offsets for Plane A and Plane B into VSRAM.
func (r *VDPRenderer) SetVScrollFull(planeA, planeB int16) {
	r.VSRAM[0] = uint16(planeA)
	r.VSRAM[1] = uint16(planeB)
}

// SetHScrollCell sets one 8-pixel cell-row HScroll entry (row 0..27) at hscrollBase + row*32 and enables cell mode.
func (r *VDPRenderer) SetHScrollCell(row uint8, planeA, planeB int16) {
	if row >= ScreenCellRows {
		panic("vdp: HScroll cell row out of range")
	}
	r.SetHScrollMode(HScrollCell)
	r.writeHScrollEntry(int(r.activeHScroll())+int(row)*32, planeA, planeB)
}

// SetHScrollLine sets per-scanline horizontal scroll offsets in active HScroll VRAM and enables line mode.
func (r *VDPRenderer) SetHScrollLine(line uint8, planeA, planeB int16) {
	if int(line) >= ScreenHeight {
		panic("vdp: HScroll scanline out of range")
	}
	r.SetHScrollMode(HScrollLine)
	r.writeHScrollEntry(int(r.activeHScroll())+int(line)*4, planeA, planeB)
}

// SetVScrollColumn sets per-two-tile-column vertical scroll offsets in VSRAM and enables column mode.
func (r *VDPRenderer) SetVScrollColumn(col uint8, planeA, planeB int16) {
	if col >= 20 {
		panic("vdp: VSRAM column index must be 0..19")
	}
	r.PerColVScroll = true
	r.VSRAM[int(col)*2] = uint16(planeA)
	r.VSRAM[int(col)*2+1] = uint16(planeB)
}

// SetWindow configures the non-scrolling Window clip region.
func (r *VDPRenderer) SetWindow(right bool, xCells uint8, down bool, yCells uint8) {
	maxXCells := uint8(20)
	if r.H32Mode {
		maxXCells = 16
	}
	if xCells > maxXCells {
		xCells = maxXCells
	}
	if yCells > 28 {
		yCells = 28
	}
	r.WinRight = right
	r.WinXCells = xCells
	r.WinDown = down
	r.WinYCells = yCells
}

// WriteSATEntry writes an 8-byte hardware sprite record into active SAT VRAM.
func (r *VDPRenderer) WriteSATEntry(slot uint8, y, sizeLink, attr, x uint16) {
	if slot >= r.activeMaxSprites() {
		panic("vdp: SAT slot out of range")
	}
	off := int(r.activeSAT()) + int(slot)*8
	r.VRAM[off] = uint8(y >> 8)
	r.VRAM[off+1] = uint8(y)
	r.VRAM[off+2] = uint8(sizeLink >> 8)
	r.VRAM[off+3] = uint8(sizeLink)
	r.VRAM[off+4] = uint8(attr >> 8)
	r.VRAM[off+5] = uint8(attr)
	r.VRAM[off+6] = uint8(x >> 8)
	r.VRAM[off+7] = uint8(x)
}

// ClearSAT zeroes the active SAT VRAM region (512 bytes in H32, 1 KB in H40).
func (r *VDPRenderer) ClearSAT() {
	sat := int(r.activeSAT())
	satBytes := 0x400
	if r.H32Mode {
		satBytes = 0x200
	}
	for i := sat; i < sat+satBytes; i++ {
		r.VRAM[i] = 0
	}
}

type lineSprite struct {
	x        int
	y        int
	wTiles   int
	hTiles   int
	maxWidth int
	baseTile uint16
	pal      uint8
	hFlip    bool
	vFlip    bool
	prio     bool
}

func (r *VDPRenderer) readVRAM16(addr uint16) uint16 {
	return (uint16(r.VRAM[addr]) << 8) | uint16(r.VRAM[addr+1])
}

func (r *VDPRenderer) sampleTilePixel(tileIdx uint16, px, py int, hFlip, vFlip bool) uint8 {
	if tileIdx == 0 || tileIdx >= r.ActiveMaxTiles() {
		return 0
	}
	if hFlip {
		px = 7 - px
	}
	if vFlip {
		py = 7 - py
	}
	off := int(tileIdx)*TileBytes + py*4 + (px >> 1)
	b := r.VRAM[off]
	if (px & 1) == 0 {
		return (b >> 4) & 0x0F
	}
	return b & 0x0F
}

func (r *VDPRenderer) sampleTilePixelInterlace2(tileIdx uint16, px, py int, hFlip, vFlip bool) uint8 {
	if tileIdx == 0 || int(tileIdx)*2 >= int(r.ActiveMaxTiles()) {
		return 0
	}
	if hFlip {
		px = 7 - px
	}
	if vFlip {
		py = 15 - py
	}
	off := int(tileIdx)*TileBytesInterlaced + py*4 + (px >> 1)
	if off < 0 || off >= VRAMSize {
		return 0
	}
	b := r.VRAM[off]
	if (px & 1) == 0 {
		return (b >> 4) & 0x0F
	}
	return b & 0x0F
}

func (r *VDPRenderer) samplePlane(planeBase uint16, px, py int) (colorIdx uint8, pal uint8, prio bool) {
	wCells, hCells := r.planeDims(planeBase)
	px &= wCells*8 - 1
	cellX := px >> 3
	var cellY int
	if r.Interlace2 {
		py &= hCells*16 - 1
		cellY = py >> 4
	} else {
		py &= hCells*8 - 1
		cellY = py >> 3
	}
	cell := r.readVRAM16(planeBase + uint16((cellY*wCells+cellX)*2))
	tileIdx := cell & 0x07FF
	prio = (cell & (1 << 15)) != 0
	if tileIdx == 0 {
		return 0, 0, prio
	}
	hFlip := (cell & (1 << 11)) != 0
	vFlip := (cell & (1 << 12)) != 0
	pal = uint8((cell >> 13) & 0x03)
	if r.Interlace2 {
		colorIdx = r.sampleTilePixelInterlace2(tileIdx, px&7, py&15, hFlip, vFlip)
	} else {
		colorIdx = r.sampleTilePixel(tileIdx, px&7, py&7, hFlip, vFlip)
	}
	return colorIdx, pal, prio
}

func (r *VDPRenderer) inWindow(x, y int) bool {
	winXCells := int(r.WinXCells)
	if r.H32Mode && winXCells > 16 {
		winXCells = 16
	}
	inH := false
	if r.WinRight {
		inH = x >= winXCells*16
	} else if winXCells > 0 {
		inH = x < winXCells*16
	}

	cellH := 8
	if r.Interlace2 {
		cellH = 16
	}
	inV := false
	if r.WinDown {
		inV = y >= int(r.WinYCells)*cellH
	} else if r.WinYCells > 0 {
		inV = y < int(r.WinYCells)*cellH
	}
	return inH || inV
}

func compositePlaneOrBackdrop(backdropPal, backdropIdx, aCol, aPal uint8, aPrio bool, bCol, bPal uint8, bPrio bool) (uint8, uint8) {
	switch {
	case aCol != 0 && aPrio:
		return aPal, aCol
	case bCol != 0 && bPrio:
		return bPal, bCol
	case aCol != 0:
		return aPal, aCol
	case bCol != 0:
		return bPal, bCol
	default:
		return backdropPal, backdropIdx
	}
}

func fillRGBASpan(dst []byte, startOff, count int, r, g, b, a uint8) {
	for i := 0; i < count; i++ {
		p := startOff + i*4
		dst[p] = r
		dst[p+1] = g
		dst[p+2] = b
		dst[p+3] = a
	}
}

// RenderFrame renders the active frame into r.FrameRGBA (and r.FrameRGBAInterlaced when Interlace2 is enabled)
// and updates scanline, sprite overflow, sprite collision, and status telemetry.
func (r *VDPRenderer) RenderFrame() {
	r.ScanlineOverflowCount = 0
	r.LastFrameOverflowLines = [ScreenHeight]bool{}
	r.SpriteCollision = false
	r.SpriteOverflow = false
	r.CurrentScanline = 0
	r.inVBlank = false

	directColorHook, rasterHook, shOverrideActive, shOverrideEnabled := snapshotDesktopHooks()
	highlightShadow := r.HighlightShadow
	if shOverrideActive {
		highlightShadow = shOverrideEnabled
	}

	activeW := r.ActiveScreenWidth()
	activeH := r.ActiveScreenHeight()
	if r.Interlace2 {
		need := activeW * activeH * 4
		if len(r.FrameRGBAInterlaced) != need {
			r.FrameRGBAInterlaced = make([]byte, need)
		}
	}

	sv := r.ActiveSuperVDP()
	superActive := sv != nil && sv.Mode != SuperVDPModeBlank
	if sv != nil {
		sv.inVBlank = false
	}

	if !r.DisplayEnabled {
		br, bg, bb, ba := BGR333ToRGBA(r.CRAM[r.BackdropPal][r.BackdropIdx])
		fillRGBASpan(r.FrameRGBA[:], 0, ScreenWidth*ScreenHeight, br, bg, bb, ba)
		if r.Interlace2 {
			fillRGBASpan(r.FrameRGBAInterlaced, 0, activeW*activeH, br, bg, bb, ba)
		}
		if superActive {
			sv.compositeOverBackdrop(r.FrameRGBA[:], activeW, ScreenHeight)
		}
		if directColorHook != nil {
			directColorHook(r)
		}
		r.CurrentScanline = ScreenHeight
		r.inVBlank = true
		if sv != nil {
			sv.inVBlank = true
			sv.CommitVBlank()
		}
		return
	}

	satBase := r.activeSAT()
	hscrollBase := r.activeHScroll()
	planeABase := r.activePlaneA()
	planeBBase := r.activePlaneB()
	windowBase := r.activeWindow()

	pw := r.activePlaneWidth()
	ph := r.activePlaneHeight()
	pwMask := pw*8 - 1
	phMask := ph*8 - 1
	if r.Interlace2 {
		phMask = ph*16 - 1
	}

	maxSprites := MaxSprites
	maxSpritesPerLine := MaxSpritesPerScanline
	maxSpritePixelsPerLine := MaxSpritePixelsPerLine
	if r.H32Mode {
		maxSprites = MaxSpritesH32
		maxSpritesPerLine = MaxSpritesPerScanlineH32
		maxSpritePixelsPerLine = MaxSpritePixelsPerLineH32
	}

	activeCutoff := ScreenHeight - int(r.ExtendedVBlankLines)
	if r.Interlace2 {
		activeCutoff *= 2
	}
	if activeCutoff < 0 {
		activeCutoff = 0
	}

	hasHBlank := r.hblankSplitCount > 0 || r.hblankCallback != nil || rasterHook != nil
	var savedCRAM [4][16]uint16
	var savedBackdropPal, savedBackdropIdx uint8
	if hasHBlank {
		savedCRAM = r.CRAM
		savedBackdropPal = r.BackdropPal
		savedBackdropIdx = r.BackdropIdx
		r.hblankScrollOverride = false
		r.hblankOverrideHA = 0
		r.hblankOverrideHB = 0
	}

	for y := 0; y < activeH; y++ {
		visLine := y
		if r.Interlace2 {
			visLine = y >> 1
		}
		r.CurrentScanline = uint8(visLine)

		if y >= activeCutoff {
			r.inVBlank = true
			if sv != nil && !sv.inVBlank {
				sv.inVBlank = true
				sv.CommitVBlank()
			}
			br, bg, bb, ba := BGR333ToRGBA(r.CRAM[r.BackdropPal][r.BackdropIdx])
			if r.Interlace2 {
				fillRGBASpan(r.FrameRGBAInterlaced, y*activeW*4, activeW, br, bg, bb, ba)
			} else {
				fillRGBASpan(r.FrameRGBA[:], y*ScreenWidth*4, ScreenWidth, br, bg, bb, ba)
			}
			continue
		}

		if hasHBlank && (!r.Interlace2 || (y&1) == 0) {
			for i := 0; i < r.hblankSplitCount; i++ {
				sp := &r.hblankSplits[i]
				if int(sp.line) == visLine {
					switch sp.kind {
					case vdpHBlankPalette:
						r.CRAM[sp.pal] = sp.colors
					case vdpHBlankBackdrop:
						r.BackdropPal = sp.pal
						r.BackdropIdx = sp.idx
					case vdpHBlankScroll:
						r.hblankScrollOverride = true
						r.hblankOverrideHA = sp.hScrollA
						r.hblankOverrideHB = sp.hScrollB
					}
				}
			}
			if r.hblankCallback != nil && visLine > 0 && (visLine%int(r.hblankCallbackInterval)) == 0 {
				r.hblankCallback(uint8(visLine), r)
			}
			if rasterHook != nil {
				rasterHook(uint8(visLine), r)
			}
		}

		var lineSprites [MaxSpritesPerScanline]lineSprite
		lineSpriteCount := 0
		spritePixelsOnLine := 0
		seenNonZeroX := false

		// Walk SAT in link order starting at sprite 0, enforcing scanline sprite/pixel limits and X=0 masking.
		idx := uint8(0)
		for visited := 0; visited < maxSprites; visited++ {
			base := satBase + uint16(idx)*8
			w0 := r.readVRAM16(base)
			w1 := r.readVRAM16(base + 2)
			w2 := r.readVRAM16(base + 4)
			w3 := r.readVRAM16(base + 6)

			var sy, tileH int
			if r.Interlace2 {
				sy = int(w0&0x03FF) - 256
				tileH = 16
			} else {
				sy = int(w0&0x01FF) - 128
				tileH = 8
			}
			wTiles := int((w1>>10)&0x03) + 1
			hTiles := int((w1>>8)&0x03) + 1
			link := uint8(w1 & 0x7F)
			rawX := w3 & 0x01FF
			sx := int(rawX) - 128

			if y >= sy && y < sy+hTiles*tileH {
				if rawX == 0 && seenNonZeroX {
					break
				}
				if rawX != 0 {
					seenNonZeroX = true
				}
				if lineSpriteCount >= maxSpritesPerLine || spritePixelsOnLine >= maxSpritePixelsPerLine {
					r.ScanlineOverflowCount++
					r.LastFrameOverflowLines[visLine] = true
					r.SpriteOverflow = true
					break
				}
				wPx := wTiles * 8
				remain := maxSpritePixelsPerLine - spritePixelsOnLine
				maxW := wPx
				overflowAfter := false
				if wPx > remain {
					maxW = remain
					overflowAfter = true
				}
				lineSprites[lineSpriteCount] = lineSprite{
					x:        sx,
					y:        sy,
					wTiles:   wTiles,
					hTiles:   hTiles,
					maxWidth: maxW,
					baseTile: w2 & 0x07FF,
					pal:      uint8((w2 >> 13) & 0x03),
					hFlip:    (w2 & (1 << 11)) != 0,
					vFlip:    (w2 & (1 << 12)) != 0,
					prio:     (w2 & (1 << 15)) != 0,
				}
				lineSpriteCount++
				spritePixelsOnLine += wPx
				if overflowAfter {
					r.ScanlineOverflowCount++
					r.LastFrameOverflowLines[visLine] = true
					r.SpriteOverflow = true
					break
				}
			}

			if link == 0 || int(link) >= maxSprites {
				break
			}
			idx = link
		}

		var hScrollA, hScrollB int
		if r.hblankScrollOverride {
			hScrollA = int(r.hblankOverrideHA)
			hScrollB = int(r.hblankOverrideHB)
		} else {
			hOff := hscrollBase
			if r.PerLineHScroll || r.HScrollMode == HScrollLine {
				hOff += uint16(visLine) * 4
			} else if r.HScrollMode == HScrollCell {
				hOff += uint16(visLine&^7) * 4
			}
			hScrollA = int(int16(r.readVRAM16(hOff)))
			hScrollB = int(int16(r.readVRAM16(hOff + 2)))
		}

		var dstBuf []byte
		var rowOut int
		if r.Interlace2 {
			dstBuf = r.FrameRGBAInterlaced
			rowOut = y * activeW * 4
		} else {
			dstBuf = r.FrameRGBA[:]
			rowOut = y * ScreenWidth * 4
		}

		var superLine [ScreenWidth]uint16
		if superActive {
			sv.decodeScanline(visLine, activeW, &superLine)
		}

		fineA := hScrollA & 15
		fineB := hScrollB & 15
		for x := 0; x < activeW; x++ {
			vColA := 0
			vColB := 0
			if r.PerColVScroll {
				if x >= fineA {
					vColA = (x - fineA) >> 4
					if vColA >= 20 {
						vColA = 19
					}
				}
				if x >= fineB {
					vColB = (x - fineB) >> 4
					if vColB >= 20 {
						vColB = 19
					}
				}
			}
			vScrollA := int(int16(r.VSRAM[vColA*2]))
			vScrollB := int(int16(r.VSRAM[vColB*2+1]))

			// Sample Plane B.
			pxB := (x - hScrollB) & pwMask
			pyB := (y + vScrollB) & phMask
			bCol, bPal, bPrio := r.samplePlane(planeBBase, pxB, pyB)

			// Sample Window or Plane A.
			var aCol, aPal uint8
			var aPrio bool
			if r.inWindow(x, y) {
				aCol, aPal, aPrio = r.samplePlane(windowBase, x, y)
			} else {
				pxA := (x - hScrollA) & pwMask
				pyA := (y + vScrollA) & phMask
				aCol, aPal, aPrio = r.samplePlane(planeABase, pxA, pyA)
			}

			// Sample winning non-transparent sprite pixel on this scanline in link order,
			// and detect hardware sprite-to-sprite collision when >= 2 sprites overlap.
			var sCol, sPal uint8
			var sPrio bool
			for si := 0; si < lineSpriteCount; si++ {
				sp := lineSprites[si]
				lx := x - sp.x
				if lx < 0 || lx >= sp.maxWidth {
					continue
				}
				ly := y - sp.y
				tx := lx >> 3
				px := lx & 7
				var ty, py int
				if r.Interlace2 {
					ty = ly >> 4
					py = ly & 15
				} else {
					ty = ly >> 3
					py = ly & 7
				}
				if sp.hFlip {
					tx = sp.wTiles - 1 - tx
					px = 7 - px
				}
				if sp.vFlip {
					ty = sp.hTiles - 1 - ty
					if r.Interlace2 {
						py = 15 - py
					} else {
						py = 7 - py
					}
				}
				// Mega Drive multi-tile sprites store tiles in column-major order.
				tile := sp.baseTile + uint16(tx*sp.hTiles+ty)
				var cIdx uint8
				if r.Interlace2 {
					cIdx = r.sampleTilePixelInterlace2(tile, px, py, false, false)
				} else {
					cIdx = r.sampleTilePixel(tile, px, py, false, false)
				}
				if cIdx != 0 {
					if sCol == 0 {
						sCol = cIdx
						sPal = sp.pal
						sPrio = sp.prio
						if r.SpriteCollision {
							break
						}
					} else {
						r.SpriteCollision = true
						break
					}
				}
			}

			finalPal := r.BackdropPal
			finalIdx := r.BackdropIdx
			shadeLevel := 1 // 0=Shadow, 1=Normal, 2=Highlight

			if !highlightShadow {
				// Standard Mega Drive VDP priority order:
				// High Sprite -> High Plane A/W -> High Plane B -> Low Sprite -> Low Plane A/W -> Low Plane B -> Backdrop.
				switch {
				case sCol != 0 && sPrio:
					finalPal, finalIdx = sPal, sCol
				case aCol != 0 && aPrio:
					finalPal, finalIdx = aPal, aCol
				case bCol != 0 && bPrio:
					finalPal, finalIdx = bPal, bCol
				case sCol != 0:
					finalPal, finalIdx = sPal, sCol
				case aCol != 0:
					finalPal, finalIdx = aPal, aCol
				case bCol != 0:
					finalPal, finalIdx = bPal, bCol
				}
			} else {
				// Shadow/Highlight mode (Reg 12 bit 3):
				// Background starts at Shadow unless Plane A/W or Plane B cell has priority.
				if aPrio || bPrio {
					shadeLevel = 1
				} else {
					shadeLevel = 0
				}
				planeHighWins := (aCol != 0 && aPrio) || (bCol != 0 && bPrio)
				spriteWins := sCol != 0 && (sPrio || !planeHighWins)
				if spriteWins && sPal == 3 && (sCol == 14 || sCol == 15) {
					finalPal, finalIdx = compositePlaneOrBackdrop(r.BackdropPal, r.BackdropIdx, aCol, aPal, aPrio, bCol, bPal, bPrio)
					if sCol == 14 {
						if shadeLevel < 2 {
							shadeLevel++
						}
					} else {
						shadeLevel = 0
					}
				} else if spriteWins {
					finalPal, finalIdx = sPal, sCol
					if sPrio || sCol == 14 {
						shadeLevel = 1
					}
				} else {
					finalPal, finalIdx = compositePlaneOrBackdrop(r.BackdropPal, r.BackdropIdx, aCol, aPal, aPrio, bCol, bPal, bPrio)
				}
			}

			cr, cg, cb, ca := BGR333ToRGBA(r.CRAM[finalPal][finalIdx])
			if highlightShadow {
				switch shadeLevel {
				case 0:
					cr >>= 1
					cg >>= 1
					cb >>= 1
				case 2:
					cr = 128 + (cr >> 1)
					cg = 128 + (cg >> 1)
					cb = 128 + (cb >> 1)
				}
			}
			if superActive {
				mdOpaque := sCol != 0 || aCol != 0 || bCol != 0
				s32xCol := superLine[x]
				through := (s32xCol & 0x8000) != 0
				// Real Sega 32X SuperVDP mixing (/YS, PRI, Through):
				// - Over Genesis backdrop (!mdOpaque, /YS asserted): 32X always wins.
				// - Over opaque Genesis Plane A/B/Window/Sprite (mdOpaque):
				//   PRI=1: 32X in front, Genesis pokes through where Through=1.
				//   PRI=0: Genesis in front, 32X shows where Through=1.
				use32X := !mdOpaque || (sv.Priority != through)
				if use32X {
					cr, cg, cb, ca = BGR555ToRGBA(s32xCol)
				}
			}
			p := rowOut + x*4
			dstBuf[p] = cr
			dstBuf[p+1] = cg
			dstBuf[p+2] = cb
			dstBuf[p+3] = ca
		}

		if !r.Interlace2 && r.H32Mode {
			br, bg, bb, ba := BGR333ToRGBA(r.CRAM[r.BackdropPal][r.BackdropIdx])
			fillRGBASpan(r.FrameRGBA[:], rowOut+activeW*4, ScreenWidth-activeW, br, bg, bb, ba)
		}
	}

	if r.Interlace2 {
		for y := 0; y < ScreenHeight; y++ {
			row0 := (y * 2) * activeW * 4
			row1 := (y*2 + 1) * activeW * 4
			dstRow := y * ScreenWidth * 4
			for x := 0; x < activeW; x++ {
				p0 := row0 + x*4
				p1 := row1 + x*4
				dp := dstRow + x*4
				r.FrameRGBA[dp] = uint8((uint16(r.FrameRGBAInterlaced[p0]) + uint16(r.FrameRGBAInterlaced[p1])) >> 1)
				r.FrameRGBA[dp+1] = uint8((uint16(r.FrameRGBAInterlaced[p0+1]) + uint16(r.FrameRGBAInterlaced[p1+1])) >> 1)
				r.FrameRGBA[dp+2] = uint8((uint16(r.FrameRGBAInterlaced[p0+2]) + uint16(r.FrameRGBAInterlaced[p1+2])) >> 1)
				r.FrameRGBA[dp+3] = 255
			}
			if r.H32Mode {
				br, bg, bb, ba := BGR333ToRGBA(r.CRAM[r.BackdropPal][r.BackdropIdx])
				fillRGBASpan(r.FrameRGBA[:], dstRow+activeW*4, ScreenWidth-activeW, br, bg, bb, ba)
			}
		}
	}

	if hasHBlank {
		r.CRAM = savedCRAM
		r.BackdropPal = savedBackdropPal
		r.BackdropIdx = savedBackdropIdx
		r.hblankScrollOverride = false
		r.hblankOverrideHA = 0
		r.hblankOverrideHB = 0
	}

	if directColorHook != nil {
		directColorHook(r)
	}

	r.CurrentScanline = ScreenHeight
	r.inVBlank = true
	if sv != nil {
		sv.inVBlank = true
		sv.CommitVBlank()
	}
}

// Sega 32X SuperVDP hardware constants and bitmap modes.
const (
	SuperVDPFBSize           = 128 * 1024
	SuperVDPLineTableEntries = 256
	SuperVDPLineTableBytes   = 512
	SuperVDPCRAMColors       = 256

	SuperVDPModeBlank    uint8 = 0
	SuperVDPModePacked8  uint8 = 1
	SuperVDPModeDirect15 uint8 = 2
	SuperVDPModeRLE      uint8 = 3
)

// SuperVDP validation errors enforced on Desktop unless UnrestrictedDesktop() is active.
var (
	ErrSuperVDPInvalidMode         = errors.New("supervdp: invalid 32X bitmap mode")
	ErrSuperVDPInvalidDimensions   = errors.New("supervdp: invalid framebuffer dimensions")
	ErrSuperVDPDirectColorOverflow = errors.New("supervdp: Direct Color 15-bit framebuffer exceeds 128 KB 32X DRAM limit (max 320x200 or 256x224; use -unrestricted to lift cap)")
	ErrSuperVDPFramebufferOverflow = errors.New("supervdp: framebuffer exceeds 128 KB 32X DRAM limit")
)

// SuperVDP simulates the Sega 32X VDP framebuffer, 256-entry BGR555 CRAM,
// Line Table, hardware Auto-Fill, Overwrite Image, and VBlank-latched double
// buffering for honest Desktop Ebitengine parity.
type SuperVDP struct {
	Mode     uint8
	Priority bool
	Shift    bool
	Width    int
	Height   int

	DisplayFB        uint8
	PendingFlip      bool
	FB               [2][SuperVDPFBSize]byte
	CRAM             [SuperVDPCRAMColors]uint16
	PendingCRAM      [SuperVDPCRAMColors]uint16
	PendingCRAMDirty bool

	// UnrestrictedDirectFB is allocated only when UnrestrictedDesktop() is enabled
	// and a Direct Color surface exceeds 128 KB (such as 320x224 Direct Color).
	UnrestrictedDirectFB [2][]uint16

	inVBlank bool
}

// BGR555ToRGBA expands a 16-bit Sega 32X BGR555 word (T BBBBB GGGGG RRRRR)
// into 8-bit RGBA channels using hardware-accurate 5-to-8 bit replication.
func BGR555ToRGBA(c uint16) (r, g, b, a uint8) {
	r5 := uint8(c & 0x1F)
	g5 := uint8((c >> 5) & 0x1F)
	b5 := uint8((c >> 10) & 0x1F)
	return (r5 << 3) | (r5 >> 2), (g5 << 3) | (g5 >> 2), (b5 << 3) | (b5 >> 2), 255
}

// ActiveSuperVDP returns the SuperVDP instance bound to r (checking per-renderer
// attachment, shared desktop registration, and finally r's embedded SuperVDP).
func (r *VDPRenderer) ActiveSuperVDP() *SuperVDP {
	if r.activeSuperVDP != nil {
		return r.activeSuperVDP
	}
	if r.SuperVDP.Mode == SuperVDPModeBlank {
		if sv := snapshotDesktopSuperVDP(); sv != nil {
			return sv
		}
	}
	return &r.SuperVDP
}

// AttachSuperVDP binds an external SuperVDP instance to r for compositing
// during RenderFrame (passing nil restores r's embedded SuperVDP).
func (r *VDPRenderer) AttachSuperVDP(sv *SuperVDP) {
	r.activeSuperVDP = sv
}

// Reset clears both 128 KB framebuffers, CRAM, mode flags, and pending latches.
func (s *SuperVDP) Reset() {
	s.Mode = SuperVDPModeBlank
	s.Priority = false
	s.Shift = false
	s.Width = ScreenWidth
	s.Height = ScreenHeight
	s.DisplayFB = 0
	s.PendingFlip = false
	s.FB = [2][SuperVDPFBSize]byte{}
	s.CRAM = [SuperVDPCRAMColors]uint16{}
	s.PendingCRAM = [SuperVDPCRAMColors]uint16{}
	s.PendingCRAMDirty = false
	s.UnrestrictedDirectFB = [2][]uint16{}
	s.inVBlank = true
}

// Configure sets the 32X bitmap mode, dimensions, priority, and shift bit.
// Enforces the 128 KB framebuffer DRAM capacity (rejecting 320x224 Direct Color)
// unless UnrestrictedDesktop() is enabled.
func (s *SuperVDP) Configure(mode uint8, width, height int, priority, shift bool) error {
	if mode > SuperVDPModeRLE {
		return ErrSuperVDPInvalidMode
	}
	if mode == SuperVDPModeBlank {
		s.Mode = SuperVDPModeBlank
		s.Priority = priority
		s.Shift = shift
		s.UnrestrictedDirectFB = [2][]uint16{}
		return nil
	}
	if width <= 0 || height <= 0 || width > ScreenWidth || height > ScreenHeight {
		return ErrSuperVDPInvalidDimensions
	}

	unrestricted := UnrestrictedDesktop()
	useUnrestrictedDirect := false

	switch mode {
	case SuperVDPModePacked8:
		if !unrestricted && SuperVDPLineTableBytes+width*height > SuperVDPFBSize {
			return ErrSuperVDPFramebufferOverflow
		}
	case SuperVDPModeDirect15:
		if SuperVDPLineTableBytes+width*height*2 > SuperVDPFBSize {
			if !unrestricted {
				return ErrSuperVDPDirectColorOverflow
			}
			useUnrestrictedDirect = true
		}
	case SuperVDPModeRLE:
		if height > SuperVDPLineTableEntries {
			return ErrSuperVDPInvalidDimensions
		}
	}

	s.Mode = mode
	s.Width = width
	s.Height = height
	s.Priority = priority
	s.Shift = shift
	if useUnrestrictedDirect {
		need := width * height
		if len(s.UnrestrictedDirectFB[0]) != need {
			s.UnrestrictedDirectFB[0] = make([]uint16, need)
		}
		if len(s.UnrestrictedDirectFB[1]) != need {
			s.UnrestrictedDirectFB[1] = make([]uint16, need)
		}
	} else {
		s.UnrestrictedDirectFB = [2][]uint16{}
	}
	return nil
}

// DrawFBIndex returns the index (0 or 1) of the active draw framebuffer (DisplayFB ^ 1).
func (s *SuperVDP) DrawFBIndex() uint8 {
	return s.DisplayFB ^ 1
}

// InVBlank reports whether the SuperVDP is currently in vertical blank.
func (s *SuperVDP) InVBlank() bool {
	return s.inVBlank
}

// SetInVBlank explicitly sets VBlank state (used by desktop host and unit tests).
func (s *SuperVDP) SetInVBlank(v bool) {
	s.inVBlank = v
}

// SetCRAMEntry stages a 16-bit BGR555 palette entry into PendingCRAM for VBlank flush.
func (s *SuperVDP) SetCRAMEntry(index uint8, bgr555 uint16) {
	s.PendingCRAM[index] = bgr555
	s.PendingCRAMDirty = true
}

// SetCRAM stages a contiguous slice of BGR555 palette entries into PendingCRAM.
func (s *SuperVDP) SetCRAM(startIndex uint8, colors []uint16) {
	idx := int(startIndex)
	for i := 0; i < len(colors) && idx < SuperVDPCRAMColors; i++ {
		s.PendingCRAM[idx] = colors[i]
		idx++
	}
	s.PendingCRAMDirty = true
}

// FlushCRAM commits PendingCRAM to active CRAM if in VBlank or UnrestrictedDesktop().
// Returns true if CRAM was flushed immediately, or false if deferred until VBlank.
func (s *SuperVDP) FlushCRAM() bool {
	if !s.PendingCRAMDirty {
		return true
	}
	if s.inVBlank || UnrestrictedDesktop() {
		s.CRAM = s.PendingCRAM
		s.PendingCRAMDirty = false
		return true
	}
	return false
}

// Flip swaps the draw and display framebuffers (and flushes staged CRAM).
// By default, swaps happen only during VBlank (or when Mode == Blank); calls
// during active scanout queue PendingFlip for the next VBlank and return false.
// When UnrestrictedDesktop() is true, swaps take effect immediately.
func (s *SuperVDP) Flip() bool {
	if s.inVBlank || s.Mode == SuperVDPModeBlank || UnrestrictedDesktop() {
		if s.PendingCRAMDirty {
			s.CRAM = s.PendingCRAM
			s.PendingCRAMDirty = false
		}
		s.DisplayFB ^= 1
		s.PendingFlip = false
		return true
	}
	s.PendingFlip = true
	return false
}

// CommitVBlank flushes any staged CRAM updates and latches any pending Flip()
// at the VBlank boundary.
func (s *SuperVDP) CommitVBlank() {
	if s.PendingCRAMDirty {
		s.CRAM = s.PendingCRAM
		s.PendingCRAMDirty = false
	}
	if s.PendingFlip {
		s.DisplayFB ^= 1
		s.PendingFlip = false
	}
}

// AutoFill fills countWords 16-bit words starting at startWord inside the
// active draw framebuffer.
func (s *SuperVDP) AutoFill(startWord uint16, countWords uint32, fillWord uint16) {
	draw := s.DrawFBIndex()
	if len(s.UnrestrictedDirectFB[draw]) > 0 {
		buf := s.UnrestrictedDirectFB[draw]
		for i := range buf {
			buf[i] = fillWord
		}
	}
	hi := byte(fillWord >> 8)
	lo := byte(fillWord)
	fb := &s.FB[draw]
	addr := uint32(startWord)
	for i := uint32(0); i < countWords && addr < SuperVDPFBSize/2; i++ {
		off := addr * 2
		fb[off] = hi
		fb[off+1] = lo
		addr++
	}
}

// SetLineTableEntry writes the 16-bit word offset for scanline y (0..255) into
// the active draw framebuffer's Line Table.
func (s *SuperVDP) SetLineTableEntry(line uint8, wordOffset uint16) {
	draw := s.DrawFBIndex()
	off := int(line) * 2
	s.FB[draw][off] = byte(wordOffset >> 8)
	s.FB[draw][off+1] = byte(wordOffset)
}

// SetLinearLineTable populates lines consecutive Line Table entries in the
// active draw framebuffer.
func (s *SuperVDP) SetLinearLineTable(lines int, startWord, strideWords uint16) {
	if lines > SuperVDPLineTableEntries {
		lines = SuperVDPLineTableEntries
	}
	off := startWord
	for y := 0; y < lines; y++ {
		s.SetLineTableEntry(uint8(y), off)
		off += strideWords
	}
}

// WriteFB8 writes one byte to the active draw framebuffer.
func (s *SuperVDP) WriteFB8(byteOffset uint32, val uint8) {
	s.FB[s.DrawFBIndex()][byteOffset&(SuperVDPFBSize-1)] = val
}

// WriteFB16 writes one big-endian 16-bit word to the active draw framebuffer.
func (s *SuperVDP) WriteFB16(byteOffset uint32, val uint16) {
	off := byteOffset & (SuperVDPFBSize - 1)
	if off+1 >= SuperVDPFBSize {
		return
	}
	draw := s.DrawFBIndex()
	s.FB[draw][off] = byte(val >> 8)
	s.FB[draw][off+1] = byte(val)
}

// ReadFB8 reads one byte from the active draw framebuffer.
func (s *SuperVDP) ReadFB8(byteOffset uint32) uint8 {
	return s.FB[s.DrawFBIndex()][byteOffset&(SuperVDPFBSize-1)]
}

// ReadFB16 reads one big-endian 16-bit word from the active draw framebuffer.
func (s *SuperVDP) ReadFB16(byteOffset uint32) uint16 {
	off := byteOffset & (SuperVDPFBSize - 1)
	if off+1 >= SuperVDPFBSize {
		return 0
	}
	draw := s.DrawFBIndex()
	return (uint16(s.FB[draw][off]) << 8) | uint16(s.FB[draw][off+1])
}

// WriteOverwrite8 writes one byte to the active draw framebuffer through the
// Overwrite Image window, leaving DRAM unchanged when val == 0x00.
func (s *SuperVDP) WriteOverwrite8(byteOffset uint32, val uint8) {
	if val == 0 {
		return
	}
	s.FB[s.DrawFBIndex()][byteOffset&(SuperVDPFBSize-1)] = val
}

// WriteOverwrite16 writes one big-endian 16-bit word through the Overwrite
// Image window, skipping any 0x00 byte.
func (s *SuperVDP) WriteOverwrite16(byteOffset uint32, val uint16) {
	off := byteOffset & (SuperVDPFBSize - 1)
	if off+1 >= SuperVDPFBSize {
		return
	}
	draw := s.DrawFBIndex()
	if hi := byte(val >> 8); hi != 0 {
		s.FB[draw][off] = hi
	}
	if lo := byte(val); lo != 0 {
		s.FB[draw][off+1] = lo
	}
}

// WriteUnrestrictedDirectPixel writes a 15-bit BGR555 pixel to the unrestricted
// direct-color buffer (used when 320x224 Direct Color is enabled under -unrestricted).
func (s *SuperVDP) WriteUnrestrictedDirectPixel(x, y int, bgr555 uint16) {
	draw := s.DrawFBIndex()
	buf := s.UnrestrictedDirectFB[draw]
	if len(buf) == 0 || x < 0 || y < 0 || x >= s.Width || y >= s.Height {
		return
	}
	buf[y*s.Width+x] = bgr555
}

func (s *SuperVDP) decodeScanline(y, width int, out *[ScreenWidth]uint16) {
	if y < 0 || y >= SuperVDPLineTableEntries || width <= 0 {
		return
	}
	if width > ScreenWidth {
		width = ScreenWidth
	}
	disp := s.DisplayFB & 1
	fb := &s.FB[disp]

	if s.Mode == SuperVDPModeDirect15 && len(s.UnrestrictedDirectFB[disp]) > 0 {
		buf := s.UnrestrictedDirectFB[disp]
		if y < s.Height {
			row := y * s.Width
			lim := width
			if s.Width < lim {
				lim = s.Width
			}
			for x := 0; x < lim; x++ {
				out[x] = buf[row+x]
			}
			for x := lim; x < width; x++ {
				out[x] = 0
			}
		} else {
			for x := 0; x < width; x++ {
				out[x] = 0
			}
		}
		return
	}

	ltOff := y * 2
	lineWordOff := (uint32(fb[ltOff]) << 8) | uint32(fb[ltOff+1])
	baseByte := (lineWordOff * 2) & (SuperVDPFBSize - 1)

	switch s.Mode {
	case SuperVDPModePacked8:
		start := baseByte
		if s.Shift {
			start = (start + 1) & (SuperVDPFBSize - 1)
		}
		for x := 0; x < width; x++ {
			idx := fb[(start+uint32(x))&(SuperVDPFBSize-1)]
			out[x] = s.CRAM[idx]
		}
	case SuperVDPModeDirect15:
		for x := 0; x < width; x++ {
			p := (baseByte + uint32(x)*2) & (SuperVDPFBSize - 1)
			hi := fb[p]
			lo := fb[(p+1)&(SuperVDPFBSize-1)]
			out[x] = (uint16(hi) << 8) | uint16(lo)
		}
	case SuperVDPModeRLE:
		x := 0
		pos := baseByte
		for x < width {
			count := int(fb[pos&(SuperVDPFBSize-1)]) + 1
			colorIdx := fb[(pos+1)&(SuperVDPFBSize-1)]
			col := s.CRAM[colorIdx]
			pos = (pos + 2) & (SuperVDPFBSize - 1)
			for i := 0; i < count && x < width; i++ {
				out[x] = col
				x++
			}
		}
	}
}

func (s *SuperVDP) compositeOverBackdrop(frameRGBA []byte, activeW, height int) {
	var line [ScreenWidth]uint16
	for y := 0; y < height; y++ {
		s.decodeScanline(y, activeW, &line)
		rowOut := y * ScreenWidth * 4
		for x := 0; x < activeW; x++ {
			c := line[x]
			through := (c & 0x8000) != 0
			use32X := !s.Priority || !through
			if use32X {
				r, g, b, a := BGR555ToRGBA(c)
				p := rowOut + x*4
				frameRGBA[p] = r
				frameRGBA[p+1] = g
				frameRGBA[p+2] = b
				frameRGBA[p+3] = a
			}
		}
	}
}
