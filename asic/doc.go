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

// Package asic provides a portable hardware-accelerated rotation, scaling, and
// Mode-7 perspective viewport powered by the Sega CD Graphics ASIC on console
// and a software rasterizer with identical stamp/trace semantics on Desktop/WASM.
//
// On Sega CD in layout="2m", Viewport automatically targets a disjoint 32 KB
// Word RAM window ($28000..$2FFFF), relocates non-zero stamp IDs for hardware
// addressing, and dispatches the 12.5 MHz Sub-CPU ASIC via the WRAM-resident
// handoff trampoline so 64x64 and 80x64 viewports render at 60 FPS with zero
// VBlank spills. On Sega CD in layout="wram", Viewport keeps the non-blocking
// async Word RAM pipeline at $00000. On Mega Drive cartridge builds without
// Sega CD hardware, LoadScene fails fast with ErrNotSupported.
package asic
