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
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/ir"
)

func parseTypeForTest(t *testing.T, src, typeName string) types.Type {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "frame.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	conf := types.Config{Importer: importer.Default()}
	pkg, err := conf.Check("shared", fset, []*ast.File{file}, nil)
	if err != nil {
		t.Fatalf("typecheck: %v", err)
	}
	obj := pkg.Scope().Lookup(typeName)
	if obj == nil {
		t.Fatalf("type %q not found", typeName)
	}
	return obj.Type()
}

func TestCheckFrameStateType_ValidLayoutMatchesIR68k(t *testing.T) {
	const src = `package shared

type Fixed int32

type Vec2 struct {
	X int16
	Y int16
}

type Entity struct {
	Active bool
	Kind   uint8
	HP     uint8
	Pos    Vec2
}

type FrameState struct {
	Seq     uint16
	Flags   uint8
	OddArr  [3]uint8
	Score   uint32
	Speed   Fixed
	Player  Entity
	Enemies [4]Entity
	Tail    uint8
}
`
	ft := parseTypeForTest(t, src, "FrameState")
	layout, err := CheckFrameStateType(ft, 0)
	if err != nil {
		t.Fatalf("CheckFrameStateType unexpected error: %v", err)
	}

	// Build the identical struct in internal/ir for both ArchM68k and ArchSub68k.
	vecIR := ir.StructType("Vec2", []ir.Field{
		{Name: "X", Type: ir.I16Type},
		{Name: "Y", Type: ir.I16Type},
	})
	entityIR := ir.StructType("Entity", []ir.Field{
		{Name: "Active", Type: ir.BoolType},
		{Name: "Kind", Type: ir.U8Type},
		{Name: "HP", Type: ir.U8Type},
		{Name: "Pos", Type: vecIR},
	})
	frameMainIR := ir.StructType("FrameState", []ir.Field{
		{Name: "Seq", Type: ir.U16Type},
		{Name: "Flags", Type: ir.U8Type},
		{Name: "OddArr", Type: ir.ArrayType(ir.U8Type, 3)},
		{Name: "Score", Type: ir.U32Type},
		{Name: "Speed", Type: ir.I32Type},
		{Name: "Player", Type: entityIR},
		{Name: "Enemies", Type: ir.ArrayType(entityIR, 4)},
		{Name: "Tail", Type: ir.U8Type},
	})
	ir.LayoutType(ir.ArchM68k, frameMainIR)

	frameSubIR := ir.StructType("FrameState", frameMainIR.Fields)
	ir.LayoutType(ir.ArchSub68k, frameSubIR)

	if frameMainIR.Size != frameSubIR.Size || frameMainIR.Align != frameSubIR.Align {
		t.Fatalf("Main-68K (%d/%d) and Sub-68K (%d/%d) IR layouts diverged",
			frameMainIR.Size, frameMainIR.Align, frameSubIR.Size, frameSubIR.Align)
	}
	if layout.Size != frameMainIR.Size {
		t.Fatalf("FrameLayout.Size = %d, want %d (matching IR 68K)", layout.Size, frameMainIR.Size)
	}
	if layout.Align != frameMainIR.Align {
		t.Fatalf("FrameLayout.Align = %d, want %d", layout.Align, frameMainIR.Align)
	}

	// Verify exact top-level field offsets match IR 68K bit-for-bit.
	byPath := make(map[string]FrameFieldLayout, len(layout.Fields))
	for _, f := range layout.Fields {
		byPath[f.Path] = f
	}
	for _, irf := range frameMainIR.Fields {
		got, ok := byPath[irf.Name]
		if !ok {
			t.Fatalf("missing field %q in FrameLayout", irf.Name)
		}
		if got.Offset != irf.Offset || got.Size != irf.Type.Size {
			t.Errorf("field %s: got offset=%d size=%d, want offset=%d size=%d",
				irf.Name, got.Offset, got.Size, irf.Offset, irf.Type.Size)
		}
	}

	// Check specific nested field absolute offsets:
	// Seq(0..1), Flags(2), pad(3), OddArr(4..6), pad(7), Score(8..11), Speed(12..15),
	// Player(16..23): Active(16), Kind(17), HP(18), pad(19), Pos(20..23): X(20), Y(22).
	if got := byPath["OddArr"].Offset; got != 4 {
		t.Errorf("OddArr offset = %d, want 4 (even-aligned multi-byte array)", got)
	}
	if got := byPath["Player.Pos.Y"].Offset; got != 22 {
		t.Errorf("Player.Pos.Y offset = %d, want 22", got)
	}
}

func TestCheckFrameStateType_RejectsForbiddenTypes(t *testing.T) {
	cases := []struct {
		name    string
		field   string
		imports string
		want    string
	}{
		{name: "pointer", field: "P *int16", want: "pointer"},
		{name: "slice", field: "S []uint8", want: "slice"},
		{name: "map", field: "M map[uint8]uint8", want: "map"},
		{name: "string", field: "Name string", want: "string"},
		{name: "empty_interface", field: "Any any", want: "interface"},
		{name: "interface", field: "Err error", want: "interface"},
		{name: "func", field: "CB func()", want: "func"},
		{name: "chan", field: "Ch chan uint8", want: "channel"},
		{name: "uintptr", field: "Addr uintptr", want: "uintptr"},
		{name: "unsafe_pointer", field: "Raw unsafe.Pointer", imports: `import "unsafe"`, want: "Pointer"},
		{name: "float32", field: "F float32", want: "floating-point"},
		{name: "float64", field: "F float64", want: "floating-point"},
		{name: "complex64", field: "C complex64", want: "floating-point"},
		{name: "int64", field: "Big int64", want: "64-bit"},
		{name: "uint64", field: "Big uint64", want: "64-bit"},
		{name: "array_of_strings", field: "Labels [4]string", want: "Labels[0]"},
		{name: "nested_pointer", field: "Inner struct { Ptr *uint16 }", want: "Inner.Ptr"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := "package shared\n" + tc.imports + "\ntype Frame struct {\n\t" + tc.field + "\n}\n"
			ft := parseTypeForTest(t, src, "Frame")
			if _, err := CheckFrameStateType(ft, 0); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			} else if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.want)
			}
		})
	}
}

func TestCheckFrameStateType_BudgetAndEdgeCases(t *testing.T) {
	if _, err := CheckFrameStateType(nil, 0); err == nil {
		t.Fatal("expected error for nil type")
	}

	// Unresolved type parameter must fail fast.
	tp := types.NewTypeParam(types.NewTypeName(token.NoPos, nil, "F", nil), nil)
	if _, err := CheckFrameStateType(tp, 0); err == nil {
		t.Fatal("expected error for unresolved TypeParam")
	}

	// Exact 16 KB default limit passes; 16 KB + 2 bytes fails.
	exactSrc := "package shared\ntype Exact struct { Buf [16384]uint8 }\n"
	exactType := parseTypeForTest(t, exactSrc, "Exact")
	layout, err := CheckFrameStateType(exactType, 0)
	if err != nil {
		t.Fatalf("exact 16 KB FrameState failed: %v", err)
	}
	if layout.Size != DefaultMaxFrameStateBytes {
		t.Fatalf("size = %d, want %d", layout.Size, DefaultMaxFrameStateBytes)
	}

	overSrc := "package shared\ntype Over struct { Buf [16384]uint8; Extra uint16 }\n"
	overType := parseTypeForTest(t, overSrc, "Over")
	if _, err := CheckFrameStateType(overType, 0); err == nil {
		t.Fatal("expected error for 16386-byte FrameState exceeding 16384-byte default")
	} else if !strings.Contains(err.Error(), "+2 bytes over") {
		t.Fatalf("unexpected budget diagnostic: %v", err)
	}

	// Custom smaller budget enforced.
	if _, err := CheckFrameStateType(exactType, 4096); err == nil {
		t.Fatal("expected error for 16384-byte FrameState with 4096-byte cap")
	}
}

func TestCheckFrameStateType_ArrayStructPrototypeAndCanonicalTypes(t *testing.T) {
	const mainSrc = `package shared
type Fixed int32
type Entity struct {
	HP uint8
	X  int16
}
type FrameState struct {
	Speed   Fixed
	Enemies [4]Entity
}
`
	const subDivergentElemSrc = `package shared
type Fixed int32
type Entity struct {
	HP int8
	X  int16
}
type FrameState struct {
	Speed   Fixed
	Enemies [4]Entity
}
`
	const subDivergentNamedSrc = `package shared
type Fixed uint32
type Entity struct {
	HP uint8
	X  int16
}
type FrameState struct {
	Speed   Fixed
	Enemies [4]Entity
}
`
	mainL, err := CheckFrameStateType(parseTypeForTest(t, mainSrc, "FrameState"), 0)
	if err != nil {
		t.Fatalf("main CheckFrameStateType: %v", err)
	}
	subElemL, err := CheckFrameStateType(parseTypeForTest(t, subDivergentElemSrc, "FrameState"), 0)
	if err != nil {
		t.Fatalf("subElem CheckFrameStateType: %v", err)
	}
	subNamedL, err := CheckFrameStateType(parseTypeForTest(t, subDivergentNamedSrc, "FrameState"), 0)
	if err != nil {
		t.Fatalf("subNamed CheckFrameStateType: %v", err)
	}

	byPath := func(l FrameLayout) map[string]FrameFieldLayout {
		m := make(map[string]FrameFieldLayout, len(l.Fields))
		for _, f := range l.Fields {
			m[f.Path] = f
		}
		return m
	}
	mainFields := byPath(mainL)
	subElemFields := byPath(subElemL)
	subNamedFields := byPath(subNamedL)

	if mainFields["Enemies[0].HP"].Type != "uint8" || subElemFields["Enemies[0].HP"].Type != "int8" {
		t.Fatalf("expected prototype [0] element field types uint8 vs int8, got %q vs %q",
			mainFields["Enemies[0].HP"].Type, subElemFields["Enemies[0].HP"].Type)
	}
	if mainFields["Speed"].Type != "int32" || subNamedFields["Speed"].Type != "uint32" {
		t.Fatalf("expected canonical underlying types int32 vs uint32, got %q vs %q",
			mainFields["Speed"].Type, subNamedFields["Speed"].Type)
	}

	if !isSegaCDPkgPath("github.com/danicat/chibiten/segacd") {
		t.Fatal("expected github.com/danicat/chibiten/segacd to match isSegaCDPkgPath")
	}
	if isSegaCDPkgPath("example.com/other/segacd") {
		t.Fatal("expected example.com/other/segacd to be rejected by isSegaCDPkgPath")
	}
}
