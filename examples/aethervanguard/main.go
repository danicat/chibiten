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

//go:build !chibiten_md && !chibiten_scd_sub

//chibiten:title "AETHER VANGUARD"
//chibiten:overseas_title "AETHER VANGUARD"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region U

// aethervanguard is a Native Dual-CPU 1M/1M Sega CD showcase space shooter
// (Gaiares meets Silpheed). Sub-68K (./sim) runs the 12.5 MHz game simulation,
// dynamic PRG-RAM disc.Cache, direct RF5C164 stereo PCM SFX, direct Graphics
// ASIC Approaching Planet Earth, and _BURAM high scores; Main-68K WRAM (./view)
// drives locked 60 FPS VDP rendering and Z80 .CSB FM/PSG music playback.
package main

import (
	"github.com/danicat/chibiten/examples/aethervanguard/shared"
	"github.com/danicat/chibiten/examples/aethervanguard/sim"
	"github.com/danicat/chibiten/examples/aethervanguard/view"
	"github.com/danicat/chibiten/segacd"
)

func main() {
	if err := segacd.Run(sim.New(), view.New(), shared.DualConfig()); err != nil {
		panic(err)
	}
}
