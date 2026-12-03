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

package fixed

import "testing"

func TestQ16_16Basics(t *testing.T) {
	a := FromInt(3)
	b := FromFloat(1.5)
	if got := a.Add(b); got != FromFloat(4.5) {
		t.Fatalf("Add got %d, want %d", got, FromFloat(4.5))
	}
	if got := a.Sub(b); got != FromFloat(1.5) {
		t.Fatalf("Sub got %d, want %d", got, FromFloat(1.5))
	}
	if got := a.Mul(b); got != FromFloat(4.5) {
		t.Fatalf("Mul got %d, want %d", got, FromFloat(4.5))
	}
	if got := a.Div(b); got != FromInt(2) {
		t.Fatalf("Div got %d, want %d", got, FromInt(2))
	}
	if got := FromFloat(1.0).Div(FromFloat(3.0)); got != 0x5555 {
		t.Fatalf("1/3 got 0x%x, want 0x5555", got)
	}
	if got := FromFloat(-2.25).Mul(FromFloat(1.5)); got != FromFloat(-3.375) {
		t.Fatalf("signed Mul got %d, want %d", got, FromFloat(-3.375))
	}
	if got := FromFloat(-9.0).Div(FromFloat(2.0)); got != FromFloat(-4.5) {
		t.Fatalf("signed Div got %d, want %d", got, FromFloat(-4.5))
	}
	if got := FromFloat(7.75).Int(); got != 7 {
		t.Fatalf("Int got %d, want 7", got)
	}
	if got := FromFloat(-2.5).Abs(); got != FromFloat(2.5) {
		t.Fatalf("Abs got %d, want %d", got, FromFloat(2.5))
	}
	if got := FromFloat(2.5).Neg(); got != FromFloat(-2.5) {
		t.Fatalf("Neg got %d, want %d", got, FromFloat(-2.5))
	}
	if got := FromFloat(3.25).ToQ8_8(); got != FromFloat16(3.25) {
		t.Fatalf("ToQ8_8 got %d, want %d", got, FromFloat16(3.25))
	}
}

func TestQ8_8Basics(t *testing.T) {
	a := FromInt16(4)
	b := FromFloat16(1.5)
	if got := a.Add(b); got != FromFloat16(5.5) {
		t.Fatalf("Add got %d, want %d", got, FromFloat16(5.5))
	}
	if got := a.Sub(b); got != FromFloat16(2.5) {
		t.Fatalf("Sub got %d, want %d", got, FromFloat16(2.5))
	}
	if got := a.Mul(b); got != FromInt16(6) {
		t.Fatalf("Mul got %d, want %d", got, FromInt16(6))
	}
	if got := a.Div(FromFloat16(2.0)); got != FromInt16(2) {
		t.Fatalf("Div got %d, want %d", got, FromInt16(2))
	}
	if got := FromFloat16(-3.5).Mul(FromFloat16(2.0)); got != FromInt16(-7) {
		t.Fatalf("signed Mul got %d, want %d", got, FromInt16(-7))
	}
	if got := FromFloat16(5.75).Int(); got != 5 {
		t.Fatalf("Int got %d, want 5", got)
	}
	if got := FromFloat16(3.5).ToQ16_16(); got != FromFloat(3.5) {
		t.Fatalf("ToQ16_16 got %d, want %d", got, FromFloat(3.5))
	}
}

func TestFixedFailFast(t *testing.T) {
	assertPanics := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("%s did not panic", name)
			}
		}()
		fn()
	}

	assertPanics("Q16_16 div by zero", func() {
		_ = FromInt(1).Div(0)
	})
	assertPanics("Q8_8 div by zero", func() {
		_ = FromInt16(1).Div(0)
	})
	assertPanics("FromFloat overflow", func() {
		_ = FromFloat(40000.0)
	})
	assertPanics("FromFloat16 overflow", func() {
		_ = FromFloat16(200.0)
	})
}
