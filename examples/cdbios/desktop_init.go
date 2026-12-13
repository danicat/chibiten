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

func biosSeedDesktopBURAM(m *buramManager) bool {
	for i := 0; i < len(m.dirBuf); i++ {
		if m.dirBuf[i] != 0 {
			return false
		}
	}
	m.resetEmpty()
	m.entries[0] = buramSaveEntry{
		name:   [saveNameLen]byte{'C', 'H', 'I', 'B', 'I', 'T', 'E', 'N', 'S', 'H', 'I'},
		blocks: 18,
		start:  0,
	}
	m.entries[1] = buramSaveEntry{
		name:   [saveNameLen]byte{'C', 'D', 'D', 'E', 'M', 'O', '_', 'S', 'A', 'V', 'E'},
		blocks: 6,
		start:  18,
	}
	m.entryCount = 2
	m.usedBlocks = 24
	m.freeBlocks = buramTotalBlocks - 24
	persistDesktopBURAM(m)
	return true
}

func persistDesktopBURAM(m *buramManager) {
	for i := 0; i < len(m.dirBuf); i++ {
		m.dirBuf[i] = 0
	}
	m.dirBuf[0] = 'C'
	m.dirBuf[1] = 'B'
	m.dirBuf[2] = 'U'
	m.dirBuf[3] = 'R'
	m.dirBuf[4] = 1
	m.dirBuf[5] = m.entryCount

	for i := uint8(0); i < m.entryCount && int(i) < maxSaveEntries; i++ {
		off := buramDirHeader + int(i)*saveEntryBytes
		e := m.entries[i]
		for j := 0; j < saveNameLen; j++ {
			m.dirBuf[off+j] = e.name[j]
		}
		m.dirBuf[off+saveNameLen] = 1
		m.dirBuf[off+12] = byte(e.blocks >> 8)
		m.dirBuf[off+13] = byte(e.blocks)
		m.dirBuf[off+14] = byte(e.start >> 8)
		m.dirBuf[off+15] = byte(e.start)
	}

	_ = sram.Write(0, m.dirBuf[:])
	_ = sram.Commit()
}

func biosDeleteBURAMEntry(m *buramManager, idx uint8) bool {
	for i := idx; i+1 < m.entryCount; i++ {
		m.entries[i] = m.entries[i+1]
	}
	m.entries[m.entryCount-1] = buramSaveEntry{}
	m.entryCount--

	var used uint16
	for i := uint8(0); i < m.entryCount; i++ {
		used += m.entries[i].blocks
	}
	m.usedBlocks = used
	m.freeBlocks = buramTotalBlocks - used
	persistDesktopBURAM(m)
	return true
}

func biosFormatBURAMAll(m *buramManager) {
	_ = sram.Clear()
	m.resetEmpty()
	persistDesktopBURAM(m)
}
