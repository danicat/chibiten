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

package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/danicat/chibiten/internal/hal/md"
)

// DesktopSRAMState holds simulated cartridge SRAM bytes and optional file persistence on desktop.
type DesktopSRAMState struct {
	buf      [md.SRAMSize]byte
	filePath string
	dirty    bool
}

var (
	defaultDesktopSRAM DesktopSRAMState
	activeDesktopSRAM  = &defaultDesktopSRAM
)

// NewDesktopSRAMState allocates a DesktopSRAMState optionally backed by filePath.
func NewDesktopSRAMState(filePath string) *DesktopSRAMState {
	return &DesktopSRAMState{filePath: filePath}
}

// ResetDefaultDesktopSRAM clears the default in-memory desktop SRAM and activates it.
func ResetDefaultDesktopSRAM() *DesktopSRAMState {
	defaultDesktopSRAM = DesktopSRAMState{}
	activeDesktopSRAM = &defaultDesktopSRAM
	return activeDesktopSRAM
}

// SetActiveDesktopSRAM sets the active desktop SRAM backing store for ReadSRAM/WriteSRAM/CommitSRAM.
func SetActiveDesktopSRAM(s *DesktopSRAMState) {
	if s == nil {
		activeDesktopSRAM = &defaultDesktopSRAM
		return
	}
	activeDesktopSRAM = s
}

// Dirty reports whether SRAM has uncommitted writes.
func (d *DesktopSRAMState) Dirty() bool {
	return d.dirty
}

// ReadSRAM reads len(dst) bytes from simulated desktop SRAM at offset.
func ReadSRAM(offset uint32, dst []byte) error {
	if uint32(len(dst)) > md.SRAMSize || offset > md.SRAMSize-uint32(len(dst)) {
		return errSRAMReadBounds
	}
	copy(dst, activeDesktopSRAM.buf[offset:offset+uint32(len(dst))])
	return nil
}

// WriteSRAM writes src to simulated desktop SRAM at offset.
func WriteSRAM(offset uint32, src []byte) error {
	if uint32(len(src)) > md.SRAMSize || offset > md.SRAMSize-uint32(len(src)) {
		return errSRAMWriteBounds
	}
	copy(activeDesktopSRAM.buf[offset:offset+uint32(len(src))], src)
	activeDesktopSRAM.dirty = true
	return nil
}

// CommitSRAM flushes simulated desktop SRAM to its backing file if configured.
func CommitSRAM() error {
	if activeDesktopSRAM.filePath == "" {
		activeDesktopSRAM.dirty = false
		return nil
	}
	return activeDesktopSRAM.FlushToFile()
}

// ClearSRAM zeroes all bytes in simulated desktop SRAM.
func ClearSRAM() error {
	activeDesktopSRAM.buf = [md.SRAMSize]byte{}
	activeDesktopSRAM.dirty = true
	return nil
}

// Snapshot returns a copy of this SRAM image.
func (d *DesktopSRAMState) Snapshot() []byte {
	out := make([]byte, len(d.buf))
	copy(out, d.buf[:])
	return out
}

// LoadBytes replaces this SRAM image with data (panicking if len(data) > md.SRAMSize).
func (d *DesktopSRAMState) LoadBytes(data []byte) {
	if uint32(len(data)) > md.SRAMSize {
		panic("chibiten: SRAM image exceeds capacity")
	}
	d.buf = [md.SRAMSize]byte{}
	copy(d.buf[:], data)
	d.dirty = false
}

// LoadFromFile loads SRAM bytes from filePath if it exists, or initializes zeroed SRAM.
func (d *DesktopSRAMState) LoadFromFile() error {
	data, err := os.ReadFile(d.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			d.buf = [md.SRAMSize]byte{}
			d.dirty = false
			return nil
		}
		return fmt.Errorf("chibiten: read SRAM file %q: %w", d.filePath, err)
	}
	if uint32(len(data)) > md.SRAMSize {
		return fmt.Errorf("chibiten: SRAM file %q size %d exceeds %d bytes", d.filePath, len(data), md.SRAMSize)
	}
	d.buf = [md.SRAMSize]byte{}
	copy(d.buf[:], data)
	d.dirty = false
	return nil
}

// FlushToFile atomically writes SRAM bytes to filePath.
func (d *DesktopSRAMState) FlushToFile() error {
	dir := filepath.Dir(d.filePath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("chibiten: create SRAM directory %q: %w", dir, err)
		}
	}
	tmp, err := os.CreateTemp(dir, ".chibiten-sram-*")
	if err != nil {
		return fmt.Errorf("chibiten: create temp SRAM file for %q: %w", d.filePath, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(d.buf[:]); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chibiten: write temp SRAM file %q: %w", tmpName, err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chibiten: chmod temp SRAM file %q: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("chibiten: close temp SRAM file %q: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, d.filePath); err != nil {
		return fmt.Errorf("chibiten: commit SRAM file %q: %w", d.filePath, err)
	}
	cleanup = false
	d.dirty = false
	return nil
}
