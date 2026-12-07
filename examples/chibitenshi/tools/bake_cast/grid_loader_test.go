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

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadASCIIGridBankValidAndInvalid(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.txt")
	content := "# comment\n# FRAME 0\n.12F\n3a..\n# FRAME 1\n0000\nFFFF\n"
	if err := os.WriteFile(good, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	frames, err := loadASCIIGridBank(good, 2, 4, 2)
	if err != nil {
		t.Fatalf("loadASCIIGridBank valid failed: %v", err)
	}
	if len(frames) != 2 {
		t.Fatalf("got %d frames, want 2", len(frames))
	}
	if frames[0].Get(0, 0) != 0 || frames[0].Get(1, 0) != 1 || frames[0].Get(3, 0) != 15 || frames[0].Get(1, 1) != 10 {
		t.Fatalf("unexpected decoded pixels in frame 0")
	}
	if frames[1].Get(0, 1) != 15 {
		t.Fatalf("unexpected decoded pixel in frame 1: got %d, want 15", frames[1].Get(0, 1))
	}

	// Bad palette char must fail fast.
	badChar := filepath.Join(dir, "badchar.txt")
	if err := os.WriteFile(badChar, []byte("# FRAME 0\n.1Z3\n....\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadASCIIGridBank(badChar, 1, 4, 2); err == nil {
		t.Fatalf("expected invalid palette char to fail")
	}

	// Missing frame must fail fast.
	short := filepath.Join(dir, "short.txt")
	if err := os.WriteFile(short, []byte("# FRAME 0\n....\n....\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadASCIIGridBank(short, 2, 4, 2); err == nil {
		t.Fatalf("expected short frame count to fail")
	}
}

func TestStage1GrassGridLoadsCleanly(t *testing.T) {
	grassPath := filepath.Join("grids", "stage1_grass_top.txt")
	frames, err := loadASCIIGridBank(grassPath, 1, meadowTopRowTiles*8, 8)
	if err != nil {
		t.Fatalf("load %s: %v", grassPath, err)
	}
	if len(frames) != 1 || frames[0].W != 128 || frames[0].H != 8 {
		t.Fatalf("unexpected grass grid dimensions")
	}
}
