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

// Package target exposes portable Tier-1 hardware capability flags so games can
// adapt cleanly between Mega Drive, Sega CD, and Desktop/WASM targets.
//
// On console targets (chibiten_md / chibiten_scd / chibiten_scd_sub), every
// capability flag is a compile-time constant, enabling zero-cycle dead-code and
// dead-.rodata elimination when guarding target-specific assets or branches.
//
// On Desktop/WASM builds, the same flags are runtime variables initialized from
// CHIBITEN_TARGET ("md"/"megadrive" or "scd"/"segacd", default "md") and
// CHIBITEN_UNRESTRICTED ("1" to bypass honest-by-default hardware caps; off by
// default).
package target
