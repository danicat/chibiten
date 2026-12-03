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

// Package cmml implements the Chibiten Music Macro Language (.cmml) lexer,
// recursive-descent parser, 64-bit rational bar-timing validator, and .csb compiler.
package cmml

import (
	"fmt"
	"strconv"
	"strings"
)

// Rat is an exact 64-bit rational number (in beats; 1/1 = quarter note in 4/4).
type Rat struct {
	Num int64
	Den int64
}

func gcd64(a, b int64) int64 {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	if a == 0 {
		return 1
	}
	return a
}

// NewRat constructs a normalized Rat with positive denominator.
func NewRat(num, den int64) Rat {
	if den == 0 {
		panic("cmml: zero rational denominator")
	}
	if den < 0 {
		num = -num
		den = -den
	}
	if num == 0 {
		return Rat{Num: 0, Den: 1}
	}
	g := gcd64(num, den)
	return Rat{Num: num / g, Den: den / g}
}

// Add returns a + b.
func (a Rat) Add(b Rat) Rat {
	if a.Den == 0 {
		return b
	}
	if b.Den == 0 {
		return a
	}
	return NewRat(a.Num*b.Den+b.Num*a.Den, a.Den*b.Den)
}

// Sub returns a - b.
func (a Rat) Sub(b Rat) Rat {
	return a.Add(Rat{Num: -b.Num, Den: b.Den})
}

// Mul returns a * b.
func (a Rat) Mul(b Rat) Rat {
	if a.Den == 0 || b.Den == 0 {
		return Rat{Num: 0, Den: 1}
	}
	return NewRat(a.Num*b.Num, a.Den*b.Den)
}

// Eq reports whether a == b.
func (a Rat) Eq(b Rat) bool {
	na := NewRat(a.Num, maxDen(a.Den))
	nb := NewRat(b.Num, maxDen(b.Den))
	return na.Num == nb.Num && na.Den == nb.Den
}

// IsZero reports whether a == 0.
func (a Rat) IsZero() bool {
	return a.Num == 0
}

// Float64 converts a to float64.
func (a Rat) Float64() float64 {
	if a.Den == 0 {
		return 0
	}
	return float64(a.Num) / float64(a.Den)
}

// String renders a cleanly (e.g., "4", "3/2", "1/3").
func (a Rat) String() string {
	n := NewRat(a.Num, maxDen(a.Den))
	if n.Den == 1 {
		return strconv.FormatInt(n.Num, 10)
	}
	return fmt.Sprintf("%d/%d", n.Num, n.Den)
}

func maxDen(d int64) int64 {
	if d == 0 {
		return 1
	}
	return d
}

// DurationSpec represents a musical duration (exact rational beats) OR wall-clock milliseconds (for SFX).
type DurationSpec struct {
	Beats  Rat     // exact beats (quarter note = 1/1)
	Millis float64 // > 0 when authored in ms / s
	Ticks  int     // > 0 when authored as raw ticks (e.g., 3t in @delay)
}

// IsZero reports whether no duration was specified.
func (d DurationSpec) IsZero() bool {
	return d.Beats.IsZero() && d.Millis <= 0 && d.Ticks <= 0
}

// ParseDurationExpr parses chained ties like "1~1", "2.~8t", "16", "4.", "8t", "3/8", "140ms", "0.4s".
func ParseDurationExpr(s string) (DurationSpec, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return DurationSpec{}, fmt.Errorf("empty duration")
	}
	// Check wall-clock durations first (ms / s).
	if strings.HasSuffix(s, "ms") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "ms"), 64)
		if err != nil || v <= 0 {
			return DurationSpec{}, fmt.Errorf("invalid millisecond duration %q", s)
		}
		return DurationSpec{Millis: v}, nil
	}
	if strings.HasSuffix(s, "s") && !strings.HasSuffix(s, "ms") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "s"), 64)
		if err != nil || v <= 0 {
			return DurationSpec{}, fmt.Errorf("invalid second duration %q", s)
		}
		return DurationSpec{Millis: v * 1000.0}, nil
	}

	parts := strings.Split(s, "~")
	total := Rat{Num: 0, Den: 1}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return DurationSpec{}, fmt.Errorf("empty tie segment in duration %q", s)
		}
		atom, err := parseBeatAtom(part)
		if err != nil {
			return DurationSpec{}, err
		}
		total = total.Add(atom)
	}
	return DurationSpec{Beats: total}, nil
}

func parseBeatAtom(atom string) (Rat, error) {
	// Explicit rational fraction in beats, e.g. "3/8" -> 3/8 beats.
	if slash := strings.IndexByte(atom, '/'); slash >= 0 {
		num, err1 := strconv.ParseInt(atom[:slash], 10, 64)
		den, err2 := strconv.ParseInt(atom[slash+1:], 10, 64)
		if err1 != nil || err2 != nil || num <= 0 || den <= 0 {
			return Rat{}, fmt.Errorf("invalid rational duration %q", atom)
		}
		return NewRat(num, den), nil
	}

	dotted := false
	triplet := false
	raw := atom
	if strings.HasSuffix(raw, ".") {
		dotted = true
		raw = strings.TrimSuffix(raw, ".")
	} else if strings.HasSuffix(raw, "t") {
		triplet = true
		raw = strings.TrimSuffix(raw, "t")
	}
	div, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || div <= 0 {
		return Rat{}, fmt.Errorf("invalid note duration %q", atom)
	}
	// Standard notation: whole note (:1) = 4 beats, quarter (:4) = 1 beat, eighth (:8) = 1/2 beat.
	r := NewRat(4, div)
	if dotted {
		r = r.Mul(NewRat(3, 2))
	}
	if triplet {
		r = r.Mul(NewRat(2, 3))
	}
	return r, nil
}
