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

package hw32x

import "github.com/danicat/chibiten/internal/hal/m32x"

// SH-2 PWM register (0x20004030-0x20004038) and SH7604 on-chip DMAC constants.
const (
	SH2PWMCycle = m32x.SH2PWMCycle
	SH2PWML     = m32x.SH2PWML
	SH2PWMR     = m32x.SH2PWMR
	SH2PWMMono  = m32x.SH2PWMMono

	PWMCtrlLMDOff    = m32x.PWMCtrlLMDOff
	PWMCtrlLMDLeft   = m32x.PWMCtrlLMDLeft
	PWMCtrlLMDRight  = m32x.PWMCtrlLMDRight
	PWMCtrlRMDOff    = m32x.PWMCtrlRMDOff
	PWMCtrlRMDRight  = m32x.PWMCtrlRMDRight
	PWMCtrlRMDLeft   = m32x.PWMCtrlRMDLeft
	PWMCtrlStereo    = m32x.PWMCtrlStereo
	PWMCtrlRTP       = m32x.PWMCtrlRTP
	PWMCtrlTMShift   = m32x.PWMCtrlTMShift
	PWMCtrlTMMask    = m32x.PWMCtrlTMMask
	PWMCycleMin      = m32x.PWMCycleMin
	PWMCycleMax      = m32x.PWMCycleMax
	PWMCycleMask     = m32x.PWMCycleMask
	PWMFIFODepth     = m32x.PWMFIFODepth
	PWMFIFOEmptyFlag = m32x.PWMFIFOEmptyFlag
	PWMFIFOFullFlag  = m32x.PWMFIFOFullFlag

	SH2DMACDRCR0   = m32x.SH2DMACDRCR0
	SH2DMACDRCR1   = m32x.SH2DMACDRCR1
	SH2DMACSAR0    = m32x.SH2DMACSAR0
	SH2DMACDAR0    = m32x.SH2DMACDAR0
	SH2DMACTCR0    = m32x.SH2DMACTCR0
	SH2DMACCHCR0   = m32x.SH2DMACCHCR0
	SH2DMACSAR1    = m32x.SH2DMACSAR1
	SH2DMACDAR1    = m32x.SH2DMACDAR1
	SH2DMACTCR1    = m32x.SH2DMACTCR1
	SH2DMACCHCR1   = m32x.SH2DMACCHCR1
	SH2DMACVCRDMA0 = m32x.SH2DMACVCRDMA0
	SH2DMACVCRDMA1 = m32x.SH2DMACVCRDMA1
	SH2DMACDMAOR   = m32x.SH2DMACDMAOR

	DMACCHCRDE         = m32x.DMACCHCRDE
	DMACCHCRTE         = m32x.DMACCHCRTE
	DMACCHCRIE         = m32x.DMACCHCRIE
	DMACCHCRAR         = m32x.DMACCHCRAR
	DMACCHCRTSByte     = m32x.DMACCHCRTSByte
	DMACCHCRTSWord     = m32x.DMACCHCRTSWord
	DMACCHCRTSLong     = m32x.DMACCHCRTSLong
	DMACCHCRSMFixed    = m32x.DMACCHCRSMFixed
	DMACCHCRSMInc      = m32x.DMACCHCRSMInc
	DMACCHCRDMFixed    = m32x.DMACCHCRDMFixed
	DMACCHCRDMInc      = m32x.DMACCHCRDMInc
	DMACDMAORDME       = m32x.DMACDMAORDME
	DMACCHCR1PWMStereo = m32x.DMACCHCR1PWMStereo
)

// PWMConfig configures the stereo 32X PWM audio generator.
type PWMConfig = m32x.PWMConfig

// PWMDMACFeeder drives stereo 32X PWM via SH-2 DMAC Channel 1 double buffering.
type PWMDMACFeeder = m32x.PWMDMACFeeder

// PWM sentinel errors.
var (
	ErrInvalidPWMRate   = m32x.ErrInvalidPWMRate
	ErrInvalidPWMBuf    = m32x.ErrInvalidPWMBuf
	ErrInvalidPWMFrames = m32x.ErrInvalidPWMFrames
)

func PWMCycleForRate(sampleRate uint32) uint16          { return m32x.PWMCycleForRate(sampleRate) }
func PWMSampleRateForCycle(cycle uint16) uint32         { return m32x.PWMSampleRateForCycle(cycle) }
func PWMCenterValue(cycle uint16) uint16                { return m32x.PWMCenterValue(cycle) }
func ScalePWMSample(sample int16, vol uint8) int16      { return m32x.ScalePWMSample(sample, vol) }
func EncodePWMSample(sample int16, cycle uint16) uint16 { return m32x.EncodePWMSample(sample, cycle) }
func PackPWMStereoWord(left, right uint16) uint32       { return m32x.PackPWMStereoWord(left, right) }
func ConfigurePWM(cfg PWMConfig)                        { m32x.ConfigurePWM(cfg) }
func ReadPWMCtrl() uint16                               { return m32x.ReadPWMCtrl() }
func ReadPWMCycle() uint16                              { return m32x.ReadPWMCycle() }
func WritePWML(pulse uint16)                            { m32x.WritePWML(pulse) }
func WritePWMR(pulse uint16)                            { m32x.WritePWMR(pulse) }
func WritePWMMono(pulse uint16)                         { m32x.WritePWMMono(pulse) }
func WritePWMStereo(left, right uint16)                 { m32x.WritePWMStereo(left, right) }
func PWMFIFOFull() bool                                 { return m32x.PWMFIFOFull() }
func PWMFIFOEmpty() bool                                { return m32x.PWMFIFOEmpty() }
func EnableSH2PWMIRQ()                                  { m32x.EnableSH2PWMIRQ() }
func DisableSH2PWMIRQ()                                 { m32x.DisableSH2PWMIRQ() }
func ClearSH2PWMIRQ()                                   { m32x.ClearSH2PWMIRQ() }
func SubmitPWM(lrSamples []uint16) (int, error)         { return m32x.SubmitPWM(lrSamples) }
