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

package ir

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/packages"
)

func isPackageVar(v *types.Var) bool {
	return v != nil && v.Pkg() != nil && v.Parent() == v.Pkg().Scope()
}

func rootPackageVar(pkg *packages.Package, e ast.Expr, allowStarDeref bool) *types.Var {
	for e != nil {
		switch ex := unwrapASTParen(e).(type) {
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

func (l *lowerer) analyzeWrittenGlobals() {
	markDirectWrite := func(p *packages.Package, e ast.Expr) {
		if v := rootPackageVar(p, e, true); v != nil {
			l.writtenVars[v] = true
		}
	}
	markAddrExpr := func(p *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, addrNode ast.Expr, target ast.Expr) {
		v := rootPackageVar(p, target, false)
		if v == nil {
			return
		}
		if l.isReadOnlyAddrExpr(p, body, parents, addrNode) {
			return
		}
		l.writtenVars[v] = true
	}

	var scanNode func(*packages.Package, *ast.BlockStmt, map[ast.Node]ast.Node, ast.Node)
	scanNode = func(p *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			if n == nil || l.foldedInitLoops[n] {
				return false
			}
			if fl, isLit := n.(*ast.FuncLit); isLit {
				if fl.Body != nil {
					litParents := buildASTParentMap(fl.Body)
					scanNode(p, fl.Body, litParents, fl.Body)
				}
				return false
			}
			switch node := n.(type) {
			case *ast.AssignStmt:
				for _, lhs := range node.Lhs {
					markDirectWrite(p, lhs)
				}
			case *ast.IncDecStmt:
				markDirectWrite(p, node.X)
			case *ast.RangeStmt:
				if node.Tok == token.ASSIGN {
					markDirectWrite(p, node.Key)
					markDirectWrite(p, node.Value)
				}
			case *ast.UnaryExpr:
				if node.Op == token.AND {
					markAddrExpr(p, body, parents, node, node.X)
				}
			case *ast.SliceExpr:
				if t := p.TypesInfo.TypeOf(node.X); t != nil {
					switch t.Underlying().(type) {
					case *types.Basic, *types.Slice:
						return true
					}
				}
				markAddrExpr(p, body, parents, node, node.X)
			}
			return true
		})
	}

	for _, p := range l.pkgs {
		if p.Types == nil || p.TypesInfo == nil {
			continue
		}
		for _, file := range p.Syntax {
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if d.Body != nil {
						parents := buildASTParentMap(d.Body)
						scanNode(p, d.Body, parents, d.Body)
					}
				case *ast.GenDecl:
					scanNode(p, nil, nil, d)
				}
			}
		}
	}
}

func buildASTParentMap(root ast.Node) map[ast.Node]ast.Node {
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

func (l *lowerer) isReadOnlyAddrExpr(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr) bool {
	if body == nil || parents == nil || expr == nil {
		return false
	}
	checkedVars := make(map[*types.Var]bool)
	return l.isExprUseReadOnly(pkg, body, parents, expr, checkedVars)
}

func (l *lowerer) isLocalVarReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, v *types.Var, checkedVars map[*types.Var]bool) bool {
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
		if !l.isExprUseReadOnly(pkg, body, parents, id, checkedVars) {
			readOnly = false
			return false
		}
		return true
	})
	return readOnly
}

func (l *lowerer) isExprUseReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr, checkedVars map[*types.Var]bool) bool {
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
				_, isIdent := unwrapASTParen(cur).(*ast.Ident)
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
			lhs := unwrapASTParen(p.Lhs[i])
			if sel, isSel := lhs.(*ast.SelectorExpr); isSel {
				if field, ok := pkg.TypesInfo.Uses[sel.Sel].(*types.Var); ok && field.IsField() {
					if l.isFieldBackingReadOnly(field) {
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
			return l.isLocalVarReadOnly(pkg, body, parents, v, checkedVars)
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
			return l.isLocalVarReadOnly(pkg, body, parents, v, checkedVars)
		}
		return false

	case *ast.SelectorExpr:
		if p.X != cur {
			return false
		}
		if sel := pkg.TypesInfo.Selections[p]; sel != nil && sel.Kind() == types.MethodVal {
			if call, ok := unwrapParentParen(parents, p).(*ast.CallExpr); ok && unwrapASTParen(call.Fun) == p {
				if callee := resolveCalledFunc(pkg, call); callee != nil {
					return l.isParamReadOnly(callee, -1)
				}
			}
			return false
		}
		return l.isValueProjectionReadOnly(pkg, body, parents, p, checkedVars)

	case *ast.IndexExpr:
		if p.X == cur {
			return l.isValueProjectionReadOnly(pkg, body, parents, p, checkedVars)
		}
		return true

	case *ast.StarExpr:
		if p.X == cur {
			return l.isValueProjectionReadOnly(pkg, body, parents, p, checkedVars)
		}
		return false

	case *ast.SliceExpr:
		if p.X == cur {
			return l.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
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
		if funID, ok := unwrapASTParen(p.Fun).(*ast.Ident); ok {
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
		callee := resolveCalledFunc(pkg, p)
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
		return l.isParamReadOnly(callee, argIdx)

	case *ast.BinaryExpr:
		return p.Op == token.EQL || p.Op == token.NEQ

	case *ast.RangeStmt:
		if p.X == cur {
			return true
		}
		if (p.Key == cur || p.Value == cur) && (p.Tok == token.ASSIGN || p.Tok == token.DEFINE) {
			_, isIdent := unwrapASTParen(cur).(*ast.Ident)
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
		l.ensureROIndex()
		return l.isReturnReadOnly(l.bodyToFunc[body], resIdx)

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
				if keyID, ok := unwrapASTParen(p.Key).(*ast.Ident); ok {
					if field, ok := pkg.TypesInfo.Uses[keyID].(*types.Var); ok && field.IsField() {
						if l.isFieldBackingReadOnly(field) {
							return true
						}
					}
				}
			}
		}
		return l.isContainerUseReadOnly(pkg, body, parents, compLit, make(map[*types.Var]bool), checkedVars)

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
				if l.isFieldBackingReadOnly(st.Field(eltIdx)) {
					return true
				}
			}
		}
		return l.isContainerUseReadOnly(pkg, body, parents, p, make(map[*types.Var]bool), checkedVars)

	default:
		return false
	}
}

func (l *lowerer) isValueProjectionReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr, checkedVars map[*types.Var]bool) bool {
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
			return l.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
		}
		return true
	case *ast.SelectorExpr:
		if p.X != cur {
			return true
		}
		if sel := pkg.TypesInfo.Selections[p]; sel != nil && sel.Kind() == types.MethodVal {
			if call, ok := unwrapParentParen(parents, p).(*ast.CallExpr); ok && unwrapASTParen(call.Fun) == p {
				if callee := resolveCalledFunc(pkg, call); callee != nil {
					if sig, ok := callee.Type().(*types.Signature); ok && sig.Recv() != nil {
						if _, isPtr := sig.Recv().Type().Underlying().(*types.Pointer); !isPtr {
							return true
						}
						return l.isParamReadOnly(callee, -1)
					}
				}
			}
			return false
		}
		if t := pkg.TypesInfo.TypeOf(cur); t != nil {
			switch t.Underlying().(type) {
			case *types.Pointer, *types.Slice:
				return true
			}
		}
		return l.isValueProjectionReadOnly(pkg, body, parents, p, checkedVars)
	case *ast.IndexExpr:
		if p.X != cur {
			return true
		}
		if t := pkg.TypesInfo.TypeOf(cur); t != nil {
			if _, isSlice := t.Underlying().(*types.Slice); isSlice {
				return true
			}
		}
		return l.isValueProjectionReadOnly(pkg, body, parents, p, checkedVars)
	case *ast.SliceExpr:
		if p.X != cur {
			return true
		}
		if t := pkg.TypesInfo.TypeOf(cur); t != nil {
			if _, isArr := t.Underlying().(*types.Array); isArr {
				return l.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
			}
		}
		return true
	default:
		return true
	}
}

func (l *lowerer) isParamReadOnly(fn *types.Func, paramIdx int) bool {
	if fn == nil {
		return false
	}
	key := paramReadOnlyKey{fn: fn, paramIdx: paramIdx}
	if ro, ok := l.paramReadOnlyMemo[key]; ok {
		return ro
	}
	if l.paramReadOnlyVisiting[key] {
		return false
	}
	if fn.Pkg() != nil {
		if isPkgSuffix(fn.Pkg().Path(), "/compress") {
			switch fn.Name() {
			case "ZX0Unpack", "ZX0UnpackString", "UFTCUnpack", "UFTCUnpackString":
				return paramIdx == 0
			}
		}
		if isPkgSuffix(fn.Pkg().Path(), "/internal/hal/reg") && fn.Name() == "StringDataAddr" {
			return paramIdx == 0
		}
	}
	entry, ok := l.funcDecls[fn]
	if !ok || entry.decl == nil || entry.decl.Body == nil || entry.decl.Type == nil {
		return false
	}
	if isIntrinsicFuncDecl(entry.pkg.PkgPath, fn.Name()) {
		return false
	}

	var paramVar *types.Var
	if paramIdx == -1 {
		if entry.decl.Recv != nil && len(entry.decl.Recv.List) > 0 && len(entry.decl.Recv.List[0].Names) > 0 {
			paramVar, _ = entry.pkg.TypesInfo.Defs[entry.decl.Recv.List[0].Names[0]].(*types.Var)
		}
		if paramVar == nil {
			l.paramReadOnlyMemo[key] = true
			return true
		}
	} else {
		paramVar = nthParamVarAST(entry.pkg, entry.decl.Type.Params, paramIdx)
		if paramVar == nil {
			l.paramReadOnlyMemo[key] = true
			return true
		}
	}

	l.paramReadOnlyVisiting[key] = true
	parents := buildASTParentMap(entry.decl.Body)
	ro := l.isLocalVarReadOnly(entry.pkg, entry.decl.Body, parents, paramVar, make(map[*types.Var]bool))
	delete(l.paramReadOnlyVisiting, key)
	l.paramReadOnlyMemo[key] = ro
	return ro
}

func nthParamVarAST(pkg *packages.Package, fl *ast.FieldList, targetIdx int) *types.Var {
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
