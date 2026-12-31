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

//go:build !chibiten_cpu_sh2

package game

import "github.com/danicat/chibiten/audio"

// FMPSGSequencer drives YM2612 FM bass and SN76489 PSG arpeggio on Main-68K and Desktop.
type FMPSGSequencer struct {
	inited bool
}

var (
	fmBassPatch = audio.FMPatch{
		ALG: 4,
		FB:  5,
		PAN: audio.PanBoth,
		Ops: [audio.YM2612Operators]audio.FMOperator{
			{DT: 0, MUL: 1, TL: 28, RS: 1, AR: 31, D1R: 10, D2R: 2, D1L: 2, RR: 7},
			{DT: 0, MUL: 2, TL: 24, RS: 1, AR: 31, D1R: 12, D2R: 2, D1L: 2, RR: 7},
			{DT: 3, MUL: 1, TL: 16, RS: 0, AR: 31, D1R: 6, D2R: 1, D1L: 1, RR: 6},
			{DT: 7, MUL: 1, TL: 18, RS: 0, AR: 31, D1R: 8, D2R: 1, D1L: 1, RR: 6},
		},
	}
	fmBassBlock = [8]uint8{2, 2, 3, 3, 3, 3, 3, 3}
	fmBassFnum  = [8]uint16{1110, 1110, 660, 741, 832, 989, 832, 741}
	psgNotes    = [4]uint16{254, 214, 170, 127}
)

// Step advances FM bass + PSG pulse for one 60 Hz frame.
func (s *FMPSGSequencer) Step(tick uint32, wave uint16) {
	if !s.inited {
		s.inited = true
		audio.SetFMPatch(0, fmBassPatch)
	}
	phase := tick % 15
	if phase == 0 {
		idx := int((tick/15 + uint32(wave)) & 7)
		audio.FMNoteOn(0, fmBassBlock[idx], fmBassFnum[idx], 104)
	} else if phase == 12 {
		audio.FMNoteOff(0)
	}
	arpPhase := tick & 7
	arpIdx := int(((tick >> 3) + uint32(wave)) & 3)
	vol := uint8(9)
	if arpPhase >= 4 {
		vol = uint8(9 - (arpPhase - 3))
	}
	audio.SetPSGTone(0, psgNotes[arpIdx], vol)
}
