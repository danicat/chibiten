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

	"golang.org/x/tools/go/packages"
)

func isPackageVar(v *types.Var) bool {
	return v != nil && v.Pkg() != nil && v.Parent() == v.Pkg().Scope()
}

// rootPackageVar resolves the root package-level variable targeted by e.
// When allowStarDeref is true (for LHS assignment targets), dereferencing a
// pointer global (e.g. *g or g.Field when g is *T) still resolves g.
func rootPackageVar(pkg *packages.Package, e ast.Expr, allowStarDeref bool) *types.Var {
	for e != nil {
		switch ex := unwrapParen(e).(type) {
		case *ast.Ident:
			if v, ok := pkg.TypesInfo.Uses[ex].(*types.Var); ok && isPackageVar(v) {
				return v
			}
			return nil
		case *ast.SelectorExpr:
			if pkg.TypesInfo.Selections[ex] == nil {
				if v, ok := pkg.TypesInfo.Uses[ex.Sel].(*types.Var); ok && isPackageVar(v) {
					return v
				}
				return nil
			}
			if !allowStarDeref {
				if t := pkg.TypesInfo.TypeOf(ex.X); t != nil {
					if _, isPtr := t.Underlying().(*types.Pointer); isPtr {
						return nil
					}
				}
			}
			e = ex.X
		case *ast.IndexExpr:
			if !allowStarDeref {
				if t := pkg.TypesInfo.TypeOf(ex.X); t != nil {
					if _, isSlice := t.Underlying().(*types.Slice); isSlice {
						// Indexing a slice global targets its backing storage, not the slice header.
						e = ex.X
						continue
					}
				}
			}
			e = ex.X
		case *ast.SliceExpr:
			e = ex.X
		case *ast.StarExpr:
			if !allowStarDeref {
				return nil
			}
			e = ex.X
		default:
			return nil
		}
	}
	return nil
}

func (c *checkerState) analyzeGlobalMutabilityAndInits(pkgs []*packages.Package) {
	markDirectWrite := func(pkg *packages.Package, e ast.Expr, pos token.Pos) {
		v := rootPackageVar(pkg, e, true)
		if v == nil {
			return
		}
		c.directWrittenVars[v] = true
		c.writtenVars[v] = true
		if _, exists := c.directWritePos[v]; !exists {
			c.directWritePos[v] = pkg.Fset.Position(pos)
		}
	}

	markAddrExpr := func(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, addrNode ast.Expr, target ast.Expr) {
		v := rootPackageVar(pkg, target, false)
		if v == nil {
			return
		}
		c.addrTakenVars[v] = true
		if _, exists := c.addrTakenPos[v]; !exists {
			c.addrTakenPos[v] = pkg.Fset.Position(addrNode.Pos())
		}
		if c.isReadOnlyAddrExpr(pkg, body, parents, addrNode) {
			c.addrTakenOnlyVars[v] = true
			return
		}
		c.writtenVars[v] = true
		if _, exists := c.unsafeAddrPos[v]; !exists {
			c.unsafeAddrPos[v] = pkg.Fset.Position(addrNode.Pos())
		}
	}

	var scanNode func(*packages.Package, *ast.BlockStmt, map[ast.Node]ast.Node, ast.Node)
	scanNode = func(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			if n == nil || c.foldedInitLoops[n] {
				return false
			}
			if fl, isLit := n.(*ast.FuncLit); isLit {
				if fl.Body != nil {
					litParents := buildParentMap(fl.Body)
					scanNode(pkg, fl.Body, litParents, fl.Body)
				}
				return false
			}
			switch node := n.(type) {
			case *ast.AssignStmt:
				for _, lhs := range node.Lhs {
					markDirectWrite(pkg, lhs, lhs.Pos())
				}
			case *ast.IncDecStmt:
				markDirectWrite(pkg, node.X, node.Pos())
			case *ast.RangeStmt:
				if node.Tok == token.ASSIGN {
					markDirectWrite(pkg, node.Key, node.Key.Pos())
					markDirectWrite(pkg, node.Value, node.Value.Pos())
				}
			case *ast.UnaryExpr:
				if node.Op == token.AND {
					markAddrExpr(pkg, body, parents, node, node.X)
				}
			case *ast.SliceExpr:
				if t := pkg.TypesInfo.TypeOf(node.X); t != nil {
					switch t.Underlying().(type) {
					case *types.Basic, *types.Slice:
						return true
					}
				}
				markAddrExpr(pkg, body, parents, node, node.X)
			}
			return true
		})
	}

	for _, pkg := range pkgs {
		if pkg.Types == nil || pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if d.Body != nil {
						parents := buildParentMap(d.Body)
						scanNode(pkg, d.Body, parents, d.Body)
					}
				case *ast.GenDecl:
					scanNode(pkg, nil, nil, d)
				}
			}
		}
	}

	for _, pkg := range pkgs {
		if pkg.TypesInfo == nil {
			continue
		}
		for _, init := range pkg.TypesInfo.InitOrder {
			if len(init.Lhs) != 1 {
				continue
			}
			v := init.Lhs[0]
			if c.embedVars[v] {
				continue
			}
			if c.isStaticInitExpr(pkg, init.Rhs, v.Type()) {
				c.staticInitVars[v] = true
			}
		}
	}
}

func buildParentMap(root ast.Node) map[ast.Node]ast.Node {
	parents := make(map[ast.Node]ast.Node)
	if root == nil {
		return parents
	}
	var walk func(ast.Node, ast.Node)
	walk = func(n, parent ast.Node) {
		if n == nil {
			return
		}
		if parent != nil {
			parents[n] = parent
		}
		ast.Inspect(n, func(child ast.Node) bool {
			if child == nil || child == n {
				return true
			}
			walk(child, n)
			return false
		})
	}
	walk(root, nil)
	return parents
}

func unwrapParentParen(parents map[ast.Node]ast.Node, n ast.Node) ast.Node {
	p := parents[n]
	for {
		paren, ok := p.(*ast.ParenExpr)
		if !ok {
			return p
		}
		p = parents[paren]
	}
}

func exprInsideParens(parents map[ast.Node]ast.Node, n ast.Expr) ast.Expr {
	cur := n
	for {
		p, ok := parents[cur].(*ast.ParenExpr)
		if !ok {
			return cur
		}
		cur = p
	}
}

func (c *checkerState) isReadOnlyAddrExpr(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr) bool {
	if body == nil || parents == nil || expr == nil {
		return false
	}
	checkedVars := make(map[*types.Var]bool)
	return c.isExprUseReadOnly(pkg, body, parents, expr, checkedVars)
}

func (c *checkerState) isLocalVarReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, v *types.Var, checkedVars map[*types.Var]bool) bool {
	if v == nil {
		return false
	}
	if checkedVars[v] {
		return true
	}
	checkedVars[v] = true

	readOnly := true
	ast.Inspect(body, func(n ast.Node) bool {
		if !readOnly || n == nil {
			return false
		}
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		if pkg.TypesInfo.Uses[id] != v {
			return true
		}
		if !c.isExprUseReadOnly(pkg, body, parents, id, checkedVars) {
			readOnly = false
			return false
		}
		return true
	})
	return readOnly
}

func (c *checkerState) isExprUseReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr, checkedVars map[*types.Var]bool) bool {
	cur := exprInsideParens(parents, expr)
	parent := parents[cur]
	if parent == nil {
		return false
	}

	isLocalInBody := func(v *types.Var) bool {
		if v == nil || v.IsField() || isPackageVar(v) {
			return false
		}
		return v.Pos() >= body.Pos() && v.Pos() <= body.End()
	}

	switch p := parent.(type) {
	case *ast.AssignStmt:
		for _, lhs := range p.Lhs {
			if lhs == cur {
				// Reassigning a local pointer variable (p = other) does not mutate what it pointed to.
				_, isIdent := unwrapParen(cur).(*ast.Ident)
				return isIdent
			}
		}
		if len(p.Lhs) != len(p.Rhs) {
			return false
		}
		for i, rhs := range p.Rhs {
			if rhs != cur {
				continue
			}
			lhs := unwrapParen(p.Lhs[i])
			if sel, isSel := lhs.(*ast.SelectorExpr); isSel {
				if field, ok := pkg.TypesInfo.Uses[sel.Sel].(*types.Var); ok && field.IsField() {
					if c.isFieldBackingReadOnly(field) {
						return true
					}
				}
			}
			id, ok := lhs.(*ast.Ident)
			if !ok {
				return false
			}
			if id.Name == "_" {
				return true
			}
			v, _ := pkg.TypesInfo.Defs[id].(*types.Var)
			if v == nil {
				v, _ = pkg.TypesInfo.Uses[id].(*types.Var)
			}
			if !isLocalInBody(v) {
				return false
			}
			return c.isLocalVarReadOnly(pkg, body, parents, v, checkedVars)
		}
		return false

	case *ast.ValueSpec:
		if len(p.Names) != len(p.Values) {
			return false
		}
		for i, val := range p.Values {
			if val != cur {
				continue
			}
			name := p.Names[i]
			if name.Name == "_" {
				return true
			}
			v, _ := pkg.TypesInfo.Defs[name].(*types.Var)
			if !isLocalInBody(v) {
				return false
			}
			return c.isLocalVarReadOnly(pkg, body, parents, v, checkedVars)
		}
		return false

	case *ast.SelectorExpr:
		if p.X != cur {
			return false
		}
		if sel := pkg.TypesInfo.Selections[p]; sel != nil && sel.Kind() == types.MethodVal {
			if call, ok := unwrapParentParen(parents, p).(*ast.CallExpr); ok && unwrapParen(call.Fun) == p {
				if callee := c.calledFunc(pkg, call); callee != nil {
					return c.isParamReadOnly(callee, -1)
				}
			}
			return false
		}
		return c.isValueProjectionReadOnly(pkg, body, parents, p, checkedVars)

	case *ast.IndexExpr:
		if p.X == cur {
			return c.isValueProjectionReadOnly(pkg, body, parents, p, checkedVars)
		}
		return true

	case *ast.StarExpr:
		if p.X == cur {
			return c.isValueProjectionReadOnly(pkg, body, parents, p, checkedVars)
		}
		return false

	case *ast.SliceExpr:
		if p.X == cur {
			return c.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
		}
		return true

	case *ast.CallExpr:
		argIdx := -1
		for i, arg := range p.Args {
			if arg == cur {
				argIdx = i
				break
			}
		}
		if argIdx < 0 || p.Ellipsis.IsValid() {
			return false
		}
		if funID, ok := unwrapParen(p.Fun).(*ast.Ident); ok {
			if b, isBuiltin := pkg.TypesInfo.Uses[funID].(*types.Builtin); isBuiltin {
				switch b.Name() {
				case "len", "cap":
					return true
				case "copy":
					return argIdx == 1
				default:
					return false
				}
			}
		}
		callee := c.calledFunc(pkg, p)
		if callee == nil {
			return false
		}
		sig, ok := callee.Type().(*types.Signature)
		if !ok || sig.Params() == nil || argIdx >= sig.Params().Len() {
			return false
		}
		if sig.Variadic() && argIdx >= sig.Params().Len()-1 {
			return false
		}
		return c.isParamReadOnly(callee, argIdx)

	case *ast.BinaryExpr:
		return p.Op == token.EQL || p.Op == token.NEQ

	case *ast.RangeStmt:
		if p.X == cur {
			return true
		}
		if (p.Key == cur || p.Value == cur) && (p.Tok == token.ASSIGN || p.Tok == token.DEFINE) {
			_, isIdent := unwrapParen(cur).(*ast.Ident)
			return isIdent
		}
		return false

	case *ast.ReturnStmt:
		resIdx := -1
		for i, res := range p.Results {
			if res == cur {
				resIdx = i
				break
			}
		}
		if resIdx < 0 {
			return false
		}
		c.ensureROIndex()
		return c.isReturnReadOnly(c.bodyToFunc[body], resIdx)

	case *ast.KeyValueExpr:
		if p.Value != cur {
			return false
		}
		compLit, ok := unwrapParentParen(parents, p).(*ast.CompositeLit)
		if !ok {
			return false
		}
		if t := pkg.TypesInfo.TypeOf(compLit); t != nil {
			if _, isStruct := t.Underlying().(*types.Struct); isStruct {
				if keyID, ok := unwrapParen(p.Key).(*ast.Ident); ok {
					if field, ok := pkg.TypesInfo.Uses[keyID].(*types.Var); ok && field.IsField() {
						if c.isFieldBackingReadOnly(field) {
							return true
						}
					}
				}
			}
		}
		return c.isContainerUseReadOnly(pkg, body, parents, compLit, make(map[*types.Var]bool), checkedVars)

	case *ast.CompositeLit:
		eltIdx := -1
		for i, elt := range p.Elts {
			if elt == cur {
				eltIdx = i
				break
			}
		}
		if eltIdx < 0 {
			return false
		}
		if t := pkg.TypesInfo.TypeOf(p); t != nil {
			if st, isStruct := t.Underlying().(*types.Struct); isStruct && eltIdx < st.NumFields() {
				if c.isFieldBackingReadOnly(st.Field(eltIdx)) {
					return true
				}
			}
		}
		return c.isContainerUseReadOnly(pkg, body, parents, p, make(map[*types.Var]bool), checkedVars)

	default:
		return false
	}
}

func (c *checkerState) isValueProjectionReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr, checkedVars map[*types.Var]bool) bool {
	cur := exprInsideParens(parents, expr)
	parent := parents[cur]
	if parent == nil {
		return false
	}
	switch p := parent.(type) {
	case *ast.AssignStmt:
		for _, lhs := range p.Lhs {
			if lhs == cur {
				return false
			}
		}
		return true
	case *ast.IncDecStmt:
		return false
	case *ast.RangeStmt:
		if p.Tok == token.ASSIGN && (p.Key == cur || p.Value == cur) {
			return false
		}
		return true
	case *ast.UnaryExpr:
		if p.Op == token.AND {
			return c.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
		}
		return true
	case *ast.SelectorExpr:
		if p.X != cur {
			return true
		}
		if sel := pkg.TypesInfo.Selections[p]; sel != nil && sel.Kind() == types.MethodVal {
			if call, ok := unwrapParentParen(parents, p).(*ast.CallExpr); ok && unwrapParen(call.Fun) == p {
				if callee := c.calledFunc(pkg, call); callee != nil {
					if sig, ok := callee.Type().(*types.Signature); ok && sig.Recv() != nil {
						if _, isPtr := sig.Recv().Type().Underlying().(*types.Pointer); !isPtr {
							return true
						}
						return c.isParamReadOnly(callee, -1)
					}
				}
			}
			return false
		}
		if t := pkg.TypesInfo.TypeOf(cur); t != nil {
			switch t.Underlying().(type) {
			case *types.Pointer, *types.Slice:
				// Reading a pointer/slice field inside *p does not write to *p itself.
				return true
			}
		}
		return c.isValueProjectionReadOnly(pkg, body, parents, p, checkedVars)
	case *ast.IndexExpr:
		if p.X != cur {
			return true
		}
		if t := pkg.TypesInfo.TypeOf(cur); t != nil {
			if _, isSlice := t.Underlying().(*types.Slice); isSlice {
				return true
			}
		}
		return c.isValueProjectionReadOnly(pkg, body, parents, p, checkedVars)
	case *ast.SliceExpr:
		if p.X != cur {
			return true
		}
		if t := pkg.TypesInfo.TypeOf(cur); t != nil {
			if _, isArr := t.Underlying().(*types.Array); isArr {
				return c.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
			}
		}
		return true
	default:
		return true
	}
}

func (c *checkerState) isParamReadOnly(fn *types.Func, paramIdx int) bool {
	if fn == nil {
		return false
	}
	key := paramKey{fn: fn, paramIdx: paramIdx}
	if ro, ok := c.paramReadOnlyMemo[key]; ok {
		return ro
	}
	if c.paramReadOnlyVisiting[key] {
		return false
	}
	entry, ok := c.funcASTs[fn]
	if !ok || entry.decl == nil || entry.decl.Body == nil || entry.decl.Type == nil {
		return false
	}
	if isIntrinsicBody(entry.pkg.PkgPath, entry.decl) {
		return false
	}

	var paramVar *types.Var
	if paramIdx == -1 {
		if entry.decl.Recv != nil && len(entry.decl.Recv.List) > 0 && len(entry.decl.Recv.List[0].Names) > 0 {
			paramVar, _ = entry.pkg.TypesInfo.Defs[entry.decl.Recv.List[0].Names[0]].(*types.Var)
		}
		if paramVar == nil {
			// Unnamed receiver cannot be written through.
			c.paramReadOnlyMemo[key] = true
			return true
		}
	} else {
		paramVar = nthParamVar(entry.pkg, entry.decl.Type.Params, paramIdx)
		if paramVar == nil {
			// Unnamed parameter cannot be written through.
			c.paramReadOnlyMemo[key] = true
			return true
		}
	}

	c.paramReadOnlyVisiting[key] = true
	parents := buildParentMap(entry.decl.Body)
	ro := c.isLocalVarReadOnly(entry.pkg, entry.decl.Body, parents, paramVar, make(map[*types.Var]bool))
	delete(c.paramReadOnlyVisiting, key)
	c.paramReadOnlyMemo[key] = ro
	return ro
}

func nthParamVar(pkg *packages.Package, fl *ast.FieldList, targetIdx int) *types.Var {
	if fl == nil || targetIdx < 0 {
		return nil
	}
	idx := 0
	for _, field := range fl.List {
		if len(field.Names) == 0 {
			if idx == targetIdx {
				return nil
			}
			idx++
			continue
		}
		for _, name := range field.Names {
			if idx == targetIdx {
				if name.Name == "_" {
					return nil
				}
				v, _ := pkg.TypesInfo.Defs[name].(*types.Var)
				return v
			}
			idx++
		}
	}
	return nil
}

func (c *checkerState) isStaticInitExpr(pkg *packages.Package, expr ast.Expr, goType types.Type) bool {
	if expr == nil {
		return false
	}
	expr = unwrapParen(expr)

	if tv, ok := pkg.TypesInfo.Types[expr]; ok && tv.Value != nil {
		return true
	}
	if _, ok := c.evalConstIntEnv(pkg, expr, nil); ok {
		return true
	}

	switch ex := expr.(type) {
	case *ast.Ident:
		if ex.Name == "nil" {
			return true
		}
		if _, isFunc := pkg.TypesInfo.Uses[ex].(*types.Func); isFunc {
			return true
		}
		if v, ok := pkg.TypesInfo.Uses[ex].(*types.Var); ok && c.embedVars[v] && !c.writtenVars[v] {
			return true
		}
		return false

	case *ast.SelectorExpr:
		if pkg.TypesInfo.Selections[ex] == nil {
			if _, isFunc := pkg.TypesInfo.Uses[ex.Sel].(*types.Func); isFunc {
				return true
			}
			if v, ok := pkg.TypesInfo.Uses[ex.Sel].(*types.Var); ok && c.embedVars[v] && !c.writtenVars[v] {
				return true
			}
		} else if sel := pkg.TypesInfo.Selections[ex]; sel.Kind() == types.MethodExpr {
			if _, isFunc := sel.Obj().(*types.Func); isFunc {
				return true
			}
		}
		return false

	case *ast.CallExpr:
		if kind := c.isFixedFromFloatCall(pkg, ex); kind != "" {
			if len(ex.Args) == 1 {
				if _, ok, _ := c.evalConstFloat64(pkg, ex.Args[0], nil); ok {
					return true
				}
			}
			return false
		}
		if tv, ok := pkg.TypesInfo.Types[ex.Fun]; ok && tv.IsType() && len(ex.Args) == 1 {
			if sl, isSlice := tv.Type.Underlying().(*types.Slice); isSlice {
				if elemB, ok := sl.Elem().Underlying().(*types.Basic); ok && elemB.Kind() == types.Byte {
					if argTV, ok := pkg.TypesInfo.Types[ex.Args[0]]; ok && argTV.Value != nil && argTV.Value.Kind() == constant.String {
						return true
					}
				}
				return false
			}
			return c.isStaticInitExpr(pkg, ex.Args[0], tv.Type)
		}
		return false

	case *ast.UnaryExpr:
		switch ex.Op {
		case token.ADD, token.SUB, token.XOR, token.NOT:
			return c.isStaticInitExpr(pkg, ex.X, goType)
		}
		return false

	case *ast.BinaryExpr:
		switch ex.Op {
		case token.ADD, token.SUB, token.MUL, token.AND, token.OR, token.XOR, token.AND_NOT, token.SHL:
			tx := pkg.TypesInfo.TypeOf(ex.X)
			ty := pkg.TypesInfo.TypeOf(ex.Y)
			return c.isStaticInitExpr(pkg, ex.X, tx) && c.isStaticInitExpr(pkg, ex.Y, ty)
		}
		return false

	case *ast.CompositeLit:
		if goType == nil {
			goType = pkg.TypesInfo.TypeOf(ex)
		}
		if goType == nil {
			return false
		}
		switch u := goType.Underlying().(type) {
		case *types.Array:
			for _, elt := range ex.Elts {
				valExpr := elt
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					tv, ok := pkg.TypesInfo.Types[kv.Key]
					if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
						return false
					}
					valExpr = kv.Value
				}
				if !c.isStaticInitExpr(pkg, valExpr, u.Elem()) {
					return false
				}
			}
			return true
		case *types.Struct:
			for i, elt := range ex.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					keyID, ok := kv.Key.(*ast.Ident)
					if !ok {
						return false
					}
					fieldObj := pkg.TypesInfo.Uses[keyID]
					if fieldObj == nil {
						return false
					}
					if !c.isStaticInitExpr(pkg, kv.Value, fieldObj.Type()) {
						return false
					}
				} else if i < u.NumFields() {
					if !c.isStaticInitExpr(pkg, elt, u.Field(i).Type()) {
						return false
					}
				} else {
					return false
				}
			}
			return true
		case *types.Map:
			return c.isStaticMapLit(pkg, ex, u)
		}
		return false
	}

	return false
}

func (c *checkerState) checkRodataDirectives(pkgs []*packages.Package) {
	for _, pkg := range pkgs {
		if pkg.Types == nil || pkg.Fset == nil {
			continue
		}
		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			v, ok := scope.Lookup(name).(*types.Var)
			if !ok || !c.res.RodataVars[v] {
				continue
			}
			if c.directWrittenVars[v] {
				pos := c.directWritePos[v]
				if pos.Filename == "" {
					pos = pkg.Fset.Position(v.Pos())
				}
				c.res.Diagnostics = append(c.res.Diagnostics, Diagnostic{
					Code:    CHB041,
					Pos:     pos,
					Message: fmt.Sprintf("//chibiten:rodata variable %s cannot be mutated directly", v.Name()),
				})
				continue
			}
			if c.writtenVars[v] {
				pos := c.unsafeAddrPos[v]
				if pos.Filename == "" {
					pos = pkg.Fset.Position(v.Pos())
				}
				c.res.Diagnostics = append(c.res.Diagnostics, Diagnostic{
					Code:    CHB041,
					Pos:     pos,
					Message: fmt.Sprintf("//chibiten:rodata variable %s takes a potentially mutating address", v.Name()),
				})
				continue
			}
			if c.hasInitExprVars[v] && !c.staticInitVars[v] && !c.embedVars[v] {
				c.res.Diagnostics = append(c.res.Diagnostics, Diagnostic{
					Code:    CHB041,
					Pos:     pkg.Fset.Position(v.Pos()),
					Message: fmt.Sprintf("//chibiten:rodata variable %s requires a compile-time constant initializer", v.Name()),
				})
			}
		}
	}
}
