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

// Package render implements the portable 4-act Sega 32X dual-SH-2 showcase renderer.
// The same Strict Hardware Go code runs on Desktop Ebitengine (SuperVDP via
// s32x.HeadlessRunner) and bare-metal Master/Slave SH-2 hardware via s32x.FrameSurface.
package render

import "github.com/danicat/chibiten/s32x"

const (
	// Act constants for the 4-act Sega 32X showcase.
	ActSplitBand = 0 // Dual SH-2 Split-Band + DREQ FIFO + SDRAM MemoryPlan
	ActPacked8   = 1 // Packed 8-bit VDP + SuperVDP Priority (Dual SH-2)
	ActDirect15  = 2 // Direct Color 15-bit Spectrum (320x200, >1,000 colors, Dual SH-2)
	ActRLE       = 3 // Scanline RLE Prism with PRI=0 / Through=1 Override

	// Per-act tick budgets balanced for ~5.0-5.8 seconds per act at 60 FPS on SH-2
	// hardware (~21.5s full 4-act cycle).
	Act0Frames = 24
	Act1Frames = 80
	Act2Frames = 64
	Act3Frames = 96

	// ActFrames is the default per-act frame step used by tests.
	ActFrames = Act0Frames
	// TotalCycleFrames is one full 4-act showcase cycle.
	TotalCycleFrames = Act0Frames + Act1Frames + Act2Frames + Act3Frames

	// SplitY is the exact horizontal seam between Master SH-2 (y < 112) and
	// Slave SH-2 (y >= 112) in split-band acts.
	SplitY = 112
)

// ActForTick maps a monotonic frame tick to (act, localTick) across the 4-act cycle.
func ActForTick(tick uint32) (int, int) {
	cycle := int(tick)
	for cycle >= TotalCycleFrames {
		cycle -= TotalCycleFrames
	}
	if cycle < Act0Frames {
		return ActSplitBand, cycle
	}
	cycle -= Act0Frames
	if cycle < Act1Frames {
		return ActPacked8, cycle
	}
	cycle -= Act1Frames
	if cycle < Act2Frames {
		return ActDirect15, cycle
	}
	cycle -= Act2Frames
	return ActRLE, cycle
}

// Small 64-entry sine LUT in [-16, 16] for zero-float Strict Hardware Go animation.
var sin16 = [64]int16{
	0, 2, 3, 5, 6, 8, 9, 10,
	11, 12, 13, 14, 15, 15, 16, 16,
	16, 16, 16, 15, 15, 14, 13, 12,
	11, 10, 9, 8, 6, 5, 3, 2,
	0, -2, -3, -5, -6, -8, -9, -10,
	-11, -12, -13, -14, -15, -15, -16, -16,
	-16, -16, -16, -15, -15, -14, -13, -12,
	-11, -10, -9, -8, -6, -5, -3, -2,
}

// Showcase holds zero-allocation state for the 4-act dual-SH-2 32X showcase.
type Showcase struct {
	activeAct   int
	inited      bool
	ribbonUpper [160 * 28]byte
	ribbonLower [160 * 28]byte
	opaqueTile  [24 * 24]byte
	transTile   [24 * 24]byte
	lineBuf     [240]byte
	rleLine     [16]byte
}

// Init prepares static packed-pixel patterns once so per-frame rendering uses
// fast 16-bit word blits with zero divisions.
func (sc *Showcase) Init() {
	if sc.inited {
		return
	}
	sc.inited = true

	// Precompute the 160x56 diagonal rainbow index ramp split into upper/lower 160x28 halves (indices 1..96).
	for y := 0; y < 56; y++ {
		for x := 0; x < 160; x++ {
			v := y + (x >> 2)
			for v >= 96 {
				v -= 96
			}
			if y < 28 {
				sc.ribbonUpper[y*160+x] = uint8(1 + v)
			} else {
				sc.ribbonLower[(y-28)*160+x] = uint8(1 + v)
			}
		}
	}

	// Build a 24x24 opaque emblem (index-0 outer border punches through when blitted
	// with BlitOpaque) and a 24x24 transparent ring/star emblem (BlitTransparent).
	for y := 0; y < 24; y++ {
		dy := y - 12
		if dy < 0 {
			dy = -dy
		}
		for x := 0; x < 24; x++ {
			dx := x - 12
			if dx < 0 {
				dx = -dx
			}
			dist := dx + dy
			idx := y*24 + x

			if x < 2 || x >= 22 || y < 2 || y >= 22 {
				sc.opaqueTile[idx] = 0
			} else if x < 4 || x >= 20 || y < 4 || y >= 20 {
				sc.opaqueTile[idx] = 100
			} else if dist < 9 {
				sc.opaqueTile[idx] = uint8(1 + ((dist * 6) & 63))
			} else {
				sc.opaqueTile[idx] = 101
			}

			if dist >= 5 && dist <= 10 {
				sc.transTile[idx] = uint8(33 + ((dist * 5) & 63))
			} else if dist < 3 {
				sc.transTile[idx] = 102
			} else {
				sc.transTile[idx] = 0
			}
		}
	}
	sc.activeAct = -1
}

// PrepareMasterFrame configures the 32X VDP mode, palette, and hardware Auto-Fill
// clear BEFORE Master dispatches Slave SH-2, guaranteeing zero contention on VDP
// mode registers, CRAM, or Auto-Fill while both SH-2 CPUs render in parallel.
func (sc *Showcase) PrepareMasterFrame(surf *s32x.FrameSurface, frame *FrameState) error {
	sc.Init()
	act := int(frame.Act)
	t := int(frame.LocalT)

	switch act {
	case ActSplitBand:
		if sc.activeAct != ActSplitBand {
			if err := surf.Init(s32x.SurfaceConfig{
				Mode:     s32x.ModePacked8,
				Width:    320,
				Height:   224,
				Priority: true,
			}); err != nil {
				return err
			}
			sc.setupSplitBandPalette(surf, t)
			sc.activeAct = ActSplitBand
		}
		surf.Clear(0x0000)

	case ActPacked8:
		if sc.activeAct != ActPacked8 {
			if err := surf.Init(s32x.SurfaceConfig{
				Mode:     s32x.ModePacked8,
				Width:    320,
				Height:   224,
				Priority: true,
			}); err != nil {
				return err
			}
			sc.activeAct = ActPacked8
		}
		sc.setupPacked8Palette(surf, t)
		surf.Clear(0x0000)

	case ActDirect15:
		if sc.activeAct != ActDirect15 {
			if err := surf.Init(s32x.SurfaceConfig{
				Mode:     s32x.ModeDirect15,
				Width:    320,
				Height:   200,
				Priority: true,
			}); err != nil {
				return err
			}
			sc.activeAct = ActDirect15
		}
		surf.Clear(s32x.ThroughBit)
		for y := 200; y < 224; y++ {
			surf.SetLineOffset(y, s32x.LineTableWords)
		}

	default:
		if sc.activeAct != ActRLE {
			if err := surf.Init(s32x.SurfaceConfig{
				Mode:     s32x.ModeRLE,
				Width:    320,
				Height:   224,
				Priority: false,
			}); err != nil {
				return err
			}
			sc.activeAct = ActRLE
		}
	}
	return nil
}

// RenderMaster executes Master SH-2's parallel rendering pass for the current frame.
// In split-band acts (Act 0, Act 1, Act 2), Master writes exclusively to the upper
// half of the active draw buffer while Slave SH-2 writes to the lower half.
func (sc *Showcase) RenderMaster(surf *s32x.FrameSurface, frame *FrameState, plan s32x.ResolvedMemoryPlan) {
	sc.Init()
	act := int(frame.Act)
	t := int(frame.LocalT)

	switch act {
	case ActSplitBand:
		sc.renderSplitBandMaster(surf, frame, plan)
	case ActPacked8:
		sc.renderPacked8Master(surf, t)
	case ActDirect15:
		sc.renderDirect15Master(surf, t)
	default:
		sc.renderRLE(surf, t)
	}
}

// RenderSlave executes Slave SH-2's parallel rendering pass for the current frame.
// Slave writes exclusively to the lower half (y >= 112 in Packed8, rows 16..31 in Direct15).
func (sc *Showcase) RenderSlave(surf *s32x.FrameSurface, frame *FrameState) {
	sc.Init()
	act := int(frame.Act)
	t := int(frame.LocalT)

	switch act {
	case ActSplitBand:
		sc.renderSplitBandSlave(surf, frame)
	case ActPacked8:
		sc.renderPacked8Slave(surf, t)
	case ActDirect15:
		sc.renderDirect15Slave(surf, t)
	default:
		// ActRLE uses sequential per-scanline RLE word offsets owned by Master.
	}
}

// --- Act 0: Dual SH-2 Split-Band + DREQ FIFO + SDRAM MemoryPlan ---

func (sc *Showcase) setupSplitBandPalette(surf *s32x.FrameSurface, t int) {
	// Entry 0: Through=1 so Genesis Plane A/B starfield & pillars shine around our canvas.
	surf.SetPaletteColor(0, s32x.PackColor(0, 0, 0, true))

	// Entries 1..32: Master SH-2 warm sunset/amber/crimson gradient.
	for i := 0; i < 32; i++ {
		r := uint8(16 + (i >> 1))
		if r > 31 {
			r = 31
		}
		g := uint8(2 + ((i * 3) >> 2))
		if g > 28 {
			g = 28
		}
		b := uint8(4 + (i >> 3))
		surf.SetPaletteColor(uint8(1+i), s32x.PackColor(r, g, b, false))
	}

	// Entries 33..64: Slave SH-2 cool cyan/cobalt/violet gradient.
	for i := 0; i < 32; i++ {
		r := uint8(2 + (i >> 2))
		g := uint8(10 + ((i * 2) / 3))
		if g > 31 {
			g = 31
		}
		b := uint8(18 + (i >> 1))
		if b > 31 {
			b = 31
		}
		surf.SetPaletteColor(uint8(33+i), s32x.PackColor(r, g, b, false))
	}

	// UI / telemetry colors:
	surf.SetPaletteColor(70, s32x.PackColor(31, 31, 31, false)) // crisp white
	surf.SetPaletteColor(71, s32x.PackColor(3, 4, 8, false))    // dark panel fill / shadow
	surf.SetPaletteColor(72, s32x.PackColor(31, 24, 4, false))  // Master gold / diamond core
	surf.SetPaletteColor(73, s32x.PackColor(4, 28, 31, false))  // Slave cyan
	surf.SetPaletteColor(74, s32x.PackColor(30, 8, 28, false))  // Mailbox/DMA magenta
	surf.SetPaletteColor(75, s32x.PackColor(7, 10, 16, false))  // Free SDRAM slate
	surf.SetPaletteColor(76, s32x.PackColor(6, 31, 10, false))  // DREQ CRC OK bright green
	surf.SetPaletteColor(77, s32x.PackColor(31, 5, 5, false))   // DREQ error red
	surf.SetPaletteColor(78, s32x.PackColor(31, 16, 4, false))  // DREQ meter 0 orange
	surf.SetPaletteColor(79, s32x.PackColor(12, 31, 18, false)) // DREQ meter 1 mint
	_ = t
}

func (sc *Showcase) fillRect8(surf *s32x.FrameSurface, x, y, w, h int, idx uint8) {
	if w <= 0 || h <= 0 {
		return
	}
	if w > len(sc.lineBuf) {
		w = len(sc.lineBuf)
	}
	for i := 0; i < w; i++ {
		sc.lineBuf[i] = idx
	}
	for row := 0; row < h; row++ {
		surf.BlitOpaque(x, y+row, w, 1, sc.lineBuf[:w])
	}
}

func (sc *Showcase) renderSplitBandMaster(surf *s32x.FrameSurface, frame *FrameState, plan s32x.ResolvedMemoryPlan) {
	phase := int(frame.DREQWord[0])
	mEnergy := int(frame.DREQWord[1])
	cx := int(frame.DREQWord[3])

	// 1. Top SDRAM 256 KB MemoryPlan live budget bar (y = 22..33, x = 44..275).
	const barX = 44
	const barY = 22
	const barW = 232
	const barH = 11
	sc.fillRect8(surf, barX-1, barY-1, barW+2, barH+2, 70) // white border
	sc.fillRect8(surf, barX, barY, barW, barH, 75)         // free SDRAM slate

	// Scale bytes -> pixels via shift (SDRAMTotalBytes = 262144 = 1<<18).
	// px = (bytes * barW) >> 18 (zero divisions!).
	bd := plan.Breakdown
	mPx := int((bd.MasterTotalBytes * barW) >> 18)
	if mPx < 8 {
		mPx = 8
	}
	sPx := int((bd.SlaveTotalBytes * barW) >> 18)
	if sPx < 8 {
		sPx = 8
	}
	sharedBytes := bd.MailboxTotalBytes + bd.DMARingBytes
	shPx := int((sharedBytes * barW) >> 18)
	if sharedBytes > 0 && shPx < 6 {
		shPx = 6
	}
	curX := barX
	sc.fillRect8(surf, curX, barY, mPx, barH, 72) // Master SDRAM (gold)
	curX += mPx
	sc.fillRect8(surf, curX, barY, sPx, barH, 73) // Slave SDRAM (cyan)
	curX += sPx
	if shPx > 0 {
		sc.fillRect8(surf, curX, barY, shPx, barH, 74) // Mailboxes + DMA ring (magenta)
	}
	DrawText5x7(surf, barX+barW-64, barY+2, "SDRAM 256K", 70, 71)

	// 2. Master SH-2 label badge (y = 38..46).
	DrawText5x7(surf, 46, 38, "M-SH2 UPPER BAND", 72, 71)

	// 3. Upper-band animated warm plasma wave (y = 50..109, x = 44..275).
	for y := 50; y < 110; y++ {
		wOff := int(sin16[(y+phase)&63]) + (mEnergy >> 2)
		for x := 0; x < 232; x += 2 {
			v := (x >> 3) + (y >> 1) + wOff
			if v < 0 {
				v = -v
			}
			c := uint8(1 + (v & 31))
			sc.lineBuf[x] = c
			sc.lineBuf[x+1] = c
		}
		surf.BlitOpaque(44, y, 232, 1, sc.lineBuf[:232])
	}

	// 4. Upper half of synchronized seam-crossing diamond (y = 84..110).
	for y := 84; y < SplitY-1; y++ {
		half := y - 84
		if half < 1 {
			half = 1
		}
		left := cx - half
		if left < 46 {
			left = 46
		}
		right := cx + half
		if right > 274 {
			right = 274
		}
		w := right - left
		if w > 0 {
			for i := 0; i < w; i++ {
				if i < 2 || i >= w-2 {
					sc.lineBuf[i] = 70
				} else {
					sc.lineBuf[i] = 72
				}
			}
			surf.BlitOpaque(left, y, w, 1, sc.lineBuf[:w])
		}
	}

	// 5. Exact Master-side split-band seam line at y = 111.
	sc.fillRect8(surf, 40, SplitY-1, 240, 1, 70)
}

func (sc *Showcase) renderSplitBandSlave(surf *s32x.FrameSurface, frame *FrameState) {
	phase := int(frame.DREQWord[0])
	sEnergy := int(frame.DREQWord[2])
	cx := int(frame.DREQWord[3])

	// 1. Exact Slave-side split-band seam line at y = 112.
	sc.fillRect8(surf, 40, SplitY, 240, 1, 73)

	// 2. Lower-band animated cool cyan/blue plasma wave (y = 113..172, x = 44..275).
	for y := 113; y < 173; y++ {
		wOff := int(sin16[(y-phase)&63]) + (sEnergy >> 2)
		for x := 0; x < 232; x += 2 {
			v := (x >> 3) + (y >> 1) + wOff
			if v < 0 {
				v = -v
			}
			c := uint8(33 + (v & 31))
			sc.lineBuf[x] = c
			sc.lineBuf[x+1] = c
		}
		surf.BlitOpaque(44, y, 232, 1, sc.lineBuf[:232])
	}

	// 3. Lower half of synchronized seam-crossing diamond (y = 113..139).
	// Mirrors Master's upper half at the exact same cx from the uncached mailbox!
	for y := SplitY + 1; y < SplitY+28; y++ {
		half := (SplitY + 27) - y
		if half < 1 {
			half = 1
		}
		left := cx - half
		if left < 46 {
			left = 46
		}
		right := cx + half
		if right > 274 {
			right = 274
		}
		w := right - left
		if w > 0 {
			for i := 0; i < w; i++ {
				if i < 2 || i >= w-2 {
					sc.lineBuf[i] = 70
				} else {
					sc.lineBuf[i] = 73
				}
			}
			surf.BlitOpaque(left, y, w, 1, sc.lineBuf[:w])
		}
	}

	// 4. Slave SH-2 label badge (y = 176..183).
	DrawText5x7(surf, 46, 176, "S-SH2 LOWER BAND", 73, 71)

	// 5. Live 68K->SH2 DREQ FIFO stream visualizer (y = 187..199, x = 44..275).
	const dreqX = 44
	const dreqY = 188
	const dreqH = 11
	sc.fillRect8(surf, dreqX-1, dreqY-1, 172, dreqH+2, 70)
	sc.fillRect8(surf, dreqX, dreqY, 170, dreqH, 71)

	// 4 animated meter bars driven by the 4 streamed DREQ words.
	colors := [4]uint8{78, 72, 73, 79}
	for i := 0; i < 4; i++ {
		slotX := dreqX + 2 + i*42
		val := int(frame.DREQWord[i] & 31)
		barLen := 6 + val
		if barLen > 38 {
			barLen = 38
		}
		sc.fillRect8(surf, slotX, dreqY+2, barLen, dreqH-4, colors[i])
	}

	// DREQ checksum verification status badge on right (x = 220..275).
	badgeCol := uint8(76)
	badgeTxt := "DREQ OK"
	if frame.DREQOK == 0 {
		badgeCol = 77
		badgeTxt = "DREQ ER"
	}
	sc.fillRect8(surf, 220, dreqY-1, 56, dreqH+2, 70)
	sc.fillRect8(surf, 221, dreqY, 54, dreqH, badgeCol)
	DrawText5x7(surf, 227, dreqY+2, badgeTxt, 71, 0)
}

// --- Act 1: Packed 8-bit VDP + SuperVDP Priority (Dual SH-2 Split-Band) ---

func (sc *Showcase) setupPacked8Palette(surf *s32x.FrameSurface, t int) {
	surf.SetPaletteColor(0, s32x.PackColor(0, 0, 0, true))
	phase := t * 2
	for phase >= 96 {
		phase -= 96
	}
	for i := 1; i <= 96; i++ {
		h := i + phase
		if h >= 96 {
			h -= 96
		}
		var r, g, b uint8
		if h < 32 {
			r = uint8(31 - h)
			g = uint8(h)
			b = 4
		} else if h < 64 {
			k := h - 32
			r = 4
			g = uint8(31 - k)
			b = uint8(k)
		} else {
			k := h - 64
			r = uint8(k)
			g = 4
			b = uint8(31 - k)
		}
		surf.SetPaletteColor(uint8(i), s32x.PackColor(r, g, b, false))
	}
	surf.SetPaletteColor(100, s32x.PackColor(31, 31, 31, false))
	surf.SetPaletteColor(101, s32x.PackColor(6, 10, 22, false))
	surf.SetPaletteColor(102, s32x.PackColor(31, 28, 8, false))
}

func (sc *Showcase) renderPacked8Master(surf *s32x.FrameSurface, t int) {
	// Master renders upper half of the rainbow ribbon (y = 84..111).
	surf.BlitOpaque(80, 84, 160, 28, sc.ribbonUpper[:])

	// BlitOpaque emblem orbits in Master's upper half (y < 112).
	ox := 104 + int(sin16[(t*3)&63])*2
	oy := 78 + (int(sin16[(t*4+16)&63]) >> 1)
	surf.BlitOpaque(ox, oy, 24, 24, sc.opaqueTile[:])

	for y := 84; y < SplitY; y++ {
		shift := int(sin16[(y+t*3)&63])
		surf.SetLineScroll(y, shift&^1)
	}
}

func (sc *Showcase) renderPacked8Slave(surf *s32x.FrameSurface, t int) {
	// Slave renders lower half of the rainbow ribbon (y = 112..139).
	surf.BlitOpaque(80, SplitY, 160, 28, sc.ribbonLower[:])

	// BlitTransparent emblem orbits in Slave's lower half (y >= 112).
	tx := 192 - int(sin16[(t*3)&63])*2
	ty := 120 - (int(sin16[(t*4+16)&63]) >> 1)
	surf.BlitTransparent(tx, ty, 24, 24, sc.transTile[:])

	for y := SplitY; y < 140; y++ {
		shift := int(sin16[(y+t*3)&63])
		surf.SetLineScroll(y, shift&^1)
	}
}

// --- Act 2: Direct Color 15-bit Spectrum (320x200, Dual SH-2 Split-Band) ---

func (sc *Showcase) renderDirect15Rows(surf *s32x.FrameSurface, t, startRow, endRow int) {
	cutX := 136 + int(sin16[(t*3)&63])*2
	cutY := 72 + (int(sin16[(t*4+16)&63]) >> 2)
	bWave := t

	for row := startRow; row < endRow; row++ {
		y := 64 + row
		g5 := uint8(row)
		isBorderY := (row == 0 || row == 31)
		for x := 64; x < 256; x += 2 {
			if x >= cutX && x < cutX+48 && y >= cutY && y < cutY+12 {
				continue
			}
			r5 := uint8((x - 64) >> 3)
			if r5 > 31 {
				r5 = 31
			}
			b5 := uint8((bWave + ((x + row*4) >> 3)) & 31)
			col := s32x.PackColor(r5, g5, b5, false)
			if isBorderY || x == 64 || x == 254 {
				col = s32x.PackColor(31, 31, 31, false)
			}
			surf.SetPixel15(x, y, col)
			surf.SetPixel15(x+1, y, col)
		}
	}
}

func (sc *Showcase) renderDirect15Master(surf *s32x.FrameSurface, t int) {
	sc.renderDirect15Rows(surf, t, 0, 16)
	for sy := 0; sy < 64; sy++ {
		surf.SetLineOffset(sy, s32x.LineTableWords)
	}
	for row := 0; row < 32; row++ {
		off := s32x.LineTableWords + uint16(64+row)*320
		surf.SetLineOffset(64+row*3, off)
		surf.SetLineOffset(64+row*3+1, off)
		surf.SetLineOffset(64+row*3+2, off)
	}
	for sy := 160; sy < 224; sy++ {
		surf.SetLineOffset(sy, s32x.LineTableWords)
	}
}

func (sc *Showcase) renderDirect15Slave(surf *s32x.FrameSurface, t int) {
	sc.renderDirect15Rows(surf, t, 16, 32)
}

// --- Act 3: Scanline RLE Prism with PRI=0 / Through=1 Override ---

func (sc *Showcase) renderRLE(surf *s32x.FrameSurface, t int) {
	surf.SetPaletteColor(0, s32x.PackColor(6, 2, 14, false))
	surf.SetPaletteColor(1, s32x.PackColor(12, 4, 24, false))
	surf.SetPaletteColor(2, s32x.PackColor(31, 24, 4, true))
	surf.SetPaletteColor(3, s32x.PackColor(31, 6, 22, true))

	wordOff := s32x.LineTableWords
	pulse := 28 + int(sin16[(t*4)&63])
	cxBase := 160 + int(sin16[(t*3)&63])*4

	for y := 0; y < 224; y++ {
		dy := y - 112
		if dy < 0 {
			dy = -dy
		}
		bgIdx := uint8(0)
		if ((y + t*2) & 16) != 0 {
			bgIdx = 1
		}

		half := (76 - dy) + (pulse >> 1)
		n := 0
		if half <= 4 {
			sc.rleLine[0] = 255
			sc.rleLine[1] = bgIdx
			sc.rleLine[2] = 63
			sc.rleLine[3] = bgIdx
			n = 4
		} else {
			left := cxBase - half
			if left < 8 {
				left = 8
			}
			right := cxBase + half
			if right > 312 {
				right = 312
			}
			midHalf := half >> 1
			midLeft := cxBase - midHalf
			midRight := cxBase + midHalf
			if midLeft < left+4 {
				midLeft = left + 4
			}
			if midRight > right-4 {
				midRight = right - 4
			}
			if midRight <= midLeft {
				midLeft = (left + right) >> 1
				midRight = midLeft + 2
			}

			n = appendRLE(sc.rleLine[:], n, left, bgIdx)
			n = appendRLE(sc.rleLine[:], n, midLeft-left, 2)
			n = appendRLE(sc.rleLine[:], n, midRight-midLeft, 3)
			n = appendRLE(sc.rleLine[:], n, right-midRight, 2)
			n = appendRLE(sc.rleLine[:], n, 320-right, bgIdx)
		}

		surf.WriteRLEScanline(y, wordOff, sc.rleLine[:n])
		wordOff += uint16(n >> 1)
	}
}

func appendRLE(dst []byte, pos, count int, colorIdx uint8) int {
	for count > 0 {
		chunk := count
		if chunk > 256 {
			chunk = 256
		}
		dst[pos] = byte(chunk - 1)
		dst[pos+1] = colorIdx
		pos += 2
		count -= chunk
	}
	return pos
}
