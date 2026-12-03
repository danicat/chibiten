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

//go:build chibiten_md

package engine

import (
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
)

var xgmActive bool

func xgmInitImpl(driver string, stopPCM string) {
	ValidateXGMStopPCM(stopPCM)
	var stopAddr uint32
	if stopPCM != "" {
		stopAddr = reg.StringDataAddr(stopPCM)
		if (stopAddr & 0xFF) != 0 {
			panic("github.com/danicat/chibiten/audio: XGM stop PCM must be 256-byte aligned")
		}
	}
	md.XGMInit(reg.StringDataAddr(driver), uint16(len(driver)), stopAddr)
	xgmActive = true
}

func xgmMusicPlayImpl(xgc string) {
	if !xgmActive {
		panic("github.com/danicat/chibiten/audio: XGMMusicPlay called before XGMInit")
	}
	md.XGMMusicPlay(reg.StringDataAddr(xgc))
}

func xgmMusicPauseImpl() {
	if !xgmActive {
		panic("github.com/danicat/chibiten/audio: XGMMusicPause called before XGMInit")
	}
	md.XGMMusicPause()
}

func xgmMusicResumeImpl() {
	if !xgmActive {
		panic("github.com/danicat/chibiten/audio: XGMMusicResume called before XGMInit")
	}
	md.XGMMusicResume()
}

func xgmPCMSetImpl(id uint8, pcm string) {
	if !xgmActive {
		panic("github.com/danicat/chibiten/audio: XGMPCMSet called before XGMInit")
	}
	md.XGMPCMSet(id, reg.StringDataAddr(pcm), uint32(len(pcm)))
}

func xgmPCMPlayImpl(id uint8, priority uint8, ch uint8) {
	if !xgmActive {
		panic("github.com/danicat/chibiten/audio: XGMPCMPlay called before XGMInit")
	}
	md.XGMPCMPlay(id, priority, ch)
}
