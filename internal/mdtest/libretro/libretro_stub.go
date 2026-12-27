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

//go:build !cgo || (!darwin && !linux)

package libretro

import (
	"fmt"
	"runtime"
)

// Supported reports whether the headless libretro runner is compiled into this
// binary (requires cgo on darwin or linux).
func Supported() bool { return false }

func runCore(_ Config, _, _ map[int]struct{}) (*Report, error) {
	return nil, fmt.Errorf("libretro: headless core runner requires cgo on darwin or linux (current: %s/%s)", runtime.GOOS, runtime.GOARCH)
}
