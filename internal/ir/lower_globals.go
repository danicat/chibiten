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
	"encoding/binary"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"

	"golang.org/x/tools/go/packages"
)

func (l *lowerer) internStringGlobal(s string) *Global {
	if g, ok := l.roStrings[s]; ok {
		return g
	}
	l.roCounter++
	name := fmt.Sprintf("__rodata.str.%d", l.roCounter)
	arrType := ArrayType(U8Type, uint32(len(s)))
	g := &Global{
		Name:     name,
		Type:     arrType,
		ReadOnly: true,
		InitData: []byte(s),
	}
	l.roStrings[s] = g
	l.unit.Rodata = append(l.unit.Rodata, g)
	return g
}

func (l *lowerer) addGlobal(g *Global) {
	if g.ReadOnly {
		l.unit.Rodata = append(l.unit.Rodata, g)
	} else {
		l.unit.Globals = append(l.unit.Globals, g)
	}
}

func (l *lowerer) lowerGlobalsAndInits() error {
	for _, p := range l.pkgs {
		directives, err := collectPackageVarDirectives(p)
		if err != nil {
			return err
		}

		// Pre-register package-level vars in deterministic order.
		var initOrder []*types.Initializer
		if p.TypesInfo != nil {
			initOrder = p.TypesInfo.InitOrder
		}
		initExprFor := make(map[*types.Var]ast.Expr)
		for _, init := range initOrder {
			if len(init.Lhs) == 1 {
				initExprFor[init.Lhs[0]] = init.Rhs
			}
		}

		var runtimeInitVars []*types.Initializer
		scope := p.Types.Scope()
		for _, name := range scope.Names() {
			v, ok := scope.Lookup(name).(*types.Var)
			if !ok {
				continue
			}
			dir := directives[v]
			irType := l.goTypeToIR(v.Type())
			g := &Global{
				Name:         fmt.Sprintf("%s.%s", p.PkgPath, v.Name()),
				Type:         irType,
				Align:        dir.align,
				ReadOnly:     false,
				ForceRodata:  dir.hasRodata,
				OverlayGroup: dir.overlayGroup,
				OverlaySlot:  dir.overlaySlot,
			}
			l.globals[v] = g
			if len(dir.embedPatterns) > 0 {
				if err := l.populateEmbedGlobal(v, g, dir); err != nil {
					return err
				}
			}
		}

		for _, init := range initOrder {
			if len(init.Lhs) != 1 {
				for _, v := range init.Lhs {
					if g := l.globals[v]; g != nil {
						if g.ForceRodata {
							return fmt.Errorf("ir: //chibiten:rodata variable %s requires a compile-time constant initializer", g.Name)
						}
						if g.OverlayGroup != "" {
							return fmt.Errorf("ir: //chibiten:overlay variable %s must not have a runtime initializer", g.Name)
						}
					}
				}
				runtimeInitVars = append(runtimeInitVars, init)
				continue
			}
			v := init.Lhs[0]
			if _, isEmbed := l.embedPayloads[v]; isEmbed {
				continue
			}
			g := l.globals[v]
			if g == nil {
				continue
			}
			buf := make([]byte, g.Type.Size)
			var relocs []GlobalReloc
			if l.evalStaticInit(p, init.Rhs, v.Type(), g.Type, buf, 0, &relocs) {
				g.InitData = buf
				g.Relocs = relocs
				if g.OverlayGroup != "" {
					if len(relocs) > 0 || hasNonZeroBytes(buf) {
						return fmt.Errorf("ir: //chibiten:overlay variable %s must not have a non-zero initializer", g.Name)
					}
					g.ReadOnly = false
				} else if !l.writtenVars[v] || g.ForceRodata {
					g.ReadOnly = true
				}
			} else {
				if g.ForceRodata {
					return fmt.Errorf("ir: //chibiten:rodata variable %s requires a compile-time constant initializer", g.Name)
				}
				if g.OverlayGroup != "" {
					return fmt.Errorf("ir: //chibiten:overlay variable %s must not have a runtime initializer", g.Name)
				}
				runtimeInitVars = append(runtimeInitVars, init)
			}
		}

		// Evaluate constant-bounded init() loops populating global arrays into .rodata/.data.
		l.foldPkgInitLoops(p)

		// Attach remaining uninitialized vars (or check if unreferenced read-only zero arrays).
		for _, name := range scope.Names() {
			v, ok := scope.Lookup(name).(*types.Var)
			if !ok {
				continue
			}
			g := l.globals[v]
			if g.ForceRodata {
				if g.InitData == nil {
					g.InitData = make([]byte, g.Type.Size)
				}
				g.ReadOnly = true
			}
			if g.OverlayGroup != "" {
				g.ReadOnly = false
			}
			if !l.writtenVars[v] && g.OverlayGroup == "" && hasNonZeroBytes(g.InitData) {
				g.ReadOnly = true
			}
			l.addGlobal(g)
		}

		// Emit synthetic package-level initializer for non-constant global initializers.
		if len(runtimeInitVars) > 0 {
			initFn := &Func{
				Name: fmt.Sprintf("%s.__vars_init", p.PkgPath),
			}
			b := initFn.NewBlock("entry")
			fb := &funcBuilder{l: l, pkg: p, fn: initFn, cur: b, locals: make(map[*types.Var]int)}
			for _, item := range runtimeInitVars {
				if len(item.Lhs) == 1 {
					v := item.Lhs[0]
					g := l.globals[v]
					if g == nil {
						continue
					}
					addr := fb.cur.NewValue(OpAddrGlobal, PtrType(g.Type))
					addr.AuxSymbol = g.Name
					if err := fb.assignExprToAddr(addr, g.Type, item.Rhs, v.Type()); err != nil {
						return err
					}
					continue
				}
				rhs := unwrapASTParen(item.Rhs)
				if idx, ok := rhs.(*ast.IndexExpr); ok {
					if xT := p.TypesInfo.TypeOf(idx.X); xT != nil {
						if mt, isMap := xT.Underlying().(*types.Map); isMap {
							val, okVal, valIR, err := fb.lowerMapGetCall(idx, mt)
							if err != nil {
								return err
							}
							if len(item.Lhs) >= 1 && item.Lhs[0] != nil && item.Lhs[0].Name() != "_" {
								if g := l.globals[item.Lhs[0]]; g != nil {
									addr0 := fb.cur.NewValue(OpAddrGlobal, PtrType(g.Type))
									addr0.AuxSymbol = g.Name
									if valIR.IsAggregate() {
										cp := fb.cur.NewValue(OpMemCopy, VoidType, addr0, val)
										cp.AuxInt = int64(g.Type.Size)
									} else {
										fb.cur.NewValue(OpStore, VoidType, addr0, fb.convertIfNeeded(val, g.Type))
									}
								}
							}
							if len(item.Lhs) >= 2 && item.Lhs[1] != nil && item.Lhs[1].Name() != "_" {
								if g := l.globals[item.Lhs[1]]; g != nil {
									addr1 := fb.cur.NewValue(OpAddrGlobal, PtrType(g.Type))
									addr1.AuxSymbol = g.Name
									fb.cur.NewValue(OpStore, VoidType, addr1, fb.convertIfNeeded(okVal, g.Type))
								}
							}
							continue
						}
					}
				}
				call, ok := rhs.(*ast.CallExpr)
				if !ok {
					return fmt.Errorf("ir: unsupported multi-variable global initializer %T", item.Rhs)
				}
				vals, _, err := fb.lowerCallValues(call)
				if err != nil {
					return err
				}
				for i, v := range item.Lhs {
					if v == nil || v.Name() == "_" || i >= len(vals) {
						continue
					}
					g := l.globals[v]
					if g == nil {
						continue
					}
					addr := fb.cur.NewValue(OpAddrGlobal, PtrType(g.Type))
					addr.AuxSymbol = g.Name
					if g.Type.IsAggregate() {
						cp := fb.cur.NewValue(OpMemCopy, VoidType, addr, vals[i])
						cp.AuxInt = int64(g.Type.Size)
					} else {
						fb.cur.NewValue(OpStore, VoidType, addr, fb.convertIfNeeded(vals[i], g.Type))
					}
				}
			}
			fb.cur.Term = Terminator{Kind: TermRet}
			l.unit.Funcs = append(l.unit.Funcs, initFn)
			l.unit.InitFuncs = append(l.unit.InitFuncs, initFn)
		}

		// Collect and lower package init() functions in declaration order.
		initIdx := 0
		for _, file := range p.Syntax {
			for _, decl := range file.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok || fd.Recv != nil || fd.Name == nil || fd.Name.Name != "init" {
					continue
				}
				if l.isFullyFoldedInitFunc(fd) {
					continue
				}
				irFn := &Func{
					Name: fmt.Sprintf("%s.init#%d", p.PkgPath, initIdx),
				}
				initIdx++
				l.unit.Funcs = append(l.unit.Funcs, irFn)
				l.unit.InitFuncs = append(l.unit.InitFuncs, irFn)
				fb := &funcBuilder{l: l, pkg: p, fn: irFn, locals: make(map[*types.Var]int)}
				if err := fb.lowerDecl(fd, nil); err != nil {
					return err
				}
			}
		}
		_ = initExprFor
	}
	if l.directiveBake != nil {
		if _, _, _, err := l.ensureEbitenBakedGlobals(); err != nil {
			return err
		}
	}
	return nil
}

// evalStaticInit attempts compile-time evaluation of a global initializer into buf[baseOffset:].
func (l *lowerer) evalStaticInit(p *packages.Package, expr ast.Expr, goType types.Type, irType *Type, buf []byte, baseOffset uint32, relocs *[]GlobalReloc) bool {
	if expr == nil {
		return true
	}
	expr = unwrapASTParen(expr)

	// 1. Check scalar constant folding (fixed.FromFloat* and constant arithmetic over it).
	if irType.IsScalar() && irType.Kind != TypePtr && irType.Kind != TypeFunc && !types.Identical(goType, l.errorType) {
		if val, ok := l.evalStaticScalar(p, expr); ok {
			l.writeScalarConst(buf, baseOffset, irType, val)
			return true
		}
	}

	// 2. Check go/types constant values (ints, bools, strings, StaticError, ebiten.Key).
	if tv, ok := p.TypesInfo.Types[expr]; ok && tv.Value != nil {
		if types.Identical(goType, l.errorType) {
			id := l.sentinelErrorID(tv.Type.String() + ":" + tv.Value.ExactString())
			l.writeScalarConst(buf, baseOffset, I32Type, int64(id))
			return true
		}
		if isEbitenKeyType(goType) && tv.Value.Kind() == constant.Int {
			if v, okV := constant.Int64Val(tv.Value); okV {
				l.writeScalarConst(buf, baseOffset, irType, int64(mapEbitenKeyToPadMask(v)))
				return true
			}
		}
		switch tv.Value.Kind() {
		case constant.Bool:
			v := int64(0)
			if constant.BoolVal(tv.Value) {
				v = 1
			}
			l.writeScalarConst(buf, baseOffset, irType, v)
			return true
		case constant.Int:
			if v, ok := constant.Int64Val(tv.Value); ok {
				l.writeScalarConst(buf, baseOffset, irType, v)
				return true
			}
			if u, ok := constant.Uint64Val(tv.Value); ok {
				l.writeScalarConst(buf, baseOffset, irType, int64(u))
				return true
			}
		case constant.String:
			s := constant.StringVal(tv.Value)
			sg := l.internStringGlobal(s)
			*relocs = append(*relocs, GlobalReloc{Offset: baseOffset, Target: sg.Name, Addend: 0})
			l.byteOrder().PutUint32(buf[baseOffset+4:baseOffset+8], uint32(len(s)))
			return true
		}
	}

	// 3. Check nil literal, function pointer, or unwritten //go:embed global reference.
	if id, ok := expr.(*ast.Ident); ok {
		if id.Name == "nil" {
			return true
		}
		if irType.Kind == TypeFunc {
			if fn, ok := p.TypesInfo.Uses[id].(*types.Func); ok {
				irFn, err := l.ensureFuncLowered(fn)
				if err == nil {
					*relocs = append(*relocs, GlobalReloc{Offset: baseOffset, Target: irFn.Name, Addend: 0})
					return true
				}
			}
		}
		if v, ok := p.TypesInfo.Uses[id].(*types.Var); ok && !l.writtenVars[v] {
			if ep, isEmbed := l.embedPayloads[v]; isEmbed {
				switch irType.Kind {
				case TypeString:
					*relocs = append(*relocs, GlobalReloc{Offset: baseOffset, Target: ep.backing.Name, Addend: 0})
					l.byteOrder().PutUint32(buf[baseOffset+4:baseOffset+8], ep.dataLen)
					return true
				case TypeSlice:
					*relocs = append(*relocs, GlobalReloc{Offset: baseOffset, Target: ep.backing.Name, Addend: 0})
					l.byteOrder().PutUint32(buf[baseOffset+4:baseOffset+8], ep.dataLen)
					l.byteOrder().PutUint32(buf[baseOffset+8:baseOffset+12], ep.dataLen)
					return true
				case TypeArray:
					copy(buf[baseOffset:baseOffset+irType.Size], ep.backing.InitData)
					return true
				}
			}
		}
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok && p.TypesInfo.Selections[sel] == nil {
		if irType.Kind == TypeFunc {
			if fn, ok := p.TypesInfo.Uses[sel.Sel].(*types.Func); ok {
				irFn, err := l.ensureFuncLowered(fn)
				if err == nil {
					*relocs = append(*relocs, GlobalReloc{Offset: baseOffset, Target: irFn.Name, Addend: 0})
					return true
				}
			}
		}
		if v, ok := p.TypesInfo.Uses[sel.Sel].(*types.Var); ok && !l.writtenVars[v] {
			if ep, isEmbed := l.embedPayloads[v]; isEmbed {
				switch irType.Kind {
				case TypeString:
					*relocs = append(*relocs, GlobalReloc{Offset: baseOffset, Target: ep.backing.Name, Addend: 0})
					l.byteOrder().PutUint32(buf[baseOffset+4:baseOffset+8], ep.dataLen)
					return true
				case TypeSlice:
					*relocs = append(*relocs, GlobalReloc{Offset: baseOffset, Target: ep.backing.Name, Addend: 0})
					l.byteOrder().PutUint32(buf[baseOffset+4:baseOffset+8], ep.dataLen)
					l.byteOrder().PutUint32(buf[baseOffset+8:baseOffset+12], ep.dataLen)
					return true
				case TypeArray:
					copy(buf[baseOffset:baseOffset+irType.Size], ep.backing.InitData)
					return true
				}
			}
		}
	}

	// 4. Check conversion (e.g. []byte("ABC") or Q16_16(x) or error(ErrFoo)).
	if call, ok := expr.(*ast.CallExpr); ok && len(call.Args) == 1 {
		if tv, ok := p.TypesInfo.Types[call.Fun]; ok && tv.IsType() {
			if sl, isSlice := tv.Type.Underlying().(*types.Slice); isSlice {
				if argTV, ok := p.TypesInfo.Types[call.Args[0]]; ok && argTV.Value != nil && argTV.Value.Kind() == constant.String {
					if elemB, ok := sl.Elem().Underlying().(*types.Basic); ok && elemB.Kind() == types.Byte {
						s := constant.StringVal(argTV.Value)
						sg := l.internStringGlobal(s)
						*relocs = append(*relocs, GlobalReloc{Offset: baseOffset, Target: sg.Name, Addend: 0})
						l.byteOrder().PutUint32(buf[baseOffset+4:baseOffset+8], uint32(len(s)))
						l.byteOrder().PutUint32(buf[baseOffset+8:baseOffset+12], uint32(len(s)))
						return true
					}
				}
			}
			return l.evalStaticInit(p, call.Args[0], goType, irType, buf, baseOffset, relocs)
		}
	}

	// 5. Check unary address-of global: &globalVar or &globalArr[i].
	if un, ok := expr.(*ast.UnaryExpr); ok && un.Op == token.AND {
		target, addend, okAddr := l.evalStaticAddr(p, un.X)
		if !okAddr {
			return false
		}
		*relocs = append(*relocs, GlobalReloc{Offset: baseOffset, Target: target, Addend: addend})
		return true
	}

	// 6. Check static slice expression over a global array: arr[lo:hi].
	if se, ok := expr.(*ast.SliceExpr); ok && !se.Slice3 {
		target, addend, arrLen, elemSize, okAddr := l.evalStaticArraySlice(p, se.X)
		if !okAddr {
			return false
		}
		lo := int64(0)
		hi := arrLen
		if se.Low != nil {
			v, okLo := evalConstInt(p, se.Low)
			if !okLo {
				return false
			}
			lo = v
		}
		if se.High != nil {
			v, okHi := evalConstInt(p, se.High)
			if !okHi {
				return false
			}
			hi = v
		}
		if lo < 0 || hi < lo || hi > arrLen {
			return false
		}
		*relocs = append(*relocs, GlobalReloc{
			Offset: baseOffset,
			Target: target,
			Addend: addend + int32(lo)*int32(elemSize),
		})
		l.byteOrder().PutUint32(buf[baseOffset+4:baseOffset+8], uint32(hi-lo))
		l.byteOrder().PutUint32(buf[baseOffset+8:baseOffset+12], uint32(arrLen-lo))
		return true
	}

	// 7. Check composite literals (struct, array, slice, read-only map).
	if cl, ok := expr.(*ast.CompositeLit); ok {
		if mt, isMap := goType.Underlying().(*types.Map); isMap {
			descG, okMap := l.buildROMapGlobal(p, cl, mt)
			if !okMap {
				return false
			}
			*relocs = append(*relocs, GlobalReloc{Offset: baseOffset, Target: descG.Name, Addend: 0})
			return true
		}
		switch irType.Kind {
		case TypeStruct:
			st, ok := goType.Underlying().(*types.Struct)
			if !ok {
				return false
			}
			for i, elt := range cl.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					keyID, ok := kv.Key.(*ast.Ident)
					if !ok {
						return false
					}
					idx := -1
					for fi, f := range irType.Fields {
						if f.Name == keyID.Name {
							idx = fi
							break
						}
					}
					if idx < 0 {
						return false
					}
					if !l.evalStaticInit(p, kv.Value, st.Field(idx).Type(), irType.Fields[idx].Type, buf, baseOffset+irType.Fields[idx].Offset, relocs) {
						return false
					}
				} else if i < len(irType.Fields) {
					if !l.evalStaticInit(p, elt, st.Field(i).Type(), irType.Fields[i].Type, buf, baseOffset+irType.Fields[i].Offset, relocs) {
						return false
					}
				}
			}
			return true

		case TypeArray:
			arrGo, ok := goType.Underlying().(*types.Array)
			if !ok {
				return false
			}
			stride := AlignUp(irType.Elem.Size, irType.Elem.Align)
			nextIdx := uint32(0)
			for _, elt := range cl.Elts {
				valExpr := elt
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					idxVal, okIdx := evalConstInt(p, kv.Key)
					if !okIdx || idxVal < 0 || uint32(idxVal) >= irType.Len {
						return false
					}
					nextIdx = uint32(idxVal)
					valExpr = kv.Value
				}
				if nextIdx >= irType.Len {
					return false
				}
				if !l.evalStaticInit(p, valExpr, arrGo.Elem(), irType.Elem, buf, baseOffset+nextIdx*stride, relocs) {
					return false
				}
				nextIdx++
			}
			return true

		case TypeSlice:
			slGo, ok := goType.Underlying().(*types.Slice)
			if !ok {
				return false
			}
			// Compute backing array length.
			maxIdx := uint32(0)
			nextIdx := uint32(0)
			for _, elt := range cl.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					idxVal, okIdx := evalConstInt(p, kv.Key)
					if !okIdx || idxVal < 0 {
						return false
					}
					nextIdx = uint32(idxVal)
				}
				if nextIdx+1 > maxIdx {
					maxIdx = nextIdx + 1
				}
				nextIdx++
			}
			l.roCounter++
			backingName := fmt.Sprintf("__data.slice.%d", l.roCounter)
			elemIR := l.goTypeToIR(slGo.Elem())
			arrIR := ArrayType(elemIR, maxIdx)
			backingBuf := make([]byte, arrIR.Size)
			var backingRelocs []GlobalReloc
			stride := AlignUp(elemIR.Size, elemIR.Align)
			nextIdx = 0
			for _, elt := range cl.Elts {
				valExpr := elt
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					idxVal, _ := evalConstInt(p, kv.Key)
					nextIdx = uint32(idxVal)
					valExpr = kv.Value
				}
				if !l.evalStaticInit(p, valExpr, slGo.Elem(), elemIR, backingBuf, nextIdx*stride, &backingRelocs) {
					return false
				}
				nextIdx++
			}
			backingGlobal := &Global{
				Name:     backingName,
				Type:     arrIR,
				ReadOnly: false,
				InitData: backingBuf,
				Relocs:   backingRelocs,
			}
			l.unit.Globals = append(l.unit.Globals, backingGlobal)
			*relocs = append(*relocs, GlobalReloc{Offset: baseOffset, Target: backingName, Addend: 0})
			l.byteOrder().PutUint32(buf[baseOffset+4:baseOffset+8], maxIdx)
			l.byteOrder().PutUint32(buf[baseOffset+8:baseOffset+12], maxIdx)
			return true
		}
	}

	return false
}

func (l *lowerer) evalStaticAddr(p *packages.Package, e ast.Expr) (string, int32, bool) {
	switch ex := unwrapASTParen(e).(type) {
	case *ast.Ident:
		v, ok := p.TypesInfo.Uses[ex].(*types.Var)
		if !ok {
			return "", 0, false
		}
		g, ok := l.globals[v]
		if !ok {
			return "", 0, false
		}
		return g.Name, 0, true
	case *ast.SelectorExpr:
		target, addend, ok := l.evalStaticAddr(p, ex.X)
		if !ok {
			return "", 0, false
		}
		sel := p.TypesInfo.Selections[ex]
		if sel == nil {
			return "", 0, false
		}
		curType := l.goTypeToIR(p.TypesInfo.TypeOf(ex.X))
		for _, idx := range sel.Index() {
			if curType.Kind != TypeStruct || idx >= len(curType.Fields) {
				return "", 0, false
			}
			addend += int32(curType.Fields[idx].Offset)
			curType = curType.Fields[idx].Type
		}
		return target, addend, true
	case *ast.IndexExpr:
		target, addend, ok := l.evalStaticAddr(p, ex.X)
		if !ok {
			return "", 0, false
		}
		idx, okIdx := evalConstInt(p, ex.Index)
		if !okIdx || idx < 0 {
			return "", 0, false
		}
		arrIR := l.goTypeToIR(p.TypesInfo.TypeOf(ex.X))
		if arrIR.Kind != TypeArray {
			return "", 0, false
		}
		stride := AlignUp(arrIR.Elem.Size, arrIR.Elem.Align)
		return target, addend + int32(idx)*int32(stride), true
	}
	return "", 0, false
}

func (l *lowerer) evalStaticArraySlice(p *packages.Package, e ast.Expr) (string, int32, int64, uint32, bool) {
	if v := resolveGlobalVarExpr(p, e); v != nil && !l.writtenVars[v] {
		if ep, isEmbed := l.embedPayloads[v]; isEmbed {
			return ep.backing.Name, 0, int64(ep.dataLen), 1, true
		}
	}
	target, addend, ok := l.evalStaticAddr(p, e)
	if !ok {
		return "", 0, 0, 0, false
	}
	t := p.TypesInfo.TypeOf(e)
	if t == nil {
		return "", 0, 0, 0, false
	}
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	arr, ok := t.Underlying().(*types.Array)
	if !ok {
		return "", 0, 0, 0, false
	}
	irArr := l.goTypeToIR(arr)
	stride := AlignUp(irArr.Elem.Size, irArr.Elem.Align)
	return target, addend, arr.Len(), stride, true
}

func evalConstInt(p *packages.Package, e ast.Expr) (int64, bool) {
	tv, ok := p.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	return constant.Int64Val(tv.Value)
}

func (l *lowerer) evalStaticScalar(p *packages.Package, e ast.Expr) (int64, bool) {
	return l.evalStaticScalarEnv(p, e, nil)
}

func (l *lowerer) byteOrder() binary.ByteOrder {
	if l.arch == ArchZ80 {
		return binary.LittleEndian
	}
	return binary.BigEndian
}

func (l *lowerer) writeScalarConst(buf []byte, offset uint32, t *Type, val int64) {
	bo := l.byteOrder()
	switch t.Size {
	case 1:
		buf[offset] = byte(val)
	case 2:
		bo.PutUint16(buf[offset:offset+2], uint16(val))
	case 4:
		bo.PutUint32(buf[offset:offset+4], uint32(val))
	}
}

func (l *lowerer) tryEvalFixedFromFloat(p *packages.Package, call *ast.CallExpr) (int64, bool, error) {
	fn := resolveCalledFunc(p, call)
	if fn == nil || fn.Pkg() == nil || !isPkgSuffix(fn.Pkg().Path(), "/fixed") {
		return 0, false, nil
	}
	if fn.Name() != "FromFloat" && fn.Name() != "FromFloat16" {
		return 0, false, nil
	}
	if len(call.Args) != 1 {
		return 0, true, fmt.Errorf("ir: fixed.%s expects 1 argument", fn.Name())
	}
	fval, ok := l.evalConstFloat64(p, call.Args[0], nil)
	if !ok || math.IsNaN(fval) || math.IsInf(fval, 0) {
		return 0, true, fmt.Errorf("ir: non-constant or invalid float constant in fixed.%s", fn.Name())
	}
	if fn.Name() == "FromFloat" {
		return int64(int32(math.Round(fval * 65536.0))), true, nil
	}
	return int64(int16(math.Round(fval * 256.0))), true, nil
}
