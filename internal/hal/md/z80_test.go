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

package md

import (
	"testing"

	"github.com/danicat/chibiten/internal/hal/reg"
)

type z80WriteEvent struct {
	addr uint32
	val  uint16
}

type z80YMWrite struct {
	part uint8
	reg  uint8
	val  uint8
}

type z80TestBus struct {
	z80RAM      [Z80RAMSize]byte
	z80BusReq   uint16
	z80Reset    uint16
	z80BusBusy  int
	nops        int
	resetPulses int
	writes16    []z80WriteEvent
	psgWrites   []uint8
	ymAddrLatch [2]uint8
	ymRegs      [2][256]uint8
	ymWrites    []z80YMWrite
}

func newZ80TestBus() *z80TestBus {
	return &z80TestBus{}
}

func (b *z80TestBus) z80BusHeld() bool {
	return (b.z80BusReq&0x0100) != 0 && (b.z80Reset&0x0100) != 0
}

func (b *z80TestBus) Read8(addr uint32) uint8 {
	if addr == YM2612Addr0 {
		return 0
	}
	if addr >= Z80RAMBase && addr < Z80RAMBase+Z80RAMSize {
		if !b.z80BusHeld() {
			panic("z80TestBus: Z80 RAM read without Z80 bus held")
		}
		return b.z80RAM[addr-Z80RAMBase]
	}
	return 0
}

func (b *z80TestBus) Write8(addr uint32, v uint8) {
	if addr >= Z80RAMBase && addr < Z80RAMBase+Z80RAMSize {
		if !b.z80BusHeld() {
			panic("z80TestBus: Z80 RAM write without Z80 bus held")
		}
		b.z80RAM[addr-Z80RAMBase] = v
		return
	}
	switch addr {
	case PSGPort:
		b.psgWrites = append(b.psgWrites, v)
	case YM2612Addr0:
		if !b.z80BusHeld() {
			panic("z80TestBus: YM2612 Addr0 write without Z80 bus held")
		}
		b.ymAddrLatch[0] = v
	case YM2612Data0:
		if !b.z80BusHeld() {
			panic("z80TestBus: YM2612 Data0 write without Z80 bus held")
		}
		b.ymRegs[0][b.ymAddrLatch[0]] = v
		b.ymWrites = append(b.ymWrites, z80YMWrite{part: 0, reg: b.ymAddrLatch[0], val: v})
	case YM2612Addr1:
		if !b.z80BusHeld() {
			panic("z80TestBus: YM2612 Addr1 write without Z80 bus held")
		}
		b.ymAddrLatch[1] = v
	case YM2612Data1:
		if !b.z80BusHeld() {
			panic("z80TestBus: YM2612 Data1 write without Z80 bus held")
		}
		b.ymRegs[1][b.ymAddrLatch[1]] = v
		b.ymWrites = append(b.ymWrites, z80YMWrite{part: 1, reg: b.ymAddrLatch[1], val: v})
	}
}

func (b *z80TestBus) Read16(addr uint32) uint16 {
	if addr == Z80BusReq {
		if b.z80BusBusy > 0 {
			b.z80BusBusy--
			return 0x0100
		}
		if b.z80BusBusy < 0 {
			return 0x0100
		}
		if b.z80BusHeld() {
			return 0x0000
		}
		return 0x0100
	}
	return 0
}

func (b *z80TestBus) Write16(addr uint32, v uint16) {
	b.writes16 = append(b.writes16, z80WriteEvent{addr: addr, val: v})
	if addr == Z80BusReq {
		b.z80BusReq = v
		return
	}
	if addr == Z80Reset {
		if v == 0x0000 && b.z80Reset == 0x0100 {
			b.resetPulses++
		}
		b.z80Reset = v
	}
}

func (b *z80TestBus) Read32(addr uint32) uint32     { return 0 }
func (b *z80TestBus) Write32(addr uint32, v uint32) {}
func (b *z80TestBus) Nop()                          { b.nops++ }
func (b *z80TestBus) DisableInterrupts()            {}
func (b *z80TestBus) EnableInterrupts()             {}
func (b *z80TestBus) WaitVBlank()                   {}

func TestZ80BusHandshakeAndWaitReset(t *testing.T) {
	bus := newZ80TestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	Z80ResetAssert()
	if bus.z80Reset != 0x0000 {
		t.Fatalf("Z80ResetAssert: got 0x%04X, want 0x0000", bus.z80Reset)
	}
	Z80WaitReset()
	if bus.nops != 21 {
		t.Fatalf("Z80WaitReset: got %d NOPs, want 21", bus.nops)
	}
	Z80ResetRelease()
	if bus.z80Reset != 0x0100 {
		t.Fatalf("Z80ResetRelease: got 0x%04X, want 0x0100", bus.z80Reset)
	}

	bus.z80BusBusy = 3
	Z80BusRequest()
	if bus.z80BusBusy != 0 {
		t.Fatalf("Z80BusRequest did not poll until clear: remain=%d", bus.z80BusBusy)
	}
	if !bus.z80BusHeld() {
		t.Fatalf("expected Z80 bus held after Z80BusRequest")
	}
	Z80BusRelease()
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("Z80BusRelease: got 0x%04X, want 0x0000", bus.z80BusReq)
	}

	// Stuck Z80 bus request must fail fast with panic.
	bus.z80BusBusy = -1
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic on stuck Z80BusRequest")
			}
		}()
		Z80BusRequest()
	}()
}

func TestZ80LoadDriverAndRAMReadWrite(t *testing.T) {
	bus := newZ80TestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	prog := []byte{0xF3, 0x31, 0x00, 0x20, 0xC3, 0x00, 0x00}
	Z80LoadDriver(prog)

	if bus.resetPulses < 1 || bus.nops < 21 {
		t.Fatalf("expected Z80 reset pulse and >=21 NOPs, got pulses=%d nops=%d", bus.resetPulses, bus.nops)
	}
	if bus.z80BusReq != 0x0000 || bus.z80Reset != 0x0100 {
		t.Fatalf("expected Z80 running after Z80LoadDriver: busReq=0x%04X reset=0x%04X", bus.z80BusReq, bus.z80Reset)
	}
	for i, want := range prog {
		if bus.z80RAM[i] != want {
			t.Fatalf("Z80RAM[%d] = 0x%02X, want 0x%02X", i, bus.z80RAM[i], want)
		}
	}

	// Verify exact handshake sequence: Reset(0) -> BusReq(0x100) -> Reset(0x100) -> Reset(0) -> Reset(0x100) -> BusReq(0).
	wantSeq := []z80WriteEvent{
		{addr: Z80Reset, val: 0x0000},
		{addr: Z80BusReq, val: 0x0100},
		{addr: Z80Reset, val: 0x0100},
		{addr: Z80Reset, val: 0x0000},
		{addr: Z80Reset, val: 0x0100},
		{addr: Z80BusReq, val: 0x0000},
	}
	if len(bus.writes16) != len(wantSeq) {
		t.Fatalf("handshake write count = %d, want %d: %+v", len(bus.writes16), len(wantSeq), bus.writes16)
	}
	for i, want := range wantSeq {
		if bus.writes16[i] != want {
			t.Fatalf("handshake step %d = %+v, want %+v", i, bus.writes16[i], want)
		}
	}

	// Test full 8192-byte string driver upload.
	full := make([]byte, Z80RAMSize)
	for i := range full {
		full[i] = byte((i * 7) ^ 0x5A)
	}
	Z80LoadDriverString(string(full))
	for i, want := range full {
		if bus.z80RAM[i] != want {
			t.Fatalf("Z80LoadDriverString mismatch at %d: got 0x%02X want 0x%02X", i, bus.z80RAM[i], want)
		}
	}

	// Test RAM read/write across bounds (0 and Z80RAMSize-1).
	Z80WriteRAM(0, 0xAA)
	Z80WriteRAM(uint16(Z80RAMSize-1), 0x55)
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("Z80WriteRAM left bus held: 0x%04X", bus.z80BusReq)
	}
	if got := Z80ReadRAM(0); got != 0xAA {
		t.Fatalf("Z80ReadRAM(0) = 0x%02X, want 0xAA", got)
	}
	if got := Z80ReadRAM(uint16(Z80RAMSize - 1)); got != 0x55 {
		t.Fatalf("Z80ReadRAM(8191) = 0x%02X, want 0x55", got)
	}
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("Z80ReadRAM left bus held: 0x%04X", bus.z80BusReq)
	}
}

func TestZ80OutOfRangePanics(t *testing.T) {
	bus := newZ80TestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	oversized := make([]byte, Z80RAMSize+1)
	oversizedStr := string(oversized)

	mustPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("%s did not panic", name)
			}
		}()
		fn()
	}

	mustPanic("Z80LoadDriver empty", func() { Z80LoadDriver(nil) })
	mustPanic("Z80LoadDriver oversized", func() { Z80LoadDriver(oversized) })
	mustPanic("Z80LoadDriverString empty", func() { Z80LoadDriverString("") })
	mustPanic("Z80LoadDriverString oversized", func() { Z80LoadDriverString(oversizedStr) })
	mustPanic("Z80WriteRAM out of range", func() { Z80WriteRAM(uint16(Z80RAMSize), 0x12) })
	mustPanic("Z80ReadRAM out of range", func() { _ = Z80ReadRAM(uint16(Z80RAMSize)) })
}

func TestPSGRawAndYM2612DACWrites(t *testing.T) {
	bus := newZ80TestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	PSGWriteRaw(0x8A)
	PSGWriteRaw(0x05)
	PSGWriteRaw(0x90)
	wantPSG := []uint8{0x8A, 0x05, 0x90}
	if len(bus.psgWrites) != len(wantPSG) {
		t.Fatalf("PSGWriteRaw count = %d, want %d", len(bus.psgWrites), len(wantPSG))
	}
	for i, w := range wantPSG {
		if bus.psgWrites[i] != w {
			t.Fatalf("PSGWriteRaw[%d] = 0x%02X, want 0x%02X", i, bus.psgWrites[i], w)
		}
	}

	YM2612SetDACEnable(true)
	YM2612WriteDAC(0xC4)
	YM2612SetDACEnable(false)
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("YM2612 DAC helpers left Z80 bus held: 0x%04X", bus.z80BusReq)
	}
	wantYM := []z80YMWrite{
		{part: 0, reg: 0x2B, val: 0x80},
		{part: 0, reg: 0x2A, val: 0xC4},
		{part: 0, reg: 0x2B, val: 0x00},
	}
	if len(bus.ymWrites) != len(wantYM) {
		t.Fatalf("YM2612 DAC write count = %d, want %d", len(bus.ymWrites), len(wantYM))
	}
	for i, w := range wantYM {
		if bus.ymWrites[i] != w {
			t.Fatalf("YM2612 DAC write[%d] = %+v, want %+v", i, bus.ymWrites[i], w)
		}
	}

	// Verify batched lock compatibility.
	bus.ymWrites = nil
	YM2612LockBus()
	YM2612SetDACEnable(true)
	YM2612WriteDAC(0x7F)
	YM2612WritePart(1, 0xB4, 0xC0)
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("Z80 bus released while YM2612LockBus held")
	}
	YM2612UnlockBus()
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("Z80 bus not released after YM2612UnlockBus")
	}
	if len(bus.ymWrites) != 3 || bus.ymWrites[2] != (z80YMWrite{part: 1, reg: 0xB4, val: 0xC0}) {
		t.Fatalf("unexpected batched YM writes: %+v", bus.ymWrites)
	}
}

func TestZ80BusPinRefcountAndYM2612Interaction(t *testing.T) {
	bus := newZ80TestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer func() {
		z80BusPinDepth = 0
		ymBusLockDepth = 0
	}()

	Z80ResetRelease()

	// Nested pin refcounting: first unpin keeps bus held, second releases.
	Z80BusPin()
	Z80BusPin()
	Z80BusRelease()
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("Z80BusRelease released bus while pinned (depth=2)")
	}
	Z80BusUnpin()
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("first Z80BusUnpin released bus while nested pin remained (depth=1)")
	}
	Z80BusUnpin()
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("final Z80BusUnpin did not release bus: got 0x%04X", bus.z80BusReq)
	}

	// Interleaving with YM2612LockBus: Z80BusUnpin must respect ymBusLockDepth > 0.
	YM2612LockBus()
	Z80BusPin()
	Z80BusUnpin()
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("Z80BusUnpin released bus while YM2612LockBus held")
	}
	YM2612UnlockBus()
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("YM2612UnlockBus did not release bus after Z80BusUnpin: got 0x%04X", bus.z80BusReq)
	}

	// Reverse interleaving: YM2612UnlockBus must respect z80BusPinDepth > 0.
	Z80BusPin()
	YM2612LockBus()
	YM2612UnlockBus()
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("YM2612UnlockBus released bus while Z80BusPin held")
	}
	Z80BusUnpin()
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("Z80BusUnpin did not release bus after YM2612UnlockBus: got 0x%04X", bus.z80BusReq)
	}

	// Z80LoadDriver while pinned must release the bus so the Z80 starts and does not hang.
	Z80BusPin()
	Z80LoadDriver([]byte{0xF3, 0x76})
	if bus.z80BusReq != 0x0000 || bus.z80Reset != 0x0100 {
		t.Fatalf("Z80LoadDriver while pinned left Z80 halted: busReq=0x%04X reset=0x%04X", bus.z80BusReq, bus.z80Reset)
	}
	if z80BusPinDepth != 0 {
		t.Fatalf("z80BusPinDepth = %d after Z80LoadDriver, want 0", z80BusPinDepth)
	}
}

func TestZ80BusRequestReleasesResetAndReleaseRespectsAllLocks(t *testing.T) {
	// Regression P0-A3: Z80BusRequest must release Z80Reset (0x0100) before polling BUSREQ
	// so a Z80 held in reset cannot deadlock, and Z80BusRelease/Unpin must respect
	// ymBusLockDepth and xgmBusLockDepth.
	bus := newZ80TestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer func() {
		z80BusPinDepth = 0
		ymBusLockDepth = 0
		xgmBusLockDepth = 0
	}()

	// Start with Z80 held in reset (z80Reset == 0x0000); bus.z80BusHeld() requires z80Reset == 0x0100.
	Z80ResetAssert()
	Z80BusRequest()
	if bus.z80Reset != 0x0100 || bus.z80BusReq != 0x0100 {
		t.Fatalf("Z80BusRequest with Z80 in reset: reset=0x%04X busReq=0x%04X, want 0x0100/0x0100", bus.z80Reset, bus.z80BusReq)
	}

	// Z80BusRelease must NOT release while YM2612LockBus is held.
	YM2612LockBus()
	Z80BusRelease()
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("Z80BusRelease dropped BUSREQ while YM2612LockBus held")
	}
	YM2612UnlockBus()
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("YM2612UnlockBus did not release BUSREQ")
	}

	// Z80BusRelease and Z80BusUnpin must NOT release while XGMLockBus is held.
	XGMLockBus()
	Z80BusPin()
	Z80BusRelease()
	Z80BusUnpin()
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("Z80BusRelease/Unpin dropped BUSREQ while XGMLockBus held")
	}
	XGMUnlockBus()
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("XGMUnlockBus did not release BUSREQ")
	}
}
