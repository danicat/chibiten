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

package main

import "github.com/danicat/chibiten/tilemap"

// getStageDesc returns a read-only pointer to the ROM-resident stage descriptor
// for stageIdx (0..4), defaulting to Stage 1 for out-of-range indices.
func getStageDesc(stageIdx uint8) *stageDesc {
	switch stageIdx {
	case 1:
		return &stage2Desc
	case 2:
		return &stage3Desc
	case 3:
		return &stage4Desc
	case 4:
		return &stage5Desc
	default:
		return &stage1Desc
	}
}

// getStageMap returns a pointer to the ROM-backed tilemap.Map for stageIdx (0..4)
// with zero WRAM map copies.
func getStageMap(stageIdx uint8) *tilemap.Map {
	switch stageIdx {
	case 1:
		return &stage2Map
	case 2:
		return &stage3Map
	case 3:
		return &stage4Map
	case 4:
		return &stage5Map
	default:
		return &stage1Map
	}
}
