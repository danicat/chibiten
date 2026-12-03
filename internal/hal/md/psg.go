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

package md

import "github.com/danicat/chibiten/internal/hal/reg"

// SilencePSG silences all four SN76489 PSG channels by setting attenuation to 0xF.
func SilencePSG() {
	reg.Write8(PSGPort, 0x9F)
	reg.Write8(PSGPort, 0xBF)
	reg.Write8(PSGPort, 0xDF)
	reg.Write8(PSGPort, 0xFF)
}

// SetPSGTone configures tone channel ch (0..2) with 10-bit divider period and 4-bit attenuation (0..15).
func SetPSGTone(ch uint8, period uint16, atten uint8) {
	if ch > 2 {
		panic("internal/hal/md: PSG tone channel must be 0..2")
	}
	p := period & 0x03FF
	a := atten & 0x0F
	reg.Write8(PSGPort, 0x80|(ch<<5)|uint8(p&0x0F))
	reg.Write8(PSGPort, uint8((p>>4)&0x3F))
	reg.Write8(PSGPort, 0x90|(ch<<5)|a)
}

// SetPSGNoise configures the SN76489 noise channel (ch 3) with mode (bits 2..0) and 4-bit attenuation.
func SetPSGNoise(mode uint8, atten uint8) {
	m := mode & 0x07
	a := atten & 0x0F
	reg.Write8(PSGPort, 0xE0|m)
	reg.Write8(PSGPort, 0xF0|a)
}

// SetPSGAttenuation updates the 4-bit attenuation (0=loudest, 15=silent) for channel ch (0..3).
func SetPSGAttenuation(ch uint8, atten uint8) {
	if ch > 3 {
		panic("internal/hal/md: PSG channel must be 0..3")
	}
	reg.Write8(PSGPort, 0x90|(ch<<5)|(atten&0x0F))
}

// PSGWriteRaw writes one raw control or data byte directly to the SN76489 PSG port (0xC00011).
func PSGWriteRaw(b uint8) {
	reg.Write8(PSGPort, b)
}
