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

package asic

import halmcd "github.com/danicat/chibiten/internal/hal/mcd"

// Error is a compile-time constant sentinel error (zero WRAM .data).
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrInvalidConfig reports invalid viewport dimensions, offset, or tile budget.
	ErrInvalidConfig Error = "asic: invalid viewport configuration"
	// ErrInvalidScene reports an empty, oversized, or out-of-range stamp/map buffer.
	ErrInvalidScene Error = "asic: invalid stamp scene"
	// ErrNotSupported reports that Graphics ASIC hardware is unavailable on this target.
	ErrNotSupported Error = "asic: Sega CD Graphics ASIC not supported on this target"

	// MaxWidth and MaxHeight bound Viewport dimensions to keep Word RAM and WRAM budgets deterministic.
	MaxWidth  uint16 = 256
	MaxHeight uint16 = 128

	// MaxStampsBytes and StampMapBytes bound the default 256x256 16x16 stamp scene.
	MaxStampsBytes = 16384 // 128 x 16x16 4bpp stamps
	StampMapBytes  = 512   // 16x16 BE uint16 stamp map

	// StampMapBytes for each (StampSize32, MapLarge) hardware configuration.
	StampMapBytes16Small uint32 = 512    // 16x16 stamps, 256x256 map (16x16 words)
	StampMapBytes32Small uint32 = 128    // 32x32 stamps, 256x256 map (8x8 words)
	StampMapBytes16Large uint32 = 131072 // 16x16 stamps, 4096x4096 map (256x256 words)
	StampMapBytes32Large uint32 = 32768  // 32x32 stamps, 4096x4096 map (128x128 words)

	// DefaultMaxTilesPerVBlank caps per-frame VRAM DMA to ~3.5 KB so NTSC VBlank never spills.
	DefaultMaxTilesPerVBlank uint16 = 112

	// DefaultWordRAM2MOffset and WordRAM2MWindowBytes define the reserved 32 KB
	// Sega CD 2M Word RAM window ($28000..$2FFFF) used automatically in layout="2m".
	DefaultWordRAM2MOffset uint32 = halmcd.ASIC2MWordRAMBase
	WordRAM2MWindowBytes   uint32 = halmcd.ASIC2MWindowSize

	// Max2MTiles caps viewport tile count inside the 12 KB 2M image output region ($+5000..$+7FFF).
	Max2MTiles uint16 = 384
)

// Perspective configures a Mode-7 / Silpheed-style 3D perspective floor trace.
type Perspective struct {
	CamX    int16  // Horizontal vanishing point center in stamp-map pixels (e.g. 128)
	CamY    int16  // Base Y offset in stamp-map pixels
	CamZ    uint16 // Camera altitude / Z scale (> 0, e.g. 28..88)
	ScrollY uint16 // Forward scroll accumulator in stamp-map pixels
}

// Affine configures a 2D hardware rotation and scaling trace.
type Affine struct {
	CenterX int16  // Rotation pivot X in stamp-map pixels (e.g. 128)
	CenterY int16  // Rotation pivot Y in stamp-map pixels (e.g. 128)
	ScaleX  uint16 // 8.8 fixed-point X step scale (0x0100 = 1.0x)
	ScaleY  uint16 // 8.8 fixed-point Y step scale (0x0100 = 1.0x)
	Angle   uint8  // Rotation angle 0..255 (0..360 degrees)
	NoWrap  bool   // When true (ASIC RPT=0), coordinates outside the stamp map render transparent
}

const (
	vpPhaseKick uint8 = 0 // Ready to encode trace and kick ASIC render
	vpPhaseWait uint8 = 1 // Waiting for async Sub-CPU ASIC render to return Word RAM (layout="wram")
	vpPhaseDMA  uint8 = 2 // Streaming finished column-major tiles from Word RAM -> VRAM across VBlanks
)

// Viewport manages a live Graphics ASIC render region backed by VRAM tiles (on
// Main-CPU/Desktop) or direct 2M Word RAM output (on Sega CD Sub-68K).
// It is zero-allocation and safe as a struct field or package global.
type Viewport struct {
	width          uint16
	height         uint16
	cols           uint16
	rows           uint16
	totalTiles     uint16
	baseTile       uint16
	tilesPerVBlank uint16

	wordRAMBase   uint32
	wordRAMCustom bool

	stampSize32   bool
	mapLarge      bool
	customOffsets bool
	stampMapOff   uint32
	traceOff      uint32
	imgOff        uint32

	sceneLoaded    bool
	phase          uint8
	dmaTileCursor  uint16
	framesRendered uint32
}

// NewViewport constructs a Viewport of width x height pixels (multiples of 8,
// up to 256x128) mapped to VRAM tiles starting at baseTile.
func NewViewport(width, height, baseTile uint16) Viewport {
	if width == 0 || height == 0 || (width&7) != 0 || (height&7) != 0 || width > MaxWidth || height > MaxHeight {
		panic(string(ErrInvalidConfig))
	}
	cols := width >> 3
	rows := height >> 3
	return Viewport{
		width:          width,
		height:         height,
		cols:           cols,
		rows:           rows,
		totalTiles:     cols * rows,
		baseTile:       baseTile,
		tilesPerVBlank: DefaultMaxTilesPerVBlank,
		phase:          vpPhaseKick,
	}
}

// StampMapByteSize returns the exact hardware stamp map byte size for the given
// stamp size (false=16x16, true=32x32) and map size (false=256x256, true=4096x4096).
func StampMapByteSize(stampSize32, mapLarge bool) uint32 {
	if mapLarge {
		if stampSize32 {
			return StampMapBytes32Large
		}
		return StampMapBytes16Large
	}
	if stampSize32 {
		return StampMapBytes32Small
	}
	return StampMapBytes16Small
}

// SetStampSize32 selects 32x32 pixel stamps (STS=1, 512 B/stamp) when enabled,
// or 16x16 pixel stamps (STS=0, 128 B/stamp) when false (default).
func (v *Viewport) SetStampSize32(enabled bool) {
	v.stampSize32 = enabled
}

// StampSize32 reports whether 32x32 pixel stamps (STS=1) are enabled.
func (v *Viewport) StampSize32() bool { return v.stampSize32 }

// SetMapLarge selects a 4096x4096 pixel stamp map (SMS=1) when enabled, or a
// 256x256 pixel stamp map (SMS=0) when false (default).
func (v *Viewport) SetMapLarge(enabled bool) {
	v.mapLarge = enabled
}

// MapLarge reports whether a 4096x4096 pixel stamp map (SMS=1) is enabled.
func (v *Viewport) MapLarge() bool { return v.mapLarge }

// SetWordRAMOffset overrides the 2M Word RAM base byte offset used on Sega CD
// (ignored on desktop). Offset must be 512-byte aligned and leave a 32 KB window
// within the 256 KB 2M Word RAM (or 0 to select the legacy $00000 WRAM layout).
// If never called, Sega CD builds auto-select DefaultWordRAM2MOffset ($28000) in
// layout="2m" and $00000 in layout="wram".
func (v *Viewport) SetWordRAMOffset(offset uint32) {
	if (offset & 0x1FF) != 0 {
		panic(string(ErrInvalidConfig))
	}
	if offset != 0 && offset > halmcd.WordRAM2MSize-WordRAM2MWindowBytes {
		panic(string(ErrInvalidConfig))
	}
	v.wordRAMBase = offset
	v.wordRAMCustom = true
	v.customOffsets = false
}

// SetWordRAMLayout configures explicit 2M Word RAM byte offsets for stamps,
// stamp map, trace table, and rendered image buffer. Validates exact Sega CD
// Graphics ASIC alignment (512 B stamps, mode-specific map alignment, 4 B trace
// and image buffer) and 256 KB 2M Word RAM bounds.
func (v *Viewport) SetWordRAMLayout(stampsOff, stampMapOff, traceOff, imgOff uint32) error {
	mapSize := StampMapByteSize(v.stampSize32, v.mapLarge)
	traceSize := uint32(v.height) * 8
	imgSize := uint32(v.totalTiles) * 32

	if (stampsOff&0x1FF) != 0 || (stampMapOff&(mapSize-1)) != 0 || (traceOff&3) != 0 || (imgOff&3) != 0 {
		return ErrInvalidConfig
	}
	if stampsOff >= halmcd.WordRAM2MSize ||
		stampMapOff > halmcd.WordRAM2MSize || mapSize > halmcd.WordRAM2MSize-stampMapOff ||
		traceOff > halmcd.WordRAM2MSize || traceSize > halmcd.WordRAM2MSize-traceOff ||
		imgOff > halmcd.WordRAM2MSize || imgSize > halmcd.WordRAM2MSize-imgOff {
		return ErrInvalidConfig
	}
	v.wordRAMBase = stampsOff
	v.wordRAMCustom = true
	v.customOffsets = true
	v.stampMapOff = stampMapOff
	v.traceOff = traceOff
	v.imgOff = imgOff
	return nil
}

// ResolveWordRAMLayout returns the active 2M Word RAM byte offsets for stamps,
// stamp map, trace table, and rendered image buffer.
func (v *Viewport) ResolveWordRAMLayout() (stampsOff, stampMapOff, traceOff, imgOff uint32) {
	if v.customOffsets {
		return v.wordRAMBase, v.stampMapOff, v.traceOff, v.imgOff
	}
	if v.mapLarge {
		if v.stampSize32 {
			// 32x32, 4096x4096: stamps $00000 (up to 128 KB), map $20000 (32 KB), trace $28000, img $29000.
			return 0x00000, 0x20000, 0x28000, 0x29000
		}
		// 16x16, 4096x4096: stamps $00000 (up to 96 KB), trace $18000, img $19000, map $20000 (128 KB).
		return 0x00000, 0x20000, 0x18000, 0x19000
	}
	base := halmcd.ASIC2MWordRAMBase
	if v.wordRAMCustom {
		base = v.wordRAMBase
	}
	if base == 0 {
		return 0, halmcd.ASICStampMapRelOff, halmcd.ASICTraceRelOff, halmcd.ASICLegacyImgRelOff
	}
	return base, base + halmcd.ASICStampMapRelOff, base + halmcd.ASICTraceRelOff, base + halmcd.ASICImgRelOff
}

// WordRAMOffset returns the explicit Word RAM offset configured via SetWordRAMOffset
// (or 0 when using automatic layout selection).
func (v *Viewport) WordRAMOffset() uint32 {
	return v.wordRAMBase
}

// ImageBufferOffset returns the 2M Word RAM byte offset where RenderAffineDirect
// and RenderPerspectiveDirect write column-major rendered tiles.
func (v *Viewport) ImageBufferOffset() uint32 {
	_, _, _, imgOff := v.ResolveWordRAMLayout()
	return imgOff
}

// RelocateStampMapWord adjusts a 16-bit big-endian stamp map word for 16x16 stamp
// data stored at wordRAMBase in Sega CD 2M Word RAM. Stamp ID 0 stays 0 (transparent),
// HFlip and rotation bits (15..11) are preserved, and non-zero stamp IDs are shifted
// by wordRAMBase / 128 (wordRAMBase >> 7). Returns ErrInvalidScene if the relocated
// ID exceeds 2047.
func RelocateStampMapWord(word uint16, wordRAMBase uint32) (uint16, error) {
	id := word & 0x07FF
	if id == 0 || wordRAMBase == 0 {
		return word, nil
	}
	relocated := uint32(id) + (wordRAMBase >> 7)
	if relocated > 0x07FF {
		return 0, ErrInvalidScene
	}
	return (word & 0xF800) | uint16(relocated), nil
}

// RelocateStampMapWord32 adjusts a 16-bit big-endian stamp map word containing a
// logical 32x32 stamp index (0..511 in bits 10..0) for 32x32 stamp data stored at
// 512-byte-aligned wordRAMBase in Sega CD 2M Word RAM. Stamp ID 0 stays transparent,
// HFlip and rotation bits (15..11) are preserved, non-zero stamp indices are shifted
// by wordRAMBase / 512 (wordRAMBase >> 9), and the relocated 9-bit index is placed
// into real Sega CD hardware bits 10..2 (index << 2) for STS=1 silicon.
// Returns ErrInvalidScene if wordRAMBase is not 512-byte aligned or the relocated
// index exceeds 511.
func RelocateStampMapWord32(word uint16, wordRAMBase uint32) (uint16, error) {
	if (wordRAMBase & 0x1FF) != 0 {
		return 0, ErrInvalidScene
	}
	id := word & 0x07FF
	if id == 0 {
		return word & 0xF800, nil
	}
	relocated := uint32(id) + (wordRAMBase >> 9)
	if relocated > 0x01FF {
		return 0, ErrInvalidScene
	}
	return (word & 0xF800) | uint16(relocated<<2), nil
}

// RelocateStampMapWordForMode dispatches stamp map relocation for either 16x16
// (stampSize32=false, +(base>>7)) or 32x32 (stampSize32=true, +(base>>9) into bits 10..2).
func RelocateStampMapWordForMode(word uint16, wordRAMBase uint32, stampSize32 bool) (uint16, error) {
	if stampSize32 {
		return RelocateStampMapWord32(word, wordRAMBase)
	}
	return RelocateStampMapWord(word, wordRAMBase)
}

// SetTilesPerVBlank overrides the maximum tiles DMA'd per VBlank (default 112 = 3,584 B).
func (v *Viewport) SetTilesPerVBlank(tiles uint16) {
	if tiles == 0 {
		tiles = DefaultMaxTilesPerVBlank
	}
	v.tilesPerVBlank = tiles
}

// Cols returns the viewport width in 8x8 tiles.
func (v *Viewport) Cols() uint16 { return v.cols }

// Rows returns the viewport height in 8x8 tiles.
func (v *Viewport) Rows() uint16 { return v.rows }

// TotalTiles returns the total VRAM tiles occupied by the viewport (Cols * Rows).
func (v *Viewport) TotalTiles() uint16 { return v.totalTiles }

// FramesRendered returns the number of completed ASIC frames rendered by this viewport.
func (v *Viewport) FramesRendered() uint32 { return v.framesRendered }

func rangesOverlap(aStart, aLen, bStart, bLen uint32) bool {
	if aLen == 0 || bLen == 0 {
		return false
	}
	aEnd := aStart + aLen
	bEnd := bStart + bLen
	if aEnd < aStart || bEnd < bStart {
		return true
	}
	return aStart < bEnd && bStart < aEnd
}

func (v *Viewport) stampsFitLayout(stampsLen uint32) bool {
	stampsOff, mapOff, traceOff, imgOff := v.ResolveWordRAMLayout()
	if stampsOff > halmcd.WordRAM2MSize || stampsLen > halmcd.WordRAM2MSize-stampsOff {
		return false
	}
	mapSize := StampMapByteSize(v.stampSize32, v.mapLarge)
	traceSize := uint32(v.height) * 8
	imgSize := uint32(v.totalTiles) * 32
	if rangesOverlap(stampsOff, stampsLen, mapOff, mapSize) ||
		rangesOverlap(stampsOff, stampsLen, traceOff, traceSize) ||
		rangesOverlap(stampsOff, stampsLen, imgOff, imgSize) {
		return false
	}
	return true
}

// LoadScene uploads 16x16 or 32x32 4bpp stamp tiles and a 256x256 or 4096x4096
// BE uint16 stamp map into the ASIC scene buffer. On Sega CD, it automatically
// relocates non-zero stamp IDs for the active 2M Word RAM offset.
func (v *Viewport) LoadScene(stamps, stampMap string) error {
	wantMapBytes := StampMapByteSize(v.stampSize32, v.mapLarge)
	maxStamps := uint32(MaxStampsBytes)
	if v.customOffsets || v.mapLarge || v.stampSize32 {
		maxStamps = halmcd.WordRAM2MSize
	}
	if len(stamps) == 0 || uint32(len(stamps)) > maxStamps || uint32(len(stampMap)) < wantMapBytes {
		return ErrInvalidScene
	}
	if !v.stampsFitLayout(uint32(len(stamps))) {
		return ErrInvalidScene
	}
	if err := v.platformLoadScene(stamps, stampMap); err != nil {
		return err
	}
	v.sceneLoaded = true
	v.phase = vpPhaseKick
	v.dmaTileCursor = 0
	return nil
}

// Sync blocks until any in-flight ASIC render finishes (and returns 2M Word RAM
// ownership on Main-CPU). No-op on desktop/headless builds.
func (v *Viewport) Sync() {
	v.platformSync()
}

// RenderAffineDirect encodes a 2D affine trace table directly in 2M Word RAM,
// triggers the Sega CD Graphics ASIC ($FF8058..$FF8066), and waits for hardware
// completion (SubASICWait) with zero COMM IPC and zero *chibiten.Screen dependency.
// On desktop/headless builds, rasterizes directly into the software image buffer.
func (v *Viewport) RenderAffineDirect(a Affine) error {
	if !v.sceneLoaded {
		return ErrInvalidScene
	}
	return v.platformRenderAffineDirect(a)
}

// RenderPerspectiveDirect encodes a 3D perspective floor trace table directly in
// 2M Word RAM, triggers the Sega CD Graphics ASIC ($FF8058..$FF8066), and waits
// for hardware completion (SubASICWait) with zero COMM IPC and zero *chibiten.Screen
// dependency. On desktop/headless builds, rasterizes directly into the software
// image buffer.
func (v *Viewport) RenderPerspectiveDirect(p Perspective) error {
	if !v.sceneLoaded {
		return ErrInvalidScene
	}
	return v.platformRenderPerspectiveDirect(p)
}
