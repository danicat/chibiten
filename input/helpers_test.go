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

//go:build !chibiten_md

package input

import "testing"

func TestRepeaterBufferCoyoteAndBindings(t *testing.T) {
	var rep Repeater
	rep.InitialDelay = 3
	rep.Period = 2
	if !rep.Update(true, true) {
		t.Fatal("initial press should fire immediately")
	}
	for i := 0; i < 3; i++ {
		if rep.Update(true, false) {
			t.Fatalf("should not fire during initial delay tick %d", i)
		}
	}
	if !rep.Update(true, false) {
		t.Fatal("should fire right after initial delay")
	}
	if rep.Update(false, false) {
		t.Fatal("released button should not fire")
	}

	var buf Buffer
	buf.Trigger(2)
	buf.Step()
	if !buf.Active() || !buf.Consume() || buf.Active() {
		t.Fatal("Buffer Trigger/Step/Consume contract failed")
	}

	var coy Coyote
	coy.Update(true, 4)
	coy.Update(false, 4)
	if !coy.Active() {
		t.Fatal("Coyote should remain active after leaving ground")
	}
	coy.Consume()
	if coy.Active() {
		t.Fatal("Coyote should be inactive after Consume")
	}

	var binds Bindings
	binds.Bind(0, BtnA|BtnC)
	if binds.Map[0] != (BtnA | BtnC) {
		t.Fatalf("Bindings.Map[0] = 0x%X, want 0x%X", binds.Map[0], BtnA|BtnC)
	}
}
