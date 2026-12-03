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

//go:build !chibiten_md && !chibiten_z80

package z80

import (
	"sync"

	"github.com/danicat/chibiten/internal/engine"
)

const (
	YMAddr0        uint16 = 0x4000
	YMData0        uint16 = 0x4001
	YMAddr1        uint16 = 0x4002
	YMData1        uint16 = 0x4003
	BankReg        uint16 = 0x6000
	PSGPort        uint16 = 0x7F11
	DataWindowBase uint16 = 0x8000
	SharedBase     uint16 = 0x1F00

	sharedOffCmd     uint8 = 0
	sharedOffArg     uint8 = 1
	sharedOffStatus  uint8 = 2
	sharedOffDataLo  uint8 = 4
	sharedOffDataMid uint8 = 5
	sharedOffDataHi  uint8 = 6
)

func init() {
	engine.RegisterDesktopCoprocTick(stepDesktopFrame)
	engine.RegisterDesktopCoprocSubFrame(DesktopNextEventCycles, stepDesktopCycles)
}

type desktopProc struct {
	tickCh chan struct{}
	ackCh  chan struct{}
	stopCh chan struct{}
	doneCh chan struct{}
}

var (
	busMu              sync.Mutex
	desktopShared      [256]uint8
	desktopSharedDirty bool
	desktopData        []byte
	desktopBank        uint16
	desktopYMStat      uint8
	desktopTimerA      uint16
	desktopTimerB      uint8
	desktopCtrl27      uint8
	desktopAccA        uint32
	desktopAccB        uint32
	desktopYMObs       func(part, reg, val uint8)
	desktopPSGObs      func(val uint8)

	procMu     sync.Mutex
	activeProc *desktopProc
)

// SetDesktopWriteObserver installs optional callbacks invoked on every desktop YMWrite / PSGWrite.
// Passing nil clears the corresponding observer. Used by host parity tests and diagnostics.
func SetDesktopWriteObserver(ymFn func(part, reg, val uint8), psgFn func(val uint8)) {
	busMu.Lock()
	desktopYMObs = ymFn
	desktopPSGObs = psgFn
	busMu.Unlock()
}

// Stop terminates any active desktop/WASM worker goroutine cleanly and waits for it to exit.
func Stop() {
	procMu.Lock()
	p := activeProc
	activeProc = nil
	procMu.Unlock()
	if p != nil {
		close(p.stopCh)
		<-p.doneCh
	}
}

// Launch stops any previously launched desktop/WASM worker, clears shared memory and timers,
// and starts entry in a lockstep goroutine that mirrors Mega Drive Z80 lifecycle cleanly.
func Launch(entry func()) {
	Stop()
	busMu.Lock()
	desktopShared = [256]uint8{}
	desktopSharedDirty = false
	desktopBank = 0
	desktopYMStat = 0
	desktopTimerA = 0
	desktopTimerB = 0
	desktopCtrl27 = 0
	desktopAccA = 0
	desktopAccB = 0
	busMu.Unlock()

	if entry == nil {
		return
	}
	p := &desktopProc{
		tickCh: make(chan struct{}),
		ackCh:  make(chan struct{}),
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	procMu.Lock()
	activeProc = p
	procMu.Unlock()

	go func() {
		defer close(p.doneCh)
		entry()
	}()

	select {
	case <-p.ackCh:
	case <-p.doneCh:
	}
}

// Running signals completion of the current worker iteration and waits in lockstep for
// the next host command or hardware timer tick, returning false on Stop/relaunch.
func Running() bool {
	procMu.Lock()
	p := activeProc
	procMu.Unlock()
	if p == nil {
		return false
	}
	select {
	case p.ackCh <- struct{}{}:
	case <-p.stopCh:
		return false
	}
	select {
	case <-p.stopCh:
		return false
	case <-p.tickCh:
		return true
	}
}

func pulseDesktopProc() {
	procMu.Lock()
	p := activeProc
	procMu.Unlock()
	if p == nil {
		return
	}
	select {
	case p.tickCh <- struct{}{}:
		select {
		case <-p.ackCh:
		case <-p.doneCh:
		}
	case <-p.doneCh:
	}
}

func timerPeriodsLocked() (periodA, periodB uint32) {
	periodA = uint32(144) * uint32(1024-uint32(desktopTimerA&0x3FF))
	if periodA == 0 {
		periodA = 144
	}
	periodB = uint32(2304) * uint32(256-uint32(desktopTimerB))
	if periodB == 0 {
		periodB = 2304
	}
	return periodA, periodB
}

// DesktopNextEventCycles returns the YM2612 clock cycles (0..maxCycles) until the next enabled
// Timer A or Timer B overflow (or 0 if a non-doorbell host shared-memory write is pending wakeup).
// Returns maxCycles if no desktop worker is active or no event occurs within maxCycles.
func DesktopNextEventCycles(maxCycles uint32) uint32 {
	procMu.Lock()
	hasProc := activeProc != nil
	procMu.Unlock()
	if !hasProc {
		return maxCycles
	}

	busMu.Lock()
	defer busMu.Unlock()

	if desktopSharedDirty {
		return 0
	}
	periodA, periodB := timerPeriodsLocked()
	step := maxCycles
	if (desktopCtrl27 & 0x05) == 0x05 {
		var needA uint32
		if desktopAccA < periodA {
			needA = periodA - desktopAccA
		}
		if needA < step {
			step = needA
		}
	}
	if (desktopCtrl27 & 0x0A) == 0x0A {
		var needB uint32
		if desktopAccB < periodB {
			needB = periodB - desktopAccB
		}
		if needB < step {
			step = needB
		}
	}
	return step
}

func advanceOverdueDesktopTimers(tickFn func()) {
	busMu.Lock()
	periodA, periodB := timerPeriodsLocked()
	fired := false
	if (desktopCtrl27&0x01) != 0 && desktopAccA >= periodA {
		desktopAccA -= periodA
		if (desktopCtrl27 & 0x04) != 0 {
			desktopYMStat |= 0x01
			fired = true
		}
	}
	if (desktopCtrl27&0x02) != 0 && desktopAccB >= periodB {
		desktopAccB -= periodB
		if (desktopCtrl27 & 0x08) != 0 {
			desktopYMStat |= 0x02
			fired = true
		}
	}
	busMu.Unlock()
	if fired && tickFn != nil {
		tickFn()
	}
}

func stepDesktopCycles(cycles uint32) {
	procMu.Lock()
	hasProc := activeProc != nil
	procMu.Unlock()
	if !hasProc {
		return
	}

	busMu.Lock()
	dirty := desktopSharedDirty
	desktopSharedDirty = false
	busMu.Unlock()
	if dirty {
		pulseDesktopProc()
	}

	if cycles == 0 {
		advanceOverdueDesktopTimers(pulseDesktopProc)
		return
	}
	AdvanceDesktopTimersCycles(cycles, pulseDesktopProc)
}

func stepDesktopFrame() {
	stepDesktopCycles(127841)
}

// BindData shares an immutable host data blob with the desktop/WASM worker.
func BindData(data string) {
	busMu.Lock()
	desktopData = []byte(data)
	desktopShared[sharedOffDataLo] = 0
	desktopShared[sharedOffDataMid] = 0
	desktopShared[sharedOffDataHi] = 0
	busMu.Unlock()
}

// Send posts (cmd, arg) to the shared command header and wakes the desktop/WASM worker in lockstep.
func Send(cmd, arg uint8) {
	busMu.Lock()
	desktopShared[sharedOffArg] = arg
	desktopShared[sharedOffCmd] = cmd
	desktopSharedDirty = false
	busMu.Unlock()
	pulseDesktopProc()
}

// Status returns the worker's latest published status byte.
func Status() uint8 {
	busMu.Lock()
	st := desktopShared[sharedOffStatus]
	busMu.Unlock()
	return st
}

// PutByte writes one byte from the host to the 256-byte shared memory window.
// Writing the command/ring-head doorbell byte at offset 0 wakes the desktop/WASM worker
// in lockstep (matching Send), while writes to other offsets mark shared memory dirty so
// the worker still wakes on the next audio tick even when YM2612 timers are disabled.
func PutByte(off uint8, val uint8) {
	busMu.Lock()
	desktopShared[off] = val
	if off == sharedOffCmd {
		desktopSharedDirty = false
	} else {
		desktopSharedDirty = true
	}
	busMu.Unlock()
	if off == sharedOffCmd {
		pulseDesktopProc()
	}
}

// GetByte reads one byte from the 256-byte shared memory window on the host.
func GetByte(off uint8) uint8 {
	return LoadByte(off)
}

// PendingCmd returns the current pending host command byte (0 when idle).
func PendingCmd() uint8 {
	return LoadByte(sharedOffCmd)
}

// CmdArg returns the argument byte accompanying the current host command.
func CmdArg() uint8 {
	return LoadByte(sharedOffArg)
}

// AckCmd publishes status to the host and clears the pending command doorbell to 0.
func AckCmd(status uint8) {
	busMu.Lock()
	desktopShared[sharedOffStatus] = status
	desktopShared[sharedOffCmd] = 0
	busMu.Unlock()
}

// BoundDataOffset returns the low 15-bit offset of the data blob bound via BindData (0 on desktop).
func BoundDataOffset() uint16 {
	return 0
}

// BoundDataBank returns the starting 32 KB bank index of the data blob bound via BindData (0 on desktop).
func BoundDataBank() uint16 {
	return 0
}

// AdvanceDesktopTimers advances YM2612 Timer A & Timer B by one 60 Hz NTSC frame (~127,841 YM2612 clock cycles)
// and invokes tickFn once per timer overflow event in chronological order, matching real YM2612 hardware timing.
func AdvanceDesktopTimers(tickFn func()) {
	AdvanceDesktopTimersCycles(127841, tickFn)
}

// AdvanceDesktopTimersCycles advances YM2612 Timer A & Timer B by the given number of YM2612 clock cycles
// (7.670454 MHz NTSC master / 7) and invokes tickFn once per timer overflow event in chronological order.
func AdvanceDesktopTimersCycles(cycles uint32, tickFn func()) {
	rem := cycles
	for rem > 0 {
		busMu.Lock()
		periodA, periodB := timerPeriodsLocked()
		needA := uint32(0xFFFFFFFF)
		if (desktopCtrl27 & 0x01) != 0 {
			if desktopAccA >= periodA {
				needA = 0
			} else {
				needA = periodA - desktopAccA
			}
		}
		needB := uint32(0xFFFFFFFF)
		if (desktopCtrl27 & 0x02) != 0 {
			if desktopAccB >= periodB {
				needB = 0
			} else {
				needB = periodB - desktopAccB
			}
		}
		step := rem
		if needA < step {
			step = needA
		}
		if needB < step {
			step = needB
		}
		if (desktopCtrl27 & 0x01) != 0 {
			desktopAccA += step
		}
		if (desktopCtrl27 & 0x02) != 0 {
			desktopAccB += step
		}
		rem -= step

		fired := false
		if (desktopCtrl27&0x01) != 0 && desktopAccA >= periodA {
			desktopAccA -= periodA
			if (desktopCtrl27 & 0x04) != 0 {
				desktopYMStat |= 0x01
				fired = true
			}
		}
		if (desktopCtrl27&0x02) != 0 && desktopAccB >= periodB {
			desktopAccB -= periodB
			if (desktopCtrl27 & 0x08) != 0 {
				desktopYMStat |= 0x02
				fired = true
			}
		}
		busMu.Unlock()

		if fired && tickFn != nil {
			tickFn()
		}
	}
}

func Read8(addr uint16) uint8 {
	if addr >= 0x4000 && addr <= 0x4003 {
		return YMStatus()
	}
	if addr >= SharedBase && addr <= 0x1FFF {
		return LoadByte(uint8(addr - SharedBase))
	}
	if addr >= DataWindowBase {
		return ReadData8(addr & 0x7FFF)
	}
	return 0xFF
}

func Write8(addr uint16, val uint8) {
	if addr == PSGPort {
		PSGWrite(val)
		return
	}
	if addr >= SharedBase && addr <= 0x1FFF {
		StoreByte(uint8(addr-SharedBase), val)
	}
}

func YMStatus() uint8 {
	busMu.Lock()
	st := desktopYMStat
	busMu.Unlock()
	return st
}

func YMWait() {}

func YMWrite(part, regAddr, val uint8) {
	var ymObs func(part, reg, val uint8)
	busMu.Lock()
	if (part & 1) == 0 {
		switch regAddr {
		case 0x24:
			desktopTimerA = (desktopTimerA & 0x0003) | (uint16(val) << 2)
		case 0x25:
			desktopTimerA = (desktopTimerA & 0x03FC) | uint16(val&3)
		case 0x26:
			desktopTimerB = val
		case 0x27:
			if (val & 0x10) != 0 {
				desktopYMStat &^= 0x01
			}
			if (val & 0x20) != 0 {
				desktopYMStat &^= 0x02
			}
			if (desktopCtrl27&0x01) == 0 && (val&0x01) != 0 {
				desktopAccA = 0
			}
			if (desktopCtrl27&0x02) == 0 && (val&0x02) != 0 {
				desktopAccB = 0
			}
			desktopCtrl27 = val
		}
	}
	ymObs = desktopYMObs
	busMu.Unlock()
	if ymObs != nil {
		ymObs(part&1, regAddr, val)
	}
	engine.DesktopWriteYM2612Reg(part&1, regAddr, val)
}

// YMWriteOpRun streams count bytes from the active 32 KB bank window starting at dataOff
// into consecutive YM2612 operator registers (startReg, startReg+4, ...) on part (0 or 1).
func YMWriteOpRun(part, startReg, count uint8, dataOff uint16) {
	regAddr := startReg
	off := dataOff
	for i := uint8(0); i < count; i++ {
		YMWrite(part, regAddr, ReadData8(off))
		regAddr += 4
		off++
	}
}

// YMWriteFill writes val to count YM2612 registers (startReg, startReg+step, ...) on part (0 or 1).
func YMWriteFill(part, startReg, step, count, val uint8) {
	regAddr := startReg
	for i := uint8(0); i < count; i++ {
		YMWrite(part, regAddr, val)
		regAddr += step
	}
}

func PSGWrite(val uint8) {
	busMu.Lock()
	psgObs := desktopPSGObs
	busMu.Unlock()
	if psgObs != nil {
		psgObs(val)
	}
	engine.DesktopWritePSGRaw(val)
}

func SetDataBank(bank uint16) {
	busMu.Lock()
	desktopBank = bank & 0x1FF
	busMu.Unlock()
}

func ReadData8(off uint16) uint8 {
	busMu.Lock()
	idx := (uint32(desktopBank) << 15) | uint32(off&0x7FFF)
	var v uint8 = 0xFF
	if int(idx) < len(desktopData) {
		v = desktopData[idx]
	}
	busMu.Unlock()
	return v
}

// ReadData16 reads one little-endian uint16 from the active 32 KB bound-data bank window (off 0..0x7FFE).
func ReadData16(off uint16) uint16 {
	return uint16(ReadData8(off)) | (uint16(ReadData8(off+1)) << 8)
}

func LoadByte(off uint8) uint8 {
	busMu.Lock()
	v := desktopShared[off]
	busMu.Unlock()
	return v
}

func StoreByte(off uint8, val uint8) {
	busMu.Lock()
	desktopShared[off] = val
	busMu.Unlock()
}

func DisableIRQ() {}
func EnableIRQ()  {}
func Nop()        {}
