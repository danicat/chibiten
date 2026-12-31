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
	pwmDMABuf     [2*int(MaxHalfFrames)*4 + 4]byte
	pwmRing       [pwmRingCap]uint32
	pwmRingHead   uint32
	pwmRingTail   uint32
	pwmBufAddr    [2]uint32
	pwmHalfLen    uint16
	pwmCycle      uint16
	pwmSilenceW   uint32
	pwmActiveBuf  uint8
	pwmRunning    bool
	pwmBackFilled bool
	pwmUnderruns  uint32
	pwmOverruns   uint32
)

func fillHalfFromRing(bufIdx uint8) {
	dst := pwmBufAddr[bufIdx&1]
	head := pwmRingHead
	tail := pwmRingTail
	avail := tail - head
	if avail == 0 {
		pwmUnderruns++
	}
	n := uint32(pwmHalfLen)
	for i := uint32(0); i < n; i++ {
		w := pwmSilenceW
		if head != tail {
			w = pwmRing[head&pwmRingMask]
			head++
		}
		reg.Write32(dst+i*4, w)
	}
	pwmRingHead = head
}

func armPWMDMAC(bufIdx uint8) {
	reg.Write32(m32x.SH2DMACCHCR1, 0)
	reg.Write32(m32x.SH2DMACSAR1, pwmBufAddr[bufIdx&1])
	reg.Write32(m32x.SH2DMACDAR1, m32x.SH2PWML)
	reg.Write32(m32x.SH2DMACTCR1, uint32(pwmHalfLen))
	reg.Write32(m32x.SH2DMACCHCR1, m32x.DMACCHCR1PWMStereo|m32x.DMACCHCRIE)
}

func servicePWMDMAC() bool {
	if !pwmRunning {
		return false
	}
	chcr := reg.Read32(m32x.SH2DMACCHCR1)
	if (chcr & m32x.DMACCHCRTE) == 0 {
		return false
	}
	// Swap to the already-filled back buffer and immediately re-arm DMAC Channel 1,
	// then refill the just-completed buffer from pwmRing for the next cycle.
	doneBuf := pwmActiveBuf
	pwmActiveBuf ^= 1
	armPWMDMAC(pwmActiveBuf)
	fillHalfFromRing(doneBuf)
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
	if !pwmRunning {
		return
	}
	// Loop 1..1 keeps handlePWMIRQ non-inlined by the IR inliner so its symbol
	// is always present for ROM vector table trampoline wiring.
	for i := 0; i < 1; i++ {
		servicePWMDMAC()
	}
}

func platformInit(sampleRate uint32, cycle uint16) error {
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

	center := m32x.PWMCenterValue(cycle)
	silence := m32x.PackPWMStereoWord(center, center)

	pwmBufAddr[0] = buf0
	pwmBufAddr[1] = buf1
	pwmHalfLen = half
	pwmCycle = cycle
	pwmSilenceW = silence
	pwmActiveBuf = 0
	pwmRingHead = 0
	pwmRingTail = 0
	pwmUnderruns = 0
	pwmOverruns = 0
	pwmBackFilled = false
	pwmRunning = true

	// Prime both uncached SDRAM half-buffers with DC center silence.
	for i := uint32(0); i < uint32(half); i++ {
		reg.Write32(buf0+i*4, silence)
		reg.Write32(buf1+i*4, silence)
	}

	// Configure 32X PWM hardware: stereo L/R, RTP=1 (DREQ1), TM=1.
	m32x.ConfigurePWM(m32x.PWMConfig{
		Cycle:   cycle,
		Control: m32x.PWMCtrlStereo | m32x.PWMCtrlRTP | (1 << m32x.PWMCtrlTMShift),
	})
	m32x.ClearSH2PWMIRQ()
	m32x.WritePWMStereo(center, center)

	// Enable SH-2 DMAC Channel 1 with external DREQ1 + Transfer-End IRQ (Vector 72),
	// plus 32X VBlank IRQ (Vector 70) so 60 Hz double-buffer swaps never stall even
	// during multi-VBlank SH-2 rendering passes.
	reg.Write8(m32x.SH2DMACDRCR1, 0)
	reg.Write32(m32x.SH2DMACDMAOR, m32x.DMACDMAORDME)
	reg.Write32(m32x.SH2DMACVCRDMA1, uint32(m32x.SH2DMAC1IRQVector))
	ipra := reg.Read16(m32x.SH2INTCIPRA)
	reg.Write16(m32x.SH2INTCIPRA, (ipra&^0x0F00)|m32x.SH2INTCDMACPrio)
	m32x.ClearSH2VBlankIRQ()
	mask := reg.Read16(m32x.SH2IntMask)
	reg.Write16(m32x.SH2IntMask, mask|m32x.SH2IntMaskVBlank)
	armPWMDMAC(0)

	// Keep handlePWMIRQ symbol live (pwmHalfLen is a mutable global so the
	// compiler cannot constant-fold this branch away).
	if pwmHalfLen == 0xFFFF {
		handlePWMIRQ()
	}
	reg.EnableInterrupts()
	return nil
}

func platformSubmit(samples []int16, vol uint8) int {
	if !pwmRunning {
		return 0
	}
	pairs := len(samples) / 2
	cycle := pwmCycle
	accepted := 0
	reg.DisableInterrupts()
	tail := pwmRingTail
	for i := 0; i < pairs; i++ {
		if (tail - pwmRingHead) >= pwmRingCap {
			pwmOverruns += uint32(pairs - i)
			break
		}
		l := m32x.EncodePWMSample(m32x.ScalePWMSample(samples[i*2], vol), cycle)
		r := m32x.EncodePWMSample(m32x.ScalePWMSample(samples[i*2+1], vol), cycle)
		pwmRing[tail&pwmRingMask] = m32x.PackPWMStereoWord(l, r)
		tail++
		accepted++
	}
	pwmRingTail = tail
	if !pwmBackFilled && (pwmRingTail-pwmRingHead) >= uint32(pwmHalfLen) {
		fillHalfFromRing(pwmActiveBuf ^ 1)
		pwmBackFilled = true
	}
	servicePWMDMAC()
	reg.EnableInterrupts()
	return accepted
}

func platformSetVolume(_ uint8) {}

func platformService() bool {
	if !pwmRunning {
		return false
	}
	reg.DisableInterrupts()
	swapped := servicePWMDMAC()
	reg.EnableInterrupts()
	return swapped
}

func platformQueued() int {
	if !pwmRunning {
		return 0
	}
	return int(pwmRingTail - pwmRingHead)
}

func platformStop() {
	reg.Write32(m32x.SH2DMACCHCR1, 0)
	reg.Write16(m32x.SH2PWMCtrl, 0)
	m32x.ClearSH2PWMIRQ()
	pwmRunning = false
}
