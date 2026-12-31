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
	"fmt"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/arch/sh2"
	"github.com/danicat/chibiten/internal/arch/z80"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/ir"
	"github.com/danicat/chibiten/internal/rom"
)

var (
	s32xMainBuildFlags   = []string{"-tags=chibiten_md,chibiten_console,chibiten_target_32x,chibiten_cpu_m68k"}
	s32xMasterBuildFlags = []string{"-tags=chibiten_console,chibiten_target_32x,chibiten_cpu_sh2,chibiten_cpu_sh2_master"}
	s32xSlaveBuildFlags  = []string{"-tags=chibiten_console,chibiten_target_32x,chibiten_cpu_sh2,chibiten_cpu_sh2_slave"}
)

// S32XMultiCheckConfig configures Strict Hardware Go validation for a
// multi-CPU Sega 32X project (Main-68K, Master SH-2, and/or Slave SH-2).
type S32XMultiCheckConfig struct {
	Dir           string
	MainPackage   string
	MasterPackage string
	SlavePackage  string
}

// S32XMultiCheckResult holds per-core validation results for a multi-CPU 32X project.
type S32XMultiCheckResult struct {
	MainPackage   string
	MasterPackage string
	SlavePackage  string
	MainCheck     *checker.Result
	MasterCheck   *checker.Result
	SlaveCheck    *checker.Result
}

// Check32XMulti validates each configured CPU package (Main-68K, Master SH-2,
// Slave SH-2) under its orthogonal 32X build tags and memory budget.
func Check32XMulti(cfg S32XMultiCheckConfig) (*S32XMultiCheckResult, error) {
	mainPkg := strings.TrimSpace(cfg.MainPackage)
	masterPkg := strings.TrimSpace(cfg.MasterPackage)
	slavePkg := strings.TrimSpace(cfg.SlavePackage)
	if mainPkg == "" && masterPkg == "" && slavePkg == "" {
		return nil, fmt.Errorf("compiler: 32X multi-cpu check requires at least one of -32x-main, -32x-master, or -32x-slave")
	}

	res := &S32XMultiCheckResult{
		MainPackage:   mainPkg,
		MasterPackage: masterPkg,
		SlavePackage:  slavePkg,
	}

	var firstErr error
	if mainPkg != "" {
		roots, err := loadPackages(cfg.Dir, s32xMainBuildFlags, mainPkg)
		if err != nil {
			return res, fmt.Errorf("compiler: load 32X Main-68K package %q: %w", mainPkg, err)
		}
		chk, err := checker.CheckPackages(checker.Config{
			Dir:        cfg.Dir,
			BuildFlags: s32xMainBuildFlags,
		}, roots)
		res.MainCheck = chk
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("compiler: strict hardware go check (32x main68k %q) failed:\n%w", mainPkg, err)
		} else if err == nil && !hasMainPackage(roots) && firstErr == nil {
			firstErr = fmt.Errorf("compiler: 32X Main-68K package %q must be package main with func main()", mainPkg)
		}
	}

	if masterPkg != "" {
		roots, err := loadPackages(cfg.Dir, s32xMasterBuildFlags, masterPkg)
		if err != nil {
			return res, fmt.Errorf("compiler: load 32X Master SH-2 package %q: %w", masterPkg, err)
		}
		chk, err := checker.CheckPackages(checker.Config{
			Dir:        cfg.Dir,
			BuildFlags: s32xMasterBuildFlags,
			WRAMBudget: rom.S32XSDRAMSize,
		}, roots)
		res.MasterCheck = chk
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("compiler: strict hardware go check (32x sh2_master %q) failed:\n%w", masterPkg, err)
		} else if err == nil && !hasMainPackage(roots) && firstErr == nil {
			firstErr = fmt.Errorf("compiler: 32X Master SH-2 package %q must be package main with func main()", masterPkg)
		}
	}

	if slavePkg != "" {
		roots, err := loadPackages(cfg.Dir, s32xSlaveBuildFlags, slavePkg)
		if err != nil {
			return res, fmt.Errorf("compiler: load 32X Slave SH-2 package %q: %w", slavePkg, err)
		}
		chk, err := checker.CheckPackages(checker.Config{
			Dir:        cfg.Dir,
			BuildFlags: s32xSlaveBuildFlags,
			WRAMBudget: rom.S32XSDRAMSize,
		}, roots)
		res.SlaveCheck = chk
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("compiler: strict hardware go check (32x sh2_slave %q) failed:\n%w", slavePkg, err)
		} else if err == nil && !hasMainPackage(roots) && firstErr == nil {
			firstErr = fmt.Errorf("compiler: 32X Slave SH-2 package %q must be package main with func main()", slavePkg)
		}
	}

	return res, firstErr
}

func build32X(cfg BuildConfig, patterns ...string) (*BuildResult, error) {
	mode, err := NormalizeS32XMode(cfg.S32XMode)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.S32XMasterPackage) != "" || strings.TrimSpace(cfg.S32XSlavePackage) != "" {
		mode = S32XModeMultiCPU
	}

	mainPkg := strings.TrimSpace(cfg.S32XMainPackage)
	masterPkg := strings.TrimSpace(cfg.S32XMasterPackage)
	slavePkg := strings.TrimSpace(cfg.S32XSlavePackage)

	if mode == S32XModeSingleCPU {
		if len(patterns) == 0 && mainPkg == "" {
			return nil, fmt.Errorf("compiler: 32X single-cpu build requires a package pattern")
		}
	} else {
		if mainPkg == "" && len(patterns) > 0 {
			mainPkg = patterns[0]
		}
		if mainPkg == "" && masterPkg == "" && slavePkg == "" {
			return nil, fmt.Errorf("compiler: 32X multi-cpu build requires at least one of -32x-main, -32x-master, or -32x-slave")
		}
	}

	var (
		mainCheck  *checker.Result
		mainProg   *ir.Program
		mainUnit   *m68k.CompiledUnit
		z80Images  []*z80.LinkedImage
		romMeta    checker.ROMMetadata
		masterChk  *checker.Result
		masterUnit *sh2.CompiledUnit
		slaveChk   *checker.Result
		slaveUnit  *sh2.CompiledUnit
	)

	// 1. Compile Main-68K package (always present in single-cpu; optional in multi-cpu).
	if mode == S32XModeSingleCPU || mainPkg != "" {
		mainPatterns := patterns
		if mainPkg != "" {
			mainPatterns = []string{mainPkg}
		}
		mainFlags := cfg.BuildFlags
		if len(mainFlags) == 0 {
			mainFlags = s32xMainBuildFlags
		}
		mRes, chk, err := compile32XMainUnit(cfg.Dir, mainFlags, cfg.WRAMBudget, mainPatterns...)
		if err != nil {
			return nil, err
		}
		mainCheck = chk
		mainProg = mRes.prog
		mainUnit = mRes.compiled
		z80Images = mRes.z80Images
		romMeta = chk.ROMMetadata
	}

	// 2. Compile Master SH-2 package (multi-cpu mode).
	if masterPkg != "" {
		cu, chk, err := compile32XSH2Unit(cfg.Dir, s32xMasterBuildFlags, "sh2_master", ir.ArchSH2Master, masterPkg)
		if err != nil {
			return nil, err
		}
		masterUnit = cu
		masterChk = chk
		if romMeta.Title == "" {
			romMeta = chk.ROMMetadata
		}
	}

	// 3. Compile Slave SH-2 package (multi-cpu mode).
	if slavePkg != "" {
		cu, chk, err := compile32XSH2Unit(cfg.Dir, s32xSlaveBuildFlags, "sh2_slave", ir.ArchSH2Slave, slavePkg)
		if err != nil {
			return nil, err
		}
		slaveUnit = cu
		slaveChk = chk
		if romMeta.Title == "" {
			romMeta = chk.ROMMetadata
		}
	}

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

	built, err := rom.Build32XROMDetailed(rom.S32XConfig{
		Copyright:     copyright,
		Title:         title,
		OverseasTitle: overseasTitle,
		Serial:        serial,
		Region:        region,
		EnableSRAM:    enableSRAM,
		SRAMStart:     sramStart,
		SRAMEnd:       sramEnd,
		Main68kUnit:   mainUnit,
		MasterSH2Unit: masterUnit,
		SlaveSH2Unit:  slaveUnit,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: 32X ROM link/package failed: %w", err)
	}

	var firstZ80 *z80.LinkedImage
	if len(z80Images) > 0 {
		firstZ80 = z80Images[0]
	}

	return &BuildResult{
		Target:            Target32X,
		S32XMode:          mode,
		ROM:               built.ROM,
		CodeProfile:       ProfileM68kUnit(mainUnit, mainProg),
		CheckResult:       mainCheck,
		MasterCheckResult: masterChk,
		SlaveCheckResult:  slaveChk,
		Program:           mainProg,
		CompiledUnit:      mainUnit,
		SH2MasterUnit:     masterUnit,
		SH2SlaveUnit:      slaveUnit,
		SH2Linked:         built.SH2,
		Z80Image:          firstZ80,
		Z80Images:         z80Images,
	}, nil
}

func compile32XMainUnit(dir string, flags []string, wramBudget uint32, patterns ...string) (*compiledMainResult, *checker.Result, error) {
	roots, err := loadPackages(dir, flags, patterns...)
	if err != nil {
		return nil, nil, err
	}
	checkRes, err := checker.CheckPackages(checker.Config{
		Dir:        dir,
		BuildFlags: flags,
		WRAMBudget: wramBudget,
	}, roots)
	if err != nil {
		return nil, checkRes, fmt.Errorf("compiler: strict hardware go check (32x main68k) failed:\n%w", err)
	}
	if !hasMainPackage(roots) {
		return nil, checkRes, fmt.Errorf("compiler: 32X Main-68K build requires a main package with func main()")
	}

	var runtimePkgs []*packages.Package
	if checkRes.UsesEbitenSubset {
		runtimePkgs, err = loadPackages(dir, flags, "github.com/danicat/chibiten/internal/ebitenrt")
		if err != nil {
			return nil, checkRes, fmt.Errorf("compiler: failed to load ebiten runtime: %w", err)
		}
		for _, rp := range runtimePkgs {
			if len(rp.Errors) > 0 {
				return nil, checkRes, fmt.Errorf("compiler: ebiten runtime package %s load error: %s", rp.PkgPath, rp.Errors[0].Error())
			}
		}
	}

	prog, err := ir.LowerPackages(ir.LowerConfig{
		Target:        "32x",
		Dir:           dir,
		BuildFlags:    flags,
		RuntimePkgs:   runtimePkgs,
		DirectiveBake: checkRes.DirectiveBake,
	}, roots)
	if err != nil {
		return nil, checkRes, fmt.Errorf("compiler: 32X Main-68K IR lowering failed: %w", err)
	}
	if len(prog.Units) < 1 || prog.Units[0] == nil || prog.Units[0].Arch != ir.ArchM68k {
		return nil, checkRes, fmt.Errorf("compiler: expected primary 32X Main-68K CPUUnit, got %d units", len(prog.Units))
	}
	unit := prog.Units[0]
	if unit.Entry == nil {
		return nil, checkRes, fmt.Errorf("compiler: missing 32X Main-68K entry function (expected package main with func main())")
	}
	if err := ir.OptimizeProgram(prog); err != nil {
		return nil, checkRes, fmt.Errorf("compiler: 32X Main-68K IR optimization failed: %w", err)
	}
	z80Images, err := embedSegaCDZ80Units(prog, unit)
	if err != nil {
		return nil, checkRes, err
	}
	compiled, err := m68k.CompileUnit(unit)
	if err != nil {
		return nil, checkRes, fmt.Errorf("compiler: 32X Main-68K codegen failed: %w", err)
	}
	return &compiledMainResult{
		prog:      prog,
		compiled:  compiled,
		z80Images: z80Images,
	}, checkRes, nil
}

func compile32XSH2Unit(dir string, flags []string, irTarget string, wantArch ir.Arch, pkgPattern string) (*sh2.CompiledUnit, *checker.Result, error) {
	roots, err := loadPackages(dir, flags, pkgPattern)
	if err != nil {
		return nil, nil, fmt.Errorf("compiler: load 32X %s package %q: %w", wantArch, pkgPattern, err)
	}
	checkRes, err := checker.CheckPackages(checker.Config{
		Dir:        dir,
		BuildFlags: flags,
		WRAMBudget: rom.S32XSDRAMSize,
	}, roots)
	if err != nil {
		return nil, checkRes, fmt.Errorf("compiler: strict hardware go check (32x %s %q) failed:\n%w", wantArch, pkgPattern, err)
	}
	if !hasMainPackage(roots) {
		return nil, checkRes, fmt.Errorf("compiler: 32X %s package %q must be package main with func main()", wantArch, pkgPattern)
	}

	prog, err := ir.LowerPackages(ir.LowerConfig{
		Target:        irTarget,
		Dir:           dir,
		BuildFlags:    flags,
		DirectiveBake: checkRes.DirectiveBake,
	}, roots)
	if err != nil {
		return nil, checkRes, fmt.Errorf("compiler: 32X %s IR lowering failed: %w", wantArch, err)
	}
	if len(prog.Units) != 1 || prog.Units[0] == nil || prog.Units[0].Arch != wantArch {
		return nil, checkRes, fmt.Errorf("compiler: expected 1 %s CPUUnit, got %d", wantArch, len(prog.Units))
	}
	unit := prog.Units[0]
	if unit.Entry == nil {
		return nil, checkRes, fmt.Errorf("compiler: missing 32X %s entry function", wantArch)
	}
	if err := ir.OptimizeProgram(prog); err != nil {
		return nil, checkRes, fmt.Errorf("compiler: 32X %s IR optimization failed: %w", wantArch, err)
	}
	compiled, err := sh2.CompileUnit(unit)
	if err != nil {
		return nil, checkRes, fmt.Errorf("compiler: 32X %s codegen failed: %w", wantArch, err)
	}
	return compiled, checkRes, nil
}
