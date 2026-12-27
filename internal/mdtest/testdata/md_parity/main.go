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

//chibiten:title "CHIBITEN MD PARITY"
//chibiten:overseas_title "CHIBITEN MD PARITY"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region JUE

package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/mdtest/testdata/parity"
)

type parityGame struct {
	initialized bool
	playing     bool
	spriteX     int16
	scrollX     int16
	frame       uint16
}

var game parityGame

func (g *parityGame) Update() error {
	if input.IsHeld(0, input.BtnRight) {
		g.spriteX += 2
		g.scrollX += 2
	}
	if !g.playing && input.IsHeld(0, input.BtnStart) {
		g.playing = true
		csb.Start(paritySoundBank)
		csb.PlayBGM(0)
	}
	g.frame++
	return nil
}

func (g *parityGame) Draw(s *chibiten.Screen) {
	if !g.initialized {
		g.initialized = true
		g.spriteX = 64
		parity.InitGrid(s, true)
	}
	s.SetScroll(chibiten.PlaneA, g.scrollX, 0)
	s.ClearSprites()
	s.AddSprite(g.spriteX, 96+int16((g.frame>>2)&7), 15, 2, 2, 1, false, false, false)
}

func (g *parityGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return 320, 224
}

func main() {
	if err := chibiten.Run(&game); err != nil {
		panic(err)
	}
}
