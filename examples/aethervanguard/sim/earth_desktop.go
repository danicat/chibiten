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

package sim

import (
	"github.com/danicat/chibiten/asic"
	"github.com/danicat/chibiten/segacd"
)

// New constructs a fresh Sim instance for Desktop Ebitengine and headless test runners.
func New() *Sim {
	return &Sim{}
}

// syncEarthASICDesktop bridges asic.Viewport's software rasterizer buffer into
// segacd's Desktop/Headless 2M Word RAM buffer so MainContext.ASICImage() returns
// the exact live rendered tiles.
func syncEarthASICDesktop(ctx *segacd.SubContext, vp *asic.Viewport) {
	ctx.WriteASICImage(vp.DesktopImageBytes())
}
