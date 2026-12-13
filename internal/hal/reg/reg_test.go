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

type mmioEvent struct {
	op    string
	addr  uint32
	val32 uint32
}

type mockBus struct {
	events   []mmioEvent
	mem8     map[uint32]uint8
	mem16    map[uint32]uint16
	mem32    map[uint32]uint32
	vblanks  int
	irqLevel int
}

func newMockBus() *mockBus {
	return &mockBus{
		mem8:  make(map[uint32]uint8),
		mem16: make(map[uint32]uint16),
		mem32: make(map[uint32]uint32),
	}
}

func (b *mockBus) Read8(addr uint32) uint8 {
	v := b.mem8[addr]
	b.events = append(b.events, mmioEvent{op: "R8", addr: addr, val32: uint32(v)})
	return v
}

func (b *mockBus) Write8(addr uint32, v uint8) {
	b.mem8[addr] = v
	b.events = append(b.events, mmioEvent{op: "W8", addr: addr, val32: uint32(v)})
}

func (b *mockBus) Read16(addr uint32) uint16 {
	v := b.mem16[addr]
	b.events = append(b.events, mmioEvent{op: "R16", addr: addr, val32: uint32(v)})
	return v
}

func (b *mockBus) Write16(addr uint32, v uint16) {
	b.mem16[addr] = v
	b.events = append(b.events, mmioEvent{op: "W16", addr: addr, val32: uint32(v)})
}

func (b *mockBus) Read32(addr uint32) uint32 {
	v := b.mem32[addr]
	b.events = append(b.events, mmioEvent{op: "R32", addr: addr, val32: v})
	return v
}

func (b *mockBus) Write32(addr uint32, v uint32) {
	b.mem32[addr] = v
	b.events = append(b.events, mmioEvent{op: "W32", addr: addr, val32: v})
}

func (b *mockBus) Nop() {
	b.events = append(b.events, mmioEvent{op: "NOP"})
}

func (b *mockBus) DisableInterrupts() {
	b.irqLevel = 7
	b.events = append(b.events, mmioEvent{op: "DI"})
}

func (b *mockBus) EnableInterrupts() {
	b.irqLevel = 0
	b.events = append(b.events, mmioEvent{op: "EI"})
}

func (b *mockBus) WaitVBlank() {
	b.vblanks++
	b.events = append(b.events, mmioEvent{op: "VBLANK"})
}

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

func TestRegTestBusSequence(t *testing.T) {
	bus := newMockBus()
	prev := SetTestBus(bus)
	defer SetTestBus(prev)

	DisableInterrupts()
	Write8(0xC00011, 0x9F)
	Write16(0xC00004, 0x8F02)
	Write32(0xC00004, 0x40000003)
	Nop()
	EnableInterrupts()
	WaitVBlank()

	if r8 := Read8(0xC00011); r8 != 0x9F {
		t.Fatalf("Read8 got 0x%x, want 0x9F", r8)
	}
	if r16 := Read16(0xC00004); r16 != 0x8F02 {
		t.Fatalf("Read16 got 0x%x, want 0x8F02", r16)
	}
	if r32 := Read32(0xC00004); r32 != 0x40000003 {
		t.Fatalf("Read32 got 0x%x, want 0x40000003", r32)
	}
	if bus.vblanks != 1 {
		t.Fatalf("WaitVBlank count got %d, want 1", bus.vblanks)
	}
	if len(bus.events) != 10 {
		t.Fatalf("recorded %d events, want 10", len(bus.events))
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

type mockAsmBus struct {
	words [][]uint16
	asms  []string
}

func (b *mockAsmBus) EmitM68k(words ...uint16) {
	cp := append([]uint16(nil), words...)
	b.words = append(b.words, cp)
}

func (b *mockAsmBus) Asm(code string) {
	b.asms = append(b.asms, code)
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

	bus := &mockAsmBus{}
	SetTestAsmBus(bus)

	EmitM68k(0x4E71, 0x4E75)
	Asm("move.w #$2700, sr")

	if len(bus.words) != 1 || len(bus.words[0]) != 2 || bus.words[0][0] != 0x4E71 || bus.words[0][1] != 0x4E75 {
		t.Fatalf("captured EmitM68k = %+v, want [[0x4E71 0x4E75]]", bus.words)
	}
	if len(bus.asms) != 1 || bus.asms[0] != "move.w #$2700, sr" {
		t.Fatalf("captured Asm = %+v, want [\"move.w #$2700, sr\"]", bus.asms)
	}
}
