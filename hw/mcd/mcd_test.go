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

package mcd_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/hw/mcd"
	"github.com/danicat/chibiten/internal/compiler"
)

func TestHWMCDDesktopHelpersAndFailFast(t *testing.T) {
	if fd := mcd.CalcPCMFreqStep(mcd.PCMSampleRateHz); fd != 0x0800 {
		t.Fatalf("CalcPCMFreqStep(32552) = 0x%04X, want 0x0800", fd)
	}
	if pan := mcd.PackPCMPan(15, 15); pan != 0xFF {
		t.Fatalf("PackPCMPan(15, 15) = 0x%02X, want 0xFF", pan)
	}
	packed := mcd.PackFilename12("main.bin")
	unpacked := mcd.UnpackFilename12(packed)
	if string(unpacked[:8]) != "MAIN.BIN" {
		t.Fatalf("UnpackFilename12 = %q, want MAIN.BIN", string(unpacked[:8]))
	}
	if got := mcd.WordRAM2MAddrMain(0x200); got != 0x200200 {
		t.Fatalf("WordRAM2MAddrMain(0x200) = 0x%X, want 0x200200", got)
	}
	var trace [8]byte
	if err := mcd.EncodeASICTraceIdentity(trace[:], 0, 1, 0, 0); err != nil {
		t.Fatalf("EncodeASICTraceIdentity: %v", err)
	}
	if trace[4] != 0x08 || trace[5] != 0x00 {
		t.Fatalf("unexpected identity DeltaX: %x", trace[4:6])
	}

	if err := mcd.PlayCDDATrack(2, true); !errors.Is(err, mcd.ErrHardwareRequired) {
		t.Fatalf("PlayCDDATrack got %v, want ErrHardwareRequired", err)
	}
	if _, err := mcd.Ping(); !errors.Is(err, mcd.ErrHardwareRequired) {
		t.Fatalf("Ping got %v, want ErrHardwareRequired", err)
	}
	if err := mcd.RunASIC(mcd.ASICParams{HDotSize: 256, VDotSize: 224}); !errors.Is(err, mcd.ErrHardwareRequired) {
		t.Fatalf("RunASIC got %v, want ErrHardwareRequired", err)
	}
	if err := mcd.StartStreamPRG(20, 1, mcd.PRGStreamBase); !errors.Is(err, mcd.ErrHardwareRequired) {
		t.Fatalf("StartStreamPRG got %v, want ErrHardwareRequired", err)
	}
	if _, _, err := mcd.PollStreamPRG(); !errors.Is(err, mcd.ErrHardwareRequired) {
		t.Fatalf("PollStreamPRG got %v, want ErrHardwareRequired", err)
	}
	if err := mcd.CopyPRGToWordRAM(mcd.PRGStreamBase, 0, 2048); !errors.Is(err, mcd.ErrHardwareRequired) {
		t.Fatalf("CopyPRGToWordRAM got %v, want ErrHardwareRequired", err)
	}
	if err := mcd.PlayPCMAsync(mcd.PCMChannel{Channel: 0}); !errors.Is(err, mcd.ErrHardwareRequired) {
		t.Fatalf("PlayPCMAsync got %v, want ErrHardwareRequired", err)
	}
	if err := mcd.HandWordRAMToSubAsync(); !errors.Is(err, mcd.ErrHardwareRequired) {
		t.Fatalf("HandWordRAMToSubAsync got %v, want ErrHardwareRequired", err)
	}
	if mcd.IsWordRAMMainReady() {
		t.Fatalf("IsWordRAMMainReady() = true on host, want false")
	}
	if err := mcd.KickASICAsync(0x8001, 1, 2); !errors.Is(err, mcd.ErrHardwareRequired) {
		t.Fatalf("KickASICAsync got %v, want ErrHardwareRequired", err)
	}
}

func TestHWMCDStrictHardwareGoBuild(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	modDir := t.TempDir()
	goMod := "module hwmcdcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/hw/mcd"
)

type cdGame struct {
	inited bool
	buf    [16]byte
}

var g cdGame

func (g *cdGame) Update() error {
	if !g.inited {
		g.inited = true
		_ = mcd.InitGateArray(mcd.GateArrayControl{SubResetReleased: true})
		_, _ = mcd.Ping()
		_ = mcd.PlayCDDATrack(2, true)
		_ = mcd.PauseCDDA(false)
		_, _ = mcd.FindISOFile("LEVEL1.DAT")
		_ = mcd.ReadCDSector(mcd.CDSectorRequest{LBA: 20, Count: 1, DestAddr: 0}, g.buf[:])
		_ = mcd.StartStreamPRG(20, 1, mcd.PRGStreamBase)
		_, _, _ = mcd.PollStreamPRG()
		_ = mcd.CopyPRGToWordRAM(mcd.PRGStreamBase, 0, 2048)
		_ = mcd.ReadBURAM(0, 16, 0, g.buf[:])
		_ = mcd.WriteBURAM(0, 0, g.buf[:])
		_ = mcd.UploadPCM(0, 0, g.buf[:])
		_ = mcd.PlayPCM(mcd.PCMChannel{
			Channel:  0,
			Env:      0xFF,
			Pan:      mcd.PackPCMPan(15, 15),
			FreqStep: mcd.CalcPCMFreqStep(16000),
		})
		_ = mcd.PlayPCMAsync(mcd.PCMChannel{
			Channel:  1,
			Env:      0xFF,
			Pan:      mcd.PackPCMPan(15, 15),
			FreqStep: mcd.CalcPCMFreqStep(16000),
		})
		_ = mcd.StopPCM(0x01)
		_ = mcd.RunASIC(mcd.ASICParams{
			StampMapAddr:    0x00400,
			ImageBufferAddr: 0x10000,
			TraceTableAddr:  0x20000,
			HDotSize:        256,
			VDotSize:        224,
			VCellSize:       27,
		})
		_ = mcd.HandWordRAMToSubAsync()
		_ = mcd.IsWordRAMMainReady()
		_ = mcd.KickASICAsync(0x8001, 10, 20)
		_ = mcd.StopCDDA()
	}
	return nil
}

func (g *cdGame) Draw(scr *chibiten.Screen) {
	scr.Commit()
}

func (g *cdGame) Layout(w, h int) (int, int) {
	return 320, 224
}

func main() {
	_ = chibiten.Run(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetSegaCD,
		Dir:    modDir,
		Title:  "HW MCD ESCAPE",
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build with hw/mcd failed:\n%v", err)
	}
	if len(res.ROM) < 0x400 {
		t.Fatalf("ROM unexpectedly small: %d bytes", len(res.ROM))
	}
}
