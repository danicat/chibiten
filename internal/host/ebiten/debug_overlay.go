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

import "fmt"

// Desktop VDP debug overlay modes cycled via F7 or F12 (or CHIBITEN_DEBUG=1|2).
const (
	DebugOverlayOff  = 0
	DebugOverlayHUD  = 1
	DebugOverlayVRAM = 2
	debugOverlayMax  = 3
)

// DebugStats captures per-frame engine telemetry shown in the desktop debug overlay.
type DebugStats struct {
	LastFrameDMABytes uint32
	PendingDMABytes   uint32
	DMABudget         uint16
}

// DebugStatsDriver is an optional Driver extension reporting DMA telemetry to the desktop debug overlay.
type DebugStatsDriver interface {
	DebugStats() DebugStats
}

// ActiveSpriteCount walks the active SAT link chain and returns the number of linked sprites.
func (r *VDPRenderer) ActiveSpriteCount() int {
	satBase := r.activeSAT()
	maxSprites := int(r.activeMaxSprites())
	idx := uint8(0)
	count := 0
	for visited := 0; visited < maxSprites; visited++ {
		base := satBase + uint16(idx)*8
		w0 := r.readVRAM16(base)
		w1 := r.readVRAM16(base + 2)
		w2 := r.readVRAM16(base + 4)
		w3 := r.readVRAM16(base + 6)
		if visited == 0 && w0 == 0 && w1 == 0 && w2 == 0 && w3 == 0 {
			return 0
		}
		count++
		link := uint8(w1 & 0x7F)
		if link == 0 || int(link) >= maxSprites {
			break
		}
		idx = link
	}
	return count
}

// FormatDebugStatus builds the one-line desktop debug status string for the current VDP frame.
func FormatDebugStatus(vdp *VDPRenderer, stats DebugStats, mode int) string {
	res := "H40"
	if vdp.H32Mode {
		res = "H32"
	}
	modeName := "HUD"
	if mode == DebugOverlayVRAM {
		modeName = "VRAM"
	}
	dmaPart := fmt.Sprintf("DMA %dB", stats.LastFrameDMABytes)
	if stats.DMABudget > 0 {
		dmaPart = fmt.Sprintf("DMA %d/%dB", stats.LastFrameDMABytes, stats.DMABudget)
	}
	if stats.PendingDMABytes > 0 {
		dmaPart += fmt.Sprintf(" (+%dB)", stats.PendingDMABytes)
	}
	return fmt.Sprintf(
		"%s | SAT %d/%d | %s | OVFL %d | [F7/F12:%s]",
		res,
		vdp.ActiveSpriteCount(),
		vdp.activeMaxSprites(),
		dmaPart,
		vdp.ScanlineOverflowCount,
		modeName,
	)
}

// RenderDebugOverlay draws visual VDP diagnostics directly onto r.FrameRGBA for the desktop host.
// Mode DebugOverlayHUD renders scanline overflow markers, SAT sprite bounding boxes, and the 4x16 CRAM strip.
// Mode DebugOverlayVRAM dims the frame and renders a live 32x16 VRAM tile atlas (tiles 0..511) plus CRAM strip.
func (r *VDPRenderer) RenderDebugOverlay(mode int) {
	if mode == DebugOverlayOff {
		return
	}
	activeW := r.ActiveScreenWidth()

	if mode == DebugOverlayVRAM {
		r.dimFrameRGBA(activeW)
		r.drawVRAMAtlas(activeW)
	} else {
		r.drawSATBoxes(activeW)
	}

	r.drawOverflowMarkers(activeW)
	r.drawCRAMStrip(2, ScreenHeight-20, activeW)
}

func (r *VDPRenderer) setDebugPixel(x, y, activeW int, cr, cg, cb uint8) {
	if x < 0 || x >= activeW || y < 0 || y >= ScreenHeight {
		return
	}
	off := (y*ScreenWidth + x) * 4
	r.FrameRGBA[off] = cr
	r.FrameRGBA[off+1] = cg
	r.FrameRGBA[off+2] = cb
	r.FrameRGBA[off+3] = 255
}

func (r *VDPRenderer) drawOverflowMarkers(activeW int) {
	for y := 0; y < ScreenHeight; y++ {
		if !r.LastFrameOverflowLines[y] {
			continue
		}
		for dx := 0; dx < 4; dx++ {
			r.setDebugPixel(activeW-4+dx, y, activeW, 255, 48, 48)
		}
	}
}

func (r *VDPRenderer) drawSATBoxes(activeW int) {
	satBase := r.activeSAT()
	maxSprites := int(r.activeMaxSprites())
	idx := uint8(0)
	for visited := 0; visited < maxSprites; visited++ {
		base := satBase + uint16(idx)*8
		w0 := r.readVRAM16(base)
		w1 := r.readVRAM16(base + 2)
		w2 := r.readVRAM16(base + 4)
		w3 := r.readVRAM16(base + 6)
		if visited == 0 && w0 == 0 && w1 == 0 && w2 == 0 && w3 == 0 {
			break
		}
		sy := int(w0&0x03FF) - 128
		if r.Interlace2 {
			sy = (int(w0&0x03FF) - 256) >> 1
		}
		sx := int(w3&0x03FF) - 128
		wPx := (int((w1>>10)&0x03) + 1) * 8
		hPx := (int((w1>>8)&0x03) + 1) * 8

		if sx+wPx > 0 && sx < activeW && sy+hPx > 0 && sy < ScreenHeight {
			r.drawRectOutline(sx, sy, wPx, hPx, activeW, 64, 255, 128)
		}

		link := uint8(w1 & 0x7F)
		if link == 0 || int(link) >= maxSprites {
			break
		}
		idx = link
	}
}

func (r *VDPRenderer) drawRectOutline(x, y, w, h, activeW int, cr, cg, cb uint8) {
	x1 := x + w - 1
	y1 := y + h - 1
	for px := x; px <= x1; px++ {
		r.setDebugPixel(px, y, activeW, cr, cg, cb)
		r.setDebugPixel(px, y1, activeW, cr, cg, cb)
	}
	for py := y; py <= y1; py++ {
		r.setDebugPixel(x, py, activeW, cr, cg, cb)
		r.setDebugPixel(x1, py, activeW, cr, cg, cb)
	}
}

func (r *VDPRenderer) drawCRAMStrip(originX, originY, activeW int) {
	const swatch = 4
	const totalW = 16*swatch + 2
	const totalH = 4*swatch + 2
	for dy := 0; dy < totalH; dy++ {
		for dx := 0; dx < totalW; dx++ {
			r.setDebugPixel(originX+dx, originY+dy, activeW, 12, 12, 16)
		}
	}
	for pal := 0; pal < 4; pal++ {
		for idx := 0; idx < 16; idx++ {
			cr, cg, cb, _ := BGR333ToRGBA(r.CRAM[pal][idx])
			bx := originX + 1 + idx*swatch
			by := originY + 1 + pal*swatch
			for dy := 0; dy < swatch; dy++ {
				for dx := 0; dx < swatch; dx++ {
					r.setDebugPixel(bx+dx, by+dy, activeW, cr, cg, cb)
				}
			}
		}
	}
}

func (r *VDPRenderer) dimFrameRGBA(activeW int) {
	for y := 0; y < ScreenHeight; y++ {
		row := y * ScreenWidth * 4
		for x := 0; x < activeW; x++ {
			p := row + x*4
			r.FrameRGBA[p] >>= 2
			r.FrameRGBA[p+1] >>= 2
			r.FrameRGBA[p+2] >>= 2
			r.FrameRGBA[p+3] = 255
		}
	}
}

func (r *VDPRenderer) drawVRAMAtlas(activeW int) {
	cols := 32
	if activeW < 256 {
		cols = activeW / 8
	}
	const rows = 16
	originX := (activeW - cols*8) / 2
	if originX < 0 {
		originX = 0
	}
	const originY = 20

	maxTiles := int(r.ActiveMaxTiles())
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			tileIdx := row*cols + col
			if tileIdx >= maxTiles {
				return
			}
			bx := originX + col*8
			by := originY + row*8
			for py := 0; py < 8; py++ {
				for px := 0; px < 8; px++ {
					cidx := r.sampleTilePixel(uint16(tileIdx), px, py, false, false)
					if cidx == 0 {
						bg := uint8(24)
						if ((col + row) & 1) != 0 {
							bg = 32
						}
						r.setDebugPixel(bx+px, by+py, activeW, bg, bg, bg+6)
						continue
					}
					cr, cg, cb, _ := BGR333ToRGBA(r.CRAM[0][cidx])
					r.setDebugPixel(bx+px, by+py, activeW, cr, cg, cb)
				}
			}
		}
	}
}
