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

//go:build !chibiten_md

package engine

import ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"

type desktopXGMPlayReq struct {
	pending bool
	id      uint8
	prio    uint8
}

type desktopXGMState struct {
	inited         bool
	resetReq       bool
	musicData      string
	musicPlayReq   bool
	musicPauseReq  bool
	musicResumeReq bool
	pcmBank        [256]string
	pcmDirty       [256]bool
	pcmAnyDirty    bool
	pcmPlayReq     [4]desktopXGMPlayReq
}

var desktopXGM desktopXGMState

// ResetXGMDesktop resets desktop XGM staging state for a fresh host run.
func ResetXGMDesktop() {
	desktopXGM = desktopXGMState{}
}

func xgmInitImpl(driver string, stopPCM string) {
	ValidateXGMStopPCM(stopPCM)
	desktopXGM = desktopXGMState{
		inited:   true,
		resetReq: true,
	}
}

func xgmMusicPlayImpl(xgc string) {
	if !desktopXGM.inited {
		panic("github.com/danicat/chibiten/audio: XGMMusicPlay called before XGMInit")
	}
	desktopXGM.musicData = xgc
	desktopXGM.musicPlayReq = true
	desktopXGM.musicPauseReq = false
	desktopXGM.musicResumeReq = false
}

func xgmMusicPauseImpl() {
	if !desktopXGM.inited {
		panic("github.com/danicat/chibiten/audio: XGMMusicPause called before XGMInit")
	}
	desktopXGM.musicPauseReq = true
	desktopXGM.musicPlayReq = false
	desktopXGM.musicResumeReq = false
}

func xgmMusicResumeImpl() {
	if !desktopXGM.inited {
		panic("github.com/danicat/chibiten/audio: XGMMusicResume called before XGMInit")
	}
	desktopXGM.musicResumeReq = true
	desktopXGM.musicPauseReq = false
}

func xgmPCMSetImpl(id uint8, pcm string) {
	if !desktopXGM.inited {
		panic("github.com/danicat/chibiten/audio: XGMPCMSet called before XGMInit")
	}
	desktopXGM.pcmBank[id] = pcm
	desktopXGM.pcmDirty[id] = true
	desktopXGM.pcmAnyDirty = true
}

func xgmPCMPlayImpl(id uint8, priority uint8, ch uint8) {
	if !desktopXGM.inited {
		panic("github.com/danicat/chibiten/audio: XGMPCMPlay called before XGMInit")
	}
	desktopXGM.pcmPlayReq[ch] = desktopXGMPlayReq{
		pending: true,
		id:      id,
		prio:    priority & 0x0F,
	}
}

// SyncXGMDesktop flushes staged XGM music and PCM requests into the desktop XGMPlayer.
func SyncXGMDesktop(xgm *ebitenhost.XGMPlayer) {
	if xgm == nil {
		return
	}
	if desktopXGM.resetReq {
		xgm.Silence()
		desktopXGM.resetReq = false
	}
	if desktopXGM.pcmAnyDirty {
		for id := 1; id < 256; id++ {
			if desktopXGM.pcmDirty[id] {
				if err := xgm.PCMSet(uint8(id), []byte(desktopXGM.pcmBank[id])); err != nil {
					panic(err)
				}
				desktopXGM.pcmDirty[id] = false
			}
		}
		desktopXGM.pcmAnyDirty = false
	}
	if desktopXGM.musicPlayReq {
		if err := xgm.LoadXGC([]byte(desktopXGM.musicData)); err != nil {
			panic(err)
		}
		desktopXGM.musicPlayReq = false
	}
	if desktopXGM.musicPauseReq {
		xgm.Pause()
		desktopXGM.musicPauseReq = false
	}
	if desktopXGM.musicResumeReq {
		xgm.Resume()
		desktopXGM.musicResumeReq = false
	}
	for ch := 0; ch < 4; ch++ {
		req := &desktopXGM.pcmPlayReq[ch]
		if req.pending {
			xgm.PCMPlay(req.id, req.prio, uint8(ch))
			req.pending = false
		}
	}
}
