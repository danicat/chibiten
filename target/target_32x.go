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

//go:build chibiten_target_32x && !chibiten_target_32xcd

package target

// Compile-time target capabilities for Sega 32X cartridge builds
// (Main-68K, Master SH-2, and Slave SH-2).
// All flags are constants so unused branches and their .rodata assets are
// stripped with zero runtime cost.
const (
	HasCDDA      = false
	HasDisc      = false
	HasPCM       = false
	HasASIC      = false
	HasBackupRAM = false
	Has32X       = true
	HasSuperVDP  = true
	HasPWM       = true

	IsConsole   = true
	IsMegaDrive = false
	IsSegaCD    = false
	Is32X       = true
	Is32XCD     = false

	Unrestricted = false
)
