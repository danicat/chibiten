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

// Package compiler wires Chibiten's end-to-end compilation pipeline from
// Strict Hardware Go validation through IR lowering, optimization, native
// 68000 code generation, linking, and Mega Drive ROM packaging.
package compiler

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/arch/sh2"
	"github.com/danicat/chibiten/internal/arch/z80"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/ir"
	"github.com/danicat/chibiten/internal/rom"
)

// Target identifiers accepted by compiler and CLI.
const (
	TargetMegaDrive = "megadrive"
	TargetZ80       = "z80"
	TargetSegaCD    = "segacd"
	Target32X       = "32x"
	Target32XCD     = "32xcd"

	// Sega CD Main-CPU layout modes for BuildConfig.SegaCDLayout.
	SegaCDLayout2M   = "2m"   // Execute MAIN.BIN from 256 KB Word RAM 2M ($200000); 2 KB top staging slot reserved
	SegaCDLayoutWRAM = "wram" // Relocate <= ~63 KB MAIN.BIN into WRAM ($FF0080), leaving all 256 KB Word RAM free for 1M/1M

	// Sega CD execution modes for BuildConfig.SegaCDMode / [segacd].mode.
	SegaCDModeSingle  = "single-cpu" // Default single-CPU Sega CD build (Main in 2M or WRAM + built-in/extended SP)
	SegaCDModeDualCPU = "dual-cpu"   // Native Dual-CPU Sega CD build (Main-68K WRAM + Sub-68K PRG-RAM)

	// Sega CD Word RAM modes for Dual-CPU builds (BuildConfig.SegaCDWordRAM / [segacd].word_ram).
	SegaCDWordRAM1M = "1m" // Default for dual-cpu: 1M/1M pipelined double-buffered Word RAM
	SegaCDWordRAM2M = "2m" // Opt-in for dual-cpu: contiguous 256 KB 2M Word RAM (heavy Graphics ASIC)

	// Sega 32X execution modes for BuildConfig.S32XMode / -32x-mode.
	S32XModeSingleCPU = "single-cpu" // Single main68k Go package + Chibiten SH-2 service/handshake stub
	S32XModeMultiCPU  = "multi-cpu"  // Multi-CPU 32X build (Main-68K, Master SH-2, and/or Slave SH-2 Go packages)
)

// NormalizeS32XMode normalizes and validates a Sega 32X execution mode.
func NormalizeS32XMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "single", S32XModeSingleCPU:
		return S32XModeSingleCPU, nil
	case "multi", S32XModeMultiCPU:
		return S32XModeMultiCPU, nil
	default:
		return "", fmt.Errorf("compiler: unsupported 32X mode %q (want %q or %q)", mode, S32XModeSingleCPU, S32XModeMultiCPU)
	}
}

// NormalizeSegaCDMode normalizes and validates a Sega CD architecture mode.
func NormalizeSegaCDMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "single", SegaCDModeSingle:
		return SegaCDModeSingle, nil
	case "dual", SegaCDModeDualCPU:
		return SegaCDModeDualCPU, nil
	default:
		return "", fmt.Errorf("compiler: unsupported Sega CD mode %q (want %q or %q)", mode, SegaCDModeSingle, SegaCDModeDualCPU)
	}
}

// NormalizeSegaCDWordRAM normalizes and validates a Dual-CPU Sega CD Word RAM mode.
func NormalizeSegaCDWordRAM(wordRAM string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(wordRAM)) {
	case "", SegaCDWordRAM1M, "1m/1m":
		return SegaCDWordRAM1M, nil
	case SegaCDWordRAM2M:
		return SegaCDWordRAM2M, nil
	default:
		return "", fmt.Errorf("compiler: unsupported Sega CD word_ram %q (want %q or %q)", wordRAM, SegaCDWordRAM1M, SegaCDWordRAM2M)
	}
}

// NormalizeSegaCDLayout normalizes and validates a Sega CD Main-CPU layout mode.
func NormalizeSegaCDLayout(layout string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(layout)) {
	case "", SegaCDLayout2M:
		return SegaCDLayout2M, nil
	case SegaCDLayoutWRAM, "1m", "1m/1m":
		return SegaCDLayoutWRAM, nil
	default:
		return "", fmt.Errorf("compiler: unsupported Sega CD layout %q (want %q or %q)", layout, SegaCDLayout2M, SegaCDLayoutWRAM)
	}
}

// TargetInfo describes a console build target and its readiness status.
type TargetInfo struct {
	Name   string
	Status string
	Notes  string
}

// Targets returns all known Chibiten console targets in display order.
func Targets() []TargetInfo {
	return []TargetInfo{
		{
			Name:   TargetMegaDrive,
			Status: "ready",
			Notes:  "Sega Mega Drive / Genesis (Motorola 68000, VDP H40, SN76489 PSG, .md ROM)",
		},
		{
			Name:   TargetZ80,
			Status: "ready",
			Notes:  "Sega Mega Drive Zilog Z80 co-processor (YM2612 FM, SN76489 PSG, 8 KB Z80 RAM binary)",
		},
		{
			Name:   TargetSegaCD,
			Status: "ready",
			Notes:  "Sega CD expansion (dual 68000, 256 KB Word RAM, RF5C164 PCM, CD-DA, ISO-9660 .iso/.cue)",
		},
		{
			Name:   Target32X,
			Status: "ready",
			Notes:  "Sega 32X expansion (Master/Slave Hitachi SH-2, dual overlay framebuffers, PWM, .32x ROM)",
		},
		{
			Name:   Target32XCD,
			Status: "ready",
			Notes:  "Sega 32X CD expansion (4-CPU + Z80: Main-68K, Sub-68K, Master/Slave SH-2 SDRAM, ISO-9660 .iso/.cue)",
		},
	}
}

// NormalizeTarget maps accepted target aliases onto canonical target names.
func NormalizeTarget(target string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(target))
	if norm == "" {
		return TargetMegaDrive, nil
	}
	switch norm {
	case TargetMegaDrive, "md", "genesis":
		return TargetMegaDrive, nil
	case TargetZ80, "md-z80":
		return TargetZ80, nil
	case TargetSegaCD, "mcd", "megacd":
		return TargetSegaCD, nil
	case Target32X, "m32x", "mega32x":
		return Target32X, nil
	case Target32XCD, "m32xcd", "scd32x":
		return Target32XCD, nil
	default:
		return "", fmt.Errorf("compiler: unsupported target %q (ready: %s, %s, %s, %s, %s)",
			target, TargetMegaDrive, TargetZ80, TargetSegaCD, Target32X, Target32XCD)
	}
}

// CheckConfig configures Strict Hardware Go package loading and validation.
type CheckConfig struct {
	Target     string
	Dir        string
	BuildFlags []string
	WRAMBudget uint32
}

// BuildConfig configures an end-to-end console ROM or disc image build.
type BuildConfig struct {
	Target        string
	Dir           string
	BuildFlags    []string
	WRAMBudget    uint32
	Copyright     string
	Title         string
	OverseasTitle string
	Serial        string
	Region        string
	EnableSRAM    bool
	SRAMStart     uint32
	SRAMEnd       uint32
	SRAMExplicit  bool
	TitleExplicit bool

	// Sega CD (TargetSegaCD) options.
	SegaCDRegion            string   // "us", "eu", "jp" (defaults to "us")
	SegaCDBIOSPath          string   // Path to user-supplied Sega CD BIOS for local security block extraction
	SegaCDSecurityBlockPath string   // Path to raw <=0x600-byte region security block
	SegaCDDataDir           string   // Optional directory of files added to ISO-9660 root alongside MAIN.BIN
	SegaCDAudioTracks       []string // Optional Red Book CD-DA audio tracks (.wav/.bin) for Track 02..99
	SegaCDMode              string   // "" / "single-cpu" (default) or "dual-cpu"
	SegaCDWordRAM           string   // Dual-CPU Word RAM mode: "1m" (default) or "2m"
	SegaCDMainPackage       string   // Dual-CPU Main-68K Go package (e.g. "./view")
	SegaCDSubPackage        string   // Sub-68K Go package ("./sim" in dual-cpu, or optional custom SP in single-cpu)
	SegaCDSubRaw            bool     // When true, single-CPU -cd-sub replaces the entire $006000 SP; when false, extends built-in SP dispatcher
	SegaCDLayout            string   // Single-CPU Main layout: "2m" (default) or "wram" (WRAM-resident 1M/1M mode)

	// Sega 32X (Target32X) options.
	S32XMode          string // "" / "single-cpu" (default) or "multi-cpu"
	S32XMainPackage   string // Optional Main-68K Go package in multi-cpu mode
	S32XMasterPackage string // Optional Master SH-2 Go package in multi-cpu mode
	S32XSlavePackage  string // Optional Slave SH-2 Go package in multi-cpu mode
}

// SegaCDCPUProfile holds exact linked memory metrics for a RAM-resident Sega CD
// 68000 binary (Main-68K WRAM or Sub-68K PRG-RAM).
type SegaCDCPUProfile struct {
	CodeBytes     uint32 // Linked .text size in bytes
	RodataBytes   uint32 // Linked .rodata size in bytes
	DataBytes     uint32 // Linked .data size in bytes
	BSSBytes      uint32 // Linked .bss size in bytes
	StackBytes    uint32 // Estimated worst-case call stack size in bytes (or reserved stack)
	TotalBytes    uint32 // Linked image bytes (ImageEnd - ImageBase) + StackBytes
	BudgetBytes   uint32 // Usable RAM budget for this CPU
	HeadroomBytes int64  // BudgetBytes - TotalBytes (negative if over budget)
	ImageBase     uint32 // Start address in RAM (e.g. $FF0080 Main WRAM or $008080 Sub PRG-RAM)
	ImageEnd      uint32 // End address after .bss (dynamic cache may start above this)
	CacheBase     uint32 // Sub-68K PRG-RAM dynamic asset cache start (8-byte aligned; 0 for Main-68K)
	CacheBytes    uint32 // Sub-68K PRG-RAM dynamic asset cache capacity in bytes (0 for Main-68K)
}

// BuildResult holds the compiled console ROM/ISO image and intermediate artifacts.
type BuildResult struct {
	Target            string
	SegaCDMode        string
	SegaCDWordRAM     string
	SegaCDLayout      string
	S32XMode          string
	ROM               []byte
	CUEPath           string
	WordRAMUsed       int
	MainBinSize       int
	SubBinSize        int
	SH2BinSize        int
	SH2SDRAMBytes     uint32
	MainWRAMProfile   *SegaCDCPUProfile
	SubPRGRAMProfile  *SegaCDCPUProfile
	CodeProfile       *CodeProfile
	SubCodeProfile    *CodeProfile
	FrameStateName    string
	FrameStateBytes   uint32
	CheckResult       *checker.Result
	SubCheckResult    *checker.Result
	MasterCheckResult *checker.Result
	SlaveCheckResult  *checker.Result
	Program           *ir.Program
	SubProgram        *ir.Program
	CompiledUnit      *m68k.CompiledUnit
	SubCompiledUnit   *m68k.CompiledUnit
	SH2MasterUnit     *sh2.CompiledUnit
	SH2SlaveUnit      *sh2.CompiledUnit
	SH2Linked         *sh2.DualLinkedImage
	Z80Image          *z80.LinkedImage
	Z80Images         []*z80.LinkedImage
}

// Check loads Go packages for the configured target and runs Strict Hardware Go v1 validation.
func Check(cfg CheckConfig, patterns ...string) (*checker.Result, error) {
	if len(patterns) == 0 {
		return nil, fmt.Errorf("compiler: at least one package pattern is required")
	}
	target, err := NormalizeTarget(cfg.Target)
	if err != nil {
		return nil, err
	}
	flags := cfg.BuildFlags
	wramBudget := cfg.WRAMBudget
	switch target {
	case TargetSegaCD:
		if len(flags) == 0 {
			flags = []string{"-tags=chibiten_md,chibiten_scd,chibiten_console,chibiten_target_scd,chibiten_cpu_m68k"}
		}
		if wramBudget == 0 {
			wramBudget = segaCDMainWRAMBudget
		}
	case TargetZ80:
		if len(flags) == 0 {
			flags = []string{"-tags=chibiten_md,chibiten_z80,chibiten_console,chibiten_target_md,chibiten_cpu_z80"}
		}
		if wramBudget == 0 {
			wramBudget = uint32(z80.InitialSP)
		}
	case Target32X:
		if len(flags) == 0 {
			flags = s32xMainBuildFlags
		}
	case Target32XCD:
		if len(flags) == 0 {
			flags = s32xcdSingleMainBuildFlags
		}
		if wramBudget == 0 {
			wramBudget = segaCDMainWRAMBudget
		}
	default:
		flags = defaultBuildFlags(flags)
	}
	roots, err := loadPackages(cfg.Dir, flags, patterns...)
	if err != nil {
		return nil, err
	}
	return checker.CheckPackages(checker.Config{
		Dir:        cfg.Dir,
		BuildFlags: flags,
		WRAMBudget: wramBudget,
	}, roots)
}

// Build compiles Go packages into a target console binary image, failing fast on
// unsupported expansion targets or any validation, lowering, codegen, or link error.
func Build(cfg BuildConfig, patterns ...string) (*BuildResult, error) {
	target, err := NormalizeTarget(cfg.Target)
	if err != nil {
		return nil, err
	}

	if len(patterns) == 0 {
		cdMode, cdModeErr := NormalizeSegaCDMode(cfg.SegaCDMode)
		_, s32xModeErr := NormalizeS32XMode(cfg.S32XMode)
		hasDualCDMain := target == TargetSegaCD && cdModeErr == nil && cdMode == SegaCDModeDualCPU && strings.TrimSpace(cfg.SegaCDMainPackage) != ""
		has32XPkg := (target == Target32X || target == Target32XCD) && s32xModeErr == nil &&
			(strings.TrimSpace(cfg.S32XMainPackage) != "" || strings.TrimSpace(cfg.S32XMasterPackage) != "" || strings.TrimSpace(cfg.S32XSlavePackage) != "" || strings.TrimSpace(cfg.SegaCDMainPackage) != "")
		if !hasDualCDMain && !has32XPkg {
			return nil, fmt.Errorf("compiler: at least one package pattern is required")
		}
	}

	switch target {
	case TargetMegaDrive:
		// Supported target; continue below.
	case TargetZ80:
		return buildZ80(cfg, patterns...)
	case TargetSegaCD:
		return buildSegaCD(cfg, patterns...)
	case Target32X:
		return build32X(cfg, patterns...)
	case Target32XCD:
		return build32XCD(cfg, patterns...)
	default:
		return nil, fmt.Errorf("compiler: unsupported target %q", target)
	}

	flags := defaultBuildFlags(cfg.BuildFlags)
	roots, err := loadPackages(cfg.Dir, flags, patterns...)
	if err != nil {
		return nil, err
	}

	checkRes, err := checker.CheckPackages(checker.Config{
		Dir:        cfg.Dir,
		BuildFlags: flags,
		WRAMBudget: cfg.WRAMBudget,
	}, roots)
	if err != nil {
		return nil, fmt.Errorf("compiler: strict hardware go check failed:\n%w", err)
	}

	if !hasMainPackage(roots) {
		return nil, fmt.Errorf("compiler: build requires a main package with func main()")
	}

	var runtimePkgs []*packages.Package
	if checkRes.UsesEbitenSubset {
		runtimePkgs, err = loadPackages(cfg.Dir, flags, "github.com/danicat/chibiten/internal/ebitenrt")
		if err != nil {
			return nil, fmt.Errorf("compiler: failed to load ebiten runtime: %w", err)
		}
		for _, rp := range runtimePkgs {
			if len(rp.Errors) > 0 {
				return nil, fmt.Errorf("compiler: ebiten runtime package %s load error: %s", rp.PkgPath, rp.Errors[0].Error())
			}
		}
	}

	prog, err := ir.LowerPackages(ir.LowerConfig{
		Target:        "md",
		Dir:           cfg.Dir,
		BuildFlags:    flags,
		RuntimePkgs:   runtimePkgs,
		DirectiveBake: checkRes.DirectiveBake,
	}, roots)
	if err != nil {
		return nil, fmt.Errorf("compiler: IR lowering failed: %w", err)
	}
	if len(prog.Units) < 1 || prog.Units[0] == nil || prog.Units[0].Arch != ir.ArchM68k {
		return nil, fmt.Errorf("compiler: expected primary Mega Drive 68000 CPUUnit, got %d units", len(prog.Units))
	}
	unit := prog.Units[0]
	if unit.Entry == nil {
		return nil, fmt.Errorf("compiler: missing entry function (expected package main with func main())")
	}

	if err := ir.OptimizeProgram(prog); err != nil {
		return nil, fmt.Errorf("compiler: IR optimization failed: %w", err)
	}

	// Compile and link any embedded Z80 coprocessor CPUUnits lowered from z80.Launch(...)
	// and patch their linked 8 KB binaries into the 68000 unit's .rodata blobs.
	var z80Images []*z80.LinkedImage
	if len(prog.Units) > 1 {
		roByName := make(map[string]*ir.Global, len(unit.Rodata))
		for _, g := range unit.Rodata {
			if g != nil {
				roByName[g.Name] = g
			}
		}
		for _, sub := range prog.Units[1:] {
			if sub == nil || sub.Arch != ir.ArchZ80 {
				return nil, fmt.Errorf("compiler: unsupported coprocessor CPUUnit %v in Mega Drive build", sub)
			}
			zcu, err := z80.CompileUnit(sub)
			if err != nil {
				return nil, fmt.Errorf("compiler: embedded Z80 unit %s codegen failed: %w", sub.Name, err)
			}
			zimg, err := z80.Link(zcu)
			if err != nil {
				return nil, fmt.Errorf("compiler: embedded Z80 unit %s link failed: %w", sub.Name, err)
			}
			blobGlob := roByName[sub.EmbeddedBlobSym]
			strGlob := roByName[sub.EmbeddedStrSym]
			if blobGlob == nil && strGlob == nil {
				// Dead branch (e.g. z80.Launch guarded by compile-time target check) was DCE'd.
				continue
			}
			if blobGlob == nil || strGlob == nil {
				return nil, fmt.Errorf("compiler: missing host .rodata symbols (%s, %s) for embedded Z80 unit %s",
					sub.EmbeddedBlobSym, sub.EmbeddedStrSym, sub.Name)
			}
			blobGlob.InitData = append([]byte(nil), zimg.Binary...)
			blobGlob.Type = ir.ArrayType(ir.U8Type, uint32(len(zimg.Binary)))
			if len(strGlob.InitData) < 8 {
				strGlob.InitData = make([]byte, 8)
			}
			binary.BigEndian.PutUint32(strGlob.InitData[4:8], uint32(len(zimg.Binary)))
			z80Images = append(z80Images, zimg)
		}
		if err := ir.LayoutUnit(unit); err != nil {
			return nil, fmt.Errorf("compiler: re-layout after Z80 embedding failed: %w", err)
		}
	}

	compiled, err := m68k.CompileUnit(unit)
	if err != nil {
		return nil, fmt.Errorf("compiler: 68000 codegen failed: %w", err)
	}

	romMeta := checkRes.ROMMetadata
	title := cfg.Title
	if !cfg.TitleExplicit && title == "" {
		title = romMeta.Title
	}
	overseasTitle := cfg.OverseasTitle
	if overseasTitle == "" {
		overseasTitle = romMeta.OverseasTitle
	}
	copyright := cfg.Copyright
	if copyright == "" {
		copyright = romMeta.Copyright
	}
	serial := cfg.Serial
	if serial == "" {
		serial = romMeta.Serial
	}
	region := cfg.Region
	if region == "" {
		region = romMeta.Region
	}
	enableSRAM := cfg.EnableSRAM
	sramStart := cfg.SRAMStart
	sramEnd := cfg.SRAMEnd
	if !cfg.SRAMExplicit && !cfg.EnableSRAM {
		enableSRAM = romMeta.EnableSRAM
	}
	if enableSRAM && sramStart == 0 && sramEnd == 0 && romMeta.EnableSRAM {
		sramStart = romMeta.SRAMStart
		sramEnd = romMeta.SRAMEnd
	}

	romBytes, err := rom.BuildMegaDriveROM(rom.MegaDriveConfig{
		Copyright:     copyright,
		DomesticTitle: title,
		OverseasTitle: overseasTitle,
		Serial:        serial,
		Region:        region,
		EnableSRAM:    enableSRAM,
		SRAMStart:     sramStart,
		SRAMEnd:       sramEnd,
		Unit:          compiled,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: ROM link/package failed: %w", err)
	}

	var firstZ80 *z80.LinkedImage
	if len(z80Images) > 0 {
		firstZ80 = z80Images[0]
	}

	return &BuildResult{
		Target:       target,
		ROM:          romBytes,
		CodeProfile:  ProfileM68kUnit(compiled, prog),
		CheckResult:  checkRes,
		Program:      prog,
		CompiledUnit: compiled,
		Z80Image:     firstZ80,
		Z80Images:    z80Images,
	}, nil
}

// BuildToFile runs Build and writes the resulting ROM or ISO image to outPath.
// For TargetSegaCD, a matching CUE sheet is also written alongside outPath and
// recorded in res.CUEPath.
func BuildToFile(cfg BuildConfig, outPath string, patterns ...string) (*BuildResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return nil, fmt.Errorf("compiler: output path must not be empty")
	}
	res, err := Build(cfg, patterns...)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("compiler: create output directory %q: %w", dir, err)
		}
	}
	var stagedTracks []string
	if res.Target == TargetSegaCD || res.Target == Target32XCD {
		var stageErr error
		stagedTracks, stageErr = stageSegaCDAudioTracks(dir, cfg.SegaCDAudioTracks)
		if stageErr != nil {
			return nil, stageErr
		}
	}
	if err := os.WriteFile(outPath, res.ROM, 0o644); err != nil {
		return nil, fmt.Errorf("compiler: write output %q: %w", outPath, err)
	}
	if res.Target == TargetSegaCD || res.Target == Target32XCD {
		cuePath := cuePathForISO(outPath)
		cue := rom.GenerateCUE(filepath.Base(outPath), stagedTracks)
		if err := os.WriteFile(cuePath, []byte(cue), 0o644); err != nil {
			return nil, fmt.Errorf("compiler: write CUE %q: %w", cuePath, err)
		}
		res.CUEPath = cuePath
	}
	return res, nil
}

func buildZ80(cfg BuildConfig, patterns ...string) (*BuildResult, error) {
	flags := cfg.BuildFlags
	if len(flags) == 0 {
		flags = []string{"-tags=chibiten_md,chibiten_z80,chibiten_console,chibiten_target_md,chibiten_cpu_z80"}
	}
	roots, err := loadPackages(cfg.Dir, flags, patterns...)
	if err != nil {
		return nil, err
	}
	wramBudget := cfg.WRAMBudget
	if wramBudget == 0 {
		wramBudget = uint32(z80.InitialSP)
	}
	checkRes, err := checker.CheckPackages(checker.Config{
		Dir:        cfg.Dir,
		BuildFlags: flags,
		WRAMBudget: wramBudget,
	}, roots)
	if err != nil {
		return nil, fmt.Errorf("compiler: strict hardware go check (z80) failed:\n%w", err)
	}
	if !hasMainPackage(roots) {
		return nil, fmt.Errorf("compiler: z80 build requires a main package with func main()")
	}

	prog, err := ir.LowerPackages(ir.LowerConfig{
		Target:        "z80",
		Dir:           cfg.Dir,
		BuildFlags:    flags,
		DirectiveBake: checkRes.DirectiveBake,
	}, roots)
	if err != nil {
		return nil, fmt.Errorf("compiler: z80 IR lowering failed: %w", err)
	}
	if len(prog.Units) != 1 || prog.Units[0] == nil {
		return nil, fmt.Errorf("compiler: expected 1 Z80 CPUUnit, got %d", len(prog.Units))
	}
	if err := ir.OptimizeProgram(prog); err != nil {
		return nil, fmt.Errorf("compiler: z80 IR optimization failed: %w", err)
	}
	cu, err := z80.CompileUnit(prog.Units[0])
	if err != nil {
		return nil, fmt.Errorf("compiler: z80 codegen failed: %w", err)
	}
	img, err := z80.Link(cu)
	if err != nil {
		return nil, fmt.Errorf("compiler: z80 link failed: %w", err)
	}
	return &BuildResult{
		Target:      TargetZ80,
		ROM:         img.Binary,
		CheckResult: checkRes,
		Program:     prog,
		Z80Image:    img,
	}, nil
}

func defaultBuildFlags(flags []string) []string {
	if len(flags) > 0 {
		return flags
	}
	return []string{"-tags=chibiten_md,chibiten_console,chibiten_target_md,chibiten_cpu_m68k"}
}

func loadPackages(dir string, flags []string, patterns ...string) ([]*packages.Package, error) {
	loadCfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
			packages.NeedImports | packages.NeedModule,
		Dir:        dir,
		BuildFlags: flags,
	}
	roots, err := packages.Load(loadCfg, patterns...)
	if err != nil {
		return nil, fmt.Errorf("compiler: failed to load packages: %w", err)
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("compiler: no packages matched %v", patterns)
	}
	return roots, nil
}

func hasMainPackage(roots []*packages.Package) bool {
	for _, r := range roots {
		if r != nil && r.Name == "main" && r.Types != nil {
			if r.Types.Scope().Lookup("main") != nil {
				return true
			}
		}
	}
	return false
}
