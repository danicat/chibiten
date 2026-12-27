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

package sram

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/engine"
	"github.com/danicat/chibiten/target"
)

func TestSRAMReadWriteClearAndBounds(t *testing.T) {
	engine.ResetDefaultDesktopSRAM()

	sz := Size()
	if sz == 0 {
		t.Fatalf("Size() = 0")
	}

	var scratch [4]byte
	if err := Read(sz, scratch[:1]); err == nil {
		t.Fatalf("expected out-of-bounds Read error")
	}
	if err := Write(sz-1, scratch[:2]); err == nil {
		t.Fatalf("expected out-of-bounds Write error")
	}

	payload := []byte("LUNASAVE")
	if err := Write(16, payload); err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	var got [8]byte
	if err := Read(16, got[:]); err != nil {
		t.Fatalf("Read failed: %v", err)
	}
	if string(got[:]) != "LUNASAVE" {
		t.Fatalf("Read got %q, want LUNASAVE", got[:])
	}
	if err := Commit(); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}

	if err := Clear(); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	if err := Read(16, got[:]); err != nil {
		t.Fatalf("Read after Clear failed: %v", err)
	}
	for i, b := range got {
		if b != 0 {
			t.Fatalf("expected zeroed byte at %d after Clear, got %d", i, b)
		}
	}
}

func TestSRAMTypedBigEndianRoundTripAndBounds(t *testing.T) {
	engine.ResetDefaultDesktopSRAM()

	if err := WriteUint8(8, 0xAB); err != nil {
		t.Fatalf("WriteUint8 failed: %v", err)
	}
	if err := WriteUint16(10, 0x1234); err != nil {
		t.Fatalf("WriteUint16 failed: %v", err)
	}
	if err := WriteUint32(12, 0x89ABCDEF); err != nil {
		t.Fatalf("WriteUint32 failed: %v", err)
	}

	v8, err := ReadUint8(8)
	if err != nil || v8 != 0xAB {
		t.Fatalf("ReadUint8 got (0x%02X, %v), want 0xAB", v8, err)
	}
	v16, err := ReadUint16(10)
	if err != nil || v16 != 0x1234 {
		t.Fatalf("ReadUint16 got (0x%04X, %v), want 0x1234", v16, err)
	}
	v32, err := ReadUint32(12)
	if err != nil || v32 != 0x89ABCDEF {
		t.Fatalf("ReadUint32 got (0x%08X, %v), want 0x89ABCDEF", v32, err)
	}

	var raw [6]byte
	if err := Read(10, raw[:]); err != nil {
		t.Fatalf("raw Read failed: %v", err)
	}
	wantRaw := [6]byte{0x12, 0x34, 0x89, 0xAB, 0xCD, 0xEF}
	if raw != wantRaw {
		t.Fatalf("raw bytes = % x, want % x (big-endian)", raw, wantRaw)
	}

	sz := Size()
	if _, err := ReadUint8(sz); err == nil {
		t.Fatal("expected out-of-bounds ReadUint8 error")
	}
	if err := WriteUint8(sz, 1); err == nil {
		t.Fatal("expected out-of-bounds WriteUint8 error")
	}
	if _, err := ReadUint16(sz - 1); err == nil {
		t.Fatal("expected out-of-bounds ReadUint16 error")
	}
	if err := WriteUint16(sz-1, 1); err == nil {
		t.Fatal("expected out-of-bounds WriteUint16 error")
	}
	if _, err := ReadUint32(sz - 3); err == nil {
		t.Fatal("expected out-of-bounds ReadUint32 error")
	}
	if err := WriteUint32(sz-3, 1); err == nil {
		t.Fatal("expected out-of-bounds WriteUint32 error")
	}
}

func TestStrictHardwareGoCheckAndBuildSRAM(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(wd)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./sram"); err != nil {
		t.Fatalf("chibiten check ./sram failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module sramcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/sram"
)

type game struct{}

var g game

func (g *game) Update() error            { return nil }
func (g *game) Draw(scr *chibiten.Screen) {}
func (g *game) Layout(w, h int) (int, int) { return 320, 224 }

func main() {
	_ = sram.WriteUint8(0, 1)
	_ = sram.WriteUint16(2, 0x1234)
	_ = sram.WriteUint32(4, 0x12345678)
	_, _ = sram.ReadUint8(0)
	_, _ = sram.ReadUint16(2)
	_, _ = sram.ReadUint32(4)
	_ = sram.Commit()
	_ = chibiten.Run(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "SRAM TYPED CHECK",
	}, "."); err != nil {
		t.Fatalf("compiler.Build Mega Drive failed:\n%v", err)
	}
}

func TestSub68KCompileSRAMDriver(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(wd)
	modDir := t.TempDir()
	goMod := "module subsramcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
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

import "github.com/danicat/chibiten/sram"

func main() {
	var buf [8]byte
	_ = sram.Size()
	_ = sram.Write(0, buf[:])
	_ = sram.Read(0, buf[:])
	_ = sram.WriteUint16(16, 0x1234)
	_, _ = sram.ReadUint16(16)
	_ = sram.Clear()
	_ = sram.Commit()
}
`
	if err := os.WriteFile(filepath.Join(subDir, "main.go"), []byte(subSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target:           compiler.TargetSegaCD,
		Dir:              modDir,
		Title:            "SUB SRAM CHECK",
		SegaCDSubPackage: "./sub",
	}, "."); err != nil {
		t.Fatalf("Sub-68K compile sram driver failed:\n%v", err)
	}
}

func TestSRAMDesktopSegaCDClampAndUnrestricted(t *testing.T) {
	t.Cleanup(func() {
		_ = target.SetDesktopTarget("md")
		target.SetUnrestricted(false)
		engine.ResetDefaultDesktopSRAM()
	})
	engine.ResetDefaultDesktopSRAM()

	if err := target.SetDesktopTarget("scd"); err != nil {
		t.Fatalf("SetDesktopTarget(scd): %v", err)
	}
	target.SetUnrestricted(false)

	if got := Size(); got != 8000 {
		t.Fatalf("Sega CD desktop Size() = %d, want 8000", got)
	}
	var scratch [4]byte
	if err := Write(8000, scratch[:1]); err == nil {
		t.Fatal("expected Write at offset 8000 to fail on Sega CD desktop")
	}
	if err := Read(7999, scratch[:2]); err == nil {
		t.Fatal("expected Read crossing 8000 to fail on Sega CD desktop")
	}
	if err := Write(7996, scratch[:]); err != nil {
		t.Fatalf("Write within 8000 failed: %v", err)
	}
	if err := Clear(); err != nil {
		t.Fatalf("Clear() on Sega CD desktop failed: %v", err)
	}

	target.SetUnrestricted(true)
	if got := Size(); got != engine.SRAMSize() {
		t.Fatalf("Unrestricted Sega CD desktop Size() = %d, want %d", got, engine.SRAMSize())
	}
}

func TestSRAMSlotStoreFirstBootAndOffsetZeroPreserve(t *testing.T) {
	// Regression P0-S2: fresh Sega CD SRAM returns (0, false, nil) on first boot,
	// and writing a SlotStore header at offset 0 preserves slots stored >= offset 64.
	t.Cleanup(func() {
		_ = target.SetDesktopTarget("md")
		target.SetUnrestricted(false)
		engine.ResetDefaultDesktopSRAM()
	})
	engine.ResetDefaultDesktopSRAM()
	if err := target.SetDesktopTarget("scd"); err != nil {
		t.Fatalf("SetDesktopTarget(scd): %v", err)
	}
	target.SetUnrestricted(false)

	store := SlotStore{
		BaseOffset:  0,
		SlotStride:  80,
		PayloadSize: 64,
		SlotCount:   4,
		Version:     1,
		Magic:       [4]byte{'C', 'H', 'B', '1'},
	}
	var out [64]byte
	if _, ok, err := store.Load(0, out[:]); err != nil || ok {
		t.Fatalf("first-boot Load = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
	var payload0, payload1 [64]byte
	for i := range payload0 {
		payload0[i] = byte(0x10 + i)
		payload1[i] = byte(0xA0 + i)
	}
	// Save slot 1 (offset 80 >= 64), then save slot 0 (offset 0) and confirm slot 1 stays intact.
	if err := store.Save(1, payload1[:]); err != nil {
		t.Fatalf("Save slot 1: %v", err)
	}
	if err := store.Save(0, payload0[:]); err != nil {
		t.Fatalf("Save slot 0: %v", err)
	}
	if _, ok, err := store.Load(1, out[:]); err != nil || !ok || out[0] != 0xA0 || out[63] != byte(0xA0+63) {
		t.Fatalf("Load slot 1 after offset-0 save = (ok=%v, err=%v, b0=0x%02X, b63=0x%02X)", ok, err, out[0], out[63])
	}
}
