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

package fixed

// FromFloat converts a floating-point constant to Q16_16 with nearest rounding.
// Under chibiten_md builds, calls with constant expressions fold at compile time in chibitenc.
func FromFloat(v float64) Q16_16 {
	scaled := v * 65536.0
	if !(scaled >= -2147483648.0 && scaled <= 2147483647.0) {
		panic("fixed: Q16_16 overflow or NaN in FromFloat")
	}
	if scaled >= 0 {
		return Q16_16(scaled + 0.5)
	}
	return Q16_16(scaled - 0.5)
}

// FromFloat16 converts a floating-point constant to Q8_8 with nearest rounding.
// Under chibiten_md builds, calls with constant expressions fold at compile time in chibitenc.
func FromFloat16(v float64) Q8_8 {
	scaled := v * 256.0
	if !(scaled >= -32768.0 && scaled <= 32767.0) {
		panic("fixed: Q8_8 overflow or NaN in FromFloat16")
	}
	if scaled >= 0 {
		return Q8_8(scaled + 0.5)
	}
	return Q8_8(scaled - 0.5)
}
