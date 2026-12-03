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

package physics

import "testing"

func TestSlopeSurfaceOffsetsAndResolveFloor(t *testing.T) {
	if got := SlopeSurfaceOffset(SlopeFloor45L, 0, 16); got != 15 {
		t.Fatalf("SlopeFloor45L x=0 got %d, want 15", got)
	}
	if got := SlopeSurfaceOffset(SlopeFloor45L, 15, 16); got != 0 {
		t.Fatalf("SlopeFloor45L x=15 got %d, want 0", got)
	}
	if got := SlopeSurfaceOffset(SlopeFloor45R, 4, 16); got != 4 {
		t.Fatalf("SlopeFloor45R x=4 got %d, want 4", got)
	}
	if got := SlopeSurfaceOffset(SlopeFloor22LLo, 0, 16); got != 15 {
		t.Fatalf("SlopeFloor22LLo x=0 got %d, want 15", got)
	}
	if got := SlopeSurfaceOffset(SlopeFloor22LHi, 15, 16); got != 0 {
		t.Fatalf("SlopeFloor22LHi x=15 got %d, want 0", got)
	}

	b := Body{
		Y:      104 << SubShift9,
		VY:     1 << SubShift9,
		HitBox: Box{Bottom: 8},
	}
	// Tile top at 100, 45L slope at localX=8 => surface at 100 + 7 = 107. Feet are at 112 (inside tile [100..116]).
	if !b.ResolveSlopeFloor(SubShift9, 100, 8, 16, SlopeFloor45L) {
		t.Fatal("expected ResolveSlopeFloor to snap body to slope")
	}
	if !b.Grounded || b.VY != 0 || (b.Y>>SubShift9)+int32(b.HitBox.Bottom) != 107 {
		t.Fatalf("snapped body = %+v, want feet at 107 grounded", b)
	}
}
