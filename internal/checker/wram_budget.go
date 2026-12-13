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
	"github.com/danicat/chibiten/internal/ir"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

func (c *checkerState) checkWRAMBudget(pkgs []*packages.Package) {
	var mainFn *types.Func
	var mainPkg *packages.Package
	for _, pkg := range pkgs {
		if pkg.Name == "main" {
			mainPkg = pkg
			if obj, ok := pkg.Types.Scope().Lookup("main").(*types.Func); ok {
				mainFn = obj
				break
			}
		}
	}

	liveVars, liveNodes := c.computeLiveWRAMVars(pkgs, mainFn)

	var staticDataBytes uint32
	var staticBSSBytes uint32
	var totalOverlayRaw uint32
	overlaySlots := make(map[string]map[string]uint32)
	var symbols []WRAMSymbol
	var spillWarnings []WRAMSpillWarning

	for _, pkg := range pkgs {
		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			v, ok := scope.Lookup(name).(*types.Var)
			if !ok || c.embedVars[v] || (c.staticInitVars[v] && !c.writtenVars[v]) {
				continue
			}
			if liveVars != nil && !liveVars[v] {
				continue
			}
			sz := estimateGoTypeSize(v.Type())
			seg := ".bss"
			if c.hasInitExprVars[v] && (c.nonZeroInitVars[v] || !c.staticInitVars[v]) {
				seg = ".data"
			}
			ov, isOverlay := c.res.OverlayVars[v]
			if isOverlay {
				totalOverlayRaw += sz
				if overlaySlots[ov.Group] == nil {
					overlaySlots[ov.Group] = make(map[string]uint32)
				}
				overlaySlots[ov.Group][ov.Slot] += sz
			} else if seg == ".data" {
				staticDataBytes += sz
			} else {
				staticBSSBytes += sz
			}

			spilled := c.staticInitVars[v] && c.writtenVars[v] && !c.directWrittenVars[v] && c.addrTakenVars[v]
			varPos := pkg.Fset.Position(v.Pos())
			if spilled && sz > 64 {
				addrPos := c.unsafeAddrPos[v]
				if addrPos.Filename == "" {
					addrPos = c.addrTakenPos[v]
				}
				spillWarnings = append(spillWarnings, WRAMSpillWarning{
					Pkg:     pkg.PkgPath,
					Name:    v.Name(),
					Bytes:   sz,
					Pos:     varPos,
					AddrPos: addrPos,
				})
			}

			symbols = append(symbols, WRAMSymbol{
				Pkg:               pkg.PkgPath,
				Name:              v.Name(),
				Bytes:             sz,
				Segment:           seg,
				OverlayGroup:      ov.Group,
				OverlaySlot:       ov.Slot,
				SpilledFromRodata: spilled,
				Pos:               varPos,
			})
		}
	}

	for _, alloc := range c.containerAllocs {
		if liveNodes != nil && !liveNodes[alloc.node] {
			continue
		}
		staticBSSBytes += alloc.bytes
		symbols = append(symbols, WRAMSymbol{
			Pkg:     alloc.pkg.PkgPath,
			Name:    alloc.name,
			Bytes:   alloc.bytes,
			Segment: ".bss",
			Pos:     alloc.pos,
		})
	}

	var totalOverlayMax uint32
	for _, slots := range overlaySlots {
		var groupMax uint32
		for _, slotBytes := range slots {
			if slotBytes > groupMax {
				groupMax = slotBytes
			}
		}
		totalOverlayMax += groupMax
	}
	overlaySavedBytes := totalOverlayRaw - totalOverlayMax
	staticBSSBytes += totalOverlayMax
	staticRAM := staticDataBytes + staticBSSBytes

	sort.Slice(symbols, func(i, j int) bool {
		if symbols[i].Bytes != symbols[j].Bytes {
			return symbols[i].Bytes > symbols[j].Bytes
		}
		if symbols[i].Pkg != symbols[j].Pkg {
			return symbols[i].Pkg < symbols[j].Pkg
		}
		return symbols[i].Name < symbols[j].Name
	})
	sort.Slice(spillWarnings, func(i, j int) bool {
		if spillWarnings[i].Bytes != spillWarnings[j].Bytes {
			return spillWarnings[i].Bytes > spillWarnings[j].Bytes
		}
		if spillWarnings[i].Pkg != spillWarnings[j].Pkg {
			return spillWarnings[i].Pkg < spillWarnings[j].Pkg
		}
		return spillWarnings[i].Name < spillWarnings[j].Name
	})

	// Estimate worst-case call stack depth over acyclic call graph, including local variable frames.
	var maxStack uint32
	var topStackFrames []StackFrameProfile
	var maxStackPath []string
	if mainFn != nil {
		selfCostCache := make(map[*types.Func]uint32)
		calcSelfCost := func(fn *types.Func) uint32 {
			if cost, ok := selfCostCache[fn]; ok {
				return cost
			}
			self := uint32(32) // LINK/UNLK + saved registers estimate
			if sig, ok := fn.Type().(*types.Signature); ok && sig.Params() != nil {
				for i := 0; i < sig.Params().Len(); i++ {
					self += ir.EvenSize(estimateGoTypeSize(sig.Params().At(i).Type()))
				}
			}
			if entry, ok := c.funcASTs[fn]; ok && entry.decl != nil && entry.decl.Body != nil && entry.pkg != nil && entry.pkg.TypesInfo != nil {
				seenLocals := make(map[*types.Var]bool)
				ast.Inspect(entry.decl.Body, func(n ast.Node) bool {
					if n == nil {
						return false
					}
					if _, isLit := n.(*ast.FuncLit); isLit {
						return false
					}
					id, ok := n.(*ast.Ident)
					if !ok {
						return true
					}
					v, ok := entry.pkg.TypesInfo.Defs[id].(*types.Var)
					if !ok || v == nil || v.IsField() || isPackageVar(v) || seenLocals[v] {
						return true
					}
					seenLocals[v] = true
					self += ir.EvenSize(estimateGoTypeSize(v.Type()))
					return true
				})
			}
			selfCostCache[fn] = self
			return self
		}

		memo := make(map[*types.Func]uint32)
		bestChild := make(map[*types.Func]*types.Func)
		visiting := make(map[*types.Func]bool)
		var stackCost func(*types.Func) uint32
		stackCost = func(fn *types.Func) uint32 {
			if cost, ok := memo[fn]; ok {
				return cost
			}
			if visiting[fn] {
				return 0
			}
			visiting[fn] = true
			self := calcSelfCost(fn)
			var childMax uint32
			var best *types.Func
			for _, edge := range c.res.CallGraph[fn] {
				if sub := stackCost(edge.Callee); sub > childMax {
					childMax = sub
					best = edge.Callee
				}
			}
			visiting[fn] = false
			memo[fn] = self + childMax
			if best != nil {
				bestChild[fn] = best
			}
			return memo[fn]
		}
		maxStack = stackCost(mainFn)

		// Trace worst-case call chain from mainFn.
		seenPath := make(map[*types.Func]bool)
		for cur := mainFn; cur != nil && !seenPath[cur]; cur = bestChild[cur] {
			seenPath[cur] = true
			name := cur.Name()
			if cur.Pkg() != nil {
				name = cur.Pkg().Name() + "." + name
			}
			maxStackPath = append(maxStackPath, fmt.Sprintf("%s(%dB)", name, calcSelfCost(cur)))
		}

		// Rank reachable functions by self stack frame bytes.
		for fn, total := range memo {
			pkgPath := ""
			if fn.Pkg() != nil {
				pkgPath = fn.Pkg().Path()
			}
			var pos token.Position
			if entry, ok := c.funcASTs[fn]; ok && entry.pkg != nil && entry.pkg.Fset != nil {
				pos = entry.pkg.Fset.Position(fn.Pos())
			}
			topStackFrames = append(topStackFrames, StackFrameProfile{
				Pkg:        pkgPath,
				Name:       fn.Name(),
				SelfBytes:  calcSelfCost(fn),
				TotalBytes: total,
				Pos:        pos,
			})
		}
		sort.Slice(topStackFrames, func(i, j int) bool {
			if topStackFrames[i].SelfBytes != topStackFrames[j].SelfBytes {
				return topStackFrames[i].SelfBytes > topStackFrames[j].SelfBytes
			}
			if topStackFrames[i].TotalBytes != topStackFrames[j].TotalBytes {
				return topStackFrames[i].TotalBytes > topStackFrames[j].TotalBytes
			}
			return topStackFrames[i].Name < topStackFrames[j].Name
		})
		if len(topStackFrames) > 10 {
			topStackFrames = topStackFrames[:10]
		}
	}

	c.res.EstWRAMBytes = staticRAM + maxStack
	c.res.WRAMProfile = WRAMProfile{
		StaticDataBytes:   staticDataBytes,
		StaticBSSBytes:    staticBSSBytes,
		OverlaySavedBytes: overlaySavedBytes,
		EstStackBytes:     maxStack,
		EstTotalBytes:     c.res.EstWRAMBytes,
		BudgetBytes:       c.wramBudget,
		Symbols:           symbols,
		SpillWarnings:     spillWarnings,
		TopStackFrames:    topStackFrames,
		MaxStackPath:      maxStackPath,
	}
	if c.res.EstWRAMBytes > c.wramBudget {
		pos := token.Position{Filename: "<wram>", Line: 1, Column: 1}
		if mainPkg != nil && len(mainPkg.GoFiles) > 0 {
			pos.Filename = mainPkg.GoFiles[0]
		}
		c.res.Diagnostics = append(c.res.Diagnostics, Diagnostic{
			Code:    CHB032,
			Pos:     pos,
			Message: fmt.Sprintf("estimated static WRAM + stack footprint (%d bytes) exceeds target budget (%d bytes)", c.res.EstWRAMBytes, c.wramBudget),
		})
	}
}

func isBoolType(t types.Type) bool {
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.Bool
}

func isMDPkg(pkgPath string) bool {
	return pkgPath == "github.com/danicat/chibiten/internal/hal/md" || strings.HasSuffix(pkgPath, "/internal/hal/md")
}

func isDirectPackageVarExpr(pkg *packages.Package, e ast.Expr, target *types.Var) bool {
	switch ex := unwrapParen(e).(type) {
	case *ast.Ident:
		return pkg.TypesInfo.Uses[ex] == target
	case *ast.SelectorExpr:
		return pkg.TypesInfo.Selections[ex] == nil && pkg.TypesInfo.Uses[ex.Sel] == target
	}
	return false
}

func evalStaticBool(pkg *packages.Package, expr ast.Expr, foldedFalse map[*types.Var]bool) (bool, bool) {
	if expr == nil {
		return false, false
	}
	expr = unwrapParen(expr)
	if tv, ok := pkg.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.Bool {
		return constant.BoolVal(tv.Value), true
	}
	switch ex := expr.(type) {
	case *ast.Ident:
		if v, ok := pkg.TypesInfo.Uses[ex].(*types.Var); ok && foldedFalse[v] {
			return false, true
		}
	case *ast.SelectorExpr:
		if pkg.TypesInfo.Selections[ex] == nil {
			if v, ok := pkg.TypesInfo.Uses[ex.Sel].(*types.Var); ok && foldedFalse[v] {
				return false, true
			}
		}
	case *ast.UnaryExpr:
		if ex.Op == token.NOT {
			if v, ok := evalStaticBool(pkg, ex.X, foldedFalse); ok {
				return !v, true
			}
		}
	case *ast.BinaryExpr:
		switch ex.Op {
		case token.LAND:
			lv, lok := evalStaticBool(pkg, ex.X, foldedFalse)
			if lok && !lv {
				return false, true
			}
			rv, rok := evalStaticBool(pkg, ex.Y, foldedFalse)
			if lok && lv && rok {
				return rv, true
			}
		case token.LOR:
			lv, lok := evalStaticBool(pkg, ex.X, foldedFalse)
			if lok && lv {
				return true, true
			}
			rv, rok := evalStaticBool(pkg, ex.Y, foldedFalse)
			if lok && !lv && rok {
				return rv, true
			}
		}
	}
	return false, false
}

func blockEndsInReturn(b *ast.BlockStmt) bool {
	if b == nil || len(b.List) == 0 {
		return false
	}
	_, isRet := b.List[len(b.List)-1].(*ast.ReturnStmt)
	return isRet
}

func (c *checkerState) computeLiveWRAMVars(pkgs []*packages.Package, mainFn *types.Func) (map[*types.Var]bool, map[ast.Node]bool) {
	if mainFn == nil {
		return nil, nil
	}

	var initFuncs []*types.Func
	var hblankISRFn *types.Func
	for fn := range c.funcASTs {
		if fn.Pkg() != nil && isMDPkg(fn.Pkg().Path()) && fn.Name() == "HBlankISR" {
			hblankISRFn = fn
		}
		if fn.Name() == "init" {
			if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() == nil {
				initFuncs = append(initFuncs, fn)
			}
		}
	}

	foldedFalse := make(map[*types.Var]bool)
	for _, pkg := range pkgs {
		if pkg.Types == nil {
			continue
		}
		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			v, ok := scope.Lookup(name).(*types.Var)
			if !ok || !isBoolType(v.Type()) || c.embedVars[v] || c.nonZeroInitVars[v] {
				continue
			}
			if !c.hasInitExprVars[v] || c.staticInitVars[v] {
				foldedFalse[v] = true
			}
		}
	}

	for {
		disqualified := make(map[*types.Var]bool)
		liveVars := make(map[*types.Var]bool)
		liveNodes := make(map[ast.Node]bool)
		visitedFuncs := make(map[*types.Func]bool)
		visitedInits := make(map[*types.Var]bool)
		var funcQueue []*types.Func
		var varQueue []*types.Var

		var enqueueFunc func(*types.Func)
		enqueueFunc = func(fn *types.Func) {
			if fn == nil || visitedFuncs[fn] {
				return
			}
			visitedFuncs[fn] = true
			funcQueue = append(funcQueue, fn)
			if hblankISRFn != nil && fn.Pkg() != nil && isMDPkg(fn.Pkg().Path()) {
				switch fn.Name() {
				case "EnableHInt", "SetHIntCounter", "SetHBlankSplits", "SetHBlankCallback", "ArmHBlankFrame":
					enqueueFunc(hblankISRFn)
				}
			}
		}

		markLiveVar := func(v *types.Var) {
			if v == nil || liveVars[v] {
				return
			}
			liveVars[v] = true
			varQueue = append(varQueue, v)
		}

		disqualifyVar := func(v *types.Var) {
			if foldedFalse[v] {
				disqualified[v] = true
			}
			markLiveVar(v)
		}

		var walkStmt func(*packages.Package, *types.Func, ast.Stmt) bool
		var walkExpr func(*packages.Package, *types.Func, ast.Expr)

		walkExpr = func(pkg *packages.Package, caller *types.Func, expr ast.Expr) {
			if expr == nil {
				return
			}
			if _, known := evalStaticBool(pkg, expr, foldedFalse); known {
				return
			}
			switch ex := expr.(type) {
			case *ast.ParenExpr:
				walkExpr(pkg, caller, ex.X)
			case *ast.Ident:
				if obj := pkg.TypesInfo.Uses[ex]; obj != nil {
					if v, ok := obj.(*types.Var); ok && isPackageVar(v) {
						markLiveVar(v)
					} else if fn, ok := obj.(*types.Func); ok {
						enqueueFunc(fn)
					}
				}
			case *ast.SelectorExpr:
				if sel := pkg.TypesInfo.Selections[ex]; sel != nil {
					if fn, ok := sel.Obj().(*types.Func); ok && (sel.Kind() == types.MethodExpr || sel.Kind() == types.MethodVal) {
						enqueueFunc(fn)
					}
					walkExpr(pkg, caller, ex.X)
				} else if obj := pkg.TypesInfo.Uses[ex.Sel]; obj != nil {
					if v, ok := obj.(*types.Var); ok && isPackageVar(v) {
						markLiveVar(v)
					} else if fn, ok := obj.(*types.Func); ok {
						enqueueFunc(fn)
					}
				}
			case *ast.UnaryExpr:
				if ex.Op == token.AND {
					if v := rootPackageVar(pkg, ex.X, false); v != nil && foldedFalse[v] {
						disqualifyVar(v)
					}
				}
				walkExpr(pkg, caller, ex.X)
			case *ast.BinaryExpr:
				walkExpr(pkg, caller, ex.X)
				walkExpr(pkg, caller, ex.Y)
			case *ast.IndexExpr:
				walkExpr(pkg, caller, ex.X)
				walkExpr(pkg, caller, ex.Index)
			case *ast.IndexListExpr:
				walkExpr(pkg, caller, ex.X)
				for _, idx := range ex.Indices {
					walkExpr(pkg, caller, idx)
				}
			case *ast.SliceExpr:
				walkExpr(pkg, caller, ex.X)
				walkExpr(pkg, caller, ex.Low)
				walkExpr(pkg, caller, ex.High)
				walkExpr(pkg, caller, ex.Max)
			case *ast.StarExpr:
				walkExpr(pkg, caller, ex.X)
			case *ast.TypeAssertExpr:
				walkExpr(pkg, caller, ex.X)
			case *ast.KeyValueExpr:
				walkExpr(pkg, caller, ex.Key)
				walkExpr(pkg, caller, ex.Value)
			case *ast.CompositeLit:
				for _, elt := range ex.Elts {
					walkExpr(pkg, caller, elt)
				}
			case *ast.FuncLit:
				if ex.Body != nil {
					walkStmt(pkg, caller, ex.Body)
				}
			case *ast.CallExpr:
				liveNodes[ex] = true
				callee := c.calledFunc(pkg, ex)
				var iface *types.Interface
				var ifaceMethod string
				if sel, ok := unwrapParen(ex.Fun).(*ast.SelectorExpr); ok {
					if s := pkg.TypesInfo.Selections[sel]; s != nil {
						if ifc, isIface := s.Recv().Underlying().(*types.Interface); isIface {
							iface = ifc
							ifaceMethod = sel.Sel.Name
						}
						walkExpr(pkg, caller, sel.X)
					}
				}
				if iface != nil {
					impls := c.res.ImplMap[iface]
					if len(impls) == 0 {
						for k, v := range c.res.ImplMap {
							if types.Identical(k, iface) {
								impls = v
								break
							}
						}
					}
					for _, impl := range impls {
						obj, _, _ := types.LookupFieldOrMethod(impl.Concrete, true, pkg.Types, ifaceMethod)
						if fn, ok := obj.(*types.Func); ok {
							enqueueFunc(fn)
						}
					}
				} else if callee != nil {
					enqueueFunc(callee)
					if callee.Pkg() != nil && isSegaCDPkgPath(callee.Pkg().Path()) &&
						(callee.Name() == "RunMain" || callee.Name() == "RunSub") && len(ex.Args) >= 1 {
						hwName := "runMainHW"
						stepName := "Draw"
						if callee.Name() == "RunSub" {
							hwName = "runSubHW"
							stepName = "Update"
						}
						if hwObj, ok := callee.Pkg().Scope().Lookup(hwName).(*types.Func); ok {
							enqueueFunc(hwObj)
						}
						if appT := pkg.TypesInfo.TypeOf(ex.Args[0]); appT != nil {
							for _, mName := range []string{"Init", stepName} {
								if obj, _, _ := types.LookupFieldOrMethod(appT, true, pkg.Types, mName); obj != nil {
									if fn, ok := obj.(*types.Func); ok {
										enqueueFunc(fn)
									}
								}
							}
						}
					}
				} else {
					walkExpr(pkg, caller, ex.Fun)
					if caller != nil {
						pos := pkg.Fset.Position(ex.Pos())
						for _, edge := range c.res.CallGraph[caller] {
							if edge.Pos == pos {
								enqueueFunc(edge.Callee)
							}
						}
					}
				}
				for _, arg := range ex.Args {
					walkExpr(pkg, caller, arg)
				}
			}
		}

		walkStmt = func(pkg *packages.Package, caller *types.Func, stmt ast.Stmt) bool {
			if stmt == nil {
				return false
			}
			switch st := stmt.(type) {
			case *ast.BlockStmt:
				for _, s := range st.List {
					if walkStmt(pkg, caller, s) {
						return true
					}
				}
				return blockEndsInReturn(st)
			case *ast.IfStmt:
				if st.Init != nil {
					walkStmt(pkg, caller, st.Init)
				}
				if val, known := evalStaticBool(pkg, st.Cond, foldedFalse); known {
					if val {
						if walkStmt(pkg, caller, st.Body) {
							return true
						}
					} else if st.Else != nil {
						if walkStmt(pkg, caller, st.Else) {
							return true
						}
					}
					return false
				}
				walkExpr(pkg, caller, st.Cond)
				walkStmt(pkg, caller, st.Body)
				if st.Else != nil {
					walkStmt(pkg, caller, st.Else)
				}
			case *ast.ExprStmt:
				walkExpr(pkg, caller, st.X)
			case *ast.AssignStmt:
				for i, lhs := range st.Lhs {
					v := rootPackageVar(pkg, lhs, true)
					if v != nil && foldedFalse[v] {
						if st.Tok == token.ASSIGN && i < len(st.Rhs) && isDirectPackageVarExpr(pkg, lhs, v) && isZeroInitExpr(pkg, st.Rhs[i]) {
							continue
						}
						disqualifyVar(v)
					}
					walkExpr(pkg, caller, lhs)
				}
				for _, rhs := range st.Rhs {
					walkExpr(pkg, caller, rhs)
				}
			case *ast.IncDecStmt:
				if v := rootPackageVar(pkg, st.X, true); v != nil && foldedFalse[v] {
					disqualifyVar(v)
				}
				walkExpr(pkg, caller, st.X)
			case *ast.DeclStmt:
				if gd, ok := st.Decl.(*ast.GenDecl); ok {
					for _, sp := range gd.Specs {
						if vs, ok := sp.(*ast.ValueSpec); ok {
							for _, val := range vs.Values {
								walkExpr(pkg, caller, val)
							}
						}
					}
				}
			case *ast.ReturnStmt:
				for _, res := range st.Results {
					walkExpr(pkg, caller, res)
				}
				return true
			case *ast.ForStmt:
				walkStmt(pkg, caller, st.Init)
				walkExpr(pkg, caller, st.Cond)
				walkStmt(pkg, caller, st.Post)
				walkStmt(pkg, caller, st.Body)
			case *ast.RangeStmt:
				walkExpr(pkg, caller, st.Key)
				walkExpr(pkg, caller, st.Value)
				walkExpr(pkg, caller, st.X)
				walkStmt(pkg, caller, st.Body)
			case *ast.SwitchStmt:
				walkStmt(pkg, caller, st.Init)
				walkExpr(pkg, caller, st.Tag)
				walkStmt(pkg, caller, st.Body)
			case *ast.CaseClause:
				for _, e := range st.List {
					walkExpr(pkg, caller, e)
				}
				for _, s := range st.Body {
					walkStmt(pkg, caller, s)
				}
			case *ast.LabeledStmt:
				return walkStmt(pkg, caller, st.Stmt)
			}
			return false
		}

		enqueueFunc(mainFn)
		for _, initFn := range initFuncs {
			enqueueFunc(initFn)
		}
		if c.usesEbitenRunGame {
			for _, gt := range c.ebitenGameImpls {
				for _, mName := range []string{"Layout", "Update", "Draw"} {
					obj, _, _ := types.LookupFieldOrMethod(gt, true, nil, mName)
					if fn, ok := obj.(*types.Func); ok {
						enqueueFunc(fn)
					}
				}
			}
		}

		for len(funcQueue) > 0 || len(varQueue) > 0 {
			for len(funcQueue) > 0 {
				fn := funcQueue[0]
				funcQueue = funcQueue[1:]
				entry, ok := c.funcASTs[fn]
				if !ok || entry.decl == nil || entry.decl.Body == nil {
					continue
				}
				walkStmt(entry.pkg, fn, entry.decl.Body)
			}
			for len(varQueue) > 0 {
				v := varQueue[0]
				varQueue = varQueue[1:]
				if visitedInits[v] {
					continue
				}
				visitedInits[v] = true
				if init, ok := c.varInitExprs[v]; ok {
					walkExpr(init.pkg, nil, init.expr)
				}
			}
		}

		if len(disqualified) == 0 {
			return liveVars, liveNodes
		}
		for v := range disqualified {
			delete(foldedFalse, v)
		}
	}
}

func estimateGoTypeSize(t types.Type) uint32 {
	if t == nil {
		return 0
	}
	switch ty := t.Underlying().(type) {
	case *types.Basic:
		switch ty.Kind() {
		case types.Bool, types.Int8, types.Uint8:
			return 1
		case types.Int16, types.Uint16:
			return 2
		case types.Int, types.Uint, types.Int32, types.Uint32, types.Uintptr, types.UnsafePointer:
			return 4
		case types.String:
			return 8
		}
	case *types.Pointer, *types.Signature, *types.Interface, *types.Map:
		return 4
	case *types.Slice:
		return 12
	case *types.Array:
		elemSize := estimateGoTypeSize(ty.Elem())
		if elemSize >= 2 {
			elemSize = ir.EvenSize(elemSize)
		}
		return uint32(ty.Len()) * elemSize
	case *types.Struct:
		var off uint32
		for i := 0; i < ty.NumFields(); i++ {
			fs := estimateGoTypeSize(ty.Field(i).Type())
			if fs >= 2 {
				off = ir.EvenSize(off)
			}
			off += fs
		}
		if off >= 2 {
			off = ir.EvenSize(off)
		}
		return off
	}
	return 4
}

func fileHasGoEmbed(file *ast.File) bool {
	if file == nil {
		return false
	}
	for _, cg := range file.Comments {
		for _, c := range cg.List {
			if strings.HasPrefix(c.Text, "//go:embed") {
				rest := strings.TrimPrefix(c.Text, "//go:embed")
				if rest == "" || rest[0] == ' ' || rest[0] == '\t' {
					return true
				}
			}
		}
	}
	return false
}

func isAllowedEmbedType(t types.Type) bool {
	if t == nil {
		return false
	}
	switch ty := t.Underlying().(type) {
	case *types.Basic:
		return ty.Kind() == types.String
	case *types.Slice:
		elem, ok := ty.Elem().Underlying().(*types.Basic)
		return ok && elem.Kind() == types.Byte
	case *types.Array:
		elem, ok := ty.Elem().Underlying().(*types.Basic)
		return ok && elem.Kind() == types.Byte
	default:
		return false
	}
}
