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

package compiler

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/rom"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func writeTestModule(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	goMod := "module compilertest\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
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

func TestBuildSampleMegaDriveROMAndBlastEmBoot(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/fixed"
)

type SampleGame struct {
	x      fixed.Q16_16
	frames uint16
	inited bool
}

var game SampleGame

var solidTile = [32]byte{
	0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
	0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
	0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
	0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11,
}

func (g *SampleGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *SampleGame) Update() error {
	g.frames++
	g.x = g.x.Add(fixed.FromFloat(1.5))
	return nil
}

func (g *SampleGame) Draw(screen *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		screen.SetPaletteColor(0, 1, 7, 5, 2)
		screen.SetBackdrop(0, 0)
		screen.LoadTile(1, solidTile)
		screen.SetTile(chibiten.PlaneA, 2, 2, 1, 0, false, false, false)
	}
	screen.ClearSprites()
	screen.SetSprite(0, int16(g.x.Int()), 64, 1, 1, 1, 0, false, false, true)
	screen.Commit()
}

func main() {
	_ = chibiten.Run(&game)
}
`,
	})

	outPath := filepath.Join(t.TempDir(), "out", "sample.md")
	res, err := BuildToFile(BuildConfig{
		Target: TargetMegaDrive,
		Dir:    dir,
		Title:  "SAMPLE TEST",
	}, outPath, ".")
	if err != nil {
		t.Fatalf("BuildToFile failed: %v", err)
	}

	romBytes := res.ROM
	if len(romBytes) < rom.MDROMAlign || len(romBytes)%rom.MDROMAlign != 0 {
		t.Fatalf("unexpected ROM size %d", len(romBytes))
	}
	if got := string(romBytes[0x100:0x110]); got != "SEGA MEGA DRIVE " {
		t.Fatalf("SEGA header = %q, want %q", got, "SEGA MEGA DRIVE ")
	}
	if got := binary.BigEndian.Uint32(romBytes[0x00:0x04]); got != rom.MDInitialSSP {
		t.Fatalf("SSP = 0x%08X, want 0x%08X", got, rom.MDInitialSSP)
	}
	if got := binary.BigEndian.Uint32(romBytes[0x04:0x08]); got != rom.MDBootPC {
		t.Fatalf("reset PC = 0x%08X, want 0x%08X", got, rom.MDBootPC)
	}
	hdrSum := binary.BigEndian.Uint16(romBytes[0x18E:0x190])
	if calc := rom.ComputeChecksum(romBytes); hdrSum != calc {
		t.Fatalf("checksum = 0x%04X, computed 0x%04X", hdrSum, calc)
	}
	written, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read written ROM: %v", err)
	}
	if !bytes.Equal(written, romBytes) {
		t.Fatalf("written ROM differs from BuildResult.ROM")
	}

	// Verify the compiled sample ROM boots cleanly in headless BlastEm and ticks vblank_count.
	if testing.Short() {
		t.Skip("skipping BlastEm emulator verification in -short mode")
	}
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		t.Fatalf("blastem is required on PATH: %v", err)
	}
	t.Logf("Code=%d Rodata=%d Data=%d BSS=%d Entry=0x%X", len(res.CompiledUnit.Code), len(res.CompiledUnit.Rodata), len(res.CompiledUnit.Data), res.CompiledUnit.BSSSize, res.CompiledUnit.EntryOffset)
	cmd := exec.Command(blastemPath, "-b", "60", "-D", outPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start blastem: %v", err)
	}
	rd := bufio.NewReader(stdout)
	send := func(pkt string) (string, error) {
		if _, err := io.WriteString(stdin, rspPacket(pkt)); err != nil {
			return "", err
		}
		return readRSPPacket(rd, 5*time.Second)
	}

	// Locate exact codeBase from the boot stub's JSR EntryAddr immediately before MOVE.W #$2700, SR; STOP #$2700.
	haltSeq := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00}
	haltIdx := bytes.Index(romBytes[0x200:], haltSeq)
	if haltIdx < 6 {
		t.Fatalf("could not locate halt sequence in boot stub")
	}
	jsrIdx := 0x200 + haltIdx - 6
	if romBytes[jsrIdx] != 0x4E || romBytes[jsrIdx+1] != 0xB9 {
		t.Fatalf("expected JSR abs.L (4E B9) before halt loop, got % X", romBytes[jsrIdx:jsrIdx+2])
	}
	entryAddr := binary.BigEndian.Uint32(romBytes[jsrIdx+2 : jsrIdx+6])
	codeBase := entryAddr - res.CompiledUnit.EntryOffset

	drawSym, ok := res.CompiledUnit.Symbols["compilertest.(*main.SampleGame).Draw"]
	if !ok {
		t.Fatalf("missing SampleGame.Draw symbol")
	}
	drawPC := codeBase + drawSym.Offset

	gameSym, ok := res.CompiledUnit.Symbols["compilertest.game"]
	if !ok {
		t.Fatalf("missing symbol compilertest.game in CompiledUnit.Symbols")
	}
	wramDataLen := uint32(len(res.CompiledUnit.Data))
	if wramDataLen%2 != 0 {
		wramDataLen++
	}
	gameAddr := rom.MDWRAMDataStart + gameSym.Offset
	if gameSym.Section == m68k.SecBSS {
		gameAddr = rom.MDWRAMDataStart + wramDataLen + gameSym.Offset
	}

	if rep, err := send(fmt.Sprintf("Z0,%x,2", drawPC)); err != nil || rep != "OK" {
		t.Fatalf("Z0 reply = %q, err=%v", rep, err)
	}

	// Step through 4 consecutive frames hitting (*SampleGame).Draw once per frame.
	var prevVbl uint32
	var prevFrames uint16
	var firstX, lastX int32
	for i := 0; i < 4; i++ {
		rep, err := send("c")
		if err != nil {
			t.Fatalf("continue %d failed: %v (stderr: %s)", i, err, stderr.String())
		}
		if !strings.HasPrefix(rep, "S") && !strings.HasPrefix(rep, "T") {
			t.Fatalf("continue %d reply = %q", i, rep)
		}
		vblHex, err := send("mff0000,4")
		if err != nil {
			t.Fatalf("read vblank_count %d: %v", i, err)
		}
		gameHex, err := send(fmt.Sprintf("m%x,8", gameAddr))
		if err != nil {
			t.Fatalf("read game state %d: %v", i, err)
		}
		var vbl uint32
		var gx uint32
		var gframes uint16
		if _, err := fmt.Sscanf(vblHex, "%x", &vbl); err != nil {
			t.Fatalf("parse vblank_count %q: %v", vblHex, err)
		}
		if _, err := fmt.Sscanf(gameHex, "%08x%04x", &gx, &gframes); err != nil {
			t.Fatalf("parse game state %q: %v", gameHex, err)
		}
		if i == 0 {
			firstX = int32(gx)
		} else {
			if vbl <= prevVbl {
				t.Fatalf("vblank_count did not increment across frames: prev=%d cur=%d", prevVbl, vbl)
			}
			if gframes <= prevFrames {
				t.Fatalf("game.frames did not increment across frames: prev=%d cur=%d", prevFrames, gframes)
			}
		}
		prevVbl = vbl
		prevFrames = gframes
		lastX = int32(gx)
	}
	regsHex, err := send("g")
	if err != nil {
		t.Fatalf("read regs: %v", err)
	}
	_, _ = io.WriteString(stdin, rspPacket("k"))
	_ = stdin.Close()
	_ = cmd.Wait()

	if prevVbl < 4 {
		t.Fatalf("expected vblank_count >= 4, got %d", prevVbl)
	}
	if prevFrames < 3 {
		t.Fatalf("expected game.frames >= 3, got %d", prevFrames)
	}
	if lastX <= firstX {
		t.Fatalf("expected game.x to advance over frames: first=0x%08x last=0x%08x", firstX, lastX)
	}
	// PC is register 17 (last 8 hex digits of 18 32-bit registers in 68k GDB RSP).
	if len(regsHex) < 18*8 {
		t.Fatalf("unexpected register dump %q", regsHex)
	}
	var pc uint32
	if _, err := fmt.Sscanf(regsHex[17*8:18*8], "%x", &pc); err != nil {
		t.Fatalf("parse PC from %q: %v", regsHex, err)
	}
	if pc != drawPC {
		t.Fatalf("PC = 0x%08X, want Draw breakpoint 0x%08X", pc, drawPC)
	}
}

func TestBuildFailsFastOnExpansionAndUnsupportedTargets(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `package main
func main() {}
`,
	})

	for _, tc := range []struct {
		target   string
		wantSub  string
		wantStub bool
	}{
		{target: Target32X, wantSub: "Milestone 2", wantStub: true},
		{target: "m32x", wantSub: "Milestone 2", wantStub: true},
		{target: "saturn", wantSub: "unsupported target", wantStub: false},
	} {
		_, err := Build(BuildConfig{Target: tc.target, Dir: dir}, ".")
		if err == nil {
			t.Fatalf("expected error for target %q", tc.target)
		}
		if !strings.Contains(err.Error(), tc.wantSub) {
			t.Fatalf("target %q error = %q, want substring %q", tc.target, err.Error(), tc.wantSub)
		}
		if tc.wantStub && !errors.Is(err, rom.ErrTargetNotImplemented) {
			t.Fatalf("target %q error = %v, want errors.Is(ErrTargetNotImplemented)", tc.target, err)
		}
	}
}

func TestBuildFailsFastOnCheckerAndNonMainErrors(t *testing.T) {
	root := repoRoot(t)
	badDir := writeTestModule(t, root, map[string]string{
		"main.go": `package main
func main() {
	var f float32 = 1.5
	_ = f
}
`,
	})
	if _, err := Build(BuildConfig{Target: TargetMegaDrive, Dir: badDir}, "."); err == nil {
		t.Fatal("expected Strict Hardware Go checker failure to abort Build")
	} else if !strings.Contains(err.Error(), "CHB004") {
		t.Fatalf("expected CHB004 diagnostic in error, got: %v", err)
	}

	libDir := writeTestModule(t, root, map[string]string{
		"lib.go": `package mylib
func Add(a, b int16) int16 { return a + b }
`,
	})
	if _, err := Build(BuildConfig{Target: TargetMegaDrive, Dir: libDir}, "."); err == nil {
		t.Fatal("expected non-main package to fail Build")
	}
}

func TestBuildSRAMAndTitleHeader(t *testing.T) {
	root := repoRoot(t)
	dir := writeTestModule(t, root, map[string]string{
		"main.go": `package main
func main() {}
`,
	})

	sramRes, err := Build(BuildConfig{
		Target:     TargetMegaDrive,
		Dir:        dir,
		Title:      "CHIBI LUNARIS",
		EnableSRAM: true,
	}, ".")
	if err != nil {
		t.Fatalf("Build with SRAM failed: %v", err)
	}
	rb := sramRes.ROM
	if !strings.HasPrefix(string(rb[0x120:0x150]), "CHIBI LUNARIS") {
		t.Fatalf("domestic title = %q, want CHIBI LUNARIS", string(rb[0x120:0x150]))
	}
	if string(rb[0x1B0:0x1B2]) != "RA" ||
		binary.BigEndian.Uint16(rb[0x1B2:0x1B4]) != 0xF820 ||
		binary.BigEndian.Uint32(rb[0x1B4:0x1B8]) != 0x00200001 ||
		binary.BigEndian.Uint32(rb[0x1B8:0x1BC]) != 0x0020FFFF {
		t.Fatalf("unexpected SRAM header bytes: % X", rb[0x1B0:0x1BC])
	}
	if binary.BigEndian.Uint16(rb[0x18E:0x190]) != rom.ComputeChecksum(rb) {
		t.Fatal("SRAM ROM checksum mismatch")
	}

	noSRAMRes, err := Build(BuildConfig{
		Target:     TargetMegaDrive,
		Dir:        dir,
		Title:      "NO SRAM",
		EnableSRAM: false,
	}, ".")
	if err != nil {
		t.Fatalf("Build without SRAM failed: %v", err)
	}
	if string(noSRAMRes.ROM[0x1B0:0x1BC]) != "            " {
		t.Fatalf("expected blank SRAM descriptor when EnableSRAM=false, got % X", noSRAMRes.ROM[0x1B0:0x1BC])
	}
}

func readRSPPacket(r *bufio.Reader, timeout time.Duration) (string, error) {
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

func rspPacket(payload string) string {
	var sum byte
	for i := 0; i < len(payload); i++ {
		sum += payload[i]
	}
	return "$" + payload + "#" + string([]byte{hexChar(sum >> 4), hexChar(sum & 0xF)})
}

func hexChar(b byte) byte {
	if b < 10 {
		return '0' + b
	}
	return 'a' + (b - 10)
}

func TestBuildGoEmbedAlign256AndEndToEndExec(t *testing.T) {
	root := repoRoot(t)
	payload := make([]byte, 64)
	for i := range payload {
		payload[i] = byte(0xA0 + i)
	}
	dir, err := os.MkdirTemp(root, ".testpkg-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(dir)
	})
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "test.bin"), payload, 0o644); err != nil {
		t.Fatalf("write test.bin: %v", err)
	}
	mainSrc := `package main

import (
	_ "embed"
	"github.com/danicat/chibiten/internal/hal/reg"
)

//chibiten:align 256
//go:embed assets/test.bin
var embedBytes []byte

//chibiten:align 256
//go:embed assets/test.bin
var embedStr string

var out [4]uint32

func dispatch(k int16) uint32 {
	switch k {
	case 0:
		return 10
	case 1:
		return 20
	case 2:
		return 30
	case 3:
		return 40
	case 4:
		return 50
	default:
		return 99
	}
}

func tailDispatch(k int16) uint32 {
	return dispatch(k)
}

func main() {
	sub := embedBytes[16:32]
	out[0] = reg.StringDataAddr(embedStr)
	out[1] = uint32(len(embedBytes)) + uint32(sub[1])
	var acc uint32
	for i := int16(4); i >= 0; i-- {
		acc += tailDispatch(i)
	}
	out[2] = acc
	out[3] = tailDispatch(9)
	reg.Write32(0x00FF0200, out[0])
	reg.Write32(0x00FF0204, out[1])
	reg.Write32(0x00FF0208, out[2])
	reg.Write32(0x00FF020C, out[3])
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatalf("write main.go: %v", err)
	}

	res, err := Build(BuildConfig{
		Target: TargetMegaDrive,
		Dir:    dir,
		Title:  "EMBED ALIGN TEST",
	}, ".")
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if res.CompiledUnit.RodataAlign != 256 {
		t.Fatalf("RodataAlign = %d, want 256", res.CompiledUnit.RodataAlign)
	}

	if testing.Short() {
		t.Skip("skipping BlastEm emulator verification in -short mode")
	}
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		t.Fatalf("blastem is required on PATH: %v", err)
	}
	romPath := filepath.Join(t.TempDir(), "embed_test.md")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatalf("write ROM: %v", err)
	}
	haltSeq := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00}
	haltOff := bytes.Index(res.ROM[0x200:], haltSeq)
	if haltOff < 0 {
		t.Fatal("missing halt loop in boot stub")
	}
	haltPC := 0x200 + haltOff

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
		if _, err := io.WriteString(stdin, rspPacket(pkt)); err != nil {
			t.Fatal(err)
		}
		rep, err := readRSPPacket(rd, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	if rep := send(fmt.Sprintf("Z0,%x,2", haltPC)); rep != "OK" {
		t.Fatalf("Z0 reply = %q", rep)
	}
	if rep := send("c"); !strings.HasPrefix(rep, "S") && !strings.HasPrefix(rep, "T") {
		t.Fatalf("continue reply = %q", rep)
	}
	memHex := send("mff0200,10")
	_, _ = io.WriteString(stdin, rspPacket("k"))
	_ = stdin.Close()
	_ = cmd.Wait()

	var v0, v1, v2, v3 uint32
	if _, err := fmt.Sscanf(memHex, "%08x%08x%08x%08x", &v0, &v1, &v2, &v3); err != nil {
		t.Fatalf("parse WRAM %q: %v", memHex, err)
	}
	if v0%256 != 0 {
		t.Fatalf("embedded StringDataAddr 0x%08X is not 256-byte aligned", v0)
	}
	if !bytes.Equal(res.ROM[v0:v0+4], payload[:4]) {
		t.Fatalf("embedded ROM payload at 0x%08X = % X, want % X", v0, res.ROM[v0:v0+4], payload[:4])
	}
	// len(64) + sub[1] (0xA0+17 = 0xB1 = 177) = 241
	if v1 != 241 {
		t.Fatalf("v1 = %d, want 241", v1)
	}
	// 50 + 40 + 30 + 20 + 10 = 150
	if v2 != 150 {
		t.Fatalf("v2 = %d, want 150", v2)
	}
	if v3 != 99 {
		t.Fatalf("v3 = %d, want 99", v3)
	}
}

func writeEbitenCompilerTestModule(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	rootMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("read repo go.mod: %v", err)
	}
	rootSum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatalf("read repo go.sum: %v", err)
	}
	goMod := strings.Replace(string(rootMod), "module github.com/danicat/chibiten", "module ebitencompilertest", 1) +
		"\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.sum"), rootSum, 0o644); err != nil {
		t.Fatalf("write go.sum: %v", err)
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

func encodeCompilerTestPNG(t *testing.T, w, h int, fn func(x, y int) color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, fn(x, y))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func encodeCompilerTestWAV(t *testing.T, sampleRate int, samples int) []byte {
	t.Helper()
	dataBytes := samples * 2
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataBytes))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(dataBytes))
	for i := 0; i < samples; i++ {
		v := int16(math.Sin(2.0*math.Pi*440.0*float64(i)/float64(sampleRate)) * 12000.0)
		_ = binary.Write(&buf, binary.LittleEndian, v)
	}
	return buf.Bytes()
}

func TestBuildEbitenSubsetROMAndBlastEmBoot(t *testing.T) {
	root := repoRoot(t)
	mainSrc := `package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

//chibiten:plane A pal=0
//go:embed assets/stage.png
var stagePNG []byte

//chibiten:plane B pal=1 hscroll=cell
//go:embed assets/bg.png
var bgPNG []byte

//chibiten:plane window pal=2
//go:embed assets/hud.png
var hudPNG []byte

//chibiten:sprite pal=3 frame=16x16
//go:embed assets/sprites.png
var spritesPNG []byte

//chibiten:sfx
//go:embed assets/jump.wav
var jumpWAV []byte

var sinLUT [16]int16

var gemScores = map[int]int{
	1: 100,
	2: 250,
}

func init() {
	for i := 0; i < 16; i++ {
		sinLUT[i] = int16(math.Sin(float64(i)*0.25) * 16.0)
	}
}

type Shot struct {
	X, Y int16
}

type EbitenGame struct {
	frames    uint16
	score     uint16
	gemsLeft  uint16
	shotsLen  uint16
	sinSample int16
	inited    bool
	x         int16
	dir       int16
	stageImg  *ebiten.Image
	bgImg     *ebiten.Image
	hudImg    *ebiten.Image
	spriteImg *ebiten.Image
	audioCtx  *audio.Context
	jumpSFX   *audio.Player
	shots     []Shot
	gems      map[int]uint8
}

var game EbitenGame

func (g *EbitenGame) ensureInit() {
	if g.inited {
		return
	}
	g.inited = true
	g.x = 64
	g.dir = 1
	g.shots = make([]Shot, 0, 8)
	g.gems = make(map[int]uint8, 8)
	g.gems[1] = 1
	g.gems[2] = 1
	g.shots = append(g.shots, Shot{X: g.x, Y: 96})
	g.score = uint16(gemScores[1])
	delete(g.gems, 1)
	g.gemsLeft = uint16(len(g.gems))
	g.shotsLen = uint16(len(g.shots))
	g.sinSample = sinLUT[4]

	rawStage, _, _ := image.Decode(bytes.NewReader(stagePNG))
	g.stageImg = ebiten.NewImageFromImage(rawStage)
	rawBG, _ := png.Decode(bytes.NewReader(bgPNG))
	g.bgImg = ebiten.NewImageFromImage(rawBG)
	rawHUD, _, _ := image.Decode(bytes.NewReader(hudPNG))
	g.hudImg = ebiten.NewImageFromImage(rawHUD)
	rawSpr, _, _ := image.Decode(bytes.NewReader(spritesPNG))
	g.spriteImg = ebiten.NewImageFromImage(rawSpr)

	g.audioCtx = audio.NewContext(44100)
	s, _ := wav.DecodeWithSampleRate(44100, bytes.NewReader(jumpWAV))
	g.jumpSFX, _ = g.audioCtx.NewPlayer(s)
	_ = g.jumpSFX.Rewind()
	g.jumpSFX.Play()
}

func (g *EbitenGame) Update() error {
	g.ensureInit()
	g.frames++
	if ebiten.IsKeyPressed(ebiten.KeyArrowRight) {
		g.x += 2
		g.dir = 1
	}
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.shots = append(g.shots, Shot{X: g.x, Y: 96})
		g.shotsLen = uint16(len(g.shots))
		_ = g.jumpSFX.Rewind()
		g.jumpSFX.Play()
	}
	g.x++
	if g.frames%2 == 0 {
		g.dir = -1
	} else {
		g.dir = 1
	}
	return nil
}

func (g *EbitenGame) Draw(screen *ebiten.Image) {
	screen.Fill(color.RGBA{R: 16, G: 32, B: 64, A: 255})

	var stageOp ebiten.DrawImageOptions
	stageOp.GeoM.Translate(float64(-int(g.x)), 0)
	stageOp.ColorScale.Scale(1, 1, 1, 1)
	screen.DrawImage(g.stageImg, &stageOp)

	band := g.bgImg.SubImage(image.Rect(0, 0, 64, 8)).(*ebiten.Image)
	var bgOp ebiten.DrawImageOptions
	bgOp.GeoM.Translate(float64(-int(g.x>>1)), 0)
	screen.DrawImage(band, &bgOp)

	screen.DrawImage(g.hudImg, nil)

	frame := g.spriteImg.SubImage(image.Rect(0, 0, 16, 16)).(*ebiten.Image)
	var spOp ebiten.DrawImageOptions
	if g.dir < 0 {
		spOp.GeoM.Scale(-1, 1)
		spOp.GeoM.Translate(float64(int(g.x)+16), float64(100+int(g.sinSample)))
	} else {
		spOp.GeoM.Translate(float64(int(g.x)), float64(100+int(g.sinSample)))
	}
	screen.DrawImage(frame, &spOp)
}

func (g *EbitenGame) Layout(ow, oh int) (int, int) {
	return 320, 224
}

func main() {
	ebiten.SetWindowSize(640, 448)
	ebiten.SetWindowTitle("Ebiten Subset Build Test")
	ebiten.SetTPS(60)
	if err := ebiten.RunGame(&game); err != nil {
		panic(err)
	}
}
`
	dir := writeEbitenCompilerTestModule(t, root, map[string]string{
		"main.go": mainSrc,
	})
	writeAssetFile := func(rel string, data []byte) {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	writeAssetFile("assets/stage.png", encodeCompilerTestPNG(t, 64, 32, func(x, y int) color.NRGBA {
		if (x+y)%4 == 0 {
			return color.NRGBA{R: 200, G: 100, B: 40, A: 255}
		}
		return color.NRGBA{R: 40, G: 80, B: 160, A: 255}
	}))
	writeAssetFile("assets/bg.png", encodeCompilerTestPNG(t, 64, 32, func(x, y int) color.NRGBA {
		if y < 16 {
			return color.NRGBA{R: 32, G: 64, B: 192, A: 255}
		}
		return color.NRGBA{R: 64, G: 128, B: 96, A: 255}
	}))
	writeAssetFile("assets/hud.png", encodeCompilerTestPNG(t, 320, 16, func(x, y int) color.NRGBA {
		if x%16 < 8 {
			return color.NRGBA{R: 224, G: 224, B: 224, A: 255}
		}
		return color.NRGBA{R: 16, G: 16, B: 48, A: 255}
	}))
	writeAssetFile("assets/sprites.png", encodeCompilerTestPNG(t, 32, 16, func(x, y int) color.NRGBA {
		if x < 16 {
			return color.NRGBA{R: 224, G: 64, B: 64, A: 255}
		}
		return color.NRGBA{R: 224, G: 224, B: 64, A: 255}
	}))
	writeAssetFile("assets/jump.wav", encodeCompilerTestWAV(t, 22050, 1100))

	outPath := filepath.Join(t.TempDir(), "ebiten_subset.md")
	res, err := BuildToFile(BuildConfig{
		Target: TargetMegaDrive,
		Dir:    dir,
		Title:  "EBITEN SUBSET",
	}, outPath, ".")
	if err != nil {
		t.Fatalf("BuildToFile failed: %v", err)
	}
	if !res.CheckResult.UsesEbitenSubset {
		t.Fatalf("expected UsesEbitenSubset=true")
	}
	if res.CheckResult.DirectiveBake == nil || len(res.CheckResult.DirectiveBake.Assets) != 5 {
		t.Fatalf("expected 5 baked directive assets")
	}
	if bytes.Contains(res.ROM, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("ROM contains raw PNG payload")
	}
	if bytes.Contains(res.ROM, []byte("WAVEfmt ")) {
		t.Fatalf("ROM contains raw WAV payload")
	}

	if testing.Short() {
		t.Skip("skipping BlastEm emulator verification in -short mode")
	}
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		t.Fatalf("blastem is required on PATH: %v", err)
	}

	cmd := exec.Command(blastemPath, "-b", "60", "-D", outPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start blastem: %v", err)
	}
	rd := bufio.NewReader(stdout)
	send := func(pkt string) string {
		t.Helper()
		if _, err := io.WriteString(stdin, rspPacket(pkt)); err != nil {
			t.Fatalf("write RSP %q: %v", pkt, err)
		}
		rep, err := readRSPPacket(rd, 5*time.Second)
		if err != nil {
			t.Fatalf("read RSP %q: %v (stderr: %s)", pkt, err, stderr.String())
		}
		return rep
	}

	haltSeq := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00}
	haltIdx := bytes.Index(res.ROM[0x200:], haltSeq)
	if haltIdx < 6 {
		t.Fatalf("could not locate halt sequence in boot stub")
	}
	jsrIdx := 0x200 + haltIdx - 6
	entryAddr := binary.BigEndian.Uint32(res.ROM[jsrIdx+2 : jsrIdx+6])
	codeBase := entryAddr - res.CompiledUnit.EntryOffset

	drawSym, ok := res.CompiledUnit.Symbols["ebitencompilertest.(*main.EbitenGame).Draw"]
	if !ok {
		t.Fatalf("missing EbitenGame.Draw symbol")
	}
	drawPC := codeBase + drawSym.Offset

	gameSym, ok := res.CompiledUnit.Symbols["ebitencompilertest.game"]
	if !ok {
		t.Fatalf("missing EbitenGame symbol")
	}
	wramDataLen := uint32(len(res.CompiledUnit.Data))
	if wramDataLen%2 != 0 {
		wramDataLen++
	}
	gameAddr := rom.MDWRAMDataStart + gameSym.Offset
	if gameSym.Section == m68k.SecBSS {
		gameAddr = rom.MDWRAMDataStart + wramDataLen + gameSym.Offset
	}

	if rep := send(fmt.Sprintf("Z0,%x,2", drawPC)); rep != "OK" {
		t.Fatalf("Z0 reply = %q", rep)
	}

	var prevVbl uint32
	var prevFrames uint16
	var gotScore, gotGemsLeft, gotShotsLen uint16
	var gotSin int16
	for i := 0; i < 4; i++ {
		rep := send("c")
		if !strings.HasPrefix(rep, "S") && !strings.HasPrefix(rep, "T") {
			t.Fatalf("continue %d reply = %q", i, rep)
		}
		vblHex := send("mff0000,4")
		gameHex := send(fmt.Sprintf("m%x,a", gameAddr))
		var vbl uint32
		var frames, score, gemsLeft, shotsLen uint16
		var sinRaw uint16
		if _, err := fmt.Sscanf(vblHex, "%x", &vbl); err != nil {
			t.Fatalf("parse vblank_count %q: %v", vblHex, err)
		}
		if _, err := fmt.Sscanf(gameHex, "%04x%04x%04x%04x%04x", &frames, &score, &gemsLeft, &shotsLen, &sinRaw); err != nil {
			t.Fatalf("parse game state %q: %v", gameHex, err)
		}
		if i > 0 {
			if vbl <= prevVbl {
				t.Fatalf("vblank_count did not increment: prev=%d cur=%d", prevVbl, vbl)
			}
			if frames <= prevFrames {
				t.Fatalf("game.frames did not increment: prev=%d cur=%d", prevFrames, frames)
			}
		}
		prevVbl = vbl
		prevFrames = frames
		gotScore = score
		gotGemsLeft = gemsLeft
		gotShotsLen = shotsLen
		gotSin = int16(sinRaw)
	}
	_, _ = io.WriteString(stdin, rspPacket("k"))
	_ = stdin.Close()
	_ = cmd.Wait()

	wantSin := int16(math.Sin(4.0*0.25) * 16.0)
	if gotScore != 100 || gotGemsLeft != 1 || gotShotsLen != 1 || gotSin != wantSin {
		t.Fatalf("unexpected runtime state: score=%d(want 100) gemsLeft=%d(want 1) shotsLen=%d(want 1) sin=%d(want %d)",
			gotScore, gotGemsLeft, gotShotsLen, gotSin, wantSin)
	}
}
