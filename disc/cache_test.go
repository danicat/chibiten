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
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/internal/compiler"
	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
	"github.com/danicat/chibiten/target"
)

func TestCacheDefaultsAndUnconfiguredFailFast(t *testing.T) {
	disc.SetFS(nil)

	var zero disc.Cache
	if zero.BaseAddr() != disc.DefaultPRGCacheBase || zero.Capacity() != disc.DefaultPRGCacheCapacity {
		t.Fatalf("zero Cache defaults = (0x%X, 0x%X), want (0x%X, 0x%X)",
			zero.BaseAddr(), zero.Capacity(), disc.DefaultPRGCacheBase, disc.DefaultPRGCacheCapacity)
	}
	if zero.Used() != 0 || zero.Remaining() != disc.DefaultPRGCacheCapacity {
		t.Fatalf("zero Cache usage = (%d, %d)", zero.Used(), zero.Remaining())
	}
	if _, err := zero.Load("STAGE1.PAK"); !errors.Is(err, disc.ErrNotConfigured) {
		t.Fatalf("Load without FS = %v, want ErrNotConfigured", err)
	}
}

func TestCacheLoadDedupCapacityAndResetPoisoning(t *testing.T) {
	t.Cleanup(func() {
		disc.SetFS(nil)
		disc.SetOnAccess(nil)
		target.SetUnrestricted(false)
	})
	target.SetUnrestricted(false)

	stage1 := bytes.Repeat([]byte("A"), 2500) // rounds to 2 sectors = 4096 B
	music := []byte("CSB-BANK-PAYLOAD")       // rounds to 1 sector  = 2048 B
	pcmBank := bytes.Repeat([]byte{0x7F}, 3000)

	disc.SetFS(fstest.MapFS{
		"STAGE1.PAK": &fstest.MapFile{Data: stage1},
		"BGM.CSB":    &fstest.MapFile{Data: music},
		"SFX1.PCM":   &fstest.MapFile{Data: pcmBank},
	})

	accessCount := 0
	disc.SetOnAccess(func() { accessCount++ })

	// 6144 B = exactly 3 CD sectors (2048 B each).
	cache := disc.NewCache(0x028000, 6144)
	if cache.BaseAddr() != 0x028000 || cache.Capacity() != 6144 || cache.Used() != 0 || cache.Remaining() != 6144 {
		t.Fatalf("initial cache state: base=0x%X cap=%d used=%d rem=%d",
			cache.BaseAddr(), cache.Capacity(), cache.Used(), cache.Remaining())
	}

	ep0 := cache.Epoch()
	v1, err := cache.Load("stage1.pak")
	if err != nil {
		t.Fatalf("Cache.Load(stage1.pak): %v", err)
	}
	if len(v1) != len(stage1) || v1 != string(stage1) {
		t.Fatalf("v1 length/data mismatch: len=%d", len(v1))
	}
	if cache.Used() != 4096 || cache.Remaining() != 2048 {
		t.Fatalf("after STAGE1.PAK: used=%d rem=%d, want (4096, 2048)", cache.Used(), cache.Remaining())
	}

	// Second load of same file (different casing / ;1 suffix) must hit hot cache with 0 disc reads and 0 extra bytes.
	v1Again, err := cache.Load("/STAGE1.PAK;1")
	if err != nil {
		t.Fatalf("Cache.Load(/STAGE1.PAK;1): %v", err)
	}
	if v1Again != v1 || cache.Used() != 4096 || accessCount != 1 {
		t.Fatalf("cache hit failed: used=%d accessCount=%d, want (4096, 1)", cache.Used(), accessCount)
	}

	// Load BGM.CSB -> consumes final 2048 B sector (total 6144 B).
	vBGM, err := cache.Load("BGM.CSB")
	if err != nil || vBGM != string(music) {
		t.Fatalf("Cache.Load(BGM.CSB) = (%q, %v)", vBGM, err)
	}
	if cache.Used() != 6144 || cache.Remaining() != 0 || accessCount != 2 {
		t.Fatalf("after BGM.CSB: used=%d rem=%d access=%d", cache.Used(), cache.Remaining(), accessCount)
	}

	// Loading SFX1.PCM must fail fast with ErrCacheFull.
	if _, err := cache.Load("SFX1.PCM"); !errors.Is(err, disc.ErrCacheFull) {
		t.Fatalf("Cache.Load overflow = %v, want ErrCacheFull", err)
	}

	// Invalid ISO 8.3 name fails fast.
	if _, err := cache.Load("sub/badfile.bin"); !errors.Is(err, disc.ErrInvalidName) {
		t.Fatalf("Cache.Load invalid name = %v, want ErrInvalidName", err)
	}
	if _, err := cache.Load("MISSING.PAK"); !errors.Is(err, disc.ErrNotFound) {
		t.Fatalf("Cache.Load missing = %v, want ErrNotFound", err)
	}

	// CheckEpoch before Reset succeeds.
	if err := cache.CheckEpoch(ep0); err != nil {
		t.Fatalf("CheckEpoch(ep0) before Reset: %v", err)
	}

	// Reset rewinds Used, increments Epoch, clears hot entries, and poisons previously returned views.
	cache.Reset()
	if cache.Used() != 0 || cache.Remaining() != 6144 || cache.Epoch() != 1 {
		t.Fatalf("post-Reset state: used=%d rem=%d epoch=%d", cache.Used(), cache.Remaining(), cache.Epoch())
	}
	if !errors.Is(cache.CheckEpoch(ep0), disc.ErrStaleCacheView) {
		t.Fatalf("CheckEpoch(ep0) after Reset = %v, want ErrStaleCacheView", cache.CheckEpoch(ep0))
	}
	if vBGM == string(music) {
		t.Fatalf("expected stale view vBGM to be poisoned after Reset, still %q", vBGM)
	}

	// After Reset, SFX1.PCM now fits cleanly.
	vPCM, err := cache.Load("SFX1.PCM")
	if err != nil || len(vPCM) != len(pcmBank) {
		t.Fatalf("Cache.Load(SFX1.PCM) after Reset = (len=%d, %v)", len(vPCM), err)
	}
}

func TestCacheOpenPackAndCopyToWordRAM(t *testing.T) {
	t.Cleanup(func() { disc.SetFS(nil) })

	packBytes, err := disc.BuildPack([]disc.PackInput{
		{Name: "TILES", Data: []byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66}},
		{Name: "BGM", Data: []byte("CSB-TRACK-01")},
	})
	if err != nil {
		t.Fatalf("BuildPack: %v", err)
	}
	disc.SetFS(fstest.MapFS{
		"STAGE1.PAK": &fstest.MapFile{Data: packBytes},
	})

	cache := disc.NewCache(0x028000, 16384)
	pv, err := cache.OpenPack("STAGE1.PAK")
	if err != nil {
		t.Fatalf("OpenPack: %v", err)
	}
	tiles, ok := pv.Lookup("TILES")
	if !ok || len(tiles) != 6 {
		t.Fatalf("Lookup(TILES) = (len=%d, %v)", len(tiles), ok)
	}
	bgm, ok := pv.Lookup("BGM")
	if !ok || bgm != "CSB-TRACK-01" {
		t.Fatalf("Lookup(BGM) = (%q, %v)", bgm, ok)
	}

	// Bind a 128 KB 1M Word RAM bank buffer and verify relative + absolute Sub-68K addresses.
	bank1M := make([]byte, halmcd.WordRAM1MBankSize)
	cache.SetStageBuffer(bank1M)

	if err := cache.CopyToWordRAM(tiles, 0x1000); err != nil {
		t.Fatalf("CopyToWordRAM relative offset: %v", err)
	}
	if got := cache.StagedBytes(0x1000, uint32(len(tiles))); !bytes.Equal(got, []byte(tiles)) {
		t.Fatalf("StagedBytes(0x1000) = %x, want %x", got, []byte(tiles))
	}

	// Absolute Sub-68K 1M Word RAM address ($0C0000 + offset).
	if err := cache.CopyToWordRAM(bgm, halmcd.SubWordRAM1MBase+0x18000); err != nil {
		t.Fatalf("CopyToWordRAM 1M absolute: %v", err)
	}
	if got := cache.StagedBytes(0x18000, uint32(len(bgm))); string(got) != bgm {
		t.Fatalf("StagedBytes(0x18000) = %q, want %q", got, bgm)
	}

	// Out-of-bounds copy must fail fast with ErrInvalidWordRAM.
	if err := cache.CopyToWordRAM(bgm, halmcd.WordRAM1MBankSize-4); !errors.Is(err, disc.ErrInvalidWordRAM) {
		t.Fatalf("CopyToWordRAM overflow = %v, want ErrInvalidWordRAM", err)
	}
	if err := cache.CopyToWordRAM(bgm, 0x0F0000); !errors.Is(err, disc.ErrInvalidWordRAM) {
		t.Fatalf("CopyToWordRAM invalid addr = %v, want ErrInvalidWordRAM", err)
	}
}

func TestSub68KCompileCacheDriver(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(wd)
	modDir := t.TempDir()
	goMod := "module subcachecheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := "//go:build chibiten_md && chibiten_scd\n\npackage main\n\nfunc main() {}\n"
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(modDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	subSrc := `//go:build chibiten_scd_sub

package main

import "github.com/danicat/chibiten/disc"

var cache disc.Cache

func main() {
	cache = disc.NewCache(0, 0)
	data, err := cache.Load("STAGE1.PAK")
	if err == nil {
		_ = cache.CopyToWordRAM(data, 0x1000)
	}
	_ = cache.Used()
	_ = cache.Capacity()
	cache.Reset()
}
`
	if err := os.WriteFile(filepath.Join(subDir, "main.go"), []byte(subSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target:           compiler.TargetSegaCD,
		Dir:              modDir,
		Title:            "SUB CACHE CHECK",
		SegaCDSubPackage: "./sub",
	}, "."); err != nil {
		t.Fatalf("Sub-68K compile disc.Cache failed:\n%v", err)
	}
}
