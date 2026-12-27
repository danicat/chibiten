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
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/hal/mcd"
	"github.com/danicat/chibiten/internal/mdtest/libretro"
	"github.com/danicat/chibiten/internal/rom"
)

// SegaCDBlastEmResult reports live BlastEm hardware boot, Dual-CPU handshake,
// Word RAM 1M/1M bank-flip, and VBlank verification metrics for a Sega CD disc
// image booted with Chibiten's clean-room universal BIOS.
type SegaCDBlastEmResult struct {
	ReachedMainBin   bool
	MainBinPC        uint32
	WRAMResident     bool
	VBlanks          uint32
	SubReady         bool
	SubFlag          uint8
	MemMode          uint8
	WordRAMBankFlips int
}

// SegaCDDualBuildConfig configures a Dual-CPU Sega CD (1M/1M or 2M Word RAM)
// disc build without requiring a chibiten.toml manifest on disk.
type SegaCDDualBuildConfig struct {
	Dir         string
	Title       string
	Region      string
	WordRAM     string   // "1m" (default) or "2m"
	MainPackage string   // Main-68K Go package (e.g. "./view/cmd")
	SubPackage  string   // Sub-68K Go package (e.g. "./sim/cmd")
	DataDir     string   // Optional directory added to ISO-9660 root
	AudioTracks []string // Optional Red Book CD-DA audio tracks
}

// VerifyLibretroSegaCDConfig configures a Genesis Plus GX Sega CD verification
// run using Chibiten's clean-room universal BIOS (zero retail BIOS required).
type VerifyLibretroSegaCDConfig struct {
	CorePath      string
	Frames        int
	Inputs        []libretro.InputEvent
	ShotFrames    []int
	CaptureFrames []int
	OutDir        string
	CoreOptions   map[string]string
	Thresholds    libretro.VerifyThresholds
}

// StageCleanRoomSegaCDBIOS generates Chibiten's 128 KB clean-room universal
// Sega CD BIOS and writes it as bios_CD_U.bin, bios_CD_E.bin, and bios_CD_J.bin
// inside dir so Genesis Plus GX can boot any US/EU/JP Sega CD image with zero
// proprietary BIOS files.
func StageCleanRoomSegaCDBIOS(dir string) error {
	biosBytes, err := rom.BuildCleanRoomSegaCDBIOS()
	if err != nil {
		return fmt.Errorf("mdtest: BuildCleanRoomSegaCDBIOS: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mdtest: create clean-room BIOS dir %q: %w", dir, err)
	}
	for _, name := range []string{"bios_CD_U.bin", "bios_CD_E.bin", "bios_CD_J.bin"} {
		if err := os.WriteFile(filepath.Join(dir, name), biosBytes, 0o644); err != nil {
			return fmt.Errorf("mdtest: write clean-room BIOS %q: %w", name, err)
		}
	}
	return nil
}

// VerifyLibretroSegaCD boots cuePath in Genesis Plus GX using Chibiten's
// clean-room universal Sega CD BIOS, runs cfg.Frames frames with scripted
// inputs, checks cfg.Thresholds via libretro.CheckThresholds, and returns the
// full verification Report.
//
// If Genesis Plus GX is not installed, VerifyLibretroSegaCD skips the test
// unless CHIBITEN_REQUIRE_VERIFY=1 is set in the environment.
func VerifyLibretroSegaCD(t *testing.T, cuePath string, cfg VerifyLibretroSegaCDConfig) *libretro.Report {
	t.Helper()

	if !libretro.Supported() {
		if os.Getenv("CHIBITEN_REQUIRE_VERIFY") == "1" {
			t.Fatal("mdtest.VerifyLibretroSegaCD: CHIBITEN_REQUIRE_VERIFY=1 but libretro cgo runner is unsupported on this platform")
		}
		t.Skip("libretro cgo runner unsupported on this platform")
	}

	corePath := strings.TrimSpace(cfg.CorePath)
	if corePath == "" {
		corePath = libretro.DefaultCorePath()
	}
	if corePath == "" {
		if os.Getenv("CHIBITEN_REQUIRE_VERIFY") == "1" {
			t.Fatal("mdtest.VerifyLibretroSegaCD: CHIBITEN_REQUIRE_VERIFY=1 but genesis_plus_gx_libretro was not found")
		}
		t.Skip("genesis_plus_gx_libretro not installed (set CHIBITEN_REQUIRE_VERIFY=1 to require)")
	}

	sysDir := filepath.Join(t.TempDir(), "system")
	if err := StageCleanRoomSegaCDBIOS(sysDir); err != nil {
		t.Fatalf("mdtest.VerifyLibretroSegaCD: %v", err)
	}

	frames := cfg.Frames
	if frames <= 0 {
		frames = libretro.DefaultFrames
	}

	rep, err := libretro.Run(libretro.Config{
		CorePath:      corePath,
		SystemDir:     sysDir,
		ContentPath:   cuePath,
		Frames:        frames,
		ShotFrames:    cfg.ShotFrames,
		CaptureFrames: cfg.CaptureFrames,
		OutDir:        cfg.OutDir,
		Inputs:        cfg.Inputs,
		CoreOptions:   cfg.CoreOptions,
	})
	if err != nil {
		t.Fatalf("mdtest.VerifyLibretroSegaCD(%q): libretro.Run failed: %v", cuePath, err)
	}

	if _, err := libretro.CheckThresholds(rep, cfg.Thresholds); err != nil {
		t.Fatalf("mdtest.VerifyLibretroSegaCD(%q): threshold check failed: %v\n  report: frames=%d nonBlack=%d colors=%d unique=%d audioRMS=%.5f audioPeak=%.5f audioActive=%d audioDropouts=%d",
			cuePath, err, rep.FramesRun, rep.NonBlackFrames, rep.UniqueColorsPeak, rep.UniqueFrames,
			rep.AudioRMS, rep.AudioPeak, rep.AudioActiveFrames, rep.AudioDropoutFrames)
	}
	return rep
}

// VerifyBlastEmSegaCD generates Chibiten's clean-room 128 KB universal Sega CD
// BIOS into a temporary config directory, boots cuePath on BlastEm via GDB-RSP,
// verifies execution reaches MAIN.BIN (in Word RAM 2M $00200000 or WRAM-resident
// $00FF0080+), and verifies the VBlank counter at $00FF0000 increments for at
// least minVBlanks ticks.
func VerifyBlastEmSegaCD(t *testing.T, cuePath string, minVBlanks int) *SegaCDBlastEmResult {
	t.Helper()
	res, err := runBlastEmSegaCD(t, cuePath, minVBlanks, false)
	if err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCD: %v", err)
	}
	return res
}

// VerifyBlastEmSegaCDDualCPU boots a Dual-CPU Sega CD (1M/1M or 2M WRAM-resident)
// disc image under BlastEm's GDB-RSP debugger with Chibiten's clean-room BIOS.
// It verifies:
//   - BIOS -> IP -> SP -> MAIN.BIN boot and WRAM relocation ($00FF0080+),
//   - Main-68K VBlank ISR increments at $00FF0000 for at least minVBlanks ticks,
//   - Sub-68K handshake via Gate Array SubFlag ($A1200F) reaching DualFlagReady
//     (0xFF) or active frame sequence, and
//   - Gate Array 1M/1M Word RAM MODE ($A12003 bit 2) and RET bank flips (bit 0).
func VerifyBlastEmSegaCDDualCPU(t *testing.T, cuePath string, minVBlanks int) *SegaCDBlastEmResult {
	t.Helper()
	res, err := runBlastEmSegaCD(t, cuePath, minVBlanks, true)
	if err != nil {
		t.Fatalf("mdtest.VerifyBlastEmSegaCDDualCPU: %v", err)
	}
	return res
}

// TryVerifyBlastEmSegaCDDualCPU is like VerifyBlastEmSegaCDDualCPU but returns
// an error instead of calling t.Fatalf so callers can inspect BlastEm arm64/host
// timeouts or fall back cleanly in diagnostics without silent mocks.
func TryVerifyBlastEmSegaCDDualCPU(t *testing.T, cuePath string, minVBlanks int) (*SegaCDBlastEmResult, error) {
	t.Helper()
	return runBlastEmSegaCD(t, cuePath, minVBlanks, true)
}

func runBlastEmSegaCD(t *testing.T, cuePath string, minVBlanks int, dualCPU bool) (*SegaCDBlastEmResult, error) {
	t.Helper()

	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBlastEmNotFound, err)
	}
	if minVBlanks <= 0 {
		minVBlanks = 5
	}

	biosBytes, err := rom.BuildCleanRoomSegaCDBIOS()
	if err != nil {
		return nil, fmt.Errorf("BuildCleanRoomSegaCDBIOS failed: %w", err)
	}

	tmpHome := t.TempDir()
	biosPath := filepath.Join(tmpHome, "chibiten_cd_bios.bin")
	if err := os.WriteFile(biosPath, biosBytes, 0o644); err != nil {
		return nil, fmt.Errorf("write BIOS: %w", err)
	}

	cfgDir := filepath.Join(tmpHome, ".config", "blastem")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		return nil, fmt.Errorf("mkdir blastem config: %w", err)
	}
	cfgContent := fmt.Sprintf("system {\n\tscd_bios_us %s\n\tscd_bios_jp %s\n\tscd_bios_eu %s\n}\n", biosPath, biosPath, biosPath)
	if err := os.WriteFile(filepath.Join(cfgDir, "blastem.cfg"), []byte(cfgContent), 0o644); err != nil {
		return nil, fmt.Errorf("write blastem.cfg: %w", err)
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
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	var stderr lockedBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start blastem: %w", err)
	}
	defer func() {
		_, _ = io.WriteString(stdin, rspPacket("k"))
		_ = stdin.Close()
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			<-done
		}
	}()

	packets := make(chan rspResult, 8)
	go readRSPLoop(bufio.NewReader(stdout), packets)
	send := func(pkt string, timeout time.Duration) (string, error) {
		if _, err := io.WriteString(stdin, rspPacket(pkt)); err != nil {
			return "", err
		}
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		select {
		case r, ok := <-packets:
			if !ok {
				return "", io.EOF
			}
			return r.s, r.err
		case <-timer.C:
			return "", fmt.Errorf("RSP timeout after %v", timeout)
		}
	}
	readBytes := func(addr uint32, n int) ([]byte, error) {
		rep, err := send(fmt.Sprintf("m%x,%x", addr, n), 5*time.Second)
		if err != nil {
			return nil, err
		}
		b, err := hex.DecodeString(rep)
		if err != nil {
			return nil, fmt.Errorf("readBytes(0x%x,%d): decode %q: %w", addr, n, rep, err)
		}
		if len(b) != n {
			return nil, fmt.Errorf("readBytes(0x%x,%d): got %d bytes from %q", addr, n, len(b), rep)
		}
		return b, nil
	}
	readU32 := func(addr uint32) (uint32, error) {
		b, err := readBytes(addr, 4)
		if err != nil {
			return 0, err
		}
		return binary.BigEndian.Uint32(b), nil
	}
	readU8 := func(addr uint32) (uint8, error) {
		b, err := readBytes(addr, 1)
		if err != nil {
			return 0, err
		}
		return b[0], nil
	}
	readRegsPCAndSP := func() (pc, sp uint32, err error) {
		rep, err := send("g", 3*time.Second)
		if err != nil {
			return 0, 0, err
		}
		// M68K GDB-RSP g-packet: D0..D7 (64 hex), A0..A7 (64 hex), SR (8 hex), PC (8 hex).
		if len(rep) < 144 {
			return 0, 0, fmt.Errorf("short g-packet (%d hex chars): %q", len(rep), rep)
		}
		spBytes, err := hex.DecodeString(rep[120:128])
		if err != nil {
			return 0, 0, fmt.Errorf("decode SP: %w", err)
		}
		pcBytes, err := hex.DecodeString(rep[136:144])
		if err != nil {
			return 0, 0, fmt.Errorf("decode PC: %w", err)
		}
		return binary.BigEndian.Uint32(pcBytes), binary.BigEndian.Uint32(spBytes), nil
	}

	// 1. Break at Word RAM 2M entry ($00200000) to confirm BIOS -> IP -> SP -> MAIN.BIN boot.
	//    Both 2M Word RAM and WRAM-resident Dual-CPU 1M/1M binaries start with a boot stub at $00200000.
	if rep, err := send(fmt.Sprintf("Z0,%x,2", rom.SegaCDWordRAMMain2M), 5*time.Second); err != nil || rep != "OK" {
		return nil, fmt.Errorf("set breakpoint 0x%x: rep=%q err=%v (stderr=%s)", rom.SegaCDWordRAMMain2M, rep, err, stderr.String())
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
		return nil, fmt.Errorf("boot did not reach MAIN.BIN ($200000): %v (PC=%s GA=%s SubVars=%s LBA0=%s stderr=%s)", err, pc, ga, subV, sec0, stderr.String())
	}
	if rep, err := send(fmt.Sprintf("z0,%x,2", rom.SegaCDWordRAMMain2M), 5*time.Second); err != nil || rep != "OK" {
		return nil, fmt.Errorf("clear breakpoint 0x%x: rep=%q err=%v", rom.SegaCDWordRAMMain2M, rep, err)
	}

	// 2. Break at WRAM VBlank ISR ($00FF0008) and verify VBlank counter at $00FF0000 increments.
	//    When dualCPU is true, also inspect saved return PC (verifying WRAM execution at $FF0080+),
	//    SubFlag ($A1200F == DualFlagReady or active sequence), and Gate Array MemMode ($A12003)
	//    for 1M/1M Word RAM RET bank flips.
	if rep, err := send(fmt.Sprintf("Z0,%x,2", rom.SegaCDWRAMVBlankISRAddr), 5*time.Second); err != nil || rep != "OK" {
		return nil, fmt.Errorf("set VBlank breakpoint 0x%x: rep=%q err=%v", rom.SegaCDWRAMVBlankISRAddr, rep, err)
	}

	var (
		lastVbl        uint32
		mainPC         = rom.SegaCDWordRAMMain2M
		wramResident   bool
		subReady       bool
		lastSubFlag    uint8
		lastMemMode    uint8
		havePrevRET    bool
		prevRET        uint8
		bankFlips      int
	)
	for i := 0; i < minVBlanks; i++ {
		if _, err := send("c", 10*time.Second); err != nil {
			return nil, fmt.Errorf("VBlank %d/%d did not fire: %v (stderr=%s)", i+1, minVBlanks, err, stderr.String())
		}
		vbl, err := readU32(rom.MDVBlankCountAddr)
		if err != nil {
			return nil, fmt.Errorf("read VBlank counter: %w", err)
		}
		lastVbl = vbl

		// Inspect the interrupted return PC on the 68K exception frame (SP+2) to detect WRAM execution ($FF0080..$FFFBFF).
		if _, sp, regErr := readRegsPCAndSP(); regErr == nil && sp >= 0x00FF0000 && sp <= 0x00FFFFF8 {
			if retPC, pcErr := readU32(sp + 2); pcErr == nil {
				if retPC >= rom.SegaCDWRAMDataStart && retPC < rom.SegaCDInitialSSP {
					wramResident = true
					mainPC = retPC
				}
			}
		}

		if subFlag, sfErr := readU8(mcd.RegCommSubFlag); sfErr == nil {
			lastSubFlag = subFlag
			if subFlag == mcd.DualFlagReady || subFlag != 0 {
				subReady = true
			}
		}
		if memMode, mmErr := readU8(mcd.RegMemMode + 1); mmErr == nil {
			lastMemMode = memMode
			retBit := memMode & 1
			if havePrevRET && retBit != prevRET {
				bankFlips++
			}
			prevRET = retBit
			havePrevRET = true
		}
	}

	// One extra continue so the last ISR's ADDQ.L #1 executes before reading final count.
	if _, err := send("c", 10*time.Second); err != nil {
		return nil, fmt.Errorf("final VBlank continue failed: %w", err)
	}
	finalVbl, err := readU32(rom.MDVBlankCountAddr)
	if err != nil {
		return nil, fmt.Errorf("read final VBlank counter: %w", err)
	}
	if finalVbl < uint32(minVBlanks) {
		return nil, fmt.Errorf("VBlank counter = %d (prev=%d), want >= %d", finalVbl, lastVbl, minVBlanks)
	}

	res := &SegaCDBlastEmResult{
		ReachedMainBin:   true,
		MainBinPC:        mainPC,
		WRAMResident:     wramResident,
		VBlanks:          finalVbl,
		SubReady:         subReady,
		SubFlag:          lastSubFlag,
		MemMode:          lastMemMode,
		WordRAMBankFlips: bankFlips,
	}

	if dualCPU {
		if !res.WRAMResident {
			return res, fmt.Errorf("dual-CPU Main-68K did not relocate into WRAM ($%08X+): lastPC=$%08X", rom.SegaCDWRAMDataStart, res.MainBinPC)
		}
		if !res.SubReady {
			return res, fmt.Errorf("dual-CPU Sub-68K never signaled ready on SubFlag ($A1200F=0x%02X, want DualFlagReady 0x%02X or active seq)", res.SubFlag, mcd.DualFlagReady)
		}
		if (res.MemMode&0x04) != 0 && res.WordRAMBankFlips == 0 && minVBlanks >= 4 {
			return res, fmt.Errorf("dual-CPU 1M/1M mode ($A12003=0x%02X) recorded 0 Word RAM RET bank flips across %d VBlanks", res.MemMode, minVBlanks)
		}
	}
	return res, nil
}

// SegaCDBuildResult holds the generated ISO/CUE paths, parsed ISO-9660
// filesystem, and RAM footprint metrics from a Sega CD test build.
type SegaCDBuildResult struct {
	ISOPath       string
	CUEPath       string
	ISO           *rom.ParsedISO
	Mode          string
	WordRAM       string
	Layout        string
	MainBinSize   int
	SubBinSize    int
	WordRAMUsed   int
	MainWRAMUsed  uint32
	SubPRGRAMUsed uint32
}

// BuildSegaCD compiles the single-CPU Chibiten main package in pkgDir to a Sega CD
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

	return buildSegaCDWithConfig(t, compiler.BuildConfig{
		Target:        compiler.TargetSegaCD,
		Dir:           pkgDir,
		SegaCDDataDir: dataDir,
	}, ".")
}

// BuildSegaCDDual compiles a Dual-CPU Sega CD project (1M/1M or 2M Word RAM)
// configured by cfg into a bootable ISO-9660 + CUE pair inside t.TempDir().
func BuildSegaCDDual(t *testing.T, cfg SegaCDDualBuildConfig) *SegaCDBuildResult {
	t.Helper()

	if strings.TrimSpace(cfg.Dir) == "" {
		t.Fatal("mdtest.BuildSegaCDDual: Dir must not be empty")
	}
	if strings.TrimSpace(cfg.MainPackage) == "" || strings.TrimSpace(cfg.SubPackage) == "" {
		t.Fatal("mdtest.BuildSegaCDDual: MainPackage and SubPackage are required")
	}
	wordRAM := strings.TrimSpace(cfg.WordRAM)
	if wordRAM == "" {
		wordRAM = compiler.SegaCDWordRAM1M
	}

	return buildSegaCDWithConfig(t, compiler.BuildConfig{
		Target:            compiler.TargetSegaCD,
		Dir:               cfg.Dir,
		Title:             cfg.Title,
		Region:            cfg.Region,
		SegaCDRegion:      cfg.Region,
		SegaCDMode:        compiler.SegaCDModeDualCPU,
		SegaCDWordRAM:     wordRAM,
		SegaCDMainPackage: cfg.MainPackage,
		SegaCDSubPackage:  cfg.SubPackage,
		SegaCDDataDir:     cfg.DataDir,
		SegaCDAudioTracks: cfg.AudioTracks,
	})
}

// BuildSegaCDProject builds a Sega CD project directory (such as
// examples/aethervanguard or examples/cddemo), reading its chibiten.toml
// manifest when present to support Dual-CPU 1M/1M, Dual-CPU 2M, WRAM-resident,
// and Single-CPU 2M builds transparently.
func BuildSegaCDProject(t *testing.T, dir string) *SegaCDBuildResult {
	t.Helper()

	if strings.TrimSpace(dir) == "" {
		t.Fatal("mdtest.BuildSegaCDProject: dir must not be empty")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		t.Fatalf("mdtest.BuildSegaCDProject(%q): abs: %v", dir, err)
	}

	manifest, err := compiler.LoadManifest(absDir)
	if err != nil {
		t.Fatalf("mdtest.BuildSegaCDProject(%q): LoadManifest: %v", absDir, err)
	}

	cfg := compiler.BuildConfig{
		Target: compiler.TargetSegaCD,
		Dir:    absDir,
	}
	var patterns []string
	if manifest != nil {
		cfg.Title = manifest.Title
		cfg.Region = manifest.Region
		cfg.SegaCDRegion = manifest.Region
		cfg.SegaCDMode = manifest.SegaCD.Mode
		cfg.SegaCDWordRAM = manifest.SegaCD.WordRAM
		cfg.SegaCDLayout = manifest.SegaCD.Layout
		cfg.SegaCDMainPackage = manifest.SegaCD.MainPackage
		cfg.SegaCDSubPackage = manifest.SegaCD.SubPackage
		cfg.SegaCDSubRaw = manifest.SegaCD.SubRaw
		cfg.SegaCDDataDir = manifest.SegaCD.DataDir
		cfg.SegaCDAudioTracks = append([]string(nil), manifest.SegaCD.AudioTracks...)
		cfg.SegaCDBIOSPath = manifest.SegaCD.BIOS
		cfg.SegaCDSecurityBlockPath = manifest.SegaCD.SecurityBlock
	}

	mode, err := compiler.NormalizeSegaCDMode(cfg.SegaCDMode)
	if err != nil {
		t.Fatalf("mdtest.BuildSegaCDProject(%q): %v", absDir, err)
	}
	if mode != compiler.SegaCDModeDualCPU {
		patterns = []string{"."}
		// Auto-include project data/ directory if manifest did not set data_dir and it exists.
		if cfg.SegaCDDataDir == "" {
			defaultData := filepath.Join(absDir, "data")
			if info, statErr := os.Stat(defaultData); statErr == nil && info.IsDir() {
				cfg.SegaCDDataDir = defaultData
			}
		}
	}

	return buildSegaCDWithConfig(t, cfg, patterns...)
}

func buildSegaCDWithConfig(t *testing.T, cfg compiler.BuildConfig, patterns ...string) *SegaCDBuildResult {
	t.Helper()

	outDir := t.TempDir()
	isoPath := filepath.Join(outDir, "disc.iso")

	res, err := compiler.BuildToFile(cfg, isoPath, patterns...)
	if err != nil {
		t.Fatalf("mdtest.BuildSegaCD(%q): compiler.BuildToFile failed: %v", cfg.Dir, err)
	}

	if _, err := os.Stat(isoPath); err != nil {
		t.Fatalf("mdtest.BuildSegaCD(%q): missing ISO output %q: %v", cfg.Dir, isoPath, err)
	}
	if res.CUEPath == "" {
		t.Fatalf("mdtest.BuildSegaCD(%q): compiler returned empty CUEPath", cfg.Dir)
	}
	if _, err := os.Stat(res.CUEPath); err != nil {
		t.Fatalf("mdtest.BuildSegaCD(%q): missing CUE output %q: %v", cfg.Dir, res.CUEPath, err)
	}

	parsed, err := rom.ParseISO9660(res.ROM)
	if err != nil {
		t.Fatalf("mdtest.BuildSegaCD(%q): rom.ParseISO9660 failed: %v", cfg.Dir, err)
	}

	out := &SegaCDBuildResult{
		ISOPath:     isoPath,
		CUEPath:     res.CUEPath,
		ISO:         parsed,
		Mode:        res.SegaCDMode,
		WordRAM:     res.SegaCDWordRAM,
		Layout:      res.SegaCDLayout,
		MainBinSize: res.MainBinSize,
		SubBinSize:  res.SubBinSize,
		WordRAMUsed: res.WordRAMUsed,
	}
	if res.MainWRAMProfile != nil {
		out.MainWRAMUsed = res.MainWRAMProfile.TotalBytes
	}
	if res.SubPRGRAMProfile != nil {
		out.SubPRGRAMUsed = res.SubPRGRAMProfile.TotalBytes
	}
	return out
}

// IsBlastEmNotFound reports whether err wraps ErrBlastEmNotFound.
func IsBlastEmNotFound(err error) bool {
	return errors.Is(err, ErrBlastEmNotFound)
}
