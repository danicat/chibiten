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

//chibiten:title "CHIBITEN UNIVERSAL CD BIOS"
//chibiten:overseas_title "CHIBITEN UNIVERSAL CD BIOS"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region JUE

//go:generate go run ./tools/genlogo
//go:generate go run ./tools/genintro

// cdbios is the Chibiten Universal Sega CD BIOS UI written in Strict Hardware
// Go v1. It runs on Desktop Ebitengine, WASM Game Studio Playtest, and Mega
// Drive / Sega CD Main-CPU ROM (<= 63.5 KB).
package main

import "github.com/danicat/chibiten"

var biosApp cdBIOSGame

func main() {
	if err := chibiten.Run(&biosApp); err != nil {
		panic(err)
	}
}
