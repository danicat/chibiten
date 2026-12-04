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

package rom

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestBuildAndParseISO9660RoundTrip(t *testing.T) {
	sysArea := make([]byte, 2048)
	copy(sysArea, "SEGADISCSYSTEM  ")

	mainData := bytes.Repeat([]byte{0xAB, 0xCD}, 1500) // 3000 bytes (spans 2 sectors)
	levelData := []byte("LEVEL_1_DATA_PAYLOAD")

	img, err := BuildISO9660(ISOConfig{
		SystemArea:    sysArea,
		SystemID:      "SEGA SEGACD",
		VolumeID:      "CHIBI_TEST",
		PublisherID:   "CHIBITEN",
		ApplicationID: "CHIBITEN",
		Files: []ISOFile{
			{Name: "level1.dat", Data: levelData},
			{Name: "main.bin;1", Data: mainData},
			{Name: "EMPTY.TXT", Data: nil},
		},
	})
	if err != nil {
		t.Fatalf("BuildISO9660 failed: %v", err)
	}

	if len(img.Data)%ISOSectorSize != 0 {
		t.Fatalf("ISO length %d not sector-aligned", len(img.Data))
	}
	if uint32(len(img.Data)/ISOSectorSize) != img.VolumeSectors {
		t.Fatalf("VolumeSectors=%d, actual=%d", img.VolumeSectors, len(img.Data)/ISOSectorSize)
	}

	// Verify System Area preserved at LBA 0.
	if got := string(img.Data[:16]); got != "SEGADISCSYSTEM  " {
		t.Fatalf("LBA 0 magic = %q", got)
	}

	// Verify Type-L and Type-M path tables at LBA 18 and 19.
	lPath := img.Data[ISOLPathTableSector*ISOSectorSize:]
	mPath := img.Data[ISOMPathTableSector*ISOSectorSize:]
	if got := binary.LittleEndian.Uint32(lPath[2:6]); got != ISORootDirSector {
		t.Fatalf("Type-L path table root LBA = %d, want %d", got, ISORootDirSector)
	}
	if got := binary.BigEndian.Uint32(mPath[2:6]); got != ISORootDirSector {
		t.Fatalf("Type-M path table root LBA = %d, want %d", got, ISORootDirSector)
	}

	parsed, err := ParseISO9660(img.Data)
	if err != nil {
		t.Fatalf("ParseISO9660 failed: %v", err)
	}
	if parsed.SystemID != "SEGA SEGACD" || parsed.VolumeID != "CHIBI_TEST" {
		t.Fatalf("unexpected IDs: system=%q volume=%q", parsed.SystemID, parsed.VolumeID)
	}
	if len(parsed.Files) != 3 {
		t.Fatalf("parsed file count = %d, want 3", len(parsed.Files))
	}

	gotMain, err := parsed.ReadFile("MAIN.BIN")
	if err != nil {
		t.Fatalf("ReadFile(MAIN.BIN): %v", err)
	}
	if !bytes.Equal(gotMain, mainData) {
		t.Fatalf("MAIN.BIN payload mismatch")
	}

	gotLevel, err := parsed.ReadFile("level1.dat")
	if err != nil {
		t.Fatalf("ReadFile(level1.dat): %v", err)
	}
	if !bytes.Equal(gotLevel, levelData) {
		t.Fatalf("LEVEL1.DAT payload mismatch: got %q", gotLevel)
	}

	gotEmpty, err := parsed.ReadFile("EMPTY.TXT")
	if err != nil {
		t.Fatalf("ReadFile(EMPTY.TXT): %v", err)
	}
	if len(gotEmpty) != 0 {
		t.Fatalf("EMPTY.TXT len = %d, want 0", len(gotEmpty))
	}
}

func TestISO9660MultiSectorRootDirectory(t *testing.T) {
	// 60 files * ~48 bytes/record > 2048 bytes -> forces multi-sector root directory.
	files := make([]ISOFile, 0, 60)
	for i := 0; i < 60; i++ {
		files = append(files, ISOFile{
			Name: fmt.Sprintf("FILE_%03d.BIN", i),
			Data: []byte(fmt.Sprintf("payload-%03d", i)),
		})
	}
	img, err := BuildISO9660(ISOConfig{Files: files})
	if err != nil {
		t.Fatalf("BuildISO9660 failed: %v", err)
	}
	if img.RootDirSize <= ISOSectorSize {
		t.Fatalf("expected multi-sector root directory, got RootDirSize=%d", img.RootDirSize)
	}

	parsed, err := ParseISO9660(img.Data)
	if err != nil {
		t.Fatalf("ParseISO9660 failed: %v", err)
	}
	if len(parsed.Files) != 60 {
		t.Fatalf("parsed %d files, want 60", len(parsed.Files))
	}
	for i := 0; i < 60; i++ {
		name := fmt.Sprintf("FILE_%03d.BIN", i)
		got, err := parsed.ReadFile(name)
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", name, err)
		}
		want := fmt.Sprintf("payload-%03d", i)
		if string(got) != want {
			t.Fatalf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestISO9660ValidationErrors(t *testing.T) {
	badNames := []string{
		"",
		"TOOLONGNAME.BIN",
		"NAME.LONG",
		"DIR/FILE.BIN",
		"BAD-CHAR.BIN",
		"A.B.C",
	}
	for _, name := range badNames {
		if _, err := NormalizeISO9660Name(name); err == nil {
			t.Errorf("NormalizeISO9660Name(%q) unexpectedly succeeded", name)
		}
	}

	if _, err := BuildISO9660(ISOConfig{SystemArea: make([]byte, ISOSystemAreaBytes+1)}); err == nil {
		t.Errorf("expected error for oversized SystemArea")
	}
	if _, err := BuildISO9660(ISOConfig{
		Files: []ISOFile{
			{Name: "main.bin", Data: []byte{1}},
			{Name: "MAIN.BIN;1", Data: []byte{2}},
		},
	}); err == nil {
		t.Errorf("expected error for duplicate normalized filename")
	}

	if _, err := ParseISO9660(make([]byte, 100)); err == nil {
		t.Errorf("expected error for truncated ISO")
	}
	if _, err := ParseISO9660(make([]byte, 20*ISOSectorSize)); err == nil {
		t.Errorf("expected error for zeroed PVD")
	}
}
