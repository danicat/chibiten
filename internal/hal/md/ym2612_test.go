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

func TestYM2612LFOCh3ModeOpFreqAndKeyMask(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	// 1. YM2612SetLFO writes Part 1 reg 0x22 with enable bit (0x08) and freq (0..7).
	bus.ymWrites = nil
	YM2612SetLFO(true, 5)
	if len(bus.ymWrites) != 1 || bus.ymWrites[0] != (ymWriteRecord{part: 0, reg: 0x22, val: 0x0D}) {
		t.Fatalf("YM2612SetLFO(true, 5) writes = %+v, want [{part:0 reg:0x22 val:0x0D}]", bus.ymWrites)
	}
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("Z80 bus not released after YM2612SetLFO: 0x%04X", bus.z80BusReq)
	}

	bus.ymWrites = nil
	YM2612SetLFO(false, 3)
	if len(bus.ymWrites) != 1 || bus.ymWrites[0] != (ymWriteRecord{part: 0, reg: 0x22, val: 0x03}) {
		t.Fatalf("YM2612SetLFO(false, 3) writes = %+v, want [{part:0 reg:0x22 val:0x03}]", bus.ymWrites)
	}

	// 2. YM2612SetCh3Mode writes Part 1 reg 0x27 with 0x40 (special) or 0x00 (normal).
	bus.ymWrites = nil
	YM2612SetCh3Mode(true)
	YM2612SetCh3Mode(false)
	if len(bus.ymWrites) != 2 ||
		bus.ymWrites[0] != (ymWriteRecord{part: 0, reg: 0x27, val: 0x40}) ||
		bus.ymWrites[1] != (ymWriteRecord{part: 0, reg: 0x27, val: 0x00}) {
		t.Fatalf("YM2612SetCh3Mode writes = %+v", bus.ymWrites)
	}

	// 3. YM2612SetCh3OpFreq maps Op1..Op4 (0..3) and writes hi before lo under Z80 bus lock.
	cases := []struct {
		op    uint8
		block uint8
		fnum  uint16
		hiReg uint8
		loReg uint8
	}{
		{op: 0, block: 4, fnum: 0x284, hiReg: 0xAD, loReg: 0xA9},
		{op: 1, block: 3, fnum: 0x32B, hiReg: 0xAE, loReg: 0xAA},
		{op: 2, block: 5, fnum: 0x3C4, hiReg: 0xAC, loReg: 0xA8},
		{op: 3, block: 6, fnum: 0x43B, hiReg: 0xA6, loReg: 0xA2},
	}
	for _, tc := range cases {
		bus.ymWrites = nil
		YM2612SetCh3OpFreq(tc.op, tc.block, tc.fnum)
		wantHi := ((tc.block & 0x07) << 3) | uint8((tc.fnum>>8)&0x07)
		wantLo := uint8(tc.fnum & 0xFF)
		if len(bus.ymWrites) != 2 ||
			bus.ymWrites[0] != (ymWriteRecord{part: 0, reg: tc.hiReg, val: wantHi}) ||
			bus.ymWrites[1] != (ymWriteRecord{part: 0, reg: tc.loReg, val: wantLo}) {
			t.Fatalf("YM2612SetCh3OpFreq(%d) writes = %+v, want hi=0x%02X:0x%02X lo=0x%02X:0x%02X",
				tc.op, bus.ymWrites, tc.hiReg, wantHi, tc.loReg, wantLo)
		}
		if bus.z80BusReq != 0x0000 {
			t.Fatalf("Z80 bus not released after YM2612SetCh3OpFreq(%d)", tc.op)
		}
	}

	// Batched Ch3 operator updates under YM2612LockBus acquire/release Z80 bus once.
	bus.writes = nil
	YM2612LockBus()
	YM2612SetCh3Mode(true)
	YM2612SetCh3OpFreq(0, 4, 644)
	YM2612SetCh3OpFreq(1, 4, 811)
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("Z80 bus released early during lock: 0x%04X", bus.z80BusReq)
	}
	YM2612UnlockBus()
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("Z80 bus not released after unlock: 0x%04X", bus.z80BusReq)
	}
	busReqWrites := 0
	for _, w := range bus.writes {
		if w.addr == Z80BusReq {
			busReqWrites++
		}
	}
	if busReqWrites != 2 {
		t.Fatalf("expected 2 Z80BusReq writes under lock, got %d", busReqWrites)
	}

	// 4. YM2612KeyMask maps channels 0..5 -> hardware 0,1,2,4,5,6 and writes opMask<<4 | chHw.
	keyCases := []struct {
		ch     uint8
		opMask uint8
		want   uint8
	}{
		{ch: 0, opMask: 0x01, want: 0x10},
		{ch: 1, opMask: 0x05, want: 0x51},
		{ch: 2, opMask: 0x0A, want: 0xA2},
		{ch: 3, opMask: 0x0F, want: 0xF4},
		{ch: 4, opMask: 0x03, want: 0x35},
		{ch: 5, opMask: 0x00, want: 0x06},
	}
	for _, tc := range keyCases {
		bus.ymWrites = nil
		YM2612KeyMask(tc.ch, tc.opMask)
		if len(bus.ymWrites) != 1 || bus.ymWrites[0] != (ymWriteRecord{part: 0, reg: 0x28, val: tc.want}) {
			t.Fatalf("YM2612KeyMask(%d, 0x%02X) writes = %+v, want val=0x%02X", tc.ch, tc.opMask, bus.ymWrites, tc.want)
		}
	}

	// 5. Out-of-range arguments must fail fast.
	for _, bad := range []func(){
		func() { YM2612SetLFO(true, 8) },
		func() { YM2612SetCh3OpFreq(4, 4, 644) },
		func() { YM2612KeyMask(6, 0x0F) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid YM2612 argument")
				}
			}()
			bad()
		}()
	}
}

func TestYM2612SetCh3ModePreservesTimerBits(t *testing.T) {
	// Regression P2-A2: YM2612SetCh3Mode must preserve Timer A/B load & enable bits (0..3) in reg 0x27.
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer func() {
		ymReg27TimerBits = 0
		reg.SetTestBus(prev)
	}()

	YM2612SilenceAll()
	YM2612WritePart(0, 0x27, 0x3F) // timer bits 0x0F + reset bits 0x30 (shadow stores 0x0F only)
	bus.ymWrites = nil
	YM2612SetCh3Mode(true)
	YM2612SetCh3Mode(false)
	if len(bus.ymWrites) != 2 ||
		bus.ymWrites[0] != (ymWriteRecord{part: 0, reg: 0x27, val: 0x4F}) ||
		bus.ymWrites[1] != (ymWriteRecord{part: 0, reg: 0x27, val: 0x0F}) {
		t.Fatalf("YM2612SetCh3Mode timer preservation = %+v, want [0x4F, 0x0F]", bus.ymWrites)
	}

	YM2612SilenceAll()
	bus.ymWrites = nil
	YM2612SetCh3Mode(true)
	if len(bus.ymWrites) != 1 || bus.ymWrites[0] != (ymWriteRecord{part: 0, reg: 0x27, val: 0x40}) {
		t.Fatalf("YM2612SetCh3Mode after SilenceAll = %+v, want [0x40]", bus.ymWrites)
	}
}
