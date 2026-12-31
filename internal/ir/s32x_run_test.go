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
	"go/types"
	"strings"
	"testing"
)

func TestCheckS32XCrossCPULayout(t *testing.T) {
	// Valid flat struct with identical 68K and SH-2 layout (matches render.FrameState).
	good := types.NewStruct([]*types.Var{
		types.NewField(0, nil, "Tick", types.Typ[types.Uint32], false),
		types.NewField(0, nil, "Act", types.Typ[types.Uint16], false),
		types.NewField(0, nil, "LocalT", types.Typ[types.Uint16], false),
		types.NewField(0, nil, "DREQWord", types.NewArray(types.Typ[types.Uint16], 4), false),
		types.NewField(0, nil, "DREQSum", types.Typ[types.Uint16], false),
		types.NewField(0, nil, "DREQOK", types.Typ[types.Uint16], false),
	}, nil)

	s68, _, sSH, _, err := checkS32XCrossCPULayout(good, "FrameState")
	if err != nil {
		t.Fatalf("checkS32XCrossCPULayout(good): %v", err)
	}
	if s68 != 20 || sSH != 20 {
		t.Fatalf("sizes = (68k=%d, sh2=%d), want (20, 20)", s68, sSH)
	}

	// Empty struct{} is valid (0 bytes on both CPUs).
	empty := types.NewStruct(nil, nil)
	s68, _, sSH, _, err = checkS32XCrossCPULayout(empty, "struct{}")
	if err != nil || s68 != 0 || sSH != 0 {
		t.Fatalf("checkS32XCrossCPULayout(empty) = (%d, %d, %v), want (0, 0, nil)", s68, sSH, err)
	}

	// Misaligned struct: uint16 followed by uint32 (offset 2 on 68K vs offset 4 on SH-2).
	skew := types.NewStruct([]*types.Var{
		types.NewField(0, nil, "A", types.Typ[types.Uint16], false),
		types.NewField(0, nil, "B", types.Typ[types.Uint32], false),
	}, nil)
	if _, _, _, _, err := checkS32XCrossCPULayout(skew, "Skew"); err == nil || !strings.Contains(err.Error(), "offset 2 on 68K vs 4 on SH-2") {
		t.Fatalf("expected 68K/SH-2 offset mismatch error, got %v", err)
	}

	// Non-flat struct with pointer field must be rejected.
	badPtr := types.NewStruct([]*types.Var{
		types.NewField(0, nil, "P", types.NewPointer(types.Typ[types.Uint32]), false),
	}, nil)
	if _, _, _, _, err := checkS32XCrossCPULayout(badPtr, "BadPtr"); err == nil || !strings.Contains(err.Error(), "non-flat") {
		t.Fatalf("expected non-flat error, got %v", err)
	}
}
