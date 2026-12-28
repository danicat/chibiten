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

package disc

import (
	"encoding/binary"
	"testing"
)

func TestOpenPackFormatReadersRejectMalformed(t *testing.T) {
	emptyPack, err := BuildPack([]PackInput{{Name: "EMPTY", Data: []byte{1, 2}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStagePack(string(emptyPack)); err != ErrInvalidPack {
		t.Fatalf("OpenStagePack empty pack = %v, want ErrInvalidPack", err)
	}
	if _, err := OpenSpritePack(string(emptyPack)); err != ErrInvalidPack {
		t.Fatalf("OpenSpritePack empty pack = %v, want ErrInvalidPack", err)
	}
	if _, err := OpenCutscenePack(string(emptyPack)); err != ErrInvalidPack {
		t.Fatalf("OpenCutscenePack empty pack = %v, want ErrInvalidPack", err)
	}

	// Bad version check on each format header.
	badStageHdr := make([]byte, StageHeaderSize)
	copy(badStageHdr[0:4], StagePackMagic)
	badStageHdr[5] = 99
	badStage, _ := BuildPack([]PackInput{{Name: StageEntryHeader, Data: badStageHdr}})
	if _, err := OpenStagePack(string(badStage)); err != ErrPackVersion {
		t.Fatalf("OpenStagePack bad version = %v, want ErrPackVersion", err)
	}

	badSprHdr := make([]byte, SpriteHeaderSize)
	copy(badSprHdr[0:4], SpritePackMagic)
	badSprHdr[5] = 99
	badSpr, _ := BuildPack([]PackInput{{Name: SpriteEntryHeader, Data: badSprHdr}})
	if _, err := OpenSpritePack(string(badSpr)); err != ErrPackVersion {
		t.Fatalf("OpenSpritePack bad version = %v, want ErrPackVersion", err)
	}

	badCutHdr := make([]byte, CutsceneHeaderSize)
	copy(badCutHdr[0:4], CutscenePackMagic)
	badCutHdr[5] = 99
	badCut, _ := BuildPack([]PackInput{{Name: CutsceneEntryHeader, Data: badCutHdr}})
	if _, err := OpenCutscenePack(string(badCut)); err != ErrPackVersion {
		t.Fatalf("OpenCutscenePack bad version = %v, want ErrPackVersion", err)
	}
}

func TestOpenPackFormatReadersRejectHugeWHUint32Overflow(t *testing.T) {
	// 0x8000 * 0x10000 would overflow if multiplied by 2; use 0x8000 * 0x8000 = 0x40000000 -> *2 = 0x80000000,
	// and 0x8000 * 0xFFFF = 0x7FFF8000 -> *2 = 0xFFFF0000, and 0xFFFF * 0x8001 = 0x80007FFF -> *2 wraps uint32 to 0x0000FFFE!
	const hugeW = uint16(0xFFFF)
	const hugeH = uint16(0x8001) // uint32(hugeW)*uint32(hugeH)*2 wraps to 0xFFFE < 65536!

	t.Run("stage 16-bit map overflow", func(t *testing.T) {
		hdr := make([]byte, StageHeaderSize)
		copy(hdr[0:4], StagePackMagic)
		binary.BigEndian.PutUint16(hdr[4:6], StagePackVersion)
		binary.BigEndian.PutUint16(hdr[6:8], hugeW)
		binary.BigEndian.PutUint16(hdr[8:10], hugeH)
		hdr[27] = StageFlagMap16Bit

		pack, err := BuildPack([]PackInput{
			{Name: StageEntryHeader, Data: hdr},
			{Name: StageEntryPalettes, Data: make([]byte, StagePalettesBytes)},
			{Name: StageEntryTiles, Data: nil},
			{Name: StageEntryMetatiles, Data: nil},
			{Name: StageEntryCollision, Data: nil},
			{Name: StageEntryMap, Data: make([]byte, 0x10000)}, // > wrapped 0xFFFE, far < real 4 GiB
			{Name: StageEntrySpawns, Data: nil},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStagePack(string(pack)); err != ErrInvalidPack {
			t.Fatalf("expected ErrInvalidPack for 16-bit map W*H*2 overflow, got %v", err)
		}
	})

	t.Run("stage backdrop map overflow", func(t *testing.T) {
		hdr := make([]byte, StageHeaderSize)
		copy(hdr[0:4], StagePackMagic)
		binary.BigEndian.PutUint16(hdr[4:6], StagePackVersion)
		binary.BigEndian.PutUint16(hdr[16:18], hugeW)
		binary.BigEndian.PutUint16(hdr[18:20], hugeH)
		hdr[27] = StageFlagHasBackdrop

		pack, err := BuildPack([]PackInput{
			{Name: StageEntryHeader, Data: hdr},
			{Name: StageEntryPalettes, Data: make([]byte, StagePalettesBytes)},
			{Name: StageEntryTiles, Data: nil},
			{Name: StageEntryMetatiles, Data: nil},
			{Name: StageEntryCollision, Data: nil},
			{Name: StageEntryMap, Data: nil},
			{Name: StageEntrySpawns, Data: nil},
			{Name: StageEntryBackdropMap, Data: make([]byte, 0x10000)},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStagePack(string(pack)); err != ErrInvalidPack {
			t.Fatalf("expected ErrInvalidPack for backdrop W*H*2 overflow, got %v", err)
		}
	})

	t.Run("cutscene panel map and overlay sheet map overflow", func(t *testing.T) {
		hdr := make([]byte, CutsceneHeaderSize)
		copy(hdr[0:4], CutscenePackMagic)
		binary.BigEndian.PutUint16(hdr[4:6], CutscenePackVersion)
		binary.BigEndian.PutUint16(hdr[8:10], 1) // PanelCount = 1

		pnl := make([]byte, CutscenePanelRecordSize)
		binary.BigEndian.PutUint16(pnl[0:2], hugeW)
		binary.BigEndian.PutUint16(pnl[2:4], hugeH)

		ovlSh := make([]byte, CutsceneOverlaySheetRecordSize)
		binary.BigEndian.PutUint16(ovlSh[0:2], hugeW)
		binary.BigEndian.PutUint16(ovlSh[2:4], hugeH)

		pack, err := BuildPack([]PackInput{
			{Name: CutsceneEntryHeader, Data: hdr},
			{Name: CutsceneEntryParts, Data: nil},
			{Name: CutsceneEntryPanels, Data: pnl},
			{Name: CutsceneEntryPalettes, Data: make([]byte, CutscenePaletteSetBytes)},
			{Name: CutsceneEntryPanelTiles, Data: nil},
			{Name: CutsceneEntryPanelMaps, Data: make([]byte, 0x10000)},
			{Name: CutsceneEntryOverlayMaps, Data: make([]byte, 0x10000)},
			{Name: CutsceneEntryOverlaySheets, Data: ovlSh},
			{Name: CutsceneEntryShots, Data: nil},
		})
		if err != nil {
			t.Fatal(err)
		}
		cv, err := OpenCutscenePack(string(pack))
		if err != nil {
			t.Fatalf("OpenCutscenePack: %v", err)
		}
		if _, ok := cv.PanelMap(0); ok {
			t.Fatal("expected PanelMap(0) to return ok=false on huge W*H uint32 overflow")
		}
		if _, ok := cv.OverlaySheetMap(0); ok {
			t.Fatal("expected OverlaySheetMap(0) to return ok=false on huge W*H uint32 overflow")
		}
	})
}
