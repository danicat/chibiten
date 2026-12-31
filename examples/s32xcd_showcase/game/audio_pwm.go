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

package game

const (
	PWMSampleRateHz = 11025
	PWMFramePairs   = 184
	PWMFrameSamples = PWMFramePairs * 2
)

// PWMSynthState generates 11.025 kHz stereo PWM space-synth + laser SFX on Slave SH-2
// and Desktop Ebitengine identically.
type PWMSynthState struct {
	phaseL uint32
	phaseR uint32
	laserP uint32
}

var pwmArpStep = [8]uint32{
	0x04100000, // A3
	0x05180000, // C4
	0x06180000, // E4
	0x08200000, // A4
	0x07400000, // G4
	0x06180000, // E4
	0x05180000, // C4
	0x04900000, // B3
}

// SynthesizePWMFrame fills dst with 184 stereo int16 PCM sample pairs.
func (s *PWMSynthState) SynthesizePWMFrame(tick uint32, wave uint16, fireFlash uint16, dst *[PWMFrameSamples]int16) {
	idx := int(((tick >> 3) + uint32(wave)) & 7)
	stepL := pwmArpStep[idx]
	stepR := pwmArpStep[(idx+2)&7]
	laserStep := uint32(0)
	if fireFlash > 0 {
		laserStep = 0x0C000000 + uint32(fireFlash)*0x02800000
	}
	for i := 0; i < PWMFramePairs; i++ {
		s.phaseL += stepL
		s.phaseR += stepR
		l := int32(int16(s.phaseL>>16)) >> 2
		r := int32(int16(s.phaseR>>16)) >> 2
		if laserStep != 0 {
			s.laserP += laserStep
			sfx := int32(int16(s.laserP>>16)) >> 2
			l += sfx
			r += sfx
		}
		if l > 28000 {
			l = 28000
		} else if l < -28000 {
			l = -28000
		}
		if r > 28000 {
			r = 28000
		} else if r < -28000 {
			r = -28000
		}
		dst[i*2+0] = int16(l)
		dst[i*2+1] = int16(r)
	}
}
