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

//chibiten:title "SCD SINGLE PARITY"
//chibiten:overseas_title "SCD SINGLE PARITY"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region U

package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/mdtest/testdata/parity"
)

type singleGame struct {
	initialized bool
	loadedBytes int
	spriteX     int16
	scrollX     int16
	frame       uint16
	bannerBuf   [64]byte
}

var game singleGame

func (g *singleGame) Update() error {
	if g.loadedBytes == 0 {
		n, err := disc.ReadFile("BANNER.TXT", g.bannerBuf[:])
		if err == nil && n > 0 {
			g.loadedBytes = n
		}
	}
	if input.IsHeld(0, input.BtnRight) {
		g.spriteX += 2
		g.scrollX += 2
	}
	g.frame++
	return nil
}

func (g *singleGame) Draw(s *chibiten.Screen) {
	// Fail closed: remain black if ISO-9660 BANNER.TXT did not load cleanly.
	if g.loadedBytes == 0 || g.bannerBuf[0] != 'C' {
		return
	}
	if !g.initialized {
		g.initialized = true
		g.spriteX = 48
		parity.InitGrid(s, false)
	}
	s.SetScroll(chibiten.PlaneA, g.scrollX, 0)
	s.ClearSprites()
	s.AddSprite(g.spriteX, 96+int16((g.frame>>2)&7), 7, 2, 2, 0, false, false, false)
}

func (g *singleGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return 320, 224
}

func main() {
	if err := chibiten.Run(&game); err != nil {
		panic(err)
	}
}
