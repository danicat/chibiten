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

package m32x

import (
	"errors"
	"testing"
)

func TestM32XConstantsAndFailFast(t *testing.T) {
	if RegAdapterCtrl != 0xA15100 || RegCOMM0 != 0xA15120 || SH2IOBase != 0x20004000 {
		t.Fatalf("unexpected 32X register constants")
	}
	if SH2SDRAMSize != 256*1024 || SH2FBSize != 128*1024 {
		t.Fatalf("unexpected 32X memory sizes")
	}

	if err := InitAdapter(AdapterConfig{}); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("InitAdapter got %v, want ErrNotImplemented", err)
	}
	if err := BootSH2(); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("BootSH2 got %v, want ErrNotImplemented", err)
	}
	if err := SetOverlayMode(VDPState{}); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("SetOverlayMode got %v, want ErrNotImplemented", err)
	}
	if err := FlipFramebuffer(); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("FlipFramebuffer got %v, want ErrNotImplemented", err)
	}
	if n, err := SubmitPWM(nil); n != 0 || !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("SubmitPWM got (%d, %v), want (0, ErrNotImplemented)", n, err)
	}
}
