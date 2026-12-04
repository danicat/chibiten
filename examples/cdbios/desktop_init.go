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

//go:build !chibiten_md

package main

import (
	_ "embed"

	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/sram"
)

const isDesktopHost = true

//go:embed tracks/TRACK02.WAV
var track02WAV []byte

func init() {
	audio.RegisterTrackWAV(2, track02WAV)
}

func biosInitHardware() {}

func biosDiscReady() bool { return false }

func biosBootDisc() bool { return false }

func biosPlayTrack(track uint16, loop bool) {
	_ = audio.PlayTrack(track, loop)
}

func biosPauseTrack() {
	_ = audio.PauseTrack()
}

func biosResumeTrack() {
	_ = audio.ResumeTrack()
}

func biosStopTrack() {
	_ = audio.StopTrack()
}

func biosTrackState() audio.TrackState {
	return audio.GetTrackState()
}

func biosCurrentTrack() uint16 {
	return audio.CurrentTrack()
}

func biosReadBURAMDir(dst []byte) bool {
	return sram.Read(0, dst) == nil
}

func biosWriteBURAMDir(src []byte) {
	_ = sram.Write(0, src)
	_ = sram.Commit()
}

func biosDeleteBURAM(name [11]byte) bool {
	_ = name
	return false
}

func biosFormatBURAM() bool {
	return sram.Clear() == nil
}
