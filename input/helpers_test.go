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

import (
	"testing"

	"github.com/danicat/chibiten/internal/engine"
)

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

	engine.ResetPadsState()
	defer engine.ResetPadsState()

	var binds Bindings
	binds.Bind(0, BtnA|BtnC)
	binds.Bind(1, BtnB)
	binds.Bind(MaxActions, BtnStart) // out-of-range actionID must be ignored safely

	// Frame 1: press BtnA (matches multi-button action 0) and BtnB (action 1).
	engine.UpdatePadFrame(0, uint16(BtnA|BtnB), true, false)
	if !binds.Held(0, 0) || !binds.Held(0, 1) || binds.Held(0, 2) || binds.Held(0, MaxActions) {
		t.Fatal("Bindings.Held frame 1 mismatch")
	}
	if !binds.JustPressed(0, 1) || binds.JustPressed(0, 2) || binds.JustPressed(0, MaxActions) {
		t.Fatal("Bindings.JustPressed frame 1 mismatch")
	}
	if binds.JustReleased(0, 1) {
		t.Fatal("Bindings.JustReleased should be false on initial press")
	}

	// Frame 2: hold BtnA, release BtnB.
	engine.UpdatePadFrame(0, uint16(BtnA), true, false)
	if !binds.Held(0, 0) || binds.Held(0, 1) {
		t.Fatal("Bindings.Held frame 2 mismatch")
	}
	if binds.JustPressed(0, 1) || !binds.JustReleased(0, 1) || binds.JustReleased(0, 0) {
		t.Fatal("Bindings.JustReleased frame 2 mismatch")
	}
}
