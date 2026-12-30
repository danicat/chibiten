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

//go:build cdbios_directcolor

package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/x/directcolor"
)

const (
	introStartLine      uint8  = 48
	introLineCount      uint8  = 128
	introBackdropRGB333 uint16 = 0x0200 // PackRGB333(0, 0, 1): deep midnight indigo
)

type introState struct {
	rendered   bool
	mode1M     bool
	directSurf directcolor.Surface
}

func introDirectColorConfig() directcolor.Config {
	return directcolor.Config{
		StartLine:         introStartLine,
		LineCount:         introLineCount,
		BackdropRGB333:    introBackdropRGB333,
		CompensateRefresh: true,
	}
}

var introLabels = [3]uiLabel{
	{10, 2, tileFontGold, "* CHIBITEN MEGA-CD *"},
	{3, 25, tileFontCyan, "512-COLOR DIRECT DMA"},
	{25, 25, tileFontGold, "PRESS START"},
}

var introRuleRows = [2]uint8{5, 22}

func (g *cdBIOSGame) loadIntroTilesBulk(screen *chibiten.Screen) {}

func (g *cdBIOSGame) introInit() {
	g.intro.rendered = false
	g.intro.mode1M = false
	g.intro.directSurf = biosNewIntroSurface()
}

func (g *cdBIOSGame) introEnter(screen *chibiten.Screen) {
	g.prepareDiscBootVDP(screen)
}

func (g *cdBIOSGame) introLeave() {
	if g.intro.mode1M {
		g.intro.mode1M = false
		biosIntroEnd()
	}
	directcolor.ClearOverlay()
}

func (g *cdBIOSGame) introClearOverlay() {
	directcolor.ClearOverlay()
}

func (g *cdBIOSGame) introFinishHome(screen *chibiten.Screen) { g.seamlessHome = false }

// drawIntroStatic renders the crisp 320px VDP header (scanlines 0..47) and footer
// (scanlines 176..223) framing the 512-color direct-color band (scanlines 48..175).
func (g *cdBIOSGame) drawIntroStatic(screen *chibiten.Screen) {
	drawLabelsOn(screen, chibiten.PlaneA, introLabels[:])
	drawRules(screen, 2, 36, introRuleRows[:])
}

func (g *cdBIOSGame) drawIntroFrame(screen *chibiten.Screen) {
	if !g.intro.rendered {
		g.intro.mode1M = biosIntroStart(&g.intro.directSurf)
		g.intro.rendered = true
	}
	if g.intro.mode1M {
		biosIntroStepAsync(&g.intro.directSurf, g.introFrame+1)
	}
	resetFlatScreenEffects(screen, g.frame, g.scrollX)
	screen.Commit()
	_ = directcolor.PresentDMA(screen, &g.intro.directSurf, introDirectColorConfig())
}
