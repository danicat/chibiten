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

// Starblade audio runs on the Sega Mega Drive Z80 audio coprocessor via the
// Chibiten Sound Bank (CSB) driver, playing full 9-channel YM2612 FM (driving
// slap bass, soaring synth lead + Koshiro stereo delay echo, FM3 4-note power
// chords, crunchy FM guitar, and FM6 rock drums) + SN76489 PSG arpeggios and
// white-noise hi-hats, with PSG3 reserved for zero-ducking atomic SFX.
//
// Source scores: examples/starblade/audio/*.cmml -> baked into soundbank.go.
const (
	songNone    = 0
	songStage   = 1 // CSB song 0: "Orbital Assault" (E Minor, 150 BPM, 16 bars)
	songBoss    = 2 // CSB song 1: "Iron Valkyrie" (F# Minor, 162 BPM, 8 bars)
	songVictory = 3 // CSB song 2: "Sector Clear" (E Major, 144 BPM, 3 bars)
)

const (
	sfxLaser     = 1 // CSB SFX 0
	sfxBeam      = 2 // CSB SFX 1
	sfxHit       = 3 // CSB SFX 2
	sfxExplosion = 4 // CSB SFX 3
	sfxBossAlarm = 5 // CSB SFX 4
	sfxPowerup   = 6 // CSB SFX 5
)

var (
	musStarted bool
	musCurrent uint8
)

func initAudio() {
	if !musStarted {
		csb.Start(starbladeSoundBank)
		musStarted = true
	} else {
		csb.StopBGM()
	}
	musCurrent = songNone
}

func playSong(id uint8) {
	if !musStarted {
		initAudio()
	}
	if id == musCurrent {
		return
	}
	musCurrent = id
	if id == songNone || id > songVictory {
		csb.StopBGM()
		return
	}
	csb.PlayBGM(id - 1)
}

func playSFX(id uint8) {
	if !musStarted || id == 0 || id > sfxPowerup {
		return
	}
	csb.PlaySFX(id - 1)
}
