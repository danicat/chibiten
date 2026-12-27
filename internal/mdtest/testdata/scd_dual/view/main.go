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

//go:build chibiten_md && chibiten_scd

//chibiten:title "SCD DUAL PARITY"
//chibiten:overseas_title "SCD DUAL PARITY"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region U

package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/internal/mdtest/testdata/parity"
	"github.com/danicat/chibiten/internal/mdtest/testdata/scd_dual/shared"
	"github.com/danicat/chibiten/segacd"
)

type viewApp struct {
	audioStarted bool
}

var app viewApp

func (v *viewApp) Init(ctx *segacd.MainContext) error {
	parity.InitGrid(ctx.Screen, true)
	return nil
}

func (v *viewApp) Draw(ctx *segacd.MainContext, f *shared.FrameState) {
	if cue, ok := ctx.AudioCue(); ok && cue.Cmd == shared.AudioCueStartBGM && !v.audioStarted {
		bank := ctx.MirroredCSB()
		if len(bank) > 0 {
			v.audioStarted = true
			csb.Start(bank)
			csb.PlayBGM(0)
		}
	}
	ctx.Screen.SetScroll(chibiten.PlaneA, f.ScrollX, 0)
	ctx.Screen.ClearSprites()
	ctx.Screen.AddSprite(f.PlayerX, f.PlayerY, 15, 2, 2, 1, false, false, false)
}

func main() {
	if err := segacd.RunMain(&app, shared.DualConfig()); err != nil {
		panic(err)
	}
}
