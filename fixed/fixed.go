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

const (
	// Shift16 is the fractional bit width of Q16_16.
	Shift16 = 16
	// One16 represents 1.0 in Q16_16 fixed-point format.
	One16 Q16_16 = 1 << Shift16
	// Half16 represents 0.5 in Q16_16 fixed-point format.
	Half16 Q16_16 = 1 << (Shift16 - 1)

	// Shift8 is the fractional bit width of Q8_8.
	Shift8 = 8
	// One8 represents 1.0 in Q8_8 fixed-point format.
	One8 Q8_8 = 1 << Shift8
	// Half8 represents 0.5 in Q8_8 fixed-point format.
	Half8 Q8_8 = 1 << (Shift8 - 1)
)

// Q16_16 is a signed 32-bit 16.16 fixed-point number.
type Q16_16 int32

// Q8_8 is a signed 16-bit 8.8 fixed-point number optimized for 68000 hot paths.
type Q8_8 int16

// FromInt converts a 32-bit integer to Q16_16.
func FromInt(v int32) Q16_16 {
	return Q16_16(v << Shift16)
}

// FromInt16 converts a 16-bit integer to Q8_8.
func FromInt16(v int16) Q8_8 {
	return Q8_8(v << Shift8)
}

func absU32(v int32) uint32 {
	if v < 0 {
		return uint32(-v)
	}
	return uint32(v)
}

// Add returns a + b.
func (a Q16_16) Add(b Q16_16) Q16_16 {
	return a + b
}

// Sub returns a - b.
func (a Q16_16) Sub(b Q16_16) Q16_16 {
	return a - b
}

// Neg returns -a.
func (a Q16_16) Neg() Q16_16 {
	return -a
}

// Abs returns the magnitude of a.
func (a Q16_16) Abs() Q16_16 {
	if a < 0 {
		return -a
	}
	return a
}

// Int returns the floored signed integer part of a (arithmetic right shift).
func (a Q16_16) Int() int32 {
	return int32(a >> Shift16)
}

// ToQ8_8 converts a Q16_16 value to Q8_8 by shifting right 8 bits.
func (a Q16_16) ToQ8_8() Q8_8 {
	return Q8_8(a >> 8)
}

// Mul multiplies two Q16_16 values using 32-bit partial products without 64-bit runtime integers.
func (a Q16_16) Mul(b Q16_16) Q16_16 {
	if a == 0 || b == 0 {
		return 0
	}
	neg := (a < 0) != (b < 0)
	ua := absU32(int32(a))
	ub := absU32(int32(b))

	ahi := ua >> 16
	alo := ua & 0xFFFF
	bhi := ub >> 16
	blo := ub & 0xFFFF

	res := ((ahi * bhi) << 16) + (ahi * blo) + (alo * bhi) + ((alo * blo) >> 16)
	if neg {
		return -Q16_16(res)
	}
	return Q16_16(res)
}

// Div divides two Q16_16 values using 32-bit shift-subtract division without 64-bit runtime integers.
func (a Q16_16) Div(b Q16_16) Q16_16 {
	if b == 0 {
		panic("fixed: Q16_16 division by zero")
	}
	if a == 0 {
		return 0
	}
	neg := (a < 0) != (b < 0)
	ua := absU32(int32(a))
	ub := absU32(int32(b))

	q := (ua / ub) << 16
	rem := ua % ub

	for i := 15; i >= 0; i-- {
		rem <<= 1
		if rem >= ub {
			rem -= ub
			q |= uint32(1) << uint32(i)
		}
	}

	if neg {
		return -Q16_16(q)
	}
	return Q16_16(q)
}

// Add returns a + b.
func (a Q8_8) Add(b Q8_8) Q8_8 {
	return a + b
}

// Sub returns a - b.
func (a Q8_8) Sub(b Q8_8) Q8_8 {
	return a - b
}

// Neg returns -a.
func (a Q8_8) Neg() Q8_8 {
	return -a
}

// Abs returns the magnitude of a.
func (a Q8_8) Abs() Q8_8 {
	if a < 0 {
		return -a
	}
	return a
}

// Int returns the floored signed integer part of a (arithmetic right shift).
func (a Q8_8) Int() int16 {
	return int16(a >> Shift8)
}

// ToQ16_16 widens a Q8_8 value to Q16_16.
func (a Q8_8) ToQ16_16() Q16_16 {
	return Q16_16(a) << 8
}

// Mul multiplies two Q8_8 values using a 16x16->32 signed product.
func (a Q8_8) Mul(b Q8_8) Q8_8 {
	return Q8_8((int32(a) * int32(b)) >> Shift8)
}

// Div divides two Q8_8 values using 32-bit intermediate scaling.
func (a Q8_8) Div(b Q8_8) Q8_8 {
	if b == 0 {
		panic("fixed: Q8_8 division by zero")
	}
	return Q8_8((int32(a) << Shift8) / int32(b))
}
