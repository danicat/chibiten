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

//go:build !chibiten_md && !chibiten_z80

package mdtest

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/rom"
)

// SegaCDBlastEmResult reports live BlastEm hardware boot and VBlank verification
// metrics for a Sega CD disc image booted with the clean-room universal BIOS.
type SegaCDBlastEmResult struct {
	ReachedMainBin bool
	MainBinPC      uint32
	VBlanks        uint32
}

// VerifyBlastEmSegaCD generates Chibiten's clean-room 128 KB universal Sega CD
// BIOS into a temporary config directory, boots cuePath on BlastEm via GDB-RSP,
// verifies execution reaches MAIN.BIN in Word RAM 2M ($00200000), and verifies
// the VBlank counter at $00FF0000 increments for at least minVBlanks ticks.
func VerifyBlastEmSegaCD(t *testing.T, cuePath string, minVBlanks int) *SegaCDBlastEmResult {
	t.Helper()

	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: blastem not found on PATH: %v", err)
	}
	if minVBlanks <= 0 {
		minVBlanks = 5
	}

	biosBytes, err := rom.BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: BuildCleanRoomSegaCDBIOS failed: %v", err)
	}

	tmpHome := t.TempDir()
	biosPath := filepath.Join(tmpHome, "chibiten_cd_bios.bin")
	if err := os.WriteFile(biosPath, biosBytes, 0o644); err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: write BIOS: %v", err)
	}

	cfgDir := filepath.Join(tmpHome, ".config", "blastem")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: mkdir blastem config: %v", err)
	}
	cfgContent := fmt.Sprintf("system {\n\tscd_bios_us %q\n\tscd_bios_jp %q\n\tscd_bios_eu %q\n}\n", biosPath, biosPath, biosPath)
	if err := os.WriteFile(filepath.Join(cfgDir, "blastem.cfg"), []byte(cfgContent), 0o644); err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: write blastem.cfg: %v", err)
	}

	cmd := exec.Command(blastemPath, "-D", cuePath)
	cmd.Env = append(os.Environ(),
		"HOME="+tmpHome,
		"XDG_CONFIG_HOME="+filepath.Join(tmpHome, ".config"),
		"SDL_VIDEODRIVER=dummy",
		"SDL_AUDIODRIVER=dummy",
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: stdout pipe: %v", err)
	}
	var stderr lockedBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: start blastem: %v", err)
	}
	defer func() {
		_, _ = io.WriteString(stdin, rspPacket("k"))
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	rd := bufio.NewReader(stdout)
	send := func(pkt string, timeout time.Duration) (string, error) {
		if _, err := io.WriteString(stdin, rspPacket(pkt)); err != nil {
			return "", err
		}
		return readRSPPacket(rd, timeout)
	}
	readU32 := func(addr uint32) (uint32, error) {
		rep, err := send(fmt.Sprintf("m%x,4", addr), 5*time.Second)
		if err != nil {
			return 0, err
		}
		b, err := hex.DecodeString(rep)
		if err != nil {
			return 0, fmt.Errorf("readU32(0x%x): decode %q: %w", addr, rep, err)
		}
		if len(b) != 4 {
			return 0, fmt.Errorf("readU32(0x%x): got %d bytes from %q", addr, len(b), rep)
		}
		return binary.BigEndian.Uint32(b), nil
	}

	// 1. Break at Word RAM 2M entry ($00200000) to confirm BIOS -> IP -> SP -> MAIN.BIN boot.
	if rep, err := send(fmt.Sprintf("Z0,%x,2", rom.SegaCDWordRAMMain2M), 5*time.Second); err != nil || rep != "OK" {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: set breakpoint 0x%x: rep=%q err=%v (stderr=%s)", rom.SegaCDWordRAMMain2M, rep, err, stderr.String())
	}
	if _, err := send("c", 15*time.Second); err != nil {
		// Interrupt BlastEm to dump live Main-CPU + Gate Array + Sub-CPU BIOS state on timeout.
		_, _ = stdin.Write([]byte{0x03})
		time.Sleep(100 * time.Millisecond)
		regs, _ := send("g", 2*time.Second)
		ga, _ := send("ma12000,30", 2*time.Second)
		subV, _ := send("m25d00,48", 2*time.Second)
		sec0, _ := send("m25000,40", 2*time.Second)
		pc := ""
		if len(regs) >= 144 {
			pc = regs[136:144]
		}
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: boot did not reach MAIN.BIN ($200000): %v (PC=%s GA=%s SubVars=%s LBA0=%s)", err, pc, ga, subV, sec0)
	}
	if rep, err := send(fmt.Sprintf("z0,%x,2", rom.SegaCDWordRAMMain2M), 5*time.Second); err != nil || rep != "OK" {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: clear breakpoint 0x%x: rep=%q err=%v", rom.SegaCDWordRAMMain2M, rep, err)
	}

	// 2. Break at WRAM VBlank ISR ($00FF0008) and verify VBlank counter at $00FF0000 increments.
	if rep, err := send(fmt.Sprintf("Z0,%x,2", rom.SegaCDWRAMVBlankISRAddr), 5*time.Second); err != nil || rep != "OK" {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: set VBlank breakpoint 0x%x: rep=%q err=%v", rom.SegaCDWRAMVBlankISRAddr, rep, err)
	}
	var lastVbl uint32
	for i := 0; i < minVBlanks; i++ {
		if _, err := send("c", 10*time.Second); err != nil {
			t.Fatalf("mdtest.VerifyBlastEmSegaCD: VBlank %d/%d did not fire: %v (stderr=%s)", i+1, minVBlanks, err, stderr.String())
		}
		vbl, err := readU32(rom.MDVBlankCountAddr)
		if err != nil {
			t.Fatalf("mdtest.VerifyBlastEmSegaCD: read VBlank counter: %v", err)
		}
		lastVbl = vbl
	}
	// One extra continue so the last ISR's ADDQ.L #1 executes before reading final count.
	if _, err := send("c", 10*time.Second); err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: final VBlank continue failed: %v", err)
	}
	finalVbl, err := readU32(rom.MDVBlankCountAddr)
	if err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: read final VBlank counter: %v", err)
	}
	if finalVbl < uint32(minVBlanks) {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: VBlank counter = %d (prev=%d), want >= %d", finalVbl, lastVbl, minVBlanks)
	}

	return &SegaCDBlastEmResult{
		ReachedMainBin: true,
		MainBinPC:      rom.SegaCDWordRAMMain2M,
		VBlanks:        finalVbl,
	}
}

// SegaCDBuildResult holds the generated ISO/CUE paths and parsed ISO-9660
// filesystem from a Sega CD test build.
type SegaCDBuildResult struct {
	ISOPath     string
	CUEPath     string
	ISO         *rom.ParsedISO
	MainBinSize int
	WordRAMUsed int
}

// BuildSegaCD compiles the Chibiten main package in pkgDir to a Sega CD
// ISO-9660 + CUE pair inside t.TempDir(), parses the ISO via rom.ParseISO9660,
// and returns the output paths and parsed disc image.
//
// If dataDir is non-empty, its files are included in the ISO-9660 root
// directory alongside MAIN.BIN.
func BuildSegaCD(t *testing.T, pkgDir string, dataDir string) *SegaCDBuildResult {
	t.Helper()

	if pkgDir == "" {
		t.Fatal("mdtest.BuildSegaCD: pkgDir must not be empty")
	}

	outDir := t.TempDir()
	isoPath := filepath.Join(outDir, "disc.iso")

	res, err := compiler.BuildToFile(compiler.BuildConfig{
		Target:        compiler.TargetSegaCD,
		Dir:           pkgDir,
		SegaCDDataDir: dataDir,
	}, isoPath, ".")
	if err != nil {
		t.Fatalf("mdtest.BuildSegaCD(%q): compiler.BuildToFile failed: %v", pkgDir, err)
	}

	if _, err := os.Stat(isoPath); err != nil {
		t.Fatalf("mdtest.BuildSegaCD(%q): missing ISO output %q: %v", pkgDir, isoPath, err)
	}
	if res.CUEPath == "" {
		t.Fatalf("mdtest.BuildSegaCD(%q): compiler returned empty CUEPath", pkgDir)
	}
	if _, err := os.Stat(res.CUEPath); err != nil {
		t.Fatalf("mdtest.BuildSegaCD(%q): missing CUE output %q: %v", pkgDir, res.CUEPath, err)
	}

	parsed, err := rom.ParseISO9660(res.ROM)
	if err != nil {
		t.Fatalf("mdtest.BuildSegaCD(%q): rom.ParseISO9660 failed: %v", pkgDir, err)
	}

	return &SegaCDBuildResult{
		ISOPath:     isoPath,
		CUEPath:     res.CUEPath,
		ISO:         parsed,
		MainBinSize: res.MainBinSize,
		WordRAMUsed: res.WordRAMUsed,
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
