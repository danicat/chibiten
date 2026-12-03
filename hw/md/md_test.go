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

package md_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/hw/md"
	"github.com/danicat/chibiten/internal/compiler"
)

func TestHWMDDirectHelpersDesktop(t *testing.T) {
	if got := md.PackBGR333(7, 3, 1); got != (1<<9)|(3<<5)|(7<<1) {
		t.Fatalf("PackBGR333(7,3,1) = 0x%04X", got)
	}
	if cell := md.PackCell(42, 2, true, false, true); (cell & 0x07FF) != 42 {
		t.Fatalf("PackCell tile bits = %d, want 42", cell&0x07FF)
	}
	md.WriteYM2612Reg(0, 0x28, 0x00)
	md.SetYM2612DAC(true)
	md.WriteYM2612DAC(0x80)
	md.SetYM2612DAC(false)
	md.WritePSGRaw(0x9F)
	md.Z80WriteRAM(0x10, 0x5A)
	if got := md.Z80ReadRAM(0x10); got != 0x5A {
		t.Fatalf("Z80ReadRAM(0x10) = 0x%02X, want 0x5A", got)
	}
}

func TestHWMDStrictHardwareGoMegaDriveBuild(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	modDir := t.TempDir()
	goMod := "module hwmdcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/hw/md"
)

type rawGame struct {
	inited bool
}

var g rawGame

func (g *rawGame) Update() error {
	if !g.inited {
		g.inited = true
		md.SetCRAMColor(0, 0, md.PackBGR333(0, 1, 3))
		md.WriteYM2612Reg(0, 0x28, 0x00)
		md.WritePSGRaw(0x9F)
		md.Z80BusRequest()
		md.Z80WriteRAM(0x20, 0xA5)
		_ = md.Z80ReadRAM(0x20)
		md.Z80BusRelease()
		_ = md.ReadHVCounter()
		_ = md.ReadIOVersion()
	}
	return nil
}

func (g *rawGame) Draw(scr *chibiten.Screen) {
	scr.Commit()
}

func (g *rawGame) Layout(w, h int) (int, int) {
	return md.ScreenWidth, md.ScreenHeight
}

func main() {
	_ = chibiten.Run(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "HW MD ESCAPE",
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build with hw/md failed:\n%v", err)
	}
	if len(res.ROM) < 0x400 {
		t.Fatalf("ROM unexpectedly small: %d bytes", len(res.ROM))
	}
}
