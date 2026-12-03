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

// Package audio provides Chibiten's Tier-1 portable game audio API: high-level
// FM/PSG voice controls and the hardware-neutral MusicDriver interface.
//
// For multi-channel Z80-driven music and SFX playback, use the Chibiten Sound
// Bank driver in github.com/danicat/chibiten/audio/csb.
package audio

// MusicDriver is the portable Tier-1 interface for game music and SFX playback.
type MusicDriver interface {
	PlayBGM(id uint8)
	StopBGM()
	FadeBGM(speed uint8)
	PauseBGM()
	ResumeBGM()
	PlaySFX(id, prio, ch uint8)
	PlayVoice(id uint16)
}
