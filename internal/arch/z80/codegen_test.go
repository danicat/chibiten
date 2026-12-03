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

package z80_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/arch/z80"
	"github.com/danicat/chibiten/internal/ir"
)

func compileGoToZ80(t *testing.T, src string) *z80.LinkedImage {
	t.Helper()
	dir := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(wd)))
	if err := os.WriteFile(filepath.Join(dir, "go.mod"),
		[]byte("module z80test\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => "+repoRoot+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
			packages.NeedImports | packages.NeedModule,
		Dir:        dir,
		BuildFlags: []string{"-tags=chibiten_md"},
	}
	pkgs, err := packages.Load(cfg, ".")
	if err != nil {
		t.Fatalf("packages.Load: %v", err)
	}
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			t.Fatalf("package error: %v", p.Errors[0])
		}
	}
	prog, err := ir.LowerPackages(ir.LowerConfig{
		Target: "z80",
		Dir:    dir,
	}, pkgs)
	if err != nil {
		t.Fatalf("ir.LowerPackages(z80): %v", err)
	}
	if err := ir.OptimizeProgram(prog); err != nil {
		t.Fatalf("ir.OptimizeProgram: %v", err)
	}
	cu, err := z80.CompileUnit(prog.Units[0])
	if err != nil {
		t.Fatalf("z80.CompileUnit: %v", err)
	}
	img, err := z80.Link(cu)
	if err != nil {
		t.Fatalf("z80.Link: %v", err)
	}
	return img
}

func TestZ80ArithLoopsStructsSwitchAndMMIO(t *testing.T) {
	src := `package main

import "github.com/danicat/chibiten/hw/z80"

type Chan struct {
	Note uint8
	Freq uint16
	Acc  int32
}

var chans [3]Chan
var lut = [4]uint16{0x0280, 0x0300, 0x0380, 0x0400}

func sumDiv(a, b int16) (int16, int16) {
	return a / b, a % b
}

func compute32(tempo uint32) uint32 {
	// Mirrors YM2612 Timer B tempo math: (((0x5B8D80 / (tempo * 48)) * 104) / 3000)
	t := (uint32(0x5B8D80) / (tempo * 48)) * 104
	return t / 3000
}

func main() {
	// 1. Test struct array indexing + read-only uint16 LUT + loop.
	var acc uint16
	for i := uint8(0); i < 3; i++ {
		chans[i].Note = i + 10
		chans[i].Freq = lut[i] + uint16(i)*16
		acc += chans[i].Freq
	}

	// 2. Test signed 16-bit multi-return div/mod.
	q, r := sumDiv(-100, 7)

	// 3. Test 32-bit multiply & divide (Timer B tempo formula for tempo=0x70=112).
	tb := compute32(112)

	// 4. Test switch + MMIO writes to YM2612 (0x4000/0x4001), PSG (0x7F11), and 68K ROM bank 0x1E.
	for k := uint8(0); k < 3; k++ {
		switch k {
		case 0:
			z80.YMWrite(0, 0x26, uint8(256-tb))
		case 1:
			z80.PSGWrite(0x9F)
		case 2:
			z80.SetDataBank(0x1E)
			m0 := z80.ReadData8(0x0014)
			z80.StoreByte(8, m0)
		}
	}

	// 5. Write results to shared host<->worker memory at 0x1F00..0x1F07.
	z80.StoreByte(0, uint8(acc))
	z80.StoreByte(1, uint8(acc>>8))
	z80.StoreByte(2, uint8(q))
	z80.StoreByte(3, uint8(r))
	z80.StoreByte(4, uint8(tb))
	z80.StoreByte(5, chans[2].Note)
	panic("done")
}
`
	img := compileGoToZ80(t, src)
	t.Logf("Compiled Z80 binary: %d bytes (code=%d rodata=%d data=%d bss=%d)",
		len(img.Binary), img.RodataBase-img.CodeBase, img.DataBase-img.RodataBase,
		img.BSSBase-img.DataBase, img.BSSEnd-img.BSSBase)

	// Prepare fake 68K ROM with 'M' at bank 0x1E offset 0x0014 (0x0F0014).
	rom68k := make([]byte, 0x100000)
	rom68k[0x1E*0x8000+0x0014] = 'M'

	sim := newZ80Sim(img.Binary, rom68k)
	sim.runUntilHalt(t, 200000)

	gotAcc := binary.LittleEndian.Uint16(sim.RAM[0x1F00:0x1F02])
	wantAcc := uint16(0x0280 + (0x0300 + 16) + (0x0380 + 32))
	if gotAcc != wantAcc {
		t.Fatalf("acc = 0x%04X, want 0x%04X", gotAcc, wantAcc)
	}
	gotQ := int8(sim.RAM[0x1F02])
	gotR := int8(sim.RAM[0x1F03])
	if gotQ != -14 || gotR != -2 {
		t.Fatalf("sumDiv(-100, 7) = (%d, %d), want (-14, -2)", gotQ, gotR)
	}
	// (((0x5B8D80 / (112 * 48)) * 104) / 3000) = ((6000000 / 5376) * 104) / 3000 = (1116 * 104) / 3000 = 38
	gotTB := sim.RAM[0x1F04]
	if gotTB != 38 {
		t.Fatalf("compute32(112) = %d, want 38", gotTB)
	}
	if sim.RAM[0x1F05] != 12 {
		t.Fatalf("chans[2].Note = %d, want 12", sim.RAM[0x1F05])
	}
	if sim.RAM[0x1F08] != 'M' {
		t.Fatalf("68K ROM bank 0x1E read = 0x%02X, want 'M' (0x4D)", sim.RAM[0x1F08])
	}
	if len(sim.YMWrites) != 1 || sim.YMWrites[0].Part != 0 || sim.YMWrites[0].Reg != 0x26 || sim.YMWrites[0].Val != byte(256-38) {
		t.Fatalf("ymWrites = %+v, want [{Part:0 Reg:0x26 Val:%d}]", sim.YMWrites, 256-38)
	}
	if len(sim.PSGWrites) != 1 || sim.PSGWrites[0] != 0x9F {
		t.Fatalf("psgWrites = %v, want [0x9F]", sim.PSGWrites)
	}
}

func TestZ80Dynamic32BitMathAndComparisons(t *testing.T) {
	src := `package main

import "github.com/danicat/chibiten/hw/z80"

func writeU32(off uint8, v uint32) {
	z80.StoreByte(off+0, uint8(v))
	z80.StoreByte(off+1, uint8(v>>8))
	z80.StoreByte(off+2, uint8(v>>16))
	z80.StoreByte(off+3, uint8(v>>24))
}

func main() {
	// Read dynamic tempo from shared[0] (112) so nothing constant-folds!
	tempo := uint32(z80.LoadByte(0))
	denom := tempo * 48
	quot := uint32(0x5B8D80) / denom
	prod := quot * 104
	tb := prod / 3000

	// Signed 32-bit division & modulo with negative values.
	neg := -int32(tempo) * 1000
	sq := neg / 37
	sr := neg % 37

	// 32-bit shifts & signed/unsigned comparisons.
	var flags uint8
	if neg < 0 {
		flags |= 1
	}
	if int32(tempo) > neg {
		flags |= 2
	}
	if uint32(0x80000000) > uint32(1) {
		flags |= 4
	}
	if (neg >> 4) == -7000 {
		flags |= 8
	}

	writeU32(4, tb)
	writeU32(8, uint32(sq))
	writeU32(12, uint32(sr))
	z80.StoreByte(16, flags)
	panic("done")
}
`
	img := compileGoToZ80(t, src)
	t.Logf("32-bit math Z80 binary: %d bytes", len(img.Binary))
	sim := newZ80Sim(img.Binary, nil)
	sim.RAM[0x1F00] = 112 // dynamic input
	sim.runUntilHalt(t, 400000)

	gotTB := binary.LittleEndian.Uint32(sim.RAM[0x1F04:0x1F08])
	gotSQ := int32(binary.LittleEndian.Uint32(sim.RAM[0x1F08:0x1F0C]))
	gotSR := int32(binary.LittleEndian.Uint32(sim.RAM[0x1F0C:0x1F10]))
	gotFlags := sim.RAM[0x1F10]

	if gotTB != 38 {
		t.Fatalf("dynamic tb = %d, want 38", gotTB)
	}
	wantSQ := int32(-112000) / 37
	wantSR := int32(-112000) % 37
	if gotSQ != wantSQ || gotSR != wantSR {
		t.Fatalf("signed 32-bit div/mod = (%d, %d), want (%d, %d)", gotSQ, gotSR, wantSQ, wantSR)
	}
	if gotFlags != 0x0F {
		t.Fatalf("flags = 0x%02X, want 0x0F", gotFlags)
	}
}

func TestZ80CSBDriverBuildSize(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(wd)))
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
			packages.NeedImports | packages.NeedModule,
		Dir:        repoRoot,
		BuildFlags: []string{"-tags=chibiten_md,chibiten_z80"},
	}
	pkgs, err := packages.Load(cfg, "./audio/csb/cmd/csbz80")
	if err != nil {
		t.Fatal(err)
	}
	prog, err := ir.LowerPackages(ir.LowerConfig{Target: "z80", Dir: repoRoot}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if err := ir.OptimizeProgram(prog); err != nil {
		t.Fatal(err)
	}
	cu, err := z80.CompileUnit(prog.Units[0])
	if err != nil {
		t.Fatal(err)
	}
	for i, fn := range prog.Units[0].Funcs {
		s, ok := cu.Symbols[fn.Name]
		if !ok {
			continue
		}
		end := uint16(len(cu.Code))
		for j := i + 1; j < len(prog.Units[0].Funcs); j++ {
			if ns, nok := cu.Symbols[prog.Units[0].Funcs[j].Name]; nok {
				end = ns.Offset
				break
			}
		}
		if end > s.Offset && end-s.Offset >= 40 {
			t.Logf("%5d B  %s", end-s.Offset, fn.Name)
		}
	}
	t.Logf("TOTAL code=%d rodata=%d data=%d bss=%d stack=%d", len(cu.Code), len(cu.Rodata), len(cu.Data), cu.BSSSize, cu.StackBytes)
	if _, hasMul16 := cu.Symbols["__z80_mul16"]; hasMul16 {
		t.Fatalf("audio/csb unexpectedly emitted __z80_mul16; constant strides should decompose to shifts+adds")
	}
	img, err := z80.Link(cu)
	if err != nil {
		t.Fatalf("Link failed: %v", err)
	}
	t.Logf("LINKED Z80 binary: %d / %d bytes", len(img.Binary), z80.InitialSP)
	if len(img.Binary) > int(z80.InitialSP) {
		t.Fatalf("audio/csb linked Z80 binary %d B exceeds stack boundary %d B", len(img.Binary), z80.InitialSP)
	}
}

func TestZ80DenseSwitchTableAndOutliers(t *testing.T) {
	src := `package main

import "github.com/danicat/chibiten/hw/z80"

func dispatch(op uint8) uint8 {
	switch op {
	case 0x20:
		return 101
	case 0x90:
		return 10
	case 0x91:
		return 11
	case 0x92:
		return 12
	case 0x93:
		return 13
	case 0x94:
		return 14
	case 0x95:
		return 15
	case 0x96:
		return 16
	case 0x97:
		return 17
	case 0x98:
		return 18
	case 0x99:
		return 19
	case 0x9A:
		return 20
	case 0x9B:
		return 21
	case 0xFF:
		return 202
	default:
		return 99
	}
}

var inputs = [18]uint8{
	0x00, 0x20, 0x8F,
	0x90, 0x91, 0x92, 0x93, 0x94, 0x95, 0x96, 0x97, 0x98, 0x99, 0x9A, 0x9B,
	0x9C, 0xFE, 0xFF,
}

func main() {
	for i := uint8(0); i < 18; i++ {
		z80.StoreByte(i, dispatch(inputs[i]))
	}
	panic("done")
}
`
	img := compileGoToZ80(t, src)
	if _, ok := img.Symbols["__z80_switch8"]; !ok {
		t.Fatalf("expected dense 12-case switch to emit __z80_switch8 helper")
	}
	sim := newZ80Sim(img.Binary, nil)
	sim.runUntilHalt(t, 50000)

	want := []byte{
		99, 101, 99,
		10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21,
		99, 99, 202,
	}
	for i, w := range want {
		if got := sim.RAM[0x1F00+i]; got != w {
			t.Fatalf("dispatch(inputs[%d]) = %d, want %d", i, got, w)
		}
	}
}

func TestZ80DensityPeepholesAndEdgeCases(t *testing.T) {
	src := `package main

import "github.com/danicat/chibiten/hw/z80"

type BigRec struct {
	Data [16]uint8
}

type Frame4 struct {
	A uint16
	B uint8
	C uint8
}

type State struct {
	Flags uint8
	Cnt   uint8
	Pair0 uint8
	Pair1 uint8
	Sub   [4]uint8
}

var (
	st     State
	dstRec BigRec
	srcRec BigRec
	u8Lut  = [8]uint8{3, 7, 11, 15, 19, 23, 27, 31}
	u16Lut = [8]uint16{0x0101, 0x0202, 0x0303, 0x0404, 0x0505, 0x0606, 0x0707, 0x0808}
	frames [4]Frame4
	acc    uint8
)

//go:noinline
func hotBump(v uint8) uint8 {
	acc += v
	return acc
}

//go:noinline
func sum3Stack(a, b, c uint8) uint8 {
	return a + b*2 + c*3
}

//go:noinline
func callStackThenRet(x uint8) uint8 {
	// Non-fastcall 3-arg call cleans up pushed stack args with POP BC before RET:
	// tailCallThroughPopBC must NOT rewrite this into POP BC; JP sum3Stack!
	return sum3Stack(x, x+1, x+2)
}

//go:noinline
func fastTailTarget(a, b uint8) uint8 {
	return a ^ b
}

//go:noinline
func fastTailCaller(x uint8) uint8 {
	y := hotBump(x)
	return fastTailTarget(y, x+5)
}

//go:noinline
func boolAndOr(a, b, c uint8) bool {
	return (a == 1 && b == 2) || (c == 3 && !(a == 9))
}

//go:noinline
func cmpEdges(s int8, u uint8, w uint16) uint8 {
	var bits uint8
	if s < 0 {
		bits |= 1
	}
	if s >= 0 {
		bits |= 2
	}
	if u > 0 {
		bits |= 4
	}
	if u <= 0 {
		bits |= 8
	}
	if u >= 0x80 {
		bits |= 16
	}
	if w > 0 {
		bits |= 32
	}
	if w <= 0 {
		bits |= 64
	}
	return bits
}

//go:noinline
func copyWithLiveCrossLDIR(tag uint8, idx uint8) uint8 {
	// LDIR clobbers BC, so tag must survive across the 16-byte struct copy.
	srcRec.Data[0] = tag + 1
	srcRec.Data[15] = idx + 2
	dstRec = srcRec
	return tag + dstRec.Data[0] + dstRec.Data[15]
}

//go:noinline
func packAndTrunc(a, b uint16) (uint8, uint16) {
	diff := a - b
	lo := uint8(diff) // dead high byte of diff exercises dead IX store deletion
	packed := (uint16(lo) << 8) | uint16(uint8(b))
	return lo, packed
}

func main() {
	// Exercise hot-call RST promotion (>= 4 calls to hotBump + >= 4 YMWrite(0,...)).
	_ = hotBump(1)
	_ = hotBump(2)
	_ = hotBump(3)
	_ = hotBump(4)
	z80.YMWrite(0, 0x22, 0x00)
	z80.YMWrite(0, 0x24, 0x01)
	z80.YMWrite(0, 0x25, 0x02)
	z80.YMWrite(0, 0x26, 0x03)

	// 1. Stack-arg call + fastcall tail call.
	z80.StoreByte(0, callStackThenRet(5)) // 5 + 12 + 21 = 38
	z80.StoreByte(1, fastTailCaller(7))   // acc=10+7=17, 17 ^ 12 = 29

	// 2. Boolean-phi short-circuit + bool_not.
	var bmask uint8
	if boolAndOr(1, 2, 0) {
		bmask |= 1
	}
	if boolAndOr(1, 0, 0) {
		bmask |= 2
	}
	if boolAndOr(0, 0, 3) {
		bmask |= 4
	}
	if boolAndOr(9, 0, 3) {
		bmask |= 8
	}
	z80.StoreByte(2, bmask) // 1 | 4 = 5

	// 3. Signed/unsigned compare boundary values.
	z80.StoreByte(3, cmpEdges(-128, 0, 0))       // s<0(1) | u<=0(8) | w<=0(64) = 73
	z80.StoreByte(4, cmpEdges(-1, 1, 1))         // s<0(1) | u>0(4) | w>0(32) = 37
	z80.StoreByte(5, cmpEdges(0, 0x7F, 0x7FFF))  // s>=0(2) | u>0(4) | w>0(32) = 38
	z80.StoreByte(6, cmpEdges(127, 0x80, 0x8000)) // s>=0(2) | u>0(4) | u>=80(16) | w>0(32) = 54
	z80.StoreByte(7, cmpEdges(1, 0xFF, 0xFFFF))  // 54

	// 4. LDIR BC-clobber preservation.
	z80.StoreByte(8, copyWithLiveCrossLDIR(10, 4)) // 10 + 11 + 6 = 27

	// 5. Global RMW (SET/RES/INC/DEC (HL) + DEC zero reuse) + adjacent copy + u8>>2.
	st.Flags |= 0x40
	st.Flags &= ^uint8(0x04)
	st.Cnt = 2
	st.Cnt--
	var zhit uint8
	if st.Cnt == 0 {
		zhit |= 1
	}
	st.Cnt--
	if st.Cnt == 0 {
		zhit |= 2
	}
	st.Pair0 = 0xAB
	st.Pair1 = 0xCD
	st.Sub[0] = st.Pair0
	st.Sub[1] = st.Pair1
	z80.StoreByte(9, st.Flags)       // 0x40
	z80.StoreByte(10, zhit)          // 2
	z80.StoreByte(11, st.Sub[0])     // 0xAB
	z80.StoreByte(12, st.Sub[1])     // 0xCD
	z80.StoreByte(13, uint8(0xF3)>>2) // 0x3C

	// 6. Page-local noPageCross indexing (stride 1, 2, 4 + subarray inside struct).
	var sum16 uint16
	for i := uint8(0); i < 4; i++ {
		st.Sub[i] = u8Lut[i+2]
		frames[i].A = u16Lut[i+3]
		frames[i].B = st.Sub[i]
		frames[i].C = i
		sum16 += frames[i].A + uint16(frames[i].B)
	}
	// frames[0..3].A = 0x0404+0x0505+0x0606+0x0707 = 0x1616
	// frames[0..3].B = 11+15+19+23 = 68 (0x44) => sum16 = 0x165A
	z80.StoreByte(14, uint8(sum16))
	z80.StoreByte(15, uint8(sum16>>8))

	// 7. Pack + dead high-byte IX store + BIT k test.
	lo, packed := packAndTrunc(0x1234, 0x0110) // diff = 0x1124 -> lo = 0x24, packed = 0x2410
	z80.StoreByte(16, lo)
	z80.StoreByte(17, uint8(packed))
	z80.StoreByte(18, uint8(packed>>8))
	var bitRes uint8
	if (lo & 0x20) != 0 {
		bitRes |= 1
	}
	if (lo & 0x08) != 0 {
		bitRes |= 2
	}
	z80.StoreByte(19, bitRes) // 1
	panic("done")
}
`
	img := compileGoToZ80(t, src)
	// Verify inline __z80_enter at RST 08h (FD E1 = POP IY) and inline __z80_leave_bc at RST 18h (DD F9 = LD SP, IX).
	if img.Binary[0x08] != 0xFD || img.Binary[0x09] != 0xE1 {
		t.Fatalf("expected inline __z80_enter at RST 08h (FD E1), got %02X %02X", img.Binary[0x08], img.Binary[0x09])
	}
	if img.Binary[0x18] != 0xDD || img.Binary[0x19] != 0xF9 {
		t.Fatalf("expected inline __z80_leave_bc at RST 18h (DD F9), got %02X %02X", img.Binary[0x18], img.Binary[0x19])
	}

	sim := newZ80Sim(img.Binary, nil)
	sim.runUntilHalt(t, 100000)

	checks := []struct {
		off  int
		want byte
		name string
	}{
		{0, 38, "callStackThenRet(5)"},
		{1, 29, "fastTailCaller(7)"},
		{2, 5, "boolAndOr mask"},
		{3, 73, "cmpEdges(-128, 0, 0)"},
		{4, 37, "cmpEdges(-1, 1, 1)"},
		{5, 38, "cmpEdges(0, 0x7F, 0x7FFF)"},
		{6, 54, "cmpEdges(127, 0x80, 0x8000)"},
		{7, 54, "cmpEdges(1, 0xFF, 0xFFFF)"},
		{8, 27, "copyWithLiveCrossLDIR"},
		{9, 0x40, "st.Flags RMW"},
		{10, 2, "DEC (HL) zero branch reuse"},
		{11, 0xAB, "adjacent copy byte 0"},
		{12, 0xCD, "adjacent copy byte 1"},
		{13, 0x3C, "u8 >> 2"},
		{14, 0x5A, "noPageCross sum16 lo"},
		{15, 0x16, "noPageCross sum16 hi"},
		{16, 0x24, "packAndTrunc lo"},
		{17, 0x10, "packAndTrunc packed lo"},
		{18, 0x24, "packAndTrunc packed hi"},
		{19, 1, "BIT k test"},
	}
	for _, c := range checks {
		if got := sim.RAM[0x1F00+c.off]; got != c.want {
			t.Errorf("%s (0x1F%02X) = %d (0x%02X), want %d (0x%02X)", c.name, c.off, got, got, c.want, c.want)
		}
	}
	if len(sim.YMWrites) != 4 {
		t.Errorf("expected 4 YM2612 writes, got %d", len(sim.YMWrites))
	}
}

func TestZ80LinkRejectsPageCrossingArray(t *testing.T) {
	cu := &z80.CompiledUnit{
		Code:        make([]byte, 0xBC), // CodeBase(0x40) + 0xBC = 0x00FC -> rodata starts at 0x00FC!
		Rodata:      make([]byte, 8),    // 0x00FC..0x0103 crosses 0x0100 page boundary!
		EntrySymbol: "main",
		Symbols: map[string]z80.SymbolDef{
			"main": {Name: "main", Section: z80.SecCode, Offset: 0},
			"lut":  {Name: "lut", Section: z80.SecRodata, Offset: 0},
		},
		NoPageCross: map[string]uint32{"lut": 8},
	}
	if _, err := z80.Link(cu); err == nil {
		t.Fatalf("expected Link to reject NoPageCross symbol crossing 256-byte boundary")
	}
}
