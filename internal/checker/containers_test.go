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

package checker

import (
	"strings"
	"testing"
)

func TestCheckValidContainersAndMathFolding(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import (
	"math"

	"github.com/danicat/chibiten/fixed"
)

type Point struct {
	X int16
	Y int16
}

// Read-only ROM map literals (0 WRAM).
var roDense = map[int16]uint16{
	-2: 100,
	0:  200,
	3:  300,
}

var roSparse = map[int32]Point{
	10:   {X: 1, Y: 2},
	1000: {X: 3, Y: 4},
}

var roStrings = map[string]uint8{
	"hero":  1,
	"slime": 2,
}

// Compile-time math.Sin table via init() loop -> 0 WRAM (.rodata).
var sinLUT [64]int16

// Compile-time math in global fixed.FromFloat -> 0 WRAM (.rodata).
var diagSpeed = fixed.FromFloat(math.Sqrt(2.0) * math.Sin(math.Pi/4.0))

func init() {
	for i := 0; i < 64; i++ {
		angle := float64(i) * 2.0 * math.Pi / 64.0
		sinLUT[i] = int16(math.Round(math.Sin(angle) * 127.0))
	}
}

func useContainers(k int16) int32 {
	// Mutable map in .bss.
	scores := make(map[int16]int32, 8)
	scores[k] = 42
	v, ok := scores[k]
	if !ok {
		v = 0
	}
	delete(scores, k)

	sum := int32(len(scores))
	for mk, mv := range roDense {
		sum += int32(mk) + int32(mv)
	}
	for sk := range roStrings {
		sum += int32(len(sk))
	}
	pt := roSparse[1000]
	sum += int32(pt.X + pt.Y)

	// Fixed-capacity slice + append in .bss.
	buf := make([]int16, 2, 8)
	buf = append(buf, 10, 20)
	other := []int16{30, 40}
	buf = append(buf, other...)

	// Compile-time math cast inside function.
	scale := int16(math.Round(math.Cos(0.0) * 100.0))

	return sum + v + int32(buf[2]+scale) + int32(sinLUT[16]) + diagSpeed.Int()
}

func main() {
	_ = useContainers(5)
}
`,
	})

	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("expected valid containers + math folding program to pass, got:\n%v", err)
	}
	if res.HasErrors() {
		t.Fatalf("unexpected diagnostics: %v", res.Err())
	}

	// Verify RO maps and folded init() sinLUT consume 0 WRAM.
	for _, sym := range res.WRAMProfile.Symbols {
		if sym.Name == "roDense" || sym.Name == "roSparse" || sym.Name == "roStrings" || sym.Name == "sinLUT" || sym.Name == "diagSpeed" {
			t.Fatalf("expected RO symbol %s to consume 0 WRAM, got %+v", sym.Name, sym)
		}
	}

	// Verify make(map[int16]int32, 8): cap2 = nextPow2(8 + 2 + 1) = 16 -> 24 + 16*(1 + 2 + 4) = 136 bytes.
	// Verify make([]int16, 2, 8): 8 * 2 = 16 bytes.
	// Total StaticBSSBytes should be 136 + 16 = 152.
	if res.WRAMProfile.StaticBSSBytes != 152 {
		t.Fatalf("StaticBSSBytes = %d, want 152 (136 map + 16 slice)", res.WRAMProfile.StaticBSSBytes)
	}
}

func TestCheckContainerAndMathErrors(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import (
	"math"

	"github.com/danicat/chibiten/fixed"
)

type BadKey struct{ A int16 }

var (
	badKeyMap   map[BadKey]int16
	nestedMap   map[int16]map[int16]int16
	globalROMap = map[string]int16{"a": 1}
	dynSliceN   int32 = 4
)

func mutateParam(m map[int16]int16) {
	m[1] = 2
}

func main() {
	_ = badKeyMap
	_ = nestedMap

	m1 := make(map[int16]int16)
	m2 := make(map[int16]int16, 0)
	m3 := make(map[int16]int16, 5000)
	_, _, _ = m1, m2, m3

	localRO := map[int16]int16{1: 2}
	localRO[3] = 4
	delete(localRO, 1)
	mutateParam(localRO)
	globalROMap["b"] = 2

	var x int16 = 3
	badNonConstKey := map[int16]int16{x: 1}
	badNonConstVal := map[int16]int16{1: x}
	_, _ = badNonConstKey, badNonConstVal

	s1 := make([]byte, dynSliceN)
	s2 := make([]byte, 0)
	s3 := make([]byte, 70000)
	_, _, _ = s1, s2, s3

	// Runtime math / unsupported math / runtime float64.
	var rf float64 = 1.0
	_ = rf
	_ = int16(math.Sin(float64(x)))
	_ = int16(math.Log(2.0))
	_ = fixed.FromFloat(math.Sin(float64(x)))
}
`,
	})

	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected diagnostics for invalid containers and runtime math/float64")
	}
	if res == nil {
		t.Fatalf("expected checker diagnostics, got package load error: %v", err)
	}
	assertHasCode(t, res, CHB003, "map key type")
	assertHasCode(t, res, CHB003, "nested map")
	assertHasCode(t, res, CHB003, "requires a compile-time positive integer capacity")
	assertHasCode(t, res, CHB003, "between 1 and 4096")
	assertHasCode(t, res, CHB003, "cannot mutate entry in read-only map literal")
	assertHasCode(t, res, CHB003, "cannot delete entry from read-only map literal")
	assertHasCode(t, res, CHB003, "cannot pass read-only map literal")
	assertHasCode(t, res, CHB003, "read-only map literal keys must be compile-time constants")
	assertHasCode(t, res, CHB003, "read-only map literal values must be compile-time constants")
	assertHasCode(t, res, CHB003, "capacity must be a compile-time positive integer constant")
	assertHasCode(t, res, CHB003, "exceeds 64 KB limit")
	assertHasCode(t, res, CHB004, "float64")
	assertHasCode(t, res, CHB004, "unsupported math.Log")
	assertHasCode(t, res, CHB020, "fixed.FromFloat")
}

func TestCheckMapWRAMBudgetEnforcement(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

func main() {
	// cap2 = nextPow2(4096 + 1365 + 1) = 8192; 24 + 8192*(1+4+4) = 73752 > 64 KB!
	m := make(map[int32]int32, 4096)
	m[1] = 2
}
`,
	})

	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected CHB032 WRAM budget error for huge map")
	}
	if !strings.Contains(err.Error(), string(CHB032)) {
		t.Fatalf("expected CHB032 in error, got:\n%v", err)
	}
	assertHasCode(t, res, CHB032, "WRAM")
}
