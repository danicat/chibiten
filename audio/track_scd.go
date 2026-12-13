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

//go:build chibiten_md && chibiten_scd && !chibiten_scd_sub

package audio

import halmcd "github.com/danicat/chibiten/internal/hal/mcd"

var (
	scdCurrentTrack uint16
	scdTrackLoop    bool
	scdTrackState   TrackState
)

func platformPlayTrack(track uint16, loop bool) error {
	if track < 2 || track > 99 {
		return ErrInvalidTrack
	}
	if err := halmcd.PlayCDDATrack(uint8(track), loop); err != nil {
		return ErrTrackFailed
	}
	scdCurrentTrack = track
	scdTrackLoop = loop
	scdTrackState = TrackPlaying
	return nil
}

func platformStopTrack() error {
	if err := halmcd.StopCDDA(); err != nil {
		return ErrTrackFailed
	}
	scdCurrentTrack = 0
	scdTrackLoop = false
	scdTrackState = TrackStopped
	return nil
}

func platformPauseTrack() error {
	if scdTrackState != TrackPlaying {
		return nil
	}
	if err := halmcd.PauseCDDA(true); err != nil {
		return ErrTrackFailed
	}
	scdTrackState = TrackPaused
	return nil
}

func platformResumeTrack() error {
	if scdTrackState != TrackPaused {
		return nil
	}
	if err := halmcd.PauseCDDA(false); err != nil {
		return ErrTrackFailed
	}
	scdTrackState = TrackPlaying
	return nil
}

func platformFadeTrack(level uint16, rate uint16) error {
	if err := halmcd.FadeCDDA(level, rate); err != nil {
		return ErrTrackFailed
	}
	return nil
}

func platformNotifyDiscAccess() {
	if scdTrackState != TrackStopped {
		scdCurrentTrack = 0
		scdTrackLoop = false
		scdTrackState = TrackStopped
	}
}

func platformCurrentTrack() uint16 {
	return scdCurrentTrack
}

func platformTrackState() TrackState {
	return scdTrackState
}

// IsTrackLooping reports whether the current CD-DA track is set to loop.
func IsTrackLooping() bool {
	return scdTrackLoop
}
