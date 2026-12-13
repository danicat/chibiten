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

package directcolor

// YM7101 H40 DRAM refresh-slot timing geometry:
//
// Across the 320 active H40 pixels (160 two-pixel external slots, 20 groups of 8 slots),
// the YM7101 follows the repeating slot cadence:
//
//	((A ~ aa B S bb) x 3, A r aa B S bb) x 5
//
// When Display is turned off during continuous 68K-to-CRAM DMA, every non-refresh active
// slot transfers one 16-bit RGB333 word into CRAM[0], while the 5 internal DRAM refresh
// slots (`r`, spaced every 32 slots / 64 H40 pixels at logical columns 25, 57, 89, 121,
// and 153) stall the DMA stream for one slot. During a refresh stall, CRAM[0] retains the
// preceding word for two additional H40 pixels (4px wide total), shifting all subsequent
// uncompensated DMA words right by +1 column per refresh slot.
//
// As a result, 155 distinct DMA words drive the 160 active columns of each scanline, and
// columns 155..159 of a 160-word stride fall past the right active edge. CompensateScanline
// drops the 5 refresh-slot samples so every remaining column lands at its exact logical X
// position on real YM7101 silicon and cycle-accurate emulators (BlastEm / jgenesis).
const (
	// ActiveDMAWordsPerLine is the count of unique CRAM DMA words displayed across
	// the 160 active H40 slots of one scanline (Width - RefreshSlotCount = 155).
	ActiveDMAWordsPerLine = Width - RefreshSlotCount

	// RefreshSlotCount is the number of YM7101 H40 DRAM refresh stalls per active scanline.
	RefreshSlotCount = 5

	// Active-scanline column indices (0..159) where YM7101 DRAM refresh slots stall CRAM DMA.
	RefreshSlot0 uint8 = 25
	RefreshSlot1 uint8 = 57
	RefreshSlot2 uint8 = 89
	RefreshSlot3 uint8 = 121
	RefreshSlot4 uint8 = 153
)

// IsRefreshSlot reports whether logical column logicalX (0..159) coincides with a
// YM7101 H40 DRAM refresh slot during continuous CRAM DMA.
func IsRefreshSlot(logicalX uint8) bool {
	return logicalX == RefreshSlot0 ||
		logicalX == RefreshSlot1 ||
		logicalX == RefreshSlot2 ||
		logicalX == RefreshSlot3 ||
		logicalX == RefreshSlot4
}

// MapX maps a logical active-display column logicalX (0..159) to the DMA word index
// (0..154) that YM7101 hardware outputs at that column during continuous H40 CRAM DMA.
//
// At the 5 refresh slots (25, 57, 89, 121, 153), hardware stalls DMA and repeats the
// preceding word, so MapX(r) == MapX(r-1). Inputs >= Width clamp to Width-1 (154).
func MapX(logicalX uint8) uint8 {
	if logicalX >= Width {
		logicalX = Width - 1
	}
	var shift uint8
	if logicalX >= RefreshSlot0 {
		shift++
	}
	if logicalX >= RefreshSlot1 {
		shift++
	}
	if logicalX >= RefreshSlot2 {
		shift++
	}
	if logicalX >= RefreshSlot3 {
		shift++
	}
	if logicalX >= RefreshSlot4 {
		shift++
	}
	return logicalX - shift
}

// CompensateScanline remaps a 160-pixel logical RGB333 scanline from src into DMA word
// order in dst so that when YM7101 inserts its 5 H40 DRAM refresh stalls, every
// non-refresh column x displays src[x] at its exact undistorted screen position
// (dst[MapX(x)] == src[x] & 0x0EEE).
//
// The 5 trailing slots dst[155..159] (outside active display) are zeroed.
// dst and src may alias (in-place compaction is safe because output index <= input index).
func CompensateScanline(dst, src *[Width]uint16) {
	if dst == nil || src == nil {
		panic("directcolor: CompensateScanline nil scanline pointer")
	}
	out := 0
	for x := 0; x < Width; x++ {
		if IsRefreshSlot(uint8(x)) {
			continue
		}
		dst[out] = src[x] & 0x0EEE
		out++
	}
	for ; out < Width; out++ {
		dst[out] = 0
	}
}
