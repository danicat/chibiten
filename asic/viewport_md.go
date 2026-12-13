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

//go:build chibiten_md && !chibiten_scd

package asic

import "github.com/danicat/chibiten"

func (v *Viewport) platformSync() {}

func (v *Viewport) platformLoadScene(_, _ string) error {
	return ErrNotSupported
}

func (v *Viewport) platformRenderPerspective(_ *chibiten.Screen, _ Perspective) {}

func (v *Viewport) platformRenderAffine(_ *chibiten.Screen, _ Affine) {}

func (v *Viewport) platformRenderPerspectiveDirect(_ Perspective) error {
	return ErrNotSupported
}

func (v *Viewport) platformRenderAffineDirect(_ Affine) error {
	return ErrNotSupported
}
