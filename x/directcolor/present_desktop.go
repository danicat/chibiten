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

//go:build !chibiten_md && !chibiten_scd_sub

package directcolor

import (
	"sync"

	"github.com/danicat/chibiten"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

type desktopAddrEntry struct {
	base  uint32
	buf   []uint16
	lines uint8
}

type desktopOverlayState struct {
	active            bool
	startLine         uint8
	lineCount         uint8
	compensateRefresh bool
	pixels            []uint16
}

var (
	desktopMu       sync.RWMutex
	desktopOverlay  desktopOverlayState
	desktopWordRAMs = map[uint32]desktopAddrEntry{}
)

func newWordRAMSurfacePlatform(baseAddr, offset uint32, lines uint8) Surface {
	base := baseAddr + offset
	if lines == 0 {
		return Surface{BaseAddr: base, Lines: 0}
	}
	buf := make([]uint16, StrideWords*int(lines))
	desktopMu.Lock()
	desktopWordRAMs[base] = desktopAddrEntry{
		base:  base,
		buf:   buf,
		lines: lines,
	}
	desktopMu.Unlock()
	return Surface{
		BaseAddr: base,
		Lines:    lines,
		buf:      buf,
	}
}

func surfaceWriteWord(s *Surface, idx uint32, c uint16) {
	if int(idx) < len(s.buf) {
		s.buf[idx] = c
	}
}

func surfaceReadWord(s *Surface, idx uint32) uint16 {
	if int(idx) < len(s.buf) {
		return s.buf[idx]
	}
	return 0
}

func surfaceFillAll(s *Surface, c uint16) {
	total := StrideWords * int(s.Lines)
	if total > len(s.buf) {
		total = len(s.buf)
	}
	for i := 0; i < total; i++ {
		s.buf[i] = c
	}
}

func copyVisibleRowsLocked(src []uint16, cfg Config) {
	needVisible := Width * int(cfg.LineCount)
	if cap(desktopOverlay.pixels) < needVisible {
		desktopOverlay.pixels = make([]uint16, needVisible)
	} else {
		desktopOverlay.pixels = desktopOverlay.pixels[:needVisible]
	}
	for row := 0; row < int(cfg.LineCount); row++ {
		srcStart := row*StrideWords + VisibleOffsetWords
		copy(desktopOverlay.pixels[row*Width:(row+1)*Width], src[srcStart:srcStart+Width])
	}
	desktopOverlay.active = true
	desktopOverlay.startLine = cfg.StartLine
	desktopOverlay.lineCount = cfg.LineCount
	desktopOverlay.compensateRefresh = cfg.CompensateRefresh
}

func installDesktopOverlay(pixels []uint16, cfg Config) {
	desktopMu.Lock()
	copyVisibleRowsLocked(pixels, cfg)
	desktopMu.Unlock()

	ebitenhost.SetDirectColorHook(renderDesktopOverlay)
}

// PresentDMA registers a Desktop/Headless overlay rendering ONLY the Width (160)
// visible 9-bit RGB333 pixels from each StrideWords (198) row of surf (starting at
// VisibleOffsetWords = 16, stretched 2x horizontally to 320px) onto VDPRenderer.FrameRGBA
// over scanlines [cfg.StartLine, cfg.StartLine+cfg.LineCount), leaving all other
// scanlines showing normal 320px VDP planes and sprites.
func PresentDMA(screen *chibiten.Screen, surf *Surface, cfg Config) error {
	_ = screen
	if err := cfg.Validate(); err != nil {
		return err
	}
	if surf == nil {
		return ErrInvalidSurface
	}
	if surf.Lines < cfg.LineCount {
		return ErrInvalidConfig
	}
	need := StrideWords * int(cfg.LineCount)
	if len(surf.buf) < need {
		return ErrInvalidSurface
	}
	installDesktopOverlay(surf.buf, cfg)
	return nil
}

// PresentAddrDMA presents a Desktop/Headless Word RAM surface previously created
// with NewWordRAMSurface or NewWordRAM1MSurface at srcAddr (or a word-aligned
// sub-offset within it), extracting ONLY the Width (160) visible pixels at
// VisibleOffsetWords from each StrideWords (198) scanline.
// Returns ErrInvalidAddress if srcAddr is zero, odd-aligned, or unmapped on desktop.
func PresentAddrDMA(screen *chibiten.Screen, srcAddr uint32, cfg Config) error {
	_ = screen
	if err := cfg.Validate(); err != nil {
		return err
	}
	if srcAddr == 0 || (srcAddr&1) != 0 {
		return ErrInvalidAddress
	}
	need := StrideWords * int(cfg.LineCount)

	desktopMu.Lock()
	var matched []uint16
	if entry, ok := desktopWordRAMs[srcAddr]; ok && len(entry.buf) >= need {
		matched = entry.buf[:need]
	} else {
		for _, entry := range desktopWordRAMs {
			if srcAddr < entry.base {
				continue
			}
			wordOff := int((srcAddr - entry.base) >> 1)
			if wordOff >= 0 && wordOff+need <= len(entry.buf) {
				matched = entry.buf[wordOff : wordOff+need]
				break
			}
		}
	}
	if matched == nil {
		desktopMu.Unlock()
		return ErrInvalidAddress
	}
	copyVisibleRowsLocked(matched, cfg)
	desktopMu.Unlock()

	ebitenhost.SetDirectColorHook(renderDesktopOverlay)
	return nil
}

// ClearOverlay clears any active Desktop/Headless Direct Color overlay immediately
// so subsequent frames render normal 320x224 VDP planes and sprites.
func ClearOverlay() {
	desktopMu.Lock()
	desktopOverlay.active = false
	desktopOverlay.lineCount = 0
	desktopOverlay.pixels = desktopOverlay.pixels[:0]
	desktopMu.Unlock()

	ebitenhost.ClearDirectColorHook()
}

func renderDesktopOverlay(vdp *ebitenhost.VDPRenderer) {
	desktopMu.RLock()
	defer desktopMu.RUnlock()

	if !desktopOverlay.active || desktopOverlay.lineCount == 0 {
		return
	}
	need := Width * int(desktopOverlay.lineCount)
	if len(desktopOverlay.pixels) < need {
		return
	}

	activeW := vdp.ActiveScreenWidth()
	interlaced := vdp.Interlace2 && len(vdp.FrameRGBAInterlaced) >= ebitenhost.ScreenHeight*2*activeW*4

	for row := 0; row < int(desktopOverlay.lineCount); row++ {
		y := int(desktopOverlay.startLine) + row
		if y >= ebitenhost.ScreenHeight {
			break
		}
		srcRow := desktopOverlay.pixels[row*Width : (row+1)*Width]
		dstRow := y * ebitenhost.ScreenWidth * 4

		for lx := 0; lx < Width; lx++ {
			sampleIdx := lx
			if desktopOverlay.compensateRefresh {
				sampleIdx = int(MapX(uint8(lx)))
			}
			cr, cg, cb, ca := ebitenhost.BGR333ToRGBA(srcRow[sampleIdx])

			// Stretch each 160-column direct-color pixel 2x horizontally to 320px.
			p := dstRow + lx*8
			vdp.FrameRGBA[p] = cr
			vdp.FrameRGBA[p+1] = cg
			vdp.FrameRGBA[p+2] = cb
			vdp.FrameRGBA[p+3] = ca
			vdp.FrameRGBA[p+4] = cr
			vdp.FrameRGBA[p+5] = cg
			vdp.FrameRGBA[p+6] = cb
			vdp.FrameRGBA[p+7] = ca

			if interlaced {
				x0 := lx * 2
				if x0 < activeW {
					r0 := (y*2)*activeW*4 + x0*4
					r1 := (y*2+1)*activeW*4 + x0*4
					vdp.FrameRGBAInterlaced[r0] = cr
					vdp.FrameRGBAInterlaced[r0+1] = cg
					vdp.FrameRGBAInterlaced[r0+2] = cb
					vdp.FrameRGBAInterlaced[r0+3] = ca
					vdp.FrameRGBAInterlaced[r1] = cr
					vdp.FrameRGBAInterlaced[r1+1] = cg
					vdp.FrameRGBAInterlaced[r1+2] = cb
					vdp.FrameRGBAInterlaced[r1+3] = ca
					if x0+1 < activeW {
						vdp.FrameRGBAInterlaced[r0+4] = cr
						vdp.FrameRGBAInterlaced[r0+5] = cg
						vdp.FrameRGBAInterlaced[r0+6] = cb
						vdp.FrameRGBAInterlaced[r0+7] = ca
						vdp.FrameRGBAInterlaced[r1+4] = cr
						vdp.FrameRGBAInterlaced[r1+5] = cg
						vdp.FrameRGBAInterlaced[r1+6] = cb
						vdp.FrameRGBAInterlaced[r1+7] = ca
					}
				}
			}
		}
	}
}
