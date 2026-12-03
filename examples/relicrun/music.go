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

package main

import "github.com/danicat/chibiten/audio/csb"

// Relic Run audio runs on the Sega Mega Drive Z80 audio coprocessor via the
// Chibiten Sound Bank (CSB) driver, playing multi-channel YM2612 FM (slap bass,
// heroic brass/flute lead with Koshiro stereo delay echo, FM3 4-note polyphonic
// chords, temple bell counter-melody, FM drums) + SN76489 PSG arpeggios, chimes,
// and noise hi-hats, plus atomic SFX with PSG3 kept free for zero-ducking 1-lane SFX.
//
// Source scores: examples/relicrun/audio/*.cmml -> baked into soundbank.go.
const (
	songNone  = 0
	songStage = 1 // CSB song 0: "Temple of the Twilight Relics" (D Dorian/Minor, 134 BPM, 16 bars)
)

const (
	sfxJump  = 1 // CSB SFX 0
	sfxGem   = 2 // CSB SFX 1
	sfxStomp = 3 // CSB SFX 2
	sfxHurt  = 4 // CSB SFX 3
	sfxClear = 5 // CSB SFX 4
)

var musStarted bool

func initAudio() {
	if !musStarted {
		csb.Start(relicRunSoundBank)
		musStarted = true
	} else {
		csb.StopBGM()
	}
}

func playSong(id uint8) {
	if !musStarted {
		initAudio()
	}
	if id == songNone || id > songStage {
		csb.StopBGM()
		return
	}
	csb.PlayBGM(id - 1)
}

func playSFX(id uint8) {
	if !musStarted || id == 0 || id > sfxClear {
		return
	}
	csb.PlaySFX(id - 1)
}
