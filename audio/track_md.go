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

//go:build chibiten_md && !chibiten_scd && !chibiten_scd_sub

package audio

func platformPlayTrack(track uint16, loop bool) error {
	_, _ = track, loop
	return ErrTrackNotSupported
}

func platformStopTrack() error {
	return ErrTrackNotSupported
}

func platformPauseTrack() error {
	return ErrTrackNotSupported
}

func platformResumeTrack() error {
	return ErrTrackNotSupported
}

func platformFadeTrack(level uint16, rate uint16) error {
	_, _ = level, rate
	return ErrTrackNotSupported
}

func platformNotifyDiscAccess() {}

func platformCurrentTrack() uint16 {
	return 0
}

func platformTrackState() TrackState {
	return TrackStopped
}

// IsTrackLooping reports whether the current CD-DA track is set to loop.
func IsTrackLooping() bool {
	return false
}
