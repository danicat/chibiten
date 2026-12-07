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

// Recipe: Tier-1 FM melody + PSG laser/explosion SFX in under 100 LOC.
// Run on desktop: go run ./examples/recipes/audio_sfx
// Build ROM:      go run ./cmd/chibiten build -o build/audio_sfx.md ./examples/recipes/audio_sfx
package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/input"
)

var (
	noteFnums = [8]uint16{644, 723, 811, 965, 1083, 965, 811, 723}
	barTile   = [32]byte{
		0x22, 0x22, 0x22, 0x22, 0x23, 0x33, 0x33, 0x32,
		0x23, 0x33, 0x33, 0x32, 0x23, 0x33, 0x33, 0x32,
		0x23, 0x33, 0x33, 0x32, 0x23, 0x33, 0x33, 0x32,
		0x23, 0x33, 0x33, 0x32, 0x22, 0x22, 0x22, 0x22,
	}
	leadPatch = audio.FMPatch{
		ALG: 4,
		FB:  5,
		PAN: 0xC0,
		Ops: [4]audio.FMOperator{
			{MUL: 2, TL: 28, AR: 31, D1R: 12, D1L: 4, RR: 7},
			{MUL: 1, TL: 8, AR: 31, D1R: 8, D1L: 2, RR: 8},
			{MUL: 1, TL: 30, AR: 31, D1R: 10, D1L: 3, RR: 7},
			{MUL: 1, TL: 10, AR: 31, D1R: 6, D1L: 2, RR: 8},
		},
	}
)

type audioRecipeGame struct {
	stateInited bool
	initialized bool
	frame       uint16
	stepIdx     uint8
	laserTimer  uint8
	boomTimer   uint8
}

func (g *audioRecipeGame) Update() error {
	if !g.stateInited {
		g.stateInited = true
		audio.SilenceAll()
		audio.SetFMPatch(0, leadPatch)
		audio.SetFMPan(0, 3)
	}

	// Step FM arpeggio every 12 frames.
	if g.frame%12 == 0 {
		audio.FMNoteOff(0)
		audio.FMNoteOn(0, 4, noteFnums[g.stepIdx&7], 0)
		g.stepIdx++
	}

	// Trigger PSG laser chirp on A, noise explosion on B.
	if input.JustPressed(0, input.BtnA) || g.frame == 15 {
		g.laserTimer = 10
	}
	if input.JustPressed(0, input.BtnB) || g.frame == 45 {
		g.boomTimer = 14
	}
	if g.laserTimer > 0 {
		period := uint16(80) + uint16(10-g.laserTimer)*24
		audio.SetPSGTone(0, period, 2)
		g.laserTimer--
		if g.laserTimer == 0 {
			audio.SetPSGTone(0, 0, 15)
		}
	}
	if g.boomTimer > 0 {
		vol := uint8(14 - g.boomTimer)
		if vol > 14 {
			vol = 14
		}
		audio.SetPSGNoise(6, vol)
		g.boomTimer--
		if g.boomTimer == 0 {
			audio.SetPSGNoise(6, 15)
		}
	}
	g.frame++
	return nil
}

func (g *audioRecipeGame) Draw(scr *chibiten.Screen) {
	if !g.initialized {
		g.initialized = true
		scr.ConfigureMode(chibiten.Mode320x224, chibiten.PlaneSize64x32)
		scr.BeginBulkLoad()
		scr.SetPaletteColor(0, 0, 0, 0, 2)
		scr.SetPaletteColor(0, 2, 2, 5, 7)
		scr.SetPaletteColor(0, 3, 7, 7, 4)
		scr.LoadTile(1, barTile)
		scr.EndBulkLoad()
	}
	scr.ClearSprites()
	col := uint8(8 + (g.stepIdx&7)*3)
	scr.SetTile(chibiten.PlaneA, col, 14, 1, 0, false, false, true)
}

func (g *audioRecipeGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func main() {
	var g audioRecipeGame
	if err := chibiten.Run(&g); err != nil {
		panic(err)
	}
}
