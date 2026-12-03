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

import "math/bits"

func foldConstants(fn *Func) bool {
	changed := false
	repl := make(map[*Value]*Value)

	for _, b := range fn.Blocks {
		out := make([]*Value, 0, len(b.Instrs))
		for _, v := range b.Instrs {
			if (v.Op == OpMemCopy || v.Op == OpMemZero) && v.AuxInt == 0 {
				changed = true
				continue
			}

			if v.Op == OpBoundsCheck && v.Args[0].Op == OpConstInt && v.Args[1].Op == OpConstInt {
				if uint64(uint32(v.Args[0].AuxInt)) < uint64(uint32(v.Args[1].AuxInt)) {
					changed = true
					continue
				}
			}

			if folded, extra, ok := tryFoldValue(fn, b, v); ok {
				if extra != nil {
					out = append(out, extra)
				}
				if folded != v {
					repl[v] = folded
					changed = true
					continue
				}
				changed = true
			}
			out = append(out, v)
		}
		b.Instrs = out

		if b.Term.Kind == TermIf && b.Term.Cond != nil && b.Term.Cond.Op == OpConstInt {
			if b.Term.Cond.AuxInt != 0 {
				b.Term = Terminator{Kind: TermJump, Target: b.Term.Then, Args: b.Term.ThenArgs}
			} else {
				b.Term = Terminator{Kind: TermJump, Target: b.Term.Else, Args: b.Term.ElseArgs}
			}
			changed = true
		} else if b.Term.Kind == TermSwitch && b.Term.Tag != nil && b.Term.Tag.Op == OpConstInt {
			tagVal := signExtend(b.Term.Tag.AuxInt, b.Term.Tag.Type)
			target := b.Term.Default
			targetArgs := b.Term.DefaultArgs
			for _, c := range b.Term.Cases {
				if signExtend(c.Value, b.Term.Tag.Type) == tagVal {
					target = c.Target
					targetArgs = c.Args
					break
				}
			}
			if target != nil {
				b.Term = Terminator{Kind: TermJump, Target: target, Args: targetArgs}
				changed = true
			}
		}
	}

	if len(repl) > 0 {
		replaceAllUses(fn, repl)
	}
	return changed
}

func hasZeroSignBit(v *Value, widthBytes uint32, depth int) bool {
	if v == nil || depth > 8 || v.Type == nil {
		return false
	}
	if !v.Type.IsSigned() && v.Type.Size < widthBytes {
		return true
	}
	switch v.Op {
	case OpConstInt:
		if widthBytes == 0 || widthBytes > 4 {
			return false
		}
		signBit := uint64(1) << (widthBytes*8 - 1)
		return (uint64(v.AuxInt) & signBit) == 0
	case OpCopy:
		return hasZeroSignBit(v.Args[0], widthBytes, depth+1)
	case OpConvert:
		src := v.Args[0]
		if src == nil || src.Type == nil {
			return false
		}
		if !src.Type.IsSigned() && src.Type.Size < widthBytes {
			return true
		}
		if src.Type.IsSigned() && src.Type.Size <= widthBytes {
			return hasZeroSignBit(src, src.Type.Size, depth+1)
		}
		return false
	case OpAnd:
		return hasZeroSignBit(v.Args[0], widthBytes, depth+1) || hasZeroSignBit(v.Args[1], widthBytes, depth+1)
	case OpShr:
		if v.Args[1].Op == OpConstInt && v.Args[1].AuxInt > 0 {
			return true
		}
		return hasZeroSignBit(v.Args[0], widthBytes, depth+1)
	case OpSar:
		return hasZeroSignBit(v.Args[0], widthBytes, depth+1)
	case OpDiv, OpMod:
		if v.Type.Size == widthBytes && hasZeroSignBit(v.Args[0], widthBytes, depth+1) && hasZeroSignBit(v.Args[1], widthBytes, depth+1) {
			return true
		}
	}
	return false
}

func tryFoldValue(fn *Func, b *BasicBlock, v *Value) (*Value, *Value, bool) {
	newConst := func(t *Type, val int64) *Value {
		fn.NextValID++
		return &Value{
			ID:     fn.NextValID,
			Op:     OpConstInt,
			Type:   t,
			AuxInt: val,
			Block:  b,
		}
	}

	switch v.Op {
	case OpNeg:
		if v.Args[0].Op == OpConstInt {
			v.Op = OpConstInt
			v.AuxInt = truncateToType(-v.Args[0].AuxInt, v.Type)
			v.Args = nil
			return v, nil, true
		}
		if v.Args[0].Op == OpNeg && typesEqual(v.Args[0].Args[0].Type, v.Type) {
			return v.Args[0].Args[0], nil, true
		}
	case OpNot:
		if v.Args[0].Op == OpConstInt {
			v.Op = OpConstInt
			v.AuxInt = truncateToType(^v.Args[0].AuxInt, v.Type)
			v.Args = nil
			return v, nil, true
		}
		if v.Args[0].Op == OpNot && typesEqual(v.Args[0].Args[0].Type, v.Type) {
			return v.Args[0].Args[0], nil, true
		}
	case OpBoolNot:
		if v.Args[0].Op == OpConstInt {
			v.Op = OpConstInt
			if v.Args[0].AuxInt == 0 {
				v.AuxInt = 1
			} else {
				v.AuxInt = 0
			}
			v.Args = nil
			return v, nil, true
		}
		if v.Args[0].Op == OpBoolNot && v.Args[0].Args[0].Type != nil && v.Args[0].Args[0].Type.Kind == TypeBool {
			return v.Args[0].Args[0], nil, true
		}
	case OpConvert:
		if v.Args[0].Op == OpConstInt && v.Type.IsScalar() {
			v.Op = OpConstInt
			v.AuxInt = truncateToType(v.Args[0].AuxInt, v.Type)
			v.Args = nil
			return v, nil, true
		}
		if v.Args[0].Type != nil && v.Type != nil && v.Args[0].Type.Kind == v.Type.Kind {
			if v.Type.Kind != TypePtr || typesEqual(v.Args[0].Type, v.Type) {
				return v.Args[0], nil, true
			}
		}
		if inner := v.Args[0]; inner.Op == OpConvert && inner.Type != nil && inner.Args[0].Type != nil && v.Type != nil {
			orig := inner.Args[0]
			if inner.Type.Size >= v.Type.Size || (inner.Type.Size >= orig.Type.Size && inner.Type.IsSigned() == orig.Type.IsSigned()) {
				if orig.Type.Kind == v.Type.Kind && (v.Type.Kind != TypePtr || typesEqual(orig.Type, v.Type)) {
					return orig, nil, true
				}
				v.Args[0] = orig
				return v, nil, true
			}
		}
	case OpFieldPtr:
		if v.AuxInt == 0 && typesEqual(v.Args[0].Type, v.Type) {
			return v.Args[0], nil, true
		}
		if inner := v.Args[0]; inner.Op == OpFieldPtr {
			v.Args[0] = inner.Args[0]
			v.AuxInt += inner.AuxInt
			return v, nil, true
		}
	case OpPtrAdd:
		if v.Args[1].Op == OpConstInt && v.Args[1].AuxInt == 0 {
			return v.Args[0], nil, true
		}
		if inner := v.Args[0]; inner.Op == OpPtrAdd && inner.Args[1].Op == OpConstInt && v.Args[1].Op == OpConstInt {
			sumOff := int64(int32(inner.Args[1].AuxInt) + int32(v.Args[1].AuxInt))
			offConst := newConst(I32Type, sumOff)
			v.Args = []*Value{inner.Args[0], offConst}
			return v, offConst, true
		}
	case OpIndexPtr:
		if v.Args[1].Op == OpConstInt {
			off := v.Args[1].AuxInt * v.AuxInt
			if off == 0 && typesEqual(v.Args[0].Type, v.Type) {
				return v.Args[0], nil, true
			}
			v.Op = OpPtrAdd
			v.AuxInt = 0
			offConst := newConst(I32Type, off)
			v.Args = []*Value{v.Args[0], offConst}
			return v, offConst, true
		}
	case OpCmp:
		if v.Args[0].Op == OpConstInt && v.Args[1].Op == OpConstInt {
			res := evalConstCmp(v.AuxCond, v.Args[0].AuxInt, v.Args[1].AuxInt, v.Args[0].Type)
			v.Op = OpConstInt
			if res {
				v.AuxInt = 1
			} else {
				v.AuxInt = 0
			}
			v.Args = nil
			return v, nil, true
		}
		if v.Args[0] == v.Args[1] {
			var res bool
			switch v.AuxCond {
			case CondEQ, CondLE, CondGE, CondULE, CondUGE:
				res = true
			case CondNE, CondLT, CondGT, CondULT, CondUGT:
				res = false
			default:
				return nil, nil, false
			}
			v.Op = OpConstInt
			if res {
				v.AuxInt = 1
			} else {
				v.AuxInt = 0
			}
			v.Args = nil
			return v, nil, true
		}
	case OpAdd, OpSub, OpMul, OpDiv, OpMod, OpAnd, OpOr, OpXor, OpShl, OpShr, OpSar:
		a, rhs := v.Args[0], v.Args[1]
		if a.Op == OpConstInt && rhs.Op == OpConstInt {
			if res, ok := evalConstBinary(v.Op, a.AuxInt, rhs.AuxInt, v.Type); ok {
				v.Op = OpConstInt
				v.AuxInt = res
				v.Args = nil
				return v, nil, true
			}
		}

		// Canonicalize commutative binary ops with constant on RHS.
		switch v.Op {
		case OpAdd, OpMul, OpAnd, OpOr, OpXor:
			if a.Op == OpConstInt && rhs.Op != OpConstInt {
				v.Args[0], v.Args[1] = rhs, a
				return v, nil, true
			}
		}

		mask := typeMask(v.Type)
		bitWidth := int64(v.Type.Size) * 8

		switch v.Op {
		case OpAdd:
			if rhs.Op == OpConstInt && (uint64(rhs.AuxInt)&mask) == 0 {
				return a, nil, true
			}
			if a.Op == OpAdd && a.Args[1].Op == OpConstInt && rhs.Op == OpConstInt {
				c := truncateToType(a.Args[1].AuxInt+rhs.AuxInt, v.Type)
				cc := newConst(v.Type, c)
				v.Args = []*Value{a.Args[0], cc}
				return v, cc, true
			}
			if a.Op == OpSub && a.Args[1].Op == OpConstInt && rhs.Op == OpConstInt {
				c := truncateToType(rhs.AuxInt-a.Args[1].AuxInt, v.Type)
				cc := newConst(v.Type, c)
				v.Args = []*Value{a.Args[0], cc}
				return v, cc, true
			}
		case OpSub:
			if rhs.Op == OpConstInt && (uint64(rhs.AuxInt)&mask) == 0 {
				return a, nil, true
			}
			if a == rhs {
				v.Op = OpConstInt
				v.AuxInt = 0
				v.Args = nil
				return v, nil, true
			}
			if a.Op == OpConstInt && (uint64(a.AuxInt)&mask) == 0 {
				v.Op = OpNeg
				v.Args = []*Value{rhs}
				return v, nil, true
			}
			if a.Op == OpSub && a.Args[1].Op == OpConstInt && rhs.Op == OpConstInt {
				c := truncateToType(a.Args[1].AuxInt+rhs.AuxInt, v.Type)
				cc := newConst(v.Type, c)
				v.Args = []*Value{a.Args[0], cc}
				return v, cc, true
			}
			if a.Op == OpAdd && a.Args[1].Op == OpConstInt && rhs.Op == OpConstInt {
				c := truncateToType(a.Args[1].AuxInt-rhs.AuxInt, v.Type)
				cc := newConst(v.Type, c)
				v.Op = OpAdd
				v.Args = []*Value{a.Args[0], cc}
				return v, cc, true
			}
		case OpMul:
			if rhs.Op == OpConstInt {
				u := uint64(rhs.AuxInt) & mask
				if u == 0 {
					v.Op = OpConstInt
					v.AuxInt = 0
					v.Args = nil
					return v, nil, true
				}
				if u == 1 {
					return a, nil, true
				}
				if u == mask {
					v.Op = OpNeg
					v.Args = []*Value{a}
					return v, nil, true
				}
				// Power-of-2 strength reduction: x * 2^k -> x << k.
				if u > 1 && (u&(u-1)) == 0 {
					k := int64(bits.TrailingZeros64(u))
					if k < bitWidth {
						cnt := newConst(U32Type, k)
						v.Op = OpShl
						v.Args = []*Value{a, cnt}
						return v, cnt, true
					}
				}
			}
		case OpDiv:
			if rhs.Op == OpConstInt {
				if v.Type.IsSigned() {
					sb := signExtend(rhs.AuxInt, v.Type)
					if sb == 1 {
						return a, nil, true
					}
					if sb > 1 && (uint64(sb)&(uint64(sb)-1)) == 0 && hasZeroSignBit(a, v.Type.Size, 0) {
						k := int64(bits.TrailingZeros64(uint64(sb)))
						cnt := newConst(U32Type, k)
						v.Op = OpShr
						v.Args = []*Value{a, cnt}
						return v, cnt, true
					}
				} else {
					u := uint64(rhs.AuxInt) & mask
					if u == 1 {
						return a, nil, true
					}
					if u > 1 && (u&(u-1)) == 0 {
						k := int64(bits.TrailingZeros64(u))
						cnt := newConst(U32Type, k)
						v.Op = OpShr
						v.Args = []*Value{a, cnt}
						return v, cnt, true
					}
				}
			}
		case OpMod:
			if rhs.Op == OpConstInt {
				if v.Type.IsSigned() {
					sb := signExtend(rhs.AuxInt, v.Type)
					if sb == 1 {
						v.Op = OpConstInt
						v.AuxInt = 0
						v.Args = nil
						return v, nil, true
					}
					if sb > 1 && (uint64(sb)&(uint64(sb)-1)) == 0 && hasZeroSignBit(a, v.Type.Size, 0) {
						m := newConst(v.Type, truncateToType(sb-1, v.Type))
						v.Op = OpAnd
						v.Args = []*Value{a, m}
						return v, m, true
					}
				} else {
					u := uint64(rhs.AuxInt) & mask
					if u == 1 {
						v.Op = OpConstInt
						v.AuxInt = 0
						v.Args = nil
						return v, nil, true
					}
					if u > 1 && (u&(u-1)) == 0 {
						m := newConst(v.Type, truncateToType(int64(u-1), v.Type))
						v.Op = OpAnd
						v.Args = []*Value{a, m}
						return v, m, true
					}
				}
			}
		case OpAnd:
			if a == rhs {
				return a, nil, true
			}
			if rhs.Op == OpConstInt {
				u := uint64(rhs.AuxInt) & mask
				if u == 0 {
					v.Op = OpConstInt
					v.AuxInt = 0
					v.Args = nil
					return v, nil, true
				}
				if u == mask {
					return a, nil, true
				}
				if a.Op == OpAnd && a.Args[1].Op == OpConstInt {
					c := truncateToType(int64((uint64(a.Args[1].AuxInt)&mask)&u), v.Type)
					cc := newConst(v.Type, c)
					v.Args = []*Value{a.Args[0], cc}
					return v, cc, true
				}
			}
		case OpOr:
			if a == rhs {
				return a, nil, true
			}
			if rhs.Op == OpConstInt {
				u := uint64(rhs.AuxInt) & mask
				if u == 0 {
					return a, nil, true
				}
				if u == mask {
					v.Op = OpConstInt
					v.AuxInt = truncateToType(int64(mask), v.Type)
					v.Args = nil
					return v, nil, true
				}
				if a.Op == OpOr && a.Args[1].Op == OpConstInt {
					c := truncateToType(int64((uint64(a.Args[1].AuxInt)&mask)|u), v.Type)
					cc := newConst(v.Type, c)
					v.Args = []*Value{a.Args[0], cc}
					return v, cc, true
				}
			}
		case OpXor:
			if a == rhs {
				v.Op = OpConstInt
				v.AuxInt = 0
				v.Args = nil
				return v, nil, true
			}
			if rhs.Op == OpConstInt {
				u := uint64(rhs.AuxInt) & mask
				if u == 0 {
					return a, nil, true
				}
				if a.Op == OpXor && a.Args[1].Op == OpConstInt {
					c := truncateToType(int64((uint64(a.Args[1].AuxInt)&mask)^u), v.Type)
					cc := newConst(v.Type, c)
					v.Args = []*Value{a.Args[0], cc}
					return v, cc, true
				}
			}
		case OpShl, OpShr, OpSar:
			if rhs.Op == OpConstInt && rhs.AuxInt == 0 {
				return a, nil, true
			}
			if a.Op == OpConstInt && (uint64(a.AuxInt)&mask) == 0 {
				v.Op = OpConstInt
				v.AuxInt = 0
				v.Args = nil
				return v, nil, true
			}
			if a.Op == v.Op && a.Args[1].Op == OpConstInt && rhs.Op == OpConstInt {
				c1, c2 := a.Args[1].AuxInt, rhs.AuxInt
				if c1 >= 0 && c2 >= 0 && c1+c2 < bitWidth {
					cc := newConst(U32Type, c1+c2)
					v.Args = []*Value{a.Args[0], cc}
					return v, cc, true
				}
			}
		}
	}
	return nil, nil, false
}

func evalConstBinary(op OpKind, a, b int64, t *Type) (int64, bool) {
	if t == nil {
		return 0, false
	}
	mask := typeMask(t)
	ua := uint64(a) & mask
	ub := uint64(b) & mask
	sa := signExtend(a, t)
	sb := signExtend(b, t)

	switch op {
	case OpAdd:
		return truncateToType(a+b, t), true
	case OpSub:
		return truncateToType(a-b, t), true
	case OpMul:
		return truncateToType(a*b, t), true
	case OpDiv:
		if t.IsSigned() {
			if sb == 0 || (sb == -1 && sa == minSigned(t)) {
				return 0, false
			}
			return truncateToType(sa/sb, t), true
		}
		if ub == 0 {
			return 0, false
		}
		return truncateToType(int64(ua/ub), t), true
	case OpMod:
		if t.IsSigned() {
			if sb == 0 || (sb == -1 && sa == minSigned(t)) {
				return 0, false
			}
			return truncateToType(sa%sb, t), true
		}
		if ub == 0 {
			return 0, false
		}
		return truncateToType(int64(ua%ub), t), true
	case OpAnd:
		return truncateToType(int64(ua&ub), t), true
	case OpOr:
		return truncateToType(int64(ua|ub), t), true
	case OpXor:
		return truncateToType(int64(ua^ub), t), true
	case OpShl:
		if b < 0 {
			return 0, false
		}
		return truncateToType(int64(ua<<uint(b)), t), true
	case OpShr:
		if b < 0 {
			return 0, false
		}
		return truncateToType(int64(ua>>uint(b)), t), true
	case OpSar:
		if b < 0 {
			return 0, false
		}
		return truncateToType(sa>>uint(b), t), true
	}
	return 0, false
}

func evalConstCmp(cond CondKind, a, b int64, t *Type) bool {
	mask := typeMask(t)
	ua := uint64(a) & mask
	ub := uint64(b) & mask
	sa := signExtend(a, t)
	sb := signExtend(b, t)
	switch cond {
	case CondEQ:
		return ua == ub
	case CondNE:
		return ua != ub
	case CondLT:
		return sa < sb
	case CondLE:
		return sa <= sb
	case CondGT:
		return sa > sb
	case CondGE:
		return sa >= sb
	case CondULT:
		return ua < ub
	case CondULE:
		return ua <= ub
	case CondUGT:
		return ua > ub
	case CondUGE:
		return ua >= ub
	default:
		return false
	}
}

func typeMask(t *Type) uint64 {
	if t == nil {
		return 0xFFFFFFFF
	}
	switch t.Size {
	case 1:
		return 0xFF
	case 2:
		return 0xFFFF
	default:
		return 0xFFFFFFFF
	}
}

func signExtend(v int64, t *Type) int64 {
	if t == nil {
		return v
	}
	switch t.Kind {
	case TypeI8:
		return int64(int8(v))
	case TypeI16:
		return int64(int16(v))
	case TypeI32:
		return int64(int32(v))
	default:
		return int64(uint64(v) & typeMask(t))
	}
}

func minSigned(t *Type) int64 {
	switch t.Kind {
	case TypeI8:
		return -128
	case TypeI16:
		return -32768
	default:
		return -2147483648
	}
}

func propagateCopies(fn *Func) bool {
	repl := make(map[*Value]*Value)
	for _, b := range fn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpCopy && len(v.Args) == 1 {
				repl[v] = v.Args[0]
			}
		}
	}
	if len(repl) == 0 {
		return false
	}
	replaceAllUses(fn, repl)
	return true
}

type boundsPair struct {
	idx   *Value
	bound *Value
}

func eliminateBoundsChecks(fn *Func) bool {
	changed := false
	for _, b := range fn.Blocks {
		checkedPairs := make(map[boundsPair]bool)
		minConstBound := make(map[*Value]uint64)
		out := make([]*Value, 0, len(b.Instrs))
		for _, v := range b.Instrs {
			if v.Op != OpBoundsCheck || len(v.Args) != 2 {
				out = append(out, v)
				continue
			}
			idx, bound := v.Args[0], v.Args[1]
			if idx == nil || bound == nil {
				out = append(out, v)
				continue
			}

			if checkedPairs[boundsPair{idx: idx, bound: bound}] {
				changed = true
				continue
			}

			if bound.Op == OpConstInt {
				bVal := uint64(uint32(bound.AuxInt))
				if idx.Op == OpConstInt && uint64(uint32(idx.AuxInt)) < bVal {
					changed = true
					continue
				}
				if maxIdx, ok := maxU32Bound(idx, 0); ok && maxIdx < bVal {
					changed = true
					continue
				}
				if prevBound, ok := minConstBound[idx]; ok && prevBound <= bVal {
					changed = true
					continue
				}
				if prevBound, ok := minConstBound[idx]; !ok || bVal < prevBound {
					minConstBound[idx] = bVal
				}
			}

			checkedPairs[boundsPair{idx: idx, bound: bound}] = true
			out = append(out, v)
		}
		b.Instrs = out
	}
	return changed
}

func maxU32Bound(v *Value, depth int) (uint64, bool) {
	if v == nil || depth > 8 || v.Type == nil {
		return 0, false
	}
	switch v.Op {
	case OpConstInt:
		if v.Type.IsSigned() {
			sv := signExtend(v.AuxInt, v.Type)
			if sv < 0 {
				return 0, false
			}
			return uint64(sv), true
		}
		return uint64(v.AuxInt) & typeMask(v.Type), true
	case OpCopy:
		return maxU32Bound(v.Args[0], depth+1)
	case OpConvert:
		src := v.Args[0]
		if src == nil || src.Type == nil {
			return 0, false
		}
		if v.Type.IsSigned() {
			if v.Type.Size >= src.Type.Size {
				if innerMax, ok := maxU32Bound(src, depth+1); ok {
					switch v.Type.Kind {
					case TypeI32:
						if innerMax <= 0x7FFFFFFF {
							return innerMax, true
						}
					case TypeI16:
						if innerMax <= 0x7FFF {
							return innerMax, true
						}
					case TypeI8:
						if innerMax <= 0x7F {
							return innerMax, true
						}
					}
				}
			}
			return 0, false
		}
		if !src.Type.IsSigned() && v.Type.Size >= src.Type.Size {
			var typeCap uint64
			switch src.Type.Kind {
			case TypeBool:
				typeCap = 1
			case TypeU8:
				typeCap = 255
			case TypeU16:
				typeCap = 65535
			default:
				typeCap = typeMask(src.Type)
			}
			if innerMax, ok := maxU32Bound(src, depth+1); ok && innerMax < typeCap {
				return innerMax, true
			}
			return typeCap, true
		}
		if src.Type.IsSigned() && v.Type.Size >= src.Type.Size {
			return maxU32Bound(src, depth+1)
		}
		return 0, false
	case OpAnd:
		var best uint64
		hasBound := false
		for _, arg := range v.Args {
			if arg == nil || arg.Op != OpConstInt {
				continue
			}
			if v.Type.IsSigned() {
				sv := signExtend(arg.AuxInt, v.Type)
				if sv < 0 {
					continue
				}
				m := uint64(sv)
				if !hasBound || m < best {
					best = m
					hasBound = true
				}
			} else if arg.AuxInt >= 0 {
				m := uint64(arg.AuxInt) & typeMask(v.Type)
				if !hasBound || m < best {
					best = m
					hasBound = true
				}
			}
		}
		if hasBound {
			return best, true
		}
		return 0, false
	case OpShr:
		if v.Type.IsSigned() || len(v.Args) != 2 {
			return 0, false
		}
		x, shift := v.Args[0], v.Args[1]
		if x == nil || x.Type == nil || x.Type.IsSigned() || shift == nil || shift.Op != OpConstInt {
			return 0, false
		}
		if shift.AuxInt < 0 || shift.AuxInt >= int64(x.Type.Size)*8 {
			return 0, false
		}
		var xMax uint64
		switch x.Type.Kind {
		case TypeBool:
			xMax = 1
		case TypeU8:
			xMax = 255
		case TypeU16:
			xMax = 65535
		case TypeU32:
			xMax = 0xFFFFFFFF
		default:
			return 0, false
		}
		if innerMax, ok := maxU32Bound(x, depth+1); ok && innerMax < xMax {
			xMax = innerMax
		}
		return xMax >> uint(shift.AuxInt), true
	}
	return 0, false
}
