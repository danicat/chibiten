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
	"math/bits"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/ir"
)

const (
	maxMapCapacity     = 4096
	maxInitLoopIters   = 16384
	maxSliceCapBytes   = 65536
	mapDescHeaderBytes = 24
)

type containerAlloc struct {
	pkg     *packages.Package
	initVar *types.Var
	node    ast.Node
	name    string
	bytes   uint32
	pos     token.Position
}

// isValidMapKeyType reports whether t is a supported map key type
// (bool, integer up to 32-bit, string, or a named/alias type with such underlying type).
func isValidMapKeyType(t types.Type) bool {
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	if !ok {
		return false
	}
	switch b.Kind() {
	case types.Bool,
		types.Int, types.Int8, types.Int16, types.Int32,
		types.Uint, types.Uint8, types.Uint16, types.Uint32,
		types.String:
		return true
	default:
		return false
	}
}

// containsMapType reports whether t is a map or recursively contains a map type.
func containsMapType(t types.Type) bool {
	if t == nil {
		return false
	}
	visited := make(map[types.Type]bool)
	var walk func(types.Type) bool
	walk = func(cur types.Type) bool {
		if cur == nil || visited[cur] {
			return false
		}
		visited[cur] = true
		switch ty := cur.(type) {
		case *types.Map:
			return true
		case *types.Named:
			return walk(ty.Underlying())
		case *types.Alias:
			return walk(ty.Rhs())
		case *types.Pointer:
			return walk(ty.Elem())
		case *types.Array:
			return walk(ty.Elem())
		case *types.Slice:
			return walk(ty.Elem())
		case *types.Struct:
			for i := 0; i < ty.NumFields(); i++ {
				if walk(ty.Field(i).Type()) {
					return true
				}
			}
		case *types.Signature:
			if ty.Params() != nil {
				for i := 0; i < ty.Params().Len(); i++ {
					if walk(ty.Params().At(i).Type()) {
						return true
					}
				}
			}
			if ty.Results() != nil {
				for i := 0; i < ty.Results().Len(); i++ {
					if walk(ty.Results().At(i).Type()) {
						return true
					}
				}
			}
		}
		return false
	}
	return walk(t)
}

func validateMapType(mt *types.Map) (string, bool) {
	if mt == nil {
		return "invalid map type", false
	}
	if !isValidMapKeyType(mt.Key()) {
		return fmt.Sprintf("map key type %s is disallowed (must be integer, bool, or string)", mt.Key().String()), false
	}
	if containsMapType(mt.Elem()) {
		return fmt.Sprintf("map value type %s cannot contain nested map types", mt.Elem().String()), false
	}
	return "", true
}

func alignedContainerElemSize(t types.Type) uint32 {
	sz := estimateGoTypeSize(t)
	if sz >= 2 {
		return ir.EvenSize(sz)
	}
	return sz
}

func nextPow2Int(n int) int {
	if n <= 1 {
		return 1
	}
	return 1 << bits.Len(uint(n-1))
}

func mapBSSBytes(keyType, valType types.Type, capN int) uint32 {
	raw := capN + capN/3 + 1
	if raw < 4 {
		raw = 4
	}
	cap2 := uint32(nextPow2Int(raw))
	kSz := alignedContainerElemSize(keyType)
	vSz := alignedContainerElemSize(valType)
	return mapDescHeaderBytes + ir.EvenSize(cap2) + ir.EvenSize(cap2*kSz) + ir.EvenSize(cap2*vSz)
}

func evalPositiveConstInt(pkg *packages.Package, expr ast.Expr) (int64, bool) {
	if pkg == nil || pkg.TypesInfo == nil || expr == nil {
		return 0, false
	}
	tv, ok := pkg.TypesInfo.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	v, ok := constant.Int64Val(tv.Value)
	return v, ok
}

func (c *checkerState) checkMakeCall(pkg *packages.Package, call *ast.CallExpr) {
	if len(call.Args) == 0 {
		c.addDiag(pkg.Fset, call.Pos(), CHB003, "make(...) requires a type argument")
		return
	}
	targetType := pkg.TypesInfo.TypeOf(call.Args[0])
	if targetType == nil {
		c.addDiag(pkg.Fset, call.Pos(), CHB003, "dynamic make(...) heap allocation is disallowed in Strict Hardware Go")
		return
	}

	switch ty := targetType.Underlying().(type) {
	case *types.Map:
		if len(call.Args) != 2 {
			c.addDiag(pkg.Fset, call.Pos(), CHB003, fmt.Sprintf("make(%s) requires a compile-time positive integer capacity (1..%d)", targetType.String(), maxMapCapacity))
			return
		}
		capN, ok := evalPositiveConstInt(pkg, call.Args[1])
		if !ok || capN < 1 || capN > maxMapCapacity {
			c.addDiag(pkg.Fset, call.Args[1].Pos(), CHB003, fmt.Sprintf("make(%s, cap) capacity must be a compile-time constant between 1 and %d", targetType.String(), maxMapCapacity))
			return
		}
		if _, valid := validateMapType(ty); valid {
			c.containerAllocs = append(c.containerAllocs, containerAlloc{
				pkg:     pkg,
				initVar: c.curInitVar,
				node:    call,
				name:    fmt.Sprintf("make(%s, %d)", targetType.String(), capN),
				bytes:   mapBSSBytes(ty.Key(), ty.Elem(), int(capN)),
				pos:     pkg.Fset.Position(call.Pos()),
			})
		}

	case *types.Slice:
		if len(call.Args) != 2 && len(call.Args) != 3 {
			c.addDiag(pkg.Fset, call.Pos(), CHB003, fmt.Sprintf("make(%s) requires a compile-time positive constant capacity", targetType.String()))
			return
		}
		capArg := call.Args[1]
		if len(call.Args) == 3 {
			capArg = call.Args[2]
			if lenVal, isConst := evalPositiveConstInt(pkg, call.Args[1]); isConst {
				capVal, okCap := evalPositiveConstInt(pkg, capArg)
				if okCap && (lenVal < 0 || lenVal > capVal) {
					c.addDiag(pkg.Fset, call.Args[1].Pos(), CHB003, fmt.Sprintf("make(%s, %d, %d) length exceeds capacity or is negative", targetType.String(), lenVal, capVal))
					return
				}
			}
		}
		capVal, ok := evalPositiveConstInt(pkg, capArg)
		if !ok || capVal < 1 {
			c.addDiag(pkg.Fset, capArg.Pos(), CHB003, fmt.Sprintf("make(%s) capacity must be a compile-time positive integer constant", targetType.String()))
			return
		}
		elemSz := alignedContainerElemSize(ty.Elem())
		totalBytes := uint64(capVal) * uint64(elemSz)
		if totalBytes > maxSliceCapBytes {
			c.addDiag(pkg.Fset, call.Pos(), CHB003, fmt.Sprintf("make(%s, %d) static backing size (%d bytes) exceeds 64 KB limit", targetType.String(), capVal, totalBytes))
			return
		}
		c.containerAllocs = append(c.containerAllocs, containerAlloc{
			pkg:     pkg,
			initVar: c.curInitVar,
			node:    call,
			name:    fmt.Sprintf("make(%s, %d)", targetType.String(), capVal),
			bytes:   uint32(totalBytes),
			pos:     pkg.Fset.Position(call.Pos()),
		})

	default:
		c.addDiag(pkg.Fset, call.Pos(), CHB003, fmt.Sprintf("make(%s) is disallowed in Strict Hardware Go", targetType.String()))
	}
}

func (c *checkerState) checkMapCompositeLit(pkg *packages.Package, lit *ast.CompositeLit, mt *types.Map) {
	if msg, ok := validateMapType(mt); !ok {
		c.addDiag(pkg.Fset, lit.Pos(), CHB003, msg)
		return
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			c.addDiag(pkg.Fset, elt.Pos(), CHB003, "map composite literal entries must use key: value syntax")
			continue
		}
		ktv, okK := pkg.TypesInfo.Types[kv.Key]
		if !okK || ktv.Value == nil {
			c.addDiag(pkg.Fset, kv.Key.Pos(), CHB003, "read-only map literal keys must be compile-time constants")
		}
		if !c.isStaticInitExpr(pkg, kv.Value, mt.Elem()) {
			c.addDiag(pkg.Fset, kv.Value.Pos(), CHB003, "read-only map literal values must be compile-time constants")
		}
	}
}

func (c *checkerState) isStaticMapLit(pkg *packages.Package, lit *ast.CompositeLit, mt *types.Map) bool {
	if _, ok := validateMapType(mt); !ok {
		return false
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		ktv, okK := pkg.TypesInfo.Types[kv.Key]
		if !okK || ktv.Value == nil {
			return false
		}
		if !c.isStaticInitExpr(pkg, kv.Value, mt.Elem()) {
			return false
		}
	}
	return true
}

func isMapExpr(pkg *packages.Package, expr ast.Expr) bool {
	if pkg == nil || pkg.TypesInfo == nil || expr == nil {
		return false
	}
	t := pkg.TypesInfo.TypeOf(expr)
	if t == nil {
		return false
	}
	_, isMap := t.Underlying().(*types.Map)
	return isMap
}

func isMapCompositeLit(pkg *packages.Package, expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	cl, ok := unwrapParen(expr).(*ast.CompositeLit)
	if !ok {
		return false
	}
	return isMapExpr(pkg, cl)
}

func (c *checkerState) checkROMapMutations(pkgs []*packages.Package) {
	// Step 1: Collect vars initialized or assigned from read-only map literals.
	changed := true
	for changed {
		changed = false
		for _, pkg := range pkgs {
			if pkg.TypesInfo == nil {
				continue
			}
			for _, file := range pkg.Syntax {
				ast.Inspect(file, func(n ast.Node) bool {
					switch st := n.(type) {
					case *ast.ValueSpec:
						for i, name := range st.Names {
							if i >= len(st.Values) {
								continue
							}
							v, ok := pkg.TypesInfo.Defs[name].(*types.Var)
							if !ok || c.roMapVars[v] {
								continue
							}
							if c.isROMapExpr(pkg, st.Values[i]) {
								c.roMapVars[v] = true
								changed = true
							}
						}
					case *ast.AssignStmt:
						if len(st.Lhs) != len(st.Rhs) {
							return true
						}
						for i, lhs := range st.Lhs {
							id, ok := unwrapParen(lhs).(*ast.Ident)
							if !ok || id.Name == "_" {
								continue
							}
							v, _ := pkg.TypesInfo.Defs[id].(*types.Var)
							if v == nil {
								v, _ = pkg.TypesInfo.Uses[id].(*types.Var)
							}
							if v == nil || c.roMapVars[v] {
								continue
							}
							if c.isROMapExpr(pkg, st.Rhs[i]) {
								c.roMapVars[v] = true
								changed = true
							}
						}
					}
					return true
				})
			}
		}
	}

	// Step 2: Identify map parameters mutated inside function bodies.
	mutatedParams := make(map[paramKey]bool)
	markMutatedMapExpr := func(pkg *packages.Package, expr ast.Expr) {
		id, ok := unwrapParen(expr).(*ast.Ident)
		if !ok {
			return
		}
		v, ok := pkg.TypesInfo.Uses[id].(*types.Var)
		if !ok {
			return
		}
		for fn, entry := range c.funcASTs {
			if entry.pkg != pkg || entry.decl == nil || entry.decl.Type == nil {
				continue
			}
			sig, ok := fn.Type().(*types.Signature)
			if !ok || sig.Params() == nil {
				continue
			}
			for pi := 0; pi < sig.Params().Len(); pi++ {
				if nthParamVar(entry.pkg, entry.decl.Type.Params, pi) == v {
					mutatedParams[paramKey{fn: fn, paramIdx: pi}] = true
				}
			}
		}
	}

	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			ast.Inspect(file, func(n ast.Node) bool {
				switch st := n.(type) {
				case *ast.AssignStmt:
					for _, lhs := range st.Lhs {
						if idx, ok := unwrapParen(lhs).(*ast.IndexExpr); ok && isMapExpr(pkg, idx.X) {
							markMutatedMapExpr(pkg, idx.X)
						}
					}
				case *ast.IncDecStmt:
					if idx, ok := unwrapParen(st.X).(*ast.IndexExpr); ok && isMapExpr(pkg, idx.X) {
						markMutatedMapExpr(pkg, idx.X)
					}
				case *ast.CallExpr:
					if id, ok := unwrapParen(st.Fun).(*ast.Ident); ok {
						if b, ok := pkg.TypesInfo.Uses[id].(*types.Builtin); ok && b.Name() == "delete" && len(st.Args) >= 1 {
							markMutatedMapExpr(pkg, st.Args[0])
						}
					}
				}
				return true
			})
		}
	}

	// Step 3: Report CHB003 on any mutation of an RO map literal or RO map variable.
	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			ast.Inspect(file, func(n ast.Node) bool {
				switch st := n.(type) {
				case *ast.AssignStmt:
					for _, lhs := range st.Lhs {
						if idx, ok := unwrapParen(lhs).(*ast.IndexExpr); ok && isMapExpr(pkg, idx.X) {
							if c.isROMapExpr(pkg, idx.X) {
								c.addDiag(pkg.Fset, idx.Pos(), CHB003, "cannot mutate entry in read-only map literal")
							}
						}
					}
				case *ast.IncDecStmt:
					if idx, ok := unwrapParen(st.X).(*ast.IndexExpr); ok && isMapExpr(pkg, idx.X) {
						if c.isROMapExpr(pkg, idx.X) {
							c.addDiag(pkg.Fset, idx.Pos(), CHB003, "cannot mutate entry in read-only map literal")
						}
					}
				case *ast.CallExpr:
					if id, ok := unwrapParen(st.Fun).(*ast.Ident); ok {
						if b, ok := pkg.TypesInfo.Uses[id].(*types.Builtin); ok && b.Name() == "delete" && len(st.Args) >= 1 {
							if c.isROMapExpr(pkg, st.Args[0]) {
								c.addDiag(pkg.Fset, st.Pos(), CHB003, "cannot delete entry from read-only map literal")
							}
							return true
						}
					}
					if callee := c.calledFunc(pkg, st); callee != nil {
						for i, arg := range st.Args {
							if mutatedParams[paramKey{fn: callee, paramIdx: i}] && c.isROMapExpr(pkg, arg) {
								c.addDiag(pkg.Fset, arg.Pos(), CHB003, fmt.Sprintf("cannot pass read-only map literal to mutating parameter of %s", callee.Name()))
							}
						}
					}
				}
				return true
			})
		}
	}
}

func (c *checkerState) isROMapExpr(pkg *packages.Package, expr ast.Expr) bool {
	if expr == nil {
		return false
	}
	expr = unwrapParen(expr)
	if isMapCompositeLit(pkg, expr) {
		return true
	}
	switch ex := expr.(type) {
	case *ast.Ident:
		if v, ok := pkg.TypesInfo.Uses[ex].(*types.Var); ok {
			return c.roMapVars[v]
		}
	case *ast.SelectorExpr:
		if pkg.TypesInfo.Selections[ex] == nil {
			if v, ok := pkg.TypesInfo.Uses[ex.Sel].(*types.Var); ok {
				return c.roMapVars[v]
			}
		}
	}
	return false
}

// Compile-time math and float64 constant folding validation.

func evalAllowedMathFunc1(name string, x float64) (float64, bool) {
	switch name {
	case "Sin":
		return math.Sin(x), true
	case "Cos":
		return math.Cos(x), true
	case "Tan":
		return math.Tan(x), true
	case "Asin":
		return math.Asin(x), true
	case "Acos":
		return math.Acos(x), true
	case "Atan":
		return math.Atan(x), true
	case "Sqrt":
		return math.Sqrt(x), true
	case "Abs":
		return math.Abs(x), true
	case "Floor":
		return math.Floor(x), true
	case "Ceil":
		return math.Ceil(x), true
	case "Round":
		return math.Round(x), true
	case "Trunc":
		return math.Trunc(x), true
	default:
		return 0, false
	}
}

func evalAllowedMathFunc2(name string, x, y float64) (float64, bool) {
	switch name {
	case "Atan2":
		return math.Atan2(x, y), true
	case "Pow":
		return math.Pow(x, y), true
	case "Min":
		return math.Min(x, y), true
	case "Max":
		return math.Max(x, y), true
	case "Hypot":
		return math.Hypot(x, y), true
	default:
		return 0, false
	}
}

func isFloatType(t types.Type) bool {
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	if !ok {
		return false
	}
	switch b.Kind() {
	case types.Float32, types.Float64, types.UntypedFloat:
		return true
	default:
		return false
	}
}

func isAllowedIntConversionTarget(t types.Type) bool {
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	if !ok {
		return false
	}
	switch b.Kind() {
	case types.Int, types.Int8, types.Int16, types.Int32,
		types.Uint, types.Uint8, types.Uint16, types.Uint32:
		return true
	default:
		return false
	}
}

type foldEnv struct {
	ints   map[*types.Var]int64
	floats map[*types.Var]float64
}

func (e *foldEnv) clone() *foldEnv {
	out := &foldEnv{
		ints:   make(map[*types.Var]int64, len(e.ints)),
		floats: make(map[*types.Var]float64, len(e.floats)),
	}
	for k, v := range e.ints {
		out.ints[k] = v
	}
	for k, v := range e.floats {
		out.floats[k] = v
	}
	return out
}

func (c *checkerState) evalConstFloat64(pkg *packages.Package, expr ast.Expr, env *foldEnv) (float64, bool, string) {
	if expr == nil || pkg == nil || pkg.TypesInfo == nil {
		return 0, false, ""
	}
	expr = unwrapParen(expr)

	if tv, ok := pkg.TypesInfo.Types[expr]; ok && tv.Value != nil {
		if tv.Value.Kind() == constant.Int || tv.Value.Kind() == constant.Float {
			f, okF := constant.Float64Val(tv.Value)
			if !okF || math.IsNaN(f) || math.IsInf(f, 0) {
				return 0, false, "invalid or non-finite floating-point constant"
			}
			return f, true, ""
		}
	}

	switch ex := expr.(type) {
	case *ast.Ident:
		if env != nil {
			if v, ok := pkg.TypesInfo.Uses[ex].(*types.Var); ok {
				if fv, found := env.floats[v]; found {
					return fv, true, ""
				}
				if iv, found := env.ints[v]; found {
					return float64(iv), true, ""
				}
			}
		}
		return 0, false, ""

	case *ast.UnaryExpr:
		x, ok, reason := c.evalConstFloat64(pkg, ex.X, env)
		if !ok {
			return 0, false, reason
		}
		switch ex.Op {
		case token.ADD:
			return x, true, ""
		case token.SUB:
			return -x, true, ""
		}
		return 0, false, ""

	case *ast.BinaryExpr:
		x, okX, rX := c.evalConstFloat64(pkg, ex.X, env)
		if !okX {
			return 0, false, rX
		}
		y, okY, rY := c.evalConstFloat64(pkg, ex.Y, env)
		if !okY {
			return 0, false, rY
		}
		var res float64
		switch ex.Op {
		case token.ADD:
			res = x + y
		case token.SUB:
			res = x - y
		case token.MUL:
			res = x * y
		case token.QUO:
			if y == 0 {
				return 0, false, "floating-point division by zero in constant expression"
			}
			res = x / y
		default:
			return 0, false, ""
		}
		if math.IsNaN(res) || math.IsInf(res, 0) {
			return 0, false, "non-finite floating-point constant result"
		}
		return res, true, ""

	case *ast.CallExpr:
		if tv, ok := pkg.TypesInfo.Types[ex.Fun]; ok && tv.IsType() && len(ex.Args) == 1 {
			if isFloatType(tv.Type) {
				if isFloatType(pkg.TypesInfo.TypeOf(ex.Args[0])) {
					v, okV, reason := c.evalConstFloat64(pkg, ex.Args[0], env)
					if !okV {
						return 0, false, reason
					}
					if b, okB := tv.Type.Underlying().(*types.Basic); okB && b.Kind() == types.Float32 {
						v = float64(float32(v))
					}
					return v, true, ""
				}
				iv, okI := c.evalConstIntEnv(pkg, ex.Args[0], env)
				if okI {
					return float64(iv), true, ""
				}
				return 0, false, ""
			}
		}

		fn := c.calledFunc(pkg, ex)
		if fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "math" {
			if len(ex.Args) == 1 {
				x, okX, rX := c.evalConstFloat64(pkg, ex.Args[0], env)
				if !okX {
					return 0, false, rX
				}
				res, supported := evalAllowedMathFunc1(fn.Name(), x)
				if !supported {
					return 0, false, fmt.Sprintf("unsupported math.%s call in Strict Hardware Go", fn.Name())
				}
				if math.IsNaN(res) || math.IsInf(res, 0) {
					return 0, false, fmt.Sprintf("math.%s produced non-finite result", fn.Name())
				}
				return res, true, ""
			}
			if len(ex.Args) == 2 {
				x, okX, rX := c.evalConstFloat64(pkg, ex.Args[0], env)
				if !okX {
					return 0, false, rX
				}
				y, okY, rY := c.evalConstFloat64(pkg, ex.Args[1], env)
				if !okY {
					return 0, false, rY
				}
				res, supported := evalAllowedMathFunc2(fn.Name(), x, y)
				if !supported {
					return 0, false, fmt.Sprintf("unsupported math.%s call in Strict Hardware Go", fn.Name())
				}
				if math.IsNaN(res) || math.IsInf(res, 0) {
					return 0, false, fmt.Sprintf("math.%s produced non-finite result", fn.Name())
				}
				return res, true, ""
			}
			return 0, false, fmt.Sprintf("unsupported math.%s call in Strict Hardware Go", fn.Name())
		}
	}
	return 0, false, ""
}

func (c *checkerState) evalConstIntEnv(pkg *packages.Package, expr ast.Expr, env *foldEnv) (int64, bool) {
	if expr == nil || pkg == nil || pkg.TypesInfo == nil {
		return 0, false
	}
	expr = unwrapParen(expr)
	if tv, ok := pkg.TypesInfo.Types[expr]; ok && tv.Value != nil {
		if tv.Value.Kind() == constant.Int {
			if v, ok := constant.Int64Val(tv.Value); ok {
				return v, true
			}
		}
		if tv.Value.Kind() == constant.Bool {
			if constant.BoolVal(tv.Value) {
				return 1, true
			}
			return 0, true
		}
	}
	switch ex := expr.(type) {
	case *ast.Ident:
		if env != nil {
			if v, ok := pkg.TypesInfo.Uses[ex].(*types.Var); ok {
				if iv, found := env.ints[v]; found {
					return iv, true
				}
			}
		}
	case *ast.UnaryExpr:
		x, ok := c.evalConstIntEnv(pkg, ex.X, env)
		if !ok {
			return 0, false
		}
		switch ex.Op {
		case token.ADD:
			return x, true
		case token.SUB:
			return -x, true
		case token.XOR:
			return ^x, true
		case token.NOT:
			if x == 0 {
				return 1, true
			}
			return 0, true
		}
	case *ast.BinaryExpr:
		a, okA := c.evalConstIntEnv(pkg, ex.X, env)
		b, okB := c.evalConstIntEnv(pkg, ex.Y, env)
		if !okA || !okB {
			return 0, false
		}
		switch ex.Op {
		case token.ADD:
			return a + b, true
		case token.SUB:
			return a - b, true
		case token.MUL:
			return a * b, true
		case token.QUO:
			if b == 0 {
				return 0, false
			}
			return a / b, true
		case token.REM:
			if b == 0 {
				return 0, false
			}
			return a % b, true
		case token.AND:
			return a & b, true
		case token.OR:
			return a | b, true
		case token.XOR:
			return a ^ b, true
		case token.SHL:
			if b < 0 {
				return 0, false
			}
			return a << uint(b), true
		case token.SHR:
			if b < 0 {
				return 0, false
			}
			return a >> uint(b), true
		case token.LSS:
			return boolToInt64(a < b), true
		case token.LEQ:
			return boolToInt64(a <= b), true
		case token.GTR:
			return boolToInt64(a > b), true
		case token.GEQ:
			return boolToInt64(a >= b), true
		case token.EQL:
			return boolToInt64(a == b), true
		case token.NEQ:
			return boolToInt64(a != b), true
		}
	case *ast.CallExpr:
		if kind := c.isFixedFromFloatCall(pkg, ex); kind != "" && len(ex.Args) == 1 {
			f, okF, _ := c.evalConstFloat64(pkg, ex.Args[0], env)
			if !okF {
				return 0, false
			}
			if kind == "FromFloat" {
				sc := math.Round(f * 65536.0)
				if sc < math.MinInt32 || sc > math.MaxInt32 {
					return 0, false
				}
				return int64(int32(sc)), true
			}
			sc := math.Round(f * 256.0)
			if sc < math.MinInt16 || sc > math.MaxInt16 {
				return 0, false
			}
			return int64(int16(sc)), true
		}
		if id, ok := unwrapParen(ex.Fun).(*ast.Ident); ok {
			if b, okB := pkg.TypesInfo.Uses[id].(*types.Builtin); okB && b.Name() == "len" && len(ex.Args) == 1 {
				if argT := pkg.TypesInfo.TypeOf(ex.Args[0]); argT != nil {
					if arr, isArr := argT.Underlying().(*types.Array); isArr {
						return arr.Len(), true
					}
				}
			}
		}
		if tv, ok := pkg.TypesInfo.Types[ex.Fun]; ok && tv.IsType() && len(ex.Args) == 1 {
			if isAllowedIntConversionTarget(tv.Type) {
				if isFloatType(pkg.TypesInfo.TypeOf(ex.Args[0])) {
					f, okF, _ := c.evalConstFloat64(pkg, ex.Args[0], env)
					if !okF {
						return 0, false
					}
					return int64(f), true
				}
				return c.evalConstIntEnv(pkg, ex.Args[0], env)
			}
			return c.evalConstIntEnv(pkg, ex.Args[0], env)
		}
	}
	return 0, false
}

func boolToInt64(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func (c *checkerState) checkConstFloatIntCast(pkg *packages.Package, call *ast.CallExpr) (handled bool) {
	if len(call.Args) != 1 {
		return false
	}
	tv, ok := pkg.TypesInfo.Types[call.Fun]
	if !ok || !tv.IsType() || !isAllowedIntConversionTarget(tv.Type) {
		return false
	}
	argType := pkg.TypesInfo.TypeOf(call.Args[0])
	if !isFloatType(argType) {
		return false
	}
	_, okF, reason := c.evalConstFloat64(pkg, call.Args[0], nil)
	if okF {
		return true
	}
	if reason != "" {
		c.addDiag(pkg.Fset, call.Args[0].Pos(), CHB004, reason)
		return true
	}
	return false
}

// tryCheckFoldableInitLoop checks whether a ForStmt or RangeStmt inside package init()
// is a constant-bounded loop populating global arrays with constant/math.* expressions.
// If so, it validates every iteration at compile time and records the loop in foldedInitLoops.
func (c *checkerState) tryCheckFoldableInitLoop(pkg *packages.Package, stmt ast.Stmt) bool {
	env := &foldEnv{
		ints:   make(map[*types.Var]int64),
		floats: make(map[*types.Var]float64),
	}
	writtenGlobals := make(map[*types.Var]bool)
	var steps int
	if !c.execFoldableInitLoop(pkg, stmt, env, &steps, writtenGlobals) {
		return false
	}
	c.foldedInitLoops[stmt] = true
	for v := range writtenGlobals {
		c.foldedInitVars[v] = true
		c.staticInitVars[v] = true
		c.hasInitExprVars[v] = true
		c.nonZeroInitVars[v] = true
	}
	return true
}

func (c *checkerState) execFoldableInitLoop(pkg *packages.Package, stmt ast.Stmt, env *foldEnv, steps *int, written map[*types.Var]bool) bool {
	switch st := stmt.(type) {
	case *ast.BlockStmt:
		for _, s := range st.List {
			if !c.execFoldableInitStmt(pkg, s, env, steps, written) {
				return false
			}
		}
		return true

	case *ast.ForStmt:
		loopVar, values, ok := c.extractForLoopValues(pkg, st, env)
		if !ok {
			return false
		}
		for _, val := range values {
			*steps++
			if *steps > maxInitLoopIters {
				return false
			}
			iterEnv := env.clone()
			if loopVar != nil {
				iterEnv.ints[loopVar] = val
			}
			if !c.execFoldableInitLoop(pkg, st.Body, iterEnv, steps, written) {
				return false
			}
		}
		return true

	case *ast.RangeStmt:
		loopVar, count, ok := c.extractRangeLoopCount(pkg, st, env)
		if !ok {
			return false
		}
		for i := int64(0); i < count; i++ {
			*steps++
			if *steps > maxInitLoopIters {
				return false
			}
			iterEnv := env.clone()
			if loopVar != nil {
				iterEnv.ints[loopVar] = i
			}
			if !c.execFoldableInitLoop(pkg, st.Body, iterEnv, steps, written) {
				return false
			}
		}
		return true
	}
	return false
}

func (c *checkerState) execFoldableInitStmt(pkg *packages.Package, stmt ast.Stmt, env *foldEnv, steps *int, written map[*types.Var]bool) bool {
	switch st := stmt.(type) {
	case *ast.EmptyStmt:
		return true
	case *ast.BlockStmt:
		return c.execFoldableInitLoop(pkg, st, env.clone(), steps, written)
	case *ast.ForStmt, *ast.RangeStmt:
		return c.execFoldableInitLoop(pkg, st, env, steps, written)
	case *ast.IfStmt:
		if st.Init != nil {
			if !c.execFoldableInitStmt(pkg, st.Init, env, steps, written) {
				return false
			}
		}
		cond, ok := c.evalConstIntEnv(pkg, st.Cond, env)
		if !ok {
			return false
		}
		if cond != 0 {
			return c.execFoldableInitLoop(pkg, st.Body, env.clone(), steps, written)
		}
		if st.Else != nil {
			return c.execFoldableInitStmt(pkg, st.Else, env.clone(), steps, written)
		}
		return true
	case *ast.AssignStmt:
		if st.Tok != token.ASSIGN && st.Tok != token.DEFINE {
			return false
		}
		if len(st.Lhs) != len(st.Rhs) {
			return false
		}
		for i, lhs := range st.Lhs {
			rhs := st.Rhs[i]
			if id, ok := unwrapParen(lhs).(*ast.Ident); ok {
				if id.Name == "_" {
					continue
				}
				v, _ := pkg.TypesInfo.Defs[id].(*types.Var)
				if v == nil {
					v, _ = pkg.TypesInfo.Uses[id].(*types.Var)
				}
				if v == nil || isPackageVar(v) {
					return false
				}
				if isFloatType(v.Type()) {
					fv, okF, _ := c.evalConstFloat64(pkg, rhs, env)
					if !okF {
						return false
					}
					env.floats[v] = fv
					continue
				}
				iv, okI := c.evalConstIntEnv(pkg, rhs, env)
				if !okI {
					return false
				}
				env.ints[v] = iv
				continue
			}

			// Global array element assignment: arr[idx] = expr
			gVar, okTarget := c.evalFoldableGlobalArrayLHS(pkg, lhs, env)
			if !okTarget {
				return false
			}
			if !c.evalFoldableRHS(pkg, rhs, pkg.TypesInfo.TypeOf(lhs), env) {
				return false
			}
			written[gVar] = true
		}
		return true
	}
	return false
}

func (c *checkerState) evalFoldableGlobalArrayLHS(pkg *packages.Package, lhs ast.Expr, env *foldEnv) (*types.Var, bool) {
	cur := unwrapParen(lhs)
	var hasIndex bool
	for {
		switch ex := cur.(type) {
		case *ast.IndexExpr:
			idxVal, ok := c.evalConstIntEnv(pkg, ex.Index, env)
			if !ok || idxVal < 0 {
				return nil, false
			}
			arrT := pkg.TypesInfo.TypeOf(ex.X)
			if arrT == nil {
				return nil, false
			}
			arr, isArr := arrT.Underlying().(*types.Array)
			if !isArr || idxVal >= arr.Len() {
				return nil, false
			}
			hasIndex = true
			cur = unwrapParen(ex.X)
		case *ast.SelectorExpr:
			if pkg.TypesInfo.Selections[ex] == nil {
				if !hasIndex {
					return nil, false
				}
				v, ok := pkg.TypesInfo.Uses[ex.Sel].(*types.Var)
				if !ok || !isPackageVar(v) {
					return nil, false
				}
				return v, true
			}
			cur = unwrapParen(ex.X)
		case *ast.Ident:
			if !hasIndex {
				return nil, false
			}
			v, ok := pkg.TypesInfo.Uses[ex].(*types.Var)
			if !ok || !isPackageVar(v) {
				return nil, false
			}
			return v, true
		default:
			return nil, false
		}
	}
}

func (c *checkerState) evalFoldableRHS(pkg *packages.Package, expr ast.Expr, targetType types.Type, env *foldEnv) bool {
	if expr == nil {
		return false
	}
	expr = unwrapParen(expr)
	if _, ok := c.evalConstIntEnv(pkg, expr, env); ok {
		return true
	}
	if cl, ok := expr.(*ast.CompositeLit); ok && targetType != nil {
		switch u := targetType.Underlying().(type) {
		case *types.Struct:
			for i, elt := range cl.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					id, okId := kv.Key.(*ast.Ident)
					if !okId || pkg.TypesInfo.Uses[id] == nil {
						return false
					}
					if !c.evalFoldableRHS(pkg, kv.Value, pkg.TypesInfo.Uses[id].Type(), env) {
						return false
					}
				} else if i < u.NumFields() {
					if !c.evalFoldableRHS(pkg, elt, u.Field(i).Type(), env) {
						return false
					}
				}
			}
			return true
		case *types.Array:
			for _, elt := range cl.Elts {
				val := elt
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					if _, okIdx := c.evalConstIntEnv(pkg, kv.Key, env); !okIdx {
						return false
					}
					val = kv.Value
				}
				if !c.evalFoldableRHS(pkg, val, u.Elem(), env) {
					return false
				}
			}
			return true
		}
	}
	return false
}

func (c *checkerState) extractForLoopValues(pkg *packages.Package, st *ast.ForStmt, env *foldEnv) (*types.Var, []int64, bool) {
	if st.Init == nil || st.Cond == nil || st.Post == nil {
		return nil, nil, false
	}
	as, ok := st.Init.(*ast.AssignStmt)
	if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return nil, nil, false
	}
	id, ok := unwrapParen(as.Lhs[0]).(*ast.Ident)
	if !ok {
		return nil, nil, false
	}
	v, _ := pkg.TypesInfo.Defs[id].(*types.Var)
	if v == nil {
		v, _ = pkg.TypesInfo.Uses[id].(*types.Var)
	}
	if v == nil || isPackageVar(v) {
		return nil, nil, false
	}
	startVal, ok := c.evalConstIntEnv(pkg, as.Rhs[0], env)
	if !ok {
		return nil, nil, false
	}

	var step int64
	switch post := st.Post.(type) {
	case *ast.IncDecStmt:
		pid, ok := unwrapParen(post.X).(*ast.Ident)
		if !ok || pkg.TypesInfo.Uses[pid] != v {
			return nil, nil, false
		}
		switch post.Tok {
		case token.INC:
			step = 1
		case token.DEC:
			step = -1
		default:
			return nil, nil, false
		}
	case *ast.AssignStmt:
		if len(post.Lhs) != 1 || len(post.Rhs) != 1 {
			return nil, nil, false
		}
		pid, ok := unwrapParen(post.Lhs[0]).(*ast.Ident)
		if !ok || pkg.TypesInfo.Uses[pid] != v {
			return nil, nil, false
		}
		delta, okD := c.evalConstIntEnv(pkg, post.Rhs[0], env)
		if !okD {
			return nil, nil, false
		}
		switch post.Tok {
		case token.ADD_ASSIGN:
			step = delta
		case token.SUB_ASSIGN:
			step = -delta
		default:
			return nil, nil, false
		}
	default:
		return nil, nil, false
	}
	if step == 0 {
		return nil, nil, false
	}

	var vals []int64
	cur := startVal
	for len(vals) <= maxInitLoopIters {
		testEnv := env.clone()
		testEnv.ints[v] = cur
		cond, okC := c.evalConstIntEnv(pkg, st.Cond, testEnv)
		if !okC {
			return nil, nil, false
		}
		if cond == 0 {
			break
		}
		vals = append(vals, cur)
		cur += step
	}
	if len(vals) > maxInitLoopIters {
		return nil, nil, false
	}
	return v, vals, true
}

func (c *checkerState) extractRangeLoopCount(pkg *packages.Package, st *ast.RangeStmt, env *foldEnv) (*types.Var, int64, bool) {
	if st.Value != nil && !isBlankIdentNode(st.Value) {
		return nil, 0, false
	}
	var loopVar *types.Var
	if st.Key != nil && !isBlankIdentNode(st.Key) {
		id, ok := unwrapParen(st.Key).(*ast.Ident)
		if !ok {
			return nil, 0, false
		}
		if st.Tok == token.DEFINE {
			loopVar, _ = pkg.TypesInfo.Defs[id].(*types.Var)
		} else {
			loopVar, _ = pkg.TypesInfo.Uses[id].(*types.Var)
		}
		if loopVar == nil || isPackageVar(loopVar) {
			return nil, 0, false
		}
	}
	xType := pkg.TypesInfo.TypeOf(st.X)
	if xType == nil {
		return nil, 0, false
	}
	switch u := xType.Underlying().(type) {
	case *types.Array:
		if u.Len() < 0 || u.Len() > maxInitLoopIters {
			return nil, 0, false
		}
		return loopVar, u.Len(), true
	case *types.Basic:
		if n, ok := c.evalConstIntEnv(pkg, st.X, env); ok && n >= 0 && n <= maxInitLoopIters {
			return loopVar, n, true
		}
	}
	return nil, 0, false
}

func isBlankIdentNode(e ast.Expr) bool {
	id, ok := unwrapParen(e).(*ast.Ident)
	return ok && id.Name == "_"
}
