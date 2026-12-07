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

// Recipe: Battery-backed SRAM save slots with magic, version, checksum, and backup recovery.
// Run on desktop: go run ./examples/recipes/sram_save
// Build ROM:      go run ./cmd/chibiten build -o build/sram_save.md ./examples/recipes/sram_save
//chibiten:sram
package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/sram"
	"github.com/danicat/chibiten/ui"
)

const (
	barTileBase uint16 = 16
	maxScore    uint16 = 30
)

type saveGame struct {
	storeInited bool
	initialized bool
	store       sram.SlotStore
	strip       ui.TileStrip
	score       uint16
	lastScore   uint16
	loadedOK    bool
	statusTimer uint8
}

func (g *saveGame) initStore() error {
	g.store = sram.SlotStore{
		BaseOffset:  0,
		SlotStride:  32,
		PayloadSize: 4,
		SlotCount:   2,
		Version:     1,
		Magic:       [4]byte{'R', 'C', 'P', '1'},
		BackupBase:  1024,
	}
	g.strip.Init(4, 1) // 32x8 px bar displaying saved score
	g.lastScore = 0xFFFF
	var buf [4]byte
	n, ok, err := g.store.Load(0, buf[:])
	if err != nil {
		return err
	}
	if ok && n == 2 {
		g.score = (uint16(buf[0]) << 8) | uint16(buf[1])
		if g.score > maxScore {
			g.score = maxScore
		}
		g.loadedOK = true
	}
	return nil
}

func (g *saveGame) saveScore() error {
	var buf [2]byte
	buf[0] = uint8(g.score >> 8)
	buf[1] = uint8(g.score)
	if err := g.store.Save(0, buf[:]); err != nil {
		return err
	}
	g.statusTimer = 45
	return nil
}

func (g *saveGame) Update() error {
	if !g.storeInited {
		g.storeInited = true
		if err := g.initStore(); err != nil {
			return err
		}
	}
	if (input.JustPressed(0, input.BtnA) || input.JustPressed(0, input.BtnRight)) && g.score < maxScore {
		g.score++
	}
	if (input.JustPressed(0, input.BtnB) || input.JustPressed(0, input.BtnLeft)) && g.score > 0 {
		g.score--
	}
	if input.JustPressed(0, input.BtnStart) || input.JustPressed(0, input.BtnC) {
		if err := g.saveScore(); err != nil {
			return err
		}
	}
	if g.statusTimer > 0 {
		g.statusTimer--
	}
	return nil
}

func (g *saveGame) Draw(screen *chibiten.Screen) {
	if !g.initialized {
		g.initialized = true
		screen.BeginBulkLoad()
		screen.SetPaletteColor(0, 0, 0, 1, 2)
		screen.SetPaletteColor(0, 1, 7, 7, 7)
		screen.SetPaletteColor(0, 2, 2, 7, 3)
		screen.SetPaletteColor(0, 3, 7, 6, 1)
		screen.SetPaletteColor(0, 4, 2, 2, 3)
		screen.EndBulkLoad()
	}

	if g.score != g.lastScore || g.statusTimer > 0 {
		g.lastScore = g.score
		fillIdx := uint8(2)
		if g.statusTimer > 0 {
			fillIdx = 3 // flash gold briefly when saved to SRAM + backup slot
		}
		g.strip.Clear(4)
		g.strip.DrawBar(1, 1, 30, 6, g.score, maxScore, fillIdx, 4)
		g.strip.Upload(screen, barTileBase)
	}

	screen.AddSprite(144, 108, barTileBase, 4, 1, 0, false, false, true)
}

func (g *saveGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func main() {
	var g saveGame
	if err := chibiten.Run(&g); err != nil {
		panic(err)
	}
}
