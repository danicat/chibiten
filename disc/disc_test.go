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

package disc_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/target"
)

func TestDiscUnconfiguredFailFast(t *testing.T) {
	disc.SetFS(nil)
	if sz, ok := disc.FileSize("LEVEL1.DAT"); ok || sz != 0 {
		t.Fatalf("FileSize without FS = (%d, %v), want (0, false)", sz, ok)
	}
	var buf [16]byte
	if _, err := disc.ReadFile("LEVEL1.DAT", buf[:]); !errors.Is(err, disc.ErrNotConfigured) {
		t.Fatalf("ReadFile without FS got %v, want ErrNotConfigured", err)
	}
}

func TestDiscSetFSNormalizedLookupAndBounds(t *testing.T) {
	t.Cleanup(func() { disc.SetFS(nil) })

	fsys := fstest.MapFS{
		"level1.dat": &fstest.MapFile{Data: []byte("STAGE-01-DATA")},
		"README.TXT": &fstest.MapFile{Data: []byte("HELLO CD")},
	}
	disc.SetFS(fsys)

	for _, query := range []string{"level1.dat", "LEVEL1.DAT", "LEVEL1.DAT;1", "/level1.dat;1"} {
		sz, ok := disc.FileSize(query)
		if !ok || sz != 13 {
			t.Fatalf("FileSize(%q) = (%d, %v), want (13, true)", query, sz, ok)
		}
		var buf [32]byte
		n, err := disc.ReadFile(query, buf[:])
		if err != nil {
			t.Fatalf("ReadFile(%q) error: %v", query, err)
		}
		if n != 13 || string(buf[:n]) != "STAGE-01-DATA" {
			t.Fatalf("ReadFile(%q) = (%d, %q)", query, n, string(buf[:n]))
		}
	}

	// Buffer too small must fail fast.
	var small [4]byte
	if _, err := disc.ReadFile("LEVEL1.DAT", small[:]); !errors.Is(err, disc.ErrBufferTooSmall) {
		t.Fatalf("ReadFile small buffer got %v, want ErrBufferTooSmall", err)
	}

	// Missing file must return ErrNotFound.
	var buf [16]byte
	if _, err := disc.ReadFile("MISSING.BIN", buf[:]); !errors.Is(err, disc.ErrNotFound) {
		t.Fatalf("ReadFile missing got %v, want ErrNotFound", err)
	}
}

func TestDiscSetRootDir(t *testing.T) {
	t.Cleanup(func() { disc.SetRootDir("") })

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "map01.bin"), []byte{1, 2, 3, 4, 5}, 0o644); err != nil {
		t.Fatal(err)
	}
	disc.SetRootDir(dir)

	sz, ok := disc.FileSize("MAP01.BIN;1")
	if !ok || sz != 5 {
		t.Fatalf("FileSize(MAP01.BIN;1) = (%d, %v), want (5, true)", sz, ok)
	}
	var dst [8]byte
	n, err := disc.ReadFile("MAP01.BIN", dst[:])
	if err != nil || n != 5 {
		t.Fatalf("ReadFile(MAP01.BIN) = (%d, %v), want (5, nil)", n, err)
	}
	if dst[0] != 1 || dst[4] != 5 {
		t.Fatalf("unexpected bytes: %v", dst[:5])
	}
}

func TestDiscISO83EnforcementAndUnrestricted(t *testing.T) {
	t.Cleanup(func() {
		disc.SetFS(nil)
		target.SetUnrestricted(false)
	})
	target.SetUnrestricted(false)

	fsys := fstest.MapFS{
		"sub/map.dat":       &fstest.MapFile{Data: []byte("SUBDIR-DATA")},
		"toolongfilename.x": &fstest.MapFile{Data: []byte("LONG")},
		"STAGE1.DAT":        &fstest.MapFile{Data: []byte("ROOT-OK")},
	}
	disc.SetFS(fsys)

	var buf [32]byte
	if _, err := disc.ReadFile("sub/map.dat", buf[:]); !errors.Is(err, disc.ErrInvalidName) {
		t.Fatalf("ReadFile(sub/map.dat) = %v, want ErrInvalidName", err)
	}
	if _, err := disc.ReadFile("toolongfilename.x", buf[:]); !errors.Is(err, disc.ErrInvalidName) {
		t.Fatalf("ReadFile(toolongfilename.x) = %v, want ErrInvalidName", err)
	}
	if sz, ok := disc.FileSize("sub/map.dat"); ok || sz != 0 {
		t.Fatalf("FileSize(sub/map.dat) = (%d, %v), want (0, false)", sz, ok)
	}

	// Enabling unrestricted mode allows subdirectories and long names on desktop.
	target.SetUnrestricted(true)
	n, err := disc.ReadFile("sub/map.dat", buf[:])
	if err != nil || string(buf[:n]) != "SUBDIR-DATA" {
		t.Fatalf("unrestricted ReadFile(sub/map.dat) = (%q, %v), want (SUBDIR-DATA, nil)", string(buf[:n]), err)
	}
}

func TestDiscArenaLoadResetEpochAndOnAccess(t *testing.T) {
	t.Cleanup(func() {
		disc.SetFS(nil)
		disc.SetOnAccess(nil)
	})

	fsys := fstest.MapFS{
		"LEVEL1.MAP": &fstest.MapFile{Data: []byte("TILEMAP-ALPHA")},
		"LEVEL2.MAP": &fstest.MapFile{Data: []byte("TILEMAP-BETA!")},
	}
	disc.SetFS(fsys)

	accessCount := 0
	disc.SetOnAccess(func() { accessCount++ })

	arena := disc.NewArena(0, 4096) // 2 sectors (2048 B each)
	if arena.Capacity() != 4096 || arena.Used() != 0 || arena.Epoch() != 0 {
		t.Fatalf("initial arena state: cap=%d used=%d epoch=%d", arena.Capacity(), arena.Used(), arena.Epoch())
	}

	ep0 := arena.Epoch()
	view1, err := arena.Load("LEVEL1.MAP")
	if err != nil {
		t.Fatalf("Arena.Load(LEVEL1.MAP) error: %v", err)
	}
	if view1 != "TILEMAP-ALPHA" {
		t.Fatalf("view1 = %q, want TILEMAP-ALPHA", view1)
	}
	if arena.Used() != 2048 {
		t.Fatalf("Used after 1 file = %d, want 2048", arena.Used())
	}
	if err := arena.CheckEpoch(ep0); err != nil {
		t.Fatalf("CheckEpoch before Reset failed: %v", err)
	}

	view2, err := arena.Load("LEVEL2.MAP")
	if err != nil || view2 != "TILEMAP-BETA!" {
		t.Fatalf("Arena.Load(LEVEL2.MAP) = (%q, %v)", view2, err)
	}
	if arena.Used() != 4096 {
		t.Fatalf("Used after 2 files = %d, want 4096", arena.Used())
	}

	// Third file exceeds 4096-byte arena capacity.
	if _, err := arena.Load("LEVEL1.MAP"); !errors.Is(err, disc.ErrArenaFull) {
		t.Fatalf("Arena.Load overflow got %v, want ErrArenaFull", err)
	}
	if accessCount != 3 {
		t.Fatalf("onAccess count = %d, want 3", accessCount)
	}

	// Reset advances epoch, resets Used to 0, and poisons stale views.
	arena.Reset()
	if arena.Used() != 0 || arena.Epoch() != 1 {
		t.Fatalf("post-Reset state: used=%d epoch=%d", arena.Used(), arena.Epoch())
	}
	if !errors.Is(arena.CheckEpoch(ep0), disc.ErrStaleArenaView) {
		t.Fatalf("CheckEpoch(ep0) after Reset = %v, want ErrStaleArenaView", arena.CheckEpoch(ep0))
	}
	if view1 == "TILEMAP-ALPHA" {
		t.Fatalf("expected stale view1 to be poisoned after Reset, still %q", view1)
	}
}

func TestDiscArenaWordRAMAndAlignmentValidation(t *testing.T) {
	// Valid 8-byte-aligned range right up to $3E000 (_BURAM boundary).
	okArena := disc.NewArena(0x20000, 0x1E000)
	if okArena.Capacity() != 0x1E000 {
		t.Fatalf("Capacity() = 0x%X, want 0x1E000", okArena.Capacity())
	}

	invalid := [][2]uint32{
		{0x20004, 0x1000}, // not 8-byte aligned
		{0x3E000, 0x1000}, // overlaps _BURAM ($3E000..$3FFFF)
		{0x3D000, 0x2000}, // spills into _BURAM ($3E000)
		{0x40000, 0x1000}, // past 2M Word RAM
	}
	for _, tc := range invalid {
		func(off, capBytes uint32) {
			defer func() {
				if r := recover(); r == nil {
					t.Fatalf("NewArena(0x%X, 0x%X) did not panic", off, capBytes)
				}
			}()
			_ = disc.NewArena(off, capBytes)
		}(tc[0], tc[1])
	}
}

func TestIsValidISO83NameStrictVersionAndCharset(t *testing.T) {
	// Regression P1-S9: only canonical ";1" version suffix and ISO-9660 Level 1 d-chars (A-Z, 0-9, '_') are valid.
	valid := []string{
		"LEVEL1.DAT",
		"level1.dat",
		"/LEVEL1.DAT",
		"LEVEL1.DAT;1",
		"/level1.dat;1",
		"STAGE_01.BIN",
		"README",
		"A.B;1",
	}
	for _, name := range valid {
		if !disc.IsValidISO83Name(name) {
			t.Errorf("IsValidISO83Name(%q) = false, want true", name)
		}
	}
	invalid := []string{
		"",
		"/",
		"//LEVEL1.DAT",
		"LEVEL1.DAT;",
		"LEVEL1.DAT;2",
		"LEVEL1.DAT;999",
		"LEVEL1.DAT;abc",
		"LEVEL1.DAT;1;1",
		"STAGE-01.DAT",
		"STAGE 01.DAT",
		"SUB/FILE.DAT",
		"TOOLONGNAME.DAT",
		"FILE.TOOLONG",
	}
	for _, name := range invalid {
		if disc.IsValidISO83Name(name) {
			t.Errorf("IsValidISO83Name(%q) = true, want false", name)
		}
	}
}
