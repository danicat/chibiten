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

package chibiten

import (
	"github.com/danicat/chibiten/internal/engine"
	"github.com/danicat/chibiten/internal/hal/md"
)

// Region identifies the Mega Drive console region reported by hardware ($A10001).
type Region uint8

const (
	RegionJapan  Region = iota // Domestic NTSC (60 Hz)
	RegionUSA                  // Overseas NTSC (60 Hz)
	RegionEurope               // Overseas PAL (50 Hz)
)

// ConsoleRegion returns the active Mega Drive hardware region (Japan, USA, or Europe).
func ConsoleRegion() Region {
	ver := ioVersionPlatform()
	if (ver & 0x80) == 0 {
		return RegionJapan
	}
	if (ver & 0x40) != 0 {
		return RegionEurope
	}
	return RegionUSA
}

// IsPAL reports whether the console is running in 50 Hz PAL video timing.
func IsPAL() bool {
	return (ioVersionPlatform() & 0x40) != 0
}

// FrameRate returns the console vertical refresh rate in Hz (50 for PAL, 60 for NTSC).
func FrameRate() uint8 {
	if IsPAL() {
		return 50
	}
	return 60
}

// DisplayMode selects Mega Drive horizontal width (H32 256px vs H40 320px)
// and Interlace Mode 2 (448-line double vertical resolution).
type DisplayMode uint8

const (
	Mode320x224 DisplayMode = iota // H40 progressive (320x224)
	Mode256x224                    // H32 progressive (256x224)
	Mode320x448                    // H40 Interlace Mode 2 (320x448)
	Mode256x448                    // H32 Interlace Mode 2 (256x448)
)

// IsH32 reports whether m uses 256-pixel H32 horizontal mode.
func (m DisplayMode) IsH32() bool {
	return m == Mode256x224 || m == Mode256x448
}

// IsInterlace2 reports whether m uses Interlace Mode 2 (448 vertical lines).
func (m DisplayMode) IsInterlace2() bool {
	return m == Mode320x448 || m == Mode256x448
}

// Width returns the active display width in pixels (256 in H32, 320 in H40).
func (m DisplayMode) Width() int16 {
	if m.IsH32() {
		return 256
	}
	return md.ScreenWidth
}

// Height returns the active display height in pixels (448 in Interlace Mode 2, 224 otherwise).
func (m DisplayMode) Height() int16 {
	if m.IsInterlace2() {
		return 448
	}
	return md.ScreenHeight
}

// VRAMConfig describes a complete Mega Drive display mode, scroll plane size,
// and non-overlapping 64 KB VRAM table layout.
type VRAMConfig struct {
	Mode      DisplayMode
	PlaneSize uint8
	PlaneA    uint16
	PlaneB    uint16
	PlaneW    uint16
	SAT       uint16
	HScroll   uint16
}

// DefaultVRAMConfig returns a tightly packed, hardware-validated VRAMConfig for mode and planeSize
// without requiring callers to compute raw hex VRAM base addresses.
func DefaultVRAMConfig(mode DisplayMode, planeSize uint8) VRAMConfig {
	if mode > Mode256x448 {
		panic("chibiten: invalid DisplayMode")
	}
	w, h := planeSizeDims(planeSize)
	largePlane := uint32(w)*uint32(h)*2 > 0x1000
	if mode.IsH32() {
		if largePlane {
			return VRAMConfig{
				Mode:      mode,
				PlaneSize: planeSize,
				PlaneA:    0xC000,
				PlaneB:    0xE000,
				PlaneW:    0xB000,
				SAT:       0xB800,
				HScroll:   0xBC00,
			}
		}
		return VRAMConfig{
			Mode:      mode,
			PlaneSize: planeSize,
			PlaneA:    0xC000,
			PlaneB:    0xE000,
			PlaneW:    0xD800,
			SAT:       0xD000,
			HScroll:   0xD400,
		}
	}
	if largePlane {
		return VRAMConfig{
			Mode:      mode,
			PlaneSize: planeSize,
			PlaneA:    0xC000,
			PlaneB:    0xE000,
			PlaneW:    0xB000,
			SAT:       0xAC00,
			HScroll:   0xA800,
		}
	}
	return VRAMConfig{
		Mode:      mode,
		PlaneSize: planeSize,
		PlaneA:    md.VRAMPlaneABase,
		PlaneB:    md.VRAMPlaneBBase,
		PlaneW:    md.VRAMWindowBase,
		SAT:       md.VRAMSATBase,
		HScroll:   md.VRAMHScrollBase,
	}
}

// Plane identifies one of the Mega Drive VDP tile planes.
type Plane uint8

const (
	PlaneA Plane = iota
	PlaneB
	PlaneWindow
)

// Portable Tier-1 display, palette, and scroll table capacity constants.
const (
	PaletteColors    = 64
	MaxScanlines     = 224
	MaxScrollColumns = 20
)

// Horizontal and vertical scroll granularity modes.
const (
	HScrollFull uint8 = 0x00
	HScrollCell uint8 = 0x02
	HScrollLine uint8 = 0x03

	VScrollFull  uint8 = 0x00
	VScroll2Tile uint8 = 0x01
)

// Palette fade status codes returned by Screen.FadeStep.
const (
	FadeNone       uint8 = 0
	FadeInProgress uint8 = 1
	FadeLastFrame  uint8 = 2
)

const (
	mapOpFillRect uint8 = 1
	mapOpHLine    uint8 = 2
	mapOpVLine    uint8 = 3
)

type pendingTile struct {
	idx  uint16
	data [32]byte
}

type pendingCell struct {
	vramAddr uint16
	cell     uint16
}

type pendingTileBulk struct {
	startTile uint16
	tileBytes string
}

type pendingPlaneBulk struct {
	planeBase  uint16
	planeBytes string
}

type pendingTileDMA struct {
	dstTile   uint16
	srcStr    string
	byteOff   uint32
	tileCount uint16
}

type pendingTileDMABytes struct {
	dstTile   uint16
	srcBytes  []byte
	tileCount uint16
}

type pendingMapOp struct {
	kind        uint8
	x           uint8
	y           uint8
	w           uint8
	h           uint8
	planeBase   uint16
	attr        uint16
	inc         uint16
	dataOff     uint16
	count       uint16
	cellBarrier uint16
}

type pendingVRAMCopy struct {
	srcVRAM   uint16
	dstVRAM   uint16
	byteCount uint16
}

type pendingVRAMFill struct {
	dstVRAM   uint16
	fillByte  uint8
	byteCount uint16
}

var (
	vramCopyUsed     bool
	vramCopyQueue    [16]pendingVRAMCopy
	vramCopyQueueLen uint8

	vramFillUsed     bool
	vramFillQueue    [16]pendingVRAMFill
	vramFillQueueLen uint8

	tileQueueUsed bool
	tileQueue     [64]pendingTile
	tileQueueLen  uint16

	dmaBytesUsed     bool
	dmaBytesQueue    [24]pendingTileDMABytes
	dmaBytesQueueLen uint8

	hLinesUsed bool
	hLines     [md.ScreenHeight][2]int16

	vColsUsed bool
	vCols     [md.VScrollColumns][2]int16

	extVBlankUsed bool

	spriteOrderUsed    bool
	spriteZ            [md.MaxSprites]int16
	spriteSortEnabled  bool
	spriteFlickerOn    bool
	spriteFlickerPhase uint8
	spriteResubmitted  bool
	spriteOrderBuf     [md.MaxSprites]uint8
)

// Screen stages Mega Drive VDP updates in fixed static arrays with zero heap allocation
// and flushes dirty state on Commit when blanked, or strictly after WaitVBlank during gameplay.
type Screen struct {
	planeXor        [3]uint16
	satXor          uint16
	hscrollXor      uint16
	extraTiles      uint16
	vramLayoutDirty bool

	planeSizeXor     uint8
	planeSizeDirty   bool
	h32Mode          bool
	interlace2       bool
	displayModeDirty bool
	extVBlankLines   uint8
	extVBlankDirty   bool

	cram          [md.CRAMPalettes][md.ColorsPerPalette]uint16
	cramDirtyMask [md.CRAMPalettes]uint16
	cramAnyDirty  bool
	winApplied    bool

	fadeTarget [md.CRAMColors]uint16
	fadeStatus uint8
	fadeSpeed  uint8
	fadeCount  uint8

	backdropPal   uint8
	backdropIdx   uint8
	backdropDirty bool

	highlightShadow      bool
	highlightShadowDirty bool

	tileBulkQueue    [8]pendingTileBulk
	tileBulkQueueLen uint8

	dmaQueue          [48]pendingTileDMA
	dmaQueueLen       uint8
	dmaBudgetBytes    uint16
	lastFrameDMABytes uint32

	cellQueue    [512]pendingCell
	cellQueueLen uint16

	planeBulkQueue    [4]pendingPlaneBulk
	planeBulkQueueLen uint8

	mapOpQueue    [16]pendingMapOp
	mapOpQueueLen uint8
	mapTileData   [512]uint16
	mapTileLen    uint16

	hScrollA           int16
	hScrollB           int16
	vScrollA           int16
	vScrollB           int16
	appliedVScrollA    int16
	appliedVScrollB    int16
	hStripsA           [md.ScreenCellRows]int16
	hStripsB           [md.ScreenCellRows]int16
	hStripActiveA      bool
	hStripActiveB      bool
	hLineActiveA       bool
	hLineActiveB       bool
	vColActiveA        bool
	vColActiveB        bool
	hScrollMode        uint8
	vScrollMode        uint8
	scrollModeExplicit bool
	appliedHScrollMode uint8
	appliedVScrollMode uint8
	scrollApplied      bool
	scrollDirty        bool
	hScrollFullDirty   bool
	hScrollADirty      bool
	hScrollBDirty      bool
	vScrollDirty       bool
	hStripBMinDirty    uint8
	hStripBMaxDirty    uint8

	winRight  bool
	winXCells uint8
	winDown   bool
	winYCells uint8
	winDirty  bool

	sat           [md.MaxSprites]md.SATEntry
	satMaxPlusOne uint8
	satCursor     uint8
	satDirty      bool

	displayBlanked        bool
	displayEnableDirty    bool
	blankedFlushed        bool
	committed             bool
	lastVBlankEndScanline uint8
	vblankSpillCount      uint32
}

func (s *Screen) beginFrame() {
	s.blankedFlushed = false
	s.committed = false
	if spriteOrderUsed && spriteFlickerOn && s.satMaxPlusOne > 1 {
		s.satDirty = true
	}
}

func (s *Screen) resetAll() {
	*s = Screen{}
	if vramCopyUsed {
		vramCopyQueue = [16]pendingVRAMCopy{}
		vramCopyQueueLen = 0
		vramCopyUsed = false
	}
	if vramFillUsed {
		vramFillQueue = [16]pendingVRAMFill{}
		vramFillQueueLen = 0
		vramFillUsed = false
	}
	if tileQueueUsed {
		tileQueue = [64]pendingTile{}
		tileQueueLen = 0
		tileQueueUsed = false
	}
	if dmaBytesUsed {
		dmaBytesQueue = [24]pendingTileDMABytes{}
		dmaBytesQueueLen = 0
		dmaBytesUsed = false
	}
	if hLinesUsed {
		hLines = [md.ScreenHeight][2]int16{}
		hLinesUsed = false
	}
	if vColsUsed {
		vCols = [md.VScrollColumns][2]int16{}
		vColsUsed = false
	}
	if extVBlankUsed {
		extVBlankUsed = false
	}
	if spriteOrderUsed {
		spriteZ = [md.MaxSprites]int16{}
		spriteSortEnabled = false
		spriteFlickerOn = false
		spriteFlickerPhase = 0
		spriteResubmitted = false
		spriteOrderBuf = [md.MaxSprites]uint8{}
		spriteOrderUsed = false
	}
	engine.ResetHBlankState()
}

func (s *Screen) hasDirty() bool {
	return s.cellQueueLen > 0 || s.satDirty || s.scrollDirty || s.cramAnyDirty ||
		(tileQueueUsed && tileQueueLen > 0) || s.tileBulkQueueLen > 0 || s.planeBulkQueueLen > 0 ||
		s.winDirty || s.backdropDirty || s.displayEnableDirty ||
		s.dmaQueueLen > 0 || (dmaBytesUsed && dmaBytesQueueLen > 0) || s.mapOpQueueLen > 0 || s.vramLayoutDirty || s.highlightShadowDirty ||
		s.planeSizeDirty || s.displayModeDirty || s.extVBlankDirty ||
		(vramCopyUsed && vramCopyQueueLen > 0) ||
		(vramFillUsed && vramFillQueueLen > 0) ||
		engine.HasHBlankDirty()
}

// InVBlank reports whether the display hardware is currently in vertical blanking.
func (s *Screen) InVBlank() bool {
	return inVBlankPlatform()
}

// Scanline returns the current vertical raster scanline counter.
func (s *Screen) Scanline() uint16 {
	return scanlinePlatform()
}

// SpriteCollision reports whether non-transparent hardware sprite pixels collided.
func (s *Screen) SpriteCollision() bool {
	return spriteCollisionPlatform()
}

// SpriteOverflow reports whether the scanline sprite limit was exceeded.
func (s *Screen) SpriteOverflow() bool {
	return spriteOverflowPlatform()
}

// LastVBlankEndScanline returns the VDP V-counter scanline recorded immediately after
// the most recent active-display VBlank flush (0 on desktop/headless hosts).
func (s *Screen) LastVBlankEndScanline() uint8 {
	return s.lastVBlankEndScanline
}

// VBlankSpillCount returns the cumulative number of active-display frames whose VBlank
// flush exceeded VBlank (exited VBlank into active display on Mega Drive hardware, or
// exceeded the configured VBlank DMA budget on desktop/headless hosts).
func (s *Screen) VBlankSpillCount() uint32 {
	return s.vblankSpillCount
}

// SetDisplayEnabled controls active display output.
// When disabled (displayBlanked == true), Commit() flushes immediately for fast dark bulk loads.
// During active display (!displayBlanked), Commit() defers all hardware writes strictly to VBlank.
func (s *Screen) SetDisplayEnabled(enabled bool) {
	s.displayBlanked = !enabled
	s.displayEnableDirty = true
}

// SyncNextVBlank clears any prior blanked-flush state on the current frame so
// active display changes and frame updates synchronize cleanly at the next VBlank.
func (s *Screen) SyncNextVBlank() {
	s.blankedFlushed = false
}

// BeginBulkLoad blanks display output and clears active sprites so subsequent tile,
// plane, and VRAM fill uploads execute at full blanked DMA bandwidth until EndBulkLoad.
func (s *Screen) BeginBulkLoad() {
	s.SetDisplayEnabled(false)
	s.ClearSprites()
}

// EndBulkLoad flushes all queued bulk uploads while the display is blanked, resets
// VBlank sync, and schedules clean display re-enable on the next hardware VBlank.
func (s *Screen) EndBulkLoad() {
	s.Commit()
	s.SyncNextVBlank()
	s.SetDisplayEnabled(true)
}

// Commit marks frame staging complete. When displayBlanked is true (e.g. during dark
// scene loads), Commit flushes staged updates immediately; during active gameplay
// (!displayBlanked), Commit is a non-flushing marker so console hardware flushes strictly after WaitVBlank.
func (s *Screen) Commit() {
	if s.displayBlanked {
		flushScreen(s)
		s.blankedFlushed = true
	}
	s.committed = true
}
