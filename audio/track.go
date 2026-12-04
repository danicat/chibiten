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

package audio

// TrackError is a zero-allocation compile-time error string compatible with Strict Hardware Go v1.
type TrackError string

// Error returns the error message.
func (e TrackError) Error() string {
	return string(e)
}

// Sentinel errors returned by portable streamed / CD-DA track playback.
var (
	ErrTrackNotSupported error = TrackError("audio: streamed/CD-DA tracks are not supported on this target")
	ErrInvalidTrack      error = TrackError("audio: invalid track number (expected 2..99 or registered desktop track)")
	ErrTrackFailed       error = TrackError("audio: track playback command failed")
)

// TrackState reports the lifecycle state of the active streamed / CD-DA track.
type TrackState uint8

const (
	TrackStopped TrackState = 0
	TrackPlaying TrackState = 1
	TrackPaused  TrackState = 2
)

// PlayTrack starts playback of streamed / CD-DA audio track (typically 2..99), optionally looping.
func PlayTrack(track uint16, loop bool) error {
	return platformPlayTrack(track, loop)
}

// StopTrack stops the currently active streamed / CD-DA track.
func StopTrack() error {
	return platformStopTrack()
}

// PauseTrack pauses the currently playing streamed / CD-DA track.
func PauseTrack() error {
	return platformPauseTrack()
}

// ResumeTrack resumes a previously paused streamed / CD-DA track.
func ResumeTrack() error {
	return platformResumeTrack()
}

// FadeTrack ramps streamed / CD-DA track volume toward level (0x0000=silent .. 0x0400=full)
// at Sega CD BIOS FDRCHG rate (units per 1/75s CD sector; 0 snaps immediately).
func FadeTrack(level uint16, rate uint16) error {
	return platformFadeTrack(level, rate)
}

// NotifyDiscAccess notifies the audio subsystem that a CD-ROM data access occurred.
// On real Sega CD hardware (single laser) and honest-by-default desktop hosts, data reads
// stop active CD-DA playback. Desktop hosts with CHIBITEN_UNRESTRICTED=1 bypass this stop.
func NotifyDiscAccess() {
	platformNotifyDiscAccess()
}

// CurrentTrack returns the active track number, or 0 if no track is active.
func CurrentTrack() uint16 {
	return platformCurrentTrack()
}

// IsTrackPlaying reports whether a streamed / CD-DA track is actively playing (not stopped or paused).
func IsTrackPlaying() bool {
	return platformTrackState() == TrackPlaying
}

// GetTrackState returns the current TrackState (TrackStopped, TrackPlaying, or TrackPaused).
func GetTrackState() TrackState {
	return platformTrackState()
}
