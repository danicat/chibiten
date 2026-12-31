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

//go:build ((chibiten_md && chibiten_scd) || chibiten_scd_sub) && !chibiten_target_32x

package target

// Compile-time target capabilities for Sega CD / Mega-CD builds (Main-CPU and Sub-CPU).
// All flags are constants so unused branches and their .rodata assets are
// stripped with zero runtime cost.
const (
	HasCDDA      = true
	HasDisc      = true
	HasPCM       = true
	HasASIC      = true
	HasBackupRAM = true
	Has32X       = false
	HasSuperVDP  = false
	HasPWM       = false

	IsConsole   = true
	IsMegaDrive = false
	IsSegaCD    = true
	Is32X       = false
	Is32XCD     = false

	Unrestricted = false
)
