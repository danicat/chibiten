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

package main

import (
	"embed"
	"io/fs"

	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/target"
)

//go:embed data/*
var embeddedDiscData embed.FS

//go:embed tracks/TRACK02.WAV
var track02WAV []byte

//go:embed tracks/TRACK03.WAV
var track03WAV []byte

//go:embed tracks/TRACK04.WAV
var track04WAV []byte

func init() {
	if err := target.SetDesktopTarget("scd"); err != nil {
		panic(err)
	}
	sub, err := fs.Sub(embeddedDiscData, "data")
	if err != nil {
		panic(err)
	}
	disc.SetFS(sub)
	audio.RegisterTrackWAV(2, track02WAV)
	audio.RegisterTrackWAV(3, track03WAV)
	audio.RegisterTrackWAV(4, track04WAV)
}
