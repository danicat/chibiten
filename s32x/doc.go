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

// Package s32x provides Chibiten's Tier-1 portable Sega 32X multi-CPU runtime,
// 256 KB SDRAM MemoryPlan validator, and double-buffered 128 KB FrameSurface API.
//
// MainApp[F], MasterApp[F], and SlaveApp[F] coordinate Main-68K, Master SH-2,
// and Slave SH-2 across COMM0-7 doorbells, uncached 0x26xxxxxx mailboxes, and
// 68K-to-SH2 DREQ FIFO streaming (keeping RV=0), with deterministic lockstep
// Desktop execution that copies FrameState by value.
//
// FrameSurface abstracts the Sega 32X double-buffered 128 KB framebuffer across
// Packed 8-bit (320x224), Direct Color 15-bit (up to 320x200 or 256x224 unless
// -unrestricted is enabled on Desktop), and scanline RLE modes with hardware
// PRI/Through mixing, VBlank-buffered palette flushes, Line Table scrolling,
// Auto-Fill clearing, and opaque vs. transparent Overwrite Image blitting.
package s32x
