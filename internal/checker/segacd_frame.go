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
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"math"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/ir"
)

// DefaultMaxFrameStateBytes is the default upper bound for a Sega CD Dual-CPU
// shared FrameState struct (16 KB per 1M Word RAM bank).
const DefaultMaxFrameStateBytes uint32 = 16 * 1024

// FrameFieldLayout describes the deterministic 68000 memory layout of one field
// inside a validated Sega CD Dual-CPU FrameState type.
type FrameFieldLayout struct {
	Path   string // Field path (e.g. "PlayerX" or "Camera.ScrollX")
	Type   string // Go type string
	Offset uint32 // Exact 68000 byte offset from start of FrameState
	Size   uint32 // Exact 68000 byte size
	Align  uint32 // Exact 68000 byte alignment (1 or 2)
}

// FrameLayout describes the exact deterministic 68000 binary layout of a Sega CD
// Dual-CPU FrameState shared between Main-68K and Sub-68K in Word RAM.
type FrameLayout struct {
	TypeName string
	Size     uint32 // Total 68000 byte size (identical on Main-68K and Sub-68K)
	Align    uint32 // Required 68000 alignment (1 or 2)
	Fields   []FrameFieldLayout
}

// CheckFrameStateType verifies that t is a flat value type safe to share across
// Main-68K and Sub-68K in Sega CD Word RAM and computes its exact 68000 byte
// size and field offsets.
//
// Rejected types include pointers, slices, maps, strings, interfaces, funcs,
// channels, uintptr/unsafe.Pointer, floats/complex, int64/uint64, and unresolved
// type parameters. When maxBytes == 0, DefaultMaxFrameStateBytes (16 KB) is used.
func CheckFrameStateType(t types.Type, maxBytes uint32) (FrameLayout, error) {
	if t == nil {
		return FrameLayout{}, fmt.Errorf("checker: FrameState type must not be nil")
	}
	if maxBytes == 0 {
		maxBytes = DefaultMaxFrameStateBytes
	}

	var fields []FrameFieldLayout
	size, align, err := layoutFrameType(t, "", 0, &fields, false)
	if err != nil {
		return FrameLayout{}, err
	}
	if size > maxBytes {
		return FrameLayout{}, fmt.Errorf(
			"checker: FrameState %s is %d bytes on 68000, exceeding %d-byte limit (+%d bytes over)",
			t.String(), size, maxBytes, size-maxBytes,
		)
	}

	return FrameLayout{
		TypeName: t.String(),
		Size:     size,
		Align:    align,
		Fields:   fields,
	}, nil
}

func frameFieldPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	if name == "" {
		return prefix
	}
	return prefix + "." + name
}

func frameErrLocation(path string) string {
	if path == "" {
		return "FrameState"
	}
	return "FrameState." + path
}

// layoutFrameType mirrors internal/ir.LayoutType for ArchM68k / ArchSub68k
// (sh2Align=false) and ArchSH2Master / ArchSH2Slave (sh2Align=true) while
// enforcing flat cross-CPU value-type rules.
func layoutFrameType(t types.Type, path string, baseOffset uint32, fields *[]FrameFieldLayout, sh2Align bool) (uint32, uint32, error) {
	if t == nil {
		return 0, 0, fmt.Errorf("checker: %s has nil type", frameErrLocation(path))
	}
	if _, isParam := t.(*types.TypeParam); isParam {
		return 0, 0, fmt.Errorf("checker: %s has unresolved generic type parameter %s", frameErrLocation(path), t.String())
	}

	switch ty := t.Underlying().(type) {
	case *types.Basic:
		switch ty.Kind() {
		case types.Bool, types.Int8, types.Uint8:
			return 1, 1, nil
		case types.Int16, types.Uint16:
			return 2, 2, nil
		case types.Int, types.Uint, types.Int32, types.Uint32:
			if sh2Align {
				// SH-2 requires 4-byte alignment for 32-bit MOV.L accesses.
				return 4, 4, nil
			}
			// On 68000 (ArchM68k / ArchSub68k), int/uint/int32/uint32 are 4 bytes with 2-byte alignment.
			return 4, 2, nil
		case types.String:
			return 0, 0, fmt.Errorf("checker: %s has forbidden type string (contains CPU-local pointer; use fixed [N]byte instead)", frameErrLocation(path))
		case types.Uintptr, types.UnsafePointer:
			return 0, 0, fmt.Errorf("checker: %s has forbidden pointer-sized type %s (addresses differ between Main-68K and Sub-68K)", frameErrLocation(path), ty.Name())
		case types.Float32, types.Float64, types.Complex64, types.Complex128:
			return 0, 0, fmt.Errorf("checker: %s has forbidden floating-point/complex type %s (68000 has no FPU)", frameErrLocation(path), ty.Name())
		case types.Int64, types.Uint64:
			return 0, 0, fmt.Errorf("checker: %s has forbidden 64-bit integer type %s (disallowed in Strict Hardware Go v1)", frameErrLocation(path), ty.Name())
		default:
			return 0, 0, fmt.Errorf("checker: %s has unsupported basic type %s", frameErrLocation(path), t.String())
		}

	case *types.Pointer:
		return 0, 0, fmt.Errorf("checker: %s has forbidden pointer type %s (addresses differ between Main-68K and Sub-68K)", frameErrLocation(path), t.String())
	case *types.Slice:
		return 0, 0, fmt.Errorf("checker: %s has forbidden slice type %s (contains CPU-local pointer; use fixed [N]T + count instead)", frameErrLocation(path), t.String())
	case *types.Map:
		return 0, 0, fmt.Errorf("checker: %s has forbidden map type %s (contains CPU-local pointers)", frameErrLocation(path), t.String())
	case *types.Interface:
		return 0, 0, fmt.Errorf("checker: %s has forbidden interface type %s (not a flat cross-CPU value)", frameErrLocation(path), t.String())
	case *types.Signature:
		return 0, 0, fmt.Errorf("checker: %s has forbidden func type %s (code pointers differ between Main-68K and Sub-68K)", frameErrLocation(path), t.String())
	case *types.Chan:
		return 0, 0, fmt.Errorf("checker: %s has forbidden channel type %s", frameErrLocation(path), t.String())

	case *types.Array:
		n := ty.Len()
		if n < 0 {
			return 0, 0, fmt.Errorf("checker: %s has negative array length %d", frameErrLocation(path), n)
		}
		elemPath := path + "[0]"
		if path == "" {
			elemPath = "[0]"
		}
		// Validate element type recursively and record prototype [0] element fields
		// (without exploding Fields for every element) so divergent element structs
		// across Main/Sub build tags are caught by compareFrameLayouts.
		elemSize, elemAlign, err := layoutFrameType(ty.Elem(), elemPath, baseOffset, fields, sh2Align)
		if err != nil {
			return 0, 0, err
		}
		if elemAlign < 1 {
			elemAlign = 1
		}
		stride := ir.AlignUp(elemSize, elemAlign)
		if stride > 0 && uint64(n) > uint64(math.MaxUint32)/uint64(stride) {
			return 0, 0, fmt.Errorf("checker: %s array size overflows uint32", frameErrLocation(path))
		}
		total := uint32(uint64(n) * uint64(stride))
		return total, elemAlign, nil

	case *types.Struct:
		var offset uint32
		maxAlign := uint32(1)
		for i := 0; i < ty.NumFields(); i++ {
			f := ty.Field(i)
			fName := f.Name()
			if fName == "" {
				fName = fmt.Sprintf("_%d", i)
			}
			fPath := frameFieldPath(path, fName)

			// Compute field size and alignment first (exact match to ir.LayoutType).
			fSize, fAlign, err := layoutFrameType(f.Type(), fPath, 0, nil, sh2Align)
			if err != nil {
				return 0, 0, err
			}
			if fAlign < 1 {
				fAlign = 1
			}
			// On 68000, enforce even 2-byte alignment on any multi-byte field
			// to match ir.LayoutType and prevent 68000 Address Error exceptions.
			if !sh2Align && fSize >= 2 && fAlign < 2 {
				fAlign = 2
			}
			alignedOff := ir.AlignUp(offset, fAlign)
			if alignedOff < offset || alignedOff > math.MaxUint32-fSize {
				return 0, 0, fmt.Errorf("checker: %s struct offset overflows uint32", frameErrLocation(fPath))
			}
			offset = alignedOff
			absOff := baseOffset + offset
			if fields != nil {
				*fields = append(*fields, FrameFieldLayout{
					Path:   fPath,
					Type:   canonicalFrameType(f.Type()),
					Offset: absOff,
					Size:   fSize,
					Align:  fAlign,
				})
				// Also record nested struct fields and prototype [0] array-element
				// struct fields with their exact absolute offsets.
				switch f.Type().Underlying().(type) {
				case *types.Struct, *types.Array:
					if _, _, err := layoutFrameType(f.Type(), fPath, absOff, fields, sh2Align); err != nil {
						return 0, 0, err
					}
				}
			}
			offset += fSize
			if fAlign > maxAlign {
				maxAlign = fAlign
			}
		}
		if !sh2Align && offset >= 2 && maxAlign < 2 {
			maxAlign = 2
		}
		finalSize := ir.AlignUp(offset, maxAlign)
		if finalSize < offset {
			return 0, 0, fmt.Errorf("checker: %s struct size overflows uint32", frameErrLocation(path))
		}
		return finalSize, maxAlign, nil

	default:
		return 0, 0, fmt.Errorf("checker: %s has unsupported type %s", frameErrLocation(path), t.String())
	}
}

// FindSegaCDFrameStateType inspects loaded packages for calls to segacd.RunMain,
// segacd.RunSub, segacd.Run, or segacd.NewHeadlessRunner and returns the
// instantiated FrameState type argument F and call site position.
//
// Returns (nil, zero, nil) if no dual-CPU entry call is present. Returns an error
// if the same package graph instantiates conflicting FrameState types.
func FindSegaCDFrameStateType(pkgs []*packages.Package) (types.Type, token.Position, error) {
	var found types.Type
	var foundPos token.Position

	for _, pkg := range pkgs {
		if pkg == nil || pkg.TypesInfo == nil || pkg.Fset == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			var scanErr error
			ast.Inspect(file, func(n ast.Node) bool {
				if scanErr != nil {
					return false
				}
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				fn, instIdent := resolveSegaCDRunIdent(pkg, call)
				if fn == nil || instIdent == nil {
					return true
				}
				inst, ok := pkg.TypesInfo.Instances[instIdent]
				if !ok || inst.TypeArgs == nil || inst.TypeArgs.Len() < 1 {
					return true
				}
				ft := inst.TypeArgs.At(0)
				pos := pkg.Fset.Position(call.Pos())
				if found == nil {
					found = ft
					foundPos = pos
					return true
				}
				if !types.Identical(found, ft) {
					scanErr = fmt.Errorf("checker: conflicting Sega CD FrameState types %s (%s) and %s (%s)",
						found.String(), foundPos, ft.String(), pos)
					return false
				}
				return true
			})
			if scanErr != nil {
				return nil, token.Position{}, scanErr
			}
		}
	}
	return found, foundPos, nil
}

func canonicalFrameType(t types.Type) string {
	if t == nil {
		return ""
	}
	switch ty := t.Underlying().(type) {
	case *types.Basic:
		if k := ty.Kind(); k >= 0 && int(k) < len(types.Typ) && types.Typ[k] != nil {
			return types.Typ[k].Name()
		}
		return ty.String()
	case *types.Array:
		return fmt.Sprintf("[%d]%s", ty.Len(), canonicalFrameType(ty.Elem()))
	default:
		return t.String()
	}
}

func isSegaCDPkgPath(pkgPath string) bool {
	return pkgPath == "github.com/danicat/chibiten/segacd" || strings.HasSuffix(pkgPath, "/chibiten/segacd")
}

func resolveSegaCDRunIdent(pkg *packages.Package, call *ast.CallExpr) (*types.Func, *ast.Ident) {
	if pkg == nil || pkg.TypesInfo == nil || call == nil {
		return nil, nil
	}
	fun := unwrapParen(call.Fun)
	switch ex := fun.(type) {
	case *ast.IndexExpr:
		fun = unwrapParen(ex.X)
	case *ast.IndexListExpr:
		fun = unwrapParen(ex.X)
	}
	var id *ast.Ident
	switch ex := fun.(type) {
	case *ast.Ident:
		id = ex
	case *ast.SelectorExpr:
		if pkg.TypesInfo.Selections[ex] == nil {
			id = ex.Sel
		}
	}
	if id == nil {
		return nil, nil
	}
	fn, ok := pkg.TypesInfo.Uses[id].(*types.Func)
	if !ok || fn == nil || fn.Pkg() == nil || !isSegaCDPkgPath(fn.Pkg().Path()) {
		return nil, nil
	}
	switch fn.Name() {
	case "Run", "RunMain", "RunSub", "NewHeadlessRunner":
		return fn, id
	default:
		return nil, nil
	}
}
