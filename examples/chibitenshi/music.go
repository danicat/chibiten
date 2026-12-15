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

// Songs (CSB IDs 0..11 -> Go constants 1..12)
const (
	songNone       uint8 = 0
	songTitle      uint8 = 1  // CSB 0: Tenshi's Cloud
	songStage1     uint8 = 2  // CSB 1: Paprika's Sky Dash
	songStageClear uint8 = 3  // CSB 2: Reunited Under the Sky
	songCutscene   uint8 = 4  // CSB 3: Whispers of the Sanctuary
	songStage2     uint8 = 5  // CSB 4: Honeycomb Breeze
	songStage3     uint8 = 6  // CSB 5: Lantern Harbor Nocturne
	songStage4     uint8 = 7  // CSB 6: Aurora Prism Dash
	songStage5     uint8 = 8  // CSB 7: Starlit Clocktower Ascent
	songBoss       uint8 = 9  // CSB 8: Grumble & Gears!
	songFinalBoss  uint8 = 10 // CSB 9: Lord of Naptime (Count Nemu)
	songGameOver   uint8 = 11 // CSB 10: Sleepy Cloud Sigh
	songEnding     uint8 = 12 // CSB 11: Five Chimes, Endless Sky
)

// SFX (CSB IDs 0..24 -> Go constants 1..25)
const (
	sfxJump          uint8 = 1  // CSB SFX 0: jump
	sfxFlutter       uint8 = 2  // CSB SFX 1: flutter
	sfxTransform     uint8 = 3  // CSB SFX 2: transform
	sfxFood          uint8 = 4  // CSB SFX 3: food
	sfxStar          uint8 = 5  // CSB SFX 4: star
	sfxPaper         uint8 = 6  // CSB SFX 5: paper
	sfxReunion       uint8 = 7  // CSB SFX 6: reunion
	sfxStart         uint8 = 8  // CSB SFX 7: start
	sfxHaloThrow     uint8 = 9  // CSB SFX 8: halo_throw
	sfxEnemyBonk     uint8 = 10 // CSB SFX 9: enemy_bonk
	sfxEnemyDefeat   uint8 = 11 // CSB SFX 10: enemy_defeat
	sfxOrbReflect    uint8 = 12 // CSB SFX 11: orb_reflect
	sfxPlayerHurt    uint8 = 13 // CSB SFX 12: player_hurt
	sfxBounceCloud   uint8 = 14 // CSB SFX 13: bounce_cloud
	sfxBellSwitch    uint8 = 15 // CSB SFX 14: bell_switch
	sfxGateOpen      uint8 = 16 // CSB SFX 15: gate_open
	sfxCheckpoint    uint8 = 17 // CSB SFX 16: checkpoint
	sfxBossHit       uint8 = 18 // CSB SFX 17: boss_hit
	sfxBossDefeat    uint8 = 19 // CSB SFX 18: boss_defeat
	sfxTextBlip      uint8 = 20 // CSB SFX 19: text_blip
	sfxTunnelDeny    uint8 = 21 // CSB SFX 20: tunnel_deny
	sfxClawScratch   uint8 = 22 // CSB SFX 21: claw_scratch
	sfxUpgradeGet    uint8 = 23 // CSB SFX 22: upgrade_get
	sfxBossWarning   uint8 = 24 // CSB SFX 23: boss_warning
	sfxAbilityUnlock uint8 = 25 // CSB SFX 24: ability_unlock
)

var (
	musStarted bool
	curSong    uint8
)

func initAudio() {
	if !musStarted {
		csb.Start(chibitenshiSoundBank)
		musStarted = true
	} else {
		csb.StopBGM()
	}
	curSong = songNone
}

func playSong(id uint8) {
	if !musStarted {
		initAudio()
	}
	if id == songNone || id > songEnding {
		csb.StopBGM()
		curSong = songNone
		return
	}
	if id == curSong && csb.PlayingBGM() {
		return
	}
	curSong = id
	csb.PlayBGM(id - 1)
}

func pauseAudio(paused bool) {
	if !musStarted {
		return
	}
	if paused {
		csb.PauseBGM()
	} else {
		csb.ResumeBGM()
	}
}

func playSFX(id uint8) {
	if !musStarted || id == 0 || id > sfxAbilityUnlock {
		return
	}
	csb.PlaySFX(id - 1)
}
