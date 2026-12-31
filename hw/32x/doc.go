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

// Package hw32x (import path github.com/danicat/chibiten/hw/32x) is a Tier-2
// Chibiten hardware package providing an opt-in, direct escape hatch to Sega
// 32X SuperVDP, CRAM, Auto-Fill, Line Table, and Framebuffer/Overwrite Image
// registers.
//
// Normal portable games should stay on Tier-1 github.com/danicat/chibiten/s32x.
// Import hw/32x only when direct SH-2 or 68000-side 32X register access is needed.
package hw32x
