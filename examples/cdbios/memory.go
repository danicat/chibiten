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

const (
	// Sega CD internal Backup RAM is 8 KB (125 usable 64-byte blocks + 10-slot directory).
	buramTotalBlocks uint16 = 125
	maxSaveEntries          = 10
	saveNameLen             = 11
	saveEntryBytes          = 16
	buramDirHeader          = 16
	buramDirBytes           = buramDirHeader + maxSaveEntries*saveEntryBytes // 176 bytes
)

type buramSaveEntry struct {
	name   [saveNameLen]byte
	blocks uint16
	start  uint16
}

type buramManager struct {
	entries    [maxSaveEntries]buramSaveEntry
	entryCount uint8
	usedBlocks uint16
	freeBlocks uint16
	dirBuf     [buramDirBytes]byte
}

func (m *buramManager) load() {
	if !biosReadBURAMDir(m.dirBuf[:]) {
		m.resetEmpty()
		return
	}

	valid := m.dirBuf[0] == 'C' && m.dirBuf[1] == 'B' && m.dirBuf[2] == 'U' && m.dirBuf[3] == 'R' && m.dirBuf[4] == 1
	if !valid {
		if isDesktopHost && m.isAllZero() {
			m.seedDesktopDemoSaves()
			return
		}
		m.resetEmpty()
		return
	}

	m.parseDirBuf()
}

func (m *buramManager) isAllZero() bool {
	for i := 0; i < len(m.dirBuf); i++ {
		if m.dirBuf[i] != 0 {
			return false
		}
	}
	return true
}

func (m *buramManager) resetEmpty() {
	for i := 0; i < maxSaveEntries; i++ {
		m.entries[i] = buramSaveEntry{}
	}
	m.entryCount = 0
	m.usedBlocks = 0
	m.freeBlocks = buramTotalBlocks
}

func (m *buramManager) parseDirBuf() {
	m.resetEmpty()
	var used uint16
	var count uint8
	for i := 0; i < maxSaveEntries; i++ {
		off := buramDirHeader + i*saveEntryBytes
		if m.dirBuf[off] == 0 {
			continue
		}
		var e buramSaveEntry
		for j := 0; j < saveNameLen; j++ {
			e.name[j] = m.dirBuf[off+j]
		}
		e.blocks = uint16(m.dirBuf[off+12])<<8 | uint16(m.dirBuf[off+13])
		e.start = uint16(m.dirBuf[off+14])<<8 | uint16(m.dirBuf[off+15])
		if e.blocks == 0 {
			e.blocks = 1
		}
		if e.blocks > buramTotalBlocks-used {
			e.blocks = buramTotalBlocks - used
		}
		m.entries[count] = e
		count++
		used += e.blocks
	}
	m.entryCount = count
	m.usedBlocks = used
	if used <= buramTotalBlocks {
		m.freeBlocks = buramTotalBlocks - used
	} else {
		m.freeBlocks = 0
	}
}

func (m *buramManager) persist() {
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

	biosWriteBURAMDir(m.dirBuf[:])
}

func (m *buramManager) seedDesktopDemoSaves() {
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
	m.persist()
}

func (m *buramManager) deleteEntry(idx uint8) bool {
	if idx >= m.entryCount {
		return false
	}
	if !isDesktopHost {
		if !biosDeleteBURAM(m.entries[idx].name) {
			return false
		}
		m.load()
		return true
	}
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
	m.persist()
	return true
}

func (m *buramManager) formatAll() {
	if !isDesktopHost {
		_ = biosFormatBURAM()
		m.load()
		return
	}
	_ = biosFormatBURAM()
	m.resetEmpty()
	m.persist()
}
