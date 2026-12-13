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

// Package pcm provides a Tier-1, hardware-abstracted 8-channel stereo PCM SFX
// bank backed by the Sega CD Ricoh RF5C164 PCM chip (and desktop RF5C164Synth).
//
// Banks use the self-describing "CPCM" v1 binary format (256-byte page-0 header
// followed by 256-byte-aligned sign-magnitude RF5C164 waveforms with 0xFF stop
// pads), eliminating hardcoded Wave RAM page tables and frequency constants from
// game code.
package pcm
