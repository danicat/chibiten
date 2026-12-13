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

//chibiten:title "AETHER VANGUARD"
//chibiten:overseas_title "AETHER VANGUARD"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region U

package main

import (
	"github.com/danicat/chibiten/examples/aethervanguard/shared"
	"github.com/danicat/chibiten/examples/aethervanguard/view"
	"github.com/danicat/chibiten/segacd"
)

var app view.View

func main() {
	if err := segacd.RunMain(&app, shared.DualConfig()); err != nil {
		panic(err)
	}
}
