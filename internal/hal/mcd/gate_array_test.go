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

package mcd

import (
	"encoding/binary"
	"testing"

	"github.com/danicat/chibiten/internal/arch/m68k"
)

// gateArrayModel models the real Mega-CD 2M Word RAM ownership state machine across
// Main-CPU ($A12003) and Sub-CPU ($FF8003) MemMode registers:
//   - Main owns 2M Word RAM: RET=1, DMNA=0 -> Main sees bit0=1, Sub sees bit0=1.
//   - Main writes DMNA=1 ($A12003 |= 0x02): transfers 2M Word RAM to Sub -> RET=0, DMNA=0.
//   - Sub owns 2M Word RAM: RET=0 -> SubHasWordRAM() == ((Sub$FF8003 & MemModeRET) == 0).
//   - Sub writes RET=1 ($FF8003 |= 0x01): returns 2M Word RAM to Main -> RET=1, DMNA=0.
type gateArrayModel struct {
	retBit uint8 // 1 = Main owns 2M Word RAM, 0 = Sub owns 2M Word RAM
}

func (g *gateArrayModel) readMainMemMode() uint8 { return g.retBit & uint8(MemModeRET) }
func (g *gateArrayModel) readSubMemMode() uint8  { return g.retBit & uint8(MemModeRET) }

func (g *gateArrayModel) writeMainMemMode(v uint8) {
	if (v & uint8(MemModeDMNA)) != 0 {
		g.retBit = 0 // 2M handoff to Sub-CPU clears RET
	}
}

func (g *gateArrayModel) writeSubMemMode(v uint8) {
	if (v & uint8(MemModeRET)) != 0 {
		g.retBit = 1 // 2M return to Main-CPU sets RET
	}
}

func TestGateArray2MWordRAMOwnershipContract(t *testing.T) {
	ga := &gateArrayModel{retBit: 1} // Boot state after BIOS/SP: Main owns 2M Word RAM.

	if (ga.readMainMemMode() & uint8(MemModeRET)) == 0 {
		t.Fatal("initial state: Main-CPU should see RET=1 (owns 2M Word RAM)")
	}
	if (ga.readSubMemMode() & uint8(MemModeRET)) == 0 {
		t.Fatal("initial state: Sub-CPU should see RET=1 (does NOT own 2M Word RAM)")
	}

	// Main hands 2M Word RAM to Sub-CPU by setting DMNA=1 ($A12003 |= 0x02).
	ga.writeMainMemMode(ga.readMainMemMode() | uint8(MemModeDMNA))

	if (ga.readMainMemMode() & uint8(MemModeRET)) != 0 {
		t.Fatal("after DMNA=1: Main-CPU must see RET=0")
	}
	// Sub-CPU checks RET==0 (NOT DMNA!=0!) to detect 2M ownership.
	if (ga.readSubMemMode() & uint8(MemModeRET)) != 0 {
		t.Fatal("after DMNA=1: Sub-CPU must see RET=0 (owns 2M Word RAM)")
	}
	if (ga.readSubMemMode() & uint8(MemModeDMNA)) != 0 {
		t.Fatal("after DMNA=1 in 2M mode: Sub-CPU DMNA bit is NOT set when ownership completes")
	}

	// Sub returns 2M Word RAM to Main-CPU by setting RET=1 ($FF8003 |= 0x01).
	ga.writeSubMemMode(ga.readSubMemMode() | uint8(MemModeRET))

	if (ga.readMainMemMode() & uint8(MemModeRET)) == 0 {
		t.Fatal("after Sub RET=1: Main-CPU must see RET=1 (regained 2M Word RAM)")
	}
	if (ga.readSubMemMode() & uint8(MemModeRET)) == 0 {
		t.Fatal("after Sub RET=1: Sub-CPU must see RET=1 (no longer owns 2M Word RAM)")
	}
}

func TestSubBIOSTrampolineOpcodesMatchM68k(t *testing.T) {
	checkBIOS := func(name string, target uint32, want []uint16) {
		t.Helper()
		e := m68k.NewEmitter()
		maskAll := m68k.MaskD0 | m68k.MaskD1 | m68k.MaskD2 | m68k.MaskD3 |
			m68k.MaskD4 | m68k.MaskD5 | m68k.MaskD6 | m68k.MaskD7 |
			m68k.MaskA0 | m68k.MaskA1 | m68k.MaskA2 | m68k.MaskA3 |
			m68k.MaskA4 | m68k.MaskA5 | m68k.MaskA6
		_ = e.MoveMToMem(m68k.SizeL, maskAll, m68k.PreDec(m68k.SP))
		_ = e.Move(m68k.SizeW, m68k.AbsL(SubBIOSCallBlockAddr+0), m68k.Dn(m68k.D0))
		_ = e.Move(m68k.SizeL, m68k.AbsL(SubBIOSCallBlockAddr+4), m68k.Dn(m68k.D1))
		_ = e.MoveA(m68k.SizeL, m68k.AbsL(SubBIOSCallBlockAddr+8), m68k.A0)
		_ = e.MoveA(m68k.SizeL, m68k.AbsL(SubBIOSCallBlockAddr+12), m68k.A1)
		_ = e.Jsr(m68k.AbsL(target))
		_ = e.EmitWord(0x55C2) // SCS D2
		_ = e.AndI(m68k.SizeW, 0x0001, m68k.Dn(m68k.D2))
		_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D2), m68k.AbsL(SubBIOSCallBlockAddr+2))
		_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(SubBIOSCallBlockAddr+16))
		_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.AbsL(SubBIOSCallBlockAddr+20))
		_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), maskAll)

		raw, err := e.Bytes()
		if err != nil {
			t.Fatalf("%s emitter error: %v", name, err)
		}
		if len(raw) != len(want)*2 {
			t.Fatalf("%s length mismatch: emitter=%d B, want=%d B", name, len(raw), len(want)*2)
		}
		for i, w := range want {
			got := binary.BigEndian.Uint16(raw[i*2 : i*2+2])
			if got != w {
				t.Errorf("%s word[%d]: emitter=0x%04X, mcd_sub=0x%04X", name, i, got, w)
			}
		}
	}

	checkBIOS("_CDBIOS", SubBIOSCDBIOS, []uint16{
		0x48E7, 0xFFFE,
		0x3039, 0x0000, 0x8050,
		0x2239, 0x0000, 0x8054,
		0x2079, 0x0000, 0x8058,
		0x2279, 0x0000, 0x805C,
		0x4EB9, 0x0000, 0x5F22,
		0x55C2,
		0x0242, 0x0001,
		0x33C2, 0x0000, 0x8052,
		0x23C0, 0x0000, 0x8060,
		0x23C1, 0x0000, 0x8064,
		0x4CDF, 0x7FFF,
	})

	checkBIOS("_BURAM", SubBIOSBURAM, []uint16{
		0x48E7, 0xFFFE,
		0x3039, 0x0000, 0x8050,
		0x2239, 0x0000, 0x8054,
		0x2079, 0x0000, 0x8058,
		0x2279, 0x0000, 0x805C,
		0x4EB9, 0x0000, 0x5F16,
		0x55C2,
		0x0242, 0x0001,
		0x33C2, 0x0000, 0x8052,
		0x23C0, 0x0000, 0x8060,
		0x23C1, 0x0000, 0x8064,
		0x4CDF, 0x7FFF,
	})
}

func TestDualCPUHelpers(t *testing.T) {
	if got := WordRAM1MAddrMain(0x1234); got != 0x201234 {
		t.Fatalf("WordRAM1MAddrMain = 0x%X, want 0x201234", got)
	}
	if got := WordRAM1MAddrSub(0x1234); got != 0x0C1234 {
		t.Fatalf("WordRAM1MAddrSub = 0x%X, want 0x0C1234", got)
	}
	w := PackDualCmdWord(DualCmdSwapAndStep, DualMainFlagLockstep)
	cmd, flags := UnpackDualCmdWord(w)
	if cmd != DualCmdSwapAndStep || flags != DualMainFlagLockstep {
		t.Fatalf("UnpackDualCmdWord(0x%04X) = (%d, %d)", w, cmd, flags)
	}
	if got := NextDualSeq(0); got != DualSeqMin {
		t.Fatalf("NextDualSeq(0) = %d, want %d", got, DualSeqMin)
	}
	if got := NextDualSeq(DualSeqMax); got != DualSeqMin {
		t.Fatalf("NextDualSeq(DualSeqMax) = %d, want %d", got, DualSeqMin)
	}
	if got := NextDualSeq(10); got != 11 {
		t.Fatalf("NextDualSeq(10) = %d, want 11", got)
	}

	// ResolveSubWordRAMDst: relative offsets vs absolute 1M/2M addresses.
	if addr, err := ResolveSubWordRAMDst(WordRAM1M, 0x1000, 0x200); err != nil || addr != 0x0C1000 {
		t.Fatalf("1M relative: got (0x%X, %v), want (0x0C1000, nil)", addr, err)
	}
	if addr, err := ResolveSubWordRAMDst(WordRAM2M, 0x1000, 0x200); err != nil || addr != 0x081000 {
		t.Fatalf("2M relative: got (0x%X, %v), want (0x081000, nil)", addr, err)
	}
	if addr, err := ResolveSubWordRAMDst(WordRAM1M, 0x0C4000, 0x1000); err != nil || addr != 0x0C4000 {
		t.Fatalf("1M absolute: got (0x%X, %v), want (0x0C4000, nil)", addr, err)
	}
	if addr, err := ResolveSubWordRAMDst(WordRAM2M, 0x084000, 0x1000); err != nil || addr != 0x084000 {
		t.Fatalf("2M absolute: got (0x%X, %v), want (0x084000, nil)", addr, err)
	}
	if _, err := ResolveSubWordRAMDst(WordRAM1M, 0x1FF00, 0x200); err == nil {
		t.Fatal("expected overflow error on 1M relative bounds")
	}
	if _, err := ResolveSubWordRAMDst(WordRAM2M, 0x3FF00, 0x200); err == nil {
		t.Fatal("expected overflow error on 2M relative bounds")
	}
	if _, err := ResolveSubWordRAMDst(WordRAM1M, 0x0C0000, 0); err == nil {
		t.Fatal("expected error for zero byteLen")
	}
	if _, err := ResolveSubWordRAMDst(WordRAM2M, 0x0C4000, 0x100); err == nil {
		t.Fatal("expected error for 1M absolute address in 2M mode")
	}
	if _, err := ResolveSubWordRAMDst(WordRAM1M, 0x084000, 0x100); err == nil {
		t.Fatal("expected error for 2M absolute address in 1M mode")
	}
}

// dualGateArrayModel models both 2M and 1M/1M Mega-CD Gate Array MemMode transitions
// across Main ($A12003) and Sub ($FF8003).
type dualGateArrayModel struct {
	mode1M bool
	retBit uint8
}

func (g *dualGateArrayModel) readMain() uint8 {
	v := g.retBit & 1
	if g.mode1M {
		v |= uint8(MemMode1M)
	}
	return v
}

func (g *dualGateArrayModel) readSub() uint8 { return g.readMain() }

func (g *dualGateArrayModel) writeMain(v uint8) {
	if !g.mode1M && (v&uint8(MemModeDMNA)) != 0 {
		// In 2M mode, Main writing DMNA=1 transfers ownership to Sub (RET=0).
		g.retBit = 0
	}
	// In 1M/1M mode, Main cannot transfer 2M ownership via DMNA.
}

func (g *dualGateArrayModel) writeSub(v uint8) {
	new1M := (v & uint8(MemMode1M)) != 0
	if g.mode1M && !new1M {
		// 1M -> 2M transition: Sub writes MODE=0, RET=1 -> deterministic Main-owned 2M state.
		g.mode1M = false
		if (v & uint8(MemModeRET)) != 0 {
			g.retBit = 1
		}
		return
	}
	if !g.mode1M && new1M {
		// 2M -> 1M transition: enters 1M/1M double-buffered mode.
		g.mode1M = true
		g.retBit = v & 1
		return
	}
	if g.mode1M {
		// 1M/1M mode: Sub controls active bank polarity via RET.
		g.retBit = v & 1
	} else if (v & uint8(MemModeRET)) != 0 {
		// 2M mode: Sub writing RET=1 returns Word RAM to Main.
		g.retBit = 1
	}
}

func TestGateArrayDynamic1MTo2MTo1MContract(t *testing.T) {
	ga := &dualGateArrayModel{mode1M: true, retBit: 1} // 1M/1M active with RET=1

	// Phase 1: Sub receives DualCmdMode2MStep and switches 1M -> 2M with RET=1.
	ga.writeSub((ga.readSub() &^ uint8(MemMode1M)) | uint8(MemModeRET))
	if (ga.readMain() & uint8(MemMode1M)) != 0 {
		t.Fatal("after 1M->2M switch: Main must observe MODE=0 (2M)")
	}
	if (ga.readMain() & uint8(MemModeRET)) == 0 {
		t.Fatal("after 1M->2M switch: Main must observe RET=1 before writing DMNA=1")
	}

	// Phase 2: Main sees MODE=0 + RET=1, writes DMNA=1 -> RET clears to 0 (Sub owns 2M).
	ga.writeMain(ga.readMain() | uint8(MemModeDMNA))
	if (ga.readSub() & uint8(MemModeRET)) != 0 {
		t.Fatal("after Main DMNA=1 in 2M mode: Sub must observe RET=0 (owns 2M)")
	}

	// Phase 3: Sub finishes ASIC frame and sets RET=1 -> Main regains 2M.
	ga.writeSub(ga.readSub() | uint8(MemModeRET))
	if (ga.readMain() & uint8(MemModeRET)) == 0 {
		t.Fatal("after Sub RET=1: Main must regain 2M ownership")
	}

	// Phase 4: Sub receives DualCmdReturn1MStep and restores 1M/1M mode.
	ga.writeSub(ga.readSub() | uint8(MemMode1M))
	if (ga.readMain() & uint8(MemMode1M)) == 0 {
		t.Fatal("after 2M->1M switch: Main must observe MODE=1 (1M/1M)")
	}

	// Phase 5: Sub toggles RET for 1M/1M bank swap.
	before := ga.readMain() & 1
	ga.writeSub(ga.readSub() ^ uint8(MemModeRET))
	after := ga.readMain() & 1
	if after == before {
		t.Fatal("1M/1M bank swap failed to flip RET bit")
	}
}
