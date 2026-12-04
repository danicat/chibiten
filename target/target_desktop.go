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

//go:build !chibiten_md && !chibiten_scd_sub

package target

import (
	"fmt"
	"os"
	"strings"

	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

// Runtime target capabilities for Desktop and WASM builds.
// Initialized from CHIBITEN_TARGET ("md"/"megadrive" or "scd"/"segacd",
// default "md") and CHIBITEN_UNRESTRICTED ("1" to bypass honest-by-default
// console limits; off by default).
var (
	HasCDDA      bool
	HasDisc      bool
	HasPCM       bool
	HasASIC      bool
	HasBackupRAM bool

	IsConsole   = false
	IsMegaDrive = true
	IsSegaCD    = false

	// Unrestricted disables honest-by-default desktop hardware caps (such as
	// the 7.2 KB VBlank DMA cap and single-laser CD-DA stop) when explicitly
	// enabled via CHIBITEN_UNRESTRICTED=1 or SetUnrestricted(true).
	Unrestricted = false
)

func init() {
	if raw := strings.TrimSpace(os.Getenv("CHIBITEN_TARGET")); raw != "" {
		if err := SetDesktopTarget(raw); err != nil {
			panic(err)
		}
	} else {
		_ = SetDesktopTarget("md")
	}

	Unrestricted = ebitenhost.UnrestrictedDesktop()
}

// SetDesktopTarget configures the active desktop/WASM hardware capability profile.
// Accepted values are "md", "megadrive", "genesis", "scd", "segacd", "mcd", and "megacd".
func SetDesktopTarget(name string) error {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "md", "megadrive", "genesis":
		HasCDDA = false
		HasDisc = false
		HasPCM = false
		HasASIC = false
		HasBackupRAM = false
		IsConsole = false
		IsMegaDrive = true
		IsSegaCD = false
		return nil
	case "scd", "segacd", "mcd", "megacd":
		HasCDDA = true
		HasDisc = true
		HasPCM = true
		HasASIC = true
		HasBackupRAM = true
		IsConsole = false
		IsMegaDrive = false
		IsSegaCD = true
		return nil
	default:
		return fmt.Errorf("target: unknown CHIBITEN_TARGET %q (expected md/megadrive or scd/segacd)", name)
	}
}

// SetUnrestricted enables or disables the desktop unrestricted mode bypass.
func SetUnrestricted(enabled bool) {
	Unrestricted = enabled
	ebitenhost.SetUnrestrictedDesktop(enabled)
}
