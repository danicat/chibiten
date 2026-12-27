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

package directcolor

import (
	"errors"
	"testing"
)

func TestAdjustWordRAMDMASCDShiftAndEndGuard(t *testing.T) {
	// Normal Word RAM transfer at $200000 shifts +2 B and preserves full word count.
	addr, words, err := adjustWordRAMDMASCD(WordRAMBase, StrideWords*16)
	if err != nil {
		t.Fatalf("normal Word RAM transfer unexpected error: %v", err)
	}
	if addr != WordRAMBase+2 || words != StrideWords*16 {
		t.Fatalf("normal Word RAM = (0x%06X, %d), want (0x%06X, %d)", addr, words, WordRAMBase+2, StrideWords*16)
	}

	// Exact end-of-2M Word RAM surface ($200000 + 256 KB - SurfaceBytes(16)):
	// +2 B shift must clamp word count by 1 so DMA never over-reads past $240000.
	maxOff2M := WordRAM2MSize - SurfaceBytes(16)
	endSurfAddr := WordRAMBase + maxOff2M
	addr, words, err = adjustWordRAMDMASCD(endSurfAddr, StrideWords*16)
	if err != nil {
		t.Fatalf("end-of-2M Word RAM surface unexpected error: %v", err)
	}
	if addr != endSurfAddr+2 || words != StrideWords*16-1 {
		t.Fatalf("end-of-2M Word RAM = (0x%06X, %d), want (0x%06X, %d)", addr, words, endSurfAddr+2, StrideWords*16-1)
	}
	if addr+uint32(words)*2 > WordRAMBase+WordRAM2MSize {
		t.Fatalf("adjusted end 0x%06X exceeds 2M Word RAM end 0x%06X", addr+uint32(words)*2, WordRAMBase+WordRAM2MSize)
	}

	// Transfer that overflows past $240000 must fail fast with ErrInvalidAddress.
	if _, _, err := adjustWordRAMDMASCD(endSurfAddr+2, StrideWords*16); !errors.Is(err, ErrInvalidAddress) {
		t.Fatalf("Word RAM overflow got err=%v, want ErrInvalidAddress", err)
	}

	// Non-Word RAM addresses (ROM below $200000, bus >= $240000, WRAM $FF0000) are untouched.
	for _, src := range []uint32{0x001000, 0x1FFFFE, 0x240000, 0xFF0000} {
		gotAddr, gotWords, err := adjustWordRAMDMASCD(src, StrideWords)
		if err != nil || gotAddr != src || gotWords != StrideWords {
			t.Fatalf("non-Word RAM 0x%06X got (0x%06X, %d, %v), want unchanged", src, gotAddr, gotWords, err)
		}
	}
}
