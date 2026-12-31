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

//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

import (
	"github.com/danicat/chibiten/examples/s32x_showcase/render"
	"github.com/danicat/chibiten/s32x"
)

var showcase render.Showcase

func main() {
	surf, err := s32x.NewFrameSurface(s32x.SurfaceConfig{
		Mode:     s32x.ModePacked8,
		Width:    320,
		Height:   224,
		Priority: true,
	})
	if err != nil {
		for {
		}
	}

	var tick uint32
	for {
		_ = showcase.Step(surf, tick)
		tick++
	}
}
