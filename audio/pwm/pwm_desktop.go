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
)

func activeSynth() *ebitenhost.PWMSynth {
	if s := ebitenhost.ActivePWMSynth(); s != nil {
		return s
	}
	desktopMu.Lock()
	defer desktopMu.Unlock()
	if fallbackPWMSyn == nil {
		fallbackPWMSyn = ebitenhost.NewPWMSynth(44100)
	}
	return fallbackPWMSyn
}

func platformInit(sampleRate uint32, _ uint16) error {
	s := activeSynth()
	if err := s.Init(sampleRate); err != nil {
		return err
	}
	s.SetVolume(curVolume)
	return nil
}

func platformSubmit(samples []int16, vol uint8) int {
	s := activeSynth()
	s.SetVolume(vol)
	return s.Submit(samples)
}

func platformSetVolume(vol uint8) {
	if s := ebitenhost.ActivePWMSynth(); s != nil {
		s.SetVolume(vol)
	}
	desktopMu.Lock()
	if fallbackPWMSyn != nil {
		fallbackPWMSyn.SetVolume(vol)
	}
	desktopMu.Unlock()
}

func platformService() bool { return false }

func platformQueued() int {
	return activeSynth().QueuedPairs()
}

func platformStop() {
	if s := ebitenhost.ActivePWMSynth(); s != nil {
		s.Silence()
	}
	desktopMu.Lock()
	if fallbackPWMSyn != nil {
		fallbackPWMSyn.Silence()
	}
	desktopMu.Unlock()
}
