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
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/ir"
)

// CHB060 reports a Sega 32X cache-coherency, uncached mailbox alignment, or RV=1 violation.
const CHB060 Code = "CHB060"

const (
	s32xSDRAMCachedStart   uint64 = 0x06000000
	s32xSDRAMCachedEnd     uint64 = 0x06040000
	s32xSDRAMUncachedStart uint64 = 0x26000000
	s32xSDRAMUncachedEnd   uint64 = 0x26040000
	s32xRegDREQCtrl        uint64 = 0x00A15106
	s32xCacheLineBytes     uint64 = 16
	s32xMaxFrameStateBytes uint32 = 16 * 1024
)

// Check32XFrameStateType verifies that t is a flat cross-CPU value type safe to
// share across Main-68K, Master SH-2, and Slave SH-2 in uncached 32X SDRAM
// (0x26xxxxxx), using SH-2 natural alignment (4-byte aligned 32-bit fields).
func Check32XFrameStateType(t types.Type, maxBytes uint32) (FrameLayout, error) {
	if t == nil {
		return FrameLayout{}, fmt.Errorf("checker: 32X FrameState type must not be nil")
	}
	if maxBytes == 0 {
		maxBytes = s32xMaxFrameStateBytes
	}
	var fields []FrameFieldLayout
	size, align, err := layout32XFrameType(t, "", 0, &fields)
	if err != nil {
		return FrameLayout{}, err
	}
	if size > maxBytes {
		return FrameLayout{}, fmt.Errorf(
			"checker: 32X FrameState %s is %d bytes on SH-2, exceeding %d-byte limit (+%d bytes over)",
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

func layout32XFrameType(t types.Type, path string, baseOffset uint32, fields *[]FrameFieldLayout) (uint32, uint32, error) {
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
			// SH-2 requires 4-byte alignment for 32-bit MOV.L accesses.
			return 4, 4, nil
		case types.String:
			return 0, 0, fmt.Errorf("checker: %s has forbidden type string (contains CPU-local pointer; use fixed [N]byte instead)", frameErrLocation(path))
		case types.Uintptr, types.UnsafePointer:
			return 0, 0, fmt.Errorf("checker: %s has forbidden pointer-sized type %s (addresses differ across CPUs)", frameErrLocation(path), ty.Name())
		case types.Float32, types.Float64, types.Complex64, types.Complex128:
			return 0, 0, fmt.Errorf("checker: %s has forbidden floating-point/complex type %s (SH-2 has no FPU)", frameErrLocation(path), ty.Name())
		case types.Int64, types.Uint64:
			return 0, 0, fmt.Errorf("checker: %s has forbidden 64-bit integer type %s (disallowed in Strict Hardware Go v1)", frameErrLocation(path), ty.Name())
		default:
			return 0, 0, fmt.Errorf("checker: %s has unsupported basic type %s", frameErrLocation(path), t.String())
		}

	case *types.Pointer:
		return 0, 0, fmt.Errorf("checker: %s has forbidden pointer type %s (cannot alias across cached SH-2 cores)", frameErrLocation(path), t.String())
	case *types.Slice:
		return 0, 0, fmt.Errorf("checker: %s has forbidden slice type %s (contains CPU-local pointer; use fixed [N]T + count instead)", frameErrLocation(path), t.String())
	case *types.Map:
		return 0, 0, fmt.Errorf("checker: %s has forbidden map type %s (contains CPU-local pointers)", frameErrLocation(path), t.String())
	case *types.Interface:
		return 0, 0, fmt.Errorf("checker: %s has forbidden interface type %s (not a flat cross-CPU value)", frameErrLocation(path), t.String())
	case *types.Signature:
		return 0, 0, fmt.Errorf("checker: %s has forbidden func type %s (code pointers differ across CPUs)", frameErrLocation(path), t.String())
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
		elemSize, elemAlign, err := layout32XFrameType(ty.Elem(), elemPath, baseOffset, fields)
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
		return uint32(uint64(n) * uint64(stride)), elemAlign, nil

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
			fSize, fAlign, err := layout32XFrameType(f.Type(), fPath, 0, nil)
			if err != nil {
				return 0, 0, err
			}
			if fAlign < 1 {
				fAlign = 1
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
				switch f.Type().Underlying().(type) {
				case *types.Struct, *types.Array:
					if _, _, err := layout32XFrameType(f.Type(), fPath, absOff, fields); err != nil {
						return 0, 0, err
					}
				}
			}
			offset += fSize
			if fAlign > maxAlign {
				maxAlign = fAlign
			}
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

func isS32XPkgPath(pkgPath string) bool {
	return pkgPath == "github.com/danicat/chibiten/s32x" || strings.HasSuffix(pkgPath, "/chibiten/s32x")
}

func isHW32XPkgPath(pkgPath string) bool {
	return pkgPath == "github.com/danicat/chibiten/hw/32x" ||
		strings.HasSuffix(pkgPath, "/chibiten/hw/32x") ||
		pkgPath == "github.com/danicat/chibiten/internal/hal/m32x" ||
		strings.HasSuffix(pkgPath, "/chibiten/internal/hal/m32x")
}

func resolveS32XRunIdent(pkg *packages.Package, call *ast.CallExpr) (*types.Func, *ast.Ident) {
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
	if !ok || fn == nil || fn.Pkg() == nil || !isS32XPkgPath(fn.Pkg().Path()) {
		return nil, nil
	}
	switch fn.Name() {
	case "Run", "RunMain", "RunMaster", "RunSlave", "NewHeadlessRunner":
		return fn, id
	default:
		return nil, nil
	}
}

// Find32XFrameStateType inspects loaded packages for calls to s32x.Run,
// s32x.RunMain, s32x.RunMaster, s32x.RunSlave, or s32x.NewHeadlessRunner and
// returns the instantiated FrameState type argument F and call site position.
func Find32XFrameStateType(pkgs []*packages.Package) (types.Type, token.Position, error) {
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
				fn, instIdent := resolveS32XRunIdent(pkg, call)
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
					scanErr = fmt.Errorf("checker: conflicting 32X FrameState types %s (%s) and %s (%s)",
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

func evalConstUint64(pkg *packages.Package, expr ast.Expr) (uint64, bool) {
	if pkg == nil || pkg.TypesInfo == nil || expr == nil {
		return 0, false
	}
	tv, ok := pkg.TypesInfo.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	v, exact := constant.Uint64Val(tv.Value)
	return v, exact
}

func (c *checkerState) checkS32XRunCall(pkg *packages.Package, caller *types.Func, call *ast.CallExpr, callee *types.Func) {
	if len(call.Args) != 2 || call.Ellipsis.IsValid() {
		c.addDiag(pkg.Fset, call.Pos(), CHB040, fmt.Sprintf("s32x.%s expects 2 arguments (cfg, app)", callee.Name()))
		return
	}
	_, instIdent := resolveS32XRunIdent(pkg, call)
	if instIdent != nil {
		if inst, ok := pkg.TypesInfo.Instances[instIdent]; ok && inst.TypeArgs != nil && inst.TypeArgs.Len() >= 1 {
			ft := inst.TypeArgs.At(0)
			if _, err := Check32XFrameStateType(ft, 0); err != nil {
				c.addDiag(pkg.Fset, call.Pos(), CHB060, err.Error())
			}
		}
	}
	appT := pkg.TypesInfo.TypeOf(call.Args[1])
	if appT == nil {
		return
	}
	if _, isIface := appT.Underlying().(*types.Interface); isIface {
		c.addDiag(pkg.Fset, call.Args[1].Pos(), CHB040, fmt.Sprintf("s32x.%s requires a concrete app implementation (got interface %s)", callee.Name(), appT.String()))
		return
	}
	if caller != nil {
		pos := pkg.Fset.Position(call.Pos())
		var methods []string
		switch callee.Name() {
		case "RunMain":
			methods = []string{"Init", "Update", "Draw"}
		case "RunMaster", "RunSlave":
			methods = []string{"Init", "Render"}
		}
		for _, mName := range methods {
			if obj, _, _ := types.LookupFieldOrMethod(appT, true, pkg.Types, mName); obj != nil {
				if fn, ok := obj.(*types.Func); ok {
					c.res.CallGraph[caller] = append(c.res.CallGraph[caller], callEdge{Callee: fn, Pos: pos})
				}
			}
		}
	}
}

// checkS32XCoherencyCall statically catches Sega 32X cache-coherency and RV=1 hazards:
//  1. Writing RV=1 (bit 0) to RegDREQCtrl (0xA15106), which stalls both SH-2 CPUs.
//  2. Passing a cached SDRAM address (0x06xxxxxx) or non-16-byte-aligned address
//     to NewSharedMailbox / ValidateUncachedMailbox.
//  3. Raw reg.Read*/Write* targeting cached SDRAM (0x06xxxxxx) instead of uncached 0x26xxxxxx.
func (c *checkerState) checkS32XCoherencyCall(pkg *packages.Package, call *ast.CallExpr, callee *types.Func) {
	if callee == nil || callee.Pkg() == nil {
		return
	}
	pkgPath := callee.Pkg().Path()

	if isRegPkg(pkgPath) {
		switch callee.Name() {
		case "Write8", "Write16", "Write32":
			if len(call.Args) >= 2 {
				if addr, ok := evalConstUint64(pkg, call.Args[0]); ok {
					if addr == s32xRegDREQCtrl {
						if val, okVal := evalConstUint64(pkg, call.Args[1]); okVal && (val&1) != 0 {
							c.addDiag(pkg.Fset, call.Pos(), CHB060,
								"setting RV=1 on RegDREQCtrl (0xA15106) stalls both SH-2 CPUs during gameplay; keep RV=0 and stream via DREQ FIFO")
						}
					}
					if addr >= s32xSDRAMCachedStart && addr < s32xSDRAMCachedEnd {
						c.addDiag(pkg.Fset, call.Pos(), CHB060,
							fmt.Sprintf("raw MMIO %s to cached SH-2 SDRAM 0x%08X risks cache incoherency; use uncached 0x%08X (0x26xxxxxx) for shared mailboxes",
								callee.Name(), addr, s32xSDRAMUncachedStart|(addr-s32xSDRAMCachedStart)))
					}
				}
			}
		case "Read8", "Read16", "Read32":
			if len(call.Args) >= 1 {
				if addr, ok := evalConstUint64(pkg, call.Args[0]); ok && addr >= s32xSDRAMCachedStart && addr < s32xSDRAMCachedEnd {
					c.addDiag(pkg.Fset, call.Pos(), CHB060,
						fmt.Sprintf("raw MMIO %s from cached SH-2 SDRAM 0x%08X risks reading stale cache lines; use uncached 0x%08X (0x26xxxxxx) or call dma.Invalidate",
							callee.Name(), addr, s32xSDRAMUncachedStart|(addr-s32xSDRAMCachedStart)))
				}
			}
		}
		return
	}

	if isHW32XPkgPath(pkgPath) && (callee.Name() == "NewSharedMailbox" || callee.Name() == "ValidateUncachedMailbox") {
		if len(call.Args) >= 1 {
			if addr, ok := evalConstUint64(pkg, call.Args[0]); ok {
				if addr < s32xSDRAMUncachedStart || addr >= s32xSDRAMUncachedEnd {
					c.addDiag(pkg.Fset, call.Pos(), CHB060,
						fmt.Sprintf("%s address 0x%08X must reside in uncached SH-2 SDRAM (0x26000000..0x2603FFFF)", callee.Name(), addr))
				} else if (addr & (s32xCacheLineBytes - 1)) != 0 {
					c.addDiag(pkg.Fset, call.Pos(), CHB060,
						fmt.Sprintf("%s address 0x%08X must be 16-byte cache-line aligned", callee.Name(), addr))
				}
			}
		}
	}
}
