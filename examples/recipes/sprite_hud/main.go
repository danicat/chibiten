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

// Recipe: 4bpp sprite HUD gauge using ui.TileStrip, VBlank DMA budgeting, and input Buffer + Coyote time.
// Run on desktop: go run ./examples/recipes/sprite_hud
// Build ROM:      go run ./cmd/chibiten build -o build/sprite_hud.md ./examples/recipes/sprite_hud
package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/ui"
)

const (
	hudTileBase    uint16 = 64
	playerTileBase uint16 = 80
	groundY        int16  = 160
)

var playerTile = [32]byte{
	0x00, 0x22, 0x22, 0x00,
	0x02, 0x22, 0x22, 0x20,
	0x22, 0x12, 0x21, 0x22,
	0x22, 0x22, 0x22, 0x22,
	0x22, 0x33, 0x33, 0x22,
	0x02, 0x22, 0x22, 0x20,
	0x02, 0x00, 0x00, 0x20,
	0x22, 0x00, 0x00, 0x22,
}

type hudGame struct {
	initialized bool
	stateInited bool
	strip       ui.TileStrip
	jumpBuf     input.Buffer
	coyote      input.Coyote
	hp          uint16
	lastHP      uint16
	px          int16
	py          int16
	vy          int16
	grounded    bool
}

func (g *hudGame) Update() error {
	if !g.stateInited {
		g.stateInited = true
		g.hp = 60
		g.lastHP = 0xFFFF
		g.px = 148
		g.py = groundY
		g.grounded = true
		g.strip.Init(4, 1) // 32x8 px sprite bar (4 tiles = 128 bytes)
	}

	if input.IsHeld(0, input.BtnLeft) && g.px > 16 {
		g.px -= 2
	}
	if input.IsHeld(0, input.BtnRight) && g.px < 296 {
		g.px += 2
	}
	if input.JustPressed(0, input.BtnA) && g.hp > 0 {
		g.hp -= 5
	}
	if input.JustPressed(0, input.BtnB) && g.hp < 60 {
		g.hp += 5
	}

	// Input buffering + coyote time for forgiving jump feel.
	if input.JustPressed(0, input.BtnC) || input.JustPressed(0, input.BtnUp) {
		g.jumpBuf.Trigger(6)
	}
	g.coyote.Update(g.grounded, 6)
	if g.jumpBuf.Active() && g.coyote.Active() {
		g.jumpBuf.Consume()
		g.coyote.Consume()
		g.vy = -6
		g.grounded = false
	}
	g.jumpBuf.Step()

	if !g.grounded {
		g.py += g.vy
		if g.vy < 6 {
			g.vy++
		}
		if g.py >= groundY {
			g.py = groundY
			g.vy = 0
			g.grounded = true
		}
	}
	return nil
}

func (g *hudGame) Draw(screen *chibiten.Screen) {
	if !g.initialized {
		g.initialized = true
		screen.SetDMABudget(4096) // cap active-display DMA bursts to 4 KB/frame
		screen.BeginBulkLoad()
		screen.SetPaletteColor(0, 0, 0, 0, 2)
		screen.SetPaletteColor(0, 1, 7, 7, 7)
		screen.SetPaletteColor(0, 2, 1, 7, 3)
		screen.SetPaletteColor(0, 3, 7, 2, 1)
		screen.SetPaletteColor(0, 4, 2, 2, 3)
		screen.LoadTile(playerTileBase, playerTile)
		screen.EndBulkLoad()
	}

	// Only DMA the 4-tile HUD bar when HP actually changes.
	if g.hp != g.lastHP {
		g.lastHP = g.hp
		g.strip.Clear(4)
		g.strip.DrawBar(1, 1, 30, 6, g.hp, 60, 2, 4)
		g.strip.Upload(screen, hudTileBase)
	}

	// Draw the 32x8 HUD bar as a single 4x1 hardware sprite + 8x8 player sprite.
	screen.AddSprite(16, 16, hudTileBase, 4, 1, 0, false, false, true)
	screen.AddSprite(g.px, g.py, playerTileBase, 1, 1, 0, false, false, true)
}

func (g *hudGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func main() {
	var g hudGame
	if err := chibiten.Run(&g); err != nil {
		panic(err)
	}
}
