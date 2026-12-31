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
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"strings"

	"golang.org/x/tools/go/packages"
)

// CHB060 reports a Sega 32X cache-coherency, uncached mailbox alignment, or RV=1 violation.
const CHB060 Code = "CHB060"

const (
	s32xSDRAMCachedStart   uint64 = 0x06000000
	s32xSDRAMCachedEnd     uint64 = 0x06040000
	s32xSDRAMUncachedStart uint64 = 0x26000000
	s32xSDRAMUncachedEnd   uint64 = 0x26040000
	s32xRegDREQCtrl        uint64 = 0x00A15106
	s32xCacheLineBytes     uint64 = 16
)

// Check32XFrameStateType verifies that t is a flat cross-CPU value type safe to
// share across Main-68K, Master SH-2, and Slave SH-2 in uncached 32X SDRAM
// (0x26xxxxxx), using SH-2 natural alignment (4-byte aligned 32-bit fields).
func Check32XFrameStateType(t types.Type, maxBytes uint32) (FrameLayout, error) {
	if t == nil {
		return FrameLayout{}, fmt.Errorf("checker: 32X FrameState type must not be nil")
	}
	if maxBytes == 0 {
		maxBytes = DefaultMaxFrameStateBytes
	}
	var fields []FrameFieldLayout
	size, align, err := layoutFrameType(t, "", 0, &fields, true)
	if err != nil {
		return FrameLayout{}, err
	}
	if size > maxBytes {
		return FrameLayout{}, fmt.Errorf(
			"checker: 32X FrameState %s is %d bytes on SH-2, exceeding %d-byte limit (+%d bytes over)",
			t.String(), size, maxBytes, size-maxBytes,
		)
	}
	return FrameLayout{
		TypeName: t.String(),
		Size:     size,
		Align:    align,
		Fields:   fields,
	}, nil
}

func isS32XPkgPath(pkgPath string) bool {
	return pkgPath == "github.com/danicat/chibiten/s32x" || strings.HasSuffix(pkgPath, "/chibiten/s32x")
}

func isHW32XPkgPath(pkgPath string) bool {
	return pkgPath == "github.com/danicat/chibiten/hw/32x" ||
		strings.HasSuffix(pkgPath, "/chibiten/hw/32x") ||
		pkgPath == "github.com/danicat/chibiten/internal/hal/m32x" ||
		strings.HasSuffix(pkgPath, "/chibiten/internal/hal/m32x")
}

func resolveS32XRunIdent(pkg *packages.Package, call *ast.CallExpr) (*types.Func, *ast.Ident) {
	if pkg == nil || pkg.TypesInfo == nil || call == nil {
		return nil, nil
	}
	fun := unwrapParen(call.Fun)
	switch ex := fun.(type) {
	case *ast.IndexExpr:
		fun = unwrapParen(ex.X)
	case *ast.IndexListExpr:
		fun = unwrapParen(ex.X)
	}
	var id *ast.Ident
	switch ex := fun.(type) {
	case *ast.Ident:
		id = ex
	case *ast.SelectorExpr:
		if pkg.TypesInfo.Selections[ex] == nil {
			id = ex.Sel
		}
	}
	if id == nil {
		return nil, nil
	}
	fn, ok := pkg.TypesInfo.Uses[id].(*types.Func)
	if !ok || fn == nil || fn.Pkg() == nil || !isS32XPkgPath(fn.Pkg().Path()) {
		return nil, nil
	}
	switch fn.Name() {
	case "Run", "RunMain", "RunMaster", "RunSlave", "NewHeadlessRunner":
		return fn, id
	default:
		return nil, nil
	}
}

func evalConstUint64(pkg *packages.Package, expr ast.Expr) (uint64, bool) {
	if pkg == nil || pkg.TypesInfo == nil || expr == nil {
		return 0, false
	}
	tv, ok := pkg.TypesInfo.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	v, exact := constant.Uint64Val(tv.Value)
	return v, exact
}

func (c *checkerState) checkS32XRunCall(pkg *packages.Package, caller *types.Func, call *ast.CallExpr, callee *types.Func) {
	if len(call.Args) != 2 || call.Ellipsis.IsValid() {
		c.addDiag(pkg.Fset, call.Pos(), CHB040, fmt.Sprintf("s32x.%s expects 2 arguments (cfg, app)", callee.Name()))
		return
	}
	_, instIdent := resolveS32XRunIdent(pkg, call)
	if instIdent != nil {
		if inst, ok := pkg.TypesInfo.Instances[instIdent]; ok && inst.TypeArgs != nil && inst.TypeArgs.Len() >= 1 {
			ft := inst.TypeArgs.At(0)
			layout, err := Check32XFrameStateType(ft, 0)
			if err != nil {
				c.addDiag(pkg.Fset, call.Pos(), CHB060, err.Error())
			} else if layout.Size > 0 {
				c.addDiag(pkg.Fset, call.Pos(), CHB060,
					fmt.Sprintf("console s32x.%s does not yet transport non-empty FrameState %s (%d bytes) across 68K/SH-2; use struct{} with COMM4..7 payloads and uncached 0x26xxxxxx mailboxes",
						callee.Name(), ft.String(), layout.Size))
			}
		}
	}
	appT := pkg.TypesInfo.TypeOf(call.Args[1])
	if appT == nil {
		return
	}
	if _, isIface := appT.Underlying().(*types.Interface); isIface {
		c.addDiag(pkg.Fset, call.Args[1].Pos(), CHB040, fmt.Sprintf("s32x.%s requires a concrete app implementation (got interface %s)", callee.Name(), appT.String()))
		return
	}
	if caller != nil {
		pos := pkg.Fset.Position(call.Pos())
		var methods []string
		switch callee.Name() {
		case "RunMain":
			methods = []string{"Init", "Update", "Draw"}
		case "RunMaster", "RunSlave":
			methods = []string{"Init", "Render"}
		}
		for _, mName := range methods {
			if obj, _, _ := types.LookupFieldOrMethod(appT, true, pkg.Types, mName); obj != nil {
				if fn, ok := obj.(*types.Func); ok {
					c.res.CallGraph[caller] = append(c.res.CallGraph[caller], callEdge{Callee: fn, Pos: pos})
				}
			}
		}
	}
}

// sets32XRVBit reports whether a big-endian 68000 MMIO write sets RV (bit 0 of
// the 16-bit RegDREQCtrl register at 0xA15106, i.e., low byte 0xA15107 bit 0).
func sets32XRVBit(writeName string, addr, val uint64) bool {
	switch writeName {
	case "Write16":
		return addr == s32xRegDREQCtrl && (val&1) != 0
	case "Write8":
		return addr == s32xRegDREQCtrl+1 && (val&1) != 0
	case "Write32":
		return (addr == s32xRegDREQCtrl && (val&(1<<16)) != 0) ||
			(addr == s32xRegDREQCtrl-2 && (val&1) != 0)
	default:
		return false
	}
}

// checkS32XCoherencyCall statically catches Sega 32X cache-coherency and RV=1 hazards:
//  1. Writing RV=1 (bit 0) to RegDREQCtrl (0xA15106), which stalls both SH-2 CPUs.
//  2. Passing a cached SDRAM address (0x06xxxxxx) or non-16-byte-aligned address
//     to NewSharedMailbox / ValidateUncachedMailbox.
//  3. Raw reg.Read*/Write* targeting cached SDRAM (0x06xxxxxx) instead of uncached 0x26xxxxxx.
func (c *checkerState) checkS32XCoherencyCall(pkg *packages.Package, call *ast.CallExpr, callee *types.Func) {
	if callee == nil || callee.Pkg() == nil {
		return
	}
	pkgPath := callee.Pkg().Path()

	if isRegPkg(pkgPath) {
		switch callee.Name() {
		case "Write8", "Write16", "Write32":
			if len(call.Args) >= 2 {
				if addr, ok := evalConstUint64(pkg, call.Args[0]); ok {
					if val, okVal := evalConstUint64(pkg, call.Args[1]); okVal && sets32XRVBit(callee.Name(), addr, val) {
						c.addDiag(pkg.Fset, call.Pos(), CHB060,
							"setting RV=1 on RegDREQCtrl (0xA15106) stalls both SH-2 CPUs during gameplay; keep RV=0 and stream via DREQ FIFO")
					}
					if addr >= s32xSDRAMCachedStart && addr < s32xSDRAMCachedEnd {
						c.addDiag(pkg.Fset, call.Pos(), CHB060,
							fmt.Sprintf("raw MMIO %s to cached SH-2 SDRAM 0x%08X risks cache incoherency; use uncached 0x%08X (0x26xxxxxx) for shared mailboxes",
								callee.Name(), addr, s32xSDRAMUncachedStart|(addr-s32xSDRAMCachedStart)))
					}
				}
			}
		case "Read8", "Read16", "Read32":
			if len(call.Args) >= 1 {
				if addr, ok := evalConstUint64(pkg, call.Args[0]); ok && addr >= s32xSDRAMCachedStart && addr < s32xSDRAMCachedEnd {
					c.addDiag(pkg.Fset, call.Pos(), CHB060,
						fmt.Sprintf("raw MMIO %s from cached SH-2 SDRAM 0x%08X risks reading stale cache lines; use uncached 0x%08X (0x26xxxxxx) or call dma.Invalidate",
							callee.Name(), addr, s32xSDRAMUncachedStart|(addr-s32xSDRAMCachedStart)))
				}
			}
		}
		return
	}

	if isHW32XPkgPath(pkgPath) && (callee.Name() == "NewSharedMailbox" || callee.Name() == "ValidateUncachedMailbox") {
		if len(call.Args) >= 1 {
			if addr, ok := evalConstUint64(pkg, call.Args[0]); ok {
				if addr < s32xSDRAMUncachedStart || addr >= s32xSDRAMUncachedEnd {
					c.addDiag(pkg.Fset, call.Pos(), CHB060,
						fmt.Sprintf("%s address 0x%08X must reside in uncached SH-2 SDRAM (0x26000000..0x2603FFFF)", callee.Name(), addr))
				} else if (addr & (s32xCacheLineBytes - 1)) != 0 {
					c.addDiag(pkg.Fset, call.Pos(), CHB060,
						fmt.Sprintf("%s address 0x%08X must be 16-byte cache-line aligned", callee.Name(), addr))
				}
			}
		}
	}
}
