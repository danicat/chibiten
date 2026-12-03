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

package input

import (
	"testing"

	"github.com/danicat/chibiten/internal/engine"
)

func TestInputEdgeDetectionAndFlags(t *testing.T) {
	engine.ResetPadsState()

	engine.UpdatePadFrame(0, uint16(BtnA|BtnUp), true, true)
	if PadState(0) != (BtnA | BtnUp) {
		t.Fatalf("PadState mismatch: got %#x", PadState(0))
	}
	if !IsHeld(0, BtnA) || !IsHeld(0, BtnUp) || IsHeld(0, BtnB) || IsHeld(0, 0) {
		t.Fatalf("IsHeld mismatch")
	}
	if !JustPressed(0, BtnA) || !JustPressed(0, BtnUp) {
		t.Fatalf("expected BtnA and BtnUp JustPressed on frame 1")
	}
	if !IsSixButton(0) || !IsConnected(0) {
		t.Fatalf("expected 6-button connected on port 0")
	}
	if IsConnected(1) {
		t.Fatalf("expected port 1 disconnected")
	}

	engine.UpdatePadFrame(0, uint16(BtnA), true, true)
	if JustPressed(0, BtnA) {
		t.Fatalf("BtnA should not be JustPressed while held on frame 2")
	}
	if !IsHeld(0, BtnA) {
		t.Fatalf("BtnA should still be held on frame 2")
	}
	if !JustReleased(0, BtnUp) {
		t.Fatalf("expected BtnUp JustReleased on frame 2")
	}

	defer func() {
		if recover() == nil {
			t.Fatalf("expected panic on invalid player index")
		}
	}()
	_ = PadState(2)
}
