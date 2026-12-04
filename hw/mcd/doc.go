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

// Package mcd is a Tier-2 Chibiten hardware package providing an opt-in, direct
// escape hatch to Sega CD / Mega-CD expansion hardware.
//
// Normal games should stay on Tier-1 portable packages (github.com/danicat/chibiten,
// audio, disc, input, sram, physics, tilemap, sprite, scene, ui). Import hw/mcd
// only when direct Sega CD hardware control is needed:
//
//   - Gate Array & Word RAM: Sub-CPU reset/bus control, PRG-RAM bank switching,
//     2M/1M Word RAM ownership handoff, Level 4 HBlank vector mirror ($A12006),
//     and Sub-CPU INT2 triggering.
//   - COMM IPC & BIOS: lockstep Main<->Sub Gate Array command/status packets,
//     CD-DA audio track control, ISO-9660 file/sector reads, and internal 8 KB
//     Backup RAM (_BURAM) transfers.
//   - RF5C164 PCM: 8-channel 32.552 kHz PCM sample upload and playback control
//     (via Sub-CPU IPC from Main-CPU, or direct odd-byte MMIO on Sub-CPU).
//   - Graphics ASIC: hardware stamp-map rotation and scaling engine ($FF8058-$FF8066)
//     and trace table encoding helpers.
package mcd
