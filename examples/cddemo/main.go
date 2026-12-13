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

//chibiten:title "CHIBITEN CD DEMO"
//chibiten:overseas_title "CHIBITEN SEGA CD DEMO"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region U

// cddemo is a Strict Hardware Go v1 Tier-1 showcase for Sega CD and Desktop
// Ebitengine parity. It loads BANNER.TXT via the portable disc package,
// controls Red Book CD-DA track playback via audio.PlayTrack/PauseTrack/StopTrack,
// persists a save counter via sram (Backup RAM on Sega CD), and renders a
// parallax starfield, HUD, and controllable CD sprite.
//
// Run on desktop:
//
//	go run ./examples/cddemo
//
// Build Sega CD ISO + CUE:
//
//	go run ./cmd/chibiten build -target segacd -cd-dir examples/cddemo/data -cd-audio examples/cddemo/tracks/TRACK02.WAV -o build/cddemo.iso ./examples/cddemo
package main

import "github.com/danicat/chibiten"

var demoGame cdDemoGame

func main() {
	if err := chibiten.Run(&demoGame); err != nil {
		panic(err)
	}
}
