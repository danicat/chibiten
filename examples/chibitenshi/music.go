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

// Chibi Tenshi audio runs on the Sega Mega Drive Z80 audio coprocessor via the
// Chibiten Sound Bank (CSB) driver, playing full 10-channel YM2612 FM (including
// FM3 4-note polyphonic chords, Koshiro-style stereo delay echoes, LFO vibrato,
// live TL filter sweeps, and FM drums) + SN76489 PSG arpeggios, chimes, and
// white-noise hi-hats, plus atomic multi-channel SFX with priority stealing.
//
// Source scores: examples/chibitenshi/audio/*.cmml -> baked into soundbank.go.
const (
	songNone    = 0
	songTitle   = 1 // CSB song 0: "Tenshi's Cloud" (F Major, 118 BPM, 16 bars)
	songStage   = 2 // CSB song 1: "Paprika's Sky Dash" (D Major, 142 BPM, 16 bars)
	songVictory = 3 // CSB song 2: "Reunited Under the Sky" (D Major, 132 BPM, 3 bars)
)

const (
	sfxJump      = 1 // CSB SFX 0
	sfxFlutter   = 2 // CSB SFX 1
	sfxTransform = 3 // CSB SFX 2
	sfxFood      = 4 // CSB SFX 3
	sfxStar      = 5 // CSB SFX 4
	sfxPaper     = 6 // CSB SFX 5
	sfxReunion   = 7 // CSB SFX 6
	sfxStart     = 8 // CSB SFX 7
)

var (
	musStarted bool
	musPaused  bool
)

func initAudio() {
	if !musStarted {
		csb.Start(chibitenshiSoundBank)
		musStarted = true
	} else {
		csb.StopBGM()
	}
	musPaused = false
}

func playSong(id uint8) {
	if !musStarted {
		initAudio()
	}
	musPaused = false
	if id == songNone || id > songVictory {
		csb.StopBGM()
		return
	}
	csb.PlayBGM(id - 1)
}

func pauseAudio(paused bool) {
	if !musStarted {
		return
	}
	musPaused = paused
	if paused {
		csb.PauseBGM()
	} else {
		csb.ResumeBGM()
	}
}

func playSFX(id uint8) {
	if !musStarted || musPaused || id == 0 || id > sfxStart {
		return
	}
	csb.PlaySFX(id - 1)
}

func tickAudio() {
	// Music and SFX advance autonomously on the Z80 coprocessor (and desktop YM2612 Timer B).
}
