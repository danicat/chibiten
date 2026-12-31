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

package checker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestCheck32XFrameStateType(t *testing.T) {
	validSrc := `package frame
type Good struct {
	A uint8
	B uint32
	C [4]uint16
}
`
	ft := parseTypeForTest(t, validSrc, "Good")
	layout, err := Check32XFrameStateType(ft, 0)
	if err != nil {
		t.Fatalf("Check32XFrameStateType valid: %v", err)
	}
	// SH-2 natural alignment: A(0,1B) + 3B pad + B(4,4B) + C(8,8B) = 16B, align 4.
	if layout.Size != 16 || layout.Align != 4 {
		t.Fatalf("layout = (size=%d, align=%d), want (16, 4)", layout.Size, layout.Align)
	}

	for _, tc := range []struct {
		name string
		src  string
	}{
		{"pointer", "package p\ntype Bad struct { P *uint32 }"},
		{"slice", "package p\ntype Bad struct { S []byte }"},
		{"string", "package p\ntype Bad struct { S string }"},
		{"float", "package p\ntype Bad struct { F float32 }"},
		{"int64", "package p\ntype Bad struct { V int64 }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bt := parseTypeForTest(t, tc.src, "Bad")
			if _, err := Check32XFrameStateType(bt, 0); err == nil {
				t.Fatalf("expected error for forbidden %s field", tc.name)
			}
		})
	}
}

func checkTemp32XPackage(t *testing.T, src string) *Result {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	repoRoot := filepath.Clean(filepath.Join(wd, "..", ".."))
	// Place temp test package inside repoRoot (under a temp dir) or use module
	// github.com/danicat/chibiten so internal/hal/reg can be imported in tests.
	dir, err := os.MkdirTemp(repoRoot, ".s32xchecktest-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write main.go: %v", err)
	}
	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles |
			packages.NeedImports | packages.NeedDeps | packages.NeedTypes |
			packages.NeedSyntax | packages.NeedTypesInfo,
		Dir: dir,
	}, ".")
	if err != nil {
		t.Fatalf("packages.Load: %v", err)
	}
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			t.Fatalf("package load errors: %v", p.Errors)
		}
	}
	res, _ := CheckPackages(Config{Dir: dir}, pkgs)
	return res
}

func TestCheck32XCacheCoherencyDiagnostics(t *testing.T) {
	t.Run("rejects RV=1 on RegDREQCtrl", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			stmt string
		}{
			{"Write16 bit 0 at 0xA15106", "reg.Write16(0xA15106, 0x0001)"},
			{"Write8 bit 0 at 0xA15107", "reg.Write8(0xA15107, 0x01)"},
			{"Write32 bit 16 at 0xA15106", "reg.Write32(0xA15106, 0x00010000)"},
			{"Write32 bit 0 at 0xA15104", "reg.Write32(0xA15104, 0x00000001)"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				res := checkTemp32XPackage(t, `package main
import "github.com/danicat/chibiten/internal/hal/reg"
func main() { `+tc.stmt+` }
`)
				if !hasDiagCode(res, CHB060, "RV=1") {
					t.Fatalf("expected CHB060 RV=1 diagnostic for %s, got %+v", tc.stmt, res.Diagnostics)
				}
			})
		}
	})

	t.Run("accepts non-RV writes near RegDREQCtrl", func(t *testing.T) {
		res := checkTemp32XPackage(t, `package main
import "github.com/danicat/chibiten/internal/hal/reg"
func main() {
	reg.Write8(0xA15106, 0x01)
	reg.Write8(0xA15107, 0x04)
	reg.Write16(0xA15106, 0x0004)
	reg.Write32(0xA15106, 0x00040001)
	reg.Write32(0xA15104, 0x00010004)
}
`)
		if hasDiagCode(res, CHB060, "RV=1") {
			t.Fatalf("unexpected CHB060 RV=1 diagnostic: %+v", res.Diagnostics)
		}
	})

	t.Run("rejects cached SDRAM raw MMIO", func(t *testing.T) {
		res := checkTemp32XPackage(t, `package main
import "github.com/danicat/chibiten/internal/hal/reg"
func main() { _ = reg.Read16(0x06001000) }
`)
		if !hasDiagCode(res, CHB060, "0x26001000") {
			t.Fatalf("expected CHB060 cached SDRAM diagnostic, got %+v", res.Diagnostics)
		}
	})

	t.Run("rejects cached or unaligned NewSharedMailbox", func(t *testing.T) {
		res := checkTemp32XPackage(t, `package main
import hw32x "github.com/danicat/chibiten/hw/32x"
func main() {
	_, _ = hw32x.NewSharedMailbox(0x06000000, 64)
	_, _ = hw32x.NewSharedMailbox(0x26000004, 64)
}
`)
		if !hasDiagCode(res, CHB060, "0x26000000..0x2603FFFF") {
			t.Fatalf("expected CHB060 uncached SDRAM diagnostic, got %+v", res.Diagnostics)
		}
		if !hasDiagCode(res, CHB060, "16-byte cache-line aligned") {
			t.Fatalf("expected CHB060 alignment diagnostic, got %+v", res.Diagnostics)
		}
	})

	t.Run("accepts valid RV=0 DREQ and 16B-aligned uncached mailbox", func(t *testing.T) {
		res := checkTemp32XPackage(t, `package main
import (
	hw32x "github.com/danicat/chibiten/hw/32x"
	"github.com/danicat/chibiten/internal/hal/reg"
)
func main() {
	reg.Write16(0xA15106, 0x0004)
	_, _ = hw32x.NewSharedMailbox(0x2603F000, 64)
	_ = reg.Read16(0x2603F000)
}
`)
		if hasDiagCode(res, CHB060, "") {
			t.Fatalf("unexpected CHB060 diagnostic: %+v", res.Diagnostics)
		}
	})

	t.Run("accepts flat non-empty FrameState on console RunMaster", func(t *testing.T) {
		res := checkTemp32XPackage(t, `package main
import "github.com/danicat/chibiten/s32x"
type Frame struct { Tick uint32; Act uint16; LocalT uint16 }
type app struct{}
func (*app) Init(*s32x.MasterContext) error { return nil }
func (*app) Render(*s32x.MasterContext, *Frame) error { return nil }
func main() { _ = s32x.RunMaster(s32x.Config{}, &app{}) }
`)
		if hasDiagCode(res, CHB060, "") {
			t.Fatalf("unexpected CHB060 diagnostic for flat FrameState: %+v", res.Diagnostics)
		}
	})

	t.Run("rejects non-flat FrameState on console RunMaster", func(t *testing.T) {
		res := checkTemp32XPackage(t, `package main
import "github.com/danicat/chibiten/s32x"
type Frame struct { Ptr *uint32 }
type app struct{}
func (*app) Init(*s32x.MasterContext) error { return nil }
func (*app) Render(*s32x.MasterContext, *Frame) error { return nil }
func main() { _ = s32x.RunMaster(s32x.Config{}, &app{}) }
`)
		if !hasDiagCode(res, CHB060, "") {
			t.Fatalf("expected CHB060 diagnostic for non-flat FrameState, got %+v", res.Diagnostics)
		}
	})

	t.Run("accepts empty struct FrameState on console RunMaster", func(t *testing.T) {
		res := checkTemp32XPackage(t, `package main
import "github.com/danicat/chibiten/s32x"
type app struct{}
func (*app) Init(*s32x.MasterContext) error { return nil }
func (*app) Render(*s32x.MasterContext, *struct{}) error { return nil }
func main() { _ = s32x.RunMaster(s32x.Config{}, &app{}) }
`)
		if hasDiagCode(res, CHB060, "") {
			t.Fatalf("unexpected CHB060 diagnostic for struct{}: %+v", res.Diagnostics)
		}
	})
}

func hasDiagCode(res *Result, code Code, substr string) bool {
	if res == nil {
		return false
	}
	for _, d := range res.Diagnostics {
		if d.Code == code && (substr == "" || strings.Contains(d.Message, substr)) {
			return true
		}
	}
	return false
}
