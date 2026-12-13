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

// Package libretro provides a fast, headless libretro v1 core runner for
// verifying Mega Drive ROMs and Sega CD BIOS/ISO images without launching a
// GUI emulator.
//
// On macOS and Linux with CGo enabled, it dynamically loads any libretro core
// shared library (such as genesis_plus_gx_libretro.dylib, blastem, or
// picodrive), drives emulated frames in a tight loop, injects scripted joypad
// inputs, captures VDP frames as PNG screenshots, and reports video and audio
// verification metrics.
package libretro
