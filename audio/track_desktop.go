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

//go:build !chibiten_md && !chibiten_scd_sub

package audio

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sync"

	ebitenaudio "github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"

	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

var (
	desktopTrackMu     sync.Mutex
	desktopTrackFiles  = map[uint16]string{}
	desktopTrackWAVs   = map[uint16][]byte{}
	desktopTrackPlayer   *ebitenaudio.Player
	desktopTrackCur      uint16
	desktopTrackLoop     bool
	desktopTrackHasAudio bool
	desktopTrackState    TrackState
)

// RegisterTrackFile associates a desktop audio file path (such as a .wav file)
// with a portable CD-DA track number for desktop Ebitengine parity.
func RegisterTrackFile(track uint16, path string) {
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	if path == "" {
		delete(desktopTrackFiles, track)
		return
	}
	desktopTrackFiles[track] = path
}

// RegisterTrackWAV associates in-memory WAV bytes (such as //go:embed data)
// with a portable CD-DA track number for desktop and WASM Ebitengine playback.
func RegisterTrackWAV(track uint16, wavData []byte) {
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	if len(wavData) == 0 {
		delete(desktopTrackWAVs, track)
		return
	}
	desktopTrackWAVs[track] = wavData
}

// RegisteredTrackFile returns the desktop file path registered for track, if any.
func RegisteredTrackFile(track uint16) (string, bool) {
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	p, ok := desktopTrackFiles[track]
	return p, ok
}

// ResetTracks clears all registered desktop tracks and resets track playback state.
func ResetTracks() {
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	closeDesktopTrackPlayerLocked()
	clear(desktopTrackFiles)
	clear(desktopTrackWAVs)
	desktopTrackCur = 0
	desktopTrackLoop = false
	desktopTrackState = TrackStopped
}

// IsTrackLooping reports whether the active desktop track was started with loop=true.
func IsTrackLooping() bool {
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	reconcileDesktopTrackStateLocked()
	return desktopTrackState != TrackStopped && desktopTrackLoop
}

func reconcileDesktopTrackStateLocked() {
	if desktopTrackState != TrackPlaying || !desktopTrackHasAudio || desktopTrackLoop {
		return
	}
	if cdda := ebitenhost.ActiveCDDAPlayer(); cdda != nil {
		if !cdda.IsPlaying() {
			desktopTrackState = TrackStopped
			desktopTrackCur = 0
			desktopTrackHasAudio = false
		}
		return
	}
	if desktopTrackPlayer != nil && !desktopTrackPlayer.IsPlaying() {
		desktopTrackPlayer = nil
		desktopTrackState = TrackStopped
		desktopTrackCur = 0
		desktopTrackHasAudio = false
	}
}

func closeDesktopTrackPlayerLocked() {
	if cdda := ebitenhost.ActiveCDDAPlayer(); cdda != nil {
		cdda.Stop()
	}
	if desktopTrackPlayer != nil {
		desktopTrackPlayer.PauseAndStopReading()
		desktopTrackPlayer = nil
	}
	desktopTrackHasAudio = false
}

func loadDesktopTrackWAVLocked(track uint16) ([]byte, error) {
	if data, ok := desktopTrackWAVs[track]; ok && len(data) > 0 {
		return data, nil
	}
	if path, ok := desktopTrackFiles[track]; ok && path != "" {
		return os.ReadFile(path)
	}
	return nil, nil
}

func startDesktopTrackPlayerLocked(track uint16, loop bool) error {
	closeDesktopTrackPlayerLocked()

	if cdda := ebitenhost.ActiveCDDAPlayer(); cdda != nil {
		raw, err := loadDesktopTrackWAVLocked(track)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrTrackFailed, err)
		}
		if len(raw) == 0 {
			return nil
		}
		if err := cdda.PlayWAV(raw, loop); err != nil {
			return fmt.Errorf("%w: %v", ErrTrackFailed, err)
		}
		desktopTrackHasAudio = true
		return nil
	}

	ctx := ebitenaudio.CurrentContext()
	if ctx == nil {
		// Headless unit test without an active Ebitengine audio context or AudioMixer.
		return nil
	}
	raw, err := loadDesktopTrackWAVLocked(track)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTrackFailed, err)
	}
	if len(raw) == 0 {
		return nil
	}

	stream, err := wav.DecodeWithSampleRate(ctx.SampleRate(), bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTrackFailed, err)
	}

	var src io.Reader = stream
	if loop {
		alignedLen := stream.Length() &^ 3
		if alignedLen > 0 {
			src = ebitenaudio.NewInfiniteLoop(stream, alignedLen)
		}
	}

	player, err := ctx.NewPlayer(src)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTrackFailed, err)
	}
	player.Play()
	desktopTrackPlayer = player
	desktopTrackHasAudio = true
	return nil
}

func platformPlayTrack(track uint16, loop bool) error {
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	if !ebitenhost.UnrestrictedDesktop() && (track < 2 || track > 99) {
		return ErrInvalidTrack
	}
	if err := startDesktopTrackPlayerLocked(track, loop); err != nil {
		desktopTrackCur = 0
		desktopTrackLoop = false
		desktopTrackState = TrackStopped
		return err
	}
	desktopTrackCur = track
	desktopTrackLoop = loop
	desktopTrackState = TrackPlaying
	return nil
}

func platformStopTrack() error {
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	closeDesktopTrackPlayerLocked()
	desktopTrackCur = 0
	desktopTrackLoop = false
	desktopTrackState = TrackStopped
	return nil
}

func platformPauseTrack() error {
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	reconcileDesktopTrackStateLocked()
	if desktopTrackState == TrackPlaying {
		if cdda := ebitenhost.ActiveCDDAPlayer(); cdda != nil {
			cdda.Pause()
		}
		if desktopTrackPlayer != nil {
			desktopTrackPlayer.Pause()
		}
		desktopTrackState = TrackPaused
	}
	return nil
}

func platformResumeTrack() error {
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	if desktopTrackState == TrackPaused {
		if cdda := ebitenhost.ActiveCDDAPlayer(); cdda != nil {
			cdda.Resume()
		}
		if desktopTrackPlayer != nil {
			desktopTrackPlayer.Play()
		}
		desktopTrackState = TrackPlaying
	}
	return nil
}

func platformFadeTrack(level uint16, rate uint16) error {
	if level > 0x0400 {
		level = 0x0400
	}
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	if cdda := ebitenhost.ActiveCDDAPlayer(); cdda != nil {
		cdda.Fade(level, rate)
	}
	if desktopTrackPlayer != nil {
		desktopTrackPlayer.SetVolume(float64(level) / 1024.0)
	}
	return nil
}

func platformNotifyDiscAccess() {
	if ebitenhost.UnrestrictedDesktop() {
		return
	}
	_ = platformStopTrack()
}

func platformCurrentTrack() uint16 {
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	reconcileDesktopTrackStateLocked()
	return desktopTrackCur
}

func platformTrackState() TrackState {
	desktopTrackMu.Lock()
	defer desktopTrackMu.Unlock()
	reconcileDesktopTrackStateLocked()
	return desktopTrackState
}
