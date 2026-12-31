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

//go:build chibiten_console && chibiten_cpu_sh2

package pwm

import (
	"github.com/danicat/chibiten/internal/hal/m32x"
	"github.com/danicat/chibiten/internal/hal/reg"
)

const (
	// pwmRingCap is the power-of-2 capacity in stereo sample pairs (~93 ms at 22 kHz).
	pwmRingCap  = 2048
	pwmRingMask = pwmRingCap - 1
)

// Static double-buffer SDRAM backing store (accessed uncached via 0x26xxxxxx)
// plus a 2048-pair ring buffer decoupling CPU frame rate from 60 Hz DMAC swaps.
var (
	pwmDMABuf   [2*int(MaxHalfFrames)*4 + 4]byte
	pwmRing     [pwmRingCap]uint32
	pwmRingHead uint32
	pwmRingTail uint32
	pwmHalfLen  uint16
	pwmFeeder   m32x.PWMDMACFeeder
)

func servicePWMDMAC() bool {
	if !pwmFeeder.Service() {
		return false
	}
	// Refill the just-completed buffer (now the back buffer) from pwmRing
	// so it is ready before the next DMAC Channel 1 transfer finishes.
	pwmRingHead = pwmFeeder.FillBackBufferFromRing(pwmRing[:], pwmRingHead, pwmRingTail, pwmRingMask)
	return true
}

// handlePWMIRQ is the SH-2 DMAC Channel 1 / PWM / VBlank interrupt handler invoked
// by the ROM vector trampoline (vectors 67, 70, and 72) to swap the double-buffered
// SDRAM ring with zero polling latency.
//
//go:noinline
func handlePWMIRQ() {
	m32x.ClearSH2PWMIRQ()
	m32x.ClearSH2VBlankIRQ()
	if !pwmFeeder.Running() {
		return
	}
	// Loop 1..1 keeps handlePWMIRQ non-inlined by the IR inliner so its symbol
	// is always present for ROM vector table trampoline wiring.
	for i := 0; i < 1; i++ {
		servicePWMDMAC()
	}
}

func platformInit(sampleRate uint32, _ uint16) error {
	half := uint16(sampleRate / 60)
	if half == 0 {
		half = 1
	}
	if half > MaxHalfFrames {
		half = MaxHalfFrames
	}
	rawAddr := reg.BytesDataAddr(pwmDMABuf[:])
	aligned := (rawAddr + 3) &^ 3
	buf0 := m32x.ToUncachedSDRAM(aligned)
	buf1 := buf0 + uint32(half)*4

	pwmHalfLen = half
	pwmRingHead = 0
	pwmRingTail = 0

	pwmFeeder.EnableDMACIRQ(m32x.SH2DMAC1IRQVector)
	if err := pwmFeeder.Init(sampleRate, buf0, buf1, half); err != nil {
		return err
	}

	// Enable 32X VBlank IRQ (Vector 70) in addition to DMAC1 TE IRQ (Vector 72)
	// so 60 Hz double-buffer swaps never stall during multi-VBlank SH-2 rendering.
	m32x.ClearSH2VBlankIRQ()
	mask := reg.Read16(m32x.SH2IntMask)
	reg.Write16(m32x.SH2IntMask, mask|m32x.SH2IntMaskVBlank)

	// Keep handlePWMIRQ symbol live (pwmHalfLen is a mutable global so the
	// compiler cannot constant-fold this branch away).
	if pwmHalfLen == 0xFFFF {
		handlePWMIRQ()
	}
	reg.EnableInterrupts()
	return nil
}

func platformSubmit(samples []int16, vol uint8) int {
	if !pwmFeeder.Running() {
		return 0
	}
	pairs := len(samples) / 2
	cycle := pwmFeeder.Cycle()
	accepted := 0
	reg.DisableInterrupts()
	tail := pwmRingTail
	for i := 0; i < pairs; i++ {
		if (tail - pwmRingHead) >= pwmRingCap {
			break
		}
		l := m32x.EncodePWMSample(m32x.ScalePWMSample(samples[i*2], vol), cycle)
		r := m32x.EncodePWMSample(m32x.ScalePWMSample(samples[i*2+1], vol), cycle)
		pwmRing[tail&pwmRingMask] = m32x.PackPWMStereoWord(l, r)
		tail++
		accepted++
	}
	pwmRingTail = tail
	if !pwmFeeder.BackBufferReady() && (pwmRingTail-pwmRingHead) >= uint32(pwmHalfLen) {
		pwmRingHead = pwmFeeder.FillBackBufferFromRing(pwmRing[:], pwmRingHead, pwmRingTail, pwmRingMask)
	}
	servicePWMDMAC()
	reg.EnableInterrupts()
	return accepted
}

func platformSetVolume(_ uint8) {}

func platformService() bool {
	if !pwmFeeder.Running() {
		return false
	}
	reg.DisableInterrupts()
	swapped := servicePWMDMAC()
	reg.EnableInterrupts()
	return swapped
}

func platformQueued() int {
	if !pwmFeeder.Running() {
		return 0
	}
	return int(pwmRingTail - pwmRingHead)
}

func platformStop() {
	pwmFeeder.Stop()
	mask := reg.Read16(m32x.SH2IntMask)
	reg.Write16(m32x.SH2IntMask, mask&^m32x.SH2IntMaskVBlank)
	m32x.ClearSH2VBlankIRQ()
}
