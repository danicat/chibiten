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

import "testing"

func TestDesktopTargetSwitching(t *testing.T) {
	// Restore baseline Mega Drive profile and Unrestricted=false after test.
	defer func() {
		_ = SetDesktopTarget("md")
		SetUnrestricted(false)
	}()

	if err := SetDesktopTarget("md"); err != nil {
		t.Fatalf("SetDesktopTarget(md): %v", err)
	}
	if IsConsole || !IsMegaDrive || IsSegaCD || HasCDDA || HasDisc || HasPCM || HasASIC || HasBackupRAM {
		t.Fatalf("unexpected md flags: console=%v md=%v scd=%v cdda=%v disc=%v pcm=%v asic=%v bram=%v",
			IsConsole, IsMegaDrive, IsSegaCD, HasCDDA, HasDisc, HasPCM, HasASIC, HasBackupRAM)
	}
	if Name() != "megadrive" {
		t.Fatalf("Name() = %q, want megadrive", Name())
	}

	for _, alias := range []string{"scd", "segacd", "mcd", "MegaCD"} {
		if err := SetDesktopTarget(alias); err != nil {
			t.Fatalf("SetDesktopTarget(%q): %v", alias, err)
		}
		if IsConsole || IsMegaDrive || !IsSegaCD || !HasCDDA || !HasDisc || !HasPCM || !HasASIC || !HasBackupRAM {
			t.Fatalf("unexpected %s flags: console=%v md=%v scd=%v cdda=%v disc=%v pcm=%v asic=%v bram=%v",
				alias, IsConsole, IsMegaDrive, IsSegaCD, HasCDDA, HasDisc, HasPCM, HasASIC, HasBackupRAM)
		}
		if Name() != "segacd" {
			t.Fatalf("Name() = %q, want segacd", Name())
		}
	}

	if err := SetDesktopTarget("bogus"); err == nil {
		t.Fatalf("expected error for unknown target name")
	}
}

func TestUnrestrictedDefaultsOffAndToggles(t *testing.T) {
	defer SetUnrestricted(false)

	if Unrestricted {
		t.Fatalf("expected Unrestricted to default to false")
	}
	SetUnrestricted(true)
	if !Unrestricted {
		t.Fatalf("expected Unrestricted to be true after SetUnrestricted(true)")
	}
	SetUnrestricted(false)
	if Unrestricted {
		t.Fatalf("expected Unrestricted to be false after SetUnrestricted(false)")
	}
}
