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

//go:build !chibiten_console

package pwm

import (
	"sync"

	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

var (
	desktopMu       sync.Mutex
	fallbackPWMSyn  *ebitenhost.PWMSynth
	configuredSynth *ebitenhost.PWMSynth
	configuredRate  uint32
	configuredVol   uint8 = 255
)

func activeSynthLocked() *ebitenhost.PWMSynth {
	if s := ebitenhost.ActivePWMSynth(); s != nil {
		return s
	}
	if fallbackPWMSyn == nil {
		fallbackPWMSyn = ebitenhost.NewPWMSynth(44100)
	}
	return fallbackPWMSyn
}

// syncedSynth returns the currently active PWMSynth and lazily propagates the
// configured sample rate and volume if the active AudioMixer changed after Init
// (for example, when pwm.Init runs before SetActiveAudioMixer).
func syncedSynth() *ebitenhost.PWMSynth {
	desktopMu.Lock()
	defer desktopMu.Unlock()
	s := activeSynthLocked()
	if configuredRate != 0 && s != configuredSynth {
		_ = s.Init(configuredRate)
		s.SetVolume(configuredVol)
		configuredSynth = s
	}
	return s
}

func platformInit(sampleRate uint32, _ uint16) error {
	desktopMu.Lock()
	defer desktopMu.Unlock()
	s := activeSynthLocked()
	if err := s.Init(sampleRate); err != nil {
		return err
	}
	s.SetVolume(curVolume)
	configuredSynth = s
	configuredRate = sampleRate
	configuredVol = curVolume
	return nil
}

func platformSubmit(samples []int16, vol uint8) int {
	s := syncedSynth()
	s.SetVolume(vol)
	return s.Submit(samples)
}

func platformSetVolume(vol uint8) {
	desktopMu.Lock()
	configuredVol = vol
	s := activeSynthLocked()
	if configuredRate != 0 && s != configuredSynth {
		_ = s.Init(configuredRate)
		configuredSynth = s
	}
	fb := fallbackPWMSyn
	desktopMu.Unlock()

	s.SetVolume(vol)
	if fb != nil && fb != s {
		fb.SetVolume(vol)
	}
}

func platformService() bool { return false }

func platformQueued() int {
	return syncedSynth().QueuedPairs()
}

func platformStop() {
	desktopMu.Lock()
	configuredRate = 0
	configuredSynth = nil
	fb := fallbackPWMSyn
	desktopMu.Unlock()

	if s := ebitenhost.ActivePWMSynth(); s != nil {
		s.Silence()
	}
	if fb != nil {
		fb.Silence()
	}
}
