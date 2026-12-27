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
	"encoding/binary"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/internal/hal/reg"
)

type xgmBusMock struct {
	z80RAM         [Z80RAMSize]byte
	romMem         map[uint32]uint8
	z80BusReq      uint16
	z80Reset       uint16
	vdpStatus      uint16
	irqDisabled    bool
	nops           int
	resetPulses    int
	modifyingTicks int
	requireBusHold bool
}

func newXGMBusMock() *xgmBusMock {
	return &xgmBusMock{
		romMem:         make(map[uint32]uint8),
		vdpStatus:      VDPStatusFIFOEmpty,
		requireBusHold: true,
	}
}

func (b *xgmBusMock) loadROM(base uint32, data []byte) {
	for i, v := range data {
		b.romMem[base+uint32(i)] = v
	}
}

func (b *xgmBusMock) z80BusHeld() bool {
	return (b.z80BusReq&0x0100) != 0 && (b.z80Reset&0x0100) != 0
}

func (b *xgmBusMock) Read8(addr uint32) uint8 {
	if addr >= Z80RAMBase && addr < Z80RAMBase+Z80RAMSize {
		if b.requireBusHold && !b.z80BusHeld() {
			panic("xgmBusMock: Z80 RAM read without Z80 bus held")
		}
		if addr == Z80DrvParams+xgmParamModifyingF && b.modifyingTicks > 0 {
			b.modifyingTicks--
			return 1
		}
		return b.z80RAM[addr-Z80RAMBase]
	}
	if v, ok := b.romMem[addr]; ok {
		return v
	}
	return 0
}

func (b *xgmBusMock) Write8(addr uint32, v uint8) {
	if addr >= Z80RAMBase && addr < Z80RAMBase+Z80RAMSize {
		if b.requireBusHold && !b.z80BusHeld() {
			panic("xgmBusMock: Z80 RAM write without Z80 bus held")
		}
		b.z80RAM[addr-Z80RAMBase] = v
	}
}

func (b *xgmBusMock) Read16(addr uint32) uint16 {
	if addr == VDPControl {
		return b.vdpStatus
	}
	if addr == Z80BusReq {
		if b.z80BusHeld() {
			return 0x0000
		}
		return 0x0100
	}
	return 0
}

func (b *xgmBusMock) Write16(addr uint32, v uint16) {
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

func (b *xgmBusMock) Read32(addr uint32) uint32    { return 0 }
func (b *xgmBusMock) Write32(addr uint32, v uint32) {}
func (b *xgmBusMock) Nop()                          { b.nops++ }
func (b *xgmBusMock) DisableInterrupts()            { b.irqDisabled = true }
func (b *xgmBusMock) EnableInterrupts()             { b.irqDisabled = false }
func (b *xgmBusMock) WaitVBlank()                   {}

func loadSyntheticXGMAsset(t *testing.T, rel string) []byte {
	t.Helper()
	switch rel {
	case "z80_xgm.bin":
		// Deterministic 2048-byte synthetic Z80 driver binary for HAL bus-upload tests.
		// Keep XGM control/mailbox region (0x100..0x11F) zeroed so MODIFYING_F starts clear.
		b := make([]byte, 2048)
		for i := range b {
			b[i] = byte((i*31 + 7) & 0xFF)
		}
		for i := 0x100; i < 0x120; i++ {
			b[i] = 0
		}
		return b
	case filepath.Join("bgm", "synth_bgm.xgc"):
		music := []byte{0x00, 0x00, 0x7E, 0x00, 0x00, 0x00}
		buf := make([]byte, 0x104+len(music))
		for i := 0; i < 0xFC; i++ {
			buf[i] = 0xFF
		}
		buf[0x100] = byte(len(music))
		copy(buf[0x104:], music)
		return buf
	default:
		// Synthetic 512-byte 8-bit signed PCM sample.
		pcm := make([]byte, 512)
		for i := range pcm {
			pcm[i] = byte((i * 13) & 0xFF)
		}
		return pcm
	}
}

func resetXGMTestState() {
	xgmInited = false
	xgmStopPCMAddr = 0
	xgmTempo = 0
	xgmTempoDef = 0
	xgmTempoCnt = 0
	xgmBusLockDepth = 0
}

func TestXGMInitMusicPlayPausePCMAndVIntWithRealAssets(t *testing.T) {
	resetXGMTestState()
	defer resetXGMTestState()

	driver := loadSyntheticXGMAsset(t, "z80_xgm.bin")
	stopPCM := make([]byte, 256)
	xgc := loadSyntheticXGMAsset(t, filepath.Join("bgm", "synth_bgm.xgc"))
	sfx01 := loadSyntheticXGMAsset(t, filepath.Join("sfx", "01.pcm"))

	const (
		driverAddr  uint32 = 0x080000
		stopPCMAddr uint32 = 0x082000
		xgcAddr     uint32 = 0x100000
		sfxAddr     uint32 = 0x120000
	)

	bus := newXGMBusMock()
	bus.loadROM(driverAddr, driver)
	bus.loadROM(stopPCMAddr, stopPCM)
	bus.loadROM(xgcAddr, xgc)
	bus.loadROM(sfxAddr, sfx01)

	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	XGMInit(driverAddr, uint16(len(driver)), stopPCMAddr)

	if !xgmInited || xgmTempo != 60 || xgmTempoDef != 60 {
		t.Fatalf("unexpected XGMInit state: inited=%v tempo=%d def=%d", xgmInited, xgmTempo, xgmTempoDef)
	}
	if bus.resetPulses == 0 || bus.nops < 21 {
		t.Fatalf("expected Z80 reset pulse and >=21 NOPs, got pulses=%d nops=%d", bus.resetPulses, bus.nops)
	}
	if bus.z80BusReq != 0 || bus.z80Reset != 0x0100 {
		t.Fatalf("expected Z80 running after init, busReq=0x%04X reset=0x%04X", bus.z80BusReq, bus.z80Reset)
	}
	for i := range driver {
		if bus.z80RAM[i] != driver[i] {
			t.Fatalf("Z80 driver mismatch at byte %d: got 0x%02X want 0x%02X", i, bus.z80RAM[i], driver[i])
		}
	}
	smp0Addr := binary.LittleEndian.Uint16(bus.z80RAM[0x1C00:0x1C02])
	smp0Len := binary.LittleEndian.Uint16(bus.z80RAM[0x1C02:0x1C04])
	if smp0Addr != uint16(stopPCMAddr>>8) || smp0Len != 1 {
		t.Fatalf("slot 0 blank sample mismatch: addr=0x%04X len=%d", smp0Addr, smp0Len)
	}

	// Play synthetic XGC and verify 63-entry sample table + music base address + play cmd.
	XGMMusicPlay(xgcAddr)
	if bus.irqDisabled || bus.z80BusReq != 0 {
		t.Fatalf("XGMMusicPlay left IRQ disabled (%v) or Z80 bus held (0x%04X)", bus.irqDisabled, bus.z80BusReq)
	}

	for i := 0; i < xgmMusicSampleEntries; i++ {
		rawOff := binary.LittleEndian.Uint16(xgc[i*4 : i*4+2])
		rawLen := binary.LittleEndian.Uint16(xgc[i*4+2 : i*4+4])
		zOff := 0x1C04 + i*4
		gotAddr := binary.LittleEndian.Uint16(bus.z80RAM[zOff : zOff+2])
		gotLen := binary.LittleEndian.Uint16(bus.z80RAM[zOff+2 : zOff+4])
		var wantAddr uint16
		if rawOff == 0xFFFF {
			wantAddr = uint16(stopPCMAddr >> 8)
		} else {
			wantAddr = uint16(xgcAddr>>8) + rawOff + 1
		}
		if gotAddr != wantAddr || gotLen != rawLen {
			t.Fatalf("sample entry %d mismatch: got (0x%04X, %d) want (0x%04X, %d)", i+1, gotAddr, gotLen, wantAddr, rawLen)
		}
	}

	smpBlockBytes := uint32(binary.LittleEndian.Uint16(xgc[0xFC:0xFE])) << 8
	wantMusicAddr := xgcAddr + 0x104 + smpBlockBytes
	gotMusicAddr := binary.LittleEndian.Uint32(bus.z80RAM[0x0104:0x0108])
	if gotMusicAddr != wantMusicAddr {
		t.Fatalf("musicAddr got 0x%08X, want 0x%08X", gotMusicAddr, wantMusicAddr)
	}
	if (bus.z80RAM[0x0100] & XGMCommandPlay) == 0 {
		t.Fatalf("expected XGMCommandPlay bit set in 0xA00100, got 0x%02X", bus.z80RAM[0x0100])
	}
	if bus.z80RAM[0x0104+xgmParamPendingFrm] != 0 {
		t.Fatalf("expected PENDING_FRM cleared on XGMMusicPlay")
	}

	// Simulate Z80 MODIFYING_F contention during VBlank process.
	bus.modifyingTicks = 2
	XGMVIntProcess()
	if bus.modifyingTicks != 0 {
		t.Fatalf("expected MODIFYING_F retry loop to wait until cleared, remaining=%d", bus.modifyingTicks)
	}
	if bus.z80RAM[0x0104+xgmParamPendingFrm] != 1 {
		t.Fatalf("NTSC PENDING_FRM got %d, want 1", bus.z80RAM[0x0104+xgmParamPendingFrm])
	}
	XGMVIntProcess()
	if bus.z80RAM[0x0104+xgmParamPendingFrm] != 2 {
		t.Fatalf("NTSC PENDING_FRM after 2nd VInt got %d, want 2", bus.z80RAM[0x0104+xgmParamPendingFrm])
	}

	// Register and trigger SFX PCM sample on channel 2.
	XGMPCMSet(0x41, sfxAddr, uint32(len(sfx01)))
	gotSFXAddr := binary.LittleEndian.Uint16(bus.z80RAM[0x1C00+0x41*4 : 0x1C00+0x41*4+2])
	gotSFXLen := binary.LittleEndian.Uint16(bus.z80RAM[0x1C00+0x41*4+2 : 0x1C00+0x41*4+4])
	if gotSFXAddr != uint16(sfxAddr>>8) || gotSFXLen != uint16(len(sfx01)>>8) {
		t.Fatalf("XGMPCMSet mismatch: got (0x%04X, %d) want (0x%04X, %d)",
			gotSFXAddr, gotSFXLen, uint16(sfxAddr>>8), uint16(len(sfx01)>>8))
	}

	XGMPCMPlay(0x41, 12, 2)
	if bus.z80RAM[0x0104+xgmParamPCMBase+4] != 12 || bus.z80RAM[0x0104+xgmParamPCMBase+5] != 0x41 {
		t.Fatalf("XGMPCMPlay params mismatch: prio=%d id=0x%02X",
			bus.z80RAM[0x0104+xgmParamPCMBase+4], bus.z80RAM[0x0104+xgmParamPCMBase+5])
	}
	if (bus.z80RAM[0x0100] & XGMCommandPCM2) == 0 {
		t.Fatalf("expected XGMCommandPCM2 set, got 0x%02X", bus.z80RAM[0x0100])
	}

	// Pause and Resume commands.
	XGMMusicPause()
	if (bus.z80RAM[0x0100] & XGMCommandPause) == 0 {
		t.Fatalf("expected XGMCommandPause set, got 0x%02X", bus.z80RAM[0x0100])
	}
	XGMMusicResume()
	if (bus.z80RAM[0x0100] & XGMCommandResume) == 0 {
		t.Fatalf("expected XGMCommandResume set, got 0x%02X", bus.z80RAM[0x0100])
	}

	// Batched lock test.
	XGMLockBus()
	XGMPCMSet(0x42, sfxAddr, 512)
	if !bus.z80BusHeld() || !bus.irqDisabled {
		t.Fatalf("expected Z80 bus held and IRQ disabled while XGMLockBus active")
	}
	XGMUnlockBus()
	if bus.z80BusHeld() || bus.irqDisabled {
		t.Fatalf("expected Z80 bus released and IRQ enabled after XGMUnlockBus")
	}
}

func TestXGMPALTempo6to5Cadence(t *testing.T) {
	resetXGMTestState()
	defer resetXGMTestState()

	driver := loadSyntheticXGMAsset(t, "z80_xgm.bin")
	stopPCM := make([]byte, 256)

	bus := newXGMBusMock()
	bus.vdpStatus = VDPStatusFIFOEmpty | VDPStatusPAL
	bus.loadROM(0x080000, driver)
	bus.loadROM(0x082000, stopPCM)

	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	XGMInit(0x080000, uint16(len(driver)), 0x082000)
	if xgmTempoDef != 50 {
		t.Fatalf("expected PAL xgmTempoDef=50, got %d", xgmTempoDef)
	}

	// Starting from xgmTempoCnt=0, VBlank 1..5 emit 1 frame each (tempoCnt=-50),
	// and VBlank 6 emits 2 frames (tempoCnt=-10), giving exact 6 XGM frames per 5 PAL VBlanks thereafter.
	for f := 0; f < 6; f++ {
		XGMVIntProcess()
	}
	if got := bus.z80RAM[0x0104+xgmParamPendingFrm]; got != 7 {
		t.Fatalf("first 6 PAL VBlanks produced %d XGM frames, want 7", got)
	}
	bus.z80RAM[0x0104+xgmParamPendingFrm] = 0
	for f := 0; f < 5; f++ {
		XGMVIntProcess()
	}
	if got := bus.z80RAM[0x0104+xgmParamPendingFrm]; got != 6 {
		t.Fatalf("steady 5 PAL VBlanks produced %d XGM frames, want 6", got)
	}
}

func TestXGMFailFastChecks(t *testing.T) {
	resetXGMTestState()
	defer resetXGMTestState()

	bus := newXGMBusMock()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	mustPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("%s did not panic", name)
			}
		}()
		fn()
	}

	mustPanic("XGMMusicPlay before init", func() { XGMMusicPlay(0x100000) })
	mustPanic("XGMMusicPause before init", func() { XGMMusicPause() })
	mustPanic("XGMPCMSet before init", func() { XGMPCMSet(0x40, 0x100000, 256) })
	mustPanic("XGMPCMPlay before init", func() { XGMPCMPlay(0x40, 1, 0) })
	mustPanic("XGMInit zero driver", func() { XGMInit(0, 100, 0x80000) })
	mustPanic("XGMInit oversized driver", func() { XGMInit(0x80000, uint16(Z80RAMSize+1), 0x82000) })
	mustPanic("XGMInit unaligned stopPCM", func() {
		bus.loadROM(0x080000, []byte{1, 2, 3, 4})
		XGMInit(0x080000, 4, 0x082001)
	})

	driver := loadSyntheticXGMAsset(t, "z80_xgm.bin")
	nonZeroStopPCM := loadSyntheticXGMAsset(t, "stop_xgm.bin")
	bus.loadROM(0x080000, driver)
	bus.loadROM(0x082000, nonZeroStopPCM)
	mustPanic("XGMInit non-zero stopPCM", func() { XGMInit(0x080000, uint16(len(driver)), 0x082000) })

	// Passing stopPCMAddr=0 uses the built-in 256-byte zero ROM sample.
	XGMInit(0x080000, uint16(len(driver)), 0)
	if len(xgmBlankPCM) != 256 {
		t.Fatalf("xgmBlankPCM len = %d, want 256", len(xgmBlankPCM))
	}
	wantBlankAddr := reg.StringDataAddr(xgmBlankPCM)
	if xgmStopPCMAddr != wantBlankAddr {
		t.Fatalf("xgmStopPCMAddr = 0x%08X, want 0x%08X", xgmStopPCMAddr, wantBlankAddr)
	}
	smp0Addr := binary.LittleEndian.Uint16(bus.z80RAM[0x1C00:0x1C02])
	if smp0Addr != uint16(wantBlankAddr>>8) {
		t.Fatalf("slot 0 built-in blank addr = 0x%04X, want 0x%04X", smp0Addr, uint16(wantBlankAddr>>8))
	}

	stopPCM := make([]byte, 256)
	bus.loadROM(0x082000, stopPCM)
	XGMInit(0x080000, uint16(len(driver)), 0x082000)

	mustPanic("XGMPCMSet id 0", func() { XGMPCMSet(0, 0x100000, 256) })
	mustPanic("XGMPCMSet short len", func() { XGMPCMSet(0x40, 0x100000, 128) })
	mustPanic("XGMPCMPlay bad channel", func() { XGMPCMPlay(0x40, 1, 4) })
}

func TestXGMVIntProcessRespectsZ80BusPin(t *testing.T) {
	// Regression P0-A3: XGMVIntProcess must never release Z80 BUSREQ while an outer
	// caller holds Z80BusPin (normal path or MODIFYING_F contention path).
	resetXGMTestState()
	defer func() {
		z80BusPinDepth = 0
		resetXGMTestState()
	}()

	bus := newXGMBusMock()
	driver := loadSyntheticXGMAsset(t, "z80_xgm.bin")
	bus.loadROM(0x080000, driver)
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	XGMInit(0x080000, uint16(len(driver)), 0)

	// 1. Normal path while pinned: increments PENDING_FRM and keeps Z80BusReq == 0x0100.
	Z80BusPin()
	XGMVIntProcess()
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("XGMVIntProcess released Z80BusReq while Z80BusPin held: got 0x%04X", bus.z80BusReq)
	}
	if got := bus.z80RAM[0x0104+xgmParamPendingFrm]; got != 1 {
		t.Fatalf("PENDING_FRM = %d, want 1", got)
	}

	// 2. Contention path (MODIFYING_F != 0) while pinned: defers tick cleanly without releasing BUSREQ.
	bus.modifyingTicks = 1
	XGMVIntProcess()
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("XGMVIntProcess released Z80BusReq on MODIFYING_F contention while pinned: got 0x%04X", bus.z80BusReq)
	}

	// 3. Unpin releases BUSREQ cleanly, and next VBlank catches up the deferred frame.
	Z80BusUnpin()
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("Z80BusUnpin did not release Z80BusReq: got 0x%04X", bus.z80BusReq)
	}
	XGMVIntProcess()
	if got := bus.z80RAM[0x0104+xgmParamPendingFrm]; got != 3 {
		t.Fatalf("PENDING_FRM after catch-up = %d, want 3 (1 + 2 deferred/current)", got)
	}
}
