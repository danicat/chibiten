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

package directcolor

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
)

const (
	dmaBankSize    uint32 = 0x20000
	dmaBankMask    uint32 = dmaBankSize - 1
	scdWordRAMBase uint32 = WordRAMBase
	scdWordRAMEnd  uint32 = WordRAMBase + WordRAM2MSize
)

// dmaTriggerWord lives in Main WRAM (.bss) so the final CRAM DMA trigger word
// written to VDPControl originates from RAM rather than cartridge ROM immediate
// data, as required by real Mega Drive 68000/YM7101 silicon.
var dmaTriggerWord uint16

func newWordRAMSurfacePlatform(base, offset uint32, lines uint8) Surface {
	return Surface{
		BaseAddr: base + offset,
		Lines:    lines,
	}
}

func surfaceWriteWord(s *Surface, idx uint32, c uint16) {
	if s.BaseAddr != 0 {
		reg.Write16(s.BaseAddr+(idx<<1), c)
		return
	}
	if idx < uint32(len(s.buf)) {
		s.buf[idx] = c
	}
}

func surfaceReadWord(s *Surface, idx uint32) uint16 {
	if s.BaseAddr != 0 {
		return reg.Read16(s.BaseAddr + (idx << 1))
	}
	if idx < uint32(len(s.buf)) {
		return s.buf[idx]
	}
	return 0
}

func surfaceFillAll(s *Surface, c uint16) {
	total := rowOffset(s.Lines)
	if s.BaseAddr != 0 {
		pair := (uint32(c) << 16) | uint32(c)
		addr := s.BaseAddr
		longs := total >> 1
		for i := uint32(0); i < longs; i++ {
			reg.Write32(addr, pair)
			addr += 4
		}
		return
	}
	limit := uint32(len(s.buf))
	if total < limit {
		limit = total
	}
	for i := uint32(0); i < limit; i++ {
		s.buf[i] = c
	}
}

// PresentDMA streams surf to CRAM[0] via continuous 68000-to-CRAM DMA over
// scanlines [cfg.StartLine, cfg.StartLine+cfg.LineCount).
//
// On Mega Drive / Sega CD hardware, surf must have a non-zero, even-aligned
// BaseAddr (such as one returned by NewWordRAMSurface or NewWordRAM1MSurface).
// Call cleanly right after screen.Commit() (or inside Draw when Update finishes
// in < 2 ms before cfg.StartLine) for locked 60 FPS presentation.
func PresentDMA(screen *chibiten.Screen, surf *Surface, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if surf == nil {
		return ErrInvalidSurface
	}
	if surf.Lines < cfg.LineCount {
		return ErrInvalidConfig
	}
	if surf.BaseAddr == 0 || (surf.BaseAddr&1) != 0 {
		return ErrInvalidAddress
	}
	return PresentAddrDMA(screen, surf.BaseAddr, cfg)
}

// PresentAddrDMA streams StrideWords * cfg.LineCount (198 * LineCount) big-endian
// RGB333 words starting at even physical 68000 bus address srcAddr into CRAM[0]
// while display is blanked, then restores active display, VDP auto-increment, and
// CRAM[0] cleanly inside HBlank of scanline cfg.StartLine + cfg.LineCount.
//
// Each 198-word scanline covers the full YM7101 H40 forced-blank DMA stride
// (210 H40 slots minus 6 DRAM refresh slots x 2 fast-DMA fetch stalls = 198 words),
// with the 160 visible active columns starting at VisibleOffsetWords (16).
//
// Call right after screen.Commit() (or inside Draw when Update finishes well before
// cfg.StartLine). Interrupts stay enabled while waiting for scanline StartLine-1 so
// VInt (line 224) and HBlank handlers above StartLine are never missed.
func PresentAddrDMA(screen *chibiten.Screen, srcAddr uint32, cfg Config) error {
	_ = screen
	if err := cfg.Validate(); err != nil {
		return err
	}
	if srcAddr == 0 || (srcAddr&1) != 0 {
		return ErrInvalidAddress
	}

	// Precompute first DMA burst registers before entering the scanline-sync section
	// so the HBlank trigger window executes with minimum 68000 latency.
	// Any NewWordRAM1MSurface fits inside one 128 KB bank (zero splits).
	remaining := uint16(rowOffset(cfg.LineCount))
	// Apply Sega CD Word RAM +2 B (+1 word) VDP DMA pipeline latch compensation once.
	curSrc := srcAddr
	if curSrc >= scdWordRAMBase && curSrc+2 < scdWordRAMEnd {
		curSrc += 2
	}
	wordsToBoundary := (dmaBankSize - (curSrc & dmaBankMask)) >> 1
	firstChunk := uint32(remaining)
	if firstChunk > wordsToBoundary {
		firstChunk = wordsToBoundary
	}
	firstWords := uint16(firstChunk)
	firstSrcWord := curSrc >> 1
	reg1920 := (uint32(0x9300|(firstWords&0xFF)) << 16) | uint32(0x9400|((firstWords>>8)&0xFF))
	reg2122 := (uint32(0x9500|(firstSrcWord&0xFF)) << 16) | uint32(0x9600|((firstSrcWord>>8)&0xFF))
	reg23Cmd := (uint32(0x9700|((firstSrcWord>>16)&0x7F)) << 16) | 0xC000

	// Step 1: Synchronize to target active scanline cfg.StartLine via VDP V-counter ($C00008).
	// On NTSC V28, active display is [0..223] and VBlank/borders are [224..255]
	// (0xE0..0xEA -> 0xE5..0xFF -> 0x00). Keeping interrupts enabled until the line
	// immediately preceding cfg.StartLine avoids missing VInt at line 224 and enters
	// immediately on the current frame when called during VBlank or top active lines.
	if cfg.StartLine == 0 {
		for md.ReadVCounter() != 0xFF {
		}
		reg.DisableInterrupts()
		_ = md.ReadVDPStatus()
		reg.Write32(md.VDPControl, reg1920)
		reg.Write32(md.VDPControl, reg2122)
		dmaTriggerWord = 0x0080
		for md.ReadVCounter() == 0xFF {
		}
	} else {
		// If currently in VBlank (v >= 224) or past StartLine on active display (v >= StartLine),
		// wait with interrupts enabled for V-counter to wrap into [0..StartLine-1].
		// If already in [0..StartLine-1] on the current frame, exits immediately.
		for md.ReadVCounter() >= cfg.StartLine {
		}
		targetPrev := cfg.StartLine - 1
		for {
			v := md.ReadVCounter()
			if v >= targetPrev && v < MaxLines {
				break
			}
		}
		reg.DisableInterrupts()
		_ = md.ReadVDPStatus()
		reg.Write32(md.VDPControl, reg1920)
		reg.Write32(md.VDPControl, reg2122)
		dmaTriggerWord = 0x0080
		for md.ReadVCounter() < cfg.StartLine {
		}
	}

	// Step 2: Wait for active display of scanline StartLine-1 to finish (V increments at
	// H=0xA5 while the last 16px render through H=0xAC; right border/HBlank begins at 0xAD).
	// Guard with h < 0x80 so we never stall if H already wrapped past 0xFF into [0x00..0x7F].
	for {
		h := md.ReadHCounter()
		if h < 0x80 || h >= 0xAD {
			break
		}
	}

	// Step 3: Turn VDP Display OFF (Reg 1 = 0x34) and set auto-increment to 0 (Reg 15 = 0x00)
	// in a single 32-bit write, then write Reg 23 + CRAM DMA address 0 high word ($C000) and
	// trigger CRAM DMA from WRAM ($0080) inside HSync/left blanking so visible column 0 lands
	// at VisibleOffsetWords (16).
	reg.Write32(md.VDPControl, (uint32(0x8100|uint16(md.VDPReg1Blank))<<16)|0x8F00)
	reg.Write32(md.VDPControl, reg23Cmd)
	reg.Write16(md.VDPControl, dmaTriggerWord)

	curSrc += firstChunk << 1
	remaining -= firstWords

	// Continue immediately only if srcAddr+bytes crossed a 128 KB DMA address wrap boundary.
	for remaining > 0 {
		wordsToBoundary = (dmaBankSize - (curSrc & dmaBankMask)) >> 1
		chunk := uint32(remaining)
		if chunk > wordsToBoundary {
			chunk = wordsToBoundary
		}
		wCount := uint16(chunk)
		srcWord := curSrc >> 1

		reg.Write32(md.VDPControl, (uint32(0x9300|(wCount&0xFF))<<16)|uint32(0x9400|((wCount>>8)&0xFF)))
		reg.Write32(md.VDPControl, (uint32(0x9500|(srcWord&0xFF))<<16)|uint32(0x9600|((srcWord>>8)&0xFF)))
		reg.Write32(md.VDPControl, (uint32(0x9700|((srcWord>>16)&0x7F))<<16)|0xC000)
		reg.Write16(md.VDPControl, dmaTriggerWord)

		curSrc += chunk << 1
		remaining -= wCount
	}

	// Step 4: Immediately after the 68000 resumes inside HBlank of scanline
	// StartLine + LineCount, re-enable VDP Display (Reg 1 = 0x74) and auto-inc = 2
	// (Reg 15 = 0x02) while still inside HBlank so the next scanline renders full 320px
	// planes and sprites cleanly, then restore CRAM[0] = BackdropRGB333 before active pixel 0.
	reg.Write32(md.VDPControl, (uint32(0x8100|uint16(md.VDPReg1Default))<<16)|uint32(0x8F00|uint16(md.VDPReg15AutoInc2)))
	reg.Write32(md.VDPControl, md.CRAMWriteCmd(0x0000))
	reg.Write16(md.VDPData, cfg.BackdropRGB333&0x0EEE)

	reg.EnableInterrupts()
	return nil
}

// ClearOverlay is a no-op on Mega Drive / Sega CD hardware, where direct-color
// output only occurs on frames that explicitly invoke PresentDMA or PresentAddrDMA.
func ClearOverlay() {}
