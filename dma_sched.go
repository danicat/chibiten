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

package chibiten

import "github.com/danicat/chibiten/internal/hal/md"

const (
	// DefaultNTSCVBlankDMABytes is the NTSC 60 Hz active VBlank 68000-to-VRAM DMA byte budget.
	DefaultNTSCVBlankDMABytes = 7200

	// ExtVBlankBytesPerLine is the additional DMA byte budget gained per early display-off scanline.
	ExtVBlankBytesPerLine = 160

	maxDMAJobs          = 128
	maxExtVBlankDMALine = 64
)

type dmaJob struct {
	src          []byte
	dstVRAM      uint16
	prio         uint8
	highPriority bool
	seq          uint32
}

// DMAScheduler schedules VDP DMA transfers against the per-frame NTSC VBlank byte budget,
// prioritizing critical and high-priority items and deferring excess transfers without loss.
type DMAScheduler struct {
	extVBlankLines uint8
	count          uint16
	nextSeq        uint32
	jobs           [maxDMAJobs]dmaJob
}

// Init resets the scheduler and configures extVBlankLines (0..64) extra VBlank scanlines.
func (d *DMAScheduler) Init(extVBlankLines uint8) {
	if extVBlankLines > maxExtVBlankDMALine {
		panic("chibiten: DMAScheduler extended VBlank lines must be <= 64")
	}
	d.extVBlankLines = extVBlankLines
	d.count = 0
	d.nextSeq = 0
	d.jobs = [maxDMAJobs]dmaJob{}
}

// SetExtendedVBlank updates the extended VBlank scanline count (0..64) for subsequent frames.
func (d *DMAScheduler) SetExtendedVBlank(lines uint8) {
	if lines > maxExtVBlankDMALine {
		panic("chibiten: DMAScheduler extended VBlank lines must be <= 64")
	}
	d.extVBlankLines = lines
}

func (d *DMAScheduler) frameBudget() uint32 {
	return DefaultNTSCVBlankDMABytes + uint32(d.extVBlankLines)*ExtVBlankBytesPerLine
}

// Enqueue schedules a DMA transfer from src to dstVRAM with numeric prio and highPriority flag.
func (d *DMAScheduler) Enqueue(prio uint8, src []byte, dstVRAM uint16, highPriority bool) {
	n := len(src)
	if n == 0 {
		return
	}
	if (dstVRAM & 1) != 0 {
		panic("chibiten: DMAScheduler dstVRAM must be even")
	}
	if (n & 1) != 0 {
		panic("chibiten: DMAScheduler src byte length must be even")
	}
	if uint32(dstVRAM)+uint32(n) > md.VRAMSize {
		panic("chibiten: DMAScheduler transfer exceeds 64 KB VRAM bounds")
	}
	if d.count >= maxDMAJobs {
		panic("chibiten: DMAScheduler queue overflow")
	}
	d.jobs[d.count] = dmaJob{
		src:          src,
		dstVRAM:      dstVRAM,
		prio:         prio,
		highPriority: highPriority,
		seq:          d.nextSeq,
	}
	d.nextSeq++
	d.count++
}

// EnqueueTiles schedules a tile-aligned DMA transfer of packed 8x8 4bpp tiles from src
// into VRAM starting at tile slot dstTile (tile 0 is locked blank).
func (d *DMAScheduler) EnqueueTiles(prio uint8, src []byte, dstTile uint16, highPriority bool) {
	n := len(src)
	if n == 0 {
		return
	}
	if (n % int(md.TileBytes)) != 0 {
		panic("chibiten: DMAScheduler EnqueueTiles src byte length must be a multiple of 32")
	}
	tileCount := uint32(n) / uint32(md.TileBytes)
	if dstTile == 0 || uint32(dstTile)+tileCount > uint32(md.MaxVRAMTiles) {
		panic("chibiten: DMAScheduler EnqueueTiles destination tiles out of VRAM bounds")
	}
	d.Enqueue(prio, src, dstTile*md.TileBytes, highPriority)
}

func dmaJobHigherPriority(a, b *dmaJob) bool {
	if a.highPriority != b.highPriority {
		return a.highPriority
	}
	if a.prio != b.prio {
		return a.prio > b.prio
	}
	return a.seq < b.seq
}

func (d *DMAScheduler) sortJobs() int {
	n := int(d.count)
	for i := 1; i < n; i++ {
		key := d.jobs[i]
		j := i
		for j > 0 && dmaJobHigherPriority(&key, &d.jobs[j-1]) {
			d.jobs[j] = d.jobs[j-1]
			j--
		}
		d.jobs[j] = key
	}
	return n
}

func (d *DMAScheduler) compactJobs(n, consumed int) int {
	remCount := n - consumed
	for i := 0; i < remCount; i++ {
		d.jobs[i] = d.jobs[consumed+i]
	}
	for i := remCount; i < n; i++ {
		d.jobs[i] = dmaJob{}
	}
	d.count = uint16(remCount)
	return remCount
}

// drain executes the shared priority-sort, alignment check, budget-capped drain,
// partial-split, and compaction loop without closure allocations in the Screen path.
func (d *DMAScheduler) drain(tileAligned bool, fn func(src []byte, dst uint16), scr *Screen) (bytesFlushed uint32, deferred int) {
	n := d.sortJobs()
	if n == 0 {
		return 0, 0
	}

	budget := d.frameBudget()
	if scr != nil && !scr.displayBlanked {
		screenCap := uint32(DefaultNTSCVBlankDMABytes) + uint32(scr.extVBlankLines)*uint32(ExtVBlankBytesPerLine)
		if scr.dmaBudgetBytes > 0 && uint32(scr.dmaBudgetBytes) < screenCap {
			screenCap = uint32(scr.dmaBudgetBytes)
		}
		if screenCap < budget {
			budget = screenCap
		}
		used := estimateVBlankOverheadPlatform(scr) + scr.PendingDMABytes()
		if used >= budget {
			return 0, n
		}
		budget -= used
	}
	alignMask := uint32(1)
	minChunk := uint32(2)
	if tileAligned {
		alignMask = uint32(md.TileBytes) - 1
		minChunk = uint32(md.TileBytes)
	}

	consumed := 0
	for i := 0; i < n; i++ {
		job := &d.jobs[i]
		size := uint32(len(job.src))
		if tileAligned && ((job.dstVRAM&(md.TileBytes-1)) != 0 || (size%uint32(md.TileBytes)) != 0) {
			panic("chibiten: DMAScheduler requires 32-byte tile-aligned jobs")
		}
		dst := job.dstVRAM
		if tileAligned {
			dst /= md.TileBytes
		}
		if bytesFlushed+size <= budget {
			if scr != nil {
				scr.QueueTileBytesDMA(dst, job.src)
			} else {
				fn(job.src, dst)
			}
			bytesFlushed += size
			consumed++
			continue
		}
		if size > budget && bytesFlushed < budget {
			rem := (budget - bytesFlushed) &^ alignMask
			if rem >= minChunk {
				if scr != nil {
					scr.QueueTileBytesDMA(dst, job.src[:rem])
				} else {
					fn(job.src[:rem], dst)
				}
				job.src = job.src[rem:]
				job.dstVRAM += uint16(rem)
				bytesFlushed += rem
			}
		}
		break
	}

	return bytesFlushed, d.compactJobs(n, consumed)
}

// DrainFrame flushes prioritized DMA transfers via fn within the active VBlank byte budget
// and retains any remaining transfers in priority order for subsequent frames.
func (d *DMAScheduler) DrainFrame(fn func(src []byte, dstVRAM uint16)) (bytesFlushed uint32, deferred int) {
	if fn == nil {
		panic("chibiten: DMAScheduler DrainFrame callback must not be nil")
	}
	return d.drain(false, fn, nil)
}

// DrainFrameTiles flushes prioritized tile-aligned DMA transfers via fn using tile slot indices
// within the active VBlank byte budget, retaining deferred transfers for subsequent frames.
func (d *DMAScheduler) DrainFrameTiles(fn func(src []byte, dstTile uint16)) (bytesFlushed uint32, deferred int) {
	if fn == nil {
		panic("chibiten: DMAScheduler DrainFrameTiles callback must not be nil")
	}
	return d.drain(true, fn, nil)
}

// DrainToScreen flushes prioritized tile-aligned DMA transfers directly into s.QueueTileBytesDMA
// without closure allocations (Strict Hardware Go compatible).
func (d *DMAScheduler) DrainToScreen(s *Screen) (bytesFlushed uint32, deferred int) {
	if s == nil {
		panic("chibiten: DMAScheduler DrainToScreen screen must not be nil")
	}
	return d.drain(true, nil, s)
}
