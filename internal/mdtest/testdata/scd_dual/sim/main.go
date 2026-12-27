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

//go:build chibiten_scd_sub && chibiten_scd_dual_sub

package main

import (
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/internal/mdtest/testdata/scd_dual/shared"
	"github.com/danicat/chibiten/segacd"
)

type simApp struct {
	cache   disc.Cache
	tick    uint16
	playerX int16
	playerY int16
	scrollX int16
	playing uint8
}

func (s *simApp) Init(ctx *segacd.SubContext) error {
	base, capBytes := ctx.PRGCacheRange()
	s.cache = disc.NewCache(base, capBytes)
	s.playerX = 64
	s.playerY = 96
	csbData, err := s.cache.Load("MUSIC.CSB")
	if err != nil {
		return err
	}
	return ctx.WriteMirroredCSBString(csbData)
}

func (s *simApp) Update(ctx *segacd.SubContext, in segacd.InputSnapshot, out *shared.FrameState) error {
	s.tick++
	// Fail closed: BGM and active motion require real Main->Sub Start input.
	if s.playing == 0 && in.Pressed(0, segacd.BtnStart) {
		s.playing = 1
		ctx.QueueAudioCue(shared.AudioCueStartBGM, 0)
	}
	if s.playing != 0 {
		if in.Pressed(0, segacd.BtnRight) {
			s.playerX += 2
			s.scrollX += 2
		}
		s.playerY = 96 + int16((s.tick>>2)&7)
	}
	out.Tick = s.tick
	out.PlayerX = s.playerX
	out.PlayerY = s.playerY
	out.ScrollX = s.scrollX
	return nil
}

var app simApp

func main() {
	_ = segacd.RunSub(&app, shared.DualConfig())
}
