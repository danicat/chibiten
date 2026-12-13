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

// Package z80sram provides a Z80-SRAM-resident 10-channel YM2612 FM + SN76489 PSG
// music and SFX driver that runs entirely inside the Z80's private 8 KB SRAM.
//
// Because both the driver ($0000..$0BFF) and the compiled "Z8SR" sound bank
// ($0C00..$1DFF, up to 4,608 bytes / 4.5 KB) live inside Z80 private SRAM,
// playback makes zero 68000 bank-window reads, zero Word RAM accesses, and
// zero Z80 BUSREQ stalls after initial upload. This makes it suited for Sega CD
// 2M ASIC and Direct Color scenes where Word RAM and the 68000 bus are
// continuously busy and CD-DA cannot run alongside disc streaming.
package z80sram
