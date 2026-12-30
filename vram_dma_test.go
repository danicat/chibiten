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
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/hal/md"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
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

func TestDMABudgetNoStarvationWhenRemBudgetLessThanJobLeqCap(t *testing.T) {
	t.Setenv("CHIBITEN_UNRESTRICTED", "")
	ResetUnrestrictedDesktop()
	t.Cleanup(ResetUnrestrictedDesktop)

	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	t.Cleanup(func() { attachDesktopVDP(nil) })

	var s Screen
	s.resetAll()

	// Create 640 B of SAT overhead so remBudget = 7200 - 640 = 6560 < 7200 == capBytes.
	for slot := uint8(0); slot < 80; slot++ {
		s.SetSprite(slot, int16(slot), 10, 1, 1, 1, 0, false, false, false)
	}
	// Queue a 7200-byte (225 tiles) transfer: remBudget (6560) < bytes (7200) <= capBytes (7200).
	// Previously this livelocked forever flushing 0 bytes/frame!
	payload := bytes.Repeat([]byte{0x5A}, DefaultNTSCVBlankDMABytes)
	s.QueueTileBytesDMA(1, payload)

	flushScreen(&s)

	if s.LastFrameDMABytes() != DefaultNTSCVBlankDMABytes {
		t.Fatalf("head 7200 B job starved: LastFrameDMABytes = %d, want %d", s.LastFrameDMABytes(), DefaultNTSCVBlankDMABytes)
	}
	if s.PendingDMABytes() != 0 {
		t.Fatalf("head 7200 B job left %d pending bytes, want 0", s.PendingDMABytes())
	}
	if vdp.VRAM[32] != 0x5A || vdp.VRAM[32+DefaultNTSCVBlankDMABytes-1] != 0x5A {
		t.Fatalf("7200 B payload did not land intact in VRAM")
	}

	// Same check for QueueTileDMA (string source) with explicit SetDMABudget(4096) and SAT overhead.
	s.resetAll()
	vdp.Reset()
	s.SetDMABudget(4096)
	for slot := uint8(0); slot < 80; slot++ {
		s.SetSprite(slot, int16(slot), 10, 1, 1, 1, 0, false, false, false)
	}
	strPayload := strings.Repeat("\x3C", 4096)
	s.QueueTileDMA(1, strPayload, 0, 128) // 4096 B: remBudget (3456) < bytes (4096) <= capBytes (4096)
	flushScreen(&s)
	if s.LastFrameDMABytes() != 4096 || s.PendingDMABytes() != 0 {
		t.Fatalf("string DMA head job starved: last=%d pending=%d, want 4096 and 0", s.LastFrameDMABytes(), s.PendingDMABytes())
	}
}

func TestDMASchedulerDrainToScreenRespectsOverheadAndBudget(t *testing.T) {
	t.Setenv("CHIBITEN_UNRESTRICTED", "")
	ResetUnrestrictedDesktop()
	t.Cleanup(ResetUnrestrictedDesktop)

	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	t.Cleanup(func() { attachDesktopVDP(nil) })

	var s Screen
	s.resetAll()

	var sched DMAScheduler
	sched.Init(0)
	big := make([]byte, 300*int(md.TileBytes)) // 9600 B
	for i := range big {
		big[i] = byte(i*13 + 7)
	}
	sched.EnqueueTiles(5, big, 10, false)

	// Stage 80 sprites (640 B SAT overhead) + full CRAM (128 B) + scroll (8 B) on every frame.
	frames := 0
	for {
		s.beginFrame()
		for slot := uint8(0); slot < 80; slot++ {
			s.SetSprite(slot, int16(slot), 16, 1, 1, 1, 0, false, false, false)
		}
		s.SetPaletteColor(0, 1, 7, 0, 0)
		s.SetScroll(PlaneA, int16(frames), 0)
		_, deferred := sched.DrainToScreen(&s)
		flushScreen(&s)
		frames++
		if deferred == 0 && s.PendingDMABytes() == 0 {
			break
		}
		if frames > 5 {
			t.Fatalf("DrainToScreen failed to finish within 5 frames (deferred=%d pending=%d)", deferred, s.PendingDMABytes())
		}
	}
	if s.VBlankSpillCount() != 0 {
		t.Fatalf("DrainToScreen triggered %d VBlank spills, want 0", s.VBlankSpillCount())
	}
	got := vdp.VRAM[10*int(md.TileBytes) : 10*int(md.TileBytes)+len(big)]
	if !bytes.Equal(got, big) {
		t.Fatalf("VRAM tile bytes corrupted after multi-frame DrainToScreen")
	}
}

func TestFlushDMALayoutPendingOverflowAndBulkAccounting(t *testing.T) {
	vdp := ebitenhost.NewVDPRenderer()
	attachDesktopVDP(vdp)
	t.Cleanup(func() { attachDesktopVDP(nil) })

	var s Screen
	s.resetAll()

	// P1-V10a: FlushDMA must flush displayModeDirty, planeSizeDirty, and vramLayoutDirty atomically
	// before executing DMA (previously panicked or used stale H40/64x32 layout).
	s.ConfigureMode(Mode256x224, PlaneSize64x64)
	tileStr := strings.Repeat("\x77", 32)
	s.QueueTileDMA(1700, tileStr, 0, 1)
	s.FlushDMA()

	if !vdp.H32Mode || vdp.PlaneWidth != 64 || vdp.PlaneHeight != 64 {
		t.Fatalf("FlushDMA did not flush mode/planeSize: H32=%v dims=%dx%d, want true 64x64",
			vdp.H32Mode, vdp.PlaneWidth, vdp.PlaneHeight)
	}
	if vdp.VRAM[1700*32] != 0x77 {
		t.Fatalf("FlushDMA did not upload tile 1700: got 0x%02X, want 0x77", vdp.VRAM[1700*32])
	}

	// P1-V10b: PendingDMABytes and FlushDMA must include desktopOverflowDMAs (>48 queued ops).
	s.resetAll()
	vdp.Reset()
	for i := uint16(0); i < 60; i++ {
		s.QueueTileDMA(1+i, tileStr, 0, 1)
	}
	if got := s.PendingDMABytes(); got != 60*32 {
		t.Fatalf("PendingDMABytes with overflow = %d, want %d", got, 60*32)
	}
	s.FlushDMA()
	if got := s.PendingDMABytes(); got != 0 {
		t.Fatalf("PendingDMABytes after FlushDMA = %d, want 0", got)
	}
	if vdp.VRAM[1*32] != 0x77 || vdp.VRAM[60*32] != 0x77 {
		t.Fatalf("FlushDMA did not drain overflowed tile entries into VRAM")
	}

	// Exact overflow boundary (48 entries moved to desktopOverflowDMAs, then queue emptied):
	// simulate desktopOverflowDMAs populated while s.dmaQueueLen == 0.
	s.resetAll()
	vdp.Reset()
	for i := uint16(0); i < 48; i++ {
		s.QueueTileDMA(1+i, tileStr, 0, 1)
	}
	flushDMAOverflow(&s)
	if s.dmaQueueLen != 0 || s.PendingDMABytes() != 48*32 {
		t.Fatalf("exact overflow boundary PendingDMABytes = %d (qlen=%d), want %d",
			s.PendingDMABytes(), s.dmaQueueLen, 48*32)
	}
	s.FlushDMA()
	if s.PendingDMABytes() != 0 || vdp.VRAM[48*32] != 0x77 {
		t.Fatalf("FlushDMA missed desktopOverflowDMAs when static dmaQueueLen == 0")
	}

	// P1-V10c: LastFrameDMABytes counts LoadTilesBulk.
	s.resetAll()
	vdp.Reset()
	s.LoadTilesBulk(1, strings.Repeat("\x22", 4*32))
	flushScreen(&s)
	if got := s.LastFrameDMABytes(); got != 4*32 {
		t.Fatalf("LastFrameDMABytes after LoadTilesBulk = %d, want %d", got, 4*32)
	}
}

func TestQueueTileDMA32IntegerOverflow(t *testing.T) {
	var s Screen
	s.resetAll()

	assertPanic := func(name, wantMsg string, fn func()) {
		t.Helper()
		defer func() {
			r := recover()
			if r == nil {
				t.Fatalf("%s: expected panic %q, got none", name, wantMsg)
			}
			if msg, ok := r.(string); !ok || msg != wantMsg {
				t.Fatalf("%s: panic = %v, want %q", name, r, wantMsg)
			}
		}()
		fn()
	}

	const truncMsg = "chibiten: QueueTileDMA source string truncated"

	// 1. Exploit input trace: byteOff = 0xFFFFFFE0, tileCount = 1 overflows uint32 arithmetic
	assertPanic("offset overflow wraparound to 0", truncMsg, func() {
		s.QueueTileDMA32(1, "A", 0xFFFFFFE0, 1)
	})

	// 2. Max uint32 offset with 1 tile
	assertPanic("max uint32 offset", truncMsg, func() {
		s.QueueTileDMA32(1, "A", 0xFFFFFFFF, 1)
	})

	// 3. Normal truncated source string
	assertPanic("truncated source", truncMsg, func() {
		s.QueueTileDMA32(1, strings.Repeat("A", 31), 0, 1)
	})

	// 4. Legitimate call: exact length at offset 0
	s.resetAll()
	s.QueueTileDMA32(1, strings.Repeat("A", 32), 0, 1)
	if s.dmaQueueLen != 1 {
		t.Fatalf("expected 1 queued DMA entry, got %d", s.dmaQueueLen)
	}

	// 5. Legitimate call: large valid offset (>64 KB)
	s.resetAll()
	payload := strings.Repeat("B", 65536+32)
	s.QueueTileDMA32(2, payload, 65536, 1)
	if s.dmaQueueLen != 1 {
		t.Fatalf("expected 1 queued DMA entry, got %d", s.dmaQueueLen)
	}
}
