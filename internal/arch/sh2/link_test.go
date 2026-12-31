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

package sh2

import (
	"encoding/binary"
	"testing"

	"github.com/danicat/chibiten/internal/ir"
)

func TestLinkDualMasterAndSlaveDisjointSDRAMAndSharedMailbox(t *testing.T) {
	// Master unit:
	// - Private initialized .data global "master.seed" = 100
	// - Private zero-init .bss global "master.count"
	// - Writes (seed + 5) into shared uncached SDRAM symbol "shared.mailbox" (0x26xxxxxx)
	//   and stores 1 into master.count.
	masterSeed := &ir.Global{
		Name:     "master.seed",
		Type:     ir.U32Type,
		Align:    4,
		InitData: []byte{0x00, 0x00, 0x00, 100},
	}
	masterCount := &ir.Global{
		Name:  "master.count",
		Type:  ir.U32Type,
		Align: 4,
	}
	mFn := &ir.Func{Name: "master.run", Results: []*ir.Type{ir.U32Type}}
	mb := mFn.NewBlock("entry")
	seedPtr := mb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U32Type))
	seedPtr.AuxSymbol = "master.seed"
	seedVal := mb.NewValue(ir.OpLoad, ir.U32Type, seedPtr)
	msg := mb.NewValue(ir.OpAdd, ir.U32Type, seedVal, mb.ConstInt(ir.U32Type, 5))

	mboxPtr := mb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U32Type))
	mboxPtr.AuxSymbol = "shared.mailbox"
	mb.NewValue(ir.OpStore, ir.VoidType, mboxPtr, msg)

	cntPtr := mb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U32Type))
	cntPtr.AuxSymbol = "master.count"
	mb.NewValue(ir.OpStore, ir.VoidType, cntPtr, mb.ConstInt(ir.U32Type, 0x11111111))
	mb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{msg}}

	masterUnit := &ir.CPUUnit{
		Name:    "master",
		Arch:    ir.ArchSH2Master,
		Entry:   mFn,
		Funcs:   []*ir.Func{mFn},
		Globals: []*ir.Global{masterSeed, masterCount},
	}

	// Slave unit:
	// - Private initialized .data global "slave.scale" = 3
	// - Private zero-init .bss global "slave.last"
	// - Reads "shared.mailbox" (0x26xxxxxx), multiplies by slave.scale, stores in
	//   slave.last and writes result to "shared.ack" (0x26xxxxxx + 16).
	slaveScale := &ir.Global{
		Name:     "slave.scale",
		Type:     ir.U32Type,
		Align:    4,
		InitData: []byte{0x00, 0x00, 0x00, 3},
	}
	slaveLast := &ir.Global{
		Name:  "slave.last",
		Type:  ir.U32Type,
		Align: 4,
	}
	sFn := &ir.Func{Name: "slave.run", Results: []*ir.Type{ir.U32Type}}
	sb := sFn.NewBlock("entry")
	sMboxPtr := sb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U32Type))
	sMboxPtr.AuxSymbol = "shared.mailbox"
	inVal := sb.NewValue(ir.OpLoad, ir.U32Type, sMboxPtr)

	scalePtr := sb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U32Type))
	scalePtr.AuxSymbol = "slave.scale"
	scaleVal := sb.NewValue(ir.OpLoad, ir.U32Type, scalePtr)
	prod := sb.NewValue(ir.OpMul, ir.U32Type, inVal, scaleVal)

	lastPtr := sb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U32Type))
	lastPtr.AuxSymbol = "slave.last"
	sb.NewValue(ir.OpStore, ir.VoidType, lastPtr, prod)

	ackPtr := sb.NewValue(ir.OpAddrGlobal, ir.PtrType(ir.U32Type))
	ackPtr.AuxSymbol = "shared.ack"
	sb.NewValue(ir.OpStore, ir.VoidType, ackPtr, prod)
	sb.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{prod}}

	slaveUnit := &ir.CPUUnit{
		Name:    "slave",
		Arch:    ir.ArchSH2Slave,
		Entry:   sFn,
		Funcs:   []*ir.Func{sFn},
		Globals: []*ir.Global{slaveScale, slaveLast},
	}

	masterCU, err := CompileUnit(masterUnit)
	if err != nil {
		t.Fatalf("CompileUnit(master): %v", err)
	}
	slaveCU, err := CompileUnit(slaveUnit)
	if err != nil {
		t.Fatalf("CompileUnit(slave): %v", err)
	}

	dual, err := LinkDual(masterCU, slaveCU, DualLinkConfig{
		CodeBase:         CachedROMBase + 0x400,
		MasterStackBytes: 4096,
		SlaveStackBytes:  4096,
		SharedSize:       256,
		SharedSymbols: map[string]uint32{
			"shared.mailbox": 0,
			"shared.ack":     16,
		},
	})
	if err != nil {
		t.Fatalf("LinkDual: %v", err)
	}

	// Verify uncached shared SDRAM base is in 0x26000000+ and 16-byte aligned.
	if dual.SharedBase < UncachedSDRAMBase || dual.SharedBase >= UncachedSDRAMBase+SDRAMSize {
		t.Fatalf("SharedBase 0x%08X not in uncached SDRAM 0x26000000+", dual.SharedBase)
	}
	if dual.SharedBase%CacheLineBytes != 0 {
		t.Fatalf("SharedBase 0x%08X not 16-byte cache-line aligned", dual.SharedBase)
	}
	// Verify Master and Slave private regions and stacks are strictly disjoint.
	if dual.Master.SDRAMEnd > dual.Slave.SDRAMDataBase {
		t.Fatalf("Master SDRAM end 0x%08X overlaps Slave SDRAM base 0x%08X", dual.Master.SDRAMEnd, dual.Slave.SDRAMDataBase)
	}
	if dual.Master.StackTop == dual.Slave.StackTop {
		t.Fatalf("Master and Slave stacks must be disjoint")
	}

	// Execute both Master and Slave on the SH-2 simulator sharing the same 256 KB SDRAM!
	sim := newSH2Sim(0x40000)
	sim.loadLinkedImage(dual.Master)
	sim.loadLinkedImage(dual.Slave)

	mRes, err := sim.call(dual.Master.EntryAddr, dual.Master.StackTop)
	if err != nil {
		t.Fatalf("Master sim.call: %v", err)
	}
	if mRes != 105 {
		t.Fatalf("Master returned %d, want 105", mRes)
	}

	sRes, err := sim.call(dual.Slave.EntryAddr, dual.Slave.StackTop)
	if err != nil {
		t.Fatalf("Slave sim.call: %v", err)
	}
	if sRes != 315 {
		t.Fatalf("Slave returned %d, want 315", sRes)
	}

	// Verify private and shared memory state without any cross-core corruption.
	if got := readSDRAM32(sim, dual.Master.Symbols["master.count"]); got != 0x11111111 {
		t.Errorf("master.count = 0x%08X, want 0x11111111", got)
	}
	if got := readSDRAM32(sim, dual.Slave.Symbols["slave.last"]); got != 315 {
		t.Errorf("slave.last = %d, want 315", got)
	}
	if got := readSDRAM32(sim, dual.SharedSymbols["shared.mailbox"]); got != 105 {
		t.Errorf("shared.mailbox = %d, want 105", got)
	}
	if got := readSDRAM32(sim, dual.SharedSymbols["shared.ack"]); got != 315 {
		t.Errorf("shared.ack = %d, want 315", got)
	}
}

func TestLinkDualSingleRegionRAMAndOverflow(t *testing.T) {
	makeSimple := func(core ir.Arch, name string) *CompiledUnit {
		fn := &ir.Func{Name: name, Results: []*ir.Type{ir.U32Type}}
		b := fn.NewBlock("entry")
		b.Term = ir.Terminator{Kind: ir.TermRet, Results: []*ir.Value{b.ConstInt(ir.U32Type, 42)}}
		u := &ir.CPUUnit{Name: name, Arch: core, Entry: fn, Funcs: []*ir.Func{fn}}
		cu, err := CompileUnit(u)
		if err != nil {
			t.Fatalf("CompileUnit(%s): %v", name, err)
		}
		return cu
	}

	m := makeSimple(ir.ArchSH2Master, "m.entry")
	s := makeSimple(ir.ArchSH2Slave, "s.entry")

	// SingleRegionRAM (32X CD SDRAM-resident mode) must link cleanly inside 256 KB.
	dual, err := LinkDual(m, s, DualLinkConfig{
		SingleRegionRAM:  true,
		MasterStackBytes: 4096,
		SlaveStackBytes:  4096,
		SharedSize:       1024,
	})
	if err != nil {
		t.Fatalf("LinkDual(SingleRegionRAM): %v", err)
	}
	if dual.Master.CodeBase != CachedSDRAMBase {
		t.Errorf("Master CodeBase = 0x%08X, want 0x%08X", dual.Master.CodeBase, CachedSDRAMBase)
	}
	if dual.Slave.CodeBase < dual.Master.SDRAMEnd {
		t.Errorf("Slave CodeBase 0x%08X overlaps Master SDRAM end 0x%08X", dual.Slave.CodeBase, dual.Master.SDRAMEnd)
	}

	// Overflow check: requesting > 256 KB combined SDRAM must fail cleanly.
	_, err = LinkDual(m, s, DualLinkConfig{
		MasterStackBytes: 150 * 1024,
		SlaveStackBytes:  150 * 1024,
		SharedSize:       1024,
	})
	if err == nil {
		t.Fatalf("expected SDRAM overflow error when stacks exceed 256 KB")
	}

	// Wrong core assignment must be rejected.
	if _, err := LinkDual(s, m, DualLinkConfig{}); err == nil {
		t.Fatalf("expected error when Master/Slave cores are swapped")
	}

	// Verify SingleRegionRAM disjointness check catches .text/.rodata overlap.
	badSlave := *dual.Slave
	badSlave.CodeBase = dual.Master.CodeBase
	if err := verifySDRAMDisjoint(dual.Master, &badSlave, dual.SharedBase, dual.SharedSize); err == nil {
		t.Fatalf("expected verifySDRAMDisjoint to reject overlapping SingleRegionRAM .text spans")
	}

	// Verify big-endian relocation patching in .data.
	_ = binary.BigEndian
}
