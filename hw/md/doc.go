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

// Package md is a Tier-2 Chibiten hardware package providing an opt-in, direct
// 68000-side escape hatch to Sega Mega Drive / Genesis hardware.
//
// Normal games should stay on Tier-1 portable packages (github.com/danicat/chibiten,
// audio, audio/csb, input, sram, physics, tilemap, sprite, scene, ui). Import
// hw/md only when direct hardware control is needed:
//
//   - VDP: raw register writes, status/HV counters, VRAM/CRAM/VSRAM DMA,
//     custom VRAM layouts, SAT uploads, scroll tables, highlight/shadow, and
//     HBlank interrupt hooks.
//   - Audio: direct YM2612 FM/DAC and SN76489 PSG register pokes from the 68000.
//   - Z80 Bus: Z80 bus request/release, reset, RAM read/write, and raw driver
//     upload (pair with github.com/danicat/chibiten/hw/z80 to write Z80 code in Go).
//   - I/O & Cartridge: raw joypad ports, I/O version register, SRAM bank lock,
//     and SSF2 ROM bank switching.
package md
