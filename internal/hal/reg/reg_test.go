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

package reg

import "testing"

func TestRegFailFastWithoutBus(t *testing.T) {
	prev := SetTestBus(nil)
	defer SetTestBus(prev)

	calls := []struct {
		name string
		fn   func()
	}{
		{"Read8", func() { _ = Read8(0xA10001) }},
		{"Write8", func() { Write8(0xC00011, 0x9F) }},
		{"Read16", func() { _ = Read16(0xC00004) }},
		{"Write16", func() { Write16(0xC00004, 0x8F02) }},
		{"Read32", func() { _ = Read32(0xC00000) }},
		{"Write32", func() { Write32(0xC00004, 0x40000003) }},
		{"Nop", Nop},
		{"DisableInterrupts", DisableInterrupts},
		{"EnableInterrupts", EnableInterrupts},
		{"WaitVBlank", WaitVBlank},
	}

	for _, c := range calls {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("%s did not panic without test bus", c.name)
				}
			}()
			c.fn()
		}()
	}
}

func TestStringDataAddr(t *testing.T) {
	if got := StringDataAddr(""); got != 0 {
		t.Fatalf("StringDataAddr(\"\") = 0x%X, want 0", got)
	}
	s := "CHIBITEN_DMA_TEST"
	base := StringDataAddr(s)
	if base == 0 {
		t.Fatalf("StringDataAddr returned 0 for non-empty string")
	}
	sub := StringDataAddr(s[4:])
	if sub-base != 4 {
		t.Fatalf("StringDataAddr(s[4:]) - StringDataAddr(s) = %d, want 4", sub-base)
	}
}

func TestBytesDataAddr(t *testing.T) {
	if got := BytesDataAddr(nil); got != 0 {
		t.Fatalf("BytesDataAddr(nil) = 0x%X, want 0", got)
	}
	if got := BytesDataAddr([]byte{}); got != 0 {
		t.Fatalf("BytesDataAddr([]byte{}) = 0x%X, want 0", got)
	}
	b := []byte("CHIBITEN_DMA_TEST")
	base := BytesDataAddr(b)
	if base == 0 {
		t.Fatalf("BytesDataAddr returned 0 for non-empty slice")
	}
	sub := BytesDataAddr(b[4:])
	if sub-base != 4 {
		t.Fatalf("BytesDataAddr(b[4:]) - BytesDataAddr(b) = %d, want 4", sub-base)
	}
}

func TestMakeString(t *testing.T) {
	if got := MakeString(0, 0); got != "" {
		t.Fatalf("MakeString(0, 0) = %q, want empty", got)
	}
	if got := MakeString(0x00200000, 0); got != "" {
		t.Fatalf("MakeString(0x00200000, 0) = %q, want empty", got)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("MakeString with non-zero length did not panic on host build")
			}
		}()
		_ = MakeString(0x00200000, 16)
	}()
}

func TestMakeBytes(t *testing.T) {
	if got := MakeBytes(0, 0); got != nil {
		t.Fatalf("MakeBytes(0, 0) = %v, want nil", got)
	}
	if got := MakeBytes(0x2603F000, 0); got != nil {
		t.Fatalf("MakeBytes(0x2603F000, 0) = %v, want nil", got)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("MakeBytes with non-zero length did not panic on host build")
			}
		}()
		_ = MakeBytes(0x2603F000, 16)
	}()
}

func TestAsmFailFastAndTestBus(t *testing.T) {
	prev := SetTestAsmBus(nil)
	defer SetTestAsmBus(prev)

	for _, tc := range []struct {
		name string
		fn   func()
	}{
		{"EmitM68k", func() { EmitM68k(0x4E71) }},
		{"Asm", func() { Asm("nop") }},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("%s did not panic without test AsmBus", tc.name)
				}
			}()
			tc.fn()
		}()
	}
}
