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

// Package z80 is a Tier-2 Chibiten hardware package providing Mega Drive Z80
// audio coprocessor primitives (worker-side YM2612/PSG synth I/O, banked 32 KB
// ROM data reads, and shared-memory mailbox protocol) alongside host-side
// Launch, Stop, BindData, Send, Status, PutByte, and GetByte controls.
//
// In Chibiten's two-tier architecture, Tier-1 packages (chibiten, chibiten/audio,
// chibiten/scene, chibiten/vram, etc.) stay portable across Mega Drive, desktop,
// WebAssembly, and future Sega hardware targets. Tier-2 packages under chibiten/hw
// (hw/z80, hw/md, and future hw/mcd Word-RAM + hw/s32x dual-SH2 packages) expose
// explicit, opt-in access to target-specific coprocessors and hardware registers.
package z80
