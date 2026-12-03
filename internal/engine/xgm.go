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

// ValidateXGMStopPCM verifies that an optional XGM stop PCM buffer is either empty
// or at least 256 zero bytes.
func ValidateXGMStopPCM(stopPCM string) {
	if stopPCM == "" {
		return
	}
	if len(stopPCM) < 256 {
		panic("github.com/danicat/chibiten/audio: XGM stop PCM must be at least 256 bytes")
	}
	for i := 0; i < 256; i++ {
		if stopPCM[i] != 0 {
			panic("github.com/danicat/chibiten/audio: XGM stop PCM must be all zero bytes")
		}
	}
}

// XGMInit initializes the Mega Drive Z80 XGM sound driver (or pure-Go XGM engine on desktop).
func XGMInit(driver string, stopPCM string) {
	if len(driver) == 0 || len(driver) > int(md.Z80RAMSize) {
		panic("github.com/danicat/chibiten/audio: invalid XGM driver length")
	}
	ValidateXGMStopPCM(stopPCM)
	xgmInitImpl(driver, stopPCM)
}

// XGMMusicPlay starts playing a compiled SGDK .xgc music stream.
func XGMMusicPlay(xgc string) {
	if len(xgc) < 0x104 {
		panic("github.com/danicat/chibiten/audio: XGM music stream too short")
	}
	xgmMusicPlayImpl(xgc)
}

// XGMMusicPause pauses the currently playing XGM music stream.
func XGMMusicPause() {
	xgmMusicPauseImpl()
}

// XGMMusicResume resumes a paused XGM music stream.
func XGMMusicResume() {
	xgmMusicResumeImpl()
}

// XGMPCMSet registers a 14 kHz signed 8-bit PCM sample (>= 256 bytes) at sample slot id (1..255).
func XGMPCMSet(id uint8, pcm string) {
	if id == 0 {
		panic("github.com/danicat/chibiten/audio: XGM PCM sample ID 0 is reserved for silence")
	}
	if len(pcm) < 256 {
		panic("github.com/danicat/chibiten/audio: XGM PCM sample must be at least 256 bytes")
	}
	xgmPCMSetImpl(id, pcm)
}

// XGMPCMPlay triggers playback of registered PCM sample id on channel ch (0..3) with priority (0..15).
func XGMPCMPlay(id uint8, priority uint8, ch uint8) {
	if ch > 3 {
		panic("github.com/danicat/chibiten/audio: XGM PCM channel must be 0..3")
	}
	xgmPCMPlayImpl(id, priority, ch)
}
