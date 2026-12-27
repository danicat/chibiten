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

package segacd

// WordRAMMode selects Sega CD Word RAM partitioning for Dual-CPU execution.
type WordRAMMode uint8

const (
	// Mode1M (default) splits Word RAM into two 128 KB banks (Bank 0 and Bank 1)
	// swapped atomically between Main-68K ($200000) and Sub-68K ($0C0000) each frame.
	Mode1M WordRAMMode = 0
	// Mode2M shares one contiguous 256 KB Word RAM window ($200000 Main / $080000 Sub)
	// for heavy Graphics ASIC scenes while Main-68K stays resident in 64 KB WRAM.
	Mode2M WordRAMMode = 1
)

// Hardware Word RAM capacity and alignment invariants.
const (
	WordRAM1MBankBytes   uint32 = 128 * 1024 // 131,072 B per 1M Word RAM bank
	WordRAM2MTotalBytes  uint32 = 256 * 1024 // 262,144 B total 2M Word RAM
	DefaultMaxFrameBytes uint32 = 16 * 1024  // 16 KB default FrameState safety cap

	Align68kBytes       uint32 = 2   // 68000 word alignment
	AlignCDCDMABytes    uint32 = 8   // LC89510 Hardware CDC DMA alignment
	AlignASICStampBytes uint32 = 512 // Graphics ASIC stamp & map alignment
	ASICStampMapBytes   uint32 = 512 // 16x16 x 2B big-endian stamp map
	ASICTraceLineBytes  uint32 = 8   // 8 bytes per scanline in ASIC trace table
	ASICMaxViewportW    uint16 = 512
	ASICMaxViewportH    uint16 = 256
)

// MemoryPlan declares the exact Word RAM budgets used by a Dual-CPU Sega CD game.
// Any subsystem left at 0 costs 0 bytes.
type MemoryPlan struct {
	FrameStateBytes  uint32 // Optional explicit FrameState reservation (0 = exact sizeof(F))
	TileStageBytes   uint32 // Optional dynamic tile staging buffer (8B CDC-DMA aligned; 0 = unused)
	MirroredCSBBytes uint32 // Optional Z80 .CSB bank mirrored at top of both 1M banks (0 = unused)
	ASICStampsBytes  uint32 // Optional 2M Graphics ASIC stamp art buffer (512B aligned; 0 = unused)
	ASICViewportW    uint16 // Optional 2M Graphics ASIC viewport width in px (multiple of 8, <= 512)
	ASICViewportH    uint16 // Optional 2M Graphics ASIC viewport height in px (multiple of 8, <= 256)
}

// ResolvedPlan holds exact hardware-aligned Word RAM offsets and byte totals
// validated by MemoryPlan.Resolve / ResolveForMode.
type ResolvedPlan struct {
	// Shared regions at the base of the active bank (1M or 2M).
	FrameStateOffset uint32
	FrameStateSize   uint32
	TileStageOffset  uint32
	TileStageSize    uint32

	// 1M/1M mirrored .CSB bank placed at the exact same top offset of both Bank 0 and Bank 1.
	MirroredCSBOffset uint32
	MirroredCSBSize   uint32
	Bank1MUsedBytes   uint32
	Bank1MFreeBytes   uint32
	CanSwitch1M       bool

	// 2M Word RAM layout (used in Mode2M and during transient 1M -> 2M ASIC scenes).
	HasASIC             bool
	ASICStampsOffset    uint32
	ASICStampsSize      uint32
	ASICMapOffset       uint32
	ASICMapSize         uint32
	ASICTraceOffset     uint32
	ASICTraceSize       uint32
	ASICImageOffset     uint32
	ASICImageSize       uint32
	ASICViewportW       uint16
	ASICViewportH       uint16
	MirroredCSB2MOffset uint32
	Total2MUsedBytes    uint32
	Total2MFreeBytes    uint32
}

func alignUpU32(n, align uint32) uint32 {
	if align <= 1 || n == 0 {
		return n
	}
	mask := align - 1
	return (n + mask) &^ mask
}

func alignUpU32Checked(n, align uint32) (uint32, bool) {
	if align <= 1 || n == 0 {
		return n, true
	}
	mask := align - 1
	if n > ^uint32(0)-mask {
		return ^uint32(0), false
	}
	return (n + mask) &^ mask, true
}

func addU32Checked(a, b uint32) (uint32, bool) {
	if a > ^uint32(0)-b {
		return ^uint32(0), false
	}
	return a + b, true
}

func addU32Sat(a, b uint32) uint32 {
	if a > ^uint32(0)-b {
		return ^uint32(0)
	}
	return a + b
}

// Resolve validates p for default 1M/1M mode (128 KB per bank) and, when ASIC
// fields are configured, also validates the contiguous 2M ASIC layout (256 KB).
// Fails fast with exact byte diagnostics on any alignment or budget overflow.
func (p MemoryPlan) Resolve(frameSize uint32) (ResolvedPlan, error) {
	return p.ResolveForMode(Mode1M, frameSize)
}

// ResolveForMode validates p against the hardware Word RAM limits for mode.
// In Mode1M, every per-bank region (FrameState + TileStage + MirroredCSB) must
// fit <= 128 KB, and any configured ASIC regions must fit <= 256 KB in 2M mode.
// In Mode2M, all configured regions must fit <= 256 KB contiguous 2M Word RAM.
func (p MemoryPlan) ResolveForMode(mode WordRAMMode, frameSize uint32) (ResolvedPlan, error) {
	var out ResolvedPlan
	if mode != Mode1M && mode != Mode2M {
		return out, planInvalidModeErr(mode)
	}

	if p.FrameStateBytes > 0 && frameSize > p.FrameStateBytes {
		return out, planFrameExceedsPlanErr(frameSize, p.FrameStateBytes)
	}
	effFrame := frameSize
	if p.FrameStateBytes > effFrame {
		effFrame = p.FrameStateBytes
	}
	frameAligned, okFrame := alignUpU32Checked(effFrame, Align68kBytes)
	if !okFrame || frameAligned > WordRAM2MTotalBytes {
		tileDiag, _ := alignUpU32Checked(p.TileStageBytes, AlignCDCDMABytes)
		csbDiag, _ := alignUpU32Checked(p.MirroredCSBBytes, AlignCDCDMABytes)
		if mode == Mode1M {
			return out, plan1MOverflowErr(frameAligned, frameAligned, tileDiag, csbDiag)
		}
		return out, plan2MOverflowErr(frameAligned, frameAligned, tileDiag, 0, csbDiag)
	}
	out.FrameStateOffset = 0
	out.FrameStateSize = frameAligned

	cursor := frameAligned
	if p.TileStageBytes > 0 {
		tileOff, okOff := alignUpU32Checked(cursor, AlignCDCDMABytes)
		tileSize, okSize := alignUpU32Checked(p.TileStageBytes, AlignCDCDMABytes)
		if !okOff || !okSize || tileOff > WordRAM2MTotalBytes || tileSize > WordRAM2MTotalBytes-tileOff {
			csbDiag, _ := alignUpU32Checked(p.MirroredCSBBytes, AlignCDCDMABytes)
			return out, plan2MOverflowErr(addU32Sat(tileOff, tileSize), frameAligned, tileSize, 0, csbDiag)
		}
		out.TileStageOffset = tileOff
		out.TileStageSize = tileSize
		cursor = tileOff + tileSize
	}

	var csbSize uint32
	if p.MirroredCSBBytes > 0 {
		var okCSB bool
		csbSize, okCSB = alignUpU32Checked(p.MirroredCSBBytes, AlignCDCDMABytes)
		if !okCSB {
			return out, planInvalidCSBErr(p.MirroredCSBBytes)
		}
		out.MirroredCSBSize = csbSize
	}

	// Validate 1M bank budget (<= 128 KB) in Mode1M, and also populate 1M bank
	// offsets in Mode2M whenever the non-ASIC layout fits in 128 KB so dynamic
	// 2M -> 1M switches (RequestMode1M) place MirroredCSB at the top of each 1M bank.
	used1M, ok1M := addU32Checked(cursor, csbSize)
	fits1M := ok1M && csbSize <= WordRAM1MBankBytes && cursor <= WordRAM1MBankBytes && used1M <= WordRAM1MBankBytes
	var csbOff1M uint32
	if fits1M && csbSize > 0 {
		csbOff1M = (WordRAM1MBankBytes - csbSize) &^ (AlignCDCDMABytes - 1)
		if cursor > csbOff1M {
			fits1M = false
		}
	}
	if mode == Mode1M && !fits1M {
		return out, plan1MOverflowErr(used1M, out.FrameStateSize, out.TileStageSize, csbSize)
	}
	if fits1M {
		out.MirroredCSBOffset = csbOff1M
		out.Bank1MUsedBytes = used1M
		out.Bank1MFreeBytes = WordRAM1MBankBytes - used1M
		out.CanSwitch1M = true
	}

	// Validate optional Graphics ASIC configuration (2M Word RAM).
	hasAnyASIC := p.ASICStampsBytes > 0 || p.ASICViewportW > 0 || p.ASICViewportH > 0
	cursor2M := cursor
	var asicTotal uint32
	if hasAnyASIC {
		if p.ASICStampsBytes == 0 {
			return out, planInvalidASICErr("ASICStampsBytes must be > 0 when ASIC viewport is configured")
		}
		if p.ASICViewportW == 0 || p.ASICViewportH == 0 {
			return out, planInvalidASICErr("ASICViewportW and ASICViewportH must be > 0 when ASICStampsBytes is configured")
		}
		if (p.ASICViewportW&7) != 0 || (p.ASICViewportH&7) != 0 || p.ASICViewportW > ASICMaxViewportW || p.ASICViewportH > ASICMaxViewportH {
			return out, planInvalidASICDimsErr(p.ASICViewportW, p.ASICViewportH)
		}

		stampsOff, ok := alignUpU32Checked(cursor2M, AlignASICStampBytes)
		if !ok {
			return out, planInvalidASICErr("ASICStampsBytes alignment overflow")
		}
		stampsSize, ok := alignUpU32Checked(p.ASICStampsBytes, AlignASICStampBytes)
		if !ok {
			return out, planInvalidASICErr("ASICStampsBytes alignment overflow")
		}
		stampsEnd, ok := addU32Checked(stampsOff, stampsSize)
		if !ok {
			return out, plan2MOverflowErr(stampsEnd, out.FrameStateSize, out.TileStageSize, stampsSize, csbSize)
		}
		mapOff, ok := alignUpU32Checked(stampsEnd, AlignASICStampBytes)
		if !ok {
			return out, plan2MOverflowErr(mapOff, out.FrameStateSize, out.TileStageSize, addU32Sat(stampsSize, ASICStampMapBytes), csbSize)
		}
		mapSize := ASICStampMapBytes
		mapEnd, ok := addU32Checked(mapOff, mapSize)
		if !ok {
			return out, plan2MOverflowErr(mapEnd, out.FrameStateSize, out.TileStageSize, addU32Sat(stampsSize, mapSize), csbSize)
		}
		traceOff, ok := alignUpU32Checked(mapEnd, AlignCDCDMABytes)
		if !ok {
			return out, plan2MOverflowErr(traceOff, out.FrameStateSize, out.TileStageSize, addU32Sat(stampsSize, mapSize), csbSize)
		}
		traceSize := uint32(p.ASICViewportH) * ASICTraceLineBytes
		traceEnd, ok := addU32Checked(traceOff, traceSize)
		if !ok {
			return out, plan2MOverflowErr(traceEnd, out.FrameStateSize, out.TileStageSize, addU32Sat(stampsSize, addU32Sat(mapSize, traceSize)), csbSize)
		}
		imgOff, ok := alignUpU32Checked(traceEnd, AlignCDCDMABytes)
		if !ok {
			return out, plan2MOverflowErr(imgOff, out.FrameStateSize, out.TileStageSize, addU32Sat(stampsSize, addU32Sat(mapSize, traceSize)), csbSize)
		}
		imgTiles := uint32(p.ASICViewportW>>3) * uint32(p.ASICViewportH>>3)
		imgSize := imgTiles * 32

		end2M, ok := addU32Checked(imgOff, imgSize)
		if !ok {
			return out, plan2MOverflowErr(end2M, out.FrameStateSize, out.TileStageSize, ^uint32(0), csbSize)
		}
		asicTotal = end2M - cursor2M

		out.HasASIC = true
		out.ASICStampsOffset = stampsOff
		out.ASICStampsSize = stampsSize
		out.ASICMapOffset = mapOff
		out.ASICMapSize = mapSize
		out.ASICTraceOffset = traceOff
		out.ASICTraceSize = traceSize
		out.ASICImageOffset = imgOff
		out.ASICImageSize = imgSize
		out.ASICViewportW = p.ASICViewportW
		out.ASICViewportH = p.ASICViewportH
		cursor2M = end2M
	}

	// Validate 2M total budget (<= 256 KB).
	total2M, ok2M := addU32Checked(cursor2M, csbSize)
	if !ok2M || csbSize > WordRAM2MTotalBytes || cursor2M > WordRAM2MTotalBytes || total2M > WordRAM2MTotalBytes {
		return out, plan2MOverflowErr(total2M, out.FrameStateSize, out.TileStageSize, asicTotal, csbSize)
	}
	if csbSize > 0 {
		// Whenever the plan supports 1M <-> 2M switching (starting in Mode1M OR Mode2M),
		// pin MirroredCSB2MOffset to the exact same Main-68K / Z80 offset as MirroredCSBOffset
		// so Z80 playback stays at one invariant address across every runtime 1M <-> 2M switch.
		if out.CanSwitch1M && cursor2M <= out.MirroredCSBOffset {
			out.MirroredCSB2MOffset = out.MirroredCSBOffset
		} else if out.CanSwitch1M && out.HasASIC && cursor2M > out.MirroredCSBOffset {
			// Place ASIC buffers in the upper 128 KB ($20000..$3FFFF, 512B-aligned) above
			// the 1M-compatible lower 128 KB ([FrameState, TileStage, MirroredCSB]) whenever
			// they fit so MirroredCSB2MOffset still equals MirroredCSBOffset.
			rStampsOff := WordRAM1MBankBytes
			rMapOff := alignUpU32(rStampsOff+out.ASICStampsSize, AlignASICStampBytes)
			rTraceOff := alignUpU32(rMapOff+out.ASICMapSize, AlignCDCDMABytes)
			rImgOff := alignUpU32(rTraceOff+out.ASICTraceSize, AlignCDCDMABytes)
			rEnd := rImgOff + out.ASICImageSize
			if rEnd <= WordRAM2MTotalBytes {
				out.ASICStampsOffset = rStampsOff
				out.ASICMapOffset = rMapOff
				out.ASICTraceOffset = rTraceOff
				out.ASICImageOffset = rImgOff
				out.MirroredCSB2MOffset = out.MirroredCSBOffset
			} else {
				out.MirroredCSB2MOffset = (WordRAM2MTotalBytes - csbSize) &^ (AlignCDCDMABytes - 1)
				if cursor2M > out.MirroredCSB2MOffset {
					return out, plan2MOverflowErr(total2M, out.FrameStateSize, out.TileStageSize, asicTotal, csbSize)
				}
			}
		} else {
			out.MirroredCSB2MOffset = (WordRAM2MTotalBytes - csbSize) &^ (AlignCDCDMABytes - 1)
			if cursor2M > out.MirroredCSB2MOffset {
				return out, plan2MOverflowErr(total2M, out.FrameStateSize, out.TileStageSize, asicTotal, csbSize)
			}
		}
	}
	out.Total2MUsedBytes = total2M
	out.Total2MFreeBytes = WordRAM2MTotalBytes - total2M
	return out, nil
}
