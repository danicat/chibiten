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
	"testing"
)

// Regression test for P0-C7: string ordering comparisons (<, <=, >, >=) must lower to
// byte-lexicographic comparison (CondULT/CondUGT + length tie-break), not lowerStringEq.
func TestStringOrderingComparisonsLowerDistinctFromEq(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `package main

func lt(a, b string) bool { return a < b }
func le(a, b string) bool { return a <= b }
func gt(a, b string) bool { return a > b }
func ge(a, b string) bool { return a >= b }
func eq(a, b string) bool { return a == b }
func ne(a, b string) bool { return a != b }

func main() {
	_ = lt("a", "b")
	_ = le("a", "b")
	_ = gt("a", "b")
	_ = ge("a", "b")
	_ = eq("a", "b")
	_ = ne("a", "b")
}
`,
	})
	prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower: %v", err)
	}
	u := prog.Units[0]

	checkOrdering := func(name string, wantByteCond, wantLenCond CondKind) {
		fn := findFunc(u, "."+name)
		if fn == nil {
			t.Fatalf("missing lowered func %s", name)
		}
		foundByte := false
		foundLen := false
		for _, blk := range fn.Blocks {
			for _, ins := range blk.Instrs {
				if ins.Op == OpCmp {
					if ins.AuxCond == wantByteCond && ins.Args[0].Type.Kind == TypeU8 {
						foundByte = true
					}
					if ins.AuxCond == wantLenCond && ins.Args[0].Type.Kind == TypeI32 && blk.Label == "strcmp_len" {
						foundLen = true
					}
				}
			}
		}
		if !foundByte || !foundLen {
			t.Errorf("%s: foundByte(%s)=%v foundLen(%s)=%v", name, wantByteCond, foundByte, wantLenCond, foundLen)
		}
	}

	checkOrdering("lt", CondULT, CondLT)
	checkOrdering("le", CondULT, CondLE)
	checkOrdering("gt", CondUGT, CondGT)
	checkOrdering("ge", CondUGT, CondGE)
}

// Regression test for P1-C11: multi-variable package initializers `var a, b = fn()`
// must be lowered into `<pkg>.__vars_init` instead of silently skipped.
func TestMultiVarGlobalInitializerInVarsInit(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `package main

type Pair struct {
	X int32
	Y int32
}

func pairVals() (int32, int32) {
	return 11, 22
}

func pairStructs() (Pair, int32) {
	return Pair{X: 3, Y: 4}, 99
}

var a, b = pairVals()
var c, _ = pairVals()
var p, d = pairStructs()

func main() {
	_ = a + b + c + d + p.X + p.Y
}
`,
	})
	prog, err := LoadAndLower(LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower: %v", err)
	}
	u := prog.Units[0]
	initFn := findFunc(u, ".__vars_init")
	if initFn == nil {
		t.Fatalf("expected synthetic __vars_init function for multi-var package initializers")
	}

	storedGlobals := make(map[string]bool)
	callCount := 0
	for _, blk := range initFn.Blocks {
		for _, ins := range blk.Instrs {
			if ins.Op == OpCall {
				callCount++
			}
			if (ins.Op == OpStore || ins.Op == OpMemCopy) && len(ins.Args) >= 1 && ins.Args[0].Op == OpAddrGlobal {
				storedGlobals[ins.Args[0].AuxSymbol] = true
			}
		}
	}
	if callCount != 3 {
		t.Fatalf("__vars_init callCount = %d, want 3", callCount)
	}
	for _, sym := range []string{"irtestgame.a", "irtestgame.b", "irtestgame.c", "irtestgame.p", "irtestgame.d"} {
		if !storedGlobals[sym] {
			t.Errorf("__vars_init did not initialize global %q", sym)
		}
	}
}
