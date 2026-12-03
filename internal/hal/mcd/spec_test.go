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
	"errors"
	"testing"
)

func TestMCDConstantsAndFailFast(t *testing.T) {
	if RegResetBusReq != 0xA12000 || RegMemMode != 0xA12002 {
		t.Fatalf("unexpected Gate Array base constants")
	}
	if PRGRAMSize != 512*1024 || WordRAM2MSize != 256*1024 || WordRAM1MBankSize != 128*1024 {
		t.Fatalf("unexpected Sega CD memory sizes")
	}

	if err := InitGateArray(GateArrayControl{}); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("InitGateArray got %v, want ErrNotImplemented", err)
	}
	if err := SetWordRAMMode(WordRAM2M); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("SetWordRAMMode got %v, want ErrNotImplemented", err)
	}
	if err := SwapWordRAM(); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("SwapWordRAM got %v, want ErrNotImplemented", err)
	}
	if err := RunASIC(ASICParams{}); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("RunASIC got %v, want ErrNotImplemented", err)
	}
	if err := ReadCDSector(CDSectorRequest{}, nil); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("ReadCDSector got %v, want ErrNotImplemented", err)
	}
	if err := PlayCDDATrack(1, false); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("PlayCDDATrack got %v, want ErrNotImplemented", err)
	}
	if err := StopCDDA(); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("StopCDDA got %v, want ErrNotImplemented", err)
	}
}
