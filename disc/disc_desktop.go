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

//go:build !chibiten_md && !chibiten_scd_sub

package disc

import (
	"io/fs"
	"os"
	"strings"
	"sync"
	"unsafe"

	"github.com/danicat/chibiten/audio"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

const desktopArenaPoisonByte byte = 0xDE

var (
	desktopMu       sync.RWMutex
	desktopFS       fs.FS
	desktopOnAccess func()
)

// SetRootDir configures the host directory backing disc.FileSize and disc.ReadFile
// on desktop and WebAssembly hosts with a virtual filesystem bridge (such as Game Studio Playtest).
// Passing an empty string clears the active filesystem.
func SetRootDir(dir string) {
	desktopMu.Lock()
	defer desktopMu.Unlock()
	if dir == "" {
		desktopFS = nil
		return
	}
	desktopFS = os.DirFS(dir)
}

// SetFS configures an arbitrary fs.FS (such as embed.FS or fstest.MapFS) backing
// disc.FileSize and disc.ReadFile on desktop and WebAssembly hosts.
func SetFS(fsys fs.FS) {
	desktopMu.Lock()
	defer desktopMu.Unlock()
	desktopFS = fsys
}

// HasDesktopFS reports whether a desktop or WebAssembly disc filesystem has been configured.
func HasDesktopFS() bool {
	desktopMu.RLock()
	defer desktopMu.RUnlock()
	return desktopFS != nil
}

// SetOnAccess registers an optional desktop callback invoked whenever disc
// data is accessed (FileSize, ReadFile, or Arena.Load), in addition to
// audio.NotifyDiscAccess.
func SetOnAccess(fn func()) {
	desktopMu.Lock()
	defer desktopMu.Unlock()
	desktopOnAccess = fn
}

func notifyDesktopAccess() {
	audio.NotifyDiscAccess()
	desktopMu.RLock()
	fn := desktopOnAccess
	desktopMu.RUnlock()
	if fn != nil {
		fn()
	}
}

func isDesktopUnrestricted() bool {
	return ebitenhost.UnrestrictedDesktop()
}

func normalizeLookupName(name string) string {
	s := strings.TrimSpace(name)
	s = strings.TrimPrefix(s, "/")
	if idx := strings.IndexByte(s, ';'); idx >= 0 {
		s = s[:idx]
	}
	return strings.ToUpper(s)
}

func resolveDesktopEntry(fsys fs.FS, name string) (string, fs.FileInfo, error) {
	trimmed := strings.TrimSpace(name)
	if !isDesktopUnrestricted() {
		if !IsValidISO83Name(trimmed) {
			return "", nil, ErrInvalidName
		}
	}
	want := normalizeLookupName(trimmed)
	if want == "" {
		return "", nil, ErrNotFound
	}
	// Try direct match first (supports subdirectories when unrestricted, or exact casing).
	direct := strings.TrimPrefix(trimmed, "/")
	if idx := strings.IndexByte(direct, ';'); idx >= 0 {
		direct = direct[:idx]
	}
	if direct != "" {
		if fi, err := fs.Stat(fsys, direct); err == nil && !fi.IsDir() {
			return direct, fi, nil
		}
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return "", nil, ErrReadFailed
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if normalizeLookupName(entry.Name()) == want {
			fi, err := entry.Info()
			if err != nil {
				return "", nil, ErrReadFailed
			}
			return entry.Name(), fi, nil
		}
	}
	return "", nil, ErrNotFound
}

func platformFileSize(name string) (uint32, bool) {
	desktopMu.RLock()
	fsys := desktopFS
	desktopMu.RUnlock()
	if fsys == nil {
		return 0, false
	}
	_, fi, err := resolveDesktopEntry(fsys, name)
	if err != nil {
		return 0, false
	}
	notifyDesktopAccess()
	return uint32(fi.Size()), true
}

func platformReadFile(name string, dst []byte) (int, error) {
	desktopMu.RLock()
	fsys := desktopFS
	desktopMu.RUnlock()
	if fsys == nil {
		return 0, ErrNotConfigured
	}
	resolved, fi, err := resolveDesktopEntry(fsys, name)
	if err != nil {
		return 0, err
	}
	if int64(len(dst)) < fi.Size() {
		return 0, ErrBufferTooSmall
	}
	notifyDesktopAccess()
	data, err := fs.ReadFile(fsys, resolved)
	if err != nil {
		return 0, ErrReadFailed
	}
	if len(dst) < len(data) {
		return 0, ErrBufferTooSmall
	}
	n := copy(dst, data)
	return n, nil
}

func platformArenaLoad(a *Arena, name string) (string, error) {
	desktopMu.RLock()
	fsys := desktopFS
	desktopMu.RUnlock()
	if fsys == nil {
		return "", ErrNotConfigured
	}
	resolved, fi, err := resolveDesktopEntry(fsys, name)
	if err != nil {
		return "", err
	}
	notifyDesktopAccess()
	rawSize := fi.Size()
	if rawSize < 0 || rawSize > int64(a.capacity) {
		return "", ErrArenaFull
	}
	size := uint32(rawSize)
	if size == 0 {
		return "", nil
	}
	const sectorSize uint32 = 2048
	if a.used > a.capacity || size > a.capacity-a.used || size > ^uint32(0)-(sectorSize-1) {
		return "", ErrArenaFull
	}
	allocBytes := ((size + sectorSize - 1) / sectorSize) * sectorSize
	if allocBytes > a.capacity || a.used > a.capacity-allocBytes {
		return "", ErrArenaFull
	}
	data, err := fs.ReadFile(fsys, resolved)
	if err != nil {
		return "", ErrReadFailed
	}
	if uint32(len(data)) > a.capacity-a.used {
		return "", ErrArenaFull
	}
	if uint32(len(a.slab)) < a.capacity {
		a.slab = make([]byte, a.capacity)
	}
	start := a.used
	copy(a.slab[start:start+uint32(len(data))], data)
	a.used += allocBytes
	return unsafe.String(&a.slab[start], len(data)), nil
}

func platformArenaReset(a *Arena) {
	if a.used > 0 && len(a.slab) > 0 {
		limit := a.used
		if limit > uint32(len(a.slab)) {
			limit = uint32(len(a.slab))
		}
		for i := uint32(0); i < limit; i++ {
			a.slab[i] = desktopArenaPoisonByte
		}
	}
	a.used = 0
	a.epoch++
}
