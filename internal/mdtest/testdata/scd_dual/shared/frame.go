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

package shared

import "github.com/danicat/chibiten/segacd"

const AudioCueStartBGM uint16 = 1

// FrameState carries the minimal cross-CPU state from Sub-68K to Main-68K.
type FrameState struct {
	Tick    uint16
	PlayerX int16
	PlayerY int16
	ScrollX int16
}

// DualConfig returns the deterministic 1M/1M Word RAM plan shared by Main and Sub CPUs.
func DualConfig() segacd.Config {
	return segacd.Config{
		Mode:        segacd.Mode1M,
		Lockstep:    false,
		WindowTitle: "SCD DUAL PARITY",
		Plan: segacd.MemoryPlan{
			MirroredCSBBytes: 4096,
		},
	}
}
