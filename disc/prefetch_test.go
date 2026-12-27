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

package disc

import (
	"errors"
	"fmt"
	"testing"
	"testing/fstest"

	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
)

func TestPrefetcherQueueAndOpenPack(t *testing.T) {
	pakBytes, err := BuildPack([]PackInput{
		{Name: "ALPHA", Data: []byte{1, 2, 3, 4}},
		{Name: "BETA", Data: []byte{9, 8, 7, 6, 5}},
	})
	if err != nil {
		t.Fatalf("BuildPack: %v", err)
	}
	SetFS(fstest.MapFS{
		"STAGE2.PAK": &fstest.MapFile{Data: pakBytes},
	})
	defer SetFS(nil)

	var pf Prefetcher
	if err := pf.Queue("STAGE2.PAK"); err != nil {
		t.Fatalf("Queue: %v", err)
	}
	if err := pf.Queue("STAGE2.PAK"); err != nil {
		t.Fatalf("duplicate Queue should succeed: %v", err)
	}
	pf.Step()
	if !pf.Ready("STAGE2.PAK") {
		t.Fatal("expected STAGE2.PAK ready")
	}

	pack, ok := pf.OpenPack("STAGE2.PAK")
	if !ok {
		t.Fatal("OpenPack failed")
	}
	alpha, ok := pack.Lookup("ALPHA")
	if !ok || len(alpha) != 4 || alpha[0] != 1 || alpha[3] != 4 {
		t.Fatalf("unexpected ALPHA entry: ok=%v len=%d", ok, len(alpha))
	}
	beta, ok := pack.Lookup("BETA")
	if !ok || len(beta) != 5 || beta[0] != 9 || beta[4] != 5 {
		t.Fatalf("unexpected BETA entry: ok=%v len=%d", ok, len(beta))
	}
}

func TestPrefetcherEightSlotsResidentAndTakeAtBounds(t *testing.T) {
	// Verify disjoint 2M Word RAM windows with zero overlap into _BURAM staging.
	buramLimit := halmcd.WordRAM2MSize - halmcd.BackupRAMSize
	arenaEnd := DefaultStageArenaOffset + DefaultStageArenaCapacity
	stageEnd := PrefetchStageOffset + PrefetchStageCapacity
	resEnd := PrefetchResidentOffset + PrefetchResidentCapacity
	if DefaultStageArenaCapacity == 0 || PrefetchStageCapacity == 0 || PrefetchResidentCapacity == 0 {
		t.Fatal("Word RAM staging capacities must be non-zero")
	}
	if arenaEnd > PrefetchStageOffset || stageEnd > PrefetchResidentOffset || resEnd > buramLimit {
		t.Fatalf("Word RAM windows overlap or intrude into _BURAM (limit=0x%X): arena=[0x%X..0x%X) stage=[0x%X..0x%X) res=[0x%X..0x%X)",
			buramLimit, DefaultStageArenaOffset, arenaEnd, PrefetchStageOffset, stageEnd, PrefetchResidentOffset, resEnd)
	}

	pakBytes, err := BuildPack([]PackInput{
		{Name: "TILE", Data: []byte{0xDE, 0xAD, 0xBE, 0xEF}},
	})
	if err != nil {
		t.Fatalf("BuildPack: %v", err)
	}

	fsys := fstest.MapFS{
		"ACT2.PAK":    &fstest.MapFile{Data: pakBytes},
		"MUS_S2.CSB":  &fstest.MapFile{Data: make([]byte, PrefetchResidentCapacity)}, // exact 24 KB max
		"TOO_BIG.CSB": &fstest.MapFile{Data: make([]byte, PrefetchResidentCapacity+1)},
	}
	for i := 0; i < 7; i++ {
		fsys[fmt.Sprintf("SLOT%d.BIN", i)] = &fstest.MapFile{Data: []byte{byte(i + 1), byte(i + 2)}}
	}
	SetFS(fsys)
	defer SetFS(nil)

	var pf Prefetcher
	// Queue 8 distinct files (full MaxPrefetchSlots).
	names := []string{"ACT2.PAK", "MUS_S2.CSB", "TOO_BIG.CSB", "SLOT0.BIN", "SLOT1.BIN", "SLOT2.BIN", "SLOT3.BIN", "SLOT4.BIN"}
	for _, n := range names {
		if err := pf.Queue(n); err != nil {
			t.Fatalf("Queue(%q): %v", n, err)
		}
	}
	// 9th distinct file must fail fast with ErrArenaFull.
	if err := pf.Queue("SLOT5.BIN"); !errors.Is(err, ErrArenaFull) {
		t.Fatalf("9th Queue got %v, want ErrArenaFull", err)
	}

	// TakeResident stages <= 24 KB music bank and survives OpenPack.
	mus, ok := pf.TakeResident("MUS_S2.CSB")
	if !ok || uint32(len(mus)) != PrefetchResidentCapacity {
		t.Fatalf("TakeResident(MUS_S2.CSB) = (len=%d, ok=%v), want (%d, true)", len(mus), ok, PrefetchResidentCapacity)
	}
	if _, ok := pf.TakeResident("TOO_BIG.CSB"); ok {
		t.Fatal("expected TakeResident(>24KB) to fail fast")
	}

	pack, ok := pf.OpenPack("ACT2.PAK")
	if !ok {
		t.Fatal("OpenPack(ACT2.PAK) failed")
	}
	if tile, ok := pack.Lookup("TILE"); !ok || len(tile) != 4 || tile[0] != 0xDE {
		t.Fatalf("unexpected TILE entry: ok=%v len=%d", ok, len(tile))
	}
	// Music bank string remains intact.
	if uint32(len(mus)) != PrefetchResidentCapacity {
		t.Fatalf("music view corrupted after OpenPack")
	}

	// TakeAt succeeds within 256 KB Word RAM and fails fast out of bounds.
	at, ok := pf.TakeAt("TOO_BIG.CSB", PrefetchStageOffset)
	if !ok || uint32(len(at)) != PrefetchResidentCapacity+1 {
		t.Fatalf("TakeAt(TOO_BIG.CSB, 0x30000) = (len=%d, ok=%v)", len(at), ok)
	}
	if _, ok := pf.TakeAt("TOO_BIG.CSB", 0x3F000); ok {
		t.Fatal("expected TakeAt overflowing 256 KB Word RAM to fail fast")
	}
}

func TestPrefetcherSingleLaserAccessOnQueueNotTake(t *testing.T) {
	// Regression P1-A5: Desktop Prefetcher must trigger disc access on Queue (streaming
	// into RAM), and NEVER trigger disc access on Take / TakeResident (already in RAM),
	// matching real Sega CD single-laser hardware.
	t.Cleanup(func() {
		SetOnAccess(nil)
		SetFS(nil)
	})
	fsys := fstest.MapFS{
		"STAGE1.BIN": &fstest.MapFile{Data: []byte("PREFETCH-BYTES")},
	}
	SetFS(fsys)

	accesses := 0
	SetOnAccess(func() { accesses++ })

	var pf Prefetcher
	if err := pf.Queue("STAGE1.BIN"); err != nil {
		t.Fatalf("Queue(STAGE1.BIN): %v", err)
	}
	if accesses != 1 {
		t.Fatalf("disc accesses after Queue = %d, want 1", accesses)
	}

	got, ok := pf.Take("STAGE1.BIN")
	if !ok || got != "PREFETCH-BYTES" {
		t.Fatalf("Take(STAGE1.BIN) = (%q, %v), want (\"PREFETCH-BYTES\", true)", got, ok)
	}
	if accesses != 1 {
		t.Fatalf("Take triggered disc access: count = %d, want 1", accesses)
	}

	gotRes, ok := pf.TakeResident("STAGE1.BIN")
	if !ok || gotRes != "PREFETCH-BYTES" {
		t.Fatalf("TakeResident(STAGE1.BIN) = (%q, %v)", gotRes, ok)
	}
	if accesses != 1 {
		t.Fatalf("TakeResident triggered disc access: count = %d, want 1", accesses)
	}
}
