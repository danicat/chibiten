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

package render

// PWMFramePairs is the exact number of stereo sample pairs per 60 Hz NTSC frame at 11,025 Hz.
const (
	PWMSampleRateHz = uint32(11025)
	PWMFramePairs   = 184
	PWMFrameSamples = PWMFramePairs * 2
)

// 64-entry full-scale signed sine table (-32767..+32767) for zero-float SH-2 PWM synthesis.
var pwmSin64 = [64]int16{
	0, 3212, 6393, 9512, 12539, 15446, 18204, 20787,
	23170, 25329, 27245, 28898, 30273, 31356, 32137, 32609,
	32767, 32609, 32137, 31356, 30273, 28898, 27245, 25329,
	23170, 20787, 18204, 15446, 12539, 9512, 6393, 3212,
	0, -3212, -6393, -9512, -12539, -15446, -18204, -20787,
	-23170, -25329, -27245, -28898, -30273, -31356, -32137, -32609,
	-32767, -32609, -32137, -31356, -30273, -28898, -27245, -25329,
	-23170, -20787, -18204, -15446, -12539, -9512, -6393, -3212,
}

// PWMSynthState holds persistent phase accumulators for glitch-free stereo PWM
// synthesis across consecutive 60 Hz frames on both SH-2 hardware and Desktop.
type PWMSynthState struct {
	phaseL   uint32
	phaseR   uint32
	phaseSub uint32
}

// 16.16 fixed-point phase steps per 11,025 Hz sample (table length = 64 -> 1 cycle = 64<<16).
// Musical A-minor / C-major chord tones across the 4 showcase acts.
var pwmChordStepL = [4][4]uint32{
	{83790, 99644, 125544, 167580},  // Act 0: A3, C4, E4, A4
	{99644, 125544, 149298, 199288}, // Act 1: C4, E4, G4, C5
	{111848, 133010, 167580, 199288}, // Act 2: D4, F4, A4, C5
	{125544, 149298, 187888, 223696}, // Act 3: E4, G4, B4, D5
}

var pwmChordStepR = [4][4]uint32{
	{125544, 149298, 167580, 251088}, // Act 0: E4, G4, A4, E5
	{149298, 187888, 199288, 298596}, // Act 1: G4, B4, C5, G5
	{167580, 199288, 223696, 298596}, // Act 2: A4, C5, D5, G5
	{187888, 223696, 251088, 335160}, // Act 3: B4, D5, E5, A5
}

// SynthesizePWMFrame generates 368 interleaved stereo int16 samples (1 NTSC 60 Hz
// frame at 22,050 Hz) with smooth L/R stereo panning, harmonic chord motion, and
// a punchy stereo sub-pulse synced to tick and act.
func (s *PWMSynthState) SynthesizePWMFrame(tick uint32, act uint16, dst *[PWMFrameSamples]int16) {
	a := int(act & 3)
	stepIdx := int((tick >> 4) & 3)
	incL := pwmChordStepL[a][stepIdx]
	incR := pwmChordStepR[a][stepIdx]
	incSub := incL >> 1

	// Smooth stereo pan LFO (~2.1 s cycle): panR in [96..224], panL = 320 - panR.
	lfo := int32(pwmSin64[(tick>>1)&63]) >> 8 // -128..+127
	panR := int32(160) + ((lfo * 64) >> 7)
	panL := int32(320) - panR

	// Beat envelope for stereo sub-kick accent every 30 frames (2 Hz).
	beatPhase := tick % 30
	subGain := int32(56)
	if beatPhase < 6 {
		subGain = int32(180 - beatPhase*24)
	}

	pL := s.phaseL
	pR := s.phaseR
	pSub := s.phaseSub

	for i := 0; i < PWMFramePairs; i++ {
		wL := int32(pwmSin64[(pL>>16)&63])
		wR := int32(pwmSin64[(pR>>16)&63])
		wSub := int32(pwmSin64[(pSub>>16)&63])

		// Mix primary stereo voices with subtle crossfeed and stereo sub-pulse.
		outL := ((wL * panL) >> 9) + ((wR * 36) >> 9) + ((wSub * subGain) >> 9)
		outR := ((wR * panR) >> 9) + ((wL * 36) >> 9) + ((wSub * subGain) >> 9)

		if outL > 30000 {
			outL = 30000
		} else if outL < -30000 {
			outL = -30000
		}
		if outR > 30000 {
			outR = 30000
		} else if outR < -30000 {
			outR = -30000
		}
		dst[i*2] = int16(outL)
		dst[i*2+1] = int16(outR)

		pL += incL
		pR += incR
		pSub += incSub
	}

	s.phaseL = pL
	s.phaseR = pR
	s.phaseSub = pSub
}
