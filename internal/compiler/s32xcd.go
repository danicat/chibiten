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
	"os"
	"strings"

	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/arch/sh2"
	"github.com/danicat/chibiten/internal/arch/z80"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/ir"
	"github.com/danicat/chibiten/internal/rom"
)

// Orthogonal 32X CD build tags: every core enables chibiten_target_scd,
// chibiten_target_32x, and chibiten_target_32xcd together (Spec 06 Section 3.1).
var (
	s32xcdSingleMainBuildFlags = []string{"-tags=chibiten_md,chibiten_scd,chibiten_console,chibiten_target_scd,chibiten_target_32x,chibiten_target_32xcd,chibiten_cpu_m68k"}
	s32xcdDualMainBuildFlags   = []string{"-tags=chibiten_md,chibiten_scd,chibiten_console,chibiten_target_scd,chibiten_target_32x,chibiten_target_32xcd,chibiten_cpu_m68k,chibiten_cpu_main68k,chibiten_scd_dual_main"}
	s32xcdDualSubBuildFlags    = []string{"-tags=chibiten_scd_sub,chibiten_console,chibiten_target_scd,chibiten_target_32x,chibiten_target_32xcd,chibiten_cpu_sub68k,chibiten_scd_dual_sub"}
	s32xcdMasterBuildFlags     = []string{"-tags=chibiten_console,chibiten_target_scd,chibiten_target_32x,chibiten_target_32xcd,chibiten_cpu_sh2,chibiten_cpu_sh2_master"}
	s32xcdSlaveBuildFlags      = []string{"-tags=chibiten_console,chibiten_target_scd,chibiten_target_32x,chibiten_target_32xcd,chibiten_cpu_sh2,chibiten_cpu_sh2_slave"}
)

// S32XCDCheckConfig configures Strict Hardware Go validation for a 4-CPU
// Sega 32X CD project (Main-68K, optional Sub-68K, Master SH-2, Slave SH-2).
type S32XCDCheckConfig struct {
	Dir           string
	MainPackage   string
	SubPackage    string
	MasterPackage string
	SlavePackage  string
}

// S32XCDCheckResult holds per-core validation results for a 32X CD project.
type S32XCDCheckResult struct {
	MainPackage   string
	SubPackage    string
	MasterPackage string
	SlavePackage  string
	MainCheck     *checker.Result
	SubCheck      *checker.Result
	MasterCheck   *checker.Result
	SlaveCheck    *checker.Result
}

// Check32XCDMulti validates each configured 32X CD CPU package under its
// orthogonal 32X CD build tags (chibiten_target_scd + chibiten_target_32x +
// chibiten_target_32xcd) and RAM budget.
func Check32XCDMulti(cfg S32XCDCheckConfig) (*S32XCDCheckResult, error) {
	mainPkg := strings.TrimSpace(cfg.MainPackage)
	subPkg := strings.TrimSpace(cfg.SubPackage)
	masterPkg := strings.TrimSpace(cfg.MasterPackage)
	slavePkg := strings.TrimSpace(cfg.SlavePackage)
	if mainPkg == "" && subPkg == "" && masterPkg == "" && slavePkg == "" {
		return nil, fmt.Errorf("compiler: 32X CD check requires at least one of -32x-main, -cd-sub, -32x-master, or -32x-slave")
	}

	mainFlags := s32xcdSingleMainBuildFlags
	if subPkg != "" {
		mainFlags = s32xcdDualMainBuildFlags
	}

	res := &S32XCDCheckResult{
		MainPackage:   mainPkg,
		SubPackage:    subPkg,
		MasterPackage: masterPkg,
		SlavePackage:  slavePkg,
	}

	specs := []struct {
		pkg        string
		flags      []string
		wramBudget uint32
		label      string
		checkTag   string
		dst        **checker.Result
	}{
		{mainPkg, mainFlags, segaCDMainWRAMBudget, "Main-68K", "main68k", &res.MainCheck},
		{subPkg, s32xcdDualSubBuildFlags, segaCDSubPRGRAMBudget, "Sub-68K", "sub68k", &res.SubCheck},
		{masterPkg, s32xcdMasterBuildFlags, rom.S32XSDRAMSize, "Master SH-2", "sh2_master", &res.MasterCheck},
		{slavePkg, s32xcdSlaveBuildFlags, rom.S32XSDRAMSize, "Slave SH-2", "sh2_slave", &res.SlaveCheck},
	}

	var firstErr error
	for _, s := range specs {
		if s.pkg == "" {
			continue
		}
		roots, err := loadPackages(cfg.Dir, s.flags, s.pkg)
		if err != nil {
			return res, fmt.Errorf("compiler: load 32X CD %s package %q: %w", s.label, s.pkg, err)
		}
		chk, err := checker.CheckPackages(checker.Config{
			Dir:        cfg.Dir,
			BuildFlags: s.flags,
			WRAMBudget: s.wramBudget,
		}, roots)
		*s.dst = chk
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("compiler: strict hardware go check (32xcd %s %q) failed:\n%w", s.checkTag, s.pkg, err)
		} else if err == nil && !hasMainPackage(roots) && firstErr == nil {
			firstErr = fmt.Errorf("compiler: 32X CD %s package %q must be package main with func main()", s.label, s.pkg)
		}
	}

	return res, firstErr
}

// build32XCD compiles up to 4 CPUs (+Z80): Main-68K, optional Sub-68K, Master SH-2,
// and Slave SH-2, links SH2.BIN into the 256 KB 32X SDRAM budget, and packages a
// bootable Sega 32X CD ISO-9660 disc image with the "MARS"-absent fallback IP.
func build32XCD(cfg BuildConfig, patterns ...string) (*BuildResult, error) {
	mode, err := NormalizeS32XMode(cfg.S32XMode)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.S32XMasterPackage) != "" || strings.TrimSpace(cfg.S32XSlavePackage) != "" || strings.TrimSpace(cfg.SegaCDSubPackage) != "" {
		mode = S32XModeMultiCPU
	}

	mainPkg := strings.TrimSpace(cfg.S32XMainPackage)
	if mainPkg == "" {
		mainPkg = strings.TrimSpace(cfg.SegaCDMainPackage)
	}
	if mainPkg == "" && len(patterns) > 0 {
		mainPkg = patterns[0]
	}
	subPkg := strings.TrimSpace(cfg.SegaCDSubPackage)
	masterPkg := strings.TrimSpace(cfg.S32XMasterPackage)
	slavePkg := strings.TrimSpace(cfg.S32XSlavePackage)

	if mainPkg == "" {
		return nil, fmt.Errorf("compiler: 32X CD build requires a Main-68K package (pass -32x-main, -cd-main, [s32x].main_package, or positional <pkg>)")
	}

	layout, err := NormalizeSegaCDLayout(cfg.SegaCDLayout)
	if err != nil {
		return nil, err
	}
	wordRAM, err := NormalizeSegaCDWordRAM(cfg.SegaCDWordRAM)
	if err != nil {
		return nil, err
	}

	hasDualSub := subPkg != "" && !cfg.SegaCDSubRaw
	mainFlags := cfg.BuildFlags
	if len(mainFlags) == 0 {
		if hasDualSub {
			mainFlags = s32xcdDualMainBuildFlags
		} else {
			mainFlags = s32xcdSingleMainBuildFlags
		}
	}

	// 1. Compile Main-68K (+ embedded Z80 .csb units).
	mainRoots, err := loadPackages(cfg.Dir, mainFlags, mainPkg)
	if err != nil {
		return nil, fmt.Errorf("compiler: load 32X CD Main-68K package %q: %w", mainPkg, err)
	}
	wramBudget := cfg.WRAMBudget
	if wramBudget == 0 {
		wramBudget = segaCDMainWRAMBudget
	}
	mainCheck, err := checker.CheckPackages(checker.Config{
		Dir:        cfg.Dir,
		BuildFlags: mainFlags,
		WRAMBudget: wramBudget,
	}, mainRoots)
	if err != nil {
		return nil, fmt.Errorf("compiler: strict hardware go check (32xcd main68k %q) failed:\n%w", mainPkg, err)
	}
	if !hasMainPackage(mainRoots) {
		return nil, fmt.Errorf("compiler: 32X CD Main-68K package %q must be package main with func main()", mainPkg)
	}

	mainCompiled, err := compileSegaCDMainUnit(cfg.Dir, mainFlags, mainRoots, mainCheck, hasDualSub || layout == SegaCDLayoutWRAM)
	if err != nil {
		return nil, err
	}

	var (
		mainBin         []byte
		mainWRAMProfile *SegaCDCPUProfile
		wordRAMUsed     int
	)
	if hasDualSub || layout == SegaCDLayoutWRAM {
		mainWRAMProfile, err = computeMainWRAMProfile(mainCompiled.compiled, segaCDMainWRAMBudget)
		if err != nil {
			return nil, err
		}
		mainBin, err = rom.BuildSegaCDMainWRAMBinary(rom.SegaCDMainConfig{Unit: mainCompiled.compiled})
		if err != nil {
			return nil, fmt.Errorf("compiler: 32X CD Main-68K WRAM link failed: %w", err)
		}
		layout = SegaCDLayoutWRAM
	} else {
		mainBin, err = rom.BuildSegaCDMainBinary(rom.SegaCDMainConfig{Unit: mainCompiled.compiled})
		if err != nil {
			return nil, fmt.Errorf("compiler: 32X CD Main-68K Word RAM 2M link failed: %w", err)
		}
		wordRAMUsed = len(mainBin)
	}

	// 2. Compile optional Sub-68K package (SUB.BIN for 4-CPU streaming).
	var (
		subCheck         *checker.Result
		subProg          *ir.Program
		subCompiledUnit  *m68k.CompiledUnit
		subBin           []byte
		subPRGRAMProfile *SegaCDCPUProfile
		spBin            []byte
		scdMode          = SegaCDModeSingle
	)
	if hasDualSub {
		scdMode = SegaCDModeDualCPU
		subRoots, err := loadPackages(cfg.Dir, s32xcdDualSubBuildFlags, subPkg)
		if err != nil {
			return nil, fmt.Errorf("compiler: load 32X CD Sub-68K package %q: %w", subPkg, err)
		}
		subCheck, err = checker.CheckPackages(checker.Config{
			Dir:        cfg.Dir,
			BuildFlags: s32xcdDualSubBuildFlags,
			WRAMBudget: segaCDSubPRGRAMBudget,
		}, subRoots)
		if err != nil {
			return nil, fmt.Errorf("compiler: strict hardware go check (32xcd sub68k %q) failed:\n%w", subPkg, err)
		}
		if !hasMainPackage(subRoots) {
			return nil, fmt.Errorf("compiler: 32X CD Sub-68K package %q must be package main with func main()", subPkg)
		}
		subCompiled, err := compileSegaCDDualSubUnit(cfg.Dir, s32xcdDualSubBuildFlags, subRoots, subCheck)
		if err != nil {
			return nil, err
		}
		subProg = subCompiled.prog
		subCompiledUnit = subCompiled.compiled
		var subStats rom.SegaCDSubStats
		subBin, subStats, err = rom.BuildSegaCDSubBinary(rom.SegaCDSubConfig{Unit: subCompiled.compiled})
		if err != nil {
			return nil, fmt.Errorf("compiler: 32X CD Sub-68K PRG-RAM link failed: %w", err)
		}
		subPRGRAMProfile = subPRGRAMProfileFromStats(subStats)
	} else if subPkg != "" {
		spBin, err = buildSegaCDSubProgram(cfg.Dir, subPkg, cfg.SegaCDSubRaw)
		if err != nil {
			return nil, err
		}
	}

	// 3. Compile Master SH-2 and Slave SH-2 packages under 32X CD build tags.
	var (
		masterChk  *checker.Result
		masterUnit *sh2.CompiledUnit
		slaveChk   *checker.Result
		slaveUnit  *sh2.CompiledUnit
	)
	if masterPkg != "" {
		cu, chk, err := compile32XSH2Unit(cfg.Dir, s32xcdMasterBuildFlags, "sh2_master", ir.ArchSH2Master, masterPkg)
		if err != nil {
			return nil, err
		}
		masterUnit = cu
		masterChk = chk
	}
	if slavePkg != "" {
		cu, chk, err := compile32XSH2Unit(cfg.Dir, s32xcdSlaveBuildFlags, "sh2_slave", ir.ArchSH2Slave, slavePkg)
		if err != nil {
			return nil, err
		}
		slaveUnit = cu
		slaveChk = chk
	}

	// 4. Link SH2.BIN into the 256 KB 32X SDRAM budget.
	sh2Res, err := rom.Build32XCDSH2Binary(rom.S32XCDSH2Config{
		MasterSH2Unit: masterUnit,
		SlaveSH2Unit:  slaveUnit,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: 32X CD SH2.BIN SDRAM link failed: %w", err)
	}

	// 5. Optional security block and extra ISO-9660 data files.
	var secBlock []byte
	if cfg.SegaCDSecurityBlockPath != "" {
		secBlock, err = os.ReadFile(cfg.SegaCDSecurityBlockPath)
		if err != nil {
			return nil, fmt.Errorf("compiler: read Sega CD security block %q: %w", cfg.SegaCDSecurityBlockPath, err)
		}
	}
	var extraFiles []rom.ISOFile
	if cfg.SegaCDDataDir != "" {
		extraFiles, err = loadSegaCDDataDir(cfg.SegaCDDataDir)
		if err != nil {
			return nil, err
		}
	}

	title, overseasTitle, copyright, serial, region := resolveSegaCDMetadata(cfg, mainCheck.ROMMetadata)
	biosPath := cfg.SegaCDBIOSPath
	if strings.EqualFold(strings.TrimSpace(biosPath), "universal") {
		biosPath = ""
	}

	isoBytes, err := rom.BuildSegaCDISO(rom.SegaCDConfig{
		Title:         title,
		DomesticTitle: title,
		OverseasTitle: overseasTitle,
		Copyright:     copyright,
		Serial:        serial,
		Region:        region,
		MainProgram:   mainBin,
		SubBin:        subBin,
		SH2Bin:        sh2Res.SH2Bin,
		Is32XCD:       true,
		SPBinary:      spBin,
		Files:         extraFiles,
		SecurityBlock: secBlock,
		BIOSPath:      biosPath,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: 32X CD ISO packaging failed: %w", err)
	}

	var firstZ80 *z80.LinkedImage
	if len(mainCompiled.z80Images) > 0 {
		firstZ80 = mainCompiled.z80Images[0]
	}

	return &BuildResult{
		Target:            Target32XCD,
		SegaCDMode:        scdMode,
		SegaCDWordRAM:     wordRAM,
		SegaCDLayout:      layout,
		S32XMode:          mode,
		ROM:               isoBytes,
		WordRAMUsed:       wordRAMUsed,
		MainBinSize:       len(mainBin),
		SubBinSize:        len(subBin),
		SH2BinSize:        len(sh2Res.SH2Bin),
		SH2SDRAMBytes:     sh2Res.TotalSDRAMBytes,
		MainWRAMProfile:   mainWRAMProfile,
		SubPRGRAMProfile:  subPRGRAMProfile,
		CodeProfile:       ProfileM68kUnit(mainCompiled.compiled, mainCompiled.prog),
		SubCodeProfile:    ProfileM68kUnit(subCompiledUnit, subProg),
		CheckResult:       mainCheck,
		SubCheckResult:    subCheck,
		MasterCheckResult: masterChk,
		SlaveCheckResult:  slaveChk,
		Program:           mainCompiled.prog,
		SubProgram:        subProg,
		CompiledUnit:      mainCompiled.compiled,
		SubCompiledUnit:   subCompiledUnit,
		SH2MasterUnit:     masterUnit,
		SH2SlaveUnit:      slaveUnit,
		SH2Linked:         sh2Res.SH2,
		Z80Image:          firstZ80,
		Z80Images:         mainCompiled.z80Images,
	}, nil
}
