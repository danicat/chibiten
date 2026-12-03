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
	"math"
	"math/bits"
	"sort"

	"golang.org/x/tools/go/packages"
)

const (
	mapKindMutable uint8 = 0
	mapKindDenseRO uint8 = 1
	mapKindSorted  uint8 = 2

	maxIRInitLoopIters = 16384
)

type mapHelperKey struct {
	keyCanon string
	valCanon string
}

type mapHelperEntry struct {
	id      int
	keyType *Type
	valType *Type
	keyGo   types.Type
	valGo   types.Type
	descT   *Type
	getFn   *Func
	setFn   *Func
	delFn   *Func
}

func typeCanonKey(t *Type) string {
	if t == nil {
		return "nil"
	}
	switch t.Kind {
	case TypePtr:
		return "*" + typeCanonKey(t.Elem)
	case TypeArray:
		return fmt.Sprintf("[%d]%s", t.Len, typeCanonKey(t.Elem))
	case TypeSlice:
		return "[]" + typeCanonKey(t.Elem)
	case TypeStruct:
		if t.Name != "" {
			return fmt.Sprintf("struct:%s:%d:%d", t.Name, t.Size, len(t.Fields))
		}
		s := "struct{"
		for i, f := range t.Fields {
			if i > 0 {
				s += ";"
			}
			s += f.Name + ":" + typeCanonKey(f.Type)
		}
		return s + "}"
	default:
		return t.String()
	}
}

func (l *lowerer) mapDescType(keyIR, valIR *Type) *Type {
	if l.mapDescCache == nil {
		l.mapDescCache = make(map[mapHelperKey]*Type)
	}
	k := mapHelperKey{keyCanon: typeCanonKey(keyIR), valCanon: typeCanonKey(valIR)}
	if dt, ok := l.mapDescCache[k]; ok {
		return dt
	}
	dt := StructType("MapDesc", []Field{
		{Name: "kind", Type: U8Type},
		{Name: "pad", Type: U8Type},
		{Name: "capMask", Type: U16Type},
		{Name: "count", Type: U16Type},
		{Name: "maxLen", Type: U16Type},
		{Name: "minKey", Type: I32Type},
		{Name: "states", Type: PtrType(U8Type)},
		{Name: "keys", Type: PtrType(keyIR)},
		{Name: "vals", Type: PtrType(valIR)},
	})
	l.mapDescCache[k] = dt
	return dt
}

func (l *lowerer) getMapHelperEntry(keyGo, valGo types.Type) *mapHelperEntry {
	if l.mapHelpers == nil {
		l.mapHelpers = make(map[mapHelperKey]*mapHelperEntry)
	}
	keyIR := l.goTypeToIR(keyGo)
	valIR := l.goTypeToIR(valGo)
	hk := mapHelperKey{keyCanon: typeCanonKey(keyIR), valCanon: typeCanonKey(valIR)}
	if e, ok := l.mapHelpers[hk]; ok {
		return e
	}
	l.mapHelperSeq++
	e := &mapHelperEntry{
		id:      l.mapHelperSeq,
		keyType: keyIR,
		valType: valIR,
		keyGo:   keyGo,
		valGo:   valGo,
		descT:   l.mapDescType(keyIR, valIR),
	}
	l.mapHelpers[hk] = e
	return e
}

type roMapEntry struct {
	intKey int64
	strKey string
	val    ast.Expr
}

func (l *lowerer) buildROMapGlobal(p *packages.Package, cl *ast.CompositeLit, mt *types.Map) (*Global, bool) {
	keyIR := l.goTypeToIR(mt.Key())
	valIR := l.goTypeToIR(mt.Elem())
	descT := l.mapDescType(keyIR, valIR)
	isStr := keyIR.Kind == TypeString
	isSigned := keyIR.IsSigned()

	entries := make([]roMapEntry, 0, len(cl.Elts))
	for _, elt := range cl.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return nil, false
		}
		tv, okT := p.TypesInfo.Types[kv.Key]
		if !okT || tv.Value == nil {
			return nil, false
		}
		var ent roMapEntry
		ent.val = kv.Value
		if isStr {
			if tv.Value.Kind() != constant.String {
				return nil, false
			}
			ent.strKey = constant.StringVal(tv.Value)
		} else {
			switch tv.Value.Kind() {
			case constant.Bool:
				if constant.BoolVal(tv.Value) {
					ent.intKey = 1
				}
			case constant.Int:
				if isSigned {
					v, okV := constant.Int64Val(tv.Value)
					if !okV {
						return nil, false
					}
					ent.intKey = v
				} else {
					u, okU := constant.Uint64Val(tv.Value)
					if !okU {
						return nil, false
					}
					ent.intKey = int64(u)
				}
			default:
				return nil, false
			}
		}
		entries = append(entries, ent)
	}

	if isStr {
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].strKey < entries[j].strKey
		})
	} else {
		sort.Slice(entries, func(i, j int) bool {
			if isSigned {
				return entries[i].intKey < entries[j].intKey
			}
			return uint64(entries[i].intKey) < uint64(entries[j].intKey)
		})
	}

	count := len(entries)
	l.roCounter++
	id := l.roCounter

	descBuf := make([]byte, descT.Size)
	var descRelocs []GlobalReloc

	// Check dense integer key layout (kind=1).
	useDense := false
	var minKey, span int64
	if !isStr && count > 0 {
		minKey = entries[0].intKey
		maxKey := entries[count-1].intKey
		if isSigned {
			span = maxKey - minKey + 1
		} else {
			span = int64(uint64(maxKey) - uint64(minKey) + 1)
		}
		thresh := int64(2 * count)
		if thresh < 16 {
			thresh = 16
		}
		if span > 0 && span <= thresh && span <= 1024 {
			useDense = true
		}
	}

	if useDense {
		presentBuf := make([]byte, span)
		valsArrT := ArrayType(valIR, uint32(span))
		valsBuf := make([]byte, valsArrT.Size)
		var valsRelocs []GlobalReloc
		valStride := AlignUp(valIR.Size, valIR.Align)

		for _, ent := range entries {
			var off int64
			if isSigned {
				off = ent.intKey - minKey
			} else {
				off = int64(uint64(ent.intKey) - uint64(minKey))
			}
			presentBuf[off] = 1
			if !l.evalStaticInit(p, ent.val, mt.Elem(), valIR, valsBuf, uint32(off)*valStride, &valsRelocs) {
				return nil, false
			}
		}

		presentG := &Global{
			Name:     fmt.Sprintf("__rodata.map.%d.present", id),
			Type:     ArrayType(U8Type, uint32(span)),
			ReadOnly: true,
			InitData: presentBuf,
		}
		valsG := &Global{
			Name:     fmt.Sprintf("__rodata.map.%d.vals", id),
			Type:     valsArrT,
			ReadOnly: true,
			InitData: valsBuf,
			Relocs:   valsRelocs,
		}
		l.unit.Rodata = append(l.unit.Rodata, presentG, valsG)

		descBuf[0] = mapKindDenseRO
		l.byteOrder().PutUint16(descBuf[2:4], uint16(span))
		l.byteOrder().PutUint16(descBuf[4:6], uint16(count))
		l.byteOrder().PutUint32(descBuf[8:12], uint32(minKey))
		descRelocs = append(descRelocs,
			GlobalReloc{Offset: 12, Target: presentG.Name},
			GlobalReloc{Offset: 20, Target: valsG.Name},
		)
	} else {
		descBuf[0] = mapKindSorted
		l.byteOrder().PutUint16(descBuf[4:6], uint16(count))
		if count > 0 {
			keysArrT := ArrayType(keyIR, uint32(count))
			keysBuf := make([]byte, keysArrT.Size)
			var keysRelocs []GlobalReloc
			keyStride := AlignUp(keyIR.Size, keyIR.Align)

			valsArrT := ArrayType(valIR, uint32(count))
			valsBuf := make([]byte, valsArrT.Size)
			var valsRelocs []GlobalReloc
			valStride := AlignUp(valIR.Size, valIR.Align)

			for i, ent := range entries {
				kOff := uint32(i) * keyStride
				if isStr {
					sg := l.internStringGlobal(ent.strKey)
					keysRelocs = append(keysRelocs, GlobalReloc{Offset: kOff, Target: sg.Name})
					l.byteOrder().PutUint32(keysBuf[kOff+4:kOff+8], uint32(len(ent.strKey)))
				} else {
					l.writeScalarConst(keysBuf, kOff, keyIR, ent.intKey)
				}
				if !l.evalStaticInit(p, ent.val, mt.Elem(), valIR, valsBuf, uint32(i)*valStride, &valsRelocs) {
					return nil, false
				}
			}

			keysG := &Global{
				Name:     fmt.Sprintf("__rodata.map.%d.keys", id),
				Type:     keysArrT,
				ReadOnly: true,
				InitData: keysBuf,
				Relocs:   keysRelocs,
			}
			valsG := &Global{
				Name:     fmt.Sprintf("__rodata.map.%d.vals", id),
				Type:     valsArrT,
				ReadOnly: true,
				InitData: valsBuf,
				Relocs:   valsRelocs,
			}
			l.unit.Rodata = append(l.unit.Rodata, keysG, valsG)
			descRelocs = append(descRelocs,
				GlobalReloc{Offset: 16, Target: keysG.Name},
				GlobalReloc{Offset: 20, Target: valsG.Name},
			)
		}
	}

	descG := &Global{
		Name:     fmt.Sprintf("__rodata.map.%d.desc", id),
		Type:     descT,
		ReadOnly: true,
		InitData: descBuf,
		Relocs:   descRelocs,
	}
	l.unit.Rodata = append(l.unit.Rodata, descG)
	return descG, true
}

func nextPow2U32(n int) uint32 {
	if n <= 1 {
		return 1
	}
	return 1 << bits.Len(uint(n-1))
}

func (fb *funcBuilder) lowerMakeCall(ex *ast.CallExpr, irT *Type) (*Value, *Type, error) {
	if len(ex.Args) == 0 {
		return nil, nil, fmt.Errorf("ir: make requires type argument")
	}
	targetGoT := fb.pkg.TypesInfo.TypeOf(ex.Args[0])
	switch ty := targetGoT.Underlying().(type) {
	case *types.Map:
		if len(ex.Args) != 2 {
			return nil, nil, fmt.Errorf("ir: make(map) requires capacity argument")
		}
		capN, ok := evalConstInt(fb.pkg, ex.Args[1])
		if !ok || capN < 1 || capN > 4096 {
			return nil, nil, fmt.Errorf("ir: make(map) capacity must be a constant 1..4096")
		}
		v, err := fb.lowerMakeMap(ty, int(capN))
		if err != nil {
			return nil, nil, err
		}
		return v, v.Type, nil

	case *types.Slice:
		addr, slT, err := fb.lowerMakeSlice(ex, ty, irT)
		return addr, slT, err
	}
	return nil, nil, fmt.Errorf("ir: unsupported make type %s", targetGoT.String())
}

func (fb *funcBuilder) lowerMakeMap(mt *types.Map, capN int) (*Value, error) {
	keyIR := fb.l.goTypeToIR(mt.Key())
	valIR := fb.l.goTypeToIR(mt.Elem())
	descT := fb.l.mapDescType(keyIR, valIR)

	raw := capN + capN/3 + 1
	if raw < 4 {
		raw = 4
	}
	cap2 := nextPow2U32(raw)

	fb.l.roCounter++
	id := fb.l.roCounter
	descG := &Global{Name: fmt.Sprintf("__bss.map.%d.desc", id), Type: descT}
	statesG := &Global{Name: fmt.Sprintf("__bss.map.%d.states", id), Type: ArrayType(U8Type, cap2)}
	keysG := &Global{Name: fmt.Sprintf("__bss.map.%d.keys", id), Type: ArrayType(keyIR, cap2)}
	valsG := &Global{Name: fmt.Sprintf("__bss.map.%d.vals", id), Type: ArrayType(valIR, cap2)}
	fb.l.unit.Globals = append(fb.l.unit.Globals, descG, statesG, keysG, valsG)

	descPtr := fb.addrOfGlobal(descG)
	statesPtr := fb.addrOfGlobal(statesG)
	keysPtr := fb.addrOfGlobal(keysG)
	valsPtr := fb.addrOfGlobal(valsG)

	mz := fb.cur.NewValue(OpMemZero, VoidType, statesPtr)
	mz.AuxInt = int64(cap2)

	fb.storeStructField(descPtr, descT, 0, fb.cur.ConstInt(U8Type, int64(mapKindMutable)))
	fb.storeStructField(descPtr, descT, 1, fb.cur.ConstInt(U8Type, 0))
	fb.storeStructField(descPtr, descT, 2, fb.cur.ConstInt(U16Type, int64(cap2-1)))
	fb.storeStructField(descPtr, descT, 3, fb.cur.ConstInt(U16Type, 0))
	fb.storeStructField(descPtr, descT, 4, fb.cur.ConstInt(U16Type, int64(capN)))
	fb.storeStructField(descPtr, descT, 5, fb.cur.ConstInt(I32Type, 0))
	fb.storeStructField(descPtr, descT, 6, statesPtr)
	fb.storeStructField(descPtr, descT, 7, keysPtr)
	fb.storeStructField(descPtr, descT, 8, valsPtr)
	return descPtr, nil
}

func (fb *funcBuilder) lowerMakeSlice(ex *ast.CallExpr, sl *types.Slice, irT *Type) (*Value, *Type, error) {
	if len(ex.Args) != 2 && len(ex.Args) != 3 {
		return nil, nil, fmt.Errorf("ir: make([]T) expects 2 or 3 arguments")
	}
	var capExpr ast.Expr
	var lenExpr ast.Expr
	if len(ex.Args) == 2 {
		lenExpr = ex.Args[1]
		capExpr = ex.Args[1]
	} else {
		lenExpr = ex.Args[1]
		capExpr = ex.Args[2]
	}
	capConst, okCap := evalConstInt(fb.pkg, capExpr)
	if !okCap || capConst < 1 {
		return nil, nil, fmt.Errorf("ir: make([]T) capacity must be a positive constant")
	}

	elemIR := irT.Elem
	stride := AlignUp(elemIR.Size, elemIR.Align)

	fb.l.roCounter++
	backingG := &Global{
		Name: fmt.Sprintf("__bss.slice.%d", fb.l.roCounter),
		Type: ArrayType(elemIR, uint32(capConst)),
	}
	fb.l.unit.Globals = append(fb.l.unit.Globals, backingG)
	backingPtr := fb.addrOfGlobal(backingG)

	lenVal, err := fb.lowerExpr(lenExpr)
	if err != nil {
		return nil, nil, err
	}
	lenI32 := fb.convertIfNeeded(lenVal, I32Type)

	if lenConst, isConst := evalConstInt(fb.pkg, lenExpr); isConst {
		if lenConst < 0 || lenConst > capConst {
			fb.cur.Term = Terminator{Kind: TermTrap, TrapMsg: "make slice length out of bounds"}
			fb.cur = fb.fn.NewBlock("after_make_trap")
		} else if lenConst > 0 {
			mz := fb.cur.NewValue(OpMemZero, VoidType, backingPtr)
			mz.AuxInt = lenConst * int64(stride)
		}
	} else {
		lenU32 := fb.convertIfNeeded(lenI32, U32Type)
		fb.emitBoundsCheck(lenU32, fb.cur.ConstInt(U32Type, capConst+1))
		fb.emitZeroSliceElements(backingPtr, elemIR, stride, lenI32)
	}

	_, slAddr := fb.allocTemp("__make_slice", irT)
	fb.storeStructField(slAddr, irT, 0, backingPtr)
	fb.storeStructField(slAddr, irT, 1, lenI32)
	fb.storeStructField(slAddr, irT, 2, fb.cur.ConstInt(I32Type, capConst))
	return slAddr, irT, nil
}

func (fb *funcBuilder) emitZeroSliceElements(basePtr *Value, elemIR *Type, stride uint32, countI32 *Value) {
	// Zero countI32 elements at basePtr with stride.
	_ = elemIR // type kept for clarity; uses basePtr directly.
	idxSlot, idxAddr := fb.allocTemp("__mk_i", I32Type)
	fb.cur.NewValue(OpStore, VoidType, idxAddr, fb.cur.ConstInt(I32Type, 0))

	condBlk := fb.fn.NewBlock("mkzero_cond")
	bodyBlk := fb.fn.NewBlock("mkzero_body")
	exitBlk := fb.fn.NewBlock("mkzero_exit")

	fb.cur.Term = Terminator{Kind: TermJump, Target: condBlk}
	fb.cur = condBlk
	curI := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(idxSlot, I32Type))
	cmp := fb.cur.NewValue(OpCmp, BoolType, curI, countI32)
	cmp.AuxCond = CondLT
	fb.cur.Term = Terminator{Kind: TermIf, Cond: cmp, Then: bodyBlk, Else: exitBlk}

	fb.cur = bodyBlk
	iBody := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(idxSlot, I32Type))
	elemPtr := fb.cur.NewValue(OpIndexPtr, PtrType(elemIR), basePtr, fb.convertIfNeeded(iBody, U32Type))
	elemPtr.AuxInt = int64(stride)
	if elemIR.IsScalar() {
		fb.cur.NewValue(OpStore, VoidType, elemPtr, fb.cur.ConstInt(elemIR, 0))
	} else {
		mz := fb.cur.NewValue(OpMemZero, VoidType, elemPtr)
		mz.AuxInt = int64(elemIR.Size)
	}
	nextI := fb.cur.NewValue(OpAdd, I32Type, iBody, fb.cur.ConstInt(I32Type, 1))
	fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(idxSlot, I32Type), nextI)
	fb.cur.Term = Terminator{Kind: TermJump, Target: condBlk}

	fb.cur = exitBlk
}

func (fb *funcBuilder) lowerAppend(ex *ast.CallExpr, irT *Type) (*Value, *Type, error) {
	sAddr, slT, err := fb.lowerAggregatePtr(ex.Args[0])
	if err != nil {
		return nil, nil, err
	}
	dataPtr := fb.loadStructField(sAddr, slT, 0)
	oldLen := fb.loadStructField(sAddr, slT, 1)
	capVal := fb.loadStructField(sAddr, slT, 2)
	elemIR := slT.Elem
	stride := AlignUp(elemIR.Size, elemIR.Align)

	emitAppendCapCheck := func(nVal *Value) {
		nilCmp := fb.cur.NewValue(OpCmp, BoolType, dataPtr, fb.cur.ConstInt(dataPtr.Type, 0))
		nilCmp.AuxCond = CondEQ
		trapBlk := fb.fn.NewBlock("append_trap")
		trapBlk.Term = Terminator{Kind: TermTrap, TrapMsg: "append capacity overflow or nil slice"}

		lenCheckBlk := fb.fn.NewBlock("append_lenchk")
		fb.cur.Term = Terminator{Kind: TermIf, Cond: nilCmp, Then: trapBlk, Else: lenCheckBlk}
		fb.cur = lenCheckBlk

		oldU := fb.convertIfNeeded(oldLen, U32Type)
		capU := fb.convertIfNeeded(capVal, U32Type)
		nU := fb.convertIfNeeded(nVal, U32Type)

		// Trap if oldU > capU (negative or corrupted len) or nU > capU - oldU.
		badOld := fb.cur.NewValue(OpCmp, BoolType, oldU, capU)
		badOld.AuxCond = CondUGT
		capSubBlk := fb.fn.NewBlock("append_remchk")
		fb.cur.Term = Terminator{Kind: TermIf, Cond: badOld, Then: trapBlk, Else: capSubBlk}

		fb.cur = capSubBlk
		rem := fb.cur.NewValue(OpSub, U32Type, capU, oldU)
		overflow := fb.cur.NewValue(OpCmp, BoolType, nU, rem)
		overflow.AuxCond = CondUGT
		okBlk := fb.fn.NewBlock("append_ok")
		fb.cur.Term = Terminator{Kind: TermIf, Cond: overflow, Then: trapBlk, Else: okBlk}
		fb.cur = okBlk
	}

	var newLen *Value
	if ex.Ellipsis.IsValid() && len(ex.Args) == 2 {
		srcPtr, nVal, err := fb.lowerBytesOrStringPtrLen(ex.Args[1], true)
		if err != nil {
			return nil, nil, err
		}
		emitAppendCapCheck(nVal)
		dstPtr := fb.cur.NewValue(OpIndexPtr, PtrType(elemIR), dataPtr, fb.convertIfNeeded(oldLen, U32Type))
		dstPtr.AuxInt = int64(stride)
		byteLen := fb.cur.NewValue(OpMul, I32Type, nVal, fb.cur.ConstInt(I32Type, int64(stride)))
		fb.cur.NewValue(OpMemCopyDyn, VoidType, dstPtr, srcPtr, byteLen)
		newLen = fb.cur.NewValue(OpAdd, I32Type, oldLen, nVal)
	} else {
		n := len(ex.Args) - 1
		vals := make([]*Value, n)
		for i := 0; i < n; i++ {
			argExpr := ex.Args[i+1]
			if elemIR.IsAggregate() {
				ptr, _, err := fb.lowerAggregatePtr(argExpr)
				if err != nil {
					return nil, nil, err
				}
				vals[i] = ptr
			} else {
				v, err := fb.lowerExpr(argExpr)
				if err != nil {
					return nil, nil, err
				}
				vals[i] = fb.convertIfNeeded(v, elemIR)
			}
		}
		nVal := fb.cur.ConstInt(I32Type, int64(n))
		emitAppendCapCheck(nVal)
		for i := 0; i < n; i++ {
			idx := fb.cur.NewValue(OpAdd, I32Type, oldLen, fb.cur.ConstInt(I32Type, int64(i)))
			dstPtr := fb.cur.NewValue(OpIndexPtr, PtrType(elemIR), dataPtr, fb.convertIfNeeded(idx, U32Type))
			dstPtr.AuxInt = int64(stride)
			if elemIR.IsAggregate() {
				cp := fb.cur.NewValue(OpMemCopy, VoidType, dstPtr, vals[i])
				cp.AuxInt = int64(elemIR.Size)
			} else {
				fb.cur.NewValue(OpStore, VoidType, dstPtr, vals[i])
			}
		}
		newLen = fb.cur.NewValue(OpAdd, I32Type, oldLen, nVal)
	}

	_, outAddr := fb.allocTemp("__append_res", slT)
	fb.storeStructField(outAddr, slT, 0, dataPtr)
	fb.storeStructField(outAddr, slT, 1, newLen)
	fb.storeStructField(outAddr, slT, 2, capVal)
	return outAddr, slT, nil
}

// Map IR helper generation & call lowering.

func (l *lowerer) ensureMapLenFunc() *Func {
	if l.mapLenFn != nil {
		return l.mapLenFn
	}
	descT := l.mapDescType(I32Type, I32Type)
	fn := &Func{
		Name:    "__map_len",
		Params:  []Param{{Name: "m", Type: PtrType(descT)}},
		Results: []*Type{I32Type},
	}
	entry := fn.NewBlock("entry")
	nilBlk := fn.NewBlock("nil_map")
	nonNilBlk := fn.NewBlock("non_nil")
	mVal := entry.NewValue(OpParam, PtrType(descT))
	mVal.AuxInt = 0
	isNil := entry.NewValue(OpCmp, BoolType, mVal, entry.ConstInt(PtrType(descT), 0))
	isNil.AuxCond = CondEQ
	entry.Term = Terminator{Kind: TermIf, Cond: isNil, Then: nilBlk, Else: nonNilBlk}

	nilBlk.Term = Terminator{Kind: TermRet, Results: []*Value{nilBlk.ConstInt(I32Type, 0)}}

	fp := nonNilBlk.NewValue(OpFieldPtr, PtrType(U16Type), mVal)
	fp.AuxInt = int64(descT.Fields[3].Offset)
	cntU16 := nonNilBlk.NewValue(OpLoad, U16Type, fp)
	cntI32 := nonNilBlk.NewValue(OpConvert, I32Type, cntU16)
	nonNilBlk.Term = Terminator{Kind: TermRet, Results: []*Value{cntI32}}

	l.mapLenFn = fn
	l.unit.Funcs = append(l.unit.Funcs, fn)
	return fn
}

func (l *lowerer) ensureMapStrcmpFunc() *Func {
	if l.mapStrcmpFn != nil {
		return l.mapStrcmpFn
	}
	st := StringType()
	fn := &Func{
		Name:    "__map_strcmp",
		Params:  []Param{{Name: "a", Type: st}, {Name: "b", Type: st}},
		Results: []*Type{I32Type},
	}
	b := fn.NewBlock("entry")
	fb := &funcBuilder{l: l, fn: fn, cur: b, locals: make(map[*types.Var]int)}

	ap := b.NewValue(OpParamAddr, PtrType(st))
	ap.AuxInt = 0
	bp := b.NewValue(OpParamAddr, PtrType(st))
	bp.AuxInt = 1

	aData := fb.loadStructField(ap, st, 0)
	aLen := fb.loadStructField(ap, st, 1)
	bData := fb.loadStructField(bp, st, 0)
	bLen := fb.loadStructField(bp, st, 1)

	minSlot, minAddr := fb.allocTemp("minLen", I32Type)
	cmpMin := b.NewValue(OpCmp, BoolType, aLen, bLen)
	cmpMin.AuxCond = CondLT
	minABlk := fn.NewBlock("min_a")
	minBBlk := fn.NewBlock("min_b")
	loopInit := fn.NewBlock("cmp_init")
	b.Term = Terminator{Kind: TermIf, Cond: cmpMin, Then: minABlk, Else: minBBlk}

	minABlk.NewValue(OpStore, VoidType, minAddr, aLen)
	minABlk.Term = Terminator{Kind: TermJump, Target: loopInit}

	minBBlk.NewValue(OpStore, VoidType, minAddr, bLen)
	minBBlk.Term = Terminator{Kind: TermJump, Target: loopInit}

	fb.cur = loopInit
	iSlot, iAddr := fb.allocTemp("i", I32Type)
	loopInit.NewValue(OpStore, VoidType, iAddr, loopInit.ConstInt(I32Type, 0))
	condBlk := fn.NewBlock("cmp_cond")
	bodyBlk := fn.NewBlock("cmp_body")
	lenDiffBlk := fn.NewBlock("cmp_lendiff")
	loopInit.Term = Terminator{Kind: TermJump, Target: condBlk}

	curI := condBlk.NewValue(OpLoad, I32Type, condBlk.NewValue(OpAddrLocal, PtrType(I32Type)))
	curI.Args[0].AuxInt = int64(iSlot)
	curMin := condBlk.NewValue(OpLoad, I32Type, condBlk.NewValue(OpAddrLocal, PtrType(I32Type)))
	curMin.Args[0].AuxInt = int64(minSlot)
	inLoop := condBlk.NewValue(OpCmp, BoolType, curI, curMin)
	inLoop.AuxCond = CondLT
	condBlk.Term = Terminator{Kind: TermIf, Cond: inLoop, Then: bodyBlk, Else: lenDiffBlk}

	iVal := bodyBlk.NewValue(OpLoad, I32Type, bodyBlk.NewValue(OpAddrLocal, PtrType(I32Type)))
	iVal.Args[0].AuxInt = int64(iSlot)
	ca := bodyBlk.NewValue(OpLoad, U8Type, bodyBlk.NewValue(OpPtrAdd, PtrType(U8Type), aData, iVal))
	cb := bodyBlk.NewValue(OpLoad, U8Type, bodyBlk.NewValue(OpPtrAdd, PtrType(U8Type), bData, iVal))
	eqB := bodyBlk.NewValue(OpCmp, BoolType, ca, cb)
	eqB.AuxCond = CondEQ
	nextBlk := fn.NewBlock("cmp_next")
	diffBlk := fn.NewBlock("cmp_diff")
	bodyBlk.Term = Terminator{Kind: TermIf, Cond: eqB, Then: nextBlk, Else: diffBlk}

	ltB := diffBlk.NewValue(OpCmp, BoolType, ca, cb)
	ltB.AuxCond = CondULT
	retNeg := fn.NewBlock("ret_neg")
	retPos := fn.NewBlock("ret_pos")
	diffBlk.Term = Terminator{Kind: TermIf, Cond: ltB, Then: retNeg, Else: retPos}
	retNeg.Term = Terminator{Kind: TermRet, Results: []*Value{retNeg.ConstInt(I32Type, -1)}}
	retPos.Term = Terminator{Kind: TermRet, Results: []*Value{retPos.ConstInt(I32Type, 1)}}

	nextI := nextBlk.NewValue(OpAdd, I32Type, iVal, nextBlk.ConstInt(I32Type, 1))
	stAddr := nextBlk.NewValue(OpAddrLocal, PtrType(I32Type))
	stAddr.AuxInt = int64(iSlot)
	nextBlk.NewValue(OpStore, VoidType, stAddr, nextI)
	nextBlk.Term = Terminator{Kind: TermJump, Target: condBlk}

	lenLT := lenDiffBlk.NewValue(OpCmp, BoolType, aLen, bLen)
	lenLT.AuxCond = CondLT
	lenGTBlk := fn.NewBlock("len_gt_check")
	lenDiffBlk.Term = Terminator{Kind: TermIf, Cond: lenLT, Then: retNeg, Else: lenGTBlk}

	lenGT := lenGTBlk.NewValue(OpCmp, BoolType, aLen, bLen)
	lenGT.AuxCond = CondGT
	retZero := fn.NewBlock("ret_zero")
	lenGTBlk.Term = Terminator{Kind: TermIf, Cond: lenGT, Then: retPos, Else: retZero}
	retZero.Term = Terminator{Kind: TermRet, Results: []*Value{retZero.ConstInt(I32Type, 0)}}

	l.mapStrcmpFn = fn
	l.unit.Funcs = append(l.unit.Funcs, fn)
	return fn
}

func (fb *funcBuilder) emitKeyHash(keyIR *Type, keyValOrPtr *Value) *Value {
	if keyIR.Kind == TypeString {
		st := StringType()
		sData := fb.loadStructField(keyValOrPtr, st, 0)
		sLen := fb.loadStructField(keyValOrPtr, st, 1)
		hSlot, hAddr := fb.allocTemp("hash", U32Type)
		fb.cur.NewValue(OpStore, VoidType, hAddr, fb.cur.ConstInt(U32Type, 0x811C9DC5))
		iSlot, iAddr := fb.allocTemp("hi", I32Type)
		fb.cur.NewValue(OpStore, VoidType, iAddr, fb.cur.ConstInt(I32Type, 0))

		condBlk := fb.fn.NewBlock("strh_cond")
		bodyBlk := fb.fn.NewBlock("strh_body")
		exitBlk := fb.fn.NewBlock("strh_exit")
		fb.cur.Term = Terminator{Kind: TermJump, Target: condBlk}

		fb.cur = condBlk
		curI := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(iSlot, I32Type))
		cmp := fb.cur.NewValue(OpCmp, BoolType, curI, sLen)
		cmp.AuxCond = CondLT
		fb.cur.Term = Terminator{Kind: TermIf, Cond: cmp, Then: bodyBlk, Else: exitBlk}

		fb.cur = bodyBlk
		iB := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(iSlot, I32Type))
		ch := fb.cur.NewValue(OpLoad, U8Type, fb.cur.NewValue(OpPtrAdd, PtrType(U8Type), sData, iB))
		chU := fb.convertIfNeeded(ch, U32Type)
		curH := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(hSlot, U32Type))
		xored := fb.cur.NewValue(OpXor, U32Type, curH, chU)
		mul := fb.cur.NewValue(OpMul, U32Type, xored, fb.cur.ConstInt(U32Type, 0x01000193))
		fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(hSlot, U32Type), mul)
		nextI := fb.cur.NewValue(OpAdd, I32Type, iB, fb.cur.ConstInt(I32Type, 1))
		fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(iSlot, I32Type), nextI)
		fb.cur.Term = Terminator{Kind: TermJump, Target: condBlk}

		fb.cur = exitBlk
		return fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(hSlot, U32Type))
	}

	kU := fb.convertIfNeeded(keyValOrPtr, U32Type)
	mul := fb.cur.NewValue(OpMul, U32Type, kU, fb.cur.ConstInt(U32Type, 0x9E3779B1))
	sh := fb.cur.NewValue(OpShr, U32Type, mul, fb.cur.ConstInt(U32Type, 16))
	return fb.cur.NewValue(OpXor, U32Type, mul, sh)
}

func (fb *funcBuilder) emitKeyCompare(keyIR *Type, aValOrPtr, bValOrPtr *Value) *Value {
	if keyIR.Kind == TypeString {
		strcmp := fb.l.ensureMapStrcmpFunc()
		c := fb.cur.NewValue(OpCall, I32Type, aValOrPtr, bValOrPtr)
		c.AuxSymbol = strcmp.Name
		return c
	}
	a := fb.cur.NewValue(OpLoad, keyIR, aValOrPtr)
	b := bValOrPtr
	if b.Type.Kind == TypePtr {
		b = fb.cur.NewValue(OpLoad, keyIR, bValOrPtr)
	}
	ltCond := CondULT
	gtCond := CondUGT
	if keyIR.IsSigned() {
		ltCond = CondLT
		gtCond = CondGT
	}
	isLT := fb.cur.NewValue(OpCmp, BoolType, a, b)
	isLT.AuxCond = ltCond

	negBlk := fb.fn.NewBlock("kcmp_neg")
	geBlk := fb.fn.NewBlock("kcmp_ge")
	posBlk := fb.fn.NewBlock("kcmp_pos")
	eqBlk := fb.fn.NewBlock("kcmp_eq")
	mergeBlk := fb.fn.NewBlock("kcmp_merge")
	resSlot, resAddr := fb.allocTemp("kcmp", I32Type)
	_ = resSlot

	fb.cur.Term = Terminator{Kind: TermIf, Cond: isLT, Then: negBlk, Else: geBlk}

	negBlk.NewValue(OpStore, VoidType, resAddr, negBlk.ConstInt(I32Type, -1))
	negBlk.Term = Terminator{Kind: TermJump, Target: mergeBlk}

	isGT := geBlk.NewValue(OpCmp, BoolType, a, b)
	isGT.AuxCond = gtCond
	geBlk.Term = Terminator{Kind: TermIf, Cond: isGT, Then: posBlk, Else: eqBlk}

	posBlk.NewValue(OpStore, VoidType, resAddr, posBlk.ConstInt(I32Type, 1))
	posBlk.Term = Terminator{Kind: TermJump, Target: mergeBlk}

	eqBlk.NewValue(OpStore, VoidType, resAddr, eqBlk.ConstInt(I32Type, 0))
	eqBlk.Term = Terminator{Kind: TermJump, Target: mergeBlk}

	fb.cur = mergeBlk
	return fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(resSlot, I32Type))
}

func (fb *funcBuilder) emitKeyEqual(keyIR *Type, slotKeyPtr, keyValOrPtr *Value) *Value {
	if keyIR.Kind == TypeString {
		strcmp := fb.l.ensureMapStrcmpFunc()
		c := fb.cur.NewValue(OpCall, I32Type, slotKeyPtr, keyValOrPtr)
		c.AuxSymbol = strcmp.Name
		eq := fb.cur.NewValue(OpCmp, BoolType, c, fb.cur.ConstInt(I32Type, 0))
		eq.AuxCond = CondEQ
		return eq
	}
	sk := fb.cur.NewValue(OpLoad, keyIR, slotKeyPtr)
	eq := fb.cur.NewValue(OpCmp, BoolType, sk, keyValOrPtr)
	eq.AuxCond = CondEQ
	return eq
}

func (fb *funcBuilder) emitSlotDist(entry *mapHelperEntry, statesPtr, keysPtr, capMaskU32, idxU32, stU8 *Value) *Value {
	distSlot, distAddr := fb.allocTemp("sdist", U32Type)
	stU32 := fb.convertIfNeeded(stU8, U32Type)
	isClamped := fb.cur.NewValue(OpCmp, BoolType, stU32, fb.cur.ConstInt(U32Type, 255))
	isClamped.AuxCond = CondEQ

	fastBlk := fb.fn.NewBlock("sdist_fast")
	slowBlk := fb.fn.NewBlock("sdist_slow")
	mergeBlk := fb.fn.NewBlock("sdist_merge")
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isClamped, Then: slowBlk, Else: fastBlk}

	fb.cur = fastBlk
	dFast := fb.cur.NewValue(OpSub, U32Type, stU32, fb.cur.ConstInt(U32Type, 1))
	fb.cur.NewValue(OpStore, VoidType, distAddr, dFast)
	fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk}

	fb.cur = slowBlk
	kStride := AlignUp(entry.keyType.Size, entry.keyType.Align)
	kp := fb.cur.NewValue(OpIndexPtr, PtrType(entry.keyType), keysPtr, idxU32)
	kp.AuxInt = int64(kStride)
	var kVal *Value
	if entry.keyType.IsAggregate() {
		kVal = kp
	} else {
		kVal = fb.cur.NewValue(OpLoad, entry.keyType, kp)
	}
	h := fb.emitKeyHash(entry.keyType, kVal)
	ideal := fb.cur.NewValue(OpAnd, U32Type, h, capMaskU32)
	diff := fb.cur.NewValue(OpSub, U32Type, idxU32, ideal)
	dSlow := fb.cur.NewValue(OpAnd, U32Type, diff, capMaskU32)
	fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(distSlot, U32Type), dSlow)
	fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk}

	fb.cur = mergeBlk
	return fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(distSlot, U32Type))
}

func (l *lowerer) ensureMapGetFunc(e *mapHelperEntry) *Func {
	if e.getFn != nil {
		return e.getFn
	}
	params := []Param{
		{Name: "m", Type: PtrType(e.descT)},
		{Name: "k", Type: e.keyType},
	}
	var results []*Type
	if e.valType.IsAggregate() {
		params = append(params, Param{Name: "__ret_v", Type: PtrType(e.valType)})
		results = []*Type{BoolType}
	} else {
		results = []*Type{e.valType, BoolType}
	}
	fn := &Func{
		Name:    fmt.Sprintf("__map_get_%d", e.id),
		Params:  params,
		Results: results,
	}
	l.unit.Funcs = append(l.unit.Funcs, fn)
	e.getFn = fn

	entry := fn.NewBlock("entry")
	fb := &funcBuilder{l: l, fn: fn, cur: entry, locals: make(map[*types.Var]int)}

	mVal := entry.NewValue(OpParam, PtrType(e.descT))
	mVal.AuxInt = 0
	var kArg *Value
	if e.keyType.IsAggregate() {
		kArg = entry.NewValue(OpParamAddr, PtrType(e.keyType))
		kArg.AuxInt = 1
	} else {
		kArg = entry.NewValue(OpParam, e.keyType)
		kArg.AuxInt = 1
	}
	var retOutPtr *Value
	if e.valType.IsAggregate() {
		retOutPtr = entry.NewValue(OpParam, PtrType(e.valType))
		retOutPtr.AuxInt = 2
	}

	retFalse := func(b *BasicBlock) {
		if e.valType.IsAggregate() {
			mz := b.NewValue(OpMemZero, VoidType, retOutPtr)
			mz.AuxInt = int64(e.valType.Size)
			b.Term = Terminator{Kind: TermRet, Results: []*Value{b.ConstInt(BoolType, 0)}}
		} else {
			b.Term = Terminator{Kind: TermRet, Results: []*Value{b.ConstInt(e.valType, 0), b.ConstInt(BoolType, 0)}}
		}
	}
	retFound := func(b *BasicBlock, valPtr *Value) {
		if e.valType.IsAggregate() {
			cp := b.NewValue(OpMemCopy, VoidType, retOutPtr, valPtr)
			cp.AuxInt = int64(e.valType.Size)
			b.Term = Terminator{Kind: TermRet, Results: []*Value{b.ConstInt(BoolType, 1)}}
		} else {
			v := b.NewValue(OpLoad, e.valType, valPtr)
			b.Term = Terminator{Kind: TermRet, Results: []*Value{v, b.ConstInt(BoolType, 1)}}
		}
	}

	nilBlk := fn.NewBlock("get_nil")
	dispatchBlk := fn.NewBlock("get_dispatch")
	isNil := entry.NewValue(OpCmp, BoolType, mVal, entry.ConstInt(PtrType(e.descT), 0))
	isNil.AuxCond = CondEQ
	entry.Term = Terminator{Kind: TermIf, Cond: isNil, Then: nilBlk, Else: dispatchBlk}
	retFalse(nilBlk)

	fb.cur = dispatchBlk
	kind := fb.loadStructField(mVal, e.descT, 0)
	statesPtr := fb.loadStructField(mVal, e.descT, 6)
	keysPtr := fb.loadStructField(mVal, e.descT, 7)
	valsPtr := fb.loadStructField(mVal, e.descT, 8)
	kStride := AlignUp(e.keyType.Size, e.keyType.Align)
	vStride := AlignUp(e.valType.Size, e.valType.Align)

	kind0Blk := fn.NewBlock("get_k0")
	kind2Blk := fn.NewBlock("get_k2")
	cases := []SwitchCase{{Value: int64(mapKindMutable), Target: kind0Blk}}
	var kind1Blk *BasicBlock
	if e.keyType.Kind != TypeString {
		kind1Blk = fn.NewBlock("get_k1")
		cases = append(cases, SwitchCase{Value: int64(mapKindDenseRO), Target: kind1Blk})
	}
	dispatchBlk.Term = Terminator{
		Kind:    TermSwitch,
		Tag:     kind,
		Cases:   cases,
		Default: kind2Blk,
	}

	// kind = 0: Robin Hood hash lookup.
	fb.cur = kind0Blk
	capMaskU32 := fb.convertIfNeeded(fb.loadStructField(mVal, e.descT, 2), U32Type)
	hash := fb.emitKeyHash(e.keyType, kArg)
	initIdx := fb.cur.NewValue(OpAnd, U32Type, hash, capMaskU32)
	idxSlot, idxAddr := fb.allocTemp("g_idx", U32Type)
	fb.cur.NewValue(OpStore, VoidType, idxAddr, initIdx)
	distSlot, distAddr := fb.allocTemp("g_dist", U32Type)
	fb.cur.NewValue(OpStore, VoidType, distAddr, fb.cur.ConstInt(U32Type, 0))

	k0Loop := fn.NewBlock("k0_loop")
	k0NotEmpty := fn.NewBlock("k0_occ")
	k0CheckEq := fn.NewBlock("k0_eq")
	k0Found := fn.NewBlock("k0_found")
	k0Next := fn.NewBlock("k0_next")
	k0Miss := fn.NewBlock("k0_miss")
	fb.cur.Term = Terminator{Kind: TermJump, Target: k0Loop}
	retFalse(k0Miss)

	fb.cur = k0Loop
	curIdx := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(idxSlot, U32Type))
	stPtr := fb.cur.NewValue(OpIndexPtr, PtrType(U8Type), statesPtr, curIdx)
	stPtr.AuxInt = 1
	stVal := fb.cur.NewValue(OpLoad, U8Type, stPtr)
	isEmpty := fb.cur.NewValue(OpCmp, BoolType, stVal, fb.cur.ConstInt(U8Type, 0))
	isEmpty.AuxCond = CondEQ
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isEmpty, Then: k0Miss, Else: k0NotEmpty}

	fb.cur = k0NotEmpty
	sDist := fb.emitSlotDist(e, statesPtr, keysPtr, capMaskU32, curIdx, stVal)
	curDist := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(distSlot, U32Type))
	tooFar := fb.cur.NewValue(OpCmp, BoolType, curDist, sDist)
	tooFar.AuxCond = CondUGT
	fb.cur.Term = Terminator{Kind: TermIf, Cond: tooFar, Then: k0Miss, Else: k0CheckEq}

	fb.cur = k0CheckEq
	kp := fb.cur.NewValue(OpIndexPtr, PtrType(e.keyType), keysPtr, curIdx)
	kp.AuxInt = int64(kStride)
	eq := fb.emitKeyEqual(e.keyType, kp, kArg)
	fb.cur.Term = Terminator{Kind: TermIf, Cond: eq, Then: k0Found, Else: k0Next}

	vp0 := k0Found.NewValue(OpIndexPtr, PtrType(e.valType), valsPtr, curIdx)
	vp0.AuxInt = int64(vStride)
	retFound(k0Found, vp0)

	nextIdx := k0Next.NewValue(OpAnd, U32Type,
		k0Next.NewValue(OpAdd, U32Type, curIdx, k0Next.ConstInt(U32Type, 1)),
		capMaskU32)
	k0NextAddr := k0Next.NewValue(OpAddrLocal, PtrType(U32Type))
	k0NextAddr.AuxInt = int64(idxSlot)
	k0Next.NewValue(OpStore, VoidType, k0NextAddr, nextIdx)
	nextDist := k0Next.NewValue(OpAdd, U32Type, curDist, k0Next.ConstInt(U32Type, 1))
	k0DistAddr := k0Next.NewValue(OpAddrLocal, PtrType(U32Type))
	k0DistAddr.AuxInt = int64(distSlot)
	k0Next.NewValue(OpStore, VoidType, k0DistAddr, nextDist)
	k0Next.Term = Terminator{Kind: TermJump, Target: k0Loop}

	// kind = 1: Dense RO table lookup.
	if kind1Blk != nil {
		fb.cur = kind1Blk
		spanU32 := fb.convertIfNeeded(fb.loadStructField(mVal, e.descT, 2), U32Type)
		minKey := fb.loadStructField(mVal, e.descT, 5)
		kI32 := fb.convertIfNeeded(kArg, I32Type)
		off := fb.convertIfNeeded(fb.cur.NewValue(OpSub, I32Type, kI32, minKey), U32Type)
		inSpan := fb.cur.NewValue(OpCmp, BoolType, off, spanU32)
		inSpan.AuxCond = CondULT
		k1Pres := fn.NewBlock("k1_pres")
		k1Hit := fn.NewBlock("k1_hit")
		k1Miss := fn.NewBlock("k1_miss")
		fb.cur.Term = Terminator{Kind: TermIf, Cond: inSpan, Then: k1Pres, Else: k1Miss}
		retFalse(k1Miss)

		presPtr := k1Pres.NewValue(OpIndexPtr, PtrType(U8Type), statesPtr, off)
		presPtr.AuxInt = 1
		pres := k1Pres.NewValue(OpLoad, U8Type, presPtr)
		hasPres := k1Pres.NewValue(OpCmp, BoolType, pres, k1Pres.ConstInt(U8Type, 0))
		hasPres.AuxCond = CondNE
		k1Pres.Term = Terminator{Kind: TermIf, Cond: hasPres, Then: k1Hit, Else: k1Miss}

		vp1 := k1Hit.NewValue(OpIndexPtr, PtrType(e.valType), valsPtr, off)
		vp1.AuxInt = int64(vStride)
		retFound(k1Hit, vp1)
	}

	// kind = 2: Sorted sparse int / string lookup (linear if <= 8, binary search if > 8).
	fb.cur = kind2Blk
	cntI32 := fb.convertIfNeeded(fb.loadStructField(mVal, e.descT, 3), I32Type)
	isZero := fb.cur.NewValue(OpCmp, BoolType, cntI32, fb.cur.ConstInt(I32Type, 0))
	isZero.AuxCond = CondEQ
	k2Miss := fn.NewBlock("k2_miss")
	k2NonEmpty := fn.NewBlock("k2_nonempty")
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isZero, Then: k2Miss, Else: k2NonEmpty}
	retFalse(k2Miss)

	fb.cur = k2NonEmpty
	useLin := fb.cur.NewValue(OpCmp, BoolType, cntI32, fb.cur.ConstInt(I32Type, 8))
	useLin.AuxCond = CondLE
	k2Lin := fn.NewBlock("k2_lin")
	k2Bin := fn.NewBlock("k2_bin")
	fb.cur.Term = Terminator{Kind: TermIf, Cond: useLin, Then: k2Lin, Else: k2Bin}

	// Linear scan (count <= 8).
	fb.cur = k2Lin
	linSlot, linAddr := fb.allocTemp("lin_i", I32Type)
	fb.cur.NewValue(OpStore, VoidType, linAddr, fb.cur.ConstInt(I32Type, 0))
	linCond := fn.NewBlock("lin_cond")
	linBody := fn.NewBlock("lin_body")
	linFound := fn.NewBlock("lin_found")
	linNext := fn.NewBlock("lin_next")
	fb.cur.Term = Terminator{Kind: TermJump, Target: linCond}

	fb.cur = linCond
	curLin := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(linSlot, I32Type))
	linLT := fb.cur.NewValue(OpCmp, BoolType, curLin, cntI32)
	linLT.AuxCond = CondLT
	fb.cur.Term = Terminator{Kind: TermIf, Cond: linLT, Then: linBody, Else: k2Miss}

	fb.cur = linBody
	kpLin := fb.cur.NewValue(OpIndexPtr, PtrType(e.keyType), keysPtr, fb.convertIfNeeded(curLin, U32Type))
	kpLin.AuxInt = int64(kStride)
	eqLin := fb.emitKeyEqual(e.keyType, kpLin, kArg)
	fb.cur.Term = Terminator{Kind: TermIf, Cond: eqLin, Then: linFound, Else: linNext}

	vpLin := linFound.NewValue(OpIndexPtr, PtrType(e.valType), valsPtr, fb.convertIfNeeded(curLin, U32Type))
	vpLin.AuxInt = int64(vStride)
	retFound(linFound, vpLin)

	nextLin := linNext.NewValue(OpAdd, I32Type, curLin, linNext.ConstInt(I32Type, 1))
	linNextAddr := linNext.NewValue(OpAddrLocal, PtrType(I32Type))
	linNextAddr.AuxInt = int64(linSlot)
	linNext.NewValue(OpStore, VoidType, linNextAddr, nextLin)
	linNext.Term = Terminator{Kind: TermJump, Target: linCond}

	// Binary search (count > 8).
	fb.cur = k2Bin
	loSlot, loAddr := fb.allocTemp("bin_lo", U32Type)
	hiSlot, hiAddr := fb.allocTemp("bin_hi", U32Type)
	fb.cur.NewValue(OpStore, VoidType, loAddr, fb.cur.ConstInt(U32Type, 0))
	fb.cur.NewValue(OpStore, VoidType, hiAddr, fb.convertIfNeeded(cntI32, U32Type))
	binCond := fn.NewBlock("bin_cond")
	binBody := fn.NewBlock("bin_body")
	binFound := fn.NewBlock("bin_found")
	binLtGt := fn.NewBlock("bin_ltgt")
	binRight := fn.NewBlock("bin_right")
	binLeft := fn.NewBlock("bin_left")
	fb.cur.Term = Terminator{Kind: TermJump, Target: binCond}

	fb.cur = binCond
	curLo := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(loSlot, U32Type))
	curHi := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(hiSlot, U32Type))
	hasRange := fb.cur.NewValue(OpCmp, BoolType, curLo, curHi)
	hasRange.AuxCond = CondULT
	fb.cur.Term = Terminator{Kind: TermIf, Cond: hasRange, Then: binBody, Else: k2Miss}

	fb.cur = binBody
	mid := fb.cur.NewValue(OpShr, U32Type,
		fb.cur.NewValue(OpAdd, U32Type, curLo, curHi),
		fb.cur.ConstInt(U32Type, 1))
	kpMid := fb.cur.NewValue(OpIndexPtr, PtrType(e.keyType), keysPtr, mid)
	kpMid.AuxInt = int64(kStride)
	cmpRes := fb.emitKeyCompare(e.keyType, kpMid, kArg)
	if e.keyType.Kind == TypeString {
		// Fix AuxSymbol on the OpCall inside emitKeyCompare.
		for _, ins := range fb.cur.Instrs {
			if ins.Op == OpCall && ins.AuxSymbol == "" {
				ins.AuxSymbol = fb.l.ensureMapStrcmpFunc().Name
			}
		}
	}
	isEqMid := fb.cur.NewValue(OpCmp, BoolType, cmpRes, fb.cur.ConstInt(I32Type, 0))
	isEqMid.AuxCond = CondEQ
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isEqMid, Then: binFound, Else: binLtGt}

	vpMid := binFound.NewValue(OpIndexPtr, PtrType(e.valType), valsPtr, mid)
	vpMid.AuxInt = int64(vStride)
	retFound(binFound, vpMid)

	isLtMid := binLtGt.NewValue(OpCmp, BoolType, cmpRes, binLtGt.ConstInt(I32Type, 0))
	isLtMid.AuxCond = CondLT
	binLtGt.Term = Terminator{Kind: TermIf, Cond: isLtMid, Then: binRight, Else: binLeft}

	newLo := binRight.NewValue(OpAdd, U32Type, mid, binRight.ConstInt(U32Type, 1))
	loWrite := binRight.NewValue(OpAddrLocal, PtrType(U32Type))
	loWrite.AuxInt = int64(loSlot)
	binRight.NewValue(OpStore, VoidType, loWrite, newLo)
	binRight.Term = Terminator{Kind: TermJump, Target: binCond}

	hiWrite := binLeft.NewValue(OpAddrLocal, PtrType(U32Type))
	hiWrite.AuxInt = int64(hiSlot)
	binLeft.NewValue(OpStore, VoidType, hiWrite, mid)
	binLeft.Term = Terminator{Kind: TermJump, Target: binCond}

	return fn
}

func (l *lowerer) ensureMapSetFunc(e *mapHelperEntry) *Func {
	if e.setFn != nil {
		return e.setFn
	}
	fn := &Func{
		Name: fmt.Sprintf("__map_set_%d", e.id),
		Params: []Param{
			{Name: "m", Type: PtrType(e.descT)},
			{Name: "k", Type: e.keyType},
			{Name: "v", Type: e.valType},
		},
	}
	l.unit.Funcs = append(l.unit.Funcs, fn)
	e.setFn = fn

	entry := fn.NewBlock("entry")
	fb := &funcBuilder{l: l, fn: fn, cur: entry, locals: make(map[*types.Var]int)}

	mVal := entry.NewValue(OpParam, PtrType(e.descT))
	mVal.AuxInt = 0

	trapNil := fn.NewBlock("set_trap_nil")
	trapNil.Term = Terminator{Kind: TermTrap, TrapMsg: "write to nil map"}
	checkRO := fn.NewBlock("set_check_ro")
	isNil := entry.NewValue(OpCmp, BoolType, mVal, entry.ConstInt(PtrType(e.descT), 0))
	isNil.AuxCond = CondEQ
	entry.Term = Terminator{Kind: TermIf, Cond: isNil, Then: trapNil, Else: checkRO}

	fb.cur = checkRO
	kind := fb.loadStructField(mVal, e.descT, 0)
	isRO := fb.cur.NewValue(OpCmp, BoolType, kind, fb.cur.ConstInt(U8Type, int64(mapKindMutable)))
	isRO.AuxCond = CondNE
	trapRO := fn.NewBlock("set_trap_ro")
	trapRO.Term = Terminator{Kind: TermTrap, TrapMsg: "write to read-only map"}
	initBlk := fn.NewBlock("set_init")
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isRO, Then: trapRO, Else: initBlk}

	fb.cur = initBlk
	curKSlot, curKAddr := fb.allocTemp("cur_k", e.keyType)
	if e.keyType.IsAggregate() {
		kParam := fb.cur.NewValue(OpParamAddr, PtrType(e.keyType))
		kParam.AuxInt = 1
		cp := fb.cur.NewValue(OpMemCopy, VoidType, curKAddr, kParam)
		cp.AuxInt = int64(e.keyType.Size)
	} else {
		kParam := fb.cur.NewValue(OpParam, e.keyType)
		kParam.AuxInt = 1
		fb.cur.NewValue(OpStore, VoidType, curKAddr, kParam)
	}

	curVSlot, curVAddr := fb.allocTemp("cur_v", e.valType)
	if e.valType.IsAggregate() {
		vParam := fb.cur.NewValue(OpParamAddr, PtrType(e.valType))
		vParam.AuxInt = 2
		cp := fb.cur.NewValue(OpMemCopy, VoidType, curVAddr, vParam)
		cp.AuxInt = int64(e.valType.Size)
	} else {
		vParam := fb.cur.NewValue(OpParam, e.valType)
		vParam.AuxInt = 2
		fb.cur.NewValue(OpStore, VoidType, curVAddr, vParam)
	}

	capMaskU32 := fb.convertIfNeeded(fb.loadStructField(mVal, e.descT, 2), U32Type)
	statesPtr := fb.loadStructField(mVal, e.descT, 6)
	keysPtr := fb.loadStructField(mVal, e.descT, 7)
	valsPtr := fb.loadStructField(mVal, e.descT, 8)
	kStride := AlignUp(e.keyType.Size, e.keyType.Align)
	vStride := AlignUp(e.valType.Size, e.valType.Align)

	var hashArg *Value
	if e.keyType.IsAggregate() {
		hashArg = curKAddr
	} else {
		hashArg = fb.cur.NewValue(OpLoad, e.keyType, fb.addrOfLocal(curKSlot, e.keyType))
	}
	initIdx := fb.cur.NewValue(OpAnd, U32Type, fb.emitKeyHash(e.keyType, hashArg), capMaskU32)
	idxSlot, idxAddr := fb.allocTemp("s_idx", U32Type)
	fb.cur.NewValue(OpStore, VoidType, idxAddr, initIdx)
	distSlot, distAddr := fb.allocTemp("s_dist", U32Type)
	fb.cur.NewValue(OpStore, VoidType, distAddr, fb.cur.ConstInt(U32Type, 0))

	loopBlk := fn.NewBlock("set_loop")
	emptyBlk := fn.NewBlock("set_empty")
	occBlk := fn.NewBlock("set_occ")
	trapOvf := fn.NewBlock("set_overflow")
	trapOvf.Term = Terminator{Kind: TermTrap, TrapMsg: "map capacity overflow"}
	insertBlk := fn.NewBlock("set_insert")
	overBlk := fn.NewBlock("set_overwrite")
	rhChkBlk := fn.NewBlock("set_rh")
	swapBlk := fn.NewBlock("set_swap")
	nextBlk := fn.NewBlock("set_next")

	fb.cur.Term = Terminator{Kind: TermJump, Target: loopBlk}

	fb.cur = loopBlk
	curIdx := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(idxSlot, U32Type))
	stPtr := fb.cur.NewValue(OpIndexPtr, PtrType(U8Type), statesPtr, curIdx)
	stPtr.AuxInt = 1
	stVal := fb.cur.NewValue(OpLoad, U8Type, stPtr)
	isEmpty := fb.cur.NewValue(OpCmp, BoolType, stVal, fb.cur.ConstInt(U8Type, 0))
	isEmpty.AuxCond = CondEQ
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isEmpty, Then: emptyBlk, Else: occBlk}

	// Empty slot: check count >= maxLen -> trap, else store & count++.
	fb.cur = emptyBlk
	cntU16 := fb.loadStructField(mVal, e.descT, 3)
	maxLenU16 := fb.loadStructField(mVal, e.descT, 4)
	isFull := fb.cur.NewValue(OpCmp, BoolType, cntU16, maxLenU16)
	isFull.AuxCond = CondUGE
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isFull, Then: trapOvf, Else: insertBlk}

	fb.cur = insertBlk
	kpIns := fb.cur.NewValue(OpIndexPtr, PtrType(e.keyType), keysPtr, curIdx)
	kpIns.AuxInt = int64(kStride)
	if e.keyType.IsAggregate() {
		cp := fb.cur.NewValue(OpMemCopy, VoidType, kpIns, fb.addrOfLocal(curKSlot, e.keyType))
		cp.AuxInt = int64(e.keyType.Size)
	} else {
		kv := fb.cur.NewValue(OpLoad, e.keyType, fb.addrOfLocal(curKSlot, e.keyType))
		fb.cur.NewValue(OpStore, VoidType, kpIns, kv)
	}
	vpIns := fb.cur.NewValue(OpIndexPtr, PtrType(e.valType), valsPtr, curIdx)
	vpIns.AuxInt = int64(vStride)
	if e.valType.IsAggregate() {
		cp := fb.cur.NewValue(OpMemCopy, VoidType, vpIns, fb.addrOfLocal(curVSlot, e.valType))
		cp.AuxInt = int64(e.valType.Size)
	} else {
		vv := fb.cur.NewValue(OpLoad, e.valType, fb.addrOfLocal(curVSlot, e.valType))
		fb.cur.NewValue(OpStore, VoidType, vpIns, vv)
	}
	curDistIns := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(distSlot, U32Type))
	encDistIns := fb.emitEncodeStateDist(curDistIns)
	fb.cur.NewValue(OpStore, VoidType, stPtr, encDistIns)
	newCnt := fb.cur.NewValue(OpAdd, U16Type, cntU16, fb.cur.ConstInt(U16Type, 1))
	fb.storeStructField(mVal, e.descT, 3, newCnt)
	fb.cur.Term = Terminator{Kind: TermRet}

	// Occupied slot: check key equality first.
	fb.cur = occBlk
	kpOcc := fb.cur.NewValue(OpIndexPtr, PtrType(e.keyType), keysPtr, curIdx)
	kpOcc.AuxInt = int64(kStride)
	var curKArg *Value
	if e.keyType.IsAggregate() {
		curKArg = fb.addrOfLocal(curKSlot, e.keyType)
	} else {
		curKArg = fb.cur.NewValue(OpLoad, e.keyType, fb.addrOfLocal(curKSlot, e.keyType))
	}
	eqOcc := fb.emitKeyEqual(e.keyType, kpOcc, curKArg)
	fb.cur.Term = Terminator{Kind: TermIf, Cond: eqOcc, Then: overBlk, Else: rhChkBlk}

	// Overwrite existing value.
	fb.cur = overBlk
	vpOver := fb.cur.NewValue(OpIndexPtr, PtrType(e.valType), valsPtr, curIdx)
	vpOver.AuxInt = int64(vStride)
	if e.valType.IsAggregate() {
		cp := fb.cur.NewValue(OpMemCopy, VoidType, vpOver, fb.addrOfLocal(curVSlot, e.valType))
		cp.AuxInt = int64(e.valType.Size)
	} else {
		vv := fb.cur.NewValue(OpLoad, e.valType, fb.addrOfLocal(curVSlot, e.valType))
		fb.cur.NewValue(OpStore, VoidType, vpOver, vv)
	}
	fb.cur.Term = Terminator{Kind: TermRet}

	// Robin Hood check: curDist > slotDist -> ensure count < maxLen then swap.
	fb.cur = rhChkBlk
	sDist := fb.emitSlotDist(e, statesPtr, keysPtr, capMaskU32, curIdx, stVal)
	curDist := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(distSlot, U32Type))
	shouldSwap := fb.cur.NewValue(OpCmp, BoolType, curDist, sDist)
	shouldSwap.AuxCond = CondUGT
	rhFullBlk := fn.NewBlock("set_rh_full")
	fb.cur.Term = Terminator{Kind: TermIf, Cond: shouldSwap, Then: rhFullBlk, Else: nextBlk}

	fb.cur = rhFullBlk
	cntU16RH := fb.loadStructField(mVal, e.descT, 3)
	maxLenRH := fb.loadStructField(mVal, e.descT, 4)
	isFullRH := fb.cur.NewValue(OpCmp, BoolType, cntU16RH, maxLenRH)
	isFullRH.AuxCond = CondUGE
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isFullRH, Then: trapOvf, Else: swapBlk}

	fb.cur = swapBlk
	// Swap curK with keys[curIdx].
	if e.keyType.IsAggregate() {
		_, tmpKAddr := fb.allocTemp("tmp_k", e.keyType)
		cp1 := fb.cur.NewValue(OpMemCopy, VoidType, tmpKAddr, kpOcc)
		cp1.AuxInt = int64(e.keyType.Size)
		cp2 := fb.cur.NewValue(OpMemCopy, VoidType, kpOcc, fb.addrOfLocal(curKSlot, e.keyType))
		cp2.AuxInt = int64(e.keyType.Size)
		cp3 := fb.cur.NewValue(OpMemCopy, VoidType, fb.addrOfLocal(curKSlot, e.keyType), tmpKAddr)
		cp3.AuxInt = int64(e.keyType.Size)
	} else {
		oldK := fb.cur.NewValue(OpLoad, e.keyType, kpOcc)
		newK := fb.cur.NewValue(OpLoad, e.keyType, fb.addrOfLocal(curKSlot, e.keyType))
		fb.cur.NewValue(OpStore, VoidType, kpOcc, newK)
		fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(curKSlot, e.keyType), oldK)
	}
	// Swap curV with vals[curIdx].
	vpSwap := fb.cur.NewValue(OpIndexPtr, PtrType(e.valType), valsPtr, curIdx)
	vpSwap.AuxInt = int64(vStride)
	if e.valType.IsAggregate() {
		_, tmpVAddr := fb.allocTemp("tmp_v", e.valType)
		cp1 := fb.cur.NewValue(OpMemCopy, VoidType, tmpVAddr, vpSwap)
		cp1.AuxInt = int64(e.valType.Size)
		cp2 := fb.cur.NewValue(OpMemCopy, VoidType, vpSwap, fb.addrOfLocal(curVSlot, e.valType))
		cp2.AuxInt = int64(e.valType.Size)
		cp3 := fb.cur.NewValue(OpMemCopy, VoidType, fb.addrOfLocal(curVSlot, e.valType), tmpVAddr)
		cp3.AuxInt = int64(e.valType.Size)
	} else {
		oldV := fb.cur.NewValue(OpLoad, e.valType, vpSwap)
		newV := fb.cur.NewValue(OpLoad, e.valType, fb.addrOfLocal(curVSlot, e.valType))
		fb.cur.NewValue(OpStore, VoidType, vpSwap, newV)
		fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(curVSlot, e.valType), oldV)
	}
	encDistSwap := fb.emitEncodeStateDist(curDist)
	fb.cur.NewValue(OpStore, VoidType, stPtr, encDistSwap)
	fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(distSlot, U32Type), sDist)
	fb.cur.Term = Terminator{Kind: TermJump, Target: nextBlk}

	fb.cur = nextBlk
	nxtIdx := fb.cur.NewValue(OpAnd, U32Type,
		fb.cur.NewValue(OpAdd, U32Type, curIdx, fb.cur.ConstInt(U32Type, 1)),
		capMaskU32)
	fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(idxSlot, U32Type), nxtIdx)
	curDistNext := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(distSlot, U32Type))
	nxtDist := fb.cur.NewValue(OpAdd, U32Type, curDistNext, fb.cur.ConstInt(U32Type, 1))
	fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(distSlot, U32Type), nxtDist)
	fb.cur.Term = Terminator{Kind: TermJump, Target: loopBlk}

	return fn
}

func (fb *funcBuilder) emitEncodeStateDist(distU32 *Value) *Value {
	plus1 := fb.cur.NewValue(OpAdd, U32Type, distU32, fb.cur.ConstInt(U32Type, 1))
	cmp := fb.cur.NewValue(OpCmp, BoolType, plus1, fb.cur.ConstInt(U32Type, 255))
	cmp.AuxCond = CondUGE
	clampBlk := fb.fn.NewBlock("dist_clamp")
	rawBlk := fb.fn.NewBlock("dist_raw")
	mergeBlk := fb.fn.NewBlock("dist_merge")
	resSlot, resAddr := fb.allocTemp("enc_d", U8Type)
	fb.cur.Term = Terminator{Kind: TermIf, Cond: cmp, Then: clampBlk, Else: rawBlk}

	clampBlk.NewValue(OpStore, VoidType, resAddr, clampBlk.ConstInt(U8Type, 255))
	clampBlk.Term = Terminator{Kind: TermJump, Target: mergeBlk}

	rawBlk.NewValue(OpStore, VoidType, resAddr, rawBlk.NewValue(OpConvert, U8Type, plus1))
	rawBlk.Term = Terminator{Kind: TermJump, Target: mergeBlk}

	fb.cur = mergeBlk
	return fb.cur.NewValue(OpLoad, U8Type, fb.addrOfLocal(resSlot, U8Type))
}

func (l *lowerer) ensureMapDelFunc(e *mapHelperEntry) *Func {
	if e.delFn != nil {
		return e.delFn
	}
	fn := &Func{
		Name: fmt.Sprintf("__map_del_%d", e.id),
		Params: []Param{
			{Name: "m", Type: PtrType(e.descT)},
			{Name: "k", Type: e.keyType},
		},
	}
	l.unit.Funcs = append(l.unit.Funcs, fn)
	e.delFn = fn

	entry := fn.NewBlock("entry")
	fb := &funcBuilder{l: l, fn: fn, cur: entry, locals: make(map[*types.Var]int)}

	mVal := entry.NewValue(OpParam, PtrType(e.descT))
	mVal.AuxInt = 0
	var kArg *Value
	if e.keyType.IsAggregate() {
		kArg = entry.NewValue(OpParamAddr, PtrType(e.keyType))
		kArg.AuxInt = 1
	} else {
		kArg = entry.NewValue(OpParam, e.keyType)
		kArg.AuxInt = 1
	}

	retBlk := fn.NewBlock("del_ret")
	retBlk.Term = Terminator{Kind: TermRet}

	checkRO := fn.NewBlock("del_check_ro")
	isNil := entry.NewValue(OpCmp, BoolType, mVal, entry.ConstInt(PtrType(e.descT), 0))
	isNil.AuxCond = CondEQ
	entry.Term = Terminator{Kind: TermIf, Cond: isNil, Then: retBlk, Else: checkRO}

	fb.cur = checkRO
	kind := fb.loadStructField(mVal, e.descT, 0)
	isRO := fb.cur.NewValue(OpCmp, BoolType, kind, fb.cur.ConstInt(U8Type, int64(mapKindMutable)))
	isRO.AuxCond = CondNE
	trapRO := fn.NewBlock("del_trap_ro")
	trapRO.Term = Terminator{Kind: TermTrap, TrapMsg: "delete on read-only map"}
	searchInit := fn.NewBlock("del_search_init")
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isRO, Then: trapRO, Else: searchInit}

	fb.cur = searchInit
	capMaskU32 := fb.convertIfNeeded(fb.loadStructField(mVal, e.descT, 2), U32Type)
	statesPtr := fb.loadStructField(mVal, e.descT, 6)
	keysPtr := fb.loadStructField(mVal, e.descT, 7)
	valsPtr := fb.loadStructField(mVal, e.descT, 8)
	kStride := AlignUp(e.keyType.Size, e.keyType.Align)
	vStride := AlignUp(e.valType.Size, e.valType.Align)

	initIdx := fb.cur.NewValue(OpAnd, U32Type, fb.emitKeyHash(e.keyType, kArg), capMaskU32)
	idxSlot, idxAddr := fb.allocTemp("d_idx", U32Type)
	fb.cur.NewValue(OpStore, VoidType, idxAddr, initIdx)
	distSlot, distAddr := fb.allocTemp("d_dist", U32Type)
	fb.cur.NewValue(OpStore, VoidType, distAddr, fb.cur.ConstInt(U32Type, 0))

	sLoop := fn.NewBlock("del_search")
	sOcc := fn.NewBlock("del_occ")
	sEq := fn.NewBlock("del_eq")
	sNext := fn.NewBlock("del_snext")
	shiftLoop := fn.NewBlock("del_shift")
	fb.cur.Term = Terminator{Kind: TermJump, Target: sLoop}

	fb.cur = sLoop
	curIdx := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(idxSlot, U32Type))
	stPtr := fb.cur.NewValue(OpIndexPtr, PtrType(U8Type), statesPtr, curIdx)
	stPtr.AuxInt = 1
	stVal := fb.cur.NewValue(OpLoad, U8Type, stPtr)
	isEmpty := fb.cur.NewValue(OpCmp, BoolType, stVal, fb.cur.ConstInt(U8Type, 0))
	isEmpty.AuxCond = CondEQ
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isEmpty, Then: retBlk, Else: sOcc}

	fb.cur = sOcc
	sDist := fb.emitSlotDist(e, statesPtr, keysPtr, capMaskU32, curIdx, stVal)
	curDist := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(distSlot, U32Type))
	tooFar := fb.cur.NewValue(OpCmp, BoolType, curDist, sDist)
	tooFar.AuxCond = CondUGT
	fb.cur.Term = Terminator{Kind: TermIf, Cond: tooFar, Then: retBlk, Else: sEq}

	fb.cur = sEq
	kp := fb.cur.NewValue(OpIndexPtr, PtrType(e.keyType), keysPtr, curIdx)
	kp.AuxInt = int64(kStride)
	eq := fb.emitKeyEqual(e.keyType, kp, kArg)
	fb.cur.Term = Terminator{Kind: TermIf, Cond: eq, Then: shiftLoop, Else: sNext}

	nxtIdx := sNext.NewValue(OpAnd, U32Type,
		sNext.NewValue(OpAdd, U32Type, curIdx, sNext.ConstInt(U32Type, 1)),
		capMaskU32)
	sNextAddr := sNext.NewValue(OpAddrLocal, PtrType(U32Type))
	sNextAddr.AuxInt = int64(idxSlot)
	sNext.NewValue(OpStore, VoidType, sNextAddr, nxtIdx)
	nxtDist := sNext.NewValue(OpAdd, U32Type, curDist, sNext.ConstInt(U32Type, 1))
	sDistAddr := sNext.NewValue(OpAddrLocal, PtrType(U32Type))
	sDistAddr.AuxInt = int64(distSlot)
	sNext.NewValue(OpStore, VoidType, sDistAddr, nxtDist)
	sNext.Term = Terminator{Kind: TermJump, Target: sLoop}

	// Backward-shift deletion loop starting with pos = idxSlot.
	fb.cur = shiftLoop
	pos := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(idxSlot, U32Type))
	nxt := fb.cur.NewValue(OpAnd, U32Type,
		fb.cur.NewValue(OpAdd, U32Type, pos, fb.cur.ConstInt(U32Type, 1)),
		capMaskU32)
	nxtStPtr := fb.cur.NewValue(OpIndexPtr, PtrType(U8Type), statesPtr, nxt)
	nxtStPtr.AuxInt = 1
	nxtSt := fb.cur.NewValue(OpLoad, U8Type, nxtStPtr)

	shiftFinish := fn.NewBlock("del_finish")
	shiftCheckDist := fn.NewBlock("del_chkdist")
	shiftCopy := fn.NewBlock("del_copy")

	nxtEmpty := fb.cur.NewValue(OpCmp, BoolType, nxtSt, fb.cur.ConstInt(U8Type, 0))
	nxtEmpty.AuxCond = CondEQ
	fb.cur.Term = Terminator{Kind: TermIf, Cond: nxtEmpty, Then: shiftFinish, Else: shiftCheckDist}

	fb.cur = shiftCheckDist
	nxtDistVal := fb.emitSlotDist(e, statesPtr, keysPtr, capMaskU32, nxt, nxtSt)
	isHome := fb.cur.NewValue(OpCmp, BoolType, nxtDistVal, fb.cur.ConstInt(U32Type, 0))
	isHome.AuxCond = CondEQ
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isHome, Then: shiftFinish, Else: shiftCopy}

	fb.cur = shiftCopy
	dstK := fb.cur.NewValue(OpIndexPtr, PtrType(e.keyType), keysPtr, pos)
	dstK.AuxInt = int64(kStride)
	srcK := fb.cur.NewValue(OpIndexPtr, PtrType(e.keyType), keysPtr, nxt)
	srcK.AuxInt = int64(kStride)
	if e.keyType.IsAggregate() {
		cp := fb.cur.NewValue(OpMemCopy, VoidType, dstK, srcK)
		cp.AuxInt = int64(e.keyType.Size)
	} else {
		fb.cur.NewValue(OpStore, VoidType, dstK, fb.cur.NewValue(OpLoad, e.keyType, srcK))
	}
	dstV := fb.cur.NewValue(OpIndexPtr, PtrType(e.valType), valsPtr, pos)
	dstV.AuxInt = int64(vStride)
	srcV := fb.cur.NewValue(OpIndexPtr, PtrType(e.valType), valsPtr, nxt)
	srcV.AuxInt = int64(vStride)
	if e.valType.IsAggregate() {
		cp := fb.cur.NewValue(OpMemCopy, VoidType, dstV, srcV)
		cp.AuxInt = int64(e.valType.Size)
	} else {
		fb.cur.NewValue(OpStore, VoidType, dstV, fb.cur.NewValue(OpLoad, e.valType, srcV))
	}
	shiftedDist := fb.cur.NewValue(OpSub, U32Type, nxtDistVal, fb.cur.ConstInt(U32Type, 1))
	encShifted := fb.emitEncodeStateDist(shiftedDist)
	posStPtr := fb.cur.NewValue(OpIndexPtr, PtrType(U8Type), statesPtr, pos)
	posStPtr.AuxInt = 1
	fb.cur.NewValue(OpStore, VoidType, posStPtr, encShifted)
	fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(idxSlot, U32Type), nxt)
	fb.cur.Term = Terminator{Kind: TermJump, Target: shiftLoop}

	fb.cur = shiftFinish
	posStEnd := fb.cur.NewValue(OpIndexPtr, PtrType(U8Type), statesPtr, pos)
	posStEnd.AuxInt = 1
	fb.cur.NewValue(OpStore, VoidType, posStEnd, fb.cur.ConstInt(U8Type, 0))
	cntCur := fb.loadStructField(mVal, e.descT, 3)
	cntDec := fb.cur.NewValue(OpSub, U16Type, cntCur, fb.cur.ConstInt(U16Type, 1))
	fb.storeStructField(mVal, e.descT, 3, cntDec)
	fb.cur.Term = Terminator{Kind: TermRet}

	return fn
}

func (fb *funcBuilder) lowerMapArgVal(expr ast.Expr, expectedIR *Type) (*Value, error) {
	if expectedIR.IsAggregate() {
		ptr, _, err := fb.lowerAggregatePtr(expr)
		return ptr, err
	}
	v, err := fb.lowerExpr(expr)
	if err != nil {
		return nil, err
	}
	return fb.convertIfNeeded(v, expectedIR), nil
}

func (fb *funcBuilder) lowerMapGetCall(idx *ast.IndexExpr, mt *types.Map) (val *Value, okVal *Value, valIR *Type, err error) {
	entry := fb.l.getMapHelperEntry(mt.Key(), mt.Elem())
	getFn := fb.l.ensureMapGetFunc(entry)
	mVal, err := fb.lowerExpr(idx.X)
	if err != nil {
		return nil, nil, nil, err
	}
	kVal, err := fb.lowerMapArgVal(idx.Index, entry.keyType)
	if err != nil {
		return nil, nil, nil, err
	}
	if entry.valType.IsAggregate() {
		_, retPtr := fb.allocTemp("__map_v", entry.valType)
		call := fb.cur.NewValue(OpCall, BoolType, mVal, kVal, retPtr)
		call.AuxSymbol = getFn.Name
		return retPtr, call, entry.valType, nil
	}
	tupT := TupleType([]*Type{entry.valType, BoolType})
	call := fb.cur.NewValue(OpCall, tupT, mVal, kVal)
	call.AuxSymbol = getFn.Name
	vSel := fb.cur.NewValue(OpSelect, entry.valType, call)
	vSel.AuxInt = 0
	okSel := fb.cur.NewValue(OpSelect, BoolType, call)
	okSel.AuxInt = 1
	return vSel, okSel, entry.valType, nil
}

func (fb *funcBuilder) lowerMapSetCall(idx *ast.IndexExpr, mt *types.Map, valExpr ast.Expr, preEvaluatedVal *Value) error {
	entry := fb.l.getMapHelperEntry(mt.Key(), mt.Elem())
	setFn := fb.l.ensureMapSetFunc(entry)
	mVal, err := fb.lowerExpr(idx.X)
	if err != nil {
		return err
	}
	kVal, err := fb.lowerMapArgVal(idx.Index, entry.keyType)
	if err != nil {
		return err
	}
	vVal := preEvaluatedVal
	if vVal == nil {
		vVal, err = fb.lowerMapArgVal(valExpr, entry.valType)
		if err != nil {
			return err
		}
	} else if !entry.valType.IsAggregate() {
		vVal = fb.convertIfNeeded(vVal, entry.valType)
	}
	call := fb.cur.NewValue(OpCall, VoidType, mVal, kVal, vVal)
	call.AuxSymbol = setFn.Name
	return nil
}

func (fb *funcBuilder) lowerMapDeleteCall(ex *ast.CallExpr) error {
	if len(ex.Args) != 2 {
		return fmt.Errorf("ir: delete expects 2 arguments")
	}
	mt, ok := fb.pkg.TypesInfo.TypeOf(ex.Args[0]).Underlying().(*types.Map)
	if !ok {
		return fmt.Errorf("ir: delete target is not a map")
	}
	entry := fb.l.getMapHelperEntry(mt.Key(), mt.Elem())
	delFn := fb.l.ensureMapDelFunc(entry)
	mVal, err := fb.lowerExpr(ex.Args[0])
	if err != nil {
		return err
	}
	kVal, err := fb.lowerMapArgVal(ex.Args[1], entry.keyType)
	if err != nil {
		return err
	}
	call := fb.cur.NewValue(OpCall, VoidType, mVal, kVal)
	call.AuxSymbol = delFn.Name
	return nil
}

func (fb *funcBuilder) lowerMapRange(st *ast.RangeStmt, mt *types.Map, label string) error {
	entry := fb.l.getMapHelperEntry(mt.Key(), mt.Elem())
	mVal, err := fb.lowerExpr(st.X)
	if err != nil {
		return err
	}
	mSlot, mAddr := fb.allocTemp("__range_map", PtrType(entry.descT))
	fb.cur.NewValue(OpStore, VoidType, mAddr, mVal)

	exitBlk := fb.fn.NewBlock("mrange_exit")
	initBlk := fb.fn.NewBlock("mrange_init")
	mLoaded := fb.cur.NewValue(OpLoad, PtrType(entry.descT), fb.addrOfLocal(mSlot, PtrType(entry.descT)))
	isNil := fb.cur.NewValue(OpCmp, BoolType, mLoaded, fb.cur.ConstInt(PtrType(entry.descT), 0))
	isNil.AuxCond = CondEQ
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isNil, Then: exitBlk, Else: initBlk}

	fb.cur = initBlk
	kind := fb.loadStructField(mLoaded, entry.descT, 0)
	capMaskU32 := fb.convertIfNeeded(fb.loadStructField(mLoaded, entry.descT, 2), U32Type)
	countU32 := fb.convertIfNeeded(fb.loadStructField(mLoaded, entry.descT, 3), U32Type)
	minKeyI32 := fb.loadStructField(mLoaded, entry.descT, 5)
	statesPtr := fb.loadStructField(mLoaded, entry.descT, 6)
	keysPtr := fb.loadStructField(mLoaded, entry.descT, 7)
	valsPtr := fb.loadStructField(mLoaded, entry.descT, 8)

	limitSlot, limitAddr := fb.allocTemp("__mr_lim", U32Type)
	lim0Blk := fb.fn.NewBlock("mr_lim0")
	lim1Blk := fb.fn.NewBlock("mr_lim1")
	lim2Blk := fb.fn.NewBlock("mr_lim2")
	loopStart := fb.fn.NewBlock("mr_start")

	fb.cur.Term = Terminator{
		Kind: TermSwitch,
		Tag:  kind,
		Cases: []SwitchCase{
			{Value: int64(mapKindMutable), Target: lim0Blk},
			{Value: int64(mapKindDenseRO), Target: lim1Blk},
		},
		Default: lim2Blk,
	}

	lim0Blk.NewValue(OpStore, VoidType, limitAddr,
		lim0Blk.NewValue(OpAdd, U32Type, capMaskU32, lim0Blk.ConstInt(U32Type, 1)))
	lim0Blk.Term = Terminator{Kind: TermJump, Target: loopStart}

	lim1Blk.NewValue(OpStore, VoidType, limitAddr, capMaskU32)
	lim1Blk.Term = Terminator{Kind: TermJump, Target: loopStart}

	lim2Blk.NewValue(OpStore, VoidType, limitAddr, countU32)
	lim2Blk.Term = Terminator{Kind: TermJump, Target: loopStart}

	fb.cur = loopStart
	idxSlot, idxAddr := fb.allocTemp("__mr_idx", U32Type)
	fb.cur.NewValue(OpStore, VoidType, idxAddr, fb.cur.ConstInt(U32Type, 0))

	condBlk := fb.fn.NewBlock("mr_cond")
	occChkBlk := fb.fn.NewBlock("mr_occ")
	stateChkBlk := fb.fn.NewBlock("mr_st")
	bodyBlk := fb.fn.NewBlock("mr_body")
	postBlk := fb.fn.NewBlock("mr_post")
	fb.cur.Term = Terminator{Kind: TermJump, Target: condBlk}

	fb.cur = condBlk
	curIdx := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(idxSlot, U32Type))
	curLim := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(limitSlot, U32Type))
	hasNext := fb.cur.NewValue(OpCmp, BoolType, curIdx, curLim)
	hasNext.AuxCond = CondULT
	fb.cur.Term = Terminator{Kind: TermIf, Cond: hasNext, Then: occChkBlk, Else: exitBlk}

	fb.cur = occChkBlk
	isKind2 := fb.cur.NewValue(OpCmp, BoolType, kind, fb.cur.ConstInt(U8Type, int64(mapKindSorted)))
	isKind2.AuxCond = CondEQ
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isKind2, Then: bodyBlk, Else: stateChkBlk}

	fb.cur = stateChkBlk
	stPtr := fb.cur.NewValue(OpIndexPtr, PtrType(U8Type), statesPtr, curIdx)
	stPtr.AuxInt = 1
	stVal := fb.cur.NewValue(OpLoad, U8Type, stPtr)
	isOccupied := fb.cur.NewValue(OpCmp, BoolType, stVal, fb.cur.ConstInt(U8Type, 0))
	isOccupied.AuxCond = CondNE
	fb.cur.Term = Terminator{Kind: TermIf, Cond: isOccupied, Then: bodyBlk, Else: postBlk}

	fb.loops = append(fb.loops, loopTarget{breakBlk: exitBlk, continueBlk: postBlk, label: label})
	fb.cur = bodyBlk

	iterIdx := fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(idxSlot, U32Type))
	if st.Key != nil && !isBlankIdent(st.Key) {
		if st.Tok == token.DEFINE {
			if id, ok := unwrapASTParen(st.Key).(*ast.Ident); ok {
				if v, ok := fb.pkg.TypesInfo.Defs[id].(*types.Var); ok {
					fb.locals[v] = fb.fn.AddLocal(v.Name(), fb.l.goTypeToIR(v.Type()))
				}
			}
		}
		kAddr, kT, err := fb.lowerAddr(st.Key)
		if err != nil {
			return err
		}
		kStride := AlignUp(entry.keyType.Size, entry.keyType.Align)
		if entry.keyType.Kind == TypeString {
			srcK := fb.cur.NewValue(OpIndexPtr, PtrType(entry.keyType), keysPtr, iterIdx)
			srcK.AuxInt = int64(kStride)
			cp := fb.cur.NewValue(OpMemCopy, VoidType, kAddr, srcK)
			cp.AuxInt = int64(entry.keyType.Size)
		} else {
			isDense := fb.cur.NewValue(OpCmp, BoolType, kind, fb.cur.ConstInt(U8Type, int64(mapKindDenseRO)))
			isDense.AuxCond = CondEQ
			denseKBlk := fb.fn.NewBlock("mr_k_dense")
			arrKBlk := fb.fn.NewBlock("mr_k_arr")
			kDoneBlk := fb.fn.NewBlock("mr_k_done")
			fb.cur.Term = Terminator{Kind: TermIf, Cond: isDense, Then: denseKBlk, Else: arrKBlk}

			fb.cur = denseKBlk
			sumK := fb.cur.NewValue(OpAdd, I32Type, minKeyI32, fb.convertIfNeeded(iterIdx, I32Type))
			fb.cur.NewValue(OpStore, VoidType, kAddr, fb.convertIfNeeded(sumK, kT))
			fb.cur.Term = Terminator{Kind: TermJump, Target: kDoneBlk}

			fb.cur = arrKBlk
			srcK := fb.cur.NewValue(OpIndexPtr, PtrType(entry.keyType), keysPtr, iterIdx)
			srcK.AuxInt = int64(kStride)
			loadedK := fb.cur.NewValue(OpLoad, entry.keyType, srcK)
			fb.cur.NewValue(OpStore, VoidType, kAddr, fb.convertIfNeeded(loadedK, kT))
			fb.cur.Term = Terminator{Kind: TermJump, Target: kDoneBlk}

			fb.cur = kDoneBlk
		}
	}

	if st.Value != nil && !isBlankIdent(st.Value) {
		if st.Tok == token.DEFINE {
			if id, ok := unwrapASTParen(st.Value).(*ast.Ident); ok {
				if v, ok := fb.pkg.TypesInfo.Defs[id].(*types.Var); ok {
					fb.locals[v] = fb.fn.AddLocal(v.Name(), fb.l.goTypeToIR(v.Type()))
				}
			}
		}
		vAddr, vT, err := fb.lowerAddr(st.Value)
		if err != nil {
			return err
		}
		vStride := AlignUp(entry.valType.Size, entry.valType.Align)
		srcV := fb.cur.NewValue(OpIndexPtr, PtrType(entry.valType), valsPtr, iterIdx)
		srcV.AuxInt = int64(vStride)
		if vT.IsAggregate() {
			cp := fb.cur.NewValue(OpMemCopy, VoidType, vAddr, srcV)
			cp.AuxInt = int64(vT.Size)
		} else {
			loadedV := fb.cur.NewValue(OpLoad, entry.valType, srcV)
			fb.cur.NewValue(OpStore, VoidType, vAddr, fb.convertIfNeeded(loadedV, vT))
		}
	}

	if err := fb.lowerBlock(st.Body); err != nil {
		return err
	}
	if fb.cur.Term.Kind == TermNone {
		fb.cur.Term = Terminator{Kind: TermJump, Target: postBlk}
	}
	fb.loops = fb.loops[:len(fb.loops)-1]

	fb.cur = postBlk
	nextI := fb.cur.NewValue(OpAdd, U32Type,
		fb.cur.NewValue(OpLoad, U32Type, fb.addrOfLocal(idxSlot, U32Type)),
		fb.cur.ConstInt(U32Type, 1))
	fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(idxSlot, U32Type), nextI)
	fb.cur.Term = Terminator{Kind: TermJump, Target: condBlk}

	fb.cur = exitBlk
	return nil
}

// Compile-time math and float64 constant folding & init() loop unrolling.

type irFoldEnv struct {
	ints   map[*types.Var]int64
	floats map[*types.Var]float64
}

func (e *irFoldEnv) clone() *irFoldEnv {
	out := &irFoldEnv{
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

func evalIRMathFunc1(name string, x float64) (float64, bool) {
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

func evalIRMathFunc2(name string, x, y float64) (float64, bool) {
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

func isIRFloatType(t types.Type) bool {
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	if !ok {
		return false
	}
	return b.Kind() == types.Float32 || b.Kind() == types.Float64 || b.Kind() == types.UntypedFloat
}

func isIRIntConvTarget(t types.Type) bool {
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

func (l *lowerer) evalConstFloat64(p *packages.Package, expr ast.Expr, env *irFoldEnv) (float64, bool) {
	if expr == nil || p == nil || p.TypesInfo == nil {
		return 0, false
	}
	expr = unwrapASTParen(expr)
	if tv, ok := p.TypesInfo.Types[expr]; ok && tv.Value != nil {
		if tv.Value.Kind() == constant.Int || tv.Value.Kind() == constant.Float {
			f, okF := constant.Float64Val(tv.Value)
			if !okF || math.IsNaN(f) || math.IsInf(f, 0) {
				return 0, false
			}
			return f, true
		}
	}
	switch ex := expr.(type) {
	case *ast.Ident:
		if env != nil {
			if v, ok := p.TypesInfo.Uses[ex].(*types.Var); ok {
				if fv, found := env.floats[v]; found {
					return fv, true
				}
				if iv, found := env.ints[v]; found {
					return float64(iv), true
				}
			}
		}
		return 0, false
	case *ast.UnaryExpr:
		x, ok := l.evalConstFloat64(p, ex.X, env)
		if !ok {
			return 0, false
		}
		switch ex.Op {
		case token.ADD:
			return x, true
		case token.SUB:
			return -x, true
		}
	case *ast.BinaryExpr:
		x, okX := l.evalConstFloat64(p, ex.X, env)
		y, okY := l.evalConstFloat64(p, ex.Y, env)
		if !okX || !okY {
			return 0, false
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
				return 0, false
			}
			res = x / y
		default:
			return 0, false
		}
		if math.IsNaN(res) || math.IsInf(res, 0) {
			return 0, false
		}
		return res, true
	case *ast.CallExpr:
		if tv, ok := p.TypesInfo.Types[ex.Fun]; ok && tv.IsType() && len(ex.Args) == 1 {
			if isIRFloatType(tv.Type) {
				if isIRFloatType(p.TypesInfo.TypeOf(ex.Args[0])) {
					v, okV := l.evalConstFloat64(p, ex.Args[0], env)
					if !okV {
						return 0, false
					}
					if b, okB := tv.Type.Underlying().(*types.Basic); okB && b.Kind() == types.Float32 {
						v = float64(float32(v))
					}
					return v, true
				}
				iv, okI := l.evalStaticScalarEnv(p, ex.Args[0], env)
				if okI {
					return float64(iv), true
				}
				return 0, false
			}
		}
		fn := resolveCalledFunc(p, ex)
		if fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "math" {
			if len(ex.Args) == 1 {
				x, okX := l.evalConstFloat64(p, ex.Args[0], env)
				if !okX {
					return 0, false
				}
				res, okM := evalIRMathFunc1(fn.Name(), x)
				if !okM || math.IsNaN(res) || math.IsInf(res, 0) {
					return 0, false
				}
				return res, true
			}
			if len(ex.Args) == 2 {
				x, okX := l.evalConstFloat64(p, ex.Args[0], env)
				y, okY := l.evalConstFloat64(p, ex.Args[1], env)
				if !okX || !okY {
					return 0, false
				}
				res, okM := evalIRMathFunc2(fn.Name(), x, y)
				if !okM || math.IsNaN(res) || math.IsInf(res, 0) {
					return 0, false
				}
				return res, true
			}
		}
	}
	return 0, false
}

func (l *lowerer) evalStaticScalarEnv(p *packages.Package, e ast.Expr, env *irFoldEnv) (int64, bool) {
	if e == nil {
		return 0, false
	}
	e = unwrapASTParen(e)
	if tv, ok := p.TypesInfo.Types[e]; ok && tv.Value != nil {
		switch tv.Value.Kind() {
		case constant.Bool:
			if constant.BoolVal(tv.Value) {
				return 1, true
			}
			return 0, true
		case constant.Int:
			if v, ok := constant.Int64Val(tv.Value); ok {
				return v, true
			}
			if u, ok := constant.Uint64Val(tv.Value); ok {
				return int64(u), true
			}
		}
		return 0, false
	}
	switch ex := e.(type) {
	case *ast.Ident:
		if env != nil {
			if v, ok := p.TypesInfo.Uses[ex].(*types.Var); ok {
				if iv, found := env.ints[v]; found {
					return iv, true
				}
			}
		}
	case *ast.CallExpr:
		if fn := resolveCalledFunc(p, ex); fn != nil && fn.Pkg() != nil && isPkgSuffix(fn.Pkg().Path(), "/fixed") {
			if (fn.Name() == "FromFloat" || fn.Name() == "FromFloat16") && len(ex.Args) == 1 {
				fval, ok := l.evalConstFloat64(p, ex.Args[0], env)
				if !ok {
					return 0, false
				}
				if fn.Name() == "FromFloat" {
					return int64(int32(math.Round(fval * 65536.0))), true
				}
				return int64(int16(math.Round(fval * 256.0))), true
			}
		}
		if id, ok := unwrapASTParen(ex.Fun).(*ast.Ident); ok {
			if b, okB := p.TypesInfo.Uses[id].(*types.Builtin); okB && b.Name() == "len" && len(ex.Args) == 1 {
				if argT := p.TypesInfo.TypeOf(ex.Args[0]); argT != nil {
					if arr, isArr := argT.Underlying().(*types.Array); isArr {
						return arr.Len(), true
					}
				}
			}
		}
		if tv, ok := p.TypesInfo.Types[ex.Fun]; ok && tv.IsType() && len(ex.Args) == 1 {
			if isIRIntConvTarget(tv.Type) && isIRFloatType(p.TypesInfo.TypeOf(ex.Args[0])) {
				fval, ok := l.evalConstFloat64(p, ex.Args[0], env)
				if !ok {
					return 0, false
				}
				return truncateToType(int64(fval), l.goTypeToIR(tv.Type)), true
			}
			v, ok := l.evalStaticScalarEnv(p, ex.Args[0], env)
			if !ok {
				return 0, false
			}
			return truncateToType(v, l.goTypeToIR(tv.Type)), true
		}
	case *ast.UnaryExpr:
		x, ok := l.evalStaticScalarEnv(p, ex.X, env)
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
		a, okA := l.evalStaticScalarEnv(p, ex.X, env)
		b, okB := l.evalStaticScalarEnv(p, ex.Y, env)
		if !okA || !okB {
			return 0, false
		}
		t := l.goTypeToIR(p.TypesInfo.TypeOf(ex))
		switch ex.Op {
		case token.ADD:
			return truncateToType(a+b, t), true
		case token.SUB:
			return truncateToType(a-b, t), true
		case token.MUL:
			return truncateToType(a*b, t), true
		case token.QUO:
			if b == 0 {
				return 0, false
			}
			return truncateToType(a/b, t), true
		case token.REM:
			if b == 0 {
				return 0, false
			}
			return truncateToType(a%b, t), true
		case token.AND:
			return truncateToType(a&b, t), true
		case token.OR:
			return truncateToType(a|b, t), true
		case token.XOR:
			return truncateToType(a^b, t), true
		case token.AND_NOT:
			return truncateToType(a&^b, t), true
		case token.SHL:
			if b < 0 {
				return 0, false
			}
			return truncateToType(a<<uint(b), t), true
		case token.SHR:
			if b < 0 {
				return 0, false
			}
			return truncateToType(a>>uint(b), t), true
		case token.LSS:
			if a < b {
				return 1, true
			}
			return 0, true
		case token.LEQ:
			if a <= b {
				return 1, true
			}
			return 0, true
		case token.GTR:
			if a > b {
				return 1, true
			}
			return 0, true
		case token.GEQ:
			if a >= b {
				return 1, true
			}
			return 0, true
		case token.EQL:
			if a == b {
				return 1, true
			}
			return 0, true
		case token.NEQ:
			if a != b {
				return 1, true
			}
			return 0, true
		}
	}
	return 0, false
}

type stagedGlobalWrite struct {
	g      *Global
	offset uint32
	irType *Type
	val    int64
}

func (fb *funcBuilder) lowerMapIncDec(idx *ast.IndexExpr, mt *types.Map, tok token.Token) error {
	entry := fb.l.getMapHelperEntry(mt.Key(), mt.Elem())
	getFn := fb.l.ensureMapGetFunc(entry)
	setFn := fb.l.ensureMapSetFunc(entry)

	mVal, err := fb.lowerExpr(idx.X)
	if err != nil {
		return err
	}
	kVal, err := fb.lowerMapArgVal(idx.Index, entry.keyType)
	if err != nil {
		return err
	}

	tupT := TupleType([]*Type{entry.valType, BoolType})
	gCall := fb.cur.NewValue(OpCall, tupT, mVal, kVal)
	gCall.AuxSymbol = getFn.Name
	curVal := fb.cur.NewValue(OpSelect, entry.valType, gCall)
	curVal.AuxInt = 0

	one := fb.cur.ConstInt(entry.valType, 1)
	op := OpAdd
	if tok == token.DEC {
		op = OpSub
	}
	nextVal := fb.cur.NewValue(op, entry.valType, curVal, one)
	sCall := fb.cur.NewValue(OpCall, VoidType, mVal, kVal, nextVal)
	sCall.AuxSymbol = setFn.Name
	return nil
}

func (fb *funcBuilder) lowerMapCompoundAssign(idx *ast.IndexExpr, mt *types.Map, tok token.Token, rhsExpr ast.Expr) error {
	entry := fb.l.getMapHelperEntry(mt.Key(), mt.Elem())
	getFn := fb.l.ensureMapGetFunc(entry)
	setFn := fb.l.ensureMapSetFunc(entry)

	mVal, err := fb.lowerExpr(idx.X)
	if err != nil {
		return err
	}
	kVal, err := fb.lowerMapArgVal(idx.Index, entry.keyType)
	if err != nil {
		return err
	}
	rhsVal, err := fb.lowerExpr(rhsExpr)
	if err != nil {
		return err
	}

	tupT := TupleType([]*Type{entry.valType, BoolType})
	gCall := fb.cur.NewValue(OpCall, tupT, mVal, kVal)
	gCall.AuxSymbol = getFn.Name
	lhsVal := fb.cur.NewValue(OpSelect, entry.valType, gCall)
	lhsVal.AuxInt = 0

	op, err := compoundAssignOp(tok, entry.valType.IsSigned())
	if err != nil {
		return err
	}
	var res *Value
	if tok == token.AND_NOT_ASSIGN {
		inv := fb.cur.NewValue(OpNot, entry.valType, fb.convertIfNeeded(rhsVal, entry.valType))
		res = fb.cur.NewValue(OpAnd, entry.valType, lhsVal, inv)
	} else {
		if op == OpShl || op == OpShr || op == OpSar {
			rhsVal = fb.convertIfNeeded(rhsVal, U32Type)
		} else {
			rhsVal = fb.convertIfNeeded(rhsVal, entry.valType)
		}
		res = fb.cur.NewValue(op, entry.valType, lhsVal, rhsVal)
	}
	sCall := fb.cur.NewValue(OpCall, VoidType, mVal, kVal, res)
	sCall.AuxSymbol = setFn.Name
	return nil
}

func (l *lowerer) foldPkgInitLoops(p *packages.Package) {
	for _, file := range p.Syntax {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || fd.Name == nil || fd.Name.Name != "init" || fd.Body == nil {
				continue
			}
			for _, stmt := range fd.Body.List {
				switch stmt.(type) {
				case *ast.ForStmt, *ast.RangeStmt:
					l.tryFoldInitLoop(p, stmt)
				}
			}
		}
	}
}

func (l *lowerer) discoverFoldableInitLoops() {
	for _, p := range l.pkgs {
		if p.TypesInfo == nil {
			continue
		}
		for _, file := range p.Syntax {
			for _, decl := range file.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok || fd.Recv != nil || fd.Name == nil || fd.Name.Name != "init" || fd.Body == nil {
					continue
				}
				for _, stmt := range fd.Body.List {
					switch stmt.(type) {
					case *ast.ForStmt, *ast.RangeStmt:
						env := &irFoldEnv{
							ints:   make(map[*types.Var]int64),
							floats: make(map[*types.Var]float64),
						}
						var steps int
						if l.canFoldIRInitLoop(p, stmt, env, &steps) {
							l.foldedInitLoops[stmt] = true
						}
					}
				}
			}
		}
	}
}

func (l *lowerer) canFoldIRInitLoop(p *packages.Package, stmt ast.Stmt, env *irFoldEnv, steps *int) bool {
	switch st := stmt.(type) {
	case *ast.BlockStmt:
		for _, s := range st.List {
			if !l.canFoldIRInitStmt(p, s, env, steps) {
				return false
			}
		}
		return true
	case *ast.ForStmt:
		loopVar, vals, ok := l.extractIRForLoopValues(p, st, env)
		if !ok {
			return false
		}
		for _, val := range vals {
			*steps++
			if *steps > maxIRInitLoopIters {
				return false
			}
			iterEnv := env.clone()
			if loopVar != nil {
				iterEnv.ints[loopVar] = val
			}
			if !l.canFoldIRInitLoop(p, st.Body, iterEnv, steps) {
				return false
			}
		}
		return true
	case *ast.RangeStmt:
		loopVar, cnt, ok := l.extractIRRangeCount(p, st, env)
		if !ok {
			return false
		}
		for i := int64(0); i < cnt; i++ {
			*steps++
			if *steps > maxIRInitLoopIters {
				return false
			}
			iterEnv := env.clone()
			if loopVar != nil {
				iterEnv.ints[loopVar] = i
			}
			if !l.canFoldIRInitLoop(p, st.Body, iterEnv, steps) {
				return false
			}
		}
		return true
	}
	return false
}

func (l *lowerer) canFoldIRInitStmt(p *packages.Package, stmt ast.Stmt, env *irFoldEnv, steps *int) bool {
	switch st := stmt.(type) {
	case *ast.EmptyStmt:
		return true
	case *ast.BlockStmt:
		return l.canFoldIRInitLoop(p, st, env.clone(), steps)
	case *ast.ForStmt, *ast.RangeStmt:
		return l.canFoldIRInitLoop(p, st, env, steps)
	case *ast.IfStmt:
		if st.Init != nil && !l.canFoldIRInitStmt(p, st.Init, env, steps) {
			return false
		}
		cond, ok := l.evalStaticScalarEnv(p, st.Cond, env)
		if !ok {
			return false
		}
		if cond != 0 {
			return l.canFoldIRInitLoop(p, st.Body, env.clone(), steps)
		}
		if st.Else != nil {
			return l.canFoldIRInitStmt(p, st.Else, env.clone(), steps)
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
			if id, ok := unwrapASTParen(lhs).(*ast.Ident); ok {
				if id.Name == "_" {
					continue
				}
				v, _ := p.TypesInfo.Defs[id].(*types.Var)
				if v == nil {
					v, _ = p.TypesInfo.Uses[id].(*types.Var)
				}
				if v == nil || isPackageVar(v) {
					return false
				}
				if isIRFloatType(v.Type()) {
					fv, okF := l.evalConstFloat64(p, rhs, env)
					if !okF {
						return false
					}
					env.floats[v] = fv
					continue
				}
				iv, okI := l.evalStaticScalarEnv(p, rhs, env)
				if !okI {
					return false
				}
				env.ints[v] = iv
				continue
			}
			// Must be indexed package array LHS.
			cur := unwrapASTParen(lhs)
			hasIndex := false
			okTarget := false
			for cur != nil {
				switch ex := cur.(type) {
				case *ast.IndexExpr:
					iv, ok := l.evalStaticScalarEnv(p, ex.Index, env)
					if !ok || iv < 0 {
						return false
					}
					arr, isArr := p.TypesInfo.TypeOf(ex.X).Underlying().(*types.Array)
					if !isArr || iv >= arr.Len() {
						return false
					}
					hasIndex = true
					cur = unwrapASTParen(ex.X)
				case *ast.SelectorExpr:
					if p.TypesInfo.Selections[ex] == nil {
						if !hasIndex {
							return false
						}
						v, ok := p.TypesInfo.Uses[ex.Sel].(*types.Var)
						if !ok || !isPackageVar(v) {
							return false
						}
						okTarget = true
						cur = nil
					} else {
						cur = unwrapASTParen(ex.X)
					}
				case *ast.Ident:
					if !hasIndex {
						return false
					}
					v, ok := p.TypesInfo.Uses[ex].(*types.Var)
					if !ok || !isPackageVar(v) {
						return false
					}
					okTarget = true
					cur = nil
				default:
					return false
				}
			}
			if !okTarget {
				return false
			}
			rhsT := p.TypesInfo.TypeOf(lhs)
			irT := l.goTypeToIR(rhsT)
			if irT.IsScalar() && irT.Kind != TypePtr && irT.Kind != TypeFunc && !types.Identical(rhsT, l.errorType) {
				if _, ok := l.evalStaticScalarEnv(p, rhs, env); !ok {
					return false
				}
			} else {
				var dummy []stagedGlobalWrite
				if !l.stageFoldedRHS(p, nil, 0, rhsT, irT, rhs, env, &dummy) {
					return false
				}
			}
		}
		return true
	}
	return false
}

func (l *lowerer) isFullyFoldedInitFunc(fd *ast.FuncDecl) bool {
	if fd == nil || fd.Body == nil {
		return false
	}
	for _, stmt := range fd.Body.List {
		if !l.foldedInitLoops[stmt] {
			return false
		}
	}
	return true
}

func (l *lowerer) tryFoldInitLoop(p *packages.Package, stmt ast.Stmt) bool {
	env := &irFoldEnv{
		ints:   make(map[*types.Var]int64),
		floats: make(map[*types.Var]float64),
	}
	var writes []stagedGlobalWrite
	var steps int
	if !l.execIRInitLoop(p, stmt, env, &steps, &writes) {
		return false
	}
	for _, w := range writes {
		if w.g.InitData == nil {
			w.g.InitData = make([]byte, w.g.Type.Size)
		}
		l.writeScalarConst(w.g.InitData, w.offset, w.irType, w.val)
	}
	l.foldedInitLoops[stmt] = true
	return true
}

func (l *lowerer) execIRInitLoop(p *packages.Package, stmt ast.Stmt, env *irFoldEnv, steps *int, writes *[]stagedGlobalWrite) bool {
	switch st := stmt.(type) {
	case *ast.BlockStmt:
		for _, s := range st.List {
			if !l.execIRInitStmt(p, s, env, steps, writes) {
				return false
			}
		}
		return true
	case *ast.ForStmt:
		loopVar, vals, ok := l.extractIRForLoopValues(p, st, env)
		if !ok {
			return false
		}
		for _, val := range vals {
			*steps++
			if *steps > maxIRInitLoopIters {
				return false
			}
			iterEnv := env.clone()
			if loopVar != nil {
				iterEnv.ints[loopVar] = val
			}
			if !l.execIRInitLoop(p, st.Body, iterEnv, steps, writes) {
				return false
			}
		}
		return true
	case *ast.RangeStmt:
		loopVar, cnt, ok := l.extractIRRangeCount(p, st, env)
		if !ok {
			return false
		}
		for i := int64(0); i < cnt; i++ {
			*steps++
			if *steps > maxIRInitLoopIters {
				return false
			}
			iterEnv := env.clone()
			if loopVar != nil {
				iterEnv.ints[loopVar] = i
			}
			if !l.execIRInitLoop(p, st.Body, iterEnv, steps, writes) {
				return false
			}
		}
		return true
	}
	return false
}

func (l *lowerer) execIRInitStmt(p *packages.Package, stmt ast.Stmt, env *irFoldEnv, steps *int, writes *[]stagedGlobalWrite) bool {
	switch st := stmt.(type) {
	case *ast.EmptyStmt:
		return true
	case *ast.BlockStmt:
		return l.execIRInitLoop(p, st, env.clone(), steps, writes)
	case *ast.ForStmt, *ast.RangeStmt:
		return l.execIRInitLoop(p, st, env, steps, writes)
	case *ast.IfStmt:
		if st.Init != nil {
			if !l.execIRInitStmt(p, st.Init, env, steps, writes) {
				return false
			}
		}
		cond, ok := l.evalStaticScalarEnv(p, st.Cond, env)
		if !ok {
			return false
		}
		if cond != 0 {
			return l.execIRInitLoop(p, st.Body, env.clone(), steps, writes)
		}
		if st.Else != nil {
			return l.execIRInitStmt(p, st.Else, env.clone(), steps, writes)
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
			if id, ok := unwrapASTParen(lhs).(*ast.Ident); ok {
				if id.Name == "_" {
					continue
				}
				v, _ := p.TypesInfo.Defs[id].(*types.Var)
				if v == nil {
					v, _ = p.TypesInfo.Uses[id].(*types.Var)
				}
				if v == nil || isPackageVar(v) {
					return false
				}
				if isIRFloatType(v.Type()) {
					fv, okF := l.evalConstFloat64(p, rhs, env)
					if !okF {
						return false
					}
					env.floats[v] = fv
					continue
				}
				iv, okI := l.evalStaticScalarEnv(p, rhs, env)
				if !okI {
					return false
				}
				env.ints[v] = iv
				continue
			}

			g, off, targetGoT, targetIR, okLHS := l.evalFoldableIRGlobalLHS(p, lhs, env)
			if !okLHS {
				return false
			}
			if !l.stageFoldedRHS(p, g, off, targetGoT, targetIR, rhs, env, writes) {
				return false
			}
		}
		return true
	}
	return false
}

func (l *lowerer) evalFoldableIRGlobalLHS(p *packages.Package, lhs ast.Expr, env *irFoldEnv) (*Global, uint32, types.Type, *Type, bool) {
	// Resolve base global and constant byte offset through IndexExpr / SelectorExpr chain.
	type step struct {
		isIndex bool
		idxVal  int64
		selIdx  []int
		xType   types.Type
	}
	var chain []step
	cur := unwrapASTParen(lhs)
	var baseVar *types.Var
	hasIndex := false

	for cur != nil {
		switch ex := cur.(type) {
		case *ast.IndexExpr:
			iv, ok := l.evalStaticScalarEnv(p, ex.Index, env)
			if !ok || iv < 0 {
				return nil, 0, nil, nil, false
			}
			xT := p.TypesInfo.TypeOf(ex.X)
			arr, isArr := xT.Underlying().(*types.Array)
			if !isArr || iv >= arr.Len() {
				return nil, 0, nil, nil, false
			}
			chain = append(chain, step{isIndex: true, idxVal: iv, xType: xT})
			hasIndex = true
			cur = unwrapASTParen(ex.X)
		case *ast.SelectorExpr:
			sel := p.TypesInfo.Selections[ex]
			if sel == nil {
				if !hasIndex {
					return nil, 0, nil, nil, false
				}
				v, ok := p.TypesInfo.Uses[ex.Sel].(*types.Var)
				if !ok || !isPackageVar(v) {
					return nil, 0, nil, nil, false
				}
				baseVar = v
				cur = nil
				break
			}
			chain = append(chain, step{isIndex: false, selIdx: sel.Index(), xType: p.TypesInfo.TypeOf(ex.X)})
			cur = unwrapASTParen(ex.X)
		case *ast.Ident:
			if !hasIndex {
				return nil, 0, nil, nil, false
			}
			v, ok := p.TypesInfo.Uses[ex].(*types.Var)
			if !ok || !isPackageVar(v) {
				return nil, 0, nil, nil, false
			}
			baseVar = v
			cur = nil
		default:
			return nil, 0, nil, nil, false
		}
	}
	if baseVar == nil {
		return nil, 0, nil, nil, false
	}
	g, ok := l.globals[baseVar]
	if !ok {
		return nil, 0, nil, nil, false
	}

	var off uint32
	curIR := g.Type
	for i := len(chain) - 1; i >= 0; i-- {
		st := chain[i]
		if st.isIndex {
			if curIR.Kind != TypeArray {
				return nil, 0, nil, nil, false
			}
			stride := AlignUp(curIR.Elem.Size, curIR.Elem.Align)
			off += uint32(st.idxVal) * stride
			curIR = curIR.Elem
		} else {
			for _, fIdx := range st.selIdx {
				if curIR.Kind != TypeStruct || fIdx >= len(curIR.Fields) {
					return nil, 0, nil, nil, false
				}
				off += curIR.Fields[fIdx].Offset
				curIR = curIR.Fields[fIdx].Type
			}
		}
	}
	return g, off, p.TypesInfo.TypeOf(lhs), curIR, true
}

func (l *lowerer) stageFoldedRHS(p *packages.Package, g *Global, off uint32, goT types.Type, irT *Type, rhs ast.Expr, env *irFoldEnv, writes *[]stagedGlobalWrite) bool {
	rhs = unwrapASTParen(rhs)
	if irT.IsScalar() && irT.Kind != TypePtr && irT.Kind != TypeFunc && !types.Identical(goT, l.errorType) {
		val, ok := l.evalStaticScalarEnv(p, rhs, env)
		if !ok {
			return false
		}
		*writes = append(*writes, stagedGlobalWrite{g: g, offset: off, irType: irT, val: val})
		return true
	}
	if cl, ok := rhs.(*ast.CompositeLit); ok {
		switch irT.Kind {
		case TypeStruct:
			stGo, ok := goT.Underlying().(*types.Struct)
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
					for fi, f := range irT.Fields {
						if f.Name == keyID.Name {
							idx = fi
							break
						}
					}
					if idx < 0 {
						return false
					}
					if !l.stageFoldedRHS(p, g, off+irT.Fields[idx].Offset, stGo.Field(idx).Type(), irT.Fields[idx].Type, kv.Value, env, writes) {
						return false
					}
				} else if i < len(irT.Fields) {
					if !l.stageFoldedRHS(p, g, off+irT.Fields[i].Offset, stGo.Field(i).Type(), irT.Fields[i].Type, elt, env, writes) {
						return false
					}
				}
			}
			return true
		case TypeArray:
			arrGo, ok := goT.Underlying().(*types.Array)
			if !ok {
				return false
			}
			stride := AlignUp(irT.Elem.Size, irT.Elem.Align)
			nextIdx := uint32(0)
			for _, elt := range cl.Elts {
				valExpr := elt
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					iv, okI := l.evalStaticScalarEnv(p, kv.Key, env)
					if !okI || iv < 0 || uint32(iv) >= irT.Len {
						return false
					}
					nextIdx = uint32(iv)
					valExpr = kv.Value
				}
				if nextIdx >= irT.Len {
					return false
				}
				if !l.stageFoldedRHS(p, g, off+nextIdx*stride, arrGo.Elem(), irT.Elem, valExpr, env, writes) {
					return false
				}
				nextIdx++
			}
			return true
		}
	}
	return false
}

func (l *lowerer) extractIRForLoopValues(p *packages.Package, st *ast.ForStmt, env *irFoldEnv) (*types.Var, []int64, bool) {
	if st.Init == nil || st.Cond == nil || st.Post == nil {
		return nil, nil, false
	}
	as, ok := st.Init.(*ast.AssignStmt)
	if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return nil, nil, false
	}
	id, ok := unwrapASTParen(as.Lhs[0]).(*ast.Ident)
	if !ok {
		return nil, nil, false
	}
	v, _ := p.TypesInfo.Defs[id].(*types.Var)
	if v == nil {
		v, _ = p.TypesInfo.Uses[id].(*types.Var)
	}
	if v == nil || isPackageVar(v) {
		return nil, nil, false
	}
	startVal, ok := l.evalStaticScalarEnv(p, as.Rhs[0], env)
	if !ok {
		return nil, nil, false
	}

	var step int64
	switch post := st.Post.(type) {
	case *ast.IncDecStmt:
		pid, ok := unwrapASTParen(post.X).(*ast.Ident)
		if !ok || p.TypesInfo.Uses[pid] != v {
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
		pid, ok := unwrapASTParen(post.Lhs[0]).(*ast.Ident)
		if !ok || p.TypesInfo.Uses[pid] != v {
			return nil, nil, false
		}
		delta, okD := l.evalStaticScalarEnv(p, post.Rhs[0], env)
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
	for len(vals) <= maxIRInitLoopIters {
		testEnv := env.clone()
		testEnv.ints[v] = cur
		cond, okC := l.evalStaticScalarEnv(p, st.Cond, testEnv)
		if !okC {
			return nil, nil, false
		}
		if cond == 0 {
			break
		}
		vals = append(vals, cur)
		cur += step
	}
	if len(vals) > maxIRInitLoopIters {
		return nil, nil, false
	}
	return v, vals, true
}

func (l *lowerer) extractIRRangeCount(p *packages.Package, st *ast.RangeStmt, env *irFoldEnv) (*types.Var, int64, bool) {
	if st.Value != nil && !isBlankIdent(st.Value) {
		return nil, 0, false
	}
	var loopVar *types.Var
	if st.Key != nil && !isBlankIdent(st.Key) {
		id, ok := unwrapASTParen(st.Key).(*ast.Ident)
		if !ok {
			return nil, 0, false
		}
		if st.Tok == token.DEFINE {
			loopVar, _ = p.TypesInfo.Defs[id].(*types.Var)
		} else {
			loopVar, _ = p.TypesInfo.Uses[id].(*types.Var)
		}
		if loopVar == nil || isPackageVar(loopVar) {
			return nil, 0, false
		}
	}
	xType := p.TypesInfo.TypeOf(st.X)
	if xType == nil {
		return nil, 0, false
	}
	switch u := xType.Underlying().(type) {
	case *types.Array:
		if u.Len() < 0 || u.Len() > maxIRInitLoopIters {
			return nil, 0, false
		}
		return loopVar, u.Len(), true
	case *types.Basic:
		if n, ok := l.evalStaticScalarEnv(p, st.X, env); ok && n >= 0 && n <= maxIRInitLoopIters {
			return loopVar, n, true
		}
	}
	return nil, 0, false
}
