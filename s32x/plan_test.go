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

package s32x

import (
	"errors"
	"strings"
	"testing"
)

func TestMemoryPlanResolveValidLayout(t *testing.T) {
	plan := MemoryPlan{
		MasterDataBytes:   1024,
		MasterBSSBytes:    2048,
		MasterStackBytes:  4096,
		SlaveDataBytes:    512,
		SlaveBSSBytes:     1024,
		SlaveStackBytes:   4096,
		FrameStateBytes:   256,
		ExtraMailboxBytes: 128,
		DMARingBytes:      4096,
	}
	res, err := plan.Resolve(200)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}

	// Private sections live in cached SDRAM (0x06000000+) and are disjoint.
	if res.MasterDataAddr != SDRAMCachedBase {
		t.Fatalf("MasterDataAddr = 0x%08X, want 0x%08X", res.MasterDataAddr, SDRAMCachedBase)
	}
	if res.SlaveDataAddr != res.MasterStackTop {
		t.Fatalf("SlaveDataAddr = 0x%08X, want MasterStackTop 0x%08X", res.SlaveDataAddr, res.MasterStackTop)
	}
	// Shared mailboxes and DMA rings live in uncached SDRAM (0x26xxxxxx), 16-byte aligned.
	for _, tc := range []struct {
		name string
		addr uint32
	}{
		{"SharedUncachedBase", res.SharedUncachedBase},
		{"FrameStateAddr", res.FrameStateAddr},
		{"ExtraMailboxAddr", res.ExtraMailboxAddr},
		{"DMARingAddr", res.DMARingAddr},
	} {
		if tc.addr < SDRAMUncachedBase || tc.addr >= SDRAMUncachedBase+SDRAMTotalBytes {
			t.Fatalf("%s = 0x%08X not in uncached SDRAM 0x26xxxxxx", tc.name, tc.addr)
		}
		if (tc.addr & (CacheLineBytes - 1)) != 0 {
			t.Fatalf("%s = 0x%08X is not 16-byte cache-line aligned", tc.name, tc.addr)
		}
	}

	// Physical disjointness between SlaveStackTop (cached) and SharedUncachedBase (uncached).
	slaveEndPhys := res.SlaveStackTop - SDRAMCachedBase
	sharedStartPhys := res.SharedUncachedBase - SDRAMUncachedBase
	if slaveEndPhys > sharedStartPhys {
		t.Fatalf("private SDRAM end 0x%X overlaps shared SDRAM start 0x%X", slaveEndPhys, sharedStartPhys)
	}

	if res.Breakdown.OverrunBytes != 0 {
		t.Fatalf("expected 0 overrun, got %d", res.Breakdown.OverrunBytes)
	}
	if res.Breakdown.TotalUsedBytes+res.Breakdown.FreeBytes != SDRAMTotalBytes {
		t.Fatalf("used(%d) + free(%d) != 256KB(%d)", res.Breakdown.TotalUsedBytes, res.Breakdown.FreeBytes, SDRAMTotalBytes)
	}
}

func TestMemoryPlanRejectsSDRAMOverrunWithBreakdown(t *testing.T) {
	// Exact 256 KB fit succeeds.
	exact := MemoryPlan{
		MasterDataBytes:   64 * 1024,
		MasterBSSBytes:    60 * 1024,
		MasterStackBytes:  4 * 1024,
		SlaveDataBytes:    64 * 1024,
		SlaveBSSBytes:     44 * 1024,
		SlaveStackBytes:   4 * 1024,
		FrameStateBytes:   4 * 1024,
		ExtraMailboxBytes: 4 * 1024,
		DMARingBytes:      8 * 1024,
	}
	if _, err := exact.Resolve(1024); err != nil {
		t.Fatalf("exact 256 KB plan should pass, got: %v", err)
	}

	// Exceeding by 16 bytes fails with ErrSDRAMOverflow and full budget breakdown.
	over := exact
	over.DMARingBytes += 16
	res, err := over.Resolve(1024)
	if !errors.Is(err, ErrSDRAMOverflow) {
		t.Fatalf("expected ErrSDRAMOverflow, got %v", err)
	}
	if res.Breakdown.OverrunBytes != 16 {
		t.Fatalf("Breakdown.OverrunBytes = %d, want 16", res.Breakdown.OverrunBytes)
	}
	msg := err.Error()
	for _, want := range []string{"262160/262144 B", "+16 B over", "master(data=", "slave(data=", "mailboxes=", "dma="} {
		if !strings.Contains(msg, want) {
			t.Fatalf("overflow error %q missing %q", msg, want)
		}
	}

	// Zero-allocation FormatInto works identically for console-style inspection.
	var buf [256]byte
	allocs := testing.AllocsPerRun(50, func() {
		n := res.Breakdown.FormatInto(buf[:])
		if n == 0 {
			t.Fatal("FormatInto wrote 0 bytes")
		}
	})
	if allocs != 0 {
		t.Fatalf("FormatInto allocated %v times, want 0", allocs)
	}
}

func TestMemoryPlanValidationErrors(t *testing.T) {
	if _, err := (MemoryPlan{FrameStateBytes: 32}).Resolve(64); !errors.Is(err, ErrFrameStateTooLarge) {
		t.Fatalf("expected ErrFrameStateTooLarge, got %v", err)
	}
	if _, err := (MemoryPlan{MasterStackBytes: 256}).Resolve(16); !errors.Is(err, ErrStackTooSmall) {
		t.Fatalf("expected ErrStackTooSmall for Master, got %v", err)
	}
	if _, err := (MemoryPlan{SlaveStackBytes: 128}).Resolve(16); !errors.Is(err, ErrStackTooSmall) {
		t.Fatalf("expected ErrStackTooSmall for Slave, got %v", err)
	}
}

func TestMemoryPlan32XCDOverlayBudget(t *testing.T) {
	plan := MemoryPlan{
		ResidentCodeBytes: 48 * 1024,
		OverlayCodeBytes:  32 * 1024,
		MasterDataBytes:   4096,
		MasterBSSBytes:    8192,
		MasterStackBytes:  4096,
		SlaveDataBytes:    2048,
		SlaveBSSBytes:     4096,
		SlaveStackBytes:   4096,
		FrameStateBytes:   256,
		DMARingBytes:      8192,
	}
	res, err := plan.Resolve(128)
	if err != nil {
		t.Fatalf("Resolve 32X CD overlay plan: %v", err)
	}
	if res.OverlayCodeAddr != SDRAMCachedBase+48*1024 {
		t.Fatalf("OverlayCodeAddr = 0x%08X, want 0x%08X", res.OverlayCodeAddr, SDRAMCachedBase+48*1024)
	}
	if (res.OverlayCodeAddr & (CacheLineBytes - 1)) != 0 {
		t.Fatalf("OverlayCodeAddr = 0x%08X is not 16B cache-line aligned", res.OverlayCodeAddr)
	}
	if res.OverlayCodeSize != 32*1024 {
		t.Fatalf("OverlayCodeSize = %d, want 32768", res.OverlayCodeSize)
	}
	if res.MasterDataAddr != res.OverlayCodeAddr+res.OverlayCodeSize {
		t.Fatalf("MasterDataAddr = 0x%08X, want 0x%08X", res.MasterDataAddr, res.OverlayCodeAddr+res.OverlayCodeSize)
	}

	var buf [256]byte
	s := string(buf[:res.Breakdown.FormatInto(buf[:])])
	if !strings.Contains(s, "overlay=32768") {
		t.Fatalf("FormatInto %q missing overlay=32768", s)
	}

	// Exceeding 256 KB via ResidentCodeBytes + OverlayCodeBytes fails fast.
	over := plan
	over.OverlayCodeBytes = 200 * 1024
	if _, err := over.Resolve(128); !errors.Is(err, ErrSDRAMOverflow) {
		t.Fatalf("expected ErrSDRAMOverflow for oversized 32X CD overlay, got %v", err)
	}
}
