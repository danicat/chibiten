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

import "testing"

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
