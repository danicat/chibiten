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

//go:build !chibiten_md && !chibiten_scd_sub && !chibiten_target_32x && !chibiten_cpu_sh2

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
	if IsConsole || !IsMegaDrive || IsSegaCD || Is32X || Is32XCD || HasCDDA || HasDisc || HasPCM || HasASIC || HasBackupRAM || Has32X || HasSuperVDP || HasPWM {
		t.Fatalf("unexpected md flags: console=%v md=%v scd=%v 32x=%v 32xcd=%v has32x=%v svdp=%v pwm=%v",
			IsConsole, IsMegaDrive, IsSegaCD, Is32X, Is32XCD, Has32X, HasSuperVDP, HasPWM)
	}
	if Name() != "megadrive" {
		t.Fatalf("Name() = %q, want megadrive", Name())
	}

	for _, alias := range []string{"scd", "segacd", "mcd", "MegaCD"} {
		if err := SetDesktopTarget(alias); err != nil {
			t.Fatalf("SetDesktopTarget(%q): %v", alias, err)
		}
		if IsConsole || IsMegaDrive || !IsSegaCD || Is32X || Is32XCD || !HasCDDA || !HasDisc || !HasPCM || !HasASIC || !HasBackupRAM || Has32X || HasSuperVDP || HasPWM {
			t.Fatalf("unexpected %s flags: console=%v md=%v scd=%v 32x=%v has32x=%v",
				alias, IsConsole, IsMegaDrive, IsSegaCD, Is32X, Has32X)
		}
		if Name() != "segacd" {
			t.Fatalf("Name() = %q, want segacd", Name())
		}
	}

	for _, alias := range []string{"32x", "m32x", "Mega32X"} {
		if err := SetDesktopTarget(alias); err != nil {
			t.Fatalf("SetDesktopTarget(%q): %v", alias, err)
		}
		if IsConsole || IsMegaDrive || IsSegaCD || !Is32X || Is32XCD || HasCDDA || HasDisc || HasPCM || HasASIC || HasBackupRAM || !Has32X || !HasSuperVDP || !HasPWM {
			t.Fatalf("unexpected %s flags: console=%v md=%v scd=%v 32x=%v 32xcd=%v has32x=%v svdp=%v pwm=%v",
				alias, IsConsole, IsMegaDrive, IsSegaCD, Is32X, Is32XCD, Has32X, HasSuperVDP, HasPWM)
		}
		if Name() != "32x" {
			t.Fatalf("Name() = %q, want 32x", Name())
		}
	}

	if err := SetDesktopTarget("32xcd"); err != nil {
		t.Fatalf("SetDesktopTarget(32xcd): %v", err)
	}
	if IsConsole || IsMegaDrive || !IsSegaCD || !Is32X || !Is32XCD || !HasCDDA || !HasDisc || !HasPCM || !HasASIC || !HasBackupRAM || !Has32X || !HasSuperVDP || !HasPWM {
		t.Fatalf("unexpected 32xcd flags: console=%v md=%v scd=%v 32x=%v 32xcd=%v has32x=%v",
			IsConsole, IsMegaDrive, IsSegaCD, Is32X, Is32XCD, Has32X)
	}
	if Name() != "32xcd" {
		t.Fatalf("Name() = %q, want 32xcd", Name())
	}

	if err := SetDesktopTarget("bogus"); err == nil {
		t.Fatalf("expected error for unknown target name")
	}
}
