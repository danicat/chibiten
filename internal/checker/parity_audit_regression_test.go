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
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Regression test for P1-C9: reject runtime string(intVal) and []rune(str) under CHB007.
func TestCHB007RejectsIntToStringAndStringToRunes(t *testing.T) {
	root := repoRoot(t)

	badCases := []struct {
		name string
		src  string
		sub  string
	}{
		{
			name: "runtime_int_to_string",
			src: `package main
func f(x int) string { return string(x) }
func main() { _ = f(65) }
`,
			sub: "integer-to-string",
		},
		{
			name: "runtime_rune_to_string",
			src: `package main
func f(r rune) string { return string(r) }
func main() { _ = f('A') }
`,
			sub: "integer-to-string",
		},
		{
			name: "runtime_string_to_runes",
			src: `package main
func f(s string) int { r := []rune(s); return len(r) }
func main() { _ = f("hi") }
`,
			sub: "string-to-[]rune",
		},
		{
			name: "const_string_to_runes",
			src: `package main
func f() int { r := []rune("hi"); return len(r) }
func main() { _ = f() }
`,
			sub: "string-to-[]rune",
		},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeTempModule(t, root, map[string]string{"main.go": tc.src})
			res, _ := LoadAndCheck(Config{Dir: dir}, ".")
			if res == nil {
				t.Fatalf("LoadAndCheck returned nil result")
			}
			assertHasCode(t, res, CHB007, tc.sub)
		})
	}

	// Compile-time constant string(65) and []byte("hi") must still pass!
	goodDir := writeTempModule(t, root, map[string]string{
		"main.go": `package main
const ch = string(65)
func main() {
	b := []byte("hi")
	_ = len(ch) + len(b)
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: goodDir}, ".")
	if err != nil {
		t.Fatalf("LoadAndCheck error: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("expected constant string(65) and []byte(\"hi\") to pass, got:\n%v", res.Err())
	}
}

// Regression test for P1-C13: tightened CHB030 escape analysis (&T{}, []T{}, bare return, struct-field taint)
// with zero false positives on safe non-escaping uses.
func TestCHB030TightenedEscapeAnalysis(t *testing.T) {
	root := repoRoot(t)

	badCases := []struct {
		name string
		src  string
	}{
		{
			name: "return_addr_composite_lit",
			src: `package main
type T struct { X int }
func f() *T { return &T{X: 1} }
func main() { _ = f() }
`,
		},
		{
			name: "global_assign_addr_composite_lit",
			src: `package main
type T struct { X int }
var gp *T
func main() { gp = &T{X: 1} }
`,
		},
		{
			name: "return_slice_lit",
			src: `package main
func f() []int { return []int{1, 2, 3} }
func main() { _ = f() }
`,
		},
		{
			name: "global_assign_slice_lit",
			src: `package main
var gs []int
func main() { gs = []int{1, 2} }
`,
		},
		{
			name: "bare_return_named_result_param",
			src: `package main
func f() (p *int) {
	x := 42
	p = &x
	return
}
func main() { _ = f() }
`,
		},
		{
			name: "struct_field_taint_return",
			src: `package main
type Box struct { P *int; Val int }
func f() Box {
	x := 7
	var s Box
	s.P = &x
	return s
}
func main() { _ = f() }
`,
		},
		{
			name: "struct_field_taint_global_assign",
			src: `package main
type Box struct { P *int }
var gb Box
func f() {
	x := 7
	var s Box
	s.P = &x
	gb = s
}
func main() { f() }
`,
		},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeTempModule(t, root, map[string]string{"main.go": tc.src})
			res, _ := LoadAndCheck(Config{Dir: dir}, ".")
			if res == nil {
				t.Fatalf("LoadAndCheck returned nil result")
			}
			assertHasCode(t, res, CHB030, "")
		})
	}

	// Safe non-escaping patterns must produce ZERO CHB030 diagnostics.
	safeSrc := `package main

type Box struct {
	P   *int
	Val int
}

var gVal int

func usePtr(p *Box) int { return p.Val }

func safe() int {
	x := 10
	var s Box
	s.P = &x
	s.Val = *s.P + 5
	// Returning a scalar field of a tainted local struct does NOT escape &x.
	return s.Val
}

func safeLocalComposite() int {
	s := []int{1, 2, 3}
	return usePtr(&Box{Val: s[1]})
}

func main() {
	gVal = safe() + safeLocalComposite()
}
`
	safeDir := writeTempModule(t, root, map[string]string{"main.go": safeSrc})
	res, err := LoadAndCheck(Config{Dir: safeDir}, ".")
	if err != nil {
		t.Fatalf("LoadAndCheck safe error: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("expected safe patterns to pass without CHB030 false positives, got:\n%v", res.Err())
	}
}

// Regression test for P2-C15: non-directive //go:embed bytes must not be double-counted in totalROM
// when DirectiveBake != nil.
func TestHWProfileNoDoubleCountNonDirectiveEmbed(t *testing.T) {
	root := repoRoot(t)

	// Create a tiny valid 8x8 PNG for //chibiten:sprite plus a 3 MB non-directive //go:embed blob.
	// If double-counted (3 MB * 2 = 6 MB > 4 MB standard limit), SSF2Enabled would wrongly flip to true!
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}

	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import _ "embed"

//chibiten:sprite
//go:embed hero.png
var heroPNG []byte

//go:embed blob.bin
var extraBlob []byte

var sink int

func main() {
	sink = len(heroPNG) + len(extraBlob)
}
`,
	})
	if err := os.WriteFile(filepath.Join(dir, "hero.png"), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	// 3 MB non-directive embed: single-counted totalROM (~3 MB) fits under 4 MB standard ROM;
	// double-counted (~6 MB) would falsely trigger SSF2Enabled = true!
	const threeMB = 3 * 1024 * 1024
	if err := os.WriteFile(filepath.Join(dir, "blob.bin"), make([]byte, threeMB), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndCheck error: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("expected check OK, got:\n%v", res.Err())
	}
	if res.DirectiveBake == nil {
		t.Fatalf("expected DirectiveBake != nil")
	}
	if res.HWProfile.ROM.SSF2Enabled {
		t.Fatalf("non-directive //go:embed was double-counted in totalROM: SSF2Enabled=true (AssetROM=%d, EstRodata=%d)",
			res.HWProfile.ROM.AssetROMBytes, res.HWProfile.ROM.EstRodataBytes)
	}
}

func TestParityAudit_FuncLitEscapeAndStringAddAssign(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

var sink *int
var sSink string

func badEscape() {
	fn := func() *int {
		local := 42
		return &local
	}
	sink = fn()
}

func badConcat(a, b string) {
	a += b
	sSink = a
}

func main() {
	badEscape()
	badConcat("hi", "!")
}
`,
	})

	res, _ := LoadAndCheck(Config{Dir: dir}, ".")
	if res == nil {
		t.Fatalf("LoadAndCheck returned nil result")
	}
	var sawEscape, sawConcat bool
	for _, d := range res.Diagnostics {
		if d.Code == CHB030 {
			sawEscape = true
		}
		if d.Code == CHB007 {
			sawConcat = true
		}
	}
	if !sawEscape {
		t.Fatalf("expected CHB030 escape diagnostic for FuncLit returning &local, got: %v", res.Diagnostics)
	}
	if !sawConcat {
		t.Fatalf("expected CHB007 diagnostic for runtime string +=, got: %v", res.Diagnostics)
	}
}
