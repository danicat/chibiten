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
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

func (fb *funcBuilder) loadStructField(basePtr *Value, st *Type, fieldIdx int) *Value {
	f := st.Fields[fieldIdx]
	fp := fb.cur.NewValue(OpFieldPtr, PtrType(f.Type), basePtr)
	fp.AuxInt = int64(f.Offset)
	return fb.cur.NewValue(OpLoad, f.Type, fp)
}

func (fb *funcBuilder) storeStructField(basePtr *Value, st *Type, fieldIdx int, val *Value) {
	f := st.Fields[fieldIdx]
	fp := fb.cur.NewValue(OpFieldPtr, PtrType(f.Type), basePtr)
	fp.AuxInt = int64(f.Offset)
	fb.cur.NewValue(OpStore, VoidType, fp, fb.convertIfNeeded(val, f.Type))
}

func (fb *funcBuilder) lowerAddr(expr ast.Expr) (*Value, *Type, error) {
	switch ex := unwrapASTParen(expr).(type) {
	case *ast.Ident:
		obj := fb.pkg.TypesInfo.Uses[ex]
		if obj == nil {
			obj = fb.pkg.TypesInfo.Defs[ex]
		}
		v, ok := obj.(*types.Var)
		if !ok {
			return nil, nil, fmt.Errorf("ir: identifier %s is not a variable", ex.Name)
		}
		if slot, ok := fb.locals[v]; ok {
			t := fb.fn.Locals[slot].Type
			return fb.addrOfLocal(slot, t), t, nil
		}
		if g, ok := fb.l.globals[v]; ok {
			return fb.addrOfGlobal(g), g.Type, nil
		}
		return nil, nil, fmt.Errorf("ir: unresolved variable %s", ex.Name)

	case *ast.StarExpr:
		ptrVal, err := fb.lowerExpr(ex.X)
		if err != nil {
			return nil, nil, err
		}
		elemT := fb.l.goTypeToIR(fb.pkg.TypesInfo.TypeOf(ex))
		return ptrVal, elemT, nil

	case *ast.SelectorExpr:
		sel := fb.pkg.TypesInfo.Selections[ex]
		if sel == nil {
			// Package-qualified global: pkg.Var
			if v, ok := fb.pkg.TypesInfo.Uses[ex.Sel].(*types.Var); ok {
				if g, ok := fb.l.globals[v]; ok {
					return fb.addrOfGlobal(g), g.Type, nil
				}
			}
			return nil, nil, fmt.Errorf("ir: unresolved selector %s", ex.Sel.Name)
		}
		var basePtr *Value
		var curType *Type
		xGoType := fb.pkg.TypesInfo.TypeOf(ex.X)
		if _, isPtr := xGoType.Underlying().(*types.Pointer); isPtr {
			var err error
			basePtr, err = fb.lowerExpr(ex.X)
			if err != nil {
				return nil, nil, err
			}
			curType = fb.l.goTypeToIR(xGoType.Underlying().(*types.Pointer).Elem())
		} else {
			var err error
			basePtr, curType, err = fb.lowerAggregatePtr(ex.X)
			if err != nil {
				return nil, nil, err
			}
		}
		idxPath := sel.Index()
		for i, fieldIdx := range idxPath {
			if curType.Kind == TypePtr {
				basePtr = fb.cur.NewValue(OpLoad, curType, basePtr)
				curType = curType.Elem
			}
			if curType.Kind != TypeStruct || fieldIdx >= len(curType.Fields) {
				return nil, nil, fmt.Errorf("ir: invalid field access %d on %s", fieldIdx, curType.String())
			}
			f := curType.Fields[fieldIdx]
			fp := fb.cur.NewValue(OpFieldPtr, PtrType(f.Type), basePtr)
			fp.AuxInt = int64(f.Offset)
			basePtr = fp
			curType = f.Type
			if i < len(idxPath)-1 && curType.Kind == TypePtr {
				basePtr = fb.cur.NewValue(OpLoad, curType, basePtr)
				curType = curType.Elem
			}
		}
		return basePtr, curType, nil

	case *ast.IndexExpr:
		xType := fb.pkg.TypesInfo.TypeOf(ex.X)
		idxVal, err := fb.lowerExpr(ex.Index)
		if err != nil {
			return nil, nil, err
		}
		idxU32 := fb.convertIfNeeded(idxVal, U32Type)

		switch ty := xType.Underlying().(type) {
		case *types.Array:
			arrPtr, _, err := fb.lowerAggregatePtr(ex.X)
			if err != nil {
				return nil, nil, err
			}
			elemT := fb.l.goTypeToIR(ty.Elem())
			stride := AlignUp(elemT.Size, elemT.Align)
			fb.emitBoundsCheck(idxU32, fb.cur.ConstInt(U32Type, ty.Len()))
			ptr := fb.cur.NewValue(OpIndexPtr, PtrType(elemT), arrPtr, idxU32)
			ptr.AuxInt = int64(stride)
			return ptr, elemT, nil
		case *types.Pointer:
			arrPtr, err := fb.lowerExpr(ex.X)
			if err != nil {
				return nil, nil, err
			}
			arr := ty.Elem().Underlying().(*types.Array)
			elemT := fb.l.goTypeToIR(arr.Elem())
			stride := AlignUp(elemT.Size, elemT.Align)
			fb.emitBoundsCheck(idxU32, fb.cur.ConstInt(U32Type, arr.Len()))
			ptr := fb.cur.NewValue(OpIndexPtr, PtrType(elemT), arrPtr, idxU32)
			ptr.AuxInt = int64(stride)
			return ptr, elemT, nil
		case *types.Slice:
			slAddr, slType, err := fb.lowerAggregatePtr(ex.X)
			if err != nil {
				return nil, nil, err
			}
			dataPtr := fb.loadStructField(slAddr, slType, 0)
			lenVal := fb.convertIfNeeded(fb.loadStructField(slAddr, slType, 1), U32Type)
			fb.emitBoundsCheck(idxU32, lenVal)
			stride := AlignUp(slType.Elem.Size, slType.Elem.Align)
			ptr := fb.cur.NewValue(OpIndexPtr, PtrType(slType.Elem), dataPtr, idxU32)
			ptr.AuxInt = int64(stride)
			return ptr, slType.Elem, nil
		case *types.Basic:
			if ty.Kind() == types.String || ty.Kind() == types.UntypedString {
				strAddr, strType, err := fb.lowerAggregatePtr(ex.X)
				if err != nil {
					return nil, nil, err
				}
				dataPtr := fb.loadStructField(strAddr, strType, 0)
				lenVal := fb.convertIfNeeded(fb.loadStructField(strAddr, strType, 1), U32Type)
				fb.emitBoundsCheck(idxU32, lenVal)
				ptr := fb.cur.NewValue(OpIndexPtr, PtrType(U8Type), dataPtr, idxU32)
				ptr.AuxInt = 1
				return ptr, U8Type, nil
			}
		}
	case *ast.CompositeLit:
		goT := fb.pkg.TypesInfo.TypeOf(ex)
		irT := fb.l.goTypeToIR(goT)
		return fb.lowerCompositeLit(ex, goT, irT)
	}
	return nil, nil, fmt.Errorf("ir: expression %T is not addressable", expr)
}

func (fb *funcBuilder) emitBoundsCheck(idxU32, lenU32 *Value) {
	if idxU32.Op == OpConstInt && lenU32.Op == OpConstInt {
		if uint64(uint32(idxU32.AuxInt)) < uint64(uint32(lenU32.AuxInt)) {
			return
		}
	}
	fb.cur.NewValue(OpBoundsCheck, VoidType, idxU32, lenU32)
}

func (fb *funcBuilder) addrOfGlobal(g *Global) *Value {
	v := fb.cur.NewValue(OpAddrGlobal, PtrType(g.Type))
	v.AuxSymbol = g.Name
	return v
}

// lowerAggregatePtr lowers an aggregate expression (struct, array, slice, string)
// and returns a pointer *T to its storage.
func (fb *funcBuilder) lowerAggregatePtr(expr ast.Expr) (*Value, *Type, error) {
	expr = unwrapASTParen(expr)
	goT := fb.pkg.TypesInfo.TypeOf(expr)
	irT := fb.l.goTypeToIR(goT)

	if clrAddr, clrT, handled, err := fb.tryLowerColorExpr(expr); handled {
		return clrAddr, clrT, err
	}

	// String constants (including folded "A" + "B").
	if tv, ok := fb.pkg.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		s := constant.StringVal(tv.Value)
		sg := fb.l.internStringGlobal(s)
		_, addr := fb.allocTemp("__str", irT)
		fb.storeStructField(addr, irT, 0, fb.addrOfGlobal(sg))
		fb.storeStructField(addr, irT, 1, fb.cur.ConstInt(I32Type, int64(len(s))))
		return addr, irT, nil
	}

	switch ex := expr.(type) {
	case *ast.TypeAssertExpr:
		if isEbitenImageType(goT) && isEbitenImageType(fb.pkg.TypesInfo.TypeOf(ex.X)) {
			return fb.lowerAggregatePtr(ex.X)
		}
	case *ast.Ident:
		if ex.Name == "nil" {
			slot, addr := fb.allocTemp("__nil_slice", irT)
			fb.zeroLocal(slot, irT)
			return addr, irT, nil
		}
		return fb.lowerAddr(ex)
	case *ast.StarExpr, *ast.SelectorExpr:
		return fb.lowerAddr(ex)
	case *ast.IndexExpr:
		if xT := fb.pkg.TypesInfo.TypeOf(ex.X); xT != nil {
			if mt, isMap := xT.Underlying().(*types.Map); isMap {
				val, _, valIR, err := fb.lowerMapGetCall(ex, mt)
				if err != nil {
					return nil, nil, err
				}
				return val, valIR, nil
			}
		}
		return fb.lowerAddr(ex)
	case *ast.CompositeLit:
		return fb.lowerCompositeLit(ex, goT, irT)
	case *ast.SliceExpr:
		return fb.lowerSliceExpr(ex, goT, irT)
	case *ast.CallExpr:
		if id, ok := unwrapASTParen(ex.Fun).(*ast.Ident); ok {
			if b, isBuiltin := fb.pkg.TypesInfo.Uses[id].(*types.Builtin); isBuiltin {
				switch b.Name() {
				case "make":
					return fb.lowerMakeCall(ex, irT)
				case "append":
					return fb.lowerAppend(ex, irT)
				}
			}
		}
		if tv, ok := fb.pkg.TypesInfo.Types[ex.Fun]; ok && tv.IsType() && len(ex.Args) == 1 {
			if sl, isSlice := tv.Type.Underlying().(*types.Slice); isSlice {
				if argTV, ok := fb.pkg.TypesInfo.Types[ex.Args[0]]; ok && argTV.Value != nil && argTV.Value.Kind() == constant.String {
					if elemB, ok := sl.Elem().Underlying().(*types.Basic); ok && elemB.Kind() == types.Byte {
						s := constant.StringVal(argTV.Value)
						sg := fb.l.internStringGlobal(s)
						_, addr := fb.allocTemp("__bytes", irT)
						fb.storeStructField(addr, irT, 0, fb.addrOfGlobal(sg))
						fb.storeStructField(addr, irT, 1, fb.cur.ConstInt(I32Type, int64(len(s))))
						fb.storeStructField(addr, irT, 2, fb.cur.ConstInt(I32Type, int64(len(s))))
						return addr, irT, nil
					}
				}
			}
			return fb.lowerAggregatePtr(ex.Args[0])
		}
		if val, handled, err := fb.tryLowerRegIntrinsic(ex); handled {
			return val, irT, err
		}
		vals, _, err := fb.lowerCallValues(ex)
		if err != nil {
			return nil, nil, err
		}
		if len(vals) == 0 {
			return nil, nil, fmt.Errorf("ir: call returned no aggregate value")
		}
		return vals[0], irT, nil
	}
	return nil, nil, fmt.Errorf("ir: unsupported aggregate expression %T", expr)
}

func (fb *funcBuilder) tryAssignCompositeLitInPlace(dst *Value, dstType *Type, cl *ast.CompositeLit, lhsGoType types.Type) (bool, error) {
	if cl == nil || dstType == nil {
		return false, nil
	}
	goT := lhsGoType
	if goT == nil {
		goT = fb.pkg.TypesInfo.TypeOf(cl)
	}
	if goT == nil {
		return false, nil
	}

	type pendingFieldStore struct {
		offset uint32
		irType *Type
		val    *Value // scalar value or small aggregate temp pointer
		isAgg  bool
	}

	switch dstType.Kind {
	case TypeStruct:
		st, ok := goT.Underlying().(*types.Struct)
		if !ok {
			return false, nil
		}
		type fieldSpec struct {
			fieldIdx int
			valExpr  ast.Expr
			irType   *Type
			goType   types.Type
		}
		specs := make([]fieldSpec, 0, len(cl.Elts))
		for i, elt := range cl.Elts {
			var valExpr ast.Expr
			fieldIdx := i
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				keyID, ok := kv.Key.(*ast.Ident)
				if !ok {
					return false, nil
				}
				fieldIdx = -1
				for fi, f := range dstType.Fields {
					if f.Name == keyID.Name {
						fieldIdx = fi
						break
					}
				}
				if fieldIdx < 0 {
					return false, nil
				}
				valExpr = kv.Value
			} else {
				valExpr = elt
			}
			f := dstType.Fields[fieldIdx]
			if f.Type.IsAggregate() {
				// Empty sub-literals are already zeroed by OpMemZero(dst); allow small aggregates (<= 32 B)
				// to be staged in tiny temps before zeroing dst, and bail out on large nested aggregates.
				if sub, ok := unwrapASTParen(valExpr).(*ast.CompositeLit); ok && len(sub.Elts) == 0 {
					continue
				}
				if f.Type.Size > 32 || f.Type.Size >= dstType.Size {
					return false, nil
				}
			}
			specs = append(specs, fieldSpec{
				fieldIdx: fieldIdx,
				valExpr:  valExpr,
				irType:   f.Type,
				goType:   st.Field(fieldIdx).Type(),
			})
		}

		// Evaluate all field expressions BEFORE zeroing dst so self-references (e.g. *st = T{x: st.x}) stay exact.
		stores := make([]pendingFieldStore, 0, len(specs))
		for _, sp := range specs {
			f := dstType.Fields[sp.fieldIdx]
			if sp.irType.IsAggregate() {
				srcPtr, _, err := fb.lowerAggregatePtr(sp.valExpr)
				if err != nil {
					return false, err
				}
				// Copy into a tiny local temp so subsequent zeroing of dst cannot clobber aliased srcPtr.
				_, tmpAddr := fb.allocTemp("__fld", sp.irType)
				cp := fb.cur.NewValue(OpMemCopy, VoidType, tmpAddr, srcPtr)
				cp.AuxInt = int64(sp.irType.Size)
				stores = append(stores, pendingFieldStore{
					offset: f.Offset,
					irType: sp.irType,
					val:    tmpAddr,
					isAgg:  true,
				})
				continue
			}
			v, err := fb.lowerExprAs(sp.valExpr, sp.goType)
			if err != nil {
				return false, err
			}
			v = fb.convertIfNeeded(v, sp.irType)
			stores = append(stores, pendingFieldStore{
				offset: f.Offset,
				irType: sp.irType,
				val:    v,
			})
		}

		mz := fb.cur.NewValue(OpMemZero, VoidType, dst)
		mz.AuxInt = int64(dstType.Size)
		for _, stOp := range stores {
			fp := fb.cur.NewValue(OpFieldPtr, PtrType(stOp.irType), dst)
			fp.AuxInt = int64(stOp.offset)
			if stOp.isAgg {
				cp := fb.cur.NewValue(OpMemCopy, VoidType, fp, stOp.val)
				cp.AuxInt = int64(stOp.irType.Size)
			} else {
				fb.cur.NewValue(OpStore, VoidType, fp, stOp.val)
			}
		}
		return true, nil

	case TypeArray:
		arrGo, ok := goT.Underlying().(*types.Array)
		if !ok || dstType.Elem.IsAggregate() {
			return false, nil
		}
		stride := AlignUp(dstType.Elem.Size, dstType.Elem.Align)
		type elemSpec struct {
			idx     int64
			valExpr ast.Expr
		}
		specs := make([]elemSpec, 0, len(cl.Elts))
		nextIdx := int64(0)
		for _, elt := range cl.Elts {
			valExpr := elt
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				idxVal, okIdx := evalConstInt(fb.pkg, kv.Key)
				if !okIdx {
					return false, nil
				}
				nextIdx = idxVal
				valExpr = kv.Value
			}
			specs = append(specs, elemSpec{idx: nextIdx, valExpr: valExpr})
			nextIdx++
		}
		vals := make([]*Value, len(specs))
		for i, sp := range specs {
			v, err := fb.lowerExprAs(sp.valExpr, arrGo.Elem())
			if err != nil {
				return false, err
			}
			vals[i] = fb.convertIfNeeded(v, dstType.Elem)
		}
		mz := fb.cur.NewValue(OpMemZero, VoidType, dst)
		mz.AuxInt = int64(dstType.Size)
		for i, sp := range specs {
			idxVal := fb.cur.ConstInt(U32Type, sp.idx)
			ep := fb.cur.NewValue(OpIndexPtr, PtrType(dstType.Elem), dst, idxVal)
			ep.AuxInt = int64(stride)
			fb.cur.NewValue(OpStore, VoidType, ep, vals[i])
		}
		return true, nil
	}
	return false, nil
}

func (fb *funcBuilder) lowerCompositeLit(cl *ast.CompositeLit, goT types.Type, irT *Type) (*Value, *Type, error) {
	slot, addr := fb.allocTemp("__lit", irT)
	fb.zeroLocal(slot, irT)

	switch irT.Kind {
	case TypeStruct:
		st := goT.Underlying().(*types.Struct)
		for i, elt := range cl.Elts {
			var valExpr ast.Expr
			fieldIdx := i
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				keyID := kv.Key.(*ast.Ident)
				for fi, f := range irT.Fields {
					if f.Name == keyID.Name {
						fieldIdx = fi
						break
					}
				}
				valExpr = kv.Value
			} else {
				valExpr = elt
			}
			f := irT.Fields[fieldIdx]
			fp := fb.cur.NewValue(OpFieldPtr, PtrType(f.Type), addr)
			fp.AuxInt = int64(f.Offset)
			if err := fb.assignExprToAddr(fp, f.Type, valExpr, st.Field(fieldIdx).Type()); err != nil {
				return nil, nil, err
			}
		}
		return addr, irT, nil

	case TypeArray:
		arrGo := goT.Underlying().(*types.Array)
		stride := AlignUp(irT.Elem.Size, irT.Elem.Align)
		nextIdx := int64(0)
		for _, elt := range cl.Elts {
			valExpr := elt
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				idxVal, okIdx := evalConstInt(fb.pkg, kv.Key)
				if !okIdx {
					return nil, nil, fmt.Errorf("ir: non-constant array composite index")
				}
				nextIdx = idxVal
				valExpr = kv.Value
			}
			idxVal := fb.cur.ConstInt(U32Type, nextIdx)
			ep := fb.cur.NewValue(OpIndexPtr, PtrType(irT.Elem), addr, idxVal)
			ep.AuxInt = int64(stride)
			if err := fb.assignExprToAddr(ep, irT.Elem, valExpr, arrGo.Elem()); err != nil {
				return nil, nil, err
			}
			nextIdx++
		}
		return addr, irT, nil

	case TypeSlice:
		slGo := goT.Underlying().(*types.Slice)
		maxIdx := uint32(0)
		nextIdx := uint32(0)
		for _, elt := range cl.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				iv, okIdx := evalConstInt(fb.pkg, kv.Key)
				if !okIdx {
					return nil, nil, fmt.Errorf("ir: non-constant slice composite index")
				}
				nextIdx = uint32(iv)
			}
			if nextIdx+1 > maxIdx {
				maxIdx = nextIdx + 1
			}
			nextIdx++
		}
		arrIR := ArrayType(irT.Elem, maxIdx)
		arrSlot, arrAddr := fb.allocTemp("__sl_back", arrIR)
		fb.zeroLocal(arrSlot, arrIR)
		stride := AlignUp(irT.Elem.Size, irT.Elem.Align)
		nextIdx = 0
		for _, elt := range cl.Elts {
			valExpr := elt
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				iv, _ := evalConstInt(fb.pkg, kv.Key)
				nextIdx = uint32(iv)
				valExpr = kv.Value
			}
			ep := fb.cur.NewValue(OpIndexPtr, PtrType(irT.Elem), arrAddr, fb.cur.ConstInt(U32Type, int64(nextIdx)))
			ep.AuxInt = int64(stride)
			if err := fb.assignExprToAddr(ep, irT.Elem, valExpr, slGo.Elem()); err != nil {
				return nil, nil, err
			}
			nextIdx++
		}
		fb.storeStructField(addr, irT, 0, arrAddr)
		fb.storeStructField(addr, irT, 1, fb.cur.ConstInt(I32Type, int64(maxIdx)))
		fb.storeStructField(addr, irT, 2, fb.cur.ConstInt(I32Type, int64(maxIdx)))
		return addr, irT, nil
	}
	return nil, nil, fmt.Errorf("ir: unsupported composite literal type %s", irT.String())
}

func (fb *funcBuilder) lowerSliceExpr(se *ast.SliceExpr, goT types.Type, irT *Type) (*Value, *Type, error) {
	xGoT := fb.pkg.TypesInfo.TypeOf(se.X)
	var basePtr, curLen, curCap *Value
	var elemIR *Type

	switch ty := xGoT.Underlying().(type) {
	case *types.Array:
		var err error
		basePtr, _, err = fb.lowerAggregatePtr(se.X)
		if err != nil {
			return nil, nil, err
		}
		elemIR = fb.l.goTypeToIR(ty.Elem())
		curLen = fb.cur.ConstInt(I32Type, ty.Len())
		curCap = curLen
	case *types.Pointer:
		arr := ty.Elem().Underlying().(*types.Array)
		var err error
		basePtr, err = fb.lowerExpr(se.X)
		if err != nil {
			return nil, nil, err
		}
		elemIR = fb.l.goTypeToIR(arr.Elem())
		curLen = fb.cur.ConstInt(I32Type, arr.Len())
		curCap = curLen
	case *types.Slice:
		slAddr, slT, err := fb.lowerAggregatePtr(se.X)
		if err != nil {
			return nil, nil, err
		}
		elemIR = slT.Elem
		basePtr = fb.loadStructField(slAddr, slT, 0)
		curLen = fb.loadStructField(slAddr, slT, 1)
		curCap = fb.loadStructField(slAddr, slT, 2)
	case *types.Basic:
		if ty.Kind() == types.String {
			strAddr, strT, err := fb.lowerAggregatePtr(se.X)
			if err != nil {
				return nil, nil, err
			}
			elemIR = U8Type
			basePtr = fb.loadStructField(strAddr, strT, 0)
			curLen = fb.loadStructField(strAddr, strT, 1)
			curCap = curLen
		}
	}

	loVal := fb.cur.ConstInt(I32Type, 0)
	if se.Low != nil {
		v, err := fb.lowerExpr(se.Low)
		if err != nil {
			return nil, nil, err
		}
		loVal = fb.convertIfNeeded(v, I32Type)
	}
	hiVal := curLen
	if se.High != nil {
		v, err := fb.lowerExpr(se.High)
		if err != nil {
			return nil, nil, err
		}
		hiVal = fb.convertIfNeeded(v, I32Type)
	}
	maxVal := curCap
	if se.Slice3 && se.Max != nil {
		v, err := fb.lowerExpr(se.Max)
		if err != nil {
			return nil, nil, err
		}
		maxVal = fb.convertIfNeeded(v, I32Type)
	}

	stride := AlignUp(elemIR.Size, elemIR.Align)
	newPtr := fb.cur.NewValue(OpIndexPtr, PtrType(elemIR), basePtr, fb.convertIfNeeded(loVal, U32Type))
	newPtr.AuxInt = int64(stride)
	newLen := fb.cur.NewValue(OpSub, I32Type, hiVal, loVal)
	newCap := fb.cur.NewValue(OpSub, I32Type, maxVal, loVal)

	_, dstAddr := fb.allocTemp("__slice", irT)
	fb.storeStructField(dstAddr, irT, 0, newPtr)
	fb.storeStructField(dstAddr, irT, 1, newLen)
	if irT.Kind == TypeSlice {
		fb.storeStructField(dstAddr, irT, 2, newCap)
	}
	return dstAddr, irT, nil
}

func (fb *funcBuilder) lowerExprAs(expr ast.Expr, targetGoType types.Type) (*Value, error) {
	if targetGoType != nil && types.Identical(targetGoType, fb.l.errorType) {
		unwrapped := unwrapASTParen(expr)
		if isNilExpr(unwrapped) {
			return fb.cur.ConstInt(I32Type, 0), nil
		}
		if tv, ok := fb.pkg.TypesInfo.Types[unwrapped]; ok && tv.Value != nil {
			id := fb.l.sentinelErrorID(tv.Type.String() + ":" + tv.Value.ExactString())
			return fb.cur.ConstInt(I32Type, int64(id)), nil
		}
		if call, ok := unwrapped.(*ast.CallExpr); ok && len(call.Args) == 1 {
			if tv, ok := fb.pkg.TypesInfo.Types[call.Fun]; ok && tv.IsType() {
				if argTV, ok := fb.pkg.TypesInfo.Types[call.Args[0]]; ok && argTV.Value != nil {
					id := fb.l.sentinelErrorID(tv.Type.String() + ":" + argTV.Value.ExactString())
					return fb.cur.ConstInt(I32Type, int64(id)), nil
				}
			}
		}
	}
	return fb.lowerExpr(expr)
}

func (fb *funcBuilder) lowerExpr(expr ast.Expr) (*Value, error) {
	expr = unwrapASTParen(expr)
	goT := fb.pkg.TypesInfo.TypeOf(expr)
	irT := fb.l.goTypeToIR(goT)

	// Compile-time constants.
	if tv, ok := fb.pkg.TypesInfo.Types[expr]; ok && tv.Value != nil {
		if goT != nil && types.Identical(goT, fb.l.errorType) {
			id := fb.l.sentinelErrorID(tv.Type.String() + ":" + tv.Value.ExactString())
			return fb.cur.ConstInt(I32Type, int64(id)), nil
		}
		if isEbitenKeyType(goT) && tv.Value.Kind() == constant.Int {
			if v, ok := constant.Int64Val(tv.Value); ok {
				return fb.cur.ConstInt(U16Type, int64(mapEbitenKeyToPadMask(v))), nil
			}
		}
		switch tv.Value.Kind() {
		case constant.Bool:
			v := int64(0)
			if constant.BoolVal(tv.Value) {
				v = 1
			}
			return fb.cur.ConstInt(irT, v), nil
		case constant.Int:
			if v, ok := constant.Int64Val(tv.Value); ok {
				return fb.cur.ConstInt(irT, v), nil
			}
			if u, ok := constant.Uint64Val(tv.Value); ok {
				return fb.cur.ConstInt(irT, int64(u)), nil
			}
		}
	}

	switch ex := expr.(type) {
	case *ast.TypeAssertExpr:
		if irT.IsAggregate() {
			ptr, _, err := fb.lowerAggregatePtr(ex)
			return ptr, err
		}
		return fb.lowerExpr(ex.X)
	case *ast.Ident:
		if ex.Name == "nil" {
			return fb.cur.ConstInt(irT, 0), nil
		}
		if fn, ok := fb.pkg.TypesInfo.Uses[ex].(*types.Func); ok {
			irFn, err := fb.l.ensureFuncLowered(fn)
			if err != nil {
				return nil, err
			}
			v := fb.cur.NewValue(OpAddrFunc, irT)
			v.AuxSymbol = irFn.Name
			return v, nil
		}
		addr, elemT, err := fb.lowerAddr(ex)
		if err != nil {
			return nil, err
		}
		return fb.cur.NewValue(OpLoad, elemT, addr), nil

	case *ast.FuncLit:
		fb.l.litCounter++
		litName := fmt.Sprintf("%s$lit%d", fb.fn.Name, fb.l.litCounter)
		litIR := fb.buildFuncLitSignature(litName, ex.Type)
		fb.l.unit.Funcs = append(fb.l.unit.Funcs, litIR)
		litFB := &funcBuilder{l: fb.l, pkg: fb.pkg, fn: litIR, locals: make(map[*types.Var]int)}
		if err := litFB.lowerDecl(&ast.FuncDecl{Type: ex.Type, Body: ex.Body}, nil); err != nil {
			return nil, err
		}
		v := fb.cur.NewValue(OpAddrFunc, irT)
		v.AuxSymbol = litName
		return v, nil

	case *ast.UnaryExpr:
		switch ex.Op {
		case token.AND:
			addr, _, err := fb.lowerAddr(ex.X)
			return addr, err
		case token.ADD:
			return fb.lowerExpr(ex.X)
		case token.SUB:
			x, err := fb.lowerExpr(ex.X)
			if err != nil {
				return nil, err
			}
			return fb.cur.NewValue(OpNeg, irT, fb.convertIfNeeded(x, irT)), nil
		case token.XOR:
			x, err := fb.lowerExpr(ex.X)
			if err != nil {
				return nil, err
			}
			return fb.cur.NewValue(OpNot, irT, fb.convertIfNeeded(x, irT)), nil
		case token.NOT:
			x, err := fb.lowerExpr(ex.X)
			if err != nil {
				return nil, err
			}
			return fb.cur.NewValue(OpBoolNot, BoolType, x), nil
		}

	case *ast.CompositeLit:
		if goT != nil {
			if mt, isMap := goT.Underlying().(*types.Map); isMap {
				descG, okMap := fb.l.buildROMapGlobal(fb.pkg, ex, mt)
				if !okMap {
					return nil, fmt.Errorf("ir: map literal must have constant keys and values")
				}
				return fb.addrOfGlobal(descG), nil
			}
		}

	case *ast.StarExpr, *ast.SelectorExpr, *ast.IndexExpr:
		if idx, isIdx := ex.(*ast.IndexExpr); isIdx {
			if xT := fb.pkg.TypesInfo.TypeOf(idx.X); xT != nil {
				if mt, isMap := xT.Underlying().(*types.Map); isMap {
					val, _, _, err := fb.lowerMapGetCall(idx, mt)
					return val, err
				}
			}
		}
		if sel, isSel := ex.(*ast.SelectorExpr); isSel {
			if fn, ok := fb.pkg.TypesInfo.Uses[sel.Sel].(*types.Func); ok && fb.pkg.TypesInfo.Selections[sel] == nil {
				irFn, err := fb.l.ensureFuncLowered(fn)
				if err != nil {
					return nil, err
				}
				v := fb.cur.NewValue(OpAddrFunc, irT)
				v.AuxSymbol = irFn.Name
				return v, nil
			}
		}
		addr, elemT, err := fb.lowerAddr(ex)
		if err != nil {
			return nil, err
		}
		return fb.cur.NewValue(OpLoad, elemT, addr), nil

	case *ast.BinaryExpr:
		return fb.lowerBinary(ex, irT)

	case *ast.CallExpr:
		// 1. fixed.FromFloat / FromFloat16
		if val, handled, err := fb.l.tryEvalFixedFromFloat(fb.pkg, ex); handled {
			if err != nil {
				return nil, err
			}
			return fb.cur.ConstInt(irT, val), nil
		}
		// 2. Type conversion
		if tv, ok := fb.pkg.TypesInfo.Types[ex.Fun]; ok && tv.IsType() && len(ex.Args) == 1 {
			if isIRIntConvTarget(goT) && isIRFloatType(fb.pkg.TypesInfo.TypeOf(ex.Args[0])) {
				fval, okF := fb.l.evalConstFloat64(fb.pkg, ex.Args[0], nil)
				if !okF {
					return nil, fmt.Errorf("ir: non-constant float expression in %s conversion", goT.String())
				}
				return fb.cur.ConstInt(irT, truncateToType(int64(fval), irT)), nil
			}
			if goT != nil && types.Identical(goT, fb.l.errorType) {
				argT := fb.pkg.TypesInfo.TypeOf(ex.Args[0])
				if argTV, ok := fb.pkg.TypesInfo.Types[ex.Args[0]]; ok && argTV.Value != nil {
					id := fb.l.sentinelErrorID(argT.String() + ":" + argTV.Value.ExactString())
					return fb.cur.ConstInt(I32Type, int64(id)), nil
				}
			}
			argVal, err := fb.lowerExpr(ex.Args[0])
			if err != nil {
				return nil, err
			}
			return fb.convertIfNeeded(argVal, irT), nil
		}
		// 3. Builtin functions (len, cap, copy, panic, min, max)
		if id, ok := unwrapASTParen(ex.Fun).(*ast.Ident); ok {
			if b, isBuiltin := fb.pkg.TypesInfo.Uses[id].(*types.Builtin); isBuiltin {
				return fb.lowerBuiltin(b.Name(), ex, irT)
			}
		}
		// 4. reg / dma / comp MMIO & CPU intrinsics
		if val, handled, err := fb.tryLowerRegIntrinsic(ex); handled {
			return val, err
		}
		if val, handled, err := fb.tryLowerDMAIntrinsic(ex); handled {
			return val, err
		}
		if val, handled, err := fb.tryLowerCompIntrinsic(ex); handled {
			return val, err
		}
		// 5. Normal / devirtualized / indirect call
		vals, _, err := fb.lowerCallValues(ex)
		if err != nil {
			return nil, err
		}
		if len(vals) > 0 {
			return vals[0], nil
		}
		return fb.cur.ConstInt(VoidType, 0), nil
	}

	return nil, fmt.Errorf("ir: unsupported expression %T", expr)
}

func (fb *funcBuilder) buildFuncLitSignature(name string, ft *ast.FuncType) *Func {
	fn := &Func{Name: name}
	if ft.Params != nil {
		for _, field := range ft.Params.List {
			t := fb.l.goTypeToIR(fb.pkg.TypesInfo.TypeOf(field.Type))
			n := len(field.Names)
			if n == 0 {
				n = 1
			}
			for i := 0; i < n; i++ {
				pName := fmt.Sprintf("p%d", len(fn.Params))
				if i < len(field.Names) {
					pName = field.Names[i].Name
				}
				fn.Params = append(fn.Params, Param{Name: pName, Type: t})
			}
		}
	}
	if ft.Results != nil {
		for _, field := range ft.Results.List {
			t := fb.l.goTypeToIR(fb.pkg.TypesInfo.TypeOf(field.Type))
			n := len(field.Names)
			if n == 0 {
				n = 1
			}
			for i := 0; i < n; i++ {
				if t.IsAggregate() {
					fn.Params = append(fn.Params, Param{Name: fmt.Sprintf("__ret_%d", i), Type: PtrType(t)})
				} else {
					fn.Results = append(fn.Results, t)
				}
			}
		}
	}
	return fn
}

func (fb *funcBuilder) lowerBinary(ex *ast.BinaryExpr, irT *Type) (*Value, error) {
	// Short-circuit && and ||.
	if ex.Op == token.LAND || ex.Op == token.LOR {
		lhs, err := fb.lowerExpr(ex.X)
		if err != nil {
			return nil, err
		}
		shortBlk := fb.fn.NewBlock("sc_short")
		rhsBlk := fb.fn.NewBlock("sc_rhs")
		mergeBlk := fb.fn.NewBlock("sc_merge")
		resParam := mergeBlk.NewParam(BoolType)

		if ex.Op == token.LAND {
			fb.cur.Term = Terminator{Kind: TermIf, Cond: lhs, Then: rhsBlk, Else: shortBlk}
			fb.cur = shortBlk
			fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{fb.cur.ConstInt(BoolType, 0)}}
		} else {
			fb.cur.Term = Terminator{Kind: TermIf, Cond: lhs, Then: shortBlk, Else: rhsBlk}
			fb.cur = shortBlk
			fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{fb.cur.ConstInt(BoolType, 1)}}
		}

		fb.cur = rhsBlk
		rhs, err := fb.lowerExpr(ex.Y)
		if err != nil {
			return nil, err
		}
		fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{rhs}}
		fb.cur = mergeBlk
		return resParam, nil
	}

	// Comparisons.
	switch ex.Op {
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		return fb.lowerCompare(ex)
	}

	lhs, err := fb.lowerExpr(ex.X)
	if err != nil {
		return nil, err
	}
	rhs, err := fb.lowerExpr(ex.Y)
	if err != nil {
		return nil, err
	}

	if ex.Op == token.AND_NOT {
		lVal := fb.convertIfNeeded(lhs, irT)
		rVal := fb.convertIfNeeded(rhs, irT)
		inv := fb.cur.NewValue(OpNot, irT, rVal)
		return fb.cur.NewValue(OpAnd, irT, lVal, inv), nil
	}

	if ex.Op == token.SHL || ex.Op == token.SHR {
		lVal := fb.convertIfNeeded(lhs, irT)
		rVal := fb.convertIfNeeded(rhs, U32Type)
		op := OpShl
		if ex.Op == token.SHR {
			if irT.IsSigned() {
				op = OpSar
			} else {
				op = OpShr
			}
		}
		return fb.cur.NewValue(op, irT, lVal, rVal), nil
	}

	lVal := fb.convertIfNeeded(lhs, irT)
	rVal := fb.convertIfNeeded(rhs, irT)
	var op OpKind
	switch ex.Op {
	case token.ADD:
		op = OpAdd
	case token.SUB:
		op = OpSub
	case token.MUL:
		op = OpMul
	case token.QUO:
		op = OpDiv
	case token.REM:
		op = OpMod
	case token.AND:
		op = OpAnd
	case token.OR:
		op = OpOr
	case token.XOR:
		op = OpXor
	default:
		return nil, fmt.Errorf("ir: unsupported binary op %s", ex.Op)
	}
	return fb.cur.NewValue(op, irT, lVal, rVal), nil
}

func (fb *funcBuilder) lowerCompare(ex *ast.BinaryExpr) (*Value, error) {
	xt := fb.pkg.TypesInfo.TypeOf(ex.X)
	yt := fb.pkg.TypesInfo.TypeOf(ex.Y)

	// Slice / error / nil comparisons.
	if xt != nil {
		if _, isSlice := xt.Underlying().(*types.Slice); isSlice {
			return fb.lowerSliceNilCompare(ex.X, ex.Op)
		}
	}
	if yt != nil {
		if _, isSlice := yt.Underlying().(*types.Slice); isSlice {
			return fb.lowerSliceNilCompare(ex.Y, ex.Op)
		}
	}

	// error sentinel or nil comparisons (including err == dma.ErrInvalidSize).
	if (xt != nil && types.Identical(xt, fb.l.errorType)) || (yt != nil && types.Identical(yt, fb.l.errorType)) {
		lhs, err := fb.lowerExprAs(ex.X, fb.l.errorType)
		if err != nil {
			return nil, err
		}
		rhs, err := fb.lowerExprAs(ex.Y, fb.l.errorType)
		if err != nil {
			return nil, err
		}
		cmp := fb.cur.NewValue(OpCmp, BoolType, lhs, rhs)
		if ex.Op == token.EQL {
			cmp.AuxCond = CondEQ
		} else {
			cmp.AuxCond = CondNE
		}
		return cmp, nil
	}

	xIR := fb.l.goTypeToIR(xt)
	yIR := fb.l.goTypeToIR(yt)
	cmpType := xIR
	if cmpType.Kind == TypePtr && isNilExpr(ex.X) {
		cmpType = yIR
	}

	if xIR.Kind == TypeSlice && isNilExpr(ex.Y) {
		return fb.lowerSliceNilCompare(ex.X, ex.Op)
	}
	if yIR.Kind == TypeSlice && isNilExpr(ex.X) {
		return fb.lowerSliceNilCompare(ex.Y, ex.Op)
	}
	if isFloat32Type(xt) || isFloat32Type(yt) {
		lhs, err := fb.lowerFloat32AsColorScaledI32(ex.X)
		if err != nil {
			return nil, err
		}
		rhs, err := fb.lowerFloat32AsColorScaledI32(ex.Y)
		if err != nil {
			return nil, err
		}
		var cond CondKind
		switch ex.Op {
		case token.EQL:
			cond = CondEQ
		case token.NEQ:
			cond = CondNE
		case token.LSS:
			cond = CondLT
		case token.LEQ:
			cond = CondLE
		case token.GTR:
			cond = CondGT
		case token.GEQ:
			cond = CondGE
		}
		cmp := fb.cur.NewValue(OpCmp, BoolType, lhs, rhs)
		cmp.AuxCond = cond
		return cmp, nil
	}

	// String comparison.
	if cmpType.Kind == TypeString {
		xp, _, err := fb.lowerAggregatePtr(ex.X)
		if err != nil {
			return nil, err
		}
		yp, _, err := fb.lowerAggregatePtr(ex.Y)
		if err != nil {
			return nil, err
		}
		return fb.lowerStringCmp(xp, yp, ex.Op), nil
	}

	// Struct / array equality.
	if cmpType.IsAggregate() {
		xp, _, err := fb.lowerAggregatePtr(ex.X)
		if err != nil {
			return nil, err
		}
		yp, _, err := fb.lowerAggregatePtr(ex.Y)
		if err != nil {
			return nil, err
		}
		eq := fb.lowerAggregateEq(xp, yp, cmpType)
		if ex.Op == token.NEQ {
			return fb.cur.NewValue(OpBoolNot, BoolType, eq), nil
		}
		return eq, nil
	}

	lhs, err := fb.lowerExpr(ex.X)
	if err != nil {
		return nil, err
	}
	rhs, err := fb.lowerExpr(ex.Y)
	if err != nil {
		return nil, err
	}
	lhs = fb.convertIfNeeded(lhs, cmpType)
	rhs = fb.convertIfNeeded(rhs, cmpType)

	signed := cmpType.IsSigned()
	var cond CondKind
	switch ex.Op {
	case token.EQL:
		cond = CondEQ
	case token.NEQ:
		cond = CondNE
	case token.LSS:
		if signed {
			cond = CondLT
		} else {
			cond = CondULT
		}
	case token.LEQ:
		if signed {
			cond = CondLE
		} else {
			cond = CondULE
		}
	case token.GTR:
		if signed {
			cond = CondGT
		} else {
			cond = CondUGT
		}
	case token.GEQ:
		if signed {
			cond = CondGE
		} else {
			cond = CondUGE
		}
	}
	cmp := fb.cur.NewValue(OpCmp, BoolType, lhs, rhs)
	cmp.AuxCond = cond
	return cmp, nil
}

func isNilExpr(e ast.Expr) bool {
	id, ok := unwrapASTParen(e).(*ast.Ident)
	return ok && id.Name == "nil"
}

func (fb *funcBuilder) lowerSliceNilCompare(sliceExpr ast.Expr, op token.Token) (*Value, error) {
	slAddr, slType, err := fb.lowerAggregatePtr(sliceExpr)
	if err != nil {
		return nil, err
	}
	dataPtr := fb.loadStructField(slAddr, slType, 0)
	cmp := fb.cur.NewValue(OpCmp, BoolType, dataPtr, fb.cur.ConstInt(dataPtr.Type, 0))
	if op == token.EQL {
		cmp.AuxCond = CondEQ
	} else {
		cmp.AuxCond = CondNE
	}
	return cmp, nil
}

func (fb *funcBuilder) lowerStringCmp(xp, yp *Value, op token.Token) *Value {
	if op == token.EQL || op == token.NEQ {
		return fb.lowerStringEq(xp, yp, op == token.NEQ)
	}
	st := StringType()
	xData := fb.loadStructField(xp, st, 0)
	xLen := fb.loadStructField(xp, st, 1)
	yData := fb.loadStructField(yp, st, 0)
	yLen := fb.loadStructField(yp, st, 1)

	// Compute minLen = min(xLen, yLen).
	xLtY := fb.cur.NewValue(OpCmp, BoolType, xLen, yLen)
	xLtY.AuxCond = CondLT
	minXBlk := fb.fn.NewBlock("strcmp_minx")
	minYBlk := fb.fn.NewBlock("strcmp_miny")
	loopInit := fb.fn.NewBlock("strcmp_init")
	minLenParam := loopInit.NewParam(I32Type)
	loopCond := fb.fn.NewBlock("strcmp_cond")
	loopBody := fb.fn.NewBlock("strcmp_body")
	diffBlk := fb.fn.NewBlock("strcmp_diff")
	loopNext := fb.fn.NewBlock("strcmp_next")
	lenCmpBlk := fb.fn.NewBlock("strcmp_len")
	mergeBlk := fb.fn.NewBlock("strcmp_merge")
	resParam := mergeBlk.NewParam(BoolType)

	fb.cur.Term = Terminator{Kind: TermIf, Cond: xLtY, Then: minXBlk, Else: minYBlk}

	fb.cur = minXBlk
	fb.cur.Term = Terminator{Kind: TermJump, Target: loopInit, Args: []*Value{xLen}}

	fb.cur = minYBlk
	fb.cur.Term = Terminator{Kind: TermJump, Target: loopInit, Args: []*Value{yLen}}

	fb.cur = loopInit
	idxSlot, idxAddr := fb.allocTemp("__str_i", I32Type)
	fb.cur.NewValue(OpStore, VoidType, idxAddr, fb.cur.ConstInt(I32Type, 0))
	fb.cur.Term = Terminator{Kind: TermJump, Target: loopCond}

	fb.cur = loopCond
	curI := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(idxSlot, I32Type))
	doneCmp := fb.cur.NewValue(OpCmp, BoolType, curI, minLenParam)
	doneCmp.AuxCond = CondLT
	fb.cur.Term = Terminator{Kind: TermIf, Cond: doneCmp, Then: loopBody, Else: lenCmpBlk}

	fb.cur = loopBody
	curIB := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(idxSlot, I32Type))
	xb := fb.cur.NewValue(OpLoad, U8Type, fb.cur.NewValue(OpPtrAdd, PtrType(U8Type), xData, curIB))
	yb := fb.cur.NewValue(OpLoad, U8Type, fb.cur.NewValue(OpPtrAdd, PtrType(U8Type), yData, curIB))
	bEq := fb.cur.NewValue(OpCmp, BoolType, xb, yb)
	bEq.AuxCond = CondEQ
	fb.cur.Term = Terminator{Kind: TermIf, Cond: bEq, Then: loopNext, Else: diffBlk}

	fb.cur = diffBlk
	byteCmp := fb.cur.NewValue(OpCmp, BoolType, xb, yb)
	if op == token.LSS || op == token.LEQ {
		byteCmp.AuxCond = CondULT
	} else {
		byteCmp.AuxCond = CondUGT
	}
	fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{byteCmp}}

	fb.cur = loopNext
	nextI := fb.cur.NewValue(OpAdd, I32Type,
		fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(idxSlot, I32Type)),
		fb.cur.ConstInt(I32Type, 1))
	fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(idxSlot, I32Type), nextI)
	fb.cur.Term = Terminator{Kind: TermJump, Target: loopCond}

	fb.cur = lenCmpBlk
	lenCmp := fb.cur.NewValue(OpCmp, BoolType, xLen, yLen)
	switch op {
	case token.LSS:
		lenCmp.AuxCond = CondLT
	case token.LEQ:
		lenCmp.AuxCond = CondLE
	case token.GTR:
		lenCmp.AuxCond = CondGT
	case token.GEQ:
		lenCmp.AuxCond = CondGE
	}
	fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{lenCmp}}

	fb.cur = mergeBlk
	return resParam
}

func (fb *funcBuilder) lowerStringEq(xp, yp *Value, invert bool) *Value {
	st := StringType()
	xLen := fb.loadStructField(xp, st, 1)
	yLen := fb.loadStructField(yp, st, 1)
	lenEq := fb.cur.NewValue(OpCmp, BoolType, xLen, yLen)
	lenEq.AuxCond = CondEQ

	loopInit := fb.fn.NewBlock("streq_init")
	falseBlk := fb.fn.NewBlock("streq_false")
	loopCond := fb.fn.NewBlock("streq_cond")
	loopBody := fb.fn.NewBlock("streq_body")
	loopNext := fb.fn.NewBlock("streq_next")
	mergeBlk := fb.fn.NewBlock("streq_merge")
	resParam := mergeBlk.NewParam(BoolType)

	fb.cur.Term = Terminator{Kind: TermIf, Cond: lenEq, Then: loopInit, Else: falseBlk}

	fb.cur = falseBlk
	fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{fb.cur.ConstInt(BoolType, 0)}}

	fb.cur = loopInit
	xData := fb.loadStructField(xp, st, 0)
	yData := fb.loadStructField(yp, st, 0)
	idxSlot, idxAddr := fb.allocTemp("__str_i", I32Type)
	fb.cur.NewValue(OpStore, VoidType, idxAddr, fb.cur.ConstInt(I32Type, 0))
	fb.cur.Term = Terminator{Kind: TermJump, Target: loopCond}

	fb.cur = loopCond
	curI := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(idxSlot, I32Type))
	doneCmp := fb.cur.NewValue(OpCmp, BoolType, curI, xLen)
	doneCmp.AuxCond = CondLT
	trueBlk := fb.fn.NewBlock("streq_true")
	fb.cur.Term = Terminator{Kind: TermIf, Cond: doneCmp, Then: loopBody, Else: trueBlk}

	fb.cur = trueBlk
	fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk, Args: []*Value{fb.cur.ConstInt(BoolType, 1)}}

	fb.cur = loopBody
	curIB := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(idxSlot, I32Type))
	xb := fb.cur.NewValue(OpLoad, U8Type, fb.cur.NewValue(OpPtrAdd, PtrType(U8Type), xData, curIB))
	yb := fb.cur.NewValue(OpLoad, U8Type, fb.cur.NewValue(OpPtrAdd, PtrType(U8Type), yData, curIB))
	bEq := fb.cur.NewValue(OpCmp, BoolType, xb, yb)
	bEq.AuxCond = CondEQ
	fb.cur.Term = Terminator{Kind: TermIf, Cond: bEq, Then: loopNext, Else: falseBlk}

	fb.cur = loopNext
	nextI := fb.cur.NewValue(OpAdd, I32Type,
		fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(idxSlot, I32Type)),
		fb.cur.ConstInt(I32Type, 1))
	fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(idxSlot, I32Type), nextI)
	fb.cur.Term = Terminator{Kind: TermJump, Target: loopCond}

	fb.cur = mergeBlk
	if invert {
		return fb.cur.NewValue(OpBoolNot, BoolType, resParam)
	}
	return resParam
}

func (fb *funcBuilder) lowerAggregateEq(xp, yp *Value, t *Type) *Value {
	res := fb.cur.ConstInt(BoolType, 1)
	switch t.Kind {
	case TypeStruct:
		for _, f := range t.Fields {
			fx := fb.cur.NewValue(OpFieldPtr, PtrType(f.Type), xp)
			fx.AuxInt = int64(f.Offset)
			fy := fb.cur.NewValue(OpFieldPtr, PtrType(f.Type), yp)
			fy.AuxInt = int64(f.Offset)
			var eq *Value
			if f.Type.IsAggregate() {
				eq = fb.lowerAggregateEq(fx, fy, f.Type)
			} else {
				vx := fb.cur.NewValue(OpLoad, f.Type, fx)
				vy := fb.cur.NewValue(OpLoad, f.Type, fy)
				eq = fb.cur.NewValue(OpCmp, BoolType, vx, vy)
				eq.AuxCond = CondEQ
			}
			res = fb.cur.NewValue(OpAnd, BoolType, res, eq)
		}
	case TypeArray:
		stride := AlignUp(t.Elem.Size, t.Elem.Align)
		for i := uint32(0); i < t.Len; i++ {
			idx := fb.cur.ConstInt(U32Type, int64(i))
			ex := fb.cur.NewValue(OpIndexPtr, PtrType(t.Elem), xp, idx)
			ex.AuxInt = int64(stride)
			ey := fb.cur.NewValue(OpIndexPtr, PtrType(t.Elem), yp, idx)
			ey.AuxInt = int64(stride)
			var eq *Value
			if t.Elem.IsAggregate() {
				eq = fb.lowerAggregateEq(ex, ey, t.Elem)
			} else {
				vx := fb.cur.NewValue(OpLoad, t.Elem, ex)
				vy := fb.cur.NewValue(OpLoad, t.Elem, ey)
				eq = fb.cur.NewValue(OpCmp, BoolType, vx, vy)
				eq.AuxCond = CondEQ
			}
			res = fb.cur.NewValue(OpAnd, BoolType, res, eq)
		}
	}
	return res
}

func (fb *funcBuilder) lowerBuiltin(name string, ex *ast.CallExpr, irT *Type) (*Value, error) {
	switch name {
	case "len":
		arg := ex.Args[0]
		if v := resolveGlobalVarExpr(fb.pkg, arg); v != nil && !fb.l.writtenVars[v] {
			if ep, isEmbed := fb.l.embedPayloads[v]; isEmbed {
				return fb.cur.ConstInt(I32Type, int64(ep.dataLen)), nil
			}
		}
		argT := fb.pkg.TypesInfo.TypeOf(arg)
		if ptr, ok := argT.Underlying().(*types.Pointer); ok {
			argT = ptr.Elem()
		}
		if arr, ok := argT.Underlying().(*types.Array); ok {
			return fb.cur.ConstInt(I32Type, arr.Len()), nil
		}
		if _, isMap := argT.Underlying().(*types.Map); isMap {
			mVal, err := fb.lowerExpr(arg)
			if err != nil {
				return nil, err
			}
			lenFn := fb.l.ensureMapLenFunc()
			call := fb.cur.NewValue(OpCall, I32Type, mVal)
			call.AuxSymbol = lenFn.Name
			return call, nil
		}
		addr, aggT, err := fb.lowerAggregatePtr(arg)
		if err != nil {
			return nil, err
		}
		return fb.loadStructField(addr, aggT, 1), nil

	case "cap":
		arg := ex.Args[0]
		if v := resolveGlobalVarExpr(fb.pkg, arg); v != nil && !fb.l.writtenVars[v] {
			if ep, isEmbed := fb.l.embedPayloads[v]; isEmbed {
				return fb.cur.ConstInt(I32Type, int64(ep.dataLen)), nil
			}
		}
		argT := fb.pkg.TypesInfo.TypeOf(arg)
		if ptr, ok := argT.Underlying().(*types.Pointer); ok {
			argT = ptr.Elem()
		}
		if arr, ok := argT.Underlying().(*types.Array); ok {
			return fb.cur.ConstInt(I32Type, arr.Len()), nil
		}
		addr, aggT, err := fb.lowerAggregatePtr(arg)
		if err != nil {
			return nil, err
		}
		return fb.loadStructField(addr, aggT, 2), nil

	case "copy":
		dstAddr, dstT, err := fb.lowerAggregatePtr(ex.Args[0])
		if err != nil {
			return nil, err
		}
		srcAddr, srcT, err := fb.lowerAggregatePtr(ex.Args[1])
		if err != nil {
			return nil, err
		}
		dstPtr := fb.loadStructField(dstAddr, dstT, 0)
		dstLen := fb.loadStructField(dstAddr, dstT, 1)
		srcPtr := fb.loadStructField(srcAddr, srcT, 0)
		srcLen := fb.loadStructField(srcAddr, srcT, 1)

		cmp := fb.cur.NewValue(OpCmp, BoolType, srcLen, dstLen)
		cmp.AuxCond = CondLT
		useSrc := fb.fn.NewBlock("copy_src")
		useDst := fb.fn.NewBlock("copy_dst")
		merge := fb.fn.NewBlock("copy_merge")
		nVal := merge.NewParam(I32Type)
		fb.cur.Term = Terminator{Kind: TermIf, Cond: cmp, Then: useSrc, Else: useDst}
		fb.cur = useSrc
		fb.cur.Term = Terminator{Kind: TermJump, Target: merge, Args: []*Value{srcLen}}
		fb.cur = useDst
		fb.cur.Term = Terminator{Kind: TermJump, Target: merge, Args: []*Value{dstLen}}
		fb.cur = merge

		stride := AlignUp(dstT.Elem.Size, dstT.Elem.Align)
		byteLen := fb.cur.NewValue(OpMul, I32Type, nVal, fb.cur.ConstInt(I32Type, int64(stride)))
		fb.cur.NewValue(OpMemCopyDyn, VoidType, dstPtr, srcPtr, byteLen)
		return nVal, nil

	case "make":
		v, _, err := fb.lowerMakeCall(ex, irT)
		return v, err

	case "append":
		addr, _, err := fb.lowerAppend(ex, irT)
		return addr, err

	case "delete":
		if err := fb.lowerMapDeleteCall(ex); err != nil {
			return nil, err
		}
		return fb.cur.ConstInt(VoidType, 0), nil

	case "min", "max":
		isInt := irT != nil && (irT.Kind == TypeI8 || irT.Kind == TypeU8 || irT.Kind == TypeI16 || irT.Kind == TypeU16 || irT.Kind == TypeI32 || irT.Kind == TypeU32)
		if len(ex.Args) == 0 || !isInt {
			return nil, fmt.Errorf("ir: unsupported %s builtin on type %v", name, irT)
		}
		acc, err := fb.lowerExpr(ex.Args[0])
		if err != nil {
			return nil, err
		}
		acc = fb.convertIfNeeded(acc, irT)
		var cond CondKind
		if name == "min" {
			if irT.IsSigned() {
				cond = CondLT
			} else {
				cond = CondULT
			}
		} else {
			if irT.IsSigned() {
				cond = CondGT
			} else {
				cond = CondUGT
			}
		}
		for _, arg := range ex.Args[1:] {
			rhs, err := fb.lowerExpr(arg)
			if err != nil {
				return nil, err
			}
			rhs = fb.convertIfNeeded(rhs, irT)
			cmp := fb.cur.NewValue(OpCmp, BoolType, rhs, acc)
			cmp.AuxCond = cond
			takeRHS := fb.fn.NewBlock(name + "_rhs")
			keepAcc := fb.fn.NewBlock(name + "_acc")
			merge := fb.fn.NewBlock(name + "_merge")
			res := merge.NewParam(irT)
			fb.cur.Term = Terminator{Kind: TermIf, Cond: cmp, Then: takeRHS, Else: keepAcc}
			fb.cur = takeRHS
			fb.cur.Term = Terminator{Kind: TermJump, Target: merge, Args: []*Value{rhs}}
			fb.cur = keepAcc
			fb.cur.Term = Terminator{Kind: TermJump, Target: merge, Args: []*Value{acc}}
			fb.cur = merge
			acc = res
		}
		return acc, nil

	case "panic":
		msg := "panic"
		if len(ex.Args) == 1 {
			if tv, ok := fb.pkg.TypesInfo.Types[ex.Args[0]]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
				msg = constant.StringVal(tv.Value)
			}
		}
		fb.cur.Term = Terminator{Kind: TermTrap, TrapMsg: msg}
		fb.cur = fb.fn.NewBlock("after_panic")
		return fb.cur.ConstInt(irT, 0), nil
	}
	return nil, fmt.Errorf("ir: unsupported builtin %s", name)
}

func (fb *funcBuilder) tryLowerRegIntrinsic(call *ast.CallExpr) (*Value, bool, error) {
	fn := resolveCalledFunc(fb.pkg, call)
	if fn == nil || fn.Pkg() == nil || !isPkgSuffix(fn.Pkg().Path(), "/internal/hal/reg") {
		return nil, false, nil
	}
	switch fn.Name() {
	case "Read8", "Read16", "Read32":
		addr, err := fb.lowerExpr(call.Args[0])
		if err != nil {
			return nil, true, err
		}
		addr = fb.convertIfNeeded(addr, U32Type)
		retT := U8Type
		if fn.Name() == "Read16" {
			retT = U16Type
		} else if fn.Name() == "Read32" {
			retT = U32Type
		}
		return fb.cur.NewValue(OpMMIOLoad, retT, addr), true, nil

	case "Write8", "Write16", "Write32":
		addr, err := fb.lowerExpr(call.Args[0])
		if err != nil {
			return nil, true, err
		}
		val, err := fb.lowerExpr(call.Args[1])
		if err != nil {
			return nil, true, err
		}
		addr = fb.convertIfNeeded(addr, U32Type)
		valT := U8Type
		if fn.Name() == "Write16" {
			valT = U16Type
		} else if fn.Name() == "Write32" {
			valT = U32Type
		}
		val = fb.convertIfNeeded(val, valT)
		fb.cur.NewValue(OpMMIOStore, VoidType, addr, val)
		return fb.cur.ConstInt(VoidType, 0), true, nil

	case "Nop":
		fb.cur.NewValue(OpNop, VoidType)
		return fb.cur.ConstInt(VoidType, 0), true, nil

	case "DisableInterrupts":
		retT := VoidType
		if sig, ok := fn.Type().(*types.Signature); ok && sig.Results() != nil && sig.Results().Len() == 1 {
			retT = U16Type
		}
		return fb.cur.NewValue(OpDisableIRQ, retT), true, nil

	case "EnableInterrupts":
		var args []*Value
		if len(call.Args) == 1 {
			prev, err := fb.lowerExpr(call.Args[0])
			if err != nil {
				return nil, true, err
			}
			args = append(args, fb.convertIfNeeded(prev, U16Type))
		}
		fb.cur.NewValue(OpEnableIRQ, VoidType, args...)
		return fb.cur.ConstInt(VoidType, 0), true, nil

	case "WaitVBlank":
		fb.cur.NewValue(OpWaitVBlank, VoidType)
		return fb.cur.ConstInt(VoidType, 0), true, nil

	case "StringDataAddr":
		if len(call.Args) != 1 {
			return nil, true, fmt.Errorf("ir: reg.StringDataAddr expects 1 argument, got %d", len(call.Args))
		}
		arg := unwrapASTParen(call.Args[0])
		if v := resolveGlobalVarExpr(fb.pkg, arg); v != nil && !fb.l.writtenVars[v] {
			if ep, isEmbed := fb.l.embedPayloads[v]; isEmbed {
				if ep.dataLen == 0 {
					return fb.cur.ConstInt(U32Type, 0), true, nil
				}
				ptr := fb.addrOfGlobal(ep.backing)
				return fb.convertIfNeeded(ptr, U32Type), true, nil
			}
		}
		if tv, ok := fb.pkg.TypesInfo.Types[arg]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
			s := constant.StringVal(tv.Value)
			if len(s) == 0 {
				return fb.cur.ConstInt(U32Type, 0), true, nil
			}
			sg := fb.l.internStringGlobal(s)
			ptr := fb.addrOfGlobal(sg)
			return fb.convertIfNeeded(ptr, U32Type), true, nil
		}
		addr, aggT, err := fb.lowerAggregatePtr(arg)
		if err != nil {
			return nil, true, err
		}
		if aggT == nil || aggT.Kind != TypeString {
			return nil, true, fmt.Errorf("ir: reg.StringDataAddr expects string, got %v", aggT)
		}
		ptr := fb.loadStructField(addr, aggT, 0)
		return fb.convertIfNeeded(ptr, U32Type), true, nil

	case "BytesDataAddr":
		if len(call.Args) != 1 {
			return nil, true, fmt.Errorf("ir: reg.BytesDataAddr expects 1 argument, got %d", len(call.Args))
		}
		arg := unwrapASTParen(call.Args[0])
		addr, aggT, err := fb.lowerAggregatePtr(arg)
		if err != nil {
			return nil, true, err
		}
		if aggT == nil || aggT.Kind != TypeSlice {
			return nil, true, fmt.Errorf("ir: reg.BytesDataAddr expects []byte slice, got %v", aggT)
		}
		ptr := fb.loadStructField(addr, aggT, 0)
		return fb.convertIfNeeded(ptr, U32Type), true, nil

	case "MakeString":
		if len(call.Args) != 2 {
			return nil, true, fmt.Errorf("ir: reg.MakeString expects 2 arguments, got %d", len(call.Args))
		}
		ptrVal, err := fb.lowerExpr(call.Args[0])
		if err != nil {
			return nil, true, err
		}
		lenVal, err := fb.lowerExpr(call.Args[1])
		if err != nil {
			return nil, true, err
		}
		strT := fb.l.goTypeToIR(types.Typ[types.String])
		_, strAddr := fb.allocTemp("__mkstr", strT)
		fb.storeStructField(strAddr, strT, 0, fb.convertIfNeeded(ptrVal, strT.Fields[0].Type))
		fb.storeStructField(strAddr, strT, 1, fb.convertIfNeeded(lenVal, strT.Fields[1].Type))
		return strAddr, true, nil

	case "MakeBytes":
		if len(call.Args) != 2 {
			return nil, true, fmt.Errorf("ir: reg.MakeBytes expects 2 arguments, got %d", len(call.Args))
		}
		ptrVal, err := fb.lowerExpr(call.Args[0])
		if err != nil {
			return nil, true, err
		}
		lenVal, err := fb.lowerExpr(call.Args[1])
		if err != nil {
			return nil, true, err
		}
		sliceT := fb.l.goTypeToIR(types.NewSlice(types.Typ[types.Byte]))
		_, sliceAddr := fb.allocTemp("__mkbytes", sliceT)
		fb.storeStructField(sliceAddr, sliceT, 0, fb.convertIfNeeded(ptrVal, sliceT.Fields[0].Type))
		fb.storeStructField(sliceAddr, sliceT, 1, fb.convertIfNeeded(lenVal, sliceT.Fields[1].Type))
		fb.storeStructField(sliceAddr, sliceT, 2, fb.convertIfNeeded(lenVal, sliceT.Fields[2].Type))
		return sliceAddr, true, nil

	case "EmitM68k":
		if call.Ellipsis.IsValid() {
			return nil, true, fmt.Errorf("ir: reg.EmitM68k does not support variadic slice expansion")
		}
		words := make([]uint16, len(call.Args))
		for i, argExpr := range call.Args {
			val, ok := fb.l.evalStaticScalar(fb.pkg, argExpr)
			if !ok || val < 0 || val > 0xFFFF {
				return nil, true, fmt.Errorf("ir: reg.EmitM68k argument %d must be a compile-time uint16 constant", i)
			}
			words[i] = uint16(val)
		}
		v := fb.cur.NewValue(OpAsmWords, VoidType)
		v.AuxWords = words
		return fb.cur.ConstInt(VoidType, 0), true, nil

	case "Asm":
		if len(call.Args) != 1 {
			return nil, true, fmt.Errorf("ir: reg.Asm expects 1 argument, got %d", len(call.Args))
		}
		arg := unwrapASTParen(call.Args[0])
		tv, ok := fb.pkg.TypesInfo.Types[arg]
		if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
			return nil, true, fmt.Errorf("ir: reg.Asm expects a constant string literal")
		}
		v := fb.cur.NewValue(OpAsm, VoidType)
		v.AuxSymbol = constant.StringVal(tv.Value)
		return fb.cur.ConstInt(VoidType, 0), true, nil
	}
	return nil, false, nil
}

func (fb *funcBuilder) tryLowerDMAIntrinsic(call *ast.CallExpr) (*Value, bool, error) {
	fn := resolveCalledFunc(fb.pkg, call)
	if fn == nil || fn.Pkg() == nil {
		return nil, false, nil
	}
	pkgPath := fn.Pkg().Path()
	var op OpKind
	switch {
	case isPkgSuffix(pkgPath, "/internal/hal/dma") && fn.Name() == "Invalidate":
		op = OpCacheInvalidate
	case isPkgSuffix(pkgPath, "/internal/hal/dma") && fn.Name() == "Clean":
		op = OpCacheClean
	case (isPkgSuffix(pkgPath, "/internal/hal/m32x") || isPkgSuffix(pkgPath, "/hw/32x")) && fn.Name() == "InvalidateCache":
		op = OpCacheInvalidate
	case (isPkgSuffix(pkgPath, "/internal/hal/m32x") || isPkgSuffix(pkgPath, "/hw/32x")) && fn.Name() == "CleanCache":
		op = OpCacheClean
	default:
		return nil, false, nil
	}
	if len(call.Args) != 2 {
		return nil, true, fmt.Errorf("ir: %s expects 2 arguments (addr, size), got %d", fn.Name(), len(call.Args))
	}
	addr, err := fb.lowerExpr(call.Args[0])
	if err != nil {
		return nil, true, err
	}
	size, err := fb.lowerExpr(call.Args[1])
	if err != nil {
		return nil, true, err
	}
	addr = fb.convertIfNeeded(addr, U32Type)
	size = fb.convertIfNeeded(size, U32Type)
	fb.cur.NewValue(op, VoidType, addr, size)
	return fb.cur.ConstInt(VoidType, 0), true, nil
}

func (fb *funcBuilder) lowerBytesOrStringPtrLen(expr ast.Expr, isString bool) (*Value, *Value, error) {
	arg := unwrapASTParen(expr)
	if v := resolveGlobalVarExpr(fb.pkg, arg); v != nil && !fb.l.writtenVars[v] {
		if ep, isEmbed := fb.l.embedPayloads[v]; isEmbed {
			if ep.dataLen == 0 {
				return fb.cur.ConstInt(PtrType(U8Type), 0), fb.cur.ConstInt(I32Type, 0), nil
			}
			return fb.addrOfGlobal(ep.backing), fb.cur.ConstInt(I32Type, int64(ep.dataLen)), nil
		}
	}
	if isString {
		if tv, ok := fb.pkg.TypesInfo.Types[arg]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
			s := constant.StringVal(tv.Value)
			if len(s) == 0 {
				return fb.cur.ConstInt(PtrType(U8Type), 0), fb.cur.ConstInt(I32Type, 0), nil
			}
			sg := fb.l.internStringGlobal(s)
			return fb.addrOfGlobal(sg), fb.cur.ConstInt(I32Type, int64(len(s))), nil
		}
	}
	addr, aggT, err := fb.lowerAggregatePtr(arg)
	if err != nil {
		return nil, nil, err
	}
	return fb.loadStructField(addr, aggT, 0), fb.loadStructField(addr, aggT, 1), nil
}

func (fb *funcBuilder) tryLowerCompIntrinsic(call *ast.CallExpr) (*Value, bool, error) {
	fn := resolveCalledFunc(fb.pkg, call)
	if fn == nil || fn.Pkg() == nil || !isPkgSuffix(fn.Pkg().Path(), "/compress") {
		return nil, false, nil
	}
	switch fn.Name() {
	case "ZX0Unpack", "ZX0UnpackString":
		if len(call.Args) != 2 {
			return nil, true, fmt.Errorf("ir: comp.%s expects 2 arguments, got %d", fn.Name(), len(call.Args))
		}
		isStr := fn.Name() == "ZX0UnpackString"
		srcPtr, srcLen, err := fb.lowerBytesOrStringPtrLen(call.Args[0], isStr)
		if err != nil {
			return nil, true, err
		}
		dstPtr, dstLen, err := fb.lowerBytesOrStringPtrLen(call.Args[1], false)
		if err != nil {
			return nil, true, err
		}
		return fb.cur.NewValue(OpZX0Unpack, I32Type, dstPtr, dstLen, srcPtr, srcLen), true, nil

	case "UFTCUnpack", "UFTCUnpackString":
		if len(call.Args) != 4 {
			return nil, true, fmt.Errorf("ir: comp.%s expects 4 arguments, got %d", fn.Name(), len(call.Args))
		}
		isStr := fn.Name() == "UFTCUnpackString"
		srcPtr, srcLen, err := fb.lowerBytesOrStringPtrLen(call.Args[0], isStr)
		if err != nil {
			return nil, true, err
		}
		dstPtr, dstLen, err := fb.lowerBytesOrStringPtrLen(call.Args[1], false)
		if err != nil {
			return nil, true, err
		}
		startTile, err := fb.lowerExpr(call.Args[2])
		if err != nil {
			return nil, true, err
		}
		numTiles, err := fb.lowerExpr(call.Args[3])
		if err != nil {
			return nil, true, err
		}
		startTile = fb.convertIfNeeded(startTile, U16Type)
		numTiles = fb.convertIfNeeded(numTiles, U16Type)
		fb.cur.NewValue(OpUFTCUnpack, VoidType, dstPtr, dstLen, srcPtr, srcLen, startTile, numTiles)
		return fb.cur.ConstInt(VoidType, 0), true, nil
	}
	return nil, false, nil
}

func (fb *funcBuilder) tryLowerZ80Launch(call *ast.CallExpr) ([]*Value, []types.Type, bool, error) {
	if fb.l.arch != ArchM68k {
		return nil, nil, false, nil
	}
	var launchFn *types.Func
	switch fun := unwrapASTParen(call.Fun).(type) {
	case *ast.Ident:
		launchFn, _ = fb.pkg.TypesInfo.Uses[fun].(*types.Func)
	case *ast.SelectorExpr:
		if fb.pkg.TypesInfo.Selections[fun] == nil {
			launchFn, _ = fb.pkg.TypesInfo.Uses[fun.Sel].(*types.Func)
		}
	}
	if launchFn == nil || launchFn.Pkg() == nil || !isPkgSuffix(launchFn.Pkg().Path(), "github.com/danicat/chibiten/hw/z80") || launchFn.Name() != "Launch" {
		return nil, nil, false, nil
	}
	if len(call.Args) != 1 || call.Ellipsis.IsValid() {
		return nil, nil, true, fmt.Errorf("ir: z80.Launch expects 1 static package-level func() argument")
	}
	arg := unwrapASTParen(call.Args[0])
	var entryFn *types.Func
	switch ex := arg.(type) {
	case *ast.Ident:
		entryFn, _ = fb.pkg.TypesInfo.Uses[ex].(*types.Func)
	case *ast.SelectorExpr:
		if fb.pkg.TypesInfo.Selections[ex] == nil {
			entryFn, _ = fb.pkg.TypesInfo.Uses[ex.Sel].(*types.Func)
		}
	}
	if entryFn == nil {
		return nil, nil, true, fmt.Errorf("ir: z80.Launch requires a statically known package-level func() (no closures or variables)")
	}
	sig, ok := entryFn.Type().(*types.Signature)
	if !ok || sig.Recv() != nil || (sig.Params() != nil && sig.Params().Len() != 0) || (sig.Results() != nil && sig.Results().Len() != 0) {
		return nil, nil, true, fmt.Errorf("ir: z80.Launch entry %s must have signature func()", entryFn.FullName())
	}

	launchImgObj := launchFn.Pkg().Scope().Lookup("launchImage")
	launchImgFn, ok := launchImgObj.(*types.Func)
	if !ok {
		return nil, nil, true, fmt.Errorf("ir: chibiten/hw/z80 missing internal launchImage helper")
	}
	launchImgIR, err := fb.l.ensureFuncLowered(launchImgFn)
	if err != nil {
		return nil, nil, true, err
	}

	spec := fb.l.registerZ80Launch(entryFn)
	strPtr := fb.cur.NewValue(OpAddrGlobal, PtrType(StringType()))
	strPtr.AuxSymbol = spec.strGlobal.Name
	callVal := fb.cur.NewValue(OpCall, VoidType, strPtr)
	callVal.AuxSymbol = launchImgIR.Name
	return []*Value{callVal}, nil, true, nil
}

func (fb *funcBuilder) tryLowerSegaCDRun(call *ast.CallExpr) ([]*Value, []types.Type, bool, error) {
	fun := unwrapASTParen(call.Fun)
	switch ex := fun.(type) {
	case *ast.IndexExpr:
		fun = unwrapASTParen(ex.X)
	case *ast.IndexListExpr:
		fun = unwrapASTParen(ex.X)
	}
	var instIdent *ast.Ident
	switch ex := fun.(type) {
	case *ast.Ident:
		instIdent = ex
	case *ast.SelectorExpr:
		if fb.pkg.TypesInfo.Selections[ex] == nil {
			instIdent = ex.Sel
		}
	}
	if instIdent == nil {
		return nil, nil, false, nil
	}
	runFn, ok := fb.pkg.TypesInfo.Uses[instIdent].(*types.Func)
	if !ok || runFn == nil || runFn.Pkg() == nil || !isPkgSuffix(runFn.Pkg().Path(), "/segacd") {
		return nil, nil, false, nil
	}

	var hwName, stepName string
	var isSub bool
	switch runFn.Name() {
	case "Run":
		return nil, nil, true, fmt.Errorf("ir: segacd.Run is for desktop/headless runs only; console targets must use segacd.RunMain (Main-68K) and segacd.RunSub (Sub-68K)")
	case "RunMain":
		if fb.l.arch != ArchM68k {
			return nil, nil, true, fmt.Errorf("ir: segacd.RunMain is only valid on Main-68K target (got %s)", fb.l.arch.String())
		}
		hwName = "runMainHW"
		stepName = "Draw"
	case "RunSub":
		if fb.l.arch != ArchSub68k {
			return nil, nil, true, fmt.Errorf("ir: segacd.RunSub is only valid on Sub-68K target (got %s)", fb.l.arch.String())
		}
		hwName = "runSubHW"
		stepName = "Update"
		isSub = true
	default:
		return nil, nil, false, nil
	}

	if len(call.Args) != 2 || call.Ellipsis.IsValid() {
		return nil, nil, true, fmt.Errorf("ir: segacd.%s expects 2 arguments (app, cfg)", runFn.Name())
	}
	inst, ok := fb.pkg.TypesInfo.Instances[instIdent]
	if !ok || inst.TypeArgs == nil || inst.TypeArgs.Len() < 1 {
		return nil, nil, true, fmt.Errorf("ir: segacd.%s missing concrete FrameState type argument", runFn.Name())
	}
	frameGoT := inst.TypeArgs.At(0)
	if _, isParam := frameGoT.(*types.TypeParam); isParam {
		return nil, nil, true, fmt.Errorf("ir: segacd.%s requires a concrete FrameState type argument, got generic type parameter %s", runFn.Name(), frameGoT.String())
	}
	frameIR := fb.l.goTypeToIR(frameGoT)
	LayoutType(fb.l.arch, frameIR)

	hwObj := runFn.Pkg().Scope().Lookup(hwName)
	hwFn, ok := hwObj.(*types.Func)
	if !ok {
		return nil, nil, true, fmt.Errorf("ir: segacd package missing internal %s runtime helper", hwName)
	}
	hwIR, err := fb.l.ensureFuncLowered(hwFn)
	if err != nil {
		return nil, nil, true, err
	}
	if len(hwIR.Params) < 5 {
		return nil, nil, true, fmt.Errorf("ir: unexpected %s parameter count %d", hwName, len(hwIR.Params))
	}

	appArg := call.Args[0]
	appGoT := fb.pkg.TypesInfo.TypeOf(appArg)
	if appGoT == nil {
		return nil, nil, true, fmt.Errorf("ir: segacd.%s app argument missing type", runFn.Name())
	}
	if _, isIface := appGoT.Underlying().(*types.Interface); isIface {
		return nil, nil, true, fmt.Errorf("ir: segacd.%s requires a concrete app type, got interface %s", runFn.Name(), appGoT.String())
	}

	var appPtr *Value
	var appElemIR *Type
	if ptrT, isPtr := appGoT.Underlying().(*types.Pointer); isPtr {
		v, err := fb.lowerExpr(appArg)
		if err != nil {
			return nil, nil, true, err
		}
		appPtr = fb.convertIfNeeded(v, PtrType(U8Type))
		appElemIR = fb.l.goTypeToIR(ptrT.Elem())
	} else {
		addr, elemT, err := fb.lowerAggregatePtrOrScalarAddr(appArg)
		if err != nil {
			return nil, nil, true, err
		}
		appPtr = fb.convertIfNeeded(addr, PtrType(U8Type))
		appElemIR = elemT
	}

	initObj, initIdx, _ := types.LookupFieldOrMethod(appGoT, true, fb.pkg.Types, "Init")
	initGoFn, ok := initObj.(*types.Func)
	if !ok {
		return nil, nil, true, fmt.Errorf("ir: %s missing Init method for segacd.%s", appGoT.String(), runFn.Name())
	}
	stepObj, stepIdx, _ := types.LookupFieldOrMethod(appGoT, true, fb.pkg.Types, stepName)
	stepGoFn, ok := stepObj.(*types.Func)
	if !ok {
		return nil, nil, true, fmt.Errorf("ir: %s missing %s method for segacd.%s", appGoT.String(), stepName, runFn.Name())
	}

	initIR, err := fb.l.ensureFuncLowered(initGoFn)
	if err != nil {
		return nil, nil, true, err
	}
	stepIR, err := fb.l.ensureFuncLowered(stepGoFn)
	if err != nil {
		return nil, nil, true, err
	}

	buildRecv := func(b *BasicBlock, rawAppPtr *Value, method *types.Func, idxPath []int) *Value {
		curPtr := b.NewValue(OpConvert, PtrType(appElemIR), rawAppPtr)
		curType := appElemIR
		for i := 0; i < len(idxPath)-1; i++ {
			f := curType.Fields[idxPath[i]]
			fp := b.NewValue(OpFieldPtr, PtrType(f.Type), curPtr)
			fp.AuxInt = int64(f.Offset)
			curPtr = fp
			curType = f.Type
			if curType.Kind == TypePtr {
				curPtr = b.NewValue(OpLoad, curType, curPtr)
				curType = curType.Elem
			}
		}
		recvIR := fb.l.goTypeToIR(method.Type().(*types.Signature).Recv().Type())
		if recvIR.Kind == TypePtr {
			return b.NewValue(OpConvert, recvIR, curPtr)
		}
		if recvIR.IsAggregate() {
			return b.NewValue(OpConvert, PtrType(recvIR), curPtr)
		}
		return b.NewValue(OpLoad, recvIR, curPtr)
	}

	initFnT := hwIR.Params[3].Type
	stepFnT := hwIR.Params[4].Type
	fb.l.litCounter++
	seqID := fb.l.litCounter

	initWrap := &Func{
		Name: fmt.Sprintf("__segacd_init_%d", seqID),
		Params: []Param{
			{Name: "app", Type: initFnT.Params[0]},
			{Name: "ctx", Type: initFnT.Params[1]},
		},
		Results: []*Type{I32Type},
	}
	{
		b := initWrap.NewBlock("entry")
		pApp := b.NewValue(OpParam, initFnT.Params[0])
		pApp.AuxInt = 0
		pCtx := b.NewValue(OpParam, initFnT.Params[1])
		pCtx.AuxInt = 1
		recv := buildRecv(b, pApp, initGoFn, initIdx)
		res := b.NewValue(OpCall, I32Type, recv, pCtx)
		res.AuxSymbol = initIR.Name
		b.Term = Terminator{Kind: TermRet, Results: []*Value{res}}
		fb.l.unit.Funcs = append(fb.l.unit.Funcs, initWrap)
	}

	var stepWrap *Func
	if !isSub {
		stepWrap = &Func{
			Name: fmt.Sprintf("__segacd_draw_%d", seqID),
			Params: []Param{
				{Name: "app", Type: stepFnT.Params[0]},
				{Name: "ctx", Type: stepFnT.Params[1]},
				{Name: "addr", Type: stepFnT.Params[2]},
			},
		}
		b := stepWrap.NewBlock("entry")
		pApp := b.NewValue(OpParam, stepFnT.Params[0])
		pApp.AuxInt = 0
		pCtx := b.NewValue(OpParam, stepFnT.Params[1])
		pCtx.AuxInt = 1
		pAddr := b.NewValue(OpParam, stepFnT.Params[2])
		pAddr.AuxInt = 2
		recv := buildRecv(b, pApp, stepGoFn, stepIdx)
		framePtr := b.NewValue(OpConvert, PtrType(frameIR), pAddr)
		c := b.NewValue(OpCall, VoidType, recv, pCtx, framePtr)
		c.AuxSymbol = stepIR.Name
		b.Term = Terminator{Kind: TermRet}
		fb.l.unit.Funcs = append(fb.l.unit.Funcs, stepWrap)
	} else {
		stepWrap = &Func{
			Name: fmt.Sprintf("__segacd_update_%d", seqID),
			Params: []Param{
				{Name: "app", Type: stepFnT.Params[0]},
				{Name: "ctx", Type: stepFnT.Params[1]},
				{Name: "in", Type: stepFnT.Params[2]},
				{Name: "addr", Type: stepFnT.Params[3]},
			},
			Results: []*Type{I32Type},
		}
		b := stepWrap.NewBlock("entry")
		pApp := b.NewValue(OpParam, stepFnT.Params[0])
		pApp.AuxInt = 0
		pCtx := b.NewValue(OpParam, stepFnT.Params[1])
		pCtx.AuxInt = 1
		pIn := b.NewValue(OpParamAddr, PtrType(stepFnT.Params[2]))
		pIn.AuxInt = 2
		pAddr := b.NewValue(OpParam, stepFnT.Params[3])
		pAddr.AuxInt = 3
		recv := buildRecv(b, pApp, stepGoFn, stepIdx)
		framePtr := b.NewValue(OpConvert, PtrType(frameIR), pAddr)
		res := b.NewValue(OpCall, I32Type, recv, pCtx, pIn, framePtr)
		res.AuxSymbol = stepIR.Name
		b.Term = Terminator{Kind: TermRet, Results: []*Value{res}}
		fb.l.unit.Funcs = append(fb.l.unit.Funcs, stepWrap)
	}

	cfgPtr, _, err := fb.lowerAggregatePtr(call.Args[1])
	if err != nil {
		return nil, nil, true, err
	}
	initRef := fb.cur.NewValue(OpAddrFunc, initFnT)
	initRef.AuxSymbol = initWrap.Name
	stepRef := fb.cur.NewValue(OpAddrFunc, stepFnT)
	stepRef.AuxSymbol = stepWrap.Name

	callVal := fb.cur.NewValue(OpCall, I32Type,
		cfgPtr,
		fb.cur.ConstInt(U32Type, int64(frameIR.Size)),
		appPtr,
		initRef,
		stepRef,
	)
	callVal.AuxSymbol = hwIR.Name
	return []*Value{callVal}, []types.Type{fb.l.errorType}, true, nil
}

// checkS32XCrossCPULayout verifies that t is a flat cross-CPU value type with
// identical binary size and field offsets on both 68000 (2-byte aligned 32-bit)
// and SH-2 (4-byte aligned 32-bit) so FrameState streamed over DREQ has zero
// layout skew between Main-68K, Master SH-2, and Slave SH-2.
func checkS32XCrossCPULayout(t types.Type, path string) (size68k, align68k, sizeSH2, alignSH2 uint32, err error) {
	if t == nil {
		return 0, 1, 0, 1, fmt.Errorf("ir: s32x FrameState type must not be nil")
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch u.Kind() {
		case types.Bool, types.Int8, types.Uint8:
			return 1, 1, 1, 1, nil
		case types.Int16, types.Uint16:
			return 2, 2, 2, 2, nil
		case types.Int, types.Uint, types.Int32, types.Uint32:
			return 4, 2, 4, 4, nil
		default:
			return 0, 0, 0, 0, fmt.Errorf("ir: s32x FrameState %s uses unsupported basic type %s", path, t.String())
		}
	case *types.Array:
		es68, ea68, esSH, eaSH, err := checkS32XCrossCPULayout(u.Elem(), path+"[]")
		if err != nil {
			return 0, 0, 0, 0, err
		}
		st68 := AlignUp(es68, ea68)
		stSH := AlignUp(esSH, eaSH)
		if st68 != stSH {
			return 0, 0, 0, 0, fmt.Errorf("ir: s32x FrameState %s array element stride differs between 68K (%d B) and SH-2 (%d B); pad struct to 4-byte multiple", path, st68, stSH)
		}
		n := uint32(u.Len())
		return n * st68, ea68, n * stSH, eaSH, nil
	case *types.Struct:
		var off68, offSH uint32
		maxA68, maxASH := uint32(1), uint32(1)
		for i := 0; i < u.NumFields(); i++ {
			f := u.Field(i)
			fp := f.Name()
			if path != "" {
				fp = path + "." + fp
			}
			fs68, fa68, fsSH, faSH, err := checkS32XCrossCPULayout(f.Type(), fp)
			if err != nil {
				return 0, 0, 0, 0, err
			}
			if fs68 >= 2 && fa68 < 2 {
				fa68 = 2
			}
			off68 = AlignUp(off68, fa68)
			offSH = AlignUp(offSH, faSH)
			if off68 != offSH {
				return 0, 0, 0, 0, fmt.Errorf("ir: s32x FrameState field %s has offset %d on 68K vs %d on SH-2; reorder or pad preceding fields so 32-bit fields start on 4-byte boundaries", fp, off68, offSH)
			}
			off68 += fs68
			offSH += fsSH
			if fa68 > maxA68 {
				maxA68 = fa68
			}
			if faSH > maxASH {
				maxASH = faSH
			}
		}
		sz68 := AlignUp(off68, maxA68)
		szSH := AlignUp(offSH, maxASH)
		if sz68 != szSH {
			return 0, 0, 0, 0, fmt.Errorf("ir: s32x FrameState %s total size differs between 68K (%d B) and SH-2 (%d B); add trailing padding to a 4-byte multiple", t.String(), sz68, szSH)
		}
		return sz68, maxA68, szSH, maxASH, nil
	default:
		return 0, 0, 0, 0, fmt.Errorf("ir: s32x FrameState %s contains non-flat type %s", path, t.String())
	}
}

func (fb *funcBuilder) tryLowerS32XRun(call *ast.CallExpr) ([]*Value, []types.Type, bool, error) {
	fun := unwrapASTParen(call.Fun)
	switch ex := fun.(type) {
	case *ast.IndexExpr:
		fun = unwrapASTParen(ex.X)
	case *ast.IndexListExpr:
		fun = unwrapASTParen(ex.X)
	}
	var instIdent *ast.Ident
	switch ex := fun.(type) {
	case *ast.Ident:
		instIdent = ex
	case *ast.SelectorExpr:
		if fb.pkg.TypesInfo.Selections[ex] == nil {
			instIdent = ex.Sel
		}
	}
	if instIdent == nil {
		return nil, nil, false, nil
	}
	runFn, ok := fb.pkg.TypesInfo.Uses[instIdent].(*types.Func)
	if !ok || runFn == nil || runFn.Pkg() == nil || !isPkgSuffix(runFn.Pkg().Path(), "/s32x") {
		return nil, nil, false, nil
	}

	var hwName string
	var role string
	switch runFn.Name() {
	case "Run":
		return nil, nil, true, fmt.Errorf("ir: s32x.Run is for desktop/headless runs only; console targets must use s32x.RunMain (Main-68K), s32x.RunMaster (Master SH-2), and s32x.RunSlave (Slave SH-2)")
	case "RunMain":
		if fb.l.arch != ArchM68k {
			return nil, nil, true, fmt.Errorf("ir: s32x.RunMain is only valid on Main-68K target (got %s)", fb.l.arch.String())
		}
		hwName = "runMainHW"
		role = "main"
	case "RunMaster":
		if fb.l.arch != ArchSH2Master {
			return nil, nil, true, fmt.Errorf("ir: s32x.RunMaster is only valid on Master SH-2 target (got %s)", fb.l.arch.String())
		}
		hwName = "runMasterHW"
		role = "master"
	case "RunSlave":
		if fb.l.arch != ArchSH2Slave {
			return nil, nil, true, fmt.Errorf("ir: s32x.RunSlave is only valid on Slave SH-2 target (got %s)", fb.l.arch.String())
		}
		hwName = "runSlaveHW"
		role = "slave"
	default:
		return nil, nil, false, nil
	}

	if len(call.Args) != 2 || call.Ellipsis.IsValid() {
		return nil, nil, true, fmt.Errorf("ir: s32x.%s expects 2 arguments (cfg, app)", runFn.Name())
	}
	inst, ok := fb.pkg.TypesInfo.Instances[instIdent]
	if !ok || inst.TypeArgs == nil || inst.TypeArgs.Len() < 1 {
		return nil, nil, true, fmt.Errorf("ir: s32x.%s missing concrete FrameState type argument", runFn.Name())
	}
	frameGoT := inst.TypeArgs.At(0)
	if _, isParam := frameGoT.(*types.TypeParam); isParam {
		return nil, nil, true, fmt.Errorf("ir: s32x.%s requires a concrete FrameState type argument, got generic type parameter %s", runFn.Name(), frameGoT.String())
	}
	if _, _, _, _, err := checkS32XCrossCPULayout(frameGoT, frameGoT.String()); err != nil {
		return nil, nil, true, err
	}
	frameIR := fb.l.goTypeToIR(frameGoT)
	LayoutType(fb.l.arch, frameIR)

	hwObj := runFn.Pkg().Scope().Lookup(hwName)
	hwFn, ok := hwObj.(*types.Func)
	if !ok {
		return nil, nil, true, fmt.Errorf("ir: s32x package missing internal %s runtime helper", hwName)
	}
	hwIR, err := fb.l.ensureFuncLowered(hwFn)
	if err != nil {
		return nil, nil, true, err
	}
	wantParams := 5
	if role == "main" {
		wantParams = 6
	}
	if len(hwIR.Params) < wantParams {
		return nil, nil, true, fmt.Errorf("ir: unexpected %s parameter count %d", hwName, len(hwIR.Params))
	}

	appArg := call.Args[1]
	appGoT := fb.pkg.TypesInfo.TypeOf(appArg)
	if appGoT == nil {
		return nil, nil, true, fmt.Errorf("ir: s32x.%s app argument missing type", runFn.Name())
	}
	if _, isIface := appGoT.Underlying().(*types.Interface); isIface {
		return nil, nil, true, fmt.Errorf("ir: s32x.%s requires a concrete app type, got interface %s", runFn.Name(), appGoT.String())
	}

	var appPtr *Value
	var appElemIR *Type
	if ptrT, isPtr := appGoT.Underlying().(*types.Pointer); isPtr {
		v, err := fb.lowerExpr(appArg)
		if err != nil {
			return nil, nil, true, err
		}
		appPtr = fb.convertIfNeeded(v, PtrType(U8Type))
		appElemIR = fb.l.goTypeToIR(ptrT.Elem())
	} else {
		addr, elemT, err := fb.lowerAggregatePtrOrScalarAddr(appArg)
		if err != nil {
			return nil, nil, true, err
		}
		appPtr = fb.convertIfNeeded(addr, PtrType(U8Type))
		appElemIR = elemT
	}

	buildRecv := func(b *BasicBlock, rawAppPtr *Value, method *types.Func, idxPath []int) *Value {
		curPtr := b.NewValue(OpConvert, PtrType(appElemIR), rawAppPtr)
		curType := appElemIR
		for i := 0; i < len(idxPath)-1; i++ {
			f := curType.Fields[idxPath[i]]
			fp := b.NewValue(OpFieldPtr, PtrType(f.Type), curPtr)
			fp.AuxInt = int64(f.Offset)
			curPtr = fp
			curType = f.Type
			if curType.Kind == TypePtr {
				curPtr = b.NewValue(OpLoad, curType, curPtr)
				curType = curType.Elem
			}
		}
		recvIR := fb.l.goTypeToIR(method.Type().(*types.Signature).Recv().Type())
		if recvIR.Kind == TypePtr {
			return b.NewValue(OpConvert, recvIR, curPtr)
		}
		if recvIR.IsAggregate() {
			return b.NewValue(OpConvert, PtrType(recvIR), curPtr)
		}
		return b.NewValue(OpLoad, recvIR, curPtr)
	}

	initObj, initIdx, _ := types.LookupFieldOrMethod(appGoT, true, fb.pkg.Types, "Init")
	initGoFn, ok := initObj.(*types.Func)
	if !ok {
		return nil, nil, true, fmt.Errorf("ir: %s missing Init method for s32x.%s", appGoT.String(), runFn.Name())
	}
	initIR, err := fb.l.ensureFuncLowered(initGoFn)
	if err != nil {
		return nil, nil, true, err
	}

	fb.l.litCounter++
	seqID := fb.l.litCounter

	initFnT := hwIR.Params[3].Type
	initWrap := &Func{
		Name: fmt.Sprintf("__s32x_%s_init_%d", role, seqID),
		Params: []Param{
			{Name: "app", Type: initFnT.Params[0]},
			{Name: "ctx", Type: initFnT.Params[1]},
		},
		Results: []*Type{I32Type},
	}
	{
		b := initWrap.NewBlock("entry")
		pApp := b.NewValue(OpParam, initFnT.Params[0])
		pApp.AuxInt = 0
		pCtx := b.NewValue(OpParam, initFnT.Params[1])
		pCtx.AuxInt = 1
		recv := buildRecv(b, pApp, initGoFn, initIdx)
		res := b.NewValue(OpCall, I32Type, recv, pCtx)
		res.AuxSymbol = initIR.Name
		b.Term = Terminator{Kind: TermRet, Results: []*Value{res}}
		fb.l.unit.Funcs = append(fb.l.unit.Funcs, initWrap)
	}

	cfgPtr, _, err := fb.lowerAggregatePtr(call.Args[0])
	if err != nil {
		return nil, nil, true, err
	}
	initRef := fb.cur.NewValue(OpAddrFunc, initFnT)
	initRef.AuxSymbol = initWrap.Name

	if role == "main" {
		updObj, updIdx, _ := types.LookupFieldOrMethod(appGoT, true, fb.pkg.Types, "Update")
		updGoFn, ok := updObj.(*types.Func)
		if !ok {
			return nil, nil, true, fmt.Errorf("ir: %s missing Update method for s32x.RunMain", appGoT.String())
		}
		drawObj, drawIdx, _ := types.LookupFieldOrMethod(appGoT, true, fb.pkg.Types, "Draw")
		drawGoFn, ok := drawObj.(*types.Func)
		if !ok {
			return nil, nil, true, fmt.Errorf("ir: %s missing Draw method for s32x.RunMain", appGoT.String())
		}
		updIR, err := fb.l.ensureFuncLowered(updGoFn)
		if err != nil {
			return nil, nil, true, err
		}
		drawIR, err := fb.l.ensureFuncLowered(drawGoFn)
		if err != nil {
			return nil, nil, true, err
		}

		updFnT := hwIR.Params[4].Type
		updWrap := &Func{
			Name: fmt.Sprintf("__s32x_main_update_%d", seqID),
			Params: []Param{
				{Name: "app", Type: updFnT.Params[0]},
				{Name: "ctx", Type: updFnT.Params[1]},
				{Name: "in", Type: updFnT.Params[2]},
				{Name: "addr", Type: updFnT.Params[3]},
			},
			Results: []*Type{I32Type},
		}
		{
			b := updWrap.NewBlock("entry")
			pApp := b.NewValue(OpParam, updFnT.Params[0])
			pApp.AuxInt = 0
			pCtx := b.NewValue(OpParam, updFnT.Params[1])
			pCtx.AuxInt = 1
			pIn := b.NewValue(OpParamAddr, PtrType(updFnT.Params[2]))
			pIn.AuxInt = 2
			pAddr := b.NewValue(OpParam, updFnT.Params[3])
			pAddr.AuxInt = 3
			recv := buildRecv(b, pApp, updGoFn, updIdx)
			framePtr := b.NewValue(OpConvert, PtrType(frameIR), pAddr)
			res := b.NewValue(OpCall, I32Type, recv, pCtx, pIn, framePtr)
			res.AuxSymbol = updIR.Name
			b.Term = Terminator{Kind: TermRet, Results: []*Value{res}}
			fb.l.unit.Funcs = append(fb.l.unit.Funcs, updWrap)
		}

		drawFnT := hwIR.Params[5].Type
		drawWrap := &Func{
			Name: fmt.Sprintf("__s32x_main_draw_%d", seqID),
			Params: []Param{
				{Name: "app", Type: drawFnT.Params[0]},
				{Name: "ctx", Type: drawFnT.Params[1]},
				{Name: "addr", Type: drawFnT.Params[2]},
			},
		}
		{
			b := drawWrap.NewBlock("entry")
			pApp := b.NewValue(OpParam, drawFnT.Params[0])
			pApp.AuxInt = 0
			pCtx := b.NewValue(OpParam, drawFnT.Params[1])
			pCtx.AuxInt = 1
			pAddr := b.NewValue(OpParam, drawFnT.Params[2])
			pAddr.AuxInt = 2
			recv := buildRecv(b, pApp, drawGoFn, drawIdx)
			framePtr := b.NewValue(OpConvert, PtrType(frameIR), pAddr)
			c := b.NewValue(OpCall, VoidType, recv, pCtx, framePtr)
			c.AuxSymbol = drawIR.Name
			b.Term = Terminator{Kind: TermRet}
			fb.l.unit.Funcs = append(fb.l.unit.Funcs, drawWrap)
		}

		updRef := fb.cur.NewValue(OpAddrFunc, updFnT)
		updRef.AuxSymbol = updWrap.Name
		drawRef := fb.cur.NewValue(OpAddrFunc, drawFnT)
		drawRef.AuxSymbol = drawWrap.Name

		callVal := fb.cur.NewValue(OpCall, I32Type,
			cfgPtr,
			fb.cur.ConstInt(U32Type, int64(frameIR.Size)),
			appPtr,
			initRef,
			updRef,
			drawRef,
		)
		callVal.AuxSymbol = hwIR.Name
		return []*Value{callVal}, []types.Type{fb.l.errorType}, true, nil
	}

	// Master or Slave SH-2: Init + Render.
	renObj, renIdx, _ := types.LookupFieldOrMethod(appGoT, true, fb.pkg.Types, "Render")
	renGoFn, ok := renObj.(*types.Func)
	if !ok {
		return nil, nil, true, fmt.Errorf("ir: %s missing Render method for s32x.%s", appGoT.String(), runFn.Name())
	}
	renIR, err := fb.l.ensureFuncLowered(renGoFn)
	if err != nil {
		return nil, nil, true, err
	}

	renFnT := hwIR.Params[4].Type
	renWrap := &Func{
		Name: fmt.Sprintf("__s32x_%s_render_%d", role, seqID),
		Params: []Param{
			{Name: "app", Type: renFnT.Params[0]},
			{Name: "ctx", Type: renFnT.Params[1]},
			{Name: "addr", Type: renFnT.Params[2]},
		},
		Results: []*Type{I32Type},
	}
	{
		b := renWrap.NewBlock("entry")
		pApp := b.NewValue(OpParam, renFnT.Params[0])
		pApp.AuxInt = 0
		pCtx := b.NewValue(OpParam, renFnT.Params[1])
		pCtx.AuxInt = 1
		pAddr := b.NewValue(OpParam, renFnT.Params[2])
		pAddr.AuxInt = 2
		recv := buildRecv(b, pApp, renGoFn, renIdx)
		framePtr := b.NewValue(OpConvert, PtrType(frameIR), pAddr)
		res := b.NewValue(OpCall, I32Type, recv, pCtx, framePtr)
		res.AuxSymbol = renIR.Name
		b.Term = Terminator{Kind: TermRet, Results: []*Value{res}}
		fb.l.unit.Funcs = append(fb.l.unit.Funcs, renWrap)
	}

	renRef := fb.cur.NewValue(OpAddrFunc, renFnT)
	renRef.AuxSymbol = renWrap.Name

	callVal := fb.cur.NewValue(OpCall, I32Type,
		cfgPtr,
		fb.cur.ConstInt(U32Type, int64(frameIR.Size)),
		appPtr,
		initRef,
		renRef,
	)
	callVal.AuxSymbol = hwIR.Name
	return []*Value{callVal}, []types.Type{fb.l.errorType}, true, nil
}

func (fb *funcBuilder) lowerCallValues(call *ast.CallExpr) ([]*Value, []types.Type, error) {
	if vals, goResTypes, handled, err := fb.tryLowerZ80Launch(call); handled {
		return vals, goResTypes, err
	}
	if vals, goResTypes, handled, err := fb.tryLowerSegaCDRun(call); handled {
		return vals, goResTypes, err
	}
	if vals, goResTypes, handled, err := fb.tryLowerS32XRun(call); handled {
		return vals, goResTypes, err
	}
	if vals, goResTypes, handled, err := fb.tryLowerEbitenCall(call); handled {
		return vals, goResTypes, err
	}
	var targetFn *types.Func
	var recvArg *Value
	var callIndirectPtr *Value
	var sig *types.Signature

	switch fun := unwrapASTParen(call.Fun).(type) {
	case *ast.Ident:
		if fn, ok := fb.pkg.TypesInfo.Uses[fun].(*types.Func); ok {
			targetFn = fn
			sig = fn.Type().(*types.Signature)
		} else {
			ptr, err := fb.lowerExpr(fun)
			if err != nil {
				return nil, nil, err
			}
			callIndirectPtr = ptr
			sig = fb.pkg.TypesInfo.TypeOf(fun).Underlying().(*types.Signature)
		}

	case *ast.SelectorExpr:
		sel := fb.pkg.TypesInfo.Selections[fun]
		if sel == nil {
			if fn, ok := fb.pkg.TypesInfo.Uses[fun.Sel].(*types.Func); ok {
				targetFn = fn
				sig = fn.Type().(*types.Signature)
			} else {
				ptr, err := fb.lowerExpr(fun)
				if err != nil {
					return nil, nil, err
				}
				callIndirectPtr = ptr
				sig = fb.pkg.TypesInfo.TypeOf(fun).Underlying().(*types.Signature)
			}
		} else if sel.Kind() == types.MethodVal {
			fn := sel.Obj().(*types.Func)
			recvExprGoT := fb.pkg.TypesInfo.TypeOf(fun.X)

			// Devirtualize interface method calls using closed-world implMap.
			recvIndexPath := sel.Index()
			if iface, isIface := recvExprGoT.Underlying().(*types.Interface); isIface {
				concrete, found := fb.l.implMap[iface]
				if !found {
					return nil, nil, fmt.Errorf("ir: cannot devirtualize interface %s call %s: no concrete implementation found", iface.String(), fn.Name())
				}
				obj, cIdx, _ := types.LookupFieldOrMethod(concrete, true, nil, fn.Name())
				concreteFn, ok := obj.(*types.Func)
				if !ok {
					return nil, nil, fmt.Errorf("ir: concrete type %s missing method %s", concrete.String(), fn.Name())
				}
				targetFn = concreteFn
				sig = concreteFn.Type().(*types.Signature)
				recvIndexPath = cIdx
			} else {
				targetFn = fn
				sig = fn.Type().(*types.Signature)
			}

			// Compute receiver value (taking address or dereferencing as Go method calls require).
			recvParamGoT := sig.Recv().Type()
			recvParamIR := fb.l.goTypeToIR(recvParamGoT)
			var err error
			recvArg, err = fb.lowerReceiver(fun.X, recvIndexPath, recvParamIR)
			if err != nil {
				return nil, nil, err
			}
		} else {
			// Method expression or struct field of func type.
			ptr, err := fb.lowerExpr(fun)
			if err != nil {
				return nil, nil, err
			}
			callIndirectPtr = ptr
			sig = fb.pkg.TypesInfo.TypeOf(fun).Underlying().(*types.Signature)
		}

	default:
		ptr, err := fb.lowerExpr(call.Fun)
		if err != nil {
			return nil, nil, err
		}
		callIndirectPtr = ptr
		sig = fb.pkg.TypesInfo.TypeOf(call.Fun).Underlying().(*types.Signature)
	}

	var args []*Value
	if recvArg != nil {
		args = append(args, recvArg)
	}

	// Lower explicit arguments.
	for i, argExpr := range call.Args {
		paramGoT := sig.Params().At(i).Type()
		paramIR := fb.l.goTypeToIR(paramGoT)
		if paramIR.IsAggregate() {
			ptr, _, err := fb.lowerAggregatePtr(argExpr)
			if err != nil {
				return nil, nil, err
			}
			args = append(args, ptr)
		} else {
			val, err := fb.lowerExprAs(argExpr, paramGoT)
			if err != nil {
				return nil, nil, err
			}
			args = append(args, fb.convertIfNeeded(val, paramIR))
		}
	}

	// Allocate caller local slots for any aggregate return values and pass out-pointers.
	type resInfo struct {
		isAgg   bool
		slotPtr *Value
		irT     *Type
		goT     types.Type
	}
	var resInfos []resInfo
	var scalarResTypes []*Type
	var goResTypes []types.Type

	if sig.Results() != nil {
		for i := 0; i < sig.Results().Len(); i++ {
			goT := sig.Results().At(i).Type()
			irT := fb.l.goTypeToIR(goT)
			goResTypes = append(goResTypes, goT)
			if irT.IsAggregate() {
				_, ptr := fb.allocTemp(fmt.Sprintf("__call_ret_%d", i), irT)
				args = append(args, ptr)
				resInfos = append(resInfos, resInfo{isAgg: true, slotPtr: ptr, irT: irT, goT: goT})
			} else {
				scalarResTypes = append(scalarResTypes, irT)
				resInfos = append(resInfos, resInfo{isAgg: false, irT: irT, goT: goT})
			}
		}
	}

	callRetType := VoidType
	if len(scalarResTypes) == 1 {
		callRetType = scalarResTypes[0]
	} else if len(scalarResTypes) > 1 {
		callRetType = TupleType(scalarResTypes)
	}

	var callVal *Value
	if targetFn != nil {
		calleeIR, err := fb.l.ensureFuncLowered(targetFn)
		if err != nil {
			return nil, nil, err
		}
		callVal = fb.cur.NewValue(OpCall, callRetType, args...)
		callVal.AuxSymbol = calleeIR.Name
	} else {
		allArgs := append([]*Value{callIndirectPtr}, args...)
		callVal = fb.cur.NewValue(OpCallIndirect, callRetType, allArgs...)
	}

	// Extract scalar and aggregate return values in original Go result order.
	var outVals []*Value
	scalarIdx := 0
	for _, ri := range resInfos {
		if ri.isAgg {
			outVals = append(outVals, ri.slotPtr)
		} else if len(scalarResTypes) == 1 {
			outVals = append(outVals, callVal)
			scalarIdx++
		} else {
			sel := fb.cur.NewValue(OpSelect, ri.irT, callVal)
			sel.AuxInt = int64(scalarIdx)
			outVals = append(outVals, sel)
			scalarIdx++
		}
	}

	return outVals, goResTypes, nil
}

func (fb *funcBuilder) lowerReceiver(recvExpr ast.Expr, indexPath []int, expectedIR *Type) (*Value, error) {
	recvGoT := fb.pkg.TypesInfo.TypeOf(recvExpr)
	recvIR := fb.l.goTypeToIR(recvGoT)
	var basePtr *Value
	var curType *Type

	if recvIR.Kind == TypePtr {
		var err error
		basePtr, err = fb.lowerExpr(recvExpr)
		if err != nil {
			return nil, err
		}
		curType = recvIR.Elem
	} else {
		var err error
		basePtr, curType, err = fb.lowerAggregatePtrOrScalarAddr(recvExpr)
		if err != nil {
			return nil, err
		}
	}

	// Walk embedded struct hops if promoted method (indexPath[:-1]).
	for i := 0; i < len(indexPath)-1; i++ {
		fIdx := indexPath[i]
		f := curType.Fields[fIdx]
		fp := fb.cur.NewValue(OpFieldPtr, PtrType(f.Type), basePtr)
		fp.AuxInt = int64(f.Offset)
		basePtr = fp
		curType = f.Type
		if curType.Kind == TypePtr {
			basePtr = fb.cur.NewValue(OpLoad, curType, basePtr)
			curType = curType.Elem
		}
	}

	if expectedIR.Kind == TypePtr {
		return basePtr, nil
	}
	if expectedIR.IsAggregate() {
		return basePtr, nil
	}
	return fb.cur.NewValue(OpLoad, expectedIR, basePtr), nil
}

func (fb *funcBuilder) lowerAggregatePtrOrScalarAddr(expr ast.Expr) (*Value, *Type, error) {
	goT := fb.pkg.TypesInfo.TypeOf(expr)
	irT := fb.l.goTypeToIR(goT)
	if irT.IsAggregate() {
		return fb.lowerAggregatePtr(expr)
	}
	if addr, elemT, err := fb.lowerAddr(expr); err == nil {
		return addr, elemT, nil
	}
	// Non-addressable scalar value receiver (e.g., fixed.FromInt(1).Add(...)).
	v, err := fb.lowerExpr(expr)
	if err != nil {
		return nil, nil, err
	}
	_, addr := fb.allocTemp("__recv", irT)
	fb.cur.NewValue(OpStore, VoidType, addr, v)
	return addr, irT, nil
}

func (fb *funcBuilder) convertIfNeeded(v *Value, target *Type) *Value {
	if v == nil || target == nil || v.Type == nil {
		return v
	}
	if v.Type == target || (v.Type.Kind == target.Kind && target.Kind != TypePtr) {
		return v
	}
	if v.Type.Kind == TypePtr && target.Kind == TypePtr {
		return v
	}
	if v.Op == OpConstInt && target.IsScalar() {
		return fb.cur.ConstInt(target, truncateToType(v.AuxInt, target))
	}
	return fb.cur.NewValue(OpConvert, target, v)
}

func truncateToType(val int64, t *Type) int64 {
	switch t.Kind {
	case TypeBool:
		if val != 0 {
			return 1
		}
		return 0
	case TypeI8:
		return int64(int8(val))
	case TypeU8:
		return int64(uint8(val))
	case TypeI16:
		return int64(int16(val))
	case TypeU16:
		return int64(uint16(val))
	case TypeI32:
		return int64(int32(val))
	case TypeU32, TypePtr, TypeFunc:
		return int64(uint32(val))
	}
	return val
}

func resolveCalledFunc(p *packages.Package, call *ast.CallExpr) *types.Func {
	fun := unwrapASTParen(call.Fun)
	switch ex := fun.(type) {
	case *ast.IndexExpr:
		fun = unwrapASTParen(ex.X)
	case *ast.IndexListExpr:
		fun = unwrapASTParen(ex.X)
	}
	switch f := fun.(type) {
	case *ast.Ident:
		if fn, ok := p.TypesInfo.Uses[f].(*types.Func); ok {
			return fn
		}
	case *ast.SelectorExpr:
		if sel, ok := p.TypesInfo.Selections[f]; ok {
			if fn, ok := sel.Obj().(*types.Func); ok {
				return fn
			}
		}
		if fn, ok := p.TypesInfo.Uses[f.Sel].(*types.Func); ok {
			return fn
		}
	}
	return nil
}

func unwrapASTParen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

func resolveGlobalVarExpr(p *packages.Package, e ast.Expr) *types.Var {
	if p == nil || p.TypesInfo == nil || e == nil {
		return nil
	}
	switch ex := unwrapASTParen(e).(type) {
	case *ast.Ident:
		if v, ok := p.TypesInfo.Uses[ex].(*types.Var); ok && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
			return v
		}
	case *ast.SelectorExpr:
		if p.TypesInfo.Selections[ex] == nil {
			if v, ok := p.TypesInfo.Uses[ex.Sel].(*types.Var); ok && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
				return v
			}
		}
	}
	return nil
}

func collectPackageVarDirectives(p *packages.Package) (map[*types.Var]varDirective, error) {
	out := make(map[*types.Var]varDirective)
	for _, file := range p.Syntax {
		srcFile := p.Fset.Position(file.Pos()).Filename
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				var dir varDirective
				dir.srcFile = srcFile
				if len(gd.Specs) == 1 && gd.Doc != nil {
					if err := parseVarDirectiveGroup(gd.Doc, &dir); err != nil {
						return nil, err
					}
				}
				if vs.Doc != nil {
					if err := parseVarDirectiveGroup(vs.Doc, &dir); err != nil {
						return nil, err
					}
				}
				if vs.Comment != nil {
					if err := parseVarDirectiveGroup(vs.Comment, &dir); err != nil {
						return nil, err
					}
				}
				if dir.align == 0 && len(dir.embedPatterns) == 0 && !dir.hasRodata && !dir.hasOverlay {
					continue
				}
				if dir.hasOverlay && dir.hasRodata {
					return nil, fmt.Errorf("ir: //chibiten:overlay variable cannot be combined with //chibiten:rodata")
				}
				if dir.hasOverlay && len(dir.embedPatterns) > 0 {
					return nil, fmt.Errorf("ir: //chibiten:overlay variable cannot be combined with //go:embed")
				}
				if len(dir.embedPatterns) > 0 && (len(vs.Names) != 1 || len(vs.Values) != 0) {
					return nil, fmt.Errorf("ir: //go:embed must apply to a single uninitialized variable")
				}
				for _, name := range vs.Names {
					if v, ok := p.TypesInfo.Defs[name].(*types.Var); ok {
						out[v] = dir
					}
				}
			}
		}
	}
	return out, nil
}

func hasNonZeroBytes(buf []byte) bool {
	for _, b := range buf {
		if b != 0 {
			return true
		}
	}
	return false
}

func isValidOverlayIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		isValid := (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-'
		if !isValid {
			return false
		}
	}
	return true
}

func parseVarDirectiveGroup(cg *ast.CommentGroup, dir *varDirective) error {
	for _, c := range cg.List {
		if strings.HasPrefix(c.Text, "//go:embed") {
			rest := strings.TrimPrefix(c.Text, "//go:embed")
			if rest == "" || rest[0] == ' ' || rest[0] == '\t' {
				pats, err := splitEmbedPatterns(rest)
				if err != nil {
					return err
				}
				if len(pats) == 0 {
					return fmt.Errorf("ir: //go:embed directive requires a file pattern")
				}
				dir.embedPatterns = append(dir.embedPatterns, pats...)
			}
		}
		trimmed := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
		if !strings.HasPrefix(trimmed, "chibiten:") {
			continue
		}
		rest := strings.TrimPrefix(trimmed, "chibiten:")
		idx := strings.IndexAny(rest, " \t")
		name := rest
		arg := ""
		if idx >= 0 {
			name = rest[:idx]
			arg = strings.TrimSpace(rest[idx+1:])
		}
		switch name {
		case "align":
			n, err := strconv.ParseUint(arg, 10, 32)
			if err != nil || n == 0 || (n&(n-1)) != 0 {
				return fmt.Errorf("ir: invalid //chibiten:align %q (expected positive power of two)", arg)
			}
			if uint32(n) > dir.align {
				dir.align = uint32(n)
			}
		case "rodata":
			if arg != "" {
				return fmt.Errorf("ir: //chibiten:rodata takes no arguments (got %q)", arg)
			}
			dir.hasRodata = true
		case "overlay":
			if arg == "" || strings.ContainsAny(arg, " \t") {
				return fmt.Errorf("ir: malformed //chibiten:overlay %q (expected <group>:<slot>)", arg)
			}
			group, slot, found := strings.Cut(arg, ":")
			if !found || strings.Contains(slot, ":") || !isValidOverlayIdent(group) || !isValidOverlayIdent(slot) {
				return fmt.Errorf("ir: malformed //chibiten:overlay %q (expected <group>:<slot> matching [A-Za-z0-9_-]+)", arg)
			}
			if dir.hasOverlay && (dir.overlayGroup != group || dir.overlaySlot != slot) {
				return fmt.Errorf("ir: conflicting //chibiten:overlay directives on variable (%s:%s vs %s:%s)",
					dir.overlayGroup, dir.overlaySlot, group, slot)
			}
			dir.hasOverlay = true
			dir.overlayGroup = group
			dir.overlaySlot = slot
		}
	}
	return nil
}

func splitEmbedPatterns(s string) ([]string, error) {
	var pats []string
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			break
		}
		if s[i] == '"' || s[i] == '`' {
			quote := s[i]
			start := i
			i++
			for i < len(s) && s[i] != quote {
				if quote == '"' && s[i] == '\\' && i+1 < len(s) {
					i++
				}
				i++
			}
			if i >= len(s) {
				return nil, fmt.Errorf("ir: unterminated quoted //go:embed pattern")
			}
			i++
			unq, err := strconv.Unquote(s[start:i])
			if err != nil {
				return nil, fmt.Errorf("ir: invalid //go:embed pattern %s: %w", s[start:i], err)
			}
			pats = append(pats, unq)
		} else {
			start := i
			for i < len(s) && s[i] != ' ' && s[i] != '\t' {
				i++
			}
			pats = append(pats, s[start:i])
		}
	}
	return pats, nil
}

func (l *lowerer) populateEmbedGlobal(v *types.Var, g *Global, dir varDirective) error {
	if baked := l.lookupDirectiveAsset(v); baked != nil {
		return l.populateDirectiveEmbedGlobal(v, g, dir, baked)
	}
	data, err := loadEmbedFile(dir.srcFile, dir.embedPatterns)
	if err != nil {
		return fmt.Errorf("ir: //go:embed for %s: %w", g.Name, err)
	}
	switch ty := v.Type().Underlying().(type) {
	case *types.Basic:
		if ty.Kind() != types.String {
			return fmt.Errorf("ir: //go:embed unsupported type %s for %s", v.Type().String(), g.Name)
		}
		l.roCounter++
		sg := &Global{
			Name:     fmt.Sprintf("__rodata.embed.%d", l.roCounter),
			Type:     ArrayType(U8Type, uint32(len(data))),
			Align:    dir.align,
			ReadOnly: true,
			InitData: data,
		}
		l.unit.Rodata = append(l.unit.Rodata, sg)
		buf := make([]byte, 8)
		l.byteOrder().PutUint32(buf[4:8], uint32(len(data)))
		g.InitData = buf
		g.Relocs = []GlobalReloc{{Offset: 0, Target: sg.Name, Addend: 0}}
		g.ReadOnly = !l.writtenVars[v]
		l.embedPayloads[v] = embedPayload{backing: sg, dataLen: uint32(len(data))}
		return nil

	case *types.Slice:
		elemB, ok := ty.Elem().Underlying().(*types.Basic)
		if !ok || elemB.Kind() != types.Byte {
			return fmt.Errorf("ir: //go:embed unsupported slice type %s for %s", v.Type().String(), g.Name)
		}
		l.roCounter++
		bg := &Global{
			Name:     fmt.Sprintf("__rodata.embed.%d", l.roCounter),
			Type:     ArrayType(U8Type, uint32(len(data))),
			Align:    dir.align,
			ReadOnly: true,
			InitData: data,
		}
		l.unit.Rodata = append(l.unit.Rodata, bg)
		buf := make([]byte, 12)
		l.byteOrder().PutUint32(buf[4:8], uint32(len(data)))
		l.byteOrder().PutUint32(buf[8:12], uint32(len(data)))
		g.InitData = buf
		g.Relocs = []GlobalReloc{{Offset: 0, Target: bg.Name, Addend: 0}}
		g.ReadOnly = !l.writtenVars[v]
		l.embedPayloads[v] = embedPayload{backing: bg, dataLen: uint32(len(data))}
		return nil

	case *types.Array:
		elemB, ok := ty.Elem().Underlying().(*types.Basic)
		if !ok || elemB.Kind() != types.Byte {
			return fmt.Errorf("ir: //go:embed unsupported array type %s for %s", v.Type().String(), g.Name)
		}
		if uint64(len(data)) != uint64(ty.Len()) {
			return fmt.Errorf("ir: //go:embed file size %d does not match [%d]byte for %s", len(data), ty.Len(), g.Name)
		}
		g.InitData = data
		g.ReadOnly = !l.writtenVars[v]
		l.embedPayloads[v] = embedPayload{backing: g, dataLen: uint32(len(data))}
		return nil

	default:
		return fmt.Errorf("ir: //go:embed unsupported type %s for %s", v.Type().String(), g.Name)
	}
}

func loadEmbedFile(srcFile string, patterns []string) ([]byte, error) {
	if srcFile == "" {
		return nil, fmt.Errorf("missing source file path for //go:embed")
	}
	pkgDir := filepath.Dir(srcFile)
	seen := make(map[string]bool)
	var files []string
	for _, pat := range patterns {
		if pat == "" || strings.HasPrefix(pat, "/") || strings.Contains(pat, "..") {
			return nil, fmt.Errorf("invalid //go:embed pattern %q", pat)
		}
		cleanPat := filepath.Clean(filepath.FromSlash(pat))
		if filepath.IsAbs(cleanPat) || strings.HasPrefix(cleanPat, "..") {
			return nil, fmt.Errorf("invalid //go:embed pattern %q", pat)
		}
		fullPat := filepath.Join(pkgDir, cleanPat)
		matches, err := filepath.Glob(fullPat)
		if err != nil {
			return nil, fmt.Errorf("glob %q: %w", pat, err)
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("pattern %q: no matching files found in %s", pat, pkgDir)
		}
		for _, m := range matches {
			info, err := os.Stat(m)
			if err != nil {
				return nil, fmt.Errorf("stat %q: %w", m, err)
			}
			if info.IsDir() {
				return nil, fmt.Errorf("pattern %q matched directory %q (single file required for string/[]byte)", pat, m)
			}
			if !seen[m] {
				seen[m] = true
				files = append(files, m)
			}
		}
	}
	if len(files) != 1 {
		return nil, fmt.Errorf("expected exactly 1 embedded file for string/[]byte, matched %d", len(files))
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", files[0], err)
	}
	return data, nil
}
