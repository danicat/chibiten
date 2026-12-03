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
	"go/types"

	"golang.org/x/tools/go/packages"
)

type roASTSite struct {
	pkg     *packages.Package
	body    *ast.BlockStmt
	parents map[ast.Node]ast.Node
	expr    ast.Expr
}

func (l *lowerer) cachedParents(body *ast.BlockStmt) map[ast.Node]ast.Node {
	if body == nil {
		return nil
	}
	if p, ok := l.bodyParents[body]; ok {
		return p
	}
	p := buildASTParentMap(body)
	l.bodyParents[body] = p
	return p
}

func (l *lowerer) ensureROIndex() {
	if l.roIndexBuilt {
		return
	}
	l.roIndexBuilt = true
	l.funcCallSites = make(map[*types.Func][]roASTSite)
	l.funcEscaped = make(map[*types.Func]bool)
	l.fieldReadSites = make(map[*types.Var][]roASTSite)
	l.fieldEscaped = make(map[*types.Var]bool)

	var indexBlock func(*packages.Package, *ast.BlockStmt, map[ast.Node]ast.Node, ast.Node)
	indexBlock = func(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			if fl, isLit := n.(*ast.FuncLit); isLit {
				if fl.Body != nil {
					litParents := l.cachedParents(fl.Body)
					indexBlock(pkg, fl.Body, litParents, fl.Body)
				}
				return false
			}
			switch node := n.(type) {
			case *ast.Ident:
				if fn, ok := pkg.TypesInfo.Uses[node].(*types.Func); ok && fn != nil {
					if body == nil || parents == nil {
						l.funcEscaped[fn] = true
						return true
					}
					if call := directCallForIdent(parents, node); call != nil {
						l.funcCallSites[fn] = append(l.funcCallSites[fn], roASTSite{
							pkg:     pkg,
							body:    body,
							parents: parents,
							expr:    call,
						})
					} else {
						l.funcEscaped[fn] = true
					}
				}
			case *ast.SelectorExpr:
				if field, ok := pkg.TypesInfo.Uses[node.Sel].(*types.Var); ok && field != nil && field.IsField() {
					if isPtrOrSliceType(field.Type()) {
						if body == nil || parents == nil {
							l.fieldEscaped[field] = true
						} else {
							l.fieldReadSites[field] = append(l.fieldReadSites[field], roASTSite{
								pkg:     pkg,
								body:    body,
								parents: parents,
								expr:    node,
							})
						}
					}
				}
			}
			return true
		})
	}

	for _, pkg := range l.pkgs {
		if pkg.Types == nil || pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if d.Body != nil {
						if fn, ok := pkg.TypesInfo.Defs[d.Name].(*types.Func); ok && fn != nil {
							l.bodyToFunc[d.Body] = fn
						}
						parents := l.cachedParents(d.Body)
						indexBlock(pkg, d.Body, parents, d.Body)
					}
				case *ast.GenDecl:
					indexBlock(pkg, nil, nil, d)
				}
			}
		}
	}
}

func isPtrOrSliceType(t types.Type) bool {
	if t == nil {
		return false
	}
	switch t.Underlying().(type) {
	case *types.Pointer, *types.Slice:
		return true
	default:
		return false
	}
}

func directCallForIdent(parents map[ast.Node]ast.Node, id *ast.Ident) *ast.CallExpr {
	cur := exprInsideParens(parents, id)
	p := parents[cur]
	if call, ok := p.(*ast.CallExpr); ok && call.Fun == cur {
		return call
	}
	if sel, ok := p.(*ast.SelectorExpr); ok && sel.Sel == id {
		selCur := exprInsideParens(parents, sel)
		if call, ok := parents[selCur].(*ast.CallExpr); ok && call.Fun == selCur {
			return call
		}
	}
	return nil
}

func (l *lowerer) isReturnReadOnly(fn *types.Func, resIdx int) bool {
	l.ensureROIndex()
	if fn == nil || resIdx < 0 {
		return false
	}
	key := paramReadOnlyKey{fn: fn, paramIdx: resIdx}
	if ro, ok := l.returnReadOnlyMemo[key]; ok {
		return ro
	}
	if l.returnReadOnlyVisiting[key] {
		return false
	}
	if l.funcEscaped[fn] {
		l.returnReadOnlyMemo[key] = false
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Results() == nil || resIdx >= sig.Results().Len() {
		l.returnReadOnlyMemo[key] = false
		return false
	}

	l.returnReadOnlyVisiting[key] = true
	ro := true
	numRes := sig.Results().Len()
	for _, site := range l.funcCallSites[fn] {
		if numRes == 1 {
			if !l.isExprUseReadOnly(site.pkg, site.body, site.parents, site.expr, make(map[*types.Var]bool)) {
				ro = false
				break
			}
			continue
		}
		cur := exprInsideParens(site.parents, site.expr)
		assign, ok := site.parents[cur].(*ast.AssignStmt)
		if !ok || len(assign.Rhs) != 1 || resIdx >= len(assign.Lhs) {
			ro = false
			break
		}
		lhs := unwrapASTParen(assign.Lhs[resIdx])
		id, ok := lhs.(*ast.Ident)
		if !ok {
			ro = false
			break
		}
		if id.Name == "_" {
			continue
		}
		v, _ := site.pkg.TypesInfo.Defs[id].(*types.Var)
		if v == nil {
			v, _ = site.pkg.TypesInfo.Uses[id].(*types.Var)
		}
		if v == nil || v.IsField() || isPackageVar(v) || v.Pos() < site.body.Pos() || v.Pos() > site.body.End() {
			ro = false
			break
		}
		if !l.isLocalVarReadOnly(site.pkg, site.body, site.parents, v, make(map[*types.Var]bool)) {
			ro = false
			break
		}
	}
	delete(l.returnReadOnlyVisiting, key)
	l.returnReadOnlyMemo[key] = ro
	return ro
}

func (l *lowerer) isFieldBackingReadOnly(field *types.Var) bool {
	l.ensureROIndex()
	if field == nil || !field.IsField() || !isPtrOrSliceType(field.Type()) {
		return false
	}
	if ro, ok := l.fieldReadOnlyMemo[field]; ok {
		return ro
	}
	if l.fieldReadOnlyVisiting[field] {
		return false
	}
	if l.fieldEscaped[field] {
		l.fieldReadOnlyMemo[field] = false
		return false
	}

	l.fieldReadOnlyVisiting[field] = true
	ro := true
	for _, site := range l.fieldReadSites[field] {
		cur := exprInsideParens(site.parents, site.expr)
		if assign, ok := site.parents[cur].(*ast.AssignStmt); ok {
			isHeaderAssign := false
			for _, lhs := range assign.Lhs {
				if lhs == cur {
					isHeaderAssign = true
					break
				}
			}
			if isHeaderAssign {
				continue
			}
		}
		if !l.isExprUseReadOnly(site.pkg, site.body, site.parents, site.expr, make(map[*types.Var]bool)) {
			ro = false
			break
		}
	}
	delete(l.fieldReadOnlyVisiting, field)
	l.fieldReadOnlyMemo[field] = ro
	return ro
}

func (l *lowerer) isContainerUseReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr, checkedContainers, checkedVars map[*types.Var]bool) bool {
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
			id, ok := unwrapASTParen(p.Lhs[i]).(*ast.Ident)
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
			return l.isLocalContainerReadOnly(pkg, body, parents, v, checkedContainers, checkedVars)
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
			return l.isLocalContainerReadOnly(pkg, body, parents, v, checkedContainers, checkedVars)
		}
		return false

	case *ast.IndexExpr:
		if p.X == cur {
			return l.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
		}
		return true

	case *ast.SelectorExpr:
		if p.X == cur {
			return l.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
		}
		return false

	case *ast.SliceExpr:
		if p.X == cur {
			return l.isContainerUseReadOnly(pkg, body, parents, p, checkedContainers, checkedVars)
		}
		return true

	case *ast.RangeStmt:
		if p.X != cur {
			return false
		}
		if p.Value == nil {
			return true
		}
		id, ok := unwrapASTParen(p.Value).(*ast.Ident)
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

	case *ast.CallExpr:
		if funID, ok := unwrapASTParen(p.Fun).(*ast.Ident); ok {
			if b, isBuiltin := pkg.TypesInfo.Uses[funID].(*types.Builtin); isBuiltin {
				return b.Name() == "len" || b.Name() == "cap"
			}
		}
		return false

	default:
		return false
	}
}

func (l *lowerer) isLocalContainerReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, v *types.Var, checkedContainers, checkedVars map[*types.Var]bool) bool {
	if v == nil {
		return false
	}
	if checkedContainers[v] {
		return true
	}
	checkedContainers[v] = true

	readOnly := true
	ast.Inspect(body, func(n ast.Node) bool {
		if !readOnly || n == nil {
			return false
		}
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		id, ok := n.(*ast.Ident)
		if !ok || pkg.TypesInfo.Uses[id] != v {
			return true
		}
		if !l.isContainerUseReadOnly(pkg, body, parents, id, checkedContainers, checkedVars) {
			readOnly = false
			return false
		}
		return true
	})
	return readOnly
}
