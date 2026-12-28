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

//go:build !chibiten_md && !(js && wasm)

package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/danicat/chibiten/internal/hal/md"
)

func (d *DesktopSRAMState) ensureWASMLoaded() {}

func (d *DesktopSRAMState) commitPlatformSRAM() error {
	if d.filePath == "" {
		d.dirty = false
		return nil
	}
	return d.FlushToFile()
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
