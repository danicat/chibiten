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

package engine

import "github.com/danicat/chibiten/internal/hal/md"

type sramError string

func (e sramError) Error() string {
	return string(e)
}

const (
	errSRAMReadBounds  sramError = "chibiten: SaveRAM read out of bounds"
	errSRAMWriteBounds sramError = "chibiten: SaveRAM write out of bounds"
)

// SRAMSize returns the cartridge SaveRAM byte capacity.
func SRAMSize() uint32 {
	return md.SRAMSize
}
