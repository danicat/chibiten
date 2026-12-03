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

//go:build !chibiten_md

package chibiten

import (
	"bytes"
	"testing"

	"github.com/danicat/chibiten/internal/hal/md"
)

func TestDMASchedulerBudgetPriorityAndDeferral(t *testing.T) {
	if DefaultNTSCVBlankDMABytes != 7200 {
		t.Fatalf("DefaultNTSCVBlankDMABytes = %d, want 7200", DefaultNTSCVBlankDMABytes)
	}
	if ExtVBlankBytesPerLine != 160 {
		t.Fatalf("ExtVBlankBytesPerLine = %d, want 160", ExtVBlankBytesPerLine)
	}

	var sched DMAScheduler
	sched.Init(0)

	makePattern := func(n int, seed byte) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(int(seed) + i*7)
		}
		return b
	}

	low1 := makePattern(4000, 0x10)
	low2 := makePattern(4000, 0x20)
	crit := makePattern(2000, 0x30)
	mid := makePattern(1000, 0x40)

	sched.Enqueue(1, low1, 0x0000, false)
	sched.Enqueue(1, low2, 0x1000, false)
	sched.Enqueue(0, crit, 0x2000, true) // highPriority=true beats numeric prio
	sched.Enqueue(10, mid, 0x3000, false)

	type flushedOp struct {
		dst uint16
		src []byte
	}
	var gotFrame1 []flushedOp
	flushed1, def1 := sched.DrainFrame(func(src []byte, dstVRAM uint16) {
		cp := make([]byte, len(src))
		copy(cp, src)
		gotFrame1 = append(gotFrame1, flushedOp{dst: dstVRAM, src: cp})
	})

	if flushed1 != 7000 || def1 != 1 {
		t.Fatalf("Frame 1 DrainFrame = (%d, %d), want (7000, 1)", flushed1, def1)
	}
	if len(gotFrame1) != 3 {
		t.Fatalf("Frame 1 flushed %d ops, want 3", len(gotFrame1))
	}
	if gotFrame1[0].dst != 0x2000 || !bytes.Equal(gotFrame1[0].src, crit) {
		t.Fatalf("Frame 1 op 0 mismatch: got dst=0x%04X len=%d", gotFrame1[0].dst, len(gotFrame1[0].src))
	}
	if gotFrame1[1].dst != 0x3000 || !bytes.Equal(gotFrame1[1].src, mid) {
		t.Fatalf("Frame 1 op 1 mismatch: got dst=0x%04X len=%d", gotFrame1[1].dst, len(gotFrame1[1].src))
	}
	if gotFrame1[2].dst != 0x0000 || !bytes.Equal(gotFrame1[2].src, low1) {
		t.Fatalf("Frame 1 op 2 mismatch: got dst=0x%04X len=%d", gotFrame1[2].dst, len(gotFrame1[2].src))
	}

	// Frame 2 drains the deferred low2 intact.
	var gotFrame2 []flushedOp
	flushed2, def2 := sched.DrainFrame(func(src []byte, dstVRAM uint16) {
		cp := make([]byte, len(src))
		copy(cp, src)
		gotFrame2 = append(gotFrame2, flushedOp{dst: dstVRAM, src: cp})
	})
	if flushed2 != 4000 || def2 != 0 {
		t.Fatalf("Frame 2 DrainFrame = (%d, %d), want (4000, 0)", flushed2, def2)
	}
	if len(gotFrame2) != 1 || gotFrame2[0].dst != 0x1000 || !bytes.Equal(gotFrame2[0].src, low2) {
		t.Fatalf("Frame 2 op mismatch: %+v", gotFrame2)
	}

	// Extended VBlank increases budget by 160 bytes per line (10 lines => 8800 bytes).
	sched.SetExtendedVBlank(10)
	extA := makePattern(4400, 0x50)
	extB := makePattern(4400, 0x60)
	sched.Enqueue(1, extA, 0x4000, false)
	sched.Enqueue(1, extB, 0x6000, false)
	flushedExt, defExt := sched.DrainFrame(func(src []byte, dstVRAM uint16) {})
	if flushedExt != 8800 || defExt != 0 {
		t.Fatalf("Extended VBlank DrainFrame = (%d, %d), want (8800, 0)", flushedExt, defExt)
	}

	// Single oversized transfer (> frame budget) chunks cleanly across frames without data loss.
	sched.Init(0)
	big := makePattern(10000, 0x70)
	sched.Enqueue(5, big, 0x2000, false)
	reassembled := make([]byte, 10000)
	f1, d1 := sched.DrainFrame(func(src []byte, dstVRAM uint16) {
		copy(reassembled[dstVRAM-0x2000:], src)
	})
	if f1 != 7200 || d1 != 1 {
		t.Fatalf("Oversized Frame 1 = (%d, %d), want (7200, 1)", f1, d1)
	}
	f2, d2 := sched.DrainFrame(func(src []byte, dstVRAM uint16) {
		copy(reassembled[dstVRAM-0x2000:], src)
	})
	if f2 != 2800 || d2 != 0 {
		t.Fatalf("Oversized Frame 2 = (%d, %d), want (2800, 0)", f2, d2)
	}
	if !bytes.Equal(reassembled, big) {
		t.Fatalf("Oversized reassembled payload corrupted")
	}

	// Fail-fast checks on invalid arguments.
	for _, bad := range []func(){
		func() { sched.Init(65) },
		func() { sched.SetExtendedVBlank(65) },
		func() { sched.Enqueue(0, make([]byte, 32), 0x0001, false) },
		func() { sched.Enqueue(0, make([]byte, 31), 0x0000, false) },
		func() { sched.Enqueue(0, make([]byte, 64), 0xFFE0, false) },
		func() { sched.DrainFrame(nil) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid DMAScheduler call")
				}
			}()
			bad()
		}()
	}
}

func TestDMASchedulerTileSlotEnqueueAndDrain(t *testing.T) {
	var sched DMAScheduler
	sched.Init(0)

	makeTiles := func(count int, seed byte) []byte {
		b := make([]byte, count*int(md.TileBytes))
		for i := range b {
			b[i] = byte(int(seed) + i*5)
		}
		return b
	}

	low := makeTiles(125, 0x10)  // 4000 bytes
	low2 := makeTiles(125, 0x20) // 4000 bytes
	crit := makeTiles(50, 0x30)  // 1600 bytes

	sched.EnqueueTiles(1, low, 10, false)
	sched.EnqueueTiles(1, low2, 200, false)
	sched.EnqueueTiles(0, crit, 500, true)

	type tileOp struct {
		dstTile uint16
		src     []byte
	}
	var frame1 []tileOp
	f1, d1 := sched.DrainFrameTiles(func(src []byte, dstTile uint16) {
		cp := make([]byte, len(src))
		copy(cp, src)
		frame1 = append(frame1, tileOp{dstTile: dstTile, src: cp})
	})
	if f1 != 5600 || d1 != 1 {
		t.Fatalf("Frame 1 DrainFrameTiles = (%d, %d), want (5600, 1)", f1, d1)
	}
	if len(frame1) != 2 || frame1[0].dstTile != 500 || !bytes.Equal(frame1[0].src, crit) ||
		frame1[1].dstTile != 10 || !bytes.Equal(frame1[1].src, low) {
		t.Fatalf("Frame 1 DrainFrameTiles ops mismatch: len=%d", len(frame1))
	}

	var scr Screen
	scr.resetAll()
	f2, d2 := sched.DrainToScreen(&scr)
	if f2 != 4000 || d2 != 0 {
		t.Fatalf("Frame 2 DrainToScreen = (%d, %d), want (4000, 0)", f2, d2)
	}
	if scr.PendingDMABytes() != 4000 {
		t.Fatalf("PendingDMABytes = %d, want 4000", scr.PendingDMABytes())
	}

	// Oversized tile transfer (> 7200 B = 225 tiles) chunks cleanly on 32-byte tile boundaries.
	sched.Init(0)
	big := makeTiles(300, 0x70) // 9600 bytes
	sched.EnqueueTiles(5, big, 100, false)
	reassembled := make([]byte, len(big))
	b1, rem1 := sched.DrainFrameTiles(func(src []byte, dstTile uint16) {
		if len(src)%int(md.TileBytes) != 0 {
			t.Fatalf("chunk len %d not tile-aligned", len(src))
		}
		copy(reassembled[(dstTile-100)*md.TileBytes:], src)
	})
	if b1 != 7200 || rem1 != 1 {
		t.Fatalf("Oversized tile Frame 1 = (%d, %d), want (7200, 1)", b1, rem1)
	}
	b2, rem2 := sched.DrainFrameTiles(func(src []byte, dstTile uint16) {
		copy(reassembled[(dstTile-100)*md.TileBytes:], src)
	})
	if b2 != 2400 || rem2 != 0 {
		t.Fatalf("Oversized tile Frame 2 = (%d, %d), want (2400, 0)", b2, rem2)
	}
	if !bytes.Equal(reassembled, big) {
		t.Fatalf("Oversized tile reassembled payload corrupted")
	}

	// Fail-fast checks on invalid tile-slot arguments.
	for _, bad := range []func(){
		func() { sched.EnqueueTiles(0, make([]byte, 32), 0, false) },
		func() { sched.EnqueueTiles(0, make([]byte, 30), 1, false) },
		func() { sched.EnqueueTiles(0, make([]byte, 64), md.MaxVRAMTiles-1, false) },
		func() { sched.DrainFrameTiles(nil) },
		func() { sched.DrainToScreen(nil) },
		func() {
			sched.Init(0)
			sched.Enqueue(0, make([]byte, 32), 0x0010, false)
			sched.DrainFrameTiles(func(src []byte, dstTile uint16) {})
		},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid tile DMAScheduler call")
				}
			}()
			bad()
		}()
	}
}
