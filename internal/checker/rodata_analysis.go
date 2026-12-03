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
	"go/types"

	"golang.org/x/tools/go/packages"
)

type roASTSite struct {
	pkg     *packages.Package
	body    *ast.BlockStmt
	parents map[ast.Node]ast.Node
	expr    ast.Expr
}

func (c *checkerState) cachedParents(body *ast.BlockStmt) map[ast.Node]ast.Node {
	if body == nil {
		return nil
	}
	if p, ok := c.bodyParents[body]; ok {
		return p
	}
	p := buildParentMap(body)
	c.bodyParents[body] = p
	return p
}

func (c *checkerState) ensureROIndex() {
	if c.roIndexBuilt {
		return
	}
	c.roIndexBuilt = true
	c.funcCallSites = make(map[*types.Func][]roASTSite)
	c.funcEscaped = make(map[*types.Func]bool)
	c.fieldReadSites = make(map[*types.Var][]roASTSite)
	c.fieldEscaped = make(map[*types.Var]bool)

	var indexBlock func(*packages.Package, *ast.BlockStmt, map[ast.Node]ast.Node, ast.Node)
	indexBlock = func(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			if fl, isLit := n.(*ast.FuncLit); isLit {
				if fl.Body != nil {
					litParents := c.cachedParents(fl.Body)
					indexBlock(pkg, fl.Body, litParents, fl.Body)
				}
				return false
			}
			switch node := n.(type) {
			case *ast.Ident:
				if fn, ok := pkg.TypesInfo.Uses[node].(*types.Func); ok && fn != nil {
					if body == nil || parents == nil {
						c.funcEscaped[fn] = true
						return true
					}
					if call := directCallForIdent(parents, node); call != nil {
						c.funcCallSites[fn] = append(c.funcCallSites[fn], roASTSite{
							pkg:     pkg,
							body:    body,
							parents: parents,
							expr:    call,
						})
					} else {
						c.funcEscaped[fn] = true
					}
				}
			case *ast.SelectorExpr:
				if field, ok := pkg.TypesInfo.Uses[node.Sel].(*types.Var); ok && field != nil && field.IsField() {
					if isPtrOrSliceType(field.Type()) {
						if body == nil || parents == nil {
							c.fieldEscaped[field] = true
						} else {
							c.fieldReadSites[field] = append(c.fieldReadSites[field], roASTSite{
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

	for _, pkg := range c.res.Packages {
		if pkg.Types == nil || pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if d.Body != nil {
						if fn, ok := pkg.TypesInfo.Defs[d.Name].(*types.Func); ok && fn != nil {
							c.bodyToFunc[d.Body] = fn
						}
						parents := c.cachedParents(d.Body)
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

func (c *checkerState) isReturnReadOnly(fn *types.Func, resIdx int) bool {
	c.ensureROIndex()
	if fn == nil || resIdx < 0 {
		return false
	}
	key := paramKey{fn: fn, paramIdx: resIdx}
	if ro, ok := c.returnReadOnlyMemo[key]; ok {
		return ro
	}
	if c.returnReadOnlyVisiting[key] {
		return false
	}
	if c.funcEscaped[fn] {
		c.returnReadOnlyMemo[key] = false
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Results() == nil || resIdx >= sig.Results().Len() {
		c.returnReadOnlyMemo[key] = false
		return false
	}

	c.returnReadOnlyVisiting[key] = true
	ro := true
	numRes := sig.Results().Len()
	for _, site := range c.funcCallSites[fn] {
		if numRes == 1 {
			if !c.isExprUseReadOnly(site.pkg, site.body, site.parents, site.expr, make(map[*types.Var]bool)) {
				ro = false
				break
			}
			continue
		}
		// Multi-return: check LHS variable assigned at resIdx.
		cur := exprInsideParens(site.parents, site.expr)
		assign, ok := site.parents[cur].(*ast.AssignStmt)
		if !ok || len(assign.Rhs) != 1 || resIdx >= len(assign.Lhs) {
			ro = false
			break
		}
		lhs := unwrapParen(assign.Lhs[resIdx])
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
		if !c.isLocalVarReadOnly(site.pkg, site.body, site.parents, v, make(map[*types.Var]bool)) {
			ro = false
			break
		}
	}
	delete(c.returnReadOnlyVisiting, key)
	c.returnReadOnlyMemo[key] = ro
	return ro
}

func (c *checkerState) isFieldBackingReadOnly(field *types.Var) bool {
	c.ensureROIndex()
	if field == nil || !field.IsField() || !isPtrOrSliceType(field.Type()) {
		return false
	}
	if ro, ok := c.fieldReadOnlyMemo[field]; ok {
		return ro
	}
	if c.fieldReadOnlyVisiting[field] {
		return false
	}
	if c.fieldEscaped[field] {
		c.fieldReadOnlyMemo[field] = false
		return false
	}

	c.fieldReadOnlyVisiting[field] = true
	ro := true
	for _, site := range c.fieldReadSites[field] {
		cur := exprInsideParens(site.parents, site.expr)
		// Overwriting the slice/pointer header itself (s.Field = other) does not write to the backing array.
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
		if !c.isExprUseReadOnly(site.pkg, site.body, site.parents, site.expr, make(map[*types.Var]bool)) {
			ro = false
			break
		}
	}
	delete(c.fieldReadOnlyVisiting, field)
	c.fieldReadOnlyMemo[field] = ro
	return ro
}

func (c *checkerState) isContainerUseReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr, checkedContainers, checkedVars map[*types.Var]bool) bool {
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
			id, ok := unwrapParen(p.Lhs[i]).(*ast.Ident)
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
			return c.isLocalContainerReadOnly(pkg, body, parents, v, checkedContainers, checkedVars)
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
			return c.isLocalContainerReadOnly(pkg, body, parents, v, checkedContainers, checkedVars)
		}
		return false

	case *ast.IndexExpr:
		if p.X == cur {
			return c.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
		}
		return true

	case *ast.SelectorExpr:
		if p.X == cur {
			return c.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
		}
		return false

	case *ast.SliceExpr:
		if p.X == cur {
			return c.isContainerUseReadOnly(pkg, body, parents, p, checkedContainers, checkedVars)
		}
		return true

	case *ast.RangeStmt:
		if p.X != cur {
			return false
		}
		if p.Value == nil {
			return true
		}
		id, ok := unwrapParen(p.Value).(*ast.Ident)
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

	case *ast.CallExpr:
		if funID, ok := unwrapParen(p.Fun).(*ast.Ident); ok {
			if b, isBuiltin := pkg.TypesInfo.Uses[funID].(*types.Builtin); isBuiltin {
				return b.Name() == "len" || b.Name() == "cap"
			}
		}
		return false

	default:
		return false
	}
}

func (c *checkerState) isLocalContainerReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, v *types.Var, checkedContainers, checkedVars map[*types.Var]bool) bool {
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
		if !c.isContainerUseReadOnly(pkg, body, parents, id, checkedContainers, checkedVars) {
			readOnly = false
			return false
		}
		return true
	})
	return readOnly
}
