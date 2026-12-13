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

//go:build chibiten_scd_sub

package audio

import halmcd "github.com/danicat/chibiten/internal/hal/mcd"

var (
	subCurrentTrack uint16
	subTrackLoop    bool
	subTrackState   TrackState
)

func platformPlayTrack(track uint16, loop bool) error {
	if track < 2 || track > 99 {
		return ErrInvalidTrack
	}
	if err := halmcd.SubPlayCDDATrack(uint8(track), loop); err != nil {
		return ErrTrackFailed
	}
	subCurrentTrack = track
	subTrackLoop = loop
	subTrackState = TrackPlaying
	return nil
}

func platformStopTrack() error {
	if err := halmcd.SubStopCDDA(); err != nil {
		return ErrTrackFailed
	}
	subCurrentTrack = 0
	subTrackLoop = false
	subTrackState = TrackStopped
	return nil
}

func platformPauseTrack() error {
	if subTrackState != TrackPlaying {
		return nil
	}
	if err := halmcd.SubPauseCDDA(true); err != nil {
		return ErrTrackFailed
	}
	subTrackState = TrackPaused
	return nil
}

func platformResumeTrack() error {
	if subTrackState != TrackPaused {
		return nil
	}
	if err := halmcd.SubPauseCDDA(false); err != nil {
		return ErrTrackFailed
	}
	subTrackState = TrackPlaying
	return nil
}

func platformFadeTrack(level uint16, rate uint16) error {
	if level > 0x0400 {
		level = 0x0400
	}
	if err := halmcd.SubFadeCDDA(level, rate); err != nil {
		return ErrTrackFailed
	}
	return nil
}

func platformNotifyDiscAccess() {
	if subTrackState != TrackStopped {
		subCurrentTrack = 0
		subTrackLoop = false
		subTrackState = TrackStopped
	}
}

func platformCurrentTrack() uint16 {
	return subCurrentTrack
}

func platformTrackState() TrackState {
	return subTrackState
}

// IsTrackLooping reports whether the current CD-DA track is set to loop.
func IsTrackLooping() bool {
	return subTrackLoop
}
