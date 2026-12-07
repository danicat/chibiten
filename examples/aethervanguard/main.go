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

//chibiten:title "AETHER VANGUARD"
//chibiten:overseas_title "AETHER VANGUARD"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region U

// aethervanguard is a Sega CD showcase space shooter (Gaiares meets Silpheed)
// written in Strict Hardware Go v1 (-cd-layout=wram). It demonstrates Red Book
// CD-DA tracks, 8-channel stereo-panned RF5C164 PCM SFX, zero-WRAM disc.Arena
// asset streaming, single-laser loading hygiene, Sega CD Backup RAM (_BURAM)
// Top-5 high scores, and a custom Sub-CPU Graphics ASIC coprocessor package.
package main

import "github.com/danicat/chibiten"

var game aetherGame

func main() {
	if err := chibiten.Run(&game); err != nil {
		panic(err)
	}
}
