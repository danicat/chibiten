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
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func writeTempModule(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	goMod := "module testgame\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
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

func writeInternalTestPkg(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	dir, err := os.MkdirTemp(root, ".testpkg-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(dir)
	})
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

func assertHasCode(t *testing.T, res *Result, code Code, substr string) {
	t.Helper()
	for _, d := range res.Diagnostics {
		if d.Code == code && (substr == "" || strings.Contains(d.Message, substr)) {
			if d.Pos.Filename == "" || d.Pos.Line <= 0 || d.Pos.Column <= 0 {
				t.Errorf("diagnostic %s missing file:line:col: %+v", code, d.Pos)
			}
			return
		}
	}
	t.Errorf("expected diagnostic %s (%q), got:\n%v", code, substr, res.Err())
}

func TestCheckRepoHALPackages(t *testing.T) {
	root := repoRoot(t)
	res, err := LoadAndCheck(Config{Dir: root},
		"./fixed",
		"./compress",
		"./audio",
		"./input",
		"./sram",
		"./internal/engine",
		"./internal/hal/reg",
		"./internal/hal/dma",
		"./internal/hal/md",
		".",
	)
	if err != nil {
		t.Fatalf("repo HAL/fixed packages failed Strict Hardware Go check:\n%v", err)
	}
	if res.HasErrors() {
		t.Fatalf("unexpected diagnostics: %v", res.Err())
	}
}

func TestCheckValidGameSubset(t *testing.T) {
	root := repoRoot(t)
	dir := writeInternalTestPkg(t, root, map[string]string{
		"main.go": `package main

import (
	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/hal/reg"
)

type Runner interface {
	Step(dx int16) int16
}

type Player struct {
	X fixed.Q16_16
	Y fixed.Q8_8
}

func (p *Player) Step(dx int16) int16 {
	p.X = p.X.Add(fixed.FromInt(int32(dx)))
	return int16(p.X.Int())
}

const (
	gravity = 0.5
	hello   = "CHIBI" + "TEN"
)

var (
	player   Player
	tileBuf  [32]byte
	roBytes  = []byte(hello)
	speed    = fixed.FromFloat(gravity * 3.0)
	halfStep = fixed.FromFloat16(0.5)
)

func applyOp(v int16, fn func(int16) int16) int16 {
	return fn(v)
}

func stepRunner(r Runner, dx int16) int16 {
	return r.Step(dx)
}

func bumpLocal(p *int16) {
	*p += 2
}

func main() {
	var localVal int16 = 4
	bumpLocal(&localVal)
	sliceView := tileBuf[0:16]
	_ = sliceView[0]
	_ = roBytes[0]
	_ = applyOp(localVal, func(x int16) int16 { return x + 1 })
	_ = stepRunner(&player, int16(speed.Int())+halfStep.Int())
	reg.Write16(md.VDPControl, 0x8F02)
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("expected valid Strict Hardware Go program to pass, got:\n%v", err)
	}
	if res.EstWRAMBytes == 0 {
		t.Fatalf("expected non-zero EstWRAMBytes")
	}
	if len(res.ImplMap) != 1 {
		t.Fatalf("expected 1 devirtualized interface entry, got %d", len(res.ImplMap))
	}
}

func TestCheckCHB001DisallowedImports(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import (
	"fmt"
	"reflect"
	"unsafe"
)

func main() {
	_ = fmt.Sprintf("x")
	_ = reflect.TypeOf(1)
	_ = unsafe.Sizeof(int32(0))
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected CHB001 errors")
	}
	assertHasCode(t, res, CHB001, `"fmt"`)
	assertHasCode(t, res, CHB001, `"reflect"`)
	assertHasCode(t, res, CHB001, `"unsafe"`)
}

func TestCheckCHB002ConcurrencyAndCHB006DeferRecover(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

func worker(ch chan int32) {
	ch <- 1
}

func main() {
	var ch chan int32
	go worker(ch)
	select {
	case v := <-ch:
		_ = v
	default:
	}
	defer func() {
		_ = recover()
	}()
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected CHB002 and CHB006 errors")
	}
	assertHasCode(t, res, CHB002, "go statement")
	assertHasCode(t, res, CHB002, "channel type")
	assertHasCode(t, res, CHB002, "channel send")
	assertHasCode(t, res, CHB002, "channel receive")
	assertHasCode(t, res, CHB002, "select statement")
	assertHasCode(t, res, CHB006, "defer statement")
	assertHasCode(t, res, CHB006, "recover()")
}

func TestCheckCHB003ContainersAndHeapAllocs(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

func main() {
	mUncap := make(map[int32]int32)
	var n int = 16
	sDyn := make([]byte, n)
	roMap := map[int32]int32{1: 10}
	roMap[2] = 20
	delete(roMap, 1)
	p := new(int32)
	_, _, _ = mUncap, sDyn, p
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected CHB003 errors")
	}
	assertHasCode(t, res, CHB003, "make(map[int32]int32) requires")
	assertHasCode(t, res, CHB003, "capacity must be a compile-time")
	assertHasCode(t, res, CHB003, "cannot mutate entry in read-only map literal")
	assertHasCode(t, res, CHB003, "cannot delete entry from read-only map literal")
	assertHasCode(t, res, CHB003, "new")
}

func TestCheckCHB004AndCHB020FloatsAnd64Bit(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import "github.com/danicat/chibiten/fixed"

type BadStruct struct {
	F float32
	B int64
}

func badFloat(x float64) float64 {
	return x * 2.0
}

func main() {
	var f float32 = 1.0
	var b uint64 = 10
	y := fixed.FromFloat(badFloat(float64(b)))
	_ = f
	_ = y
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected CHB004 and CHB020 errors")
	}
	assertHasCode(t, res, CHB004, "float32")
	assertHasCode(t, res, CHB004, "float64")
	assertHasCode(t, res, CHB004, "int64")
	assertHasCode(t, res, CHB004, "uint64")
	assertHasCode(t, res, CHB020, "non-constant")
}

func TestCheckCHB005ClosuresAndCHB007Strings(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

func concat(a, b string) string {
	return a + b
}

func main() {
	count := int32(0)
	inc := func() int32 {
		count++
		return count
	}
	_ = inc()
	var buf [4]byte
	s := string(buf[:])
	_ = concat(s, "x")
	_ = []byte(s)
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected CHB005 and CHB007 errors")
	}
	assertHasCode(t, res, CHB005, `captures outer variable "count"`)
	assertHasCode(t, res, CHB007, "runtime string concatenation")
	assertHasCode(t, res, CHB007, "[]byte-to-string")
	assertHasCode(t, res, CHB007, "string-to-[]byte")
}

func TestCheckCHB021GlobalInitMMIO(t *testing.T) {
	root := repoRoot(t)
	dir := writeInternalTestPkg(t, root, map[string]string{
		"main.go": `package main

import "github.com/danicat/chibiten/internal/hal/reg"

var badInit = reg.Read8(0xA10001)

func main() {
	_ = badInit
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected CHB021 error")
	}
	assertHasCode(t, res, CHB021, "MMIO")
}

func TestCheckCHB030EscapeAnalysis(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

var gPtr *int32

func escapeReturn() *int32 {
	x := int32(5)
	p := &x
	return p
}

func escapeGlobal() {
	y := int32(9)
	gPtr = &y
}

func escapeSlice() []byte {
	var arr [4]byte
	return arr[:]
}

func main() {
	_ = escapeReturn()
	escapeGlobal()
	_ = escapeSlice()
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected CHB030 errors")
	}
	assertHasCode(t, res, CHB030, `local variable "x"`)
	assertHasCode(t, res, CHB030, `local variable "y"`)
	assertHasCode(t, res, CHB030, `local variable "arr"`)
}

func TestCheckCHB031RecursionAndCHB032WRAMBudget(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

var huge [70000]byte

func ping(n int32) int32 {
	if n <= 0 {
		return 0
	}
	return pong(n - 1)
}

func pong(n int32) int32 {
	return ping(n)
}

func main() {
	huge[0] = 1
	_ = ping(3)
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected CHB031 and CHB032 errors")
	}
	assertHasCode(t, res, CHB031, "recursion")
	assertHasCode(t, res, CHB032, "WRAM")
}

func TestCheckCHB040InterfacesAndTypeAssert(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

type Updater interface {
	Update()
}

type A struct{}
func (A) Update() {}

type B struct{}
func (B) Update() {}

func main() {
	var box any = int32(1)
	_ = box.(int32)
	switch box.(type) {
	default:
	}
	var u Updater
	u = A{}
	u = B{}
	u.Update()
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected CHB040 errors")
	}
	assertHasCode(t, res, CHB040, "empty interface")
	assertHasCode(t, res, CHB040, "type assertion")
	assertHasCode(t, res, CHB040, "type switch")
	assertHasCode(t, res, CHB040, "ambiguous multi-implementation interface")
}

func TestCheckRegStringDataAddrIntrinsic(t *testing.T) {
	root := repoRoot(t)
	dir := writeInternalTestPkg(t, root, map[string]string{
		"main.go": `package main

import "github.com/danicat/chibiten/internal/hal/reg"

const roPayload = "\x01\x02\x03\x04"

type Holder struct {
	Data string
}

func getAddr(s string) uint32 {
	return reg.StringDataAddr(s)
}

func main() {
	h := Holder{Data: roPayload}
	_ = reg.StringDataAddr(roPayload)
	_ = reg.StringDataAddr("LITERAL")
	_ = getAddr(h.Data)
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("expected reg.StringDataAddr usage to pass Strict Hardware Go check, got:\n%v", err)
	}
	if res.HasErrors() {
		t.Fatalf("unexpected diagnostics: %v", res.Err())
	}
}

func TestCheckGoEmbedAlignAndStaticSliceViews(t *testing.T) {
	root := repoRoot(t)
	dir := writeInternalTestPkg(t, root, map[string]string{
		"data.bin": "0123456789ABCDEF",
		"main.go": `package main

import (
	_ "embed"
	"github.com/danicat/chibiten/internal/hal/reg"
)

//chibiten:align 256
//go:embed data.bin
var embeddedBytes []byte

//go:embed data.bin
var embeddedStr string

var staticArr [32]byte

func main() {
	sub1 := embeddedBytes[2:8]
	sub2 := embeddedStr[1:5]
	sub3 := staticArr[:]
	sub4 := staticArr[4:12]
	_ = sub1[0] + sub2[0] + sub3[0] + sub4[0]
	_ = reg.StringDataAddr(embeddedStr)
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("expected valid //go:embed + //chibiten:align + slice views to pass, got:\n%v", err)
	}
	if res.HasErrors() {
		t.Fatalf("unexpected diagnostics: %v", res.Err())
	}

	// Reject embed.FS, invalid align, and heap allocations alongside slice views.
	badDir := writeTempModule(t, root, map[string]string{
		"data.bin": "ABCD",
		"main.go": `package main

import "embed"

//chibiten:align 100
//go:embed data.bin
var badFS embed.FS

func main() {
	_ = badFS
	var n int = 4
	s := make([]byte, n)
	p := new(int32)
	_, _ = s, p
}
`,
	})
	badRes, badErr := LoadAndCheck(Config{Dir: badDir}, ".")
	if badErr == nil {
		t.Fatal("expected diagnostics for embed.FS, bad align, dynamic make, and new")
	}
	assertHasCode(t, badRes, CHB001, "embed.FS")
	assertHasCode(t, badRes, CHB021, "chibiten:align")
	assertHasCode(t, badRes, CHB003, "make")
	assertHasCode(t, badRes, CHB003, "new")
}

func TestCheckWRAMBudgetExcludesReadOnlyStaticTables(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

type Entry struct {
	A uint16
	B string
}

type Holder struct {
	Val uint16
}

// Read-only statically initialized lookup tables: stay in ROM (.rodata), 0 WRAM.
var roLookup = [4096]uint16{1, 2, 3, 4}
var roStructs = [16]Entry{{A: 1, B: "alpha"}, {A: 2, B: "beta"}}

// Mutated / address-taken / uninitialized package globals: count toward WRAM.
var rwArray = [1024]byte{1, 2}
var addrTakenArr = [256]byte{5}
var addrTakenStruct = Holder{Val: 7}
var uninitBuf [512]byte

func touchPtr(p *byte) {
	*p = 42
}

func touchHolder(p *uint16) {
	*p = 99
}

func main() {
	rwArray[0] = byte(roLookup[0])
	touchPtr(&addrTakenArr[3])
	touchHolder(&addrTakenStruct.Val)
	uninitBuf[0] = byte(roStructs[0].A)
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir, WRAMBudget: 4096}, ".")
	if err != nil {
		t.Fatalf("expected read-only static tables to be excluded from WRAM budget, got:\n%v", err)
	}
	if res.HasErrors() {
		t.Fatalf("unexpected diagnostics: %v", res.Err())
	}
	// Mutable globals total 1024 + 256 + 2 + 512 = 1794 bytes, plus stack frames.
	if res.EstWRAMBytes < 1794 {
		t.Fatalf("expected EstWRAMBytes >= 1794 for mutable/uninit globals, got %d", res.EstWRAMBytes)
	}
	if res.EstWRAMBytes >= 4096 {
		t.Fatalf("expected EstWRAMBytes < 4096 when 8KB+ read-only tables are excluded, got %d", res.EstWRAMBytes)
	}
	if len(res.WRAMProfile.SpillWarnings) != 1 || res.WRAMProfile.SpillWarnings[0].Name != "addrTakenArr" {
		t.Fatalf("expected 1 WRAM spill warning for addrTakenArr, got %+v", res.WRAMProfile.SpillWarnings)
	}
}

func TestCheckROMHeaderDirectives(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `//chibiten:title "STARBLADE"
//chibiten:overseas_title STARBLADE ARCADE
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:serial "GM 00001234-00"
//chibiten:region JUE
//chibiten:sram 0x200001 0x20FFFF
package main

func main() {}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("expected valid ROM header directives to pass, got:\n%v", err)
	}
	meta := res.ROMMetadata
	if meta.Title != "STARBLADE" ||
		meta.OverseasTitle != "STARBLADE ARCADE" ||
		meta.Copyright != "(C)CHIBITEN 2026" ||
		meta.Serial != "GM 00001234-00" ||
		meta.Region != "JUE" ||
		!meta.EnableSRAM ||
		meta.SRAMStart != 0x200001 ||
		meta.SRAMEnd != 0x20FFFF {
		t.Fatalf("unexpected ROMMetadata: %+v", meta)
	}

	// Test //chibiten:sram without range.
	sramNoRangeDir := writeTempModule(t, root, map[string]string{
		"main.go": `//chibiten:sram
package main
func main() {}
`,
	})
	sramRes, err := LoadAndCheck(Config{Dir: sramNoRangeDir}, ".")
	if err != nil {
		t.Fatalf("expected //chibiten:sram without range to pass, got:\n%v", err)
	}
	if !sramRes.ROMMetadata.EnableSRAM || sramRes.ROMMetadata.SRAMStart != 0 || sramRes.ROMMetadata.SRAMEnd != 0 {
		t.Fatalf("unexpected sram metadata: %+v", sramRes.ROMMetadata)
	}

	// Test malformed, over-length, conflicting, and invalid SRAM range directives.
	badDir := writeTempModule(t, root, map[string]string{
		"main.go": `//chibiten:title "THIS TITLE IS WAY TOO LONG FOR THE MEGA DRIVE 48 CHAR HEADER LIMIT"
//chibiten:copyright "COPYRIGHT TOO LONG 123"
//chibiten:serial "SERIAL TOO LONG 99"
//chibiten:region "REGION TOO LONG 12345"
//chibiten:sram 0x20FFFF 0x200001
package main
func main() {}
`,
		"extra.go": `//chibiten:title "CONFLICTING"
package main
`,
	})
	badRes, badErr := LoadAndCheck(Config{Dir: badDir}, ".")
	if badErr == nil {
		t.Fatal("expected CHB021 errors for invalid header directives")
	}
	assertHasCode(t, badRes, CHB021, "title")
	assertHasCode(t, badRes, CHB021, "copyright")
	assertHasCode(t, badRes, CHB021, "serial")
	assertHasCode(t, badRes, CHB021, "region")
	assertHasCode(t, badRes, CHB021, "sram")
}

func TestCheckRodataAndSmartReadOnlyAddrAnalysis(t *testing.T) {
	root := repoRoot(t)
	goodDir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

type EnemyDef struct {
	HP  int16
	Dmg int16
}

//chibiten:rodata
var enemyDefs = [16]EnemyDef{{HP: 10, Dmg: 2}, {HP: 20, Dmg: 5}}

//chibiten:rodata
var roBytes = [128]byte{1, 2, 3, 4}

var bigReadOnlyWithPtr = [128]byte{9, 8, 7}

func readDefHP(d *EnemyDef) int16 {
	return d.HP
}

func sumSlice(s []byte) byte {
	var acc byte
	for i := 0; i < len(s); i++ {
		acc += s[i]
	}
	return acc
}

func (d *EnemyDef) ReadDmg() int16 {
	return d.Dmg
}

func main() {
	a := (&enemyDefs[0]).HP
	p := &enemyDefs[1]
	b := p.Dmg
	c := readDefHP(&enemyDefs[1])
	d := (&enemyDefs[0]).ReadDmg()
	s := roBytes[:]
	e := s[0] + sumSlice(bigReadOnlyWithPtr[:])
	_ = a + b + c + int16(d) + int16(e)
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: goodDir}, ".")
	if err != nil {
		t.Fatalf("expected read-only address analysis to keep //chibiten:rodata in ROM, got:\n%v", err)
	}
	if len(res.WRAMProfile.Symbols) != 0 {
		t.Fatalf("expected 0 WRAM symbols when all tables stay in .rodata, got %+v", res.WRAMProfile.Symbols)
	}
	if len(res.WRAMProfile.SpillWarnings) != 0 {
		t.Fatalf("expected 0 spill warnings for read-only address uses, got %+v", res.WRAMProfile.SpillWarnings)
	}

	// Now verify CHB041 on direct write, mutating local pointer, mutating helper, and global store,
	// plus spill warning for large non-rodata global whose address escapes.
	badDir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

type Box struct{ V int16 }

//chibiten:rodata
var roDirect = [4]Box{{V: 1}}

//chibiten:rodata
var roLocalPtr = [4]Box{{V: 2}}

//chibiten:rodata
var roMutHelper = [4]Box{{V: 3}}

//chibiten:rodata
var roEscGlobal = [4]Box{{V: 4}}

var bigSpill = [128]byte{1, 2, 3}
var globalPtr *Box
var globalBytePtr *byte

func mutBox(b *Box) {
	b.V = 99
}

func main() {
	roDirect[0].V = 10
	p := &roLocalPtr[0]
	p.V = 20
	mutBox(&roMutHelper[0])
	globalPtr = &roEscGlobal[0]
	globalBytePtr = &bigSpill[0]
}
`,
	})
	badRes, badErr := LoadAndCheck(Config{Dir: badDir}, ".")
	if badErr == nil {
		t.Fatal("expected CHB041 errors for rodata mutations")
	}
	assertHasCode(t, badRes, CHB041, "roDirect")
	assertHasCode(t, badRes, CHB041, "roLocalPtr")
	assertHasCode(t, badRes, CHB041, "roMutHelper")
	assertHasCode(t, badRes, CHB041, "roEscGlobal")
	if len(badRes.WRAMProfile.SpillWarnings) != 1 || badRes.WRAMProfile.SpillWarnings[0].Name != "bigSpill" {
		t.Fatalf("expected spill warning for bigSpill, got %+v", badRes.WRAMProfile.SpillWarnings)
	}
}

func TestCheckRodataInterproceduralReturnCompositeAndStructField(t *testing.T) {
	root := repoRoot(t)
	goodDir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

type Tile struct{ V uint16 }
type Sheet struct{ Tiles []Tile }
type Scene struct{ Hold uint16 }

var sceneA = Scene{Hold: 10}
var sceneB = Scene{Hold: 20}
var tiles = [64]Tile{{V: 1}, {V: 2}}

func pickScene(i uint8) *Scene {
	if i == 0 {
		return &sceneA
	}
	return &sceneB
}

func readSheet(s Sheet) uint16 {
	return s.Tiles[0].V + uint16(len(s.Tiles))
}

func main() {
	list := [2]*Scene{&sceneA, &sceneB}
	sum := list[0].Hold + pickScene(1).Hold
	sh := Sheet{Tiles: tiles[:]}
	_ = sum + readSheet(sh)
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: goodDir}, ".")
	if err != nil {
		t.Fatalf("expected read-only return/composite/struct-field tables to stay in .rodata, got:\n%v", err)
	}
	if len(res.WRAMProfile.SpillWarnings) != 0 {
		t.Fatalf("expected 0 spill warnings, got %+v", res.WRAMProfile.SpillWarnings)
	}
	if len(res.WRAMProfile.Symbols) != 0 {
		t.Fatalf("expected 0 WRAM symbols, got %+v", res.WRAMProfile.Symbols)
	}

	// Mutating via returned pointer, local pointer array, or struct slice field must still trigger CHB041.
	badDir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

type Tile struct{ V uint16 }
type Sheet struct{ Tiles []Tile }
type Scene struct{ Hold uint16 }

//chibiten:rodata
var roRet = Scene{Hold: 10}
//chibiten:rodata
var roArr = Scene{Hold: 20}
//chibiten:rodata
var roField = [16]Tile{{V: 1}}

func getRet() *Scene { return &roRet }

func main() {
	getRet().Hold = 99
	list := [1]*Scene{&roArr}
	list[0].Hold = 88
	sh := Sheet{Tiles: roField[:]}
	sh.Tiles[0].V = 77
}
`,
	})
	badRes, badErr := LoadAndCheck(Config{Dir: badDir}, ".")
	if badErr == nil {
		t.Fatal("expected CHB041 errors for indirect rodata mutations")
	}
	assertHasCode(t, badRes, CHB041, "roRet")
	assertHasCode(t, badRes, CHB041, "roArr")
	assertHasCode(t, badRes, CHB041, "roField")
}

func TestCheckOverlayDirectivesAndBudget(t *testing.T) {
	root := repoRoot(t)
	goodDir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

//chibiten:overlay scene:title
var titleBufA [1200]byte

//chibiten:overlay scene:title
var titleBufB [200]byte

//chibiten:overlay scene:stage
var stageBuf [2000]byte

//chibiten:overlay audio:bgm
var bgmBuf [512]byte

//chibiten:overlay audio:sfx
var sfxBuf [256]byte

var permFlag uint16

func updateTitle() {
	titleBufA[0] = 1
	titleBufB[0] = 2
}

func updateStage() {
	stageBuf[0] = 3
}

// Reading two slots in the same group is permitted.
func inspectBoth() byte {
	return titleBufA[0] + stageBuf[0]
}

//chibiten:overlay_exempt
func clearOverlaySlots() {
	titleBufA[0] = 0
	stageBuf[0] = 0
}

func updateBGM() { bgmBuf[0] = 1 }
func updateSFX() { sfxBuf[0] = 1 }

func main() {
	if permFlag == 0 {
		updateTitle()
		updateBGM()
	} else {
		updateStage()
		updateSFX()
	}
	clearOverlaySlots()
	_ = inspectBoth()
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: goodDir}, ".")
	if err != nil {
		t.Fatalf("expected valid overlay usage to pass, got:\n%v", err)
	}
	// scene saves 1400 B (title=1400 vs stage=2000 -> max=2000); audio saves 256 B (bgm=512 vs sfx=256 -> max=512).
	if res.WRAMProfile.OverlaySavedBytes != 1656 {
		t.Fatalf("OverlaySavedBytes = %d, want 1656", res.WRAMProfile.OverlaySavedBytes)
	}
	if res.WRAMProfile.StaticBSSBytes != 2000+512+2 {
		t.Fatalf("StaticBSSBytes = %d, want %d", res.WRAMProfile.StaticBSSBytes, 2000+512+2)
	}

	// Test CHB042 errors: malformed, non-zero init, combined with rodata/embed, and same-func multi-slot write.
	badDir := writeTempModule(t, root, map[string]string{
		"data.bin": "ABCD",
		"main.go": `package main

import _ "embed"

//chibiten:overlay badformat
var ovBad [16]byte

//chibiten:overlay scene:init
var ovNonZero = [4]byte{1, 2, 3, 4}

//chibiten:rodata
//chibiten:overlay scene:ro
var ovRodata [16]byte

//chibiten:overlay scene:emb
//go:embed data.bin
var ovEmbed string

//chibiten:overlay mode:a
var slotA [32]byte

//chibiten:overlay mode:b
var slotB [32]byte

func main() {
	_ = ovBad[0]
	_ = ovNonZero[0]
	_ = ovRodata[0]
	_ = ovEmbed
	slotA[0] = 1
	slotB[0] = 2
}
`,
	})
	badRes, badErr := LoadAndCheck(Config{Dir: badDir}, ".")
	if badErr == nil {
		t.Fatal("expected CHB042 errors for invalid overlays")
	}
	assertHasCode(t, badRes, CHB042, "malformed //chibiten:overlay")
	assertHasCode(t, badRes, CHB042, "non-zero initializer")
	assertHasCode(t, badRes, CHB042, "combined with //chibiten:rodata")
	assertHasCode(t, badRes, CHB042, "combined with //go:embed")
	assertHasCode(t, badRes, CHB042, "conflicting slots")
}

func TestCheckFallthroughFuncTablesAndIndirectCallGraph(t *testing.T) {
	root := repoRoot(t)
	goodDir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

type Entry struct {
	Fn func(int16) int16
}

func stepA(x int16) int16 {
	switch x {
	case 1:
		x += 10
		fallthrough
	case 2:
		x += 20
	default:
		x++
	}
	return x
}

func stepB(x int16) int16 {
	return x * 2
}

var fnTable = [2]func(int16) int16{stepA, stepB}
var entryTable = [2]Entry{{Fn: stepA}, {Fn: stepB}}

func main() {
	var idx int16 = 1
	_ = fnTable[idx](idx)
	_ = entryTable[0].Fn(2)
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: goodDir}, ".")
	if err != nil {
		t.Fatalf("expected fallthrough and ROM func tables to pass, got:\n%v", err)
	}
	if len(res.WRAMProfile.Symbols) != 0 {
		t.Fatalf("expected ROM function tables to consume 0 WRAM, got %+v", res.WRAMProfile.Symbols)
	}
	// Stack cost from main should include indirect callees (stepA/stepB), so > 32 bytes.
	if res.WRAMProfile.EstStackBytes <= 32 {
		t.Fatalf("expected EstStackBytes > 32 from indirect func table calls, got %d", res.WRAMProfile.EstStackBytes)
	}

	// Indirect recursion through function value / table must trigger CHB031.
	recDir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

func dispatch(fn func(int16), n int16) {
	fn(n)
}

func recStep(n int16) {
	if n > 0 {
		dispatch(recStep, n-1)
	}
}

var table = [1]func(int16){recStep}

func main() {
	table[0](3)
}
`,
	})
	recRes, recErr := LoadAndCheck(Config{Dir: recDir}, ".")
	if recErr == nil {
		t.Fatal("expected CHB031 for indirect recursion via function value")
	}
	if recRes == nil {
		t.Fatalf("unexpected load error instead of CHB031: %v", recErr)
	}
	assertHasCode(t, recRes, CHB031, "recursion")
}

func TestCheckRegAsmAndEmitM68k(t *testing.T) {
	root := repoRoot(t)
	regStub := `package reg

func Asm(text string) {}
func EmitM68k(words ...uint32) {}
`
	goodDir := writeTempModule(t, root, map[string]string{
		"internal/hal/reg/reg.go": regStub,
		"main.go": `package main

import "testgame/internal/hal/reg"

const nopCode = 0x4E71

//chibiten:asm
func fastDelay() {
	reg.Asm("nop")
	reg.EmitM68k(nopCode, 0x4E75)
}

func main() {
	fastDelay()
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: goodDir}, ".")
	if err != nil {
		t.Fatalf("expected //chibiten:asm function with constant reg.Asm/EmitM68k to pass, got:\n%v", err)
	}
	if len(res.AsmFuncs) != 1 {
		t.Fatalf("expected 1 AsmFuncs entry, got %d", len(res.AsmFuncs))
	}

	badDir := writeTempModule(t, root, map[string]string{
		"internal/hal/reg/reg.go": regStub,
		"main.go": `package main

import "testgame/internal/hal/reg"

func noDirective(s string, w uint32) {
	reg.Asm("nop")
	reg.EmitM68k(0x4E71)
	_ = s
	_ = w
}

//chibiten:asm
func nonConstArgs(s string, w uint32) {
	reg.Asm(s)
	reg.EmitM68k(w)
	reg.EmitM68k(0x10000)
}

func main() {
	noDirective("x", 1)
	nonConstArgs("y", 2)
}
`,
	})
	badRes, badErr := LoadAndCheck(Config{Dir: badDir}, ".")
	if badErr == nil {
		t.Fatal("expected diagnostics for disallowed reg.Asm/reg.EmitM68k usage")
	}
	if badRes == nil {
		t.Fatalf("unexpected load error instead of checker diagnostics: %v", badErr)
	}
	assertHasCode(t, badRes, CHB001, "reg.Asm requires //chibiten:asm")
	assertHasCode(t, badRes, CHB001, "reg.EmitM68k requires //chibiten:asm")
	assertHasCode(t, badRes, CHB021, "reg.Asm requires a compile-time constant string")
	assertHasCode(t, badRes, CHB021, "reg.EmitM68k arguments must be compile-time constant")
	assertHasCode(t, badRes, CHB021, "overflows uint16")
}

func TestCheckWRAMProfileTrimsUnusedSubsystems(t *testing.T) {
	root := repoRoot(t)

	hasSymbol := func(syms []WRAMSymbol, pkg, name string) bool {
		for _, s := range syms {
			if s.Pkg == pkg && s.Name == name {
				return true
			}
		}
		return false
	}

	minDir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import (
	"github.com/danicat/chibiten"
)

type MinimalGame struct{}

func (g *MinimalGame) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *MinimalGame) Update() error              { return nil }
func (g *MinimalGame) Draw(s *chibiten.Screen)    { s.Commit() }

var minGame MinimalGame

func main() {
	_ = chibiten.Run(&minGame)
}
`,
	})
	minRes, err := LoadAndCheck(Config{Dir: minDir}, ".")
	if err != nil {
		t.Fatalf("LoadAndCheck(minimal) failed:\n%v", err)
	}
	for _, sym := range [][2]string{
		{"github.com/danicat/chibiten/internal/engine", "hblank"},
		{"github.com/danicat/chibiten/internal/engine", "fmState"},
		{"github.com/danicat/chibiten/internal/engine", "audioState"},
		{"github.com/danicat/chibiten/internal/hal/md", "hintSplits"},
		{"github.com/danicat/chibiten/internal/hal/md", "hintPalettes"},
	} {
		if hasSymbol(minRes.WRAMProfile.Symbols, sym[0], sym[1]) {
			t.Fatalf("expected unused global %s.%s to be trimmed from WRAMProfile", sym[0], sym[1])
		}
	}

	fullDir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
)

type FullSubsysGame struct{}

func (g *FullSubsysGame) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *FullSubsysGame) Update() error {
	audio.FMNoteOn(0, 4, 644, 120)
	audio.SetPSGTone(0, 200, 12)
	return nil
}
func (g *FullSubsysGame) Draw(s *chibiten.Screen) {
	s.SetHBlankScrollSplit(100, -4, 4)
	s.Commit()
}

var fullSubsysGame FullSubsysGame

func main() {
	_ = chibiten.Run(&fullSubsysGame)
}
`,
	})
	fullRes, err := LoadAndCheck(Config{Dir: fullDir}, ".")
	if err != nil {
		t.Fatalf("LoadAndCheck(full) failed:\n%v", err)
	}
	for _, sym := range [][2]string{
		{"github.com/danicat/chibiten/internal/engine", "hblank"},
		{"github.com/danicat/chibiten/internal/engine", "fmState"},
		{"github.com/danicat/chibiten/internal/engine", "audioState"},
		{"github.com/danicat/chibiten/internal/hal/md", "hintSplits"},
		{"github.com/danicat/chibiten/internal/hal/md", "hintPalettes"},
	} {
		if !hasSymbol(fullRes.WRAMProfile.Symbols, sym[0], sym[1]) {
			t.Fatalf("expected active global %s.%s to be preserved in WRAMProfile", sym[0], sym[1])
		}
	}
	if fullRes.EstWRAMBytes <= minRes.EstWRAMBytes+512 {
		t.Fatalf("expected > 512 B WRAM difference between full (%d) and minimal (%d)", fullRes.EstWRAMBytes, minRes.EstWRAMBytes)
	}
}
