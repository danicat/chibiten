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

import "fmt"

// EvenSize rounds n up to the next even byte boundary.
func EvenSize(n uint32) uint32 {
	return (n + 1) &^ 1
}

// AlignUp rounds n up to the next multiple of align (when align > 1).
func AlignUp(n, align uint32) uint32 {
	if align <= 1 {
		return n
	}
	rem := n % align
	if rem == 0 {
		return n
	}
	return n + (align - rem)
}

// StackSlotSize returns the ABI-aligned byte size of a value passed on the stack
// or stored in a stack parameter/return slot for arch.
func StackSlotSize(arch Arch, t *Type) uint32 {
	if t == nil || t.Kind == TypeVoid {
		return 0
	}
	slotAlign := uint32(2)
	if arch == ArchSH2Master || arch == ArchSH2Slave {
		slotAlign = 4
	}
	if t.Size == 0 {
		return 0
	}
	return AlignUp(t.Size, slotAlign)
}

// LayoutType computes Size, Align, and struct Field offsets on t for arch.
func LayoutType(arch Arch, t *Type) {
	if t == nil {
		return
	}
	is68k := arch == ArchM68k || arch == ArchSub68k
	isSH2 := arch == ArchSH2Master || arch == ArchSH2Slave
	ptrAlign := uint32(2)
	if isSH2 {
		ptrAlign = 4
	}

	switch t.Kind {
	case TypeVoid:
		t.Size = 0
		t.Align = 1
	case TypeBool, TypeI8, TypeU8:
		t.Size = 1
		t.Align = 1
	case TypeI16, TypeU16:
		t.Size = 2
		t.Align = 2
	case TypeI32, TypeU32, TypePtr, TypeFunc:
		t.Size = 4
		t.Align = ptrAlign
	case TypeString:
		t.Align = ptrAlign
		t.Size = 8
		if len(t.Fields) == 2 {
			t.Fields[0].Offset = 0
			t.Fields[1].Offset = 4
		}
	case TypeSlice:
		t.Align = ptrAlign
		t.Size = 12
		if len(t.Fields) == 3 {
			t.Fields[0].Offset = 0
			t.Fields[1].Offset = 4
			t.Fields[2].Offset = 8
		}
	case TypeArray:
		LayoutType(arch, t.Elem)
		if t.Elem == nil {
			t.Size = 0
			t.Align = 1
			return
		}
		elemAlign := t.Elem.Align
		if elemAlign < 1 {
			elemAlign = 1
		}
		stride := AlignUp(t.Elem.Size, elemAlign)
		t.Align = elemAlign
		t.Size = t.Len * stride
	case TypeStruct:
		var offset uint32
		maxAlign := uint32(1)
		for i := range t.Fields {
			ft := t.Fields[i].Type
			LayoutType(arch, ft)
			fieldAlign := ft.Align
			if fieldAlign < 1 {
				fieldAlign = 1
			}
			// On 68000, enforce even 2-byte alignment on any multi-byte field
			// (16-bit, 32-bit, pointers, slices, strings, and multi-byte structs/arrays)
			// to prevent hardware Address Error exceptions.
			if is68k && ft.Size >= 2 && fieldAlign < 2 {
				fieldAlign = 2
			}
			offset = AlignUp(offset, fieldAlign)
			t.Fields[i].Offset = offset
			offset += ft.Size
			if fieldAlign > maxAlign {
				maxAlign = fieldAlign
			}
		}
		if is68k && offset >= 2 && maxAlign < 2 {
			maxAlign = 2
		}
		t.Align = maxAlign
		t.Size = AlignUp(offset, maxAlign)
	case TypeTuple:
		slotAlign := ptrAlign
		if !isSH2 {
			slotAlign = 2
		}
		var offset uint32
		for i := range t.Fields {
			ft := t.Fields[i].Type
			LayoutType(arch, ft)
			offset = AlignUp(offset, slotAlign)
			t.Fields[i].Offset = offset
			offset += AlignUp(ft.Size, slotAlign)
		}
		t.Align = slotAlign
		t.Size = offset
	}
}

// LayoutUnit applies target ABI layout to all types in unit, validates 68000
// even-alignment invariants, and estimates static call-stack usage.
func LayoutUnit(unit *CPUUnit) error {
	if unit == nil {
		return fmt.Errorf("ir: cannot lay out nil CPUUnit")
	}
	seen := make(map[*Type]bool)
	var visitType func(*Type) error
	visitType = func(t *Type) error {
		if t == nil || seen[t] {
			return nil
		}
		seen[t] = true
		if t.Elem != nil {
			if err := visitType(t.Elem); err != nil {
				return err
			}
		}
		for i := range t.Fields {
			if err := visitType(t.Fields[i].Type); err != nil {
				return err
			}
		}
		for _, p := range t.Params {
			if err := visitType(p); err != nil {
				return err
			}
		}
		for _, r := range t.Results {
			if err := visitType(r); err != nil {
				return err
			}
		}
		LayoutType(unit.Arch, t)
		if err := validateTypeAlignment(unit.Arch, t); err != nil {
			return err
		}
		return nil
	}

	for _, g := range unit.Rodata {
		if err := visitType(g.Type); err != nil {
			return fmt.Errorf("rodata %s: %w", g.Name, err)
		}
	}
	for _, g := range unit.Globals {
		if err := visitType(g.Type); err != nil {
			return fmt.Errorf("global %s: %w", g.Name, err)
		}
	}
	funcMap := make(map[string]*Func, len(unit.Funcs))
	for _, fn := range unit.Funcs {
		funcMap[fn.Name] = fn
		for _, p := range fn.Params {
			if err := visitType(p.Type); err != nil {
				return fmt.Errorf("func %s param %s: %w", fn.Name, p.Name, err)
			}
		}
		for _, r := range fn.Results {
			if err := visitType(r); err != nil {
				return fmt.Errorf("func %s result: %w", fn.Name, err)
			}
		}
		for _, l := range fn.Locals {
			if err := visitType(l.Type); err != nil {
				return fmt.Errorf("func %s local %s: %w", fn.Name, l.Name, err)
			}
			l.Size = l.Type.Size
			l.Align = l.Type.Align
			if (unit.Arch == ArchM68k || unit.Arch == ArchSub68k) && l.Align < 2 {
				l.Align = 2
			}
		}
		for _, b := range fn.Blocks {
			for _, p := range b.Params {
				if err := visitType(p.Type); err != nil {
					return err
				}
			}
			for _, v := range b.Instrs {
				if err := visitType(v.Type); err != nil {
					return err
				}
			}
		}
	}

	if unit.Entry != nil {
		unit.StackBytes = estimateStackBytes(unit.Arch, unit.Entry, funcMap)
	}
	return nil
}

func validateTypeAlignment(arch Arch, t *Type) error {
	if arch != ArchM68k && arch != ArchSub68k {
		return nil
	}
	switch t.Kind {
	case TypeI16, TypeU16, TypeI32, TypeU32, TypePtr, TypeFunc, TypeSlice, TypeString:
		if t.Align%2 != 0 {
			return fmt.Errorf("type %s has odd alignment %d on %s", t.String(), t.Align, arch.String())
		}
	case TypeStruct:
		for _, f := range t.Fields {
			if f.Type != nil && f.Type.Size >= 2 && f.Offset%2 != 0 {
				return fmt.Errorf("struct %s field %s (size %d) has odd offset %d on %s",
					t.Name, f.Name, f.Type.Size, f.Offset, arch.String())
			}
		}
	}
	return nil
}

func estimateStackBytes(arch Arch, entry *Func, funcs map[string]*Func) uint32 {
	visiting := make(map[string]bool)
	memo := make(map[string]uint32)

	var frameCost func(*Func) uint32
	frameCost = func(fn *Func) uint32 {
		if fn == nil {
			return 0
		}
		if c, ok := memo[fn.Name]; ok {
			return c
		}
		if visiting[fn.Name] {
			return 0
		}
		visiting[fn.Name] = true
		// Base LINK/UNLK + saved callee regs overhead.
		self := uint32(48)
		for _, l := range fn.Locals {
			self += StackSlotSize(arch, l.Type)
		}
		for _, p := range fn.Params {
			self += StackSlotSize(arch, p.Type)
		}
		var maxCallee uint32
		for _, b := range fn.Blocks {
			for _, v := range b.Instrs {
				if v.Op == OpCall {
					if callee, ok := funcs[v.AuxSymbol]; ok {
						if c := frameCost(callee); c > maxCallee {
							maxCallee = c
						}
					}
				}
			}
		}
		visiting[fn.Name] = false
		total := self + maxCallee
		memo[fn.Name] = total
		return total
	}
	return frameCost(entry)
}
