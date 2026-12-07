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

// Package analysis provides shared interprocedural read-only / .rodata AST
// analysis used by both internal/checker and internal/ir.
package analysis

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/packages"
)

// ASTSite records one indexed AST expression site inside a function body.
type ASTSite struct {
	Pkg     *packages.Package
	Body    *ast.BlockStmt
	Parents map[ast.Node]ast.Node
	Expr    ast.Expr
}

type returnKey struct {
	fn  *types.Func
	idx int
}

// ROAnalyzer indexes call sites and struct-field read sites across a package
// graph to determine whether function returns, struct backing fields, and
// local container bindings are strictly read-only (.rodata-eligible).
type ROAnalyzer struct {
	pkgs               []*packages.Package
	isExprUseReadOnly  func(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr, checkedVars map[*types.Var]bool) bool
	isLocalVarReadOnly func(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, v *types.Var, checkedVars map[*types.Var]bool) bool

	built                  bool
	bodyParents            map[*ast.BlockStmt]map[ast.Node]ast.Node
	bodyToFunc             map[*ast.BlockStmt]*types.Func
	funcCallSites          map[*types.Func][]ASTSite
	funcEscaped            map[*types.Func]bool
	fieldReadSites         map[*types.Var][]ASTSite
	fieldEscaped           map[*types.Var]bool
	returnReadOnlyMemo     map[returnKey]bool
	returnReadOnlyVisiting map[returnKey]bool
	fieldReadOnlyMemo      map[*types.Var]bool
	fieldReadOnlyVisiting  map[*types.Var]bool
}

// NewROAnalyzer creates a shared read-only analyzer over pkgs.
func NewROAnalyzer(
	pkgs []*packages.Package,
	isExprUseReadOnly func(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr, checkedVars map[*types.Var]bool) bool,
	isLocalVarReadOnly func(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, v *types.Var, checkedVars map[*types.Var]bool) bool,
) *ROAnalyzer {
	return &ROAnalyzer{
		pkgs:                   pkgs,
		isExprUseReadOnly:      isExprUseReadOnly,
		isLocalVarReadOnly:     isLocalVarReadOnly,
		bodyParents:            make(map[*ast.BlockStmt]map[ast.Node]ast.Node),
		bodyToFunc:             make(map[*ast.BlockStmt]*types.Func),
		returnReadOnlyMemo:     make(map[returnKey]bool),
		returnReadOnlyVisiting: make(map[returnKey]bool),
		fieldReadOnlyMemo:      make(map[*types.Var]bool),
		fieldReadOnlyVisiting:  make(map[*types.Var]bool),
	}
}

// BuildParentMap builds a child->parent AST node map rooted at root.
func BuildParentMap(root ast.Node) map[ast.Node]ast.Node {
	parents := make(map[ast.Node]ast.Node)
	var stack []ast.Node
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			return false
		}
		if len(stack) > 0 {
			parents[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
		return true
	})
	return parents
}

// CachedParents returns a cached child->parent AST map for body.
func (a *ROAnalyzer) CachedParents(body *ast.BlockStmt) map[ast.Node]ast.Node {
	if body == nil {
		return nil
	}
	if p, ok := a.bodyParents[body]; ok {
		return p
	}
	p := BuildParentMap(body)
	a.bodyParents[body] = p
	return p
}

// BodyFunc returns the *types.Func owning body (after ensuring the index is built).
func (a *ROAnalyzer) BodyFunc(body *ast.BlockStmt) *types.Func {
	a.EnsureIndex()
	return a.bodyToFunc[body]
}

// EnsureIndex lazily indexes all call sites and field reads across a.pkgs.
func (a *ROAnalyzer) EnsureIndex() {
	if a.built {
		return
	}
	a.built = true
	a.funcCallSites = make(map[*types.Func][]ASTSite)
	a.funcEscaped = make(map[*types.Func]bool)
	a.fieldReadSites = make(map[*types.Var][]ASTSite)
	a.fieldEscaped = make(map[*types.Var]bool)

	var indexBlock func(*packages.Package, *ast.BlockStmt, map[ast.Node]ast.Node, ast.Node)
	indexBlock = func(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			if fl, isLit := n.(*ast.FuncLit); isLit {
				if fl.Body != nil {
					litParents := a.CachedParents(fl.Body)
					indexBlock(pkg, fl.Body, litParents, fl.Body)
				}
				return false
			}
			switch node := n.(type) {
			case *ast.Ident:
				if fn, ok := pkg.TypesInfo.Uses[node].(*types.Func); ok && fn != nil {
					if body == nil || parents == nil {
						a.funcEscaped[fn] = true
						return true
					}
					if call := directCallForIdent(parents, node); call != nil {
						a.funcCallSites[fn] = append(a.funcCallSites[fn], ASTSite{
							Pkg:     pkg,
							Body:    body,
							Parents: parents,
							Expr:    call,
						})
					} else {
						a.funcEscaped[fn] = true
					}
				}
			case *ast.SelectorExpr:
				if field, ok := pkg.TypesInfo.Uses[node.Sel].(*types.Var); ok && field != nil && field.IsField() {
					if isPtrOrSliceType(field.Type()) {
						if body == nil || parents == nil {
							a.fieldEscaped[field] = true
						} else {
							a.fieldReadSites[field] = append(a.fieldReadSites[field], ASTSite{
								Pkg:     pkg,
								Body:    body,
								Parents: parents,
								Expr:    node,
							})
						}
					}
				}
			}
			return true
		})
	}

	for _, pkg := range a.pkgs {
		if pkg.Types == nil || pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					if d.Body != nil {
						if fn, ok := pkg.TypesInfo.Defs[d.Name].(*types.Func); ok && fn != nil {
							a.bodyToFunc[d.Body] = fn
						}
						parents := a.CachedParents(d.Body)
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

func isPackageVar(v *types.Var) bool {
	if v == nil || v.Pkg() == nil {
		return false
	}
	return v.Parent() == v.Pkg().Scope()
}

func unwrapParen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

func exprInsideParens(parents map[ast.Node]ast.Node, e ast.Expr) ast.Expr {
	cur := e
	for {
		p, ok := parents[cur].(*ast.ParenExpr)
		if !ok {
			return cur
		}
		cur = p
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

// IsReturnReadOnly reports whether every call site uses return value resIdx of fn read-only.
func (a *ROAnalyzer) IsReturnReadOnly(fn *types.Func, resIdx int) bool {
	a.EnsureIndex()
	if fn == nil || resIdx < 0 {
		return false
	}
	key := returnKey{fn: fn, idx: resIdx}
	if ro, ok := a.returnReadOnlyMemo[key]; ok {
		return ro
	}
	if a.returnReadOnlyVisiting[key] {
		return false
	}
	if a.funcEscaped[fn] {
		a.returnReadOnlyMemo[key] = false
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Results() == nil || resIdx >= sig.Results().Len() {
		a.returnReadOnlyMemo[key] = false
		return false
	}

	a.returnReadOnlyVisiting[key] = true
	ro := true
	numRes := sig.Results().Len()
	for _, site := range a.funcCallSites[fn] {
		if numRes == 1 {
			if !a.isExprUseReadOnly(site.Pkg, site.Body, site.Parents, site.Expr, make(map[*types.Var]bool)) {
				ro = false
				break
			}
			continue
		}
		cur := exprInsideParens(site.Parents, site.Expr)
		assign, ok := site.Parents[cur].(*ast.AssignStmt)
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
		v, _ := site.Pkg.TypesInfo.Defs[id].(*types.Var)
		if v == nil {
			v, _ = site.Pkg.TypesInfo.Uses[id].(*types.Var)
		}
		if v == nil || v.IsField() || isPackageVar(v) || v.Pos() < site.Body.Pos() || v.Pos() > site.Body.End() {
			ro = false
			break
		}
		if !a.isLocalVarReadOnly(site.Pkg, site.Body, site.Parents, v, make(map[*types.Var]bool)) {
			ro = false
			break
		}
	}
	delete(a.returnReadOnlyVisiting, key)
	a.returnReadOnlyMemo[key] = ro
	return ro
}

// IsFieldBackingReadOnly reports whether every read of pointer/slice struct field uses its backing storage read-only.
func (a *ROAnalyzer) IsFieldBackingReadOnly(field *types.Var) bool {
	a.EnsureIndex()
	if field == nil || !field.IsField() || !isPtrOrSliceType(field.Type()) {
		return false
	}
	if ro, ok := a.fieldReadOnlyMemo[field]; ok {
		return ro
	}
	if a.fieldReadOnlyVisiting[field] {
		return false
	}
	if a.fieldEscaped[field] {
		a.fieldReadOnlyMemo[field] = false
		return false
	}

	a.fieldReadOnlyVisiting[field] = true
	ro := true
	for _, site := range a.fieldReadSites[field] {
		cur := exprInsideParens(site.Parents, site.Expr)
		if assign, ok := site.Parents[cur].(*ast.AssignStmt); ok {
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
		if !a.isExprUseReadOnly(site.Pkg, site.Body, site.Parents, site.Expr, make(map[*types.Var]bool)) {
			ro = false
			break
		}
	}
	delete(a.fieldReadOnlyVisiting, field)
	a.fieldReadOnlyMemo[field] = ro
	return ro
}

// IsContainerUseReadOnly reports whether an expression referencing a container is used read-only.
func (a *ROAnalyzer) IsContainerUseReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr, checkedContainers, checkedVars map[*types.Var]bool) bool {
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
			return a.IsLocalContainerReadOnly(pkg, body, parents, v, checkedContainers, checkedVars)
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
			return a.IsLocalContainerReadOnly(pkg, body, parents, v, checkedContainers, checkedVars)
		}
		return false

	case *ast.IndexExpr:
		if p.X == cur {
			return a.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
		}
		return true

	case *ast.SelectorExpr:
		if p.X == cur {
			return a.isExprUseReadOnly(pkg, body, parents, p, checkedVars)
		}
		return false

	case *ast.SliceExpr:
		if p.X == cur {
			return a.IsContainerUseReadOnly(pkg, body, parents, p, checkedContainers, checkedVars)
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
		return a.isLocalVarReadOnly(pkg, body, parents, v, checkedVars)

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

// IsLocalContainerReadOnly reports whether local container variable v is used read-only throughout body.
func (a *ROAnalyzer) IsLocalContainerReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, v *types.Var, checkedContainers, checkedVars map[*types.Var]bool) bool {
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
		if !a.IsContainerUseReadOnly(pkg, body, parents, id, checkedContainers, checkedVars) {
			readOnly = false
			return false
		}
		return true
	})
	return readOnly
}
