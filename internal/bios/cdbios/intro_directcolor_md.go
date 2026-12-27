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

//go:build chibiten_md && cdbios_directcolor

package main

import (
	"github.com/danicat/chibiten/compress"
	"github.com/danicat/chibiten/hw/mcd"
	"github.com/danicat/chibiten/internal/hal/reg"
	"github.com/danicat/chibiten/x/directcolor"
)

const (
	biosUIModeReady          uint8  = 0xB0
	biosUICmdIntro1MStart    uint8  = 0xB8
	biosUICmdIntro1MStep     uint8  = 0xB9
	biosUICmdIntro1MEnd      uint8  = 0xBA
	biosIntroWaitLimit       uint32 = 250000
	biosIntroStrideWords     uint16 = directcolor.StrideWords
	biosIntroVisibleOffWords uint16 = directcolor.VisibleOffsetWords
)

//go:noinline
func waitSubReady() bool {
	for i := uint32(0); i < biosIntroWaitLimit; i++ {
		if reg.Read8(mcd.RegCommSubFlag) == biosUIModeReady {
			return true
		}
		reg.Nop()
	}
	return false
}

//go:noinline
func sendIntroSync(cmd uint8) bool {
	if !waitSubReady() {
		return false
	}
	reg.Write8(mcd.RegCommMainFlag, cmd)
	for i := uint32(0); i < biosIntroWaitLimit; i++ {
		if reg.Read8(mcd.RegCommSubFlag) == cmd {
			reg.Write8(mcd.RegCommMainFlag, biosUIModeReady)
			return waitSubReady()
		}
		reg.Nop()
	}
	reg.Write8(mcd.RegCommMainFlag, biosUIModeReady)
	return false
}

//go:noinline
func unpackIntroStrip(zx0 string, dstAddr uint32) uint32 {
	compress.ZX0UnpackString(zx0, logoTileBuf[:introArtStripBytes])
	for i := 0; i < introArtStripBytes; i++ {
		reg.Write16(dstAddr, introArtPalette[logoTileBuf[i]])
		dstAddr += 2
	}
	return dstAddr
}

func biosNewIntroSurface() directcolor.Surface {
	return directcolor.NewWordRAM1MSurface(0, introLineCount)
}

// biosIntroStart enters Sega CD 1M/1M Word RAM mode ($B8 phase 0), unpacks the
// pre-baked ZX0 Option A base frame once directly into Bank 0 ($200000) reusing
// logoTileBuf with zero extra WRAM, and triggers $B8 phase 1 so the 12.5 MHz
// Sub-68K caches the master frame in PRG-RAM, builds RGB333 LUTs, and mirrors
// clean HBlank-padded scanlines into both 1M banks.
//
//go:noinline
func biosIntroStart(surf *directcolor.Surface) bool {
	reg.Write16(mcd.RegCOMCMDBase+2, 0)
	if !sendIntroSync(biosUICmdIntro1MStart) {
		return false
	}
	addr := unpackIntroStrip(introArtTopZX0, surf.BaseAddr)
	_ = unpackIntroStrip(introArtBotZX0, addr)

	reg.Write16(mcd.RegCOMCMDBase+2, 1)
	reg.Write16(mcd.RegCOMCMDBase+4, biosIntroStrideWords)
	reg.Write16(mcd.RegCOMCMDBase+6, biosIntroVisibleOffWords)
	reg.Write16(mcd.RegCOMCMDBase+8, introBackdropRGB333)
	reg.Write16(mcd.RegCOMCMDBase+10, introArtCols)
	return sendIntroSync(biosUICmdIntro1MStart)
}

// biosIntroStepAsync performs the zero-stall async 1M/1M bank swap + Sub-68K kick ($B9).
// Sub-68K flips RET immediately (~10 us handshake), then renders nextFrame into Bank B
// ($0C0000) in parallel while Main-68K blasts Bank A ($200000) via directcolor.PresentDMA.
//
//go:noinline
func biosIntroStepAsync(surf *directcolor.Surface, nextFrame uint16) {
	_ = surf
	if !waitSubReady() {
		return
	}
	reg.Write16(mcd.RegCOMCMDBase+2, nextFrame)
	reg.Write8(mcd.RegCommMainFlag, biosUICmdIntro1MStep)
	for i := uint32(0); i < biosIntroWaitLimit; i++ {
		if reg.Read8(mcd.RegCommSubFlag) == biosUICmdIntro1MStep {
			reg.Write8(mcd.RegCommMainFlag, biosUIModeReady)
			for j := uint32(0); j < biosIntroWaitLimit; j++ {
				if reg.Read8(mcd.RegCommSubFlag) != biosUICmdIntro1MStep {
					return
				}
				reg.Nop()
			}
			return
		}
		reg.Nop()
	}
	reg.Write8(mcd.RegCommMainFlag, biosUIModeReady)
}

// biosIntroEnd waits for any in-flight Sub-68K render to complete and sends $BA so
// Sub-CPU cleanly restores 2M Word RAM (MODE=0, RET=1) before menu / _BURAM / disc boot.
func biosIntroEnd() {
	_ = sendIntroSync(biosUICmdIntro1MEnd)
}
