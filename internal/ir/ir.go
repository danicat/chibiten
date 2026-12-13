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

// Package ir defines Chibiten's target-independent typed SSA intermediate
// representation, data layout helpers, Go-to-IR lowering, and optimization passes.
package ir

import (
	"fmt"
	"strings"
)

// Arch identifies the target hardware processor for a CPUUnit.
type Arch uint8

const (
	ArchM68k Arch = iota
	ArchSub68k
	ArchSH2Master
	ArchSH2Slave
	ArchZ80
)

// String returns the canonical architecture name.
func (a Arch) String() string {
	switch a {
	case ArchM68k:
		return "main68k"
	case ArchSub68k:
		return "sub68k"
	case ArchSH2Master:
		return "sh2_master"
	case ArchSH2Slave:
		return "sh2_slave"
	case ArchZ80:
		return "z80"
	default:
		return fmt.Sprintf("arch(%d)", a)
	}
}

// Program is the top-level compiled Chibiten program across all target CPUs.
// Milestone 1 populates a single CPUUnit with ArchM68k and zero Mailboxes,
// preserving the multi-CPU seam for Sega CD and Sega 32X in Milestone 2.
type Program struct {
	Target    string
	Units     []*CPUUnit
	Mailboxes []*Mailbox
}

// CPUUnit holds all lowered code and static data belonging to one processor.
//
// Entry is the single startup function called by the target boot stub via JSR.
// Lowering chains package init functions and runtime global initialization inside
// Entry before calling main.main, while InitFuncs records the ordered init list
// for inspection.
//
// Rodata holds immutable read-only constants, strings, and baked tables placed
// in ROM (.rodata). Globals holds writable RAM globals, split via Segment()
// into initialized .data and zero-initialized .bss.
type CPUUnit struct {
	Name            string
	Arch            Arch
	Entry           *Func
	InitFuncs       []*Func
	Funcs           []*Func
	Globals         []*Global
	Rodata          []*Global
	StackBytes      uint32
	HBlankSymbol    string
	EmbeddedBlobSym string // Host CPUUnit .rodata symbol patched with this coprocessor's linked binary
	EmbeddedStrSym  string // Host CPUUnit .rodata string-header symbol pointing to EmbeddedBlobSym
	OptimizeForSize bool   // Restrict inlining to size-reducing sites (e.g. Sega CD WRAM-resident layout)
}

// Mailbox models a v2 lock-free SPSC ring-buffer channel connecting two CPUs.
type Mailbox struct {
	ID          uint16
	Name        string
	ElemType    *Type
	ElemSize    uint32
	Capacity    uint32
	Producer    Arch
	Consumer    Arch
	SharedAddr  uint32
	DoorbellReg uint32
	DoorbellIRQ uint8
}

// Segment classifies static globals into target ROM or RAM sections.
type Segment uint8

const (
	SegRodata Segment = iota
	SegData
	SegBSS
)

// String returns the ELF-style section name.
func (s Segment) String() string {
	switch s {
	case SegRodata:
		return ".rodata"
	case SegData:
		return ".data"
	case SegBSS:
		return ".bss"
	default:
		return fmt.Sprintf("seg(%d)", s)
	}
}

// GlobalReloc describes a 32-bit big-endian pointer fixup inside a Global's InitData.
// The backend patches the 4 bytes at Offset with addr(Target) + Addend.
type GlobalReloc struct {
	Offset uint32
	Target string
	Addend int32
}

// Global represents a static package variable, constant table, or string payload.
type Global struct {
	Name         string
	Type         *Type
	Align        uint32
	ReadOnly     bool
	ForceRodata  bool
	OverlayGroup string
	OverlaySlot  string
	InitData     []byte
	Relocs       []GlobalReloc
}

// Segment returns SegRodata for read-only globals, SegData for writable globals
// with non-zero initializers or relocations, and SegBSS for zero-initialized
// writable globals.
func (g *Global) Segment() Segment {
	if g.ReadOnly {
		return SegRodata
	}
	if len(g.Relocs) > 0 {
		return SegData
	}
	for _, b := range g.InitData {
		if b != 0 {
			return SegData
		}
	}
	return SegBSS
}

// TypeKind identifies the kind of an IR Type.
type TypeKind uint8

const (
	TypeVoid TypeKind = iota
	TypeBool
	TypeI8
	TypeU8
	TypeI16
	TypeU16
	TypeI32
	TypeU32
	TypePtr
	TypeStruct
	TypeArray
	TypeSlice
	TypeString
	TypeFunc
	TypeTuple
)

// Field describes a field inside a TypeStruct or element inside a TypeTuple.
type Field struct {
	Name   string
	Type   *Type
	Offset uint32
}

// Type describes a static IR type with explicit target size and alignment.
// Default constructors populate ArchM68k layout immediately; call LayoutType
// in layout.go to compute or verify layout for any specific Arch.
type Type struct {
	Kind    TypeKind
	Name    string
	Elem    *Type
	Len     uint32
	Fields  []Field
	Params  []*Type
	Results []*Type
	Size    uint32
	Align   uint32
}

// Canonical primitive types initialized with ArchM68k size and alignment.
var (
	VoidType = &Type{Kind: TypeVoid, Name: "void", Size: 0, Align: 1}
	BoolType = &Type{Kind: TypeBool, Name: "bool", Size: 1, Align: 1}
	I8Type   = &Type{Kind: TypeI8, Name: "int8", Size: 1, Align: 1}
	U8Type   = &Type{Kind: TypeU8, Name: "uint8", Size: 1, Align: 1}
	I16Type  = &Type{Kind: TypeI16, Name: "int16", Size: 2, Align: 2}
	U16Type  = &Type{Kind: TypeU16, Name: "uint16", Size: 2, Align: 2}
	I32Type  = &Type{Kind: TypeI32, Name: "int32", Size: 4, Align: 2}
	U32Type  = &Type{Kind: TypeU32, Name: "uint32", Size: 4, Align: 2}
)

// PtrType constructs a pointer type targeting elem with ArchM68k layout.
func PtrType(elem *Type) *Type {
	return &Type{Kind: TypePtr, Elem: elem, Size: 4, Align: 2}
}

// ArrayType constructs a fixed-length array type [length]elem.
func ArrayType(elem *Type, length uint32) *Type {
	t := &Type{Kind: TypeArray, Elem: elem, Len: length}
	LayoutType(ArchM68k, t)
	return t
}

// SliceType constructs a 12-byte slice header {Data *elem, Len int32, Cap int32}.
func SliceType(elem *Type) *Type {
	t := &Type{
		Kind: TypeSlice,
		Name: "[]" + elem.String(),
		Elem: elem,
		Fields: []Field{
			{Name: "data", Type: PtrType(elem), Offset: 0},
			{Name: "len", Type: I32Type, Offset: 4},
			{Name: "cap", Type: I32Type, Offset: 8},
		},
		Size:  12,
		Align: 2,
	}
	return t
}

// StringType constructs an 8-byte string header {Data *uint8, Len int32}.
func StringType() *Type {
	return &Type{
		Kind: TypeString,
		Name: "string",
		Fields: []Field{
			{Name: "data", Type: PtrType(U8Type), Offset: 0},
			{Name: "len", Type: I32Type, Offset: 4},
		},
		Size:  8,
		Align: 2,
	}
}

// StructType constructs a struct type and lays out its fields for ArchM68k.
func StructType(name string, fields []Field) *Type {
	copied := make([]Field, len(fields))
	copy(copied, fields)
	t := &Type{
		Kind:   TypeStruct,
		Name:   name,
		Fields: copied,
	}
	LayoutType(ArchM68k, t)
	return t
}

// FuncType constructs a non-capturing function pointer type.
func FuncType(params, results []*Type) *Type {
	return &Type{
		Kind:    TypeFunc,
		Params:  append([]*Type(nil), params...),
		Results: append([]*Type(nil), results...),
		Size:    4,
		Align:   2,
	}
}

// TupleType constructs a multi-return tuple type used solely for OpCall + OpSelect.
func TupleType(elems []*Type) *Type {
	fields := make([]Field, len(elems))
	for i, elem := range elems {
		fields[i] = Field{Name: fmt.Sprintf("r%d", i), Type: elem}
	}
	t := &Type{
		Kind:   TypeTuple,
		Fields: fields,
	}
	LayoutType(ArchM68k, t)
	return t
}

// IsScalar reports whether t fits in a single scalar CPU register (<= 4 bytes).
func (t *Type) IsScalar() bool {
	if t == nil {
		return false
	}
	switch t.Kind {
	case TypeBool, TypeI8, TypeU8, TypeI16, TypeU16, TypeI32, TypeU32, TypePtr, TypeFunc:
		return true
	default:
		return false
	}
}

// IsSigned reports whether t is a signed integer type.
func (t *Type) IsSigned() bool {
	if t == nil {
		return false
	}
	return t.Kind == TypeI8 || t.Kind == TypeI16 || t.Kind == TypeI32
}

// IsAggregate reports whether t is stored in memory and passed via pointer in OpCall.
func (t *Type) IsAggregate() bool {
	if t == nil {
		return false
	}
	switch t.Kind {
	case TypeStruct, TypeArray, TypeSlice, TypeString:
		return true
	default:
		return false
	}
}

// String returns a concise human-readable type name.
func (t *Type) String() string {
	if t == nil {
		return "<nil>"
	}
	if t.Name != "" && t.Kind != TypeTuple {
		return t.Name
	}
	switch t.Kind {
	case TypeVoid:
		return "void"
	case TypeBool:
		return "bool"
	case TypeI8:
		return "i8"
	case TypeU8:
		return "u8"
	case TypeI16:
		return "i16"
	case TypeU16:
		return "u16"
	case TypeI32:
		return "i32"
	case TypeU32:
		return "u32"
	case TypePtr:
		return "*" + t.Elem.String()
	case TypeArray:
		return fmt.Sprintf("[%d]%s", t.Len, t.Elem.String())
	case TypeSlice:
		return "[]" + t.Elem.String()
	case TypeString:
		return "string"
	case TypeStruct:
		return "struct"
	case TypeFunc:
		return "func"
	case TypeTuple:
		parts := make([]string, len(t.Fields))
		for i, f := range t.Fields {
			parts[i] = f.Type.String()
		}
		return "(" + strings.Join(parts, ", ") + ")"
	default:
		return fmt.Sprintf("type(%d)", t.Kind)
	}
}

// OpKind identifies an SSA value operation.
type OpKind uint16

const (
	OpInvalid OpKind = iota

	// Constants and value copies.
	OpConstInt // AuxInt holds constant integer/bool/ptr bit pattern.
	OpCopy     // Args[0] copied into a new SSA value.

	// Arithmetic and bitwise operations (width and signedness determined by v.Type).
	OpAdd
	OpSub
	OpMul
	OpDiv
	OpMod
	OpNeg
	OpNot     // Bitwise complement (^x).
	OpBoolNot // Logical complement (!x) producing BoolType.
	OpAnd
	OpOr
	OpXor
	OpShl
	OpShr // Logical unsigned right shift.
	OpSar // Arithmetic signed right shift.

	// Comparisons and type conversions.
	OpCmp     // Compares Args[0], Args[1] using AuxCond, producing BoolType.
	OpConvert // Width/signedness/pointer conversion from Args[0].Type to v.Type.

	// Stack slots, globals, functions, parameters, and address arithmetic.
	OpAddrLocal   // AuxInt is index in Func.Locals; returns *SlotType.
	OpAddrGlobal  // AuxSymbol is Global.Name; returns *GlobalType.
	OpAddrFunc    // AuxSymbol is Func.Name; returns FuncType.
	OpParam       // AuxInt is index in Func.Params (for scalar/ptr params).
	OpParamAddr   // AuxInt is index in Func.Params (for aggregate params, returns *ParamType).
	OpFieldPtr    // Args[0] is base ptr; AuxInt is byte offset; returns *FieldType.
	OpIndexPtr    // Args[0] is base ptr, Args[1] is index; AuxInt is element stride; returns *ElemType.
	OpPtrAdd      // Args[0] is ptr, Args[1] is byte offset; returns ptr.
	OpBoundsCheck // Args[0] is index (U32Type), Args[1] is len (U32Type); traps if index >= len.

	// Memory loads, stores, and bulk transfers.
	OpLoad       // Args[0] is scalar/ptr pointer; loads v.Type (1, 2, or 4 bytes).
	OpStore      // Args[0] is dst pointer, Args[1] is scalar/ptr value; Type is VoidType.
	OpMemCopy    // Args[0] is dst ptr, Args[1] is src ptr, AuxInt is static byte size.
	OpMemCopyDyn // Args[0] is dst ptr, Args[1] is src ptr, Args[2] is dynamic byte size.
	OpMemZero    // Args[0] is dst ptr, AuxInt is static byte size.

	// Function calls and multi-return extraction.
	// Note on aggregate arguments: if callee Params[i].Type.IsAggregate(), Args[i]
	// is a pointer (*T) to the caller value; codegen copies EvenSize bytes to stack.
	// Note on aggregate returns: lowering transforms aggregate Go returns into
	// explicit out-pointer parameters so Func.Results contains only scalar/ptr types.
	// Multi-return calls (len(Results) >= 2) have Type TupleType and are followed
	// by OpSelect instructions extracting each scalar/ptr result.
	OpCall         // AuxSymbol is callee Func.Name; Args are call arguments.
	OpCallIndirect // Args[0] is FuncType value; Args[1:] are call arguments.
	OpSelect       // Args[0] is TypeTuple OpCall result; AuxInt is result index.

	// Hardware MMIO and CPU intrinsics (pinned, never reordered/eliminated/merged/widened).
	OpMMIOLoad   // Args[0] is MMIO addr (U32/Ptr); v.Type is U8, U16, or U32.
	OpMMIOStore  // Args[0] is MMIO addr (U32/Ptr), Args[1] is value (U8, U16, or U32).
	OpNop        // Emits single hardware NOP.
	OpDisableIRQ // Disables interrupts (MOVE #$2700,SR on 68k); optional U16 return of old SR.
	OpEnableIRQ  // Enables interrupts (MOVE #$2000,SR or restores optional Args[0] SR).
	OpWaitVBlank // Waits until vblank_count at 0x00FF0000 advances.

	// Hardware decompression and inline assembly intrinsics (pinned, side-effecting).
	OpZX0Unpack  // Args: dstPtr, dstLen, srcPtr, srcLen; returns I32Type.
	OpUFTCUnpack // Args: dstPtr, dstLen, srcPtr, srcLen, startTile (U16), numTiles (U16); returns VoidType.
	OpAsmWords   // AuxWords holds raw 16-bit M68k machine words; returns VoidType.
	OpAsm        // AuxSymbol holds inline M68k assembly source; returns VoidType.

	// Milestone 2 SH-2 cache and cross-CPU mailbox intrinsics.
	OpCacheClean      // Args[0] is addr, Args[1] is size.
	OpCacheInvalidate // Args[0] is addr, Args[1] is size.
	OpMailboxSend     // AuxInt is Mailbox.ID, Args[0] is val ptr.
	OpMailboxRecv     // AuxInt is Mailbox.ID, Args[0] is dst ptr.
	OpMailboxTryRecv  // AuxInt is Mailbox.ID, Args[0] is dst ptr; returns BoolType.
)

// String returns the mnemonic name for op.
func (op OpKind) String() string {
	switch op {
	case OpInvalid:
		return "invalid"
	case OpConstInt:
		return "const_int"
	case OpCopy:
		return "copy"
	case OpAdd:
		return "add"
	case OpSub:
		return "sub"
	case OpMul:
		return "mul"
	case OpDiv:
		return "div"
	case OpMod:
		return "mod"
	case OpNeg:
		return "neg"
	case OpNot:
		return "not"
	case OpBoolNot:
		return "bool_not"
	case OpAnd:
		return "and"
	case OpOr:
		return "or"
	case OpXor:
		return "xor"
	case OpShl:
		return "shl"
	case OpShr:
		return "shr"
	case OpSar:
		return "sar"
	case OpCmp:
		return "cmp"
	case OpConvert:
		return "convert"
	case OpAddrLocal:
		return "addr_local"
	case OpAddrGlobal:
		return "addr_global"
	case OpAddrFunc:
		return "addr_func"
	case OpParam:
		return "param"
	case OpParamAddr:
		return "param_addr"
	case OpFieldPtr:
		return "field_ptr"
	case OpIndexPtr:
		return "index_ptr"
	case OpPtrAdd:
		return "ptr_add"
	case OpBoundsCheck:
		return "bounds_check"
	case OpLoad:
		return "load"
	case OpStore:
		return "store"
	case OpMemCopy:
		return "mem_copy"
	case OpMemCopyDyn:
		return "mem_copy_dyn"
	case OpMemZero:
		return "mem_zero"
	case OpCall:
		return "call"
	case OpCallIndirect:
		return "call_indirect"
	case OpSelect:
		return "select"
	case OpMMIOLoad:
		return "mmio_load"
	case OpMMIOStore:
		return "mmio_store"
	case OpNop:
		return "nop"
	case OpDisableIRQ:
		return "disable_irq"
	case OpEnableIRQ:
		return "enable_irq"
	case OpWaitVBlank:
		return "wait_vblank"
	case OpZX0Unpack:
		return "zx0_unpack"
	case OpUFTCUnpack:
		return "uftc_unpack"
	case OpAsmWords:
		return "asm_words"
	case OpAsm:
		return "asm"
	case OpCacheClean:
		return "cache_clean"
	case OpCacheInvalidate:
		return "cache_invalidate"
	case OpMailboxSend:
		return "mailbox_send"
	case OpMailboxRecv:
		return "mailbox_recv"
	case OpMailboxTryRecv:
		return "mailbox_try_recv"
	default:
		return fmt.Sprintf("op(%d)", op)
	}
}

// HasSideEffect reports whether op performs observable memory, call, trap, or
// hardware I/O side effects and therefore must never be eliminated or reordered.
func (op OpKind) HasSideEffect() bool {
	switch op {
	case OpBoundsCheck, OpStore, OpMemCopy, OpMemCopyDyn, OpMemZero,
		OpCall, OpCallIndirect,
		OpMMIOLoad, OpMMIOStore, OpNop, OpDisableIRQ, OpEnableIRQ, OpWaitVBlank,
		OpZX0Unpack, OpUFTCUnpack, OpAsmWords, OpAsm,
		OpCacheClean, OpCacheInvalidate, OpMailboxSend, OpMailboxRecv, OpMailboxTryRecv:
		return true
	default:
		return false
	}
}

// IsPure reports whether op has zero side effects and does not read mutable memory.
func (op OpKind) IsPure() bool {
	return !op.HasSideEffect() && op != OpLoad
}

// CondKind specifies the comparison predicate for OpCmp.
type CondKind uint8

const (
	CondEQ CondKind = iota
	CondNE
	CondLT
	CondLE
	CondGT
	CondGE
	CondULT
	CondULE
	CondUGT
	CondUGE
)

// String returns the comparison mnemonic.
func (c CondKind) String() string {
	switch c {
	case CondEQ:
		return "eq"
	case CondNE:
		return "ne"
	case CondLT:
		return "lt"
	case CondLE:
		return "le"
	case CondGT:
		return "gt"
	case CondGE:
		return "ge"
	case CondULT:
		return "ult"
	case CondULE:
		return "ule"
	case CondUGT:
		return "ugt"
	case CondUGE:
		return "uge"
	default:
		return fmt.Sprintf("cond(%d)", c)
	}
}

// Value represents a single SSA instruction and its defined value.
type Value struct {
	ID        int
	Op        OpKind
	Type      *Type
	Args      []*Value
	AuxInt    int64
	AuxCond   CondKind
	AuxSymbol string
	AuxWords  []uint16
	Block     *BasicBlock
	Pos       string
}

// String formats v for IR dumps and debugging.
func (v *Value) String() string {
	if v == nil {
		return "<nil>"
	}
	return fmt.Sprintf("v%d", v.ID)
}

// TermKind identifies the control-flow terminator of a BasicBlock.
type TermKind uint8

const (
	TermNone TermKind = iota
	TermJump
	TermIf
	TermSwitch
	TermRet
	TermTrap
)

// SwitchCase maps one constant integer tag value to a target block.
type SwitchCase struct {
	Value  int64
	Target *BasicBlock
	Args   []*Value
}

// Terminator defines control transfer leaving a BasicBlock.
// Note: To keep backend lowering simple, lowering ensures blocks targeted by
// TermIf or TermSwitch have zero block parameters; only TermJump passes Args.
type Terminator struct {
	Kind        TermKind
	Target      *BasicBlock
	Args        []*Value
	Cond        *Value
	Then        *BasicBlock
	ThenArgs    []*Value
	Else        *BasicBlock
	ElseArgs    []*Value
	Tag         *Value
	Cases       []SwitchCase
	Default     *BasicBlock
	DefaultArgs []*Value
	Results     []*Value
	TrapMsg     string
}

// BasicBlock holds a straight-line sequence of SSA Values ending in a Terminator.
type BasicBlock struct {
	ID     int
	Label  string
	Params []*Value
	Instrs []*Value
	Term   Terminator
	Func   *Func
}

// NewParam appends a new block parameter of type t to b.
func (b *BasicBlock) NewParam(t *Type) *Value {
	b.Func.NextValID++
	v := &Value{
		ID:    b.Func.NextValID,
		Op:    OpInvalid,
		Type:  t,
		Block: b,
	}
	b.Params = append(b.Params, v)
	return v
}

// NewValue appends a new SSA instruction to b and returns it.
func (b *BasicBlock) NewValue(op OpKind, t *Type, args ...*Value) *Value {
	b.Func.NextValID++
	v := &Value{
		ID:    b.Func.NextValID,
		Op:    op,
		Type:  t,
		Args:  append([]*Value(nil), args...),
		Block: b,
	}
	b.Instrs = append(b.Instrs, v)
	return v
}

// ConstInt appends an OpConstInt instruction to b.
func (b *BasicBlock) ConstInt(t *Type, val int64) *Value {
	v := b.NewValue(OpConstInt, t)
	v.AuxInt = val
	return v
}

// Param describes a formal function parameter.
type Param struct {
	Name string
	Type *Type
}

// LocalSlot describes a stack-allocated local variable or aggregate temporary.
type LocalSlot struct {
	Name  string
	Type  *Type
	Size  uint32
	Align uint32
}

// Func represents a single lowered function in SSA form.
type Func struct {
	Name      string
	Params    []Param
	Results   []*Type
	Locals    []*LocalSlot
	Blocks    []*BasicBlock
	IsInline  bool
	NextValID int
	NextBlkID int
}

// NewBlock creates and appends a BasicBlock to f.
func (f *Func) NewBlock(label string) *BasicBlock {
	f.NextBlkID++
	b := &BasicBlock{
		ID:    f.NextBlkID,
		Label: label,
		Func:  f,
	}
	f.Blocks = append(f.Blocks, b)
	return b
}

// AddLocal allocates a stack slot in f for t and returns its LocalSlot index.
func (f *Func) AddLocal(name string, t *Type) int {
	slot := &LocalSlot{
		Name:  name,
		Type:  t,
		Size:  t.Size,
		Align: t.Align,
	}
	f.Locals = append(f.Locals, slot)
	return len(f.Locals) - 1
}

// Format returns a readable textual dump of f for tests and debugging.
func (f *Func) Format() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "func %s(", f.Name)
	for i, p := range f.Params {
		if i > 0 {
			sb.WriteString(", ")
		}
		fmt.Fprintf(&sb, "%s %s", p.Name, p.Type.String())
	}
	sb.WriteByte(')')
	if len(f.Results) == 1 {
		fmt.Fprintf(&sb, " %s", f.Results[0].String())
	} else if len(f.Results) > 1 {
		sb.WriteString(" (")
		for i, r := range f.Results {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(r.String())
		}
		sb.WriteByte(')')
	}
	sb.WriteString(" {\n")
	for _, b := range f.Blocks {
		fmt.Fprintf(&sb, "b%d(%s)", b.ID, b.Label)
		if len(b.Params) > 0 {
			sb.WriteByte('[')
			for i, p := range b.Params {
				if i > 0 {
					sb.WriteString(", ")
				}
				fmt.Fprintf(&sb, "%s:%s", p.String(), p.Type.String())
			}
			sb.WriteByte(']')
		}
		sb.WriteString(":\n")
		for _, v := range b.Instrs {
			sb.WriteString("  ")
			if v.Type != nil && v.Type.Kind != TypeVoid {
				fmt.Fprintf(&sb, "%s:%s = ", v.String(), v.Type.String())
			}
			sb.WriteString(v.Op.String())
			if v.Op == OpCmp {
				fmt.Fprintf(&sb, ".%s", v.AuxCond.String())
			}
			if v.AuxSymbol != "" {
				fmt.Fprintf(&sb, " @%s", v.AuxSymbol)
			}
			if len(v.AuxWords) > 0 {
				sb.WriteString(" [")
				for wi, w := range v.AuxWords {
					if wi > 0 {
						sb.WriteString(", ")
					}
					fmt.Fprintf(&sb, "0x%04X", w)
				}
				sb.WriteByte(']')
			}
			if v.Op == OpConstInt || v.Op == OpAddrLocal || v.Op == OpParam || v.Op == OpParamAddr ||
				v.Op == OpFieldPtr || v.Op == OpIndexPtr || v.Op == OpMemCopy || v.Op == OpMemZero ||
				v.Op == OpSelect || v.Op == OpMailboxSend || v.Op == OpMailboxRecv || v.Op == OpMailboxTryRecv {
				fmt.Fprintf(&sb, " #%d", v.AuxInt)
			}
			for _, a := range v.Args {
				fmt.Fprintf(&sb, " %s", a.String())
			}
			sb.WriteByte('\n')
		}
		sb.WriteString("  ")
		switch b.Term.Kind {
		case TermJump:
			fmt.Fprintf(&sb, "jump b%d", b.Term.Target.ID)
			formatArgs(&sb, b.Term.Args)
		case TermIf:
			fmt.Fprintf(&sb, "if %s then b%d", b.Term.Cond.String(), b.Term.Then.ID)
			formatArgs(&sb, b.Term.ThenArgs)
			fmt.Fprintf(&sb, " else b%d", b.Term.Else.ID)
			formatArgs(&sb, b.Term.ElseArgs)
		case TermSwitch:
			fmt.Fprintf(&sb, "switch %s", b.Term.Tag.String())
			for _, c := range b.Term.Cases {
				fmt.Fprintf(&sb, " [%d -> b%d]", c.Value, c.Target.ID)
			}
			if b.Term.Default != nil {
				fmt.Fprintf(&sb, " default b%d", b.Term.Default.ID)
			}
		case TermRet:
			sb.WriteString("ret")
			for _, r := range b.Term.Results {
				fmt.Fprintf(&sb, " %s", r.String())
			}
		case TermTrap:
			fmt.Fprintf(&sb, "trap %q", b.Term.TrapMsg)
		default:
			sb.WriteString("term_none")
		}
		sb.WriteByte('\n')
	}
	sb.WriteString("}\n")
	return sb.String()
}

func formatArgs(sb *strings.Builder, args []*Value) {
	if len(args) == 0 {
		return
	}
	sb.WriteByte('(')
	for i, a := range args {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(a.String())
	}
	sb.WriteByte(')')
}
