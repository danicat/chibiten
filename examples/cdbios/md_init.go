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

//go:build chibiten_md

package main

import (
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/hw/mcd"
)

const isDesktopHost = false

var (
	hwTrackState audio.TrackState
	hwTrackCur   uint16
)

func biosInitHardware() {
	mcd.BIOSInitSubCPU()
}

func biosDiscReady() bool {
	return mcd.BIOSSubReady()
}

func biosBootDisc() bool {
	if !mcd.BIOSSubReady() {
		return false
	}
	hwTrackState = audio.TrackStopped
	mcd.BIOSBootDisc()
	return true
}

func biosPlayTrack(track uint16, loop bool) {
	if mcd.BIOSPlayTrack(track, loop) {
		hwTrackCur = track
		hwTrackState = audio.TrackPlaying
	}
}

func biosPauseTrack() {
	if hwTrackState == audio.TrackPlaying && mcd.BIOSPauseTrack(true) {
		hwTrackState = audio.TrackPaused
	}
}

func biosResumeTrack() {
	if hwTrackState == audio.TrackPaused && mcd.BIOSPauseTrack(false) {
		hwTrackState = audio.TrackPlaying
	}
}

func biosStopTrack() {
	if mcd.BIOSStopTrack() {
		hwTrackState = audio.TrackStopped
	}
}

func biosTrackState() audio.TrackState {
	return hwTrackState
}

func biosCurrentTrack() uint16 {
	return hwTrackCur
}

func biosReadBURAMDir(dst []byte) bool {
	return mcd.BIOSReadBURAMDir(dst)
}

func biosSeedDesktopBURAM(m *buramManager) bool {
	_ = m
	return false
}

func biosDeleteBURAMEntry(m *buramManager, idx uint8) bool {
	if !mcd.BIOSDeleteBURAM(m.entries[idx].name) {
		return false
	}
	m.load()
	return true
}

func biosFormatBURAMAll(m *buramManager) {
	_ = mcd.BIOSFormatBURAM()
	m.load()
}
