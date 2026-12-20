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

package ir_test

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/ir"
)

func irTestRepoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func writeIRTestModule(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	goMod := "module containertest\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	for name, src := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func TestLowerContainersAndMathIR(t *testing.T) {
	root := irTestRepoRoot(t)
	dir := writeIRTestModule(t, root, map[string]string{
		"main.go": `package main

import (
	"math"

	"github.com/danicat/chibiten/fixed"
)

var roDense = map[int16]uint16{-1: 11, 0: 22, 2: 33}
var roSparse = map[int32]int32{5: 50, 500: 5000}
var roStr = map[string]uint8{"beta": 2, "alpha": 1}

var sinLUT [16]int16
var diagFixed = fixed.FromFloat(math.Sqrt(2.0) * math.Sin(math.Pi/4.0))

func init() {
	for i := 0; i < 16; i++ {
		sinLUT[i] = int16(math.Round(math.Sin(float64(i)*math.Pi/8.0) * 100.0))
	}
}

var outVal int32

func main() {
	m := make(map[int16]int32, 4)
	m[10] = 100
	v, ok := m[10]
	if ok {
		outVal = v
	}
	delete(m, 10)

	s := make([]int16, 1, 4)
	s = append(s, 7, 9)

	outVal += int32(roDense[-1]) + int32(roSparse[500]) + int32(roStr["alpha"]) + int32(s[2]) + int32(sinLUT[4]) + diagFixed.Int() + int32(len(m))
}
`,
	})

	prog, err := ir.LoadAndLower(ir.LowerConfig{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("LoadAndLower failed: %v", err)
	}

	// Verify map helpers were emitted on demand before optimization inlines __map_len.
	var hasGet, hasSet, hasDel, hasLen bool
	for _, fn := range prog.Units[0].Funcs {
		if strings.HasPrefix(fn.Name, "__map_get_") {
			hasGet = true
		}
		if strings.HasPrefix(fn.Name, "__map_set_") {
			hasSet = true
		}
		if strings.HasPrefix(fn.Name, "__map_del_") {
			hasDel = true
		}
		if fn.Name == "__map_len" {
			hasLen = true
		}
	}
	if !hasGet || !hasSet || !hasDel || !hasLen {
		t.Fatalf("missing expected map helpers: get=%v set=%v del=%v len=%v", hasGet, hasSet, hasDel, hasLen)
	}

	if err := ir.OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram failed: %v", err)
	}
	u := prog.Units[0]

	// Folded init() loop must eliminate init#0 completely and place sinLUT in .rodata!
	for _, fn := range u.InitFuncs {
		if strings.Contains(fn.Name, ".init#") {
			t.Fatalf("expected folded init() loop not to emit runtime init func, got %s", fn.Name)
		}
	}

	var sinGlobal *ir.Global
	var denseFound, sparseFound, strFound bool
	for _, g := range u.Rodata {
		if strings.HasSuffix(g.Name, ".sinLUT") {
			sinGlobal = g
		}
		if strings.HasPrefix(g.Name, "__rodata.map.") && strings.HasSuffix(g.Name, ".desc") && len(g.InitData) == 24 {
			switch g.InitData[0] {
			case 1:
				denseFound = true
			case 2:
				if len(g.Relocs) == 2 && strings.Contains(g.Relocs[0].Target, ".keys") {
					if binary.BigEndian.Uint16(g.InitData[4:6]) == 2 {
						sparseFound = true
						strFound = true
					}
				}
			}
		}
	}
	if sinGlobal == nil || sinGlobal.Segment() != ir.SegRodata {
		t.Fatalf("expected sinLUT in .rodata, got %+v", sinGlobal)
	}
	// sinLUT[4] = round(sin(4*pi/8)*100) = 100.
	gotSin4 := int16(binary.BigEndian.Uint16(sinGlobal.InitData[4*2 : 4*2+2]))
	if gotSin4 != 100 {
		t.Fatalf("sinLUT[4] = %d, want 100", gotSin4)
	}
	if !denseFound || !sparseFound || !strFound {
		t.Fatalf("missing RO map descriptors: dense=%v sparse=%v str=%v", denseFound, sparseFound, strFound)
	}
}

func rspPkt(payload string) string {
	var sum byte
	for i := 0; i < len(payload); i++ {
		sum += payload[i]
	}
	return "$" + payload + "#" + string([]byte{hexDigit(sum >> 4), hexDigit(sum & 0xF)})
}

func hexDigit(b byte) byte {
	if b < 10 {
		return '0' + b
	}
	return 'a' + (b - 10)
}

func readBlastEmRSP(r *bufio.Reader, timeout time.Duration) (string, error) {
	type res struct {
		pkt string
		err error
	}
	ch := make(chan res, 1)
	go func() {
		for {
			b, err := r.ReadByte()
			if err != nil {
				ch <- res{"", err}
				return
			}
			if b == '+' || b == '-' {
				continue
			}
			if b == '$' {
				body, err := r.ReadString('#')
				if err != nil {
					ch <- res{"", err}
					return
				}
				var csum [2]byte
				if _, err := io.ReadFull(r, csum[:]); err != nil {
					ch <- res{"", err}
					return
				}
				ch <- res{strings.TrimSuffix(body, "#"), nil}
				return
			}
		}
	}()
	select {
	case out := <-ch:
		return out.pkt, out.err
	case <-time.After(timeout):
		return "", fmt.Errorf("timeout waiting for BlastEm RSP packet")
	}
}

func runBlastEmROM(t *testing.T, src string, memAddr uint32, memBytes int) (wram []byte, trapped bool) {
	t.Helper()
	root := irTestRepoRoot(t)
	dir, err := os.MkdirTemp(root, ".testpkg-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(dir)
	})
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write main.go: %v", err)
	}
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    dir,
		Title:  "CONTAINER TEST",
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build failed: %v", err)
	}

	if testing.Short() {
		t.Skip("skipping BlastEm emulator verification in -short mode")
	}
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		t.Fatalf("blastem is required on PATH: %v", err)
	}
	romPath := filepath.Join(t.TempDir(), "test.md")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatalf("write ROM: %v", err)
	}

	haltSeq := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00}
	haltOff := bytes.Index(res.ROM[0x200:], haltSeq)
	if haltOff < 6 {
		t.Fatal("missing halt loop in boot stub")
	}
	haltPC := uint32(0x200 + haltOff)
	jsrIdx := 0x200 + haltOff - 6
	entryAddr := binary.BigEndian.Uint32(res.ROM[jsrIdx+2 : jsrIdx+6])
	codeBase := entryAddr - res.CompiledUnit.EntryOffset

	trapSym, hasTrap := res.CompiledUnit.Symbols["__rt_trap"]
	if !hasTrap {
		t.Fatal("missing __rt_trap symbol")
	}
	trapPC := codeBase + trapSym.Offset

	cmd := exec.Command(blastemPath, "-b", "10", "-D", romPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	rd := bufio.NewReader(stdout)
	send := func(pkt string) string {
		t.Helper()
		if _, err := io.WriteString(stdin, rspPkt(pkt)); err != nil {
			t.Fatal(err)
		}
		rep, err := readBlastEmRSP(rd, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}

	if rep := send(fmt.Sprintf("Z0,%x,2", haltPC)); rep != "OK" {
		t.Fatalf("Z0 haltPC reply = %q", rep)
	}
	if rep := send(fmt.Sprintf("Z0,%x,2", trapPC)); rep != "OK" {
		t.Fatalf("Z0 trapPC reply = %q", rep)
	}
	if rep := send("c"); !strings.HasPrefix(rep, "S") && !strings.HasPrefix(rep, "T") {
		t.Fatalf("continue reply = %q", rep)
	}
	regsHex := send("g")
	var pc uint32
	if len(regsHex) >= 18*8 {
		_, _ = fmt.Sscanf(regsHex[17*8:18*8], "%x", &pc)
	}
	if pc == trapPC {
		trapped = true
	} else if memBytes > 0 {
		memHex := send(fmt.Sprintf("m%x,%x", memAddr, memBytes))
		wram = make([]byte, memBytes)
		for i := 0; i < memBytes; i++ {
			var b byte
			_, _ = fmt.Sscanf(memHex[i*2:i*2+2], "%02x", &b)
			wram[i] = b
		}
	}

	_, _ = io.WriteString(stdin, rspPkt("k"))
	_ = stdin.Close()
	_ = cmd.Wait()
	return wram, trapped
}

func TestExecContainersAndMathOnM68k(t *testing.T) {
	src := `package main

import (
	"math"

	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/internal/hal/reg"
)

type Pair struct {
	A int16
	B int16
}

// Dense RO map (kind=1).
var roDense = map[int16]uint16{
	-3: 100,
	0:  200,
	4:  300,
}

// Sparse RO map > 8 entries -> binary search (kind=2).
var roSparseBig = map[int32]int32{
	10:   1,
	50:   2,
	120:  3,
	300:  4,
	700:  5,
	1200: 6,
	2500: 7,
	4000: 8,
	8000: 9,
	9999: 10,
}

// String RO map > 8 entries -> binary search (kind=2).
var roStrMap = map[string]uint32{
	"ant":   1,
	"bat":   2,
	"cat":   3,
	"dog":   4,
	"eel":   5,
	"fox":   6,
	"gnu":   7,
	"hen":   8,
	"ibis":  9,
	"jay":   10,
}

var sinLUT [64]int16

func init() {
	for i := 0; i < 64; i++ {
		sinLUT[i] = int16(math.Round(math.Sin(float64(i)*2.0*math.Pi/64.0) * 127.0))
	}
}

func main() {
	// 1. RO dense map lookup + miss + range.
	vHit, okHit := roDense[-3]
	vMiss, okMiss := roDense[2]
	var denseSum uint32
	for k, v := range roDense {
		denseSum += uint32(int32(k)+10) + uint32(v)
	}
	res0 := uint32(vHit) + uint32(vMiss) + denseSum
	if okHit && !okMiss {
		res0 += 1000
	}

	// 2. RO sparse binary search + RO string binary search + range.
	sHit := roSparseBig[4000] + roSparseBig[10] + roSparseBig[9999]
	_, sMiss := roSparseBig[500]
	var strSum uint32
	for _, sv := range roStrMap {
		strSum += sv
	}
	res1 := uint32(sHit) + roStrMap["fox"] + roStrMap["missing"] + strSum
	if !sMiss {
		res1 += 100
	}

	// 3. Mutable map: insert up to capacity, overwrite at full capacity, delete (Robin Hood backward shift), re-insert, range, len.
	m := make(map[int16]int32, 6)
	m[1] = 10
	m[2] = 20
	m[17] = 170 // shares/probes near 1 in cap2=16
	m[33] = 330
	m[49] = 490
	m[65] = 650
	// Map is now at maxLen=6. Overwriting an existing key must succeed without trapping.
	m[33] = 333
	// Delete middle key and verify subsequent keys remain reachable.
	delete(m, 17)
	delete(m, 999) // non-existent delete is no-op
	v33, ok33 := m[33]
	v49, ok49 := m[49]
	v17, ok17 := m[17]
	m[81] = 810
	var mutSum int32
	for mk, mv := range m {
		mutSum += int32(mk) + mv
	}
	res2 := uint32(v33 + v49 + v17 + mutSum + int32(len(m)))
	if ok33 && ok49 && !ok17 {
		res2 += 1
	}

	// 4. Mutable string map with struct values.
	sm := make(map[string]Pair, 4)
	sm["hp"] = Pair{A: 100, B: 200}
	sm["mp"] = Pair{A: 50, B: 60}
	sm["hp"] = Pair{A: 120, B: 220}
	delete(sm, "mp")
	hp, okHP := sm["hp"]
	_, okMP := sm["mp"]
	res3 := uint32(hp.A + hp.B + int16(len(sm)))
	if okHP && !okMP {
		res3 += 1000
	}

	// 5. Fixed-capacity slice + dynamic len + append.
	dynLen := int32(2)
	sl := make([]int16, dynLen, 6)
	sl[0] = 5
	sl[1] = 6
	sl = append(sl, 7, 8)
	extra := []int16{9, 10}
	sl = append(sl, extra...)
	var slSum int32
	for _, x := range sl {
		slSum += int32(x)
	}
	res4 := uint32(slSum) + uint32(len(sl))*100 + uint32(cap(sl))*1000

	// 6. Folded math.Sin LUT + fixed.FromFloat(math.Sqrt) + int16(math.Round).
	// sinLUT[16] = 127 (sin(pi/2)*127), sinLUT[48] = -127, fixed.FromFloat(math.Sqrt(9)) = 3, round = 42.
	f3 := fixed.FromFloat(math.Sqrt(9.0))
	r42 := int16(math.Round(math.Cos(0.0) * 42.0))
	res5 := uint32(int32(sinLUT[16]) - int32(sinLUT[48]) + f3.Int() + int32(r42))

	reg.Write32(0x00FF0200, res0)
	reg.Write32(0x00FF0204, res1)
	reg.Write32(0x00FF0208, res2)
	reg.Write32(0x00FF020C, res3)
	reg.Write32(0x00FF0210, res4)
	reg.Write32(0x00FF0214, res5)
}
`

	wram, trapped := runBlastEmROM(t, src, 0x00FF0200, 24)
	if trapped {
		t.Fatal("unexpected runtime trap in TestExecContainersAndMathOnM68k")
	}

	got := make([]uint32, 6)
	for i := range got {
		got[i] = binary.BigEndian.Uint32(wram[i*4 : i*4+4])
	}

	// res0: vHit(100) + vMiss(0) + denseSum((7+100)+(10+200)+(14+300)=631) + 1000 = 1731
	// res1: sHit(8+1+10=19) + fox(6) + missing(0) + strSum(55) + 100 = 180
	// res2: v33(333) + v49(490) + v17(0) + mutSum((1+10)+(2+20)+(33+333)+(49+490)+(65+650)+(81+810)=2544) + len(6) + 1 = 3374
	// res3: hp(120+220) + len(1) + 1000 = 1341
	// res4: slSum(5+6+7+8+9+10=45) + len(6)*100 + cap(6)*1000 = 6645
	// res5: 127 - (-127) + 3 + 42 = 299
	want := []uint32{1731, 180, 3374, 1341, 6645, 299}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("res[%d] = %d, want %d (all=%v)", i, got[i], want[i], got)
		}
	}
}

func TestExecContainerTrapsOnM68k(t *testing.T) {
	t.Run("map_overflow_trap", func(t *testing.T) {
		src := `package main
func main() {
	m := make(map[int16]int16, 2)
	m[10] = 1
	m[20] = 2
	m[10] = 11 // overwrite at capacity must succeed
	m[30] = 3  // 3rd distinct key must trap!
}
`
		_, trapped := runBlastEmROM(t, src, 0, 0)
		if !trapped {
			t.Fatal("expected map capacity overflow to trap on 68000")
		}
	})

	t.Run("append_overflow_trap", func(t *testing.T) {
		src := `package main
func main() {
	s := make([]int16, 2, 3)
	s = append(s, 9)  // len=3 == cap=3 OK
	s = append(s, 10) // len=4 > cap=3 must trap!
	_ = s
}
`
		_, trapped := runBlastEmROM(t, src, 0, 0)
		if !trapped {
			t.Fatal("expected slice append overflow to trap on 68000")
		}
	})

	t.Run("append_nil_trap", func(t *testing.T) {
		src := `package main
func main() {
	var s []int16
	s = append(s, 1) // nil slice append must trap!
	_ = s
}
`
		_, trapped := runBlastEmROM(t, src, 0, 0)
		if !trapped {
			t.Fatal("expected nil slice append to trap on 68000")
		}
	})
}
