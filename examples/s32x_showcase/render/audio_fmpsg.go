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

package render

import "github.com/danicat/chibiten/audio"

// FMPSGSequencer drives the YM2612 FM bass/stabs and SN76489 PSG arpeggio/percussion
// shared by Main-68K and Desktop Ebitengine.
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
			{DT: 3, MUL: 1, TL: 14, RS: 0, AR: 31, D1R: 6, D2R: 1, D1L: 1, RR: 6},
			{DT: 7, MUL: 1, TL: 16, RS: 0, AR: 31, D1R: 8, D2R: 1, D1L: 1, RR: 6},
		},
	}
	fmLeadPatch = audio.FMPatch{
		ALG: 5,
		FB:  4,
		PAN: audio.PanBoth,
		Ops: [audio.YM2612Operators]audio.FMOperator{
			{DT: 0, MUL: 2, TL: 32, RS: 0, AR: 28, D1R: 10, D2R: 2, D1L: 2, RR: 6},
			{DT: 3, MUL: 1, TL: 20, RS: 0, AR: 31, D1R: 9, D2R: 2, D1L: 2, RR: 6},
			{DT: 7, MUL: 2, TL: 22, RS: 0, AR: 31, D1R: 11, D2R: 2, D1L: 2, RR: 6},
			{DT: 0, MUL: 1, TL: 18, RS: 0, AR: 31, D1R: 8, D2R: 2, D1L: 2, RR: 6},
		},
	}

	// YM2612 (block, fnum) bass riff notes: A2, A2, C3, D3, E3, G3, E3, D3.
	fmBassBlock = [8]uint8{2, 2, 3, 3, 3, 3, 3, 3}
	fmBassFnum  = [8]uint16{1110, 1110, 660, 741, 832, 989, 832, 741}

	// YM2612 chord stab notes per act.
	fmStabBlock = [4]uint8{4, 4, 4, 4}
	fmStabFnum  = [4]uint16{1110, 660, 741, 832}

	// SN76489 PSG 10-bit divider periods for sparkling arpeggio: A4, C5, E5, A5.
	psgArpPeriod = [4][4]uint16{
		{254, 214, 170, 127}, // Act 0
		{214, 170, 143, 107}, // Act 1
		{190, 160, 127, 107}, // Act 2
		{170, 143, 113, 95},  // Act 3
	}
)

// Step advances the YM2612 FM bass/stabs and SN76489 PSG arpeggio/percussion
// for one 60 Hz frame, keeping FM and PSG balanced alongside stereo 32X PWM.
func (s *FMPSGSequencer) Step(tick uint32, act uint16) {
	if !s.inited {
		s.inited = true
		audio.SetFMPatch(0, fmBassPatch)
		audio.SetFMPatch(1, fmLeadPatch)
	}

	a := int(act & 3)

	// YM2612 FM Bass on channel 0 (every 15 frames = 8th-note groove).
	bassPhase := tick % 15
	if bassPhase == 0 {
		idx := int((tick / 15) & 7)
		audio.FMNoteOn(0, fmBassBlock[idx], fmBassFnum[idx], 108)
	} else if bassPhase == 12 {
		audio.FMNoteOff(0)
	}

	// YM2612 FM Stab on channel 1 (every 30 frames = quarter-note accent).
	stabPhase := tick % 30
	if stabPhase == 0 {
		audio.FMNoteOn(1, fmStabBlock[a], fmStabFnum[a], 92)
	} else if stabPhase == 16 {
		audio.FMNoteOff(1)
	}

	// SN76489 PSG Arpeggio on tone channel 0 (every 8 frames) with decay envelope.
	arpPhase := tick & 7
	arpIdx := int((tick >> 3) & 3)
	arpVol := uint8(9)
	if arpPhase >= 4 {
		arpVol = uint8(9 - (arpPhase - 3))
	}
	audio.SetPSGTone(0, psgArpPeriod[a][arpIdx], arpVol)

	// SN76489 PSG crisp hi-hat tick on noise channel (off-beats).
	hatPhase := tick % 15
	if hatPhase == 7 {
		audio.SetPSGNoise(4, 7)
	} else if hatPhase == 8 {
		audio.SetPSGNoise(4, 3)
	} else if hatPhase == 9 {
		audio.SetPSGNoise(4, 0)
	}
}
