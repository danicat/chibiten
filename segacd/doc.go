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

// Package segacd provides Chibiten's native Dual-CPU Sega CD runtime,
// deterministic Word RAM allocator, and desktop/headless parity runner.
//
// A Dual-CPU Sega CD game is split across three packages:
//   - ./shared: defines the flat value-only FrameState struct shared through Word RAM.
//   - ./sim:    implements SubApp[F] on the 12.5 MHz Sub-68K in 512 KB PRG-RAM
//     (game simulation, AI, physics, disc asset cache, RF5C164 PCM, _BURAM, ASIC).
//   - ./view:   implements MainApp[F] on the 7.67 MHz Main-68K in 64 KB WRAM
//     (VDP sprite/plane/palette rendering, HBlank, pad polling, Z80 audio cues).
//
// By default, segacd runs in pipelined 1M/1M mode (Mode1M, +1 frame / 16.6 ms
// latency) for full lockstep-free ~20 MHz dual-CPU parallelism. Games can opt
// into 0-frame latency (Config.Lockstep), contiguous 256 KB 2M Word RAM
// (Config.Mode = Mode2M), or dynamic on-demand 1M -> 2M -> 1M switching for
// Graphics ASIC scenes via SubContext.RequestMode2M / RequestMode1M.
//
// Audio is completely agnostic: Z80 .CSB FM/PSG music stays first-class via
// MemoryPlan.MirroredCSBBytes (identical .CSB bank bytes mirrored at the top
// of both 1M Word RAM banks for zero-BUSREQ, glitch-free playback across VBlank
// flips), alongside direct Sub-CPU RF5C164 PCM and optional Red Book CD-DA.
package segacd
