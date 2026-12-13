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

// Package directcolor provides opt-in 512-color Direct Color CRAM DMA rendering
// for Mega Drive and Sega CD targets, with full Desktop and Headless preview parity.
//
// Standard Chibiten packages do not import x/directcolor, so games that do not use
// Direct Color CRAM DMA incur zero ROM and zero WRAM overhead.
//
// # Hardware Mechanism
//
// While the Mega Drive VDP (YM7101) display is turned off (Reg 1 = 0x34), the DAC
// outputs CRAM[0] directly across the scanline. Setting VDP auto-increment to 0
// (Reg 15 = 0x00) and triggering a continuous 68000-to-CRAM DMA targeting CRAM
// byte offset 0 ($C0000080) streams one 9-bit RGB333 color word every two H40
// pixels (160 logical columns across the 320-pixel active screen), displaying up
// to 512 simultaneous colors on screen.
//
// During forced blanking in H40 mode, the YM7101 continues DMAing words into
// CRAM[0] throughout horizontal borders and HBlank. Each H40 scanline has 210 VDP
// slots and 6 DRAM refresh slots (5 active + 1 in HBlank); each refresh slot costs
// 2 fast-DMA fetch slots, so YM7101 silicon and cycle-accurate emulators (BlastEm,
// Exodus, jgenesis) consume exactly StrideWords (198) words per scanline
// (StrideBytes = 396 bytes). Every Surface scanline stores VisibleOffsetWords (16)
// leading HBlank/left-border words, Width (160) visible active words, and 22
// trailing right-border/HBlank words so multi-line DMA bursts stay horizontally
// locked with zero skew.
//
// # Hardware & Emulator Compatibility
//
// Mid-scanline 512-color CRAM DMA depends on dot-level YM7101 VDP DMA slot timing
// while the display is blanked. It works on real Mega Drive / Sega CD hardware and
// cycle-accurate emulators such as BlastEm, Exodus, and jgenesis. Scanline-based
// emulators such as Genesis Plus GX do not emulate mid-scanline CRAM DMA streaming
// during forced blanking and collapse the burst into a single color per scanline.
// For visuals that must render identically on scanline-based emulators as well as
// real hardware, use x/palette HBlank raster splits and Shadow/Highlight mode.
//
// When the DMA burst finishes after StrideWords * Config.LineCount words, active
// display (Reg 1 = 0x74), VDP auto-increment (Reg 15 = 0x02), and CRAM[0]
// (Config.BackdropRGB333) are restored cleanly inside HBlank so remaining scanlines
// render normal 320px VDP planes and sprites without partial-line clipping.
//
// # Zero-WRAM Framebuffers and 1M/1M Dual-CPU Bank Switching
//
// A full 198x224 RGB333 DMA buffer requires 88,704 bytes (more than the Mega
// Drive's 64 KB Main WRAM). On Sega CD targets, NewWordRAMSurface and
// NewWordRAM1MSurface write big-endian RGB333 words directly into Sega CD Word RAM
// ($200000+) with zero Main WRAM allocation. NewWordRAM1MSurface validates that
// offset + SurfaceBytes(lines) <= WordRAM1MSize (128 KB) so the entire surface
// stays inside one 1M bank (zero 128 KB DMA splits) while the 12.5 MHz Sub-68K
// renders the next frame into the opposite bank at WordRAM1MSubBase ($0C0000) for
// locked 60 FPS animation. On Desktop/Headless builds, Surface allocates a backing
// StrideWords * lines []uint16 slice and presents only the Width (160) visible
// columns per row via an optional internal/host/ebiten overlay hook.
//
// # Frame Timing
//
// Call PresentDMA cleanly after screen.Commit() inside Draw() when Update()
// finishes well before Config.StartLine (typically < 2 ms, or inside VBlank).
// PresentAddrDMA keeps CPU interrupts enabled while waiting for scanline
// StartLine-1 so VInt (line 224) and HBlank handlers above StartLine are never
// missed, and enters the current frame immediately when called during VBlank or
// above StartLine with zero double-frame stalls.
//
// # Refresh-Slot Compensation
//
// In H40 mode, the YM7101 executes 5 internal DRAM refresh cycles across each
// 160-slot active scanline (columns 25, 57, 89, 121, and 153), stalling CRAM DMA
// for one 2-pixel slot at each refresh point. Use CompensateScanline,
// (*Surface).CompensateRefresh, or MapX together with Config.CompensateRefresh
// so logos and horizontal geometry stay undistorted on real hardware and accurate
// emulators while preserving exact Desktop/Headless parity.
package directcolor
