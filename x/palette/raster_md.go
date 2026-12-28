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

//go:build chibiten_md

package palette

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
)

// mdRasterSplit stores a pre-packed CRAM command and packed longwords so
// mdRasterHBlankCallback writes CRAM inside H40 HBlank with zero shift/loop
// overhead. For odd counts, the trailing color is stored in words[count>>1].
type mdRasterSplit struct {
	line    uint8
	count   uint8
	cramCmd uint32
	words   [MaxColorsPerLine / 2]uint32
}

type mdRasterBuf struct {
	splits [MaxRasterSplits]mdRasterSplit
	count  uint8
}

// All hardware raster state is zero-initialized flat package globals in .bss
// so 68000 code uses direct absolute addressing with zero struct-offset bloat.
var (
	mdRasterTable0       mdRasterBuf
	mdRasterTable1       mdRasterBuf
	mdRasterFront        uint8
	mdRasterPendingFront uint8
	mdRasterPendingSeq   uint16
	mdRasterPendingSwap  bool
	mdRasterLastSeq      uint16
	mdRasterCursor       uint8
	mdRasterInterval     uint8

	mdLine0Saved   bool
	mdLine0Start   uint8
	mdLine0Count   uint8
	mdLine0Orig    [MaxColorsPerLine]uint16
	mdLine0Applied [MaxColorsPerLine]uint16
)

func restoreLine0MD(screen *chibiten.Screen) {
	if !mdLine0Saved {
		return
	}
	if screen != nil {
		for i := uint8(0); i < mdLine0Count; i++ {
			flat := mdLine0Start + i
			pal := flat >> 4
			idx := flat & 0x0F
			if screen.PaletteColor(pal, idx).Raw() == mdLine0Applied[i] {
				screen.SetPaletteEntry(pal, idx, chibiten.ColorFromRaw(mdLine0Orig[i]))
			}
		}
	}
	mdLine0Saved = false
	mdLine0Start = 0
	mdLine0Count = 0
}

func mdRasterHBlankCallback(line uint8, _ *chibiten.HBlankContext) {
	if mdRasterInterval == 0 {
		return
	}
	frameSeq := md.HintFrameSeq
	newFrame := frameSeq != mdRasterLastSeq
	if newFrame {
		mdRasterLastSeq = frameSeq
		if mdRasterPendingSwap && frameSeq != mdRasterPendingSeq {
			mdRasterFront = mdRasterPendingFront
			mdRasterPendingSwap = false
		}
	}
	tbl := &mdRasterTable0
	if mdRasterFront != 0 {
		tbl = &mdRasterTable1
	}
	if newFrame {
		mdRasterCursor = 0
		if tbl.count > 0 && tbl.splits[0].line == 0 {
			mdRasterCursor = 1
		}
	}
	for mdRasterCursor < tbl.count && tbl.splits[mdRasterCursor].line < line {
		mdRasterCursor++
	}
	if mdRasterCursor >= tbl.count {
		return
	}
	sp := &tbl.splits[mdRasterCursor]
	if sp.line != line {
		return
	}
	mdRasterCursor++

	n := sp.count
	if n > 1 {
		md.VDPRegWrite(15, md.VDPReg15AutoInc2)
	}
	// Wait for the start of HBlank so CRAM writes never land in active display
	// and cause visible CRAM dots on H40 YM7101 silicon. Bursts > 4 words
	// (5..8 entries) briefly blank display around the writes to avoid spilling
	// past the ~122-cycle H40 HBlank window, without overriding active display blanking.
	blank := false
	if md.DisplayBlankMask == 0 {
		md.WaitHBlank()
		if n > 4 {
			blank = true
			md.VDPRegWrite(1, md.VDPReg1Blank)
		}
	}
	reg.Write32(md.VDPControl, sp.cramCmd)
	pairs := n >> 1
	for i := uint8(0); i < pairs; i++ {
		reg.Write32(md.VDPData, sp.words[i])
	}
	if (n & 1) != 0 {
		reg.Write16(md.VDPData, uint16(sp.words[pairs]))
	}
	if blank {
		md.VDPRegWrite(1, md.VDPReg1Default)
	}
}

func applyRasterPlatform(screen *chibiten.Screen, tbl *RasterTable) error {
	count := tbl.Count
	if count == 0 {
		clearRasterPlatform(screen)
		return nil
	}

	mdRasterPendingSwap = false
	back := mdRasterFront ^ 1
	dstTbl := &mdRasterTable0
	if back != 0 {
		dstTbl = &mdRasterTable1
	}
	dstTbl.count = count
	var firstIdx, interval uint8
	for i := uint8(0); i < count; i++ {
		src := &tbl.Splits[i]
		dst := &dstTbl.splits[i]
		line := src.Line
		dst.line = line
		dst.count = src.Count
		dst.cramCmd = md.CRAMWriteCmd(uint16(src.StartIndex) << 1)
		for p := uint8(0); p < MaxColorsPerLine/2; p++ {
			c := p << 1
			if c >= src.Count {
				break
			}
			w := uint32(src.Colors[c] & cramMask)
			if c+1 < src.Count {
				w = (w << 16) | uint32(src.Colors[c+1]&cramMask)
			}
			dst.words[p] = w
		}
		if i == 0 && line == 0 {
			firstIdx = 1
		} else {
			interval = gcdU8(interval, line)
		}
	}

	if firstIdx == 1 {
		sp0 := &tbl.Splits[0]
		saveOrig := !mdLine0Saved || mdLine0Start != sp0.StartIndex || mdLine0Count != sp0.Count
		if saveOrig {
			restoreLine0MD(screen)
			mdLine0Start = sp0.StartIndex
			mdLine0Count = sp0.Count
			mdLine0Saved = true
		}
		for i := uint8(0); i < sp0.Count; i++ {
			flat := sp0.StartIndex + i
			pal := flat >> 4
			idx := flat & 0x0F
			cur := screen.PaletteColor(pal, idx).Raw()
			if saveOrig || cur != mdLine0Applied[i] {
				mdLine0Orig[i] = cur
			}
			cVal := sp0.Colors[i] & cramMask
			screen.SetPaletteEntry(pal, idx, chibiten.ColorFromRaw(cVal))
			mdLine0Applied[i] = cVal
		}
	} else {
		restoreLine0MD(screen)
	}

	prevInterval := mdRasterInterval
	if firstIdx >= count {
		interval = 0
	} else if interval == 0 {
		interval = 1
	}
	if interval == 0 {
		mdRasterInterval = 0
		mdRasterFront = back
		if prevInterval != 0 {
			screen.SetHBlankCallback(0, nil)
		}
		return nil
	}
	if prevInterval == 0 {
		mdRasterFront = back
		mdRasterCursor = firstIdx
		mdRasterLastSeq = md.HintFrameSeq
		mdRasterInterval = interval
		screen.SetHBlankCallback(interval, mdRasterHBlankCallback)
		return nil
	}
	mdRasterPendingFront = back
	mdRasterPendingSeq = md.HintFrameSeq
	mdRasterPendingSwap = true
	if prevInterval != interval {
		mdRasterInterval = interval
		screen.SetHBlankCallback(interval, mdRasterHBlankCallback)
	}
	return nil
}

func clearRasterPlatform(screen *chibiten.Screen) {
	mdRasterInterval = 0
	mdRasterPendingSwap = false
	restoreLine0MD(screen)
	if screen != nil {
		screen.SetHBlankCallback(0, nil)
	} else {
		md.SetHBlankCallback(0, nil)
	}
}
