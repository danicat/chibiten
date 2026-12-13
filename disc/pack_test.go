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
	"encoding/binary"
	"errors"
	"testing"
	"testing/fstest"
	"unsafe"

	"github.com/danicat/chibiten/disc"
)

func TestBuildAndOpenPackRoundTrip(t *testing.T) {
	entries := []disc.PackInput{
		{Name: "font", Data: []byte{0x11, 0x22, 0x33}}, // odd length -> must be 2-byte aligned
		{Name: "HERO_SPR", Data: []byte("HERO-48x32-TILES")},
		{Name: "EMPTY", Data: nil},
		{Name: "sfx.z80", Data: []byte{0xDE, 0xAD, 0xBE, 0xEF, 0x42}},
	}
	raw, err := disc.BuildPack(entries)
	if err != nil {
		t.Fatalf("BuildPack failed: %v", err)
	}
	if len(raw)%2 != 0 {
		t.Fatalf("BuildPack output length %d is not 2-byte aligned", len(raw))
	}

	// Verify exact binary layout: 8-byte header + 4*16-byte directory + 2-byte-aligned payloads.
	if string(raw[0:4]) != "CPAK" {
		t.Fatalf("magic = %q, want CPAK", string(raw[0:4]))
	}
	if ver := binary.BigEndian.Uint16(raw[4:6]); ver != 1 {
		t.Fatalf("version = %d, want 1", ver)
	}
	if cnt := binary.BigEndian.Uint16(raw[6:8]); cnt != 4 {
		t.Fatalf("count = %d, want 4", cnt)
	}

	rawStr := string(raw)
	pack, err := disc.OpenPack(rawStr)
	if err != nil {
		t.Fatalf("OpenPack failed: %v", err)
	}
	if pack.Count() != 4 {
		t.Fatalf("Count() = %d, want 4", pack.Count())
	}

	// Verify case-insensitive lookup and zero-copy aliasing into rawStr.
	basePtr := uintptr(unsafe.Pointer(unsafe.StringData(rawStr)))
	endPtr := basePtr + uintptr(len(rawStr))

	gotFont, ok := pack.Lookup("FONT")
	if !ok || len(gotFont) != 3 || gotFont[0] != 0x11 || gotFont[2] != 0x33 {
		t.Fatalf("Lookup(FONT) = (%x, %v)", gotFont, ok)
	}
	fontPtr := uintptr(unsafe.Pointer(unsafe.StringData(gotFont)))
	if fontPtr < basePtr || fontPtr >= endPtr {
		t.Fatalf("Lookup(FONT) is not zero-copy inside backing string")
	}
	if (fontPtr-basePtr)%2 != 0 {
		t.Fatalf("Lookup(FONT) offset %d is not 2-byte aligned", fontPtr-basePtr)
	}

	gotHero, ok := pack.Lookup("hero_spr")
	if !ok || gotHero != "HERO-48x32-TILES" {
		t.Fatalf("Lookup(hero_spr) = (%q, %v)", gotHero, ok)
	}
	heroPtr := uintptr(unsafe.Pointer(unsafe.StringData(gotHero)))
	if (heroPtr-basePtr)%2 != 0 {
		t.Fatalf("Lookup(hero_spr) offset %d is not 2-byte aligned", heroPtr-basePtr)
	}

	gotEmpty, ok := pack.Lookup("empty")
	if !ok || len(gotEmpty) != 0 {
		t.Fatalf("Lookup(empty) = (%q, %v), want (\"\", true)", gotEmpty, ok)
	}

	gotSFX, ok := pack.Lookup("SFX.Z80")
	if !ok || len(gotSFX) != 5 || gotSFX[4] != 0x42 {
		t.Fatalf("Lookup(SFX.Z80) = (%x, %v)", gotSFX, ok)
	}

	// Missing and invalid-length lookups.
	if _, ok := pack.Lookup("MISSING"); ok {
		t.Fatal("Lookup(MISSING) unexpectedly succeeded")
	}
	if _, ok := pack.Lookup(""); ok {
		t.Fatal("Lookup(\"\") unexpectedly succeeded")
	}
	if _, ok := pack.Lookup("TOOLONG99"); ok {
		t.Fatal("Lookup(TOOLONG99) unexpectedly succeeded")
	}
	if _, ok := pack.Lookup("FON"); ok {
		t.Fatal("Lookup(FON) prefix unexpectedly matched FONT")
	}

	// Indexed access + EntryName.
	wantNames := []string{"FONT", "HERO_SPR", "EMPTY", "SFX.Z80"}
	for i, wantName := range wantNames {
		name, ok := pack.EntryName(i)
		if !ok || name != wantName {
			t.Fatalf("EntryName(%d) = (%q, %v), want (%q, true)", i, name, ok, wantName)
		}
		payload, ok := pack.Entry(i)
		if !ok || len(payload) != len(entries[i].Data) {
			t.Fatalf("Entry(%d) = (len=%d, %v), want (len=%d, true)", i, len(payload), ok, len(entries[i].Data))
		}
	}
	if _, ok := pack.Entry(-1); ok {
		t.Fatal("Entry(-1) unexpectedly succeeded")
	}
	if _, ok := pack.Entry(4); ok {
		t.Fatal("Entry(4) unexpectedly succeeded")
	}
	if _, ok := pack.EntryName(4); ok {
		t.Fatal("EntryName(4) unexpectedly succeeded")
	}
}

func TestPackWithArenaLoad(t *testing.T) {
	t.Cleanup(func() { disc.SetFS(nil) })

	raw, err := disc.BuildPack([]disc.PackInput{
		{Name: "STAGE1", Data: []byte("CANYON-STAMP-MAP")},
		{Name: "PALETTE", Data: []byte{0x0E, 0xEE, 0x00, 0x44}},
	})
	if err != nil {
		t.Fatal(err)
	}
	disc.SetFS(fstest.MapFS{
		"BOOT.PAK": &fstest.MapFile{Data: raw},
	})

	arena := disc.NewArena(0, 4096)
	blob, err := arena.Load("BOOT.PAK")
	if err != nil {
		t.Fatalf("Arena.Load(BOOT.PAK): %v", err)
	}
	pack, err := disc.OpenPack(blob)
	if err != nil {
		t.Fatalf("OpenPack: %v", err)
	}
	stage, ok := pack.Lookup("STAGE1")
	if !ok || stage != "CANYON-STAMP-MAP" {
		t.Fatalf("Lookup(STAGE1) = (%q, %v)", stage, ok)
	}
}

func TestBuildPackValidationErrors(t *testing.T) {
	if _, err := disc.BuildPack([]disc.PackInput{{Name: "", Data: []byte{1}}}); !errors.Is(err, disc.ErrPackEntryName) {
		t.Fatalf("empty name got %v, want ErrPackEntryName", err)
	}
	if _, err := disc.BuildPack([]disc.PackInput{{Name: "123456789", Data: []byte{1}}}); !errors.Is(err, disc.ErrPackEntryName) {
		t.Fatalf("9-char name got %v, want ErrPackEntryName", err)
	}
	if _, err := disc.BuildPack([]disc.PackInput{{Name: "BAD NAME", Data: []byte{1}}}); !errors.Is(err, disc.ErrPackEntryName) {
		t.Fatalf("space in name got %v, want ErrPackEntryName", err)
	}
	if _, err := disc.BuildPack([]disc.PackInput{
		{Name: "hero", Data: []byte{1}},
		{Name: "HERO", Data: []byte{2}},
	}); !errors.Is(err, disc.ErrPackDuplicate) {
		t.Fatalf("duplicate name got %v, want ErrPackDuplicate", err)
	}
}

func TestOpenPackFailFastCorruption(t *testing.T) {
	valid, err := disc.BuildPack([]disc.PackInput{
		{Name: "A", Data: []byte{1, 2, 3, 4}},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Truncated header.
	if _, err := disc.OpenPack("CPAK"); !errors.Is(err, disc.ErrInvalidPack) {
		t.Fatalf("truncated header got %v, want ErrInvalidPack", err)
	}

	// Bad magic.
	badMagic := append([]byte(nil), valid...)
	badMagic[0] = 'X'
	if _, err := disc.OpenPack(string(badMagic)); !errors.Is(err, disc.ErrInvalidPack) {
		t.Fatalf("bad magic got %v, want ErrInvalidPack", err)
	}

	// Unsupported version.
	badVer := append([]byte(nil), valid...)
	binary.BigEndian.PutUint16(badVer[4:6], 2)
	if _, err := disc.OpenPack(string(badVer)); !errors.Is(err, disc.ErrPackVersion) {
		t.Fatalf("bad version got %v, want ErrPackVersion", err)
	}

	// Truncated directory.
	badCnt := append([]byte(nil), valid...)
	binary.BigEndian.PutUint16(badCnt[6:8], 10)
	if _, err := disc.OpenPack(string(badCnt)); !errors.Is(err, disc.ErrInvalidPack) {
		t.Fatalf("truncated dir got %v, want ErrInvalidPack", err)
	}

	// Odd (unaligned) payload offset.
	oddOff := append([]byte(nil), valid...)
	binary.BigEndian.PutUint32(oddOff[16:20], 25)
	if _, err := disc.OpenPack(string(oddOff)); !errors.Is(err, disc.ErrInvalidPack) {
		t.Fatalf("odd offset got %v, want ErrInvalidPack", err)
	}

	// Out-of-bounds payload length.
	oobLen := append([]byte(nil), valid...)
	binary.BigEndian.PutUint32(oobLen[20:24], 999)
	if _, err := disc.OpenPack(string(oobLen)); !errors.Is(err, disc.ErrInvalidPack) {
		t.Fatalf("oob length got %v, want ErrInvalidPack", err)
	}
}
