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

// All hardware raster state is zero-initialized so it resides in .bss
// (0 bytes of mutable .data, and 0 bytes linked when x/palette is unused).
var (
	mdRasterTable0       RasterTable
	mdRasterTable1       RasterTable
	mdRasterFront        uint8
	mdRasterPendingFront uint8
	mdRasterPendingSwap  bool
	mdRasterCursor       uint8
	mdRasterLastLine     uint8
	mdRasterInterval     uint8

	mdLine0Saved bool
	mdLine0Start uint8
	mdLine0Count uint8
	mdLine0Orig  [MaxColorsPerLine]uint16
)

func rasterBufMD(idx uint8) *RasterTable {
	if idx == 0 {
		return &mdRasterTable0
	}
	return &mdRasterTable1
}

func gcdU8(a, b uint8) uint8 {
	if a == 0 {
		return b
	}
	if b == 0 {
		return a
	}
	for a != b {
		if a > b {
			a -= b
		} else {
			b -= a
		}
	}
	return a
}

func restoreLine0MD(screen *chibiten.Screen) {
	if !mdLine0Saved {
		return
	}
	if screen != nil {
		for i := uint8(0); i < mdLine0Count; i++ {
			flat := mdLine0Start + i
			screen.SetPaletteEntry(flat>>4, flat&0x0F, chibiten.ColorFromRaw(mdLine0Orig[i]))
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
	tbl := rasterBufMD(mdRasterFront)
	if line <= mdRasterLastLine {
		if mdRasterPendingSwap {
			mdRasterFront = mdRasterPendingFront
			mdRasterPendingSwap = false
			tbl = rasterBufMD(mdRasterFront)
		}
		mdRasterCursor = 0
		if tbl.Count > 0 && tbl.Splits[0].Line == 0 {
			mdRasterCursor = 1
		}
	}
	mdRasterLastLine = line
	for mdRasterCursor < tbl.Count && tbl.Splits[mdRasterCursor].Line < line {
		mdRasterCursor++
	}
	if mdRasterCursor >= tbl.Count {
		return
	}
	sp := &tbl.Splits[mdRasterCursor]
	if sp.Line != line {
		return
	}
	mdRasterCursor++
	n := sp.Count
	if n > 1 {
		md.VDPRegWrite(15, md.VDPReg15AutoInc2)
	}
	reg.Write32(md.VDPControl, md.CRAMWriteCmd(uint16(sp.StartIndex)<<1))
	i := uint8(0)
	for ; i+1 < n; i += 2 {
		reg.Write32(md.VDPData, (uint32(sp.Colors[i])<<16)|uint32(sp.Colors[i+1]))
	}
	if i < n {
		reg.Write16(md.VDPData, sp.Colors[i])
	}
}

func applyRasterPlatform(screen *chibiten.Screen, tbl *RasterTable) error {
	count := tbl.Count
	if count == 0 {
		clearRasterPlatform(screen)
		return nil
	}

	// Cancel any unconsumed pending swap before writing to the inactive back buffer
	// so a frame-wrap HBlank ISR cannot switch to a partially populated table.
	mdRasterPendingSwap = false
	back := mdRasterFront ^ 1
	dstTbl := rasterBufMD(back)
	dstTbl.Count = count
	var firstIdx, interval uint8
	for i := uint8(0); i < count; i++ {
		src := &tbl.Splits[i]
		dst := &dstTbl.Splits[i]
		line := src.Line
		dst.Line = line
		dst.StartIndex = src.StartIndex
		dst.Count = src.Count
		for c := uint8(0); c < src.Count; c++ {
			dst.Colors[c] = src.Colors[c] & cramMask
		}
		if i == 0 && line == 0 {
			firstIdx = 1
		} else {
			interval = gcdU8(interval, line)
		}
	}

	if firstIdx == 1 {
		sp0 := &dstTbl.Splits[0]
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
			if saveOrig {
				mdLine0Orig[i] = screen.PaletteColor(pal, idx).Raw()
			}
			screen.SetPaletteEntry(pal, idx, chibiten.ColorFromRaw(sp0.Colors[i]))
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
		mdRasterPendingSwap = false
		mdRasterFront = back
		if prevInterval != 0 {
			screen.SetHBlankCallback(0, nil)
		}
		return nil
	}
	if prevInterval == 0 {
		mdRasterFront = back
		mdRasterPendingSwap = false
		mdRasterCursor = firstIdx
		mdRasterLastLine = 0xFF
		mdRasterInterval = interval
		screen.SetHBlankCallback(interval, mdRasterHBlankCallback)
		return nil
	}
	// Stage the back buffer for an atomic frame-wrap swap inside mdRasterHBlankCallback
	// so mid-frame updates never tear or desync mdRasterCursor.
	mdRasterPendingFront = back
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
	mdRasterLastLine = 0xFF
	restoreLine0MD(screen)
	if screen != nil {
		screen.SetHBlankCallback(0, nil)
	} else {
		md.SetHBlankCallback(0, nil)
	}
}
