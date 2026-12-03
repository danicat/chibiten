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

package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
)

type uiTestGame struct {
	font   Font
	tb     TextBox
	bar    Bar
	menu   Menu
	inited bool
	action uint8
	hex    uint8
}

func (g *uiTestGame) Layout(w, h int) (int, int) { return 320, 224 }

func (g *uiTestGame) Step(scr *chibiten.Screen) error {
	if !g.inited {
		g.inited = true
		scr.SetDisplayMode(false, false)
		scr.SetVRAMLayout(0xC000, 0xE000, 0xB000, 0xF800, 0xFC00)
		scr.SetPlaneSize(chibiten.PlaneSize64x32)
		scr.SetWindow(false, 0, true, 20)
		scr.SetDisplayEnabled(true)
	}
	switch g.action {
	case 1:
		g.action = 0
		g.font.DrawText(scr, chibiten.PlaneA, 2, 1, "HI")
		g.font.DrawHex8(scr, chibiten.PlaneA, 5, 1, g.hex)
		g.font.DrawUint(scr, chibiten.PlaneA, 8, 1, 42, 4, true)
		g.bar.Draw(scr, chibiten.PlaneA, 14, 1, 4, 12, 32)
	case 2:
		g.action = 0
		g.tb.OpenBox(scr, 1, 20, 38, 8)
		g.tb.SetTextBounds(2, 21, 36, 36)
		g.tb.Clear(scr)
		msg := "L0\nL1\nL2 ends with n\ncockroaches."
		for i := 0; i < len(msg); i++ {
			g.tb.DrawChar(scr, msg[i])
		}
	}
	scr.Commit()
	return nil
}

func TestUIComponentsAndScrollNoStrayGlyphs(t *testing.T) {
	tg := &uiTestGame{
		font: Font{BaseTile: 1000, ASCIIBase: 0x20, Pal: 0, Prio: true},
		tb: TextBox{
			Plane:        chibiten.PlaneWindow,
			Box:          Box9{BaseTile: 1964, Pal: 0, Prio: true},
			Font:         Font{BaseTile: 1000, ASCIIBase: 0x20, Pal: 0, Prio: true},
			RowSpacing:   2,
			TicksPerChar: 2,
			FastTicks:    1,
		},
		bar: Bar{EmptyTile: 10, FullTile: 20, PartialBase: 30, Pal: 1, Prio: true},
	}
	h := chibiten.NewHeadlessHostFrame(tg)

	tg.action = 1
	tg.hex = 0x5A
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	readCell := func(base uint16, x, y int) uint16 {
		off := int(base) + (y*64+x)*2
		return (uint16(h.VDP.VRAM[off]) << 8) | uint16(h.VDP.VRAM[off+1])
	}
	if got := readCell(0xC000, 2, 1) & 0x07FF; got != 1000+uint16('H'-0x20) {
		t.Fatalf("DrawText tile = %d, want %d", got, 1000+uint16('H'-0x20))
	}
	if got := readCell(0xC000, 5, 1) & 0x07FF; got != 1000+uint16('5'-0x20) {
		t.Fatalf("DrawHex8 hi tile = %d, want %d", got, 1000+uint16('5'-0x20))
	}
	if got := readCell(0xC000, 8, 1) & 0x07FF; got != 1000+uint16('0'-0x20) {
		t.Fatalf("DrawUint pad tile = %d, want '0'", got)
	}
	if got := readCell(0xC000, 15, 1) & 0x07FF; got != 33 {
		t.Fatalf("Bar partial tile = %d, want 33 (4px of tile 1)", got)
	}

	tg.action = 2
	if err := h.Step(0, 0); err != nil {
		t.Fatal(err)
	}
	if string(tg.tb.Line(2)[:12]) != "cockroaches." {
		t.Fatalf("Line(2) = %q, want cockroaches.", string(tg.tb.Line(2)[:12]))
	}
	// Verify scrolling cleared row 2 col 15 ('n' from previous row 2 "L2 ends with n").
	for col := 12; col < 36; col++ {
		if tile := readCell(0xB000, 2+col, 25) & 0x07FF; tile != 1968 {
			t.Fatalf("col %d tile after ScrollUp = %d, want center cell 1968", col, tile)
		}
	}

	// Verify Menu SkipMask + Wrap navigation.
	tg.menu.Init(4, 4, 7, true)
	tg.menu.SkipMask = 1 << 1
	if !tg.menu.MoveNext() || tg.menu.Cursor != 2 {
		t.Fatalf("MoveNext with SkipMask got cursor %d, want 2", tg.menu.Cursor)
	}
	if !tg.menu.MovePrev() || tg.menu.Cursor != 0 {
		t.Fatalf("MovePrev with SkipMask got cursor %d, want 0", tg.menu.Cursor)
	}
	if !tg.menu.MovePrev() || tg.menu.Cursor != 3 {
		t.Fatalf("Wrap MovePrev got cursor %d, want 3", tg.menu.Cursor)
	}
}

func TestStrictHardwareGoCheckAndBuildUI(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(wd)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./ui"); err != nil {
		t.Fatalf("chibiten check ./ui failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module uicheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/ui"
)

type game struct {
	tb     ui.TextBox
	menu   ui.Menu
	bar    ui.Bar
	inited bool
}

var g game

func (g *game) Step(scr *chibiten.Screen) error {
	if !g.inited {
		g.inited = true
		g.tb.Font = ui.Font{BaseTile: 100, ASCIIBase: 0x20, Pal: 0, Prio: true}
		g.tb.Box = ui.Box9{BaseTile: 200, Pal: 0, Prio: true}
		g.tb.OpenBox(scr, 1, 20, 38, 8)
		g.menu.Init(3, 4, 7, true)
	}
	_ = g.menu.TickAnim()
	g.tb.Font.DrawHex8(scr, chibiten.PlaneA, 1, 2, 0xAB)
	g.bar.Draw(scr, chibiten.PlaneA, 1, 1, 4, 3, 4)
	scr.Commit()
	return nil
}

func (g *game) Layout(w, h int) (int, int) { return 320, 224 }

func main() {
	_ = chibiten.RunFrame(&g)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "UI CHECK",
	}, "."); err != nil {
		t.Fatalf("compiler.Build Mega Drive failed:\n%v", err)
	}
}
