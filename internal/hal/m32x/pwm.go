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

package m32x

import "github.com/danicat/chibiten/internal/hal/reg"

// Sega 32X PWM Control register bits (0x20004030 / 0xA15130) and FIFO status flags.
const (
	PWMCtrlLMDOff    uint16 = 0 << 0 // Left channel off
	PWMCtrlLMDLeft   uint16 = 1 << 0 // Left FIFO -> Left output
	PWMCtrlLMDRight  uint16 = 2 << 0 // Right FIFO -> Left output
	PWMCtrlRMDOff    uint16 = 0 << 2 // Right channel off
	PWMCtrlRMDRight  uint16 = 1 << 2 // Right FIFO -> Right output
	PWMCtrlRMDLeft   uint16 = 2 << 2 // Left FIFO -> Right output
	PWMCtrlStereo    uint16 = PWMCtrlLMDLeft | PWMCtrlRMDRight
	PWMCtrlRTP       uint16 = 1 << 7 // PWM DREQ1 request to SH-2 DMAC Channel 1
	PWMCtrlTMShift   uint16 = 8      // Bits 11..8: Timer interval (1..15, 0 = 16 cycles)
	PWMCtrlTMMask    uint16 = 0x0F00
	PWMCycleMin      uint16 = 16
	PWMCycleMax      uint16 = 4095
	PWMCycleMask     uint16 = 0x0FFF
	PWMFIFODepth            = 4
	PWMFIFOEmptyFlag uint16 = 1 << 14 // Read-only: FIFO empty
	PWMFIFOFullFlag  uint16 = 1 << 15 // Read-only: FIFO full
)

// Hitachi SH7604 (SH-2) on-chip DMAC Channel 1 registers used for PWM DREQ1 transfers.
const (
	SH2DMACDRCR1   uint32 = 0xFFFFFE72 // DMA Request/Response Selection 1 (8-bit, 0 = external DREQ1)
	SH2DMACSAR1    uint32 = 0xFFFFFF90 // Channel 1 Source Address (32-bit)
	SH2DMACDAR1    uint32 = 0xFFFFFF94 // Channel 1 Destination Address (32-bit)
	SH2DMACTCR1    uint32 = 0xFFFFFF98 // Channel 1 Transfer Count (32-bit)
	SH2DMACCHCR1   uint32 = 0xFFFFFF9C // Channel 1 Control (32-bit)
	SH2DMACVCRDMA1 uint32 = 0xFFFFFFA8 // Channel 1 Vector Number (32-bit)
	SH2DMACDMAOR   uint32 = 0xFFFFFFB0 // DMA Operation Register (32-bit)
	SH2INTCIPRA    uint32 = 0xFFFFFEE2 // INTC Interrupt Priority A (16-bit, bits 11..8 = DMAC priority)

	SH2PWMIRQVector   uint8  = 67     // IRL 6 external autovector (32X PWM IRQ)
	SH2DMAC1IRQVector uint8  = 72     // Programmable VCRDMA1 vector for DMAC Channel 1 TE IRQ
	SH2INTCDMACPrio   uint16 = 0x0A00 // DMAC interrupt priority level 10 in IPRA bits 11..8

	// SH7604 DMAC CHCR control bits.
	DMACCHCRDE      uint32 = 1 << 0  // DMA Enable
	DMACCHCRTE      uint32 = 1 << 1  // Transfer End flag
	DMACCHCRIE      uint32 = 1 << 2  // Interrupt Enable on TE
	DMACCHCRAR      uint32 = 1 << 9  // Auto-Request (0 = external DREQ, 1 = auto)
	DMACCHCRTSByte  uint32 = 0 << 10 // 8-bit transfer
	DMACCHCRTSWord  uint32 = 1 << 10 // 16-bit word transfer
	DMACCHCRTSLong  uint32 = 2 << 10 // 32-bit longword transfer (L+R pair to 0x20004034)
	DMACCHCRSMFixed uint32 = 0 << 12 // Source address fixed
	DMACCHCRSMInc   uint32 = 1 << 12 // Source address incremented
	DMACCHCRDMFixed uint32 = 0 << 14 // Destination address fixed
	DMACCHCRDMInc   uint32 = 1 << 14 // Destination address incremented

	// SH7604 DMAC DMAOR control bits.
	DMACDMAORDME uint32 = 1 << 0 // DMA Master Enable

	// Standard CHCR1 value for stereo 32-bit PWM DREQ1 transfers (SM=Inc, DM=Fixed, TS=Long, AR=0, DE=1).
	DMACCHCR1PWMStereo uint32 = DMACCHCRSMInc | DMACCHCRTSLong | DMACCHCRDE
)

// PWM sentinel errors.
var (
	ErrInvalidPWMRate   error = StaticError("m32x: invalid PWM sample rate")
	ErrInvalidPWMBuf    error = StaticError("m32x: PWM DMA buffers must be 4-byte aligned in SDRAM")
	ErrInvalidPWMFrames error = StaticError("m32x: PWM DMA half-buffer frame count must be non-zero")
)

// PWMCycleForRate converts a target sample rate in Hz into the 12-bit 32X PWM
// cycle register value using NTSC SH-2 clock (23,011,360 Hz / (cycle - 1)).
func PWMCycleForRate(sampleRate uint32) uint16 {
	if sampleRate == 0 {
		return 1045 // ~22,041 Hz default
	}
	// Round(SH2ClockHz / sampleRate) + 1.
	div := (SH2ClockHz + (sampleRate >> 1)) / sampleRate
	cycle := div + 1
	if cycle < uint32(PWMCycleMin) {
		cycle = uint32(PWMCycleMin)
	}
	if cycle > uint32(PWMCycleMax) {
		cycle = uint32(PWMCycleMax)
	}
	return uint16(cycle)
}

// PWMSampleRateForCycle returns the exact hardware sample rate in Hz produced by cycle.
func PWMSampleRateForCycle(cycle uint16) uint32 {
	c := cycle & PWMCycleMask
	if c <= 1 {
		return 0
	}
	return SH2ClockHz / uint32(c-1)
}

// PWMCenterValue returns the DC-neutral 12-bit pulse width for cycle (cycle / 2).
func PWMCenterValue(cycle uint16) uint16 {
	c := cycle & PWMCycleMask
	if c < 2 {
		return 1
	}
	return c >> 1
}

// ScalePWMSample applies 8-bit unsigned volume (0..255) to a signed 16-bit PCM sample.
func ScalePWMSample(sample int16, vol uint8) int16 {
	if vol == 0 {
		return 0
	}
	if vol == 255 {
		return sample
	}
	return int16((int32(sample) * int32(vol)) >> 8)
}

// EncodePWMSample quantizes a signed 16-bit PCM sample [-32768..32767] into a
// valid 12-bit 32X PWM pulse width in [1 .. cycle-1] centered at cycle/2.
func EncodePWMSample(sample int16, cycle uint16) uint16 {
	c := cycle & PWMCycleMask
	if c < 4 {
		return 1
	}
	center := int32(c >> 1)
	maxAmp := center - 1
	if maxAmp < 1 {
		maxAmp = 1
	}
	scaled := (int32(sample) * maxAmp) >> 15
	pw := center + scaled
	if pw < 1 {
		pw = 1
	}
	maxPW := int32(c) - 1
	if pw > maxPW {
		pw = maxPW
	}
	return uint16(pw)
}

// PackPWMStereoWord packs 12-bit Left (high 16 bits) and Right (low 16 bits)
// pulse widths into one 32-bit big-endian longword for SH-2 DMAC Channel 1
// longword writes to SH2PWML (0x20004034).
func PackPWMStereoWord(left, right uint16) uint32 {
	return (uint32(left&PWMCycleMask) << 16) | uint32(right&PWMCycleMask)
}

// ConfigurePWM writes SH2PWMCycle (0x20004032) and SH2PWMCtrl (0x20004030).
func ConfigurePWM(cfg PWMConfig) {
	reg.Write16(SH2PWMCycle, cfg.Cycle&PWMCycleMask)
	reg.Write16(SH2PWMCtrl, cfg.Control)
}

// ReadPWMCtrl reads SH2PWMCtrl (0x20004030).
func ReadPWMCtrl() uint16 {
	return reg.Read16(SH2PWMCtrl)
}

// ReadPWMCycle reads SH2PWMCycle (0x20004032).
func ReadPWMCycle() uint16 {
	return reg.Read16(SH2PWMCycle)
}

// WritePWML writes one 12-bit pulse width into the Left PWM FIFO (0x20004034).
func WritePWML(pulse uint16) {
	reg.Write16(SH2PWML, pulse&PWMCycleMask)
}

// WritePWMR writes one 12-bit pulse width into the Right PWM FIFO (0x20004036).
func WritePWMR(pulse uint16) {
	reg.Write16(SH2PWMR, pulse&PWMCycleMask)
}

// WritePWMMono writes one 12-bit pulse width into both L/R PWM FIFOs (0x20004038).
func WritePWMMono(pulse uint16) {
	reg.Write16(SH2PWMMono, pulse&PWMCycleMask)
}

// WritePWMStereo writes one stereo (L, R) pulse-width pair to SH2PWML/SH2PWMR.
func WritePWMStereo(left, right uint16) {
	reg.Write16(SH2PWML, left&PWMCycleMask)
	reg.Write16(SH2PWMR, right&PWMCycleMask)
}

// PWMFIFOFull reports whether either the Left or Right PWM hardware FIFO is full.
func PWMFIFOFull() bool {
	return (reg.Read16(SH2PWMMono) & PWMFIFOFullFlag) != 0
}

// PWMFIFOEmpty reports whether both Left and Right PWM hardware FIFOs are empty.
func PWMFIFOEmpty() bool {
	return (reg.Read16(SH2PWMMono) & PWMFIFOEmptyFlag) != 0
}

// EnableSH2PWMIRQ enables PWM interrupts (PEN, bit 0) in SH2IntMask (0x20004000).
func EnableSH2PWMIRQ() {
	mask := reg.Read16(SH2IntMask)
	reg.Write16(SH2IntMask, mask|SH2IntMaskPWM)
}

// DisableSH2PWMIRQ disables PWM interrupts (PEN, bit 0) in SH2IntMask (0x20004000).
func DisableSH2PWMIRQ() {
	mask := reg.Read16(SH2IntMask)
	reg.Write16(SH2IntMask, mask&^SH2IntMaskPWM)
}

// ClearSH2PWMIRQ acknowledges a pending SH-2 PWM interrupt by writing SH2PWMClear (0x2000401C).
func ClearSH2PWMIRQ() {
	reg.Write16(SH2PWMClear, 0)
}

// SubmitPWM writes interleaved [L0, R0, L1, R1, ...] 12-bit pulse-width samples
// directly into the 32X PWM hardware FIFOs without overrunning when full.
// Returns the number of stereo pairs written.
func SubmitPWM(lrSamples []uint16) (int, error) {
	pairs := len(lrSamples) / 2
	written := 0
	for i := 0; i < pairs; i++ {
		if PWMFIFOFull() {
			break
		}
		WritePWMStereo(lrSamples[i*2], lrSamples[i*2+1])
		written++
	}
	return written, nil
}

// PWMDMACFeeder drives the Sega 32X stereo PWM hardware FIFOs via SH-2 DMAC
// Channel 1 and PWM DREQ1 from a double-buffered SDRAM ring.
//
// Each half-buffer holds halfFrames packed 32-bit stereo words ((L<<16)|R) in
// SDRAM (4-byte aligned). DMAC Channel 1 transfers one 32-bit stereo pair per
// PWM DREQ1 cycle directly to SH2PWML (0x20004034, which writes PWML and PWMR
// on the 16-bit 32X bus) with zero CPU polling overhead.
type PWMDMACFeeder struct {
	bufAddr       [2]uint32
	halfFrames    uint16
	cycle         uint16
	center        uint16
	sampleRate    uint32
	activeBuf     uint8
	backReady     bool
	running       bool
	enableDMACIRQ bool
	dmacVector    uint8
	swaps         uint32
	underruns     uint32
	overruns      uint32
}

func isValidPWMBufAddr(addr uint32) bool {
	if (addr & 3) != 0 {
		return false
	}
	return IsUncachedSDRAM(addr) || IsCachedSDRAM(addr)
}

// Init configures the 32X PWM hardware and SH-2 DMAC Channel 1 double-buffered
// ring feeder using two SDRAM buffers at buf0Addr and buf1Addr, each holding
// halfFrames stereo sample pairs (halfFrames * 4 bytes).
func (f *PWMDMACFeeder) Init(sampleRate uint32, buf0Addr, buf1Addr uint32, halfFrames uint16) error {
	if sampleRate < 4000 || sampleRate > 48000 {
		return ErrInvalidPWMRate
	}
	if halfFrames == 0 {
		return ErrInvalidPWMFrames
	}
	if !isValidPWMBufAddr(buf0Addr) || !isValidPWMBufAddr(buf1Addr) {
		return ErrInvalidPWMBuf
	}

	cycle := PWMCycleForRate(sampleRate)
	center := PWMCenterValue(cycle)
	f.bufAddr[0] = buf0Addr
	f.bufAddr[1] = buf1Addr
	f.halfFrames = halfFrames
	f.cycle = cycle
	f.center = center
	f.sampleRate = PWMSampleRateForCycle(cycle)
	f.activeBuf = 0
	f.backReady = false
	f.running = true
	f.swaps = 0
	f.underruns = 0
	f.overruns = 0

	// Prime both SDRAM half-buffers with DC center silence.
	f.fillSilence(0)
	f.fillSilence(1)

	// Configure PWM registers: stereo L/R, RTP=1 (DREQ1), TM=1 (1 cycle/DREQ).
	ConfigurePWM(PWMConfig{
		Cycle:   cycle,
		Control: PWMCtrlStereo | PWMCtrlRTP | (1 << PWMCtrlTMShift),
	})
	ClearSH2PWMIRQ()

	// Prime 1 stereo center sample so the hardware FIFO starts non-empty.
	WritePWMStereo(center, center)

	// Enable SH-2 DMAC master operation and external DREQ1 on Channel 1.
	reg.Write8(SH2DMACDRCR1, 0)
	reg.Write32(SH2DMACDMAOR, DMACDMAORDME)
	if f.enableDMACIRQ && f.dmacVector != 0 {
		reg.Write32(SH2DMACVCRDMA1, uint32(f.dmacVector))
		ipra := reg.Read16(SH2INTCIPRA)
		reg.Write16(SH2INTCIPRA, (ipra&^0x0F00)|SH2INTCDMACPrio)
	}
	f.armDMAC(0)
	return nil
}

// Stop halts SH-2 DMAC Channel 1 and disables PWM output.
func (f *PWMDMACFeeder) Stop() {
	reg.Write32(SH2DMACCHCR1, 0)
	reg.Write16(SH2PWMCtrl, 0)
	ClearSH2PWMIRQ()
	f.running = false
	f.backReady = false
}

// EnableDMACIRQ configures optional DMAC Channel 1 transfer-end interrupt vector.
func (f *PWMDMACFeeder) EnableDMACIRQ(vector uint8) {
	f.enableDMACIRQ = vector != 0
	f.dmacVector = vector
}

// Running reports whether the PWM DMAC feeder is currently active.
func (f *PWMDMACFeeder) Running() bool { return f.running }

// Cycle returns the programmed 12-bit PWM cycle value.
func (f *PWMDMACFeeder) Cycle() uint16 { return f.cycle }

// SampleRate returns the effective hardware PWM sample rate in Hz.
func (f *PWMDMACFeeder) SampleRate() uint32 { return f.sampleRate }

// ActiveBuffer returns the index (0 or 1) of the buffer currently being read by DMAC Channel 1.
func (f *PWMDMACFeeder) ActiveBuffer() uint8 { return f.activeBuf }

// BackBuffer returns the index (0 or 1) of the buffer safe for CPU refill.
func (f *PWMDMACFeeder) BackBuffer() uint8 { return f.activeBuf ^ 1 }

// BackBufferReady reports whether the back buffer has already been filled for the next swap.
func (f *PWMDMACFeeder) BackBufferReady() bool { return f.backReady }

// Swaps returns the total number of DMAC double-buffer swaps completed.
func (f *PWMDMACFeeder) Swaps() uint32 { return f.swaps }

// Underruns returns the number of buffer swaps where the producer had not yet filled the back buffer.
func (f *PWMDMACFeeder) Underruns() uint32 { return f.underruns }

// Overruns returns the number of WriteBackBuffer calls that overwrote an unconsumed back buffer.
func (f *PWMDMACFeeder) Overruns() uint32 { return f.overruns }

// WriteBackBuffer encodes interleaved stereo [L0, R0, ...] int16 samples with
// volume vol (0..255) into the inactive back buffer, padding any remaining
// tail with DC center silence, and marks the back buffer ready for DMAC swap.
// Returns the number of stereo pairs written from samples.
func (f *PWMDMACFeeder) WriteBackBuffer(samples []int16, vol uint8) int {
	if !f.running || f.halfFrames == 0 {
		return 0
	}
	if f.backReady {
		f.overruns++
	}
	back := f.activeBuf ^ 1
	dst := f.bufAddr[back]
	pairs := len(samples) / 2
	maxPairs := int(f.halfFrames)
	if pairs > maxPairs {
		pairs = maxPairs
	}
	cycle := f.cycle
	for i := 0; i < pairs; i++ {
		l := EncodePWMSample(ScalePWMSample(samples[i*2], vol), cycle)
		r := EncodePWMSample(ScalePWMSample(samples[i*2+1], vol), cycle)
		reg.Write32(dst+uint32(i)*4, PackPWMStereoWord(l, r))
	}
	silence := PackPWMStereoWord(f.center, f.center)
	for i := pairs; i < maxPairs; i++ {
		reg.Write32(dst+uint32(i)*4, silence)
	}
	f.backReady = true
	return pairs
}

// FillBackBufferFromRing drains up to halfFrames packed 32-bit stereo words
// from a power-of-2 ring buffer into the inactive back buffer, padding any
// remaining tail with DC center silence, marks the back buffer ready for DMAC
// swap, and returns the updated ring head index.
func (f *PWMDMACFeeder) FillBackBufferFromRing(ring []uint32, head, tail, mask uint32) uint32 {
	if !f.running || f.halfFrames == 0 {
		return head
	}
	dst := f.bufAddr[f.activeBuf^1]
	silence := PackPWMStereoWord(f.center, f.center)
	n := uint32(f.halfFrames)
	for i := uint32(0); i < n; i++ {
		w := silence
		if head != tail {
			w = ring[head&mask]
			head++
		}
		reg.Write32(dst+i*4, w)
	}
	f.backReady = true
	return head
}

// HandleIRQ services a PWM or DMAC Channel 1 interrupt: clears the PWM IRQ
// latch and, when DMAC Channel 1 Transfer End (TE) is set, swaps to the ready
// back buffer (or repeats center silence on underrun) and re-arms DMAC Channel 1.
// Returns true if a buffer swap occurred.
func (f *PWMDMACFeeder) HandleIRQ() bool {
	if !f.running {
		return false
	}
	ClearSH2PWMIRQ()
	return f.Service()
}

// Service checks SH-2 DMAC Channel 1 Transfer End (TE) and swaps the double
// buffer when the active half-buffer finishes transferring. Safe to call from
// either an ISR or a per-frame loop.
func (f *PWMDMACFeeder) Service() bool {
	if !f.running {
		return false
	}
	chcr := reg.Read32(SH2DMACCHCR1)
	if (chcr & DMACCHCRTE) == 0 {
		return false
	}
	if f.backReady {
		f.activeBuf ^= 1
		f.backReady = false
	} else {
		f.underruns++
		f.fillSilence(f.activeBuf)
	}
	f.swaps++
	f.armDMAC(f.activeBuf)
	return true
}

func (f *PWMDMACFeeder) fillSilence(bufIdx uint8) {
	dst := f.bufAddr[bufIdx&1]
	silence := PackPWMStereoWord(f.center, f.center)
	for i := uint16(0); i < f.halfFrames; i++ {
		reg.Write32(dst+uint32(i)*4, silence)
	}
}

func (f *PWMDMACFeeder) armDMAC(bufIdx uint8) {
	// Disable CH1 first (clears DE and allows safe SAR1/DAR1/TCR1/TE programming).
	reg.Write32(SH2DMACCHCR1, 0)
	reg.Write32(SH2DMACSAR1, f.bufAddr[bufIdx&1])
	reg.Write32(SH2DMACDAR1, SH2PWML)
	reg.Write32(SH2DMACTCR1, uint32(f.halfFrames))
	chcr := DMACCHCR1PWMStereo
	if f.enableDMACIRQ {
		chcr |= DMACCHCRIE
	}
	reg.Write32(SH2DMACCHCR1, chcr)
}
